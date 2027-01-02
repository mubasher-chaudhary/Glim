package tui

// Second batch of components: live badge, divider, spacer,
// alignment, choose/checkbox menus, textarea, tabs, modal,
// toast, form and log view. Same rules as tui.go: raw SGR
// styling (deterministic headlessly), theme-aware defaults,
// mouse rects recorded during render.

import (
	"strings"
	"unicode/utf8"
)

// ---- badge / divider / spacer / aligned ----

type badgeComp struct {
	text  string
	fn    func() string
	style string
}

// Badge is a pill label like [ NEW ], filled with the style
// colour (a name or #rrggbb) and a contrasting foreground.
// With no style colour it uses the theme accent; on the plain
// theme with no explicit style it renders unstyled.
func Badge(text string, style string) Component {
	return &badgeComp{text: text, style: style}
}

// BadgeFn is Badge with live text, re-read on every render.
func BadgeFn(fn func() string, style string) Component {
	return &badgeComp{fn: fn, style: style}
}

func (c *badgeComp) flex() bool            { return false }
func (c *badgeComp) naturalHeight(int) int { return 1 }
func (c *badgeComp) value() string {
	if c.fn != nil {
		return c.fn()
	}
	return c.text
}

func (c *badgeComp) render(ctx *renderCtx, width, height int) []string {
	if height == 0 || width <= 0 {
		return nil
	}
	label := "[ " + c.value() + " ]"
	label = truncateVis(label, width)
	colour := styleColourWord(c.style)
	if colour == "" {
		if ctx.themeName() == "plain" {
			return []string{label}
		}
		// Theme accent pill: cyan bg on dark, blue on light.
		bg, fg := "46", "30"
		if ctx.themeName() == "light" {
			bg, fg = "44", "97"
		}
		return []string{applySGR(label, "1;"+fg+";"+bg)}
	}
	bg := bgCode(colour)
	// Contrasting foreground: black on light colours, bright
	// white on dark ones.
	fg := "97"
	if r, g, b, ok := parseHex(colour); ok {
		if 0.299*float64(r)+0.587*float64(g)+0.114*float64(b) > 150 {
			fg = "30"
		}
	} else {
		switch colour {
		case "yellow", "cyan", "white", "gray", "grey",
			"brightgreen", "brightyellow", "brightcyan", "brightwhite", "pink":
			fg = "30"
		}
	}
	codes := "1;" + fg
	if bg != "" {
		codes += ";" + bg
	}
	// Extra style words (bold/underline/...) ride along.
	if extra := styleCodes(c.style); extra != "" {
		// Drop the colour itself; it is already the bg.
		var keep []string
		for _, code := range strings.Split(extra, ";") {
			if code != fgCode(colour) {
				keep = append(keep, code)
			}
		}
		// Truecolor fg is several parameters; rebuild simply:
		if strings.HasPrefix(colour, "#") {
			keep = nil
			for _, w := range strings.Fields(strings.ToLower(c.style)) {
				switch w {
				case "bold":
					keep = append(keep, "1")
				case "underline":
					keep = append(keep, "4")
				case "italic":
					keep = append(keep, "3")
				}
			}
		}
		if len(keep) > 0 {
			codes += ";" + strings.Join(keep, ";")
		}
	}
	return []string{applySGR(label, codes)}
}

type dividerComp struct{ style string }

// Divider is a full-width horizontal rule (────). Style may be
// "" (theme dim) or style words / a #hex colour.
func Divider(style string) Component { return &dividerComp{style} }
func (c *dividerComp) flex() bool    { return false }
func (c *dividerComp) naturalHeight(int) int {
	return 1
}
func (c *dividerComp) render(ctx *renderCtx, width, height int) []string {
	if height == 0 || width <= 0 {
		return nil
	}
	line := strings.Repeat("─", width)
	if codes := styleCodes(c.style); codes != "" {
		return []string{applySGR(line, codes)}
	}
	return []string{ctx.dim(line)}
}

type spacerComp struct{ lines int }

// Spacer is n blank lines of vertical space.
func Spacer(lines int) Component { return &spacerComp{max(0, lines)} }
func (c *spacerComp) flex() bool { return false }
func (c *spacerComp) naturalHeight(int) int {
	return c.lines
}
func (c *spacerComp) render(_ *renderCtx, width, height int) []string {
	n := c.lines
	if height >= 0 && n > height {
		n = height
	}
	return make([]string, n)
}

type alignedComp struct {
	child Component
	align string
}

// Aligned aligns each rendered line of child within the
// available width: "left" (default), "center" or "right".
func Aligned(child Component, align string) Component {
	return &alignedComp{child: child, align: strings.ToLower(align)}
}
func (c *alignedComp) flex() bool { return c.child != nil && c.child.flex() }
func (c *alignedComp) naturalHeight(width int) int {
	if c.child == nil {
		return 0
	}
	return c.child.naturalHeight(width)
}
func (c *alignedComp) render(ctx *renderCtx, width, height int) []string {
	if c.child == nil {
		return nil
	}
	before := 0
	if ctx != nil && ctx.app != nil {
		before = len(ctx.app.rects)
	}
	lines := c.child.render(ctx, width, height)
	pads := make([]int, len(lines))
	for i, l := range lines {
		aligned := alignLine(l, width, c.align)
		pads[i] = visWidth(aligned) - visWidth(truncateVis(l, width))
		lines[i] = aligned
	}
	// Shift mouse rects recorded by the child by the pad of
	// the line each rect starts on.
	if ctx != nil && ctx.app != nil {
		for i := before; i < len(ctx.app.rects); i++ {
			row := ctx.app.rects[i].y - ctx.y
			if row >= 0 && row < len(pads) {
				ctx.app.rects[i].x += pads[row]
			}
		}
	}
	return lines
}

// ---- choose (single-select menu) ----

// ChooseComponent is a radio-style menu bound to *value.
// Arrows or j/k move, enter or space sets *value to the
// highlighted item and fires OnSelect(index, item). The chosen
// item shows ●, the rest ○; the highlighted row is the focus
// ring (accent + ">").
type ChooseComponent struct {
	items    func() []string
	value    *string
	selected int
	offset   int
}

// Choose creates a single-select menu bound to *value.
func Choose(items func() []string, value *string) *ChooseComponent {
	c := &ChooseComponent{items: items, value: value}
	if value != nil {
		for i, item := range c.data() {
			if item == *value {
				c.selected = i
				break
			}
		}
	}
	return c
}

func (c *ChooseComponent) data() []string {
	if c.items == nil {
		return nil
	}
	return c.items()
}

func (c *ChooseComponent) clamp() []string {
	items := c.data()
	if len(items) == 0 {
		c.selected, c.offset = 0, 0
		return items
	}
	c.selected = clampInt(c.selected, 0, len(items)-1)
	return items
}

// Selected returns the highlighted index (0 when empty).
func (c *ChooseComponent) Selected() int { c.clamp(); return c.selected }

func (c *ChooseComponent) flex() bool { return true }
func (c *ChooseComponent) naturalHeight(int) int {
	if n := len(c.data()); n > 0 {
		return n
	}
	return 1
}

func (c *ChooseComponent) render(ctx *renderCtx, width, height int) []string {
	items := c.clamp()
	if height == 0 || width <= 0 {
		return nil
	}
	if len(items) == 0 {
		lines := []string{ctx.dim(truncateVis("  (nothing yet)", width))}
		ctx.record(c, width, 1, 0, 0)
		return lines
	}
	win := height
	if win < 0 || win > len(items) {
		win = len(items)
	}
	if c.selected < c.offset {
		c.offset = c.selected
	}
	if c.selected >= c.offset+win {
		c.offset = c.selected - win + 1
	}
	c.offset = clampInt(c.offset, 0, max(0, len(items)-win))
	focused := ctx != nil && ctx.app != nil && ctx.app.focused() == Component(c)
	current := ""
	if c.value != nil {
		current = *c.value
	}
	var lines []string
	for i := c.offset; i < c.offset+win && i < len(items); i++ {
		marker, radio := "  ", "○ "
		if i == c.selected {
			marker = "> "
		}
		if items[i] == current {
			radio = "● "
		}
		line := truncateVis(marker+radio+items[i], width)
		if i == c.selected && focused {
			line = ctx.accent(line)
		}
		lines = append(lines, line)
	}
	lines = limitLines(lines, height)
	ctx.record(c, width, len(lines), 0, c.offset)
	return lines
}

func (c *ChooseComponent) move(delta int) {
	items := c.clamp()
	if len(items) == 0 {
		return
	}
	c.selected = clampInt(c.selected+delta, 0, len(items)-1)
}

// pick sets *value to the highlighted item.
func (c *ChooseComponent) pick() (int, string, bool) {
	items := c.clamp()
	if len(items) == 0 {
		return 0, "", false
	}
	if c.value != nil {
		*c.value = items[c.selected]
	}
	return c.selected, items[c.selected], true
}

// ---- checkboxes (multi-select) ----

// CheckboxComponent is a multi-select list bound to *picked.
// Arrows or j/k move, space toggles the highlighted item
// ([x] / [ ]); *picked is rewritten in item order after every
// toggle. Enter does NOT toggle: it fires OnSelect(index,
// item) for the highlighted row, so an app can treat enter as
// "confirm this row" while space builds the picked set.
type CheckboxComponent struct {
	items    func() []string
	picked   *[]string
	selected int
	offset   int
}

// Checkboxes creates a multi-select list bound to *picked.
func Checkboxes(items func() []string, picked *[]string) *CheckboxComponent {
	return &CheckboxComponent{items: items, picked: picked}
}

func (c *CheckboxComponent) data() []string {
	if c.items == nil {
		return nil
	}
	return c.items()
}

func (c *CheckboxComponent) clamp() []string {
	items := c.data()
	if len(items) == 0 {
		c.selected, c.offset = 0, 0
		return items
	}
	c.selected = clampInt(c.selected, 0, len(items)-1)
	return items
}

// Selected returns the highlighted index (0 when empty).
func (c *CheckboxComponent) Selected() int { c.clamp(); return c.selected }

func (c *CheckboxComponent) isPicked(item string) bool {
	if c.picked == nil {
		return false
	}
	for _, p := range *c.picked {
		if p == item {
			return true
		}
	}
	return false
}

// toggle flips the highlighted item and rewrites *picked in
// item order (duplicates in items collapse to one entry).
func (c *CheckboxComponent) toggle() {
	items := c.clamp()
	if len(items) == 0 || c.picked == nil {
		return
	}
	target := items[c.selected]
	set := map[string]bool{}
	for _, p := range *c.picked {
		set[p] = true
	}
	set[target] = !set[target]
	var out []string
	seen := map[string]bool{}
	for _, item := range items {
		if set[item] && !seen[item] {
			out = append(out, item)
			seen[item] = true
		}
	}
	*c.picked = out
}

func (c *CheckboxComponent) flex() bool { return true }
func (c *CheckboxComponent) naturalHeight(int) int {
	if n := len(c.data()); n > 0 {
		return n
	}
	return 1
}

func (c *CheckboxComponent) render(ctx *renderCtx, width, height int) []string {
	items := c.clamp()
	if height == 0 || width <= 0 {
		return nil
	}
	if len(items) == 0 {
		ctx.record(c, width, 1, 0, 0)
		return []string{ctx.dim(truncateVis("  (nothing yet)", width))}
	}
	win := height
	if win < 0 || win > len(items) {
		win = len(items)
	}
	if c.selected < c.offset {
		c.offset = c.selected
	}
	if c.selected >= c.offset+win {
		c.offset = c.selected - win + 1
	}
	c.offset = clampInt(c.offset, 0, max(0, len(items)-win))
	focused := ctx != nil && ctx.app != nil && ctx.app.focused() == Component(c)
	var lines []string
	for i := c.offset; i < c.offset+win && i < len(items); i++ {
		marker, box := "  ", "[ ] "
		if i == c.selected {
			marker = "> "
		}
		if c.isPicked(items[i]) {
			box = "[x] "
		}
		line := truncateVis(marker+box+items[i], width)
		if i == c.selected && focused {
			line = ctx.accent(line)
		}
		lines = append(lines, line)
	}
	lines = limitLines(lines, height)
	ctx.record(c, width, len(lines), 0, c.offset)
	return lines
}

func (c *CheckboxComponent) move(delta int) {
	items := c.clamp()
	if len(items) == 0 {
		return
	}
	c.selected = clampInt(c.selected+delta, 0, len(items)-1)
}

// ---- textarea ----

// TextareaComponent is a multiline text field bound to
// *value, kept in sync on every keystroke. Enter inserts a
// newline (it does not submit); tab moves focus (handled by
// the app). Typing, backspace/delete and arrow keys edit;
// up/down move between lines keeping the column where
// possible. It renders ~5 flexible body lines with a block
// cursor and a focus bar; the prompt text is a dim placeholder
// inside the body while the field is empty.
type TextareaComponent struct {
	prompt string
	value  *string
	cursor int // in runes, newlines included
	last   string
	offset int // first visible body line
}

// Textarea creates a multiline field bound to *value.
func Textarea(prompt string, value *string) *TextareaComponent {
	t := &TextareaComponent{prompt: prompt, value: value}
	t.sync()
	return t
}

func (t *TextareaComponent) sync() string {
	if t.value == nil {
		return ""
	}
	v := *t.value
	if v != t.last {
		t.cursor = utf8.RuneCountInString(v)
		t.last = v
	}
	t.cursor = clampInt(t.cursor, 0, utf8.RuneCountInString(v))
	return v
}

func (t *TextareaComponent) set(v string) {
	if t.value != nil {
		*t.value = v
	}
	t.last = v
}

func (t *TextareaComponent) flex() bool { return true }
func (t *TextareaComponent) naturalHeight(int) int {
	return 5
}

func (t *TextareaComponent) render(ctx *renderCtx, width, height int) []string {
	if height == 0 || width <= 0 {
		return nil
	}
	v := t.sync()
	focused := ctx != nil && ctx.app != nil && ctx.app.focused() == Component(t)
	var lines []string
	bodyH := height
	if bodyH < 0 {
		bodyH = 5
	}
	bar := "  "
	if focused {
		bar = ctx.accent("▎") + " "
	}
	innerW := max(0, width-2)
	if v == "" {
		// Placeholder, like Input: dim prompt text inside the
		// body while empty, gone once typing starts (no
		// header label line any more).
		first := ""
		if focused {
			first = applySGR("█", ctx.inputCodes())
		}
		first += ctx.dim(truncateVis(t.prompt, max(0, innerW-visWidth(first))))
		lines = append(lines, bar+first)
		for len(lines) < bodyH {
			lines = append(lines, bar)
		}
		lines = limitLines(lines, height)
		ctx.record(t, width, len(lines), 0, 0)
		return lines
	}
	// Logical lines with the cursor block spliced in.
	runes := []rune(v)
	display := v
	if focused {
		display = string(runes[:t.cursor]) + "█" + string(runes[t.cursor:])
	}
	logical := strings.Split(display, "\n")
	cursorLine := strings.Count(string(runes[:t.cursor]), "\n")
	if bodyH > 0 {
		if cursorLine < t.offset {
			t.offset = cursorLine
		}
		if cursorLine >= t.offset+bodyH {
			t.offset = cursorLine - bodyH + 1
		}
		t.offset = clampInt(t.offset, 0, max(0, len(logical)-1))
	}
	for i := 0; i < bodyH; i++ {
		text := ""
		if t.offset+i < len(logical) {
			text = logical[t.offset+i]
		}
		lines = append(lines, bar+applySGR(truncateVis(text, innerW), ctx.inputCodes()))
	}
	lines = limitLines(lines, height)
	ctx.record(t, width, len(lines), 0, t.offset)
	return lines
}

func (t *TextareaComponent) insert(s string) {
	v := t.sync()
	r := []rune(v)
	ins := []rune(s)
	nr := make([]rune, 0, len(r)+len(ins))
	nr = append(nr, r[:t.cursor]...)
	nr = append(nr, ins...)
	nr = append(nr, r[t.cursor:]...)
	t.cursor += len(ins)
	t.set(string(nr))
}

// moveVertical moves the cursor one logical line up/down,
// keeping the column where the target line allows.
func (t *TextareaComponent) moveVertical(delta int) {
	v := t.sync()
	r := []rune(v)
	// Line starts and cursor line/column.
	line, col, lineStart := 0, 0, 0
	for i := 0; i < t.cursor && i < len(r); i++ {
		if r[i] == '\n' {
			line++
			lineStart = i + 1
		}
	}
	col = t.cursor - lineStart
	lines := strings.Split(v, "\n")
	target := line + delta
	if target < 0 || target >= len(lines) {
		return
	}
	start := 0
	for i := 0; i < target; i++ {
		start += utf8.RuneCountInString(lines[i]) + 1
	}
	t.cursor = start + min(col, utf8.RuneCountInString(lines[target]))
}

// ---- tabs ----

type tabComp struct {
	label    string
	children []Component
}

// Tab is one page of a Tabs group.
func Tab(label string, children ...Component) Component {
	return &tabComp{label: label, children: children}
}
func (c *tabComp) flex() bool { return childrenFlex(c.children) }
func (c *tabComp) naturalHeight(width int) int {
	return childrenNatural(c.children, width)
}
func (c *tabComp) render(ctx *renderCtx, width, height int) []string {
	return renderColumn(ctx, c.children, width, height)
}

// TabsComponent is a tabbed group. The header row shows every
// label with the active one highlighted; when the Tabs itself
// is focused, left/right or h/l switches tabs. Only the
// active tab's children render and are interactive. Tab key
// still cycles focus (into the active page, then onward).
type TabsComponent struct {
	tabs   []*tabComp
	active int
	spans  [][2]int // header label x-spans from last render, for mouse
}

// Tabs creates a tabbed group from Tab components. Non-Tab
// components are wrapped as an unlabelled tab.
func Tabs(tabs ...Component) *TabsComponent {
	t := &TabsComponent{}
	for _, c := range tabs {
		if tab, ok := c.(*tabComp); ok {
			t.tabs = append(t.tabs, tab)
		} else if c != nil {
			t.tabs = append(t.tabs, &tabComp{children: []Component{c}})
		}
	}
	return t
}

func (t *TabsComponent) activeTab() *tabComp {
	if len(t.tabs) == 0 {
		return nil
	}
	t.active = clampInt(t.active, 0, len(t.tabs)-1)
	return t.tabs[t.active]
}

// Active returns the active tab index.
func (t *TabsComponent) Active() int {
	t.activeTab()
	return t.active
}

func (t *TabsComponent) switchBy(delta int) {
	if len(t.tabs) == 0 {
		return
	}
	t.active = ((t.active+delta)%len(t.tabs) + len(t.tabs)) % len(t.tabs)
}

func (t *TabsComponent) flex() bool {
	if tab := t.activeTab(); tab != nil {
		return childrenFlex(tab.children)
	}
	return false
}
func (t *TabsComponent) naturalHeight(width int) int {
	n := 1 // header
	if tab := t.activeTab(); tab != nil {
		n += childrenNatural(tab.children, width)
	}
	return n
}

func (t *TabsComponent) render(ctx *renderCtx, width, height int) []string {
	if height == 0 || width <= 0 {
		return nil
	}
	focused := ctx != nil && ctx.app != nil && ctx.app.focused() == Component(t)
	// Header: active label is an accent pill, others dim;
	// a focused Tabs underlines the header row's active pill
	// via bold accent and shows a leading focus marker.
	var b strings.Builder
	t.spans = t.spans[:0]
	x := 0
	if focused {
		b.WriteString(ctx.accent("▎"))
		x++
	} else {
		b.WriteString(" ")
		x++
	}
	for i, tab := range t.tabs {
		label := " " + tab.label + " "
		start := x
		if i == t.active {
			codes := "1;30;46" // black on cyan
			if ctx.themeName() == "light" {
				codes = "1;97;44"
			}
			if ctx.themeName() == "plain" {
				label = "[" + tab.label + "]"
				b.WriteString(label)
			} else {
				b.WriteString(applySGR(label, codes))
			}
		} else {
			b.WriteString(ctx.dim(label))
		}
		x += visWidth(label)
		t.spans = append(t.spans, [2]int{start, x})
		if i < len(t.tabs)-1 {
			b.WriteString(" ")
			x++
		}
	}
	header := truncateVis(b.String(), width)
	lines := []string{header}
	ctx.record(t, width, 1, 0, 0)
	if height == 1 {
		return lines
	}
	if tab := t.activeTab(); tab != nil {
		bodyH := height - 1
		lines = append(lines, renderColumn(ctx.at(0, 1), tab.children, width, bodyH)...)
	}
	return limitLines(lines, height)
}

// ---- modal ----

type modalComp struct {
	title    string
	show     *bool
	children []Component
}

// Modal is an overlay dialog: while *show is true it renders
// as a centered bordered box over a dimmed background and
// only its children are interactive. Esc closes it (sets
// *show=false) without quitting. It takes no layout space.
func Modal(title string, show *bool, children ...Component) Component {
	return &modalComp{title: title, show: show, children: children}
}

func (m *modalComp) isOpen() bool { return m.show != nil && *m.show }
func (m *modalComp) flex() bool   { return false }
func (m *modalComp) naturalHeight(int) int {
	return 0 // overlay: no layout space
}
func (m *modalComp) render(_ *renderCtx, width, height int) []string {
	return nil // drawn by App.Render as an overlay
}

// ---- toast ----

type toastComp struct {
	message  *string
	seenMsg  string
	seenTick int
	seen     bool
}

// Toast shows *message as a pill at the bottom-right while it
// is non-empty, and auto-clears *message after ~3 seconds
// (30 app ticks of 100ms from when the message was first
// seen rendering; Render may mutate *message). Setting a new
// message restarts the timer. It takes no layout space.
func Toast(message *string) Component {
	return &toastComp{message: message}
}

func (t *toastComp) flex() bool            { return false }
func (t *toastComp) naturalHeight(int) int { return 0 }
func (t *toastComp) render(_ *renderCtx, width, height int) []string {
	return nil // drawn by App.Render as an overlay
}

// current returns the message to display, applying the
// auto-clear timer against the app tick.
func (t *toastComp) current(app *App) string {
	if t.message == nil || *t.message == "" {
		t.seen = false
		t.seenMsg = ""
		return ""
	}
	msg := *t.message
	if !t.seen || msg != t.seenMsg {
		t.seen, t.seenMsg, t.seenTick = true, msg, app.tick
		return msg
	}
	if app.tick-t.seenTick >= 30 { // ~3s at 100ms ticks
		*t.message = ""
		t.seen = false
		t.seenMsg = ""
		return ""
	}
	return msg
}

// ---- form ----

type formComp struct {
	title  string
	fields []Component
}

// Form is a titled bordered group of fields (Inputs). Enter
// in a field moves focus to the next field; enter in the last
// field fires OnSubmit with the form title. The border takes
// the theme accent while any field is focused.
func Form(title string, fields ...Component) Component {
	return &formComp{title: title, fields: fields}
}

func (f *formComp) flex() bool { return childrenFlex(f.fields) }
func (f *formComp) naturalHeight(width int) int {
	return childrenNatural(f.fields, max(0, width-4)) + 2
}
func (f *formComp) render(ctx *renderCtx, width, height int) []string {
	box := &boxComp{title: f.title, children: f.fields, padX: 1}
	return box.render(ctx, width, height)
}

// fieldList is the form's interactive fields in order.
func (f *formComp) fieldList() []Component {
	var out []Component
	flattenPlain(f.fields, &out)
	return out
}

// ---- log view ----

// LogComponent is a scrollable, flex-height log. It follows
// the bottom as new lines arrive unless the user has scrolled
// up (up/k, pgup, mouse wheel); scrolling back to the bottom
// (down/j, pgdown, end/G) resumes following.
type LogComponent struct {
	lines  func() []string
	offset int
	follow bool
	win    int // last rendered height, for key scrolling
}

// LogView creates a scrollable log view.
func LogView(lines func() []string) *LogComponent {
	return &LogComponent{lines: lines, follow: true}
}

func (l *LogComponent) data() []string {
	if l.lines == nil {
		return nil
	}
	return l.lines()
}

func (l *LogComponent) flex() bool { return true }
func (l *LogComponent) naturalHeight(int) int {
	n := len(l.data())
	if n < 1 {
		n = 1
	}
	if n > 10 {
		n = 10
	}
	return n
}

func (l *LogComponent) render(ctx *renderCtx, width, height int) []string {
	if height == 0 || width <= 0 {
		return nil
	}
	all := l.data()
	win := height
	if win > 0 {
		l.win = win
	}
	if win < 0 {
		win = max(1, min(10, len(all)))
	}
	maxOffset := max(0, len(all)-win)
	if l.follow {
		l.offset = maxOffset
	}
	l.offset = clampInt(l.offset, 0, maxOffset)
	focused := ctx != nil && ctx.app != nil && ctx.app.focused() == Component(l)
	bar := "  "
	if focused {
		bar = ctx.accent("▎") + " "
	}
	innerW := max(0, width-2)
	var lines []string
	for i := 0; i < win; i++ {
		text := ""
		if l.offset+i < len(all) {
			text = all[l.offset+i]
		}
		lines = append(lines, bar+truncateVis(text, innerW))
	}
	lines = limitLines(lines, height)
	ctx.record(l, width, len(lines), 0, l.offset)
	return lines
}

// scrollBy moves the viewport; reaching the bottom resumes
// follow, leaving it pauses follow. win is the last rendered
// height when known (0 = assume 10).
func (l *LogComponent) scrollBy(delta, win int) {
	all := l.data()
	if win <= 0 {
		win = 10
	}
	maxOffset := max(0, len(all)-win)
	if l.follow {
		l.offset = maxOffset
	}
	l.offset = clampInt(l.offset+delta, 0, maxOffset)
	l.follow = l.offset >= maxOffset
}

func (l *LogComponent) scrollToBottom() {
	l.follow = true
	l.offset = max(0, len(l.data())-10)
}

func (l *LogComponent) scrollToTop() {
	l.offset = 0
	l.follow = len(l.data()) <= 10
}
