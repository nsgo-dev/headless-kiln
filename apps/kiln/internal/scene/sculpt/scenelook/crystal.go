package scenelook

import "math"

// Crystal is the surface of something grown from crystal.
const Crystal = "crystal"

// crystalMilk is the colour the veils and the root of a crystal go towards: that of the many small breaks that scatter light in them.
var crystalMilk = RGB{0.86, 0.89, 0.92}

// within is what a crystal holds below its faces at a point: milk, how clouded it is, from 0 clear to 1 dense, and veil, how much of the sheet of a healed break lies there.
type within struct{ milk, veil float64 }

// crystalWithin reads the inside of a crystal at q, a point in units of the look's scale with the third coordinate along it, which lies the fraction along of its length from the root, or -1 where it has none. It knows nothing of the face the point lies on, so colour and light both follow it.
func crystalWithin(in *Point, q [3]float64, along float64, l *Look) within {
	if along < 0 {
		along = 0.5
	}
	// Clouds and sheets lie stretched along the crystal, as it grew.
	long := [3]float64{q[0], q[1], q[2] * 0.5}
	cloud := l.fbm(in, long, 0.9, 5, 501)
	root := step(0.80, -0.02, along+0.34*cloud)
	sway := [3]float64{long[0] + 0.35*noise(scaled(q, 0.9), l.Seed+505), long[1] + 0.35*noise(scaled(q, 0.9), l.Seed+506), long[2]}
	// Milk is uneven at every size from broad clouds to a fine dust, and the finer the farther it lies from the root.
	dust := clamp01(0.55 + (0.9-0.7*along)*l.fbm(in, long, 2.1, 2, 509) + 0.45*l.fbm(in, long, 5.3, 2, 510) + (0.25+0.4*along)*l.fbm(in, q, 15, 2, 511))
	// A sheet fades in over its front and thins out behind it: a broad one as softly on both sides, so that it has no edge, and a fine one as a thread.
	sheet := func(freq, front, deep float64, seed uint64) float64 {
		v := l.fbm(in, sway, freq, 3, seed)
		return step(0, l.soft(in, front/freq)*freq, v) * step(deep, 0, v)
	}
	where := step(0.05, 0.40, noise(scaled(q, 0.6), l.Seed+516))
	veil := max(min(1.9*sheet(0.75, 0.30, 0.34, 508), 1)*where, 0.5*sheet(1.7, 0.05, 0.16, 512)*step(0.15, 0.8, root+0.6*cloud))
	return within{milk: clamp01(0.92*root*(0.72+0.5*dust) + 0.45*clamp01(1.6*cloud-0.1)), veil: veil * dust}
}

// facet is the flat face a round body shows at a point: how far it stands over the rounding, in metres, how close the nearest edge lies, in radii, and how bright and how dull it is, each from -1 to 1.
type facet struct{ height, edge, face, gleam float64 }

// facetsRound is how many faces a round crystal has about it.
const facetsRound = 6

// facetAt finds the face that a crystal as round as the point's distance from its centre line has at in, whose third coordinate is along it. Each face runs along the crystal about five times as far as it is wide, leaning a little, until it steps down to the next one, and no two beside each other end at one place. The body lies within all of them, so they meet in plain edges.
func (l *Look) facetAt(in *Point) facet {
	r := math.Hypot(in.P[0], in.P[1])
	if !(r > 1e-9) {
		return facet{edge: 1}
	}
	const turn = 2 * math.Pi / facetsRound
	u := math.Atan2(in.P[1], in.P[0]) / turn
	least, second := math.Inf(1), math.Inf(1)
	var f, beside facet
	for i := -1; i <= 2; i++ {
		side := math.Floor(u) + float64(i)
		k := (int64(side)%facetsRound + facetsRound) % facetsRound
		h := hash3(k, 0, 0, l.Seed+541)
		off := (u - side - 0.22*cellTone(h)) * turn
		if math.Abs(off) > 1.3 {
			continue
		}
		v := in.P[2]/(5.2*l.Scale) + unit01(mixed(h+1)) + float64(k)*0.38
		at := math.Floor(v)
		// One face of the column: its height at v, in radii, its brightness and its dullness.
		one := func(n float64) (high, face, gleam float64) {
			g := hash3(k, int64(n), 1, l.Seed+543)
			return 0.03*cellTone(mixed(g+1)) + 0.06*(v-n-0.5), cellTone(mixed(g + 2)), cellTone(mixed(g + 3))
		}
		high, face, gleam := one(at)
		// The step down to the next is short, never shorter than the texels can draw.
		if step0 := max(0.05, 0.5*in.Texel/l.Scale); v-at > 1-step0 {
			h1, f1, g1 := one(at + 1)
			t := step(1-step0, 1, v-at)
			high, face, gleam = lerp(high, h1, t), lerp(face, f1, t), lerp(gleam, g1, t)
		}
		switch d := (1+high)/math.Cos(off) - 1; {
		case d < least:
			second, beside = least, f
			least, f.face, f.gleam = d, face, gleam
		case d < second:
			second, beside.face, beside.gleam = d, face, gleam
		}
	}
	// At the edge of two faces they stand equally high, and away from it one rises over the other by a little more than the distance.
	f.edge = second - least
	// A texel on the edge shows both, or the edge would run in steps.
	t := 0.5 + 0.5*step(0, max(0.004, 1.5*in.Texel/r), f.edge)
	f.face, f.gleam = lerp(beside.face, f.face, t), lerp(beside.gleam, f.gleam, t)
	worn := max(0.02, 2.6*in.Texel/r)
	f.height = 0.92 * r * (least - sq(max(0, worn-f.edge))/(4*worn))
	return f
}

// drawCrystal is a grown crystal, whose length is P's third coordinate: milky and dense at the root, clear and deep in colour at the tip, with veils inside, fine growth lines across its faces, edges chipped here and there, and each face a little duller or brighter than the next. A round body is cut into such faces.
func drawCrystal(s *Sample, in *Point, q [3]float64, l *Look) {
	side := 1 - in.Side[2]*in.Side[2] // 1 on the faces along the crystal, towards 0 on those of its point
	edge := step(0.20, 0.75, in.Curv)
	var face, gleam float64
	if in.Round {
		f := l.facetAt(in)
		s.Height += f.height
		edge = step(l.soft(in, 0.024), 0, f.edge)
		face, gleam = 0.5*f.face, 0.5*f.gleam
		// A body that grew round bears the rings of its growth, some deep and most faint.
		ring := q[2]*1.7 + 0.16*noise(scaled(q, 1.4), l.Seed+551)
		n := math.Round(ring)
		deep := sq(unit01(hash3(int64(n), 0, 2, l.Seed+553)))
		s.Height -= l.Scale * 0.030 * deep * l.line(in, math.Abs(ring-n-0.3*(unit01(hash3(int64(n), 0, 3, l.Seed+555))-0.5))/1.7, 0.045)
	} else {
		// The direction a face looks tells it from the others.
		face, gleam = noise(scaled(in.Side, 2.6), l.Seed+531), noise(scaled(in.Side, 3.4), l.Seed+533)
	}
	// Growth lines come in bands with smooth stretches between them, and go across face after face.
	band := step(-0.05, 0.45, noise([3]float64{0.5 * face, 0.5 * gleam, q[2] * 1.1}, l.Seed+521))
	lines := l.fbm(in, [3]float64{0.5 * face, 0.5 * gleam, q[2]}, 8, 3, 524) * band * step(0.25, 0.8, side)
	// An edge is no more than where two faces meet, but for a short chip now and then.
	chip := edge * step(0.34, 0.46, l.fbm(in, q, 3.1, 3, 528))
	s.Height += l.Scale * (0.010*lines - 0.014*chip)
	s.Shade = 0.15 * clamp01(-lines)
	if s.heightOnly {
		return
	}
	v := crystalWithin(in, q, in.Along, l)
	deep := s.Color
	for k := range deep {
		deep[k] = 0.50 * math.Pow(max(deep[k], 1e-3), 1.25)
	}
	// Through a clear face the eye meets the far ones: panes along the crystal, lighter and darker, with straight sides, which blur and fade behind milk and in a body without flat faces.
	pane := noise([3]float64{q[0] * 2.2, q[1] * 2.2, q[2]*0.16 + 1.5*face}, l.Seed+536)
	blur := 0.03 + 0.4*v.milk
	if in.Round {
		blur += 0.17
	}
	blur = l.soft(in, blur)
	clear := clamp01(0.36 + 1.3*face + 0.34*(1-0.6*v.milk)*(2*step(-blur, blur, pane)-1) + 0.5*pane)
	col := deep.toward(s.Color.times(1.45), clear)
	col = col.toward(s.Color.toward(crystalMilk, 0.60), 0.85*v.milk)
	col = col.toward(s.Color.toward(crystalMilk, 0.82), 0.7*v.veil)
	s.Color = col.toward(s.Color.toward(crystalMilk, 0.7), 0.60*chip)
	s.Rough += 0.10*gleam + 0.18*v.milk + 0.06*math.Abs(lines) + 0.25*chip
}

// Glows reports whether light inside the surface shows through it unevenly, as Glow says.
func (k *Kind) Glows() bool { return k.Name == Crystal }

// studioLight is how bright a white face stands in the light a model is usually shown in, and fullGlow how bright a crystal that glows may become there: short of white, where a colour turns into another as one channel stops and the others go on.
const (
	studioLight = 0.65
	fullGlow    = 0.95
)

// Glow is the share of its material's light that leaves a surface that Glows at in, whose P, Along, Texel and Base alone it reads: little where it is clear and several times as much where veils and clouds catch it. The brighter places come close to as much as their colour leaves room for, or as the light itself is where that is bright, so that they stay of its colour.
func (l *Look) Glow(in *Point, light RGB) float64 {
	v := crystalWithin(in, scaled(in.P, 1/l.Scale), in.Along, l)
	most, room := 0.0, math.Inf(1)
	color := crystalInside(in.Base, v)
	for k, e := range light {
		if e > 0 {
			most, room = max(most, e), min(room, (fullGlow-studioLight*color[k])/e)
		}
	}
	if most == 0 {
		return 0
	}
	g, room := 0.22+2.3*v.milk+5*v.veil, max(room, most)
	return g / (1 + g/room)
}

// crystalInside is c with what a crystal holds over it.
func crystalInside(c RGB, v within) RGB {
	return c.toward(c.toward(crystalMilk, 0.60), 0.85*v.milk).toward(c.toward(crystalMilk, 0.82), 0.7*v.veil)
}
