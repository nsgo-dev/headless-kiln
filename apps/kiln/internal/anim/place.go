package anim

import (
	"github.com/nsgo-dev/game/pkg/loaderr"
	"go.yaml.in/yaml/v3"
)

// place names the field of e, an error from parsing the YAML document data, when loaderr knows where the error is but not which field: a value a field's own decoder rejects, such as a cutscene duration ("time: invalid duration"), comes with the value's line and column and no field path. place finds the field whose value starts there. loaderr already places unknown-field, duplicate-key and type errors on their key with a field path. Remove this once loaderr names the field itself (https://github.com/nsgo-dev/nsgo-game/issues/3162).
func place(e *loaderr.Error, data []byte) {
	if e.Line == 0 || e.Field != "" {
		return
	}
	walkValues(data, func(path string, v *yaml.Node) bool {
		if v.Line == e.Line && v.Column == e.Column {
			e.Field = path
			return false
		}
		return true
	})
}

// walkValues calls fn, in document order, for every value in the YAML document data with its loaderr path. It stops when fn returns false.
func walkValues(data []byte, fn func(path string, v *yaml.Node) bool) {
	var doc yaml.Node
	if yaml.Unmarshal(data, &doc) != nil || len(doc.Content) == 0 {
		return
	}
	var walk func(n *yaml.Node, path string) bool
	walk = func(n *yaml.Node, path string) bool {
		switch n.Kind {
		case yaml.MappingNode:
			for i := 0; i+1 < len(n.Content); i += 2 {
				p := loaderr.Join(path, n.Content[i].Value)
				if !fn(p, n.Content[i+1]) || !walk(n.Content[i+1], p) {
					return false
				}
			}
		case yaml.SequenceNode:
			for i, v := range n.Content {
				p := loaderr.Join(path, i)
				if !fn(p, v) || !walk(v, p) {
					return false
				}
			}
		}
		return true
	}
	walk(doc.Content[0], "")
}
