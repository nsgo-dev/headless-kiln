package blendcurve

import "math"

// TwistMode is how a 3D curve's normals turn along it (Curve.twist_mode).
type TwistMode int

// Twist modes.
const (
	ZUp     TwistMode = 0
	Minimum TwistMode = 3
	Tangent TwistMode = 4
)

// TaperMode is how a taper object's radius combines with the points' own radius (Curve.taper_radius_mode).
type TaperMode int

// Taper radius modes.
const (
	TaperOverride TaperMode = 0
	TaperMultiply TaperMode = 1
	TaperAdd      TaperMode = 2
)

// Curve is a curve object's data: its splines and how they are swept into a surface.
type Curve struct {
	Splines []Spline
	// ThreeD is a 3D curve: it twists and tilts; a 2D one stays flat and can be filled.
	ThreeD bool
	// Front and Back are the fill mode: a 2D curve's filled faces, and which side of the round bevel is kept (both: the outer half, one: that quarter).
	Front, Back bool
	// FillCaps closes the ends of an open curve swept with a profile of three points or more, an open one (a half or quarter bevel) closed by a straight side, as Blender closes it.
	FillCaps bool
	// CDT fills a 2D curve with Blender's CDT fill solver, by FillLoops, outlines that cross split where they do, by the Non-Zero fill rule with NonZero and else Even-Odd; without it the fill is the Sweep Line solver's, each outline at an even depth of nesting less those directly inside it.
	CDT, NonZero bool
	// Extrude and Depth are the round bevel's extrusion and depth, BevelResolution the points per quarter circle less two, Offset moves the profile sideways.
	Extrude, Depth  float64
	BevelResolution int
	Offset          float64
	Twist           TwistMode
	// Profile, when set, replaces the round bevel: the outlines of a bevel object, in its X (out) and Y (up).
	Profile []Outline
	// CustomProfile, when set, replaces the round bevel's quarter circle with a custom profile's samples (SampleProfile), BevelResolution+2 points from (1, 0) to (0, 1), mirrored into each quarter.
	CustomProfile [][2]float64
	// Taper is the first evaluated outline of the taper object, nil for none; its Y along its X scales the bevel from the curve's start to its end.
	Taper     []Vec3
	TaperMode TaperMode
}

// Outline is one profile outline, in the bevel's plane.
type Outline struct {
	Points [][2]float64
	Closed bool
}

// Path is one spline as the bevel sweep sees it: its evaluated points without consecutive duplicates, each with its direction and the normal its profile's Y follows.
type Path struct {
	Spline int
	Cyclic bool
	Points []PathPoint
	// start and end are the spline's tangents at its ends, which an open path's end points take as their directions.
	start, end Vec3
	// reversed says orient2D turned the points round, so the Non-Zero fill rule winds them back the spline's way.
	reversed bool
}

// PathPoint is one point of a Path. Side is the profile's X direction: in 3D, Normal × Dir; in 2D, the offset direction in the XY plane, lengthened to keep the width at a corner.
type PathPoint struct {
	Sample
	Dir, Normal, Side Vec3
}

// dupeTol is the distance in each axis under which consecutive evaluated points are one.
const dupeTol = 1e-5

// Paths returns the splines as the bevel sweep sees them, which is also the path Blender's Follow Path and Clamp To constraints follow.
func (c *Curve) Paths() []Path {
	var out []Path
	for si := range c.Splines {
		s := &c.Splines[si]
		var smp []Sample
		switch s.Type {
		case Bezier:
			smp = s.bezier(true)
		case NURBS:
			smp = s.nurbs(true)
		default:
			smp = s.poly()
		}
		p := Path{Spline: si, Cyclic: s.U.Cyclic}
		p.start, p.end = s.endTangents()
		n := len(smp)
		for i := range n {
			prev := i - 1
			if prev < 0 {
				if !p.Cyclic {
					p.Points = append(p.Points, PathPoint{Sample: smp[i]})
					continue
				}
				prev = n - 1
			}
			a, b := smp[prev].Pos, smp[i].Pos
			if n > 1 && math.Abs(a[0]-b[0]) < dupeTol && math.Abs(a[1]-b[1]) < dupeTol && math.Abs(a[2]-b[2]) < dupeTol {
				continue
			}
			p.Points = append(p.Points, PathPoint{Sample: smp[i]})
		}
		if len(p.Points) == 0 {
			continue
		}
		out = append(out, p)
	}
	if !c.ThreeD {
		orient2D(out)
	}
	for i := range out {
		if c.ThreeD {
			c.frames3D(&out[i])
		} else {
			frames2D(&out[i])
		}
	}
	return out
}

// Ends returns the spline's tangents at its start and end, zero for a cyclic spline: Follow Path turns its owner along them at an open path's ends, a 2D one's too, where the 2D sweep takes its end segments instead.
func (p *Path) Ends() (start, end Vec3) { return p.start, p.end }

// Reversed reports whether the path of a closed 2D spline runs from the spline's end to its start, as Blender turns outlines clockwise and holes counter-clockwise.
func (p *Path) Reversed() bool { return p.reversed }

// orient2D turns every closed 2D path clockwise, and every hole (inside an odd number of others) counter-clockwise, as the fill expects.
func orient2D(paths []Path) {
	for i := range paths {
		p := &paths[i]
		if !p.Cyclic || len(p.Points) < 3 {
			continue
		}
		depth := 0
		q := p.Points[0].Pos
		for j := range paths {
			if j != i && paths[j].Cyclic && inside(paths[j].Points, q) {
				depth++
			}
		}
		ccw := area2D(p.Points) > 0
		if ccw == (depth%2 == 0) {
			for a, b := 0, len(p.Points)-1; a < b; a, b = a+1, b-1 {
				p.Points[a], p.Points[b] = p.Points[b], p.Points[a]
			}
			p.reversed = true
		}
	}
}

func area2D(pts []PathPoint) float64 {
	a := 0.0
	for i := range pts {
		p, q := pts[i].Pos, pts[(i+1)%len(pts)].Pos
		a += p[0]*q[1] - q[0]*p[1]
	}
	return a / 2
}

func inside(pts []PathPoint, q Vec3) bool {
	in := false
	for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
		a, b := pts[i].Pos, pts[j].Pos
		if (a[1] > q[1]) != (b[1] > q[1]) && q[0] < (b[0]-a[0])*(q[1]-a[1])/(b[1]-a[1])+a[0] {
			in = !in
		}
	}
	return in
}

// neighbours returns the unit directions into and out of point i.
func neighbours(p *Path, i int, flat bool) (Vec3, Vec3) {
	n := len(p.Points)
	pos := func(k int) Vec3 {
		v := p.Points[((k%n)+n)%n].Pos
		if flat {
			v[2] = 0
		}
		return v
	}
	var in, out Vec3
	switch {
	case n == 1:
		return Vec3{1, 0, 0}, Vec3{1, 0, 0}
	case !p.Cyclic && i == 0:
		in = normalize(sub(pos(1), pos(0)))
		if t := p.start; !flat && length(t) > 0 {
			in = normalize(t)
		}
		out = in
	case !p.Cyclic && i == n-1:
		in = normalize(sub(pos(n-1), pos(n-2)))
		if t := p.end; !flat && length(t) > 0 {
			in = normalize(t)
		}
		out = in
	default:
		in = normalize(sub(pos(i), pos(i-1)))
		out = normalize(sub(pos(i+1), pos(i)))
	}
	return in, out
}

// zUpNormal returns the normal of a frame along d whose normal leans to +Z, -Y for a vertical d.
func zUpNormal(d Vec3) Vec3 {
	n := sub(Vec3{0, 0, 1}, scale(d, d[2]))
	if length(n) < 1e-6 {
		return Vec3{0, -1, 0}
	}
	return normalize(n)
}

func (c *Curve) frames3D(p *Path) {
	n := len(p.Points)
	for i := range n {
		in, out := neighbours(p, i, false)
		d := normalize(add(in, out))
		if length(d) == 0 {
			d = out
		}
		p.Points[i].Dir = d
	}
	switch c.Twist {
	case ZUp:
		for i := range p.Points {
			p.Points[i].Normal = zUpNormal(p.Points[i].Dir)
		}
	default:
		p.Points[0].Normal = zUpNormal(p.Points[0].Dir)
		if p.Cyclic && n > 2 {
			p.Points[0].Normal = transport(zUpNormal(p.Points[n-1].Dir), p.Points[n-1].Dir, p.Points[0].Dir)
		}
		for i := 1; i < n; i++ {
			p.Points[i].Normal = transport(p.Points[i-1].Normal, p.Points[i-1].Dir, p.Points[i].Dir)
		}
		if p.Cyclic && n > 2 {
			// Close the loop: the twist left between the last frame carried round to the first and the first is spread evenly along the spline, point i turning by (i+2)/n of it as Blender's does.
			back := transport(p.Points[n-1].Normal, p.Points[n-1].Dir, p.Points[0].Dir)
			d0 := p.Points[0].Dir
			ang := math.Atan2(dot(cross(back, p.Points[0].Normal), d0), dot(back, p.Points[0].Normal))
			for i := range n {
				pt := &p.Points[i]
				pt.Normal = rotate(pt.Normal, pt.Dir, ang*float64(i+2)/float64(n))
			}
		}
	}
	for i := range p.Points {
		pt := &p.Points[i]
		if pt.Tilt != 0 {
			pt.Normal = rotate(pt.Normal, pt.Dir, pt.Tilt)
		}
		pt.Side = cross(pt.Normal, pt.Dir)
	}
}

// transport carries normal nrm from direction a to direction b by the smallest rotation between them.
func transport(nrm, a, b Vec3) Vec3 {
	axis := cross(a, b)
	s := length(axis)
	c := dot(a, b)
	if s < 1e-12 {
		return nrm
	}
	return rotate(nrm, scale(axis, 1/s), math.Atan2(s, c))
}

func frames2D(p *Path) {
	for i := range p.Points {
		in, out := neighbours(p, i, true)
		m := add(in, out)
		l := length(m)
		pt := &p.Points[i]
		pt.Normal = Vec3{0, 0, 1}
		if l < 1e-9 {
			pt.Dir = out
			pt.Side = Vec3{-out[1], out[0], 0}
			continue
		}
		t := scale(m, 1/l)
		pt.Dir = t
		// The side is lengthened by 1/cos of half the turn, so the width holds across a corner.
		pt.Side = scale(Vec3{-t[1], t[0], 0}, 2/l)
	}
}

// profile returns the round or custom bevel's outlines, or the bevel object's.
func (c *Curve) profile() []Outline {
	if c.Profile != nil {
		return c.Profile
	}
	r, e := c.Depth, c.Extrude
	if r <= 0 {
		if e <= 0 {
			return nil
		}
		return []Outline{{Points: [][2]float64{{0, -e}, {0, e}}}}
	}
	res := max(0, c.BevelResolution)
	q := res + 1
	custom := c.CustomProfile
	if len(custom) != q+1 {
		custom = nil
	}
	// unit is point i of the quarter from angle from: on the circle, or the custom profile mirrored into that quarter, as Blender draws it.
	unit := func(from float64, i int) (float64, float64) {
		if custom == nil {
			a := (from + 90*float64(i)/float64(q)) * math.Pi / 180
			return math.Cos(a), math.Sin(a)
		}
		switch from {
		case -90:
			return custom[q-i][0], -custom[q-i][1]
		case 0:
			return custom[i][0], custom[i][1]
		case 90:
			return -custom[q-i][0], custom[q-i][1]
		}
		return -custom[i][0], -custom[i][1]
	}
	arc := func(center, from float64, skipFirst, skipLast bool) [][2]float64 {
		var pts [][2]float64
		for i := 0; i <= q; i++ {
			if (i == 0 && skipFirst) || (i == q && skipLast) {
				continue
			}
			x, y := unit(from, i)
			pts = append(pts, [2]float64{r * x, center + r*y})
		}
		return pts
	}
	var pts [][2]float64
	switch {
	case c.Front && c.Back:
		pts = append(arc(-e, -90, false, e == 0), arc(e, 0, false, false)...)
	case c.Front:
		if e > 0 {
			pts = append(pts, [2]float64{r, -e})
		}
		pts = append(pts, arc(e, 0, false, false)...)
	case c.Back:
		pts = arc(-e, -90, false, false)
		if e > 0 {
			pts = append(pts, [2]float64{r, e})
		}
	case e == 0 && custom == nil:
		nr := 4 + 2*res
		for k := range nr {
			a := float64(k+1) * 2 * math.Pi / float64(nr)
			pts = append(pts, [2]float64{r * math.Cos(a), r * math.Sin(a)})
		}
		return []Outline{{Points: pts, Closed: true}}
	default:
		// Without extrusion a custom profile's quarters meet, and the points they share are drawn once.
		pts = append(arc(-e, -90, false, false), arc(e, 0, e == 0, false)...)
		pts = append(pts, arc(e, 90, true, false)...)
		pts = append(pts, arc(-e, 180, e == 0, true)...)
		return []Outline{{Points: pts, Closed: true}}
	}
	return []Outline{{Points: pts}}
}

// taperAt reads the taper outline's Y where its X, from its first point's to its last's, reaches f.
func taperAt(taper []Vec3, f float64) float64 {
	if len(taper) == 0 {
		return 1
	}
	minx := taper[0][0]
	dx := taper[len(taper)-1][0] - minx
	if dx <= 0 {
		return 1
	}
	for a, p := range taper {
		fa := (p[0] - minx) / dx
		if fa >= f {
			if a > 0 {
				fb := (taper[a-1][0] - minx) / dx
				if fa != fb {
					return p[1]*(fb-f)/(fb-fa) + taper[a-1][1]*(f-fa)/(fb-fa)
				}
			}
			return p[1]
		}
	}
	return taper[len(taper)-1][1]
}

// scaleAt is the profile's scale at path point i: its radius, or the taper's.
func (c *Curve) scaleAt(p *Path, i int) float64 {
	r := p.Points[i].Radius
	if c.Taper == nil {
		return r
	}
	n := len(p.Points)
	t := taperAt(c.Taper, float64(i)/float64(max(1, n-1)))
	switch c.TaperMode {
	case TaperMultiply:
		return t * r
	case TaperAdd:
		return t + r
	}
	return t
}

// place puts profile point q at path point i, scaled by f.
func (c *Curve) place(pt *PathPoint, q [2]float64, f float64) Vec3 {
	x := (q[0] + c.Offset) * f
	y := q[1] * f
	if c.ThreeD {
		return add(pt.Pos, add(scale(pt.Side, x), scale(pt.Normal, y)))
	}
	return add(pt.Pos, Vec3{pt.Side[0] * x, pt.Side[1] * x, y})
}
