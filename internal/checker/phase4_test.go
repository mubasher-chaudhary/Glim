package checker

import (
	"strings"
	"testing"

	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

func checkInfo(t *testing.T, source string) *Info {
	t.Helper()
	program, err := parser.Parse("main.trx", source)
	if err != nil {
		t.Fatalf("Parse: %v\nsource:\n%s", err, source)
	}
	info, err := CheckWithLibs("main.trx", source, program, testLibs(source))
	if err != nil {
		t.Fatalf("Check: %v\nsource:\n%s", err, source)
	}
	return info
}

func checkErr(t *testing.T, source string, wants ...string) {
	t.Helper()
	err := check(t, source)
	if err == nil {
		t.Fatalf("expected error, got none\nsource:\n%s", source)
	}
	for _, want := range wants {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error should mention %q:\n%s\nsource:\n%s", want, err, source)
		}
	}
	if !strings.Contains(err.Error(), "Fix:") {
		t.Errorf("error has no Fix:\n%s", err)
	}
}

func TestCheckTasksAndInference(t *testing.T) {
	source := "to greet name\n" +
		"    say \"Hello, [name]\"\n" +
		"\n" +
		"to total_of first number, second number returns number\n" +
		"    give first + second\n" +
		"\n" +
		"to double value\n" +
		"    give value * 2\n" +
		"\n" +
		"greet \"Zain\"\n" +
		"total = total_of 10, 25\n" +
		"say double total\n"
	info := checkInfo(t, source)
	if got := info.Tasks["greet"].Inputs[0].Type.String(); got != "text" {
		t.Errorf("greet input inferred as %s, want text", got)
	}
	if info.Tasks["greet"].ReturnType != nil {
		t.Errorf("greet should give nothing, got %v", info.Tasks["greet"].ReturnType)
	}
	if got := info.Tasks["double"].Inputs[0].Type.String(); got != "number" {
		t.Errorf("double input inferred as %s, want number", got)
	}
	if got := info.Tasks["double"].ReturnType.String(); got != "number" {
		t.Errorf("double return inferred as %s, want number", got)
	}
	if got := info.Tasks["total_of"].Signature(); got != "total_of first number, second number returns number" {
		t.Errorf("signature = %q", got)
	}
}

func TestCheckTaskCallErrors(t *testing.T) {
	defs := "to total_of first number, second number returns number\n" +
		"    give first + second\n\n"
	checkErr(t, defs+"total = total_of 10\nsay total\n",
		"takes 2 input(s) but 1 were given", "total_of first, second")
	checkErr(t, defs+"total = total_of 10, \"25\"\nsay total\n",
		"input second", "is number, but this value is text", "number from value")
	checkErr(t, defs+"total = total_of 10, 25, 30\nsay total\n",
		"takes 2 input(s) but 3 were given")
	checkErr(t, defs+"total = totl_of 10, 25\nsay total\n",
		"don't know a task", "Did you mean \"total_of\"?")
	checkErr(t, "to greet name\n    say name\n\nsay greet \"Zain\"\n",
		"does not give a value")
	checkErr(t, "to pick flag\n    if flag\n        give 1\n\nsay pick yes\n",
		"gives a value on only some paths")
	checkErr(t, "to pick flag\n    if flag\n        give 1\n    else\n        give \"one\"\n\nsay pick yes\n",
		"gives one type")
	checkErr(t, "give 5\n", "give only works inside a task")
	checkErr(t, "to greet name\n    say name\n\ngreet = \"x\"\nsay greet\n",
		"already the name of a task")
}

func TestCheckGroupsAndMethods(t *testing.T) {
	source := "a User has\n" +
		"    Id number\n" +
		"    Name text\n" +
		"    Email text\n" +
		"    IsAdmin = no\n" +
		"\n" +
		"to User.describe\n" +
		"    give \"[Name] ([Email])\"\n" +
		"\n" +
		"to User.rename new_name text\n" +
		"    Name = new_name\n" +
		"\n" +
		"ali = User Id 1, Name \"Ali\", Email \"ali@example.com\"\n" +
		"say ali.Name\n" +
		"say ali.describe\n" +
		"ali.Email = \"ali.new@example.com\"\n" +
		"ali.rename \"Zain\"\n" +
		"users = [ali]\n" +
		"for user in users\n" +
		"    say user.Name\n" +
		"empty_users = [] of User\n" +
		"say empty_users.length\n"
	info := checkInfo(t, source)
	group := info.Groups["User"]
	if len(group.Fields) != 4 || group.Fields[3].Type.String() != "yes/no" || !group.Fields[3].HasDefault {
		t.Fatalf("User fields = %+v", group.Fields)
	}
	if got := info.Methods["User"]["describe"].ReturnType.String(); got != "text" {
		t.Errorf("describe returns %s, want text", got)
	}
}

func TestCheckGroupErrors(t *testing.T) {
	defs := "a User has\n    Id number\n    Name text\n    IsAdmin = no\n\n"
	checkErr(t, defs+"ali = User Id 1\nsay ali\n",
		"missing Name text", "no default")
	checkErr(t, defs+"ali = User Id 1, Name \"Ali\", Emai \"a@b.c\"\nsay ali\n",
		"no field or method called \"Emai\"")
	checkErr(t, defs+"ali = User Id \"1\", Name \"Ali\"\nsay ali\n",
		"field Id of User is number, but this value is text")
	checkErr(t, defs+"ali = User Id 1, Id 2, Name \"Ali\"\nsay ali\n",
		"given twice")
	checkErr(t, defs+"ali = User Id 1, Name \"Ali\"\nsay ali.Nme\n",
		"Did you mean \"Name\"?")
	checkErr(t, defs+"ali = User Id 1, Name \"Ali\"\nali.Id = \"2\"\nsay ali\n",
		"field Id is number, but this value is text")
	checkErr(t, defs+"ali = Usr Id 1, Name \"Ali\"\nsay ali\n",
		"don't know a group", "Did you mean the group \"User\"?")
	checkErr(t, "a Node has\n    Next Node\n\nsay \"x\"\n",
		"holds itself")
	checkErr(t, "a User has\n    name text\n\nsay \"x\"\n",
		"Field names start with a capital")
	checkErr(t, "to Usr.describe\n    give \"x\"\n\nsay \"y\"\n",
		"no such group")
}

func TestCheckFailuresMustBeHandled(t *testing.T) {
	defs := "to divide a decimal, b decimal\n" +
		"    if b = 0 then fail \"Cannot divide by zero\"\n" +
		"    give a / b\n\n"
	// Handled three ways: try, or else, and inside a task.
	checkInfo(t, defs+
		"try\n    answer = divide 10.0, 2.0\n    say answer\ncatch problem\n    say problem\n"+
		"safe = divide 10.0, 0.0 or else 0.0\nsay safe\n"+
		"to half value decimal\n    give divide value, 2.0\n\n"+
		"result = half 10.0 or else 0.0\nsay result\n")
	// Unhandled at the top level is a write error with a fix.
	checkErr(t, defs+"answer = divide 10.0, 2.0\nsay answer\n",
		"can fail, and nothing here handles", "try", "or else")
	checkErr(t, "age = number from \"42\"\nsay age\n",
		"number from text can fail")
	checkInfo(t, "age = number from \"42\" or else 0\nsay age\n")
	checkErr(t, "fail \"boom\"\n", "not handled anywhere")
	checkInfo(t, "try\n    fail \"boom\"\ncatch problem\n    say problem\n")
	// A failure in the fallback is not protected by the or else.
	checkErr(t, defs+"safe = divide 10.0, 2.0 or else divide 1.0, 0.0\nsay safe\n",
		"can fail")
	// or else on something that cannot fail is reported.
	checkErr(t, "name = \"Ali\"\nlabel = name or else \"unknown\"\nsay label\n",
		"cannot fail")
	// A missing map key can use or else.
	checkInfo(t, "capitals = [\"Pakistan\" = \"Islamabad\"]\ncity = capitals[\"France\"] or else \"unknown\"\nsay city\n")
}

func TestCheckConversionsAskExpect(t *testing.T) {
	source := "user_name = ask \"What is your name? \"\n" +
		"age = number from ask \"Age? \" or else 0\n" +
		"price = decimal from age\n" +
		"label = text from age\n" +
		"whole = number from price\n" +
		"expect age >= 0\n" +
		"say \"[user_name] [price] [label] [whole]\"\n"
	checkInfo(t, source)
	checkErr(t, "x = number from yes\nsay x\n", "cannot convert yes/no")
	checkErr(t, "x = ask 42\nsay x\n", "prompt must be text")
	checkErr(t, "expect 42\n", "expect needs a yes or no")
	// ask does not fail, so it needs no handling.
	checkInfo(t, "name = ask \"Name? \"\nsay name\n")
}

func TestCheckUseModules(t *testing.T) {
	checkInfo(t, "use files\nuse json\nsay \"hi\"\n")
	checkErr(t, "use file\nsay \"hi\"\n",
		"don't know a module", "Did you mean use files?", "files, json, http, time, math, env, text, uuid, go")
	checkErr(t, "say \"hi\"\nuse files\n", "must come at the top")
	checkErr(t, "use files\nuse files\nsay \"hi\"\n", "written twice")
	checkErr(t, "content = read file \"config.txt\" or else \"\"\nsay content\n",
		"needs the files module", "Add use files")
	checkErr(t, "page = fetch \"https://example.com\"\nsay page\n",
		"needs the http module", "Add use http")
	checkErr(t, "get \"/\"\n    give \"hi\"\n",
		"needs the web library", "Add use web", "tiki install web")
	// With the use line, the phrase works (modules_test.go covers
	// every phrase). Web routes need their start line (phase5_test.go
	// covers them); use go is still not implemented.
	checkInfo(t, "use files\ncontent = read file \"config.txt\" or else \"\"\nsay content\n")
	checkInfo(t, "use web\nget \"/\"\n    give \"hi\"\nstart 8080\n")
	checkErr(t, "use web\nget \"/\"\n    give \"hi\"\n", "no start line")
	checkErr(t, "use go \"database/sql\"\nsay \"hi\"\n", "not implemented yet")
	checkErr(t, "use go\nsay \"hi\"\n", "needs the Go package path")
}

func TestCheckGlobalsAndRecursion(t *testing.T) {
	source := "to bump\n" +
		"    add 1 to count\n" +
		"\n" +
		"to fact n number returns number\n" +
		"    if n <= 1 then give 1\n" +
		"    give n * fact n - 1\n" +
		"\n" +
		"count = 0\n" +
		"bump\n" +
		"bump\n" +
		"say count\n" +
		"say fact 5\n"
	info := checkInfo(t, source)
	if !info.HoistedGlobals["count"] {
		t.Errorf("count should be hoisted for bump: %v", info.HoistedGlobals)
	}
	// Main still declares before use.
	checkErr(t, "say count\ncount = 0\nsay count\n", "don't know a variable")
}
