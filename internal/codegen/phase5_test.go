package codegen

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

const webProgram = `use web

a User has
    Name text
    IsAdmin = no

todos = [] of text
next_id = 1

before every request
    token = header "Authorization"
    if token is empty then fail 401 "Log in first"

get "/"
    give "Hello"

get "/users/[id]"
    id = number from param "id"
    if id = 0 then fail 404 "Not found"
    give html "<h1>User [id]</h1>"

post "/todos" needs title, age number, score decimal, active yes-no
    add title to todos
    add 1 to next_id
    give ["title" = title, "age" = age, "score" = score, "active" = active], status 201

post "/users"
    user = body as User
    give json user, status 201

post "/echo"
    give body as map

get "/search"
    term = query "search"
    give term

get "/old"
    redirect "/"

delete "/todos/[id]"
    give status 204

serve folder "public" at "/static"
start 8080
`

func TestGenerateWebRoutes(t *testing.T) {
	out := generate(t, webProgram)
	for _, want := range []string{
		`_tricksApp := web.NewApp("")`,
		`_tricksApp.Route("get", "/", nil,`,
		`_tricksApp.Route("get", "/users/[id]", nil,`,
		`_tricksApp.Route("post", "/todos", []web.Need{{Name: "title", Type: "text"}, {Name: "age", Type: "number"}, {Name: "score", Type: "decimal"}, {Name: "active", Type: "yes-no"}},`,
		`_tricksApp.Route("delete", "/todos/[id]", nil,`,
		`title := _tricksRequest.URL.Query().Get("title")`,
		`web.ErrorJSON(_tricksResponse, 400, "title is required")`,
		`strconv.Atoi(_tricksNeeds_age)`,
		`web.NeedsDecimal(_tricksNeeds_score)`,
		`web.NeedsBool(_tricksNeeds_active)`,
		`var _tricksMu sync.Mutex`,
		`_tricksMu.Lock()`,
		`defer _tricksMu.Unlock()`,
		`_tricksRequest.Header.Get("Authorization")`,
		`web.ErrorJSON(_tricksResponse, 401, "Log in first")`,
		`_tricksRequest.PathValue("id")`,
		`web.ErrorResponse(_tricksResponse,`,
		`web.ErrorJSON(_tricksResponse, 404, "Not found")`,
		`html.EscapeString(fmt.Sprint(id))`,
		`web.HTML(_tricksResponse, 200,`,
		`web.JSON(_tricksResponse, 201,`,
		`web.BodyAs(_tricksRequest, &_tricksBody, &_tricksBodyRead, User{IsAdmin: false})`,
		`web.BodyAs(_tricksRequest, &_tricksBody, &_tricksBodyRead, map[string]any{})`,
		`_tricksRequest.URL.Query().Get("search")`,
		`web.Text(_tricksResponse, 200, term)`,
		`http.Redirect(_tricksResponse, _tricksRequest, "/", http.StatusFound)`,
		`_tricksResponse.WriteHeader(204)`,
		`_tricksApp.ServeFolder("public", "/static")`,
		`web "tiki.local/web"`,
		`_tricksApp.Start(8080)`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated Go missing %q:\n%s", want, out)
		}
	}
}

func TestGenerateStatelessRouteHasNoMutex(t *testing.T) {
	out := generate(t, "use web\nget \"/\"\n    give \"hi\"\nstart 8080\n")
	if strings.Contains(out, "_tricksMu.") || strings.Contains(out, "sync.Mutex") || strings.Contains(out, `"sync"`) {
		t.Errorf("stateless route should not generate a mutex:\n%s", out)
	}
	if !strings.Contains(out, `web.Text(_tricksResponse, 200, "hi")`) {
		t.Errorf("generated Go missing plain-text give:\n%s", out)
	}
}

// The generated web program must compile as one piece: handlers,
// the mutex, and the official web library package it imports
// (replaced with libs/web/go, as Tiki builds arrange).
func TestGenerateWebProgramCompiles(t *testing.T) {
	goPath, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not on PATH")
	}
	out := generate(t, webProgram)
	dir := t.TempDir()
	mainGo := filepath.Join(dir, "main.go")
	if err := os.WriteFile(mainGo, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
	webGo, err := filepath.Abs(filepath.Join("..", "..", "libs", "web", "go"))
	if err != nil {
		t.Fatal(err)
	}
	goMod := "module tricks.local/program\n\ngo 1.22\n\nrequire tiki.local/web v0.0.0\n\nreplace tiki.local/web => " +
		strconv.Quote(filepath.ToSlash(webGo)) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	build := exec.Command(goPath, "build", "-o", filepath.Join(dir, "program"), mainGo)
	build.Dir = dir
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOTOOLCHAIN=local", "GOFLAGS=-mod=mod", "GOPROXY=off")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("generated Go does not compile: %v\n%s\n%s", err, output, out)
	}
}

// runGenerated builds a generated program and runs it, returning
// stdout and stderr separately.
func runGenerated(t *testing.T, source string) (string, string) {
	t.Helper()
	goPath, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not on PATH")
	}
	out := generate(t, source)
	dir := t.TempDir()
	mainGo := filepath.Join(dir, "main.go")
	if err := os.WriteFile(mainGo, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
	exeName := "program"
	if runtime.GOOS == "windows" {
		exeName += ".exe"
	}
	exe := filepath.Join(dir, exeName)
	build := exec.Command(goPath, "build", "-o", exe, mainGo)
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOTOOLCHAIN=local")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("generated Go does not compile: %v\n%s\n%s", err, output, out)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("program failed: %v\nstdout:\n%s\nstderr:\n%s\ngenerated:\n%s",
			err, stdout.String(), stderr.String(), out)
	}
	return strings.ReplaceAll(stdout.String(), "\r\n", "\n"),
		strings.ReplaceAll(stderr.String(), "\r\n", "\n")
}

func TestGenerateConcurrencyForms(t *testing.T) {
	out := generate(t, "count = 0\ninbox = channel of text\nbackground\n    add 1 to count\n    send \"done\" to inbox\nmessage = receive from inbox\nsay \"[message] [count]\"\n")
	for _, want := range []string{
		`inbox = make(chan string)`,
		`go func() {`,
		`_tricksMu.Lock()`,
		`defer _tricksMu.Unlock()`,
		`inbox <- "done"`,
		`:= <-inbox`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated Go missing %q:\n%s", want, out)
		}
	}

	// Channel-only background work needs no mutex: channels are
	// already safe, and locking around them could deadlock.
	out = generate(t, "inbox = channel of text\nbackground\n    send \"done\" to inbox\nsay receive from inbox\n")
	if strings.Contains(out, "_tricksMu.") || strings.Contains(out, "sync.Mutex") {
		t.Errorf("channel-only background should not generate a mutex:\n%s", out)
	}

	out = generate(t, "total = 0\ntry\n    together\n        add 1 to total\n        add 2 to total\ncatch problem\n    say problem\nsay total\n")
	for _, want := range []string{
		`sync.WaitGroup`,
		`.Add(2)`,
		`.Wait()`,
		`_tricksMu.Lock()`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated Go missing %q:\n%s", want, out)
		}
	}
}

// A channel ping-pong between main and a background block.
func TestRunChannelPingPong(t *testing.T) {
	stdout, stderr := runGenerated(t, `inbox = channel of text
reply = channel of text
background
    message = receive from inbox
    send "pong [message]" to reply
send "ping" to inbox
say receive from reply
`)
	if stdout != "pong ping\n" || stderr != "" {
		t.Errorf("stdout=%q stderr=%q, want pong ping and no errors", stdout, stderr)
	}
}

// Together branches adding to a captured local are serialised by
// the mutex, so no update is lost.
func TestRunTogetherSumming(t *testing.T) {
	stdout, stderr := runGenerated(t, `to count_up returns number
    total = 0
    together
        add 1 to total
        add 2 to total
        add 3 to total
    give total
say count_up
`)
	if stdout != "6\n" || stderr != "" {
		t.Errorf("stdout=%q stderr=%q, want 6 and no errors", stdout, stderr)
	}
}

// A background failure is reported in plain words and stops only
// that block; the main flow carries on.
func TestRunBackgroundFailure(t *testing.T) {
	stdout, stderr := runGenerated(t, `use time
done = channel of text
background
    fail "boom"
background
    wait 100 milliseconds
    send "alive" to done
say receive from done
say "main alive"
`)
	if stdout != "alive\nmain alive\n" {
		t.Errorf("stdout=%q, want alive/main alive", stdout)
	}
	if !strings.Contains(stderr, "background work stopped: boom") {
		t.Errorf("stderr=%q, want the background failure reported", stderr)
	}
	if strings.Contains(stderr, "goroutine") || strings.Contains(stderr, "panic") {
		t.Errorf("stderr should not hold a panic stack:\n%s", stderr)
	}
}

// A together branch failure reaches the surrounding try, after
// every branch has finished.
func TestRunTogetherFailureCaught(t *testing.T) {
	stdout, stderr := runGenerated(t, `try
    together
        fail "branch failed"
        say "other branch"
catch problem
    say "caught [problem]"
`)
	if stdout != "other branch\ncaught branch failed\n" || stderr != "" {
		t.Errorf("stdout=%q stderr=%q", stdout, stderr)
	}
}

// fail with a status inside together in a route keeps its status
// on the way to the response.
func TestGenerateTogetherFailStatusInRoute(t *testing.T) {
	out := generate(t, "use web\nget \"/thing\"\n    together\n        fail 404 \"Not found\"\n        say \"other\"\n    give \"ok\"\nstart 8080\n")
	for _, want := range []string{
		`return &web.Error{Status: 404, Message: "Not found"}`,
		`web.ErrorResponse(_tricksResponse,`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated Go missing %q:\n%s", want, out)
		}
	}
}

// A shared background block that updates a value and then sends
// must not deadlock against main receiving and then reading the
// value: main does not hold the mutex while it waits.
func TestRunSharedBackgroundSendReceive(t *testing.T) {
	stdout, stderr := runGenerated(t, `count = 0
done = channel of text
background
    add 1 to count
    send "done" to done
message = receive from done
say "[message] [count]"
`)
	if stdout != "done 1\n" || stderr != "" {
		t.Errorf("stdout=%q stderr=%q, want done 1", stdout, stderr)
	}
}

// A task whose together branches update shared state, called
// from main: main must not hold the mutex across the call, or
// the branches would wait for it forever.
func TestRunTogetherTaskFromMain(t *testing.T) {
	stdout, stderr := runGenerated(t, `count = 0
to bump returns number
    together
        add 1 to count
        add 2 to count
    give count
say bump
say count
`)
	if stdout != "3\n3\n" || stderr != "" {
		t.Errorf("stdout=%q stderr=%q, want 3/3", stdout, stderr)
	}
}
