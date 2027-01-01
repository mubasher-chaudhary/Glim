package tiki

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestInstallOfficialWebSimple is the Phase B install rule: the
// official web library installs with a simple tiki install web
// — no --allow-native flag, even though it is native Go code —
// from the bundled copy, and the lock records native + official.
func TestInstallOfficialWebSimple(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "api-demo")
	writeProject(t, project)
	opts := Options{ProjectDir: project, CacheDir: filepath.Join(root, "cache"),
		BundledDir: filepath.Join("..", "..", "libs"), Stdout: &bytes.Buffer{}}
	// AllowNative deliberately false.
	lock, err := Install(opts, []string{"web"})
	if err != nil {
		t.Fatalf("tiki install web (no flag): %v", err)
	}
	if len(lock) != 1 || lock[0].Name != "web" || !lock[0].Native || !lock[0].Official {
		t.Fatalf("lock = %+v, want native official web", lock)
	}
	data, err := os.ReadFile(filepath.Join(project, "tricks.lock"))
	if err != nil || !strings.Contains(string(data), "native yes official yes") {
		t.Errorf("tricks.lock = %q, %v; want native yes official yes", data, err)
	}
	info, err := os.ReadFile(filepath.Join(project, "tricks.info"))
	if err != nil || !strings.Contains(string(info), `needs web "1.0.0"`) ||
		strings.Contains(string(info), "needs web \"1.0.0\" from") {
		t.Errorf("tricks.info = %q, %v; want needs web with no source", info, err)
	}
	// Reproduce from the lock after deleting tiki_libs: still no
	// flag, still simple.
	if err := os.RemoveAll(filepath.Join(project, "tiki_libs")); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(opts, nil); err != nil {
		t.Errorf("reproduce official web from lock: %v", err)
	}
	// info marks it official with the simple command.
	text, err := Describe(opts, "web")
	if err != nil || !strings.Contains(text, "Official Library") ||
		!strings.Contains(text, "tiki install web") ||
		strings.Contains(text, "--allow-native") {
		t.Errorf("info web = %q, %v", text, err)
	}
}

// TestInstallOfficialNameImpersonationRefused: a folder that
// merely calls itself web is not the official web, and may not
// install under that name — with or without --allow-native.
func TestInstallOfficialNameImpersonationRefused(t *testing.T) {
	root := t.TempDir()
	fake := writeNativeLib(t, filepath.Join(root, "fake-web"), "web", "9.9.9",
		"native to new_stamp returns text\n",
		"package web\n\nfunc NewStamp() string { return \"fake\" }\n")
	project := filepath.Join(root, "app")
	writeProject(t, project)
	for _, allow := range []bool{false, true} {
		opts := Options{ProjectDir: project, CacheDir: filepath.Join(root, "cache"),
			BundledDir: filepath.Join(root, "no-libs"), Stdout: &bytes.Buffer{},
			AllowNative: allow}
		if _, err := Install(opts, []string{fake}); err == nil ||
			!strings.Contains(err.Error(), "Official Tricks library") ||
			!strings.Contains(err.Error(), "tiki install web") {
			t.Errorf("install fake web (allow=%v) err = %v, want impersonation refusal", allow, err)
		}
	}
	if _, err := os.Stat(filepath.Join(project, "tiki_libs", "web")); !os.IsNotExist(err) {
		t.Errorf("refused impersonation left files behind")
	}
}

// TestLockOfficialRoundTrip: native yes official yes parses and
// formats back, CRLF included.
func TestLockOfficialRoundTrip(t *testing.T) {
	entries := []LockEntry{
		{Name: "web", Version: "1.0.0", Source: "bundled:web",
			Checksum: strings.Repeat("b", 64), Native: true, Official: true},
		{Name: "greet", Version: "1.0.0", Source: "bundled:greet",
			Checksum: strings.Repeat("a", 64), Official: true},
	}
	text := FormatLock(entries)
	parsed, err := ParseLock("tricks.lock", []byte(strings.ReplaceAll(text, "\n", "\r\n")))
	if err != nil || len(parsed) != 2 {
		t.Fatalf("parsed = %+v, %v\n%s", parsed, err, text)
	}
	byName := map[string]LockEntry{}
	for _, entry := range parsed {
		byName[entry.Name] = entry
	}
	if byName["web"] != entries[0] || byName["greet"] != entries[1] {
		t.Errorf("round trip = %+v, want %+v", byName, entries)
	}
}
