package parser

import (
	"strings"
	"testing"
)

// Utility props parse in any order on component lines, and
// the canonical sidebar line keeps its props in written order.
func TestParseUtilityPropsAnyOrder(t *testing.T) {
	source := `use tui

message = ""
messages = [] of text

screen
    row
        column
            chat messages px-2 accent-[#5c8aff]
            prompt "Ask anything..." into message px-3 h-5 bg-[#171717] accent-[#5c8aff]
                meta "Build · tricks-1"
        sidebar bg-[#111111] px-3 py-2 w-30 --right
            section "Context"
            item "Figma" value "Connected" dot-green
    statusbar left "~/todo-tui" right "ctrl+p commands" px-2 bg-[#111111]

start screen
`
	program, err := Parse("main.trx", source)
	if err != nil {
		t.Fatalf("utility props should parse: %v", err)
	}
	var sidebar *ComponentStatement
	for _, stmt := range program.Statements {
		if screen, ok := stmt.(*ScreenStatement); ok {
			for _, comp := range screen.Components {
				if comp.Kind == "row" {
					for _, child := range comp.Children {
						if child.Kind == "sidebar" {
							sidebar = child
						}
					}
				}
			}
		}
	}
	if sidebar == nil {
		t.Fatal("sidebar not found")
	}
	if !sidebar.Utility || len(sidebar.Props) != 5 {
		t.Fatalf("sidebar props = %v, want 5 utility props", sidebar.Props)
	}
	want := []string{"bg-[#111111]", "px-3", "py-2", "w-30", "--right"}
	for i, prop := range sidebar.Props {
		if prop.Raw != want[i] {
			t.Errorf("prop %d = %q, want %q", i, prop.Raw, want[i])
		}
	}
}

// Component declarations parse: prop defaults and default
// content for each kind, and numbered preset use lines.
func TestParseComponentDeclarations(t *testing.T) {
	source := `use tui
use sidebar-01

component sidebar
    prop --right
    prop w-30
    prop bg-[#111111]
    section "Context"
    item "Figma" value "Connected" dot-green

component card
    prop variant-dark
    prop p-2
    prop border-rounded
    title "Revenue"
    content "$1,240" --bold
    footer "vs last month"

screen
    sidebar
    card

start screen
`
	program, err := Parse("main.trx", source)
	if err != nil {
		t.Fatalf("declarations should parse: %v", err)
	}
	decls := 0
	for _, stmt := range program.Statements {
		if _, ok := stmt.(*ComponentDeclStatement); ok {
			decls++
		}
	}
	if decls != 2 {
		t.Errorf("declarations = %d, want 2", decls)
	}
}

// Prop errors are strict and friendly: duplicate family,
// unknown prop listing what is available, mixing old tails
// with utility props, bad hex, width out of range, and props
// outside component lines.
func TestUtilityPropErrors(t *testing.T) {
	cases := []struct {
		name   string
		source string
		want   string
	}{
		{"duplicate", "use tui\nscreen\n    sidebar w-30 w-40\n        section \"A\"\nstart screen\n", "already has"},
		{"duplicate side", "use tui\nscreen\n    sidebar --left --right\n        section \"A\"\nstart screen\n", "already has"},
		{"unknown", "use tui\nscreen\n    sidebar w-30 banana-3\n        section \"A\"\nstart screen\n", "banana-3"},
		{"unknown flag", "use tui\nscreen\n    sidebar --banana\n        section \"A\"\nstart screen\n", "--banana"},
		{"mixing old then utility", "use tui\nscreen\n    sidebar right width 30 px-3\n        section \"A\"\nstart screen\n", "mix"},
		{"mixing utility then old", "use tui\nscreen\n    sidebar --right width 30\n        section \"A\"\nstart screen\n", "mix"},
		{"bad hex short", "use tui\nscreen\n    sidebar bg-[#111]\n        section \"A\"\nstart screen\n", "hex"},
		{"bad hex letters", "use tui\nscreen\n    sidebar bg-[#gggggg]\n        section \"A\"\nstart screen\n", "hex"},
		{"width zero", "use tui\nscreen\n    sidebar w-0\n        section \"A\"\nstart screen\n", "w-1 to w-100"},
		{"width over", "use tui\nscreen\n    sidebar w-101\n        section \"A\"\nstart screen\n", "w-1 to w-100"},
		{"negative spacing", "use tui\nscreen\n    sidebar px--1\n        section \"A\"\nstart screen\n", "px"},
		{"prop in expression", "x = w-30\n", "prop"},
		{"flag in expression", "x = --right\n", "prop"},
		{"bad variant", "use tui\nscreen\n    card variant-blue\n        title \"A\"\nstart screen\n", "variant"},
		{"message variant", "use tui\nscreen\n    message \"hi\" variant-dark\nstart screen\n", "variant-user"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse("main.trx", tc.source)
			if err == nil {
				t.Fatalf("expected an error containing %q, got none", tc.want)
			}
			if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.want)) {
				t.Errorf("error = %v, want it to mention %q", err, tc.want)
			}
			if !strings.Contains(err.Error(), "Fix:") {
				t.Errorf("error has no Fix: %v", err)
			}
		})
	}
}

// Old primitives keep their old tails, unchanged.
func TestOldPrimitiveTailsStillParse(t *testing.T) {
	source := `use tui

screen
    box "Stats" width 30 bg blue
        text "3 items"
    sidebar right width 30 bg #111111
        section "Context"
        item "Figma" value "Connected" dot green

start screen
`
	if _, err := Parse("main.trx", source); err != nil {
		t.Fatalf("old tails should still parse: %v", err)
	}
}

// Subtraction is untouched by prop tokens.
func TestSubtractionNotAProp(t *testing.T) {
	source := "a = 10\nb = a - 3\nc = a-b\nsay c\n"
	if _, err := Parse("main.trx", source); err != nil {
		t.Fatalf("subtraction should parse: %v", err)
	}
}
