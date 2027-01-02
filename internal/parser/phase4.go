// Phase 4 syntax (spec 3.2, 3.7, 3.8, 3.9, 4.2): tasks, groups,
// methods, failures, try/catch, or else, use lines, ask, conversions
// and expect.
//
// Calls have no parentheses and take every comma-separated value
// after them to the end of the expression or statement (spec 3.7):
//
//	total = total_of 10, 25
//	greet "Zain"
//
// That makes an inner multi-input call ambiguous, so store its
// result in a variable first, exactly as the spec says. The parser
// pre-scans the file for task, group and method names so a known
// task used with no inputs (greet on its own line) and a method
// used with no inputs (ali.describe) are still calls, and so an
// unknown name followed by values parses as a call the checker can
// report with a closest-name suggestion. One Phase 3 error is kept
// on purpose: a name followed by a plain number on its own line
// (age 16) is still reported as a missing =, not as a call.
package parser

import (
	"fmt"
	"strconv"
	"unicode"

	"github.com/mubasher-chaudhary/Tricks/internal/lexer"
)

// TypeRef is a written type: number, decimal, text, bool, a group
// name such as User, list of <type>, or map of <key> to <value>.
// Elem is the list element or map value; Key is the map key.
type TypeRef struct {
	Name   string
	Elem   *TypeRef
	Key    *TypeRef
	Line   int
	Column int
}

// String writes the type the way Tricks writes it.
func (t *TypeRef) String() string {
	if t == nil {
		return ""
	}
	if (t.Name == "list" || t.Name == "channel") && t.Elem != nil {
		return t.Name + " of " + t.Elem.String()
	}
	if t.Name == "map" && t.Key != nil && t.Elem != nil {
		return "map of " + t.Key.String() + " to " + t.Elem.String()
	}
	return t.Name
}

// InputDecl is one task input, optionally typed: first number.
type InputDecl struct {
	Name   string
	Type   *TypeRef // nil when the type is inferred
	Line   int
	Column int
}

// TaskDecl defines a task, or a method when Group is set:
//
//	to greet name
//	to total_of first number, second number returns number
//	to User.describe
type TaskDecl struct {
	Name       string
	Group      string // receiver group for a method; "" for a plain task
	Inputs     []InputDecl
	ReturnType *TypeRef // nil when inferred or when nothing is given
	Body       []Statement
	// Native marks a declaration-only task in a native library's
	// api.trx: native to new_uuid returns text. The Go package in
	// the library's go/ folder provides the body. NativeCanFail is
	// the written "can fail" suffix; the Go function then returns
	// an error as its last result.
	Native        bool
	NativeCanFail bool
	Line          int
	Column        int
}

// FieldDecl is one group field, typed, defaulted, or both:
//
//	Id number
//	IsAdmin = no
//	Title text = "untitled"
type FieldDecl struct {
	Name    string
	Type    *TypeRef   // nil when inferred from Default
	Default Expression // nil when the field must be given at construction
	Line    int
	Column  int
}

// GroupDecl defines a group (struct):
//
//	a User has
//	    Id number
//	    Name text
type GroupDecl struct {
	Name   string
	Fields []FieldDecl
	Line   int
	Column int
}

// GiveStatement returns from a task: give <expression>, or bare
// give. In a web route it answers the request instead, and Format
// ("json" or "html") and Status (give item, status 201) may be set.
type GiveStatement struct {
	Value  Expression // nil for a bare give
	Format string     // "", "json" or "html" (routes only)
	Status int        // 0 when no status was written (routes only)
	Line   int
	Column int
}

// FailStatement stops with a failure: fail "message". Status is set
// only for the web form fail 404 "message" (a later phase).
type FailStatement struct {
	Message Expression
	Status  int // 0 when no status was written
	Line    int
	Column  int
}

// TryStatement is try/catch (spec 3.9). CatchName holds the failure
// message as text inside the catch block.
type TryStatement struct {
	Body      []Statement
	CatchName string
	Catch     []Statement
	Line      int
	Column    int
}

// UseStatement opts into a standard module: use files. Path is set
// only for the escape hatch use go "database/sql" (spec 4.2).
type UseStatement struct {
	Module string
	Path   string
	Line   int
	Column int
}

// ExpectStatement checks a yes/no value and fails the program in
// plain words when it is no: expect total = 35. tricks test (a later
// step) builds on it.
type ExpectStatement struct {
	Value  Expression
	Line   int
	Column int
}

// FieldAssignStatement sets one group field: ali.Email = "new".
// Target is a Property (possibly chained, like ali.Address.City).
type FieldAssignStatement struct {
	Target Expression
	Value  Expression
	Line   int
	Column int
}

// ExprStatement is a call (or module phrase) used as a whole line:
//
//	greet "Zain"
//	ali.rename "Zain"
type ExprStatement struct {
	Value  Expression
	Line   int
	Column int
}

func (*TaskDecl) statement()             {}
func (*GroupDecl) statement()            {}
func (*GiveStatement) statement()        {}
func (*FailStatement) statement()        {}
func (*TryStatement) statement()         {}
func (*UseStatement) statement()         {}
func (*ExpectStatement) statement()      {}
func (*FieldAssignStatement) statement() {}
func (*ExprStatement) statement()        {}

// Call calls a task by name with comma-separated inputs, no
// parentheses: total_of 10, 25. A bare method call inside its own
// group (describe inside a User method) also parses as a Call; the
// checker resolves it.
type Call struct {
	Name   string
	Args   []Expression
	Line   int
	Column int
}

// MethodCall calls a method with inputs: ali.rename "Zain". A
// method with no inputs (ali.describe) parses as a Property and
// the checker resolves it as a method or a field.
type MethodCall struct {
	Base   Expression
	Name   string
	Args   []Expression
	Line   int
	Column int
}

// FieldValue is one Name value pair in a group construction.
type FieldValue struct {
	Name   string
	Value  Expression
	Line   int
	Column int
}

// GroupConstruct builds a group value:
//
//	ali = User Id 1, Name "Ali", Email "ali@example.com"
type GroupConstruct struct {
	Group  string
	Fields []FieldValue
	Line   int
	Column int
}

// Ask reads one line of text from the person running the program:
//
//	user_name = ask "What is your name? "
type Ask struct {
	Prompt Expression
	Line   int
	Column int
}

// Conversion changes a value's type explicitly: number from x,
// decimal from x, text from x. To is "number", "decimal" or "text".
type Conversion struct {
	To     string
	Value  Expression
	Line   int
	Column int
}

// OrElse gives a fallback when the value fails (spec 3.9):
//
//	age = number from ask "Age? " or else 0
type OrElse struct {
	Value    Expression
	Fallback Expression
	Line     int
	Column   int
}

// ModulePhrase is a standard-library phrase such as read file "x"
// (use files) or fetch "https://..." (use http). The checker asks
// for the missing use line when a file uses a phrase without it.
// Extra holds the wait unit (seconds, ...) and, for read json, the
// written type; ExtraType is that type parsed. Body is set only
// for web routes, which arrive with use web in a later phase.
type ModulePhrase struct {
	Module    string // the use line this phrase needs: files, http, ...
	Phrase    string // the phrase as written, e.g. "read file"
	Args      []Expression
	Extra     string
	ExtraType *TypeRef // read json x as User / as list of User
	Body      []Statement
	Line      int
	Column    int
}

func (*Call) expression()           {}
func (*MethodCall) expression()     {}
func (*GroupConstruct) expression() {}
func (*Ask) expression()            {}
func (*Conversion) expression()     {}
func (*OrElse) expression()         {}
func (*ModulePhrase) expression()   {}

// isCapitalName reports whether a name starts with a capital letter,
// the group/field convention (spec section 2).
func isCapitalName(name string) bool {
	for _, r := range name {
		return unicode.IsUpper(r)
	}
	return false
}

// isTypeWord reports whether a word names a built-in type.
func isTypeWord(word string) bool {
	switch word {
	case "number", "decimal", "text", "bool", "time":
		return true
	}
	return false
}

// scanDeclarations pre-scans tokens for task, group and method
// names, wherever they are defined in the file, so calls parse the
// same before and after their definition.
func (p *parser) scanDeclarations() {
	p.knownTasks = map[string]bool{}
	p.knownGroups = map[string]bool{}
	p.knownMethods = map[string]bool{}
	p.groupFields = map[string]map[string]bool{}
	p.taskHasInputs = map[string]bool{}
	p.methodHasInputs = map[string]bool{}
	// hasInputs reports whether the declaration line starting at
	// token index from names any input before returns/the line end.
	hasInputs := func(from int) bool {
		for j := from; j < len(p.tokens); j++ {
			switch p.tokens[j].Type {
			case lexer.Newline, lexer.Returns, lexer.EOF, lexer.Dedent:
				return false
			case lexer.Ident:
				return true
			}
		}
		return false
	}
	for i, tok := range p.tokens {
		at := func(offset int) lexer.Token {
			if i+offset < len(p.tokens) {
				return p.tokens[i+offset]
			}
			return lexer.Token{Type: lexer.EOF}
		}
		// Declarations start a line; the to in add 5 to count or
		// for n in 1 to end is not a task definition.
		lineStart := i == 0 || p.tokens[i-1].Type == lexer.Newline ||
			p.tokens[i-1].Type == lexer.Indent || p.tokens[i-1].Type == lexer.Dedent
		if !lineStart {
			continue
		}
		switch {
		case tok.Type == lexer.Ident && tok.Literal == "native" &&
			at(1).Type == lexer.To && at(2).Type == lexer.Ident:
			if at(3).Type == lexer.Dot && at(4).Type == lexer.Ident {
				p.knownMethods[at(4).Literal] = true
				p.methodHasInputs[at(4).Literal] = hasInputs(i + 5)
			} else {
				p.knownTasks[at(2).Literal] = true
				p.taskHasInputs[at(2).Literal] = hasInputs(i + 3)
			}
		case tok.Type == lexer.To && at(1).Type == lexer.Ident:
			if at(2).Type == lexer.Dot && at(3).Type == lexer.Ident {
				p.knownMethods[at(3).Literal] = true
				p.methodHasInputs[at(3).Literal] = hasInputs(i + 4)
			} else {
				p.knownTasks[at(1).Literal] = true
				p.taskHasInputs[at(1).Literal] = hasInputs(i + 2)
			}
		case tok.Type == lexer.Ident && tok.Literal == "a" &&
			at(1).Type == lexer.Ident && isCapitalName(at(1).Literal) &&
			at(2).Type == lexer.Ident && at(2).Literal == "has":
			p.knownGroups[at(1).Literal] = true
			fields := map[string]bool{}
			// Field lines are the indented block under the
			// declaration; each starts with a Capital name.
			for j := i + 3; j < len(p.tokens); j++ {
				tok := p.tokens[j]
				if tok.Type == lexer.Dedent || tok.Type == lexer.EOF {
					break
				}
				lineStart := j == 0 || p.tokens[j-1].Type == lexer.Newline ||
					p.tokens[j-1].Type == lexer.Indent
				if lineStart && tok.Type == lexer.Ident && isCapitalName(tok.Literal) {
					fields[tok.Literal] = true
				}
			}
			p.groupFields[at(1).Literal] = fields
		}
	}
}

// canStartArg reports whether a token can begin a call input value.
func canStartArg(tok lexer.Token) bool {
	switch tok.Type {
	case lexer.Int, lexer.Decimal, lexer.String, lexer.Yes, lexer.No,
		lexer.Nothing, lexer.Ident, lexer.LBracket, lexer.LParen,
		lexer.Minus, lexer.Not, lexer.Ask:
		return true
	}
	return false
}

// parseCallArgs parses comma-separated inputs. Each input stops at
// the comma, and or else is left for the whole call, so
// divide a, b or else 0 falls back when the call fails.
func (p *parser) parseCallArgs() ([]Expression, error) {
	var args []Expression
	if !canStartArg(p.current()) {
		return args, nil
	}
	for {
		arg, err := p.parseExpr(2, true)
		if err != nil {
			return nil, err
		}
		args = append(args, arg)
		if p.current().Type != lexer.Comma {
			return args, nil
		}
		// give make_item title, status 201: the , status tail
		// belongs to the give, not to this call's inputs.
		if next, after := p.peekAt(1), p.peekAt(2); next.Type == lexer.Ident &&
			next.Literal == "status" && after.Type == lexer.Int {
			return args, nil
		}
		p.advance() // ,
		if !canStartArg(p.current()) {
			return nil, p.errorAt(p.current(),
				"I expected another value after the comma.",
				"Give every input a value, like: total_of 10, 25")
		}
	}
}

// parseTypeRef reads a written type: number, decimal, text, bool, a
// group name, or list of <type>.
func (p *parser) parseTypeRef() (*TypeRef, error) {
	tok := p.current()
	// yes-no is the written form of the bool type in needs and
	// channel types: channel of yes-no.
	if tok.Type == lexer.Yes && p.peekAt(1).Type == lexer.Minus && p.peekAt(2).Type == lexer.No {
		p.advance() // yes
		p.advance() // -
		p.advance() // no
		return &TypeRef{Name: "bool", Line: tok.Line, Column: tok.Column}, nil
	}
	if tok.Type == lexer.Nothing {
		p.advance()
		return &TypeRef{Name: "nothing", Line: tok.Line, Column: tok.Column}, nil
	}
	if tok.Type != lexer.Ident {
		return nil, p.errorAt(tok,
			"I expected a type name here.",
			"Tricks types are written as words: number, decimal, text, a group name like User, or list of text.")
	}
	p.advance()
	ref := &TypeRef{Name: tok.Literal, Line: tok.Line, Column: tok.Column}
	if tok.Literal == "channel" {
		if p.current().Type != lexer.Of {
			return nil, p.errorAt(p.current(),
				"I expected the word of after channel.",
				"Write the type like: channel of text")
		}
		p.advance() // of
		elem, err := p.parseTypeRef()
		if err != nil {
			return nil, err
		}
		ref.Elem = elem
	}
	if tok.Literal == "list" {
		if p.current().Type != lexer.Of {
			return nil, p.errorAt(p.current(),
				"I expected the word of after list.",
				"Write the type like: list of text")
		}
		p.advance() // of
		elem, err := p.parseTypeRef()
		if err != nil {
			return nil, err
		}
		ref.Elem = elem
	}
	if tok.Literal == "map" {
		if p.current().Type == lexer.Of {
			p.advance() // of
		}
		key, err := p.parseTypeRef()
		if err != nil {
			return nil, err
		}
		if p.current().Type != lexer.To {
			return nil, p.errorAt(p.current(),
				"I expected the word to in this map type.",
				"Write the type like: map of text to number")
		}
		p.advance() // to
		elem, err := p.parseTypeRef()
		if err != nil {
			return nil, err
		}
		ref.Key = key
		ref.Elem = elem
	}
	return ref, nil
}

// parseTaskDecl parses to name inputs [returns type] with a block,
// and the method form to Group.name.
func (p *parser) parseTaskDecl() (Statement, error) {
	return p.parseTaskDeclNative(false)
}

// parseNativeTaskDecl parses a native library declaration:
// native to new_uuid returns text, with an optional can fail
// suffix and no body. The checker restricts these to the api.trx
// of a native Tiki library.
func (p *parser) parseNativeTaskDecl() (Statement, error) {
	return p.parseTaskDeclNative(true)
}

func (p *parser) parseTaskDeclNative(native bool) (Statement, error) {
	start := p.current()
	if native {
		p.advance() // native
	}
	p.advance() // to
	name := p.current()
	if name.Type != lexer.Ident {
		return nil, p.errorAt(name,
			"to needs a task name after it.",
			"Write it like: to greet name, with the instructions indented under it. Built-in keywords such as add cannot be task names.")
	}
	p.advance()
	decl := &TaskDecl{Name: name.Literal, Native: native, Line: start.Line, Column: start.Column}
	if p.current().Type == lexer.Dot {
		// to User.describe — a method on a group.
		p.advance() // .
		method := p.current()
		if method.Type != lexer.Ident {
			return nil, p.errorAt(method,
				"I expected a method name after the dot.",
				"Write it like: to User.describe")
		}
		p.advance()
		decl.Group = name.Literal
		decl.Name = method.Literal
	}
	inputs, err := p.parseInputs()
	if err != nil {
		return nil, err
	}
	decl.Inputs = inputs
	if p.current().Type == lexer.Returns {
		p.advance()
		returnType, err := p.parseTypeRef()
		if err != nil {
			return nil, err
		}
		decl.ReturnType = returnType
	}
	if native {
		if p.current().Type == lexer.Ident && p.current().Literal == "can" &&
			p.peekAt(1).Type == lexer.Fail {
			p.advance() // can
			p.advance() // fail
			decl.NativeCanFail = true
		}
		if p.current().Type == lexer.Newline && p.peekAt(1).Type == lexer.Indent {
			return nil, p.errorAt(start,
				"A native task has no Tricks body; its Go package provides the work.",
				"Remove the indented block. Write only the declaration, like: native to new_uuid returns text")
		}
		return decl, nil
	}
	body, err := p.parseBlock(start)
	if err != nil {
		return nil, err
	}
	decl.Body = body
	return decl, nil
}

// parseInputs reads task inputs up to returns or the end of the
// line. Inputs are comma-separated, each optionally typed:
//
//	first number, second number
//	name
func (p *parser) parseInputs() ([]InputDecl, error) {
	var inputs []InputDecl
	for {
		switch p.current().Type {
		case lexer.Newline, lexer.Dedent, lexer.EOF, lexer.Returns:
			return inputs, nil
		case lexer.Comma:
			comma := p.advance()
			if p.current().Type != lexer.Ident {
				return nil, p.errorAt(comma,
					"I expected another input name after the comma.",
					"Write inputs like: to total_of first number, second number")
			}
			continue
		}
		name := p.current()
		if name.Type != lexer.Ident {
			return nil, p.errorAt(name,
				fmt.Sprintf("I expected an input name here, but found %s.", describe(name)),
				"Write inputs after the task name, like: to total_of first number, second number")
		}
		p.advance()
		input := InputDecl{Name: name.Literal, Line: name.Line, Column: name.Column}
		// A type word or group name right after the input name is
		// its type: first number, owner User, tags list of text.
		if next := p.current(); next.Type == lexer.Yes &&
			p.peekAt(1).Type == lexer.Minus && p.peekAt(2).Type == lexer.No {
			typ, err := p.parseTypeRef()
			if err != nil {
				return nil, err
			}
			input.Type = typ
		} else if next := p.current(); next.Type == lexer.Ident &&
			(isTypeWord(next.Literal) || isCapitalName(next.Literal) || next.Literal == "list" || next.Literal == "map") {
			typ, err := p.parseTypeRef()
			if err != nil {
				return nil, err
			}
			input.Type = typ
		}
		inputs = append(inputs, input)
	}
}

// parseGroupDecl parses a User has with its indented field lines.
func (p *parser) parseGroupDecl() (Statement, error) {
	start := p.advance() // a
	name := p.advance()  // User
	p.advance()          // has
	decl := &GroupDecl{Name: name.Literal, Line: start.Line, Column: start.Column}
	p.skipNewlines()
	if p.current().Type != lexer.Indent {
		return nil, p.errorAt(start,
			fmt.Sprintf("The group %s needs its fields indented under it.", name.Literal),
			"Indent each field with 4 spaces, like:\n    Id number\n    Name text")
	}
	p.advance() // indent
	p.skipNewlines()
	for p.current().Type != lexer.Dedent && p.current().Type != lexer.EOF {
		field, err := p.parseFieldDecl()
		if err != nil {
			return nil, err
		}
		decl.Fields = append(decl.Fields, field)
		if err := p.expectLineEnd(); err != nil {
			return nil, err
		}
		p.skipNewlines()
	}
	if p.current().Type == lexer.Dedent {
		p.advance()
	}
	if len(decl.Fields) == 0 {
		return nil, p.errorAt(start,
			fmt.Sprintf("The group %s has no fields.", name.Literal),
			"Put at least one field under it, indented with 4 spaces, like: Name text")
	}
	p.blockJustEnded = true
	return decl, nil
}

// parseFieldDecl parses one field line: Name text, IsAdmin = no, or
// Title text = "untitled".
func (p *parser) parseFieldDecl() (FieldDecl, error) {
	name := p.current()
	if name.Type != lexer.Ident {
		return FieldDecl{}, p.errorAt(name,
			fmt.Sprintf("I expected a field name here, but found %s.", describe(name)),
			"Write each field on its own line, like: Name text, or with a default: IsAdmin = no")
	}
	p.advance()
	field := FieldDecl{Name: name.Literal, Line: name.Line, Column: name.Column}
	if next := p.current(); next.Type == lexer.Ident {
		typ, err := p.parseTypeRef()
		if err != nil {
			return FieldDecl{}, err
		}
		field.Type = typ
	}
	if p.current().Type == lexer.Assign {
		p.advance() // =
		value, err := p.parseExpression()
		if err != nil {
			return FieldDecl{}, err
		}
		field.Default = value
	}
	return field, nil
}

// parseTry parses try with its block, then catch problem with a block.
func (p *parser) parseTry() (Statement, error) {
	start := p.advance() // try
	body, err := p.parseBlock(start)
	if err != nil {
		return nil, err
	}
	p.blockJustEnded = false
	if p.current().Type != lexer.Catch {
		return nil, p.errorAt(start,
			"This try has no catch under it, so a failure would have nowhere to go.",
			"Add catch problem at the same indentation, with what to do when it fails indented under it.")
	}
	catchTok := p.advance() // catch
	stmt := &TryStatement{Body: body, CatchName: "problem", Line: start.Line, Column: start.Column}
	if p.current().Type == lexer.Ident {
		stmt.CatchName = p.advance().Literal
	}
	catchBody, err := p.parseBlock(catchTok)
	if err != nil {
		return nil, err
	}
	stmt.Catch = catchBody
	return stmt, nil
}

// parseUse parses use <module>, or use go "database/sql".
func (p *parser) parseUse() (Statement, error) {
	start := p.advance() // use
	module := p.current()
	if module.Type != lexer.Ident {
		return nil, p.errorAt(module,
			"use needs a module name after it.",
			"Write it like: use files, at the top of the file.")
	}
	p.advance()
	name := module.Literal
	// A copied component may carry a numbered preset name:
	// use sidebar-01 loads components/sidebar-01.trx.
	for p.current().Type == lexer.Minus &&
		(p.peekAt(1).Type == lexer.Ident || p.peekAt(1).Type == lexer.Int) {
		p.advance() // -
		name += "-" + p.advance().Literal
	}
	stmt := &UseStatement{Module: name, Line: start.Line, Column: start.Column}
	if p.current().Type == lexer.String {
		path := p.advance()
		if len(path.Parts) != 1 || path.Parts[0].Tokens != nil {
			return nil, p.errorAt(path,
				"The path in a use line must be plain text.",
				"Write it like: use go \"database/sql\"")
		}
		stmt.Path = path.Parts[0].Text
	}
	return stmt, nil
}

// parseGive parses give <expression>, a bare give, and the route
// forms give json value, give html "...", give value, status 201
// and give status 204 (spec 4.1). The checker restricts the route
// forms to routes.
func (p *parser) parseGive() (Statement, error) {
	start := p.advance() // give
	stmt := &GiveStatement{Line: start.Line, Column: start.Column}
	// give json value / give html "...": json and html are format
	// words only when a value follows, so give json still gives a
	// variable called json.
	if tok := p.current(); tok.Type == lexer.Ident &&
		(tok.Literal == "json" || tok.Literal == "html") && canStartArg(p.peekAt(1)) {
		stmt.Format = tok.Literal
		p.advance()
	}
	// give status 204: a bare give with a status.
	if tok := p.current(); tok.Type == lexer.Ident && tok.Literal == "status" &&
		p.peekAt(1).Type == lexer.Int {
		p.advance() // status
		number := p.advance()
		status, err := strconv.Atoi(number.Literal)
		if err != nil {
			return nil, p.errorAt(number,
				"That status number is too large to be an HTTP status.",
				"Write it like: give status 204")
		}
		if status == 0 {
			status = -1
		}
		stmt.Status = status
		return stmt, nil
	}
	switch p.current().Type {
	case lexer.Newline, lexer.Dedent, lexer.EOF:
		return stmt, nil
	}
	value, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	stmt.Value = value
	status, err := p.parseStatusTail()
	if err != nil {
		return nil, err
	}
	stmt.Status = status
	return stmt, nil
}

// parseFail parses fail "message" and the web form fail 404 "message".
func (p *parser) parseFail() (Statement, error) {
	start := p.advance() // fail
	stmt := &FailStatement{Line: start.Line, Column: start.Column}
	if p.current().Type == lexer.Int && canStartArg(p.peekAt(1)) {
		var status int
		if _, err := fmt.Sscanf(p.current().Literal, "%d", &status); err == nil {
			if status == 0 {
				status = -1 // written, but not a real status
			}
			stmt.Status = status
			p.advance()
		}
	}
	if !canStartArg(p.current()) {
		return nil, p.errorAt(p.current(),
			"fail needs a message saying what went wrong.",
			"Write it like: fail \"Cannot divide by zero\"")
	}
	message, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	stmt.Message = message
	return stmt, nil
}

// parseGroupConstruct parses User Id 1, Name "Ali" after the group
// name has been read. With no field pairs it builds a value from
// defaults alone; the checker reports any missing required field.
func (p *parser) parseGroupConstruct(name lexer.Token) (Expression, error) {
	construct := &GroupConstruct{Group: name.Literal, Line: name.Line, Column: name.Column}
	for p.current().Type == lexer.Ident && isCapitalName(p.current().Literal) {
		field := p.advance()
		if !canStartArg(p.current()) {
			return nil, p.errorAt(p.current(),
				fmt.Sprintf("The field %s needs a value after it.", field.Literal),
				fmt.Sprintf("Write it like: %s %s value, with the other fields after commas.", name.Literal, field.Literal))
		}
		value, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		construct.Fields = append(construct.Fields, FieldValue{
			Name: field.Literal, Value: value, Line: field.Line, Column: field.Column,
		})
		if p.current().Type != lexer.Comma {
			break
		}
		// A comma followed by another field of this group
		// continues the construction; any other comma belongs to
		// the caller (a list item, a call input, ...), which is
		// what makes [User Name "Ali", User Name "Zain"] a list
		// of two Users.
		if next := p.peekAt(1); next.Type == lexer.Ident && isCapitalName(next.Literal) &&
			p.continuesConstruction(name.Literal, next.Literal) {
			p.advance() // ,
			continue
		}
		break
	}
	return construct, nil
}

// continuesConstruction reports whether a comma plus Capital name
// continues this construction. A known field does; so does an
// unknown name, so the checker can suggest the closest field
// (Emai -> Email). A known group name does not: it starts the
// next list item or call input, as in
// [User Name "Ali", User Name "Zain"].
func (p *parser) continuesConstruction(group, next string) bool {
	if p.groupFields[group][next] {
		return true
	}
	return !p.knownGroups[next]
}

// modulePhraseAt recognises a standard-library phrase starting at
// the current name token, without consuming anything. It returns
// the module the phrase needs and the phrase as written.
func (p *parser) modulePhraseAt() (module, phrase string, ok bool) {
	name := p.current()
	if name.Type != lexer.Ident {
		return "", "", false
	}
	next := p.peekAt(1)
	nextIs := func(word string) bool {
		return next.Type == lexer.Ident && next.Literal == word
	}
	switch name.Literal {
	case "read":
		if nextIs("file") {
			return "files", "read file", true
		}
		if nextIs("json") {
			return "json", "read json", true
		}
	case "fetch":
		if canStartArg(next) {
			return "http", "fetch", true
		}
	case "round":
		if canStartArg(next) {
			return "math", "round", true
		}
	case "uppercase", "lowercase":
		if next.Type == lexer.Of {
			return "text", name.Literal + " of", true
		}
	case "trim":
		if canStartArg(next) {
			return "text", "trim", true
		}
	case "split":
		if canStartArg(next) {
			return "text", "split", true
		}
	case "join":
		if canStartArg(next) {
			return "text", "join", true
		}
	case "get":
		if nextIs("setting") {
			return "env", "get setting", true
		}
	case "turn":
		if canStartArg(next) {
			return "json", "turn into json", true
		}
	case "file":
		// file "config.txt" exists, file path exists, and
		// file config.Path exists. A plain variable called file
		// (file = "...", say file) is not a phrase.
		if (next.Type == lexer.String || next.Type == lexer.Ident) &&
			p.peekAt(2).Type == lexer.Ident && p.peekAt(2).Literal == "exists" {
			return "files", "file exists", true
		}
		if next.Type == lexer.Ident && p.peekAt(2).Type == lexer.Dot &&
			p.peekAt(3).Type == lexer.Ident &&
			p.peekAt(4).Type == lexer.Ident && p.peekAt(4).Literal == "exists" {
			return "files", "file exists", true
		}
	case "write", "append":
		// write "..." to file "..." — only when to file follows
		// on the same line, so a task called write still works.
		for i := 1; ; i++ {
			tok := p.peekAt(i)
			if tok.Type == lexer.Newline || tok.Type == lexer.EOF || tok.Type == lexer.Dedent {
				break
			}
			if tok.Type == lexer.To {
				after := p.peekAt(i + 1)
				if after.Type == lexer.Ident && after.Literal == "file" {
					return "files", name.Literal + " to file", true
				}
			}
		}
	case "delete":
		if nextIs("file") {
			return "files", "delete file", true
		}
	case "wait":
		if next.Type == lexer.Int || next.Type == lexer.Decimal || next.Type == lexer.Ident {
			return "time", "wait", true
		}
	case "send":
		// send "..." to url "..." — only when to url follows on
		// the same line, so a task called send still works and
		// the channel form (send x to inbox, a later phase) is
		// not mistaken for http.
		for i := 1; ; i++ {
			tok := p.peekAt(i)
			if tok.Type == lexer.Newline || tok.Type == lexer.EOF || tok.Type == lexer.Dedent {
				break
			}
			if tok.Type == lexer.To {
				after := p.peekAt(i + 1)
				if after.Type == lexer.Ident && after.Literal == "url" {
					return "http", "send to url", true
				}
			}
		}
	case "square":
		if nextIs("root") {
			return "math", "square root of", true
		}
	case "random":
		if nextIs("between") {
			return "math", "random between", true
		}
	case "format":
		if nextIs("time") {
			return "time", "format time", true
		}
	case "new_uuid":
		// new_uuid is the uuid module's value, like now/today.
		// An assignment or a task with that name is not a phrase.
		if next.Type != lexer.Assign && !p.knownTasks[name.Literal] {
			return "uuid", name.Literal, true
		}
	case "is_uuid", "normalize_uuid":
		if canStartArg(next) && !p.knownTasks[name.Literal] {
			return "uuid", name.Literal, true
		}
	case "now", "today":
		// now and today are the time module's values. An
		// assignment (now = ...) or a task with that name is
		// not a phrase.
		if next.Type != lexer.Assign && !p.knownTasks[name.Literal] {
			return "time", name.Literal, true
		}
	}
	return "", "", false
}

// parseModulePhrase parses a recognised standard-library phrase
// (spec 4.2). Each phrase takes plain values (parseUnary), so
// uppercase of name + "!" adds to the result; write/append/send
// and wait take a fuller expression before their closing words.
func (p *parser) parseModulePhrase(module, phrase string) (Expression, error) {
	start := p.advance() // the first word of the phrase
	node := &ModulePhrase{Module: module, Phrase: phrase, Line: start.Line, Column: start.Column}
	arg := func() error {
		value, err := p.parseUnary()
		if err != nil {
			return err
		}
		node.Args = append(node.Args, value)
		return nil
	}
	// argStopping parses an input that ends at one of the
	// phrase's own words, so turn ali into json and
	// file path exists read ali/path as variables, not calls.
	argStopping := func(words ...string) error {
		saved := p.phraseStops
		p.phraseStops = map[string]bool{}
		for _, word := range words {
			p.phraseStops[word] = true
		}
		err := arg()
		p.phraseStops = saved
		return err
	}
	word := func(want, example string) error {
		tok := p.current()
		if tok.Type != lexer.Ident || tok.Literal != want {
			return p.errorAt(tok,
				fmt.Sprintf("I expected the word %s here.", want),
				"Write it like: "+example)
		}
		p.advance()
		return nil
	}
	switch phrase {
	case "read file", "delete file":
		p.advance() // file
		if err := arg(); err != nil {
			return nil, err
		}
	case "read json":
		p.advance() // json
		if err := arg(); err != nil {
			return nil, err
		}
		if p.current().Type == lexer.As {
			p.advance()
			typ, err := p.parseTypeRef()
			if err != nil {
				return nil, err
			}
			node.Extra = typ.String()
			node.ExtraType = typ
		}
	case "fetch", "round", "trim", "is_uuid", "normalize_uuid":
		if err := arg(); err != nil {
			return nil, err
		}
	case "uppercase of", "lowercase of":
		p.advance() // of
		if err := arg(); err != nil {
			return nil, err
		}
	case "split":
		if err := argStopping("by"); err != nil {
			return nil, err
		}
		if err := word("by", "split names by \",\""); err != nil {
			return nil, err
		}
		if err := arg(); err != nil {
			return nil, err
		}
	case "join":
		if err := argStopping("with"); err != nil {
			return nil, err
		}
		if err := word("with", "join names with \", \""); err != nil {
			return nil, err
		}
		if err := arg(); err != nil {
			return nil, err
		}
	case "get setting":
		p.advance() // setting
		if err := arg(); err != nil {
			return nil, err
		}
	case "turn into json":
		if err := argStopping("into"); err != nil {
			return nil, err
		}
		if err := word("into", "turn user into json"); err != nil {
			return nil, err
		}
		if err := word("json", "turn user into json"); err != nil {
			return nil, err
		}
	case "file exists":
		if err := argStopping("exists"); err != nil {
			return nil, err
		}
		if err := word("exists", "file \"config.txt\" exists"); err != nil {
			return nil, err
		}
	case "write to file", "append to file":
		value, err := p.parseExpr(2, true)
		if err != nil {
			return nil, err
		}
		node.Args = append(node.Args, value)
		if p.current().Type != lexer.To {
			return nil, p.errorAt(p.current(),
				"I expected the words to file here.",
				"Write it like: write \"hello\" to file \"notes.txt\"")
		}
		p.advance() // to
		if err := word("file", "write \"hello\" to file \"notes.txt\""); err != nil {
			return nil, err
		}
		if err := arg(); err != nil {
			return nil, err
		}
	case "wait":
		// wait delay + 1 seconds: the amount is an expression
		// that stops at the unit word.
		amount, err := p.parseExpr(2, true)
		if err != nil {
			return nil, err
		}
		node.Args = append(node.Args, amount)
		unit := p.current()
		if unit.Type == lexer.Ident {
			node.Extra = unit.Literal
			p.advance()
		}
	case "send to url":
		value, err := p.parseExpr(2, true)
		if err != nil {
			return nil, err
		}
		node.Args = append(node.Args, value)
		if p.current().Type != lexer.To {
			return nil, p.errorAt(p.current(),
				"I expected the words to url here.",
				"Write it like: send \"hello\" to url \"https://example.com\"")
		}
		p.advance() // to
		if err := word("url", "send \"hello\" to url \"https://example.com\""); err != nil {
			return nil, err
		}
		if err := arg(); err != nil {
			return nil, err
		}
	case "square root of":
		if err := word("root", "square root of 16"); err != nil {
			return nil, err
		}
		if p.current().Type != lexer.Of {
			return nil, p.errorAt(p.current(),
				"I expected the word of here.",
				"Write it like: square root of 16")
		}
		p.advance() // of
		if err := arg(); err != nil {
			return nil, err
		}
	case "random between":
		if err := word("between", "random between 1 and 10"); err != nil {
			return nil, err
		}
		// The low end stops at the word and: parseExpr with a
		// minimum precedence above and (3) leaves it for us.
		low, err := p.parseExpr(4, true)
		if err != nil {
			return nil, err
		}
		node.Args = append(node.Args, low)
		if p.current().Type != lexer.And {
			return nil, p.errorAt(p.current(),
				"I expected the word and here.",
				"Write it like: random between 1 and 10")
		}
		p.advance() // and
		if err := arg(); err != nil {
			return nil, err
		}
	case "format time":
		if err := word("time", "format time now as \"2006-01-02\""); err != nil {
			return nil, err
		}
		if err := arg(); err != nil {
			return nil, err
		}
		if p.current().Type != lexer.As {
			return nil, p.errorAt(p.current(),
				"I expected the word as here.",
				"Write it like: format time now as \"2006-01-02\"")
		}
		p.advance() // as
		if err := arg(); err != nil {
			return nil, err
		}
	case "now", "today", "new_uuid":
		// No inputs: the phrase is the value itself.
	}
	return node, nil
}
