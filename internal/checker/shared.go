// Shared-state analysis for Phase 5 (spec 6.3, 6.4): which
// top-level variables routes, background and together blocks touch,
// and which statements the generator must guard with the shared
// mutex.
//
// The analysis is syntactic and conservative. A statement touches
// a shared variable when it reads or writes a top-level variable
// that is not a keep constant and not a channel, directly or
// through a task or method it calls (transitively). Reads count
// as well as writes, because a read in one request races a write
// in another. A background or together block that touches a
// captured local value (declared outside the block) is guarded
// too, so together branches adding to a task's local total cannot
// lose updates; channels are excluded because sending and
// receiving are already safe, and locking around them could
// deadlock a ping-pong.
package checker

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mubasher-chaudhary/Glim/internal/parser"
)

// touchSet is the external names one piece of code reads and writes.
type touchSet struct {
	read  map[string]bool
	write map[string]bool
}

func newTouchSet() *touchSet {
	return &touchSet{read: map[string]bool{}, write: map[string]bool{}}
}

func (t *touchSet) merge(other *touchSet) {
	if other == nil {
		return
	}
	for name := range other.read {
		t.read[name] = true
	}
	for name := range other.write {
		t.write[name] = true
	}
}

// walker tracks which names are local at each point, and whether a
// local holds a channel, while collecting external touches.
type walker struct {
	c            *checker
	globals      map[string]bool // top-level variable names
	keep         map[string]bool
	taskTouches  map[string]*touchSet
	methodTouch  map[string]*touchSet // "Group.method"
	methodByName map[string][]*touchSet
}

func (c *checker) computeShared() {
	w := &walker{
		c:            c,
		globals:      map[string]bool{},
		keep:         map[string]bool{},
		taskTouches:  map[string]*touchSet{},
		methodTouch:  map[string]*touchSet{},
		methodByName: map[string][]*touchSet{},
	}
	for _, stmt := range c.program.Statements {
		if assign, ok := stmt.(*parser.AssignStatement); ok && !isCapitalName(assign.Name) {
			w.globals[assign.Name] = true
			if assign.Keep {
				w.keep[assign.Name] = true
			}
		}
	}
	w.computeTaskTouches()

	// Top-level statements: routes, before, background, together
	// and plain main statements in a concurrent program.
	hasConcurrency := hasConcurrentWork(c.program.Statements)
	for _, stmt := range c.program.Statements {
		c.setFile(stmt)
		switch st := stmt.(type) {
		case *parser.RouteStatement:
			locals := map[string]bool{}
			for _, need := range st.Needs {
				locals[need.Name] = false
			}
			touches := newTouchSet()
			w.walkStatements(st.Body, locals, map[string]bool{}, "", touches)
			if w.sharedTouch(touches) {
				c.info.StatementShared[st] = true
			}
			w.noteSharedVars(touches)
			w.findConcurrent(st.Body, locals, "")
		case *parser.BeforeStatement:
			touches := newTouchSet()
			w.walkStatements(st.Body, map[string]bool{}, map[string]bool{}, "", touches)
			if w.sharedTouch(touches) {
				c.info.StatementShared[st] = true
			}
			w.noteSharedVars(touches)
			w.findConcurrent(st.Body, map[string]bool{}, "")
		case *parser.TaskDecl:
			locals := w.taskLocals(st)
			w.findConcurrent(st.Body, locals, st.Group)
		case *parser.UseStatement, *parser.GroupDecl:
		default:
			if hasConcurrency {
				touches := newTouchSet()
				w.walkStatements([]parser.Statement{stmt}, map[string]bool{}, map[string]bool{}, "", touches)
				if w.sharedTouch(touches) {
					c.info.StatementShared[stmt] = true
				}
				w.noteSharedVars(touches)
			}
			w.findConcurrent([]parser.Statement{stmt}, map[string]bool{}, "")
		}
	}
	for _, shared := range c.info.StatementShared {
		if shared {
			c.info.NeedsMutex = true
		}
	}
}

// sharedName reports whether a name is a top-level variable the
// mutex must guard: not a keep constant, not a channel.
func (w *walker) sharedName(name string) bool {
	if !w.globals[name] || w.keep[name] {
		return false
	}
	if typ, ok := w.c.info.GlobalTypes[name]; ok && typ.Kind == Channel {
		return false
	}
	return true
}

func (w *walker) sharedTouch(touches *touchSet) bool {
	for name := range touches.read {
		if w.sharedName(name) {
			return true
		}
	}
	for name := range touches.write {
		if w.sharedName(name) {
			return true
		}
	}
	return false
}

func (w *walker) noteSharedVars(touches *touchSet) {
	for name := range touches.read {
		if w.sharedName(name) {
			w.c.info.SharedVars[name] = true
		}
	}
	for name := range touches.write {
		if w.sharedName(name) {
			w.c.info.SharedVars[name] = true
		}
	}
}

// taskLocals is the local name set a task body starts with: its
// inputs, and for a method the receiver fields and self. The bool
// marks a local that holds a channel.
func (w *walker) taskLocals(decl *parser.TaskDecl) map[string]bool {
	locals := map[string]bool{}
	for _, input := range decl.Inputs {
		locals[input.Name] = input.Type != nil && input.Type.Name == "channel"
	}
	if decl.Group != "" {
		if group := w.c.groups[decl.Group]; group != nil {
			for _, field := range group.Fields {
				locals[field.Name] = false
			}
		}
		locals["self"] = false
	}
	return locals
}

// computeTaskTouches works out, for every task and method, the
// top-level variables it touches, transitively through calls.
func (w *walker) computeTaskTouches() {
	var decls []*parser.TaskDecl
	for _, stmt := range w.c.program.Statements {
		if decl, ok := stmt.(*parser.TaskDecl); ok {
			decls = append(decls, decl)
			touches := newTouchSet()
			if decl.Group != "" {
				w.methodTouch[decl.Group+"."+decl.Name] = touches
			} else {
				w.taskTouches[decl.Name] = touches
			}
		}
	}
	for name, touches := range w.methodTouch {
		method := name[strings.Index(name, ".")+1:]
		w.methodByName[method] = append(w.methodByName[method], touches)
	}
	// Fixpoint: a task that calls a task that touches a global
	// touches it too, recursion included.
	for changed := true; changed; {
		changed = false
		for _, decl := range decls {
			var target *touchSet
			if decl.Group != "" {
				target = w.methodTouch[decl.Group+"."+decl.Name]
			} else {
				target = w.taskTouches[decl.Name]
			}
			fresh := newTouchSet()
			w.walkStatements(decl.Body, w.taskLocals(decl), map[string]bool{}, decl.Group, fresh)
			before := len(target.read) + len(target.write)
			target.merge(fresh)
			if len(target.read)+len(target.write) != before {
				changed = true
			}
		}
	}
}

// findConcurrent records StatementShared and warnings for every
// background and together block, wherever it sits, tracking the
// locals in scope around it.
func (w *walker) findConcurrent(statements []parser.Statement, locals map[string]bool, group string) {
	locals = copyLocals(locals)
	for _, stmt := range statements {
		switch st := stmt.(type) {
		case *parser.BackgroundStatement, *parser.TogetherStatement:
			var body []parser.Statement
			var line, column int
			kind := "background"
			if bg, ok := stmt.(*parser.BackgroundStatement); ok {
				body, line, column = bg.Body, bg.Line, bg.Column
			} else {
				tg := stmt.(*parser.TogetherStatement)
				body, line, column, kind = tg.Body, tg.Line, tg.Column, "together"
			}
			touches := newTouchSet()
			w.walkStatements(body, map[string]bool{}, copyLocals(locals), group, touches)
			if w.sharedTouch(touches) || capturedTouch(touches, locals) {
				w.c.info.StatementShared[stmt] = true
			}
			w.noteSharedVars(touches)
			w.warnSharedChange(kind, line, column, touches, locals)
			w.findConcurrent(body, locals, group)
		case *parser.IfStatement:
			for _, branch := range st.Branches {
				w.findConcurrent(branch.Body, locals, group)
			}
			w.findConcurrent(st.Else, locals, group)
		case *parser.CheckStatement:
			for _, arm := range st.Cases {
				w.findConcurrent(arm.Body, locals, group)
			}
			w.findConcurrent(st.Else, locals, group)
		case *parser.RepeatStatement:
			w.findConcurrent(st.Body, locals, group)
		case *parser.ForRangeStatement:
			inner := copyLocals(locals)
			inner[st.Name] = false
			w.findConcurrent(st.Body, inner, group)
		case *parser.ForEachStatement:
			inner := copyLocals(locals)
			inner[st.Name] = false
			if st.SecondName != "" {
				inner[st.SecondName] = false
			}
			w.findConcurrent(st.Body, inner, group)
		case *parser.WhileStatement:
			w.findConcurrent(st.Body, locals, group)
		case *parser.TryStatement:
			w.findConcurrent(st.Body, locals, group)
			inner := copyLocals(locals)
			inner[st.CatchName] = false
			w.findConcurrent(st.Catch, inner, group)
		case *parser.AssignStatement:
			if _, isLocal := locals[st.Name]; !isLocal && !w.globals[st.Name] {
				_, isChannel := st.Value.(*parser.ChannelExpr)
				locals[st.Name] = isChannel
			}
		}
	}
}

// capturedTouch reports whether touches reach a captured local
// (declared outside the block) that is not a channel.
func capturedTouch(touches *touchSet, locals map[string]bool) bool {
	for name := range touches.read {
		if isChannel, isLocal := locals[name]; isLocal && !isChannel {
			return true
		}
	}
	for name := range touches.write {
		if isChannel, isLocal := locals[name]; isLocal && !isChannel {
			return true
		}
	}
	return false
}

// warnSharedChange emits the spec 6.4 warning for a background or
// together block that changes shared values.
func (w *walker) warnSharedChange(kind string, line, column int, touches *touchSet, locals map[string]bool) {
	var names []string
	for name := range touches.write {
		if w.sharedName(name) {
			names = append(names, name)
			continue
		}
		if isChannel, isLocal := locals[name]; isLocal && !isChannel {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return
	}
	sort.Strings(names)
	w.c.warn(line, column,
		fmt.Sprintf("This %s block changes shared value(s) %s. Work that runs at the same time can see them in any order, even though Glim locks each block so updates are not lost.", kind, strings.Join(names, ", ")),
		"Keep shared changes small and independent, or send values through a channel so the order is explicit.")
}

func copyLocals(locals map[string]bool) map[string]bool {
	out := make(map[string]bool, len(locals))
	for name, isChannel := range locals {
		out[name] = isChannel
	}
	return out
}

// walkStatements collects external touches. locals is mutated as
// new locals are declared, in statement order; block bodies get a
// copy so their locals do not leak.
func (w *walker) walkStatements(statements []parser.Statement, inside, enclosing map[string]bool, group string, out *touchSet) {
	for _, stmt := range statements {
		w.walkStatement(stmt, inside, enclosing, group, out)
	}
}

func (w *walker) walkBlock(statements []parser.Statement, inside, enclosing map[string]bool, group string, out *touchSet) {
	w.walkStatements(statements, copyLocals(inside), enclosing, group, out)
}

// external reports whether a name is declared outside the piece of
// code being walked: a captured local or a top-level variable.
func (w *walker) external(name string, inside map[string]bool) bool {
	_, isLocal := inside[name]
	return !isLocal
}

func (w *walker) walkStatement(stmt parser.Statement, inside, enclosing map[string]bool, group string, out *touchSet) {
	switch st := stmt.(type) {
	case *parser.SayStatement:
		w.walkExpr(st.Value, inside, enclosing, group, out)
	case *parser.AssignStatement:
		w.walkExpr(st.Value, inside, enclosing, group, out)
		if w.external(st.Name, inside) {
			if _, captured := enclosing[st.Name]; captured || w.globals[st.Name] {
				out.write[st.Name] = true
			} else {
				_, isChannel := st.Value.(*parser.ChannelExpr)
				inside[st.Name] = isChannel
			}
		}
	case *parser.IndexAssignStatement:
		if root := rootVariable(st.Target); root != nil && w.external(root.Name, inside) {
			out.read[root.Name] = true
			out.write[root.Name] = true
		}
		w.walkExpr(st.Target, inside, enclosing, group, out)
		w.walkExpr(st.Value, inside, enclosing, group, out)
	case *parser.FieldAssignStatement:
		if root := rootVariable(st.Target); root != nil && w.external(root.Name, inside) {
			out.read[root.Name] = true
			out.write[root.Name] = true
		}
		w.walkExpr(st.Target, inside, enclosing, group, out)
		w.walkExpr(st.Value, inside, enclosing, group, out)
	case *parser.IfStatement:
		for _, branch := range st.Branches {
			w.walkExpr(branch.Cond, inside, enclosing, group, out)
			w.walkBlock(branch.Body, inside, enclosing, group, out)
		}
		w.walkBlock(st.Else, inside, enclosing, group, out)
	case *parser.CheckStatement:
		w.walkExpr(st.Subject, inside, enclosing, group, out)
		for _, arm := range st.Cases {
			w.walkExpr(arm.Value, inside, enclosing, group, out)
			w.walkBlock(arm.Body, inside, enclosing, group, out)
		}
		w.walkBlock(st.Else, inside, enclosing, group, out)
	case *parser.RepeatStatement:
		w.walkExpr(st.Count, inside, enclosing, group, out)
		w.walkBlock(st.Body, inside, enclosing, group, out)
	case *parser.ForRangeStatement:
		w.walkExpr(st.From, inside, enclosing, group, out)
		w.walkExpr(st.To, inside, enclosing, group, out)
		inner := copyLocals(inside)
		inner[st.Name] = false
		w.walkStatements(st.Body, inner, enclosing, group, out)
	case *parser.ForEachStatement:
		w.walkExpr(st.Iterable, inside, enclosing, group, out)
		inner := copyLocals(inside)
		inner[st.Name] = false
		if st.SecondName != "" {
			inner[st.SecondName] = false
		}
		w.walkStatements(st.Body, inner, enclosing, group, out)
	case *parser.WhileStatement:
		w.walkExpr(st.Cond, inside, enclosing, group, out)
		w.walkBlock(st.Body, inside, enclosing, group, out)
	case *parser.AddStatement:
		w.walkExpr(st.Value, inside, enclosing, group, out)
		w.walkTarget(st.Target, inside, out)
	case *parser.SubtractStatement:
		w.walkExpr(st.Value, inside, enclosing, group, out)
		w.walkTarget(st.Target, inside, out)
	case *parser.RemoveStatement:
		w.walkExpr(st.Value, inside, enclosing, group, out)
		w.walkTarget(st.Target, inside, out)
	case *parser.GiveStatement:
		if st.Value != nil {
			w.walkExpr(st.Value, inside, enclosing, group, out)
		}
	case *parser.FailStatement:
		w.walkExpr(st.Message, inside, enclosing, group, out)
	case *parser.TryStatement:
		w.walkBlock(st.Body, inside, enclosing, group, out)
		inner := copyLocals(inside)
		inner[st.CatchName] = false
		w.walkStatements(st.Catch, inner, enclosing, group, out)
	case *parser.ExpectStatement:
		w.walkExpr(st.Value, inside, enclosing, group, out)
	case *parser.ExprStatement:
		w.walkExpr(st.Value, inside, enclosing, group, out)
	case *parser.BackgroundStatement:
		w.walkBlock(st.Body, inside, enclosing, group, out)
	case *parser.TogetherStatement:
		for _, branch := range st.Body {
			w.walkBlock([]parser.Statement{branch}, inside, enclosing, group, out)
		}
	case *parser.SendStatement:
		w.walkExpr(st.Value, inside, enclosing, group, out)
		w.walkExpr(st.Channel, inside, enclosing, group, out)
	case *parser.RedirectStatement:
		w.walkExpr(st.Target, inside, enclosing, group, out)
	case *parser.RouteStatement:
		inner := copyLocals(inside)
		for _, need := range st.Needs {
			inner[need.Name] = false
		}
		w.walkStatements(st.Body, inner, enclosing, group, out)
	case *parser.BeforeStatement:
		w.walkBlock(st.Body, inside, enclosing, group, out)
	case *parser.StartStatement:
		w.walkExpr(st.Port, inside, enclosing, group, out)
	case *parser.ServeStatement:
		w.walkExpr(st.Folder, inside, enclosing, group, out)
		w.walkExpr(st.At, inside, enclosing, group, out)
	}
}

func (w *walker) walkTarget(name string, inside map[string]bool, out *touchSet) {
	if w.external(name, inside) {
		out.read[name] = true
		out.write[name] = true
	}
}

func (w *walker) walkExpr(expr parser.Expression, inside, enclosing map[string]bool, group string, out *touchSet) {
	switch e := expr.(type) {
	case *parser.Variable:
		if w.external(e.Name, inside) {
			out.read[e.Name] = true
		}
	case *parser.Binary:
		w.walkExpr(e.Left, inside, enclosing, group, out)
		w.walkExpr(e.Right, inside, enclosing, group, out)
	case *parser.Unary:
		w.walkExpr(e.Value, inside, enclosing, group, out)
	case *parser.IsEmpty:
		w.walkExpr(e.Value, inside, enclosing, group, out)
	case *parser.ListLiteral:
		for _, item := range e.Items {
			w.walkExpr(item, inside, enclosing, group, out)
		}
	case *parser.MapLiteral:
		for _, pair := range e.Pairs {
			w.walkExpr(pair.Key, inside, enclosing, group, out)
			w.walkExpr(pair.Value, inside, enclosing, group, out)
		}
	case *parser.Index:
		w.walkExpr(e.Base, inside, enclosing, group, out)
		w.walkExpr(e.Index, inside, enclosing, group, out)
	case *parser.Property:
		w.walkExpr(e.Base, inside, enclosing, group, out)
		// A no-input method call: merge every method of that
		// name, conservatively, since the receiver group is a
		// type fact this syntactic walk does not track.
		for _, touches := range w.methodByName[e.Name] {
			out.merge(touches)
		}
	case *parser.Call:
		for _, arg := range e.Args {
			w.walkExpr(arg, inside, enclosing, group, out)
		}
		if touches, ok := w.taskTouches[e.Name]; ok {
			out.merge(touches)
		} else if group != "" {
			out.merge(w.methodTouch[group+"."+e.Name])
		}
	case *parser.MethodCall:
		w.walkExpr(e.Base, inside, enclosing, group, out)
		for _, arg := range e.Args {
			w.walkExpr(arg, inside, enclosing, group, out)
		}
		for _, touches := range w.methodByName[e.Name] {
			out.merge(touches)
		}
	case *parser.GroupConstruct:
		for _, field := range e.Fields {
			w.walkExpr(field.Value, inside, enclosing, group, out)
		}
	case *parser.StringLiteral:
		for _, part := range e.Parts {
			if part.Value != nil {
				w.walkExpr(part.Value, inside, enclosing, group, out)
			}
		}
	case *parser.Ask:
		w.walkExpr(e.Prompt, inside, enclosing, group, out)
	case *parser.Conversion:
		w.walkExpr(e.Value, inside, enclosing, group, out)
	case *parser.OrElse:
		w.walkExpr(e.Value, inside, enclosing, group, out)
		w.walkExpr(e.Fallback, inside, enclosing, group, out)
	case *parser.ModulePhrase:
		for _, arg := range e.Args {
			w.walkExpr(arg, inside, enclosing, group, out)
		}
	case *parser.ReceiveExpr:
		w.walkExpr(e.Channel, inside, enclosing, group, out)
	case *parser.ChannelExpr, *parser.WebHelperExpr:
		// No variable touches.
	}
}

// hasConcurrentWork reports whether any route, background or
// together block exists anywhere in the program, tasks included.
func hasConcurrentWork(statements []parser.Statement) bool {
	for _, stmt := range statements {
		switch st := stmt.(type) {
		case *parser.RouteStatement, *parser.BackgroundStatement, *parser.TogetherStatement:
			return true
		case *parser.TaskDecl:
			if hasConcurrentWork(st.Body) {
				return true
			}
		case *parser.IfStatement:
			for _, branch := range st.Branches {
				if hasConcurrentWork(branch.Body) {
					return true
				}
			}
			if hasConcurrentWork(st.Else) {
				return true
			}
		case *parser.CheckStatement:
			for _, arm := range st.Cases {
				if hasConcurrentWork(arm.Body) {
					return true
				}
			}
			if hasConcurrentWork(st.Else) {
				return true
			}
		case *parser.RepeatStatement:
			if hasConcurrentWork(st.Body) {
				return true
			}
		case *parser.ForRangeStatement:
			if hasConcurrentWork(st.Body) {
				return true
			}
		case *parser.ForEachStatement:
			if hasConcurrentWork(st.Body) {
				return true
			}
		case *parser.WhileStatement:
			if hasConcurrentWork(st.Body) {
				return true
			}
		case *parser.TryStatement:
			if hasConcurrentWork(st.Body) || hasConcurrentWork(st.Catch) {
				return true
			}
		case *parser.BeforeStatement:
			if hasConcurrentWork(st.Body) {
				return true
			}
		}
	}
	return false
}
