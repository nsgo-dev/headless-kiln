package sceneclothedit2

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// HasSharp reports whether any primitive the field's fold visits is sharp, so its mesh may carry split normals along creases that smoothing should keep.
func (f *SculptField) HasSharp() bool {
	for i := range f.Sharp {
		if f.Sharp[i].Live {
			return true
		}
	}
	return false
}

// sharpGate appends to hits the index in f.sharp of every sharp primitive whose own surface (with its reflection) lies within sculptSharpGate voxels of cell (x, y, z)'s centre, and returns it. It reads the whole primitive rather than a brick's keep, so the sparse and the dense extraction gate the same cells. No cell of a held wall is gated: its rim is round, and no wider than a cell or two, where a crease would be laid now on this side and now on that.
func (f *SculptField) SharpGate(x, y, z int, hits []int32) []int32 {
	if len(f.Sharp) == 0 {
		return hits
	}
	h := 0.5 * f.InternalVoxel
	c := [3]float64{f.GridCoord(0, x) + h, f.GridCoord(1, y) + h, f.GridCoord(2, z) + h}
	r := scenesculpt.SculptSharpGate * f.InternalVoxel
	if f.holdsAt(c) {
		return hits
	}
	for si := range f.Sharp {
		sp := &f.Sharp[si]
		if !sp.Live || !sp.Near(c) {
			continue
		}
		if d, _ := f.PrimDistance(int(sp.Prim), c[0], c[1], c[2]); math.Abs(d) > r {
			continue
		}
		if sp.Seam != nil {
			near := false
			for _, j := range sp.Seam {
				if d, _ := f.PrimDistance(int(j), c[0], c[1], c[2]); math.Abs(d) <= r {
					near = true
					break
				}
			}
			if !near {
				continue
			}
		}
		hits = append(hits, int32(si))
	}
	return hits
}

// crestReach is how far outside its cell, in voxels, a vertex may follow the crest of a thin wall, and crestOff how far off the surface it must be inside for that.
const (
	crestReach = .45
	crestOff   = .02
)

// placeCellVertex places the vertex of the sign-changing cell (x, y, z), whose corner values are cval, evaluating the field with evalSDF. An ungated cell takes the mass point of its edge crossings, moved toward the surface by two Newton steps, with the field's gradient as its normal. A gated cell fits the tangent planes at its edge crossings (solveQEF): where they meet at a crease or corner the fit is refined on planes nearer it (refitFeature) and settled onto the surface (settleFeature), and the vertex goes there and is a feature vertex, whose normal splitCreaseNormals replaces; a flat fit, or one that stays more than sculptFeatureTol voxels off the surface, falls back to the ungated placement, with the normal of the face it lies on (faceNormal) rather than a blend of the two beside a crease. Every vertex stays inside the cell, inset by 0.05 voxel, or 0.01 on a crease unless narrow is set (Unfold), so neighbouring vertices never weld, but on the crest of a held wall (crestReach). ok is false for a cell with no crossing.
func (f *SculptField) PlaceCellVertex(evalSDF func(x, y, z float64) float64, cval *[2][2][2]float64, x, y, z int, gated, narrow bool) (pos, nrm math3d.Vec3, feature, ok bool) {
	minB, voxel := f.MinB, f.InternalVoxel
	gradEps := voxel * 0.25
	var sumX, sumY, sumZ float64
	var cross [12][3]float64
	var crossEdge [12]int
	crossings := 0
	for ei, e := range scenesculpt.SculptCubeEdges {
		a, b := e[0], e[1]
		va := cval[a[0]][a[1]][a[2]]
		vb := cval[b[0]][b[1]][b[2]]
		if (va < 0) == (vb < 0) {
			continue
		}
		t := va / (va - vb)
		cx := float64(a[0]) + t*float64(b[0]-a[0])
		cy := float64(a[1]) + t*float64(b[1]-a[1])
		cz := float64(a[2]) + t*float64(b[2]-a[2])
		sumX += cx
		sumY += cy
		sumZ += cz
		cross[crossings] = [3]float64{cx, cy, cz}
		crossEdge[crossings] = ei
		crossings++
	}
	if crossings == 0 {
		return math3d.Vec3{}, math3d.Vec3{}, false, false
	}
	invC := 1.0 / float64(crossings)
	px := minB[0] + (float64(x)+sumX*invC)*voxel
	py := minB[1] + (float64(y)+sumY*invC)*voxel
	pz := minB[2] + (float64(z)+sumZ*invC)*voxel

	// Stay strictly inside the cell so adjacent cell vertices never weld and pinch.
	inset := voxel * 0.05
	loX, hiX := f.GridCoord(0, x)+inset, f.GridCoord(0, x+1)-inset
	loY, hiY := f.GridCoord(1, y)+inset, f.GridCoord(1, y+1)-inset
	loZ, hiZ := f.GridCoord(2, z)+inset, f.GridCoord(2, z+1)-inset

	if f.Draft {
		px = scenesculpt.ClampF64(px, loX, hiX)
		py = scenesculpt.ClampF64(py, loY, hiY)
		pz = scenesculpt.ClampF64(pz, loZ, hiZ)
		gx := (cval[1][0][0] + cval[1][1][0] + cval[1][0][1] + cval[1][1][1]) -
			(cval[0][0][0] + cval[0][1][0] + cval[0][0][1] + cval[0][1][1])
		gy := (cval[0][1][0] + cval[1][1][0] + cval[0][1][1] + cval[1][1][1]) -
			(cval[0][0][0] + cval[1][0][0] + cval[0][0][1] + cval[1][0][1])
		gz := (cval[0][0][1] + cval[1][0][1] + cval[0][1][1] + cval[1][1][1]) -
			(cval[0][0][0] + cval[1][0][0] + cval[0][1][0] + cval[1][1][0])
		nv := math3d.Vec3{X: float32(gx), Y: float32(gy), Z: float32(gz)}
		if nv.LenSq() > 1e-12 {
			nv = nv.Norm()
		} else {
			nv = math3d.Vec3{Y: 1}
		}
		return math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}, nv, false, true
	}

	var faces [][3]float64
	if gated {
		// The tangent plane at each crossing, from the field's gradient there. Its central differences span sculptQEFEps voxels, far less than the Newton step's, so a crossing near a crease takes the normal of its own face rather than a blend of both; they stay within the cell's own edges, where a brick's keep gives the whole field's values.
		qefEps := voxel * scenesculpt.SculptQEFEps
		var ps, ns [12][3]float64
		n := 0
		var mean [3]float64
		for j := range crossings {
			cx, cy, cz := f.refineCrossing(evalSDF, cval, x, y, z, crossEdge[j])
			gx := evalSDF(cx+qefEps, cy, cz) - evalSDF(cx-qefEps, cy, cz)
			gy := evalSDF(cx, cy+qefEps, cz) - evalSDF(cx, cy-qefEps, cz)
			gz := evalSDF(cx, cy, cz+qefEps) - evalSDF(cx, cy, cz-qefEps)
			l := math.Sqrt(gx*gx + gy*gy + gz*gz)
			if l < 1e-300 {
				continue
			}
			ps[n] = [3]float64{cx, cy, cz}
			ns[n] = [3]float64{gx / l, gy / l, gz / l}
			for c := range 3 {
				mean[c] += ns[n][c]
			}
			n++
		}
		// A crease or corner fit must lie inside the cell: one beyond it would be clamped onto the cell's face, off the crease, and fold its triangles, so the fit slides along the crease into the cell or drops to fewer directions and, flat, falls back to the ungated placement. The whole cell counts, since a crease that runs along the wall between two cells would else belong to neither, which chamfers it for as long as it stays there; the vertex then moves the 0.01 voxel into the cell that keeps it from welding with a neighbour's.
		tight := voxel * 0.01
		cell := [2][3]float64{{f.GridCoord(0, x), f.GridCoord(1, y), f.GridCoord(2, z)}, {f.GridCoord(0, x+1), f.GridCoord(1, y+1), f.GridCoord(2, z+1)}}
		box := cell
		for c := range 3 {
			box[0][c], box[1][c] = cell[0][c]+tight, cell[1][c]-tight
		}
		if narrow {
			box = [2][3]float64{{loX, loY, loZ}, {hiX, hiY, hiZ}}
			cell = box
		}
		m := [3]float64{px, py, pz}
		faces = ns[:n]
		if q, rank := scenesculpt.SolveQEF(ps[:n], ns[:n], m, &cell); rank >= 2 {
			q = f.refitFeature(ps[:n], ns[:n], q, m, &cell)
			for c := range 3 {
				q[c] = scenesculpt.ClampF64(q[c], box[0][c], box[1][c])
			}
			// A fit that cannot be settled onto the surface falls back to the ungated placement.
			if q, on := f.settleFeature(q, &box); on {
				nv := math3d.Vec3{Y: 1}
				if l := math.Sqrt(mean[0]*mean[0] + mean[1]*mean[1] + mean[2]*mean[2]); l > 1e-12 {
					nv = math3d.Vec3{X: float32(mean[0] / l), Y: float32(mean[1] / l), Z: float32(mean[2] / l)}
				}
				return math3d.Vec3{X: float32(q[0]), Y: float32(q[1]), Z: float32(q[2])}, nv, true, true
			}
		}
	}

	// Project onto the exact zero isosurface with 2 Newton steps.
	var gx, gy, gz float64
	mx, my, mz := px, py, pz
	project := func(out float64) {
		px, py, pz = mx, my, mz
		for range 2 {
			fv := evalSDF(px, py, pz)
			gx = (evalSDF(px+gradEps, py, pz) - evalSDF(px-gradEps, py, pz)) / (2 * gradEps)
			gy = (evalSDF(px, py+gradEps, pz) - evalSDF(px, py-gradEps, pz)) / (2 * gradEps)
			gz = (evalSDF(px, py, pz+gradEps) - evalSDF(px, py, pz-gradEps)) / (2 * gradEps)
			g2 := gx*gx + gy*gy + gz*gz
			if g2 < 1e-12 {
				break
			}
			step := fv / g2
			px = scenesculpt.ClampF64(px-gx*step, loX-out, hiX+out)
			py = scenesculpt.ClampF64(py-gy*step, loY-out, hiY+out)
			pz = scenesculpt.ClampF64(pz-gz*step, loZ-out, hiZ+out)
		}
	}
	project(0)
	if f.HoldsWalls() {
		// The crest of a held wall runs in and out of the cells whose corners it changes, and a vertex held inside them would cut it off at some and not at others.
		if off := math.Abs(evalSDF(px, py, pz)); off > crestOff*voxel && f.holdsAt([3]float64{px, py, pz}) {
			qx, qy, qz := px, py, pz
			if project(crestReach * voxel); math.Abs(evalSDF(px, py, pz)) > off/2 {
				px, py, pz = qx, qy, qz
			}
		}
	}
	// Final analytical gradient normal at projected point.
	gx = evalSDF(px+gradEps, py, pz) - evalSDF(px-gradEps, py, pz)
	gy = evalSDF(px, py+gradEps, pz) - evalSDF(px, py-gradEps, pz)
	gz = evalSDF(px, py, pz+gradEps) - evalSDF(px, py, pz-gradEps)
	nv := math3d.Vec3{X: float32(gx), Y: float32(gy), Z: float32(gz)}
	if nv.LenSq() > 1e-12 {
		nv = nv.Norm()
	} else {
		nv = math3d.Vec3{Y: 1}
	}
	if len(faces) > 0 {
		nv = faceNormal(faces, nv)
	}
	return math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}, nv, false, true
}

// faceNormal is the normal of a vertex beside a crease, from the unit normals faces of the surface at its cell's edge crossings. The gradient's normal nv spans half a voxel, so near a crease it blends both faces: where it is more than 10 degrees off the face most crossings lie on, the mean normal of that face, the first of two with as many, replaces it.
func faceNormal(faces [][3]float64, nv math3d.Vec3) math3d.Vec3 {
	best, most := [3]float64{}, 0
	for _, a := range faces {
		sum, n := [3]float64{}, 0
		for _, b := range faces {
			if scenecore3.Dot3(a, b) >= 0.94 {
				n++
				for c := range 3 {
					sum[c] += b[c]
				}
			}
		}
		if n > most {
			best, most = sum, n
		}
	}
	l := math.Sqrt(scenecore3.Dot3(best, best))
	if !(l > 0) || scenecore3.Dot3(best, scenesculpt.Vec64(nv)) >= 0.985*l {
		return nv
	}
	return math3d.Vec3{X: float32(best[0] / l), Y: float32(best[1] / l), Z: float32(best[2] / l)}
}

// refitFeature refines the crease or corner fit q of the planes through ps with unit normals ns (solveQEF from m within box) by fitting it again to planes taken nearer q: each crossing's plane moves to the surface point found from halfway between q and the crossing, when the normal there is within 25 degrees of the crossing's own, so it lies on the same face. On a curved face the planes at the cell's edges tilt away from the face at the crease, and the planes nearer it put the fit on the crease rather than up to a fifth of a voxel off it. It evaluates the whole field, so the sparse and the dense extraction agree, and returns q unchanged when the second fit is not a crease or corner.
func (f *SculptField) refitFeature(ps, ns [][3]float64, q, m [3]float64, box *[2][3]float64) [3]float64 {
	eps := f.InternalVoxel * scenesculpt.SculptQEFEps
	var ps2, ns2 [12][3]float64
	for j := range ps {
		s := [3]float64{(q[0] + ps[j][0]) * 0.5, (q[1] + ps[j][1]) * 0.5, (q[2] + ps[j][2]) * 0.5}
		ps2[j], ns2[j] = ps[j], ns[j]
		// Newton along the crossing's own normal keeps the step on its face.
		for range 2 {
			d := f.SDF(s[0], s[1], s[2])
			for c := range 3 {
				s[c] -= d * ns[j][c]
			}
		}
		g := [3]float64{
			f.SDF(s[0]+eps, s[1], s[2]) - f.SDF(s[0]-eps, s[1], s[2]),
			f.SDF(s[0], s[1]+eps, s[2]) - f.SDF(s[0], s[1]-eps, s[2]),
			f.SDF(s[0], s[1], s[2]+eps) - f.SDF(s[0], s[1], s[2]-eps),
		}
		l := math.Sqrt(scenecore3.Dot3(g, g))
		if !(l > 1e-300) {
			continue
		}
		g = [3]float64{g[0] / l, g[1] / l, g[2] / l}
		if scenecore3.Dot3(g, ns[j]) < 0.9 || math.Abs(f.SDF(s[0], s[1], s[2])) > 0.05*f.InternalVoxel {
			continue
		}
		ps2[j], ns2[j] = s, g
	}
	if q2, rank := scenesculpt.SolveQEF(ps2[:len(ps)], ns2[:len(ps)], m, box); rank >= 2 {
		return q2
	}
	return q
}

// settleFeature moves the crease or corner fit q onto the surface by up to two Newton steps along the field's gradient, kept within box, when it lies more than 0.01 voxel off it, and reports whether it ends within sculptFeatureTol voxels of the surface. On a crease or corner of the field it is already on the surface and stays put; where a box's round is narrower than a voxel the planes meet outside the round, and the step takes the vertex onto the round, so the edge comes out as a crease on the bevel rather than a knife edge proud of it.
func (f *SculptField) settleFeature(q [3]float64, box *[2][3]float64) ([3]float64, bool) {
	eps := f.InternalVoxel * 0.25
	d := f.SDF(q[0], q[1], q[2])
	for range 2 {
		if math.Abs(d) <= 0.01*f.InternalVoxel {
			return q, true
		}
		g := [3]float64{
			(f.SDF(q[0]+eps, q[1], q[2]) - f.SDF(q[0]-eps, q[1], q[2])) / (2 * eps),
			(f.SDF(q[0], q[1]+eps, q[2]) - f.SDF(q[0], q[1]-eps, q[2])) / (2 * eps),
			(f.SDF(q[0], q[1], q[2]+eps) - f.SDF(q[0], q[1], q[2]-eps)) / (2 * eps),
		}
		g2 := scenecore3.Dot3(g, g)
		if g2 < 1e-12 {
			break
		}
		for c := range 3 {
			q[c] = scenesculpt.ClampF64(q[c]-g[c]*d/g2, box[0][c], box[1][c])
		}
		d = f.SDF(q[0], q[1], q[2])
	}
	return q, math.Abs(d) <= scenesculpt.SculptFeatureTol*f.InternalVoxel
}

// refineCrossing is where the surface crosses cube edge ei of cell (x, y, z), in sculpt space, found from the linear estimate the corner values cval give by sculptCrossingSteps Illinois (modified regula falsi) steps on evalSDF along the edge. Near a crease the field is not linear along an edge, and the linear estimate would shift the tangent plane through it.
func (f *SculptField) refineCrossing(evalSDF func(x, y, z float64) float64, cval *[2][2][2]float64, x, y, z, ei int) (float64, float64, float64) {
	a, b := scenesculpt.SculptCubeEdges[ei][0], scenesculpt.SculptCubeEdges[ei][1]
	at := func(t float64) (float64, float64, float64) {
		return f.MinB[0] + (float64(x)+float64(a[0])+t*float64(b[0]-a[0]))*f.InternalVoxel,
			f.MinB[1] + (float64(y)+float64(a[1])+t*float64(b[1]-a[1]))*f.InternalVoxel,
			f.MinB[2] + (float64(z)+float64(a[2])+t*float64(b[2]-a[2]))*f.InternalVoxel
	}
	lo, hi := 0.0, 1.0
	flo, fhi := cval[a[0]][a[1]][a[2]], cval[b[0]][b[1]][b[2]]
	t := flo / (flo - fhi)
	side := 0
	for range scenesculpt.SculptCrossingSteps {
		ft := evalSDF(at(t))
		if ft == 0 {
			break
		}
		if (ft < 0) == (flo < 0) {
			lo, flo = t, ft
			if side == -1 {
				fhi *= 0.5
			}
			side = -1
		} else {
			hi, fhi = t, ft
			if side == 1 {
				flo *= 0.5
			}
			side = 1
		}
		t = lo + (hi-lo)*flo/(flo-fhi)
	}
	return at(t)
}

// inverted counts the triangles of a quad that face against the field's gradient at their centroids, split along p0-p2 and along p1-p3: such a triangle is turned inside out, whatever its neighbours do.
func (f *SculptField) inverted(p0, p1, p2, p3 [3]float64) (i02, i13 int) {
	eps := f.InternalVoxel * 0.001
	count := func(a, b, c [3]float64) int {
		cx, cy, cz := (a[0]+b[0]+c[0])/3, (a[1]+b[1]+c[1])/3, (a[2]+b[2]+c[2])/3
		g := [3]float64{
			f.SDF(cx+eps, cy, cz) - f.SDF(cx-eps, cy, cz),
			f.SDF(cx, cy+eps, cz) - f.SDF(cx, cy-eps, cz),
			f.SDF(cx, cy, cz+eps) - f.SDF(cx, cy, cz-eps),
		}
		if scenecore3.Dot3(scenecore3.Cross3(scenecore3.Sub3(b, a), scenecore3.Sub3(c, a)), g) < 0 {
			return 1
		}
		return 0
	}
	return count(p0, p1, p2) + count(p0, p2, p3), count(p0, p1, p3) + count(p1, p2, p3)
}

// Unfold places the feature vertices of quads that turn a triangle inside out along either diagonal again, within the 0.05 voxel inset every other vertex keeps: a crease that only cuts off the corner of a cell can draw its vertex so far into that corner that the triangles on the far side of the cell fold. quads calls back with each quad of the surface, and again places one vertex. It returns how many vertices moved.
func (f *SculptField) Unfold(quads func(func(v0, v1, v2, v3 int32)) error, positions []math3d.Vec3, feature []bool, again func(v int32)) (int, error) {
	moved := map[int32]bool{}
	for {
		var bad []int32
		if err := quads(func(v0, v1, v2, v3 int32) {
			q := [4]int32{v0, v1, v2, v3}
			if !slices.ContainsFunc(q[:], func(v int32) bool { return feature[v] && !moved[v] }) {
				return
			}
			if i02, i13 := f.inverted(scenesculpt.Vec64(positions[v0]), scenesculpt.Vec64(positions[v1]), scenesculpt.Vec64(positions[v2]), scenesculpt.Vec64(positions[v3])); min(i02, i13) == 0 {
				return
			}
			for _, v := range q {
				if feature[v] && !moved[v] {
					bad = append(bad, v)
				}
			}
		}); err != nil {
			return len(moved), err
		}
		if len(bad) == 0 {
			return len(moved), nil
		}
		for _, v := range bad {
			if !moved[v] {
				moved[v] = true
				again(v)
			}
		}
	}
}

// quadDiagonal chooses the diagonal a quad splits along, reporting whether it is v0-v2. A quad without a vertex of a gated cell (gated nil, or none of its four) splits along its shorter diagonal, for better triangles. A quad with one, on or beside a crease, first avoids the diagonal that gives more triangles facing against the field's gradient at their centroids, which would turn the surface inside out; then the diagonal that gives more triangles facing against the quad's own orientation, (v2-v0) x (v3-v1), which would fold it over its neighbours; then it splits along the diagonal whose midpoint lies nearer the surface by the whole field, more than sculptDiagonalTol voxels nearer: across a crease that is the diagonal along it, while the other cuts across the solid or the air. Otherwise it keeps the shorter.
func (f *SculptField) QuadDiagonal(positions []math3d.Vec3, gated []bool, v0, v1, v2, v3 int32) bool {
	d02 := positions[v0].Sub(positions[v2]).LenSq()
	d13 := positions[v1].Sub(positions[v3]).LenSq()
	short := d02 <= d13
	if gated == nil || !(gated[v0] || gated[v1] || gated[v2] || gated[v3]) {
		return short
	}
	p0, p1, p2, p3 := scenesculpt.Vec64(positions[v0]), scenesculpt.Vec64(positions[v1]), scenesculpt.Vec64(positions[v2]), scenesculpt.Vec64(positions[v3])
	i02, i13 := f.inverted(p0, p1, p2, p3)
	switch {
	case i02 < i13:
		return true
	case i13 < i02:
		return false
	}
	// A diagonal whose triangles face against the quad's own orientation folds the surface over its neighbours.
	qn := scenecore3.Cross3(scenecore3.Sub3(p2, p0), scenecore3.Sub3(p3, p1))
	folds := func(a, b, c [3]float64) int {
		if scenecore3.Dot3(scenecore3.Cross3(scenecore3.Sub3(b, a), scenecore3.Sub3(c, a)), qn) <= 0 {
			return 1
		}
		return 0
	}
	f02 := folds(p0, p1, p2) + folds(p0, p2, p3)
	f13 := folds(p0, p1, p3) + folds(p1, p2, p3)
	switch {
	case f02 < f13:
		return true
	case f13 < f02:
		return false
	}
	mid := func(a, b [3]float64) float64 {
		return math.Abs(f.SDF((a[0]+b[0])*0.5, (a[1]+b[1])*0.5, (a[2]+b[2])*0.5))
	}
	s02, s13 := mid(p0, p2), mid(p1, p3)
	tol := scenesculpt.SculptDiagonalTol * f.InternalVoxel
	switch {
	case s02+tol < s13:
		return true
	case s13+tol < s02:
		return false
	}
	return short
}

// startsFold reports whether primitive i is the first solid primitive the field's fold visits, which starts the solid rather than joining it over its k: the first primitive of the file, of the main solid when separate groups come before it, or of a shell.
func (f *SculptField) StartsFold(i int) bool {
	for _, j := range f.order {
		if f.Prims[j].Op != "paint" {
			return int(j) == i
		}
	}
	return false
}

// joinK is the blend radius primitive cp joins the solid d with at (x, y, z): its k, faded to 0 where d is the surface of one of the primitives its sharpWith names. t, how far the nearest of them lies outside d, is 0 where the solid there is theirs (a smooth union lies at most k/4 inside each operand), and the radius is k times smoothstep(t/k), so it is 0 on their surface, k where they are k or more away, and changes continuously between, which keeps the field continuous. A radius below k keeps the field within the interval the bounds give for k.
func (f *SculptField) joinK(cp *scenesculpt.CompiledPrim, d, x, y, z float64) float64 {
	if len(cp.Pairs) == 0 || cp.K == 0 {
		return cp.K
	}
	dn := math.Inf(1)
	for _, j := range cp.Pairs {
		if v, _ := f.PrimDistance(int(j), x, y, z); v < dn {
			dn = v
		}
	}
	u := scenesculpt.ClampF64((dn-d)/cp.K, 0, 1)
	return cp.K * u * u * (3 - 2*u)
}
