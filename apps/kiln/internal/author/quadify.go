package author

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

const (
	// DefaultQuadifyFaceAngleDeg is Blender's default Max Face Angle for Tris to Quads.
	DefaultQuadifyFaceAngleDeg = 40.0
	// DefaultQuadifyShapeAngleDeg is Blender's default Max Shape Angle for Tris to Quads.
	DefaultQuadifyShapeAngleDeg = 40.0

	quadifyUVEps    = 1e-4
	quadifyColorEps = 1e-3
	quadifyNormalEq = 0.9999 // cosine above which two corner normals count as the same smooth normal
)

// QuadifyOptions configures QuadifyBuilt, mirroring the options of Blender's Tris to Quads operator.
type QuadifyOptions struct {
	// FaceAngleDeg is the maximum angle in degrees (0..180) between the normals of two triangles that may join; 180 disables the check.
	FaceAngleDeg float64
	// ShapeAngleDeg is the maximum deviation in degrees (0..180) of every corner of the joined quad from a right angle; 180 disables the check.
	ShapeAngleDeg float64
	// CompareUVs forbids joining across an edge whose UVs (UV0 or UV1) differ between the two triangles.
	CompareUVs bool
	// CompareVColors forbids joining across an edge whose vertex colours differ between the two triangles.
	CompareVColors bool
	// CompareSeams forbids joining across a seam: an edge whose vertices are split in the vertex buffer, or that crosses parts.
	CompareSeams bool
	// CompareSharp forbids joining across a sharp edge: one whose vertex normals differ between the two triangles.
	CompareSharp bool
	// CompareMaterials forbids joining triangles with different materials.
	CompareMaterials bool
}

// DefaultQuadifyOptions returns Blender's operator defaults: 40 degree face and shape limits and no attribute delimits.
func DefaultQuadifyOptions() QuadifyOptions {
	return QuadifyOptions{FaceAngleDeg: DefaultQuadifyFaceAngleDeg, ShapeAngleDeg: DefaultQuadifyShapeAngleDeg}
}

// QuadifyBlocked counts the shared edges between two triangles that could not join, by the first check that rejected them.
type QuadifyBlocked struct {
	Seams      int `json:"seams"`
	Sharp      int `json:"sharp"`
	Materials  int `json:"materials"`
	FaceAngle  int `json:"faceAngle"`
	ShapeAngle int `json:"shapeAngle"`
	Concave    int `json:"concave"`
	UVs        int `json:"uvs"`
	VColors    int `json:"vcols"`
	// Parts counts edges between parts whose vertex layouts (attributes, skin, morph targets, LODs, lightmaps) cannot share one quad.
	Parts int `json:"parts"`
}

// QuadifyReport summarizes a Tris to Quads pass.
type QuadifyReport struct {
	Parts          int            `json:"parts"`
	FaceAngleDeg   float64        `json:"faceAngleDeg"`
	ShapeAngleDeg  float64        `json:"shapeAngleDeg"`
	TrianglesIn    int            `json:"trianglesIn"`
	Quads          int            `json:"quads"`
	TrianglesLeft  int            `json:"trianglesLeft"`
	Faces          int            `json:"faces"`
	CandidateEdges int            `json:"candidateEdges"`
	CrossPartJoins int            `json:"crossPartJoins"`
	Blocked        QuadifyBlocked `json:"blocked"`
}

// QuadLayout gives, for each part QuadifyBuilt changed, how many of its leading triangle pairs are quads. Pair k is triangles 2k and 2k+1: triangle 2k starts with the shared diagonal and 2k+1 runs it backwards, so the quad's corners in order are t[2k][0], t[2k+1][2], t[2k][1], t[2k][2], which fan-triangulates back to the same two triangles.
type QuadLayout map[*scenemodel.Part]int

func (o QuadifyOptions) validate() error {
	if math.IsNaN(o.FaceAngleDeg) || o.FaceAngleDeg < 0 || o.FaceAngleDeg > 180 {
		return fmt.Errorf("quadify: face angle must be in [0, 180], got %v", o.FaceAngleDeg)
	}
	if math.IsNaN(o.ShapeAngleDeg) || o.ShapeAngleDeg < 0 || o.ShapeAngleDeg > 180 {
		return fmt.Errorf("quadify: shape angle must be in [0, 180], got %v", o.ShapeAngleDeg)
	}
	return nil
}

// QuadifyBuilt pairs adjacent triangles of every visible drawable of b into quads the way Blender's Tris to Quads does: every shared edge between two triangles that passes the delimits is scored by quad quality (planarity, right corners, convexity) and edges are joined best first, each triangle at most once. Triangles of different parts of one drawable may join; the second triangle then moves into the first's part, taking its material. Geometry and per-corner attributes are unchanged: paired triangles are reordered to the front of their part as QuadLayout describes, and the rest keep their order after them.
func QuadifyBuilt(b *scenemodel.Built, opts QuadifyOptions) (QuadifyReport, QuadLayout, error) {
	if b == nil {
		return QuadifyReport{}, nil, errors.New("quadify: nil built scene")
	}
	if err := opts.validate(); err != nil {
		return QuadifyReport{}, nil, err
	}
	rep := QuadifyReport{FaceAngleDeg: opts.FaceAngleDeg, ShapeAngleDeg: opts.ShapeAngleDeg}
	layout := QuadLayout{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !uvNodeChainVisible(d.Node) {
			continue
		}
		quadifyDrawable(d, opts, &rep, layout)
	}
	rep.TrianglesLeft = rep.TrianglesIn - 2*rep.Quads
	rep.Faces = rep.Quads + rep.TrianglesLeft
	return rep, layout, nil
}

// qfTri is one triangle of a drawable: its part, its corners in that part's vertex buffer and its unit normal.
type qfTri struct {
	part   int
	v      [3]uint32
	n      [3]float64
	paired bool
}

// qfCand is a shared edge that may join two triangles: t0 = (a0, b0, c0) has the edge a0->b0 at corner k0, t1 runs it backwards from corner k1.
type qfCand struct {
	t0, t1 int
	k0, k1 int
	err    float64
	order  int
}

func quadifyDrawable(d *scenemodel.Drawable, opts QuadifyOptions, rep *QuadifyReport, layout QuadLayout) {
	meshes := make([]seamMesh, len(d.Parts))
	active := make([]bool, len(d.Parts))
	var tris []qfTri
	for pi := range d.Parts {
		p := &d.Parts[pi]
		if len(p.Mesh.Positions) == 0 {
			continue
		}
		active[pi] = true
		rep.Parts++
		meshes[pi] = newSeamMesh(p.Mesh, p.VertexColors, p.Skin)
		sm := &meshes[pi]
		for _, t := range sm.tris {
			if int(t[0]) >= len(sm.positions) || int(t[1]) >= len(sm.positions) || int(t[2]) >= len(sm.positions) {
				continue
			}
			n, _ := triNormal64(sm.positions[t[0]], sm.positions[t[1]], sm.positions[t[2]])
			tris = append(tris, qfTri{part: pi, v: t, n: n})
		}
	}
	if len(tris) == 0 {
		return
	}
	rep.TrianglesIn += len(tris)

	// Weld corners by quantized position across all parts so edges match across split vertices and part boundaries.
	posMap := map[pdecPosKey]int{}
	pid := func(pi int, v uint32) int {
		k := pdecQuantizePos(meshes[pi].positions[v])
		id, ok := posMap[k]
		if !ok {
			id = len(posMap)
			posMap[k] = id
		}
		return id
	}
	triPos := make([][3]int, len(tris))
	for ti, t := range tris {
		triPos[ti] = [3]int{pid(t.part, t.v[0]), pid(t.part, t.v[1]), pid(t.part, t.v[2])}
	}

	type edgeRef struct{ tri, k int }
	edgeRefs := map[[2]int][]edgeRef{}
	var edgeOrder [][2]int
	for ti, p := range triPos {
		if p[0] == p[1] || p[1] == p[2] || p[2] == p[0] {
			continue
		}
		for k := range 3 {
			a, bb := p[k], p[(k+1)%3]
			key := [2]int{min(a, bb), max(a, bb)}
			if _, ok := edgeRefs[key]; !ok {
				edgeOrder = append(edgeOrder, key)
			}
			edgeRefs[key] = append(edgeRefs[key], edgeRef{ti, k})
		}
	}

	cosFace := math.Cos(opts.FaceAngleDeg * math.Pi / 180)
	shapeRad := opts.ShapeAngleDeg * math.Pi / 180
	var cands []qfCand
	for order, key := range edgeOrder {
		refs := edgeRefs[key]
		if len(refs) != 2 {
			continue
		}
		r0, r1 := refs[0], refs[1]
		// Only consistently wound manifold edges join: t1 must run the shared edge backwards.
		if triPos[r0.tri][r0.k] != triPos[r1.tri][(r1.k+1)%3] || triPos[r0.tri][(r0.k+1)%3] != triPos[r1.tri][r1.k] {
			continue
		}
		t0, t1 := &tris[r0.tri], &tris[r1.tri]
		if t0.n == ([3]float64{}) || t1.n == ([3]float64{}) {
			continue
		}
		if triPos[r0.tri][(r0.k+2)%3] == triPos[r1.tri][(r1.k+2)%3] {
			continue
		}
		rep.CandidateEdges++
		m0, m1 := &meshes[t0.part], &meshes[t1.part]
		a0, b0, c0 := t0.v[r0.k], t0.v[(r0.k+1)%3], t0.v[(r0.k+2)%3]
		b1, a1, c1 := t1.v[r1.k], t1.v[(r1.k+1)%3], t1.v[(r1.k+2)%3]
		crossPart := t0.part != t1.part
		quad := [4]math3d.Vec3{m0.positions[a0], m1.positions[c1], m0.positions[b0], m0.positions[c0]}

		switch {
		case opts.CompareSeams && (crossPart || a0 != a1 || b0 != b1):
			rep.Blocked.Seams++
			continue
		case opts.CompareSharp && !qfSameNormals(m0, m1, a0, a1, b0, b1):
			rep.Blocked.Sharp++
			continue
		case opts.CompareMaterials && d.Parts[t0.part].MaterialID != d.Parts[t1.part].MaterialID:
			rep.Blocked.Materials++
			continue
		case opts.FaceAngleDeg < 180 && dot64(t0.n, t1.n) < cosFace:
			rep.Blocked.FaceAngle++
			continue
		case opts.ShapeAngleDeg < 180 && !qfShapeOK(quad, shapeRad):
			rep.Blocked.ShapeAngle++
			continue
		case !qfConvex(quad, [3]float64{t0.n[0] + t1.n[0], t0.n[1] + t1.n[1], t0.n[2] + t1.n[2]}):
			rep.Blocked.Concave++
			continue
		case opts.CompareUVs && !qfSameUVs(m0, m1, a0, a1, b0, b1):
			rep.Blocked.UVs++
			continue
		case opts.CompareVColors && !qfSameColors(m0, m1, a0, a1, b0, b1):
			rep.Blocked.VColors++
			continue
		case crossPart && !qfPartsCompatible(d, t0.part, t1.part, m0, m1):
			rep.Blocked.Parts++
			continue
		}
		tMin, tMax, kMin, kMax := r0.tri, r1.tri, r0.k, r1.k
		if tMin > tMax {
			tMin, tMax, kMin, kMax = tMax, tMin, kMax, kMin
		}
		cands = append(cands, qfCand{t0: tMin, t1: tMax, k0: kMin, k1: kMax, err: qfQuadError(quad), order: order})
	}

	slices.SortStableFunc(cands, func(x, y qfCand) int {
		if x.err != y.err {
			if x.err < y.err {
				return -1
			}
			return 1
		}
		return x.order - y.order
	})

	// Rebuild each part: its quads first, as consecutive triangle pairs, then its unpaired triangles in their old order.
	newTris := make([][][3]uint32, len(d.Parts))
	quads := make([]int, len(d.Parts))
	lost := make([]bool, len(d.Parts))
	for _, c := range cands {
		t0, t1 := &tris[c.t0], &tris[c.t1]
		if t0.paired || t1.paired {
			continue
		}
		t0.paired, t1.paired = true, true
		rep.Quads++
		owner := t0.part
		q0 := [3]uint32{t0.v[c.k0], t0.v[(c.k0+1)%3], t0.v[(c.k0+2)%3]}
		q1 := [3]uint32{t1.v[c.k1], t1.v[(c.k1+1)%3], t1.v[(c.k1+2)%3]}
		if t1.part != owner {
			rep.CrossPartJoins++
			lost[t1.part] = true
			src := &meshes[t1.part]
			for i := range 3 {
				q1[i] = meshes[owner].appendVertexFrom(src, q1[i])
			}
		}
		newTris[owner] = append(newTris[owner], q0, q1)
		quads[owner]++
	}
	for _, t := range tris {
		if !t.paired {
			newTris[t.part] = append(newTris[t.part], t.v)
		}
	}

	parts := make([]scenemodel.Part, 0, len(d.Parts))
	var counts []int
	for pi := range d.Parts {
		if !active[pi] {
			parts = append(parts, d.Parts[pi])
			counts = append(counts, 0)
			continue
		}
		sm := &meshes[pi]
		sm.tris = newTris[pi]
		if lost[pi] {
			if len(sm.tris) == 0 {
				// Every triangle of this part joined a quad in another part.
				continue
			}
			qfCompact(sm)
		}
		p := d.Parts[pi]
		p.Mesh, p.VertexColors, p.Skin = sm.toMesh()
		parts = append(parts, p)
		counts = append(counts, quads[pi])
	}
	d.Parts = parts
	for pi := range d.Parts {
		if counts[pi] > 0 {
			layout[&d.Parts[pi]] = counts[pi]
		}
	}
}

// qfQuadError is Blender's quad_calc_error for the quad loop v: the sum of non-planarity (normals of both diagonal splits), corner deviation from right angles and concavity (area mismatch of the two splits), each in [0, 1]; lower is better.
func qfQuadError(v [4]math3d.Vec3) float64 {
	p := [4][3]float64{}
	for i := range 4 {
		p[i] = [3]float64{float64(v[i].X), float64(v[i].Y), float64(v[i].Z)}
	}
	var e float64

	splitAngle := func(a, b, c, d [3]float64) float64 {
		n1 := qfTriNormal(a, b, c)
		n2 := qfTriNormal(a, c, d)
		return qfAngle(n1, n2)
	}
	e += (splitAngle(p[0], p[1], p[2], p[3]) + splitAngle(p[1], p[2], p[3], p[0])) / (2 * math.Pi)

	var corner float64
	for i := range 4 {
		corner += math.Abs(qfAngle(qfSub(p[i], p[(i+1)%4]), qfSub(p[(i+1)%4], p[(i+2)%4])) - math.Pi/2)
	}
	e += corner / (2 * math.Pi)

	areaA := qfTriArea(p[0], p[1], p[2]) + qfTriArea(p[0], p[2], p[3])
	areaB := qfTriArea(p[1], p[2], p[3]) + qfTriArea(p[3], p[0], p[1])
	if hi := max(areaA, areaB); hi > 0 {
		e += 1 - min(areaA, areaB)/hi
	} else {
		e++
	}
	return e
}

// qfShapeOK reports whether every corner of the quad loop is within shapeRad of a right angle, Blender's Max Shape Angle test.
func qfShapeOK(v [4]math3d.Vec3, shapeRad float64) bool {
	for i := range 4 {
		a := qfVec(v[i])
		b := qfVec(v[(i+1)%4])
		c := qfVec(v[(i+2)%4])
		if math.Abs(qfAngle(qfSub(a, b), qfSub(b, c))-math.Pi/2) > shapeRad {
			return false
		}
	}
	return true
}

// qfConvex reports whether the quad loop turns the same way as normal at every corner, so it is a convex, unfolded quad.
func qfConvex(v [4]math3d.Vec3, normal [3]float64) bool {
	for i := range 4 {
		prev, cur, next := qfVec(v[(i+3)%4]), qfVec(v[i]), qfVec(v[(i+1)%4])
		if dot64(cross64(qfSub(cur, prev), qfSub(next, cur)), normal) <= 1e-12 {
			return false
		}
	}
	return true
}

func qfSameNormals(m0, m1 *seamMesh, a0, a1, b0, b1 uint32) bool {
	if len(m0.normals) == 0 || len(m1.normals) == 0 {
		return len(m0.normals) == len(m1.normals)
	}
	same := func(x, y math3d.Vec3) bool {
		return dot64(qfUnit(qfVec(x)), qfUnit(qfVec(y))) >= quadifyNormalEq
	}
	return same(m0.normals[a0], m1.normals[a1]) && same(m0.normals[b0], m1.normals[b1])
}

func qfSameUVs(m0, m1 *seamMesh, a0, a1, b0, b1 uint32) bool {
	same := func(u0, u1 []math3d.Vec2) bool {
		if len(u0) == 0 || len(u1) == 0 {
			return len(u0) == len(u1)
		}
		near := func(x, y math3d.Vec2) bool {
			return math.Abs(float64(x.X-y.X)) <= quadifyUVEps && math.Abs(float64(x.Y-y.Y)) <= quadifyUVEps
		}
		return near(u0[a0], u1[a1]) && near(u0[b0], u1[b1])
	}
	return same(m0.uvs, m1.uvs) && same(m0.uv2s, m1.uv2s)
}

func qfSameColors(m0, m1 *seamMesh, a0, a1, b0, b1 uint32) bool {
	near4 := func(x, y math3d.Vec4) bool {
		return math.Abs(float64(x.X-y.X)) <= quadifyColorEps && math.Abs(float64(x.Y-y.Y)) <= quadifyColorEps &&
			math.Abs(float64(x.Z-y.Z)) <= quadifyColorEps && math.Abs(float64(x.W-y.W)) <= quadifyColorEps
	}
	same4 := func(c0, c1 []math3d.Vec4) bool {
		if len(c0) == 0 || len(c1) == 0 {
			return len(c0) == len(c1)
		}
		return near4(c0[a0], c1[a1]) && near4(c0[b0], c1[b1])
	}
	if !same4(m0.vertexColors, m1.vertexColors) || !same4(m0.linearColors, m1.linearColors) {
		return false
	}
	if len(m0.colors) == 0 || len(m1.colors) == 0 {
		return len(m0.colors) == len(m1.colors)
	}
	return m0.colors[a0] == m1.colors[a1] && m0.colors[b0] == m1.colors[b1]
}

// qfPartsCompatible reports whether a triangle of part p1 can move into part p0: both carry the same vertex attributes and neither has morph targets, LODs or a lightmap that a moved vertex would break.
func qfPartsCompatible(d *scenemodel.Drawable, p0, p1 int, m0, m1 *seamMesh) bool {
	for _, p := range []int{p0, p1} {
		part := &d.Parts[p]
		if len(part.LODs) > 0 || part.Lightmap != nil || len(d.MorphTargets(p)) > 0 {
			return false
		}
	}
	has := func(m *seamMesh) [8]bool {
		return [8]bool{len(m.normals) > 0, len(m.uvs) > 0, len(m.uv2s) > 0, len(m.colors) > 0, len(m.linearColors) > 0, len(m.tangents) > 0, len(m.vertexColors) > 0, m.skin != nil}
	}
	return has(m0) == has(m1)
}

// appendVertexFrom copies vertex idx of src, with every attribute, to the end of sm and returns its index; both meshes carry the same attributes.
func (sm *seamMesh) appendVertexFrom(src *seamMesh, idx uint32) uint32 {
	out := uint32(len(sm.positions))
	sm.positions = append(sm.positions, src.positions[idx])
	if len(sm.normals) > 0 {
		sm.normals = append(sm.normals, src.normals[idx])
	}
	if len(sm.uvs) > 0 {
		sm.uvs = append(sm.uvs, src.uvs[idx])
	}
	if len(sm.uv2s) > 0 {
		sm.uv2s = append(sm.uv2s, src.uv2s[idx])
	}
	if len(sm.colors) > 0 {
		sm.colors = append(sm.colors, src.colors[idx])
	}
	if len(sm.linearColors) > 0 {
		sm.linearColors = append(sm.linearColors, src.linearColors[idx])
	}
	if len(sm.tangents) > 0 {
		sm.tangents = append(sm.tangents, src.tangents[idx])
	}
	if len(sm.vertexColors) > 0 {
		sm.vertexColors = append(sm.vertexColors, src.vertexColors[idx])
	}
	if sm.skin != nil {
		sm.skin.Joints = append(sm.skin.Joints, src.skin.Joints[idx])
		sm.skin.Weights = append(sm.skin.Weights, src.skin.Weights[idx])
	}
	return out
}

// qfCompact drops the vertices of sm that no triangle uses any more, keeping the order of the rest.
func qfCompact(sm *seamMesh) {
	used := make([]bool, len(sm.positions))
	for _, t := range sm.tris {
		used[t[0]], used[t[1]], used[t[2]] = true, true, true
	}
	remap := make([]uint32, len(sm.positions))
	var keep []uint32
	for v, u := range used {
		if u {
			remap[v] = uint32(len(keep))
			keep = append(keep, uint32(v))
		}
	}
	if len(keep) == len(sm.positions) {
		return
	}
	sm.remapVertices(keep)
	for i, t := range sm.tris {
		sm.tris[i] = [3]uint32{remap[t[0]], remap[t[1]], remap[t[2]]}
	}
}

func qfVec(v math3d.Vec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }

func qfSub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func qfUnit(a [3]float64) [3]float64 {
	l := math.Sqrt(dot64(a, a))
	if l == 0 {
		return a
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func qfTriNormal(a, b, c [3]float64) [3]float64 { return qfUnit(cross64(qfSub(b, a), qfSub(c, a))) }

func qfTriArea(a, b, c [3]float64) float64 {
	n := cross64(qfSub(b, a), qfSub(c, a))
	return 0.5 * math.Sqrt(dot64(n, n))
}

// qfAngle is the angle in radians between a and b, 0 when either is zero.
func qfAngle(a, b [3]float64) float64 {
	a, b = qfUnit(a), qfUnit(b)
	if a == ([3]float64{}) || b == ([3]float64{}) {
		return 0
	}
	return math.Acos(max(-1, min(1, dot64(a, b))))
}
