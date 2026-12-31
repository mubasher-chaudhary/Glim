package lsp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const featureProgram = `a Todo has
    Id number
    Title text
    Done = no

to describe todo Todo returns text
    give todo.Title

item = Todo Id 1, Title "Buy milk"
say describe item
say item.Title
`

func openDoc(t *testing.T, client *client, dir, name, text string) (string, []diagnostic) {
	t.Helper()
	path := filepath.Join(dir, name)
	os.WriteFile(path, []byte(text), 0o644)
	uri := pathToURI(path)
	client.send("textDocument/didOpen", 0, map[string]any{
		"textDocument": map[string]any{
			"uri": uri, "languageId": "glim", "version": 1, "text": text,
		},
	})
	diags := client.awaitDiagnostics(uri, -1)
	return uri, diags
}

func TestCompletionAndHover(t *testing.T) {
	dir := t.TempDir()
	client, done := startClient(t)
	client.initialize()
	uri, _ := openDoc(t, client, dir, "main.glim", featureProgram)

	client.send("textDocument/completion", 2, map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": 10, "character": 4},
	})
	reply := client.awaitReply(2)
	var items []completionItem
	if err := json.Unmarshal(reply.Result, &items); err != nil {
		t.Fatal(err)
	}
	labels := map[string]completionItem{}
	for _, item := range items {
		labels[item.Label] = item
	}
	for _, want := range []string{"say", "get route", "describe", "Todo", "item"} {
		if _, ok := labels[want]; !ok {
			t.Errorf("completion missing %q", want)
		}
	}
	if labels["get route"].InsertTextFormat != 2 {
		t.Error("route snippet is not a snippet")
	}
	if !strings.Contains(labels["describe"].Detail, "returns text") {
		t.Errorf("describe detail = %q", labels["describe"].Detail)
	}

	// Dot completion on item. (line 10 is "say item.Title";
	// position just after the dot).
	client.send("textDocument/completion", 3, map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": 10, "character": 9},
	})
	reply = client.awaitReply(3)
	items = nil
	json.Unmarshal(reply.Result, &items)
	found := false
	for _, item := range items {
		if item.Label == "Title" {
			found = true
		}
	}
	if !found {
		t.Errorf("dot completion = %+v, want Title field", items)
	}

	// Hover over describe in "say describe item" (line 9).
	client.send("textDocument/hover", 4, map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"position":     map[string]any{"line": 9, "character": 6},
	})
	reply = client.awaitReply(4)
	if !strings.Contains(string(reply.Result), "describe todo Todo returns text") {
		t.Errorf("hover = %s", reply.Result)
	}
	client.shutdown(done, 0)
}

func TestFormattingAndCodeActions(t *testing.T) {
	dir := t.TempDir()
	client, done := startClient(t)
	client.initialize()

	uri, _ := openDoc(t, client, dir, "main.glim", "age=16\nsay age")
	client.send("textDocument/formatting", 2, map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"options":      map[string]any{"tabSize": 4, "insertSpaces": true},
	})
	reply := client.awaitReply(2)
	if !strings.Contains(string(reply.Result), "age = 16") {
		t.Errorf("formatting edit = %s", reply.Result)
	}

	// Missing use web: route without the use line.
	webURI, diags := openDoc(t, client, t.TempDir(), "main.glim", "get \"/\"\n    give \"hi\"\n\nstart 8080\n")
	client.send("textDocument/codeAction", 3, map[string]any{
		"textDocument": map[string]any{"uri": webURI},
		"range":        diags[0].Range,
		"context":      map[string]any{"diagnostics": diags},
	})
	reply = client.awaitReply(3)
	if !strings.Contains(string(reply.Result), "Add use web") ||
		!strings.Contains(string(reply.Result), "use web\\n") {
		t.Errorf("code action = %s", reply.Result)
	}
	client.shutdown(done, 0)
}

func TestWrapInTryCodeAction(t *testing.T) {
	dir := t.TempDir()
	client, done := startClient(t)
	client.initialize()
	program := "to divide a number, b number returns number\n" +
		"    if b = 0 then fail \"Cannot divide by zero\"\n" +
		"    give a\n" +
		"\n" +
		"result = divide 10, 2\n" +
		"say result\n"
	uri, diags := openDoc(t, client, dir, "main.glim", program)
	client.send("textDocument/codeAction", 2, map[string]any{
		"textDocument": map[string]any{"uri": uri},
		"range":        diags[0].Range,
		"context":      map[string]any{"diagnostics": diags},
	})
	reply := client.awaitReply(2)
	if !strings.Contains(string(reply.Result), "Wrap in try/catch") ||
		!strings.Contains(string(reply.Result), "catch problem") {
		t.Errorf("code action = %s (diagnostic %q)", reply.Result, diags[0].Message)
	}
	client.shutdown(done, 0)
}
