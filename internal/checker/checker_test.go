package checker

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

// testLibs simulates the installed libraries a test program
// uses: use web means the official web library is installed
// (tiki install web), which the runner would report through
// libs. The not-installed error has its own explicit test.
func testLibs(source string) []string {
	var libs []string
	if strings.Contains(source, "use web\n") {
		libs = append(libs, "web")
	}
	if strings.Contains(source, "use tui\n") {
		libs = append(libs, "tui")
	}
	return libs
}

func check(t *testing.T, source string) error {
	t.Helper()
	program, err := parser.Parse("main.trx", source)
	if err != nil {
		t.Fatalf("Parse: %v\nsource:\n%s", err, source)
	}
	_, err = CheckWithLibs("main.trx", source, program, testLibs(source))
	return err
}

func TestCheckValidProgram(t *testing.T) {
	source := "name = \"Mubashir\"\n" +
		"age = 16\n" +
		"price = 19.99\n" +
		"total = price + 2\n" +
		"tasks = [\"Buy milk\", \"Write docs\"]\n" +
		"add \"Ship it\" to tasks\n" +
		"capitals = [\"Pakistan\" = \"Islamabad\", \"visits\" = 3]\n" +
		"capitals[\"France\"] = \"Paris\"\n" +
		"keep max_users = 100\n" +
		"if age >= 18 and name is not empty\n    say \"adult\"\nelse\n    say \"young [name]\"\n" +
		"for n in 1 to 3\n    say n\n" +
		"for task in tasks\n    say task\n" +
		"say total\nsay tasks[1]\nsay tasks.length\nsay capitals[\"Pakistan\"]\nsay max_users\n"
	if err := check(t, source); err != nil {
		t.Fatalf("Check valid program: %v", err)
	}
}

func TestCheckLiteralAdaptation(t *testing.T) {
	// Plain numbers adapt: whole literal into decimal, and back.
	source := "price as decimal = 20\nprice = 25\nratio = 7 / 2\nsay price\nsay ratio\n"
	if err := check(t, source); err != nil {
		t.Fatalf("Check: %v", err)
	}
}

// Each case must fail on the stated line with the stated fix hint.
func TestCheckErrorsReportLineAndFix(t *testing.T) {
	cases := []struct {
		source string
		line   int
		want   string
	}{
		{"age = 5\nage = \"five\"\nsay age\n", 2, "type cannot change"},
		{"say \"5\" + 1\n", 1, "never converts"},
		{"count = 2\nprice = 1.5\nsay count + price\n", 3, "cannot be mixed"},
		{"name = \"Ali\"\nif name\n    say \"hi\"\n", 2, "must be yes or no"},
		{"keep max_users = 100\nmax_users = 200\nsay max_users\n", 2, "keep value"},
		{"stop\n", 1, "only works inside a loop"},
		{"skip\n", 1, "only works inside a loop"},
		{"tasks = []\nsay tasks\n", 1, "empty list needs"},
		{"mixed = [1, \"two\"]\nsay mixed\n", 1, "mixes"},
		{"tasks = [\"a\"]\nsay tasks[0]\n", 2, "positions start at 1"},
		{"age = 16\nsay agge\n", 2, "Did you mean \"age\""},
		{"age = 16\nsay \"hi\"\n", 1, "never used"},
		{"count = 0\nadd \"x\" to count\nsay count\n", 2, "needs a number"},
		{"tasks = [\"a\"]\nadd 5 to tasks\nsay tasks\n", 2, "holds text"},
		{"tasks = [\"a\"]\nremove 5 from tasks\nsay tasks\n", 2, "holds text"},
		{"age = 16\nsay age = \"16\"\n", 2, "cannot be compared"},
		{"age = 16\nsay age[1]\n", 2, "Only a list or a map"},
		{"tasks = [\"a\"]\nsay tasks.size\n", 2, "don't know a property"},
		{"age = 16\nage = nothing\nsay age\n", 2, "cannot be set to nothing"},
		{"say 7 / 0\n", 1, "Dividing by zero"},
		{"say 7 mod 0\n", 1, "mod by zero"},
		{"while \"yes\"\n    say \"x\"\n", 1, "must be yes or no"},
		{"capitals = [\"a\" = \"b\"]\nfor city in capitals\n    say city\n", 2, "two names"},
		{"price as money = 5\nsay price\n", 1, "don't know a type"},
	}
	for _, tc := range cases {
		err := check(t, tc.source)
		if err == nil {
			t.Errorf("source %q: expected error, got none", tc.source)
			continue
		}
		wantLine := fmt.Sprintf("on line %d", tc.line)
		if !strings.Contains(err.Error(), wantLine) {
			t.Errorf("source %q: error should point at %s:\n%s", tc.source, wantLine, err)
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("source %q: error should mention %q:\n%s", tc.source, tc.want, err)
		}
		if !strings.Contains(err.Error(), "Fix:") {
			t.Errorf("source %q: error has no Fix:\n%s", tc.source, err)
		}
	}
}

func TestCheckBlockScopes(t *testing.T) {
	// Assigning an outer name inside a block changes the outer one.
	ok := "count = 0\nif count = 0\n    count = 5\nsay count\n"
	if err := check(t, ok); err != nil {
		t.Fatalf("outer assignment: %v", err)
	}
	// A new name inside a block stays inside it.
	leak := "if yes\n    inside = 5\n    say inside\nsay inside\n"
	err := check(t, leak)
	if err == nil || !strings.Contains(err.Error(), "on line 4") {
		t.Fatalf("block-local leak: err = %v, want unknown variable on line 4", err)
	}
	// Loop variables may go unused.
	unusedLoopVar := "for n in 1 to 3\n    say \"hi\"\n"
	if err := check(t, unusedLoopVar); err != nil {
		t.Fatalf("unused loop var should be allowed: %v", err)
	}
	// But a variable created in a block and never read is an error.
	unusedInBlock := "if yes\n    temp = 5\n    say \"hi\"\n"
	err = check(t, unusedInBlock)
	if err == nil || !strings.Contains(err.Error(), "never used") || !strings.Contains(err.Error(), "on line 2") {
		t.Fatalf("unused in block: err = %v", err)
	}
}

func TestCheckMapMixedValuesAreAnything(t *testing.T) {
	source := "person = [\"name\" = \"Ali\", \"age\" = 25]\nsay person[\"name\"]\nsay person[\"age\"]\n"
	if err := check(t, source); err != nil {
		t.Fatalf("mixed map values: %v", err)
	}
	// Keys must still share one type.
	bad := "weird = [\"a\" = 1, 2 = 3]\nsay weird\n"
	err := check(t, bad)
	if err == nil || !strings.Contains(err.Error(), "mixes") {
		t.Fatalf("mixed map keys: err = %v", err)
	}
}
