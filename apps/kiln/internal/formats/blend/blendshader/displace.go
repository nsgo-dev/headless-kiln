package blendshader

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Displacement, ported from Cycles: the Displacement and Vector Displacement nodes of svm/displace.h; the bump the shader graph makes of a displacement (scene/shader_graph.cpp, bump_from_displacement), evaluated as svm_node_set_bump does and setting the shading normal before the surface is shaded; and true displacement as scene/mesh_displace.cpp applies it, each vertex moved by the displacement evaluated once at the first triangle corner that holds it (kernel/geom/shader_data.h, shader_setup_from_displace, and kernel/bake/bake.h, kernel_displace_evaluate), and the normals rebuilt from the moved triangles.

func init() {
	register(displacementNode, "ShaderNodeDisplacement")
	register(vectorDisplacementNode, "ShaderNodeVectorDisplacement")
}

// displacementNode is the Displacement node: the normal, its own or the point's, times the height above the midlevel and the scale, in world space or, for Object space, along the object-space normal moved back to world space with the object's scale.
func displacementNode(x *nc) {
	objectSpace := x.n.v.Int("custom1") == nmObject
	h, mid, scale := x.get("Height"), x.get("Midlevel"), x.get("Scale")
	n := x.point(srcNormal, "Normal")
	if objectSpace {
		x.varies()
		x.c.p.needs.mesh = true
	}
	r := x.out("Displacement")
	x.run(func(e *ectx) {
		k := (e.f(h) - e.f(mid)) * e.f(scale)
		d := e.v(n)
		if objectSpace {
			d = e.p.s.toWorld(xformVector, e.p.s.toObject(xformNormal, d).Scale(k))
		} else {
			d = d.Scale(k)
		}
		e.vals[r] = d
	})
}

// vectorDisplacementNode is the Vector Displacement node: the vector less the midlevel times the scale, in world, object or tangent space, the tangent frame being the render UV map's tangent and the object-space normal.
func vectorDisplacementNode(x *nc) {
	space := int(x.n.v.Int("custom1"))
	v, mid, scale := x.get("Vector"), x.get("Midlevel"), x.get("Scale")
	if space != nmWorld {
		x.varies()
		x.c.p.needs.mesh = true
	}
	if space == nmTangent {
		x.c.p.needs.tangent = true
		x.c.p.tangentMaps[0] = true
		x.c.p.needUV[0] = true
	}
	r := x.out("Displacement")
	x.run(func(e *ectx) {
		m := e.f(mid)
		d := e.v(v).Sub(vec{X: m, Y: m, Z: m}).Scale(e.f(scale))
		p := e.p
		if space == nmTangent {
			n := p.s.toObject(xformNormal, p.N)
			var t vec
			var sign float32 = 1
			if len(p.tan) > 0 && !isZero(p.tan[0]) {
				t, sign = p.tan[0], p.tsign[0]
			}
			b := safeNormalize(n.Cross(t)).Scale(sign)
			d = t.Scale(d.X).Add(n.Scale(d.Y)).Add(b.Scale(d.Z))
		}
		if space != nmWorld {
			d = p.s.toWorld(xformVector, d)
		}
		e.vals[r] = d
	})
}

// bumpFilterWidth is the filter width of the bump Cycles makes of a displacement, its Bump node's default.
const bumpFilterWidth = 0.1

// bumpFromDisplacement adds the step that sets the shading normal to the bump the displacement makes: its height along the normal at the point and at points shifted by the filter width, at distance and strength one.
func (c *compiler) bumpFromDisplacement() {
	p := c.p
	d := p.displace
	if !p.vary[d] {
		// A displacement that does not vary moves the surface without tilting it.
		return
	}
	be := &bumpEval{steps: c.heightSteps(d), height: d}
	p.bump = be
	p.needs.mesh = true
	x := &nc{c: c, n: c.g.output, vary: true}
	p.bumpStep = len(p.steps)
	x.run(func(e *ectx) {
		pt := e.p
		n := pt.N
		hc := e.vals[d].Dot(n)
		hx := e.shiftedVec(be, pt.shift(bumpFilterWidth, 0)).Dot(n)
		hy := e.shiftedVec(be, pt.shift(0, bumpFilterWidth)).Dot(n)
		pt.N = bumpNormal(pt, n, bumpFilterWidth, 1, 1, hc, hx, hy)
	})
}

// bumpNormal is svm_node_set_bump's perturbed normal of nin at p from the heights hc at p and hx, hy at the points shifted along the surface's two differentials by width, scaled by scale and blended in by strength.
func bumpNormal(p *point, nin vec, width, scale, strength, hc, hx, hy float32) vec {
	// The surface's differentials as Cycles' bake rebuilds them from their compact size: two perpendicular steps of that length across the geometric normal.
	a, b := makeOrthonormals(p.Ng)
	dx, dy := a.Scale(p.dP), b.Scale(p.dP)
	rx, ry := dy.Cross(nin), nin.Cross(dx)
	det := dx.Dot(rx)
	grad := rx.Scale(hx - hc).Add(ry.Scale(hy - hc))
	s := max(strength, 0)
	sign := float32(1)
	if det < 0 {
		sign = -1
	} else if det == 0 {
		sign = 0
	}
	out := safeNormalize(nin.Scale(width * float32(math.Abs(float64(det)))).Sub(grad.Scale(scale * sign)))
	if isZero(out) {
		return nin
	}
	return out.Scale(s).Add(nin.Scale(1 - s)).Normalize()
}

// shiftedVec evaluates the register be names at point q in a copy of the registers, so the values at the point itself stay as they are.
func (e *ectx) shiftedVec(be *bumpEval, q *point) vec {
	s := e.scratch[be]
	if len(s) != len(e.vals) {
		s = make([]vec, len(e.vals))
		e.scratch[be] = s
	}
	copy(s, e.vals)
	sub := &ectx{vals: s, clos: e.clos, p: q, scratch: e.scratch}
	for _, f := range be.steps {
		f(sub)
	}
	return s[be.height]
}

// Displaces reports whether the material moves the vertices of the mesh it is on: its displacement method is Displacement Only or Displacement and Bump, and a displacement reaches its output.
func (s *Shader) Displaces() bool {
	return s.p.displace >= 0 && s.Material != nil && s.Material.Displacement != blend.DisplaceBump
}

// Displaced is a mesh moved by the displacement of its materials: its positions and the corner normals Cycles shades it with.
type Displaced struct {
	Positions [][3]float32
	Normals   [][3]float32
}

// DisplaceMesh moves the vertices of the mesh surf holds by the displacement of the material of each slot, shaders[slot] (nil for none), as Cycles does before it renders or bakes: each vertex by the displacement at the first triangle corner, in face order, that holds it, among the triangles whose material displaces. It returns nil when no material displaces the mesh. surf.Slot is not used.
//
// The normals follow Cycles: for a mesh whose shading nothing splits, the vertex normals are rebuilt as the normalised sums of the moved triangles' unit normals, unless every displacing material also bumps (Displacement and Bump), which leaves them as they were; for a mesh with corner normals, each smooth corner's normal moves by how much its vertex's rebuilt normal moved, and a flat face takes its moved triangles' normals.
func DisplaceMesh(surf Surface, shaders []*Shader) *Displaced {
	m := surf.Mesh
	nSlots := max(1, surf.Slots)
	type corner struct {
		face, tri, k, slot int
	}
	var order []corner
	prepared := make([]*surface, nSlots)
	steps := make([][]func(e *ectx), nSlots)
	trueOnly := false
	for slot := range nSlots {
		if slot >= len(shaders) || shaders[slot] == nil || !shaders[slot].Displaces() {
			continue
		}
		sh := shaders[slot]
		if sh.Material.Displacement == blend.DisplaceTrue {
			trueOnly = true
		}
		sl := surf
		sl.Slot, sl.Slots = slot, nSlots
		sf := prepare(&sl, sh.p, 0)
		prepared[slot] = sf
		steps[slot] = sh.c.heightSteps(sh.p.displace)
		for ti, t := range sf.tris {
			for k := range 3 {
				order = append(order, corner{face: t.face, tri: ti, k: k, slot: slot})
			}
		}
	}
	if len(order) == 0 {
		return nil
	}
	// Cycles walks its triangles in face order, then in each face's order.
	sortCorners := func(a, b corner) int {
		if a.face != b.face {
			return a.face - b.face
		}
		if a.slot != b.slot {
			return a.slot - b.slot
		}
		if a.tri != b.tri {
			return a.tri - b.tri
		}
		return a.k - b.k
	}
	slices.SortFunc(order, sortCorners)

	pos := make([][3]float32, len(m.Positions))
	copy(pos, m.Positions)
	done := make([]bool, len(m.Positions))
	pt := &point{}
	for _, c := range order {
		sf := prepared[c.slot]
		t := sf.tris[c.tri]
		v := m.CornerVerts[t.c[c.k]]
		if done[v] {
			continue
		}
		done[v] = true
		sh := shaders[c.slot]
		var bary [3]float32
		bary[c.k] = 1
		sf.fill(pt, c.tri, bary)
		// Cycles displaces with the smooth normal at the corner, the corner's own.
		if t.c[c.k] < len(sf.Normals) {
			if n := sf.toWorld(xformNormal, vec3(sf.Normals[t.c[c.k]])); !isZero(n) {
				pt.N = n
				pt.Nobj = sf.toObject(xformNormal, n)
			}
		}
		wp := [3]vec{}
		for k, cc := range t.c {
			wp[k] = vec64(sf.world.Point(arr64(sf.pos(cc))))
		}
		pt.dP = 0.5 * (wp[0].Sub(wp[2]).Len() + wp[1].Sub(wp[2]).Len())
		e := &ectx{vals: make([]vec, len(sh.p.vals)), clos: make([]closure, len(sh.p.clos)), p: pt, scratch: map[*bumpEval][]vec{}}
		copy(e.vals, sh.p.vals)
		copy(e.clos, sh.p.clos)
		for _, f := range steps[c.slot] {
			f(e)
		}
		d := sf.toObject(xformVector, e.vals[sh.p.displace])
		if !finite(d) {
			continue
		}
		pos[v] = [3]float32{pos[v][0] + d.X, pos[v][1] + d.Y, pos[v][2] + d.Z}
	}
	return &Displaced{Positions: pos, Normals: displacedNormals(m, surf.Normals, pos, trueOnly)}
}

// displacedNormals rebuilds the corner normals of mesh m, whose corner normals were normals, for its vertices moved to pos, as scene/mesh_displace.cpp does; recompute is set when a material displaces without bumping, which is when Cycles rebuilds the vertex normals of a mesh without corner normals.
func displacedNormals(m *blend.Mesh, normals [][3]float32, pos [][3]float32, recompute bool) [][3]float32 {
	out := make([][3]float32, len(m.CornerVerts))
	copy(out, normals)
	flat := func(f int) bool { return f < len(m.SharpFaces) && m.SharpFaces[f] }
	allFlat := m.Faces() > 0
	for f := range m.Faces() {
		if !flat(f) {
			allFlat = false
			break
		}
	}
	// Blender hands Cycles corner normals when something splits the mesh's shading but not every face is flat.
	corners := m.SplitsShading() && !allFlat
	if !corners && !recompute {
		return out
	}
	type tri struct {
		c    [3]int
		face int
	}
	var tris []tri
	pts := make([][3]float64, 0, 8)
	for f := range m.Faces() {
		a, b := m.Face(f)
		if b-a < 3 {
			continue
		}
		pts = pts[:0]
		for c := a; c < b; c++ {
			p := m.Positions[m.CornerVerts[c]]
			pts = append(pts, [3]float64{float64(p[0]), float64(p[1]), float64(p[2])})
		}
		for _, t := range triangulate(pts) {
			tris = append(tris, tri{c: [3]int{a + t[0], a + t[1], a + t[2]}, face: f})
		}
	}
	faceN := func(t tri, at [][3]float32) vec {
		p0, p1, p2 := vec3(at[m.CornerVerts[t.c[0]]]), vec3(at[m.CornerVerts[t.c[1]]]), vec3(at[m.CornerVerts[t.c[2]]])
		n := p1.Sub(p0).Cross(p2.Sub(p0))
		if l := n.Len(); l > 0 {
			return n.Scale(1 / l)
		}
		return vec{X: 1}
	}
	vertexN := func(at [][3]float32) []vec {
		vn := make([]vec, len(at))
		for _, t := range tris {
			n := faceN(t, at)
			for _, c := range t.c {
				v := m.CornerVerts[c]
				vn[v] = vn[v].Add(n)
			}
		}
		for i := range vn {
			vn[i] = safeNormalize(vn[i])
		}
		return vn
	}
	post := vertexN(pos)
	if !corners {
		for _, t := range tris {
			fn := faceN(t, pos)
			for _, c := range t.c {
				n := post[m.CornerVerts[c]]
				if flat(t.face) {
					n = fn
				}
				out[c] = [3]float32{n.X, n.Y, n.Z}
			}
		}
		return out
	}
	pre := vertexN(m.Positions)
	for _, t := range tris {
		fn := faceN(t, pos)
		for _, c := range t.c {
			v := m.CornerVerts[c]
			n := fn
			if !flat(t.face) {
				n = safeNormalize(vec3(normals[c]).Add(post[v].Sub(pre[v])))
			}
			out[c] = [3]float32{n.X, n.Y, n.Z}
		}
	}
	return out
}
