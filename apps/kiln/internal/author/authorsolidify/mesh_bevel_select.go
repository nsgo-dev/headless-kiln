package authorsolidify

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshselect"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorpartjoin"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvabf"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BevelSelect picks the edges an edge bevel cuts: an edge is beveled when any of its sources selects it. Every source still skips open, non-manifold and flat edges. The zero value selects by angle alone.
type BevelSelect struct {
	// Angle selects manifold edges sharper than BevelOptions.AngleDeg.
	Angle bool
	// Material selects the edges where parts of one object with different materials meet.
	Material bool
	// VGroups selects the edges with both ends in a named vertex group: a joint name, joint:<name>, color:r|g|b|a or a _CUSTOM vertex attribute, a vertex belonging from weight 0.5.
	VGroups []string
	// Edges selects the edges each edges file names, an entry's two ends joined along the shortest chain of mesh edges.
	Edges []authormeshselect.EdgeList
}

// Explicit reports whether s names any source beyond the angle.
func (s BevelSelect) Explicit() bool {
	return s.Material || len(s.VGroups) > 0 || len(s.Edges) > 0
}

// ParseBevelSelect parses a comma-separated list of angle, material, vgroup:<name> and edges:<file>, reading each edges file with read; an empty list is angle.
func ParseBevelSelect(list string, read func(string) ([]byte, error)) (BevelSelect, error) {
	var s BevelSelect
	list = strings.TrimSpace(list)
	if list == "" {
		s.Angle = true
		return s, nil
	}
	for tok := range strings.SplitSeq(list, ",") {
		tok = strings.TrimSpace(tok)
		key, arg, hasArg := strings.Cut(tok, ":")
		arg = strings.TrimSpace(arg)
		switch key = strings.ToLower(strings.TrimSpace(key)); {
		case !hasArg && key == "angle":
			s.Angle = true
		case !hasArg && key == "material":
			s.Material = true
		case hasArg && key == "vgroup":
			if arg == "" {
				return BevelSelect{}, errors.New("select: vgroup needs a name: vgroup:<joint>, vgroup:joint:<name>, vgroup:color:r|g|b|a or vgroup:_ATTR")
			}
			if !slices.Contains(s.VGroups, arg) {
				s.VGroups = append(s.VGroups, arg)
			}
		case hasArg && key == "edges":
			if arg == "" {
				return BevelSelect{}, errors.New("select: edges needs a file: edges:<file>")
			}
			if read == nil {
				return BevelSelect{}, fmt.Errorf("select: cannot read edges file %s", arg)
			}
			l, err := authormeshselect.ReadEdges(arg, read)
			if err != nil {
				return BevelSelect{}, fmt.Errorf("select: %w", err)
			}
			s.Edges = append(s.Edges, l)
		default:
			return BevelSelect{}, fmt.Errorf("unknown bevel edge source %q (want angle, material, vgroup:<name> or edges:<file>)", tok)
		}
	}
	return s, nil
}

// bevelEdgeSel is the selection bevelSeamMesh cuts on one mesh, resolved before solidify changes it. A nil *bevelEdgeSel selects by angle alone.
type bevelEdgeSel struct {
	angle    bool
	material bool
	// node is each vertex's node in the graph the explicit sources were resolved on, -1 for vertices added since, such as solidify's inner shell.
	node []int32
	// edges is the node edges the vertex groups and edges files selected.
	edges map[[2]uint32]bool
	// tags is which flat face each triangle belongs to, when the caller says so; otherwise the triangles of one part are of one face where they lie flat.
	tags []int32
}

// pick reports whether the manifold edge between faces with tags tagA and tagB, joining vertices va and vb, is selected; byAngle is whether it is sharper than the angle threshold.
func (s *bevelEdgeSel) pick(byAngle bool, tagA, tagB int32, nodeA, nodeB int32) bool {
	if s == nil {
		return byAngle
	}
	if s.angle && byAngle {
		return true
	}
	if s.material && tagA != tagB {
		return true
	}
	return nodeA >= 0 && nodeB >= 0 && s.edges[authormeshselect.Key(uint32(nodeA), uint32(nodeB))]
}

// growVertices marks vertices appended to the mesh since the selection was resolved as unselectable.
func (s *bevelEdgeSel) growVertices(n int) {
	for len(s.node) < n {
		s.node = append(s.node, -1)
	}
}

// resolveBevelSelect resolves the explicit sources of sel on sm, a mesh joining parts starting at starts (nil for one part), with groups holding each vertex group's per-vertex weights (nil where no part has the group); it records what matched in tally. It returns nil when sel has none.
func resolveBevelSelect(sm *authormeshchair.SeamMesh, sel BevelSelect, starts []int, groups [][]float64, tally *authormeshselect.Tally) *bevelEdgeSel {
	if !sel.Explicit() {
		return nil
	}
	posID := authormeshchair.BuildPositionIDs(sm.Positions)
	g := authormeshselect.NewGraph(sm.Positions, sm.Tris, posID)
	out := &bevelEdgeSel{angle: sel.Angle, material: sel.Material, node: make([]int32, len(posID)), edges: make(map[[2]uint32]bool)}
	for i, id := range posID {
		out.node[i] = int32(id)
	}
	for _, w := range groups {
		if w == nil {
			continue
		}
		for e := range g.GroupEdges(g.GroupNodes(w)) {
			out.edges[e] = true
		}
	}
	for i, l := range sel.Edges {
		edges, found := g.MatchEdges(l.Edges, starts)
		tally.Edges(i, found)
		for e := range edges {
			out.edges[e] = true
		}
	}
	return out
}

// groupWeights is each named vertex group's per-vertex weights on the parts j joins, nil where none has it, recording found groups in tally.
func groupWeights(d *scenemodel.Drawable, j *authorpartjoin.Joined, names []string, tally *authormeshselect.Tally) [][]float64 {
	out := make([][]float64, len(names))
	for i, name := range names {
		parts := make([][]float64, len(j.Of))
		for k, pi := range j.Of {
			if parts[k] = sceneuvabf.VertexGroupWeights(d, &d.Parts[pi], name); parts[k] != nil {
				tally.Group(i)
				out[i] = []float64{}
			}
		}
		if out[i] == nil {
			continue
		}
		for k, pi := range j.Of {
			if parts[k] == nil {
				parts[k] = make([]float64, len(d.Parts[pi].Mesh.Positions))
			}
			out[i] = append(out[i], parts[k]...)
		}
	}
	return out
}
