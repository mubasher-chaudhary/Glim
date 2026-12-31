package parser

import (
	"strings"
	"testing"
)

func TestParseHelloProgram(t *testing.T) {
	source := "name = \"Mubashir\"\nage = 16\nsay \"Hello [name], next year you will be [age + 1]\"\n"
	program, err := Parse("main.glim", source)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(program.Statements) != 3 {
		t.Fatalf("got %d statements, want 3", len(program.Statements))
	}
	assign, ok := program.Statements[0].(*AssignStatement)
	if !ok || assign.Name != "name" {
		t.Fatalf("first statement = %#v", program.Statements[0])
	}
	say, ok := program.Statements[2].(*SayStatement)
	if !ok {
		t.Fatalf("third statement = %#v", program.Statements[2])
	}
	text, ok := say.Value.(*StringLiteral)
	if !ok || len(text.Parts) != 4 {
		t.Fatalf("say value = %#v", say.Value)
	}
	sum, ok := text.Parts[3].Value.(*Binary)
	if !ok || sum.Op != "+" {
		t.Fatalf("interpolated expression = %#v", text.Parts[3].Value)
	}
}

func TestParsePrecedence(t *testing.T) {
	program, err := Parse("main.glim", "say 2 + 3 * 4\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	say := program.Statements[0].(*SayStatement)
	sum := say.Value.(*Binary)
	if sum.Op != "+" {
		t.Fatalf("top op = %q, want + (multiplication binds tighter)", sum.Op)
	}
	product, ok := sum.Right.(*Binary)
	if !ok || product.Op != "*" {
		t.Fatalf("right side = %#v, want 3 * 4", sum.Right)
	}
}

func TestParseParenthesesAndUnary(t *testing.T) {
	program, err := Parse("main.glim", "say -(2 + 3)\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	say := program.Statements[0].(*SayStatement)
	unary, ok := say.Value.(*Unary)
	if !ok {
		t.Fatalf("value = %#v, want unary", say.Value)
	}
	if _, ok := unary.Value.(*Binary); !ok {
		t.Fatalf("unary value = %#v, want grouped sum", unary.Value)
	}
}

func TestParseBlankLinesAndComments(t *testing.T) {
	program, err := Parse("main.glim", "\n-- note\n\nsay \"hi\" -- trailing\n\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(program.Statements) != 1 {
		t.Fatalf("got %d statements, want 1", len(program.Statements))
	}
}

func TestParseErrorsAreFriendly(t *testing.T) {
	cases := map[string]string{
		"say\n":             "missing a value",
		"age 16\n":          "expected =",
		"say 1 2\n":         "own line",
		"say (2 + 3\n":      "missing its closing )",
		"123\n":             "don't understand",
		"say \"[age +]\"\n": "missing a value",
	}
	for source, want := range cases {
		_, err := Parse("main.glim", source)
		if err == nil {
			t.Errorf("%q: expected error", source)
			continue
		}
		if !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "Fix:") {
			t.Errorf("%q: error = %v, want it to mention %q and a Fix", source, err, want)
		}
	}
}

func TestParseDecisionsAndLoops(t *testing.T) {
	source := "score = 80\n" +
		"if score >= 90\n    say \"A\"\nelse if score >= 75\n    say \"B\"\nelse\n    say \"C\"\n" +
		"if score = 0 then say \"zero\"\n" +
		"repeat 3\n    say \"hi\"\n" +
		"for n in 1 to 5\n    say n\n" +
		"while score < 100\n    add 1 to score\n"
	program, err := Parse("main.glim", source)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(program.Statements) != 6 {
		t.Fatalf("got %d statements, want 6", len(program.Statements))
	}
	ifStmt, ok := program.Statements[1].(*IfStatement)
	if !ok || len(ifStmt.Branches) != 2 || len(ifStmt.Else) != 1 {
		t.Fatalf("if statement = %#v", program.Statements[1])
	}
	oneLine, ok := program.Statements[2].(*IfStatement)
	if !ok || len(oneLine.Branches) != 1 || oneLine.Else != nil {
		t.Fatalf("one-line if = %#v", program.Statements[2])
	}
	if _, ok := program.Statements[3].(*RepeatStatement); !ok {
		t.Fatalf("repeat = %#v", program.Statements[3])
	}
	forRange, ok := program.Statements[4].(*ForRangeStatement)
	if !ok || forRange.Name != "n" {
		t.Fatalf("for range = %#v", program.Statements[4])
	}
	while, ok := program.Statements[5].(*WhileStatement)
	if !ok {
		t.Fatalf("while = %#v", program.Statements[5])
	}
	if _, ok := while.Body[0].(*AddStatement); !ok {
		t.Fatalf("while body = %#v", while.Body[0])
	}
}

func TestParseCheckAndCollections(t *testing.T) {
	source := "role = \"admin\"\n" +
		"check role\n    when \"admin\" then say \"Full\"\n    when \"editor\"\n        say \"Edit\"\n    else say \"Unknown\"\n" +
		"tasks = [\"Buy milk\", \"Write docs\"]\n" +
		"capitals = [\"Pakistan\" = \"Islamabad\", \"Japan\" = \"Tokyo\"]\n" +
		"capitals[\"France\"] = \"Paris\"\n" +
		"empty_list = [] of text\n" +
		"keep max_users = 100\n" +
		"price as decimal = 19.99\n" +
		"for country, city in capitals\n    say city\n" +
		"for task in tasks\n    if task is not empty and tasks contains task\n        say tasks[1]\n        say tasks.length\n"
	program, err := Parse("main.glim", source)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	check, ok := program.Statements[1].(*CheckStatement)
	if !ok || len(check.Cases) != 2 || len(check.Else) != 1 {
		t.Fatalf("check = %#v", program.Statements[1])
	}
	tasks := program.Statements[2].(*AssignStatement)
	if _, ok := tasks.Value.(*ListLiteral); !ok {
		t.Fatalf("tasks value = %#v", tasks.Value)
	}
	capitals := program.Statements[3].(*AssignStatement)
	if m, ok := capitals.Value.(*MapLiteral); !ok || len(m.Pairs) != 2 {
		t.Fatalf("capitals value = %#v", capitals.Value)
	}
	if _, ok := program.Statements[4].(*IndexAssignStatement); !ok {
		t.Fatalf("index assign = %#v", program.Statements[4])
	}
	empty := program.Statements[5].(*AssignStatement)
	if l, ok := empty.Value.(*ListLiteral); !ok || l.ElemType != "text" {
		t.Fatalf("empty list = %#v", empty.Value)
	}
	keep := program.Statements[6].(*AssignStatement)
	if !keep.Keep {
		t.Fatalf("keep = %#v", keep)
	}
	price := program.Statements[7].(*AssignStatement)
	if price.TypeName != "decimal" {
		t.Fatalf("price = %#v", price)
	}
	forEach := program.Statements[8].(*ForEachStatement)
	if forEach.Name != "country" || forEach.SecondName != "city" {
		t.Fatalf("for each = %#v", forEach)
	}
}

func TestParseLogicPrecedence(t *testing.T) {
	program, err := Parse("main.glim", "ready = yes\nage = 20\nsay not ready or age >= 18 and age mod 2 = 0\n")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	say := program.Statements[2].(*SayStatement)
	or, ok := say.Value.(*Binary)
	if !ok || or.Op != "or" {
		t.Fatalf("top = %#v, want or", say.Value)
	}
	and, ok := or.Right.(*Binary)
	if !ok || and.Op != "and" {
		t.Fatalf("right = %#v, want and", or.Right)
	}
}

func TestParseBlockErrorsAreFriendly(t *testing.T) {
	cases := map[string]string{
		"if ready\nsay \"go\"\n":      "indented block",
		"else\n    say \"x\"\n":       "does not have an if",
		"for n 1 to 5\n    say n\n":   "word in",
		"tasks = [\"a\"\n":            "closing ]",
		"check role\n    say \"x\"\n": "when or else",
		"add 5 count\n":               "word to",
	}
	for source, want := range cases {
		_, err := Parse("main.glim", source)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "Fix:") {
			t.Errorf("%q: err = %v, want it to mention %q and a Fix", source, err, want)
		}
	}
}
