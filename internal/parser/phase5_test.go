package parser

import (
	"strings"
	"testing"
)

// The spec 4.1 web program, plus every response form.
func TestParseWebRoutes(t *testing.T) {
	source := "use web\n" +
		"\n" +
		"before every request\n" +
		"    say \"a request arrived\"\n" +
		"\n" +
		"get \"/\"\n" +
		"    give \"Hello from Tricks\"\n" +
		"\n" +
		"get \"/users/[id]\"\n" +
		"    give [\"id\" = param \"id\", \"status\" = \"found\"]\n" +
		"\n" +
		"post \"/users\" needs name, age number, score decimal, active yes-no\n" +
		"    give [\"name\" = name, \"age\" = age], status 201\n" +
		"\n" +
		"put \"/users/[id]\"\n" +
		"    user_id = param \"id\"\n" +
		"    give \"Updated user [user_id]\"\n" +
		"\n" +
		"patch \"/users/[id]\"\n" +
		"    give json body as map\n" +
		"\n" +
		"delete \"/users/[id]\"\n" +
		"    give \"Deleted\"\n" +
		"\n" +
		"get \"/page\"\n" +
		"    give html \"<h1>Hi</h1>\"\n" +
		"\n" +
		"get \"/old\"\n" +
		"    redirect \"/login\"\n" +
		"\n" +
		"get \"/missing\"\n" +
		"    fail 404 \"Not found\"\n" +
		"\n" +
		"serve folder \"public\" at \"/static\"\n" +
		"start 8080\n"
	program := parseOK(t, source)

	before, ok := program.Statements[1].(*BeforeStatement)
	if !ok || len(before.Body) != 1 {
		t.Fatalf("before = %#v", program.Statements[1])
	}
	route, ok := program.Statements[2].(*RouteStatement)
	if !ok || route.Method != "get" || route.Path != "/" || len(route.Body) != 1 {
		t.Fatalf("root route = %#v", program.Statements[2])
	}
	users, ok := program.Statements[4].(*RouteStatement)
	if !ok || users.Method != "post" || users.Path != "/users" {
		t.Fatalf("post route = %#v", program.Statements[4])
	}
	wantNeeds := []NeedDecl{
		{Name: "name", TypeName: "text"},
		{Name: "age", TypeName: "number"},
		{Name: "score", TypeName: "decimal"},
		{Name: "active", TypeName: "bool"},
	}
	if len(users.Needs) != len(wantNeeds) {
		t.Fatalf("needs = %#v", users.Needs)
	}
	for i, want := range wantNeeds {
		if users.Needs[i].Name != want.Name || users.Needs[i].TypeName != want.TypeName {
			t.Errorf("needs[%d] = %#v, want %s %s", i, users.Needs[i], want.Name, want.TypeName)
		}
	}
	give, ok := users.Body[0].(*GiveStatement)
	if !ok || give.Status != 201 || give.Format != "" {
		t.Fatalf("give with status = %#v", users.Body[0])
	}
	patch, ok := program.Statements[6].(*RouteStatement)
	if !ok || patch.Method != "patch" {
		t.Fatalf("patch route = %#v", program.Statements[6])
	}
	giveJSON, ok := patch.Body[0].(*GiveStatement)
	if !ok || giveJSON.Format != "json" {
		t.Fatalf("give json = %#v", patch.Body[0])
	}
	body, ok := giveJSON.Value.(*WebHelperExpr)
	if !ok || body.Kind != "body" || body.BodyType == nil || body.BodyType.Name != "map" {
		t.Fatalf("body as map = %#v", giveJSON.Value)
	}
	page := program.Statements[8].(*RouteStatement)
	giveHTML, ok := page.Body[0].(*GiveStatement)
	if !ok || giveHTML.Format != "html" {
		t.Fatalf("give html = %#v", page.Body[0])
	}
	old := program.Statements[9].(*RouteStatement)
	if _, ok := old.Body[0].(*RedirectStatement); !ok {
		t.Fatalf("redirect = %#v", old.Body[0])
	}
	missing := program.Statements[10].(*RouteStatement)
	fail, ok := missing.Body[0].(*FailStatement)
	if !ok || fail.Status != 404 {
		t.Fatalf("fail 404 = %#v", missing.Body[0])
	}
	serve, ok := program.Statements[11].(*ServeStatement)
	if !ok {
		t.Fatalf("serve = %#v", program.Statements[11])
	}
	if folder, ok := serve.Folder.(*StringLiteral); !ok || folder.Parts[0].Text != "public" {
		t.Fatalf("serve folder = %#v", serve.Folder)
	}
	start, ok := program.Statements[12].(*StartStatement)
	if !ok {
		t.Fatalf("start = %#v", program.Statements[12])
	}
	if port, ok := start.Port.(*NumberLiteral); !ok || port.Literal != "8080" {
		t.Fatalf("start port = %#v", start.Port)
	}
}

// Request helpers and the give forms, inside route bodies.
func TestParseWebHelpersAndGiveForms(t *testing.T) {
	source := "use web\n" +
		"get \"/search\"\n" +
		"    term = query \"search\"\n" +
		"    token = header \"Authorization\"\n" +
		"    give \"[term] [token]\"\n" +
		"post \"/users\"\n" +
		"    user = body as User\n" +
		"    give user, status 201\n" +
		"post \"/many\"\n" +
		"    users = body as list of User\n" +
		"    give users\n" +
		"delete \"/users/[id]\"\n" +
		"    give status 204\n" +
		"start port\n"
	program := parseOK(t, source)
	search := program.Statements[1].(*RouteStatement)
	query := search.Body[0].(*AssignStatement).Value.(*WebHelperExpr)
	if query.Kind != "query" || query.Name != "search" {
		t.Fatalf("query helper = %#v", query)
	}
	header := search.Body[1].(*AssignStatement).Value.(*WebHelperExpr)
	if header.Kind != "header" || header.Name != "Authorization" {
		t.Fatalf("header helper = %#v", header)
	}
	post := program.Statements[2].(*RouteStatement)
	body := post.Body[0].(*AssignStatement).Value.(*WebHelperExpr)
	if body.Kind != "body" || body.BodyType.Name != "User" {
		t.Fatalf("body as User = %#v", body)
	}
	many := program.Statements[3].(*RouteStatement)
	listBody := many.Body[0].(*AssignStatement).Value.(*WebHelperExpr)
	if listBody.BodyType.Name != "list" || listBody.BodyType.Elem.Name != "User" {
		t.Fatalf("body as list of User = %#v", listBody.BodyType)
	}
	del := program.Statements[4].(*RouteStatement)
	give, ok := del.Body[0].(*GiveStatement)
	if !ok || give.Value != nil || give.Status != 204 {
		t.Fatalf("give status 204 = %#v", del.Body[0])
	}
	start := program.Statements[5].(*StartStatement)
	if port, ok := start.Port.(*Variable); !ok || port.Name != "port" {
		t.Fatalf("start port variable = %#v", start.Port)
	}
}

// The spec 3.10 concurrency program.
func TestParseConcurrency(t *testing.T) {
	source := "use time\n" +
		"background\n" +
		"    wait 2 seconds\n" +
		"    say \"Finished background job\"\n" +
		"\n" +
		"inbox = channel of text\n" +
		"background\n" +
		"    send \"Report ready\" to inbox\n" +
		"message = receive from inbox\n" +
		"say message\n" +
		"\n" +
		"try\n" +
		"    together\n" +
		"        say \"one\"\n" +
		"        say \"two\"\n" +
		"catch problem\n" +
		"    say \"Request failed: [problem]\"\n"
	program := parseOK(t, source)
	background, ok := program.Statements[1].(*BackgroundStatement)
	if !ok || len(background.Body) != 2 {
		t.Fatalf("background = %#v", program.Statements[1])
	}
	assign := program.Statements[2].(*AssignStatement)
	channel, ok := assign.Value.(*ChannelExpr)
	if !ok || channel.Elem.Name != "text" {
		t.Fatalf("channel of text = %#v", assign.Value)
	}
	second := program.Statements[3].(*BackgroundStatement)
	send, ok := second.Body[0].(*SendStatement)
	if !ok {
		t.Fatalf("send = %#v", second.Body[0])
	}
	if target, ok := send.Channel.(*Variable); !ok || target.Name != "inbox" {
		t.Fatalf("send channel = %#v", send.Channel)
	}
	receiveAssign := program.Statements[4].(*AssignStatement)
	receive, ok := receiveAssign.Value.(*ReceiveExpr)
	if !ok {
		t.Fatalf("receive = %#v", receiveAssign.Value)
	}
	if target, ok := receive.Channel.(*Variable); !ok || target.Name != "inbox" {
		t.Fatalf("receive channel = %#v", receive.Channel)
	}
	try := program.Statements[6].(*TryStatement)
	if _, ok := try.Body[0].(*TogetherStatement); !ok {
		t.Fatalf("together = %#v", try.Body[0])
	}
}

// Channel element types, and receive inside a bigger expression.
func TestParseChannelTypes(t *testing.T) {
	source := "numbers = channel of number\n" +
		"flags = channel of yes-no\n" +
		"todos = channel of list of Todo\n" +
		"total = receive from numbers + 1\n" +
		"say total\n"
	program := parseOK(t, source)
	flags := program.Statements[1].(*AssignStatement).Value.(*ChannelExpr)
	if flags.Elem.Name != "bool" {
		t.Fatalf("channel of yes-no elem = %#v", flags.Elem)
	}
	todos := program.Statements[2].(*AssignStatement).Value.(*ChannelExpr)
	if todos.Elem.Name != "list" || todos.Elem.Elem.Name != "Todo" {
		t.Fatalf("channel of list of Todo elem = %#v", todos.Elem)
	}
	total := program.Statements[3].(*AssignStatement).Value.(*Binary)
	if _, ok := total.Left.(*ReceiveExpr); !ok {
		t.Fatalf("receive + 1 left = %#v", total.Left)
	}
}

// Phase 5 words are contextual: programs that already use them as
// variable or task names keep parsing the same way.
func TestParsePhase5WordsStayNames(t *testing.T) {
	source := "background = 5\n" +
		"together = 6\n" +
		"channel = \"news\"\n" +
		"body = \"text\"\n" +
		"say \"[background] [together] [channel] [body]\"\n" +
		"\n" +
		"to redirect target text\n" +
		"    say target\n" +
		"\n" +
		"redirect \"home\"\n"
	program := parseOK(t, source)
	if assign, ok := program.Statements[0].(*AssignStatement); !ok || assign.Name != "background" {
		t.Fatalf("background assignment = %#v", program.Statements[0])
	}
	if assign, ok := program.Statements[2].(*AssignStatement); !ok || assign.Name != "channel" {
		t.Fatalf("channel assignment = %#v", program.Statements[2])
	}
	call := program.Statements[6].(*ExprStatement)
	if _, ok := call.Value.(*Call); !ok {
		t.Fatalf("redirect task call = %#v", call.Value)
	}
}

func TestParsePhase5ErrorsAreFriendly(t *testing.T) {
	cases := map[string]string{
		"get \"/users/[name + 1]\"\n    give \"hi\"\n":         "path value",
		"post \"/users\" needs\n    give \"hi\"\n":             "needs a name",
		"post \"/users\" needs age banana\n    give \"hi\"\n":  "needs type",
		"serve folder \"public\"\n":                            "word at",
		"before every banana\n    say \"hi\"\n":                "before every request",
		"get \"/\"\n    give \"hi\", status banana\n":          "status number",
		"inbox = channel of\n":                                 "type name",
		"message = receive from\n":                             "channel name",
		"send to inbox\n":                                      "value to send",
		"background\nsay \"hi\"\n":                             "indented block",
		"together\nsay \"hi\"\n":                               "indented block",
		"get \"/\"\n    id = param \"[which]\"\n    give id\n": "plain text",
	}
	for source, want := range cases {
		_, err := Parse("main.trx", source)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "Fix:") {
			t.Errorf("%q: err = %v, want it to mention %q and a Fix", source, err, want)
		}
	}
}
