package format

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mubasher-chaudhary/Tricks/internal/checker"
	"github.com/mubasher-chaudhary/Tricks/internal/codegen"
	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

func TestFormatMessy(t *testing.T) {
	messy := "--  a comment   kept as-is   \n" +
		"name=\"Mubashir\"   \n" +
		"age=16\n" +
		"\n\n\n" +
		"scores=[10,20 , 30]\n" +
		"total=scores[1]+scores[ 2 ]*2- -1\n" +
		"if age>=16\n" +
		"    say \"Hi  [name] , total [total]\"  -- trailing\n" +
		"else\n" +
		"    say \"young\"\n" +
		"say total"
	want := "--  a comment   kept as-is\n" +
		"name = \"Mubashir\"\n" +
		"age = 16\n" +
		"\n" +
		"scores = [10, 20, 30]\n" +
		"total = scores[1] + scores[2] * 2 - -1\n" +
		"if age >= 16\n" +
		"    say \"Hi  [name] , total [total]\"  -- trailing\n" +
		"else\n" +
		"    say \"young\"\n" +
		"say total\n"
	got, err := Source("main.trx", messy)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("formatted:\n%s\nwant:\n%s", got, want)
	}
	again, err := Source("main.trx", got)
	if err != nil {
		t.Fatal(err)
	}
	if again != got {
		t.Errorf("not idempotent:\n%s\nvs:\n%s", again, got)
	}
	// Semantics preserved: same generated Go before and after.
	if gen(t, messy) != gen(t, got) {
		t.Error("generated Go changed after formatting")
	}
}

func gen(t *testing.T, source string) string {
	t.Helper()
	program, err := parser.Parse("main.trx", source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := checker.Check("main.trx", source, program); err != nil {
		t.Fatal(err)
	}
	out, err := codegen.Generate("main.trx", source, program)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestFormatRefusesUnparseable(t *testing.T) {
	if _, err := Source("main.trx", "if age >\n    say \"x\"\n"); err == nil {
		t.Fatal("expected error for unparseable source")
	}
	if _, err := Source("main.trx", "say \"unterminated\n"); err == nil {
		t.Fatal("expected error for unterminated string")
	}
}

// Every shipped example is already canonical: formatting it is a
// no-op, which also proves formatting preserves its meaning.
func TestExamplesAreCanonical(t *testing.T) {
	root := filepath.Join("..", "..", "examples")
	var files []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err == nil && strings.HasSuffix(path, ".trx") {
			files = append(files, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no examples found")
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		got, err := Source(file, string(data))
		if err != nil {
			t.Errorf("%s: %v", file, err)
			continue
		}
		// Windows checkouts may give CRLF; canonical form is LF.
		want := strings.ReplaceAll(string(data), "\r\n", "\n")
		if got != want {
			t.Errorf("%s is not canonical; formatted form:\n%s", file, got)
		}
	}
}

func TestFormatCRLF(t *testing.T) {
	got, err := Source("main.trx", "age=16\r\nsay age\r\n")
	if err != nil {
		t.Fatal(err)
	}
	if got != "age = 16\nsay age\n" {
		t.Errorf("got %q", got)
	}
}

func TestFormatNativeDeclarations(t *testing.T) {
	source := "native to new_stamp returns text\n" +
		"native to is_stamp value text returns yes-no\n" +
		"native to normalize_stamp value text returns text can fail\n"
	got, err := Source("api.trx", source)
	if err != nil {
		t.Fatal(err)
	}
	if got != source {
		t.Errorf("got %q, want unchanged %q", got, source)
	}
}

// The TUI screen DSL formats canonically and idempotently:
// spacing around =, table commas, style tails and handler
// blocks all settle, and formatting again changes nothing.
func TestFormatTUI(t *testing.T) {
	messy := "use tui\n" +
		"\n" +
		"todos=[] of text\n" +
		"new_todo=\"\"\n" +
		"percent=40\n" +
		"rows=[[\"Mubashir\",\"16\"]]\n" +
		"\n" +
		"screen \"Todo\"\n" +
		"    title \"My Todos\"\n" +
		"    text \"hello\" in red bold\n" +
		"    box \"Stats\"\n" +
		"        text \"3 items\"\n" +
		"    row\n" +
		"        box \"Left\"\n" +
		"            text \"a\"\n" +
		"        box \"Right\"\n" +
		"            text \"b\"\n" +
		"    column\n" +
		"        text \"one\"\n" +
		"        text \"two\"\n" +
		"    list todos\n" +
		"    input \"Add a todo\" into new_todo\n" +
		"    table \"Name\",\"Age\" from rows\n" +
		"    progress \"Loading\" value percent\n" +
		"    spinner \"Working\"\n" +
		"    footer \"enter add - q quit\"\n" +
		"    status \"ready\" in green\n" +
		"\n" +
		"on key \"enter\"\n" +
		"    add new_todo to todos\n" +
		"    new_todo=\"\"\n" +
		"\n" +
		"on select index, item\n" +
		"    status_text=item\n" +
		"\n" +
		"start screen\n"
	want := "use tui\n" +
		"\n" +
		"todos = [] of text\n" +
		"new_todo = \"\"\n" +
		"percent = 40\n" +
		"rows = [[\"Mubashir\", \"16\"]]\n" +
		"\n" +
		"screen \"Todo\"\n" +
		"    title \"My Todos\"\n" +
		"    text \"hello\" in red bold\n" +
		"    box \"Stats\"\n" +
		"        text \"3 items\"\n" +
		"    row\n" +
		"        box \"Left\"\n" +
		"            text \"a\"\n" +
		"        box \"Right\"\n" +
		"            text \"b\"\n" +
		"    column\n" +
		"        text \"one\"\n" +
		"        text \"two\"\n" +
		"    list todos\n" +
		"    input \"Add a todo\" into new_todo\n" +
		"    table \"Name\", \"Age\" from rows\n" +
		"    progress \"Loading\" value percent\n" +
		"    spinner \"Working\"\n" +
		"    footer \"enter add - q quit\"\n" +
		"    status \"ready\" in green\n" +
		"\n" +
		"on key \"enter\"\n" +
		"    add new_todo to todos\n" +
		"    new_todo = \"\"\n" +
		"\n" +
		"on select index, item\n" +
		"    status_text = item\n" +
		"\n" +
		"start screen\n"
	got, err := Source("main.trx", messy)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("formatted:\n%s\nwant:\n%s", got, want)
	}
	again, err := Source("main.trx", got)
	if err != nil {
		t.Fatal(err)
	}
	if again != got {
		t.Errorf("not idempotent:\n%s\nvs:\n%s", again, got)
	}
}

// Utility props and component declarations format as single
// tokens, comments stay comments, and formatting is stable.
func TestFormatUtilityProps(t *testing.T) {
	source := `use tui
use sidebar-01

component sidebar
    prop --right
    prop w-30
    prop bg-[#111111]
    section "Context"
    item "Figma" value "Connected" dot-green

message = ""

screen
    sidebar --right w-30 py-2 px-3 bg-[#111111]  -- the panel
    prompt "Ask anything..." into message accent-[#5c8aff] h-5 px-3
    card variant-dark p-2 border-rounded
        title "Revenue"
        content "$1,240" --bold
        footer "vs last month"

start screen
`
	got, err := Source("main.trx", source)
	if err != nil {
		t.Fatal(err)
	}
	if got != source {
		t.Errorf("formatted =\n%s\nwant unchanged:\n%s", got, source)
	}
	again, err := Source("main.trx", got)
	if err != nil {
		t.Fatal(err)
	}
	if again != got {
		t.Errorf("format not idempotent:\n%s\nvs\n%s", again, got)
	}
}
