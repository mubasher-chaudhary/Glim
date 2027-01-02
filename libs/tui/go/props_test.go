package tui

import (
	"strings"
	"testing"
)

// Utility props at runtime: px-/py- padding inside the panel,
// value right-alignment kept with custom padding.
func TestSidebarUtilityPaddingAndValueAlign(t *testing.T) {
	app := NewApp("x")
	app.Add(SizedFull(Sidebar(SidebarOptions{
		Side: "right", BG: "#111111",
		PadX: 3, HasPadX: true, PadY: 2, HasPadY: true,
	},
		SidebarSection(func() string { return "MCP" }),
		SidebarEntry{Kind: "item", Label: func() string { return "Figma" },
			Value: func() string { return "Connected" }, Dot: "green"},
	), 30))
	lines := plainLines(app.Render(100, 10))
	// py-2: two blank lines, section on line 3 (index 2).
	if got := string([]rune(lines[2])[:30]); got != "│   MCP                       " {
		t.Errorf("section line = %q, want divider + px-3 padding", got)
	}
	figma := string([]rune(lines[3])[:30])
	if !strings.HasPrefix(figma, "│   Figma") || !strings.HasSuffix(figma, "● Connected   ") {
		t.Errorf("item line = %q, want px-3 padding and right-aligned value", figma)
	}
}

// Prompt utility props: accent bar, px-3 padding, placeholder
// shown dim while empty and gone once typing.
func TestPromptUtilityAccentPlaceholder(t *testing.T) {
	value := ""
	app := NewApp("x")
	app.Add(Prompt("Ask anything...", &value, PromptOptions{
		Accent: "#5c8aff", BG: "#171717", Height: 5,
		PadX: 3, HasPadX: true, PadY: 1, HasPadY: true,
		MetaFn: func() string { return "Build · tricks-1" },
	}))
	out := app.Render(60, 10)
	lines := plainLines(out)
	if !strings.Contains(lines[1], "▌   █Ask anything...") {
		t.Errorf("placeholder line = %q, want accent bar + px-3 + placeholder", lines[1])
	}
	mustContain(t, out, "38;2;92;138;255", "48;2;23;23;23")
	value = "hello"
	out = app.Render(60, 10)
	if strings.Contains(out, "Ask anything") {
		t.Errorf("placeholder still shown after typing:\n%s", out)
	}
	if !strings.Contains(plainLines(out)[1], "▌   hello") {
		t.Errorf("typed line = %q, want bar + px-3 + text", plainLines(out)[1])
	}
}

// Message variants: variant-user is the dark accent block
// with breathing padding, variant-ai is plain padded text.
func TestMessageVariants(t *testing.T) {
	user := NewApp("x")
	user.Add(Message(func() string { return "build me a todo app" }, MessageOptions{
		Variant: "user", Accent: "#5c8aff", BG: "#171717",
		PadX: 2, HasPadX: true, PadY: 1, HasPadY: true,
	}))
	out := user.Render(40, 6)
	lines := plainLines(out)
	if !strings.HasPrefix(lines[0], "▌") || strings.TrimSpace(lines[0]) != "▌" {
		t.Errorf("user top padding line = %q, want bare accent bar", lines[0])
	}
	if !strings.HasPrefix(lines[1], "▌  build me a todo app") {
		t.Errorf("user line = %q, want bar + px-2 + text", lines[1])
	}
	mustContain(t, out, "38;2;92;138;255", "48;2;23;23;23")

	ai := NewApp("x")
	ai.Add(Message(func() string { return "Sure — a list and a prompt." }, MessageOptions{
		Variant: "ai", PadX: 2, HasPadX: true, PadY: 0, HasPadY: true,
	}))
	aiOut := ai.Render(40, 6)
	aiLines := plainLines(aiOut)
	if strings.TrimRight(aiLines[0], " ") != "  Sure — a list and a prompt." {
		t.Errorf("ai line = %q, want plain px-2 text, no bar", aiLines[0])
	}
	if strings.Contains(aiOut, "▌") {
		t.Errorf("ai message drew an accent bar:\n%s", aiOut)
	}
}

// Card variants: dark bordered panel, light panel with black
// text, minimal flush with no border; title/content/footer
// spacing in all three.
func TestCardVariants(t *testing.T) {
	entries := []CardEntry{
		{Kind: "title", Text: func() string { return "Revenue" }},
		{Kind: "content", Text: func() string { return "$1,240" }, Bold: true},
		{Kind: "footer", Text: func() string { return "vs last month" }},
	}
	dark := NewApp("x")
	dark.Add(Card(CardOptions{Variant: "dark", Border: "rounded",
		PadX: 2, HasPadX: true, PadY: 1, HasPadY: true}, entries...))
	out := dark.Render(30, 10)
	lines := plainLines(out)
	if !strings.HasPrefix(lines[0], "╭") || !strings.HasSuffix(strings.TrimRight(lines[0], " "), "╮") {
		t.Errorf("dark card top = %q, want rounded border", lines[0])
	}
	if !strings.Contains(lines[2], "│  Revenue") {
		t.Errorf("dark card title = %q, want border + px-2 + title after py-1", lines[2])
	}
	if !strings.Contains(lines[4], "$1,240") || !strings.Contains(lines[6], "vs last month") {
		t.Errorf("dark card body = %q / %q, want content and footer with blank lines between", lines[4], lines[6])
	}
	mustContain(t, out, "48;2;23;23;23", "\x1b[1m")

	light := NewApp("x")
	light.Add(Card(CardOptions{Variant: "light",
		PadX: 2, HasPadX: true, PadY: 1, HasPadY: true}, entries...))
	lightOut := light.Render(30, 10)
	mustContain(t, lightOut, "48;2;240;240;240", "30")

	minimal := NewApp("x")
	minimal.Add(Card(CardOptions{Variant: "minimal"}, entries...))
	minLines := plainLines(minimal.Render(30, 10))
	if strings.TrimRight(minLines[0], " ") != " Revenue" {
		t.Errorf("minimal card title = %q, want flush px-1, no border, no py", minLines[0])
	}
	if strings.Contains(strings.Join(minLines, "\n"), "│") {
		t.Errorf("minimal card drew a border:\n%s", strings.Join(minLines, "\n"))
	}
}

// Statusbar utility props: left/right pinned apart with px-2
// padding and the panel background.
func TestStatusbarUtilityLeftRight(t *testing.T) {
	app := NewApp("x")
	app.Add(Text("body"))
	app.Add(StatusbarWith(
		func() string { return "~/todo-tui" },
		func() string { return "ctrl+p commands" },
		StatusbarOptions{BG: "#111111", PadX: 2, HasPadX: true, PadY: 0, HasPadY: true},
	))
	out := app.Render(50, 6)
	lines := plainLines(out)
	last := lines[5]
	if !strings.HasPrefix(last, "  ~/todo-tui") || !strings.HasSuffix(last, "ctrl+p commands  ") {
		t.Errorf("statusbar line = %q, want px-2 left and right pinned apart", last)
	}
	mustContain(t, out, "48;2;17;17;17")
}

// The generic Props wrapper: padding inside the background,
// margin outside, border around, alignment applied.
func TestPropsWrapperPaddingMarginBorder(t *testing.T) {
	app := NewApp("x")
	app.Add(Props(Text("hi"), PropOptions{
		PadX: 2, HasPadX: true, PadY: 1, HasPadY: true,
		MarginX: 1, MarginY: 1, BG: "#171717",
		Border: "rounded", Align: "center",
	}))
	out := app.Render(20, 8)
	lines := plainLines(out)
	if !strings.HasPrefix(lines[1], " ╭") {
		t.Errorf("border top = %q, want margin then rounded border", lines[1])
	}
	if !strings.Contains(lines[3], "│") || !strings.Contains(lines[3], "hi") {
		t.Errorf("content line = %q, want bordered centred hi", lines[3])
	}
	// hi is centred in the padded interior.
	hiAt := strings.Index(lines[3], "hi")
	if hiAt < 8 || hiAt > 11 {
		t.Errorf("hi at column %d in %q, want centred", hiAt, lines[3])
	}
	mustContain(t, out, "48;2;23;23;23")
}
