package scene

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
)

// UVEdgeLengthMode selects how Follow Active Quads spaces the grid it lays quads out on, as Blender's edge_length_mode does.
type UVEdgeLengthMode string

const (
	// UVEdgeLengthEven spaces every quad one unit apart.
	UVEdgeLengthEven UVEdgeLengthMode = "even"
	// UVEdgeLengthLength gives each quad the 3D length of its own edges along the direction it is reached in.
	UVEdgeLengthLength UVEdgeLengthMode = "length"
	// UVEdgeLengthAverage gives every quad of an edge loop the loop's average 3D edge length, so grids stay unbroken (Blender's default).
	UVEdgeLengthAverage UVEdgeLengthMode = "length-average"
)

// UVQuad is two triangles of a mesh joined across their shared diagonal: T0 and T1 index the triangles and Verts lists the quad's corners in winding order as vertex ids of the triangles.
type UVQuad struct {
	T0, T1 int
	Verts  [4]int
}

// UVQuadPairer joins triangles tris, whose ids index positions, into quads. Follow Active Quads takes it from its caller, since quad pairing lives in internal/author.
type UVQuadPairer func(positions []math3d.Vec3, tris [][3]uint32) []UVQuad

// followQuadsProjectCharts lays every region of quads paired from m out on an axis-aligned grid, walking from the region's first quad across shared edges and extending each quad along the direction it was reached in, as Blender's Follow Active Quads does; triangles left out of quads are unwrapped with LSCM. It returns per-corner UVs in metres (units for UVEdgeLengthEven, scaled to the region's area), per-triangle chart ids, the number of quad regions (charts 0 to regions-1) and the number of quads.
func followQuadsProjectCharts(m render3d.Mesh, world math3d.Mat4, mode UVEdgeLengthMode, angleLimitDeg float64, seamMode UVSeamMode, pair UVQuadPairer) (cornerUV [][2]float64, triChart []int, regions, nQuads int) {
	pos, tri, _, areas, edges := extractWeldedMesh(m, world)
	nt := len(tri)
	if nt == 0 {
		return nil, nil, 0, 0
	}
	wpos := buildWeldedPositions(m, pos, tri)
	vec := make([]math3d.Vec3, len(wpos))
	for i, p := range wpos {
		vec[i] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
	}
	t32 := make([][3]uint32, nt)
	for t, v := range tri {
		t32[t] = [3]uint32{uint32(v[0]), uint32(v[1]), uint32(v[2])}
	}

	// Keep only quads that are made of two unused triangles holding exactly the quad's corners.
	used := make([]bool, nt)
	var quads []UVQuad
	for _, q := range pair(vec, t32) {
		if q.T0 < 0 || q.T1 < 0 || q.T0 >= nt || q.T1 >= nt || q.T0 == q.T1 || used[q.T0] || used[q.T1] || !quadHoldsTriangles(q, tri) {
			continue
		}
		used[q.T0], used[q.T1] = true, true
		quads = append(quads, q)
	}
	slices.SortFunc(quads, func(a, b UVQuad) int { return min(a.T0, a.T1) - min(b.T0, b.T1) })
	nq := len(quads)

	type sideRef struct{ q, s int }
	sideEdge := func(q, s int) [2]int {
		a, b := quads[q].Verts[s], quads[q].Verts[(s+1)%4]
		return [2]int{min(a, b), max(a, b)}
	}
	edgeSides := make(map[[2]int][]sideRef, nq*4)
	for q := range nq {
		for s := range 4 {
			e := sideEdge(q, s)
			edgeSides[e] = append(edgeSides[e], sideRef{q, s})
		}
	}
	neighbor := func(q, s int) (int, bool) {
		e := sideEdge(q, s)
		refs := edgeSides[e]
		if len(refs) != 2 || len(edges[e]) != 2 {
			return 0, false
		}
		if refs[0].q == q {
			return refs[1].q, refs[1].q != q
		}
		return refs[0].q, true
	}
	sideLen := func(q, s int) float64 {
		a, b := quads[q].Verts[s], quads[q].Verts[(s+1)%4]
		return norm3(sub3(wpos[a], wpos[b]))
	}

	// Edge loops: opposite sides of a quad and the two sides of a shared edge belong to one loop.
	parent := make([]int, 4*nq)
	for i := range parent {
		parent[i] = i
	}
	find := func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra < rb {
			parent[rb] = ra
		} else if rb < ra {
			parent[ra] = rb
		}
	}
	for q := range nq {
		union(4*q, 4*q+2)
		union(4*q+1, 4*q+3)
	}
	for _, refs := range edgeSides {
		if len(refs) == 2 {
			union(4*refs[0].q+refs[0].s, 4*refs[1].q+refs[1].s)
		}
	}
	loopSum := map[int]float64{}
	loopCount := map[int]int{}
	counted := make(map[[2]int]bool, 2*nq)
	for q := range nq {
		for s := range 4 {
			if e := sideEdge(q, s); !counted[e] {
				counted[e] = true
				r := find(4*q + s)
				loopSum[r] += sideLen(q, s)
				loopCount[r]++
			}
		}
	}
	// spacing is how far quad q extends away from its side s: the length of the sides that leave s.
	spacing := func(q, s int) float64 {
		switch mode {
		case UVEdgeLengthEven:
			return 1
		case UVEdgeLengthLength:
			return 0.5 * (sideLen(q, (s+1)%4) + sideLen(q, (s+3)%4))
		default:
			r := find(4*q + (s+1)%4)
			return loopSum[r] / float64(loopCount[r])
		}
	}

	quadUV := make([][4][2]float64, nq)
	quadRegion := make([]int, nq)
	for q := range quadRegion {
		quadRegion[q] = -1
	}
	sgn := func(x float64) float64 {
		switch {
		case x > 0:
			return 1
		case x < 0:
			return -1
		}
		return 0
	}
	for seed := range nq {
		if quadRegion[seed] >= 0 {
			continue
		}
		region := regions
		regions++
		w, h := spacing(seed, 1), spacing(seed, 0)
		quadUV[seed] = [4][2]float64{{0, 0}, {w, 0}, {w, h}, {0, h}}
		quadRegion[seed] = region
		queue := []int{seed}
		for len(queue) > 0 {
			sq := queue[0]
			queue = queue[1:]
			src := quads[sq].Verts
			for i := range 4 {
				nb, ok := neighbor(sq, i)
				if !ok || quadRegion[nb] >= 0 {
					continue
				}
				a, b := src[i], src[(i+1)%4]
				ja, jb := slices.Index(quads[nb].Verts[:], a), slices.Index(quads[nb].Verts[:], b)
				if ja < 0 || jb < 0 {
					continue
				}
				// The neighbour's side on the shared edge, and its corners across from a and b.
				shared, farA, farB := ja, (ja+3)%4, (jb+1)%4
				if (jb+1)%4 == ja {
					shared, farA, farB = jb, (ja+1)%4, (jb+3)%4
				} else if (ja+1)%4 != jb {
					continue
				}
				uvA, uvB := quadUV[sq][i], quadUV[sq][(i+1)%4]
				back := quadUV[sq][(i+3)%4]
				dir := [2]float64{sgn(uvA[0] - back[0]), sgn(uvA[1] - back[1])}
				l := spacing(nb, shared)
				var uv [4][2]float64
				uv[ja], uv[jb] = uvA, uvB
				uv[farA] = [2]float64{uvA[0] + dir[0]*l, uvA[1] + dir[1]*l}
				uv[farB] = [2]float64{uvB[0] + dir[0]*l, uvB[1] + dir[1]*l}
				quadUV[nb] = uv
				quadRegion[nb] = region
				queue = append(queue, nb)
			}
		}
	}

	cornerUV = make([][2]float64, nt*3)
	triChart = make([]int, nt)
	for q, qd := range quads {
		for _, t := range [2]int{qd.T0, qd.T1} {
			triChart[t] = quadRegion[q]
			for k := range 3 {
				cornerUV[t*3+k] = quadUV[q][slices.Index(qd.Verts[:], tri[t][k])]
			}
		}
	}
	if mode == UVEdgeLengthEven {
		uvArea := make([]float64, regions)
		worldArea := make([]float64, regions)
		for q, qd := range quads {
			for _, t := range [2]int{qd.T0, qd.T1} {
				u0, u1, u2 := cornerUV[t*3], cornerUV[t*3+1], cornerUV[t*3+2]
				uvArea[quadRegion[q]] += 0.5 * math.Abs((u1[0]-u0[0])*(u2[1]-u0[1])-(u1[1]-u0[1])*(u2[0]-u0[0]))
				worldArea[quadRegion[q]] += areas[t]
			}
		}
		for q, qd := range quads {
			r := quadRegion[q]
			if uvArea[r] <= 1e-18 || worldArea[r] <= 0 {
				continue
			}
			s := math.Sqrt(worldArea[r] / uvArea[r])
			for _, t := range [2]int{qd.T0, qd.T1} {
				for k := range 3 {
					cornerUV[t*3+k] = [2]float64{cornerUV[t*3+k][0] * s, cornerUV[t*3+k][1] * s}
				}
			}
		}
	}

	// Triangles outside quads unwrap with LSCM, as charts after the quad regions.
	var rest []int
	for t := range nt {
		if !used[t] {
			rest = append(rest, t)
		}
	}
	if len(rest) > 0 {
		sub := render3d.Mesh{Positions: m.Positions, Indices: make([]uint32, 0, 3*len(rest))}
		for _, t := range rest {
			for k := range 3 {
				vi := uint32(t*3 + k)
				if len(m.Indices) >= 3 {
					vi = m.Indices[t*3+k]
				}
				sub.Indices = append(sub.Indices, vi)
			}
		}
		subUV, subChart := lscmProjectCharts(sub, world, angleLimitDeg, seamMode)
		for j, t := range rest {
			triChart[t] = regions + subChart[j]
			for k := range 3 {
				cornerUV[t*3+k] = subUV[j*3+k]
			}
		}
	}
	return cornerUV, triChart, regions, nq
}

// quadHoldsTriangles reports whether q's two triangles use exactly q's four corners.
func quadHoldsTriangles(q UVQuad, tri [][3]int) bool {
	for _, t := range [2]int{q.T0, q.T1} {
		for k := range 3 {
			if !slices.Contains(q.Verts[:], tri[t][k]) {
				return false
			}
		}
	}
	return true
}

// validEdgeLengthMode normalizes mode, defaulting to UVEdgeLengthAverage.
func validEdgeLengthMode(mode UVEdgeLengthMode) (UVEdgeLengthMode, error) {
	switch mode {
	case "":
		return UVEdgeLengthAverage, nil
	case UVEdgeLengthEven, UVEdgeLengthLength, UVEdgeLengthAverage:
		return mode, nil
	}
	return "", fmt.Errorf("unknown edge length mode %q (want even, length or length-average)", mode)
}
