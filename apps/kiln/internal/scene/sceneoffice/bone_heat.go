package sceneoffice

import (
	"math"
	"runtime"
	"slices"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// BoneHeatResult is what BoneHeatWeights found.
type BoneHeatResult struct {
	// Weights holds, per vertex, every bone's weight, normalized to 1.
	Weights [][]float64
	// NoVisibleBone counts the vertices that saw none of their nearest bones through the mesh, and took them as heat sources unseen.
	NoVisibleBone int
}

// closestOnSegment returns the point of the segment a-b nearest p.
func closestOnSegment(p, a, b [3]float64) [3]float64 {
	ab := scenecore3.Sub3(b, a)
	l2 := scenecore3.Dot3(ab, ab)
	if l2 <= 1e-24 {
		return a
	}
	return scenecore1.Add3(a, scenesculpt.Scale3(ab, scenesculpt.ClampF64(scenecore3.Dot3(scenecore3.Sub3(p, a), ab)/l2, 0, 1)))
}

// heatDistanceEpsilon is how much farther than the nearest a bone may be and still count as nearest, as in Blender.
const heatDistanceEpsilon = 1e-4

// BoneHeatWeights weights the welded vertices positions of the mesh triangles to the bone segments heads[j]-tails[j] as Blender's "With Automatic Weights" does, solving Baran and Popović's heat equilibrium for every bone: with L the cotangent Laplacian and M the vertex areas, (L + M·H) w_j = M·H·p_j, where a vertex's heat H is the number of its nearest bones over the square of their distance, discounted where the vertex faces away from the bone, and p_j is 1 over that number where bone j is one of them and in sight through the mesh. A vertex no nearest bone is in sight of takes them unseen, and is counted in NoVisibleBone, as Blender falls back to the nearest bone. Every vertex then has heat, so the system is positive definite on every connected part; each bone's solve runs by Jacobi-preconditioned conjugate gradients, the bones in parallel, each bone's solve sequential, so the result is deterministic.
func BoneHeatWeights(positions [][3]float64, triangles [][3]int, heads, tails [][3]float64) BoneHeatResult {
	n, nb := len(positions), len(heads)
	if nb == 0 {
		return BoneHeatResult{Weights: make([][]float64, n)}
	}
	type vertex struct {
		pos, normal [3]float64
		area        float64
	}
	verts := make([]vertex, n)
	for g, p := range positions {
		verts[g].pos = p
	}
	var tris [][3]int32
	for _, t := range triangles {
		if t[0] == t[1] || t[1] == t[2] || t[0] == t[2] {
			continue
		}
		tris = append(tris, [3]int32{int32(t[0]), int32(t[1]), int32(t[2])})
		a, b, c := positions[t[0]], positions[t[1]], positions[t[2]]
		nor := scenecore3.Cross3(scenecore3.Sub3(b, a), scenecore3.Sub3(c, a))
		area := 0.5 * scenesculpt.Norm3(nor)
		for _, g := range t {
			verts[g].normal = scenecore1.Add3(verts[g].normal, nor)
			verts[g].area += area / 3
		}
	}
	for g := range verts {
		verts[g].normal = scenesculpt.Unit3(verts[g].normal)
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, v := range verts {
		for a := range 3 {
			lo[a], hi[a] = math.Min(lo[a], v.pos[a]), math.Max(hi[a], v.pos[a])
		}
	}
	diag := scenesculpt.Norm3(scenecore3.Sub3(hi, lo))
	if !(diag > 0) {
		diag = 1
	}
	minDist := 1e-4 * diag
	minArea := 1e-12 * diag * diag

	coords := make([][3][3]float64, len(tris))
	vertTris := make([][]int32, n)
	for ti, t := range tris {
		coords[ti] = [3][3]float64{verts[t[0]].pos, verts[t[1]].pos, verts[t[2]].pos}
		for _, g := range t {
			vertTris[g] = append(vertTris[g], int32(ti))
		}
	}
	bvh := scenecore8.NewSurfaceBVH(coords)
	visible := func(g int, target [3]float64) bool {
		o := verts[g].pos
		d := scenecore3.Sub3(target, o)
		if scenecore3.Dot3(d, d) <= 1e-24 {
			return true
		}
		hit := false
		bvh.Walk(o, d, 1e-6, 1, func(ti int32) bool {
			if slices.Contains(vertTris[g], ti) {
				return true
			}
			if t, ok := scenecore6.RayTri(o, d, &bvh.Tris[ti]); ok && t > 1e-6 && t < 1-1e-6 {
				hit = true
				return false
			}
			return true
		})
		return !hit
	}

	// Heat sources: each vertex's nearest bones and its heat.
	heat := make([]float64, n)
	sources := make([][]int, n)
	var res BoneHeatResult
	dists := make([]float64, nb)
	closest := make([][3]float64, nb)
	for g := range verts {
		p, nor := verts[g].pos, verts[g].normal
		md := math.Inf(1)
		for j := range nb {
			c := closestOnSegment(p, heads[j], tails[j])
			closest[j] = c
			dv := scenecore3.Sub3(p, c)
			l := scenesculpt.Norm3(dv)
			cosine := 1.0
			if l > 0 && scenecore3.Dot3(nor, nor) > 0 {
				cosine = scenecore3.Dot3(scenesculpt.Scale3(dv, 1/l), nor)
			}
			dists[j] = l / (0.5 * (cosine + 1.001))
			md = math.Min(md, dists[j])
		}
		var near, seen []int
		for j := range nb {
			if dists[j] <= md*(1+heatDistanceEpsilon) {
				near = append(near, j)
				if visible(g, closest[j]) {
					seen = append(seen, j)
				}
			}
		}
		if len(seen) == 0 {
			seen = near
			res.NoVisibleBone++
		}
		sources[g] = seen
		md = math.Max(md, minDist)
		heat[g] = float64(len(seen)) / (md * md)
	}

	// The cotangent Laplacian, its edge weights clamped at zero so it stays a graph Laplacian and the weights within [0, 1].
	edges := map[[2]int32]float64{}
	for _, t := range tris {
		for k := range 3 {
			a, b, c := t[k], t[(k+1)%3], t[(k+2)%3]
			pa, pb, pc := verts[a].pos, verts[b].pos, verts[c].pos
			u, v := scenecore3.Sub3(pb, pa), scenecore3.Sub3(pc, pa)
			s := scenesculpt.Norm3(scenecore3.Cross3(u, v))
			if s <= 1e-30 {
				continue
			}
			cot := math.Min(scenecore3.Dot3(u, v)/s, 1e4)
			key := [2]int32{min(b, c), max(b, c)}
			edges[key] += 0.5 * cot
		}
	}
	keys := make([][2]int32, 0, len(edges))
	for k := range edges {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b [2]int32) int {
		if a[0] != b[0] {
			return int(a[0] - b[0])
		}
		return int(a[1] - b[1])
	})
	adj := make([][]sparseEntry, n)
	diagA := make([]float64, n)
	for _, k := range keys {
		w := edges[k]
		if !(w > 0) {
			continue
		}
		adj[k[0]] = append(adj[k[0]], sparseEntry{col: k[1], val: -w})
		adj[k[1]] = append(adj[k[1]], sparseEntry{col: k[0], val: -w})
		diagA[k[0]] += w
		diagA[k[1]] += w
	}
	for g := range adj {
		slices.SortFunc(adj[g], func(a, b sparseEntry) int { return int(a.col - b.col) })
	}
	mh := make([]float64, n)
	for g := range verts {
		mh[g] = math.Max(verts[g].area, minArea) * heat[g]
		diagA[g] += mh[g]
	}
	sys := &sparseSPD{diag: diagA, off: adj}

	// One solve per bone that is anyone's source.
	solution := make([][]float64, nb)
	var todo []int
	for j := range nb {
		for g := range verts {
			if slices.Contains(sources[g], j) {
				todo = append(todo, j)
				break
			}
		}
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), max(len(todo), 1)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				rhs := make([]float64, n)
				for g := range verts {
					if slices.Contains(sources[g], j) {
						rhs[g] = mh[g] / float64(len(sources[g]))
					}
				}
				solution[j] = sys.solve(rhs)
			}
		}()
	}
	for _, j := range todo {
		jobs <- j
	}
	close(jobs)
	wg.Wait()

	res.Weights = make([][]float64, n)
	for g := range verts {
		row := make([]float64, nb)
		sum := 0.0
		for _, j := range todo {
			if w := solution[j][g]; w > 0 {
				row[j] = w
				sum += w
			}
		}
		if !(sum > 0) {
			for _, j := range sources[g] {
				row[j] = 1
			}
			sum = float64(len(sources[g]))
		}
		for j := range row {
			row[j] /= sum
		}
		res.Weights[g] = row
	}
	return res
}

type sparseEntry struct {
	col int32
	val float64
}

// sparseSPD is a symmetric positive definite matrix: its diagonal and, per row, its off-diagonal entries in column order.
type sparseSPD struct {
	diag []float64
	off  [][]sparseEntry
}

func (m *sparseSPD) Mul(x, y []float64) {
	for i, row := range m.off {
		s := m.diag[i] * x[i]
		for _, e := range row {
			s += e.val * x[e.col]
		}
		y[i] = s
	}
}

// solve returns x with m·x = b by Jacobi-preconditioned conjugate gradients, to a relative residual of 1e-10.
func (m *sparseSPD) solve(b []float64) []float64 {
	n := len(b)
	x := make([]float64, n)
	r := slices.Clone(b)
	z := make([]float64, n)
	for i := range n {
		z[i] = r[i] / m.diag[i]
	}
	p := slices.Clone(z)
	ap := make([]float64, n)
	rz := 0.0
	bb := 0.0
	for i := range n {
		rz += r[i] * z[i]
		bb += b[i] * b[i]
	}
	if bb == 0 {
		return x
	}
	tol := 1e-20 * bb
	for range 4*n + 100 {
		m.Mul(p, ap)
		pap := 0.0
		for i := range n {
			pap += p[i] * ap[i]
		}
		if !(pap > 0) {
			break
		}
		alpha := rz / pap
		rr := 0.0
		for i := range n {
			x[i] += alpha * p[i]
			r[i] -= alpha * ap[i]
			rr += r[i] * r[i]
		}
		if rr <= tol {
			break
		}
		rzNew := 0.0
		for i := range n {
			z[i] = r[i] / m.diag[i]
			rzNew += r[i] * z[i]
		}
		beta := rzNew / rz
		rz = rzNew
		for i := range n {
			p[i] = z[i] + beta*p[i]
		}
	}
	return x
}
