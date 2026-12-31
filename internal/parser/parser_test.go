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
