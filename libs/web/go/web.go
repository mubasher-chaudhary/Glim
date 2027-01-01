// Package web is the runtime of the official Tricks web
// library: the FastAPI-style framework behind
//
//	use web
//
//	get "/"
//	    give "Hello!"
//
//	start 8080
//
// The Tricks compiler turns each route into a handler closure and
// registers it with an App; everything that does not depend on
// the program's own types lives here instead of being generated
// into every program: the mux, route metadata, the automatic
// /docs page and /openapi.json, response writers, request-body
// decoding, needs-input parsing, static folders and starting the
// server. What stays generated is only what must touch the
// program's own values: handler bodies, needs variables, and the
// shared-state lock around them.
package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
)

// Need is one validated query input of a route, from a Tricks
// needs line: post "/todos" needs title, age number. Type is the
// Tricks type name: text, number, decimal or yes-no.
type Need struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// RouteInfo describes one registered route, for /docs and
// /openapi.json.
type RouteInfo struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Needs  []Need `json:"needs,omitempty"`
}

// App is one web application: a mux plus the route metadata the
// automatic documentation pages are built from.
type App struct {
	title       string
	mux         *http.ServeMux
	routes      []RouteInfo
	userDocs    bool // the program defined its own GET /docs
	userOpenAPI bool // the program defined its own GET /openapi.json
	docsReady   bool // automatic docs routes are registered
}

// NewApp makes an empty application. The title names the app on
// its /docs page; empty means "Tricks API".
func NewApp(title string) *App {
	if strings.TrimSpace(title) == "" {
		title = "Tricks API"
	}
	return &App{title: title, mux: http.NewServeMux()}
}

// Title is the application title shown on /docs.
func (a *App) Title() string { return a.title }

// Routes lists the program's routes in registration order. The
// automatic /docs and /openapi.json routes are not included.
func (a *App) Routes() []RouteInfo {
	return append([]RouteInfo(nil), a.routes...)
}

// Route registers one handler: method is a Tricks route word
// (get, post, put, patch, delete) and path is the Tricks path,
// with whole-segment parameters in brackets: "/users/[id]".
func (a *App) Route(method, path string, needs []Need, handler http.HandlerFunc) {
	method = strings.ToUpper(method)
	a.routes = append(a.routes, RouteInfo{Method: method, Path: path, Needs: needs})
	if method == http.MethodGet && path == "/docs" {
		a.userDocs = true
	}
	if method == http.MethodGet && path == "/openapi.json" {
		a.userOpenAPI = true
	}
	a.mux.HandleFunc(pattern(method, path), handler)
}

// pattern turns a Tricks route into a Go 1.22 mux pattern:
// GET /users/[id] -> "GET /users/{id}", GET / -> "GET /{$}".
func pattern(method, path string) string {
	if path == "/" {
		return method + " /{$}"
	}
	segments := strings.Split(path, "/")
	for i, segment := range segments {
		if strings.HasPrefix(segment, "[") && strings.HasSuffix(segment, "]") {
			segments[i] = "{" + segment[1:len(segment)-1] + "}"
		}
	}
	return method + " " + strings.Join(segments, "/")
}

// ServeFolder serves a static folder at an address, from a
// Tricks serve folder line. The address is checked the way the
// Tricks checker checks a written one, because it may be
// computed at run time.
func (a *App) ServeFolder(folder, at string) error {
	if folder == "" || !strings.HasPrefix(at, "/") || strings.ContainsAny(at, " ?#{}[]*\\") ||
		(at != "/" && strings.HasSuffix(at, "/")) {
		return fmt.Errorf("serve folder %q at %q is not a folder and plain address Tricks can serve", folder, at)
	}
	if at == "/" {
		a.mux.Handle("/", http.FileServer(http.Dir(folder)))
		return nil
	}
	a.mux.Handle(at+"/", http.StripPrefix(at, http.FileServer(http.Dir(folder))))
	return nil
}

// Handler returns the application's HTTP handler, registering
// the automatic /docs and /openapi.json routes first unless the
// program defined its own. Start uses it; tests can too.
func (a *App) Handler() http.Handler {
	if !a.docsReady {
		a.docsReady = true
		if !a.userDocs {
			a.mux.HandleFunc("GET /docs", a.serveDocs)
		}
		if !a.userOpenAPI {
			a.mux.HandleFunc("GET /openapi.json", a.serveOpenAPI)
		}
	}
	return a.mux
}

// Start listens on port and serves until the program is stopped.
// It prints where the app and its docs live, and exits with a
// plain-words message when the port cannot be used — the Tricks
// start line has no caller to hand a failure back to.
func (a *App) Start(port int) {
	if port < 1 || port > 65535 {
		fmt.Fprintf(os.Stderr, "Oops — port %d is not a real port. Ports run from 1 to 65535.\nFix: start on a port like 8080.\n", port)
		os.Exit(1)
	}
	fmt.Printf("Tricks web server listening on http://localhost:%d\n", port)
	fmt.Printf("API docs at http://localhost:%d/docs\n", port)
	if err := http.ListenAndServe(fmt.Sprintf(":%d", port), a.Handler()); err != nil {
		fmt.Fprintf(os.Stderr, "Oops — could not start the web server on port %d: %v\nFix: another program may already be using that port. Stop it, or start on a different port, like start 9090.\n", port, err)
		os.Exit(1)
	}
}

// Error is a failure with an HTTP status, from fail 404 "Not
// found" in a route or a task a route calls.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return e.Message }

// JSON answers a request with a JSON value. The value is encoded
// before anything is written, so an encoding failure can still
// answer a clean 500 instead of half a reply.
func JSON(w http.ResponseWriter, status int, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		ErrorJSON(w, 500, "could not turn the answer into json")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	fmt.Fprintln(w, string(data))
}

// Text answers a request with plain text.
func Text(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprint(w, text)
}

// HTML answers a request with an HTML page. Interpolated values
// were already escaped by the generated code.
func HTML(w http.ResponseWriter, status int, page string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprint(w, page)
}

// ErrorJSON answers a request with a JSON error:
// {"error": "message"} with the given status.
func ErrorJSON(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	data, _ := json.Marshal(map[string]any{"error": message})
	fmt.Fprintln(w, string(data))
}

// ErrorResponse answers an unhandled route failure: the fail
// status when there is one, otherwise 500. The server keeps
// running either way.
func ErrorResponse(w http.ResponseWriter, err error) {
	var webError *Error
	if errors.As(err, &webError) {
		ErrorJSON(w, webError.Status, webError.Message)
		return
	}
	ErrorJSON(w, 500, err.Error())
}

// BodyAs reads the request body once (later reads reuse the
// cached bytes) and decodes it as JSON into the prototype's
// type. A body that is not that JSON fails with status 400.
func BodyAs[T any](r *http.Request, cache *[]byte, read *bool, prototype T) (T, error) {
	if !*read {
		*read = true
		data, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
		if err != nil {
			return prototype, &Error{Status: 400, Message: "could not read the request body"}
		}
		*cache = data
	}
	if len(*cache) == 0 {
		return prototype, &Error{Status: 400, Message: "the request body is empty, so there is no json to read"}
	}
	value := prototype
	if err := json.Unmarshal(*cache, &value); err != nil {
		return prototype, &Error{Status: 400, Message: fmt.Sprintf("the request body is not the json this route expects: %v", err)}
	}
	return value, nil
}

// NeedsDecimal reads a decimal needs input, rejecting the NaN
// and infinity spellings ParseFloat would otherwise accept.
func NeedsDecimal(text string) (float64, error) {
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("not a decimal number")
	}
	return value, nil
}

// NeedsBool reads a yes-no needs input: yes, no, true or false,
// in any capitalisation.
func NeedsBool(text string) (bool, error) {
	switch strings.ToLower(text) {
	case "yes", "true":
		return true, nil
	case "no", "false":
		return false, nil
	default:
		return false, fmt.Errorf("not yes or no")
	}
}

// pathParams lists the [name] segments of a Tricks path.
func pathParams(path string) []string {
	var params []string
	for _, segment := range strings.Split(path, "/") {
		if strings.HasPrefix(segment, "[") && strings.HasSuffix(segment, "]") {
			params = append(params, segment[1:len(segment)-1])
		}
	}
	return params
}

// openAPIPath turns /users/[id] into the OpenAPI /users/{id}.
func openAPIPath(path string) string {
	segments := strings.Split(path, "/")
	for i, segment := range segments {
		if strings.HasPrefix(segment, "[") && strings.HasSuffix(segment, "]") {
			segments[i] = "{" + segment[1:len(segment)-1] + "}"
		}
	}
	return strings.Join(segments, "/")
}

// serveOpenAPI answers GET /openapi.json: a small OpenAPI 3
// document describing every route, so tools (and other
// programs) can read the API's shape.
func (a *App) serveOpenAPI(w http.ResponseWriter, r *http.Request) {
	paths := map[string]map[string]any{}
	for _, route := range a.routes {
		path := openAPIPath(route.Path)
		if paths[path] == nil {
			paths[path] = map[string]any{}
		}
		var parameters []map[string]any
		for _, param := range pathParams(route.Path) {
			parameters = append(parameters, map[string]any{
				"name": param, "in": "path", "required": true,
				"schema": map[string]any{"type": "string"},
			})
		}
		for _, need := range route.Needs {
			parameters = append(parameters, map[string]any{
				"name": need.Name, "in": "query", "required": true,
				"schema": map[string]any{"type": openAPIType(need.Type)},
			})
		}
		operation := map[string]any{
			"summary": route.Method + " " + route.Path,
			"responses": map[string]any{
				"200": map[string]any{"description": "OK"},
			},
		}
		if len(parameters) > 0 {
			operation["parameters"] = parameters
		}
		paths[path][strings.ToLower(route.Method)] = operation
	}
	JSON(w, 200, map[string]any{
		"openapi": "3.0.0",
		"info":    map[string]any{"title": a.title, "version": "1.0.0"},
		"paths":   paths,
	})
}

func openAPIType(tricksType string) string {
	switch tricksType {
	case "number":
		return "integer"
	case "decimal":
		return "number"
	case "yes-no":
		return "boolean"
	default:
		return "string"
	}
}

// serveDocs answers GET /docs: a self-contained HTML page (no
// external assets, no CDN) listing every route, FastAPI-style.
func (a *App) serveDocs(w http.ResponseWriter, r *http.Request) {
	var b strings.Builder
	title := html.EscapeString(a.title)
	b.WriteString("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	fmt.Fprintf(&b, "<title>%s — API docs</title>\n", title)
	b.WriteString(docsCSS)
	b.WriteString("</head>\n<body>\n<main>\n")
	fmt.Fprintf(&b, "<h1>%s</h1>\n", title)
	b.WriteString("<p class=\"sub\">API documentation, generated by the Tricks web library. " +
		"Machine-readable version: <a href=\"/openapi.json\">/openapi.json</a></p>\n")
	if len(a.routes) == 0 {
		b.WriteString("<p>No routes yet. Add one in your .trx file:</p>\n")
		b.WriteString("<pre>get \"/\"\n    give \"Hello!\"</pre>\n")
	}
	routes := append([]RouteInfo(nil), a.routes...)
	sort.SliceStable(routes, func(i, j int) bool {
		if routes[i].Path != routes[j].Path {
			return routes[i].Path < routes[j].Path
		}
		return routes[i].Method < routes[j].Method
	})
	for _, route := range routes {
		method := html.EscapeString(route.Method)
		path := html.EscapeString(route.Path)
		fmt.Fprintf(&b, "<section class=\"route\">\n<div class=\"head\">"+
			"<span class=\"method m-%s\">%s</span><code class=\"path\">%s</code>",
			strings.ToLower(method), method, path)
		if route.Method == http.MethodGet && len(pathParams(route.Path)) == 0 && len(route.Needs) == 0 {
			fmt.Fprintf(&b, "<a class=\"try\" href=\"%s\">try it</a>", path)
		}
		b.WriteString("</div>\n")
		params := pathParams(route.Path)
		if len(params) > 0 || len(route.Needs) > 0 {
			b.WriteString("<table>\n<tr><th>Input</th><th>Where</th><th>Type</th></tr>\n")
			for _, param := range params {
				fmt.Fprintf(&b, "<tr><td><code>%s</code></td><td>path</td><td>text</td></tr>\n",
					html.EscapeString(param))
			}
			for _, need := range route.Needs {
				fmt.Fprintf(&b, "<tr><td><code>%s</code></td><td>query (needs)</td><td>%s</td></tr>\n",
					html.EscapeString(need.Name), html.EscapeString(need.Type))
			}
			b.WriteString("</table>\n")
		}
		b.WriteString("</section>\n")
	}
	b.WriteString("<footer>Built with <strong>Tricks</strong> — write it like you say it. " +
		"Install the framework with <code>tiki install web</code>.</footer>\n")
	b.WriteString("</main>\n</body>\n</html>\n")
	HTML(w, 200, b.String())
}

// docsCSS is the whole /docs stylesheet, inline so the page
// works offline and inside a single binary.
const docsCSS = `<style>
body{font-family:system-ui,-apple-system,"Segoe UI",sans-serif;margin:0;background:#fafafa;color:#1a1a1a}
main{max-width:820px;margin:0 auto;padding:32px 20px 48px}
h1{font-size:28px;margin:0 0 4px}
.sub{color:#555;margin:0 0 24px}
a{color:#0b5cad}
.route{background:#fff;border:1px solid #e2e2e2;border-radius:10px;padding:14px 16px;margin:0 0 12px}
.head{display:flex;align-items:center;gap:12px;flex-wrap:wrap}
.method{font-weight:700;font-size:12px;letter-spacing:.04em;color:#fff;border-radius:6px;padding:3px 9px;min-width:52px;text-align:center}
.m-get{background:#1a7f37}.m-post{background:#0b5cad}.m-put{background:#9a6700}
.m-patch{background:#6e40c9}.m-delete{background:#cf222e}
.path{font-size:16px;font-weight:600}
.try{margin-left:auto;font-size:13px}
table{border-collapse:collapse;margin-top:12px;width:100%;font-size:14px}
th,td{text-align:left;padding:6px 10px;border-top:1px solid #eee}
th{color:#555;font-weight:600;border-top:none}
pre{background:#111;color:#f5f5f5;border-radius:10px;padding:14px 16px;overflow-x:auto}
footer{color:#777;font-size:13px;margin-top:28px}
@media(prefers-color-scheme:dark){
body{background:#111;color:#eee}.sub{color:#aaa}.route{background:#1b1b1b;border-color:#333}
th,td{border-color:#2c2c2c}th{color:#aaa}a{color:#6cb6ff}footer{color:#888}}
</style>
`
