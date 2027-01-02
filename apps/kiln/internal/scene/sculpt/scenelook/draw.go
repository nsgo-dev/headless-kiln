package scenelook

import "math"

// The surfaces' patterns. Each takes q, the point in units of the look's scale, and changes s, which holds the material's own values, so a material's colour, gradient and paint show through. Heights are in units of the scale until the end, where they become metres.

// bend is q pushed about by noise, so cells drawn at it have crooked borders.
func (l *Look) bend(q [3]float64, freq, by float64, seed uint64) [3]float64 {
	p := scaled(q, freq)
	a := noise(p, l.Seed+seed)
	b := noise([3]float64{p[1] + 11.3, p[2] - 7.1, p[0] + 3.7}, l.Seed+seed)
	return [3]float64{q[0] + by*a, q[1] + by*b, q[2] - by*(a+b)*0.7}
}

// cellTone is a number in [-1, 1) that belongs to a cell.
func cellTone(id uint64) float64 { return 2*unit01(id) - 1 }

// tilt leans a cell to its own side: the height at off from its feature point, for a random slope of at most by.
func tilt(c cell, by float64) float64 {
	h := c.id * 0xd6e8feb86659fd93
	const unit = 2.0 / (1 << 21)
	x, y, z := float64(h&(1<<21-1))*unit-1, float64(h>>21&(1<<21-1))*unit-1, float64(h>>42&(1<<21-1))*unit-1
	return by * (x*c.off[0] + y*c.off[1] + z*c.off[2])
}

func drawStone(s *Sample, in *Point, q [3]float64, l *Look) {
	cracked := l.Kind.Name != "stone"
	big := l.fbm(in, q, 0.8, 4, 1)
	c := cells(l.bend(q, 1.9, 0.22, 2), l.Seed+3)
	h := 0.09 * big
	// A faceted break where two blocks meet, cracked open, and finer cracks through some of the blocks; sound stone only swells and sinks there.
	crack := 0.0
	if cracked {
		h += tilt(c, 0.085)
		open := step(-0.40, 0.20, noise(scaled(q, 0.9), l.Seed+4))
		line, mean := l.border(in, c.edge, 0.022+0.026*open, 1)
		crack, mean = line*lerp(0.45, 1, open), mean*lerp(0.45, 1, open)
		if some := step(-0.10, 0.22, noise(scaled(q, 1.1), l.Seed+7)); some > 0 {
			f := cells(l.bend(scaled(q, 2.5), 1.7, 0.26, 5), l.Seed+6)
			fine, rest := l.border(in, f.edge/2.5, 0.018, 1/2.5)
			crack, mean = max(crack, 0.85*some*fine), mean+0.85*some*rest
		}
		crack = min(1, crack+mean)
		h -= 0.060 * crack
	} else {
		h += tilt(c, 0.085) * step(0, 0.30, c.edge)
	}
	grit := l.fbm(in, q, 8, 4, 8)
	lost := l.lost(in, 8, 4)
	see := l.see(in, 0.06)
	pit := blurred(0.40, 0.68, see*noise(scaled(q, 10), l.Seed+9)-0.5*grit, math.Hypot(gone(see), 0.5*lost))
	if !cracked {
		// Sound stone has finer pits, and they gather in some places.
		see = l.see(in, 0.035)
		pit = 0.8 * blurred(0.30, 0.62, see*noise(scaled(q, 17), l.Seed+9)-0.5*grit+0.25*big-0.08, math.Hypot(gone(see), 0.5*lost))
	}
	h += 0.022*grit - 0.018*pit
	s.Height += h * l.Scale
	s.Shade = clamp01(crack + 0.4*pit)
	if s.heightOnly {
		return
	}
	// One stone of many is of one kind: what stains a whole face of rock here and there would run as camouflage over stones of its own size.
	stain := 1.0
	if in.Own != nil {
		stain = 0.3
	} else if !cracked {
		// Cut and carved stone is of one block, whose tone drifts a little.
		stain = 0.5
	}
	tone := 1 + 0.55*stain*big + 0.20*cellTone(c.id) + 0.38*grit
	col := s.Color.times(max(0.28, tone))
	// Iron stains one side of the tone, damp the other.
	hue := noise(scaled(q, 0.55), l.Seed+10)
	col = col.toward(col.mul(RGB{1.20, 1.0, 0.78}), 0.6*stain*step(0.0, 0.5, hue))
	col = col.toward(col.mul(RGB{0.78, 0.92, 1.05}), 0.7*stain*step(0.0, 0.5, -hue))
	col = col.toward(col.dark(0.45), 0.7*pit)
	// Water has run down and left dark streaks.
	wet := blurred(0.05, 0.45, l.fbm(in, [3]float64{q[0] * 1.6, q[1] * 0.45, q[2] * 1.6}, 1.1, 3, 12), l.lost(in, 1.1, 3))
	col = col.toward(col.dark(0.5), 0.5*stain*wet)
	// Broken edges are fresh and pale, creases hold dirt.
	col = col.toward(s.Color.times(1.75), 0.45*min(1, above(1.6*in.Curv+0.4*grit, 0.4*lost)))
	if cracked {
		halo := step(0.20, 0.02, c.edge)
		col = col.toward(col.dark(0.45), 0.6*halo*step(-0.4, 0.2, noise(scaled(q, 2.3), l.Seed+11)))
	}
	s.Color = col.toward(s.Color.dark(0.07), 0.95*clamp01(crack))
	s.Rough += 0.07*crack - 0.06*in.Curv + 0.06*grit - 0.08*wet
}

func drawHide(s *Sample, in *Point, q [3]float64, l *Look) {
	p := l.bend(q, 0.7, 0.35, 21)
	c := cells(p, l.Seed+22)
	f := cells(scaled(p, 2.6), l.Seed+23)
	big := l.fbm(in, q, 0.16, 3, 24)
	fold := l.fbm(in, q, 0.42, 2, 25)
	// Creases run deep where the skin folds and fade out between.
	depth := step(-0.35, 0.40, l.fbm(in, q, 0.5, 2, 28)-0.8*in.Curv)
	crease := lerp(0.15, 1, depth) * (1 - step(0, 0.15, c.edge))
	// Texels too coarse for the small creases keep their mean shade.
	small := (1 - 0.5*depth) * held(1-step(0, 0.20, f.edge), 0.454, l.see(in, 0.16))
	h := 0.15*lerp(0.4, 1, depth)*math.Sqrt(clamp01(c.edge*2.6)) - 0.08*crease + 0.06*math.Sqrt(clamp01(f.edge*2.6))*l.see(in, 0.3) + 0.18*fold
	deep := clamp01(0.95*crease + 0.5*small)
	s.Height += h * l.Scale
	s.Shade = 0.8 * deep
	if s.heightOnly {
		return
	}
	grit := l.fbm(in, q, 5, 2, 26)
	col := s.Color.times(max(0.3, 1+0.65*big+0.20*cellTone(c.id)+0.25*fold+0.25*grit))
	hue := noise(scaled(q, 0.11), l.Seed+27)
	col = col.toward(col.mul(RGB{1.15, 1.0, 0.80}), 0.7*step(0.0, 0.5, hue))
	col = col.toward(col.mul(RGB{0.86, 0.97, 1.0}), 0.7*step(0.0, 0.5, -hue))
	// Paler underneath, as animals are.
	col = col.toward(col.mul(RGB{1.42, 1.34, 1.18}), 0.55*step(-0.1, -0.9, in.Up))
	col = col.toward(col.times(1.45), 0.6*clamp01(in.Curv))
	// The skin between two creases is rubbed pale and smooth.
	col = col.toward(col.times(1.25), 0.4*step(0.15, 0.45, c.edge))
	s.Color = col.toward(s.Color.dark(0.14), 0.84*deep)
	s.Rough += 0.14*deep - 0.10*step(0.2, 0.5, c.edge)
}

func drawScales(s *Sample, in *Point, q [3]float64, l *Look) {
	c := cells(l.bend(q, 0.6, 0.18, 31), l.Seed+32)
	big := l.fbm(in, q, 0.14, 3, 33)
	dome := clamp01(c.edge * 2.4)
	seam, rest := l.border(in, c.edge, 0.085, 1)
	seam += rest
	rib := l.fbm(in, q, 4.5, 2, 34)
	h := 0.24*math.Sqrt(dome*(2-dome)) - 0.05*seam + tilt(c, 0.10) + 0.022*rib
	s.Height += h * l.Scale
	s.Shade = 0.9 * seam
	if s.heightOnly {
		return
	}
	tone := cellTone(c.id)
	col := s.Color.times(max(0.3, 1+0.50*big+0.26*tone+0.20*rib))
	// Bands of another shade break the body up.
	band := step(0.02, 0.22, l.fbm(in, q, 0.21, 2, 35)+0.05*tone)
	col = col.toward(col.mul(RGB{0.55, 0.60, 0.62}), 0.65*band)
	col = col.toward(col.mul(RGB{1.75, 1.60, 1.25}), 0.6*step(-0.05, -0.85, in.Up))
	// Each scale is polished in its middle and dull at its rim.
	col = col.toward(col.times(1.45), 0.5*step(0.15, 0.45, c.edge))
	s.Color = col.toward(s.Color.dark(0.13), 0.9*seam)
	s.Rough += 0.25*seam - 0.16*step(0.12, 0.4, c.edge) + 0.05*tone
}

func drawSkin(s *Sample, in *Point, q [3]float64, l *Look) {
	big := l.fbm(in, q, 0.35, 3, 41)
	vein := l.fbm(in, q, 0.9, 3, 42)
	c := cells(scaled(q, 7), l.Seed+43)
	see := l.see(in, 0.12)
	pore := held(step(0.16, 0.05, c.centre), 0.005, see)
	net := held(1-step(0, 0.2, c.edge), 0.454, see)
	// Under slime or sweat it is taut and its pores are full: a gloss over bumps would glint like wet stone.
	wet := step(0.45, 0.28, in.Rough)
	fine := lerp(1, 0.25, wet)
	pore, net = pore*fine, net*fine
	h := 0.030*vein*lerp(1, 0.15, wet) - 0.010*net - 0.030*pore
	s.Height += h * l.Scale
	s.Shade = 0.25 * clamp01(0.3*net+pore)
	if s.heightOnly {
		return
	}
	col := s.Color.times(1 + 0.16*big + 0.10*vein)
	// Blood shows in patches and where the skin is thin, sallow between.
	blood := clamp01(step(0.0, 0.45, big)*0.6 + 0.5*clamp01(in.Curv))
	col = col.toward(col.mul(RGB{1.10, 0.74, 0.66}), blood*0.42)
	col = col.toward(col.mul(RGB{0.94, 0.98, 0.84}), 0.6*step(0.0, 0.45, -big))
	spot := step(0.50, 0.62, l.see(in, 0.25)*noise(scaled(q, 2.7), l.Seed+44))
	col = col.toward(col.mul(RGB{0.62, 0.48, 0.38}), 0.6*spot*lerp(1, 0.5, wet))
	s.Color = col.toward(col.dark(0.55), 0.30*clamp01(0.3*net+pore))
	s.Rough += fine * (0.05*net - 0.07*step(0, 0.5, vein) - 0.08*clamp01(in.Curv))
}

func drawHorn(s *Sample, in *Point, q [3]float64, l *Look) {
	along := in.Along
	if along < 0 {
		along = 0.5
	}
	// Rings crowd and spread along the horn and wobble around it.
	a := q[2]*2.1 + 0.40*noise([3]float64{q[0] * 0.5, q[1] * 0.5, q[2] * 0.5}, l.Seed+51)
	n := math.Floor(a)
	t := a - n
	deep := 0.45 + 0.55*unit01(hash3(int64(n), 0, 0, l.Seed+52))
	fresh := step(1.0, 0.35, along)
	see := l.see(in, 0.5)
	// A ring rises slowly and drops off at its edge, into a groove no narrower than the texels can draw but shallower instead.
	wide := min(0.45, max(0.32, 3*in.Texel/l.Scale))
	groove := held(deep*(step(wide, 0, t)+step(1-0.55*wide, 1, t))*math.Sqrt(0.32/wide), 0.18, see) * lerp(0.35, 1, fresh)
	fibre := l.fbm(in, [3]float64{q[0], q[1], q[2] * 0.09}, 3.2, 3, 53)
	h := 0.06*see*deep*t*lerp(0.3, 1, fresh) - 0.05*groove + 0.020*fibre
	s.Height += h * l.Scale
	s.Shade = 0.25 * clamp01(groove)
	if s.heightOnly {
		return
	}
	tone := 2*unit01(hash3(int64(n), 1, 0, l.Seed+52)) - 1
	col := s.Color.times(lerp(0.50, 1.12, step(0.0, 0.8, along)) * (1 + 0.05*tone*see + 0.11*fibre))
	col = col.toward(col.mul(RGB{1.08, 0.94, 0.76}), step(0, 0.4, noise(scaled(q, 0.6), l.Seed+54)))
	col = col.toward(col.times(1.5), 0.5*clamp01(in.Curv))
	s.Color = col.toward(col.dark(0.50), 0.36*clamp01(groove))
	s.Rough += 0.18*groove - 0.10*step(0.5, 1, along) - 0.06*fibre
}

func drawBone(s *Sample, in *Point, q [3]float64, l *Look) {
	long := [3]float64{q[0], q[1], q[2] * 0.16}
	big := l.fbm(in, q, 0.8, 3, 61)
	fibre := l.fbm(in, long, 4, 3, 62)
	h := 0.03*big + 0.012*fibre
	s.Height += h * l.Scale
	if s.heightOnly {
		return
	}
	col := s.Color.times(1 + 0.06*big + 0.03*fibre)
	stain := clamp01(0.35*blurred(-0.1, 0.7, big, l.lost(in, 0.8, 3)) + 1.3*(1-in.Open) - 0.6*in.Curv)
	if in.Along >= 0 {
		// Teeth, claws and bones are stained where they leave the flesh.
		stain = clamp01(stain + 0.8*step(0.45, 0.0, in.Along))
	}
	col = col.toward(col.mul(RGB{0.70, 0.50, 0.29}), 0.8*stain)
	s.Color = col
	s.Rough += 0.12*stain + 0.04*fibre
}

func drawBark(s *Sample, in *Point, q [3]float64, l *Look) {
	p := l.bend([3]float64{q[0], q[1], q[2] * 0.26}, 1.1, 0.26, 71)
	c := cells(p, l.Seed+72)
	fibre := l.fbm(in, [3]float64{q[0], q[1], q[2] * 0.13}, 3.0, 4, 73)
	big := l.fbm(in, q, 0.45, 3, 74)
	// Plates stand proud with rounded, frayed shoulders; the fissures between them are wide and deep.
	e := c.edge + 0.07*fibre
	lost := l.lost(in, 3.0, 4)
	frayed := 0.07 * lost
	plate := blurred(-0.01, 0.17, e, frayed)
	flake := l.fbm(in, [3]float64{q[0], q[1], q[2] * 0.8}, 2.2, 2, 75)
	h := 0.30*plate + 0.085*fibre*lerp(0.5, 1, plate) + 0.05*math.Abs(flake) + tilt(c, 0.10)
	s.Height += h * l.Scale
	s.Shade = 0.95 * (1 - plate)
	if s.heightOnly {
		return
	}
	// The fibres that the texels cannot hold are paler where they make a plate wider.
	pale := 0.5 * lost * (step(-0.01, 0.17, e+frayed) - step(-0.01, 0.17, e-frayed)) / max(plate, 0.12)
	col := s.Color.times(max(0.3, 1+0.40*big+0.22*cellTone(c.id)+0.75*(fibre+pale)))
	// Weathered plates turn grey, sheltered ones stay brown.
	col = col.toward(RGB{1.05, 1, 0.93}.times(1.35*col.luma()), 0.55*blurred(-0.2, 0.4, big+0.3*in.Curv, l.lost(in, 0.45, 3)))
	col = col.toward(col.times(1.45), 0.5*blurred(0.30, 0.5, e, frayed))
	s.Color = col.toward(s.Color.dark(0.16), 0.88*(1-plate))
	s.Rough += 0.05*(1-plate) + 0.05*fibre
}

func drawWood(s *Sample, in *Point, q [3]float64, l *Look) {
	// The rings of a trunk whose heart lies outside the part, so its faces show long arches.
	k := l.bend([3]float64{q[0], q[1], q[2] * 0.06}, 0.35, 0.8, 81)
	r := math.Hypot(k[0]+5.3, k[1]*0.8+2.1) * 1.55
	n := math.Floor(r)
	t := r - n
	see := l.see(in, 0.6)
	// A cut across the fibres shows the rings alone: the pores are too fine to see there.
	side := step(0.95, 0.6, math.Abs(in.Side[2]))
	// Under a lacquer, which its gloss tells, the grain is filled and sanded flat and its contrast is quiet.
	gloss := step(0.46, 0.38, in.Rough)
	quiet := lerp(1, 0.5, gloss)
	late := held(step(0.30, 0.92, t)*step(1.0, 0.95, t), 0.365, see)
	fibre := l.fbm(in, [3]float64{q[0], q[1], q[2] * 0.035}, 5.5, 3, 82)
	pore := lerp(0.15, 1, side) * held(step(0.24, 0.46, noise([3]float64{q[0] * 9, q[1] * 9, q[2] * 0.55}, l.Seed+83)), 0.107, l.see(in, 0.09))
	h := 0.030*late + 0.035*fibre - 0.045*pore
	s.Height += h * l.Scale * lerp(1, 0.15, gloss)
	s.Shade = 0.4 * quiet * pore
	if s.heightOnly {
		return
	}
	tone := 2*unit01(hash3(int64(n), 0, 0, l.Seed+84)) - 1
	big := l.fbm(in, [3]float64{q[0], q[1], q[2] * 0.2}, 0.3, 2, 85)
	col := s.Color.times(max(0.35, 1.12+quiet*(0.10*tone*see+0.55*fibre+0.35*big)))
	col = col.toward(s.Color.mul(RGB{0.52, 0.42, 0.34}), 0.72*quiet*late)
	col = col.toward(col.dark(0.4), 0.7*quiet*pore)
	col = col.toward(col.times(1.45), 0.5*clamp01(1.3*in.Curv))
	col = col.toward(col.dark(0.42), 0.6*clamp01(1.4*(1-in.Open)))
	s.Color = col
	s.Rough += quiet * (0.14*pore - 0.09*late - 0.10*clamp01(in.Curv) + 0.12*fibre)
}

func drawMoss(s *Sample, in *Point, q [3]float64, l *Look) {
	c := cells(l.bend(q, 0.8, 0.3, 91), l.Seed+92)
	big := l.fbm(in, q, 0.25, 3, 93)
	leaf := l.fbm(in, q, 5, 3, 94)
	tuft := clamp01(1 - 1.15*c.centre)
	h := 0.42*tuft + 0.15*leaf
	s.Height += h * l.Scale
	s.Shade = 0.8 * step(0.5, 0.05, tuft)
	if s.heightOnly {
		return
	}
	col := s.Color.times(max(0.25, 0.55+0.85*tuft+0.8*leaf+0.4*big))
	col = col.toward(col.mul(RGB{1.55, 1.22, 0.85}), 0.6*step(0.0, 0.45, big+0.12*cellTone(c.id)))
	col = col.toward(col.mul(RGB{1.8, 1.6, 1.3}), 0.5*blurred(0.12, 0.5, leaf, l.lost(in, 5, 3)))
	s.Color = col.toward(col.dark(0.3), 0.6*step(0.45, 0.05, tuft))
	s.Rough += 0.03 * leaf
}

func drawLeather(s *Sample, in *Point, q [3]float64, l *Look) {
	c := cells(l.bend(scaled(q, 2.2), 0.8, 0.25, 101), l.Seed+102)
	big := l.fbm(in, q, 0.22, 3, 103)
	fold := noise(l.bend(scaled(q, 0.38), 0.5, 0.25, 104), l.Seed+105)
	// Leather creases where it bends, in soft folds: in the hollows of the form, never as lines across an open face.
	wrinkle := step(0.28, 0.0, math.Abs(fold)) * clamp01(step(0.04, 0.4, -in.Curv)+step(0.2, 0.5, 1-in.Open))
	see := l.see(in, 0.35)
	seam := held(step(0.20, 0.02, c.edge), 0.49, see)
	h := 0.07*see*math.Sqrt(clamp01(2.5*c.edge)) - 0.10*wrinkle + 0.06*big
	s.Height += h * l.Scale
	s.Shade = 0.6 * clamp01(0.5*seam+0.6*wrinkle)
	if s.heightOnly {
		return
	}
	worn := clamp01(1.5 * in.Curv)
	col := s.Color.times(max(0.4, 1+0.12*big+0.10*cellTone(c.id)*see))
	col = col.toward(s.Color.mul(RGB{1.5, 1.42, 1.34}), 0.4*worn)
	col = col.toward(col.dark(0.35), clamp01(0.2*seam+0.3*wrinkle))
	s.Color = col.toward(col.dark(0.4), 0.65*clamp01(1.4*(1-in.Open)))
	s.Rough += 0.20*seam + 0.10*wrinkle + 0.06*worn - 0.05*step(0, 0.4, -big)
}

// drawVelvet is a short, dense nap that a hand has stroked this way and that: broad, faint changes of tone and a fine even grain, with no weave.
func drawVelvet(s *Sample, in *Point, q [3]float64, l *Look) {
	nap := l.fbm(in, q, 0.9, 2, 121)
	s.Height += 0.015 * nap * l.Scale
	if s.heightOnly {
		return
	}
	stroke := l.fbm(in, q, 0.035, 2, 122)
	col := s.Color.times(1 + 0.13*stroke + 0.16*nap)
	s.Color = col.toward(col.dark(0.5), 0.5*clamp01(1.3*(1-in.Open)))
}

func drawCloth(s *Sample, in *Point, q [3]float64, l *Look) {
	big := l.fbm(in, q, 0.06, 3, 111)
	see := l.see(in, 0.5)
	const mean = math.Pi / 4 * 0.85
	weave, slub := mean, 0.0
	if see > 0 {
		weave = 0
		// The weave is laid from the three sides and mixed by how squarely each faces the surface.
		p := l.bend(q, 0.35, 0.22, 112)
		var sum float64
		for a := range 3 {
			w := in.Side[a] * in.Side[a]
			w = w * w * w
			if w < 0.02 {
				continue
			}
			u, v := p[(a+1)%3], p[(a+2)%3]
			iu, iv := math.Floor(u), math.Floor(v)
			x, y := math.Abs(2*(u-iu)-1), math.Abs(2*(v-iv)-1)
			// Over one, under one: the thread on top is the warp on even crossings and the weft on odd ones.
			warp := int64(iu)&1 == int64(iv)&1
			across, along, thread := x, y, hash3(int64(iu), 0, int64(a), l.Seed+113)
			if !warp {
				across, along, thread = y, x, hash3(0, int64(iv), int64(a), l.Seed+114)
			}
			weave += w * math.Sqrt(max(0, 1-across*across)) * (1 - 0.45*along*along)
			slub += w * (2*unit01(thread) - 1)
			sum += w
		}
		weave, slub = held(weave/sum, mean, see), slub/sum*see
	}
	s.Height += (0.42*weave + 0.25*big) * l.Scale
	s.Shade = 0.45 * (1 - weave)
	if s.heightOnly {
		return
	}
	lint := l.fbm(in, q, 0.5, 3, 115)
	col := s.Color.times(max(0.2, (0.45+0.72*weave)*(1+0.16*slub+0.16*lint+0.18*big)))
	col = col.toward(col.times(1.5), 0.5*clamp01(1.3*in.Curv))
	s.Color = col.toward(col.dark(0.45), 0.35*clamp01(1.5*(1-in.Open)))
	s.Rough += 0.04 * lint
}

// scratched is what scratches come to over a patch.
const scratched = 0.046

// scratches are fine straight strokes in a few directions, from 0 to 1.
func (l *Look) scratches(in *Point, q [3]float64, seed uint64) float64 {
	a := l.see(in, 0.035)
	if a == 0 {
		return scratched
	}
	x := noise([3]float64{q[0]*14 + q[1]*9, q[1]*1.1 - q[0]*0.7, q[2] * 13}, l.Seed+seed)
	y := noise([3]float64{q[0]*1.2 + q[2]*0.8, q[1]*15 - q[2]*6, q[2]*1.3 + q[0]}, l.Seed+seed+1)
	return held(max(step(0.42, 0.62, x), step(0.42, 0.62, y)), scratched, a)
}

func drawMetal(s *Sample, in *Point, q [3]float64, l *Look) {
	big := l.fbm(in, q, 1.3, 4, 121)
	fine := l.fbm(in, q, 9, 3, 122)
	scratch := l.scratches(in, q, 123)
	dent := noise(scaled(q, 2.1), l.Seed+125)
	h := 0.010*dent + 0.0018*fine - 0.0030*scratch
	s.Height += h * l.Scale
	if s.heightOnly {
		return
	}
	dull := blurred(-0.05, 0.40, big, l.lost(in, 1.3, 4))
	edge := clamp01(1.8 * in.Curv)
	grime := clamp01(1.5*(1-in.Open)-0.5*in.Curv) * step(-0.5, 0.3, big+0.3)
	col := s.Color.times(1 + 0.12*fine - 0.22*dull)
	col = col.toward(s.Color.times(1.3), 0.6*edge+0.35*scratch)
	s.Color = col.toward(RGB{0.05, 0.042, 0.035}, 0.72*grime)
	s.Rough += 0.22*dull - 0.14*edge + 0.06*scratch + 0.10*fine + 0.35*grime
	s.Metal = lerp(s.Metal, s.Metal*0.35, grime)
}

func drawPainted(s *Sample, in *Point, q [3]float64, l *Look) {
	big := l.fbm(in, q, 1.2, 4, 131)
	chipNoise := l.fbm(in, q, 5, 4, 132)
	// Paint goes first where hands and corners knock: on edges, then in stray chips.
	w := l.soft(in, 0.05)
	edge := max(0, in.Curv)
	m := 1.5*edge + lerp(0.5, 0.95, clamp01(4*edge))*chipNoise + 0.30*big - 0.06*step(0.1, 0, edge)
	chip := step(0.58, 0.58+w, m)
	rim := step(0.42, 0.58, m) * (1 - chip)
	scratch := l.scratches(in, q, 133)
	peel := 0.006 * chip
	h := 0.0012*l.fbm(in, q, 12, 2, 134) - peel - 0.002*scratch
	s.Height += h * l.Scale
	s.Shade = 0.15 * chip
	if s.heightOnly {
		return
	}
	grime := clamp01(1.5*(1-in.Open)) * step(-0.4, 0.4, big+0.3)
	col := s.Color.times(1 + 0.22*big + 0.10*chipNoise)
	col = l.settle(col.toward(col.times(1.7), 0.35*scratch+0.30*rim), in.Base, Lightness(in.Base))
	steel := RGB{0.30, 0.29, 0.28}.toward(RGB{0.16, 0.055, 0.02}, 0.75*step(-0.1, 0.35, chipNoise-0.5*in.Curv))
	col = col.toward(steel, chip)
	s.Color = col.toward(RGB{0.045, 0.038, 0.030}, 0.65*grime)
	s.Rough = lerp(s.Rough+0.16*step(0, 0.4, big)+0.12*scratch, 0.52, chip) + 0.3*grime
	s.Metal = lerp(s.Metal, 0.75, chip) * (1 - 0.7*grime)
}

func drawRusty(s *Sample, in *Point, q [3]float64, l *Look) {
	big := l.fbm(in, q, 1.9, 4, 141)
	fine := l.fbm(in, q, 7, 4, 142)
	// It has crept over the steel from the hollows, thin and freckled at its edges, and has worn off where things rub.
	w := l.soft(in, 0.60)
	m := 0.75*big + 0.45*fine + 1.1*(1-in.Open) - 1.2*max(0, in.Curv) + 0.66
	lostBig, lostFine := l.lost(in, 1.9, 4), l.lost(in, 7, 4)
	lost := math.Hypot(0.75*lostBig, 0.45*lostFine)
	rust := blurred(0, w, m, lost)
	thick := blurred(0.28, 0.62, m, lost)
	h := rust*(0.010*fine+0.004) + 0.010*thick*(1+fine) - 0.0025*(1-rust)*l.scratches(in, q, 143)
	s.Height += h * l.Scale
	s.Shade = 0.12 * thick
	if s.heightOnly {
		return
	}
	tone := 0.45 + 0.9*fine + 0.5*big + 0.4*noise(scaled(q, 3.1), l.Seed+144)
	if lost > 0 {
		// The noise that the texels cannot hold is redder where it makes the rust wider.
		tone += 0.5 * (0.75*0.5*lostBig*lostBig + 0.45*0.9*lostFine*lostFine) / lost * (step(0, w, m+lost) - step(0, w, m-lost)) / max(rust, 0.1)
	}
	tone = clamp01(tone)
	col := RGB{0.105, 0.030, 0.011}.toward(RGB{0.30, 0.105, 0.030}, tone)
	col = col.toward(RGB{0.045, 0.020, 0.013}, 0.65*thick*(1-tone))
	bare := s.Color.times(1+0.14*fine-0.25*blurred(-0.5, 0, m, lost)).toward(s.Color.mul(RGB{0.62, 0.42, 0.28}), 0.6*blurred(-0.35, 0, m, lost))
	s.Color = bare.toward(col, rust)
	s.Rough = lerp(s.Rough+0.15*fine+0.2*blurred(-0.4, 0, m, lost), 0.95-0.08*tone, rust)
	s.Metal = lerp(s.Metal, 0.05, rust)
}
