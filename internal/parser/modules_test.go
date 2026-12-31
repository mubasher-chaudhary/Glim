package parser

import "testing"

// TestParseStandardModulePhrases covers every spec 4.2 phrase
// shape, including the ones Step 4 added: send to url, square
// root of, random between, format time, now/today, and
// file <name> exists with a variable name.
func TestParseStandardModulePhrases(t *testing.T) {
	source := "use files\n" +
		"use json\n" +
		"use http\n" +
		"use time\n" +
		"use math\n" +
		"use env\n" +
		"use text\n" +
		"content = read file \"config.txt\" or else \"\"\n" +
		"write content to file \"copy.txt\"\n" +
		"append \"more\" to file \"copy.txt\"\n" +
		"here = file \"copy.txt\" exists\n" +
		"path = \"copy.txt\"\n" +
		"there = file path exists\n" +
		"delete file \"copy.txt\"\n" +
		"data = turn content into json or else \"\"\n" +
		"user = read json data as User or else User Name \"unknown\"\n" +
		"users = read json data as list of User or else [] of User\n" +
		"page = fetch \"https://example.com\" or else \"\"\n" +
		"reply = send data to url \"https://example.com/users\" or else \"\"\n" +
		"moment = now\n" +
		"day = today\n" +
		"stamp = format time now as \"2006-01-02\"\n" +
		"wait 2 seconds\n" +
		"whole = round 3.7\n" +
		"root = square root of 16\n" +
		"pick = random between 1 and 10\n" +
		"port = get setting \"PORT\" or else \"8080\"\n" +
		"shout = uppercase of content\n" +
		"quiet = lowercase of content\n" +
		"clean = trim content\n" +
		"parts = split content by \",\"\n" +
		"joined = join parts with \", \"\n" +
		"say \"[here] [there] [user] [users] [page] [reply] [moment] [day] [stamp] [whole] [root] [pick] [port] [shout] [quiet] [clean] [joined]\"\n"
	program := parseOK(t, source)

	phrases := map[string]int{}
	var walkExpr func(Expression)
	var walkStmt func(Statement)
	walkExpr = func(expr Expression) {
		switch e := expr.(type) {
		case *ModulePhrase:
			phrases[e.Phrase]++
			for _, arg := range e.Args {
				walkExpr(arg)
			}
		case *OrElse:
			walkExpr(e.Value)
			walkExpr(e.Fallback)
		case *StringLiteral:
			for _, part := range e.Parts {
				if part.Value != nil {
					walkExpr(part.Value)
				}
			}
		case *GroupConstruct:
			for _, field := range e.Fields {
				walkExpr(field.Value)
			}
		}
	}
	walkStmt = func(stmt Statement) {
		switch st := stmt.(type) {
		case *AssignStatement:
			walkExpr(st.Value)
		case *ExprStatement:
			walkExpr(st.Value)
		case *SayStatement:
			walkExpr(st.Value)
		}
	}
	for _, stmt := range program.Statements {
		walkStmt(stmt)
	}
	for _, want := range []string{
		"read file", "write to file", "append to file", "delete file",
		"turn into json", "fetch", "send to url",
		"today", "format time", "wait", "round",
		"square root of", "random between", "get setting",
		"uppercase of", "lowercase of", "trim", "split", "join",
	} {
		if phrases[want] != 1 {
			t.Errorf("phrase %q parsed %d times, want 1 (all: %v)", want, phrases[want], phrases)
		}
	}
	if phrases["file exists"] != 2 {
		t.Errorf("file exists parsed %d times, want 2", phrases["file exists"])
	}
	// read json and now each appear twice in the source above
	// (as User / as list of User; moment = now / format time now).
	if phrases["read json"] != 2 || phrases["now"] != 2 {
		t.Errorf("read json = %d, now = %d, want 2 each", phrases["read json"], phrases["now"])
	}
}

// TestParseModulePhraseShapesStayOutOfTheWay: names that merely
// look like phrases keep their old meanings.
func TestParseModulePhraseShapesStayOutOfTheWay(t *testing.T) {
	// A variable called file, a task called send, and an
	// assignment to now all keep working.
	parseOK(t, "file = \"notes.txt\"\nsay file\n")
	parseOK(t, "to send message\n    say message\n\nsend \"hello\"\n")
	parseOK(t, "now = 5\nsay now + 1\n")
	// wait with an amount expression and a unit.
	program := parseOK(t, "delay = 1\nwait delay + 1 seconds\n")
	stmt := program.Statements[1].(*ExprStatement)
	phrase := stmt.Value.(*ModulePhrase)
	if phrase.Phrase != "wait" || phrase.Extra != "seconds" {
		t.Fatalf("wait phrase = %#v", phrase)
	}
	// read json keeps the written type, list form included.
	program = parseOK(t, "users = read json data as list of User or else [] of User\nsay users\n")
	assign := program.Statements[0].(*AssignStatement)
	read := assign.Value.(*OrElse).Value.(*ModulePhrase)
	if read.ExtraType == nil || read.ExtraType.String() != "list of User" {
		t.Fatalf("read json type = %#v", read.ExtraType)
	}
}
