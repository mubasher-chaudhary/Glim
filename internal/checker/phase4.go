// Phase 4 checking: tasks, groups, methods, failures, conversions,
// ask, expect and use lines (spec 3.2, 3.7, 3.8, 3.9, 3.11, 4.2).
package checker

import (
	"fmt"
	"sort"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

// InputInfo is one task input with its resolved type.
type InputInfo struct {
	Name string
	Type Type
}

// TaskSig is a task or method signature with every type resolved.
// ReturnType is nil when the task gives nothing. CanFail means a
// call to it must be handled: inside try, with or else, or inside
// another task, which passes the failure to its caller (spec 3.11).
type TaskSig struct {
	Name       string
	Group      string // receiver group for a method; "" for a task
	Inputs     []InputInfo
	ReturnType *Type
	CanFail    bool
	Decl       *parser.TaskDecl
	// Native marks a declaration from a native library's api.trx;
	// NativeLib is that library's name (its Go package).
	Native    bool
	NativeLib string
}

// Signature writes the task the way Tricks writes it, for errors:
// total_of first number, second number returns number.
func (s *TaskSig) Signature() string {
	var b strings.Builder
	if s.Native {
		b.WriteString("native to ")
	}
	if s.Group != "" {
		b.WriteString(s.Group + ".")
	}
	b.WriteString(s.Name)
	for i, input := range s.Inputs {
		if i == 0 {
			b.WriteString(" ")
		} else {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%s %s", input.Name, input.Type)
	}
	if s.ReturnType != nil {
		fmt.Fprintf(&b, " returns %s", *s.ReturnType)
	}
	return b.String()
}

// FieldInfo is one group field with its resolved type.
type FieldInfo struct {
	Name       string
	Type       Type
	HasDefault bool
	Default    parser.Expression
	Line       int
	Column     int
}

// GroupInfo is a group definition with resolved fields.
type GroupInfo struct {
	Name   string
	Fields []FieldInfo
	Decl   *parser.GroupDecl
}

// Field returns the named field, or nil.
func (g *GroupInfo) Field(name string) *FieldInfo {
	for i := range g.Fields {
		if g.Fields[i].Name == name {
			return &g.Fields[i]
		}
	}
	return nil
}

// PropertyKind says what a dot access resolved to.
type PropertyKind int

const (
	PropertyBuiltin PropertyKind = iota // length, first, last
	PropertyField                       // a group field
	PropertyMethod                      // a no-input method call
)

// PropertyInfo resolves one dot access for the code generator.
type PropertyInfo struct {
	Kind  PropertyKind
	Group string   // for field/method: the receiver group
	Field string   // for field: the field name
	Sig   *TaskSig // for method: the method signature
}

// inferSlot collects what the program implies about a type that was
// not written down: a task input, a return type, or a top-level
// variable first seen from inside a task.
type inferSlot struct {
	hint *Type
}

func (s *inferSlot) suggest(t Type) {
	if s == nil || t.Kind == Unknown || t.Kind == Nothing {
		return
	}
	if s.hint == nil {
		hint := t
		s.hint = &hint
		return
	}
	// A decimal hint beats a whole-number one: plain numbers adapt
	// to decimal surroundings, not the other way round.
	if s.hint.Kind == Number && t.Kind == Decimal {
		hint := t
		s.hint = &hint
	}
}

// taskSig is the checker's working signature, with inference state.
type taskSig struct {
	pub           *TaskSig
	inputSlots    []*inferSlot // per input; nil when the type is known
	returnSlot    *inferSlot   // nil when the return type is known/void
	returnKnown   bool         // ReturnType is final (annotated or preset)
	observedFail  bool         // body can fail, as checked so far
	giveTypes     []exprResult // types of give <value> statements
	giveBare      bool
	giveValueLine int
}

// presetState is what one inference pass learned, fed into the next.
type presetState struct {
	tasks   map[string]*TaskSig
	methods map[string]map[string]*TaskSig
	globals map[string]Type
}

// knownModules are the Standard Library use lines (spec 4.2):
// they ship with the language and need no install. web is not
// here: it is an Official Library, installed per project with
// tiki install web, so use web is accepted only when the web
// library is installed (it then arrives through libs). tui is
// the same: an Official Library installed with tiki install tui.
// use go
// is a recognised escape hatch that is not implemented yet.
var knownModules = []string{"files", "json", "http", "time", "math", "env", "text", "uuid", "go"}

// run is one inference pass. It returns what it learned, whether
// that differs from the preset it started with, and any error.
func (c *checker) run() (*presetState, bool, error) {
	if err := c.collectDeclarations(); err != nil {
		return c.collectPreset(), c.changedFromPreset(), err
	}
	if err := c.resolveGroups(); err != nil {
		return c.collectPreset(), c.changedFromPreset(), err
	}
	c.buildSignatures()
	c.prepareGlobals()
	// Task bodies first, so signatures and failure facts are as
	// complete as possible before main is checked; the next pass
	// re-checks everything with those facts preset.
	for _, stmt := range c.program.Statements {
		if decl, ok := stmt.(*parser.TaskDecl); ok {
			if err := c.checkTaskBody(decl); err != nil {
				return c.collectPreset(), c.changedFromPreset(), err
			}
		}
	}
	if err := c.checkMain(); err != nil {
		return c.collectPreset(), c.changedFromPreset(), err
	}
	collected := c.collectPreset()
	return collected, c.changedFromPreset(), nil
}

// collectDeclarations gathers top-level use lines, groups and task
// names, checking placement and duplicates.
func (c *checker) collectDeclarations() error {
	// use lines belong at the top of their own file, so what
	// counts as "something else came first" is tracked per file.
	// Component declarations first, wherever they sit, so a
	// use sidebar line resolves against its copied source even
	// when the declaration file joins after the entry file.
	for _, stmt := range c.program.Statements {
		decl, ok := stmt.(*parser.ComponentDeclStatement)
		if !ok {
			continue
		}
		c.setFile(stmt)
		if _, exists := c.componentDecls[decl.Kind]; exists {
			return c.errorAt(decl.Line, decl.Column,
				"There are two component "+decl.Kind+" declarations, so a "+decl.Kind+" would not know which defaults to use.",
				"Keep one component "+decl.Kind+" declaration — the copied source in components/"+decl.Kind+".trx, or a numbered preset like components/"+decl.Kind+"-01.trx, not both. The first is in "+c.declFiles["component:"+decl.Kind]+".")
		}
		c.declFiles["component:"+decl.Kind] = c.file
		c.componentDecls[decl.Kind] = decl
	}
	seenOther := map[string]bool{}
	for _, stmt := range c.program.Statements {
		c.setFile(stmt)
		switch st := stmt.(type) {
		case *parser.UseStatement:
			if err := c.checkUse(st, seenOther[c.file]); err != nil {
				return err
			}
		case *parser.ComponentDeclStatement:
			seenOther[c.file] = true
		case *parser.GroupDecl:
			seenOther[c.file] = true
			if !isCapitalName(st.Name) {
				return c.errorAt(st.Line, st.Column,
					fmt.Sprintf("Group names start with a capital letter, but %q starts small.", st.Name),
					fmt.Sprintf("Write it like: a %s has", capitalise(st.Name)))
			}
			if _, exists := c.groups[st.Name]; exists {
				return c.errorAt(st.Line, st.Column,
					fmt.Sprintf("There are two groups called %q.", st.Name),
					fmt.Sprintf("Rename one of them; every group name must be different. The first %s is in %s.", st.Name, c.declFiles["group:"+st.Name]))
			}
			c.declFiles["group:"+st.Name] = c.file
			c.groups[st.Name] = &GroupInfo{Name: st.Name, Decl: st}
			c.groupOrder = append(c.groupOrder, st.Name)
		case *parser.TaskDecl:
			seenOther[c.file] = true
			if err := c.collectTaskName(st); err != nil {
				return err
			}
		default:
			seenOther[c.file] = true
		}
	}
	// Input names must not hide a task or group name: the parser
	// reads a known task name as a call, so such an input could
	// never be read back.
	for _, stmt := range c.program.Statements {
		decl, ok := stmt.(*parser.TaskDecl)
		if !ok {
			continue
		}
		seen := map[string]bool{}
		for _, input := range decl.Inputs {
			if isCapitalName(input.Name) {
				return c.errorAt(input.Line, input.Column,
					fmt.Sprintf("Input names start with a small letter, but %q starts with a capital.", input.Name),
					fmt.Sprintf("Write it like: %s", strings.ToLower(input.Name[:1])+input.Name[1:]))
			}
			if seen[input.Name] {
				return c.errorAt(input.Line, input.Column,
					fmt.Sprintf("The task %q has two inputs called %q.", decl.Name, input.Name),
					"Give every input a different name.")
			}
			seen[input.Name] = true
			if _, isTask := c.tasks[input.Name]; isTask {
				return c.errorAt(input.Line, input.Column,
					fmt.Sprintf("The input %q has the same name as a task, so it could never be read.", input.Name),
					"Rename the input or the task.")
			}
		}
	}
	return nil
}

func (c *checker) collectTaskName(st *parser.TaskDecl) error {
	if isCapitalName(st.Name) {
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("Task names start with a small letter, but %q starts with a capital.", st.Name),
			fmt.Sprintf("Write it like: to %s", strings.ToLower(st.Name[:1])+st.Name[1:]))
	}
	if st.Group != "" {
		if !isCapitalName(st.Group) {
			return c.errorAt(st.Line, st.Column,
				fmt.Sprintf("Group names start with a capital letter, but %q starts small.", st.Group),
				fmt.Sprintf("Write the method like: to %s.%s", capitalise(st.Group), st.Name))
		}
		if c.methods[st.Group] == nil {
			c.methods[st.Group] = map[string]*taskSig{}
		}
		if _, exists := c.methods[st.Group][st.Name]; exists {
			return c.errorAt(st.Line, st.Column,
				fmt.Sprintf("The group %s already has a method called %q.", st.Group, st.Name),
				fmt.Sprintf("Rename one of them; every method name in a group must be different. The first one is in %s.", c.declFiles["method:"+st.Group+"."+st.Name]))
		}
		c.declFiles["method:"+st.Group+"."+st.Name] = c.file
		c.methods[st.Group][st.Name] = &taskSig{pub: &TaskSig{Name: st.Name, Group: st.Group, Decl: st}}
		return nil
	}
	if _, exists := c.tasks[st.Name]; exists {
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("There are two tasks called %q.", st.Name),
			fmt.Sprintf("Rename one of them; every task name must be different. The first %s is in %s.", st.Name, c.declFiles["task:"+st.Name]))
	}
	c.declFiles["task:"+st.Name] = c.file
	c.tasks[st.Name] = &taskSig{pub: &TaskSig{Name: st.Name, Decl: st}}
	return nil
}

// componentUseBase reports whether a use name is a copy-in
// component (sidebar) or a numbered preset (sidebar-01), and
// returns its base kind.
func componentUseBase(name string) (string, bool) {
	for _, kind := range []string{"sidebar", "prompt", "message", "card", "statusbar"} {
		if name == kind {
			return kind, true
		}
		if len(name) > len(kind)+1 && name[:len(kind)+1] == kind+"-" {
			rest := name[len(kind)+1:]
			digits := len(rest) > 0
			for _, r := range rest {
				if r < '0' || r > '9' {
					digits = false
				}
			}
			if digits {
				return kind, true
			}
		}
	}
	return "", false
}

func (c *checker) checkUse(st *parser.UseStatement, seenOther bool) error {
	known := c.libs[st.Module]
	if _, isDecl := c.componentDecls[st.Module]; isDecl {
		known = true
	}
	for _, module := range knownModules {
		if st.Module == module {
			known = true
		}
	}
	if !known && st.Module == "web" {
		return c.errorAt(st.Line, st.Column,
			"web is an Official Tricks library, but it is not installed in this project.",
			"Install it with: tiki install web — then use web and the routes work exactly as written.")
	}
	if !known {
		if base, isComponent := componentUseBase(st.Module); isComponent {
			return c.errorAt(st.Line, st.Column,
				"use "+st.Module+" loads the copied "+base+" component from components/"+st.Module+".trx, but that file is not in this project yet.",
				"Copy it in with: tiki add @tui/"+st.Module+" — then use "+st.Module+" and edit components/"+st.Module+".trx to make it yours.")
		}
	}
	if !known && st.Module == "tui" {
		return c.errorAt(st.Line, st.Column,
			"tui is an Official Tricks library, but it is not installed in this project.",
			"Install it with: tiki install tui — then use tui and the screen works exactly as written.")
	}
	if !known {
		fix := "Standard library modules are: " + strings.Join(knownModules, ", ") + ". Write it like: use files. For a library, install it first: tricks tiki install " + st.Module
		if suggestion := closestName(st.Module, knownModules); suggestion != "" {
			fix = fmt.Sprintf("Did you mean use %s? Standard library modules are: %s.", suggestion, strings.Join(knownModules, ", "))
		}
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("I don't know a module or installed library called %q.", st.Module), fix)
	}
	if seenOther {
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("use %s must come at the top of the file, before everything else.", st.Module),
			fmt.Sprintf("Move the use %s line to the very top.", st.Module))
	}
	if c.fileUses[c.file][st.Module] {
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("use %s is written twice in %s.", st.Module, c.file),
			"Keep one use line for each module in a file. Another file may use the same module with its own use line.")
	}
	if st.Module == "go" && st.Path == "" {
		return c.errorAt(st.Line, st.Column,
			"use go needs the Go package path in quotes.",
			"Write it like: use go \"database/sql\"")
	}
	if st.Module != "go" && st.Path != "" {
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("use %s does not take a path.", st.Module),
			fmt.Sprintf("Write it on its own: use %s", st.Module))
	}
	if st.Module == "go" {
		return c.errorAt(st.Line, st.Column,
			"use go is recognised, but the Go escape hatch is not implemented yet; it arrives in a later phase.",
			"Remove this use line for now. The standard library modules are: files, json, http, time, math, env, text, uuid.")
	}
	if c.fileUses[c.file] == nil {
		c.fileUses[c.file] = map[string]bool{}
	}
	c.fileUses[c.file][st.Module] = true
	if !c.uses[st.Module] {
		c.uses[st.Module] = true
		c.info.Uses = append(c.info.Uses, st.Module)
	}
	return nil
}

func isCapitalName(name string) bool {
	if name == "" {
		return false
	}
	r := []rune(name)[0]
	return r >= 'A' && r <= 'Z'
}

func capitalise(name string) string {
	if name == "" {
		return name
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// resolveTypeRef resolves a written type: number, decimal, text,
// bool, a group name, or list of <type>.
func (c *checker) resolveTypeRef(ref *parser.TypeRef) (Type, error) {
	switch ref.Name {
	case "number":
		return simple(Number), nil
	case "decimal":
		return simple(Decimal), nil
	case "text":
		return simple(Text), nil
	case "bool":
		return simple(Bool), nil
	case "time":
		return simple(Time), nil
	case "list":
		if ref.Elem == nil {
			return Type{}, c.errorAt(ref.Line, ref.Column,
				"list needs to say what it holds.",
				"Write the type like: list of text")
		}
		elem, err := c.resolveTypeRef(ref.Elem)
		if err != nil {
			return Type{}, err
		}
		return listOf(elem), nil
	case "nothing":
		return simple(Nothing), nil
	case "map":
		if ref.Key == nil || ref.Elem == nil {
			return Type{}, c.errorAt(ref.Line, ref.Column,
				"map needs to say its key and value types.",
				"Write the type like: map of text to number")
		}
		key, err := c.resolveTypeRef(ref.Key)
		if err != nil {
			return Type{}, err
		}
		elem, err := c.resolveTypeRef(ref.Elem)
		if err != nil {
			return Type{}, err
		}
		return mapOf(key, elem), nil
	case "channel":
		if ref.Elem == nil {
			return Type{}, c.errorAt(ref.Line, ref.Column,
				"channel needs to say what it carries.",
				"Write the type like: channel of text")
		}
		elem, err := c.resolveTypeRef(ref.Elem)
		if err != nil {
			return Type{}, err
		}
		return Type{Kind: Channel, Elem: &elem}, nil
	}
	if _, ok := c.groups[ref.Name]; ok {
		return groupType(ref.Name), nil
	}
	candidates := append([]string{"number", "decimal", "text", "bool", "time", "list of text", "channel of text"}, c.groupOrder...)
	fix := "Tricks types are written as words: number, decimal, text, bool, time, a group name like User, or list of text."
	if suggestion := closestName(ref.Name, candidates); suggestion != "" {
		fix = fmt.Sprintf("Did you mean %q? %s", suggestion, fix)
	}
	return Type{}, c.errorAt(ref.Line, ref.Column,
		fmt.Sprintf("I don't know a type called %q.", ref.Name), fix)
}

// resolveGroups resolves every group's fields: written types,
// defaults, duplicates, and direct self-containment.
func (c *checker) resolveGroups() error {
	for _, name := range c.groupOrder {
		group := c.groups[name]
		c.setFile(group.Decl)
		seen := map[string]bool{}
		for _, field := range group.Decl.Fields {
			if !isCapitalName(field.Name) {
				return c.errorAt(field.Line, field.Column,
					fmt.Sprintf("Field names start with a capital letter, but %q starts small.", field.Name),
					fmt.Sprintf("Write it like: %s text", capitalise(field.Name)))
			}
			if seen[field.Name] {
				return c.errorAt(field.Line, field.Column,
					fmt.Sprintf("The group %s has two fields called %q.", name, field.Name),
					"Give every field a different name.")
			}
			seen[field.Name] = true
			info := FieldInfo{Name: field.Name, Line: field.Line, Column: field.Column}
			if field.Type != nil {
				typ, err := c.resolveTypeRef(field.Type)
				if err != nil {
					return err
				}
				info.Type = typ
			}
			if field.Default != nil {
				info.HasDefault = true
				info.Default = field.Default
				defaultType, err := c.checkFieldDefault(group, field)
				if err != nil {
					return err
				}
				if field.Type == nil {
					info.Type = defaultType
				} else if !assignable(info.Type, exprResult{typ: defaultType}) {
					return c.errorExpr(field.Default,
						fmt.Sprintf("The default for %s is %s, but the field is %s.", field.Name, defaultType, info.Type),
						fmt.Sprintf("Give %s a %s default, or change the field type.", field.Name, info.Type))
				}
			}
			if containsChannel(info.Type) {
				return c.errorAt(field.Line, field.Column,
					fmt.Sprintf("The field %s cannot hold a channel, because a group value is data that can be turned into json.", field.Name),
					"Keep the channel in its own variable beside the group value.")
			}
			if field.Type == nil && field.Default == nil {
				return c.errorAt(field.Line, field.Column,
					fmt.Sprintf("The field %s needs a type or a default value.", field.Name),
					fmt.Sprintf("Write it like: %s text, or with a default: %s = \"\"", field.Name, field.Name))
			}
			group.Fields = append(group.Fields, info)
		}
		c.info.Groups[name] = group
	}
	// A group cannot hold itself directly (a User inside a User
	// would be endless); a list of itself is fine.
	for _, name := range c.groupOrder {
		if cycle := c.groupCycle(name, map[string]bool{}); cycle != "" {
			group := c.groups[name]
			c.setFile(group.Decl)
			return c.errorAt(group.Decl.Line, group.Decl.Column,
				fmt.Sprintf("The group %s holds itself through %s, which would be endless.", name, cycle),
				"Hold a list of the group instead, like: Friends list of User")
		}
	}
	// Methods must belong to a group that exists.
	for _, groupName := range sortedKeys(c.methods) {
		if _, ok := c.groups[groupName]; !ok {
			for _, sig := range c.methods[groupName] {
				c.setFile(sig.pub.Decl)
				fix := "Define the group first, like: a " + groupName + " has, with its fields indented under it."
				if suggestion := closestName(groupName, c.groupOrder); suggestion != "" {
					fix = fmt.Sprintf("Did you mean the group %q? Check the spelling.", suggestion)
				}
				return c.errorAt(sig.pub.Decl.Line, sig.pub.Decl.Column,
					fmt.Sprintf("This method belongs to a group called %q, but there is no such group.", groupName), fix)
			}
		}
	}
	return nil
}

func (c *checker) groupCycle(name string, visiting map[string]bool) string {
	if visiting[name] {
		return name
	}
	visiting[name] = true
	defer delete(visiting, name)
	group := c.groups[name]
	if group == nil {
		return ""
	}
	for _, field := range group.Fields {
		if field.Type.Kind == Group {
			if cycle := c.groupCycle(field.Type.Name, visiting); cycle != "" {
				return cycle
			}
		}
	}
	return ""
}

// checkFieldDefault checks a field default in an empty scope:
// defaults are plain values, not calls, asks or variables, so
// building a group can never fail or read changing state.
func (c *checker) checkFieldDefault(group *GroupInfo, field parser.FieldDecl) (Type, error) {
	if bad := findNonDefault(field.Default); bad != nil {
		line, column := posOf(bad)
		return Type{}, c.errorAt(line, column,
			fmt.Sprintf("The default for %s must be a plain value.", field.Name),
			"Use a number, text, yes/no, a list or map of plain values, or another group built from plain values. Set anything else after building the value.")
	}
	savedTask, savedReceiver := c.currentTask, c.receiverGroup
	c.currentTask, c.receiverGroup = nil, ""
	result, err := c.checkExpr(field.Default, newScope(nil))
	c.currentTask, c.receiverGroup = savedTask, savedReceiver
	if err != nil {
		return Type{}, err
	}
	if result.typ.Kind == Nothing {
		return Type{}, c.errorExpr(field.Default,
			fmt.Sprintf("The default for %s cannot be nothing.", field.Name),
			"Give it a real default value, like 0, \"\" or no.")
	}
	return result.typ, nil
}

// findNonDefault returns the first sub-expression that may not
// appear in a field default, or nil.
func findNonDefault(expr parser.Expression) parser.Expression {
	switch e := expr.(type) {
	case *parser.Call, *parser.MethodCall, *parser.Ask, *parser.Conversion,
		*parser.OrElse, *parser.ModulePhrase, *parser.Variable, *parser.Property,
		*parser.ChannelExpr, *parser.ReceiveExpr, *parser.WebHelperExpr:
		return expr
	case *parser.Binary:
		if bad := findNonDefault(e.Left); bad != nil {
			return bad
		}
		return findNonDefault(e.Right)
	case *parser.Unary:
		return findNonDefault(e.Value)
	case *parser.IsEmpty:
		return findNonDefault(e.Value)
	case *parser.ListLiteral:
		for _, item := range e.Items {
			if bad := findNonDefault(item); bad != nil {
				return bad
			}
		}
	case *parser.MapLiteral:
		for _, pair := range e.Pairs {
			if bad := findNonDefault(pair.Key); bad != nil {
				return bad
			}
			if bad := findNonDefault(pair.Value); bad != nil {
				return bad
			}
		}
	case *parser.Index:
		return expr
	case *parser.GroupConstruct:
		for _, field := range e.Fields {
			if bad := findNonDefault(field.Value); bad != nil {
				return bad
			}
		}
	case *parser.StringLiteral:
		for _, part := range e.Parts {
			if part.Value != nil {
				return expr
			}
		}
	}
	return nil
}

// buildSignatures fills in task/method signatures from written
// types and the preset, leaving slots for what must be inferred.
func (c *checker) buildSignatures() {
	build := func(sig *taskSig, preset *TaskSig) {
		decl := sig.pub.Decl
		sig.pub.Inputs = nil
		sig.inputSlots = nil
		for i, input := range decl.Inputs {
			info := InputInfo{Name: input.Name}
			var slot *inferSlot
			switch {
			case input.Type != nil:
				// Resolved in checkTaskBody's caller path below;
				// a bad type name is reported there. Here we only
				// need a placeholder until then.
				if typ, err := c.resolveTypeRef(input.Type); err == nil {
					info.Type = typ
				} else {
					info.Type = simple(Unknown)
					slot = &inferSlot{}
				}
			case preset != nil && i < len(preset.Inputs):
				info.Type = preset.Inputs[i].Type
			default:
				info.Type = simple(Unknown)
				slot = &inferSlot{}
			}
			sig.pub.Inputs = append(sig.pub.Inputs, info)
			sig.inputSlots = append(sig.inputSlots, slot)
		}
		switch {
		case decl.ReturnType != nil:
			if typ, err := c.resolveTypeRef(decl.ReturnType); err == nil && typ.Kind != Nothing {
				sig.pub.ReturnType = &typ
			}
			sig.returnKnown = true
		case preset != nil:
			if preset.ReturnType != nil {
				typ := *preset.ReturnType
				sig.pub.ReturnType = &typ
			}
			sig.returnKnown = true
		default:
			sig.returnSlot = &inferSlot{}
		}
		if preset != nil {
			sig.pub.CanFail = preset.CanFail
			sig.pub.Native = preset.Native
			sig.pub.NativeLib = preset.NativeLib
		}
		if decl.Native {
			sig.pub.CanFail = decl.NativeCanFail
			sig.observedFail = decl.NativeCanFail
		}
		// A fail written in the body (outside try) settles CanFail
		// before any caller is checked, recursion included.
		if c.bodyCanFail(decl.Body) {
			sig.pub.CanFail = true
			sig.observedFail = true
		}
	}
	for name, sig := range c.tasks {
		var preset *TaskSig
		if c.preset != nil {
			preset = c.preset.tasks[name]
		}
		build(sig, preset)
		c.info.Tasks[name] = sig.pub
	}
	for groupName, methods := range c.methods {
		c.info.Methods[groupName] = map[string]*TaskSig{}
		for name, sig := range methods {
			var preset *TaskSig
			if c.preset != nil && c.preset.methods[groupName] != nil {
				preset = c.preset.methods[groupName][name]
			}
			build(sig, preset)
			c.info.Methods[groupName][name] = sig.pub
		}
	}
}

// prepareGlobals pre-declares top-level variables so tasks can read
// them wherever they are defined. Main still has to declare a
// variable before using it there (see checkAssign/checkExpr).
func (c *checker) prepareGlobals() {
	c.globalScope = newScope(nil)
	for _, stmt := range c.program.Statements {
		assign, ok := stmt.(*parser.AssignStatement)
		if !ok || isCapitalName(assign.Name) {
			continue
		}
		if _, exists := c.globalScope.vars[assign.Name]; exists {
			continue
		}
		sym := &symbol{
			name: assign.Name, keep: assign.Keep, global: true,
			line: assign.Line, column: assign.Column,
		}
		if c.preset != nil {
			if typ, ok := c.preset.globals[assign.Name]; ok {
				sym.typ = typ
			}
		}
		if sym.typ.Kind == Unknown {
			sym.infer = &inferSlot{}
		}
		c.globalScope.vars[assign.Name] = sym
		c.globalScope.order = append(c.globalScope.order, sym)
	}
}

// checkMain checks the top-level statements that are not
// declarations, in order, then reports unused top-level variables.
func (c *checker) checkMain() error {
	for _, stmt := range c.program.Statements {
		switch stmt.(type) {
		case *parser.UseStatement, *parser.GroupDecl, *parser.TaskDecl:
			continue
		}
		c.setFile(stmt)
		if c.startSeen {
			return c.afterStartError(stmt)
		}
		if c.tuiStartSeen {
			return c.afterStartScreenError(stmt)
		}
		c.inMainTop = true
		err := c.checkStatement(stmt, c.globalScope)
		c.inMainTop = false
		if err != nil {
			return err
		}
	}
	if (c.routeCount > 0 || c.serveCount > 0) && !c.startSeen {
		at := c.firstRoute
		line, column := 1, 1
		if at != nil {
			line, column = at.Line, at.Column
			c.setFile(at)
		}
		return c.errorAt(line, column,
			"These routes never start, because the program has no start line.",
			"Add start 8080 after the routes. That is the line that begins listening for requests.")
	}
	if c.screenSeen && !c.tuiStartSeen {
		c.setFile(c.screenStmt)
		return c.errorAt(c.screenStmt.Line, c.screenStmt.Column,
			"This screen never starts, because the program has no start screen line.",
			"Add start screen after the screen block and its handlers. That is the line that draws the screen and waits for keys.")
	}
	if c.beforeSeen && c.routeCount == 0 {
		return c.errorAt(1, 1,
			"before every request has no routes to run before.",
			"Add a route like get \"/\" with its block, then start 8080, or remove the before block.")
	}
	for _, sym := range c.globalScope.order {
		c.info.GlobalTypes[sym.name] = resolvedGlobalType(sym)
		if sym.referencedFromTask || sym.referencedFromWeb {
			c.info.HoistedGlobals[sym.name] = true
		}
	}
	if err := c.checkUnused(c.globalScope); err != nil {
		return err
	}
	c.computeShared()
	return nil
}

func resolvedGlobalType(sym *symbol) Type {
	if sym.typ.Kind != Unknown {
		return sym.typ
	}
	if sym.infer != nil && sym.infer.hint != nil {
		return *sym.infer.hint
	}
	return simple(Text)
}

// collectPreset snapshots the signatures and global types this
// pass resolved, with inference defaults applied: an input nothing
// pinned down is text, and a task that gives a value of still
// unknown type gives text.
func (c *checker) collectPreset() *presetState {
	preset := &presetState{
		tasks:   map[string]*TaskSig{},
		methods: map[string]map[string]*TaskSig{},
		globals: map[string]Type{},
	}
	finalise := func(sig *taskSig) *TaskSig {
		out := &TaskSig{
			Name: sig.pub.Name, Group: sig.pub.Group, Decl: sig.pub.Decl,
			CanFail: sig.pub.CanFail || sig.observedFail,
			Native:  sig.pub.Native, NativeLib: sig.pub.NativeLib,
		}
		for i, input := range sig.pub.Inputs {
			typ := input.Type
			if typ.Kind == Unknown {
				if i < len(sig.inputSlots) && sig.inputSlots[i] != nil && sig.inputSlots[i].hint != nil {
					typ = *sig.inputSlots[i].hint
				} else {
					typ = simple(Text)
				}
			}
			out.Inputs = append(out.Inputs, InputInfo{Name: input.Name, Type: typ})
		}
		switch {
		case sig.pub.Decl.Native:
			if sig.pub.ReturnType != nil {
				typ := *sig.pub.ReturnType
				out.ReturnType = &typ
			}
		case sig.pub.Decl.ReturnType != nil && sig.pub.ReturnType != nil:
			typ := *sig.pub.ReturnType
			out.ReturnType = &typ
		case len(sig.giveTypes) > 0:
			typ := giveResultType(sig)
			out.ReturnType = &typ
		case sig.pub.ReturnType != nil:
			typ := *sig.pub.ReturnType
			out.ReturnType = &typ
		case sig.returnSlot != nil && sig.returnSlot.hint != nil:
			typ := *sig.returnSlot.hint
			out.ReturnType = &typ
		}
		return out
	}
	for name, sig := range c.tasks {
		preset.tasks[name] = finalise(sig)
		// Keep Info in step with the finalised signature.
		c.info.Tasks[name] = preset.tasks[name]
	}
	for groupName, methods := range c.methods {
		preset.methods[groupName] = map[string]*TaskSig{}
		if c.info.Methods[groupName] == nil {
			c.info.Methods[groupName] = map[string]*TaskSig{}
		}
		for name, sig := range methods {
			preset.methods[groupName][name] = finalise(sig)
			c.info.Methods[groupName][name] = preset.methods[groupName][name]
		}
	}
	if c.globalScope != nil {
		for _, sym := range c.globalScope.order {
			preset.globals[sym.name] = resolvedGlobalType(sym)
		}
	}
	return preset
}

// giveResultType unifies the types a task gives. Plain numbers
// adapt to decimal; anything else was already reported while
// checking the body.
func giveResultType(sig *taskSig) Type {
	result := sig.giveTypes[0]
	for _, next := range sig.giveTypes[1:] {
		if equalTypes(result.typ, next.typ) {
			continue
		}
		if result.typ.isNumeric() && next.typ.isNumeric() &&
			(result.plainNumber || next.plainNumber) {
			result = exprResult{typ: simple(Decimal)}
			continue
		}
		if result.typ.Kind == Unknown && next.typ.Kind != Unknown {
			result = next
		}
	}
	if result.typ.Kind == Unknown {
		if sig.returnSlot != nil && sig.returnSlot.hint != nil {
			return *sig.returnSlot.hint
		}
		return simple(Text)
	}
	return result.typ
}

// changedFromPreset reports whether this pass learned anything the
// preset did not already say.
func (c *checker) changedFromPreset() bool {
	if c.preset == nil {
		return true
	}
	collected := c.collectPreset()
	if len(collected.tasks) != len(c.preset.tasks) ||
		len(collected.methods) != len(c.preset.methods) ||
		len(collected.globals) != len(c.preset.globals) {
		return true
	}
	sameSig := func(a, b *TaskSig) bool {
		if a == nil || b == nil || a.CanFail != b.CanFail || a.Native != b.Native ||
			a.NativeLib != b.NativeLib || len(a.Inputs) != len(b.Inputs) {
			return false
		}
		for i := range a.Inputs {
			if !equalTypes(a.Inputs[i].Type, b.Inputs[i].Type) {
				return false
			}
		}
		if (a.ReturnType == nil) != (b.ReturnType == nil) {
			return false
		}
		return a.ReturnType == nil || equalTypes(*a.ReturnType, *b.ReturnType)
	}
	for name, sig := range collected.tasks {
		if !sameSig(sig, c.preset.tasks[name]) {
			return true
		}
	}
	for groupName, methods := range collected.methods {
		for name, sig := range methods {
			if c.preset.methods[groupName] == nil || !sameSig(sig, c.preset.methods[groupName][name]) {
				return true
			}
		}
	}
	for name, typ := range collected.globals {
		if !equalTypes(typ, c.preset.globals[name]) {
			return true
		}
	}
	return false
}

// checkTaskBody checks one task or method body with its inputs,
// receiver fields (for a method), and top-level variables in scope.
func (c *checker) checkTaskBody(decl *parser.TaskDecl) error {
	c.setFile(decl)
	var sig *taskSig
	if decl.Group != "" {
		sig = c.methods[decl.Group][decl.Name]
	} else {
		sig = c.tasks[decl.Name]
	}
	// Written types that do not resolve are reported here, where
	// the declaration is in hand.
	for _, input := range decl.Inputs {
		if input.Type != nil {
			if _, err := c.resolveTypeRef(input.Type); err != nil {
				return err
			}
		}
	}
	if decl.ReturnType != nil {
		if _, err := c.resolveTypeRef(decl.ReturnType); err != nil {
			return err
		}
	}
	if decl.Native {
		return c.validateNativeDecl(decl, sig)
	}

	scope := newScope(c.globalScope)
	for i, input := range decl.Inputs {
		sym := &symbol{
			name: input.Name, typ: sig.pub.Inputs[i].Type,
			exemptUnused: true, line: input.Line, column: input.Column,
		}
		if i < len(sig.inputSlots) {
			sym.infer = sig.inputSlots[i]
		}
		scope.vars[input.Name] = sym
		scope.order = append(scope.order, sym)
	}
	if decl.Group != "" {
		group := c.groups[decl.Group]
		for _, field := range group.Fields {
			sym := &symbol{
				name: field.Name, typ: field.Type, field: field.Name,
				exemptUnused: true, line: field.Line, column: field.Column,
			}
			scope.vars[field.Name] = sym
			scope.order = append(scope.order, sym)
		}
		self := &symbol{name: "self", typ: groupType(decl.Group), exemptUnused: true, line: decl.Line, column: decl.Column}
		scope.vars["self"] = self
		scope.order = append(scope.order, self)
	}

	savedTask, savedReceiver := c.currentTask, c.receiverGroup
	savedTry, savedOrElse, savedLoop := c.tryDepth, c.orElseDepth, c.loopDepth
	c.currentTask, c.receiverGroup = sig, decl.Group
	c.tryDepth, c.orElseDepth, c.loopDepth = 0, 0, 0
	err := c.checkStatements(decl.Body, scope)
	c.currentTask, c.receiverGroup = savedTask, savedReceiver
	c.tryDepth, c.orElseDepth, c.loopDepth = savedTry, savedOrElse, savedLoop
	if err != nil {
		return err
	}
	if err := c.checkUnused(scope); err != nil {
		return err
	}
	return c.checkGivePaths(decl, sig)
}

// checkGivePaths enforces spec 3.11: a task that gives a value
// must give one on every path (or fail), and bare give cannot mix
// with give <value>.
func (c *checker) checkGivePaths(decl *parser.TaskDecl, sig *taskSig) error {
	if sig.giveBare && len(sig.giveTypes) > 0 {
		return c.errorAt(sig.giveValueLine, decl.Column,
			fmt.Sprintf("The task %q sometimes gives a value and sometimes gives nothing.", decl.Name),
			"Give a value on every path, or remove the value from every give.")
	}
	wantsValue := decl.ReturnType != nil || len(sig.giveTypes) > 0
	if wantsValue && !statementsDefinitelyGive(decl.Body) {
		return c.errorAt(decl.Line, decl.Column,
			fmt.Sprintf("The task %q gives a value on only some paths, so a caller could be left with nothing.", decl.Name),
			"Add a give at the end of the task, or give a value in every branch (an else helps). Failing with fail also counts.")
	}
	return nil
}

// statementsDefinitelyGive reports whether every path through the
// statements ends in give or fail.
func statementsDefinitelyGive(statements []parser.Statement) bool {
	for _, stmt := range statements {
		if statementDefinitelyGives(stmt) {
			return true
		}
	}
	return false
}

func statementDefinitelyGives(stmt parser.Statement) bool {
	switch st := stmt.(type) {
	case *parser.GiveStatement:
		return st.Value != nil
	case *parser.FailStatement:
		return true
	case *parser.IfStatement:
		if st.Else == nil {
			return false
		}
		for _, branch := range st.Branches {
			if !statementsDefinitelyGive(branch.Body) {
				return false
			}
		}
		return statementsDefinitelyGive(st.Else)
	case *parser.CheckStatement:
		if st.Else == nil {
			return false
		}
		for _, arm := range st.Cases {
			if !statementsDefinitelyGive(arm.Body) {
				return false
			}
		}
		return statementsDefinitelyGive(st.Else)
	case *parser.TryStatement:
		// The try may fail before giving, so the catch must give too.
		return statementsDefinitelyGive(st.Body) && statementsDefinitelyGive(st.Catch)
	}
	return false
}

// bodyCanFail scans a task body for failures that are not handled
// inside it: fail, a call to a task already known to fail, or a
// conversion from a value that might be text. It is a first
// estimate; checking the body records the exact facts.
func (c *checker) bodyCanFail(statements []parser.Statement) bool {
	for _, stmt := range statements {
		if c.statementCanFail(stmt, false) {
			return true
		}
	}
	return false
}

func (c *checker) statementCanFail(stmt parser.Statement, handled bool) bool {
	switch st := stmt.(type) {
	case *parser.FailStatement:
		return !handled
	case *parser.TryStatement:
		// Inside try failures are caught; in catch they propagate.
		return c.statementsCanFail(st.Catch, handled)
	case *parser.IfStatement:
		for _, branch := range st.Branches {
			if c.exprCanFail(branch.Cond, handled) || c.statementsCanFail(branch.Body, handled) {
				return true
			}
		}
		return c.statementsCanFail(st.Else, handled)
	case *parser.CheckStatement:
		if c.exprCanFail(st.Subject, handled) {
			return true
		}
		for _, arm := range st.Cases {
			if c.exprCanFail(arm.Value, handled) || c.statementsCanFail(arm.Body, handled) {
				return true
			}
		}
		return c.statementsCanFail(st.Else, handled)
	case *parser.RepeatStatement:
		return c.exprCanFail(st.Count, handled) || c.statementsCanFail(st.Body, handled)
	case *parser.ForRangeStatement:
		return c.exprCanFail(st.From, handled) || c.exprCanFail(st.To, handled) ||
			c.statementsCanFail(st.Body, handled)
	case *parser.ForEachStatement:
		return c.exprCanFail(st.Iterable, handled) || c.statementsCanFail(st.Body, handled)
	case *parser.WhileStatement:
		return c.exprCanFail(st.Cond, handled) || c.statementsCanFail(st.Body, handled)
	case *parser.SayStatement:
		return c.exprCanFail(st.Value, handled)
	case *parser.AssignStatement:
		return c.exprCanFail(st.Value, handled)
	case *parser.IndexAssignStatement:
		return c.exprCanFail(st.Target, handled) || c.exprCanFail(st.Value, handled)
	case *parser.FieldAssignStatement:
		return c.exprCanFail(st.Target, handled) || c.exprCanFail(st.Value, handled)
	case *parser.AddStatement:
		return c.exprCanFail(st.Value, handled)
	case *parser.SubtractStatement:
		return c.exprCanFail(st.Value, handled)
	case *parser.RemoveStatement:
		return c.exprCanFail(st.Value, handled)
	case *parser.GiveStatement:
		return st.Value != nil && c.exprCanFail(st.Value, handled)
	case *parser.ExpectStatement:
		return c.exprCanFail(st.Value, handled)
	case *parser.ExprStatement:
		return c.exprCanFail(st.Value, handled)
	case *parser.BackgroundStatement:
		// Background failures are reported where they happen;
		// they never reach the code that launched the block.
		return false
	case *parser.TogetherStatement:
		if handled {
			return false
		}
		for _, branch := range st.Body {
			if c.statementCanFail(branch, false) {
				return true
			}
		}
		return false
	case *parser.SendStatement:
		return c.exprCanFail(st.Value, handled) || c.exprCanFail(st.Channel, handled)
	case *parser.RedirectStatement:
		return c.exprCanFail(st.Target, handled)
	case *parser.StartStatement:
		return c.exprCanFail(st.Port, handled)
	case *parser.ServeStatement:
		return c.exprCanFail(st.Folder, handled) || c.exprCanFail(st.At, handled)
	case *parser.RouteStatement, *parser.BeforeStatement:
		// Route and before bodies answer requests; their
		// failures become responses, not program failures.
		return false
	}
	return false
}

func (c *checker) statementsCanFail(statements []parser.Statement, handled bool) bool {
	for _, stmt := range statements {
		if c.statementCanFail(stmt, handled) {
			return true
		}
	}
	return false
}

func (c *checker) exprCanFail(expr parser.Expression, handled bool) bool {
	switch e := expr.(type) {
	case *parser.Call:
		if handled {
			return c.argsCanFail(e.Args, handled)
		}
		if sig, ok := c.tasks[e.Name]; ok && sig.pub.CanFail {
			return true
		}
		// A bare method call, or a call to a task defined later
		// in another file: assume it can fail only when a method
		// of that name is already known to.
		for _, methods := range c.methods {
			if sig, ok := methods[e.Name]; ok && sig.pub.CanFail {
				return true
			}
		}
		return c.argsCanFail(e.Args, handled)
	case *parser.MethodCall:
		if c.exprCanFail(e.Base, handled) || c.argsCanFail(e.Args, handled) {
			return true
		}
		if handled {
			return false
		}
		for _, methods := range c.methods {
			if sig, ok := methods[e.Name]; ok && sig.pub.CanFail {
				return true
			}
		}
		return false
	case *parser.Conversion:
		if c.exprCanFail(e.Value, handled) {
			return true
		}
		if handled || e.To == "text" {
			return false
		}
		// Converting a plain number cannot fail; anything else
		// might be text. The exact fact is recorded while checking.
		if _, isNumber := e.Value.(*parser.NumberLiteral); isNumber {
			return false
		}
		return true
	case *parser.OrElse:
		// The value side is protected; the fallback is not.
		return c.exprCanFail(e.Fallback, handled)
	case *parser.Binary:
		return c.exprCanFail(e.Left, handled) || c.exprCanFail(e.Right, handled)
	case *parser.Unary:
		return c.exprCanFail(e.Value, handled)
	case *parser.IsEmpty:
		return c.exprCanFail(e.Value, handled)
	case *parser.Index:
		return c.exprCanFail(e.Base, handled) || c.exprCanFail(e.Index, handled)
	case *parser.Property:
		if c.exprCanFail(e.Base, handled) {
			return true
		}
		if handled {
			return false
		}
		for _, methods := range c.methods {
			if sig, ok := methods[e.Name]; ok && sig.pub.CanFail {
				return true
			}
		}
		return false
	case *parser.ListLiteral:
		return c.argsCanFail(e.Items, handled)
	case *parser.MapLiteral:
		for _, pair := range e.Pairs {
			if c.exprCanFail(pair.Key, handled) || c.exprCanFail(pair.Value, handled) {
				return true
			}
		}
	case *parser.GroupConstruct:
		for _, field := range e.Fields {
			if c.exprCanFail(field.Value, handled) {
				return true
			}
		}
	case *parser.StringLiteral:
		for _, part := range e.Parts {
			if part.Value != nil && c.exprCanFail(part.Value, handled) {
				return true
			}
		}
	case *parser.Ask:
		return c.exprCanFail(e.Prompt, handled)
	case *parser.ModulePhrase:
		if c.argsCanFail(e.Args, handled) {
			return true
		}
		return !handled && modulePhraseCanFail(e)
	case *parser.ReceiveExpr:
		return c.exprCanFail(e.Channel, handled)
	case *parser.WebHelperExpr:
		// A bad request body fails with status 400 (spec 3.11).
		return !handled && e.Kind == "body"
	case *parser.ChannelExpr:
		return false
	}
	return false
}

func (c *checker) argsCanFail(args []parser.Expression, handled bool) bool {
	for _, arg := range args {
		if c.exprCanFail(arg, handled) {
			return true
		}
	}
	return false
}

// enforceFailure applies spec 3.11 to one thing that can fail: it
// must be inside try, protected by or else, or inside a task
// (which then passes the failure to its caller).
func (c *checker) enforceFailure(expr parser.Expression, what string) error {
	c.info.CanFail[expr] = true
	line, column := posOf(expr)
	return c.enforceFailureAt(line, column, what)
}

// enforceFailureAt is enforceFailure for a statement (together)
// rather than an expression.
func (c *checker) enforceFailureAt(line, column int, what string) error {
	if c.tryDepth > 0 || c.orElseDepth > 0 {
		return nil
	}
	// A route answers an unhandled failure with status 500 (or
	// the fail status), a background block reports it where it
	// happens, and a together block hands it to the together
	// statement, which is checked as a whole (spec 3.10, 3.11).
	if c.inRoute || c.inBackground > 0 || c.inTogether > 0 {
		return nil
	}
	if c.currentTask != nil {
		c.currentTask.observedFail = true
		c.currentTask.pub.CanFail = true
		return nil
	}
	return c.errorAt(line, column,
		fmt.Sprintf("%s can fail, and nothing here handles that failure.", what),
		"Wrap it in try with a catch problem under it, or give a fallback with or else, like: value or else 0. Inside a task the failure passes to the caller instead.")
}

// checkPhase4Statement handles the Phase 4 statements. It returns
// handled=false for statements the Phase 3 switch owns.
func (c *checker) checkPhase4Statement(stmt parser.Statement, s *scope) (bool, error) {
	if handled, err := c.checkTUIStatement(stmt, s); handled {
		return true, err
	}
	if handled, err := c.checkPhase5Statement(stmt, s); handled {
		return true, err
	}
	switch st := stmt.(type) {
	case *parser.TaskDecl:
		return true, c.errorAt(st.Line, st.Column,
			"Tasks are defined at the top level of the file, not inside a block.",
			"Move this to line to the left edge, outside every if, loop and task.")
	case *parser.GroupDecl:
		return true, c.errorAt(st.Line, st.Column,
			"Groups are defined at the top level of the file, not inside a block.",
			"Move this a ... has definition to the left edge.")
	case *parser.UseStatement:
		return true, c.errorAt(st.Line, st.Column,
			fmt.Sprintf("use %s belongs at the top of the file.", st.Module),
			fmt.Sprintf("Move the use %s line to the very top, before everything else.", st.Module))
	case *parser.GiveStatement:
		return true, c.checkGive(st, s)
	case *parser.FailStatement:
		return true, c.checkFail(st, s)
	case *parser.TryStatement:
		return true, c.checkTry(st, s)
	case *parser.ExpectStatement:
		if c.inRoute || c.inBackground > 0 || c.inTogether > 0 || c.inTUIHandler > 0 {
			return true, c.errorAt(st.Line, st.Column,
				"expect is a test check, so it cannot run inside a route, handler, background or together block.",
				"Move the expect into a *_test.trx file, or answer the request with fail and a status instead.")
		}
		c.info.ExpectFiles[st] = c.file
		value, err := c.checkExpr(st.Value, s)
		if err != nil {
			return true, err
		}
		if value.typ.Kind == Unknown {
			value.slot.suggest(simple(Bool))
			return true, nil
		}
		if value.typ.Kind != Bool {
			return true, c.errorExpr(st.Value,
				fmt.Sprintf("expect needs a yes or no check, but this is %s.", value.typ),
				"Compare it with something, like: expect total = 35")
		}
		return true, nil
	case *parser.FieldAssignStatement:
		return true, c.checkFieldAssign(st, s)
	case *parser.ExprStatement:
		return true, c.checkExprStatement(st, s)
	}
	return false, nil
}

func (c *checker) checkGive(st *parser.GiveStatement, s *scope) error {
	if handled, err := c.checkRouteGive(st, s); handled {
		return err
	}
	if c.currentTask == nil {
		return c.errorAt(st.Line, st.Column,
			"give only works inside a task, where it hands a value back to the caller, or inside a route, where it answers the request.",
			"Put it inside a to ... task or a route, or use say to print a value here.")
	}
	sig := c.currentTask
	if st.Value == nil {
		sig.giveBare = true
		if sig.pub.ReturnType != nil {
			return c.errorAt(st.Line, st.Column,
				fmt.Sprintf("This task gives %s, so a bare give hands back nothing.", *sig.pub.ReturnType),
				fmt.Sprintf("Give a %s value, like: give value", *sig.pub.ReturnType))
		}
		return nil
	}
	value, err := c.checkExpr(st.Value, s)
	if err != nil {
		return err
	}
	if value.typ.Kind == Nothing {
		return c.errorExpr(st.Value,
			"A task cannot give nothing.",
			"Give a real value, or use a bare give to hand back nothing at all.")
	}
	sig.giveTypes = append(sig.giveTypes, value)
	if sig.giveValueLine == 0 {
		sig.giveValueLine = st.Line
	}
	if sig.pub.Decl.ReturnType != nil && sig.pub.ReturnType != nil {
		if !assignable(*sig.pub.ReturnType, value) {
			return c.errorExpr(st.Value,
				fmt.Sprintf("This task gives %s, but this value is %s.", *sig.pub.ReturnType, value.typ),
				fmt.Sprintf("Give a %s value, or change the returns type on the to line.", *sig.pub.ReturnType))
		}
		if value.slot != nil {
			value.slot.suggest(*sig.pub.ReturnType)
		}
	} else if value.slot != nil && sig.returnSlot != nil {
		// give <input>: the return type follows the input type,
		// which the next pass will know.
		_ = value
	}
	// Every give must agree on one type.
	for _, earlier := range sig.giveTypes[:len(sig.giveTypes)-1] {
		if equalTypes(earlier.typ, value.typ) ||
			earlier.typ.Kind == Unknown || value.typ.Kind == Unknown {
			continue
		}
		if earlier.typ.isNumeric() && value.typ.isNumeric() &&
			(earlier.plainNumber || value.plainNumber) {
			continue
		}
		return c.errorExpr(st.Value,
			fmt.Sprintf("This task gives %s here, but %s on another path. A task gives one type.", value.typ, earlier.typ),
			"Make every give hand back the same type.")
	}
	return nil
}

func (c *checker) checkFail(st *parser.FailStatement, s *scope) error {
	if st.Status != 0 && (st.Status < 400 || st.Status > 599) {
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("fail %d is not an HTTP error status. Error statuses run from 400 to 599.", st.Status),
			"Write it like: fail 404 \"Not found\", or fail with just a message inside a task.")
	}
	if st.Status != 0 && c.inBackground > 0 {
		return c.errorAt(st.Line, st.Column,
			"fail with a status answers a web request, but a background block has no request to answer.",
			"Fail with just a message here, like: fail \"Something went wrong\". The background block reports it and stops.")
	}
	if st.Status != 0 && !c.inRoute && c.currentTask == nil {
		return c.errorAt(st.Line, st.Column,
			"fail with a status only works inside a web route, or inside a task a route calls.",
			"Here, fail with just a message, like: fail \"Something went wrong\", inside try or a task.")
	}
	message, err := c.checkExpr(st.Message, s)
	if err != nil {
		return err
	}
	if message.typ.Kind == Unknown {
		message.slot.suggest(simple(Text))
	} else if message.typ.Kind != Text {
		return c.errorExpr(st.Message,
			fmt.Sprintf("fail needs a text message, but this is %s.", message.typ),
			"Write the message in quotes, like: fail \"Cannot divide by zero\"")
	}
	if c.tryDepth > 0 || c.inRoute || c.inBackground > 0 || c.inTogether > 0 {
		return nil
	}
	if c.currentTask != nil {
		c.currentTask.observedFail = true
		c.currentTask.pub.CanFail = true
		return nil
	}
	return c.errorAt(st.Line, st.Column,
		"This fail is not handled anywhere, so the program would stop here.",
		"Wrap it in try with a catch problem under it, or move it into a task so the caller handles the failure.")
}

func (c *checker) checkTry(st *parser.TryStatement, s *scope) error {
	if isCapitalName(st.CatchName) {
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("The catch name starts with a small letter, like problem, but %q starts with a capital.", st.CatchName),
			"Write it like: catch problem")
	}
	c.tryDepth++
	err := c.checkBlock(st.Body, s)
	c.tryDepth--
	if err != nil {
		return err
	}
	catchScope := newScope(s)
	problem := &symbol{
		name: st.CatchName, typ: simple(Text), exemptUnused: true,
		line: st.Line, column: st.Column,
	}
	catchScope.vars[st.CatchName] = problem
	catchScope.order = append(catchScope.order, problem)
	if err := c.checkStatements(st.Catch, catchScope); err != nil {
		return err
	}
	c.info.CatchUsesProblem[st] = problem.read
	// Variables created in the catch block follow the usual rule;
	// problem itself is exempt.
	for _, sym := range catchScope.order {
		if sym != problem && !sym.read && !sym.loopVar && !sym.exemptUnused {
			return c.errorAt(sym.line, sym.column,
				fmt.Sprintf("The variable %q is created but never used.", sym.name),
				fmt.Sprintf("Use it, like say %s, or remove this line. This check catches spelling mistakes.", sym.name))
		}
	}
	return nil
}

// checkExprStatement checks a call used as a whole line. Anything
// that merely produces a value must store or say it instead.
func (c *checker) checkExprStatement(st *parser.ExprStatement, s *scope) error {
	c.allowVoidTop = true
	_, err := c.checkExpr(st.Value, s)
	c.allowVoidTop = false
	if err != nil {
		return err
	}
	switch value := st.Value.(type) {
	case *parser.Call, *parser.MethodCall, *parser.ModulePhrase:
		return nil
	case *parser.Property:
		if info := c.info.Properties[value]; info != nil && info.Kind == PropertyMethod {
			return nil
		}
		return c.errorAt(st.Line, st.Column,
			"This line reads a value but does nothing with it.",
			"Store it in a variable, or print it with say.")
	case *parser.OrElse:
		if _, isCall := value.Value.(*parser.Call); isCall {
			return nil
		}
		if _, isMethod := value.Value.(*parser.MethodCall); isMethod {
			return nil
		}
		if _, isPhrase := value.Value.(*parser.ModulePhrase); isPhrase {
			return nil
		}
		return c.errorAt(st.Line, st.Column,
			"This line works out a value but does nothing with it.",
			"Store it in a variable, like: result = value or else fallback")
	case *parser.Ask:
		return c.errorAt(st.Line, st.Column,
			"ask reads an answer, but this line throws it away.",
			"Store the answer, like: user_name = ask \"What is your name? \"")
	case *parser.GroupConstruct:
		return c.errorAt(st.Line, st.Column,
			fmt.Sprintf("This line builds a %s but does not store it anywhere.", value.Group),
			fmt.Sprintf("Store it in a variable, like: item = %s ...", value.Group))
	default:
		return c.errorAt(st.Line, st.Column,
			"This line works out a value but does nothing with it.",
			"Store it in a variable, or print it with say.")
	}
}

// checkFieldAssign checks ali.Email = value and chained forms.
func (c *checker) checkFieldAssign(st *parser.FieldAssignStatement, s *scope) error {
	target, ok := st.Target.(*parser.Property)
	if !ok {
		return c.errorExpr(st.Target,
			"Only a group field can be changed like this.",
			"Write it like: ali.Email = \"ali.new@example.com\"")
	}
	base, err := c.checkExpr(target.Base, s)
	if err != nil {
		return err
	}
	if base.typ.Kind == Unknown {
		// The base type is still being inferred; the next pass
		// checks this properly. Still check the value.
		if groupName := c.groupWithField(target.Name); groupName != "" {
			base.slot.suggest(groupType(groupName))
		}
		_, err := c.checkExpr(st.Value, s)
		return err
	}
	if base.typ.Kind != Group {
		return c.errorExpr(target.Base,
			fmt.Sprintf("This is %s, so it has no fields to change.", base.typ),
			"Only a group value has fields, like: ali.Email = \"ali.new@example.com\"")
	}
	group := c.groups[base.typ.Name]
	field := group.Field(target.Name)
	if field == nil {
		if _, isMethod := c.methods[base.typ.Name][target.Name]; isMethod {
			return c.errorAt(target.Line, target.Column,
				fmt.Sprintf("%s is a method of %s, not a field, so it cannot be given a value.", target.Name, base.typ.Name),
				fmt.Sprintf("Call it instead, or change one of the fields: %s", fieldNames(group)))
		}
		return c.unknownField(target, group, target.Name)
	}
	// A keep group value cannot have its fields changed.
	if root := rootVariable(target.Base); root != nil {
		if sym := s.lookup(root.Name); sym != nil && sym.keep {
			return c.errorAt(st.Line, st.Column,
				fmt.Sprintf("%q is a keep value, so its fields cannot be changed.", root.Name),
				"Use a different variable for the changing value, or remove keep from its first line.")
		}
	}
	value, err := c.checkExpr(st.Value, s)
	if err != nil {
		return err
	}
	if !assignable(field.Type, value) {
		return c.errorExpr(st.Value,
			fmt.Sprintf("The field %s is %s, but this value is %s.", field.Name, field.Type, value.typ),
			fmt.Sprintf("Give %s a %s value.", field.Name, field.Type))
	}
	if value.slot != nil {
		value.slot.suggest(field.Type)
	}
	c.info.ExprTypes[target] = field.Type
	c.info.Properties[target] = &PropertyInfo{Kind: PropertyField, Group: base.typ.Name, Field: field.Name}
	c.info.FieldAssignTypes[st] = field.Type
	return nil
}

func fieldNames(group *GroupInfo) string {
	names := make([]string, len(group.Fields))
	for i, field := range group.Fields {
		names[i] = field.Name
	}
	return strings.Join(names, ", ")
}

func (c *checker) unknownField(at parser.Expression, group *GroupInfo, name string) error {
	candidates := []string{}
	for _, field := range group.Fields {
		candidates = append(candidates, field.Name)
	}
	for method := range c.methods[group.Name] {
		candidates = append(candidates, method)
	}
	fix := fmt.Sprintf("The fields of %s are: %s.", group.Name, fieldNames(group))
	if suggestion := closestName(name, candidates); suggestion != "" {
		fix = fmt.Sprintf("Did you mean %q? %s", suggestion, fix)
	}
	line, column := posOf(at)
	return c.errorAt(line, column,
		fmt.Sprintf("The group %s has no field or method called %q.", group.Name, name), fix)
}

// groupWithField returns the only group with a field or method of
// this name, or "" when there is not exactly one. It lets an
// untyped input used as owner.Name infer its group.
func (c *checker) groupWithField(name string) string {
	found := ""
	for _, groupName := range c.groupOrder {
		group := c.groups[groupName]
		if group.Field(name) != nil {
			if found != "" && found != groupName {
				return ""
			}
			found = groupName
		}
		if _, ok := c.methods[groupName][name]; ok {
			if found != "" && found != groupName {
				return ""
			}
			found = groupName
		}
	}
	return found
}

// rootVariable walks a field/index chain to the variable at its
// base, or nil when the base is not a plain variable.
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

// checkCallArgs checks input count and types against a signature.
func (c *checker) checkCallArgs(sig *TaskSig, args []parser.Expression, s *scope, at parser.Expression) error {
	if len(args) != len(sig.Inputs) {
		line, column := posOf(at)
		example := sig.Name
		for i, input := range sig.Inputs {
			if i == 0 {
				example += " " + input.Name
			} else {
				example += ", " + input.Name
			}
		}
		if sig.Group != "" {
			example = "value." + example
		}
		return c.errorAt(line, column,
			fmt.Sprintf("%s takes %d input(s) but %d were given.", sig.Signature(), len(sig.Inputs), len(args)),
			fmt.Sprintf("Call it like: %s", example))
	}
	// Input inference slots, when this signature is still learning.
	var slots []*inferSlot
	if internal := c.internalSig(sig); internal != nil {
		slots = internal.inputSlots
	}
	for i, arg := range args {
		value, err := c.checkExpr(arg, s)
		if err != nil {
			return err
		}
		want := sig.Inputs[i].Type
		if want.Kind == Unknown && i < len(slots) && slots[i] != nil && slots[i].hint != nil {
			want = *slots[i].hint
		}
		if want.Kind == Unknown {
			if i < len(slots) && slots[i] != nil {
				slots[i].suggest(value.typ)
			}
			continue
		}
		if !assignable(want, value) {
			fix := fmt.Sprintf("Give %s a %s value.", sig.Inputs[i].Name, want)
			if conversion := conversionFix(want, value.typ); conversion != "" {
				fix = fmt.Sprintf("Convert it first, like: %s, or give a %s value.", conversion, want)
			}
			return c.errorExpr(arg,
				fmt.Sprintf("The input %s of %s is %s, but this value is %s.", sig.Inputs[i].Name, sig.Name, want, value.typ),
				fix)
		}
		if value.slot != nil {
			value.slot.suggest(want)
		}
	}
	return nil
}

// conversionFix suggests a from-conversion between two types.
func conversionFix(want, got Type) string {
	switch {
	case want.Kind == Number && got.Kind == Text:
		return "number from value"
	case want.Kind == Decimal && got.Kind == Text:
		return "decimal from value"
	case want.Kind == Number && got.Kind == Decimal:
		return "number from value"
	case want.Kind == Decimal && got.Kind == Number:
		return "decimal from value"
	case want.Kind == Text && got.Kind != Nothing:
		return "text from value"
	}
	return ""
}

func (c *checker) internalSig(sig *TaskSig) *taskSig {
	if sig.Group != "" {
		if methods := c.methods[sig.Group]; methods != nil {
			return methods[sig.Name]
		}
		return nil
	}
	return c.tasks[sig.Name]
}

// callResult is the result of calling a signature, enforcing the
// failure-handling rule and the gives-nothing rule.
func (c *checker) callResult(sig *TaskSig, at parser.Expression) (exprResult, error) {
	allowVoid := c.allowVoidTop
	c.allowVoidTop = false
	if sig.CanFail {
		what := fmt.Sprintf("The call to %s", sig.Name)
		if err := c.enforceFailure(at, what); err != nil {
			return exprResult{}, err
		}
	}
	internal := c.internalSig(sig)
	if sig.ReturnType == nil {
		if internal != nil && !internal.returnKnown {
			// Return type still being inferred.
			return c.record(at, exprResult{typ: simple(Unknown), slot: internal.returnSlot}), nil
		}
		if !allowVoid {
			line, column := posOf(at)
			return exprResult{}, c.errorAt(line, column,
				fmt.Sprintf("The task %q does not give a value, so it cannot be used as one.", sig.Name),
				fmt.Sprintf("Call %s on its own line, or add a give inside it.", sig.Name))
		}
		return c.record(at, exprResult{typ: simple(Nothing), void: true}), nil
	}
	return c.record(at, exprResult{typ: *sig.ReturnType}), nil
}

func (c *checker) checkCall(e *parser.Call, s *scope) (exprResult, error) {
	if internal, ok := c.tasks[e.Name]; ok {
		if err := c.checkCallArgs(internal.pub, e.Args, s, e); err != nil {
			return exprResult{}, err
		}
		c.info.CallSigs[e] = internal.pub
		return c.callResult(internal.pub, e)
	}
	// A bare method call inside its own group: describe, rename "x".
	if c.receiverGroup != "" {
		if internal, ok := c.methods[c.receiverGroup][e.Name]; ok {
			if err := c.checkCallArgs(internal.pub, e.Args, s, e); err != nil {
				return exprResult{}, err
			}
			c.info.CallSigs[e] = internal.pub
			return c.callResult(internal.pub, e)
		}
	}
	candidates := sortedKeys(c.tasks)
	if c.receiverGroup != "" {
		candidates = append(candidates, sortedKeys(c.methods[c.receiverGroup])...)
	}
	fix := fmt.Sprintf("Define it first, like: to %s with the instructions indented under it, or check the spelling.", e.Name)
	if suggestion := closestName(e.Name, candidates); suggestion != "" {
		fix = fmt.Sprintf("Did you mean %q? Check the spelling, or define a task called %q.", suggestion, e.Name)
	}
	return exprResult{}, c.errorAt(e.Line, e.Column,
		fmt.Sprintf("I don't know a task called %q.", e.Name), fix)
}

func (c *checker) checkMethodCall(e *parser.MethodCall, s *scope) (exprResult, error) {
	base, err := c.checkExpr(e.Base, s)
	if err != nil {
		return exprResult{}, err
	}
	if base.typ.Kind == Unknown {
		if groupName := c.groupWithField(e.Name); groupName != "" {
			base.slot.suggest(groupType(groupName))
			if internal, ok := c.methods[groupName][e.Name]; ok {
				if err := c.checkCallArgs(internal.pub, e.Args, s, e); err != nil {
					return exprResult{}, err
				}
				c.info.MethodSigs[e] = internal.pub
				return c.callResult(internal.pub, e)
			}
		}
		// Still unknown: check the inputs and let the next pass
		// resolve it once the base type is known.
		for _, arg := range e.Args {
			if _, err := c.checkExpr(arg, s); err != nil {
				return exprResult{}, err
			}
		}
		c.allowVoidTop = false
		return c.record(e, exprResult{typ: simple(Unknown), slot: &inferSlot{}}), nil
	}
	if base.typ.Kind != Group {
		return exprResult{}, c.errorExpr(e.Base,
			fmt.Sprintf("This is %s, so it has no methods to call.", base.typ),
			"Methods belong to group values, like: ali.describe")
	}
	group := c.groups[base.typ.Name]
	internal, ok := c.methods[base.typ.Name][e.Name]
	if !ok {
		if group.Field(e.Name) != nil {
			return exprResult{}, c.errorAt(e.Line, e.Column,
				fmt.Sprintf("%s is a field of %s, not a method, so it takes no inputs.", e.Name, base.typ.Name),
				fmt.Sprintf("Read it as a value, like: say value.%s", e.Name))
		}
		return exprResult{}, c.unknownField(e, group, e.Name)
	}
	if err := c.checkCallArgs(internal.pub, e.Args, s, e); err != nil {
		return exprResult{}, err
	}
	c.info.MethodSigs[e] = internal.pub
	return c.callResult(internal.pub, e)
}

// checkGroupConstruct checks User Id 1, Name "Ali", and the bare
// field form inside a method (give "[Name]").
func (c *checker) checkGroupConstruct(e *parser.GroupConstruct, s *scope) (exprResult, error) {
	if len(e.Fields) == 0 && c.receiverGroup != "" {
		if group := c.groups[c.receiverGroup]; group != nil {
			if field := group.Field(e.Group); field != nil {
				if sym := s.lookup(e.Group); sym != nil {
					sym.read = true
				}
				c.info.BareFields[e] = field.Name
				return c.record(e, exprResult{typ: field.Type}), nil
			}
		}
	}
	group, ok := c.groups[e.Group]
	if !ok {
		fix := fmt.Sprintf("Define the group first, like: a %s has, with its fields indented under it. Variables start with a small letter.", e.Group)
		if suggestion := closestName(e.Group, c.groupOrder); suggestion != "" {
			fix = fmt.Sprintf("Did you mean the group %q? Check the spelling.", suggestion)
		}
		return exprResult{}, c.errorAt(e.Line, e.Column,
			fmt.Sprintf("I don't know a group called %q.", e.Group), fix)
	}
	seen := map[string]bool{}
	for _, given := range e.Fields {
		field := group.Field(given.Name)
		if field == nil {
			return exprResult{}, c.unknownField(givenValueAt(given), group, given.Name)
		}
		if seen[given.Name] {
			return exprResult{}, c.errorAt(given.Line, given.Column,
				fmt.Sprintf("The field %s is given twice.", given.Name),
				"Give every field once.")
		}
		seen[given.Name] = true
		value, err := c.checkExpr(given.Value, s)
		if err != nil {
			return exprResult{}, err
		}
		if !assignable(field.Type, value) {
			fix := fmt.Sprintf("Give %s a %s value.", field.Name, field.Type)
			if conversion := conversionFix(field.Type, value.typ); conversion != "" {
				fix = fmt.Sprintf("Convert it first, like: %s, or give a %s value.", conversion, field.Type)
			}
			return exprResult{}, c.errorExpr(given.Value,
				fmt.Sprintf("The field %s of %s is %s, but this value is %s.", field.Name, group.Name, field.Type, value.typ),
				fix)
		}
		if value.slot != nil {
			value.slot.suggest(field.Type)
		}
	}
	var missing []string
	for _, field := range group.Fields {
		if !seen[field.Name] && !field.HasDefault {
			missing = append(missing, field.Name+" "+field.Type.String())
		}
	}
	if len(missing) > 0 {
		return exprResult{}, c.errorAt(e.Line, e.Column,
			fmt.Sprintf("This %s is missing %s, which has no default.", group.Name, strings.Join(missing, ", ")),
			fmt.Sprintf("Give every field without a default, like: %s %s value", group.Name, group.Fields[0].Name))
	}
	return c.record(e, exprResult{typ: groupType(group.Name)}), nil
}

// givenValueAt adapts a FieldValue to an expression position for
// error reporting.
func givenValueAt(given parser.FieldValue) parser.Expression {
	return &parser.Variable{Name: given.Name, Line: given.Line, Column: given.Column}
}

func (c *checker) checkAsk(e *parser.Ask, s *scope) (exprResult, error) {
	if c.inTUIHandler > 0 {
		return exprResult{}, c.errorAt(e.Line, e.Column,
			"ask reads a line from the terminal, but the screen owns the terminal while it runs.",
			"Use an input component instead: input \"Add a todo\" into new_todo in the screen, and read new_todo in the handler.")
	}
	prompt, err := c.checkExpr(e.Prompt, s)
	if err != nil {
		return exprResult{}, err
	}
	if prompt.typ.Kind == Unknown {
		prompt.slot.suggest(simple(Text))
	} else if prompt.typ.Kind != Text {
		return exprResult{}, c.errorExpr(e.Prompt,
			fmt.Sprintf("The ask prompt must be text, but this is %s.", prompt.typ),
			"Write the prompt in quotes, like: ask \"What is your name? \"")
	}
	// ask itself does not fail: at the end of input it gives "".
	return c.record(e, exprResult{typ: simple(Text)}), nil
}

func (c *checker) checkConversion(e *parser.Conversion, s *scope) (exprResult, error) {
	value, err := c.checkExpr(e.Value, s)
	if err != nil {
		return exprResult{}, err
	}
	switch e.To {
	case "text":
		if value.typ.Kind == Nothing {
			return exprResult{}, c.errorExpr(e.Value,
				"nothing cannot be turned into text.",
				"Give text from a real value, like: text from age")
		}
		return c.record(e, exprResult{typ: simple(Text)}), nil
	case "number", "decimal":
		result := simple(Number)
		if e.To == "decimal" {
			result = simple(Decimal)
		}
		switch value.typ.Kind {
		case Number, Decimal:
			// decimal from a whole number and number from a
			// decimal (dropping the fraction) cannot fail.
			return c.record(e, exprResult{typ: result}), nil
		case Text, Unknown, Any:
			if value.slot != nil {
				value.slot.suggest(simple(Text))
			}
			if err := c.enforceFailure(e, fmt.Sprintf("%s from text", e.To)); err != nil {
				return exprResult{}, err
			}
			return c.record(e, exprResult{typ: result}), nil
		default:
			return exprResult{}, c.errorExpr(e.Value,
				fmt.Sprintf("%s from cannot convert %s.", e.To, value.typ),
				fmt.Sprintf("Convert text, a whole number or a decimal, like: %s from \"42\"", e.To))
		}
	}
	return exprResult{}, fmt.Errorf("tricks bug: unknown conversion %q", e.To)
}

func (c *checker) checkOrElse(e *parser.OrElse, s *scope) (exprResult, error) {
	c.orElseDepth++
	value, err := c.checkExpr(e.Value, s)
	c.orElseDepth--
	if err != nil {
		return exprResult{}, err
	}
	fallback, err := c.checkExpr(e.Fallback, s)
	if err != nil {
		return exprResult{}, err
	}
	if !c.containsFailure(e.Value) {
		return exprResult{}, c.errorAt(e.Line, e.Column,
			"This value cannot fail, so the or else fallback would never be used.",
			"Remove the or else, or use it on something that can fail, like a call, number from text, or a map entry. To handle empty text, check with is empty.")
	}
	if value.typ.Kind == Nothing {
		return c.record(e, fallback), nil
	}
	if value.typ.Kind == Unknown && fallback.typ.Kind != Unknown {
		if value.slot != nil {
			value.slot.suggest(fallback.typ)
		}
		return c.record(e, exprResult{typ: fallback.typ}), nil
	}
	if assignable(value.typ, fallback) {
		if fallback.slot != nil {
			fallback.slot.suggest(value.typ)
		}
		return c.record(e, exprResult{typ: value.typ, slot: value.slot}), nil
	}
	if assignable(fallback.typ, value) {
		// Plain numbers adapt: divide ... or else 0 gives decimal.
		return c.record(e, exprResult{typ: fallback.typ}), nil
	}
	return exprResult{}, c.errorExpr(e.Fallback,
		fmt.Sprintf("The fallback is %s, but the value it replaces is %s. They must be the same type.", fallback.typ, value.typ),
		fmt.Sprintf("Give a %s fallback.", value.typ))
}

// containsFailure reports whether an expression can fail at run
// time: a handled must-handle failure, or a runtime failure such
// as a missing map key, a list position past the end, .first of an
// empty list, or dividing by a value that might be zero.
func (c *checker) containsFailure(expr parser.Expression) bool {
	if c.info.CanFail[expr] {
		return true
	}
	switch e := expr.(type) {
	case *parser.Index:
		return true
	case *parser.ModulePhrase:
		return modulePhraseCanFail(e) || c.argsContainFailure(e.Args)
	case *parser.Property:
		if e.Name == "first" || e.Name == "last" {
			if info := c.info.Properties[e]; info == nil || info.Kind == PropertyBuiltin {
				return true
			}
		}
		return c.containsFailure(e.Base)
	case *parser.Binary:
		if e.Op == "/" || e.Op == "mod" {
			if n, ok := literalNumber(e.Right); !ok || n == 0 {
				return true
			}
		}
		return c.containsFailure(e.Left) || c.containsFailure(e.Right)
	case *parser.Unary:
		return c.containsFailure(e.Value)
	case *parser.IsEmpty:
		return c.containsFailure(e.Value)
	case *parser.Call:
		return c.argsContainFailure(e.Args)
	case *parser.MethodCall:
		return c.containsFailure(e.Base) || c.argsContainFailure(e.Args)
	case *parser.Conversion:
		return c.containsFailure(e.Value)
	case *parser.OrElse:
		return c.containsFailure(e.Fallback)
	case *parser.ListLiteral:
		return c.argsContainFailure(e.Items)
	case *parser.MapLiteral:
		for _, pair := range e.Pairs {
			if c.containsFailure(pair.Key) || c.containsFailure(pair.Value) {
				return true
			}
		}
	case *parser.GroupConstruct:
		for _, field := range e.Fields {
			if c.containsFailure(field.Value) {
				return true
			}
		}
	case *parser.StringLiteral:
		for _, part := range e.Parts {
			if part.Value != nil && c.containsFailure(part.Value) {
				return true
			}
		}
	case *parser.Ask:
		return c.containsFailure(e.Prompt)
	case *parser.WebHelperExpr:
		return e.Kind == "body"
	case *parser.ReceiveExpr:
		return c.containsFailure(e.Channel)
	}
	return false
}

func (c *checker) argsContainFailure(args []parser.Expression) bool {
	for _, arg := range args {
		if c.containsFailure(arg) {
			return true
		}
	}
	return false
}

// groupComparable reports whether group values can be compared
// with = and held in a contains check: every field must itself be
// comparable, so no list or map fields, directly or nested.
func (c *checker) groupComparable(name string) bool {
	group := c.groups[name]
	if group == nil {
		return false
	}
	for _, field := range group.Fields {
		switch field.Type.Kind {
		case List, Map:
			return false
		case Group:
			if !c.groupComparable(field.Type.Name) {
				return false
			}
		}
	}
	return true
}
