// Command glim is the Glim compiler and runner.
//
// Phase 1: glim -v / glim --version and help.
// Phase 2: glim run <file.glim>.
package main

import (
	"fmt"
	"os"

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
	default:
		fmt.Fprintf(os.Stderr, "Oops — I don't know the command %q yet.\n", args[0])
		fmt.Fprintln(os.Stderr, "Fix: run `glim --help` to see what Glim can do.")
		return 1
	}
}

// runFile implements: glim run <file.glim> [args...]
func runFile(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Oops — glim run needs a file to run.")
		fmt.Fprintln(os.Stderr, "Fix: write the file name after run, like: glim run main.glim")
		return 1
	}
	code, err := runner.Run(runner.Options{
		File:   args[0],
		Args:   args[1:],
		Timing: os.Getenv("GLIM_TIMING") == "1",
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return code
	}
	return code
}

func printHelp() {
	fmt.Printf(`Glim %s — Write it like you say it.

Usage:
  glim run <file.glim>   Run a Glim program
  glim -v                Print the Glim version
  glim --version         Print the Glim version
  glim --help            Show this help

Example:
  glim run main.glim

Coming in the next phases: glim check, glim show-go, glim new,
glim build, glim test, glim format, glim lsp.
`, version.Version)
}
