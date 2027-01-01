package cadcompile

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// extrude is an extrude2d with its holes. A hole that reaches over the outline, or into another one, is cut as the opening it draws: a notch in the edge, or one hole of both. One that lies beside the outline, or cuts the part in two, is reported with what would fit, and the mesh is nil.
func (c *compiler) extrude(pd cadcore.PartDecl, outer []cadcore.Vec2, holes [][]cadcore.Vec2, height float64, obj string) (*cadcore.PolyMesh, error) {
	if len(outer) < 3 {
		return cadcore.Extrude2D(outer, holes, height)
	}
	var whole, open [][]cadcore.Vec2
	var opened []int
	for i, h := range holes {
		if len(h) < 3 || fitsOutline(h, outer) {
			meets := false
			for _, o := range whole {
				meets = meets || len(h) > 2 && len(o) > 2 && (outlinesCross(h, o) || insideOutline(h[0], o) || insideOutline(o[0], h))
			}
			if !meets {
				whole = append(whole, h)
				continue
			}
		} else if !outlinesCross(h, outer) && !insideOutline(outer[0], h) && !anyInside(h, outer) {
			c.misplacedHole(pd, i, h, outer, obj, "lies beside the outline")
			return nil, nil
		}
		open, opened = append(open, h), append(opened, i)
	}
	mesh, err := cadcore.Extrude2D(outer, whole, height)
	for i, h := range open {
		if err != nil {
			return nil, err
		}
		tool, terr := cadcore.Extrude2D(h, nil, height*1.5)
		if terr != nil {
			return nil, terr
		}
		for k := range tool.Faces {
			if tool.Faces[k].Tag == "sides" {
				tool.Faces[k].Tag = "inner"
			}
		}
		shells := mesh.CheckTopology().Shells
		mesh, err = cadcore.Boolean(mesh, tool, cadcore.BoolSubtract)
		if err != nil || mesh == nil || len(mesh.Faces) == 0 || mesh.CheckTopology().Shells > shells {
			c.misplacedHole(pd, opened[i], h, outer, obj, "cuts through the whole of the outline")
			return nil, nil
		}
	}
	return mesh, err
}

// misplacedHole reports hole i of an extrude2d, h, which does not fit the outline outer: what it did, how large both are, and the line that makes it fit.
func (c *compiler) misplacedHole(pd cadcore.PartDecl, i int, h, outer []cadcore.Vec2, obj, did string) {
	lo, hi := outlineBounds(h)
	oLo, oHi := outlineBounds(outer)
	size, at := hi.Sub(lo), lo.Add(hi).Scale(.5)
	moved := func(by cadcore.Vec2) []cadcore.Vec2 {
		out := make([]cadcore.Vec2, len(h))
		for k, p := range h {
			out[k] = p.Add(by)
		}
		return out
	}
	turned := make([]cadcore.Vec2, len(h))
	for k, p := range h {
		turned[k] = cadcore.Vec2{X: at.X + p.Y - at.Y, Y: at.Y + p.X - at.X}
	}
	shape := pd.Holes[i].Shape
	fix := "make the hole smaller, or draw the opening in the profile itself"
	if (shape == "rect" || shape == "oval") && fitsOutline(turned, outer) {
		fix = fmt.Sprintf("it fits with its sides the other way round, %s: [%.4g, %.4g], the first along x and the second along y", shape, size.Y, size.X)
	} else {
		// The nearest place for it, on a grid over the outline.
		const steps = 48
		best, near := math.Inf(1), cadcore.Vec2{}
		for a := range steps + 1 {
			for b := range steps + 1 {
				by := cadcore.Vec2{X: oLo.X + (oHi.X-oLo.X)*float64(a)/steps, Y: oLo.Y + (oHi.Y-oLo.Y)*float64(b)/steps}.Sub(at)
				if l := by.Len(); l < best && fitsOutline(moved(by), outer) {
					best, near = l, by
				}
			}
		}
		if !math.IsInf(best, 1) {
			fix = fmt.Sprintf("the nearest place where it fits is around [%.4g, %.4g]", at.X+near.X, at.Y+near.Y)
			if pd.Holes[i].HasCenter {
				fix = fmt.Sprintf("the nearest place where it fits is center: [%.4g, %.4g]", at.X+near.X, at.Y+near.Y)
			}
		}
	}
	c.err(diag.CodeCADGeometry, pd.Holes[i].Span, fmt.Sprintf("holes[%d]", i), obj,
		fmt.Sprintf("hole %d of %q, %.4g x %.4g around [%.4g, %.4g], %s, which goes from [%.4g, %.4g] to [%.4g, %.4g]", i+1, obj, size.X, size.Y, at.X, at.Y, did, oLo.X, oLo.Y, oHi.X, oHi.Y), fix)
}

// fitsOutline reports whether the closed outline h lies within outer without touching it.
func fitsOutline(h, outer []cadcore.Vec2) bool {
	for _, p := range h {
		if !insideOutline(p, outer) {
			return false
		}
	}
	return !outlinesCross(h, outer)
}

func anyInside(h, outer []cadcore.Vec2) bool {
	for _, p := range h {
		if insideOutline(p, outer) {
			return true
		}
	}
	return false
}

// insideOutline reports whether p lies within the closed outline o and not on it.
func insideOutline(p cadcore.Vec2, o []cadcore.Vec2) bool {
	in := false
	for i, a := range o {
		b := o[(i+1)%len(o)]
		d := b.Sub(a)
		if l := d.LenSq(); l > 0 {
			t := min(max(p.Sub(a).Dot(d)/l, 0), 1)
			if p.Sub(a.Add(d.Scale(t))).LenSq() < 1e-18*l {
				return false
			}
		}
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < a.X+(p.Y-a.Y)*d.X/d.Y {
			in = !in
		}
	}
	return in
}

// outlinesCross reports whether a side of the closed outline a passes through one of b.
func outlinesCross(a, b []cadcore.Vec2) bool {
	side := func(p, q, r cadcore.Vec2) bool { return q.Sub(p).Cross(r.Sub(p)) > 0 }
	for i, p := range a {
		q := a[(i+1)%len(a)]
		for j, r := range b {
			s := b[(j+1)%len(b)]
			if side(p, q, r) != side(p, q, s) && side(r, s, p) != side(r, s, q) {
				return true
			}
		}
	}
	return false
}

func outlineBounds(o []cadcore.Vec2) (lo, hi cadcore.Vec2) {
	lo, hi = o[0], o[0]
	for _, p := range o {
		lo = cadcore.Vec2{X: min(lo.X, p.X), Y: min(lo.Y, p.Y)}
		hi = cadcore.Vec2{X: max(hi.X, p.X), Y: max(hi.Y, p.Y)}
	}
	return lo, hi
}
