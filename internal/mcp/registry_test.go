// SPDX-License-Identifier: MIT

package mcp

import (
	"context"
	"encoding/json"
	"testing"
)

func noopHandler(context.Context, json.RawMessage) (any, error) { return nil, nil }

// Typical case: tools are listed in registration order and can be looked up by
// name. Limit case: an empty registry has an empty list.
func TestRegistryRegisterAndList(t *testing.T) {
	r := NewRegistry()
	if len(r.List()) != 0 {
		t.Fatalf("empty registry listed %v", r.List())
	}
	first := Tool{Name: "first", Description: "first tool", InputSchema: Schema{Type: "object"}, Handler: noopHandler}
	second := Tool{Name: "second", Description: "second tool", InputSchema: Schema{Type: "object"}, Handler: noopHandler}
	if err := r.Register(first); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(second); err != nil {
		t.Fatal(err)
	}
	got := r.List()
	if len(got) != 2 || got[0].Name != "first" || got[1].Name != "second" {
		t.Fatalf("tools = %v", got)
	}
	tool, ok := r.Get("second")
	if !ok || tool.Description != "second tool" {
		t.Fatalf("Get(second) = %+v, %v", tool, ok)
	}
	if _, ok := r.Get("missing"); ok {
		t.Fatal("unknown tool was found")
	}
}

// Invalid case: a duplicated name, empty name, missing handler or non-object
// schema is rejected before the server can advertise a broken tool.
func TestRegistryRejectsBadTools(t *testing.T) {
	valid := Tool{Name: "ok", InputSchema: Schema{Type: "object"}, Handler: noopHandler}
	cases := []struct {
		name string
		tool Tool
	}{
		{"empty", Tool{InputSchema: Schema{Type: "object"}, Handler: noopHandler}},
		{"handler", Tool{Name: "nil", InputSchema: Schema{Type: "object"}}},
		{"schema", Tool{Name: "bad", InputSchema: Schema{Type: "array"}, Handler: noopHandler}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := NewRegistry().Register(tc.tool); err == nil {
				t.Fatal("bad tool was accepted")
			}
		})
	}
	r := NewRegistry()
	if err := r.Register(valid); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(valid); err == nil {
		t.Fatal("duplicate tool was accepted")
	}
}
