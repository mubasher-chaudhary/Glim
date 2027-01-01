package checker

import (
	"strings"
	"testing"

	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

// The spec 6.3 Todo API checks, and its shared state is recorded
// for the generator's mutex.
func TestCheckTodoAPIAndSharedState(t *testing.T) {
	source := "use web\n" +
		"\n" +
		"a Todo has\n" +
		"    Id number\n" +
		"    Title text\n" +
		"    Done = no\n" +
		"\n" +
		"todos = [] of Todo\n" +
		"next_id = 1\n" +
		"\n" +
		"get \"/todos\"\n" +
		"    give todos\n" +
		"\n" +
		"post \"/todos\" needs title\n" +
		"    item = Todo Id next_id, Title title\n" +
		"    add item to todos\n" +
		"    add 1 to next_id\n" +
		"    give item, status 201\n" +
		"\n" +
		"start 8080\n"
	info := checkInfo(t, source)
	if !info.SharedVars["todos"] || !info.SharedVars["next_id"] {
		t.Errorf("shared vars = %v, want todos and next_id", info.SharedVars)
	}
	if !info.NeedsMutex || !info.HasWeb {
		t.Errorf("NeedsMutex=%v HasWeb=%v, want both", info.NeedsMutex, info.HasWeb)
	}
	routes := 0
	program, err := parser.Parse("main.trx", source)
	if err != nil {
		t.Fatal(err)
	}
	_ = program
	for stmt, shared := range info.StatementShared {
		if _, isRoute := stmt.(*parser.RouteStatement); isRoute && shared {
			routes++
		}
	}
	if routes != 2 {
		t.Errorf("shared routes = %d, want 2 (both touch shared state)", routes)
	}
	if len(info.Warnings) != 0 {
		t.Errorf("warnings = %v, want none for routes", info.Warnings)
	}
}

// A route that touches no shared state needs no mutex.
func TestCheckRouteWithoutSharedState(t *testing.T) {
	info := checkInfo(t, "use web\nget \"/\"\n    give \"hi\"\nstart 8080\n")
	if info.NeedsMutex {
		t.Errorf("NeedsMutex = true for a stateless route")
	}
}

// needs inputs are typed variables in the route.
func TestCheckNeedsTypes(t *testing.T) {
	source := "use web\n" +
		"post \"/users\" needs name, age number, score decimal, active yes-no\n" +
		"    give [\"name\" = name, \"age\" = age + 1, \"score\" = score, \"active\" = active], status 201\n" +
		"start 8080\n"
	info := checkInfo(t, source)
	for _, used := range info.NeedsUsed {
		for _, name := range []string{"name", "age", "score", "active"} {
			if !used[name] {
				t.Errorf("needs %s should be marked used: %v", name, used)
			}
		}
	}
	// A needs input keeps its type inside the route.
	checkErr(t,
		"use web\npost \"/users\" needs age number\n    give age + \"old\"\nstart 8080\n",
		"cannot be added")
	checkErr(t,
		"use web\npost \"/users\" needs Name\n    give Name\nstart 8080\n",
		"small letter")
	checkErr(t,
		"use web\npost \"/users\" needs name, name\n    give name\nstart 8080\n",
		"twice")
}

func TestCheckWebErrors(t *testing.T) {
	cases := []struct {
		source string
		want   string
	}{
		{"get \"/\"\n    give \"hi\"\nstart 8080\n", "Add use web"},
		{"use web\nget \"/\"\n    give \"hi\"\n", "no start line"},
		{"use web\nget \"/\"\n    give \"hi\"\nstart 8080\nget \"/late\"\n    give \"late\"\n", "after start"},
		{"use web\nget \"/\"\n    give \"hi\"\nstart 8080\nstart 9090\n", "already has a start"},
		{"use web\nget \"/\"\n    give \"hi\"\nstart 8080\nsay \"after\"\n", "never run"},
		{"use web\nget \"/a\"\n    give \"hi\"\nget \"/a\"\n    give \"hi\"\nstart 8080\n", "two routes"},
		{"use web\nget \"/users/[id]\"\n    give param \"id\"\nget \"/users/[name]\"\n    give param \"name\"\nstart 8080\n", "two routes"},
		{"use web\nget \"users\"\n    give \"hi\"\nstart 8080\n", "start with a slash"},
		{"use web\nget \"/users/\"\n    give \"hi\"\nstart 8080\n", "ends with a slash"},
		{"use web\nget \"/users/x[id]\"\n    give \"hi\"\nstart 8080\n", "whole segment"},
		{"use web\nget \"/users/[id]/[id]\"\n    give param \"id\"\nstart 8080\n", "twice"},
		{"use web\nget \"/users/[id]\"\n    give param \"name\"\nstart 8080\n", "no [name]"},
		{"use web\nget \"/\"\n    give param \"id\"\nstart 8080\n", "no [param] values"},
		{"use web\nget \"/\"\n    give \"hi\"\nstart 0\n", "not a real port"},
		{"use web\nget \"/\"\n    give \"hi\"\nstart 70000\n", "not a real port"},
		{"use web\nget \"/\"\n    give \"hi\"\nstart \"8080\"\n", "whole number"},
		{"use web\nbefore every request\n    say \"hi\"\nbefore every request\n    say \"hi\"\nget \"/\"\n    give \"hi\"\nstart 8080\n", "already has a before"},
		{"use web\nbefore every request\n    say param \"id\"\nget \"/[id]\"\n    give \"hi\"\nstart 8080\n", "different paths"},
		{"use web\nserve folder \"public\" at \"static\"\nstart 8080\n", "plain path"},
		{"use web\nserve folder \"public\" at \"/static/\"\nstart 8080\n", "ends with a slash"},
		{"use web\nserve folder \"public\" at \"/static\"\nserve folder \"assets\" at \"/static\"\nstart 8080\n", "already served"},
		{"use web\nget \"/\"\n    give \"hi\", status 99\nstart 8080\n", "not an HTTP answer status"},
		{"use web\nget \"/\"\n    fail 200 \"ok\"\nstart 8080\n", "not an HTTP error status"},
		{"use web\nget \"/\"\n    give html 42\nstart 8080\n", "give html needs"},
		{"to greet\n    give json \"hi\"\nsay \"x\"\n", "only work inside a route"},
		{"to greet\n    redirect \"/login\"\ngreet\n", "only works directly inside a route"},
		{"to greet\n    say query \"search\"\ngreet\n", "only works directly inside a route"},
		{"use web\nto greet\n    get \"/\"\n        give \"hi\"\ngreet\nstart 8080\n", "top level"},
		{"use web\nget \"/\"\n    expect yes\n    give \"hi\"\nstart 8080\n", "test check"},
	}
	for _, tc := range cases {
		checkErr(t, tc.source, tc.want)
	}
}

// Request helpers, body forms and fail statuses type-check, and a
// failure in a route needs no try (it answers 500).
func TestCheckRouteHelpersAndFailures(t *testing.T) {
	source := "use web\n" +
		"\n" +
		"a User has\n" +
		"    Name text\n" +
		"\n" +
		"to find_user id number returns User\n" +
		"    if id = 0 then fail 404 \"Not found\"\n" +
		"    give User Name \"Ali\"\n" +
		"\n" +
		"get \"/users/[id]\"\n" +
		"    id = number from param \"id\"\n" +
		"    give find_user id\n" +
		"\n" +
		"post \"/users\"\n" +
		"    user = body as User\n" +
		"    give user, status 201\n" +
		"\n" +
		"post \"/echo\"\n" +
		"    give body as map\n" +
		"\n" +
		"get \"/search\"\n" +
		"    term = query \"search\"\n" +
		"    token = header \"Authorization\"\n" +
		"    if token is empty then fail 401 \"Log in first\"\n" +
		"    give \"[term]\"\n" +
		"\n" +
		"start 8080\n"
	checkInfo(t, source)

	// body as an unknown group is a write error; a bad body at run
	// time is a 400, and or else can supply a fallback.
	checkErr(t, "use web\npost \"/x\"\n    give body as Banana\nstart 8080\n", "don't know a type")
	checkInfo(t,
		"use web\na User has\n    Name text\npost \"/x\"\n    user = body as User or else User Name \"unknown\"\n    give user\nstart 8080\n")
}

// Channels, send and receive are typed.
func TestCheckChannels(t *testing.T) {
	source := "inbox = channel of text\n" +
		"background\n" +
		"    send \"Report ready\" to inbox\n" +
		"message = receive from inbox\n" +
		"say message\n"
	checkInfo(t, source)

	checkErr(t, "inbox = channel of text\nsend 42 to inbox\n", "carries text")
	checkErr(t, "inbox = \"not a channel\"\nsend \"hi\" to inbox\nsay inbox\n", "needs a channel")
	checkErr(t, "inbox = channel of text\nmessage = receive from inbox\nsay message + 1\n", "cannot be added")
	checkErr(t, "count = 0\nmessage = receive from count\nsay message\n", "needs a channel")
	checkErr(t, "inbox = channel of Banana\nsay \"hi\"\n", "don't know a type")

	// A channel cannot be reassigned where other work may use it.
	checkErr(t,
		"use web\ninbox = channel of text\nget \"/\"\n    inbox = channel of text\n    give \"hi\"\nstart 8080\n",
		"cannot be changed inside a route")
}

// Background and together failure rules.
func TestCheckConcurrencyFailures(t *testing.T) {
	// A background failure is reported where it happens: no try
	// needed, and the launching task does not become fallible.
	info := checkInfo(t,
		"use http\nto launch\n    background\n        page = fetch \"https://example.com\"\n        say page\nlaunch\nsay \"launched\"\n")
	if info.Tasks["launch"].CanFail {
		t.Errorf("launch should not be fallible: background failures stay in the background")
	}

	// Together hands its failure to the statement: try catches it,
	// main alone is a write error, a task passes it on.
	checkInfo(t,
		"use http\npage = \"\"\ntry\n    together\n        page = fetch \"https://example.com\"\n        say \"other\"\ncatch problem\n    say problem\nsay page\n")
	checkErr(t,
		"use http\npage = \"\"\ntogether\n    page = fetch \"https://example.com\"\n    say \"other\"\nsay page\n",
		"together block can fail")
	info = checkInfo(t,
		"use http\nto load\n    page = \"\"\n    together\n        page = fetch \"https://example.com\"\n        say \"other\"\n    say page\ntry\n    load\ncatch problem\n    say problem\n")
	if !info.Tasks["load"].CanFail {
		t.Errorf("load should be fallible through together")
	}

	// give and fail-with-status do not belong in background/together.
	checkErr(t, "to greet\n    background\n        give \"hi\"\ngreet\n", "give cannot run inside")
	checkErr(t, "background\n    fail 404 \"nope\"\nsay \"x\"\n", "no request to answer")
}

// Spec 6.4 warnings: background/together changing shared values.
func TestCheckSharedWarnings(t *testing.T) {
	info := checkInfo(t,
		"count = 0\nbackground\n    add 1 to count\nsay count\n")
	if len(info.Warnings) != 1 {
		t.Fatalf("warnings = %v, want 1", info.Warnings)
	}
	warning := info.Warnings[0].String()
	for _, want := range []string{"Warning", "background", "count", "Fix:"} {
		if !strings.Contains(warning, want) {
			t.Errorf("warning should mention %q:\n%s", want, warning)
		}
	}
	if !info.SharedVars["count"] || !info.NeedsMutex {
		t.Errorf("count should be shared with a mutex: %v", info.SharedVars)
	}

	// Reading shared state locks but does not warn; channels and
	// keep constants are never shared.
	info = checkInfo(t,
		"keep limit = 10\ncount = 0\ninbox = channel of text\nbackground\n    say \"[count] of [limit]\"\n    send \"done\" to inbox\nmessage = receive from inbox\nsay message\n")
	if len(info.Warnings) != 0 {
		t.Errorf("warnings = %v, want none for reads/channels/constants", info.Warnings)
	}
	if info.SharedVars["inbox"] || info.SharedVars["limit"] {
		t.Errorf("channel/constant marked shared: %v", info.SharedVars)
	}

	// Together branches changing a captured local warn and lock.
	info = checkInfo(t,
		"to count_up returns number\n    total = 0\n    together\n        add 1 to total\n        add 2 to total\n    give total\nsay count_up\n")
	if len(info.Warnings) != 1 || !strings.Contains(info.Warnings[0].String(), "together") {
		t.Errorf("warnings = %v, want one together warning", info.Warnings)
	}
	if !info.NeedsMutex {
		t.Errorf("together over a captured local needs the mutex")
	}
}

// Channels are not json data, in either direction.
func TestCheckChannelJSONRejected(t *testing.T) {
	checkErr(t,
		"use json\ninbox = channel of text\ndata = turn inbox into json or else \"\"\nsay data\n",
		"cannot be turned into json")
	checkErr(t,
		"use json\ndata = \"{}\"\ninbox = read json data as channel of text or else channel of text\nsay \"hi\"\n",
		"cannot be read as a channel")
}

// use web without the installed Official Library is its own
// friendly error naming the one simple install command. (The
// check helpers simulate an installed web; this test does not.)
func TestCheckWebNotInstalled(t *testing.T) {
	source := "use web\nget \"/\"\n    give \"hi\"\nstart 8080\n"
	program, err := parser.Parse("main.trx", source)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Check("main.trx", source, program)
	if err == nil ||
		!strings.Contains(err.Error(), "Official Tricks library") ||
		!strings.Contains(err.Error(), "tiki install web") {
		t.Errorf("err = %v, want official-library install error", err)
	}
	// With the library installed (libs says so) it checks clean.
	if _, err := CheckWithLibs("main.trx", source, program, []string{"web"}); err != nil {
		t.Errorf("with web installed: %v", err)
	}
}
