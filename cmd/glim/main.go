// Command glim is the Glim compiler and runner.
//
// Phase 1: glim -v / glim --version and help.
// Phase 2: glim run <file.glim>.
// Phase 3: glim check [file.glim], glim show-go [file.glim].
// Phase 4: tasks, groups, failures and standard modules in the
// language; glim new, glim build, glim test, and programs made of
// several files in one folder. run/check/show-go/build accept a
// .glim file or a project folder.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/mubasher-chaudhary/Glim/internal/lsp"
	"github.com/mubasher-chaudhary/Glim/internal/runner"
	"github.com/mubasher-chaudhary/Glim/internal/version"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		printHelp()
		return 0
	}

	switch args[0] {
	case "-v", "--version", "version":
		fmt.Printf("glim %s\n", version.Version)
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
		return upgradeGlim(args[1:])
	case "doctor":
		runner.Doctor(os.Stdout)
		return 0
	case "lsp":
		return lsp.NewServer(os.Stdin, os.Stdout).Serve()
	default:
		fmt.Fprintf(os.Stderr, "Oops — I don't know the command %q yet.\n", args[0])
		fmt.Fprintln(os.Stderr, "Fix: run `glim --help` to see what Glim can do.")
		return 1
	}
}

// runFile implements: glim run [file-or-folder] [args...]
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
		Timing: os.Getenv("GLIM_TIMING") == "1",
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return code
	}
	return code
}

// targetArg picks the file-or-folder for check/show-go/build/test,
// defaulting to the current folder (its glim.info entry, or
// main.glim).
func targetArg(args []string) string {
	if len(args) == 0 {
		return "."
	}
	return args[0]
}

// checkFile implements: glim check [file-or-folder]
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

// showGo implements: glim show-go [file-or-folder]
func showGo(args []string) int {
	goSource, err := runner.ShowGo(targetArg(args))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Print(goSource)
	return 0
}

// newProject implements: glim new <name>
func newProject(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Oops — glim new needs a project name.")
		fmt.Fprintln(os.Stderr, "Fix: write it like: glim new my-app")
		return 1
	}
	path, err := runner.NewProject(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("Created %s with main.glim and glim.info.\n", path)
	fmt.Printf("Run it with:\n  cd %s\n  glim run\n", path)
	return 0
}

// buildProject implements: glim build [file-or-folder]
func buildProject(args []string) int {
	exePath, err := runner.Build(targetArg(args), runner.BuildOptions{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Printf("Built %s\n", exePath)
	return 0
}

// testProject implements: glim test [folder]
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

// formatProject implements: glim format [--check] [file-or-folder]
// and glim format - (or --stdin) to format standard input.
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

// upgradeGlim implements: glim upgrade [--check]
func upgradeGlim(args []string) int {
	checkOnly := false
	for _, arg := range args {
		if arg == "--check" {
			checkOnly = true
		} else {
			fmt.Fprintf(os.Stderr, "Oops — I don't know the upgrade option %q.\n", arg)
			fmt.Fprintln(os.Stderr, "Fix: write it like: glim upgrade --check")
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
	fmt.Printf(`Glim %s — Write it like you say it.

Usage:
  glim new <name>        Create a starter project (main.glim + glim.info)
  glim run [target]      Run a program: a .glim file or a project folder
                         (default: the current folder)
  glim check [target]    Check types without running
  glim show-go [target]  Print the Go code Glim generates
  glim build [target]    Compile a standalone program into build/
  glim test [folder]     Run every *_test.glim file in a folder
  glim format [target]   Format .glim files in place (--check only reports)
  glim lsp               Run the language server (for editors)
  glim upgrade           Download and install the newest Glim (--check only reports)
  glim doctor            Check your Glim install (version, Go, PATH, cache)
  glim -v                Print the Glim version
  glim --version         Print the Glim version
  glim --help            Show this help

Example:
  glim new my-app
  cd my-app
  glim run

A project folder holds main.glim (or the entry named in
glim.info) plus sibling .glim files with tasks, groups and keep
constants. Test files end in _test.glim and use expect checks.

Web servers and concurrency arrived in Phase 5 (use web,
background, together, channels). Editor tools arrived in Phase 6: glim format, glim lsp and
the VS Code extension, so errors appear while typing.
Phase 7 adds glim upgrade, glim doctor and the docs site.
`, version.Version)
}
