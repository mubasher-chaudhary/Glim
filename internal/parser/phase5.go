// Phase 5 syntax (spec 3.10, 4.1): use web routes, needs, start,
// serve folder, before every request, redirect, and concurrency —
// background, together, channel of, send to and receive from.
//
// Every Phase 5 word is contextual, recognised by position rather
// than by the lexer, exactly like a/has/number in Phase 4. That
// keeps background, channel, redirect and friends usable as
// ordinary variable names in programs that do not use them as
// keywords:
//
//	background = 5
//	say background
//
// A route is a method word, a plain-text path and an indented
// block, optionally with needs inputs read from the query string:
//
//	post "/users" needs name, age number
//	    give ["name" = name, "age" = age], status 201
package parser

import (
	"fmt"
	"strconv"

	"github.com/mubasher-chaudhary/Tricks/internal/lexer"
)

// NeedDecl is one required route input: needs name, age number.
// TypeName is text when no type was written; the other types are
// number, decimal and bool (written yes-no or bool).
type NeedDecl struct {
	Name     string
	TypeName string
	Line     int
	Column   int
}

// RouteStatement is one web route (spec 4.1):
//
//	get "/users/[id]"
//	    give ["id" = param "id"]
type RouteStatement struct {
	Method string // get, post, put, patch or delete, as written
	Path   string // the plain-text path, e.g. /users/[id]
	Needs  []NeedDecl
	Body   []Statement
	Line   int
	Column int
}

// StartStatement starts the web server: start 8080. Port is an
// expression so start port works too; the checker validates a
// literal port and the generated code validates a computed one.
type StartStatement struct {
	Port   Expression
	Line   int
	Column int
}

// ServeStatement serves static files:
//
//	serve folder "public" at "/static"
type ServeStatement struct {
	Folder Expression
	At     Expression
	Line   int
	Column int
}

// BeforeStatement is the before every request hook: it runs before
// every route, and a give, fail or redirect inside it answers the
// request instead of the route.
type BeforeStatement struct {
	Body   []Statement
	Line   int
	Column int
}

// RedirectStatement answers a route with a redirect:
//
//	redirect "/login"
type RedirectStatement struct {
	Target Expression
	Line   int
	Column int
}

// BackgroundStatement runs its block in the background (a Go
// goroutine) while the rest of the program carries on:
//
//	background
//	    wait 2 seconds
//	    say "Finished background job"
type BackgroundStatement struct {
	Body   []Statement
	Line   int
	Column int
}

// TogetherStatement runs every statement in its block at the same
// time and waits for all of them (spec 3.10):
//
//	together
//	    fetch "https://api.example.com/users"
//	    fetch "https://api.example.com/orders"
type TogetherStatement struct {
	Body   []Statement
	Line   int
	Column int
}

// SendStatement sends a value into a channel: send "ready" to inbox.
type SendStatement struct {
	Value   Expression
	Channel Expression
	Line    int
	Column  int
}

func (*RouteStatement) statement()      {}
func (*StartStatement) statement()      {}
func (*ServeStatement) statement()      {}
func (*BeforeStatement) statement()     {}
func (*RedirectStatement) statement()   {}
func (*BackgroundStatement) statement() {}
func (*TogetherStatement) statement()   {}
func (*SendStatement) statement()       {}

// ChannelExpr makes a channel: channel of text, channel of Todo,
// channel of list of text. Elem is the written element type.
type ChannelExpr struct {
	Elem   *TypeRef
	Line   int
	Column int
}

// ReceiveExpr waits for the next value from a channel:
//
//	message = receive from inbox
type ReceiveExpr struct {
	Channel Expression
	Line    int
	Column  int
}

// WebHelperExpr reads one thing from the current request inside a
// route: param "id", query "search", header "Authorization", or
// body as map / body as User. Name holds the literal name for
// param/query/header; BodyType holds the written body type, with
// the name "map" for body as map.
type WebHelperExpr struct {
	Kind     string // param, query, header or body
	Name     string
	BodyType *TypeRef
	Line     int
	Column   int
}

func (*ChannelExpr) expression()   {}
func (*ReceiveExpr) expression()   {}
func (*WebHelperExpr) expression() {}

// phase5StatementAt recognises a Phase 5 statement starting at the
// current name token, without consuming anything. It returns ""
// when the line is an ordinary Phase 4 line (an assignment, a task
// call, a module phrase), so contextual words keep working as
// variable and task names.
func (p *parser) phase5StatementAt() string {
	name := p.current()
	if name.Type != lexer.Ident {
		return ""
	}
	next := p.peekAt(1)
	switch name.Literal {
	case "get", "post", "put", "patch", "delete":
		if next.Type == lexer.String {
			return "route"
		}
	case "start":
		if next.Type == lexer.Int || next.Type == lexer.Ident ||
			next.Type == lexer.String || next.Type == lexer.Decimal ||
			next.Type == lexer.Minus || next.Type == lexer.LParen {
			return "start"
		}
	case "serve":
		if next.Type == lexer.Ident && next.Literal == "folder" {
			return "serve"
		}
	case "before":
		if next.Type == lexer.Ident && next.Literal == "every" {
			return "before"
		}
	case "background", "together":
		// The block form stands alone on its line. Anything
		// else (background = 5, background "x") is an ordinary
		// assignment or task call.
		if next.Type == lexer.Newline || next.Type == lexer.Dedent || next.Type == lexer.EOF {
			return name.Literal
		}
	case "redirect":
		if canStartArg(next) && !p.knownTasks[name.Literal] {
			return "redirect"
		}
	case "send":
		// send value to channel, but send value to url "..."
		// stays the use http phrase, and a task called send
		// keeps working when there is no to on the line.
		for i := 1; ; i++ {
			tok := p.peekAt(i)
			if tok.Type == lexer.Newline || tok.Type == lexer.EOF || tok.Type == lexer.Dedent {
				return ""
			}
			if tok.Type == lexer.To {
				after := p.peekAt(i + 1)
				if after.Type == lexer.Ident && after.Literal == "url" {
					return ""
				}
				return "send"
			}
		}
	case "receive":
		if next.Type == lexer.From {
			return "receive"
		}
	}
	return ""
}

// parsePhase5Statement parses the statement phase5StatementAt found.
func (p *parser) parsePhase5Statement(kind string) (Statement, error) {
	switch kind {
	case "route":
		return p.parseRoute()
	case "start":
		start := p.advance() // start
		port, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		return &StartStatement{Port: port, Line: start.Line, Column: start.Column}, nil
	case "serve":
		return p.parseServe()
	case "before":
		return p.parseBefore()
	case "background", "together":
		start := p.advance()
		body, err := p.parseBlock(start)
		if err != nil {
			return nil, err
		}
		if kind == "background" {
			return &BackgroundStatement{Body: body, Line: start.Line, Column: start.Column}, nil
		}
		return &TogetherStatement{Body: body, Line: start.Line, Column: start.Column}, nil
	case "redirect":
		start := p.advance() // redirect
		target, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		return &RedirectStatement{Target: target, Line: start.Line, Column: start.Column}, nil
	case "send":
		return p.parseSend()
	case "receive":
		start := p.current()
		value, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		return &ExprStatement{Value: value, Line: start.Line, Column: start.Column}, nil
	}
	return nil, fmt.Errorf("tricks bug: unknown phase 5 statement %q", kind)
}

// plainText reads a text token that must be plain, with no
// [interpolation] inside, and returns its text.
func (p *parser) plainText(what, example string) (string, error) {
	tok := p.current()
	if tok.Type != lexer.String {
		return "", p.errorAt(tok,
			fmt.Sprintf("%s must be plain text in quotes.", what),
			"Write it like: "+example)
	}
	p.advance()
	if len(tok.Parts) != 1 || tok.Parts[0].Tokens != nil {
		return "", p.errorAt(tok,
			fmt.Sprintf("%s must be plain text, with no [value] inside it.", what),
			"Write it like: "+example)
	}
	return tok.Parts[0].Text, nil
}

// parseRoute parses a route header, its needs inputs and its block.
func (p *parser) parseRoute() (Statement, error) {
	start := p.advance() // get / post / put / patch / delete
	path, err := p.routePath(start)
	if err != nil {
		return nil, err
	}
	route := &RouteStatement{
		Method: start.Literal, Path: path,
		Line: start.Line, Column: start.Column,
	}
	if tok := p.current(); tok.Type == lexer.Ident && tok.Literal == "needs" {
		needs, err := p.parseNeeds()
		if err != nil {
			return nil, err
		}
		route.Needs = needs
	}
	body, err := p.parseBlock(start)
	if err != nil {
		return nil, err
	}
	route.Body = body
	return route, nil
}

// routePath reads a route path. Inside a route path [id] names a
// path value (spec 3.11), so the lexer's interpolation parts are
// read back as literal [name] segments; anything else inside the
// brackets is a friendly error.
func (p *parser) routePath(start lexer.Token) (string, error) {
	tok := p.current()
	if tok.Type != lexer.String {
		return "", p.errorAt(tok,
			"A route path must be plain text in quotes.",
			"Write it like: "+start.Literal+" \"/users/[id]\"")
	}
	p.advance()
	path := ""
	for _, part := range tok.Parts {
		if part.Tokens == nil {
			path += part.Text
			continue
		}
		if len(part.Tokens) == 2 && part.Tokens[0].Type == lexer.Ident &&
			part.Tokens[1].Type == lexer.EOF {
			path += "[" + part.Tokens[0].Literal + "]"
			continue
		}
		return "", p.errorAt(lexer.Token{Line: part.Line, Column: part.Column},
			"Inside a route path, [ ] names one path value, like [id].",
			"Write the path like: "+start.Literal+" \"/users/[id]\", and read the value with param \"id\".")
	}
	return path, nil
}

// parseNeeds parses needs name, age number, active yes-no. Inputs
// are text unless a type word follows the name.
func (p *parser) parseNeeds() ([]NeedDecl, error) {
	p.advance() // needs
	var needs []NeedDecl
	for {
		name := p.current()
		if name.Type != lexer.Ident {
			return nil, p.errorAt(name,
				"needs a name for every required input.",
				"Write it like: post \"/users\" needs name, age number")
		}
		p.advance()
		need := NeedDecl{Name: name.Literal, TypeName: "text", Line: name.Line, Column: name.Column}
		switch tok := p.current(); {
		case tok.Type == lexer.Ident && (tok.Literal == "text" || tok.Literal == "number" ||
			tok.Literal == "decimal" || tok.Literal == "bool"):
			need.TypeName = tok.Literal
			p.advance()
		case tok.Type == lexer.Yes && p.peekAt(1).Type == lexer.Minus && p.peekAt(2).Type == lexer.No:
			need.TypeName = "bool"
			p.advance() // yes
			p.advance() // -
			p.advance() // no
		case tok.Type == lexer.Ident:
			return nil, p.errorAt(tok,
				fmt.Sprintf("I don't know the needs type %q. Inputs are text, number, decimal or yes-no.", tok.Literal),
				"Write it like: needs name, age number, active yes-no. Leave the type out for text.")
		}
		needs = append(needs, need)
		if p.current().Type != lexer.Comma {
			return needs, nil
		}
		p.advance() // ,
	}
}

// parseServe parses serve folder "public" at "/static".
func (p *parser) parseServe() (Statement, error) {
	start := p.advance() // serve
	p.advance()          // folder
	if !canStartArg(p.current()) {
		return nil, p.errorAt(p.current(),
			"serve folder needs the folder name as text.",
			"Write it like: serve folder \"public\" at \"/static\"")
	}
	folder, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	if tok := p.current(); tok.Type != lexer.Ident || tok.Literal != "at" {
		return nil, p.errorAt(tok,
			"I expected the word at here, saying where the folder is served.",
			"Write it like: serve folder \"public\" at \"/static\"")
	}
	p.advance() // at
	if !canStartArg(p.current()) {
		return nil, p.errorAt(p.current(),
			"serve folder needs the address to serve at, as text.",
			"Write it like: serve folder \"public\" at \"/static\"")
	}
	at, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	return &ServeStatement{Folder: folder, At: at, Line: start.Line, Column: start.Column}, nil
}

// parseBefore parses before every request with its block.
func (p *parser) parseBefore() (Statement, error) {
	start := p.advance() // before
	p.advance()          // every
	if tok := p.current(); tok.Type != lexer.Ident || tok.Literal != "request" {
		return nil, p.errorAt(tok,
			"I expected the words before every request here.",
			"Write it like:\nbefore every request\n    say \"a request arrived\"")
	}
	p.advance() // request
	body, err := p.parseBlock(start)
	if err != nil {
		return nil, err
	}
	return &BeforeStatement{Body: body, Line: start.Line, Column: start.Column}, nil
}

// parseSend parses send value to channel. The value is a full
// expression; it stops at the to, which is not an operator.
func (p *parser) parseSend() (Statement, error) {
	start := p.advance() // send
	if !canStartArg(p.current()) {
		return nil, p.errorAt(p.current(),
			"send needs a value to send into the channel.",
			"Write it like: send \"Report ready\" to inbox")
	}
	value, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	if p.current().Type != lexer.To {
		return nil, p.errorAt(p.current(),
			"I expected the word to here, naming the channel to send into.",
			"Write it like: send \"Report ready\" to inbox")
	}
	p.advance() // to
	if !canStartArg(p.current()) {
		return nil, p.errorAt(p.current(),
			"send needs the channel name after to.",
			"Write it like: send \"Report ready\" to inbox")
	}
	channel, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	return &SendStatement{Value: value, Channel: channel, Line: start.Line, Column: start.Column}, nil
}

// phase5ExprAt recognises a Phase 5 expression starting at the
// current name token: channel of, receive from, param/query/header
// with a plain-text name, or body as. It returns "" for ordinary
// names, so channel, body and friends stay usable as variables.
func (p *parser) phase5ExprAt() string {
	name := p.current()
	if name.Type != lexer.Ident {
		return ""
	}
	next := p.peekAt(1)
	switch name.Literal {
	case "channel":
		if next.Type == lexer.Of {
			return "channel"
		}
	case "receive":
		if next.Type == lexer.From {
			return "receive"
		}
	case "param", "query", "header":
		if next.Type == lexer.String {
			return name.Literal
		}
	case "body":
		if next.Type == lexer.As {
			return "body"
		}
	}
	return ""
}

// parsePhase5Expr parses the expression phase5ExprAt found.
func (p *parser) parsePhase5Expr(kind string) (Expression, error) {
	start := p.advance() // the first word
	switch kind {
	case "channel":
		p.advance() // of
		elem, err := p.parseTypeRef()
		if err != nil {
			return nil, err
		}
		return &ChannelExpr{Elem: elem, Line: start.Line, Column: start.Column}, nil
	case "receive":
		p.advance() // from
		if !canStartArg(p.current()) {
			return nil, p.errorAt(p.current(),
				"receive from needs the channel name after it.",
				"Write it like: message = receive from inbox")
		}
		channel, err := p.parsePostfix()
		if err != nil {
			return nil, err
		}
		return &ReceiveExpr{Channel: channel, Line: start.Line, Column: start.Column}, nil
	case "param", "query", "header":
		example := map[string]string{
			"param":  "param \"id\"",
			"query":  "query \"search\"",
			"header": "header \"Authorization\"",
		}[kind]
		name, err := p.plainText("The "+kind+" name", example)
		if err != nil {
			return nil, err
		}
		return &WebHelperExpr{Kind: kind, Name: name, Line: start.Line, Column: start.Column}, nil
	case "body":
		p.advance() // as
		if tok := p.current(); tok.Type == lexer.Ident && tok.Literal == "map" {
			p.advance()
			return &WebHelperExpr{
				Kind:     "body",
				BodyType: &TypeRef{Name: "map", Line: tok.Line, Column: tok.Column},
				Line:     start.Line, Column: start.Column,
			}, nil
		}
		typ, err := p.parseTypeRef()
		if err != nil {
			return nil, err
		}
		return &WebHelperExpr{Kind: "body", BodyType: typ, Line: start.Line, Column: start.Column}, nil
	}
	return nil, fmt.Errorf("tricks bug: unknown phase 5 expression %q", kind)
}

// parseStatusTail parses an optional , status 201 tail after a give
// value. It returns 0 when there is no tail.
func (p *parser) parseStatusTail() (int, error) {
	if p.current().Type != lexer.Comma {
		return 0, nil
	}
	name := p.peekAt(1)
	if name.Type != lexer.Ident || name.Literal != "status" {
		return 0, nil
	}
	p.advance() // ,
	p.advance() // status
	number := p.current()
	if number.Type != lexer.Int {
		return 0, p.errorAt(number,
			"status needs the HTTP status number after it.",
			"Write it like: give item, status 201")
	}
	p.advance()
	status, err := strconv.Atoi(number.Literal)
	if err != nil {
		return 0, p.errorAt(number,
			"That status number is too large to be an HTTP status.",
			"Write it like: give item, status 201")
	}
	if status == 0 {
		status = -1 // written, but not a real status; checker reports it
	}
	return status, nil
}
