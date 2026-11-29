// SPDX-License-Identifier: MIT

package doc

import (
	"encoding/json"
	"fmt"
	"regexp"
)

// Template is a validated document template: its identity, page metadata and
// the printable style it carries. The composition code owns the pedigree
// logic; a template only supplies values.
type Template struct {
	ID          string
	Generations int
	PageSize    string
	Orientation string
	Style       Style
}

type templateMeta struct {
	Schema      int    `json:"schema"`
	ID          string `json:"id"`
	Generations int    `json:"generations"`
	Page        struct {
		Size        string `json:"size"`
		Orientation string `json:"orientation"`
	} `json:"page"`
}

var templateIDPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// ParseTemplate validates a template document and returns its style. Only the
// A4 portrait schema the renderer supports is accepted; absent sizes and
// colours keep the values from DefaultStyle, while feature switches are read
// from the template.
func ParseTemplate(raw []byte) (Template, error) {
	var meta templateMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return Template{}, fmt.Errorf("doc: template is not valid JSON: %w", err)
	}
	if meta.Schema != 1 {
		return Template{}, fmt.Errorf("doc: unsupported template schema %d", meta.Schema)
	}
	if !templateIDPattern.MatchString(meta.ID) {
		return Template{}, fmt.Errorf("doc: invalid template id %q", meta.ID)
	}
	if meta.Generations < 3 || meta.Generations > 6 {
		return Template{}, fmt.Errorf("doc: template generations %d outside 3..6", meta.Generations)
	}
	if meta.Page.Size != "A4" {
		return Template{}, fmt.Errorf("doc: unsupported template page size %q", meta.Page.Size)
	}
	if meta.Page.Orientation != "portrait" {
		return Template{}, fmt.Errorf("doc: unsupported template orientation %q", meta.Page.Orientation)
	}
	style, err := LoadStyle(raw)
	if err != nil {
		return Template{}, err
	}
	style.Generations = meta.Generations
	return Template{
		ID:          meta.ID,
		Generations: meta.Generations,
		PageSize:    meta.Page.Size,
		Orientation: meta.Page.Orientation,
		Style:       style,
	}, nil
}
