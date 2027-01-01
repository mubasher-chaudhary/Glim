// Standard modules (spec 4.2): the phrases behind use files,
// use json, use http, use time, use math, use env, use text and
// use uuid. These ship with the language; see docs/stdlib.md.
//
// Every phrase has a fixed type, and the ones that can fail at run
// time (reading a file, fetching a page, a missing setting, ...)
// follow the usual rule from spec 3.11: inside try, with or else,
// or inside a task, which passes the failure to its caller. Phrases
// that give nothing (write to file, wait, ...) may only be used as
// a whole line. use web phrases are recognised so the checker can
// ask for the use line; the web phase implements them.
package checker

import (
	"fmt"

	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

// modulePhraseCanFail reports whether a phrase can fail at run
// time and so must be handled. It is the one list both the
// failure pre-scan and or else validation use.
func modulePhraseCanFail(e *parser.ModulePhrase) bool {
	switch e.Phrase {
	case "read file", "write to file", "append to file", "delete file",
		"turn into json", "read json",
		"fetch", "send to url",
		"get setting", "normalize_uuid":
		return true
	}
	return false
}

// modulePhraseGivesNothing reports whether a phrase is used for
// its effect alone, like a task that gives nothing.
func modulePhraseGivesNothing(e *parser.ModulePhrase) bool {
	switch e.Phrase {
	case "write to file", "append to file", "delete file", "wait":
		return true
	}
	return false
}

// checkModulePhrase checks one standard-library phrase: the use
// line, its inputs' types, its result type, and the failure rule.
func (c *checker) checkModulePhrase(e *parser.ModulePhrase, s *scope) (exprResult, error) {
	if !c.fileUses[c.file][e.Module] {
		return exprResult{}, c.errorAt(e.Line, e.Column,
			fmt.Sprintf("%s needs the %s module, which %s does not use yet.", e.Phrase, e.Module, c.file),
			fmt.Sprintf("Add use %s at the very top of %s. Each file that uses a module needs its own use line.", e.Module, c.file))
	}
	// A phrase that gives nothing may only stand as a whole line
	// (or as the value side of or else on its own line), exactly
	// like a task that gives nothing. Capture the permission now
	// so a nested phrase in its inputs cannot borrow it.
	allowVoid := c.allowVoidTop
	c.allowVoidTop = false
	if modulePhraseGivesNothing(e) && !allowVoid {
		return exprResult{}, c.errorAt(e.Line, e.Column,
			fmt.Sprintf("%s does not give a value, so it cannot be used as one.", e.Phrase),
			"Put it on its own line.")
	}

	var result Type
	var err error
	switch e.Phrase {
	case "read file":
		if err = c.checkTextArg(e, 0, s, "read file needs the file name as text",
			`Write it like: content = read file "config.txt" or else ""`); err != nil {
			return exprResult{}, err
		}
		result = simple(Text)
	case "write to file", "append to file":
		verb := "write"
		if e.Phrase == "append to file" {
			verb = "append"
		}
		if err = c.checkTextArg(e, 0, s,
			fmt.Sprintf("%s needs the text to put in the file", verb),
			fmt.Sprintf("Turn the value into text first, like: %s text from value to file \"notes.txt\", or turn it into json.", verb)); err != nil {
			return exprResult{}, err
		}
		if err = c.checkTextArg(e, 1, s, "the file name must be text",
			fmt.Sprintf("Write it like: %s \"hello\" to file \"notes.txt\"", verb)); err != nil {
			return exprResult{}, err
		}
		result = simple(Nothing)
	case "delete file":
		if err = c.checkTextArg(e, 0, s, "delete file needs the file name as text",
			`Write it like: delete file "old.txt"`); err != nil {
			return exprResult{}, err
		}
		result = simple(Nothing)
	case "file exists":
		if err = c.checkTextArg(e, 0, s, "file exists needs the file name as text",
			`Write it like: if file "config.txt" exists`); err != nil {
			return exprResult{}, err
		}
		result = simple(Bool)
	case "turn into json":
		value, err := c.checkArg(e, 0, s)
		if err != nil {
			return exprResult{}, err
		}
		if value.typ.Kind == Nothing {
			return exprResult{}, c.errorExpr(e.Args[0],
				"nothing cannot be turned into json.",
				"Turn a real value into json, like: turn user into json")
		}
		if containsChannel(value.typ) {
			return exprResult{}, c.errorExpr(e.Args[0],
				"A channel cannot be turned into json, because json holds data, not channels.",
				"Receive a value from the channel first, then turn that into json.")
		}
		result = simple(Text)
	case "read json":
		if err = c.checkTextArg(e, 0, s, "read json needs the json as text",
			"Write it like: user = read json content as User or else User Name \"unknown\""); err != nil {
			return exprResult{}, err
		}
		if e.ExtraType == nil {
			return exprResult{}, c.errorAt(e.Line, e.Column,
				"read json needs to know what shape to read the json as.",
				"Add as and a type, like: read json content as User, or as list of User for a json list.")
		}
		typ, err := c.resolveTypeRef(e.ExtraType)
		if err != nil {
			return exprResult{}, err
		}
		if containsChannel(typ) {
			return exprResult{}, c.errorAt(e.Line, e.Column,
				"json cannot be read as a channel, because json holds data, not channels.",
				"Read it as a group, a list, a map or a plain value, like: read json content as User")
		}
		result = typ
	case "fetch":
		if err = c.checkTextArg(e, 0, s, "fetch needs the address as text",
			`Write it like: page = fetch "https://example.com" or else ""`); err != nil {
			return exprResult{}, err
		}
		result = simple(Text)
	case "send to url":
		if err = c.checkTextArg(e, 0, s, "send needs the text to send",
			"Turn the value into json first, like: send turn user into json to url \"https://example.com/users\""); err != nil {
			return exprResult{}, err
		}
		if err = c.checkTextArg(e, 1, s, "the url must be text",
			`Write it like: send "hello" to url "https://example.com"`); err != nil {
			return exprResult{}, err
		}
		result = simple(Text)
	case "now", "today":
		result = simple(Time)
	case "wait":
		if _, err = c.checkNumericArg(e, 0, s, "wait needs a number of seconds",
			"Write it like: wait 2 seconds"); err != nil {
			return exprResult{}, err
		}
		switch e.Extra {
		case "second", "seconds", "minute", "minutes", "hour", "hours",
			"millisecond", "milliseconds":
		case "":
			return exprResult{}, c.errorAt(e.Line, e.Column,
				"wait needs a unit after the number.",
				"Write it like: wait 2 seconds")
		default:
			return exprResult{}, c.errorAt(e.Line, e.Column,
				fmt.Sprintf("I don't know the wait unit %q.", e.Extra),
				"Wait in seconds, minutes, hours or milliseconds, like: wait 2 seconds")
		}
		result = simple(Nothing)
	case "format time":
		value, err := c.checkArg(e, 0, s)
		if err != nil {
			return exprResult{}, err
		}
		if value.typ.Kind == Unknown {
			value.slot.suggest(simple(Time))
		} else if value.typ.Kind != Time {
			return exprResult{}, c.errorExpr(e.Args[0],
				fmt.Sprintf("format time needs a time value, but this is %s.", value.typ),
				"Use now or today, or a variable holding a time, like: format time now as \"2006-01-02\"")
		}
		if err = c.checkTextArg(e, 1, s, "the time format must be text",
			"Write the layout with the reference date, like: format time now as \"2006-01-02\""); err != nil {
			return exprResult{}, err
		}
		result = simple(Text)
	case "round":
		if _, err = c.checkNumericArg(e, 0, s, "round needs a number",
			"Write it like: round 3.7"); err != nil {
			return exprResult{}, err
		}
		result = simple(Number)
	case "square root of":
		if _, err = c.checkNumericArg(e, 0, s, "square root of needs a number",
			"Write it like: square root of 16"); err != nil {
			return exprResult{}, err
		}
		result = simple(Decimal)
	case "random between":
		low, err := c.checkNumericArg(e, 0, s, "random between needs numbers",
			"Write it like: random between 1 and 10")
		if err != nil {
			return exprResult{}, err
		}
		high, err := c.checkNumericArg(e, 1, s, "random between needs numbers",
			"Write it like: random between 1 and 10")
		if err != nil {
			return exprResult{}, err
		}
		merged, err := c.numericResult("random between", low, high, e)
		if err != nil {
			return exprResult{}, err
		}
		result = merged.typ
	case "get setting":
		if err = c.checkTextArg(e, 0, s, "get setting needs the setting name as text",
			`Write it like: port = get setting "PORT" or else "8080"`); err != nil {
			return exprResult{}, err
		}
		result = simple(Text)
	case "uppercase of", "lowercase of", "trim":
		if err = c.checkTextArg(e, 0, s,
			fmt.Sprintf("%s needs text", e.Phrase),
			"Write it like: uppercase of name, lowercase of name, or trim name"); err != nil {
			return exprResult{}, err
		}
		result = simple(Text)
	case "split":
		if err = c.checkTextArg(e, 0, s, "split needs the text to split",
			`Write it like: parts = split names by ","`); err != nil {
			return exprResult{}, err
		}
		if err = c.checkTextArg(e, 1, s, "split needs the separator as text",
			`Write it like: parts = split names by ","`); err != nil {
			return exprResult{}, err
		}
		result = listOf(simple(Text))
	case "join":
		value, err := c.checkArg(e, 0, s)
		if err != nil {
			return exprResult{}, err
		}
		if value.typ.Kind == Unknown {
			value.slot.suggest(listOf(simple(Text)))
		} else if value.typ.Kind != List || value.typ.Elem.Kind != Text {
			return exprResult{}, c.errorExpr(e.Args[0],
				fmt.Sprintf("join needs a list of text, but this is %s.", value.typ),
				"Join a list of text, like: join names with \", \". Turn other values into text first.")
		}
		if err = c.checkTextArg(e, 1, s, "join needs the separator as text",
			`Write it like: join names with ", "`); err != nil {
			return exprResult{}, err
		}
		result = simple(Text)
	case "new_uuid":
		result = simple(Text)
	case "is_uuid":
		if err = c.checkTextArg(e, 0, s, "is_uuid needs the value as text",
			`Write it like: if is_uuid id then say "valid"`); err != nil {
			return exprResult{}, err
		}
		result = simple(Bool)
	case "normalize_uuid":
		if err = c.checkTextArg(e, 0, s, "normalize_uuid needs the value as text",
			`Write it like: clean = normalize_uuid value or else "not a uuid"`); err != nil {
			return exprResult{}, err
		}
		result = simple(Text)
	default:
		// Web routes and start: recognised, implemented in the
		// web phase. Their inputs are still checked so a mistake
		// inside is reported as itself, not hidden.
		for _, arg := range e.Args {
			if _, err := c.checkExpr(arg, s); err != nil {
				return exprResult{}, err
			}
		}
		if e.Module == "web" {
			return exprResult{}, c.errorAt(e.Line, e.Column,
				fmt.Sprintf("%s is recognised, but the web module is not implemented yet; it arrives in the web phase.", e.Phrase),
				"The use web line is correct. For now, remove this line or keep it ready for that phase.")
		}
		return exprResult{}, fmt.Errorf("tricks bug: unknown module phrase %q", e.Phrase)
	}

	if modulePhraseCanFail(e) {
		if err := c.enforceFailure(e, e.Phrase); err != nil {
			return exprResult{}, err
		}
	}
	return c.record(e, exprResult{typ: result, void: result.Kind == Nothing}), nil
}

// checkArg checks one phrase input, guarding the input count the
// parser already guarantees.
func (c *checker) checkArg(e *parser.ModulePhrase, index int, s *scope) (exprResult, error) {
	if index >= len(e.Args) {
		return exprResult{}, c.errorAt(e.Line, e.Column,
			fmt.Sprintf("%s is missing a value.", e.Phrase),
			"Give the phrase every value it needs; see the examples in the spec, section 4.2.")
	}
	return c.checkExpr(e.Args[index], s)
}

// checkTextArg checks one phrase input must be text. An input
// whose type is still being inferred is suggested as text.
func (c *checker) checkTextArg(e *parser.ModulePhrase, index int, s *scope, what, fix string) error {
	value, err := c.checkArg(e, index, s)
	if err != nil {
		return err
	}
	if value.typ.Kind == Unknown {
		value.slot.suggest(simple(Text))
		return nil
	}
	if value.typ.Kind != Text {
		return c.errorExpr(e.Args[index],
			fmt.Sprintf("%s, but this is %s.", what, value.typ), fix)
	}
	return nil
}

// checkNumericArg checks one phrase input must be a whole number
// or a decimal.
func (c *checker) checkNumericArg(e *parser.ModulePhrase, index int, s *scope, what, fix string) (exprResult, error) {
	value, err := c.checkArg(e, index, s)
	if err != nil {
		return exprResult{}, err
	}
	if value.typ.Kind == Unknown {
		value.slot.suggest(simple(Number))
		return value, nil
	}
	if !value.typ.isNumeric() {
		return exprResult{}, c.errorExpr(e.Args[index],
			fmt.Sprintf("%s, but this is %s.", what, value.typ), fix)
	}
	return value, nil
}
