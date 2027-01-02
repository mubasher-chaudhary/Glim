package tiki

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sidebarSource = "-- sidebar\nuse tui\n\ncomponent sidebar\n    prop --right\n    prop w-30\n    section \"Context\"\n"

func writeBundledComponents(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sidebar.trx"), []byte(sidebarSource), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sidebar-01.trx"), []byte(sidebarSource), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// tiki add copies the bundled component offline, refuses to
// overwrite without --force, and overwrites with it.
func TestAddComponentBundledOffline(t *testing.T) {
	project := t.TempDir()
	var out bytes.Buffer
	opts := Options{ProjectDir: project, ComponentsDir: writeBundledComponents(t), Stdout: &out}
	if err := AddComponent(opts, "@tui/sidebar", false); err != nil {
		t.Fatalf("add: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(project, "components", "sidebar.trx"))
	if err != nil {
		t.Fatalf("copied file: %v", err)
	}
	if string(data) != sidebarSource {
		t.Errorf("copied source = %q, want the bundled source", data)
	}
	if !strings.Contains(out.String(), "use sidebar") {
		t.Errorf("output = %q, want the use line named", out.String())
	}
	// Numbered preset copies too.
	if err := AddComponent(opts, "@tui/sidebar-01", false); err != nil {
		t.Fatalf("add preset: %v", err)
	}
	// The user edits their copy; a second add must refuse and
	// leave the edit untouched.
	edited := sidebarSource + "-- my edit\n"
	dest := filepath.Join(project, "components", "sidebar.trx")
	if err := os.WriteFile(dest, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := AddComponent(opts, "@tui/sidebar", false); err == nil {
		t.Fatal("second add should refuse without --force")
	} else if !strings.Contains(err.Error(), "--force") {
		t.Errorf("refusal = %v, want --force named", err)
	}
	if data, _ := os.ReadFile(dest); string(data) != edited {
		t.Errorf("refused add changed the file: %q", data)
	}
	if err := AddComponent(opts, "@tui/sidebar", true); err != nil {
		t.Fatalf("add --force: %v", err)
	}
	if data, _ := os.ReadFile(dest); string(data) != sidebarSource {
		t.Errorf("forced add = %q, want the official source again", data)
	}
}

func TestAddComponentBadSpec(t *testing.T) {
	opts := Options{ProjectDir: t.TempDir(), ComponentsDir: writeBundledComponents(t)}
	for _, spec := range []string{"sidebar", "@tui/banana", "@web/sidebar", "@tui/sidebar-x", "@tui/../sidebar"} {
		if err := AddComponent(opts, spec, false); err == nil {
			t.Errorf("AddComponent(%q) should fail", spec)
		}
	}
}

// Online: the registry components section names the file and
// its checksum; a mismatch writes nothing.
func TestAddComponentRegistryChecksum(t *testing.T) {
	checksum := ComponentChecksum([]byte(sidebarSource))
	index := fmt.Sprintf(`{"version":1,"libraries":[],"components":[
		{"name":"sidebar","description":"Side panel.","version":"1.3.33","checksum":%q,"path":"components/sidebar.trx"}]}`, checksum)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/registry/index.json":
			fmt.Fprint(w, index)
		case "/components/sidebar.trx":
			fmt.Fprint(w, sidebarSource)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	project := t.TempDir()
	opts := Options{
		ProjectDir:    project,
		ComponentsDir: t.TempDir(), // nothing bundled: online path
		RegistryURL:   server.URL + "/registry/index.json",
		CacheDir:      t.TempDir(),
	}
	if err := AddComponent(opts, "@tui/sidebar", false); err != nil {
		t.Fatalf("registry add: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(project, "components", "sidebar.trx")); err != nil || string(data) != sidebarSource {
		t.Errorf("registry copy = %q, %v", data, err)
	}

	// Wrong checksum: hard error, no file.
	badIndex := strings.Replace(index, checksum, strings.Repeat("0", 64), 1)
	badServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/registry/index.json" {
			fmt.Fprint(w, badIndex)
			return
		}
		fmt.Fprint(w, sidebarSource)
	}))
	defer badServer.Close()
	project2 := t.TempDir()
	opts.ProjectDir = project2
	opts.RegistryURL = badServer.URL + "/registry/index.json"
	opts.CacheDir = t.TempDir()
	if err := AddComponent(opts, "@tui/sidebar", false); err == nil {
		t.Fatal("checksum mismatch should fail")
	}
	if _, err := os.Stat(filepath.Join(project2, "components", "sidebar.trx")); !os.IsNotExist(err) {
		t.Errorf("checksum mismatch still wrote a file")
	}
}

// Registry validation covers the components section.
func TestRegistryComponentsValidation(t *testing.T) {
	good := fmt.Sprintf(`{"version":1,"libraries":[],"components":[
		{"name":"sidebar-01","description":"Right info panel.","version":"1.3.33","checksum":%q,"path":"components/sidebar-01.trx"}]}`,
		strings.Repeat("a", 64))
	if _, err := ParseRegistryIndex([]byte(good)); err != nil {
		t.Errorf("valid components section rejected: %v", err)
	}
	bad := []string{
		`{"version":1,"libraries":[],"components":[{"name":"banana","description":"x","version":"1.0.0","checksum":"` + strings.Repeat("a", 64) + `","path":"components/banana.trx"}]}`,
		`{"version":1,"libraries":[],"components":[{"name":"sidebar","description":"","version":"1.0.0","checksum":"` + strings.Repeat("a", 64) + `","path":"components/sidebar.trx"}]}`,
		`{"version":1,"libraries":[],"components":[{"name":"sidebar","description":"x","version":"banana","checksum":"` + strings.Repeat("a", 64) + `","path":"components/sidebar.trx"}]}`,
		`{"version":1,"libraries":[],"components":[{"name":"sidebar","description":"x","version":"1.0.0","checksum":"abc","path":"components/sidebar.trx"}]}`,
		`{"version":1,"libraries":[],"components":[{"name":"sidebar","description":"x","version":"1.0.0","checksum":"` + strings.Repeat("a", 64) + `","path":"../sidebar.trx"}]}`,
		`{"version":1,"libraries":[],"components":[
			{"name":"sidebar","description":"x","version":"1.0.0","checksum":"` + strings.Repeat("a", 64) + `","path":"components/sidebar.trx"},
			{"name":"sidebar","description":"y","version":"1.0.0","checksum":"` + strings.Repeat("b", 64) + `","path":"components/sidebar.trx"}]}`,
	}
	for i, doc := range bad {
		if _, err := ParseRegistryIndex([]byte(doc)); err == nil {
			t.Errorf("bad components section %d accepted", i)
		}
	}
}
