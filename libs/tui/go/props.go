package tui

// Utility-prop runtime support: the generic Props wrapper the
// generated code puts around a component when its utility
// props (px-3, bg-[#171717], text-red, --bold, border-rounded,
// mx-2) are not handled inside the component itself. The
// high-level components (sidebar, prompt, message, card,
// statusbar, chat) take their padding, colours and variant
// through their own options so the styling lands inside the
// panel; everything else is styled by this wrapper, and margin
// always lives here (outside the panel).
//
// Rendering stays raw SGR and deterministic headlessly, like
// the rest of the library.

import "strings"

// PropOptions carries resolved utility props for Props.
// PadX/PadY are padding inside the background (columns/lines),
// MarginX/MarginY blank space outside it. HasPadX/HasPadY say
// the padding was named (0 is a real value). BG and FG are
// colour words or #hex. Align is left|center|right. Border is
// normal|rounded|double|thick with an optional BorderColor.
// Variant is dark|light|minimal and only supplies defaults
// BG/FG/Border did not name.
type PropOptions struct {
	PadX, PadY       int
	HasPadX, HasPadY bool
	MarginX, MarginY int
	BG, FG           string
	Bold, Dim        bool
	Align            string
	Border           string
	BorderColor      string
	Variant          string
}

type propsComp struct {
	child Component
	opts  PropOptions
}

// Props wraps child with utility-prop styling. With no
// styling at all it returns the child unchanged.
func Props(child Component, opts PropOptions) Component {
	if child == nil {
		return child
	}
	if opts.PadX == 0 && opts.PadY == 0 && opts.MarginX == 0 && opts.MarginY == 0 &&
		opts.BG == "" && opts.FG == "" && !opts.Bold && !opts.Dim &&
		opts.Align == "" && opts.Border == "" && opts.Variant == "" {
		return child
	}
	return &propsComp{child: child, opts: opts}
}

func (c *propsComp) flex() bool { return c.child != nil && c.child.flex() }

func (c *propsComp) chromeW() int {
	w := 2*c.opts.MarginX + 2*c.opts.PadX
	if c.borderKind() != "" {
		w += 2
	}
	return w
}

func (c *propsComp) chromeH() int {
	h := 2*c.opts.MarginY + 2*c.opts.PadY
	if c.borderKind() != "" {
		h += 2
	}
	return h
}

// borderKind is the border to draw: the named border, or the
// variant default (dark/light cards are bordered, minimal is
// not) when a variant was named and no border was.
func (c *propsComp) borderKind() string {
	if c.opts.Border != "" {
		return c.opts.Border
	}
	if c.opts.Variant == "dark" || c.opts.Variant == "light" {
		return "normal"
	}
	return ""
}

func (c *propsComp) naturalHeight(width int) int {
	if c.child == nil {
		return 0
	}
	return c.child.naturalHeight(max(0, width-c.chromeW())) + c.chromeH()
}

func (c *propsComp) render(ctx *renderCtx, width, height int) []string {
	if c.child == nil || width <= 0 || height == 0 {
		return nil
	}
	border := c.borderKind()
	borderW := 0
	if border != "" {
		borderW = 1
	}
	innerW := max(0, width-c.chromeW())
	innerH := height
	if height > 0 {
		innerH = max(0, height-c.chromeH())
	}
	dx := c.opts.MarginX + borderW + c.opts.PadX
	dy := c.opts.MarginY + borderW + c.opts.PadY
	body := c.child.render(ctx.at(dx, dy), innerW, innerH)
	if height > 0 {
		body = limitLines(body, innerH)
		// A fixed height fills with background, like a panel.
		if c.opts.BG != "" || c.opts.Variant != "" || border != "" {
			for len(body) < innerH {
				body = append(body, "")
			}
		}
	}

	bg := variantBG(ctx, c.opts.Variant, c.opts.BG)
	fg := variantFG(ctx, c.opts.Variant, c.opts.FG, c.opts.Bold, c.opts.Dim)
	pad := strings.Repeat(" ", c.opts.PadX)
	panelW := max(0, width-2*c.opts.MarginX)
	contentW := max(0, panelW-2*borderW)
	var panel []string
	add := func(content string) {
		line := pad + alignLine(content, innerW, c.opts.Align) + pad
		line = padVis(line, contentW)
		if fg != "" && strings.TrimSpace(stripANSI(line)) != "" {
			line = applySGR(strings.ReplaceAll(line, "\x1b[m", "\x1b[m\x1b["+fg+"m"), fg)
		}
		if border != "" {
			_, _, _, side, _, _, _ := borderChars(border)
			codes := borderColorCodes(ctx, c.opts.BorderColor)
			line = applySGR(side, codes) + paintBG(line, contentW, bg) + applySGR(side, codes)
		} else {
			line = paintBG(line, panelW, bg)
		}
		panel = append(panel, line)
	}
	if border != "" {
		panel = append(panel, borderTopLine(ctx, border, c.opts.BorderColor, panelW, ""))
	}
	for i := 0; i < c.opts.PadY; i++ {
		add("")
	}
	for _, line := range body {
		add(line)
	}
	for i := 0; i < c.opts.PadY; i++ {
		add("")
	}
	if border != "" {
		panel = append(panel, borderBottomLine(ctx, border, c.opts.BorderColor, panelW))
	}

	// Margin: blank space outside the panel, inside the slot.
	var lines []string
	for i := 0; i < c.opts.MarginY; i++ {
		lines = append(lines, "")
	}
	prefix := strings.Repeat(" ", c.opts.MarginX)
	for _, line := range panel {
		lines = append(lines, prefix+line)
	}
	for i := 0; i < c.opts.MarginY; i++ {
		lines = append(lines, "")
	}
	return limitLines(lines, height)
}

// variantBG is the background for a variant: an explicit BG
// always wins; dark is the near-black panel, light near-white,
// minimal and plain nothing. No variant keeps the theme panel
// behaviour of panelBG when explicit is set, else nothing —
// the generic wrapper only paints what was asked for, except
// a named variant, which is a panel look by definition.
func variantBG(ctx *renderCtx, variant, explicit string) string {
	if explicit != "" {
		return bgCode(explicit)
	}
	switch variant {
	case "dark":
		return bgCode("#171717")
	case "light":
		return bgCode("#f0f0f0")
	}
	return ""
}

// panelVariantBG is variantBG for the high-level panels,
// whose no-variant default is the theme panel background.
func panelVariantBG(ctx *renderCtx, variant, explicit string) string {
	if explicit != "" {
		return bgCode(explicit)
	}
	switch variant {
	case "dark":
		return bgCode("#111111")
	case "light":
		return bgCode("#f0f0f0")
	case "minimal":
		return ""
	}
	return panelBG(ctx, "")
}

// variantFG is the foreground codes for a variant plus an
// explicit text colour and --bold/--dim. An explicit colour
// wins; light variant text is black so it reads on its
// near-white panel.
func variantFG(ctx *renderCtx, variant, explicit string, bold, dim bool) string {
	var codes []string
	if explicit != "" {
		if code := fgCode(explicit); code != "" {
			codes = append(codes, code)
		}
	} else if variant == "light" {
		codes = append(codes, "30")
	}
	if bold {
		codes = append(codes, "1")
	}
	if dim {
		codes = append(codes, ctx.dimCodes())
	}
	// Drop empty codes (plain theme dim).
	var kept []string
	for _, code := range codes {
		if code != "" {
			kept = append(kept, code)
		}
	}
	return strings.Join(kept, ";")
}

func borderColorCodes(ctx *renderCtx, colour string) string {
	if colour != "" {
		if code := fgCode(colour); code != "" {
			return code
		}
	}
	return ctx.borderCodes()
}

func borderTopLine(ctx *renderCtx, kind, colour string, width int, title string) string {
	if width <= 0 {
		return ""
	}
	tl, top, tr, _, _, _, _ := borderChars(kind)
	line := tl
	if title != "" {
		line += top + " " + truncateVis(title, max(0, width-5)) + " "
	}
	line += strings.Repeat(top, max(0, width-visWidth(line)-1)) + tr
	return applySGR(truncateVis(line, width), borderColorCodes(ctx, colour))
}

func borderBottomLine(ctx *renderCtx, kind, colour string, width int) string {
	if width <= 0 {
		return ""
	}
	_, _, _, _, bl, bottom, br := borderChars(kind)
	line := bl + strings.Repeat(bottom, max(0, width-2)) + br
	return applySGR(truncateVis(line, width), borderColorCodes(ctx, colour))
}

// wrapBorder draws a border around already-rendered panel
// lines (each panelW-2 wide), for the high-level components
// whose border prop wraps the whole panel.
func wrapBorder(ctx *renderCtx, lines []string, kind, colour string, width int) []string {
	if kind == "" || width < 2 {
		return lines
	}
	_, _, _, side, _, _, _ := borderChars(kind)
	codes := borderColorCodes(ctx, colour)
	out := []string{borderTopLine(ctx, kind, colour, width, "")}
	for _, line := range lines {
		out = append(out, applySGR(side, codes)+padVis(line, width-2)+applySGR(side, codes))
	}
	out = append(out, borderBottomLine(ctx, kind, colour, width))
	return out
}
