package runner

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mubasher-chaudhary/Tricks/internal/tiki"
)

// TestWebOfficialLibraryEndToEnd is the Phase B done-test at the
// runner level: use web without installing is a friendly error;
// tiki install web (simple, no flag) makes the five-line hello
// API build and serve /, /docs and /openapi.json; a user-defined
// /docs route wins over the automatic page.
func TestWebOfficialLibraryEndToEnd(t *testing.T) {
	requireGo(t)
	root := filepath.Join(t.TempDir(), "Mubasher Developer", "workspace")
	project := filepath.Join(root, "api-demo")
	writeFiles(t, project, map[string]string{
		"tricks.info": "name \"api-demo\"\nversion \"0.1.0\"\nentry \"main.trx\"\nneeds web \"1.0.0\"\n",
		"main.trx": "use web\n" +
			"\n" +
			"get \"/\"\n" +
			"    give \"Hello!\"\n" +
			"\n" +
			"post \"/todos\" needs title\n" +
			"    give [\"title\" = title], status 201\n" +
			"\n" +
			"start 18099\n",
	})
	cacheRoot := filepath.Join(root, "run cache")

	// Not installed yet: the error names the one simple command.
	if _, err := CheckTarget(project); err == nil ||
		!strings.Contains(err.Error(), "Official Tricks library") ||
		!strings.Contains(err.Error(), "tiki install web") {
		t.Fatalf("check without install err = %v, want official-library install error", err)
	}

	opts := tiki.Options{ProjectDir: project,
		CacheDir:   filepath.Join(root, "tiki-cache"),
		BundledDir: filepath.Join("..", "..", "libs"),
		Stdout:     &bytes.Buffer{}}
	// No AllowNative: official libraries install simply.
	lock, err := tiki.Install(opts, []string{"web"})
	if err != nil {
		t.Fatalf("tiki install web: %v", err)
	}
	if len(lock) != 1 || !lock[0].Native || !lock[0].Official {
		t.Fatalf("lock = %+v, want native official web", lock)
	}
	if _, err := CheckTarget(project); err != nil {
		t.Fatalf("check after install: %v", err)
	}

	exePath, err := Build(project, BuildOptions{CacheRoot: cacheRoot})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	base, stop := startServer(t, exePath, project)
	defer stop()

	if code, body := httpGet(t, base+"/"); code != 200 || body != "Hello!" {
		t.Errorf("GET / = %d %q, want 200 Hello!", code, body)
	}
	code, docs := httpGet(t, base+"/docs")
	if code != 200 {
		t.Fatalf("GET /docs = %d, want 200", code)
	}
	for _, want := range []string{"api-demo", "GET", "POST", "/todos", "title", "/openapi.json"} {
		if !strings.Contains(docs, want) {
			t.Errorf("/docs should mention %q:\n%s", want, docs)
		}
	}
	code, openapi := httpGet(t, base+"/openapi.json")
	if code != 200 || !strings.Contains(openapi, `"openapi":"3.0.0"`) ||
		!strings.Contains(openapi, `"/todos"`) || !strings.Contains(openapi, `"title"`) {
		t.Errorf("GET /openapi.json = %d %s", code, openapi)
	}
	// needs validation still answers 400 before the handler.
	resp, err := http.Post(base+"/todos", "text/plain", nil)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 400 || !strings.Contains(string(body), "title is required") {
		t.Errorf("POST /todos without title = %d %s, want 400 title is required", resp.StatusCode, body)
	}
	stop()

	// A user-defined /docs route wins.
	writeFiles(t, project, map[string]string{
		"main.trx": "use web\n" +
			"\n" +
			"get \"/\"\n" +
			"    give \"Hello!\"\n" +
			"\n" +
			"get \"/docs\"\n" +
			"    give \"my own docs\"\n" +
			"\n" +
			"start 18099\n",
	})
	exePath, err = Build(project, BuildOptions{CacheRoot: cacheRoot})
	if err != nil {
		t.Fatalf("Build with user /docs: %v", err)
	}
	base, stop = startServer(t, exePath, project)
	defer stop()
	if code, body := httpGet(t, base+"/docs"); code != 200 || body != "my own docs" {
		t.Errorf("GET user /docs = %d %q, want my own docs", code, body)
	}
}

// startServer runs a built web program on its fixed test port
// and waits until it answers. The returned stop kills it and is
// safe to call twice.
func startServer(t *testing.T, exePath, dir string) (string, func()) {
	t.Helper()
	// The test programs start on 18099; make sure it is free.
	listener, err := net.Listen("tcp", "127.0.0.1:18099")
	if err != nil {
		t.Skipf("port 18099 is busy: %v", err)
	}
	listener.Close()
	cmd := exec.Command(exePath)
	cmd.Dir = dir
	var out syncBuffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Start(); err != nil {
		t.Fatalf("starting server: %v", err)
	}
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		cmd.Process.Kill()
		cmd.Wait()
	}
	base := "http://127.0.0.1:18099"
	deadline := time.Now().Add(15 * time.Second)
	for {
		resp, err := http.Get(base + "/")
		if err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return base, stop
			}
		}
		if time.Now().After(deadline) {
			stop()
			t.Fatalf("server did not answer; output:\n%s", out.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func httpGet(t *testing.T, url string) (int, string) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(body)
}
