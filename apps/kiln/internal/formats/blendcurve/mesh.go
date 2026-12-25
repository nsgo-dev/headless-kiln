package blendcurve

import (
	"errors"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math2d"
)

// Mesh is the mesh Blender evaluates for a curve or surface: positions, faces as runs of corners, the edges of a wire, which a mesh of faces alone leaves out, and per face its material slot and flat shading, with Blender's generated UV map per corner.
type Mesh struct {
	Positions     [][3]float32
	FaceOffsets   []int32
	CornerVerts   []int32
	Edges         [][2]int32
	SharpFaces    []bool
	MaterialIndex []int32
	UV            [][2]float32
}

// Faces is the face count.
func (m *Mesh) Faces() int { return max(0, len(m.FaceOffsets)-1) }

func (m *Mesh) vertex(p Vec3) int32 {
	m.Positions = append(m.Positions, [3]float32{float32(p[0]), float32(p[1]), float32(p[2])})
	return int32(len(m.Positions) - 1)
}

func (m *Mesh) face(verts []int32, uv [][2]float64, sharp bool, mat int) {
	if len(m.FaceOffsets) == 0 {
		m.FaceOffsets = append(m.FaceOffsets, 0)
	}
	m.CornerVerts = append(m.CornerVerts, verts...)
	for _, t := range uv {
		m.UV = append(m.UV, [2]float32{float32(t[0]), float32(t[1])})
	}
	m.FaceOffsets = append(m.FaceOffsets, int32(len(m.CornerVerts)))
	m.SharpFaces = append(m.SharpFaces, sharp)
	m.MaterialIndex = append(m.MaterialIndex, int32(mat))
}

// ErrFill is returned, wrapped, when a 2D curve's filled faces could not be triangulated; the mesh is returned without them.
var ErrFill = errors.New("blendcurve: fill could not be triangulated")

// Mesh returns the mesh Blender evaluates for the curve: a wire of its evaluated points when it has neither bevel, extrude nor 2D fill, else its bevel sweep with caps and fills. The error, wrapping ErrFill, reports fill faces left out.
func (c *Curve) Mesh() (*Mesh, error) {
	prof := c.profile()
	fill := !c.ThreeD && (c.Front || c.Back)
	if prof == nil {
		if fill {
			return c.flatFill()
		}
		return c.wire(), nil
	}
	paths := c.Paths()
	m := &Mesh{}
	type pending struct {
		verts []Vec3
		tris  [][3]int
		mat   int
		sharp bool
	}
	// The 2D fills come first, the front before the back, then the caps, the last spline's first and each spline's end cap before its start cap, then the swept surfaces spline by spline.
	var caps []pending
	var ferr error
	if fill {
		var polys [][]Vec3
		var keys []fillKey
		var reversed []bool
		for _, side := range []bool{true, false} {
			if (side && !c.Front) || (!side && !c.Back) {
				continue
			}
			polys, keys, reversed = polys[:0], keys[:0], reversed[:0]
			for pi := range paths {
				p := &paths[pi]
				if !p.Cyclic || len(p.Points) < 3 {
					continue
				}
				pts := prof[0].Points
				q := pts[0]
				if side {
					q = pts[len(pts)-1]
				}
				poly := make([]Vec3, len(p.Points))
				for i := range p.Points {
					poly[i] = c.place(&p.Points[i], q, c.scaleAt(p, i))
				}
				polys = append(polys, poly)
				keys = append(keys, fillKey{c.Splines[p.Spline].Material, c.Splines[p.Spline].FillGroup})
				reversed = append(reversed, p.reversed)
			}
			// Each material's and fill group's outlines are filled on their own, a hole cut only from an outline of the same.
			for _, g := range fillGroups(keys) {
				var group [][]Vec3
				var back []bool
				for _, i := range g.of {
					group = append(group, polys[i])
					back = append(back, reversed[i])
				}
				verts, tris, err := c.fillPolygons(group, back, side)
				if err != nil {
					ferr = err
					continue
				}
				caps = append(caps, pending{verts: verts, tris: tris, mat: g.mat, sharp: true})
			}
		}
	}
	var capList []pending
	for pi := range paths {
		p := &paths[pi]
		s := &c.Splines[p.Spline]
		if !c.FillCaps || p.Cyclic || len(p.Points) < 2 {
			continue
		}
		for _, o := range prof {
			if len(o.Points) < 3 {
				continue
			}
			tris := triangulateOutline(o.Points)
			ring := func(i int) []Vec3 {
				out := make([]Vec3, len(o.Points))
				f := c.scaleAt(p, i)
				for k, q := range o.Points {
					out[k] = c.place(&p.Points[i], q, f)
				}
				return out
			}
			flipped := make([][3]int, len(tris))
			for t, tri := range tris {
				flipped[t] = [3]int{tri[0], tri[2], tri[1]}
			}
			start := pending{verts: ring(0), tris: flipped, mat: s.Material, sharp: !s.Smooth}
			end := pending{verts: ring(len(p.Points) - 1), tris: tris, mat: s.Material, sharp: !s.Smooth}
			capList = append([]pending{end, start}, capList...)
		}
	}
	caps = append(caps, capList...)
	for _, cp := range caps {
		m.cap(cp.verts, cp.tris, cp.sharp, cp.mat)
	}
	for pi := range paths {
		p := &paths[pi]
		s := &c.Splines[p.Spline]
		n := len(p.Points)
		if n < 2 {
			continue
		}
		for _, o := range prof {
			nr := len(o.Points)
			if nr < 2 {
				continue
			}
			base := int32(len(m.Positions))
			for i := range n {
				f := c.scaleAt(p, i)
				for _, q := range o.Points {
					m.vertex(c.place(&p.Points[i], q, f))
				}
			}
			m.grid(base, n, nr, p.Cyclic, o.Closed, !s.Smooth, s.Material)
		}
	}
	return m, ferr
}

// grid adds the quads of a grid of rows of cols vertices from base, row after row: rows wrap round when cyclic, and each row's ends meet when closed. Each corner's UV is its row and column over their counts, a wrapped edge's at 1, as Blender's are.
func (m *Mesh) grid(base int32, rows, cols int, cyclic, closed, sharp bool, mat int) {
	segs, uden := rows-1, float64(rows-1)
	if cyclic {
		segs, uden = rows, float64(rows)
	}
	k0, vden := 1, float64(cols-1)
	if closed {
		k0, vden = 0, float64(cols)
	}
	at := func(i, k int) int32 { return base + int32((i%rows)*cols+(k%cols)) }
	for i := range segs {
		for k := k0; k < cols; k++ {
			kk, kp := k, k-1
			if kp < 0 {
				kk, kp = cols, cols-1
			}
			u0, u1 := float64(i)/uden, float64(i+1)/uden
			v0, v1 := float64(kk)/vden, float64(kp)/vden
			m.face([]int32{at(i, kk), at(i+1, kk), at(i+1, kp), at(i, kp)}, [][2]float64{{u0, v0}, {u1, v0}, {u1, v1}, {u0, v1}}, sharp, mat)
		}
	}
}

// flatFill returns a 2D curve filled without bevel or extrude, as Blender's curve geometry fills it: faces up over the evaluated points of its closed splines, one fill per material and fill group, then the splines that enclose nothing, open or of two points, as wires.
func (c *Curve) flatFill() (*Mesh, error) {
	m := &Mesh{}
	var polys [][]Vec3
	var keys []fillKey
	var wires [][]Sample
	for si := range c.Splines {
		s := &c.Splines[si]
		pts := s.Evaluate()
		if !s.U.Cyclic || len(pts) < 3 {
			if len(pts) > 1 {
				wires = append(wires, pts)
			}
			continue
		}
		poly := make([]Vec3, len(pts))
		for i, p := range pts {
			poly[i] = p.Pos
		}
		polys = append(polys, poly)
		keys = append(keys, fillKey{s.Material, s.FillGroup})
	}
	var ferr error
	for _, g := range fillGroups(keys) {
		var group [][]Vec3
		for _, i := range g.of {
			group = append(group, polys[i])
		}
		verts, tris, err := c.fillPolygons(group, nil, true)
		if err != nil {
			ferr = err
			continue
		}
		m.cap(verts, tris, true, g.mat)
	}
	if len(wires) > 0 {
		m.faceEdges()
	}
	for _, pts := range wires {
		m.wire(pts, false)
	}
	return m, ferr
}

// fillKey is what keeps fills apart: a spline's material and fill group.
type fillKey struct{ mat, group int }

type fillGroup struct {
	mat int
	of  []int
}

// fillGroups groups the indices of keys by material and fill group, in the order each first appears.
func fillGroups(keys []fillKey) []fillGroup {
	var out []fillGroup
	at := map[fillKey]int{}
	for i, m := range keys {
		k, ok := at[m]
		if !ok {
			k = len(out)
			at[m] = k
			out = append(out, fillGroup{mat: m.mat})
		}
		out[k].of = append(out[k].of, i)
	}
	return out
}

// cap adds a fill or cap: its own copy of its points and its triangles, flat or smooth, each corner's U its point's place along the outline.
func (m *Mesh) cap(verts []Vec3, tris [][3]int, sharp bool, mat int) {
	base := int32(len(m.Positions))
	for _, v := range verts {
		m.vertex(v)
	}
	den := float64(max(1, len(verts)-1))
	for _, t := range tris {
		m.face([]int32{base + int32(t[0]), base + int32(t[1]), base + int32(t[2])}, [][2]float64{{float64(t[0]) / den, 0}, {float64(t[1]) / den, 0}, {float64(t[2]) / den, 0}}, sharp, mat)
	}
}

// faceEdges adds the edges of m's faces, each once, in the order they first appear.
func (m *Mesh) faceEdges() {
	seen := map[[2]int32]bool{}
	for f := range m.Faces() {
		cs := m.CornerVerts[m.FaceOffsets[f]:m.FaceOffsets[f+1]]
		for i, a := range cs {
			b := cs[(i+1)%len(cs)]
			if k := [2]int32{min(a, b), max(a, b)}; !seen[k] {
				seen[k] = true
				m.Edges = append(m.Edges, [2]int32{a, b})
			}
		}
	}
}

// wire returns the curve as Blender's curve geometry evaluates it without a surface: each spline's evaluated points joined by edges.
func (c *Curve) wire() *Mesh {
	m := &Mesh{}
	for si := range c.Splines {
		m.wire(c.Splines[si].Evaluate(), c.Splines[si].U.Cyclic)
	}
	return m
}

// wire adds the evaluated points pts of a spline joined by edges.
func (m *Mesh) wire(pts []Sample, cyclic bool) {
	base, n := int32(len(m.Positions)), int32(len(pts))
	for _, p := range pts {
		m.vertex(p.Pos)
	}
	for i := int32(0); i+1 < n; i++ {
		m.Edges = append(m.Edges, [2]int32{base + i, base + i + 1})
	}
	if cyclic && n > 2 {
		m.Edges = append(m.Edges, [2]int32{base + n - 1, base})
	}
}

// triangulateOutline splits a closed profile outline into triangles wound as it is.
func triangulateOutline(pts [][2]float64) [][3]int {
	tris, err := fillIndices([][][2]float64{pts})
	if err != nil {
		var out [][3]int
		for k := 1; k+1 < len(pts); k++ {
			out = append(out, [3]int{0, k, k + 1})
		}
		return out
	}
	return tris
}

// fillPolygons triangulates the closed 2D outlines of a fill by the curve's fill solver and rule, its faces facing up for the front and down for the back: with the Sweep Line solver, holes cut where an outline lies inside another; with CDT, by FillLoops. reversed marks the outlines turned round from their splines' way, which CDT's Non-Zero rule winds back. It returns the outlines' points one after another, then the points where they cross, and the triangles over them.
func (c *Curve) fillPolygons(polys [][]Vec3, reversed []bool, up bool) ([]Vec3, [][3]int, error) {
	var verts []Vec3
	var flat [][][2]float64
	for _, p := range polys {
		verts = append(verts, p...)
		q := make([][2]float64, len(p))
		for i, v := range p {
			q[i] = [2]float64{v[0], v[1]}
		}
		flat = append(flat, q)
	}
	var tris [][3]int
	var err error
	if c.CDT {
		tris, verts, err = cdtFill(verts, flat, reversed, c.NonZero)
	} else {
		tris, err = fillIndices(flat)
	}
	if err != nil {
		return nil, nil, err
	}
	if !up {
		for i, t := range tris {
			tris[i] = [3]int{t[0], t[2], t[1]}
		}
	}
	return verts, tris, nil
}

// cdtFill triangulates outlines flat, whose points one after another are verts, by FillLoops and the Non-Zero or else Even-Odd fill rule, an outline reversed winding the other way round, returning the triangles and verts with the points where the outlines cross after them.
func cdtFill(verts []Vec3, flat [][][2]float64, reversed []bool, nonZero bool) ([][3]int, []Vec3, error) {
	var pts [][2]float64
	var loops [][]int
	for k, q := range flat {
		l := make([]int, len(q))
		for i := range q {
			l[i] = len(pts) + i
		}
		if k < len(reversed) && reversed[k] {
			slices.Reverse(l)
		}
		pts = append(pts, q...)
		loops = append(loops, l)
	}
	faces, cross, err := FillLoops(pts, loops, nonZero, false)
	if err != nil {
		return nil, nil, errors.Join(ErrFill, err)
	}
	for _, x := range cross {
		a, b := verts[x.A], verts[x.B]
		verts = append(verts, Vec3{a[0] + (b[0]-a[0])*x.T, a[1] + (b[1]-a[1])*x.T, a[2] + (b[2]-a[2])*x.T})
	}
	tris := make([][3]int, len(faces))
	for i, f := range faces {
		tris[i] = [3]int{f[0], f[1], f[2]}
	}
	return tris, verts, nil
}

// fillIndices triangulates outlines in their plane, each outline at an even depth of nesting with the outlines directly inside it as holes, wound counter-clockwise; triangles index the outlines' points one after another.
func fillIndices(polys [][][2]float64) ([][3]int, error) {
	offs := make([]int, len(polys)+1)
	for i, p := range polys {
		offs[i+1] = offs[i] + len(p)
	}
	contains := func(a, b int) bool {
		q := polys[b][0]
		in := false
		pa := polys[a]
		for i, j := 0, len(pa)-1; i < len(pa); j, i = i, i+1 {
			if (pa[i][1] > q[1]) != (pa[j][1] > q[1]) && q[0] < (pa[j][0]-pa[i][0])*(q[1]-pa[i][1])/(pa[j][1]-pa[i][1])+pa[i][0] {
				in = !in
			}
		}
		return in
	}
	depth := make([]int, len(polys))
	parent := make([]int, len(polys))
	for i := range polys {
		parent[i] = -1
		for j := range polys {
			if i != j && contains(j, i) {
				depth[i]++
			}
		}
	}
	for i := range polys {
		if depth[i]%2 == 0 {
			continue
		}
		for j := range polys {
			if i != j && depth[j] == depth[i]-1 && contains(j, i) {
				parent[i] = j
			}
		}
	}
	var out [][3]int
	for i := range polys {
		if depth[i]%2 != 0 {
			continue
		}
		var holes [][]math2d.Vec2
		var holeIdx []int
		for j := range polys {
			if parent[j] == i {
				holes = append(holes, toVec2(polys[j]))
				holeIdx = append(holeIdx, j)
			}
		}
		vs, tris, err := math2d.TriangulatePolygon(toVec2(polys[i]), holes)
		if err != nil {
			return nil, errors.Join(ErrFill, err)
		}
		// Map the triangulator's vertices back to the outlines' points: they keep their values, in each outline's order or its reverse.
		lookup := map[math2d.Vec2]int{}
		for _, j := range append([]int{i}, holeIdx...) {
			for k, p := range toVec2(polys[j]) {
				if _, ok := lookup[p]; !ok {
					lookup[p] = offs[j] + k
				}
			}
		}
		for _, t := range tris {
			var tri [3]int
			for k, vi := range t {
				idx, ok := lookup[vs[vi]]
				if !ok {
					return nil, ErrFill
				}
				tri[k] = idx
			}
			out = append(out, tri)
		}
	}
	return out, nil
}

func toVec2(p [][2]float64) []math2d.Vec2 {
	out := make([]math2d.Vec2, len(p))
	for i, q := range p {
		out[i] = math2d.Vec2{X: float32(q[0]), Y: float32(q[1])}
	}
	return out
}
