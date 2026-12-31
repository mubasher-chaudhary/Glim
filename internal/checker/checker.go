// Package checker is Glim's strict type checker (spec 3.11).
//
// It walks the parsed program with block scopes, gives every
// expression a type, and reports mistakes in the friendly
// Where/What/Fix format at the exact .glim line. The results in
// Info are what the code generator uses, so generated Go always
// matches the types the checker proved.
//
// Types: number (Go int), decimal (float64), text (string),
// yes/no (bool), list of T, map K to V, nothing, and "anything"
// for map values that mix types (Go any).
package checker

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mubasher-chaudhary/Glim/internal/diag"
	"github.com/mubasher-chaudhary/Glim/internal/parser"
)

// Kind identifies a Glim type.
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
	Any // a map value that mixes types
)

// Type is one Glim type. Elem is the list element type or the map
// value type; Key is the map key type.
type Type struct {
	Kind Kind
	Elem *Type
	Key  *Type
}

func simple(kind Kind) Type { return Type{Kind: kind} }

func listOf(elem Type) Type { return Type{Kind: List, Elem: &elem} }

func mapOf(key, value Type) Type { return Type{Kind: Map, Key: &key, Elem: &value} }

// String names the type the way Glim writes it, for error messages.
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
	}
	return "unknown"
}

// GoType is the Go type this Glim type compiles to.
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
	case Any, Nothing:
		return "any"
	}
	return "any"
}

func (t Type) isNumeric() bool { return t.Kind == Number || t.Kind == Decimal }

func equalTypes(a, b Type) bool {
	if a.Kind != b.Kind {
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
}

// symbol is one variable in a scope.
type symbol struct {
	name    string
	typ     Type
	keep    bool
	loopVar bool
	read    bool
	line    int
	column  int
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
	info      *Info
	loopDepth int
}

// Check type-checks program. On success it returns the Info the code
// generator needs; on failure a friendly *diag.Error at the line of
// the mistake, with a fix.
func Check(file, source string, program *parser.Program) (*Info, error) {
	c := &checker{
		file:   file,
		source: source,
		info: &Info{
			ExprTypes:   map[parser.Expression]Type{},
			Declares:    map[*parser.AssignStatement]bool{},
			AssignTypes: map[*parser.AssignStatement]Type{},
			KeepConst:   map[*parser.AssignStatement]bool{},
			TargetTypes: map[parser.Statement]Type{},
		},
	}
	top := newScope(nil)
	if err := c.checkStatements(program.Statements, top); err != nil {
		return nil, err
	}
	if err := c.checkUnused(top); err != nil {
		return nil, err
	}
	return c.info, nil
}

func (c *checker) errorAt(line, column int, what, fix string) error {
	return diag.New(c.file, c.source, line, column, what, fix)
}

func (c *checker) errorExpr(expr parser.Expression, what, fix string) error {
	line, column := posOf(expr)
	return c.errorAt(line, column, what, fix)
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
	}
	return 1, 1
}

// checkBlock checks statements in a fresh child scope, then reports
// variables created in that block but never read (spec 3.1).
func (c *checker) checkBlock(statements []parser.Statement, parent *scope) error {
	child := newScope(parent)
	if err := c.checkStatements(statements, child); err != nil {
		return err
	}
	return c.checkUnused(child)
}

func (c *checker) checkUnused(s *scope) error {
	for _, sym := range s.order {
		if !sym.read && !sym.loopVar {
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
		if count.typ.Kind != Number {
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
			if b.typ.Kind != Number {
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
	case *parser.TaskDecl:
		return c.notYet(st.Line, st.Column, "tasks")
	case *parser.GroupDecl:
		return c.notYet(st.Line, st.Column, "groups")
	case *parser.GiveStatement:
		return c.notYet(st.Line, st.Column, "give")
	case *parser.FailStatement:
		return c.notYet(st.Line, st.Column, "fail")
	case *parser.TryStatement:
		return c.notYet(st.Line, st.Column, "try and catch")
	case *parser.UseStatement:
		return c.notYet(st.Line, st.Column, "use lines")
	case *parser.ExpectStatement:
		return c.notYet(st.Line, st.Column, "expect")
	case *parser.FieldAssignStatement:
		return c.notYet(st.Line, st.Column, "changing a group field")
	case *parser.ExprStatement:
		return c.notYet(st.Line, st.Column, "calling a task")
	}
	return fmt.Errorf("glim bug: checker does not know statement type %T", stmt)
}

// notYet reports a Phase 4 construct the parser accepts but the
// checker does not handle yet (Phase 4 Step 1). Step 2 replaces
// these with real checking.
func (c *checker) notYet(line, column int, what string) error {
	return c.errorAt(line, column,
		fmt.Sprintf("This line uses %s, which is part of Phase 4 and is not checked yet in this step.", what),
		"This syntax is parsed and ready; type checking for it arrives in the next step.")
}

func (c *checker) checkLoopBody(body []parser.Statement, s *scope) error {
	return c.checkLoopBodyIn(body, newScope(s))
}

func (c *checker) checkLoopBodyIn(body []parser.Statement, loopScope *scope) error {
	c.loopDepth++
	err := c.checkStatements(body, loopScope)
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
	case Number, Decimal, Text, Bool:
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
	switch name {
	case "number":
		return simple(Number), nil
	case "decimal":
		return simple(Decimal), nil
	case "text":
		return simple(Text), nil
	}
	return Type{}, c.errorAt(line, column,
		fmt.Sprintf("I don't know a type called %q.", name),
		"Glim types are written as words: number, decimal or text.")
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
	if target.Kind == Any {
		return true
	}
	return false
}

func (c *checker) checkAssign(st *parser.AssignStatement, s *scope) error {
	value, err := c.checkExpr(st.Value, s)
	if err != nil {
		return err
	}
	var annotated *Type
	if st.TypeName != "" {
		t, err := c.typeFromName(st.TypeName, st.Line, st.Column)
		if err != nil {
			return err
		}
		annotated = &t
	}

	existing := s.lookup(st.Name)
	if existing != nil {
		// Assigning to a name from an outer block changes it.
		c.info.Declares[st] = false
		c.info.AssignTypes[st] = existing.typ
		if existing.keep || st.Keep {
			return c.errorAt(st.Line, st.Column,
				fmt.Sprintf("%q is a keep value, so it cannot be changed.", st.Name),
				"Use a different name for the new value, or remove keep from its first line.")
		}
		if annotated != nil && !equalTypes(*annotated, existing.typ) {
			return c.errorAt(st.Line, st.Column,
				fmt.Sprintf("%q is already %s, so it cannot become %s.", st.Name, existing.typ, *annotated),
				"A variable keeps the type it was first given. Use a new name for a different type.")
		}
		if value.typ.Kind == Nothing {
			return c.errorExpr(st.Value,
				fmt.Sprintf("%q is %s, so it cannot be set to nothing.", st.Name, existing.typ),
				"Give it a real default value instead, like 0 or \"\".")
		}
		if !assignable(existing.typ, value) {
			return c.typeChangeError(st, existing.typ, value.typ)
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
	}
	sym := &symbol{name: st.Name, typ: varType, keep: st.Keep, line: st.Line, column: st.Column}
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
	sym.read = true
	if sym.keep {
		return nil, c.errorAt(line, column,
			fmt.Sprintf("%q is a keep value, so it cannot be changed.", name),
			"Use a different name for the changing value, or remove keep from its first line.")
	}
	return sym, nil
}

func (c *checker) unknownVariable(name string, line, column int, s *scope) error {
	fix := fmt.Sprintf("Create it first on an earlier line, like: %s = 16", name)
	if suggestion := closestName(name, s.visibleNames()); suggestion != "" {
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
	case Number, Decimal:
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
}

func (c *checker) record(expr parser.Expression, result exprResult) exprResult {
	c.info.ExprTypes[expr] = result.typ
	return result
}

func (c *checker) checkExpr(expr parser.Expression, s *scope) (exprResult, error) {
	switch e := expr.(type) {
	case *parser.NumberLiteral:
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
		if sym == nil {
			return exprResult{}, c.unknownVariable(e.Name, e.Line, e.Column, s)
		}
		sym.read = true
		return c.record(expr, exprResult{typ: sym.typ}), nil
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
		line, column := posOf(e)
		return exprResult{}, c.notYet(line, column, "calling a task")
	case *parser.MethodCall:
		line, column := posOf(e)
		return exprResult{}, c.notYet(line, column, "calling a method")
	case *parser.GroupConstruct:
		line, column := posOf(e)
		return exprResult{}, c.notYet(line, column, "building a group value")
	case *parser.Ask:
		line, column := posOf(e)
		return exprResult{}, c.notYet(line, column, "ask")
	case *parser.Conversion:
		line, column := posOf(e)
		return exprResult{}, c.notYet(line, column, "converting with from")
	case *parser.OrElse:
		line, column := posOf(e)
		return exprResult{}, c.notYet(line, column, "or else")
	case *parser.ModulePhrase:
		line, column := posOf(e)
		return exprResult{}, c.notYet(line, column, "standard module phrases")
	}
	return exprResult{}, fmt.Errorf("glim bug: checker does not know expression type %T", expr)
}

func (c *checker) checkUnary(e *parser.Unary, s *scope) (exprResult, error) {
	value, err := c.checkExpr(e.Value, s)
	if err != nil {
		return exprResult{}, err
	}
	if e.Op == "not" {
		if value.typ.Kind != Bool {
			return exprResult{}, c.errorExpr(e.Value,
				fmt.Sprintf("not needs a yes or no value, but this is %s.", value.typ),
				"Compare it first, like: if not age >= 18")
		}
		return c.record(e, exprResult{typ: simple(Bool)}), nil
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
		if left.typ.Kind != Bool || right.typ.Kind != Bool {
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
			case Number, Decimal, Text, Any:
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
		if left.typ.Kind == Text || right.typ.Kind == Text {
			if left.typ.Kind == Text && right.typ.Kind == Text {
				return c.record(e, exprResult{typ: simple(Text)}), nil
			}
			other := right.typ
			if left.typ.Kind != Text {
				other = left.typ
			}
			return exprResult{}, c.errorExpr(e,
				fmt.Sprintf("Text cannot be added to %s. Glim never converts values automatically.", other),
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
		if !left.typ.isNumeric() || !right.typ.isNumeric() {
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
		if left.typ.Kind != Number || right.typ.Kind != Number {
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
	return exprResult{}, fmt.Errorf("glim bug: unknown operator %q", e.Op)
}

func (c *checker) checkContains(e *parser.Binary, left, right exprResult) (exprResult, error) {
	switch left.typ.Kind {
	case List:
		if !assignable(*left.typ.Elem, right) {
			return exprResult{}, c.errorExpr(e.Right,
				fmt.Sprintf("This list holds %s values, so it cannot contain %s.", left.typ.Elem, right.typ),
				fmt.Sprintf("Check for a %s value instead.", left.typ.Elem))
		}
	case Text:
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
	return current.typ, nil
}

func (c *checker) checkListLiteral(e *parser.ListLiteral, s *scope) (exprResult, error) {
	if len(e.Items) == 0 {
		if e.ElemType == "" {
			return exprResult{}, c.errorAt(e.Line, e.Column,
				"An empty list needs to say what it will hold.",
				"Write it with a type, like: tasks = [] of text")
		}
		elem, err := c.typeFromName(e.ElemType, e.Line, e.Column)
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
		case Number, Decimal, Text, Bool:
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
		return c.record(e, exprResult{typ: *base.typ.Elem}), nil
	case Any:
		return c.record(e, exprResult{typ: simple(Any)}), nil
	default:
		return exprResult{}, c.errorExpr(e.Base,
			fmt.Sprintf("Only a list or a map has entries to read, but this is %s.", base.typ),
			"Read an entry like: tasks[1] or capitals[\"France\"]")
	}
}

func (c *checker) checkProperty(e *parser.Property, s *scope) (exprResult, error) {
	base, err := c.checkExpr(e.Base, s)
	if err != nil {
		return exprResult{}, err
	}
	switch e.Name {
	case "length":
		switch base.typ.Kind {
		case List, Map, Text, Any:
			return c.record(e, exprResult{typ: simple(Number)}), nil
		default:
			return exprResult{}, c.errorExpr(e.Base,
				fmt.Sprintf("%s has no length.", base.typ),
				"length works on a list, a map or text, like: tasks.length")
		}
	case "first", "last":
		if base.typ.Kind == List {
			return c.record(e, exprResult{typ: *base.typ.Elem}), nil
		}
		if base.typ.Kind == Any {
			return c.record(e, exprResult{typ: simple(Any)}), nil
		}
		return exprResult{}, c.errorExpr(e.Base,
			fmt.Sprintf(".%s only works on a list, but this is %s.", e.Name, base.typ),
			fmt.Sprintf("Use it on a list, like: tasks.%s", e.Name))
	default:
		return exprResult{}, c.errorAt(e.Line, e.Column,
			fmt.Sprintf("I don't know a property called %q.", e.Name),
			"Built-in properties are length, first and last, like: tasks.length")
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
