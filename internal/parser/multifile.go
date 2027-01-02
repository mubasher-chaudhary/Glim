// Multiple files: one program is an entry file plus sibling
// declaration files from the same folder. Tasks, groups, methods
// and keep constants may live in any of them; the entry file holds
// the top-level statements that run (the runner enforces that).
//
// Parsing needs every file's declarations up front — a no-input
// task call (cheer on its own line) or a list of group values
// ([Todo Title "x", Todo Title "y"]) only parses the same when
// the task or group defined in another file is already known.
// ScanDeclarations collects the names from one file,
// KnownDeclarations.Merge unions several files, and
// ParseWithKnown parses one file with the union in hand.
package parser

import "github.com/mubasher-chaudhary/Tricks/internal/lexer"

// KnownDeclarations is the task, group, method and field names
// pre-scanned from one or more files.
type KnownDeclarations struct {
	Tasks           map[string]bool
	Groups          map[string]bool
	Methods         map[string]bool
	GroupFields     map[string]map[string]bool
	TaskHasInputs   map[string]bool
	MethodHasInputs map[string]bool
}

// ScanDeclarations lexes source and collects the declarations it
// defines, without parsing it. A lexing failure is reported the
// same way Parse reports it.
func ScanDeclarations(file, source string) (*KnownDeclarations, error) {
	tokens, err := lexer.Lex(file, source)
	if err != nil {
		return nil, err
	}
	p := &parser{file: file, source: source, tokens: tokens}
	p.scanDeclarations()
	return &KnownDeclarations{
		Tasks:           p.knownTasks,
		Groups:          p.knownGroups,
		Methods:         p.knownMethods,
		GroupFields:     p.groupFields,
		TaskHasInputs:   p.taskHasInputs,
		MethodHasInputs: p.methodHasInputs,
	}, nil
}

// Merge adds another file's declarations to this set.
func (k *KnownDeclarations) Merge(other *KnownDeclarations) {
	if other == nil {
		return
	}
	if k.Tasks == nil {
		*k = KnownDeclarations{
			Tasks:           map[string]bool{},
			Groups:          map[string]bool{},
			Methods:         map[string]bool{},
			GroupFields:     map[string]map[string]bool{},
			TaskHasInputs:   map[string]bool{},
			MethodHasInputs: map[string]bool{},
		}
	}
	for name := range other.Tasks {
		k.Tasks[name] = true
	}
	for name := range other.Groups {
		k.Groups[name] = true
	}
	for name := range other.Methods {
		k.Methods[name] = true
	}
	for group, fields := range other.GroupFields {
		if k.GroupFields[group] == nil {
			k.GroupFields[group] = map[string]bool{}
		}
		for field := range fields {
			k.GroupFields[group][field] = true
		}
	}
	for name, has := range other.TaskHasInputs {
		if has {
			k.TaskHasInputs[name] = true
		} else if _, seen := k.TaskHasInputs[name]; !seen {
			k.TaskHasInputs[name] = false
		}
	}
	for name, has := range other.MethodHasInputs {
		if has {
			k.MethodHasInputs[name] = true
		} else if _, seen := k.MethodHasInputs[name]; !seen {
			k.MethodHasInputs[name] = false
		}
	}
}

// ParseWithKnown parses one file knowing the declarations of the
// whole program, so calls and group constructions that refer to
// another file parse exactly as if they were defined here.
func ParseWithKnown(file, source string, known *KnownDeclarations) (*Program, error) {
	tokens, err := lexer.Lex(file, source)
	if err != nil {
		return nil, err
	}
	p := &parser{file: file, source: source, tokens: tokens}
	p.scanDeclarations()
	if known != nil {
		merged := &KnownDeclarations{
			Tasks:           p.knownTasks,
			Groups:          p.knownGroups,
			Methods:         p.knownMethods,
			GroupFields:     p.groupFields,
			TaskHasInputs:   p.taskHasInputs,
			MethodHasInputs: p.methodHasInputs,
		}
		merged.Merge(known)
		p.knownTasks = merged.Tasks
		p.knownGroups = merged.Groups
		p.knownMethods = merged.Methods
		p.groupFields = merged.GroupFields
		p.taskHasInputs = merged.TaskHasInputs
		p.methodHasInputs = merged.MethodHasInputs
	}
	return p.parseProgram()
}

// JoinPrograms joins an entry program with its sibling declaration
// programs into one program. Sibling statements come first, so a
// keep constant from another file is ready before the entry
// file's statements run, exactly like a task defined there. Each
// statement keeps its own file for errors (Program.FileOf).
func JoinPrograms(entry *Program, siblings []*Program) *Program {
	if len(siblings) == 0 {
		return entry
	}
	joined := &Program{
		SourceFile: entry.SourceFile,
		stmtFiles:  map[Statement]int{},
	}
	add := func(program *Program) {
		base := len(joined.Files)
		joined.Files = append(joined.Files, program.Files...)
		for _, stmt := range program.Statements {
			joined.Statements = append(joined.Statements, stmt)
			index := 0
			if program.stmtFiles != nil {
				index = program.stmtFiles[stmt]
			}
			joined.stmtFiles[stmt] = base + index
		}
	}
	for _, sibling := range siblings {
		add(sibling)
	}
	add(entry)
	return joined
}

// StatementPos is the line and column a statement starts at, for
// errors about the statement as a whole.
func StatementPos(stmt Statement) (line, column int) {
	switch st := stmt.(type) {
	case *SayStatement:
		return st.Line, st.Column
	case *AssignStatement:
		return st.Line, st.Column
	case *IndexAssignStatement:
		return st.Line, st.Column
	case *IfStatement:
		return st.Line, st.Column
	case *CheckStatement:
		return st.Line, st.Column
	case *RepeatStatement:
		return st.Line, st.Column
	case *ForRangeStatement:
		return st.Line, st.Column
	case *ForEachStatement:
		return st.Line, st.Column
	case *WhileStatement:
		return st.Line, st.Column
	case *StopStatement:
		return st.Line, st.Column
	case *SkipStatement:
		return st.Line, st.Column
	case *AddStatement:
		return st.Line, st.Column
	case *SubtractStatement:
		return st.Line, st.Column
	case *RemoveStatement:
		return st.Line, st.Column
	case *TaskDecl:
		return st.Line, st.Column
	case *GroupDecl:
		return st.Line, st.Column
	case *GiveStatement:
		return st.Line, st.Column
	case *FailStatement:
		return st.Line, st.Column
	case *TryStatement:
		return st.Line, st.Column
	case *UseStatement:
		return st.Line, st.Column
	case *ExpectStatement:
		return st.Line, st.Column
	case *FieldAssignStatement:
		return st.Line, st.Column
	case *ExprStatement:
		return st.Line, st.Column
	case *RouteStatement:
		return st.Line, st.Column
	case *StartStatement:
		return st.Line, st.Column
	case *ServeStatement:
		return st.Line, st.Column
	case *BeforeStatement:
		return st.Line, st.Column
	case *RedirectStatement:
		return st.Line, st.Column
	case *BackgroundStatement:
		return st.Line, st.Column
	case *TogetherStatement:
		return st.Line, st.Column
	case *SendStatement:
		return st.Line, st.Column
	case *ScreenStatement:
		return st.Line, st.Column
	case *ComponentStatement:
		return st.Line, st.Column
	case *ComponentDeclStatement:
		return st.Line, st.Column
	case *HandlerStatement:
		return st.Line, st.Column
	case *StartScreenStatement:
		return st.Line, st.Column
	}
	return 1, 1
}
