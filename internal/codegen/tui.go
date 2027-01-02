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
	case *parser.ComponentDeclStatement:
		// A copied component declaration only carries default
		// props and content for its usages.
		return true, nil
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

// declFor returns the copied declaration for a component kind.
func (g *generator) declFor(kind string) *parser.ComponentDeclStatement {
	if g.componentDecls == nil {
		return nil
	}
	return g.componentDecls[kind]
}

// declChildren is the default content for sidebar/card: the
// usage's own children when it writes any, else the copied
// declaration's. Writing your own sections replaces the
// preset's; edit the copied file to change the preset.
func (g *generator) declChildren(c *parser.ComponentStatement) []*parser.ComponentStatement {
	if len(c.Children) > 0 {
		return c.Children
	}
	if decl := g.declFor(c.Kind); decl != nil {
		return decl.Children
	}
	return nil
}

// resolved reports whether utility props or a copied
// declaration resolved this component's style fields, so
// codegen passes the full options instead of the old shape.
func (g *generator) resolved(c *parser.ComponentStatement) bool {
	return c.Utility || g.declFor(c.Kind) != nil
}

// styleOpts renders the shared utility option fields.
func styleOpts(c *parser.ComponentStatement) string {
	out := ""
	if c.HasPadX {
		out += fmt.Sprintf(", PadX: %d, HasPadX: true", c.PadX)
	}
	if c.HasPadY {
		out += fmt.Sprintf(", PadY: %d, HasPadY: true", c.PadY)
	}
	if c.TextColor != "" {
		out += fmt.Sprintf(", FG: %q", c.TextColor)
	}
	if c.Variant != "" {
		out += fmt.Sprintf(", Variant: %q", c.Variant)
	}
	if c.Border != "" {
		out += fmt.Sprintf(", Border: %q", c.Border)
	}
	if c.BorderColor != "" {
		out += fmt.Sprintf(", BorderColor: %q", c.BorderColor)
	}
	if c.Bold {
		out += ", Bold: true"
	}
	if c.Dim {
		out += ", Dim: true"
	}
	return out
}

// messageStyleOpts is styleOpts without Variant (the message
// variant is named separately in MessageOptions).
func messageStyleOpts(c *parser.ComponentStatement) string {
	saved := c.Variant
	c.Variant = ""
	out := styleOpts(c)
	c.Variant = saved
	return out
}

// wrapUtility applies the margin wrapper and the w-/h- size
// around a component whose padding/colours are handled
// inside it (sidebar, prompt, message, card, statusbar,
// chat). The size is outermost so a row allocates the whole
// slot, margin included.
func (g *generator) wrapUtility(code string, c *parser.ComponentStatement) string {
	if c.HasMarginX || c.HasMarginY {
		code = fmt.Sprintf("tui.Props(%s, tui.PropOptions{MarginX: %d, MarginY: %d})", code, c.MarginX, c.MarginY)
	}
	return g.wrapSize(code, c)
}

// wrapSize applies w-<pct>/w-full/h-<lines>/h-full. The
// prompt's h- is its minimum height, handled inside, so it
// never sizes here.
func (g *generator) wrapSize(code string, c *parser.ComponentStatement) string {
	width := c.Width
	if c.WidthFull {
		width = 100
	}
	if c.Kind == "prompt" {
		if width > 0 {
			return fmt.Sprintf("tui.Sized(%s, %d, 0)", code, width)
		}
		return code
	}
	if c.HeightFull {
		return fmt.Sprintf("tui.SizedFull(%s, %d)", code, width)
	}
	if width > 0 || c.Height > 0 {
		return fmt.Sprintf("tui.Sized(%s, %d, %d)", code, width, c.Height)
	}
	return code
}

// wrapBadge wraps a badge's remaining utility props
// (padding, margin, align, border, size); its colours and
// bold/dim already went into the badge style words.
func (g *generator) wrapBadge(code string, c *parser.ComponentStatement) string {
	if !c.Utility {
		return code
	}
	savedBG, savedFG, savedBold, savedDim := c.Background, c.TextColor, c.Bold, c.Dim
	c.Background, c.TextColor, c.Bold, c.Dim = "", "", false, false
	out := g.wrapGenericProps(code, c)
	c.Background, c.TextColor, c.Bold, c.Dim = savedBG, savedFG, savedBold, savedDim
	return out
}

// wrapGenericProps styles a component without internal
// utility options (title, text, row, list, ...) through the
// runtime Props wrapper, then sizes it. Old-tail components
// pass through untouched.
func (g *generator) wrapGenericProps(code string, c *parser.ComponentStatement) string {
	if !g.resolved(c) {
		return code
	}
	opts := "tui.PropOptions{"
	if c.HasPadX {
		opts += fmt.Sprintf("PadX: %d, HasPadX: true, ", c.PadX)
	}
	if c.HasPadY {
		opts += fmt.Sprintf("PadY: %d, HasPadY: true, ", c.PadY)
	}
	if c.HasMarginX {
		opts += fmt.Sprintf("MarginX: %d, ", c.MarginX)
	}
	if c.HasMarginY {
		opts += fmt.Sprintf("MarginY: %d, ", c.MarginY)
	}
	if c.Background != "" {
		opts += fmt.Sprintf("BG: %q, ", c.Background)
	}
	if c.TextColor != "" {
		opts += fmt.Sprintf("FG: %q, ", c.TextColor)
	}
	if c.Bold {
		opts += "Bold: true, "
	}
	if c.Dim {
		opts += "Dim: true, "
	}
	if c.Align != "" {
		opts += fmt.Sprintf("Align: %q, ", c.Align)
	}
	if c.Border != "" {
		opts += fmt.Sprintf("Border: %q, ", c.Border)
	}
	if c.BorderColor != "" {
		opts += fmt.Sprintf("BorderColor: %q, ", c.BorderColor)
	}
	if c.Variant != "" {
		opts += fmt.Sprintf("Variant: %q, ", c.Variant)
	}
	opts += "}"
	return g.wrapSize(fmt.Sprintf("tui.Props(%s, %s)", code, opts), c)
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
			return g.wrapGenericProps(styledAligned(fmt.Sprintf("%s(%s)", plain, value.code), c), c), value.prelude, nil
		}
		getter, err := g.getterCode(c, c.Value, "string", "")
		if err != nil {
			return "", nil, err
		}
		return g.wrapGenericProps(styledAligned(fmt.Sprintf("%s(%s)", live, getter), c), c), nil, nil
	case "spinner":
		value, err := g.compileExpr(c.Value)
		if err != nil {
			return "", nil, err
		}
		return g.wrapGenericProps(styledAligned(fmt.Sprintf("tui.Spinner(%s)", value.code), c), c), value.prelude, nil
	case "badge":
		style := strings.Join(c.Style, " ")
		if c.Utility {
			// bg-<colour> is the pill colour; text-<colour>
			// and --bold/--dim style it too.
			words := []string{}
			if c.Background != "" {
				words = append(words, c.Background)
			} else if c.TextColor != "" {
				words = append(words, c.TextColor)
			}
			if c.Bold {
				words = append(words, "bold")
			}
			if c.Dim {
				words = append(words, "dim")
			}
			style = strings.Join(words, " ")
		}
		if plainTextValue(c.Value) {
			value, err := g.compileExpr(c.Value)
			if err != nil {
				return "", nil, err
			}
			code := fmt.Sprintf("tui.Badge(%s, %q)", value.code, style)
			if c.Align != "" && !c.Utility {
				code = fmt.Sprintf("tui.Aligned(%s, %q)", code, c.Align)
			}
			return g.wrapBadge(code, c), value.prelude, nil
		}
		getter, err := g.getterCode(c, c.Value, "string", "")
		if err != nil {
			return "", nil, err
		}
		code := fmt.Sprintf("tui.BadgeFn(%s, %q)", getter, style)
		if c.Align != "" && !c.Utility {
			code = fmt.Sprintf("tui.Aligned(%s, %q)", code, c.Align)
		}
		return g.wrapBadge(code, c), nil, nil
	case "divider":
		style := strings.Join(c.Style, " ")
		if c.Utility && c.TextColor != "" {
			style = c.TextColor
		}
		return g.wrapGenericProps(fmt.Sprintf("tui.Divider(%q)", style), c), nil, nil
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
		if g.resolved(c) {
			opts := []string{}
			if c.HasPadX {
				opts = append(opts, fmt.Sprintf("PadX: %d, HasPadX: true", c.PadX))
			}
			if c.HasPadY {
				opts = append(opts, fmt.Sprintf("PadY: %d, HasPadY: true", c.PadY))
			}
			if c.HasMarginX || c.HasMarginY {
				opts = append(opts, fmt.Sprintf("MarginX: %d, MarginY: %d, HasMarginXY: true", c.MarginX, c.MarginY))
			}
			if c.Align != "" {
				opts = append(opts, fmt.Sprintf("Align: %q", c.Align))
			}
			if c.Border != "" {
				opts = append(opts, fmt.Sprintf("Border: %q", c.Border))
			}
			if c.BorderColor != "" {
				opts = append(opts, fmt.Sprintf("BorderColor: %q", c.BorderColor))
			}
			if c.Background != "" {
				opts = append(opts, fmt.Sprintf("BG: %q", c.Background))
			}
			if c.TextColor != "" {
				opts = append(opts, fmt.Sprintf("FG: %q", c.TextColor))
			}
			if c.Variant != "" {
				opts = append(opts, fmt.Sprintf("Variant: %q", c.Variant))
			}
			if c.Bold {
				opts = append(opts, "Bold: true")
			}
			if c.Dim {
				opts = append(opts, "Dim: true")
			}
			args := append([]string{title.code,
				"tui.BoxOptions{" + strings.Join(opts, ", ") + "}"}, children...)
			code = "tui.BoxWith(" + strings.Join(args, ", ") + ")"
			return g.wrapSize(code, c), append(title.prelude, prelude...), nil
		}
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
		return g.wrapGenericProps(fn+"("+strings.Join(children, ", ")+")", c), prelude, nil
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
		return g.wrapGenericProps(fn+"("+strings.Join(args, ", ")+")", c),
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
		return g.wrapGenericProps("tui.Modal("+strings.Join(args, ", ")+")", c),
			append(title.prelude, prelude...), nil
	case "toast":
		return g.wrapGenericProps(fmt.Sprintf("tui.Toast(&%s)", goName(c.Into)), c), nil, nil
	case "list", "log":
		getter, err := g.getterCode(c, c.Value, "[]string", "")
		if err != nil {
			return "", nil, err
		}
		fn := "tui.List"
		if c.Kind == "log" {
			fn = "tui.LogView"
		}
		return g.wrapGenericProps(fn+"("+getter+")", c), nil, nil
	case "choose", "checkboxes":
		getter, err := g.getterCode(c, c.Value, "[]string", "")
		if err != nil {
			return "", nil, err
		}
		fn := "tui.Choose"
		if c.Kind == "checkboxes" {
			fn = "tui.Checkboxes"
		}
		return g.wrapGenericProps(fmt.Sprintf("%s(%s, &%s)", fn, getter, goName(c.Into)), c), nil, nil
	case "table":
		headers := make([]string, len(c.Headers))
		for i, header := range c.Headers {
			headers[i] = strconv.Quote(header)
		}
		getter, err := g.getterCode(c, c.Value, "[][]string", "")
		if err != nil {
			return "", nil, err
		}
		return g.wrapGenericProps(fmt.Sprintf("tui.Table([]string{%s}, %s)",
			strings.Join(headers, ", "), getter), c), nil, nil
	case "progress":
		label, err := g.compileExpr(c.Value)
		if err != nil {
			return "", nil, err
		}
		getter, err := g.getterCode(c, c.Value2, "float64", "float64")
		if err != nil {
			return "", nil, err
		}
		return g.wrapGenericProps(fmt.Sprintf("tui.Progress(%s, %s)", label.code, getter), c), label.prelude, nil
	case "input", "textarea", "confirm":
		prompt, err := g.compileExpr(c.Value)
		if err != nil {
			return "", nil, err
		}
		fn := map[string]string{
			"input": "tui.Input", "textarea": "tui.Textarea",
			"confirm": "tui.Confirm",
		}[c.Kind]
		return g.wrapGenericProps(fmt.Sprintf("%s(%s, &%s)", fn, prompt.code, goName(c.Into)), c), prompt.prelude, nil
	case "sidebar":
		side := c.Side
		if side == "" {
			side = "right"
		}
		var entries []string
		for _, child := range g.declChildren(c) {
			getter, err := g.getterCode(child, child.Value, "string", "")
			if err != nil {
				return "", nil, err
			}
			entry := fmt.Sprintf("tui.SidebarEntry{Kind: %q, Label: %s", child.Kind, getter)
			if child.Value2 != nil {
				valueGetter, err := g.getterCode(child, child.Value2, "string", "")
				if err != nil {
					return "", nil, err
				}
				entry += ", Value: " + valueGetter
			}
			if child.Dot != "" {
				entry += fmt.Sprintf(", Dot: %q", child.Dot)
			}
			if child.TextColor != "" {
				entry += fmt.Sprintf(", FG: %q", child.TextColor)
			}
			if child.Bold {
				entry += ", Bold: true"
			}
			if child.Dim {
				entry += ", Dim: true"
			}
			if child.Align != "" {
				entry += fmt.Sprintf(", Align: %q", child.Align)
			}
			entry += "}"
			entries = append(entries, entry)
		}
		code := fmt.Sprintf("tui.Sidebar(tui.SidebarOptions{Side: %q, BG: %q%s}, %s)",
			side, c.Background, styleOpts(c), strings.Join(entries, ", "))
		if g.resolved(c) {
			return g.wrapUtility(code, c), nil, nil
		}
		width := c.Width
		if width == 0 {
			width = 30
		}
		return fmt.Sprintf("tui.SizedFull(%s, %d)", code, width), nil, nil
	case "prompt":
		placeholder := c.Value
		decl := g.declFor("prompt")
		if placeholder == nil && decl != nil {
			placeholder = decl.Placeholder
		}
		ph, err := g.compileExpr(placeholder)
		if err != nil {
			return "", nil, err
		}
		opts := fmt.Sprintf("tui.PromptOptions{Accent: %q, BG: %q%s", c.Accent, c.Background, styleOpts(c))
		if c.Height > 0 {
			opts += fmt.Sprintf(", Height: %d", c.Height)
		}
		var meta *parser.ComponentStatement
		for _, child := range c.Children {
			if child.Kind == "meta" {
				meta = child
			}
		}
		if meta == nil && decl != nil {
			for _, child := range decl.Children {
				if child.Kind == "meta" {
					meta = child
				}
			}
		}
		if meta != nil {
			getter, err := g.getterCode(meta, meta.Value, "string", "")
			if err != nil {
				return "", nil, err
			}
			opts += ", MetaFn: " + getter
			if meta.TextColor != "" {
				opts += fmt.Sprintf(", MetaFG: %q", meta.TextColor)
			}
			if meta.Bold {
				opts += ", MetaBold: true"
			}
			if meta.Dim {
				opts += ", MetaDim: true"
			}
			if meta.Align != "" {
				opts += fmt.Sprintf(", MetaAlign: %q", meta.Align)
			}
		}
		opts += "}"
		code := fmt.Sprintf("tui.Prompt(%s, &%s, %s)", ph.code, goName(c.Into), opts)
		if g.resolved(c) {
			return g.wrapUtility(code, c), ph.prelude, nil
		}
		return code, ph.prelude, nil
	case "chat":
		getter, err := g.getterCode(c, c.Value, "[]string", "")
		if err != nil {
			return "", nil, err
		}
		code := fmt.Sprintf("tui.ChatWith(%s, tui.ChatOptions{Accent: %q, BG: %q%s})",
			getter, c.Accent, c.Background, styleOpts(c))
		if g.resolved(c) {
			return g.wrapUtility(code, c), nil, nil
		}
		return code, nil, nil
	case "message":
		getter, err := g.getterCode(c, c.Value, "string", "")
		if err != nil {
			return "", nil, err
		}
		opts := fmt.Sprintf("tui.MessageOptions{Variant: %q, Accent: %q, BG: %q%s",
			c.Variant, c.Accent, c.Background, messageStyleOpts(c))
		if c.Align != "" {
			opts += fmt.Sprintf(", Align: %q", c.Align)
		}
		opts += "}"
		code := fmt.Sprintf("tui.Message(%s, %s)", getter, opts)
		return g.wrapUtility(code, c), nil, nil
	case "card":
		var entries []string
		for _, child := range g.declChildren(c) {
			kind := child.Kind
			if kind == "text" {
				kind = "content"
			}
			getter, err := g.getterCode(child, child.Value, "string", "")
			if err != nil {
				return "", nil, err
			}
			entry := fmt.Sprintf("tui.CardEntry{Kind: %q, Text: %s", kind, getter)
			if child.Bold {
				entry += ", Bold: true"
			}
			if child.Dim {
				entry += ", Dim: true"
			}
			if child.TextColor != "" {
				entry += fmt.Sprintf(", FG: %q", child.TextColor)
			}
			if child.Align != "" {
				entry += fmt.Sprintf(", Align: %q", child.Align)
			}
			entry += "}"
			entries = append(entries, entry)
		}
		opts := fmt.Sprintf("tui.CardOptions{BG: %q%s", c.Background, styleOpts(c))
		if c.Align != "" {
			opts += fmt.Sprintf(", Align: %q", c.Align)
		}
		opts += "}"
		code := fmt.Sprintf("tui.Card(%s, %s)", opts, strings.Join(entries, ", "))
		return g.wrapUtility(code, c), nil, nil
	case "statusbar":
		decl := g.declFor("statusbar")
		leftExpr, rightExpr := c.Value, c.Value2
		if leftExpr == nil && decl != nil {
			leftExpr = decl.Left
		}
		if rightExpr == nil && decl != nil {
			rightExpr = decl.Right
		}
		left, right := "nil", "nil"
		if leftExpr != nil {
			getter, err := g.getterCode(c, leftExpr, "string", "")
			if err != nil {
				return "", nil, err
			}
			left = getter
		}
		if rightExpr != nil {
			getter, err := g.getterCode(c, rightExpr, "string", "")
			if err != nil {
				return "", nil, err
			}
			right = getter
		}
		code := fmt.Sprintf("tui.StatusbarWith(%s, %s, tui.StatusbarOptions{BG: %q%s})",
			left, right, c.Background, styleOpts(c))
		if g.resolved(c) {
			return g.wrapUtility(code, c), nil, nil
		}
		return code, nil, nil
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
