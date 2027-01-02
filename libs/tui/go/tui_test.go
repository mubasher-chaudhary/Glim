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
	out := app.Render(40, 5)
	mustContain(t, out, "hiX")
	if strings.Contains(stripANSI(out), "Name") {
		t.Errorf("placeholder should disappear once typed:\n%s", out)
	}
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
	mustContain(t, out, "(nothing yet)", "buy milk", "\x1b[97m", "█")
	lines := strings.Split(out, "\n")
	// Compact from top: title, placeholder, input adjacent.
	// The app name is not displayed.
	if !strings.Contains(lines[1], "(nothing yet)") {
		t.Errorf("placeholder not on line 2: %q\n%s", lines[1], out)
	}
	if strings.Contains(stripANSI(lines[2]), "Add a todo") || !strings.Contains(lines[2], "buy milk") {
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
	// The panel is 10 cells (25% of 40) of gray; the frame
	// paints the rest of the line with the screen background
	// so the full terminal width is covered.
	if got := visWidth(lines[1]); got != 40 {
		t.Errorf("padded line width = %d, want 40 (full frame): %q", got, lines[1])
	}
	gray := strings.Index(lines[1], "\x1b[100m")
	black := strings.Index(lines[1], "\x1b[40m")
	if gray < 0 || black < 0 || visWidth(lines[1][gray:black]) != 10 {
		t.Errorf("gray segment is not exactly 10 cells: %q", lines[1])
	}
}

// Full-frame paint: at odd terminal widths the 25/75 sidebar
// fills every column (largest-remainder distribution) and
// every row; content screens pad right and bottom with the
// screen background; the footer sits on the last row. No
// unpainted margin on the right or bottom, resize included.
func TestFullFramePaint(t *testing.T) {
	sidebar := func() *App {
		app := NewApp("")
		app.Add(Row(
			SizedFull(BoxNoBorder("gray", Text("")), 25),
			SizedFull(BoxNoBorder("black", Text("")), 75),
		))
		return app
	}
	for _, tc := range []struct{ w, h, gray int }{
		{101, 31, 25}, {133, 29, 33}, {79, 21, 20}, {100, 30, 25},
	} {
		lines := strings.Split(sidebar().Render(tc.w, tc.h), "\n")
		if len(lines) != tc.h {
			t.Fatalf("%dx%d: %d lines, want %d", tc.w, tc.h, len(lines), tc.h)
		}
		for i, l := range lines {
			if got := visWidth(l); got != tc.w {
				t.Errorf("%dx%d line %d width = %d, want %d: %q", tc.w, tc.h, i, got, tc.w, l)
			}
			gray := strings.Index(l, "\x1b[100m")
			black := strings.Index(l, "\x1b[40m")
			if gray != 0 || black < 0 {
				t.Errorf("%dx%d line %d does not start gray then black: %q", tc.w, tc.h, i, l)
				continue
			}
			if got := visWidth(l[gray:black]); got != tc.gray {
				t.Errorf("%dx%d line %d gray = %d cells, want %d", tc.w, tc.h, i, got, tc.gray)
			}
			if got := visWidth(l[black:]); got != tc.w-tc.gray {
				t.Errorf("%dx%d line %d black = %d cells, want %d (to the edge)", tc.w, tc.h, i, got, tc.w-tc.gray)
			}
			if strings.HasSuffix(l, " ") {
				t.Errorf("%dx%d line %d ends with unpainted space: %q", tc.w, tc.h, i, l)
			}
		}
	}
	// Resize: same app re-renders exact at the new size.
	app := sidebar()
	_ = app.Render(101, 31)
	lines := strings.Split(app.Render(79, 20), "\n")
	if len(lines) != 20 || visWidth(lines[0]) != 79 || visWidth(lines[19]) != 79 {
		t.Errorf("after resize frame is not 79x20: %d lines, widths %d/%d",
			len(lines), visWidth(lines[0]), visWidth(lines[len(lines)-1]))
	}
	// Percents below 100: exact cards, leftover painted with
	// the screen background, not left as terminal default.
	app2 := NewApp("Panel")
	app2.Add(Row(
		Sized(Box("Left", Text("")), 20, 0),
		Sized(Box("Right", Text("")), 30, 0),
	))
	lines = strings.Split(app2.Render(101, 10), "\n")
	if got := visWidth(lines[0]); got != 101 {
		t.Errorf("below-100 row line width = %d, want 101: %q", got, lines[0])
	}
	if !strings.HasSuffix(lines[0], "\x1b[m") || !strings.Contains(lines[0], "\x1b[40m"+strings.Repeat(" ", 51)) {
		t.Errorf("leftover 51 columns not painted screen bg: %q", lines[0])
	}
	// Content screen: footer pinned to the last row, empty
	// rows above it painted, every line full width.
	app3 := NewApp("Todo")
	app3.Add(Title("My Todos"), Text("hello"), Footer("q quit"))
	lines = strings.Split(app3.Render(100, 30), "\n")
	if len(lines) != 30 {
		t.Fatalf("content screen %d lines, want 30", len(lines))
	}
	for i, l := range lines {
		if got := visWidth(l); got != 100 {
			t.Errorf("content line %d width = %d, want 100: %q", i, got, l)
		}
	}
	if !strings.Contains(lines[29], "q quit") {
		t.Errorf("footer not on last row (30): %q", lines[29])
	}
	if lines[28] != "\x1b[40m"+strings.Repeat(" ", 100)+"\x1b[m" {
		t.Errorf("empty bottom row not painted screen bg: %q", lines[28])
	}
}

// ---- second batch: live text, badge, divider, spacer, aligned ----

func TestLiveTextFn(t *testing.T) {
	count := 1
	app := NewApp("x")
	app.Add(
		TitleFn(func() string { return fmt.Sprintf("Count %d", count) }),
		TextFn(func() string { return fmt.Sprintf("body %d", count) }),
		FooterFn(func() string { return fmt.Sprintf("foot %d", count) }),
		StatusFn(func() string { return fmt.Sprintf("status %d", count) }),
	)
	mustContain(t, app.Render(40, 8), "Count 1", "body 1")
	count = 2
	out := app.Render(40, 8)
	mustContain(t, out, "Count 2", "body 2")
	lines := strings.Split(out, "\n")
	// Both pinned lines at the bottom, live.
	if !strings.Contains(lines[6], "foot 2") || !strings.Contains(lines[7], "status 2") {
		t.Errorf("live footer/status not pinned: %q / %q", lines[6], lines[7])
	}
}

func TestBadgeDividerSpacerAligned(t *testing.T) {
	app := NewApp("x")
	app.Add(
		Badge("NEW", "red"),
		BadgeFn(func() string { return "LIVE" }, "#ff8800"),
		Divider(""),
		Spacer(2),
		Aligned(Text("mid"), "center"),
		Aligned(Text("end"), "right"),
	)
	out := app.Render(20, 10)
	mustContain(t, out, "[ NEW ]", "[ LIVE ]", "\x1b[1;97;41m", "48;2;255;136;0")
	lines := strings.Split(out, "\n")
	if got := visWidth(stripANSI(lines[2])); got != 20 || !strings.Contains(lines[2], "─") {
		t.Errorf("divider not full width: %q", lines[2])
	}
	if strings.TrimSpace(stripANSI(lines[3])) != "" || strings.TrimSpace(stripANSI(lines[4])) != "" {
		t.Errorf("spacer lines not blank: %q %q", lines[3], lines[4])
	}
	if !strings.HasPrefix(lines[5], "        mid") {
		t.Errorf("center align wrong: %q", lines[5])
	}
	if !strings.HasPrefix(lines[6], "                 end") {
		t.Errorf("right align wrong: %q", lines[6])
	}
	// Plain theme: default badge unstyled, explicit style kept.
	app2 := NewApp("x")
	app2.Theme("plain")
	app2.Add(Badge("A", ""), Badge("B", "green"))
	out2 := app2.Render(20, 4)
	lines2 := strings.Split(out2, "\n")
	if strings.Contains(lines2[0], "\x1b[") {
		t.Errorf("plain default badge has codes: %q", lines2[0])
	}
	if !strings.Contains(lines2[1], "\x1b[") {
		t.Errorf("plain explicit badge lost style: %q", lines2[1])
	}
}

func TestChooseMenu(t *testing.T) {
	value := "green"
	choose := Choose(func() []string { return []string{"red", "green", "blue"} }, &value)
	app := NewApp("x")
	app.Add(choose)
	var gotIdx int
	var gotItem string
	app.OnSelect(func(i int, item string) { gotIdx, gotItem = i, item })
	out := app.Render(30, 6)
	mustContain(t, out, "○ red", "> ● green", "○ blue")
	app.HandleKey("j")
	app.HandleKey("enter")
	if value != "blue" || gotIdx != 2 || gotItem != "blue" {
		t.Fatalf("choose pick: value=%q onSelect=(%d,%q)", value, gotIdx, gotItem)
	}
	mustContain(t, app.Render(30, 6), "● blue")
	app.HandleKey("k")
	app.HandleKey("space")
	if value != "green" {
		t.Fatalf("space should pick green, value=%q", value)
	}
}

func TestCheckboxesToggleOrderAndEnter(t *testing.T) {
	var picked []string
	boxes := Checkboxes(func() []string { return []string{"a", "b", "c"} }, &picked)
	app := NewApp("x")
	app.Add(boxes)
	var gotIdx int
	var gotItem string
	app.OnSelect(func(i int, item string) { gotIdx, gotItem = i, item })
	mustContain(t, app.Render(30, 6), "> [ ] a")
	app.HandleKey("down")
	app.HandleKey("down")
	app.HandleKey("space") // pick c
	app.HandleKey("up")
	app.HandleKey("up")
	app.HandleKey("space") // pick a; picked stays in item order
	if len(picked) != 2 || picked[0] != "a" || picked[1] != "c" {
		t.Fatalf("picked=%v, want [a c]", picked)
	}
	mustContain(t, app.Render(30, 6), "[x] a", "[ ] b", "[x] c")
	// Enter fires OnSelect, does not toggle.
	app.HandleKey("enter")
	if gotIdx != 0 || gotItem != "a" || len(picked) != 2 {
		t.Fatalf("enter: onSelect=(%d,%q) picked=%v", gotIdx, gotItem, picked)
	}
	app.HandleKey("space") // unpick a
	if len(picked) != 1 || picked[0] != "c" {
		t.Fatalf("after unpick picked=%v", picked)
	}
}

func TestTextareaEditing(t *testing.T) {
	value := ""
	area := Textarea("Notes", &value)
	list := List(func() []string { return []string{"x", "y"} })
	app := NewApp("x")
	app.Add(area, list)
	for _, k := range []string{"h", "i", "enter", "q", "space", "?"} {
		if app.HandleKey(k) {
			t.Fatalf("quit while typing in textarea %q", k)
		}
	}
	if value != "hi\nq ?" {
		t.Fatalf("value=%q", value)
	}
	out := app.Render(30, 10)
	mustContain(t, out, "hi", "q ?█", "▎")
	if strings.Contains(stripANSI(out), "Notes") {
		t.Errorf("textarea placeholder should disappear once typed:\n%s", out)
	}
	app.HandleKey("backspace")
	app.HandleKey("up") // to line 1, column kept
	app.HandleKey("X")
	if value != "hiX\nq " {
		t.Fatalf("after vertical edit value=%q", value)
	}
	// Tab moves focus to the list.
	app.HandleKey("tab")
	app.HandleKey("down")
	if list.Selected() != 1 {
		t.Fatal("tab should move focus from textarea to list")
	}
	_ = area
}

func TestTabsSwitchAndActiveOnly(t *testing.T) {
	one := List(func() []string { return []string{"one-a", "one-b"} })
	two := List(func() []string { return []string{"two-a", "two-b"} })
	tabs := Tabs(Tab("First", one), Tab("Second", two))
	app := NewApp("x")
	app.Add(tabs)
	out := app.Render(40, 8)
	mustContain(t, out, "First", "Second", "one-a")
	if strings.Contains(out, "two-a") {
		t.Errorf("inactive tab rendered:\n%s", out)
	}
	// Tabs itself starts focused (no input); right switches.
	app.HandleKey("right")
	out = app.Render(40, 8)
	mustContain(t, out, "two-a")
	if strings.Contains(out, "one-a") {
		t.Errorf("old tab still rendered:\n%s", out)
	}
	// Tab cycles into the active page only.
	app.HandleKey("tab")
	app.HandleKey("down")
	if two.Selected() != 1 || one.Selected() != 0 {
		t.Fatalf("focus went to wrong tab: one=%d two=%d", one.Selected(), two.Selected())
	}
	app.HandleKey("shift+tab") // back to Tabs header
	app.HandleKey("h")         // switch back
	mustContain(t, app.Render(40, 8), "one-a")
	if tabs.Active() != 0 {
		t.Fatalf("active=%d", tabs.Active())
	}
}

func TestModalOverlayEscAndFocus(t *testing.T) {
	show := false
	bg := List(func() []string { return []string{"bg-a", "bg-b"} })
	inner := List(func() []string { return []string{"in-a", "in-b"} })
	app := NewApp("x")
	app.Add(Title("Main"), bg, Modal("Dialog", &show, inner), Footer("q quit"))
	out := app.Render(40, 12)
	if strings.Contains(out, "Dialog") {
		t.Errorf("closed modal rendered:\n%s", out)
	}
	app.HandleKey("down") // bg list focused
	if bg.Selected() != 1 {
		t.Fatal("bg list should move before modal opens")
	}
	show = true
	out = app.Render(40, 12)
	mustContain(t, out, "Dialog", "in-a", "Main")
	if !strings.Contains(out, "\x1b[90m") {
		t.Errorf("background not dimmed:\n%q", out)
	}
	app.HandleKey("down") // only modal children interactive
	if inner.Selected() != 1 || bg.Selected() != 1 {
		t.Fatalf("modal focus: inner=%d bg=%d", inner.Selected(), bg.Selected())
	}
	if app.HandleKey("esc") {
		t.Fatal("esc should close modal, not quit")
	}
	if show {
		t.Fatal("esc did not clear *show")
	}
	app.HandleKey("up") // focus restored to bg list
	if bg.Selected() != 0 {
		t.Fatal("focus not restored after modal close")
	}
	if !app.HandleKey("esc") {
		t.Fatal("esc with nothing open should quit")
	}
}

func TestToastAutoClear(t *testing.T) {
	msg := ""
	app := NewApp("x")
	app.Add(Text("body"), Toast(&msg))
	if strings.Contains(app.Render(40, 8), "saved") {
		t.Fatal("empty toast rendered")
	}
	msg = "saved!"
	out := app.Render(40, 8)
	mustContain(t, out, "saved!")
	lines := strings.Split(out, "\n")
	if !strings.Contains(lines[6], "saved!") {
		t.Errorf("toast not near bottom: %q", lines[6])
	}
	app.tick += 29 // ~2.9s: still up
	mustContain(t, app.Render(40, 8), "saved!")
	app.tick++ // ~3s: auto-clears
	if strings.Contains(app.Render(40, 8), "saved!") || msg != "" {
		t.Fatalf("toast did not auto-clear, msg=%q", msg)
	}
	// A new message restarts the timer.
	msg = "again"
	mustContain(t, app.Render(40, 8), "again")
	app.tick += 29
	mustContain(t, app.Render(40, 8), "again")
}

func TestFormEnterFlow(t *testing.T) {
	name, city := "", ""
	app := NewApp("x")
	app.Add(Form("Signup", Input("Name", &name), Input("City", &city)))
	var submitted []string
	app.OnSubmit(func(v string) { submitted = append(submitted, v) })
	mustContain(t, app.Render(40, 8), "Signup", "Name", "City") // placeholders, dim while empty
	for _, k := range []string{"a", "d", "a"} {
		app.HandleKey(k)
	}
	app.HandleKey("enter") // moves to City, no submit
	if len(submitted) != 0 {
		t.Fatalf("submit fired mid-form: %v", submitted)
	}
	for _, k := range []string{"o", "s", "l", "o"} {
		app.HandleKey(k)
	}
	if name != "ada" || city != "oslo" {
		t.Fatalf("name=%q city=%q", name, city)
	}
	app.HandleKey("enter") // last field submits the form title
	if len(submitted) != 1 || submitted[0] != "Signup" {
		t.Fatalf("submitted=%v, want [Signup]", submitted)
	}
}

func TestLogViewFollowAndScroll(t *testing.T) {
	lines := make([]string, 30)
	for i := range lines {
		lines[i] = fmt.Sprintf("log-%02d", i)
	}
	log := LogView(func() []string { return lines })
	app := NewApp("x")
	app.Add(log)
	out := app.Render(30, 6)
	mustContain(t, out, "log-29", "log-24")
	if strings.Contains(out, "log-00") {
		t.Errorf("log not following bottom:\n%s", out)
	}
	app.HandleKey("up")
	app.HandleKey("up")
	out = app.Render(30, 6)
	mustContain(t, out, "log-27")
	if strings.Contains(out, "log-29") {
		t.Errorf("log did not scroll up:\n%s", out)
	}
	lines = append(lines, "log-30") // new line must not yank view
	out = app.Render(30, 6)
	if strings.Contains(out, "log-30") {
		t.Errorf("log followed while user scrolled up:\n%s", out)
	}
	app.HandleKey("end") // resume follow
	mustContain(t, app.Render(30, 6), "log-30")
	lines = append(lines, "log-31")
	mustContain(t, app.Render(30, 6), "log-31")
}

func TestBoxWithOptions(t *testing.T) {
	app := NewApp("x")
	app.Add(BoxWith("Card", BoxOptions{
		Padding: 2, Margin: 1, Align: "center", Border: "rounded",
		Style: "#ff8800", BG: "#171717",
	}, Text("hi")))
	out := app.Render(30, 10)
	mustContain(t, out, "╭", "╮", "╰", "╯", "Card", "hi",
		"38;2;255;136;0", "48;2;23;23;23")
	lines := strings.Split(out, "\n")
	if strings.TrimSpace(stripANSI(lines[0])) != "" {
		t.Errorf("margin top line not blank: %q", lines[0])
	}
	if !strings.HasPrefix(stripANSI(lines[1]), " ╭") {
		t.Errorf("margin left / rounded top wrong: %q", stripANSI(lines[1]))
	}
	// Vertical padding: two blank interior lines before "hi".
	hiLine := -1
	for i, l := range lines {
		if strings.Contains(l, "hi") {
			hiLine = i
		}
	}
	if hiLine != 4 {
		t.Errorf("hi on line %d, want 4 (margin+border+2 pad):\n%s", hiLine, out)
	}
	// Centered inside the interior.
	plain := stripANSI(lines[hiLine])
	if idx := strings.Index(plain, "hi"); idx < 12 || idx > 16 {
		t.Errorf("hi not centered, at %d: %q", idx, plain)
	}
	// Border kinds.
	for kind, chars := range map[string][]string{
		"normal": {"┌", "┐", "└", "┘"},
		"double": {"╔", "╗", "╚", "╝"},
		"thick":  {"┏", "┓", "┗", "┛"},
	} {
		a := NewApp("x")
		a.Add(BoxWith("T", BoxOptions{Border: kind}, Text("x")))
		mustContain(t, a.Render(20, 6), chars...)
	}
	// NoBorder with padding still pads, no border chars.
	a := NewApp("x")
	a.Add(BoxWith("T", BoxOptions{NoBorder: true, Padding: 1, BG: "blue"}, Text("x")))
	out = a.Render(20, 6)
	if strings.Contains(out, "│") || strings.Contains(out, "┌") {
		t.Errorf("border chars in NoBorder BoxWith:\n%s", out)
	}
	mustContain(t, out, "\x1b[44m", "x")
}

func TestThemeLightPlainAndHex(t *testing.T) {
	// Light: blue accent focus ring.
	app := NewApp("x")
	app.Theme("light")
	app.Add(List(func() []string { return []string{"a"} }))
	mustContain(t, app.Render(20, 4), "\x1b[1;34m")
	// Plain: no default codes anywhere, explicit style kept.
	app2 := NewApp("x")
	app2.Theme("plain")
	value := "hi"
	app2.Add(
		Title("Head"),
		List(func() []string { return []string{"item"} }),
		Input("In", &value),
		Styled(Text("red text"), "red"),
		Footer("foot"),
	)
	out := app2.Render(30, 8)
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "red text") {
			if !strings.Contains(l, "\x1b[31m") {
				t.Errorf("explicit style stripped by plain: %q", l)
			}
			continue
		}
		if strings.Contains(l, "\x1b[") {
			t.Errorf("plain theme default codes present: %q", l)
		}
	}
	// Hex in Styled and box bg.
	app3 := NewApp("x")
	app3.Add(
		Styled(Text("orange"), "#ff8800 bold"),
		BoxStyled("B", "", "#171717", Text("x")),
	)
	mustContain(t, app3.Render(30, 8), "38;2;255;136;0", "48;2;23;23;23")
}

func TestListFilter(t *testing.T) {
	items := []string{"apple", "banana", "grape", "melon"}
	list := List(func() []string { return items })
	app := NewApp("x")
	app.Add(list)
	var gotIdx int
	var gotItem string
	app.OnSelect(func(i int, item string) { gotIdx, gotItem = i, item })
	app.HandleKey("/")
	for _, k := range []string{"a", "p"} {
		app.HandleKey(k)
	}
	out := app.Render(30, 8)
	mustContain(t, out, "/ap", "apple", "grape")
	if strings.Contains(out, "banana") || strings.Contains(out, "melon") {
		t.Errorf("filter did not narrow:\n%s", out)
	}
	app.HandleKey("down")  // grape, original index 2
	app.HandleKey("enter") // exits filter mode, keeps filter
	out = app.Render(30, 8)
	mustContain(t, out, "/ap", "grape")
	app.HandleKey("enter") // selects with original index
	if gotIdx != 2 || gotItem != "grape" {
		t.Fatalf("filtered select=(%d,%q), want (2,grape)", gotIdx, gotItem)
	}
	// Re-enter and esc clears, keeping the same item selected.
	app.HandleKey("/")
	if app.HandleKey("esc") {
		t.Fatal("esc in filter mode should not quit")
	}
	out = app.Render(30, 8)
	mustContain(t, out, "banana", "melon", "> grape")
	if strings.Contains(out, "/ap") {
		t.Errorf("filter not cleared:\n%s", out)
	}
	// q and ? type into the filter, no quit/help.
	app.HandleKey("/")
	app.HandleKey("q")
	app.HandleKey("?")
	if strings.Contains(app.Render(30, 8), "move focus") {
		t.Fatal("? opened help while filtering")
	}
	app.HandleKey("esc")
}

func TestTableSorting(t *testing.T) {
	rows := [][]string{{"bob", "30"}, {"ada", "9"}, {"cy", "100"}}
	table := Table([]string{"Name", "Score"}, func() [][]string { return rows })
	app := NewApp("x")
	app.Add(table)
	var gotIdx int
	var gotItem string
	app.OnSelect(func(i int, item string) { gotIdx, gotItem = i, item })
	app.HandleKey("s") // Name ascending: ada, bob, cy
	out := app.Render(40, 8)
	mustContain(t, out, "Name ▲", "> ada")
	app.HandleKey("enter")
	if gotIdx != 1 || gotItem != "ada" {
		t.Fatalf("sorted select=(%d,%q), want (1,ada)", gotIdx, gotItem)
	}
	app.HandleKey("s") // Name descending: cy first
	mustContain(t, app.Render(40, 8), "Name ▼", "> cy")
	app.HandleKey("s") // Score ascending, numeric: 9, 30, 100
	out = app.Render(40, 8)
	mustContain(t, out, "Score ▲", "> ada")
	lines := strings.Split(out, "\n")
	if !strings.Contains(lines[3], "bob") || !strings.Contains(lines[4], "cy") {
		t.Errorf("numeric sort wrong:\n%s", out)
	}
	app.HandleKey("s") // Score descending
	mustContain(t, app.Render(40, 8), "Score ▼", "> cy")
	app.HandleKey("s") // back to unsorted
	out = app.Render(40, 8)
	if strings.Contains(out, "▲") || strings.Contains(out, "▼") {
		t.Errorf("sort indicator after cycle to none:\n%s", out)
	}
	mustContain(t, out, "> bob")
}

func TestMouseClickAndWheel(t *testing.T) {
	items := []string{"a", "b", "c", "d"}
	list := List(func() []string { return items })
	value := ""
	app := NewApp("x")
	app.Add(Title("T"), list, Input("In", &value))
	app.Render(40, 10)
	// Title row 0, list rows 1-4, input row 5.
	if !app.HandleMouse(2, 3, "left", 0) {
		t.Fatal("click on list row not handled")
	}
	if list.Selected() != 2 {
		t.Fatalf("click selected %d, want 2", list.Selected())
	}
	// Wheel over the list scrolls selection.
	app.HandleMouse(2, 2, "", 1)
	if list.Selected() != 3 {
		t.Fatalf("wheel down selected %d, want 3", list.Selected())
	}
	app.HandleMouse(2, 2, "", -1)
	if list.Selected() != 2 {
		t.Fatalf("wheel up selected %d, want 2", list.Selected())
	}
	// Click input focuses it; typing lands there.
	if !app.HandleMouse(2, 5, "left", 0) {
		t.Fatal("click on input not handled")
	}
	app.HandleKey("z")
	if value != "z" {
		t.Fatalf("typing after input click: value=%q", value)
	}
	// Click on empty space: not handled.
	if app.HandleMouse(2, 9, "left", 0) {
		t.Fatal("click on empty space handled")
	}
}

func TestMouseChooseCheckboxTabsLog(t *testing.T) {
	value := ""
	choose := Choose(func() []string { return []string{"x", "y"} }, &value)
	app := NewApp("x")
	app.Add(choose)
	var gotItem string
	app.OnSelect(func(i int, item string) { gotItem = item })
	app.Render(30, 6)
	app.HandleMouse(2, 1, "left", 0) // second row picks y
	if value != "y" || gotItem != "y" {
		t.Fatalf("choose click: value=%q item=%q", value, gotItem)
	}

	var picked []string
	app2 := NewApp("x")
	app2.Add(Checkboxes(func() []string { return []string{"a", "b"} }, &picked))
	app2.Render(30, 6)
	app2.HandleMouse(2, 0, "left", 0)
	if len(picked) != 1 || picked[0] != "a" {
		t.Fatalf("checkbox click picked=%v", picked)
	}
	app2.HandleMouse(2, 0, "left", 0)
	if len(picked) != 0 {
		t.Fatalf("checkbox second click picked=%v", picked)
	}

	tabs := Tabs(Tab("One", Text("first")), Tab("Two", Text("second")))
	app3 := NewApp("x")
	app3.Add(tabs)
	app3.Render(40, 6)
	// Header: marker + " One " + " " + " Two " -> Two starts ~7.
	app3.HandleMouse(9, 0, "left", 0)
	if tabs.Active() != 1 {
		t.Fatalf("tab click active=%d", tabs.Active())
	}
	mustContain(t, app3.Render(40, 6), "second")

	lines := make([]string, 30)
	for i := range lines {
		lines[i] = fmt.Sprintf("log-%02d", i)
	}
	app4 := NewApp("x")
	app4.Add(LogView(func() []string { return lines }))
	app4.Render(30, 6)
	app4.HandleMouse(2, 2, "", -1) // wheel up over log
	out := app4.Render(30, 6)
	if strings.Contains(out, "log-29") {
		t.Errorf("log wheel did not scroll up:\n%s", out)
	}
}

func TestHelpOverlay(t *testing.T) {
	app := NewApp("x")
	app.Add(List(func() []string { return []string{"a"} }))
	app.HandleKey("?")
	out := app.Render(60, 16)
	mustContain(t, out, "Keys", "move focus", "filter list", "sort table", "quit")
	if app.HandleKey("q") {
		t.Fatal("q should be swallowed by help, not quit")
	}
	if app.HandleKey("esc") {
		t.Fatal("esc should close help, not quit")
	}
	if strings.Contains(app.Render(60, 16), "move focus") {
		t.Fatal("help still open after esc")
	}
	app.HandleKey("?")
	app.HandleKey("?") // ? closes too
	if strings.Contains(app.Render(60, 16), "move focus") {
		t.Fatal("help still open after second ?")
	}
	// ? types into a focused input instead of opening help.
	value := ""
	app2 := NewApp("x")
	app2.Add(Input("In", &value))
	app2.HandleKey("?")
	if value != "?" || strings.Contains(app2.Render(40, 8), "move focus") {
		t.Fatalf("? in input: value=%q", value)
	}
}

func TestEscPriorityHelpOverModal(t *testing.T) {
	show := true
	app := NewApp("x")
	app.Add(List(func() []string { return []string{"bg"} }),
		Modal("M", &show, List(func() []string { return []string{"in"} })))
	app.HandleKey("?") // help over modal
	mustContain(t, app.Render(60, 16), "move focus")
	if app.HandleKey("esc") || !show {
		t.Fatal("first esc should close help only")
	}
	if app.HandleKey("esc") || show {
		t.Fatal("second esc should close modal")
	}
	if !app.HandleKey("esc") {
		t.Fatal("third esc should quit")
	}
}

func TestProgressPercentText(t *testing.T) {
	v := 65.0
	app := NewApp("x")
	app.Add(Progress("Load", func() float64 { return v }))
	mustContain(t, app.Render(40, 4), "65%")
}

func TestTinySizeNewComponents(t *testing.T) {
	show := true
	msg := "hi"
	value := "a\nb"
	picked := []string{}
	app := NewApp("x")
	app.Add(
		Badge("N", "red"), Divider("cyan"), Spacer(1),
		Aligned(Text("c"), "center"),
		Choose(func() []string { return []string{"a"} }, &msg),
		Checkboxes(func() []string { return []string{"a"} }, &picked),
		Textarea("T", &value),
		Tabs(Tab("A", Text("a")), Tab("B", Text("b"))),
		Form("F", Input("I", &value)),
		LogView(func() []string { return []string{"l"} }),
		BoxWith("B", BoxOptions{Padding: 2, Margin: 1, Border: "thick"}, Text("x")),
		Modal("M", &show, Text("inside")),
		Toast(&msg),
	)
	for _, size := range [][2]int{{20, 5}, {10, 3}, {5, 2}, {1, 1}, {80, 24}} {
		out := app.Render(size[0], size[1])
		if len(strings.Split(out, "\n")) != size[1] {
			t.Errorf("size %v: want %d lines:\n%s", size, size[1], out)
		}
	}
	app.HandleKey("down")
	app.HandleKey("tab")
	app.HandleMouse(1, 1, "left", 0)
	app.HandleMouse(1, 1, "", 1)
}

func TestMouseRowAlignedAndModalOffsets(t *testing.T) {
	left := List(func() []string { return []string{"l0", "l1"} })
	right := List(func() []string { return []string{"r0", "r1", "r2"} })
	app := NewApp("x")
	app.Add(Row(left, Aligned(right, "right")))
	app.Render(40, 6)
	// Right column starts at x=20; its rows are right-aligned
	// within 20 cells, so row 2 text sits near x=37.
	if !app.HandleMouse(38, 2, "left", 0) {
		t.Fatal("click on aligned right list not handled")
	}
	if right.Selected() != 2 {
		t.Fatalf("right selected=%d, want 2", right.Selected())
	}
	if !app.HandleMouse(1, 1, "left", 0) || left.Selected() != 1 {
		t.Fatalf("left click: selected=%d", left.Selected())
	}

	// While a modal is open, background clicks do nothing and
	// modal children are clickable at their overlay position.
	show := true
	bg := List(func() []string { return []string{"bg0", "bg1"} })
	inner := List(func() []string { return []string{"in0", "in1"} })
	app2 := NewApp("x")
	app2.Add(bg, Modal("M", &show, inner))
	out := app2.Render(40, 12)
	// Find the modal's second row on screen.
	row := -1
	for i, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "in1") {
			row = i
		}
	}
	if row < 0 {
		t.Fatalf("modal row not found:\n%s", out)
	}
	if app2.HandleMouse(1, 1, "left", 0) {
		t.Fatal("background click handled while modal open")
	}
	if !app2.HandleMouse(15, row, "left", 0) || inner.Selected() != 1 {
		t.Fatalf("modal click: inner selected=%d", inner.Selected())
	}
}
