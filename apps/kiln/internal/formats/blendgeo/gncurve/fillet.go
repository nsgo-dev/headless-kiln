package gncurve

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The modes of Fillet Curve, as its Mode menu numbers them.
const (
	filletBezier = 0
	filletPoly   = 1
)

// filletCurve rounds the corners of the curves' control polygons with circular arcs of Radius, read per point: each corner but an open curve's ends becomes the arc's two ends in Bezier mode, or Count+1 points along it in Poly mode, all taking the corner's attributes; a corner of no radius or, in Poly mode, no count stays as it is. Limit Radius shrinks the arcs so that the two on a segment fit on it, each in proportion to its own reach.
//
// Bezier mode gives Bezier curves arcs of aligned handles, the handles away from the arcs vector; Poly mode gives them vector handles throughout. The other types keep their types, only their points moved.
func filletCurve(x *gn.Exec) error {
	mode, err := x.Single("Mode", gn.TMenu)
	if err != nil {
		return err
	}
	limit, err := boolIn(x, "Limit Radius")
	if err != nil {
		return err
	}
	fields, err := x.Fields(gn.TFloat, "Radius")
	if err != nil {
		return err
	}
	countField, err := x.Field("Count", gn.TInt)
	if err != nil {
		return err
	}
	return curvesNode(x, "Curve", func(c *gn.Curves) (gn.Component, error) {
		ctx := gn.NewContext(c, gn.Point)
		radius, err := ctx.EvalFull(fields[0])
		if err != nil {
			return nil, err
		}
		counts, err := ctx.EvalFull(countField)
		if err != nil {
			return nil, err
		}
		r := newRemade(c)
		var bez []bool
		if mode.I[0] == filletPoly {
			total := 0
			for i := range c.Size(gn.Point) {
				total += int(max(counts.Int(i), 0))
			}
			if err := blend.CheckSize("points", total); err != nil {
				return nil, err
			}
		}
		for k := range r.v.curves() {
			if r.v.typ(k) == bezier {
				if bez == nil {
					bez = make([]bool, r.v.curves())
				}
				bez[k] = true
			}
			r.fillet(k, radius, counts, mode.I[0] == filletPoly, limit)
		}
		out := r.build(cleanup{})
		if bez == nil {
			return out, nil
		}
		h := editHandles(out)
		h.recalculateCurves(bez)
		return h.done(), nil
	})
}

// corner is a control point's fillet: the directions to its neighbours, the angle between them and how far along them the arc reaches.
type corner struct {
	u, w  v3
	angle float64
	reach float64
}

// fillet adds curve k with its corners rounded.
func (r *remade) fillet(k int, radius, counts *gn.Array, polyMode, limit bool) {
	lo, hi := r.v.span(k)
	n, cyclic := hi-lo, r.v.isCyclic(k)
	bez := r.v.typ(k) == bezier
	corners := make([]corner, n)
	inner := func(i int) bool { return cyclic || (i > 0 && i < n-1) }
	for i := range n {
		if n < 3 || !inner(i) {
			continue
		}
		p := r.v.point(lo + i)
		prev, next := r.v.point(lo+(i+n-1)%n), r.v.point(lo+(i+1)%n)
		u, w := prev.sub(p).normalized(), next.sub(p).normalized()
		angle := math.Acos(min(1, max(-1, u.dot(w))))
		reach := 0.0
		if rad := float64(radius.Float(lo + i)); rad > 0 && angle > 0 {
			reach = rad / math.Tan(angle/2)
		}
		corners[i] = corner{u, w, angle, reach}
	}
	if limit {
		reach := make([]float64, n)
		for i := range n {
			reach[i] = corners[i].reach
		}
		segs := n - 1
		if cyclic {
			segs = n
		}
		for s := range segs {
			a, b := s, (s+1)%n
			sum := reach[a] + reach[b]
			length := r.v.point(lo + b).sub(r.v.point(lo + a)).length()
			if sum <= length || sum == 0 {
				continue
			}
			corners[a].reach = min(corners[a].reach, length*reach[a]/sum)
			corners[b].reach = min(corners[b].reach, length*reach[b]/sum)
		}
	}
	// arcs lists the new points of each rounded corner, for the handles of curves other than Bezier curves.
	var arcs [][]int
	first := len(r.pos)
	for i := range n {
		cr := corners[i]
		count := 1
		if polyMode {
			count = int(counts.Int(lo + i))
		}
		if !inner(i) || n < 3 || float64(radius.Float(lo+i)) <= 0 || count < 1 {
			r.copy(lo + i)
			continue
		}
		p := r.v.point(lo + i)
		start, end := p.add(cr.u.scale(cr.reach)), p.add(cr.w.scale(cr.reach))
		// The arc's centre lies along the bisector, as far as its radius over the sine of half the angle.
		rad := cr.reach * math.Tan(cr.angle/2)
		bis := cr.u.add(cr.w).normalized()
		centre := p.add(bis.scale(rad / math.Sin(cr.angle/2)))
		straight := bis.length() == 0 || cr.reach == 0
		var arc []int
		for j := 0; j <= count; j++ {
			var q v3
			switch {
			case j == 0:
				q = start
			case j == count:
				q = end
			case straight:
				q = p
			default:
				q = centre.add(slerp(start.sub(centre), end.sub(centre), float64(j)/float64(count)))
			}
			pt := r.copy(lo + i)
			r.pos[pt] = q
			arc = append(arc, pt)
			if !bez && r.v.left == nil {
				continue
			}
			if polyMode {
				r.handles(pt, q, q, handleVector, handleVector)
				continue
			}
			// The arc's handles reach a third of the way, by the tangent of a quarter of its angle.
			reach := rad * 4.0 / 3 * math.Tan((math.Pi-cr.angle)/4)
			if j == 0 {
				r.handles(pt, q, q.sub(cr.u.scale(reach)), handleVector, handleAlign)
			} else {
				r.handles(pt, q.sub(cr.w.scale(reach)), q, handleAlign, handleVector)
			}
		}
		arcs = append(arcs, arc)
	}
	if !bez && r.v.left != nil {
		r.arcHandles(arcs, first, polyMode)
	}
	r.end(k, r.v.typ(k), cyclic)
}

// arcHandles places the handles Blender writes for the rounded corners of a curve other than a Bezier curve, its points from first on, where the component has handles, which no recalculation moves afterwards: vector handles a third of the way to the points before and after each arc, and in Poly mode a third of the way along each segment of the arc, written to the left handle of the segment's first point and the right handle of its second.
func (r *remade) arcHandles(arcs [][]int, first int, polyMode bool) {
	last := len(r.pos)
	third := func(a, b int) v3 { return r.pos[a].add(r.pos[b].sub(r.pos[a]).scale(1.0 / 3)) }
	for _, arc := range arcs {
		if polyMode {
			for _, p := range arc {
				r.left[p], r.right[p] = v3{}, v3{}
			}
			for j := 0; j+1 < len(arc); j++ {
				a, b := arc[j], arc[j+1]
				r.left[a], r.right[b] = third(a, b), third(b, a)
			}
		}
		a, b := arc[0], arc[len(arc)-1]
		prev, next := a-1, b+1
		if prev < first {
			prev = last - 1
		}
		if next >= last {
			next = first
		}
		r.left[a], r.right[b] = third(a, prev), third(b, next)
		if polyMode {
			r.right[a], r.left[b] = v3{}, v3{}
		}
	}
}

// slerp turns a towards b, t of the way, its length mixed between theirs.
func slerp(a, b v3, t float64) v3 {
	la, lb := a.length(), b.length()
	ua, ub := a.normalized(), b.normalized()
	omega := math.Acos(min(1, max(-1, ua.dot(ub))))
	if omega < 1e-9 {
		return a.scale(1 - t).add(b.scale(t))
	}
	s := math.Sin(omega)
	dir := ua.scale(math.Sin((1-t)*omega) / s).add(ub.scale(math.Sin(t*omega) / s))
	return dir.scale(la*(1-t) + lb*t)
}
