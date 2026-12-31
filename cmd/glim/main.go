// Command glim is the Glim compiler and runner.
//
// Phase 1: glim -v / glim --version and help.
// Phase 2 adds: glim run <file.glim>.
package main

import (
	"fmt"
	"os"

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
	default:
		fmt.Fprintf(os.Stderr, "Oops — I don't know the command %q yet.\n", args[0])
		fmt.Fprintln(os.Stderr, "Fix: run `glim --help` to see what Glim can do.")
		return 1
	}
}

func printHelp() {
	fmt.Printf(`Glim %s — Write it like you say it.

Usage:
  glim -v              Print the Glim version
  glim --version       Print the Glim version
  glim --help          Show this help

Coming in the next phases: glim run, glim check, glim show-go,
glim new, glim build, glim test, glim format, glim lsp.
`, version.Version)
}
