// TUI checking (the tui Official Library): use tui after
// tiki install tui, exactly one screen block of components,
// on key / on select / on submit handlers, and exactly one
// start screen, in that order.
//
// State is plain top-level variables, like web routes: handlers
// read and change them, list/table/progress components read them
// through generated getters, and input/confirm components fill
// them through pointers. The shared-state analysis (shared.go)
// treats handlers and component getters like routes, so a
// background block updating the same values locks against them.
//
// A handler has no request to answer and no terminal to print
// to, so give, fail and say inside a handler are errors: a
// handler changes state and the screen redraws. The live
// components are list, table and progress (generated getters)
// plus input and confirm (pointers); title, text, footer,
// status and spinner read their text once, when the screen is
// built, so changing a text variable later does not redraw
// them. A failure a handler can meet must be
// handled inside it with try or or else, exactly like main.
package checker

import (
	"fmt"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

// tuiComponentNames lists the components for error messages, in
// the order the docs teach them.
var tuiComponentNames = []string{
	"title", "text", "box", "row", "column", "list", "input",
	"confirm", "table", "progress", "spinner", "footer", "status",
}

// tuiColors are the style colours: text "hello" in red bold.
var tuiColors = map[string]bool{
	"red": true, "green": true, "blue": true, "yellow": true,
	"black": true, "magenta": true, "cyan": true, "white": true, "gray": true,
}

// tuiStyleWords are the style words that may follow a colour.
var tuiStyleWords = map[string]bool{
	"bold": true, "dim": true, "underline": true,
}

// requireTUI asks for the use tui line, exactly like requireWeb.
// tui is an Official Library: the use line plus one
// tiki install tui per project.
func (c *checker) requireTUI(line, column int, what string) error {
	if c.fileUses[c.file]["tui"] {
		return nil
	}
	return c.errorAt(line, column,
		fmt.Sprintf("%s needs the tui library, which %s does not use yet.", what, c.file),
		fmt.Sprintf("Add use tui at the very top of %s, and install the library once in this project: tiki install tui", c.file))
}

// checkTUIStatement checks the TUI statements. It reports
// handled=false for statements the other phases own. It also
// guards say, give and fail inside a handler, which have no
// terminal or request to answer there.
func (c *checker) checkTUIStatement(stmt parser.Statement, s *scope) (bool, error) {
	if c.inTUIHandler > 0 {
		switch st := stmt.(type) {
		case *parser.SayStatement:
			return true, c.errorAt(st.Line, st.Column,
				"say prints to the terminal, but the screen owns the terminal while it runs, so say inside a handler would corrupt the display.",
				"Show it through a live component instead: add the message to a list the screen shows, like add \"saved\" to messages with list messages in the screen. Text and status components read their words once, when the screen is built.")
		case *parser.GiveStatement:
			return true, c.errorAt(st.Line, st.Column,
				"give hands a value back, but a handler has no caller and no request to answer.",
				"Change the top-level variables instead; list, table and progress components read them again when the screen redraws after the handler.")
		case *parser.FailStatement:
			return true, c.errorAt(st.Line, st.Column,
				"fail stops with a message, but a handler has no caller to hand the failure to and no terminal to print it on.",
				"Handle the problem inside the handler: wrap risky work in try with a catch problem under it, and show the problem by adding it to a list the screen shows.")
		}
	}
	switch st := stmt.(type) {
	case *parser.ScreenStatement:
		return true, c.checkScreen(st, s)
	case *parser.ComponentStatement:
		return true, c.checkComponentOutside(st)
	case *parser.HandlerStatement:
		return true, c.checkHandler(st, s)
	case *parser.StartScreenStatement:
		return true, c.checkStartScreen(st)
	}
	return false, nil
}

func (c *checker) checkScreen(st *parser.ScreenStatement, s *scope) error {
	if err := c.requireTopLevel(st.Line, st.Column, "A screen", "screen \"Todo\""); err != nil {
		return err
	}
	what := "screen"
	if st.Name != "" {
		what = "screen \"" + st.Name + "\""
	}
	if err := c.requireTUI(st.Line, st.Column, what); err != nil {
		return err
	}
	if c.screenSeen {
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("The program already has a screen block (on line %d). A TUI program has exactly one screen.", c.screenStmt.Line),
			"Keep one screen block and put every component inside it, arranging them with box, row and column.")
	}
	c.screenSeen = true
	c.screenStmt = st
	c.info.HasTUI = true
	return c.checkComponents(st.Components, s, "screen")
}

// checkComponentOutside reports a component that is not inside a
// screen, box, row or column.
func (c *checker) checkComponentOutside(st *parser.ComponentStatement) error {
	example := "screen \"Todo\"\n    " + componentExample(st.Kind)
	if st.Kind == "unknown" {
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("%q is not a TUI component, and components only live inside a screen.", st.Name),
			"Components are: "+strings.Join(tuiComponentNames, ", ")+". Write them inside a screen block, like:\n"+example)
	}
	return c.errorAt(st.Line, st.Column,
		fmt.Sprintf("The %s component is outside the screen, so it would never be drawn.", st.Kind),
		"Move it inside the screen block (or a box, row or column inside it), like:\n"+example)
}

// componentExample is one written example of a component, for
// error fixes.
func componentExample(kind string) string {
	switch kind {
	case "title":
		return "title \"My Todos\""
	case "text":
		return "text \"hello\""
	case "box":
		return "box \"Stats\"\n        text \"3 items\""
	case "row":
		return "row\n        text \"left\"\n        text \"right\""
	case "column":
		return "column\n        text \"one\"\n        text \"two\""
	case "list":
		return "list todos"
	case "input":
		return "input \"Add a todo\" into new_todo"
	case "confirm":
		return "confirm \"Delete all?\" into sure"
	case "table":
		return "table \"Name\", \"Age\" from rows"
	case "progress":
		return "progress \"Loading\" value percent"
	case "spinner":
		return "spinner \"Working\""
	case "footer":
		return "footer \"enter add - q quit\""
	case "status":
		return "status \"ready\""
	}
	return "title \"My Todos\""
}

func (c *checker) checkComponents(components []*parser.ComponentStatement, s *scope, parent string) error {
	for _, component := range components {
		if err := c.checkComponent(component, s); err != nil {
			return err
		}
	}
	if parent == "row" {
		total := 0
		for _, component := range components {
			total += component.Width
			if total > 100 {
				return c.errorAt(component.Line, component.Column,
					fmt.Sprintf("The widths in this row add up to more than 100 percent (already %d), so the cards cannot fit side by side.", total),
					"Make the widths in one row add up to 100 or less, like: box \"Left\" width 30 beside box \"Right\" width 70. A box without width shares what is left.")
			}
		}
	}
	return nil
}

// checkComponentSize validates a box size tail:
// box "Left" width 30 height 10. Width is a percent of the
// available width (1 to 100); height is total card lines
// including the border (at least 3: top border, one content
// line, bottom border — height 1 and 2 cannot draw a card).
// Only box takes a size.
func (c *checker) checkComponentSize(st *parser.ComponentStatement) error {
	if st.WidthExpr == nil && st.HeightExpr == nil && !st.HeightFull {
		return nil
	}
	if st.Kind != "box" {
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("Only a box (card) takes width and height; the %s component sizes itself.", st.Kind),
			"Put it inside a sized box instead, like:\nbox \"Panel\" width 50 height 10\n    "+componentExample(st.Kind))
	}
	size := func(expr parser.Expression, word string) (int, error) {
		if unary, ok := expr.(*parser.Unary); ok && unary.Op == "-" {
			if lit, ok := unary.Value.(*parser.NumberLiteral); ok && !lit.IsDecimal {
				var n int
				fmt.Sscanf(lit.Literal, "%d", &n)
				return -n, nil // range check below reports it
			}
		}
		lit, ok := expr.(*parser.NumberLiteral)
		if !ok || lit.IsDecimal {
			return 0, c.errorExpr(expr,
				fmt.Sprintf("%s needs a plain whole number written in the code, so the layout is known before the program runs.", word),
				"Write it like: box \"Left\" width 30 height 10, or height full to fill the available height")
		}
		var n int
		if _, err := fmt.Sscanf(lit.Literal, "%d", &n); err != nil {
			return 0, c.errorExpr(expr,
				fmt.Sprintf("%s needs a plain whole number.", word),
				"Write it like: box \"Left\" width 30 height 10")
		}
		return n, nil
	}
	if st.WidthExpr != nil {
		n, err := size(st.WidthExpr, "width")
		if err != nil {
			return err
		}
		if n < 1 || n > 100 {
			return c.errorExpr(st.WidthExpr,
				fmt.Sprintf("width %d is not a percent of the available width. Width runs from 1 to 100.", n),
				"Write it like: box \"Left\" width 30 beside box \"Right\" width 70")
		}
		st.Width = n
	}
	if st.HeightExpr != nil {
		n, err := size(st.HeightExpr, "height")
		if err != nil {
			return err
		}
		if st.NoBorder {
			if n < 1 {
				return c.errorExpr(st.HeightExpr,
					fmt.Sprintf("height %d is too short: a borderless card still needs at least height 1, or height full to fill the available height.", n),
					"Write it like: box \"\" width 25 height full bg gray no border")
			}
		} else if n < 3 {
			return c.errorExpr(st.HeightExpr,
				fmt.Sprintf("height %d is too short for a card: height counts every line including the border, so the smallest card is height 3 (top border, one content line, bottom border).", n),
				"Write it like: box \"Left\" height 10")
		}
		st.Height = n
	}
	return nil
}

// checkComponent checks one component inside a screen, box, row
// or column: its value types, its style tail, and its children.
func (c *checker) checkComponent(st *parser.ComponentStatement, s *scope) error {
	if st.Kind == "unknown" {
		fix := "Components are: " + strings.Join(tuiComponentNames, ", ") +
			". State and instructions live outside the screen: create variables above it and change them in on key, on select and on submit handlers."
		if suggestion := closestName(st.Name, tuiComponentNames); suggestion != "" {
			fix = fmt.Sprintf("Did you mean %s? Write it like: %s. Components are: %s.",
				suggestion, componentExample(suggestion), strings.Join(tuiComponentNames, ", "))
		}
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("%q is not a TUI component, so the screen does not know how to draw it.", st.Name),
			fix)
	}
	if err := c.checkComponentStyle(st); err != nil {
		return err
	}
	if err := c.checkComponentSize(st); err != nil {
		return err
	}
	switch st.Kind {
	case "title", "text", "footer", "status", "spinner":
		return c.checkComponentText(st, st.Value, s,
			fmt.Sprintf("%s needs its words as text", st.Kind),
			"Write it like: "+componentExample(st.Kind))
	case "box":
		if err := c.checkComponentText(st, st.Value, s,
			"box needs its title as text",
			"Write it like: box \"Stats\" with components indented under it."); err != nil {
			return err
		}
		return c.checkComponents(st.Children, s, "box")
	case "row", "column":
		if st.Value != nil {
			return c.errorExpr(st.Value,
				fmt.Sprintf("%s takes no value of its own; it only arranges the components under it.", st.Kind),
				"Write it like:\n"+componentExample(st.Kind))
		}
		return c.checkComponents(st.Children, s, st.Kind)
	case "list":
		value, err := c.checkExpr(st.Value, s)
		if err != nil {
			return err
		}
		want := listOf(simple(Text))
		if value.typ.Kind == Unknown {
			value.slot.suggest(want)
			return nil
		}
		if !equalTypes(value.typ, want) {
			return c.errorExpr(st.Value,
				fmt.Sprintf("list shows a list of text, but this is %s.", value.typ),
				"Give it a list of text, like: todos = [] of text above the screen, then list todos. Turn other values into text first, like text from value.")
		}
		return nil
	case "input", "confirm":
		if err := c.checkComponentText(st, st.Value, s,
			fmt.Sprintf("%s needs its prompt as text", st.Kind),
			"Write it like: "+componentExample(st.Kind)); err != nil {
			return err
		}
		want := simple(Text)
		wantName := "text"
		if st.Kind == "confirm" {
			want = simple(Bool)
			wantName = "yes-no"
		}
		return c.checkIntoTarget(st, want, wantName, s)
	case "table":
		value, err := c.checkExpr(st.Value, s)
		if err != nil {
			return err
		}
		want := listOf(listOf(simple(Text)))
		if value.typ.Kind == Unknown {
			value.slot.suggest(want)
			return nil
		}
		if !equalTypes(value.typ, want) {
			return c.errorExpr(st.Value,
				fmt.Sprintf("table rows are a list of lists of text (one inner list per row), but this is %s.", value.typ),
				"Give it rows like: rows = [[\"Ali\", \"16\"], [\"Zain\", \"17\"]] above the screen, then table \"Name\", \"Age\" from rows.")
		}
		return nil
	case "progress":
		if err := c.checkComponentText(st, st.Value, s,
			"progress needs its label as text",
			"Write it like: "+componentExample(st.Kind)); err != nil {
			return err
		}
		amount, err := c.checkExpr(st.Value2, s)
		if err != nil {
			return err
		}
		if amount.typ.Kind == Unknown {
			amount.slot.suggest(simple(Decimal))
			return nil
		}
		if !amount.typ.isNumeric() {
			return c.errorExpr(st.Value2,
				fmt.Sprintf("progress value says how full the bar is, so it needs a number, but this is %s.", amount.typ),
				"Write it like: progress \"Loading\" value percent, with percent a number or decimal variable.")
		}
		return nil
	}
	return fmt.Errorf("tricks bug: checker does not know component %q", st.Kind)
}

// checkComponentText checks a component value that must be text.
func (c *checker) checkComponentText(st *parser.ComponentStatement, expr parser.Expression, s *scope, what, fix string) error {
	value, err := c.checkExpr(expr, s)
	if err != nil {
		return err
	}
	if value.typ.Kind == Unknown {
		value.slot.suggest(simple(Text))
		return nil
	}
	if value.typ.Kind != Text {
		return c.errorExpr(expr,
			fmt.Sprintf("%s, but this is %s.", what, value.typ), fix)
	}
	return nil
}

// checkComponentStyle checks an in <colour> [bold|dim|underline]
// tail. Only the text components may be styled.
func (c *checker) checkComponentStyle(st *parser.ComponentStatement) error {
	if st.NoBorder {
		if st.Kind != "box" {
			return c.errorAt(st.NoBorderLine, st.NoBorderCol,
				fmt.Sprintf("Only a box (card) takes no border; the %s component never draws a border.", st.Kind),
				"Put it inside a borderless box instead, like:\nbox \"\" bg gray no border\n    "+componentExample(st.Kind))
		}
		if len(st.Style) > 0 {
			return c.errorAt(st.StyleLine, st.StyleCol,
				"in colours the border and heading, but this box says no border, so there is nothing for in to colour.",
				"Remove the in colour, like: box \"\" width 25 height full bg gray no border. Or remove no border to keep the coloured border.")
		}
		if lit, ok := st.Value.(*parser.StringLiteral); ok && !emptyTextLiteral(lit) {
			return c.errorExpr(st.Value,
				"This box says no border, so its title would never be shown: a borderless card has no heading.",
				"Give it an empty title, like: box \"\" width 25 height full bg gray no border. Or remove no border to show the title on the border.")
		}
	}
	if st.Background != "" {
		if st.Kind != "box" {
			return c.errorAt(st.BgLine, st.BgCol,
				fmt.Sprintf("Only a box (card) takes a bg background colour; the %s component has no card interior to fill.", st.Kind),
				"Put it inside a styled box instead, like:\nbox \"Panel\" bg blue\n    "+componentExample(st.Kind))
		}
		if !tuiColors[st.Background] {
			fix := "Colours are black, red, green, blue, yellow, magenta, cyan, white and gray, like: box \"Left\" in cyan bg blue"
			if suggestion := closestName(st.Background, []string{"black", "red", "green", "blue", "yellow", "magenta", "cyan", "white", "gray"}); suggestion != "" {
				fix = fmt.Sprintf("Did you mean bg %s? %s", suggestion, fix)
			}
			return c.errorAt(st.BgLine, st.BgCol,
				fmt.Sprintf("I don't know the background colour %q.", st.Background), fix)
		}
	}
	if len(st.Style) == 0 {
		return nil
	}
	switch st.Kind {
	case "title", "text", "footer", "status", "spinner", "box":
	default:
		return c.errorAt(st.StyleLine, st.StyleCol,
			fmt.Sprintf("The %s component cannot be styled with in; only title, text, footer, status, spinner and box take a style.", st.Kind),
			"Style the text components inside it instead, like: text \"hello\" in red bold")
	}
	colour := st.Style[0]
	if !tuiColors[colour] {
		if tuiStyleWords[colour] {
			return c.errorAt(st.StyleLine, st.StyleCol,
				fmt.Sprintf("in %s names a style but no colour. A style starts with a colour.", colour),
				"Write it like: text \"hello\" in red "+colour+". Colours are black, red, green, blue, yellow, magenta, cyan, white and gray.")
		}
		fix := "Colours are black, red, green, blue, yellow, magenta, cyan, white and gray, optionally followed by bold, dim or underline, like: text \"hello\" in red bold"
		if suggestion := closestName(colour, []string{"black", "red", "green", "blue", "yellow", "magenta", "cyan", "white", "gray"}); suggestion != "" {
			fix = fmt.Sprintf("Did you mean in %s? %s", suggestion, fix)
		}
		return c.errorAt(st.StyleLine, st.StyleCol,
			fmt.Sprintf("I don't know the colour %q.", colour), fix)
	}
	seen := map[string]bool{}
	for _, word := range st.Style[1:] {
		if tuiColors[word] {
			return c.errorAt(st.StyleLine, st.StyleCol,
				fmt.Sprintf("This style names two colours, %s and %s.", colour, word),
				"Pick one colour, optionally followed by bold, dim or underline, like: text \"hello\" in red bold")
		}
		if !tuiStyleWords[word] {
			fix := "After the colour, a style may add bold, dim or underline, like: text \"hello\" in red bold"
			if suggestion := closestName(word, []string{"bold", "dim", "underline"}); suggestion != "" {
				fix = fmt.Sprintf("Did you mean %s? %s", suggestion, fix)
			}
			return c.errorAt(st.StyleLine, st.StyleCol,
				fmt.Sprintf("I don't know the style word %q.", word), fix)
		}
		if seen[word] {
			return c.errorAt(st.StyleLine, st.StyleCol,
				fmt.Sprintf("This style says %s twice.", word),
				"Write each style word once, like: text \"hello\" in red bold")
		}
		seen[word] = true
	}
	return nil
}

// checkIntoTarget checks an input/confirm into target: a plain
// top-level variable of the right type, created above the
// screen, that the component fills as the person types or
// answers.
func (c *checker) checkIntoTarget(st *parser.ComponentStatement, want Type, wantName string, s *scope) error {
	example := componentExample(st.Kind)
	if st.IntoExpr != nil {
		return c.errorExpr(st.IntoExpr,
			fmt.Sprintf("%s into needs a plain variable name to fill, not a value worked out from something else.", st.Kind),
			"Create a "+wantName+" variable above the screen and name it, like: "+example)
	}
	sym := s.lookup(st.Into)
	if sym == nil || (sym.global && !sym.declared) {
		return c.errorAt(st.IntoLine, st.IntoColumn,
			fmt.Sprintf("%s into %s fills the variable %q, but it is not created above the screen yet.", st.Kind, st.Into, st.Into),
			"Create it above the screen block, like: "+st.Into+" = "+map[bool]string{true: "no", false: "\"\""}[want.Kind == Bool]+", then write: "+example)
	}
	if !sym.global {
		return c.errorAt(st.IntoLine, st.IntoColumn,
			fmt.Sprintf("%s into %s needs a top-level variable, so handlers can read what was typed.", st.Kind, st.Into),
			"Create "+st.Into+" at the top level, above the screen, like: "+example)
	}
	if sym.keep {
		return c.errorAt(st.IntoLine, st.IntoColumn,
			fmt.Sprintf("%q is a keep value, so %s cannot fill it as the person types.", st.Into, st.Kind),
			"Use an ordinary variable for into, created without keep above the screen.")
	}
	if sym.typ.Kind == Unknown {
		if sym.infer != nil {
			sym.infer.suggest(want)
		}
	} else if !equalTypes(sym.typ, want) {
		return c.errorAt(st.IntoLine, st.IntoColumn,
			fmt.Sprintf("%s fills a %s variable, but %q is %s.", st.Kind, wantName, st.Into, sym.typ),
			"Create a "+wantName+" variable above the screen for it, like: "+example)
	}
	sym.read = true
	return nil
}

func (c *checker) checkHandler(st *parser.HandlerStatement, s *scope) error {
	what := "on " + st.Event
	if st.Event == "key" {
		what = "on key \"" + st.Key + "\""
	}
	if err := c.requireTopLevel(st.Line, st.Column, "A handler", what); err != nil {
		return err
	}
	if err := c.requireTUI(st.Line, st.Column, what); err != nil {
		return err
	}
	if !c.screenSeen {
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("%s has no screen to handle events for yet.", what),
			"Write the screen block first, then its handlers, then start screen, like:\nscreen \"Todo\"\n    title \"My Todos\"\n\non key \"enter\"\n    add new_todo to todos\n\nstart screen")
	}
	switch st.Event {
	case "key":
		if st.Key == "" {
			return c.errorAt(st.Line, st.Column,
				"The key name is empty.",
				"Name the key, like: on key \"enter\". Keys are enter, esc, tab, space, up, down, left, right, backspace, delete, or one letter like \"q\".")
		}
		if first, exists := c.onKeys[st.Key]; exists {
			return c.errorAt(st.Line, st.Column,
				fmt.Sprintf("There are already two on key \"%s\" handlers (the first is on line %d), so a press would not know which one to run.", st.Key, first.Line),
				"Keep one handler for each key and put everything it does in that block.")
		}
		c.onKeys[st.Key] = st
	case "select":
		if c.onSelectSeen {
			return c.errorAt(st.Line, st.Column,
				"The program already has an on select handler.",
				"Keep one on select handler and put everything it does in that block.")
		}
		c.onSelectSeen = true
		if len(st.Inputs) != 2 {
			return c.errorAt(st.Line, st.Column,
				fmt.Sprintf("on select receives two inputs, the position and the item, but this handler names %d.", len(st.Inputs)),
				"Write it like: on select index, item — index is a number (positions start at 1) and item is the selected text. The names are yours to choose.")
		}
	case "submit":
		if c.onSubmitSeen {
			return c.errorAt(st.Line, st.Column,
				"The program already has an on submit handler.",
				"Keep one on submit handler and put everything it does in that block.")
		}
		c.onSubmitSeen = true
		if len(st.Inputs) != 1 {
			return c.errorAt(st.Line, st.Column,
				fmt.Sprintf("on submit receives one input, the submitted text, but this handler names %d.", len(st.Inputs)),
				"Write it like: on submit value — value is the text that was submitted. The name is yours to choose.")
		}
	}

	handlerScope := newScope(s)
	inputTypes := []Type{simple(Number), simple(Text)}
	if st.Event == "submit" {
		inputTypes = []Type{simple(Text)}
	}
	seen := map[string]bool{}
	for i, input := range st.Inputs {
		if isCapitalName(input.Name) {
			return c.errorAt(input.Line, input.Column,
				fmt.Sprintf("Handler input names start with a small letter, but %q starts with a capital.", input.Name),
				fmt.Sprintf("Write it like: %s", strings.ToLower(input.Name[:1])+input.Name[1:]))
		}
		if seen[input.Name] {
			return c.errorAt(input.Line, input.Column,
				fmt.Sprintf("This handler names its input %q twice.", input.Name),
				"Give every input a different name, like: on select index, item")
		}
		seen[input.Name] = true
		if _, isTask := c.tasks[input.Name]; isTask {
			return c.errorAt(input.Line, input.Column,
				fmt.Sprintf("The handler input %q has the same name as a task, so it could never be read.", input.Name),
				"Rename the input or the task.")
		}
		sym := &symbol{
			name: input.Name, typ: inputTypes[i], exemptUnused: true,
			line: input.Line, column: input.Column,
		}
		handlerScope.vars[input.Name] = sym
		handlerScope.order = append(handlerScope.order, sym)
	}

	savedTry, savedOrElse, savedLoop := c.tryDepth, c.orElseDepth, c.loopDepth
	c.tryDepth, c.orElseDepth, c.loopDepth = 0, 0, 0
	c.inTUIHandler++
	err := c.checkStatements(st.Body, handlerScope)
	c.inTUIHandler--
	c.tryDepth, c.orElseDepth, c.loopDepth = savedTry, savedOrElse, savedLoop
	if err != nil {
		return err
	}
	return c.checkUnused(handlerScope)
}

func (c *checker) checkStartScreen(st *parser.StartScreenStatement) error {
	if err := c.requireTopLevel(st.Line, st.Column, "start screen", "start screen"); err != nil {
		return err
	}
	if err := c.requireTUI(st.Line, st.Column, "start screen"); err != nil {
		return err
	}
	if c.tuiStartSeen {
		return c.errorAt(st.Line, st.Column,
			"The program already has a start screen line. A TUI program starts its screen exactly once.",
			"Keep one start screen line, after the screen block and its handlers.")
	}
	if !c.screenSeen {
		return c.errorAt(st.Line, st.Column,
			"start screen has no screen to start yet.",
			"Write the screen block first, then its handlers, then start screen as the last line, like:\nscreen \"Todo\"\n    title \"My Todos\"\n\nstart screen")
	}
	c.tuiStartSeen = true
	c.tuiStartStmt = st
	return nil
}

// afterStartScreenError reports a statement after start screen,
// which blocks until the person quits and so would never run.
func (c *checker) afterStartScreenError(stmt parser.Statement) error {
	line, column := parser.StatementPos(stmt)
	switch stmt.(type) {
	case *parser.ScreenStatement:
		return c.errorAt(line, column,
			"This screen comes after start screen, so it would never be drawn: start screen runs the screen and does not return until the person quits.",
			"Move the screen block above start screen, and keep start screen as the last line.")
	case *parser.HandlerStatement:
		return c.errorAt(line, column,
			"This handler comes after start screen, so it would never be registered: start screen runs the screen and does not return until the person quits.",
			"Move every handler above start screen, between the screen block and start screen.")
	case *parser.StartScreenStatement:
		return c.errorAt(line, column,
			"The program already has a start screen line. A TUI program starts its screen exactly once.",
			"Keep one start screen line, after the screen block and its handlers.")
	default:
		return c.errorAt(line, column,
			"This line comes after start screen, so it would never run: start screen runs the screen and does not return until the person quits.",
			"Move it above start screen, or into a handler or task.")
	}
}

// emptyTextLiteral reports whether a text literal is exactly
// "" (no plain text and no interpolation).
func emptyTextLiteral(lit *parser.StringLiteral) bool {
	for _, part := range lit.Parts {
		if part.Text != "" || part.Value != nil {
			return false
		}
	}
	return true
}
