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
	goPath, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not on PATH")
	}
	out := generate(t, tuiProgram)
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
