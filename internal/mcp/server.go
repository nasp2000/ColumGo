// SPDX-License-Identifier: MIT

package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
)

// protocolVersion is the JSON-RPC MCP revision this server speaks. It is a
// protocol identifier, not interface text.
const protocolVersion = "2024-11-05"

// Standard JSON-RPC 2.0 error codes.
const (
	codeParseError     = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternalError  = -32603
)

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type contentItem struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type callResult struct {
	Content []contentItem `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

type callParams struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

type capabilities struct {
	Tools struct{} `json:"tools"`
}

type serverInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type initializeResult struct {
	ProtocolVersion string       `json:"protocolVersion"`
	Capabilities    capabilities `json:"capabilities"`
	ServerInfo      serverInfo   `json:"serverInfo"`
}

// Server serves explicit tools over JSON-RPC 2.0. It owns an open database
// path and a catalogue; every operation is delegated to internal/service.
type Server struct {
	dbPath  string
	version string
	cat     *i18n.Catalog
	tools   *Registry
}

// NewServer wires the fixed tool registry. A duplicated or malformed tool is a
// programming error and stops startup instead of hiding an unusable tool.
func NewServer(dbPath, version string, cat *i18n.Catalog) *Server {
	s := &Server{
		dbPath: dbPath, version: version, cat: cat, tools: NewRegistry(),
	}
	s.registerTools()
	return s
}

// Tools returns the registered tools for clients that use the library directly.
func (s *Server) Tools() []Tool { return s.tools.List() }

// Handle answers one JSON-RPC message, or a batch of them. A notification has
// no answer and therefore returns nil.
func (s *Server) Handle(ctx context.Context, raw []byte) []byte {
	out, _ := s.handleMessage(ctx, raw)
	return out
}

func (s *Server) handleMessage(ctx context.Context, raw []byte) ([]byte, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, false
	}
	if trimmed[0] == '[' {
		var items []json.RawMessage
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return s.parseError(), true
		}
		var out bytes.Buffer
		out.WriteByte('[')
		count := 0
		for _, item := range items {
			answer, ok := s.handleOne(ctx, bytes.TrimSpace(item))
			if !ok {
				continue
			}
			if count > 0 {
				out.WriteByte(',')
			}
			out.Write(answer)
			count++
		}
		if count == 0 {
			return nil, false
		}
		out.WriteByte(']')
		return out.Bytes(), true
	}
	return s.handleOne(ctx, trimmed)
}

func (s *Server) handleOne(ctx context.Context, raw []byte) ([]byte, bool) {
	var req request
	if err := json.Unmarshal(raw, &req); err != nil {
		return s.parseError(), true
	}
	if len(req.ID) == 0 || (bytes.Equal(bytes.TrimSpace(req.ID), []byte("null")) &&
		strings.HasPrefix(req.Method, "notifications/")) {
		return nil, false
	}
	id := req.ID
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	if req.JSONRPC != "2.0" {
		return s.fail(id, codeInvalidRequest, s.cat.T("mcp.error.request"), req.JSONRPC), true
	}
	switch req.Method {
	case "initialize":
		return s.reply(id, initializeResult{
			ProtocolVersion: protocolVersion,
			ServerInfo:      serverInfo{Name: s.cat.T("app.name"), Version: s.version},
		}), true
	case "ping":
		return s.reply(id, struct{}{}), true
	case "tools/list":
		return s.reply(id, struct {
			Tools []Tool `json:"tools"`
		}{s.tools.List()}), true
	case "tools/call":
		return s.call(ctx, id, req.Params), true
	default:
		return s.fail(id, codeMethodNotFound, s.cat.Tf("mcp.error.method", req.Method), nil), true
	}
}

func (s *Server) call(ctx context.Context, id, params json.RawMessage) []byte {
	var p callParams
	if len(params) == 0 || json.Unmarshal(params, &p) != nil {
		return s.fail(id, codeInvalidParams, s.cat.T("mcp.error.params"), nil)
	}
	tool, ok := s.tools.Get(p.Name)
	if !ok {
		return s.fail(id, codeInvalidParams, s.cat.Tf("mcp.error.tool.missing", p.Name), nil)
	}
	if p.Arguments == nil {
		p.Arguments = map[string]any{}
	}
	if err := tool.InputSchema.Validate(s.cat, p.Arguments); err != nil {
		return s.fail(id, codeInvalidParams, err.Error(), nil)
	}
	args, err := json.Marshal(p.Arguments)
	if err != nil {
		return s.fail(id, codeInternalError, s.cat.T("mcp.error.internal"), nil)
	}
	value, err := tool.Handler(ctx, args)
	if err != nil {
		return s.reply(id, callResult{
			Content: []contentItem{{Type: "text", Text: toolErrorText(s.cat, err)}},
			IsError: true,
		})
	}
	text, err := json.Marshal(value)
	if err != nil {
		return s.fail(id, codeInternalError, s.cat.T("mcp.error.internal"), nil)
	}
	return s.reply(id, callResult{
		Content: []contentItem{{Type: "text", Text: string(text)}},
	})
}

func toolErrorText(cat *i18n.Catalog, err error) string {
	if errors.Is(err, service.ErrFlyerTemplate) || errors.Is(err, service.ErrPedigreeTemplate) {
		return cat.T("mcp.error.template.wrong")
	}
	return service.ErrorText(cat, err)
}

func (s *Server) parseError() []byte {
	return s.fail(json.RawMessage("null"), codeParseError, s.cat.T("mcp.error.parse"), nil)
}

func (s *Server) reply(id json.RawMessage, result any) []byte {
	return marshal(response{JSONRPC: "2.0", ID: id, Result: result})
}

func (s *Server) fail(id json.RawMessage, code int, message string, data any) []byte {
	return marshal(response{
		JSONRPC: "2.0", ID: id,
		Error: &rpcError{Code: code, Message: message, Data: data},
	})
}

func marshal(value any) []byte {
	out, err := json.Marshal(value)
	if err != nil {
		return []byte(`{"jsonrpc":"2.0","id":null,"error":{"code":-32603,"message":"internal error"}}`)
	}
	return out
}

// Serve reads one JSON-RPC message per JSON value from r and writes one answer
// per request to w. It is the stdio transport used by the headless executable.
func Serve(ctx context.Context, r io.Reader, w io.Writer, s *Server) error {
	dec := json.NewDecoder(r)
	for {
		var raw json.RawMessage
		err := dec.Decode(&raw)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			if _, writeErr := w.Write(append(s.parseError(), '\n')); writeErr != nil {
				return writeErr
			}
			return err
		}
		out := s.Handle(ctx, raw)
		if len(out) == 0 {
			continue
		}
		if _, err := w.Write(append(out, '\n')); err != nil {
			return err
		}
	}
}
