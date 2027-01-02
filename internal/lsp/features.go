package lsp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/mubasher-chaudhary/Tricks/internal/format"
)

// Editor features beyond diagnostics: completion, hover,
// formatting and code actions. They read the most recent project
// check for the document's folder, so cross-file names complete
// and hover with their real types.

type textDocumentPosition struct {
	TextDocument struct {
		URI string `json:"uri"`
	} `json:"textDocument"`
	Position position `json:"position"`
}

// docFor returns the open document for a URI, or a disk-backed
// one, plus the latest check of its project.
func (s *Server) docFor(uri string) (*document, *checkResult) {
	doc := s.docs[uri]
	if doc == nil {
		path := uriToPath(uri)
		data, _ := os.ReadFile(path)
		doc = &document{uri: uri, path: path, text: string(data)}
	}
	result := s.lastCheck[filepath.Dir(doc.path)]
	if result == nil {
		result = s.checkProject(doc)
		if result != nil {
			s.lastCheck[result.dir] = result
		}
	}
	return doc, result
}

// lineAt returns the document line (0-based) without its ending.
func lineAt(text string, line int) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if line < 0 || line >= len(lines) {
		return ""
	}
	return lines[line]
}

// runeIndex converts an LSP UTF-16 character offset in a line to
// a rune index.
func runeIndex(line string, utf16Char int) int {
	count := 0
	for i, r := range []rune(line) {
		if count >= utf16Char {
			return i
		}
		if r > 0xFFFF {
			count += 2
		} else {
			count++
		}
	}
	return len([]rune(line))
}

// wordAt returns the word under a position and the text before it.
func wordAt(text string, pos position) (word, before string) {
	line := lineAt(text, pos.Line)
	runes := []rune(line)
	idx := runeIndex(line, pos.Character)
	start := idx
	for start > 0 && isWordRune(runes[start-1]) {
		start--
	}
	end := idx
	for end < len(runes) && isWordRune(runes[end]) {
		end++
	}
	return string(runes[start:end]), string(runes[:start])
}

var keywords = []struct{ word, help string }{
	{"say", "say prints a value: say \"Hello [name]\""},
	{"if", "if runs its block when the condition is yes"},
	{"else", "else runs when the if above it did not"},
	{"then", "then puts a one-line block after if or when"},
	{"check", "check picks a branch by value, with when lines"},
	{"when", "when is one branch of a check"},
	{"repeat", "repeat runs its block a number of times: repeat 3"},
	{"for", "for walks a range or a list: for n in 1 to 5"},
	{"while", "while repeats while its condition stays yes"},
	{"stop", "stop leaves the loop now"},
	{"skip", "skip jumps to the next loop round"},
	{"keep", "keep makes a value that cannot change: keep limit = 10"},
	{"to", "to defines a task: to greet name"},
	{"give", "give returns a value from a task or route"},
	{"fail", "fail stops with a message the caller must handle"},
	{"try", "try runs its block and catches failures below"},
	{"catch", "catch problem receives a failure from the try above"},
	{"use", "use brings in a module: use web, use files, use json"},
	{"native", "native declares a task implemented by Go in a native library's api.trx: native to new_stamp returns text"},
	{"get", "get defines a web route for GET requests (use web)"},
	{"post", "post defines a web route for POST requests (use web)"},
	{"put", "put defines a web route for PUT requests (use web)"},
	{"patch", "patch defines a web route for PATCH requests (use web)"},
	{"delete", "delete defines a web route for DELETE requests (use web)"},
	{"needs", "needs lists required inputs of a route"},
	{"start", "start begins the web server on a port: start 8080, or the screen: start screen"},
	{"screen", "screen defines the TUI screen: screen \"Todo\" with components under it (use tui)"},
	{"title", "title is a TUI heading component: title \"My Todos\""},
	{"box", "box groups TUI components under a title: box \"Stats\""},
	{"row", "row arranges TUI components side by side"},
	{"column", "column arranges TUI components top to bottom"},
	{"input", "input is a TUI text field: input \"Add a todo\" into new_todo"},
	{"confirm", "confirm is a TUI yes/no prompt: confirm \"Delete all?\" into sure"},
	{"table", "table shows TUI rows: table \"Name\", \"Age\" from rows"},
	{"progress", "progress is a TUI progress bar: progress \"Loading\" value percent"},
	{"spinner", "spinner is a TUI activity indicator: spinner \"Working\""},
	{"footer", "footer is the TUI bottom line: footer \"enter add - q quit\""},
	{"status", "status is a TUI status line: status \"ready\""},
	{"choose", "choose is a TUI single-select menu: choose colours into colour"},
	{"checkboxes", "checkboxes is a TUI multi-select: checkboxes options into picked (space toggles)"},
	{"textarea", "textarea is a TUI multi-line field: textarea \"Notes\" into notes"},
	{"tabs", "tabs groups TUI tab blocks: tabs, then tab \"General\" blocks; left/right switch"},
	{"modal", "modal is a TUI overlay dialog: modal \"Title\" when show_about (esc closes)"},
	{"toast", "toast shows a timed TUI notification from a text variable: toast notice"},
	{"form", "form groups TUI fields: form \"Details\" with input/textarea/confirm under it"},
	{"log", "log is a scrollable TUI log view: log lines"},
	{"divider", "divider is a TUI horizontal line: divider in gray"},
	{"spacer", "spacer adds blank TUI lines: spacer 2"},
	{"badge", "badge is a TUI pill label: badge \"NEW\" in green"},
	{"theme", "theme sets TUI colours, first line in screen: theme dark, theme light or theme plain"},
	{"sidebar", "sidebar is a TUI side panel: sidebar --right w-30 py-2 px-3 bg-[#111111] with section and item lines under it (copy in: tiki add @tui/sidebar)"},
	{"section", "section is a sidebar heading: section \"Context\" (inside sidebar only)"},
	{"item", "item is a sidebar row: item \"Figma\" value \"Connected\" dot-green (inside sidebar only)"},
	{"prompt", "prompt is the TUI accent-bar input box: prompt \"Ask anything...\" into message accent-[#5c8aff] bg-[#171717] px-3, optional meta line under it"},
	{"meta", "meta is the line inside a prompt: meta \"Build \u00b7 model \u00b7 ~/todo-tui\" (inside prompt only)"},
	{"chat", "chat is a TUI message list: chat messages accent-[#5c8aff] px-2 (user: blocks, ai: plain)"},
	{"message", "message is one TUI chat message: message text variant-user accent-[#5c8aff] px-2, or variant-ai for plain"},
	{"card", "card is a TUI titled panel: card variant-dark p-2 border-rounded with title/content/footer lines under it"},
	{"content", "content is a card body line with --bold for emphasis (inside card only)"},
	{"component", "component declares a copy-in TUI component's defaults: component sidebar with prop lines under it (components/sidebar.trx)"},
	{"prop", "prop sets a component default: prop w-30, prop bg-[#111111], prop --right (inside component only)"},
	{"placeholder", "placeholder is a prompt's empty-field text: placeholder \"Ask anything...\" (inside component prompt only)"},
	{"statusbar", "statusbar is the TUI left/right bottom line: statusbar left \"~/todo-tui\" right \"ctrl+p commands\" bg-[#111111] px-2"},
	{"on key", "on key handles a key press in a TUI screen: on key \"enter\""},
	{"on select", "on select handles choosing a list item: on select index, item"},
	{"on submit", "on submit handles submitted input text: on submit value"},
	{"background", "background runs its block at the same time"},
	{"together", "together runs each line of its block at the same time"},
	{"channel", "channel of text makes a channel for sending values"},
	{"send", "send puts a value into a channel: send \"hi\" to inbox"},
	{"receive", "receive takes a value from a channel"},
	{"ask", "ask reads a line the user types: name = ask \"Your name?\""},
	{"expect", "expect checks a yes/no value in a *_test.trx file"},
	{"add", "add puts a value into a list or adds to a number"},
	{"subtract", "subtract takes a value away from a number"},
	{"remove", "remove takes a value out of a list or map"},
	{"yes", "yes is the true yes/no value"},
	{"no", "no is the false yes/no value"},
	{"nothing", "nothing is the empty value"},
	{"number", "number is a whole-number type"},
	{"decimal", "decimal is a decimal-number type"},
	{"text", "text is a string type"},
	{"list", "list of Todo is a list type"},
	{"map", "map of text to number is a map type"},
}

var snippets = []struct{ label, detail, insert string }{
	{"get route", "web route", "get \"/${1:path}\"\n    give \"${2:Hello}\"${0}"},
	{"post route with needs", "web route", "post \"/${1:path}\" needs ${2:title}\n    give ${2:title}, status 201${0}"},
	{"group", "a group with fields", "a ${1:Todo} has\n    Id number\n    Title text\n    Done = no${0}"},
	{"task", "a task that gives a value", "to ${1:name} ${2:input} returns ${3:text}\n    give ${2:input}${0}"},
	{"for range", "counting loop", "for ${1:n} in 1 to ${2:5}\n    say ${1:n}${0}"},
	{"for each", "list loop", "for ${1:item} in ${2:items}\n    say ${1:item}${0}"},
	{"if else", "decision", "if ${1:condition}\n    say \"${2:yes}\"\nelse\n    say \"${3:no}\"${0}"},
	{"try catch", "handle a failure", "try\n    ${1:risky_call}\ncatch problem\n    say \"Something went wrong: [problem]\"${0}"},
	{"web server", "use web + start", "use web\n\nget \"/\"\n    give \"Hello from Tricks!\"\n\nstart 8080${0}"},
	{"tui chat app", "use tui + chat, prompt, sidebar, statusbar", "use tui\n\nmessages = [\"user: hi\", \"ai: hello\"]\nmessage = \"\"\n\nscreen\n    row\n        column\n            chat messages accent-[#5c8aff] px-2\n            prompt \"Ask anything...\" into message accent-[#5c8aff] bg-[#171717] h-5 px-3\n                meta \"Build \u00b7 model\"\n        sidebar --right w-30 py-2 px-3 bg-[#111111]\n            section \"Context\"\n            item \"7,956 tokens\"\n    statusbar left \"~/todo-tui\" right \"ctrl+p commands\" bg-[#111111] px-2\n\non key \"enter\"\n    add \"user: [message]\" to messages\n    message = \"\"\n\nstart screen${0}"},
	{"tui screen", "use tui + screen", "use tui\n\ntodos = [] of text\nnew_todo = \"\"\n\nscreen \"${1:Todo}\"\n    title \"${2:My Todos}\"\n    list todos\n    input \"Add a todo\" into new_todo\n    footer \"enter add - q quit\"\n\non key \"enter\"\n    add new_todo to todos\n    new_todo = \"\"\n\nstart screen${0}"},
}

type completionItem struct {
	Label            string `json:"label"`
	Kind             int    `json:"kind,omitempty"` // 14 Keyword, 15 Snippet, 3 Function, 6 Variable, 7 Class, 5 Field
	Detail           string `json:"detail,omitempty"`
	InsertText       string `json:"insertText,omitempty"`
	InsertTextFormat int    `json:"insertTextFormat,omitempty"` // 2 = snippet
}

func (s *Server) completion(raw json.RawMessage) any {
	var params textDocumentPosition
	if json.Unmarshal(raw, &params) != nil {
		return []any{}
	}
	doc, result := s.docFor(params.TextDocument.URI)
	_, before := wordAt(doc.text, params.Position)

	// After a dot: fields and methods of the value before it.
	if dot := dotTarget(before); dot != "" {
		return s.dotCompletions(dot, result)
	}

	items := []completionItem{}
	for _, kw := range keywords {
		items = append(items, completionItem{Label: kw.word, Kind: 14, Detail: kw.help})
	}
	for _, snip := range snippets {
		items = append(items, completionItem{
			Label: snip.label, Kind: 15, Detail: snip.detail,
			InsertText: snip.insert, InsertTextFormat: 2,
		})
	}
	seen := map[string]bool{}
	addName := func(label string, kind int, detail string) {
		if label == "" || seen[label] {
			return
		}
		seen[label] = true
		items = append(items, completionItem{Label: label, Kind: kind, Detail: detail})
	}
	if result != nil && result.info != nil {
		for name, sig := range result.info.Tasks {
			addName(name, 3, sig.Signature())
		}
		for name := range result.info.Groups {
			addName(name, 7, "group "+name)
		}
		for name, typ := range result.info.GlobalTypes {
			addName(name, 6, typ.String())
		}
	}
	if result != nil && result.known != nil {
		for name := range result.known.Tasks {
			addName(name, 3, "task")
		}
		for name := range result.known.Groups {
			addName(name, 7, "group "+name)
		}
	}
	// Variables assigned in the open document (locals included).
	for _, name := range assignedNames(doc.text) {
		addName(name, 6, "variable")
	}
	return items
}

var assignRe = regexp.MustCompile(`(?m)^[ \t]*(?:keep[ \t]+)?([a-z_][a-zA-Z0-9_]*)[ \t]*=[^=]`)

func assignedNames(text string) []string {
	var names []string
	for _, match := range assignRe.FindAllStringSubmatch(text, -1) {
		names = append(names, match[1])
	}
	return names
}

// dotTarget returns the name before a trailing dot (allowing a
// partial field name after it), or "".
func dotTarget(before string) string {
	trimmed := strings.TrimRight(before, " \t")
	// before already excludes the partial word being typed.
	if !strings.HasSuffix(trimmed, ".") {
		return ""
	}
	trimmed = strings.TrimSuffix(trimmed, ".")
	start := len(trimmed)
	for start > 0 && isWordRune(rune(trimmed[start-1])) {
		start--
	}
	return trimmed[start:]
}

func (s *Server) dotCompletions(target string, result *checkResult) []completionItem {
	items := []completionItem{}
	if result == nil {
		return items
	}
	groupName := ""
	if result.info != nil {
		if typ, ok := result.info.GlobalTypes[target]; ok {
			groupName = typ.Name
			if groupName == "" {
				// list/text built-ins
				for _, name := range []string{"length", "first", "last"} {
					items = append(items, completionItem{Label: name, Kind: 5, Detail: typ.String() + " ." + name})
				}
			}
		}
		if group, ok := result.info.Groups[groupName]; ok {
			for _, field := range group.Fields {
				items = append(items, completionItem{
					Label: field.Name, Kind: 5,
					Detail: groupName + "." + field.Name + " " + field.Type.String(),
				})
			}
		}
		for name, sig := range result.info.Methods[groupName] {
			items = append(items, completionItem{Label: name, Kind: 3, Detail: sig.Signature()})
		}
	}
	if len(items) == 0 && result.known != nil {
		// Checker failed (mid-typing): offer every known field.
		fields := map[string]bool{}
		for _, groupFields := range result.known.GroupFields {
			for field := range groupFields {
				fields[field] = true
			}
		}
		names := make([]string, 0, len(fields))
		for field := range fields {
			names = append(names, field)
		}
		sort.Strings(names)
		for _, field := range names {
			items = append(items, completionItem{Label: field, Kind: 5, Detail: "field"})
		}
		for method := range result.known.Methods {
			items = append(items, completionItem{Label: method, Kind: 3, Detail: "method"})
		}
	}
	return items
}

func (s *Server) hover(raw json.RawMessage) any {
	var params textDocumentPosition
	if json.Unmarshal(raw, &params) != nil {
		return nil
	}
	doc, result := s.docFor(params.TextDocument.URI)
	word, _ := wordAt(doc.text, params.Position)
	if word == "" {
		return nil
	}
	hover := func(markdown string) any {
		return map[string]any{
			"contents": map[string]any{"kind": "markdown", "value": markdown},
		}
	}
	if result != nil && result.info != nil {
		if sig, ok := result.info.Tasks[word]; ok {
			text := "```tricks\n" + sig.Signature() + "\n```"
			if sig.CanFail {
				text += "\n\nThis task can fail: handle it with try or or else."
			}
			return hover(text)
		}
		if group, ok := result.info.Groups[word]; ok {
			var b strings.Builder
			b.WriteString("```tricks\na " + word + " has\n")
			for _, field := range group.Fields {
				b.WriteString("    " + field.Name + " " + field.Type.String() + "\n")
			}
			b.WriteString("```")
			return hover(b.String())
		}
		if typ, ok := result.info.GlobalTypes[word]; ok {
			return hover("```tricks\n" + word + " " + typ.String() + "\n```")
		}
		for groupName, methods := range result.info.Methods {
			if sig, ok := methods[word]; ok {
				return hover("```tricks\n" + sig.Signature() + "\n```\n\nMethod of " + groupName + ".")
			}
		}
	}
	for _, kw := range keywords {
		if kw.word == word {
			return hover(kw.help)
		}
	}
	return nil
}

func (s *Server) formatting(raw json.RawMessage) any {
	var params struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
	}
	if json.Unmarshal(raw, &params) != nil {
		return []any{}
	}
	doc, _ := s.docFor(params.TextDocument.URI)
	formatted, err := format.Source(doc.path, doc.text)
	if err != nil || formatted == doc.text {
		return []any{}
	}
	lines := strings.Split(strings.ReplaceAll(doc.text, "\r\n", "\n"), "\n")
	return []any{map[string]any{
		"range": lspRange{
			Start: position{0, 0},
			End:   position{len(lines), 0},
		},
		"newText": formatted,
	}}
}

var addUseRe = regexp.MustCompile(`Add use ([a-z]+) at the very top`)

// codeActions offers quick fixes for the diagnostics in range:
// add a missing use line, and wrap an unhandled-failure line in
// try/catch.
func (s *Server) codeActions(raw json.RawMessage) any {
	var params struct {
		TextDocument struct {
			URI string `json:"uri"`
		} `json:"textDocument"`
		Context struct {
			Diagnostics []diagnostic `json:"diagnostics"`
		} `json:"context"`
	}
	if json.Unmarshal(raw, &params) != nil {
		return []any{}
	}
	doc, _ := s.docFor(params.TextDocument.URI)
	actions := []any{}
	edit := func(r lspRange, newText string) map[string]any {
		return map[string]any{
			"changes": map[string]any{
				params.TextDocument.URI: []any{
					map[string]any{"range": r, "newText": newText},
				},
			},
		}
	}
	for _, diag := range params.Context.Diagnostics {
		data, _ := diag.Data.(map[string]any)
		fix, _ := data["fix"].(string)
		if fix == "" {
			// The client may not echo data back; the message
			// carries the same Fix text.
			if idx := strings.Index(diag.Message, "Fix: "); idx >= 0 {
				fix = diag.Message[idx+len("Fix: "):]
			}
		}
		if match := addUseRe.FindStringSubmatch(fix); match != nil {
			actions = append(actions, map[string]any{
				"title": "Add use " + match[1] + " at the top",
				"kind":  "quickfix",
				"edit": edit(lspRange{Start: position{0, 0}, End: position{0, 0}},
					"use "+match[1]+"\n"),
			})
			continue
		}
		if strings.Contains(fix, "Wrap it in try") {
			lineNo := diag.Range.Start.Line
			line := lineAt(doc.text, lineNo)
			indent := line[:len(line)-len(strings.TrimLeft(line, " "))]
			wrapped := indent + "try\n" +
				indent + "    " + strings.TrimSpace(line) + "\n" +
				indent + "catch problem\n" +
				indent + "    say \"Something went wrong: [problem]\""
			actions = append(actions, map[string]any{
				"title": "Wrap in try/catch",
				"kind":  "quickfix",
				"edit": edit(lspRange{
					Start: position{lineNo, 0},
					End:   position{lineNo, utf16Len([]rune(line), len([]rune(line)))},
				}, wrapped),
			})
		}
	}
	return actions
}
