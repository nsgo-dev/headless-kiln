package mediasprite

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

// tint is an sRGB colour.
type tint [3]float64

func (c tint) toward(d tint, t float64) tint {
	return tint{c[0] + (d[0]-c[0])*t, c[1] + (d[1]-c[1])*t, c[2] + (d[2]-c[2])*t}
}

func (c tint) times(k float64) tint { return tint{c[0] * k, c[1] * k, c[2] * k} }

// near calls item for every cell of an n by n grid over the tile that lies within reach cells of (u, v), with the offset of (u, v) from the cell's corner in cells and the cell's own hash, which repeats with the tile.
func near(u, v float64, n, reach int, seed uint64, item func(x, y float64, id uint64)) {
	fx, fy := u*float64(n), v*float64(n)
	ix, iy := int(math.Floor(fx)), int(math.Floor(fy))
	for cy := iy - reach; cy <= iy+reach; cy++ {
		for cx := ix - reach; cx <= ix+reach; cx++ {
			item(fx-float64(cx), fy-float64(cy), mediatrimsheet.HashUint64(uint64(mediatrimsheet.ModPos(cx, n)), uint64(mediatrimsheet.ModPos(cy, n)), seed))
		}
	}
}

// draws hands out numbers in [0, 1) from one hash.
type draws uint64

func (d *draws) next() float64 {
	*d = *d*0xd1342543de82ef95 + 0x2545f4914f6cdd1d
	h := uint64(*d)
	h ^= h >> 32
	h *= 0xd6e8feb86659fd93
	h ^= h >> 32
	return float64(h>>11) / (1 << 53)
}

// between is a number of d's between a and b.
func (d *draws) between(a, b float64) float64 { return a + (b-a)*d.next() }

// evalPBRGrassGround is a lawn seen from above: some fifteen thousand blades in six storeys, each bent, tapered and folded along its middle, with a few dry ones, clover between them and soil below.
func evalPBRGrassGround(u, v float64, scale int, seed uint64) pbrSample {
	patch := mediatrimsheet.EvalFBM2D(u, v, 3*scale, 4, seed^0x1601)
	crumbs := mediatrimsheet.EvalFBM2D(u, v, 26*scale, 4, seed^0x1602)
	comb := mediatrimsheet.EvalFBM2D(u, v, 4*scale, 2, seed^0x1603) * 4 * math.Pi

	col := tint{0.17, 0.125, 0.08}.toward(tint{0.30, 0.23, 0.155}, crumbs)
	top, rough := 0.10*crumbs, 0.95
	const storeys = 6
	for k := range storeys {
		n := (20 + 2*k) * scale
		low := float64(k) / storeys
		near(u, v, n, 2, seed^(0x1610+uint64(k)), func(x, y float64, id uint64) {
			d := draws(id)
			for range 3 {
				bx, by := d.next(), d.next()
				turn := comb + d.between(-1.9, 1.9)
				long, wide, bend := d.between(1.0, 2.0), d.between(0.055, 0.095), d.between(-0.28, 0.28)
				hue, dry, lift := d.next(), d.next(), d.next()
				dx, dy := x-bx, y-by
				if dx*dx+dy*dy > long*long*1.3 {
					continue
				}
				sin, cos := math.Sincos(turn)
				s := dx*cos + dy*sin
				if s < 0 || s > long {
					continue
				}
				t := s / long
				across := (dy*cos - dx*sin - bend*s*s/long) / (wide * math.Min(1, 0.55+2*t) * math.Pow(1-t, 0.55))
				if across < -1 || across > 1 {
					continue
				}
				z := 0.18 + 0.42*low + 0.30*t*(1-0.35*t) + 0.10*lift
				if z <= top {
					continue
				}
				top = z
				c := tint{0.13, 0.235, 0.06}.toward(tint{0.36, 0.50, 0.155}, 0.25+0.45*t+0.30*hue)
				c = c.toward(tint{0.44, 0.50, 0.17}, 0.45*hue*patch)
				if dry > 0.93 {
					c = tint{0.42, 0.35, 0.18}.toward(tint{0.62, 0.55, 0.33}, t)
				}
				// Blades fold along the middle: one half catches the light and the rib is paler.
				c = c.times(0.94 + 0.12*across)
				c = c.toward(tint{0.55, 0.64, 0.32}, 0.35*mediatrimsheet.Smoothstep(0.24, 0.05, math.Abs(across)))
				// What lies below other blades is in their shade.
				col = c.times(0.30 + 0.78*mediatrimsheet.Smoothstep(0.15, 0.85, z))
				top += 0.03 * (1 - math.Abs(across))
				rough = 0.62 + 0.14*hue
			}
		})
	}
	// Clover grows in the thinner patches, three leaves on a stalk.
	near(u, v, 11*scale, 1, seed^0x1630, func(x, y float64, id uint64) {
		d := draws(id)
		if d.next() > 0.50-0.7*(patch-0.3) {
			return
		}
		cx, cy, turn, size, z := d.next(), d.next(), d.next()*2*math.Pi, d.between(0.12, 0.19), d.between(0.62, 0.80)
		for leaf := range 3 {
			a := turn + float64(leaf)*2*math.Pi/3
			sin, cos := math.Sincos(a)
			dx, dy := x-cx, y-cy
			s, t := (dx*cos+dy*sin)/size-1, (dy*cos-dx*sin)/size
			r := math.Hypot(s, t)
			// The leaf's outer edge is notched like a heart's.
			edge := 0.98 - 0.30*mediatrimsheet.Smoothstep(0.35, 0, math.Abs(t))*mediatrimsheet.Smoothstep(0.2, 0.9, s)
			if r > edge || z <= top {
				continue
			}
			top = z + 0.05*(1-r)
			c := tint{0.16, 0.29, 0.09}.toward(tint{0.27, 0.42, 0.15}, r)
			pale := mediatrimsheet.Smoothstep(0.13, 0.02, math.Abs(math.Hypot(s+0.35, t)-0.62))
			c = c.toward(tint{0.47, 0.60, 0.38}, 0.55*pale).toward(tint{0.42, 0.56, 0.30}, 0.4*mediatrimsheet.Smoothstep(0.06, 0.01, math.Abs(t)))
			col, rough = c.times(0.92+0.12*t), 0.66
		}
	})
	col = col.times(0.88 + 0.24*patch)
	return pbrSample{r: col[0], g: col[1], b: col[2], h: 0.10 + 0.55*top, ao: mediatexpack.Clamp01(0.34 + 0.85*top), rough: rough}
}

// lumps is a field of domes over a grid of n cells, each of its own height and frayed at its rim by ragged, from 0 between them to at most 1.
func lumps(u, v float64, n int, rise, ragged float64, seed uint64) float64 {
	edge, _, cx, cy := evalVoronoiCell2D(u, v, n, seed)
	return mediatrimsheet.HashFloat(uint64(cx), uint64(cy), seed^0x51) * mediatrimsheet.Smoothstep(0, rise, edge+ragged)
}

// evalPBRMud is trodden wet ground: kneaded lumps that dry pale on top, stones and straw pressed into them, and puddles in the hollows with a dark wet rim.
func evalPBRMud(u, v float64, scale int, seed uint64) pbrSample {
	size := float64(scale)
	wu := u + 0.05*(mediatrimsheet.EvalFBM2D(u, v, 6*scale, 5, seed^0xcc01)-0.5)/size
	wv := v + 0.05*(mediatrimsheet.EvalFBM2D(u, v, 6*scale, 5, seed^0xcc02)-0.5)/size
	broad := mediatrimsheet.EvalFBM2D(wu, wv, 3*scale, 4, seed^0xcc03)
	clods := mediatrimsheet.EvalFBM2D(wu, wv, 18*scale, 5, seed^0xcc05)
	fine := mediatrimsheet.EvalFBM2D(u, v, 60*scale, 4, seed^0xcc06)
	grit := mediatrimsheet.EvalFBM2D(u, v, 160*scale, 2, seed^0xcc07)
	bu, bv := u+0.02*(clods-0.5)/size, v+0.02*(mediatrimsheet.EvalFBM2D(u, v, 18*scale, 4, seed^0xcc08)-0.5)/size
	big := lumps(bu, bv, 13*scale, 0.28, 0.10*(fine-0.5), seed^0xcc09)
	small := lumps(bu, bv, 34*scale, 0.30, 0.15*(fine-0.5), seed^0xcc0a)
	crumb := lumps(bu, bv, 80*scale, 0.35, 0, seed^0xcc0b)
	h := 0.06 + 0.95*(broad-0.24) + 0.17*big + 0.13*small + 0.06*crumb + 0.20*(clods-0.5) + 0.10*(fine-0.5) + 0.03*(grit-0.5)

	const water = 0.27
	wet := mediatrimsheet.Smoothstep(water+0.17, water+0.01, h)
	top := mediatexpack.Clamp01(0.45*big + 0.40*small + 0.25*crumb + 0.5*(clods-0.4))
	dry := mediatrimsheet.Smoothstep(0.40, 0.62, h+0.10*(fine-0.5)) * (0.35 + 0.65*top)
	col := tint{0.20, 0.145, 0.095}.toward(tint{0.335, 0.25, 0.17}, mediatexpack.Clamp01(0.15+top+0.6*(fine-0.5)))
	col = col.toward(tint{0.51, 0.415, 0.305}, 0.80*dry).times(0.74 + 0.26*fine + 0.26*grit)
	col = col.toward(tint{0.105, 0.074, 0.048}, 0.80*wet)
	rough := mediatrimsheet.Lerp(mediatrimsheet.Lerp(0.60, 0.93, dry), 0.24+0.18*grit, wet)
	ao := 0.45 + 0.55*mediatexpack.Clamp01(0.25+0.9*top+0.4*(clods-0.5))

	// Stones lie pressed in at two sizes, with mud smeared up their sides.
	for k, n := range []int{9, 24} {
		n *= scale
		near(u, v, n, 1, seed^(0xcc10+uint64(k)), func(x, y float64, id uint64) {
			d := draws(id)
			if d.next() > 0.36 {
				return
			}
			dx, dy := x-d.between(0.2, 0.8), y-d.between(0.2, 0.8)
			sin, cos := math.Sincos(d.next() * math.Pi)
			a, b := d.between(0.12, 0.30), d.between(0.60, 0.95)
			s, t := (dx*cos+dy*sin)/a, (dy*cos-dx*sin)/(a*b)
			ang := math.Atan2(t, s)
			r := math.Sqrt(s*s+t*t) * (1 + 0.09*math.Sin(3*ang+6*d.next()) + 0.05*math.Sin(5*ang+6*d.next()))
			tone, sink := d.next(), d.between(0.14, 0.30)
			if k == 1 {
				sink *= 0.45
			}
			if r > 1.35 {
				return
			}
			ao *= mediatrimsheet.Lerp(0.5, 1, mediatrimsheet.Smoothstep(1, 1.35, r))
			if r > 1 {
				return
			}
			face := mediatrimsheet.EvalFBM2D(u+tone, v, 30*scale, 3, seed^0xcc20)
			z := math.Max(water, 0.95*(broad-0.24)+0.12) - 0.03 + sink*math.Sqrt(1-r*r) + 0.05*(face-0.5)
			if z < h {
				return
			}
			on := mediatrimsheet.Smoothstep(0, 0.02, z-h)
			c := tint{0.30, 0.27, 0.235}.toward(tint{0.50, 0.455, 0.39}, tone).times(0.70 + 0.6*face)
			c = c.toward(tint{0.24, 0.175, 0.115}, 0.8*mediatrimsheet.Smoothstep(0.30, 0.9, r+0.9*(clods-0.5)))
			h, col = mediatrimsheet.Lerp(h, z, on), col.toward(c, on)
			rough = mediatrimsheet.Lerp(rough, 0.60+0.2*tone, on)
			ao = mediatrimsheet.Lerp(ao, 0.75+0.25*(1-r), on)
		})
	}
	// Straw and rotten leaf stalks.
	near(u, v, 7*scale, 1, seed^0xcc30, func(x, y float64, id uint64) {
		d := draws(id)
		for range 2 {
			skip := d.next() > 0.55
			dx, dy := x-d.next(), y-d.next()
			sin, cos := math.Sincos(d.next() * 2 * math.Pi)
			long, bend, tone := d.between(0.2, 0.8), d.between(-0.5, 0.5), d.next()
			s := dx*cos + dy*sin
			t := math.Abs(dy*cos-dx*sin-bend*s*(long-s)) / 0.017
			if skip || s < 0 || s > long || t > 1 || h < water {
				continue
			}
			on := mediatrimsheet.Smoothstep(1, 0.7, t) * mediatrimsheet.Smoothstep(0.35, 0.5, h+0.4*(clods-0.5))
			col = col.toward(tint{0.50, 0.41, 0.26}.times(0.75+0.4*tone), on)
			h += 0.045 * on * math.Sqrt(1-t*t)
			ao = mediatrimsheet.Lerp(ao, 0.95, on)
		}
	})
	if h < water {
		// Still water: flat, dark where it is deep, muddy at its edge.
		deep := mediatrimsheet.Smoothstep(0, 0.10, water-h)
		col = tint{0.13, 0.095, 0.062}.toward(tint{0.075, 0.062, 0.045}, deep)
		return pbrSample{r: col[0], g: col[1], b: col[2], h: water, ao: 0.95, rough: 0.05 + 0.10*(1-deep)*grit}
	}
	return pbrSample{r: col[0], g: col[1], b: col[2], h: h, ao: ao, rough: rough}
}

// barkPlates finds the plate of an old trunk's bark at (u, v): the distance to its edge in plate widths, from a grid of pu by pv plates, and the plate's hash.
func barkPlates(u, v float64, pu, pv int, seed uint64) (edge float64, id uint64) {
	fx, fy := u*float64(pu), v*float64(pv)
	ix, iy := int(math.Floor(fx)), int(math.Floor(fy))
	// A plate is as much longer than wide as the grid's cells are.
	tall := float64(pu) / float64(pv)
	var pts [25][2]float64
	best, bd, k := 0, math.MaxFloat64, 0
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			h := draws(mediatrimsheet.HashUint64(uint64(mediatrimsheet.ModPos(ix+dx, pu)), uint64(mediatrimsheet.ModPos(iy+dy, pv)), seed))
			cell := uint64(h)
			x, y := float64(ix+dx)+h.between(0.1, 0.9)-fx, (float64(iy+dy)+h.between(0.1, 0.9)-fy)*tall
			pts[k] = [2]float64{x, y}
			// Distances shrink along the trunk, which stretches the plates that way.
			if d := x*x + 0.10*y*y; d < bd {
				best, bd, id = k, d, cell
			}
			k++
		}
	}
	a := pts[best]
	edge = math.MaxFloat64
	for i, b := range pts {
		if i == best {
			continue
		}
		dx, dy := b[0]-a[0], b[1]-a[1]
		num := (b[0]*b[0] + 0.10*b[1]*b[1] - bd) / 2
		edge = math.Min(edge, num/math.Max(1e-9, math.Hypot(dx, 0.10*dy)))
	}
	return math.Max(0, edge), id
}

// evalPBRBark is an old trunk: long plates of layered cork that rise in ragged steps from the fissures between them, split along and cracked across, with moss in the fissures and crusts of lichen.
func evalPBRBark(u, v float64, scale int, seed uint64) pbrSample {
	size := float64(scale)
	wu := u + (0.05*(mediatrimsheet.EvalFBMAniso(u, v, 5*scale, 4*scale, 4, seed^0x4401)-0.5)+0.03*(mediatrimsheet.EvalFBMAniso(u, v, 22*scale, 12*scale, 4, seed^0x4402)-0.5))/size
	wv := v + 0.10*(mediatrimsheet.EvalFBMAniso(u, v, 8*scale, 5*scale, 3, seed^0x4403)-0.5)/size
	edge, id := barkPlates(wu, wv, 12*scale, 3*scale, seed^0x4404)
	inner, part := barkPlates(wu+0.3, wv, 30*scale, 7*scale, seed^0x4405)
	d, sub := draws(id), draws(part)
	tone, warm, high, shade := d.next(), d.next(), d.next(), sub.next()

	layers := mediatrimsheet.EvalFBMAniso(wu, wv, 60*scale, 9*scale, 4, seed^0x4406)
	fibre := mediatrimsheet.EvalFBMAniso(wu, wv, 150*scale, 24*scale, 3, seed^0x4407)
	cross := mediatrimsheet.EvalRidgedAniso(wu, wv, 8*scale, 24*scale, 4, seed^0x4408)
	grain := mediatrimsheet.EvalFBM2D(u, v, 90*scale, 3, seed^0x4409)

	e := edge + 0.16*(layers-0.5) + 0.05*(fibre-0.5)
	rise := 0.45*mediatrimsheet.Smoothstep(-0.02, 0.10, e) + 0.30*mediatrimsheet.Smoothstep(0.10, 0.20, e) + 0.25*mediatrimsheet.Smoothstep(0.22, 0.40, e)
	split := 1 - mediatrimsheet.Smoothstep(0, 0.13, inner+0.10*(layers-0.5))
	crack := mediatrimsheet.Smoothstep(0.62, 0.88, cross) * mediatrimsheet.Smoothstep(0.1, 0.3, e)
	h := 0.10 + rise*(0.50+0.12*high+0.05*shade-0.13*split+0.22*(layers-0.5)+0.12*(fibre-0.5)) - 0.12*crack + 0.05*(grain-0.5)

	cork := tint{0.27, 0.215, 0.165}.toward(tint{0.50, 0.44, 0.37}, mediatexpack.Clamp01(0.15+0.40*tone+0.25*shade+1.1*(layers-0.45)))
	cork = cork.toward(tint{0.40, 0.265, 0.18}, 0.5*warm*(1-layers)).times(0.70 + 0.36*fibre + 0.24*grain)
	deep := tint{0.10, 0.07, 0.05}.toward(tint{0.24, 0.155, 0.10}, mediatexpack.Clamp01(0.5*layers+0.6*fibre))
	lit := mediatrimsheet.Smoothstep(0.10, 0.50, h)
	col := deep.toward(cork, lit).times(1 - 0.45*crack - 0.30*split*lit)
	ao, rough := 0.38+0.62*mediatrimsheet.Smoothstep(0.08, 0.55, h), 0.90+0.08*(1-grain)

	// Lichen grows in crusts on the crowns of the plates, paler at the rim.
	_, centre, cx, cy := evalVoronoiCell2D(wu, wv, 26*scale, seed^0x4410)
	if mediatrimsheet.HashFloat(uint64(cx), uint64(cy), seed^0x4411) > 0.86 {
		r := centre + 0.7*(mediatrimsheet.EvalFBM2D(u, v, 34*scale, 4, seed^0x4412)-0.5)
		on := mediatrimsheet.Smoothstep(0.36, 0.24, r) * mediatrimsheet.Smoothstep(0.38, 0.55, h+0.3*(fibre-0.5))
		crust := tint{0.42, 0.42, 0.33}.toward(tint{0.60, 0.60, 0.48}, mediatrimsheet.Smoothstep(0.10, 0.30, r)).times(0.72 + 0.5*grain)
		h, col = h+0.02*on, col.toward(crust, 0.75*on)
	}
	// Moss fills the fissures first and spreads over the plates where it is dampest.
	tuft := mediatrimsheet.EvalFBM2D(u, v, 48*scale, 5, seed^0x4421)
	m := mediatrimsheet.EvalFBM2D(u, v, 3*scale, 5, seed^0x4420) + 0.20*(0.42-h) + 0.22*(tuft-0.5)
	if on := mediatrimsheet.Smoothstep(0.555, 0.60, m); on > 0 {
		_, bud, _, _ := evalVoronoiCell2D(u+0.006*(tuft-0.5)/size, v, 120*scale, seed^0x4422)
		dust := mediatrimsheet.EvalFBM2D(u, v, 220*scale, 2, seed^0x4424)
		mh := math.Max(h, 0.32) + 0.10*mediatrimsheet.Smoothstep(0.555, 0.70, m) + 0.20*(tuft-0.5) + 0.07*(1-bud) + 0.08*(dust-0.5)
		c := tint{0.085, 0.115, 0.030}.toward(tint{0.36, 0.40, 0.12}, mediatexpack.Clamp01(0.9*(tuft-0.30)+0.55*(1-bud)-0.15+0.8*(dust-0.5)))
		c = c.toward(tint{0.42, 0.34, 0.14}, 0.45*mediatrimsheet.Smoothstep(0.55, 0.70, mediatrimsheet.EvalFBM2D(u, v, 9*scale, 3, seed^0x4423)))
		h, col = mediatrimsheet.Lerp(h, mh, on), col.toward(c, on)
		ao, rough = mediatrimsheet.Lerp(ao, 0.55+0.45*mediatexpack.Clamp01(1.3-bud), on), mediatrimsheet.Lerp(rough, 0.98, on)
	}
	return pbrSample{r: col[0], g: col[1], b: col[2], h: h, ao: ao, rough: rough}
}
