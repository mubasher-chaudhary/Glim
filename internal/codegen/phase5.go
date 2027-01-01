// Phase 5 code generation (spec 3.10, 4.1, 6.2, 6.3): use web
// routes on Go 1.22 net/http patterns, needs validation, give
// responses, request helpers, static files, the before hook and
// start. Concurrency generation (background, together, channels)
// is in phase5_concurrency.go.
//
// A route becomes a handler closure registered on a mux:
//
//	mux.HandleFunc("POST /todos", func(w http.ResponseWriter, r *http.Request) {
//	    title := r.URL.Query().Get("title")
//	    if title == "" {
//	        tricksWebErrorJSON(w, 400, "title is required")
//	        return
//	    }
//	    _tricksMu.Lock()
//	    defer _tricksMu.Unlock()
//	    ...
//	    tricksWebJSON(w, 201, item)
//	    return
//	})
//
// The handler parameters are named _tricksResponse and
// _tricksRequest in the generated code so a route variable called
// w or r can never collide with them.
//
// Shared state: when the checker marked a route (or the before
// block) as touching shared top-level values, the whole handler
// body holds _tricksMu. That makes a read-modify-write across
// several lines — read next_id, add the todo, add 1 to next_id —
// atomic against other requests, which is what the Todo API
// under load needs. The price is that requests touching shared
// state run one at a time; correctness first.
package codegen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/checker"
	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

// locksOwnBody reports whether a statement generates its own
// locking, so the main-statement wrapper must not add another.
func locksOwnBody(stmt parser.Statement) bool {
	switch stmt.(type) {
	case *parser.RouteStatement, *parser.BeforeStatement,
		*parser.StartStatement, *parser.ServeStatement,
		*parser.BackgroundStatement, *parser.TogetherStatement,
		*parser.SendStatement:
		// A send locks only while its value is worked out
		// (phase5_concurrency.go), never across the send
		// itself, which waits for a receiver.
		return true
	}
	return false
}

// phase5Statement generates the Phase 5 statements. It reports
// false for statements the earlier phases own.
func (g *generator) phase5Statement(b *strings.Builder, stmt parser.Statement, level int) (bool, error) {
	switch s := stmt.(type) {
	case *parser.RouteStatement:
		return true, g.routeStatement(b, s, level)
	case *parser.BeforeStatement:
		// Inlined into every handler; nothing to register here.
		return true, nil
	case *parser.StartStatement:
		return true, g.startStatement(b, s, level)
	case *parser.ServeStatement:
		return true, g.serveStatement(b, s, level)
	case *parser.RedirectStatement:
		if g.inConcurrency() || !g.inRoute {
			return true, fmt.Errorf("tricks bug: redirect outside a route reached codegen")
		}
		target, err := g.compileExpr(s.Target)
		if err != nil {
			return true, err
		}
		g.emitPrelude(b, level, target.prelude)
		g.needsHTTP = true
		g.line(b, level, fmt.Sprintf("http.Redirect(%s, %s, %s, http.StatusFound)",
			g.routeWriter, g.routeRequest, target.code))
		g.line(b, level, "return")
		return true, nil
	case *parser.BackgroundStatement, *parser.TogetherStatement, *parser.SendStatement:
		return true, g.concurrencyStatement(b, stmt, level)
	}
	return false, nil
}

// goPattern turns a Tricks route into a Go 1.22 mux pattern:
// get "/users/[id]" -> "GET /users/{id}", get "/" -> "GET /{$}".
func goPattern(route *parser.RouteStatement) string {
	method := strings.ToUpper(route.Method)
	if route.Path == "/" {
		return method + " /{$}"
	}
	segments := strings.Split(route.Path, "/")
	for i, segment := range segments {
		if strings.HasPrefix(segment, "[") && strings.HasSuffix(segment, "]") {
			segments[i] = "{" + segment[1:len(segment)-1] + "}"
		}
	}
	return method + " " + strings.Join(segments, "/")
}

// routeStatement registers one handler on the mux.
func (g *generator) routeStatement(b *strings.Builder, route *parser.RouteStatement, level int) error {
	g.needsHTTP = true
	savedWriter, savedRequest, savedInRoute := g.routeWriter, g.routeRequest, g.inRoute
	savedLockHeld := g.lockHeld
	g.routeWriter, g.routeRequest, g.inRoute = "_tricksResponse", "_tricksRequest", true
	defer func() {
		g.routeWriter, g.routeRequest, g.inRoute = savedWriter, savedRequest, savedInRoute
		g.lockHeld = savedLockHeld
	}()

	g.line(b, level, fmt.Sprintf("_tricksMux.HandleFunc(%q, func(%s http.ResponseWriter, %s *http.Request) {",
		goPattern(route), g.routeWriter, g.routeRequest))
	bodyLevel := level + 1

	// needs inputs are read and validated first: a missing, empty
	// or wrongly typed input answers 400 and the route (and the
	// before block) never runs.
	for _, need := range route.Needs {
		if err := g.needsInput(b, route, need, bodyLevel); err != nil {
			return err
		}
	}
	if routeUsesBody(route, g.beforeStmt) {
		g.line(b, bodyLevel, "var _tricksBody []byte")
		g.line(b, bodyLevel, "_tricksBodyRead := false")
	}

	lock := g.info.StatementShared[route] ||
		(g.beforeStmt != nil && g.info.StatementShared[g.beforeStmt])
	if lock {
		g.needsSync = true
		g.line(b, bodyLevel, "_tricksMu.Lock()")
		g.line(b, bodyLevel, "defer _tricksMu.Unlock()")
		g.lockHeld = true
	}

	g.pushContext(errContext{kind: ctxRoute})
	if g.beforeStmt != nil {
		// The before block runs in its own braces so its locals
		// cannot collide with the route's; a give, fail or
		// redirect inside it answers the request instead.
		g.line(b, bodyLevel, "{")
		err := g.statements(b, g.beforeStmt.Body, bodyLevel+1)
		g.line(b, bodyLevel, "}")
		if err != nil {
			g.popContext()
			return err
		}
	}
	err := g.statements(b, route.Body, bodyLevel)
	g.popContext()
	if err != nil {
		return err
	}
	if !routeDefinitelyAnswers(route.Body) {
		// The route finished without giving anything.
		g.line(b, bodyLevel, fmt.Sprintf("%s.WriteHeader(http.StatusNoContent)", g.routeWriter))
	}
	g.line(b, level, "})")
	return nil
}

// needsInput generates the read-and-validate lines for one needs
// input, answering 400 without running the route when it is
// missing, empty or the wrong type.
func (g *generator) needsInput(b *strings.Builder, route *parser.RouteStatement, need parser.NeedDecl, level int) error {
	g.useHelper("tricksWebErrorJSON")
	name := goName(need.Name)
	raw := "_tricksNeeds_" + need.Name
	query := fmt.Sprintf("%s.URL.Query().Get(%q)", g.routeRequest, need.Name)
	reject := func(message string) {
		g.line(b, level+1, fmt.Sprintf("tricksWebErrorJSON(%s, 400, %q)", g.routeWriter, message))
		g.line(b, level+1, "return")
		g.line(b, level, "}")
	}
	switch need.TypeName {
	case "text":
		g.line(b, level, fmt.Sprintf("%s := %s", name, query))
		g.line(b, level, fmt.Sprintf("if %s == \"\" {", name))
		reject(need.Name + " is required")
	case "number":
		g.needsStrconv = true
		errVar := g.errTemp()
		g.line(b, level, fmt.Sprintf("%s := %s", raw, query))
		g.line(b, level, fmt.Sprintf("%s, %s := strconv.Atoi(%s)", name, errVar, raw))
		g.line(b, level, fmt.Sprintf("if %s == \"\" || %s != nil {", raw, errVar))
		reject(need.Name + " must be a whole number")
	case "decimal":
		g.useHelper("tricksNeedsDecimal")
		errVar := g.errTemp()
		g.line(b, level, fmt.Sprintf("%s := %s", raw, query))
		g.line(b, level, fmt.Sprintf("%s, %s := tricksNeedsDecimal(%s)", name, errVar, raw))
		g.line(b, level, fmt.Sprintf("if %s == \"\" || %s != nil {", raw, errVar))
		reject(need.Name + " must be a decimal number")
	case "bool":
		g.useHelper("tricksNeedsBool")
		errVar := g.errTemp()
		g.line(b, level, fmt.Sprintf("%s := %s", raw, query))
		g.line(b, level, fmt.Sprintf("%s, %s := tricksNeedsBool(%s)", name, errVar, raw))
		g.line(b, level, fmt.Sprintf("if %s == \"\" || %s != nil {", raw, errVar))
		reject(need.Name + " must be yes or no")
	}
	if !g.info.NeedsUsed[route][need.Name] {
		g.line(b, level, fmt.Sprintf("_ = %s", name))
	}
	return nil
}

// routeUsesBody reports whether the route or before body reads
// the request body, so the handler declares its body cache.
func routeUsesBody(route *parser.RouteStatement, before *parser.BeforeStatement) bool {
	if statementsUseBody(route.Body) {
		return true
	}
	return before != nil && statementsUseBody(before.Body)
}

func statementsUseBody(statements []parser.Statement) bool {
	for _, stmt := range statements {
		if statementUsesBody(stmt) {
			return true
		}
	}
	return false
}

func statementUsesBody(stmt parser.Statement) bool {
	switch st := stmt.(type) {
	case *parser.SayStatement:
		return exprUsesBody(st.Value)
	case *parser.AssignStatement:
		return exprUsesBody(st.Value)
	case *parser.IndexAssignStatement:
		return exprUsesBody(st.Target) || exprUsesBody(st.Value)
	case *parser.FieldAssignStatement:
		return exprUsesBody(st.Target) || exprUsesBody(st.Value)
	case *parser.IfStatement:
		for _, branch := range st.Branches {
			if exprUsesBody(branch.Cond) || statementsUseBody(branch.Body) {
				return true
			}
		}
		return statementsUseBody(st.Else)
	case *parser.CheckStatement:
		if exprUsesBody(st.Subject) {
			return true
		}
		for _, arm := range st.Cases {
			if exprUsesBody(arm.Value) || statementsUseBody(arm.Body) {
				return true
			}
		}
		return statementsUseBody(st.Else)
	case *parser.RepeatStatement:
		return exprUsesBody(st.Count) || statementsUseBody(st.Body)
	case *parser.ForRangeStatement:
		return exprUsesBody(st.From) || exprUsesBody(st.To) || statementsUseBody(st.Body)
	case *parser.ForEachStatement:
		return exprUsesBody(st.Iterable) || statementsUseBody(st.Body)
	case *parser.WhileStatement:
		return exprUsesBody(st.Cond) || statementsUseBody(st.Body)
	case *parser.AddStatement:
		return exprUsesBody(st.Value)
	case *parser.SubtractStatement:
		return exprUsesBody(st.Value)
	case *parser.RemoveStatement:
		return exprUsesBody(st.Value)
	case *parser.GiveStatement:
		return st.Value != nil && exprUsesBody(st.Value)
	case *parser.FailStatement:
		return exprUsesBody(st.Message)
	case *parser.TryStatement:
		return statementsUseBody(st.Body) || statementsUseBody(st.Catch)
	case *parser.ExpectStatement:
		return exprUsesBody(st.Value)
	case *parser.ExprStatement:
		return exprUsesBody(st.Value)
	case *parser.RedirectStatement:
		return exprUsesBody(st.Target)
	case *parser.SendStatement:
		return exprUsesBody(st.Value) || exprUsesBody(st.Channel)
	}
	return false
}

func exprUsesBody(expr parser.Expression) bool {
	switch e := expr.(type) {
	case *parser.WebHelperExpr:
		return e.Kind == "body"
	case *parser.Binary:
		return exprUsesBody(e.Left) || exprUsesBody(e.Right)
	case *parser.Unary:
		return exprUsesBody(e.Value)
	case *parser.IsEmpty:
		return exprUsesBody(e.Value)
	case *parser.ListLiteral:
		for _, item := range e.Items {
			if exprUsesBody(item) {
				return true
			}
		}
	case *parser.MapLiteral:
		for _, pair := range e.Pairs {
			if exprUsesBody(pair.Key) || exprUsesBody(pair.Value) {
				return true
			}
		}
	case *parser.Index:
		return exprUsesBody(e.Base) || exprUsesBody(e.Index)
	case *parser.Property:
		return exprUsesBody(e.Base)
	case *parser.Call:
		for _, arg := range e.Args {
			if exprUsesBody(arg) {
				return true
			}
		}
	case *parser.MethodCall:
		if exprUsesBody(e.Base) {
			return true
		}
		for _, arg := range e.Args {
			if exprUsesBody(arg) {
				return true
			}
		}
	case *parser.GroupConstruct:
		for _, field := range e.Fields {
			if exprUsesBody(field.Value) {
				return true
			}
		}
	case *parser.StringLiteral:
		for _, part := range e.Parts {
			if part.Value != nil && exprUsesBody(part.Value) {
				return true
			}
		}
	case *parser.Ask:
		return exprUsesBody(e.Prompt)
	case *parser.Conversion:
		return exprUsesBody(e.Value)
	case *parser.OrElse:
		return exprUsesBody(e.Value) || exprUsesBody(e.Fallback)
	case *parser.ModulePhrase:
		for _, arg := range e.Args {
			if exprUsesBody(arg) {
				return true
			}
		}
	case *parser.ReceiveExpr:
		return exprUsesBody(e.Channel)
	}
	return false
}

// routeDefinitelyAnswers reports whether every path through the
// route body gives, fails or redirects, so no trailing 204 is
// needed.
func routeDefinitelyAnswers(statements []parser.Statement) bool {
	if len(statements) == 0 {
		return false
	}
	switch st := statements[len(statements)-1].(type) {
	case *parser.GiveStatement, *parser.FailStatement, *parser.RedirectStatement:
		return true
	case *parser.IfStatement:
		if st.Else == nil {
			return false
		}
		for _, branch := range st.Branches {
			if !routeDefinitelyAnswers(branch.Body) {
				return false
			}
		}
		return routeDefinitelyAnswers(st.Else)
	case *parser.CheckStatement:
		if st.Else == nil {
			return false
		}
		for _, arm := range st.Cases {
			if !routeDefinitelyAnswers(arm.Body) {
				return false
			}
		}
		return routeDefinitelyAnswers(st.Else)
	case *parser.TryStatement:
		return routeDefinitelyAnswers(st.Body) && routeDefinitelyAnswers(st.Catch)
	}
	return false
}

// routeGive generates give inside a route: it answers the request
// and returns from the handler (spec 4.1). Text is plain text,
// everything else is json, give json forces json and give html
// sends a page with interpolated values escaped.
func (g *generator) routeGive(b *strings.Builder, s *parser.GiveStatement, level int) error {
	status := s.Status
	if s.Value == nil {
		if status == 0 {
			status = 204
		}
		g.needsHTTP = true
		g.line(b, level, fmt.Sprintf("%s.WriteHeader(%d)", g.routeWriter, status))
		g.line(b, level, "return")
		return nil
	}
	if status == 0 {
		status = 200
	}
	if s.Format == "html" {
		code, prelude, err := g.htmlValue(s.Value)
		if err != nil {
			return err
		}
		g.emitPrelude(b, level, prelude)
		g.useHelper("tricksWebHTML")
		g.line(b, level, fmt.Sprintf("tricksWebHTML(%s, %d, %s)", g.routeWriter, status, code))
		g.line(b, level, "return")
		return nil
	}
	value, err := g.compileExpr(s.Value)
	if err != nil {
		return err
	}
	g.emitPrelude(b, level, value.prelude)
	if s.Format == "json" || g.info.ExprTypes[s.Value].Kind != checker.Text {
		g.useHelper("tricksWebJSON")
		g.line(b, level, fmt.Sprintf("tricksWebJSON(%s, %d, %s)", g.routeWriter, status, value.code))
	} else {
		g.useHelper("tricksWebText")
		g.line(b, level, fmt.Sprintf("tricksWebText(%s, %d, %s)", g.routeWriter, status, value.code))
	}
	g.line(b, level, "return")
	return nil
}

// htmlValue compiles a give html value. The written page is raw
// html, but every interpolated [value] is escaped, so a name like
// <script> can never break out of the page (spec 3.11).
func (g *generator) htmlValue(expr parser.Expression) (string, []string, error) {
	literal, ok := expr.(*parser.StringLiteral)
	if !ok {
		value, err := g.compileExpr(expr)
		if err != nil {
			return "", nil, err
		}
		return value.code, value.prelude, nil
	}
	var prelude []string
	var codes []string
	for _, part := range literal.Parts {
		if part.Value == nil {
			if part.Text != "" {
				codes = append(codes, strconv.Quote(part.Text))
			}
			continue
		}
		value, err := g.compileExpr(part.Value)
		if err != nil {
			return "", nil, err
		}
		prelude = append(prelude, value.prelude...)
		typ := g.info.ExprTypes[part.Value]
		code := value.code
		switch typ.Kind {
		case checker.Text:
		case checker.Time:
			g.useHelper("tricksTimeText")
			code = fmt.Sprintf("tricksTimeText(%s)", code)
		default:
			g.needsFmt = true
			code = fmt.Sprintf("fmt.Sprint(%s)", code)
		}
		g.needsHTML = true
		codes = append(codes, fmt.Sprintf("html.EscapeString(%s)", code))
	}
	if len(codes) == 0 {
		return `""`, prelude, nil
	}
	return strings.Join(codes, " + "), prelude, nil
}

// serveStatement registers a static folder on the mux.
func (g *generator) serveStatement(b *strings.Builder, s *parser.ServeStatement, level int) error {
	folder, err := g.compileExpr(s.Folder)
	if err != nil {
		return err
	}
	at, err := g.compileExpr(s.At)
	if err != nil {
		return err
	}
	g.emitPrelude(b, level, folder.prelude)
	g.emitPrelude(b, level, at.prelude)
	g.needsHTTP = true
	if literal, ok := plainTextLiteral(s.At); ok {
		if literal == "/" {
			g.line(b, level, fmt.Sprintf("_tricksMux.Handle(\"/\", http.FileServer(http.Dir(%s)))", folder.code))
		} else {
			g.line(b, level, fmt.Sprintf("_tricksMux.Handle(%q, http.StripPrefix(%q, http.FileServer(http.Dir(%s))))",
				literal+"/", literal, folder.code))
		}
		return nil
	}
	g.useHelper("tricksServe")
	g.line(b, level, fmt.Sprintf("tricksServe(_tricksMux, %s, %s)", folder.code, at.code))
	return nil
}

func plainTextLiteral(expr parser.Expression) (string, bool) {
	literal, ok := expr.(*parser.StringLiteral)
	if !ok || len(literal.Parts) != 1 || literal.Parts[0].Value != nil {
		return "", false
	}
	return literal.Parts[0].Text, true
}

// startStatement generates start 8080: a friendly startup line,
// then ListenAndServe, with a plain-words failure when the port
// cannot be used.
func (g *generator) startStatement(b *strings.Builder, s *parser.StartStatement, level int) error {
	port, err := g.compileExpr(s.Port)
	if err != nil {
		return err
	}
	g.emitPrelude(b, level, port.prelude)
	g.needsHTTP = true
	g.needsFmt = true
	g.needsOs = true
	portCode := port.code
	if port.sideEffect || !isNumberLiteralCode(portCode) {
		temp := g.temp()
		g.line(b, level, fmt.Sprintf("%s := %s", temp, portCode))
		portCode = temp
	}
	g.line(b, level, fmt.Sprintf("if %s < 1 || %s > 65535 {", portCode, portCode))
	g.line(b, level+1, fmt.Sprintf("fmt.Fprintf(os.Stderr, \"Oops — port %%d is not a real port. Ports run from 1 to 65535.\\nFix: start on a port like 8080.\\n\", %s)", portCode))
	g.line(b, level+1, "os.Exit(1)")
	g.line(b, level, "}")
	g.line(b, level, fmt.Sprintf("fmt.Printf(\"Tricks web server listening on http://localhost:%%d\\n\", %s)", portCode))
	errVar := g.errTemp()
	g.line(b, level, fmt.Sprintf("if %s := http.ListenAndServe(fmt.Sprintf(\":%%d\", %s), _tricksMux); %s != nil {",
		errVar, portCode, errVar))
	g.line(b, level+1, fmt.Sprintf("fmt.Fprintf(os.Stderr, \"Oops — could not start the web server on port %%d: %%v\\nFix: another program may already be using that port. Stop it, or start on a different port, like start 9090.\\n\", %s, %s)",
		portCode, errVar))
	g.line(b, level+1, "os.Exit(1)")
	g.line(b, level, "}")
	return nil
}

// webHelper generates param/query/header/body reads.
func (g *generator) webHelper(e *parser.WebHelperExpr) (compiled, error) {
	if g.inConcurrency() || !g.inRoute {
		return compiled{}, fmt.Errorf("tricks bug: request helper outside a route reached codegen")
	}
	switch e.Kind {
	case "param":
		return compiled{
			code:       fmt.Sprintf("%s.PathValue(%q)", g.routeRequest, e.Name),
			sideEffect: true,
		}, nil
	case "query":
		return compiled{
			code:       fmt.Sprintf("%s.URL.Query().Get(%q)", g.routeRequest, e.Name),
			sideEffect: true,
		}, nil
	case "header":
		return compiled{
			code:       fmt.Sprintf("%s.Header.Get(%q)", g.routeRequest, e.Name),
			sideEffect: true,
		}, nil
	case "body":
		typ := g.info.ExprTypes[e]
		prototype, protoPrelude, err := g.jsonPrototype(typ)
		if err != nil {
			return compiled{}, err
		}
		g.useHelper("tricksBodyAs")
		result, err := g.fallibleValue(compiled{prelude: protoPrelude},
			fmt.Sprintf("tricksBodyAs(%s, &_tricksBody, &_tricksBodyRead, %s)",
				g.routeRequest, prototype))
		if err != nil {
			return compiled{}, err
		}
		result.sideEffect = true
		if typ.Kind == checker.List || typ.Kind == checker.Map {
			// A json null still gives a real empty list or map.
			result.prelude = append(result.prelude,
				fmt.Sprintf("if %s == nil {", result.code),
				fmt.Sprintf("\t%s = %s{}", result.code, typ.GoType()),
				"}")
		}
		return result, nil
	}
	return compiled{}, fmt.Errorf("tricks bug: unknown web helper %q", e.Kind)
}

// Web runtime helpers, added to the shared helper table.
func init() {
	helperCode["tricksWebError"] = `// tricksWebError is a failure with an HTTP status, from
// fail 404 "Not found" in a route or a task a route calls.
type tricksWebError struct {
	Status  int
	Message string
}

func (e *tricksWebError) Error() string {
	return e.Message
}
`
	helperCode["tricksWebJSON"] = `// tricksWebJSON answers a request with a json value. The value is
// encoded before anything is written, so an encoding failure can
// still answer a clean 500 instead of half a reply.
func tricksWebJSON(w http.ResponseWriter, status int, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		tricksWebErrorJSON(w, 500, "could not turn the answer into json")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	fmt.Fprintln(w, string(data))
}
`
	helperCode["tricksWebText"] = `// tricksWebText answers a request with plain text.
func tricksWebText(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprint(w, text)
}
`
	helperCode["tricksWebHTML"] = `// tricksWebHTML answers a request with an html page.
func tricksWebHTML(w http.ResponseWriter, status int, page string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprint(w, page)
}
`
	helperCode["tricksWebErrorJSON"] = `// tricksWebErrorJSON answers a request with a json error:
// {"error": "message"} with the given status.
func tricksWebErrorJSON(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	data, _ := json.Marshal(map[string]any{"error": message})
	fmt.Fprintln(w, string(data))
}
`
	helperCode["tricksWebErrorResponse"] = `// tricksWebErrorResponse answers an unhandled route failure: the
// fail status when there is one, otherwise 500. The server keeps
// running either way.
func tricksWebErrorResponse(w http.ResponseWriter, err error) {
	var webError *tricksWebError
	if errors.As(err, &webError) {
		tricksWebErrorJSON(w, webError.Status, webError.Message)
		return
	}
	tricksWebErrorJSON(w, 500, err.Error())
}
`
	helperCode["tricksBodyAs"] = `// tricksBodyAs reads the request body once (later reads reuse the
// cached bytes) and decodes it as json into the prototype's type.
// A body that is not that json fails with status 400.
func tricksBodyAs[T any](r *http.Request, cache *[]byte, read *bool, prototype T) (T, error) {
	if !*read {
		*read = true
		data, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
		if err != nil {
			return prototype, &tricksWebError{Status: 400, Message: "could not read the request body"}
		}
		*cache = data
	}
	if len(*cache) == 0 {
		return prototype, &tricksWebError{Status: 400, Message: "the request body is empty, so there is no json to read"}
	}
	value := prototype
	if err := json.Unmarshal(*cache, &value); err != nil {
		return prototype, &tricksWebError{Status: 400, Message: fmt.Sprintf("the request body is not the json this route expects: %v", err)}
	}
	return value, nil
}
`
	helperCode["tricksNeedsDecimal"] = `// tricksNeedsDecimal reads a decimal needs input, rejecting the
// NaN and infinity spellings ParseFloat would otherwise accept.
func tricksNeedsDecimal(text string) (float64, error) {
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("not a decimal number")
	}
	return value, nil
}
`
	helperCode["tricksNeedsBool"] = `// tricksNeedsBool reads a yes-no needs input: yes, no, true or
// false, in any capitalisation.
func tricksNeedsBool(text string) (bool, error) {
	switch strings.ToLower(text) {
	case "yes", "true":
		return true, nil
	case "no", "false":
		return false, nil
	default:
		return false, fmt.Errorf("not yes or no")
	}
}
`
	helperCode["tricksServe"] = `// tricksServe registers a static folder at a computed address,
// checking the address the way the checker checks a written one.
func tricksServe(mux *http.ServeMux, folder, at string) {
	if folder == "" || !strings.HasPrefix(at, "/") || strings.ContainsAny(at, " ?#{}[]*\\") ||
		(at != "/" && strings.HasSuffix(at, "/")) {
		fmt.Fprintf(os.Stderr, "Oops — serve folder %q at %q is not a folder and plain address Tricks can serve.\nFix: write it like: serve folder \"public\" at \"/static\"\n", folder, at)
		os.Exit(1)
	}
	if at == "/" {
		mux.Handle("/", http.FileServer(http.Dir(folder)))
		return
	}
	mux.Handle(at+"/", http.StripPrefix(at, http.FileServer(http.Dir(folder))))
}
`
	helperCode["tricksIndexErr"] = `// tricksIndexErr is tricksIndex for try/or else and routes: the
// failure is handed back instead of stopping the program.
func tricksIndexErr(value any, key any) (any, error) {
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Map:
		entry := v.MapIndex(reflect.ValueOf(key))
		if !entry.IsValid() {
			return nil, fmt.Errorf("there is no value for key %v in this map", key)
		}
		return entry.Interface(), nil
	case reflect.Slice:
		position, ok := key.(int)
		if !ok || position < 1 || position > v.Len() {
			return nil, fmt.Errorf("position %v does not exist in this list", key)
		}
		return v.Index(position - 1).Interface(), nil
	default:
		return nil, fmt.Errorf("this value has no entries to read")
	}
}
`
}
