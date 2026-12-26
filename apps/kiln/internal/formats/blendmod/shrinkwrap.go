package blendmod

import (
	"errors"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The Shrinkwrap wrap methods, options, wrap modes and projection axes.
const (
	shrinkNearestSurface = 0
	shrinkProject        = 1
	shrinkNearestVertex  = 2

	shrinkPositive     = 1
	shrinkNegative     = 2
	shrinkCullFront    = 8
	shrinkCullBack     = 16
	shrinkInvertGroup  = 64
	shrinkInvertCull   = 128
	shrinkOnSurface    = 0
	shrinkInside       = 1
	shrinkOutside      = 2
	shrinkOutsideSurf  = 3
	shrinkAboveSurface = 4
)

// Shrinkwrap is the Shrinkwrap modifier, as Blender's evaluated meshes show it, in the target's space against the triangles Blender draws the target's faces with. Nearest Vertex takes the closest target vertex, Nearest Surface Point the closest point of the target's surface, Target Normal Project the closest point whose interpolated vertex normal points at the vertex (see targetNormal); Project casts a line from the vertex along the chosen axes of the object, combined into one direction, or along its normal with none, and takes the closest hit forwards or backwards as the directions allow, skipping faces culled as seen along each way (the backward way culling the other side with Invert Cull) and hits farther than the limit, and the auxiliary target's triangles count as the target's. A vertex with no hit stays put. On Surface puts it at the hit point moved the offset towards where it was; Outside Surface the offset to the outside of the hit face; Inside and Outside leave a vertex already the offset inside or outside of it, and put the others the offset inside or outside; Above Surface moves it from the hit point the offset along the target's vertex normals interpolated there when every face of the target is flat-shaded, and along the normal of the face it hit when any is smooth, sharp edges or not, whichever the method. The vertex group weight blends each vertex between where it was and where it goes.
func Shrinkwrap(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	return Wrap(o, m, ShrinkwrapSettings{
		Target: md.Objects["target"], Aux: md.Objects["auxTarget"], Read: md.ReadMesh,
		Kind: v.Int("shrinkType"), Opts: v.Int("shrinkOpts"), Mode: v.Int("shrinkMode"), Axis: v.Int("projAxis"), Subsurf: v.Int("subsurfLevels"),
		Offset: v.Float("keepDist"), Limit: v.Float("projLimit"), Group: v.String("vgroup_name"),
	})
}

// ShrinkwrapSettings are a Shrinkwrap modifier's settings, which a mesh's and a Grease Pencil object's modifiers store under different names.
type ShrinkwrapSettings struct {
	Target, Aux *blend.Object
	// Read returns the mesh of a target and whether its modifiers made it (blend.Modifier.ReadMesh).
	Read                   func(o *blend.Object) (*blend.Mesh, bool)
	Kind, Opts, Mode, Axis int64
	Subsurf                int64
	Offset, Limit          float64
	// Group is the vertex group weighting each vertex, none for every vertex fully.
	Group string
}

// Wrap moves m's vertices as a Shrinkwrap modifier with settings s on object o does.
func Wrap(o *blend.Object, m *blend.Mesh, s ShrinkwrapSettings) (*blend.Mesh, error) {
	target := s.Target
	tm, made := s.Read(target)
	if tm == nil {
		return m, nil
	}
	kind, opts, mode := s.Kind, s.Opts, s.Mode
	switch {
	case kind != shrinkNearestSurface && kind != shrinkProject && kind != shrinkNearestVertex && kind != shrinkTargetNormal:
		return nil, errors.New("an unknown wrap method is not evaluated")
	case kind == shrinkProject && s.Subsurf > 0:
		return nil, errors.New("subdivision levels on a projection are not evaluated")
	case !made && hasModifiers(target):
		return nil, errors.New("a target with modifiers of its own is not evaluated")
	}
	to, from := localTo(o, target)
	surf := newTriSurface(tm, blend.Identity())
	if am, made := s.Read(s.Aux); kind == shrinkProject && am != nil {
		if !made && hasModifiers(s.Aux) {
			return nil, errors.New("an auxiliary target with modifiers of its own is not evaluated")
		}
		auxTo, _ := localTo(s.Aux, target)
		surf.add(am, auxTo)
	}
	surf.build()
	if kind == shrinkTargetNormal {
		surf.addOpen(tm, blend.Identity())
	}
	offset := s.Offset
	weights := groupWeights(o, m, s.Group, opts&shrinkInvertGroup != 0)
	var axis [3]float64
	if kind == shrinkProject {
		ax := s.Axis
		for k := range 3 {
			if ax&(1<<k) != 0 {
				var e [3]float64
				e[k] = 1
				axis = add(axis, to.Vector(e))
			}
		}
		axis = unit(axis)
	}
	limit := math.Inf(1)
	if l := s.Limit; l > 0 {
		limit = l
	}
	var failed error
	moved := movedBy(m, func(ps [][3]float32) func(int, [3]float64) [3]float64 {
		var normals [][3]float32
		if kind == shrinkProject && axis == [3]float64{} {
			nm := *m
			nm.Positions = ps
			normals = nm.VertexNormals()
		}
		return func(i int, p [3]float64) [3]float64 {
			w := weightAt(weights, i)
			if w == 0 {
				return p
			}
			q := to.Point(p)
			var hit [3]float64
			tri := -1
			switch kind {
			case shrinkNearestVertex:
				j := surf.nearestVertex(q)
				if j < 0 {
					return p
				}
				hit = surf.verts[j]
			case shrinkNearestSurface:
				hit, tri = surf.nearest(q)
			case shrinkTargetNormal:
				var err error
				if hit, tri, err = surf.targetNormal(q); err != nil {
					if failed == nil {
						failed = err
					}
					return p
				}
			default:
				d := axis
				if d == [3]float64{} {
					d = unit(to.Vector(f64(normals[i])))
				}
				if d == [3]float64{} {
					return p
				}
				var t float64
				t, tri = surf.cast(q, d, opts, limit)
				if tri < 0 {
					return p
				}
				hit = add(q, [3]float64{t * d[0], t * d[1], t * d[2]})
			}
			r := sub(q, hit)
			dl := sqrt3(r)
			away := unit(r)
			side := 1.0
			if tri >= 0 && dot(r, surf.normal(tri)) < 0 {
				side = -1
			}
			var out [3]float64
			switch {
			case kind == shrinkNearestVertex || mode == shrinkOnSurface:
				out = add(hit, scale3(away, offset))
			case mode == shrinkInside:
				if side < 0 && dl >= offset {
					return p
				}
				out = add(hit, scale3(away, -offset*side))
			case mode == shrinkOutside:
				if side > 0 && dl >= offset {
					return p
				}
				out = add(hit, scale3(away, offset*side))
			case mode == shrinkOutsideSurf:
				out = add(hit, scale3(away, offset*side))
			default:
				out = add(hit, scale3(surf.aboveNormal(tri, hit), offset))
			}
			return lerp3(p, from.Point(out), w)
		}
	})
	if failed != nil {
		return nil, failed
	}
	return moved, nil
}

// hasModifiers says whether o has a modifier on in the viewport, which would change the surface Blender wraps to.
func hasModifiers(o *blend.Object) bool {
	return slices.ContainsFunc(o.Modifiers, func(md blend.Modifier) bool { return md.Viewport })
}

func scale3(a [3]float64, s float64) [3]float64 { return [3]float64{a[0] * s, a[1] * s, a[2] * s} }

// triSurface is a target's triangles, in the target's space, with a bounding volume hierarchy over them and over its vertices.
type triSurface struct {
	verts   [][3]float64
	vnorms  [][3]float64
	tris    [][3]int32
	tree    *bvh
	vtree   *bvh
	normals [][3]float64
	// pnormals is the normal of the face each triangle cuts, and flat says whether every face of the mesh it came from is flat-shaded.
	pnormals [][3]float64
	flat     []bool
	// open and otree are the open edges a target normal projection keeps its distance from, and a bounding volume hierarchy over them, nil for the other methods.
	open  [][2][3]float64
	otree *bvh
}

func newTriSurface(m *blend.Mesh, at blend.Mat4) *triSurface {
	s := &triSurface{}
	s.add(m, at)
	return s
}

// add adds m's vertices and triangles, moved by at.
func (s *triSurface) add(m *blend.Mesh, at blend.Mat4) {
	base := int32(len(s.verts))
	vn := m.VertexNormals()
	for i, p := range m.Positions {
		s.verts = append(s.verts, at.Point(f64(p)))
		var n [3]float64
		if i < len(vn) {
			n = unit(at.Normal(f64(vn[i])))
		}
		s.vnorms = append(s.vnorms, n)
	}
	fn := m.FaceNormals()
	flat := len(m.SharpFaces) > 0 && !slices.Contains(m.SharpFaces, false)
	for f := range m.Faces() {
		pn := unit(at.Normal(f64(fn[f])))
		for _, t := range m.Triangles(f) {
			s.tris = append(s.tris, [3]int32{base + m.CornerVerts[t[0]], base + m.CornerVerts[t[1]], base + m.CornerVerts[t[2]]})
			s.pnormals = append(s.pnormals, pn)
			s.flat = append(s.flat, flat)
		}
	}
}

func (s *triSurface) build() {
	s.normals = make([][3]float64, len(s.tris))
	boxes := make([][2][3]float64, len(s.tris))
	for i, t := range s.tris {
		a, b, c := s.verts[t[0]], s.verts[t[1]], s.verts[t[2]]
		s.normals[i] = unit(cross(sub(b, a), sub(c, a)))
		boxes[i] = [2][3]float64{a, a}
		for _, p := range [2][3]float64{b, c} {
			for k := range 3 {
				boxes[i][0][k] = min(boxes[i][0][k], p[k])
				boxes[i][1][k] = max(boxes[i][1][k], p[k])
			}
		}
	}
	s.tree = newBVH(boxes)
	vboxes := make([][2][3]float64, len(s.verts))
	for i, p := range s.verts {
		vboxes[i] = [2][3]float64{p, p}
	}
	s.vtree = newBVH(vboxes)
}

func (s *triSurface) normal(tri int) [3]float64 { return s.normals[tri] }

// smoothNormal interpolates the vertex normals of triangle tri at p.
func (s *triSurface) smoothNormal(tri int, p [3]float64) [3]float64 {
	if tri < 0 {
		return [3]float64{}
	}
	t := s.tris[tri]
	u := barycentric(p, s.verts[t[0]], s.verts[t[1]], s.verts[t[2]])
	var n [3]float64
	for k := range 3 {
		n = add(n, scale3(s.vnorms[t[k]], u[k]))
	}
	return unit(n)
}

// aboveNormal returns the direction Above Surface moves a vertex from point p of triangle tri: the vertex normals interpolated at p on a target all of whose faces are flat, and the normal of tri's face on any other, as Blender's evaluated meshes show it for every method (the inverse of what the faces' shading would suggest).
func (s *triSurface) aboveNormal(tri int, p [3]float64) [3]float64 {
	if tri < 0 {
		return [3]float64{}
	}
	if s.flat[tri] {
		return s.smoothNormal(tri, p)
	}
	return s.pnormals[tri]
}

// nearestVertex returns the vertex closest to p, -1 for none.
func (s *triSurface) nearestVertex(p [3]float64) int {
	best, at := math.Inf(1), -1
	s.vtree.nearest(p, func(i int) float64 {
		d := dist(p, s.verts[i])
		if d < best {
			best, at = d, i
		}
		return best
	})
	return at
}

// nearest returns the point of the surface closest to p and its triangle, -1 for an empty surface.
func (s *triSurface) nearest(p [3]float64) ([3]float64, int) {
	best, at := math.Inf(1), -1
	var hit [3]float64
	s.tree.nearest(p, func(i int) float64 {
		t := s.tris[i]
		q := closestOnTriangle(p, s.verts[t[0]], s.verts[t[1]], s.verts[t[2]])
		if d := dist(p, q); d < best {
			best, at, hit = d, i, q
		}
		return best
	})
	return hit, at
}

// cast returns the hit closest to o along the line through it in direction d, as the parameter along d and its triangle (-1 for none), allowing the forward and backward ways, culling and limit opts and limit ask for.
func (s *triSurface) cast(o, d [3]float64, opts int64, limit float64) (float64, int) {
	lo, hi := -limit, limit
	if opts&shrinkNegative == 0 {
		lo = 0
	}
	if opts&shrinkPositive == 0 {
		hi = 0
	}
	if opts&(shrinkNegative|shrinkPositive) == 0 {
		return 0, -1
	}
	best, at := math.Inf(1), -1
	s.tree.ray(o, d, lo, hi, func(i int) float64 {
		t := s.tris[i]
		x, ok := rayTriangle(o, d, s.verts[t[0]], s.verts[t[1]], s.verts[t[2]])
		if !ok || x < lo || x > hi || math.Abs(x) >= best {
			return best
		}
		front := dot(s.normals[i], d)*math.Copysign(1, x) < 0
		cullFront, cullBack := opts&shrinkCullFront != 0, opts&shrinkCullBack != 0
		if x < 0 && opts&shrinkInvertCull != 0 {
			cullFront, cullBack = cullBack, cullFront
		}
		if (cullFront && front) || (cullBack && !front) {
			return best
		}
		best, at = math.Abs(x), i
		return best
	})
	if at < 0 {
		return 0, -1
	}
	t := s.tris[at]
	x, _ := rayTriangle(o, d, s.verts[t[0]], s.verts[t[1]], s.verts[t[2]])
	return x, at
}

// rayTriangle returns where the line o + x·d crosses triangle abc, for any sign of x.
func rayTriangle(o, d, a, b, c [3]float64) (float64, bool) {
	e1, e2 := sub(b, a), sub(c, a)
	pv := cross(d, e2)
	det := dot(e1, pv)
	if math.Abs(det) < 1e-14 {
		return 0, false
	}
	inv := 1 / det
	tv := sub(o, a)
	u := dot(tv, pv) * inv
	if u < 0 || u > 1 {
		return 0, false
	}
	qv := cross(tv, e1)
	w := dot(d, qv) * inv
	if w < 0 || u+w > 1 {
		return 0, false
	}
	return dot(e2, qv) * inv, true
}

// closestOnTriangle returns the point of triangle abc closest to p.
func closestOnTriangle(p, a, b, c [3]float64) [3]float64 {
	ab, ac, ap := sub(b, a), sub(c, a), sub(p, a)
	d1, d2 := dot(ab, ap), dot(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return a
	}
	bp := sub(p, b)
	d3, d4 := dot(ab, bp), dot(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return b
	}
	if vc := d1*d4 - d3*d2; vc <= 0 && d1 >= 0 && d3 <= 0 {
		return add(a, scale3(ab, d1/(d1-d3)))
	}
	cp := sub(p, c)
	d5, d6 := dot(ab, cp), dot(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return c
	}
	if vb := d5*d2 - d1*d6; vb <= 0 && d2 >= 0 && d6 <= 0 {
		return add(a, scale3(ac, d2/(d2-d6)))
	}
	if va := d3*d6 - d5*d4; va <= 0 && d4-d3 >= 0 && d5-d6 >= 0 {
		return add(b, scale3(sub(c, b), (d4-d3)/((d4-d3)+(d5-d6))))
	}
	va, vb, vc := d3*d6-d5*d4, d5*d2-d1*d6, d1*d4-d3*d2
	den := 1 / (va + vb + vc)
	return add(a, add(scale3(ab, vb*den), scale3(ac, vc*den)))
}

// barycentric returns p's weights in triangle abc.
func barycentric(p, a, b, c [3]float64) [3]float64 {
	v0, v1, v2 := sub(b, a), sub(c, a), sub(p, a)
	d00, d01, d11, d20, d21 := dot(v0, v0), dot(v0, v1), dot(v1, v1), dot(v2, v0), dot(v2, v1)
	den := d00*d11 - d01*d01
	if den == 0 {
		return [3]float64{1, 0, 0}
	}
	v := (d11*d20 - d01*d21) / den
	w := (d00*d21 - d01*d20) / den
	return [3]float64{1 - v - w, v, w}
}

// bvh is a bounding volume hierarchy over boxes, each leaf holding a few of their indices.
type bvh struct {
	boxes [][2][3]float64
	nodes []bvhNode
	items []int
}

type bvhNode struct {
	box         [2][3]float64
	left, right int
	start, n    int
}

func newBVH(boxes [][2][3]float64) *bvh {
	b := &bvh{boxes: boxes, items: make([]int, len(boxes))}
	for i := range b.items {
		b.items[i] = i
	}
	if len(boxes) > 0 {
		b.build(0, len(boxes))
	}
	return b
}

func (b *bvh) build(start, n int) int {
	box := [2][3]float64{{math.Inf(1), math.Inf(1), math.Inf(1)}, {math.Inf(-1), math.Inf(-1), math.Inf(-1)}}
	for _, i := range b.items[start : start+n] {
		for k := range 3 {
			box[0][k] = min(box[0][k], b.boxes[i][0][k])
			box[1][k] = max(box[1][k], b.boxes[i][1][k])
		}
	}
	id := len(b.nodes)
	b.nodes = append(b.nodes, bvhNode{box: box, left: -1, right: -1, start: start, n: n})
	if n <= 4 {
		return id
	}
	axis := 0
	for k := 1; k < 3; k++ {
		if box[1][k]-box[0][k] > box[1][axis]-box[0][axis] {
			axis = k
		}
	}
	part := b.items[start : start+n]
	slices.SortFunc(part, func(x, y int) int {
		cx := b.boxes[x][0][axis] + b.boxes[x][1][axis]
		cy := b.boxes[y][0][axis] + b.boxes[y][1][axis]
		switch {
		case cx < cy:
			return -1
		case cx > cy:
			return 1
		}
		return x - y
	})
	half := n / 2
	l := b.build(start, half)
	r := b.build(start+half, n-half)
	b.nodes[id].left, b.nodes[id].right = l, r
	return id
}

// nearest visits the items whose boxes may lie within the distance visit last returned of p, nearest boxes first; visit returns the best distance found so far.
func (b *bvh) nearest(p [3]float64, visit func(i int) float64) {
	if len(b.nodes) == 0 {
		return
	}
	best := math.Inf(1)
	var walk func(id int)
	walk = func(id int) {
		nd := &b.nodes[id]
		if boxDistance(p, nd.box) > best {
			return
		}
		if nd.left < 0 {
			for _, i := range b.items[nd.start : nd.start+nd.n] {
				best = visit(i)
			}
			return
		}
		l, r := nd.left, nd.right
		if boxDistance(p, b.nodes[r].box) < boxDistance(p, b.nodes[l].box) {
			l, r = r, l
		}
		walk(l)
		walk(r)
	}
	walk(0)
}

// ray visits the items whose boxes the line o + x·d crosses for x in [lo, hi] within the distance from o visit last returned.
func (b *bvh) ray(o, d [3]float64, lo, hi float64, visit func(i int) float64) {
	if len(b.nodes) == 0 {
		return
	}
	best := math.Inf(1)
	var walk func(id int)
	walk = func(id int) {
		nd := &b.nodes[id]
		t0, t1 := max(lo, -best), min(hi, best)
		for k := range 3 {
			if d[k] == 0 {
				if o[k] < nd.box[0][k] || o[k] > nd.box[1][k] {
					return
				}
				continue
			}
			a, c := (nd.box[0][k]-o[k])/d[k], (nd.box[1][k]-o[k])/d[k]
			if a > c {
				a, c = c, a
			}
			t0, t1 = max(t0, a), min(t1, c)
		}
		if t0 > t1+1e-9 {
			return
		}
		if nd.left < 0 {
			for _, i := range b.items[nd.start : nd.start+nd.n] {
				best = visit(i)
			}
			return
		}
		walk(nd.left)
		walk(nd.right)
	}
	walk(0)
}

func boxDistance(p [3]float64, box [2][3]float64) float64 {
	s := 0.0
	for k := range 3 {
		if p[k] < box[0][k] {
			s += (box[0][k] - p[k]) * (box[0][k] - p[k])
		} else if p[k] > box[1][k] {
			s += (p[k] - box[1][k]) * (p[k] - box[1][k])
		}
	}
	return math.Sqrt(s)
}
