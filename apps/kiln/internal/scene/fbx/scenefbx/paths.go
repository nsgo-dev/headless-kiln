package scenefbx

import (
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"go.yaml.in/yaml/v3"
)

// walkDoc calls fn for every object of doc depth first in document order, with its parent object (nil at the top of a layer) and its loaderr path, such as "layers[0].objects[3].children[1]".
func WalkDoc(doc *sceneformat.SceneDoc, fn func(o, parent *sceneformat.ObjectDoc, path string)) {
	if doc == nil {
		return
	}
	var walk func(objs []sceneformat.ObjectDoc, parent *sceneformat.ObjectDoc, base, key string)
	walk = func(objs []sceneformat.ObjectDoc, parent *sceneformat.ObjectDoc, base, key string) {
		for i := range objs {
			o := &objs[i]
			p := loaderr.Join(base, key, i)
			fn(o, parent, p)
			walk(o.Children, o, p, "children")
		}
	}
	for li := range doc.Layers {
		walk(doc.Layers[li].Objects, nil, loaderr.Path("layers", li), "objects")
	}
}

// objectPaths returns the object ids of doc in document order and the loaderr path of each id. When an id repeats, its first occurrence wins.
func ObjectPaths(doc *sceneformat.SceneDoc) (order []string, paths map[string]string) {
	paths = make(map[string]string)
	WalkDoc(doc, func(o, _ *sceneformat.ObjectDoc, path string) {
		order = append(order, o.ID)
		if _, dup := paths[o.ID]; !dup {
			paths[o.ID] = path
		}
	})
	return order, paths
}

// joinField appends field, a path as loaderr.Path writes it, to base.
func JoinField(base, field string) string {
	switch {
	case field == "":
		return base
	case base == "":
		return field
	case field[0] == '[':
		return base + field
	}
	return base + "." + field
}

// pointerPath converts a JSON Pointer (RFC 6901) into the document value v, as jsonschema.DecodeYAML returns it, into a loaderr path: a step into an array is an index, any other a key. A step past what v holds is an index when it is a decimal number.
func PointerPath(v any, ptr string) string {
	if ptr == "" {
		return ""
	}
	steps := strings.Split(strings.TrimPrefix(ptr, "/"), "/")
	parts := make([]any, 0, len(steps))
	for _, step := range steps {
		step = strings.ReplaceAll(strings.ReplaceAll(step, "~1", "/"), "~0", "~")
		switch cur := v.(type) {
		case map[string]any:
			parts = append(parts, step)
			v = cur[step]
		case []any:
			i, err := strconv.Atoi(step)
			if err != nil || i < 0 {
				parts = append(parts, step)
				v = nil
				continue
			}
			parts = append(parts, i)
			v = nil
			if i < len(cur) {
				v = cur[i]
			}
		default:
			if i, err := strconv.Atoi(step); err == nil && i >= 0 {
				parts = append(parts, i)
			} else {
				parts = append(parts, step)
			}
			v = nil
		}
	}
	return loaderr.Path(parts...)
}

// scalarAt returns the text of the scalar at path, a loaderr path such as "layers[0].objects[3].z", in the YAML document root, as the file spells it, so a finding can quote a value that parsing converted, such as a fraction an integer field truncated. It reports false when the path does not lead to a scalar.
func ScalarAt(root *yaml.Node, path string) (string, bool) {
	n := NodeAtPath(root, path)
	if n == nil || n.Kind != yaml.ScalarNode {
		return "", false
	}
	return n.Value, true
}

func NodeAtPath(root *yaml.Node, path string) *yaml.Node {
	if root == nil || len(root.Content) == 0 {
		return nil
	}
	n := root.Content[0]
	for _, seg := range strings.Split(path, ".") {
		key, rest, _ := strings.Cut(seg, "[")
		if key != "" {
			if n = MappingValue(n, key); n == nil {
				return nil
			}
		}
		for rest != "" {
			idx, after, ok := strings.Cut(rest, "]")
			i, err := strconv.Atoi(idx)
			if !ok || err != nil || n.Kind != yaml.SequenceNode || i < 0 || i >= len(n.Content) {
				return nil
			}
			n = n.Content[i]
			rest = strings.TrimPrefix(after, "[")
		}
	}
	return n
}

// mappingValue returns the value under key in the mapping n, or nil.
func MappingValue(n *yaml.Node, key string) *yaml.Node {
	if n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}
