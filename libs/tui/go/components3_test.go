package tui

import (
	"strings"
	"testing"
)

func plainLines(out string) []string {
	lines := strings.Split(out, "\n")
	for i := range lines {
		lines[i] = stripANSI(lines[i])
	}
	return lines
}

// Sidebar: built-in padding (top blank line, divider + two
// columns), section spacing, value right-aligned with its dot,
// bg filling the whole panel.
func TestSidebarPaddingSectionsAndValues(t *testing.T) {
	app := NewApp("x")
	app.Add(SizedFull(Sidebar(SidebarOptions{Side: "right", BG: "#111111"},
		SidebarSection(func() string { return "Context" }),
		SidebarItem(func() string { return "7,956 tokens" }, nil, ""),
		SidebarSection(func() string { return "MCP" }),
		SidebarItem(func() string { return "Figma" }, func() string { return "Connected" }, "green"),
	), 30))
	out := app.Render(100, 10)
	lines := plainLines(out)
	// Sidebar is 30 columns at the right edge.
	if got := string([]rune(lines[1])[:30]); got != "│  Context                    " {
		t.Errorf("section line = %q, want divider + 2-col padding + heading", got)
	}
	if got := string([]rune(lines[2])[:30]); got != "│  7,956 tokens               " {
		t.Errorf("item line = %q, want 2-col padding", got)
	}
	if strings.TrimSpace(string([]rune(lines[3])[:30])) != "│" {
		t.Errorf("section spacing line = %q, want blank", string([]rune(lines[3])[:30]))
	}
	figma := string([]rune(lines[5])[:30])
	if !strings.HasSuffix(figma, "● Connected  ") {
		t.Errorf("item value not right-aligned with dot and 2-col padding: %q", figma)
	}
	if !strings.HasPrefix(figma, "│  Figma") {
		t.Errorf("item label not padded: %q", figma)
	}
	// Green dot and #111111 bg are real SGR codes.
	mustContain(t, out, "\x1b[32m●", "48;2;17;17;17")
	// Left sidebar puts the divider on its right edge.
	left := NewApp("x")
	left.Add(Sidebar(SidebarOptions{Side: "left"},
		SidebarSection(func() string { return "Menu" })))
	leftLines := plainLines(left.Render(20, 4))
	if !strings.HasPrefix(leftLines[1], "  Menu") || !strings.HasSuffix(strings.TrimRight(leftLines[1], " "), "│") {
		t.Errorf("left sidebar line = %q, want padding then divider at right edge", leftLines[1])
	}
}

// Prompt: accent bar full height in the accent colour, inner
// padding, dim placeholder that disappears when typing, meta
// line inside, enter submits, shift+enter makes a newline.
func TestPromptAccentPlaceholderMetaAndSubmit(t *testing.T) {
	message := ""
	app := NewApp("x")
	app.Add(Prompt("Ask anything...", &message, PromptOptions{
		Accent: "#5c8aff", BG: "#171717",
		MetaFn: func() string { return "Build · tricks-1 · ~/todo-tui" },
	}))
	var submitted string
	app.OnSubmit(func(v string) { submitted = v })
	out := app.Render(60, 6)
	lines := plainLines(out)
	if len(lines) < 3 || !strings.HasPrefix(lines[0], "▌  █Ask anything...") {
		t.Errorf("prompt first line = %q, want accent bar + padding + placeholder", lines[0])
	}
	if !strings.HasPrefix(lines[1], "▌") || !strings.HasPrefix(lines[2], "▌  Build · tricks-1") {
		t.Errorf("prompt bar/meta lines = %q / %q", lines[1], lines[2])
	}
	// Accent hex as fg, bg hex filling the box, placeholder dim.
	mustContain(t, out, "38;2;92;138;255", "48;2;23;23;23", "\x1b[90mAsk anything...")
	for _, k := range []string{"h", "i", "shift+enter", "y", "o"} {
		app.HandleKey(k)
	}
	if message != "hi\nyo" {
		t.Fatalf("shift+enter newline: message = %q", message)
	}
	out = app.Render(60, 6)
	if strings.Contains(stripANSI(out), "Ask anything") {
		t.Errorf("placeholder should disappear once typed:\n%s", out)
	}
	mustContain(t, out, "hi", "yo")
	app.HandleKey("enter")
	if submitted != "hi\nyo" {
		t.Errorf("enter submit = %q", submitted)
	}
	// Height variant: minimum total lines.
	tall := NewApp("x")
	other := ""
	tall.Add(Prompt("type here...", &other, PromptOptions{Height: 5}))
	tallLines := plainLines(tall.Render(40, 8))
	if !strings.HasPrefix(tallLines[4], "▌") {
		t.Errorf("height 5 prompt should paint 5 bar lines: %q", tallLines)
	}
}

// Chat: user block with accent bar + bg + padding, ai plain
// with padding, wrap, spacing, scroll/follow.
func TestChatUserBlockWrapAndScroll(t *testing.T) {
	messages := []string{
		"user: build me a todo app please and make it beautiful",
		"ai: Sure, here is the plan.",
		"a plain note",
	}
	app := NewApp("x")
	chat := Chat(func() []string { return messages }, "#5c8aff", "")
	app.Add(chat)
	out := app.Render(40, 12)
	lines := plainLines(out)
	if !strings.HasPrefix(lines[0], "▌") || strings.TrimSpace(lines[0]) != "▌" {
		t.Errorf("user block top padding = %q", lines[0])
	}
	if !strings.HasPrefix(lines[1], "▌  build me a todo app please") {
		t.Errorf("user line = %q, want bar + 2-col padding", lines[1])
	}
	mustContain(t, out, "38;2;92;138;255", "48;2;17;17;17") // accent bar, dark block
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "  Sure, here is the plan.") {
		t.Errorf("ai line not padded plain:\n%s", joined)
	}
	if !strings.Contains(joined, "  a plain note") {
		t.Errorf("plain line not padded:\n%s", joined)
	}
	// New messages follow the bottom; scrolling up pauses it.
	for i := 0; i < 20; i++ {
		messages = append(messages, "ai: line")
	}
	messages = append(messages, "ai: newest")
	out = app.Render(40, 6)
	if !strings.Contains(stripANSI(out), "newest") {
		t.Errorf("chat should follow the bottom:\n%s", stripANSI(out))
	}
	app.HandleKey("pgup") // chat is the only interactive: focused
	out = app.Render(40, 6)
	if strings.Contains(stripANSI(out), "newest") {
		t.Errorf("pgup should scroll chat up:\n%s", stripANSI(out))
	}
	app.HandleKey("end")
	out = app.Render(40, 6)
	if !strings.Contains(stripANSI(out), "newest") {
		t.Errorf("end should return to the bottom:\n%s", stripANSI(out))
	}
	_ = chat
}

// Statusbar: left/right aligned, muted, padded, pinned to the
// bottom row at the top level, bg variant fills the line.
func TestStatusbarLeftRightPinned(t *testing.T) {
	app := NewApp("x")
	app.Add(Text("body"),
		Statusbar(func() string { return "~/todo-tui" },
			func() string { return "ctrl+p commands" }, "#111111"))
	out := app.Render(60, 5)
	lines := plainLines(out)
	last := lines[4]
	if !strings.HasPrefix(last, "  ~/todo-tui") || !strings.HasSuffix(last, "ctrl+p commands  ") {
		t.Errorf("statusbar = %q, want padded left and right sides", last)
	}
	mustContain(t, out, "48;2;17;17;17", "\x1b[90m~/todo-tui")
}

// Input/textarea placeholders: dim while empty, replaced by
// typed text (no staying "label: " prefix).
func TestInputAndTextareaPlaceholders(t *testing.T) {
	value := ""
	app := NewApp("x")
	app.Add(Input("Add a todo", &value))
	out := app.Render(40, 4)
	mustContain(t, out, "\x1b[90mAdd a todo")
	if strings.Contains(stripANSI(out), "Add a todo:") {
		t.Errorf("placeholder should have no label colon:\n%s", stripANSI(out))
	}
	app.HandleKey("x")
	out = app.Render(40, 4)
	if strings.Contains(stripANSI(out), "Add a todo") {
		t.Errorf("placeholder should disappear once typed:\n%s", stripANSI(out))
	}
	notes := ""
	area := NewApp("x")
	area.Add(Textarea("Write your notes", &notes))
	out = area.Render(40, 6)
	mustContain(t, out, "\x1b[90mWrite your notes")
	area.HandleKey("x")
	if strings.Contains(stripANSI(area.Render(40, 6)), "Write your notes") {
		t.Errorf("textarea placeholder should disappear once typed")
	}
}

// The OpenCode layout end to end: chat left filling the height,
// prompt pinned under it, sidebar right full height, statusbar
// on the last row. Borderless-box content keeps NO forced
// padding (sidebar exactness preserved).
func TestOpenCodeLayoutAndBorderlessExactness(t *testing.T) {
	messages := []string{"user: hi", "ai: hello"}
	message := ""
	app := NewApp("x")
	app.Add(Row(
		Column(
			Chat(func() []string { return messages }, "#5c8aff", ""),
			Prompt("Ask anything...", &message, PromptOptions{
				Accent: "#5c8aff", BG: "#171717",
				MetaFn: func() string { return "Build · model" },
			}),
		),
		SizedFull(Sidebar(SidebarOptions{Side: "right", BG: "#111111"},
			SidebarSection(func() string { return "Context" }),
			SidebarItem(func() string { return "7,956 tokens" }, nil, ""),
		), 30),
	), Statusbar(func() string { return "~/todo-tui" },
		func() string { return "ctrl+p commands" }, ""))
	lines := plainLines(app.Render(100, 24))
	if !strings.HasPrefix(lines[20], "▌  █Ask anything...") {
		t.Errorf("prompt not pinned above statusbar: line 20 = %q", lines[20])
	}
	if !strings.HasPrefix(lines[23], "  ~/todo-tui") {
		t.Errorf("statusbar not on last row: %q", lines[23])
	}
	if got := string([]rune(lines[1])[70:]); got != "│  Context                    " {
		t.Errorf("sidebar heading = %q", got)
	}
	// Borderless box: text at the very edge, no forced padding.
	exact := NewApp("x")
	exact.Add(Row(
		SizedFull(BoxNoBorder("#171717", Text("edge")), 25),
		SizedFull(BoxNoBorder("#000000", Text("")), 75),
	))
	exactLines := plainLines(exact.Render(100, 4))
	if !strings.HasPrefix(exactLines[0], "edge") {
		t.Errorf("borderless box gained forced padding: %q", exactLines[0])
	}
}
