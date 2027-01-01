package tiki

// Native libraries (Phase 3): a library whose api.trx declares
// tasks with native to ... and whose go/ folder holds the Go
// package that implements them. Installing one still executes
// nothing, but running a program that uses it executes that Go
// code, so install requires explicit --allow-native consent and
// tricks.lock records native yes. Validation here is static: Go
// source is parsed with go/parser, never compiled or run, and
// every declaration is checked against the exported Go function
// it will call.

import (
	"fmt"
	"go/ast"
	goparser "go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/codegen"
	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

// NativeModulePath is the Go module a native library's go/
// folder must declare.
func NativeModulePath(name string) string { return codegen.NativeModulePath(name) }

// ValidateNativeLib statically checks a native library folder:
// api.trx entry, go/ package named after the library, a go.mod
// declaring tiki.local/<name> with no external dependencies, no
// cgo, only standard-library imports, and an exported Go
// function (or method) with the exact bridge signature for
// every native declaration. It returns nil for a pure library.
func ValidateNativeLib(dir string, info *Info) error {
	if info == nil || !info.Native {
		return nil
	}
	if info.Entry != "api.trx" {
		return fmt.Errorf("Oops — the native library %s says its entry is %q, but a native library's declarations live in api.trx.\nFix: rename the entry file to api.trx and write entry \"api.trx\" in tricks.info.", info.Name, info.Entry)
	}
	goDir := filepath.Join(dir, "go")
	if stat, err := os.Stat(goDir); err != nil || !stat.IsDir() {
		return fmt.Errorf("Oops — the native library %s has no go folder, so its native tasks have no Go implementation.\nFix: add go/ holding a Go package named %s, with go/go.mod declaring module %s.", info.Name, info.Name, NativeModulePath(info.Name))
	}
	if err := validateNativeGoMod(goDir, info.Name); err != nil {
		return err
	}
	apiPath := filepath.Join(dir, "api.trx")
	apiSource, err := os.ReadFile(apiPath)
	if err != nil {
		return fmt.Errorf("Oops — I could not read %q: %w", apiPath, err)
	}
	program, err := parser.Parse(apiPath, string(apiSource))
	if err != nil {
		return err
	}
	groups := map[string]*parser.GroupDecl{}
	var decls []*parser.TaskDecl
	for _, stmt := range program.Statements {
		switch st := stmt.(type) {
		case *parser.GroupDecl:
			groups[st.Name] = st
		case *parser.TaskDecl:
			if st.Native {
				decls = append(decls, st)
			}
		}
	}
	// A native library may declare no tasks at all: a runtime
	// library like the official web framework, whose surface is
	// language syntax the compiler generates calls for, not
	// tasks a program calls. Its Go package is still parsed and
	// held to every rule below (package name, no cgo, standard
	// library only), and installing it still needs consent
	// unless it is official.
	pkg, err := parseNativePackage(goDir, info.Name)
	if err != nil {
		return err
	}
	for _, decl := range decls {
		if err := validateNativeDeclSignature(info, decl, groups, pkg); err != nil {
			return err
		}
	}
	// Structs for groups the native signatures use must match
	// the api.trx fields exactly.
	usedGroups := map[string]bool{}
	var markGroup func(ref *parser.TypeRef)
	markGroup = func(ref *parser.TypeRef) {
		if ref == nil {
			return
		}
		if _, ok := groups[ref.Name]; ok {
			if usedGroups[ref.Name] {
				return
			}
			usedGroups[ref.Name] = true
			for _, field := range groups[ref.Name].Fields {
				markGroup(field.Type)
			}
		}
		markGroup(ref.Elem)
		markGroup(ref.Key)
	}
	for _, decl := range decls {
		for _, input := range decl.Inputs {
			markGroup(input.Type)
		}
		markGroup(decl.ReturnType)
		if decl.Group != "" {
			markGroup(&parser.TypeRef{Name: decl.Group})
		}
	}
	for name := range usedGroups {
		if err := validateNativeStruct(info, groups[name], groups, pkg); err != nil {
			return err
		}
	}
	return nil
}

func validateNativeGoMod(goDir, name string) error {
	path := filepath.Join(goDir, "go.mod")
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("Oops — the native library %s has no go/go.mod.\nFix: create it with two lines:\nmodule %s\n\ngo 1.22", name, NativeModulePath(name))
	}
	module := ""
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		fields := strings.Fields(line)
		switch fields[0] {
		case "module":
			if len(fields) == 2 {
				module = fields[1]
			}
		case "go", "toolchain":
			// Version lines are fine.
		default:
			return fmt.Errorf("Oops — go/go.mod in the native library %s says %q, but a native library may not depend on other Go modules yet: builds run offline with GOPROXY=off.\nFix: use only the Go standard library, and keep go.mod to the module and go lines.", name, line)
		}
	}
	if module != NativeModulePath(name) {
		return fmt.Errorf("Oops — go/go.mod in the native library %s declares module %q, but Tiki builds it as %q.\nFix: write module %s in go/go.mod.", name, module, NativeModulePath(name), NativeModulePath(name))
	}
	return nil
}

// nativePackage is the parsed Go package of a native library.
type nativePackage struct {
	funcs   map[string]*ast.FuncDecl // exported name -> declaration
	methods map[string]*ast.FuncDecl // Group.Name -> declaration
	structs map[string]*ast.StructType
	imports map[string]string // alias -> path, across files
}

func parseNativePackage(goDir, libName string) (*nativePackage, error) {
	entries, err := os.ReadDir(goDir)
	if err != nil {
		return nil, fmt.Errorf("Oops — I could not list %q: %w", goDir, err)
	}
	pkg := &nativePackage{
		funcs:   map[string]*ast.FuncDecl{},
		methods: map[string]*ast.FuncDecl{},
		structs: map[string]*ast.StructType{},
		imports: map[string]string{},
	}
	fset := token.NewFileSet()
	goFiles := 0
	for _, entry := range entries {
		if entry.IsDir() {
			// One package, in go/ itself. Subfolders would be
			// other packages the bridge cannot see.
			sub, _ := os.ReadDir(filepath.Join(goDir, entry.Name()))
			for _, subEntry := range sub {
				if strings.HasSuffix(subEntry.Name(), ".go") {
					return nil, fmt.Errorf("Oops — the native library %s has Go code in go/%s, but a native library is one package directly in go/.\nFix: move that code into go/ itself.", libName, entry.Name())
				}
			}
			continue
		}
		if !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		goFiles++
		if err := checkNativeGoFileName(libName, entry.Name()); err != nil {
			return nil, err
		}
		path := filepath.Join(goDir, entry.Name())
		file, err := goparser.ParseFile(fset, path, nil, goparser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("Oops — the Go code in %s does not parse: %v\nFix: fix the Go syntax; tricks tiki check-lib validates it without running it.", filepath.Join("go", entry.Name()), err)
		}
		isTest := strings.HasSuffix(entry.Name(), "_test.go")
		if file.Name.Name != libName && !(isTest && file.Name.Name == libName+"_test") {
			return nil, fmt.Errorf("Oops — %s is package %s, but the native library %s needs package %s.\nFix: write package %s at the top of every Go file in go/.", filepath.Join("go", entry.Name()), file.Name.Name, libName, libName, libName)
		}
		for _, group := range file.Comments {
			for _, comment := range group.List {
				if strings.HasPrefix(comment.Text, "//go:build") {
					return nil, fmt.Errorf("Oops — %s has a build constraint, but a native library must build on every platform Tricks runs on.\nFix: remove the //go:build line and write portable Go.", filepath.Join("go", entry.Name()))
				}
			}
		}
		for _, spec := range file.Imports {
			importPath, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			if importPath == "C" {
				return nil, fmt.Errorf("Oops — %s imports \"C\" (cgo), which native libraries may not use: it needs a C compiler on the user's machine and breaks the single-binary promise.\nFix: write the implementation in pure Go with the standard library.", filepath.Join("go", entry.Name()))
			}
			first, _, _ := strings.Cut(importPath, "/")
			if strings.Contains(first, ".") {
				return nil, fmt.Errorf("Oops — %s imports %q, but a native library may only use the Go standard library yet: builds run offline.\nFix: remove that import, or vendor the code into go/ as part of the package.", filepath.Join("go", entry.Name()), importPath)
			}
			alias := importPath[strings.LastIndex(importPath, "/")+1:]
			if spec.Name != nil {
				alias = spec.Name.Name
			}
			pkg.imports[alias] = importPath
		}
		if isTest {
			continue
		}
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					if _, exists := pkg.funcs[d.Name.Name]; exists {
						return nil, fmt.Errorf("Oops — the native library %s defines func %s twice.\nFix: keep one definition.", libName, d.Name.Name)
					}
					pkg.funcs[d.Name.Name] = d
				} else if len(d.Recv.List) == 1 {
					recv := receiverTypeName(d.Recv.List[0].Type)
					key := recv + "." + d.Name.Name
					if _, exists := pkg.methods[key]; exists {
						return nil, fmt.Errorf("Oops — the native library %s defines method %s twice.\nFix: keep one definition.", libName, key)
					}
					pkg.methods[key] = d
				}
			case *ast.GenDecl:
				if d.Tok != token.TYPE {
					continue
				}
				for _, spec := range d.Specs {
					typeSpec, ok := spec.(*ast.TypeSpec)
					if !ok {
						continue
					}
					if structType, ok := typeSpec.Type.(*ast.StructType); ok {
						pkg.structs[typeSpec.Name.Name] = structType
					}
				}
			}
		}
	}
	if goFiles == 0 {
		return nil, fmt.Errorf("Oops — the native library %s has no Go files in go/.\nFix: add go/%s.go with package %s implementing the api.trx declarations.", libName, libName, libName)
	}
	return pkg, nil
}

// checkNativeGoFileName rejects OS/arch-suffixed Go files: the
// bridge builds the same package everywhere.
func checkNativeGoFileName(libName, name string) error {
	base := strings.TrimSuffix(strings.TrimSuffix(name, "_test.go"), ".go")
	parts := strings.Split(base, "_")
	if len(parts) < 2 {
		return nil
	}
	platforms := map[string]bool{
		"windows": true, "linux": true, "darwin": true, "freebsd": true,
		"openbsd": true, "netbsd": true, "android": true, "ios": true,
		"amd64": true, "arm64": true, "386": true, "arm": true, "wasm": true,
	}
	if platforms[parts[len(parts)-1]] {
		return fmt.Errorf("Oops — %s is a platform-specific Go file, but a native library must build on every platform Tricks runs on.\nFix: write portable Go in one package, without OS or architecture file suffixes.", filepath.Join("go", name))
	}
	return nil
}

func receiverTypeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return receiverTypeName(t.X)
	}
	return ""
}

// nativeTypeString is the Go type a Tricks type must have in a
// native package, or an error when it cannot cross the bridge.
func nativeTypeString(ref *parser.TypeRef, groups map[string]*parser.GroupDecl) (string, error) {
	if ref == nil {
		return "", fmt.Errorf("no type written")
	}
	switch ref.Name {
	case "number":
		return "int64", nil
	case "decimal":
		return "float64", nil
	case "text":
		return "string", nil
	case "bool":
		return "bool", nil
	case "time":
		return "time.Time", nil
	case "list":
		elem, err := nativeTypeString(ref.Elem, groups)
		if err != nil {
			return "", err
		}
		return "[]" + elem, nil
	case "map":
		if ref.Key == nil || ref.Key.Name != "text" {
			return "", fmt.Errorf("map keys crossing into Go must be text")
		}
		elem, err := nativeTypeString(ref.Elem, groups)
		if err != nil {
			return "", err
		}
		return "map[string]" + elem, nil
	case "nothing":
		return "", fmt.Errorf("nothing cannot be a native input")
	default:
		if _, ok := groups[ref.Name]; ok {
			return ref.Name, nil
		}
		return "", fmt.Errorf("type %s is not declared in api.trx", ref.Name)
	}
}

func validateNativeDeclSignature(info *Info, decl *parser.TaskDecl, groups map[string]*parser.GroupDecl, pkg *nativePackage) error {
	goName := codegen.NativeGoName(decl.Name)
	var fn *ast.FuncDecl
	var want string
	if decl.Group != "" {
		fn = pkg.methods[decl.Group+"."+goName]
		want = fmt.Sprintf("func (%s) %s", decl.Group, goName)
	} else {
		fn = pkg.funcs[goName]
		want = "func " + goName
	}
	// Build the expected signature text for errors and compare.
	params := make([]string, len(decl.Inputs))
	for i, input := range decl.Inputs {
		typ, err := nativeTypeString(input.Type, groups)
		if err != nil {
			return fmt.Errorf("Oops — the input %q of native task %q cannot cross into Go: %v.\nFix: native types are number, decimal, text, yes-no, time, list of <type>, map of text to <type>, and groups declared in api.trx.", input.Name, decl.Name, err)
		}
		params[i] = typ
	}
	var results []string
	if decl.ReturnType != nil && decl.ReturnType.Name != "nothing" {
		typ, err := nativeTypeString(decl.ReturnType, groups)
		if err != nil {
			return fmt.Errorf("Oops — the return value of native task %q cannot cross into Go: %v.\nFix: native types are number, decimal, text, yes-no, time, list of <type>, map of text to <type>, and groups declared in api.trx.", decl.Name, err)
		}
		results = append(results, typ)
	}
	if decl.NativeCanFail {
		results = append(results, "error")
	}
	signature := want + "(" + strings.Join(params, ", ") + ")"
	if len(results) == 1 {
		signature += " " + results[0]
	} else if len(results) > 1 {
		signature += " (" + strings.Join(results, ", ") + ")"
	}
	if fn == nil {
		return fmt.Errorf("Oops — api.trx declares native task %q, but the go package has no %s.\nFix: add it to go/: %s { ... }", decl.Name, want, signature)
	}
	gotParams, variadic := fieldTypes(fn.Type.Params, pkg)
	gotResults, _ := fieldTypes(fn.Type.Results, pkg)
	if variadic || !equalStrings(gotParams, params) || !equalStrings(gotResults, results) {
		return fmt.Errorf("Oops — %s in the go package does not match api.trx.\nFix: its signature must be exactly: %s", want, signature)
	}
	return nil
}

func validateNativeStruct(info *Info, group *parser.GroupDecl, groups map[string]*parser.GroupDecl, pkg *nativePackage) error {
	structType, ok := pkg.structs[group.Name]
	if !ok {
		fields := make([]string, len(group.Fields))
		for i, field := range group.Fields {
			typ, _ := nativeTypeString(field.Type, groups)
			fields[i] = field.Name + " " + typ
		}
		return fmt.Errorf("Oops — api.trx declares the group %s and a native task uses it, but the go package has no struct %s.\nFix: add: type %s struct { %s }", group.Name, group.Name, group.Name, strings.Join(fields, "; "))
	}
	type goField struct{ name, typ string }
	var got []goField
	if structType.Fields != nil {
		for _, field := range structType.Fields.List {
			if len(field.Names) == 0 {
				return fmt.Errorf("Oops — struct %s in the go package embeds a field, which the bridge cannot map.\nFix: write every field by name, matching api.trx.", group.Name)
			}
			for _, name := range field.Names {
				got = append(got, goField{name.Name, astTypeString(field.Type, pkg)})
			}
		}
	}
	if len(got) != len(group.Fields) {
		return fmt.Errorf("Oops — struct %s in the go package has %d fields, but api.trx declares %d.\nFix: make the struct fields match the group fields exactly, in name and type.", group.Name, len(got), len(group.Fields))
	}
	for i, field := range group.Fields {
		want, err := nativeTypeString(field.Type, groups)
		if err != nil {
			return fmt.Errorf("Oops — the field %s of group %s cannot cross into Go: %v.\nFix: native field types are number, decimal, text, yes-no, time, list of <type>, map of text to <type>, and groups declared in api.trx.", field.Name, group.Name, err)
		}
		if got[i].name != field.Name || got[i].typ != want {
			return fmt.Errorf("Oops — struct %s field %d is %s %s in Go, but api.trx says %s %s.\nFix: make the struct fields match the group fields exactly, in name and type.", group.Name, i+1, got[i].name, got[i].typ, field.Name, want)
		}
	}
	return nil
}

// fieldTypes expands a parameter/result list to type strings,
// resolving the time import alias. Variadic parameters are
// reported separately; the bridge has no variadic form.
func fieldTypes(list *ast.FieldList, pkg *nativePackage) (types []string, variadic bool) {
	if list == nil {
		return nil, false
	}
	for _, field := range list.List {
		if _, ok := field.Type.(*ast.Ellipsis); ok {
			variadic = true
		}
		count := len(field.Names)
		if count == 0 {
			count = 1
		}
		for i := 0; i < count; i++ {
			types = append(types, astTypeString(field.Type, pkg))
		}
	}
	return types, variadic
}

func astTypeString(expr ast.Expr, pkg *nativePackage) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.ArrayType:
		if t.Len == nil {
			return "[]" + astTypeString(t.Elt, pkg)
		}
	case *ast.MapType:
		return "map[" + astTypeString(t.Key, pkg) + "]" + astTypeString(t.Value, pkg)
	case *ast.SelectorExpr:
		if ident, ok := t.X.(*ast.Ident); ok {
			if pkg.imports[ident.Name] == "time" && t.Sel.Name == "Time" {
				return "time.Time"
			}
			return ident.Name + "." + t.Sel.Name
		}
	case *ast.Ellipsis:
		return "..." + astTypeString(t.Elt, pkg)
	}
	return fmt.Sprintf("%T", expr)
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// SortedNativeNames is a small helper for deterministic reports.
func SortedNativeNames(entries []LockEntry) []string {
	var names []string
	for _, entry := range entries {
		if entry.Native {
			names = append(names, entry.Name)
		}
	}
	sort.Strings(names)
	return names
}
