package mediatrimsheet

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// energyEffect draws the glowing effects shockwave and portal: energy noise in a disc, colored from deep over mid to core.
type energyEffect struct {
	effect          FlipbookEffect
	core, mid, deep rgb3
	seed            int64
}

// newEnergyEffect returns the renderer of shockwave or portal; tint colors it in place of the effect's own three colors when tinted is set. A seed of 0 is 1.
func newEnergyEffect(effect FlipbookEffect, tint rgb3, tinted bool, seed int64) energyEffect {
	e := energyEffect{effect: effect, seed: seed}
	if e.seed == 0 {
		e.seed = 1
	}
	switch {
	case tinted:
		e.core = lerpRGB3(tint, rgb3{1, 1, 1}, 0.68)
		e.mid = tint
		e.deep = rgb3{tint.r * 0.30, tint.g * 0.30, tint.b * 0.30}
	case effect == FlipbookShockwave:
		e.core, e.mid, e.deep = rgb3{0.92, 1.00, 1.00}, rgb3{0.20, 0.84, 1.00}, rgb3{0.08, 0.35, 0.85}
	case effect == FlipbookPortal:
		e.core, e.mid, e.deep = rgb3{0.96, 0.90, 1.00}, rgb3{0.65, 0.22, 1.00}, rgb3{0.22, 0.08, 0.58}
	}
	return e
}

// pixel returns the color, alpha and height of a frame at (u, v) of its cell and time t in 0..1. The cell's border is always transparent.
func (e energyEffect) pixel(u, v, t float64, loop bool) (r, g, b, a, h float64) {
	nx := u*2.0 - 1.0
	ny := v*2.0 - 1.0
	rad := math.Hypot(nx, ny)
	if rad >= 0.92 {
		return 0, 0, 0, 0, 0
	}
	var energy, alpha, split, span float64
	if e.effect == FlipbookPortal {
		energy = portalEnergy(nx, ny, rad, t, e.seed)
		alpha = mediatexpack.Clamp01(energy)
		split, span = 0.68, 0.42
	} else {
		energy = shockwaveEnergy(nx, ny, rad, t, e.seed)
		fadeIn := Smoothstep(0.0, 0.08, t)
		fadeOut := 0.12 + 0.88*Smoothstep(1.0, 0.66, t)
		if loop {
			// The wave is gone before the next one starts.
			fadeOut = Smoothstep(1.0, 0.66, t)
		}
		alpha = mediatexpack.Clamp01(energy * fadeIn * fadeOut)
		split, span = 0.62, 0.45
	}
	a = alpha * Smoothstep(0.92, 0.72, rad)
	if mediatexpack.QuantizeU8(a) == 0 {
		return 0, 0, 0, 0, 0
	}
	var c rgb3
	if energy > split {
		c = lerpRGB3(e.mid, e.core, mediatexpack.Clamp01((energy-split)/span))
	} else {
		c = lerpRGB3(e.deep, e.mid, energy/split)
	}
	return c.r, c.g, c.b, a, a
}

// shockwaveEnergy is an expanding ring with a fainter one behind it, rippled around its circumference.
func shockwaveEnergy(nx, ny, r, t float64, seed int64) float64 {
	theta := math.Atan2(ny, nx)
	angU := (theta/(2.0*math.Pi) + 0.5) * 10.0

	ripple := (periodicValueFBM2D(angU, t*3.0, 10, 16, 3, seed) - 0.5) * 0.08 * (0.35 + 0.65*t)
	ringR := 0.10 + 0.72*math.Pow(t, 0.70)
	ringW := 0.10*(1.0-0.35*t) + 0.04

	d1 := math.Abs(r - (ringR + ripple))
	ring1 := math.Exp(-(d1 * d1) / (2.0 * ringW * ringW * 0.24))

	d2 := math.Abs(r - (ringR*0.74 + ripple*0.7))
	ring2 := 0.42 * math.Exp(-(d2*d2)/(2.0*ringW*ringW*0.32))

	filaments := 0.72 + 0.42*periodicValueFBM2D(angU*2.0, r*4.0-t*2.0, 20, 16, 2, seed+409)
	return (ring1 + ring2) * filaments
}

// portalEnergy is a swirling vortex inside a ring. It repeats exactly after one unit of t.
func portalEnergy(nx, ny, r, t float64, seed int64) float64 {
	theta := math.Atan2(ny, nx)
	const periodA = 10
	const periodR = 6

	angU := (theta/(2.0*math.Pi) + 0.5) * float64(periodA)
	radV := r * float64(periodR)

	swirl := periodicValueFBM2D(angU-t*float64(periodA), radV+t*float64(periodR), periodA, periodR, 3, seed)
	fine := periodicValueFBM2D(angU*2.0+t*float64(periodA*2), radV*2.0-t*float64(periodR*2), periodA*2, periodR*2, 2, seed+613)

	// A 5-arm logarithmic-style spiral that wraps in both theta and t.
	spiral := 0.5 + 0.5*math.Sin(5.0*theta+6.0*r-2.0*math.Pi*t+2.2*(swirl-0.5))

	pulse := 0.88 + 0.12*math.Sin(2.0*math.Pi*t)
	ringBand := math.Exp(-((r - 0.54) * (r - 0.54)) / (2.0 * 0.17 * 0.17))
	vortexFill := Smoothstep(0.84, 0.08, r) * (0.35 + 0.65*spiral)
	coreGlow := 0.45 * math.Exp(-(r*r)/(2.0*0.18*0.18)) * pulse

	return (0.65*ringBand*(0.65+0.55*spiral) + 0.50*vortexFill*swirl + coreGlow) * (0.78 + 0.36*fine)
}

// periodicValueFBM2D is value-noise FBM that repeats every px along x and py along y.
func periodicValueFBM2D(x, y float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	mul := 1
	for o := range octaves {
		f := float64(mul)
		sum += amp * periodicValueNoise2D(x*f, y*f, px*mul, py*mul, seed+int64(o)*104729)
		norm += amp
		amp *= 0.5
		mul *= 2
	}
	return sum / norm
}

func periodicValueNoise2D(x, y float64, px, py int, seed int64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := fade5(x - float64(ix))
	fy := fade5(y - float64(iy))

	x0 := ModPos(ix, px)
	x1 := ModPos(ix+1, px)
	y0 := ModPos(iy, py)
	y1 := ModPos(iy+1, py)

	a := Lerp(energyHash(x0, y0, seed), energyHash(x1, y0, seed), fx)
	b := Lerp(energyHash(x0, y1, seed), energyHash(x1, y1, seed), fx)
	return Lerp(a, b, fy)
}

func energyHash(x, y int, seed int64) float64 {
	h := uint64(0x243f6a8885a308d3) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func lerpRGB3(a, b rgb3, t float64) rgb3 {
	return rgb3{Lerp(a.r, b.r, t), Lerp(a.g, b.g, t), Lerp(a.b, b.b, t)}
}
