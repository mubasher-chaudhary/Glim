// Package diag formats Tricks's friendly error messages.
//
// Every error follows the standard from spec section 6.5: Where it
// happened, What happened, and How to fix it, for example:
//
//	Oops — problem in main.trx on line 4:
//	    name = "Ali
//	            ^
//	This text is missing its closing quote (").
//	Fix: Add a " at the end of line 4.
package diag

import (
	"fmt"
	"strings"
)

// Error is one friendly Tricks error pointing at a place in a .trx file.
type Error struct {
	File   string // file name shown to the user, e.g. "main.trx"
	Line   int    // 1-based line number
	Column int    // 1-based column number, 0 if unknown
	Source string // the full source text, used to show the offending line
	What   string // what happened, in plain English
	Fix    string // how to fix it
}

// Error returns the formatted three-part message.
func (e *Error) Error() string {
	var b strings.Builder
	file := e.File
	if file == "" {
		file = "your program"
	}
	if e.Line > 0 {
		fmt.Fprintf(&b, "Oops — problem in %s on line %d:\n", file, e.Line)
		if line := sourceLine(e.Source, e.Line); line != "" {
			fmt.Fprintf(&b, "    %s\n", line)
			if e.Column > 0 {
				fmt.Fprintf(&b, "    %s^\n", strings.Repeat(" ", e.Column-1))
			}
		}
	} else {
		fmt.Fprintf(&b, "Oops — problem in %s:\n", file)
	}
	fmt.Fprintf(&b, "%s\n", e.What)
	if e.Fix != "" {
		fmt.Fprintf(&b, "Fix: %s\n", e.Fix)
	}
	return strings.TrimRight(b.String(), "\n")
}

// sourceLine returns the 1-based line from source, without trailing
// carriage returns, or "" if it does not exist.
func sourceLine(source string, line int) string {
	if source == "" || line < 1 {
		return ""
	}
	lines := strings.Split(source, "\n")
	if line > len(lines) {
		return ""
	}
	return strings.TrimRight(lines[line-1], "\r")
}

// New builds an Error. It is a small helper so call sites stay readable.
func New(file, source string, line, column int, what, fix string) *Error {
	return &Error{
		File:   file,
		Line:   line,
		Column: column,
		Source: source,
		What:   what,
		Fix:    fix,
	}
}
