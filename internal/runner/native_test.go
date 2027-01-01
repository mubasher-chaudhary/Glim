package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mubasher-chaudhary/Tricks/internal/tiki"
)

var stampPattern = regexp.MustCompile(
	`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// TestRunWithNativeLib is the Tiki Phase 3 done-test at the
// runner level, in a folder with spaces like the owner's PC:
// install refuses without --allow-native, then run, build and
// test all work through the native bridge.
func TestRunWithNativeLib(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Mubasher Developer", "workspace")
	project := filepath.Join(root, "demo3")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"tricks.info": "name \"demo3\"\nversion \"0.1.0\"\nentry \"main.trx\"\n",
		"main.trx": "use stamp\n\n" +
			"id = new_stamp\n" +
			"say id\n" +
			"if is_stamp id then say \"valid stamp\"\n" +
			"say normalize_stamp \"hello\" or else \"not a stamp\"\n",
		"main_test.trx": "use stamp\n\n" +
			"expect is_stamp new_stamp\n" +
			"clean = normalize_stamp \"3F6B2A90-4C1D-4E8A-9B2F-1A2B3C4D5E6F\" or else \"bad\"\n" +
			"expect clean = \"3f6b2a90-4c1d-4e8a-9b2f-1a2b3c4d5e6f\"\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(project, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	bundled := filepath.Join("..", "..", "examples", "native-lib-example")
	opts := tiki.Options{ProjectDir: project,
		CacheDir: filepath.Join(root, "tiki-cache"), BundledDir: bundled,
		Stdout: &bytes.Buffer{}}
	if _, err := tiki.Install(opts, []string{"stamp"}); err == nil ||
		!strings.Contains(err.Error(), "--allow-native") {
		t.Fatalf("install without consent err = %v", err)
	}
	opts.AllowNative = true
	lock, err := tiki.Install(opts, []string{"stamp"})
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if len(lock) != 1 || !lock[0].Native {
		t.Fatalf("lock = %+v, want native stamp", lock)
	}

	cacheRoot := filepath.Join(root, "run cache")
	var stdout, stderr bytes.Buffer
	code, err := Run(Options{File: project, Stdout: &stdout, Stderr: &stderr, CacheRoot: cacheRoot})
	if err != nil || code != 0 {
		t.Fatalf("Run code=%d err=%v stderr=%s", code, err, stderr.String())
	}
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 3 || !stampPattern.MatchString(lines[0]) ||
		lines[1] != "valid stamp" || lines[2] != "not a stamp" {
		t.Errorf("output = %q, want a UUID, yes, not a stamp", stdout.String())
	}
	// Second run reuses the cache and still works.
	stdout.Reset()
	if code, err := Run(Options{File: project, Stdout: &stdout, Stderr: &stderr, CacheRoot: cacheRoot}); err != nil || code != 0 {
		t.Fatalf("cached Run code=%d err=%v", code, err)
	}

	// tricks build produces a standalone program plus go.mod.
	exePath, err := Build(project, BuildOptions{CacheRoot: cacheRoot})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if _, err := os.Stat(exePath); err != nil {
		t.Errorf("built program missing: %v", err)
	}
	goMod, err := os.ReadFile(filepath.Join(project, "build", "go.mod"))
	if err != nil || !strings.Contains(string(goMod), "replace tiki.local/stamp =>") ||
		!strings.Contains(string(goMod), "Mubasher Developer") {
		t.Errorf("build/go.mod = %q, %v", goMod, err)
	}

	// tricks test exercises the native library too.
	var testOut, testErr bytes.Buffer
	passed, failed, err := Test(project, TestOptions{
		CacheRoot: cacheRoot, Stdout: &testOut, Stderr: &testErr})
	if err != nil || passed != 1 || failed != 0 {
		t.Errorf("Test passed=%d failed=%d err=%v out=%s", passed, failed, err, testOut.String())
	}

	// Removing the library brings back the install hint.
	if err := tiki.Remove(opts, "stamp"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := CheckTarget(project); err == nil ||
		!strings.Contains(err.Error(), "tricks tiki install stamp") {
		t.Errorf("after-remove error = %v", err)
	}
}

// TestNativeCacheKeyAndPurePath proves the cache key changes
// with the native library version, and a pure program's compile
// folder gains no go.mod.
func TestNativeCacheKeyAndPurePath(t *testing.T) {
	base := &project{
		files: []projectFile{{path: "main.trx", source: []byte("use stamp\nsay new_stamp\n")}},
	}
	v1 := &project{
		files:  base.files,
		native: []nativeBuildLib{{Name: "stamp", Version: "1.0.0", Checksum: strings.Repeat("a", 64)}},
	}
	v2 := &project{
		files:  base.files,
		native: []nativeBuildLib{{Name: "stamp", Version: "1.1.0", Checksum: strings.Repeat("b", 64)}},
	}
	if v1.cacheKey() == v2.cacheKey() || v1.cacheKey() == base.cacheKey() {
		t.Errorf("cache keys must differ: pure=%s v1=%s v2=%s",
			base.cacheKey(), v1.cacheKey(), v2.cacheKey())
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.trx"),
		[]byte("say \"hi\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cacheRoot := filepath.Join(dir, "cache")
	var stdout bytes.Buffer
	if code, err := Run(Options{File: dir, Stdout: &stdout, CacheRoot: cacheRoot}); err != nil || code != 0 {
		t.Fatalf("pure Run code=%d err=%v", code, err)
	}
	entries, err := os.ReadDir(cacheRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			if _, err := os.Stat(filepath.Join(cacheRoot, entry.Name(), "go.mod")); err == nil {
				t.Errorf("pure program compile folder %s gained a go.mod", entry.Name())
			}
		}
	}
}
