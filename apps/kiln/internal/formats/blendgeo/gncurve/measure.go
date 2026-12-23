package gncurve

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"

// measure holds what the curve inputs read of a curves component: its evaluated points, each curve's length along them, the length up to each evaluated point and the tangent there.
type measure struct {
	v *view
	e *evaluated
	// along is the length from the curve's start to each evaluated point; length each curve's whole length, a cyclic curve's closing segment included.
	along  []float64
	length []float64
}

func newMeasure(c *gn.Curves) *measure {
	m := &measure{v: newView(c), e: evaluate(c)}
	m.along = make([]float64, len(m.e.pos))
	m.length = make([]float64, m.v.curves())
	for k := range m.length {
		lo, hi := int(m.e.offsets[k]), int(m.e.offsets[k+1])
		m.length[k] = runLengths(m.e.pos[lo:hi], m.v.isCyclic(k), m.along[lo:hi])
	}
	return m
}

// runLengths writes the length from pos[0] to each point of pos to along and returns the length of the whole run, closed when cyclic.
func runLengths(pos []v3, cyclic bool, along []float64) float64 {
	l := 0.0
	for i := range pos {
		if i > 0 {
			l += pos[i].sub(pos[i-1]).length()
		}
		along[i] = l
	}
	if cyclic && len(pos) > 1 {
		l += pos[0].sub(pos[len(pos)-1]).length()
	}
	return l
}

// polygon reports whether curve k is measured along its control points rather than its evaluated points: a NURBS curve, which does not pass through them.
func (m *measure) polygon(k int) bool { return m.v.typ(k) == nurbs }

// controlPoints returns curve k's control points.
func (m *measure) controlPoints(k int) []v3 {
	lo, hi := m.v.span(k)
	out := make([]v3, hi-lo)
	for i := range out {
		out[i] = m.v.point(lo + i)
	}
	return out
}

// parameters returns, per point, the length along its curve to it and that over the curve's length; a NURBS curve's points are measured along its control polygon.
func (m *measure) parameters() (length, factor []float64) {
	n := m.v.c.Size(gn.Point)
	length, factor = make([]float64, n), make([]float64, n)
	for k := range m.v.curves() {
		lo, hi := m.v.span(k)
		total := m.length[k]
		if m.polygon(k) {
			along := make([]float64, hi-lo)
			total = runLengths(m.controlPoints(k), m.v.isCyclic(k), along)
			copy(length[lo:hi], along)
		} else {
			for i := lo; i < hi; i++ {
				length[i] = m.along[m.e.ctrl[i]]
			}
		}
		if total > 0 {
			for i := lo; i < hi; i++ {
				factor[i] = length[i] / total
			}
		}
	}
	return length, factor
}

// runTangents returns the tangent at each point of a run of points: along the segment at an open run's ends, elsewhere halfway between the directions of the segments either side.
func runTangents(pos []v3, cyclic bool) []v3 {
	n := len(pos)
	out := make([]v3, n)
	if n < 2 {
		return out
	}
	for i := range n {
		switch {
		case !cyclic && i == 0:
			out[i] = pos[1].sub(pos[0]).normalized()
		case !cyclic && i == n-1:
			out[i] = pos[n-1].sub(pos[n-2]).normalized()
		default:
			prev, next := pos[(i+n-1)%n], pos[(i+1)%n]
			out[i] = pos[i].sub(prev).normalized().add(next.sub(pos[i]).normalized()).normalized()
		}
	}
	return out
}

// tangents returns the tangent at each control point: the tangent of the evaluated points there, an open Bezier curve's ends along their handles, and a NURBS curve's along its control polygon.
func (m *measure) tangents() []v3 {
	out := make([]v3, m.v.c.Size(gn.Point))
	for k := range m.v.curves() {
		lo, hi := m.v.span(k)
		cyclic := m.v.isCyclic(k)
		if m.polygon(k) {
			copy(out[lo:hi], runTangents(m.controlPoints(k), cyclic))
			continue
		}
		elo, ehi := int(m.e.offsets[k]), int(m.e.offsets[k+1])
		t := runTangents(m.e.pos[elo:ehi], cyclic)
		for i := lo; i < hi; i++ {
			out[i] = t[int(m.e.ctrl[i])-elo]
		}
		if m.v.typ(k) == bezier && !cyclic && hi > lo {
			if d := m.v.handle(lo, false).sub(m.v.point(lo)); d.length() > 0 {
				out[lo] = d.normalized()
			}
			if d := m.v.point(hi - 1).sub(m.v.handle(hi-1, true)); d.length() > 0 {
				out[hi-1] = d.normalized()
			}
		}
	}
	return out
}
