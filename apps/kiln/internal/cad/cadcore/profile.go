package cadcore

import (
	"fmt"
	"math"
)

// defaultArcSegments is how many straight segments a full turn of a profile arc, fillet or shape is cut into, so a circle's area stays within 0.3% of the true circle's.
const DefaultArcSegments = 48

// profileVert is one corner of a profile before arcs and fillets are cut into segments.
type ProfileVert struct {
	P Vec2
	// Arc, when set, makes the edge from the previous vertex to this one an arc.
	Arc *ProfileArc
	// Fillet rounds this corner with a tangent arc of that radius.
	Fillet     float64
	FilletSegs int
	// Curved marks a point that a smooth stretch reaches from the one before it.
	Curved     bool
	Span       Span
	FilletSpan Span
}

type ProfileArc struct {
	Radius     float64
	Through    Vec2
	HasThrough bool
	CW         bool
	Segs       int
}

// profileError is a profile that cannot be drawn, located at the entry that caused it.
type ProfileError struct {
	Span Span
	Msg  string
	Fix  string
}

func (e *ProfileError) Error() string { return e.Msg }

// arcSteps is how many segments an arc sweeping angle radians gets at segs per full turn.
func arcSteps(angle float64, segs int) int {
	return max(1, int(math.Ceil(math.Abs(angle)/(2*math.Pi)*float64(segs)-1e-9)))
}

// arcPoints samples the arc about c from s through sweep radians, excluding s and including the end.
func arcPoints(s, c Vec2, sweep float64, segs int) []Vec2 {
	r := s.Sub(c).Len()
	a0 := math.Atan2(s.Y-c.Y, s.X-c.X)
	n := arcSteps(sweep, segs)
	out := make([]Vec2, 0, n)
	for k := 1; k <= n; k++ {
		a := a0 + sweep*float64(k)/float64(n)
		out = append(out, Vec2{c.X + r*math.Cos(a), c.Y + r*math.Sin(a)})
	}
	return out
}

// arcCenter returns the centre and signed sweep (positive counter-clockwise) of the arc from s to e.
func arcCenter(s, e Vec2, arc *ProfileArc) (Vec2, float64, error) {
	chord := e.Sub(s)
	d := chord.Len()
	if d < 1e-12 {
		return Vec2{}, 0, fmt.Errorf("arc ends where it starts")
	}
	if arc.HasThrough {
		t := arc.Through
		// Circumcentre of s, t and e.
		ax, ay := t.X-s.X, t.Y-s.Y
		bx, by := e.X-s.X, e.Y-s.Y
		den := 2 * (ax*by - ay*bx)
		if math.Abs(den) < 1e-12*d*d {
			return Vec2{}, 0, fmt.Errorf("arc through point [%g, %g] lies on the line from [%g, %g] to [%g, %g]", t.X, t.Y, s.X, s.Y, e.X, e.Y)
		}
		a2, b2 := ax*ax+ay*ay, bx*bx+by*by
		c := Vec2{s.X + (by*a2-ay*b2)/den, s.Y + (ax*b2-bx*a2)/den}
		ang := func(p Vec2) float64 { return math.Atan2(p.Y-c.Y, p.X-c.X) }
		wrap := func(a float64) float64 { return math.Mod(math.Mod(a, 2*math.Pi)+2*math.Pi, 2*math.Pi) }
		ccw := wrap(ang(e) - ang(s))
		if wrap(ang(t)-ang(s)) < ccw {
			return c, ccw, nil
		}
		return c, ccw - 2*math.Pi, nil
	}
	r := arc.Radius
	if r < d/2*(1-1e-9) {
		return Vec2{}, 0, fmt.Errorf("arc radius %g is shorter than half the %g distance between its ends", r, d)
	}
	h := math.Sqrt(math.Max(r*r-d*d/4, 0))
	left := Vec2{-chord.Y / d, chord.X / d}
	sweep := 2 * math.Asin(math.Min(d/(2*r), 1))
	mid := s.Add(chord.Scale(0.5))
	if arc.CW {
		return mid.Sub(left.Scale(h)), -sweep, nil
	}
	return mid.Add(left.Scale(h)), sweep, nil
}

// expandProfile cuts a profile's arcs and fillets into straight segments. A closed profile joins its last vertex back to its first, and a last vertex that repeats the first closes it onto the first, keeping its arc and fillet.
func ExpandProfile(verts []ProfileVert, closed bool) ([]Vec2, error) {
	if len(verts) == 0 {
		return nil, nil
	}
	if verts[0].Arc != nil {
		return nil, &ProfileError{Span: verts[0].Span, Msg: "a profile cannot start with an arc: an arc runs from the previous point", Fix: "start the profile with an [x, y] point"}
	}
	vs := append([]ProfileVert(nil), verts...)
	if n := len(vs); n >= 2 && vs[n-1].P.Sub(vs[0].P).LenSq() < 1e-24 {
		last := vs[n-1]
		vs = vs[:n-1]
		closed = true
		vs[0].Arc = last.Arc
		if last.Fillet > 0 {
			vs[0].Fillet, vs[0].FilletSegs, vs[0].FilletSpan = last.Fillet, last.FilletSegs, last.FilletSpan
		}
	}
	if vs[0].Fillet > 0 && !closed {
		return nil, &ProfileError{Span: vs[0].FilletSpan, Msg: "a fillet needs a corner: the first point of an open profile has only one edge", Fix: "fillet a point that has an edge on each side"}
	}
	n := len(vs)
	at := func(i int) ProfileVert { return vs[(i%n+n)%n] }

	// Tangent distance of each fillet from its corner, checked against the straight edges it eats into.
	tan := make([]float64, n)
	for i, v := range vs {
		if v.Fillet <= 0 {
			continue
		}
		if !closed && i == n-1 {
			return nil, &ProfileError{Span: v.FilletSpan, Msg: "a fillet needs a corner: the last point of an open profile has only one edge", Fix: "fillet a point that has an edge on each side"}
		}
		if v.Arc != nil || at(i+1).Arc != nil {
			return nil, &ProfileError{Span: v.FilletSpan, Msg: "a fillet rounds a corner between two straight edges, and this point ends or starts an arc", Fix: "give the arc's radius to meet the edge tangentially instead, or fillet a corner between straight edges"}
		}
		if v.Curved || at(i+1).Curved {
			return nil, &ProfileError{Span: v.FilletSpan, Msg: "a fillet rounds a corner between two straight edges, and this point ends or starts a smooth stretch", Fix: "give the smooth stretch another point where it should turn, or fillet a corner between straight edges"}
		}
		u1, u2 := at(i-1).P.Sub(v.P), at(i+1).P.Sub(v.P)
		l1, l2 := u1.Len(), u2.Len()
		if l1 < 1e-12 || l2 < 1e-12 {
			return nil, &ProfileError{Span: v.FilletSpan, Msg: "a fillet needs a corner, and this point repeats its neighbour"}
		}
		cos := u1.Dot(u2) / (l1 * l2)
		theta := math.Acos(math.Max(-1, math.Min(1, cos)))
		if theta > math.Pi-1e-9 {
			continue // a straight run has no corner to round
		}
		if theta < 1e-6 {
			return nil, &ProfileError{Span: v.FilletSpan, Msg: "a fillet cannot round a corner that folds back on itself"}
		}
		tan[i] = v.Fillet / math.Tan(theta/2)
	}
	for i := range n {
		j := (i + 1) % n
		if !closed && j == 0 {
			break
		}
		if at(j).Arc != nil {
			continue
		}
		l := at(j).P.Sub(vs[i].P).Len()
		if need := tan[i] + tan[j]; need > l*(1+1e-9) {
			sp := vs[i].FilletSpan
			if tan[j] > tan[i] {
				sp = vs[j].FilletSpan
			}
			return nil, &ProfileError{Span: sp, Msg: fmt.Sprintf("fillets need %.4g of the %.4g edge from [%g, %g] to [%g, %g]", need, l, vs[i].P.X, vs[i].P.Y, at(j).P.X, at(j).P.Y), Fix: "use a smaller fillet radius"}
		}
	}

	var out []Vec2
	emitEdge := func(i int) error {
		v := vs[i]
		prev := at(i - 1).P
		if v.Arc == nil {
			return nil
		}
		c, sweep, err := arcCenter(prev, v.P, v.Arc)
		if err != nil {
			return &ProfileError{Span: v.Span, Msg: err.Error()}
		}
		pts := arcPoints(prev, c, sweep, v.Arc.Segs)
		out = append(out, pts[:len(pts)-1]...)
		return nil
	}
	emitVert := func(i int) {
		v := vs[i]
		if tan[i] == 0 {
			out = append(out, v.P)
			return
		}
		u1 := at(i - 1).P.Sub(v.P)
		u2 := at(i + 1).P.Sub(v.P)
		u1, u2 = u1.Scale(1/u1.Len()), u2.Scale(1/u2.Len())
		t1, t2 := v.P.Add(u1.Scale(tan[i])), v.P.Add(u2.Scale(tan[i]))
		bis := u1.Add(u2)
		bis = bis.Scale(1 / bis.Len())
		dist := math.Sqrt(tan[i]*tan[i] + v.Fillet*v.Fillet)
		c := v.P.Add(bis.Scale(dist))
		a1 := math.Atan2(t1.Y-c.Y, t1.X-c.X)
		a2 := math.Atan2(t2.Y-c.Y, t2.X-c.X)
		sweep := math.Remainder(a2-a1, 2*math.Pi)
		out = append(out, t1)
		out = append(out, arcPoints(t1, c, sweep, v.FilletSegs)...)
	}
	emitVert(0)
	for i := 1; i < n; i++ {
		if err := emitEdge(i); err != nil {
			return nil, err
		}
		emitVert(i)
	}
	if closed {
		if err := emitEdge(0); err != nil {
			return nil, err
		}
	}
	return dedupeLoop(out, closed), nil
}

// dedupeLoop drops points that repeat the one before them, and for a closed loop a last point that repeats the first.
func dedupeLoop(pts []Vec2, closed bool) []Vec2 {
	out := pts[:0:0]
	for _, p := range pts {
		if len(out) > 0 && p.Sub(out[len(out)-1]).LenSq() < 1e-24 {
			continue
		}
		out = append(out, p)
	}
	if closed && len(out) > 1 && out[len(out)-1].Sub(out[0]).LenSq() < 1e-24 {
		out = out[:len(out)-1]
	}
	return out
}

// ShapeProfile is the counter-clockwise loop of a rect (with optional corner radius r), circle (radius r), slot (overall length and end radius, along x), oval or arch (width and height; the arch stands on a flat foot), polygon (corners and the radius to them, one at the top) or spiral (inner and outer radius of its middle line) centred on c. A spiral is a strip wide across that goes round turns times.
func ShapeProfile(shape string, size Vec2, r float64, c Vec2, segs int, turns, wide float64) ([]Vec2, error) {
	if segs < 3 {
		return nil, fmt.Errorf("%s needs at least 3 segments per turn, got %d", shape, segs)
	}
	var out []Vec2
	quarter := func(center Vec2, rad float64, a0 float64) {
		n := arcSteps(math.Pi/2, segs)
		for k := 0; k <= n; k++ {
			a := a0 + math.Pi/2*float64(k)/float64(n)
			out = append(out, Vec2{center.X + rad*math.Cos(a), center.Y + rad*math.Sin(a)})
		}
	}
	switch shape {
	case "circle":
		if r <= 0 {
			return nil, fmt.Errorf("circle radius must be positive, got %g", r)
		}
		for k := range segs {
			a := 2 * math.Pi * float64(k) / float64(segs)
			out = append(out, Vec2{c.X + r*math.Cos(a), c.Y + r*math.Sin(a)})
		}
	case "rect":
		hw, hh := size.X/2, size.Y/2
		if hw <= 0 || hh <= 0 {
			return nil, fmt.Errorf("rect needs a positive width and height, got [%g, %g]", size.X, size.Y)
		}
		if r < 0 || r > math.Min(hw, hh)*(1+1e-9) {
			return nil, fmt.Errorf("rect corner radius %g must be between 0 and half the shorter side, %g", r, math.Min(hw, hh))
		}
		r = math.Min(r, math.Min(hw, hh))
		corners := []Vec2{{hw, hh}, {-hw, hh}, {-hw, -hh}, {hw, -hh}}
		for k, q := range corners {
			if r == 0 {
				out = append(out, c.Add(q))
				continue
			}
			inner := Vec2{q.X - math.Copysign(r, q.X), q.Y - math.Copysign(r, q.Y)}
			quarter(c.Add(inner), r, float64(k)*math.Pi/2)
		}
	case "slot":
		length, rad := size.X, size.Y
		if rad <= 0 || length < 2*rad*(1-1e-9) {
			return nil, fmt.Errorf("slot [length, r] needs r > 0 and length at least 2r, got [%g, %g]", length, rad)
		}
		half := math.Max(length/2-rad, 0)
		n := arcSteps(math.Pi, segs)
		for _, end := range []struct{ x, a0 float64 }{{half, -math.Pi / 2}, {-half, math.Pi / 2}} {
			for k := 0; k <= n; k++ {
				a := end.a0 + math.Pi*float64(k)/float64(n)
				out = append(out, Vec2{c.X + end.x + rad*math.Cos(a), c.Y + rad*math.Sin(a)})
			}
		}
	case "oval":
		if size.X <= 0 || size.Y <= 0 {
			return nil, fmt.Errorf("oval needs a positive width and height, got [%g, %g]", size.X, size.Y)
		}
		for k := range segs {
			a := 2 * math.Pi * float64(k) / float64(segs)
			out = append(out, Vec2{c.X + size.X/2*math.Cos(a), c.Y + size.Y/2*math.Sin(a)})
		}
	case "arch":
		hw, hh := size.X/2, size.Y/2
		if hw <= 0 || hh <= 0 {
			return nil, fmt.Errorf("arch needs a positive width and height, got [%g, %g]", size.X, size.Y)
		}
		// The top is half a circle, or flatter where that would be higher than the arch.
		rise := min(hw, size.Y)
		out = append(out, Vec2{c.X - hw, c.Y - hh}, Vec2{c.X + hw, c.Y - hh})
		n := arcSteps(math.Pi, segs)
		for k := 0; k <= n; k++ {
			a := math.Pi * float64(k) / float64(n)
			out = append(out, Vec2{c.X + hw*math.Cos(a), c.Y + hh - rise + rise*math.Sin(a)})
		}
	case "polygon":
		n := int(size.X)
		if size.X != math.Trunc(size.X) || n < 3 || n > 360 || size.Y <= 0 {
			return nil, fmt.Errorf("polygon [corners, r] needs 3 to 360 corners and r > 0, got [%g, %g]", size.X, size.Y)
		}
		for k := range n {
			a := math.Pi/2 + 2*math.Pi*float64(k)/float64(n)
			out = append(out, Vec2{c.X + size.Y*math.Cos(a), c.Y + size.Y*math.Sin(a)})
		}
	case "spiral":
		pitch := (size.Y - size.X) / turns
		switch {
		case turns <= 0 || turns > 100 || wide <= 0 || size.X < wide/2 || size.Y <= size.X:
			return nil, fmt.Errorf("spiral [r0, r1] needs turns from 0 to 100, width > 0, r0 at least half the width and r1 above r0, got [%g, %g], turns %g, width %g", size.X, size.Y, turns, wide)
		case turns >= 1 && pitch <= wide:
			return nil, fmt.Errorf("the turns of the spiral lie %g apart, which a width of %g fills", pitch, wide)
		}
		n := arcSteps(2*math.Pi*turns, segs)
		in := make([]Vec2, n+1)
		for k := range in {
			a := 2 * math.Pi * turns * float64(k) / float64(n)
			rad := size.X + (size.Y-size.X)*float64(k)/float64(n)
			p := Vec2{rad * math.Cos(a), rad * math.Sin(a)}
			// The way on turns with the angle and runs outwards.
			on := Vec2{pitch/(2*math.Pi)*math.Cos(a) - p.Y, pitch/(2*math.Pi)*math.Sin(a) + p.X}
			off := Vec2{on.Y, -on.X}.Scale(wide / 2 / on.Len())
			out = append(out, c.Add(p).Add(off))
			in[n-k] = c.Add(p).Sub(off)
		}
		out = append(out, in...)
	}
	return dedupeLoop(out, true), nil
}
