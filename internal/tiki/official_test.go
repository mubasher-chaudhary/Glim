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
	if err != nil || !strings.Contains(string(info), `needs web "1.1.0"`) ||
		strings.Contains(string(info), "needs web \"1.1.0\" from") {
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

// seedCachedWeb writes an old web 1.0.0 into the user cache, as
// on a PC that installed web before 1.1.0 shipped.
func seedCachedWeb(t *testing.T, cacheDir string) {
	t.Helper()
	writeNativeLib(t, filepath.Join(cacheDir, "web", "1.0.0-aaaaaaaaaaaa"),
		"web", "1.0.0",
		"native to old_web returns text\n",
		"package web\n\nfunc OldWeb() string { return \"old\" }\n")
}

func writeProjectNeeds(t *testing.T, project, needs string) string {
	t.Helper()
	writeProject(t, project)
	info := "name \"server\"\nversion \"0.1.0\"\nentry \"main.trx\"\n" + needs + "\n"
	if err := os.WriteFile(filepath.Join(project, "tricks.info"), []byte(info), 0o644); err != nil {
		t.Fatal(err)
	}
	return info
}

// TestInstallBareNameHonoursNeedsConstraint is the v0.7.1 owner
// bug: a fresh --template web project needs web "1.1.0", but
// bare tiki install web took web 1.0.0 from the user cache and
// rewrote the needs line down to 1.0.0. The needs constraint
// must govern bare installs, exact and caret alike, and the
// needs line must not be rewritten.
func TestInstallBareNameHonoursNeedsConstraint(t *testing.T) {
	for _, needs := range []string{`needs web "1.1.0"`, `needs web "^1.1"`} {
		root := t.TempDir()
		project := filepath.Join(root, "server")
		infoBefore := writeProjectNeeds(t, project, needs)
		cacheDir := filepath.Join(root, "cache")
		seedCachedWeb(t, cacheDir)
		opts := Options{ProjectDir: project, CacheDir: cacheDir,
			BundledDir:  filepath.Join("..", "..", "libs"),
			RegistryURL: filepath.Join(root, "no-index.json"),
			Stdout:      &bytes.Buffer{}}
		lock, err := Install(opts, []string{"web"})
		if err != nil {
			t.Fatalf("%s: Install web: %v", needs, err)
		}
		if len(lock) != 1 || lock[0].Version != "1.1.0" {
			t.Fatalf("%s: lock = %+v, want web 1.1.0, not cached 1.0.0", needs, lock)
		}
		infoAfter, err := os.ReadFile(filepath.Join(project, "tricks.info"))
		if err != nil || string(infoAfter) != infoBefore {
			t.Errorf("%s: tricks.info rewritten:\n%s\nwant unchanged:\n%s", needs, infoAfter, infoBefore)
		}
	}
}

// TestInstallBareNameNeedsBeatsStaleLock: a lock at 1.0.0 must
// not shadow a needs line asking for exactly 1.1.0 on a bare
// install.
func TestInstallBareNameNeedsBeatsStaleLock(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "server")
	writeProjectNeeds(t, project, `needs web "1.1.0"`)
	cacheDir := filepath.Join(root, "cache")
	seedCachedWeb(t, cacheDir)
	oldChecksum, err := ChecksumDir(filepath.Join(cacheDir, "web", "1.0.0-aaaaaaaaaaaa"))
	if err != nil {
		t.Fatal(err)
	}
	stale := []LockEntry{{Name: "web", Version: "1.0.0", Source: "cache:web@1.0.0",
		Checksum: oldChecksum, Native: true, Official: true}}
	if err := WriteLock(project, stale); err != nil {
		t.Fatal(err)
	}
	opts := Options{ProjectDir: project, CacheDir: cacheDir,
		BundledDir:  filepath.Join("..", "..", "libs"),
		RegistryURL: filepath.Join(root, "no-index.json"),
		Stdout:      &bytes.Buffer{}}
	lock, err := Install(opts, []string{"web"})
	if err != nil {
		t.Fatalf("Install web: %v", err)
	}
	if len(lock) != 1 || lock[0].Version != "1.1.0" {
		t.Fatalf("lock = %+v, want web 1.1.0 from the needs line", lock)
	}
}

// TestInstallNeedsUnsatisfiableOffline: only a non-satisfying
// cached version exists and the registry is unreachable: a
// friendly error naming needed vs available, nothing installed,
// tricks.info untouched.
func TestInstallNeedsUnsatisfiableOffline(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "server")
	infoBefore := writeProjectNeeds(t, project, `needs web "1.1.0"`)
	cacheDir := filepath.Join(root, "cache")
	seedCachedWeb(t, cacheDir)
	opts := Options{ProjectDir: project, CacheDir: cacheDir,
		BundledDir:  filepath.Join(root, "no-libs"),
		RegistryURL: filepath.Join(root, "no-index.json"),
		Stdout:      &bytes.Buffer{}}
	_, err := Install(opts, []string{"web"})
	if err == nil || !strings.Contains(err.Error(), "1.1.0") ||
		!strings.Contains(err.Error(), "1.0.0") ||
		!strings.Contains(err.Error(), "Nothing was installed") {
		t.Fatalf("err = %v, want needed-vs-available friendly error", err)
	}
	if _, statErr := os.Stat(filepath.Join(project, "tiki_libs", "web")); !os.IsNotExist(statErr) {
		t.Errorf("non-satisfying library was installed")
	}
	infoAfter, _ := os.ReadFile(filepath.Join(project, "tricks.info"))
	if string(infoAfter) != infoBefore {
		t.Errorf("tricks.info rewritten on failure:\n%s", infoAfter)
	}
}

// TestInstallSourceHonoursNeedsLine: installing from a folder
// whose version is outside the needs constraint refuses and
// leaves tricks.info untouched; only an explicit version or
// update may move a needs line.
func TestInstallSourceHonoursNeedsLine(t *testing.T) {
	root := t.TempDir()
	lib := writeLib(t, filepath.Join(root, "libs", "greet"), "greet", "1.0.0",
		"to greet name\n    give name\n")
	project := filepath.Join(root, "app")
	infoBefore := writeProjectNeeds(t, project, `needs greet "^1.1"`)
	opts := Options{ProjectDir: project, CacheDir: filepath.Join(root, "cache"),
		BundledDir: filepath.Join(root, "no-libs"), Stdout: &bytes.Buffer{}}
	if _, err := Install(opts, []string{lib}); err == nil ||
		!strings.Contains(err.Error(), "needs greet ^1.1") ||
		!strings.Contains(err.Error(), "Nothing was installed") {
		t.Fatalf("err = %v, want needs-constraint refusal", err)
	}
	if _, err := os.Stat(filepath.Join(project, "tiki_libs", "greet")); !os.IsNotExist(err) {
		t.Errorf("non-satisfying source library was installed")
	}
	infoAfter, _ := os.ReadFile(filepath.Join(project, "tricks.info"))
	if string(infoAfter) != infoBefore {
		t.Errorf("tricks.info rewritten:\n%s", infoAfter)
	}
}
