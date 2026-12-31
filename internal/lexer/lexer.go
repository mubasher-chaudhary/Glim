// Package lexer turns Glim source text into tokens.
//
// Phase 2 scope: identifiers, whole and decimal numbers, text with
// [expression] interpolation, the say keyword, yes/no values,
// = + - * / ( ), -- comments, and newlines. Later phases add more
// keywords and symbols to the tables below; the shape of Token does
// not need to change.
package lexer

import (
	"fmt"
	"github.com/mubasher-chaudhary/Glim/internal/diag"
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
	}
	return "something unexpected"
}

// keywords maps words to token types. Later phases add entries here
// (if, else, for, to, give, use, ...) as those features are built.
var keywords = map[string]Type{
	"say":   Say,
	"yes":   Yes,
	"no":    No,
	"true":  Yes,
	"false": No,
}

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
func Lex(file, source string) ([]Token, error) {
	l := &lexer{file: file, source: source, runes: []rune(source), line: 1, column: 1}
	var tokens []Token
	for {
		tok, err := l.next()
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, tok)
		if tok.Type == EOF {
			return tokens, nil
		}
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
// -- comments. Newlines are significant in Glim, so they are tokens.
func (l *lexer) next() (Token, error) {
	for {
		switch l.peek() {
		case ' ', '\r':
			l.advance()
		case '\t':
			return Token{}, l.errorAt(l.line, l.column,
				"Glim does not use tab characters for indentation.",
				"Replace the tab with 4 spaces.")
		case '-':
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
	case unicode.IsLetter(r) || r == '_':
		return l.scanWord(line, column), nil
	case unicode.IsDigit(r):
		return l.scanNumber(line, column)
	case r == '"':
		return l.scanString(line, column)
	}

	// Single-character symbols.
	symbols := map[rune]Type{
		'=': Assign, '+': Plus, '-': Minus, '*': Star, '/': Slash,
		'(': LParen, ')': RParen,
	}
	if typ, ok := symbols[r]; ok {
		l.advance()
		return Token{Type: typ, Literal: string(r), Line: line, Column: column}, nil
	}

	return Token{}, l.errorAt(line, column,
		fmt.Sprintf("I don't understand the character %q here.", string(r)),
		"Glim uses words for actions and only = + - * / ( ) for math. Remove this character or check the spelling.")
}

func (l *lexer) scanWord(line, column int) Token {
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
		return Token{Type: typ, Literal: word, Line: line, Column: column}
	}
	return Token{Type: Ident, Literal: word, Line: line, Column: column}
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
