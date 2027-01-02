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
//
// The exported surface also includes live-text Fn variants,
// Badge, Divider, Spacer, Aligned, Choose, Checkboxes,
// Textarea, Tabs, Modal, Toast, Form, LogView, BoxWith with
// BoxOptions, App.Theme (dark/light/plain), hex colours in
// style strings, list filtering ("/"), table sorting ("s"),
// mouse click/wheel (App.HandleMouse) and a "?" help overlay.
// Esc closes help, then a modal, then a list filter, and only
// then quits. See components2.go for the newer components.
package tui

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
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
	// x, y is the screen origin of the component being
	// rendered; containers offset it for their children so
	// interactive components can record mouse rects.
	x, y int
}

// at returns a copy of ctx shifted by (dx, dy).
func (ctx *renderCtx) at(dx, dy int) *renderCtx {
	if ctx == nil {
		return &renderCtx{x: dx, y: dy}
	}
	c := *ctx
	c.x += dx
	c.y += dy
	return &c
}

// rect is the on-screen bounds of one interactive component,
// recorded during Render for mouse hit-testing. header is the
// number of non-data lines at the top (table header, list
// filter prompt, textarea prompt); start is the view index of
// the first data row shown.
type rect struct {
	comp   Component
	x, y   int
	w, h   int
	header int
	start  int
}

// record stores a mouse rect for comp at the ctx origin.
func (ctx *renderCtx) record(comp Component, w, h, header, start int) {
	if ctx == nil || ctx.app == nil || w <= 0 || h <= 0 {
		return
	}
	ctx.app.rects = append(ctx.app.rects, rect{
		comp: comp, x: ctx.x, y: ctx.y, w: w, h: h,
		header: header, start: start,
	})
}

func (ctx *renderCtx) themeName() string {
	if ctx == nil || ctx.app == nil || ctx.app.theme == "" {
		return "dark"
	}
	return ctx.app.theme
}

// Theme SGR codes for the default (non-explicit) styling.
// Plain strips every default code; explicit user styles are
// always kept. Raw SGR is used throughout so rendering is
// deterministic headlessly (no colour-profile detection).
func (ctx *renderCtx) accentCodes() string { // focused / selected
	switch ctx.themeName() {
	case "plain":
		return ""
	case "light":
		return "1;34" // bold blue
	default:
		return "1;36" // bold cyan
	}
}

func (ctx *renderCtx) dimCodes() string {
	if ctx.themeName() == "plain" {
		return ""
	}
	return "90" // bright black, never faint (invisible on some terminals)
}

func (ctx *renderCtx) titleCodes() string {
	switch ctx.themeName() {
	case "plain":
		return ""
	case "light":
		return "1;30"
	default:
		return "1"
	}
}

func (ctx *renderCtx) borderCodes() string {
	switch ctx.themeName() {
	case "light":
		return "90"
	default: // dark: terminal default; plain: none
		return ""
	}
}

// inputCodes colours typed text: bright white on dark, black
// on light, unstyled on plain. Never dim.
func (ctx *renderCtx) inputCodes() string {
	switch ctx.themeName() {
	case "plain":
		return ""
	case "light":
		return "30"
	default:
		return "97"
	}
}

func (ctx *renderCtx) accent(s string) string { return applySGR(s, ctx.accentCodes()) }
func (ctx *renderCtx) dim(s string) string    { return applySGR(s, ctx.dimCodes()) }

// screenBgCodes is the background the frame itself paints:
// every cell of the terminal is covered, so no unpainted
// margin shows on the right or bottom when content is
// narrower or shorter than the terminal. Plain theme paints
// nothing (the terminal's own background shows).
func (ctx *renderCtx) screenBgCodes() string {
	switch ctx.themeName() {
	case "plain":
		return ""
	case "light":
		return "47" // white
	default:
		return "40" // black
	}
}

// padFrameLine pads a rendered line to exactly width visible
// cells, painting the padding (and any trailing plain spaces
// the content left) with the screen background, so the frame
// covers the full terminal width with no unpainted margin.
func padFrameLine(line string, width int, bgCodes string) string {
	line = padVis(line, width)
	if bgCodes == "" {
		return line
	}
	trimmed := strings.TrimRight(line, " ")
	if n := len(line) - len(trimmed); n > 0 {
		line = trimmed + applySGR(strings.Repeat(" ", n), bgCodes)
	}
	return line
}

// ---- small text helpers (ANSI-aware, never panic on tiny sizes) ----

func visWidth(s string) int { return lipgloss.Width(s) }

// truncateVis cuts s to at most width visible cells, preserving
// ANSI escape sequences.
func truncateVis(s string, width int) string {
	if width <= 0 {
		return ""
	}
	// A stray newline in user data must never split a
	// rendered line (line counts are exact).
	if strings.ContainsAny(s, "\n\r") {
		s = strings.NewReplacer("\n", " ", "\r", " ").Replace(s)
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

// ---- simple components ----
//
// The Fn variants take a function called on every render, so
// the text is always live (a counter, a clock, a status that
// changes while the app runs).

type titleComp struct {
	text string
	fn   func() string
}

func Title(text string) Component { return &titleComp{text: text} }

// TitleFn is Title with live text, re-read on every render.
func TitleFn(fn func() string) Component { return &titleComp{fn: fn} }
func (c *titleComp) flex() bool          { return false }
func (c *titleComp) value() string {
	if c.fn != nil {
		return c.fn()
	}
	return c.text
}
func (c *titleComp) naturalHeight(width int) int {
	return len(wrapText(c.value(), width))
}
func (c *titleComp) render(ctx *renderCtx, width, height int) []string {
	lines := wrapText(c.value(), width)
	for i := range lines {
		lines[i] = applySGR(lines[i], ctx.titleCodes())
	}
	return limitLines(lines, height)
}

type textComp struct {
	text string
	fn   func() string
}

func Text(text string) Component { return &textComp{text: text} }

// TextFn is Text with live text, re-read on every render.
func TextFn(fn func() string) Component { return &textComp{fn: fn} }
func (c *textComp) flex() bool          { return false }
func (c *textComp) value() string {
	if c.fn != nil {
		return c.fn()
	}
	return c.text
}
func (c *textComp) naturalHeight(width int) int {
	return len(wrapText(c.value(), width))
}
func (c *textComp) render(_ *renderCtx, width, height int) []string {
	return limitLines(wrapText(c.value(), width), height)
}

type footerComp struct {
	text string
	fn   func() string
}

func Footer(text string) Component { return &footerComp{text: text} }

// FooterFn is Footer with live text, re-read on every render.
// Like Footer it pins to the bottom of the screen.
func FooterFn(fn func() string) Component { return &footerComp{fn: fn} }
func (c *footerComp) flex() bool          { return false }
func (c *footerComp) value() string {
	if c.fn != nil {
		return c.fn()
	}
	return c.text
}
func (c *footerComp) naturalHeight(int) int { return 1 }
func (c *footerComp) render(ctx *renderCtx, width, height int) []string {
	return limitLines([]string{ctx.dim(truncateVis(c.value(), width))}, height)
}

type statusBarComp struct {
	text string
	fn   func() string
}

func StatusBar(text string) Component { return &statusBarComp{text: text} }

// StatusFn is StatusBar with live text, re-read on every
// render. Like StatusBar it pins to the bottom of the screen.
func StatusFn(fn func() string) Component { return &statusBarComp{fn: fn} }
func (c *statusBarComp) flex() bool       { return false }
func (c *statusBarComp) value() string {
	if c.fn != nil {
		return c.fn()
	}
	return c.text
}
func (c *statusBarComp) naturalHeight(int) int { return 1 }
func (c *statusBarComp) render(ctx *renderCtx, width, height int) []string {
	return limitLines([]string{ctx.dim(truncateVis(c.value(), width))}, height)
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
	case *propsComp:
		return wantsFullHeight(v.child)
	case *alignedComp:
		return wantsFullHeight(v.child)
	case *formComp:
		for _, ch := range v.fields {
			if wantsFullHeight(ch) {
				return true
			}
		}
	case *ChatComponent:
		return true // chat fills the height left by prompt/statusbar
	case *TabsComponent:
		if t := v.activeTab(); t != nil {
			for _, ch := range t.children {
				if wantsFullHeight(ch) {
					return true
				}
			}
		}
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
	y := 0
	for i, c := range children {
		if c == nil || alloc[i] <= 0 {
			continue
		}
		childLines := limitLines(c.render(ctx.at(0, y), width, alloc[i]), alloc[i])
		lines = append(lines, childLines...)
		y += len(childLines)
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
// an explicit width percent gets that share of the whole row,
// children without one split the remainder equally. When the
// percents sum to 100 they fill the row exactly at any width:
// each share is floored and the leftover columns go to the
// largest fractional remainders (25+75 on 101 columns is
// 25+76, never 25+75 with a dead column on the right). When
// every child has a width but they sum below 100, percents
// are honoured and the leftover space stays on the right,
// painted with the screen background by the frame. With no
// percents anywhere this is the equal split.
func rowWidths(children []Component, width int) []int {
	widths := make([]int, len(children))
	used, unset, sumPct := 0, 0, 0
	for i, ch := range children {
		if s, ok := ch.(*sizedComp); ok && s.widthPct > 0 {
			sumPct += s.widthPct
			widths[i] = s.sizedWidth(width)
			used += widths[i]
		} else {
			unset++
		}
	}
	if unset == 0 && sumPct == 100 && width > 0 {
		// Largest-remainder distribution, exact total.
		type rem struct{ i, r int }
		var rems []rem
		total := 0
		for i, ch := range children {
			pct := ch.(*sizedComp).widthPct
			widths[i] = width * pct / 100
			total += widths[i]
			rems = append(rems, rem{i, width * pct % 100})
		}
		sort.SliceStable(rems, func(a, b int) bool { return rems[a].r > rems[b].r })
		for k := 0; total < width && k < len(rems); k++ {
			widths[rems[k].i]++
			total++
		}
		// No child vanishes on a narrow terminal: steal a
		// column from the widest for any zero-width child.
		for i := range widths {
			if widths[i] > 0 || width < len(widths) {
				continue
			}
			widest := 0
			for j := range widths {
				if widths[j] > widths[widest] {
					widest = j
				}
			}
			if widths[widest] > 1 {
				widths[widest]--
				widths[i] = 1
			}
		}
		return widths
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

// panelBgCodes returns the background of a borderless panel
// (box "" bg <colour> no border, possibly sized), or "" for
// anything else. A row extends its last panel's background to
// the edge instead of leaving an unpainted margin.
func panelBgCodes(c Component) string {
	switch v := c.(type) {
	case *sizedComp:
		return panelBgCodes(v.child)
	case *propsComp:
		if v.opts.BG != "" || v.opts.Variant != "" {
			return variantBG(&renderCtx{}, v.opts.Variant, v.opts.BG)
		}
		return panelBgCodes(v.child)
	case *cardComp:
		return panelVariantBG(&renderCtx{}, v.opts.Variant, v.opts.BG)
	case *messageComp:
		if v.opts.Variant == "user" {
			return panelVariantBG(&renderCtx{}, "", v.opts.BG)
		}
		return ""
	case *boxComp:
		if v.noBorder {
			return bgCode(v.bg)
		}
	case *sidebarComp:
		return panelBG(&renderCtx{}, v.bg)
	}
	return ""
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
	x := 0
	for i, ch := range c.children {
		if ch == nil || widths[i] <= 0 {
			x += widths[i]
			continue
		}
		if s, ok := ch.(*sizedComp); ok {
			cols[i] = limitLines(s.renderAt(ctx.at(x, 0), widths[i], height), height)
		} else {
			cols[i] = limitLines(ch.render(ctx.at(x, 0), widths[i], height), height)
		}
		x += widths[i]
		if len(cols[i]) > maxH {
			maxH = len(cols[i])
		}
	}
	// Every line is exactly width cells: short cells pad with
	// their panel background (or plain space), and leftover
	// columns from percents summing below 100 extend the last
	// panel's background to the edge. The frame then paints
	// any remaining plain space with the screen background,
	// so no unpainted margin shows on the right.
	total := 0
	for _, w := range widths {
		total += w
	}
	lines := make([]string, maxH)
	for r := 0; r < maxH; r++ {
		var b strings.Builder
		for i := range cols {
			cell := ""
			if r < len(cols[i]) {
				cell = cols[i][r]
			}
			cell = truncateVis(cell, widths[i])
			if d := widths[i] - visWidth(cell); d > 0 {
				if bg := panelBgCodes(c.children[i]); bg != "" {
					cell += applySGR(strings.Repeat(" ", d), bg)
				} else {
					cell += strings.Repeat(" ", d)
				}
			}
			b.WriteString(cell)
		}
		if total < width {
			leftover := strings.Repeat(" ", width-total)
			if len(c.children) > 0 {
				if bg := panelBgCodes(c.children[len(c.children)-1]); bg != "" {
					leftover = applySGR(leftover, bg)
				}
			}
			b.WriteString(leftover)
		}
		lines[r] = truncateVis(b.String(), width)
	}
	return lines
}

type boxComp struct {
	title    string
	style    string // in <colour> [bold|dim|underline] words; "" = none
	bg       string // bg <colour> word or #rrggbb; "" = none
	noBorder bool   // no border: no border, title or padding
	children []Component
	// BoxWith options. Box/BoxStyled use padX 1, padY 0 (the
	// classic "│ content │" card); BoxNoBorder uses 0/0.
	padX, padY       int
	margin           int
	marginX, marginY int
	hasMarginXY      bool
	align            string // ""|left|center|right, aligns child lines
	borderKind       string // ""|normal|rounded|double|thick
	variant          string // dark|light|minimal utility variant
	fg               string // text-<colour> for title/border
	borderColor      string
	bold, dim        bool
}

// BoxOptions carries the optional box settings for BoxWith.
//
// Padding is spaces inside the border on all sides (vertical
// padding is blank lines). Margin is blank space outside the
// box on all sides, inside the width/height the box is given.
// Align (left|center|right) aligns each child line within the
// interior. Border is "" or "normal" (┌─┐), "rounded" (╭─╮),
// "double" (╔═╗) or "thick" (┏━┓). Style colours the border
// and title (style words or a #rrggbb hex colour); BG fills
// the interior (a colour word or #rrggbb). NoBorder drops the
// border and title; padding, margin, align and BG still apply.
type BoxOptions struct {
	Padding  int
	Margin   int
	Align    string
	Border   string
	Style    string
	BG       string
	NoBorder bool
	// Utility props: PadX/PadY (px-/py-, HasPad* named),
	// MarginX/MarginY (mx-/my-), Variant dark|light|minimal,
	// FG text-<colour>, BorderColor border-<colour>,
	// Bold/Dim title style.
	PadX, PadY       int
	HasPadX, HasPadY bool
	MarginX, MarginY int
	HasMarginXY      bool
	Variant          string
	FG               string
	BorderColor      string
	Bold, Dim        bool
}

func Box(title string, children ...Component) Component {
	return &boxComp{title: title, children: children, padX: 1}
}

// BoxStyled is Box with a style: style words colour the border
// and title (box "Left" in cyan bold), bg fills the card
// interior (box "Left" bg blue). Either may be empty.
func BoxStyled(title, style, bg string, children ...Component) Component {
	return &boxComp{title: title, style: style, bg: bg, children: children, padX: 1}
}

// BoxNoBorder is a borderless card (box "" bg gray no border):
// no border characters, no title, no interior padding. The bg
// colour fills the whole rectangle edge to edge, so a row of
// borderless full-height cards is a pure sidebar layout.
func BoxNoBorder(bg string, children ...Component) Component {
	return &boxComp{bg: bg, noBorder: true, children: children}
}

// BoxWith is Box with full options (padding, margin, align,
// border style, colours). See BoxOptions.
func BoxWith(title string, opts BoxOptions, children ...Component) Component {
	pad := max(0, opts.Padding)
	padX, padY := pad, pad
	if opts.HasPadX {
		padX = max(0, opts.PadX)
	}
	if opts.HasPadY {
		padY = max(0, opts.PadY)
	}
	borderKind := strings.ToLower(opts.Border)
	noBorder := opts.NoBorder
	if opts.Variant == "minimal" && borderKind == "" {
		noBorder = true
	}
	return &boxComp{
		title: title, style: opts.Style, bg: opts.BG,
		noBorder: noBorder, children: children,
		padX: padX, padY: padY, margin: max(0, opts.Margin),
		marginX: max(0, opts.MarginX), marginY: max(0, opts.MarginY),
		hasMarginXY: opts.HasMarginXY,
		align:       strings.ToLower(opts.Align), borderKind: borderKind,
		variant: strings.ToLower(opts.Variant), fg: opts.FG,
		borderColor: opts.BorderColor, bold: opts.Bold, dim: opts.Dim,
	}
}

func (c *boxComp) marginXY() (int, int) {
	if c.hasMarginXY {
		return c.marginX, c.marginY
	}
	return c.margin, c.margin
}

// borderChars returns the Lip Gloss border set for a kind:
// top-left, top, top-right, side, bottom-left, bottom,
// bottom-right.
func borderChars(kind string) (tl, top, tr, side, bl, bottom, br string) {
	var b lipgloss.Border
	switch kind {
	case "rounded":
		b = lipgloss.RoundedBorder()
	case "double":
		b = lipgloss.DoubleBorder()
	case "thick":
		b = lipgloss.ThickBorder()
	default: // "", "normal", unknown
		b = lipgloss.NormalBorder()
	}
	return b.TopLeft, b.Top, b.TopRight, b.Left, b.BottomLeft, b.Bottom, b.BottomRight
}

func (c *boxComp) chromeW() int { // horizontal space not available to children
	marginX, _ := c.marginXY()
	w := 2*c.padX + 2*marginX
	if !c.noBorder {
		w += 2
	}
	return w
}

func (c *boxComp) chromeH() int {
	_, marginY := c.marginXY()
	h := 2*c.padY + 2*marginY
	if !c.noBorder {
		h += 2
	}
	return h
}

func (c *boxComp) flex() bool { return childrenFlex(c.children) }
func (c *boxComp) naturalHeight(width int) int {
	return childrenNatural(c.children, max(0, width-c.chromeW())) + c.chromeH()
}

func (c *boxComp) render(ctx *renderCtx, width, height int) []string {
	if width <= 0 || height == 0 {
		return nil
	}
	// Margin: blank space outside the box, inside its slot.
	if marginX, marginY := c.marginXY(); marginX > 0 || marginY > 0 {
		inner := *c
		inner.margin = 0
		inner.hasMarginXY = true
		inner.marginX, inner.marginY = 0, 0
		innerH := height
		if height > 0 {
			innerH = max(0, height-2*marginY)
		}
		body := inner.render(ctx.at(marginX, marginY), max(0, width-2*marginX), innerH)
		prefix := strings.Repeat(" ", marginX)
		lines := make([]string, 0, len(body)+2*marginY)
		for i := 0; i < marginY; i++ {
			lines = append(lines, "")
		}
		for _, l := range body {
			lines = append(lines, prefix+l)
		}
		for i := 0; i < marginY; i++ {
			lines = append(lines, "")
		}
		return limitLines(lines, height)
	}
	if c.noBorder {
		return c.renderNoBorder(ctx, width, height)
	}
	if width < 2 {
		return nil
	}
	if height == 1 { // no room for a box; show the title alone
		return []string{applySGR(truncateVis(c.title, width), styleCodes(c.style))}
	}
	innerW := max(0, width-2-2*c.padX)
	innerH := height - 2 - 2*c.padY
	if height < 0 {
		innerH = childrenNatural(c.children, innerW)
	}
	if innerH < 0 {
		innerH = 0
	}
	body := renderColumn(ctx.at(1+c.padX, 1+c.padY), c.children, innerW, innerH)
	for len(body) < innerH && height >= 0 && (childrenFlex(c.children) || (ctx != nil && ctx.fill)) {
		body = append(body, "")
	}
	// Explicit in colour wins; otherwise a focused child
	// accents the border (the focus ring), else theme border.
	borderCodes := styleCodes(c.style)
	if borderCodes == "" && (c.borderColor != "" || c.fg != "" || c.bold || c.dim || c.variant == "light") {
		colour := c.borderColor
		if colour == "" {
			colour = c.fg
		}
		borderCodes = variantFG(ctx, c.variant, colour, c.bold, c.dim)
	}
	if borderCodes == "" && ctx != nil && ctx.app != nil && containsFocused(ctx.app, c.children) {
		borderCodes = ctx.accentCodes()
	}
	if borderCodes == "" {
		borderCodes = ctx.borderCodes()
	}
	border := func(s string) string { return applySGR(s, borderCodes) }
	tl, topCh, tr, side, bl, bottomCh, br := borderChars(c.borderKind)
	top := tl
	if c.title != "" {
		top += topCh + " " + truncateVis(c.title, max(0, width-5)) + " "
	}
	top += strings.Repeat(topCh, max(0, width-visWidth(top)-1)) + tr
	lines := []string{border(truncateVis(top, width))}
	bgCodes := variantBG(ctx, c.variant, c.bg)
	pad := strings.Repeat(" ", c.padX)
	interiorLine := func(content string) string {
		interior := pad + alignLine(content, innerW, c.align) + pad
		interior = padVis(interior, max(0, width-2))
		if bgCodes != "" {
			// Fill the whole interior, padding included;
			// re-apply after any inner reset so styled
			// child text does not punch a hole in the bg.
			interior = applySGR(strings.ReplaceAll(interior, "\x1b[m", "\x1b[m\x1b["+bgCodes+"m"), bgCodes)
		}
		return border(side) + interior + border(side)
	}
	for i := 0; i < c.padY; i++ {
		lines = append(lines, interiorLine(""))
	}
	for _, l := range body {
		lines = append(lines, interiorLine(l))
	}
	for i := 0; i < c.padY; i++ {
		lines = append(lines, interiorLine(""))
	}
	lines = append(lines, border(bl+strings.Repeat(bottomCh, max(0, width-2))+br))
	return limitLines(lines, height)
}

// alignLine pads line on the left so it sits left (default),
// center or right within width visible cells.
func alignLine(line string, width int, align string) string {
	line = truncateVis(line, width)
	gap := width - visWidth(line)
	if gap <= 0 {
		return line
	}
	switch align {
	case "center":
		return strings.Repeat(" ", gap/2) + line
	case "right":
		return strings.Repeat(" ", gap) + line
	default:
		return line
	}
}

// renderNoBorder draws a borderless card: children at the
// very edge (plus any BoxWith padding), bg filling every cell
// of the rectangle including empty lines.
func (c *boxComp) renderNoBorder(ctx *renderCtx, width, height int) []string {
	if width <= 0 || height == 0 {
		return nil
	}
	innerW := max(0, width-2*c.padX)
	innerH := height
	if height > 0 {
		innerH = max(0, height-2*c.padY)
	}
	body := renderColumn(ctx.at(c.padX, c.padY), c.children, innerW, innerH)
	if height > 0 {
		body = limitLines(body, innerH)
		for len(body) < innerH {
			body = append(body, "")
		}
	}
	bgCodes := variantBG(ctx, c.variant, c.bg)
	pad := strings.Repeat(" ", c.padX)
	var lines []string
	add := func(content string) {
		line := padVis(pad+alignLine(content, innerW, c.align)+pad, width)
		if bgCodes != "" {
			line = applySGR(strings.ReplaceAll(line, "\x1b[m", "\x1b[m\x1b["+bgCodes+"m"), bgCodes)
		}
		lines = append(lines, line)
	}
	for i := 0; i < c.padY; i++ {
		add("")
	}
	for _, l := range body {
		add(l)
	}
	for i := 0; i < c.padY; i++ {
		add("")
	}
	return limitLines(lines, height)
}

// ---- interactive components ----

func isInteractive(c Component) bool {
	switch c.(type) {
	case *ListComponent, *InputComponent, *ConfirmComponent, *TableComponent,
		*ChooseComponent, *CheckboxComponent, *TextareaComponent,
		*TabsComponent, *LogComponent, *PromptComponent, *ChatComponent:
		return true
	}
	return false
}

// findOpenModal returns the first open modal in the tree, or
// nil. It descends containers and the active tab; a closed
// modal's children are never searched (they are inert).
func findOpenModal(children []Component) *modalComp {
	for _, c := range children {
		switch v := c.(type) {
		case *modalComp:
			if v.isOpen() {
				return v
			}
		case *boxComp:
			if m := findOpenModal(v.children); m != nil {
				return m
			}
		case *rowComp:
			if m := findOpenModal(v.children); m != nil {
				return m
			}
		case *columnComp:
			if m := findOpenModal(v.children); m != nil {
				return m
			}
		case *formComp:
			if m := findOpenModal(v.fields); m != nil {
				return m
			}
		case *tabComp:
			if m := findOpenModal(v.children); m != nil {
				return m
			}
		case *TabsComponent:
			if t := v.activeTab(); t != nil {
				if m := findOpenModal(t.children); m != nil {
					return m
				}
			}
		case *styledComp:
			if v.child != nil {
				if m := findOpenModal([]Component{v.child}); m != nil {
					return m
				}
			}
		case *propsComp:
			if v.child != nil {
				if m := findOpenModal([]Component{v.child}); m != nil {
					return m
				}
			}
		case *sizedComp:
			if v.child != nil {
				if m := findOpenModal([]Component{v.child}); m != nil {
					return m
				}
			}
		case *alignedComp:
			if v.child != nil {
				if m := findOpenModal([]Component{v.child}); m != nil {
					return m
				}
			}
		}
	}
	return nil
}

// flattenInteractives collects interactive components in Add
// order, descending into containers and wrappers. Rules:
//   - an open modal anywhere makes ONLY its children
//     interactive (the background is inert);
//   - a closed modal contributes nothing;
//   - Tabs contributes itself plus the ACTIVE tab's children;
//   - a Form contributes its fields.
func flattenInteractives(children []Component, out *[]Component) {
	if m := findOpenModal(children); m != nil {
		flattenPlain(m.children, out)
		return
	}
	flattenPlain(children, out)
}

func flattenPlain(children []Component, out *[]Component) {
	for _, c := range children {
		switch v := c.(type) {
		case *boxComp:
			flattenPlain(v.children, out)
		case *rowComp:
			flattenPlain(v.children, out)
		case *columnComp:
			flattenPlain(v.children, out)
		case *formComp:
			flattenPlain(v.fields, out)
		case *TabsComponent:
			*out = append(*out, v)
			if t := v.activeTab(); t != nil {
				flattenPlain(t.children, out)
			}
		case *tabComp:
			flattenPlain(v.children, out)
		case *modalComp:
			// Closed (open handled by flattenInteractives):
			// children are inert. An open modal reached here
			// is nested inside another open modal.
			if v.isOpen() {
				flattenPlain(v.children, out)
			}
		case *styledComp:
			if v.child != nil {
				flattenPlain([]Component{v.child}, out)
			}
		case *propsComp:
			if v.child != nil {
				flattenPlain([]Component{v.child}, out)
			}
		case *sizedComp:
			if v.child != nil {
				flattenPlain([]Component{v.child}, out)
			}
		case *alignedComp:
			if v.child != nil {
				flattenPlain([]Component{v.child}, out)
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
	flattenPlain(children, &flat)
	for _, c := range flat {
		if c == f {
			return true
		}
	}
	return false
}

// findFormOf returns the form containing comp, or nil.
func findFormOf(children []Component, comp Component) *formComp {
	for _, c := range children {
		switch v := c.(type) {
		case *formComp:
			var flat []Component
			flattenPlain(v.fields, &flat)
			for _, f := range flat {
				if f == comp {
					return v
				}
			}
			if f := findFormOf(v.fields, comp); f != nil {
				return f
			}
		case *boxComp:
			if f := findFormOf(v.children, comp); f != nil {
				return f
			}
		case *rowComp:
			if f := findFormOf(v.children, comp); f != nil {
				return f
			}
		case *columnComp:
			if f := findFormOf(v.children, comp); f != nil {
				return f
			}
		case *TabsComponent:
			if t := v.activeTab(); t != nil {
				if f := findFormOf(t.children, comp); f != nil {
					return f
				}
			}
		case *tabComp:
			if f := findFormOf(v.children, comp); f != nil {
				return f
			}
		case *modalComp:
			if v.isOpen() {
				if f := findFormOf(v.children, comp); f != nil {
					return f
				}
			}
		case *styledComp:
			if v.child != nil {
				if f := findFormOf([]Component{v.child}, comp); f != nil {
					return f
				}
			}
		case *propsComp:
			if v.child != nil {
				if f := findFormOf([]Component{v.child}, comp); f != nil {
					return f
				}
			}
		case *sizedComp:
			if v.child != nil {
				if f := findFormOf([]Component{v.child}, comp); f != nil {
					return f
				}
			}
		case *alignedComp:
			if v.child != nil {
				if f := findFormOf([]Component{v.child}, comp); f != nil {
					return f
				}
			}
		}
	}
	return nil
}

// findToast returns the first toast in the tree, or nil.
func findToast(children []Component) *toastComp {
	for _, c := range children {
		switch v := c.(type) {
		case *toastComp:
			return v
		case *boxComp:
			if t := findToast(v.children); t != nil {
				return t
			}
		case *rowComp:
			if t := findToast(v.children); t != nil {
				return t
			}
		case *columnComp:
			if t := findToast(v.children); t != nil {
				return t
			}
		case *formComp:
			if t := findToast(v.fields); t != nil {
				return t
			}
		case *TabsComponent:
			for _, tab := range v.tabs {
				if t := findToast(tab.children); t != nil {
					return t
				}
			}
		case *tabComp:
			if t := findToast(v.children); t != nil {
				return t
			}
		case *modalComp:
			if t := findToast(v.children); t != nil {
				return t
			}
		case *styledComp:
			if v.child != nil {
				if t := findToast([]Component{v.child}); t != nil {
					return t
				}
			}
		case *propsComp:
			if v.child != nil {
				if t := findToast([]Component{v.child}); t != nil {
					return t
				}
			}
		case *sizedComp:
			if v.child != nil {
				if t := findToast([]Component{v.child}); t != nil {
					return t
				}
			}
		case *alignedComp:
			if v.child != nil {
				if t := findToast([]Component{v.child}); t != nil {
					return t
				}
			}
		}
	}
	return nil
}

// ListComponent is a selectable, scrolling list of strings. items is called
// on every render/key so it always reflects current data.
//
// Pressing "/" while the list is focused enters filter mode:
// typing narrows the items (substring, case-insensitive) under
// a "/query" prompt line, enter exits keeping the filter, esc
// exits clearing it. Selection and OnSelect always report the
// ORIGINAL (unfiltered) index.
type ListComponent struct {
	items     func() []string
	selected  int // position in the filtered view
	offset    int // first visible view position
	filter    string
	filtering bool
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

// view returns the original indices currently visible after
// applying the filter.
func (l *ListComponent) view() []int {
	items := l.data()
	idx := make([]int, 0, len(items))
	q := strings.ToLower(l.filter)
	for i, item := range items {
		if q == "" || strings.Contains(strings.ToLower(item), q) {
			idx = append(idx, i)
		}
	}
	return idx
}

// clampView keeps the view selection/offset in range and
// returns the visible original indices.
func (l *ListComponent) clampView() []int {
	idx := l.view()
	if len(idx) == 0 {
		l.selected, l.offset = 0, 0
		return idx
	}
	l.selected = clampInt(l.selected, 0, len(idx)-1)
	return idx
}

func (l *ListComponent) clamp() []string {
	l.clampView()
	return l.data()
}

// Selected returns the selected ORIGINAL index (0 when empty),
// even while a filter narrows the view.
func (l *ListComponent) Selected() int {
	idx := l.clampView()
	if len(idx) == 0 {
		return 0
	}
	return idx[l.selected]
}

// SelectedItem returns the selected item ("" when empty).
func (l *ListComponent) SelectedItem() string {
	items := l.data()
	idx := l.clampView()
	if len(idx) == 0 {
		return ""
	}
	return items[idx[l.selected]]
}

func (l *ListComponent) flex() bool { return true }
func (l *ListComponent) naturalHeight(int) int {
	n := len(l.view())
	if n == 0 {
		n = 1
	}
	if l.filtering || l.filter != "" {
		n++ // "/query" prompt line
	}
	return n
}

func (l *ListComponent) render(ctx *renderCtx, width, height int) []string {
	items := l.data()
	idx := l.clampView()
	if height == 0 || width <= 0 {
		return nil
	}
	focused := ctx != nil && ctx.app != nil && ctx.app.focused() == Component(l)
	var lines []string
	header := 0
	if l.filtering || l.filter != "" {
		header = 1
		prompt := "/" + l.filter
		if l.filtering {
			prompt += "█"
		}
		line := truncateVis(prompt, width)
		if focused {
			line = ctx.accent(line)
		} else {
			line = ctx.dim(line)
		}
		lines = append(lines, line)
	}
	if len(idx) == 0 {
		lines = append(lines, ctx.dim(truncateVis("  (nothing yet)", width)))
		lines = limitLines(lines, height)
		ctx.record(l, width, len(lines), header, 0)
		return lines
	}
	win := height - header
	if win < 0 || win > len(idx) {
		win = len(idx)
	}
	if win < 0 {
		win = 0
	}
	if win > 0 {
		if l.selected < l.offset {
			l.offset = l.selected
		}
		if l.selected >= l.offset+win {
			l.offset = l.selected - win + 1
		}
		l.offset = clampInt(l.offset, 0, max(0, len(idx)-win))
	}
	for i := l.offset; i < l.offset+win && i < len(idx); i++ {
		marker := "  "
		if i == l.selected {
			marker = "> "
		}
		line := truncateVis(marker+items[idx[i]], width)
		if i == l.selected && focused {
			line = ctx.accent(line)
		}
		lines = append(lines, line)
	}
	lines = limitLines(lines, height)
	ctx.record(l, width, len(lines), header, l.offset)
	return lines
}

func (l *ListComponent) move(delta int) {
	idx := l.clampView()
	if len(idx) == 0 {
		return
	}
	l.selected = clampInt(l.selected+delta, 0, len(idx)-1)
}

// setFilter replaces the filter query and resets the view
// selection to the first match.
func (l *ListComponent) setFilter(q string) {
	l.filter = q
	l.selected, l.offset = 0, 0
}

// clearFilter drops the filter, keeping the same item selected.
func (l *ListComponent) clearFilter() {
	orig := l.Selected()
	l.filter = ""
	l.filtering = false
	l.selected = clampInt(orig, 0, max(0, len(l.data())-1))
	l.offset = 0
}

// InputComponent is a single-line text field bound to *value, kept in sync
// on every keystroke. The prompt text is a dim placeholder shown
// only while the field is empty; typed text replaces it.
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
	ctx.record(in, width, 1, 0, 0)
	if v == "" {
		// The prompt text is a placeholder: dim while the
		// field is empty, gone as soon as text is typed
		// (tui 1.3.28; before, it was a "label: " prefix
		// that stayed beside the typed text).
		line := marker
		if focused {
			line = ctx.accent(marker) + applySGR("█", ctx.inputCodes())
		}
		line += ctx.dim(truncateVis(in.prompt, max(0, width-visWidth(line))))
		return []string{truncateVis(line, width)}
	}
	runes := []rune(v)
	display := v
	if focused {
		display = string(runes[:in.cursor]) + "█" + string(runes[in.cursor:])
	}
	avail := width - visWidth(marker)
	if avail < 1 {
		return []string{truncateVis(marker+display, width)}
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
	// Typed text (and the block cursor) always explicit
	// (raw SGR 97 on dark, so profile detection cannot dim
	// it), never dim, focused or not. Plain theme: unstyled.
	styled := applySGR(display, ctx.inputCodes())
	if focused {
		return []string{ctx.accent(marker) + styled}
	}
	return []string{marker + styled}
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
	ctx.record(c, width, 1, 0, 0)
	if ctx != nil && ctx.app != nil && ctx.app.focused() == Component(c) {
		line = ctx.accent(line)
	}
	return []string{line}
}

// TableComponent is a selectable, scrolling table. rows is called on every
// render/key so it always reflects current data.
//
// Pressing "s" while the table is focused cycles sorting:
// none -> column 0 ascending -> column 0 descending ->
// column 1 ascending -> ... -> none. The sorted header shows
// ▲ or ▼. Sorting is stable and numeric-aware; selection
// stays at the same view position (clamped), while Selected
// and OnSelect report the ORIGINAL row index.
type TableComponent struct {
	headers  []string
	rows     func() [][]string
	selected int // position in the (possibly sorted) view
	offset   int
	sortCol  int // -1 = unsorted; set by Table()
	sortAsc  bool
}

func (t *TableComponent) data() [][]string {
	if t.rows == nil {
		return nil
	}
	return t.rows()
}

// view returns original row indices in display order.
func (t *TableComponent) view() []int {
	rows := t.data()
	idx := make([]int, len(rows))
	for i := range idx {
		idx[i] = i
	}
	if t.sortCol < 0 {
		return idx
	}
	cell := func(orig int) string {
		if t.sortCol < len(rows[orig]) {
			return rows[orig][t.sortCol]
		}
		return ""
	}
	sort.SliceStable(idx, func(a, b int) bool {
		ca, cb := cell(idx[a]), cell(idx[b])
		less := false
		if fa, errA := strconv.ParseFloat(strings.TrimSpace(ca), 64); errA == nil {
			if fb, errB := strconv.ParseFloat(strings.TrimSpace(cb), 64); errB == nil {
				less = fa < fb
				if fa == fb {
					return false
				}
				if t.sortAsc {
					return less
				}
				return !less
			}
		}
		less = strings.ToLower(ca) < strings.ToLower(cb)
		if strings.EqualFold(ca, cb) {
			return false
		}
		if t.sortAsc {
			return less
		}
		return !less
	})
	return idx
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

// Selected returns the selected ORIGINAL row index (0 when
// empty), even while the view is sorted.
func (t *TableComponent) Selected() int {
	t.clamp()
	idx := t.view()
	if len(idx) == 0 {
		return 0
	}
	return idx[clampInt(t.selected, 0, len(idx)-1)]
}

// cycleSort advances the sort state (see type comment).
func (t *TableComponent) cycleSort() {
	n := len(t.headers)
	for _, r := range t.data() {
		if len(r) > n {
			n = len(r)
		}
	}
	if n == 0 {
		t.sortCol = -1
		return
	}
	switch {
	case t.sortCol < 0:
		t.sortCol, t.sortAsc = 0, true
	case t.sortAsc:
		t.sortAsc = false
	case t.sortCol+1 < n:
		t.sortCol, t.sortAsc = t.sortCol+1, true
	default:
		t.sortCol = -1
	}
	t.clamp() // selection position kept, clamped
}

func (t *TableComponent) flex() bool { return true }
func (t *TableComponent) naturalHeight(int) int {
	return len(t.data()) + 2 // header + separator
}

// displayHeaders is headers with the sort indicator appended.
func (t *TableComponent) displayHeaders() []string {
	out := make([]string, len(t.headers))
	copy(out, t.headers)
	if t.sortCol >= 0 && t.sortCol < len(out) {
		if t.sortAsc {
			out[t.sortCol] += " ▲"
		} else {
			out[t.sortCol] += " ▼"
		}
	}
	return out
}

func (t *TableComponent) columnWidths(rows [][]string, width int) []int {
	headers := t.displayHeaders()
	n := len(headers)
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
		if i < len(headers) {
			widths[i] = visWidth(headers[i])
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
	idx := t.view()
	widths := t.columnWidths(rows, width)
	header := truncateVis("  "+formatRow(t.displayHeaders(), widths), width)
	if height == 1 {
		ctx.record(t, width, 1, 1, t.offset)
		return []string{applySGR(header, ctx.titleCodes())}
	}
	sepParts := make([]string, len(widths))
	for i, w := range widths {
		sepParts[i] = strings.Repeat("-", w)
	}
	sep := truncateVis("  "+strings.Join(sepParts, "-+-"), width)
	lines := []string{applySGR(header, ctx.titleCodes()), ctx.dim(sep)}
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
	for i := t.offset; i < t.offset+win && i < len(idx); i++ {
		marker := "  "
		if i == t.selected {
			marker = "> "
		}
		line := truncateVis(marker+formatRow(rows[idx[i]], widths), width)
		if i == t.selected && focused {
			line = ctx.accent(line)
		}
		lines = append(lines, line)
	}
	lines = limitLines(lines, height)
	ctx.record(t, width, len(lines), 2, t.offset)
	return lines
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
func (c *progressComp) render(ctx *renderCtx, width, height int) []string {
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
	line := prefix + "[" + ctx.accent(strings.Repeat("█", filled)) +
		ctx.dim(strings.Repeat("-", barW-filled)) + "]" + suffix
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

// parseHex parses "#rrggbb" or "#rgb" into components.
func parseHex(s string) (r, g, b int, ok bool) {
	s = strings.TrimSpace(strings.ToLower(s))
	if !strings.HasPrefix(s, "#") {
		return 0, 0, 0, false
	}
	h := s[1:]
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return int(v >> 16 & 0xff), int(v >> 8 & 0xff), int(v & 0xff), true
}

// fgCode turns one colour word into its foreground SGR
// parameter: a name (red -> "31", brightred -> "91") or a hex
// colour (#ff8800 -> "38;2;255;136;0", truecolor). "" if
// unknown.
func fgCode(word string) string {
	if r, g, b, ok := parseHex(word); ok {
		return fmt.Sprintf("38;2;%d;%d;%d", r, g, b)
	}
	switch strings.ToLower(word) {
	case "black":
		return "30"
	case "red":
		return "31"
	case "green":
		return "32"
	case "yellow":
		return "33"
	case "blue":
		return "34"
	case "magenta", "purple":
		return "35"
	case "cyan":
		return "36"
	case "white":
		return "37"
	case "gray", "grey":
		return "90"
	case "brightred", "pink":
		return "91"
	case "brightgreen":
		return "92"
	case "brightyellow":
		return "93"
	case "brightblue":
		return "94"
	case "brightmagenta":
		return "95"
	case "brightcyan":
		return "96"
	case "brightwhite":
		return "97"
	}
	return ""
}

// styleCodes turns style words (red bold, #ff8800 bold) into
// SGR parameters ("31;1", "38;2;255;136;0;1"). Unknown words
// are ignored.
func styleCodes(style string) string {
	var codes []string
	for _, w := range strings.Fields(strings.ToLower(style)) {
		switch w {
		case "bold":
			codes = append(codes, "1")
		case "dim":
			codes = append(codes, "2")
		case "italic":
			codes = append(codes, "3")
		case "underline":
			codes = append(codes, "4")
		default:
			if c := fgCode(w); c != "" {
				codes = append(codes, c)
			}
		}
	}
	return strings.Join(codes, ";")
}

// bgCode turns a background colour into its SGR parameter:
// a word (blue -> "44", gray -> "100") or a hex colour
// (#171717 -> "48;2;23;23;23"). Unknown gives "".
func bgCode(colour string) string {
	if r, g, b, ok := parseHex(colour); ok {
		return fmt.Sprintf("48;2;%d;%d;%d", r, g, b)
	}
	switch strings.ToLower(strings.TrimSpace(colour)) {
	case "black":
		return "40"
	case "red":
		return "41"
	case "green":
		return "42"
	case "yellow":
		return "43"
	case "blue":
		return "44"
	case "magenta", "purple":
		return "45"
	case "cyan":
		return "46"
	case "white":
		return "47"
	case "gray", "grey":
		return "100"
	case "brightred", "pink":
		return "101"
	case "brightgreen":
		return "102"
	case "brightyellow":
		return "103"
	case "brightblue":
		return "104"
	case "brightmagenta":
		return "105"
	case "brightcyan":
		return "106"
	case "brightwhite":
		return "107"
	}
	return ""
}

// styleColourWord extracts the first colour word (name or
// #hex) from a style string, for components like Badge that
// need the colour itself rather than SGR codes.
func styleColourWord(style string) string {
	for _, w := range strings.Fields(strings.ToLower(style)) {
		if fgCode(w) != "" {
			return w
		}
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
	return &TableComponent{headers: headers, rows: rows, sortCol: -1}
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
	focusComp  Component // identity of the focused component
	savedFocus Component // focus to restore when a modal closes
	theme      string    // ""|dark|light|plain ("" = dark)
	help       bool      // help overlay open
	rects      []rect    // interactive bounds from last Render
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

// Theme sets the colour theme: "dark" (default), "light" or
// "plain". It affects the default foreground, border, dim and
// focus-accent colours. "plain" strips every default colour
// code (no ANSI in titles, footers, focus rings, inputs...);
// explicit user styles (Styled, box colours, badge style,
// divider style, hex colours) are always kept. Unknown names
// are ignored.
func (a *App) Theme(name string) {
	switch strings.ToLower(name) {
	case "dark", "light", "plain":
		a.theme = strings.ToLower(name)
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

// firstTyping returns the index of the first Input/Textarea in
// flat, or -1. Focus starts there so typing works immediately
// instead of going nowhere while an (often empty) list holds
// focus. Tab reaches the rest.
func firstTyping(flat []Component) int {
	for i, c := range flat {
		switch c.(type) {
		case *InputComponent, *TextareaComponent, *PromptComponent:
			return i
		}
	}
	return -1
}

func (a *App) focused() Component {
	flat := a.interactives()
	if len(flat) == 0 {
		return nil
	}
	// Focus is tracked by identity so it survives the
	// interactive set changing (tabs, modal open/close).
	if a.focusComp != nil {
		for i, c := range flat {
			if c == a.focusComp {
				a.focusIdx = i
				return c
			}
		}
	}
	if !a.focusInit {
		a.focusInit = true
		if i := firstTyping(flat); i >= 0 {
			a.focusIdx = i
		}
	} else if a.savedFocus != nil && findOpenModal(a.components) == nil {
		// A modal just closed: restore the focus it replaced.
		restored := false
		for i, c := range flat {
			if c == a.savedFocus {
				a.focusIdx = i
				restored = true
				break
			}
		}
		a.savedFocus = nil
		if !restored {
			if i := firstTyping(flat); i >= 0 {
				a.focusIdx = i
			}
		}
	} else {
		if findOpenModal(a.components) != nil && a.focusComp != nil && a.savedFocus == nil {
			a.savedFocus = a.focusComp
		}
		if i := firstTyping(flat); i >= 0 {
			a.focusIdx = i
		}
	}
	a.focusIdx = clampInt(a.focusIdx, 0, len(flat)-1)
	a.focusComp = flat[a.focusIdx]
	return a.focusComp
}

// setFocus focuses comp if it is currently interactive.
func (a *App) setFocus(comp Component) bool {
	for i, c := range a.interactives() {
		if c == comp {
			a.focusIdx = i
			a.focusComp = comp
			a.focusInit = true
			return true
		}
	}
	return false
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

// typingFocused reports whether printable keys are being
// typed as text right now (input, textarea, list filter).
func typingFocused(focused Component) bool {
	switch f := focused.(type) {
	case *InputComponent, *TextareaComponent, *PromptComponent:
		return true
	case *ListComponent:
		return f.filtering
	}
	return false
}

// HandleKey simulates one key press and reports whether the app
// should exit. It is used by Run internally and by tests.
//
// Order: (1) built-in state change for the focused component
// (typing/selection/toggle/focus cycle); (2) OnKey handlers for
// the key; (3) OnSelect/OnSubmit callbacks from step 1; (4) quit
// decision.
//
// Esc priority: help overlay open -> close it; modal open ->
// close it; list filter mode -> clear the filter; otherwise
// quit. Ctrl+c always quits. "?" toggles the help overlay
// unless typing. q quits unless typing in an input, textarea
// or list filter, where it is typed. While typing, printable
// characters are consumed as text and do not fire OnKey
// handlers; special keys (enter, tab, esc, arrows,
// backspace...) still do. The "/" that opens list filtering
// and the "?" that opens help are likewise consumed.
func (a *App) HandleKey(key string) bool {
	key = normalizeKey(key)
	focused := a.focused()
	typing := typingFocused(focused)

	if key == "ctrl+c" {
		a.fireOnKey(key)
		a.quit = true
		return true
	}
	if key == "esc" {
		a.fireOnKey(key)
		switch {
		case a.help:
			a.help = false
		case findOpenModal(a.components) != nil:
			m := findOpenModal(a.components)
			*m.show = false
		default:
			if list, ok := focused.(*ListComponent); ok && list.filtering {
				list.clearFilter()
			} else {
				a.quit = true
				return true
			}
		}
		return false
	}
	if a.help {
		if key == "?" {
			a.help = false
		}
		return false // help swallows other keys
	}
	if key == "?" && !typing {
		a.help = true
		return false
	}

	var selectCb func()
	var submitCb func()
	quit := false
	consumed := false // printable consumed without typing ("/" filter)

	if list, ok := focused.(*ListComponent); ok && list.filtering {
		switch key {
		case "enter":
			list.filtering = false // keep the filter
		case "backspace":
			r := []rune(list.filter)
			if len(r) > 0 {
				list.setFilter(string(r[:len(r)-1]))
			}
		case "up":
			list.move(-1)
		case "down":
			list.move(1)
		case "pgup":
			list.move(-10)
		case "pgdown":
			list.move(10)
		case "tab", "shift+tab":
			list.filtering = false // keep filter, cycle below
		case "space":
			list.setFilter(list.filter + " ")
		default:
			if isPrintable(key) {
				list.setFilter(list.filter + key)
			}
		}
	} else {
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
				if n := len(f.view()); n > 0 {
					f.selected = n - 1
				}
			case "/":
				f.filtering = true
				consumed = true
			case "enter", "space":
				if len(f.view()) > 0 {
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
			case "s":
				f.cycleSort()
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
		case *ChooseComponent:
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
				if idx, item, ok := f.pick(); ok {
					selectCb = func() { a.fireOnSelect(idx, item) }
				}
			}
		case *CheckboxComponent:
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
			case "space":
				f.toggle()
			case "enter":
				items := f.clamp()
				if len(items) > 0 {
					idx, item := f.selected, items[f.selected]
					selectCb = func() { a.fireOnSelect(idx, item) }
				}
			}
		case *TabsComponent:
			switch key {
			case "left", "h":
				f.switchBy(-1)
			case "right", "l":
				f.switchBy(1)
			}
		case *LogComponent:
			switch key {
			case "up", "k":
				f.scrollBy(-1, f.win)
			case "down", "j":
				f.scrollBy(1, f.win)
			case "pgup":
				f.scrollBy(-10, f.win)
			case "pgdown":
				f.scrollBy(10, f.win)
			case "home", "g":
				f.scrollToTop()
			case "end", "G":
				f.scrollToBottom()
			}
		case *ChatComponent:
			switch key {
			case "up", "k":
				f.scrollBy(-1, f.win)
			case "down", "j":
				f.scrollBy(1, f.win)
			case "pgup":
				f.scrollBy(-10, f.win)
			case "pgdown":
				f.scrollBy(10, f.win)
			case "home", "g":
				f.scrollToTop()
			case "end", "G":
				f.scrollToBottom()
			}
		case *TextareaComponent:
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
			case "up":
				f.moveVertical(-1)
			case "down":
				f.moveVertical(1)
			case "home", "ctrl+a":
				v := []rune(f.sync())
				for f.cursor > 0 && v[f.cursor-1] != '\n' {
					f.cursor--
				}
			case "end", "ctrl+e":
				v := []rune(f.sync())
				for f.cursor < len(v) && v[f.cursor] != '\n' {
					f.cursor++
				}
			case "ctrl+u":
				f.cursor = 0
				f.set("")
			case "enter":
				f.insert("\n") // newline, never submit
			case "space":
				f.insert(" ")
			default:
				if isPrintable(key) {
					f.insert(key)
				}
			}
		case *PromptComponent:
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
			case "up":
				f.moveVertical(-1)
			case "down":
				f.moveVertical(1)
			case "home", "ctrl+a":
				v := []rune(f.sync())
				for f.cursor > 0 && v[f.cursor-1] != '\n' {
					f.cursor--
				}
			case "end", "ctrl+e":
				v := []rune(f.sync())
				for f.cursor < len(v) && v[f.cursor] != '\n' {
					f.cursor++
				}
			case "ctrl+u":
				f.cursor = 0
				f.set("")
			case "shift+enter", "alt+enter":
				f.insert("\n") // newline, never submit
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
				if form := findFormOf(a.components, f); form != nil {
					fields := form.fieldList()
					idx := -1
					for i, field := range fields {
						if field == Component(f) {
							idx = i
							break
						}
					}
					if idx >= 0 && idx < len(fields)-1 {
						a.setFocus(fields[idx+1])
					} else {
						title := form.title
						submitCb = func() { a.fireOnSubmit(title) }
					}
				} else {
					val := f.sync()
					submitCb = func() { a.fireOnSubmit(val) }
				}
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

	if key == "q" && !typing {
		quit = true
	}

	// OnKey handlers: suppressed only for printable characters
	// consumed as text (or to open the filter).
	if !consumed && !(typing && (key == "space" || isPrintable(key))) {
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

// HandleMouse simulates one mouse event at cell (x, y) and
// reports whether it was handled. button is "left" ("" also
// counts as left); wheel is -1 for wheel-up, +1 for
// wheel-down (larger magnitudes scroll further), 0 for a
// click. It uses the interactive rects recorded by the last
// Render, so render first (Run renders continuously).
//
// A click focuses the interactive component under the cursor
// and selects the clicked list/table row; clicking a choose
// row also picks it (sets *value, fires OnSelect), clicking a
// checkbox row toggles it, clicking a tab label switches to
// that tab, clicking an input/textarea/confirm/log just
// focuses it. Wheel scrolls the list/table/choose/checkbox/
// log under the cursor, or the focused one. While a modal is
// open only its children respond; a click closes the help
// overlay.
func (a *App) HandleMouse(x, y int, button string, wheel int) bool {
	if a.help {
		if wheel == 0 {
			a.help = false
			return true
		}
		return false
	}
	if wheel != 0 {
		target := a.rectAt(x, y)
		if target == nil || !scrollable(target.comp) {
			if f := a.focused(); f != nil && scrollable(f) {
				target = &rect{comp: f}
			} else {
				return false
			}
		}
		if !a.isInteractiveNow(target.comp) {
			return false
		}
		switch c := target.comp.(type) {
		case *ListComponent:
			c.move(wheel)
		case *TableComponent:
			c.move(wheel)
		case *ChooseComponent:
			c.move(wheel)
		case *CheckboxComponent:
			c.move(wheel)
		case *LogComponent:
			c.scrollBy(wheel, c.win)
		case *ChatComponent:
			c.scrollBy(wheel, c.win)
		}
		return true
	}
	if button != "" && button != "left" {
		return false
	}
	r := a.rectAt(x, y)
	if r == nil || !a.isInteractiveNow(r.comp) {
		return false
	}
	a.setFocus(r.comp)
	row := y - r.y - r.header
	switch c := r.comp.(type) {
	case *ListComponent:
		if row >= 0 {
			if n := len(c.view()); n > 0 {
				c.selected = clampInt(r.start+row, 0, n-1)
			}
		}
	case *TableComponent:
		if row >= 0 {
			if n := len(c.data()); n > 0 {
				c.selected = clampInt(r.start+row, 0, n-1)
			}
		}
	case *ChooseComponent:
		if row >= 0 {
			if n := len(c.data()); n > 0 {
				c.selected = clampInt(r.start+row, 0, n-1)
				if idx, item, ok := c.pick(); ok {
					a.fireOnSelect(idx, item)
				}
			}
		}
	case *CheckboxComponent:
		if row >= 0 {
			if n := len(c.data()); n > 0 {
				c.selected = clampInt(r.start+row, 0, n-1)
				c.toggle()
			}
		}
	case *TabsComponent:
		for i, span := range c.spans {
			if x-r.x >= span[0] && x-r.x < span[1] {
				c.active = i
				break
			}
		}
	}
	return true
}

func scrollable(c Component) bool {
	switch c.(type) {
	case *ListComponent, *TableComponent, *ChooseComponent,
		*CheckboxComponent, *LogComponent, *ChatComponent:
		return true
	}
	return false
}

// rectAt returns the topmost (last recorded) rect containing
// (x, y), or nil.
func (a *App) rectAt(x, y int) *rect {
	for i := len(a.rects) - 1; i >= 0; i-- {
		r := &a.rects[i]
		if x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h {
			return r
		}
	}
	return nil
}

func (a *App) isInteractiveNow(comp Component) bool {
	for _, c := range a.interactives() {
		if c == comp {
			return true
		}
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
	a.focused() // sync focusIdx with focusComp
	a.focusIdx = ((a.focusIdx+delta)%len(flat) + len(flat)) % len(flat)
	a.focusComp = flat[a.focusIdx]
	a.focusInit = true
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
// exactly height lines (when height > 0), each exactly width
// visible cells: the frame paints the full terminal, padding
// short lines and empty bottom rows with the screen
// background, so no unpainted margin shows on the right or
// bottom at any terminal size. Resizing re-renders at the new
// size. The app name is not displayed (it is the
// window title only); a Title component shows a heading.
// Top-level Footer/StatusBar components pin to the bottom and
// are optional. An open modal and the help overlay draw
// centered over a dimmed background; a toast draws at the
// bottom-right. Rendering records interactive rects for
// HandleMouse and may clear an expired toast message.
// isPinned reports whether a top-level component pins to the
// bottom row: footer, status and statusbar, possibly wrapped
// in utility props or a size.
func isPinned(c Component) bool {
	switch v := c.(type) {
	case *footerComp, *statusBarComp, *statusbarComp:
		return true
	case *propsComp:
		return isPinned(v.child)
	case *sizedComp:
		return isPinned(v.child)
	case *styledComp:
		return isPinned(v.child)
	case *alignedComp:
		return isPinned(v.child)
	}
	return false
}

func (a *App) Render(width, height int) string {
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}
	a.width, a.height = width, height
	a.rects = a.rects[:0]
	ctx := &renderCtx{app: a}

	var body, pinned []Component
	for _, c := range a.components {
		if isPinned(c) {
			pinned = append(pinned, c)
		} else {
			body = append(body, c)
		}
	}

	footerH := min(len(pinned), height)
	bodyH := height - footerH
	bodyLines := renderColumn(ctx, body, width, bodyH)
	lines := append([]string{}, bodyLines...)
	for len(lines) < bodyH {
		lines = append(lines, "")
	}
	if footerH > 0 {
		lines = append(lines, renderColumn(ctx.at(0, bodyH), pinned, width, footerH)...)
	}
	lines = limitLines(lines, height)
	for len(lines) < height {
		lines = append(lines, "")
	}
	for i := range lines {
		lines[i] = truncateVis(lines[i], width)
	}

	// Overlays, bottom to top: toast, modal, help.
	if toast := findToast(a.components); toast != nil {
		if msg := toast.current(a); msg != "" {
			pill := " " + msg + " "
			if visWidth(pill) > width {
				pill = truncateVis(pill, width)
			}
			codes := "1;30;46"
			if a.theme == "light" {
				codes = "1;97;44"
			}
			if a.theme != "plain" {
				pill = applySGR(pill, codes)
			}
			x := max(0, width-visWidth(pill)-1)
			y := max(0, height-2)
			overlayLines(lines, []string{pill}, x, y, width, "")
		}
	}
	if modal := findOpenModal(a.components); modal != nil {
		boxW := clampInt(width*3/5, min(24, width), max(2, width-2))
		innerW := max(0, boxW-4)
		boxH := clampInt(childrenNatural(modal.children, innerW)+2, min(3, height), height)
		x := max(0, (width-boxW)/2)
		y := max(0, (height-boxH)/2)
		box := &boxComp{title: modal.title, children: modal.children, padX: 1}
		boxLines := box.render(ctx.at(x, y), boxW, boxH)
		overlayLines(lines, boxLines, x, y, width, ctx.dimCodes())
	}
	if a.help {
		helpLines := []string{
			"tab / shift+tab   move focus",
			"up/down, j/k      move selection",
			"left/right, h/l   switch tab / confirm",
			"enter             select / submit",
			"shift+enter       new line in prompt",
			"space             toggle checkbox / pick",
			"/                 filter list",
			"s                 sort table",
			"?                 this help",
			"esc               close / quit",
			"q                 quit",
		}
		children := make([]Component, len(helpLines))
		for i, l := range helpLines {
			children[i] = Text(l)
		}
		boxW := clampInt(44, min(24, width), max(2, width-2))
		boxH := clampInt(len(helpLines)+2, min(3, height), height)
		x := max(0, (width-boxW)/2)
		y := max(0, (height-boxH)/2)
		box := &boxComp{title: "Keys", children: children, padX: 1}
		boxLines := box.render(ctx.at(x, y), boxW, boxH)
		overlayLines(lines, boxLines, x, y, width, ctx.dimCodes())
	}
	// Full-frame paint: exactly height lines, each exactly
	// width cells, padding painted with the screen
	// background. Done after overlays so spliced lines are
	// covered too.
	lines = limitLines(lines, height)
	for len(lines) < height {
		lines = append(lines, "")
	}
	for i := range lines {
		lines[i] = padFrameLine(lines[i], width, ctx.screenBgCodes())
	}
	return strings.Join(lines, "\n")
}

// overlayLines splices box lines into screen lines at (x, y).
// When dimCodes is non-empty the background is dimmed first
// (its own styling stripped, theme dim applied); with "" the
// background outside the box is left untouched.
func overlayLines(lines, box []string, x, y, width int, dimCodes string) {
	if dimCodes != "" {
		for i, l := range lines {
			plain := stripANSI(l)
			if strings.TrimSpace(plain) != "" {
				lines[i] = applySGR(plain, dimCodes)
			} else {
				lines[i] = plain
			}
		}
	}
	for i, bl := range box {
		yy := y + i
		if yy < 0 || yy >= len(lines) {
			continue
		}
		plain := []rune(padVis(stripANSI(lines[yy]), width))
		bw := visWidth(bl)
		left := ""
		if x > 0 {
			left = string(plain[:min(x, len(plain))])
		}
		right := ""
		if x+bw < len(plain) {
			right = string(plain[x+bw:])
		}
		if dimCodes != "" {
			if strings.TrimSpace(left) != "" {
				left = applySGR(left, dimCodes)
			}
			if strings.TrimSpace(right) != "" {
				right = applySGR(right, dimCodes)
			}
		} else {
			// Keep the original background styling outside
			// the box only when it is plain text there;
			// splicing into styled text would corrupt it,
			// so fall back to the plain segments.
			left = strings.TrimRight(left, " ")
			if left != "" {
				left = padVis(left, x)
			} else if x > 0 {
				left = strings.Repeat(" ", x)
			}
		}
		lines[yy] = truncateVis(left+bl+right, width)
	}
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
	case tea.MouseClickMsg:
		if msg.Button == tea.MouseLeft {
			m.app.HandleMouse(msg.X, msg.Y, "left", 0)
		}
	case tea.MouseWheelMsg:
		switch msg.Button {
		case tea.MouseWheelUp:
			m.app.HandleMouse(msg.X, msg.Y, "", -1)
		case tea.MouseWheelDown:
			m.app.HandleMouse(msg.X, msg.Y, "", 1)
		}
	}
	return m, nil
}

func (m model) View() tea.View {
	v := tea.NewView(m.app.Render(m.app.width, m.app.height))
	v.AltScreen = true // alternate screen; restored on quit
	v.WindowTitle = m.app.name
	v.MouseMode = tea.MouseModeCellMotion // clicks + wheel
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
