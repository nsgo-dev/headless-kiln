package gncurve

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendcurve"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The modes of Trim Curve, as its mode setting numbers them.
const (
	trimFactor = 0
	trimLength = 1
)

// trimCurve cuts the selected curves down to the part between Start and End, factors of their length or lengths along them, read per curve: an open curve ending before it starts keeps one point, and a cyclic one wraps past its start. The trimmed curves are open; Bezier, poly and Catmull-Rom curves keep their control points between the cuts and their shapes, a NURBS curve becomes a poly curve of its evaluated points.
//
// A Bezier cut takes the handle types of the control point before it at the start and after it at the end, and the right handle of the point before the end cut takes the type of its left handle. Without Bezier or NURBS curves, their attributes go, and without cyclic curves the cyclic flags.
func trimCurve(x *gn.Exec) error {
	mode := int(x.Storage().Int("mode"))
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	keys := []string{"Start", "End"}
	if mode == trimLength {
		keys = []string{"Start_001", "End_001"}
	}
	ends, err := x.Fields(gn.TFloat, keys...)
	if err != nil {
		return err
	}
	return curvesNode(x, "Curve", func(c *gn.Curves) (gn.Component, error) {
		ctx := gn.NewContext(c, gn.Curve)
		s, err := ctx.EvalFull(sel)
		if err != nil {
			return nil, err
		}
		starts, err := ctx.EvalFull(ends[0])
		if err != nil {
			return nil, err
		}
		stops, err := ctx.EvalFull(ends[1])
		if err != nil {
			return nil, err
		}
		m := newMeasure(c)
		r := newRemade(c)
		for k := range r.v.curves() {
			if !s.Bool(k) {
				r.keep(k)
				continue
			}
			l := m.length[k]
			a, b := float64(starts.Float(k)), float64(stops.Float(k))
			if mode == trimFactor {
				a, b = a*l, b*l
			}
			r.trim(m, k, min(max(a, 0), l), min(max(b, 0), l))
		}
		return r.build(cleanup{handles: true, weight: true, nurbs: true, cyclic: true}), nil
	})
}

// trimRun is a curve being trimmed: its nodes, the control points or for a NURBS curve the evaluated points, and per node the evaluated point it starts its segment at.
type trimRun struct {
	r      *remade
	m      *measure
	k      int
	nurbs  bool
	nodes  int
	segs   int
	evalLo int
	evalN  int
	start  []int
	ctrlLo int
	cyclic bool
	typ    int
	left   []v3
	right  []v3
	tLeft  []int32
	tRight []int32
}

// place returns the segment and the parameter along it length s along the curve, the first segment that reaches s.
func (tr *trimRun) place(s float64) (int, float64) {
	p := tr.m.at(tr.k, s)
	j := p.a - tr.evalLo
	if tr.nurbs {
		return j, p.f
	}
	seg := 0
	for seg+1 < tr.nodes && tr.start[seg+1] <= j {
		seg++
	}
	end := tr.evalN
	if seg+1 < tr.nodes {
		end = tr.start[seg+1]
	}
	if end <= tr.start[seg] {
		return seg, p.f
	}
	return seg, (float64(j-tr.start[seg]) + p.f) / float64(end-tr.start[seg])
}

func (tr *trimRun) node(u int) int { return u % tr.nodes }

// point returns node u's position and terms.
func (tr *trimRun) point(u int) (v3, []blendcurve.Term) {
	i := tr.node(u)
	if tr.nurbs {
		return tr.m.e.pos[tr.evalLo+i], tr.m.e.terms[tr.evalLo+i]
	}
	return tr.r.v.point(tr.ctrlLo + i), []blendcurve.Term{{Point: tr.ctrlLo + i, Weight: 1}}
}

// at returns the position and terms t of the way along segment seg, off a Bezier curve.
func (tr *trimRun) at(seg int, t float64) (v3, []blendcurve.Term) {
	a, b := tr.node(seg), tr.node(seg+1)
	if tr.nurbs {
		pa, pb := tr.m.e.pos[tr.evalLo+a], tr.m.e.pos[tr.evalLo+b]
		return pa.scale(1 - t).add(pb.scale(t)), lerpAll(tr.m.e.terms[tr.evalLo+a], tr.m.e.terms[tr.evalLo+b], t)
	}
	if tr.typ == catmullRom {
		terms := blendcurve.CatmullRomAt(tr.nodes, a, t, tr.cyclic)
		var p v3
		for q := range terms {
			terms[q].Point += tr.ctrlLo
			p = p.add(tr.r.v.point(terms[q].Point).scale(terms[q].Weight))
		}
		return p, terms
	}
	pa, pb := tr.r.v.point(tr.ctrlLo+a), tr.r.v.point(tr.ctrlLo+b)
	return pa.scale(1 - t).add(pb.scale(t)), lerpTerms(tr.ctrlLo+a, tr.ctrlLo+b, t)
}

// bezierCut is a cut through a Bezier segment: its point and handles.
type bezierCut struct{ pos, left, right v3 }

// trim adds curve k trimmed to the part from length a to length b along it.
func (r *remade) trim(m *measure, k int, a, b float64) {
	lo, hi := r.v.span(k)
	tr := &trimRun{r: r, m: m, k: k, ctrlLo: lo, cyclic: r.v.isCyclic(k), typ: r.v.typ(k)}
	tr.evalLo, tr.evalN = int(m.e.offsets[k]), int(m.e.offsets[k+1]-m.e.offsets[k])
	tr.nurbs = tr.typ == nurbs
	tr.nodes = hi - lo
	if tr.nurbs {
		tr.nodes = tr.evalN
	} else {
		tr.start = make([]int, tr.nodes)
		for i := range tr.start {
			tr.start[i] = int(m.e.ctrl[lo+i]) - tr.evalLo
		}
	}
	if tr.nodes < 2 || m.length[k] == 0 {
		r.keep(k)
		return
	}
	tr.segs = tr.nodes - 1
	if tr.cyclic {
		tr.segs = tr.nodes
	}
	outType := tr.typ
	if tr.nurbs {
		outType = poly
	}
	bez := tr.typ == bezier
	if bez {
		n := tr.nodes
		tr.left, tr.right = make([]v3, n), make([]v3, n)
		tr.tLeft, tr.tRight = make([]int32, n), make([]int32, n)
		for i := range n {
			tr.left[i], tr.right[i] = r.v.handle(lo+i, true), r.v.handle(lo+i, false)
			tr.tLeft[i], tr.tRight[i] = int32(intOr(r.v.typeLeft, lo+i, handleFree)), int32(intOr(r.v.typeRight, lo+i, handleFree))
		}
	}
	kind := keptPoint
	if tr.nurbs {
		kind = freshPoint
	}
	emitNode := func(u int) int {
		pos, terms := tr.point(u)
		p := r.add(pos, kind, terms...)
		if bez {
			i := tr.node(u)
			r.handles(p, tr.left[i], tr.right[i], tr.tLeft[i], tr.tRight[i])
		}
		return p
	}
	sSeg, sT := tr.place(a)
	if sT >= 1 {
		sSeg, sT = sSeg+1, 0
	}
	if a == b || (!tr.cyclic && b < a) {
		if sT == 0 {
			emitNode(sSeg)
		} else {
			pos, terms := tr.at(sSeg, sT)
			p := r.add(pos, kind, terms...)
			if bez {
				i, j := tr.node(sSeg), tr.node(sSeg+1)
				_, l, mid, rr, _ := splitBezier(tr.r.v.point(lo+i), tr.right[i], tr.left[j], tr.r.v.point(lo+j), sT)
				r.pos[p] = mid
				r.handles(p, l, rr, tr.tLeft[i], tr.tRight[i])
			}
		}
		r.end(k, outType, false)
		return
	}
	eSeg, eT := tr.place(b)
	wrap := b < a
	if wrap {
		eSeg += tr.segs
	}
	if eT <= 0 {
		eSeg, eT = eSeg-1, 1
	}
	// A cyclic Bezier curve is cut at its ends even where they fall on control points.
	startCuts, endCuts := sT > 0 || (bez && tr.cyclic), eT < 1 || (bez && tr.cyclic)
	// The cuts through Bezier segments, the start's first.
	var startCut, endCut bezierCut
	if bez {
		if startCuts {
			i, j := tr.node(sSeg), tr.node(sSeg+1)
			_, l, mid, rr, nh1 := splitBezier(r.v.point(lo+i), tr.right[i], tr.left[j], r.v.point(lo+j), sT)
			startCut = bezierCut{mid, l, rr}
			tr.left[j] = nh1
		}
		if endCuts {
			i, j := tr.node(eSeg), tr.node(eSeg+1)
			if eSeg == sSeg && startCuts {
				nh0, l, mid, rr, _ := splitBezier(startCut.pos, startCut.right, tr.left[j], r.v.point(lo+j), (eT-sT)/(1-sT))
				startCut.right = nh0
				endCut = bezierCut{mid, l, rr}
			} else {
				nh0, l, mid, rr, _ := splitBezier(r.v.point(lo+i), tr.right[i], tr.left[j], r.v.point(lo+j), eT)
				tr.right[i] = nh0
				endCut = bezierCut{mid, l, rr}
			}
		}
	}
	// The start.
	last := -1
	if !startCuts {
		last = emitNode(sSeg)
	} else {
		pos, terms := tr.at(sSeg, sT)
		last = r.add(pos, kind, terms...)
		if bez {
			i := tr.node(sSeg)
			r.pos[last] = startCut.pos
			r.handles(last, startCut.left, startCut.right, tr.tLeft[i], tr.tRight[i])
		}
	}
	// The nodes between, and the end.
	for u := sSeg + 1; u <= eSeg; u++ {
		last = emitNode(u)
	}
	if !endCuts {
		emitNode(eSeg + 1)
	} else {
		if bez && eT < 1 {
			r.typeRight[last] = r.typeLeft[last]
		}
		pos, terms := tr.at(eSeg, eT)
		p := r.add(pos, kind, terms...)
		if bez {
			j := tr.node(eSeg + 1)
			r.pos[p] = endCut.pos
			r.handles(p, endCut.left, endCut.right, tr.tLeft[j], tr.tRight[j])
		}
	}
	r.end(k, outType, false)
}
