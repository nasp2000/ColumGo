// SPDX-License-Identifier: MIT

package mcp

import (
	"errors"
	"math"
	"sort"

	"github.com/nasp2000/columgo/internal/i18n"
)

// Property is one declared argument of a tool. The type is a JSON Schema
// primitive; the description is catalogue text shown to the client.
type Property struct {
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
}

// Schema is the object schema of a tool's arguments. It is written by hand in
// the registry, so a client can discover every tool before calling it.
type Schema struct {
	Type       string              `json:"type"`
	Properties map[string]Property `json:"properties,omitempty"`
	Required   []string            `json:"required,omitempty"`
}

// Validate checks that every required argument is present and that supplied
// arguments have the declared primitive type. Errors come from the catalogue.
func (s Schema) Validate(cat *i18n.Catalog, args map[string]any) error {
	for _, name := range s.Required {
		if _, ok := args[name]; !ok {
			return errors.New(cat.Tf("mcp.error.argument.required", name))
		}
	}
	names := make([]string, 0, len(s.Properties))
	for name := range s.Properties {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		value, ok := args[name]
		if !ok || value == nil {
			continue
		}
		if !matchesType(value, s.Properties[name].Type) {
			return errors.New(cat.Tf("mcp.error.argument.type", name, s.Properties[name].Type))
		}
	}
	return nil
}

func matchesType(value any, want string) bool {
	switch want {
	case "string":
		_, ok := value.(string)
		return ok
	case "integer":
		n, ok := value.(float64)
		return ok && math.Trunc(n) == n
	case "number":
		_, ok := value.(float64)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "array":
		_, ok := value.([]any)
		return ok
	default:
		return true
	}
}
