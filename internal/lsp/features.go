package lsp

import "encoding/json"

// Editor features beyond diagnostics (completion, hover,
// formatting, code actions) live here.
func (s *Server) completion(params json.RawMessage) any  { return []any{} }
func (s *Server) hover(params json.RawMessage) any       { return nil }
func (s *Server) formatting(params json.RawMessage) any  { return []any{} }
func (s *Server) codeActions(params json.RawMessage) any { return []any{} }
