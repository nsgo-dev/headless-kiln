package rig2d

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

// nbr is one off-diagonal entry of the mesh Laplacian: the neighbouring vertex and the edge's cotangent weight.
type nbr struct {
	j int
	w float64
}

// weigh sets each vertex's bone weights by bone heat (Baran and Popović, "Automatic Rigging and Animation of 3D Characters", 2007), region by region: for every bone b it solves (L + MH) w_b = MH p_b over the region, with L the cotangent Laplacian, M the lumped vertex areas, H a vertex's heat 1/d² from its nearest bone that it sees through the region, at distance d, and p_b 1 where b is that bone (shared evenly between bones tied for nearest). Weights then diffuse smoothly along the mesh and stop at gaps in the outline, as heat would. allowed limits which bones may move the part.
func weigh(m *Mesh, bones []Bone, allowed []bool, opts Options) error {
	m.Weights = make([][]Influence, len(m.Vertices))
	for _, rg := range m.Regions {
		tris := make([][3]int, 0, rg.TriEnd-rg.TriFirst)
		for _, tr := range m.Triangles[rg.TriFirst:rg.TriEnd] {
			tris = append(tris, [3]int{tr[0] - rg.First, tr[1] - rg.First, tr[2] - rg.First})
		}
		ws, err := weighRegion(m.Vertices[rg.First:rg.End], tris, rg.Loops, bones, allowed, opts)
		if err != nil {
			return err
		}
		copy(m.Weights[rg.First:rg.End], ws)
	}
	return nil
}

// weighRegion weighs one region's vertices, its triangles indexing them and its loops bounding them, as weigh describes.
func weighRegion(verts []Vec, triangles [][3]int, loops [][]Vec, bones []Bone, allowed []bool, opts Options) ([][]Influence, error) {
	n := len(verts)
	rows := make([]map[int]float64, n)
	for i := range rows {
		rows[i] = map[int]float64{}
	}
	mass := make([]float64, n)
	for _, tr := range triangles {
		p := [3]Vec{verts[tr[0]], verts[tr[1]], verts[tr[2]]}
		area2 := math.Abs((p[1][0]-p[0][0])*(p[2][1]-p[0][1]) - (p[1][1]-p[0][1])*(p[2][0]-p[0][0]))
		if area2 < 1e-12 {
			continue
		}
		for c := range 3 {
			a, b := (c+1)%3, (c+2)%3
			ua := Vec{p[a][0] - p[c][0], p[a][1] - p[c][1]}
			ub := Vec{p[b][0] - p[c][0], p[b][1] - p[c][1]}
			cot := (ua[0]*ub[0] + ua[1]*ub[1]) / area2
			rows[tr[a]][tr[b]] += cot / 2
			rows[tr[b]][tr[a]] += cot / 2
			mass[tr[c]] += area2 / 6
		}
	}
	adj := make([][]nbr, n)
	diag := make([]float64, n)
	for i, row := range rows {
		for j, w := range row {
			adj[i] = append(adj[i], nbr{j, w})
			diag[i] += w
		}
		slices.SortFunc(adj[i], func(a, b nbr) int { return cmp.Compare(a.j, b.j) })
	}

	heat := make([]float64, n)
	near := make([][]int, n)
	nearest := func(i int, see bool) {
		v := verts[i]
		best := math.Inf(1)
		var dist []float64
		for b, bone := range bones {
			d := math.Inf(1)
			if allowed[b] {
				dd, q := segDist(v, bone.Head, bone.Tail)
				if !see || sees(loops, v, q) {
					d = dd
				}
			}
			dist = append(dist, d)
			best = min(best, d)
		}
		near[i] = near[i][:0]
		heat[i] = 0
		if math.IsInf(best, 1) {
			return
		}
		for b, d := range dist {
			if d <= best*1.0001+1e-9 {
				near[i] = append(near[i], b)
			}
		}
		d := max(best, 0.5)
		heat[i] = mass[i] / (d * d)
	}
	for i := range n {
		nearest(i, true)
	}
	// A piece of the region that sees no bone, such as an island lying beside its bones, takes its heat from the nearest bones regardless.
	for _, comp := range components(adj, n) {
		if !slices.ContainsFunc(comp, func(i int) bool { return heat[i] > 0 }) {
			for _, i := range comp {
				nearest(i, false)
			}
		}
	}
	for i := range n {
		diag[i] += heat[i]
	}

	w := make([][]float64, len(bones))
	for b := range bones {
		if !allowed[b] {
			continue
		}
		rhs := make([]float64, n)
		any := false
		for i := range n {
			if k := len(near[i]); k > 0 && slices.Contains(near[i], b) {
				rhs[i] = heat[i] / float64(k)
				any = true
			}
		}
		if !any {
			continue
		}
		x, err := solveCG(diag, adj, rhs)
		if err != nil {
			return nil, fmt.Errorf("bone %q: %w", bones[b].Name, err)
		}
		w[b] = x
	}
	out := make([][]Influence, n)
	for i := range n {
		var inf []Influence
		for b := range bones {
			if w[b] != nil && w[b][i] > 0 {
				inf = append(inf, Influence{Bone: b, Weight: min(w[b][i], 1)})
			}
		}
		if len(inf) == 0 {
			inf = []Influence{{Bone: near[i][0], Weight: 1}}
		}
		out[i] = prune(inf, opts.Influences, opts.MinWeight)
	}
	return out, nil
}

// prune keeps a vertex's heaviest influences, at most limit of them and none under minWeight unless it is the heaviest, normalized and rounded to 1e-4 with the rounding left on the heaviest so they sum to 1.
func prune(inf []Influence, limit int, minWeight float64) []Influence {
	slices.SortStableFunc(inf, func(a, b Influence) int {
		if c := cmp.Compare(b.Weight, a.Weight); c != 0 {
			return c
		}
		return cmp.Compare(a.Bone, b.Bone)
	})
	inf = inf[:min(len(inf), limit)]
	sum := 0.0
	keep := inf[:0]
	for i, x := range inf {
		if i == 0 || x.Weight >= minWeight {
			keep = append(keep, x)
			sum += x.Weight
		}
	}
	rest := 1.0
	out := make([]Influence, 0, len(keep))
	for i, x := range keep {
		if i == 0 {
			out = append(out, x)
			continue
		}
		v := math.Round(x.Weight/sum*1e4) / 1e4
		if v <= 0 {
			continue
		}
		out = append(out, Influence{Bone: x.Bone, Weight: v})
		rest -= v
	}
	out[0].Weight = math.Round(rest*1e4) / 1e4
	return out
}

// components returns the mesh's connected pieces, each as its vertices in order.
func components(adj [][]nbr, n int) [][]int {
	comp := make([]int, n)
	for i := range comp {
		comp[i] = -1
	}
	var out [][]int
	for s := range n {
		if comp[s] >= 0 {
			continue
		}
		c := len(out)
		stack := []int{s}
		comp[s] = c
		var members []int
		for len(stack) > 0 {
			v := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			members = append(members, v)
			for _, e := range adj[v] {
				if comp[e.j] < 0 {
					comp[e.j] = c
					stack = append(stack, e.j)
				}
			}
		}
		slices.Sort(members)
		out = append(out, members)
	}
	return out
}

// sees reports whether the segment from v to q stays inside the part: it crosses no outline edge and its midpoint is inside.
func sees(loops [][]Vec, v, q Vec) bool {
	if math.Hypot(q[0]-v[0], q[1]-v[1]) < 1e-9 {
		return true
	}
	if !insideLoops(loops, Vec{(v[0] + q[0]) / 2, (v[1] + q[1]) / 2}) {
		return false
	}
	for _, loop := range loops {
		for i, a := range loop {
			if segmentsCross(v, q, a, loop[(i+1)%len(loop)]) {
				return false
			}
		}
	}
	return true
}

func cross(o, a, b Vec) float64 { return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0]) }

// segmentsCross reports whether p-q and a-b cross at a point inside both, with a small tolerance so that touching does not count.
func segmentsCross(p, q, a, b Vec) bool {
	const eps = 1e-9
	d1, d2 := cross(p, q, a), cross(p, q, b)
	d3, d4 := cross(a, b, p), cross(a, b, q)
	return ((d1 > eps && d2 < -eps) || (d1 < -eps && d2 > eps)) && ((d3 > eps && d4 < -eps) || (d3 < -eps && d4 > eps))
}

// solveCG solves the symmetric positive definite system with diagonal diag and off-diagonal entries -w for each neighbour by Jacobi-preconditioned conjugate gradients.
func solveCG(diag []float64, adj [][]nbr, b []float64) ([]float64, error) {
	n := len(b)
	mul := func(x, out []float64) {
		for i := range n {
			s := diag[i] * x[i]
			for _, e := range adj[i] {
				s -= e.w * x[e.j]
			}
			out[i] = s
		}
	}
	dot := func(a, c []float64) float64 {
		s := 0.0
		for i := range a {
			s += a[i] * c[i]
		}
		return s
	}
	x := make([]float64, n)
	r := slices.Clone(b)
	z := make([]float64, n)
	for i := range n {
		z[i] = r[i] / diag[i]
	}
	p := slices.Clone(z)
	ap := make([]float64, n)
	rz := dot(r, z)
	bn := math.Sqrt(dot(b, b))
	for range 10*n + 100 {
		if math.Sqrt(dot(r, r)) <= 1e-10*bn {
			return x, nil
		}
		mul(p, ap)
		alpha := rz / dot(p, ap)
		for i := range n {
			x[i] += alpha * p[i]
			r[i] -= alpha * ap[i]
			z[i] = r[i] / diag[i]
		}
		rz2 := dot(r, z)
		beta := rz2 / rz
		rz = rz2
		for i := range n {
			p[i] = z[i] + beta*p[i]
		}
	}
	if math.Sqrt(dot(r, r)) <= 1e-6*bn {
		return x, nil
	}
	return nil, fmt.Errorf("weights did not converge")
}
