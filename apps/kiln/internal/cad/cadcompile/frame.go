package cadcompile

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// pt maps a point or direction written in the file to kiln's frame.
func (c *compiler) pt(v cadcore.Vec3) cadcore.Vec3 {
	if !c.zUp {
		return v
	}
	return cadcore.Vec3{X: v.X, Y: v.Z, Z: -v.Y}
}

// ptBack maps a point in kiln's frame to the file's, for diagnostics.
func (c *compiler) ptBack(v cadcore.Vec3) cadcore.Vec3 {
	if !c.zUp {
		return v
	}
	return cadcore.Vec3{X: v.X, Y: -v.Z, Z: v.Y}
}

// extent maps a per-axis size, scale or count written in the file to kiln's frame.
func (c *compiler) extent(v cadcore.Vec3) cadcore.Vec3 {
	if !c.zUp {
		return v
	}
	return cadcore.Vec3{X: v.X, Y: v.Z, Z: v.Y}
}

// rotation maps a rotation written in the file to kiln's frame.
func (c *compiler) rotation(m cadcore.Mat4) cadcore.Mat4 {
	if !c.zUp {
		return m
	}
	return cadcore.ZUpToY.Mul(m).Mul(cadcore.YToZUp)
}

// upAxis is the file's name for its up axis.
func (c *compiler) upAxis() string {
	if c.zUp {
		return "z"
	}
	return "y"
}

// axisDir is the unit vector in kiln's frame of an axis named in the file; "" is the file's up axis.
func (c *compiler) axisDir(name string) cadcore.Vec3 {
	switch name {
	case "x":
		return cadcore.Vec3{X: 1, Y: 0, Z: 0}
	case "y":
		return c.pt(cadcore.Vec3{X: 0, Y: 1, Z: 0})
	case "z":
		return c.pt(cadcore.Vec3{X: 0, Y: 0, Z: 1})
	}
	return cadcore.Vec3{X: 0, Y: 1, Z: 0}
}

// axisLabel maps an axis or signed face name written in the file (x, +y, -z) to kiln's frame; other names pass through.
func (c *compiler) axisLabel(s string) string {
	if !c.zUp {
		return s
	}
	switch s {
	case "y":
		return "z"
	case "z":
		return "y"
	case "+z":
		return "+y"
	case "-z":
		return "-y"
	case "+y":
		return "-z"
	case "-y":
		return "+z"
	}
	return s
}

// axisIndex returns where an axis of the file lies in kiln's frame, and whether it points the other way.
func (c *compiler) axisIndex(fileAxis int) (int, float64) {
	if !c.zUp {
		return fileAxis, 1
	}
	switch fileAxis {
	case 1:
		return 2, -1
	case 2:
		return 1, 1
	}
	return 0, 1
}

// region maps selector bounds written in the file to kiln's frame.
func (c *compiler) Region(rf cadcore.RegionFilter) cadcore.RegionFilter {
	if !c.zUp {
		return rf
	}
	var out cadcore.RegionFilter
	for a := range 3 {
		k, sign := c.axisIndex(a)
		lo, hi := rf.Min.Axis(a), rf.Max.Axis(a)
		hasLo, hasHi := rf.HasMin[a], rf.HasMax[a]
		if sign < 0 {
			lo, hi, hasLo, hasHi = -hi, -lo, hasHi, hasLo
		}
		out.Min.SetAxis(k, lo)
		out.Max.SetAxis(k, hi)
		out.HasMin[k], out.HasMax[k] = hasLo, hasHi
	}
	return out
}

// fmtBBox formats b, in kiln's frame, as its min and max corners in the file's frame for a diagnostic.
func (c *compiler) fmtBBox(b cadcore.BBox) string {
	fb := cadcore.EmptyBBox()
	fb.Expand(c.ptBack(b.Min))
	fb.Expand(c.ptBack(b.Max))
	return fmtBBox(fb)
}

// curvePoints samples an arc, ellipse, helix or smooth path written in the file, in kiln's frame, and reports whether it closes. A smooth path that closed joins ends before its first point.
func (c *compiler) curvePoints(cs cadcore.CurveSpec, vars map[string]float64, closed bool, obj string) ([]cadcore.Vec3, bool, bool) {
	field := "path"
	if len(cs.Smooth) > 0 {
		pts, ok := c.smoothPoints(cs, vars, closed, obj)
		return pts, false, ok
	}
	var rx, ry float64
	if cs.Ellipse {
		r, ok := c.evalVec2Slice([]cadcore.Vec2Expr{cs.Radii}, vars, field+".ellipse", obj)
		if !ok {
			return nil, false, false
		}
		rx, ry = r[0].X, r[0].Y
	} else {
		name := ".arc"
		if cs.Helix {
			name = ".helix"
		}
		r, ok := c.eval(cs.Radius, vars, field+name, obj)
		if !ok {
			return nil, false, false
		}
		rx, ry = r, r
	}
	center := cadcore.Vec3{}
	if cs.Center.Set {
		v, ok := c.evalVec3(cs.Center, vars, field+".center", obj)
		if !ok {
			return nil, false, false
		}
		center = v
	}
	start, ok := c.evalAngle(cs.Start, cs.StartDeg, 0, vars, field+".start", obj)
	if !ok {
		return nil, false, false
	}
	sweep, ok := c.evalAngle(cs.Angle, cs.AngleDeg, 2*math.Pi, vars, field+".angle", obj)
	if !ok {
		return nil, false, false
	}
	defSegs, rise := 32, 0.0
	if cs.Helix {
		turns, ok1 := c.eval(cs.Turns, vars, field+".turns", obj)
		height, ok2 := c.eval(cs.Height, vars, field+".height", obj)
		if !ok1 || !ok2 {
			return nil, false, false
		}
		sweep, rise = turns*2*math.Pi, height
		defSegs = max(int(math.Ceil(math.Abs(turns)*24)), 2)
	}
	segs, ok := c.evalIntOpt(cs.Segments, defSegs, vars, field+".segments", obj)
	if !ok {
		return nil, false, false
	}
	if cs.Helix && cs.Segments.Set {
		segs = int(math.Ceil(float64(segs) * math.Abs(sweep) / (2 * math.Pi)))
	}
	if rx <= 0 || ry <= 0 || segs < 2 || segs > 4096 || sweep == 0 {
		c.err(diag.CodeCADGeometry, cs.Span, field, obj, "an arc, ellipse or helix path needs positive radii, a non-zero angle or number of turns and 2 to 4096 segments", "")
		return nil, false, false
	}
	var u, v, normal cadcore.Vec3
	switch cs.Plane {
	case "xz":
		u, v, normal = cadcore.Vec3{X: 1, Y: 0, Z: 0}, cadcore.Vec3{X: 0, Y: 0, Z: 1}, cadcore.Vec3{X: 0, Y: 1, Z: 0}
	case "yz":
		u, v, normal = cadcore.Vec3{X: 0, Y: 1, Z: 0}, cadcore.Vec3{X: 0, Y: 0, Z: 1}, cadcore.Vec3{X: 1, Y: 0, Z: 0}
	default:
		u, v, normal = cadcore.Vec3{X: 1, Y: 0, Z: 0}, cadcore.Vec3{X: 0, Y: 1, Z: 0}, cadcore.Vec3{X: 0, Y: 0, Z: 1}
	}
	full := !cs.Helix && math.Abs(math.Abs(sweep)-2*math.Pi) < 1e-9
	n := segs + 1
	if full {
		n = segs
	}
	pts := make([]cadcore.Vec3, n)
	for i := range n {
		t := float64(i) / float64(segs)
		th := start + sweep*t
		p := center.Add(u.Scale(rx * math.Cos(th))).Add(v.Scale(ry * math.Sin(th))).Add(normal.Scale(rise * t))
		pts[i] = c.pt(p)
	}
	return pts, full, true
}

// smoothPoints samples the curve that runs through a smooth path's points without a corner, in kiln's frame. It is a centripetal Catmull-Rom spline, which neither loops nor swings out where points lie unevenly. A closed one leaves out the return to its first point.
func (c *compiler) smoothPoints(cs cadcore.CurveSpec, vars map[string]float64, closed bool, obj string) ([]cadcore.Vec3, bool) {
	ctrl, ok := c.evalVec3Slice(cs.Smooth, vars, "path.smooth", obj)
	if !ok {
		return nil, false
	}
	segs, ok := c.evalIntOpt(cs.Segments, smoothSegments, vars, "path.segments", obj)
	if !ok {
		return nil, false
	}
	n := len(ctrl)
	for i := range n {
		if i+1 == n && !closed {
			break
		}
		if ctrl[i].Sub(ctrl[(i+1)%n]).Len() < 1e-12 {
			c.err(diag.CodeCADGeometry, cs.Span, "path.smooth", obj, fmt.Sprintf("points %d and %d of a smooth path are the same", i, (i+1)%n), "remove one of them")
			return nil, false
		}
	}
	if segs < 1 || segs*n > 4096 {
		c.err(diag.CodeCADGeometry, cs.Span, "path.segments", obj, "a smooth path needs at least 1 segment per span and at most 4096 in all", "")
		return nil, false
	}
	var pts []cadcore.Vec3
	for i := range smoothSpans(n, closed) {
		p0, p1, p2, p3 := smoothNeighbours(ctrl, i, closed)
		for k := range segs {
			pts = append(pts, c.pt(catmullRom(p0, p1, p2, p3, float64(k)/float64(segs))))
		}
	}
	if !closed {
		pts = append(pts, c.pt(ctrl[n-1]))
	}
	return pts, true
}

// smoothSegments is how many straight pieces a smooth path draws between two of its points by default.
const smoothSegments = 8

// smoothSpans returns the number of spans between n points.
func smoothSpans(n int, closed bool) int {
	if closed {
		return n
	}
	return n - 1
}

// smoothNeighbours returns the ends of span i of the points and the point on each side of them, mirrored where an open path ends.
func smoothNeighbours(ctrl []cadcore.Vec3, i int, closed bool) (p0, p1, p2, p3 cadcore.Vec3) {
	n := len(ctrl)
	p1, p2 = ctrl[i], ctrl[(i+1)%n]
	switch {
	case i > 0 || closed:
		p0 = ctrl[(i+n-1)%n]
	default:
		p0 = p1.Add(p1.Sub(p2))
	}
	switch {
	case i+2 < n || closed:
		p3 = ctrl[(i+2)%n]
	default:
		p3 = p2.Add(p2.Sub(p1))
	}
	return p0, p1, p2, p3
}

// catmullRom returns the point at t from 0 to 1 between p1 and p2 of the centripetal Catmull-Rom spline through the four points.
func catmullRom(p0, p1, p2, p3 cadcore.Vec3, t float64) cadcore.Vec3 {
	d0, d1, d2 := math.Sqrt(p1.Sub(p0).Len()), math.Sqrt(p2.Sub(p1).Len()), math.Sqrt(p3.Sub(p2).Len())
	// The tangents at p1 and p2, scaled to the span between them.
	m1, m2 := p2.Sub(p1), p2.Sub(p1)
	if d0 > 0 {
		m1 = p1.Sub(p0).Scale(d1 / d0).Sub(p2.Sub(p0).Scale(d1 / (d0 + d1))).Add(p2.Sub(p1))
	}
	if d2 > 0 {
		m2 = p2.Sub(p1).Sub(p3.Sub(p1).Scale(d1 / (d1 + d2))).Add(p3.Sub(p2).Scale(d1 / d2))
	}
	t2, t3 := t*t, t*t*t
	return p1.Scale(2*t3 - 3*t2 + 1).Add(m1.Scale(t3 - 2*t2 + t)).Add(p2.Scale(3*t2 - 2*t3)).Add(m2.Scale(t3 - t2))
}

// smoothScales spreads the width and height given for each point of a smooth path over the n points it was cut into. The width between two points stays between theirs.
func smoothScales(scales []cadcore.Vec2, n int, closed bool) []cadcore.Vec2 {
	spans, last := smoothSpans(len(scales), closed), 1
	if closed {
		last = 0
	}
	segs := (n - last) / spans
	at := func(i int) cadcore.Vec2 {
		if closed {
			return scales[(i+len(scales))%len(scales)]
		}
		return scales[min(max(i, 0), len(scales)-1)]
	}
	out := make([]cadcore.Vec2, n)
	for i := range out {
		k, t := i/segs, float64(i%segs)/float64(segs)
		p0, p1, p2, p3 := at(k-1), at(k), at(k+1), at(k+2)
		out[i] = cadcore.Vec2{X: monotone(p0.X, p1.X, p2.X, p3.X, t), Y: monotone(p0.Y, p1.Y, p2.Y, p3.Y, t)}
	}
	return out
}

// monotone returns the value at t from 0 to 1 between b and c of a smooth curve through four values that never leaves the range from b to c.
func monotone(a, b, c, d, t float64) float64 {
	slope := func(before, after float64) float64 {
		if before*after <= 0 {
			return 0
		}
		return 2 * before * after / (before + after)
	}
	m1, m2 := slope(b-a, c-b), slope(c-b, d-c)
	t2, t3 := t*t, t*t*t
	return b*(2*t3-3*t2+1) + m1*(t3-2*t2+t) + c*(3*t2-2*t3) + m2*(t3-t2)
}

// evalAngle evaluates an angle given in radians or degrees, def when neither is set.
func (c *compiler) evalAngle(rad, deg cadcore.Expr, def float64, vars map[string]float64, field, obj string) (float64, bool) {
	switch {
	case rad.Set:
		return c.eval(rad, vars, field, obj)
	case deg.Set:
		d, ok := c.eval(deg, vars, field+"Deg", obj)
		return d * math.Pi / 180, ok
	}
	return def, true
}
