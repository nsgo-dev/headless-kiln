package anim

import (
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"go.yaml.in/yaml/v3"
)

// place sharpens where e, an error from parsing the YAML document data, points. An unknown-field error knows its line and key, but loaderr names the last value on that line; a value error may know its line and column but not its field. place finds the field from the document itself (https://github.com/nsgo-dev/nsgo-game/issues/3099).
func place(e *loaderr.Error, data []byte) {
	unknown := ""
	if rest, ok := strings.CutPrefix(e.Problem, "unknown field "); ok {
		unknown, _ = strconv.Unquote(rest)
	}
	if e.Line == 0 || e.Field != "" && unknown == "" {
		return
	}
	walkValues(data, func(path, key string, kl, kc int, v *yaml.Node) bool {
		switch {
		case unknown != "" && kl == e.Line && key == unknown:
			e.Field, e.Column = path, kc
			return false
		case unknown == "" && v.Line == e.Line && v.Column == e.Column:
			e.Field = path
			return false
		}
		return true
	})
}

// walkValues calls fn, in document order, for every value in the YAML document data: its loaderr path, the mapping key it sits under ("" for a list item), the position of that key (of the item for a list item) and the value node. It stops when fn returns false.
func walkValues(data []byte, fn func(path, key string, line, col int, v *yaml.Node) bool) {
	var doc yaml.Node
	if yaml.Unmarshal(data, &doc) != nil || len(doc.Content) == 0 {
		return
	}
	var walk func(n *yaml.Node, path string) bool
	walk = func(n *yaml.Node, path string) bool {
		switch n.Kind {
		case yaml.MappingNode:
			for i := 0; i+1 < len(n.Content); i += 2 {
				k, v := n.Content[i], n.Content[i+1]
				p := loaderr.Join(path, k.Value)
				if !fn(p, k.Value, k.Line, k.Column, v) || !walk(v, p) {
					return false
				}
			}
		case yaml.SequenceNode:
			for i, v := range n.Content {
				p := loaderr.Join(path, i)
				if !fn(p, "", v.Line, v.Column, v) || !walk(v, p) {
					return false
				}
			}
		}
		return true
	}
	walk(doc.Content[0], "")
}
