package authormeshdecimate

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BeautifyMethod picks which diagonal of a flippable triangle pair BeautifyBuilt prefers.
type BeautifyMethod string

const (
	// BeautifyBeauty flips a pair when the other diagonal gives a larger minimum angle, Blender's Beautify Faces and the Beauty triangulation (Delaunay-style).
	BeautifyBeauty BeautifyMethod = "beauty"
	// BeautifyShortest flips a pair when the other diagonal is shorter, Blender's Shortest Diagonal triangulation and the shortest-edge choice of Rotate Edge.
	BeautifyShortest BeautifyMethod = "shortest"

	// DefaultBeautifyAngleDeg is Blender's default Max Angle for Beautify Faces.
	DefaultBeautifyAngleDeg = 5.0

	beautifyMaxPasses = 10000
	beautifyAngleGain = 1e-6 // radians a flip must raise the minimum angle by
	beautifyLenGain   = 1e-6 // fraction a flip must shorten the diagonal by
	beautifyMinArea   = 1e-9 // smallest new triangle area, as a fraction of the squared longest quad side
)

// BeautifyOptions configures BeautifyBuilt.
type BeautifyOptions struct {
	// AngleDeg is the largest angle in degrees (0..180) between the normals of a pair, before and after the flip, that may flip.
	AngleDeg float64
	// Method picks the preferred diagonal; empty means BeautifyBeauty.
	Method BeautifyMethod
}

// DefaultBeautifyOptions returns Blender's Beautify Faces defaults: the beauty method within 5 degrees.
func DefaultBeautifyOptions() BeautifyOptions {
	return BeautifyOptions{AngleDeg: DefaultBeautifyAngleDeg, Method: BeautifyBeauty}
}

// BeautifyBlocked counts the interior edges of the input whose flip would have improved the pair but a rule forbade.
type BeautifyBlocked struct {
	// Borders are edges between parts, which also separate materials.
	Borders int `json:"borders"`
	// Sharp edges have different vertex normals on their two sides.
	Sharp int `json:"sharp"`
	// UVs are UV seams: the two sides have different UV0 or UV1.
	UVs int `json:"uvs"`
	// VColors are vertex colour seams.
	VColors int `json:"vcols"`
	// Seams are other splits: different skin weights, or any split in a part with morph targets.
	Seams int `json:"seams"`
	// Angle counts pairs bent further than the angle limit, before or after the flip.
	Angle int `json:"angle"`
	// Fold counts flips that would fold, degenerate or duplicate an existing edge.
	Fold int `json:"fold"`
}

// BeautifyReport summarizes a beautify pass.
type BeautifyReport struct {
	Method        BeautifyMethod `json:"method"`
	AngleDeg      float64        `json:"angleDeg"`
	Parts         int            `json:"parts"`
	Vertices      int            `json:"vertices"`
	Triangles     int            `json:"triangles"`
	InteriorEdges int            `json:"interiorEdges"`
	Flipped       int            `json:"flipped"`
	Passes        int            `json:"passes"`
	// MinAngleBeforeDeg and MinAngleAfterDeg are the smallest triangle corner of the whole mesh, which one bottleneck triangle can hold.
	MinAngleBeforeDeg float64 `json:"minAngleBeforeDeg"`
	MinAngleAfterDeg  float64 `json:"minAngleAfterDeg"`
	// MeanMinAngleBeforeDeg and MeanMinAngleAfterDeg average every triangle's smallest corner.
	MeanMinAngleBeforeDeg float64         `json:"meanMinAngleBeforeDeg"`
	MeanMinAngleAfterDeg  float64         `json:"meanMinAngleAfterDeg"`
	Blocked               BeautifyBlocked `json:"blocked"`
}

// ParseBeautifyMethod parses a -method value.
func ParseBeautifyMethod(s string) (BeautifyMethod, error) {
	switch m := BeautifyMethod(s); m {
	case BeautifyBeauty, BeautifyShortest:
		return m, nil
	case "":
		return BeautifyBeauty, nil
	}
	return "", fmt.Errorf("unknown beautify method %q (want beauty or shortest)", s)
}

func (o BeautifyOptions) Validate() (BeautifyOptions, error) {
	if math.IsNaN(o.AngleDeg) || o.AngleDeg < 0 || o.AngleDeg > 180 {
		return o, fmt.Errorf("beautify: angle must be in [0, 180], got %v", o.AngleDeg)
	}
	m, err := ParseBeautifyMethod(string(o.Method))
	if err != nil {
		return o, fmt.Errorf("beautify: %w", err)
	}
	o.Method = m
	return o, nil
}

// BeautifyBuilt flips interior edges of the triangles of every visible drawable of b the way Blender's Beautify Faces does: a pair of nearly coplanar triangles swaps its shared diagonal for the other one when that raises the pair's minimum angle (or, with BeautifyShortest, shortens the diagonal), repeating until no flip helps. Edges between parts or materials, UV, vertex colour and other attribute seams and sharp edges never flip, nor do pairs bent beyond the angle limit or flips that would fold or degenerate a triangle. Only index buffers change: vertices, attributes and the triangle count stay as they are, and a part nothing flipped in is left untouched.
func BeautifyBuilt(b *scenemodel.Built, opts BeautifyOptions) (BeautifyReport, error) {
	if b == nil {
		return BeautifyReport{}, errors.New("beautify: nil built scene")
	}
	opts, err := opts.Validate()
	if err != nil {
		return BeautifyReport{}, err
	}
	rep := BeautifyReport{Method: opts.Method, AngleDeg: opts.AngleDeg, MinAngleBeforeDeg: 180, MinAngleAfterDeg: 180}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		beautifyDrawable(d, opts, &rep)
	}
	if n := float64(rep.Triangles); n > 0 {
		rep.MeanMinAngleBeforeDeg /= n
		rep.MeanMinAngleAfterDeg /= n
	} else {
		rep.MinAngleBeforeDeg, rep.MinAngleAfterDeg = 0, 0
	}
	return rep, nil
}

// bfTri is one triangle of a drawable: its part, its index in that part's triangle list and its corners in the part's vertex buffer.
type bfTri struct {
	part, idx int
	v         [3]uint32
	valid     bool
}

// bfCand is an interior edge that may flip: t0 has the edge a->b at corner k0, t1 runs it backwards from corner k1.
type bfCand struct {
	t0, t1, k0, k1 int
	gain           float64
	order          int
}

func beautifyDrawable(d *scenemodel.Drawable, opts BeautifyOptions, rep *BeautifyReport) {
	meshes := make([]authormeshchair.SeamMesh, len(d.Parts))
	morphs := make([]bool, len(d.Parts))
	var tris []bfTri
	for pi := range d.Parts {
		p := &d.Parts[pi]
		if len(p.Mesh.Positions) == 0 {
			continue
		}
		rep.Parts++
		rep.Vertices += len(p.Mesh.Positions)
		meshes[pi] = authorseamrepair.NewSeamMesh(p.Mesh, p.VertexColors, p.Skin)
		morphs[pi] = len(d.MorphTargets(pi)) > 0
		sm := &meshes[pi]
		for ti, t := range sm.Tris {
			n := uint32(len(sm.Positions))
			tris = append(tris, bfTri{part: pi, idx: ti, v: t, valid: t[0] < n && t[1] < n && t[2] < n})
		}
	}
	if len(tris) == 0 {
		return
	}
	rep.Triangles += len(tris)

	pos := func(t bfTri, k int) [3]float64 { return qfVec(meshes[t.part].Positions[t.v[k]]) }
	// minAngle returns the smallest corner of the drawable and the sum of each triangle's smallest corner, in degrees; degenerate triangles add zero.
	minAngle := func() (lo, sum float64) {
		lo = 180
		for _, t := range tris {
			if t.valid {
				if a, ok := bfMinAngle(pos(t, 0), pos(t, 1), pos(t, 2)); ok {
					lo = min(lo, a*180/math.Pi)
					sum += a * 180 / math.Pi
				}
			}
		}
		return lo, sum
	}
	lo, sum := minAngle()
	rep.MinAngleBeforeDeg = min(rep.MinAngleBeforeDeg, lo)
	rep.MeanMinAngleBeforeDeg += sum

	// Weld corners by quantized position across all parts, so edges match across split vertices and part borders.
	posMap := map[PdecPosKey]int{}
	pid := func(t bfTri, k int) int {
		key := PdecQuantizePos(meshes[t.part].Positions[t.v[k]])
		id, ok := posMap[key]
		if !ok {
			id = len(posMap)
			posMap[key] = id
		}
		return id
	}

	cosLimit := math.Cos(opts.AngleDeg*math.Pi/180) - 1e-12
	touched := make([]bool, len(d.Parts))
	for pass := range beautifyMaxPasses {
		first := pass == 0
		triPos := make([][3]int, len(tris))
		type edgeRef struct{ tri, k int }
		edgeRefs := map[[2]int][]edgeRef{}
		var edgeOrder [][2]int
		for ti, t := range tris {
			if !t.valid {
				continue
			}
			p := [3]int{pid(t, 0), pid(t, 1), pid(t, 2)}
			triPos[ti] = p
			if p[0] == p[1] || p[1] == p[2] || p[2] == p[0] {
				continue
			}
			for k := range 3 {
				key := bfEdgeKey(p[k], p[(k+1)%3])
				if _, ok := edgeRefs[key]; !ok {
					edgeOrder = append(edgeOrder, key)
				}
				edgeRefs[key] = append(edgeRefs[key], edgeRef{ti, k})
			}
		}

		var cands []bfCand
		for order, key := range edgeOrder {
			refs := edgeRefs[key]
			if len(refs) != 2 {
				continue
			}
			r0, r1 := refs[0], refs[1]
			p0, p1 := triPos[r0.tri], triPos[r1.tri]
			// Only consistently wound manifold edges flip: t1 must run the shared edge backwards.
			if p0[r0.k] != p1[(r1.k+1)%3] || p0[(r0.k+1)%3] != p1[r1.k] {
				continue
			}
			c0p, c1p := p0[(r0.k+2)%3], p1[(r1.k+2)%3]
			if c0p == c1p {
				continue
			}
			if first {
				rep.InteriorEdges++
			}
			t0, t1 := tris[r0.tri], tris[r1.tri]
			a, bb, c0 := pos(t0, r0.k), pos(t0, (r0.k+1)%3), pos(t0, (r0.k+2)%3)
			c1 := pos(t1, (r1.k+2)%3)
			gain := bfGain(opts.Method, a, bb, c0, c1)
			if gain <= 0 {
				continue
			}
			block := func(n *int) {
				if first {
					(*n)++
				}
			}
			if t0.part != t1.part {
				block(&rep.Blocked.Borders)
				continue
			}
			sm := &meshes[t0.part]
			a0, b0 := t0.v[r0.k], t0.v[(r0.k+1)%3]
			b1, a1 := t1.v[r1.k], t1.v[(r1.k+1)%3]
			if a0 != a1 || b0 != b1 {
				switch {
				case !qfSameNormals(sm, sm, a0, a1, b0, b1):
					block(&rep.Blocked.Sharp)
					continue
				case !qfSameUVs(sm, sm, a0, a1, b0, b1):
					block(&rep.Blocked.UVs)
					continue
				case !qfSameColors(sm, sm, a0, a1, b0, b1):
					block(&rep.Blocked.VColors)
					continue
				case morphs[t0.part] || !bfSameSkin(sm, a0, a1, b0, b1):
					block(&rep.Blocked.Seams)
					continue
				}
			}
			n0, _ := bfTriNormal(a, bb, c0)
			n1, _ := bfTriNormal(bb, a, c1)
			m0, area0 := bfTriNormal(a, c1, c0)
			m1, area1 := bfTriNormal(c1, bb, c0)
			if authormeshchair.Dot64(n0, n1) < cosLimit || authormeshchair.Dot64(m0, m1) < cosLimit {
				block(&rep.Blocked.Angle)
				continue
			}
			avg := qfUnit([3]float64{n0[0] + n1[0], n0[1] + n1[1], n0[2] + n1[2]})
			side := max(bfDist2(a, c1), bfDist2(c1, bb), bfDist2(bb, c0), bfDist2(c0, a))
			if _, dup := edgeRefs[bfEdgeKey(c0p, c1p)]; dup ||
				area0 <= beautifyMinArea*side || area1 <= beautifyMinArea*side ||
				authormeshchair.Dot64(m0, avg) < cosLimit || authormeshchair.Dot64(m1, avg) < cosLimit ||
				!qfConvex([4]math3d.Vec3{bfVec32(a), bfVec32(c1), bfVec32(bb), bfVec32(c0)}, avg) {
				block(&rep.Blocked.Fold)
				continue
			}
			cands = append(cands, bfCand{t0: r0.tri, t1: r1.tri, k0: r0.k, k1: r1.k, gain: gain, order: order})
		}
		if len(cands) == 0 {
			break
		}
		rep.Passes++

		// Flip best first; a triangle flips at most once per pass, and the next pass re-evaluates its neighbours.
		slices.SortStableFunc(cands, func(x, y bfCand) int {
			if x.gain != y.gain {
				if x.gain > y.gain {
					return -1
				}
				return 1
			}
			return x.order - y.order
		})
		used := make([]bool, len(tris))
		made := map[[2]int]bool{}
		for _, c := range cands {
			if used[c.t0] || used[c.t1] {
				continue
			}
			c0p, c1p := triPos[c.t0][(c.k0+2)%3], triPos[c.t1][(c.k1+2)%3]
			diag := bfEdgeKey(c0p, c1p)
			if made[diag] {
				continue
			}
			made[diag] = true
			used[c.t0], used[c.t1] = true, true
			t0, t1 := &tris[c.t0], &tris[c.t1]
			a0, c0 := t0.v[c.k0], t0.v[(c.k0+2)%3]
			b1, c1 := t1.v[c.k1], t1.v[(c.k1+2)%3]
			t0.v = [3]uint32{a0, c1, c0}
			t1.v = [3]uint32{c1, b1, c0}
			touched[t0.part] = true
			rep.Flipped++
		}
	}
	lo, sum = minAngle()
	rep.MinAngleAfterDeg = min(rep.MinAngleAfterDeg, lo)
	rep.MeanMinAngleAfterDeg += sum

	for pi := range d.Parts {
		if !touched[pi] {
			continue
		}
		idx := make([]uint32, 0, 3*len(meshes[pi].Tris))
		for _, t := range tris {
			if t.part == pi {
				idx = append(idx, t.v[0], t.v[1], t.v[2])
			}
		}
		d.Parts[pi].Mesh.Indices, d.Parts[pi].Mesh.Faces = idx, nil
	}
}

func bfEdgeKey(a, b int) [2]int { return [2]int{min(a, b), max(a, b)} }

// bfGain is how much flipping the diagonal a-b of the pair (a, b, c0), (b, a, c1) to c0-c1 improves it by method; zero or less means no flip.
func bfGain(m BeautifyMethod, a, b, c0, c1 [3]float64) float64 {
	if m == BeautifyShortest {
		old := math.Sqrt(bfDist2(a, b))
		if old == 0 {
			return 0
		}
		g := (old - math.Sqrt(bfDist2(c0, c1))) / old
		if g <= beautifyLenGain {
			return 0
		}
		return g
	}
	o0, ok0 := bfMinAngle(a, b, c0)
	o1, ok1 := bfMinAngle(b, a, c1)
	n0, okn0 := bfMinAngle(a, c1, c0)
	n1, okn1 := bfMinAngle(c1, b, c0)
	if !okn0 || !okn1 {
		return 0
	}
	before := 0.0
	if ok0 && ok1 {
		before = min(o0, o1)
	}
	g := min(n0, n1) - before
	if g <= beautifyAngleGain {
		return 0
	}
	return g
}

// bfMinAngle is the smallest interior angle of triangle abc in radians; ok is false for a degenerate triangle.
func bfMinAngle(a, b, c [3]float64) (float64, bool) {
	ab, bc, ca := qfSub(b, a), qfSub(c, b), qfSub(a, c)
	if authormeshchair.Dot64(ab, ab) == 0 || authormeshchair.Dot64(bc, bc) == 0 || authormeshchair.Dot64(ca, ca) == 0 {
		return 0, false
	}
	n := authormeshchair.Cross64(ab, qfSub(c, a))
	if authormeshchair.Dot64(n, n) == 0 {
		return 0, false
	}
	angle := func(u, v [3]float64) float64 { return qfAngle(u, v) }
	neg := func(u [3]float64) [3]float64 { return [3]float64{-u[0], -u[1], -u[2]} }
	return min(angle(ab, neg(ca)), angle(bc, neg(ab)), angle(ca, neg(bc))), true
}

func bfTriNormal(a, b, c [3]float64) ([3]float64, float64) {
	n := authormeshchair.Cross64(qfSub(b, a), qfSub(c, a))
	l := math.Sqrt(authormeshchair.Dot64(n, n))
	if l == 0 {
		return n, 0
	}
	return [3]float64{n[0] / l, n[1] / l, n[2] / l}, 0.5 * l
}

func bfDist2(a, b [3]float64) float64 {
	d := qfSub(a, b)
	return authormeshchair.Dot64(d, d)
}

func bfVec32(a [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func bfSameSkin(sm *authormeshchair.SeamMesh, a0, a1, b0, b1 uint32) bool {
	if sm.Skin == nil {
		return true
	}
	j, w := sm.Skin.Joints, sm.Skin.Weights
	return j[a0] == j[a1] && j[b0] == j[b1] && w[a0] == w[a1] && w[b0] == w[b1]
}
