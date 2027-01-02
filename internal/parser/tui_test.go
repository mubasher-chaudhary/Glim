package parser

import (
	"strings"
	"testing"
)

const tuiProgram = `use tui

todos = [] of text
new_todo = ""
sure = no
percent = 40
rows = [["Ali", "16"]]

screen "Todo"
    title "My Todos"
    text "hello" in red bold
    box "Stats"
        text "3 items"
    row
        box "Left"
            text "a"
        box "Right"
            text "b"
    column
        text "one"
        text "two"
    list todos
    input "Add a todo" into new_todo
    confirm "Delete all?" into sure
    table "Name", "Age" from rows
    progress "Loading" value percent
    spinner "Working"
    footer "enter add - q quit"
    status "ready"

on key "enter"
    add new_todo to todos

on select index, item
    say item

on submit value
    say value

start screen
`

func TestParseTUIScreenComponentsAndHandlers(t *testing.T) {
	program := parseOK(t, tuiProgram)
	var screen *ScreenStatement
	var handlers []*HandlerStatement
	var start *StartScreenStatement
	for _, stmt := range program.Statements {
		switch st := stmt.(type) {
		case *ScreenStatement:
			screen = st
		case *HandlerStatement:
			handlers = append(handlers, st)
		case *StartScreenStatement:
			start = st
		}
	}
	if screen == nil || screen.Name != "Todo" {
		t.Fatalf("screen = %#v", screen)
	}
	wantKinds := []string{"title", "text", "box", "row", "column", "list",
		"input", "confirm", "table", "progress", "spinner", "footer", "status"}
	if len(screen.Components) != len(wantKinds) {
		t.Fatalf("components = %d, want %d", len(screen.Components), len(wantKinds))
	}
	for i, want := range wantKinds {
		if screen.Components[i].Kind != want {
			t.Errorf("component %d = %q, want %q", i, screen.Components[i].Kind, want)
		}
	}
	if style := screen.Components[1].Style; len(style) != 2 || style[0] != "red" || style[1] != "bold" {
		t.Errorf("text style = %v, want [red bold]", style)
	}
	box := screen.Components[2]
	if len(box.Children) != 1 || box.Children[0].Kind != "text" {
		t.Errorf("box children = %#v", box.Children)
	}
	row := screen.Components[3]
	if len(row.Children) != 2 || row.Children[0].Kind != "box" || row.Children[1].Kind != "box" {
		t.Errorf("row children = %#v", row.Children)
	}
	if got := screen.Components[6].Into; got != "new_todo" {
		t.Errorf("input into = %q, want new_todo", got)
	}
	if got := screen.Components[7].Into; got != "sure" {
		t.Errorf("confirm into = %q, want sure", got)
	}
	table := screen.Components[8]
	if len(table.Headers) != 2 || table.Headers[0] != "Name" || table.Headers[1] != "Age" {
		t.Errorf("table headers = %v", table.Headers)
	}
	if screen.Components[9].Value2 == nil {
		t.Errorf("progress value missing")
	}
	if len(handlers) != 3 {
		t.Fatalf("handlers = %d, want 3", len(handlers))
	}
	if handlers[0].Event != "key" || handlers[0].Key != "enter" {
		t.Errorf("key handler = %#v", handlers[0])
	}
	if handlers[1].Event != "select" || len(handlers[1].Inputs) != 2 ||
		handlers[1].Inputs[0].Name != "index" || handlers[1].Inputs[1].Name != "item" {
		t.Errorf("select handler = %#v", handlers[1])
	}
	if handlers[2].Event != "submit" || len(handlers[2].Inputs) != 1 ||
		handlers[2].Inputs[0].Name != "value" {
		t.Errorf("submit handler = %#v", handlers[2])
	}
	if start == nil {
		t.Errorf("start screen missing")
	}
}

// The TUI words stay ordinary names outside their shapes.
func TestParseTUIWordsStayNames(t *testing.T) {
	program := parseOK(t, "screen = 5\nlist = \"items\"\ninput = 3\ntitle = \"hi\"\nrow = 1\nstatus = \"ok\"\nsay \"[screen] [list] [input] [title] [row] [status]\"\n")
	for _, stmt := range program.Statements {
		switch stmt.(type) {
		case *ScreenStatement, *ComponentStatement, *HandlerStatement, *StartScreenStatement:
			t.Errorf("ordinary names parsed as TUI: %#v", stmt)
		}
	}
	// A task with a component's name keeps working outside a screen.
	parseOK(t, "to text message\n    say message\n\ntext \"hello\"\n")
	// on as a name, and start with a port variable, still parse.
	parseOK(t, "on = 5\nsay on\n")
	parseOK(t, "use web\nport = 8080\nget \"/\"\n    give \"hi\"\nstart port\n")
}

// A non-component line inside a screen parses as an unknown
// component so the checker can name it.
func TestParseTUIUnknownComponentKept(t *testing.T) {
	program := parseOK(t, "use tui\nscreen \"Todo\"\n    banana \"split\"\n    count = 5\nstart screen\n")
	screen := program.Statements[1].(*ScreenStatement)
	if len(screen.Components) != 2 ||
		screen.Components[0].Kind != "unknown" || screen.Components[0].Name != "banana" ||
		screen.Components[1].Kind != "unknown" || screen.Components[1].Name != "count" {
		t.Errorf("components = %#v", screen.Components)
	}
}

func TestParseTUIErrorsAreFriendly(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"use tui\nscreen \"Todo\"\nstart screen\n", "needs components indented under it"},
		{"use tui\nscreen \"[name]\"\n    title \"x\"\nstart screen\n", "plain text"},
		{"use tui\nscreen \"Todo\"\n    input \"Add\"\nstart screen\n", "into"},
		{"use tui\nscreen \"Todo\"\n    progress \"Loading\"\nstart screen\n", "value"},
		{"use tui\nscreen \"Todo\"\n    table \"Name\" rows\nstart screen\n", "from"},
		{"use tui\nscreen \"Todo\"\n    box \"Stats\"\nstart screen\n", "needs components indented under it"},
		{"use tui\non key enter\n    say \"x\"\n", "plain text"},
	} {
		_, err := Parse("main.trx", tc.source)
		if err == nil || !strings.Contains(err.Error(), tc.want) ||
			!strings.Contains(err.Error(), "Fix:") {
			t.Errorf("source %q err = %v, want mention of %q with a Fix", tc.source, err, tc.want)
		}
	}
}

// Screen name is optional; box style tail carries in + bg.
func TestParseTUIScreenNoNameAndBoxStyle(t *testing.T) {
	program := parseOK(t, "use tui\n\nscreen\n    row\n        box \"Left\" width 20 in cyan bg blue\n            text \"\"\n        box \"Right\" width 30 bg gray\n            text \"\"\n\nstart screen\n")
	screen := program.Statements[1].(*ScreenStatement)
	if screen.Name != "" {
		t.Errorf("screen name = %q, want empty", screen.Name)
	}
	left := screen.Components[0].Children[0]
	if len(left.Style) != 1 || left.Style[0] != "cyan" || left.Background != "blue" {
		t.Errorf("left style = %v bg = %q, want [cyan] blue", left.Style, left.Background)
	}
	right := screen.Components[0].Children[1]
	if len(right.Style) != 0 || right.Background != "gray" {
		t.Errorf("right style = %v bg = %q, want [] gray", right.Style, right.Background)
	}
	// screen as a plain name still works.
	parseOK(t, "screen = 5\nsay screen\n")
	for _, tc := range []struct{ source, want string }{
		{"use tui\nscreen\n    box \"A\" bg blue in cyan\n        text \"x\"\nstart screen\n", "in comes before bg"},
		{"use tui\nscreen\n    box \"A\" bg blue bg red\n        text \"x\"\nstart screen\n", "already has a background"},
		{"use tui\nscreen\n    box \"A\" bg\n        text \"x\"\nstart screen\n", "bg needs a colour"},
	} {
		_, err := Parse("main.trx", tc.source)
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "Fix:") {
			t.Errorf("source %q err = %v, want %q with Fix", tc.source, err, tc.want)
		}
	}
}

// Borderless full-height sidebar: height full, bg, no border.
func TestParseTUIBorderlessFullHeight(t *testing.T) {
	program := parseOK(t, "use tui\n\nscreen\n    row\n        box \"\" width 25 height full bg gray no border\n            text \"\"\n        box \"\" width 75 height full bg black no border\n            text \"\"\n\nstart screen\n")
	screen := program.Statements[1].(*ScreenStatement)
	left := screen.Components[0].Children[0]
	if !left.HeightFull || !left.NoBorder || left.Background != "gray" {
		t.Errorf("left = full %v noBorder %v bg %q, want true true gray", left.HeightFull, left.NoBorder, left.Background)
	}
	right := screen.Components[0].Children[1]
	if !right.HeightFull || !right.NoBorder || right.Background != "black" {
		t.Errorf("right = full %v noBorder %v bg %q, want true true black", right.HeightFull, right.NoBorder, right.Background)
	}
	for _, tc := range []struct{ source, want string }{
		{"use tui\nscreen\n    box \"\" width full\n        text \"x\"\nstart screen\n", "Only height can be full"},
		{"use tui\nscreen\n    box \"\" height full height 5\n        text \"x\"\nstart screen\n", "already has a height"},
		{"use tui\nscreen\n    box \"\" bg gray no\n        text \"x\"\nstart screen\n", "no needs the word border"},
		{"use tui\nscreen\n    box \"\" bg gray border\n        text \"x\"\nstart screen\n", "border on its own"},
		{"use tui\nscreen\n    box \"\" no border bg gray\n        text \"x\"\nstart screen\n", "no border comes last"},
		{"use tui\nscreen\n    box \"\" bg gray no border no border\n        text \"x\"\nstart screen\n", "already says no border"},
	} {
		_, err := Parse("main.trx", tc.source)
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "Fix:") {
			t.Errorf("source %q err = %v, want %q with Fix", tc.source, err, tc.want)
		}
	}
}
