package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mubasher-chaudhary/Tricks/internal/tiki"
)

// tricks new --template tui scaffolds the hello screen, with
// the needs line and the install step visible.
func TestNewProjectTemplateTUI(t *testing.T) {
	root := t.TempDir()
	path, err := NewProjectTemplate(filepath.Join(root, "hello-tui"), "tui")
	if err != nil {
		t.Fatalf("NewProjectTemplate tui: %v", err)
	}
	main, err := os.ReadFile(filepath.Join(path, "main.trx"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"tiki install tui", "use tui", `screen "hello-tui"`,
		"list todos", `input "Add a todo" into new_todo`,
		`on key "enter"`, "start screen",
	} {
		if !strings.Contains(string(main), want) {
			t.Errorf("main.trx missing %q:\n%s", want, main)
		}
	}
	info, err := os.ReadFile(filepath.Join(path, "tricks.info"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(info), `needs tui "1.3.33"`) {
		t.Errorf("tricks.info missing needs tui:\n%s", info)
	}
	if _, err := NewProjectTemplate(filepath.Join(root, "nope"), "banana"); err == nil ||
		!strings.Contains(err.Error(), "web, tui") {
		t.Errorf("unknown template err = %v, want the template list", err)
	}
}

// writeVendoredTUILib creates a fake official tui library with
// one vendored dependency, in a folder with spaces: the shape
// libs/tui ships (api.trx, native Go package, go/vendor tree
// from go mod vendor, so the vendored module folder holds no
// go.mod of its own).
func writeVendoredTUILib(t *testing.T, dir string) {
	t.Helper()
	files := map[string]string{
		"tricks.info": "name \"tui\"\nversion \"1.3.33\"\nentry \"api.trx\"\n" +
			"description \"Fake official tui for tests.\"\nnative yes\n",
		"api.trx":   "-- fake tui surface for tests\n",
		"README.md": "# tui\n",
		"go/go.mod": "module tiki.local/tui\n\ngo 1.22\n\nrequire example.com/greetdep v1.2.3\n",
		"go/tui.go": "package tui\n\n" +
			"import (\n\t\"fmt\"\n\n\t\"example.com/greetdep\"\n)\n\n" +
			"type Component struct{ text string }\n" +
			"type App struct{ name string }\n\n" +
			"func NewApp(name string) *App { return &App{name: name} }\n" +
			"func (a *App) Add(components ...Component) {}\n" +
			"func (a *App) OnKey(key string, handler func()) {}\n" +
			"func (a *App) OnSelect(handler func(index int, item string)) {}\n" +
			"func (a *App) OnSubmit(handler func(value string)) {}\n" +
			"func (a *App) Run() error { fmt.Println(greetdep.Greeting(a.name)); return nil }\n\n" +
			"func Title(text string) Component { return Component{text} }\n" +
			"func Text(text string) Component { return Component{text} }\n" +
			"func Footer(text string) Component { return Component{text} }\n" +
			"func StatusBar(text string) Component { return Component{text} }\n" +
			"func Spinner(text string) Component { return Component{text} }\n" +
			"func Styled(c Component, style string) Component { return c }\n" +
			"func Box(title string, children ...Component) Component { return Component{title} }\n" +
			"func BoxStyled(title, style, bg string, children ...Component) Component { return Component{title} }\n" +
			"func BoxNoBorder(bg string, children ...Component) Component { return Component{bg} }\n" +
			"func Sized(c Component, width, height int) Component { return c }\n" +
			"func SizedFull(c Component, width int) Component { return c }\n" +
			"func Row(children ...Component) Component { return Component{} }\n" +
			"func Column(children ...Component) Component { return Component{} }\n" +
			"func List(items func() []string) Component { return Component{} }\n" +
			"func Input(prompt string, target *string) Component { return Component{prompt} }\n" +
			"func Confirm(prompt string, target *bool) Component { return Component{prompt} }\n" +
			"func Table(headers []string, rows func() [][]string) Component { return Component{} }\n" +
			"func Progress(label string, value func() float64) Component { return Component{label} }\n" +
			"func (a *App) Theme(name string) {}\n" +
			"func TitleFn(f func() string) Component { return Component{} }\n" +
			"func TextFn(f func() string) Component { return Component{} }\n" +
			"func FooterFn(f func() string) Component { return Component{} }\n" +
			"func StatusFn(f func() string) Component { return Component{} }\n" +
			"func Badge(text, style string) Component { return Component{text} }\n" +
			"func BadgeFn(f func() string, style string) Component { return Component{} }\n" +
			"func Divider(style string) Component { return Component{} }\n" +
			"func Spacer(lines int) Component { return Component{} }\n" +
			"func Aligned(c Component, align string) Component { return c }\n" +
			"func Choose(items func() []string, v *string) Component { return Component{} }\n" +
			"func Checkboxes(items func() []string, v *[]string) Component { return Component{} }\n" +
			"func Textarea(prompt string, v *string) Component { return Component{prompt} }\n" +
			"func Tab(label string, children ...Component) Component { return Component{label} }\n" +
			"func Tabs(tabs ...Component) Component { return Component{} }\n" +
			"func Modal(title string, show *bool, children ...Component) Component { return Component{title} }\n" +
			"func Toast(message *string) Component { return Component{} }\n" +
			"func Form(title string, fields ...Component) Component { return Component{title} }\n" +
			"func LogView(lines func() []string) Component { return Component{} }\n" +
			"type BoxOptions struct { Padding, Margin int; Align, Border, Style, BG string; NoBorder bool }\n" +
			"func BoxWith(title string, opts BoxOptions, children ...Component) Component { return Component{title} }\n",
		"go/vendor/modules.txt": "# example.com/greetdep v1.2.3\n" +
			"## explicit; go 1.22\nexample.com/greetdep\n",
		"go/vendor/example.com/greetdep/greet.go": "package greetdep\n\n" +
			"func Greeting(name string) string { return \"screen \" + name + \" ready\" }\n",
	}
	for rel, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// The vendored done-test: tiki install tui with no flag
// (official), vendor tree copied and checksum-covered, then
// run and build offline through the vendored dependency, in a
// folder with spaces.
func TestRunWithVendoredTUILib(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Mubasher Developer", "workspace")
	bundled := filepath.Join(root, "libs")
	writeVendoredTUILib(t, filepath.Join(bundled, "tui"))
	project := filepath.Join(root, "hello-tui")
	if _, err := NewProjectTemplate(project, "tui"); err != nil {
		t.Fatal(err)
	}
	opts := tiki.Options{ProjectDir: project,
		CacheDir: filepath.Join(root, "tiki-cache"), BundledDir: bundled,
		Stdout: &bytes.Buffer{}}
	// AllowNative deliberately false: official installs simple.
	lock, err := tiki.Install(opts, []string{"tui"})
	if err != nil {
		t.Fatalf("tiki install tui (no flag): %v", err)
	}
	if len(lock) != 1 || lock[0].Name != "tui" || !lock[0].Native || !lock[0].Official {
		t.Fatalf("lock = %+v, want native official tui", lock)
	}
	vendored := filepath.Join(project, "tiki_libs", "tui", "go", "vendor",
		"example.com", "greetdep", "greet.go")
	if _, err := os.Stat(vendored); err != nil {
		t.Errorf("vendored file not installed: %v", err)
	}

	cacheRoot := filepath.Join(root, "run cache")
	var stdout, stderr bytes.Buffer
	code, err := Run(Options{File: project, Stdout: &stdout, Stderr: &stderr, CacheRoot: cacheRoot})
	if err != nil || code != 0 {
		t.Fatalf("Run code=%d err=%v stderr=%s", code, err, stderr.String())
	}
	if !strings.Contains(stdout.String(), "screen hello-tui ready") {
		t.Errorf("output = %q, want the vendored greeting", stdout.String())
	}

	exePath, err := Build(project, BuildOptions{CacheRoot: cacheRoot})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if _, err := os.Stat(exePath); err != nil {
		t.Errorf("built program missing: %v", err)
	}
	goMod, err := os.ReadFile(filepath.Join(project, "build", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"example.com/greetdep v1.2.3",
		"replace example.com/greetdep =>",
		"replace tiki.local/tui =>",
		"Mubasher Developer",
	} {
		if !strings.Contains(string(goMod), want) {
			t.Errorf("build/go.mod missing %q:\n%s", want, goMod)
		}
	}
}

// writeNativeGoMod picks the newest go directive and replaces
// a vendored module that already holds a go.mod in place, at
// its folder under go/vendor/.
func TestWriteNativeGoModVendored(t *testing.T) {
	root := filepath.Join(t.TempDir(), "with space")
	libDir := filepath.Join(root, "tui")
	files := map[string]string{
		"go/go.mod": "module tiki.local/tui\n\ngo 1.23\n\nrequire example.com/dep v2.0.0\n",
		"go/tui.go": "package tui\n",
		"go/vendor/modules.txt": "# example.com/dep v2.0.0\n" +
			"## explicit; go 1.23\nexample.com/dep\n",
		"go/vendor/example.com/dep/dep.go": "package dep\n",
		"go/vendor/example.com/dep/go.mod": "module example.com/dep\n\ngo 1.23\n",
	}
	for rel, content := range files {
		path := filepath.Join(libDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	compileDir := filepath.Join(root, "compile")
	if err := os.MkdirAll(compileDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeNativeGoMod(compileDir, []nativeBuildLib{{Name: "tui", Dir: libDir}}); err != nil {
		t.Fatalf("writeNativeGoMod: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(compileDir, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		"go 1.23\n",
		"example.com/dep v2.0.0",
		`tiki.local/tui v0.0.0`,
		"replace example.com/dep => \"",
		"vendor/example.com/dep\"",
		"with space",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("go.mod missing %q:\n%s", want, text)
		}
	}
	if _, err := os.Stat(filepath.Join(compileDir, ".tricks-vendor")); !os.IsNotExist(err) {
		t.Errorf("module with its own go.mod should replace in place, not materialise")
	}
}
