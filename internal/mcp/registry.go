// SPDX-License-Identifier: MIT

package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

// Handler runs one registered tool. Arguments arrive as a JSON object and the
// result is marshalled into the tool's text content by the server.
type Handler func(context.Context, json.RawMessage) (any, error)

// Tool is the public description of a callable operation plus its handler.
// Handler is hidden from JSON so tools/list returns protocol data only.
type Tool struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	InputSchema Schema  `json:"inputSchema"`
	Handler     Handler `json:"-"`
}

// Registry holds tools in registration order. Names are explicit: nothing is
// discovered by reflection and a duplicated name is rejected at startup.
type Registry struct {
	byName map[string]Tool
	order  []string
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{byName: map[string]Tool{}}
}

// Register adds one tool. Empty names, missing handlers and non-object schemas
// are programming errors and are rejected before the server starts.
func (r *Registry) Register(tool Tool) error {
	name := strings.TrimSpace(tool.Name)
	if name == "" {
		return errors.New("mcp: tool name is empty")
	}
	if tool.Handler == nil {
		return errors.New("mcp: tool handler is nil: " + name)
	}
	if tool.InputSchema.Type != "object" {
		return errors.New("mcp: tool schema is not an object: " + name)
	}
	if _, exists := r.byName[name]; exists {
		return errors.New("mcp: tool registered twice: " + name)
	}
	tool.Name = name
	r.byName[name] = tool
	r.order = append(r.order, name)
	return nil
}

// List returns the registered tools in registration order.
func (r *Registry) List() []Tool {
	out := make([]Tool, 0, len(r.order))
	for _, name := range r.order {
		out = append(out, r.byName[name])
	}
	return out
}

// Get looks up one tool by its protocol name.
func (r *Registry) Get(name string) (Tool, bool) {
	tool, ok := r.byName[name]
	return tool, ok
}
