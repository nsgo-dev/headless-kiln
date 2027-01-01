package authorsolidify

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshselect"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/edgemarks"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvabf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BevelSelect picks the edges an edge bevel cuts: an edge is beveled when any of its sources selects it. Every source still skips open, non-manifold and flat edges. The zero value selects by angle alone.
type BevelSelect struct {
	// Angle selects manifold edges sharper than BevelOptions.AngleDeg.
	Angle bool
	// Material selects the edges where parts of one object with different materials meet; BevelBuilt then bevels those parts as one surface.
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
	// tags is each triangle's part when several parts are beveled as one mesh, nil otherwise.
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

// resolveBevelSelect resolves the explicit sources of sel on sm, a mesh joining parts starting at starts (nil for one part), with groups holding each vertex group's per-vertex weights (nil where no part has the group); it records what matched in tally.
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

// partGroupWeights is each named vertex group's per-vertex weights on part p, nil where p lacks it, recording found groups in tally.
func partGroupWeights(d *scenemodel.Drawable, p *scenemodel.Part, names []string, tally *authormeshselect.Tally) [][]float64 {
	out := make([][]float64, len(names))
	for i, name := range names {
		if d == nil {
			continue
		}
		if w := sceneuvabf.VertexGroupWeights(d, p, name); w != nil {
			out[i] = w
			tally.Group(i)
		}
	}
	return out
}

// bevelJoinedParts bevels the parts pis of d as one mesh so the edges where their materials meet can be cut, then splits the result back into the parts; like bevelSeamMesh it maps positions to world space with world, sets hit for each of opts.Marks the parts have and returns the marks still on the result.
func bevelJoinedParts(d *scenemodel.Drawable, pis []int, opts BevelOptions, tally *authormeshselect.Tally, world func(math3d.Vec3) [3]float64, hit []bool) (BevelReport, []edgemarks.Edge) {
	joined := joinParts(d, pis)
	groups := make([][]float64, len(opts.Select.VGroups))
	for _, pi := range pis {
		for i, w := range partGroupWeights(d, &d.Parts[pi], opts.Select.VGroups, tally) {
			if w == nil {
				w = make([]float64, len(d.Parts[pi].Mesh.Positions))
			}
			groups[i] = append(groups[i], w...)
		}
	}
	sel := resolveBevelSelect(&joined.sm, opts.Select, joined.starts, groups, tally)
	sel.tags = joined.tags
	rep, marks := bevelSeamMesh(&joined.sm, opts, sel, world, hit)
	joined.tags = sel.tags
	joined.write(d)
	return rep, marks
}

// partLayout is which attributes a part's mesh has.
type partLayout struct{ normals, uvs, uv2s, colors, linColors, tangents, vColors, skin bool }

// joinedParts is some parts of a drawable as one mesh, so that an edit sees the edges where they meet.
type joinedParts struct {
	sm authormeshchair.SeamMesh
	// tags is each triangle's index in pis, and starts each part's first vertex as joined.
	tags    []int32
	starts  []int
	pis     []int
	layouts []partLayout
}

// joinParts joins the parts pis of d, giving those without an attribute another has zero values of it.
func joinParts(d *scenemodel.Drawable, pis []int) *joinedParts {
	var sm authormeshchair.SeamMesh
	var tags []int32
	starts := make([]int, len(pis))
	layouts := make([]partLayout, len(pis))
	parts := make([]authormeshchair.SeamMesh, len(pis))
	var union partLayout
	for j, pi := range pis {
		p := &d.Parts[pi]
		parts[j] = authorseamrepair.NewSeamMesh(p.Mesh, p.VertexColors, p.Skin)
		ps := &parts[j]
		n := len(ps.Positions)
		l := partLayout{len(ps.Normals) == n, len(ps.Uvs) == n, len(ps.Uv2s) == n, len(ps.Colors) == n, len(ps.LinearColors) == n, len(ps.Tangents) == n, len(ps.VertexColors) == n, ps.Skin != nil}
		layouts[j] = l
		union = partLayout{union.normals || l.normals, union.uvs || l.uvs, union.uv2s || l.uv2s, union.colors || l.colors, union.linColors || l.linColors, union.tangents || l.tangents, union.vColors || l.vColors, union.skin || l.skin}
	}
	if union.skin {
		sm.Skin = &scenemodel.PartSkin{}
	}
	for j := range pis {
		ps := &parts[j]
		n := len(ps.Positions)
		l := layouts[j]
		start := len(sm.Positions)
		starts[j] = start
		sm.Positions = append(sm.Positions, ps.Positions...)
		sm.Normals = appendOrZero(sm.Normals, ps.Normals, union.normals, l.normals, n)
		sm.Uvs = appendOrZero(sm.Uvs, ps.Uvs, union.uvs, l.uvs, n)
		sm.Uv2s = appendOrZero(sm.Uv2s, ps.Uv2s, union.uv2s, l.uv2s, n)
		sm.Colors = appendOrZero(sm.Colors, ps.Colors, union.colors, l.colors, n)
		sm.LinearColors = appendOrZero(sm.LinearColors, ps.LinearColors, union.linColors, l.linColors, n)
		sm.Tangents = appendOrZero(sm.Tangents, ps.Tangents, union.tangents, l.tangents, n)
		sm.VertexColors = appendOrZero(sm.VertexColors, ps.VertexColors, union.vColors, l.vColors, n)
		if union.skin {
			var js [][4]uint16
			var ws []math3d.Vec4
			if l.skin {
				js, ws = ps.Skin.Joints, ps.Skin.Weights
			}
			sm.Skin.Joints = appendOrZero(sm.Skin.Joints, js, true, l.skin, n)
			sm.Skin.Weights = appendOrZero(sm.Skin.Weights, ws, true, l.skin, n)
		}
		for _, t := range ps.Tris {
			sm.Tris = append(sm.Tris, [3]uint32{t[0] + uint32(start), t[1] + uint32(start), t[2] + uint32(start)})
			tags = append(tags, int32(j))
		}
		sm.Faces = meshfaces.Append(sm.Faces, len(sm.Tris)-len(ps.Tris), ps.Faces, len(ps.Tris))
	}
	return &joinedParts{sm: sm, tags: tags, starts: starts, pis: pis, layouts: layouts}
}

// write splits the mesh back into the parts of d it was joined from.
func (j *joinedParts) write(d *scenemodel.Drawable) {
	for i, pi := range j.pis {
		sub := splitBevelPart(&j.sm, j.tags, int32(i))
		l := j.layouts[i]
		if !l.normals {
			sub.Normals = nil
		}
		if !l.uvs {
			sub.Uvs = nil
		}
		if !l.uv2s {
			sub.Uv2s = nil
		}
		if !l.colors {
			sub.Colors = nil
		}
		if !l.linColors {
			sub.LinearColors = nil
		}
		if !l.tangents {
			sub.Tangents = nil
		}
		if !l.vColors {
			sub.VertexColors = nil
		}
		if !l.skin {
			sub.Skin = nil
		}
		p := &d.Parts[pi]
		p.Mesh, p.VertexColors, p.Skin = sub.ToMesh()
	}
}

// appendOrZero appends src to dst when the joined mesh carries the attribute (want), or n zero values when this part lacks it.
func appendOrZero[T any](dst, src []T, want, has bool, n int) []T {
	if !want {
		return dst
	}
	if has {
		return append(dst, src...)
	}
	return append(dst, make([]T, n)...)
}

// splitBevelPart is the triangles of sm tagged tag with only the vertices they use.
func splitBevelPart(sm *authormeshchair.SeamMesh, tags []int32, tag int32) authormeshchair.SeamMesh {
	sub := *sm
	if sm.Skin != nil {
		sub.Skin = &scenemodel.PartSkin{Joints: sm.Skin.Joints, Weights: sm.Skin.Weights}
	}
	sub.Tris = nil
	var picked []int
	used := make([]bool, len(sm.Positions))
	for ti, t := range sm.Tris {
		if tags[ti] != tag {
			continue
		}
		sub.Tris = append(sub.Tris, t)
		picked = append(picked, ti)
		used[t[0]], used[t[1]], used[t[2]] = true, true, true
	}
	sub.Faces = meshfaces.Pick(sm.Faces, len(sm.Tris), picked)
	remap := make([]uint32, len(sm.Positions))
	keep := make([]uint32, 0, len(sm.Positions))
	for i, u := range used {
		if u {
			remap[i] = uint32(len(keep))
			keep = append(keep, uint32(i))
		}
	}
	sub.RemapVertices(keep)
	for i, t := range sub.Tris {
		sub.Tris[i] = [3]uint32{remap[t[0]], remap[t[1]], remap[t[2]]}
	}
	return sub
}
