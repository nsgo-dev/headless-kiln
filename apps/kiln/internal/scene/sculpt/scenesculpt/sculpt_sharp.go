package scenesculpt

import (
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// Sharp primitives (sharp: true) keep their creases and corners. Surface Nets puts one vertex in every sign-changing cell at the mass point of its edge crossings and pulls it toward the surface, which cuts corners and leaves vertices beside an edge rather than on it, and it gives each vertex one smooth normal. In the cells near a sharp primitive's surface the vertex comes instead from dual contouring: the point that best fits the tangent planes at the cell's edge crossings, which lies on the crease or corner the planes meet at. Those feature vertices then decide how their quads split and get one normal per side of each crease. The cell keeps one vertex and the quads keep their topology, so the mesh stays closed exactly as before, and a sculpt without a sharp primitive extracts byte for byte as it did.
const (
	// sculptSharpGate is how near, in voxels, a cell's centre must be to a sharp primitive's own surface for the primitive to gate the cell.
	SculptSharpGate = 1.5
	// sculptQEFRank is the fraction of the largest eigenvalue below which the tangent-plane fit drops a direction: a flat surface keeps one direction, a crease two and a corner three.
	sculptQEFRank = 0.1
	// sculptQEFEps is the half-width, in voxels, of the central differences that give a crossing's tangent plane.
	SculptQEFEps = 0.02
	// sculptCreaseCos is the cosine of the dihedral angle (30 degrees) beyond which an edge between two feature vertices splits the normals.
	sculptCreaseCos = 0.866
	// sculptDiagonalTol is how much nearer the surface, in voxels, one diagonal's midpoint must be before a quad at a feature vertex splits along it rather than along its shorter diagonal.
	SculptDiagonalTol = 0.01
)

// sculptCubeEdges are a cell's 12 edges as pairs of corner offsets.
var SculptCubeEdges = [12][2][3]int{
	{{0, 0, 0}, {1, 0, 0}}, {{0, 1, 0}, {1, 1, 0}}, {{0, 0, 1}, {1, 0, 1}}, {{0, 1, 1}, {1, 1, 1}},
	{{0, 0, 0}, {0, 1, 0}}, {{1, 0, 0}, {1, 1, 0}}, {{0, 0, 1}, {0, 1, 1}}, {{1, 0, 1}, {1, 1, 1}},
	{{0, 0, 0}, {0, 0, 1}}, {{1, 0, 0}, {1, 0, 1}}, {{0, 1, 0}, {0, 1, 1}}, {{1, 1, 0}, {1, 1, 1}},
}

// sculptSharpPrim is one sharp primitive's gate: its index in SculptField.prims, its box grown by the gate distance, its mirror axis (-1 for none), whose reflection the gate also tests, and whether the field's fold visits it. Every field of a sculpt, the main solid's and each separate shell's, lists the same sharp primitives in the same order, so their extractions' SharpFeatures add up index by index; a primitive the fold does not visit (one in a separate group, seen from the main solid or another shell) gates none of the field's cells.
type SculptSharpPrim struct {
	Prim   int32 `json:"-" yaml:"-" xml:"-"`
	lo, hi [3]float64
	mirror int
	Live   bool `json:"-" yaml:"-" xml:"-"`
	// seam lists, for a primitive sharp only through sharpWith, the primitives it names: a cell must lie near one of their surfaces too.
	Seam []int32 `json:"-" yaml:"-" xml:"-"`
}

// SculptExtraction reports what dual contouring did during an extraction: FeatureVertices is how many vertices it placed on a crease or corner, counted before the normals split and before any decimation, and SharpFeatures how many of them each sharp primitive's gate held, in file order of the sharp primitives.
type SculptExtraction struct {
	FeatureVertices int
	SharpFeatures   []int
}

// add adds o's counts to e's, index by index.
func (e *SculptExtraction) Add(o SculptExtraction) {
	e.FeatureVertices += o.FeatureVertices
	if e.SharpFeatures == nil {
		e.SharpFeatures = make([]int, len(o.SharpFeatures))
	}
	for i, n := range o.SharpFeatures {
		e.SharpFeatures[i] += n
	}
}

// compileSharpGates lists the sharp primitives of prims, in file order, with their boxes grown by the gate distance at the grid's voxel, each live when order, the fold's visiting order, holds it.
func CompileSharpGates(prims []CompiledPrim, order []int32, voxel float64) []SculptSharpPrim {
	var out []SculptSharpPrim
	grow := SculptSharpGate * voxel
	for i := range prims {
		cp := &prims[i]
		if !cp.Sharp {
			continue
		}
		lo, hi := PrimBounds(cp)
		for c := range 3 {
			lo[c] -= grow
			hi[c] += grow
		}
		m := -1
		if cp.MirrorAxis != "" {
			m = AxisIdx(cp.MirrorAxis)
		}
		sp := SculptSharpPrim{Prim: int32(i), lo: lo, hi: hi, mirror: m, Live: slices.Contains(order, int32(i))}
		if cp.SeamOnly {
			sp.Seam = cp.Pairs
		}
		out = append(out, sp)
	}
	return out
}

// near reports whether the point c lies in the grown box, or its reflection does when the primitive mirrors.
func (sp *SculptSharpPrim) Near(c [3]float64) bool {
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

// cellCrosses reports whether a cell's corner values cval have both signs, so the surface crosses the cell.
func CellCrosses(cval *[2][2][2]float64) bool {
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

// sculptFeatureTol is how far, in voxels, a feature vertex may lie from the surface once settled: a fit further off it, such as the sharp corner a box's sub-voxel round cuts off, is a bump the surface does not have.
const SculptFeatureTol = 0.1

// sculptCrossingSteps is how many Illinois steps refine an edge crossing for the tangent-plane fit.
const SculptCrossingSteps = 4

// solveQEF is the point nearest m that best fits the planes through ps with unit normals ns in the least-squares sense, and the rank of the fit: the planes' A^T A = sum n n^T is decomposed (jacobiEigen3), the directions whose eigenvalue is below sculptQEFRank of the largest are dropped, and the rest solve A^T A (x - m) = sum n (n . (p - m)). Planes of one direction give rank 1 (m moved onto them), two directions a crease (rank 2, the point of their line nearest m) and three a corner (rank 3).
//
// When box is not nil and the fit lies outside it, a corner drops to the crease of its two strongest directions, and a crease whose point nearest m lies outside the box moves along its line to the nearest point inside, if the line crosses the box: a curved crease can pass the rank test as a corner whose point lies far off, and the mass point m can sit beside a crease that still crosses the cell. A crease that misses the box drops to rank 1.
func SolveQEF(ps, ns [][3]float64, m [3]float64, box *[2][3]float64) (x [3]float64, rank int) {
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
	vals, vecs := JacobiEigen3(ata)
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
	t := ClampF64(0, t0, t1)
	y := [3]float64{x[0] + t*d[0], x[1] + t*d[1], x[2] + t*d[2]}
	// Rounding can leave the point a hair outside a face the line only grazes.
	for c := range 3 {
		y[c] = ClampF64(y[c], b[0][c], b[1][c])
	}
	return y, true
}

// jacobiEigen3 decomposes the symmetric 3x3 matrix a by cyclic Jacobi rotations: 8 sweeps over the pairs (0,1), (0,2), (1,2) in that order, skipping a pair only when its off-diagonal entry is exactly zero, so the same input always takes the same steps. It returns the eigenvalues and the eigenvectors as the columns of vecs.
func JacobiEigen3(a [3][3]float64) (vals [3]float64, vecs [3][3]float64) {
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
func AppendQuad(indices []uint32, along02 bool, v0, v1, v2, v3 int32) []uint32 {
	if along02 {
		return append(indices, uint32(v0), uint32(v1), uint32(v2), uint32(v0), uint32(v2), uint32(v3))
	}
	return append(indices, uint32(v0), uint32(v1), uint32(v3), uint32(v1), uint32(v2), uint32(v3))
}

// splitCreaseNormals gives every feature vertex of m one normal per side of each crease through it. An edge is a crease when both its vertices are feature vertices and the dihedral angle between its two triangles is above 30 degrees. Around each feature vertex its triangles, taken in index order, are flood-filled across the edges that are not creases into wedges: the first wedge keeps the vertex, each later one gets a copy of it appended after the existing vertices in (vertex, first triangle) order, and each takes the area-weighted normal of its triangles. Other vertices keep their normals, and positions do not move, so the mesh welded by position is the one it was.
func SplitCreaseNormals(m *render3d.Mesh, feature []bool) {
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

// vec64 widens a float32 vector to float64.
func Vec64(v math3d.Vec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }

// sharpPairs resolves the sharpWith of the primitive written at primitives[src], in group (-1 for none), into the primitives compiled before it, prims with their authored indices srcs: every copy of each primitive it names. It refuses a name that is unknown, the primitive itself, a paint, or one that does not fold before it in the same fold: both outside groups, or both in one group, and written before it, since a primitive joins only the solid the primitives before it built.
func SharpPairs(doc *SculptDoc, prims []CompiledPrim, srcs []int, src int, group int32) ([]int32, error) {
	names := doc.Primitives[src].SharpWith
	if len(names) == 0 {
		return nil, nil
	}
	var pairs []int32
	for k, name := range names {
		field := SubPath(loaderr.Path("primitives", src), "sharpWith", k)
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
			return nil, SculptFieldErrFix(field, "name a primitive by its name key", "no primitive is named %q", name)
		case other == src:
			return nil, SculptFieldErr(field, "a primitive cannot join itself with a seam")
		case other > src:
			return nil, SculptFieldErrFix(field, "set sharpWith on the later primitive, naming this one", "%q is written after this primitive, so this primitive's join does not meet it", name)
		}
		for j := range prims {
			if srcs[j] != other {
				continue
			}
			switch q := &prims[j]; {
			case q.Op == "paint":
				return nil, SculptFieldErrFix(field, "name a primitive that shapes the surface", "%q is a paint, which never joins the surface", name)
			case q.Group != group:
				return nil, SculptFieldErrFix(field, "name a primitive of the same blend group, or put both outside groups; a group's own k sets how it joins the sculpt", "%q folds in another blend group than this primitive, so they never join directly", name)
			}
			pairs = append(pairs, int32(j))
		}
	}
	return pairs, nil
}
