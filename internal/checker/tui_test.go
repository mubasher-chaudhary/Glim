package checker

import (
	"strings"
	"testing"

	"github.com/mubasher-chaudhary/Tricks/internal/parser"
)

const tuiCheckProgram = `use tui

todos = [] of text
new_todo = ""
sure = no
percent = 40
rows = [["Ali", "16"]]

screen "Todo"
    title "My Todos"
    text "hello" in red bold
    box "Stats"
        text "3 items"
    row
        box "Left"
            text "a"
        box "Right"
            text "b"
    column
        text "one"
        text "two"
    list todos
    input "Add a todo" into new_todo
    confirm "Delete all?" into sure
    table "Name", "Age" from rows
    progress "Loading" value percent
    spinner "Working"
    footer "enter add - q quit"
    status "ready"

on key "enter"
    add new_todo to todos
    new_todo = ""

on select index, item
    new_todo = item

on submit value
    add value to todos

start screen
`

// The full TUI program checks. With no background, together
// or route work beside it, handlers and getters all run on
// the screen's one event loop, so no mutex is needed.
func TestCheckTUIProgramAndSharedState(t *testing.T) {
	info := checkInfo(t, tuiCheckProgram)
	if !info.HasTUI {
		t.Errorf("HasTUI = false")
	}
	if info.NeedsMutex || len(info.SharedVars) != 0 {
		t.Errorf("SharedVars = %v NeedsMutex = %v, want no shared state without concurrent work",
			info.SharedVars, info.NeedsMutex)
	}
}

// With background work touching the same state, handlers and
// getters lock against it, like routes do.
func TestCheckTUIBackgroundLocksHandlersAndGetters(t *testing.T) {
	source := "use tui\nuse time\ntodos = [] of text\nnew_todo = \"\"\n" +
		"background\n    wait 1 seconds\n    add \"later\" to todos\n" +
		"screen \"Todo\"\n    list todos\n    input \"Add\" into new_todo\n" +
		"on key \"enter\"\n    add new_todo to todos\nstart screen\n"
	info := checkInfo(t, source)
	if !info.SharedVars["todos"] || !info.NeedsMutex {
		t.Errorf("SharedVars = %v NeedsMutex = %v, want todos shared with a mutex",
			info.SharedVars, info.NeedsMutex)
	}
	handlers, getters := 0, 0
	for stmt, shared := range info.StatementShared {
		if !shared {
			continue
		}
		switch stmt.(type) {
		case *parser.HandlerStatement:
			handlers++
		case *parser.ComponentStatement:
			getters++
		}
	}
	if handlers != 1 || getters != 1 {
		t.Errorf("shared handlers = %d getters = %d, want 1 each", handlers, getters)
	}
}

// Background work touching an input-bound variable warns: the
// screen fills it without locking.
func TestCheckTUIBoundVarBackgroundWarning(t *testing.T) {
	source := "use tui\nuse time\nnew_todo = \"\"\n" +
		"background\n    wait 1 seconds\n    say new_todo\n" +
		"screen \"Todo\"\n    input \"Add\" into new_todo\nstart screen\n"
	info := checkInfo(t, source)
	found := false
	for _, warning := range info.Warnings {
		if strings.Contains(warning.What, "new_todo") &&
			strings.Contains(warning.What, "race the typing") {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %v, want a bound-variable race warning", info.Warnings)
	}
}

// A screen that touches no state needs no mutex.
func TestCheckTUIStatelessScreenHasNoMutex(t *testing.T) {
	info := checkInfo(t, "use tui\nscreen \"Hi\"\n    title \"Hello\"\n    footer \"q quit\"\nstart screen\n")
	if info.NeedsMutex {
		t.Errorf("NeedsMutex = true for a stateless screen")
	}
}

// use tui without the installed library is the friendly
// official-library error, like use web.
func TestCheckTUINotInstalled(t *testing.T) {
	program, err := parser.Parse("main.trx", "use tui\nscreen \"Hi\"\n    title \"Hello\"\nstart screen\n")
	if err != nil {
		t.Fatal(err)
	}
	_, err = Check("main.trx", "use tui\nscreen \"Hi\"\n    title \"Hello\"\nstart screen\n", program)
	if err == nil || !strings.Contains(err.Error(), "tui is an Official Tricks library") ||
		!strings.Contains(err.Error(), "tiki install tui") {
		t.Errorf("err = %v, want official-library install error", err)
	}
}

func TestCheckTUIErrors(t *testing.T) {
	head := "use tui\ntodos = [] of text\nnew_todo = \"\"\nsure = no\npercent = 40\nrows = [[\"Ali\"]]\n"
	screen := "screen \"Todo\"\n    title \"My Todos\"\n"
	for _, tc := range []struct{ source, want string }{
		// Structure: one screen, one start screen, in order.
		{head + screen + screen + "start screen\n", "exactly one screen"},
		{head + screen + "start screen\nstart screen\n", "already has a start screen"},
		{head + screen, "no start screen line"},
		{head + "start screen\n", "no screen to start"},
		{head + "on key \"enter\"\n    add new_todo to todos\n" + screen + "start screen\n", "no screen to handle"},
		{head + screen + "start screen\nsay \"late\"\n", "after start screen"},
		{head + screen + "on key \"enter\"\n    add new_todo to todos\non key \"enter\"\n    add new_todo to todos\nstart screen\n", "two on key"},
		{head + screen + "on select item\n    say item\nstart screen\n", "two inputs"},
		{head + screen + "on select a, b, c\n    say b\nstart screen\n", "two inputs"},
		{head + screen + "on submit\n    say \"x\"\nstart screen\n", "one input"},
		{head + screen + "on submit a, b\n    say a\nstart screen\n", "one input"},
		{head + screen + "on select index, index\n    say index\nstart screen\n", "twice"},
		// Components belong inside the screen, and must be real.
		{head + "title \"Loose\"\n" + screen + "start screen\n", "outside the screen"},
		{head + "screen \"Todo\"\n    banana \"split\"\nstart screen\n", "not a TUI component"},
		{head + "screen \"Todo\"\n    titel \"My Todos\"\nstart screen\n", "Did you mean title"},
		{head + "screen \"Todo\"\n    count = 5\nstart screen\n", "not a TUI component"},
		// Component argument types are strict.
		{head + "screen \"Todo\"\n    title 5\nstart screen\n", "title needs its words as text"},
		{head + "screen \"Todo\"\n    list new_todo\nstart screen\n", "list shows a list of text"},
		{head + "screen \"Todo\"\n    list [1, 2]\nstart screen\n", "list shows a list of text"},
		{head + "screen \"Todo\"\n    input 5 into new_todo\nstart screen\n", "input needs its prompt as text"},
		{head + "screen \"Todo\"\n    input \"Add\" into percent\nstart screen\n", "fills a text variable"},
		{head + "screen \"Todo\"\n    confirm \"Sure?\" into new_todo\nstart screen\n", "fills a yes-no variable"},
		{head + "screen \"Todo\"\n    input \"Add\" into missing\nstart screen\n", "not created above the screen"},
		{head + "screen \"Todo\"\n    input \"Add\" into todos[1]\nstart screen\n", "plain variable name"},
		{head + "screen \"Todo\"\n    table \"Name\" from todos\nstart screen\n", "list of lists of text"},
		{head + "screen \"Todo\"\n    progress \"Loading\" value new_todo\nstart screen\n", "needs a number"},
		{head + "screen \"Todo\"\n    row \"wide\"\n        text \"a\"\nstart screen\n", "takes no value"},
		// Styles: known colours and words, text components only.
		{head + "screen \"Todo\"\n    text \"hi\" in pink\nstart screen\n", "don't know the colour"},
		{head + "screen \"Todo\"\n    text \"hi\" in red sparkly\nstart screen\n", "don't know the style word"},
		{head + "screen \"Todo\"\n    text \"hi\" in bold\nstart screen\n", "no colour"},
		{head + "screen \"Todo\"\n    text \"hi\" in red blue\nstart screen\n", "two colours"},
		{head + "screen \"Todo\"\n    list todos in red\nstart screen\n", "cannot be styled"},
		// Handlers: no give, fail or say; failures handled inside.
		{head + screen + "on key \"enter\"\n    give todos\nstart screen\n", "no caller"},
		{head + screen + "on key \"enter\"\n    fail \"boom\"\nstart screen\n", "no caller to hand the failure to"},
		{head + screen + "on key \"enter\"\n    say \"hi\"\nstart screen\n", "corrupt the display"},
		{head + screen + "on submit value\n    say value\nstart screen\n", "corrupt the display"},
		// The screen needs use tui.
		{"screen \"Todo\"\n    title \"x\"\nstart screen\n", "needs the tui library"},
		{head + screen + "start 8080\n", "needs the web library"},
	} {
		checkErr(t, tc.source, tc.want)
	}
}

// say inside a handler is an error, but the same handler
// changing state the screen shows is the intended shape; a
// background block updating progress state locks against the
// getter and warns like other shared changes.
func TestCheckTUIBackgroundSharedWarning(t *testing.T) {
	source := "use tui\npercent = 0\n" +
		"background\n    wait 1 seconds\n    percent = 100\n" +
		"screen \"Load\"\n    progress \"Loading\" value percent\nstart screen\n"
	// wait needs use time; keep this program self-contained.
	source = strings.Replace(source, "use tui\n", "use tui\nuse time\n", 1)
	info := checkInfo(t, source)
	if !info.SharedVars["percent"] || !info.NeedsMutex {
		t.Errorf("SharedVars = %v NeedsMutex = %v, want percent shared",
			info.SharedVars, info.NeedsMutex)
	}
	found := false
	for _, warning := range info.Warnings {
		if strings.Contains(warning.What, "percent") {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %v, want a shared-change warning naming percent", info.Warnings)
	}
}

// Box sizing: box "Left" width 30 height 10. Width is a
// percent of the available width, height total card lines.
func TestCheckTUIBoxSize(t *testing.T) {
	owner := "use tui\n\nscreen \"Panel\"\n    row\n        box \"Left\" width 30\n            text \"\"\n        box \"Right\" width 70\n            text \"\"\n    footer \"q quit\"\n\nstart screen\n"
	checkInfo(t, owner)
	checkInfo(t, "use tui\nscreen \"P\"\n    box \"A\" height 10\n        text \"x\"\n    box \"B\" width 50 height 5\n        text \"y\"\nstart screen\n")
	// Remainder sharing: one sized, one not, is fine.
	checkInfo(t, "use tui\nscreen \"P\"\n    row\n        box \"A\" width 30\n            text \"x\"\n        box \"B\"\n            text \"y\"\nstart screen\n")
	for _, tc := range []struct{ source, want string }{
		{"use tui\nscreen \"P\"\n    box \"A\" width 0\n        text \"x\"\nstart screen\n", "not a percent"},
		{"use tui\nscreen \"P\"\n    box \"A\" width 101\n        text \"x\"\nstart screen\n", "not a percent"},
		{"use tui\nscreen \"P\"\n    box \"A\" width -5\n        text \"x\"\nstart screen\n", "not a percent"},
		{"use tui\nscreen \"P\"\n    box \"A\" width \"30\"\n        text \"x\"\nstart screen\n", "plain whole number"},
		{"use tui\nscreen \"P\"\n    box \"A\" width 30.5\n        text \"x\"\nstart screen\n", "plain whole number"},
		{"use tui\nw = 30\nscreen \"P\"\n    box \"A\" width w\n        text \"x\"\nstart screen\n", "plain whole number"},
		{"use tui\nscreen \"P\"\n    box \"A\" height 0\n        text \"x\"\nstart screen\n", "too short for a card"},
		{"use tui\nscreen \"P\"\n    box \"A\" height 2\n        text \"x\"\nstart screen\n", "too short for a card"},
		{"use tui\nscreen \"P\"\n    row\n        box \"A\" width 60\n            text \"x\"\n        box \"B\" width 60\n            text \"y\"\nstart screen\n", "more than 100 percent"},
		{"use tui\nscreen \"P\"\n    text \"x\" width 30\nstart screen\n", "Only a box"},
	} {
		checkErr(t, tc.source, tc.want)
	}
}

// Screen name optional and not a heading; footer optional;
// box in/bg styling checked.
func TestCheckTUIScreenOptionalAndBoxStyle(t *testing.T) {
	// No screen name, no footer: the owner's panel.
	checkInfo(t, "use tui\n\nscreen\n    row\n        box \"Left\" width 20 height 80 in cyan bg blue\n            text \"\"\n        box \"Right\" width 30 height 80\n            text \"\"\n\nstart screen\n")
	// Named screen still fine (name is app name only).
	checkInfo(t, "use tui\nscreen \"Panel\"\n    title \"Hi\"\nstart screen\n")
	// bg alone and in with style words.
	checkInfo(t, "use tui\nscreen\n    box \"A\" bg blue\n        text \"x\"\n    box \"B\" in red bold bg gray\n        text \"y\"\nstart screen\n")
	for _, tc := range []struct{ source, want string }{
		{"use tui\nscreen\n    box \"A\" in pink\n        text \"x\"\nstart screen\n", "don't know the colour"},
		{"use tui\nscreen\n    box \"A\" bg pink\n        text \"x\"\nstart screen\n", "background colour"},
		{"use tui\nscreen\n    text \"x\" bg blue\nstart screen\n", "Only a box"},
		{"use tui\nscreen\n    list items in red\nstart screen\n", "cannot be styled"},
	} {
		checkErr(t, tc.source, tc.want)
	}
}

// The owner's exact sidebar program checks clean; misuse of
// height full / no border / bg black is a checker error.
func TestCheckTUIBorderlessSidebar(t *testing.T) {
	checkInfo(t, "use tui\n\nscreen\n    row\n        box \"\" width 25 height full bg gray no border\n            text \"\"\n        box \"\" width 75 height full bg black no border\n            text \"\"\n\nstart screen\n")
	// Borderless with a fixed small height is fine (min 1).
	checkInfo(t, "use tui\nscreen\n    box \"\" height 1 bg gray no border\n        text \"x\"\nstart screen\n")
	for _, tc := range []struct{ source, want string }{
		{"use tui\nscreen\n    text \"x\" height full\nstart screen\n", "Only a box"},
		{"use tui\nscreen\n    text \"x\" no border\nstart screen\n", "Only a box"},
		{"use tui\nscreen\n    box \"Menu\" bg gray no border\n        text \"x\"\nstart screen\n", "title would never be shown"},
		{"use tui\nscreen\n    box \"\" in cyan bg gray no border\n        text \"x\"\nstart screen\n", "nothing for in to colour"},
		{"use tui\nscreen\n    box \"\" height 0 bg gray no border\n        text \"x\"\nstart screen\n", "at least height 1"},
		{"use tui\nscreen\n    box \"\" bg pink no border\n        text \"x\"\nstart screen\n", "background colour"},
	} {
		checkErr(t, tc.source, tc.want)
	}
}

// The new components check in their exact shapes: theme first,
// live text, choose/checkboxes/textarea, tabs/tab, form fields,
// modal/toast at the top of the screen, log, divider, spacer,
// badge, hex colours, and the full box tail.
func TestCheckTUINewComponents(t *testing.T) {
	checkInfo(t, `use tui

colours = ["red", "blue"]
toppings = ["cheese"]
picked = ""
chosen = [] of text
notes = ""
name = ""
agreed = no
message = ""
show_modal = no
messages = [] of text
greeting = "hello"
count = 3

screen "App"
    theme dark
    title greeting align center in #ff8800 bold
    text "Count: [count]" align center
    badge "NEW" align right in green
    badge greeting in #00aa88
    divider
    divider in gray
    spacer
    spacer 20
    choose colours into picked
    checkboxes toppings into chosen
    textarea "Write your notes" into notes
    log messages
    tabs
        tab "Home"
            text "Welcome"
            choose colours into picked
        tab "Settings"
            text "Options"
    form "Sign up"
        input "Your name" into name
        textarea "About you" into notes
        confirm "Agree?" into agreed
    box "Stats" width 50 height 10 padding 0 margin 10 align center border rounded in cyan bg #171717
        text "3 items"
    box "Plain" padding 2 border double
        text "x"
    box "" margin 1 bg gray no border
        text "x"
    modal "Delete all?" when show_modal
        text "This cannot be undone."
        confirm "Really delete?" into agreed
    toast message
    footer "q quit" align left
    status greeting align center in #ff8800

on key "enter"
    message = "saved"
    greeting = "hi again"
    show_modal = yes

start screen
`)
	// Every theme word, and no theme at all.
	for _, theme := range []string{"dark", "light", "plain"} {
		checkInfo(t, "use tui\nscreen\n    theme "+theme+"\n    title \"Hi\"\nstart screen\n")
	}
	checkInfo(t, "use tui\nscreen\n    title \"Hi\"\nstart screen\n")
	// Align on every component that takes it; every border kind.
	checkInfo(t, "use tui\nscreen\n    title \"t\" align left\n    text \"x\" align center\n    badge \"b\" align right\n    footer \"f\" align center\n    status \"s\" align right\n    box \"B\" align center border normal\n        text \"x\"\n    box \"C\" border thick\n        text \"x\"\nstart screen\n")
}

func TestCheckTUINewComponentErrors(t *testing.T) {
	head := "use tui\ncolours = [\"red\"]\npicked = \"\"\nchosen = [] of text\nnotes = \"\"\nmessage = \"\"\nshow_modal = no\ncount = 3\n"
	for _, tc := range []struct{ source, want string }{
		// Theme: first line in the screen, once, known word.
		{head + "screen\n    title \"Hi\"\n    theme dark\nstart screen\n", "first line in the screen"},
		{head + "screen\n    theme dark\n    theme light\n    title \"Hi\"\nstart screen\n", "written once"},
		{head + "screen\n    theme blue\n    title \"Hi\"\nstart screen\n", "don't know the theme"},
		{head + "screen\n    theme drak\n    title \"Hi\"\nstart screen\n", "Did you mean theme dark"},
		{head + "screen\n    box \"B\"\n        theme dark\nstart screen\n", "first line in the screen"},
		{head + "screen\n    theme dark\nstart screen\n", "only names a theme"},
		{head + "theme dark\nscreen\n    title \"Hi\"\nstart screen\n", "outside the screen"},
		// Nesting: tabs holds only tab, form only fields,
		// modal/toast at the top of the screen, tab in tabs.
		{head + "screen\n    tabs\n        text \"Welcome\"\nstart screen\n", "tabs holds only tab"},
		{head + "screen\n    form \"Sign up\"\n        text \"Welcome\"\nstart screen\n", "form holds only input, textarea and confirm"},
		{head + "screen\n    form \"Sign up\"\n        list colours\nstart screen\n", "form holds only"},
		{head + "screen\n    tab \"Home\"\n        text \"Welcome\"\nstart screen\n", "only lives inside a tabs"},
		{head + "screen\n    box \"B\"\n        modal \"Delete?\" when show_modal\n            text \"x\"\nstart screen\n", "top level of the screen"},
		{head + "screen\n    row\n        toast message\nstart screen\n", "top level of the screen"},
		{head + "screen\n    modal \"Delete?\" when show_modal\n        toast message\nstart screen\n", "top level of the screen"},
		// Types: choose/checkboxes/textarea/log/badge/divider/spacer.
		{head + "screen\n    choose picked into picked\nstart screen\n", "choose shows a list of text"},
		{head + "screen\n    choose colours into chosen\nstart screen\n", "choose fills a text variable"},
		{head + "screen\n    checkboxes colours into picked\nstart screen\n", "checkboxes fills a list of text variable"},
		{head + "screen\n    checkboxes picked into chosen\nstart screen\n", "checkboxes shows a list of text"},
		{head + "screen\n    textarea 5 into notes\nstart screen\n", "textarea needs its prompt as text"},
		{head + "screen\n    textarea \"Notes\" into chosen\nstart screen\n", "textarea fills a text variable"},
		{head + "screen\n    textarea \"Notes\" into missing\nstart screen\n", "not created above the screen"},
		{head + "screen\n    log picked\nstart screen\n", "log shows a list of text"},
		{head + "screen\n    badge 5\nstart screen\n", "badge needs its words as text"},
		{head + "screen\n    divider \"line\"\nstart screen\n", "divider takes no value"},
		{head + "screen\n    spacer 0\nstart screen\n", "spacer 0 is outside"},
		{head + "screen\n    spacer 21\nstart screen\n", "spacer 21 is outside"},
		{head + "screen\n    spacer -1\nstart screen\n", "spacer -1 is outside"},
		{head + "screen\n    spacer count\nstart screen\n", "plain whole number"},
		{head + "screen\n    spacer \"2\"\nstart screen\n", "plain whole number"},
		// Modal when / toast: plain top-level variables only.
		{head + "screen\n    modal \"Delete?\" when message\n        text \"x\"\nstart screen\n", "modal uses a yes-no variable"},
		{head + "screen\n    modal \"Delete?\" when yes\n        text \"x\"\nstart screen\n", "plain yes-no variable"},
		{head + "screen\n    modal \"Delete?\" when missing\n        text \"x\"\nstart screen\n", "not created above the screen"},
		{head + "screen\n    modal 5 when show_modal\n        text \"x\"\nstart screen\n", "modal needs its title as text"},
		{head + "screen\n    toast \"saved\"\nstart screen\n", "plain text variable"},
		{head + "screen\n    toast count\nstart screen\n", "toast uses a text variable"},
		{head + "screen\n    toast missing\nstart screen\n", "not created above the screen"},
		// Box tails: ranges, align/border words and kinds.
		{head + "screen\n    box \"B\" padding 11\n        text \"x\"\nstart screen\n", "padding 11 is outside"},
		{head + "screen\n    box \"B\" padding -1\n        text \"x\"\nstart screen\n", "padding -1 is outside"},
		{head + "screen\n    box \"B\" margin 11\n        text \"x\"\nstart screen\n", "margin 11 is outside"},
		{head + "screen\n    box \"B\" padding count\n        text \"x\"\nstart screen\n", "plain whole number"},
		{head + "screen\n    text \"x\" padding 2\nstart screen\n", "Only a box"},
		{head + "screen\n    text \"x\" align middle\nstart screen\n", "don't know the align"},
		{head + "screen\n    list colours align center\nstart screen\n", "take align"},
		{head + "screen\n    spinner \"Working\" align center\nstart screen\n", "take align"},
		{head + "screen\n    divider align center\nstart screen\n", "take align"},
		{head + "screen\n    box \"B\" border wavy\n        text \"x\"\nstart screen\n", "don't know the border kind"},
		{head + "screen\n    box \"B\" border round\n        text \"x\"\nstart screen\n", "Did you mean border rounded"},
		{head + "screen\n    text \"x\" border rounded\nstart screen\n", "Only a box"},
		{head + "screen\n    box \"B\" border rounded no border\n        text \"x\"\nstart screen\n", "both border rounded and no border"},
		// Styles: new styled kinds, unstyled kinds, hex colours.
		{head + "screen\n    choose colours into picked in red\nstart screen\n", "cannot be styled"},
		{head + "screen\n    log colours in red\nstart screen\n", "cannot be styled"},
		{head + "screen\n    toast message in red\nstart screen\n", "cannot be styled"},
		{head + "screen\n    text \"x\" in red #ff8800\nstart screen\n", "two colours"},
		{head + "screen\n    text \"x\" in #ff8800 blue\nstart screen\n", "two colours"},
		// Unknown components suggest the new names too.
		{head + "screen\n    choos colours into picked\nstart screen\n", "Did you mean choose"},
		{head + "screen\n    textare \"Notes\" into notes\nstart screen\n", "Did you mean textarea"},
		{head + "screen\n    modl \"Delete?\" when show_modal\n        text \"x\"\nstart screen\n", "Did you mean modal"},
		{head + "screen\n    badg \"NEW\"\nstart screen\n", "Did you mean badge"},
		{head + "screen\n    dividr\nstart screen\n", "Did you mean divider"},
		{head + "screen\n    spacr 2\nstart screen\n", "Did you mean spacer"},
		{head + "screen\n    them dark\n    title \"Hi\"\nstart screen\n", "Did you mean theme"},
	} {
		checkErr(t, tc.source, tc.want)
	}
}

// High-level components check: every variant shape.
func TestCheckTUIHighLevelComponents(t *testing.T) {
	checkInfo(t, `use tui

messages = ["user: hi", "ai: hello"]
message = ""
path = "~/todo-tui"
tokens = "7,956 tokens"

screen
    theme dark
    row
        column
            chat messages accent #5c8aff bg #171717
            prompt "Ask anything..." into message height 5 accent #5c8aff bg #171717
                meta "Build"
        sidebar right width 30 bg #111111
            section "Context"
            item tokens
            item "Figma" value "Connected" dot green
            item "GitHub" value "Offline" dot #ff8800
    statusbar left path right "ctrl+p commands" bg #111111

on key "enter"
    add "user: [message]" to messages
    message = ""

start screen
`)
	// Left sidebar, no side, prompt without meta, one-sided
	// statusbar, named colours.
	checkInfo(t, "use tui\nmessage = \"\"\nscreen\n    sidebar left width 25 bg gray\n        item \"x\"\n    sidebar\n        section \"S\"\n    prompt \"type here...\" into message accent blue\n    statusbar right \"q quit\"\nstart screen\n")
}

func TestCheckTUIHighLevelErrors(t *testing.T) {
	head := "use tui\nmessages = [] of text\nmessage = \"\"\ncount = 3\n"
	for _, tc := range []struct{ source, want string }{
		{head + "screen\n    sidebar middle width 30\n        item \"x\"\nstart screen\n", "don't know the sidebar side"},
		{head + "screen\n    sidebar rihgt width 30\n        item \"x\"\nstart screen\n", "Did you mean sidebar right"},
		{head + "screen\n    sidebar right width 0\n        item \"x\"\nstart screen\n", "width 0 is not a percent"},
		{head + "screen\n    sidebar right width 101\n        item \"x\"\nstart screen\n", "width 101 is not a percent"},
		{head + "screen\n    sidebar right height 10\n        item \"x\"\nstart screen\n", "always fills the available height"},
		{head + "screen\n    sidebar right padding 2\n        item \"x\"\nstart screen\n", "built-in spacing"},
		{head + "screen\n    sidebar right bg banana\n        item \"x\"\nstart screen\n", "don't know the background colour"},
		{head + "screen\n    sidebar right\n        text \"x\"\nstart screen\n", "holds only section and item"},
		{head + "screen\n    section \"Context\"\nstart screen\n", "only lives inside a sidebar"},
		{head + "screen\n    item \"x\"\nstart screen\n", "only lives inside a sidebar"},
		{head + "screen\n    sidebar right\n        item 5\nstart screen\n", "item needs its label as text"},
		{head + "screen\n    sidebar right\n        item \"x\" value 5\nstart screen\n", "item value needs its words as text"},
		{head + "screen\n    sidebar right\n        item \"x\" value \"y\" dot banana\nstart screen\n", "don't know the dot colour"},
		{head + "screen\n    sidebar right\n        section 5\nstart screen\n", "section needs its words as text"},
		{head + "screen\n    prompt 5 into message\nstart screen\n", "prompt needs its placeholder as text"},
		{head + "screen\n    prompt \"x\" into messages\nstart screen\n", "prompt fills a text variable"},
		{head + "screen\n    prompt \"x\" into missing\nstart screen\n", "not created above the screen"},
		{head + "screen\n    prompt \"x\" into message height 2\nstart screen\n", "outside the prompt size range"},
		{head + "screen\n    prompt \"x\" into message height 13\nstart screen\n", "outside the prompt size range"},
		{head + "screen\n    prompt \"x\" into message height full\nstart screen\n", "minimum total lines"},
		{head + "screen\n    prompt \"x\" into message accent banana\nstart screen\n", "don't know the accent colour"},
		{head + "screen\n    prompt \"x\" into message\n        meta \"a\"\n        meta \"b\"\nstart screen\n", "only one meta line"},
		{head + "screen\n    prompt \"x\" into message\n        text \"a\"\nstart screen\n", "holds only one meta line"},
		{head + "screen\n    meta \"Build\"\nstart screen\n", "only lives inside a prompt"},
		{head + "screen\n    chat message\nstart screen\n", "chat shows a list of text"},
		{head + "screen\n    chat messages accent banana\nstart screen\n", "don't know the accent colour"},
		{head + "screen\n    chat messages width 50\nstart screen\n", "takes width"},
		{head + "screen\n    statusbar left 5\nstart screen\n", "statusbar left needs its words as text"},
		{head + "screen\n    statusbar right 5\nstart screen\n", "statusbar right needs its words as text"},
		{head + "screen\n    statusbar left \"x\" bg banana\nstart screen\n", "don't know the background colour"},
		{head + "screen\n    text \"x\" accent blue\nstart screen\n", "Only a prompt, chat or message takes an accent"},
		{head + "screen\n    text \"x\" bg blue\nstart screen\n", "takes a bg background colour"},
		{head + "screen\n    form \"F\"\n        prompt \"x\" into message\nstart screen\n", "form holds only"},
		{head + "screen\n    sidebr right\n        item \"x\"\nstart screen\n", "Did you mean sidebar"},
		{head + "screen\n    promt \"x\" into message\nstart screen\n", "Did you mean prompt"},
		{head + "screen\n    statusba left \"x\"\nstart screen\n", "Did you mean statusbar"},
	} {
		checkErr(t, tc.source, tc.want)
	}
}
