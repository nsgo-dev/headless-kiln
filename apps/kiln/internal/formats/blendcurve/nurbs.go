package blendcurve

// Knots returns the knot vector Blender builds for a NURBS direction: Points+Order knots, Order-1 more for a cyclic one whose first Order-1 points repeat after its last. Knots rise by one; Endpoint repeats the first and last Order times, BezierKnots repeats each inner knot Order-1 times (and the first twice), and a cyclic vector ends by repeating the spacing it starts with.
func (d Dir) Knots() []float64 {
	k := d.Order
	n := d.Points + k
	if d.Cyclic {
		n += k - 1
	}
	knots := make([]float64, n)
	repeat := 1
	if d.BezierKnots {
		repeat = k - 1
	}
	head := 1
	switch {
	case d.Endpoint && d.Cyclic:
		head = k - 1
	case d.Endpoint:
		head = k
	case d.BezierKnots:
		head = min(2, repeat)
	}
	tail := 0
	switch {
	case d.Cyclic:
		tail = 2*k - 1
	case d.Endpoint:
		tail = k
	}
	start := 0
	cur := 0.0
	if d.Endpoint && d.Cyclic {
		knots[0] = cur
		cur++
		start = 1
	}
	r := head
	for i := start; i < n-tail; i++ {
		knots[i] = cur
		r--
		if r == 0 {
			cur++
			r = repeat
		}
	}
	for i := range tail {
		knots[n-tail+i] = cur + knots[i] - knots[0]
	}
	return knots
}

// wrapIndex returns the control point at index i of a direction, a cyclic one's first Order-1 points repeating after its last.
func wrapIndex(d Dir, i int) int {
	if i >= d.Points {
		return i - d.Points
	}
	return i
}

// basis returns the Order non-zero B-spline basis values at u in the span [knots[span], knots[span+1]), and the index of the first control point they weigh.
func basis(knots []float64, order, span int, u float64) []float64 {
	// Cox-de Boor, built up degree by degree.
	n := make([]float64, order)
	n[0] = 1
	left := make([]float64, order)
	right := make([]float64, order)
	for j := 1; j < order; j++ {
		left[j] = u - knots[span+1-j]
		right[j] = knots[span+j] - u
		saved := 0.0
		for r := range j {
			den := right[r+1] + left[j-r]
			tmp := 0.0
			if den != 0 {
				tmp = n[r] / den
			}
			n[r] = saved + right[r+1]*tmp
			saved = left[j-r] * tmp
		}
		n[j] = saved
	}
	return n
}

// nurbsAt evaluates a NURBS curve direction at u, rational by the points' weights, with tilt and radius weighed the same way.
func (s *Spline) nurbsAt(knots []float64, u float64, span int) Sample {
	d := s.U
	b := basis(knots, d.Order, span, u)
	first := span - (d.Order - 1)
	var sm Sample
	wsum := 0.0
	for r, w := range b {
		p := s.Points[wrapIndex(d, first+r)]
		w *= p.Weight
		wsum += w
		sm.Pos = add(sm.Pos, scale(p.Pos, w))
		sm.Tilt += w * p.Tilt
		sm.Radius += w * p.Radius
	}
	if wsum != 0 {
		sm.Pos = scale(sm.Pos, 1/wsum)
		sm.Tilt /= wsum
		sm.Radius /= wsum
	}
	return sm
}

// spanOf returns the knot span [knots[i], knots[i+1]) holding u within [lo, hi] of the valid spans, the last non-empty one for u at the end.
func spanOf(knots []float64, lo, hi int, u float64) int {
	for i := hi - 1; i >= lo; i-- {
		if knots[i] < knots[i+1] && u >= knots[i] {
			return i
		}
	}
	return lo
}

// nurbsRange returns the indices of the knots that bound a direction's evaluated range.
func nurbsRange(d Dir) (int, int) {
	hi := d.Points
	if d.Cyclic {
		hi += d.Order - 1
	}
	return d.Order - 1, hi
}

// validNURBS reports whether a NURBS curve's direction can be evaluated: an order of at least 2 and no more than its points, and with Bezier knots, points that fill whole segments of Order-1 when cyclic, and more of them than the order when open without Endpoint, as Blender 5.2 evaluates curves of 3 to 8 points of order 3 and 4.
func validNURBS(d Dir) bool {
	switch {
	case !enoughPoints(d):
		return false
	case d.BezierKnots && d.Cyclic:
		return d.Points%(d.Order-1) == 0
	case d.BezierKnots && !d.Endpoint:
		return d.Points > d.Order
	}
	return true
}

// enoughPoints reports whether a direction has an order of at least 2 and no more than its points.
func enoughPoints(d Dir) bool {
	return d.Order >= 2 && d.Points >= d.Order
}

// nurbs evaluates a NURBS curve: the curve geometry at Resolution points per non-empty knot span, the bevel sweep (legacy) at Resolution points per segment between control points, evenly over the whole range.
func (s *Spline) nurbs(legacy bool) []Sample {
	d := s.U
	d.Points = len(s.Points)
	if !validNURBS(d) {
		return nil
	}
	s2 := *s
	s2.U = d
	knots := d.Knots()
	lo, hi := nurbsRange(d)
	res := max(1, d.Resolution)
	var out []Sample
	if legacy {
		segs := d.Points - 1
		if d.Cyclic {
			segs = d.Points
		}
		total := res * segs
		u0, u1 := knots[lo], knots[hi]
		steps := total - 1
		if d.Cyclic {
			steps = total
		}
		for i := range total {
			u := u0 + (u1-u0)*float64(i)/float64(max(1, steps))
			out = append(out, s2.nurbsAt(knots, u, spanOf(knots, lo, hi, u)))
		}
		return out
	}
	for i := lo; i < hi; i++ {
		if knots[i] >= knots[i+1] {
			continue
		}
		for j := range res {
			u := knots[i] + (knots[i+1]-knots[i])*float64(j)/float64(res)
			out = append(out, s2.nurbsAt(knots, u, i))
		}
	}
	if !d.Cyclic {
		out = append(out, s2.nurbsAt(knots, knots[hi], spanOf(knots, lo, hi, knots[hi])))
	}
	return out
}

// endTangents returns the directions an open spline leaves its first point and reaches its last: a Bézier spline's along its end handles, a NURBS spline's along its first and last legs of control points, which Blender's bevel takes even where the curve, short of its end points, leaves another way; zero where the spline gives none.
func (s *Spline) endTangents() (Vec3, Vec3) {
	n := len(s.Points)
	if n < 2 || s.U.Cyclic {
		return Vec3{}, Vec3{}
	}
	switch s.Type {
	case Bezier:
		return sub(s.Points[0].Right, s.Points[0].Pos), sub(s.Points[n-1].Pos, s.Points[n-1].Left)
	case NURBS:
		d := s.U
		d.Points = n
		if !validNURBS(d) {
			return Vec3{}, Vec3{}
		}
		return sub(s.Points[1].Pos, s.Points[0].Pos), sub(s.Points[n-1].Pos, s.Points[n-2].Pos)
	}
	return Vec3{}, Vec3{}
}
