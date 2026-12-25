package gncurve

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendcurve"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// subdivideCurve adds Cuts points, read on each segment's first point, evenly by parameter along each segment of the curves, keeping the curves' shapes: on poly and NURBS curves on the line between the control points, on Catmull-Rom curves on the curve, and on Bezier curves splitting the segment's handles. The new points mix the attributes as the curve does at them.
//
// On a Bezier curve with any cut, the new points' handles are aligned, or vector between two vector handles; every other segment's automatic handles become aligned, lining up with the other side of their point, and its vector handles free. The automatic and vector handles left are then placed anew.
func subdivideCurve(x *gn.Exec) error {
	cutsField, err := x.Field("Cuts", gn.TInt)
	if err != nil {
		return err
	}
	return curvesNode(x, "Curve", func(c *gn.Curves) (gn.Component, error) {
		cuts, err := gn.NewContext(c, gn.Point).EvalFull(cutsField)
		if err != nil {
			return nil, err
		}
		total := 0
		for i := range c.Size(gn.Point) {
			total += int(max(cuts.Int(i), 0)) + 1
		}
		if err := blend.CheckSize("points", total); err != nil {
			return nil, err
		}
		r := newRemade(c)
		var split []bool
		for k := range r.v.curves() {
			lo, hi := r.v.span(k)
			n, cyclic := hi-lo, r.v.isCyclic(k)
			segs := n - 1
			if cyclic && n > 1 {
				segs = n
			}
			hasCuts := false
			for i := range segs {
				hasCuts = hasCuts || cuts.Int(lo+i) > 0
			}
			if !hasCuts {
				r.keep(k)
				continue
			}
			if r.v.typ(k) == bezier {
				r.subdivideBezier(k, cuts)
				if split == nil {
					split = make([]bool, r.v.curves())
				}
				split[k] = true
				continue
			}
			for i := range n {
				r.copy(lo + i)
				if i >= segs {
					continue
				}
				next := lo + (i+1)%n
				m := int(max(cuts.Int(lo+i), 0))
				for j := 1; j <= m; j++ {
					t := float64(j) / float64(m+1)
					var terms []blendcurve.Term
					if r.v.typ(k) == catmullRom {
						terms = blendcurve.CatmullRomAt(n, i, t, cyclic)
						for q := range terms {
							terms[q].Point += lo
						}
					} else {
						terms = lerpTerms(lo+i, next, t)
					}
					var p v3
					for _, term := range terms {
						p = p.add(r.v.point(term.Point).scale(term.Weight))
					}
					r.add(p, keptPoint, terms...)
				}
			}
			r.end(k, r.v.typ(k), cyclic)
		}
		out := r.build(cleanup{})
		if split == nil {
			return out, nil
		}
		// The handles the cut Bezier curves keep automatic or vector are placed anew, aligned ones across from them turning to line up.
		h := editHandles(out)
		h.recalculateCurves(split)
		for _, t := range r.turned {
			pos, _ := h.side(t.left)
			opos, _ := h.side(!t.left)
			h.turn(t.point, opos, pos)
		}
		return h.done(), nil
	})
}

// subdivideBezier adds Bezier curve k with its segments cut.
func (r *remade) subdivideBezier(k int, cuts *gn.Array) {
	lo, hi := r.v.span(k)
	n, cyclic := hi-lo, r.v.isCyclic(k)
	left, right := make([]v3, n), make([]v3, n)
	typeLeft, typeRight := make([]int32, n), make([]int32, n)
	for i := range n {
		left[i], right[i] = r.v.handle(lo+i, true), r.v.handle(lo+i, false)
		typeLeft[i], typeRight[i] = int32(intOr(r.v.typeLeft, lo+i, handleFree)), int32(intOr(r.v.typeRight, lo+i, handleFree))
	}
	type cut struct {
		pos, left, right v3
		t                float64
	}
	added := make([][]cut, n)
	newType := make([]int32, n)
	segs := n - 1
	if cyclic {
		segs = n
	}
	// turned marks the sides whose automatic handles become aligned, which then line up with the other side.
	turnedLeft, turnedRight := make([]bool, n), make([]bool, n)
	settle := func(t *int32, turned *bool) {
		switch *t {
		case handleAuto:
			*t, *turned = handleAlign, true
		case handleVector:
			*t = handleFree
		}
	}
	for i := range segs {
		next := (i + 1) % n
		vector := typeRight[i] == handleVector && typeLeft[next] == handleVector
		newType[i] = handleAlign
		if vector {
			newType[i] = handleVector
		} else {
			settle(&typeRight[i], &turnedRight[i])
			settle(&typeLeft[next], &turnedLeft[next])
		}
		m := int(max(cuts.Int(lo+i), 0))
		p0, h0, h1, p1 := r.v.point(lo+i), right[i], left[next], r.v.point(lo+next)
		prev := 0.0
		for j := 1; j <= m; j++ {
			t := float64(j) / float64(m+1)
			nh0, l, mid, rr, nh1 := splitBezier(p0, h0, h1, p1, (t-prev)/(1-prev))
			if j == 1 {
				right[i] = nh0
			} else {
				added[i][j-2].right = nh0
			}
			added[i] = append(added[i], cut{mid, l, rr, t})
			p0, h0, h1, prev = mid, rr, nh1, t
			left[next] = nh1
		}
	}
	for i := range n {
		p := r.copy(lo + i)
		r.handles(p, left[i], right[i], typeLeft[i], typeRight[i])
		if turnedLeft[i] {
			r.turned = append(r.turned, turnedSide{p, true})
		}
		if turnedRight[i] {
			r.turned = append(r.turned, turnedSide{p, false})
		}
		next := lo + (i+1)%n
		for _, a := range added[i] {
			q := r.add(a.pos, keptPoint, lerpTerms(lo+i, next, a.t)...)
			r.handles(q, a.left, a.right, newType[i], newType[i])
		}
	}
	r.end(k, bezier, cyclic)
}
