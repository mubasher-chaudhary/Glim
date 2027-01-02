// Package tui is the Go runtime behind the official Tricks "tui"
// library. Generated Tricks code calls exactly the exported surface
// in this file; Bubble Tea v2 (charm.land/bubbletea/v2) and Lip
// Gloss v2 (charm.land/lipgloss/v2) are implementation details and
// are vendored alongside this package so builds work offline.
//
// Key handling order (see App.HandleKey): built-in state changes
// first (typing, selection, toggle, focus), then OnKey handlers,
// then OnSelect/OnSubmit callbacks, then quit for q/esc/ctrl+c.
// While an Input is focused, printable characters (including "q"
// and "d") are typed into it and do not fire OnKey handlers or
// quit; special keys such as "enter" still fire OnKey. This lets a
// todo app use on key "enter" to add the input's (already synced)
// value and on key "d" to delete the selected list item without
// deleting while the user is typing the letter d.
package tui

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// Component is an opaque screen element. Only this package can
// create components, through the constructor functions below.
type Component interface {
	render(ctx *renderCtx, width, height int) []string
	naturalHeight(width int) int
	flex() bool
}

type renderCtx struct {
	app *App
	// fill asks a box to pad its body to the full height it
	// was given (a fixed height from box ... height N), instead
	// of only stretching for flexible children.
	fill bool
}

// ---- small text helpers (ANSI-aware, never panic on tiny sizes) ----

func visWidth(s string) int { return lipgloss.Width(s) }

// truncateVis cuts s to at most width visible cells, preserving
// ANSI escape sequences.
func truncateVis(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if visWidth(s) <= width {
		return s
	}
	var b strings.Builder
	vis := 0
	for i := 0; i < len(s) && vis < width; {
		if s[i] == 0x1b { // copy escape sequence verbatim
			j := i + 1
			if j < len(s) && s[j] == '[' {
				j++
				for j < len(s) && !(s[j] >= '@' && s[j] <= '~') {
					j++
				}
				if j < len(s) {
					j++
				}
			}
			b.WriteString(s[i:j])
			i = j
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		w := lipgloss.Width(string(r))
		if vis+w > width {
			break
		}
		b.WriteString(s[i : i+size])
		vis += w
		i += size
	}
	return b.String()
}

func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && !(s[j] >= '@' && s[j] <= '~') {
				j++
			}
			i = j + 1
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func padVis(s string, width int) string {
	s = truncateVis(s, width)
	if d := width - visWidth(s); d > 0 {
		s += strings.Repeat(" ", d)
	}
	return s
}

// wrapText word-wraps plain text to width, hard-breaking long words.
func wrapText(text string, width int) []string {
	if width <= 0 {
		return nil
	}
	var out []string
	for _, para := range strings.Split(text, "\n") {
		if para == "" {
			out = append(out, "")
			continue
		}
		line := ""
		for _, word := range strings.Fields(para) {
			for visWidth(word) > width { // hard break
				if line != "" {
					out = append(out, line)
					line = ""
				}
				chunk := truncateVis(word, width)
				out = append(out, chunk)
				word = word[len(chunk):]
			}
			switch {
			case line == "":
				line = word
			case visWidth(line)+1+visWidth(word) <= width:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
		}
		out = append(out, line)
	}
	if len(out) == 0 {
		out = []string{""}
	}
	return out
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

var (
	accentStyle = lipgloss.NewStyle().Foreground(lipgloss.Cyan).Bold(true)
	// Explicit bright gray, never Faint: faint text can render
	// invisible on some Windows terminals/profiles.
	dimStyle  = lipgloss.NewStyle().Foreground(lipgloss.BrightBlack)
	boldStyle = lipgloss.NewStyle().Bold(true)
)

// ---- simple components ----

type titleComp struct{ text string }

func Title(text string) Component { return &titleComp{text} }
func (c *titleComp) flex() bool   { return false }
func (c *titleComp) naturalHeight(width int) int {
	return len(wrapText(c.text, width))
}
func (c *titleComp) render(_ *renderCtx, width, height int) []string {
	lines := wrapText(c.text, width)
	for i := range lines {
		lines[i] = boldStyle.Render(lines[i])
	}
	return limitLines(lines, height)
}

type textComp struct{ text string }

func Text(text string) Component { return &textComp{text} }
func (c *textComp) flex() bool   { return false }
func (c *textComp) naturalHeight(width int) int {
	return len(wrapText(c.text, width))
}
func (c *textComp) render(_ *renderCtx, width, height int) []string {
	return limitLines(wrapText(c.text, width), height)
}

type footerComp struct{ text string }

func Footer(text string) Component { return &footerComp{text} }
func (c *footerComp) flex() bool   { return false }
func (c *footerComp) naturalHeight(int) int {
	return 1
}
func (c *footerComp) render(_ *renderCtx, width, height int) []string {
	return limitLines([]string{dimStyle.Render(truncateVis(c.text, width))}, height)
}

type statusBarComp struct{ text string }

func StatusBar(text string) Component { return &statusBarComp{text} }
func (c *statusBarComp) flex() bool   { return false }
func (c *statusBarComp) naturalHeight(int) int {
	return 1
}
func (c *statusBarComp) render(_ *renderCtx, width, height int) []string {
	return limitLines([]string{dimStyle.Render(truncateVis(c.text, width))}, height)
}

func limitLines(lines []string, height int) []string {
	if height >= 0 && len(lines) > height {
		return lines[:height]
	}
	return lines
}

// ---- containers ----

func childrenNatural(children []Component, width int) int {
	n := 0
	for _, c := range children {
		if c != nil {
			n += c.naturalHeight(width)
		}
	}
	return n
}

func childrenFlex(children []Component) bool {
	for _, c := range children {
		if c != nil && c.flex() {
			return true
		}
	}
	return false
}

// allocate splits height among children: natural heights when they
// fit; otherwise flexible children shrink first (to at least 1),
// then trailing children are truncated.
// wantsFullHeight reports whether a component asks to fill
// the available height (box ... height full, possibly nested
// in a row, column or box).
func wantsFullHeight(c Component) bool {
	switch v := c.(type) {
	case *sizedComp:
		return v.fullHeight || wantsFullHeight(v.child)
	case *rowComp:
		for _, ch := range v.children {
			if wantsFullHeight(ch) {
				return true
			}
		}
	case *columnComp:
		for _, ch := range v.children {
			if wantsFullHeight(ch) {
				return true
			}
		}
	case *boxComp:
		for _, ch := range v.children {
			if wantsFullHeight(ch) {
				return true
			}
		}
	case *styledComp:
		return wantsFullHeight(v.child)
	}
	return false
}

func allocate(children []Component, width, height int) []int {
	alloc := make([]int, len(children))
	sum := 0
	for i, c := range children {
		if c != nil {
			alloc[i] = c.naturalHeight(width)
		}
		sum += alloc[i]
	}
	if height >= 0 && sum < height {
		// height full children take the remaining height,
		// shared equally when there are several.
		var full []int
		for i, c := range children {
			if c != nil && wantsFullHeight(c) {
				full = append(full, i)
			}
		}
		if len(full) > 0 {
			extra := height - sum
			share := splitWidth(extra, len(full))
			for j, i := range full {
				alloc[i] += share[j]
			}
			sum = height
		}
	}
	if height < 0 || sum <= height {
		return alloc
	}
	// Shrink flexible children, largest first, down to 1.
	for sum > height {
		best := -1
		for i, c := range children {
			if c != nil && c.flex() && alloc[i] > 1 && (best < 0 || alloc[i] > alloc[best]) {
				best = i
			}
		}
		if best < 0 {
			break
		}
		alloc[best]--
		sum--
	}
	// Then shrink from the bottom up.
	for i := len(children) - 1; i >= 0 && sum > height; i-- {
		cut := alloc[i]
		if cut > sum-height {
			cut = sum - height
		}
		alloc[i] -= cut
		sum -= cut
	}
	return alloc
}

func renderColumn(ctx *renderCtx, children []Component, width, height int) []string {
	alloc := allocate(children, width, height)
	var lines []string
	for i, c := range children {
		if c == nil || alloc[i] <= 0 {
			continue
		}
		lines = append(lines, limitLines(c.render(ctx, width, alloc[i]), alloc[i])...)
	}
	return limitLines(lines, height)
}

type columnComp struct{ children []Component }

func Column(children ...Component) Component { return &columnComp{children} }
func (c *columnComp) flex() bool             { return childrenFlex(c.children) }
func (c *columnComp) naturalHeight(width int) int {
	return childrenNatural(c.children, width)
}
func (c *columnComp) render(ctx *renderCtx, width, height int) []string {
	return renderColumn(ctx, c.children, width, height)
}

// sizedComp wraps a component with an explicit size from
// box "Left" width 30 height 10: widthPct is a percent of the
// available width (0 = share what is left), height is total
// lines including any border (0 = natural height). Content is
// clipped or padded to a fixed height.
type sizedComp struct {
	child      Component
	widthPct   int
	height     int
	fullHeight bool // height full: fill the available height
}

// Sized gives a component an explicit width percent and/or
// fixed height in lines. Zero means unset.
func Sized(child Component, widthPct, height int) Component {
	if child == nil || (widthPct <= 0 && height <= 0) {
		return child
	}
	return &sizedComp{child: child, widthPct: widthPct, height: height}
}

// SizedFull is Sized with height full: the component fills
// the available height (box "" width 25 height full ...).
func SizedFull(child Component, widthPct int) Component {
	if child == nil {
		return child
	}
	return &sizedComp{child: child, widthPct: widthPct, fullHeight: true}
}

func (c *sizedComp) flex() bool { return c.child != nil && c.child.flex() }

func (c *sizedComp) sizedWidth(width int) int {
	if c.widthPct <= 0 || width <= 0 {
		return width
	}
	w := width * c.widthPct / 100
	if w < 1 {
		w = 1
	}
	if w > width {
		w = width
	}
	return w
}

func (c *sizedComp) naturalHeight(width int) int {
	if c.fullHeight {
		return 0 // allocate gives it the remaining height
	}
	if c.height > 0 {
		return c.height
	}
	if c.child == nil {
		return 0
	}
	return c.child.naturalHeight(c.sizedWidth(width))
}

func (c *sizedComp) render(ctx *renderCtx, width, height int) []string {
	return c.renderAt(ctx, c.sizedWidth(width), height)
}

// renderAt renders at an already-allocated width (a row has
// applied the percent itself, so it must not apply twice).
func (c *sizedComp) renderAt(ctx *renderCtx, width, height int) []string {
	if c.child == nil || width <= 0 || height == 0 {
		return nil
	}
	h := height
	if c.height > 0 && (h < 0 || c.height < h) {
		h = c.height
	}
	if (c.height > 0 || c.fullHeight) && ctx != nil {
		filled := *ctx
		filled.fill = true
		ctx = &filled
	}
	lines := c.child.render(ctx, width, h)
	if c.fullHeight && height > 0 {
		lines = limitLines(lines, height)
		for len(lines) < height {
			lines = append(lines, "")
		}
	}
	if c.height > 0 {
		lines = limitLines(lines, c.height)
		for len(lines) < c.height && (height < 0 || len(lines) < height) {
			lines = append(lines, "")
		}
	}
	return lines
}

// rowWidths distributes width among row children: a child with
// an explicit width percent gets exactly that share of the
// whole row, children without one split the remainder equally.
// When every child has a width, percents are honoured exactly
// and leftover space stays empty on the right. With no
// percents anywhere this is the equal split.
func rowWidths(children []Component, width int) []int {
	widths := make([]int, len(children))
	used, unset := 0, 0
	for i, ch := range children {
		if s, ok := ch.(*sizedComp); ok && s.widthPct > 0 {
			widths[i] = s.sizedWidth(width)
			used += widths[i]
		} else {
			unset++
		}
	}
	if unset > 0 {
		rest := width - used
		if rest < 0 {
			rest = 0
		}
		share := splitWidth(rest, unset)
		j := 0
		for i := range children {
			if widths[i] == 0 {
				widths[i] = share[j]
				j++
			}
		}
	}
	return widths
}

type rowComp struct{ children []Component }

func Row(children ...Component) Component { return &rowComp{children} }
func (c *rowComp) flex() bool             { return childrenFlex(c.children) }
func (c *rowComp) naturalHeight(width int) int {
	widths := rowWidths(c.children, width)
	n := 0
	for i, ch := range c.children {
		if ch != nil {
			if h := ch.naturalHeight(widths[i]); h > n {
				n = h
			}
		}
	}
	return n
}

func splitWidth(width, n int) []int {
	if n <= 0 {
		return nil
	}
	widths := make([]int, n)
	base, rem := width/n, width%n
	for i := range widths {
		widths[i] = base
		if i < rem {
			widths[i]++
		}
	}
	return widths
}

func (c *rowComp) render(ctx *renderCtx, width, height int) []string {
	if len(c.children) == 0 || width <= 0 || height == 0 {
		return nil
	}
	widths := rowWidths(c.children, width)
	cols := make([][]string, len(c.children))
	maxH := 0
	for i, ch := range c.children {
		if ch == nil || widths[i] <= 0 {
			continue
		}
		if s, ok := ch.(*sizedComp); ok {
			cols[i] = limitLines(s.renderAt(ctx, widths[i], height), height)
		} else {
			cols[i] = limitLines(ch.render(ctx, widths[i], height), height)
		}
		if len(cols[i]) > maxH {
			maxH = len(cols[i])
		}
	}
	lines := make([]string, maxH)
	for r := 0; r < maxH; r++ {
		var b strings.Builder
		for i := range cols {
			cell := ""
			if r < len(cols[i]) {
				cell = cols[i][r]
			}
			b.WriteString(padVis(cell, widths[i]))
		}
		lines[r] = strings.TrimRight(b.String(), " ")
	}
	return lines
}

type boxComp struct {
	title    string
	style    string // in <colour> [bold|dim|underline] words; "" = none
	bg       string // bg <colour> word; "" = none
	noBorder bool   // no border: no border, title or padding
	children []Component
}

func Box(title string, children ...Component) Component {
	return &boxComp{title: title, children: children}
}

// BoxStyled is Box with a style: style words colour the border
// and title (box "Left" in cyan bold), bg fills the card
// interior (box "Left" bg blue). Either may be empty.
func BoxStyled(title, style, bg string, children ...Component) Component {
	return &boxComp{title: title, style: style, bg: bg, children: children}
}

// BoxNoBorder is a borderless card (box "" bg gray no border):
// no border characters, no title, no interior padding. The bg
// colour fills the whole rectangle edge to edge, so a row of
// borderless full-height cards is a pure sidebar layout.
func BoxNoBorder(bg string, children ...Component) Component {
	return &boxComp{bg: bg, noBorder: true, children: children}
}
func (c *boxComp) flex() bool { return childrenFlex(c.children) }
func (c *boxComp) naturalHeight(width int) int {
	if c.noBorder {
		return childrenNatural(c.children, width)
	}
	return childrenNatural(c.children, max(0, width-4)) + 2
}
func (c *boxComp) render(ctx *renderCtx, width, height int) []string {
	if c.noBorder {
		return c.renderNoBorder(ctx, width, height)
	}
	if width < 2 || height == 0 {
		return nil
	}
	if height == 1 { // no room for a box; show the title alone
		return []string{applySGR(truncateVis(c.title, width), styleCodes(c.style))}
	}
	innerW := max(0, width-4) // "│ " + content + " │"
	innerH := height - 2
	if height < 0 {
		innerH = childrenNatural(c.children, innerW)
	}
	body := renderColumn(ctx, c.children, innerW, innerH)
	for len(body) < innerH && height >= 0 && (childrenFlex(c.children) || (ctx != nil && ctx.fill)) {
		body = append(body, "")
	}
	// Explicit in colour wins; otherwise a focused child
	// accents the border, as before.
	borderCodes := styleCodes(c.style)
	if borderCodes == "" && ctx != nil && ctx.app != nil && containsFocused(ctx.app, c.children) {
		borderCodes = "1;36" // bold cyan accent
	}
	border := func(s string) string { return applySGR(s, borderCodes) }
	top := "┌"
	if c.title != "" {
		top += "─ " + truncateVis(c.title, max(0, width-5)) + " "
	}
	top += strings.Repeat("─", max(0, width-visWidth(top)-1)) + "┐"
	lines := []string{border(truncateVis(top, width))}
	bgCodes := bgCode(c.bg)
	for _, l := range body {
		interior := " " + padVis(l, innerW) + " "
		if bgCodes != "" {
			// Fill the whole interior, padding included;
			// re-apply after any inner reset so styled
			// child text does not punch a hole in the bg.
			interior = applySGR(strings.ReplaceAll(interior, "\x1b[m", "\x1b[m\x1b["+bgCodes+"m"), bgCodes)
		}
		lines = append(lines, border("│")+interior+border("│"))
	}
	lines = append(lines, border("└"+strings.Repeat("─", max(0, width-2))+"┘"))
	return limitLines(lines, height)
}

// renderNoBorder draws a borderless card: children at the
// very edge, no padding, bg filling every cell of the
// rectangle including empty lines.
func (c *boxComp) renderNoBorder(ctx *renderCtx, width, height int) []string {
	if width <= 0 || height == 0 {
		return nil
	}
	body := renderColumn(ctx, c.children, width, height)
	if height > 0 {
		body = limitLines(body, height)
		for len(body) < height {
			body = append(body, "")
		}
	}
	bgCodes := bgCode(c.bg)
	lines := make([]string, len(body))
	for i, l := range body {
		line := padVis(l, width)
		if bgCodes != "" {
			line = applySGR(strings.ReplaceAll(line, "\x1b[m", "\x1b[m\x1b["+bgCodes+"m"), bgCodes)
		}
		lines[i] = line
	}
	return lines
}

// ---- interactive components ----

func isInteractive(c Component) bool {
	switch c.(type) {
	case *ListComponent, *InputComponent, *ConfirmComponent, *TableComponent:
		return true
	}
	return false
}

// flattenInteractives collects interactive components in Add order,
// descending into containers and styled wrappers.
func flattenInteractives(children []Component, out *[]Component) {
	for _, c := range children {
		switch v := c.(type) {
		case *boxComp:
			flattenInteractives(v.children, out)
		case *rowComp:
			flattenInteractives(v.children, out)
		case *columnComp:
			flattenInteractives(v.children, out)
		case *styledComp:
			if v.child != nil {
				flattenInteractives([]Component{v.child}, out)
			}
		case *sizedComp:
			if v.child != nil {
				flattenInteractives([]Component{v.child}, out)
			}
		default:
			if isInteractive(c) {
				*out = append(*out, c)
			}
		}
	}
}

func containsFocused(app *App, children []Component) bool {
	f := app.focused()
	if f == nil {
		return false
	}
	var flat []Component
	flattenInteractives(children, &flat)
	for _, c := range flat {
		if c == f {
			return true
		}
	}
	return false
}

// ListComponent is a selectable, scrolling list of strings. items is called
// on every render/key so it always reflects current data.
type ListComponent struct {
	items    func() []string
	selected int
	offset   int
}

// List creates a selectable, scrolling list. (Go cannot have a
// type and a function both named List, so the type is
// ListComponent and the constructor keeps the contract name.)
func List(items func() []string) *ListComponent {
	return &ListComponent{items: items}
}

// NewList is an alias for List.
func NewList(items func() []string) *ListComponent { return List(items) }

func (l *ListComponent) data() []string {
	if l.items == nil {
		return nil
	}
	return l.items()
}

func (l *ListComponent) clamp() []string {
	items := l.data()
	if len(items) == 0 {
		l.selected, l.offset = 0, 0
		return items
	}
	l.selected = clampInt(l.selected, 0, len(items)-1)
	return items
}

// Selected returns the selected index (0 when empty).
func (l *ListComponent) Selected() int { l.clamp(); return l.selected }

// SelectedItem returns the selected item ("" when empty).
func (l *ListComponent) SelectedItem() string {
	items := l.clamp()
	if len(items) == 0 {
		return ""
	}
	return items[l.selected]
}

func (l *ListComponent) flex() bool { return true }
func (l *ListComponent) naturalHeight(int) int {
	if n := len(l.data()); n > 0 {
		return n
	}
	return 1
}

func (l *ListComponent) render(ctx *renderCtx, width, height int) []string {
	items := l.clamp()
	if height == 0 || width <= 0 {
		return nil
	}
	if len(items) == 0 {
		return []string{dimStyle.Render(truncateVis("  (nothing yet)", width))}
	}
	win := height
	if win < 0 || win > len(items) {
		win = len(items)
	}
	if l.selected < l.offset {
		l.offset = l.selected
	}
	if l.selected >= l.offset+win {
		l.offset = l.selected - win + 1
	}
	l.offset = clampInt(l.offset, 0, max(0, len(items)-win))
	focused := ctx != nil && ctx.app != nil && ctx.app.focused() == Component(l)
	lines := make([]string, 0, win)
	for i := l.offset; i < l.offset+win && i < len(items); i++ {
		marker := "  "
		if i == l.selected {
			marker = "> "
		}
		line := truncateVis(marker+items[i], width)
		if i == l.selected && focused {
			line = accentStyle.Render(line)
		}
		lines = append(lines, line)
	}
	return lines
}

func (l *ListComponent) move(delta int) {
	items := l.clamp()
	if len(items) == 0 {
		return
	}
	l.selected = clampInt(l.selected+delta, 0, len(items)-1)
}

// InputComponent is a single-line text field bound to *value, kept in sync
// on every keystroke.
type InputComponent struct {
	prompt string
	value  *string
	cursor int // in runes
	last   string
}

func (in *InputComponent) sync() string {
	if in.value == nil {
		return ""
	}
	v := *in.value
	if v != in.last { // changed from outside: cursor to end
		in.cursor = utf8.RuneCountInString(v)
		in.last = v
	}
	in.cursor = clampInt(in.cursor, 0, utf8.RuneCountInString(v))
	return v
}

func (in *InputComponent) set(v string) {
	if in.value != nil {
		*in.value = v
	}
	in.last = v
}

func (in *InputComponent) flex() bool            { return false }
func (in *InputComponent) naturalHeight(int) int { return 1 }

func (in *InputComponent) render(ctx *renderCtx, width, height int) []string {
	if height == 0 || width <= 0 {
		return nil
	}
	v := in.sync()
	focused := ctx != nil && ctx.app != nil && ctx.app.focused() == Component(in)
	marker := "  "
	if focused {
		marker = "> "
	}
	prompt := marker
	if in.prompt != "" {
		prompt += in.prompt + ": "
	}
	runes := []rune(v)
	display := v
	if focused {
		display = string(runes[:in.cursor]) + "█" + string(runes[in.cursor:])
	}
	avail := width - visWidth(prompt)
	if avail < 1 {
		return []string{truncateVis(prompt+display, width)}
	}
	// Horizontal window keeping the cursor visible.
	dr := []rune(display)
	if len(dr) > avail {
		start := 0
		if focused {
			start = clampInt(in.cursor-avail+1, 0, len(dr)-avail)
		} else {
			start = len(dr) - avail
		}
		display = string(dr[start : start+avail])
	}
	// Typed text (and the block cursor) always explicit bright
	// white (raw SGR 97, so profile detection cannot dim it),
	// never dim, focused or not.
	styled := "\x1b[97m" + display + "\x1b[m"
	if focused {
		return []string{accentStyle.Render(prompt) + styled}
	}
	return []string{prompt + styled}
}

func (in *InputComponent) insert(s string) {
	v := in.sync()
	r := []rune(v)
	ins := []rune(s)
	nr := make([]rune, 0, len(r)+len(ins))
	nr = append(nr, r[:in.cursor]...)
	nr = append(nr, ins...)
	nr = append(nr, r[in.cursor:]...)
	in.cursor += len(ins)
	in.set(string(nr))
}

// ConfirmComponent is a yes/no prompt bound to *value, kept in sync.
type ConfirmComponent struct {
	prompt string
	value  *bool
}

func (c *ConfirmComponent) current() bool { return c.value != nil && *c.value }
func (c *ConfirmComponent) set(v bool) {
	if c.value != nil {
		*c.value = v
	}
}
func (c *ConfirmComponent) flex() bool            { return false }
func (c *ConfirmComponent) naturalHeight(int) int { return 1 }

func (c *ConfirmComponent) render(ctx *renderCtx, width, height int) []string {
	if height == 0 || width <= 0 {
		return nil
	}
	yes, no := "yes", "no"
	if c.current() {
		yes = "[yes]"
	} else {
		no = "[no]"
	}
	line := yes + " " + no
	if c.prompt != "" {
		line = c.prompt + " " + line
	}
	line = truncateVis(line, width)
	if ctx != nil && ctx.app != nil && ctx.app.focused() == Component(c) {
		line = accentStyle.Render(line)
	}
	return []string{line}
}

// TableComponent is a selectable, scrolling table. rows is called on every
// render/key so it always reflects current data.
type TableComponent struct {
	headers  []string
	rows     func() [][]string
	selected int
	offset   int
}

func (t *TableComponent) data() [][]string {
	if t.rows == nil {
		return nil
	}
	return t.rows()
}

func (t *TableComponent) clamp() [][]string {
	rows := t.data()
	if len(rows) == 0 {
		t.selected, t.offset = 0, 0
		return rows
	}
	t.selected = clampInt(t.selected, 0, len(rows)-1)
	return rows
}

// Selected returns the selected row index (0 when empty).
func (t *TableComponent) Selected() int { t.clamp(); return t.selected }

func (t *TableComponent) flex() bool { return true }
func (t *TableComponent) naturalHeight(int) int {
	return len(t.data()) + 2 // header + separator
}

func (t *TableComponent) columnWidths(rows [][]string, width int) []int {
	n := len(t.headers)
	for _, r := range rows {
		if len(r) > n {
			n = len(r)
		}
	}
	if n == 0 {
		return nil
	}
	widths := make([]int, n)
	for i := 0; i < n; i++ {
		if i < len(t.headers) {
			widths[i] = visWidth(t.headers[i])
		}
		for _, r := range rows {
			if i < len(r) && visWidth(r[i]) > widths[i] {
				widths[i] = visWidth(r[i])
			}
		}
		if widths[i] < 1 {
			widths[i] = 1
		}
	}
	avail := width - 2 - 3*(n-1) // marker + " | " separators
	if avail < n {
		avail = n
	}
	sum := 0
	for _, w := range widths {
		sum += w
	}
	for sum > avail { // shrink widest column, floor 3 (then 1)
		best := -1
		for i, w := range widths {
			if w > 3 && (best < 0 || w > widths[best]) {
				best = i
			}
		}
		if best < 0 {
			for i, w := range widths {
				if w > 1 && (best < 0 || w > widths[best]) {
					best = i
				}
			}
		}
		if best < 0 {
			break
		}
		widths[best]--
		sum--
	}
	return widths
}

func formatRow(cells []string, widths []int) string {
	parts := make([]string, len(widths))
	for i, w := range widths {
		cell := ""
		if i < len(cells) {
			cell = cells[i]
		}
		parts[i] = padVis(cell, w)
	}
	return strings.TrimRight(strings.Join(parts, " | "), " ")
}

func (t *TableComponent) render(ctx *renderCtx, width, height int) []string {
	if height == 0 || width <= 0 {
		return nil
	}
	rows := t.clamp()
	widths := t.columnWidths(rows, width)
	header := truncateVis("  "+formatRow(t.headers, widths), width)
	if height == 1 {
		return []string{boldStyle.Render(header)}
	}
	sepParts := make([]string, len(widths))
	for i, w := range widths {
		sepParts[i] = strings.Repeat("-", w)
	}
	sep := truncateVis("  "+strings.Join(sepParts, "-+-"), width)
	lines := []string{boldStyle.Render(header), dimStyle.Render(sep)}
	win := height - 2
	if win < 0 || win > len(rows) {
		win = len(rows)
	}
	if win > 0 {
		if t.selected < t.offset {
			t.offset = t.selected
		}
		if t.selected >= t.offset+win {
			t.offset = t.selected - win + 1
		}
		t.offset = clampInt(t.offset, 0, max(0, len(rows)-win))
	}
	focused := ctx != nil && ctx.app != nil && ctx.app.focused() == Component(t)
	for i := t.offset; i < t.offset+win && i < len(rows); i++ {
		marker := "  "
		if i == t.selected {
			marker = "> "
		}
		line := truncateVis(marker+formatRow(rows[i], widths), width)
		if i == t.selected && focused {
			line = accentStyle.Render(line)
		}
		lines = append(lines, line)
	}
	return limitLines(lines, height)
}

func (t *TableComponent) move(delta int) {
	rows := t.clamp()
	if len(rows) == 0 {
		return
	}
	t.selected = clampInt(t.selected+delta, 0, len(rows)-1)
}

// ---- progress & spinner ----

type progressComp struct {
	label string
	value func() float64
}

func Progress(label string, value func() float64) Component {
	return &progressComp{label, value}
}
func (c *progressComp) flex() bool            { return false }
func (c *progressComp) naturalHeight(int) int { return 1 }
func (c *progressComp) render(_ *renderCtx, width, height int) []string {
	if height == 0 || width <= 0 {
		return nil
	}
	v := 0.0
	if c.value != nil {
		v = c.value()
	}
	if math.IsNaN(v) {
		v = 0
	}
	v = math.Max(0, math.Min(100, v))
	prefix := ""
	if c.label != "" {
		prefix = c.label + " "
	}
	suffix := fmt.Sprintf(" %d%%", int(math.Round(v)))
	barW := clampInt(width-visWidth(prefix)-visWidth(suffix)-2, 0, 40)
	filled := 0
	if barW > 0 {
		filled = int(math.Round(v / 100 * float64(barW)))
	}
	line := prefix + "[" + strings.Repeat("█", filled) +
		strings.Repeat("-", barW-filled) + "]" + suffix
	return []string{truncateVis(line, width)}
}

type spinnerComp struct{ label string }

var spinnerFrames = []string{"|", "/", "-", "\\"}

func Spinner(label string) Component { return &spinnerComp{label} }
func (c *spinnerComp) flex() bool    { return false }
func (c *spinnerComp) naturalHeight(int) int {
	return 1
}
func (c *spinnerComp) render(ctx *renderCtx, width, height int) []string {
	if height == 0 || width <= 0 {
		return nil
	}
	frame := spinnerFrames[0]
	if ctx != nil && ctx.app != nil {
		frame = spinnerFrames[ctx.app.tick%len(spinnerFrames)]
	}
	line := frame
	if c.label != "" {
		line += " " + c.label
	}
	return []string{truncateVis(line, width)}
}

// ---- styled ----

type styledComp struct {
	child Component
	codes string // SGR parameters, e.g. "1;31"; "" = no styling
}

// styleCodes turns style words (red bold) into SGR parameters
// ("31;1"). Unknown words are ignored.
func styleCodes(style string) string {
	var codes []string
	for _, w := range strings.Fields(strings.ToLower(style)) {
		switch w {
		case "black":
			codes = append(codes, "30")
		case "red":
			codes = append(codes, "31")
		case "green":
			codes = append(codes, "32")
		case "blue":
			codes = append(codes, "34")
		case "yellow":
			codes = append(codes, "33")
		case "magenta":
			codes = append(codes, "35")
		case "cyan":
			codes = append(codes, "36")
		case "white":
			codes = append(codes, "37")
		case "gray", "grey":
			codes = append(codes, "90")
		case "bold":
			codes = append(codes, "1")
		case "dim":
			codes = append(codes, "2")
		case "underline":
			codes = append(codes, "4")
		}
	}
	return strings.Join(codes, ";")
}

// bgCode turns a background colour word into its SGR parameter
// (blue -> "44"). Unknown words give "".
func bgCode(colour string) string {
	switch strings.ToLower(colour) {
	case "black":
		return "40"
	case "red":
		return "41"
	case "green":
		return "42"
	case "blue":
		return "44"
	case "yellow":
		return "43"
	case "magenta":
		return "45"
	case "cyan":
		return "46"
	case "white":
		return "47"
	case "gray", "grey":
		return "100"
	}
	return ""
}

func applySGR(s, codes string) string {
	if codes == "" || s == "" {
		return s
	}
	return "\x1b[" + codes + "m" + s + "\x1b[m"
}

// Styled applies style words to a component. Known words: red,
// black, green, blue, yellow, magenta, cyan, white, gray, bold, dim,
// underline. Unknown words are ignored. Styling is emitted as a
// single SGR sequence around each line so the text stays intact.
func Styled(c Component, style string) Component {
	return &styledComp{c, styleCodes(style)}
}

func (c *styledComp) flex() bool { return c.child != nil && c.child.flex() }
func (c *styledComp) naturalHeight(width int) int {
	if c.child == nil {
		return 0
	}
	return c.child.naturalHeight(width)
}
func (c *styledComp) render(ctx *renderCtx, width, height int) []string {
	if c.child == nil {
		return nil
	}
	lines := c.child.render(ctx, width, height)
	if c.codes == "" {
		return lines
	}
	for i, l := range lines {
		if strings.TrimSpace(l) != "" {
			// Strip inner styling first: wrapping a line that
			// already contains ANSI codes corrupts them. The
			// outer Styled words win over focus accents.
			lines[i] = "\x1b[" + c.codes + "m" + stripANSI(l) + "\x1b[m"
		}
	}
	return lines
}

// ---- remaining constructors ----
//
// Go cannot have a type and a function with the same name, so
// these constructors keep the contract names (Input, Confirm,
// Table) and their types are InputComponent, ConfirmComponent
// and TableComponent. New-prefixed aliases are provided too.

// Input creates a text field bound to *value.
func Input(prompt string, value *string) *InputComponent {
	in := &InputComponent{prompt: prompt, value: value}
	in.sync()
	return in
}

// NewInput is an alias for Input.
func NewInput(prompt string, value *string) *InputComponent {
	return Input(prompt, value)
}

// Confirm creates a yes/no prompt bound to *value.
func Confirm(prompt string, value *bool) *ConfirmComponent {
	return &ConfirmComponent{prompt: prompt, value: value}
}

// NewConfirm is an alias for Confirm.
func NewConfirm(prompt string, value *bool) *ConfirmComponent {
	return Confirm(prompt, value)
}

// Table creates a selectable, scrolling table.
func Table(headers []string, rows func() [][]string) *TableComponent {
	return &TableComponent{headers: headers, rows: rows}
}

// NewTable is an alias for Table.
func NewTable(headers []string, rows func() [][]string) *TableComponent {
	return Table(headers, rows)
}

// ---- App ----

// App is one full-screen TUI screen.
type App struct {
	name       string
	components []Component
	onKey      map[string][]func()
	onSelect   []func(index int, item string)
	onSubmit   []func(value string)
	focusIdx   int
	focusInit  bool
	width      int
	height     int
	tick       int
	quit       bool
	program    *tea.Program
}

func NewApp(name string) *App {
	return &App{name: name, onKey: map[string][]func(){}, width: 80, height: 24}
}

func (a *App) Add(components ...Component) {
	for _, c := range components {
		if c != nil {
			a.components = append(a.components, c)
		}
	}
}

// OnKey registers fn for a key name: "enter", "esc", "q", "up",
// "down", "tab", "shift+tab", "space", "backspace", single
// characters, "ctrl+c", etc.
func (a *App) OnKey(key string, fn func()) {
	if fn != nil {
		key = normalizeKey(key)
		a.onKey[key] = append(a.onKey[key], fn)
	}
}

func (a *App) OnSelect(fn func(index int, item string)) {
	if fn != nil {
		a.onSelect = append(a.onSelect, fn)
	}
}

func (a *App) OnSubmit(fn func(value string)) {
	if fn != nil {
		a.onSubmit = append(a.onSubmit, fn)
	}
}

// Quit asks the app to exit. Safe to call from handlers; if Run is
// active the Bubble Tea program is told to quit and restores the
// terminal.
func (a *App) Quit() {
	a.quit = true
	if a.program != nil {
		a.program.Quit()
	}
}

func (a *App) interactives() []Component {
	var out []Component
	flattenInteractives(a.components, &out)
	return out
}

func (a *App) focused() Component {
	flat := a.interactives()
	if len(flat) == 0 {
		return nil
	}
	if !a.focusInit {
		// Start on the first input when there is one, so typing
		// works immediately instead of going nowhere while an
		// (often empty) list holds focus. Tab reaches the rest.
		a.focusInit = true
		for i, c := range flat {
			if _, ok := c.(*InputComponent); ok {
				a.focusIdx = i
				break
			}
		}
	}
	a.focusIdx = clampInt(a.focusIdx, 0, len(flat)-1)
	return flat[a.focusIdx]
}

func normalizeKey(key string) string {
	switch key {
	case " ":
		return "space"
	case "escape":
		return "esc"
	case "return":
		return "enter"
	case "shift_tab", "backtab":
		return "shift+tab"
	}
	return key
}

// HandleKey simulates one key press and reports whether the app
// should exit. It is used by Run internally and by tests.
//
// Order: (1) built-in state change for the focused component
// (typing/selection/toggle/focus cycle); (2) OnKey handlers for
// the key; (3) OnSelect/OnSubmit callbacks from step 1; (4) quit
// decision. esc and ctrl+c always quit (after their OnKey
// handlers). q quits unless an Input is focused, in which case it
// is typed. While an Input is focused, printable characters are
// consumed by typing and do not fire OnKey handlers; special keys
// (enter, tab, esc, arrows, backspace...) still do.
func (a *App) HandleKey(key string) bool {
	key = normalizeKey(key)
	focused := a.focused()
	_, inputFocused := focused.(*InputComponent)

	if key == "esc" || key == "ctrl+c" {
		a.fireOnKey(key)
		a.quit = true
		return true
	}

	var selectCb func()
	var submitCb func()
	quit := false

	switch f := focused.(type) {
	case *ListComponent:
		switch key {
		case "up", "k":
			f.move(-1)
		case "down", "j":
			f.move(1)
		case "pgup":
			f.move(-10)
		case "pgdown":
			f.move(10)
		case "home", "g":
			f.selected = 0
		case "end", "G":
			if n := len(f.data()); n > 0 {
				f.selected = n - 1
			}
		case "enter", "space":
			if len(f.data()) > 0 {
				idx, item := f.Selected(), f.SelectedItem()
				selectCb = func() { a.fireOnSelect(idx, item) }
			}
		}
	case *TableComponent:
		switch key {
		case "up", "k":
			f.move(-1)
		case "down", "j":
			f.move(1)
		case "pgup":
			f.move(-10)
		case "pgdown":
			f.move(10)
		case "home", "g":
			f.selected = 0
		case "end", "G":
			if n := len(f.data()); n > 0 {
				f.selected = n - 1
			}
		case "enter":
			rows := f.clamp()
			if len(rows) > 0 {
				idx := f.Selected()
				item := ""
				if len(rows[idx]) > 0 {
					item = rows[idx][0]
				}
				selectCb = func() { a.fireOnSelect(idx, item) }
			}
		}
	case *InputComponent:
		switch key {
		case "backspace":
			v := []rune(f.sync())
			if f.cursor > 0 {
				f.cursor--
				f.set(string(append(v[:f.cursor], v[f.cursor+1:]...)))
			}
		case "delete":
			v := []rune(f.sync())
			if f.cursor < len(v) {
				f.set(string(append(v[:f.cursor], v[f.cursor+1:]...)))
			}
		case "left":
			f.cursor = max(0, f.cursor-1)
		case "right":
			f.cursor = min(utf8.RuneCountInString(f.sync()), f.cursor+1)
		case "home", "ctrl+a":
			f.cursor = 0
		case "end", "ctrl+e":
			f.cursor = utf8.RuneCountInString(f.sync())
		case "ctrl+u":
			f.cursor = 0
			f.set("")
		case "ctrl+w":
			v := []rune(f.sync())
			i := f.cursor
			for i > 0 && v[i-1] == ' ' {
				i--
			}
			for i > 0 && v[i-1] != ' ' {
				i--
			}
			f.set(string(append(v[:i], v[f.cursor:]...)))
			f.cursor = i
		case "enter":
			val := f.sync()
			submitCb = func() { a.fireOnSubmit(val) }
		case "space":
			f.insert(" ")
		default:
			if isPrintable(key) {
				f.insert(key)
			}
		}
	case *ConfirmComponent:
		switch key {
		case "left", "right", "tab", "space", "h", "l":
			f.set(!f.current())
		case "y", "Y":
			f.set(true)
		case "n", "N":
			f.set(false)
		case "enter":
			val := "no"
			if f.current() {
				val = "yes"
			}
			submitCb = func() { a.fireOnSubmit(val) }
		}
	}

	// Focus cycling. Note: tab on a focused ConfirmComponent toggles it
	// (per spec) instead of moving focus; shift+tab always moves.
	if key == "tab" {
		if _, isConfirm := focused.(*ConfirmComponent); !isConfirm {
			a.cycleFocus(1)
		}
	} else if key == "shift+tab" {
		a.cycleFocus(-1)
	}

	if key == "q" && !inputFocused {
		quit = true
	}

	// OnKey handlers: suppressed only for printable characters
	// typed into a focused Input (they were consumed as text).
	if !(inputFocused && (key == "space" || isPrintable(key))) {
		a.fireOnKey(key)
	}
	if selectCb != nil {
		selectCb()
	}
	if submitCb != nil {
		submitCb()
	}
	if quit || a.quit {
		a.quit = true
		return true
	}
	return false
}

func isPrintable(key string) bool {
	if key == "" {
		return false
	}
	for _, r := range key {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	// Named special keys are not printable text.
	switch key {
	case "enter", "esc", "tab", "shift+tab", "space", "backspace",
		"delete", "up", "down", "left", "right", "home", "end",
		"pgup", "pgdown":
		return false
	}
	if strings.Contains(key, "+") {
		return false
	}
	return true
}

func (a *App) cycleFocus(delta int) {
	flat := a.interactives()
	if len(flat) == 0 {
		return
	}
	a.focusIdx = ((a.focusIdx+delta)%len(flat) + len(flat)) % len(flat)
}

func (a *App) fireOnKey(key string) {
	for _, fn := range a.onKey[key] {
		fn()
	}
}
func (a *App) fireOnSelect(index int, item string) {
	for _, fn := range a.onSelect {
		fn(index, item)
	}
}
func (a *App) fireOnSubmit(value string) {
	for _, fn := range a.onSubmit {
		fn(value)
	}
}

// Render draws the screen headlessly at the given size and returns
// exactly height lines (when height > 0), each at most width
// visible cells. The app name is not displayed (it is the
// window title only); a Title component shows a heading.
// Top-level Footer/StatusBar components pin to the bottom and
// are optional.
func (a *App) Render(width, height int) string {
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}
	a.width, a.height = width, height
	ctx := &renderCtx{app: a}

	var body, pinned []Component
	for _, c := range a.components {
		switch c.(type) {
		case *footerComp, *statusBarComp:
			pinned = append(pinned, c)
		default:
			body = append(body, c)
		}
	}

	var lines []string
	footerLines := renderColumn(ctx, pinned, width, len(pinned))
	bodyH := height - len(lines) - len(footerLines)
	if bodyH < 0 { // tiny screen: footer wins over body
		footerLines = limitLines(footerLines, max(0, height))
		bodyH = 0
	}
	bodyLines := renderColumn(ctx, body, width, bodyH)
	lines = append(lines, bodyLines...)
	for len(lines) < height-len(footerLines) {
		lines = append(lines, "")
	}
	lines = append(lines, footerLines...)
	lines = limitLines(lines, height)
	for i := range lines {
		lines[i] = truncateVis(lines[i], width)
	}
	return strings.Join(lines, "\n")
}

// ---- Bubble Tea v2 program ----

type tickMsg struct{ t time.Time }

type model struct{ app *App }

func tickCmd() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg{t}
	})
}

func (m model) Init() tea.Cmd { return tickCmd() }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.app.width, m.app.height = msg.Width, msg.Height
	case tickMsg:
		m.app.tick++
		return m, tickCmd()
	case tea.KeyPressMsg:
		// String() gives the typed character ("?", "q") for
		// printable keys and the keystroke name ("ctrl+c",
		// "shift+tab", "enter") for special keys. Space arrives
		// as " " and is normalized to "space" by HandleKey.
		if m.app.HandleKey(msg.String()) {
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m model) View() tea.View {
	v := tea.NewView(m.app.Render(m.app.width, m.app.height))
	v.AltScreen = true // alternate screen; restored on quit
	v.WindowTitle = m.app.name
	return v
}

// Run starts the full-screen program on the alternate screen and
// blocks until the user quits (q, esc, ctrl+c) or Quit is called.
// The terminal is restored on exit, including on interrupt.
func (a *App) Run() error {
	a.quit = false
	p := tea.NewProgram(model{app: a})
	a.program = p
	_, err := p.Run()
	a.program = nil
	if errors.Is(err, tea.ErrInterrupted) {
		return nil
	}
	return err
}
