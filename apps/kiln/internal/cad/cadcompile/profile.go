package cadcompile

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// evalProfile evaluates and draws a profile declaration. closed profiles (extrude2d outlines, holes and sweep sections) join their last point to their first; an open one (a revolve's [r, h] outline) is closed only when its last point repeats its first or it is a shape, and is then returned with the first point repeated.
func (c *compiler) evalProfile(pd cadcore.ProfileDecl, closed bool, vars map[string]float64, field, obj string) ([]cadcore.Vec2, bool) {
	if !pd.Set {
		return nil, true
	}
	if pd.Shape == "smooth" {
		pts, ok := c.smoothProfile(pd.Points, pd.Segments, closed, closed, pd.Span, vars, field+".smooth", obj)
		return pts, ok
	}
	if pd.Shape != "" {
		segs, okS := c.evalIntOpt(pd.Segments, cadcore.DefaultArcSegments, vars, field+".segments", obj)
		r, okR := c.evalOpt(pd.Radius, 0, vars, field+".radius", obj)
		var size, ctr cadcore.Vec2
		okZ, okC := true, true
		if pd.Shape != "circle" {
			size, okZ = c.evalVec2(pd.Size, vars, field+"."+pd.Shape, obj)
		}
		if pd.HasCenter {
			ctr, okC = c.evalVec2(pd.Center, vars, field+".center", obj)
		}
		turns, okT := c.evalOpt(pd.Turns, 0, vars, field+".turns", obj)
		wide, okW := c.evalOpt(pd.Width, 0, vars, field+".width", obj)
		if !okS || !okR || !okZ || !okC || !okT || !okW {
			return nil, false
		}
		pts, err := cadcore.ShapeProfile(pd.Shape, size, r, ctr, segs, turns, wide)
		if err != nil {
			c.err(diag.CodeCADGeometry, pd.Span, field, obj, err.Error(), "")
			return nil, false
		}
		if !closed {
			pts = append(pts, pts[0])
		}
		return pts, true
	}
	verts := make([]cadcore.ProfileVert, 0, len(pd.Entries))
	okAll := true
	for i, e := range pd.Entries {
		ef := fmt.Sprintf("%s[%d]", field, i)
		if e.Kind == "smooth" {
			pts, ok := c.smoothProfile(e.Points, e.Segments, false, closed, e.Span, vars, ef+".smooth", obj)
			if !ok {
				okAll = false
				continue
			}
			for k, p := range pts {
				if k == 0 && len(verts) > 0 && verts[len(verts)-1].P.Sub(p).LenSq() < 1e-24 {
					// The stretch starts at the point before it.
					continue
				}
				verts = append(verts, cadcore.ProfileVert{P: p, Curved: k > 0, Span: e.Span})
			}
			continue
		}
		segs, okS := c.evalIntOpt(e.Segments, cadcore.DefaultArcSegments, vars, ef+".segments", obj)
		if !okS {
			okAll = false
			continue
		}
		if segs < 3 {
			c.err(diag.CodeCADGeometry, e.Segments.Span, ef+".segments", obj, fmt.Sprintf("segments is per full turn and must be at least 3, got %d", segs), "")
			okAll = false
			continue
		}
		switch e.Kind {
		case "point", "arc":
			p, ok := c.evalVec2(e.Point, vars, ef, obj)
			if !ok {
				okAll = false
				continue
			}
			v := cadcore.ProfileVert{P: p, Span: e.Span}
			if e.Kind == "arc" {
				a := &cadcore.ProfileArc{HasThrough: e.HasThrough, CW: e.CW, Segs: segs}
				if e.HasThrough {
					a.Through, ok = c.evalVec2(e.Through, vars, ef+".through", obj)
				} else {
					a.Radius, ok = c.eval(e.Radius, vars, ef+".radius", obj)
					if ok && a.Radius <= 0 {
						c.err(diag.CodeCADGeometry, e.Radius.Span, ef+".radius", obj, fmt.Sprintf("arc radius must be positive, got %g", a.Radius), "set cw: true to bend the arc the other way")
						ok = false
					}
				}
				if !ok {
					okAll = false
					continue
				}
				v.Arc = a
			}
			verts = append(verts, v)
		case "fillet":
			r, ok := c.eval(e.Radius, vars, ef+".fillet", obj)
			if !ok {
				okAll = false
				continue
			}
			if len(verts) == 0 {
				c.err(diag.CodeCADGeometry, e.Span, ef, obj, "a fillet rounds the point before it, and there is none", "put {fillet: r} after the point it rounds")
				okAll = false
				continue
			}
			last := &verts[len(verts)-1]
			if last.Fillet > 0 {
				c.err(diag.CodeCADGeometry, e.Span, ef, obj, "this point already has a fillet", "")
				okAll = false
				continue
			}
			if r < 0 {
				c.err(diag.CodeCADGeometry, e.Span, ef, obj, fmt.Sprintf("fillet radius must not be negative, got %g", r), "")
				okAll = false
				continue
			}
			last.Fillet, last.FilletSegs, last.FilletSpan = r, segs, e.Span
		}
	}
	if !okAll {
		return nil, false
	}
	repeats := len(verts) >= 2 && verts[len(verts)-1].P.Sub(verts[0].P).LenSq() < 1e-24
	pts, err := cadcore.ExpandProfile(verts, closed)
	if err != nil {
		pe, _ := err.(*cadcore.ProfileError)
		c.err(diag.CodeCADGeometry, pe.Span, field, obj, pe.Msg, pe.Fix)
		return nil, false
	}
	if !closed && repeats && len(pts) > 0 {
		pts = append(pts, pts[0])
	}
	return pts, true
}

// A smooth stretch of a profile is cut into pieces that turn by no more than smoothTurn radians, at most mostSmoothSegments between two of its points.
const (
	smoothTurn         = 0.14
	mostSmoothSegments = 64
)

// smoothProfile samples the curve through the points of a smooth profile or stretch of one, the spline a sweep's smooth path follows. loop joins its last point to its first. An open outline, one that is revolved unless inClosed, meets the axis at a right angle where it ends on it, so that a dome has no peak.
func (c *compiler) smoothProfile(es []cadcore.Vec2Expr, segments cadcore.Expr, loop, inClosed bool, sp cadcore.Span, vars map[string]float64, field, obj string) ([]cadcore.Vec2, bool) {
	flat, ok := c.evalVec2Slice(es, vars, field, obj)
	if !ok {
		return nil, false
	}
	n := len(flat)
	if loop && n > 2 && flat[n-1].Sub(flat[0]).LenSq() < 1e-24 {
		n--
	}
	ctrl := make([]cadcore.Vec3, n)
	for i := range ctrl {
		ctrl[i] = cadcore.Vec3{X: flat[i].X, Y: flat[i].Y}
	}
	segs, ok := c.evalIntOpt(segments, 0, vars, field+".segments", obj)
	if !ok {
		return nil, false
	}
	if segs < 0 || segs == 0 && segments.Set || segs > mostSmoothSegments {
		c.err(diag.CodeCADGeometry, segments.Span, field+".segments", obj, fmt.Sprintf("segments of a smooth stretch is per span between two points and must be 1 to %d, got %d", mostSmoothSegments, segs), "leave segments out to cut the curve as finely as it turns")
		return nil, false
	}
	for i := range smoothSpans(n, loop) {
		if ctrl[i].Sub(ctrl[(i+1)%n]).Len() < 1e-12 {
			c.err(diag.CodeCADGeometry, sp, field, obj, fmt.Sprintf("points %d and %d of a smooth stretch are the same", i, (i+1)%n), "remove one of them")
			return nil, false
		}
	}
	out := make([]cadcore.Vec2, 0, 8*n)
	for i := range smoothSpans(n, loop) {
		p0, p1, p2, p3 := smoothNeighbours(ctrl, i, loop)
		if !inClosed && i == 0 && p1.X == 0 {
			p0 = cadcore.Vec3{X: -p2.X, Y: p2.Y}
		}
		if !inClosed && i == n-2 && p2.X == 0 {
			p3 = cadcore.Vec3{X: -p1.X, Y: p1.Y}
		}
		k := segs
		if k == 0 {
			k = smoothCuts(p0, p1, p2, p3)
		}
		for j := range k {
			p := catmullRom(p0, p1, p2, p3, float64(j)/float64(k))
			if !inClosed {
				p.X = max(p.X, 0)
			}
			out = append(out, cadcore.Vec2{X: p.X, Y: p.Y})
		}
	}
	if !loop {
		out = append(out, flat[n-1])
	}
	return out, true
}

// smoothCuts is how many pieces the span from p1 to p2 takes to turn by no more than smoothTurn from one to the next.
func smoothCuts(p0, p1, p2, p3 cadcore.Vec3) int {
	const probe = 2 * mostSmoothSegments
	turn, last := 0.0, cadcore.Vec3{}
	steepest := 0.0
	for j := range probe {
		d := catmullRom(p0, p1, p2, p3, float64(j+1)/probe).Sub(catmullRom(p0, p1, p2, p3, float64(j)/probe))
		if l := d.Len(); l > 0 {
			d = d.Scale(1 / l)
		}
		if j > 0 {
			t := math.Acos(min(1, max(-1, d.Dot(last))))
			turn, steepest = turn+t, max(steepest, t)
		}
		last = d
	}
	// Where the curve turns most, a piece is as long as anywhere else.
	k := math.Ceil(max(turn, steepest*probe) / smoothTurn)
	return min(max(int(k), smoothSegments/2), mostSmoothSegments)
}

func (c *compiler) evalVec2(v cadcore.Vec2Expr, vars map[string]float64, field, obj string) (cadcore.Vec2, bool) {
	x, okX := c.eval(v.X, vars, field, obj)
	y, okY := c.eval(v.Y, vars, field, obj)
	return cadcore.Vec2{X: x, Y: y}, okX && okY
}
