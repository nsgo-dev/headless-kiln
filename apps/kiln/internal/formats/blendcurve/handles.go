package blendcurve

// autoHandleScale is how far an automatic handle reaches along its segment, measured from the handles Blender 5.2 places: the segment's length over 2.5614.
const autoHandleScale = 1 / 2.5614

// autoHandleRatio bounds an automatic handle at this many times the length of the point's other automatic handle, as Blender shortens the handle on a point's longer side.
const autoHandleRatio = 5

// Recalculate places the automatic and vector handles of a Bezier spline from the points about them, as Blender does after modifiers move the control points: an automatic pair along the mean of the directions from the point before and to the point after, each a fixed share of its segment's length, the longer at most autoHandleRatio times the shorter; a vector handle a third of the way to its neighbour; an aligned handle across from one of those then turned to line up with it, keeping its length. An open spline's ends mirror the one segment they have. Other splines, and splines of one point, are left as they are.
func (s *Spline) Recalculate() {
	pts := s.Points
	n := len(pts)
	if s.Type != Bezier || n < 2 {
		return
	}
	cyclic := s.U.Cyclic
	for i := range pts {
		p := &pts[i]
		var prev, next Vec3
		hasPrev, hasNext := i > 0 || cyclic, i < n-1 || cyclic
		if hasPrev {
			prev = pts[(i+n-1)%n].Pos
		}
		if hasNext {
			next = pts[(i+1)%n].Pos
		}
		if !hasPrev {
			prev = sub(p.Pos, sub(next, p.Pos))
		}
		if !hasNext {
			next = add(p.Pos, sub(p.Pos, prev))
		}
		dp, dn := sub(p.Pos, prev), sub(next, p.Pos)
		lp, ln := length(dp)*autoHandleScale, length(dn)*autoHandleScale
		if p.LeftAuto && p.RightAuto {
			lp, ln = min(lp, autoHandleRatio*ln), min(ln, autoHandleRatio*lp)
		}
		t := normalize(add(normalize(dp), normalize(dn)))
		if p.LeftAuto {
			p.Left = sub(p.Pos, scale(t, lp))
		}
		if p.RightAuto {
			p.Right = add(p.Pos, scale(t, ln))
		}
		if p.LeftVector {
			p.Left = add(p.Pos, scale(sub(prev, p.Pos), 1.0/3))
		}
		if p.RightVector {
			p.Right = add(p.Pos, scale(sub(next, p.Pos), 1.0/3))
		}
		switch {
		case p.RightAligned && (p.LeftAuto || p.LeftVector):
			p.Right = turned(p.Pos, p.Left, p.Right)
		case p.LeftAligned && (p.RightAuto || p.RightVector):
			p.Left = turned(p.Pos, p.Right, p.Left)
		}
	}
}

// turned returns handle h of the point at pos turned to point away from the handle across from it, keeping its length.
func turned(pos, across, h Vec3) Vec3 {
	d := normalize(sub(pos, across))
	if length(d) == 0 {
		return h
	}
	return add(pos, scale(d, length(sub(h, pos))))
}
