package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mubasher-chaudhary/Tricks/internal/tiki"
)

// TestRunWithInstalledLib is the Tiki Phase 1 done-test at the
// runner level: install a pure-Tricks library, use it from
// main.trx, and run the project.
func TestRunWithInstalledLib(t *testing.T) {
	root := t.TempDir()
	lib := filepath.Join(root, "libs", "greet")
	if err := os.MkdirAll(lib, 0o755); err != nil {
		t.Fatal(err)
	}
	libFiles := map[string]string{
		"tricks.info": "name \"greet\"\nversion \"1.0.0\"\nentry \"greet.trx\"\n",
		"greet.trx":   "to greet name\n    give \"Hello, [name]!\"\n",
		"README.md":   "# greet\n",
	}
	for name, content := range libFiles {
		if err := os.WriteFile(filepath.Join(lib, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	project := filepath.Join(root, "app")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "tricks.info"),
		[]byte("name \"app\"\nversion \"0.1.0\"\nentry \"main.trx\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "main.trx"),
		[]byte("use greet\n\nsay greet \"Mubashir\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Before installing, the error names the install command.
	if _, err := CheckTarget(project); err == nil ||
		!strings.Contains(err.Error(), "tricks tiki install greet") {
		t.Fatalf("missing-lib error = %v", err)
	}

	opts := tiki.Options{ProjectDir: project, CacheDir: filepath.Join(root, "cache"), Stdout: &bytes.Buffer{}}
	if _, err := tiki.Install(opts, []string{lib}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code, err := Run(Options{
		File:      project,
		Stdout:    &stdout,
		Stderr:    &stderr,
		CacheRoot: filepath.Join(root, "run-cache"),
	})
	if err != nil || code != 0 {
		t.Fatalf("Run code=%d err=%v stderr=%s", code, err, stderr.String())
	}
	if stdout.String() != "Hello, Mubashir!\n" {
		t.Errorf("output = %q", stdout.String())
	}

	// A project task with the library task's name collides with a
	// clear error naming both files.
	if err := os.WriteFile(filepath.Join(project, "mine.trx"),
		[]byte("to greet name\n    give \"mine\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckTarget(project); err == nil ||
		!strings.Contains(err.Error(), "two tasks called \"greet\"") {
		t.Errorf("collision error = %v", err)
	}
	os.Remove(filepath.Join(project, "mine.trx"))

	// Tampering with the installed library breaks the lock
	// checksum and is a hard error.
	installed := filepath.Join(project, "tiki_libs", "greet", "greet.trx")
	if err := os.WriteFile(installed, []byte("to greet name\n    give \"tampered\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckTarget(project); err == nil ||
		!strings.Contains(err.Error(), "checksum") {
		t.Errorf("tamper error = %v", err)
	}

	// After removal the program fails with the install hint again.
	if err := tiki.Remove(opts, "greet"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := CheckTarget(project); err == nil ||
		!strings.Contains(err.Error(), "tricks tiki install greet") {
		t.Errorf("after-remove error = %v", err)
	}
}

// TestFormatSkipsTikiLibs proves tricks format never rewrites
// installed library files.
func TestFormatSkipsTikiLibs(t *testing.T) {
	project := t.TempDir()
	libDir := filepath.Join(project, "tiki_libs", "greet")
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatal(err)
	}
	ugly := "to greet name\n        give name\n"
	if err := os.WriteFile(filepath.Join(libDir, "greet.trx"), []byte(ugly), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "main.trx"), []byte("say \"hi\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := FormatTarget(project, false); err != nil {
		t.Fatalf("FormatTarget: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(libDir, "greet.trx"))
	if err != nil || string(data) != ugly {
		t.Errorf("library file was rewritten: %q (%v)", data, err)
	}
}
