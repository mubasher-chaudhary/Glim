// Package lsp is Tricks's language server: JSON-RPC 2.0 over stdio
// with Content-Length framing, speaking just enough LSP for
// editors to show Tricks's friendly errors while typing, complete
// names, hover for types, format, and offer quick fixes.
//
// Diagnostics come from the same lexer, parser and checker as
// tricks check, so the editor and the command line always agree.
package lsp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"

	"github.com/mubasher-chaudhary/Tricks/internal/version"
)

// Server is one LSP session over a pair of streams.
type Server struct {
	in  *bufio.Reader
	out io.Writer
	mu  sync.Mutex

	docs     map[string]*document // by URI
	shutdown bool
	// lastCheck caches the most recent project check per folder,
	// for completion and hover.
	lastCheck map[string]*checkResult
}

type document struct {
	uri     string
	path    string
	text    string
	version int
}

// NewServer creates a server reading from in and writing to out.
func NewServer(in io.Reader, out io.Writer) *Server {
	return &Server{
		in:        bufio.NewReader(in),
		out:       out,
		docs:      map[string]*document{},
		lastCheck: map[string]*checkResult{},
	}
}

// Serve runs the session until exit or EOF and returns the
// process exit code: 0 after a proper shutdown, 1 if the client
// exits without shutting down (per the LSP specification).
func (s *Server) Serve() int {
	for {
		msg, err := s.readMessage()
		if err != nil {
			return 0
		}
		if code, done := s.handle(msg); done {
			return code
		}
	}
}

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (s *Server) readMessage() (*rpcMessage, error) {
	length := -1
	for {
		line, err := s.in.ReadString('\n')
		if err != nil {
			return nil, err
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
	if length < 0 {
		return nil, fmt.Errorf("missing Content-Length")
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(s.in, body); err != nil {
		return nil, err
	}
	var msg rpcMessage
	if err := json.Unmarshal(body, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

func (s *Server) send(msg *rpcMessage) {
	msg.JSONRPC = "2.0"
	body, err := json.Marshal(msg)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	fmt.Fprintf(s.out, "Content-Length: %d\r\n\r\n%s", len(body), body)
}

func (s *Server) reply(id json.RawMessage, result any) {
	raw, _ := json.Marshal(result)
	s.send(&rpcMessage{ID: id, Result: raw})
}

func (s *Server) replyError(id json.RawMessage, code int, message string) {
	s.send(&rpcMessage{ID: id, Error: &rpcError{Code: code, Message: message}})
}

func (s *Server) notify(method string, params any) {
	raw, _ := json.Marshal(params)
	s.send(&rpcMessage{Method: method, Params: raw})
}

// handle dispatches one message. done=true ends the session.
func (s *Server) handle(msg *rpcMessage) (int, bool) {
	isRequest := len(msg.ID) > 0 && string(msg.ID) != "null"
	switch msg.Method {
	case "initialize":
		s.reply(msg.ID, map[string]any{
			"capabilities": map[string]any{
				"textDocumentSync":           1, // full document sync
				"completionProvider":         map[string]any{"triggerCharacters": []string{"."}},
				"hoverProvider":              true,
				"documentFormattingProvider": true,
				"codeActionProvider":         true,
			},
			"serverInfo": map[string]any{"name": "tricks lsp", "version": version.Version},
		})
	case "initialized":
		// Nothing to do.
	case "shutdown":
		s.shutdown = true
		s.reply(msg.ID, nil)
	case "exit":
		if s.shutdown {
			return 0, true
		}
		return 1, true
	case "textDocument/didOpen":
		var params struct {
			TextDocument struct {
				URI     string `json:"uri"`
				Version int    `json:"version"`
				Text    string `json:"text"`
			} `json:"textDocument"`
		}
		if json.Unmarshal(msg.Params, &params) == nil {
			doc := &document{
				uri: params.TextDocument.URI, version: params.TextDocument.Version,
				text: params.TextDocument.Text, path: uriToPath(params.TextDocument.URI),
			}
			s.docs[doc.uri] = doc
			s.publishDiagnostics(doc)
		}
	case "textDocument/didChange":
		var params struct {
			TextDocument struct {
				URI     string `json:"uri"`
				Version int    `json:"version"`
			} `json:"textDocument"`
			ContentChanges []struct {
				Text string `json:"text"`
			} `json:"contentChanges"`
		}
		if json.Unmarshal(msg.Params, &params) == nil && len(params.ContentChanges) > 0 {
			doc := s.docs[params.TextDocument.URI]
			if doc == nil {
				doc = &document{uri: params.TextDocument.URI, path: uriToPath(params.TextDocument.URI)}
				s.docs[doc.uri] = doc
			}
			doc.text = params.ContentChanges[len(params.ContentChanges)-1].Text
			doc.version = params.TextDocument.Version
			s.publishDiagnostics(doc)
		}
	case "textDocument/didClose":
		var params struct {
			TextDocument struct {
				URI string `json:"uri"`
			} `json:"textDocument"`
		}
		if json.Unmarshal(msg.Params, &params) == nil {
			doc := s.docs[params.TextDocument.URI]
			delete(s.docs, params.TextDocument.URI)
			s.notify("textDocument/publishDiagnostics", map[string]any{
				"uri": params.TextDocument.URI, "diagnostics": []any{},
			})
			if doc != nil {
				// Recheck through a still-open sibling so its
				// diagnostics reflect the saved state.
				for _, other := range s.docs {
					if dirOf(other.path) == dirOf(doc.path) {
						s.publishDiagnostics(other)
						break
					}
				}
			}
		}
	case "textDocument/completion":
		s.reply(msg.ID, s.completion(msg.Params))
	case "textDocument/hover":
		s.reply(msg.ID, s.hover(msg.Params))
	case "textDocument/formatting":
		s.reply(msg.ID, s.formatting(msg.Params))
	case "textDocument/codeAction":
		s.reply(msg.ID, s.codeActions(msg.Params))
	default:
		if isRequest {
			s.replyError(msg.ID, -32601, "tricks lsp does not support "+msg.Method+" yet")
		}
	}
	return 0, false
}
