package codegen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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
		`_glimMux := http.NewServeMux()`,
		`HandleFunc("GET /{$}"`,
		`HandleFunc("GET /users/{id}"`,
		`HandleFunc("POST /todos"`,
		`HandleFunc("DELETE /todos/{id}"`,
		`title := _glimRequest.URL.Query().Get("title")`,
		`glimWebErrorJSON(_glimResponse, 400, "title is required")`,
		`strconv.Atoi(_glimNeeds_age)`,
		`glimNeedsDecimal(_glimNeeds_score)`,
		`glimNeedsBool(_glimNeeds_active)`,
		`var _glimMu sync.Mutex`,
		`_glimMu.Lock()`,
		`defer _glimMu.Unlock()`,
		`_glimRequest.Header.Get("Authorization")`,
		`glimWebErrorJSON(_glimResponse, 401, "Log in first")`,
		`_glimRequest.PathValue("id")`,
		`glimWebErrorResponse(_glimResponse,`,
		`glimWebErrorJSON(_glimResponse, 404, "Not found")`,
		`html.EscapeString(fmt.Sprint(id))`,
		`glimWebHTML(_glimResponse, 200,`,
		`glimWebJSON(_glimResponse, 201,`,
		`glimBodyAs(_glimRequest, &_glimBody, &_glimBodyRead, User{IsAdmin: false})`,
		`glimBodyAs(_glimRequest, &_glimBody, &_glimBodyRead, map[string]any{})`,
		`_glimRequest.URL.Query().Get("search")`,
		`glimWebText(_glimResponse, 200, term)`,
		`http.Redirect(_glimResponse, _glimRequest, "/", http.StatusFound)`,
		`_glimResponse.WriteHeader(204)`,
		`_glimMux.Handle("/static/", http.StripPrefix("/static", http.FileServer(http.Dir("public"))))`,
		`Glim web server listening on http://localhost:%d`,
		`http.ListenAndServe(fmt.Sprintf(":%d", 8080), _glimMux)`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated Go missing %q:\n%s", want, out)
		}
	}
}

func TestGenerateStatelessRouteHasNoMutex(t *testing.T) {
	out := generate(t, "use web\nget \"/\"\n    give \"hi\"\nstart 8080\n")
	if strings.Contains(out, "_glimMu.") || strings.Contains(out, "sync.Mutex") || strings.Contains(out, `"sync"`) {
		t.Errorf("stateless route should not generate a mutex:\n%s", out)
	}
	if !strings.Contains(out, `glimWebText(_glimResponse, 200, "hi")`) {
		t.Errorf("generated Go missing plain-text give:\n%s", out)
	}
}

// The generated web program must compile as one piece: handlers,
// helpers, imports and the mutex together.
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
	build := exec.Command(goPath, "build", "-o", filepath.Join(dir, "program"), mainGo)
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOTOOLCHAIN=local")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("generated Go does not compile: %v\n%s\n%s", err, output, out)
	}
}
