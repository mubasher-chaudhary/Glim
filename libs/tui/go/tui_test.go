package tui

import (
	"fmt"
	"strings"
	"testing"
)

func mustContain(t *testing.T, s string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			t.Errorf("render missing %q:\n%s", sub, s)
		}
	}
}

func TestRenderTitleItemsFooter(t *testing.T) {
	todos := []string{"buy milk", "write code"}
	app := NewApp("Todo")
	app.Add(
		Title("My Todos"),
		List(func() []string { return todos }),
		Footer("enter add - q quit"),
	)
	out := app.Render(40, 10)
	mustContain(t, out, "My Todos", "> buy milk", "write code", "enter add - q quit")
	lines := strings.Split(out, "\n")
	if len(lines) != 10 {
		t.Fatalf("want 10 lines, got %d", len(lines))
	}
	if !strings.Contains(lines[9], "q quit") {
		t.Errorf("footer not pinned to bottom: %q", lines[9])
	}
	// The app name is the window title only, never displayed;
	// the title component is the heading, on the first line.
	if !strings.Contains(lines[0], "My Todos") {
		t.Errorf("title not at top: %q", lines[0])
	}
}

func TestListSelectionAndOnSelect(t *testing.T) {
	items := []string{"a", "b", "c"}
	list := List(func() []string { return items })
	app := NewApp("x")
	app.Add(list)
	var gotIdx int
	var gotItem string
	app.OnSelect(func(i int, item string) { gotIdx, gotItem = i, item })

	app.HandleKey("down")
	app.HandleKey("down")
	if list.Selected() != 2 || list.SelectedItem() != "c" {
		t.Fatalf("selected=%d item=%q", list.Selected(), list.SelectedItem())
	}
	app.HandleKey("down") // clamps at end
	if list.Selected() != 2 {
		t.Fatalf("selection ran past end: %d", list.Selected())
	}
	app.HandleKey("k") // vim up
	if list.Selected() != 1 {
		t.Fatalf("k did not move up: %d", list.Selected())
	}
	app.HandleKey("j")
	app.HandleKey("up")
	app.HandleKey("enter")
	if gotIdx != 1 || gotItem != "b" {
		t.Fatalf("OnSelect got (%d,%q)", gotIdx, gotItem)
	}
}

func TestListScrolling(t *testing.T) {
	items := make([]string, 50)
	for i := range items {
		items[i] = fmt.Sprintf("item-%02d", i)
	}
	app := NewApp("x")
	app.Add(List(func() []string { return items }))
	for i := 0; i < 30; i++ {
		app.HandleKey("down")
	}
	out := app.Render(30, 8) // title + 7 rows
	mustContain(t, out, "> item-30")
	if strings.Contains(out, "item-00") {
		t.Errorf("list did not scroll:\n%s", out)
	}
}

func TestInputTypingBackspaceSubmit(t *testing.T) {
	value := ""
	app := NewApp("x")
	app.Add(Input("Name", &value))
	var submitted string
	app.OnSubmit(func(v string) { submitted = v })

	for _, k := range []string{"h", "i", "space", "q"} { // q types, no quit
		if app.HandleKey(k) {
			t.Fatalf("quit while typing %q", k)
		}
	}
	if value != "hi q" {
		t.Fatalf("value=%q", value)
	}
	app.HandleKey("backspace")
	app.HandleKey("left")
	app.HandleKey("X")
	if value != "hiX " {
		t.Fatalf("after edit value=%q", value)
	}
	app.HandleKey("enter")
	if submitted != "hiX " {
		t.Fatalf("submitted=%q", submitted)
	}
	mustContain(t, app.Render(40, 5), "Name: ", "hiX")
}

func TestConfirmToggleAndSubmit(t *testing.T) {
	value := false
	app := NewApp("x")
	app.Add(Confirm("Sure?", &value))
	var submitted string
	app.OnSubmit(func(v string) { submitted = v })

	mustContain(t, app.Render(40, 5), "Sure?", "[no]")
	app.HandleKey("right")
	if !value {
		t.Fatal("right did not toggle to yes")
	}
	mustContain(t, app.Render(40, 5), "[yes]")
	app.HandleKey("n")
	if value {
		t.Fatal("n did not set no")
	}
	app.HandleKey("y")
	app.HandleKey("enter")
	if submitted != "yes" || !value {
		t.Fatalf("submitted=%q value=%v", submitted, value)
	}
}

func TestQuitKeys(t *testing.T) {
	// q quits when a list is focused.
	app := NewApp("x")
	app.Add(List(func() []string { return []string{"a"} }))
	if !app.HandleKey("q") {
		t.Fatal("q should quit with list focused")
	}
	// q types when input focused; esc always quits.
	value := ""
	app2 := NewApp("x")
	app2.Add(Input("In", &value))
	if app2.HandleKey("q") || value != "q" {
		t.Fatalf("q should type into input, value=%q", value)
	}
	if !app2.HandleKey("esc") {
		t.Fatal("esc should always quit")
	}
	// ctrl+c always quits, OnKey still fires, q handler fires then quits.
	app3 := NewApp("x")
	app3.Add(List(func() []string { return []string{"a"} }))
	fired := []string{}
	app3.OnKey("q", func() { fired = append(fired, "q") })
	app3.OnKey("ctrl+c", func() { fired = append(fired, "ctrl+c") })
	if !app3.HandleKey("q") || len(fired) != 1 {
		t.Fatalf("q handler+quit: fired=%v", fired)
	}
	if !app3.HandleKey("ctrl+c") || len(fired) != 2 {
		t.Fatalf("ctrl+c handler+quit: fired=%v", fired)
	}
}

func TestTabFocusCycleNested(t *testing.T) {
	value := ""
	list := List(func() []string { return []string{"a", "b"} })
	app := NewApp("x")
	app.Add(Box("Panel", Column(list, Input("Add", &value))))
	// Input focused first, so typing works immediately.
	app.HandleKey("z")
	if value != "z" {
		t.Fatalf("input should start focused, value=%q", value)
	}
	app.HandleKey("tab") // wraps -> list
	app.HandleKey("down")
	if list.Selected() != 1 {
		t.Fatal("tab should focus list")
	}
	app.HandleKey("tab") // -> input again
	app.HandleKey("y")
	if value != "zy" {
		t.Fatalf("tab should wrap back to input, value=%q", value)
	}
	app.HandleKey("shift+tab") // -> list
	app.HandleKey("up")
	if list.Selected() != 0 {
		t.Fatal("shift+tab should focus list")
	}
}

func TestOnKeyWithBuiltinsTodoPattern(t *testing.T) {
	todos := []string{"one"}
	newTodo := ""
	app := NewApp("Todo")
	app.Add(
		List(func() []string { return todos }),
		Input("Add a todo", &newTodo),
	)
	app.OnKey("enter", func() {
		if newTodo != "" {
			todos = append(todos, newTodo)
			newTodo = ""
		}
	})
	app.OnKey("d", func() {
		// delete selected (list focused in this part of the test)
		if len(todos) > 0 {
			todos = todos[1:]
		}
	})
	// Input starts focused; typing d must not delete.
	for _, k := range []string{"d", "o", "n", "e"} {
		app.HandleKey(k)
	}
	if len(todos) != 1 || newTodo != "done" {
		t.Fatalf("typing: todos=%v new=%q", todos, newTodo)
	}
	app.HandleKey("enter") // OnKey enter adds from input
	if len(todos) != 2 || todos[1] != "done" || newTodo != "" {
		t.Fatalf("after enter: todos=%v new=%q", todos, newTodo)
	}
	// Tab to list; d deletes.
	app.HandleKey("tab")
	app.HandleKey("d")
	if len(todos) != 1 || todos[0] != "done" {
		t.Fatalf("after d: todos=%v", todos)
	}
}

func TestTableRenderAndScroll(t *testing.T) {
	rows := make([][]string, 30)
	for i := range rows {
		rows[i] = []string{fmt.Sprintf("name-%02d", i), fmt.Sprintf("%d", i*10)}
	}
	table := Table([]string{"Name", "Score"}, func() [][]string { return rows })
	app := NewApp("Scores")
	app.Add(table)
	out := app.Render(40, 10)
	mustContain(t, out, "Name", "Score", "> name-00", "name-01")
	for i := 0; i < 20; i++ {
		app.HandleKey("down")
	}
	if table.Selected() != 20 {
		t.Fatalf("selected=%d", table.Selected())
	}
	out = app.Render(40, 10)
	mustContain(t, out, "> name-20", "Name") // header stays
	if strings.Contains(out, "name-00") {
		t.Errorf("table did not scroll:\n%s", out)
	}
}

func TestBoxRowColumnLayout(t *testing.T) {
	app := NewApp("Layout")
	app.Add(
		Box("Panel", Text("inside box")),
		Row(Text("left side"), Text("right side")),
		Column(Text("col one"), Text("col two")),
		StatusBar("ready"),
	)
	out := app.Render(40, 14)
	mustContain(t, out, "┌", "Panel", "inside box", "└", "left side", "right side", "col one", "col two", "ready")
	lines := strings.Split(out, "\n")
	if !strings.Contains(lines[len(lines)-1], "ready") {
		t.Errorf("status bar not pinned: %q", lines[len(lines)-1])
	}
	for _, l := range lines {
		if strings.Contains(l, "left side") && !strings.Contains(l, "right side") {
			t.Errorf("row children not side by side: %q", l)
		}
	}
}

func TestProgressClampAndSpinner(t *testing.T) {
	v := 150.0
	app := NewApp("x")
	app.Add(
		Progress("Load", func() float64 { return v }),
		Spinner("working"),
	)
	out := app.Render(40, 6)
	mustContain(t, out, "Load", "100%", "working")
	v = -20
	mustContain(t, app.Render(40, 6), "0%")
	v = 42
	mustContain(t, app.Render(40, 6), "42%")
}

func TestTinySizeNoPanic(t *testing.T) {
	value := "some long input value here"
	yes := true
	app := NewApp("A very long application name that will not fit")
	app.Add(
		Title("Title text that wraps a lot"),
		Box("Box", List(func() []string { return []string{"one", "two", "three"} })),
		Row(Text("left"), Text("right")),
		Table([]string{"A", "B"}, func() [][]string { return [][]string{{"1", "2"}} }),
		Input("Prompt", &value),
		Confirm("Ok?", &yes),
		Progress("P", func() float64 { return 50 }),
		Spinner("s"),
		Footer("footer text here"),
	)
	for _, size := range [][2]int{{20, 5}, {10, 3}, {5, 2}, {1, 1}, {0, 0}, {80, 24}} {
		out := app.Render(size[0], size[1])
		if size[1] > 0 && len(strings.Split(out, "\n")) != size[1] {
			t.Errorf("size %v: want %d lines:\n%s", size, size[1], out)
		}
	}
	app.HandleKey("down")
	app.HandleKey("tab")
	app.HandleKey("x")
}

func TestStyledUnknownWordSafe(t *testing.T) {
	app := NewApp("x")
	app.Add(
		Styled(Text("hello"), "red bold sparkly-unknown"),
		Styled(Text("world"), ""),
		Styled(List(func() []string { return []string{"item"} }), "cyan underline"),
	)
	mustContain(t, app.Render(40, 8), "hello", "world", "item")
	// Styled interactive stays focusable.
	app.HandleKey("down") // only one item; must not panic
}

func TestEmptyComponents(t *testing.T) {
	app := NewApp("")
	app.Add(
		List(func() []string { return nil }),
		Table([]string{"H"}, func() [][]string { return nil }),
	)
	out := app.Render(30, 8)
	mustContain(t, out, "(nothing yet)", "H")
	app.HandleKey("down")
	app.HandleKey("enter") // no panic, no select
	if !app.HandleKey("q") {
		t.Fatal("q should quit")
	}
}

// Regression (owner Windows test): with list + input on screen,
// typing must land in the input immediately and render visibly,
// and an empty list must not push the input down the screen.
func TestTypingVisibleAndCompactLayout(t *testing.T) {
	todos := []string{}
	newTodo := ""
	app := NewApp("todo-tui")
	app.Add(
		Title("Hello from todo-tui!"),
		List(func() []string { return todos }),
		Input("Add a todo", &newTodo),
		Footer("enter add - q quit"),
	)
	for _, k := range []string{"b", "u", "y", "space", "m", "i", "l", "k"} {
		app.HandleKey(k)
	}
	if newTodo != "buy milk" {
		t.Fatalf("typing did not reach input: %q", newTodo)
	}
	out := app.Render(60, 24)
	mustContain(t, out, "(nothing yet)", "Add a todo: ", "buy milk", "\x1b[97m", "█")
	lines := strings.Split(out, "\n")
	// Compact from top: title, placeholder, input adjacent.
	// The app name is not displayed.
	if !strings.Contains(lines[1], "(nothing yet)") {
		t.Errorf("placeholder not on line 2: %q\n%s", lines[1], out)
	}
	if !strings.Contains(lines[2], "Add a todo:") || !strings.Contains(lines[2], "buy milk") {
		t.Errorf("input not adjacent under list: %q\n%s", lines[2], out)
	}
	if !strings.Contains(lines[23], "q quit") {
		t.Errorf("footer not pinned bottom: %q", lines[23])
	}
}

func TestBoxCardPadding(t *testing.T) {
	app := NewApp("x")
	app.Add(Box("Services", Text("2 running")))
	out := app.Render(30, 8)
	mustContain(t, out, "┌─ Services", "│ 2 running")
}

// box "Left" width 30 beside box "Right" width 70 on a
// 100-column terminal: left card 30 wide, right 70.
func TestBoxWidthPercentRow(t *testing.T) {
	app := NewApp("Panel")
	app.Add(Row(
		Sized(Box("Left", Text("")), 30, 0),
		Sized(Box("Right", Text("")), 70, 0),
	), Footer("q quit"))
	out := app.Render(100, 10)
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "Left") {
			plain := stripANSI(l)
			left := runeIndex(plain, "┐")
			right := runeLastIndex(plain, "┐")
			if left != 29 {
				t.Errorf("left box top border ends at column %d, want 29 (30 wide): %q", left, plain)
			}
			if right != 99 {
				t.Errorf("right box top border ends at column %d, want 99 (70 wide): %q", right, plain)
			}
			return
		}
	}
	t.Fatalf("no Left box line in:\n%s", out)
}

// No widths anywhere: equal split, as before.
func TestRowEqualSplitRegression(t *testing.T) {
	app := NewApp("Panel")
	app.Add(Row(Box("Left", Text("")), Box("Right", Text(""))))
	out := app.Render(100, 10)
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "Left") {
			plain := stripANSI(l)
			if got := runeIndex(plain, "┐"); got != 49 {
				t.Errorf("equal split: left box ends at %d, want 49: %q", got, plain)
			}
			return
		}
	}
	t.Fatalf("no Left box line in:\n%s", out)
}

// One sized child: the unsized child takes the remainder.
func TestRowWidthRemainder(t *testing.T) {
	app := NewApp("Panel")
	app.Add(Row(Sized(Box("Left", Text("")), 30, 0), Box("Right", Text(""))))
	out := app.Render(100, 10)
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "Left") {
			plain := stripANSI(l)
			if got := runeIndex(plain, "┐"); got != 29 {
				t.Errorf("left box ends at %d, want 29: %q", got, plain)
			}
			if got := runeLastIndex(plain, "┐"); got != 99 {
				t.Errorf("right box ends at %d, want 99: %q", got, plain)
			}
			return
		}
	}
	t.Fatalf("no Left box line in:\n%s", out)
}

// height counts total card lines including the border;
// content pads inside the card and clips when too tall.
func TestBoxFixedHeight(t *testing.T) {
	app := NewApp("Panel")
	app.Add(Sized(Box("Tall", Text("one")), 0, 6))
	out := app.Render(40, 12)
	lines := strings.Split(out, "\n")
	top, bottom := -1, -1
	for i, l := range lines {
		if strings.Contains(l, "Tall") {
			top = i
		}
		if strings.Contains(l, "└") {
			bottom = i
		}
	}
	if top < 0 || bottom-top+1 != 6 {
		t.Errorf("card height = %d lines (top %d bottom %d), want 6:\n%s", bottom-top+1, top, bottom, out)
	}
	app2 := NewApp("Panel")
	app2.Add(Sized(Box("Short", Text("a"), Text("b"), Text("c"), Text("d")), 0, 4))
	out2 := app2.Render(40, 12)
	if strings.Contains(out2, "d") && strings.Contains(out2, "│ d") {
		t.Errorf("content not clipped to height 4:\n%s", out2)
	}
}

// Owner panel: width 20 beside width 30 honours exact percents;
// the right card does not swallow the remaining 50 percent.
func TestRowExactWidthsLeftoverEmpty(t *testing.T) {
	app := NewApp("Panel")
	app.Add(Row(
		Sized(Box("Left", Text("")), 20, 0),
		Sized(Box("Right", Text("")), 30, 0),
	))
	out := app.Render(100, 10)
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "Left") {
			plain := stripANSI(l)
			if got := runeIndex(plain, "┐"); got != 19 {
				t.Errorf("left box ends at %d, want 19 (20 wide): %q", got, plain)
			}
			if got := runeLastIndex(plain, "┐"); got != 49 {
				t.Errorf("right box ends at %d, want 49 (30 wide after 20): %q", got, plain)
			}
			if strings.TrimSpace(string([]rune(plain)[50:])) != "" {
				t.Errorf("leftover space not empty: %q", plain)
			}
			return
		}
	}
	t.Fatalf("no Left box line in:\n%s", out)
}

// box "Left" in cyan bg blue: border+title cyan, interior blue.
func TestBoxStyledBorderAndBackground(t *testing.T) {
	app := NewApp("")
	app.Add(Sized(BoxStyled("Left", "cyan bold", "blue", Text("hello")), 50, 5))
	out := app.Render(40, 10)
	mustContain(t, out, "\x1b[36;1m", "\x1b[44m", "Left", "hello")
	// Background fills padding: an interior line carries the
	// bg code around spaces, not only around the text.
	found := false
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "\x1b[44m") && strings.Contains(stripANSI(l), "│") {
			found = true
		}
	}
	if !found {
		t.Errorf("no interior line with bg fill:\n%q", out)
	}
	// bg alone, no in colour.
	app2 := NewApp("")
	app2.Add(BoxStyled("Plain", "", "red", Text("x")))
	mustContain(t, app2.Render(30, 8), "\x1b[41m")
}

// Screen name and footer are both optional: no name line, no
// footer line, content starts at the top.
func TestNoNameNoFooter(t *testing.T) {
	app := NewApp("Panel")
	app.Add(Row(Box("Left", Text("")), Box("Right", Text(""))))
	out := app.Render(60, 8)
	lines := strings.Split(out, "\n")
	if strings.Contains(out, "Panel") {
		t.Errorf("app name displayed:\n%s", out)
	}
	if !strings.Contains(lines[0], "Left") {
		t.Errorf("content not at top: %q", lines[0])
	}
}

func runeIndex(s, sub string) int {
	i := strings.Index(s, sub)
	if i < 0 {
		return -1
	}
	return len([]rune(s[:i]))
}

func runeLastIndex(s, sub string) int {
	i := strings.LastIndex(s, sub)
	if i < 0 {
		return -1
	}
	return len([]rune(s[:i]))
}

// Owner sidebar, exact: left dark gray 25 percent, rest pure
// black, full height, no padding, no border, no title, no
// gaps. At 100x30 every line is 25 gray cells then 75 black
// cells, starting at the very top-left.
func TestBorderlessSidebarExact(t *testing.T) {
	app := NewApp("")
	app.Add(Row(
		SizedFull(BoxNoBorder("gray", Text("")), 25),
		SizedFull(BoxNoBorder("black", Text("")), 75),
	))
	out := app.Render(100, 30)
	lines := strings.Split(out, "\n")
	if len(lines) != 30 {
		t.Fatalf("rendered %d lines, want 30:\n%q", len(lines), out)
	}
	for _, border := range []string{"┌", "┐", "└", "┘", "│", "─"} {
		if strings.Contains(out, border) {
			t.Errorf("border character %q in borderless render:\n%q", border, out)
		}
	}
	for i, l := range lines {
		if !strings.HasPrefix(l, "\x1b[100m") {
			t.Errorf("line %d does not start with gray bg at column 0: %q", i, l)
		}
		if !strings.Contains(l, "\x1b[40m") {
			t.Errorf("line %d has no black bg: %q", i, l)
		}
		if got := visWidth(l); got != 100 {
			t.Errorf("line %d visible width = %d, want 100: %q", i, got, l)
		}
		plain := stripANSI(l)
		if plain != strings.Repeat(" ", 100) {
			t.Errorf("line %d is not pure filled space: %q", i, plain)
		}
		// Gray segment is exactly the first 25 cells: the
		// black bg code starts after 25 spaces of gray.
		gray := strings.Index(l, "\x1b[100m")
		black := strings.Index(l, "\x1b[40m")
		if gray < 0 || black < 0 || visWidth(l[gray:black]) != 25 {
			t.Errorf("line %d gray segment width = %d, want 25: %q", i, visWidth(l[gray:black]), l)
		}
	}
}

// Borderless content sits at the edge with no padding, and a
// fixed-height borderless card pads with its bg.
func TestBorderlessContentNoPadding(t *testing.T) {
	app := NewApp("")
	app.Add(Sized(BoxNoBorder("gray", Text("menu")), 25, 3))
	out := app.Render(40, 6)
	lines := strings.Split(out, "\n")
	if !strings.Contains(stripANSI(lines[0]), "menu") || strings.HasPrefix(stripANSI(lines[0]), " ") {
		t.Errorf("content not at edge: %q", lines[0])
	}
	if got := visWidth(lines[1]); got != 10 {
		t.Errorf("padded line width = %d, want 10 (25%% of 40): %q", got, lines[1])
	}
	if !strings.Contains(lines[1], "\x1b[100m") {
		t.Errorf("padded line has no gray bg: %q", lines[1])
	}
}
