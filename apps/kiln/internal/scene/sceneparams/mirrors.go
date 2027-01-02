package sceneparams

import (
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"go.yaml.in/yaml/v3"
)

// ownMirrors lets a primitive or bone of the sculpt top name the plane it is mirrored across, as in mirror: x, where the format has the plane on the document and true or false on each of them. Without a plane on the document it becomes the document's, and the primitives that say nothing of a mirror stay as they are. One that names another plane than the document's is left for the decoder to refuse.
func ownMirrors(top *yaml.Node) {
	top = scenesculpt.SnapResolveAlias(top)
	plane := ""
	doc := keyOf(top, "mirror")
	if doc != nil && doc.Kind == yaml.ScalarNode && doc.ShortTag() == "!!str" {
		plane = strings.ToLower(doc.Value)
	}
	var named, silent []*yaml.Node
	prims := itemsOf(top, "primitives")
	for i, p := range append(slices.Clone(prims), itemsOf(top, "bones")...) {
		p = scenesculpt.SnapResolveAlias(p)
		if p.Kind != yaml.MappingNode {
			continue
		}
		m := keyOf(p, "mirror")
		if m == nil {
			if i < len(prims) {
				silent = append(silent, p)
			}
			continue
		}
		v := strings.ToLower(m.Value)
		if m.Kind != yaml.ScalarNode || v != "x" && v != "y" && v != "z" {
			continue
		}
		if plane == "" && doc == nil {
			plane = v
		}
		if v == plane {
			named = append(named, m)
		}
	}
	if len(named) == 0 {
		return
	}
	for _, m := range named {
		m.Tag, m.Value, m.Style = "!!bool", "true", 0
	}
	if doc != nil {
		return
	}
	top.Content = append(top.Content, scalar("!!str", "mirror"), scalar("!!str", plane))
	for _, p := range silent {
		p.Content = append(p.Content, scalar("!!str", "mirror"), scalar("!!bool", "false"))
	}
}

// itemsOf is the items of the list that the mapping n has for key.
func itemsOf(n *yaml.Node, key string) []*yaml.Node {
	if l := keyOf(n, key); l != nil && l.Kind == yaml.SequenceNode {
		return l.Content
	}
	return nil
}

// keyOf is the value of key in the mapping n, merged mappings included, or nil.
func keyOf(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	var merged *yaml.Node
	for k := 0; k+1 < len(n.Content); k += 2 {
		v := scenesculpt.SnapResolveAlias(n.Content[k+1])
		switch n.Content[k].Value {
		case key:
			return v
		case "<<":
			from := []*yaml.Node{v}
			if v.Kind == yaml.SequenceNode {
				from = v.Content
			}
			for _, m := range from {
				if merged == nil {
					merged = keyOf(scenesculpt.SnapResolveAlias(m), key)
				}
			}
		}
	}
	return merged
}

func scalar(tag, value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: value}
}
