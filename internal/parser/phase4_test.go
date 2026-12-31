package parser

import (
	"strings"
	"testing"
)

func parseOK(t *testing.T, source string) *Program {
	t.Helper()
	program, err := Parse("main.glim", source)
	if err != nil {
		t.Fatalf("Parse: %v\nsource:\n%s", err, source)
	}
	return program
}

func TestParseTaskDefinitionsAndCalls(t *testing.T) {
	source := "to greet name\n" +
		"    say \"Hello, [name]\"\n" +
		"\n" +
		"greet \"Zain\"\n" +
		"\n" +
		"to total_of first number, second number returns number\n" +
		"    give first + second\n" +
		"\n" +
		"total = total_of 10, 25\n" +
		"say total\n"
	program := parseOK(t, source)
	if len(program.Statements) != 5 {
		t.Fatalf("got %d statements, want 5: %#v", len(program.Statements), program.Statements)
	}
	greet, ok := program.Statements[0].(*TaskDecl)
	if !ok || greet.Name != "greet" || len(greet.Inputs) != 1 || greet.Inputs[0].Name != "name" || greet.Inputs[0].Type != nil {
		t.Fatalf("greet decl = %#v", program.Statements[0])
	}
	callStmt, ok := program.Statements[1].(*ExprStatement)
	if !ok {
		t.Fatalf("call statement = %#v", program.Statements[1])
	}
	call, ok := callStmt.Value.(*Call)
	if !ok || call.Name != "greet" || len(call.Args) != 1 {
		t.Fatalf("call = %#v", callStmt.Value)
	}
	totalOf, ok := program.Statements[2].(*TaskDecl)
	if !ok || len(totalOf.Inputs) != 2 ||
		totalOf.Inputs[0].Type == nil || totalOf.Inputs[0].Type.Name != "number" ||
		totalOf.ReturnType == nil || totalOf.ReturnType.Name != "number" {
		t.Fatalf("total_of decl = %#v", program.Statements[2])
	}
	if _, ok := totalOf.Body[0].(*GiveStatement); !ok {
		t.Fatalf("total_of body = %#v", totalOf.Body)
	}
	assign := program.Statements[3].(*AssignStatement)
	exprCall, ok := assign.Value.(*Call)
	if !ok || exprCall.Name != "total_of" || len(exprCall.Args) != 2 {
		t.Fatalf("total value = %#v, want call with 2 inputs", assign.Value)
	}
}

func TestParseTaskCallBeforeDefinitionAndNoInputs(t *testing.T) {
	source := "say motto\n" +
		"cheer\n" +
		"to motto returns text\n" +
		"    give \"keep going\"\n" +
		"to cheer\n" +
		"    say \"yay\"\n"
	program := parseOK(t, source)
	say := program.Statements[0].(*SayStatement)
	if call, ok := say.Value.(*Call); !ok || call.Name != "motto" || len(call.Args) != 0 {
		t.Fatalf("say value = %#v, want no-input call to motto", say.Value)
	}
	stmt := program.Statements[1].(*ExprStatement)
	if call, ok := stmt.Value.(*Call); !ok || call.Name != "cheer" {
		t.Fatalf("cheer statement = %#v", stmt.Value)
	}
}

func TestParseCallAmbiguityKeepsPhase3Meanings(t *testing.T) {
	// Subtraction and indexing still win over call inputs, and a
	// name followed by a plain number keeps the missing-= error.
	source := "age = 16\n" +
		"tasks = [\"a\", \"b\"]\n" +
		"say age - 1\n" +
		"say tasks[1]\n" +
		"say tasks.length - 1\n"
	parseOK(t, source)
	if _, err := Parse("main.glim", "age 16\n"); err == nil ||
		!strings.Contains(err.Error(), "expected =") {
		t.Fatalf("age 16: err = %v, want missing-= error", err)
	}
	// An unknown name followed by text parses as a call so the
	// checker can suggest the closest task name.
	program := parseOK(t, "gret \"Zain\"\n")
	stmt := program.Statements[0].(*ExprStatement)
	if call, ok := stmt.Value.(*Call); !ok || call.Name != "gret" {
		t.Fatalf("unknown call = %#v", stmt.Value)
	}
}

func TestParseGroupMethodAndFields(t *testing.T) {
	source := "a User has\n" +
		"    Id number\n" +
		"    Name text\n" +
		"    Email text\n" +
		"    IsAdmin = no\n" +
		"\n" +
		"ali = User Id 1, Name \"Ali\", Email \"ali@example.com\"\n" +
		"say ali.Name\n" +
		"ali.Email = \"ali.new@example.com\"\n" +
		"\n" +
		"to User.describe\n" +
		"    give \"[Name] ([Email])\"\n" +
		"\n" +
		"to User.rename new_name text\n" +
		"    Name = new_name\n" +
		"\n" +
		"say ali.describe\n" +
		"ali.rename \"Zain\"\n"
	program := parseOK(t, source)
	group, ok := program.Statements[0].(*GroupDecl)
	if !ok || group.Name != "User" || len(group.Fields) != 4 {
		t.Fatalf("group = %#v", program.Statements[0])
	}
	if group.Fields[0].Type == nil || group.Fields[0].Type.Name != "number" {
		t.Fatalf("Id field = %#v", group.Fields[0])
	}
	if group.Fields[3].Name != "IsAdmin" || group.Fields[3].Default == nil || group.Fields[3].Type != nil {
		t.Fatalf("IsAdmin field = %#v", group.Fields[3])
	}
	assign := program.Statements[1].(*AssignStatement)
	construct, ok := assign.Value.(*GroupConstruct)
	if !ok || construct.Group != "User" || len(construct.Fields) != 3 || construct.Fields[1].Name != "Name" {
		t.Fatalf("construction = %#v", assign.Value)
	}
	say := program.Statements[2].(*SayStatement)
	if prop, ok := say.Value.(*Property); !ok || prop.Name != "Name" {
		t.Fatalf("field access = %#v", say.Value)
	}
	if _, ok := program.Statements[3].(*FieldAssignStatement); !ok {
		t.Fatalf("field assign = %#v", program.Statements[3])
	}
	method, ok := program.Statements[4].(*TaskDecl)
	if !ok || method.Group != "User" || method.Name != "describe" {
		t.Fatalf("method decl = %#v", program.Statements[4])
	}
	sayDescribe := program.Statements[6].(*SayStatement)
	if prop, ok := sayDescribe.Value.(*Property); !ok || prop.Name != "describe" {
		t.Fatalf("no-input method = %#v, want Property for checker to resolve", sayDescribe.Value)
	}
	renameStmt := program.Statements[7].(*ExprStatement)
	if call, ok := renameStmt.Value.(*MethodCall); !ok || call.Name != "rename" || len(call.Args) != 1 {
		t.Fatalf("method call = %#v", renameStmt.Value)
	}
}

func TestParseFailTryCatchOrElse(t *testing.T) {
	source := "to divide a decimal, b decimal\n" +
		"    if b = 0 then fail \"Cannot divide by zero\"\n" +
		"    give a / b\n" +
		"\n" +
		"try\n" +
		"    answer = divide 10.0, 0.0\n" +
		"    say answer\n" +
		"catch problem\n" +
		"    say \"Could not divide: [problem]\"\n" +
		"\n" +
		"safe = divide 10.0, 2.0 or else 0.0\n" +
		"say safe\n"
	program := parseOK(t, source)
	divide := program.Statements[0].(*TaskDecl)
	if len(divide.Inputs) != 2 || divide.Inputs[0].Name != "a" {
		t.Fatalf("divide inputs = %#v (a must stay a usable input name)", divide.Inputs)
	}
	ifStmt := divide.Body[0].(*IfStatement)
	if _, ok := ifStmt.Branches[0].Body[0].(*FailStatement); !ok {
		t.Fatalf("one-line fail = %#v", ifStmt.Branches[0].Body[0])
	}
	tryStmt, ok := program.Statements[1].(*TryStatement)
	if !ok || tryStmt.CatchName != "problem" || len(tryStmt.Body) != 2 || len(tryStmt.Catch) != 1 {
		t.Fatalf("try = %#v", program.Statements[1])
	}
	assign := program.Statements[2].(*AssignStatement)
	orElse, ok := assign.Value.(*OrElse)
	if !ok {
		t.Fatalf("safe value = %#v, want or else", assign.Value)
	}
	if call, ok := orElse.Value.(*Call); !ok || call.Name != "divide" || len(call.Args) != 2 {
		t.Fatalf("or else value = %#v, want the whole divide call", orElse.Value)
	}
}

func TestParseUseAskConversionsExpect(t *testing.T) {
	source := "use files\n" +
		"use go \"database/sql\"\n" +
		"user_name = ask \"What is your name? \"\n" +
		"age = number from ask \"Age? \" or else 0\n" +
		"price = decimal from age\n" +
		"label = text from age\n" +
		"expect age >= 0\n" +
		"say \"[user_name] [price] [label]\"\n"
	program := parseOK(t, source)
	use := program.Statements[0].(*UseStatement)
	if use.Module != "files" || use.Path != "" {
		t.Fatalf("use = %#v", use)
	}
	useGo := program.Statements[1].(*UseStatement)
	if useGo.Module != "go" || useGo.Path != "database/sql" {
		t.Fatalf("use go = %#v", useGo)
	}
	askAssign := program.Statements[2].(*AssignStatement)
	if _, ok := askAssign.Value.(*Ask); !ok {
		t.Fatalf("ask value = %#v", askAssign.Value)
	}
	ageAssign := program.Statements[3].(*AssignStatement)
	orElse, ok := ageAssign.Value.(*OrElse)
	if !ok {
		t.Fatalf("age value = %#v, want or else around the conversion", ageAssign.Value)
	}
	conversion, ok := orElse.Value.(*Conversion)
	if !ok || conversion.To != "number" {
		t.Fatalf("conversion = %#v", orElse.Value)
	}
	if _, ok := conversion.Value.(*Ask); !ok {
		t.Fatalf("conversion operand = %#v, want ask", conversion.Value)
	}
	if _, ok := program.Statements[6].(*ExpectStatement); !ok {
		t.Fatalf("expect = %#v", program.Statements[6])
	}
}

func TestParseModulePhrases(t *testing.T) {
	source := "content = read file \"config.txt\" or else \"\"\n" +
		"say content\n" +
		"write \"hello\" to file \"notes.txt\"\n" +
		"page = fetch \"https://example.com\"\n" +
		"say page\n" +
		"shout = uppercase of content\n" +
		"say shout\n" +
		"get \"/\"\n" +
		"    give \"Hello\"\n" +
		"start 8080\n"
	program := parseOK(t, source)
	assign := program.Statements[0].(*AssignStatement)
	orElse := assign.Value.(*OrElse)
	phrase, ok := orElse.Value.(*ModulePhrase)
	if !ok || phrase.Module != "files" || phrase.Phrase != "read file" {
		t.Fatalf("read file phrase = %#v", orElse.Value)
	}
	writeStmt := program.Statements[2].(*ExprStatement)
	if phrase, ok := writeStmt.Value.(*ModulePhrase); !ok || phrase.Phrase != "write to file" || len(phrase.Args) != 2 {
		t.Fatalf("write phrase = %#v", writeStmt.Value)
	}
	route, ok := program.Statements[7].(*RouteStatement)
	if !ok || route.Method != "get" || route.Path != "/" || len(route.Body) != 1 {
		t.Fatalf("route = %#v", program.Statements[7])
	}
	if _, ok := program.Statements[8].(*StartStatement); !ok {
		t.Fatalf("start = %#v", program.Statements[8])
	}
}

func TestParsePhase4ErrorsAreFriendly(t *testing.T) {
	cases := map[string]string{
		"to\n    say \"hi\"\n":                 "task name",
		"to greet name,\n    say name\n":       "another input name",
		"a User has\nsay \"hi\"\n":             "fields indented",
		"try\n    say \"hi\"\nsay \"done\"\n":  "no catch",
		"catch problem\n    say problem\n":     "does not have a try",
		"use\n":                                "module name",
		"fail\n":                               "needs a message",
		"x = ask\nsay x\n":                     "needs a prompt",
		"x = number from\nsay x\n":             "needs a value to convert",
		"ali = User Id\nsay ali\n":             "needs a value after it",
		"to add value number\n    say value\n": "task name",
		"a user has\n    Name text\n":          "indented block",
	}
	for source, want := range cases {
		_, err := Parse("main.glim", source)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "Fix:") {
			t.Errorf("%q: err = %v, want it to mention %q and a Fix", source, err, want)
		}
	}
}
