package gncurve

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendcurve"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The kinds of point a remade curves component has.
const (
	// keptPoint mixes all the old points' values, its handles and NURBS weight included.
	keptPoint = iota
	// handledPoint mixes the old points' values but has handles of its own.
	handledPoint
	// freshPoint mixes the old points' values but has no handles and a NURBS weight of zero, as the points of a curve made anew from its evaluated points have.
	freshPoint
)

// remade is a curves component made anew from an old one: each new curve takes the curve attributes of an old one, and each new point has its own position and mixes the values of old points by its terms.
type remade struct {
	old                 *gn.Curves
	v                   *view
	from                []int
	types               []int32
	cyclic              []bool
	offsets             []int32
	terms               [][]blendcurve.Term
	pos                 []v3
	kind                []int
	left, right         []v3
	typeLeft, typeRight []int32
	// turned lists the handles to line up with the other side of their point once the new curves are built.
	turned []turnedSide
}

// turnedSide is the left or right handle of a new point.
type turnedSide struct {
	point int
	left  bool
}

func newRemade(c *gn.Curves) *remade {
	return &remade{old: c, v: newView(c), offsets: []int32{0}}
}

// add adds a point at pos with the values of the old points mixed by terms, returning its index.
func (r *remade) add(pos v3, kind int, terms ...blendcurve.Term) int {
	r.pos = append(r.pos, pos)
	r.terms = append(r.terms, terms)
	r.kind = append(r.kind, kind)
	r.left, r.right = append(r.left, v3{}), append(r.right, v3{})
	r.typeLeft, r.typeRight = append(r.typeLeft, handleFree), append(r.typeRight, handleFree)
	return len(r.pos) - 1
}

// copy adds a copy of old point i.
func (r *remade) copy(i int) int {
	return r.add(r.v.point(i), keptPoint, blendcurve.Term{Point: i, Weight: 1})
}

// handles gives point i handles of its own.
func (r *remade) handles(i int, left, right v3, typeLeft, typeRight int32) {
	r.kind[i] = handledPoint
	r.left[i], r.right[i] = left, right
	r.typeLeft[i], r.typeRight[i] = typeLeft, typeRight
}

// end ends a new curve of type typ, made from old curve k, after the points added since the last.
func (r *remade) end(k int, typ int, cyclic bool) {
	r.from = append(r.from, k)
	r.types = append(r.types, int32(typ))
	r.cyclic = append(r.cyclic, cyclic)
	r.offsets = append(r.offsets, int32(len(r.pos)))
}

// keep adds old curve k unchanged.
func (r *remade) keep(k int) {
	lo, hi := r.v.span(k)
	for i := lo; i < hi; i++ {
		r.copy(i)
	}
	r.end(k, r.v.typ(k), r.v.isCyclic(k))
}

// cleanup names the built-in attributes a remade component drops when no curve uses them.
type cleanup struct {
	// handles drops the handles without Bezier curves, weight the NURBS weights without NURBS curves, nurbs also their order and knots, and cyclic the cyclic flags when no curve is cyclic.
	handles, weight, nurbs, cyclic bool
}

var handleNames = []string{"handle_left", "handle_right", "handle_type_left", "handle_type_right"}

// build returns the new curves component.
func (r *remade) build(drop cleanup) *gn.Curves {
	out := &gn.Curves{CurveOffsets: r.offsets}
	oldPoints, oldCurves := r.old.Size(gn.Point), r.old.Size(gn.Curve)
	for _, a := range r.old.List {
		switch a.Domain {
		case gn.Point:
			out.Set(&gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: mixTerms(a.Data.Expand(oldPoints), r.terms)})
		case gn.Curve:
			full := a.Data.Expand(oldCurves)
			data := gn.NewArray(a.Data.Type, len(r.from))
			for k, from := range r.from {
				data.Copy(k, full, from)
			}
			out.Set(&gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: data})
		}
	}
	out.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: vecs(r.pos)})
	var count [4]int
	for _, t := range r.types {
		count[t]++
	}
	if out.Get("curve_type") != nil || count[catmullRom] < len(r.types) {
		out.Set(&gn.Attribute{Name: "curve_type", Domain: gn.Curve, DataType: gn.DInt8, Data: &gn.Array{Type: gn.TInt, I: r.types}})
	}
	anyCyclic := false
	for _, c := range r.cyclic {
		anyCyclic = anyCyclic || c
	}
	if anyCyclic || (out.Get("cyclic") != nil && !drop.cyclic) {
		out.Set(&gn.Attribute{Name: "cyclic", Domain: gn.Curve, DataType: gn.DBool, Data: &gn.Array{Type: gn.TBool, B: r.cyclic}})
	} else {
		out.Remove("cyclic")
	}
	handled, fresh := false, false
	for _, k := range r.kind {
		handled, fresh = handled || k == handledPoint, fresh || k == freshPoint
	}
	if handled || (fresh && out.Get("handle_left") != nil) {
		get := func(name string, t gn.Type) *gn.Array {
			if a := out.Get(name); a != nil {
				return gn.ConvertArray(a.Data, t)
			}
			return gn.NewArray(t, len(r.pos))
		}
		left, right := get("handle_left", gn.TVector), get("handle_right", gn.TVector)
		typeLeft, typeRight := get("handle_type_left", gn.TInt), get("handle_type_right", gn.TInt)
		for i, k := range r.kind {
			if k == keptPoint {
				continue
			}
			left.SetVec(i, r.left[i].vec())
			right.SetVec(i, r.right[i].vec())
			typeLeft.I[i], typeRight.I[i] = r.typeLeft[i], r.typeRight[i]
		}
		out.Set(&gn.Attribute{Name: "handle_left", Domain: gn.Point, DataType: gn.DFloat3, Data: left})
		out.Set(&gn.Attribute{Name: "handle_right", Domain: gn.Point, DataType: gn.DFloat3, Data: right})
		out.Set(&gn.Attribute{Name: "handle_type_left", Domain: gn.Point, DataType: gn.DInt8, Data: typeLeft})
		out.Set(&gn.Attribute{Name: "handle_type_right", Domain: gn.Point, DataType: gn.DInt8, Data: typeRight})
	}
	if w := out.Get("nurbs_weight"); w != nil && fresh {
		data := gn.ConvertArray(w.Data, gn.TFloat)
		for i, k := range r.kind {
			if k == freshPoint {
				data.F[i] = 0
			}
		}
		out.Set(&gn.Attribute{Name: "nurbs_weight", Domain: gn.Point, DataType: gn.DFloat, Data: data})
	}
	if drop.handles && count[bezier] == 0 {
		for _, name := range handleNames {
			out.Remove(name)
		}
	}
	if (drop.weight || drop.nurbs) && count[nurbs] == 0 {
		out.Remove("nurbs_weight")
		if drop.nurbs {
			out.Remove("nurbs_order")
			out.Remove("knots_mode")
		}
	}
	return out
}

// selectedCurves evaluates selection field sel on c's curves.
func selectedCurves(c *gn.Curves, sel *gn.Field) (*gn.Array, error) {
	return gn.NewContext(c, gn.Curve).EvalFull(sel)
}

// splitBezier splits the Bezier segment from p0, leaving by handle h0, to p1, arriving by handle h1, at t: it returns p0's new handle, the point between with its left and right handles and p1's new handle.
func splitBezier(p0, h0, h1, p1 v3, t float64) (nh0, left, mid, right, nh1 v3) {
	lerp := func(a, b v3) v3 { return a.add(b.sub(a).scale(t)) }
	a, b, c := lerp(p0, h0), lerp(h0, h1), lerp(h1, p1)
	d, e := lerp(a, b), lerp(b, c)
	return a, d, lerp(d, e), e, c
}

// lerpTerms returns the terms of the place t of the way from old point a to old point b.
func lerpTerms(a, b int, t float64) []blendcurve.Term {
	return []blendcurve.Term{{Point: a, Weight: 1 - t}, {Point: b, Weight: t}}
}

// lerpAll returns terms ta and tb mixed t of the way from ta to tb.
func lerpAll(ta, tb []blendcurve.Term, t float64) []blendcurve.Term {
	out := make([]blendcurve.Term, 0, len(ta)+len(tb))
	for _, x := range ta {
		out = append(out, blendcurve.Term{Point: x.Point, Weight: x.Weight * (1 - t)})
	}
	for _, x := range tb {
		out = append(out, blendcurve.Term{Point: x.Point, Weight: x.Weight * t})
	}
	return out
}
