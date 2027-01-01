package runner

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mubasher-chaudhary/Tricks/internal/tiki"
)

// syncBuffer collects server output safely while the server runs.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type todoJSON struct {
	Id    int    `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

// TestTodoAPIUnderLoad is the Phase 5 done-when proof: the
// examples/todo-api server, built with Go's race detector when
// this machine supports it, takes 200 concurrent posts mixed
// with 200 concurrent list reads. Every post must answer 201
// with a unique id, the final list must hold all 200, and the
// server must report no data race.
func TestTodoAPIUnderLoad(t *testing.T) {
	goPath := requireGo(t)
	// web is an Official Library: copy the example to a temp
	// project and install web into it (bundled, no flag), the
	// way a user would, then generate from that project.
	project := filepath.Join(t.TempDir(), "todo-api")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"main.trx", "tricks.info"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "examples", "todo-api", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(project, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tiki.Install(tiki.Options{
		ProjectDir: project, CacheDir: filepath.Join(t.TempDir(), "tiki-cache"),
		BundledDir: filepath.Join("..", "..", "libs"), Stdout: &bytes.Buffer{},
	}, []string{"web"}); err != nil {
		t.Fatalf("tiki install web: %v", err)
	}
	goSource, err := ShowGo(project)
	if err != nil {
		t.Fatalf("ShowGo todo-api: %v", err)
	}
	dir := t.TempDir()
	mainGo := filepath.Join(dir, "main.go")
	if err := os.WriteFile(mainGo, []byte(goSource), 0o644); err != nil {
		t.Fatal(err)
	}
	webGo, err := filepath.Abs(filepath.Join(project, "tiki_libs", "web", "go"))
	if err != nil {
		t.Fatal(err)
	}
	goMod := "module tricks.local/program\n\ngo 1.22\n\nrequire tiki.local/web v0.0.0\n\nreplace tiki.local/web => " +
		strconv.Quote(filepath.ToSlash(webGo)) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	exeName := "todo-api"
	if runtime.GOOS == "windows" {
		exeName += ".exe"
	}
	exe := filepath.Join(dir, exeName)
	race := raceDetectorAvailable(goPath, testCacheRoot())
	args := []string{"build"}
	cgo := "CGO_ENABLED=0"
	if race {
		args = append(args, "-race")
		cgo = "CGO_ENABLED=1"
	}
	args = append(args, "-o", exe, mainGo)
	build := exec.Command(goPath, args...)
	build.Dir = dir
	build.Env = append(os.Environ(), cgo, "GOTOOLCHAIN=local", "GOFLAGS=-mod=mod", "GOPROXY=off",
		"GOCACHE="+filepath.Join(testCacheRoot(), "go-build-cache"))
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building todo-api (race=%v): %v\n%s", race, err, output)
	}
	t.Logf("todo-api built with race detector: %v", race)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()

	server := exec.Command(exe)
	server.Env = append(os.Environ(), fmt.Sprintf("PORT=%d", port))
	var serverOut syncBuffer
	server.Stdout = &serverOut
	server.Stderr = &serverOut
	if err := server.Start(); err != nil {
		t.Fatalf("starting todo-api: %v", err)
	}
	defer func() {
		server.Process.Kill()
		server.Wait()
	}()
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			MaxIdleConnsPerHost: 64,
		},
	}

	// Wait for the server to answer.
	deadline := time.Now().Add(15 * time.Second)
	for {
		resp, err := client.Get(base + "/")
		if err == nil {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("todo-api did not start; output:\n%s", serverOut.String())
		}
		time.Sleep(50 * time.Millisecond)
	}

	// The needs and fail-404 behaviour, before the load.
	resp, err := client.Post(base+"/todos", "text/plain", nil)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(body), "title is required") {
		t.Errorf("POST without title = %d %s, want 400 title is required", resp.StatusCode, body)
	}
	resp, err = client.Get(base + "/todos/999")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound || !strings.Contains(string(body), "No todo with id 999") {
		t.Errorf("GET missing todo = %d %s, want 404", resp.StatusCode, body)
	}

	const posts = 200
	ids := make(chan int, posts)
	errs := make(chan error, 2*posts)
	// Cap simultaneous dials: 400 at once overflows the Windows
	// accept backlog and the OS refuses connections even though
	// the server is healthy. 64 in flight is still real load.
	slots := make(chan struct{}, 64)
	var wg sync.WaitGroup
	for i := 0; i < posts; i++ {
		wg.Add(2)
		go func(i int) {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			url := fmt.Sprintf("%s/todos?title=Todo+%d", base, i)
			resp, err := client.Post(url, "text/plain", nil)
			if err != nil {
				errs <- fmt.Errorf("post %d: %w", i, err)
				return
			}
			defer resp.Body.Close()
			var item todoJSON
			if err := json.NewDecoder(resp.Body).Decode(&item); err != nil {
				errs <- fmt.Errorf("post %d decode: %w", i, err)
				return
			}
			if resp.StatusCode != http.StatusCreated {
				errs <- fmt.Errorf("post %d status %d, want 201", i, resp.StatusCode)
				return
			}
			ids <- item.Id
		}(i)
		go func(i int) {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			resp, err := client.Get(base + "/todos")
			if err != nil {
				errs <- fmt.Errorf("list %d: %w", i, err)
				return
			}
			defer resp.Body.Close()
			var items []todoJSON
			if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
				errs <- fmt.Errorf("list %d decode: %w", i, err)
				return
			}
			if resp.StatusCode != http.StatusOK {
				errs <- fmt.Errorf("list %d status %d, want 200", i, resp.StatusCode)
			}
		}(i)
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	seen := map[int]bool{}
	count := 0
	for id := range ids {
		if seen[id] {
			t.Errorf("duplicate todo id %d under load", id)
		}
		seen[id] = true
		count++
	}
	if count != posts {
		t.Errorf("created %d todos, want %d", count, posts)
	}

	resp, err = client.Get(base + "/todos")
	if err != nil {
		t.Fatal(err)
	}
	var final []todoJSON
	if err := json.NewDecoder(resp.Body).Decode(&final); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if len(final) != posts {
		t.Errorf("final list holds %d todos, want %d", len(final), posts)
	}
	t.Logf("load: %d posts + %d lists concurrent, %d unique ids, final count %d",
		posts, posts, len(seen), len(final))

	server.Process.Kill()
	server.Wait()
	output := serverOut.String()
	if strings.Contains(output, "DATA RACE") || strings.Contains(output, "panic") {
		t.Errorf("server output shows a race or panic:\n%s", output)
	}
	if !strings.Contains(output, "listening on") {
		t.Errorf("server output missing startup line:\n%s", output)
	}
}
