package authorsolidify

import (
	"errors"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshselect"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorpartjoin"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// refineFlatDeg is the angle between two faces below which they are one flat face.
	refineFlatDeg = 0.5
	// refineArcDeg is the most two flat-shaded faces of a curve turn at an edge, a cylinder of 12 sides: at a sharper edge, or one no parallel edge continues, they are faces of their own.
	refineArcDeg = 30.5
	// refineSmoothDeg is the most two faces that share their normals at an edge turn there and are still a curve, a cylinder of 8 sides: a hexagon is meant as one.
	refineSmoothDeg = 50
	// refineRidgeDeg is the least two faces turn at an edge for it to be the ridge of a sharp corner.
	refineRidgeDeg = 5
	// refineBevelDeg is the most two faces turn at an edge of a bevel, half of a corner of 150 degrees.
	refineBevelDeg = 76
	// refineNarrow is the share of a face's area below which the one beside it is narrow: the wide one stays flat and the narrow one bends.
	refineNarrow = 0.3
	// refineSpreadDeg is the most the faces that share a normal at a vertex turn from one another.
	refineSpreadDeg = 80
	// refineEndDeg is the most a curve may turn away from an edge at its end; past it the normals do not describe the edge.
	refineEndDeg = 50
	// refineLevels is how many times an edge is split in two at most.
	refineLevels = 3
	// refineTriangles is how many triangles a model may have before its curves get no more.
	refineTriangles = 1_500_000
	// refineClampShare is the share of the widest bevel a component has room for that it gets, so a thin plate keeps flat sides.
	refineClampShare = 0.35
)

// RefineReport counts what RefineBuilt did.
type RefineReport struct {
	// BeveledEdges counts the hard edges it rounded, and SplitEdges the edges it split to round a curve.
	BeveledEdges int `json:"beveledEdges"`
	SplitEdges   int `json:"splitEdges"`
	// Before and After count the triangles of the model.
	Before int `json:"trianglesBefore"`
	After  int `json:"triangles"`
}

// RefineBuilt turns the coarse model b into a detailed one in place: its hard edges get a narrow round, and its curves, whose shape the vertex normals tell, as many sides as keep them within a tolerance. Flat faces, open edges, UVs, colours and skins stay as they are, and parts with morph targets are left alone. A part an edge of which cannot be rounded without tearing it keeps its hard edges.
func RefineBuilt(b *scenemodel.Built) (RefineReport, error) {
	var rep RefineReport
	if b == nil {
		return rep, errors.New("refine: nil built scene")
	}
	var drawables []*scenemodel.Drawable
	lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		drawables = append(drawables, d)
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			for _, v := range d.Parts[pi].Mesh.Positions {
				for i, x := range posOf(wm.TransformPoint(v)) {
					lo[i], hi[i] = min(lo[i], x), max(hi[i], x)
				}
			}
			rep.Before += len(d.Parts[pi].Mesh.Indices) / 3
		}
	}
	rep.After = rep.Before
	extent := max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
	// A round of a few millimetres on furniture and of a centimetre and a half on a building catches the light without changing the shape.
	bevel, tol := min(0.006*extent, 0.015), min(0.0005*extent, 0.004)
	// Drawables of one glTF mesh, such as a cart's wheels, keep sharing it.
	type meshKey struct {
		mesh  *math3d.Vec3
		scale float64
	}
	done := make(map[meshKey][]scenemodel.Part)
	for _, d := range drawables {
		var pis []int
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) > 0 && len(p.Mesh.Indices) >= 3 && len(d.MorphTargets(pi)) == 0 && len(p.LODs) == 0 {
				pis = append(pis, pi)
			}
		}
		if len(pis) == 0 {
			continue
		}
		scale := nodeScale(d.Node.WorldMatrix())
		if scale < 1e-9 {
			continue
		}
		before := partTriangles(d, pis)
		key := meshKey{&d.Parts[pis[0]].Mesh.Positions[0], scale}
		if parts, ok := done[key]; ok && len(parts) == len(pis) {
			for i, pi := range pis {
				d.Parts[pi].Mesh, d.Parts[pi].VertexColors, d.Parts[pi].Skin = parts[i].Mesh, parts[i].VertexColors, parts[i].Skin
			}
		} else {
			j := authorpartjoin.Join(d, pis)
			r := refiner{bevel: bevel / scale, tol: tol / scale, budget: refineTriangles - rep.After}
			r.refine(j)
			rep.BeveledEdges += r.beveled
			rep.SplitEdges += r.split
			if r.beveled > 0 || r.split > 0 || r.shaded {
				j.Write(d)
			}
			parts := make([]scenemodel.Part, len(pis))
			for i, pi := range pis {
				parts[i] = scenemodel.Part{Mesh: d.Parts[pi].Mesh, VertexColors: d.Parts[pi].VertexColors, Skin: d.Parts[pi].Skin}
			}
			done[key] = parts
		}
		rep.After += partTriangles(d, pis) - before
	}
	return rep, nil
}

func partTriangles(d *scenemodel.Drawable, pis []int) int {
	n := 0
	for _, pi := range pis {
		n += len(d.Parts[pi].Mesh.Indices) / 3
	}
	return n
}

// nodeScale is the largest scale wm applies along an axis.
func nodeScale(wm math3d.Mat4) float64 {
	o := wm.TransformPoint(math3d.Vec3{})
	s := 0.0
	for _, a := range []math3d.Vec3{{X: 1}, {Y: 1}, {Z: 1}} {
		s = max(s, math.Sqrt(authormeshchair.Vec3DistSq64(wm.TransformPoint(a), o)))
	}
	return s
}

// refiner refines one drawable's mesh: bevel is the width its hard edges are rounded to and tol how far a curve may stray from the round shape its normals describe, in the mesh's space, and budget is how many triangles it may add.
type refiner struct {
	bevel, tol     float64
	budget         int
	beveled, split int
	// shaded is whether some normals changed.
	shaded bool
	walls  *triGrid
}

// refine refines each connected surface of j's mesh on its own, so that a bevel one of them has no room for leaves the others theirs.
func (r *refiner) refine(j *authorpartjoin.Joined) {
	sm := &j.Mesh
	// The surfaces keep each triangle's part, so the vertices need not.
	parts := j.TriangleParts()
	sm.Parts = nil
	hadTangents := len(sm.Tangents) > 0
	sm.Tangents = nil
	hadNormals := len(sm.Normals) == len(sm.Positions)
	posID := authormeshchair.BuildPositionIDs(sm.Positions)
	comps, n := surfaces(sm, posID)
	byComp := make([][]int, n)
	for ti, c := range comps {
		byComp[c] = append(byComp[c], ti)
	}
	r.walls = newTriGrid(sm)
	out := authormeshchair.SeamMesh{}
	if sm.Skin != nil {
		out.Skin = &scenemodel.PartSkin{}
	}
	var tags []int32
	crowded := make(map[[2]uint32]bool)
	edges, _ := edgesOf(sm.Tris, posID)
	for k, e := range edges {
		if e.n > 2 {
			crowded[k] = true
		}
	}
	for _, tris := range byComp {
		c := component{tags: make([]int32, len(tris)), crowded: crowded}
		c.sm, c.pid = subMesh(sm, tris, posID)
		for i, ti := range tris {
			c.tags[i] = parts[ti]
		}
		r.component(&c, hadNormals)
		tags = append(tags, c.tags...)
		appendMesh(&out, &c.sm)
	}
	j.Mesh, j.Tags = out, tags
	if hadTangents && len(out.Uvs) == len(out.Positions) {
		m, _, _ := out.ToMesh()
		if err := authorcore.GenerateGLTFAwareTangents(&m); err == nil && len(m.Tangents) == len(out.Positions) {
			j.Mesh.Tangents = m.Tangents
		}
	}
	for i := range j.Layouts {
		j.Layouts[i].Normals = true
		if j.Mesh.Tangents == nil {
			j.Layouts[i].Tangents = false
		}
	}
}

// component is a surface whose triangles are joined over edges between two of them, with each triangle's part and each vertex's position ID.
type component struct {
	sm   authormeshchair.SeamMesh
	tags []int32
	pid  []uint32
	// crowded is the edges more than two triangles of the whole mesh share: one this surface ends at runs along another surface, so it stays where it is.
	crowded map[[2]uint32]bool
	// ridge holds the hard edges whose faces turn too little from one another to need a bevel.
	ridge [][2]uint32
}

// refineEdge is an edge between two positions: the triangles on its sides, how many there are, and the corner of each at which it starts.
type refineEdge struct {
	tri    [2]int
	corner [2]int
	n      int
	// turn is the angle in degrees between the faces of a manifold edge, and hard whether they are faces of their own.
	turn float64
	hard bool
}

func edgesOf(tris [][3]uint32, pid []uint32) (map[[2]uint32]*refineEdge, [][2]uint32) {
	edges := make(map[[2]uint32]*refineEdge, len(tris)*3/2)
	keys := make([][2]uint32, 0, len(tris)*3/2)
	for ti, t := range tris {
		for k := range 3 {
			a, b := pid[t[k]], pid[t[(k+1)%3]]
			if a == b {
				continue
			}
			key := authormeshchair.U32EdgeKey(a, b)
			e := edges[key]
			if e == nil {
				e = &refineEdge{}
				edges[key] = e
				keys = append(keys, key)
			}
			if e.n < 2 {
				e.tri[e.n], e.corner[e.n] = ti, k
			}
			e.n++
		}
	}
	return edges, keys
}

// manifold is whether exactly two triangles with the same winding share e.
func (e *refineEdge) manifold(tris [][3]uint32, pid []uint32) bool {
	return e.n == 2 && pid[tris[e.tri[0]][e.corner[0]]] == pid[tris[e.tri[1]][(e.corner[1]+1)%3]]
}

// surfaces numbers the surface of each triangle.
func surfaces(sm *authormeshchair.SeamMesh, pid []uint32) ([]int, int) {
	tris := sm.Tris
	root := newRoots(len(tris))
	edges, keys := edgesOf(tris, pid)
	crowded := make(map[[2]uint32][]int)
	for _, k := range keys {
		if e := edges[k]; e.n == 2 {
			root.join(e.tri[0], e.tri[1])
		} else if e.n > 2 {
			crowded[k] = nil
		}
	}
	if len(crowded) > 0 {
		for ti, t := range tris {
			for k := range 3 {
				key := authormeshchair.U32EdgeKey(pid[t[k]], pid[t[(k+1)%3]])
				if of, ok := crowded[key]; ok {
					crowded[key] = append(of, ti)
				}
			}
		}
		for _, k := range keys {
			if of := crowded[k]; len(of) > 0 {
				joinSolids(root, sm, pid, k, of)
			}
		}
	}
	number := make(map[int]int)
	out := make([]int, len(tris))
	for ti := range tris {
		r := root.find(ti)
		c, ok := number[r]
		if !ok {
			c = len(number)
			number[r] = c
		}
		out[ti] = c
	}
	return out, len(number)
}

// joinSolids joins, among the triangles tris around the edge k more than two share, the two on either side of each solid that meets there, as of two boxes that touch along an edge.
func joinSolids(root roots, sm *authormeshchair.SeamMesh, pid []uint32, k [2]uint32, tris []int) {
	type fin struct {
		tri         int
		inward, out [3]float64
		used        bool
	}
	var ways [2][]fin
	for _, ti := range tris {
		t := sm.Tris[ti]
		for i := range 3 {
			a, b, c := t[i], t[(i+1)%3], t[(i+2)%3]
			if authormeshchair.U32EdgeKey(pid[a], pid[b]) != k {
				continue
			}
			dir, _ := vec3Norm64(vec3Sub64(posOf(sm.Positions[b]), posOf(sm.Positions[a])))
			to := vec3Sub64(posOf(sm.Positions[c]), posOf(sm.Positions[a]))
			in, _ := vec3Norm64(vec3Sub64(to, vec3Scale64(dir, authormeshchair.Dot64(to, dir))))
			n, _ := authormeshchair.TriNormal64(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
			way := 0
			if pid[a] != k[0] {
				way = 1
			}
			ways[way] = append(ways[way], fin{tri: ti, inward: in, out: n})
			break
		}
	}
	for _, f := range ways[0] {
		best, least := -1, 0.0
		for i, g := range ways[1] {
			if g.used {
				continue
			}
			// The angle from f through the solid behind it to g; a face lying on f belongs to the solid in front of it.
			turn := math.Atan2(-authormeshchair.Dot64(g.inward, f.out), authormeshchair.Dot64(g.inward, f.inward))
			if turn < 1e-3 {
				turn += 2 * math.Pi
			}
			if best < 0 || turn < least {
				best, least = i, turn
			}
		}
		if best >= 0 {
			ways[1][best].used = true
			root.join(f.tri, ways[1][best].tri)
		}
	}
}

// roots is a union-find forest.
type roots []int

func newRoots(n int) roots {
	r := make(roots, n)
	for i := range r {
		r[i] = i
	}
	return r
}

func (r roots) find(i int) int {
	for r[i] != i {
		r[i] = r[r[i]]
		i = r[i]
	}
	return i
}

func (r roots) join(a, b int) {
	if a, b = r.find(a), r.find(b); a != b {
		r[max(a, b)] = min(a, b)
	}
}

// subMesh is the triangles tris of sm with only the vertices they use, and those vertices' IDs.
func subMesh(sm *authormeshchair.SeamMesh, tris []int, pid []uint32) (authormeshchair.SeamMesh, []uint32) {
	sub := *sm
	if sm.Skin != nil {
		sub.Skin = &scenemodel.PartSkin{Joints: sm.Skin.Joints, Weights: sm.Skin.Weights}
	}
	sub.Tris = make([][3]uint32, len(tris))
	sub.Faces = meshfaces.Pick(sm.Faces, len(sm.Tris), tris)
	remap := make(map[uint32]uint32, len(tris)*2)
	var keep, ids []uint32
	for i, ti := range tris {
		for k, v := range sm.Tris[ti] {
			nv, ok := remap[v]
			if !ok {
				nv = uint32(len(keep))
				remap[v] = nv
				keep = append(keep, v)
				ids = append(ids, pid[v])
			}
			sub.Tris[i][k] = nv
		}
	}
	sub.RemapVertices(keep)
	return sub, ids
}

func appendMesh(dst, src *authormeshchair.SeamMesh) {
	start := uint32(len(dst.Positions))
	dst.Positions = append(dst.Positions, src.Positions...)
	dst.Normals = append(dst.Normals, src.Normals...)
	dst.Uvs = append(dst.Uvs, src.Uvs...)
	dst.Uv2s = append(dst.Uv2s, src.Uv2s...)
	dst.Colors = append(dst.Colors, src.Colors...)
	dst.LinearColors = append(dst.LinearColors, src.LinearColors...)
	dst.VertexColors = append(dst.VertexColors, src.VertexColors...)
	if src.Skin != nil {
		dst.Skin.Joints = append(dst.Skin.Joints, src.Skin.Joints...)
		dst.Skin.Weights = append(dst.Skin.Weights, src.Skin.Weights...)
	}
	dst.Faces = meshfaces.Append(dst.Faces, len(dst.Tris), src.Faces, len(src.Tris))
	for _, t := range src.Tris {
		dst.Tris = append(dst.Tris, [3]uint32{t[0] + start, t[1] + start, t[2] + start})
	}
}

// component refines one surface: it tells its hard edges from the edges of its curves, bevels the hard ones, shades it by that and splits the curves.
func (r *refiner) component(c *component, hadNormals bool) {
	hard, faces, reshade := c.classify(hadNormals)
	strengths := make([]bevelFaceStrength, len(c.sm.Tris))
	for i := range strengths {
		strengths[i] = faceStrengthStrong
	}
	if len(hard) > 0 && r.bevel > 0 {
		keep := r.flush(c, hard)
		for _, k := range c.ridge {
			keep[k] = true
		}
		if n, s := c.bevel(hard, keep, faces, r.bevel); n > 0 {
			strengths, reshade = s, true
			r.beveled += n
		}
	}
	if reshade {
		r.shaded = true
		c.shade(hard, strengths)
	}
	for range refineLevels {
		n := c.splitCurves(r.tol, r.budget)
		if n == 0 {
			break
		}
		r.split += n
		r.budget -= 2 * n
	}
}

func posOf(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func cosDeg(deg float64) float64 {
	return math.Cos(deg * math.Pi / 180)
}

// classify finds the hard edges, those whose two faces are faces of their own rather than parts of one curve, joins the triangles of each flat face and says whether the vertex normals disagree with that.
func (c *component) classify(hadNormals bool) (hard map[[2]uint32]bool, faces roots, reshade bool) {
	sm := &c.sm
	edges, keys := edgesOf(sm.Tris, c.pid)
	normals := c.faceNormals()
	// Flat faces of several triangles count as one, whose edges tell whether it is a strip of a curve.
	faces = newRoots(len(sm.Tris))
	split := make(map[[2]uint32]bool)
	for _, k := range keys {
		e := edges[k]
		if !e.manifold(sm.Tris, c.pid) {
			continue
		}
		e.turn = math.Acos(min(max(authormeshchair.Dot64(normals[e.tri[0]], normals[e.tri[1]]), -1), 1)) * 180 / math.Pi
		if e.turn < refineFlatDeg {
			faces.join(e.tri[0], e.tri[1])
		} else if !hadNormals || !c.sharesNormals(e) {
			split[k] = true
		}
	}
	type side struct {
		dir  [3]float64
		turn float64
		key  [2]uint32
	}
	sides := make(map[int][]side)
	for _, k := range keys {
		e := edges[k]
		if !split[k] || e.turn > refineArcDeg {
			continue
		}
		t := sm.Tris[e.tri[0]]
		dir, _ := vec3Norm64(vec3Sub64(posOf(sm.Positions[t[(e.corner[0]+1)%3]]), posOf(sm.Positions[t[e.corner[0]]])))
		for _, ti := range e.tri {
			f := faces.find(ti)
			sides[f] = append(sides[f], side{dir, e.turn, k})
		}
	}
	// continues is whether e is one of the parallel edges at which a curve turns by about the same angle.
	continues := func(k [2]uint32) bool {
		e := edges[k]
		var dir [3]float64
		for _, ti := range e.tri {
			of := sides[faces.find(ti)]
			for _, s := range of {
				if s.key == k {
					dir = s.dir
				}
			}
			for _, s := range of {
				if s.key != k && math.Abs(authormeshchair.Dot64(s.dir, dir)) > 0.85 && s.turn > 0.4*e.turn && s.turn < 2.5*e.turn {
					return true
				}
			}
		}
		return false
	}
	hard = make(map[[2]uint32]bool)
	for _, k := range keys {
		e := edges[k]
		switch {
		case e.turn < refineFlatDeg:
		case !split[k]:
			if e.turn > refineSmoothDeg {
				hard[k], reshade = true, true
			}
		case e.turn <= refineArcDeg && continues(k):
			reshade = true
		default:
			hard[k] = true
		}
	}
	if c.ridge = c.ridges(edges, keys, faces, hard); len(c.ridge) > 0 {
		reshade = true
	}
	reshade = reshade || !hadNormals
	if !reshade {
		// The mean normals of a wide flat face and a narrow one beside it bend both.
		sizes := c.faceSizes(faces)
		for _, k := range keys {
			if e := edges[k]; e.turn >= refineFlatDeg && !hard[k] {
				a, b := sizes[e.tri[0]], sizes[e.tri[1]]
				if min(a, b) < refineNarrow*max(a, b) {
					return hard, faces, true
				}
			}
		}
	}
	return hard, faces, reshade
}

// ridges adds to hard the edges that end at a sharp corner of the surface's outline and returns them: the sides of a flat six-sided roof turn little from one another, but its eaves turn like any hexagon.
func (c *component) ridges(edges map[[2]uint32]*refineEdge, keys [][2]uint32, faces roots, hard map[[2]uint32]bool) [][2]uint32 {
	pos := make(map[uint32][3]float64, len(c.pid))
	for v, p := range c.pid {
		pos[p] = posOf(c.sm.Positions[v])
	}
	// The outline of each flat face at each position: where it leads to and whether the surface ends or turns sharply there.
	type corner struct {
		face int
		pid  uint32
	}
	type rim struct {
		key  [2]uint32
		hard bool
	}
	rims := make(map[corner][]rim)
	for _, k := range keys {
		e := edges[k]
		if e.n == 2 && faces.find(e.tri[0]) == faces.find(e.tri[1]) {
			continue
		}
		for _, ti := range e.tri[:min(e.n, 2)] {
			for _, p := range k {
				at := corner{faces.find(ti), p}
				rims[at] = append(rims[at], rim{k, e.n == 1 || hard[k]})
			}
		}
	}
	// beyond is the direction from p along the outline of the face that ends at the edge k there.
	beyond := func(face int, p uint32, k [2]uint32) (dir [3]float64, ok bool) {
		of := rims[corner{face, p}]
		if len(of) != 2 {
			return dir, false
		}
		o := of[0]
		if o.key == k {
			o = of[1]
		}
		dir, _ = vec3Norm64(vec3Sub64(pos[o.key[0]+o.key[1]-p], pos[p]))
		return dir, o.hard
	}
	var found [][2]uint32
	for _, k := range keys {
		e := edges[k]
		if e.n != 2 || e.turn < refineRidgeDeg || hard[k] {
			continue
		}
		for _, p := range k {
			a, okA := beyond(faces.find(e.tri[0]), p, k)
			b, okB := beyond(faces.find(e.tri[1]), p, k)
			if okA && okB && -authormeshchair.Dot64(a, b) < cosDeg(refineSmoothDeg) {
				found = append(found, k)
				break
			}
		}
	}
	for _, k := range found {
		hard[k] = true
	}
	return found
}

// faceSizes is the area of the flat face each triangle is part of.
func (c *component) faceSizes(faces roots) []float64 {
	sizes := make([]float64, len(c.sm.Tris))
	for ti, t := range c.sm.Tris {
		sizes[faces.find(ti)] += authormeshchair.TriArea64(c.sm.Positions[t[0]], c.sm.Positions[t[1]], c.sm.Positions[t[2]])
	}
	for ti := range sizes {
		sizes[ti] = sizes[faces.find(ti)]
	}
	return sizes
}

func (c *component) faceNormals() [][3]float64 {
	normals := make([][3]float64, len(c.sm.Tris))
	for ti, t := range c.sm.Tris {
		normals[ti], _ = authormeshchair.TriNormal64(c.sm.Positions[t[0]], c.sm.Positions[t[1]], c.sm.Positions[t[2]])
	}
	return normals
}

// sharesNormals is whether the two faces at e have the same normals at its ends.
func (c *component) sharesNormals(e *refineEdge) bool {
	t0, t1 := c.sm.Tris[e.tri[0]], c.sm.Tris[e.tri[1]]
	k0, k1 := e.corner[0], e.corner[1]
	same := func(a, b uint32) bool {
		return authormeshchair.Dot64(posOf(c.sm.Normals[a]), posOf(c.sm.Normals[b])) > 0.9995
	}
	return same(t0[k0], t1[(k1+1)%3]) && same(t0[(k0+1)%3], t1[k1])
}

// flush finds the edges of hard that lie in a seam: one of their faces goes on beyond them as a face of another surface, as where two boxes make up one wall, and a round would cut a groove into it.
func (r *refiner) flush(c *component, hard map[[2]uint32]bool) map[[2]uint32]bool {
	out := make(map[[2]uint32]bool)
	edges, _ := edgesOf(c.sm.Tris, c.pid)
	normals := c.faceNormals()
	for k := range hard {
		e := edges[k]
		for i, ti := range e.tri {
			t := c.sm.Tris[ti]
			a, b := posOf(c.sm.Positions[t[e.corner[i]]]), posOf(c.sm.Positions[t[(e.corner[i]+1)%3]])
			beyond, _ := vec3Norm64(authormeshchair.Cross64(vec3Sub64(b, a), normals[ti]))
			on := 0
			for _, f := range []float64{0.2, 0.5, 0.8} {
				p := vec3Add64(vec3Add64(vec3Scale64(a, 1-f), vec3Scale64(b, f)), vec3Scale64(beyond, r.bevel/4))
				if r.walls.has(p, normals[ti], r.bevel/10) {
					on++
				}
			}
			if on >= 2 {
				out[k] = true
			}
		}
	}
	return out
}

// triGrid finds the triangles of a mesh near a point.
type triGrid struct {
	sm      *authormeshchair.SeamMesh
	normals [][3]float64
	lo      [3]float64
	cell    float64
	cells   map[[3]int][]int
}

func newTriGrid(sm *authormeshchair.SeamMesh) *triGrid {
	m := measureBevelMetrics(sm)
	g := &triGrid{sm: sm, lo: m.BoundsMin, cells: make(map[[3]int][]int)}
	size := vec3Sub64(m.BoundsMax, m.BoundsMin)
	g.cell = max(size[0], size[1], size[2], 1e-9) / 24
	c := component{sm: *sm}
	g.normals = c.faceNormals()
	for ti, t := range sm.Tris {
		a, b, d := posOf(sm.Positions[t[0]]), posOf(sm.Positions[t[1]]), posOf(sm.Positions[t[2]])
		var from, to [3]float64
		for i := range 3 {
			from[i], to[i] = min(a[i], b[i], d[i]), max(a[i], b[i], d[i])
		}
		lo, hi := g.at(from), g.at(to)
		for x := lo[0]; x <= hi[0]; x++ {
			for y := lo[1]; y <= hi[1]; y++ {
				for z := lo[2]; z <= hi[2]; z++ {
					g.cells[[3]int{x, y, z}] = append(g.cells[[3]int{x, y, z}], ti)
				}
			}
		}
	}
	return g
}

func (g *triGrid) at(p [3]float64) [3]int {
	var c [3]int
	for i := range 3 {
		c[i] = int(math.Floor((p[i] - g.lo[i]) / g.cell))
	}
	return c
}

// has is whether a triangle facing along n lies within slack of p.
func (g *triGrid) has(p, n [3]float64, slack float64) bool {
	lo, hi := g.at(vec3Sub64(p, [3]float64{slack, slack, slack})), g.at(vec3Add64(p, [3]float64{slack, slack, slack}))
	for x := lo[0]; x <= hi[0]; x++ {
		for y := lo[1]; y <= hi[1]; y++ {
			for z := lo[2]; z <= hi[2]; z++ {
				for _, ti := range g.cells[[3]int{x, y, z}] {
					if authormeshchair.Dot64(g.normals[ti], n) < cosDeg(1) {
						continue
					}
					t := g.sm.Tris[ti]
					inside := true
					// Past the point of a sliver both its long sides are still near.
					a, b, d := posOf(g.sm.Positions[t[0]]), posOf(g.sm.Positions[t[1]]), posOf(g.sm.Positions[t[2]])
					for i := range 3 {
						inside = inside && p[i] > min(a[i], b[i], d[i])-slack && p[i] < max(a[i], b[i], d[i])+slack
					}
					for k := range 3 {
						a, b := posOf(g.sm.Positions[t[k]]), posOf(g.sm.Positions[t[(k+1)%3]])
						in, _ := vec3Norm64(authormeshchair.Cross64(g.normals[ti], vec3Sub64(b, a)))
						inside = inside && authormeshchair.Dot64(vec3Sub64(p, a), in) > -slack && math.Abs(authormeshchair.Dot64(vec3Sub64(p, a), g.normals[ti])) < slack
					}
					if inside {
						return true
					}
				}
			}
		}
	}
	return false
}

// bevel rounds the hard edges but the ones in keep width wide, or narrower where the surface has less room, and returns how many it rounded with the new faces' strengths, or none when the surface would tear. It leaves in hard the edges of the result that are still hard.
func (c *component) bevel(hard, keep map[[2]uint32]bool, faces roots, width float64) (int, []bevelFaceStrength) {
	// The faces of the result know the one they were cut from.
	from := make([]int32, len(c.tags))
	for ti := range from {
		from[ti] = int32(faces.find(ti))
	}
	run := func(width float64) (authormeshchair.SeamMesh, []int32, int, float64, []bevelFaceStrength) {
		sm := c.sm
		sel := &bevelEdgeSel{node: make([]int32, len(c.pid)), edges: make(map[[2]uint32]bool, len(hard)), tags: slices.Clone(from)}
		ids := make(map[uint32]uint32, len(c.pid))
		for i, id := range authormeshchair.BuildPositionIDs(sm.Positions) {
			sel.node[i] = int32(id)
			ids[c.pid[i]] = id
		}
		for e := range hard {
			if keep[e] {
				continue
			}
			sel.edges[authormeshselect.Key(ids[e[0]], ids[e[1]])] = true
		}
		opts := BevelOptions{Width: width, Segments: 1, ClampOverlap: true}
		if err := opts.Normalize(); err != nil {
			return sm, nil, 0, 0, nil
		}
		done := edgeBevelSeamMesh(&sm, opts, sel, nil, bevelMarkCoord(math3d.Mat4Identity()))
		return sm, sel.tags, done.edges, done.clampedWidth, done.strengths
	}
	sm, tags, n, clamped, strengths := run(width / refineClampShare)
	if n == 0 {
		return 0, nil
	}
	if clamped > 0 {
		width = clamped * refineClampShare
	}
	if sm, tags, n, _, strengths = run(width); n == 0 || len(tags) != len(sm.Tris) || len(strengths) != len(sm.Tris) {
		return 0, nil
	}
	both := authormeshchair.BuildPositionIDs(slices.Concat(c.sm.Positions, sm.Positions))
	pid := both[len(c.pid):]
	if !sound(&c.sm, both[:len(c.pid)], &sm, pid) {
		return 0, nil
	}
	edges, keys := edgesOf(sm.Tris, pid)
	was, _ := edgesOf(c.sm.Tris, c.pid)
	at := make(map[uint32]uint32, len(c.pid))
	for i, id := range both[:len(c.pid)] {
		at[c.pid[i]] = id
	}
	// The edges the other surfaces of the mesh share keep their names, in terms of the new positions.
	crowded := make(map[[2]uint32]bool)
	for k, e := range was {
		if e.n != 1 || !c.crowded[k] {
			continue
		}
		moved := authormeshchair.U32EdgeKey(at[k[0]], at[k[1]])
		if edges[moved] == nil {
			return 0, nil
		}
		crowded[moved] = true
	}
	// The hard edges left are those the bevel could not reach, and those too sharp for one round to hide.
	between := func(a, b int32) [2]int32 { return [2]int32{min(a, b), max(a, b)} }
	apart := make(map[[2]int32]bool, len(hard))
	for k := range hard {
		apart[between(from[was[k].tri[0]], from[was[k].tri[1]])] = true
	}
	clear(hard)
	for _, k := range keys {
		e := edges[k]
		if !e.manifold(sm.Tris, pid) {
			continue
		}
		t0, t1 := sm.Tris[e.tri[0]], sm.Tris[e.tri[1]]
		n0, _ := authormeshchair.TriNormal64(sm.Positions[t0[0]], sm.Positions[t0[1]], sm.Positions[t0[2]])
		n1, _ := authormeshchair.TriNormal64(sm.Positions[t1[0]], sm.Positions[t1[1]], sm.Positions[t1[2]])
		d := authormeshchair.Dot64(n0, n1)
		whole := strengths[e.tri[0]] == faceStrengthStrong && strengths[e.tri[1]] == faceStrengthStrong
		if d < cosDeg(refineBevelDeg) || whole && d < cosDeg(refineFlatDeg) && apart[between(tags[e.tri[0]], tags[e.tri[1]])] {
			hard[k] = true
		}
	}
	for ti, f := range tags {
		tags[ti] = c.tags[f]
	}
	c.sm, c.tags, c.pid, c.crowded = sm, tags, pid, crowded
	return n, strengths
}

// sound is whether the beveled surface b has no holes, stray walls or bulges that a, the one it was made from, had not.
func sound(a *authormeshchair.SeamMesh, aID []uint32, b *authormeshchair.SeamMesh, bID []uint32) bool {
	measure := func(sm *authormeshchair.SeamMesh, pid []uint32) (open, crowded int, area float64, lo, hi [3]float64) {
		edges, _ := edgesOf(sm.Tris, pid)
		for _, e := range edges {
			switch {
			case e.n == 1:
				open++
			case e.n > 2:
				crowded++
			}
		}
		for _, t := range sm.Tris {
			area += authormeshchair.TriArea64(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
		}
		m := measureBevelMetrics(sm)
		return open, crowded, area, m.BoundsMin, m.BoundsMax
	}
	open, crowded, area, lo, hi := measure(a, aID)
	open2, crowded2, area2, lo2, hi2 := measure(b, bID)
	slack := 1e-4 * vec3Len64(vec3Sub64(hi, lo))
	for i := range 3 {
		if lo2[i] < lo[i]-slack || hi2[i] > hi[i]+slack {
			return false
		}
	}
	return open2 <= open && crowded2 <= crowded && area2 < 1.02*area && area2 > 0.5*area
}

// shade gives the vertices the mean normals of the faces around them, divided at the hard edges.
func (c *component) shade(hard map[[2]uint32]bool, strengths []bevelFaceStrength) {
	apart := make(map[[2]int]bool, len(hard))
	edges, _ := edgesOf(c.sm.Tris, c.pid)
	faces := newRoots(len(c.sm.Tris))
	normals := c.faceNormals()
	for k, e := range edges {
		if !e.manifold(c.sm.Tris, c.pid) {
			continue
		}
		if hard[k] {
			apart[e.tri] = true
		} else if authormeshchair.Dot64(normals[e.tri[0]], normals[e.tri[1]]) > cosDeg(refineFlatDeg) {
			faces.join(e.tri[0], e.tri[1])
		}
	}
	sizes := c.faceSizes(faces)
	corners := make([][3]uint32, len(c.sm.Tris))
	for ti, t := range c.sm.Tris {
		corners[ti] = [3]uint32{c.pid[t[0]], c.pid[t[1]], c.pid[t[2]]}
	}
	weightNormals(&c.sm, strengths, func(t0, t1 int, _, _ [3]float64) bool {
		return apart[[2]int{min(t0, t1), max(t0, t1)}]
	}, sizes)
	c.pid = make([]uint32, len(c.sm.Positions))
	for ti, t := range c.sm.Tris {
		for k, v := range t {
			c.pid[v] = corners[ti][k]
		}
	}
}

// curveEnd is how far the curve through an edge's end p towards q leaves the middle of the edge because of the way it starts: along the surface with the normals n at p, or, where the two faces at the edge have normals of their own, along the line in which they meet. Both ends of an arc give half its height. When bend is not zero it is the way the line that the edge is part of bends, square to the edge, and the curve stays in their plane.
func curveEnd(p, q [3]float64, n [][3]float64, bend [3]float64) [3]float64 {
	dir, l := vec3Norm64(vec3Sub64(q, p))
	if l < 1e-12 {
		return [3]float64{}
	}
	limit := cosDeg(refineEndDeg)
	if len(n) == 2 && authormeshchair.Dot64(n[0], n[1]) < cosDeg(8) {
		along, m := vec3Norm64(authormeshchair.Cross64(n[0], n[1]))
		if m < 1e-6 {
			return [3]float64{}
		}
		w := authormeshchair.Dot64(along, dir)
		if w < 0 {
			along, w = vec3Scale64(along, -1), -w
		}
		if w < limit {
			return [3]float64{}
		}
		return vec3Scale64(vec3Sub64(along, vec3Scale64(dir, w)), l/4/(1+w))
	}
	mean := n[0]
	if len(n) == 2 {
		mean, _ = vec3Norm64(vec3Add64(n[0], n[1]))
	}
	w := authormeshchair.Dot64(mean, dir)
	across := vec3Sub64(mean, vec3Scale64(dir, w))
	c := vec3Len64(across)
	if c < limit {
		return [3]float64{}
	}
	if lean := authormeshchair.Dot64(bend, mean); math.Abs(lean) > 0.2 {
		// The direction in the plane of the edge and bend that lies in the surface.
		along, _ := vec3Norm64(vec3Add64(dir, vec3Scale64(bend, -w/lean)))
		w := authormeshchair.Dot64(along, dir)
		if w < limit {
			return [3]float64{}
		}
		return vec3Scale64(vec3Sub64(along, vec3Scale64(dir, w)), l/4/(1+w))
	}
	return vec3Scale64(across, -w*l/4/((1+c)*c))
}

// lines finds how the lines that the edges of a mesh are part of bend, such as the rim of a cone, whose normals lean out of the rim's plane.
type lines struct {
	edges map[[2]uint32]*refineEdge
	pos   [][3]float64  // of each position
	at    [][][2]uint32 // the edges at each position
	turn  map[[2]uint32]float64
}

func (c *component) lines(edges map[[2]uint32]*refineEdge, keys [][2]uint32) *lines {
	n := slices.Max(c.pid) + 1
	l := &lines{edges: edges, pos: make([][3]float64, n), at: make([][][2]uint32, n), turn: make(map[[2]uint32]float64, len(keys))}
	for v, p := range c.pid {
		l.pos[p] = posOf(c.sm.Positions[v])
	}
	normals := c.faceNormals()
	for _, k := range keys {
		l.at[k[0]] = append(l.at[k[0]], k)
		l.at[k[1]] = append(l.at[k[1]], k)
		if e := edges[k]; e.n == 2 {
			l.turn[k] = math.Acos(max(-1, min(1, authormeshchair.Dot64(normals[e.tri[0]], normals[e.tri[1]]))))
		} else {
			l.turn[k] = math.Pi
		}
	}
	return l
}

// bend is the direction, square to the edge k, in which the line bends at both ends of the edge, or zero where it goes straight on, ends or bends another way at either end. The line goes on along the edge whose faces meet most like k's.
func (l *lines) bend(k [2]uint32) [3]float64 {
	var bends [2][3]float64
	n := 0
	dir, _ := vec3Norm64(vec3Sub64(l.pos[k[1]], l.pos[k[0]]))
	for i, p := range k {
		best, on := math.Inf(1), [3]float64{}
		for _, o := range l.at[p] {
			if o == k || (l.edges[o].n == 2) != (l.edges[k].n == 2) {
				continue
			}
			far := o[0] + o[1] - p
			// From the far end through the edge, as dir goes at its first end and against it at its last.
			u, _ := vec3Norm64(vec3Sub64(l.pos[p], l.pos[far]))
			w := authormeshchair.Dot64(u, dir)
			if i == 1 {
				w = -w
			}
			if w < cosDeg(refineEndDeg) {
				continue
			}
			if score := math.Abs(l.turn[o]-l.turn[k]) + math.Acos(min(1, w))/4; score < best {
				best, on = score, u
			}
		}
		square, m := vec3Norm64(vec3Sub64(on, vec3Scale64(dir, authormeshchair.Dot64(on, dir))))
		if m > 0.01 {
			bends[n] = square
			n++
		}
	}
	if n == 2 && authormeshchair.Dot64(bends[0], bends[1]) < 0.95 {
		return [3]float64{}
	}
	return bends[0]
}

// splitCurves splits each edge that strays more than tol from the curve its normals describe at the point on the curve halfway along, and returns how many it split: none when that could add more triangles than budget.
func (c *component) splitCurves(tol float64, budget int) int {
	sm := &c.sm
	edges, keys := edgesOf(sm.Tris, c.pid)
	next := slices.Max(c.pid) + 1
	type middle struct {
		pos [3]float64
		pid uint32
	}
	mids := make(map[[2]uint32]middle)
	lines := c.lines(edges, keys)
	for _, k := range keys {
		e := edges[k]
		if e.n != 1 && !e.manifold(sm.Tris, c.pid) || e.n == 1 && c.crowded[k] {
			continue
		}
		t := sm.Tris[e.tri[0]]
		va, vb := t[e.corner[0]], t[(e.corner[0]+1)%3]
		a, b := posOf(sm.Positions[va]), posOf(sm.Positions[vb])
		na, nb := [][3]float64{posOf(sm.Normals[va])}, [][3]float64{posOf(sm.Normals[vb])}
		if e.n == 2 {
			t := sm.Tris[e.tri[1]]
			na = append(na, posOf(sm.Normals[t[(e.corner[1]+1)%3]]))
			nb = append(nb, posOf(sm.Normals[t[e.corner[1]]]))
		}
		// Only as far as both ends agree on is it a curve: where one end alone leaves the edge, as on the last straight face before a bend, it is that end's mean normal that leans.
		var bend [3]float64
		if authormeshchair.Dot64(posOf(sm.Normals[va]), posOf(sm.Normals[vb])) < cosDeg(refineFlatDeg) {
			bend = lines.bend(k)
		}
		offA, offB := curveEnd(a, b, na, bend), curveEnd(b, a, nb, bend)
		lenA, lenB := vec3Len64(offA), vec3Len64(offB)
		if least := min(lenA, lenB); least > 0 && authormeshchair.Dot64(offA, offB) > 0 {
			offA, offB = vec3Scale64(offA, least/lenA), vec3Scale64(offB, least/lenB)
		} else {
			continue
		}
		off := vec3Add64(offA, offB)
		if !(vec3Len64(off) > tol) {
			continue
		}
		// The normals at the ends of a long thin strip, such as a straight rail between two bends, tell of the bends.
		width := 0.0
		for _, ti := range e.tri[:e.n] {
			t := sm.Tris[ti]
			width = max(width, 2*authormeshchair.TriArea64(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])/vec3Len64(vec3Sub64(b, a)))
		}
		if vec3Len64(off) > 1.5*width {
			continue
		}
		mids[k] = middle{vec3Add64(vec3Scale64(vec3Add64(a, b), 0.5), off), next}
		next++
	}
	if len(mids) == 0 || 2*len(mids) > budget {
		return 0
	}
	verts := make(map[[2]uint32]uint32, len(mids)*2)
	split := func(a, b uint32) (uint32, bool) {
		m, ok := mids[authormeshchair.U32EdgeKey(c.pid[a], c.pid[b])]
		if !ok || c.pid[a] == c.pid[b] {
			return 0, false
		}
		key := authormeshchair.U32EdgeKey(a, b)
		if v, ok := verts[key]; ok {
			return v, true
		}
		pa, pb := posOf(sm.Positions[key[0]]), posOf(sm.Positions[key[1]])
		sum := vec3Add64(posOf(sm.Normals[key[0]]), posOf(sm.Normals[key[1]]))
		v := sm.SubdivAppendInterpolatedVertex(m.pos, key[:])
		c.pid = append(c.pid, m.pid)
		// A normal that bends as the curve does, which the mean of the ends' misses where the curve bends both ways.
		e := vec3Sub64(pb, pa)
		bent, l := vec3Norm64(vec3Sub64(sum, vec3Scale64(e, 2*authormeshchair.Dot64(e, sum)/authormeshchair.Dot64(e, e))))
		if n, m := vec3Norm64(vec3Add64(vec3Scale64(sum, 0.5), bent)); l > 1e-9 && m > 1e-9 {
			sm.Normals[v] = math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
		}
		verts[key] = v
		return v, true
	}
	tris := make([][3]uint32, 0, len(sm.Tris)+2*len(mids))
	tags := make([]int32, 0, cap(tris))
	for ti, t := range sm.Tris {
		var m [3]uint32
		var has [3]bool
		n := 0
		for k := range 3 {
			if m[k], has[k] = split(t[k], t[(k+1)%3]); has[k] {
				n++
			}
		}
		add := func(a, b, c uint32) {
			tris = append(tris, [3]uint32{a, b, c})
		}
		switch n {
		case 0:
			add(t[0], t[1], t[2])
		case 1:
			k := slices.Index(has[:], true)
			o := t[(k+2)%3]
			add(t[k], m[k], o)
			add(m[k], t[(k+1)%3], o)
		case 2:
			// The edge from b to c is whole; the corner a between the split ones is cut off, and what is left divided over its shorter diagonal.
			k := (slices.Index(has[:], false) + 2) % 3
			a, b, d := t[k], t[(k+1)%3], t[(k+2)%3]
			ab, da := m[k], m[(k+2)%3]
			add(a, ab, da)
			if authormeshchair.Vec3DistSq64(sm.Positions[ab], sm.Positions[d]) <= authormeshchair.Vec3DistSq64(sm.Positions[da], sm.Positions[b]) {
				add(ab, b, d)
				add(ab, d, da)
			} else {
				add(ab, b, da)
				add(b, d, da)
			}
		case 3:
			add(t[0], m[0], m[2])
			add(m[0], t[1], m[1])
			add(m[2], m[1], t[2])
			add(m[0], m[1], m[2])
		}
		for len(tags) < len(tris) {
			tags = append(tags, c.tags[ti])
		}
	}
	sm.Tris, c.tags = tris, tags
	return len(mids)
}
