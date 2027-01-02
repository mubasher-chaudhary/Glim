package lsp

import (
	"path/filepath"
	"strings"
	"testing"
)

// use tui without the library installed reports on the use
// line, naming it an Official Tricks library with the simple
// install command — never tricks tiki install.
func TestDiagnosticsMissingOfficialTUI(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "main.trx")
	uri := pathToURI(path)
	client, done := startClient(t)
	client.initialize()

	client.send("textDocument/didOpen", 0, map[string]any{
		"textDocument": map[string]any{
			"uri": uri, "languageId": "tricks", "version": 1,
			"text": "use tui\n\nscreen \"Todo\"\n    title \"My Todos\"\n\nstart screen\n",
		},
	})
	diags := client.awaitDiagnostics(uri, 1)
	if len(diags) != 1 {
		t.Fatalf("diagnostics = %+v, want exactly one", diags)
	}
	diag := diags[0]
	if diag.Range.Start.Line != 0 {
		t.Errorf("diagnostic line = %d, want 0 (the use tui line)", diag.Range.Start.Line)
	}
	if !strings.Contains(diag.Message,
		"tui is an Official Tricks library, but it is not installed in this project.") {
		t.Errorf("message = %q, want the official-library wording", diag.Message)
	}
	if !strings.Contains(diag.Message, "Fix: Install it with: tiki install tui") {
		t.Errorf("message = %q, want the simple install fix", diag.Message)
	}
	if strings.Contains(diag.Message, "tricks tiki install") {
		t.Errorf("message = %q, must not suggest tricks tiki install for an official library",
			diag.Message)
	}
	client.shutdown(done, 0)
}
