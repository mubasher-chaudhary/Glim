package lsp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// client drives a Server over pipes, like an editor would.
type client struct {
	t      *testing.T
	writer io.Writer
	msgs   chan rpcMessage
	notes  []rpcMessage
}

func startClient(t *testing.T) (*client, chan int) {
	t.Helper()
	clientToServerR, clientToServerW := io.Pipe()
	serverToClientR, serverToClientW := io.Pipe()
	server := NewServer(clientToServerR, serverToClientW)
	done := make(chan int, 1)
	go func() { done <- server.Serve() }()
	c := &client{t: t, writer: clientToServerW, msgs: make(chan rpcMessage, 64)}
	// A real editor reads continuously; do the same so the
	// server never blocks writing a notification.
	go c.pump(bufio.NewReader(serverToClientR))
	return c, done
}

func (c *client) send(method string, id int, params any) {
	c.t.Helper()
	msg := map[string]any{"jsonrpc": "2.0", "method": method}
	if id > 0 {
		msg["id"] = id
	}
	if params != nil {
		msg["params"] = params
	}
	body, _ := json.Marshal(msg)
	fmt.Fprintf(c.writer, "Content-Length: %d\r\n\r\n%s", len(body), body)
}

// pump reads server messages into the channel.
func (c *client) pump(reader *bufio.Reader) {
	for {
		length := -1
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if line == "" {
				break
			}
			if name, value, ok := strings.Cut(line, ":"); ok &&
				strings.EqualFold(strings.TrimSpace(name), "Content-Length") {
				length, _ = strconv.Atoi(strings.TrimSpace(value))
			}
		}
		body := make([]byte, length)
		if _, err := io.ReadFull(reader, body); err != nil {
			return
		}
		var msg rpcMessage
		if json.Unmarshal(body, &msg) == nil {
			c.msgs <- msg
		}
	}
}

// readOne returns the next server message, with a timeout so a
// hung server fails the test instead of hanging it.
func (c *client) readOne() rpcMessage {
	c.t.Helper()
	select {
	case msg := <-c.msgs:
		return msg
	case <-time.After(10 * time.Second):
		c.t.Fatal("timed out waiting for server message")
		return rpcMessage{}
	}
}

// awaitReply collects notifications until the reply to id.
func (c *client) awaitReply(id int) rpcMessage {
	c.t.Helper()
	for {
		msg := c.readOne()
		if len(msg.ID) > 0 && string(msg.ID) == strconv.Itoa(id) {
			return msg
		}
		c.notes = append(c.notes, msg)
	}
}

// awaitDiagnostics reads notifications until a publishDiagnostics
// for uri with wantCount diagnostics (or any, if wantCount < 0)
// arrives, and returns its diagnostics.
func (c *client) awaitDiagnostics(uri string, wantCount int) []diagnostic {
	c.t.Helper()
	for {
		var msg rpcMessage
		if len(c.notes) > 0 {
			msg = c.notes[0]
			c.notes = c.notes[1:]
		} else {
			msg = c.readOne()
		}
		if msg.Method != "textDocument/publishDiagnostics" {
			continue
		}
		var params struct {
			URI         string       `json:"uri"`
			Diagnostics []diagnostic `json:"diagnostics"`
		}
		if json.Unmarshal(msg.Params, &params) != nil || params.URI != uri {
			continue
		}
		if wantCount >= 0 && len(params.Diagnostics) != wantCount {
			continue
		}
		return params.Diagnostics
	}
}

func (c *client) initialize() {
	c.t.Helper()
	c.send("initialize", 1, map[string]any{"capabilities": map[string]any{}})
	reply := c.awaitReply(1)
	if !strings.Contains(string(reply.Result), "textDocumentSync") {
		c.t.Fatalf("initialize result = %s", reply.Result)
	}
	c.send("initialized", 0, map[string]any{})
}

func (c *client) shutdown(done chan int, wantCode int) {
	c.t.Helper()
	c.send("shutdown", 99, nil)
	c.awaitReply(99)
	c.send("exit", 0, nil)
	select {
	case code := <-done:
		if code != wantCode {
			c.t.Fatalf("exit code = %d, want %d", code, wantCode)
		}
	case <-time.After(10 * time.Second):
		c.t.Fatal("server did not exit")
	}
}

func TestDiagnosticsAppearAndClear(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "main.glim")
	uri := pathToURI(path)
	client, done := startClient(t)
	client.initialize()

	client.send("textDocument/didOpen", 0, map[string]any{
		"textDocument": map[string]any{
			"uri": uri, "languageId": "glim", "version": 1,
			"text": "age = 16\nage = \"sixteen\"\nsay age\n",
		},
	})
	diags := client.awaitDiagnostics(uri, 1)
	if diags[0].Severity != 1 {
		t.Errorf("severity = %d, want Error (1)", diags[0].Severity)
	}
	if diags[0].Range.Start.Line != 1 {
		t.Errorf("diagnostic line = %d, want 1 (second line)", diags[0].Range.Start.Line)
	}
	if !strings.Contains(diags[0].Message, "is number, so it cannot be given text") ||
		!strings.Contains(diags[0].Message, "Fix:") {
		t.Errorf("message = %q", diags[0].Message)
	}

	client.send("textDocument/didChange", 0, map[string]any{
		"textDocument":   map[string]any{"uri": uri, "version": 2},
		"contentChanges": []any{map[string]any{"text": "age = 16\nsay age\n"}},
	})
	client.awaitDiagnostics(uri, 0)
	client.shutdown(done, 0)
}

func TestExitWithoutShutdown(t *testing.T) {
	client, done := startClient(t)
	client.initialize()
	client.send("exit", 0, nil)
	select {
	case code := <-done:
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("server did not exit")
	}
}

func TestCrossFileDiagnostics(t *testing.T) {
	dir := t.TempDir()
	mainPath := filepath.Join(dir, "main.glim")
	helperPath := filepath.Join(dir, "helper.glim")
	os.WriteFile(mainPath, []byte("say greet \"Ali\"\n"), 0o644)
	os.WriteFile(helperPath, []byte("to greet name text returns text\n    give \"Hello [name]\"\n"), 0o644)

	client, done := startClient(t)
	client.initialize()
	mainURI, helperURI := pathToURI(mainPath), pathToURI(helperPath)
	client.send("textDocument/didOpen", 0, map[string]any{
		"textDocument": map[string]any{
			"uri": mainURI, "languageId": "glim", "version": 1,
			"text": "say greet \"Ali\"\n",
		},
	})
	client.awaitDiagnostics(mainURI, 0)

	// Break the helper: greet now gives a number, so main's say
	// still works but the declared return type is wrong.
	client.send("textDocument/didOpen", 0, map[string]any{
		"textDocument": map[string]any{
			"uri": helperURI, "languageId": "glim", "version": 1,
			"text": "to greet name text returns text\n    give 42\n",
		},
	})
	diags := client.awaitDiagnostics(helperURI, 1)
	if !strings.Contains(diags[0].Message, "text") {
		t.Errorf("helper diagnostic = %q", diags[0].Message)
	}
	client.shutdown(done, 0)
}

func TestURIPathRoundTrip(t *testing.T) {
	if got := uriToPath("file:///C:/Users/Mubashir/my%20app/main.glim"); got != filepath.FromSlash("C:/Users/Mubashir/my app/main.glim") {
		t.Errorf("windows uri -> %q", got)
	}
	if got := uriToPath("file:///home/user/main.glim"); got != "/home/user/main.glim" {
		t.Errorf("unix uri -> %q", got)
	}
	uri := pathToURI(filepath.Join(string(filepath.Separator), "home", "user", "my app", "main.glim"))
	if !strings.Contains(uri, "my%20app") {
		t.Errorf("path -> uri %q", uri)
	}
}

func TestUTF16Columns(t *testing.T) {
	// An emoji before the error: rune column 9, UTF-16 column 10.
	text := "say \"😀\" + 1\n"
	d := makeDiagnostic(text, 1, 9, 1, "what", "fix")
	if d.Range.Start.Character != 9 {
		t.Errorf("utf16 start = %d, want 9", d.Range.Start.Character)
	}
}
