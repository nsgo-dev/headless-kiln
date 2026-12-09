package cad

import (
	"math"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// The compiler builds in kiln's +Y-up frame. A file declared up: z is read through the rotation taking +Z to +Y, (x, y, z) -> (x, z, -y), so every point, extent, axis and rotation the author writes keeps its meaning and the result is the same solid stood up the way glTF expects. Face and selector names such as top, bottom and front mean up, down and toward the viewer in either frame, so only signed axis names need mapping.

// zUpToY and yToZUp are the rotations between a Z-up file's frame and kiln's.
var (
	zUpToY = Mat4{{1, 0, 0, 0}, {0, 0, 1, 0}, {0, -1, 0, 0}, {0, 0, 0, 1}}
	yToZUp = Mat4{{1, 0, 0, 0}, {0, 0, -1, 0}, {0, 1, 0, 0}, {0, 0, 0, 1}}
)

// pt maps a point or direction written in the file to kiln's frame.
func (c *compiler) pt(v Vec3) Vec3 {
	if !c.zUp {
		return v
	}
	return Vec3{v.X, v.Z, -v.Y}
}

// ptBack maps a point in kiln's frame to the file's, for diagnostics.
func (c *compiler) ptBack(v Vec3) Vec3 {
	if !c.zUp {
		return v
	}
	return Vec3{v.X, -v.Z, v.Y}
}

// extent maps a per-axis size, scale or count written in the file to kiln's frame.
func (c *compiler) extent(v Vec3) Vec3 {
	if !c.zUp {
		return v
	}
	return Vec3{v.X, v.Z, v.Y}
}

// rotation maps a rotation written in the file to kiln's frame.
func (c *compiler) rotation(m Mat4) Mat4 {
	if !c.zUp {
		return m
	}
	return zUpToY.Mul(m).Mul(yToZUp)
}

// upAxis is the file's name for its up axis.
func (c *compiler) upAxis() string {
	if c.zUp {
		return "z"
	}
	return "y"
}

// axisDir is the unit vector in kiln's frame of an axis named in the file; "" is the file's up axis.
func (c *compiler) axisDir(name string) Vec3 {
	switch name {
	case "x":
		return Vec3{1, 0, 0}
	case "y":
		return c.pt(Vec3{0, 1, 0})
	case "z":
		return c.pt(Vec3{0, 0, 1})
	}
	return Vec3{0, 1, 0}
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
func (c *compiler) region(rf RegionFilter) RegionFilter {
	if !c.zUp {
		return rf
	}
	var out RegionFilter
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
func (c *compiler) fmtBBox(b BBox) string {
	fb := EmptyBBox()
	fb.Expand(c.ptBack(b.Min))
	fb.Expand(c.ptBack(b.Max))
	return fmtBBox(fb)
}

// yOnto is the exact rotation taking +Y onto the axis-aligned unit vector d.
func yOnto(d Vec3) Mat4 {
	switch {
	case d.X > 0.5:
		return Mat4{{0, 1, 0, 0}, {-1, 0, 0, 0}, {0, 0, 1, 0}, {0, 0, 0, 1}}
	case d.X < -0.5:
		return Mat4{{0, -1, 0, 0}, {1, 0, 0, 0}, {0, 0, 1, 0}, {0, 0, 0, 1}}
	case d.Z > 0.5:
		return Mat4{{1, 0, 0, 0}, {0, 0, -1, 0}, {0, 1, 0, 0}, {0, 0, 0, 1}}
	case d.Z < -0.5:
		return Mat4{{1, 0, 0, 0}, {0, 0, 1, 0}, {0, -1, 0, 0}, {0, 0, 0, 1}}
	case d.Y < -0.5:
		return Mat4{{1, 0, 0, 0}, {0, -1, 0, 0}, {0, 0, -1, 0}, {0, 0, 0, 1}}
	}
	return Mat4Identity()
}

// curvePoints samples an arc or ellipse path written in the file, in kiln's frame, and reports whether it closes.
func (c *compiler) curvePoints(cs CurveSpec, vars map[string]float64, obj string) ([]Vec3, bool, bool) {
	field := "path"
	var rx, ry float64
	if cs.Ellipse {
		r, ok := c.evalVec2Slice([]Vec2Expr{cs.Radii}, vars, field+".ellipse", obj)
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
	center := Vec3{}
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
	var u, v Vec3
	switch cs.Plane {
	case "xz":
		u, v = Vec3{1, 0, 0}, Vec3{0, 0, 1}
	case "yz":
		u, v = Vec3{0, 1, 0}, Vec3{0, 0, 1}
	default:
		u, v = Vec3{1, 0, 0}, Vec3{0, 1, 0}
	}
	closed := math.Abs(math.Abs(sweep)-2*math.Pi) < 1e-9
	n := segs + 1
	if closed {
		n = segs
	}
	pts := make([]Vec3, n)
	for i := range n {
		th := start + sweep*float64(i)/float64(segs)
		p := center.Add(u.Scale(rx * math.Cos(th))).Add(v.Scale(ry * math.Sin(th)))
		pts[i] = c.pt(p)
	}
	return pts, closed, true
}

// evalAngle evaluates an angle given in radians or degrees, def when neither is set.
func (c *compiler) evalAngle(rad, deg Expr, def float64, vars map[string]float64, field, obj string) (float64, bool) {
	switch {
	case rad.Set:
		return c.eval(rad, vars, field, obj)
	case deg.Set:
		d, ok := c.eval(deg, vars, field+"Deg", obj)
		return d * math.Pi / 180, ok
	}
	return def, true
}
