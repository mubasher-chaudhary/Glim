// Package codegen turns a checked Tricks program into readable Go code.
//
// Mappings (spec section 6.2), Phase 4 forms in phase4.go:
//
//	name = "Mubashir"   -> name := "Mubashir"      (first use)
//	name = "Ali"        -> name = "Ali"           (later use)
//	keep max = 100      -> const max = 100
//	say "Hi [name]"     -> fmt.Println("Hi " + fmt.Sprint(name))
//	7 / 2               -> float64(7) / float64(2) (always decimal)
//	if x = 5            -> if x == 5 {
//	repeat 3            -> for _repeat1 := 0; _repeat1 < 3; _repeat1++ {
//	for n in 1 to 5     -> for n := 1; n <= 5; n++ {
//	for item in list    -> for _, item := range list {
//	tasks[1]            -> tricksAt(tasks, 1)       (1-based, friendly failure)
//	check role          -> switch role {
//	add x to tasks      -> tasks = append(tasks, x)
//	to greet name       -> func greet(name string) {
//	a User has          -> type User struct { ... }
//	fail "msg"          -> return ..., errors.New("msg")
//	try/catch           -> error check with a jump to the catch block
//	value or else fb    -> value, with fb when it fails
//	ask "Name? "        -> tricksAsk("Name? ")
//
// Generate runs the strict type checker first, so type mistakes are
// reported in Tricks's words at the .trx line, never as Go errors.
package codegen

import (
	"fmt"
	"go/format"
	"sort"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/checker"
	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

// generator holds the state for one program.
type generator struct {
	info            *checker.Info
	needsFmt        bool
	needsOs         bool
	needsStrings    bool
	needsUTF8       bool
	needsReflect    bool
	needsErrors     bool
	needsBufio      bool
	needsStrconv    bool
	needsJSON       bool
	needsHTTP       bool
	needsTime       bool
	needsMath       bool
	needsRand       bool
	needsIO         bool
	needsBytes      bool
	needsSync       bool
	needsHTML       bool
	needsCryptoRand bool
	needsWeb        bool   // import the official web library
	needsTUI        bool   // import the official tui library
	webTitle        string // app title for /docs (project name)
	helpers         map[string]bool
	nativeImports   map[string]string // alias -> module path, native libraries
	repeatCount     int
	tempCount       int
	labelCount      int

	// Phase 4 generation context.
	ctxStack      []errContext
	receiverName  string
	receiverGroup string
	currentSig    *checker.TaskSig
	mutates       map[string]bool // "Group.method" changes its receiver

	// Phase 5 generation context.
	beforeStmt   *parser.BeforeStatement // inlined into every handler
	hasStart     bool
	inRoute      bool   // generating a route/before body
	routeWriter  string // generated http.ResponseWriter name
	routeRequest string // generated *http.Request name
	lockHeld     bool   // the shared mutex is already held here

	// componentDecls are the copied component declarations by
	// kind, for default props/content at usages.
	componentDecls map[string]*parser.ComponentDeclStatement
}

// Generate type-checks program and produces formatted Go source.
// file and source describe the original .trx file, for errors.
func Generate(file, source string, program *parser.Program) (string, error) {
	return GenerateWithLibs(file, source, program, nil)
}

// GenerateWithLibs is Generate for a program using installed
// Tiki libraries (see checker.CheckWithLibs).
func GenerateWithLibs(file, source string, program *parser.Program, libs []string) (string, error) {
	return GenerateWithNativeLibs(file, source, program, libs, nil)
}

// GenerateWithNativeLibs is GenerateWithLibs for a program using
// native Tiki libraries: native declarations become wrappers
// calling each library's Go package.
func GenerateWithNativeLibs(file, source string, program *parser.Program, libs []string, native []checker.NativeLib) (string, error) {
	return GenerateWithOptions(file, source, program, Options{Libs: libs, Native: native})
}

// Options controls generation beyond the program itself.
type Options struct {
	Libs   []string // installed Tiki libraries the program uses
	Native []checker.NativeLib
	// Title names the web application on its automatic /docs
	// page (the project name). Empty means "Tricks API".
	Title string
}

// GenerateWithOptions is GenerateWithNativeLibs with a web app
// title.
func GenerateWithOptions(file, source string, program *parser.Program, opts Options) (string, error) {
	info, err := checker.CheckWithNativeLibs(file, source, program, opts.Libs, opts.Native)
	if err != nil {
		return "", err
	}
	return generateChecked(program, info, opts.Title)
}

// GenerateChecked produces formatted Go for an already-checked program.
func GenerateChecked(program *parser.Program, info *checker.Info) (string, error) {
	return generateChecked(program, info, "")
}

func generateChecked(program *parser.Program, info *checker.Info, title string) (string, error) {
	g := &generator{info: info, helpers: map[string]bool{}, mutates: map[string]bool{}, webTitle: title}
	g.noteInfoTypes()
	g.computeMutates(program)
	g.componentDecls = map[string]*parser.ComponentDeclStatement{}
	for _, stmt := range program.Statements {
		switch st := stmt.(type) {
		case *parser.BeforeStatement:
			g.beforeStmt = st
		case *parser.StartStatement:
			g.hasStart = true
		case *parser.ComponentDeclStatement:
			g.componentDecls[st.Kind] = st
		}
	}

	// Declarations and hoisted top-level variables come first,
	// then main with the remaining statements in order.
	var decls strings.Builder
	if err := g.declarations(&decls, program); err != nil {
		return "", err
	}
	var body strings.Builder
	g.pushContext(errContext{kind: ctxMain})
	if info.HasWeb || g.hasStart {
		g.useWeb()
		g.line(&body, 1, fmt.Sprintf("_tricksApp := web.NewApp(%q)", g.webTitle))
	}
	for _, stmt := range program.Statements {
		switch stmt.(type) {
		case *parser.UseStatement, *parser.GroupDecl, *parser.TaskDecl, *parser.BeforeStatement, *parser.ComponentDeclStatement:
			// before every request is inlined into each handler;
			// a component declaration only carries defaults.
			continue
		}
		// A top-level statement that touches shared values holds
		// the mutex while it runs, so it cannot race a request or
		// background block. Routes, background and together lock
		// their own bodies instead (phase5.go).
		lock := info.StatementShared[stmt] && !locksOwnBody(stmt)
		if lock {
			g.needsSync = true
			g.line(&body, 1, "_tricksMu.Lock()")
			// Nested together branches must not lock again:
			// this lock already covers them while together
			// waits, and Go mutexes are not re-entrant.
			g.lockHeld = true
		}
		if err := g.statement(&body, stmt, 1); err != nil {
			return "", err
		}
		if lock {
			g.lockHeld = false
			g.line(&body, 1, "_tricksMu.Unlock()")
		}
	}
	g.popContext()

	var out strings.Builder
	out.WriteString("// Code generated by Tricks. DO NOT EDIT.\n")
	out.WriteString("package main\n\n")
	imports := g.imports()
	if len(imports) == 1 {
		fmt.Fprintf(&out, "import %s\n\n", imports[0])
	} else if len(imports) > 1 {
		out.WriteString("import (\n")
		for _, imp := range imports {
			fmt.Fprintf(&out, "\t%s\n", imp)
		}
		out.WriteString(")\n\n")
	}
	out.WriteString(decls.String())
	out.WriteString("func main() {\n")
	out.WriteString(body.String())
	out.WriteString("}\n")
	for _, name := range g.helperNames() {
		out.WriteString("\n")
		out.WriteString(helperCode[name])
	}

	formatted, err := format.Source([]byte(out.String()))
	if err != nil {
		return out.String(), fmt.Errorf("tricks bug: generated Go did not format: %w", err)
	}
	return string(formatted), nil
}

// imports returns import specs: quoted standard paths, plus
// aliased native library packages.
func (g *generator) imports() []string {
	var imports []string
	if g.needsFmt {
		imports = append(imports, "\"fmt\"")
	}
	if g.needsOs {
		imports = append(imports, "\"os\"")
	}
	if g.needsStrings {
		imports = append(imports, "\"strings\"")
	}
	if g.needsUTF8 {
		imports = append(imports, "\"unicode/utf8\"")
	}
	if g.needsReflect {
		imports = append(imports, "\"reflect\"")
	}
	if g.needsErrors {
		imports = append(imports, "\"errors\"")
	}
	if g.needsBufio {
		imports = append(imports, "\"bufio\"")
	}
	if g.needsStrconv {
		imports = append(imports, "\"strconv\"")
	}
	if g.needsJSON {
		imports = append(imports, "\"encoding/json\"")
	}
	if g.needsHTTP {
		imports = append(imports, "\"net/http\"")
	}
	if g.needsTime {
		imports = append(imports, "\"time\"")
	}
	if g.needsMath {
		imports = append(imports, "\"math\"")
	}
	if g.needsRand {
		imports = append(imports, "\"math/rand/v2\"")
	}
	if g.needsIO {
		imports = append(imports, "\"io\"")
	}
	if g.needsBytes {
		imports = append(imports, "\"bytes\"")
	}
	if g.needsSync {
		imports = append(imports, "\"sync\"")
	}
	if g.needsHTML {
		imports = append(imports, "\"html\"")
	}
	if g.needsWeb {
		// The official web library, installed by Tiki into
		// tiki_libs/web and replaced at build time.
		imports = append(imports, "web \"tiki.local/web\"")
	}
	if g.needsTUI {
		// The official tui library, installed by Tiki into
		// tiki_libs/tui and replaced at build time.
		imports = append(imports, "tui \"tiki.local/tui\"")
	}
	if g.needsCryptoRand {
		// Aliased: math/rand/v2 above also imports as rand.
		imports = append(imports, "cryptorand \"crypto/rand\"")
	}
	for alias, path := range g.nativeImports {
		imports = append(imports, fmt.Sprintf("%s %q", alias, path))
	}
	sort.Strings(imports)
	return imports
}

// useWeb records that the program uses the official web
// library, so its package is imported.
func (g *generator) useWeb() {
	g.needsWeb = true
	g.needsHTTP = true
}

func (g *generator) useHelper(name string) {
	g.helpers[name] = true
	switch name {
	case "tricksIndex", "tricksLength", "tricksIsEmpty", "tricksIndexErr":
		g.needsReflect = true
		g.needsFmt = true
		g.needsOs = true
	case "tricksAsk":
		g.needsBufio = true
		g.needsFmt = true
		g.needsOs = true
		g.needsStrings = true
	case "tricksNumberFromText", "tricksDecimalFromText",
		"tricksNumberFromAny", "tricksDecimalFromAny", "tricksTextFrom":
		g.needsStrconv = true
		g.needsStrings = true
		g.needsFmt = true
	case "tricksAtErr", "tricksMapAtErr":
		g.needsFmt = true
	case "tricksFirstErr", "tricksLastErr", "tricksDivide", "tricksMod":
		g.needsErrors = true
		g.needsFmt = true
	case "tricksYesNo", "tricksRemove", "tricksContains", "tricksHasKey":
		// No imports needed.
	case "tricksReadFile", "tricksWriteFile", "tricksAppendFile",
		"tricksDeleteFile", "tricksFileExists", "tricksGetSetting":
		g.needsOs = true
		g.needsFmt = true
	case "tricksToJSON", "tricksReadJSON":
		g.needsJSON = true
		g.needsFmt = true
	case "tricksFetch":
		g.useHelper("tricksHTTPResult")
		g.needsHTTP = true
		g.needsTime = true
	case "tricksSend":
		g.useHelper("tricksHTTPResult")
		g.needsHTTP = true
		g.needsTime = true
		g.needsBytes = true
		g.needsStrings = true
	case "tricksHTTPResult":
		g.needsHTTP = true
		g.needsIO = true
		g.needsFmt = true
		g.needsStrings = true
	case "tricksToday", "tricksTimeText":
		g.needsTime = true
	case "tricksRandomNumber", "tricksRandomDecimal":
		g.needsRand = true
	case "tricksNewUUID":
		g.needsCryptoRand = true
		g.needsFmt = true
	case "tricksIsUUID":
		g.useHelper("tricksNormalizeUUID")
	case "tricksNormalizeUUID":
		g.needsStrings = true
		g.needsErrors = true
	default:
		g.needsFmt = true
		g.needsOs = true
	}
}

func (g *generator) helperNames() []string {
	names := make([]string, 0, len(g.helpers))
	for name := range g.helpers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// goName maps a Tricks name to a safe Go name. Only Go keywords and
// names Tricks's own generated code uses get a trailing underscore, so
// ordinary programs stay readable.
func goName(name string) string {
	switch name {
	case "break", "case", "chan", "const", "continue", "default", "defer",
		"else", "fallthrough", "for", "func", "go", "goto", "if", "import",
		"interface", "map", "package", "range", "return", "select",
		"struct", "switch", "type", "var",
		"fmt", "os", "strings", "utf8", "main", "errors", "bufio",
		"strconv", "reflect", "json", "http", "time", "math", "rand",
		"io", "bytes", "web", "tui", "app",
		"tricksAt", "tricksSetAt", "tricksFirst", "tricksLast", "tricksMapAt",
		"tricksRemove", "tricksContains", "tricksHasKey", "tricksIsEmpty",
		"tricksLength", "tricksIndex", "tricksAsk", "tricksInput",
		"tricksNumberFromText", "tricksDecimalFromText", "tricksYesNo",
		"tricksAtErr", "tricksFirstErr", "tricksLastErr", "tricksMapAtErr",
		"tricksIndexErr", "tricksDivide", "tricksMod", "tricksTextFrom",
		"tricksNumberFromAny", "tricksDecimalFromAny",
		"tricksReadFile", "tricksWriteFile", "tricksAppendFile",
		"tricksDeleteFile", "tricksFileExists", "tricksToJSON",
		"tricksReadJSON", "tricksFetch", "tricksSend", "tricksHTTPResult",
		"tricksGetSetting", "tricksToday", "tricksTimeText",
		"tricksRandomNumber", "tricksRandomDecimal",
		"tricksNewUUID", "tricksIsUUID", "tricksNormalizeUUID", "cryptorand",
		"sync", "html":
		return name + "_"
	}
	if strings.HasPrefix(name, "_tricks") {
		return name + "_"
	}
	return name
}

func indent(level int) string { return strings.Repeat("\t", level) }

func (g *generator) statements(b *strings.Builder, statements []parser.Statement, level int) error {
	for _, stmt := range statements {
		if err := g.statement(b, stmt, level); err != nil {
			return err
		}
	}
	return nil
}

func (g *generator) line(b *strings.Builder, level int, text string) {
	b.WriteString(indent(level) + text + "\n")
}

// emitPrelude writes the lines an expression needs before the
// statement that uses its value (fallible calls, ask ordering...).
func (g *generator) emitPrelude(b *strings.Builder, level int, prelude []string) {
	for _, text := range prelude {
		if text == "" {
			continue
		}
		b.WriteString(indent(level) + text + "\n")
	}
}

// convert wraps a generated value so it fits the target type, for
// the cases where a plain number adapts to decimal.
func convert(code string, from, to checker.Type) string {
	if to.Kind == checker.Decimal && from.Kind == checker.Number && !isNumberLiteralCode(code) {
		return fmt.Sprintf("float64(%s)", code)
	}
	return code
}

// isNumberLiteralCode reports whether generated code is a plain
// number literal, which Go adapts to decimal on its own.
func isNumberLiteralCode(code string) bool {
	code = strings.Trim(code, "()")
	if code == "" {
		return false
	}
	for i, r := range code {
		if r >= '0' && r <= '9' || r == '.' || (r == '-' && i == 0) {
			continue
		}
		return false
	}
	return true
}

func (g *generator) statement(b *strings.Builder, stmt parser.Statement, level int) error {
	if handled, err := g.tuiStatement(b, stmt, level); handled {
		return err
	}
	if handled, err := g.phase5Statement(b, stmt, level); handled {
		return err
	}
	if handled, err := g.phase4Statement(b, stmt, level); handled {
		return err
	}
	switch s := stmt.(type) {
	case *parser.SayStatement:
		if _, isNothing := s.Value.(*parser.NothingLiteral); isNothing {
			g.needsFmt = true
			g.line(b, level, "fmt.Println()")
			return nil
		}
		value, err := g.compileExpr(s.Value)
		if err != nil {
			return err
		}
		g.emitPrelude(b, level, value.prelude)
		g.needsFmt = true
		code := value.code
		if g.info.ExprTypes[s.Value].Kind == checker.Time {
			g.useHelper("tricksTimeText")
			code = fmt.Sprintf("tricksTimeText(%s)", code)
		}
		g.line(b, level, fmt.Sprintf("fmt.Println(%s)", code))
		return nil

	case *parser.AssignStatement:
		value, err := g.compileExpr(s.Value)
		if err != nil {
			return err
		}
		g.emitPrelude(b, level, value.prelude)
		varType := g.info.AssignTypes[s]
		code := convert(value.code, g.info.ExprTypes[s.Value], varType)
		if field, isField := g.info.AssignFields[s]; isField {
			g.line(b, level, fmt.Sprintf("%s.%s = %s", g.receiverName, field, code))
			return nil
		}
		name := goName(s.Name)
		// A hoisted keep constant lives at package level; its
		// declaring line in main has nothing left to do.
		if g.info.KeepConst[s] && g.info.HoistedGlobals[s.Name] {
			return nil
		}
		switch {
		case g.info.KeepConst[s]:
			g.line(b, level, fmt.Sprintf("const %s = %s", name, code))
		case g.info.Declares[s] && g.info.HoistedGlobals[s.Name]:
			// Declared at package level so tasks can reach it.
			g.line(b, level, fmt.Sprintf("%s = %s", name, code))
		case g.info.Declares[s]:
			if s.TypeName != "" || g.info.ExprTypes[s.Value].Kind == checker.Nothing {
				g.line(b, level, fmt.Sprintf("var %s %s = %s", name, varType.GoType(), code))
			} else {
				g.line(b, level, fmt.Sprintf("%s := %s", name, code))
			}
		default:
			g.line(b, level, fmt.Sprintf("%s = %s", name, code))
		}
		return nil

	case *parser.IndexAssignStatement:
		base := s.Target.Base.(*parser.Variable)
		index, err := g.compileExpr(s.Target.Index)
		if err != nil {
			return err
		}
		g.emitPrelude(b, level, index.prelude)
		value, err := g.compileExpr(s.Value)
		if err != nil {
			return err
		}
		g.emitPrelude(b, level, value.prelude)
		elemType := g.info.ExprTypes[s.Target]
		code := convert(value.code, g.info.ExprTypes[s.Value], elemType)
		baseCode := g.targetCode(base.Name)
		if g.info.ExprTypes[s.Target.Base].Kind == checker.List {
			g.useHelper("tricksSetAt")
			g.line(b, level, fmt.Sprintf("tricksSetAt(%s, %s, %s)", baseCode, index.code, code))
		} else {
			keyType := *g.info.ExprTypes[s.Target.Base].Key
			indexCode := convert(index.code, g.info.ExprTypes[s.Target.Index], keyType)
			g.line(b, level, fmt.Sprintf("%s[%s] = %s", baseCode, indexCode, code))
		}
		return nil

	case *parser.IfStatement:
		// Compile every condition first; when one needs lines
		// before it (a fallible call), nest the branches so a
		// later condition only runs when the earlier ones failed.
		conds := make([]compiled, len(s.Branches))
		needsNesting := false
		for i, branch := range s.Branches {
			cond, err := g.compileExpr(branch.Cond)
			if err != nil {
				return err
			}
			conds[i] = cond
			if len(cond.prelude) > 0 {
				needsNesting = true
			}
		}
		if needsNesting {
			return g.nestedIf(b, s, conds, 0, level)
		}
		for i, branch := range s.Branches {
			keyword := "if"
			if i > 0 {
				keyword = "} else if"
			}
			g.line(b, level, fmt.Sprintf("%s %s {", keyword, conds[i].code))
			if err := g.statements(b, branch.Body, level+1); err != nil {
				return err
			}
		}
		if s.Else != nil {
			g.line(b, level, "} else {")
			if err := g.statements(b, s.Else, level+1); err != nil {
				return err
			}
		}
		g.line(b, level, "}")
		return nil

	case *parser.CheckStatement:
		subject, err := g.compileExpr(s.Subject)
		if err != nil {
			return err
		}
		cases := make([]compiled, len(s.Cases))
		needsChain := len(subject.prelude) > 0
		for i, arm := range s.Cases {
			value, err := g.compileExpr(arm.Value)
			if err != nil {
				return err
			}
			cases[i] = value
			if len(value.prelude) > 0 || value.sideEffect {
				needsChain = true
			}
		}
		if needsChain {
			return g.checkChain(b, s, subject, cases, level)
		}
		g.line(b, level, fmt.Sprintf("switch %s {", subject.code))
		for i, arm := range s.Cases {
			code := convert(cases[i].code, g.info.ExprTypes[arm.Value], g.info.ExprTypes[s.Subject])
			g.line(b, level, fmt.Sprintf("case %s:", code))
			if err := g.statements(b, arm.Body, level+1); err != nil {
				return err
			}
		}
		if s.Else != nil {
			g.line(b, level, "default:")
			if err := g.statements(b, s.Else, level+1); err != nil {
				return err
			}
		}
		g.line(b, level, "}")
		return nil

	case *parser.RepeatStatement:
		count, err := g.compileExpr(s.Count)
		if err != nil {
			return err
		}
		g.emitPrelude(b, level, count.prelude)
		g.repeatCount++
		counter := fmt.Sprintf("_repeat%d", g.repeatCount)
		limit := fmt.Sprintf("_repeatLimit%d", g.repeatCount)
		g.line(b, level, fmt.Sprintf("for %s, %s := 0, %s; %s < %s; %s++ {", counter, limit, count.code, counter, limit, counter))
		if err := g.statements(b, s.Body, level+1); err != nil {
			return err
		}
		g.line(b, level, "}")
		return nil

	case *parser.ForRangeStatement:
		from, err := g.compileExpr(s.From)
		if err != nil {
			return err
		}
		g.emitPrelude(b, level, from.prelude)
		to, err := g.compileExpr(s.To)
		if err != nil {
			return err
		}
		g.emitPrelude(b, level, to.prelude)
		toCode := to.code
		if to.sideEffect {
			// The bound is worked out once, not every round.
			temp := g.temp()
			g.line(b, level, fmt.Sprintf("%s := %s", temp, toCode))
			toCode = temp
		}
		name := goName(s.Name)
		g.line(b, level, fmt.Sprintf("for %s := %s; %s <= %s; %s++ {", name, from.code, name, toCode, name))
		if err := g.statements(b, s.Body, level+1); err != nil {
			return err
		}
		g.line(b, level, "}")
		return nil

	case *parser.ForEachStatement:
		iterable, err := g.compileExpr(s.Iterable)
		if err != nil {
			return err
		}
		g.emitPrelude(b, level, iterable.prelude)
		if s.SecondName != "" {
			g.line(b, level, fmt.Sprintf("for %s, %s := range %s {", goName(s.Name), goName(s.SecondName), iterable.code))
		} else {
			g.line(b, level, fmt.Sprintf("for _, %s := range %s {", goName(s.Name), iterable.code))
		}
		if err := g.statements(b, s.Body, level+1); err != nil {
			return err
		}
		g.line(b, level, "}")
		return nil

	case *parser.WhileStatement:
		// The condition is compiled inside the loop when it needs
		// lines before it, so it is re-checked every round. That
		// needs a fresh compile per generation, which is fine:
		// compileExpr only builds strings.
		probe, err := g.compileExpr(s.Cond)
		if err != nil {
			return err
		}
		if len(probe.prelude) == 0 {
			g.line(b, level, fmt.Sprintf("for %s {", probe.code))
			if err := g.statements(b, s.Body, level+1); err != nil {
				return err
			}
			g.line(b, level, "}")
			return nil
		}
		g.line(b, level, "for {")
		g.emitPrelude(b, level+1, probe.prelude)
		g.line(b, level+1, fmt.Sprintf("if !%s {", probe.code))
		g.line(b, level+2, "break")
		g.line(b, level+1, "}")
		if err := g.statements(b, s.Body, level+1); err != nil {
			return err
		}
		g.line(b, level, "}")
		return nil

	case *parser.StopStatement:
		g.line(b, level, "break")
		return nil

	case *parser.SkipStatement:
		g.line(b, level, "continue")
		return nil

	case *parser.AddStatement:
		return g.addSubtract(b, s, s.Value, s.Target, level, true)
	case *parser.SubtractStatement:
		return g.addSubtract(b, s, s.Value, s.Target, level, false)

	case *parser.RemoveStatement:
		value, err := g.compileExpr(s.Value)
		if err != nil {
			return err
		}
		g.emitPrelude(b, level, value.prelude)
		targetType, ok := g.info.TargetTypes[s]
		if !ok {
			return fmt.Errorf("tricks bug: remove target type missing")
		}
		target := g.targetCode(s.Target)
		if targetType.Kind == checker.Map {
			code := convert(value.code, g.info.ExprTypes[s.Value], *targetType.Key)
			g.line(b, level, fmt.Sprintf("delete(%s, %s)", target, code))
		} else {
			code := convert(value.code, g.info.ExprTypes[s.Value], *targetType.Elem)
			g.useHelper("tricksRemove")
			g.line(b, level, fmt.Sprintf("%s = tricksRemove(%s, %s)", target, target, code))
		}
		return nil
	}
	return fmt.Errorf("tricks bug: unknown statement type %T", stmt)
}

// nestedIf generates if/else-if as nested if/else so each
// condition's prelude runs only when it is reached.
func (g *generator) nestedIf(b *strings.Builder, s *parser.IfStatement, conds []compiled, index, level int) error {
	if index >= len(s.Branches) {
		if s.Else != nil {
			return g.statements(b, s.Else, level)
		}
		return nil
	}
	g.emitPrelude(b, level, conds[index].prelude)
	g.line(b, level, fmt.Sprintf("if %s {", conds[index].code))
	if err := g.statements(b, s.Branches[index].Body, level+1); err != nil {
		return err
	}
	if index+1 < len(s.Branches) || s.Else != nil {
		g.line(b, level, "} else {")
		if err := g.nestedIf(b, s, conds, index+1, level+1); err != nil {
			return err
		}
	}
	g.line(b, level, "}")
	return nil
}

// checkChain generates check/when as an if/else chain when the
// subject or a when value needs lines before it, so each when is
// only worked out until one matches.
func (g *generator) checkChain(b *strings.Builder, s *parser.CheckStatement, subject compiled, cases []compiled, level int) error {
	g.emitPrelude(b, level, subject.prelude)
	subjectCode := subject.code
	if subject.sideEffect {
		temp := g.temp()
		g.line(b, level, fmt.Sprintf("%s := %s", temp, subjectCode))
		subjectCode = temp
	}
	var chain func(index, level int) error
	chain = func(index, level int) error {
		if index >= len(s.Cases) {
			if s.Else != nil {
				return g.statements(b, s.Else, level)
			}
			return nil
		}
		g.emitPrelude(b, level, cases[index].prelude)
		code := convert(cases[index].code, g.info.ExprTypes[s.Cases[index].Value], g.info.ExprTypes[s.Subject])
		g.line(b, level, fmt.Sprintf("if %s == %s {", subjectCode, code))
		if err := g.statements(b, s.Cases[index].Body, level+1); err != nil {
			return err
		}
		if index+1 < len(s.Cases) || s.Else != nil {
			g.line(b, level, "} else {")
			if err := chain(index+1, level+1); err != nil {
				return err
			}
		}
		g.line(b, level, "}")
		return nil
	}
	return chain(0, level)
}

// targetCode is the Go code for an add/subtract/remove/index
// target name: a variable, or a bare field inside a method.
func (g *generator) targetCode(name string) string {
	if g.receiverGroup != "" && isCapitalName(name) {
		if group := g.info.Groups[g.receiverGroup]; group != nil && group.Field(name) != nil {
			return g.receiverName + "." + name
		}
	}
	return goName(name)
}

func isCapitalName(name string) bool {
	return name != "" && name[0] >= 'A' && name[0] <= 'Z'
}

func (g *generator) addSubtract(b *strings.Builder, stmt parser.Statement, valueExpr parser.Expression, target string, level int, isAdd bool) error {
	value, err := g.compileExpr(valueExpr)
	if err != nil {
		return err
	}
	g.emitPrelude(b, level, value.prelude)
	targetType, ok := g.info.TargetTypes[stmt]
	if !ok {
		return fmt.Errorf("tricks bug: add/subtract target type missing")
	}
	name := g.targetCode(target)
	switch targetType.Kind {
	case checker.List:
		code := convert(value.code, g.info.ExprTypes[valueExpr], *targetType.Elem)
		g.line(b, level, fmt.Sprintf("%s = append(%s, %s)", name, name, code))
	case checker.Decimal:
		code := convert(value.code, g.info.ExprTypes[valueExpr], targetType)
		op := "+="
		if !isAdd {
			op = "-="
		}
		g.line(b, level, fmt.Sprintf("%s %s %s", name, op, code))
	default: // number or text
		op := "+="
		if !isAdd {
			op = "-="
		}
		g.line(b, level, fmt.Sprintf("%s %s %s", name, op, value.code))
	}
	return nil
}

// helperCode holds the small runtime helpers generated programs may
// need. They fail in Tricks's friendly words instead of panicking.
var helperCode = map[string]string{
	"tricksAt": `// tricksAt reads a 1-based list position, failing in plain words
// when the position does not exist.
func tricksAt[T any](list []T, position int) T {
	if position < 1 || position > len(list) {
		fmt.Fprintf(os.Stderr, "Oops — position %d does not exist in this list of %d items.\nFix: positions start at 1, so use a position from 1 to %d.\n", position, len(list), len(list))
		os.Exit(1)
	}
	return list[position-1]
}
`,
	"tricksSetAt": `// tricksSetAt writes a 1-based list position, failing in plain words
// when the position does not exist.
func tricksSetAt[T any](list []T, position int, value T) {
	if position < 1 || position > len(list) {
		fmt.Fprintf(os.Stderr, "Oops — position %d does not exist in this list of %d items.\nFix: positions start at 1, so use a position from 1 to %d, or add to the list to grow it.\n", position, len(list), len(list))
		os.Exit(1)
	}
	list[position-1] = value
}
`,
	"tricksFirst": `// tricksFirst reads the first item of a list.
func tricksFirst[T any](list []T) T {
	if len(list) == 0 {
		fmt.Fprintln(os.Stderr, "Oops — this list is empty, so it has no first item.\nFix: check with is empty before reading .first.")
		os.Exit(1)
	}
	return list[0]
}
`,
	"tricksLast": `// tricksLast reads the last item of a list.
func tricksLast[T any](list []T) T {
	if len(list) == 0 {
		fmt.Fprintln(os.Stderr, "Oops — this list is empty, so it has no last item.\nFix: check with is empty before reading .last.")
		os.Exit(1)
	}
	return list[len(list)-1]
}
`,
	"tricksMapAt": `// tricksMapAt reads a map entry, failing in plain words when the
// key is not in the map.
func tricksMapAt[K comparable, V any](entries map[K]V, key K) V {
	value, ok := entries[key]
	if !ok {
		fmt.Fprintf(os.Stderr, "Oops — this map has no entry for %v.\nFix: check the key spelling, or add the entry first.\n", key)
		os.Exit(1)
	}
	return value
}
`,
	"tricksRemove": `// tricksRemove deletes the first matching item from a list.
// Removing an item that is not there changes nothing.
func tricksRemove[T comparable](list []T, value T) []T {
	for i, item := range list {
		if item == value {
			return append(list[:i], list[i+1:]...)
		}
	}
	return list
}
`,
	"tricksContains": `// tricksContains reports whether a list holds a value.
func tricksContains[T comparable](list []T, value T) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}
`,
	"tricksHasKey": `// tricksHasKey reports whether a map has an entry for a key.
func tricksHasKey[K comparable, V any](entries map[K]V, key K) bool {
	_, ok := entries[key]
	return ok
}
`,
	"tricksIsEmpty": `// tricksIsEmpty reports whether a mixed-type value is empty.
func tricksIsEmpty(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.String, reflect.Slice, reflect.Map:
		return v.Len() == 0
	default:
		return false
	}
}
`,
	"tricksLength": `// tricksLength is the length of a mixed-type value that has one.
func tricksLength(value any) int {
	if text, ok := value.(string); ok {
		return len([]rune(text))
	}
	v := reflect.ValueOf(value)
	if v.Kind() == reflect.Slice || v.Kind() == reflect.Map {
		return v.Len()
	}
	fmt.Fprintln(os.Stderr, "Oops — this value has no length.\nFix: length works on a list, a map or text.")
	os.Exit(1)
	return 0
}
`,
	"tricksIndex": `// tricksIndex reads an entry from a mixed-type value, such as a
// list or map stored inside a mixed-value map.
func tricksIndex(value any, key any) any {
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Map:
		entry := v.MapIndex(reflect.ValueOf(key))
		if !entry.IsValid() {
			fmt.Fprintf(os.Stderr, "Oops — this map has no entry for %v.\nFix: check the key spelling, or add the entry first.\n", key)
			os.Exit(1)
		}
		return entry.Interface()
	case reflect.Slice:
		position, ok := key.(int)
		if !ok || position < 1 || position > v.Len() {
			fmt.Fprintf(os.Stderr, "Oops — position %v does not exist in this list.\nFix: positions start at 1.\n", key)
			os.Exit(1)
		}
		return v.Index(position - 1).Interface()
	default:
		fmt.Fprintln(os.Stderr, "Oops — this value has no entries to read.\nFix: only lists and maps have entries.")
		os.Exit(1)
		return nil
	}
}
`,
}
