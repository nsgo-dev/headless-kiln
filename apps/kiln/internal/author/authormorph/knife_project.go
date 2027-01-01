package authormorph

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// KnifeKeep picks which faces KnifeProjectBuilt keeps after cutting.
type KnifeKeep string

const (
	// KnifeKeepAll keeps every face: the outline only becomes mesh edges, Blender's Knife Project.
	KnifeKeepAll KnifeKeep = "all"
	// KnifeKeepOutside removes the cut faces inside the outline, punching a hole.
	KnifeKeepOutside KnifeKeep = "outside"
	// KnifeKeepInside keeps only the cut faces inside the outline, a cookie-cut piece.
	KnifeKeepInside KnifeKeep = "inside"

	// knpSnapFrac is the snap radius as a fraction of the larger side of the projected mesh and outline bounds: outline points this close to a mesh vertex or edge move onto it, and cuts this close to a mesh vertex land on it.
	knpSnapFrac = 1e-5
)

// KnifeProjectOptions configures KnifeProjectBuilt.
type KnifeProjectOptions struct {
	// Outlines are closed loops of at least three points in the plane across Axis, in the other two world axes in x, y, z order (y,z for x; x,z for y; x,y for z). Loops must not cross themselves or each other; a loop inside another one cuts an island.
	Outlines [][][2]float64
	// Axis is the side the outlines are seen from: +x, -x, +y, -y, +z or -z; empty means +z.
	Axis string
	// Through cuts every face under an outline; otherwise only faces turned toward the Axis side are cut (no occlusion test).
	Through bool
	// Keep picks the faces to keep; empty means KnifeKeepAll.
	Keep KnifeKeep
}

// KnifeProjectReport summarizes a knife project.
type KnifeProjectReport struct {
	Axis            string    `json:"axis"`
	Through         bool      `json:"through"`
	Keep            KnifeKeep `json:"keep"`
	Outlines        int       `json:"outlines"`
	Parts           int       `json:"parts"`
	VerticesBefore  int       `json:"verticesBefore"`
	VerticesAfter   int       `json:"verticesAfter"`
	TrianglesBefore int       `json:"trianglesBefore"`
	TrianglesAfter  int       `json:"trianglesAfter"`
	// FacesCut counts source triangles an outline crosses or encloses part of.
	FacesCut int `json:"facesCut"`
	// EdgePoints counts the points inserted on mesh edges where an outline crosses them, once per welded edge.
	EdgePoints int `json:"edgePoints"`
	// InsideTriangles counts cut-side triangles inside an outline, before Keep removes or keeps them.
	InsideTriangles int `json:"insideTriangles"`
	// Removed counts the triangles Keep dropped.
	Removed int `json:"removed"`
	// Unresolved counts source triangles whose cut could not be triangulated; they keep the edge points (so the mesh stays watertight) but not the outline across them.
	Unresolved int `json:"unresolved,omitempty"`
}

// ParseKnifeKeep parses a -keep value.
func ParseKnifeKeep(s string) (KnifeKeep, error) {
	switch k := KnifeKeep(s); k {
	case KnifeKeepAll, KnifeKeepOutside, KnifeKeepInside:
		return k, nil
	case "":
		return KnifeKeepAll, nil
	}
	return "", fmt.Errorf("unknown keep %q (want all, outside or inside)", s)
}

// knpAxis returns the projected axis index, the viewing sign and the two plane axes.
func knpAxis(s string) (axis int, sign float64, u, v int, err error) {
	sign = 1
	switch s {
	case "", "+z", "z":
		return 2, 1, 0, 1, nil
	case "-z":
		return 2, -1, 0, 1, nil
	case "+y", "y":
		return 1, 1, 0, 2, nil
	case "-y":
		return 1, -1, 0, 2, nil
	case "+x", "x":
		return 0, 1, 1, 2, nil
	case "-x":
		return 0, -1, 1, 2, nil
	}
	return 0, sign, 0, 0, fmt.Errorf("unknown axis %q (want +x, -x, +y, -y, +z or -z)", s)
}

type knpPartRef struct {
	d     *scenemodel.Drawable
	pi    int
	sm    authormeshchair.SeamMesh
	posID []uint32
	local [][3]float64
	world [][3]float64
	proj  [][2]float64
}

// knpEdge holds the cuts of one welded edge, with parameters running from the lexicographically smaller world endpoint a to b.
type knpEdge struct {
	a, b [3]float64
	ts   []float64
}

type knpEdgeKey [2][3]float64

func knpLexLess(a, b [3]float64) bool {
	for i := range 3 {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

func knpKey(a, b [3]float64) (knpEdgeKey, bool) {
	if knpLexLess(b, a) {
		return knpEdgeKey{b, a}, false
	}
	return knpEdgeKey{a, b}, true
}

// KnifeProjectBuilt cuts the outlines into the triangles of every visible drawable of b the way Blender's Knife Project does: each outline is projected along Axis onto the faces under it, crossing points are inserted on the mesh edges (shared by both faces so the mesh stays watertight) and the faces are retriangulated so the outline becomes a chain of mesh edges. Vertex attributes, skin weights and morph targets are interpolated, seams stay split, and Keep can drop the cut faces inside or outside the outlines.
func KnifeProjectBuilt(b *scenemodel.Built, opts KnifeProjectOptions) (KnifeProjectReport, error) {
	if b == nil {
		return KnifeProjectReport{}, errors.New("knife: nil built scene")
	}
	axis, sign, ua, va, err := knpAxis(opts.Axis)
	if err != nil {
		return KnifeProjectReport{}, fmt.Errorf("knife: %w", err)
	}
	keep, err := ParseKnifeKeep(string(opts.Keep))
	if err != nil {
		return KnifeProjectReport{}, fmt.Errorf("knife: %w", err)
	}
	if len(opts.Outlines) == 0 {
		return KnifeProjectReport{}, errors.New("knife: no outline")
	}
	loops := make([][][2]float64, len(opts.Outlines))
	for li, l := range opts.Outlines {
		if len(l) < 3 {
			return KnifeProjectReport{}, fmt.Errorf("knife: outline %d has %d points, want at least 3", li+1, len(l))
		}
		for _, p := range l {
			if math.IsNaN(p[0]) || math.IsNaN(p[1]) || math.IsInf(p[0], 0) || math.IsInf(p[1], 0) {
				return KnifeProjectReport{}, fmt.Errorf("knife: outline %d has a non-finite point", li+1)
			}
		}
		loops[li] = slices.Clone(l)
		// Drop a repeated closing point.
		if n := len(loops[li]); loops[li][0] == loops[li][n-1] {
			loops[li] = loops[li][:n-1]
		}
	}
	axisName := opts.Axis
	if axisName == "" || len(axisName) == 1 {
		axisName = "+" + string("xyz"[axis])
	}
	rep := KnifeProjectReport{Axis: axisName, Through: opts.Through, Keep: keep, Outlines: len(loops)}

	var parts []*knpPartRef
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			part := &d.Parts[pi]
			if len(part.Mesh.Positions) == 0 {
				continue
			}
			p := &knpPartRef{d: d, pi: pi, sm: authorseamrepair.NewSeamMesh(part.Mesh, part.VertexColors, part.Skin)}
			p.posID = authormeshchair.BuildPositionIDs(p.sm.Positions)
			p.local, _ = authormeshdecimate.BuildPosCoords(p.sm.Positions, p.posID)
			p.world = make([][3]float64, len(p.local))
			p.proj = make([][2]float64, len(p.local))
			for i, c := range p.local {
				w := wm.TransformPoint(math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])})
				p.world[i] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
				p.proj[i] = [2]float64{p.world[i][ua], p.world[i][va]}
			}
			parts = append(parts, p)
		}
	}

	// The snap radius scales with the projected bounds of the mesh and the outlines.
	lo := [2]float64{math.Inf(1), math.Inf(1)}
	hi := [2]float64{math.Inf(-1), math.Inf(-1)}
	grow := func(p [2]float64) {
		for i := range 2 {
			lo[i], hi[i] = min(lo[i], p[i]), max(hi[i], p[i])
		}
	}
	for _, p := range parts {
		for _, q := range p.proj {
			grow(q)
		}
	}
	for _, l := range loops {
		for _, q := range l {
			grow(q)
		}
	}
	snap := knpSnapFrac * max(hi[0]-lo[0], hi[1]-lo[1], 1e-9)

	// Snap outline points onto nearby projected mesh vertices, then edges, so near-coincident cuts land exactly.
	for li := range loops {
		for pi, q := range loops[li] {
			best, bestD := q, snap
			snapped := false
			for _, p := range parts {
				for _, v := range p.proj {
					if d := math.Hypot(v[0]-q[0], v[1]-q[1]); d <= bestD {
						best, bestD, snapped = v, d, true
					}
				}
			}
			if !snapped {
				bestD = snap
				for _, p := range parts {
					for _, t := range p.sm.Tris {
						for k := range 3 {
							a, c := p.proj[p.posID[t[k]]], p.proj[p.posID[t[(k+1)%3]]]
							if x, d, ok := knpClosestOnSegment(q, a, c); ok && d <= bestD {
								best, bestD = x, d
							}
						}
					}
				}
			}
			loops[li][pi] = best
		}
	}
	if err := knpCheckSimple(loops, snap); err != nil {
		return rep, err
	}
	for li, l := range loops {
		if math.Abs(knpArea(l)) <= snap*snap {
			return rep, fmt.Errorf("knife: outline %d encloses no area", li+1)
		}
	}

	// Collect the welded edges of faces that are cut, then compute their crossings once each.
	axisDir := [3]float64{}
	axisDir[axis] = sign
	cuttable := make([][]bool, len(parts))
	edges := map[knpEdgeKey]*knpEdge{}
	for i, p := range parts {
		cuttable[i] = make([]bool, len(p.sm.Tris))
		for ti, t := range p.sm.Tris {
			if !knpValidTri(p, t) {
				continue
			}
			w0, w1, w2 := p.world[p.posID[t[0]]], p.world[p.posID[t[1]]], p.world[p.posID[t[2]]]
			n := knpCross3(knpSub3(w1, w0), knpSub3(w2, w0))
			if !opts.Through && n[0]*axisDir[0]+n[1]*axisDir[1]+n[2]*axisDir[2] <= 0 {
				continue
			}
			p0, p1, p2 := p.proj[p.posID[t[0]]], p.proj[p.posID[t[1]]], p.proj[p.posID[t[2]]]
			if !knpTriCuttable(p0, p1, p2, snap) {
				continue
			}
			cuttable[i][ti] = true
			for k := range 3 {
				a, c := p.world[p.posID[t[k]]], p.world[p.posID[t[(k+1)%3]]]
				key, _ := knpKey(a, c)
				if _, ok := edges[key]; !ok {
					edges[key] = &knpEdge{a: key[0], b: key[1]}
				}
			}
		}
	}
	keys := make([]knpEdgeKey, 0, len(edges))
	for k := range edges {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(x, y knpEdgeKey) int {
		for i := range 2 {
			for j := range 3 {
				if c := cmp.Compare(x[i][j], y[i][j]); c != 0 {
					return c
				}
			}
		}
		return 0
	})
	for _, k := range keys {
		e := edges[k]
		e.ts = knpEdgeCuts([2]float64{e.a[ua], e.a[va]}, [2]float64{e.b[ua], e.b[va]}, loops, snap)
		rep.EdgePoints += len(e.ts)
	}

	for i, p := range parts {
		if err := knpCutPart(p, cuttable[i], edges, loops, keep, snap, &rep); err != nil {
			return rep, err
		}
	}
	if rep.FacesCut == 0 {
		return rep, errors.New("knife: no face lies under the outlines")
	}
	return rep, nil
}

func knpValidTri(p *knpPartRef, t [3]uint32) bool {
	n := uint32(len(p.sm.Positions))
	if t[0] >= n || t[1] >= n || t[2] >= n {
		return false
	}
	a, b, c := p.posID[t[0]], p.posID[t[1]], p.posID[t[2]]
	return a != b && b != c && a != c
}

func knpTriCuttable(p0, p1, p2 [2]float64, snap float64) bool {
	det := knpCross2(knpSub2(p1, p0), knpSub2(p2, p0))
	l := max(knpDist2(p0, p1), knpDist2(p1, p2), knpDist2(p2, p0))
	// The projected triangle must be wider than the snap radius.
	return l > 0 && math.Abs(det)/l > 2*snap
}

// knpPt is one point of a triangle being cut, in barycentric coordinates.
type knpPt struct {
	kind   int // 0 corner, 1 edge point, 2 outline vertex
	corner int
	edge   int // triangle side k of an edge point (corner k to k+1)
	canon  int // index into the welded edge's ts
	loop   int
	vert   int
	b      [3]float64
}

const (
	knpCorner = iota
	knpEdgePt
	knpInterior
)

func knpCutPart(p *knpPartRef, cuttable []bool, edges map[knpEdgeKey]*knpEdge, loops [][][2]float64, keep KnifeKeep, snap float64, rep *KnifeProjectReport) error {
	sm := &p.sm
	origN := len(sm.Positions)
	origT := len(sm.Tris)
	flags := minsAttrFlags{
		hasNorm:   len(sm.Normals) > 0,
		hasUV:     len(sm.Uvs) > 0,
		hasUV2:    len(sm.Uv2s) > 0,
		hasCol:    len(sm.Colors) > 0,
		hasLinCol: len(sm.LinearColors) > 0,
		hasTan:    len(sm.Tangents) > 0,
		hasVCol:   len(sm.VertexColors) > 0,
		hasSkin:   sm.Skin != nil,
	}
	view := render3d.Mesh{Positions: sm.Positions, Normals: sm.Normals, UVs: sm.Uvs, UV2s: sm.Uv2s, Colors: sm.Colors, LinearColors: sm.LinearColors, Tangents: sm.Tangents}
	var origins []lcOrigin
	appendBlend := func(tri [3]uint32, w [3]float64) uint32 {
		var pos, nrm [3]float64
		for k := range 3 {
			lp := sm.Positions[tri[k]]
			pos[0] += w[k] * float64(lp.X)
			pos[1] += w[k] * float64(lp.Y)
			pos[2] += w[k] * float64(lp.Z)
			if flags.hasNorm {
				ln := view.Normals[tri[k]]
				nrm[0] += w[k] * float64(ln.X)
				nrm[1] += w[k] * float64(ln.Y)
				nrm[2] += w[k] * float64(ln.Z)
			}
		}
		pv := math3d.Vec3{X: float32(pos[0]), Y: float32(pos[1]), Z: float32(pos[2])}
		nv := minsNormalizeVec3(math3d.Vec3{X: float32(nrm[0]), Y: float32(nrm[1]), Z: float32(nrm[2])})
		vd := minsBlendVertex(&view, sm.VertexColors, sm.Skin, tri[:], w[:], pv, nv, flags)
		idx := sm.CloneVertex(tri[0])
		sm.Positions[idx] = vd.pos
		if flags.hasNorm {
			sm.Normals[idx] = vd.norm
		}
		if flags.hasUV {
			sm.Uvs[idx] = vd.uv
		}
		if flags.hasUV2 {
			sm.Uv2s[idx] = vd.uv2
		}
		if flags.hasCol {
			sm.Colors[idx] = vd.col
		}
		if flags.hasLinCol {
			sm.LinearColors[idx] = vd.linCol
		}
		if flags.hasTan {
			sm.Tangents[idx] = vd.tan
		}
		if flags.hasVCol {
			sm.VertexColors[idx] = vd.vcol
		}
		if flags.hasSkin {
			sm.Skin.Joints[idx] = vd.joints
			sm.Skin.Weights[idx] = vd.weight
		}
		// cloneVertex may reallocate the attribute slices.
		view = render3d.Mesh{Positions: sm.Positions, Normals: sm.Normals, UVs: sm.Uvs, UV2s: sm.Uv2s, Colors: sm.Colors, LinearColors: sm.LinearColors, Tangents: sm.Tangents}
		origins = append(origins, lcOrigin{v: tri, w: w})
		return idx
	}
	// Edge points are shared by faces that share both attribute vertices of the edge, so seams stay split and the rest stays welded.
	edgeVerts := map[[3]uint32]uint32{}

	of := meshfaces.Of(sm.Faces, len(sm.Tris))
	diagonals := meshfaces.Diagonals(sm.Positions, sm.Tris, sm.Faces)
	onDiagonal := make(map[uint32]bool)
	// piece numbers the regions the cuts leave of every triangle.
	piece := 0
	var regions [][]int
	var cuts []meshfaces.Cut
	changed := false
	var out [][3]uint32
	var inside []bool
	emit := func(ti int, t [3]uint32, region int, in bool) {
		out = append(out, t)
		inside = append(inside, in)
		if of != nil {
			cuts = append(cuts, meshfaces.Cut{Tri: t, Face: of[ti], Piece: piece + region})
		}
	}
	for ti, t := range sm.Tris {
		piece += max(len(regions), 1)
		regions = nil
		if !knpValidTri(p, t) {
			emit(ti, t, 0, false)
			continue
		}
		var pids [3]uint32
		var pr [3][2]float64
		for k := range 3 {
			pids[k] = p.posID[t[k]]
			pr[k] = p.proj[pids[k]]
		}
		// The boundary walks the corners and the edge points of each side in order.
		var pts []knpPt
		var boundary []int
		var sideEdges [3]*knpEdge
		var sideFwd [3]bool
		for k := range 3 {
			pts = append(pts, knpPt{kind: knpCorner, corner: k, b: knpUnit(k)})
			boundary = append(boundary, len(pts)-1)
			key, fwd := knpKey(p.world[pids[k]], p.world[pids[(k+1)%3]])
			e := edges[key]
			sideEdges[k], sideFwd[k] = e, fwd
			if e == nil {
				continue
			}
			n := len(e.ts)
			for j := range n {
				c := j
				tt := e.ts[j]
				if !fwd {
					c = n - 1 - j
					tt = 1 - e.ts[c]
				}
				var bw [3]float64
				bw[k], bw[(k+1)%3] = 1-tt, tt
				pts = append(pts, knpPt{kind: knpEdgePt, edge: k, canon: c, b: bw})
				boundary = append(boundary, len(pts)-1)
			}
		}

		regions = [][]int{boundary}
		cut := false
		ok := true
		if cuttable[ti] {
			var chains [][]int
			var holes [][]int
			pts, chains, holes, ok = knpTriChains(pts, pr, loops, snap)
			if ok && len(chains)+len(holes) > 0 {
				cut = true
				regions, ok = knpSplitRegions(regions, chains, holes, pts)
			}
		}
		coord := func(i int) [2]float64 { return [2]float64{pts[i].b[1], pts[i].b[2]} }
		var tris [][3]int
		var regionOf []int
		if ok {
			for ri, r := range regions {
				rt, good := knpEarClip(r, coord, func(i int) [3]float64 { return knpBaryPos(sm, t, pts[i].b) })
				if !good {
					ok = false
					break
				}
				tris = append(tris, rt...)
				regionOf = append(regionOf, slices.Repeat([]int{ri}, len(rt))...)
			}
		}
		if !ok {
			rep.Unresolved++
			cut = false
			tris, ok = knpEarClip(boundary, coord, func(i int) [3]float64 { return knpBaryPos(sm, t, pts[i].b) })
			if !ok {
				return fmt.Errorf("knife: cannot retriangulate a face of part %d", p.pi)
			}
			regionOf = make([]int, len(tris))
		}
		insideOf := func(bw [3]float64) bool {
			if !cuttable[ti] {
				return false
			}
			var x [2]float64
			for k := range 3 {
				x[0] += bw[k] * pr[k][0]
				x[1] += bw[k] * pr[k][1]
			}
			return knpInLoops(x, loops)
		}
		if len(pts) == 3 {
			in := insideOf([3]float64{1.0 / 3, 1.0 / 3, 1.0 / 3})
			if in {
				rep.FacesCut++
				rep.InsideTriangles++
			}
			emit(ti, t, 0, in)
			continue
		}
		changed = true
		// A face only split at its edges is inside or outside as a whole.
		wholeIn := !cut && insideOf([3]float64{1.0 / 3, 1.0 / 3, 1.0 / 3})
		if cut || wholeIn {
			rep.FacesCut++
		}
		vidx := make([]int64, len(pts))
		for i := range vidx {
			vidx[i] = -1
		}
		vert := func(i int) uint32 {
			if vidx[i] >= 0 {
				return uint32(vidx[i])
			}
			pt := pts[i]
			var v uint32
			switch pt.kind {
			case knpCorner:
				v = t[pt.corner]
			case knpEdgePt:
				k := pt.edge
				u, w := t[k], t[(k+1)%3]
				if !sideFwd[k] {
					u, w = w, u
				}
				key := [3]uint32{u, w, uint32(pt.canon)}
				if got, ok := edgeVerts[key]; ok {
					v = got
				} else {
					tt := sideEdges[k].ts[pt.canon]
					v = appendBlend([3]uint32{u, w, u}, [3]float64{1 - tt, tt, 0})
					edgeVerts[key] = v
					if diagonals[[2]uint32{min(u, w), max(u, w)}] {
						onDiagonal[v] = true
					}
				}
			default:
				v = appendBlend(t, pt.b)
			}
			vidx[i] = int64(v)
			return v
		}
		for i, tr := range tris {
			c := [3]float64{}
			for _, at := range tr {
				for k := range 3 {
					c[k] += pts[at].b[k] / 3
				}
			}
			in := wholeIn || (cut && insideOf(c))
			if in {
				rep.InsideTriangles++
			}
			emit(ti, [3]uint32{vert(tr[0]), vert(tr[1]), vert(tr[2])}, regionOf[i], in)
		}
	}

	var faces []uint32
	if of != nil && changed {
		var from []int
		out, faces, from = meshfaces.Rejoin(cuts, sm.Positions, func(v uint32) bool { return onDiagonal[v] })
		was := inside
		inside = make([]bool, len(from))
		for i, at := range from {
			inside[i] = was[at]
		}
		rep.InsideTriangles += knpCount(inside) - knpCount(was)
	} else {
		faces = sm.Faces
	}
	if keep != KnifeKeepAll {
		var picked []int
		all := len(out)
		filtered := out[:0]
		for i, tr := range out {
			if inside[i] == (keep == KnifeKeepInside) {
				filtered = append(filtered, tr)
				picked = append(picked, i)
			} else {
				rep.Removed++
				changed = true
			}
		}
		out = filtered
		faces = meshfaces.Pick(faces, all, picked)
	}
	if !changed {
		return nil
	}
	sm.Tris, sm.Faces = out, faces

	part := &p.d.Parts[p.pi]
	targets := p.d.MorphTargets(p.pi)
	for ti := range targets {
		targets[ti].Positions = lcExtendDeltas(targets[ti].Positions, origins)
		if len(targets[ti].Normals) > 0 {
			targets[ti].Normals = lcExtendDeltas(targets[ti].Normals, origins)
		}
	}
	// Drop vertices no triangle uses any more, keeping order.
	used := make([]bool, len(sm.Positions))
	for _, tr := range sm.Tris {
		used[tr[0]], used[tr[1]], used[tr[2]] = true, true, true
	}
	if slices.Contains(used, false) {
		remap := make([]uint32, len(used))
		var keepOrder []uint32
		for i, u := range used {
			if u {
				remap[i] = uint32(len(keepOrder))
				keepOrder = append(keepOrder, uint32(i))
			}
		}
		sm.RemapVertices(keepOrder)
		for i, tr := range sm.Tris {
			sm.Tris[i] = [3]uint32{remap[tr[0]], remap[tr[1]], remap[tr[2]]}
		}
		for ti := range targets {
			targets[ti].Positions = knpPick(targets[ti].Positions, keepOrder)
			if len(targets[ti].Normals) > 0 {
				targets[ti].Normals = knpPick(targets[ti].Normals, keepOrder)
			}
		}
	}

	rep.Parts++
	rep.VerticesBefore += origN
	rep.TrianglesBefore += origT
	hadTangents := len(part.Mesh.Tangents) == origN
	part.Mesh, part.VertexColors, part.Skin = sm.ToMesh()
	if hadTangents && len(sm.Tris) > 0 {
		minsRefreshTangents(&part.Mesh)
	}
	if len(targets) > 0 {
		if err := p.d.SetMorphTargets(p.pi, targets); err != nil {
			return fmt.Errorf("knife: morph targets: %w", err)
		}
	}
	rep.VerticesAfter += len(part.Mesh.Positions)
	rep.TrianglesAfter += len(part.Mesh.Indices) / 3
	return nil
}

func knpPick(d []math3d.Vec3, keepOrder []uint32) []math3d.Vec3 {
	out := make([]math3d.Vec3, len(keepOrder))
	for i, o := range keepOrder {
		out[i] = d[o]
	}
	return out
}

func knpBaryPos(sm *authormeshchair.SeamMesh, t [3]uint32, b [3]float64) [3]float64 {
	var p [3]float64
	for k := range 3 {
		v := sm.Positions[t[k]]
		p[0] += b[k] * float64(v.X)
		p[1] += b[k] * float64(v.Y)
		p[2] += b[k] * float64(v.Z)
	}
	return p
}

func knpUnit(k int) [3]float64 {
	var b [3]float64
	b[k] = 1
	return b
}

// knpEdgeCuts returns the sorted parameters along a->b where the outlines cross the projected edge, leaving out crossings at its ends.
func knpEdgeCuts(a, b [2]float64, loops [][][2]float64, snap float64) []float64 {
	d := knpSub2(b, a)
	dl := math.Hypot(d[0], d[1])
	if dl <= 2*snap {
		return nil
	}
	var ts []float64
	for _, l := range loops {
		for i, p := range l {
			q := l[(i+1)%len(l)]
			r := knpSub2(q, p)
			rl := math.Hypot(r[0], r[1])
			den := knpCross2(d, r)
			if math.Abs(den) <= 1e-12*dl*rl {
				continue
			}
			ap := knpSub2(p, a)
			t := knpCross2(ap, r) / den
			s := knpCross2(ap, d) / den
			if s*rl < -snap || (s-1)*rl > snap || t*dl < -snap || (t-1)*dl > snap {
				continue
			}
			// A crossing at an outline point takes the point's own projection, so both segments meeting there agree.
			switch {
			case s*rl <= snap:
				t = (ap[0]*d[0] + ap[1]*d[1]) / (dl * dl)
			case (1-s)*rl <= snap:
				aq := knpSub2(q, a)
				t = (aq[0]*d[0] + aq[1]*d[1]) / (dl * dl)
			}
			if t*dl <= snap || (1-t)*dl <= snap {
				continue
			}
			ts = append(ts, t)
		}
	}
	slices.Sort(ts)
	out := ts[:0]
	for _, t := range ts {
		if len(out) > 0 && (t-out[len(out)-1])*dl <= snap {
			continue
		}
		out = append(out, t)
	}
	return out
}

// knpTriChains clips the outlines to one projected triangle and returns the chains that cross it (both ends on its boundary) and the loops that lie wholly inside it. Outline vertices inside the triangle are appended to pts.
func knpTriChains(pts []knpPt, pr [3][2]float64, loops [][][2]float64, snap float64) ([]knpPt, [][]int, [][]int, bool) {
	det := knpCross2(knpSub2(pr[1], pr[0]), knpSub2(pr[2], pr[0]))
	// h[k] is the height of the triangle over the side opposite corner k.
	var h [3]float64
	for k := range 3 {
		h[k] = math.Abs(det) / knpDist2(pr[(k+1)%3], pr[(k+2)%3])
	}
	bary := func(x [2]float64) [3]float64 {
		b1 := knpCross2(knpSub2(x, pr[0]), knpSub2(pr[2], pr[0])) / det
		b2 := knpCross2(knpSub2(pr[1], pr[0]), knpSub2(x, pr[0])) / det
		return [3]float64{1 - b1 - b2, b1, b2}
	}
	onBoundary := func(b [3]float64) bool {
		for k := range 3 {
			if b[k]*h[k] <= snap {
				return true
			}
		}
		return false
	}
	toXY := func(b [3]float64) [2]float64 {
		var x [2]float64
		for k := range 3 {
			x[0] += b[k] * pr[k][0]
			x[1] += b[k] * pr[k][1]
		}
		return x
	}
	nBoundary := len(pts)
	nearestBoundary := func(b [3]float64) (int, bool) {
		x := toXY(b)
		best, bestD := -1, math.Inf(1)
		for i := range nBoundary {
			if d := knpDist2(x, toXY(pts[i].b)); d < bestD {
				best, bestD = i, d
			}
		}
		return best, bestD <= 10*snap
	}

	var chains, holes [][]int
	for li, l := range loops {
		n := len(l)
		type piece struct {
			seg      int
			a, b     int
			aIn, bIn bool
		}
		var pieces []piece
		interior := map[int]int{}
		vertexPt := func(vi int, b [3]float64) int {
			if idx, ok := interior[vi]; ok {
				return idx
			}
			pts = append(pts, knpPt{kind: knpInterior, loop: li, vert: vi, b: b})
			interior[vi] = len(pts) - 1
			return len(pts) - 1
		}
		for i := range n {
			p, q := l[i], l[(i+1)%n]
			bp, bq := bary(p), bary(q)
			s0, s1 := 0.0, 1.0
			for k := range 3 {
				// Clip exactly, so an entry or exit lies on the side itself and matches the edge point computed for it.
				f0, df := bp[k], bq[k]-bp[k]
				switch {
				case df > 0:
					s0 = max(s0, -f0/df)
				case df < 0:
					s1 = min(s1, -f0/df)
				default:
					if f0 < 0 {
						s1 = -1
					}
				}
			}
			segLen := knpDist2(p, q)
			if (s1-s0)*segLen <= snap {
				continue
			}
			at := func(s float64) [3]float64 {
				return [3]float64{bp[0] + s*(bq[0]-bp[0]), bp[1] + s*(bq[1]-bp[1]), bp[2] + s*(bq[2]-bp[2])}
			}
			// A piece with both ends on the same side runs along it and splits nothing.
			e0, e1 := at(s0), at(s1)
			along := false
			for k := range 3 {
				if e0[k]*h[k] <= snap && e1[k]*h[k] <= snap {
					along = true
				}
			}
			if along {
				continue
			}
			pc := piece{seg: i}
			ends := [2]float64{s0, s1}
			for e, s := range ends {
				b := at(s)
				var idx int
				in := false
				if !onBoundary(b) {
					vi := i
					if e == 1 {
						vi = (i + 1) % n
					}
					if (e == 0 && s*segLen > snap) || (e == 1 && (1-s)*segLen > snap) {
						return pts, nil, nil, false
					}
					idx, in = vertexPt(vi, bary(l[vi])), true
				} else {
					var good bool
					if idx, good = nearestBoundary(b); !good {
						return pts, nil, nil, false
					}
				}
				if e == 0 {
					pc.a, pc.aIn = idx, in
				} else {
					pc.b, pc.bIn = idx, in
				}
			}
			pieces = append(pieces, pc)
		}
		if len(pieces) == 0 {
			continue
		}
		start := -1
		for i, pc := range pieces {
			if !pc.aIn {
				start = i
				break
			}
		}
		if start < 0 {
			// Every piece runs between interior points: the loop lies wholly inside.
			if len(pieces) != n {
				return pts, nil, nil, false
			}
			hole := make([]int, n)
			for i, pc := range pieces {
				hole[i] = pc.a
			}
			holes = append(holes, hole)
			continue
		}
		var cur []int
		for j := range pieces {
			pc := pieces[(start+j)%len(pieces)]
			if cur == nil {
				if pc.aIn {
					return pts, nil, nil, false
				}
				cur = []int{pc.a}
			} else if !pc.aIn || cur[len(cur)-1] != pc.a {
				return pts, nil, nil, false
			}
			cur = append(cur, pc.b)
			if !pc.bIn {
				chains = append(chains, cur)
				cur = nil
			}
		}
		if cur != nil {
			return pts, nil, nil, false
		}
	}
	return pts, chains, holes, true
}

func knpRegionArea(r []int, pts []knpPt) float64 {
	var a float64
	for i, v := range r {
		p, q := pts[v].b, pts[r[(i+1)%len(r)]].b
		a += p[1]*q[2] - q[1]*p[2]
	}
	return a / 2
}

func knpInRegion(x [2]float64, r []int, pts []knpPt) bool {
	in := false
	for i, v := range r {
		p, q := pts[v].b, pts[r[(i+1)%len(r)]].b
		if (p[2] > x[1]) != (q[2] > x[1]) {
			if x[0] < p[1]+(x[1]-p[2])*(q[1]-p[1])/(q[2]-p[2]) {
				in = !in
			}
		}
	}
	return in
}

// knpSplitRegions splits the triangle's boundary polygon along each chain and bridges each wholly-inside loop into the region holding it, keeping every region counter-clockwise in barycentric space.
func knpSplitRegions(regions [][]int, chains, holes [][]int, pts []knpPt) ([][]int, bool) {
	for _, ch := range chains {
		a, b := ch[0], ch[len(ch)-1]
		pa, pb := pts[ch[0]].b, pts[ch[1]].b
		probe := [2]float64{(pa[1] + pb[1]) / 2, (pa[2] + pb[2]) / 2}
		ri := -1
		for i, r := range regions {
			if slices.Contains(r, a) && slices.Contains(r, b) && knpInRegion(probe, r, pts) {
				ri = i
				break
			}
		}
		if ri < 0 {
			return nil, false
		}
		r := regions[ri]
		ia := slices.Index(r, a)
		var r1, r2 []int
		if a == b {
			loop := slices.Clone(ch[:len(ch)-1])
			if knpRegionArea(loop, pts) < 0 {
				slices.Reverse(loop[1:])
			}
			back := slices.Clone(loop[1:])
			slices.Reverse(back)
			r1 = loop
			r2 = append(append(append(slices.Clone(r[:ia+1]), back...), a), r[ia+1:]...)
		} else {
			ib := slices.Index(r, b)
			for i := ia; ; i = (i + 1) % len(r) {
				r1 = append(r1, r[i])
				if i == ib {
					break
				}
			}
			for i := len(ch) - 2; i >= 1; i-- {
				r1 = append(r1, ch[i])
			}
			for i := ib; ; i = (i + 1) % len(r) {
				r2 = append(r2, r[i])
				if i == ia {
					break
				}
			}
			r2 = append(r2, ch[1:len(ch)-1]...)
		}
		if knpRegionArea(r1, pts) <= 0 || knpRegionArea(r2, pts) <= 0 {
			return nil, false
		}
		regions[ri] = r1
		regions = append(regions, r2)
	}

	slices.SortStableFunc(holes, func(x, y []int) int {
		return cmp.Compare(math.Abs(knpRegionArea(y, pts)), math.Abs(knpRegionArea(x, pts)))
	})
	for _, h := range holes {
		h = slices.Clone(h)
		if knpRegionArea(h, pts) < 0 {
			slices.Reverse(h)
		}
		probe := [2]float64{pts[h[0]].b[1], pts[h[0]].b[2]}
		ri := -1
		for i, r := range regions {
			if knpInRegion(probe, r, pts) {
				ri = i
				break
			}
		}
		if ri < 0 {
			return nil, false
		}
		r := regions[ri]
		hi, rj, found := knpBridge(r, h, pts)
		if !found {
			return nil, false
		}
		// The keyhole walks the region to rj, jumps to the hole, runs it clockwise back to hi and returns.
		kh := slices.Clone(r[:rj+1])
		for k := range len(h) + 1 {
			kh = append(kh, h[((hi-k)%len(h)+len(h))%len(h)])
		}
		kh = append(kh, r[rj:]...)
		regions[ri] = kh
		regions = append(regions, h)
	}
	return regions, true
}

// knpBridge finds the shortest segment from a hole vertex to a region vertex that crosses neither polygon.
func knpBridge(r, h []int, pts []knpPt) (int, int, bool) {
	xy := func(i int) [2]float64 { return [2]float64{pts[i].b[1], pts[i].b[2]} }
	type cand struct {
		hi, rj int
		d      float64
	}
	var cs []cand
	for hi, hv := range h {
		for rj, rv := range r {
			cs = append(cs, cand{hi, rj, knpDist2(xy(hv), xy(rv))})
		}
	}
	slices.SortStableFunc(cs, func(x, y cand) int { return cmp.Compare(x.d, y.d) })
	crosses := func(a, b [2]float64, poly []int, skip ...int) bool {
		for i, v := range poly {
			w := poly[(i+1)%len(poly)]
			if slices.Contains(skip, v) || slices.Contains(skip, w) {
				continue
			}
			if knpSegsIntersect(a, b, xy(v), xy(w)) {
				return true
			}
		}
		return false
	}
	for _, c := range cs {
		a, b := xy(h[c.hi]), xy(r[c.rj])
		if crosses(a, b, r, r[c.rj]) || crosses(a, b, h, h[c.hi]) {
			continue
		}
		mid := [2]float64{(a[0] + b[0]) / 2, (a[1] + b[1]) / 2}
		if !knpInRegion(mid, r, pts) || knpInRegion(mid, h, pts) {
			continue
		}
		return c.hi, c.rj, true
	}
	return 0, 0, false
}

// knpEarClip triangulates a counter-clockwise polygon of point ids, picking the ear with the largest smallest angle (in 3D) each step. Repeated ids (keyhole bridges) are allowed.
func knpEarClip(poly []int, xy func(int) [2]float64, pos func(int) [3]float64) ([][3]int, bool) {
	idx := slices.Clone(poly)
	var out [][3]int
	const areaEps = 1e-14
	for len(idx) > 3 {
		n := len(idx)
		best, bestQ := -1, -1.0
		for i := range n {
			a, b, c := idx[(i+n-1)%n], idx[i], idx[(i+1)%n]
			pa, pb, pc := xy(a), xy(b), xy(c)
			if knpCross2(knpSub2(pb, pa), knpSub2(pc, pb)) <= areaEps {
				continue
			}
			clear := true
			for _, o := range idx {
				if o == a || o == b || o == c {
					continue
				}
				po := xy(o)
				if po == pa || po == pb || po == pc {
					continue
				}
				if knpInTriClosed(po, pa, pb, pc) {
					clear = false
					break
				}
			}
			if !clear {
				continue
			}
			if q := knpMinAngle(pos(a), pos(b), pos(c)); q > bestQ {
				best, bestQ = i, q
			}
		}
		if best < 0 {
			return nil, false
		}
		out = append(out, [3]int{idx[(best+n-1)%n], idx[best], idx[(best+1)%n]})
		idx = slices.Delete(idx, best, best+1)
	}
	if knpCross2(knpSub2(xy(idx[1]), xy(idx[0])), knpSub2(xy(idx[2]), xy(idx[1]))) <= areaEps {
		return nil, false
	}
	return append(out, [3]int{idx[0], idx[1], idx[2]}), true
}

func knpInTriClosed(p, a, b, c [2]float64) bool {
	const eps = 1e-12
	d1 := knpCross2(knpSub2(b, a), knpSub2(p, a))
	d2 := knpCross2(knpSub2(c, b), knpSub2(p, b))
	d3 := knpCross2(knpSub2(a, c), knpSub2(p, c))
	return d1 >= -eps && d2 >= -eps && d3 >= -eps
}

func knpMinAngle(a, b, c [3]float64) float64 {
	ang := func(o, p, q [3]float64) float64 {
		u, v := knpSub3(p, o), knpSub3(q, o)
		lu := math.Sqrt(u[0]*u[0] + u[1]*u[1] + u[2]*u[2])
		lv := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
		if lu == 0 || lv == 0 {
			return 0
		}
		return math.Acos(max(-1, min(1, (u[0]*v[0]+u[1]*v[1]+u[2]*v[2])/(lu*lv))))
	}
	return min(ang(a, b, c), ang(b, c, a), ang(c, a, b))
}

// knpInLoops is the even-odd test against all outlines, so a loop inside another one is an island.
func knpInLoops(x [2]float64, loops [][][2]float64) bool {
	in := false
	for _, l := range loops {
		for i, p := range l {
			q := l[(i+1)%len(l)]
			if (p[1] > x[1]) != (q[1] > x[1]) {
				if x[0] < p[0]+(x[1]-p[1])*(q[0]-p[0])/(q[1]-p[1]) {
					in = !in
				}
			}
		}
	}
	return in
}

func knpArea(l [][2]float64) float64 {
	var a float64
	for i, p := range l {
		q := l[(i+1)%len(l)]
		a += p[0]*q[1] - q[0]*p[1]
	}
	return a / 2
}

// knpCheckSimple rejects outlines that cross themselves or each other.
func knpCheckSimple(loops [][][2]float64, snap float64) error {
	type seg struct {
		loop, i int
		a, b    [2]float64
	}
	var segs []seg
	for li, l := range loops {
		for i, p := range l {
			q := l[(i+1)%len(l)]
			if knpDist2(p, q) <= snap {
				return fmt.Errorf("knife: outline %d repeats point %d", li+1, i+1)
			}
			segs = append(segs, seg{li, i, p, q})
		}
	}
	for x := range segs {
		for y := x + 1; y < len(segs); y++ {
			s, t := segs[x], segs[y]
			if s.loop == t.loop {
				n := len(loops[s.loop])
				if (s.i+1)%n == t.i || (t.i+1)%n == s.i {
					continue
				}
			}
			if knpSegsIntersect(s.a, s.b, t.a, t.b) || knpSegsTouch(s.a, s.b, t.a, t.b, snap) {
				if s.loop == t.loop {
					return fmt.Errorf("knife: outline %d crosses itself", s.loop+1)
				}
				return fmt.Errorf("knife: outlines %d and %d cross", s.loop+1, t.loop+1)
			}
		}
	}
	return nil
}

// knpSegsIntersect reports a proper crossing of segments ab and cd (touching at an end does not count).
func knpSegsIntersect(a, b, c, d [2]float64) bool {
	d1 := knpCross2(knpSub2(b, a), knpSub2(c, a))
	d2 := knpCross2(knpSub2(b, a), knpSub2(d, a))
	d3 := knpCross2(knpSub2(d, c), knpSub2(a, c))
	d4 := knpCross2(knpSub2(d, c), knpSub2(b, c))
	return ((d1 > 0 && d2 < 0) || (d1 < 0 && d2 > 0)) && ((d3 > 0 && d4 < 0) || (d3 < 0 && d4 > 0))
}

// knpSegsTouch reports an end of one segment within snap of the other.
func knpSegsTouch(a, b, c, d [2]float64, snap float64) bool {
	for _, pr := range [][3][2]float64{{a, c, d}, {b, c, d}, {c, a, b}, {d, a, b}} {
		if _, dist, ok := knpClosestOnSegment(pr[0], pr[1], pr[2]); ok && dist <= snap {
			return true
		}
	}
	return false
}

// knpClosestOnSegment returns the closest point to q on segment ab, its distance, and whether the segment has length.
func knpClosestOnSegment(q, a, b [2]float64) ([2]float64, float64, bool) {
	d := knpSub2(b, a)
	l2 := d[0]*d[0] + d[1]*d[1]
	if l2 == 0 {
		return a, 0, false
	}
	t := max(0, min(1, ((q[0]-a[0])*d[0]+(q[1]-a[1])*d[1])/l2))
	x := [2]float64{a[0] + t*d[0], a[1] + t*d[1]}
	return x, knpDist2(q, x), true
}

func knpSub2(a, b [2]float64) [2]float64 { return [2]float64{a[0] - b[0], a[1] - b[1]} }

func knpCross2(a, b [2]float64) float64 { return a[0]*b[1] - a[1]*b[0] }

func knpDist2(a, b [2]float64) float64 { return math.Hypot(a[0]-b[0], a[1]-b[1]) }

func knpSub3(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func knpCross3(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func knpCount(in []bool) int {
	n := 0
	for _, x := range in {
		if x {
			n++
		}
	}
	return n
}
