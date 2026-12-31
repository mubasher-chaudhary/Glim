// Package parser builds a Glim program tree (AST) from tokens.
//
// Phase 2 grammar:
//
//	program    := { newline } [ statement { newline+ statement } ]
//	statement  := "say" expression
//	            | name "=" expression
//	expression := term { ("+" | "-") term }
//	term       := unary { ("*" | "/") unary }
//	unary      := "-" unary | primary
//	primary    := number | text | yes | no | name | "(" expression ")"
//
// Text interpolation [expression] is parsed as a nested expression.
// Later phases add statements (if, for, to, ...) to parseStatement.
package parser

import (
	"fmt"

	"github.com/mubasher-chaudhary/Glim/internal/diag"
	"github.com/mubasher-chaudhary/Glim/internal/lexer"
)

// Program is a whole .glim file.
type Program struct {
	Statements []Statement
}

// Statement is one line of Glim.
type Statement interface{ statement() }

// SayStatement prints a value: say <expression>
type SayStatement struct {
	Value  Expression
	Line   int
	Column int
}

// AssignStatement creates or changes a variable: name = <expression>
type AssignStatement struct {
	Name   string
	Value  Expression
	Line   int
	Column int
}

func (*SayStatement) statement()    {}
func (*AssignStatement) statement() {}

// Expression is a value-producing part of a statement.
type Expression interface{ expression() }

// NumberLiteral is a whole or decimal number.
type NumberLiteral struct {
	Literal   string
	IsDecimal bool
	Line      int
	Column    int
}

// StringPart is plain text or one interpolated expression.
type StringPart struct {
	Text  string     // plain text; empty when Value is set
	Value Expression // interpolated [expression]; nil for plain text
}

// StringLiteral is text in double quotes.
type StringLiteral struct {
	Parts  []StringPart
	Line   int
	Column int
}

// BoolLiteral is yes or no.
type BoolLiteral struct {
	Value  bool
	Line   int
	Column int
}

// Variable reads a variable by name.
type Variable struct {
	Name   string
	Line   int
	Column int
}

// Binary is left <op> right, where op is one of + - * /.
type Binary struct {
	Op     string
	Left   Expression
	Right  Expression
	Line   int
	Column int
}

// Unary is -expression.
type Unary struct {
	Op     string
	Value  Expression
	Line   int
	Column int
}

func (*NumberLiteral) expression() {}
func (*StringLiteral) expression() {}
func (*BoolLiteral) expression()   {}
func (*Variable) expression()      {}
func (*Binary) expression()        {}
func (*Unary) expression()         {}

// parser holds the parsing state.
type parser struct {
	file   string
	source string
	tokens []lexer.Token
	pos    int
}

// Parse lexes and parses source from file into a Program.
// Failures are *diag.Error values in the friendly format.
func Parse(file, source string) (*Program, error) {
	tokens, err := lexer.Lex(file, source)
	if err != nil {
		return nil, err
	}
	return ParseTokens(file, source, tokens)
}

// ParseTokens parses already-lexed tokens. source is only used to
// show the offending line in error messages.
func ParseTokens(file, source string, tokens []lexer.Token) (*Program, error) {
	p := &parser{file: file, source: source, tokens: tokens}
	return p.parseProgram()
}

func (p *parser) current() lexer.Token {
	if p.pos >= len(p.tokens) {
		return lexer.Token{Type: lexer.EOF, Line: 1, Column: 1}
	}
	return p.tokens[p.pos]
}

func (p *parser) advance() lexer.Token {
	tok := p.current()
	if p.pos < len(p.tokens) {
		p.pos++
	}
	return tok
}

func (p *parser) errorAt(tok lexer.Token, what, fix string) error {
	return diag.New(p.file, p.source, tok.Line, tok.Column, what, fix)
}

func (p *parser) skipNewlines() {
	// Indent/Dedent are skipped for now; block statements that use
	// them arrive with the Phase 3 parser step.
	for {
		switch p.current().Type {
		case lexer.Newline, lexer.Indent, lexer.Dedent:
			p.advance()
		default:
			return
		}
	}
}

func (p *parser) parseProgram() (*Program, error) {
	program := &Program{}
	p.skipNewlines()
	for p.current().Type != lexer.EOF {
		stmt, err := p.parseStatement()
		if err != nil {
			return nil, err
		}
		program.Statements = append(program.Statements, stmt)

		switch p.current().Type {
		case lexer.Newline:
			p.skipNewlines()
		case lexer.EOF:
			// Done.
		default:
			tok := p.current()
			return nil, p.errorAt(tok,
				fmt.Sprintf("I didn't expect %s after the end of this line.", describe(tok)),
				"Put each instruction on its own line.")
		}
	}
	return program, nil
}

func (p *parser) parseStatement() (Statement, error) {
	tok := p.current()
	switch tok.Type {
	case lexer.Say:
		p.advance()
		value, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		return &SayStatement{Value: value, Line: tok.Line, Column: tok.Column}, nil
	case lexer.Ident:
		p.advance()
		if p.current().Type != lexer.Assign {
			return nil, p.errorAt(p.current(),
				fmt.Sprintf("I expected = after the name %q.", tok.Literal),
				fmt.Sprintf("To create or change a variable write: %s = value", tok.Literal))
		}
		p.advance() // =
		value, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		return &AssignStatement{Name: tok.Literal, Value: value, Line: tok.Line, Column: tok.Column}, nil
	default:
		return nil, p.errorAt(tok,
			fmt.Sprintf("I don't understand a line starting with %s.", describe(tok)),
			`Start a line with say to print something, or with a name and = to create a variable, like: age = 16`)
	}
}

func (p *parser) parseExpression() (Expression, error) {
	left, err := p.parseTerm()
	if err != nil {
		return nil, err
	}
	for p.current().Type == lexer.Plus || p.current().Type == lexer.Minus {
		op := p.advance()
		right, err := p.parseTerm()
		if err != nil {
			return nil, err
		}
		left = &Binary{Op: op.Literal, Left: left, Right: right, Line: op.Line, Column: op.Column}
	}
	return left, nil
}

func (p *parser) parseTerm() (Expression, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for p.current().Type == lexer.Star || p.current().Type == lexer.Slash {
		op := p.advance()
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		left = &Binary{Op: op.Literal, Left: left, Right: right, Line: op.Line, Column: op.Column}
	}
	return left, nil
}

func (p *parser) parseUnary() (Expression, error) {
	if p.current().Type == lexer.Minus {
		op := p.advance()
		value, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &Unary{Op: "-", Value: value, Line: op.Line, Column: op.Column}, nil
	}
	return p.parsePrimary()
}

func (p *parser) parsePrimary() (Expression, error) {
	tok := p.current()
	switch tok.Type {
	case lexer.Int:
		p.advance()
		return &NumberLiteral{Literal: tok.Literal, Line: tok.Line, Column: tok.Column}, nil
	case lexer.Decimal:
		p.advance()
		return &NumberLiteral{Literal: tok.Literal, IsDecimal: true, Line: tok.Line, Column: tok.Column}, nil
	case lexer.String:
		p.advance()
		return p.parseStringLiteral(tok)
	case lexer.Yes:
		p.advance()
		return &BoolLiteral{Value: true, Line: tok.Line, Column: tok.Column}, nil
	case lexer.No:
		p.advance()
		return &BoolLiteral{Value: false, Line: tok.Line, Column: tok.Column}, nil
	case lexer.Ident:
		p.advance()
		return &Variable{Name: tok.Literal, Line: tok.Line, Column: tok.Column}, nil
	case lexer.LParen:
		p.advance()
		value, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		if p.current().Type != lexer.RParen {
			return nil, p.errorAt(p.current(),
				"This ( is missing its closing ).",
				"Add a ) to close the group, like: (2 + 3) * 4")
		}
		p.advance()
		return value, nil
	case lexer.Newline, lexer.EOF:
		return nil, p.errorAt(tok,
			"This line is missing a value.",
			`Give it a value, like: say "Hello" or age = 16`)
	default:
		return nil, p.errorAt(tok,
			fmt.Sprintf("I expected a value here, but found %s.", describe(tok)),
			`Use a number, text in quotes, yes or no, or a variable name.`)
	}
}

// parseStringLiteral converts a lexed text token into a StringLiteral,
// parsing each [expression] part with a sub-parser.
func (p *parser) parseStringLiteral(tok lexer.Token) (Expression, error) {
	literal := &StringLiteral{Line: tok.Line, Column: tok.Column}
	for _, part := range tok.Parts {
		if part.Tokens == nil {
			literal.Parts = append(literal.Parts, StringPart{Text: part.Text})
			continue
		}
		sub := &parser{file: p.file, source: p.source, tokens: part.Tokens}
		value, err := sub.parseExpression()
		if err != nil {
			return nil, err
		}
		if sub.current().Type != lexer.EOF {
			return nil, sub.errorAt(sub.current(),
				fmt.Sprintf("I didn't expect %s inside this [ ] in the text.", describe(sub.current())),
				"Put one value inside the brackets, like \"Hello [name]\".")
		}
		literal.Parts = append(literal.Parts, StringPart{Value: value})
	}
	return literal, nil
}

// describe names a token for error messages.
func describe(tok lexer.Token) string {
	switch tok.Type {
	case lexer.Ident:
		return fmt.Sprintf("the name %q", tok.Literal)
	case lexer.Int, lexer.Decimal:
		return fmt.Sprintf("the number %s", tok.Literal)
	case lexer.String:
		return "text"
	case lexer.Newline:
		return "the end of the line"
	case lexer.EOF:
		return "the end of the file"
	default:
		return fmt.Sprintf("%q", tok.Type.String())
	}
}
