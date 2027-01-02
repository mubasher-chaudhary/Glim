package tui

// Third batch of components: the high-level, polished-by-default
// pieces an OpenCode-style app is built from — Sidebar (section /
// item rows with right-aligned values and status dots), Prompt
// (accent-bar input box with placeholder and a meta line), Chat
// (message list with user blocks) and Statusbar (left/right
// bottom line). Each carries its own padding, spacing and muted
// secondary text, so a screen built from them looks finished
// without hand-tuned boxes. Same rules as tui.go: raw SGR
// styling (deterministic headlessly), theme-aware defaults,
// mouse rects recorded during render.

import (
	"strings"
	"unicode/utf8"
)

// paintBG fills line to exactly width cells and paints the whole
// line with bgCodes, re-applying the background after any inner
// reset so styled text does not punch a hole in it.
func paintBG(line string, width int, bgCodes string) string {
	line = padVis(line, width)
	if bgCodes == "" {
		return line
	}
	return applySGR(strings.ReplaceAll(line, "\x1b[m", "\x1b[m\x1b["+bgCodes+"m"), bgCodes)
}

// panelBG is the default background of a high-level panel
// (sidebar, prompt, statusbar, chat user block) when the program
// wrote no bg colour: near-black on dark, near-white on light,
// nothing on plain. An explicit bg always wins, plain included.
func panelBG(ctx *renderCtx, explicit string) string {
	if explicit != "" {
		return bgCode(explicit)
	}
	switch ctx.themeName() {
	case "plain":
		return ""
	case "light":
		return bgCode("#f0f0f0")
	default:
		return bgCode("#111111")
	}
}

// accentFG is the foreground code for an accent colour word or
// hex colour, or the theme accent when none was written.
func accentFG(ctx *renderCtx, accent string) string {
	if accent != "" {
		if code := fgCode(accent); code != "" {
			return code
		}
	}
	return ctx.accentCodes()
}

// ---- sidebar ----

// SidebarEntry is one row of a Sidebar: a section heading or an
// item. Label and Value are read on every render, so they stay
// live. Value may be nil (a plain item line); Dot is a colour
// word or #hex for the status dot shown before the value, or ""
// for no dot.
type SidebarEntry struct {
	Kind  string // "section" or "item"
	Label func() string
	Value func() string
	Dot   string
	// The line's own utility props: text-<colour>, --bold,
	// --dim, --center/--left/--right.
	FG    string
	Bold  bool
	Dim   bool
	Align string
}

// SidebarSection is a bold section heading in a Sidebar.
func SidebarSection(label func() string) SidebarEntry {
	return SidebarEntry{Kind: "section", Label: label}
}

// SidebarItem is one item row in a Sidebar. With a value, the
// label sits left and the value (with its status dot, when Dot
// is a colour) is right-aligned, muted.
func SidebarItem(label, value func() string, dot string) SidebarEntry {
	return SidebarEntry{Kind: "item", Label: label, Value: value, Dot: dot}
}

// SidebarOptions carries the sidebar settings: Side is "left" or
// "right" ("" = right; it chooses which edge carries the subtle
// divider facing the content), BG a colour word or #hex (""
// = the theme panel background).
type SidebarOptions struct {
	Side string
	BG   string
	// Utility props: FG is text-<colour>, PadX/PadY the inner
	// padding (px-/py-, HasPad* says it was named; defaults
	// px-2 py-1), Variant dark|light|minimal, Border a border
	// kind wrapping the panel (replacing the divider),
	// BorderColor its colour, Bold/Dim the item text style.
	FG          string
	PadX, PadY  int
	HasPadX     bool
	HasPadY     bool
	Variant     string
	Border      string
	BorderColor string
	Bold, Dim   bool
}

type sidebarComp struct {
	opts    SidebarOptions
	side    string
	bg      string
	entries []SidebarEntry
}

func (c *sidebarComp) padX() int {
	if c.opts.HasPadX {
		return max(0, c.opts.PadX)
	}
	return 2
}

func (c *sidebarComp) padY() int {
	if c.opts.HasPadY {
		return max(0, c.opts.PadY)
	}
	return 1
}

// Sidebar is a full-height side panel with built-in padding
// (one blank line at the top, two columns each side), section
// spacing, muted item text and right-aligned values. Width and
// full height come from the SizedFull wrapper codegen adds
// (sidebar right width 30 ...).
func Sidebar(opts SidebarOptions, entries ...SidebarEntry) Component {
	side := strings.ToLower(opts.Side)
	if side != "left" {
		side = "right"
	}
	return &sidebarComp{opts: opts, side: side, bg: opts.BG, entries: entries}
}

func (c *sidebarComp) flex() bool { return false }

// contentLines renders the sidebar rows at the given content
// width (inside the padding and divider).
func (c *sidebarComp) contentLines(ctx *renderCtx, innerW int) []string {
	var lines []string
	for _, entry := range c.entries {
		label := ""
		if entry.Label != nil {
			label = entry.Label()
		}
		if entry.Kind == "section" {
			if len(lines) > 0 {
				lines = append(lines, "") // section spacing
			}
			codes := ctx.titleCodes()
			if entry.FG != "" || entry.Dim {
				codes = variantFG(ctx, c.opts.Variant, entry.FG, true, entry.Dim)
			}
			lines = append(lines, applySGR(alignLine(truncateVis(label, innerW), innerW, entry.Align), codes))
			continue
		}
		value := ""
		if entry.Value != nil {
			value = entry.Value()
		}
		if value == "" && entry.Dot == "" {
			lines = append(lines, c.entryText(ctx, entry, alignLine(truncateVis(label, innerW), innerW, entry.Align)))
			continue
		}
		// Label left, dot + value right-aligned, at least one
		// column of gap; the label truncates first.
		right := value
		rightW := visWidth(right)
		if entry.Dot != "" {
			rightW += 2 // "● "
		}
		labelW := innerW - rightW - 1
		if labelW < 0 {
			labelW = 0
		}
		left := truncateVis(label, labelW)
		gap := innerW - visWidth(left) - rightW
		if gap < 1 {
			gap = 1
		}
		line := c.entryText(ctx, entry, left) + strings.Repeat(" ", gap)
		if entry.Dot != "" {
			line += applySGR("●", fgCode(entry.Dot)) + " "
		}
		line += c.entryText(ctx, entry, truncateVis(right, max(0, innerW-visWidth(left)-gap)))
		lines = append(lines, truncateVis(line, innerW))
	}
	return lines
}

// entryText styles sidebar item text: the line's own text-
// colour/--bold/--dim when named, else the sidebar's, else
// muted.
func (c *sidebarComp) entryText(ctx *renderCtx, entry SidebarEntry, text string) string {
	fg := entry.FG
	if fg == "" {
		fg = c.opts.FG
	}
	bold := entry.Bold || c.opts.Bold
	dim := entry.Dim || c.opts.Dim
	if fg != "" || bold || c.opts.Variant == "light" {
		return applySGR(text, variantFG(ctx, c.opts.Variant, fg, bold, dim))
	}
	return ctx.dim(text)
}

func (c *sidebarComp) chromeW() int {
	if c.opts.Border != "" {
		return 2 + 2*c.padX()
	}
	return 1 + 2*c.padX() // divider + padding
}

func (c *sidebarComp) naturalHeight(width int) int {
	innerW := max(0, width-c.chromeW())
	h := len(c.contentLines(&renderCtx{}, innerW)) + 2*c.padY()
	if c.opts.Border != "" {
		h += 2
	}
	return h
}

func (c *sidebarComp) render(ctx *renderCtx, width, height int) []string {
	if width <= 0 || height == 0 {
		return nil
	}
	border := c.opts.Border
	innerW := max(0, width-c.chromeW())
	var body []string
	for i := 0; i < c.padY(); i++ {
		body = append(body, "")
	}
	body = append(body, c.contentLines(ctx, innerW)...)
	target := height
	if target > 0 && border != "" {
		target = max(0, target-2)
	}
	if target < 0 {
		for i := 0; i < c.padY(); i++ {
			body = append(body, "")
		}
		target = len(body)
	}
	body = limitLines(body, target)
	for len(body) < target {
		body = append(body, "")
	}
	bg := panelVariantBG(ctx, c.opts.Variant, c.bg)
	divider := ctx.dim("│")
	pad := strings.Repeat(" ", c.padX())
	lines := make([]string, len(body))
	for i, content := range body {
		inner := pad + padVis(content, innerW) + pad
		var line string
		switch {
		case border != "":
			line = inner
		case c.side == "left":
			line = inner + divider
		default:
			line = divider + inner
		}
		lines[i] = paintBG(line, width, bg)
		if border != "" {
			lines[i] = paintBG(inner, max(0, width-2), bg)
		}
	}
	if border != "" {
		lines = wrapBorder(ctx, lines, border, c.opts.BorderColor, width)
	}
	return limitLines(lines, height)
}

// ---- prompt ----

// PromptOptions carries the prompt settings: Accent colours the
// left bar (a colour word or #hex; "" = theme accent), BG fills
// the box ("" = theme panel background), MetaFn is the live
// meta line shown at the bottom of the box (nil = none), Height
// is the minimum total lines of the box (0 = the default 3; the
// box grows past it as the text wraps).
type PromptOptions struct {
	Accent string
	BG     string
	MetaFn func() string
	Height int
	// Utility props: FG is text-<colour> for the typed text,
	// PadX/PadY inner padding (defaults px-2 py-0), Variant
	// dark|light|minimal, Border wraps the box, Bold/Dim the
	// typed text style.
	FG          string
	PadX, PadY  int
	HasPadX     bool
	HasPadY     bool
	Variant     string
	Border      string
	BorderColor string
	Bold, Dim   bool
	// The meta line's own utility props.
	MetaFG    string
	MetaBold  bool
	MetaDim   bool
	MetaAlign string
}

// PromptComponent is the OpenCode-style input box: a left accent
// bar the full height of the box, two columns of inner padding,
// a dim placeholder that disappears as soon as text is typed,
// and an optional meta line inside the box. Enter submits
// (OnSubmit, and OnKey "enter" sees the synced value);
// shift+enter or alt+enter inserts a newline where the terminal
// reports it. Typing edits *value directly, like Input.
type PromptComponent struct {
	placeholder string
	value       *string
	accent      string
	bg          string
	opts        PromptOptions
	metaFn      func() string
	minHeight   int
	cursor      int // in runes, newlines included
	last        string
	offset      int // first visible text line when scrolled
}

// Prompt creates a prompt box bound to *value.
func Prompt(placeholder string, value *string, opts PromptOptions) *PromptComponent {
	p := &PromptComponent{
		placeholder: placeholder, value: value,
		accent: opts.Accent, bg: opts.BG, opts: opts, metaFn: opts.MetaFn,
		minHeight: opts.Height,
	}
	p.sync()
	return p
}

func (p *PromptComponent) sync() string {
	if p.value == nil {
		return ""
	}
	v := *p.value
	if v != p.last {
		p.cursor = utf8.RuneCountInString(v)
		p.last = v
	}
	p.cursor = clampInt(p.cursor, 0, utf8.RuneCountInString(v))
	return v
}

func (p *PromptComponent) set(v string) {
	if p.value != nil {
		*p.value = v
	}
	p.last = v
}

func (p *PromptComponent) flex() bool { return false }

// innerWidth is the text width inside the bar and padding.
func (p *PromptComponent) padX() int {
	if p.opts.HasPadX {
		return max(0, p.opts.PadX)
	}
	return 2
}

func (p *PromptComponent) padY() int {
	if p.opts.HasPadY {
		return max(0, p.opts.PadY)
	}
	return 0
}

func (p *PromptComponent) innerWidth(width int) int {
	borderW := 0
	if p.opts.Border != "" {
		borderW = 2
	}
	return max(1, width-1-2*p.padX()-borderW) // bar + padding
}

// textCodes colours typed text: text- colour when named,
// else the theme input colour; --bold/--dim adjust it.
func (p *PromptComponent) textCodes(ctx *renderCtx) string {
	if p.opts.FG != "" || p.opts.Bold || p.opts.Dim || p.opts.Variant == "light" {
		return variantFG(ctx, p.opts.Variant, p.opts.FG, p.opts.Bold, p.opts.Dim)
	}
	return ctx.inputCodes()
}

// textLines wraps the current text (or placeholder) for display.
func (p *PromptComponent) textLines(ctx *renderCtx, width int, focused bool) []string {
	v := p.sync()
	innerW := p.innerWidth(width)
	if v == "" {
		// Dim placeholder, gone the moment text is typed. The
		// block cursor sits before it while focused.
		lines := wrapText(p.placeholder, innerW)
		for i := range lines {
			lines[i] = ctx.dim(lines[i])
		}
		if focused && len(lines) > 0 {
			lines[0] = applySGR("█", p.textCodes(ctx)) + lines[0]
		}
		return lines
	}
	runes := []rune(v)
	display := v
	if focused {
		display = string(runes[:p.cursor]) + "█" + string(runes[p.cursor:])
	}
	lines := wrapText(display, innerW)
	for i := range lines {
		lines[i] = applySGR(lines[i], p.textCodes(ctx))
	}
	return lines
}

// totalHeight is the box height at this width: at least the
// minimum (default 3), growing with wrapped text, capped so a
// huge paste scrolls instead of eating the screen.
func (p *PromptComponent) totalHeight(width int) int {
	text := len(p.textLines(&renderCtx{}, width, false))
	need := text + 1 + 2*p.padY() // blank line under the text, plus py- padding
	if p.metaFn != nil {
		need = text + 2 + 2*p.padY() // blank line, then the meta line
	}
	if p.opts.Border != "" {
		need += 2
	}
	minH := p.minHeight
	if minH < 3 {
		minH = 3
	}
	return clampInt(max(minH, need), 3, 14)
}

func (p *PromptComponent) naturalHeight(width int) int {
	return p.totalHeight(width)
}

func (p *PromptComponent) render(ctx *renderCtx, width, height int) []string {
	if width <= 0 || height == 0 {
		return nil
	}
	focused := ctx != nil && ctx.app != nil && ctx.app.focused() == Component(p)
	total := p.totalHeight(width)
	if height > 0 && total > height {
		total = height
	}
	innerW := p.innerWidth(width)
	text := p.textLines(ctx, width, focused)
	// Text window: everything except padding, the blank line
	// and meta.
	metaH := 0
	if p.metaFn != nil {
		metaH = 1
	}
	borderH := 0
	if p.opts.Border != "" {
		borderH = 2
	}
	textWin := total - 1 - metaH - 2*p.padY() - borderH
	if textWin < 1 {
		textWin = 1
	}
	if len(text) > textWin {
		// Scroll so the last line (where typing lands) shows.
		p.offset = len(text) - textWin
		text = text[p.offset:]
	} else {
		p.offset = 0
	}
	var body []string
	for i := 0; i < p.padY(); i++ {
		body = append(body, "")
	}
	body = append(body, text...)
	for len(body) < total-metaH-p.padY()-borderH {
		body = append(body, "")
	}
	if p.metaFn != nil {
		body = append(body, p.metaLine(ctx, innerW))
	}
	for i := 0; i < p.padY(); i++ {
		body = append(body, "")
	}
	body = limitLines(body, max(0, total-borderH))
	for len(body) < total-borderH {
		body = append(body, "")
	}
	bg := panelVariantBG(ctx, p.opts.Variant, p.bg)
	barCodes := accentFG(ctx, p.accent)
	if bg != "" {
		barCodes += ";" + bg
	}
	bar := applySGR("▌", barCodes)
	pad := strings.Repeat(" ", p.padX())
	panelW := width
	if p.opts.Border != "" {
		panelW = max(0, width-2)
	}
	lines := make([]string, len(body))
	for i, content := range body {
		lines[i] = paintBG(bar+pad+padVis(content, innerW)+pad, panelW, bg)
	}
	if p.opts.Border != "" {
		lines = wrapBorder(ctx, lines, p.opts.Border, p.opts.BorderColor, width)
	}
	ctx.record(p, width, len(lines), 0, 0)
	return lines
}

// metaLine renders the meta text: the segment before the first
// " · " in the accent colour (the mode, like OpenCode's Build),
// the rest muted.
func (p *PromptComponent) metaLine(ctx *renderCtx, innerW int) string {
	meta := ""
	if p.metaFn != nil {
		meta = p.metaFn()
	}
	if p.opts.MetaFG != "" || p.opts.MetaBold {
		codes := variantFG(ctx, p.opts.Variant, p.opts.MetaFG, p.opts.MetaBold, p.opts.MetaDim)
		return alignLine(applySGR(truncateVis(meta, innerW), codes), innerW, p.opts.MetaAlign)
	}
	if head, rest, ok := strings.Cut(meta, " · "); ok {
		line := applySGR(head, accentFG(ctx, p.accent)) + ctx.dim(" · "+rest)
		return alignLine(truncateVis(line, innerW), innerW, p.opts.MetaAlign)
	}
	return alignLine(ctx.dim(truncateVis(meta, innerW)), innerW, p.opts.MetaAlign)
}

func (p *PromptComponent) insert(s string) {
	v := p.sync()
	r := []rune(v)
	ins := []rune(s)
	nr := make([]rune, 0, len(r)+len(ins))
	nr = append(nr, r[:p.cursor]...)
	nr = append(nr, ins...)
	nr = append(nr, r[p.cursor:]...)
	p.cursor += len(ins)
	p.set(string(nr))
}

// moveVertical moves the cursor one logical line up/down,
// keeping the column where the target line allows.
func (p *PromptComponent) moveVertical(delta int) {
	v := p.sync()
	r := []rune(v)
	line, lineStart := 0, 0
	for i := 0; i < p.cursor && i < len(r); i++ {
		if r[i] == '\n' {
			line++
			lineStart = i + 1
		}
	}
	col := p.cursor - lineStart
	lines := strings.Split(v, "\n")
	target := line + delta
	if target < 0 || target >= len(lines) {
		return
	}
	start := 0
	for i := 0; i < target; i++ {
		start += utf8.RuneCountInString(lines[i]) + 1
	}
	p.cursor = start + min(col, utf8.RuneCountInString(lines[target]))
}

// ---- chat ----

// ChatComponent is a scrolling message list. The convention is
// plain text prefixes, read on every render: a message starting
// "user: " renders as a dark block with an accent bar and
// padding, "ai: " renders plain with padding, and anything else
// renders plain with the same padding. Messages word-wrap to
// the width with a blank line between them. The view follows
// the bottom as messages arrive until scrolled up (arrows,
// pgup/pgdown, mouse wheel when focused or hovered).
type ChatComponent struct {
	messages func() []string
	accent   string
	bg       string // user-block background; "" = theme panel
	opts     ChatOptions
	offset   int
	follow   bool
	win      int
	width    int
}

// ChatOptions carries the chat utility props: Accent colours
// the user-block bar, BG fills the user block, FG colours the
// message text, PadX/PadY pad each message (defaults px-2
// py-0; the user block always breathes one line top and
// bottom), Variant dark|light|minimal, Border wraps the list,
// Bold/Dim style the text.
type ChatOptions struct {
	Accent      string
	BG          string
	FG          string
	PadX, PadY  int
	HasPadX     bool
	HasPadY     bool
	Variant     string
	Border      string
	BorderColor string
	Bold, Dim   bool
}

// Chat creates a message list. accent colours the user-block
// bar ("" = theme accent); bg fills the user block ("" = theme
// panel background).
func Chat(messages func() []string, accent, bg string) *ChatComponent {
	return ChatWith(messages, ChatOptions{Accent: accent, BG: bg})
}

// ChatWith is Chat with full utility-prop options.
func ChatWith(messages func() []string, opts ChatOptions) *ChatComponent {
	return &ChatComponent{messages: messages, accent: opts.Accent, bg: opts.BG, opts: opts, follow: true}
}

func (c *ChatComponent) padX() int {
	if c.opts.HasPadX {
		return max(0, c.opts.PadX)
	}
	return 2
}

func (c *ChatComponent) padY() int {
	if c.opts.HasPadY {
		return max(0, c.opts.PadY)
	}
	return 0
}

func (c *ChatComponent) data() []string {
	if c.messages == nil {
		return nil
	}
	return c.messages()
}

func (c *ChatComponent) flex() bool { return true }

// lines builds every rendered line at this width.
func (c *ChatComponent) lines(ctx *renderCtx, width int) []string {
	msgs := c.data()
	pad := strings.Repeat(" ", c.padX())
	if len(msgs) == 0 {
		return []string{pad + ctx.dim("(nothing yet)")}
	}
	bg := panelVariantBG(ctx, c.opts.Variant, c.bg)
	barCodes := accentFG(ctx, c.accent)
	if bg != "" {
		barCodes += ";" + bg
	}
	bar := applySGR("▌", barCodes)
	var out []string
	for i, msg := range msgs {
		if i > 0 {
			out = append(out, "") // spacing between messages
		}
		text := func(l string) string {
			if c.opts.FG != "" || c.opts.Bold || c.opts.Dim || c.opts.Variant == "light" {
				return applySGR(l, variantFG(ctx, c.opts.Variant, c.opts.FG, c.opts.Bold, c.opts.Dim))
			}
			return l
		}
		for i := 0; i < c.padY(); i++ {
			out = append(out, "")
		}
		switch {
		case strings.HasPrefix(msg, "user: "):
			innerW := max(1, width-1-2*c.padX())
			out = append(out, paintBG(bar+pad, width, bg))
			for _, l := range wrapText(strings.TrimPrefix(msg, "user: "), innerW) {
				out = append(out, paintBG(bar+pad+padVis(text(l), innerW)+pad, width, bg))
			}
			out = append(out, paintBG(bar+pad, width, bg))
		case strings.HasPrefix(msg, "ai: "):
			innerW := max(1, width-2*c.padX())
			for _, l := range wrapText(strings.TrimPrefix(msg, "ai: "), innerW) {
				out = append(out, pad+text(l))
			}
		default:
			innerW := max(1, width-2*c.padX())
			for _, l := range wrapText(msg, innerW) {
				out = append(out, pad+text(l))
			}
		}
		for i := 0; i < c.padY(); i++ {
			out = append(out, "")
		}
	}
	return out
}

func (c *ChatComponent) naturalHeight(width int) int {
	n := len(c.lines(&renderCtx{}, width))
	if n < 1 {
		n = 1
	}
	if n > 10 {
		n = 10
	}
	return n
}

func (c *ChatComponent) render(ctx *renderCtx, width, height int) []string {
	if width <= 0 || height == 0 {
		return nil
	}
	c.width = width
	all := c.lines(ctx, width)
	win := height
	if win > 0 {
		c.win = win
	}
	if win < 0 {
		win = max(1, min(10, len(all)))
	}
	maxOffset := max(0, len(all)-win)
	if c.follow {
		c.offset = maxOffset
	}
	c.offset = clampInt(c.offset, 0, maxOffset)
	var lines []string
	for i := 0; i < win; i++ {
		text := ""
		if c.offset+i < len(all) {
			text = all[c.offset+i]
		}
		lines = append(lines, text)
	}
	lines = limitLines(lines, height)
	if c.opts.Border != "" && height != 0 {
		inner := make([]string, len(lines))
		for i, line := range lines {
			inner[i] = truncateVis(line, max(0, width-2))
		}
		lines = limitLines(wrapBorder(ctx, inner, c.opts.Border, c.opts.BorderColor, width), height)
	}
	ctx.record(c, width, len(lines), 0, c.offset)
	return lines
}

func (c *ChatComponent) scrollBy(delta, win int) {
	if win <= 0 {
		win = 10
	}
	all := c.lines(&renderCtx{}, max(1, c.lastWidth()))
	maxOffset := max(0, len(all)-win)
	if c.follow {
		c.offset = maxOffset
	}
	c.offset = clampInt(c.offset+delta, 0, maxOffset)
	c.follow = c.offset >= maxOffset
}

// lastWidth is only for scroll maths; render stores the real
// width on the app, and chat lines wrap the same at any width
// the app last rendered. Stored on the component by render.
func (c *ChatComponent) lastWidth() int {
	if c.width > 0 {
		return c.width
	}
	return 80
}

func (c *ChatComponent) scrollToBottom() { c.follow = true }
func (c *ChatComponent) scrollToTop() {
	c.offset = 0
	c.follow = false
}

// ---- statusbar ----

// StatusbarOptions carries the statusbar utility props: BG
// fills the bar, FG colours its text, PadX/PadY pad it
// (defaults px-2 py-0), Variant dark|light|minimal, Border
// wraps it, Bold/Dim style the text (muted by default).
type StatusbarOptions struct {
	BG          string
	FG          string
	PadX, PadY  int
	HasPadX     bool
	HasPadY     bool
	Variant     string
	Border      string
	BorderColor string
	Bold, Dim   bool
}

type statusbarComp struct {
	leftFn  func() string
	rightFn func() string
	bg      string
	opts    StatusbarOptions
}

// Statusbar is a single muted line with a left and a right
// side, two columns of padding each end, on a panel background
// (bg colour word or #hex; "" = theme panel). At the top level
// of the screen it pins to the bottom row, like footer. Either
// side may be nil. Both sides are read on every render.
func Statusbar(left, right func() string, bg string) Component {
	return StatusbarWith(left, right, StatusbarOptions{BG: bg})
}

// StatusbarWith is Statusbar with full utility-prop options.
func StatusbarWith(left, right func() string, opts StatusbarOptions) Component {
	return &statusbarComp{leftFn: left, rightFn: right, bg: opts.BG, opts: opts}
}

func (c *statusbarComp) flex() bool { return false }
func (c *statusbarComp) naturalHeight(int) int {
	h := 1 + 2*c.padY()
	if c.opts.Border != "" {
		h += 2
	}
	return h
}

func (c *statusbarComp) padX() int {
	if c.opts.HasPadX {
		return max(0, c.opts.PadX)
	}
	return 2
}

func (c *statusbarComp) padY() int {
	if c.opts.HasPadY {
		return max(0, c.opts.PadY)
	}
	return 0
}

func (c *statusbarComp) render(ctx *renderCtx, width, height int) []string {
	if width <= 0 || height == 0 {
		return nil
	}
	left, right := "", ""
	if c.leftFn != nil {
		left = c.leftFn()
	}
	if c.rightFn != nil {
		right = c.rightFn()
	}
	panelW := width
	if c.opts.Border != "" {
		panelW = max(0, width-2)
	}
	innerW := max(0, panelW-2*c.padX())
	right = truncateVis(right, innerW)
	left = truncateVis(left, max(0, innerW-visWidth(right)-1))
	gap := innerW - visWidth(left) - visWidth(right)
	if gap < 0 {
		gap = 0
	}
	style := func(text string) string {
		if c.opts.FG != "" || c.opts.Bold || c.opts.Variant == "light" {
			return applySGR(text, variantFG(ctx, c.opts.Variant, c.opts.FG, c.opts.Bold, c.opts.Dim))
		}
		return ctx.dim(text)
	}
	pad := strings.Repeat(" ", c.padX())
	bg := panelVariantBG(ctx, c.opts.Variant, c.bg)
	var lines []string
	for i := 0; i < c.padY(); i++ {
		lines = append(lines, paintBG("", panelW, bg))
	}
	line := pad + style(left) + strings.Repeat(" ", gap) + style(right) + pad
	lines = append(lines, paintBG(line, panelW, bg))
	for i := 0; i < c.padY(); i++ {
		lines = append(lines, paintBG("", panelW, bg))
	}
	if c.opts.Border != "" {
		lines = wrapBorder(ctx, lines, c.opts.Border, c.opts.BorderColor, width)
	}
	return limitLines(lines, height)
}

// ---- message ----

// MessageOptions carries the message utility props. Variant
// is "user" (the dark accent-bar block, px-2 py-1 by default)
// or "ai" (plain padded text, px-2 py-0). Accent colours the
// user bar, BG fills the user block, FG colours the text,
// PadX/PadY pad it, Border wraps it, Bold/Dim/Align style it.
type MessageOptions struct {
	Variant     string
	Accent      string
	BG          string
	FG          string
	PadX, PadY  int
	HasPadX     bool
	HasPadY     bool
	Border      string
	BorderColor string
	Bold, Dim   bool
	Align       string
}

type messageComp struct {
	textFn func() string
	opts   MessageOptions
}

// Message is one chat message: variant-user renders the dark
// accent block, variant-ai plain padded text. It supersedes
// the chat list's "user: "/"ai: " line convention for single
// messages; chat stays for a scrolling list of them. The text
// is read on every render, so it stays live.
func Message(textFn func() string, opts MessageOptions) Component {
	return &messageComp{textFn: textFn, opts: opts}
}

func (c *messageComp) flex() bool { return false }

func (c *messageComp) padX() int {
	if c.opts.HasPadX {
		return max(0, c.opts.PadX)
	}
	return 2
}

func (c *messageComp) padY() int {
	if c.opts.HasPadY {
		return max(0, c.opts.PadY)
	}
	if c.opts.Variant == "user" {
		return 1
	}
	return 0
}

func (c *messageComp) lines(ctx *renderCtx, width int) []string {
	text := ""
	if c.textFn != nil {
		text = c.textFn()
	}
	pad := strings.Repeat(" ", c.padX())
	style := func(l string) string {
		if c.opts.FG != "" || c.opts.Bold || c.opts.Dim {
			return applySGR(l, variantFG(ctx, "", c.opts.FG, c.opts.Bold, c.opts.Dim))
		}
		return l
	}
	var out []string
	if c.opts.Variant == "user" {
		bg := panelVariantBG(ctx, "", c.opts.BG)
		barCodes := accentFG(ctx, c.opts.Accent)
		if bg != "" {
			barCodes += ";" + bg
		}
		bar := applySGR("▌", barCodes)
		innerW := max(1, width-1-2*c.padX())
		for i := 0; i < c.padY(); i++ {
			out = append(out, paintBG(bar+pad, width, bg))
		}
		for _, l := range wrapText(text, innerW) {
			out = append(out, paintBG(bar+pad+padVis(alignLine(style(l), innerW, c.opts.Align), innerW)+pad, width, bg))
		}
		for i := 0; i < c.padY(); i++ {
			out = append(out, paintBG(bar+pad, width, bg))
		}
		return out
	}
	innerW := max(1, width-2*c.padX())
	for i := 0; i < c.padY(); i++ {
		out = append(out, "")
	}
	for _, l := range wrapText(text, innerW) {
		out = append(out, pad+alignLine(style(l), innerW, c.opts.Align))
	}
	for i := 0; i < c.padY(); i++ {
		out = append(out, "")
	}
	return out
}

func (c *messageComp) naturalHeight(width int) int {
	h := len(c.lines(&renderCtx{}, width))
	if c.opts.Border != "" {
		h += 2
	}
	return h
}

func (c *messageComp) render(ctx *renderCtx, width, height int) []string {
	if width <= 0 || height == 0 {
		return nil
	}
	panelW := width
	if c.opts.Border != "" {
		panelW = max(0, width-2)
	}
	lines := c.lines(ctx, panelW)
	if height > 0 {
		lines = limitLines(lines, height)
	}
	if c.opts.Border != "" {
		lines = wrapBorder(ctx, lines, c.opts.Border, c.opts.BorderColor, width)
	}
	return limitLines(lines, height)
}

// ---- card ----

// CardEntry is one line of a Card: a title, content or footer
// (text lines render as content). Text is read on every
// render. Bold/Dim/FG/Align carry the line's own utility
// props (content "$1,240" --bold).
type CardEntry struct {
	Kind  string // "title", "content" or "footer"
	Text  func() string
	Bold  bool
	Dim   bool
	FG    string
	Align string
}

// CardOptions carries the card utility props. Variant is
// dark (near-black panel, bordered), light (near-white panel,
// black text, bordered) or minimal (no panel, no border,
// flush). BG/FG override the variant colours, PadX/PadY pad
// inside (defaults px-2 py-1, minimal px-1 py-0), Border
// names the border kind, Bold/Dim style the content.
type CardOptions struct {
	Variant     string
	BG          string
	FG          string
	PadX, PadY  int
	HasPadX     bool
	HasPadY     bool
	Border      string
	BorderColor string
	Bold, Dim   bool
	Align       string
}

type cardComp struct {
	opts    CardOptions
	entries []CardEntry
}

// Card is a titled panel: title, content and footer lines
// with built-in spacing (a blank line between sections),
// padding and a variant look, so a stat or info card is
// finished by default.
func Card(opts CardOptions, entries ...CardEntry) Component {
	return &cardComp{opts: opts, entries: entries}
}

func (c *cardComp) flex() bool { return false }

func (c *cardComp) variant() string {
	if c.opts.Variant == "" {
		return "dark"
	}
	return c.opts.Variant
}

func (c *cardComp) borderKind() string {
	if c.opts.Border != "" {
		return c.opts.Border
	}
	if c.variant() == "minimal" {
		return ""
	}
	return "normal"
}

func (c *cardComp) padX() int {
	if c.opts.HasPadX {
		return max(0, c.opts.PadX)
	}
	if c.variant() == "minimal" {
		return 1
	}
	return 2
}

func (c *cardComp) padY() int {
	if c.opts.HasPadY {
		return max(0, c.opts.PadY)
	}
	if c.variant() == "minimal" {
		return 0
	}
	return 1
}

// entryLines renders the card's sections at innerW, with a
// blank line between title/content and content/footer.
func (c *cardComp) entryLines(ctx *renderCtx, innerW int) (lines []string, footerAt int) {
	footerAt = -1
	prevKind := ""
	for _, entry := range c.entries {
		text := ""
		if entry.Text != nil {
			text = entry.Text()
		}
		if prevKind != "" && entry.Kind != prevKind &&
			!(prevKind == "content" && entry.Kind == "content") {
			lines = append(lines, "")
		}
		if entry.Kind == "footer" && footerAt < 0 {
			footerAt = len(lines)
		}
		for _, l := range wrapText(text, innerW) {
			lines = append(lines, c.entryText(ctx, entry, alignLine(l, innerW, firstAlign(entry.Align, c.opts.Align))))
		}
		prevKind = entry.Kind
	}
	return lines, footerAt
}

func firstAlign(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (c *cardComp) entryText(ctx *renderCtx, entry CardEntry, text string) string {
	fg := entry.FG
	if fg == "" {
		fg = c.opts.FG
	}
	bold := entry.Bold || (entry.Kind == "title")
	dim := entry.Dim || entry.Kind == "footer"
	if entry.Kind == "content" {
		bold = bold || c.opts.Bold
		dim = dim || c.opts.Dim
	}
	if fg != "" || bold || dim || c.variant() == "light" {
		return applySGR(text, variantFG(ctx, c.variant(), fg, bold, dim))
	}
	if entry.Kind == "footer" {
		return ctx.dim(text)
	}
	return text
}

func (c *cardComp) naturalHeight(width int) int {
	borderW := 0
	if c.borderKind() != "" {
		borderW = 2
	}
	innerW := max(0, width-borderW-2*c.padX())
	lines, _ := c.entryLines(&renderCtx{}, innerW)
	h := len(lines) + 2*c.padY()
	if c.borderKind() != "" {
		h += 2
	}
	return h
}

func (c *cardComp) render(ctx *renderCtx, width, height int) []string {
	if width <= 0 || height == 0 {
		return nil
	}
	border := c.borderKind()
	panelW := width
	if border != "" {
		panelW = max(0, width-2)
	}
	innerW := max(0, panelW-2*c.padX())
	body, footerAt := c.entryLines(ctx, innerW)
	target := height
	if target > 0 && border != "" {
		target = max(0, target-2)
	}
	if target < 0 {
		target = len(body) + 2*c.padY()
	}
	// Fill a fixed height: blank lines go before the footer
	// so it pins to the card's bottom, else at the end.
	need := target - 2*c.padY() - len(body)
	if need > 0 {
		blanks := make([]string, need)
		if footerAt >= 0 {
			body = append(body[:footerAt:footerAt], append(blanks, body[footerAt:]...)...)
		} else {
			body = append(body, blanks...)
		}
	}
	body = limitLines(body, max(0, target-2*c.padY()))
	bg := variantBG(ctx, c.variant(), c.opts.BG)
	if c.variant() == "dark" && c.opts.BG == "" {
		bg = bgCode("#171717")
	}
	pad := strings.Repeat(" ", c.padX())
	var lines []string
	add := func(content string) {
		lines = append(lines, paintBG(pad+padVis(content, innerW)+pad, panelW, bg))
	}
	for i := 0; i < c.padY(); i++ {
		add("")
	}
	for _, line := range body {
		add(line)
	}
	for len(lines) < target-c.padY() {
		add("")
	}
	for i := 0; i < c.padY(); i++ {
		add("")
	}
	lines = limitLines(lines, target)
	if border != "" {
		lines = wrapBorder(ctx, lines, border, c.opts.BorderColor, width)
	}
	return limitLines(lines, height)
}
