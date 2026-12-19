package cadcompile

import (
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

// curvePoints samples an arc or ellipse path written in the file, in kiln's frame, and reports whether it closes.
func (c *compiler) curvePoints(cs cadcore.CurveSpec, vars map[string]float64, obj string) ([]cadcore.Vec3, bool, bool) {
	field := "path"
	var rx, ry float64
	if cs.Ellipse {
		r, ok := c.evalVec2Slice([]cadcore.Vec2Expr{cs.Radii}, vars, field+".ellipse", obj)
		if !ok {
			return nil, false, false
		}
		rx, ry = r[0].X, r[0].Y
	} else {
		r, ok := c.eval(cs.Radius, vars, field+".arc", obj)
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
	segs, ok := c.evalIntOpt(cs.Segments, 32, vars, field+".segments", obj)
	if !ok {
		return nil, false, false
	}
	if rx <= 0 || ry <= 0 || segs < 2 || segs > 4096 || sweep == 0 {
		c.err(diag.CodeCADGeometry, cs.Span, field, obj, "an arc or ellipse path needs positive radii, a non-zero angle and 2 to 4096 segments", "")
		return nil, false, false
	}
	var u, v cadcore.Vec3
	switch cs.Plane {
	case "xz":
		u, v = cadcore.Vec3{X: 1, Y: 0, Z: 0}, cadcore.Vec3{X: 0, Y: 0, Z: 1}
	case "yz":
		u, v = cadcore.Vec3{X: 0, Y: 1, Z: 0}, cadcore.Vec3{X: 0, Y: 0, Z: 1}
	default:
		u, v = cadcore.Vec3{X: 1, Y: 0, Z: 0}, cadcore.Vec3{X: 0, Y: 1, Z: 0}
	}
	closed := math.Abs(math.Abs(sweep)-2*math.Pi) < 1e-9
	n := segs + 1
	if closed {
		n = segs
	}
	pts := make([]cadcore.Vec3, n)
	for i := range n {
		th := start + sweep*float64(i)/float64(segs)
		p := center.Add(u.Scale(rx * math.Cos(th))).Add(v.Scale(ry * math.Sin(th)))
		pts[i] = c.pt(p)
	}
	return pts, closed, true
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
