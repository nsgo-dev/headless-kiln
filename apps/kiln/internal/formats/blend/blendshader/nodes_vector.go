package blendshader

import "math"

// Vector nodes, ported from Cycles' svm/mapping.h and svm/mapping_util.h, svm/vector_rotate.h, svm/vector_transform.h, the normal map of svm/tex_coord.h and the bump of svm/displace.h with the three-tap height evaluation Cycles' shader graph sets up for it (scene/shader_graph.cpp, refine_bump_nodes).

func init() {
	register(mappingNode, "ShaderNodeMapping")
	register(vectorRotate, "ShaderNodeVectorRotate")
	register(vectorTransform, "ShaderNodeVectorTransform")
	register(normalMap, "ShaderNodeNormalMap")
	register(bumpNode, "ShaderNodeBump")
}

func mappingNode(x *nc) {
	typ := x.n.v.Int("custom1")
	v, loc, rot, scale := x.get("Vector"), x.get("Location"), x.get("Rotation"), x.get("Scale")
	r := x.out("Vector")
	x.run(func(e *ectx) {
		in, l, s := e.v(v), e.v(loc), e.v(scale)
		m := eulerRows(e.v(rot))
		var out vec
		switch typ {
		case 0:
			out = rotate(m, in.Mul(s)).Add(l)
		case 1:
			d := rotateTransposed(m, in.Sub(l))
			out = vec{X: safeDiv(d.X, s.X), Y: safeDiv(d.Y, s.Y), Z: safeDiv(d.Z, s.Z)}
		case 2:
			out = rotate(m, in.Mul(s))
		case 3:
			out = safeNormalize(rotate(m, vec{X: safeDiv(in.X, s.X), Y: safeDiv(in.Y, s.Y), Z: safeDiv(in.Z, s.Z)}))
		}
		e.vals[r] = out
	})
}

func vectorRotate(x *nc) {
	typ, invert := x.n.v.Int("custom1"), x.n.v.Int("custom2") != 0
	v, center, axis, angle, rot := x.get("Vector"), x.get("Center"), x.get("Axis"), x.get("Angle"), x.get("Rotation")
	r := x.out("Vector")
	x.run(func(e *ectx) {
		in, c := e.v(v), e.v(center)
		if typ == 4 {
			m := eulerRows(e.v(rot))
			if invert {
				e.vals[r] = rotateTransposed(m, in.Sub(c)).Add(c)
			} else {
				e.vals[r] = rotate(m, in.Sub(c)).Add(c)
			}
			return
		}
		var ax vec
		switch typ {
		case 1:
			ax = vec{X: 1}
		case 2:
			ax = vec{Y: 1}
		case 3:
			ax = vec{Z: 1}
		default:
			ax = e.v(axis)
		}
		a := e.f(angle)
		if invert {
			a = -a
		}
		l := ax.Len()
		if l == 0 {
			e.vals[r] = in
			return
		}
		e.vals[r] = rotateAround(in.Sub(c), ax.Scale(1/l), a).Add(c)
	})
}

// Spaces and vector kinds of the Vector Transform node (NodeVectorTransformConvertSpace, NodeVectorTransformType).
const (
	spaceWorld  = 0
	spaceObject = 1
	spaceCamera = 2

	xformVector = 0
	xformPoint  = 1
	xformNormal = 2
)

// vectorTransform converts between world and object space by the object the surface belongs to; a bake has no camera, so camera space reads as world space.
func vectorTransform(x *nc) {
	st := x.n.v.Get("storage")
	typ, from, to := int(st.Int("type")), int(st.Int("convert_from")), int(st.Int("convert_to"))
	if from == spaceCamera || to == spaceCamera {
		x.approx("camera", "a bake has no camera; camera space reads as world space")
		if from == spaceCamera {
			from = spaceWorld
		}
		if to == spaceCamera {
			to = spaceWorld
		}
	}
	v := x.get("Vector")
	r := x.out("Vector")
	if from != to {
		x.varies()
		x.c.p.needs.mesh = true
	}
	x.run(func(e *ectx) {
		in := e.v(v)
		switch {
		case from == spaceWorld && to == spaceObject:
			in = e.p.s.toObject(typ, in)
		case from == spaceObject && to == spaceWorld:
			in = e.p.s.toWorld(typ, in)
		}
		e.vals[r] = in
	})
}

// Normal map spaces (NodeNormalMapSpace).
const (
	nmTangent       = 0
	nmObject        = 1
	nmWorld         = 2
	nmBlenderObject = 3
	nmBlenderWorld  = 4
)

func normalMap(x *nc) {
	st := x.n.v.Get("storage")
	space := int(st.Int("space"))
	uvName := st.String("uv_map")
	invertGreen := st.Int("convention") == 1
	strength, col := x.get("Strength"), x.get("Color")
	r := x.out("Normal")
	x.varies()
	x.c.p.needs.mesh = true
	ti := -1
	if space == nmTangent {
		x.c.p.needs.tangent = true
		ti = x.c.uvIndex(uvName)
		x.c.p.needUV[ti] = true
		x.c.p.tangentMaps[ti] = true
		if st.Int("base") == 1 {
			x.approx("base", "the displaced base normal is read as the undisplaced one, as no displacement is evaluated")
		}
	}
	x.run(func(e *ectx) {
		p := e.p
		c := e.v(col)
		c = vec{X: 2 * (c.X - 0.5), Y: 2 * (c.Y - 0.5), Z: 2 * (c.Z - 0.5)}
		if invertGreen {
			c.Y = -c.Y
		}
		s := e.f(strength)
		var n vec
		linear := false
		if space == nmTangent {
			if ti >= len(p.tan) || isZero(p.tan[ti]) {
				e.vals[r] = p.N
				return
			}
			t, sign, nrm := p.tan[ti], p.tsign[ti], p.Nsmooth
			c.X *= s
			c.Y *= s
			c.Z = lerp(1, c.Z, clamp01(s))
			b := nrm.Cross(t).Scale(sign)
			n = safeNormalize(t.Scale(c.X).Add(b.Scale(c.Y)).Add(nrm.Scale(c.Z)))
			n = p.s.toWorld(xformNormal, n)
		} else {
			linear = true
			if space == nmBlenderObject || space == nmBlenderWorld {
				c.Y, c.Z = -c.Y, -c.Z
			}
			n = c
			if space == nmObject || space == nmBlenderObject {
				n = p.s.toWorld(xformNormal, n)
			} else {
				n = safeNormalize(n)
			}
		}
		if linear && s != 1 {
			s = max(s, 0)
			n = safeNormalize(p.N.Add(n.Sub(p.N).Scale(s)))
		}
		if isZero(n) || !finite(n) {
			n = p.N
		}
		e.vals[r] = n
	})
}

func finite(v vec) bool {
	for _, f := range [3]float32{v.X, v.Y, v.Z} {
		if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
			return false
		}
	}
	return true
}

// bumpEval is what a Bump node needs to evaluate its height at the two points Cycles shifts the surface to: the steps the height depends on, in order, and the register holding it.
type bumpEval struct {
	steps  []func(e *ectx)
	height int32
}

// heightSteps returns the varying steps register r depends on, in program order.
func (c *compiler) heightSteps(r int32) []func(e *ectx) {
	need := map[int]bool{}
	var walk func(r int32)
	walk = func(r int32) {
		i, ok := c.wrote[r]
		if !ok || need[i] {
			return
		}
		need[i] = true
		for _, d := range c.p.steps[i].reads {
			walk(d)
		}
	}
	walk(r)
	var out []func(e *ectx)
	for i, s := range c.p.steps {
		if need[i] && s.vary {
			out = append(out, s.run)
		}
	}
	return out
}

func bumpNode(x *nc) {
	invert := x.n.v.Int("custom1") != 0
	strength, dist, fw := x.get("Strength"), x.get("Distance"), x.get("Filter Width")
	if x.n.socket("Filter Width") == nil {
		// Before Blender 4.3 the filter width was fixed at Cycles' default.
		fw = operand{kind: srcConst, k: vec{X: 0.1}, from: sockFloat, to: sockFloat}
	}
	n := x.point(srcNormal, "Normal")
	x.varies()
	x.c.p.needs.mesh = true
	var be *bumpEval
	var h operand
	if x.linked("Height") {
		h = x.get("Height")
		if h.kind == srcReg && x.c.p.vary[h.reg] {
			be = &bumpEval{steps: x.c.heightSteps(h.reg), height: h.reg}
		}
	}
	r := x.out("Normal")
	x.run(func(e *ectx) {
		p := e.p
		nin := e.v(n)
		width := e.f(fw)
		var hc, hx, hy float32
		if be != nil {
			hc = e.v(h).X
			hx = e.shifted(be, p.shift(width, 0))
			hy = e.shifted(be, p.shift(0, width))
		}
		// The surface's differentials as Cycles' bake rebuilds them from their compact size: two perpendicular steps of that length across the geometric normal.
		a, b := makeOrthonormals(p.Ng)
		dx, dy := a.Scale(p.dP), b.Scale(p.dP)
		rx, ry := dy.Cross(nin), nin.Cross(dx)
		det := dx.Dot(rx)
		grad := rx.Scale(hx - hc).Add(ry.Scale(hy - hc))
		scale := e.f(dist)
		if invert {
			scale = -scale
		}
		s := max(e.f(strength), 0)
		sign := float32(1)
		if det < 0 {
			sign = -1
		} else if det == 0 {
			sign = 0
		}
		out := safeNormalize(nin.Scale(width * float32(math.Abs(float64(det)))).Sub(grad.Scale(scale * sign)))
		if isZero(out) {
			out = nin
		} else {
			out = out.Scale(s).Add(nin.Scale(1 - s)).Normalize()
		}
		e.vals[r] = out
	})
}

// shifted evaluates the bump's height at point q in a copy of the registers, so the values at the point itself stay as they are.
func (e *ectx) shifted(be *bumpEval, q *point) float32 {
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
	return s[be.height].X
}
