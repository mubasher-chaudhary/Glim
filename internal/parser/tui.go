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
// form, footer, status, theme, sidebar, section, item, prompt,
// meta, chat, statusbar, or unknown (a line inside a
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
	// HeightFullLine is where the old height full tail was
	// written (0 when HeightFull came from a utility prop or
	// a component default), so old-tail rules judge only the
	// tail that was actually written.
	HeightFull     bool
	HeightFullLine int
	Width          int
	Height         int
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
	// Side is a sidebar side word: sidebar right width 30.
	// The checker judges the word (left or right).
	Side     string
	SideLine int
	SideCol  int
	// Accent is an accent colour tail: prompt "..." into
	// message accent #5c8aff bg #171717, chat messages accent
	// blue. It comes after the layout tails and before any in
	// or bg tail. The checker judges the colour and the kind.
	Accent     string
	AccentLine int
	AccentCol  int
	// Dot is an item status-dot colour: item "Figma" value
	// "Connected" dot-green (old form: dot green). The checker
	// judges the old form; the prop form is validated as a prop.
	Dot     string
	DotLine int
	DotCol  int
	// Props are the utility props written on this line, in
	// written order (sidebar --right w-30 px-3 bg-[#111111]).
	// Utility says props were used, so old tails on the same
	// line are a mixing error. The checker resolves Props plus
	// any copied component defaults into the fields below.
	Props   []Prop
	Utility bool
	// Resolved utility values, filled by the checker from
	// Props and component-declaration defaults. Width/Height/
	// HeightFull/Background/Accent/Side/Align/Border/Dot above
	// are shared with the old tails.
	WidthFull   bool
	Variant     string // dark|light|minimal, or user|ai for message
	TextColor   string // text-<colour> / text-[#hex]
	BorderColor string // border-<colour> / border-[#hex]
	PadX, PadY  int
	HasPadX     bool
	HasPadY     bool
	MarginX     int
	MarginY     int
	HasMarginX  bool
	HasMarginY  bool
	Bold, Dim   bool
	Line        int
	Column      int
}

// ComponentDeclStatement is a copied component's declaration:
// the customisable source tiki add @tui/sidebar writes into
// components/sidebar.trx, loaded by use sidebar. It names the
// component kind it customises, the default props (prop lines)
// and the default content lines. A usage prop overrides a
// default of the same family; default content is used when the
// usage writes none of its own (sidebar sections, a prompt
// meta/placeholder, card title/content/footer, statusbar
// sides). Editing the copied file changes every usage.
//
//	component sidebar
//	    prop --right
//	    prop w-30
//	    prop bg-[#111111]
//	    section "Context"
//	    item "7,956 tokens"
type ComponentDeclStatement struct {
	Kind        string // sidebar, prompt, message, card, statusbar
	Props       []Prop
	Children    []*ComponentStatement // default section/item, meta, title/content/footer
	Placeholder Expression            // prompt only
	Left        Expression            // statusbar only
	Right       Expression            // statusbar only
	Line        int
	Column      int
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

func (*ScreenStatement) statement()        {}
func (*ComponentStatement) statement()     {}
func (*ComponentDeclStatement) statement() {}
func (*HandlerStatement) statement()       {}
func (*StartScreenStatement) statement()   {}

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
	"sidebar": true, "section": true, "item": true,
	"prompt": true, "meta": true, "chat": true,
	"statusbar": true, "message": true, "card": true,
	"content": true,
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
	if name.Literal == "component" && next.Type == lexer.Ident &&
		!p.knownTasks["component"] {
		// component sidebar with an indented block is a
		// component declaration (the copied component source).
		// component = 5 and a task called component stay
		// ordinary names.
		if p.peekAt(2).Type == lexer.Newline && p.peekAt(3).Type == lexer.Indent {
			return "component-decl"
		}
		if declKinds[next.Literal] {
			return "component-decl"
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
	case "sidebar", "card":
		// sidebar alone (defaults from its copied source), with
		// a block, or with props: sidebar --right w-30. A bare
		// sidebar name or sidebar = 5 stays an ordinary name.
		if next.Type == lexer.Newline || next.Type == lexer.Prop {
			return "component"
		}
		if next.Type == lexer.Ident {
			return "component"
		}
		return ""
	case "statusbar":
		// statusbar left "~/todo" right "ctrl+p commands", with
		// props in any order, or bare (copied defaults).
		if next.Type == lexer.Ident || next.Type == lexer.Prop ||
			next.Type == lexer.Newline {
			return "component"
		}
		return ""
	case "prompt":
		// prompt "Ask..." into message, or prompt into message
		// when the copied source carries the placeholder.
		if next.Type == lexer.String || next.Type == lexer.Ident {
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
			lexer.Yes, lexer.No, lexer.LParen, lexer.LBracket,
			lexer.Prop:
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
	case "component-decl":
		return p.parseComponentDecl()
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
	case "sidebar":
		return "sidebar --right w-30 py-2 px-3 bg-[#111111]\n        section \"Context\"\n        item \"7,956 tokens\""
	case "prompt":
		return "prompt \"type here...\" into message accent-[#5c8aff] bg-[#171717]\n        meta \"Build \u00b7 model \u00b7 ~/todo-tui\""
	case "card":
		return "card variant-dark w-50 p-2 border-rounded\n        title \"Revenue\"\n        content \"$1,240\"\n        footer \"vs last month\""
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
		case "sidebar":
			inside = "section \"Context\" with item lines under it"
		case "card":
			inside = "title, content and footer lines"
		case "prompt":
			inside = "meta \"Build \u00b7 model \u00b7 ~/todo-tui\""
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
	"padding", "margin", "align", "when", "accent", "dot",
	"left", "right",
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
			"Write the tails in this order: width, height, padding, margin, align, border, accent, in, bg, no border, like: "+tuiTailExample)
	}
	return nil
}

// parseStyleTail parses an optional in <words> tail, then bg and
// no border. The words are kept as written; the checker judges
// them, so an unknown colour is a checker error with the list of
// real ones. A colour is a named colour or a hex colour token
// (in #ff8800 bold, bg #171717).
func (p *parser) parseStyleTail(component *ComponentStatement) error {
	// Optional accent colour, before any in / bg tail:
	// prompt "type here..." into message accent #5c8aff bg
	// #171717. The checker judges the colour and which
	// components take an accent (prompt and chat).
	if p.current().Type == lexer.Ident && p.current().Literal == "accent" {
		accent := p.advance() // accent
		component.AccentLine, component.AccentCol = accent.Line, accent.Column
		if p.current().Type != lexer.Ident && p.current().Type != lexer.Color {
			return p.errorAt(p.current(),
				"accent needs a colour after it, saying the accent colour.",
				"Write it like: prompt \"type here...\" into message accent #5c8aff bg #171717, or chat messages accent blue. Colours are black, red, green, blue, yellow, magenta, cyan, white, gray, or a hex colour like #5c8aff.")
		}
		component.Accent = p.advance().Literal
		if p.current().Type == lexer.Ident && p.current().Literal == "accent" {
			return p.errorAt(p.current(),
				"This already has an accent colour.",
				"Write accent once, like: prompt \"type here...\" into message accent #5c8aff bg #171717")
		}
		if err := p.tailAfterError("accent"); err != nil {
			return err
		}
	}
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
		if p.current().Type == lexer.Ident && p.current().Literal == "accent" {
			return p.errorAt(p.current(),
				"accent comes before bg in a component tail.",
				"Write it in this order: prompt \"type here...\" into message accent #5c8aff bg #171717")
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
				fmt.Sprintf("Write %s once, in this order: width, height, padding, margin, align, border, accent, in, bg, no border, like: %s", word.Literal, tuiTailExample))
		}
		if order < last {
			return p.errorAt(word,
				fmt.Sprintf("%s comes before %s in a component tail.", word.Literal, lastWord),
				"Write the tails in this order: width, height, padding, margin, align, border, accent, in, bg, no border, like: "+tuiTailExample)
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
				component.HeightFullLine = word.Line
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
		"sidebar":    "sidebar --right w-30 py-2 px-3 bg-[#111111]",
		"section":    "section \"Context\"",
		"item":       "item \"Figma\" value \"Connected\" dot-green",
		"prompt":     "prompt \"type here...\" into message accent-[#5c8aff] bg-[#171717]",
		"meta":       "meta \"Build \u00b7 model \u00b7 ~/todo-tui\"",
		"chat":       "chat messages accent-[#5c8aff] px-2",
		"message":    "message \"hello\" variant-user accent-[#5c8aff] px-2 py-1",
		"card":       "card variant-dark w-50 p-2 border-rounded",
		"content":    "content \"$1,240\" --bold",
		"statusbar":  "statusbar left \"~/todo-tui\" right \"ctrl+p commands\" bg-[#111111] px-2",
	}[kind]
}

// parseComponentTails parses what follows a component's value:
// either utility props in any order (sidebar --right w-30
// px-3 bg-[#111111]) or the old layout/style tails in strict
// order (box width 30 bg blue). Mixing the two systems on one
// line is an error with a fix.
func (p *parser) parseComponentTails(component *ComponentStatement) error {
	if p.isPropStart() && component.Dot != "" {
		return p.mixingError(component, p.current(), "dot "+component.Dot)
	}
	if p.isPropStart() {
		if err := p.parseProps(component); err != nil {
			return err
		}
		if word, old := p.oldTailWordAt(); old {
			return p.mixingError(component, p.current(), word)
		}
		return p.unknownTailError(component)
	}
	if err := p.parseLayoutTail(component); err != nil {
		return err
	}
	if err := p.parseStyleTail(component); err != nil {
		return err
	}
	if p.isPropStart() {
		return p.mixingError(component, p.current(), "the tails before it")
	}
	return p.unknownTailError(component)
}

// unknownTailError reports a word after a component's value
// that is neither a utility prop nor an old tail, naming the
// props the component takes. Line ends, blocks and the words
// other component shapes own (into, value, left, right) pass.
func (p *parser) unknownTailError(component *ComponentStatement) error {
	tok := p.current()
	if tok.Type != lexer.Ident {
		return nil
	}
	switch tok.Literal {
	case "into", "value", "left", "right", "when", "from":
		return nil
	}
	return p.unknownPropError(component.Kind, tok.Literal, tok)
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

// parseOptionalChildren parses tails, then an indented block
// when one follows. Sidebar and card may omit the block when
// their copied component source carries the default content;
// the checker errors when neither usage nor defaults give
// content.
func (p *parser) parseOptionalChildren(start lexer.Token, component *ComponentStatement) (*ComponentStatement, error) {
	if err := p.parseComponentTails(component); err != nil {
		return nil, err
	}
	if p.current().Type == lexer.Newline && p.peekAt(1).Type == lexer.Indent {
		children, err := p.parseComponentBlock(start, component.Kind)
		if err != nil {
			return nil, err
		}
		component.Children = children
	}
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
	// Tail words after the target (prompt ... into message
	// accent #5c8aff) must not be read as call inputs.
	saved := p.phraseStops
	p.phraseStops = map[string]bool{}
	for _, word := range tuiStyleStops {
		p.phraseStops[word] = true
	}
	target, err := p.parsePostfix()
	p.phraseStops = saved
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
		if !p.isPropStart() && canStartArg(p.current()) && p.current().Type != lexer.In &&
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
		if !p.isPropStart() && canStartArg(p.current()) && p.current().Type != lexer.In &&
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
	case "sidebar":
		// sidebar --right w-30 py-2 px-3 bg-[#111111] with
		// section/item lines under it (or no block, when the
		// copied source carries them). The old form sidebar
		// right width 30 bg #111111 still parses, but never
		// mixed with props on one line.
		if p.current().Type == lexer.Ident && !isTUITailWord(p.current().Literal) &&
			!p.isPropStart() {
			side := p.advance()
			component.Side = side.Literal
			component.SideLine, component.SideCol = side.Line, side.Column
		}
		return p.parseOptionalChildren(start, component)
	case "card":
		// card variant-dark w-50 p-2 border-rounded with
		// title/content/footer lines under it (or no block,
		// when the copied source carries them).
		return p.parseOptionalChildren(start, component)
	case "statusbar":
		// statusbar left <text> right <text> with utility
		// props in any order around the sides:
		// statusbar px-2 left path bg-[#111111] right "ctrl+p".
		// Either side may come from the copied defaults; the
		// checker errors when neither side exists anywhere.
		for {
			if p.isPropStart() {
				if err := p.parseProps(component); err != nil {
					return nil, err
				}
				continue
			}
			if word, old := p.oldTailWordAt(); old {
				if component.Utility {
					return nil, p.mixingError(component, p.current(), word)
				}
				break
			}
			if p.current().Type != lexer.Ident ||
				(p.current().Literal != "left" && p.current().Literal != "right") {
				break
			}
			word := p.advance() // left / right
			if (word.Literal == "left" && component.Value != nil) ||
				(word.Literal == "right" && component.Value2 != nil) {
				return nil, p.errorAt(word,
					"This statusbar already has a "+word.Literal+" side.",
					"Write each side once, like: "+example)
			}
			if !canStartArg(p.current()) || p.isPropStart() {
				return nil, p.errorAt(p.current(),
					word.Literal+" needs its text after it.",
					"Write it like: "+example)
			}
			value, err := p.parseComponentArg()
			if err != nil {
				return nil, err
			}
			if word.Literal == "left" {
				component.Value = value
			} else {
				component.Value2 = value
			}
		}
		if err := p.parseComponentTails(component); err != nil {
			return nil, err
		}
		return component, nil
	case "table":
		return p.parseTable(component)
	}

	// title, text, list, choose, checkboxes, input, textarea,
	// confirm, progress, spinner, badge, log, footer, status,
	// message, content, section, meta and chat all start with
	// one value. A prompt may omit its placeholder when the
	// copied prompt source carries one: prompt into message.
	if component.Kind == "prompt" &&
		((p.current().Type == lexer.Ident && p.current().Literal == "into") || p.isPropStart()) {
		// No placeholder written; the checker asks for the
		// copied default or a written placeholder.
	} else {
		if !canStartArg(p.current()) || p.isPropStart() {
			return nil, p.errorAt(p.current(),
				fmt.Sprintf("%s needs a value after it.", component.Kind),
				"Write it like: "+example)
		}
		value, err := p.parseComponentArg()
		if err != nil {
			return nil, err
		}
		component.Value = value
	}

	switch component.Kind {
	case "item":
		// item "Figma" value "Connected" dot green: the value
		// and dot are each optional, in that order. Value2 is
		// the right-aligned value text.
		if p.current().Type == lexer.Ident && p.current().Literal == "value" {
			p.advance() // value
			if !canStartArg(p.current()) {
				return nil, p.errorAt(p.current(),
					"value needs its text after it, saying the item's right-aligned value.",
					"Write it like: "+example)
			}
			amount, err := p.parseComponentArg()
			if err != nil {
				return nil, err
			}
			component.Value2 = amount
		}
		if p.current().Type == lexer.Ident && p.current().Literal == "dot" {
			dot := p.advance() // dot
			component.DotLine, component.DotCol = dot.Line, dot.Column
			if p.current().Type != lexer.Ident && p.current().Type != lexer.Color {
				return nil, p.errorAt(p.current(),
					"dot needs a colour after it, saying the status dot colour.",
					"Write it like: "+example+". Colours are black, red, green, blue, yellow, magenta, cyan, white, gray, or a hex colour like #22cc88.")
			}
			component.Dot = p.advance().Literal
			if p.current().Type == lexer.Ident && p.current().Literal == "dot" {
				return nil, p.errorAt(p.current(),
					"This item already has a status dot.",
					"Write dot once, like: "+example)
			}
		}
	case "prompt", "input", "textarea", "confirm", "choose", "checkboxes":
		// prompt "type here..." into message accent-[#5c8aff],
		// with utility props in any order around into. The old
		// tails (height/accent/bg words) still parse after into,
		// never mixed with props. A prompt may carry an
		// indented meta line under it (parsed after the tails).
		for {
			if p.isPropStart() {
				if err := p.parseProps(component); err != nil {
					return nil, err
				}
				continue
			}
			if p.current().Type == lexer.Ident && p.current().Literal == "into" {
				if component.Into != "" || component.IntoExpr != nil {
					return nil, p.errorAt(p.current(),
						"This "+component.Kind+" already has an into variable.",
						"Write into once, like: "+example)
				}
				p.advance() // into
				if err := p.parseIntoTarget(start, component, example); err != nil {
					return nil, err
				}
				continue
			}
			break
		}
		if component.Into == "" && component.IntoExpr == nil {
			return nil, p.errorAt(p.current(),
				fmt.Sprintf("%s needs the word into, naming the variable it fills.", component.Kind),
				"Write it like: "+example)
		}
	case "progress":
		if p.isPropStart() {
			if err := p.parseProps(component); err != nil {
				return nil, err
			}
		}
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
	if component.Kind == "prompt" &&
		p.current().Type == lexer.Newline && p.peekAt(1).Type == lexer.Indent {
		children, err := p.parseComponentBlock(start, "prompt")
		if err != nil {
			return nil, err
		}
		component.Children = children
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

// parseComponentDecl parses a component declaration, the
// copied component source:
//
//	component sidebar
//	    prop --right
//	    prop w-30
//	    prop bg-[#111111]
//	    section "Context"
//	    item "Figma" value "Connected" dot-green
//
// prop lines carry the default utility props (one or more per
// line, each family once across the declaration). The other
// lines are default content: section/item for a sidebar,
// placeholder/meta for a prompt, title/content/footer for a
// card, left/right for a statusbar. A message declaration
// carries props only; its text is written at each usage.
func (p *parser) parseComponentDecl() (Statement, error) {
	start := p.advance() // component
	kindTok := p.current()
	if kindTok.Type != lexer.Ident {
		return nil, p.errorAt(kindTok,
			"component needs the component name after it.",
			"Write it like: component sidebar with prop lines indented under it. Copy one into your project with: tiki add @tui/sidebar")
	}
	p.advance() // kind
	decl := &ComponentDeclStatement{
		Kind: kindTok.Literal, Line: start.Line, Column: start.Column,
	}
	if !declKinds[decl.Kind] {
		return nil, p.errorAt(kindTok,
			"I don't know a copy-in component called "+decl.Kind+".",
			"Copy-in components are sidebar, prompt, message, card and statusbar. Copy one with: tiki add @tui/sidebar — then use sidebar loads components/sidebar.trx, whose declaration you own and can edit.")
	}
	// The block: prop lines and default content lines.
	p.skipNewlines()
	if p.current().Type != lexer.Indent {
		return nil, p.errorAt(start,
			"The component "+decl.Kind+" line needs its prop lines indented under it.",
			"Put the defaults under it, indented with 4 spaces, like:\ncomponent "+decl.Kind+"\n    prop "+declDefaultProp(decl.Kind))
	}
	p.advance() // indent
	// A scratch component collects the default props so the
	// duplicate and allowed-prop rules are exactly the usage
	// rules.
	scratch := &ComponentStatement{Kind: decl.Kind, Line: start.Line, Column: start.Column}
	p.skipNewlines()
	for p.current().Type != lexer.Dedent && p.current().Type != lexer.EOF {
		if err := p.parseDeclLine(decl, scratch); err != nil {
			return nil, err
		}
		if err := p.expectLineEnd(); err != nil {
			return nil, err
		}
		p.skipNewlines()
	}
	if p.current().Type == lexer.Dedent {
		p.advance()
	}
	if len(scratch.Props) == 0 && len(decl.Children) == 0 &&
		decl.Placeholder == nil && decl.Left == nil && decl.Right == nil {
		return nil, p.errorAt(start,
			"This component "+decl.Kind+" declaration is empty, so it customises nothing.",
			"Put at least one prop line in it, like:\ncomponent "+decl.Kind+"\n    prop "+declDefaultProp(decl.Kind))
	}
	decl.Props = scratch.Props
	p.blockJustEnded = true
	return decl, nil
}

func declDefaultProp(kind string) string {
	switch kind {
	case "sidebar":
		return "--right"
	case "prompt", "message":
		return "accent-[#5c8aff]"
	case "card":
		return "variant-dark"
	case "statusbar":
		return "bg-[#111111]"
	}
	return "px-2"
}

// parseDeclLine parses one line inside a component declaration.
func (p *parser) parseDeclLine(decl *ComponentDeclStatement, scratch *ComponentStatement) error {
	tok := p.current()
	if tok.Type != lexer.Ident {
		return p.errorAt(tok,
			"A component declaration holds prop lines and default content lines.",
			"Write a default prop like: prop w-30 — or default content for the "+decl.Kind+", indented under component "+decl.Kind+".")
	}
	switch tok.Literal {
	case "prop":
		p.advance() // prop
		if !p.isPropStart() {
			return p.errorAt(p.current(),
				"prop needs a utility prop after it, naming a default for the "+decl.Kind+".",
				"Write it like: prop "+declDefaultProp(decl.Kind)+". Props a "+decl.Kind+" takes are: "+availablePropsText(decl.Kind)+".")
		}
		return p.parseProps(scratch)
	case "placeholder", "left", "right":
		wantKind := map[string]string{
			"placeholder": "prompt", "left": "statusbar", "right": "statusbar",
		}[tok.Literal]
		if decl.Kind != wantKind {
			return p.errorAt(tok,
				"A "+tok.Literal+" default only belongs in a component "+wantKind+" declaration, not component "+decl.Kind+".",
				declContentFix(decl.Kind))
		}
		p.advance() // placeholder / left / right
		if !canStartArg(p.current()) || p.isPropStart() {
			return p.errorAt(p.current(),
				tok.Literal+" needs its text after it.",
				"Write it like: "+tok.Literal+" \"...\" indented under component "+decl.Kind+".")
		}
		value, err := p.parseComponentArg()
		if err != nil {
			return err
		}
		slot := map[string]*Expression{
			"placeholder": &decl.Placeholder,
			"left":        &decl.Left,
			"right":       &decl.Right,
		}[tok.Literal]
		if *slot != nil {
			return p.errorAt(tok,
				"This component "+decl.Kind+" already has a "+tok.Literal+" default.",
				"Keep one "+tok.Literal+" line in the declaration; a usage line can still override it.")
		}
		*slot = value
		return nil
	}
	// Default content lines, per component kind.
	allowed := map[string]map[string]bool{
		"sidebar":   {"section": true, "item": true},
		"prompt":    {"meta": true},
		"card":      {"title": true, "content": true, "footer": true, "text": true},
		"message":   {},
		"statusbar": {},
	}[decl.Kind]
	if !allowed[tok.Literal] {
		return p.errorAt(tok,
			"A component "+decl.Kind+" declaration does not hold a "+tok.Literal+" line.",
			declContentFix(decl.Kind))
	}
	child, err := p.parseComponent()
	if err != nil {
		return err
	}
	decl.Children = append(decl.Children, child)
	return nil
}

func declContentFix(kind string) string {
	switch kind {
	case "sidebar":
		return "A sidebar declaration holds prop lines and section/item default lines, like:\ncomponent sidebar\n    prop --right\n    section \"Context\"\n    item \"7,956 tokens\""
	case "prompt":
		return "A prompt declaration holds prop lines, a placeholder line and a meta line, like:\ncomponent prompt\n    prop accent-[#5c8aff]\n    placeholder \"Ask anything...\"\n    meta \"Build · model\""
	case "card":
		return "A card declaration holds prop lines and title/content/footer default lines, like:\ncomponent card\n    prop variant-dark\n    title \"Revenue\"\n    content \"$1,240\""
	case "statusbar":
		return "A statusbar declaration holds prop lines and left/right default lines, like:\ncomponent statusbar\n    prop bg-[#111111]\n    left \"~/todo-tui\"\n    right \"ctrl+p commands\""
	case "message":
		return "A message declaration holds prop lines only; its text is written at each usage, like:\ncomponent message\n    prop variant-user\n    prop accent-[#5c8aff]"
	}
	return "Write prop lines indented under component " + kind + "."
}
