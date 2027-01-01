package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testApp() *App {
	app := NewApp("demo-api")
	app.Route("get", "/", nil, func(w http.ResponseWriter, r *http.Request) {
		Text(w, 200, "Hello!")
	})
	app.Route("post", "/todos", []Need{{Name: "title", Type: "text"}},
		func(w http.ResponseWriter, r *http.Request) {
			JSON(w, 201, map[string]any{"title": r.URL.Query().Get("title")})
		})
	app.Route("get", "/todos/[id]", nil, func(w http.ResponseWriter, r *http.Request) {
		JSON(w, 200, map[string]any{"id": r.PathValue("id")})
	})
	return app
}

func get(t *testing.T, app *App, path string) (int, string) {
	t.Helper()
	recorder := httptest.NewRecorder()
	app.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	return recorder.Code, recorder.Body.String()
}

func TestDocsPageListsRoutes(t *testing.T) {
	code, body := get(t, testApp(), "/docs")
	if code != 200 {
		t.Fatalf("GET /docs = %d, want 200", code)
	}
	for _, want := range []string{
		"demo-api", "GET", "POST", "/todos", "/todos/[id]",
		"title", "query (needs)", "/openapi.json",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/docs should mention %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "http://") || strings.Contains(body, "https://") {
		t.Errorf("/docs must be self-contained, no external assets:\n%s", body)
	}
}

func TestOpenAPIJSON(t *testing.T) {
	code, body := get(t, testApp(), "/openapi.json")
	if code != 200 {
		t.Fatalf("GET /openapi.json = %d, want 200", code)
	}
	var doc struct {
		OpenAPI string `json:"openapi"`
		Info    struct {
			Title string `json:"title"`
		} `json:"info"`
		Paths map[string]map[string]struct {
			Parameters []struct {
				Name string `json:"name"`
				In   string `json:"in"`
			} `json:"parameters"`
		} `json:"paths"`
	}
	if err := json.Unmarshal([]byte(body), &doc); err != nil {
		t.Fatalf("openapi.json is not JSON: %v\n%s", err, body)
	}
	if doc.OpenAPI != "3.0.0" || doc.Info.Title != "demo-api" {
		t.Errorf("openapi header = %+v", doc)
	}
	if _, ok := doc.Paths["/todos/{id}"]["get"]; !ok {
		t.Errorf("paths should hold /todos/{id} get: %s", body)
	}
	params := doc.Paths["/todos"]["post"].Parameters
	if len(params) != 1 || params[0].Name != "title" || params[0].In != "query" {
		t.Errorf("post /todos parameters = %+v, want title query", params)
	}
}

func TestUserDocsRouteWins(t *testing.T) {
	app := testApp()
	app.Route("get", "/docs", nil, func(w http.ResponseWriter, r *http.Request) {
		Text(w, 200, "my own docs")
	})
	app.Route("get", "/openapi.json", nil, func(w http.ResponseWriter, r *http.Request) {
		Text(w, 200, "my own json")
	})
	if _, body := get(t, app, "/docs"); body != "my own docs" {
		t.Errorf("user /docs should win, got %q", body)
	}
	if _, body := get(t, app, "/openapi.json"); body != "my own json" {
		t.Errorf("user /openapi.json should win, got %q", body)
	}
}

func TestRoutesStillServe(t *testing.T) {
	app := testApp()
	if code, body := get(t, app, "/"); code != 200 || body != "Hello!" {
		t.Errorf("GET / = %d %q", code, body)
	}
	if code, body := get(t, app, "/todos/7"); code != 200 || !strings.Contains(body, `"7"`) {
		t.Errorf("GET /todos/7 = %d %q", code, body)
	}
}

func TestServeFolderRejectsBadAddress(t *testing.T) {
	app := NewApp("")
	if err := app.ServeFolder("public", "static"); err == nil {
		t.Error("ServeFolder without leading / should fail")
	}
	if err := app.ServeFolder("", "/static"); err == nil {
		t.Error("ServeFolder with empty folder should fail")
	}
}

func TestDocsTryItForm(t *testing.T) {
	_, body := get(t, testApp(), "/docs")
	for _, want := range []string{
		// expandable route sections with method/path data
		`<details class="route" data-method="POST" data-path="/todos">`,
		`<details class="route" data-method="GET" data-path="/todos/[id]">`,
		// required needs input for POST, path input for GET
		`data-kind="query" data-name="title"`,
		`data-kind="path" data-name="id"`,
		"required",
		// JSON body textarea on POST, send button, result areas
		`data-kind="body"`,
		"Send request",
		`class="request"`, `class="response"`,
		// fetch wiring + required validation message
		"fetch(url, options)",
		"Fill the required field(s) first",
		// sharp dev style: no rounded corners, no gradients
		"border-radius:0",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/docs try-it should contain %q", want)
		}
	}
	for _, banned := range []string{"linear-gradient", "transition:", "border-radius:10px"} {
		if strings.Contains(body, banned) {
			t.Errorf("/docs style must stay plain sharp, found %q", banned)
		}
	}
}

func TestDocsEscapesTitleAndPath(t *testing.T) {
	app := NewApp(`<script>alert(1)</script>`)
	app.Route("get", "/x/[id]", nil, func(w http.ResponseWriter, r *http.Request) {})
	_, body := get(t, app, "/docs")
	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Errorf("/docs must escape the title:\n%s", body)
	}
	if !strings.Contains(body, "&lt;script&gt;") {
		t.Errorf("/docs should show the escaped title:\n%s", body)
	}
}
