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
// components are title, text, footer, status and badge
// (generated text getters), list, choose, checkboxes, log,
// table and progress (generated getters), and input, textarea,
// confirm, modal and toast (pointers); spinner, a box/tab/modal/
// form title, and an input prompt read their text once, when
// the screen is built. Nesting is strict: theme is the first
// line of the screen and written once, modal and toast sit at
// the top level of the screen, tabs holds only tab blocks, and
// a form holds only input, textarea and confirm. A failure a
// handler can meet must be handled inside it with try or
// or else, exactly like main.
package checker

import (
	"fmt"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

// tuiComponentNames lists the components for error messages, in
// the order the docs teach them.
var tuiComponentNames = []string{
	"title", "text", "box", "row", "column", "list", "choose",
	"checkboxes", "input", "textarea", "confirm", "table",
	"progress", "spinner", "badge", "divider", "spacer", "log",
	"tabs", "tab", "modal", "toast", "form", "footer", "status",
	"sidebar", "section", "item", "prompt", "meta", "chat",
	"message", "card", "content", "statusbar", "theme",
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
				"Show it through a live component instead: set a text variable the screen shows, like message = \"saved\" with text message or status message in the screen, or add it to a list the screen shows with list messages.")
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
	case *parser.ComponentDeclStatement:
		return true, c.checkComponentDecl(st, s)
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
	if len(st.Components) == 1 && st.Components[0].Kind == "theme" {
		return c.errorAt(st.Line, st.Column,
			"This screen only names a theme, so there is nothing to draw.",
			"Put at least one component after the theme line, like:\nscreen\n    theme dark\n    title \"My Todos\"")
	}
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
	if st.Kind == "tab" {
		return c.errorAt(st.Line, st.Column,
			"A tab is outside a tabs block, so it would never be drawn.",
			"Put it inside tabs in the screen, like:\nscreen\n    tabs\n        tab \"Home\"\n            text \"Welcome\"")
	}
	if st.Kind == "section" || st.Kind == "item" {
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("A %s only lives inside a sidebar, so this %s would never be drawn.", st.Kind, st.Kind),
			"Put it inside a sidebar in the screen, like:\nscreen\n    sidebar --right w-30 bg-[#111111]\n        section \"Context\"\n        "+componentExample(st.Kind))
	}
	if st.Kind == "meta" {
		return c.errorAt(st.Line, st.Column,
			"A meta line only lives inside a prompt, so this meta would never be drawn.",
			"Put it indented under a prompt in the screen, like:\nscreen\n    prompt \"type here...\" into message\n        meta \"Build \u00b7 model\"")
	}
	if st.Kind == "content" {
		return c.errorAt(st.Line, st.Column,
			"A content line only lives inside a card, so this content would never be drawn.",
			"Put it inside a card in the screen, like:\nscreen\n    card variant-dark p-2\n        title \"Revenue\"\n        content \"$1,240\"")
	}
	if st.Kind == "theme" {
		return c.errorAt(st.Line, st.Column,
			"theme is outside the screen, so it would never apply.",
			"Write it as the first line in the screen, like:\nscreen\n    theme dark\n    title \"My Todos\"")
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
	case "choose":
		return "choose colours into picked"
	case "checkboxes":
		return "checkboxes toppings into chosen"
	case "input":
		return "input \"Add a todo\" into new_todo"
	case "textarea":
		return "textarea \"Write your notes\" into notes"
	case "confirm":
		return "confirm \"Delete all?\" into sure"
	case "table":
		return "table \"Name\", \"Age\" from rows"
	case "progress":
		return "progress \"Loading\" value percent"
	case "spinner":
		return "spinner \"Working\""
	case "badge":
		return "badge \"NEW\" in green"
	case "divider":
		return "divider in gray"
	case "spacer":
		return "spacer 2"
	case "log":
		return "log messages"
	case "tabs":
		return "tabs\n        tab \"Home\"\n            text \"Welcome\""
	case "tab":
		return "tab \"Home\"\n            text \"Welcome\""
	case "modal":
		return "modal \"Delete all?\" when show_modal\n        text \"This cannot be undone.\""
	case "toast":
		return "toast message"
	case "form":
		return "form \"Sign up\"\n        input \"Your name\" into name"
	case "footer":
		return "footer \"enter add - q quit\""
	case "status":
		return "status \"ready\""
	case "sidebar":
		return "sidebar --right w-30 py-2 px-3 bg-[#111111]\n        section \"Context\"\n        item \"7,956 tokens\""
	case "section":
		return "section \"Context\""
	case "item":
		return "item \"Figma\" value \"Connected\" dot-green"
	case "prompt":
		return "prompt \"type here...\" into message accent-[#5c8aff] bg-[#171717]"
	case "meta":
		return "meta \"Build \u00b7 model \u00b7 ~/todo-tui\""
	case "chat":
		return "chat messages accent-[#5c8aff] px-2"
	case "statusbar":
		return "statusbar left \"~/todo-tui\" right \"ctrl+p commands\" bg-[#111111] px-2"
	case "message":
		return "message \"hello\" variant-user accent-[#5c8aff] px-2 py-1"
	case "card":
		return "card variant-dark w-50 p-2 border-rounded\n        title \"Revenue\"\n        content \"$1,240\"\n        footer \"vs last month\""
	case "content":
		return "content \"$1,240\" --bold"
	case "theme":
		return "theme dark"
	}
	return "title \"My Todos\""
}

func (c *checker) checkComponents(components []*parser.ComponentStatement, s *scope, parent string) error {
	for i, component := range components {
		if err := c.checkComponent(component, s, parent, i); err != nil {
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

// tuiWholeNumber reads a plain whole number written in the
// code, for a layout tail or a spacer count. A leading minus is
// read so the range check can name the value.
func (c *checker) tuiWholeNumber(expr parser.Expression, word, example string) (int, error) {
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
			"Write it like: "+example)
	}
	var n int
	if _, err := fmt.Sscanf(lit.Literal, "%d", &n); err != nil {
		return 0, c.errorExpr(expr,
			fmt.Sprintf("%s needs a plain whole number.", word),
			"Write it like: "+example)
	}
	return n, nil
}

// isHexColor reports whether a style or bg word is a hex
// colour: # followed by exactly six hex digits. The lexer only
// makes a colour token of that shape; the checker validates
// again so a hand-built or future token cannot slip through.
func isHexColor(word string) bool {
	if len(word) != 7 || word[0] != '#' {
		return false
	}
	for _, r := range word[1:] {
		if !(('0' <= r && r <= '9') || ('a' <= r && r <= 'f') || ('A' <= r && r <= 'F')) {
			return false
		}
	}
	return true
}

const tuiColorList = "black, red, green, blue, yellow, magenta, cyan, white, gray, or a hex colour like #ff8800"

// checkComponentLayout validates the layout tails:
// box "Left" width 30 height 10 padding 2 margin 1. Width is a
// percent of the available width (1 to 100); height is total
// card lines including the border (at least 3: top border, one
// content line, bottom border — height 1 and 2 cannot draw a
// card; a borderless card needs at least 1); padding and margin
// run 0 to 10. Sidebar also takes width (always full height)
// and prompt takes height (minimum total lines, 3 to 12).
func (c *checker) checkComponentLayout(st *parser.ComponentStatement) error {
	if st.WidthExpr == nil && st.HeightExpr == nil && st.HeightFullLine == 0 &&
		st.PaddingExpr == nil && st.MarginExpr == nil {
		return nil
	}
	// Which kinds take which tail: box takes all of them,
	// sidebar takes width (its height is always full), prompt
	// takes height (its minimum total lines). Padding and
	// margin are box-only; the high-level components carry
	// their own built-in padding.
	if st.WidthExpr != nil && st.Kind != "box" && st.Kind != "sidebar" {
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("Only a box (card) or a sidebar takes width; the %s component sizes itself.", st.Kind),
			"Put it inside a sized box instead, like:\nbox \"Panel\" width 50 height 10 padding 2\n    "+componentExample(st.Kind))
	}
	if (st.HeightExpr != nil || st.HeightFullLine > 0) && st.Kind != "box" && st.Kind != "prompt" {
		fix := "Put it inside a sized box instead, like:\nbox \"Panel\" width 50 height 10 padding 2\n    " + componentExample(st.Kind)
		if st.Kind == "sidebar" {
			fix = "A sidebar always fills the available height; write its width instead, like: sidebar --right w-30 bg-[#111111] with section and item lines under it."
		}
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("Only a box (card) or a prompt takes height; the %s component sizes itself.", st.Kind),
			fix)
	}
	if st.HeightFullLine > 0 && st.Kind == "prompt" {
		return c.errorAt(st.Line, st.Column,
			"A prompt height is its minimum total lines, not the full screen height.",
			"Write a line count instead, like: prompt \"type here...\" into message h-5 accent-[#5c8aff] bg-[#171717]. The prompt grows past it as the text wraps.")
	}
	if (st.PaddingExpr != nil || st.MarginExpr != nil) && st.Kind != "box" {
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("Only a box (card) takes padding and margin; the %s component carries its own built-in spacing.", st.Kind),
			"Put it inside a padded box instead, like:\nbox \"Panel\" padding 2\n    "+componentExample(st.Kind))
	}
	example := "box \"Left\" width 30 height 10 padding 2 margin 1, or height full to fill the available height"
	if st.WidthExpr != nil {
		n, err := c.tuiWholeNumber(st.WidthExpr, "width", example)
		if err != nil {
			return err
		}
		if n < 1 || n > 100 {
			return c.errorExpr(st.WidthExpr,
				fmt.Sprintf("width %d is not a percent of the available width. Width runs from 1 to 100.", n),
				"Write it like: box \"Left\" width 30 beside box \"Right\" width 70, or sidebar --right w-30")
		}
		st.Width = n
	}
	if st.HeightExpr != nil {
		n, err := c.tuiWholeNumber(st.HeightExpr, "height", example)
		if err != nil {
			return err
		}
		if st.Kind == "prompt" {
			if n < 3 || n > 12 {
				return c.errorExpr(st.HeightExpr,
					fmt.Sprintf("height %d is outside the prompt size range. A prompt is at least height 3 (text, blank line, meta) and at most height 12; it grows past its height as the text wraps.", n),
					"Write it like: prompt \"type here...\" into message h-5 accent-[#5c8aff] bg-[#171717]")
			}
		} else if st.NoBorder {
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
	if st.PaddingExpr != nil {
		n, err := c.tuiWholeNumber(st.PaddingExpr, "padding", example)
		if err != nil {
			return err
		}
		if n < 0 || n > 10 {
			return c.errorExpr(st.PaddingExpr,
				fmt.Sprintf("padding %d is outside the card spacing range. Padding runs from 0 to 10.", n),
				"Write it like: box \"Stats\" padding 2")
		}
		st.Padding = n
	}
	if st.MarginExpr != nil {
		n, err := c.tuiWholeNumber(st.MarginExpr, "margin", example)
		if err != nil {
			return err
		}
		if n < 0 || n > 10 {
			return c.errorExpr(st.MarginExpr,
				fmt.Sprintf("margin %d is outside the card spacing range. Margin runs from 0 to 10.", n),
				"Write it like: box \"Stats\" margin 1")
		}
		st.Margin = n
	}
	return nil
}

// checkComponent checks one component inside a screen, box, row,
// column, tabs, tab, modal or form: where it may sit, its value
// types, its tails, and its children. parent names the block it
// sits in and index its place in that block (theme must be
// first in the screen).
func (c *checker) checkComponent(st *parser.ComponentStatement, s *scope, parent string, index int) error {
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
	// Nesting rules, before tails and types, so the fix names
	// the block the component belongs in.
	switch {
	case parent == "tabs" && st.Kind != "tab":
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("tabs holds only tab blocks, but this is a %s component.", st.Kind),
			"Put it inside a tab, like:\ntabs\n    tab \"Home\"\n        "+componentExample(st.Kind))
	case parent == "form" && st.Kind != "input" && st.Kind != "textarea" && st.Kind != "confirm":
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("A form holds only input, textarea and confirm fields, but this is a %s component.", st.Kind),
			"Move it outside the form, or make it a field, like:\nform \"Sign up\"\n    input \"Your name\" into name\n    textarea \"About you\" into about\n    confirm \"Agree?\" into agreed")
	case st.Kind == "tab" && parent != "tabs":
		return c.errorAt(st.Line, st.Column,
			"A tab only lives inside a tabs block, so this tab would never be drawn.",
			"Put it inside tabs, like:\ntabs\n    tab \"Home\"\n        text \"Welcome\"\n    tab \"Settings\"\n        text \"Options\"")
	case st.Kind == "theme" && parent != "screen":
		return c.errorAt(st.Line, st.Column,
			"theme only lives as the first line in the screen, so this theme would never apply.",
			"Move it to the top of the screen, like:\nscreen\n    theme dark\n    title \"My Todos\"")
	case st.Kind == "theme" && index != 0:
		return c.errorAt(st.Line, st.Column,
			"theme must be the first line in the screen, and written once, so the whole screen uses it.",
			"Move it above every component and keep one theme line, like:\nscreen\n    theme dark\n    title \"My Todos\"")
	case parent == "sidebar" && st.Kind != "section" && st.Kind != "item":
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("A sidebar holds only section and item lines, but this is a %s component.", st.Kind),
			"Write the sidebar contents as sections and items, like:\nsidebar --right w-30 bg-[#111111]\n    section \"Context\"\n    item \"7,956 tokens\"\n    item \"Figma\" value \"Connected\" dot-green")
	case parent == "prompt" && st.Kind != "meta":
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("A prompt holds only one meta line, but this is a %s component.", st.Kind),
			"Put it outside the prompt, or make it the meta line, like:\nprompt \"type here...\" into message accent-[#5c8aff] bg-[#171717]\n    meta \"Build \u00b7 model \u00b7 ~/todo-tui\"")
	case parent == "card" && st.Kind != "title" && st.Kind != "content" &&
		st.Kind != "footer" && st.Kind != "text":
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("A card holds only title, content and footer lines, but this is a %s component.", st.Kind),
			"Write the card contents as title, content and footer, like:\ncard variant-dark p-2 border-rounded\n    title \"Revenue\"\n    content \"$1,240\"\n    footer \"vs last month\". For free-form children use a box instead.")
	case st.Kind == "content" && parent != "card":
		return c.errorAt(st.Line, st.Column,
			"A content line only lives inside a card, so this content would never be drawn.",
			"Put it inside a card, like:\ncard variant-dark p-2\n    title \"Revenue\"\n    content \"$1,240\"")
	case (st.Kind == "section" || st.Kind == "item") && parent != "sidebar":
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("A %s only lives inside a sidebar, so this %s would never be drawn.", st.Kind, st.Kind),
			"Put it inside a sidebar, like:\nsidebar --right w-30 bg-[#111111]\n    section \"Context\"\n    "+componentExample(st.Kind))
	case st.Kind == "meta" && parent != "prompt":
		return c.errorAt(st.Line, st.Column,
			"A meta line only lives inside a prompt, so this meta would never be drawn.",
			"Put it indented under a prompt, like:\nprompt \"type here...\" into message\n    meta \"Build \u00b7 model\"")
	case (st.Kind == "modal" || st.Kind == "toast") && parent != "screen":
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("A %s sits at the top level of the screen, not inside a %s, so the screen can show it over everything else.", st.Kind, parent),
			"Move it out to the top level of the screen, like:\nscreen\n    title \"My Todos\"\n    "+componentExample(st.Kind))
	}
	if err := c.checkComponentStyle(st); err != nil {
		return err
	}
	if err := c.checkComponentLayout(st); err != nil {
		return err
	}
	if err := c.resolveProps(st); err != nil {
		return err
	}
	switch st.Kind {
	case "theme":
		switch st.Name {
		case "dark", "light", "plain":
			return nil
		}
		fix := "Themes are dark, light and plain, like: theme dark as the first line in the screen."
		if suggestion := closestName(st.Name, []string{"dark", "light", "plain"}); suggestion != "" {
			fix = fmt.Sprintf("Did you mean theme %s? %s", suggestion, fix)
		}
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("I don't know the theme %q.", st.Name), fix)
	case "title", "text", "footer", "status", "spinner", "badge", "content", "message":
		return c.checkComponentText(st, st.Value, s,
			fmt.Sprintf("%s needs its words as text", st.Kind),
			"Write it like: "+componentExample(st.Kind))
	case "divider":
		if st.Value != nil {
			return c.errorExpr(st.Value,
				"divider takes no value of its own; it only draws a line.",
				"Write it like: divider, or divider in gray")
		}
		return nil
	case "spacer":
		if st.Value == nil {
			return nil
		}
		n, err := c.tuiWholeNumber(st.Value, "spacer", "spacer 2")
		if err != nil {
			return err
		}
		if n < 1 || n > 20 {
			return c.errorExpr(st.Value,
				fmt.Sprintf("spacer %d is outside the blank-line range. Spacer runs from 1 to 20, and spacer on its own is 1.", n),
				"Write it like: spacer 2")
		}
		return nil
	case "box", "tab", "form":
		what := map[string]string{
			"box":  "box needs its title as text",
			"tab":  "tab needs its label as text",
			"form": "form needs its title as text",
		}[st.Kind]
		if err := c.checkComponentText(st, st.Value, s, what,
			"Write it like: "+componentExample(st.Kind)); err != nil {
			return err
		}
		return c.checkComponents(st.Children, s, st.Kind)
	case "modal":
		if err := c.checkComponentText(st, st.Value, s,
			"modal needs its title as text",
			"Write it like: "+componentExample(st.Kind)); err != nil {
			return err
		}
		if err := c.checkIntoTarget(st, simple(Bool), "yes-no", s); err != nil {
			return err
		}
		return c.checkComponents(st.Children, s, "modal")
	case "toast":
		return c.checkIntoTarget(st, simple(Text), "text", s)
	case "row", "column", "tabs":
		if st.Value != nil {
			return c.errorExpr(st.Value,
				fmt.Sprintf("%s takes no value of its own; it only arranges the components under it.", st.Kind),
				"Write it like:\n"+componentExample(st.Kind))
		}
		return c.checkComponents(st.Children, s, st.Kind)
	case "list", "log":
		return c.checkListOfText(st, s,
			fmt.Sprintf("%s shows a list of text", st.Kind))
	case "choose", "checkboxes":
		if err := c.checkListOfText(st, s,
			fmt.Sprintf("%s shows a list of text to pick from", st.Kind)); err != nil {
			return err
		}
		if st.Kind == "choose" {
			return c.checkIntoTarget(st, simple(Text), "text", s)
		}
		return c.checkIntoTarget(st, listOf(simple(Text)), "list of text", s)
	case "input", "textarea", "confirm":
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
	case "sidebar":
		switch st.Side {
		case "", "left", "right":
		default:
			fix := "A sidebar sits on the left or the right, like: sidebar --right w-30 bg-[#111111] with section and item lines under it. Leave the side out for right."
			if suggestion := closestName(st.Side, []string{"left", "right"}); suggestion != "" {
				fix = fmt.Sprintf("Did you mean sidebar %s? %s", suggestion, fix)
			}
			return c.errorAt(st.SideLine, st.SideCol,
				fmt.Sprintf("I don't know the sidebar side %q.", st.Side), fix)
		}
		if len(st.Children) == 0 {
			if decl := c.declFor("sidebar"); decl == nil || len(decl.Children) == 0 {
				return c.errorAt(st.Line, st.Column,
					"This sidebar has no section or item lines, and its copied source carries none either, so it would draw an empty panel.",
					"Put section and item lines under it, like:\nsidebar --right w-30 bg-[#111111]\n    section \"Context\"\n    item \"7,956 tokens\"\nOr copy a preset with defaults: tiki add @tui/sidebar-01, then use sidebar-01.")
			}
		}
		return c.checkComponents(st.Children, s, "sidebar")
	case "card":
		if len(st.Children) == 0 {
			if decl := c.declFor("card"); decl == nil || len(decl.Children) == 0 {
				return c.errorAt(st.Line, st.Column,
					"This card has no title, content or footer lines, and its copied source carries none either, so it would draw an empty card.",
					"Put title, content and footer lines under it, like:\ncard variant-dark p-2 border-rounded\n    title \"Revenue\"\n    content \"$1,240\"\n    footer \"vs last month\"")
			}
			return nil
		}
		return c.checkCardChildren(st.Children, s, st.Line, st.Column)
	case "section", "meta":
		return c.checkComponentText(st, st.Value, s,
			fmt.Sprintf("%s needs its words as text", st.Kind),
			"Write it like: "+componentExample(st.Kind))
	case "item":
		if err := c.checkComponentText(st, st.Value, s,
			"item needs its label as text",
			"Write it like: "+componentExample(st.Kind)); err != nil {
			return err
		}
		if st.Value2 != nil {
			return c.checkComponentText(st, st.Value2, s,
				"item value needs its words as text",
				"Write it like: "+componentExample(st.Kind))
		}
		return nil
	case "prompt":
		if st.Value == nil {
			if decl := c.declFor("prompt"); decl == nil || decl.Placeholder == nil {
				return c.errorAt(st.Line, st.Column,
					"This prompt has no placeholder, and its copied source carries none either.",
					"Write the placeholder on the line, like: prompt \"Ask anything...\" into message accent-[#5c8aff]. Or copy a preset: tiki add @tui/prompt-01, then use prompt-01.")
			}
		} else if err := c.checkComponentText(st, st.Value, s,
			"prompt needs its placeholder as text",
			"Write it like: "+componentExample(st.Kind)); err != nil {
			return err
		}
		if err := c.checkIntoTarget(st, simple(Text), "text", s); err != nil {
			return err
		}
		if len(st.Children) > 1 {
			return c.errorAt(st.Children[1].Line, st.Children[1].Column,
				"A prompt holds only one meta line.",
				"Keep one meta line under the prompt, like:\nprompt \"type here...\" into message\n    meta \"Build \u00b7 model \u00b7 ~/todo-tui\"")
		}
		return c.checkComponents(st.Children, s, "prompt")
	case "chat":
		return c.checkListOfText(st, s,
			"chat shows a list of text messages")
	case "statusbar":
		if st.Value == nil && st.Value2 == nil {
			if decl := c.declFor("statusbar"); decl == nil || (decl.Left == nil && decl.Right == nil) {
				return c.errorAt(st.Line, st.Column,
					"This statusbar has no left or right side, and its copied source carries none either.",
					"Write it like: "+componentExample("statusbar"))
			}
		}
		if st.Value != nil {
			if err := c.checkComponentText(st, st.Value, s,
				"statusbar left needs its words as text",
				"Write it like: "+componentExample(st.Kind)); err != nil {
				return err
			}
		}
		if st.Value2 != nil {
			return c.checkComponentText(st, st.Value2, s,
				"statusbar right needs its words as text",
				"Write it like: "+componentExample(st.Kind))
		}
		return nil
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

// checkListOfText checks a component value that must be a list
// of text: list, log, choose and checkboxes.
func (c *checker) checkListOfText(st *parser.ComponentStatement, s *scope, what string) error {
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
			fmt.Sprintf("%s, but this is %s.", what, value.typ),
			"Give it a list of text, like: todos = [] of text above the screen, then "+componentExample(st.Kind)+". Turn other values into text first, like text from value.")
	}
	return nil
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

// checkComponentStyle checks the align, border, in <colour>
// [bold|dim|underline], bg and no border tails. A colour is a
// named colour or a hex colour (#ff8800). Only title, text,
// footer, status, spinner, badge, divider and box take a style;
// only title, text, footer, status, badge and box take align;
// only box takes border, bg and no border.
func (c *checker) checkComponentStyle(st *parser.ComponentStatement) error {
	if st.Align != "" && st.AlignLine > 0 {
		switch st.Kind {
		case "title", "text", "footer", "status", "badge", "box", "card", "message", "content":
		default:
			return c.errorAt(st.AlignLine, st.AlignCol,
				fmt.Sprintf("Only title, text, footer, status, badge, box, card, message and content take align; the %s component lines up with the components around it.", st.Kind),
				"Align the text inside it instead, like: text \"hello\" align center")
		}
		switch st.Align {
		case "left", "center", "right":
		default:
			fix := "Align is left, center or right, like: text \"hello\" align center in red bold"
			if suggestion := closestName(st.Align, []string{"left", "center", "right"}); suggestion != "" {
				fix = fmt.Sprintf("Did you mean align %s? %s", suggestion, fix)
			}
			return c.errorAt(st.AlignLine, st.AlignCol,
				fmt.Sprintf("I don't know the align %q.", st.Align), fix)
		}
	}
	if st.Border != "" && st.BorderLine > 0 {
		if st.Kind != "box" {
			return c.errorAt(st.BorderLine, st.BorderCol,
				fmt.Sprintf("Only a box (card) takes a border kind; the %s component never draws a border.", st.Kind),
				"Put it inside a bordered box instead, like:\nbox \"Panel\" border rounded\n    "+componentExample(st.Kind))
		}
		if st.NoBorder {
			return c.errorAt(st.NoBorderLine, st.NoBorderCol,
				fmt.Sprintf("This box says both border %s and no border, so it does not say whether to draw a border.", st.Border),
				"Keep one: border "+st.Border+" for a bordered card, or no border for a borderless one, like: box \"\" bg gray no border")
		}
		switch st.Border {
		case "normal", "rounded", "double", "thick":
		default:
			fix := "Border kinds are normal, rounded, double and thick, like: box \"Stats\" border rounded"
			if suggestion := closestName(st.Border, []string{"normal", "rounded", "double", "thick"}); suggestion != "" {
				fix = fmt.Sprintf("Did you mean border %s? %s", suggestion, fix)
			}
			return c.errorAt(st.BorderLine, st.BorderCol,
				fmt.Sprintf("I don't know the border kind %q.", st.Border), fix)
		}
	}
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
	if st.Accent != "" && st.AccentLine > 0 {
		if st.Kind != "prompt" && st.Kind != "chat" && st.Kind != "message" {
			return c.errorAt(st.AccentLine, st.AccentCol,
				fmt.Sprintf("Only a prompt, chat or message takes an accent colour; the %s component has no accent bar to colour.", st.Kind),
				"Colour its text with text-[#5c8aff] instead, like: text \"hello\" text-[#5c8aff] --bold. A prompt accent looks like: "+componentExample("prompt"))
		}
		if !tuiColors[st.Accent] && !isHexColor(st.Accent) {
			fix := "Colours are " + tuiColorList + ", like: prompt \"type here...\" into message accent-[#5c8aff] bg-[#171717]"
			if strings.HasPrefix(st.Accent, "#") {
				fix = "A hex colour is # followed by exactly 6 hex digits (0-9 and a-f), like: accent-[#5c8aff]"
			} else if suggestion := closestName(st.Accent, []string{"black", "red", "green", "blue", "yellow", "magenta", "cyan", "white", "gray"}); suggestion != "" {
				fix = fmt.Sprintf("Did you mean accent %s? %s", suggestion, fix)
			}
			return c.errorAt(st.AccentLine, st.AccentCol,
				fmt.Sprintf("I don't know the accent colour %q.", st.Accent), fix)
		}
	}
	if st.Dot != "" && st.DotLine > 0 {
		if st.Kind != "item" {
			return c.errorAt(st.DotLine, st.DotCol,
				fmt.Sprintf("Only a sidebar item takes a dot status colour; the %s component has no status dot.", st.Kind),
				"Write it on an item inside a sidebar, like: "+componentExample("item"))
		}
		if !tuiColors[st.Dot] && !isHexColor(st.Dot) {
			fix := "Colours are " + tuiColorList + ", like: " + componentExample("item")
			if strings.HasPrefix(st.Dot, "#") {
				fix = "A hex colour is # followed by exactly 6 hex digits (0-9 and a-f), like: dot #22cc88"
			} else if suggestion := closestName(st.Dot, []string{"black", "red", "green", "blue", "yellow", "magenta", "cyan", "white", "gray"}); suggestion != "" {
				fix = fmt.Sprintf("Did you mean dot %s? %s", suggestion, fix)
			}
			return c.errorAt(st.DotLine, st.DotCol,
				fmt.Sprintf("I don't know the dot colour %q.", st.Dot), fix)
		}
	}
	if st.Background != "" && st.BgLine > 0 {
		switch st.Kind {
		case "box", "sidebar", "prompt", "chat", "statusbar", "card", "message":
		default:
			return c.errorAt(st.BgLine, st.BgCol,
				fmt.Sprintf("Only a box, sidebar, prompt, chat, statusbar, card or message takes a bg background colour; the %s component has no panel interior to fill. Utility props style it instead, like bg-[#171717] px-2.", st.Kind),
				"Put it inside a styled box instead, like:\nbox \"Panel\" bg blue\n    "+componentExample(st.Kind))
		}
		if !tuiColors[st.Background] && !isHexColor(st.Background) {
			fix := "Colours are " + tuiColorList + ", like: box \"Left\" in cyan bg blue, sidebar --right w-30 bg-[#111111], or prompt \"type here...\" into message bg-[#171717]"
			if strings.HasPrefix(st.Background, "#") {
				fix = "A hex colour is # followed by exactly 6 hex digits (0-9 and a-f), like: box \"Panel\" bg #171717"
			} else if suggestion := closestName(st.Background, []string{"black", "red", "green", "blue", "yellow", "magenta", "cyan", "white", "gray"}); suggestion != "" {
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
	case "title", "text", "footer", "status", "spinner", "badge", "divider", "box", "card", "message", "content":
	default:
		return c.errorAt(st.StyleLine, st.StyleCol,
			fmt.Sprintf("The %s component cannot be styled with in; only title, text, footer, status, spinner, badge, divider, box, card, message and content take a style. Utility props style the rest, like text-red --bold.", st.Kind),
			"Style the text components inside it instead, like: text \"hello\" in red bold")
	}
	colour := st.Style[0]
	if !tuiColors[colour] && !isHexColor(colour) {
		if tuiStyleWords[colour] {
			return c.errorAt(st.StyleLine, st.StyleCol,
				fmt.Sprintf("in %s names a style but no colour. A style starts with a colour.", colour),
				"Write it like: text \"hello\" in red "+colour+". Colours are "+tuiColorList+".")
		}
		fix := "Colours are " + tuiColorList + ", optionally followed by bold, dim or underline, like: text \"hello\" in red bold, or text \"hello\" in #ff8800 bold"
		if strings.HasPrefix(colour, "#") {
			fix = "A hex colour is # followed by exactly 6 hex digits (0-9 and a-f), like: text \"hello\" in #ff8800 bold"
		} else if suggestion := closestName(colour, []string{"black", "red", "green", "blue", "yellow", "magenta", "cyan", "white", "gray"}); suggestion != "" {
			fix = fmt.Sprintf("Did you mean in %s? %s", suggestion, fix)
		}
		return c.errorAt(st.StyleLine, st.StyleCol,
			fmt.Sprintf("I don't know the colour %q.", colour), fix)
	}
	seen := map[string]bool{}
	for _, word := range st.Style[1:] {
		if tuiColors[word] || isHexColor(word) || strings.HasPrefix(word, "#") {
			return c.errorAt(st.StyleLine, st.StyleCol,
				fmt.Sprintf("This style names two colours, %s and %s.", colour, word),
				"Pick one colour, optionally followed by bold, dim or underline, like: text \"hello\" in #ff8800 bold")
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

// checkIntoTarget checks a component's bound variable: an
// input/textarea/confirm/choose/checkboxes into target, a modal
// when variable, or a toast variable. It must be a plain
// top-level variable of the right type, created above the
// screen, that the component fills or reads as the screen runs.
func (c *checker) checkIntoTarget(st *parser.ComponentStatement, want Type, wantName string, s *scope) error {
	example := componentExample(st.Kind)
	// How the variable is named in the line, for messages:
	// input into name, modal when show_modal, toast message.
	named := st.Kind + " into " + st.Into
	switch st.Kind {
	case "modal":
		named = "modal when " + st.Into
	case "toast":
		named = "toast " + st.Into
	}
	if st.IntoExpr != nil {
		what := fmt.Sprintf("%s into needs a plain variable name to fill, not a value worked out from something else.", st.Kind)
		switch st.Kind {
		case "modal":
			what = "modal when needs a plain yes-no variable name, not a value worked out from something else, so handlers can show and hide it."
		case "toast":
			what = "toast needs a plain text variable name, not a value worked out from something else, so a handler can set it and the screen can clear it."
		}
		return c.errorExpr(st.IntoExpr, what,
			"Create a "+wantName+" variable above the screen and name it, like: "+example)
	}
	create := "\"\""
	switch {
	case want.Kind == Bool:
		create = "no"
	case want.Kind == List:
		create = "[] of text"
	}
	sym := s.lookup(st.Into)
	if sym == nil || (sym.global && !sym.declared) {
		return c.errorAt(st.IntoLine, st.IntoColumn,
			fmt.Sprintf("%s uses the variable %q, but it is not created above the screen yet.", named, st.Into),
			"Create it above the screen block, like: "+st.Into+" = "+create+", then write: "+example)
	}
	if !sym.global {
		return c.errorAt(st.IntoLine, st.IntoColumn,
			fmt.Sprintf("%s needs a top-level variable, so handlers can read and change it.", named),
			"Create "+st.Into+" at the top level, above the screen, like: "+example)
	}
	if sym.keep {
		return c.errorAt(st.IntoLine, st.IntoColumn,
			fmt.Sprintf("%q is a keep value, so %s cannot fill or clear it as the screen runs.", st.Into, st.Kind),
			"Use an ordinary variable, created without keep above the screen, like: "+example)
	}
	if sym.typ.Kind == Unknown {
		if sym.infer != nil {
			sym.infer.suggest(want)
		}
	} else if !equalTypes(sym.typ, want) {
		verb := "fills"
		if st.Kind == "modal" || st.Kind == "toast" {
			verb = "uses"
		}
		return c.errorAt(st.IntoLine, st.IntoColumn,
			fmt.Sprintf("%s %s a %s variable, but %q is %s.", st.Kind, verb, wantName, st.Into, sym.typ),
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

// declFor returns the copied component declaration for a
// component kind, or nil.
func (c *checker) declFor(kind string) *parser.ComponentDeclStatement {
	return c.componentDecls[kind]
}

// resolveProps folds a component's utility props and its
// copied declaration defaults into the resolved fields codegen
// reads. A usage prop overrides a default of the same family;
// an old tail on the usage line (sidebar right width 30)
// overrides the default it names too, so copying a component
// in never silently restyles an old line. Built-in defaults
// give every high-level component its proper padding: sidebar
// px-2 py-1, prompt px-2, message px-2 with py-1 for
// variant-user, card px-2 py-1, statusbar px-2, chat px-2.
func (c *checker) resolveProps(st *parser.ComponentStatement) error {
	decl := c.declFor(st.Kind)
	if len(st.Props) == 0 && decl == nil {
		return nil // a plain old-tail line, already resolved
	}
	// Capture old-tail values before defaults overwrite them.
	oldWidth, oldHeight := st.Width, st.Height
	oldHeightFull := st.HeightFull && st.HeightFullLine > 0
	if st.WidthExpr == nil {
		oldWidth = 0 // resolved width is reapplied from props/defaults
	}
	if st.HeightExpr == nil {
		oldHeight = 0
	}
	oldBG, oldAccent, oldSide := st.Background, st.Accent, st.Side
	oldAlign, oldBorder, oldDot := st.Align, st.Border, st.Dot
	oldStyle := st.Style

	// Built-in defaults.
	st.Width, st.Height, st.HeightFull, st.WidthFull = 0, 0, false, false
	st.Background, st.Accent, st.Side, st.Align = "", "", "", ""
	st.Border, st.BorderColor, st.TextColor, st.Variant, st.Dot = "", "", "", "", ""
	st.Bold, st.Dim = false, false
	st.PadX, st.PadY, st.HasPadX, st.HasPadY = 0, 0, false, false
	st.MarginX, st.MarginY, st.HasMarginX, st.HasMarginY = 0, 0, false, false
	switch st.Kind {
	case "sidebar":
		st.Side = "right"
		st.PadX, st.PadY, st.HasPadX, st.HasPadY = 2, 1, true, true
		st.HeightFull = true
	case "prompt", "chat", "statusbar":
		st.PadX, st.HasPadX = 2, true
		st.PadY, st.HasPadY = 0, true
	case "message":
		st.Variant = "ai"
		st.PadX, st.HasPadX = 2, true
	case "card":
		st.Variant = "dark"
		st.PadX, st.PadY, st.HasPadX, st.HasPadY = 2, 1, true, true
	case "box":
		st.PadX, st.HasPadX = 1, true
		st.PadY, st.HasPadY = 0, true
	}

	apply := func(props []parser.Prop) {
		for _, prop := range props {
			switch prop.Family {
			case "w":
				if prop.Value == "full" {
					st.Width, st.WidthFull = 100, true
				} else {
					st.Width, st.WidthFull = prop.Num, false
				}
			case "h":
				if prop.Value == "full" {
					st.Height, st.HeightFull = 0, true
				} else {
					st.Height, st.HeightFull = prop.Num, false
				}
			case "p":
				st.PadX, st.PadY, st.HasPadX, st.HasPadY = prop.Num, prop.Num, true, true
			case "px":
				st.PadX, st.HasPadX = prop.Num, true
			case "py":
				st.PadY, st.HasPadY = prop.Num, true
			case "m":
				st.MarginX, st.MarginY, st.HasMarginX, st.HasMarginY = prop.Num, prop.Num, true, true
			case "mx":
				st.MarginX, st.HasMarginX = prop.Num, true
			case "my":
				st.MarginY, st.HasMarginY = prop.Num, true
			case "bg":
				st.Background = prop.Value
			case "text":
				st.TextColor = prop.Value
			case "border":
				st.Border = prop.Value
			case "border-color":
				st.BorderColor = prop.Value
			case "variant":
				st.Variant = prop.Value
			case "accent":
				st.Accent = prop.Value
			case "dot":
				st.Dot = prop.Value
			case "bold":
				st.Bold = true
			case "dim":
				st.Dim = true
			case "left", "right":
				if st.Kind == "sidebar" {
					st.Side = prop.Family
				} else {
					st.Align = prop.Family
				}
			case "center":
				st.Align = "center"
			}
		}
	}
	if decl != nil {
		apply(decl.Props)
	}
	// Old tails on the usage line override defaults.
	if oldWidth > 0 {
		st.Width, st.WidthFull = oldWidth, false
	}
	if oldHeight > 0 {
		st.Height, st.HeightFull = oldHeight, false
	} else if oldHeightFull {
		st.Height, st.HeightFull = 0, true
	}
	if oldBG != "" {
		st.Background = oldBG
	}
	if oldAccent != "" {
		st.Accent = oldAccent
	}
	if oldSide != "" {
		st.Side = oldSide
	}
	if oldAlign != "" {
		st.Align = oldAlign
	}
	if oldBorder != "" {
		st.Border = oldBorder
	}
	if oldDot != "" {
		st.Dot = oldDot
	}
	if len(oldStyle) > 0 && st.TextColor == "" {
		// in <colour> bold|dim on an old line.
		st.TextColor = oldStyle[0]
		for _, word := range oldStyle[1:] {
			if word == "bold" {
				st.Bold = true
			}
			if word == "dim" {
				st.Dim = true
			}
		}
	}
	apply(st.Props)

	// Message padding depends on the variant when no py/p prop
	// (usage or default) named it: the user block breathes,
	// the ai reply sits plain.
	if st.Kind == "message" && !st.HasPadY {
		if st.Variant == "user" {
			st.PadY = 1
		} else {
			st.PadY = 0
		}
		st.HasPadY = true
	}
	// Card minimal is flush when no padding prop named it.
	if st.Kind == "card" && st.Variant == "minimal" &&
		!hasPadProp(decl, st) {
		st.PadX, st.PadY = 1, 0
	}
	// Height rules the prop parser could not know.
	if st.Kind == "prompt" && st.Height > 0 && (st.Height < 3 || st.Height > 12) {
		return c.errorAt(st.Line, st.Column,
			"h-"+itoa(st.Height)+" is outside the prompt size range. A prompt is at least h-3 (text, blank line, meta) and at most h-12; it grows past its height as the text wraps.",
			"Write it like: prompt \"Ask anything...\" into message h-5 accent-[#5c8aff] bg-[#171717]")
	}
	if st.Kind == "prompt" && st.HeightFull {
		return c.errorAt(st.Line, st.Column,
			"h-full does not fit a prompt: its height is a minimum line count, not the full screen height.",
			"Write a line count instead, like: prompt \"Ask anything...\" into message h-5 accent-[#5c8aff]")
	}
	if (st.Kind == "card" || st.Kind == "box") && st.Height > 0 && st.Height < 3 &&
		(st.Border != "" || st.Variant == "dark" || st.Variant == "light") {
		return c.errorAt(st.Line, st.Column,
			"h-"+itoa(st.Height)+" is too short for a bordered "+st.Kind+": height counts every line including the border, so the smallest bordered card is h-3.",
			"Write it like: card variant-dark h-5, or card variant-minimal h-2 for a borderless card.")
	}
	return nil
}

func hasPadProp(decl *parser.ComponentDeclStatement, st *parser.ComponentStatement) bool {
	for _, props := range [][]parser.Prop{st.Props} {
		for _, prop := range props {
			if prop.Family == "p" || prop.Family == "px" || prop.Family == "py" {
				return true
			}
		}
	}
	if decl != nil {
		for _, prop := range decl.Props {
			if prop.Family == "p" || prop.Family == "px" || prop.Family == "py" {
				return true
			}
		}
	}
	return false
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	if neg {
		return "-" + string(digits)
	}
	return string(digits)
}

// checkComponentDecl checks a copied component declaration:
// top level, before the screen, with use tui in its file, and
// its default content typed like the same lines at a usage.
func (c *checker) checkComponentDecl(st *parser.ComponentDeclStatement, s *scope) error {
	if err := c.requireTopLevel(st.Line, st.Column, "A component declaration", "component "+st.Kind); err != nil {
		return err
	}
	if err := c.requireTUI(st.Line, st.Column, "component "+st.Kind); err != nil {
		return err
	}
	if c.screenSeen {
		return c.errorAt(st.Line, st.Column,
			"This component "+st.Kind+" declaration comes after the screen, so its defaults would never apply.",
			"Move it above the screen block — or keep it in components/"+st.Kind+".trx and load it with use "+st.Kind+" at the top of the program.")
	}
	switch st.Kind {
	case "sidebar":
		return c.checkComponents(st.Children, s, "sidebar")
	case "prompt":
		if st.Placeholder != nil {
			holder := &parser.ComponentStatement{Kind: "prompt", Line: st.Line, Column: st.Column}
			if err := c.checkComponentText(holder, st.Placeholder, s,
				"placeholder needs its words as text",
				"Write it like: placeholder \"Ask anything...\" indented under component prompt"); err != nil {
				return err
			}
		}
		if len(st.Children) > 1 {
			return c.errorAt(st.Children[1].Line, st.Children[1].Column,
				"A component prompt declaration holds only one meta line.",
				"Keep one meta line in components/prompt.trx, like: meta \"Build · model\"")
		}
		return c.checkComponents(st.Children, s, "prompt")
	case "card":
		return c.checkCardChildren(st.Children, s, st.Line, st.Column)
	case "statusbar":
		holder := &parser.ComponentStatement{Kind: "statusbar", Line: st.Line, Column: st.Column}
		if st.Left != nil {
			if err := c.checkComponentText(holder, st.Left, s,
				"left needs its words as text",
				"Write it like: left \"~/todo-tui\" indented under component statusbar"); err != nil {
				return err
			}
		}
		if st.Right != nil {
			return c.checkComponentText(holder, st.Right, s,
				"right needs its words as text",
				"Write it like: right \"ctrl+p commands\" indented under component statusbar")
		}
	}
	return nil
}

// checkCardChildren checks card title/content/footer lines:
// at most one title (first) and one footer (last), content
// and text between them.
func (c *checker) checkCardChildren(children []*parser.ComponentStatement, s *scope, line, column int) error {
	seenTitle, seenFooter := false, false
	for _, child := range children {
		switch child.Kind {
		case "title":
			if seenTitle {
				return c.errorAt(child.Line, child.Column,
					"This card already has a title line.",
					"Keep one title at the top of the card, then content, then footer.")
			}
			if seenFooter {
				return c.errorAt(child.Line, child.Column,
					"A card title comes before its content and footer.",
					"Order the card lines title, content, footer.")
			}
			seenTitle = true
		case "footer":
			if seenFooter {
				return c.errorAt(child.Line, child.Column,
					"This card already has a footer line.",
					"Keep one footer at the bottom of the card.")
			}
			seenFooter = true
		case "content", "text":
			if seenFooter {
				return c.errorAt(child.Line, child.Column,
					"Card content comes before the footer.",
					"Order the card lines title, content, footer.")
			}
		}
		if err := c.checkComponent(child, s, "card", 0); err != nil {
			return err
		}
	}
	return nil
}
