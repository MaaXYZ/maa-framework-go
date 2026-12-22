package maa

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/MaaXYZ/maa-framework-go/v4/internal/rect"
	"github.com/MaaXYZ/maa-framework-go/v4/internal/target"
)

// Pipeline represents a collection of nodes that define a task flow. A task
// is a logical sequential structure of nodes connected in a specific order,
// representing the entire process from start to finish; its first node is
// the entry. A Pipeline is not safe for concurrent modification; callers
// must synchronize access.
type Pipeline struct {
	nodes map[string]*Node
}

// NewPipeline creates a new empty Pipeline.
func NewPipeline() *Pipeline {
	return &Pipeline{
		nodes: make(map[string]*Node),
	}
}

// MarshalJSON implements the json.Marshaler interface.
func (p *Pipeline) MarshalJSON() ([]byte, error) {
	return marshalJSON(p.nodes)
}

// UnmarshalJSON replaces the pipeline with a JSON object keyed by node name.
// Keys starting with "$" are ignored, matching the native parser.
// Each node decodes via [Node.UnmarshalJSON] and takes its Name from the map key.
// Anchor strings and string lists normalize to maps pointing to the containing node.
// An omitted anchor remains nil; an empty list or object becomes a non-nil empty map.
// See [Node] for anchor encoding and runtime semantics.
// JSON null decodes to an empty pipeline. On error the pipeline is unchanged.
func (p *Pipeline) UnmarshalJSON(data []byte) error {
	var nodes map[string]json.RawMessage
	if err := unmarshalJSON(data, &nodes); err != nil {
		return err
	}
	decoded := make(map[string]*Node, len(nodes))
	for name, raw := range nodes {
		if strings.HasPrefix(name, "$") {
			continue
		}
		normalized, err := normalizeNodeAnchor(raw, name)
		if err != nil {
			return err
		}
		var node Node
		if err := unmarshalJSON(normalized, &node); err != nil {
			return err
		}
		node.Name = name
		decoded[name] = &node
	}
	p.nodes = decoded
	return nil
}

// normalizeNodeAnchor rewrites a node's anchor shorthand — a single anchor
// name or a list of anchor names — into the object form resolved to the
// node's own name, matching the native parse_anchor. The object form and
// every other field pass through untouched; null and non-string array
// entries are errors, matching the native parser.
func normalizeNodeAnchor(data []byte, nodeName string) ([]byte, error) {
	var fields map[string]json.RawMessage
	if err := unmarshalJSON(data, &fields); err != nil {
		return nil, err
	}
	value, ok := fields["anchor"]
	if !ok {
		return data, nil
	}
	trimmed := bytes.TrimSpace(value)
	resolved := map[string]string{}
	switch {
	case trimmed[0] == '"':
		var anchor string
		if err := unmarshalJSON(trimmed, &anchor); err != nil {
			return nil, err
		}
		resolved[anchor] = nodeName
	case trimmed[0] == '[':
		var anchors StringList
		if err := unmarshalJSON(trimmed, &anchors); err != nil {
			return nil, err
		}
		for _, anchor := range anchors {
			resolved[anchor] = nodeName
		}
	case trimmed[0] == '{':
		return data, nil
	default:
		return nil, fmt.Errorf("anchor must be a string, array, or object")
	}
	encoded, err := marshalJSON(resolved)
	if err != nil {
		return nil, err
	}
	fields["anchor"] = encoded
	return marshalJSON(fields)
}

// AddNode adds a node to the pipeline and returns the pipeline for chaining.
func (p *Pipeline) AddNode(node *Node) *Pipeline {
	p.nodes[node.Name] = node
	return p
}

// RemoveNode removes a node by name and returns the pipeline for chaining.
func (p *Pipeline) RemoveNode(name string) *Pipeline {
	delete(p.nodes, name)
	return p
}

// Clear resets the pipeline nodes; preserves chaining behavior.
func (p *Pipeline) Clear() *Pipeline {
	p.nodes = make(map[string]*Node)
	return p
}

// GetNode returns a node by name with an existence flag.
func (p *Pipeline) GetNode(name string) (*Node, bool) {
	node, ok := p.nodes[name]
	return node, ok
}

// HasNode reports whether a node with the given name exists.
func (p *Pipeline) HasNode(name string) bool {
	_, ok := p.nodes[name]
	return ok
}

// Len returns the number of nodes in the pipeline.
func (p *Pipeline) Len() int {
	return len(p.nodes)
}

// Rect is a [4]int rectangle: x, y, width, height. It is the Go type for
// pipeline ROI offsets, action target offsets, and result boxes.
//
// JSON decodes [x, y] as a 1x1 rectangle at (x, y) and [x, y, w, h] as-is,
// mirroring the upstream pipeline parser; null, any other length, or a
// non-integer element is an error and leaves the rectangle unchanged. The
// zero value is omitted by the encoding/json "omitzero" option, so pipeline
// defaults and parent-node inheritance apply.
type Rect = rect.Rect

// Target identifies a pipeline v2 ROI or action position: true for the current
// recognition box (or the full image for an ROI), a node or [Anchor] name, or
// a rectangle. JSON points [x, y] are normalized to [x, y, 1, 1]. Names are
// passed through unvalidated: an empty name or a malformed [Anchor] prefix
// fails when the pipeline is parsed. A zero Target is unspecified and cannot
// be encoded; decoding an explicit JSON null target is an error.
type Target = target.Target

// NewTargetBool creates the current-result/full-image target when val is true.
// False is not a valid pipeline target and fails JSON encoding.
func NewTargetBool(val bool) Target {
	return target.NewBool(val)
}

// NewTargetString creates a target that refers to a node name or [Anchor] name.
func NewTargetString(val string) Target {
	return target.NewString(val)
}

// NewTargetRect creates a target for an explicit [x, y, width, height] rectangle.
func NewTargetRect(val Rect) Target {
	return target.NewRect(val)
}

// StringList is an ordered list of strings.
// JSON input may be a single string or an array of strings; a scalar
// normalizes to a one-element list. Non-nil lists marshal as arrays.
// In pipeline parameters, nil is omitted to inherit the existing/default
// value; an empty non-nil list clears it.
type StringList []string

// UnmarshalJSON normalizes a scalar string to a one-element list.
// Invalid input, including null, leaves the receiver unchanged.
func (s *StringList) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		return errors.New("string list: expected a string or array of strings")
	}
	if data[0] == '[' {
		var items []*string
		if err := unmarshalJSON(data, &items); err != nil {
			return fmt.Errorf("string list: %w", err)
		}
		list := make(StringList, len(items))
		for i, item := range items {
			if item == nil {
				return errors.New("string list: array items must all be strings")
			}
			list[i] = *item
		}
		*s = list
		return nil
	}
	var single string
	if err := unmarshalJSON(data, &single); err != nil {
		return fmt.Errorf("string list: expected a string or array of strings: %w", err)
	}
	*s = StringList{single}
	return nil
}

// ClassSelector selects a neural network class by index or label.
// Its zero value selects class index 0.
type ClassSelector struct {
	index   int
	label   string
	isLabel bool
}

// ClassIndex selects a class by its numeric index.
func ClassIndex(index int) ClassSelector { return ClassSelector{index: index} }

// ClassLabel selects a class by its label.
func ClassLabel(label string) ClassSelector {
	return ClassSelector{label: label, isLabel: true}
}

// IsIndex reports whether the selector selects by class index.
func (c ClassSelector) IsIndex() bool { return !c.isLabel }

// IsLabel reports whether the selector selects by class label.
func (c ClassSelector) IsLabel() bool { return c.isLabel }

// AsIndex returns the index, or an error if the selector holds a label.
func (c ClassSelector) AsIndex() (int, error) {
	if c.isLabel {
		return 0, errors.New("class selector is not an index")
	}
	return c.index, nil
}

// AsLabel returns the label, or an error if the selector holds an index.
func (c ClassSelector) AsLabel() (string, error) {
	if !c.isLabel {
		return "", errors.New("class selector is not a label")
	}
	return c.label, nil
}

// MarshalJSON encodes a selector as an integer or string.
// It returns an error for an index outside the int32 range, which the
// pipeline parser rejects.
func (c ClassSelector) MarshalJSON() ([]byte, error) {
	if c.isLabel {
		return marshalJSON(c.label)
	}
	if c.index < math.MinInt32 || c.index > math.MaxInt32 {
		return nil, fmt.Errorf("class selector: index %d outside the int32 range", c.index)
	}
	return marshalJSON(c.index)
}

// UnmarshalJSON accepts only an integer or string and leaves c unchanged on
// error. Indexes are limited to the int32 range the pipeline parser accepts.
func (c *ClassSelector) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		return errors.New("class selector: expected an integer or string")
	}
	if data[0] == '"' {
		var label string
		if err := unmarshalJSON(data, &label); err != nil {
			return fmt.Errorf("class selector: %w", err)
		}
		*c = ClassLabel(label)
		return nil
	}
	var index int
	if err := unmarshalJSON(data, &index); err != nil {
		return fmt.Errorf("class selector: expected an integer or string: %w", err)
	}
	if index < math.MinInt32 || index > math.MaxInt32 {
		return fmt.Errorf("class selector: index %d outside the int32 range", index)
	}
	*c = ClassIndex(index)
	return nil
}

// ClassSelectors is an ordered list of class indices and labels.
// JSON input may be a single integer or string, or an array of either.
// Non-nil lists marshal as arrays. In neural network parameters, nil is omitted
// to inherit the existing/default selection; an empty non-nil list clears the
// selection, matching all classes (detection results are still threshold-filtered).
type ClassSelectors []ClassSelector

// UnmarshalJSON normalizes a scalar to a one-element list. Invalid input,
// including null, leaves the receiver unchanged.
func (c *ClassSelectors) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) > 0 && data[0] == '[' {
		var selectors []ClassSelector
		if err := unmarshalJSON(data, &selectors); err != nil {
			return fmt.Errorf("class selectors: %w", err)
		}
		*c = selectors
		return nil
	}
	var selector ClassSelector
	if err := unmarshalJSON(data, &selector); err != nil {
		return err
	}
	*c = ClassSelectors{selector}
	return nil
}
