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
// choose, checkboxes, input, textarea, confirm, table, progress,
// spinner, badge, divider, spacer, log, tabs, tab, modal, toast,
// form, footer, status, theme, or unknown (a line inside a
// screen that is not a component; Name holds its first word, for
// the checker's error; theme also stores its word in Name).
//
// Value is the component's main expression: the text of a
// title/text/footer/status/spinner/badge, the title of a
// box/modal/form, the label of a tab/progress, the items of a
// list/choose/checkboxes/log, the prompt of an
// input/textarea/confirm, the rows of a table, or the line count
// of a spacer. Value2 is a progress value. Style holds the words
// after in (in red bold, in #ff8800 bold), checked by the
// checker. Into is a target variable: an input/textarea/confirm/
// choose/checkboxes into target, a modal when variable, or a
// toast variable. IntoExpr holds the target when it was written
// as something other than a plain variable, so the checker can
// reject it. Headers are a table's plain-text column names.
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
	// PaddingExpr/MarginExpr hold a box padding/margin tail as
	// written (box "Stats" padding 2 margin 1); the checker
	// validates them (whole numbers 0 to 10) and fills
	// Padding/Margin. The expression being present is what says
	// the tail was written, since 0 is a real value.
	PaddingExpr Expression
	MarginExpr  Expression
	Padding     int
	Margin      int
	// Align is an align tail word (align left|center|right),
	// for a box or a title/text/footer/status/badge. The
	// checker judges the word and the component kind.
	Align     string
	AlignLine int
	AlignCol  int
	// Border is a border tail word (border
	// normal|rounded|double|thick), for a box. The checker
	// judges the word, and border together with no border.
	Border     string
	BorderLine int
	BorderCol  int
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
	"column": true, "list": true, "choose": true,
	"checkboxes": true, "input": true, "textarea": true,
	"confirm": true, "table": true, "progress": true,
	"spinner": true, "badge": true, "divider": true,
	"spacer": true, "log": true, "tabs": true, "tab": true,
	"modal": true, "toast": true, "form": true,
	"footer": true, "status": true, "theme": true,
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
	case "row", "column", "tabs":
		// row / column / tabs take only a block (optionally
		// tailed, which the checker judges).
		if next.Type == lexer.Newline && p.peekAt(2).Type == lexer.Indent {
			return "component"
		}
		if next.Type == lexer.In || (next.Type == lexer.Ident && isTUITailWord(next.Literal)) {
			return "component"
		}
		return ""
	case "divider":
		// divider alone, or divider in <style>.
		if next.Type == lexer.Newline || next.Type == lexer.In ||
			(next.Type == lexer.Ident && isTUITailWord(next.Literal)) {
			return "component"
		}
		return ""
	case "spacer":
		// spacer alone, or spacer <lines>.
		if next.Type == lexer.Newline || next.Type == lexer.Int ||
			next.Type == lexer.Minus || next.Type == lexer.In {
			return "component"
		}
		return ""
	case "theme":
		// theme dark|light|plain: one plain word after it.
		if next.Type == lexer.Ident {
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

// componentBlockExample is the indented block a container
// needs, for parser error fixes.
func componentBlockExample(what string) string {
	switch what {
	case "tabs":
		return "tabs\n        tab \"Home\"\n            text \"Welcome\"\n        tab \"Settings\"\n            text \"Options\""
	case "tab":
		return "tab \"Home\"\n            text \"Welcome\""
	case "form":
		return "form \"Sign up\"\n        input \"Your name\" into name\n        confirm \"Agree?\" into agreed"
	case "modal":
		return "modal \"Delete all?\" when show_modal\n        text \"This cannot be undone.\"\n        confirm \"Really delete?\" into sure"
	}
	return "screen \"Todo\"\n    title \"My Todos\"\n    footer \"q quit\""
}

// parseComponentBlock parses the indented components under a
// screen, box, row, column, tabs, tab, modal or form header.
func (p *parser) parseComponentBlock(header lexer.Token, what string) ([]*ComponentStatement, error) {
	p.skipNewlines()
	if p.current().Type != lexer.Indent {
		return nil, p.errorAt(header,
			fmt.Sprintf("The %s line needs components indented under it.", what),
			"Put the components under it, indented with 4 spaces, like:\n"+componentBlockExample(what))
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
		inside := "title \"My Todos\""
		switch what {
		case "tabs":
			inside = "tab \"Home\" with components indented under it"
		case "form":
			inside = "input \"Your name\" into name"
		}
		return nil, p.errorAt(header,
			fmt.Sprintf("This %s is empty.", what),
			"Put at least one component in it, indented with 4 spaces, like: "+inside)
	}
	p.blockJustEnded = true
	return components, nil
}

// tuiStyleStops are words that end a component's main expression
// instead of being read as a task call's inputs: the style words
// (text greeting in red) and the tail words into and value.
var tuiStyleStops = []string{
	"into", "value", "width", "height", "full", "bg", "no", "border",
	"padding", "margin", "align", "when",
	"black", "red", "green", "blue", "yellow", "magenta", "cyan", "white", "gray",
	"bold", "dim", "underline",
}

// tuiTailOrder is the strict order of the layout tails that may
// follow a component's value, before any in <style> / bg <colour>
// / no border tail: box "Stats" width 50 height 10 padding 2
// margin 1 align center border rounded in cyan bg blue. The
// checker judges which components may take which tail.
var tuiTailOrder = map[string]int{
	"width": 0, "height": 1, "padding": 2, "margin": 3,
	"align": 4, "border": 5,
}

// isTUITailWord reports whether a word starts a component tail:
// a layout tail, bg, or no border (no is its own token, so only
// border is named here).
func isTUITailWord(word string) bool {
	if _, ok := tuiTailOrder[word]; ok {
		return true
	}
	return word == "bg"
}

const tuiTailExample = "box \"Stats\" width 50 height 10 padding 2 margin 1 align center border rounded in cyan bg blue"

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

// tailAfterError reports a layout tail written after the in /
// bg / no border part of a tail, where the strict order no
// longer allows it.
func (p *parser) tailAfterError(stage string) error {
	tok := p.current()
	if _, isLayout := tuiTailOrder[tok.Literal]; tok.Type == lexer.Ident && isLayout {
		return p.errorAt(tok,
			fmt.Sprintf("%s comes before %s in a component tail.", tok.Literal, stage),
			"Write the tails in this order: width, height, padding, margin, align, border, in, bg, no border, like: "+tuiTailExample)
	}
	return nil
}

// parseStyleTail parses an optional in <words> tail, then bg and
// no border. The words are kept as written; the checker judges
// them, so an unknown colour is a checker error with the list of
// real ones. A colour is a named colour or a hex colour token
// (in #ff8800 bold, bg #171717).
func (p *parser) parseStyleTail(component *ComponentStatement) error {
	if p.current().Type == lexer.In {
		in := p.advance() // in
		component.StyleLine, component.StyleCol = in.Line, in.Column
		for {
			tok := p.current()
			if tok.Type == lexer.Color {
				component.Style = append(component.Style, p.advance().Literal)
				continue
			}
			if tok.Type == lexer.Ident && tok.Literal != "bg" && tok.Literal != "no" &&
				!isTUITailWord(tok.Literal) {
				component.Style = append(component.Style, p.advance().Literal)
				continue
			}
			break
		}
		if len(component.Style) == 0 {
			return p.errorAt(p.current(),
				"in needs a colour after it, saying how this is styled.",
				"Write it like: text \"hello\" in red bold, text \"hello\" in #ff8800 bold, or box \"Left\" in cyan bg blue. Colours are black, red, green, blue, yellow, magenta, cyan, white, gray, or a hex colour like #ff8800.")
		}
		if err := p.tailAfterError("in"); err != nil {
			return err
		}
	}
	// Optional background, after any in style:
	// box "Left" width 20 in cyan bg blue, or bg blue alone.
	if p.current().Type == lexer.Ident && p.current().Literal == "bg" {
		bg := p.advance() // bg
		component.BgLine, component.BgCol = bg.Line, bg.Column
		if p.current().Type != lexer.Ident && p.current().Type != lexer.Color {
			return p.errorAt(p.current(),
				"bg needs a colour after it, saying the background colour.",
				"Write it like: box \"Left\" in cyan bg blue, or box \"Panel\" bg #171717. Colours are black, red, green, blue, yellow, magenta, cyan, white, gray, or a hex colour like #171717.")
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
		if err := p.tailAfterError("bg"); err != nil {
			return err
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
		if err := p.tailAfterError("no border"); err != nil {
			return err
		}
	}
	return nil
}

// parseLayoutTail parses the optional layout tails in strict
// order: width <percent>, height <lines>|full, padding <lines>,
// margin <lines>, align left|center|right, border
// normal|rounded|double|thick, each optional and at most once.
// Values are kept as written; the checker judges them, so a
// non-number, out-of-range, or wrong-component tail is a checker
// error. The in / bg / no border tails follow in parseStyleTail.
func (p *parser) parseLayoutTail(component *ComponentStatement) error {
	last := -1
	lastWord := ""
	for p.current().Type == lexer.Ident {
		order, ok := tuiTailOrder[p.current().Literal]
		if !ok {
			break
		}
		word := p.advance()
		if order == last {
			return p.errorAt(word,
				fmt.Sprintf("This already has a %s.", word.Literal),
				fmt.Sprintf("Write %s once, in this order: width, height, padding, margin, align, border, in, bg, no border, like: %s", word.Literal, tuiTailExample))
		}
		if order < last {
			return p.errorAt(word,
				fmt.Sprintf("%s comes before %s in a component tail.", word.Literal, lastWord),
				"Write the tails in this order: width, height, padding, margin, align, border, in, bg, no border, like: "+tuiTailExample)
		}
		last, lastWord = order, word.Literal
		switch word.Literal {
		case "align":
			if p.current().Type != lexer.Ident {
				return p.errorAt(p.current(),
					"align needs left, center or right after it, saying how this lines up.",
					"Write it like: text \"hello\" align center in red bold, or box \"Stats\" align center")
			}
			value := p.advance()
			component.Align = value.Literal
			component.AlignLine, component.AlignCol = word.Line, word.Column
		case "border":
			if p.current().Type != lexer.Ident {
				return p.errorAt(p.current(),
					"border needs a kind after it: normal, rounded, double or thick.",
					"Write it like: box \"Stats\" border rounded. To remove the border write no border instead, like: box \"\" bg gray no border")
			}
			value := p.advance()
			component.Border = value.Literal
			component.BorderLine, component.BorderCol = word.Line, word.Column
		case "height":
			if p.current().Type == lexer.Ident && p.current().Literal == "full" {
				p.advance() // full
				component.HeightFull = true
				continue
			}
			value, err := p.parseTailNumber(word)
			if err != nil {
				return err
			}
			component.HeightExpr = value
		default: // width, padding, margin
			if word.Literal == "width" && p.current().Type == lexer.Ident && p.current().Literal == "full" {
				return p.errorAt(p.current(),
					"width takes a percent, not the word full. Only height can be full.",
					"Write it like: box \"\" width 25 height full bg gray no border")
			}
			value, err := p.parseTailNumber(word)
			if err != nil {
				return err
			}
			switch word.Literal {
			case "width":
				component.WidthExpr = value
			case "padding":
				component.PaddingExpr = value
			case "margin":
				component.MarginExpr = value
			}
		}
	}
	return nil
}

// parseTailNumber parses the value after a width, height,
// padding or margin tail word.
func (p *parser) parseTailNumber(word lexer.Token) (Expression, error) {
	if !canStartArg(p.current()) && p.current().Type != lexer.Minus {
		return nil, p.errorAt(p.current(),
			word.Literal+" needs a whole number after it.",
			"Write it like: "+tuiTailExample+", or height full to fill the available height")
	}
	return p.parseComponentArg()
}

// componentExampleText is one written example of a component,
// for parser error fixes.
func componentExampleText(kind string) string {
	return map[string]string{
		"title": "title \"My Todos\"", "text": "text \"hello\"",
		"box": "box \"Stats\"", "row": "row", "column": "column",
		"list":       "list todos",
		"choose":     "choose colours into picked",
		"checkboxes": "checkboxes toppings into chosen",
		"input":      "input \"Add a todo\" into new_todo",
		"textarea":   "textarea \"Write your notes\" into notes",
		"confirm":    "confirm \"Delete all?\" into sure",
		"table":      "table \"Name\", \"Age\" from rows",
		"progress":   "progress \"Loading\" value percent",
		"spinner":    "spinner \"Working\"",
		"badge":      "badge \"NEW\" in green",
		"divider":    "divider in gray",
		"spacer":     "spacer 2",
		"log":        "log messages",
		"tabs":       "tabs",
		"tab":        "tab \"Home\"",
		"modal":      "modal \"Delete all?\" when show_modal",
		"toast":      "toast message",
		"form":       "form \"Sign up\"",
		"footer":     "footer \"enter add - q quit\"",
		"status":     "status \"ready\"",
		"theme":      "theme dark",
	}[kind]
}

// parseComponentTails parses the layout and style tails that
// follow a component's value, in strict order.
func (p *parser) parseComponentTails(component *ComponentStatement) error {
	if err := p.parseLayoutTail(component); err != nil {
		return err
	}
	return p.parseStyleTail(component)
}

// parseComponentChildren parses tails then the indented block
// under a container component (box, row, column, tabs, tab,
// modal, form).
func (p *parser) parseComponentChildren(start lexer.Token, component *ComponentStatement) (*ComponentStatement, error) {
	if err := p.parseComponentTails(component); err != nil {
		return nil, err
	}
	children, err := p.parseComponentBlock(start, component.Kind)
	if err != nil {
		return nil, err
	}
	component.Children = children
	return component, nil
}

// parseIntoTarget parses the variable after into / when, or a
// toast's variable. A plain variable fills Into; anything else
// is kept in IntoExpr so the checker can reject it in plain
// words. The caller has already consumed into / when, if any.
func (p *parser) parseIntoTarget(start lexer.Token, component *ComponentStatement, example string) error {
	if !canStartArg(p.current()) {
		return p.errorAt(p.current(),
			"into needs the variable name after it.",
			"Write it like: "+example)
	}
	target, err := p.parsePostfix()
	if err != nil {
		return err
	}
	if variable, ok := target.(*Variable); ok {
		component.Into = variable.Name
		component.IntoLine, component.IntoColumn = variable.Line, variable.Column
	} else {
		component.IntoExpr = target
		component.IntoLine, component.IntoColumn = start.Line, start.Column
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
	example := componentExampleText(component.Kind)

	switch component.Kind {
	case "theme":
		// theme dark|light|plain, one plain word. The checker
		// judges the word and that theme is the first line of
		// the screen, written once.
		if p.current().Type != lexer.Ident {
			return nil, p.errorAt(p.current(),
				"theme needs dark, light or plain after it, naming the screen theme.",
				"Write it as the first line in the screen, like:\nscreen\n    theme dark\n    title \"My Todos\"")
		}
		component.Name = p.advance().Literal
		if err := p.parseComponentTails(component); err != nil {
			return nil, err
		}
		return component, nil
	case "row", "column", "tabs", "divider":
		// No main value: row, column and tabs only arrange the
		// components under them, and divider only draws a line.
		// A value written anyway is kept so the checker can
		// reject it in plain words.
		if canStartArg(p.current()) && p.current().Type != lexer.In &&
			!(p.current().Type == lexer.Ident && isTUITailWord(p.current().Literal)) {
			value, err := p.parseComponentArg()
			if err != nil {
				return nil, err
			}
			component.Value = value
		}
		if component.Kind == "divider" {
			if err := p.parseComponentTails(component); err != nil {
				return nil, err
			}
			return component, nil
		}
		return p.parseComponentChildren(start, component)
	case "spacer":
		// spacer alone is one blank line; spacer <lines> is
		// more. The checker judges the count (1 to 20).
		if canStartArg(p.current()) && p.current().Type != lexer.In &&
			!(p.current().Type == lexer.Ident && isTUITailWord(p.current().Literal)) {
			value, err := p.parseComponentArg()
			if err != nil {
				return nil, err
			}
			component.Value = value
		}
		if err := p.parseComponentTails(component); err != nil {
			return nil, err
		}
		return component, nil
	case "box", "tab", "form":
		// A title or label, then the components under it.
		if !canStartArg(p.current()) {
			what := map[string]string{
				"box":  "box needs its title as text.",
				"tab":  "tab needs its label as text.",
				"form": "form needs its title as text.",
			}[component.Kind]
			return nil, p.errorAt(p.current(), what,
				"Write it like: "+example+" with components indented under it.")
		}
		value, err := p.parseComponentArg()
		if err != nil {
			return nil, err
		}
		component.Value = value
		return p.parseComponentChildren(start, component)
	case "modal":
		// modal "Title" when <yes-no variable>, then the
		// components it shows while the variable is yes.
		if !canStartArg(p.current()) {
			return nil, p.errorAt(p.current(),
				"modal needs its title as text.",
				"Write it like: "+example+" with components indented under it.")
		}
		value, err := p.parseComponentArg()
		if err != nil {
			return nil, err
		}
		component.Value = value
		if tok := p.current(); tok.Type != lexer.When {
			return nil, p.errorAt(tok,
				"modal needs the word when, naming the yes-no variable that shows it.",
				"Write it like: "+example+" with components indented under it. Set show_modal to yes in a handler to show the modal, and no to hide it.")
		}
		p.advance() // when
		if err := p.parseIntoTarget(start, component, example); err != nil {
			return nil, err
		}
		return p.parseComponentChildren(start, component)
	case "toast":
		// toast <text variable>: a plain variable only, so the
		// screen can show its words and clear it. Anything else
		// is kept for the checker to reject.
		if !canStartArg(p.current()) {
			return nil, p.errorAt(p.current(),
				"toast needs the text variable it shows.",
				"Write it like: "+example+", with message a text variable a handler sets.")
		}
		value, err := p.parseComponentArg()
		if err != nil {
			return nil, err
		}
		if variable, ok := value.(*Variable); ok {
			component.Into = variable.Name
			component.IntoLine, component.IntoColumn = variable.Line, variable.Column
		} else {
			component.IntoExpr = value
			component.IntoLine, component.IntoColumn = start.Line, start.Column
		}
		if err := p.parseComponentTails(component); err != nil {
			return nil, err
		}
		return component, nil
	case "table":
		return p.parseTable(component)
	}

	// title, text, list, choose, checkboxes, input, textarea,
	// confirm, progress, spinner, badge, log, footer and status
	// all start with one value.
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
	case "input", "textarea", "confirm", "choose", "checkboxes":
		if tok := p.current(); tok.Type != lexer.Ident || tok.Literal != "into" {
			return nil, p.errorAt(tok,
				fmt.Sprintf("%s needs the word into, naming the variable it fills.", component.Kind),
				"Write it like: "+example)
		}
		p.advance() // into
		if err := p.parseIntoTarget(start, component, example); err != nil {
			return nil, err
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
	if err := p.parseComponentTails(component); err != nil {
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
	if err := p.parseComponentTails(component); err != nil {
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
