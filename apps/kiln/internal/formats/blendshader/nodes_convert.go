package blendshader

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendfunc"

// Converter nodes, evaluated by package blendfunc's ports of Cycles' svm/math_util.h, svm/map_range.h and svm/clamp.h.

func init() {
	register(mathNode, "ShaderNodeMath")
	register(vectorMathNode, "ShaderNodeVectorMath")
	register(mapRangeNode, "ShaderNodeMapRange")
	register(clampNode, "ShaderNodeClamp")
	register(combineXYZ, "ShaderNodeCombineXYZ")
	register(separateXYZ, "ShaderNodeSeparateXYZ")
}

func mathNode(x *nc) {
	op := blendfunc.MathOp(x.n.v.Int("custom1"))
	clampRes := x.propBool("use_clamp", x.n.v.Int("custom2") != 0)
	var ops [3]operand
	for i := range ops {
		if i < len(x.n.in) {
			ops[i] = x.in(x.n.in[i])
		}
	}
	r := x.out("Value")
	x.run(func(e *ectx) {
		v := blendfunc.Math(op, e.f(ops[0]), e.f(ops[1]), e.f(ops[2]))
		if clampRes {
			v = clamp01(v)
		}
		e.vals[r] = vec{X: v}
	})
}

func vectorMathNode(x *nc) {
	op := blendfunc.VectorMathOp(x.n.v.Int("custom1"))
	a, b, c, s := x.get("Vector"), x.get("Vector_001"), x.get("Vector_002"), x.get("Scale")
	rv, rf := x.out("Vector"), x.out("Value")
	x.run(func(e *ectx) {
		v, f := blendfunc.VectorMath(op, e.v(a), e.v(b), e.v(c), e.f(s))
		e.vals[rv], e.vals[rf] = v, vec{X: f}
	})
}

// mapRangeNode reads its Float or Vector mode from which of its inputs are available, as the node shows them.
func mapRangeNode(x *nc) {
	st := x.n.v.Get("storage")
	interp := blendfunc.MapRangeInterpolation(st.Int("interpolation_type"))
	clampRes := x.propBool("clamp", st.Int("clamp") != 0)
	if in := x.n.socket("Vector"); in != nil && in.avail {
		v, fmn, fmx, tmn, tmx, steps := x.get("Vector"), x.get("From_Min_FLOAT3"), x.get("From_Max_FLOAT3"), x.get("To_Min_FLOAT3"), x.get("To_Max_FLOAT3"), x.get("Steps_FLOAT3")
		r := x.out("Vector")
		x.run(func(e *ectx) {
			e.vals[r] = blendfunc.MapRangeVector(interp, e.v(v), e.v(fmn), e.v(fmx), e.v(tmn), e.v(tmx), e.v(steps), clampRes)
		})
		return
	}
	v, fmn, fmx, tmn, tmx, steps := x.get("Value"), x.get("From Min"), x.get("From Max"), x.get("To Min"), x.get("To Max"), x.get("Steps")
	r := x.out("Result")
	x.run(func(e *ectx) {
		e.vals[r] = vec{X: blendfunc.MapRange(interp, e.f(v), e.f(fmn), e.f(fmx), e.f(tmn), e.f(tmx), e.f(steps), clampRes)}
	})
}

func clampNode(x *nc) {
	t := blendfunc.ClampType(x.n.v.Int("custom1"))
	v, mn, mx := x.get("Value"), x.get("Min"), x.get("Max")
	r := x.out("Result")
	x.run(func(e *ectx) { e.vals[r] = vec{X: blendfunc.Clamp(t, e.f(v), e.f(mn), e.f(mx))} })
}

func combineXYZ(x *nc) {
	a, b, c := x.get("X"), x.get("Y"), x.get("Z")
	r := x.out("Vector")
	x.run(func(e *ectx) { e.vals[r] = vec{X: e.f(a), Y: e.f(b), Z: e.f(c)} })
}

func separateXYZ(x *nc) {
	v := x.get("Vector")
	rx, ry, rz := x.out("X"), x.out("Y"), x.out("Z")
	x.run(func(e *ectx) {
		c := e.v(v)
		e.vals[rx], e.vals[ry], e.vals[rz] = vec{X: c.X}, vec{X: c.Y}, vec{X: c.Z}
	})
}
