package scenecamsolve

import (
	"fmt"
	"math"
)

// Segment is an image line segment x1, y1, x2, y2 in pixels, along a world axis and drawn from its negative end towards its positive one, so it tells which way the axis points.
type Segment [4]float64

// ScaleRef is a known length along a world axis: From and To are the image points of two points on the axis's line through the origin, Length world units apart.
type ScaleRef struct {
	Axis     int
	From, To [2]float64
	Length   float64
}

// VanishingInput is what SolveVanishing reads: a Width x Height image's segments along at least two of the world axes, and optionally the principal point, the origin's image point and a known length.
type VanishingInput struct {
	Width, Height int
	// Lines holds each world axis's segments, x, y and z; an axis is used when it has at least two.
	Lines [3][]Segment
	// Principal is the principal point; nil solves it from three axes' vanishing points, else takes the image's centre.
	Principal *[2]float64
	// Origin is where the world origin appears; nil takes the principal point.
	Origin *[2]float64
	Scale  *ScaleRef
}

// maxVanishingDistance bounds how far from the image's centre, in image sizes, a vanishing point may lie before its lines count as parallel: a farther one puts the focal length beyond any lens and makes it hang on a fraction of a pixel.
const maxVanishingDistance = 100

// SolveVanishing matches a camera to vanishing lines. Two axes' vanishing points v1 and v2 and the principal point p give the focal length, f² = -(v1 - p)·(v2 - p), since the directions (v - p, -f) towards them are perpendicular; three give the principal point as their triangle's orthocentre. The directions are the camera's view of the world axes, which fixes the rotation, and the origin's image point and a known length fix the position.
func SolveVanishing(in VanishingInput) (Solution, error) {
	if in.Width <= 0 || in.Height <= 0 {
		return Solution{}, fmt.Errorf("the image is %dx%d; it needs a positive size", in.Width, in.Height)
	}
	var axes []int
	var vps [3]vec2
	sol := Solution{Method: "vanishing"}
	for a, segs := range in.Lines {
		switch {
		case len(segs) == 0:
			continue
		case len(segs) == 1:
			return Solution{}, fmt.Errorf("the %s axis has one line; a vanishing point needs at least two", AxisName(a))
		}
		v, err := vanishingPoint(segs, in.Width, in.Height)
		if err != nil {
			return Solution{}, fmt.Errorf("the %s lines: %w", AxisName(a), err)
		}
		vps[a] = v
		axes = append(axes, a)
		sol.Vanishing[a] = &[2]float64{v[0], v[1]}
	}
	if len(axes) < 2 {
		return Solution{}, fmt.Errorf("lines along %d axis; give at least two lines along each of two perpendicular axes", len(axes))
	}
	pp := vec2{float64(in.Width) / 2, float64(in.Height) / 2}
	switch {
	case in.Principal != nil:
		pp = *in.Principal
	case len(axes) == 3:
		h, ok := orthocentre(vps[0], vps[1], vps[2])
		if !ok {
			return Solution{}, fmt.Errorf("the three vanishing points lie on one line, so they give no principal point; leave one axis's lines out, or give principalPoint")
		}
		pp, sol.PrincipalSolved = h, true
	}
	// The focal length from every pair of axes; with the orthocentre they agree exactly.
	f2, pairs := 0.0, 0
	for i := range axes {
		for j := i + 1; j < len(axes); j++ {
			a, b := vps[axes[i]], vps[axes[j]]
			d := -((a[0]-pp[0])*(b[0]-pp[0]) + (a[1]-pp[1])*(b[1]-pp[1]))
			if !(d > 0) {
				return Solution{}, fmt.Errorf("the %s and %s vanishing points, (%.1f, %.1f) and (%.1f, %.1f), lie on the same side of the principal point (%.1f, %.1f), which no focal length makes perpendicular; check that the lines run along perpendicular axes and that the principal point is right", AxisName(axes[i]), AxisName(axes[j]), a[0], a[1], b[0], b[1], pp[0], pp[1])
			}
			f2 += d
			pairs++
		}
	}
	f := math.Sqrt(f2 / float64(pairs))
	// Each axis's direction in the camera's right, up and backward frame, signed by the way its segments are drawn.
	var dirs [3]vec3
	for _, a := range axes {
		v := vps[a]
		d := unit(vec3{v[0] - pp[0], pp[1] - v[1], -f})
		if lineSign(in.Lines[a], v) < 0 {
			d = scale(d, -1)
		}
		dirs[a] = d
	}
	if len(axes) == 2 {
		k := 3 - axes[0] - axes[1]
		dirs[k] = cross(dirs[(k+1)%3], dirs[(k+2)%3])
	} else if dot(cross(dirs[0], dirs[1]), dirs[2]) <= 0 {
		return Solution{}, fmt.Errorf("the x, y and z lines point along a left-handed frame; draw each axis's segments towards its positive end, and reverse the segments of the axis drawn the wrong way")
	}
	// The world-to-camera rotation has the world axes' camera directions as columns.
	rot, ok := nearestRotation(transpose(mat3{dirs[0], dirs[1], dirs[2]}))
	if !ok {
		return Solution{}, fmt.Errorf("the vanishing directions do not form a rotation; check the lines")
	}
	origin := pp
	if in.Origin != nil {
		origin = *in.Origin
	}
	unitCam := cameraFrom(f, pp, rot, vec3{})
	toOrigin := unitCam.Ray(origin)
	// The camera at unit depth from the origin, then scaled about the origin.
	pos := scale(toOrigin, -1)
	k := UnscaledDistance / norm(toOrigin)
	var scaleRes []Residual
	if in.Scale != nil {
		s := in.Scale
		if s.Axis < 0 || s.Axis > 2 || !(s.Length > 0) {
			return Solution{}, fmt.Errorf("the scale needs an axis x, y or z and a positive length")
		}
		e := vec3{}
		e[s.Axis] = 1
		cam := cameraFrom(f, pp, rot, pos)
		t0, ok0 := axisParam(cam, s.From, e)
		t1, ok1 := axisParam(cam, s.To, e)
		if !ok0 || !ok1 {
			return Solution{}, fmt.Errorf("the scale's %s axis runs straight at the camera, so lengths along it do not show; measure along another axis", AxisName(s.Axis))
		}
		if math.Abs(t1-t0) < 1e-9 {
			return Solution{}, fmt.Errorf("the scale's two points are the same point of the %s axis; give two points a known length apart", AxisName(s.Axis))
		}
		k = s.Length / math.Abs(t1-t0)
		sol.Scaled = true
		final := cameraFrom(f, pp, rot, scale(pos, k))
		for i, px := range [2]vec2{s.From, s.To} {
			t := [2]float64{t0, t1}[i] * k
			q, _ := final.Project(scale(e, t))
			scaleRes = append(scaleRes, Residual{Kind: "scale", Axis: AxisName(s.Axis), Index: i, Pixels: math.Hypot(q[0]-px[0], q[1]-px[1])})
		}
	}
	sol.Camera = cameraFrom(f, pp, rot, scale(pos, k))
	for _, a := range axes {
		for i, sg := range in.Lines[a] {
			sol.Residuals = append(sol.Residuals, Residual{Kind: "line", Axis: AxisName(a), Index: i, Pixels: lineResidual(sg, vps[a])})
		}
	}
	sol.Residuals = append(sol.Residuals, scaleRes...)
	sol.summarise()
	return sol, nil
}

// vanishingPoint is the point nearest, in the least-squares sense, to every segment's line, worked in coordinates centred on the image and scaled by its larger side so the normal equations stay well conditioned.
func vanishingPoint(segs []Segment, w, h int) (vec2, error) {
	cx, cy, s := float64(w)/2, float64(h)/2, float64(max(w, h))
	var a, b, d, e0, e1 float64
	for i, sg := range segs {
		x1, y1 := (sg[0]-cx)/s, (sg[1]-cy)/s
		x2, y2 := (sg[2]-cx)/s, (sg[3]-cy)/s
		for _, v := range sg {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return vec2{}, fmt.Errorf("line %d has a coordinate that is not a finite number", i)
			}
		}
		l := math.Hypot(x2-x1, y2-y1)
		if l*s < 1 {
			return vec2{}, fmt.Errorf("line %d is shorter than a pixel", i)
		}
		nx, ny := -(y2-y1)/l, (x2-x1)/l
		c := -(nx*x1 + ny*y1)
		a += nx * nx
		b += nx * ny
		d += ny * ny
		e0 -= nx * c
		e1 -= ny * c
	}
	det := a*d - b*b
	// det is the sum over pairs of lines of the squared sine of the angle between them, so its root, over the number of lines, is the lines' typical spread in radians.
	spread := math.Sqrt(max(det, 0)) / float64(len(segs))
	vx, vy := (d*e0-b*e1)/det, (a*e1-b*e0)/det
	if !(spread > 1e-9) || math.Hypot(vx, vy) > maxVanishingDistance {
		return vec2{}, fmt.Errorf("they are parallel in the image, so their vanishing point is at infinity and gives no focal length; a view that keeps this axis parallel to the image needs lines along the other two axes, or point correspondences")
	}
	return vec2{cx + vx*s, cy + vy*s}, nil
}

// lineSign is +1 when the segments, drawn from the axis's negative end, run towards their vanishing point v, so the axis points away from the camera, and -1 when they run away from it; each segment votes by its length.
func lineSign(segs []Segment, v vec2) float64 {
	vote := 0.0
	for _, sg := range segs {
		mx, my := (sg[0]+sg[2])/2, (sg[1]+sg[3])/2
		dx, dy := sg[2]-sg[0], sg[3]-sg[1]
		tx, ty := v[0]-mx, v[1]-my
		l := math.Hypot(tx, ty)
		if l == 0 {
			continue
		}
		vote += (dx*tx + dy*ty) / l
	}
	if vote < 0 {
		return -1
	}
	return 1
}

// lineResidual is how far the segment's endpoints lie from the line through its midpoint and its vanishing point v, in pixels.
func lineResidual(sg Segment, v vec2) float64 {
	mx, my := (sg[0]+sg[2])/2, (sg[1]+sg[3])/2
	tx, ty := v[0]-mx, v[1]-my
	l := math.Hypot(tx, ty)
	if l == 0 {
		return 0
	}
	return math.Abs((sg[0]-mx)*ty-(sg[1]-my)*tx) / l
}

// orthocentre is the orthocentre of the triangle abc, false when it is degenerate.
func orthocentre(a, b, c vec2) (vec2, bool) {
	// (h - a)·(b - c) = 0 and (h - b)·(a - c) = 0.
	m00, m01 := b[0]-c[0], b[1]-c[1]
	m10, m11 := a[0]-c[0], a[1]-c[1]
	r0 := a[0]*m00 + a[1]*m01
	r1 := b[0]*m10 + b[1]*m11
	det := m00*m11 - m01*m10
	scaleSq := (m00*m00 + m01*m01) * (m10*m10 + m11*m11)
	if math.Abs(det) < 1e-9*math.Sqrt(scaleSq) {
		return vec2{}, false
	}
	return vec2{(r0*m11 - m01*r1) / det, (m00*r1 - m10*r0) / det}, true
}

// axisParam is the parameter t of the point t·e of the axis line through the origin nearest the ray through image point px.
func axisParam(cam Camera, px vec2, e vec3) (float64, bool) {
	r := cam.Ray(px)
	w0 := cam.Position
	a, b := dot(r, r), dot(r, e)
	d, f := dot(r, w0), dot(e, w0)
	den := a - b*b
	if den < 1e-12*a {
		return 0, false
	}
	return (a*f - b*d) / den, true
}
