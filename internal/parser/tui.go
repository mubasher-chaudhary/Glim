// TUI syntax (the tui Official Library, use tui after
// tiki install tui): one screen block of components, event
// handlers, and start screen.
//
//	use tui
//
//	todos = [] of text
//	new_todo = ""
//
//	screen "Todo"  (name optional, never auto-displayed)
//	    title "My Todos"
//	    list todos
//	    input "Add a todo" into new_todo
//	    footer "enter add - q quit"
//
//	on key "enter"
//	    add new_todo to todos
//
//	start screen
//
// Every TUI word is contextual, recognised by shape rather than
// by the lexer, exactly like the web routes: screen, list, input
// and friends stay usable as ordinary variable names outside
// these shapes (screen = 5, say list), and a task with a
// component's name keeps working outside a screen block. Inside
// a screen block the component words win, and any other line is
// kept as an unknown component so the checker can name it.
package parser

import (
	"fmt"

	"github.com/mubasher-chaudhary/Tricks/internal/lexer"
)

// ScreenStatement is the one screen block:
//
//	screen "Todo"  (name optional, never auto-displayed)
//	    title "My Todos"
type ScreenStatement struct {
	Name       string // optional plain-text app name; not displayed
	Components []*ComponentStatement
	Line       int
	Column     int
}

// ComponentStatement is one TUI component inside a screen, box,
// row or column. Kind is title, text, box, row, column, list,
// input, confirm, table, progress, spinner, footer, status, or
// unknown (a line inside a screen that is not a component; Name
// holds its first word, for the checker's error).
//
// Value is the component's main expression: the text of a
// title/text/footer/status/spinner, the title of a box, the
// items of a list, the prompt of an input/confirm, the label of
// a progress, or the rows of a table. Value2 is a progress
// value. Style holds the words after in (in red bold), checked
// by the checker. Into is an input/confirm target variable;
// IntoExpr holds the target when it was written as something
// other than a plain variable, so the checker can reject it.
// Headers are a table's plain-text column names.
type ComponentStatement struct {
	Kind      string
	Name      string // unknown only: the first word of the line
	Value     Expression
	Value2    Expression
	Style     []string
	StyleLine int
	StyleCol  int
	// Background is a box background colour word: bg blue.
	// It may follow an in <colour> style or stand alone.
	Background string
	BgLine     int
	BgCol      int
	// NoBorder is a borderless card tail: no border. It comes
	// after any bg colour and removes the border, title and
	// interior padding, so bg fills the whole rectangle.
	NoBorder     bool
	NoBorderLine int
	NoBorderCol  int
	Children     []*ComponentStatement
	Into         string
	IntoExpr     Expression
	IntoLine     int
	IntoColumn   int
	Headers      []string
	// WidthExpr/HeightExpr hold a box size tail as written:
	// box "Left" width 30 height 10. Width is a percent of the
	// available width, Height total card lines including the
	// border. The checker validates them (whole numbers in
	// range) and fills Width/Height; 0 means not written.
	WidthExpr  Expression
	HeightExpr Expression
	// HeightFull is height full: fill the available height.
	HeightFull bool
	Width      int
	Height     int
	Line       int
	Column     int
}

// HandlerInput is one named input of an on select / on submit
// handler: on select index, item.
type HandlerInput struct {
	Name   string
	Line   int
	Column int
}

// HandlerStatement is one TUI event handler:
//
//	on key "enter"
//	    add new_todo to todos
//
//	on select index, item
//	    say item
//
//	on submit value
//	    say value
//
// Event is key, select or submit. Key holds the plain-text key
// name for on key; Inputs holds the named inputs for the other
// two (the checker counts and types them).
type HandlerStatement struct {
	Event  string
	Key    string
	Inputs []HandlerInput
	Body   []Statement
	Line   int
	Column int
}

// StartScreenStatement starts the TUI: start screen. It blocks
// until the person quits, like start 8080 blocks listening.
type StartScreenStatement struct {
	Line   int
	Column int
}

func (*ScreenStatement) statement()      {}
func (*ComponentStatement) statement()   {}
func (*HandlerStatement) statement()     {}
func (*StartScreenStatement) statement() {}

// tuiComponents are the component words that may appear inside a
// screen, box, row or column.
var tuiComponents = map[string]bool{
	"title": true, "text": true, "box": true, "row": true,
	"column": true, "list": true, "input": true, "confirm": true,
	"table": true, "progress": true, "spinner": true,
	"footer": true, "status": true,
}

// tuiStatementAt recognises a TUI statement starting at the
// current name token, without consuming anything. It returns ""
// for ordinary lines, so the words stay usable as variable and
// task names outside these shapes.
func (p *parser) tuiStatementAt() string {
	name := p.current()
	if name.Type != lexer.Ident {
		return ""
	}
	next := p.peekAt(1)
	switch name.Literal {
	case "screen":
		// screen alone, or screen "Todo", with an indented
		// block under it is the screen. The name is optional
		// and is never auto-displayed; a title component shows
		// a heading. Without the block a named screen is still
		// the screen (so the missing block is a friendly
		// error), unless a task called screen exists.
		if next.Type == lexer.Newline && p.peekAt(2).Type == lexer.Indent {
			return "screen"
		}
		if next.Type != lexer.String {
			return ""
		}
		if p.peekAt(2).Type == lexer.Newline && p.peekAt(3).Type == lexer.Indent {
			return "screen"
		}
		if !p.knownTasks["screen"] {
			return "screen"
		}
		return ""
	case "start":
		if next.Type == lexer.Ident && next.Literal == "screen" {
			return "start-screen"
		}
		return ""
	case "on":
		if next.Type == lexer.Ident &&
			(next.Literal == "key" || next.Literal == "select" || next.Literal == "submit") {
			return "handler"
		}
		return ""
	}
	if !tuiComponents[name.Literal] || p.knownTasks[name.Literal] {
		return ""
	}
	// A component outside a screen is still parsed as one, so
	// the checker can say it belongs inside a screen. The shape
	// must look like a component, though: title = "x" is an
	// assignment and title on its own is a name, not a component.
	switch name.Literal {
	case "row", "column":
		// row / column take only a block (optionally styled,
		// which the checker rejects).
		if next.Type == lexer.Newline && p.peekAt(2).Type == lexer.Indent {
			return "component"
		}
		if next.Type == lexer.In || (next.Type == lexer.Ident && next.Literal == "bg") {
			return "component"
		}
		return ""
	case "table":
		if next.Type == lexer.String {
			return "component"
		}
		return ""
	default:
		switch next.Type {
		case lexer.String, lexer.Ident, lexer.Int, lexer.Decimal,
			lexer.Yes, lexer.No, lexer.LParen, lexer.LBracket:
			return "component"
		}
		return ""
	}
}

// parseTUIStatement parses the statement tuiStatementAt found.
func (p *parser) parseTUIStatement(kind string) (Statement, error) {
	switch kind {
	case "screen":
		start := p.advance() // screen
		name := ""
		if p.current().Type == lexer.String {
			var err error
			name, err = p.plainText("The screen name", "screen \"Todo\"")
			if err != nil {
				return nil, err
			}
		}
		components, err := p.parseComponentBlock(start, "screen")
		if err != nil {
			return nil, err
		}
		return &ScreenStatement{
			Name: name, Components: components,
			Line: start.Line, Column: start.Column,
		}, nil
	case "start-screen":
		start := p.advance() // start
		p.advance()          // screen
		return &StartScreenStatement{Line: start.Line, Column: start.Column}, nil
	case "handler":
		return p.parseHandler()
	case "component":
		return p.parseComponent()
	}
	return nil, fmt.Errorf("tricks bug: unknown TUI statement %q", kind)
}

// parseHandler parses on key "enter", on select index, item and
// on submit value, each with its indented block.
func (p *parser) parseHandler() (Statement, error) {
	start := p.advance() // on
	event := p.advance() // key / select / submit
	handler := &HandlerStatement{
		Event: event.Literal, Line: start.Line, Column: start.Column,
	}
	switch event.Literal {
	case "key":
		key, err := p.plainText("The key name", "on key \"enter\"")
		if err != nil {
			return nil, err
		}
		handler.Key = key
	case "select", "submit":
		// Named inputs, comma-separated. The count is the
		// checker's to judge, so any number parses here.
		for p.current().Type == lexer.Ident {
			input := p.advance()
			handler.Inputs = append(handler.Inputs, HandlerInput{
				Name: input.Literal, Line: input.Line, Column: input.Column,
			})
			if p.current().Type != lexer.Comma {
				break
			}
			p.advance() // ,
			if p.current().Type != lexer.Ident {
				return nil, p.errorAt(p.current(),
					"I expected another input name after the comma.",
					"Write it like: on select index, item")
			}
		}
	}
	body, err := p.parseBlock(start)
	if err != nil {
		return nil, err
	}
	handler.Body = body
	return handler, nil
}

// parseComponentBlock parses the indented components under a
// screen, box, row or column header.
func (p *parser) parseComponentBlock(header lexer.Token, what string) ([]*ComponentStatement, error) {
	p.skipNewlines()
	if p.current().Type != lexer.Indent {
		return nil, p.errorAt(header,
			fmt.Sprintf("The %s line needs components indented under it.", what),
			"Put the components under it, indented with 4 spaces, like:\nscreen \"Todo\"\n    title \"My Todos\"\n    footer \"q quit\"")
	}
	p.advance() // indent
	var components []*ComponentStatement
	p.skipNewlines()
	for p.current().Type != lexer.Dedent && p.current().Type != lexer.EOF {
		component, err := p.parseComponent()
		if err != nil {
			return nil, err
		}
		components = append(components, component)
		if err := p.expectLineEnd(); err != nil {
			return nil, err
		}
		p.skipNewlines()
	}
	if p.current().Type == lexer.Dedent {
		p.advance()
	}
	if len(components) == 0 {
		return nil, p.errorAt(header,
			fmt.Sprintf("This %s is empty.", what),
			"Put at least one component in it, indented with 4 spaces, like: title \"My Todos\"")
	}
	p.blockJustEnded = true
	return components, nil
}

// tuiStyleStops are words that end a component's main expression
// instead of being read as a task call's inputs: the style words
// (text greeting in red) and the tail words into and value.
var tuiStyleStops = []string{
	"into", "value", "width", "height", "full", "bg", "no", "border",
	"black", "red", "green", "blue", "yellow", "magenta", "cyan", "white", "gray",
	"bold", "dim", "underline",
}

// parseComponentArg parses a component's main expression, with
// the TUI tail words held back so input prompt into target reads
// prompt as one value, not a call taking into as an input.
func (p *parser) parseComponentArg() (Expression, error) {
	saved := p.phraseStops
	p.phraseStops = map[string]bool{}
	for _, word := range tuiStyleStops {
		p.phraseStops[word] = true
	}
	value, err := p.parseExpression()
	p.phraseStops = saved
	return value, err
}

// parseStyleTail parses an optional in <words> tail. The words
// are kept as written; the checker judges them, so an unknown
// colour is a checker error with the list of real ones.
func (p *parser) parseStyleTail(component *ComponentStatement) error {
	if p.current().Type == lexer.In {
		in := p.advance() // in
		component.StyleLine, component.StyleCol = in.Line, in.Column
		for p.current().Type == lexer.Ident && p.current().Literal != "bg" && p.current().Literal != "no" {
			component.Style = append(component.Style, p.advance().Literal)
		}
		if len(component.Style) == 0 {
			return p.errorAt(p.current(),
				"in needs a colour after it, saying how this is styled.",
				"Write it like: text \"hello\" in red bold, or box \"Left\" in cyan bg blue. Colours are black, red, green, blue, yellow, magenta, cyan, white and gray.")
		}
	}
	// Optional background, after any in style:
	// box "Left" width 20 in cyan bg blue, or bg blue alone.
	if p.current().Type == lexer.Ident && p.current().Literal == "bg" {
		bg := p.advance() // bg
		component.BgLine, component.BgCol = bg.Line, bg.Column
		if p.current().Type != lexer.Ident {
			return p.errorAt(p.current(),
				"bg needs a colour after it, saying the background colour.",
				"Write it like: box \"Left\" in cyan bg blue. Colours are black, red, green, blue, yellow, magenta, cyan, white and gray.")
		}
		component.Background = p.advance().Literal
		if p.current().Type == lexer.Ident && p.current().Literal == "bg" {
			return p.errorAt(p.current(),
				"This already has a background colour.",
				"Write bg once, like: box \"Left\" in cyan bg blue")
		}
		if p.current().Type == lexer.In {
			return p.errorAt(p.current(),
				"in comes before bg in a style.",
				"Write it in this order: box \"Left\" in cyan bg blue")
		}
	}
	// Optional borderless tail, last: no border. It removes
	// the border, title and interior padding, so a bg colour
	// fills the whole rectangle edge to edge.
	// no is the yes-no word, so it arrives as its own token.
	if p.current().Type == lexer.No {
		no := p.advance() // no
		component.NoBorderLine, component.NoBorderCol = no.Line, no.Column
		if p.current().Type != lexer.Ident || p.current().Literal != "border" {
			return p.errorAt(p.current(),
				"no needs the word border after it, saying this card has no border.",
				"Write it like: box \"\" width 25 height full bg gray no border")
		}
		p.advance() // border
		component.NoBorder = true
		if p.current().Type == lexer.No {
			return p.errorAt(p.current(),
				"This already says no border.",
				"Write no border once, at the end, like: box \"\" bg gray no border")
		}
		if p.current().Type == lexer.In || (p.current().Type == lexer.Ident && p.current().Literal == "bg") {
			return p.errorAt(p.current(),
				"no border comes last, after any in colour and bg colour.",
				"Write it in this order: box \"\" width 25 height full bg gray no border")
		}
	} else if p.current().Type == lexer.Ident && p.current().Literal == "border" {
		return p.errorAt(p.current(),
			"border on its own does not say what to do with the border.",
			"Write no border to remove it, like: box \"\" bg gray no border. Without those words a box keeps its border.")
	}
	return nil
}

// parseSizeTail parses an optional box size tail in strict
// order: width <percent> then height <lines>, each optional.
// Values are kept as written; the checker judges them, so a
// non-number or out-of-range size is a checker error.
func (p *parser) parseSizeTail(component *ComponentStatement) error {
	seenHeight := false
	for p.current().Type == lexer.Ident &&
		(p.current().Literal == "width" || p.current().Literal == "height") {
		word := p.advance()
		if word.Literal == "width" && seenHeight {
			return p.errorAt(word,
				"width comes before height in a box size.",
				"Write it in this order: box \"Left\" width 30 height 10")
		}
		if word.Literal == "width" && component.WidthExpr != nil {
			return p.errorAt(word,
				"This box already has a width.",
				"Write width once, like: box \"Left\" width 30")
		}
		if word.Literal == "height" && (component.HeightExpr != nil || component.HeightFull) {
			return p.errorAt(word,
				"This box already has a height.",
				"Write height once, like: box \"Left\" height 10")
		}
		if word.Literal == "height" {
			seenHeight = true
		}
		if word.Literal == "height" && p.current().Type == lexer.Ident && p.current().Literal == "full" {
			p.advance() // full
			component.HeightFull = true
			continue
		}
		if word.Literal == "width" && p.current().Type == lexer.Ident && p.current().Literal == "full" {
			return p.errorAt(p.current(),
				"width takes a percent, not the word full. Only height can be full.",
				"Write it like: box \"\" width 25 height full bg gray no border")
		}
		if !canStartArg(p.current()) && p.current().Type != lexer.Minus {
			return p.errorAt(p.current(),
				word.Literal+" needs a whole number after it.",
				"Write it like: box \"Left\" width 30 height 10, or height full to fill the available height")
		}
		value, err := p.parseComponentArg()
		if err != nil {
			return err
		}
		if word.Literal == "width" {
			component.WidthExpr = value
		} else {
			component.HeightExpr = value
		}
	}
	return nil
}

// parseComponent parses one component. Inside a screen block
// every line comes here, so a line that is not a component is
// kept as an unknown component for the checker to name; outside
// a screen only component-shaped lines reach here.
func (p *parser) parseComponent() (*ComponentStatement, error) {
	start := p.current()
	if start.Type != lexer.Ident || !tuiComponents[start.Literal] {
		return p.parseUnknownComponent()
	}
	p.advance() // the component word
	component := &ComponentStatement{
		Kind: start.Literal, Line: start.Line, Column: start.Column,
	}
	example := map[string]string{
		"title": "title \"My Todos\"", "text": "text \"hello\"",
		"box": "box \"Stats\"", "list": "list todos",
		"input":    "input \"Add a todo\" into new_todo",
		"confirm":  "confirm \"Delete all?\" into sure",
		"progress": "progress \"Loading\" value percent",
		"spinner":  "spinner \"Working\"",
		"footer":   "footer \"enter add - q quit\"",
		"status":   "status \"ready\"",
	}[component.Kind]

	switch component.Kind {
	case "row", "column":
		// No main value: row and column only arrange the
		// components under them. A value written anyway is
		// kept so the checker can reject it in plain words.
		if canStartArg(p.current()) && p.current().Type != lexer.In {
			value, err := p.parseComponentArg()
			if err != nil {
				return nil, err
			}
			component.Value = value
		}
		if err := p.parseSizeTail(component); err != nil {
			return nil, err
		}
		if err := p.parseStyleTail(component); err != nil {
			return nil, err
		}
		children, err := p.parseComponentBlock(start, component.Kind)
		if err != nil {
			return nil, err
		}
		component.Children = children
		return component, nil
	case "box":
		if !canStartArg(p.current()) {
			return nil, p.errorAt(p.current(),
				"box needs its title as text.",
				"Write it like: box \"Stats\" with components indented under it.")
		}
		value, err := p.parseComponentArg()
		if err != nil {
			return nil, err
		}
		component.Value = value
		if err := p.parseSizeTail(component); err != nil {
			return nil, err
		}
		if err := p.parseStyleTail(component); err != nil {
			return nil, err
		}
		children, err := p.parseComponentBlock(start, "box")
		if err != nil {
			return nil, err
		}
		component.Children = children
		return component, nil
	case "table":
		return p.parseTable(component)
	}

	// title, text, list, input, confirm, progress, spinner,
	// footer and status all start with one value.
	if !canStartArg(p.current()) {
		return nil, p.errorAt(p.current(),
			fmt.Sprintf("%s needs a value after it.", component.Kind),
			"Write it like: "+example)
	}
	value, err := p.parseComponentArg()
	if err != nil {
		return nil, err
	}
	component.Value = value

	switch component.Kind {
	case "input", "confirm":
		if tok := p.current(); tok.Type != lexer.Ident || tok.Literal != "into" {
			return nil, p.errorAt(tok,
				fmt.Sprintf("%s needs the word into, naming the variable it fills.", component.Kind),
				"Write it like: "+example)
		}
		p.advance() // into
		if !canStartArg(p.current()) {
			return nil, p.errorAt(p.current(),
				"into needs the variable name after it.",
				"Write it like: "+example)
		}
		target, err := p.parsePostfix()
		if err != nil {
			return nil, err
		}
		if variable, ok := target.(*Variable); ok {
			component.Into = variable.Name
			component.IntoLine, component.IntoColumn = variable.Line, variable.Column
		} else {
			component.IntoExpr = target
			component.IntoLine, component.IntoColumn = start.Line, start.Column
		}
	case "progress":
		if tok := p.current(); tok.Type != lexer.Ident || tok.Literal != "value" {
			return nil, p.errorAt(tok,
				"progress needs the word value, saying how full the bar is.",
				"Write it like: "+example)
		}
		p.advance() // value
		if !canStartArg(p.current()) {
			return nil, p.errorAt(p.current(),
				"value needs a number after it, saying how full the bar is.",
				"Write it like: "+example)
		}
		amount, err := p.parseComponentArg()
		if err != nil {
			return nil, err
		}
		component.Value2 = amount
	}
	if err := p.parseSizeTail(component); err != nil {
		return nil, err
	}
	if err := p.parseStyleTail(component); err != nil {
		return nil, err
	}
	return component, nil
}

// parseTable parses table "Name", "Age" from rows.
func (p *parser) parseTable(component *ComponentStatement) (*ComponentStatement, error) {
	example := "table \"Name\", \"Age\" from rows"
	for {
		header, err := p.plainText("A table column name", example)
		if err != nil {
			return nil, err
		}
		component.Headers = append(component.Headers, header)
		if p.current().Type != lexer.Comma {
			break
		}
		p.advance() // ,
	}
	if p.current().Type != lexer.From {
		return nil, p.errorAt(p.current(),
			"table needs the word from, naming the rows it shows.",
			"Write it like: "+example)
	}
	p.advance() // from
	if !canStartArg(p.current()) {
		return nil, p.errorAt(p.current(),
			"from needs the rows after it: a list of lists of text.",
			"Write it like: "+example)
	}
	rows, err := p.parseComponentArg()
	if err != nil {
		return nil, err
	}
	component.Value = rows
	if err := p.parseSizeTail(component); err != nil {
		return nil, err
	}
	if err := p.parseStyleTail(component); err != nil {
		return nil, err
	}
	return component, nil
}

// parseUnknownComponent keeps a non-component line inside a
// screen as an unknown component, consuming the rest of the
// line and any indented block under it, so the checker can
// report it with the list of real components.
func (p *parser) parseUnknownComponent() (*ComponentStatement, error) {
	start := p.current()
	name := start.Literal
	if name == "" {
		name = describe(start)
	}
	component := &ComponentStatement{
		Kind: "unknown", Name: name, Line: start.Line, Column: start.Column,
	}
	// Consume the rest of the line.
	for {
		switch p.current().Type {
		case lexer.Newline, lexer.Dedent, lexer.EOF:
			goto lineDone
		}
		p.advance()
	}
lineDone:
	// An indented block under the line belongs to it; skip it
	// whole so its lines are not read as more components.
	if p.current().Type == lexer.Newline && p.peekAt(1).Type == lexer.Indent {
		p.advance() // newline
		depth := 0
		for {
			switch p.current().Type {
			case lexer.Indent:
				depth++
			case lexer.Dedent:
				depth--
				p.advance()
				if depth == 0 {
					p.blockJustEnded = true
					return component, nil
				}
				continue
			case lexer.EOF:
				p.blockJustEnded = true
				return component, nil
			}
			p.advance()
		}
	}
	return component, nil
}
