package tiki

import (
	"archive/zip"
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeLib creates a minimal valid library folder.
func writeLib(t *testing.T, dir, name, version, body string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	info := "name \"" + name + "\"\nversion \"" + version + "\"\nentry \"" + name + ".trx\"\ndescription \"Test library.\"\n"
	files := map[string]string{
		"tricks.info":          info,
		name + ".trx":          body,
		"README.md":            "# " + name + "\n",
		"docs/" + name + ".md": "# " + name + " reference\n",
	}
	for rel, content := range files {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(rel)), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func writeProject(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	info := "name \"app\"\nversion \"0.1.0\"\nentry \"main.trx\"\n"
	if err := os.WriteFile(filepath.Join(dir, "tricks.info"), []byte(info), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.trx"), []byte("say \"hi\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestParseInfoWithNeeds(t *testing.T) {
	content := "-- comment\r\nname \"app\"\r\nversion \"0.1.0\"\r\nentry \"main.trx\"\r\ndescription \"An app.\"\r\nneeds greet \"^1.0\" from \"owner/greet\"\r\nneeds helper \"1.2.0\"\r\n"
	info, err := ParseInfo("tricks.info", []byte(content))
	if err != nil {
		t.Fatalf("ParseInfo: %v", err)
	}
	if info.Description != "An app." || len(info.Dependencies) != 2 {
		t.Fatalf("info = %+v", info)
	}
	if info.Dependencies[0] != (Dependency{Name: "greet", Constraint: "^1.0", Source: "owner/greet"}) {
		t.Errorf("dep[0] = %+v", info.Dependencies[0])
	}
	for _, bad := range []string{
		"needs greet\n",
		"needs greet \"banana\"\n",
		"needs greet \"1.0.0\" via \"x\"\n",
		"needs greet \"1.0.0\"\nneeds greet \"1.0.0\"\n",
		"bogus \"x\"\n",
	} {
		if _, err := ParseInfo("tricks.info", []byte(bad)); err == nil {
			t.Errorf("ParseInfo(%q) succeeded, want error", bad)
		}
	}
}

func TestParseLockRoundTrip(t *testing.T) {
	entries := []LockEntry{
		{Name: "greet", Version: "1.0.0", Source: "owner/greet", Checksum: strings.Repeat("a", 64)},
		{Name: "helper", Version: "0.2.1", Source: "../libs/helper", Checksum: strings.Repeat("0123456789abcdef", 4)},
	}
	parsed, err := ParseLock("tricks.lock", []byte(FormatLock(entries)))
	if err != nil {
		t.Fatalf("ParseLock: %v", err)
	}
	if len(parsed) != 2 || parsed[0] != entries[0] || parsed[1] != entries[1] {
		t.Errorf("parsed = %+v", parsed)
	}
	// CRLF tolerance.
	crlf := strings.ReplaceAll(FormatLock(entries), "\n", "\r\n")
	if _, err := ParseLock("tricks.lock", []byte(crlf)); err != nil {
		t.Errorf("ParseLock CRLF: %v", err)
	}
	for _, bad := range []string{
		"lib greet \"1.0\" from \"x\" checksum \"" + strings.Repeat("a", 64) + "\"\n",
		"lib greet \"1.0.0\" from \"x\" checksum \"short\"\n",
		"greet 1.0.0\n",
	} {
		if _, err := ParseLock("tricks.lock", []byte(bad)); err == nil {
			t.Errorf("ParseLock(%q) succeeded, want error", bad)
		}
	}
}

func TestConstraints(t *testing.T) {
	cases := []struct {
		constraint, version string
		want                bool
	}{
		{"1.2.0", "1.2.0", true},
		{"1.2.0", "1.2.1", false},
		{"^1.2", "1.2.0", true},
		{"^1.2", "1.9.9", true},
		{"^1.2", "2.0.0", false},
		{"^1.2", "1.1.9", false},
		{"^0.2", "0.2.9", true},
		{"^0.2", "0.3.0", false},
		{"", "9.9.9", true},
	}
	for _, c := range cases {
		if got := AllowsText(c.constraint, c.version); got != c.want {
			t.Errorf("AllowsText(%q, %q) = %v, want %v", c.constraint, c.version, got, c.want)
		}
	}
}

func TestChecksumDirStableAndSensitive(t *testing.T) {
	dir := writeLib(t, filepath.Join(t.TempDir(), "greet"), "greet", "1.0.0", "to greet name\n    give name\n")
	first, err := ChecksumDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	second, err := ChecksumDir(dir)
	if err != nil || first != second {
		t.Errorf("checksum not stable: %s vs %s (%v)", first, second, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := ChecksumDir(dir)
	if err != nil || changed == first {
		t.Errorf("checksum did not change after edit")
	}
}

func TestValidateLibRejects(t *testing.T) {
	base := t.TempDir()
	// Reserved name.
	reserved := writeLib(t, filepath.Join(base, "json"), "json", "1.0.0", "to x\n    give 1\n")
	if _, err := ValidateLib(reserved); err == nil || !strings.Contains(err.Error(), "built-in") {
		t.Errorf("reserved name err = %v", err)
	}
	// Executable inside.
	evil := writeLib(t, filepath.Join(base, "evil"), "evil", "1.0.0", "to x\n    give 1\n")
	if err := os.WriteFile(filepath.Join(evil, "run.exe"), []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateLib(evil); err == nil || !strings.Contains(err.Error(), "executable") {
		t.Errorf("exe err = %v", err)
	}
	// Bad version.
	badVersion := writeLib(t, filepath.Join(base, "badver"), "badver", "1.0", "to x\n    give 1\n")
	if _, err := ValidateLib(badVersion); err == nil {
		t.Errorf("bad version accepted")
	}
	// Missing entry file.
	noEntry := writeLib(t, filepath.Join(base, "noentry"), "noentry", "1.0.0", "to x\n    give 1\n")
	os.Remove(filepath.Join(noEntry, "noentry.trx"))
	if _, err := ValidateLib(noEntry); err == nil {
		t.Errorf("missing entry accepted")
	}
}

func TestInstallFromLocalFolderListRemove(t *testing.T) {
	root := t.TempDir()
	lib := writeLib(t, filepath.Join(root, "libs", "greet"), "greet", "1.0.0",
		"to greet name\n    give \"Hello, [name]!\"\n")
	project := filepath.Join(root, "app")
	writeProject(t, project)
	var out bytes.Buffer
	opts := Options{ProjectDir: project, CacheDir: filepath.Join(root, "cache"), Stdout: &out}

	lock, err := Install(opts, []string{lib})
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if len(lock) != 1 || lock[0].Name != "greet" || lock[0].Version != "1.0.0" || len(lock[0].Checksum) != 64 {
		t.Fatalf("lock = %+v", lock)
	}
	if _, err := os.Stat(filepath.Join(project, "tiki_libs", "greet", "greet.trx")); err != nil {
		t.Errorf("lib not installed: %v", err)
	}
	infoText, _ := os.ReadFile(filepath.Join(project, "tricks.info"))
	if !strings.Contains(string(infoText), "needs greet \"1.0.0\"") {
		t.Errorf("tricks.info missing needs line:\n%s", infoText)
	}
	// Reinstall is a no-op cache hit.
	out.Reset()
	if _, err := Install(opts, []string{"greet"}); err != nil {
		t.Fatalf("reinstall: %v", err)
	}
	if !strings.Contains(out.String(), "already installed") {
		t.Errorf("reinstall output = %q", out.String())
	}
	// Bare install reproduces from the lock.
	out.Reset()
	if _, err := Install(opts, nil); err != nil {
		t.Fatalf("install from lock: %v", err)
	}
	// List and info.
	entries, err := List(opts)
	if err != nil || len(entries) != 1 || entries[0].Name != "greet" {
		t.Errorf("List = %+v, %v", entries, err)
	}
	text, err := Describe(opts, "greet")
	if err != nil || !strings.Contains(text, "greet 1.0.0") {
		t.Errorf("Describe = %q, %v", text, err)
	}
	// Remove cleans folder, lock and needs line.
	if err := Remove(opts, "greet"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := os.Stat(filepath.Join(project, "tiki_libs", "greet")); !os.IsNotExist(err) {
		t.Errorf("lib folder still there")
	}
	if _, err := os.Stat(filepath.Join(project, "tricks.lock")); !os.IsNotExist(err) {
		t.Errorf("lock file still there")
	}
	infoText, _ = os.ReadFile(filepath.Join(project, "tricks.info"))
	if strings.Contains(string(infoText), "needs greet") {
		t.Errorf("needs line still there:\n%s", infoText)
	}
	if err := Remove(opts, "greet"); err == nil {
		t.Errorf("second Remove succeeded, want error")
	}
	// Cache reinstall: bare name now resolves from the user cache.
	if _, err := Install(opts, []string{"greet"}); err != nil {
		t.Fatalf("install from cache: %v", err)
	}
}

func TestInstallChecksumMismatchIsHardError(t *testing.T) {
	root := t.TempDir()
	lib := writeLib(t, filepath.Join(root, "greet"), "greet", "1.0.0", "to greet name\n    give name\n")
	project := filepath.Join(root, "app")
	writeProject(t, project)
	opts := Options{ProjectDir: project, CacheDir: filepath.Join(root, "cache"), Stdout: &bytes.Buffer{}}
	if _, err := Install(opts, []string{lib}); err != nil {
		t.Fatal(err)
	}
	// Same version, changed contents: explicit reinstall must fail.
	if err := os.WriteFile(filepath.Join(lib, "greet.trx"), []byte("to greet name\n    give \"changed\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Install(opts, []string{lib + "@1.0.0"})
	// A local path with @version: parseSpec treats the whole as a
	// path only when it exists; here it does not, so install by
	// path again after removing the installed copy instead.
	if err == nil {
		os.RemoveAll(filepath.Join(project, "tiki_libs", "greet"))
		_, err = Install(opts, []string{lib})
	}
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Errorf("changed-contents install err = %v, want checksum error", err)
	}
}

func TestInstallFromGitHubZip(t *testing.T) {
	root := t.TempDir()
	lib := writeLib(t, filepath.Join(root, "src"), "greet", "1.2.0",
		"to greet name\n    give \"Hello, [name]!\"\n")
	// Build a GitHub-style zip: one top folder wrapping the lib.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files, err := libFiles(lib)
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range files {
		data, err := os.ReadFile(filepath.Join(lib, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		w, err := zw.Create("greet-1.2.0/" + rel)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	// A traversal attempt must be rejected, in a second zip.
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/owner/greet/zip/v1.2.0" {
			http.NotFound(w, r)
			return
		}
		w.Write(buf.Bytes())
	}))
	defer server.Close()

	project := filepath.Join(root, "app")
	writeProject(t, project)
	opts := Options{
		ProjectDir: project, CacheDir: filepath.Join(root, "cache"),
		Stdout: &bytes.Buffer{}, GitHubBaseURL: server.URL,
	}
	lock, err := Install(opts, []string{"owner/greet@1.2.0"})
	if err != nil {
		t.Fatalf("Install from GitHub: %v", err)
	}
	if len(lock) != 1 || lock[0].Version != "1.2.0" || lock[0].Source != "owner/greet" {
		t.Fatalf("lock = %+v", lock)
	}
	if _, err := os.Stat(filepath.Join(project, "tiki_libs", "greet", "docs", "greet.md")); err != nil {
		t.Errorf("docs not installed: %v", err)
	}
}

func TestDownloadZipRejectsTraversalAndExe(t *testing.T) {
	makeZip := func(entries map[string]string) []byte {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for name, content := range entries {
			w, _ := zw.Create(name)
			w.Write([]byte(content))
		}
		zw.Close()
		return buf.Bytes()
	}
	for name, entries := range map[string]map[string]string{
		"traversal": {"repo-main/../../evil.trx": "say 1\n"},
		"exe":       {"repo-main/run.exe": "MZ"},
	} {
		data := makeZip(entries)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write(data)
		}))
		installer := &installer{opts: Options{GitHubBaseURL: server.URL}}
		if _, err := installer.downloadZip(server.URL + "/o/r/zip/main"); err == nil {
			t.Errorf("%s zip accepted, want rejection", name)
		}
		server.Close()
	}
}

func TestInstallUnknownAndReserved(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "app")
	writeProject(t, project)
	emptyIndex := filepath.Join(root, "index.json")
	if err := os.WriteFile(emptyIndex, []byte(`{"version":1,"libraries":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := Options{ProjectDir: project, CacheDir: filepath.Join(root, "cache"),
		BundledDir: filepath.Join(root, "no-libs"), RegistryURL: emptyIndex,
		Stdout: &bytes.Buffer{}}
	if _, err := Install(opts, []string{"nosuchlib"}); err == nil ||
		!strings.Contains(err.Error(), "registry has no library") {
		t.Errorf("unknown lib err = %v", err)
	}
	// web is an Official Library now: with no bundled copy and
	// an empty registry it is simply not found, not built-in.
	if _, err := Install(opts, []string{"web"}); err == nil ||
		!strings.Contains(err.Error(), "registry has no library") {
		t.Errorf("web lib err = %v", err)
	}
	if IsReserved("web") || !IsOfficialName("web") {
		t.Errorf("web must be an official library name, not reserved")
	}
	// Standard library modules are never installed: the message
	// says so and names the use line (Phase A: uuid included).
	for _, name := range []string{"uuid", "files", "json"} {
		if _, err := Install(opts, []string{name}); err == nil ||
			!strings.Contains(err.Error(), "part of the Tricks standard library") ||
			!strings.Contains(err.Error(), "use "+name) {
			t.Errorf("install %s err = %v, want standard library message", name, err)
		}
		if text, err := Describe(opts, name); err != nil ||
			!strings.Contains(text, "standard library") {
			t.Errorf("info %s = %q, %v", name, text, err)
		}
	}
	if !IsStdlib("uuid") || !IsReserved("uuid") {
		t.Errorf("uuid must be both standard library and reserved")
	}
}

// TestInstallDropsStdlibFromOldLock: a project locked before
// Phase A still lists uuid; reproducing it drops uuid from the
// lock and needs lines with a note, instead of fetching a
// library that no longer exists.
func TestInstallDropsStdlibFromOldLock(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "app")
	writeProject(t, project)
	info := "name \"app\"\nversion \"0.1.0\"\nentry \"main.trx\"\nneeds uuid \"1.0.0\"\n"
	if err := os.WriteFile(filepath.Join(project, "tricks.info"), []byte(info), 0o644); err != nil {
		t.Fatal(err)
	}
	lock := []LockEntry{{Name: "uuid", Version: "1.0.0", Source: "bundled:uuid",
		Checksum: strings.Repeat("a", 64), Native: true}}
	if err := WriteLock(project, lock); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	opts := Options{ProjectDir: project, CacheDir: filepath.Join(root, "cache"),
		BundledDir: filepath.Join(root, "no-libs"), Stdout: &out}
	got, err := Install(opts, nil)
	if err != nil {
		t.Fatalf("Install reproduce: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("lock = %+v, want empty after dropping uuid", got)
	}
	if !strings.Contains(out.String(), "standard library now") {
		t.Errorf("output = %q, want migration note", out.String())
	}
	data, err := os.ReadFile(filepath.Join(project, "tricks.info"))
	if err != nil || strings.Contains(string(data), "needs uuid") {
		t.Errorf("tricks.info = %q, %v; needs uuid must be gone", data, err)
	}
}
