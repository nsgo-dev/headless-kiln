package blendcurve

// SurfaceMesh returns the mesh Blender evaluates for a surface object's NURBS splines: each a grid of Resolution points per control point in U and in V, spread evenly over its knot range, faces between them closing round a cyclic direction. A spline of a single row (a NURBS curve on a surface object) or one that is not NURBS is left out.
func SurfaceMesh(splines []Spline) *Mesh {
	m := &Mesh{}
	for si := range splines {
		s := &splines[si]
		if s.Type != NURBS || s.V.Points < 2 || len(s.Points) != s.U.Points*s.V.Points || !enoughPoints(s.U) || !enoughPoints(s.V) {
			continue
		}
		us, vs := surfaceParams(s.U), surfaceParams(s.V)
		ku, kv := s.U.Knots(), s.V.Knots()
		lou, hiu := nurbsRange(s.U)
		lov, hiv := nurbsRange(s.V)
		base := int32(len(m.Positions))
		for _, u := range us {
			su := spanOf(ku, lou, hiu, u)
			bu := basis(ku, s.U.Order, su, u)
			fu := su - (s.U.Order - 1)
			for _, v := range vs {
				sv := spanOf(kv, lov, hiv, v)
				bv := basis(kv, s.V.Order, sv, v)
				fv := sv - (s.V.Order - 1)
				var p Vec3
				wsum := 0.0
				for b, wv := range bv {
					row := wrapIndex(s.V, fv+b) * s.U.Points
					for a, wu := range bu {
						cp := s.Points[row+wrapIndex(s.U, fu+a)]
						w := wu * wv * cp.Weight
						wsum += w
						p = add(p, scale(cp.Pos, w))
					}
				}
				if wsum != 0 {
					p = scale(p, 1/wsum)
				}
				m.vertex(p)
			}
		}
		m.grid(base, len(us), len(vs), s.U.Cyclic, s.V.Cyclic, !s.Smooth, s.Material)
	}
	return m
}

// surfaceParams returns the parameters a surface direction is evaluated at: Resolution per control point, evenly over the knot range, the range's end left to the start of a cyclic direction.
func surfaceParams(d Dir) []float64 {
	knots := d.Knots()
	lo, hi := nurbsRange(d)
	total := max(1, d.Resolution) * d.Points
	steps := total - 1
	if d.Cyclic {
		steps = total
	}
	out := make([]float64, total)
	for i := range out {
		out[i] = knots[lo] + (knots[hi]-knots[lo])*float64(i)/float64(max(1, steps))
	}
	return out
}
