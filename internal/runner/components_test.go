package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mubasher-chaudhary/Tricks/internal/tiki"
)

func writeComponentProject(t *testing.T, main string, components map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.trx"), []byte(main), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, source := range components {
		path := filepath.Join(dir, "components", name+".trx")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tiki.Install(tiki.Options{
		ProjectDir: dir,
		BundledDir: filepath.Join("..", "..", "libs"),
	}, []string{"tui"}); err != nil {
		t.Fatalf("install tui: %v", err)
	}
	return dir
}

const sidebarDecl = `use tui

component sidebar
    prop --right
    prop w-30
    prop py-2
    prop px-3
    prop bg-[#111111]
    section "Context"
    item "Figma" value "Connected" dot-green
`

// use sidebar loads components/sidebar.trx: its defaults and
// default content reach the generated code, and a usage prop
// overrides a default of the same family.
func TestUseSidebarLoadsCopiedComponent(t *testing.T) {
	dir := writeComponentProject(t, `use tui
use sidebar

screen
    row
        text "body"
        sidebar w-25

start screen
`, map[string]string{"sidebar": sidebarDecl})
	if _, err := CheckTarget(dir); err != nil {
		t.Fatalf("check: %v", err)
	}
	proj, err := loadProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	code, err := proj.generate()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`tui.Sidebar(tui.SidebarOptions{Side: "right", BG: "#111111"`,
		"PadX: 3", "PadY: 2",
		`"Context"`, `"Figma"`, `"Connected"`, `Dot: "green"`,
		"tui.SizedFull(", ", 25)",
	} {
		if !strings.Contains(code, want) {
			t.Errorf("generated code missing %q:\n%s", want, code)
		}
	}
}

// Numbered presets load the same way: use sidebar-01 reads
// components/sidebar-01.trx.
func TestUseNumberedPresetLoads(t *testing.T) {
	dir := writeComponentProject(t, `use tui
use sidebar-01

screen
    sidebar

start screen
`, map[string]string{"sidebar-01": sidebarDecl})
	if _, err := CheckTarget(dir); err != nil {
		t.Fatalf("check preset: %v", err)
	}
}

// A missing copied component names the copy command.
func TestUseMissingComponentError(t *testing.T) {
	dir := t.TempDir()
	main := "use tui\nuse sidebar\n\nscreen\n    sidebar\n\nstart screen\n"
	if err := os.WriteFile(filepath.Join(dir, "main.trx"), []byte(main), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := CheckTarget(dir)
	if err == nil || !strings.Contains(err.Error(), "tiki add @tui/sidebar") {
		t.Errorf("missing component err = %v, want tiki add @tui/sidebar named", err)
	}
}
