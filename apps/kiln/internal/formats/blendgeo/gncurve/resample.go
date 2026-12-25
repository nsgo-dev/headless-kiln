package gncurve

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// reverseCurve reverses the order of the selected curves' points, each point's left and right handles and their types trading places.
func reverseCurve(x *gn.Exec) error {
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	return curvesNode(x, "Curve", func(c *gn.Curves) (gn.Component, error) {
		s, err := selectedCurves(c, sel)
		if err != nil {
			return nil, err
		}
		r := newRemade(c)
		handles := r.v.left != nil || r.v.typeLeft != nil
		for k := range r.v.curves() {
			if !s.Bool(k) {
				r.keep(k)
				continue
			}
			lo, hi := r.v.span(k)
			for i := hi - 1; i >= lo; i-- {
				p := r.copy(i)
				if handles {
					r.handles(p, r.v.handle(i, false), r.v.handle(i, true), int32(intOr(r.v.typeRight, i, handleFree)), int32(intOr(r.v.typeLeft, i, handleFree)))
				}
			}
			r.end(k, r.v.typ(k), r.v.isCyclic(k))
		}
		return r.build(cleanup{}), nil
	})
}

// The modes of Resample Curve, as its Mode menu numbers them.
const (
	resampleCount     = 0
	resampleLength    = 1
	resampleEvaluated = 2
)

// resampleCurve turns the selected curves into poly curves of their evaluated points, or of Count points or points about Length apart spread evenly along them, Count and Length read per curve; a curve shorter than Length keeps its two ends unless Keep Last Segment is off. The new points mix the curves' attributes and have no handles, which go when no Bezier curve is left, and no NURBS weight.
func resampleCurve(x *gn.Exec) error {
	mode, err := x.Single("Mode", gn.TMenu)
	if err != nil {
		return err
	}
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	count, err := x.Field("Count", gn.TInt)
	if err != nil {
		return err
	}
	length, err := x.Field("Length", gn.TFloat)
	if err != nil {
		return err
	}
	keepLast := x.Storage().Int("keep_last_segment") != 0
	return curvesNode(x, "Curve", func(c *gn.Curves) (gn.Component, error) {
		ctx := gn.NewContext(c, gn.Curve)
		s, err := ctx.EvalFull(sel)
		if err != nil {
			return nil, err
		}
		counts, err := ctx.EvalFull(count)
		if err != nil {
			return nil, err
		}
		lengths, err := ctx.EvalFull(length)
		if err != nil {
			return nil, err
		}
		m := newMeasure(c)
		r := newRemade(c)
		total := 0.0
		for k := range r.v.curves() {
			switch {
			case !s.Bool(k) || mode.I[0] == resampleEvaluated:
			case mode.I[0] == resampleLength:
				total += m.length[k] / max(float64(lengths.Float(k)), 0.0001)
			default:
				total += float64(max(counts.Int(k), 1))
			}
		}
		if err := blend.CheckSize("points", int(min(total, math.MaxInt32))); err != nil {
			return nil, err
		}
		for k := range r.v.curves() {
			if !s.Bool(k) {
				r.keep(k)
				continue
			}
			lo, hi := int(m.e.offsets[k]), int(m.e.offsets[k+1])
			var places []sample
			switch mode.I[0] {
			case resampleEvaluated:
				for i := lo; i < hi; i++ {
					places = append(places, sample{i, i, 0})
				}
			case resampleLength:
				n := int(math.Floor(m.length[k]/max(float64(lengths.Float(k)), 0.0001))) + 1
				if keepLast && n < 2 && m.length[k] > 0 {
					n = 2
				}
				places = m.samples(k, n)
			default:
				places = m.samples(k, max(int(counts.Int(k)), 1))
			}
			for _, p := range places {
				r.add(m.e.pos[p.a].scale(1-p.f).add(m.e.pos[p.b].scale(p.f)), freshPoint, lerpAll(m.e.terms[p.a], m.e.terms[p.b], p.f)...)
			}
			r.end(k, poly, r.v.isCyclic(k))
		}
		return r.build(cleanup{handles: true, weight: true}), nil
	})
}
