// Package checker is Tricks's strict type checker (spec 3.11).
//
// It walks the parsed program with block scopes, gives every
// expression a type, and reports mistakes in the friendly
// Where/What/Fix format at the exact .trx line. The results in
// Info are what the code generator uses, so generated Go always
// matches the types the checker proved.
//
// Types: number (Go int), decimal (float64), text (string),
// yes/no (bool), list of T, map K to V, a group such as User
// (Go struct), nothing, and "anything" for map values that mix
// types (Go any).
//
// Phase 4 (phase4.go) adds task and method signatures, group
// fields, failure handling rules (spec 3.11: a call that can fail
// must be in try, have or else, or be inside a task), conversions,
// ask, and use-module validation. Input and return types written
// in the program are used as-is; missing ones are inferred from
// how the task body and its callers use them, by checking the
// program again with what the first pass learned until the
// signatures stop changing. An input nothing else pins down is
// text, which is what say and interpolation suggest.
package checker

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/diag"
	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

// Kind identifies a Tricks type.
type Kind int

const (
	Unknown Kind = iota
	Number
	Decimal
	Text
	Bool // yes/no
	List
	Map
	Nothing
	Any     // a map value that mixes types
	Group   // a group value; Name holds the group name, e.g. User
	Time    // a moment in time (use time: now, today); Go time.Time
	Channel // a channel; Elem is the element type; Go chan T
)

// Type is one Tricks type. Elem is the list element type or the map
// value type; Key is the map key type; Name is the group name.
type Type struct {
	Kind Kind
	Elem *Type
	Key  *Type
	Name string
}

func simple(kind Kind) Type { return Type{Kind: kind} }

func listOf(elem Type) Type { return Type{Kind: List, Elem: &elem} }

func mapOf(key, value Type) Type { return Type{Kind: Map, Key: &key, Elem: &value} }

func groupType(name string) Type { return Type{Kind: Group, Name: name} }

// String names the type the way Tricks writes it, for error messages.
func (t Type) String() string {
	switch t.Kind {
	case Number:
		return "number"
	case Decimal:
		return "decimal"
	case Text:
		return "text"
	case Bool:
		return "yes/no"
	case List:
		return "list of " + t.Elem.String()
	case Map:
		return "map " + t.Key.String() + " to " + t.Elem.String()
	case Nothing:
		return "nothing"
	case Any:
		return "anything"
	case Group:
		return t.Name
	case Time:
		return "time"
	case Channel:
		return "channel of " + t.Elem.String()
	}
	return "unknown"
}

// GoType is the Go type this Tricks type compiles to.
func (t Type) GoType() string {
	switch t.Kind {
	case Number:
		return "int"
	case Decimal:
		return "float64"
	case Text:
		return "string"
	case Bool:
		return "bool"
	case List:
		return "[]" + t.Elem.GoType()
	case Map:
		return "map[" + t.Key.GoType() + "]" + t.Elem.GoType()
	case Group:
		return t.Name
	case Time:
		return "time.Time"
	case Channel:
		return "chan " + t.Elem.GoType()
	case Any, Nothing:
		return "any"
	}
	return "any"
}

func (t Type) isNumeric() bool { return t.Kind == Number || t.Kind == Decimal }

func equalTypes(a, b Type) bool {
	if a.Kind != b.Kind || a.Name != b.Name {
		return false
	}
	if (a.Elem == nil) != (b.Elem == nil) || (a.Key == nil) != (b.Key == nil) {
		return false
	}
	if a.Elem != nil && !equalTypes(*a.Elem, *b.Elem) {
		return false
	}
	if a.Key != nil && !equalTypes(*a.Key, *b.Key) {
		return false
	}
	return true
}

// Info is what the checker learned, for the code generator.
type Info struct {
	// File is the .trx file name, for runtime messages.
	File string
	// ExprTypes is the type of every expression in the program.
	ExprTypes map[parser.Expression]Type
	// Declares marks assignments that create a new variable (as
	// opposed to changing one from an outer block).
	Declares map[*parser.AssignStatement]bool
	// AssignTypes is the variable type of each assignment.
	AssignTypes map[*parser.AssignStatement]Type
	// KeepConst marks keep assignments Go can express as const.
	KeepConst map[*parser.AssignStatement]bool
	// TargetTypes is the variable type each add/subtract/remove
	// statement acts on.
	TargetTypes map[parser.Statement]Type

	// Phase 4: tasks, groups and failures.
	// Tasks and Methods hold every signature, with inferred types
	// resolved. Methods is keyed by group name, then method name.
	Tasks   map[string]*TaskSig
	Methods map[string]map[string]*TaskSig
	// Groups holds every group definition with resolved fields.
	Groups map[string]*GroupInfo
	// Uses lists the modules named by use lines, in order.
	Uses []string
	// CallSigs resolves each Call to its task or bare method.
	CallSigs map[*parser.Call]*TaskSig
	// MethodSigs resolves each MethodCall to its method.
	MethodSigs map[*parser.MethodCall]*TaskSig
	// Properties resolves each dot access: field, method or built-in.
	Properties map[*parser.Property]*PropertyInfo
	// CanFail marks expressions that can fail and so must be
	// handled (try, or else, or inside a task): calls to tasks
	// that can fail and conversions from text.
	CanFail map[parser.Expression]bool
	// BareFields resolves a bare field name inside a method, which
	// parses as a no-field group construction: give "[Name]".
	BareFields map[*parser.GroupConstruct]string
	// AssignFields marks assignments to a bare field in a method.
	AssignFields map[*parser.AssignStatement]string
	// FieldAssignTypes is the field type of each field assignment.
	FieldAssignTypes map[*parser.FieldAssignStatement]Type
	// CatchUsesProblem marks try statements whose catch reads the
	// problem name.
	CatchUsesProblem map[*parser.TryStatement]bool
	// ExpectFiles names the file each expect statement came from,
	// so a failed expectation points at the right file in a
	// multi-file program.
	ExpectFiles map[*parser.ExpectStatement]string
	// HoistedGlobals names top-level variables a task or method
	// reads or changes; codegen lifts those to package level.
	HoistedGlobals map[string]bool
	// GlobalTypes is the type of each top-level variable.
	GlobalTypes map[string]Type

	// Phase 5: web and concurrency.
	// Warnings are non-fatal diagnostics (spec 6.4), printed by
	// tricks check.
	Warnings []Warning
	// SharedVars names top-level variables that routes, background
	// or together blocks touch; the generator guards them with a
	// mutex. Keep constants and channels are never shared vars:
	// constants cannot change and channels are already safe.
	SharedVars map[string]bool
	// StatementShared marks statements whose generated code must
	// hold the shared mutex: a route or before block that touches
	// shared values, a background/together block, or a top-level
	// main statement in a program with concurrency.
	StatementShared map[parser.Statement]bool
	// NeedsUsed records which needs inputs each route actually
	// reads, so the generator can silence the rest.
	NeedsUsed map[*parser.RouteStatement]map[string]bool
	// HasWeb means the program registers routes or static files,
	// so the generator declares a mux.
	HasWeb bool
	// HasTUI means the program has a screen block, so the
	// generator builds a tui app.
	HasTUI bool
	// NeedsMutex means some generated code locks shared values.
	NeedsMutex bool
}

// symbol is one variable in a scope.
type symbol struct {
	name    string
	typ     Type
	keep    bool
	loopVar bool // loop variables may go unused
	read    bool
	line    int
	column  int

	// Phase 4 additions.
	exemptUnused       bool       // inputs and catch problem may go unused
	field              string     // bare receiver field name, inside a method
	infer              *inferSlot // set while the type is still being inferred
	global             bool       // a top-level variable
	declared           bool       // global: its declaring line has been checked
	referencedFromTask bool       // global: a task/method reads or changes it
	referencedFromWeb  bool       // global: a route/background/together reads or changes it
}

// scope is one block's variables, linked to the enclosing block.
type scope struct {
	parent *scope
	vars   map[string]*symbol
	order  []*symbol
}

func newScope(parent *scope) *scope {
	return &scope{parent: parent, vars: map[string]*symbol{}}
}

func (s *scope) lookup(name string) *symbol {
	for cur := s; cur != nil; cur = cur.parent {
		if sym, ok := cur.vars[name]; ok {
			return sym
		}
	}
	return nil
}

func (s *scope) visibleNames() []string {
	seen := map[string]bool{}
	var names []string
	for cur := s; cur != nil; cur = cur.parent {
		for name := range cur.vars {
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	sort.Strings(names)
	return names
}

type checker struct {
	file      string
	source    string
	program   *parser.Program
	info      *Info
	loopDepth int

	// Phase 4 state, rebuilt on every inference pass.
	preset        *presetState
	groups        map[string]*GroupInfo
	groupOrder    []string
	tasks         map[string]*taskSig
	methods       map[string]map[string]*taskSig
	uses          map[string]bool
	libs          map[string]bool            // installed Tiki libraries (use <lib>)
	nativeAPIs    map[string]string          // api.trx path -> native library name
	fileUses      map[string]map[string]bool // use lines per file
	declFiles     map[string]string          // declaration name -> file, for duplicates
	globalScope   *scope
	currentTask   *taskSig // the task/method being checked; nil in main
	receiverGroup string   // group of the method being checked
	tryDepth      int      // inside a try block (failures are caught)
	orElseDepth   int      // inside the value side of or else
	inMainTop     bool     // checking a top-level main statement
	allowVoidTop  bool     // the next call may give nothing (a statement)

	// Phase 5 state, rebuilt on every inference pass.
	inRoute      bool            // inside a route or before body
	inBefore     bool            // inside before every request
	routeParams  map[string]bool // [param] names of the current route
	inBackground int             // inside background blocks
	inTogether   int             // inside together blocks
	routeShapes  map[string]*parser.RouteStatement
	serveAts     map[string]bool
	startSeen    bool
	beforeSeen   bool
	routeCount   int
	serveCount   int
	firstRoute   *parser.RouteStatement

	// TUI state, rebuilt on every inference pass.
	inTUIHandler int // inside an on key/select/submit handler
	screenSeen   bool
	screenStmt   *parser.ScreenStatement
	tuiStartSeen bool
	tuiStartStmt *parser.StartScreenStatement
	onKeys       map[string]*parser.HandlerStatement
	onSelectSeen bool
	onSubmitSeen bool
	// componentDecls are the copied component declarations
	// (component sidebar ...) by kind, collected before main
	// is checked so usages resolve their defaults.
	componentDecls map[string]*parser.ComponentDeclStatement
}

func newChecker(file, source string, program *parser.Program, preset *presetState, libs map[string]bool, nativeAPIs map[string]string) *checker {
	return &checker{
		file:    file,
		source:  source,
		program: program,
		preset:  preset,
		info: &Info{
			File:             file,
			ExprTypes:        map[parser.Expression]Type{},
			Declares:         map[*parser.AssignStatement]bool{},
			AssignTypes:      map[*parser.AssignStatement]Type{},
			KeepConst:        map[*parser.AssignStatement]bool{},
			TargetTypes:      map[parser.Statement]Type{},
			Tasks:            map[string]*TaskSig{},
			Methods:          map[string]map[string]*TaskSig{},
			Groups:           map[string]*GroupInfo{},
			CallSigs:         map[*parser.Call]*TaskSig{},
			MethodSigs:       map[*parser.MethodCall]*TaskSig{},
			Properties:       map[*parser.Property]*PropertyInfo{},
			CanFail:          map[parser.Expression]bool{},
			BareFields:       map[*parser.GroupConstruct]string{},
			AssignFields:     map[*parser.AssignStatement]string{},
			FieldAssignTypes: map[*parser.FieldAssignStatement]Type{},
			CatchUsesProblem: map[*parser.TryStatement]bool{},
			ExpectFiles:      map[*parser.ExpectStatement]string{},
			HoistedGlobals:   map[string]bool{},
			GlobalTypes:      map[string]Type{},
			SharedVars:       map[string]bool{},
			StatementShared:  map[parser.Statement]bool{},
			NeedsUsed:        map[*parser.RouteStatement]map[string]bool{},
		},
		groups:         map[string]*GroupInfo{},
		tasks:          map[string]*taskSig{},
		methods:        map[string]map[string]*taskSig{},
		uses:           map[string]bool{},
		libs:           libs,
		nativeAPIs:     nativeAPIs,
		fileUses:       map[string]map[string]bool{},
		declFiles:      map[string]string{},
		routeShapes:    map[string]*parser.RouteStatement{},
		serveAts:       map[string]bool{},
		onKeys:         map[string]*parser.HandlerStatement{},
		componentDecls: map[string]*parser.ComponentDeclStatement{},
	}
}

// Check type-checks program. On success it returns the Info the code
// generator needs; on failure a friendly *diag.Error at the line of
// the mistake, with a fix.
//
// Missing input/return types are inferred: the program is checked,
// what was learned about signatures and top-level variables is fed
// back in, and it is checked again until nothing changes. The last
// pass is strict, with every type resolved.
func Check(file, source string, program *parser.Program) (*Info, error) {
	return CheckWithLibs(file, source, program, nil)
}

// CheckWithLibs is Check for a program that uses installed Tiki
// libraries: use <lib> is accepted for each name in libs, whose
// declaration files the runner has already joined into program.
func CheckWithLibs(file, source string, program *parser.Program, libs []string) (*Info, error) {
	return CheckWithNativeLibs(file, source, program, libs, nil)
}

// CheckWithNativeLibs is CheckWithLibs for a program that also
// uses native Tiki libraries: native declarations are accepted
// only in each library's api.trx, and their signatures are
// validated against the Go bridge type mapping.
func CheckWithNativeLibs(file, source string, program *parser.Program, libs []string, native []NativeLib) (*Info, error) {
	libSet := map[string]bool{}
	for _, lib := range libs {
		libSet[lib] = true
	}
	nativeAPIs := map[string]string{}
	for _, lib := range native {
		libSet[lib.Name] = true
		nativeAPIs[lib.APIFile] = lib.Name
	}
	var preset *presetState
	var lastErr error
	for pass := 0; pass < 6; pass++ {
		c := newChecker(file, source, program, preset, libSet, nativeAPIs)
		collected, changed, err := c.run()
		if err == nil && !changed {
			return c.info, nil
		}
		lastErr = err
		if !changed {
			break
		}
		preset = collected
		if err == nil && pass == 5 {
			return c.info, nil
		}
	}
	return nil, lastErr
}

func (c *checker) errorAt(line, column int, what, fix string) error {
	return diag.New(c.file, c.source, line, column, what, fix)
}

func (c *checker) errorExpr(expr parser.Expression, what, fix string) error {
	line, column := posOf(expr)
	return c.errorAt(line, column, what, fix)
}

// setFile points error reporting at the file a top-level
// statement came from. Everything inside the statement (a task
// body, a group default) is in that same file.
func (c *checker) setFile(stmt parser.Statement) {
	file := c.program.FileOf(stmt)
	if file.Name != "" {
		c.file = file.Name
	}
	if file.Source != "" {
		c.source = file.Source
	}
}

func posOf(expr parser.Expression) (int, int) {
	switch e := expr.(type) {
	case *parser.NumberLiteral:
		return e.Line, e.Column
	case *parser.StringLiteral:
		return e.Line, e.Column
	case *parser.BoolLiteral:
		return e.Line, e.Column
	case *parser.NothingLiteral:
		return e.Line, e.Column
	case *parser.Variable:
		return e.Line, e.Column
	case *parser.Binary:
		return e.Line, e.Column
	case *parser.Unary:
		return e.Line, e.Column
	case *parser.IsEmpty:
		return e.Line, e.Column
	case *parser.ListLiteral:
		return e.Line, e.Column
	case *parser.MapLiteral:
		return e.Line, e.Column
	case *parser.Index:
		return e.Line, e.Column
	case *parser.Property:
		return e.Line, e.Column
	case *parser.Call:
		return e.Line, e.Column
	case *parser.MethodCall:
		return e.Line, e.Column
	case *parser.GroupConstruct:
		return e.Line, e.Column
	case *parser.Ask:
		return e.Line, e.Column
	case *parser.Conversion:
		return e.Line, e.Column
	case *parser.OrElse:
		return e.Line, e.Column
	case *parser.ModulePhrase:
		return e.Line, e.Column
	case *parser.ChannelExpr:
		return e.Line, e.Column
	case *parser.ReceiveExpr:
		return e.Line, e.Column
	case *parser.WebHelperExpr:
		return e.Line, e.Column
	}
	return 1, 1
}

// checkBlock checks statements in a fresh child scope, then reports
// variables created in that block but never read (spec 3.1).
func (c *checker) checkBlock(statements []parser.Statement, parent *scope) error {
	child := newScope(parent)
	saved := c.inMainTop
	c.inMainTop = false
	err := c.checkStatements(statements, child)
	c.inMainTop = saved
	if err != nil {
		return err
	}
	return c.checkUnused(child)
}

func (c *checker) checkUnused(s *scope) error {
	for _, sym := range s.order {
		if !sym.read && !sym.loopVar && !sym.exemptUnused {
			return c.errorAt(sym.line, sym.column,
				fmt.Sprintf("The variable %q is created but never used.", sym.name),
				fmt.Sprintf("Use it, like say %s, or remove this line. This check catches spelling mistakes.", sym.name))
		}
	}
	return nil
}

func (c *checker) checkStatements(statements []parser.Statement, s *scope) error {
	for _, stmt := range statements {
		if err := c.checkStatement(stmt, s); err != nil {
			return err
		}
	}
	return nil
}

func (c *checker) checkStatement(stmt parser.Statement, s *scope) error {
	if handled, err := c.checkPhase4Statement(stmt, s); handled {
		return err
	}
	switch st := stmt.(type) {
	case *parser.SayStatement:
		_, err := c.checkExpr(st.Value, s)
		return err
	case *parser.AssignStatement:
		return c.checkAssign(st, s)
	case *parser.IndexAssignStatement:
		return c.checkIndexAssign(st, s)
	case *parser.IfStatement:
		for _, branch := range st.Branches {
			if err := c.checkCondition(branch.Cond, s, "if"); err != nil {
				return err
			}
			if err := c.checkBlock(branch.Body, s); err != nil {
				return err
			}
		}
		if st.Else != nil {
			return c.checkBlock(st.Else, s)
		}
		return nil
	case *parser.CheckStatement:
		return c.checkCheck(st, s)
	case *parser.RepeatStatement:
		count, err := c.checkExpr(st.Count, s)
		if err != nil {
			return err
		}
		if count.typ.Kind == Unknown {
			count.slot.suggest(simple(Number))
		} else if count.typ.Kind != Number {
			return c.errorExpr(st.Count,
				fmt.Sprintf("repeat needs a whole number of times, but this is %s.", count.typ),
				"Write it like: repeat 3")
		}
		return c.checkLoopBody(st.Body, s)
	case *parser.ForRangeStatement:
		for _, bound := range []parser.Expression{st.From, st.To} {
			b, err := c.checkExpr(bound, s)
			if err != nil {
				return err
			}
			if b.typ.Kind == Unknown {
				b.slot.suggest(simple(Number))
			} else if b.typ.Kind != Number {
				return c.errorExpr(bound,
					fmt.Sprintf("A counting loop needs whole numbers, but this is %s.", b.typ),
					"Write it like: for n in 1 to 5")
			}
		}
		loopScope := newScope(s)
		c.declareLoopVar(loopScope, st.Name, simple(Number), st.Line, st.Column)
		return c.checkLoopBodyIn(st.Body, loopScope)
	case *parser.ForEachStatement:
		return c.checkForEach(st, s)
	case *parser.WhileStatement:
		if err := c.checkCondition(st.Cond, s, "while"); err != nil {
			return err
		}
		return c.checkLoopBody(st.Body, s)
	case *parser.StopStatement:
		if c.loopDepth == 0 {
			return c.errorAt(st.Line, st.Column,
				"stop only works inside a loop.",
				"Move it inside a repeat, for or while block, or remove it.")
		}
		return nil
	case *parser.SkipStatement:
		if c.loopDepth == 0 {
			return c.errorAt(st.Line, st.Column,
				"skip only works inside a loop.",
				"Move it inside a repeat, for or while block, or remove it.")
		}
		return nil
	case *parser.AddStatement:
		return c.checkAddSubtract(st, st.Value, st.Target, st.Line, st.Column, s, true)
	case *parser.SubtractStatement:
		return c.checkAddSubtract(st, st.Value, st.Target, st.Line, st.Column, s, false)
	case *parser.RemoveStatement:
		return c.checkRemove(st, s)
	}
	return fmt.Errorf("tricks bug: checker does not know statement type %T", stmt)
}

func (c *checker) checkLoopBody(body []parser.Statement, s *scope) error {
	return c.checkLoopBodyIn(body, newScope(s))
}

func (c *checker) checkLoopBodyIn(body []parser.Statement, loopScope *scope) error {
	c.loopDepth++
	saved := c.inMainTop
	c.inMainTop = false
	err := c.checkStatements(body, loopScope)
	c.inMainTop = saved
	c.loopDepth--
	if err != nil {
		return err
	}
	return c.checkUnused(loopScope)
}

func (c *checker) declareLoopVar(s *scope, name string, typ Type, line, column int) {
	sym := &symbol{name: name, typ: typ, loopVar: true, line: line, column: column}
	s.vars[name] = sym
	s.order = append(s.order, sym)
}

func (c *checker) checkCondition(cond parser.Expression, s *scope, word string) error {
	result, err := c.checkExpr(cond, s)
	if err != nil {
		return err
	}
	if result.typ.Kind == Unknown {
		result.slot.suggest(simple(Bool))
		return nil
	}
	if result.typ.Kind != Bool {
		return c.errorExpr(cond,
			fmt.Sprintf("The %s condition must be yes or no, but this is %s.", word, result.typ),
			"Compare it with something, like: if age >= 18, or check it with is empty.")
	}
	return nil
}

func (c *checker) checkCheck(st *parser.CheckStatement, s *scope) error {
	subject, err := c.checkExpr(st.Subject, s)
	if err != nil {
		return err
	}
	switch subject.typ.Kind {
	case Number, Decimal, Text, Bool, Unknown:
	default:
		return c.errorExpr(st.Subject,
			fmt.Sprintf("check works on a number, decimal, text or yes/no value, but this is %s.", subject.typ),
			"Check one simple value, like: check role")
	}
	for _, arm := range st.Cases {
		value, err := c.checkExpr(arm.Value, s)
		if err != nil {
			return err
		}
		if err := c.checkComparable(subject, value, arm.Value); err != nil {
			return err
		}
		if err := c.checkBlock(arm.Body, s); err != nil {
			return err
		}
	}
	if st.Else != nil {
		return c.checkBlock(st.Else, s)
	}
	return nil
}

func (c *checker) checkForEach(st *parser.ForEachStatement, s *scope) error {
	iterable, err := c.checkExpr(st.Iterable, s)
	if err != nil {
		return err
	}
	loopScope := newScope(s)
	switch iterable.typ.Kind {
	case Unknown:
		c.declareLoopVar(loopScope, st.Name, simple(Unknown), st.Line, st.Column)
		if st.SecondName != "" {
			c.declareLoopVar(loopScope, st.SecondName, simple(Unknown), st.Line, st.Column)
		}
	case List:
		if st.SecondName != "" {
			return c.errorAt(st.Line, st.Column,
				"A list loop takes one name, not two.",
				fmt.Sprintf("Write it like: for %s in %s", st.Name, exprName(st.Iterable)))
		}
		c.declareLoopVar(loopScope, st.Name, *iterable.typ.Elem, st.Line, st.Column)
	case Map:
		if st.SecondName == "" {
			return c.errorAt(st.Line, st.Column,
				"A map loop takes two names: the key and the value.",
				fmt.Sprintf("Write it like: for key, value in %s", exprName(st.Iterable)))
		}
		c.declareLoopVar(loopScope, st.Name, *iterable.typ.Key, st.Line, st.Column)
		c.declareLoopVar(loopScope, st.SecondName, *iterable.typ.Elem, st.Line, st.Column)
	default:
		return c.errorExpr(st.Iterable,
			fmt.Sprintf("for can only walk through a list or a map, but this is %s.", iterable.typ),
			"Loop over a list, like: for fruit in fruits, or count with: for n in 1 to 5")
	}
	return c.checkLoopBodyIn(st.Body, loopScope)
}

func exprName(expr parser.Expression) string {
	if v, ok := expr.(*parser.Variable); ok {
		return v.Name
	}
	return "the list"
}

// typeFromName resolves a written type word.
func (c *checker) typeFromName(name string, line, column int) (Type, error) {
	return c.resolveTypeRef(&parser.TypeRef{Name: name, Line: line, Column: column})
}

// assignable reports whether a value of the given result can be
// stored in a variable of target type. Plain whole-number literals
// adapt to decimal (spec 3.11).
func assignable(target Type, value exprResult) bool {
	if equalTypes(target, value.typ) {
		return true
	}
	if target.Kind == Decimal && value.typ.Kind == Number && value.plainNumber {
		return true
	}
	if target.Kind == Any || target.Kind == Unknown || value.typ.Kind == Unknown {
		return true
	}
	return false
}

func (c *checker) checkAssign(st *parser.AssignStatement, s *scope) error {
	// A bare field assignment inside a method: Name = new_name.
	if isCapitalName(st.Name) && c.receiverGroup != "" {
		if group := c.groups[c.receiverGroup]; group != nil {
			if field := group.Field(st.Name); field != nil {
				value, err := c.checkExpr(st.Value, s)
				if err != nil {
					return err
				}
				if !assignable(field.Type, value) {
					return c.errorExpr(st.Value,
						fmt.Sprintf("The field %s is %s, but this value is %s.", field.Name, field.Type, value.typ),
						fmt.Sprintf("Give %s a %s value.", field.Name, field.Type))
				}
				if sym := s.lookup(st.Name); sym != nil {
					sym.read = true
				}
				c.info.Declares[st] = false
				c.info.AssignTypes[st] = field.Type
				c.info.AssignFields[st] = field.Name
				return nil
			}
		}
	}
	if isCapitalName(st.Name) {
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("Variable names start with a small letter, but %q starts with a capital. Capitals are for groups and their fields.", st.Name),
			fmt.Sprintf("Write it like: %s = value, or build a group value like: item = %s ...", strings.ToLower(st.Name[:1])+st.Name[1:], st.Name))
	}
	if _, isTask := c.tasks[st.Name]; isTask {
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("%q is already the name of a task, so it cannot also be a variable.", st.Name),
			"Rename the variable or the task.")
	}

	value, err := c.checkExpr(st.Value, s)
	if err != nil {
		return err
	}
	var annotated *Type
	if st.Type != nil {
		t, err := c.resolveTypeRef(st.Type)
		if err != nil {
			return err
		}
		annotated = &t
	} else if st.TypeName != "" {
		t, err := c.typeFromName(st.TypeName, st.Line, st.Column)
		if err != nil {
			return err
		}
		annotated = &t
	}

	existing := s.lookup(st.Name)
	// A top-level variable first assigned here is being declared,
	// even though tasks could already see its name. Inside a block
	// in main, an undeclared top-level name is a new local instead,
	// exactly as in Phase 3.
	if existing != nil && existing.global && !existing.declared && c.currentTask == nil && !c.inMainTop &&
		!c.inRoute && c.inBackground == 0 && c.inTogether == 0 && c.inTUIHandler == 0 {
		existing = nil
	}
	if existing != nil {
		declaringGlobal := existing.global && !existing.declared && c.currentTask == nil && c.inMainTop
		c.info.Declares[st] = declaringGlobal
		varType := existing.typ
		if varType.Kind == Unknown {
			// Still being inferred: an earlier hint or this
			// assignment pins it down.
			switch {
			case annotated != nil:
				varType = *annotated
			case existing.infer != nil && existing.infer.hint != nil:
				varType = *existing.infer.hint
			default:
				varType = value.typ
			}
			existing.infer.suggest(varType)
		}
		c.info.AssignTypes[st] = varType
		if declaringGlobal {
			existing.declared = true
			existing.line, existing.column = st.Line, st.Column
			if st.Keep && isConstantExpr(st.Value) {
				c.info.KeepConst[st] = true
			}
		} else if existing.keep || st.Keep {
			return c.errorAt(st.Line, st.Column,
				fmt.Sprintf("%q is a keep value, so it cannot be changed.", st.Name),
				"Use a different name for the new value, or remove keep from its first line.")
		}
		if annotated != nil && existing.typ.Kind != Unknown && !equalTypes(*annotated, existing.typ) {
			return c.errorAt(st.Line, st.Column,
				fmt.Sprintf("%q is already %s, so it cannot become %s.", st.Name, existing.typ, *annotated),
				"A variable keeps the type it was first given. Use a new name for a different type.")
		}
		if value.typ.Kind == Nothing {
			if declaringGlobal && annotated != nil {
				return nil
			}
			return c.errorExpr(st.Value,
				fmt.Sprintf("%q is %s, so it cannot be set to nothing.", st.Name, varType),
				"Give it a real default value instead, like 0 or \"\".")
		}
		if !assignable(varType, value) {
			return c.typeChangeError(st, varType, value.typ)
		}
		if value.slot != nil {
			value.slot.suggest(varType)
		}
		if existing.global && c.currentTask != nil {
			existing.referencedFromTask = true
			existing.read = true
		}
		if existing.global && (c.inRoute || c.inBackground > 0 || c.inTogether > 0 || c.inTUIHandler > 0) {
			existing.referencedFromWeb = true
			existing.read = true
			if varType.Kind == Channel && !declaringGlobal {
				return c.errorAt(st.Line, st.Column,
					fmt.Sprintf("The channel %q cannot be changed inside a route, handler, background or together block, because other work may already be using it.", st.Name),
					"Create the channel once before the routes and background work, and send values through it instead.")
			}
		}
		return nil
	}

	// A new name is local to this block.
	if value.typ.Kind == Nothing && annotated == nil {
		return c.errorExpr(st.Value,
			fmt.Sprintf("%q needs a starting value, not nothing.", st.Name),
			"Give it a real starting value, like 0, \"\" or no.")
	}
	varType := value.typ
	if annotated != nil {
		varType = *annotated
		if value.typ.Kind != Nothing && !assignable(varType, value) {
			return c.errorExpr(st.Value,
				fmt.Sprintf("This value is %s, but %q was declared as %s.", value.typ, st.Name, varType),
				fmt.Sprintf("Give %q a %s value, or change the type word.", st.Name, varType))
		}
		if value.slot != nil {
			value.slot.suggest(varType)
		}
	}
	sym := &symbol{name: st.Name, typ: varType, keep: st.Keep, line: st.Line, column: st.Column}
	if varType.Kind == Unknown {
		sym.infer = value.slot
		if sym.infer == nil {
			sym.infer = &inferSlot{}
		}
	}
	s.vars[st.Name] = sym
	s.order = append(s.order, sym)
	c.info.Declares[st] = true
	c.info.AssignTypes[st] = varType
	if st.Keep && isConstantExpr(st.Value) {
		c.info.KeepConst[st] = true
	}
	return nil
}

func (c *checker) typeChangeError(st *parser.AssignStatement, old, new Type) error {
	fix := "A variable keeps the type it was first given. Use a new name for a different type."
	if old.Kind == Decimal && new.Kind == Number {
		fix = "This variable is decimal. Write the value with a decimal point, like 2.0, or use a new name."
	}
	if old.Kind == Number && new.Kind == Decimal {
		fix = "This variable is a whole number, and / always gives a decimal. Store the result in a new name."
	}
	return c.errorExpr(st.Value,
		fmt.Sprintf("%q is %s, so it cannot be given %s. A variable's type cannot change.", st.Name, old, new),
		fix)
}

// isConstantExpr reports whether Go can write this as a const.
func isConstantExpr(expr parser.Expression) bool {
	switch e := expr.(type) {
	case *parser.NumberLiteral, *parser.StringLiteral, *parser.BoolLiteral:
		if s, ok := expr.(*parser.StringLiteral); ok {
			for _, part := range s.Parts {
				if part.Value != nil {
					return false
				}
			}
		}
		return true
	case *parser.Unary:
		return e.Op == "-" && isConstantExpr(e.Value)
	case *parser.Binary:
		switch e.Op {
		case "+", "-", "*", "/":
			return isConstantExpr(e.Left) && isConstantExpr(e.Right)
		}
	}
	return false
}

func (c *checker) lookupTarget(name string, line, column int, s *scope) (*symbol, error) {
	sym := s.lookup(name)
	if sym == nil {
		return nil, c.unknownVariable(name, line, column, s)
	}
	if sym.global && !sym.declared && c.currentTask == nil && !c.inRoute &&
		c.inBackground == 0 && c.inTogether == 0 && c.inTUIHandler == 0 {
		return nil, c.unknownVariable(name, line, column, s)
	}
	sym.read = true
	if sym.global && c.currentTask != nil {
		sym.referencedFromTask = true
	}
	if sym.global && (c.inRoute || c.inBackground > 0 || c.inTogether > 0 || c.inTUIHandler > 0) {
		sym.referencedFromWeb = true
	}
	if sym.keep {
		return nil, c.errorAt(line, column,
			fmt.Sprintf("%q is a keep value, so it cannot be changed.", name),
			"Use a different name for the changing value, or remove keep from its first line.")
	}
	return sym, nil
}

func (c *checker) unknownVariable(name string, line, column int, s *scope) error {
	fix := fmt.Sprintf("Create it first on an earlier line, like: %s = 16", name)
	if suggestion := closestName(name, s.visibleNames()); suggestion != "" && suggestion != name {
		fix = fmt.Sprintf("Did you mean %q? Check the spelling, or create %q first on an earlier line.", suggestion, name)
	}
	return c.errorAt(line, column,
		fmt.Sprintf("I don't know a variable called %q yet.", name), fix)
}

func (c *checker) checkIndexAssign(st *parser.IndexAssignStatement, s *scope) error {
	baseVar, ok := st.Target.Base.(*parser.Variable)
	if !ok {
		return c.errorExpr(st.Target.Base,
			"Only a named list or map can be changed one entry at a time.",
			"Put the list or map in a variable first, then set an entry, like: capitals[\"France\"] = \"Paris\"")
	}
	sym, err := c.lookupTarget(baseVar.Name, baseVar.Line, baseVar.Column, s)
	if err != nil {
		return err
	}
	c.info.ExprTypes[st.Target.Base] = sym.typ
	index, err := c.checkExpr(st.Target.Index, s)
	if err != nil {
		return err
	}
	value, err := c.checkExpr(st.Value, s)
	if err != nil {
		return err
	}
	switch sym.typ.Kind {
	case Unknown:
		c.info.ExprTypes[st.Target] = simple(Unknown)
		return nil
	case List:
		if err := c.checkListIndex(st.Target, index); err != nil {
			return err
		}
		if !assignable(*sym.typ.Elem, value) {
			return c.errorExpr(st.Value,
				fmt.Sprintf("This list holds %s values, but this value is %s.", sym.typ.Elem, value.typ),
				fmt.Sprintf("Give it a %s value to match the rest of the list.", sym.typ.Elem))
		}
		c.info.ExprTypes[st.Target] = *sym.typ.Elem
	case Map:
		if !assignable(*sym.typ.Key, index) {
			return c.errorExpr(st.Target.Index,
				fmt.Sprintf("This map's keys are %s, but this key is %s.", sym.typ.Key, index.typ),
				fmt.Sprintf("Use a %s key, like the other entries.", sym.typ.Key))
		}
		if sym.typ.Elem.Kind != Any && !assignable(*sym.typ.Elem, value) {
			return c.errorExpr(st.Value,
				fmt.Sprintf("This map holds %s values, but this value is %s.", sym.typ.Elem, value.typ),
				fmt.Sprintf("Give it a %s value to match the rest of the map.", sym.typ.Elem))
		}
		c.info.ExprTypes[st.Target] = *sym.typ.Elem
	default:
		return c.errorExpr(st.Target.Base,
			fmt.Sprintf("%q is %s, so it has no entries to set.", baseVar.Name, sym.typ),
			"Only lists and maps have entries, like: capitals[\"France\"] = \"Paris\"")
	}
	return nil
}

func (c *checker) checkListIndex(indexExpr *parser.Index, index exprResult) error {
	if index.typ.Kind == Unknown {
		index.slot.suggest(simple(Number))
		return nil
	}
	if index.typ.Kind != Number {
		return c.errorExpr(indexExpr.Index,
			fmt.Sprintf("A list position must be a whole number, but this is %s.", index.typ),
			"Positions start at 1, like: tasks[1] is the first item.")
	}
	if n, ok := literalNumber(indexExpr.Index); ok && n <= 0 {
		return c.errorExpr(indexExpr.Index,
			fmt.Sprintf("List positions start at 1, so position %s does not exist.", formatLiteral(n)),
			"Use 1 for the first item, 2 for the second, and so on.")
	}
	return nil
}

func (c *checker) checkAddSubtract(stmt parser.Statement, valueExpr parser.Expression, target string, line, column int, s *scope, isAdd bool) error {
	verb := "add"
	if !isAdd {
		verb = "subtract"
	}
	sym, err := c.lookupTarget(target, line, column, s)
	if err != nil {
		return err
	}
	c.info.TargetTypes[stmt] = sym.typ
	value, err := c.checkExpr(valueExpr, s)
	if err != nil {
		return err
	}
	switch sym.typ.Kind {
	case Unknown:
		if isAdd && value.typ.Kind == Text {
			sym.infer.suggest(simple(Text))
		} else if value.typ.isNumeric() {
			sym.infer.suggest(value.typ)
		} else if value.typ.Kind != Unknown {
			sym.infer.suggest(listOf(value.typ))
		}
		return nil
	case Number, Decimal:
		if value.typ.Kind == Unknown {
			value.slot.suggest(sym.typ)
			return nil
		}
		if !value.typ.isNumeric() {
			return c.errorExpr(valueExpr,
				fmt.Sprintf("%q is %s, so %s needs a number, but this is %s.", target, sym.typ, verb, value.typ),
				fmt.Sprintf("Write it like: %s 1 %s %s", verb, map[bool]string{true: "to", false: "from"}[isAdd], target))
		}
		if sym.typ.Kind != value.typ.Kind && !value.plainNumber {
			return c.mixedNumberError(valueExpr, sym.typ, value.typ)
		}
		if sym.typ.Kind == Number && value.typ.Kind == Decimal {
			return c.errorExpr(valueExpr,
				fmt.Sprintf("%q is a whole number, so %s cannot use a decimal value.", target, verb),
				"Use a whole number here, or make the variable decimal from the start.")
		}
		return nil
	case List:
		if !isAdd {
			return c.errorAt(line, column,
				"subtract does not work on a list.",
				"To take an item out of a list use remove, like: remove \"Buy milk\" from tasks")
		}
		if !assignable(*sym.typ.Elem, value) {
			return c.errorExpr(valueExpr,
				fmt.Sprintf("This list holds %s values, but this value is %s.", sym.typ.Elem, value.typ),
				fmt.Sprintf("Add a %s value to match the rest of the list.", sym.typ.Elem))
		}
		return nil
	case Text:
		if !isAdd {
			return c.errorAt(line, column,
				"subtract does not work on text.",
				"Only numbers can be subtracted from. To join text, use add with more text.")
		}
		if value.typ.Kind == Unknown {
			value.slot.suggest(simple(Text))
			return nil
		}
		if value.typ.Kind != Text {
			return c.errorExpr(valueExpr,
				fmt.Sprintf("%q is text, so add needs more text, but this is %s.", target, value.typ),
				"Put the value inside the text instead, like: say \"Age: [age]\"")
		}
		return nil
	default:
		return c.errorAt(line, column,
			fmt.Sprintf("%s does not work on %s, which is %s.", verb, target, sym.typ),
			"add works on numbers, text and lists; subtract works on numbers.")
	}
}

func (c *checker) checkRemove(st *parser.RemoveStatement, s *scope) error {
	sym, err := c.lookupTarget(st.Target, st.Line, st.Column, s)
	if err != nil {
		return err
	}
	c.info.TargetTypes[st] = sym.typ
	value, err := c.checkExpr(st.Value, s)
	if err != nil {
		return err
	}
	switch sym.typ.Kind {
	case Unknown:
		return nil
	case List:
		if !assignable(*sym.typ.Elem, value) {
			return c.errorExpr(st.Value,
				fmt.Sprintf("This list holds %s values, but this value is %s.", sym.typ.Elem, value.typ),
				fmt.Sprintf("Remove a %s value, matching the items in the list.", sym.typ.Elem))
		}
		return nil
	case Map:
		if !assignable(*sym.typ.Key, value) {
			return c.errorExpr(st.Value,
				fmt.Sprintf("This map's keys are %s, but this key is %s.", sym.typ.Key, value.typ),
				fmt.Sprintf("Remove by a %s key, like the other entries.", sym.typ.Key))
		}
		return nil
	default:
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("remove only works on a list or a map, but %q is %s.", st.Target, sym.typ),
			"Write it like: remove \"Buy milk\" from tasks")
	}
}

// exprResult is a checked expression's type. plainNumber means the
// expression is built only from number literals, so it adapts to
// whole-number or decimal surroundings (spec 3.11).
type exprResult struct {
	typ         Type
	plainNumber bool
	slot        *inferSlot // set when typ is Unknown and still inferring
	void        bool       // a call that gives nothing
}

func (c *checker) record(expr parser.Expression, result exprResult) exprResult {
	if result.typ.Kind == Unknown && result.slot != nil && result.slot.hint != nil {
		result.typ = *result.slot.hint
	}
	c.info.ExprTypes[expr] = result.typ
	return result
}

func (c *checker) checkExpr(expr parser.Expression, s *scope) (exprResult, error) {
	switch e := expr.(type) {
	case *parser.NumberLiteral:
		if !e.IsDecimal {
			if _, err := strconv.ParseInt(e.Literal, 10, 64); err != nil {
				return exprResult{}, c.errorExpr(expr,
					"This whole number is too large for Tricks to hold exactly.",
					"Use a smaller whole number (up to 9223372036854775807), or a decimal like 9999999999999999999999.5 if an approximate value is fine.")
			}
		}
		if e.IsDecimal {
			return c.record(expr, exprResult{typ: simple(Decimal), plainNumber: true}), nil
		}
		return c.record(expr, exprResult{typ: simple(Number), plainNumber: true}), nil
	case *parser.StringLiteral:
		for _, part := range e.Parts {
			if part.Value != nil {
				if _, err := c.checkExpr(part.Value, s); err != nil {
					return exprResult{}, err
				}
			}
		}
		return c.record(expr, exprResult{typ: simple(Text)}), nil
	case *parser.BoolLiteral:
		return c.record(expr, exprResult{typ: simple(Bool)}), nil
	case *parser.NothingLiteral:
		return c.record(expr, exprResult{typ: simple(Nothing)}), nil
	case *parser.Variable:
		sym := s.lookup(e.Name)
		if sym == nil || (sym.global && !sym.declared && c.currentTask == nil && !c.inRoute &&
			c.inBackground == 0 && c.inTogether == 0 && c.inTUIHandler == 0) {
			return exprResult{}, c.unknownVariable(e.Name, e.Line, e.Column, s)
		}
		sym.read = true
		if sym.global && c.currentTask != nil {
			sym.referencedFromTask = true
		}
		if sym.global && (c.inRoute || c.inBackground > 0 || c.inTogether > 0 || c.inTUIHandler > 0) {
			sym.referencedFromWeb = true
		}
		return c.record(expr, exprResult{typ: sym.typ, slot: sym.infer}), nil
	case *parser.Unary:
		return c.checkUnary(e, s)
	case *parser.Binary:
		return c.checkBinary(e, s)
	case *parser.IsEmpty:
		value, err := c.checkExpr(e.Value, s)
		if err != nil {
			return exprResult{}, err
		}
		switch value.typ.Kind {
		case Unknown:
			value.slot.suggest(simple(Text))
			return c.record(expr, exprResult{typ: simple(Bool)}), nil
		case Text, List, Map, Any:
			return c.record(expr, exprResult{typ: simple(Bool)}), nil
		default:
			return exprResult{}, c.errorExpr(e.Value,
				fmt.Sprintf("is empty only works on text, a list or a map, but this is %s.", value.typ),
				"Compare it with a value instead, like: if age = 0")
		}
	case *parser.ListLiteral:
		return c.checkListLiteral(e, s)
	case *parser.MapLiteral:
		return c.checkMapLiteral(e, s)
	case *parser.Index:
		return c.checkIndex(e, s)
	case *parser.Property:
		return c.checkProperty(e, s)
	case *parser.Call:
		return c.checkCall(e, s)
	case *parser.MethodCall:
		return c.checkMethodCall(e, s)
	case *parser.GroupConstruct:
		return c.checkGroupConstruct(e, s)
	case *parser.Ask:
		return c.checkAsk(e, s)
	case *parser.Conversion:
		return c.checkConversion(e, s)
	case *parser.OrElse:
		return c.checkOrElse(e, s)
	case *parser.ChannelExpr, *parser.ReceiveExpr, *parser.WebHelperExpr:
		return c.checkPhase5Expr(e, s)
	case *parser.ModulePhrase:
		return c.checkModulePhrase(e, s)
	}
	return exprResult{}, fmt.Errorf("tricks bug: checker does not know expression type %T", expr)
}

func (c *checker) checkUnary(e *parser.Unary, s *scope) (exprResult, error) {
	value, err := c.checkExpr(e.Value, s)
	if err != nil {
		return exprResult{}, err
	}
	if e.Op == "not" {
		if value.typ.Kind == Unknown {
			value.slot.suggest(simple(Bool))
			return c.record(e, exprResult{typ: simple(Bool)}), nil
		}
		if value.typ.Kind != Bool {
			return exprResult{}, c.errorExpr(e.Value,
				fmt.Sprintf("not needs a yes or no value, but this is %s.", value.typ),
				"Compare it first, like: if not age >= 18")
		}
		return c.record(e, exprResult{typ: simple(Bool)}), nil
	}
	if value.typ.Kind == Unknown {
		value.slot.suggest(simple(Number))
		return c.record(e, exprResult{typ: simple(Number), plainNumber: value.plainNumber}), nil
	}
	if !value.typ.isNumeric() {
		return exprResult{}, c.errorExpr(e.Value,
			fmt.Sprintf("A minus sign needs a number, but this is %s.", value.typ),
			"Use - only in front of numbers, like: -5")
	}
	return c.record(e, value), nil
}

func (c *checker) mixedNumberError(expr parser.Expression, a, b Type) error {
	return c.errorExpr(expr,
		fmt.Sprintf("Whole numbers and decimals cannot be mixed here: this combines %s with %s.", a, b),
		"Make both sides the same kind. Plain numbers like 2 adapt, but variables keep their type.")
}

// numericResult works out the type of a math operation, enforcing
// the whole/decimal variable rule.
func (c *checker) numericResult(op string, left, right exprResult, at parser.Expression) (exprResult, error) {
	if left.typ.Kind == Unknown || right.typ.Kind == Unknown {
		known := left
		if known.typ.Kind == Unknown {
			known = right
		}
		if known.typ.Kind == Unknown {
			left.slot.suggest(simple(Number))
			right.slot.suggest(simple(Number))
			return exprResult{typ: simple(Number)}, nil
		}
		if !known.typ.isNumeric() {
			return exprResult{}, c.errorExpr(at,
				fmt.Sprintf("Math with %s needs numbers, but this combines %s with %s.", op, left.typ, right.typ),
				"Use numbers on both sides. To put a value inside text, use [ ] inside the quotes.")
		}
		left.slot.suggest(known.typ)
		right.slot.suggest(known.typ)
		return exprResult{typ: known.typ}, nil
	}
	if !left.typ.isNumeric() || !right.typ.isNumeric() {
		return exprResult{}, c.errorExpr(at,
			fmt.Sprintf("Math with %s needs numbers, but this combines %s with %s.", op, left.typ, right.typ),
			"Use numbers on both sides. To put a value inside text, use [ ] inside the quotes.")
	}
	plain := left.plainNumber && right.plainNumber
	if left.typ.Kind == right.typ.Kind {
		return exprResult{typ: left.typ, plainNumber: plain}, nil
	}
	// One side is decimal, the other whole. Plain number literals
	// adapt either way; the result is decimal.
	if left.plainNumber || right.plainNumber {
		return exprResult{typ: simple(Decimal), plainNumber: left.plainNumber && right.plainNumber}, nil
	}
	return exprResult{}, c.mixedNumberError(at, left.typ, right.typ)
}

func (c *checker) checkComparable(left, right exprResult, at parser.Expression) error {
	if left.typ.Kind == Any || right.typ.Kind == Any {
		return nil
	}
	if left.typ.Kind == Unknown || right.typ.Kind == Unknown {
		left.slot.suggest(right.typ)
		right.slot.suggest(left.typ)
		return nil
	}
	if left.typ.Kind == Group || right.typ.Kind == Group {
		if equalTypes(left.typ, right.typ) && c.groupComparable(left.typ.Name) {
			return nil
		}
		if equalTypes(left.typ, right.typ) {
			return c.errorExpr(at,
				fmt.Sprintf("%s values hold lists or maps, so they cannot be compared with =.", left.typ),
				"Compare one field at a time, like: ali.Name = \"Ali\"")
		}
		return c.errorExpr(at,
			fmt.Sprintf("These cannot be compared: %s with %s.", left.typ, right.typ),
			"Compare values of the same type, like text with text or a number with a number.")
	}
	if left.typ.Kind == List || left.typ.Kind == Map || left.typ.Kind == Channel ||
		right.typ.Kind == List || right.typ.Kind == Map || right.typ.Kind == Channel {
		return c.errorExpr(at,
			fmt.Sprintf("These cannot be compared with =: %s with %s. Lists and maps have no single equal value.", left.typ, right.typ),
			"Compare their length, or one item at a time, like: tasks.length = 3")
	}
	if left.typ.isNumeric() && right.typ.isNumeric() {
		if left.typ.Kind == right.typ.Kind {
			return nil
		}
		if left.plainNumber || right.plainNumber {
			return nil // plain numbers adapt
		}
		return c.mixedNumberError(at, left.typ, right.typ)
	}
	if equalTypes(left.typ, right.typ) {
		return nil
	}
	return c.errorExpr(at,
		fmt.Sprintf("These cannot be compared: %s with %s.", left.typ, right.typ),
		"Compare values of the same type, like text with text or a number with a number.")
}

func (c *checker) checkBinary(e *parser.Binary, s *scope) (exprResult, error) {
	left, err := c.checkExpr(e.Left, s)
	if err != nil {
		return exprResult{}, err
	}
	right, err := c.checkExpr(e.Right, s)
	if err != nil {
		return exprResult{}, err
	}

	switch e.Op {
	case "and", "or":
		if left.typ.Kind == Unknown {
			left.slot.suggest(simple(Bool))
		}
		if right.typ.Kind == Unknown {
			right.slot.suggest(simple(Bool))
		}
		if (left.typ.Kind != Bool && left.typ.Kind != Unknown) ||
			(right.typ.Kind != Bool && right.typ.Kind != Unknown) {
			return exprResult{}, c.errorExpr(e,
				fmt.Sprintf("%s joins yes/no values, but this combines %s with %s.", e.Op, left.typ, right.typ),
				"Compare each side first, like: if age >= 18 and active")
		}
		return c.record(e, exprResult{typ: simple(Bool)}), nil
	case "=", "!=", ">", "<", ">=", "<=":
		if err := c.checkComparable(left, right, e); err != nil {
			return exprResult{}, err
		}
		if e.Op != "=" && e.Op != "!=" {
			switch left.typ.Kind {
			case Number, Decimal, Text, Any, Unknown:
			default:
				return exprResult{}, c.errorExpr(e,
					fmt.Sprintf("%s cannot order %s values.", e.Op, left.typ),
					"Use = or != for these, or compare numbers or text with > and <.")
			}
		}
		return c.record(e, exprResult{typ: simple(Bool)}), nil
	case "contains":
		return c.checkContains(e, left, right)
	case "+":
		if (left.typ.Kind == Text && right.typ.Kind == Unknown) ||
			(right.typ.Kind == Text && left.typ.Kind == Unknown) {
			left.slot.suggest(simple(Text))
			right.slot.suggest(simple(Text))
			return c.record(e, exprResult{typ: simple(Text)}), nil
		}
		if left.typ.Kind == Text || right.typ.Kind == Text {
			if left.typ.Kind == Text && right.typ.Kind == Text {
				return c.record(e, exprResult{typ: simple(Text)}), nil
			}
			other := right.typ
			if left.typ.Kind != Text {
				other = left.typ
			}
			return exprResult{}, c.errorExpr(e,
				fmt.Sprintf("Text cannot be added to %s. Tricks never converts values automatically.", other),
				"Put the value inside the text instead, like: say \"Age: [age]\"")
		}
		result, err := c.numericResult(e.Op, left, right, e)
		if err != nil {
			return exprResult{}, err
		}
		return c.record(e, result), nil
	case "-", "*":
		result, err := c.numericResult(e.Op, left, right, e)
		if err != nil {
			return exprResult{}, err
		}
		return c.record(e, result), nil
	case "/":
		if left.typ.Kind == Unknown {
			left.slot.suggest(simple(Number))
		}
		if right.typ.Kind == Unknown {
			right.slot.suggest(simple(Number))
		}
		if (!left.typ.isNumeric() && left.typ.Kind != Unknown) ||
			(!right.typ.isNumeric() && right.typ.Kind != Unknown) {
			return exprResult{}, c.errorExpr(e,
				fmt.Sprintf("Division needs numbers, but this combines %s with %s.", left.typ, right.typ),
				"Use numbers on both sides of /.")
		}
		if n, ok := literalNumber(e.Right); ok && n == 0 {
			return exprResult{}, c.errorExpr(e.Right,
				"Dividing by zero has no answer.",
				"Change the divisor to a number that is not zero.")
		}
		// / always gives a decimal (spec 3.11).
		return c.record(e, exprResult{typ: simple(Decimal), plainNumber: left.plainNumber && right.plainNumber}), nil
	case "mod":
		if left.typ.Kind == Unknown {
			left.slot.suggest(simple(Number))
		}
		if right.typ.Kind == Unknown {
			right.slot.suggest(simple(Number))
		}
		if (left.typ.Kind != Number && left.typ.Kind != Unknown) ||
			(right.typ.Kind != Number && right.typ.Kind != Unknown) {
			return exprResult{}, c.errorExpr(e,
				fmt.Sprintf("mod needs whole numbers, but this combines %s with %s.", left.typ, right.typ),
				"Write it like: 7 mod 2")
		}
		if n, ok := literalNumber(e.Right); ok && n == 0 {
			return exprResult{}, c.errorExpr(e.Right,
				"mod by zero has no answer.",
				"Change the second number to one that is not zero.")
		}
		return c.record(e, exprResult{typ: simple(Number), plainNumber: left.plainNumber && right.plainNumber}), nil
	}
	return exprResult{}, fmt.Errorf("tricks bug: unknown operator %q", e.Op)
}

func (c *checker) checkContains(e *parser.Binary, left, right exprResult) (exprResult, error) {
	switch left.typ.Kind {
	case Unknown:
		if right.typ.Kind == Text {
			left.slot.suggest(simple(Text))
		} else if right.typ.Kind != Unknown {
			left.slot.suggest(listOf(right.typ))
		}
		return c.record(e, exprResult{typ: simple(Bool)}), nil
	case List:
		if left.typ.Elem.Kind == Group && !c.groupComparable(left.typ.Elem.Name) {
			return exprResult{}, c.errorExpr(e.Left,
				fmt.Sprintf("This list holds %s values with lists or maps inside, so contains cannot compare them.", left.typ.Elem),
				"Walk the list with for and compare one field at a time.")
		}
		if !assignable(*left.typ.Elem, right) {
			return exprResult{}, c.errorExpr(e.Right,
				fmt.Sprintf("This list holds %s values, so it cannot contain %s.", left.typ.Elem, right.typ),
				fmt.Sprintf("Check for a %s value instead.", left.typ.Elem))
		}
	case Text:
		if right.typ.Kind == Unknown {
			right.slot.suggest(simple(Text))
			break
		}
		if right.typ.Kind != Text {
			return exprResult{}, c.errorExpr(e.Right,
				fmt.Sprintf("Text can only contain more text, but this is %s.", right.typ),
				"Put the value in quotes, like: if name contains \"Ali\"")
		}
	case Map:
		if !assignable(*left.typ.Key, right) {
			return exprResult{}, c.errorExpr(e.Right,
				fmt.Sprintf("This map's keys are %s, so it cannot contain a %s key.", left.typ.Key, right.typ),
				fmt.Sprintf("Check for a %s key instead.", left.typ.Key))
		}
	default:
		return exprResult{}, c.errorExpr(e.Left,
			fmt.Sprintf("contains only works on a list, text or a map, but this is %s.", left.typ),
			"Write it like: if tasks contains \"Buy milk\"")
	}
	return c.record(e, exprResult{typ: simple(Bool)}), nil
}

// unifyItems works out one element type for list items or map keys.
// Plain number literals adapt; anything else must match exactly.
func (c *checker) unifyItems(items []parser.Expression, results []exprResult, what string) (Type, error) {
	current := results[0]
	for i := 1; i < len(results); i++ {
		next := results[i]
		if current.typ.Kind == Unknown || next.typ.Kind == Unknown {
			current.slot.suggest(next.typ)
			next.slot.suggest(current.typ)
			if current.typ.Kind == Unknown {
				current = next
			}
			continue
		}
		if equalTypes(current.typ, next.typ) {
			current.plainNumber = current.plainNumber && next.plainNumber
			continue
		}
		if current.typ.isNumeric() && next.typ.isNumeric() {
			merged, err := c.numericResult("+", current, next, items[i])
			if err != nil {
				return Type{}, c.errorExpr(items[i],
					fmt.Sprintf("This %s mixes %s with %s.", what, current.typ, next.typ),
					fmt.Sprintf("Make every item in the %s the same type.", what))
			}
			current = merged
			continue
		}
		return Type{}, c.errorExpr(items[i],
			fmt.Sprintf("This %s mixes %s with %s. Every item must be the same type.", what, current.typ, next.typ),
			fmt.Sprintf("Make every item in the %s the same type, or use a map for mixed values.", what))
	}
	if current.typ.Kind == Unknown {
		return simple(Text), nil
	}
	return current.typ, nil
}

func (c *checker) checkListLiteral(e *parser.ListLiteral, s *scope) (exprResult, error) {
	if len(e.Items) == 0 {
		if e.ElemType == "" {
			return exprResult{}, c.errorAt(e.Line, e.Column,
				"An empty list needs to say what it will hold.",
				"Write it with a type, like: tasks = [] of text")
		}
		var elem Type
		var err error
		if e.ElemTypeRef != nil {
			elem, err = c.resolveTypeRef(e.ElemTypeRef)
		} else {
			elem, err = c.typeFromName(e.ElemType, e.Line, e.Column)
		}
		if err != nil {
			return exprResult{}, err
		}
		return c.record(e, exprResult{typ: listOf(elem)}), nil
	}
	results := make([]exprResult, len(e.Items))
	for i, item := range e.Items {
		result, err := c.checkExpr(item, s)
		if err != nil {
			return exprResult{}, err
		}
		if result.typ.Kind == Nothing {
			return exprResult{}, c.errorExpr(item,
				"A list cannot hold nothing.",
				"Give the item a real value, or remove it from the list.")
		}
		results[i] = result
	}
	elem, err := c.unifyItems(e.Items, results, "list")
	if err != nil {
		return exprResult{}, err
	}
	return c.record(e, exprResult{typ: listOf(elem)}), nil
}

func (c *checker) checkMapLiteral(e *parser.MapLiteral, s *scope) (exprResult, error) {
	keys := make([]parser.Expression, len(e.Pairs))
	keyResults := make([]exprResult, len(e.Pairs))
	valueResults := make([]exprResult, len(e.Pairs))
	for i, pair := range e.Pairs {
		key, err := c.checkExpr(pair.Key, s)
		if err != nil {
			return exprResult{}, err
		}
		switch key.typ.Kind {
		case Number, Decimal, Text, Bool, Unknown:
		default:
			return exprResult{}, c.errorExpr(pair.Key,
				fmt.Sprintf("Map keys must be a number, decimal, text or yes/no, but this is %s.", key.typ),
				"Use a simple key, like: \"name\" = \"Ali\"")
		}
		value, err := c.checkExpr(pair.Value, s)
		if err != nil {
			return exprResult{}, err
		}
		keys[i] = pair.Key
		keyResults[i] = key
		valueResults[i] = value
	}
	keyType, err := c.unifyItems(keys, keyResults, "map's keys")
	if err != nil {
		return exprResult{}, err
	}
	// Map values may mix types; then the value type is "anything".
	valueType := valueResults[0].typ
	for i := 1; i < len(valueResults); i++ {
		if equalTypes(valueType, valueResults[i].typ) {
			continue
		}
		if valueType.isNumeric() && valueResults[i].typ.isNumeric() &&
			(valueResults[i].plainNumber || valueType.Kind == Decimal) {
			if valueResults[i].typ.Kind == Decimal {
				valueType = simple(Decimal)
			}
			continue
		}
		valueType = simple(Any)
		break
	}
	return c.record(e, exprResult{typ: mapOf(keyType, valueType)}), nil
}

func (c *checker) checkIndex(e *parser.Index, s *scope) (exprResult, error) {
	base, err := c.checkExpr(e.Base, s)
	if err != nil {
		return exprResult{}, err
	}
	index, err := c.checkExpr(e.Index, s)
	if err != nil {
		return exprResult{}, err
	}
	switch base.typ.Kind {
	case Unknown:
		if index.typ.Kind == Number {
			base.slot.suggest(listOf(simple(Text)))
		}
		return c.record(e, exprResult{typ: simple(Unknown), slot: &inferSlot{}}), nil
	case List:
		if err := c.checkListIndex(e, index); err != nil {
			return exprResult{}, err
		}
		return c.record(e, exprResult{typ: *base.typ.Elem}), nil
	case Map:
		if !assignable(*base.typ.Key, index) {
			return exprResult{}, c.errorExpr(e.Index,
				fmt.Sprintf("This map's keys are %s, but this key is %s.", base.typ.Key, index.typ),
				fmt.Sprintf("Use a %s key, like the other entries.", base.typ.Key))
		}
		if index.slot != nil {
			index.slot.suggest(*base.typ.Key)
		}
		return c.record(e, exprResult{typ: *base.typ.Elem}), nil
	case Any:
		return c.record(e, exprResult{typ: simple(Any)}), nil
	default:
		return exprResult{}, c.errorExpr(e.Base,
			fmt.Sprintf("Only a list or a map has entries to read, but this is %s.", base.typ),
			"Read an entry like: tasks[1] or capitals[\"France\"]")
	}
}

// checkProperty resolves a dot access: a built-in property
// (length, first, last), a group field, or a no-input method.
func (c *checker) checkProperty(e *parser.Property, s *scope) (exprResult, error) {
	base, err := c.checkExpr(e.Base, s)
	if err != nil {
		return exprResult{}, err
	}
	if base.typ.Kind == Group {
		group := c.groups[base.typ.Name]
		if field := group.Field(e.Name); field != nil {
			c.info.Properties[e] = &PropertyInfo{Kind: PropertyField, Group: base.typ.Name, Field: field.Name}
			return c.record(e, exprResult{typ: field.Type}), nil
		}
		if internal, ok := c.methods[base.typ.Name][e.Name]; ok {
			if len(internal.pub.Inputs) > 0 {
				return exprResult{}, c.errorAt(e.Line, e.Column,
					fmt.Sprintf("The method %s of %s takes inputs, so it needs values after it.", e.Name, base.typ.Name),
					fmt.Sprintf("Call it like: value.%s", strings.TrimPrefix(internal.pub.Signature(), base.typ.Name+".")))
			}
			c.info.Properties[e] = &PropertyInfo{Kind: PropertyMethod, Group: base.typ.Name, Sig: internal.pub}
			return c.callResult(internal.pub, e)
		}
		return exprResult{}, c.unknownField(e, group, e.Name)
	}
	if base.typ.Kind == Unknown {
		if groupName := c.groupWithField(e.Name); groupName != "" {
			base.slot.suggest(groupType(groupName))
			group := c.groups[groupName]
			if field := group.Field(e.Name); field != nil {
				c.info.Properties[e] = &PropertyInfo{Kind: PropertyField, Group: groupName, Field: field.Name}
				return c.record(e, exprResult{typ: field.Type}), nil
			}
			if internal, ok := c.methods[groupName][e.Name]; ok {
				c.info.Properties[e] = &PropertyInfo{Kind: PropertyMethod, Group: groupName, Sig: internal.pub}
				return c.callResult(internal.pub, e)
			}
		}
		switch e.Name {
		case "length":
			c.info.Properties[e] = &PropertyInfo{Kind: PropertyBuiltin}
			return c.record(e, exprResult{typ: simple(Number)}), nil
		case "first", "last":
			c.info.Properties[e] = &PropertyInfo{Kind: PropertyBuiltin}
			return c.record(e, exprResult{typ: simple(Unknown), slot: &inferSlot{}}), nil
		}
		c.allowVoidTop = false
		return c.record(e, exprResult{typ: simple(Unknown), slot: &inferSlot{}}), nil
	}
	switch e.Name {
	case "length":
		switch base.typ.Kind {
		case List, Map, Text, Any:
			c.info.Properties[e] = &PropertyInfo{Kind: PropertyBuiltin}
			return c.record(e, exprResult{typ: simple(Number)}), nil
		default:
			return exprResult{}, c.errorExpr(e.Base,
				fmt.Sprintf("%s has no length.", base.typ),
				"length works on a list, a map or text, like: tasks.length")
		}
	case "first", "last":
		if base.typ.Kind == List {
			c.info.Properties[e] = &PropertyInfo{Kind: PropertyBuiltin}
			return c.record(e, exprResult{typ: *base.typ.Elem}), nil
		}
		if base.typ.Kind == Any {
			c.info.Properties[e] = &PropertyInfo{Kind: PropertyBuiltin}
			return c.record(e, exprResult{typ: simple(Any)}), nil
		}
		return exprResult{}, c.errorExpr(e.Base,
			fmt.Sprintf(".%s only works on a list, but this is %s.", e.Name, base.typ),
			fmt.Sprintf("Use it on a list, like: tasks.%s", e.Name))
	default:
		if isCapitalName(e.Name) {
			return exprResult{}, c.errorAt(e.Line, e.Column,
				fmt.Sprintf("%s is %s, so it has no field called %q. Fields belong to group values.", exprName(e.Base), base.typ, e.Name),
				"Build a group value first, then read its fields, like: ali.Name")
		}
		fix := "Built-in properties are length, first and last, like: tasks.length"
		if suggestion := closestName(e.Name, []string{"length", "first", "last"}); suggestion != "" {
			fix = fmt.Sprintf("Did you mean %q? %s", suggestion, fix)
		}
		return exprResult{}, c.errorAt(e.Line, e.Column,
			fmt.Sprintf("I don't know a property called %q.", e.Name), fix)
	}
}

// literalNumber returns the value of a plain number literal
// (optionally negated), for zero and position checks.
func literalNumber(expr parser.Expression) (float64, bool) {
	switch e := expr.(type) {
	case *parser.NumberLiteral:
		var value float64
		if _, err := fmt.Sscanf(e.Literal, "%g", &value); err != nil {
			return 0, false
		}
		return value, true
	case *parser.Unary:
		if e.Op == "-" {
			if value, ok := literalNumber(e.Value); ok {
				return -value, true
			}
		}
	}
	return 0, false
}

func formatLiteral(value float64) string {
	return strings.TrimSuffix(fmt.Sprintf("%g", value), ".0")
}

// closestName returns a visible name within a small edit distance,
// for "did you mean" suggestions, or "" if there is none.
func closestName(name string, candidates []string) string {
	best, bestDistance := "", 3 // only suggest within distance 2
	for _, candidate := range candidates {
		if d := editDistance(name, candidate); d < bestDistance {
			best, bestDistance = candidate, d
		}
	}
	return best
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		current := make([]int, len(rb)+1)
		current[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 0
			if ra[i-1] != rb[j-1] {
				cost = 1
			}
			current[j] = min3(current[j-1]+1, prev[j]+1, prev[j-1]+cost)
		}
		prev = current
	}
	return prev[len(rb)]
}

func min3(a, b, c int) int {
	if b < a {
		a = b
	}
	if c < a {
		a = c
	}
	return a
}
