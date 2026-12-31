package parser

import "testing"

// TestParseWithKnownDeclarationsAcrossFiles: a no-input task
// call, a task call with a number, and a list of group values in
// the entry file parse the same when the task and group live in
// another file.
func TestParseWithKnownDeclarationsAcrossFiles(t *testing.T) {
	helpers := "a Todo has\n" +
		"    Title text\n" +
		"    Done = no\n" +
		"\n" +
		"to cheer\n" +
		"    say \"yay\"\n" +
		"\n" +
		"to greet count number\n" +
		"    say count\n"
	known, err := ScanDeclarations("helpers.glim", helpers)
	if err != nil {
		t.Fatalf("ScanDeclarations: %v", err)
	}
	entry := "cheer\n" +
		"greet 3\n" +
		"todos = [Todo Title \"one\", Todo Title \"two\"]\n" +
		"say todos.length\n"
	program, err := ParseWithKnown("main.glim", entry, known)
	if err != nil {
		t.Fatalf("ParseWithKnown: %v", err)
	}
	if len(program.Statements) != 4 {
		t.Fatalf("got %d statements, want 4", len(program.Statements))
	}
	cheer := program.Statements[0].(*ExprStatement).Value
	if call, ok := cheer.(*Call); !ok || call.Name != "cheer" || len(call.Args) != 0 {
		t.Fatalf("cheer statement = %#v, want no-input call", cheer)
	}
	assign := program.Statements[2].(*AssignStatement)
	list, ok := assign.Value.(*ListLiteral)
	if !ok || len(list.Items) != 2 {
		t.Fatalf("todos value = %#v, want a list of two Todos", assign.Value)
	}
}

// TestJoinProgramsKeepsFiles: sibling statements come first and
// every statement remembers its file.
func TestJoinProgramsKeepsFiles(t *testing.T) {
	entry, err := Parse("main.glim", "say \"hi\"\n")
	if err != nil {
		t.Fatal(err)
	}
	helpers, err := Parse("helpers.glim", "keep limit = 10\n")
	if err != nil {
		t.Fatal(err)
	}
	joined := JoinPrograms(entry, []*Program{helpers})
	if joined.SourceFile != "main.glim" || len(joined.Files) != 2 {
		t.Fatalf("joined = %+v", joined)
	}
	if got := joined.FileOf(joined.Statements[0]).Name; got != "helpers.glim" {
		t.Errorf("first statement file = %q, want helpers.glim (siblings first)", got)
	}
	if got := joined.FileOf(joined.Statements[1]).Name; got != "main.glim" {
		t.Errorf("second statement file = %q, want main.glim", got)
	}
	if line, _ := StatementPos(joined.Statements[1]); line != 1 {
		t.Errorf("StatementPos line = %d, want 1", line)
	}
}
