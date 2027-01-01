package runner

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mubasher-chaudhary/Tricks/internal/version"
)

// testCacheRoot is shared across tests so Go's build cache stays
// warm; program cache keys are content hashes, so sharing is safe.
func testCacheRoot() string {
	return filepath.Join(os.TempDir(), "tricks-runner-test-cache")
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func requireGo(t *testing.T) string {
	t.Helper()
	goPath, err := FindGo()
	if err != nil {
		t.Skipf("no Go toolchain: %v", err)
	}
	return goPath
}

func TestCacheKeyForFiles(t *testing.T) {
	source := []byte("say \"hi\"\n")
	// A single file keeps the original key exactly.
	if got := CacheKeyForFiles("0.0.3", []FileSource{{Name: "main.trx", Source: source}}); got != CacheKey("0.0.3", source) {
		t.Errorf("single-file key changed: %s", got)
	}
	two := []FileSource{
		{Name: "main.trx", Source: source},
		{Name: "helpers.trx", Source: []byte("keep limit = 10\n")},
	}
	key := CacheKeyForFiles("0.0.3", two)
	changed := []FileSource{
		{Name: "main.trx", Source: source},
		{Name: "helpers.trx", Source: []byte("keep limit = 11\n")},
	}
	if key == CacheKeyForFiles("0.0.3", changed) {
		t.Error("changing a sibling file must change the cache key")
	}
	if key == CacheKey("0.0.3", source) {
		t.Error("a multi-file key must differ from the entry-only key")
	}
}

func TestParseProjectInfo(t *testing.T) {
	info, err := ParseProjectInfo("tricks.info", []byte(
		"-- my project\nname \"my-app\"\nversion \"1.0.0\"\ntricks \"1\"\nentry \"main.trx\"\n"))
	if err != nil {
		t.Fatalf("ParseProjectInfo: %v", err)
	}
	if info.Name != "my-app" || info.Version != "1.0.0" || info.Tricks != "1" || info.Entry != "main.trx" {
		t.Errorf("info = %+v", info)
	}
	for _, bad := range []string{
		"nam \"my-app\"\n",           // unknown key
		"name \"a\"\nname \"b\"\n",   // duplicate
		"name\n",                     // no value
		"entry \"../outside.trx\"\n", // escapes the project
		"entry \"main.txt\"\n",       // not a .trx file
	} {
		if _, err := ParseProjectInfo("tricks.info", []byte(bad)); err == nil ||
			!strings.Contains(err.Error(), "Fix:") {
			t.Errorf("ParseProjectInfo(%q) err = %v, want friendly error", bad, err)
		}
	}
}

// TestRunMultiFileFolder: a folder target runs main.trx with its
// sibling declaration files; check and show-go see the same
// program.
func TestRunMultiFileFolder(t *testing.T) {
	goPath := requireGo(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"main.trx": "todos = [Todo Title \"one\"]\n" +
			"add Todo Title \"two\" to todos\n" +
			"for todo in todos\n" +
			"    say todo.Title\n" +
			"say greeting\n",
		"todos.trx": "keep greeting = \"hello from helpers\"\n" +
			"\n" +
			"a Todo has\n" +
			"    Title text\n" +
			"    Done = no\n",
		"todos_test.trx": "expect 1 = 2\n", // must not join the program
	})
	var stdout, stderr bytes.Buffer
	code, err := Run(Options{
		File: dir, Stdout: &stdout, Stderr: &stderr,
		CacheRoot: testCacheRoot(), GoPath: goPath,
	})
	if err != nil || code != 0 {
		t.Fatalf("Run folder: code %d err %v stderr %s", code, err, stderr.String())
	}
	if want := "one\ntwo\nhello from helpers\n"; stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
	entry, err := CheckTarget(dir)
	if err != nil || entry != filepath.Join(dir, "main.trx") {
		t.Errorf("CheckTarget = %q, %v", entry, err)
	}
	goSource, err := ShowGo(dir)
	if err != nil || !strings.Contains(goSource, "type Todo struct") {
		t.Errorf("ShowGo folder: %v\n%s", err, goSource)
	}
	// The same program through its main.trx path.
	stdout.Reset()
	code, err = Run(Options{
		File: filepath.Join(dir, "main.trx"), Stdout: &stdout, Stderr: &stderr,
		CacheRoot: testCacheRoot(), GoPath: goPath,
	})
	if err != nil || code != 0 || !strings.Contains(stdout.String(), "hello from helpers") {
		t.Errorf("Run main.trx: code %d err %v stdout %q", code, err, stdout.String())
	}
}

// TestRunStandaloneFileIgnoresSiblings: a named file that is not
// main.trx or the tricks.info entry runs on its own, so standalone
// examples in one folder do not pull each other in.
func TestRunStandaloneFileIgnoresSiblings(t *testing.T) {
	goPath := requireGo(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"hello.trx": "say \"hello alone\"\n",
		"other.trx": "say \"other top level\"\n",
	})
	var stdout bytes.Buffer
	code, err := Run(Options{
		File: filepath.Join(dir, "hello.trx"), Stdout: &stdout,
		CacheRoot: testCacheRoot(), GoPath: goPath,
	})
	if err != nil || code != 0 || stdout.String() != "hello alone\n" {
		t.Errorf("Run hello.trx: code %d err %v stdout %q", code, err, stdout.String())
	}
}

// TestNonEntryTopLevelStatementIsFriendlyError: statements that
// run belong in the entry file; the error names the other file.
func TestNonEntryTopLevelStatementIsFriendlyError(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"main.trx":    "say \"main\"\n",
		"helpers.trx": "say \"oops\"\n",
	})
	err := CheckFile(dir)
	if err == nil || !strings.Contains(err.Error(), "helpers.trx") ||
		!strings.Contains(err.Error(), "not the entry file") ||
		!strings.Contains(err.Error(), "Move it into main.trx") {
		t.Fatalf("err = %v, want friendly non-entry error naming helpers.trx", err)
	}
}

// TestTricksInfoEntryAndBuildName: tricks.info chooses the entry file
// and the built program's name.
func TestTricksInfoEntryAndBuildName(t *testing.T) {
	goPath := requireGo(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"tricks.info": "name \"my-app\"\nversion \"1.0.0\"\ntricks \"1\"\nentry \"app.trx\"\n",
		"app.trx":     "say greeting\n",
		"words.trx":   "keep greeting = \"from app entry\"\n",
		"main.trx":    "say \"not the entry\"\n",
	})
	// main.trx is a sibling here and holds a top-level statement,
	// which the rule rejects: remove it and the program is clean.
	if err := os.Remove(filepath.Join(dir, "main.trx")); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	code, err := Run(Options{
		File: dir, Stdout: &stdout, CacheRoot: testCacheRoot(), GoPath: goPath,
	})
	if err != nil || code != 0 || stdout.String() != "from app entry\n" {
		t.Fatalf("Run folder with tricks.info entry: code %d err %v stdout %q", code, err, stdout.String())
	}
	exePath, err := Build(dir, BuildOptions{GoPath: goPath, CacheRoot: testCacheRoot()})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	wantName := "my-app"
	if runtime.GOOS == "windows" {
		wantName += ".exe"
	}
	if exePath != filepath.Join(dir, "build", wantName) {
		t.Errorf("built path = %q, want build/%s", exePath, wantName)
	}
	out, err := exec.Command(exePath).Output()
	if err != nil || string(out) != "from app entry\n" {
		t.Errorf("built program: %v %q", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "build", "my-app.go")); err != nil {
		t.Errorf("generated Go kept beside binary: %v", err)
	}
}

func TestNewProject(t *testing.T) {
	goPath := requireGo(t)
	dir := filepath.Join(t.TempDir(), "my-app")
	path, err := NewProject(dir)
	if err != nil || path != dir {
		t.Fatalf("NewProject: %q %v", path, err)
	}
	for _, name := range []string{"main.trx", "tricks.info"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("starter %s missing: %v", name, err)
		}
	}
	infoContent, _ := os.ReadFile(filepath.Join(dir, "tricks.info"))
	if !strings.Contains(string(infoContent), `name "my-app"`) ||
		!strings.Contains(string(infoContent), `tricks "`+version.Version+`"`) {
		t.Errorf("tricks.info =\n%s", infoContent)
	}
	var stdout bytes.Buffer
	code, err := Run(Options{
		File: dir, Stdout: &stdout, CacheRoot: testCacheRoot(), GoPath: goPath,
	})
	if err != nil || code != 0 || stdout.String() != "Hello from my-app!\n" {
		t.Errorf("Run starter: code %d err %v stdout %q", code, err, stdout.String())
	}
	// Refuses to write into a non-empty folder or over a file.
	if _, err := NewProject(dir); err == nil || !strings.Contains(err.Error(), "not empty") {
		t.Errorf("NewProject again err = %v, want not-empty refusal", err)
	}
	file := filepath.Join(t.TempDir(), "a-file")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewProject(file); err == nil || !strings.Contains(err.Error(), "not a folder") {
		t.Errorf("NewProject over file err = %v", err)
	}
	// An existing empty folder is fine.
	empty := t.TempDir()
	if _, err := NewProject(empty); err != nil {
		t.Errorf("NewProject empty folder: %v", err)
	}
}

// TestTestCommandPassAndFail: tricks test runs each *_test.trx with
// the declaration files available and main.trx left out; expect
// failures name their file and line.
func TestTestCommandPassAndFail(t *testing.T) {
	goPath := requireGo(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"main.trx":  "say \"program itself must not run in tests\"\n",
		"todos.trx": "a Todo has\n    Title text\n    Done = no\n\nto make_todo title text returns Todo\n    give Todo Title title\n",
		"todos_test.trx": "todo = make_todo \"one\"\n" +
			"expect todo.Title = \"one\"\n" +
			"expect todo.Done = no\n",
		"broken_test.trx": "expect 1 = 2\n",
	})
	var stdout bytes.Buffer
	passed, failed, err := Test(dir, TestOptions{
		GoPath: goPath, CacheRoot: testCacheRoot(), Stdout: &stdout,
	})
	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	if passed != 1 || failed != 1 {
		t.Errorf("passed %d failed %d, want 1 and 1\n%s", passed, failed, stdout.String())
	}
	out := stdout.String()
	for _, want := range []string{
		"PASS " + filepath.Join(dir, "todos_test.trx"),
		"FAIL " + filepath.Join(dir, "broken_test.trx"),
		"expectation failed in " + filepath.Join(dir, "broken_test.trx") + " on line 1",
		"1 passed, 1 failed",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("test output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "program itself") {
		t.Errorf("main.trx ran during tests:\n%s", out)
	}
	// No test files is a friendly setup error.
	empty := t.TempDir()
	writeFiles(t, empty, map[string]string{"main.trx": "say \"hi\"\n"})
	if _, _, err := Test(empty, TestOptions{GoPath: goPath, CacheRoot: testCacheRoot()}); err == nil ||
		!strings.Contains(err.Error(), "no test files") {
		t.Errorf("Test empty err = %v, want no-test-files error", err)
	}
}
