package lexer

import "testing"

func TestLexPhase4Keywords(t *testing.T) {
	source := "use files\n" +
		"to divide a decimal, b decimal returns decimal\n" +
		"    if b = 0 then fail \"zero\"\n" +
		"    give a / b\n" +
		"try\n" +
		"    name = ask \"Name? \"\n" +
		"catch problem\n" +
		"    say problem\n" +
		"expect yes\n"
	tokens, err := Lex("main.glim", source)
	if err != nil {
		t.Fatalf("Lex: %v", err)
	}
	seen := map[Type]bool{}
	for _, tok := range tokens {
		seen[tok.Type] = true
	}
	for _, want := range []Type{Use, To, Returns, Fail, Give, Try, Catch, Ask, Expect} {
		if !seen[want] {
			t.Errorf("missing token type %v in %v", want, tokenTypes(tokens))
		}
	}
	// a, decimal and has stay ordinary names so they can be task
	// inputs and type words recognised by position.
	for _, tok := range tokens {
		if tok.Literal == "a" && tok.Type != Ident {
			t.Errorf("a lexed as %v, want Ident", tok.Type)
		}
		if tok.Literal == "decimal" && tok.Type != Ident {
			t.Errorf("decimal lexed as %v, want Ident", tok.Type)
		}
	}
}
