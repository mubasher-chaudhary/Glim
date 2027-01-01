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
	"io"
	"math"
	"net/http"
	"os"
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
