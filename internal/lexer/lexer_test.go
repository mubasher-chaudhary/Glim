package lexer

import (
	"strings"
	"testing"
)

func TestLexHelloProgram(t *testing.T) {
	source := "name = \"Mubashir\"\nage = 16\nsay \"Hello [name], next year you will be [age + 1]\"\n"
	tokens, err := Lex("main.trx", source)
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
	tokens, err := Lex("main.trx", `say "Hello [name], age [age + 1]"`)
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
	tokens, err := Lex("main.trx", `say "a \[not interpolation]"`)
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
	tokens, err := Lex("main.trx", "pi = 3.14\nready = yes\ndone = no\n")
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
	tokens, err := Lex("main.trx", "-- a note\nage = 16 -- years\n")
	if err != nil {
		t.Fatalf("Lex: %v", err)
	}
	if tokens[0].Type != Newline || tokens[1].Literal != "age" {
		t.Errorf("tokens = %+v", tokens)
	}
}

func TestLexTabRejected(t *testing.T) {
	_, err := Lex("main.trx", "\tsay \"hi\"\n")
	if err == nil || !strings.Contains(err.Error(), "4 spaces") {
		t.Fatalf("err = %v, want tab error suggesting 4 spaces", err)
	}
}

func TestLexUnterminatedString(t *testing.T) {
	_, err := Lex("main.trx", "name = \"Ali\n")
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{"main.trx on line 1", "missing its closing quote", "Fix:"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error missing %q:\n%s", want, err)
		}
	}
}

func TestLexUnknownCharacter(t *testing.T) {
	_, err := Lex("main.trx", "say \"hi\";\n")
	if err == nil || !strings.Contains(err.Error(), "Fix:") {
		t.Fatalf("err = %v", err)
	}
}

func tokenTypes(tokens []Token) []Type {
	types := make([]Type, len(tokens))
	for i, tok := range tokens {
		types[i] = tok.Type
	}
	return types
}

func TestLexIndentDedent(t *testing.T) {
	source := "if ready\n    say \"go\"\n    if fast\n        say \"zoom\"\nelse\n    say \"wait\"\n"
	tokens, err := Lex("main.trx", source)
	if err != nil {
		t.Fatalf("Lex: %v", err)
	}
	want := []Type{If, Ident, Newline, Indent, Say, String, Newline, If, Ident, Newline,
		Indent, Say, String, Newline, Dedent, Dedent, Else, Newline, Indent, Say, String, Newline, Dedent, EOF}
	got := tokenTypes(tokens)
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("token %d: got %v, want %v (all: %v)", i, got[i], want[i], got)
		}
	}
}

func TestLexKeywordsAndSymbols(t *testing.T) {
	source := "for n in 1 to 5\n    if n mod 2 != 0 and n >= 1\n        skip\ntasks = [\"a\", \"b\"]\nsay tasks[1], tasks.length\n"
	tokens, err := Lex("main.trx", source)
	if err != nil {
		t.Fatalf("Lex: %v", err)
	}
	seen := map[Type]bool{}
	for _, tok := range tokens {
		seen[tok.Type] = true
	}
	for _, want := range []Type{For, In, To, Mod, NotEqual, And, GreaterEq, Skip, LBracket, RBracket, Comma, Dot, Indent, Dedent} {
		if !seen[want] {
			t.Errorf("missing token type %v in %v", want, tokenTypes(tokens))
		}
	}
}

func TestLexBadIndentation(t *testing.T) {
	cases := map[string]string{
		"if ready\n  say \"go\"\n":       "exactly 4 spaces",
		"if ready\n        say \"go\"\n": "indented too far",
		"    say \"go\"\n":               "first line is indented",
		"if ready\n\tsay \"go\"\n":       "tab",
		"say \"a\" == \"b\"\n":           "does not use ==",
	}
	for source, want := range cases {
		_, err := Lex("main.trx", source)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "Fix:") {
			t.Errorf("%q: err = %v, want it to mention %q and a Fix", source, err, want)
		}
	}
}

func TestLexBlankAndCommentLinesKeepBlock(t *testing.T) {
	source := "if ready\n    say \"a\"\n\n    -- still inside\n    say \"b\"\nsay \"done\"\n"
	tokens, err := Lex("main.trx", source)
	if err != nil {
		t.Fatalf("Lex: %v", err)
	}
	indents, dedents := 0, 0
	for _, tok := range tokens {
		if tok.Type == Indent {
			indents++
		}
		if tok.Type == Dedent {
			dedents++
		}
	}
	if indents != 1 || dedents != 1 {
		t.Errorf("indents=%d dedents=%d, want 1 and 1 (%v)", indents, dedents, tokenTypes(tokens))
	}
}

// Hex colours are one token: # plus exactly six hex digits.
func TestLexHexColor(t *testing.T) {
	tokens, err := Lex("main.trx", "text \"hello\" in #ff8800 bold\nbox \"Panel\" bg #171717\nbox \"Panel\" bg #AABBCC\n")
	if err != nil {
		t.Fatalf("Lex: %v", err)
	}
	var colors []Token
	for _, tok := range tokens {
		if tok.Type == Color {
			colors = append(colors, tok)
		}
	}
	if len(colors) != 3 || colors[0].Literal != "#ff8800" ||
		colors[1].Literal != "#171717" || colors[2].Literal != "#AABBCC" {
		t.Errorf("colour tokens = %+v", colors)
	}
	if colors[0].Line != 1 || colors[0].Column != 17 {
		t.Errorf("colour position = %d:%d, want 1:17", colors[0].Line, colors[0].Column)
	}
}

// A # that is not exactly six hex digits keeps a friendly
// Where/What/Fix error naming the hex shape.
func TestLexBadHexColor(t *testing.T) {
	for _, source := range []string{
		"text \"hello\" in #ff88\n",
		"text \"hello\" in #ff88000\n",
		"text \"hello\" in #gggggg\n",
		"text \"hello\" in #ff880g\n",
		"# a note\nsay \"hi\"\n",
		"say #fff\n",
	} {
		_, err := Lex("main.trx", source)
		if err == nil || !strings.Contains(err.Error(), "exactly 6 hex digits") ||
			!strings.Contains(err.Error(), "Fix:") {
			t.Errorf("%q: err = %v, want hex colour error with a Fix", source, err)
		}
	}
}
