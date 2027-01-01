package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// tricks test must keep working where the race detector cannot
// build (a plain Windows install has no C compiler): probe
// fails, a note is printed once, and tests still run and pass.
// A wrapper script that refuses -race builds stands in for that
// machine.
func TestTricksTestRaceFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("wrapper fixture is a shell script")
	}
	goPath := requireGo(t)
	dir := t.TempDir()
	wrapper := filepath.Join(dir, "go-no-race")
	script := "#!/bin/sh\n" +
		"for arg in \"$@\"; do\n" +
		"  if [ \"$arg\" = \"-race\" ]; then echo 'race not supported' >&2; exit 1; fi\n" +
		"done\n" +
		"exec " + goPath + " \"$@\"\n"
	if err := os.WriteFile(wrapper, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, map[string]string{
		"main.trx":      "say \"hi\"\n",
		"main_test.trx": "expect 1 + 1 = 2\nsay \"ok\"\n",
	})
	var stdout, stderr bytes.Buffer
	passed, failed, err := Test(dir, TestOptions{
		GoPath: wrapper, CacheRoot: testCacheRoot(),
		Stdout: &stdout, Stderr: &stderr,
	})
	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	if passed != 1 || failed != 0 {
		t.Errorf("passed %d failed %d, want 1 and 0\n%s", passed, failed, stdout.String())
	}
	if !strings.Contains(stderr.String(), "race detector is not available") {
		t.Errorf("stderr missing the race fallback note: %q", stderr.String())
	}
}
