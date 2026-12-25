package gncurve

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gngeom"
)

func init() {
	gn.ImplicitFields[gn.ImplicitLeftHandle] = func() *gn.Field {
		return gn.FromInput(gn.TVector, gn.NamedInput{Name: "handle_left", Type: gn.TVector})
	}
	gn.ImplicitFields[gn.ImplicitRightHandle] = func() *gn.Field {
		return gn.FromInput(gn.TVector, gn.NamedInput{Name: "handle_right", Type: gn.TVector})
	}
}

// autoHandleScale is how far an automatic handle reaches along its segment, measured from Blender's output: the segment's length over 2.5614.
const autoHandleScale = 1 / 2.5614

// handles is the handle data of a curves component being edited: positions and types of both sides of every point.
type handles struct {
	c                   *gn.Curves
	v                   *view
	left, right         *gn.Array
	typeLeft, typeRight *gn.Array
}

// editHandles returns the handles of a copy of c, each side zero and free where c has none.
func editHandles(c *gn.Curves) *handles {
	out := c.Copy()
	h := &handles{c: out, v: newView(out)}
	n := out.Size(gn.Point)
	vec := func(a *gn.Array) *gn.Array {
		if a == nil {
			return gn.NewArray(gn.TVector, n)
		}
		return fresh(a, n)
	}
	typ := func(a *gn.Array) *gn.Array {
		if a == nil {
			return gn.NewArray(gn.TInt, n)
		}
		return fresh(a, n)
	}
	h.left, h.right = vec(h.v.left), vec(h.v.right)
	h.typeLeft, h.typeRight = typ(h.v.typeLeft), typ(h.v.typeRight)
	return h
}

// fresh returns a new array of a's values, n of them.
func fresh(a *gn.Array, n int) *gn.Array {
	a = a.Expand(n)
	out := gn.NewArray(a.Type, n)
	for i := range n {
		out.Copy(i, a, i)
	}
	return out
}

// done stores the handles in the curves and returns them.
func (h *handles) done() *gn.Curves {
	for _, a := range []struct {
		name string
		dt   gn.DataType
		data *gn.Array
	}{{"handle_left", gn.DFloat3, h.left}, {"handle_right", gn.DFloat3, h.right}, {"handle_type_left", gn.DInt8, h.typeLeft}, {"handle_type_right", gn.DInt8, h.typeRight}} {
		h.c.Set(&gn.Attribute{Name: a.name, Domain: gn.Point, DataType: a.dt, Data: a.data})
	}
	return h.c
}

func (h *handles) side(left bool) (pos, typ *gn.Array) {
	if left {
		return h.left, h.typeLeft
	}
	return h.right, h.typeRight
}

// neighbours returns point i's previous and next points in curve k, with whether each exists.
func (h *handles) neighbours(k, i int) (prev, next v3, hasPrev, hasNext bool) {
	lo, hi := h.v.span(k)
	n := hi - lo
	cyclic := h.v.isCyclic(k)
	if i > lo || (cyclic && n > 1) {
		prev, hasPrev = h.v.point(lo+(i-lo+n-1)%n), true
	}
	if i < hi-1 || (cyclic && n > 1) {
		next, hasNext = h.v.point(lo+(i-lo+1)%n), true
	}
	return prev, next, hasPrev, hasNext
}

// moveHandles moves every handle of c as far as its point has moved from its place in was, whatever its curve's type, then places the automatic and vector handles of the Bezier curves again, as Set Position does.
func moveHandles(c, was *gn.Curves) *gn.Curves {
	if c.Get("handle_left") == nil && c.Get("handle_right") == nil {
		return c
	}
	h := editHandles(c)
	old := newView(was)
	for i := range c.Size(gn.Point) {
		d := h.v.point(i).sub(old.point(i))
		if d == (v3{}) {
			continue
		}
		h.left.SetVec(i, of(h.left.Vec(i)).add(d).vec())
		h.right.SetVec(i, of(h.right.Vec(i)).add(d).vec())
	}
	h.recalculate()
	return h.done()
}

// recalculate places the automatic and vector handles of every Bezier curve from the points about them, then turns each aligned handle across from one of those to line up with it, keeping its length.
func (h *handles) recalculate() { h.recalculateCurves(nil) }

// recalculateCurves is recalculate for the curves only picks, all of them for nil.
func (h *handles) recalculateCurves(only []bool) {
	for k := range h.v.curves() {
		if h.v.typ(k) != bezier || (only != nil && !only[k]) {
			continue
		}
		lo, hi := h.v.span(k)
		if hi-lo < 2 {
			continue
		}
		for i := lo; i < hi; i++ {
			p := h.v.point(i)
			prev, next, hasPrev, hasNext := h.neighbours(k, i)
			// An open curve's end mirrors the one segment it has.
			if !hasPrev {
				prev = p.sub(next.sub(p))
			}
			if !hasNext {
				next = p.add(p.sub(prev))
			}
			dp, dn := p.sub(prev), next.sub(p)
			t := dp.normalized().add(dn.normalized()).normalized()
			auto := [2]v3{p.sub(t.scale(dp.length() * autoHandleScale)), p.add(t.scale(dn.length() * autoHandleScale))}
			vector := [2]v3{p.add(prev.sub(p).scale(1.0 / 3)), p.add(next.sub(p).scale(1.0 / 3))}
			for s, left := range []bool{true, false} {
				pos, typ := h.side(left)
				switch typ.I[i] {
				case handleAuto:
					pos.SetVec(i, auto[s].vec())
				case handleVector:
					pos.SetVec(i, vector[s].vec())
				}
			}
			h.align(i, true)
			h.align(i, false)
		}
	}
}

// align turns point i's handle on the side opposite left, when it is aligned and the side left is automatic or a vector, to point away from it, keeping its length.
func (h *handles) align(i int, left bool) {
	pos, typ := h.side(left)
	opos, otyp := h.side(!left)
	if otyp.I[i] != handleAlign || (typ.I[i] != handleAuto && typ.I[i] != handleVector) {
		return
	}
	h.turn(i, pos, opos)
}

// turn sets point i's handle opos to point away from handle pos, keeping its length.
func (h *handles) turn(i int, pos, opos *gn.Array) {
	p := h.v.point(i)
	d := p.sub(of(pos.Vec(i))).normalized()
	if d.length() == 0 {
		return
	}
	opos.SetVec(i, p.add(d.scale(of(opos.Vec(i)).sub(p).length())).vec())
}

// setHandleType gives the selected points of Bezier curves the handle type its setting picks on the sides its mode picks, then places the handles that type moves; a handle made aligned on one side only turns to line up with the other side.
func setHandleType(x *gn.Exec) error {
	st := x.Storage()
	want, mode := int32(st.Int("handle_type")), st.Int("mode")
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	return gngeom.GeometryNode(x, "Curve", func(comp gn.Component) (gn.Component, error) {
		c, ok := comp.(*gn.Curves)
		if !ok {
			return comp, nil
		}
		s, err := gn.NewContext(c, gn.Point).EvalFull(sel)
		if err != nil {
			return nil, err
		}
		h := editHandles(c)
		var aligned []int
		for k := range h.v.curves() {
			if h.v.typ(k) != bezier {
				continue
			}
			lo, hi := h.v.span(k)
			for i := lo; i < hi; i++ {
				if !s.Bool(i) {
					continue
				}
				if mode&sideLeft != 0 {
					h.typeLeft.I[i] = want
				}
				if mode&sideRight != 0 {
					h.typeRight.I[i] = want
				}
				aligned = append(aligned, i)
			}
		}
		h.recalculate()
		// A side made aligned on its own lines up with the other side whatever that side's type.
		if want == handleAlign && mode != sideLeft|sideRight {
			left := mode == sideLeft
			pos, _ := h.side(left)
			opos, _ := h.side(!left)
			for _, i := range aligned {
				h.turn(i, opos, pos)
			}
		}
		return h.done(), nil
	})
}

// setHandlePositions moves the handle on the side its mode picks of the selected points of Bezier curves to Position, that side's handle where it is not linked, plus Offset. A moved automatic handle makes its point's automatic handles aligned, a moved vector handle becomes free, and an aligned handle across from a moved one turns to line up with it.
func setHandlePositions(x *gn.Exec) error {
	left := x.Storage().Int("mode") == sideLeft
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	pos, err := x.Field("Position", gn.TVector)
	if err != nil {
		return err
	}
	if !x.Linked("Position") {
		imp := gn.ImplicitRightHandle
		if left {
			imp = gn.ImplicitLeftHandle
		}
		pos = gn.ImplicitFields[imp]()
	}
	offset, err := x.Field("Offset", gn.TVector)
	if err != nil {
		return err
	}
	return gngeom.GeometryNode(x, "Curve", func(comp gn.Component) (gn.Component, error) {
		c, ok := comp.(*gn.Curves)
		if !ok {
			return comp, nil
		}
		ctx := gn.NewContext(c, gn.Point)
		s, err := ctx.EvalFull(sel)
		if err != nil {
			return nil, err
		}
		p, err := ctx.EvalFull(pos)
		if err != nil {
			return nil, err
		}
		o, err := ctx.EvalFull(offset)
		if err != nil {
			return nil, err
		}
		h := editHandles(c)
		hp, ht := h.side(left)
		op, ot := h.side(!left)
		for k := range h.v.curves() {
			if h.v.typ(k) != bezier {
				continue
			}
			lo, hi := h.v.span(k)
			for i := lo; i < hi; i++ {
				if !s.Bool(i) {
					continue
				}
				switch ht.I[i] {
				case handleAuto:
					ht.I[i] = handleAlign
					if ot.I[i] == handleAuto {
						ot.I[i] = handleAlign
					}
				case handleVector:
					ht.I[i] = handleFree
				}
				hp.SetVec(i, of(p.Vec(i)).add(of(o.Vec(i))).vec())
				if ht.I[i] == handleAlign && ot.I[i] == handleAlign {
					h.turn(i, hp, op)
				}
			}
		}
		h.recalculate()
		return h.done(), nil
	})
}
