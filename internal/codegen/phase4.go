// Phase 4 code generation: tasks, groups, methods, failures,
// try/catch, or else, ask, conversions and expect.
//
// Expressions compile to a value plus prelude lines that must run
// before the statement using the value. That is how a fallible
// call can sit inside say, an assignment, a condition or a give:
// its error is checked in the prelude, in the current failure
// context — jump to the catch block inside try, return the error
// inside a task that can fail, fall back inside or else, or stop
// with a friendly message in main for runtime failures such as a
// missing map key (the checker already requires the first three
// for calls and conversions that can fail).
package codegen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/checker"
	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

// compiled is one generated expression: Go code for its value, the
// lines that must run first, and whether evaluating it can change
// anything (a call, ask, ...) so ordering can be preserved.
type compiled struct {
	code       string
	prelude    []string
	sideEffect bool
}

// errKind is where a failure goes in the current context.
type errKind int

const (
	ctxMain       errKind = iota // stop with a friendly message
	ctxTask                      // return the error to the caller
	ctxTry                       // jump to the catch block
	ctxCapture                   // return the error from an or-else closure
	ctxRoute                     // answer the request with a JSON error
	ctxBackground                // report the failure and stop that work
	ctxTogether                  // return the failure from a together branch
	ctxTUIHandler                // report the failure and stop that handler/getter
)

type errContext struct {
	kind       errKind
	catchLabel string
	problemVar string
	returnType *checker.Type // ctxCapture: the closure's value type
	returnCode string        // ctxTUIHandler getter: value to return on failure
	sig        *checker.TaskSig
}

func (g *generator) pushContext(ctx errContext) { g.ctxStack = append(g.ctxStack, ctx) }
func (g *generator) popContext()                { g.ctxStack = g.ctxStack[:len(g.ctxStack)-1] }

func (g *generator) context() errContext {
	if len(g.ctxStack) == 0 {
		return errContext{kind: ctxMain}
	}
	return g.ctxStack[len(g.ctxStack)-1]
}

// failurePropagates reports whether a runtime failure here (a
// missing map key, a list position past the end) is handed to a
// handler — try, or else, a route's error response, or a task
// that can fail — instead of stopping the program in plain words.
func (g *generator) failurePropagates() bool {
	ctx := g.context()
	switch ctx.kind {
	case ctxTry, ctxCapture, ctxRoute, ctxBackground, ctxTogether, ctxTUIHandler:
		return true
	case ctxTask:
		return ctx.sig != nil && ctx.sig.CanFail
	}
	return false
}

func (g *generator) temp() string {
	g.tempCount++
	return fmt.Sprintf("_tricksValue%d", g.tempCount)
}

func (g *generator) errTemp() string {
	g.tempCount++
	return fmt.Sprintf("_tricksErr%d", g.tempCount)
}

// zeroCode is the Go zero value for a Tricks type, used when a task
// or closure returns a failure instead of a value.
func (g *generator) zeroCode(typ checker.Type) string {
	switch typ.Kind {
	case checker.Number, checker.Decimal:
		return "0"
	case checker.Text:
		return `""`
	case checker.Bool:
		return "false"
	case checker.Group:
		return typ.Name + "{}"
	case checker.Time:
		g.needsTime = true
		return "time.Time{}"
	default:
		return "nil"
	}
}

// noteType records the imports a type needs wherever it appears
// in generated code (a time value needs the time package).
func (g *generator) noteType(typ checker.Type) {
	if typ.Kind == checker.Time {
		g.needsTime = true
	}
	if typ.Elem != nil {
		g.noteType(*typ.Elem)
	}
	if typ.Key != nil {
		g.noteType(*typ.Key)
	}
}

// noteInfoTypes scans everything the checker resolved, so a type
// that only appears in a signature or a field still imports what
// it needs.
func (g *generator) noteInfoTypes() {
	for _, typ := range g.info.ExprTypes {
		g.noteType(typ)
	}
	for _, typ := range g.info.AssignTypes {
		g.noteType(typ)
	}
	for _, typ := range g.info.GlobalTypes {
		g.noteType(typ)
	}
	for _, group := range g.info.Groups {
		for _, field := range group.Fields {
			g.noteType(field.Type)
		}
	}
	noteSig := func(sig *checker.TaskSig) {
		for _, input := range sig.Inputs {
			g.noteType(input.Type)
		}
		if sig.ReturnType != nil {
			g.noteType(*sig.ReturnType)
		}
	}
	for _, sig := range g.info.Tasks {
		noteSig(sig)
	}
	for _, methods := range g.info.Methods {
		for _, sig := range methods {
			noteSig(sig)
		}
	}
}

// errorCheck builds the lines that handle errVar holding a
// failure. mustHandle failures (calls, conversions) propagate out
// of a task; runtime failures (a missing map key, dividing by a
// value that turns out zero) stop with a friendly message unless
// try or or else is handling them.
func (g *generator) errorCheck(errVar string, mustHandle bool) []string {
	_ = mustHandle
	ctx := g.context()
	switch ctx.kind {
	case ctxTUIHandler:
		// A runtime failure inside a handler or getter stops
		// that one piece of work. The message goes to stderr
		// (the screen redraws over it) rather than exiting,
		// which would leave the terminal in the screen's
		// alternate display. Failures the checker can see
		// must already be handled with try or or else.
		g.needsFmt = true
		g.needsOs = true
		returnLine := "\treturn"
		if ctx.returnCode != "" {
			returnLine = "\treturn " + ctx.returnCode
		}
		return []string{
			fmt.Sprintf("if %s != nil {", errVar),
			fmt.Sprintf("\tfmt.Fprintf(os.Stderr, \"Oops — %%s\\n\", %s)", errVar),
			returnLine,
			"}",
		}
	case ctxBackground:
		g.needsFmt = true
		g.needsOs = true
		return []string{
			fmt.Sprintf("if %s != nil {", errVar),
			fmt.Sprintf("\tfmt.Fprintf(os.Stderr, \"Oops — background work stopped: %%s\\n\", %s)", errVar),
			"\treturn",
			"}",
		}
	case ctxTogether:
		return []string{
			fmt.Sprintf("if %s != nil {", errVar),
			fmt.Sprintf("\treturn %s", errVar),
			"}",
		}
	case ctxRoute:
		g.useWeb()
		return []string{
			fmt.Sprintf("if %s != nil {", errVar),
			fmt.Sprintf("\tweb.ErrorResponse(%s, %s)", g.routeWriter, errVar),
			"\treturn",
			"}",
		}
	case ctxTry:
		return []string{
			fmt.Sprintf("if %s != nil {", errVar),
			fmt.Sprintf("\t%s = %s.Error()", ctx.problemVar, errVar),
			fmt.Sprintf("\tgoto %s", ctx.catchLabel),
			"}",
		}
	case ctxCapture:
		return []string{
			fmt.Sprintf("if %s != nil {", errVar),
			fmt.Sprintf("\treturn %s, %s", g.zeroCode(*ctx.returnType), errVar),
			"}",
		}
	case ctxTask:
		// A task that can fail hands runtime failures to its
		// caller too; one that cannot fail stops in plain words,
		// since the checker never asked callers to handle it.
		if ctx.sig != nil && ctx.sig.CanFail {
			if ctx.sig.ReturnType != nil {
				return []string{
					fmt.Sprintf("if %s != nil {", errVar),
					fmt.Sprintf("\treturn %s, %s", g.zeroCode(*ctx.sig.ReturnType), errVar),
					"}",
				}
			}
			return []string{
				fmt.Sprintf("if %s != nil {", errVar),
				fmt.Sprintf("\treturn %s", errVar),
				"}",
			}
		}
	}
	g.needsFmt = true
	g.needsOs = true
	return []string{
		fmt.Sprintf("if %s != nil {", errVar),
		fmt.Sprintf("\tfmt.Fprintf(os.Stderr, \"Oops — %%s\\n\", %s)", errVar),
		"\tos.Exit(1)",
		"}",
	}
}

// declarations generates groups, hoisted top-level variables, and
// task/method functions, in source order where it matters for
// reading (Go itself does not care).
func (g *generator) declarations(b *strings.Builder, program *parser.Program) error {
	// Groups first, so structs read before the tasks using them.
	for _, stmt := range program.Statements {
		decl, ok := stmt.(*parser.GroupDecl)
		if !ok {
			continue
		}
		group := g.info.Groups[decl.Name]
		if group == nil {
			return fmt.Errorf("tricks bug: group %s missing from checker info", decl.Name)
		}
		g.line(b, 0, fmt.Sprintf("type %s struct {", group.Name))
		for _, field := range group.Fields {
			g.line(b, 1, fmt.Sprintf("%s %s `json:%q`", field.Name, field.Type.GoType(), jsonTag(field.Name)))
		}
		g.line(b, 0, "}")
		b.WriteString("\n")
	}
	if g.info.NeedsMutex {
		g.needsSync = true
		g.line(b, 0, "// _tricksMu guards the top-level values that requests,")
		g.line(b, 0, "// background work and together blocks share.")
		g.line(b, 0, "var _tricksMu sync.Mutex")
		b.WriteString("\n")
	}
	// Top-level variables a task reaches are lifted to package
	// level; main still assigns them in order.
	for _, stmt := range program.Statements {
		assign, ok := stmt.(*parser.AssignStatement)
		if !ok || !g.info.HoistedGlobals[assign.Name] || !g.info.Declares[assign] {
			continue
		}
		if g.info.KeepConst[assign] {
			value, err := g.compileExpr(assign.Value)
			if err != nil {
				return err
			}
			g.line(b, 0, fmt.Sprintf("const %s = %s", goName(assign.Name), value.code))
		} else {
			typ := g.info.GlobalTypes[assign.Name]
			g.line(b, 0, fmt.Sprintf("var %s %s", goName(assign.Name), typ.GoType()))
		}
		b.WriteString("\n")
	}
	for _, stmt := range program.Statements {
		decl, ok := stmt.(*parser.TaskDecl)
		if !ok {
			continue
		}
		if err := g.taskFunc(b, decl); err != nil {
			return err
		}
		b.WriteString("\n")
	}
	return nil
}

// jsonTag turns a field name into its JSON name: Id -> id,
// IsAdmin -> is_admin, HTTPCode -> http_code.
func jsonTag(field string) string {
	var out []rune
	runes := []rune(field)
	for i, r := range runes {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				prev := runes[i-1]
				nextLower := i+1 < len(runes) && runes[i+1] >= 'a' && runes[i+1] <= 'z'
				if (prev >= 'a' && prev <= 'z') || (prev >= '0' && prev <= '9') ||
					(prev >= 'A' && prev <= 'Z' && nextLower) {
					out = append(out, '_')
				}
			}
			out = append(out, r-'A'+'a')
		} else {
			out = append(out, r)
		}
	}
	return string(out)
}

// taskFunc generates one task or method function.
func (g *generator) taskFunc(b *strings.Builder, decl *parser.TaskDecl) error {
	var sig *checker.TaskSig
	if decl.Group != "" {
		sig = g.info.Methods[decl.Group][decl.Name]
	} else {
		sig = g.info.Tasks[decl.Name]
	}
	if sig == nil {
		return fmt.Errorf("tricks bug: signature for %s missing from checker info", decl.Name)
	}
	if decl.Native {
		return g.nativeTaskFunc(b, decl, sig)
	}
	inputs := make([]string, len(sig.Inputs))
	for i, input := range sig.Inputs {
		inputs[i] = fmt.Sprintf("%s %s", goName(input.Name), input.Type.GoType())
	}
	returns := ""
	switch {
	case sig.ReturnType != nil && sig.CanFail:
		returns = fmt.Sprintf(" (%s, error)", sig.ReturnType.GoType())
	case sig.ReturnType != nil:
		returns = " " + sig.ReturnType.GoType()
	case sig.CanFail:
		returns = " error"
	}
	receiver := ""
	savedReceiver, savedGroup, savedSig := g.receiverName, g.receiverGroup, g.currentSig
	if decl.Group != "" {
		g.receiverGroup = decl.Group
		g.receiverName = receiverName(decl)
		pointer := ""
		if g.mutates[decl.Group+"."+decl.Name] {
			pointer = "*"
		}
		receiver = fmt.Sprintf("(%s %s%s) ", g.receiverName, pointer, decl.Group)
	}
	g.currentSig = sig
	g.line(b, 0, fmt.Sprintf("func %s%s(%s)%s {", receiver, goName(decl.Name), strings.Join(inputs, ", "), returns))
	g.pushContext(errContext{kind: ctxTask, sig: sig})
	err := g.statements(b, decl.Body, 1)
	g.popContext()
	if err != nil {
		return err
	}
	// Go needs a return at the end even when every Tricks path
	// gives: try/catch and check shapes are not always obvious
	// to Go's own flow check.
	if sig.ReturnType != nil && !bodyDefinitelyReturns(decl.Body) {
		if sig.CanFail {
			g.line(b, 1, fmt.Sprintf("return %s, nil", g.zeroCode(*sig.ReturnType)))
		} else {
			g.line(b, 1, fmt.Sprintf("return %s", g.zeroCode(*sig.ReturnType)))
		}
	}
	if sig.ReturnType == nil && sig.CanFail && !bodyDefinitelyReturns(decl.Body) {
		g.line(b, 1, "return nil")
	}
	g.line(b, 0, "}")
	g.receiverName, g.receiverGroup, g.currentSig = savedReceiver, savedGroup, savedSig
	return nil
}

// bodyDefinitelyReturns reports whether Go's flow check can see
// that every path returns: a last give/fail, or if/check with an
// else where every arm does.
func bodyDefinitelyReturns(statements []parser.Statement) bool {
	if len(statements) == 0 {
		return false
	}
	switch st := statements[len(statements)-1].(type) {
	case *parser.GiveStatement, *parser.FailStatement:
		return true
	case *parser.IfStatement:
		if st.Else == nil {
			return false
		}
		for _, branch := range st.Branches {
			if !bodyDefinitelyReturns(branch.Body) {
				return false
			}
		}
		return bodyDefinitelyReturns(st.Else)
	case *parser.CheckStatement:
		if st.Else == nil {
			return false
		}
		for _, arm := range st.Cases {
			if !bodyDefinitelyReturns(arm.Body) {
				return false
			}
		}
		return bodyDefinitelyReturns(st.Else)
	}
	return false
}

// receiverName picks a readable receiver name that cannot shadow
// an input or a variable the method uses: user for User, else
// self, else receiver.
func receiverName(decl *parser.TaskDecl) string {
	candidate := strings.ToLower(decl.Group[:1]) + decl.Group[1:]
	used := map[string]bool{}
	for _, input := range decl.Inputs {
		used[input.Name] = true
	}
	collectUsedNames(decl.Body, used)
	for _, name := range []string{candidate, "self", "receiver", "_receiver"} {
		if !used[name] {
			return name
		}
	}
	return "_receiver"
}

func collectUsedNames(statements []parser.Statement, used map[string]bool) {
	for _, stmt := range statements {
		switch st := stmt.(type) {
		case *parser.AssignStatement:
			used[st.Name] = true
			collectExprNames(st.Value, used)
		case *parser.SayStatement:
			collectExprNames(st.Value, used)
		case *parser.IfStatement:
			for _, branch := range st.Branches {
				collectExprNames(branch.Cond, used)
				collectUsedNames(branch.Body, used)
			}
			collectUsedNames(st.Else, used)
		case *parser.CheckStatement:
			collectExprNames(st.Subject, used)
			for _, arm := range st.Cases {
				collectExprNames(arm.Value, used)
				collectUsedNames(arm.Body, used)
			}
			collectUsedNames(st.Else, used)
		case *parser.RepeatStatement:
			collectExprNames(st.Count, used)
			collectUsedNames(st.Body, used)
		case *parser.ForRangeStatement:
			used[st.Name] = true
			collectUsedNames(st.Body, used)
		case *parser.ForEachStatement:
			used[st.Name] = true
			used[st.SecondName] = true
			collectUsedNames(st.Body, used)
		case *parser.WhileStatement:
			collectExprNames(st.Cond, used)
			collectUsedNames(st.Body, used)
		case *parser.TryStatement:
			used[st.CatchName] = true
			collectUsedNames(st.Body, used)
			collectUsedNames(st.Catch, used)
		case *parser.GiveStatement:
			if st.Value != nil {
				collectExprNames(st.Value, used)
			}
		case *parser.ExprStatement:
			collectExprNames(st.Value, used)
		case *parser.FieldAssignStatement:
			collectExprNames(st.Target, used)
			collectExprNames(st.Value, used)
		case *parser.IndexAssignStatement:
			collectExprNames(st.Target, used)
			collectExprNames(st.Value, used)
		case *parser.AddStatement:
			used[st.Target] = true
			collectExprNames(st.Value, used)
		case *parser.SubtractStatement:
			used[st.Target] = true
			collectExprNames(st.Value, used)
		case *parser.RemoveStatement:
			used[st.Target] = true
			collectExprNames(st.Value, used)
		case *parser.FailStatement:
			collectExprNames(st.Message, used)
		case *parser.ExpectStatement:
			collectExprNames(st.Value, used)
		case *parser.BackgroundStatement:
			collectUsedNames(st.Body, used)
		case *parser.TogetherStatement:
			collectUsedNames(st.Body, used)
		case *parser.SendStatement:
			collectExprNames(st.Value, used)
			collectExprNames(st.Channel, used)
		case *parser.RedirectStatement:
			collectExprNames(st.Target, used)
		case *parser.RouteStatement:
			collectUsedNames(st.Body, used)
		case *parser.BeforeStatement:
			collectUsedNames(st.Body, used)
		}
	}
}

func collectExprNames(expr parser.Expression, used map[string]bool) {
	switch e := expr.(type) {
	case *parser.Variable:
		used[e.Name] = true
	case *parser.Binary:
		collectExprNames(e.Left, used)
		collectExprNames(e.Right, used)
	case *parser.Unary:
		collectExprNames(e.Value, used)
	case *parser.IsEmpty:
		collectExprNames(e.Value, used)
	case *parser.Index:
		collectExprNames(e.Base, used)
		collectExprNames(e.Index, used)
	case *parser.Property:
		collectExprNames(e.Base, used)
	case *parser.Call:
		for _, arg := range e.Args {
			collectExprNames(arg, used)
		}
	case *parser.MethodCall:
		collectExprNames(e.Base, used)
		for _, arg := range e.Args {
			collectExprNames(arg, used)
		}
	case *parser.GroupConstruct:
		for _, field := range e.Fields {
			collectExprNames(field.Value, used)
		}
	case *parser.ListLiteral:
		for _, item := range e.Items {
			collectExprNames(item, used)
		}
	case *parser.MapLiteral:
		for _, pair := range e.Pairs {
			collectExprNames(pair.Key, used)
			collectExprNames(pair.Value, used)
		}
	case *parser.StringLiteral:
		for _, part := range e.Parts {
			if part.Value != nil {
				collectExprNames(part.Value, used)
			}
		}
	case *parser.Ask:
		collectExprNames(e.Prompt, used)
	case *parser.Conversion:
		collectExprNames(e.Value, used)
	case *parser.OrElse:
		collectExprNames(e.Value, used)
		collectExprNames(e.Fallback, used)
	case *parser.ModulePhrase:
		for _, arg := range e.Args {
			collectExprNames(arg, used)
		}
	case *parser.ReceiveExpr:
		collectExprNames(e.Channel, used)
	}
}

// computeMutates works out which methods change their receiver, so
// they get a pointer receiver. Calling a mutating method on self
// (or bare) counts too, hence the fixpoint.
func (g *generator) computeMutates(program *parser.Program) {
	var methods []*parser.TaskDecl
	for _, stmt := range program.Statements {
		if decl, ok := stmt.(*parser.TaskDecl); ok && decl.Group != "" {
			methods = append(methods, decl)
		}
	}
	for changed := true; changed; {
		changed = false
		for _, decl := range methods {
			key := decl.Group + "." + decl.Name
			if !g.mutates[key] && g.methodMutates(decl, decl.Body) {
				g.mutates[key] = true
				changed = true
			}
		}
	}
}

func (g *generator) methodMutates(decl *parser.TaskDecl, statements []parser.Statement) bool {
	for _, stmt := range statements {
		switch st := stmt.(type) {
		case *parser.AssignStatement:
			if _, isField := g.info.AssignFields[st]; isField {
				return true
			}
		case *parser.FieldAssignStatement:
			if root := rootVariable(st.Target); root != nil && root.Name == "self" {
				return true
			}
		case *parser.IndexAssignStatement:
			if root := rootVariable(st.Target); root != nil &&
				(root.Name == "self" || isCapitalName(root.Name)) {
				return true
			}
		case *parser.AddStatement:
			if isCapitalName(st.Target) {
				return true
			}
		case *parser.SubtractStatement:
			if isCapitalName(st.Target) {
				return true
			}
		case *parser.RemoveStatement:
			if isCapitalName(st.Target) {
				return true
			}
		case *parser.IfStatement:
			for _, branch := range st.Branches {
				if g.methodMutates(decl, branch.Body) {
					return true
				}
			}
			if g.methodMutates(decl, st.Else) {
				return true
			}
		case *parser.CheckStatement:
			for _, arm := range st.Cases {
				if g.methodMutates(decl, arm.Body) {
					return true
				}
			}
			if g.methodMutates(decl, st.Else) {
				return true
			}
		case *parser.RepeatStatement:
			if g.methodMutates(decl, st.Body) {
				return true
			}
		case *parser.ForRangeStatement:
			if g.methodMutates(decl, st.Body) {
				return true
			}
		case *parser.ForEachStatement:
			if g.methodMutates(decl, st.Body) {
				return true
			}
		case *parser.WhileStatement:
			if g.methodMutates(decl, st.Body) {
				return true
			}
		case *parser.TryStatement:
			if g.methodMutates(decl, st.Body) || g.methodMutates(decl, st.Catch) {
				return true
			}
		case *parser.BackgroundStatement:
			if g.methodMutates(decl, st.Body) {
				return true
			}
		case *parser.TogetherStatement:
			if g.methodMutates(decl, st.Body) {
				return true
			}
		case *parser.ExprStatement:
			if g.exprMutatesSelf(decl, st.Value) {
				return true
			}
		case *parser.SayStatement:
			if g.exprMutatesSelf(decl, st.Value) {
				return true
			}
		case *parser.GiveStatement:
			if st.Value != nil && g.exprMutatesSelf(decl, st.Value) {
				return true
			}
		}
	}
	return false
}

// exprMutatesSelf reports whether an expression calls a mutating
// method on self or bare.
func (g *generator) exprMutatesSelf(decl *parser.TaskDecl, expr parser.Expression) bool {
	switch e := expr.(type) {
	case *parser.Call:
		if sig := g.info.CallSigs[e]; sig != nil && sig.Group == decl.Group &&
			g.mutates[sig.Group+"."+sig.Name] {
			return true
		}
		for _, arg := range e.Args {
			if g.exprMutatesSelf(decl, arg) {
				return true
			}
		}
	case *parser.MethodCall:
		if root := rootVariable(e.Base); root != nil && root.Name == "self" &&
			g.mutates[decl.Group+"."+e.Name] {
			return true
		}
		if g.exprMutatesSelf(decl, e.Base) {
			return true
		}
		for _, arg := range e.Args {
			if g.exprMutatesSelf(decl, arg) {
				return true
			}
		}
	case *parser.Property:
		if root := rootVariable(e.Base); root != nil && root.Name == "self" &&
			g.mutates[decl.Group+"."+e.Name] {
			return true
		}
		return g.exprMutatesSelf(decl, e.Base)
	case *parser.Binary:
		return g.exprMutatesSelf(decl, e.Left) || g.exprMutatesSelf(decl, e.Right)
	case *parser.Unary:
		return g.exprMutatesSelf(decl, e.Value)
	case *parser.OrElse:
		return g.exprMutatesSelf(decl, e.Value) || g.exprMutatesSelf(decl, e.Fallback)
	case *parser.Conversion:
		return g.exprMutatesSelf(decl, e.Value)
	case *parser.Index:
		return g.exprMutatesSelf(decl, e.Base) || g.exprMutatesSelf(decl, e.Index)
	case *parser.GroupConstruct:
		for _, field := range e.Fields {
			if g.exprMutatesSelf(decl, field.Value) {
				return true
			}
		}
	case *parser.ListLiteral:
		for _, item := range e.Items {
			if g.exprMutatesSelf(decl, item) {
				return true
			}
		}
	case *parser.StringLiteral:
		for _, part := range e.Parts {
			if part.Value != nil && g.exprMutatesSelf(decl, part.Value) {
				return true
			}
		}
	}
	return false
}

func rootVariable(expr parser.Expression) *parser.Variable {
	switch e := expr.(type) {
	case *parser.Variable:
		return e
	case *parser.Property:
		return rootVariable(e.Base)
	case *parser.Index:
		return rootVariable(e.Base)
	case *parser.MethodCall:
		return rootVariable(e.Base)
	}
	return nil
}

// phase4Statement handles the Phase 4 statement forms. It reports
// false for Phase 3 statements, which statement() generates.
func (g *generator) phase4Statement(b *strings.Builder, stmt parser.Statement, level int) (bool, error) {
	switch s := stmt.(type) {
	case *parser.UseStatement, *parser.GroupDecl, *parser.TaskDecl:
		// Declarations: generated at package level, or (use)
		// checked and remembered for the module steps.
		return true, nil

	case *parser.GiveStatement:
		if g.inConcurrency() {
			return true, fmt.Errorf("tricks bug: give inside background/together reached codegen")
		}
		if g.inRoute {
			return true, g.routeGive(b, s, level)
		}
		if g.currentSig == nil {
			return true, fmt.Errorf("tricks bug: give outside a task reached codegen")
		}
		if s.Value == nil {
			if g.currentSig.CanFail {
				g.line(b, level, "return nil")
			} else {
				g.line(b, level, "return")
			}
			return true, nil
		}
		value, err := g.compileExpr(s.Value)
		if err != nil {
			return true, err
		}
		g.emitPrelude(b, level, value.prelude)
		code := value.code
		if g.currentSig.ReturnType != nil {
			code = convert(code, g.info.ExprTypes[s.Value], *g.currentSig.ReturnType)
		}
		if g.currentSig.CanFail {
			g.line(b, level, fmt.Sprintf("return %s, nil", code))
		} else {
			g.line(b, level, fmt.Sprintf("return %s", code))
		}
		return true, nil

	case *parser.FailStatement:
		message, err := g.compileExpr(s.Message)
		if err != nil {
			return true, err
		}
		g.emitPrelude(b, level, message.prelude)
		ctx := g.context()
		if s.Status != 0 {
			// fail 404 "msg" answers that status, including from
			// a task a route calls: the status rides the error.
			g.useWeb()
			errCode := fmt.Sprintf("&web.Error{Status: %d, Message: %s}", s.Status, message.code)
			switch ctx.kind {
			case ctxTry:
				g.line(b, level, fmt.Sprintf("%s = %s", ctx.problemVar, message.code))
				g.line(b, level, fmt.Sprintf("goto %s", ctx.catchLabel))
			case ctxCapture:
				g.line(b, level, fmt.Sprintf("return %s, %s", g.zeroCode(*ctx.returnType), errCode))
			case ctxTask:
				if ctx.sig != nil && ctx.sig.ReturnType != nil {
					g.line(b, level, fmt.Sprintf("return %s, %s", g.zeroCode(*ctx.sig.ReturnType), errCode))
				} else {
					g.line(b, level, fmt.Sprintf("return %s", errCode))
				}
			case ctxTogether:
				g.line(b, level, fmt.Sprintf("return %s", errCode))
			case ctxBackground:
				// The checker rejects fail-with-status in background;
				// this is only a safety net.
				g.needsFmt = true
				g.needsOs = true
				g.line(b, level, fmt.Sprintf("fmt.Fprintf(os.Stderr, \"Oops — background work stopped: %%s\\n\", %s)", message.code))
				g.line(b, level, "return")
			case ctxRoute:
				g.useWeb()
				g.line(b, level, fmt.Sprintf("web.ErrorJSON(%s, %d, %s)", g.routeWriter, s.Status, message.code))
				g.line(b, level, "return")
			default:
				g.needsFmt = true
				g.needsOs = true
				g.line(b, level, fmt.Sprintf("fmt.Fprintf(os.Stderr, \"Oops — %%s\\n\", %s)", message.code))
				g.line(b, level, "os.Exit(1)")
			}
			return true, nil
		}
		errCode := fmt.Sprintf("errors.New(%s)", message.code)
		switch ctx.kind {
		case ctxTry:
			g.line(b, level, fmt.Sprintf("%s = %s", ctx.problemVar, message.code))
			g.line(b, level, fmt.Sprintf("goto %s", ctx.catchLabel))
		case ctxCapture:
			g.needsErrors = true
			g.line(b, level, fmt.Sprintf("return %s, %s", g.zeroCode(*ctx.returnType), errCode))
		case ctxTask:
			g.needsErrors = true
			if ctx.sig != nil && ctx.sig.ReturnType != nil {
				g.line(b, level, fmt.Sprintf("return %s, %s", g.zeroCode(*ctx.sig.ReturnType), errCode))
			} else {
				g.line(b, level, fmt.Sprintf("return %s", errCode))
			}
		case ctxTogether:
			g.needsErrors = true
			g.line(b, level, fmt.Sprintf("return %s", errCode))
		case ctxBackground:
			g.needsFmt = true
			g.needsOs = true
			g.line(b, level, fmt.Sprintf("fmt.Fprintf(os.Stderr, \"Oops — background work stopped: %%s\\n\", %s)", message.code))
			g.line(b, level, "return")
		case ctxRoute:
			g.useWeb()
			g.line(b, level, fmt.Sprintf("web.ErrorJSON(%s, 500, %s)", g.routeWriter, message.code))
			g.line(b, level, "return")
		default:
			// The checker requires fail to be handled or inside
			// a task; this is only a safety net.
			g.needsFmt = true
			g.needsOs = true
			g.line(b, level, fmt.Sprintf("fmt.Fprintf(os.Stderr, \"Oops — %%s\\n\", %s)", message.code))
			g.line(b, level, "os.Exit(1)")
		}
		return true, nil
	case *parser.TryStatement:
		return true, g.tryStatement(b, s, level)

	case *parser.ExpectStatement:
		value, err := g.compileExpr(s.Value)
		if err != nil {
			return true, err
		}
		g.emitPrelude(b, level, value.prelude)
		expectFile := g.info.ExpectFiles[s]
		if expectFile == "" {
			expectFile = g.info.File
		}
		message := fmt.Sprintf("expectation failed in %s on line %d", expectFile, s.Line)
		// expect is a test assertion, not a failure to catch: it
		// stops the program with where it failed, even inside
		// try. tricks test will build on this.
		g.needsFmt = true
		g.needsOs = true
		g.line(b, level, fmt.Sprintf("if !%s {", value.code))
		g.line(b, level+1, fmt.Sprintf("fmt.Fprintf(os.Stderr, \"Oops — %%s\\n\", %q)", message))
		g.line(b, level+1, "os.Exit(1)")
		g.line(b, level, "}")
		return true, nil

	case *parser.FieldAssignStatement:
		return true, g.fieldAssign(b, s, level)

	case *parser.ExprStatement:
		return true, g.exprStatement(b, s, level)
	}
	return false, nil
}

// tryStatement lowers try/catch to error checks with a jump to
// the catch block. The catch name is a plain text variable; a
// hidden problem variable carries the message into it.
func (g *generator) tryStatement(b *strings.Builder, s *parser.TryStatement, level int) error {
	g.labelCount++
	catchLabel := fmt.Sprintf("_tricksCatch%d", g.labelCount)
	afterLabel := fmt.Sprintf("_tricksAfter%d", g.labelCount)
	problemVar := fmt.Sprintf("_tricksProblem%d", g.labelCount)
	catchName := goName(s.CatchName)

	g.line(b, level, fmt.Sprintf("%s := \"\"", problemVar))
	g.line(b, level, "{")
	g.pushContext(errContext{kind: ctxTry, catchLabel: catchLabel, problemVar: problemVar})
	err := g.statements(b, s.Body, level+1)
	g.popContext()
	if err != nil {
		return err
	}
	g.line(b, level, "}")
	g.line(b, level, fmt.Sprintf("goto %s", afterLabel))
	g.line(b, level, catchLabel+":")
	g.line(b, level, "{")
	if g.info.CatchUsesProblem[s] {
		g.line(b, level+1, fmt.Sprintf("%s := %s", catchName, problemVar))
	} else {
		g.line(b, level+1, fmt.Sprintf("_ = %s", problemVar))
	}
	if err := g.statements(b, s.Catch, level+1); err != nil {
		return err
	}
	g.line(b, level, "}")
	g.line(b, level, afterLabel+":")
	// A label needs a statement after it in Go.
	g.line(b, level, fmt.Sprintf("_ = %s", problemVar))
	return nil
}

// exprStatement generates a call (or or-else call) used as a whole
// line, including void tasks whose only result is a possible
// failure.
func (g *generator) exprStatement(b *strings.Builder, s *parser.ExprStatement, level int) error {
	if orElse, ok := s.Value.(*parser.OrElse); ok {
		// The fallback of a statement or else is only there to
		// absorb the failure; generate the value with a capture
		// context and ignore the outcome.
		value, err := g.compileExpr(orElse)
		if err != nil {
			return err
		}
		g.emitPrelude(b, level, value.prelude)
		g.line(b, level, fmt.Sprintf("_ = %s", value.code))
		return nil
	}
	value, err := g.compileExpr(s.Value)
	if err != nil {
		return err
	}
	g.emitPrelude(b, level, value.prelude)
	if value.code != "" {
		g.line(b, level, fmt.Sprintf("_ = %s", value.code))
	}
	return nil
}

// compileExpr generates Go code for one expression, with prelude
// lines for anything that must run first. Evaluation order is
// left to right: when a later part has side effects, an earlier
// plain value is saved to a temp first if it could change.
func (g *generator) compileExpr(expr parser.Expression) (compiled, error) {
	switch e := expr.(type) {
	case *parser.NumberLiteral:
		return compiled{code: e.Literal}, nil
	case *parser.StringLiteral:
		return g.stringLiteral(e)
	case *parser.BoolLiteral:
		if e.Value {
			return compiled{code: "true"}, nil
		}
		return compiled{code: "false"}, nil
	case *parser.NothingLiteral:
		typ := g.info.ExprTypes[e]
		if typ.Kind == checker.Nothing || typ.Kind == checker.Unknown {
			return compiled{code: "nil"}, nil
		}
		return compiled{code: g.zeroCode(typ)}, nil
	case *parser.Variable:
		if e.Name == "self" && g.receiverGroup != "" {
			if g.mutates[g.receiverGroup+"."+g.currentMethodName()] {
				return compiled{code: "*" + g.receiverName}, nil
			}
			return compiled{code: g.receiverName}, nil
		}
		return compiled{code: goName(e.Name)}, nil
	case *parser.Unary:
		value, err := g.compileExpr(e.Value)
		if err != nil {
			return compiled{}, err
		}
		op := e.Op
		if op == "not" {
			op = "!"
		}
		value.code = fmt.Sprintf("(%s%s)", op, value.code)
		return value, nil
	case *parser.IsEmpty:
		value, err := g.compileExpr(e.Value)
		if err != nil {
			return compiled{}, err
		}
		typ := g.info.ExprTypes[e.Value]
		switch typ.Kind {
		case checker.Text, checker.List, checker.Map:
			value.code = fmt.Sprintf("(len(%s) == 0)", value.code)
		default:
			g.useHelper("tricksIsEmpty")
			value.code = fmt.Sprintf("tricksIsEmpty(%s)", value.code)
		}
		return value, nil
	case *parser.ListLiteral:
		return g.listLiteral(e)
	case *parser.MapLiteral:
		return g.mapLiteral(e)
	case *parser.Index:
		return g.indexExpr(e)
	case *parser.Property:
		return g.propertyExpr(e)
	case *parser.Binary:
		return g.binaryExpr(e)
	case *parser.Call:
		return g.callExpr(e)
	case *parser.MethodCall:
		return g.methodCallExpr(e)
	case *parser.GroupConstruct:
		return g.groupConstruct(e)
	case *parser.Ask:
		prompt, err := g.compileExpr(e.Prompt)
		if err != nil {
			return compiled{}, err
		}
		g.useHelper("tricksAsk")
		// ask always goes through a temp so several asks (and
		// asks beside other calls) happen in written order.
		temp := g.temp()
		prelude := append(prompt.prelude, fmt.Sprintf("%s := tricksAsk(%s)", temp, prompt.code))
		return compiled{code: temp, prelude: prelude, sideEffect: true}, nil
	case *parser.Conversion:
		return g.conversionExpr(e)
	case *parser.OrElse:
		return g.orElseExpr(e)
	case *parser.WebHelperExpr:
		return g.webHelper(e)
	case *parser.ChannelExpr:
		return g.channelExpr(e)
	case *parser.ReceiveExpr:
		return g.receiveExpr(e)
	case *parser.ModulePhrase:
		return g.modulePhrase(e)
	}
	return compiled{}, fmt.Errorf("tricks bug: unknown expression type %T", expr)
}

func (g *generator) currentMethodName() string {
	if g.currentSig == nil {
		return ""
	}
	return g.currentSig.Name
}

// saveIfNeeded stores a plain value in a temp when a later part
// of the expression has side effects that could change it.
func (g *generator) saveIfNeeded(value compiled, later compiled) compiled {
	if !later.sideEffect || len(value.prelude) > 0 {
		return value
	}
	if isNumberLiteralCode(value.code) || strings.HasPrefix(value.code, "\"") ||
		value.code == "true" || value.code == "false" || value.code == "nil" {
		return value
	}
	temp := g.temp()
	value.prelude = []string{fmt.Sprintf("%s := %s", temp, value.code)}
	value.code = temp
	return value
}

func (g *generator) listLiteral(e *parser.ListLiteral) (compiled, error) {
	typ := g.info.ExprTypes[e]
	if len(e.Items) == 0 {
		return compiled{code: fmt.Sprintf("%s{}", typ.GoType())}, nil
	}
	var prelude []string
	codes := make([]string, len(e.Items))
	sideEffect := false
	for i, item := range e.Items {
		value, err := g.compileExpr(item)
		if err != nil {
			return compiled{}, err
		}
		prelude = append(prelude, value.prelude...)
		codes[i] = convert(value.code, g.info.ExprTypes[item], *typ.Elem)
		sideEffect = sideEffect || value.sideEffect
	}
	return compiled{
		code:       fmt.Sprintf("%s{%s}", typ.GoType(), strings.Join(codes, ", ")),
		prelude:    prelude,
		sideEffect: sideEffect,
	}, nil
}

func (g *generator) mapLiteral(e *parser.MapLiteral) (compiled, error) {
	typ := g.info.ExprTypes[e]
	if len(e.Pairs) == 0 {
		return compiled{code: fmt.Sprintf("%s{}", typ.GoType())}, nil
	}
	var prelude []string
	codes := make([]string, len(e.Pairs))
	sideEffect := false
	for i, pair := range e.Pairs {
		key, err := g.compileExpr(pair.Key)
		if err != nil {
			return compiled{}, err
		}
		value, err := g.compileExpr(pair.Value)
		if err != nil {
			return compiled{}, err
		}
		prelude = append(prelude, key.prelude...)
		prelude = append(prelude, value.prelude...)
		keyCode := convert(key.code, g.info.ExprTypes[pair.Key], *typ.Key)
		valueCode := convert(value.code, g.info.ExprTypes[pair.Value], *typ.Elem)
		codes[i] = fmt.Sprintf("%s: %s", keyCode, valueCode)
		sideEffect = sideEffect || key.sideEffect || value.sideEffect
	}
	return compiled{
		code:       fmt.Sprintf("%s{%s}", typ.GoType(), strings.Join(codes, ", ")),
		prelude:    prelude,
		sideEffect: sideEffect,
	}, nil
}

// indexExpr reads a list position or map key. Outside try/or else
// it keeps the Phase 3 helper that stops with a friendly message;
// inside them it uses the error-returning helper.
func (g *generator) indexExpr(e *parser.Index) (compiled, error) {
	base, err := g.compileExpr(e.Base)
	if err != nil {
		return compiled{}, err
	}
	index, err := g.compileExpr(e.Index)
	if err != nil {
		return compiled{}, err
	}
	base = g.saveIfNeeded(base, index)
	prelude := append(base.prelude, index.prelude...)
	baseType := g.info.ExprTypes[e.Base]
	elemType := g.info.ExprTypes[e]
	sideEffect := base.sideEffect || index.sideEffect
	inTryOrCapture := g.failurePropagates()
	switch baseType.Kind {
	case checker.List:
		if inTryOrCapture {
			g.useHelper("tricksAtErr")
			temp, errVar := g.temp(), g.errTemp()
			prelude = append(prelude,
				fmt.Sprintf("%s, %s := tricksAtErr(%s, %s)", temp, errVar, base.code, index.code))
			prelude = append(prelude, g.errorCheck(errVar, false)...)
			return compiled{code: temp, prelude: prelude, sideEffect: sideEffect}, nil
		}
		g.useHelper("tricksAt")
		return compiled{
			code:       fmt.Sprintf("tricksAt(%s, %s)", base.code, index.code),
			prelude:    prelude,
			sideEffect: sideEffect,
		}, nil
	case checker.Map:
		keyCode := convert(index.code, g.info.ExprTypes[e.Index], *baseType.Key)
		if inTryOrCapture {
			g.useHelper("tricksMapAtErr")
			temp, errVar := g.temp(), g.errTemp()
			prelude = append(prelude,
				fmt.Sprintf("%s, %s := tricksMapAtErr(%s, %s)", temp, errVar, base.code, keyCode))
			prelude = append(prelude, g.errorCheck(errVar, false)...)
			return compiled{code: temp, prelude: prelude, sideEffect: sideEffect}, nil
		}
		g.useHelper("tricksMapAt")
		return compiled{
			code:       fmt.Sprintf("tricksMapAt(%s, %s)", base.code, keyCode),
			prelude:    prelude,
			sideEffect: sideEffect,
		}, nil
	default:
		// A value whose type only shows at run time (from a map
		// of mixed values, or a request body read as a map).
		_ = elemType
		if inTryOrCapture {
			g.useHelper("tricksIndexErr")
			temp, errVar := g.temp(), g.errTemp()
			prelude = append(prelude,
				fmt.Sprintf("%s, %s := tricksIndexErr(%s, %s)", temp, errVar, base.code, index.code))
			prelude = append(prelude, g.errorCheck(errVar, false)...)
			return compiled{code: temp, prelude: prelude, sideEffect: sideEffect}, nil
		}
		g.useHelper("tricksIndex")
		return compiled{
			code:       fmt.Sprintf("tricksIndex(%s, %s)", base.code, index.code),
			prelude:    prelude,
			sideEffect: sideEffect,
		}, nil
	}
}

// propertyExpr reads a built-in property, a group field, or calls
// a no-input method, as the checker resolved it.
func (g *generator) propertyExpr(e *parser.Property) (compiled, error) {
	if info := g.info.Properties[e]; info != nil {
		switch info.Kind {
		case checker.PropertyField:
			base, err := g.compileExpr(e.Base)
			if err != nil {
				return compiled{}, err
			}
			base.code = base.code + "." + e.Name
			return base, nil
		case checker.PropertyMethod:
			return g.methodCall(e.Base, e.Name, nil, info.Sig)
		}
	}
	base, err := g.compileExpr(e.Base)
	if err != nil {
		return compiled{}, err
	}
	baseType := g.info.ExprTypes[e.Base]
	inTryOrCapture := g.failurePropagates()
	switch e.Name {
	case "length":
		switch baseType.Kind {
		case checker.Text:
			g.useHelper("tricksLength")
			base.code = fmt.Sprintf("tricksLength(%s)", base.code)
		case checker.List, checker.Map:
			base.code = fmt.Sprintf("len(%s)", base.code)
		default:
			g.useHelper("tricksLength")
			base.code = fmt.Sprintf("tricksLength(%s)", base.code)
		}
		return base, nil
	case "first", "last":
		helper := "tricksFirst"
		if e.Name == "last" {
			helper = "tricksLast"
		}
		if baseType.Kind == checker.List && inTryOrCapture {
			g.useHelper(helper + "Err")
			temp, errVar := g.temp(), g.errTemp()
			prelude := append(base.prelude,
				fmt.Sprintf("%s, %s := %sErr(%s)", temp, errVar, helper, base.code))
			prelude = append(prelude, g.errorCheck(errVar, false)...)
			return compiled{code: temp, prelude: prelude, sideEffect: base.sideEffect}, nil
		}
		g.useHelper(helper)
		base.code = fmt.Sprintf("%s(%s)", helper, base.code)
		return base, nil
	}
	return compiled{}, fmt.Errorf("tricks bug: unknown property %s reached codegen", e.Name)
}

// stringLiteral joins text and [interpolations].
func (g *generator) stringLiteral(e *parser.StringLiteral) (compiled, error) {
	var prelude []string
	var codes []string
	sideEffect := false
	for _, part := range e.Parts {
		if part.Value == nil {
			if part.Text != "" {
				codes = append(codes, strconv.Quote(part.Text))
			}
			continue
		}
		value, err := g.compileExpr(part.Value)
		if err != nil {
			return compiled{}, err
		}
		prelude = append(prelude, value.prelude...)
		sideEffect = sideEffect || value.sideEffect
		typ := g.info.ExprTypes[part.Value]
		switch typ.Kind {
		case checker.Text:
			codes = append(codes, value.code)
		case checker.Time:
			g.useHelper("tricksTimeText")
			codes = append(codes, fmt.Sprintf("tricksTimeText(%s)", value.code))
		case checker.Bool:
			g.needsFmt = true
			codes = append(codes, fmt.Sprintf("fmt.Sprint(%s)", value.code))
		default:
			g.needsFmt = true
			codes = append(codes, fmt.Sprintf("fmt.Sprint(%s)", value.code))
		}
	}
	if len(codes) == 0 {
		return compiled{code: `""`, prelude: prelude, sideEffect: sideEffect}, nil
	}
	return compiled{
		code:       strings.Join(codes, " + "),
		prelude:    prelude,
		sideEffect: sideEffect,
	}, nil
}

// binaryExpr generates operators. and/or short-circuit: when the
// right side does something (a call, ask), it only runs when the
// left side has not already decided. Division and mod by a value
// that could be zero are failures, handled like any other.
func (g *generator) binaryExpr(e *parser.Binary) (compiled, error) {
	left, err := g.compileExpr(e.Left)
	if err != nil {
		return compiled{}, err
	}
	right, err := g.compileExpr(e.Right)
	if err != nil {
		return compiled{}, err
	}
	if e.Op == "and" || e.Op == "or" {
		if len(right.prelude) == 0 && !right.sideEffect {
			op := "&&"
			if e.Op == "or" {
				op = "||"
			}
			return compiled{
				code:       fmt.Sprintf("(%s %s %s)", left.code, op, right.code),
				prelude:    left.prelude,
				sideEffect: left.sideEffect,
			}, nil
		}
		temp := g.temp()
		prelude := append(left.prelude, fmt.Sprintf("%s := %s", temp, left.code))
		guard := temp
		if e.Op == "or" {
			guard = "!" + temp
		}
		prelude = append(prelude, fmt.Sprintf("if %s {", guard))
		for _, line := range right.prelude {
			prelude = append(prelude, "\t"+line)
		}
		prelude = append(prelude, fmt.Sprintf("\t%s = %s", temp, right.code), "}")
		return compiled{code: temp, prelude: prelude, sideEffect: true}, nil
	}

	left = g.saveIfNeeded(left, right)
	prelude := append(left.prelude, right.prelude...)
	sideEffect := left.sideEffect || right.sideEffect
	leftCode, rightCode := left.code, right.code
	leftType, rightType := g.info.ExprTypes[e.Left], g.info.ExprTypes[e.Right]

	switch e.Op {
	case "=", "!=":
		leftCode = convert(leftCode, leftType, rightType)
		rightCode = convert(rightCode, rightType, leftType)
		op := "=="
		if e.Op == "!=" {
			op = "!="
		}
		return compiled{code: fmt.Sprintf("(%s %s %s)", leftCode, op, rightCode), prelude: prelude, sideEffect: sideEffect}, nil
	case "mod":
		if isNonZeroLiteral(e.Right) {
			return compiled{code: fmt.Sprintf("(%s %% %s)", leftCode, rightCode), prelude: prelude, sideEffect: sideEffect}, nil
		}
		g.useHelper("tricksMod")
		temp, errVar := g.temp(), g.errTemp()
		prelude = append(prelude, fmt.Sprintf("%s, %s := tricksMod(%s, %s)", temp, errVar, leftCode, rightCode))
		prelude = append(prelude, g.errorCheck(errVar, false)...)
		return compiled{code: temp, prelude: prelude, sideEffect: sideEffect}, nil
	case "/":
		// Spec 3.11: / always gives a decimal, so 7 / 2 is 3.5.
		if isNonZeroLiteral(e.Right) {
			return compiled{
				code:       fmt.Sprintf("(float64(%s) / float64(%s))", leftCode, rightCode),
				prelude:    prelude,
				sideEffect: sideEffect,
			}, nil
		}
		g.useHelper("tricksDivide")
		temp, errVar := g.temp(), g.errTemp()
		prelude = append(prelude,
			fmt.Sprintf("%s, %s := tricksDivide(float64(%s), float64(%s))", temp, errVar, leftCode, rightCode))
		prelude = append(prelude, g.errorCheck(errVar, false)...)
		return compiled{code: temp, prelude: prelude, sideEffect: sideEffect}, nil
	case "contains":
		switch leftType.Kind {
		case checker.Text:
			g.needsStrings = true
			return compiled{code: fmt.Sprintf("strings.Contains(%s, %s)", leftCode, rightCode), prelude: prelude, sideEffect: sideEffect}, nil
		case checker.Map:
			g.useHelper("tricksHasKey")
			rightCode = convert(rightCode, rightType, *leftType.Key)
			return compiled{code: fmt.Sprintf("tricksHasKey(%s, %s)", leftCode, rightCode), prelude: prelude, sideEffect: sideEffect}, nil
		default: // list
			g.useHelper("tricksContains")
			rightCode = convert(rightCode, rightType, *leftType.Elem)
			return compiled{code: fmt.Sprintf("tricksContains(%s, %s)", leftCode, rightCode), prelude: prelude, sideEffect: sideEffect}, nil
		}
	default: // + - * and ordering comparisons
		resultType := g.info.ExprTypes[e]
		if resultType.Kind == checker.Decimal {
			leftCode = convert(leftCode, leftType, resultType)
			rightCode = convert(rightCode, rightType, resultType)
		}
		if e.Op == ">" || e.Op == "<" || e.Op == ">=" || e.Op == "<=" {
			leftCode = convert(leftCode, leftType, rightType)
			rightCode = convert(rightCode, rightType, leftType)
		}
		return compiled{
			code:       fmt.Sprintf("(%s %s %s)", leftCode, e.Op, rightCode),
			prelude:    prelude,
			sideEffect: sideEffect,
		}, nil
	}
}

func isNonZeroLiteral(expr parser.Expression) bool {
	switch e := expr.(type) {
	case *parser.NumberLiteral:
		value, err := strconv.ParseFloat(e.Literal, 64)
		return err == nil && value != 0
	case *parser.Unary:
		return e.Op == "-" && isNonZeroLiteral(e.Value)
	}
	return false
}

// callExpr generates a task call, or a bare method call on self
// inside its own group.
func (g *generator) callExpr(e *parser.Call) (compiled, error) {
	sig := g.info.CallSigs[e]
	if sig == nil {
		return compiled{}, fmt.Errorf("tricks bug: call to %s missing from checker info", e.Name)
	}
	callee := goName(e.Name)
	if sig.Group != "" {
		callee = g.receiverName + "." + goName(e.Name)
	}
	return g.invoke(callee, sig, e.Args, nil, nil)
}

func (g *generator) methodCallExpr(e *parser.MethodCall) (compiled, error) {
	sig := g.info.MethodSigs[e]
	if sig == nil {
		return compiled{}, fmt.Errorf("tricks bug: method %s missing from checker info", e.Name)
	}
	return g.methodCall(e.Base, e.Name, e.Args, sig)
}

// methodCall generates base.name(args), taking a temp copy (with
// write-back for list/map elements) when a mutating method is
// called on a value Go cannot take the address of.
func (g *generator) methodCall(baseExpr parser.Expression, name string, args []parser.Expression, sig *checker.TaskSig) (compiled, error) {
	mutating := g.mutates[sig.Group+"."+sig.Name]
	if index, isIndex := baseExpr.(*parser.Index); isIndex && mutating {
		root, err := g.compileExpr(index.Base)
		if err != nil {
			return compiled{}, err
		}
		indexValue, err := g.compileExpr(index.Index)
		if err != nil {
			return compiled{}, err
		}
		prelude := append(root.prelude, indexValue.prelude...)
		rootCode, indexCode := root.code, indexValue.code
		if indexValue.sideEffect {
			temp := g.temp()
			prelude = append(prelude, fmt.Sprintf("%s := %s", temp, indexCode))
			indexCode = temp
		}
		if root.sideEffect {
			temp := g.temp()
			prelude = append(prelude, fmt.Sprintf("%s := %s", temp, rootCode))
			rootCode = temp
		}
		element, err := g.indexRead(rootCode, indexCode, index)
		if err != nil {
			return compiled{}, err
		}
		prelude = append(prelude, element.prelude...)
		temp := g.temp()
		prelude = append(prelude, fmt.Sprintf("%s := %s", temp, element.code))
		var writeback []string
		if g.info.ExprTypes[index.Base].Kind == checker.List {
			g.useHelper("tricksSetAt")
			writeback = []string{fmt.Sprintf("tricksSetAt(%s, %s, %s)", rootCode, indexCode, temp)}
		} else {
			writeback = []string{fmt.Sprintf("%s[%s] = %s", rootCode, indexCode, temp)}
		}
		return g.invoke(temp+"."+goName(name), sig, args, prelude, writeback)
	}

	base, err := g.compileExpr(baseExpr)
	if err != nil {
		return compiled{}, err
	}
	if mutating && !isAddressable(baseExpr) {
		temp := g.temp()
		prelude := append(base.prelude, fmt.Sprintf("%s := %s", temp, base.code))
		return g.invoke(temp+"."+goName(name), sig, args, prelude, nil)
	}
	return g.invoke(base.code+"."+goName(name), sig, args, base.prelude, nil)
}

// indexRead reads root[index] as a value, honouring try/or else
// failure handling. Used for mutating method calls on elements.
func (g *generator) indexRead(rootCode, indexCode string, e *parser.Index) (compiled, error) {
	baseType := g.info.ExprTypes[e.Base]
	inTryOrCapture := g.failurePropagates()
	switch baseType.Kind {
	case checker.List:
		if inTryOrCapture {
			g.useHelper("tricksAtErr")
			temp, errVar := g.temp(), g.errTemp()
			prelude := []string{fmt.Sprintf("%s, %s := tricksAtErr(%s, %s)", temp, errVar, rootCode, indexCode)}
			prelude = append(prelude, g.errorCheck(errVar, false)...)
			return compiled{code: temp, prelude: prelude}, nil
		}
		g.useHelper("tricksAt")
		return compiled{code: fmt.Sprintf("tricksAt(%s, %s)", rootCode, indexCode)}, nil
	case checker.Map:
		keyCode := convert(indexCode, g.info.ExprTypes[e.Index], *baseType.Key)
		if inTryOrCapture {
			g.useHelper("tricksMapAtErr")
			temp, errVar := g.temp(), g.errTemp()
			prelude := []string{fmt.Sprintf("%s, %s := tricksMapAtErr(%s, %s)", temp, errVar, rootCode, keyCode)}
			prelude = append(prelude, g.errorCheck(errVar, false)...)
			return compiled{code: temp, prelude: prelude}, nil
		}
		g.useHelper("tricksMapAt")
		return compiled{code: fmt.Sprintf("tricksMapAt(%s, %s)", rootCode, keyCode)}, nil
	}
	return compiled{}, fmt.Errorf("tricks bug: method call on indexed %s reached codegen", baseType)
}

func isAddressable(expr parser.Expression) bool {
	switch e := expr.(type) {
	case *parser.Variable:
		return true
	case *parser.Property:
		return isAddressable(e.Base)
	}
	return false
}

// invoke generates one call with its arguments in written order
// and failure handling for the current context. extraPrelude runs
// before the arguments; writeback runs after a successful call.
func (g *generator) invoke(callee string, sig *checker.TaskSig, args []parser.Expression, extraPrelude, writeback []string) (compiled, error) {
	compiledArgs := make([]compiled, len(args))
	for i, arg := range args {
		value, err := g.compileExpr(arg)
		if err != nil {
			return compiled{}, err
		}
		compiledArgs[i] = value
	}
	prelude := append([]string{}, extraPrelude...)
	codes := make([]string, len(args))
	for i, arg := range compiledArgs {
		later := compiled{}
		for _, other := range compiledArgs[i+1:] {
			later.sideEffect = later.sideEffect || other.sideEffect
		}
		arg = g.saveIfNeeded(arg, later)
		prelude = append(prelude, arg.prelude...)
		code := arg.code
		if i < len(sig.Inputs) {
			code = convert(code, g.info.ExprTypes[args[i]], sig.Inputs[i].Type)
		}
		codes[i] = code
	}
	call := fmt.Sprintf("%s(%s)", callee, strings.Join(codes, ", "))
	if sig.CanFail {
		errVar := g.errTemp()
		if sig.ReturnType != nil {
			temp := g.temp()
			prelude = append(prelude, fmt.Sprintf("%s, %s := %s", temp, errVar, call))
			prelude = append(prelude, g.errorCheck(errVar, true)...)
			prelude = append(prelude, writeback...)
			return compiled{code: temp, prelude: prelude, sideEffect: true}, nil
		}
		prelude = append(prelude, fmt.Sprintf("%s := %s", errVar, call))
		prelude = append(prelude, g.errorCheck(errVar, true)...)
		prelude = append(prelude, writeback...)
		return compiled{code: "", prelude: prelude, sideEffect: true}, nil
	}
	if sig.ReturnType != nil {
		if len(writeback) > 0 {
			temp := g.temp()
			prelude = append(prelude, fmt.Sprintf("%s := %s", temp, call))
			prelude = append(prelude, writeback...)
			return compiled{code: temp, prelude: prelude, sideEffect: true}, nil
		}
		return compiled{code: call, prelude: prelude, sideEffect: true}, nil
	}
	prelude = append(prelude, call)
	prelude = append(prelude, writeback...)
	return compiled{code: "", prelude: prelude, sideEffect: true}, nil
}

// groupConstruct builds a struct literal, filling omitted fields
// from their defaults. A bare field name inside a method reads
// the receiver's field.
func (g *generator) groupConstruct(e *parser.GroupConstruct) (compiled, error) {
	if field, isBare := g.info.BareFields[e]; isBare {
		return compiled{code: g.receiverName + "." + field}, nil
	}
	group := g.info.Groups[e.Group]
	if group == nil {
		return compiled{}, fmt.Errorf("tricks bug: group %s missing from checker info", e.Group)
	}
	provided := map[string]parser.Expression{}
	for _, field := range e.Fields {
		provided[field.Name] = field.Value
	}
	var prelude []string
	var codes []string
	sideEffect := false
	for _, field := range group.Fields {
		expr, ok := provided[field.Name]
		if !ok {
			if field.Default == nil {
				continue
			}
			expr = field.Default
		}
		value, err := g.compileExpr(expr)
		if err != nil {
			return compiled{}, err
		}
		prelude = append(prelude, value.prelude...)
		sideEffect = sideEffect || value.sideEffect
		code := convert(value.code, g.info.ExprTypes[expr], field.Type)
		codes = append(codes, fmt.Sprintf("%s: %s", field.Name, code))
	}
	return compiled{
		code:       fmt.Sprintf("%s{%s}", group.Name, strings.Join(codes, ", ")),
		prelude:    prelude,
		sideEffect: sideEffect,
	}, nil
}

// conversionExpr generates number/decimal/text from value.
func (g *generator) conversionExpr(e *parser.Conversion) (compiled, error) {
	value, err := g.compileExpr(e.Value)
	if err != nil {
		return compiled{}, err
	}
	from := g.info.ExprTypes[e.Value]
	switch e.To {
	case "text":
		switch from.Kind {
		case checker.Text:
			return value, nil
		case checker.Bool:
			g.useHelper("tricksYesNo")
			value.code = fmt.Sprintf("tricksYesNo(%s)", value.code)
			return value, nil
		case checker.Time:
			g.useHelper("tricksTimeText")
			value.code = fmt.Sprintf("tricksTimeText(%s)", value.code)
			return value, nil
		case checker.Any, checker.Unknown:
			g.useHelper("tricksTextFrom")
			g.useHelper("tricksYesNo")
			value.code = fmt.Sprintf("tricksTextFrom(%s)", value.code)
			return value, nil
		default:
			g.needsFmt = true
			value.code = fmt.Sprintf("fmt.Sprint(%s)", value.code)
			return value, nil
		}
	case "decimal":
		switch from.Kind {
		case checker.Decimal:
			return value, nil
		case checker.Number:
			value.code = fmt.Sprintf("float64(%s)", value.code)
			return value, nil
		case checker.Text:
			g.useHelper("tricksDecimalFromText")
			return g.fallibleValue(value, fmt.Sprintf("tricksDecimalFromText(%s)", value.code))
		default: // any
			g.useHelper("tricksDecimalFromAny")
			g.useHelper("tricksDecimalFromText")
			return g.fallibleValue(value, fmt.Sprintf("tricksDecimalFromAny(%s)", value.code))
		}
	default: // number
		switch from.Kind {
		case checker.Number:
			return value, nil
		case checker.Decimal:
			value.code = fmt.Sprintf("int(%s)", value.code)
			return value, nil
		case checker.Text:
			g.useHelper("tricksNumberFromText")
			return g.fallibleValue(value, fmt.Sprintf("tricksNumberFromText(%s)", value.code))
		default: // any
			g.useHelper("tricksNumberFromAny")
			g.useHelper("tricksNumberFromText")
			return g.fallibleValue(value, fmt.Sprintf("tricksNumberFromAny(%s)", value.code))
		}
	}
}

// fallibleValue turns a (value, error) helper call into a temp
// plus the current context's failure handling.
func (g *generator) fallibleValue(value compiled, call string) (compiled, error) {
	temp, errVar := g.temp(), g.errTemp()
	prelude := append(value.prelude, fmt.Sprintf("%s, %s := %s", temp, errVar, call))
	prelude = append(prelude, g.errorCheck(errVar, true)...)
	return compiled{code: temp, prelude: prelude, sideEffect: value.sideEffect}, nil
}

// orElseExpr lowers value or else fallback to a small closure so
// any failure inside the value — a call, a conversion, a missing
// map key — lands in the fallback instead of stopping the program
// or jumping to an outer catch.
func (g *generator) orElseExpr(e *parser.OrElse) (compiled, error) {
	resultType := g.info.ExprTypes[e]
	void := resultType.Kind == checker.Nothing
	g.pushContext(errContext{kind: ctxCapture, returnType: &resultType})
	value, err := g.compileExpr(e.Value)
	g.popContext()
	if err != nil {
		return compiled{}, err
	}
	fallback, err := g.compileExpr(e.Fallback)
	if err != nil {
		return compiled{}, err
	}
	valueCode := convert(value.code, g.info.ExprTypes[e.Value], resultType)
	if valueCode == "" {
		// A phrase or task that gives nothing, with or else
		// absorbing its failure: the fallback is the value.
		valueCode = g.zeroCode(resultType)
	}
	fallbackCode := convert(fallback.code, g.info.ExprTypes[e.Fallback], resultType)

	var prelude []string
	if void {
		errVar := g.errTemp()
		prelude = append(prelude, fmt.Sprintf("%s := func() error {", errVar))
		for _, line := range value.prelude {
			prelude = append(prelude, "\t"+line)
		}
		prelude = append(prelude, "\treturn nil", "}()")
		prelude = append(prelude, fmt.Sprintf("if %s != nil {", errVar))
		for _, line := range fallback.prelude {
			prelude = append(prelude, "\t"+line)
		}
		if fallbackCode != "" {
			prelude = append(prelude, fmt.Sprintf("\t_ = %s", fallbackCode))
		}
		prelude = append(prelude, "}")
		return compiled{code: "", prelude: prelude, sideEffect: true}, nil
	}
	temp, errVar := g.temp(), g.errTemp()
	prelude = append(prelude,
		fmt.Sprintf("%s, %s := func() (%s, error) {", temp, errVar, resultType.GoType()))
	for _, line := range value.prelude {
		prelude = append(prelude, "\t"+line)
	}
	prelude = append(prelude, fmt.Sprintf("\treturn %s, nil", valueCode), "}()")
	prelude = append(prelude, fmt.Sprintf("if %s != nil {", errVar))
	for _, line := range fallback.prelude {
		prelude = append(prelude, "\t"+line)
	}
	prelude = append(prelude, fmt.Sprintf("\t%s = %s", temp, fallbackCode), "}")
	return compiled{code: temp, prelude: prelude, sideEffect: true}, nil
}

// fieldAssign generates ali.Email = value, with a temp copy and
// write-back when the group lives in a list or map element.
func (g *generator) fieldAssign(b *strings.Builder, s *parser.FieldAssignStatement, level int) error {
	targetProp, ok := s.Target.(*parser.Property)
	if !ok {
		return fmt.Errorf("tricks bug: field assignment target is %T", s.Target)
	}
	if index, isIndex := targetProp.Base.(*parser.Index); isIndex {
		root, err := g.compileExpr(index.Base)
		if err != nil {
			return err
		}
		indexValue, err := g.compileExpr(index.Index)
		if err != nil {
			return err
		}
		g.emitPrelude(b, level, root.prelude)
		g.emitPrelude(b, level, indexValue.prelude)
		rootCode, indexCode := root.code, indexValue.code
		if indexValue.sideEffect {
			temp := g.temp()
			g.line(b, level, fmt.Sprintf("%s := %s", temp, indexCode))
			indexCode = temp
		}
		if root.sideEffect {
			temp := g.temp()
			g.line(b, level, fmt.Sprintf("%s := %s", temp, rootCode))
			rootCode = temp
		}
		element, err := g.indexRead(rootCode, indexCode, index)
		if err != nil {
			return err
		}
		g.emitPrelude(b, level, element.prelude)
		temp := g.temp()
		g.line(b, level, fmt.Sprintf("%s := %s", temp, element.code))
		value, err := g.compileExpr(s.Value)
		if err != nil {
			return err
		}
		g.emitPrelude(b, level, value.prelude)
		code := convert(value.code, g.info.ExprTypes[s.Value], g.info.FieldAssignTypes[s])
		g.line(b, level, fmt.Sprintf("%s.%s = %s", temp, targetProp.Name, code))
		if g.info.ExprTypes[index.Base].Kind == checker.List {
			g.useHelper("tricksSetAt")
			g.line(b, level, fmt.Sprintf("tricksSetAt(%s, %s, %s)", rootCode, indexCode, temp))
		} else {
			g.line(b, level, fmt.Sprintf("%s[%s] = %s", rootCode, indexCode, temp))
		}
		return nil
	}
	base, err := g.compileExpr(targetProp.Base)
	if err != nil {
		return err
	}
	g.emitPrelude(b, level, base.prelude)
	target := base.code + "." + targetProp.Name
	if !isAddressable(targetProp.Base) {
		temp := g.temp()
		g.line(b, level, fmt.Sprintf("%s := %s", temp, base.code))
		target = temp + "." + targetProp.Name
	}
	value, err := g.compileExpr(s.Value)
	if err != nil {
		return err
	}
	g.emitPrelude(b, level, value.prelude)
	code := convert(value.code, g.info.ExprTypes[s.Value], g.info.FieldAssignTypes[s])
	g.line(b, level, fmt.Sprintf("%s = %s", target, code))
	return nil
}

// Phase 4 runtime helpers, added to the shared helper table.
func init() {
	helperCode["tricksYesNo"] = `// tricksYesNo writes a bool the way Tricks says it.
func tricksYesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}
`
	helperCode["tricksTextFrom"] = `// tricksTextFrom turns any value into text.
func tricksTextFrom(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case bool:
		return tricksYesNo(typed)
	default:
		return fmt.Sprint(value)
	}
}
`
	helperCode["tricksAsk"] = `// tricksInput is the one buffered reader ask reads from, so
// several asks in a row never lose typed-ahead answers.
var tricksInput = bufio.NewReader(os.Stdin)

// tricksAsk prints the prompt, reads one line, and gives it back
// without the trailing newline. End of input gives empty text.
func tricksAsk(prompt string) string {
	fmt.Fprint(os.Stdout, prompt)
	line, _ := tricksInput.ReadString('\n')
	return strings.TrimRight(line, "\r\n")
}
`
	helperCode["tricksNumberFromText"] = `// tricksNumberFromText reads a whole number from text, failing in
// plain words when the text is not a number.
func tricksNumberFromText(text string) (int, error) {
	trimmed := strings.TrimSpace(text)
	value, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, fmt.Errorf("could not turn %q into a number", text)
	}
	return value, nil
}
`
	helperCode["tricksDecimalFromText"] = `// tricksDecimalFromText reads a decimal from text, failing in
// plain words when the text is not a number.
func tricksDecimalFromText(text string) (float64, error) {
	trimmed := strings.TrimSpace(text)
	value, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return 0, fmt.Errorf("could not turn %q into a decimal", text)
	}
	return value, nil
}
`
	helperCode["tricksNumberFromAny"] = `// tricksNumberFromAny reads a whole number from a value whose type
// only shows at run time.
func tricksNumberFromAny(value any) (int, error) {
	switch typed := value.(type) {
	case int:
		return typed, nil
	case float64:
		return int(typed), nil
	case string:
		return tricksNumberFromText(typed)
	default:
		return 0, fmt.Errorf("could not turn %v into a number", value)
	}
}
`
	helperCode["tricksDecimalFromAny"] = `// tricksDecimalFromAny reads a decimal from a value whose type
// only shows at run time.
func tricksDecimalFromAny(value any) (float64, error) {
	switch typed := value.(type) {
	case float64:
		return typed, nil
	case int:
		return float64(typed), nil
	case string:
		return tricksDecimalFromText(typed)
	default:
		return 0, fmt.Errorf("could not turn %v into a decimal", value)
	}
}
`
	helperCode["tricksAtErr"] = `// tricksAtErr is tricksAt for try/or else: the failure is handed
// back instead of stopping the program.
func tricksAtErr[T any](list []T, position int) (T, error) {
	var zero T
	if position < 1 || position > len(list) {
		return zero, fmt.Errorf("position %d does not exist in this list of %d items", position, len(list))
	}
	return list[position-1], nil
}
`
	helperCode["tricksMapAtErr"] = `// tricksMapAtErr is tricksMapAt for try/or else.
func tricksMapAtErr[K comparable, V any](values map[K]V, key K) (V, error) {
	value, ok := values[key]
	if !ok {
		var zero V
		return zero, fmt.Errorf("there is no value for key %v in this map", key)
	}
	return value, nil
}
`
	helperCode["tricksFirstErr"] = `// tricksFirstErr is tricksFirst for try/or else.
func tricksFirstErr[T any](list []T) (T, error) {
	if len(list) == 0 {
		var zero T
		return zero, errors.New("this list is empty, so it has no first item")
	}
	return list[0], nil
}
`
	helperCode["tricksLastErr"] = `// tricksLastErr is tricksLast for try/or else.
func tricksLastErr[T any](list []T) (T, error) {
	if len(list) == 0 {
		var zero T
		return zero, errors.New("this list is empty, so it has no last item")
	}
	return list[len(list)-1], nil
}
`
	helperCode["tricksDivide"] = `// tricksDivide divides decimals, failing on zero instead of
// quietly giving an infinity.
func tricksDivide(a, b float64) (float64, error) {
	if b == 0 {
		return 0, errors.New("cannot divide by zero")
	}
	return a / b, nil
}
`
	helperCode["tricksMod"] = `// tricksMod is the remainder after division, failing on zero.
func tricksMod(a, b int) (int, error) {
	if b == 0 {
		return 0, errors.New("cannot work out a remainder with zero")
	}
	return a % b, nil
}
`
}
