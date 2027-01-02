// Package cadwarp bends a group of solids as one: it moves every point of them by a smooth field over the box they stand in, so that what touches keeps touching, and cuts only the edges long enough to show the curve.
package cadwarp

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// The kinds of steps.
const (
	// Taper is the width at the far end of the axis as a share of that at the foot, which keeps its own.
	Taper = "taper"
	// Swell is the width halfway along the axis as a share of the straight one.
	Swell = "swell"
	// Sag is how far the middle of the span along the axis hangs.
	Sag = "sag"
	// Bend is the angle in radians by which the far end leans over along a circle, or the points of the centre line when the step has some.
	Bend = "bend"
	// Twist is the angle in radians from the foot to the far end.
	Twist = "twist"
)

// Kinds are the kinds of steps.
var Kinds = []string{Bend, Taper, Swell, Sag, Twist}

// Step is one entry of a warp.
type Step struct {
	Kind   string
	Amount float64
	// Axis is the line the step works along, and for Sag the span that hangs.
	Axis int
	// Toward is the axis a bend leans to, and Back whether it leans the other way.
	Toward int
	Back   bool
	// Whole is whether a sag takes the foot down with it; else it grows from nothing there to all of it at the top.
	Whole bool
	// Line are the points of the centre line of a bend, from the middle of its foot.
	Line []cadcore.Vec3
}

// step is a Step in the box of what it moves.
type step struct {
	Step
	lo, hi cadcore.Vec3
	up     int
	line   *line
}

// Field is the steps of a warp, each in the box that the ones before it leave.
type Field struct {
	steps []step
	// box is the one the first step works in, and up the axis that points up.
	box cadcore.BBox
	up  int
}

// TooFar says that a step would fold what it moves over itself, and the most that would not.
type TooFar struct {
	// Index is the number of the step.
	Index int
	Step  Step
	// Most is the nearest amount that folds nothing, or for the points of a centre line the share of their way to the side.
	Most float64
}

func (e *TooFar) Error() string {
	if e.Step.Line != nil {
		return fmt.Sprintf("the centre line of the bend turns too sharply for the width of the part, which folds over itself; %.2g of its way to the side would do", e.Most)
	}
	return fmt.Sprintf("%s %.4g folds the part over itself", e.Step.Kind, e.Step.Amount)
}

// New makes the field of steps over points, which it moves with it. up is the axis that points up.
func New(steps []Step, points []cadcore.Vec3, up int) (*Field, error) {
	f := &Field{up: up}
	for i, s := range steps {
		b := cadcore.EmptyBBox()
		for _, p := range points {
			b.Expand(p)
		}
		if i == 0 {
			f.box = b
		}
		st := step{Step: s, lo: b.Min, hi: b.Max, up: up}
		if !st.shape(1) {
			lo, hi := 0.0, 1.0
			for range 30 {
				if mid := (lo + hi) / 2; st.shape(mid) {
					lo = mid
				} else {
					hi = mid
				}
			}
			e := &TooFar{Index: i, Step: s, Most: lo}
			if s.Line == nil {
				st.shape(lo)
				e.Most = st.Amount
			}
			return nil, e
		}
		f.steps = append(f.steps, st)
		for k := range points {
			points[k] = st.at(points[k])
		}
	}
	return f, nil
}

// none is the amount of a kind of step that changes nothing.
func none(kind string) float64 {
	if kind == Taper || kind == Swell {
		return 1
	}
	return 0
}

// least is how much of its volume a step may leave of a place, and thinnest how much of its width a taper or a swell.
const (
	least    = .12
	thinnest = .02
)

// shape sets how much of its amount the step takes, and reports whether it folds nothing then.
func (s *step) shape(share float64) bool {
	full := s.Step
	s.Amount = none(s.Kind) + (s.Amount-none(s.Kind))*share
	defer func() { s.Amount = full.Amount }()
	if s.Line != nil {
		pts := make([]cadcore.Vec3, len(s.Line))
		for i, p := range s.Line {
			pts[i] = p.Scale(share)
			pts[i].SetAxis(s.Axis, p.Axis(s.Axis))
		}
		s.line = newLine(pts, s.Axis)
	}
	if s.Kind == Taper || s.Kind == Swell {
		if s.Amount < thinnest {
			return false
		}
		full.Amount = s.Amount
		return true
	}
	ok := true
	size := s.hi.Sub(s.lo)
	h := 1e-5 * size.Len()
	const n = 12
	for i := 0; i <= 4*n && ok; i++ {
		for j := 0; j <= n && ok; j++ {
			for k := 0; k <= n && ok; k++ {
				var p cadcore.Vec3
				a := s.Axis
				p.SetAxis(a, s.lo.Axis(a)+size.Axis(a)*float64(i)/(4*n))
				p.SetAxis((a+1)%3, s.lo.Axis((a+1)%3)+size.Axis((a+1)%3)*float64(j)/n)
				p.SetAxis((a+2)%3, s.lo.Axis((a+2)%3)+size.Axis((a+2)%3)*float64(k)/n)
				x, y, z := Turn(s.at, p, h)
				ok = x.Cross(y).Dot(z) > least
			}
		}
	}
	if ok {
		full.Amount = s.Amount
	}
	return ok
}

// At is where the field takes p.
func (f *Field) At(p cadcore.Vec3) cadcore.Vec3 {
	for i := range f.steps {
		p = f.steps[i].at(p)
	}
	return p
}

// Upright is where the field takes the point p of a body round mid that stands by itself, such as a chimney: its axis goes along with the field and its sections stay square to it. So what sags or widens leads it to its place and leans it, but does not slant the slab on it. Where the field's foot is, which stays still, the body stands on it as straight as before.
func (f *Field) Upright(p, mid cadcore.Vec3) cadcore.Vec3 {
	up, lo, span := f.up, f.box.Min.Axis(f.up), f.box.Size().Axis(f.up)
	h := p.Axis(up)
	mid.SetAxis(up, h)
	off, to := p.Sub(mid), f.At(mid)
	// The far ends are corners of the field, so the lean is that a little further in.
	d := 1e-5 * f.Reach()
	mid.SetAxis(up, min(max(h, lo+2*d), lo+span-2*d))
	j := [3]cadcore.Vec3{}
	j[0], j[1], j[2] = Turn(f.At, mid, d)
	w := 1.0
	if span > 0 {
		w = min(max((h-lo)/(rooted*span), 0), 1)
		w *= w * (3 - 2*w)
	}
	var still cadcore.Vec3
	still.SetAxis(up, 1)
	axis := still.Scale(1 - w).Add(j[up].Norm().Scale(w)).Norm()
	for _, k := range [2]int{(up + 1) % 3, (up + 2) % 3} {
		to = to.Add(j[k].Sub(axis.Scale(j[k].Dot(axis))).Scale(off.Axis(k)))
	}
	return to
}

// Holds reports whether a body round mid with the box b stays as it is, folded nowhere, when Upright takes it along.
func (f *Field) Holds(b cadcore.BBox, mid cadcore.Vec3) bool {
	at := func(p cadcore.Vec3) cadcore.Vec3 { return f.Upright(p, mid) }
	size := b.Size()
	for i := range 3 {
		for j := range 3 {
			for k := 0; k <= 24; k++ {
				var p cadcore.Vec3
				a := f.up
				p.SetAxis(a, b.Min.Axis(a)+size.Axis(a)*float64(k)/24)
				p.SetAxis((a+1)%3, b.Min.Axis((a+1)%3)+size.Axis((a+1)%3)*float64(i)/2)
				p.SetAxis((a+2)%3, b.Min.Axis((a+2)%3)+size.Axis((a+2)%3)*float64(j)/2)
				x, y, z := Turn(at, p, 1e-4*f.Reach())
				if x.Cross(y).Dot(z) < least {
					return false
				}
			}
		}
	}
	return true
}

// rooted is the share of the field's height, from its foot up, over which a body by itself takes on the whole lean.
const rooted = .25

// Turn is what a field makes of the three axes at p, as steps of h to both sides tell.
func Turn(at func(cadcore.Vec3) cadcore.Vec3, p cadcore.Vec3, h float64) (x, y, z cadcore.Vec3) {
	d := func(v cadcore.Vec3) cadcore.Vec3 { return at(p.Add(v)).Sub(at(p.Sub(v))).Scale(1 / (2 * h)) }
	return d(cadcore.Vec3{X: h}), d(cadcore.Vec3{Y: h}), d(cadcore.Vec3{Z: h})
}

func (s *step) at(p cadcore.Vec3) cadcore.Vec3 {
	a := s.Axis
	from, span := s.lo.Axis(a), s.hi.Axis(a)-s.lo.Axis(a)
	if span <= 0 {
		return p
	}
	t := min(max((p.Axis(a)-from)/span, 0), 1)
	mid := func(k int) float64 { return (s.lo.Axis(k) + s.hi.Axis(k)) / 2 }
	b, c := (a+1)%3, (a+2)%3
	switch s.Kind {
	case Taper, Swell:
		k := 1 + (s.Amount-1)*t
		if s.Kind == Swell {
			k = 1 + (s.Amount-1)*4*t*(1-t)
		}
		for _, x := range [2]int{b, c} {
			p.SetAxis(x, mid(x)+(p.Axis(x)-mid(x))*k)
		}
	case Sag:
		h := 1.0
		if rise := s.hi.Axis(s.up) - s.lo.Axis(s.up); !s.Whole && rise > 0 {
			h = min(max((p.Axis(s.up)-s.lo.Axis(s.up))/rise, 0), 1)
		}
		p.SetAxis(s.up, p.Axis(s.up)-s.Amount*h*4*t*(1-t))
	case Twist:
		// The axes b, c and a are right-handed.
		sin, cos := math.Sincos(s.Amount * t)
		x, y := p.Axis(b)-mid(b), p.Axis(c)-mid(c)
		p.SetAxis(b, mid(b)+x*cos-y*sin)
		p.SetAxis(c, mid(c)+x*sin+y*cos)
	case Bend:
		if s.line != nil {
			return s.along(p, t, mid(b), mid(c))
		}
		angle, d := s.Amount, s.Toward
		if s.Back {
			angle = -angle
		}
		if angle == 0 {
			return p
		}
		// The line through the middle keeps its length on a circle round a point at r to the side.
		r, x := span/angle, p.Axis(d)-mid(d)
		sin, cos := math.Sincos(angle * t)
		// What lies beyond either end goes straight on.
		over := p.Axis(a) - from - t*span
		p.SetAxis(d, mid(d)+r-(r-x)*cos+over*sin)
		p.SetAxis(a, from+(r-x)*sin+over*cos)
	}
	return p
}

// along puts p on its section of the centre line, which the line meets square.
func (s *step) along(p cadcore.Vec3, t, mb, mc float64) cadcore.Vec3 {
	a, b, c := s.Axis, (s.Axis+1)%3, (s.Axis+2)%3
	at, dir := s.line.at(t)
	var axis, off, foot cadcore.Vec3
	axis.SetAxis(a, 1)
	off.SetAxis(b, p.Axis(b)-mb)
	off.SetAxis(c, p.Axis(c)-mc)
	foot.SetAxis(a, s.lo.Axis(a))
	foot.SetAxis(b, mb)
	foot.SetAxis(c, mc)
	over := p.Axis(a) - s.lo.Axis(a) - t*(s.hi.Axis(a)-s.lo.Axis(a))
	return foot.Add(at).Add(turned(off, axis, dir)).Add(dir.Scale(over))
}

// turned is v after the shortest turn that takes the unit vector from onto to.
func turned(v, from, to cadcore.Vec3) cadcore.Vec3 {
	w, c := from.Cross(to), from.Dot(to)
	return v.Scale(c).Add(w.Cross(v)).Add(w.Scale(w.Dot(v) / (1 + c)))
}

// line is a smooth curve through points that leaves the first along the axis, measured along itself.
type line struct {
	pts, tan []cadcore.Vec3
	// run is the length up to each of the places that cut every stretch in perStretch.
	run []float64
}

const perStretch = 64

func newLine(pts []cadcore.Vec3, axis int) *line {
	l := &line{pts: make([]cadcore.Vec3, len(pts)), tan: make([]cadcore.Vec3, len(pts))}
	for i, p := range pts {
		l.pts[i] = p.Sub(pts[0])
	}
	n := len(pts) - 1
	for i := 1; i < n; i++ {
		l.tan[i] = l.pts[i+1].Sub(l.pts[i-1]).Scale(.5)
	}
	l.tan[0].SetAxis(axis, l.pts[1].Len())
	last := l.pts[n].Sub(l.pts[n-1])
	l.tan[n] = last.Scale(1.5).Sub(l.tan[n-1].Scale(.5))
	l.run = make([]float64, 1, n*perStretch+1)
	prev := l.pts[0]
	for i := 1; i <= n*perStretch; i++ {
		p, _ := l.point(float64(i) / perStretch)
		l.run = append(l.run, l.run[i-1]+p.Sub(prev).Len())
		prev = p
	}
	return l
}

// point is the curve and its way u stretches from its start.
func (l *line) point(u float64) (p, d cadcore.Vec3) {
	i := min(max(int(u), 0), len(l.pts)-2)
	u -= float64(i)
	a, b, ta, tb := l.pts[i], l.pts[i+1], l.tan[i], l.tan[i+1]
	v := u * u
	w := v * u
	p = a.Scale(2*w - 3*v + 1).Add(ta.Scale(w - 2*v + u)).Add(b.Scale(3*v - 2*w)).Add(tb.Scale(w - v))
	d = a.Scale(6*v - 6*u).Add(ta.Scale(3*v - 4*u + 1)).Add(b.Scale(6*u - 6*v)).Add(tb.Scale(3*v - 2*u))
	return p, d.Norm()
}

// at is the curve and its way at the share t of its length.
func (l *line) at(t float64) (p, d cadcore.Vec3) {
	want := t * l.run[len(l.run)-1]
	lo, hi := 0, len(l.run)-1
	for hi-lo > 1 {
		if mid := (lo + hi) / 2; l.run[mid] <= want {
			lo = mid
		} else {
			hi = mid
		}
	}
	u := float64(lo)
	if d := l.run[hi] - l.run[lo]; d > 0 {
		u += (want - l.run[lo]) / d
	}
	return l.point(u / perStretch)
}

// Reach is the diagonal of the box the field works in.
func (f *Field) Reach() float64 { return f.box.Size().Len() }

// Box is the box the field works in.
func (f *Field) Box() cadcore.BBox { return f.box }

// Up is the number of the axis that points up.
func (f *Field) Up() int { return f.up }
