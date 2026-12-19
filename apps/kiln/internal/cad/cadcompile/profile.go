package cadcompile

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// evalProfile evaluates and draws a profile declaration. closed profiles (extrude2d outlines, holes and sweep sections) join their last point to their first; an open one (a revolve's [r, h] outline) is closed only when its last point repeats its first or it is a shape, and is then returned with the first point repeated.
func (c *compiler) evalProfile(pd cadcore.ProfileDecl, closed bool, vars map[string]float64, field, obj string) ([]cadcore.Vec2, bool) {
	if !pd.Set {
		return nil, true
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
		if !okS || !okR || !okZ || !okC {
			return nil, false
		}
		pts, err := cadcore.ShapeProfile(pd.Shape, size, r, ctr, segs)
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

func (c *compiler) evalVec2(v cadcore.Vec2Expr, vars map[string]float64, field, obj string) (cadcore.Vec2, bool) {
	x, okX := c.eval(v.X, vars, field, obj)
	y, okY := c.eval(v.Y, vars, field, obj)
	return cadcore.Vec2{X: x, Y: y}, okX && okY
}
