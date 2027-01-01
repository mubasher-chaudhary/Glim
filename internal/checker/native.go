package checker

import (
	"fmt"

	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

// NativeLib identifies one installed native Tiki library for the
// checker: native declarations are legal only in its api.trx, and
// calls to them generate calls into its Go package.
type NativeLib struct {
	Name    string
	APIFile string
}

// validateNativeDecl enforces the native bridge rules for one
// declaration. It runs after groups are resolved, from
// checkTaskBody, so group field types are known.
func (c *checker) validateNativeDecl(decl *parser.TaskDecl, sig *taskSig) error {
	libName, ok := c.nativeAPIs[c.file]
	if !ok {
		return c.errorAt(decl.Line, decl.Column,
			"A native task can only be declared in the api.trx of a native Tiki library, because its body is Go code in that library's go folder.",
			"Write a normal task here (to name ... with a body), or move this declaration into a native library and install it with: tricks tiki install <lib> --allow-native")
	}
	sig.pub.Native = true
	sig.pub.NativeLib = libName
	sig.pub.CanFail = decl.NativeCanFail
	sig.observedFail = decl.NativeCanFail
	if decl.ReturnType == nil {
		return c.errorAt(decl.Line, decl.Column,
			fmt.Sprintf("The native task %q does not say what it returns, and the Go bridge cannot guess.", decl.Name),
			"Write the return type, like: native to new_stamp returns text — or returns nothing when it gives no value. Add can fail at the end when the Go function can fail.")
	}
	for _, input := range decl.Inputs {
		if input.Type == nil {
			return c.errorAt(input.Line, input.Column,
				fmt.Sprintf("The input %q of native task %q has no type, and the Go bridge cannot guess.", input.Name, decl.Name),
				fmt.Sprintf("Write its type, like: native to %s %s text returns text", decl.Name, input.Name))
		}
	}
	// Every type crossing the bridge must map to Go exactly.
	for i, input := range sig.pub.Inputs {
		if err := c.checkNativeType(decl, input.Type, "input "+input.Name); err != nil {
			return err
		}
		_ = i
	}
	if sig.pub.ReturnType != nil {
		if err := c.checkNativeType(decl, *sig.pub.ReturnType, "return value"); err != nil {
			return err
		}
	}
	if decl.Group != "" {
		if err := c.checkNativeType(decl, groupType(decl.Group), "receiver"); err != nil {
			return err
		}
	}
	return nil
}

// checkNativeType reports whether a type may cross the native
// bridge. Group types must be declared in the same api.trx, so
// the library's Go package can define the matching struct.
func (c *checker) checkNativeType(decl *parser.TaskDecl, typ Type, what string) error {
	return c.checkNativeTypeSeen(decl, typ, what, map[string]bool{})
}

func (c *checker) checkNativeTypeSeen(decl *parser.TaskDecl, typ Type, what string, seen map[string]bool) error {
	switch typ.Kind {
	case Number, Decimal, Text, Bool, Time:
		return nil
	case List:
		if typ.Elem == nil {
			break
		}
		return c.checkNativeTypeSeen(decl, *typ.Elem, what, seen)
	case Map:
		if typ.Key == nil || typ.Elem == nil {
			break
		}
		if typ.Key.Kind != Text {
			return c.errorAt(decl.Line, decl.Column,
				fmt.Sprintf("The %s of native task %q is %s, but a map crossing into Go must have text keys.", what, decl.Name, typ),
				"Use map of text to <type>, or pass a list instead.")
		}
		return c.checkNativeTypeSeen(decl, *typ.Elem, what, seen)
	case Group:
		if c.declFiles["group:"+typ.Name] != c.file {
			return c.errorAt(decl.Line, decl.Column,
				fmt.Sprintf("The %s of native task %q is the group %s, which is not declared in this library's api.trx.", what, decl.Name, typ.Name),
				fmt.Sprintf("Declare a %s has in api.trx and define the matching Go struct in the go package, or pass plain values instead.", typ.Name))
		}
		if seen[typ.Name] {
			return nil
		}
		seen[typ.Name] = true
		group := c.groups[typ.Name]
		if group == nil {
			break
		}
		for _, field := range group.Fields {
			if err := c.checkNativeTypeSeen(decl, field.Type, "field "+field.Name, seen); err != nil {
				return err
			}
		}
		return nil
	}
	return c.errorAt(decl.Line, decl.Column,
		fmt.Sprintf("The %s of native task %q is %s, which cannot cross into Go.", what, decl.Name, typ),
		"Native types are number, decimal, text, yes-no, time, list of <type>, map of text to <type>, and groups declared in api.trx.")
}
