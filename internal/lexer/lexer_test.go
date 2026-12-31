package lexer

import (
	"strings"
	"testing"
)

func TestLexHelloProgram(t *testing.T) {
	source := "name = \"Mubashir\"\nage = 16\nsay \"Hello [name], next year you will be [age + 1]\"\n"
	tokens, err := Lex("main.glim", source)
	if err != nil {
		t.Fatalf("Lex: %v", err)
	}
	want := []Type{Ident, Assign, String, Newline, Ident, Assign, Int, Newline, Say, String, Newline, EOF}
	if len(tokens) != len(want) {
		t.Fatalf("got %d tokens %v, want %d", len(tokens), tokens, len(want))
	}
	for i, typ := range want {
		if tokens[i].Type != typ {
			t.Errorf("token %d: got %v (%q), want %v", i, tokens[i].Type, tokens[i].Literal, typ)
		}
	}
	if tokens[0].Line != 1 || tokens[0].Column != 1 {
		t.Errorf("first token position = %d:%d, want 1:1", tokens[0].Line, tokens[0].Column)
	}
	if tokens[4].Line != 2 {
		t.Errorf("age token line = %d, want 2", tokens[4].Line)
	}
}

func TestLexInterpolationParts(t *testing.T) {
	tokens, err := Lex("main.glim", `say "Hello [name], age [age + 1]"`)
	if err != nil {
		t.Fatalf("Lex: %v", err)
	}
	str := tokens[1]
	if len(str.Parts) != 4 {
		t.Fatalf("got %d parts %+v, want 4", len(str.Parts), str.Parts)
	}
	if str.Parts[0].Text != "Hello " || str.Parts[2].Text != ", age " {
		t.Errorf("text parts = %q, %q", str.Parts[0].Text, str.Parts[2].Text)
	}
	inner := str.Parts[3].Tokens
	if len(inner) != 4 || inner[0].Literal != "age" || inner[1].Type != Plus || inner[2].Literal != "1" {
		t.Errorf("interpolated tokens = %+v", inner)
	}
	// Positions inside interpolation point into the original line.
	if inner[0].Column <= 1 {
		t.Errorf("interpolated age column = %d, want > 1", inner[0].Column)
	}
}

func TestLexEscapedBracket(t *testing.T) {
	tokens, err := Lex("main.glim", `say "a \[not interpolation]"`)
	if err != nil {
		t.Fatalf("Lex: %v", err)
	}
	if got := tokens[1].Literal; got != "a [not interpolation]" {
		t.Errorf("literal = %q", got)
	}
	if len(tokens[1].Parts) != 1 {
		t.Errorf("parts = %+v, want one text part", tokens[1].Parts)
	}
}

func TestLexNumbersAndBooleans(t *testing.T) {
	tokens, err := Lex("main.glim", "pi = 3.14\nready = yes\ndone = no\n")
	if err != nil {
		t.Fatalf("Lex: %v", err)
	}
	if tokens[2].Type != Decimal || tokens[2].Literal != "3.14" {
		t.Errorf("decimal token = %+v", tokens[2])
	}
	if tokens[6].Type != Yes || tokens[10].Type != No {
		t.Errorf("boolean tokens = %+v %+v", tokens[6], tokens[10])
	}
}

func TestLexComment(t *testing.T) {
	tokens, err := Lex("main.glim", "-- a note\nage = 16 -- years\n")
	if err != nil {
		t.Fatalf("Lex: %v", err)
	}
	if tokens[0].Type != Newline || tokens[1].Literal != "age" {
		t.Errorf("tokens = %+v", tokens)
	}
}

func TestLexTabRejected(t *testing.T) {
	_, err := Lex("main.glim", "\tsay \"hi\"\n")
	if err == nil || !strings.Contains(err.Error(), "4 spaces") {
		t.Fatalf("err = %v, want tab error suggesting 4 spaces", err)
	}
}

func TestLexUnterminatedString(t *testing.T) {
	_, err := Lex("main.glim", "name = \"Ali\n")
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{"main.glim on line 1", "missing its closing quote", "Fix:"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error missing %q:\n%s", want, err)
		}
	}
}

func TestLexUnknownCharacter(t *testing.T) {
	_, err := Lex("main.glim", "say \"hi\";\n")
	if err == nil || !strings.Contains(err.Error(), "Fix:") {
		t.Fatalf("err = %v", err)
	}
}
