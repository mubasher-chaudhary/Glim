package codegen

import (
	"fmt"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/checker"
	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

// NativeModulePath is the Go module path a native library's go/
// folder must declare: tiki.local/<name>. The runner replaces it
// with the installed library folder at build time, so no network
// is ever needed.
func NativeModulePath(lib string) string { return "tiki.local/" + lib }

// NativeGoName maps a Tricks task name to the exported Go
// function a native library must provide: new_uuid -> NewUUID,
// hash_text -> HashText. Common acronyms stay upper-case.
func NativeGoName(name string) string {
	acronyms := map[string]string{
		"uuid": "UUID", "id": "ID", "url": "URL", "http": "HTTP",
		"https": "HTTPS", "json": "JSON", "api": "API", "sql": "SQL",
		"ip": "IP", "html": "HTML", "xml": "XML", "csv": "CSV",
	}
	var b strings.Builder
	for _, part := range strings.Split(name, "_") {
		if part == "" {
			continue
		}
		if acronym, ok := acronyms[part]; ok {
			b.WriteString(acronym)
			continue
		}
		b.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}
	return b.String()
}

func nativeAlias(lib string) string { return "_tricksNative_" + lib }

// nativeTaskFunc generates the wrapper between a native
// declaration and its Go package: it converts values across the
// bridge (number is int in Tricks programs and int64 in native
// packages; groups convert field by field) and preserves the
// failure shape, so callers handle native failures exactly like
// Tricks task failures.
func (g *generator) nativeTaskFunc(b *strings.Builder, decl *parser.TaskDecl, sig *checker.TaskSig) error {
	alias := nativeAlias(sig.NativeLib)
	if g.nativeImports == nil {
		g.nativeImports = map[string]string{}
	}
	g.nativeImports[alias] = NativeModulePath(sig.NativeLib)

	inputs := make([]string, len(sig.Inputs))
	args := make([]string, len(sig.Inputs))
	for i, input := range sig.Inputs {
		inputs[i] = fmt.Sprintf("%s %s", goName(input.Name), input.Type.GoType())
		args[i] = g.toNative(goName(input.Name), input.Type, alias, 0)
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
	call := fmt.Sprintf("%s.%s(%s)", alias, NativeGoName(decl.Name), strings.Join(args, ", "))
	var prelude []string
	if decl.Group != "" {
		recv := receiverName(decl)
		receiver = fmt.Sprintf("(%s %s) ", recv, decl.Group)
		converted := "_tricksReceiver"
		prelude = append(prelude, fmt.Sprintf("%s := %s", converted,
			g.toNative(recv, checker.Type{Kind: checker.Group, Name: decl.Group}, alias, 0)))
		// The method receives a copy of the group value; it
		// cannot change the caller's group. Return a new value
		// instead (documented in docs/tiki.md).
		call = fmt.Sprintf("%s.%s(%s)", converted, NativeGoName(decl.Name), strings.Join(args, ", "))
	}

	g.line(b, 0, fmt.Sprintf("func %s%s(%s)%s {", receiver, goName(decl.Name), strings.Join(inputs, ", "), returns))
	for _, line := range prelude {
		g.line(b, 1, line)
	}
	switch {
	case sig.ReturnType != nil && sig.CanFail:
		g.line(b, 1, fmt.Sprintf("_tricksValue, _tricksErr := %s", call))
		g.line(b, 1, "if _tricksErr != nil {")
		g.line(b, 2, fmt.Sprintf("return %s, _tricksErr", g.zeroCode(*sig.ReturnType)))
		g.line(b, 1, "}")
		g.line(b, 1, fmt.Sprintf("return %s, nil", g.fromNative("_tricksValue", *sig.ReturnType, alias, 0)))
	case sig.ReturnType != nil:
		g.line(b, 1, fmt.Sprintf("return %s", g.fromNative(call, *sig.ReturnType, alias, 0)))
	case sig.CanFail:
		g.line(b, 1, fmt.Sprintf("_tricksErr := %s", call))
		g.line(b, 1, "if _tricksErr != nil {")
		g.line(b, 2, "return _tricksErr")
		g.line(b, 1, "}")
		g.line(b, 1, "return nil")
	default:
		g.line(b, 1, call)
	}
	g.line(b, 0, "}")
	return nil
}

// nativeGoType is the Go type in a native package for a Tricks
// type: number is int64 there, groups are the package's structs.
func nativeGoType(typ checker.Type, alias string) string {
	switch typ.Kind {
	case checker.Number:
		return "int64"
	case checker.Decimal:
		return "float64"
	case checker.Text:
		return "string"
	case checker.Bool:
		return "bool"
	case checker.Time:
		return "time.Time"
	case checker.List:
		return "[]" + nativeGoType(*typ.Elem, alias)
	case checker.Map:
		return "map[string]" + nativeGoType(*typ.Elem, alias)
	case checker.Group:
		return alias + "." + typ.Name
	}
	return "any"
}

// toNative converts a Tricks-program value to its native-package
// shape. code is a plain variable or field access, safe to read
// more than once.
func (g *generator) toNative(code string, typ checker.Type, alias string, depth int) string {
	switch typ.Kind {
	case checker.Number:
		return fmt.Sprintf("int64(%s)", code)
	case checker.List:
		out := fmt.Sprintf("_tricksOut%d", depth)
		item := fmt.Sprintf("_tricksItem%d", depth)
		return fmt.Sprintf("func() %s { if %s == nil { return nil }; %s := make(%s, 0, len(%s)); for _, %s := range %s { %s = append(%s, %s) }; return %s }()",
			nativeGoType(typ, alias), code, out, nativeGoType(typ, alias), code, item, code, out, out,
			g.toNative(item, *typ.Elem, alias, depth+1), out)
	case checker.Map:
		out := fmt.Sprintf("_tricksOut%d", depth)
		key := fmt.Sprintf("_tricksKey%d", depth)
		item := fmt.Sprintf("_tricksItem%d", depth)
		return fmt.Sprintf("func() %s { if %s == nil { return nil }; %s := make(%s, len(%s)); for %s, %s := range %s { %s[%s] = %s }; return %s }()",
			nativeGoType(typ, alias), code, out, nativeGoType(typ, alias), code, key, item, code, out, key,
			g.toNative(item, *typ.Elem, alias, depth+1), out)
	case checker.Group:
		group := g.info.Groups[typ.Name]
		if group == nil {
			return code
		}
		fields := make([]string, len(group.Fields))
		for i, field := range group.Fields {
			fields[i] = fmt.Sprintf("%s: %s", field.Name,
				g.toNative(code+"."+field.Name, field.Type, alias, depth+1))
		}
		return fmt.Sprintf("%s.%s{%s}", alias, typ.Name, strings.Join(fields, ", "))
	}
	if typ.Kind == checker.Time {
		g.needsTime = true
	}
	return code
}

// fromNative converts a native-package value back to the
// Tricks-program shape.
func (g *generator) fromNative(code string, typ checker.Type, alias string, depth int) string {
	switch typ.Kind {
	case checker.Number:
		return fmt.Sprintf("int(%s)", code)
	case checker.List:
		out := fmt.Sprintf("_tricksOut%d", depth)
		item := fmt.Sprintf("_tricksItem%d", depth)
		// code may be a call: bind it once inside the closure by
		// passing it as the closure's input.
		return fmt.Sprintf("func(_tricksIn %s) %s { if _tricksIn == nil { return nil }; %s := make(%s, 0, len(_tricksIn)); for _, %s := range _tricksIn { %s = append(%s, %s) }; return %s }(%s)",
			nativeGoType(typ, alias), typ.GoType(), out, typ.GoType(), item, out, out,
			g.fromNative(item, *typ.Elem, alias, depth+1), out, code)
	case checker.Map:
		out := fmt.Sprintf("_tricksOut%d", depth)
		key := fmt.Sprintf("_tricksKey%d", depth)
		item := fmt.Sprintf("_tricksItem%d", depth)
		return fmt.Sprintf("func(_tricksIn %s) %s { if _tricksIn == nil { return nil }; %s := make(%s, len(_tricksIn)); for %s, %s := range _tricksIn { %s[%s] = %s }; return %s }(%s)",
			nativeGoType(typ, alias), typ.GoType(), out, typ.GoType(), key, item, out, key,
			g.fromNative(item, *typ.Elem, alias, depth+1), out, code)
	case checker.Group:
		group := g.info.Groups[typ.Name]
		if group == nil {
			return code
		}
		// code may be a call; bind it once.
		fields := make([]string, len(group.Fields))
		for i, field := range group.Fields {
			fields[i] = fmt.Sprintf("%s: %s", field.Name,
				g.fromNative("_tricksIn."+field.Name, field.Type, alias, depth+1))
		}
		return fmt.Sprintf("func(_tricksIn %s) %s { return %s{%s} }(%s)",
			nativeGoType(typ, alias), typ.GoType(), typ.Name, strings.Join(fields, ", "), code)
	}
	if typ.Kind == checker.Time {
		g.needsTime = true
	}
	return code
}
