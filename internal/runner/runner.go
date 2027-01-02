// Package runner transpiles a Tricks program to Go, compiles it with
// the Go toolchain, caches the compiled program, and runs it. A
// program is one .trx file or a project folder of files
// (project.go).
//
// The cache key is a hash of the Tricks version and the exact source
// of every file in the program, so running an unchanged program
// again reuses the compiled binary instead of recompiling. Go's
// own build cache is kept in a stable folder too, which makes
// first runs of changed programs faster.
package runner

import (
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
	"time"

	"github.com/mubasher-chaudhary/Tricks/internal/checker"
	"github.com/mubasher-chaudhary/Tricks/internal/tiki"
)

// Options controls one tricks run. The zero value is usable: it reads
// the real cache folder, finds Go automatically, and uses the
// process's standard streams.
type Options struct {
	File      string    // the .trx file or project folder to run
	Args      []string  // arguments passed to the program
	Stdin     io.Reader // defaults to os.Stdin
	Stdout    io.Writer // defaults to os.Stdout
	Stderr    io.Writer // defaults to os.Stderr
	CacheRoot string    // defaults to <user cache>/Tricks; tests override it
	GoPath    string    // defaults to FindGo(); tests override it
	Timing    bool      // print elapsed time and cached/fresh to Stderr
	WorkDir   string    // folder the program runs in; defaults to the project folder
	Race      bool      // build with Go's race detector (tricks test)
}

// CacheKey identifies one compiled program: the Tricks version plus the
// exact source bytes. Any change to either means a fresh compile.
func CacheKey(tricksVersion string, source []byte) string {
	hash := sha256.New()
	hash.Write([]byte(tricksVersion))
	hash.Write([]byte{0})
	hash.Write(source)
	return hex.EncodeToString(hash.Sum(nil))
}

// DefaultCacheRoot is where compiled programs and Go's build cache
// live: os.UserCacheDir()/Tricks (for example
// %LOCALAPPDATA%\Tricks on Windows, ~/.cache/Tricks on Linux).
func DefaultCacheRoot() (string, error) {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("could not find your cache folder: %w", err)
	}
	return filepath.Join(cacheDir, "Tricks"), nil
}

// ProgramPath is the cached executable for a cache key.
func ProgramPath(cacheRoot, key string) string {
	name := "program"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(cacheRoot, key, name)
}

// goExeName is the Go compiler's file name on this system.
func goExeName() string {
	if runtime.GOOS == "windows" {
		return "go.exe"
	}
	return "go"
}

// FindGo locates the Go toolchain, in this order:
//
//  1. the TRICKS_GO environment variable
//  2. go/bin/go next to the tricks executable (installer-downloaded Go)
//  3. go on the PATH
//  4. common install locations
func FindGo() (string, error) {
	if fromEnv := os.Getenv("TRICKS_GO"); fromEnv != "" {
		if isExecutableFile(fromEnv) {
			return fromEnv, nil
		}
		return "", fmt.Errorf("TRICKS_GO is set to %q, but that is not a Go program I can run.\nFix: point TRICKS_GO at your go binary, or unset it and let Tricks find Go itself.", fromEnv)
	}

	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		bundled := filepath.Join(filepath.Dir(exe), "go", "bin", goExeName())
		if isExecutableFile(bundled) {
			return bundled, nil
		}
	}

	if onPath, err := exec.LookPath("go"); err == nil {
		return onPath, nil
	}

	for _, candidate := range commonGoLocations() {
		if isExecutableFile(candidate) {
			return candidate, nil
		}
	}

	return "", fmt.Errorf("Tricks needs Go to compile your program, but I could not find it.\n" +
		"Fix: install Go from https://go.dev/dl/, or reinstall Tricks and let the installer download Go for you.")
}

// commonGoLocations lists where Go usually lives when it is not on
// the PATH.
func commonGoLocations() []string {
	var locations []string
	if runtime.GOOS == "windows" {
		locations = append(locations, `C:\Program Files\Go\bin\go.exe`)
		if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
			locations = append(locations, filepath.Join(localAppData, "Programs", "Go", "bin", "go.exe"))
		}
		return locations
	}
	locations = append(locations, "/usr/local/go/bin/go")
	if home, err := os.UserHomeDir(); err == nil {
		locations = append(locations, filepath.Join(home, ".local", "go", "bin", "go"))
	}
	return locations
}

func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return info.Mode()&0o111 != 0
}

// Run executes a Tricks program (one file or a project folder) and
// returns the program's exit code. A non-nil error means Tricks
// itself could not run the program (missing file, Tricks error in
// the source, no Go, compile failure).
func Run(opts Options) (int, error) {
	proj, err := loadProject(opts.File)
	if err != nil {
		return 1, err
	}
	return runProject(proj, opts)
}

// runProject compiles (or reuses the cached compile of) a loaded
// program and runs it.
func runProject(proj *project, opts Options) (int, error) {
	start := time.Now()
	if opts.Stdin == nil {
		opts.Stdin = os.Stdin
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}

	// Generate runs the strict type checker first, so a type
	// mistake stops the run with the friendly Tricks error.
	goSource, err := proj.generate()
	if err != nil {
		return 1, err
	}

	cacheRoot, err := resolveCacheRoot(opts.CacheRoot)
	if err != nil {
		return 1, err
	}
	key := proj.cacheKey()
	if opts.Race {
		// A race-detector build is a different program from
		// the plain one, so it caches separately.
		key += "-race"
	}
	exePath := ProgramPath(cacheRoot, key)

	cached := isExecutableFile(exePath)
	if !cached {
		goPath, err := resolveGoPath(opts.GoPath)
		if err != nil {
			return 1, err
		}
		dir := filepath.Dir(exePath)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return 1, fmt.Errorf("could not create the Tricks cache folder %q: %w", dir, err)
		}
		goFile := filepath.Join(dir, "main.go")
		if err := os.WriteFile(goFile, []byte(goSource), 0o644); err != nil {
			return 1, fmt.Errorf("could not write the generated Go code: %w", err)
		}
		if err := compileGoFile(goPath, cacheRoot, goFile, exePath, proj.entryPath, opts.Race, proj.native); err != nil {
			return 1, err
		}
	}

	cmd := exec.Command(exePath, opts.Args...)
	cmd.Stdin = opts.Stdin
	cmd.Stdout = opts.Stdout
	cmd.Stderr = opts.Stderr
	// The program runs in its project folder, not the caller's
	// folder, so relative file paths (account.json, index.html)
	// resolve next to the .trx files no matter where tricks run
	// was typed. An explicit WorkDir still wins.
	cmd.Dir = opts.WorkDir
	if cmd.Dir == "" {
		if abs, err := filepath.Abs(proj.dir); err == nil {
			cmd.Dir = abs
		} else {
			cmd.Dir = proj.dir
		}
	}
	runErr := cmd.Run()

	if opts.Timing {
		kind := "fresh compile"
		if cached {
			kind = "cached"
		}
		fmt.Fprintf(opts.Stderr, "tricks: %s (%s)\n", time.Since(start).Round(time.Millisecond), kind)
	}

	if runErr != nil {
		if exitErr, ok := runErr.(*exec.ExitError); ok {
			return exitErr.ExitCode(), nil
		}
		return 1, fmt.Errorf("Oops — I could not start your program: %w", runErr)
	}
	return 0, nil
}

// resolveGoPath is the configured Go path, or FindGo's answer.
func resolveGoPath(configured string) (string, error) {
	if configured != "" {
		return configured, nil
	}
	return FindGo()
}

// resolveCacheRoot is the configured cache root, or the default.
func resolveCacheRoot(configured string) (string, error) {
	if configured != "" {
		return configured, nil
	}
	return DefaultCacheRoot()
}

// compileGoFile builds one generated Go file to exePath with a
// persistent Go build cache. It builds to a temporary name, then
// renames, so an interrupted build never leaves a half-written
// program behind. With race set it builds with Go's race
// detector, which needs cgo and a C compiler; tricks test probes
// for that first and falls back gracefully without it.
func compileGoFile(goPath, cacheRoot, goFile, exePath, label string, race bool, native []nativeBuildLib) error {
	// Absolute paths: a native build runs go build inside the
	// compile folder (where go.mod lives), and relative file
	// arguments would resolve against the wrong folder.
	if abs, err := filepath.Abs(goFile); err == nil {
		goFile = abs
	}
	if abs, err := filepath.Abs(exePath); err == nil {
		exePath = abs
	}
	tmpExe := fmt.Sprintf("%s.tmp-%d", exePath, os.Getpid())
	args := []string{"build"}
	if race {
		args = append(args, "-race")
	}
	args = append(args, "-o", tmpExe, goFile)
	build := exec.Command(goPath, args...)
	cgo := "CGO_ENABLED=0"
	if race {
		cgo = "CGO_ENABLED=1"
	}
	build.Env = append(os.Environ(),
		"GOCACHE="+filepath.Join(cacheRoot, "go-build-cache"),
		cgo,
		"GOTOOLCHAIN=local",
	)
	if len(native) > 0 {
		// Native libraries build as replaced local modules,
		// fully offline: no proxy, no sum database, no network.
		compileDir := filepath.Dir(goFile)
		if err := writeNativeGoMod(compileDir, native); err != nil {
			return err
		}
		build.Dir = compileDir
		build.Env = append(build.Env,
			"GOFLAGS=-mod=mod",
			"GOPROXY=off",
			"GOSUMDB=off",
			"GO111MODULE=on",
		)
	} else {
		removeGeneratedGoMod(filepath.Dir(goFile))
	}
	var buildOutput strings.Builder
	build.Stdout = &buildOutput
	build.Stderr = &buildOutput
	if err := build.Run(); err != nil {
		os.Remove(tmpExe)
		return fmt.Errorf("Oops — Go could not compile the code Tricks generated from %s.\n%s\n"+
			"If your Tricks program looks correct, this is a Tricks bug — please report it with your .trx file. "+
			"The generated Go is at %s.", label, strings.TrimSpace(buildOutput.String()), goFile)
	}
	if err := os.Rename(tmpExe, exePath); err != nil {
		os.Remove(tmpExe)
		if isExecutableFile(exePath) {
			return nil // another tricks run compiled it first
		}
		return fmt.Errorf("could not save the compiled program to %q: %w", exePath, err)
	}
	return nil
}

// writeNativeGoMod writes the go.mod that lets the generated
// program import each native library's Go package from its
// installed folder. Replace paths are absolute and quoted, so a
// project under a folder with spaces (C:\\Users\\Mubasher
// Developer\\...) builds correctly.
//
// A library with vendored dependencies (go/vendor/modules.txt,
// the official tui library's Bubble Tea tree) also gets a
// require and a replace for every vendored module. The build
// then resolves every import from disk with GOPROXY=off:
// nothing is downloaded, and the vendored code is exactly what
// tricks.lock's checksum pinned at install time. The go
// directive is the newest of 1.22 and each library's declared
// go version, so a vendored dependency needing a newer Go
// still builds.
//
// A replace target must be a module folder holding a go.mod,
// which a standard go mod vendor tree does not have (vendor
// strips them). So a vendored module whose folder already
// holds a go.mod is replaced in place, and any other vendored
// module is first materialised under
// <compileDir>/.tricks-vendor/<module path> — hardlinked where
// the filesystem allows, copied where it does not — with a
// generated go.mod declaring the module, and the replace
// points there. The installed library folder is never written
// to, so its checksum stays valid.
func writeNativeGoMod(compileDir string, native []nativeBuildLib) error {
	sorted := append([]nativeBuildLib(nil), native...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })

	type requirement struct{ path, version, replaceDir string }
	var requirements []requirement
	seenModules := map[string]string{} // vendored module -> library that vendors it
	goVersion := "1.22"
	// Clear any vendor tree materialised for an earlier build
	// in this folder, so a changed library cannot leave stale
	// modules behind. This folder is Tricks-generated only.
	vendorRoot := filepath.Join(compileDir, ".tricks-vendor")
	if err := os.RemoveAll(vendorRoot); err != nil {
		return fmt.Errorf("could not clear the generated vendor folder %q: %w", vendorRoot, err)
	}
	for _, lib := range sorted {
		goDir := filepath.Join(lib.Dir, "go")
		requirements = append(requirements, requirement{
			path: "tiki.local/" + lib.Name, version: "v0.0.0", replaceDir: goDir,
		})
		if version := tiki.NativeGoVersion(goDir); compareGoVersions(version, goVersion) > 0 {
			goVersion = version
		}
		vendored, err := tiki.VendoredModules(goDir)
		if err != nil {
			return err
		}
		for _, module := range vendored {
			if other, exists := seenModules[module.Path]; exists {
				return fmt.Errorf("Oops — the libraries %s and %s both vendor the Go module %s, so the build cannot tell which copy to use.\nFix: use one of the two libraries, or ask their authors to agree on the vendored dependency.", other, lib.Name, module.Path)
			}
			seenModules[module.Path] = lib.Name
			moduleDir := filepath.Join(goDir, "vendor", filepath.FromSlash(module.Path))
			replaceDir := moduleDir
			if _, err := os.Stat(filepath.Join(moduleDir, "go.mod")); err != nil {
				// Standard vendor tree: no go.mod in the
				// module folder, so materialise one.
				replaceDir = filepath.Join(vendorRoot, filepath.FromSlash(module.Path))
				libGoVersion := tiki.NativeGoVersion(goDir)
				if libGoVersion == "" {
					libGoVersion = "1.22"
				}
				if err := materialiseVendoredModule(moduleDir, replaceDir, module.Path, libGoVersion); err != nil {
					return err
				}
			}
			requirements = append(requirements, requirement{
				path: module.Path, version: module.Version,
				replaceDir: replaceDir,
			})
		}
	}
	sort.Slice(requirements, func(i, j int) bool { return requirements[i].path < requirements[j].path })

	var b strings.Builder
	b.WriteString("// Code generated by Tricks. DO NOT EDIT.\n")
	b.WriteString("module tricks.local/program\n\n")
	fmt.Fprintf(&b, "go %s\n\n", goVersion)
	b.WriteString("require (\n")
	for _, req := range requirements {
		fmt.Fprintf(&b, "\t%s %s\n", req.path, req.version)
	}
	b.WriteString(")\n\n")
	for _, req := range requirements {
		abs, err := filepath.Abs(req.replaceDir)
		if err != nil {
			abs = req.replaceDir
		}
		fmt.Fprintf(&b, "replace %s => %s\n", req.path,
			strconv.Quote(filepath.ToSlash(abs)))
	}
	path := filepath.Join(compileDir, "go.mod")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		return fmt.Errorf("could not write the generated go.mod to %q: %w", path, err)
	}
	return nil
}

// materialiseVendoredModule copies one vendored module folder
// to dest (hardlinking files where possible) and writes the
// go.mod a replace target needs. Only the module's own files
// are copied; the copy is build scratch, regenerated by
// writeNativeGoMod on every compile.
func materialiseVendoredModule(src, dest, modulePath, goVersion string) error {
	err := filepath.WalkDir(src, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dest, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("Oops — the vendored module %s contains a link (%s), which Tiki does not install.\nFix: reinstall the library so its vendor tree is plain files.", modulePath, rel)
		}
		if err := os.Link(path, target); err == nil {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		return fmt.Errorf("could not prepare the vendored module %s for the build: %w", modulePath, err)
	}
	goMod := "// Code generated by Tricks. DO NOT EDIT.\n" +
		"module " + modulePath + "\n\ngo " + goVersion + "\n"
	if err := os.WriteFile(filepath.Join(dest, "go.mod"), []byte(goMod), 0o644); err != nil {
		return fmt.Errorf("could not write the generated go.mod for the vendored module %s: %w", modulePath, err)
	}
	return nil
}

// compareGoVersions compares two go directive versions
// ("1.22", "1.23.0"): negative when a is older, positive when
// a is newer, zero when they match or either is unreadable.
func compareGoVersions(a, b string) int {
	parse := func(version string) []int {
		var parts []int
		for _, piece := range strings.Split(version, ".") {
			number, err := strconv.Atoi(piece)
			if err != nil {
				return nil
			}
			parts = append(parts, number)
		}
		return parts
	}
	left, right := parse(a), parse(b)
	if left == nil || right == nil {
		return 0
	}
	for i := 0; i < len(left) || i < len(right); i++ {
		var l, r int
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		if l != r {
			return l - r
		}
	}
	return 0
}

// removeGeneratedGoMod deletes a go.mod Tricks generated for an
// earlier native build in this folder, so a pure program keeps
// the exact pre-native compile path. A go.mod without the
// generated marker is the user's and stays.
func removeGeneratedGoMod(compileDir string) {
	path := filepath.Join(compileDir, "go.mod")
	data, err := os.ReadFile(path)
	if err == nil && strings.HasPrefix(string(data), "// Code generated by Tricks.") {
		os.Remove(path)
		os.RemoveAll(filepath.Join(compileDir, ".tricks-vendor"))
	}
}

// readSource reads a .trx file with a friendly error when missing.
func readSource(file string) ([]byte, error) {
	source, err := os.ReadFile(file)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("Oops — I can't find the file %q.\nFix: check the name and folder, then try again. Tricks files end in .trx, like main.trx.", file)
		}
		return nil, fmt.Errorf("Oops — I could not read %q: %w", file, err)
	}
	return source, nil
}

// CheckFile parses and type-checks a program (one file or a
// project folder) without running it (tricks check). A nil error
// means the program is good to run.
func CheckFile(file string) error {
	_, err := CheckTarget(file)
	return err
}

// CheckTarget is CheckFile that also returns the entry file it
// checked, for the success message.
func CheckTarget(target string) (string, error) {
	entry, _, err := CheckTargetWarnings(target)
	return entry, err
}

// CheckTargetWarnings is CheckTarget that also returns the
// checker's non-fatal warnings (spec 6.4: background or together
// blocks that change shared values), formatted for printing.
// tricks check prints them; they never stop a run or a build.
func CheckTargetWarnings(target string) (string, []string, error) {
	proj, err := loadProject(target)
	if err != nil {
		return "", nil, err
	}
	info, err := checker.CheckWithNativeLibs(proj.entryPath, string(proj.entrySource()), proj.program, proj.libs, proj.checkerNativeLibs())
	if err != nil {
		return proj.entryPath, nil, err
	}
	warnings := make([]string, len(info.Warnings))
	for i, warning := range info.Warnings {
		warnings[i] = warning.String()
	}
	return proj.entryPath, warnings, nil
}

// ShowGo returns the Go code a program transpiles to
// (tricks show-go), after the same checks tricks run does.
func ShowGo(file string) (string, error) {
	proj, err := loadProject(file)
	if err != nil {
		return "", err
	}
	return proj.generate()
}
