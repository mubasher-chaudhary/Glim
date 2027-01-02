// Command tricks is the Tricks compiler and runner.
//
// Phase 1: tricks -v / tricks --version and help.
// Phase 2: tricks run <file.trx>.
// Phase 3: tricks check [file.trx], tricks show-go [file.trx].
// Phase 4: tasks, groups, failures and standard modules in the
// language; tricks new, tricks build, tricks test, and programs made of
// several files in one folder. run/check/show-go/build accept a
// .trx file or a project folder.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/lsp"
	"github.com/mubasher-chaudhary/Tricks/internal/runner"
	"github.com/mubasher-chaudhary/Tricks/internal/tiki"
	"github.com/mubasher-chaudhary/Tricks/internal/version"
)

func main() {
	// The same binary is installed as tiki.exe beside tricks.exe:
	// invoked as "tiki", it is the package manager directly, so
	// `tiki install web` works exactly like pip.
	if name := strings.ToLower(filepath.Base(os.Args[0])); name == "tiki" || name == "tiki.exe" {
		os.Exit(tikiCommand(os.Args[1:]))
	}
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		printHelp()
		return 0
	}

	switch args[0] {
	case "-v", "--version", "version":
		fmt.Printf("tricks %s\n", version.Version)
		return 0
	case "-h", "--help", "help":
		printHelp()
		return 0
	case "run":
		return runFile(args[1:])
	case "check":
		return checkFile(args[1:])
	case "show-go":
		return showGo(args[1:])
	case "new":
		return newProject(args[1:])
	case "build":
		return buildProject(args[1:])
	case "test":
		return testProject(args[1:])
	case "format":
		return formatProject(args[1:])
	case "upgrade":
		return upgradeTricks(args[1:])
	case "doctor":
		runner.Doctor(os.Stdout)
		return 0
	case "tiki":
		return tikiCommand(args[1:])
	case "lsp":
		return lsp.NewServer(os.Stdin, os.Stdout).Serve()
	default:
		fmt.Fprintf(os.Stderr, "Oops — I don't know the command %q yet.\n", args[0])
		fmt.Fprintln(os.Stderr, "Fix: run `tricks --help` to see what Tricks can do.")
		return 1
	}
}

// runFile implements: tricks run [file-or-folder] [args...]
// With no target it runs the project in the current folder.
func runFile(args []string) int {
	target := "."
	rest := args
	if len(args) > 0 {
		target = args[0]
		rest = args[1:]
	}
	code, err := runner.Run(runner.Options{
		File:   target,
		Args:   rest,
		Timing: os.Getenv("TRICKS_TIMING") == "1",
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return code
	}
	return code
}

// targetArg picks the file-or-folder for check/show-go/build/test,
// defaulting to the current folder (its tricks.info entry, or
// main.trx).
func targetArg(args []string) string {
	if len(args) == 0 {
		return "."
	}
	return args[0]
}

// checkFile implements: tricks check [file-or-folder]
func checkFile(args []string) int {
	entry, warnings, err := runner.CheckTargetWarnings(targetArg(args))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	for _, warning := range warnings {
		fmt.Fprintln(os.Stderr, warning)
	}
	fmt.Printf("All good — %s checks out. No type mistakes found.\n", entry)
	return 0
}

// showGo implements: tricks show-go [file-or-folder]
func showGo(args []string) int {
	goSource, err := runner.ShowGo(targetArg(args))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Print(goSource)
	return 0
}

// newProject implements: tricks new <name> [--template web|tui]
func newProject(args []string) int {
	name, template := "", ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--template" {
			if i+1 >= len(args) {
				fmt.Fprintln(os.Stderr, "Oops — --template needs a template name after it.")
				fmt.Fprintln(os.Stderr, "Fix: write it like: tricks new my-api --template web")
				return 1
			}
			i++
			template = args[i]
			continue
		}
		if name == "" {
			name = args[i]
		}
	}
	if name == "" {
		fmt.Fprintln(os.Stderr, "Oops — tricks new needs a project name.")
		fmt.Fprintln(os.Stderr, "Fix: write it like: tricks new my-app, or tricks new my-api --template web")
		return 1
	}
	path, err := runner.NewProjectTemplate(name, template)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("Created %s with main.trx and tricks.info.\n", path)
	if template == "web" {
		fmt.Printf("Run it with:\n  cd %s\n  tiki install web\n  tricks run\nThen open http://localhost:8080/docs\n", path)
	} else if template == "tui" {
		fmt.Printf("Run it with:\n  cd %s\n  tiki install tui\n  tricks run\nThen type a todo, press enter to add it, and q to quit.\n", path)
	} else {
		fmt.Printf("Run it with:\n  cd %s\n  tricks run\n", path)
	}
	return 0
}

// buildProject implements: tricks build [file-or-folder]
func buildProject(args []string) int {
	exePath, err := runner.Build(targetArg(args), runner.BuildOptions{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("Built %s\n", exePath)
	return 0
}

// testProject implements: tricks test [folder]
func testProject(args []string) int {
	_, failed, err := runner.Test(targetArg(args), runner.TestOptions{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if failed > 0 {
		return 1
	}
	return 0
}

// formatProject implements: tricks format [--check] [file-or-folder]
// and tricks format - (or --stdin) to format standard input.
func formatProject(args []string) int {
	checkOnly := false
	target := "."
	for _, arg := range args {
		switch arg {
		case "--check":
			checkOnly = true
		case "-", "--stdin":
			data, err := io.ReadAll(os.Stdin)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			formatted, err := runner.FormatSourceText(string(data))
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			fmt.Print(formatted)
			return 0
		default:
			target = arg
		}
	}
	changed, err := runner.FormatTarget(target, checkOnly)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if checkOnly {
		for _, path := range changed {
			fmt.Printf("Needs formatting: %s\n", path)
		}
		if len(changed) > 0 {
			return 1
		}
		fmt.Println("All files are formatted.")
		return 0
	}
	for _, path := range changed {
		fmt.Printf("Formatted %s\n", path)
	}
	if len(changed) == 0 {
		fmt.Println("Already formatted — nothing to change.")
	}
	return 0
}

// upgradeTricks implements: tricks upgrade [--check]
func upgradeTricks(args []string) int {
	checkOnly := false
	for _, arg := range args {
		if arg == "--check" {
			checkOnly = true
		} else {
			fmt.Fprintf(os.Stderr, "Oops — I don't know the upgrade option %q.\n", arg)
			fmt.Fprintln(os.Stderr, "Fix: write it like: tricks upgrade --check")
			return 1
		}
	}
	if err := runner.Upgrade(runner.UpgradeOptions{CheckOnly: checkOnly}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func printHelp() {
	fmt.Printf(`Tricks %s — Write it like you say it.

Usage:
  tricks new <name>        Create a starter project (main.trx + tricks.info)
                         --template web makes a web API starter,
                         --template tui makes a terminal screen starter
  tricks run [target]      Run a program: a .trx file or a project folder
                         (default: the current folder)
  tricks check [target]    Check types without running
  tricks show-go [target]  Print the Go code Tricks generates
  tricks build [target]    Compile a standalone program into build/
  tricks test [folder]     Run every *_test.trx file in a folder
  tricks format [target]   Format .trx files in place (--check only reports)
  tricks tiki install [lib...]  Install libraries by name (no lib: from tricks.lock)
                         Official libraries (tiki install web, tiki install tui) need no flag;
                         third-party native (Go) libraries need --allow-native
  tricks tiki search <word>     Search the registry for libraries
  tricks tiki list         List installed libraries
  tricks tiki update [lib] Update libraries to the newest registry version
  tricks tiki remove <lib> Remove an installed library
  tricks tiki info <lib>   Show what a library is
  tricks tiki check-lib [folder]  Check a library is ready to publish
  tricks lsp               Run the language server (for editors)
  tricks upgrade           Download and install the newest Tricks (--check only reports)
  tricks doctor            Check your Tricks install (version, Go, PATH, cache)
  tricks -v                Print the Tricks version
  tricks --version         Print the Tricks version
  tricks --help            Show this help

Example:
  tricks new my-app
  cd my-app
  tricks run

A project folder holds main.trx (or the entry named in
tricks.info) plus sibling .trx files with tasks, groups and keep
constants. Test files end in _test.trx and use expect checks.

The standard library (files, json, http, time, math, env, text,
uuid) ships with the language. Official libraries install with
Tiki: tiki install web gives routes, validation and automatic
API docs at /docs, and tiki install tui gives terminal screens
with lists, inputs and tables. Concurrency (background,
together, channels) is built in.
`, version.Version)
}

// tikiCommand implements tricks tiki install/search/list/
// update/remove/info/check-lib. The standalone tiki command
// (installed beside tricks) is this same tool; see
// docs/tiki.md.
func tikiCommand(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Oops — tricks tiki needs a command: install, add, search, list, update, remove, info or check-lib.")
		fmt.Fprintln(os.Stderr, "Fix: write it like: tricks tiki install greet")
		return 1
	}
	opts := tiki.Options{}
	rest := args[1:]
	// --refresh and --allow-native may appear anywhere after the
	// command: fetch a fresh registry index instead of reusing
	// the cached one, and explicitly allow native Go libraries.
	filtered := rest[:0]
	for _, arg := range rest {
		switch arg {
		case "--refresh":
			opts.RegistryRefresh = true
		case "--allow-native":
			opts.AllowNative = true
		default:
			filtered = append(filtered, arg)
		}
	}
	rest = filtered
	switch args[0] {
	case "install":
		if _, err := tiki.Install(opts, rest); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	case "add":
		force := false
		var specs []string
		for _, arg := range rest {
			if arg == "--force" {
				force = true
			} else {
				specs = append(specs, arg)
			}
		}
		if len(specs) != 1 {
			fmt.Fprintln(os.Stderr, "Oops — tricks tiki add needs one component, like @tui/sidebar.")
			fmt.Fprintln(os.Stderr, "Fix: write it like: tricks tiki add @tui/sidebar")
			return 1
		}
		if err := tiki.AddComponent(opts, specs[0], force); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	case "search":
		if len(rest) != 1 {
			fmt.Fprintln(os.Stderr, "Oops — tricks tiki search needs one word to look for.")
			fmt.Fprintln(os.Stderr, "Fix: write it like: tricks tiki search greet")
			return 1
		}
		results, err := tiki.Search(opts, rest[0])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		if len(results) == 0 {
			fmt.Printf("No libraries in the registry match %q yet.\n", rest[0])
			fmt.Println("Fix: try a shorter word, or tricks tiki search with a topic like cli.")
			return 0
		}
		for _, result := range results {
			version := result.Version
			if version == "" {
				version = "prerelease"
			}
			native := ""
			if result.Official {
				native = " [official library — tiki install " + result.Name + "]"
			} else if result.Native {
				native = " [native Go library — install needs --allow-native]"
			}
			fmt.Printf("%s %s — %s%s\n", result.Name, version, result.Description, native)
		}
		fmt.Println("Install one with: tricks tiki install <name>")
		return 0
	case "list":
		entries, err := tiki.List(opts)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		if len(entries) == 0 {
			fmt.Println("No libraries installed in this project yet.")
			fmt.Println("Fix: add one with tricks tiki install <name>, like: tricks tiki install greet")
			return 0
		}
		for _, entry := range entries {
			native := ""
			if entry.Official {
				native = " [official]"
			} else if entry.Native {
				native = " [native]"
			}
			fmt.Printf("%s %s (from %s)%s\n", entry.Name, entry.Version, entry.Source, native)
		}
		return 0
	case "update":
		if len(rest) > 1 {
			fmt.Fprintln(os.Stderr, "Oops — tricks tiki update takes at most one library name.")
			fmt.Fprintln(os.Stderr, "Fix: write it like: tricks tiki update greet, or tricks tiki update for all.")
			return 1
		}
		name := ""
		if len(rest) == 1 {
			name = rest[0]
		}
		if err := tiki.Update(opts, name); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	case "remove":
		if len(rest) != 1 {
			fmt.Fprintln(os.Stderr, "Oops — tricks tiki remove needs one library name.")
			fmt.Fprintln(os.Stderr, "Fix: write it like: tricks tiki remove greet")
			return 1
		}
		if err := tiki.Remove(opts, rest[0]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	case "info":
		if len(rest) != 1 {
			fmt.Fprintln(os.Stderr, "Oops — tricks tiki info needs one library name.")
			fmt.Fprintln(os.Stderr, "Fix: write it like: tricks tiki info greet")
			return 1
		}
		text, err := tiki.Describe(opts, rest[0])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Print(text)
		return 0
	case "check-lib":
		folder, repo, path := ".", "", ""
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--repo":
				if i+1 >= len(rest) {
					fmt.Fprintln(os.Stderr, "Oops — --repo needs owner/repo after it.")
					fmt.Fprintln(os.Stderr, "Fix: write it like: tricks tiki check-lib --repo owner/greet")
					return 1
				}
				i++
				repo = rest[i]
			case "--path":
				if i+1 >= len(rest) {
					fmt.Fprintln(os.Stderr, "Oops — --path needs a folder after it.")
					fmt.Fprintln(os.Stderr, "Fix: write it like: tricks tiki check-lib --path libs/greet")
					return 1
				}
				i++
				path = rest[i]
			default:
				folder = rest[i]
			}
		}
		text, err := tiki.CheckLib(opts, folder, repo, path)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Print(text)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "Oops — I don't know the tiki command %q yet.\n", args[0])
		fmt.Fprintln(os.Stderr, "Fix: the tiki commands are install, add, search, list, update, remove, info and check-lib, like: tricks tiki install greet")
		return 1
	}
}
