package tiki

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/checker"
	"github.com/mubasher-chaudhary/Tricks/internal/diag"
	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

// CheckLib validates a library folder for registry readiness
// and returns a report ending with the exact index.json entry
// to submit by pull request. Publishing is a reviewed pull
// request, not an upload: there is no server to push to, and
// that is deliberate (see docs/tiki.md, trust model).
//
// repo and path say where the library will live on GitHub
// (owner/repo, and the subfolder inside it, "" for the root);
// they only fill in the printed entry. Empty repo prints a
// placeholder to edit.
func CheckLib(opts Options, folder, repo, path string) (string, error) {
	if folder == "" {
		folder = "."
	}
	if stat, err := os.Stat(folder); err != nil || !stat.IsDir() {
		return "", fmt.Errorf("Oops — %q is not a library folder.\nFix: run tricks tiki check-lib inside the library folder, or name it: tricks tiki check-lib ../libs/greet", folder)
	}
	info, err := ValidateLib(folder)
	if err != nil {
		return "", err
	}
	var problems []string
	if strings.TrimSpace(info.Description) == "" {
		problems = append(problems, "tricks.info has no description line — the registry and tiki search show it. Add: description \"What this library does.\"")
	}
	if stat, err := os.Stat(filepath.Join(folder, "README.md")); err != nil || stat.IsDir() || stat.Size() == 0 {
		problems = append(problems, "README.md is missing or empty — it carries the install line and the first example.")
	}
	if !hasDocs(folder) {
		problems = append(problems, "docs/ has no .md reference — every library ships its own docs, covering every public task, group and constant.")
	}
	if err := checkLibCode(folder, info); err != nil {
		problems = append(problems, err.Error())
	}
	if len(problems) > 0 {
		var b strings.Builder
		fmt.Fprintf(&b, "Oops — %s %s is not ready for the registry yet:\n", info.Name, info.Version)
		for _, problem := range problems {
			fmt.Fprintf(&b, "- %s\n", problem)
		}
		b.WriteString("Fix: sort these out, then run tricks tiki check-lib again.")
		return "", fmt.Errorf("%s", b.String())
	}

	checksum, err := ChecksumDir(folder)
	if err != nil {
		return "", err
	}
	if repo == "" {
		repo = "owner/" + info.Name
	}
	entry := RegistryLib{
		Name:        info.Name,
		Description: info.Description,
		Repo:        repo,
		Path:        path,
		Native:      info.Native,
		// An official name in the Tricks repository is the
		// Official Library; anywhere else it cannot claim the
		// name (install refuses it, registry validation too).
		Official: IsOfficialName(info.Name) && repo == OfficialRepo,
		Versions: []RegistryVersion{{
			Version:  info.Version,
			Ref:      "v" + info.Version,
			Checksum: checksum,
		}},
	}
	entryJSON, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s is ready for the registry.\n", info.Name, info.Version)
	if entry.Official {
		b.WriteString("Official Library: users install it with a simple tiki install " + info.Name + " — no --allow-native flag.\n")
	} else if info.Native {
		b.WriteString("Native: yes — api.trx declarations matched the Go package statically (parsed, never run); no cgo, standard library only. Users install it with --allow-native.\n")
	}
	fmt.Fprintf(&b, "Checksum: %s\n\n", checksum)
	b.WriteString("Tag the release in its GitHub repo, then add this entry to\n")
	b.WriteString("registry/index.json in the Tricks repository by pull request\n")
	b.WriteString("(edit repo/path/docs/keywords to match where it really lives):\n\n")
	b.Write(entryJSON)
	b.WriteString("\n")
	if info.Name == "tui" {
		// The copy-in components live at the repository root;
		// print their registry entries with checksums of the
		// exact bytes, so the index is never hand-invented.
		componentsDir := filepath.Join(folder, "..", "..", "components")
		if components, err := ComponentRegistryEntries(componentsDir, info.Version, ComponentDescriptions); err == nil && len(components) > 0 {
			componentsJSON, err := json.MarshalIndent(components, "", "  ")
			if err == nil {
				b.WriteString("\nCopy-in components: add these to the \"components\" section of registry/index.json:\n\n")
				b.Write(componentsJSON)
				b.WriteString("\n")
			}
		}
	}
	if len(info.Dependencies) > 0 {
		b.WriteString("\nNote: this library needs other libraries, so its own code was\n")
		b.WriteString("parsed and declaration-checked, but calls into its dependencies\n")
		b.WriteString("were not type-checked here.\n")
	}
	return b.String(), nil
}

// hasDocs reports whether docs/ holds at least one .md file.
func hasDocs(folder string) bool {
	entries, err := os.ReadDir(filepath.Join(folder, "docs"))
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
			return true
		}
	}
	return false
}

// checkLibCode parses every .trx file in the library, enforces
// declarations-only (a library never runs top-level statements),
// and type-checks the joined program with the real checker.
// With dependencies present the type check is skipped: their
// declarations are not here to check against.
func checkLibCode(folder string, info *Info) error {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return fmt.Errorf("I could not list %q: %v", folder, err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".trx") ||
			strings.HasSuffix(entry.Name(), "_test.trx") {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	// Entry first, like the runner joins a program.
	sort.SliceStable(names, func(i, j int) bool {
		return names[i] == info.Entry && names[j] != info.Entry
	})

	type libFile struct {
		path   string
		source string
	}
	files := make([]libFile, len(names))
	known := &parser.KnownDeclarations{}
	for i, name := range names {
		path := filepath.Join(folder, name)
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("I could not read %q: %v", path, err)
		}
		files[i] = libFile{path: path, source: string(data)}
		decls, err := parser.ScanDeclarations(path, string(data))
		if err != nil {
			return err
		}
		known.Merge(decls)
	}
	programs := make([]*parser.Program, len(files))
	for i, file := range files {
		program, err := parser.ParseWithKnown(file.path, file.source, known)
		if err != nil {
			return err
		}
		for _, stmt := range program.Statements {
			if isLibDeclaration(stmt) {
				continue
			}
			line, column := parser.StatementPos(stmt)
			return diag.New(file.path, file.source, line, column,
				"This line runs at the top level, but a library only holds declarations.",
				"Turn it into a task (to name ...) that programs call, or move it into an example. Tasks, groups and keep constants are what a library ships.")
		}
		programs[i] = program
	}
	if len(info.Dependencies) > 0 {
		return nil
	}
	joined := parser.JoinPrograms(programs[0], programs[1:])
	var native []checker.NativeLib
	if info.Native {
		native = append(native, checker.NativeLib{Name: info.Name, APIFile: filepath.Join(folder, info.Entry)})
	}
	if _, err := checker.CheckWithNativeLibs(files[0].path, files[0].source, joined, nil, native); err != nil {
		return err
	}
	return nil
}

// isLibDeclaration mirrors the runner's sibling rule: use
// lines, groups, tasks and keep constants.
func isLibDeclaration(stmt parser.Statement) bool {
	switch st := stmt.(type) {
	case *parser.UseStatement, *parser.GroupDecl, *parser.TaskDecl, *parser.ComponentDeclStatement:
		return true
	case *parser.AssignStatement:
		return st.Keep
	}
	return false
}
