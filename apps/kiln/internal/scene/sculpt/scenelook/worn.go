package scenelook

import "math"

// Body is what a worn surface is made of, which tells what use brings out along its edges.
type Body int

const (
	// PaintedMetal is paint that chips down to steel, PaintedWood paint that chips down to wood.
	PaintedMetal Body = iota
	PaintedWood
	// Plastic is any skin with nothing else below it, rubber and glazed ware too: it scuffs pale.
	Plastic
	// BareMetal is a clean metal, whose edges are rubbed bright, and DarkMetal one with a dark skin of casting, blueing or rust, whose edges are rubbed down to bright metal.
	BareMetal
	DarkMetal
	Wood
	// PolishedWood is under a lacquer, which hands rub to a soft line along the edges.
	PolishedWood
	Stone
	Leather
	Cloth
	// Velvet has a nap, which wears thin where it bends.
	Velvet
	// Growth is what has no edges to wear, soil and leaves: it only gathers dirt.
	Growth
)

// Worn lays use over a surface that already has its colour: what lies under it bare along convex edges, scuffs, and dirt in crevices.
type Worn struct {
	Body Body
	// Amount is how much it has been used, from 0 to 1.
	Amount float64
	// Rusts is set for iron and steel, bare or below paint.
	Rusts bool
	near  Look
	wide  Look
}

// NewWorn is the wear of body for a model whose edges wear reach metres wide.
func NewWorn(body Body, amount, reach float64, rusts bool, seed int64) *Worn {
	s := uint64(seed)*0x9e3779b97f4a7c15 + 0x5bd1
	return &Worn{Body: body, Amount: clamp01(amount), Rusts: rusts, near: Look{Scale: reach, Seed: s}, wide: Look{Scale: 14 * reach, Seed: s + 0x77}}
}

// Use is what a point's place on the model exposes it to: Edge is how close it lies to a convex edge, from 0 to 1, Slope the change of that per metre, Crevice how deep it lies in a joint, from 0 to 1.
type Use struct {
	Edge, Crevice float64
	Slope         [3]float64
}

// At is the surface at in, whose Base, Rough and Metal are its own, once u has worn it, and the slope of the relief that wear leaves, as Look.At gives it. The third axis of in.P runs along the grain.
func (w *Worn) At(in *Point, u Use) (Sample, [3]float64) {
	s := w.eval(in, u, false)
	e := max(in.Texel, w.near.Scale*0.05)
	a, b := tangents(in.Side)
	var g [3]float64
	o := *in
	for _, t := range [2][3]float64{a, b} {
		o.P = [3]float64{in.P[0] + e*t[0], in.P[1] + e*t[1], in.P[2] + e*t[2]}
		v := u
		v.Edge = clamp01(u.Edge + e*(u.Slope[0]*t[0]+u.Slope[1]*t[1]+u.Slope[2]*t[2]))
		d := (w.eval(&o, v, true).Height - s.Height) / e
		g = [3]float64{g[0] + d*t[0], g[1] + d*t[1], g[2] + d*t[2]}
	}
	if n := math.Sqrt(g[0]*g[0] + g[1]*g[1] + g[2]*g[2]); n > 1 {
		g = scaled(g, 1/n)
	}
	return s, g
}

// ragged is how far wear breaks up into chips, nicks and blots rather than follow the form, from 0 to 1. Wood, leather, cloth and metal are rubbed evenly for a long time before they splinter or dent; the rest is as hard at the first knock as at the last.
func (w *Worn) ragged() float64 {
	switch w.Body {
	case Wood, Leather, Cloth:
		return step(0.3, 0.8, w.Amount)
	case PolishedWood, Velvet:
		return step(0.5, 1, w.Amount)
	case BareMetal, DarkMetal:
		// A nick in metal flashes, so a few of them along an edge look like a torn one.
		return step(0.4, 0.9, w.Amount)
	}
	return 1
}

func (w *Worn) eval(in *Point, u Use, heightOnly bool) Sample {
	s := Sample{Color: in.Base, Rough: in.Rough, Metal: in.Metal, heightOnly: heightOnly}
	q, l := scaled(in.P, 1/w.near.Scale), &w.near
	// Knocks come in groups: big says where the object was handled most, chips draws each knock's outline.
	big := l.fbm(in, q, 0.085, 3, 201)
	chips := l.fbm(in, q, 0.42, 5, 202)
	switch w.Body {
	case PaintedMetal, PaintedWood:
		w.chip(&s, in, q, u, big, chips)
	case Growth:
	default:
		w.rub(&s, in, q, u, big, chips)
	}
	if !heightOnly {
		w.dirty(&s, in, q, u, big)
		s.Rough, s.Metal = clamp01(s.Rough), clamp01(s.Metal)
	}
	return s
}

// chip knocks the paint off: along the edges first, where the most use does, then in stray flakes on the faces.
func (w *Worn) chip(s *Sample, in *Point, q [3]float64, u Use, big, chips float64) {
	l := &w.near
	soft := l.soft(in, 0.05)
	m := u.Edge + 0.62*chips + 0.45*big
	th := lerp(1.28, 0.42, math.Sqrt(w.Amount))
	bare := step(th, th+soft, m)
	flake := l.fbm(in, q, 0.75, 3, 203) + 0.35*big
	ft := lerp(1.2, 0.42, w.Amount)
	bare = max(bare, step(ft, ft+soft, flake))
	rim := step(th-0.10, th-0.10+soft, m) * (1 - bare)
	scratch := w.wide.scratches(in, scaled(in.P, 1/w.wide.Scale), 204) * w.Amount * step(-0.15, 0.25, big)
	s.Height -= l.Scale * (0.05*bare + 0.022*rim + 0.012*scratch)
	if s.heightOnly {
		return
	}
	// Handling dulls the paint and rubs it paler beside the bare edge.
	s.Rough = clamp01(s.Rough + w.Amount*(0.10*big+0.10*scratch))
	s.Color = s.Color.toward(s.Color.toward(RGB{0.6, 0.6, 0.58}, 0.35), 0.5*scratch+0.4*w.Amount*step(th-0.45, th, m))
	if w.Body == PaintedWood {
		grain := l.fbm(in, [3]float64{q[0] * 3.2, q[1] * 3.2, q[2] * 0.12}, 1, 3, 205)
		wood := RGB{0.20, 0.135, 0.070}.toward(RGB{0.37, 0.285, 0.165}, clamp01(0.5+1.9*grain)).toward(RGB{0.20, 0.18, 0.145}, 0.65*step(0, 0.4, big+0.4*grain))
		s.Color = s.Color.toward(s.Color.times(0.62), rim).toward(wood, bare)
		s.Rough = lerp(s.Rough, 0.86, bare)
		s.Metal *= 1 - bare
		return
	}
	primer := RGB{0.20, 0.19, 0.18}
	s.Color = s.Color.toward(primer, 0.75*rim)
	s.Rough = lerp(s.Rough, 0.8, 0.75*rim)
	steel := RGB{0.50, 0.49, 0.47}.times(1 + 0.35*l.fbm(in, q, 1.9, 3, 206))
	metal, rough := 1.0, 0.42+0.12*chips
	if w.Rusts {
		// Steel rusts where it has been bare the longest: in the middle of old chips, away from the edge that hands keep clean.
		rust := step(0.05, 0.45, 0.9*l.fbm(in, q, 0.6, 4, 207)-0.35*u.Edge+0.35*big+0.45*u.Crevice+0.12) * clamp01(1.3*w.Amount+0.1)
		steel = steel.toward(w.rust(in, q), rust)
		metal, rough = 1-0.9*rust, lerp(rough, 0.9, rust)
	}
	s.Color = s.Color.toward(steel, bare)
	s.Rough = lerp(s.Rough, rough, bare)
	s.Metal = lerp(s.Metal, metal, bare)
}

func (w *Worn) rust(in *Point, q [3]float64) RGB {
	return RGB{0.085, 0.026, 0.010}.toward(RGB{0.27, 0.095, 0.028}, clamp01(0.5+1.2*w.near.fbm(in, q, 1.3, 4, 208)))
}

// rub changes the material itself along its edges, where nothing else lies below it.
func (w *Worn) rub(s *Sample, in *Point, q [3]float64, u Use, big, chips float64) {
	l := &w.near
	a := math.Sqrt(w.Amount)
	rag := w.ragged()
	m := u.Edge + 0.45*rag*chips + lerp(0.12, 0.35, rag)*big
	th := lerp(1.15, 0.30, a)
	edge := step(th-0.12, th+0.35, m)
	nick := rag * step(th+0.12, th+0.12+l.soft(in, 0.06), m)
	scratch := 0.0
	switch w.Body {
	case BareMetal, DarkMetal, Plastic:
		scratch = w.wide.scratches(in, scaled(in.P, 1/w.wide.Scale), 211) * w.Amount * step(-0.2, 0.25, big)
	}
	h := 0.0
	switch w.Body {
	case Wood, PolishedWood:
		h = 0.10 * nick
	case Stone:
		h = 0.22 * nick
	case BareMetal, DarkMetal, Plastic:
		h = 0.05*nick*step(0.05, 0.3, chips) + 0.012*scratch
	case Leather:
		h = 0.04 * nick
	}
	s.Height -= l.Scale * h
	if s.heightOnly {
		return
	}
	base := s.Color
	s.Rough += w.Amount * 0.10 * big
	switch w.Body {
	case BareMetal:
		// Away from the edges, air and hands leave a clean metal duller and warmer.
		dull := min(1, 1.7*a) * step(-0.16, 0.22, 1.3*big+lerp(0.3, 0.45, rag)*chips+0.3*u.Crevice) * (1 - edge)
		brown := RGB{0.44, 0.34, 0.25}
		if w.Rusts {
			brown = RGB{0.50, 0.46, 0.41}
		}
		s.Color = base.toward(base.mul(brown), 0.85*dull)
		s.Rough += 0.24*dull + 0.10*scratch
		s.Color = s.Color.toward(base.times(1.25), 0.8*edge+0.4*scratch)
		s.Rough = lerp(s.Rough, min(s.Rough, 0.3), 0.6*edge)
		if w.Rusts {
			old := step(0.35, 0.7, 0.8*u.Crevice+0.6*l.fbm(in, q, 0.5, 4, 212)+0.3*big) * w.Amount * (1 - edge)
			s.Color = s.Color.toward(w.rust(in, q), 0.8*old)
			s.Rough, s.Metal = lerp(s.Rough, 0.9, old), s.Metal*(1-0.85*old)
		}
	case DarkMetal:
		bright := base.times(1.6)
		if w.Rusts {
			bright = base.toward(RGB{0.46, 0.45, 0.43}, 0.75)
			old := step(0.30, 0.65, 0.7*u.Crevice+0.6*l.fbm(in, q, 0.5, 4, 212)+0.35*big) * w.Amount * (1 - edge)
			s.Color = s.Color.toward(w.rust(in, q), 0.75*old)
			s.Rough, s.Metal = lerp(s.Rough, 0.92, old), s.Metal*(1-0.85*old)
		}
		t := max(0.85*edge, 0.45*scratch)
		s.Color = s.Color.toward(bright, t)
		s.Rough, s.Metal = lerp(s.Rough, 0.36, t), lerp(s.Metal, 1, t)
	case Plastic:
		pale := base.toward(RGB{0.62, 0.61, 0.59}, 0.32).times(1.12)
		s.Color = base.toward(pale, max(0.75*edge, 0.6*scratch))
		s.Rough += 0.18*edge + 0.14*scratch
	case Wood:
		grain := l.fbm(in, [3]float64{q[0] * 3.2, q[1] * 3.2, q[2] * 0.12}, 1, 3, 205)
		pale := base.times(1.55).toward(RGB{0.42, 0.33, 0.23}, 0.35).times(1 + 0.45*grain)
		s.Color = base.toward(pale, lerp(0.45, 0.8, rag)*edge)
		// A deep nick holds dirt.
		s.Color = s.Color.toward(base.dark(0.45), 0.65*nick*step(0.12, 0.35, chips))
		s.Rough = lerp(s.Rough, 0.78, 0.6*edge)
	case PolishedWood:
		// Hands leave the edge a little paler and smoother than the face.
		pale := base.times(1.35).toward(RGB{0.42, 0.30, 0.19}, 0.12+0.2*rag)
		s.Color = base.toward(pale, lerp(0.6, 0.8, rag)*edge)
		s.Color = s.Color.toward(base.dark(0.45), 0.65*nick*step(0.12, 0.35, chips))
		s.Rough = lerp(s.Rough, lerp(0.85*s.Rough, 0.7, rag), edge)
	case Stone:
		pale := base.toward(RGB{0.62, 0.60, 0.56}, 0.30).times(1.22 + 0.4*l.fbm(in, q, 1.7, 3, 213))
		s.Color = base.toward(pale, max(0.55*edge, 0.9*nick))
	case Leather:
		pale := base.times(lerp(1.4, 1.7, rag)).toward(RGB{0.40, 0.27, 0.16}, lerp(0.15, 0.30, rag)*(1-Lightness(base)))
		s.Color = base.toward(pale, lerp(0.55, 0.75, rag)*edge).toward(base.dark(0.5), 0.4*nick*step(0.1, 0.35, chips))
		s.Rough += 0.10 * edge
	case Velvet:
		s.Color = base.toward(base.times(1.3), 0.5*edge)
	case Cloth:
		s.Color = base.toward(base.toward(RGB{0.55, 0.53, 0.50}, 0.25).times(1.2), 0.7*edge)
	}
}

// dirty fills the crevices with grime, which thins out in patches on the faces beside them.
func (w *Worn) dirty(s *Sample, in *Point, q [3]float64, u Use, big float64) {
	l := &w.near
	fine := l.fbm(in, q, 0.55, 5, 221)
	a := math.Sqrt(w.Amount)
	rag := w.ragged()
	m := u.Crevice + lerp(0.1, 0.42, rag)*fine + lerp(0.08, 0.30, rag)*big - 0.8*u.Edge
	th := lerp(1.05, 0.12, a)
	grime := step(th, th+0.55, m)
	film := w.Amount * step(-0.1, 0.55, big+0.5*fine)
	k := RGB{0.040, 0.031, 0.022}.toward(RGB{0.085, 0.068, 0.050}, clamp01(0.4+fine))
	film *= lerp(0.3, 1, rag)
	s.Color = s.Color.toward(s.Color.mul(RGB{0.74, 0.70, 0.64}), 0.6*film).toward(s.Color.dark(0.35).toward(k, rag), lerp(0.6, 0.85, rag)*grime)
	s.Rough = lerp(s.Rough+0.08*film, 0.93, 0.9*grime)
	s.Metal *= 1 - 0.8*grime
	s.Shade = max(s.Shade, 0.55*u.Crevice)
}
