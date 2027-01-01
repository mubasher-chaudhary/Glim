// Phase 5 checking (spec 3.10, 3.11, 4.1, 6.3, 6.4): the web
// Official Library (use web after tiki install web):
// routes with needs inputs, start/serve/before/redirect, request
// helpers, and concurrency — background, together and channels.
//
// Failure rules in the new contexts (spec 3.11): an unhandled
// failure in a route answers status 500 and the server keeps
// running; a bad request body answers 400; fail 404 "msg" answers
// that status, including from a task a route calls. A background
// block reports its own failure and stops, because nothing is
// waiting for it. A together block hands the first branch failure
// to the together statement, which then follows the usual rule:
// try, a task caller, a route's 500, or a write error in main.
//
// Shared state: top-level variables that routes, background or
// together blocks touch are recorded in Info.SharedVars, and the
// statements that must hold the generator's mutex are recorded in
// Info.StatementShared. Keep constants never need the mutex and
// channels are already safe to share, so neither is a shared var.
// Background and together blocks that change shared values also
// produce a warning (spec 6.4): the mutex keeps each block safe,
// but the order blocks run in is still the program's to think
// about, and a channel is often the clearer design.
package checker

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/diag"
	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

// Warning is one non-fatal diagnostic (spec 6.4), in the same
// Where/What/Fix shape as an error. tricks check prints warnings;
// run and build do not stop for them.
type Warning struct {
	File   string
	Line   int
	Column int
	Source string
	What   string
	Fix    string
}

func (w Warning) String() string {
	text := diag.New(w.File, w.Source, w.Line, w.Column, w.What, w.Fix).Error()
	return strings.Replace(text, "Oops — problem", "Warning — problem", 1)
}

func (c *checker) warn(line, column int, what, fix string) {
	c.info.Warnings = append(c.info.Warnings, Warning{
		File: c.file, Line: line, Column: column, Source: c.source,
		What: what, Fix: fix,
	})
}

// containsChannel reports whether a type holds a channel anywhere
// inside it. Such values cannot be turned into json or stored in
// a group field.
func containsChannel(typ Type) bool {
	if typ.Kind == Channel {
		return true
	}
	if typ.Elem != nil && containsChannel(*typ.Elem) {
		return true
	}
	if typ.Key != nil && containsChannel(*typ.Key) {
		return true
	}
	return false
}

// afterStartError reports a statement after start, which blocks
// listening and so would never run.
func (c *checker) afterStartError(stmt parser.Statement) error {
	line, column := parser.StatementPos(stmt)
	switch stmt.(type) {
	case *parser.RouteStatement:
		return c.errorAt(line, column,
			"This route comes after start, so it would never be registered: start begins listening and does not return.",
			"Move every route above the start line, and keep start as the last web line.")
	case *parser.ServeStatement, *parser.BeforeStatement:
		return c.errorAt(line, column,
			"This line comes after start, so it would never run: start begins listening and does not return.",
			"Move it above the start line, with the routes.")
	case *parser.StartStatement:
		return c.errorAt(line, column,
			"The program already has a start line. A web program starts listening exactly once.",
			"Keep one start line, after every route, like: start 8080")
	default:
		return c.errorAt(line, column,
			"This line comes after start, so it would never run: start begins listening and does not return.",
			"Move it above the start line, or into a route or task.")
	}
}

// requireWeb asks for the use web line, exactly like the module
// phrases ask for theirs. web is an Official Library: the use
// line plus one tiki install web per project.
func (c *checker) requireWeb(line, column int, what string) error {
	if c.fileUses[c.file]["web"] {
		return nil
	}
	return c.errorAt(line, column,
		fmt.Sprintf("%s needs the web library, which %s does not use yet.", what, c.file),
		fmt.Sprintf("Add use web at the very top of %s, and install the library once in this project: tiki install web", c.file))
}

// requireTopLevel restricts routes, start, serve and before to the
// top level of the entry file, where they register in order.
func (c *checker) requireTopLevel(line, column int, what, example string) error {
	if c.inMainTop {
		return nil
	}
	return c.errorAt(line, column,
		fmt.Sprintf("%s belongs at the top level of the program, not inside a task, route or block.", what),
		"Move it to the left edge, with the other routes, like: "+example)
}

// checkPhase5Statement checks the Phase 5 statements. It reports
// handled=false for statements the earlier phases own.
func (c *checker) checkPhase5Statement(stmt parser.Statement, s *scope) (bool, error) {
	switch st := stmt.(type) {
	case *parser.RouteStatement:
		return true, c.checkRoute(st, s)
	case *parser.StartStatement:
		return true, c.checkStart(st, s)
	case *parser.ServeStatement:
		return true, c.checkServe(st, s)
	case *parser.BeforeStatement:
		return true, c.checkBefore(st, s)
	case *parser.RedirectStatement:
		return true, c.checkRedirect(st, s)
	case *parser.BackgroundStatement:
		return true, c.checkBackground(st, s)
	case *parser.TogetherStatement:
		return true, c.checkTogether(st, s)
	case *parser.SendStatement:
		return true, c.checkSend(st, s)
	}
	return false, nil
}

// routeParamsOf validates a route path and returns its [param]
// names in order. Paths are plain segments with whole-segment
// [param] values, exactly as spec 4.1 writes them.
func (c *checker) routeParamsOf(st *parser.RouteStatement) ([]string, error) {
	path := st.Path
	bad := func(what, fix string) ([]string, error) {
		return nil, c.errorAt(st.Line, st.Column, what, fix)
	}
	if path == "" || !strings.HasPrefix(path, "/") {
		return bad(
			fmt.Sprintf("The route path %q must start with a slash.", path),
			"Write it like: "+st.Method+" \"/users/[id]\"")
	}
	if strings.ContainsAny(path, " ?#{}*\\") {
		return bad(
			fmt.Sprintf("The route path %q holds a character Tricks paths do not use.", path),
			"Use plain segments and [param] values, like: "+st.Method+" \"/users/[id]\"")
	}
	if path != "/" && strings.HasSuffix(path, "/") {
		return bad(
			fmt.Sprintf("The route path %q ends with a slash, which would match everything under it.", path),
			"Remove the last slash, like: "+st.Method+" \""+strings.TrimSuffix(path, "/")+"\"")
	}
	var params []string
	seen := map[string]bool{}
	if path == "/" {
		return params, nil
	}
	for _, segment := range strings.Split(strings.TrimPrefix(path, "/"), "/") {
		switch {
		case segment == "":
			return bad(
				fmt.Sprintf("The route path %q has an empty segment (two slashes together).", path),
				"Write each segment once, like: "+st.Method+" \"/users/[id]\"")
		case segment == "." || segment == "..":
			return bad(
				fmt.Sprintf("The route path %q cannot hold %q segments.", path, segment),
				"Write the full path from the root, like: "+st.Method+" \"/users/[id]\"")
		case strings.HasPrefix(segment, "[") && strings.HasSuffix(segment, "]") && len(segment) > 2:
			name := segment[1 : len(segment)-1]
			if !validParamName(name) {
				return bad(
					fmt.Sprintf("The path value [%s] is not a name Tricks can read back.", name),
					"Name path values with a small letter first, like [id] or [user_id], and read them with param \"id\".")
			}
			if seen[name] {
				return bad(
					fmt.Sprintf("The route path %q names [%s] twice, so param \"%s\" would be ambiguous.", path, name, name),
					"Give every path value a different name.")
			}
			seen[name] = true
			params = append(params, name)
		case strings.ContainsAny(segment, "[]"):
			return bad(
				fmt.Sprintf("The segment %q mixes text with a [param]. A path value is a whole segment.", segment),
				"Write it like: "+st.Method+" \"/users/[id]\"")
		}
	}
	return params, nil
}

func validParamName(name string) bool {
	for i, r := range name {
		switch {
		case r >= 'a' && r <= 'z' || r == '_':
		case i > 0 && (r >= '0' && r <= '9'):
		default:
			return false
		}
	}
	return name != ""
}

// routeShape is the duplicate key for a route: the method and the
// path with param names erased, because get "/users/[id]" and
// get "/users/[name]" match exactly the same requests.
func routeShape(st *parser.RouteStatement) string {
	segments := strings.Split(st.Path, "/")
	for i, segment := range segments {
		if strings.HasPrefix(segment, "[") {
			segments[i] = "[]"
		}
	}
	return st.Method + " " + strings.Join(segments, "/")
}

func (c *checker) checkRoute(st *parser.RouteStatement, s *scope) error {
	if err := c.requireTopLevel(st.Line, st.Column, "A route", "get \"/\""); err != nil {
		return err
	}
	if err := c.requireWeb(st.Line, st.Column, st.Method+" \""+st.Path+"\""); err != nil {
		return err
	}
	params, err := c.routeParamsOf(st)
	if err != nil {
		return err
	}
	if first, exists := c.routeShapes[routeShape(st)]; exists {
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("There are already two routes for %s %s (the first is on line %d), so a request would not know which one to run.", strings.ToUpper(st.Method), st.Path, first.Line),
			"Keep one route for each method and path. Different methods on the same path, like get and post, are fine.")
	}
	c.routeShapes[routeShape(st)] = st
	c.routeCount++
	if c.firstRoute == nil {
		c.firstRoute = st
	}
	c.info.HasWeb = true

	routeScope := newScope(s)
	used := map[string]bool{}
	c.info.NeedsUsed[st] = used
	seenNeeds := map[string]bool{}
	var needSymbols []*symbol
	for _, need := range st.Needs {
		if isCapitalName(need.Name) {
			return c.errorAt(need.Line, need.Column,
				fmt.Sprintf("needs input names start with a small letter, but %q starts with a capital.", need.Name),
				fmt.Sprintf("Write it like: needs %s", strings.ToLower(need.Name[:1])+need.Name[1:]))
		}
		if seenNeeds[need.Name] {
			return c.errorAt(need.Line, need.Column,
				fmt.Sprintf("This route needs %q twice.", need.Name),
				"List every required input once.")
		}
		seenNeeds[need.Name] = true
		if _, isTask := c.tasks[need.Name]; isTask {
			return c.errorAt(need.Line, need.Column,
				fmt.Sprintf("The needs input %q has the same name as a task, so it could never be read.", need.Name),
				"Rename the input or the task.")
		}
		typ, err := c.typeFromName(need.TypeName, need.Line, need.Column)
		if err != nil {
			return err
		}
		sym := &symbol{
			name: need.Name, typ: typ, exemptUnused: true,
			line: need.Line, column: need.Column,
		}
		routeScope.vars[need.Name] = sym
		routeScope.order = append(routeScope.order, sym)
		needSymbols = append(needSymbols, sym)
	}

	savedRoute, savedBefore, savedParams := c.inRoute, c.inBefore, c.routeParams
	savedTry, savedOrElse, savedLoop := c.tryDepth, c.orElseDepth, c.loopDepth
	c.inRoute, c.inBefore = true, false
	c.routeParams = map[string]bool{}
	for _, param := range params {
		c.routeParams[param] = true
	}
	c.tryDepth, c.orElseDepth, c.loopDepth = 0, 0, 0
	err = c.checkStatements(st.Body, routeScope)
	c.inRoute, c.inBefore, c.routeParams = savedRoute, savedBefore, savedParams
	c.tryDepth, c.orElseDepth, c.loopDepth = savedTry, savedOrElse, savedLoop
	if err != nil {
		return err
	}
	for _, sym := range needSymbols {
		used[sym.name] = sym.read
	}
	return c.checkUnused(routeScope)
}

func (c *checker) checkBefore(st *parser.BeforeStatement, s *scope) error {
	if err := c.requireTopLevel(st.Line, st.Column, "before every request", "before every request"); err != nil {
		return err
	}
	if err := c.requireWeb(st.Line, st.Column, "before every request"); err != nil {
		return err
	}
	if c.beforeSeen {
		return c.errorAt(st.Line, st.Column,
			"The program already has a before every request block.",
			"Keep one before block and put every check that runs before routes inside it.")
	}
	c.beforeSeen = true

	savedRoute, savedBefore, savedParams := c.inRoute, c.inBefore, c.routeParams
	savedTry, savedOrElse, savedLoop := c.tryDepth, c.orElseDepth, c.loopDepth
	c.inRoute, c.inBefore, c.routeParams = true, true, nil
	c.tryDepth, c.orElseDepth, c.loopDepth = 0, 0, 0
	err := c.checkBlock(st.Body, s)
	c.inRoute, c.inBefore, c.routeParams = savedRoute, savedBefore, savedParams
	c.tryDepth, c.orElseDepth, c.loopDepth = savedTry, savedOrElse, savedLoop
	return err
}

func (c *checker) checkStart(st *parser.StartStatement, s *scope) error {
	if err := c.requireTopLevel(st.Line, st.Column, "start", "start 8080"); err != nil {
		return err
	}
	if err := c.requireWeb(st.Line, st.Column, "start"); err != nil {
		return err
	}
	if c.startSeen {
		return c.afterStartError(st)
	}
	port, err := c.checkExpr(st.Port, s)
	if err != nil {
		return err
	}
	if port.typ.Kind == Unknown {
		port.slot.suggest(simple(Number))
	} else if port.typ.Kind != Number {
		return c.errorExpr(st.Port,
			fmt.Sprintf("start needs the port as a whole number, but this is %s.", port.typ),
			"Write it like: start 8080")
	}
	if n, ok := literalNumber(st.Port); ok && (n < 1 || n > 65535) {
		return c.errorExpr(st.Port,
			fmt.Sprintf("Port %s is not a real port. Ports run from 1 to 65535.", formatLiteral(n)),
			"Pick a port like 8080. Ports under 1024 may need admin rights on some systems.")
	}
	c.startSeen = true
	return nil
}

// plainLiteralText returns the text of a plain text literal, for
// the checks that can only run on a written value.
func plainLiteralText(expr parser.Expression) (string, bool) {
	literal, ok := expr.(*parser.StringLiteral)
	if !ok || len(literal.Parts) != 1 || literal.Parts[0].Value != nil {
		return "", false
	}
	return literal.Parts[0].Text, true
}

func (c *checker) checkServe(st *parser.ServeStatement, s *scope) error {
	if err := c.requireTopLevel(st.Line, st.Column, "serve folder", "serve folder \"public\" at \"/static\""); err != nil {
		return err
	}
	if err := c.requireWeb(st.Line, st.Column, "serve folder"); err != nil {
		return err
	}
	for _, part := range []struct {
		expr parser.Expression
		what string
		fix  string
	}{
		{st.Folder, "serve folder needs the folder name as text", "Write it like: serve folder \"public\" at \"/static\""},
		{st.At, "serve folder needs the address to serve at, as text", "Write it like: serve folder \"public\" at \"/static\""},
	} {
		value, err := c.checkExpr(part.expr, s)
		if err != nil {
			return err
		}
		if value.typ.Kind == Unknown {
			value.slot.suggest(simple(Text))
		} else if value.typ.Kind != Text {
			return c.errorExpr(part.expr,
				fmt.Sprintf("%s, but this is %s.", part.what, value.typ), part.fix)
		}
	}
	if folder, ok := plainLiteralText(st.Folder); ok && folder == "" {
		return c.errorExpr(st.Folder,
			"serve folder needs a folder name; this one is empty.",
			"Write it like: serve folder \"public\" at \"/static\"")
	}
	if at, ok := plainLiteralText(st.At); ok {
		switch {
		case !strings.HasPrefix(at, "/") || strings.ContainsAny(at, " ?#{}[]*\\"):
			return c.errorExpr(st.At,
				fmt.Sprintf("The serve address %q must be a plain path starting with a slash.", at),
				"Write it like: serve folder \"public\" at \"/static\"")
		case at != "/" && strings.HasSuffix(at, "/"):
			return c.errorExpr(st.At,
				fmt.Sprintf("The serve address %q ends with a slash.", at),
				"Remove the last slash, like: serve folder \"public\" at \""+strings.TrimSuffix(at, "/")+"\"")
		case c.serveAts[at]:
			return c.errorExpr(st.At,
				fmt.Sprintf("The address %q is already served by another serve folder line.", at),
				"Serve each address once.")
		}
		c.serveAts[at] = true
	}
	c.serveCount++
	c.info.HasWeb = true
	return nil
}

func (c *checker) checkRedirect(st *parser.RedirectStatement, s *scope) error {
	if !c.inRoute || c.inBackground > 0 || c.inTogether > 0 {
		return c.errorAt(st.Line, st.Column,
			"redirect answers a web request, so it only works directly inside a route or before every request block.",
			"Put the redirect in the route itself. A task a route calls can fail with a status instead, like: fail 404 \"Not found\"")
	}
	target, err := c.checkExpr(st.Target, s)
	if err != nil {
		return err
	}
	if target.typ.Kind == Unknown {
		target.slot.suggest(simple(Text))
	} else if target.typ.Kind != Text {
		return c.errorExpr(st.Target,
			fmt.Sprintf("redirect needs the address as text, but this is %s.", target.typ),
			"Write it like: redirect \"/login\"")
	}
	if literal, ok := plainLiteralText(st.Target); ok &&
		!strings.HasPrefix(literal, "/") &&
		!strings.HasPrefix(literal, "http://") && !strings.HasPrefix(literal, "https://") {
		return c.errorExpr(st.Target,
			fmt.Sprintf("The redirect address %q does not start with a slash or http.", literal),
			"Write it like: redirect \"/login\"")
	}
	return nil
}

func (c *checker) checkBackground(st *parser.BackgroundStatement, s *scope) error {
	// Failures inside background are reported where they happen,
	// so the surrounding try and loop do not reach inside.
	savedTry, savedOrElse, savedLoop := c.tryDepth, c.orElseDepth, c.loopDepth
	c.tryDepth, c.orElseDepth, c.loopDepth = 0, 0, 0
	c.inBackground++
	err := c.checkBlock(st.Body, s)
	c.inBackground--
	c.tryDepth, c.orElseDepth, c.loopDepth = savedTry, savedOrElse, savedLoop
	return err
}

func (c *checker) checkTogether(st *parser.TogetherStatement, s *scope) error {
	savedTry, savedOrElse, savedLoop := c.tryDepth, c.orElseDepth, c.loopDepth
	c.tryDepth, c.orElseDepth, c.loopDepth = 0, 0, 0
	c.inTogether++
	var err error
	for _, branch := range st.Body {
		// Each branch is its own scope: a name created in one
		// branch is not visible in another or after together.
		if err = c.checkBlock([]parser.Statement{branch}, s); err != nil {
			break
		}
	}
	c.inTogether--
	c.tryDepth, c.orElseDepth, c.loopDepth = savedTry, savedOrElse, savedLoop
	if err != nil {
		return err
	}
	// The first branch failure becomes the together statement's
	// failure, under the usual rule (spec 3.10, 3.11).
	for _, branch := range st.Body {
		if c.statementCanFail(branch, false) {
			return c.enforceFailureAt(st.Line, st.Column, "This together block")
		}
	}
	return nil
}

func (c *checker) checkSend(st *parser.SendStatement, s *scope) error {
	value, err := c.checkExpr(st.Value, s)
	if err != nil {
		return err
	}
	channel, err := c.checkExpr(st.Channel, s)
	if err != nil {
		return err
	}
	if channel.typ.Kind == Unknown {
		elem := value.typ
		if elem.Kind == Unknown {
			elem = simple(Text)
		}
		channel.slot.suggest(Type{Kind: Channel, Elem: &elem})
		return nil
	}
	if channel.typ.Kind != Channel {
		return c.errorExpr(st.Channel,
			fmt.Sprintf("send needs a channel to send into, but this is %s.", channel.typ),
			"Make one first, like: inbox = channel of text, then send \"ready\" to inbox. To post to a web address use send value to url \"https://...\" with use http.")
	}
	if !assignable(*channel.typ.Elem, value) {
		return c.errorExpr(st.Value,
			fmt.Sprintf("This channel carries %s values, but this value is %s.", channel.typ.Elem, value.typ),
			fmt.Sprintf("Send a %s value to match the channel.", channel.typ.Elem))
	}
	if value.slot != nil {
		value.slot.suggest(*channel.typ.Elem)
	}
	return nil
}

// checkRouteGive checks give inside a route or before block, where
// it answers the request (spec 4.1). It reports handled=false for
// a task give, which checkGive owns.
func (c *checker) checkRouteGive(st *parser.GiveStatement, s *scope) (bool, error) {
	if c.inBackground > 0 || c.inTogether > 0 {
		return true, c.errorAt(st.Line, st.Column,
			"give cannot run inside a background or together block, because that work finishes on its own time, not when the caller does.",
			"Send the value back through a channel instead, or give it from the route or task directly.")
	}
	if !c.inRoute {
		if st.Format != "" || st.Status != 0 {
			return true, c.errorAt(st.Line, st.Column,
				"give json, give html and give with a status answer a web request, so they only work inside a route.",
				"Inside a task, give the plain value and let the route decide how to answer.")
		}
		return false, nil
	}
	if st.Status != 0 && (st.Status < 200 || st.Status > 599) {
		return true, c.errorAt(st.Line, st.Column,
			fmt.Sprintf("status %d is not an HTTP answer status. Answer statuses run from 200 to 599.", st.Status),
			"Write it like: give item, status 201. To answer with an error, use fail, like: fail 404 \"Not found\"")
	}
	if st.Value == nil {
		return true, nil // bare give: no content, or the written status
	}
	value, err := c.checkExpr(st.Value, s)
	if err != nil {
		return true, err
	}
	if value.typ.Kind == Nothing {
		return true, c.errorExpr(st.Value,
			"A route cannot give nothing.",
			"Give a real value, or use a bare give to answer with no content.")
	}
	if containsChannel(value.typ) {
		return true, c.errorExpr(st.Value,
			fmt.Sprintf("A route cannot give %s, because a channel is not data a browser can read.", value.typ),
			"Receive a value from the channel first, then give that.")
	}
	if st.Format == "html" && value.typ.Kind != Text && value.typ.Kind != Unknown {
		return true, c.errorExpr(st.Value,
			fmt.Sprintf("give html needs the page as text, but this is %s.", value.typ),
			"Write it like: give html \"<h1>Hi [name]</h1>\"")
	}
	return true, nil
}

// checkPhase5Expr checks channel of, receive from and the request
// helpers.
func (c *checker) checkPhase5Expr(expr parser.Expression, s *scope) (exprResult, error) {
	switch e := expr.(type) {
	case *parser.ChannelExpr:
		elem, err := c.resolveTypeRef(e.Elem)
		if err != nil {
			return exprResult{}, err
		}
		return c.record(e, exprResult{typ: Type{Kind: Channel, Elem: &elem}}), nil
	case *parser.ReceiveExpr:
		channel, err := c.checkExpr(e.Channel, s)
		if err != nil {
			return exprResult{}, err
		}
		if channel.typ.Kind == Unknown {
			elem := simple(Text)
			channel.slot.suggest(Type{Kind: Channel, Elem: &elem})
			return c.record(e, exprResult{typ: simple(Text)}), nil
		}
		if channel.typ.Kind != Channel {
			return exprResult{}, c.errorExpr(e.Channel,
				fmt.Sprintf("receive from needs a channel, but this is %s.", channel.typ),
				"Make one first, like: inbox = channel of text, then message = receive from inbox")
		}
		return c.record(e, exprResult{typ: *channel.typ.Elem}), nil
	case *parser.WebHelperExpr:
		return c.checkWebHelper(e, s)
	}
	return exprResult{}, fmt.Errorf("tricks bug: unknown phase 5 expression %T", expr)
}

func (c *checker) checkWebHelper(e *parser.WebHelperExpr, s *scope) (exprResult, error) {
	what := map[string]string{
		"param":  "param \"" + e.Name + "\"",
		"query":  "query \"" + e.Name + "\"",
		"header": "header \"" + e.Name + "\"",
		"body":   "body as ...",
	}[e.Kind]
	if !c.inRoute || c.inBackground > 0 || c.inTogether > 0 {
		return exprResult{}, c.errorAt(e.Line, e.Column,
			fmt.Sprintf("%s reads the current request, so it only works directly inside a route or before every request block.", what),
			"Read it in the route and pass the value to a task or background block as a variable.")
	}
	switch e.Kind {
	case "param":
		if c.inBefore {
			return exprResult{}, c.errorAt(e.Line, e.Column,
				"param reads a [value] from the route path, but before every request runs for routes with different paths.",
				"Read param inside each route, or use query or header here.")
		}
		if !c.routeParams[e.Name] {
			var names []string
			for name := range c.routeParams {
				names = append(names, "["+name+"]")
			}
			sort.Strings(names)
			fix := "This route path has no [param] values. Read the query string with query \"name\" instead."
			if len(names) > 0 {
				fix = fmt.Sprintf("This route's path values are %s. Check the spelling.", strings.Join(names, ", "))
			}
			return exprResult{}, c.errorAt(e.Line, e.Column,
				fmt.Sprintf("This route has no [%s] in its path, so param \"%s\" would always be empty.", e.Name, e.Name), fix)
		}
		return c.record(e, exprResult{typ: simple(Text)}), nil
	case "query", "header":
		return c.record(e, exprResult{typ: simple(Text)}), nil
	case "body":
		if e.BodyType.Name == "map" {
			typ := mapOf(simple(Text), simple(Any))
			if err := c.enforceFailure(e, "Reading the request body"); err != nil {
				return exprResult{}, err
			}
			return c.record(e, exprResult{typ: typ}), nil
		}
		typ, err := c.resolveTypeRef(e.BodyType)
		if err != nil {
			return exprResult{}, err
		}
		if containsChannel(typ) {
			return exprResult{}, c.errorAt(e.Line, e.Column,
				"The request body cannot be read as a channel, because json holds data, not channels.",
				"Read it as a group, a list, a map or a plain value, like: body as User")
		}
		// A bad body answers 400 without running the rest of the
		// route (spec 3.11); in a route that handling is built
		// in, and or else can still supply a fallback.
		if err := c.enforceFailure(e, "Reading the request body"); err != nil {
			return exprResult{}, err
		}
		return c.record(e, exprResult{typ: typ}), nil
	}
	return exprResult{}, fmt.Errorf("tricks bug: unknown web helper %q", e.Kind)
}
