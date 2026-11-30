// SPDX-License-Identifier: MIT

package doc

import (
	"encoding/json"
	"fmt"
	"regexp"
)

// Kind names the document family a template describes. A template supplies
// values only; the composer for its kind owns the layout logic.
type Kind string

const (
	KindPedigree Kind = "pedigree"
	KindFlyer    Kind = "flyer"
)

// Template is a validated document template: its identity, page metadata and
// the printable style it carries. Pedigree templates fill Style; flyer
// templates fill Flyer.
type Template struct {
	ID          string
	Kind        Kind
	Generations int
	PageSize    string
	Orientation string
	Style       Style
	Flyer       FlyerStyle
}

type templateMeta struct {
	Schema      int    `json:"schema"`
	Kind        string `json:"kind"`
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
	if meta.Page.Size != "A4" {
		return Template{}, fmt.Errorf("doc: unsupported template page size %q", meta.Page.Size)
	}
	if meta.Page.Orientation != "portrait" {
		return Template{}, fmt.Errorf("doc: unsupported template orientation %q", meta.Page.Orientation)
	}
	kind := Kind(meta.Kind)
	if kind == "" {
		kind = KindPedigree
	}
	base := Template{
		ID:          meta.ID,
		Kind:        kind,
		Generations: meta.Generations,
		PageSize:    meta.Page.Size,
		Orientation: meta.Page.Orientation,
	}
	switch kind {
	case KindPedigree:
		if meta.Generations < 3 || meta.Generations > 6 {
			return Template{}, fmt.Errorf("doc: template generations %d outside 3..6", meta.Generations)
		}
		style, err := LoadStyle(raw)
		if err != nil {
			return Template{}, err
		}
		style.Generations = meta.Generations
		base.Style = style
		return base, nil
	case KindFlyer:
		if meta.Generations != 0 {
			return Template{}, fmt.Errorf("doc: flyer template must not declare generations")
		}
		style, err := LoadFlyerStyle(raw)
		if err != nil {
			return Template{}, err
		}
		base.Flyer = style
		return base, nil
	default:
		return Template{}, fmt.Errorf("doc: unknown template kind %q", meta.Kind)
	}
}
