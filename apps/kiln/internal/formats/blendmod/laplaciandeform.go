package blendmod

import (
	"errors"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// laplacianTieTolerance is how much closer to the tangent plane a later edge must lie than an earlier one to be taken as a vertex's tangent edge. Edges lying exactly in it, as both edges of a corner on one triangle do, tie, and Blender then takes whichever its single-precision rounding happens to favour; kiln takes the first.
const laplacianTieTolerance = 1e-6

// LaplacianDeform is the Laplacian Deform modifier with its bind data, Laplacian surface editing after Sorkine et al. (2004), as Blender's evaluated meshes show it. Binding stores the vertices where they were; their cotangent Laplacian there, each edge weighing half the cotangents of the angles facing it in the triangles Blender draws the faces with, gives each vertex its detail vector. Every vertex in the anchor group with a weight above zero (below one when inverted) is held to where the modifier finds it, the positions solving in the least-squares sense the Laplacian rows, which ask for the detail vectors, together with a row per anchor at half weight. One solve with the bound detail vectors, then one per repeat with each vector turned as the surface around it has turned: the vector is kept in a frame of the vertex's normal, the normalised sum of its triangles' unit normals, and of the edge from it lying nearest the tangent plane where it was bound, projected into that plane, and rebuilt in the frame the same edge and the normal make in the last solve. An unbound modifier and an anchor group that is missing or empty leave the mesh as it is, as Blender does; a mesh whose vertex count changed since binding, and one with a part, such as a loose vertex, holding no anchor, are errors.
func LaplacianDeform(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	flag := v.Int("flag")
	if flag&laplacianDefBound == 0 {
		return m, nil
	}
	n := len(m.Positions)
	bound := v.Float32s("vertexco")
	if int(v.Int("verts_num", "total_verts")) != n || len(bound) < 3*n {
		return nil, errors.New("a mesh whose vertex count changed since it was bound is not evaluated")
	}
	weights := groupWeights(o, m, v.String("anchor_grp_name"), flag&laplacianDefInvert != 0)
	if weights == nil {
		return m, nil
	}
	var anchors []int
	for i, w := range weights {
		if w > 0 {
			anchors = append(anchors, i)
		}
	}
	if len(anchors) == 0 {
		return m, nil
	}
	if m.Edges == nil {
		return nil, errors.New("a bound Laplacian Deform of a mesh without stored edges is not evaluated")
	}
	rest := make([][3]float64, n)
	for i := range rest {
		rest[i] = [3]float64{float64(bound[3*i]), float64(bound[3*i+1]), float64(bound[3*i+2])}
	}
	ld := newLaplacianDeform(m, rest, anchors)
	if ld == nil {
		return nil, errors.New("a bound Laplacian Deform of a mesh with a part holding no anchor is not evaluated")
	}
	ps := ld.deform(m.Positions, max(int(v.Int("repeat")), 0))
	out := *m
	out.Positions = make([][3]float32, n)
	for i, p := range ps {
		out.Positions[i] = [3]float32{float32(p[0]), float32(p[1]), float32(p[2])}
	}
	return &out, nil
}

// laplacianDeform holds a bound Laplacian Deform's system: the Laplacian at the bound positions, the normal equations of the least-squares problem, and each vertex's tangent edge and detail vector in its bound frame.
type laplacianDeform struct {
	tris    [][3]int32
	lap     [][]sparseEntry   // each row's entries, the diagonal among them
	normal  *envelopeCholesky // the factored normal equations, LᵀL + ¼ on the anchors' diagonal
	anchors []int
	tangent []int32      // the other end of each vertex's tangent edge, -1 for none
	delta   [][3]float64 // each vertex's detail vector, L at the bound positions
	coef    [][3]float64 // each detail vector in its vertex's bound frame
}

// newLaplacianDeform builds the system for the mesh bound at rest; nil when the normal equations are singular, a part of the mesh having no anchor.
func newLaplacianDeform(m *blend.Mesh, rest [][3]float64, anchors []int) *laplacianDeform {
	n := len(rest)
	ld := &laplacianDeform{anchors: anchors, tangent: make([]int32, n), coef: make([][3]float64, n)}
	for f := 0; f+1 < len(m.FaceOffsets); f++ {
		for _, t := range m.Triangles(f) {
			ld.tris = append(ld.tris, [3]int32{m.CornerVerts[t[0]], m.CornerVerts[t[1]], m.CornerVerts[t[2]]})
		}
	}
	// The cotangent weights, each triangle's corner giving half its cotangent to the edge facing it.
	w := make([]map[int32]float64, n)
	for _, t := range ld.tris {
		for k := range 3 {
			c, p, q := t[k], t[(k+1)%3], t[(k+2)%3]
			u, x := sub(rest[p], rest[c]), sub(rest[q], rest[c])
			s := sqrt3(cross(u, x))
			if s == 0 {
				continue
			}
			for _, e := range [2][2]int32{{p, q}, {q, p}} {
				if w[e[0]] == nil {
					w[e[0]] = map[int32]float64{}
				}
				w[e[0]][e[1]] += dot(u, x) / s / 2
			}
		}
	}
	ld.lap = make([][]sparseEntry, n)
	for i := range n {
		total := 0.0
		for j, x := range w[i] {
			ld.lap[i] = append(ld.lap[i], sparseEntry{j, -x})
			total += x
		}
		ld.lap[i] = append(ld.lap[i], sparseEntry{int32(i), total})
		slices.SortFunc(ld.lap[i], func(a, b sparseEntry) int { return int(a.col - b.col) })
	}
	// The normal equations: L is symmetric, so LᵀL is L², and each anchor adds (½)² to its diagonal.
	normal := &sparseSystem{diag: make([]float64, n), rows: make([][]sparseEntry, n)}
	acc := make([]float64, n)
	var touched []int32
	for i := range n {
		for _, a := range ld.lap[i] {
			for _, b := range ld.lap[a.col] {
				if acc[b.col] == 0 {
					touched = append(touched, b.col)
				}
				acc[b.col] += a.w * b.w
			}
		}
		for _, k := range touched {
			if int(k) == i {
				normal.diag[i] = acc[k]
			} else {
				normal.rows[i] = append(normal.rows[i], sparseEntry{k, acc[k]})
			}
			acc[k] = 0
		}
		touched = touched[:0]
	}
	for _, a := range anchors {
		normal.diag[a] += 0.25
	}
	var ok bool
	if ld.normal, ok = cholesky(normal); !ok {
		return nil
	}
	// Each vertex's tangent edge, the first lying within the tolerance of nearest the tangent plane, and its detail vector in the frame it makes.
	normals := ld.normals(rest)
	best := make([]float64, n)
	for i := range n {
		ld.tangent[i], best[i] = -1, math.Inf(1)
	}
	slant := func(i, j int32) float64 {
		e := sub(rest[j], rest[i])
		l := sqrt3(e)
		if l == 0 {
			return math.Inf(1)
		}
		return math.Abs(dot(e, normals[i])) / l
	}
	for _, e := range m.Edges {
		for _, end := range [2][2]int32{{e[0], e[1]}, {e[1], e[0]}} {
			i, j := end[0], end[1]
			if int(i) >= n || int(j) >= n {
				continue
			}
			if s := slant(i, j); s < best[i]-laplacianTieTolerance || ld.tangent[i] < 0 && s < math.Inf(1) {
				ld.tangent[i], best[i] = j, s
			}
		}
	}
	ld.delta = ld.laplacian(rest)
	for i, d := range ld.delta {
		if f, ok := ld.frame(rest, normals, i); ok {
			ld.coef[i] = [3]float64{dot(f[0], d), dot(f[1], d), dot(f[2], d)}
		}
	}
	return ld
}

// deform returns the positions the modifier gives the mesh whose positions are in, solving once with the bound detail vectors and then once per repeat with them turned.
func (ld *laplacianDeform) deform(in [][3]float32, repeat int) [][3]float64 {
	n := len(in)
	target := make([][3]float64, n)
	for _, a := range ld.anchors {
		target[a] = f64(in[a])
	}
	ps := ld.solve(ld.delta, target)
	delta := make([][3]float64, n)
	for range repeat {
		normals := ld.normals(ps)
		for i := range n {
			if f, ok := ld.frame(ps, normals, i); ok {
				c := ld.coef[i]
				delta[i] = add(add(scale3(f[0], c[0]), scale3(f[1], c[1])), scale3(f[2], c[2]))
			} else {
				delta[i] = ld.delta[i]
			}
		}
		ps = ld.solve(delta, target)
	}
	return ps
}

// laplacian returns L·ps.
func (ld *laplacianDeform) laplacian(ps [][3]float64) [][3]float64 {
	out := make([][3]float64, len(ps))
	for i, row := range ld.lap {
		for _, e := range row {
			out[i] = add(out[i], scale3(ps[e.col], e.w))
		}
	}
	return out
}

// normals returns each vertex's normal at ps, the normalised sum of its triangles' unit normals.
func (ld *laplacianDeform) normals(ps [][3]float64) [][3]float64 {
	out := make([][3]float64, len(ps))
	for _, t := range ld.tris {
		u := unit(cross(sub(ps[t[1]], ps[t[0]]), sub(ps[t[2]], ps[t[0]])))
		for _, c := range t {
			out[c] = add(out[c], u)
		}
	}
	for i := range out {
		out[i] = unit(out[i])
	}
	return out
}

// frame returns vertex i's frame at ps: its tangent edge projected into the tangent plane and normalised, the normal crossed with that, and the normal; false when the vertex has no tangent edge or it stands along the normal.
func (ld *laplacianDeform) frame(ps, normals [][3]float64, i int) ([3][3]float64, bool) {
	j := ld.tangent[i]
	if j < 0 {
		return [3][3]float64{}, false
	}
	nv := normals[i]
	e := sub(ps[j], ps[i])
	t := unit(sub(e, scale3(nv, dot(e, nv))))
	if t == ([3]float64{}) || nv == ([3]float64{}) {
		return [3][3]float64{}, false
	}
	return [3][3]float64{t, cross(nv, t), nv}, true
}

// solve returns the positions solving the least-squares problem for the detail vectors delta, the anchors held to target, through its normal equations: (LᵀL + ¼A)·x = Lᵀ·delta + ¼·target on the anchors, one axis at a time.
func (ld *laplacianDeform) solve(delta, target [][3]float64) [][3]float64 {
	n := len(delta)
	out := make([][3]float64, n)
	rhs := make([]float64, n)
	for axis := range 3 {
		clear(rhs)
		for i, row := range ld.lap {
			for _, e := range row {
				rhs[e.col] += e.w * delta[i][axis]
			}
		}
		for _, a := range ld.anchors {
			rhs[a] += 0.25 * target[a][axis]
		}
		for i, x := range ld.normal.solve(rhs) {
			out[i][axis] = x
		}
	}
	return out
}
