package blendcurve

// Term is one control point's share of an evaluated point: its index among the spline's points and its weight.
type Term struct {
	Point  int
	Weight float64
}

// Weights returns, for each point Evaluate gives, the control points it mixes and their shares, as curve geometry interpolates attributes other than the position: a poly spline's own point; the two ends of a Bezier segment by how far along it the point lies (the first alone on a straight segment between vector handles); and a NURBS spline's basis functions times the points' weights, normalized. The shares of each point sum to one.
func (s *Spline) Weights() [][]Term {
	switch s.Type {
	case Bezier:
		return s.bezierWeights()
	case NURBS:
		return s.nurbsWeights()
	}
	out := make([][]Term, len(s.Points))
	for i := range out {
		out[i] = []Term{{i, 1}}
	}
	return out
}

func (s *Spline) bezierWeights() [][]Term {
	pts := s.Points
	n := len(pts)
	if n == 0 {
		return nil
	}
	if n == 1 {
		return [][]Term{{{0, 1}}}
	}
	res := max(1, s.U.Resolution)
	cyclic := s.U.Cyclic
	segs := n - 1
	if cyclic {
		segs = n
	}
	var out [][]Term
	for i := range segs {
		j := (i + 1) % n
		if pts[i].RightVector && pts[j].LeftVector {
			out = append(out, []Term{{i, 1}})
			continue
		}
		for k := range res {
			t := float64(k) / float64(res)
			out = append(out, []Term{{i, 1 - t}, {j, t}})
		}
	}
	if !cyclic {
		out = append(out, []Term{{n - 1, 1}})
	}
	return out
}

func (s *Spline) nurbsWeights() [][]Term {
	d := s.U
	d.Points = len(s.Points)
	if !validNURBS(d) {
		return nil
	}
	knots := d.Knots()
	lo, hi := nurbsRange(d)
	res := max(1, d.Resolution)
	at := func(u float64, span int) []Term {
		b := basis(knots, d.Order, span, u)
		first := span - (d.Order - 1)
		terms := make([]Term, len(b))
		sum := 0.0
		for r, w := range b {
			p := wrapIndex(d, first+r)
			w *= s.Points[p].Weight
			terms[r] = Term{p, w}
			sum += w
		}
		if sum != 0 {
			for r := range terms {
				terms[r].Weight /= sum
			}
		}
		return terms
	}
	var out [][]Term
	for i := lo; i < hi; i++ {
		if knots[i] >= knots[i+1] {
			continue
		}
		for j := range res {
			out = append(out, at(knots[i]+(knots[i+1]-knots[i])*float64(j)/float64(res), i))
		}
	}
	if !d.Cyclic {
		out = append(out, at(knots[hi], spanOf(knots, lo, hi, knots[hi])))
	}
	return out
}
