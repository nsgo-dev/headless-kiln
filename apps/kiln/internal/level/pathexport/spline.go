package pathexport

import "math"

// catmullRomMinDT is the least knot interval, as kiln curve and kiln road clamp it.
const catmullRomMinDT = 1e-6

// CatmullRom returns the Bezier handles, relative to each point, that make a path through pos the centripetal Catmull-Rom spline kiln curve and kiln road draw: an open spline reflects its end points for the end tangents. A Catmull-Rom span is a cubic, so the handles are exact: a third of the span's derivative at each end (Barry and Goldman's pyramid differentiated at its knots). Each point's handles are collinear, their lengths those of the spans on either side.
func CatmullRom(pos [][3]float64, closed bool) (in, out [][3]float64) {
	n := len(pos)
	in = make([][3]float64, n)
	out = make([][3]float64, n)
	if n < 2 {
		return in, out
	}
	spans := n - 1
	if closed {
		spans = n
	}
	for s := range spans {
		i1, i2 := s, (s+1)%n
		p1, p2 := pos[i1], pos[i2]
		var p0, p3 [3]float64
		switch {
		case closed:
			p0, p3 = pos[(i1+n-1)%n], pos[(i2+1)%n]
		default:
			if i1 == 0 {
				p0 = sub(scale(p1, 2), p2)
			} else {
				p0 = pos[i1-1]
			}
			if i2 == n-1 {
				p3 = sub(scale(p2, 2), p1)
			} else {
				p3 = pos[i2+1]
			}
		}
		d01 := max(math.Sqrt(length(sub(p1, p0))), catmullRomMinDT)
		d12 := max(math.Sqrt(length(sub(p2, p1))), catmullRomMinDT)
		d23 := max(math.Sqrt(length(sub(p3, p2))), catmullRomMinDT)
		// Derivatives at t1 and t2 of the Barry-Goldman cubic, in its knot parameter.
		m1 := add(sub(scale(sub(p1, p0), 1/d01), scale(sub(p2, p0), 1/(d01+d12))), scale(sub(p2, p1), 1/d12))
		m2 := add(sub(scale(sub(p2, p1), 1/d12), scale(sub(p3, p1), 1/(d12+d23))), scale(sub(p3, p2), 1/d23))
		// The span runs t1 to t2 over u in [0, 1], so d/du = d12 d/dt.
		out[i1] = scale(m1, d12/3)
		in[i2] = scale(m2, -d12/3)
	}
	if !closed {
		in[0] = scale(out[0], -1)
		out[n-1] = scale(in[n-1], -1)
	}
	return in, out
}

// segmentDir is the unit direction of a Bezier segment at u in {0, 1}, along the next distinct control point when a handle is zero, as Godot's Curve3D::_calculate_tangent does for its corner cases.
func segmentDir(p0, p1, p2, p3 [3]float64, u float64) [3]float64 {
	if d := bezierDeriv(p0, p1, p2, p3, u); length(d) > 1e-9 {
		return norm(d)
	}
	if u == 0 {
		for _, q := range [][3]float64{p2, p3} {
			if length(sub(q, p0)) > 1e-9 {
				return norm(sub(q, p0))
			}
		}
	}
	for _, q := range [][3]float64{p1, p0} {
		if length(sub(p3, q)) > 1e-9 {
			return norm(sub(p3, q))
		}
	}
	return [3]float64{0, 0, 1}
}

// transport turns up by the least rotation taking unit direction a to b, and makes it perpendicular to b again: one step of a parallel transport frame.
func transport(up, a, b [3]float64) [3]float64 {
	axis := cross(a, b)
	if s := length(axis); s > 1e-12 {
		up = rotate(up, scale(axis, 1/s), math.Atan2(s, dot(a, b)))
	}
	return norm(sub(up, scale(b, dot(up, b))))
}

// doubleReflection carries up from position x0 with tangent t0 to x1 with tangent t1 by Wang et al.'s double reflection, the rotation-minimizing step NSGo Game's math3d integrates its frames with.
func doubleReflection(x0, t0, up, x1, t1 [3]float64) [3]float64 {
	v1 := sub(x1, x0)
	c1 := dot(v1, v1)
	if c1 < 1e-18 {
		return transport(up, t0, t1)
	}
	rL := sub(up, scale(v1, 2/c1*dot(v1, up)))
	tL := sub(t0, scale(v1, 2/c1*dot(v1, t0)))
	v2 := sub(t1, tL)
	c2 := dot(v2, v2)
	if c2 < 1e-18 {
		return norm(sub(rL, scale(t1, dot(rL, t1))))
	}
	u := sub(rL, scale(v2, 2/c2*dot(v2, rL)))
	return norm(sub(u, scale(t1, dot(u, t1))))
}

// orthoUp is world up made perpendicular to unit t, as NSGo Game's math3d.orthoUp falls back to Z, or X for a tangent along Z, when t is vertical.
func orthoUp(t [3]float64) [3]float64 {
	up := [3]float64{0, 1, 0}
	if v := sub(up, scale(t, dot(up, t))); dot(v, v) >= 1e-10 {
		return norm(v)
	}
	fallback := [3]float64{0, 0, 1}
	if math.Abs(t[2]) > 0.9 {
		fallback = [3]float64{1, 0, 0}
	}
	return norm(sub(fallback, scale(t, dot(fallback, t))))
}

// unwrap shifts each angle by whole turns to lie within half a turn of the one before, so engines that interpolate tilts linearly turn the short way.
func unwrap(a []float64, turn float64) {
	for i := 1; i < len(a); i++ {
		for a[i]-a[i-1] > turn/2 {
			a[i] -= turn
		}
		for a[i]-a[i-1] < -turn/2 {
			a[i] += turn
		}
	}
}

// frameSteps is how finely the parallel transport frames are integrated along each segment.
const frameSteps = 64

// godotTilts are the tilts, in radians, that make Godot 4's Curve3D turn the path's up at each of its points (with the first repeated at the end of a closed path) to Up. Godot rolls a point by its tilt about the tangent from a parallel transport frame started from world up at the first point, and on a curve whose ends meet with the same tangent it spreads the frame's twist at the end over the length (Curve3D::_bake, scene/resources/curve.cpp:1660-1731 in Godot 4.3); this repeats that frame on the exported curve.
func godotTilts(p *Path) []float64 {
	n := len(p.Points)
	segs := p.Segments()
	knots := n
	if p.Closed {
		knots = n + 1
	}
	type sample struct {
		fwd  [3]float64
		up   [3]float64
		dist float64
	}
	var samples []sample
	knotSample := make([]int, knots)
	var prevPos [3]float64
	dist := 0.0
	for s := range segs {
		p0, p1, p2, p3 := p.Segment(s)
		first := 1
		if s == 0 {
			first = 0
		}
		for k := first; k <= frameSteps; k++ {
			u := float64(k) / frameSteps
			pos := bezier(p0, p1, p2, p3, u)
			var fwd [3]float64
			switch k {
			case 0, frameSteps:
				fwd = segmentDir(p0, p1, p2, p3, u)
			default:
				fwd = norm(bezierDeriv(p0, p1, p2, p3, u))
			}
			var up [3]float64
			if len(samples) == 0 {
				// Basis::looking_at(forward, Y), or X when the curve starts vertically.
				ref := [3]float64{0, 1, 0}
				if math.Abs(fwd[1]) > 1-0.001 {
					ref = [3]float64{1, 0, 0}
				}
				up = norm(sub(ref, scale(fwd, dot(ref, fwd))))
			} else {
				last := samples[len(samples)-1]
				up = transport(last.up, last.fwd, fwd)
				dist += length(sub(pos, prevPos))
			}
			prevPos = pos
			samples = append(samples, sample{fwd: fwd, up: up, dist: dist})
		}
		knotSample[s+1] = len(samples) - 1
	}
	last := len(samples) - 1
	if p.Closed && dot(samples[0].fwd, samples[last].fwd) >= 1-0.001 && dist > 0 {
		upStart, upEnd := samples[0].up, samples[last].up
		sign := 1.0
		if dot(cross(upEnd, upStart), samples[0].fwd) < 0 {
			sign = -1
		}
		full := math.Acos(max(-1, min(1, dot(upEnd, upStart))))
		for i := 1; i <= last; i++ {
			samples[i].up = rotate(samples[i].up, scale(samples[i].fwd, sign), full*samples[i].dist/dist)
		}
	}
	tilts := make([]float64, knots)
	for k := range knots {
		sm := samples[knotSample[k]]
		want := p.UpAt(k%n, sm.fwd)
		tilts[k] = signedAngle(norm(sub(sm.up, scale(sm.fwd, dot(sm.up, sm.fwd)))), want, sm.fwd)
	}
	unwrap(tilts, 2*math.Pi)
	return tilts
}

// nsgoTilts are the tilts, in degrees, that make an NSGo Game path3d turn its up at each point to Up. NSGo Game starts each segment's rotation-minimizing frame from world up at its first point and rolls it by the tilts at the segment's ends (camera.Path3D.frameAtDist and math3d's splineCore.frameAt), so a point's tilt is measured from world up at the segment it starts, and the last point of an open path's from the frame carried along the last segment.
func nsgoTilts(p *Path) []float64 {
	n := len(p.Points)
	tilts := make([]float64, n)
	for i := range n {
		if !p.Closed && i == n-1 {
			p0, p1, p2, p3 := p.Segment(n - 2)
			pos, fwd := p0, segmentDir(p0, p1, p2, p3, 0)
			up := orthoUp(fwd)
			const steps = 4 * frameSteps
			for k := 1; k <= steps; k++ {
				u := float64(k) / steps
				next := norm(bezierDeriv(p0, p1, p2, p3, u))
				if k == steps {
					next = segmentDir(p0, p1, p2, p3, 1)
				}
				q := bezier(p0, p1, p2, p3, u)
				up = doubleReflection(pos, fwd, up, q, next)
				pos, fwd = q, next
			}
			tilts[i] = signedAngle(up, p.UpAt(i, fwd), fwd)
			continue
		}
		p0, p1, p2, p3 := p.Segment(i)
		fwd := segmentDir(p0, p1, p2, p3, 0)
		tilts[i] = signedAngle(orthoUp(fwd), p.UpAt(i, fwd), fwd)
	}
	for i := range tilts {
		tilts[i] *= 180 / math.Pi
	}
	unwrap(tilts, 360)
	return tilts
}
