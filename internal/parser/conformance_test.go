package parser

import (
	"strings"
	"testing"
)

// Conformance tests for the strictness phase: every case here is a
// rule stated in docs/grammar.md. Invalid programs must be rejected
// with a plain-words error and a Fix; valid ones must keep parsing
// with the documented reading.

func TestConformanceInvalidSyntax(t *testing.T) {
	cases := map[string]string{
		// Comparisons do not chain (grammar section 4).
		"if 1 < 2 < 3\n    say \"x\"\n":                            "cannot be chained",
		"x = 1\ny = 1\nz = 1\nif x = y = z\n    say \"x\"\n":       "cannot be chained",
		"a = yes\nb = yes\nc = yes\nif a = b = c\n    say \"x\"\n": "cannot be chained",
		"if 1 < 2 = yes\n    say \"x\"\n":                          "cannot be chained",
		"xs = [1]\nif xs contains 1 = yes\n    say \"x\"\n":        "cannot be chained",
		// English-like forms have exact shapes (grammar section 6).
		"balance = 100\nadd 5 to balance and history\n": "own line",
		"xs = [1]\nadd 2 to xs[1]\n":                    "own line",
		"if yes then say \"a\" else say \"b\"\n":        "own line",
		// Keywords cannot be names, and are lower-case only.
		"add = 5\n":                "built-in word",
		"remove = 5\n":             "built-in word",
		"Say \"hi\"\n":             "small letters",
		"If yes\n    say \"hi\"\n": "small letters",
		// Interpolation must hold one value.
		"say \"empty [] here\"\n": "brackets in the text are empty",
		// No power operator, no ==, no semicolons.
		"say 2 to the power of 8\n": "own line",
		"x = 5; say x\n":            "don't understand the character",
		// Lists and maps do not mix in one literal.
		"m = [\"a\" = 1, \"b\"]\nsay m\n": "missing its = value",
		"xs = [1, \"b\" = 2]\nsay xs\n":   "map entry inside a list",
	}
	for source, want := range cases {
		_, err := Parse("main.trx", source)
		if err == nil {
			t.Errorf("source %q: expected error, got none", source)
			continue
		}
		if !strings.Contains(err.Error(), want) {
			t.Errorf("source %q: error should mention %q:\n%s", source, want, err)
		}
		if !strings.Contains(err.Error(), "Fix:") {
			t.Errorf("source %q: error has no Fix:\n%s", source, err)
		}
	}
}

func TestConformanceValidSyntax(t *testing.T) {
	cases := []string{
		"say 1 + 2 * 3\n",
		"say (1 + 2) * 3\n",
		"say - -5\n",
		"x = 5 -- five\nsay x\n",
		"xs = [1, 2,]\nsay xs.length\n",
		"xs = [[1, 2], [3]]\nsay xs[1][2]\n",
		"m = [\"a\" = [\"b\" = 7]]\nsay m[\"a\"][\"b\"]\n",
		"say \"literal \\[not interp]\"\n",
		"xs = [10, 20]\nsay \"first [xs[1]]\"\n",
		"_x = 5\nsay _x\n",
		"x1 = 5\nsay x1\n",
		"say 007\n",
		"a = 1\nb = 1\nsame = a = b\nsay same\n",
		"if not 1 = 2\n    say \"x\"\n",
		"to double n number returns number\n    give n * 2\nsay double (5)\n",
	}
	for _, source := range cases {
		if _, err := Parse("main.trx", source); err != nil {
			t.Errorf("source %q: expected valid, got %v", source, err)
		}
	}
}

// Precedence readings from grammar section 3, checked by tree shape.
func TestConformancePrecedence(t *testing.T) {
	topOp := func(source string) string {
		t.Helper()
		program, err := Parse("main.trx", source)
		if err != nil {
			t.Fatalf("Parse %q: %v", source, err)
		}
		say := program.Statements[len(program.Statements)-1].(*SayStatement)
		switch value := say.Value.(type) {
		case *Binary:
			return value.Op
		case *Unary:
			return "unary " + value.Op
		case *OrElse:
			return "or else"
		default:
			t.Fatalf("source %q: top value is %T", source, say.Value)
			return ""
		}
	}
	cases := map[string]string{
		"say 1 + 2 * 3\n":                              "+",
		"say 10 - 4 - 3\n":                             "-",
		"say 2 * 3 mod 4\n":                            "mod",
		"a = yes\nb = no\nsay a or b and a\n":          "or",
		"a = yes\nb = no\nsay a and b or a\n":          "or",
		"say not 1 = 2\n":                              "unary not",
		"say -2 * 3\n":                                 "*",
		"x = number from \"9\" or else 0 + 5\nsay x\n": "or else",
	}
	// The or-else case assigns first; check its value tree instead.
	delete(cases, "x = number from \"9\" or else 0 + 5\nsay x\n")
	for source, want := range cases {
		if got := topOp(source); got != want {
			t.Errorf("source %q: top op = %q, want %q", source, got, want)
		}
	}
	program, err := Parse("main.trx", "x = number from \"9\" or else 0 + 5\nsay x\n")
	if err != nil {
		t.Fatalf("Parse or else: %v", err)
	}
	assign := program.Statements[0].(*AssignStatement)
	if _, ok := assign.Value.(*OrElse); !ok {
		t.Errorf("or else should bind loosest, got %T", assign.Value)
	}
}
