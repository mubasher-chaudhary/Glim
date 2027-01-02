package lsp

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf16"

	"github.com/mubasher-chaudhary/Tricks/internal/checker"
	"github.com/mubasher-chaudhary/Tricks/internal/diag"
	"github.com/mubasher-chaudhary/Tricks/internal/parser"
	"github.com/mubasher-chaudhary/Tricks/internal/tiki"
)

type position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type lspRange struct {
	Start position `json:"start"`
	End   position `json:"end"`
}

type diagnostic struct {
	Range    lspRange `json:"range"`
	Severity int      `json:"severity"` // 1 Error, 2 Warning
	Source   string   `json:"source"`
	Message  string   `json:"message"`
	Data     any      `json:"data,omitempty"`
}

type fileSource struct {
	path string
	text string
}

type checkResult struct {
	dir       string
	entryPath string
	files     []fileSource
	program   *parser.Program
	known     *parser.KnownDeclarations
	info      *checker.Info
	diags     map[string][]diagnostic
}

// publishDiagnostics rechecks the changed document's project and
// publishes diagnostics for every file in it, so an error caused
// in one file and showing in another appears and clears in both.
func (s *Server) publishDiagnostics(changed *document) {
	result := s.checkProject(changed)
	if result == nil {
		return
	}
	s.lastCheck[result.dir] = result
	for _, file := range result.files {
		diags := result.diags[file.path]
		if diags == nil {
			diags = []diagnostic{}
		}
		s.notify("textDocument/publishDiagnostics", map[string]any{
			"uri":         pathToURI(file.path),
			"diagnostics": diags,
		})
	}
}

// checkProject mirrors the runner's project rules: main.trx (or a
// test file) is the entry and sibling .trx files join it; any
// other file is checked on its own unless a main.trx beside it
// makes it a sibling of that program. Open documents overlay the
// files on disk.
func (s *Server) checkProject(changed *document) *checkResult {
	if changed.path == "" {
		return nil
	}
	dir := filepath.Dir(changed.path)
	overlay := map[string]string{}
	for _, doc := range s.docs {
		if filepath.Dir(doc.path) == dir {
			overlay[doc.path] = doc.text
		}
	}
	read := func(path string) (string, bool) {
		if text, ok := overlay[path]; ok {
			return text, true
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return "", false
		}
		return string(data), true
	}

	base := filepath.Base(changed.path)
	mainPath := filepath.Join(dir, "main.trx")
	_, mainExists := read(mainPath)
	entryPath := changed.path
	includeSiblings := false
	switch {
	case base == "main.trx" || strings.HasSuffix(base, "_test.trx"):
		includeSiblings = true
	case mainExists:
		entryPath = mainPath
		includeSiblings = true
	}

	var paths []string
	paths = append(paths, entryPath)
	if includeSiblings {
		entries, _ := os.ReadDir(dir)
		var siblings []string
		seen := map[string]bool{entryPath: true}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".trx") {
				continue
			}
			path := filepath.Join(dir, entry.Name())
			if seen[path] || strings.HasSuffix(entry.Name(), "_test.trx") {
				continue
			}
			if strings.HasSuffix(filepath.Base(entryPath), "_test.trx") && path == mainPath {
				continue
			}
			seen[path] = true
			siblings = append(siblings, path)
		}
		// Open siblings not yet saved to disk still join.
		for path := range overlay {
			if !seen[path] && strings.HasSuffix(path, ".trx") &&
				!strings.HasSuffix(path, "_test.trx") {
				seen[path] = true
				siblings = append(siblings, path)
			}
		}
		sort.Strings(siblings)
		paths = append(paths, siblings...)
	}

	// Installed Tiki libraries join the program like sibling
	// files: use <lib> at the top of a project file pulls in the
	// library's declaration files from tiki_libs. A missing
	// library is reported on the use line.
	libNames := map[string]bool{}
	var nativeLibs []checker.NativeLib
	{
		builtin := map[string]bool{"files": true, "json": true,
			"http": true, "time": true, "math": true, "env": true,
			"text": true, "uuid": true, "go": true}
		seenPaths := map[string]bool{}
		for _, path := range paths {
			seenPaths[path] = true
		}
		queue := append([]string(nil), paths...)
		for len(queue) > 0 {
			path := queue[0]
			queue = queue[1:]
			text, ok := read(path)
			if !ok {
				continue
			}
			for index, raw := range strings.Split(text, "\n") {
				line := strings.TrimSpace(strings.TrimRight(raw, "\r"))
				if line == "" || strings.HasPrefix(line, "--") {
					continue
				}
				fields := strings.Fields(line)
				if len(fields) < 2 || fields[0] != "use" {
					break
				}
				name := fields[1]
				if builtin[name] || libNames[name] {
					continue
				}
				_, libInfo, libFiles, libErr := tiki.InstalledLib(dir, name)
				if libErr != nil {
					result := &checkResult{dir: dir, entryPath: entryPath, diags: map[string][]diagnostic{}}
					result.files = append(result.files, fileSource{path, text})
					if libErr.Error() == "missing" && tiki.IsOfficialName(name) {
						// Official libraries (web, tui) install
						// with the simple command, no flag.
						result.addError(diag.New(path, text, index+1, 1,
							fmt.Sprintf("%s is an Official Tricks library, but it is not installed in this project.", name),
							fmt.Sprintf("Install it with: tiki install %s", name)), path, text)
					} else if libErr.Error() == "missing" {
						result.addError(diag.New(path, text, index+1, 1,
							fmt.Sprintf("This program uses the library %s, but it is not installed in this project.", name),
							fmt.Sprintf("Install it with: tricks tiki install %s", name)), path, text)
					} else {
						result.addError(libErr, path, text)
					}
					return result
				}
				libNames[name] = true
				if libInfo != nil && libInfo.Native && len(libFiles) > 0 {
					nativeLibs = append(nativeLibs, checker.NativeLib{Name: name, APIFile: libFiles[0]})
				}
				for _, libFile := range libFiles {
					if !seenPaths[libFile] {
						seenPaths[libFile] = true
						paths = append(paths, libFile)
						queue = append(queue, libFile)
					}
				}
			}
		}
	}

	result := &checkResult{dir: dir, entryPath: entryPath, diags: map[string][]diagnostic{}}
	known := &parser.KnownDeclarations{}
	for _, path := range paths {
		text, ok := read(path)
		if !ok {
			continue
		}
		result.files = append(result.files, fileSource{path, text})
		decls, err := parser.ScanDeclarations(path, text)
		if err != nil {
			result.addError(err, path, text)
			return result
		}
		known.Merge(decls)
	}
	result.known = known
	if len(result.files) == 0 {
		return result
	}
	programs := make([]*parser.Program, len(result.files))
	for i, file := range result.files {
		program, err := parser.ParseWithKnown(file.path, file.text, known)
		if err != nil {
			result.addError(err, file.path, file.text)
			return result
		}
		programs[i] = program
	}
	// Top-level statements belong in the entry file.
	for i := 1; i < len(result.files); i++ {
		for _, stmt := range programs[i].Statements {
			if isDeclaration(stmt) {
				continue
			}
			line, column := parser.StatementPos(stmt)
			result.addError(diag.New(result.files[i].path, result.files[i].text, line, column,
				fmt.Sprintf("This line is in %s, which is not the entry file, so it would never run in order with the rest of the program.", filepath.Base(result.files[i].path)),
				fmt.Sprintf("Move it into %s, or turn it into a task here (to name ...) and call the task from %s.", filepath.Base(entryPath), filepath.Base(entryPath))),
				result.files[i].path, result.files[i].text)
			return result
		}
	}
	result.known = known
	result.program = parser.JoinPrograms(programs[0], programs[1:])
	libList := make([]string, 0, len(libNames))
	for name := range libNames {
		libList = append(libList, name)
	}
	sort.Strings(libList)
	info, err := checker.CheckWithNativeLibs(entryPath, result.files[0].text, result.program, libList, nativeLibs)
	if err != nil {
		// The error names its own file; find that file's text.
		file, text := entryPath, result.files[0].text
		var diagErr *diag.Error
		if errors.As(err, &diagErr) && diagErr.File != "" {
			for _, candidate := range result.files {
				if candidate.path == diagErr.File {
					file, text = candidate.path, candidate.text
				}
			}
		}
		result.addError(err, file, text)
		return result
	}
	result.info = info
	for _, warning := range info.Warnings {
		text := ""
		for _, candidate := range result.files {
			if candidate.path == warning.File {
				text = candidate.text
			}
		}
		result.diags[warning.File] = append(result.diags[warning.File],
			makeDiagnostic(text, warning.Line, warning.Column, 2, warning.What, warning.Fix))
	}
	return result
}

func dirOf(path string) string { return filepath.Dir(path) }

func isDeclaration(stmt parser.Statement) bool {
	switch st := stmt.(type) {
	case *parser.UseStatement, *parser.GroupDecl, *parser.TaskDecl:
		return true
	case *parser.AssignStatement:
		return st.Keep
	}
	return false
}

// addError turns a friendly diag.Error into an LSP diagnostic on
// its file. The message keeps the What and the Fix; the range
// carries the Where.
func (r *checkResult) addError(err error, file, text string) {
	var diagErr *diag.Error
	if errors.As(err, &diagErr) {
		if diagErr.File != "" {
			file = diagErr.File
		}
		if diagErr.Source != "" {
			text = diagErr.Source
		}
		d := makeDiagnostic(text, diagErr.Line, diagErr.Column, 1, diagErr.What, diagErr.Fix)
		d.Data = map[string]any{"what": diagErr.What, "fix": diagErr.Fix}
		r.diags[file] = append(r.diags[file], d)
		return
	}
	r.diags[file] = append(r.diags[file], diagnostic{
		Range:    lspRange{Start: position{0, 0}, End: position{0, 1}},
		Severity: 1, Source: "tricks", Message: err.Error(),
	})
}

// makeDiagnostic builds a diagnostic from a 1-based line and
// rune column, converting the column to UTF-16 code units as LSP
// requires and extending the range over the word there.
func makeDiagnostic(text string, line, column, severity int, what, fix string) diagnostic {
	if line < 1 {
		line = 1
	}
	if column < 1 {
		column = 1
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	lineText := ""
	if line <= len(lines) {
		lineText = lines[line-1]
	}
	runes := []rune(lineText)
	start := utf16Len(runes, column-1)
	endRunes := column - 1
	for endRunes < len(runes) && (isWordRune(runes[endRunes])) {
		endRunes++
	}
	if endRunes == column-1 {
		endRunes++
	}
	end := utf16Len(runes, endRunes)
	message := what
	if fix != "" {
		message += "\nFix: " + fix
	}
	return diagnostic{
		Range: lspRange{
			Start: position{line - 1, start},
			End:   position{line - 1, end},
		},
		Severity: severity, Source: "tricks", Message: message,
	}
}

func utf16Len(runes []rune, count int) int {
	if count > len(runes) {
		count = len(runes)
	}
	if count < 0 {
		count = 0
	}
	return len(utf16.Encode(runes[:count]))
}

func isWordRune(r rune) bool {
	return r == '_' || ('a' <= r && r <= 'z') || ('A' <= r && r <= 'Z') ||
		('0' <= r && r <= '9') || r >= 0x80
}

// uriToPath converts a file:// URI to a filesystem path,
// handling Windows drive URIs (file:///C:/...) and escaping.
func uriToPath(uri string) string {
	parsed, err := url.Parse(uri)
	if err != nil || parsed.Scheme != "file" {
		return ""
	}
	path := parsed.Path
	if unescaped, err := url.PathUnescape(path); err == nil {
		path = unescaped
	}
	// file:///C:/Users/... -> C:\Users\...
	if len(path) >= 3 && path[0] == '/' && path[2] == ':' &&
		(('a' <= path[1] && path[1] <= 'z') || ('A' <= path[1] && path[1] <= 'Z')) {
		path = path[1:]
		return filepath.FromSlash(path)
	}
	return path
}

// pathToURI converts a filesystem path to a file:// URI,
// handling Windows drive paths (C:\... -> file:///C:/...).
func pathToURI(path string) string {
	slash := filepath.ToSlash(path)
	if len(slash) >= 2 && slash[1] == ':' {
		slash = "/" + slash
	}
	segments := strings.Split(slash, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	return "file://" + strings.Join(segments, "/")
}
