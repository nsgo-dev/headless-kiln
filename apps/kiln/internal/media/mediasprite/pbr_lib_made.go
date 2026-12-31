package mediasprite

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

// evalPBRFabric is a plain weave of flax yarn: threads of uneven thickness and tone that rise and dip over each other, wander a little, and leave small gaps.
func evalPBRFabric(u, v float64, scale int, seed uint64) pbrSample {
	threads := 96 * scale // even, so that the weave closes on itself
	n := float64(threads)
	tu := u*n + 1.1*(mediatrimsheet.EvalFBM2D(u, v, 7*scale, 3, seed^0x9901)-0.5)
	tv := v*n + 1.1*(mediatrimsheet.EvalFBM2D(u, v, 7*scale, 3, seed^0x9902)-0.5)
	ix, iy := math.Floor(tu), math.Floor(tv)
	fu, fv := tu-ix, tv-iy
	side := 1.0
	if (int(ix)+int(iy))&1 != 0 {
		side = -1
	}
	// yarn is one thread at its middle's place across the cloth: how high it stands at across, -0.5 to 0.5 of the pitch, and its tone.
	yarn := func(i, along, across, rise float64, set uint64) (float64, float64) {
		id := uint64(mediatrimsheet.ModPos(int(i), threads))
		// A slub is a stretch where the yarn was spun thicker.
		slub := mediatrimsheet.EvalFBMAniso((float64(id)+0.5)/n, along, threads, 9*scale, 2, seed^set)
		half := 0.40 + 0.22*(slub-0.5) + 0.07*(mediatrimsheet.HashFloat(id, set, seed)-0.5)
		x := across / half
		if x*x >= 1 {
			return -1, 0
		}
		return 0.55*math.Sqrt(1-x*x) + 0.42*rise, 0.80 + 0.22*mediatrimsheet.HashFloat(id, set+1, seed) + 0.40*(slub-0.5)
	}
	warp, warpTone := yarn(ix, v, fu-0.5, side*math.Sin(math.Pi*fv), 0x9911)
	weft, weftTone := yarn(iy, u, fv-0.5, -side*math.Sin(math.Pi*fu), 0x9921)

	fuzz := mediatrimsheet.EvalFBM2D(u, v, 150*scale, 2, seed^0x9903)
	broad := mediatrimsheet.EvalFBM2D(u, v, 3*scale, 4, seed^0x9904)
	top, tone, ply := warp, warpTone, v*n+0.9*fu
	col := tint{0.70, 0.635, 0.525}
	if weft > warp {
		top, tone, ply = weft, weftTone, u*n+0.9*fv
		col = tint{0.66, 0.595, 0.485}
	}
	if top < -0.4 {
		dark := 0.75 + 0.5*fuzz
		return pbrSample{r: 0.20 * dark, g: 0.17 * dark, b: 0.13 * dark, h: 0.12, ao: 0.35, rough: 0.96}
	}
	twist := 0.5 + 0.5*math.Sin(2*math.Pi*2*ply)
	z := mediatexpack.Clamp01(0.42 + 0.60*top)
	col = col.toward(tint{0.74, 0.62, 0.44}, 0.45*(broad-0.3)).times(tone * (0.50 + 0.56*z) * (0.90 + 0.20*fuzz) * (0.95 + 0.07*twist) * (0.90 + 0.20*broad))
	return pbrSample{r: col[0], g: col[1], b: col[2], h: 0.12 + 0.50*z + 0.03*twist + 0.16*(broad-0.5) + 0.04*(fuzz-0.5), ao: 0.45 + 0.55*z, rough: 0.88 + 0.10*fuzz}
}

// hullPlate is the plate of a hull at (u, v): its hash, the distances of the point from its middle and its half sizes, in the grid's cells.
func hullPlate(u, v float64, n int, seed uint64) (id draws, x, y, hx, hy float64) {
	fx, fy := u*float64(n), v*float64(n)
	// Blocks of two by two cells are cut in a few ways, and every second row of blocks stands one cell across.
	by := math.Floor(fy / 2)
	if mediatrimsheet.ModPos(int(by), n/2)&1 != 0 {
		fx++
	}
	bx := math.Floor(fx / 2)
	block := draws(mediatrimsheet.HashUint64(uint64(mediatrimsheet.ModPos(int(bx), n/2)), uint64(mediatrimsheet.ModPos(int(by), n/2)), seed))
	lx, ly := fx-2*bx, fy-2*by
	x0, y0, w, h := 0.0, 0.0, 2.0, 2.0
	part := 0.0
	halve := func(l float64, at *float64, size *float64, cut float64, k float64) {
		if l < cut {
			*size = cut
		} else {
			*at, *size = cut, *size-cut
			part += k
		}
	}
	switch cut := block.next(); {
	case cut < 0.22:
	case cut < 0.52:
		halve(lx, &x0, &w, []float64{0.7, 1, 1.3}[int(block.next()*3)], 1)
		if part == 1 && block.next() < 0.6 {
			halve(ly, &y0, &h, 1, 2)
		}
	case cut < 0.82:
		halve(ly, &y0, &h, []float64{0.6, 1, 1.4}[int(block.next()*3)], 1)
		if part == 0 && block.next() < 0.6 {
			halve(lx, &x0, &w, 1, 2)
		}
	default:
		halve(lx, &x0, &w, 1.25, 1)
		halve(ly, &y0, &h, 0.75, 2)
	}
	id = draws(mediatrimsheet.HashUint64(uint64(block), uint64(part), seed^0xff10))
	return id, lx - x0 - w/2, ly - y0 - h/2, w / 2, h / 2
}

// roundBox is the distance to the outline of a box of half sizes hx and hy with corners rounded by r, negative inside.
func roundBox(x, y, hx, hy, r float64) float64 {
	dx, dy := math.Abs(x)-hx+r, math.Abs(y)-hy+r
	return math.Min(math.Max(dx, dy), 0) + math.Hypot(math.Max(dx, 0), math.Max(dy, 0)) - r
}

// evalPBRSciFiHull is the skin of a ship: painted alloy plates of mixed sizes with raised and sunk fields, hatches, vents and bolts, chipped at the edges and streaked from the seams down.
func evalPBRSciFiHull(u, v float64, scale int, seed uint64) pbrSample {
	// The tile's border runs through the plates and not along a seam.
	u, v = u+0.03/float64(scale), v+0.045/float64(scale)
	n := 8 * scale
	id, x, y, hx, hy := hullPlate(u, v, n, seed)
	kind, tone, alloy, mark := id.next(), id.next(), id.next(), id.next()

	big := mediatrimsheet.EvalFBM2D(u, v, 4*scale, 5, seed^0xff01)
	fine := mediatrimsheet.EvalFBM2D(u, v, 40*scale, 4, seed^0xff02)
	brush := mediatrimsheet.EvalFBMAniso(u, v, 90*scale, 6*scale, 3, seed^0xff03)
	// Streaks run down from the seams, V pointing down.
	streak := mediatrimsheet.EvalFBMAniso(u, v, 70*scale, 2*scale, 4, seed^0xff04)

	edge := -roundBox(x, y, hx, hy, 0.05) // the way in from the seam's middle
	plate := mediatrimsheet.Smoothstep(0.016, 0.040, edge)
	h := 0.18 + 0.42*plate + 0.05*tone*plate

	paint := tint{0.545, 0.565, 0.58}.times(0.90 + 0.18*tone)
	metal, rough := 0.72, 0.40+0.12*fine
	switch {
	case alloy < 0.20:
		paint, metal, rough = tint{0.285, 0.30, 0.325}.times(0.9+0.25*tone), 0.80, 0.46+0.12*fine
	case alloy > 0.86:
		paint, metal, rough = tint{0.60, 0.585, 0.555}, 0.95, 0.26+0.16*brush
	}
	ao := 0.30 + 0.70*mediatrimsheet.Smoothstep(0.0, 0.10, edge)
	// chipped gathers where an edge stands proud and loses its paint, sunk where dirt collects.
	chipped, sunk := mediatrimsheet.Smoothstep(0.10, 0.03, edge)*plate, 0.0
	small := math.Min(hx, hy)

	field := func(d, step, wide float64) { // a step in the plate's height at the outline d
		in := mediatrimsheet.Smoothstep(wide, -wide, d)
		h += step * in
		rim := mediatrimsheet.Smoothstep(0.05, 0.0, math.Abs(d))
		if step < 0 {
			ao *= 1 - 0.5*rim*in
			sunk = math.Max(sunk, rim*in)
			chipped = math.Max(chipped, 0.8*rim*(1-in))
		} else {
			ao *= 1 - 0.45*rim*(1-in)
			chipped = math.Max(chipped, 0.8*rim*in)
		}
	}
	groove := func(d, half float64) {
		in := mediatrimsheet.Smoothstep(half, 0.4*half, math.Abs(d))
		h -= 0.13 * in
		ao *= 1 - 0.55*in
		sunk = math.Max(sunk, in)
		paint = paint.times(1 - 0.45*in)
	}
	bolt := func(bx, by, r float64) {
		d := math.Hypot(bx, by) / r
		if d > 1.7 {
			return
		}
		ao *= mediatrimsheet.Lerp(0.55, 1, mediatrimsheet.Smoothstep(1, 1.7, d))
		if d < 1 {
			h += 0.09 * math.Sqrt(1-d*d)
			paint = paint.toward(tint{0.50, 0.50, 0.49}, 0.8)
			// The driver's slot.
			if d < 0.55 && math.Abs(bx+0.6*by) < 0.18*r {
				h -= 0.07
				paint = paint.times(0.45)
			}
		}
	}
	corners := func(inset, r float64) { bolt(math.Abs(x)-hx+inset, math.Abs(y)-hy+inset, r) }

	switch {
	case small < 0.36:
		// A narrow strip carries a duct: two rounded ribs along it.
		along, across, hl := x, y, hx
		if hy > hx {
			along, across, hl = y, x, hy
		}
		d := roundBox(along, math.Abs(across)-0.10, hl-0.12, 0.055, 0.05)
		if d < 0 {
			h += 0.16 * math.Sqrt(mediatexpack.Clamp01(-d/0.055))
		}
		ao *= mediatrimsheet.Lerp(0.55, 1, mediatrimsheet.Smoothstep(0, 0.05, math.Abs(d)))
		sunk = math.Max(sunk, mediatrimsheet.Smoothstep(0.03, 0, d)*mediatrimsheet.Smoothstep(-0.01, 0.01, d))
	case kind < 0.24:
		// A sunk field with a vent of slanted slots.
		field(roundBox(x, y, hx-0.17, hy-0.17, 0.06), -0.10, 0.012)
		if roundBox(x, y, hx-0.24, hy-0.24, 0.04) < 0 {
			p := y / 0.115
			f := p - math.Floor(p)
			slot := mediatrimsheet.Smoothstep(0.10, 0.22, f) * mediatrimsheet.Smoothstep(0.62, 0.56, f)
			h -= 0.16*slot - 0.08*f*mediatrimsheet.Smoothstep(1, 0.88, f)*(1-slot)
			ao *= 1 - 0.72*slot
			paint = paint.times(1 - 0.75*slot)
			sunk = math.Max(sunk, 0.8*slot)
		}
		corners(0.085, 0.032)
	case kind < 0.46:
		// A raised armour field.
		field(roundBox(x, y, hx-0.16, hy-0.16, 0.10), 0.11, 0.022)
		corners(0.08, 0.030)
	case kind < 0.68:
		// A hatch let into the plate at one end, with a latch.
		ox, oy := x, y
		if hx > hy {
			ox -= (mark - 0.5) * (hx - hy)
		} else {
			oy -= (mark - 0.5) * (hy - hx)
		}
		r := small - 0.22
		groove(roundBox(ox, oy, r, r, 0.09), 0.020)
		field(roundBox(ox, oy, r-0.07, r-0.07, 0.05), -0.035, 0.012)
		field(roundBox(ox, oy-0.5*r, 0.34*r, 0.055, 0.03), -0.10, 0.010)
		corners(0.085, 0.034)
	case kind < 0.84:
		// Etched lines that bend at 45 degrees along the plate.
		a, b := x, y
		if hy > hx {
			a, b = y, x
		}
		bend := 0.22 * mediatrimsheet.Smoothstep(-0.11, 0.11, a-(mark-0.5)*0.8)
		if roundBox(x, y, hx-0.11, hy-0.11, 0.02) < 0 {
			for _, o := range []float64{-0.14, 0, 0.09} {
				groove(b-o-bend+0.11, 0.013)
			}
		}
		corners(0.075, 0.028)
	default:
		corners(0.09, 0.036)
		if small > 0.6 {
			bolt(x, math.Abs(y)-hy+0.09, 0.036)
			bolt(math.Abs(x)-hx+0.09, y, 0.036)
		}
	}
	// Signal paint: a band across one plate in eight.
	if mark > 0.87 && small > 0.45 {
		band := mediatrimsheet.Smoothstep(0.012, 0, math.Abs(y+0.4*hy)-0.10) * mediatrimsheet.Smoothstep(0.09, 0.10, edge)
		paint = paint.toward(tint{0.74, 0.335, 0.085}, 0.92*band)
		metal, rough = mediatrimsheet.Lerp(metal, 0.25, band), mediatrimsheet.Lerp(rough, 0.55, band)
	}

	// The seam is the same metal whichever plates lie beside it.
	paint = tint{0.50, 0.51, 0.52}.toward(paint, plate)
	metal, rough = mediatrimsheet.Lerp(0.72, metal, plate), mediatrimsheet.Lerp(0.46, rough, plate)

	col := paint.times(0.88 + 0.16*big + 0.10*(fine-0.5) + 0.10*(brush-0.5))
	// Chips down to bright alloy, in groups.
	chip := mediatrimsheet.Smoothstep(0.80, 0.86, 0.55*chipped+0.75*fine+0.55*(big-0.35))
	col = col.toward(tint{0.70, 0.70, 0.69}, 0.85*chip)
	metal, rough = mediatrimsheet.Lerp(metal, 0.96, chip), mediatrimsheet.Lerp(rough, 0.30, chip)
	h -= 0.012 * chip
	// Soot and oil in the seams and below them.
	under := plate * mediatrimsheet.Smoothstep(1.1, 0, y+hy) * mediatrimsheet.Smoothstep(0.50, 0.78, streak)
	grime := mediatexpack.Clamp01(0.75*(1-plate) + 0.55*sunk + 0.55*under + 0.35*mediatrimsheet.Smoothstep(0.55, 0.8, big)*fine)
	col = col.toward(tint{0.10, 0.092, 0.082}, 0.80*grime)
	rough = mediatrimsheet.Lerp(rough, 0.78, grime) + 0.10*(big-0.5)
	metal *= 1 - 0.6*grime
	return pbrSample{r: col[0], g: col[1], b: col[2], h: h + 0.006*(fine-0.5), ao: ao, rough: rough, metal: metal}
}
