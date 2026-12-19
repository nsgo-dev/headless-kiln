package scenefbx

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

type DroppedModelSummary struct {
	PointLinePrims int `json:"-" yaml:"-" xml:"-"`
	TrianglePrims  int `json:"-" yaml:"-" xml:"-"`
	DroppedSkins   int
	UnimportedLts  int
}

func InspectMeshPrims(m *gltf.Mesh, sum *DroppedModelSummary) {
	for i := range m.Primitives {
		p := &m.Primitives[i]
		switch p.Mode {
		case gltf.ModePoints, gltf.ModeLines, gltf.ModeLineLoop, gltf.ModeLineStrip:
			sum.PointLinePrims++
		default:
			sum.TrianglePrims++
		}
	}
}

// modelBuiltNodes returns the glTF node indices built for modelNode (or the default scene when modelNode is empty), in depth-first order without repeats.
func ModelBuiltNodes(doc *gltf.Document, modelNode string) []int {
	var roots []int
	if modelNode != "" {
		ni := scenemodel.FindNode(doc, modelNode)
		if ni < 0 || ni >= len(doc.Nodes) {
			return nil
		}
		roots = []int{ni}
	} else if doc.Scene >= 0 && doc.Scene < len(doc.Scenes) {
		roots = doc.Scenes[doc.Scene].Roots
	} else if len(doc.Scenes) > 0 {
		roots = doc.Scenes[0].Roots
	} else {
		for i := range doc.Nodes {
			if doc.Nodes[i].Parent < 0 {
				roots = append(roots, i)
			}
		}
	}
	var out []int
	seen := map[int]bool{}
	var walk func(ni int)
	walk = func(ni int) {
		if ni < 0 || ni >= len(doc.Nodes) || seen[ni] {
			return
		}
		seen[ni] = true
		out = append(out, ni)
		for _, ch := range doc.Nodes[ni].Children {
			walk(ch)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	return out
}

func HasPunctualLightExt(n *gltf.Node) bool {
	if n == nil || len(n.Extensions) == 0 {
		return false
	}
	_, ok := n.Extensions["KHR_lights_punctual"]
	return ok
}

func Plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func JoinEnglish(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + " and " + items[1]
	default:
		return strings.Join(slices.Clone(items[:len(items)-1]), ", ") + " and " + items[len(items)-1]
	}
}
