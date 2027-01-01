package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mubasher-chaudhary/Tricks/internal/version"
)

func TestCacheKey(t *testing.T) {
	source := []byte("say \"hi\"\n")
	key := CacheKey("0.0.1", source)
	if key != CacheKey("0.0.1", source) {
		t.Error("same version and source must give the same key")
	}
	if key == CacheKey("0.0.2", source) {
		t.Error("a new Tricks version must give a new key")
	}
	if key == CacheKey("0.0.1", []byte("say \"bye\"\n")) {
		t.Error("changed source must give a new key")
	}
	if len(key) != 64 {
		t.Errorf("key length = %d, want 64 hex characters", len(key))
	}
}

func TestProgramPath(t *testing.T) {
	path := ProgramPath(filepath.Join("cache", "Tricks"), "abc123")
	wantSuffix := filepath.Join("Tricks", "abc123", "program")
	if runtime.GOOS == "windows" {
		wantSuffix += ".exe"
	}
	if !strings.HasSuffix(path, wantSuffix) {
		t.Errorf("path = %q, want suffix %q", path, wantSuffix)
	}
}

func TestFindGoFromEnv(t *testing.T) {
	// Any executable file proves the env var is honoured first.
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRICKS_GO", self)
	found, err := FindGo()
	if err != nil {
		t.Fatalf("FindGo: %v", err)
	}
	if found != self {
		t.Errorf("FindGo = %q, want TRICKS_GO value %q", found, self)
	}
}

func TestFindGoBadEnv(t *testing.T) {
	t.Setenv("TRICKS_GO", filepath.Join(t.TempDir(), "no-such-go"))
	if _, err := FindGo(); err == nil || !strings.Contains(err.Error(), "TRICKS_GO") {
		t.Fatalf("err = %v, want TRICKS_GO complaint", err)
	}
}

// TestRunReusesCachedProgram proves an unchanged program is not
// recompiled: a pre-placed executable in the cache runs even though
// the configured Go path does not exist.
func TestRunReusesCachedProgram(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("cache-reuse fixture is a shell script")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "main.trx")
	source := []byte("say \"hi\"\n")
	if err := os.WriteFile(file, source, 0o644); err != nil {
		t.Fatal(err)
	}

	cacheRoot := filepath.Join(dir, "cache")
	exePath := ProgramPath(cacheRoot, CacheKey(version.Version, source))
	if err := os.MkdirAll(filepath.Dir(exePath), 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\necho from-cache\n"
	if err := os.WriteFile(exePath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code, err := Run(Options{
		File:      file,
		Stdout:    &stdout,
		Stderr:    &stderr,
		CacheRoot: cacheRoot,
		GoPath:    filepath.Join(dir, "no-such-go"), // must not be needed
		Timing:    true,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if code != 0 || stdout.String() != "from-cache\n" {
		t.Errorf("code = %d, stdout = %q", code, stdout.String())
	}
	if !strings.Contains(stderr.String(), "(cached)") {
		t.Errorf("timing line = %q, want it to say cached", stderr.String())
	}
}

func TestRunMissingFile(t *testing.T) {
	_, err := Run(Options{File: filepath.Join(t.TempDir(), "nope.trx")})
	if err == nil || !strings.Contains(err.Error(), "can't find") {
		t.Fatalf("err = %v", err)
	}
}

// TestRunUsesProjectFolderAsWorkDir proves tricks run <folder>
// runs the program inside the project folder: a relative file the
// program writes lands next to the .trx files, not in the
// caller's folder. (Found by an external review building a bank
// app: account.json appeared in the parent folder.)
func TestRunUsesProjectFolderAsWorkDir(t *testing.T) {
	projDir := t.TempDir()
	source := "use files\ntry\n    write \"saved\" to file \"data.txt\"\ncatch problem\n    say problem\n"
	if err := os.WriteFile(filepath.Join(projDir, "main.trx"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code, err := Run(Options{
		File:      projDir,
		Stdout:    &stdout,
		Stderr:    &stderr,
		CacheRoot: filepath.Join(t.TempDir(), "cache"),
	})
	if err != nil || code != 0 {
		t.Fatalf("Run code=%d err=%v stderr=%s", code, err, stderr.String())
	}
	data, err := os.ReadFile(filepath.Join(projDir, "data.txt"))
	if err != nil {
		t.Fatalf("data.txt not written in project folder: %v", err)
	}
	if string(data) != "saved" {
		t.Errorf("data.txt = %q, want saved", data)
	}
}

// TestRunUUIDStandardLibrary is the Phase A done-test: uuid is
// standard library, so a single file with use uuid runs with no
// project, no tiki install and no --allow-native.
func TestRunUUIDStandardLibrary(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "main.trx")
	source := "use uuid\n" +
		"id = new_uuid\n" +
		"say id\n" +
		"if is_uuid id then say \"valid uuid\"\n" +
		"say is_uuid \"hello\"\n" +
		"say normalize_uuid \"3F6B2A90-4C1D-4E8A-9B2F-1A2B3C4D5E6F\" or else \"bad\"\n" +
		"say normalize_uuid \"hello\" or else \"not a uuid\"\n" +
		"other = new_uuid\n" +
		"if other = id\n    say \"same\"\nelse\n    say \"different\"\n"
	if err := os.WriteFile(file, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code, err := Run(Options{
		File:      file,
		Stdout:    &stdout,
		Stderr:    &stderr,
		CacheRoot: filepath.Join(t.TempDir(), "cache"),
	})
	if err != nil || code != 0 {
		t.Fatalf("Run code=%d err=%v stderr=%s", code, err, stderr.String())
	}
	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 6 || !stampPattern.MatchString(lines[0]) ||
		lines[1] != "valid uuid" || lines[2] != "false" ||
		lines[3] != "3f6b2a90-4c1d-4e8a-9b2f-1a2b3c4d5e6f" ||
		lines[4] != "not a uuid" || lines[5] != "different" {
		t.Errorf("output = %q, want UUID, valid, false, lower-case, not a uuid, different", stdout.String())
	}
	// No install happened: no tiki_libs, no lock beside the file.
	for _, name := range []string{"tiki_libs", "tricks.lock", "tricks.info"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s exists; uuid must need no install", name)
		}
	}
}
