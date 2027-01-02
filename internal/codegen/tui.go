// TUI code generation (the tui Official Library). The runtime
// lives in the library's Go package (libs/tui/go): the screen,
// components, keyboard handling and redraw. What is generated
// here is only what touches the program's own values:
//
//	app := tui.NewApp("Todo")
//	app.Add(tui.Title("My Todos"), tui.List(func() []string { return todos }), tui.Input("Add a todo", &new_todo), tui.Footer("enter add - q quit"))
//	app.OnKey("enter", func() { todos = append(todos, new_todo) })
//	err := app.Run()
//	...
//
// State is plain top-level variables captured by the closures,
// exactly like web route handlers capture them. Live components
// read through getter closures so the screen always shows the
// current value: title, text, footer, status and badge (unless
// their words are plain text written in the code, which never
// changes), and list, choose, checkboxes, log, table and
// progress. Input, textarea, confirm, choose and checkboxes
// fill their variable through a pointer as the person types,
// answers or picks; modal and toast read theirs through a
// pointer. When the checker marked a handler or a getter as
// touching shared values, it holds _tricksMu, the same mutex
// background and together blocks use, so background updates
// cannot race the screen. Spinner text, a box/tab/modal/form
// title, and an input prompt are worked out once when the
// screen is built.
package codegen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

// useTUI records that the program uses the official tui
// library, so its package is imported.
func (g *generator) useTUI() {
	g.needsTUI = true
}

// tuiStatement generates the TUI statements. It reports false
// for statements the other phases own.
func (g *generator) tuiStatement(b *strings.Builder, stmt parser.Statement, level int) (bool, error) {
	switch s := stmt.(type) {
	case *parser.ScreenStatement:
		return true, g.screenStatement(b, s, level)
	case *parser.HandlerStatement:
		return true, g.handlerStatement(b, s, level)
	case *parser.StartScreenStatement:
		return true, g.startScreenStatement(b, s, level)
	case *parser.ComponentStatement:
		return true, fmt.Errorf("tricks bug: component outside a screen reached codegen")
	}
	return false, nil
}

// screenStatement builds the app and registers its components
// in written order.
func (g *generator) screenStatement(b *strings.Builder, s *parser.ScreenStatement, level int) error {
	g.useTUI()
	// Building the screen works out its text values; when they
	// touch shared state the build holds the mutex, like a
	// main statement that touches shared values. The getter
	// closures registered here lock for themselves when the
	// screen later calls them.
	lock := g.info.StatementShared[s] && !g.lockHeld
	if lock {
		g.needsSync = true
		g.line(b, level, "_tricksMu.Lock()")
		g.lockHeld = true
		defer func() { g.lockHeld = false }()
	}
	g.line(b, level, fmt.Sprintf("app := tui.NewApp(%q)", s.Name))
	components := s.Components
	if len(components) > 0 && components[0].Kind == "theme" {
		// theme dark|light|plain is the first line in the
		// screen (the checker enforces it); it sets the app
		// theme rather than drawing a component.
		g.line(b, level, fmt.Sprintf("app.Theme(%q)", components[0].Name))
		components = components[1:]
	}
	var codes []string
	for _, component := range components {
		code, prelude, err := g.componentCode(component)
		if err != nil {
			return err
		}
		g.emitPrelude(b, level, prelude)
		codes = append(codes, code)
	}
	g.line(b, level, "app.Add("+strings.Join(codes, ", ")+")")
	if lock {
		g.line(b, level, "_tricksMu.Unlock()")
	}
	return nil
}

// plainTextValue reports whether an expression is plain text
// written in the code, with no [value] inside it. Plain words
// never change, so a live text component holding them uses the
// plain constructor; anything else reads through a getter.
func plainTextValue(expr parser.Expression) bool {
	lit, ok := expr.(*parser.StringLiteral)
	if !ok {
		return false
	}
	for _, part := range lit.Parts {
		if part.Value != nil {
			return false
		}
	}
	return true
}

// styledAligned wraps a component code in its in <style> and
// align tails, in that order: tui.Aligned(tui.Styled(child,
// "red bold"), "center"). The style string is as written,
// named or hex: "red bold", "#ff8800 bold".
func styledAligned(code string, c *parser.ComponentStatement) string {
	if len(c.Style) > 0 {
		code = fmt.Sprintf("tui.Styled(%s, %q)", code, strings.Join(c.Style, " "))
	}
	if c.Align != "" {
		code = fmt.Sprintf("tui.Aligned(%s, %q)", code, c.Align)
	}
	return code
}

// componentCode generates one component value, plus any prelude
// lines its expressions need before the app.Add line. Getter
// components (live text, badge, list, choose, checkboxes, log,
// table, progress) compile their value inside the getter
// closure instead, so it is read fresh on every redraw.
func (g *generator) componentCode(c *parser.ComponentStatement) (string, []string, error) {
	switch c.Kind {
	case "title", "text", "footer", "status":
		plain := map[string]string{
			"title": "tui.Title", "text": "tui.Text",
			"footer": "tui.Footer", "status": "tui.StatusBar",
		}[c.Kind]
		live := map[string]string{
			"title": "tui.TitleFn", "text": "tui.TextFn",
			"footer": "tui.FooterFn", "status": "tui.StatusFn",
		}[c.Kind]
		if plainTextValue(c.Value) {
			value, err := g.compileExpr(c.Value)
			if err != nil {
				return "", nil, err
			}
			return styledAligned(fmt.Sprintf("%s(%s)", plain, value.code), c), value.prelude, nil
		}
		getter, err := g.getterCode(c, c.Value, "string", "")
		if err != nil {
			return "", nil, err
		}
		return styledAligned(fmt.Sprintf("%s(%s)", live, getter), c), nil, nil
	case "spinner":
		value, err := g.compileExpr(c.Value)
		if err != nil {
			return "", nil, err
		}
		return styledAligned(fmt.Sprintf("tui.Spinner(%s)", value.code), c), value.prelude, nil
	case "badge":
		style := strings.Join(c.Style, " ")
		if plainTextValue(c.Value) {
			value, err := g.compileExpr(c.Value)
			if err != nil {
				return "", nil, err
			}
			code := fmt.Sprintf("tui.Badge(%s, %q)", value.code, style)
			if c.Align != "" {
				code = fmt.Sprintf("tui.Aligned(%s, %q)", code, c.Align)
			}
			return code, value.prelude, nil
		}
		getter, err := g.getterCode(c, c.Value, "string", "")
		if err != nil {
			return "", nil, err
		}
		code := fmt.Sprintf("tui.BadgeFn(%s, %q)", getter, style)
		if c.Align != "" {
			code = fmt.Sprintf("tui.Aligned(%s, %q)", code, c.Align)
		}
		return code, nil, nil
	case "divider":
		return fmt.Sprintf("tui.Divider(%q)", strings.Join(c.Style, " ")), nil, nil
	case "spacer":
		lines := 1
		if c.Value != nil {
			// The checker validated a plain whole number 1-20.
			if lit, ok := c.Value.(*parser.NumberLiteral); ok {
				if n, err := strconv.Atoi(lit.Literal); err == nil {
					lines = n
				}
			}
		}
		return fmt.Sprintf("tui.Spacer(%d)", lines), nil, nil
	case "box":
		title, err := g.compileExpr(c.Value)
		if err != nil {
			return "", nil, err
		}
		children, prelude, err := g.childrenCode(c.Children)
		if err != nil {
			return "", nil, err
		}
		var code string
		if c.PaddingExpr != nil || c.MarginExpr != nil || c.Align != "" || c.Border != "" {
			// BoxWith carries the new tails. Padding is
			// always written out: the card's usual one-space
			// padding when no padding tail was written (0 for
			// a borderless card, which pads nothing), so an
			// explicit padding 0 still means no padding.
			padding := c.Padding
			if c.PaddingExpr == nil && !c.NoBorder {
				padding = 1
			}
			opts := []string{fmt.Sprintf("Padding: %d", padding)}
			if c.MarginExpr != nil {
				opts = append(opts, fmt.Sprintf("Margin: %d", c.Margin))
			}
			if c.Align != "" {
				opts = append(opts, fmt.Sprintf("Align: %q", c.Align))
			}
			if c.Border != "" {
				opts = append(opts, fmt.Sprintf("Border: %q", c.Border))
			}
			if len(c.Style) > 0 {
				opts = append(opts, fmt.Sprintf("Style: %q", strings.Join(c.Style, " ")))
			}
			if c.Background != "" {
				opts = append(opts, fmt.Sprintf("BG: %q", c.Background))
			}
			if c.NoBorder {
				opts = append(opts, "NoBorder: true")
			}
			args := append([]string{title.code,
				"tui.BoxOptions{" + strings.Join(opts, ", ") + "}"}, children...)
			code = "tui.BoxWith(" + strings.Join(args, ", ") + ")"
		} else if c.NoBorder {
			args := append([]string{strconv.Quote(c.Background)}, children...)
			code = "tui.BoxNoBorder(" + strings.Join(args, ", ") + ")"
		} else if len(c.Style) > 0 || c.Background != "" {
			args := append([]string{title.code,
				strconv.Quote(strings.Join(c.Style, " ")),
				strconv.Quote(c.Background)}, children...)
			code = "tui.BoxStyled(" + strings.Join(args, ", ") + ")"
		} else {
			args := append([]string{title.code}, children...)
			code = "tui.Box(" + strings.Join(args, ", ") + ")"
		}
		if c.HeightFull {
			code = fmt.Sprintf("tui.SizedFull(%s, %d)", code, c.Width)
		} else if c.Width > 0 || c.Height > 0 {
			code = fmt.Sprintf("tui.Sized(%s, %d, %d)", code, c.Width, c.Height)
		}
		return code, append(title.prelude, prelude...), nil
	case "row", "column", "tabs":
		children, prelude, err := g.childrenCode(c.Children)
		if err != nil {
			return "", nil, err
		}
		fn := map[string]string{
			"row": "tui.Row", "column": "tui.Column", "tabs": "tui.Tabs",
		}[c.Kind]
		return fn + "(" + strings.Join(children, ", ") + ")", prelude, nil
	case "tab", "form":
		title, err := g.compileExpr(c.Value)
		if err != nil {
			return "", nil, err
		}
		children, prelude, err := g.childrenCode(c.Children)
		if err != nil {
			return "", nil, err
		}
		fn := "tui.Tab"
		if c.Kind == "form" {
			fn = "tui.Form"
		}
		args := append([]string{title.code}, children...)
		return fn + "(" + strings.Join(args, ", ") + ")",
			append(title.prelude, prelude...), nil
	case "modal":
		title, err := g.compileExpr(c.Value)
		if err != nil {
			return "", nil, err
		}
		children, prelude, err := g.childrenCode(c.Children)
		if err != nil {
			return "", nil, err
		}
		args := append([]string{title.code, "&" + goName(c.Into)}, children...)
		return "tui.Modal(" + strings.Join(args, ", ") + ")",
			append(title.prelude, prelude...), nil
	case "toast":
		return fmt.Sprintf("tui.Toast(&%s)", goName(c.Into)), nil, nil
	case "list", "log":
		getter, err := g.getterCode(c, c.Value, "[]string", "")
		if err != nil {
			return "", nil, err
		}
		fn := "tui.List"
		if c.Kind == "log" {
			fn = "tui.LogView"
		}
		return fn + "(" + getter + ")", nil, nil
	case "choose", "checkboxes":
		getter, err := g.getterCode(c, c.Value, "[]string", "")
		if err != nil {
			return "", nil, err
		}
		fn := "tui.Choose"
		if c.Kind == "checkboxes" {
			fn = "tui.Checkboxes"
		}
		return fmt.Sprintf("%s(%s, &%s)", fn, getter, goName(c.Into)), nil, nil
	case "table":
		headers := make([]string, len(c.Headers))
		for i, header := range c.Headers {
			headers[i] = strconv.Quote(header)
		}
		getter, err := g.getterCode(c, c.Value, "[][]string", "")
		if err != nil {
			return "", nil, err
		}
		return fmt.Sprintf("tui.Table([]string{%s}, %s)",
			strings.Join(headers, ", "), getter), nil, nil
	case "progress":
		label, err := g.compileExpr(c.Value)
		if err != nil {
			return "", nil, err
		}
		getter, err := g.getterCode(c, c.Value2, "float64", "float64")
		if err != nil {
			return "", nil, err
		}
		return fmt.Sprintf("tui.Progress(%s, %s)", label.code, getter), label.prelude, nil
	case "input", "textarea", "confirm":
		prompt, err := g.compileExpr(c.Value)
		if err != nil {
			return "", nil, err
		}
		fn := map[string]string{
			"input": "tui.Input", "textarea": "tui.Textarea",
			"confirm": "tui.Confirm",
		}[c.Kind]
		return fmt.Sprintf("%s(%s, &%s)", fn, prompt.code, goName(c.Into)), prompt.prelude, nil
	}
	return "", nil, fmt.Errorf("tricks bug: unknown component %q reached codegen", c.Kind)
}

func (g *generator) childrenCode(children []*parser.ComponentStatement) ([]string, []string, error) {
	var codes []string
	var prelude []string
	for _, child := range children {
		code, childPrelude, err := g.componentCode(child)
		if err != nil {
			return nil, nil, err
		}
		prelude = append(prelude, childPrelude...)
		codes = append(codes, code)
	}
	return codes, prelude, nil
}

// getterCode generates a live component getter closure. A
// getter the checker marked shared locks _tricksMu while it
// reads, so a background update cannot race the redraw. A
// runtime failure inside a getter (a missing map key, say)
// stops that read with a plain-words message instead of
// killing the screen; fallible calls must already be handled
// with try or or else by the checker, like in main.
func (g *generator) getterCode(c *parser.ComponentStatement, expr parser.Expression, goType, convertTo string) (string, error) {
	zero := "nil"
	switch goType {
	case "float64":
		zero = "0"
	case "string":
		zero = `""`
	}
	g.pushContext(errContext{kind: ctxTUIHandler, returnCode: zero})
	value, err := g.compileExpr(expr)
	g.popContext()
	if err != nil {
		return "", err
	}
	code := value.code
	if convertTo != "" {
		code = fmt.Sprintf("%s(%s)", convertTo, code)
	}
	lock := g.info.StatementShared[c]
	if len(value.prelude) == 0 && !lock {
		return fmt.Sprintf("func() %s { return %s }", goType, code), nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "func() %s {\n", goType)
	if lock {
		g.needsSync = true
		b.WriteString("\t_tricksMu.Lock()\n")
		b.WriteString("\tdefer _tricksMu.Unlock()\n")
	}
	for _, line := range value.prelude {
		if line != "" {
			b.WriteString("\t" + line + "\n")
		}
	}
	fmt.Fprintf(&b, "\treturn %s\n}", code)
	return b.String(), nil
}

// handlerStatement registers one event handler closure. The
// body is ordinary Tricks statements capturing the top-level
// variables; a handler the checker marked shared holds the
// mutex for its whole body, like a route handler.
func (g *generator) handlerStatement(b *strings.Builder, s *parser.HandlerStatement, level int) error {
	g.useTUI()
	var register string
	switch s.Event {
	case "key":
		register = fmt.Sprintf("app.OnKey(%q, func() {", s.Key)
	case "select":
		// Tricks lists are 1-based; the runtime reports a
		// zero-based index, so shift it before the handler body.
		register = fmt.Sprintf("app.OnSelect(func(%s int, %s string) {\n\t\t%s++",
			goName(s.Inputs[0].Name), goName(s.Inputs[1].Name), goName(s.Inputs[0].Name))
	case "submit":
		register = fmt.Sprintf("app.OnSubmit(func(%s string) {",
			goName(s.Inputs[0].Name))
	default:
		return fmt.Errorf("tricks bug: unknown handler event %q reached codegen", s.Event)
	}
	g.line(b, level, register)
	bodyLevel := level + 1
	lock := g.info.StatementShared[s]
	savedLockHeld := g.lockHeld
	if lock {
		g.needsSync = true
		g.line(b, bodyLevel, "_tricksMu.Lock()")
		g.line(b, bodyLevel, "defer _tricksMu.Unlock()")
		g.lockHeld = true
	}
	g.pushContext(errContext{kind: ctxTUIHandler})
	err := g.statements(b, s.Body, bodyLevel)
	g.popContext()
	g.lockHeld = savedLockHeld
	if err != nil {
		return err
	}
	// Unused handler inputs need no silencing: Go allows
	// unused function parameters.
	g.line(b, level, "})")
	return nil
}

// startScreenStatement generates start screen: the library
// draws the screen and waits for keys. A failure to start (no
// terminal, say) stops the program with a plain-words message
// and a nonzero exit, mirroring serve folder's error handling;
// the web start does the same inside web.App.Start.
func (g *generator) startScreenStatement(b *strings.Builder, s *parser.StartScreenStatement, level int) error {
	g.useTUI()
	g.needsFmt = true
	g.needsOs = true
	errVar := g.errTemp()
	g.line(b, level, fmt.Sprintf("if %s := app.Run(); %s != nil {", errVar, errVar))
	g.line(b, level+1, fmt.Sprintf("fmt.Fprintf(os.Stderr, \"Oops — %%s.\\nFix: run this program in a real terminal, like Windows Terminal or a terminal app, then try again.\\n\", %s)", errVar))
	g.line(b, level+1, "os.Exit(1)")
	g.line(b, level, "}")
	return nil
}
