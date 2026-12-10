package scene

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// Sharp primitives (sharp: true) keep their creases and corners. Surface Nets puts one vertex in every sign-changing cell at the mass point of its edge crossings and pulls it toward the surface, which cuts corners and leaves vertices beside an edge rather than on it, and it gives each vertex one smooth normal. In the cells near a sharp primitive's surface the vertex comes instead from dual contouring: the point that best fits the tangent planes at the cell's edge crossings, which lies on the crease or corner the planes meet at. Those feature vertices then decide how their quads split and get one normal per side of each crease. The cell keeps one vertex and the quads keep their topology, so the mesh stays closed exactly as before, and a sculpt without a sharp primitive extracts byte for byte as it did.
const (
	// sculptSharpGate is how near, in voxels, a cell's centre must be to a sharp primitive's own surface for the primitive to gate the cell.
	sculptSharpGate = 1.5
	// sculptQEFRank is the fraction of the largest eigenvalue below which the tangent-plane fit drops a direction: a flat surface keeps one direction, a crease two and a corner three.
	sculptQEFRank = 0.1
	// sculptQEFEps is the half-width, in voxels, of the central differences that give a crossing's tangent plane.
	sculptQEFEps = 0.02
	// sculptCreaseCos is the cosine of the dihedral angle (30 degrees) beyond which an edge between two feature vertices splits the normals.
	sculptCreaseCos = 0.866
	// sculptDiagonalTol is how much nearer the surface, in voxels, one diagonal's midpoint must be before a quad at a feature vertex splits along it rather than along its shorter diagonal.
	sculptDiagonalTol = 0.01
)

// sculptCubeEdges are a cell's 12 edges as pairs of corner offsets.
var sculptCubeEdges = [12][2][3]int{
	{{0, 0, 0}, {1, 0, 0}}, {{0, 1, 0}, {1, 1, 0}}, {{0, 0, 1}, {1, 0, 1}}, {{0, 1, 1}, {1, 1, 1}},
	{{0, 0, 0}, {0, 1, 0}}, {{1, 0, 0}, {1, 1, 0}}, {{0, 0, 1}, {0, 1, 1}}, {{1, 0, 1}, {1, 1, 1}},
	{{0, 0, 0}, {0, 0, 1}}, {{1, 0, 0}, {1, 0, 1}}, {{0, 1, 0}, {0, 1, 1}}, {{1, 1, 0}, {1, 1, 1}},
}

// sculptSharpPrim is one sharp primitive's gate: its index in SculptField.prims, its box grown by the gate distance, its mirror axis (-1 for none), whose reflection the gate also tests, and whether the field's fold visits it. Every field of a sculpt, the main solid's and each separate shell's, lists the same sharp primitives in the same order, so their extractions' SharpFeatures add up index by index; a primitive the fold does not visit (one in a separate group, seen from the main solid or another shell) gates none of the field's cells.
type sculptSharpPrim struct {
	prim   int32
	lo, hi [3]float64
	mirror int
	live   bool
	// seam lists, for a primitive sharp only through sharpWith, the primitives it names: a cell must lie near one of their surfaces too.
	seam []int32
}

// SculptExtraction reports what dual contouring did during an extraction: FeatureVertices is how many vertices it placed on a crease or corner, counted before the normals split and before any decimation, and SharpFeatures how many of them each sharp primitive's gate held, in file order of the sharp primitives.
type SculptExtraction struct {
	FeatureVertices int
	SharpFeatures   []int
}

// add adds o's counts to e's, index by index.
func (e *SculptExtraction) add(o SculptExtraction) {
	e.FeatureVertices += o.FeatureVertices
	if e.SharpFeatures == nil {
		e.SharpFeatures = make([]int, len(o.SharpFeatures))
	}
	for i, n := range o.SharpFeatures {
		e.SharpFeatures[i] += n
	}
}

// HasSharp reports whether any primitive the field's fold visits is sharp, so its mesh may carry split normals along creases that smoothing should keep.
func (f *SculptField) HasSharp() bool {
	for i := range f.sharp {
		if f.sharp[i].live {
			return true
		}
	}
	return false
}

// compileSharpGates lists the sharp primitives of prims, in file order, with their boxes grown by the gate distance at the grid's voxel, each live when order, the fold's visiting order, holds it.
func compileSharpGates(prims []compiledPrim, order []int32, voxel float64) []sculptSharpPrim {
	var out []sculptSharpPrim
	grow := sculptSharpGate * voxel
	for i := range prims {
		cp := &prims[i]
		if !cp.sharp {
			continue
		}
		lo, hi := primBounds(cp)
		for c := range 3 {
			lo[c] -= grow
			hi[c] += grow
		}
		m := -1
		if cp.mirrorAxis != "" {
			m = axisIdx(cp.mirrorAxis)
		}
		sp := sculptSharpPrim{prim: int32(i), lo: lo, hi: hi, mirror: m, live: slices.Contains(order, int32(i))}
		if cp.seamOnly {
			sp.seam = cp.pairs
		}
		out = append(out, sp)
	}
	return out
}

// near reports whether the point c lies in the grown box, or its reflection does when the primitive mirrors.
func (sp *sculptSharpPrim) near(c [3]float64) bool {
	in := func(p [3]float64) bool {
		return p[0] >= sp.lo[0] && p[0] <= sp.hi[0] && p[1] >= sp.lo[1] && p[1] <= sp.hi[1] && p[2] >= sp.lo[2] && p[2] <= sp.hi[2]
	}
	if in(c) {
		return true
	}
	if sp.mirror < 0 {
		return false
	}
	c[sp.mirror] = -c[sp.mirror]
	return in(c)
}

// sharpGate appends to hits the index in f.sharp of every sharp primitive whose own surface (with its reflection) lies within sculptSharpGate voxels of cell (x, y, z)'s centre, and returns it. It reads the whole primitive rather than a brick's keep, so the sparse and the dense extraction gate the same cells.
func (f *SculptField) sharpGate(x, y, z int, hits []int32) []int32 {
	if len(f.sharp) == 0 {
		return hits
	}
	h := 0.5 * f.voxel
	c := [3]float64{f.gridCoord(0, x) + h, f.gridCoord(1, y) + h, f.gridCoord(2, z) + h}
	r := sculptSharpGate * f.voxel
	for si := range f.sharp {
		sp := &f.sharp[si]
		if !sp.live || !sp.near(c) {
			continue
		}
		if d, _ := f.primDistance(int(sp.prim), c[0], c[1], c[2]); math.Abs(d) > r {
			continue
		}
		if sp.seam != nil {
			near := false
			for _, j := range sp.seam {
				if d, _ := f.primDistance(int(j), c[0], c[1], c[2]); math.Abs(d) <= r {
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

// cellCrosses reports whether a cell's corner values cval have both signs, so the surface crosses the cell.
func cellCrosses(cval *[2][2][2]float64) bool {
	neg, pos := 0, 0
	for dx := range 2 {
		for dy := range 2 {
			for dz := range 2 {
				if cval[dx][dy][dz] < 0 {
					neg++
				} else {
					pos++
				}
			}
		}
	}
	return neg > 0 && pos > 0
}

// placeCellVertex places the vertex of the sign-changing cell (x, y, z), whose corner values are cval, evaluating the field with evalSDF. An ungated cell takes the mass point of its edge crossings, moved toward the surface by two Newton steps, with the field's gradient as its normal. A gated cell fits the tangent planes at its edge crossings (solveQEF): where they meet at a crease or corner the fit is refined on planes nearer it (refitFeature) and settled onto the surface (settleFeature), and the vertex goes there and is a feature vertex, whose normal splitCreaseNormals replaces; a flat fit, or one that stays more than sculptFeatureTol voxels off the surface, falls back to the ungated placement. Every vertex stays inside the cell, inset by 0.05 voxel, so neighbouring vertices never weld. ok is false for a cell with no crossing.
func (f *SculptField) placeCellVertex(evalSDF func(x, y, z float64) float64, cval *[2][2][2]float64, x, y, z int, gated bool) (pos, nrm math3d.Vec3, feature, ok bool) {
	minB, voxel := f.minB, f.voxel
	gradEps := voxel * 0.25
	var sumX, sumY, sumZ float64
	var cross [12][3]float64
	var crossEdge [12]int
	crossings := 0
	for ei, e := range sculptCubeEdges {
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
	loX, hiX := f.gridCoord(0, x)+inset, f.gridCoord(0, x+1)-inset
	loY, hiY := f.gridCoord(1, y)+inset, f.gridCoord(1, y+1)-inset
	loZ, hiZ := f.gridCoord(2, z)+inset, f.gridCoord(2, z+1)-inset

	if f.draft {
		px = clampF64(px, loX, hiX)
		py = clampF64(py, loY, hiY)
		pz = clampF64(pz, loZ, hiZ)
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

	if gated {
		// The tangent plane at each crossing, from the field's gradient there. Its central differences span sculptQEFEps voxels, far less than the Newton step's, so a crossing near a crease takes the normal of its own face rather than a blend of both; they stay within the cell's own edges, where a brick's keep gives the whole field's values.
		qefEps := voxel * sculptQEFEps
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
		// A crease or corner fit must lie inside the inset cell: one beyond it would be clamped onto the cell's face, off the crease, and fold its triangles, so the fit slides along the crease into the cell or drops to fewer directions and, flat, falls back to the ungated placement.
		box := [2][3]float64{{loX, loY, loZ}, {hiX, hiY, hiZ}}
		m := [3]float64{px, py, pz}
		if q, rank := solveQEF(ps[:n], ns[:n], m, &box); rank >= 2 {
			// A fit that cannot be settled onto the surface falls back to the ungated placement.
			if q, on := f.settleFeature(f.refitFeature(ps[:n], ns[:n], q, m, &box), &box); on {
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
		px = clampF64(px-gx*step, loX, hiX)
		py = clampF64(py-gy*step, loY, hiY)
		pz = clampF64(pz-gz*step, loZ, hiZ)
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
	return math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)}, nv, false, true
}

// refitFeature refines the crease or corner fit q of the planes through ps with unit normals ns (solveQEF from m within box) by fitting it again to planes taken nearer q: each crossing's plane moves to the surface point found from halfway between q and the crossing, when the normal there is within 25 degrees of the crossing's own, so it lies on the same face. On a curved face the planes at the cell's edges tilt away from the face at the crease, and the planes nearer it put the fit on the crease rather than up to a fifth of a voxel off it. It evaluates the whole field, so the sparse and the dense extraction agree, and returns q unchanged when the second fit is not a crease or corner.
func (f *SculptField) refitFeature(ps, ns [][3]float64, q, m [3]float64, box *[2][3]float64) [3]float64 {
	eps := f.voxel * sculptQEFEps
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
		l := math.Sqrt(dot3(g, g))
		if !(l > 1e-300) {
			continue
		}
		g = [3]float64{g[0] / l, g[1] / l, g[2] / l}
		if dot3(g, ns[j]) < 0.9 || math.Abs(f.SDF(s[0], s[1], s[2])) > 0.05*f.voxel {
			continue
		}
		ps2[j], ns2[j] = s, g
	}
	if q2, rank := solveQEF(ps2[:len(ps)], ns2[:len(ps)], m, box); rank >= 2 {
		return q2
	}
	return q
}

// sculptFeatureTol is how far, in voxels, a feature vertex may lie from the surface once settled: a fit further off it, such as the sharp corner a box's sub-voxel round cuts off, is a bump the surface does not have.
const sculptFeatureTol = 0.1

// settleFeature moves the crease or corner fit q onto the surface by up to two Newton steps along the field's gradient, kept within box, when it lies more than 0.01 voxel off it, and reports whether it ends within sculptFeatureTol voxels of the surface. On a crease or corner of the field it is already on the surface and stays put; where a box's round is narrower than a voxel the planes meet outside the round, and the step takes the vertex onto the round, so the edge comes out as a crease on the bevel rather than a knife edge proud of it.
func (f *SculptField) settleFeature(q [3]float64, box *[2][3]float64) ([3]float64, bool) {
	eps := f.voxel * 0.25
	d := f.SDF(q[0], q[1], q[2])
	for range 2 {
		if math.Abs(d) <= 0.01*f.voxel {
			return q, true
		}
		g := [3]float64{
			(f.SDF(q[0]+eps, q[1], q[2]) - f.SDF(q[0]-eps, q[1], q[2])) / (2 * eps),
			(f.SDF(q[0], q[1]+eps, q[2]) - f.SDF(q[0], q[1]-eps, q[2])) / (2 * eps),
			(f.SDF(q[0], q[1], q[2]+eps) - f.SDF(q[0], q[1], q[2]-eps)) / (2 * eps),
		}
		g2 := dot3(g, g)
		if g2 < 1e-12 {
			break
		}
		for c := range 3 {
			q[c] = clampF64(q[c]-g[c]*d/g2, box[0][c], box[1][c])
		}
		d = f.SDF(q[0], q[1], q[2])
	}
	return q, math.Abs(d) <= sculptFeatureTol*f.voxel
}

// sculptCrossingSteps is how many Illinois steps refine an edge crossing for the tangent-plane fit.
const sculptCrossingSteps = 4

// refineCrossing is where the surface crosses cube edge ei of cell (x, y, z), in sculpt space, found from the linear estimate the corner values cval give by sculptCrossingSteps Illinois (modified regula falsi) steps on evalSDF along the edge. Near a crease the field is not linear along an edge, and the linear estimate would shift the tangent plane through it.
func (f *SculptField) refineCrossing(evalSDF func(x, y, z float64) float64, cval *[2][2][2]float64, x, y, z, ei int) (float64, float64, float64) {
	a, b := sculptCubeEdges[ei][0], sculptCubeEdges[ei][1]
	at := func(t float64) (float64, float64, float64) {
		return f.minB[0] + (float64(x)+float64(a[0])+t*float64(b[0]-a[0]))*f.voxel,
			f.minB[1] + (float64(y)+float64(a[1])+t*float64(b[1]-a[1]))*f.voxel,
			f.minB[2] + (float64(z)+float64(a[2])+t*float64(b[2]-a[2]))*f.voxel
	}
	lo, hi := 0.0, 1.0
	flo, fhi := cval[a[0]][a[1]][a[2]], cval[b[0]][b[1]][b[2]]
	t := flo / (flo - fhi)
	side := 0
	for range sculptCrossingSteps {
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

// solveQEF is the point nearest m that best fits the planes through ps with unit normals ns in the least-squares sense, and the rank of the fit: the planes' A^T A = sum n n^T is decomposed (jacobiEigen3), the directions whose eigenvalue is below sculptQEFRank of the largest are dropped, and the rest solve A^T A (x - m) = sum n (n . (p - m)). Planes of one direction give rank 1 (m moved onto them), two directions a crease (rank 2, the point of their line nearest m) and three a corner (rank 3).
//
// When box is not nil and the fit lies outside it, a corner drops to the crease of its two strongest directions, and a crease whose point nearest m lies outside the box moves along its line to the nearest point inside, if the line crosses the box: a curved crease can pass the rank test as a corner whose point lies far off, and the mass point m can sit beside a crease that still crosses the cell. A crease that misses the box drops to rank 1.
func solveQEF(ps, ns [][3]float64, m [3]float64, box *[2][3]float64) (x [3]float64, rank int) {
	var ata [3][3]float64
	var atb [3]float64
	for j := range ps {
		n := ns[j]
		d := n[0]*(ps[j][0]-m[0]) + n[1]*(ps[j][1]-m[1]) + n[2]*(ps[j][2]-m[2])
		for r := range 3 {
			for c := range 3 {
				ata[r][c] += n[r] * n[c]
			}
			atb[r] += n[r] * d
		}
	}
	vals, vecs := jacobiEigen3(ata)
	top := max(vals[0], vals[1], vals[2])
	if !(top > 0) {
		return m, 0
	}
	// The kept directions in decreasing eigenvalue order, ties in index order, and the step each adds to m.
	var steps [3][3]float64
	order := [3]int{0, 1, 2}
	for i := 1; i < 3; i++ {
		for j := i; j > 0 && vals[order[j]] > vals[order[j-1]]; j-- {
			order[j], order[j-1] = order[j-1], order[j]
		}
	}
	kept := 0
	for _, k := range order {
		if vals[k] < sculptQEFRank*top {
			break
		}
		// vecs' columns are the eigenvectors.
		c := (vecs[0][k]*atb[0] + vecs[1][k]*atb[1] + vecs[2][k]*atb[2]) / vals[k]
		steps[kept] = [3]float64{c * vecs[0][k], c * vecs[1][k], c * vecs[2][k]}
		kept++
	}
	for rank = kept; rank >= 1; rank-- {
		x = m
		for k := range rank {
			for r := range 3 {
				x[r] += steps[k][r]
			}
		}
		if rank == 1 || box == nil || inBox(box, x) {
			return x, rank
		}
		if rank == 2 {
			// The crease's line runs along the dropped direction, the eigenvector of the smallest eigenvalue.
			k := order[2]
			if y, ok := clipLineToBox(box, x, [3]float64{vecs[0][k], vecs[1][k], vecs[2][k]}); ok {
				return y, 2
			}
		}
	}
	return m, 0
}

// inBox reports whether q lies in the closed box b.
func inBox(b *[2][3]float64, q [3]float64) bool {
	return q[0] >= b[0][0] && q[0] <= b[1][0] && q[1] >= b[0][1] && q[1] <= b[1][1] && q[2] >= b[0][2] && q[2] <= b[1][2]
}

// clipLineToBox is the point of the line x + t d inside the box b with the smallest |t|, and false when the line misses the box.
func clipLineToBox(b *[2][3]float64, x, d [3]float64) ([3]float64, bool) {
	t0, t1 := math.Inf(-1), math.Inf(1)
	for c := range 3 {
		if math.Abs(d[c]) < 1e-12 {
			if x[c] < b[0][c] || x[c] > b[1][c] {
				return x, false
			}
			continue
		}
		a, e := (b[0][c]-x[c])/d[c], (b[1][c]-x[c])/d[c]
		if a > e {
			a, e = e, a
		}
		t0, t1 = max(t0, a), min(t1, e)
	}
	if t0 > t1 {
		return x, false
	}
	t := clampF64(0, t0, t1)
	y := [3]float64{x[0] + t*d[0], x[1] + t*d[1], x[2] + t*d[2]}
	// Rounding can leave the point a hair outside a face the line only grazes.
	for c := range 3 {
		y[c] = clampF64(y[c], b[0][c], b[1][c])
	}
	return y, true
}

// jacobiEigen3 decomposes the symmetric 3x3 matrix a by cyclic Jacobi rotations: 8 sweeps over the pairs (0,1), (0,2), (1,2) in that order, skipping a pair only when its off-diagonal entry is exactly zero, so the same input always takes the same steps. It returns the eigenvalues and the eigenvectors as the columns of vecs.
func jacobiEigen3(a [3][3]float64) (vals [3]float64, vecs [3][3]float64) {
	vecs = [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	for range 8 {
		for _, pq := range [3][2]int{{0, 1}, {0, 2}, {1, 2}} {
			p, q := pq[0], pq[1]
			apq := a[p][q]
			if apq == 0 {
				continue
			}
			theta := (a[q][q] - a[p][p]) / (2 * apq)
			var t float64
			if math.Abs(theta) > 1e150 {
				t = 1 / (2 * theta)
			} else {
				t = 1 / (math.Abs(theta) + math.Sqrt(theta*theta+1))
				if theta < 0 {
					t = -t
				}
			}
			c := 1 / math.Sqrt(t*t+1)
			s := t * c
			a[p][p] -= t * apq
			a[q][q] += t * apq
			a[p][q], a[q][p] = 0, 0
			r := 3 - p - q
			arp, arq := a[r][p], a[r][q]
			a[r][p] = c*arp - s*arq
			a[p][r] = a[r][p]
			a[r][q] = s*arp + c*arq
			a[q][r] = a[r][q]
			for k := range 3 {
				vkp, vkq := vecs[k][p], vecs[k][q]
				vecs[k][p] = c*vkp - s*vkq
				vecs[k][q] = s*vkp + c*vkq
			}
		}
	}
	return [3]float64{a[0][0], a[1][1], a[2][2]}, vecs
}

// appendQuad appends the quad v0 v1 v2 v3 as two triangles, split along the diagonal v0-v2 when along02, else along v1-v3.
func appendQuad(indices []uint32, along02 bool, v0, v1, v2, v3 int32) []uint32 {
	if along02 {
		return append(indices, uint32(v0), uint32(v1), uint32(v2), uint32(v0), uint32(v2), uint32(v3))
	}
	return append(indices, uint32(v0), uint32(v1), uint32(v3), uint32(v1), uint32(v2), uint32(v3))
}

// quadDiagonal chooses the diagonal a quad splits along, reporting whether it is v0-v2. A quad without a vertex of a gated cell (gated nil, or none of its four) splits along its shorter diagonal, for better triangles. A quad with one, on or beside a crease, first avoids the diagonal that gives more triangles facing against the field's gradient at their centroids, which would turn the surface inside out; then the diagonal that gives more triangles facing against the quad's own orientation, (v2-v0) x (v3-v1), which would fold it over its neighbours; then it splits along the diagonal whose midpoint lies nearer the surface by the whole field, more than sculptDiagonalTol voxels nearer: across a crease that is the diagonal along it, while the other cuts across the solid or the air. Otherwise it keeps the shorter.
func (f *SculptField) quadDiagonal(positions []math3d.Vec3, gated []bool, v0, v1, v2, v3 int32) bool {
	d02 := positions[v0].Sub(positions[v2]).LenSq()
	d13 := positions[v1].Sub(positions[v3]).LenSq()
	short := d02 <= d13
	if gated == nil || !(gated[v0] || gated[v1] || gated[v2] || gated[v3]) {
		return short
	}
	p0, p1, p2, p3 := vec64(positions[v0]), vec64(positions[v1]), vec64(positions[v2]), vec64(positions[v3])
	// A triangle facing against the field's gradient at its centroid is turned inside out, whatever its neighbours do.
	eps := f.voxel * 0.001
	inverted := func(a, b, c [3]float64) int {
		cx, cy, cz := (a[0]+b[0]+c[0])/3, (a[1]+b[1]+c[1])/3, (a[2]+b[2]+c[2])/3
		g := [3]float64{
			f.SDF(cx+eps, cy, cz) - f.SDF(cx-eps, cy, cz),
			f.SDF(cx, cy+eps, cz) - f.SDF(cx, cy-eps, cz),
			f.SDF(cx, cy, cz+eps) - f.SDF(cx, cy, cz-eps),
		}
		if dot3(cross3(sub3(b, a), sub3(c, a)), g) < 0 {
			return 1
		}
		return 0
	}
	i02 := inverted(p0, p1, p2) + inverted(p0, p2, p3)
	i13 := inverted(p0, p1, p3) + inverted(p1, p2, p3)
	switch {
	case i02 < i13:
		return true
	case i13 < i02:
		return false
	}
	// A diagonal whose triangles face against the quad's own orientation folds the surface over its neighbours.
	qn := cross3(sub3(p2, p0), sub3(p3, p1))
	folds := func(a, b, c [3]float64) int {
		if dot3(cross3(sub3(b, a), sub3(c, a)), qn) <= 0 {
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
	tol := sculptDiagonalTol * f.voxel
	switch {
	case s02+tol < s13:
		return true
	case s13+tol < s02:
		return false
	}
	return short
}

// splitCreaseNormals gives every feature vertex of m one normal per side of each crease through it. An edge is a crease when both its vertices are feature vertices and the dihedral angle between its two triangles is above 30 degrees. Around each feature vertex its triangles, taken in index order, are flood-filled across the edges that are not creases into wedges: the first wedge keeps the vertex, each later one gets a copy of it appended after the existing vertices in (vertex, first triangle) order, and each takes the area-weighted normal of its triangles. Other vertices keep their normals, and positions do not move, so the mesh welded by position is the one it was.
func splitCreaseNormals(m *render3d.Mesh, feature []bool) {
	nV := len(m.Positions)
	orig := append([]uint32(nil), m.Indices...)
	nT := len(orig) / 3
	// area holds each triangle's normal scaled by twice its area, and unit its unit normal.
	area := make([][3]float64, nT)
	unit := make([][3]float64, nT)
	for t := range nT {
		p0, p1, p2 := m.Positions[orig[3*t]], m.Positions[orig[3*t+1]], m.Positions[orig[3*t+2]]
		ax, ay, az := float64(p1.X)-float64(p0.X), float64(p1.Y)-float64(p0.Y), float64(p1.Z)-float64(p0.Z)
		bx, by, bz := float64(p2.X)-float64(p0.X), float64(p2.Y)-float64(p0.Y), float64(p2.Z)-float64(p0.Z)
		n := [3]float64{ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx}
		area[t] = n
		if l := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2]); l > 0 {
			unit[t] = [3]float64{n[0] / l, n[1] / l, n[2] / l}
		}
	}
	// fans lists, for each feature vertex, its triangles in index order (CSR).
	start := make([]int32, nV+1)
	for _, v := range orig {
		if feature[v] {
			start[v+1]++
		}
	}
	for v := range nV {
		start[v+1] += start[v]
	}
	fans := make([]int32, start[nV])
	fill := append([]int32(nil), start[:nV]...)
	for t := range nT {
		for k := range 3 {
			if v := orig[3*t+k]; feature[v] {
				fans[fill[v]] = int32(t)
				fill[v]++
			}
		}
	}
	has := func(t int32, v uint32) bool {
		return orig[3*t] == v || orig[3*t+1] == v || orig[3*t+2] == v
	}
	var wedge []int32
	var stack []int
	for v := range nV {
		if !feature[v] {
			continue
		}
		fan := fans[start[v]:start[v+1]]
		if len(fan) == 0 {
			continue
		}
		wedge = wedge[:0]
		for range fan {
			wedge = append(wedge, -1)
		}
		nw := int32(0)
		for i := range fan {
			if wedge[i] >= 0 {
				continue
			}
			wedge[i] = nw
			stack = append(stack[:0], i)
			for len(stack) > 0 {
				ti := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				t := fan[ti]
				for k := range 3 {
					a := orig[3*int(t)+k]
					if a == uint32(v) {
						continue
					}
					// The triangle across the edge (v, a).
					for tj := range fan {
						if tj == ti || wedge[tj] >= 0 || !has(fan[tj], a) {
							continue
						}
						if feature[a] {
							u, w := unit[t], unit[fan[tj]]
							if u[0]*w[0]+u[1]*w[1]+u[2]*w[2] < sculptCreaseCos && u != [3]float64{} && w != [3]float64{} {
								continue
							}
						}
						wedge[tj] = nw
						stack = append(stack, tj)
					}
				}
			}
			nw++
		}
		for w := range nw {
			var sum [3]float64
			for i, t := range fan {
				if wedge[i] == w {
					for c := range 3 {
						sum[c] += area[t][c]
					}
				}
			}
			nrm := m.Normals[v]
			if l := math.Sqrt(sum[0]*sum[0] + sum[1]*sum[1] + sum[2]*sum[2]); l > 0 {
				nrm = math3d.Vec3{X: float32(sum[0] / l), Y: float32(sum[1] / l), Z: float32(sum[2] / l)}
			}
			idx := uint32(v)
			if w > 0 {
				idx = uint32(len(m.Positions))
				m.Positions = append(m.Positions, m.Positions[v])
				m.Normals = append(m.Normals, nrm)
				for i, t := range fan {
					if wedge[i] != w {
						continue
					}
					for k := range 3 {
						if orig[3*int(t)+k] == uint32(v) {
							m.Indices[3*int(t)+k] = idx
						}
					}
				}
				continue
			}
			m.Normals[v] = nrm
		}
	}
}

// SculptSharpDiagnostics is the sculpt-sharp-unused info, on its sharp line, about every sharp primitive no copy of which gated a cell that came out as a feature vertex in the extraction ext: sharp then changes nothing, because the surface near it has no crease or corner the grid can resolve, most often because the primitive joins the solid with a k above 0.
func SculptSharpDiagnostics(file string, data []byte, f *SculptField, ext SculptExtraction) []diag.Diagnostic {
	var out []diag.Diagnostic
	if len(ext.SharpFeatures) != len(f.sharp) {
		return nil
	}
	// The copies of a repeated primitive lie next to each other in f.sharp and share the authored key, so each authored primitive is reported once, when none of its copies placed a feature vertex.
	for i := 0; i < len(f.sharp); {
		end, total := i, 0
		for end < len(f.sharp) && f.srcs[f.sharp[end].prim] == f.srcs[f.sharp[i].prim] {
			total += ext.SharpFeatures[end]
			end++
		}
		pi := int(f.sharp[i].prim)
		i = end
		if total > 0 {
			continue
		}
		cp := &f.prims[pi]
		// A primitive in a separate group is sampled on its shell's grid, at that grid's voxel, and joins the shell's solid rather than the main one.
		sf, setRes := f.gridOf(pi)
		field := f.paths[pi] + ".sharp"
		why := "its surface meets no other at an angle and has no edge of its own the grid resolves at this resolution, or a later primitive or group with k above 0 rounds it"
		fix := "raise " + setRes + ", or drop sharp where the shape is meant to be smooth"
		if cp.seamOnly {
			field = f.paths[pi] + ".sharpWith"
			why = "its seam with the primitives sharpWith names meets at no angle the grid resolves at this resolution, they do not touch it, or a later primitive or group with k above 0 rounds it"
			fix = "raise " + setRes + ", or check that the primitives sharpWith names meet this one"
		}
		line, col := sculptFindField(data, field)
		switch {
		case cp.seamOnly:
		case !sf.startsFold(pi) && cp.k > 0:
			// sharp does not change k: a primitive that blends into the solid rounds the crease it makes there.
			why = fmt.Sprintf("it joins the solid with k %.3g m (its own k, or the document's smoothness when it sets none), which rounds the crease where it meets it", cp.k)
			fix = "set k: 0 on this primitive for a crisp join, or raise " + setRes
		case cp.shape == "box" && cp.round > 2*sf.voxel:
			why = fmt.Sprintf("its round of %.3g m is %.1f voxels wide, so its edges are rounded rather than creased", cp.round, cp.round/sf.voxel)
			fix = fmt.Sprintf("set round below about 2 voxels (%.3g m) for a crisp edge, or raise %s", 2*sf.voxel, setRes)
		}
		out = append(out, diag.Diagnostic{
			Severity: diag.Info,
			Code:     diag.CodeSculptSharpUnused,
			Stage:    diag.StageBuild,
			File:     file,
			Line:     line,
			Column:   col,
			Field:    field,
			Message:  fmt.Sprintf("%s (%s %s) is sharp, but no vertex near it came out on a crease or corner: %s", f.tag(f.paths[pi]), cp.op, cp.shape, why),
			Fix:      fix,
		})
	}
	return out
}

// startsFold reports whether primitive i is the first solid primitive the field's fold visits, which starts the solid rather than joining it over its k: the first primitive of the file, of the main solid when separate groups come before it, or of a shell.
func (f *SculptField) startsFold(i int) bool {
	for _, j := range f.order {
		if f.prims[j].op != "paint" {
			return int(j) == i
		}
	}
	return false
}

// vec64 widens a float32 vector to float64.
func vec64(v math3d.Vec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }

// sharpPairs resolves the sharpWith of the primitive written at primitives[src], in group (-1 for none), into the primitives compiled before it, prims with their authored indices srcs: every copy of each primitive it names. It refuses a name that is unknown, the primitive itself, a paint, or one that does not fold before it in the same fold: both outside groups, or both in one group, and written before it, since a primitive joins only the solid the primitives before it built.
func sharpPairs(doc *SculptDoc, prims []compiledPrim, srcs []int, src int, group int32) ([]int32, error) {
	names := doc.Primitives[src].SharpWith
	if len(names) == 0 {
		return nil, nil
	}
	var pairs []int32
	for k, name := range names {
		field := subPath(loaderr.Path("primitives", src), "sharpWith", k)
		name = strings.TrimSpace(name)
		other := -1
		for i := range doc.Primitives {
			if doc.Primitives[i].Name == name && name != "" {
				other = i
				break
			}
		}
		switch {
		case other < 0:
			return nil, sculptFieldErrFix(field, "name a primitive by its name key", "no primitive is named %q", name)
		case other == src:
			return nil, sculptFieldErr(field, "a primitive cannot join itself with a seam")
		case other > src:
			return nil, sculptFieldErrFix(field, "set sharpWith on the later primitive, naming this one", "%q is written after this primitive, so this primitive's join does not meet it", name)
		}
		for j := range prims {
			if srcs[j] != other {
				continue
			}
			switch q := &prims[j]; {
			case q.op == "paint":
				return nil, sculptFieldErrFix(field, "name a primitive that shapes the surface", "%q is a paint, which never joins the surface", name)
			case q.group != group:
				return nil, sculptFieldErrFix(field, "name a primitive of the same blend group, or put both outside groups; a group's own k sets how it joins the sculpt", "%q folds in another blend group than this primitive, so they never join directly", name)
			}
			pairs = append(pairs, int32(j))
		}
	}
	return pairs, nil
}

// joinK is the blend radius primitive cp joins the solid d with at (x, y, z): its k, faded to 0 where d is the surface of one of the primitives its sharpWith names. t, how far the nearest of them lies outside d, is 0 where the solid there is theirs (a smooth union lies at most k/4 inside each operand), and the radius is k times smoothstep(t/k), so it is 0 on their surface, k where they are k or more away, and changes continuously between, which keeps the field continuous. A radius below k keeps the field within the interval the bounds give for k.
func (f *SculptField) joinK(cp *compiledPrim, d, x, y, z float64) float64 {
	if len(cp.pairs) == 0 || cp.k == 0 {
		return cp.k
	}
	dn := math.Inf(1)
	for _, j := range cp.pairs {
		if v, _ := f.primDistance(int(j), x, y, z); v < dn {
			dn = v
		}
	}
	u := clampF64((dn-d)/cp.k, 0, 1)
	return cp.k * u * u * (3 - 2*u)
}
