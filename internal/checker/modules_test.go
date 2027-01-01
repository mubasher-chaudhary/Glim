package checker

import "testing"

// TestCheckStandardModules checks every implemented phrase with
// its use line, handled the way spec 3.11 requires.
func TestCheckStandardModules(t *testing.T) {
	source := "use files\n" +
		"use json\n" +
		"use http\n" +
		"use time\n" +
		"use math\n" +
		"use env\n" +
		"use text\n" +
		"use uuid\n" +
		"\n" +
		"a User has\n" +
		"    Name text\n" +
		"    Age = 0\n" +
		"\n" +
		"try\n" +
		"    write \"hello\" to file \"notes.txt\"\n" +
		"    append \" world\" to file \"notes.txt\"\n" +
		"    content = read file \"notes.txt\"\n" +
		"    say content\n" +
		"catch problem\n" +
		"    say problem\n" +
		"here = file \"notes.txt\" exists\n" +
		"say here\n" +
		"try\n" +
		"    delete file \"notes.txt\"\n" +
		"catch problem\n" +
		"    say problem\n" +
		"ali = User Name \"Ali\"\n" +
		"data = turn ali into json or else \"\"\n" +
		"back = read json data as User or else User Name \"unknown\"\n" +
		"many = read json data as list of User or else [] of User\n" +
		"say \"[back.Name] [many.length]\"\n" +
		"page = fetch \"https://example.com\" or else \"\"\n" +
		"reply = send data to url \"https://example.com/users\" or else \"\"\n" +
		"say \"[page.length] [reply.length]\"\n" +
		"moment = now\n" +
		"day = today\n" +
		"stamp = format time now as \"2006-01-02\"\n" +
		"day_stamp = format time day as \"2006-01-02\"\n" +
		"say \"[moment] [stamp] [day_stamp]\"\n" +
		"wait 0 seconds\n" +
		"whole = round 3.7\n" +
		"root = square root of 16\n" +
		"pick = random between 1 and 10\n" +
		"chance = random between 0.0 and 1.0\n" +
		"say \"[whole] [root] [pick] [chance]\"\n" +
		"port = get setting \"PORT\" or else \"8080\"\n" +
		"say port\n" +
		"shout = uppercase of port\n" +
		"quiet = lowercase of shout\n" +
		"clean = trim quiet\n" +
		"parts = split clean by \",\"\n" +
		"joined = join parts with \", \"\n" +
		"say joined\n" +
		"id = new_uuid\n" +
		"valid = is_uuid id\n" +
		"clean = normalize_uuid id or else \"bad\"\n" +
		"say \"[id] [valid] [clean]\""
	info := checkInfo(t, source)
	if len(info.Uses) != 8 {
		t.Errorf("uses = %v, want the 8 standard library modules", info.Uses)
	}
}

// TestCheckModuleFailureRules: fallible phrases must be handled;
// phrases that cannot fail must not pretend to with or else.
func TestCheckModuleFailureRules(t *testing.T) {
	unhandled := []string{
		"use files\ncontent = read file \"x.txt\"\nsay content\n",
		"use files\nwrite \"hi\" to file \"x.txt\"\n",
		"use files\nappend \"hi\" to file \"x.txt\"\n",
		"use files\ndelete file \"x.txt\"\n",
		"use json\ndata = turn 42 into json\nsay data\n",
		"use json\na User has\n    Name text\n\nuser = read json \"{}\" as User\nsay user.Name\n",
		"use http\npage = fetch \"https://example.com\"\nsay page\n",
		"use http\nreply = send \"hi\" to url \"https://example.com\"\nsay reply\n",
		"use env\nport = get setting \"PORT\"\nsay port\n",
		"use uuid\nclean = normalize_uuid \"x\"\nsay clean\n",
	}
	for _, source := range unhandled {
		checkErr(t, source, "can fail, and nothing here handles", "try", "or else")
	}
	// Inside a task the failure passes to the caller, who must
	// then handle the call.
	checkInfo(t, "use files\n"+
		"to load path text returns text\n"+
		"    give read file path\n"+
		"\n"+
		"content = load \"x.txt\" or else \"\"\n"+
		"say content\n")
	checkErr(t, "use files\n"+
		"to load path text returns text\n"+
		"    give read file path\n"+
		"\n"+
		"content = load \"x.txt\"\n"+
		"say content\n", "can fail")
	// Phrases that cannot fail reject or else.
	checkErr(t, "use text\nshout = uppercase of \"hi\" or else \"\"\nsay shout\n",
		"cannot fail")
	checkErr(t, "use files\nhere = file \"x.txt\" exists or else no\nsay here\n",
		"cannot fail")
	checkErr(t, "use math\nwhole = round 3.7 or else 0\nsay whole\n",
		"cannot fail")
	checkErr(t, "use uuid\nid = new_uuid or else \"\"\nsay id\n",
		"cannot fail")
	checkErr(t, "use uuid\nvalid = is_uuid \"x\" or else no\nsay valid\n",
		"cannot fail")
	// A void phrase cannot be used as a value, but or else on its
	// own line absorbs its failure.
	checkErr(t, "use files\nresult = write \"hi\" to file \"x.txt\"\nsay result\n",
		"does not give a value")
	checkErr(t, "use time\nresult = wait 1 seconds\nsay result\n",
		"does not give a value")
	checkInfo(t, "use files\nwrite \"hi\" to file \"x.txt\" or else \"\"\n")
}

// TestCheckModuleMissingUse: every phrase asks for its use line.
func TestCheckModuleMissingUse(t *testing.T) {
	cases := map[string]string{
		"content = read file \"x\" or else \"\"\nsay content\n":         "use files",
		"data = turn 42 into json or else \"\"\nsay data\n":             "use json",
		"page = fetch \"https://example.com\" or else \"\"\nsay page\n": "use http",
		"moment = now\nsay moment\n":                                    "use time",
		"wait 1 seconds\n":                                              "use time",
		"whole = round 3.7\nsay whole\n":                                "use math",
		"port = get setting \"PORT\" or else \"\"\nsay port\n":          "use env",
		"shout = uppercase of \"hi\"\nsay shout\n":                      "use text",
		"id = new_uuid\nsay id\n":                                       "use uuid",
		"valid = is_uuid \"x\"\nsay valid\n":                            "use uuid",
	}
	for source, want := range cases {
		checkErr(t, source, "needs the", "Add "+want)
	}
}

// TestCheckModuleTypeErrors: phrase inputs are strictly typed.
func TestCheckModuleTypeErrors(t *testing.T) {
	checkErr(t, "use files\ncontent = read file 42 or else \"\"\nsay content\n",
		"read file needs the file name as text", "this is number")
	checkErr(t, "use files\ntry\n    write 42 to file \"x.txt\"\ncatch problem\n    say problem\n",
		"write needs the text", "text from value")
	checkErr(t, "use json\na User has\n    Name text\n\nuser = read json \"{}\" or else User Name \"x\"\nsay user.Name\n",
		"needs to know what shape", "as User")
	checkErr(t, "use json\nuser = read json \"{}\" as Usr or else \"\"\nsay user\n",
		"don't know a type")
	checkErr(t, "use uuid\nvalid = is_uuid 42\nsay valid\n",
		"is_uuid needs the value as text", "this is number")
	checkErr(t, "use uuid\nclean = normalize_uuid 42 or else \"\"\nsay clean\n",
		"normalize_uuid needs the value as text", "this is number")
	checkErr(t, "use http\nreply = send 42 to url \"https://example.com\" or else \"\"\nsay reply\n",
		"send needs the text to send", "turn")
	checkErr(t, "use time\nstamp = format time \"today\" as \"2006-01-02\"\nsay stamp\n",
		"format time needs a time value")
	checkErr(t, "use time\nwait 2 fortnights\n", "don't know the wait unit")
	checkErr(t, "use time\nwait 2\n", "wait needs a unit")
	checkErr(t, "use math\nwhole = round \"3.7\"\nsay whole\n", "round needs a number")
	checkErr(t, "use math\npick = random between \"a\" and 10\nsay pick\n",
		"random between needs numbers")
	checkErr(t, "use text\nparts = split 42 by \",\"\nsay parts\n",
		"split needs the text to split")
	checkErr(t, "use text\njoined = join [1, 2] with \", \"\nsay joined\n",
		"join needs a list of text")
	checkErr(t, "use text\nshout = uppercase of 42\nsay shout\n",
		"uppercase of needs text")
	// now is a time value: it can be stored, compared and
	// formatted, but not ordered or added.
	checkInfo(t, "use time\nmoment as time = now\nsay moment = moment\n")
	checkErr(t, "use time\nsay now > today\n", "cannot order time")
}
