package tiki

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeNativeLib creates a minimal valid native library: api.trx
// declarations plus a Go package implementing them.
func writeNativeLib(t *testing.T, dir, name, version, api, goCode string) string {
	t.Helper()
	files := map[string]string{
		"tricks.info": "name \"" + name + "\"\nversion \"" + version +
			"\"\nentry \"api.trx\"\ndescription \"Test native library.\"\nnative yes\n",
		"api.trx":              api,
		"README.md":            "# " + name + "\n",
		"docs/" + name + ".md": "# " + name + " reference\n",
		"go/go.mod":            "module tiki.local/" + name + "\n\ngo 1.22\n",
		"go/" + name + ".go":   goCode,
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
	return dir
}

const stampAPI = "native to new_stamp returns text\n" +
	"native to normalize_stamp value text returns text can fail\n"

const stampGo = "package stamp\n\n" +
	"func NewStamp() string { return \"3f6b2a90-4c1d-4e8a-9b2f-1a2b3c4d5e6f\" }\n" +
	"func NormalizeStamp(value string) (string, error) { return value, nil }\n"

func TestParseInfoAndLockNative(t *testing.T) {
	info, err := ParseInfo("tricks.info", []byte(
		"name \"stamp\"\r\nversion \"1.0.0\"\r\nentry \"api.trx\"\r\nnative yes\r\n"))
	if err != nil || !info.Native {
		t.Fatalf("info = %+v, %v", info, err)
	}
	if _, err := ParseInfo("tricks.info", []byte("native maybe\n")); err == nil {
		t.Errorf("native maybe accepted, want error")
	}
	entries := []LockEntry{
		{Name: "stamp", Version: "1.0.0", Source: "bundled:stamp",
			Checksum: strings.Repeat("a", 64), Native: true},
	}
	text := FormatLock(entries)
	if !strings.Contains(text, "native yes") {
		t.Errorf("lock text missing native yes:\n%s", text)
	}
	parsed, err := ParseLock("tricks.lock", []byte(strings.ReplaceAll(text, "\n", "\r\n")))
	if err != nil || len(parsed) != 1 || parsed[0] != entries[0] {
		t.Errorf("parsed = %+v, %v", parsed, err)
	}
}

func TestInstallNativeRefusesWithoutConsent(t *testing.T) {
	root := t.TempDir()
	lib := writeNativeLib(t, filepath.Join(root, "libs", "stamp"), "stamp", "1.0.0", stampAPI, stampGo)
	project := filepath.Join(root, "app")
	writeProject(t, project)
	opts := Options{ProjectDir: project, CacheDir: filepath.Join(root, "cache"),
		BundledDir: filepath.Join(root, "libs"), Stdout: &bytes.Buffer{}}

	// Bundled official native libs still need the flag.
	if _, err := Install(opts, []string{"stamp"}); err == nil ||
		!strings.Contains(err.Error(), "--allow-native") ||
		!strings.Contains(err.Error(), "Nothing was installed") {
		t.Fatalf("install without consent err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(project, "tiki_libs", "stamp")); !os.IsNotExist(err) {
		t.Errorf("refused install left files behind")
	}
	if _, err := os.Stat(filepath.Join(project, "tricks.lock")); !os.IsNotExist(err) {
		t.Errorf("refused install wrote a lock")
	}

	opts.AllowNative = true
	lock, err := Install(opts, []string{"stamp"})
	if err != nil {
		t.Fatalf("Install with consent: %v", err)
	}
	if len(lock) != 1 || !lock[0].Native {
		t.Fatalf("lock = %+v, want native entry", lock)
	}
	// Reproduce from the lock needs no flag: consent is recorded.
	opts.AllowNative = false
	if err := os.RemoveAll(filepath.Join(project, "tiki_libs")); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(opts, nil); err != nil {
		t.Errorf("reproduce from lock: %v", err)
	}
	// Removing works like any library.
	if err := Remove(opts, "stamp"); err != nil {
		t.Errorf("Remove: %v", err)
	}
	_ = lib
}

func TestCheckLibNativeValidation(t *testing.T) {
	root := t.TempDir()
	good := writeNativeLib(t, filepath.Join(root, "stamp"), "stamp", "1.0.0", stampAPI, stampGo)
	text, err := CheckLib(Options{}, good, "owner/stamp", "")
	if err != nil {
		t.Fatalf("CheckLib good: %v", err)
	}
	if !strings.Contains(text, `"native": true`) {
		t.Errorf("check-lib entry missing native true:\n%s", text)
	}
	// The shipped native example passes its own gate.
	example := filepath.Join("..", "..", "examples", "native-lib-example", "stamp")
	if _, err := CheckLib(Options{}, example,
		"mubasher-chaudhary/Tricks", "examples/native-lib-example/stamp"); err != nil {
		t.Errorf("CheckLib examples/native-lib-example/stamp: %v", err)
	}

	cases := map[string]struct{ api, goCode, want string }{
		"missing func": {stampAPI,
			"package stamp\n\nfunc NewStamp() string { return \"\" }\n",
			"no func NormalizeStamp"},
		"wrong signature": {stampAPI,
			"package stamp\n\nfunc NewStamp() int { return 0 }\n" +
				"func NormalizeStamp(value string) (string, error) { return value, nil }\n",
			"must be exactly"},
		"cgo": {stampAPI,
			"package stamp\n\nimport \"C\"\n\n" +
				"func NewStamp() string { return \"\" }\n" +
				"func NormalizeStamp(value string) (string, error) { return value, nil }\n",
			"cgo"},
		"external import": {stampAPI,
			"package stamp\n\nimport _ \"example.com/thing\"\n\n" +
				"func NewStamp() string { return \"\" }\n" +
				"func NormalizeStamp(value string) (string, error) { return value, nil }\n",
			"standard library"},
		"wrong package": {stampAPI,
			"package other\n\nfunc NewStamp() string { return \"\" }\n" +
				"func NormalizeStamp(value string) (string, error) { return value, nil }\n",
			"package stamp"},
	}
	for name, c := range cases {
		dir := writeNativeLib(t, filepath.Join(root, "bad-"+strings.ReplaceAll(name, " ", "-")),
			"stamp", "1.0.0", c.api, c.goCode)
		if _, err := CheckLib(Options{}, dir, "owner/stamp", ""); err == nil ||
			!strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want mention of %q", name, err, c.want)
		}
		// Install-time validation refuses the same libraries.
		if _, err := ValidateLib(dir); err == nil {
			t.Errorf("%s: ValidateLib succeeded, want error", name)
		}
	}
}
