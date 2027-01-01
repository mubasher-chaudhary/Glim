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
	"strconv"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/codegen"
	"github.com/mubasher-chaudhary/Tricks/internal/diag"
	"github.com/mubasher-chaudhary/Tricks/internal/parser"
	"github.com/mubasher-chaudhary/Tricks/internal/version"
)

// ProjectInfo is a parsed tricks.info file (spec section 5):
//
//	name "my-app"
//	version "1.0.0"
//	tricks "1"
//	entry "main.trx"
type ProjectInfo struct {
	Name    string
	Version string
	Tricks    string
	Entry   string
	Path    string // where it was read from
}

// ParseProjectInfo parses tricks.info content. Each line is a key
// and a quoted value; blank lines and -- comments are skipped.
func ParseProjectInfo(path string, content []byte) (*ProjectInfo, error) {
	info := &ProjectInfo{Path: path}
	seen := map[string]bool{}
	for index, raw := range strings.Split(string(content), "\n") {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "--") {
			continue
		}
		key, rest, found := strings.Cut(line, " ")
		rest = strings.TrimSpace(rest)
		if !found || rest == "" {
			return nil, diag.New(path, string(content), index+1, 1,
				fmt.Sprintf("This tricks.info line does not say a value: %s", line),
				"Write each line as a key and a quoted value, like: name \"my-app\"")
		}
		value := rest
		if strings.HasPrefix(rest, "\"") {
			unquoted, err := strconv.Unquote(rest)
			if err != nil {
				return nil, diag.New(path, string(content), index+1, len(key)+2,
					"This value's quotes do not close properly.",
					"Write the value in double quotes, like: name \"my-app\"")
			}
			value = unquoted
		}
		if seen[key] {
			return nil, diag.New(path, string(content), index+1, 1,
				fmt.Sprintf("tricks.info says %s twice.", key),
				"Keep one line for each key: name, version, tricks, entry.")
		}
		seen[key] = true
		switch key {
		case "name":
			info.Name = value
		case "version":
			info.Version = value
		case "tricks":
			info.Tricks = value
		case "entry":
			info.Entry = value
		default:
			return nil, diag.New(path, string(content), index+1, 1,
				fmt.Sprintf("I don't know the tricks.info key %q.", key),
				"The keys are name, version, tricks and entry, like: entry \"main.trx\"")
		}
	}
	if info.Entry != "" {
		if filepath.IsAbs(info.Entry) || !strings.HasSuffix(info.Entry, ".trx") ||
			strings.Contains(info.Entry, "..") {
			return nil, diag.New(path, string(content), 1, 1,
				fmt.Sprintf("The entry %q is not a .trx file in this project.", info.Entry),
				"Name the entry file in this folder, like: entry \"main.trx\"")
		}
	}
	return info, nil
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
}

func (p *project) entrySource() []byte {
	return p.files[0].source
}

// generate transpiles the program to Go, checking it first.
func (p *project) generate() (string, error) {
	return codegen.Generate(p.entryPath, string(p.entrySource()), p.program)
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
	return CacheKeyForFiles(version.Version, files)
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

// loadFiles reads, parses and joins the entry and sibling files.
func loadFiles(target, dir, entryPath string, info *ProjectInfo, siblingPaths []string) (*project, error) {
	paths := append([]string{entryPath}, siblingPaths...)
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
	}
	proj.name = proj.defaultName()
	return proj, nil
}

// isDeclaration reports whether a top-level statement may live in
// a non-entry file: use lines, groups, tasks and keep constants.
func isDeclaration(stmt parser.Statement) bool {
	switch st := stmt.(type) {
	case *parser.UseStatement, *parser.GroupDecl, *parser.TaskDecl:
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
	if err := os.WriteFile(filepath.Join(name, "main.trx"), []byte(main), 0o644); err != nil {
		return "", fmt.Errorf("Oops — I could not write main.trx in %q: %w", name, err)
	}
	info := fmt.Sprintf("name %q\nversion \"0.1.0\"\ntricks %q\nentry \"main.trx\"\n", base, version.Version)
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
	if err := compileGoFile(goPath, cacheRoot, goFile, exePath, proj.entryPath, false); err != nil {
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
