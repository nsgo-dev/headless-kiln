package gncurve

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/nsgo-game/pkg/math2d"
)

// The modes and fill rules of Fill Curve, as its menus number them.
const (
	fillTriangles = 0
	fillNgons     = 1
	fillEvenOdd   = 0
	fillNonZero   = 1
)

// fillCurve fills the curves of each Group ID in the XY plane: a mesh of all their evaluated points, flattened, an open curve closed, with faces up over each area the curves enclose by the fill rule, Even-Odd filling where a point lies inside an odd number of curves and Non-Zero where the curves wind round it on balance. Triangles are the constrained Delaunay triangulation of the outlines; N-gons each area's outline, an area with holes its triangles merged across their shortest edges first, as far as faces that pass no point twice allow, which splits it as Blender does. The faces' order and first corners are kiln's own; Blender orders them as its triangulator finds them.
func fillCurve(x *gn.Exec) error {
	mode, err := x.Single("Mode", gn.TMenu)
	if err != nil {
		return err
	}
	rule, err := x.Single("Fill Rule", gn.TMenu)
	if err != nil {
		return err
	}
	group, err := x.Field("Group ID", gn.TInt)
	if err != nil {
		return err
	}
	g, err := x.Geometry("Curve")
	if err != nil {
		return err
	}
	out := g.Copy()
	out.Curves = nil
	c := g.Curves
	if c == nil || c.Size(gn.Curve) == 0 {
		x.Set("Mesh", gn.GeometryValue(out))
		return nil
	}
	ids, err := gn.NewContext(c, gn.Curve).EvalFull(group)
	if err != nil {
		return err
	}
	e := evaluate(c)
	pts := make([][2]float64, len(e.pos))
	for i, p := range e.pos {
		pts[i] = [2]float64{float64(float32(p[0])), float64(float32(p[1]))}
	}
	var order []int32
	byID := map[int32][]int{}
	for k := range c.Size(gn.Curve) {
		if int(e.offsets[k+1]-e.offsets[k]) < 3 {
			continue
		}
		id := ids.Int(k)
		if _, ok := byID[id]; !ok {
			order = append(order, id)
		}
		byID[id] = append(byID[id], k)
	}
	slices.Sort(order)
	var faces [][]int
	for _, id := range order {
		var loops [][]int
		for _, k := range byID[id] {
			loop := make([]int, 0, e.offsets[k+1]-e.offsets[k])
			for i := e.offsets[k]; i < e.offsets[k+1]; i++ {
				loop = append(loop, int(i))
			}
			loops = append(loops, loop)
		}
		fs, err := fillLoops(pts, loops, int(rule.I[0]) == fillNonZero, int(mode.I[0]) == fillNgons)
		if err != nil {
			return fmt.Errorf("its curves of group %d could not be filled: %w", id, err)
		}
		faces = append(faces, fs...)
	}
	out.Mesh = facesMesh(e.pos, faces)
	x.Set("Mesh", gn.GeometryValue(out))
	return nil
}

// facesMesh returns a mesh of points pos flattened to Z zero and faces, its edges in the order the faces first meet them and every face sharp.
func facesMesh(pos []v3, faces [][]int) *gn.Mesh {
	m := &gn.Mesh{FaceOffsets: []int32{0}}
	flat := make([]v3, len(pos))
	for i, p := range pos {
		flat[i] = v3{p[0], p[1], 0}
	}
	seen := map[[2]int32]bool{}
	for _, f := range faces {
		for i, a := range f {
			b := f[(i+1)%len(f)]
			m.CornerVerts = append(m.CornerVerts, int32(a))
			key := [2]int32{int32(min(a, b)), int32(max(a, b))}
			if !seen[key] {
				seen[key] = true
				m.Edges = append(m.Edges, [2]int32{int32(a), int32(b)})
			}
		}
		m.FaceOffsets = append(m.FaceOffsets, int32(len(m.CornerVerts)))
	}
	m.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: vecs(flat)})
	sharp := gn.NewArray(gn.TBool, len(faces))
	for i := range faces {
		sharp.SetBool(i, true)
	}
	m.Set(&gn.Attribute{Name: "sharp_face", Domain: gn.Face, DataType: gn.DBool, Data: sharp})
	_ = m.EnsureCornerEdges()
	return m
}

// fillLoops returns the faces filling closed outlines loops of points pts by the fill rule, Non-Zero or else Even-Odd: each outline's area less the outlines directly inside it, where the rule fills it.
func fillLoops(pts [][2]float64, loops [][]int, nonZero, ngons bool) ([][]int, error) {
	n := len(loops)
	area := make([]float64, n)
	for i, l := range loops {
		area[i] = loopArea(pts, l)
	}
	inside := func(a, b int) bool { return pointInLoop(pts, loops[a], pts[loops[b][0]]) }
	depth, parent := make([]int, n), make([]int, n)
	for i := range n {
		parent[i] = -1
		for j := range n {
			if i != j && inside(j, i) {
				depth[i]++
			}
		}
	}
	for i := range n {
		for j := range n {
			if i != j && depth[j] == depth[i]-1 && inside(j, i) {
				parent[i] = j
			}
		}
	}
	wind := make([]int, n)
	for i := range n {
		for j := i; j >= 0; j = parent[j] {
			if area[j] > 0 {
				wind[i]++
			} else {
				wind[i]--
			}
		}
	}
	var faces [][]int
	for i := range n {
		if (nonZero && wind[i] == 0) || (!nonZero && depth[i]%2 == 1) {
			continue
		}
		outer := ccw(pts, loops[i], true)
		var holes [][]int
		for j := range n {
			if parent[j] == i {
				holes = append(holes, ccw(pts, loops[j], false))
			}
		}
		if ngons && len(holes) == 0 {
			faces = append(faces, outer)
			continue
		}
		tris, err := constrainedDelaunay(pts, outer, holes)
		if err != nil {
			return nil, err
		}
		if ngons {
			faces = append(faces, mergeFaces(pts, tris, outer, holes)...)
			continue
		}
		for _, t := range tris {
			faces = append(faces, t[:])
		}
	}
	return faces, nil
}

// loopArea is the signed area of outline l, positive counter-clockwise.
func loopArea(pts [][2]float64, l []int) float64 {
	s := 0.0
	for i, a := range l {
		b := l[(i+1)%len(l)]
		s += pts[a][0]*pts[b][1] - pts[b][0]*pts[a][1]
	}
	return s / 2
}

// pointInLoop reports whether q lies inside outline l, by crossings.
func pointInLoop(pts [][2]float64, l []int, q [2]float64) bool {
	in := false
	for i, j := 0, len(l)-1; i < len(l); j, i = i, i+1 {
		a, b := pts[l[i]], pts[l[j]]
		if (a[1] > q[1]) != (b[1] > q[1]) && q[0] < (b[0]-a[0])*(q[1]-a[1])/(b[1]-a[1])+a[0] {
			in = !in
		}
	}
	return in
}

// ccw returns outline l wound counter-clockwise, or clockwise.
func ccw(pts [][2]float64, l []int, counter bool) []int {
	if (loopArea(pts, l) > 0) == counter {
		return l
	}
	r := slices.Clone(l)
	slices.Reverse(r)
	return r
}

// constrainedDelaunay triangulates outline outer, counter-clockwise, less holes, clockwise, with every outline edge kept: ear clipping, then flipping each other edge whose quad's far point lies inside the circle through a triangle, until none does. The triangles run counter-clockwise.
func constrainedDelaunay(pts [][2]float64, outer []int, holes [][]int) ([][3]int, error) {
	vec := func(l []int) []math2d.Vec2 {
		out := make([]math2d.Vec2, len(l))
		for i, p := range l {
			out[i] = math2d.Vec2{X: float32(pts[p][0]), Y: float32(pts[p][1])}
		}
		return out
	}
	lookup := map[math2d.Vec2]int{}
	fixed := map[[2]int]bool{}
	for _, l := range append([][]int{outer}, holes...) {
		for i, p := range l {
			v := math2d.Vec2{X: float32(pts[p][0]), Y: float32(pts[p][1])}
			if _, ok := lookup[v]; !ok {
				lookup[v] = p
			}
			q := l[(i+1)%len(l)]
			fixed[[2]int{min(p, q), max(p, q)}] = true
		}
	}
	var hv [][]math2d.Vec2
	for _, h := range holes {
		hv = append(hv, vec(h))
	}
	verts, tris, err := math2d.TriangulatePolygon(vec(outer), hv)
	if err != nil {
		return nil, err
	}
	out := make([][3]int, len(tris))
	for i, t := range tris {
		for c := range 3 {
			p, ok := lookup[verts[t[c]]]
			if !ok {
				return nil, errors.New("the triangulator moved a point")
			}
			out[i][c] = p
		}
	}
	incircle := func(a, b, c, d int) bool {
		ax, ay := pts[a][0]-pts[d][0], pts[a][1]-pts[d][1]
		bx, by := pts[b][0]-pts[d][0], pts[b][1]-pts[d][1]
		cx, cy := pts[c][0]-pts[d][0], pts[c][1]-pts[d][1]
		det := (ax*ax+ay*ay)*(bx*cy-cx*by) - (bx*bx+by*by)*(ax*cy-cx*ay) + (cx*cx+cy*cy)*(ax*by-bx*ay)
		return det > 1e-12
	}
	orient := func(a, b, c int) float64 {
		return (pts[b][0]-pts[a][0])*(pts[c][1]-pts[a][1]) - (pts[b][1]-pts[a][1])*(pts[c][0]-pts[a][0])
	}
	// Lawson's flips: each edge not fixed is checked once queued, and the four outer edges of a flipped quad are queued again.
	type side struct{ tri, at int }
	edgeOf := map[[2]int][]side{}
	key := func(a, b int) [2]int { return [2]int{min(a, b), max(a, b)} }
	for ti, t := range out {
		for c := range 3 {
			k := key(t[c], t[(c+1)%3])
			edgeOf[k] = append(edgeOf[k], side{ti, c})
		}
	}
	queue := make([][2]int, 0, len(edgeOf))
	queued := map[[2]int]bool{}
	for k := range edgeOf {
		if !fixed[k] {
			queue = append(queue, k)
			queued[k] = true
		}
	}
	slices.SortFunc(queue, func(p, q [2]int) int {
		if p[0] != q[0] {
			return p[0] - q[0]
		}
		return p[1] - q[1]
	})
	replace := func(k [2]int, from, to side) {
		for i, s := range edgeOf[k] {
			if s == from {
				edgeOf[k][i] = to
			}
		}
	}
	for steps := 0; len(queue) > 0; steps++ {
		if steps > 64*len(out)*len(out)+64 {
			return nil, errors.New("its triangulation did not settle")
		}
		k := queue[0]
		queue = queue[1:]
		queued[k] = false
		sides := edgeOf[k]
		if len(sides) != 2 {
			continue
		}
		ti, c := sides[0].tri, sides[0].at
		t := out[ti]
		a, b, d := t[c], t[(c+1)%3], t[(c+2)%3]
		u := out[sides[1].tri]
		e := u[(sides[1].at+2)%3]
		if !incircle(a, b, d, e) || orient(e, d, a) <= 0 || orient(d, e, b) <= 0 {
			continue
		}
		to := sides[1].tri
		// Before: ti = (a, b, d), to = (b, a, e). After: ti = (d, a, e), to = (e, b, d).
		delete(edgeOf, k)
		replace(key(d, a), side{ti, (c + 2) % 3}, side{ti, 0})
		replace(key(a, e), side{to, (sides[1].at + 1) % 3}, side{ti, 1})
		replace(key(e, b), side{to, (sides[1].at + 2) % 3}, side{to, 0})
		replace(key(b, d), side{ti, (c + 1) % 3}, side{to, 1})
		out[ti], out[to] = [3]int{d, a, e}, [3]int{e, b, d}
		edgeOf[key(e, d)] = []side{{ti, 2}, {to, 2}}
		for _, q := range [][2]int{key(d, a), key(a, e), key(e, b), key(b, d)} {
			if !fixed[q] && !queued[q] {
				queue = append(queue, q)
				queued[q] = true
			}
		}
	}
	return out, nil
}

// mergeFaces merges triangles tris of an area with outline outer and holes across their edges inside it, shortest edge first, as Blender does, each merge kept while the merged face's outline passes no point twice.
func mergeFaces(pts [][2]float64, tris [][3]int, outer []int, holes [][]int) [][]int {
	fixed := map[[2]int]bool{}
	for _, l := range append([][]int{outer}, holes...) {
		for i, p := range l {
			q := l[(i+1)%len(l)]
			fixed[[2]int{min(p, q), max(p, q)}] = true
		}
	}
	faces := make([][]int, len(tris))
	var edges [][2]int
	seen := map[[2]int]bool{}
	for i, t := range tris {
		faces[i] = t[:]
		for k, p := range t {
			e := [2]int{min(p, t[(k+1)%3]), max(p, t[(k+1)%3])}
			if !fixed[e] && !seen[e] {
				seen[e] = true
				edges = append(edges, e)
			}
		}
	}
	length := func(e [2]int) float64 { return math.Hypot(pts[e[0]][0]-pts[e[1]][0], pts[e[0]][1]-pts[e[1]][1]) }
	slices.SortStableFunc(edges, func(a, b [2]int) int { return cmp.Compare(length(a), length(b)) })
	for _, e := range edges {
		ia, ib := -1, -1
		for i, f := range faces {
			if j := slices.Index(f, e[0]); j >= 0 && f[(j+1)%len(f)] == e[1] {
				ia = i
			} else if j >= 0 && f[(j+len(f)-1)%len(f)] == e[1] {
				ib = i
			}
		}
		if ia < 0 || ib < 0 || ia == ib {
			continue
		}
		if f, ok := joinFaces(faces[ia], faces[ib], e[0], e[1]); ok {
			faces[ia] = f
			faces = slices.Delete(faces, ib, ib+1)
		}
	}
	return faces
}

// joinFaces joins face a, which runs from p to q, and face b, which runs from q to p, across that edge, when the joined outline passes no point twice.
func joinFaces(a, b []int, p, q int) ([]int, bool) {
	i, j := slices.Index(a, p), slices.Index(b, q)
	// The joined face runs from q round a to p, then on round b from p to q.
	var out []int
	for k := range len(a) {
		out = append(out, a[(i+1+k)%len(a)])
	}
	for k := 2; k < len(b); k++ {
		out = append(out, b[(j+k)%len(b)])
	}
	seen := map[int]bool{}
	for _, v := range out {
		if seen[v] {
			return nil, false
		}
		seen[v] = true
	}
	return out, true
}
