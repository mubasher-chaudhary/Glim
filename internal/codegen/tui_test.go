package codegen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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
    new_todo = ""

on select index, item
    new_todo = item

on submit value
    add value to todos

start screen
`

func TestGenerateTUIApp(t *testing.T) {
	out := generate(t, tuiProgram)
	for _, want := range []string{
		`tui "tiki.local/tui"`,
		`app := tui.NewApp("Todo")`,
		`tui.Title("My Todos")`,
		`tui.Styled(tui.Text("hello"), "red bold")`,
		`tui.Box("Stats", tui.Text("3 items"))`,
		`tui.Row(tui.Box("Left", tui.Text("a")), tui.Box("Right", tui.Text("b")))`,
		`tui.Column(tui.Text("one"), tui.Text("two"))`,
		`tui.Input("Add a todo", &new_todo)`,
		`tui.Confirm("Delete all?", &sure)`,
		`tui.Table([]string{"Name", "Age"},`,
		`tui.Spinner("Working")`,
		`tui.Footer("enter add - q quit")`,
		`tui.StatusBar("ready")`,
		`app.OnKey("enter", func() {`,
		`todos = append(todos, new_todo)`,
		`app.OnSelect(func(index int, item string) {`,
		`app.OnSubmit(func(value string) {`,
		`app.Run()`,
		`os.Exit(1)`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated Go missing %q:\n%s", want, out)
		}
	}
	// Getters read current state. With no concurrent work
	// beside the screen there is no mutex anywhere.
	for _, want := range []string{
		`func() []string { return todos }`,
		`func() [][]string { return rows }`,
		`func() float64 { return float64(percent) }`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated Go missing getter %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "_tricksMu") {
		t.Errorf("pure TUI program should not generate a mutex:\n%s", out)
	}
}

// With background work updating the same state, the handler
// and the getter lock against it.
func TestGenerateTUIBackgroundLocking(t *testing.T) {
	out := generate(t, "use tui\nuse time\ntodos = [] of text\nnew_todo = \"\"\n"+
		"background\n    wait 1 seconds\n    add \"later\" to todos\n"+
		"screen \"Todo\"\n    list todos\n    input \"Add\" into new_todo\n"+
		"on key \"enter\"\n    add new_todo to todos\nstart screen\n")
	if strings.Count(out, "_tricksMu.Lock()") < 3 {
		t.Errorf("generated Go should lock in background, getter and handler:\n%s", out)
	}
	if !strings.Contains(out, "defer _tricksMu.Unlock()") {
		t.Errorf("generated Go missing deferred unlock:\n%s", out)
	}
}

func TestGenerateTUIStatelessHasNoMutex(t *testing.T) {
	out := generate(t, "use tui\nscreen \"Hi\"\n    title \"Hello\"\n    footer \"q quit\"\nstart screen\n")
	if strings.Contains(out, "_tricksMu") || strings.Contains(out, `"sync"`) {
		t.Errorf("stateless screen should not generate a mutex:\n%s", out)
	}
	if !strings.Contains(out, `app.Add(tui.Title("Hello"), tui.Footer("q quit"))`) {
		t.Errorf("generated Go missing app.Add:\n%s", out)
	}
}

// The generated TUI program must compile against the tui
// library API. The real library (libs/tui) is built separately,
// so this test compiles against a stub with exactly the API
// the generator emits calls for: NewApp, Add, the component
// constructors, Styled, OnKey, OnSelect, OnSubmit and Run.
func TestGenerateTUIProgramCompilesAgainstStub(t *testing.T) {
	compileAgainstTUIStub(t, tuiProgram)
}

func TestGenerateTUINewProgramCompilesAgainstStub(t *testing.T) {
	compileAgainstTUIStub(t, tuiNewProgram)
}

func compileAgainstTUIStub(t *testing.T, source string) {
	t.Helper()
	goPath, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not on PATH")
	}
	out := generate(t, source)
	dir := t.TempDir()
	stubDir := filepath.Join(dir, "tui")
	if err := os.MkdirAll(stubDir, 0o755); err != nil {
		t.Fatal(err)
	}
	stub := `package tui

type Component struct{}

type App struct{}

func NewApp(name string) *App { return &App{} }
func (a *App) Add(components ...Component) {}
func (a *App) OnKey(key string, handler func()) {}
func (a *App) OnSelect(handler func(index int, item string)) {}
func (a *App) OnSubmit(handler func(value string)) {}
func (a *App) Run() error { return nil }
func (a *App) Theme(name string) {}

func Title(text string) Component { return Component{} }
func Text(text string) Component { return Component{} }
func Footer(text string) Component { return Component{} }
func StatusBar(text string) Component { return Component{} }
func Spinner(text string) Component { return Component{} }
func Styled(component Component, style string) Component { return component }
func Box(title string, children ...Component) Component { return Component{} }
func BoxStyled(title, style, bg string, children ...Component) Component { return Component{} }
func BoxNoBorder(bg string, children ...Component) Component { return Component{} }
func Sized(component Component, width, height int) Component { return component }
func SizedFull(component Component, width int) Component { return component }
func Row(children ...Component) Component { return Component{} }
func Column(children ...Component) Component { return Component{} }
func List(items func() []string) Component { return Component{} }
func Input(prompt string, target *string) Component { return Component{} }
func Confirm(prompt string, target *bool) Component { return Component{} }
func Table(headers []string, rows func() [][]string) Component { return Component{} }
func Progress(label string, value func() float64) Component { return Component{} }
func TitleFn(text func() string) Component { return Component{} }
func TextFn(text func() string) Component { return Component{} }
func FooterFn(text func() string) Component { return Component{} }
func StatusFn(text func() string) Component { return Component{} }
func Badge(text, style string) Component { return Component{} }
func BadgeFn(text func() string, style string) Component { return Component{} }
func Divider(style string) Component { return Component{} }
func Spacer(lines int) Component { return Component{} }
func Aligned(child Component, align string) Component { return child }
func Choose(items func() []string, target *string) Component { return Component{} }
func Checkboxes(items func() []string, target *[]string) Component { return Component{} }
func Textarea(prompt string, target *string) Component { return Component{} }
func Tab(label string, children ...Component) Component { return Component{} }
func Tabs(children ...Component) Component { return Component{} }
func Modal(title string, show *bool, children ...Component) Component { return Component{} }
func Toast(message *string) Component { return Component{} }
func Form(title string, children ...Component) Component { return Component{} }
func LogView(items func() []string) Component { return Component{} }

type BoxOptions struct {
	Padding, Margin int
	Align, Border, Style, BG string
	NoBorder bool
	PadX, PadY int
	HasPadX, HasPadY bool
	MarginX, MarginY int
	HasMarginXY bool
	Variant, FG, BorderColor string
	Bold, Dim bool
}

type PropOptions struct {
	PadX, PadY int
	HasPadX, HasPadY bool
	MarginX, MarginY int
	BG, FG string
	Bold, Dim bool
	Align, Border, BorderColor, Variant string
}

func Props(child Component, opts PropOptions) Component { return child }

func BoxWith(title string, opts BoxOptions, children ...Component) Component { return Component{} }

type SidebarEntry struct {
	Kind string
	Label, Value func() string
	Dot, FG, Align string
	Bold, Dim bool
}
type SidebarOptions struct {
	Side, BG, FG, Variant, Border, BorderColor string
	PadX, PadY int
	HasPadX, HasPadY, Bold, Dim bool
}
func SidebarSection(label func() string) SidebarEntry { return SidebarEntry{} }
func SidebarItem(label, value func() string, dot string) SidebarEntry { return SidebarEntry{} }
func Sidebar(opts SidebarOptions, entries ...SidebarEntry) Component { return Component{} }
type PromptOptions struct {
	Accent, BG, FG, Variant, Border, BorderColor string
	MetaFn func() string
	Height int
	PadX, PadY int
	HasPadX, HasPadY, Bold, Dim bool
	MetaFG, MetaAlign string
	MetaBold, MetaDim bool
}
func Prompt(placeholder string, target *string, opts PromptOptions) Component { return Component{} }
type ChatOptions struct {
	Accent, BG, FG, Variant, Border, BorderColor string
	PadX, PadY int
	HasPadX, HasPadY, Bold, Dim bool
}
func ChatWith(messages func() []string, opts ChatOptions) Component { return Component{} }
type StatusbarOptions struct {
	BG, FG, Variant, Border, BorderColor string
	PadX, PadY int
	HasPadX, HasPadY, Bold, Dim bool
}
func StatusbarWith(left, right func() string, opts StatusbarOptions) Component { return Component{} }
type MessageOptions struct {
	Variant, Accent, BG, FG, Border, BorderColor, Align string
	PadX, PadY int
	HasPadX, HasPadY, Bold, Dim bool
}
func Message(text func() string, opts MessageOptions) Component { return Component{} }
type CardEntry struct {
	Kind string
	Text func() string
	Bold, Dim bool
	FG, Align string
}
type CardOptions struct {
	Variant, BG, FG, Border, BorderColor, Align string
	PadX, PadY int
	HasPadX, HasPadY, Bold, Dim bool
}
func Card(opts CardOptions, entries ...CardEntry) Component { return Component{} }
`
	if err := os.WriteFile(filepath.Join(stubDir, "tui.go"), []byte(stub), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stubDir, "go.mod"),
		[]byte("module tiki.local/tui\n\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mainGo := filepath.Join(dir, "main.go")
	if err := os.WriteFile(mainGo, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
	goMod := "module tricks.local/program\n\ngo 1.22\n\nrequire tiki.local/tui v0.0.0\n\nreplace tiki.local/tui => " +
		strconv.Quote(filepath.ToSlash(stubDir)) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	build := exec.Command(goPath, "build", "-o", filepath.Join(dir, "program"), mainGo)
	build.Dir = dir
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOTOOLCHAIN=local", "GOFLAGS=-mod=mod", "GOPROXY=off")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("generated Go does not compile against the tui API stub: %v\n%s\n%s", err, output, out)
	}
}

// The owner's panel program: sized cards generate tui.Sized.
func TestGenerateTUIBoxSize(t *testing.T) {
	out := generate(t, "use tui\n\nscreen \"Panel\"\n    row\n        box \"Left\" width 30\n            text \"\"\n        box \"Right\" width 70 height 10\n            text \"\"\n    footer \"q quit\"\n\nstart screen\n")
	for _, want := range []string{
		`tui.Sized(tui.Box("Left", tui.Text("")), 30, 0)`,
		`tui.Sized(tui.Box("Right", tui.Text("")), 70, 10)`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated Go missing %q:\n%s", want, out)
		}
	}
}

func TestGenerateTUIBoxStyleAndNoName(t *testing.T) {
	out := generate(t, "use tui\n\nscreen\n    row\n        box \"Left\" width 20 in cyan bg blue\n            text \"\"\n        box \"Right\" width 30\n            text \"\"\n\nstart screen\n")
	for _, want := range []string{
		`tui.NewApp("")`,
		`tui.Sized(tui.BoxStyled("Left", "cyan", "blue", tui.Text("")), 20, 0)`,
		`tui.Sized(tui.Box("Right", tui.Text("")), 30, 0)`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated Go missing %q:\n%s", want, out)
		}
	}
}

func TestGenerateTUIBorderlessSidebar(t *testing.T) {
	out := generate(t, "use tui\n\nscreen\n    row\n        box \"\" width 25 height full bg gray no border\n            text \"\"\n        box \"\" width 75 height full bg black no border\n            text \"\"\n\nstart screen\n")
	for _, want := range []string{
		`tui.SizedFull(tui.BoxNoBorder("gray", tui.Text("")), 25)`,
		`tui.SizedFull(tui.BoxNoBorder("black", tui.Text("")), 75)`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated Go missing %q:\n%s", want, out)
		}
	}
}

const tuiNewProgram = `use tui

colours = ["red", "blue"]
toppings = ["cheese"]
picked = ""
chosen = [] of text
notes = ""
name = ""
agreed = no
message = ""
show_modal = no
messages = [] of text
greeting = "hello"
count = 3

screen "App"
    theme dark
    title greeting align center in #ff8800 bold
    text "Count: [count]" align center
    badge "NEW" align right in green
    badge greeting in #00aa88
    divider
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
        input "Your name" into name
        textarea "About you" into notes
        confirm "Agree?" into agreed
    box "Stats" width 50 height 10 padding 2 margin 1 align center border rounded in cyan bg #171717
        text "3 items"
    modal "Delete all?" when show_modal
        text "This cannot be undone."
    toast message
    footer greeting
    status greeting align center

on key "enter"
    message = "saved"
    greeting = "hi again"

start screen
`

// The new components generate the runtime calls from the
// agreed API: live text getters, badge, divider, spacer,
// aligned, choose, checkboxes, textarea, tabs, form, modal,
// toast, log, theme, and BoxWith for the new box tails.
func TestGenerateTUINewComponents(t *testing.T) {
	out := generate(t, tuiNewProgram)
	for _, want := range []string{
		`app := tui.NewApp("App")`,
		`app.Theme("dark")`,
		`tui.Aligned(tui.Styled(tui.TitleFn(func() string { return greeting }), "#ff8800 bold"), "center")`,
		`tui.Aligned(tui.TextFn(func() string { return "Count: " + fmt.Sprint(count) }), "center")`,
		`tui.Aligned(tui.Badge("NEW", "green"), "right")`,
		`tui.BadgeFn(func() string { return greeting }, "#00aa88")`,
		`tui.Divider("")`,
		`tui.Divider("gray")`,
		`tui.Spacer(1)`,
		`tui.Spacer(3)`,
		`tui.Choose(func() []string { return colours }, &picked)`,
		`tui.Checkboxes(func() []string { return toppings }, &chosen)`,
		`tui.Textarea("Write your notes", &notes)`,
		`tui.LogView(func() []string { return messages })`,
		`tui.Tabs(tui.Tab("Home", tui.Text("Welcome")), tui.Tab("Settings", tui.Text("Options")))`,
		`tui.Form("Sign up", tui.Input("Your name", &name), tui.Textarea("About you", &notes), tui.Confirm("Agree?", &agreed))`,
		`tui.Sized(tui.BoxWith("Stats", tui.BoxOptions{Padding: 2, Margin: 1, Align: "center", Border: "rounded", Style: "cyan", BG: "#171717"}, tui.Text("3 items")), 50, 10)`,
		`tui.Modal("Delete all?", &show_modal, tui.Text("This cannot be undone."))`,
		`tui.Toast(&message)`,
		`tui.FooterFn(func() string { return greeting })`,
		`tui.Aligned(tui.StatusFn(func() string { return greeting }), "center")`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated Go missing %q:\n%s", want, out)
		}
	}
	// Theme applies before the components are added, and is not
	// itself a component in app.Add.
	if strings.Index(out, `app.Theme("dark")`) > strings.Index(out, "app.Add(") {
		t.Errorf("app.Theme should come before app.Add:\n%s", out)
	}
}

// Plain written words stay on the plain constructors (they
// never change); BoxWith is used only when a new box tail is
// written, with the usual padding spelled out so an explicit
// padding 0 still means no padding.
func TestGenerateTUIBoxWithAndPlainText(t *testing.T) {
	out := generate(t, "use tui\nscreen\n    title \"Hi\"\n    text \"hello\" align center in red bold\n    box \"A\" align center\n        text \"x\"\n    box \"B\" padding 0\n        text \"x\"\n    box \"C\" border double bg blue\n        text \"x\"\n    box \"\" margin 1 bg gray no border\n        text \"x\"\n    box \"D\" in cyan\n        text \"x\"\nstart screen\n")
	for _, want := range []string{
		`tui.Title("Hi")`,
		`tui.Aligned(tui.Styled(tui.Text("hello"), "red bold"), "center")`,
		`tui.BoxWith("A", tui.BoxOptions{Padding: 1, Align: "center"}, tui.Text("x"))`,
		`tui.BoxWith("B", tui.BoxOptions{Padding: 0}, tui.Text("x"))`,
		`tui.BoxWith("C", tui.BoxOptions{Padding: 1, Border: "double", BG: "blue"}, tui.Text("x"))`,
		`tui.BoxWith("", tui.BoxOptions{Padding: 0, Margin: 1, BG: "gray", NoBorder: true}, tui.Text("x"))`,
		`tui.BoxStyled("D", "cyan", "", tui.Text("x"))`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated Go missing %q:\n%s", want, out)
		}
	}
}

const tuiHighLevelProgram = `use tui

messages = ["user: hi", "ai: hello"]
message = ""
path = "~/todo-tui"

screen
    theme dark
    row
        column
            chat messages accent #5c8aff
            prompt "Ask anything..." into message height 5 accent #5c8aff bg #171717
                meta "Build"
        sidebar right width 30 bg #111111
            section "Context"
            item "7,956 tokens"
            item "Figma" value "Connected" dot green
    statusbar left path right "ctrl+p commands"

on key "enter"
    add "user: [message]" to messages
    message = ""

start screen
`

// High-level components generate the runtime calls: chat and
// sidebar entries and statusbar sides are live getters, the
// prompt carries its options and meta getter, and the sidebar
// is full-height at its width percent.
func TestGenerateTUIHighLevelComponents(t *testing.T) {
	out := generate(t, tuiHighLevelProgram)
	for _, want := range []string{
		`tui.ChatWith(func() []string { return messages }, tui.ChatOptions{Accent: "#5c8aff", BG: ""})`,
		`tui.Prompt("Ask anything...", &message, tui.PromptOptions{Accent: "#5c8aff", BG: "#171717", Height: 5, MetaFn: func() string { return "Build" }})`,
		`tui.SizedFull(tui.Sidebar(tui.SidebarOptions{Side: "right", BG: "#111111"}, tui.SidebarEntry{Kind: "section", Label: func() string { return "Context" }}, tui.SidebarEntry{Kind: "item", Label: func() string { return "7,956 tokens" }}, tui.SidebarEntry{Kind: "item", Label: func() string { return "Figma" }, Value: func() string { return "Connected" }, Dot: "green"}), 30)`,
		`tui.StatusbarWith(func() string { return path }, func() string { return "ctrl+p commands" }, tui.StatusbarOptions{BG: ""})`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated Go missing %q:\n%s", want, out)
		}
	}
}

func TestGenerateTUIHighLevelCompilesAgainstStub(t *testing.T) {
	compileAgainstTUIStub(t, tuiHighLevelProgram)
}
