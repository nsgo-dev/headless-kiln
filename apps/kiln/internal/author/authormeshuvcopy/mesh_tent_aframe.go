package authormeshuvcopy

import "math"

// mtntBuildAFrame pitches a ridge tent as it stands in a field: the ridge sags between its two poles, the walls run down to a hem pegged to the ground and fold between the pegs, the back is closed, the front flaps are tied to the doorway's sides and a ground sheet covers the floor.
func mtntBuildAFrame(b *mtntBuilder, o MeshTentOptions) {
	w, d, h := o.Width, o.Depth, o.Height
	halfW, halfD := w*0.5, d*0.5
	unit := math.Min(w, h)
	fabric, stripe, seam := b.parts[mtntMatFabric], b.parts[mtntMatStripe], b.parts[mtntMatSeam]
	wood := b.parts[mtntMatWood]
	if b.cord = b.parts[mtntMatRope]; !o.Ropes {
		b.cord = stripe
	}

	ridge := func(z float64) float64 {
		u := z/d + 0.5
		return h - o.Sag*0.55*math.Min(d, 1.6*h)*0.5*4*u*(1-u)
	}
	slope := math.Hypot(halfW, h)
	nx, ny := h/slope, halfW/slope
	bays := mtntMaxInt(2, int(math.Round(d/0.8)))
	// wall is the point of the wall on side sx, u along the ridge from back to front and v from ridge to hem, lifted out of the cloth.
	wall := func(sx, u, v, lift float64) [3]float64 {
		z := -halfD + u*d
		// Between two pegs the hem slackens: it rises and the cloth above it hollows.
		slack := 0.5 - 0.5*math.Cos(2*math.Pi*u*float64(bays))
		in := o.Sag * unit * 0.42 * math.Sin(math.Pi*u) * math.Sin(math.Pi*v)
		in += unit * 0.014 * slack * v * v
		in += unit * 0.0035 * math.Sin(4*math.Pi*u*float64(bays)+b.phases[3]) * v * v * v
		// Creases run from the ends of the ridge, where the poles pull, down into the wall.
		for end, e := range []float64{u, 1 - u} {
			r := math.Hypot(e*d, v*slope) / slope
			in += unit * 0.011 * math.Sin(math.Atan2(e*d, v*slope)*11+b.phases[end]) * math.Exp(-r*3.2) * mtntSmooth(0.03, 0.2, v) * math.Min(1, e*14)
		}
		side := u
		if sx < 0 {
			side = 1 - u
		}
		in += b.ripple(side, v, unit*0.007) - lift
		y := (1-v)*ridge(z) - ny*in + unit*0.012*slack*mtntSmooth(0.75, 1, v)
		return [3]float64{sx * (v*halfW - nx*in), math.Max(y, 0.004), z}
	}
	along, down := mtntMaxInt(o.Segments*2, bays*6), mtntMaxInt(4, o.Segments)
	hem := unit * 0.0042
	for _, sx := range []float64{-1, 1} {
		mtntAddGrid(fabric, along, down, func(u, v float64) [3]float64 { return wall(sx, u, v, 0) }, sx < 0)
		// Panels are sewn together, and a rope runs in the hem.
		for k := 1; k < 3; k++ {
			mtntAddGrid(seam, 1, down, func(u, v float64) [3]float64 {
				return wall(sx, float64(k)/3+(u-0.5)*unit*0.013/d, v, 0.003)
			}, sx < 0)
		}
		line := make([][3]float64, along+1)
		for i := range line {
			line[i] = wall(sx, float64(i)/float64(along), 1, 0)
			line[i][1] = math.Max(line[i][1], hem)
		}
		mtntAddTube(seam, line, hem, 5)
		for k := 0; k <= bays; k++ {
			at := wall(sx, math.Min(math.Max(float64(k)/float64(bays), 0.012), 0.988), 1, 0)
			mtntAddHemPeg(b, at, sx, unit)
		}
	}
	// A tape covers the ridge and the edges of the roof.
	tape := unit * 0.018
	mtntAddGrid(stripe, along, 4, func(u, v float64) [3]float64 {
		s := 2*v - 1
		p := wall(math.Copysign(1, s), u, math.Abs(s)*tape/slope*2, 0.008)
		if s == 0 {
			p[0] = 0
			p[1] += 0.004
		}
		return p
	}, false)
	for _, sx := range []float64{-1, 1} {
		for _, end := range []float64{0, 1} {
			line := make([][3]float64, down+1)
			for i := range line {
				line[i] = wall(sx, end, float64(i)/float64(down), 0.002)
				line[i][1] = math.Max(line[i][1], hem*1.3)
			}
			mtntAddTube(stripe, line, hem*1.3, 6)
		}
	}

	// The back is two panels that meet in the middle and hang to the ground.
	gable := func(front float64, u, v, lift float64) [3]float64 {
		// u runs across from the left and v from the peak down.
		x := (2*u - 1) * halfW * v
		in := unit*0.02*math.Sin(math.Pi*u)*math.Sin(math.Pi*v) + b.ripple(u, v, unit*0.006)
		in += unit * 0.004 * math.Sin(2*math.Pi*u*5+b.phases[4]) * v * v
		in *= math.Min(1, 12*math.Min(u, 1-u))
		return [3]float64{x, math.Max((1-v)*h*0.998, 0.004), front * (halfD - in + lift)}
	}
	across := mtntMaxInt(8, o.Segments)
	mtntAddGrid(fabric, across, down, func(u, v float64) [3]float64 { return gable(-1, u, v, -0.006) }, true)
	mtntAddGrid(seam, 1, down, func(u, v float64) [3]float64 {
		return gable(-1, 0.5+(u-0.5)*unit*0.014/math.Max(w*v, unit*0.014), v, 0)
	}, true)

	poleR := math.Max(0.018, unit*0.012)
	if o.OpenFront {
		for _, sx := range []float64{-1, 1} {
			mtntAddTiedFlap(b, sx, halfW, halfD, h, unit, mtntMaxInt(18, o.Segments*2), mtntMaxInt(12, o.Segments+4))
		}
	} else {
		mtntAddGrid(fabric, across, down, func(u, v float64) [3]float64 { return gable(1, u, v, -0.006) }, false)
		// The left flap laps over the right one and is held by ties.
		mtntAddGrid(fabric, 1, down, func(u, v float64) [3]float64 {
			return gable(1, 0.5+(u-0.35)*unit*0.05/math.Max(w*v, unit*0.05), v, 0.004*(1-u))
		}, false)
		for _, v := range []float64{0.3, 0.48, 0.66, 0.84} {
			p := gable(1, 0.5, v, 0.012)
			for _, sx := range []float64{-1, 1} {
				mtntAddTube(b.cord, [][3]float64{p, {p[0] + sx*unit*0.018, p[1] + unit*0.006, p[2] + 0.006}, {p[0] + sx*unit*0.024, p[1] - unit*0.006, p[2] + 0.006}, p}, unit*0.0018, 4)
			}
		}
	}

	// The ground sheet lies on the ground with its edges turned up against the walls.
	floor := b.parts[mtntMatFloor]
	mtntAddGrid(floor, mtntMaxInt(6, o.Segments), 8, func(u, v float64) [3]float64 {
		s := 2*v - 1
		lip := mtntSmooth(0.9, 1, math.Abs(s))
		y := 0.01 + unit*0.018*lip + b.ripple(u, v, 0.002)
		z := 0.005 + u*0.99
		x := math.Min(halfW*0.965, math.Abs(wall(math.Copysign(1, s), z, 1-(y+unit*0.01)/ridge(z*d-halfD), 0)[0])-unit*0.006)
		return [3]float64{s * x, y, z*d - halfD}
	}, true)

	// The poles stand just inside the ends and carry the ridge on their pins.
	inset := poleR*1.6 + unit*0.035
	for _, sz := range []float64{-1, 1} {
		z := sz * (halfD - inset)
		if sz > 0 {
			z = halfD + poleR*0.4
		}
		top := h + poleR*0.6
		mtntAddCylinder(wood, [3]float64{0, 0, z}, [3]float64{0, top, z}, poleR*1.05, poleR*0.9, 10, true, true)
		mtntAddCylinder(b.parts[mtntMatMetal], [3]float64{0, top, z}, [3]float64{0, top + poleR*3.2, z}, poleR*0.42, poleR*0.3, 6, false, true)
	}
	if o.Sag == 0 {
		mtntAddCylinder(wood, [3]float64{0, h - poleR*1.3, -halfD}, [3]float64{0, h - poleR*1.3, halfD}, poleR, poleR, 8, true, true)
	}

	if o.Ropes {
		reach := math.Max(0.5, unit*0.42)
		for _, sz := range []float64{-1, 1} {
			for _, sx := range []float64{-1, 1} {
				from := [3]float64{sx * 0.006, h + poleR*2.2, sz * (halfD + poleR*0.4)}
				if sz < 0 {
					from[2] = -(halfD - inset)
				}
				mtntAddGuyLine(b, from, [3]float64{sx * halfW * 0.62, 0, sz * (halfD + reach)}, unit)
			}
		}
	}
}

func mtntSmooth(a, b, x float64) float64 {
	t := math.Min(math.Max((x-a)/(b-a), 0), 1)
	return t * t * (3 - 2*t)
}

// mtntAddTiedFlap hangs one front flap from the doorway's edge on side sx, gathered in pleats by a cord a little over half way down.
func mtntAddTiedFlap(b *mtntBuilder, sx, halfW, z0, h, unit float64, across, down int) {
	const tie = 0.6
	narrow := unit * 0.045
	flap := func(u, v float64) [3]float64 {
		edge := halfW * v
		full := halfW * v
		var width float64
		if v < tie {
			// The free edge swings from the peak to the cord.
			t := v / tie
			width = full*(1-mtntSmooth(0.1, 1, t)) + narrow*mtntSmooth(0, 0.5, t)*mtntSmooth(0.1, 1, t)
		} else {
			t := (v - tie) / (1 - tie)
			width = narrow + halfW*0.17*math.Pow(t, 0.7)
		}
		width = math.Min(width, full)
		tight := 1 - width/math.Max(full, 1e-6)
		pleat := math.Sin(2*math.Pi*u*4+b.phases[2]*0.3+v*1.5) * math.Min(1, 8*u)
		deep := unit * 0.017 * tight * math.Min(1, v*6)
		if g := math.Abs(v - tie); g < 0.14 {
			deep *= 0.35 + 0.65*g/0.14
		}
		return [3]float64{
			sx * (edge - u*width + 0.25*deep*math.Cos(2*math.Pi*u*4+v*1.5)*math.Min(1, 8*u)),
			math.Max((1-v)*h, 0.004),
			z0 - 0.004 + (0.014*math.Min(1, v*8)+deep*(1.1+pleat))*math.Min(1, 8*u),
		}
	}
	mtntAddGrid(b.parts[mtntMatFabric], across, down, flap, sx < 0)
	var line [][3]float64
	for k := range 9 {
		a := 2 * math.Pi * float64(k) / 8
		c := flap(0.5, tie)
		line = append(line, [3]float64{c[0] + math.Cos(a)*narrow*0.62, c[1] + math.Sin(a)*narrow*0.12, z0 + unit*0.012 + math.Sin(a)*unit*0.02})
	}
	mtntAddTube(b.cord, line, unit*0.0032, 5)
	c := line[2]
	for _, s := range []float64{-1, 1} {
		mtntAddTube(b.cord, [][3]float64{c, {c[0] + s*unit*0.012, c[1] - unit*0.02, c[2] + unit*0.006}, {c[0] + s*unit*0.016, c[1] - unit*0.05, c[2]}}, unit*0.0022, 4)
	}
}

// mtntAddHemPeg pins the hem at p to the ground beside it.
func mtntAddHemPeg(b *mtntBuilder, p [3]float64, sx, unit float64) {
	out := unit * 0.022
	top := unit * 0.026
	x := p[0] + sx*out
	mtntAddCylinder(b.parts[mtntMatMetal], [3]float64{x - sx*top*0.3, unit * 0.0015, p[2]}, [3]float64{x + sx*top*0.2, top, p[2]}, unit*0.0032, unit*0.004, 6, true, true)
	mtntAddTube(b.cord, [][3]float64{{p[0], p[1] + unit*0.003, p[2] - unit*0.005}, {x + sx*unit*0.004, top * 0.6, p[2]}, {p[0], p[1] + unit*0.003, p[2] + unit*0.005}}, unit*0.0018, 4)
}

// mtntAddGuyLine runs a rope that hangs a little from anchor to a peg at ground, with a wooden runner to tighten it.
func mtntAddGuyLine(b *mtntBuilder, anchor, ground [3]float64, unit float64) {
	ground[0] += b.rng.Signed(0.03)
	ground[2] += b.rng.Signed(0.03)
	dx, dz := ground[0]-anchor[0], ground[2]-anchor[2]
	l := math.Max(math.Hypot(dx, dz), mtntEps)
	dx, dz = dx/l, dz/l
	peg := unit * 0.055
	end := [3]float64{ground[0], peg * 0.6, ground[2]}
	at := func(t float64) [3]float64 {
		return [3]float64{anchor[0] + (end[0]-anchor[0])*t, anchor[1] + (end[1]-anchor[1])*t - 0.02*l*4*t*(1-t), anchor[2] + (end[2]-anchor[2])*t}
	}
	line := make([][3]float64, 7)
	for i := range line {
		line[i] = at(float64(i) / 6)
	}
	mtntAddTube(b.parts[mtntMatRope], line, unit*0.0028, 5)
	mtntAddCylinder(b.parts[mtntMatWood], at(0.7), at(0.7+0.035/math.Max(l, 0.1)), unit*0.0065, unit*0.0065, 8, true, true)
	mtntAddCylinder(b.parts[mtntMatMetal], [3]float64{ground[0] - dx*peg*0.35, unit * 0.003, ground[2] - dz*peg*0.35}, [3]float64{ground[0] + dx*peg*0.3, peg, ground[2] + dz*peg*0.3}, unit*0.0045, unit*0.006, 6, true, true)
}

// mtntAddTube runs a round cord through points.
func mtntAddTube(buf *mtntPartBuf, points [][3]float64, r float64, sides int) {
	n := len(points)
	mtntAddGrid(buf, n-1, sides, func(u, v float64) [3]float64 {
		i := int(math.Round(u * float64(n-1)))
		a, c := points[mtntMaxInt(i-1, 0)], points[min(i+1, n-1)]
		dir := mtntNormalize([3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]})
		ref := [3]float64{0, 1, 0}
		if math.Abs(dir[1]) > 0.95 {
			ref = [3]float64{1, 0, 0}
		}
		s := mtntNormalize(mtntCross(dir, ref))
		t := mtntCross(s, dir)
		sin, cos := math.Sincos(2 * math.Pi * v)
		p := points[i]
		for k := range p {
			p[k] += r * (cos*s[k] + sin*t[k])
		}
		return p
	}, true)
}
