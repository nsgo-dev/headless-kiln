package diag

import (
	"bytes"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"go.yaml.in/yaml/v3"
)

// parsedYAML is the document FindField parsed last.
type parsedYAML struct {
	data []byte
	root *yaml.Node
}

var lastYAML atomic.Pointer[parsedYAML]

// FindField is loaderr.FindField, the 1-based line and column of the value at field in data or of its nearest enclosing value, keeping the parsed document between calls: a check asks for the line of every primitive of a sculpt, and loaderr.FindField parses the whole file again for each.
func FindField(data []byte, field string) (line, column int) {
	path, ok := plainPath(field)
	if t := bytes.TrimLeft(data, " \t\r\n\ufeff"); !ok || len(t) == 0 || t[0] == '{' || t[0] == '[' {
		return loaderr.FindField(data, field)
	}
	doc := lastYAML.Load()
	if doc == nil || !bytes.Equal(doc.data, data) {
		var n yaml.Node
		if yaml.Unmarshal(data, &n) != nil || n.Kind != yaml.DocumentNode || len(n.Content) == 0 {
			return loaderr.FindField(data, field)
		}
		doc = &parsedYAML{data: bytes.Clone(data), root: n.Content[0]}
		lastYAML.Store(doc)
	}
	n := doc.root
	line, column = n.Line, n.Column
	for _, s := range path {
		for n.Kind == yaml.AliasNode && n.Alias != nil {
			n = n.Alias
		}
		next := (*yaml.Node)(nil)
		switch {
		case s.index >= 0 && n.Kind == yaml.SequenceNode && s.index < len(n.Content):
			next = n.Content[s.index]
			line, column = next.Line, next.Column
		case s.index < 0 && n.Kind == yaml.MappingNode:
			for i := 0; i+1 < len(n.Content); i += 2 {
				if k := n.Content[i]; k.Value == s.key {
					next = n.Content[i+1]
					line, column = k.Line, k.Column
					break
				}
			}
		}
		if next == nil {
			break
		}
		n = next
	}
	if n.Tag == "!!null" && n.Value == "" {
		// An empty value at the end of the file sits past its last line, which loaderr moves back.
		return loaderr.FindField(data, field)
	}
	return line, column
}

// pathStep is one key, or one index when index is at least 0, of a field path.
type pathStep struct {
	key   string
	index int
}

// plainPath splits a field path of plain keys and indices, such as primitives[3].points[0].r, and reports false for an empty one or one with anything else in it, such as a quoted key.
func plainPath(field string) ([]pathStep, bool) {
	var out []pathStep
	for i, part := range strings.Split(field, ".") {
		key, rest, index := strings.Cut(part, "[")
		if key == "" && (i > 0 || rest == "") || index && rest == "" || strings.ContainsFunc(key, func(r rune) bool {
			return r != '_' && r != '-' && (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z')
		}) {
			return nil, false
		}
		if key != "" {
			out = append(out, pathStep{key: key, index: -1})
		}
		for rest != "" {
			num, tail, ok := strings.Cut(rest, "]")
			n, err := strconv.Atoi(num)
			if !ok || err != nil || n < 0 || num != strconv.Itoa(n) || tail != "" && tail[0] != '[' {
				return nil, false
			}
			out = append(out, pathStep{index: n})
			rest = strings.TrimPrefix(tail, "[")
			if tail == "[" {
				return nil, false
			}
		}
	}
	return out, true
}
