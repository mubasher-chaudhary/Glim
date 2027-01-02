// Projects: multiple files, tricks.info, and the new/build/test
// commands (spec section 5).
//
// A program is an entry file plus the sibling .trx files in the
// same folder (excluding *_test.trx). Tasks, groups, methods and
// keep constants may live in any file; top-level statements that
// run belong in the entry file only, and a statement anywhere else
// is a friendly error naming its file. The entry file is
// main.trx, or the entry named in tricks.info when a folder is
// given. Running one named file that is neither main.trx nor the
// tricks.info entry runs just that file, so a folder of standalone
// examples (examples/hello.trx beside examples/phase3.trx) keeps
// working file by file.
package runner

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/checker"
	"github.com/mubasher-chaudhary/Tricks/internal/codegen"
	"github.com/mubasher-chaudhary/Tricks/internal/diag"
	"github.com/mubasher-chaudhary/Tricks/internal/parser"
	"github.com/mubasher-chaudhary/Tricks/internal/tiki"
	"github.com/mubasher-chaudhary/Tricks/internal/version"
)

// ProjectInfo is a parsed tricks.info file (spec section 5):
//
//	name "my-app"
//	version "1.0.0"
//	tricks "1"
//	entry "main.trx"
type ProjectInfo struct {
	Name         string
	Version      string
	Tricks       string
	Entry        string
	Description  string
	Dependencies []tiki.Dependency
	Path         string // where it was read from
}

// ParseProjectInfo parses tricks.info content, including
// description and needs dependency lines (Tiki). The grammar
// lives in internal/tiki so the package manager and the runner
// can never disagree about the file.
func ParseProjectInfo(path string, content []byte) (*ProjectInfo, error) {
	parsed, err := tiki.ParseInfo(path, content)
	if err != nil {
		return nil, err
	}
	return &ProjectInfo{
		Name:         parsed.Name,
		Version:      parsed.Version,
		Tricks:       parsed.Tricks,
		Entry:        parsed.Entry,
		Description:  parsed.Description,
		Dependencies: parsed.Dependencies,
		Path:         parsed.Path,
	}, nil
}

// readProjectInfo reads dir/tricks.info when it exists.
func readProjectInfo(dir string) (*ProjectInfo, error) {
	path := filepath.Join(dir, "tricks.info")
	content, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("Oops — I could not read %q: %w", path, err)
	}
	return ParseProjectInfo(path, content)
}

// projectFile is one .trx file of a loaded program.
type projectFile struct {
	path   string
	source []byte
	entry  bool
}

// project is a loaded program ready to check, generate, run or
// build. files holds the entry first, then siblings in name order.
type project struct {
	target    string
	dir       string
	entryPath string
	info      *ProjectInfo
	files     []projectFile
	program   *parser.Program
	name      string
	libs      []string // installed Tiki libraries this program uses
	native    []nativeBuildLib
}

// nativeBuildLib is one installed native library taking part in
// a build: its Go package folder becomes a replaced module.
type nativeBuildLib struct {
	Name     string
	Version  string
	Checksum string
	Dir      string // installed library folder
	APIFile  string // its api.trx, as joined into the program
}

func (p *project) entrySource() []byte {
	return p.files[0].source
}

// generate transpiles the program to Go, checking it first.
func (p *project) generate() (string, error) {
	return codegen.GenerateWithOptions(p.entryPath, string(p.entrySource()), p.program, codegen.Options{
		Libs: p.libs, Native: p.checkerNativeLibs(), Title: p.name,
	})
}

// checkerNativeLibs names the native libraries for the checker:
// native declarations are legal only in their api.trx files.
func (p *project) checkerNativeLibs() []checker.NativeLib {
	var native []checker.NativeLib
	for _, lib := range p.native {
		native = append(native, checker.NativeLib{Name: lib.Name, APIFile: lib.APIFile})
	}
	return native
}

// FileSource is one file's contribution to a cache key.
type FileSource struct {
	Name   string
	Source []byte
}

// CacheKeyForFiles identifies a compiled program from every file
// in it: the Tricks version plus each file's name and exact source,
// so changing any file means a fresh compile. A single-file
// program keeps the original CacheKey, unchanged.
func CacheKeyForFiles(tricksVersion string, files []FileSource) string {
	if len(files) == 1 {
		return CacheKey(tricksVersion, files[0].Source)
	}
	hash := sha256.New()
	hash.Write([]byte(tricksVersion))
	for _, file := range files {
		hash.Write([]byte{0})
		hash.Write([]byte(file.Name))
		hash.Write([]byte{0})
		hash.Write(file.Source)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func (p *project) cacheKey() string {
	files := make([]FileSource, len(p.files))
	for i, file := range p.files {
		files[i] = FileSource{Name: file.path, Source: file.source}
	}
	key := CacheKeyForFiles(version.Version, files)
	if len(p.native) == 0 {
		return key
	}
	// The Go code of a native library is not in the .trx files,
	// so its name, version and checksum join the key: changing
	// the library version recompiles.
	hash := sha256.New()
	hash.Write([]byte(key))
	for _, lib := range p.native {
		hash.Write([]byte{0})
		hash.Write([]byte(lib.Name))
		hash.Write([]byte{0})
		hash.Write([]byte(lib.Version))
		hash.Write([]byte{0})
		hash.Write([]byte(lib.Checksum))
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// isTestFile reports whether a file name is a tricks test file.
func isTestFile(path string) bool {
	return strings.HasSuffix(filepath.Base(path), "_test.trx")
}

// resolveTarget turns a file-or-folder target into its folder,
// entry file and tricks.info. A folder's entry is the tricks.info
// entry, or main.trx.
func resolveTarget(target string) (dir, entryPath string, info *ProjectInfo, folderTarget bool, err error) {
	if target == "" {
		target = "."
	}
	stat, err := os.Stat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return "", "", nil, false, fmt.Errorf("Oops — I can't find the file or folder %q.\nFix: check the name and folder, then try again. Tricks files end in .trx, like main.trx, or give a project folder.", target)
		}
		return "", "", nil, false, fmt.Errorf("Oops — I could not look at %q: %w", target, err)
	}
	if stat.IsDir() {
		dir = target
		info, err = readProjectInfo(dir)
		if err != nil {
			return "", "", nil, false, err
		}
		entryName := "main.trx"
		if info != nil && info.Entry != "" {
			entryName = info.Entry
		}
		entryPath = filepath.Join(dir, entryName)
		if _, err := os.Stat(entryPath); err != nil {
			if info != nil && info.Entry != "" {
				return "", "", nil, false, fmt.Errorf("Oops — tricks.info in %q says the entry is %q, but I can't find %q.\nFix: create that file, or fix the entry line in tricks.info.", dir, info.Entry, entryPath)
			}
			return "", "", nil, false, fmt.Errorf("Oops — the folder %q has no main.trx to run.\nFix: create main.trx there (tricks new makes a starter project), or name an entry file in tricks.info.", dir)
		}
		return dir, entryPath, info, true, nil
	}
	if !strings.HasSuffix(target, ".trx") {
		return "", "", nil, false, fmt.Errorf("Oops — %q is not a Tricks file.\nFix: give a .trx file, like main.trx, or a project folder.", target)
	}
	dir = filepath.Dir(target)
	info, err = readProjectInfo(dir)
	if err != nil {
		return "", "", nil, false, err
	}
	return dir, target, info, false, nil
}

// siblingFiles lists the declaration files beside the entry:
// every other .trx file in the folder except test files, in name
// order. For a test entry the program's own entry file (main.trx
// or the tricks.info entry) is left out too, so a test runs the
// shared declarations without running the program itself.
func siblingFiles(dir, entryPath string, info *ProjectInfo) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("Oops — I could not list the folder %q: %w", dir, err)
	}
	mainEntry := filepath.Join(dir, "main.trx")
	if info != nil && info.Entry != "" {
		mainEntry = filepath.Join(dir, info.Entry)
	}
	var siblings []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".trx") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if samePath(path, entryPath) || isTestFile(path) {
			continue
		}
		if isTestFile(entryPath) && samePath(path, mainEntry) {
			continue
		}
		siblings = append(siblings, path)
	}
	sort.Strings(siblings)
	return siblings, nil
}

func samePath(a, b string) bool {
	return filepath.Clean(a) == filepath.Clean(b)
}

// loadProject loads the program a target names.
func loadProject(target string) (*project, error) {
	dir, entryPath, info, folderTarget, err := resolveTarget(target)
	if err != nil {
		return nil, err
	}
	// Sibling files join the program for a folder, for main.trx,
	// for the tricks.info entry, and for a test file. Any other
	// named file runs on its own.
	includeSiblings := folderTarget ||
		filepath.Base(entryPath) == "main.trx" ||
		isTestFile(entryPath) ||
		(info != nil && info.Entry != "" && samePath(entryPath, filepath.Join(dir, info.Entry)))
	var siblings []string
	if includeSiblings {
		siblings, err = siblingFiles(dir, entryPath, info)
		if err != nil {
			return nil, err
		}
	}
	return loadFiles(target, dir, entryPath, info, siblings)
}

// builtinModules are the Standard Library use lines the
// compiler itself provides; any other use line names an
// installed Tiki library. web and tui are Official Libraries,
// so they resolve through tiki_libs like any other library.
var builtinModules = map[string]bool{
	"files": true, "json": true, "http": true,
	"time": true, "math": true, "env": true, "text": true, "uuid": true, "go": true,
}

// scanUseLines lists the use lines at the top of one source file,
// with their line numbers, without a full parse: library files
// must join the program before parsing so calls into them parse
// as calls.
func scanUseLines(source []byte) []struct {
	name string
	line int
} {
	var uses []struct {
		name string
		line int
	}
	for index, raw := range strings.Split(string(source), "\n") {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "--") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "use" {
			uses = append(uses, struct {
				name string
				line int
			}{fields[1], index + 1})
			continue
		}
		break // use lines belong at the top; the checker enforces it
	}
	return uses
}

// resolveLibFiles finds every installed Tiki library the program
// uses (directly or through another library) and returns the
// library names and their declaration files. A used library that
// is not installed, or whose contents no longer match
// tricks.lock, is a friendly error naming the install command.
func resolveLibFiles(dir string, projectPaths []string) (names []string, files []string, native []nativeBuildLib, err error) {
	lock, err := tiki.ReadLock(dir)
	if err != nil {
		return nil, nil, nil, err
	}
	seen := map[string]bool{}
	queue := append([]string(nil), projectPaths...)
	for len(queue) > 0 {
		path := queue[0]
		queue = queue[1:]
		source, err := readSource(path)
		if err != nil {
			return nil, nil, nil, err
		}
		for _, use := range scanUseLines(source) {
			if builtinModules[use.name] || seen[use.name] || isComponentUse(use.name) {
				// Copy-in components (use sidebar, use
				// sidebar-01) are project files, loaded by
				// loadFiles, not installed libraries.
				continue
			}
			seen[use.name] = true
			libDir, libInfo, libPaths, libErr := tiki.InstalledLib(dir, use.name)
			if libErr != nil {
				if libErr.Error() == "missing" {
					if tiki.IsOfficialName(use.name) {
						return nil, nil, nil, diag.New(path, string(source), use.line, 1,
							fmt.Sprintf("%s is an Official Tricks library, but it is not installed in this project.", use.name),
							fmt.Sprintf("Install it with: tiki install %s", use.name))
					}
					return nil, nil, nil, diag.New(path, string(source), use.line, 1,
						fmt.Sprintf("This program uses the library %s, but it is not installed in this project.", use.name),
						fmt.Sprintf("Install it with: tricks tiki install %s", use.name))
				}
				return nil, nil, nil, libErr
			}
			entry, locked := tiki.FindLock(lock, use.name)
			if libInfo.Native && !locked {
				// Native Go code runs with the program, so it may
				// only run when tricks.lock records the explicit
				// --allow-native consent. A hand-copied folder is
				// not consent.
				fix := fmt.Sprintf("Install it explicitly with: tricks tiki install %s --allow-native", use.name)
				if tiki.IsOfficialName(use.name) {
					fix = fmt.Sprintf("Install the official library with: tiki install %s", use.name)
				}
				return nil, nil, nil, diag.New(path, string(source), use.line, 1,
					fmt.Sprintf("The library %s is native Go code, but tricks.lock does not record it as installed.", use.name),
					fix)
			}
			if locked && entry.Native != libInfo.Native {
				return nil, nil, nil, diag.New(path, string(source), use.line, 1,
					fmt.Sprintf("The installed library %s does not match tricks.lock: the lock and the library disagree about whether it is native Go code.", use.name),
					fmt.Sprintf("Reinstall it with: tricks tiki remove %s, then %s", use.name, reinstallCommand(use.name)))
			}
			if locked {
				checksum, sumErr := tiki.ChecksumDir(libDir)
				if sumErr != nil {
					return nil, nil, nil, sumErr
				}
				if checksum != entry.Checksum {
					fix := fmt.Sprintf("Reinstall it with: tricks tiki remove %s, then %s", use.name, reinstallCommand(use.name))
					if entry.Native && !entry.Official {
						fix += " --allow-native"
					}
					return nil, nil, nil, diag.New(path, string(source), use.line, 1,
						fmt.Sprintf("The installed library %s does not match the checksum in tricks.lock, so its contents changed after it was installed.", use.name),
						fix)
				}
				if libInfo.Native {
					native = append(native, nativeBuildLib{
						Name: use.name, Version: entry.Version,
						Checksum: entry.Checksum, Dir: libDir,
						APIFile: libPaths[0],
					})
				}
			}
			names = append(names, use.name)
			files = append(files, libPaths...)
			queue = append(queue, libPaths...)
		}
	}
	sort.Strings(names)
	sort.Slice(native, func(i, j int) bool { return native[i].Name < native[j].Name })
	return names, files, native, nil
}

// reinstallCommand is the install command for a library: the
// simple official form, or the plain Tiki form.
func reinstallCommand(name string) string {
	if tiki.IsOfficialName(name) {
		return "tiki install " + name
	}
	return "tricks tiki install " + name
}

// componentKinds are the copy-in TUI components: use sidebar
// loads components/sidebar.trx, use sidebar-01 the numbered
// preset components/sidebar-01.trx.
var componentKinds = []string{"sidebar", "prompt", "message", "card", "statusbar"}

// isComponentUse reports whether a use name is a copy-in
// component or numbered preset.
func isComponentUse(name string) bool {
	_, ok := componentUseBase(name)
	return ok
}

func componentUseBase(name string) (string, bool) {
	for _, kind := range componentKinds {
		if name == kind {
			return kind, true
		}
		if strings.HasPrefix(name, kind+"-") {
			rest := name[len(kind)+1:]
			digits := rest != ""
			for _, r := range rest {
				if r < '0' || r > '9' {
					digits = false
				}
			}
			if digits {
				return kind, true
			}
		}
	}
	return "", false
}

// resolveComponentFiles finds the copied component files the
// program's use lines name (use sidebar, use sidebar-01) and
// returns their paths and names. The file joins the program
// like a sibling, so its declaration and its own use tui line
// count. A missing file is a friendly error naming the copy
// command, unless the program declares the component inline.
func resolveComponentFiles(dir string, projectPaths []string) (paths []string, names []string, err error) {
	seen := map[string]bool{}
	for _, path := range projectPaths {
		source, readErr := readSource(path)
		if readErr != nil {
			return nil, nil, readErr
		}
		for _, use := range scanUseLines(source) {
			base, isComponent := componentUseBase(use.name)
			if !isComponent || seen[use.name] {
				continue
			}
			seen[use.name] = true
			componentPath := filepath.Join(dir, "components", use.name+".trx")
			if _, statErr := os.Stat(componentPath); statErr == nil {
				paths = append(paths, componentPath)
				names = append(names, use.name)
				continue
			}
			if hasInlineComponentDecl(projectPaths, base) {
				names = append(names, use.name)
				continue
			}
			return nil, nil, diag.New(path, string(source), use.line, 1,
				fmt.Sprintf("use %s loads the copied %s component from components/%s.trx, but that file is not in this project yet.", use.name, base, use.name),
				fmt.Sprintf("Copy it in with: tiki add @tui/%s — then use %s and edit components/%s.trx to make it yours.", use.name, use.name, use.name))
		}
	}
	sort.Strings(names)
	return paths, names, nil
}

// hasInlineComponentDecl reports whether any project file
// declares the component inline (component sidebar at the top
// level), so use sidebar needs no copied file.
func hasInlineComponentDecl(projectPaths []string, kind string) bool {
	for _, path := range projectPaths {
		source, err := readSource(path)
		if err != nil {
			continue
		}
		for _, raw := range strings.Split(string(source), "\n") {
			fields := strings.Fields(strings.TrimSpace(raw))
			if len(fields) == 2 && fields[0] == "component" && fields[1] == kind {
				return true
			}
		}
	}
	return false
}

// loadFiles reads, parses and joins the entry and sibling files,
// plus the declaration files of every installed Tiki library the
// program uses.
func loadFiles(target, dir, entryPath string, info *ProjectInfo, siblingPaths []string) (*project, error) {
	projectPaths := append([]string{entryPath}, siblingPaths...)
	componentPaths, componentNames, err := resolveComponentFiles(dir, projectPaths)
	if err != nil {
		return nil, err
	}
	projectPaths = append(projectPaths, componentPaths...)
	libNames, libPaths, nativeLibs, err := resolveLibFiles(dir, projectPaths)
	if err != nil {
		return nil, err
	}
	libNames = append(libNames, componentNames...)
	paths := append(projectPaths, libPaths...)
	files := make([]projectFile, len(paths))
	known := &parser.KnownDeclarations{}
	for i, path := range paths {
		source, err := readSource(path)
		if err != nil {
			return nil, err
		}
		files[i] = projectFile{path: path, source: source, entry: i == 0}
		decls, err := parser.ScanDeclarations(path, string(source))
		if err != nil {
			return nil, err
		}
		known.Merge(decls)
	}
	programs := make([]*parser.Program, len(paths))
	for i, file := range files {
		program, err := parser.ParseWithKnown(file.path, string(file.source), known)
		if err != nil {
			return nil, err
		}
		programs[i] = program
	}
	// Top-level statements that run belong in the entry file.
	for i := 1; i < len(files); i++ {
		for _, stmt := range programs[i].Statements {
			if isDeclaration(stmt) {
				continue
			}
			line, column := parser.StatementPos(stmt)
			return nil, diag.New(files[i].path, string(files[i].source), line, column,
				fmt.Sprintf("This line is in %s, which is not the entry file, so it would never run in order with the rest of the program.", filepath.Base(files[i].path)),
				fmt.Sprintf("Move it into %s, or turn it into a task here (to name ...) and call the task from %s. Tasks, groups and keep constants may live in any file.", filepath.Base(entryPath), filepath.Base(entryPath)))
		}
	}
	proj := &project{
		target:    target,
		dir:       dir,
		entryPath: entryPath,
		info:      info,
		files:     files,
		program:   parser.JoinPrograms(programs[0], programs[1:]),
		libs:      libNames,
		native:    nativeLibs,
	}
	proj.name = proj.defaultName()
	return proj, nil
}

// isDeclaration reports whether a top-level statement may live in
// a non-entry file: use lines, groups, tasks and keep constants.
func isDeclaration(stmt parser.Statement) bool {
	switch st := stmt.(type) {
	case *parser.UseStatement, *parser.GroupDecl, *parser.TaskDecl, *parser.ComponentDeclStatement:
		return true
	case *parser.AssignStatement:
		return st.Keep
	}
	return false
}

// defaultName is the program's name for tricks build: the tricks.info
// name, else the entry file's name, else the folder's name for
// main.trx.
func (p *project) defaultName() string {
	if p.info != nil && p.info.Name != "" {
		return p.info.Name
	}
	base := filepath.Base(p.entryPath)
	if base != "main.trx" {
		return strings.TrimSuffix(base, ".trx")
	}
	dir := p.dir
	if dir == "." || dir == "" {
		if cwd, err := os.Getwd(); err == nil {
			dir = cwd
		}
	}
	return filepath.Base(filepath.Clean(dir))
}

// validBuildName reports whether a name is safe as a binary file
// name on Windows and elsewhere.
func validBuildName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '-' || r == '_' || r == '.':
		default:
			return false
		}
	}
	return true
}

// NewProject creates a starter project folder with main.trx and
// tricks.info (tricks new). It refuses a folder that already holds
// files, so it never overwrites work.
func NewProject(name string) (string, error) {
	return NewProjectTemplate(name, "")
}

// NewProjectTemplate is NewProject with a starter template:
// "" for the plain hello program, "web" for the smallest web
// API (the official web library, installed with tiki install
// web), "tui" for the smallest terminal screen (the official
// tui library, installed with tiki install tui). The
// template's needs line is written into tricks.info;
// installing stays an explicit, visible step.
func NewProjectTemplate(name, template string) (string, error) {
	if template != "" && template != "web" && template != "tui" {
		return "", fmt.Errorf("Oops — I don't know the template %q.\nFix: the templates are: web, tui. Write it like: tricks new my-api --template web, or: tricks new hello-tui --template tui", template)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("Oops — tricks new needs a project name.\nFix: write it like: tricks new my-app")
	}
	base := filepath.Base(filepath.Clean(name))
	if !validBuildName(base) {
		return "", fmt.Errorf("Oops — %q is not a project name I can use as a folder and program name.\nFix: use letters, numbers, - and _, like: tricks new my-app", base)
	}
	if stat, err := os.Stat(name); err == nil {
		if !stat.IsDir() {
			return "", fmt.Errorf("Oops — %q already exists and is not a folder.\nFix: pick a different project name.", name)
		}
		entries, err := os.ReadDir(name)
		if err != nil {
			return "", fmt.Errorf("Oops — I could not look inside %q: %w", name, err)
		}
		if len(entries) > 0 {
			return "", fmt.Errorf("Oops — the folder %q already exists and is not empty, so I will not write into it.\nFix: pick a different name, or empty the folder first.", name)
		}
	} else if err := os.MkdirAll(name, 0o755); err != nil {
		return "", fmt.Errorf("Oops — I could not create the folder %q: %w", name, err)
	}
	main := fmt.Sprintf("-- %s — a Tricks program. Write it like you say it.\n\nsay \"Hello from %s!\"\n", base, base)
	if template == "web" {
		main = "-- " + base + " — a Tricks web API. Write it like you say it.\n" +
			"-- Install the web library once: tiki install web\n" +
			"-- Then: tricks run, and open http://localhost:8080/docs\n" +
			"use web\n\n" +
			"get \"/\"\n" +
			"    give \"Hello from " + base + "!\"\n\n" +
			"start 8080\n"
	}
	if template == "tui" {
		main = "-- " + base + " — a Tricks terminal screen. Write it like you say it.\n" +
			"-- Install the tui library once: tiki install tui\n" +
			"-- Then: tricks run, type a todo, press enter to add it, q to quit.\n" +
			"use tui\n\n" +
			"todos = [] of text\n" +
			"new_todo = \"\"\n\n" +
			"screen \"" + base + "\"\n" +
			"    title \"Hello from " + base + "!\"\n" +
			"    list todos\n" +
			"    input \"Add a todo\" into new_todo\n" +
			"    footer \"enter add - q quit\"\n\n" +
			"on key \"enter\"\n" +
			"    if new_todo != \"\"\n" +
			"        add new_todo to todos\n" +
			"        new_todo = \"\"\n\n" +
			"start screen\n"
	}
	if err := os.WriteFile(filepath.Join(name, "main.trx"), []byte(main), 0o644); err != nil {
		return "", fmt.Errorf("Oops — I could not write main.trx in %q: %w", name, err)
	}
	info := fmt.Sprintf("name %q\nversion \"0.1.0\"\ntricks %q\nentry \"main.trx\"\n", base, version.Version)
	if template == "web" {
		info += "needs web \"1.2.0\"\n"
	}
	if template == "tui" {
		info += "needs tui \"1.3.33\"\n"
	}
	if err := os.WriteFile(filepath.Join(name, "tricks.info"), []byte(info), 0o644); err != nil {
		return "", fmt.Errorf("Oops — I could not write tricks.info in %q: %w", name, err)
	}
	return name, nil
}

// BuildOptions controls tricks build.
type BuildOptions struct {
	GoPath    string // defaults to FindGo(); tests override it
	CacheRoot string // Go build cache home; defaults to <user cache>/Tricks
}

// Build transpiles a program and compiles it to a standalone
// binary in the project's build folder: build/<name>.exe on
// Windows, build/<name> elsewhere. The generated Go is kept beside
// it as build/<name>.go. It returns the binary's path.
func Build(target string, opts BuildOptions) (string, error) {
	proj, err := loadProject(target)
	if err != nil {
		return "", err
	}
	if !validBuildName(proj.name) {
		return "", fmt.Errorf("Oops — the project name %q cannot be a program file name.\nFix: set a name with letters, numbers, - and _ in tricks.info, like: name \"my-app\"", proj.name)
	}
	goSource, err := proj.generate()
	if err != nil {
		return "", err
	}
	buildDir := filepath.Join(proj.dir, "build")
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		return "", fmt.Errorf("Oops — I could not create the build folder %q: %w", buildDir, err)
	}
	goFile := filepath.Join(buildDir, proj.name+".go")
	if err := os.WriteFile(goFile, []byte(goSource), 0o644); err != nil {
		return "", fmt.Errorf("Oops — I could not write the generated Go code to %q: %w", goFile, err)
	}
	exePath := filepath.Join(buildDir, proj.name)
	if runtime.GOOS == "windows" {
		exePath += ".exe"
	}
	goPath, err := resolveGoPath(opts.GoPath)
	if err != nil {
		return "", err
	}
	cacheRoot, err := resolveCacheRoot(opts.CacheRoot)
	if err != nil {
		return "", err
	}
	if err := compileGoFile(goPath, cacheRoot, goFile, exePath, proj.entryPath, false, proj.native); err != nil {
		return "", err
	}
	return exePath, nil
}

// TestOptions controls tricks test.
type TestOptions struct {
	GoPath    string    // defaults to FindGo(); tests override it
	CacheRoot string    // defaults to <user cache>/Tricks; tests override it
	Stdout    io.Writer // defaults to os.Stdout
	Stderr    io.Writer // defaults to os.Stderr
	race      bool      // race detector available; set by Test
}

// Test runs every *_test.trx file in a folder (tricks test). Each
// test file is the entry of its own program, with the project's
// declaration files available and the program's own entry file
// left out, so tests exercise shared tasks and groups without
// running the program. A test passes when it runs to the end;
// expect failures name their file and line. It returns how many
// tests passed and failed; a non-nil error means the tests could
// not be set up at all (no folder, no test files).
func Test(target string, opts TestOptions) (passed, failed int, err error) {
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	if target == "" {
		target = "."
	}
	stat, err := os.Stat(target)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, 0, fmt.Errorf("Oops — I can't find the folder %q.\nFix: give the project folder, like: tricks test my-app", target)
		}
		return 0, 0, fmt.Errorf("Oops — I could not look at %q: %w", target, err)
	}
	var dir string
	var testFiles []string
	if stat.IsDir() {
		dir = target
		entries, err := os.ReadDir(dir)
		if err != nil {
			return 0, 0, fmt.Errorf("Oops — I could not list the folder %q: %w", dir, err)
		}
		for _, entry := range entries {
			if !entry.IsDir() && isTestFile(entry.Name()) {
				testFiles = append(testFiles, filepath.Join(dir, entry.Name()))
			}
		}
		sort.Strings(testFiles)
	} else if isTestFile(target) {
		dir = filepath.Dir(target)
		testFiles = []string{target}
	} else {
		return 0, 0, fmt.Errorf("Oops — %q is not a folder or a test file.\nFix: give the project folder, like: tricks test my-app. Test files end in _test.trx.", target)
	}
	if len(testFiles) == 0 {
		return 0, 0, fmt.Errorf("Oops — there are no test files in %q yet.\nFix: create one ending in _test.trx, like todo_test.trx, with expect checks in it.", dir)
	}
	info, err := readProjectInfo(dir)
	if err != nil {
		return 0, 0, err
	}
	// Spec 6.4: tricks test runs Go's race detector. It needs
	// cgo and a C compiler, which a plain Windows install does
	// not have, so probe once and fall back with a note rather
	// than failing tests that are fine.
	if goPath, goErr := resolveGoPath(opts.GoPath); goErr == nil {
		if cacheRoot, cacheErr := resolveCacheRoot(opts.CacheRoot); cacheErr == nil {
			opts.race = raceDetectorAvailable(goPath, cacheRoot)
			if !opts.race {
				fmt.Fprintln(opts.Stderr, "Note: Go's race detector is not available here (it needs a C compiler), so tests ran without it.")
			}
		}
	}
	for _, testFile := range testFiles {
		ok, output := runOneTest(dir, testFile, info, opts)
		if ok {
			passed++
			fmt.Fprintf(opts.Stdout, "PASS %s\n", testFile)
		} else {
			failed++
			fmt.Fprintf(opts.Stdout, "FAIL %s\n", testFile)
			for _, line := range strings.Split(strings.TrimRight(output, "\n"), "\n") {
				if line != "" {
					fmt.Fprintf(opts.Stdout, "    %s\n", line)
				}
			}
		}
	}
	fmt.Fprintf(opts.Stdout, "\n%d passed, %d failed\n", passed, failed)
	return passed, failed, nil
}

// runOneTest loads and runs one test file, returning whether it
// passed and everything it printed (shown only on failure).
func runOneTest(dir, testFile string, info *ProjectInfo, opts TestOptions) (bool, string) {
	siblings, err := siblingFiles(dir, testFile, info)
	if err != nil {
		return false, err.Error()
	}
	proj, err := loadFiles(testFile, dir, testFile, info, siblings)
	if err != nil {
		return false, err.Error()
	}
	var stdout, stderr bytes.Buffer
	code, err := runProject(proj, Options{
		Stdin:     bytes.NewReader(nil),
		Stdout:    &stdout,
		Stderr:    &stderr,
		CacheRoot: opts.CacheRoot,
		GoPath:    opts.GoPath,
		Race:      opts.race,
	})
	output := stdout.String() + stderr.String()
	if err != nil {
		if output != "" && !strings.HasSuffix(output, "\n") {
			output += "\n"
		}
		output += err.Error()
		return false, output
	}
	return code == 0, output
}

// raceDetectorAvailable reports whether this Go toolchain can
// build a program with -race here: it compiles a tiny probe
// program into the cache folder. The persistent Go build cache
// keeps repeat probes cheap.
func raceDetectorAvailable(goPath, cacheRoot string) bool {
	dir := filepath.Join(cacheRoot, "race-probe")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	probe := filepath.Join(dir, "main.go")
	if err := os.WriteFile(probe, []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		return false
	}
	exe := filepath.Join(dir, "probe")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	build := exec.Command(goPath, "build", "-race", "-o", exe, probe)
	build.Env = append(os.Environ(),
		"GOCACHE="+filepath.Join(cacheRoot, "go-build-cache"),
		"CGO_ENABLED=1",
		"GOTOOLCHAIN=local",
	)
	return build.Run() == nil
}
