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
		{"use tui\nscreen\n    box \"\" bg gray border\n        text \"x\"\nstart screen\n", "border comes before bg"},
		{"use tui\nscreen\n    box \"\" no border bg gray\n        text \"x\"\nstart screen\n", "no border comes last"},
		{"use tui\nscreen\n    box \"\" bg gray no border no border\n        text \"x\"\nstart screen\n", "already says no border"},
	} {
		_, err := Parse("main.trx", tc.source)
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "Fix:") {
			t.Errorf("source %q err = %v, want %q with Fix", tc.source, err, tc.want)
		}
	}
}

// The new components parse in their exact shapes, with the
// strict box tail order and hex colours.
func TestParseTUINewComponents(t *testing.T) {
	program := parseOK(t, `use tui

colours = ["red", "blue"]
toppings = ["cheese"]
picked = ""
chosen = [] of text
notes = ""
message = ""
show_modal = no
messages = [] of text
greeting = "hello"

screen "App"
    theme dark
    title greeting align center in #ff8800 bold
    badge "NEW" align right in green
    divider in gray
    spacer
    spacer 3
    choose colours into picked
    checkboxes toppings into chosen
    textarea "Write your notes" into notes
    log messages
    tabs
        tab "Home"
            text "Welcome"
        tab "Settings"
            text "Options"
    form "Sign up"
        input "Your name" into picked
        textarea "About you" into notes
        confirm "Agree?" into show_modal
    box "Stats" width 50 height 10 padding 2 margin 1 align center border rounded in cyan bg #171717
        text "3 items"
    modal "Delete all?" when show_modal
        text "This cannot be undone."
    toast message
    footer "q quit" align left
    status greeting align center

start screen
`)
	screen := program.Statements[len(program.Statements)-2].(*ScreenStatement)
	wantKinds := []string{"theme", "title", "badge", "divider", "spacer", "spacer",
		"choose", "checkboxes", "textarea", "log", "tabs", "form", "box",
		"modal", "toast", "footer", "status"}
	if len(screen.Components) != len(wantKinds) {
		t.Fatalf("components = %d, want %d", len(screen.Components), len(wantKinds))
	}
	for i, want := range wantKinds {
		if screen.Components[i].Kind != want {
			t.Errorf("component %d = %q, want %q", i, screen.Components[i].Kind, want)
		}
	}
	if got := screen.Components[0].Name; got != "dark" {
		t.Errorf("theme name = %q, want dark", got)
	}
	title := screen.Components[1]
	if title.Align != "center" || len(title.Style) != 2 || title.Style[0] != "#ff8800" || title.Style[1] != "bold" {
		t.Errorf("title align = %q style = %v, want center [#ff8800 bold]", title.Align, title.Style)
	}
	if screen.Components[4].Value != nil || screen.Components[5].Value == nil {
		t.Errorf("spacer values = %v / %v, want nil then a count",
			screen.Components[4].Value, screen.Components[5].Value)
	}
	if got := screen.Components[6].Into; got != "picked" {
		t.Errorf("choose into = %q, want picked", got)
	}
	if got := screen.Components[7].Into; got != "chosen" {
		t.Errorf("checkboxes into = %q, want chosen", got)
	}
	tabs := screen.Components[10]
	if len(tabs.Children) != 2 || tabs.Children[0].Kind != "tab" || tabs.Children[1].Kind != "tab" {
		t.Errorf("tabs children = %#v", tabs.Children)
	}
	form := screen.Components[11]
	if len(form.Children) != 3 || form.Children[1].Kind != "textarea" {
		t.Errorf("form children = %#v", form.Children)
	}
	box := screen.Components[12]
	if box.PaddingExpr == nil || box.MarginExpr == nil || box.Align != "center" ||
		box.Border != "rounded" || box.Background != "#171717" {
		t.Errorf("box tails = padding %v margin %v align %q border %q bg %q",
			box.PaddingExpr, box.MarginExpr, box.Align, box.Border, box.Background)
	}
	modal := screen.Components[13]
	if modal.Into != "show_modal" || len(modal.Children) != 1 {
		t.Errorf("modal = into %q children %d", modal.Into, len(modal.Children))
	}
	if got := screen.Components[14].Into; got != "message" {
		t.Errorf("toast into = %q, want message", got)
	}
}

// Tail order is strict and each tail is written once; the new
// shapes name their missing words.
func TestParseTUINewShapeErrors(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"use tui\nscreen\n    box \"A\" align center width 50\n        text \"x\"\nstart screen\n", "width comes before align"},
		{"use tui\nscreen\n    box \"A\" padding 2 padding 3\n        text \"x\"\nstart screen\n", "already has a padding"},
		{"use tui\nscreen\n    box \"A\" border rounded border double\n        text \"x\"\nstart screen\n", "already has a border"},
		{"use tui\nscreen\n    text \"x\" in red align center\nstart screen\n", "align comes before in"},
		{"use tui\nscreen\n    box \"A\" bg blue border rounded\n        text \"x\"\nstart screen\n", "border comes before bg"},
		{"use tui\nscreen\n    box \"A\" align\n        text \"x\"\nstart screen\n", "align needs left, center or right"},
		{"use tui\nscreen\n    box \"A\" padding\n        text \"x\"\nstart screen\n", "padding needs a whole number"},
		{"use tui\nscreen\n    choose colours picked\nstart screen\n", "needs the word into"},
		{"use tui\nscreen\n    checkboxes toppings chosen\nstart screen\n", "needs the word into"},
		{"use tui\nscreen\n    textarea \"Notes\" notes\nstart screen\n", "needs the word into"},
		{"use tui\nscreen\n    modal \"Delete?\" show_modal\n        text \"x\"\nstart screen\n", "needs the word when"},
		{"use tui\nscreen\n    theme\n    title \"x\"\nstart screen\n", "theme needs dark, light or plain"},
		{"use tui\nscreen\n    theme \"dark\"\n    title \"x\"\nstart screen\n", "theme needs dark, light or plain"},
		{"use tui\nscreen\n    tabs\nstart screen\n", "needs components indented under it"},
		{"use tui\nscreen\n    form \"Sign up\"\nstart screen\n", "needs components indented under it"},
		{"use tui\nscreen\n    text \"x\" in #ff88\nstart screen\n", "exactly 6 hex digits"},
	} {
		_, err := Parse("main.trx", tc.source)
		if err == nil || !strings.Contains(err.Error(), tc.want) ||
			!strings.Contains(err.Error(), "Fix:") {
			t.Errorf("source %q err = %v, want mention of %q with a Fix", tc.source, err, tc.want)
		}
	}
}

// The new TUI words stay ordinary names outside their shapes,
// and a task with a new component's name keeps working outside
// a screen.
func TestParseTUINewWordsStayNames(t *testing.T) {
	program := parseOK(t, "choose = 5\nlog = \"items\"\ntheme = \"dark\"\ntoast = 1\nmodal = 2\nform = 3\nbadge = \"x\"\ndivider = 1\nspacer = 2\ntabs = 1\ntab = 1\ntextarea = \"\"\ncheckboxes = [] of text\nsay \"[choose] [log] [theme] [toast] [modal] [form] [badge] [divider] [spacer] [tabs] [tab]\"\n")
	for _, stmt := range program.Statements {
		if _, isComponent := stmt.(*ComponentStatement); isComponent {
			t.Errorf("ordinary name parsed as TUI: %#v", stmt)
		}
	}
	parseOK(t, "to log message\n    say message\n\nlog \"hello\"\n")
	parseOK(t, "to toast message\n    say message\n\ntoast \"hello\"\n")
}

// High-level components: sidebar/section/item, prompt/meta,
// chat and statusbar parse with their tails in strict order.
func TestParseTUIHighLevelComponents(t *testing.T) {
	program := parseOK(t, "use tui\n\nmessages = [] of text\nmessage = \"\"\npath = \"~/todo-tui\"\n\nscreen\n    row\n        column\n            chat messages accent #5c8aff bg #171717\n            prompt \"Ask anything...\" into message height 5 accent #5c8aff bg #171717\n                meta \"Build\"\n        sidebar right width 30 bg #111111\n            section \"Context\"\n            item \"7,956 tokens\"\n            item \"Figma\" value \"Connected\" dot green\n    statusbar left path right \"ctrl+p commands\" bg #111111\n\nstart screen\n")
	var screen *ScreenStatement
	for _, stmt := range program.Statements {
		if st, ok := stmt.(*ScreenStatement); ok {
			screen = st
		}
	}
	if screen == nil || len(screen.Components) != 2 {
		t.Fatalf("screen = %#v", screen)
	}
	row := screen.Components[0]
	column, sidebar := row.Children[0], row.Children[1]
	chat, prompt := column.Children[0], column.Children[1]
	if chat.Kind != "chat" || chat.Accent != "#5c8aff" || chat.Background != "#171717" {
		t.Errorf("chat = %#v", chat)
	}
	if prompt.Kind != "prompt" || prompt.Into != "message" || prompt.Accent != "#5c8aff" ||
		prompt.Background != "#171717" || prompt.HeightExpr == nil ||
		len(prompt.Children) != 1 || prompt.Children[0].Kind != "meta" {
		t.Errorf("prompt = %#v children %#v", prompt, prompt.Children)
	}
	if sidebar.Kind != "sidebar" || sidebar.Side != "right" ||
		sidebar.Background != "#111111" || sidebar.WidthExpr == nil ||
		len(sidebar.Children) != 3 {
		t.Errorf("sidebar = %#v", sidebar)
	}
	item := sidebar.Children[2]
	if item.Kind != "item" || item.Value2 == nil || item.Dot != "green" {
		t.Errorf("item = %#v", item)
	}
	statusbar := screen.Components[1]
	if statusbar.Kind != "statusbar" || statusbar.Value == nil ||
		statusbar.Value2 == nil || statusbar.Background != "#111111" {
		t.Errorf("statusbar = %#v", statusbar)
	}
	// Prompt without a meta block, sidebar without a side,
	// statusbar with one side: all parse.
	parseOK(t, "use tui\nmessage = \"\"\nscreen\n    prompt \"type here...\" into message\n    sidebar width 25\n        item \"x\"\n    statusbar right \"q quit\"\nstart screen\n")
	// The new words stay ordinary names outside their shapes.
	parseOK(t, "sidebar = 1\nprompt = 2\nchat = 3\nstatusbar = 4\nsection = 5\nitem = 6\nmeta = 7\nsay \"[sidebar] [prompt] [chat] [statusbar]\"\n")
}

func TestParseTUIHighLevelErrors(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"use tui\nscreen\n    prompt \"x\" message\nstart screen\n", "needs the word into"},
		{"use tui\nscreen\n    prompt \"x\" into message accent\nstart screen\n", "accent needs a colour"},
		{"use tui\nscreen\n    prompt \"x\" into message accent blue accent red\nstart screen\n", "already has an accent"},
		{"use tui\nscreen\n    prompt \"x\" into message bg #171717 accent blue\nstart screen\n", "accent comes before bg"},
		{"use tui\nscreen\n    sidebar right width 30\n        item \"Figma\" dot\nstart screen\n", "dot needs a colour"},
		{"use tui\nscreen\n    sidebar right width 30\n        item \"Figma\" value\nstart screen\n", "value needs its text"},
		{"use tui\nscreen\n    statusbar left \"a\" left \"b\"\nstart screen\n", "already has a left side"},
	} {
		_, err := Parse("main.trx", tc.source)
		if err == nil || !strings.Contains(err.Error(), tc.want) ||
			!strings.Contains(err.Error(), "Fix:") {
			t.Errorf("source %q err = %v, want mention of %q with a Fix", tc.source, err, tc.want)
		}
	}
}
