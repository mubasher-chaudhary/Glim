package checker

import (
	"strings"
	"testing"
)

// Conformance tests for the strictness phase: the type and edge-case
// rules stated in docs/grammar.md sections 4-7.

func TestConformanceInvalidPrograms(t *testing.T) {
	cases := map[string]string{
		// No silent conversion, no mixing (grammar section 5).
		"say \"5\" + 1\n":               "never converts",
		"say 1 + \"5\"\n":               "never converts",
		"say yes + 1\n":                 "needs numbers",
		"x = 1\ny = 1.5\nsay x + y\n":   "cannot be mixed",
		"x = 1\nx = 2.5\nsay x\n":       "type cannot change",
		"if 1 < \"2\"\n    say \"x\"\n": "cannot be compared",
		"if 1 = \"1\"\n    say \"x\"\n": "cannot be compared",
		"if yes > no\n    say \"x\"\n":  "cannot order",
		// Lists and maps have no equality.
		"if [1] = [1]\n    say \"x\"\n":              "Lists and maps",
		"m = [\"a\" = 1]\nif m = m\n    say \"x\"\n": "Lists and maps",
		"xs = [1]\nif xs != xs\n    say \"x\"\n":     "Lists and maps",
		// Literals and collections.
		"say 9999999999999999999999\n": "too large",
		"xs = []\nsay xs.length\n":     "empty list needs",
		"xs = [1, \"two\"]\nsay xs\n":  "mixes",
		"xs = [10, 20]\nsay xs[0]\n":   "positions start at 1",
		// Division and remainder by a literal zero.
		"say 1 / 0\n":   "Dividing by zero",
		"say 5 mod 0\n": "mod by zero",
		// Names, scope and keep.
		"say x\nx = 1\n":                      "don't know a variable",
		"keep x = 1\nx = 2\nsay x\n":          "keep value",
		"x = 1\nsay \"hi\"\n":                 "never used",
		"for n in 1 to 3\n    say n\nsay n\n": "don't know a variable",
		// Conditions must be yes/no.
		"if 1\n    say \"x\"\n":       "must be yes or no",
		"while 1\n    say \"x\"\n":    "must be yes or no",
		"repeat 2.5\n    say \"x\"\n": "whole number",
		// English-like forms: wrong target kinds.
		"s = \"hello\"\nremove \"l\" from s\nsay s\n":                                       "remove only works",
		"xs = [1, 2]\nsubtract 1 from xs\nsay xs\n":                                         "subtract does not work",
		"amount = 10\ntax = 2\nbalance = 100\nadd amount and tax to balance\nsay balance\n": "joins yes/no",
		// Calls and groups.
		"to greet name text\n    say name\ngreet\n":                                      "takes 1 input",
		"to greet name text\n    say name\ngreet \"Ali\", \"Zain\"\n":                    "takes 1 input",
		"to greet\n    say \"a\"\nto greet\n    say \"b\"\ngreet\n":                      "two tasks",
		"a User has\n    Name text\n    Age number\nu = User Name \"Ali\"\nsay u.Name\n": "missing Age",
		// nothing cannot be assigned to a typed variable.
		"x = nothing\nsay x\n": "cannot be set to nothing",
		// give/fail outside their homes.
		"give 5\n":        "give only works",
		"fail \"boom\"\n": "not handled",
	}
	for source, want := range cases {
		err := check(t, source)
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

func TestConformanceValidPrograms(t *testing.T) {
	cases := []string{
		// Plain literals adapt; decimal variables accept whole literals.
		"x = 1.5\nx = 2\nsay x\n",
		"say \"a\" + \"b\"\n",
		"say 7 / 2\n",
		"xs = [] of number\nadd 3 to xs\nsay xs[1]\n",
		"xs = [[1, 2], [3]]\nsay xs[1][2]\n",
		// Assignment changes the outer variable; no shadowing.
		"x = 1\nif yes\n    x = 2\nsay x\n",
		// Task inputs shadow outer names.
		"x = 1\nto show x number\n    say x\nshow 2\nsay x\n",
		// Nested call as the single argument.
		"to double n number returns number\n    give n * 2\nto add_one n number returns number\n    give n + 1\nsay add_one double 5\n",
		// Recursion and text ordering.
		"to count n number returns number\n    if n <= 0\n        give 0\n    give 1 + count n - 1\nsay count 5\n",
		"if \"apple\" < \"banana\"\n    say \"yes\"\n",
		// contains on text and on a map key.
		"s = \"hello\"\nif s contains \"ell\"\n    say \"yes\"\n",
		"m = [\"a\" = 1]\nif m contains \"a\"\n    say \"yes\"\n",
		// Removing a missing item is allowed (a no-op at run time).
		"xs = [1, 2]\nremove 9 from xs\nsay xs.length\n",
		// Zero-iteration loops are valid.
		"for n in 5 to 1\n    say n\nsay \"done\"\n",
		"repeat 0 - 2\n    say \"hi\"\nsay \"done\"\n",
		// check with no match and no else does nothing.
		"role = \"x\"\ncheck role\n    when \"admin\" then say \"a\"\nsay \"done\"\n",
		// a = b = c assigns the comparison result to a yes/no a.
		"a = yes\nb = 1\nc = 1\na = b = c\nsay a\n",
		// if x = 5 compares; it does not assign.
		"x = 0\nif x = 5\n    say \"five\"\nsay x\n",
	}
	for _, source := range cases {
		if err := check(t, source); err != nil {
			t.Errorf("source %q: expected valid, got %v", source, err)
		}
	}
}

// The unknown-variable fix must not suggest the name itself when it
// is only declared later in the file.
func TestConformanceUnknownVariableSuggestion(t *testing.T) {
	err := check(t, "say x\nx = 1\n")
	if err == nil {
		t.Fatal("expected error, got none")
	}
	if strings.Contains(err.Error(), "Did you mean \"x\"") {
		t.Errorf("error suggests the name itself:\n%s", err)
	}
	if !strings.Contains(err.Error(), "Create it first") {
		t.Errorf("error should say to create it first:\n%s", err)
	}
}
