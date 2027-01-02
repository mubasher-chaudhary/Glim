// Package parser builds a Tricks program tree (AST) from tokens.
//
// Grammar (spec sections 3.1-3.9 and 4.2; Phase 4 forms live in
// phase4.go):
//
//	statement  := "say" expression
//	            | ["keep"] name ["as" type] "=" expression
//	            | name "[" expression "]" "=" expression
//	            | name "." Field "=" expression
//	            | "if" expression block {"else if" expression block} ["else" block]
//	            | "if" expression "then" statement
//	            | "check" expression block-of-when/else
//	            | "repeat" expression block
//	            | "for" name "in" expression "to" expression block
//	            | "for" name ["," name] "in" expression block
//	            | "while" expression block
//	            | "stop" | "skip"
//	            | "add" expression "to" name
//	            | "subtract" expression "from" name
//	            | "remove" expression "from" name
//	            | "to" name [inputs] ["returns" type] block
//	            | "to" Group "." name [inputs] ["returns" type] block
//	            | "a" Group "has" block-of-fields
//	            | "give" [expression] | "fail" expression
//	            | "try" block "catch" [name] block
//	            | "use" module | "expect" expression
//	            | call                       (a task or method call)
//	block      := newline indent statement {newline statement} dedent
//	expression := "or else" fallback, or/and/not, comparisons,
//	              "is [not] empty", "contains", + - * / mod, unary -,
//	              indexing, .length/.first/.last, .Field, .method inputs,
//	              numbers, text, yes/no/nothing, names, ( expression ),
//	              [list, items], [key = value, ...], [] of type,
//	              name inputs (a call), Group Field value, ...,
//	              "ask" expression, number/decimal/text "from" value
//
// Text interpolation [expression] is parsed as a nested expression.
package parser

import (
	"fmt"

	"github.com/mubasher-chaudhary/Tricks/internal/diag"
	"github.com/mubasher-chaudhary/Tricks/internal/lexer"
)

// SourceFile is one .trx file of a program: its display name
// (the path the user wrote) and its full source, for errors.
type SourceFile struct {
	Name   string
	Source string
}

// Program is one Tricks program: an entry file plus, for a
// multi-file program, its sibling declaration files (see
// JoinPrograms). SourceFile names the entry file. Files lists
// every file the statements came from, and FileOf says which
// file a top-level statement belongs to, so errors and expect
// failures point at the right file.
type Program struct {
	SourceFile string
	Files      []SourceFile
	Statements []Statement
	stmtFiles  map[Statement]int
}

// FileOf returns the file a top-level statement came from.
func (p *Program) FileOf(stmt Statement) SourceFile {
	if p == nil {
		return SourceFile{}
	}
	if index, ok := p.stmtFiles[stmt]; ok && index >= 0 && index < len(p.Files) {
		return p.Files[index]
	}
	if len(p.Files) > 0 {
		return p.Files[len(p.Files)-1]
	}
	return SourceFile{Name: p.SourceFile}
}

// Statement is one instruction (possibly with a block) in Tricks.
type Statement interface{ statement() }

// SayStatement prints a value: say <expression>
type SayStatement struct {
	Value  Expression
	Line   int
	Column int
}

// AssignStatement creates or changes a variable:
//
//	name = <expression>
//	keep name = <expression>          (constant)
//	price as decimal = <expression>   (optional type, TypeName set)
type AssignStatement struct {
	Name     string
	Keep     bool
	TypeName string   // "", or the written type: number/decimal/text/User/...
	Type     *TypeRef // the same written type, structured; nil if none
	Value    Expression
	Line     int
	Column   int
}

// IndexAssignStatement sets one list position or map entry:
//
//	capitals["France"] = "Paris"
type IndexAssignStatement struct {
	Target *Index
	Value  Expression
	Line   int
	Column int
}

// Branch is one if / else-if arm.
type Branch struct {
	Cond   Expression
	Body   []Statement
	Line   int
	Column int
}

// IfStatement is if / else if / else, or the one-line then form.
type IfStatement struct {
	Branches []Branch
	Else     []Statement // nil when there is no else
	Line     int
	Column   int
}

// Case is one when arm of a check statement.
type Case struct {
	Value  Expression
	Body   []Statement
	Line   int
	Column int
}

// CheckStatement is check/when/else (spec 3.4).
type CheckStatement struct {
	Subject Expression
	Cases   []Case
	Else    []Statement
	Line    int
	Column  int
}

// RepeatStatement is repeat N with a block.
type RepeatStatement struct {
	Count  Expression
	Body   []Statement
	Line   int
	Column int
}

// ForRangeStatement is for n in A to B (inclusive).
type ForRangeStatement struct {
	Name   string
	From   Expression
	To     Expression
	Body   []Statement
	Line   int
	Column int
}

// ForEachStatement is for item in list, or for key, value in map.
type ForEachStatement struct {
	Name       string
	SecondName string // map value name; "" for a single loop variable
	Iterable   Expression
	Body       []Statement
	Line       int
	Column     int
}

// WhileStatement is while condition with a block.
type WhileStatement struct {
	Cond   Expression
	Body   []Statement
	Line   int
	Column int
}

// StopStatement leaves the innermost loop (break).
type StopStatement struct {
	Line   int
	Column int
}

// SkipStatement jumps to the next loop round (continue).
type SkipStatement struct {
	Line   int
	Column int
}

// AddStatement is add <value> to <name>.
type AddStatement struct {
	Value  Expression
	Target string
	Line   int
	Column int
}

// SubtractStatement is subtract <value> from <name>.
type SubtractStatement struct {
	Value  Expression
	Target string
	Line   int
	Column int
}

// RemoveStatement is remove <value> from <name>.
type RemoveStatement struct {
	Value  Expression
	Target string
	Line   int
	Column int
}

func (*SayStatement) statement()         {}
func (*AssignStatement) statement()      {}
func (*IndexAssignStatement) statement() {}
func (*IfStatement) statement()          {}
func (*CheckStatement) statement()       {}
func (*RepeatStatement) statement()      {}
func (*ForRangeStatement) statement()    {}
func (*ForEachStatement) statement()     {}
func (*WhileStatement) statement()       {}
func (*StopStatement) statement()        {}
func (*SkipStatement) statement()        {}
func (*AddStatement) statement()         {}
func (*SubtractStatement) statement()    {}
func (*RemoveStatement) statement()      {}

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

// NothingLiteral is the empty value: nothing.
type NothingLiteral struct {
	Line   int
	Column int
}

// Variable reads a variable by name.
type Variable struct {
	Name   string
	Line   int
	Column int
}

// Binary is left <op> right. Op is one of:
// + - * / mod, = != > < >= <=, and, or, contains.
type Binary struct {
	Op     string
	Left   Expression
	Right  Expression
	Line   int
	Column int
}

// Unary is -expression or not expression.
type Unary struct {
	Op     string // "-" or "not"
	Value  Expression
	Line   int
	Column int
}

// IsEmpty is x is empty, or x is not empty when Negated is set.
type IsEmpty struct {
	Value   Expression
	Negated bool
	Line    int
	Column  int
}

// ListLiteral is [item, item], or [] of <type> when empty
// (ElemType holds the written type; "" for a bare []).
type ListLiteral struct {
	Items       []Expression
	ElemType    string
	ElemTypeRef *TypeRef // the same written type, structured
	Line        int
	Column      int
}

// MapPair is one key = value entry in a map literal.
type MapPair struct {
	Key   Expression
	Value Expression
}

// MapLiteral is ["name" = "Ali", "age" = 25].
type MapLiteral struct {
	Pairs  []MapPair
	Line   int
	Column int
}

// Index reads one position or entry: tasks[1], capitals["France"].
type Index struct {
	Base   Expression
	Index  Expression
	Line   int
	Column int
}

// Property reads a built-in property (tasks.length, tasks.first,
// tasks.last), a group field (ali.Name), or a method with no inputs
// (ali.describe); the checker resolves which one it is.
type Property struct {
	Base   Expression
	Name   string
	Line   int
	Column int
}

func (*NumberLiteral) expression()  {}
func (*StringLiteral) expression()  {}
func (*BoolLiteral) expression()    {}
func (*NothingLiteral) expression() {}
func (*Variable) expression()       {}
func (*Binary) expression()         {}
func (*Unary) expression()          {}
func (*IsEmpty) expression()        {}
func (*ListLiteral) expression()    {}
func (*MapLiteral) expression()     {}
func (*Index) expression()          {}
func (*Property) expression()       {}

// parser holds the parsing state.
type parser struct {
	file   string
	source string
	tokens []lexer.Token
	pos    int
	// blockJustEnded is set when a statement ended by consuming a
	// dedent, which already proves the line ended: the next token
	// starts a fresh line.
	blockJustEnded bool
	// Names pre-scanned from the whole file (see scanDeclarations),
	// so calls parse the same before and after their definition.
	knownTasks   map[string]bool
	knownGroups  map[string]bool
	knownMethods map[string]bool
	// Field names per group, so a comma in a list of constructions
	// ([User Name "Ali", User Name "Zain"]) ends the first
	// construction instead of reading User as its next field.
	groupFields map[string]map[string]bool
	// Whether a known task/method takes inputs, so a no-input
	// call followed by - or [ still reads as subtraction/indexing:
	// say total - 1, say names[1].
	taskHasInputs   map[string]bool
	methodHasInputs map[string]bool
	// Words that end a module-phrase input, set while parsing one:
	// in turn ali into json, ali is a variable, not a call taking
	// into as an input. See parseModulePhrase.
	phraseStops map[string]bool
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
	p.scanDeclarations()
	return p.parseProgram()
}

func (p *parser) current() lexer.Token {
	if p.pos >= len(p.tokens) {
		return lexer.Token{Type: lexer.EOF, Line: 1, Column: 1}
	}
	return p.tokens[p.pos]
}

func (p *parser) peekAt(offset int) lexer.Token {
	if p.pos+offset >= len(p.tokens) {
		return lexer.Token{Type: lexer.EOF, Line: 1, Column: 1}
	}
	return p.tokens[p.pos+offset]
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
	for p.current().Type == lexer.Newline {
		p.advance()
	}
}

// expectLineEnd checks a statement really ended: newline, the end of
// its block (dedent), or the end of the file.
func (p *parser) expectLineEnd() error {
	if p.blockJustEnded {
		p.blockJustEnded = false
		return nil
	}
	switch p.current().Type {
	case lexer.Newline, lexer.Dedent, lexer.EOF:
		return nil
	case lexer.Indent:
		return p.errorAt(p.current(),
			"This indented block does not belong to anything above it.",
			"Indent only under a line like if, for, while, repeat or check, with 4 spaces.")
	default:
		tok := p.current()
		if tok.Type == lexer.Prop {
			return p.errorAt(tok,
				fmt.Sprintf("The utility prop %s only belongs on a TUI component line, after the component's own words.", tok.Literal),
				"Write it on a component inside the screen, like: sidebar --right w-30 px-3 bg-[#111111]. Props never stand in ordinary code; a note is a -- comment with a space after the dashes.")
		}
		return p.errorAt(tok,
			fmt.Sprintf("I didn't expect %s after the end of this line.", describe(tok)),
			"Put each instruction on its own line.")
	}
}

func (p *parser) parseProgram() (*Program, error) {
	program := &Program{
		SourceFile: p.file,
		Files:      []SourceFile{{Name: p.file, Source: p.source}},
		stmtFiles:  map[Statement]int{},
	}
	p.skipNewlines()
	for p.current().Type != lexer.EOF {
		stmt, err := p.parseStatement()
		if err != nil {
			return nil, err
		}
		program.Statements = append(program.Statements, stmt)
		program.stmtFiles[stmt] = 0
		if err := p.expectLineEnd(); err != nil {
			return nil, err
		}
		p.skipNewlines()
	}
	return program, nil
}

// parseBlock parses newline + indent + statements + dedent after a
// header line such as "if ready".
func (p *parser) parseBlock(header lexer.Token) ([]Statement, error) {
	p.skipNewlines()
	if p.current().Type != lexer.Indent {
		return nil, p.errorAt(header,
			fmt.Sprintf("The %s line needs an indented block under it.", header.Literal),
			"Put the instructions under it, indented with 4 spaces.")
	}
	p.advance() // indent
	var body []Statement
	p.skipNewlines()
	for p.current().Type != lexer.Dedent && p.current().Type != lexer.EOF {
		stmt, err := p.parseStatement()
		if err != nil {
			return nil, err
		}
		body = append(body, stmt)
		if err := p.expectLineEnd(); err != nil {
			return nil, err
		}
		p.skipNewlines()
	}
	if p.current().Type == lexer.Dedent {
		p.advance()
	}
	if len(body) == 0 {
		return nil, p.errorAt(header,
			"This block is empty.",
			"Put at least one instruction in the block, indented with 4 spaces.")
	}
	p.blockJustEnded = true
	return body, nil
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
	case lexer.Keep:
		p.advance()
		name := p.current()
		if name.Type != lexer.Ident {
			return nil, p.errorAt(name,
				"keep needs a name after it.",
				"Write it like: keep max_users = 100")
		}
		p.advance()
		return p.parseAssignment(tok, name, true, "", nil)
	case lexer.Ident:
		return p.parseIdentStatement()
	case lexer.If:
		return p.parseIf()
	case lexer.Check:
		return p.parseCheck()
	case lexer.Repeat:
		p.advance()
		count, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		body, err := p.parseBlock(tok)
		if err != nil {
			return nil, err
		}
		return &RepeatStatement{Count: count, Body: body, Line: tok.Line, Column: tok.Column}, nil
	case lexer.For:
		return p.parseFor()
	case lexer.While:
		p.advance()
		cond, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		body, err := p.parseBlock(tok)
		if err != nil {
			return nil, err
		}
		return &WhileStatement{Cond: cond, Body: body, Line: tok.Line, Column: tok.Column}, nil
	case lexer.Stop:
		p.advance()
		return &StopStatement{Line: tok.Line, Column: tok.Column}, nil
	case lexer.Skip:
		p.advance()
		return &SkipStatement{Line: tok.Line, Column: tok.Column}, nil
	case lexer.Add, lexer.Subtract, lexer.Remove:
		return p.parseAddSubtractRemove()
	case lexer.To:
		return p.parseTaskDecl()
	case lexer.Give:
		return p.parseGive()
	case lexer.Fail:
		return p.parseFail()
	case lexer.Try:
		return p.parseTry()
	case lexer.Use:
		return p.parseUse()
	case lexer.Expect:
		p.advance()
		value, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		return &ExpectStatement{Value: value, Line: tok.Line, Column: tok.Column}, nil
	case lexer.Ask:
		value, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		return &ExprStatement{Value: value, Line: tok.Line, Column: tok.Column}, nil
	case lexer.Catch:
		return nil, p.errorAt(tok,
			"This catch does not have a try above it at the same indentation.",
			"Put try above it, with the risky instructions indented under try, then catch problem lined up with try.")
	case lexer.Indent:
		return nil, p.errorAt(tok,
			"This indented block does not belong to anything above it.",
			"Indent only under a line like if, for, while, repeat or check, with 4 spaces.")
	case lexer.Else:
		return nil, p.errorAt(tok,
			"This else does not have an if above it at the same indentation.",
			"Line else up with its if, both starting in the same column.")
	default:
		return nil, p.errorAt(tok,
			fmt.Sprintf("I don't understand a line starting with %s.", describe(tok)),
			`Start a line with say, a name and =, if, for, while, repeat, check, to, try or use, like: age = 16`)
	}
}

// parseIdentStatement handles lines starting with a name: assignment,
// typed assignment, index or field assignment, a group definition
// (a User has), a web route, a module phrase, or a task call.
func (p *parser) parseIdentStatement() (Statement, error) {
	if p.current().Literal == "native" && p.peekAt(1).Type == lexer.To {
		return p.parseNativeTaskDecl()
	}
	// a User has — a group definition. a and has stay ordinary
	// names everywhere else, so a task input can still be called a.
	if p.current().Literal == "a" &&
		p.peekAt(1).Type == lexer.Ident && isCapitalName(p.peekAt(1).Literal) &&
		p.peekAt(2).Type == lexer.Ident && p.peekAt(2).Literal == "has" {
		return p.parseGroupDecl()
	}
	if kind := p.tuiStatementAt(); kind != "" {
		return p.parseTUIStatement(kind)
	}
	if kind := p.phase5StatementAt(); kind != "" {
		return p.parsePhase5Statement(kind)
	}
	if module, phrase, ok := p.modulePhraseAt(); ok {
		start := p.current()
		value, err := p.parseModulePhrase(module, phrase)
		if err != nil {
			return nil, err
		}
		// A phrase on its own line may carry or else to absorb
		// its failure: write "hi" to file "x.txt" or else ""
		if p.current().Type == lexer.Or && p.peekAt(1).Type == lexer.Else {
			orTok := p.advance()
			p.advance() // else
			fallback, err := p.parseExpr(2, true)
			if err != nil {
				return nil, err
			}
			value = &OrElse{Value: value, Fallback: fallback, Line: orTok.Line, Column: orTok.Column}
		}
		return &ExprStatement{Value: value, Line: start.Line, Column: start.Column}, nil
	}

	name := p.advance() // the name
	if isCapitalName(name.Literal) && !p.knownGroups[name.Literal] {
		if lower := lowerWord(name.Literal); lower != name.Literal && isKeywordWord(lower) {
			return nil, p.errorAt(name,
				"Tricks words are written with small letters, so "+name.Literal+" is not understood here.",
				"Write it with small letters, like: "+lower)
		}
	}
	switch p.current().Type {
	case lexer.Assign:
		return p.parseAssignment(name, name, false, "", nil)
	case lexer.As:
		p.advance()
		typ, err := p.parseTypeRef()
		if err != nil {
			return nil, err
		}
		return p.parseAssignment(name, name, false, typ.String(), typ)
	case lexer.LBracket:
		// name[index] = value, users[2].award 10, or
		// users[1].Score = 7. Parse with = left out of
		// expressions so an assignment = is not a comparison.
		p.pos-- // back to the name, parse it as an expression
		target, err := p.parseExpr(0, false)
		if err != nil {
			return nil, err
		}
		if p.current().Type == lexer.Assign {
			p.advance() // =
			value, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			if index, ok := target.(*Index); ok {
				return &IndexAssignStatement{Target: index, Value: value, Line: name.Line, Column: name.Column}, nil
			}
			return &FieldAssignStatement{Target: target, Value: value, Line: name.Line, Column: name.Column}, nil
		}
		return &ExprStatement{Value: target, Line: name.Line, Column: name.Column}, nil
	case lexer.Dot:
		// ali.Email = value, ali.rename "Zain", or ali.describe.
		// Parse with = left out of expressions so the assignment
		// = is not read as a comparison.
		p.pos-- // back to the name
		target, err := p.parseExpr(0, false)
		if err != nil {
			return nil, err
		}
		if p.current().Type == lexer.Assign {
			p.advance() // =
			value, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			return &FieldAssignStatement{Target: target, Value: value, Line: name.Line, Column: name.Column}, nil
		}
		return &ExprStatement{Value: target, Line: name.Line, Column: name.Column}, nil
	default:
		// A task call: greet "Zain", greet name, or a known task
		// with no inputs on its own line. A name followed by a
		// plain number (age 16) keeps the Phase 3 missing-= error
		// unless age is a known task.
		next := p.current()
		isCall := p.knownTasks[name.Literal] ||
			(isCapitalName(name.Literal) && next.Type == lexer.Ident && isCapitalName(next.Literal)) ||
			next.Type == lexer.String || next.Type == lexer.Ident ||
			next.Type == lexer.LBracket || next.Type == lexer.LParen ||
			next.Type == lexer.Yes || next.Type == lexer.No ||
			next.Type == lexer.Ask ||
			(isTypeWord(name.Literal) && name.Literal != "time" && name.Literal != "bool" && next.Type == lexer.From)
		if isCall {
			p.pos-- // back to the name, parse the call as an expression
			value, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			return &ExprStatement{Value: value, Line: name.Line, Column: name.Column}, nil
		}
		return nil, p.errorAt(p.current(),
			fmt.Sprintf("I expected = after the name %q.", name.Literal),
			fmt.Sprintf("To create or change a variable write: %s = value. To call a task write its name then its inputs, like: greet \"Zain\"", name.Literal))
	}
}

func (p *parser) parseAssignment(start, name lexer.Token, keep bool, typeName string, typ *TypeRef) (Statement, error) {
	if p.current().Type != lexer.Assign {
		return nil, p.errorAt(p.current(),
			fmt.Sprintf("I expected = after the name %q.", name.Literal),
			fmt.Sprintf("To create or change a variable write: %s = value", name.Literal))
	}
	p.advance() // =
	value, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	return &AssignStatement{
		Name: name.Literal, Keep: keep, TypeName: typeName, Type: typ, Value: value,
		Line: start.Line, Column: start.Column,
	}, nil
}

func (p *parser) parseIf() (Statement, error) {
	start := p.advance() // if
	cond, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	stmt := &IfStatement{Line: start.Line, Column: start.Column}
	if p.current().Type == lexer.Then {
		// One-line form: if cond then say ... (no else, spec 3.4).
		p.advance()
		body, err := p.parseStatement()
		if err != nil {
			return nil, err
		}
		stmt.Branches = append(stmt.Branches, Branch{Cond: cond, Body: []Statement{body}, Line: start.Line, Column: start.Column})
		return stmt, nil
	}
	body, err := p.parseBlock(start)
	if err != nil {
		return nil, err
	}
	stmt.Branches = append(stmt.Branches, Branch{Cond: cond, Body: body, Line: start.Line, Column: start.Column})
	for p.current().Type == lexer.Else {
		elseTok := p.advance()
		if p.current().Type == lexer.If {
			p.advance()
			cond, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			body, err := p.parseBlock(elseTok)
			if err != nil {
				return nil, err
			}
			stmt.Branches = append(stmt.Branches, Branch{Cond: cond, Body: body, Line: elseTok.Line, Column: elseTok.Column})
			continue
		}
		elseBody, err := p.parseBlock(elseTok)
		if err != nil {
			return nil, err
		}
		stmt.Else = elseBody
		break
	}
	return stmt, nil
}

func (p *parser) parseCheck() (Statement, error) {
	start := p.advance() // check
	subject, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	stmt := &CheckStatement{Subject: subject, Line: start.Line, Column: start.Column}
	p.skipNewlines()
	if p.current().Type != lexer.Indent {
		return nil, p.errorAt(start,
			"The check line needs when lines indented under it.",
			"Indent each when with 4 spaces, like: when \"admin\" then say \"Full access\"")
	}
	p.advance() // indent
	p.skipNewlines()
	for p.current().Type != lexer.Dedent && p.current().Type != lexer.EOF {
		switch p.current().Type {
		case lexer.When:
			whenTok := p.advance()
			if stmt.Else != nil {
				return nil, p.errorAt(whenTok,
					"This when comes after the else, so it could never run.",
					"Put every when before the else.")
			}
			value, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			var body []Statement
			if p.current().Type == lexer.Then {
				p.advance()
				one, err := p.parseStatement()
				if err != nil {
					return nil, err
				}
				body = []Statement{one}
			} else {
				body, err = p.parseBlock(whenTok)
				if err != nil {
					return nil, err
				}
			}
			stmt.Cases = append(stmt.Cases, Case{Value: value, Body: body, Line: whenTok.Line, Column: whenTok.Column})
		case lexer.Else:
			elseTok := p.advance()
			if stmt.Else != nil {
				return nil, p.errorAt(elseTok,
					"This check already has an else.",
					"Keep one else, as the last arm of the check.")
			}
			if p.current().Type == lexer.Newline || p.current().Type == lexer.Dedent || p.current().Type == lexer.EOF {
				body, err := p.parseBlock(elseTok)
				if err != nil {
					return nil, err
				}
				stmt.Else = body
			} else {
				one, err := p.parseStatement()
				if err != nil {
					return nil, err
				}
				stmt.Else = []Statement{one}
			}
		default:
			return nil, p.errorAt(p.current(),
				fmt.Sprintf("Inside check I expected when or else, but found %s.", describe(p.current())),
				"Write each arm like: when \"admin\" then say \"Full access\"")
		}
		if err := p.expectLineEnd(); err != nil {
			return nil, err
		}
		p.skipNewlines()
	}
	if p.current().Type == lexer.Dedent {
		p.advance()
	}
	p.blockJustEnded = true
	if len(stmt.Cases) == 0 {
		return nil, p.errorAt(start,
			"This check has no when arms.",
			"Add at least one when under the check, indented with 4 spaces.")
	}
	return stmt, nil
}

func (p *parser) parseFor() (Statement, error) {
	start := p.advance() // for
	name := p.current()
	if name.Type != lexer.Ident {
		return nil, p.errorAt(name,
			"for needs a name for the loop value.",
			"Write it like: for n in 1 to 5, or: for fruit in fruits")
	}
	p.advance()
	secondName := ""
	if p.current().Type == lexer.Comma {
		p.advance()
		second := p.current()
		if second.Type != lexer.Ident {
			return nil, p.errorAt(second,
				"I expected a second name after the comma.",
				"For a map write two names, like: for country, city in capitals")
		}
		secondName = second.Literal
		p.advance()
	}
	if p.current().Type != lexer.In {
		return nil, p.errorAt(p.current(),
			"I expected the word in here.",
			"Write it like: for n in 1 to 5, or: for fruit in fruits")
	}
	p.advance() // in
	first, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	if p.current().Type == lexer.To {
		if secondName != "" {
			return nil, p.errorAt(start,
				"A counting loop takes one name, not two.",
				"Write it like: for n in 1 to 5")
		}
		p.advance() // to
		to, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		body, err := p.parseBlock(start)
		if err != nil {
			return nil, err
		}
		return &ForRangeStatement{Name: name.Literal, From: first, To: to, Body: body, Line: start.Line, Column: start.Column}, nil
	}
	body, err := p.parseBlock(start)
	if err != nil {
		return nil, err
	}
	return &ForEachStatement{
		Name: name.Literal, SecondName: secondName, Iterable: first, Body: body,
		Line: start.Line, Column: start.Column,
	}, nil
}

func (p *parser) parseAddSubtractRemove() (Statement, error) {
	verb := p.advance()
	if p.current().Type == lexer.Assign {
		return nil, p.errorAt(verb,
			verb.Literal+" is a built-in word, so it cannot be a variable name.",
			"Choose a different name, like: total = 5. The word "+verb.Literal+" starts an instruction, like: "+verb.Literal+" 5 to total")
	}
	value, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	wantWord, wantType := "to", lexer.To
	if verb.Type != lexer.Add {
		wantWord, wantType = "from", lexer.From
	}
	if p.current().Type != wantType {
		return nil, p.errorAt(p.current(),
			fmt.Sprintf("I expected the word %s here.", wantWord),
			fmt.Sprintf("Write it like: %s value %s name", verb.Literal, wantWord))
	}
	p.advance()
	target := p.current()
	if target.Type != lexer.Ident {
		return nil, p.errorAt(target,
			fmt.Sprintf("%s needs the name of a variable after %s.", verb.Literal, wantWord),
			fmt.Sprintf("Write it like: %s value %s tasks", verb.Literal, wantWord))
	}
	p.advance()
	switch verb.Type {
	case lexer.Add:
		return &AddStatement{Value: value, Target: target.Literal, Line: verb.Line, Column: verb.Column}, nil
	case lexer.Subtract:
		return &SubtractStatement{Value: value, Target: target.Literal, Line: verb.Line, Column: verb.Column}, nil
	default:
		return &RemoveStatement{Value: value, Target: target.Literal, Line: verb.Line, Column: verb.Column}, nil
	}
}

// Operator precedence, lowest first: or else (handled in parseExpr),
// or, and, comparisons (including is empty and contains), + -,
// * / mod. or else binds loosest of all, so
// number from ask "Age? " or else 0 falls back for the conversion.
func binaryPrecedence(tok lexer.Token, allowEquals bool) (string, int, bool) {
	switch tok.Type {
	case lexer.Or:
		return "or", 2, true
	case lexer.And:
		return "and", 3, true
	case lexer.Assign:
		if allowEquals {
			return "=", 4, true
		}
	case lexer.NotEqual:
		return "!=", 4, true
	case lexer.Greater:
		return ">", 4, true
	case lexer.Less:
		return "<", 4, true
	case lexer.GreaterEq:
		return ">=", 4, true
	case lexer.LessEq:
		return "<=", 4, true
	case lexer.Contains:
		return "contains", 4, true
	case lexer.Plus:
		return "+", 5, true
	case lexer.Minus:
		return "-", 5, true
	case lexer.Star:
		return "*", 6, true
	case lexer.Slash:
		return "/", 6, true
	case lexer.Mod:
		return "mod", 6, true
	}
	return "", 0, false
}

func (p *parser) parseExpression() (Expression, error) {
	return p.parseExpr(0, true)
}

// parseExpr is a precedence-climbing expression parser. allowEquals
// is false at the top level inside [ ], where key = value makes a
// map entry instead of a comparison (spec 6.2).
func (p *parser) parseExpr(minPrec int, allowEquals bool) (Expression, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	for {
		if p.current().Type == lexer.Or && p.peekAt(1).Type == lexer.Else {
			if 1 < minPrec {
				// Inside a call input or a fallback, or else
				// belongs to the whole expression outside.
				return left, nil
			}
			orTok := p.advance() // or
			p.advance()          // else
			fallback, err := p.parseExpr(2, allowEquals)
			if err != nil {
				return nil, err
			}
			left = &OrElse{Value: left, Fallback: fallback, Line: orTok.Line, Column: orTok.Column}
			continue
		}
		if p.current().Type == lexer.Is && 4 >= minPrec {
			if isComparison(left) {
				return nil, p.errorAt(p.current(),
					"Comparisons cannot be chained together like this.",
					"Compare one pair at a time and join them with and, like: if 1 < x and x < 3")
			}
			isTok := p.advance()
			negated := false
			if p.current().Type == lexer.Not {
				p.advance()
				negated = true
			}
			if p.current().Type != lexer.Empty {
				return nil, p.errorAt(p.current(),
					"I expected the word empty after is.",
					"Write it like: if name is empty, or: if name is not empty")
			}
			p.advance()
			left = &IsEmpty{Value: left, Negated: negated, Line: isTok.Line, Column: isTok.Column}
			continue
		}
		op, prec, ok := binaryPrecedence(p.current(), allowEquals)
		if !ok || prec < minPrec {
			return left, nil
		}
		if prec == 4 && isComparison(left) {
			return nil, p.errorAt(p.current(),
				"Comparisons cannot be chained together like this.",
				"Compare one pair at a time and join them with and, like: if 1 < x and x < 3")
		}
		opTok := p.advance()
		right, err := p.parseExpr(prec+1, true)
		if err != nil {
			return nil, err
		}
		left = &Binary{Op: op, Left: left, Right: right, Line: opTok.Line, Column: opTok.Column}
	}
}

// isComparison reports whether an expression already is a
// comparison, so a second comparison operator would chain.
func isComparison(expr Expression) bool {
	switch e := expr.(type) {
	case *IsEmpty:
		return true
	case *Binary:
		switch e.Op {
		case "=", "!=", ">", "<", ">=", "<=", "contains":
			return true
		}
	}
	return false
}

func (p *parser) parseUnary() (Expression, error) {
	tok := p.current()
	switch tok.Type {
	case lexer.Minus:
		p.advance()
		value, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &Unary{Op: "-", Value: value, Line: tok.Line, Column: tok.Column}, nil
	case lexer.Not:
		p.advance()
		// not binds looser than a comparison: not age = 16 means
		// not (age = 16), but tighter than and/or.
		value, err := p.parseExpr(4, true)
		if err != nil {
			return nil, err
		}
		return &Unary{Op: "not", Value: value, Line: tok.Line, Column: tok.Column}, nil
	}
	return p.parsePostfix()
}

// parsePostfix parses a primary plus any [index], .field and
// .method parts. A dot name followed by values is a method call
// (ali.rename "Zain"); on its own it is a Property the checker
// resolves as a field, a built-in property, or a no-input method.
func (p *parser) parsePostfix() (Expression, error) {
	expr, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	for {
		switch p.current().Type {
		case lexer.LBracket:
			open := p.advance()
			index, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			if p.current().Type != lexer.RBracket {
				return nil, p.errorAt(p.current(),
					"This [ is missing its closing ].",
					"Add a ] after the position or key, like: tasks[1]")
			}
			p.advance()
			expr = &Index{Base: expr, Index: index, Line: open.Line, Column: open.Column}
		case lexer.Dot:
			dot := p.advance()
			name := p.current()
			if name.Type != lexer.Ident {
				return nil, p.errorAt(name,
					"I expected a field or method name after the dot.",
					"Write it like: ali.Name, ali.describe, or tasks.length")
			}
			p.advance()
			// ali.Name - 1 is subtraction, and a no-input method
			// followed by - or [ is arithmetic/indexing on its
			// result, so [ and - only start method inputs for a
			// method the file defines with inputs.
			next := p.current()
			if canStartArg(next) && !p.phraseStops[next.Literal] &&
				(!p.knownMethods[name.Literal] && next.Type != lexer.LBracket && next.Type != lexer.Minus ||
					p.methodHasInputs[name.Literal]) {
				args, err := p.parseCallArgs()
				if err != nil {
					return nil, err
				}
				expr = &MethodCall{Base: expr, Name: name.Literal, Args: args, Line: dot.Line, Column: dot.Column}
			} else {
				expr = &Property{Base: expr, Name: name.Literal, Line: dot.Line, Column: dot.Column}
			}
		default:
			return expr, nil
		}
	}
}

func (p *parser) parsePrimary() (Expression, error) {
	if tok := p.current(); tok.Type == lexer.Prop {
		return nil, p.errorAt(tok,
			fmt.Sprintf("The utility prop %s is not a value: props only belong on a TUI component line, after the component's own words.", tok.Literal),
			"Write it on a component inside the screen, like: sidebar --right w-30 px-3 bg-[#111111]. To subtract, write spaces around the minus, like: total - 1.")
	}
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
	case lexer.Nothing:
		p.advance()
		return &NothingLiteral{Line: tok.Line, Column: tok.Column}, nil
	case lexer.Ask:
		p.advance()
		if !canStartArg(p.current()) {
			return nil, p.errorAt(p.current(),
				"ask needs a prompt to show the person typing.",
				"Write it like: user_name = ask \"What is your name? \"")
		}
		prompt, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &Ask{Prompt: prompt, Line: tok.Line, Column: tok.Column}, nil
	case lexer.Ident:
		return p.parseIdentPrimary()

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
	case lexer.LBracket:
		return p.parseListOrMap()
	case lexer.Newline, lexer.EOF, lexer.Dedent:
		return nil, p.errorAt(tok,
			"This line is missing a value.",
			`Give it a value, like: say "Hello" or age = 16`)
	default:
		return nil, p.errorAt(tok,
			fmt.Sprintf("I expected a value here, but found %s.", describe(tok)),
			`Use a number, text in quotes, yes or no, a list in [ ], or a variable name.`)
	}
}

// parseIdentPrimary parses a name in an expression: a conversion
// (number from x), a module phrase (read file "x"), a group
// construction (User Id 1), a task call (total_of 10, 25), or a
// plain variable. A known task with no values after it is a call
// with no inputs; an unknown name followed by values is also a
// call, so the checker can suggest the closest task name.
func (p *parser) parseIdentPrimary() (Expression, error) {
	tok := p.current()
	if isTypeWord(tok.Literal) && tok.Literal != "bool" && tok.Literal != "time" && p.peekAt(1).Type == lexer.From {
		p.advance() // number / decimal / text
		p.advance() // from
		if !canStartArg(p.current()) {
			return nil, p.errorAt(p.current(),
				fmt.Sprintf("%s from needs a value to convert.", tok.Literal),
				fmt.Sprintf("Write it like: %s from value", tok.Literal))
		}
		value, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return &Conversion{To: tok.Literal, Value: value, Line: tok.Line, Column: tok.Column}, nil
	}
	if kind := p.phase5ExprAt(); kind != "" {
		return p.parsePhase5Expr(kind)
	}
	if module, phrase, ok := p.modulePhraseAt(); ok {
		return p.parseModulePhrase(module, phrase)
	}
	p.advance() // the name
	if isCapitalName(tok.Literal) {
		return p.parseGroupConstruct(tok)
	}
	// A name followed by [ is indexing (tasks[1]) and a name
	// followed by - is subtraction (age - 1), so those only start
	// call inputs for a task the file defines with inputs. A known
	// no-input task is a call with no inputs, so say total - 1 and
	// say names[1] keep working when total/names are tasks.
	next := p.current()
	if p.knownTasks[tok.Literal] {
		if !p.taskHasInputs[tok.Literal] {
			return &Call{Name: tok.Literal, Line: tok.Line, Column: tok.Column}, nil
		}
		args, err := p.parseCallArgs()
		if err != nil {
			return nil, err
		}
		return &Call{Name: tok.Literal, Args: args, Line: tok.Line, Column: tok.Column}, nil
	}
	if canStartArg(next) && next.Type != lexer.LBracket && next.Type != lexer.Minus &&
		!p.phraseStops[next.Literal] {
		args, err := p.parseCallArgs()
		if err != nil {
			return nil, err
		}
		return &Call{Name: tok.Literal, Args: args, Line: tok.Line, Column: tok.Column}, nil
	}
	return &Variable{Name: tok.Literal, Line: tok.Line, Column: tok.Column}, nil
}

// parseListOrMap parses [item, ...], [key = value, ...] and [] of type.
func (p *parser) parseListOrMap() (Expression, error) {
	open := p.advance() // [
	if p.current().Type == lexer.RBracket {
		p.advance()
		list := &ListLiteral{Line: open.Line, Column: open.Column}
		if p.current().Type == lexer.Of {
			p.advance()
			typ, err := p.parseTypeRef()
			if err != nil {
				return nil, err
			}
			list.ElemType = typ.String()
			list.ElemTypeRef = typ
		}
		return list, nil
	}

	first, err := p.parseExpr(0, false)
	if err != nil {
		return nil, err
	}
	if p.current().Type == lexer.Assign {
		// Map literal: key = value pairs.
		mapLit := &MapLiteral{Line: open.Line, Column: open.Column}
		key := first
		for {
			p.advance() // =
			value, err := p.parseExpression()
			if err != nil {
				return nil, err
			}
			mapLit.Pairs = append(mapLit.Pairs, MapPair{Key: key, Value: value})
			if p.current().Type != lexer.Comma {
				break
			}
			p.advance()
			if p.current().Type == lexer.RBracket {
				break // trailing comma
			}
			key, err = p.parseExpr(0, false)
			if err != nil {
				return nil, err
			}
			if p.current().Type != lexer.Assign {
				return nil, p.errorAt(p.current(),
					"This map entry is missing its = value part.",
					"Write every entry like: \"name\" = \"Ali\"")
			}
		}
		if p.current().Type != lexer.RBracket {
			return nil, p.errorAt(p.current(),
				"This map is missing its closing ].",
				"Add a ] at the end, like: [\"name\" = \"Ali\"]")
		}
		p.advance()
		return mapLit, nil
	}

	list := &ListLiteral{Items: []Expression{first}, Line: open.Line, Column: open.Column}
	for p.current().Type == lexer.Comma {
		p.advance()
		if p.current().Type == lexer.RBracket {
			break // trailing comma
		}
		item, err := p.parseExpr(0, false)
		if err != nil {
			return nil, err
		}
		if p.current().Type == lexer.Assign {
			return nil, p.errorAt(p.current(),
				"This looks like a map entry inside a list.",
				"Use key = value for every entry to make a map, or plain values to make a list.")
		}
		list.Items = append(list.Items, item)
	}
	if p.current().Type != lexer.RBracket {
		return nil, p.errorAt(p.current(),
			"This list is missing its closing ].",
			"Add a ] at the end, like: [\"apple\", \"banana\"]")
	}
	p.advance()
	return list, nil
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
		sub := &parser{
			file: p.file, source: p.source, tokens: part.Tokens,
			knownTasks: p.knownTasks, knownGroups: p.knownGroups, knownMethods: p.knownMethods,
			groupFields:   p.groupFields,
			taskHasInputs: p.taskHasInputs, methodHasInputs: p.methodHasInputs,
		}
		if len(part.Tokens) == 1 { // only EOF: "[]"
			return nil, p.errorAt(lexer.Token{Line: part.Line, Column: part.Column},
				"These brackets in the text are empty, so there is no value to put here.",
				"Put a value inside, like \"Hello [name]\", or write \\[ for a literal bracket.")
		}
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

// lowerWord lower-cases ASCII letters in a word.
func lowerWord(word string) string {
	out := []byte(word)
	for i, c := range out {
		if c >= 'A' && c <= 'Z' {
			out[i] = c + ('a' - 'A')
		}
	}
	return string(out)
}

// isKeywordWord reports whether a small-letter word is a keyword.
func isKeywordWord(word string) bool {
	switch word {
	case "say", "yes", "no", "true", "false", "if", "else", "then",
		"check", "when", "repeat", "for", "in", "to", "while", "stop",
		"skip", "add", "subtract", "remove", "from", "keep", "as", "of",
		"and", "or", "not", "is", "empty", "contains", "mod", "nothing",
		"give", "fail", "try", "catch", "use", "ask", "expect", "returns":
		return true
	}
	return false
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
	case lexer.Prop:
		return fmt.Sprintf("the utility prop %s", tok.Literal)
	case lexer.Newline:
		return "the end of the line"
	case lexer.EOF:
		return "the end of the file"
	default:
		return fmt.Sprintf("%q", tok.Type.String())
	}
}
