package parser

// Utility props: the Tailwind-style styling system for TUI
// components, one system with no mixup:
//
//	sidebar --right w-30 py-2 px-3 bg-[#111111]
//	prompt "Ask anything..." into message accent-[#5c8aff] bg-[#171717] h-5
//	message "hello" variant-user accent-[#5c8aff]
//	card variant-dark w-50 p-2 border-rounded
//	statusbar left path right "ctrl+p commands" bg-[#111111] px-2
//
// Props may be written in any order after the component's own
// words (its value, into target, left/right sides). A duplicate
// prop family is an error, an unknown prop is an error listing
// the props that component takes, and values are validated
// here: w-<percent> runs 1 to 100 (or w-full), h-<lines> is at
// least 1 (or h-full), spacing p/px/py/m/mx/my-<n> is 0 or
// more, and a bracket colour is [# plus exactly 6 hex digits
// plus ]. The old primitive tails (box width 30 bg blue) are
// unchanged, but mixing old tails and utility props on one
// line is an error with a fix: pick one system per line.
//
// The same props are the defaults language of a component
// declaration (the copy-in component source):
//
//	component sidebar
//	    prop --right
//	    prop w-30
//	    prop bg-[#111111]
//
// A usage prop overrides the copied default of the same family.

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/lexer"
)

// Prop is one validated utility prop as written. Family is the
// prop family (w, h, px, bg, text, border, variant, accent,
// dot, or a flag name without its dashes: right, bold, ...).
// Value is the part after the dash: "30", "full", "blue",
// "#111111", "dark", "rounded". For a flag Value is "".
// Border props split into two families so a kind and a colour
// can sit together: border-rounded is family "border" with
// Value "rounded"; border-blue and border-[#333333] are
// family "border-color".
type Prop struct {
	Raw    string
	Family string
	Value  string
	Num    int
	HasNum bool
	Line   int
	Column int
}

// propColors are the named colours a colour prop may take, the
// same list the old in/bg tails use.
var propColors = map[string]bool{
	"black": true, "red": true, "green": true, "blue": true,
	"yellow": true, "magenta": true, "cyan": true, "white": true,
	"gray": true,
}

const propColorList = "black, red, green, blue, yellow, magenta, cyan, white, gray, or a bracket hex colour like bg-[#111111]"

// utilityKinds are the high-level components whose copied
// source is a component declaration and whose styling is the
// utility system first (old tails still parse where they
// existed, but never mixed with props on one line).
var utilityKinds = map[string]bool{
	"sidebar": true, "prompt": true, "message": true,
	"card": true, "statusbar": true, "chat": true,
}

// declKinds are the components a component declaration may
// customise: the copy-in set (tiki add @tui/<name>).
var declKinds = map[string]bool{
	"sidebar": true, "prompt": true, "message": true,
	"card": true, "statusbar": true,
}

// allowedProps lists the prop families each component takes.
// The order here is the order error messages list them in.
func allowedProps(kind string) []string {
	generic := []string{"w", "h", "p", "px", "py", "m", "mx", "my",
		"bg", "text", "border", "border-color"}
	switch kind {
	case "theme", "spacer":
		return nil
	case "section", "meta", "content":
		return []string{"text", "bold", "dim", "center", "left", "right"}
	case "item":
		return []string{"text", "dot", "bold", "dim"}
	case "tab":
		return []string{"px", "py", "bg", "text", "bold", "dim"}
	case "sidebar":
		return append(generic, "variant", "right", "left", "bold", "dim")
	case "prompt", "chat":
		return append(generic, "variant", "accent", "bold", "dim")
	case "message":
		return append(generic, "variant", "accent", "bold", "dim", "center", "left", "right")
	case "card", "box":
		return append(generic, "variant", "bold", "dim", "center", "left", "right")
	case "statusbar":
		return []string{"w", "p", "px", "py", "m", "mx", "my",
			"bg", "text", "border", "border-color", "variant", "bold", "dim"}
	case "title", "text", "footer", "status", "badge", "spinner", "divider":
		return append(generic, "bold", "dim", "center", "left", "right")
	default: // list, input, row, column, form, modal, ...
		return append(generic, "bold", "dim")
	}
}

func propAllowed(kind, family string) bool {
	for _, allowed := range allowedProps(kind) {
		if allowed == family {
			return true
		}
	}
	return false
}

// availablePropsText lists a component's props in written form,
// for unknown-prop errors.
func availablePropsText(kind string) string {
	families := allowedProps(kind)
	if len(families) == 0 {
		return "no utility props"
	}
	forms := map[string]string{
		"w": "w-<percent> or w-full", "h": "h-<lines> or h-full",
		"p": "p-<n>", "px": "px-<n>", "py": "py-<n>",
		"m": "m-<n>", "mx": "mx-<n>", "my": "my-<n>",
		"bg":           "bg-<colour> or bg-[#hex]",
		"text":         "text-<colour> or text-[#hex]",
		"border":       "border, border-rounded, border-double or border-thick",
		"border-color": "border-<colour> or border-[#hex]",
		"variant":      "variant-dark, variant-light or variant-minimal",
		"accent":       "accent-<colour> or accent-[#hex]",
		"dot":          "dot-<colour> or dot-[#hex]",
		"bold":         "--bold", "dim": "--dim", "center": "--center",
		"left": "--left", "right": "--right",
	}
	if kind == "message" {
		forms["variant"] = "variant-user or variant-ai"
	}
	var parts []string
	for _, family := range families {
		parts = append(parts, forms[family])
	}
	return strings.Join(parts, ", ")
}

// propExample is one utility-styled line for a component, for
// error fixes.
func propExample(kind string) string {
	switch kind {
	case "sidebar":
		return "sidebar --right w-30 py-2 px-3 bg-[#111111]"
	case "prompt":
		return "prompt \"Ask anything...\" into message accent-[#5c8aff] bg-[#171717] h-5 px-3"
	case "message":
		return "message \"hello\" variant-user accent-[#5c8aff] px-2 py-1"
	case "card":
		return "card variant-dark w-50 p-2 border-rounded"
	case "statusbar":
		return "statusbar left \"~/todo-tui\" right \"ctrl+p commands\" bg-[#111111] px-2"
	case "chat":
		return "chat messages accent-[#5c8aff] px-2"
	case "item":
		return "item \"Figma\" value \"Connected\" dot-green"
	case "box":
		return "box \"Stats\" w-50 p-2 border-rounded bg-[#171717]"
	}
	return componentExampleText(kind) + " px-2"
}

// isPropToken reports whether the current token starts a
// utility prop: a prop token from the lexer, a bare border
// (border on its own, followed by a prop or the end of the
// line), or an unknown name-value shape (foo-3) that prop
// position must reject by name.
// oldTailWords are the pre-utility tail keywords; they never
// start an unknown-prop shape.
var oldTailWords = map[string]bool{
	"width": true, "height": true, "padding": true,
	"margin": true, "align": true, "accent": true, "dot": true,
	"bg": true, "in": true, "left": true, "right": true,
	"value": true, "into": true, "no": true,
}

func (p *parser) isPropStart() bool {
	tok := p.current()
	if tok.Type == lexer.Prop {
		return true
	}
	if tok.Type == lexer.Ident && tok.Literal == "border" {
		next := p.peekAt(1)
		return next.Type == lexer.Prop || next.Type == lexer.Newline ||
			next.Type == lexer.Dedent || next.Type == lexer.EOF
	}
	// foo-3 / foo-bar / foo-[#111111]: an unknown prop shape.
	// Old tail words are not prop shapes: box "A" width -5 is
	// the width tail with a negative number, judged by the
	// checker, not an unknown width-5 prop.
	if tok.Type == lexer.Ident && !oldTailWords[tok.Literal] && p.peekAt(1).Type == lexer.Minus {
		after := p.peekAt(2)
		return after.Type == lexer.Ident || after.Type == lexer.Int ||
			after.Type == lexer.LBracket
	}
	return false
}

// parseProps parses the utility props at the current position
// for component, validating each one and rejecting duplicates
// of a family. It stops at the first token that is not a prop.
func (p *parser) parseProps(component *ComponentStatement) error {
	seen := map[string]Prop{}
	for _, existing := range component.Props {
		seen[propFamilyKey(component.Kind, existing)] = existing
	}
	for p.isPropStart() {
		prop, err := p.parseOneProp(component.Kind)
		if err != nil {
			return err
		}
		key := propFamilyKey(component.Kind, prop)
		if first, dup := seen[key]; dup {
			return p.errorAt(lexer.Token{Line: prop.Line, Column: prop.Column},
				fmt.Sprintf("This %s already has a %s prop (%s on this line), so %s would not know which one wins.", component.Kind, propFamilyName(prop), first.Raw, prop.Raw),
				"Write each prop family once, like: "+propExample(component.Kind)+". A usage prop overrides the copied component default of the same family, but one line names a family once.")
		}
		seen[key] = prop
		component.Props = append(component.Props, prop)
		component.Utility = true
	}
	return nil
}

// propFamilyKey is the duplicate-detection key: --left,
// --right and --center are one alignment family (except on a
// sidebar, where --left/--right name the side).
func propFamilyKey(kind string, prop Prop) string {
	switch prop.Family {
	case "left", "right", "center":
		if kind == "sidebar" {
			return "side"
		}
		return "align"
	}
	return prop.Family
}

func propFamilyName(prop Prop) string {
	switch prop.Family {
	case "w":
		return "width (w-)"
	case "h":
		return "height (h-)"
	case "left", "right", "center":
		return "side/alignment (--left, --right, --center)"
	case "border-color":
		return "border colour (border-<colour>)"
	}
	return prop.Family + "-"
}

// parseOneProp parses and validates one utility prop token for
// a component kind.
func (p *parser) parseOneProp(kind string) (Prop, error) {
	tok := p.current()
	// Bare border: border on its own means a normal border.
	if tok.Type == lexer.Ident && tok.Literal == "border" {
		p.advance()
		prop := Prop{Raw: "border", Family: "border", Value: "normal", Line: tok.Line, Column: tok.Column}
		return p.validateProp(kind, prop, tok)
	}
	// Unknown name-value shape: foo-3, foo-bar, foo-[#111111].
	if tok.Type == lexer.Ident {
		raw := tok.Literal + "-"
		p.advance() // name
		p.advance() // -
		if p.current().Type == lexer.LBracket {
			raw += "["
			p.advance()
			for p.current().Type != lexer.RBracket && p.current().Type != lexer.Newline && p.current().Type != lexer.EOF {
				raw += p.advance().Literal
			}
			if p.current().Type == lexer.RBracket {
				raw += "]"
				p.advance()
			}
		} else {
			raw += p.advance().Literal
		}
		return Prop{}, p.unknownPropError(kind, raw, tok)
	}
	p.advance() // the prop token
	raw := tok.Literal
	prop := Prop{Raw: raw, Line: tok.Line, Column: tok.Column}
	if strings.HasPrefix(raw, "--") {
		prop.Family = strings.TrimPrefix(raw, "--")
		return p.validateProp(kind, prop, tok)
	}
	name, value, _ := strings.Cut(raw, "-")
	prop.Family = name
	prop.Value = value
	if strings.HasPrefix(value, "[") {
		// bg-[#111111]: Value becomes the hex colour.
		inner := strings.TrimSuffix(strings.TrimPrefix(value, "["), "]")
		prop.Value = inner
		if name == "border" {
			prop.Family = "border-color"
		}
		return p.validateProp(kind, prop, tok)
	}
	if name == "border" && propColors[value] {
		prop.Family = "border-color"
	}
	return p.validateProp(kind, prop, tok)
}

func (p *parser) unknownPropError(kind, raw string, tok lexer.Token) error {
	return p.errorAt(tok,
		fmt.Sprintf("I don't know the prop %s on a %s.", raw, kind),
		fmt.Sprintf("Props a %s takes are: %s. Write it like: %s", kind, availablePropsText(kind), propExample(kind)))
}

// validateProp checks one parsed prop against the component's
// allowed families and its value rules.
func (p *parser) validateProp(kind string, prop Prop, tok lexer.Token) (Prop, error) {
	if !propAllowed(kind, prop.Family) {
		return Prop{}, p.unknownPropError(kind, prop.Raw, tok)
	}
	badValue := func(what, fix string) (Prop, error) {
		return Prop{}, p.errorAt(tok, what, fix)
	}
	switch prop.Family {
	case "w":
		if prop.Value == "full" {
			return prop, nil
		}
		n, err := strconv.Atoi(prop.Value)
		if err != nil {
			return badValue(
				fmt.Sprintf("%s is not a width. Width is a percent of the available width, like w-30, or w-full.", prop.Raw),
				"Write it like: "+propExample(kind))
		}
		if n < 1 || n > 100 {
			return badValue(
				fmt.Sprintf("w-%d is outside the width range. Width is a percent, so w- runs from w-1 to w-100, or w-full.", n),
				"Write it like: "+propExample(kind))
		}
		prop.Num, prop.HasNum = n, true
	case "h":
		if prop.Value == "full" {
			return prop, nil
		}
		n, err := strconv.Atoi(prop.Value)
		if err != nil || n < 1 {
			return badValue(
				fmt.Sprintf("%s is not a height. Height is a count of lines, like h-5, or h-full to fill the available height.", prop.Raw),
				"Write it like: "+propExample(kind))
		}
		prop.Num, prop.HasNum = n, true
	case "p", "px", "py", "m", "mx", "my":
		n, err := strconv.Atoi(prop.Value)
		if err != nil {
			return badValue(
				fmt.Sprintf("%s is not a spacing. Spacing is a count of columns or lines, like px-3 or py-2.", prop.Raw),
				"Write it like: "+propExample(kind))
		}
		if n < 0 {
			return badValue(
				fmt.Sprintf("%s is negative spacing, and spacing cannot go below zero.", prop.Raw),
				"Write it like: "+propExample(kind)+". Use px-0 or py-0 for no padding.")
		}
		prop.Num, prop.HasNum = n, true
	case "bg", "text", "accent", "dot", "border-color":
		if strings.HasPrefix(prop.Value, "#") {
			if !isHexPropColor(prop.Value) {
				return badValue(
					fmt.Sprintf("%s is not a hex colour: a bracket colour is [# plus exactly 6 hex digits (0-9 and a-f) plus ].", prop.Raw),
					"Write it like: bg-[#111111], text-[#f5f5f5] or accent-[#5c8aff].")
			}
			return prop, nil
		}
		if !propColors[prop.Value] {
			fix := "Colours are " + propColorList + ". Write it like: " + propExample(kind)
			if suggestion := closestPropColor(prop.Value); suggestion != "" {
				fix = fmt.Sprintf("Did you mean %s-%s? %s", strings.Split(prop.Raw, "-")[0], suggestion, fix)
			}
			return badValue(
				fmt.Sprintf("I don't know the colour in %s.", prop.Raw), fix)
		}
	case "border":
		switch prop.Value {
		case "normal", "rounded", "double", "thick":
		default:
			return badValue(
				fmt.Sprintf("I don't know the border kind in %s. Border kinds are border (normal), border-rounded, border-double and border-thick; a border colour is border-<colour> or border-[#hex].", prop.Raw),
				"Write it like: card variant-dark border-rounded border-[#333333]")
		}
	case "variant":
		if kind == "message" {
			if prop.Value != "user" && prop.Value != "ai" {
				return badValue(
					fmt.Sprintf("I don't know the message variant in %s. A message is variant-user (the dark accent block) or variant-ai (plain).", prop.Raw),
					"Write it like: message \"hello\" variant-user accent-[#5c8aff]")
			}
			return prop, nil
		}
		switch prop.Value {
		case "dark", "light", "minimal":
		default:
			return badValue(
				fmt.Sprintf("I don't know the variant in %s. Variants are variant-dark, variant-light and variant-minimal.", prop.Raw),
				"Write it like: "+propExample(kind))
		}
	case "bold", "dim", "center", "left", "right":
		// Flags take no value; the lexer made the whole token.
	default:
		return Prop{}, p.unknownPropError(kind, prop.Raw, tok)
	}
	return prop, nil
}

// isHexPropColor reports whether value is # plus exactly six
// hex digits.
func isHexPropColor(value string) bool {
	if len(value) != 7 || value[0] != '#' {
		return false
	}
	for _, r := range value[1:] {
		if !(('0' <= r && r <= '9') || ('a' <= r && r <= 'f') || ('A' <= r && r <= 'F')) {
			return false
		}
	}
	return true
}

func closestPropColor(value string) string {
	best, bestDist := "", 3
	for colour := range propColors {
		dist := levenshtein(value, colour)
		if dist < bestDist {
			best, bestDist = colour, dist
		}
	}
	return best
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(cur[j-1]+1, min(prev[j]+1, prev[j-1]+cost))
		}
		prev = cur
	}
	return prev[len(rb)]
}

// mixingError reports old tails and utility props on one line.
func (p *parser) mixingError(component *ComponentStatement, tok lexer.Token, oldWord string) error {
	return p.errorAt(tok,
		fmt.Sprintf("This %s line mixes the old tail words (%s) with utility props, and one line uses one styling system.", component.Kind, oldWord),
		"Rewrite the whole line with utility props, like: "+propExample(component.Kind)+". The old form still works on its own (box width 30 bg blue), but never mixed with props on one line.")
}

// oldTailWordAt reports whether the current token starts an old
// primitive tail: width, height, padding, margin, align,
// border <kind>, accent, in, bg, no border, dot.
func (p *parser) oldTailWordAt() (string, bool) {
	tok := p.current()
	if tok.Type == lexer.In {
		return "in", true
	}
	if tok.Type == lexer.No && p.peekAt(1).Type == lexer.Ident && p.peekAt(1).Literal == "border" {
		return "no border", true
	}
	if tok.Type != lexer.Ident {
		return "", false
	}
	switch tok.Literal {
	case "width", "height", "padding", "margin", "align", "accent", "bg", "dot":
		return tok.Literal, true
	case "border":
		next := p.peekAt(1)
		if next.Type == lexer.Ident {
			return "border " + next.Literal, true
		}
	}
	return "", false
}
