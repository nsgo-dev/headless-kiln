package sceneuvstitch

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// UVSelection limits stitch, weld, align and pixel snapping to the UVs inside a box in UV space, as a box select in Blender's UV Editor does; the zero value selects every UV.
type UVSelection struct {
	// Box is umin, vmin, umax, vmax, inclusive.
	Box    [4]float64
	HasBox bool
}

func (s UVSelection) Has(uv math3d.Vec2) bool {
	if !s.HasBox {
		return true
	}
	u, v := float64(uv.X), float64(uv.Y)
	return u >= s.Box[0] && u <= s.Box[2] && v >= s.Box[1] && v <= s.Box[3]
}

// UVAlignAxis picks the line Blender's UV Align flattens the selection onto.
type UVAlignAxis string

const (
	// UVAlignX gives every selected UV the U of the selection's centre (a vertical line).
	UVAlignX UVAlignAxis = "x"
	// UVAlignY gives every selected UV the V of the selection's centre (a horizontal line).
	UVAlignY UVAlignAxis = "y"
	// UVAlignAuto picks the axis along which the selection is already narrower.
	UVAlignAuto UVAlignAxis = "auto"
)

// UVPixelRound picks where snapping to pixels lands each UV, as Blender's Pixel Round Mode does.
type UVPixelRound string

const (
	// UVPixelCenter rounds UVs to texel centres.
	UVPixelCenter UVPixelRound = "center"
	// UVPixelCorner rounds UVs to texel corners.
	UVPixelCorner UVPixelRound = "corner"
)

// UVStitchReport summarizes what StitchBuiltUVs joined.
type UVStitchReport struct {
	Parts         int `json:"parts"`
	IslandsBefore int `json:"islandsBefore"`
	IslandsAfter  int `json:"islandsAfter"`
	StitchedEdges int `json:"stitchedEdges"`
	MovedIslands  int `json:"movedIslands"`
}

// UVEditReport summarizes a weld, align or pixel snap: the selected UV vertices and how many of them moved.
type UVEditReport struct {
	Parts    int    `json:"parts"`
	Selected int    `json:"selected"`
	Moved    int    `json:"moved"`
	Axis     string `json:"axis,omitempty"`
}

type uvEditPart struct {
	D  *scenemodel.Drawable `json:"-" yaml:"-" xml:"-"`
	Pi int                  `json:"-" yaml:"-" xml:"-"`
}

func (p uvEditPart) Mesh() *render3d.Mesh { return &p.D.Parts[p.Pi].Mesh }

// uvEditParts lists the visible mesh parts with UV0 in b, or in objectID and its descendants when non-empty.
func uvEditParts(b *scenemodel.Built, objectID, op string) ([]uvEditPart, error) {
	if b == nil {
		return nil, fmt.Errorf("uv %s: nil built scene", op)
	}
	var root *scene3d.Node
	if objectID != "" {
		if root = b.Objects[objectID]; root == nil {
			return nil, fmt.Errorf("unknown object id %q", objectID)
		}
	}
	var parts []uvEditPart
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		if root != nil && !scenecore4.IsDescendantOrSelf(d.Node, root) {
			continue
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			if len(m.Positions) >= 3 && len(m.UVs) == len(m.Positions) {
				parts = append(parts, uvEditPart{D: d, Pi: pi})
			}
		}
	}
	if len(parts) == 0 {
		return nil, fmt.Errorf("uv %s: no visible mesh parts with UVs", op)
	}
	return parts, nil
}

// setEditUV moves vertex v of m to uv, carrying UV1 along where it matched UV0.
func setEditUV(m *render3d.Mesh, v int, uv math3d.Vec2) {
	if len(m.UV2s) == len(m.UVs) && m.UV2s[v] == m.UVs[v] {
		m.UV2s[v] = uv
	}
	m.UVs[v] = uv
}

func finishEditParts(parts []uvEditPart, changed []bool) error {
	for i, p := range parts {
		if !changed[i] {
			continue
		}
		if err := sceneuvpack.RegeneratePartTangents(p.Mesh()); err != nil {
			return fmt.Errorf("%s part %d tangents: %w", p.D.Object, p.Pi, err)
		}
	}
	return nil
}

// meshTriangles returns m's triangles as vertex indices, skipping out-of-range ones.
func MeshTriangles(m *render3d.Mesh) [][3]int {
	n := len(m.Positions)
	var tris [][3]int
	if len(m.Indices) >= 3 {
		for t := 0; t+2 < len(m.Indices); t += 3 {
			a, b, c := int(m.Indices[t]), int(m.Indices[t+1]), int(m.Indices[t+2])
			if a < n && b < n && c < n {
				tris = append(tris, [3]int{a, b, c})
			}
		}
		return tris
	}
	for t := 0; t+2 < n; t += 3 {
		tris = append(tris, [3]int{t, t + 1, t + 2})
	}
	return tris
}

// uvIslandLabels assigns each vertex used by tris a UV island (triangles linked through shared vertices or identical UVs), numbered in order of first triangle; unused vertices get -1.
func UvIslandLabels(m *render3d.Mesh, tris [][3]int) ([]int, int) {
	n := len(m.Positions)
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra < rb {
			parent[rb] = ra
		} else if rb < ra {
			parent[ra] = rb
		}
	}
	byUV := map[math3d.Vec2]int{}
	for _, t := range tris {
		union(t[0], t[1])
		union(t[0], t[2])
		for _, v := range t {
			if o, ok := byUV[m.UVs[v]]; ok {
				union(o, v)
			} else {
				byUV[m.UVs[v]] = v
			}
		}
	}
	label := make([]int, n)
	for i := range label {
		label[i] = -1
	}
	ids := map[int]int{}
	for _, t := range tris {
		for _, v := range t {
			r := find(v)
			id, ok := ids[r]
			if !ok {
				id = len(ids)
				ids[r] = id
			}
			label[v] = id
		}
	}
	return label, len(ids)
}

// StitchBuiltUVs joins UV islands of visible drawables in b (or objectID and its descendants when non-empty) along seams, the 3D edges whose two faces lie in different islands, as Blender's UV Stitch with Snap Islands does: per mesh part, each pair of islands sharing selected seam edges is joined once, longest shared seam first, by rotating and moving the smaller side onto the larger and welding the seam's UVs. A seam edge is selected when both its UVs on either side lie in sel. Positions and triangles stay as they are; tangents are regenerated on changed parts.
func StitchBuiltUVs(b *scenemodel.Built, objectID string, sel UVSelection) (UVStitchReport, error) {
	parts, err := uvEditParts(b, objectID, "stitch")
	if err != nil {
		return UVStitchReport{}, err
	}
	rep := UVStitchReport{Parts: len(parts)}
	changed := make([]bool, len(parts))
	for i, p := range parts {
		before, after, edges, moved := stitchMeshUVs(p.Mesh(), sel)
		rep.IslandsBefore += before
		rep.IslandsAfter += after
		rep.StitchedEdges += edges
		rep.MovedIslands += moved
		changed[i] = edges > 0
	}
	return rep, finishEditParts(parts, changed)
}

func stitchMeshUVs(m *render3d.Mesh, sel UVSelection) (before, after, stitched, moved int) {
	tris := MeshTriangles(m)
	label, nIsl := UvIslandLabels(m, tris)
	before = nIsl

	// Vertices that share a position are one 3D vertex split along a UV seam.
	pidOf := make([]int, len(m.Positions))
	byPos := map[math3d.Vec3]int{}
	var pidVerts [][]int
	for v, pos := range m.Positions {
		id, ok := byPos[pos]
		if !ok {
			id = len(pidVerts)
			byPos[pos] = id
			pidVerts = append(pidVerts, nil)
		}
		pidOf[v] = id
		pidVerts[id] = append(pidVerts[id], v)
	}

	type side struct{ isl, a, b int } // a and b are the edge's vertices, ordered by position id
	edgeSides := map[[2]int][]side{}
	var edgeKeys [][2]int
	for _, t := range tris {
		for k := range 3 {
			x, y := t[k], t[(k+1)%3]
			if pidOf[x] == pidOf[y] {
				continue
			}
			if pidOf[x] > pidOf[y] {
				x, y = y, x
			}
			key := [2]int{pidOf[x], pidOf[y]}
			if _, ok := edgeSides[key]; !ok {
				edgeKeys = append(edgeKeys, key)
			}
			edgeSides[key] = append(edgeSides[key], side{isl: label[x], a: x, b: y})
		}
	}

	type seam struct {
		mov, fix [2]int // the edge's vertices on the lower and higher island of the pair
		length   float64
	}
	pairSeams := map[[2]int][]seam{}
	var pairKeys [][2]int
	for _, key := range edgeKeys {
		ss := edgeSides[key]
		if len(ss) != 2 || ss[0].isl == ss[1].isl {
			continue
		}
		s0, s1 := ss[0], ss[1]
		if !(sel.Has(m.UVs[s0.a]) && sel.Has(m.UVs[s0.b])) && !(sel.Has(m.UVs[s1.a]) && sel.Has(m.UVs[s1.b])) {
			continue
		}
		if s0.isl > s1.isl {
			s0, s1 = s1, s0
		}
		pk := [2]int{s0.isl, s1.isl}
		if _, ok := pairSeams[pk]; !ok {
			pairKeys = append(pairKeys, pk)
		}
		pa, pb := m.Positions[s0.a], m.Positions[s0.b]
		pairSeams[pk] = append(pairSeams[pk], seam{
			mov:    [2]int{s0.a, s0.b},
			fix:    [2]int{s1.a, s1.b},
			length: float64(pb.Sub(pa).Len()),
		})
	}
	if len(pairKeys) == 0 {
		return before, before, 0, 0
	}
	pairLen := func(pk [2]int) float64 {
		l := 0.0
		for _, s := range pairSeams[pk] {
			l += s.length
		}
		return l
	}
	slices.SortStableFunc(pairKeys, func(a, b [2]int) int {
		if c := cmp.Compare(pairLen(b), pairLen(a)); c != 0 {
			return c
		}
		if c := cmp.Compare(a[0], b[0]); c != 0 {
			return c
		}
		return cmp.Compare(a[1], b[1])
	})

	area := make([]float64, nIsl)
	for _, t := range tris {
		a, b, c := m.UVs[t[0]], m.UVs[t[1]], m.UVs[t[2]]
		area[label[t[0]]] += math.Abs(float64((b.X-a.X)*(c.Y-a.Y) - (b.Y-a.Y)*(c.X-a.X)))
	}
	group := make([]int, nIsl)
	members := make([][]int, nIsl)
	for i := range group {
		group[i] = i
		members[i] = []int{i}
	}
	groupVerts := func(g int) []int {
		in := make([]bool, nIsl)
		for _, isl := range members[g] {
			in[isl] = true
		}
		var vs []int
		for v, l := range label {
			if l >= 0 && in[l] {
				vs = append(vs, v)
			}
		}
		return vs
	}

	for _, pk := range pairKeys {
		gLo, gHi := group[pk[0]], group[pk[1]]
		if gLo == gHi {
			continue
		}
		seams := pairSeams[pk]
		movG, fixG := gLo, gHi
		if area[gLo] > area[gHi] || (area[gLo] == area[gHi] && len(members[gLo]) > len(members[gHi])) {
			movG, fixG = gHi, gLo
		}
		type corr struct{ mv, fv int }
		var cs []corr
		seen := map[int]bool{}
		for _, s := range seams {
			for k := range 2 {
				mv, fv := s.mov[k], s.fix[k]
				if movG == gHi {
					mv, fv = fv, mv
				}
				if !seen[pidOf[mv]] {
					seen[pidOf[mv]] = true
					cs = append(cs, corr{mv: mv, fv: fv})
				}
			}
		}

		// Best rotation and translation (2D Kabsch, no reflection or scale) taking the moving seam UVs onto the fixed ones.
		var cp, cq [2]float64
		for _, c := range cs {
			p, q := m.UVs[c.mv], m.UVs[c.fv]
			cp[0] += float64(p.X)
			cp[1] += float64(p.Y)
			cq[0] += float64(q.X)
			cq[1] += float64(q.Y)
		}
		nc := float64(len(cs))
		cp = [2]float64{cp[0] / nc, cp[1] / nc}
		cq = [2]float64{cq[0] / nc, cq[1] / nc}
		var sa, sb float64
		for _, c := range cs {
			p, q := m.UVs[c.mv], m.UVs[c.fv]
			px, py := float64(p.X)-cp[0], float64(p.Y)-cp[1]
			qx, qy := float64(q.X)-cq[0], float64(q.Y)-cq[1]
			sa += px*qx + py*qy
			sb += px*qy - py*qx
		}
		theta := 0.0
		if sa != 0 || sb != 0 {
			theta = math.Atan2(sb, sa)
		}
		cosT, sinT := math.Cos(theta), math.Sin(theta)
		for _, v := range groupVerts(movG) {
			uv := m.UVs[v]
			x, y := float64(uv.X)-cp[0], float64(uv.Y)-cp[1]
			setEditUV(m, v, math3d.Vec2{X: float32(cq[0] + x*cosT - y*sinT), Y: float32(cq[1] + x*sinT + y*cosT)})
		}

		// Weld the seam: every moving-side vertex at a seam position with the moved UV takes the fixed side's UV.
		for _, c := range cs {
			old, target := m.UVs[c.mv], m.UVs[c.fv]
			for _, v := range pidVerts[pidOf[c.mv]] {
				if label[v] >= 0 && group[label[v]] == movG && m.UVs[v] == old {
					setEditUV(m, v, target)
				}
			}
		}

		stitched += len(seams)
		moved += len(members[movG])
		for _, isl := range members[movG] {
			group[isl] = fixG
		}
		members[fixG] = append(members[fixG], members[movG]...)
		members[movG] = nil
		area[fixG] += area[movG]
	}
	_, after = UvIslandLabels(m, tris)
	return before, after, stitched, moved
}

// WeldBuiltUVs merges selected UV0 vertices lying within dist of each other in UV space to their average, per mesh part, as Blender's UV Merge by Distance does: in order of (u, v), each unmerged vertex gathers the unmerged ones within dist of it. A dist of 0 changes nothing. Positions and triangles stay as they are; tangents are regenerated on changed parts.
func WeldBuiltUVs(b *scenemodel.Built, objectID string, dist float64, sel UVSelection) (UVEditReport, error) {
	if math.IsNaN(dist) || math.IsInf(dist, 0) || dist < 0 {
		return UVEditReport{}, fmt.Errorf("uv weld: distance must be finite and >= 0, got %v", dist)
	}
	parts, err := uvEditParts(b, objectID, "weld")
	if err != nil {
		return UVEditReport{}, err
	}
	rep := UVEditReport{Parts: len(parts)}
	changed := make([]bool, len(parts))
	cell := max(dist, 1e-7)
	for pi, p := range parts {
		m := p.Mesh()
		var order []int
		for v, uv := range m.UVs {
			if sel.Has(uv) {
				order = append(order, v)
			}
		}
		rep.Selected += len(order)
		if dist == 0 {
			continue
		}
		slices.SortStableFunc(order, func(a, b int) int {
			if c := cmp.Compare(m.UVs[a].X, m.UVs[b].X); c != 0 {
				return c
			}
			return cmp.Compare(m.UVs[a].Y, m.UVs[b].Y)
		})
		cellOf := func(uv math3d.Vec2) [2]int64 {
			return [2]int64{int64(math.Floor(float64(uv.X) / cell)), int64(math.Floor(float64(uv.Y) / cell))}
		}
		grid := map[[2]int64][]int{}
		for _, v := range order {
			c := cellOf(m.UVs[v])
			grid[c] = append(grid[c], v)
		}
		merged := make([]bool, len(m.UVs))
		for _, seed := range order {
			if merged[seed] {
				continue
			}
			s := m.UVs[seed]
			c := cellOf(s)
			cluster := []int{seed}
			merged[seed] = true
			for dx := int64(-1); dx <= 1; dx++ {
				for dy := int64(-1); dy <= 1; dy++ {
					for _, v := range grid[[2]int64{c[0] + dx, c[1] + dy}] {
						if merged[v] {
							continue
						}
						du, dv := float64(m.UVs[v].X-s.X), float64(m.UVs[v].Y-s.Y)
						if math.Hypot(du, dv) <= dist {
							merged[v] = true
							cluster = append(cluster, v)
						}
					}
				}
			}
			if len(cluster) < 2 {
				continue
			}
			var su, sv float64
			for _, v := range cluster {
				su += float64(m.UVs[v].X)
				sv += float64(m.UVs[v].Y)
			}
			avg := math3d.Vec2{X: float32(su / float64(len(cluster))), Y: float32(sv / float64(len(cluster)))}
			for _, v := range cluster {
				if m.UVs[v] != avg {
					setEditUV(m, v, avg)
					rep.Moved++
					changed[pi] = true
				}
			}
		}
	}
	return rep, finishEditParts(parts, changed)
}

// AlignBuiltUVs flattens the selected UV0 vertices of visible drawables in b (or objectID and its descendants when non-empty) onto one line through the centre of their bounds, as Blender's UV Align does: x gives them one U, y one V, and auto picks the axis along which they are already narrower. Positions and triangles stay as they are; tangents are regenerated on changed parts.
func AlignBuiltUVs(b *scenemodel.Built, objectID string, axis UVAlignAxis, sel UVSelection) (UVEditReport, error) {
	switch axis {
	case UVAlignX, UVAlignY, UVAlignAuto:
	default:
		return UVEditReport{}, fmt.Errorf("uv align: axis must be x, y or auto, got %q", axis)
	}
	parts, err := uvEditParts(b, objectID, "align")
	if err != nil {
		return UVEditReport{}, err
	}
	rep := UVEditReport{Parts: len(parts)}
	minU, minV := float32(math.Inf(1)), float32(math.Inf(1))
	maxU, maxV := float32(math.Inf(-1)), float32(math.Inf(-1))
	for _, p := range parts {
		for _, uv := range p.Mesh().UVs {
			if sel.Has(uv) {
				rep.Selected++
				minU, maxU = min(minU, uv.X), max(maxU, uv.X)
				minV, maxV = min(minV, uv.Y), max(maxV, uv.Y)
			}
		}
	}
	if rep.Selected == 0 {
		return UVEditReport{}, errors.New("uv align: no UVs selected")
	}
	if axis == UVAlignAuto {
		axis = UVAlignY
		if maxU-minU <= maxV-minV {
			axis = UVAlignX
		}
	}
	rep.Axis = string(axis)
	cu := float32((float64(minU) + float64(maxU)) / 2)
	cv := float32((float64(minV) + float64(maxV)) / 2)
	changed := make([]bool, len(parts))
	for pi, p := range parts {
		m := p.Mesh()
		for v, uv := range m.UVs {
			if !sel.Has(uv) {
				continue
			}
			out := uv
			if axis == UVAlignX {
				out.X = cu
			} else {
				out.Y = cv
			}
			if out != uv {
				setEditUV(m, v, out)
				rep.Moved++
				changed[pi] = true
			}
		}
	}
	return rep, finishEditParts(parts, changed)
}

// SnapBuiltUVsToPixels rounds the selected UV0 vertices of visible drawables in b (or objectID and its descendants when non-empty) to the texel centres or corners of a width x height texture, as Blender's Snap to Pixels does for pixel-art textures. Positions and triangles stay as they are; tangents are regenerated on changed parts.
func SnapBuiltUVsToPixels(b *scenemodel.Built, objectID string, width, height int, round UVPixelRound, sel UVSelection) (UVEditReport, error) {
	if width < 1 || height < 1 {
		return UVEditReport{}, fmt.Errorf("uv snap: texture size must be at least 1x1, got %dx%d", width, height)
	}
	if round != UVPixelCenter && round != UVPixelCorner {
		return UVEditReport{}, fmt.Errorf("uv snap: pixel round must be center or corner, got %q", round)
	}
	parts, err := uvEditParts(b, objectID, "snap")
	if err != nil {
		return UVEditReport{}, err
	}
	snap := func(x float32, size int) float32 {
		s := float64(size)
		if round == UVPixelCorner {
			return float32(math.Round(float64(x)*s) / s)
		}
		return float32((math.Floor(float64(x)*s) + 0.5) / s)
	}
	rep := UVEditReport{Parts: len(parts)}
	changed := make([]bool, len(parts))
	for pi, p := range parts {
		m := p.Mesh()
		for v, uv := range m.UVs {
			if !sel.Has(uv) {
				continue
			}
			rep.Selected++
			out := math3d.Vec2{X: snap(uv.X, width), Y: snap(uv.Y, height)}
			if out != uv {
				setEditUV(m, v, out)
				rep.Moved++
				changed[pi] = true
			}
		}
	}
	return rep, finishEditParts(parts, changed)
}
