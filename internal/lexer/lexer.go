// Package lexer turns Tricks source text into tokens.
//
// Scope: identifiers, whole and decimal numbers, text with
// [expression] interpolation, keywords for decisions, loops, tasks,
// groups and failures (spec sections 3.2 and 3.7-3.9), yes/no/nothing
// values, comparison and math symbols, brackets, -- comments,
// newlines, and INDENT/DEDENT tokens from the 4-space indentation
// that defines blocks (spec section 2).
//
// Some Phase 4 words stay ordinary names at this level because they
// are also useful variable names: a, has, number, decimal and text
// (as in "to divide a decimal"). The parser recognises them by
// position, so "a User has" and "number from x" still work.
package lexer

import (
	"fmt"
	"github.com/mubasher-chaudhary/Tricks/internal/diag"
	"strings"
	"unicode"
)

// Type identifies a kind of token.
type Type int

const (
	EOF Type = iota
	Newline
	Ident   // a name, e.g. age
	Int     // a whole number, e.g. 16
	Decimal // a decimal number, e.g. 3.14
	String  // text in double quotes, possibly with [interpolation]
	Say     // the say keyword
	Yes     // yes (true is accepted as an alias)
	No      // no (false is accepted as an alias)
	Assign  // =
	Plus    // +
	Minus   // -
	Star    // *
	Slash   // /
	LParen  // (
	RParen  // )

	// Phase 3: blocks, decisions, loops, lists and maps.
	Indent    // block starts (4 more spaces than the line above)
	Dedent    // block ends
	If        // if
	Else      // else
	Then      // then
	Check     // check
	When      // when
	Repeat    // repeat
	For       // for
	In        // in
	To        // to
	While     // while
	Stop      // stop
	Skip      // skip
	Add       // add
	Subtract  // subtract
	Remove    // remove
	From      // from
	Keep      // keep
	As        // as
	Of        // of
	And       // and
	Or        // or
	Not       // not
	Is        // is
	Empty     // empty
	Contains  // contains
	Mod       // mod
	Nothing   // nothing
	NotEqual  // !=
	Greater   // >
	Less      // <
	GreaterEq // >=
	LessEq    // <=
	LBracket  // [
	RBracket  // ]
	Comma     // ,
	Dot       // .

	// Phase 4: tasks, groups, failures, modules and input.
	Give    // give
	Fail    // fail
	Try     // try
	Catch   // catch
	Use     // use
	Ask     // ask
	Expect  // expect
	Returns // returns

	// TUI hex colours: #ff8800, exactly six hex digits.
	Color // a hex colour, e.g. #ff8800

	// TUI utility props: --right, w-30, bg-[#111111]. A prop
	// token is only legal in component prop position (or after
	// prop in a component declaration); anywhere else the
	// parser rejects it in plain words.
	Prop // a utility prop, e.g. w-30 or --right
)

// String returns a short human name for the token type, for errors.
func (t Type) String() string {
	switch t {
	case EOF:
		return "the end of the file"
	case Newline:
		return "the end of the line"
	case Ident:
		return "a name"
	case Int:
		return "a whole number"
	case Decimal:
		return "a decimal number"
	case String:
		return "text"
	case Say:
		return "say"
	case Yes:
		return "yes"
	case No:
		return "no"
	case Assign:
		return "="
	case Plus:
		return "+"
	case Minus:
		return "-"
	case Star:
		return "*"
	case Slash:
		return "/"
	case LParen:
		return "("
	case RParen:
		return ")"
	case Indent:
		return "an indented block"
	case Dedent:
		return "the end of a block"
	case NotEqual:
		return "!="
	case Greater:
		return ">"
	case Less:
		return "<"
	case GreaterEq:
		return ">="
	case LessEq:
		return "<="
	case LBracket:
		return "["
	case RBracket:
		return "]"
	case Comma:
		return ","
	case Dot:
		return "."
	case Color:
		return "a hex colour like #ff8800"
	case Prop:
		return "a utility prop like w-30"
	}
	if name, ok := keywordNames[t]; ok {
		return name
	}
	return "something unexpected"
}

// keywords maps words to token types. Later phases add entries here
// as those features are built. Built-in keywords cannot be task or
// variable names (spec 3.7).
var keywords = map[string]Type{
	"say": Say, "yes": Yes, "no": No, "true": Yes, "false": No,
	"if": If, "else": Else, "then": Then, "check": Check, "when": When,
	"repeat": Repeat, "for": For, "in": In, "to": To, "while": While,
	"stop": Stop, "skip": Skip, "add": Add, "subtract": Subtract,
	"remove": Remove, "from": From, "keep": Keep, "as": As, "of": Of,
	"and": And, "or": Or, "not": Not, "is": Is, "empty": Empty,
	"contains": Contains, "mod": Mod, "nothing": Nothing,
	"give": Give, "fail": Fail, "try": Try, "catch": Catch,
	"use": Use, "ask": Ask, "expect": Expect, "returns": Returns,
}

// keywordNames is the reverse of keywords, for error messages.
var keywordNames = func() map[Type]string {
	names := map[Type]string{}
	for word, typ := range keywords {
		if _, exists := names[typ]; !exists {
			names[typ] = word
		}
	}
	// Prefer the canonical spellings over the true/false aliases.
	names[Yes] = "yes"
	names[No] = "no"
	return names
}()

// Part is one piece of a text literal: either plain text, or an
// interpolated [expression] already lexed into tokens for the parser.
type Part struct {
	Text   string  // plain text; empty when Tokens is set
	Tokens []Token // tokens of the [expression]; nil for plain text
	Line   int     // position of the [ for interpolated parts
	Column int
}

// Token is one lexical unit with its position in the source.
type Token struct {
	Type    Type
	Literal string // source text of the token (decoded text for String)
	Parts   []Part // String only: text and interpolation pieces
	Line    int    // 1-based
	Column  int    // 1-based, in runes
}

// lexer holds the scanning state.
type lexer struct {
	file   string
	source string
	runes  []rune
	pos    int // index into runes
	line   int
	column int
}

// Lex scans source (from file, used in error messages) into tokens.
// The result always ends with an EOF token. On failure it returns a
// *diag.Error in the friendly Where/What/Fix format.
//
// Indentation defines blocks (spec section 2): each nesting level is
// exactly 4 spaces. Lex emits an Indent token when a line is indented
// one level deeper than the line above, and a Dedent token for each
// level a line steps back. Blank lines and comment-only lines do not
// affect indentation, but they still produce a Newline token.
func Lex(file, source string) ([]Token, error) {
	var tokens []Token
	levels := []int{0} // stack of indentation widths, in spaces
	seenCode := false

	lines := strings.SplitAfter(source, "\n")
	for i, raw := range lines {
		lineNo := i + 1
		hasNewline := strings.HasSuffix(raw, "\n")
		line := strings.TrimSuffix(raw, "\n")
		line = strings.TrimSuffix(line, "\r")
		if i == len(lines)-1 && line == "" && !hasNewline {
			break // nothing after the final newline
		}

		trimmed := strings.TrimLeft(line, " ")
		indent := len(line) - len(trimmed)
		if strings.HasPrefix(trimmed, "\t") {
			return nil, diag.New(file, source, lineNo, indent+1,
				"Tricks does not use tab characters for indentation.",
				"Replace the tab with 4 spaces for each level.")
		}
		if trimmed == "" || isCommentLine(trimmed) {
			// Blank or comment-only line: no indentation change.
			if hasNewline {
				tokens = append(tokens, Token{Type: Newline, Literal: "\n", Line: lineNo, Column: len([]rune(line)) + 1})
			}
			continue
		}
		if indent%4 != 0 {
			return nil, diag.New(file, source, lineNo, 1,
				fmt.Sprintf("This line starts with %d spaces, but Tricks blocks use exactly 4 spaces per level.", indent),
				"Indent with 4 spaces for one level, 8 for two, and so on — or remove the extra spaces.")
		}
		if !seenCode && indent > 0 {
			return nil, diag.New(file, source, lineNo, 1,
				"The first line is indented too far. A program starts at the left edge.",
				"Remove the spaces at the start of this line.")
		}
		seenCode = true
		switch current := levels[len(levels)-1]; {
		case indent > current:
			if indent != current+4 {
				return nil, diag.New(file, source, lineNo, 1,
					"This line is indented too far. A block goes one level (4 spaces) deeper than the line above it.",
					fmt.Sprintf("Use %d spaces here, so this line sits one level inside the block above.", current+4))
			}
			levels = append(levels, indent)
			tokens = append(tokens, Token{Type: Indent, Line: lineNo, Column: 1})
		case indent < current:
			for len(levels) > 1 && levels[len(levels)-1] > indent {
				levels = levels[:len(levels)-1]
				tokens = append(tokens, Token{Type: Dedent, Line: lineNo, Column: 1})
			}
			if levels[len(levels)-1] != indent {
				return nil, diag.New(file, source, lineNo, 1,
					"This line does not line up with any block above it.",
					"Use 4 spaces per level, matching the block this line belongs to.")
			}
		}

		lineTokens, err := lexLine(file, source, line, lineNo)
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, lineTokens...)
		if hasNewline {
			tokens = append(tokens, Token{Type: Newline, Literal: "\n", Line: lineNo, Column: len([]rune(line)) + 1})
		}
	}

	lastLine := len(lines)
	for len(levels) > 1 {
		levels = levels[:len(levels)-1]
		tokens = append(tokens, Token{Type: Dedent, Line: lastLine, Column: 1})
	}
	tokens = append(tokens, Token{Type: EOF, Line: lastLine, Column: 1})
	return tokens, nil
}

// isCommentLine reports whether a trimmed line is a comment:
// -- followed by a space, punctuation or the end of the line.
// --right is a utility flag prop, so it is code, not a comment.
func isCommentLine(trimmed string) bool {
	if !strings.HasPrefix(trimmed, "--") {
		return false
	}
	if len(trimmed) == 2 {
		return true
	}
	r := []rune(trimmed)[2]
	return !unicode.IsLetter(r)
}

// lexLine scans one source line (without its newline) into tokens,
// keeping true line/column positions. The EOF token is dropped.
func lexLine(file, source, line string, lineNo int) ([]Token, error) {
	sub := &lexer{file: file, source: source, runes: []rune(line), line: lineNo, column: 1}
	var tokens []Token
	for {
		tok, err := sub.next()
		if err != nil {
			return nil, err
		}
		if tok.Type == EOF {
			return tokens, nil
		}
		tokens = append(tokens, tok)
	}
}

func (l *lexer) errorAt(line, column int, what, fix string) error {
	return diag.New(l.file, l.source, line, column, what, fix)
}

func (l *lexer) peek() rune {
	if l.pos >= len(l.runes) {
		return 0
	}
	return l.runes[l.pos]
}

func (l *lexer) peekAt(offset int) rune {
	if l.pos+offset >= len(l.runes) {
		return 0
	}
	return l.runes[l.pos+offset]
}

func (l *lexer) advance() rune {
	if l.pos >= len(l.runes) {
		return 0
	}
	r := l.runes[l.pos]
	l.pos++
	if r == '\n' {
		l.line++
		l.column = 1
	} else {
		l.column++
	}
	return r
}

// next returns the next token, skipping spaces, carriage returns and
// -- comments. Newlines are significant in Tricks, so they are tokens.
func (l *lexer) next() (Token, error) {
	for {
		switch l.peek() {
		case ' ', '\r':
			l.advance()
		case '\t':
			return Token{}, l.errorAt(l.line, l.column,
				"Tricks does not use tab characters for indentation.",
				"Replace the tab with 4 spaces.")
		case '-':
			if l.peekAt(1) == '-' && unicode.IsLetter(l.peekAt(2)) {
				// --right is a utility flag prop, not a comment.
				// A comment is -- followed by a space (or the end
				// of the line), like: -- a note.
				goto scan
			}
			if l.peekAt(1) == '-' { // -- comment, to the end of the line
				for l.peek() != 0 && l.peek() != '\n' {
					l.advance()
				}
				continue
			}
			goto scan
		default:
			goto scan
		}
	}
scan:
	line, column := l.line, l.column
	r := l.peek()
	switch {
	case r == 0:
		return Token{Type: EOF, Line: line, Column: column}, nil
	case r == '\n':
		l.advance()
		return Token{Type: Newline, Literal: "\n", Line: line, Column: column}, nil
	case r == '-' && l.peekAt(1) == '-' && unicode.IsLetter(l.peekAt(2)):
		return l.scanFlagProp(line, column), nil
	case unicode.IsLetter(r) || r == '_':
		return l.scanWord(line, column)
	case unicode.IsDigit(r):
		return l.scanNumber(line, column)
	case r == '"':
		return l.scanString(line, column)
	case r == '#':
		return l.scanColor(line, column)
	}

	// Two-character comparison symbols.
	twoChar := map[string]Type{"!=": NotEqual, ">=": GreaterEq, "<=": LessEq}
	if typ, ok := twoChar[string([]rune{r, l.peekAt(1)})]; ok {
		l.advance()
		l.advance()
		return Token{Type: typ, Literal: string([]rune{r, l.runes[l.pos-1]}), Line: line, Column: column}, nil
	}
	if r == '=' && l.peekAt(1) == '=' {
		return Token{}, l.errorAt(line, column,
			"Tricks does not use == to compare values.",
			"Use a single = to compare, like: if age = 16")
	}
	if r == '!' {
		return Token{}, l.errorAt(line, column,
			"I don't understand ! on its own here.",
			"Use != for \"not equal\", or the word not, like: if not ready")
	}

	// Single-character symbols.
	symbols := map[rune]Type{
		'=': Assign, '+': Plus, '-': Minus, '*': Star, '/': Slash,
		'(': LParen, ')': RParen, '>': Greater, '<': Less,
		'[': LBracket, ']': RBracket, ',': Comma, '.': Dot,
	}
	if typ, ok := symbols[r]; ok {
		l.advance()
		return Token{Type: typ, Literal: string(r), Line: line, Column: column}, nil
	}

	return Token{}, l.errorAt(line, column,
		fmt.Sprintf("I don't understand the character %q here.", string(r)),
		"Tricks uses words for actions and only = != > < >= <= + - * / ( ) [ ] , . as symbols. Remove this character or check the spelling.")
}

// propPrefixes are the utility-prop families written name-value
// or name-[#hex]: w-30, px-3, bg-blue, bg-[#111111],
// variant-dark, border-rounded, accent-[#5c8aff], dot-green.
// Only these prefixes lex as one prop token, so ordinary code
// keeps its meaning: a-b is still subtraction written tight
// (the parser asks for spaces in prop position), and yes-no
// stays the yes/no type word. An unknown prop like foo-3 in
// prop position is caught by the parser, which lists the real
// props.
var propPrefixes = map[string]bool{
	"w": true, "h": true, "p": true, "px": true, "py": true,
	"m": true, "mx": true, "my": true, "bg": true, "text": true,
	"border": true, "variant": true, "accent": true, "dot": true,
}

func (l *lexer) scanWord(line, column int) (Token, error) {
	start := l.pos
	for {
		r := l.peek()
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			l.advance()
		} else {
			break
		}
	}
	word := string(l.runes[start:l.pos])
	if typ, ok := keywords[word]; ok {
		return Token{Type: typ, Literal: word, Line: line, Column: column}, nil
	}
	// name-value / name-[#hex] utility prop. The value is
	// letters, digits and inner dashes (variant-dark,
	// border-rounded), a number (w-30, px-3, w-full), or a
	// bracketed hex colour (bg-[#111111]). Validation of the
	// value (range, hex digits, colour name) is the parser's,
	// so a bad value gets a prop-shaped error, not a lex error.
	if propPrefixes[word] && l.peek() == '-' {
		next := l.peekAt(1)
		negative := next == '-' && unicode.IsDigit(l.peekAt(2))
		if unicode.IsLetter(next) || unicode.IsDigit(next) || next == '[' || negative {
			l.advance() // -
			if l.peek() == '[' {
				l.advance() // [
				for {
					r := l.peek()
					if r == ']' {
						l.advance()
						break
					}
					if r == 0 || r == '\n' || r == ' ' {
						return Token{}, l.errorAt(line, column,
							"This utility prop is missing its closing ].",
							"Write a bracket colour like: bg-[#111111] — name, dash, then [# plus exactly 6 hex digits plus ].")
					}
					l.advance()
				}
			} else {
				if negative {
					l.advance() // the minus of px--1, so the parser can reject it by name
				}
				for {
					r := l.peek()
					if unicode.IsLetter(r) || unicode.IsDigit(r) {
						l.advance()
						continue
					}
					// An inner dash belongs to the value only
					// when a letter or digit follows it, so
					// w-30 - 5 still subtracts.
					if r == '-' && (unicode.IsLetter(l.peekAt(1)) || unicode.IsDigit(l.peekAt(1))) {
						l.advance()
						continue
					}
					break
				}
			}
			return Token{Type: Prop, Literal: string(l.runes[start:l.pos]), Line: line, Column: column}, nil
		}
	}
	return Token{Type: Ident, Literal: word, Line: line, Column: column}, nil
}

// scanFlagProp scans a --flag utility prop: --right, --left,
// --bold, --center, --dim (the parser judges the name). A
// comment is -- followed by a space, so --right is never a
// comment and -- a note is never a flag.
func (l *lexer) scanFlagProp(line, column int) Token {
	start := l.pos
	l.advance() // -
	l.advance() // -
	for {
		r := l.peek()
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			l.advance()
			continue
		}
		if r == '-' && unicode.IsLetter(l.peekAt(1)) {
			l.advance()
			continue
		}
		break
	}
	return Token{Type: Prop, Literal: string(l.runes[start:l.pos]), Line: line, Column: column}
}

func (l *lexer) scanNumber(line, column int) (Token, error) {
	start := l.pos
	for unicode.IsDigit(l.peek()) {
		l.advance()
	}
	typ := Int
	if l.peek() == '.' {
		if !unicode.IsDigit(l.peekAt(1)) {
			return Token{}, l.errorAt(line, column,
				"This number has a dot with no digits after it.",
				"Write a decimal like 3.14, or remove the dot for a whole number.")
		}
		typ = Decimal
		l.advance() // the dot
		for unicode.IsDigit(l.peek()) {
			l.advance()
		}
	}
	return Token{Type: typ, Literal: string(l.runes[start:l.pos]), Line: line, Column: column}, nil
}

// scanColor scans a hex colour: # followed by exactly six hex
// digits, like #ff8800 or #171717. Hex colours are TUI style
// values (text "hello" in #ff8800, box "Panel" bg #171717);
// anywhere else the parser rejects the token in plain words.
// A # that is not exactly that shape keeps the friendly error:
// Tricks notes are -- comments, not # comments.
func (l *lexer) scanColor(line, column int) (Token, error) {
	start := l.pos
	l.advance() // #
	digits := 0
	for isHexDigit(l.peek()) {
		l.advance()
		digits++
	}
	next := l.peek()
	if digits != 6 || unicode.IsLetter(next) || unicode.IsDigit(next) || next == '_' {
		return Token{}, l.errorAt(line, column,
			"# starts a hex colour, but this is not one: a hex colour is # followed by exactly 6 hex digits (0-9 and a-f).",
			"Write it like: text \"hello\" in #ff8800, or box \"Panel\" bg #171717. Named colours work too (in red, bg blue), and a note is a -- comment, not a # comment.")
	}
	return Token{Type: Color, Literal: string(l.runes[start:l.pos]), Line: line, Column: column}, nil
}

func isHexDigit(r rune) bool {
	return ('0' <= r && r <= '9') || ('a' <= r && r <= 'f') || ('A' <= r && r <= 'F')
}

// scanString scans a double-quoted text literal. Inside it, [expr]
// interpolates an expression and \[ is a literal bracket.
func (l *lexer) scanString(line, column int) (Token, error) {
	l.advance() // opening quote
	var parts []Part
	var text strings.Builder
	flushText := func() {
		if text.Len() > 0 {
			parts = append(parts, Part{Text: text.String()})
			text.Reset()
		}
	}
	for {
		r := l.peek()
		switch {
		case r == 0 || r == '\n':
			return Token{}, l.errorAt(line, l.column,
				`This text is missing its closing quote (").`,
				fmt.Sprintf(`Add a " at the end of line %d.`, line))
		case r == '"':
			l.advance()
			flushText()
			if len(parts) == 0 {
				parts = append(parts, Part{Text: ""})
			}
			return Token{Type: String, Literal: literalText(parts), Parts: parts, Line: line, Column: column}, nil
		case r == '\\':
			escLine, escColumn := l.line, l.column
			l.advance()
			switch e := l.peek(); e {
			case '[':
				text.WriteRune('[')
				l.advance()
			case ']':
				text.WriteRune(']')
				l.advance()
			case '"':
				text.WriteRune('"')
				l.advance()
			case '\\':
				text.WriteRune('\\')
				l.advance()
			case 'n':
				text.WriteRune('\n')
				l.advance()
			case 't':
				text.WriteRune('\t')
				l.advance()
			default:
				return Token{}, l.errorAt(escLine, escColumn,
					fmt.Sprintf(`I don't understand the escape \%s in this text.`, string(e)),
					`Use \[ for a literal bracket, \" for a quote, or \\ for a backslash.`)
			}
		case r == '[':
			part, err := l.scanInterpolation()
			if err != nil {
				return Token{}, err
			}
			flushText()
			parts = append(parts, part)
		default:
			text.WriteRune(r)
			l.advance()
		}
	}
}

// scanInterpolation scans [expression] inside a text literal and lexes
// the expression into tokens, keeping their real line/column.
func (l *lexer) scanInterpolation() (Part, error) {
	line, column := l.line, l.column
	l.advance() // [
	innerStart := l.pos
	depth := 1
	for {
		r := l.peek()
		switch {
		case r == 0 || r == '\n':
			return Part{}, l.errorAt(line, column,
				"This [ inside the text is missing its closing ].",
				"Add a ] after the value, like \"Hello [name]\", or write \\[ for a literal bracket.")
		case r == '"':
			// Skip a nested text literal so brackets inside it don't count.
			l.advance()
			for l.peek() != 0 && l.peek() != '\n' && l.peek() != '"' {
				if l.peek() == '\\' {
					l.advance()
				}
				l.advance()
			}
			if l.peek() == '"' {
				l.advance()
			}
		case r == '[':
			depth++
			l.advance()
		case r == ']':
			depth--
			if depth == 0 {
				inner := string(l.runes[innerStart:l.pos])
				l.advance() // ]
				tokens, err := lexFragment(l.file, l.source, inner, line, column+1)
				if err != nil {
					return Part{}, err
				}
				return Part{Tokens: tokens, Line: line, Column: column}, nil
			}
			l.advance()
		default:
			l.advance()
		}
	}
}

// lexFragment lexes an interpolation expression that starts at the
// given line/column of the original source, so error positions and
// token positions stay truthful.
func lexFragment(file, source, fragment string, line, column int) ([]Token, error) {
	sub := &lexer{
		file:   file,
		source: source,
		runes:  []rune(fragment),
		line:   line,
		column: column,
	}
	var tokens []Token
	for {
		tok, err := sub.next()
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, tok)
		if tok.Type == EOF {
			return tokens, nil
		}
	}
}

// literalText joins the plain-text parts, for the token's Literal.
func literalText(parts []Part) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text)
	}
	return b.String()
}
