package scenelook

// Piece is a point on one of many loose pieces, such as a coal in its bed or a roll in its basket.
type Piece struct {
	// P is the point in metres and Long the longest side of its piece.
	P    [3]float64
	Long float64
	// Up is how far the surface faces up, from -1 to 1, and Gap how close other pieces lie to it, from 0 in the open to 1 where two meet.
	Up, Gap float64
	// Heat is how hot the bed burns here, from 0 for cold coal to 1.
	Heat float64
	// Seed is the piece's own, so that none continues another's pattern.
	Seed uint64
	// Base is the material's colour.
	Base RGB
}

// fire is the light of burning coal in steps of a tenth, from a heat of 0.3, where the first red shows, to white heat.
var fire = [...]RGB{{0, 0, 0}, {0.05, 0.001, 0}, {0.24, 0.011, 0.001}, {0.6, 0.06, 0.003}, {0.9, 0.13, 0.006}, {1, 0.2, 0.01}, {1, 0.28, 0.022}, {1, 0.37, 0.055}}

func firelight(t float64) RGB {
	x := clamp01((t-0.3)*10/float64(len(fire)-1)) * float64(len(fire)-1)
	i := min(int(x), len(fire)-2)
	return fire[i].toward(fire[i+1], x-float64(i))
}

// own is the point in the piece's own pattern, whose lengths are shares of its longest side.
func (in *Piece) own() [3]float64 {
	q := scaled(in.P, 1/in.Long)
	for a := range q {
		q[a] += 64 * unit01(hash3(int64(a), 0, 0, in.Seed))
	}
	return q
}

// Ember is burning coal and the light it gives off: a black crust under grey ash where it lies open to the air, and fire in its cracks, on its lower sides and where it touches its neighbours.
func (in *Piece) Ember() (s Sample, glow RGB) {
	q := in.own()
	broad := noise(scaled(q, 1.9), 11) + 0.5*noise(scaled(q, 4.3), 12) + 0.25*noise(scaled(q, 9.1), 13)
	fine := noise(scaled(q, 17), 14) + 0.5*noise(scaled(q, 37), 15)
	bent := q
	for a := range bent {
		bent[a] += 0.16 * noise(scaled(q, 3.1), 20+uint64(a))
	}
	crack := 1 - step(0.015, 0.1, cells(scaled(bent, 2.6), 16).edge)
	crack *= step(-0.4, 0.3, noise(scaled(q, 1.4), 17))
	lit := step(0.02, 0.22, in.Heat)
	each := 2*unit01(hash3(1, 2, 3, in.Seed)) - 1
	t := -0.14 + 0.74*in.Heat + lit*(0.12*each+0.25*in.Gap-0.2*in.Up*(1-0.5*in.Heat)+0.34*broad+0.05*fine+0.28*crack)
	ash := lit * step(0.35, 0.95, in.Up+0.55*broad+0.3*fine) * (1 - 0.8*crack) * (1 - step(0.4, 0.65, t)) * (1 - 0.7*step(0.45, 0.85, in.Heat))
	s = Sample{Color: RGB{0.016, 0.015, 0.016}.times(1 + 0.5*fine), Rough: 0.62 + 0.15*fine, Shade: 0.5 * in.Gap * (1 - lit)}
	// What is hot has burnt to a brown scale.
	s.Color = s.Color.toward(RGB{0.06, 0.022, 0.012}, 0.7*lit*step(0.3, 0.6, t))
	s.Color = s.Color.toward(RGB{0.13, 0.12, 0.112}.times(1+0.5*fine), 0.8*ash)
	s.Rough = clamp01(lerp(s.Rough, 0.97, ash))
	s.Height = in.Long * (0.02*broad + 0.006*fine + 0.012*ash - 0.03*crack)
	return s, firelight(t).times(1 - 0.95*ash)
}

// Bread is a baked crust of the colour Base: brown on top, pale where the loaves touched, with a dust of flour.
func (in *Piece) Bread() Sample {
	q := in.own()
	broad := noise(scaled(q, 1.7), 31) + 0.5*noise(scaled(q, 3.9), 32)
	fine := noise(scaled(q, 13), 33) + 0.5*noise(scaled(q, 29), 34)
	baked := clamp01(step(-0.75, 0.9, in.Up+0.45*broad) - 0.35*in.Gap)
	s := Sample{Color: in.Base.toward(RGB{0.72, 0.5, 0.26}, 0.55*(1-step(0, 0.5, baked))), Rough: 0.78 - 0.18*baked, Shade: 0.45 * in.Gap}
	s.Color = s.Color.toward(RGB{in.Base[0] * 0.5, in.Base[1] * 0.36, in.Base[2] * 0.28}, 0.85*step(0.45, 1, baked)).times(1 + 0.12*fine)
	flour := 0.26 * step(0.25, 0.75, in.Up) * step(0.1, 0.7, broad+0.7*fine)
	s.Color = s.Color.toward(RGB{0.75, 0.66, 0.52}, flour)
	s.Rough = clamp01(lerp(s.Rough, 0.95, flour))
	s.Height = in.Long * (0.012*broad + 0.004*fine)
	return s
}
