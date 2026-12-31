package checker

import (
	"strings"
	"testing"

	"github.com/mubasher-chaudhary/Glim/internal/parser"
)

// checkFiles parses and checks a multi-file program the way the
// runner loads one: declarations scanned from every file first.
func checkFiles(t *testing.T, files map[string]string, entry string) (*Info, error) {
	t.Helper()
	known := &parser.KnownDeclarations{}
	names := []string{entry}
	for name := range files {
		if name != entry {
			names = append(names, name)
		}
	}
	for _, name := range names {
		decls, err := parser.ScanDeclarations(name, files[name])
		if err != nil {
			t.Fatalf("ScanDeclarations %s: %v", name, err)
		}
		known.Merge(decls)
	}
	var entryProgram *parser.Program
	var siblings []*parser.Program
	for _, name := range names {
		program, err := parser.ParseWithKnown(name, files[name], known)
		if err != nil {
			t.Fatalf("ParseWithKnown %s: %v", name, err)
		}
		if name == entry {
			entryProgram = program
		} else {
			siblings = append(siblings, program)
		}
	}
	joined := parser.JoinPrograms(entryProgram, siblings)
	return Check(entry, files[entry], joined)
}

func TestCheckMultiFileProgram(t *testing.T) {
	files := map[string]string{
		"main.glim": "use text\n" +
			"\n" +
			"todos = [Todo Title \"one\", Todo Title \"two\"]\n" +
			"say describe_all todos\n" +
			"say uppercase of greeting\n" +
			"expect todos.length = 2\n",
		"todos.glim": "use text\n" +
			"\n" +
			"keep greeting = \"hello\"\n" +
			"\n" +
			"a Todo has\n" +
			"    Title text\n" +
			"    Done = no\n" +
			"\n" +
			"to describe_all todos list of Todo returns text\n" +
			"    first = todos[1]\n" +
			"    give uppercase of first.Title\n",
	}
	info, err := checkFiles(t, files, "main.glim")
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if info.Tasks["describe_all"] == nil || info.Groups["Todo"] == nil {
		t.Errorf("cross-file declarations missing: tasks %v groups %v", info.Tasks, info.Groups)
	}
	// The expect in main.glim records its file.
	found := false
	for _, file := range info.ExpectFiles {
		if file == "main.glim" {
			found = true
		}
	}
	if !found {
		t.Errorf("ExpectFiles = %v, want main.glim recorded", info.ExpectFiles)
	}
}

func TestCheckMultiFileUseLinesArePerFile(t *testing.T) {
	// The entry uses files; the sibling using a files phrase
	// still needs its own use line, and the error names it.
	files := map[string]string{
		"main.glim": "use files\n\nsay load_it or else \"\"\n",
		"helpers.glim": "to load_it returns text\n" +
			"    give read file \"x.txt\"\n",
	}
	_, err := checkFiles(t, files, "main.glim")
	if err == nil || !strings.Contains(err.Error(), "helpers.glim") ||
		!strings.Contains(err.Error(), "Add use files at the very top of helpers.glim") {
		t.Fatalf("err = %v, want missing-use error naming helpers.glim", err)
	}
	// The same module used in both files is fine, once each.
	files["helpers.glim"] = "use files\n\n" + files["helpers.glim"]
	if _, err := checkFiles(t, files, "main.glim"); err != nil {
		t.Fatalf("Check with use in both files: %v", err)
	}
}

func TestCheckMultiFileDuplicatesNameBothFiles(t *testing.T) {
	files := map[string]string{
		"main.glim":    "to greet\n    say \"hi\"\n\ngreet\n",
		"helpers.glim": "to greet\n    say \"hello\"\n",
	}
	_, err := checkFiles(t, files, "main.glim")
	if err == nil || !strings.Contains(err.Error(), "two tasks called \"greet\"") ||
		!strings.Contains(err.Error(), "helpers.glim") {
		t.Fatalf("err = %v, want duplicate task naming the other file", err)
	}
}
