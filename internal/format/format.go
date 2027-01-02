// Package format rewrites Tricks source in the canonical style:
// 4-space indentation per block level, consistent spacing around
// operators and commas, at most one blank line in a row, no
// trailing whitespace, and a final newline. Comments and string
// contents are preserved exactly.
//
// The formatter is line-based: it keeps each line's block level
// (which the parser has already validated) and normalises the
// spacing within the line. It refuses source that does not parse,
// so formatting can never change what a program means. Formatting
// is idempotent: format(format(x)) == format(x).
package format

import (
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

// Source formats one .trx file's source. file is the name shown
// in errors. Source that does not parse is refused with the same
// friendly error tricks check would give.
func Source(file, source string) (string, error) {
	if _, err := parser.Parse(file, source); err != nil {
		return "", err
	}
	lines := strings.Split(strings.ReplaceAll(source, "\r\n", "\n"), "\n")

	// Block level of each code line; comment-only lines take the
	// level of the next code line (or the previous one at EOF).
	levels := make([]int, len(lines))
	isCode := make([]bool, len(lines))
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || isCommentLine(trimmed) {
			continue
		}
		isCode[i] = true
		indent := len(line) - len(strings.TrimLeft(line, " "))
		levels[i] = indent / 4
	}
	nextLevel := 0
	for i := len(lines) - 1; i >= 0; i-- {
		if isCode[i] {
			nextLevel = levels[i]
		} else {
			levels[i] = nextLevel
		}
	}

	var out []string
	blankRun := 0
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			blankRun++
			if blankRun == 1 && len(out) > 0 {
				out = append(out, "")
			}
			continue
		}
		blankRun = 0
		out = append(out, strings.Repeat("    ", levels[i])+formatLine(trimmed))
	}
	// Drop trailing blank lines; end with exactly one newline.
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	if len(out) == 0 {
		return "", nil
	}
	return strings.Join(out, "\n") + "\n", nil
}

// token is one piece of a line: a string literal, a comment, a
// name/number, or punctuation. Strings and comments keep their
// exact text.
type token struct {
	text  string
	kind  byte // 's' string, 'c' comment, 'w' word, 'p' punctuation
	unary bool // a minus that negates rather than subtracts
}

func tokenize(line string) []token {
	var toks []token
	i := 0
	for i < len(line) {
		c := line[i]
		switch {
		case c == ' ' || c == '\t':
			i++
		case c == '-' && i+1 < len(line) && line[i+1] == '-' && isCommentStart(line, i):
			toks = append(toks, token{text: strings.TrimRight(line[i:], " \t"), kind: 'c'})
			i = len(line)
		case c == '-' && i+2 < len(line) && line[i+1] == '-' && isWordStart(line[i+2]) && !isDigit(line[i+2]):
			// A utility flag prop: --right, --bold. One word.
			j := i + 2
			for j < len(line) && isWordChar(line[j]) {
				j++
			}
			toks = append(toks, token{text: line[i:j], kind: 'w'})
			i = j
		case c == '#' && i+7 <= len(line) && isHexColor(line[i:i+7]):
			// A hex colour (#171717) is one word token.
			toks = append(toks, token{text: line[i : i+7], kind: 'w'})
			i += 7
		case c == '"':
			j := scanString(line, i)
			toks = append(toks, token{text: line[i:j], kind: 's'})
			i = j
		case isWordStart(c):
			j := i
			for j < len(line) && isWordChar(line[j]) {
				j++
			}
			// A utility prop is one word: w-30, px-3,
			// bg-[#111111], variant-dark, dot-green. A
			// numbered preset name too: use sidebar-01.
			j = scanProp(line, i, j)
			// yes-no is one type word, not yes minus no.
			if line[i:j] == "yes" && strings.HasPrefix(line[j:], "-no") &&
				(j+3 == len(line) || !isWordChar(line[j+3])) {
				j += 3
			}
			// A decimal point belongs to the number: 3.14
			if isDigit(c) && j+1 < len(line) && line[j] == '.' && isDigit(line[j+1]) {
				j++
				for j < len(line) && isDigit(line[j]) {
					j++
				}
			}
			toks = append(toks, token{text: line[i:j], kind: 'w'})
			i = j
		default:
			text := string(c)
			if i+1 < len(line) {
				two := line[i : i+2]
				if two == ">=" || two == "<=" || two == "!=" {
					text = two
				}
			}
			toks = append(toks, token{text: text, kind: 'p'})
			i += len(text)
		}
	}
	// Mark unary minus: at the start, or right after an operator,
	// comma, opening bracket, or a keyword that takes a value.
	for k := range toks {
		if toks[k].text != "-" {
			continue
		}
		if k == 0 {
			toks[k].unary = true
			continue
		}
		prev := toks[k-1]
		if prev.kind == 'p' && prev.text != ")" && prev.text != "]" {
			toks[k].unary = true
		}
		if prev.kind == 'w' && valueKeywords[prev.text] {
			toks[k].unary = true
		}
	}
	return toks
}

// scanString returns the index just past the string starting at
// line[start] (a quote). Interpolation can nest quotes inside
// brackets: "[capitals["France"]]" is one string.
func scanString(line string, start int) int {
	depth := 0
	for j := start + 1; j < len(line); j++ {
		switch line[j] {
		case '\\':
			j++
		case '[':
			depth++
		case ']':
			if depth > 0 {
				depth--
			}
		case '"':
			if depth == 0 {
				return j + 1
			}
			j = scanString(line, j) - 1
		}
	}
	return len(line)
}

var valueKeywords = map[string]bool{
	"say": true, "give": true, "if": true, "while": true,
	"repeat": true, "then": true, "else": true, "return": true,
	"add": true, "subtract": true, "remove": true, "expect": true,
	"not": true, "and": true, "or": true, "mod": true,
	"contains": true, "is": true, "in": true, "to": true,
	"from": true, "needs": true, "when": true, "check": true,
	// TUI component and handler words take a value after them:
	// text -5, progress "Loading" value -5.
	"screen": true, "start": true, "on": true, "key": true,
	"select": true, "submit": true, "title": true, "text": true,
	"box": true, "list": true, "input": true, "confirm": true,
	"table": true, "progress": true, "spinner": true,
	"footer": true, "status": true, "into": true, "value": true,
	"choose": true, "checkboxes": true, "textarea": true, "tab": true,
	"modal": true, "toast": true, "form": true, "log": true,
	"badge": true, "theme": true, "spacer": true, "divider": true,
	"sidebar": true, "section": true, "item": true, "prompt": true,
	"meta": true, "chat": true, "statusbar": true, "accent": true,
	"dot": true, "left": true, "right": true,
	"message": true, "card": true, "content": true,
	"component": true, "prop": true, "placeholder": true,
	"align": true, "border": true, "padding": true, "margin": true,
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isWordStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c >= 0x80 || isDigit(c)
}
func isWordChar(c byte) bool { return isWordStart(c) }

var binaryOps = map[string]bool{
	"=": true, "+": true, "*": true, "/": true,
	">": true, "<": true, ">=": true, "<=": true, "!=": true,
}

// formatLine normalises spacing within one trimmed line.
func formatLine(line string) string {
	toks := tokenize(line)
	var b strings.Builder
	for i, tok := range toks {
		if i > 0 && tok.kind == 'c' {
			b.WriteString("  ")
		} else if i > 0 && spaceBetween(toks[i-1], tok) {
			b.WriteByte(' ')
		}
		b.WriteString(tok.text)
	}
	return b.String()
}

func spaceBetween(prev, cur token) bool {
	if cur.kind == 'c' {
		return true // two spaces would be nicer; one is canonical here
	}
	if cur.text == "," || cur.text == ")" || cur.text == "]" || cur.text == "." {
		return false
	}
	if prev.text == "(" || prev.text == "[" || prev.text == "." {
		return false
	}
	if prev.text == "," {
		return true
	}
	if cur.text == "[" {
		// Indexing hugs its value: todos[1]. A list literal after
		// an operator or keyword keeps its space: = [1, 2].
		if prev.kind == 'w' && !valueKeywords[prev.text] && !isTypeWord(prev.text) {
			return false
		}
		if prev.kind == 's' || prev.text == "]" || prev.text == ")" {
			return false
		}
		return true
	}
	if cur.text == "(" {
		// Grouping after an operator/keyword; hugs a value.
		return prev.kind == 'p' || (prev.kind == 'w' && valueKeywords[prev.text])
	}
	if binaryOps[cur.text] || binaryOps[prev.text] {
		return true
	}
	if cur.text == "-" {
		if prev.text == "-" {
			return true // a - -b must not become a comment
		}
		return !cur.unary || prev.kind != 'p'
	}
	if prev.text == "-" {
		return !prev.unary
	}
	return true
}

func isTypeWord(s string) bool {
	switch s {
	case "number", "decimal", "text", "list", "map", "of":
		return true
	}
	return false
}

func isHexColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, c := range s[1:] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

// isCommentStart reports whether the -- at line[i] starts a
// comment: -- followed by a space, punctuation or the end of
// the line. --right is a utility flag prop, not a comment.
func isCommentStart(line string, i int) bool {
	if i+2 >= len(line) {
		return true
	}
	c := line[i+2]
	return !(c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z'))
}

func isCommentLine(trimmed string) bool {
	return strings.HasPrefix(trimmed, "--") && isCommentStart(trimmed, 0)
}

var propPrefixes = map[string]bool{
	"w": true, "h": true, "p": true, "px": true, "py": true,
	"m": true, "mx": true, "my": true, "bg": true, "text": true,
	"border": true, "variant": true, "accent": true, "dot": true,
}

var presetBases = map[string]bool{
	"sidebar": true, "prompt": true, "message": true,
	"card": true, "statusbar": true,
}

// scanProp extends a word token over a utility prop value
// (w-30, bg-[#111111]) or a numbered preset suffix
// (sidebar-01), returning the new end index. Ordinary
// subtraction (a-b) is untouched: only known prop prefixes
// and preset bases join.
func scanProp(line string, start, end int) int {
	word := line[start:end]
	if end >= len(line) {
		return end
	}
	if propPrefixes[word] {
		if strings.HasPrefix(line[end:], "-[") {
			if close := strings.IndexByte(line[end:], ']'); close >= 0 {
				return end + close + 1
			}
			return end
		}
		if line[end] == '-' && end+1 < len(line) &&
			(isWordChar(line[end+1]) && !isDigit(line[start])) {
			j := end + 1
			if line[j] == '-' {
				j++
			}
			for j < len(line) && isWordChar(line[j]) {
				j++
			}
			return j
		}
	}
	if presetBases[word] && line[end] == '-' && end+1 < len(line) && isDigit(line[end+1]) {
		j := end + 1
		for j < len(line) && isDigit(line[j]) {
			j++
		}
		return j
	}
	return end
}
