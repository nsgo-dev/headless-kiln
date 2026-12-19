package mediacore

import (
	"image"
	"image/color"
	"math"
)

// WeatherTextureSize is the default pixel resolution of procedural weather alpha textures.
const WeatherTextureSize = 256

// weatherRNG is a deterministic SplitMix64 PRNG local to weather texture synthesis.
type weatherRNG struct {
	state uint64
}

func newWeatherRNG(seed int64) *weatherRNG {
	return &weatherRNG{state: uint64(seed) + 0x9e3779b97f4a7c15}
}

func (r *weatherRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *weatherRNG) nextUnit() float64 {
	return float64(r.NextUint64()>>11) / float64(1<<53)
}

func weatherClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func weatherSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := weatherClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func weatherHash2D(ix, iy int, seed uint64) float64 {
	h := uint64(ix)*0x9e3779b97f4a7c15 ^ uint64(iy)*0xbf58476d1ce4e5b9 ^ seed
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) / float64(1<<53)
}

// weatherTileNoise evaluates periodic 2D value noise on [0, period) so textures tile seamlessly.
func weatherTileNoise(u, v float64, period int, seed uint64) float64 {
	fx := u * float64(period)
	fy := v * float64(period)
	ix0 := int(math.Floor(fx))
	iy0 := int(math.Floor(fy))
	tx := fx - float64(ix0)
	ty := fy - float64(iy0)
	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	mod := func(a, m int) int {
		r := a % m
		if r < 0 {
			r += m
		}
		return r
	}
	x0, x1 := mod(ix0, period), mod(ix0+1, period)
	y0, y1 := mod(iy0, period), mod(iy0+1, period)

	n00 := weatherHash2D(x0, y0, seed)
	n10 := weatherHash2D(x1, y0, seed)
	n01 := weatherHash2D(x0, y1, seed)
	n11 := weatherHash2D(x1, y1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func weatherTileFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	period := basePeriod
	for o := 0; o < octaves; o++ {
		sum += amp * weatherTileNoise(u, v, period, seed+uint64(o)*0x517cc1b727220a95)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

// GenerateWeatherTextures synthesizes deterministic procedural RGBA base-color and emissive
// textures for any supported weather FX type ("rain-sheets", "snow-drift", "sandstorm-dust",
// "falling-leaves", "ash-embers", "lightning-bolt", "fog-cards", "god-rays").
// tintSRGB holds the primary tint in [0, 1] sRGB space.
func GenerateWeatherTextures(weatherType string, tintSRGB [3]float64, seed int64, size int) (baseImg, emissiveImg *image.NRGBA) {
	if size <= 0 {
		size = WeatherTextureSize
	}
	switch weatherType {
	case "rain-sheets":
		return genRainStreakTexture(tintSRGB, seed, size)
	case "snow-drift":
		return genSnowFlakeTexture(tintSRGB, seed, size)
	case "sandstorm-dust":
		return genSandstormDustTexture(tintSRGB, seed, size)
	case "falling-leaves":
		return genFallingLeafTexture(tintSRGB, seed, size)
	case "ash-embers":
		return genAshEmberTexture(tintSRGB, seed, size)
	case "lightning-bolt":
		return genLightningCoreTexture(tintSRGB, seed, size)
	case "fog-cards":
		return genFogCardTexture(tintSRGB, seed, size)
	case "god-rays":
		return genGodRayTexture(tintSRGB, seed, size)
	default:
		return genFogCardTexture(tintSRGB, seed, size)
	}
}

func genRainStreakTexture(tint [3]float64, seed int64, size int) (baseImg, emissiveImg *image.NRGBA) {
	baseImg = image.NewNRGBA(image.Rect(0, 0, size, size))
	emissiveImg = image.NewNRGBA(image.Rect(0, 0, size, size))

	type rainDrop struct {
		u      float64
		v      float64
		width  float64
		length float64
		bright float64
	}
	rng := newWeatherRNG(seed ^ 0x1010101)
	const count = 96
	drops := make([]rainDrop, count)
	for i := range drops {
		drops[i] = rainDrop{
			u:      rng.nextUnit(),
			v:      rng.nextUnit(),
			width:  0.0035 + 0.0055*rng.nextUnit(),
			length: 0.09 + 0.19*rng.nextUnit(),
			bright: 0.45 + 0.55*rng.nextUnit(),
		}
	}

	wrapDist := func(a, b float64) float64 {
		d := a - b
		if d > 0.5 {
			d -= 1.0
		} else if d < -0.5 {
			d += 1.0
		}
		return d
	}

	for y := 0; y < size; y++ {
		v := float64(y) / float64(size)
		for x := 0; x < size; x++ {
			u := float64(x) / float64(size)
			alpha := 0.0
			lum := 0.0
			for i := range drops {
				d := &drops[i]
				du := math.Abs(wrapDist(u, d.u))
				if du > d.width*2.2 {
					continue
				}
				dv := wrapDist(v, d.v)
				if dv < -d.length*0.5 || dv > d.length*0.5 {
					continue
				}
				// Tapered streak: brightest near bottom tip, fading toward top tail.
				t := (dv + d.length*0.5) / d.length // 0..1
				profileV := math.Sin(t*math.Pi) * (0.45 + 0.55*t)
				profileU := math.Exp(-(du * du) / (2.0 * d.width * d.width))
				contrib := profileU * profileV * d.bright
				if contrib > alpha {
					alpha = contrib
				}
				lum += contrib * 0.65
			}
			alpha = weatherClamp01(alpha)
			lum = weatherClamp01(0.55 + 0.45*lum)
			r := uint8(math.Round(weatherClamp01(tint[0]*lum) * 255.0))
			g := uint8(math.Round(weatherClamp01(tint[1]*lum) * 255.0))
			b := uint8(math.Round(weatherClamp01(tint[2]*lum) * 255.0))
			a := uint8(math.Round(alpha * 255.0))
			baseImg.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
			emissiveImg.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(weatherClamp01(tint[0]*lum*alpha) * 255.0)),
				G: uint8(math.Round(weatherClamp01(tint[1]*lum*alpha) * 255.0)),
				B: uint8(math.Round(weatherClamp01(tint[2]*lum*alpha) * 255.0)),
				A: 255,
			})
		}
	}
	return baseImg, emissiveImg
}

func genSnowFlakeTexture(tint [3]float64, seed int64, size int) (baseImg, emissiveImg *image.NRGBA) {
	baseImg = image.NewNRGBA(image.Rect(0, 0, size, size))
	emissiveImg = image.NewNRGBA(image.Rect(0, 0, size, size))
	rng := newWeatherRNG(seed ^ 0x2020202)
	rot := rng.nextUnit() * math.Pi / 3.0

	for y := 0; y < size; y++ {
		ny := (float64(y)+0.5)/float64(size)*2.0 - 1.0
		for x := 0; x < size; x++ {
			nx := (float64(x)+0.5)/float64(size)*2.0 - 1.0
			r := math.Hypot(nx, ny)
			if r >= 1.0 {
				baseImg.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 0})
				emissiveImg.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
				continue
			}
			// Soft bokeh disc + subtle 6-fold crystalline star modulation.
			angle := math.Atan2(ny, nx) + rot
			star := 0.5 + 0.5*math.Cos(6.0*angle)
			bokeh := math.Pow(1.0-weatherSmoothstep(0.08, 0.96, r), 1.65)
			crystal := math.Exp(-r*r*4.5) * (0.65 + 0.35*math.Pow(star, 2.0))
			alpha := weatherClamp01(0.72*bokeh + 0.48*crystal)
			lum := weatherClamp01(0.85 + 0.15*(1.0-r))

			baseImg.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(weatherClamp01(tint[0]*lum) * 255.0)),
				G: uint8(math.Round(weatherClamp01(tint[1]*lum) * 255.0)),
				B: uint8(math.Round(weatherClamp01(tint[2]*lum) * 255.0)),
				A: uint8(math.Round(alpha * 255.0)),
			})
			emissiveImg.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(weatherClamp01(tint[0]*lum*alpha*0.5) * 255.0)),
				G: uint8(math.Round(weatherClamp01(tint[1]*lum*alpha*0.5) * 255.0)),
				B: uint8(math.Round(weatherClamp01(tint[2]*lum*alpha*0.5) * 255.0)),
				A: 255,
			})
		}
	}
	return baseImg, emissiveImg
}

func genSandstormDustTexture(tint [3]float64, seed int64, size int) (baseImg, emissiveImg *image.NRGBA) {
	baseImg = image.NewNRGBA(image.Rect(0, 0, size, size))
	emissiveImg = image.NewNRGBA(image.Rect(0, 0, size, size))
	s := uint64(seed) ^ 0x3030303

	for y := 0; y < size; y++ {
		v := float64(y) / float64(size)
		edgeV := math.Sin(v * math.Pi)
		for x := 0; x < size; x++ {
			u := float64(x) / float64(size)
			// Horizontally stretched billowing dust fBm.
			n1 := weatherTileFBM(u, v*2.0, 4, 4, s)
			n2 := weatherTileFBM(u*2.0+0.3, v, 8, 3, s^0x9999)
			wisp := weatherSmoothstep(0.28, 0.82, 0.65*n1+0.35*n2)
			alpha := weatherClamp01(wisp * math.Pow(edgeV, 0.75) * 0.9)
			lum := weatherClamp01(0.72 + 0.28*n1)

			baseImg.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(weatherClamp01(tint[0]*lum) * 255.0)),
				G: uint8(math.Round(weatherClamp01(tint[1]*lum) * 255.0)),
				B: uint8(math.Round(weatherClamp01(tint[2]*lum) * 255.0)),
				A: uint8(math.Round(alpha * 255.0)),
			})
			emissiveImg.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
		}
	}
	return baseImg, emissiveImg
}

func genFallingLeafTexture(tint [3]float64, seed int64, size int) (baseImg, emissiveImg *image.NRGBA) {
	baseImg = image.NewNRGBA(image.Rect(0, 0, size, size))
	emissiveImg = image.NewNRGBA(image.Rect(0, 0, size, size))
	s := uint64(seed) ^ 0x4040404

	for y := 0; y < size; y++ {
		// v: -1 at base stem, +1 at pointed tip.
		ny := (float64(y)+0.5)/float64(size)*2.0 - 1.0
		for x := 0; x < size; x++ {
			nx := (float64(x)+0.5)/float64(size)*2.0 - 1.0
			// Pointed leaf silhouette: half-width tapers at both ends, widest around ny = -0.15.
			t := (ny + 0.85) / 1.7
			var alpha float64
			if t >= 0 && t <= 1 {
				halfW := 0.58 * math.Sin(t*math.Pi) * (0.85 + 0.15*math.Sin(t*math.Pi*2.0))
				// Subtle serrated margin.
				serrate := 0.025 * math.Sin(t*18.0*math.Pi)
				dist := math.Abs(nx) - (halfW + serrate)
				alpha = 1.0 - weatherSmoothstep(-0.04, 0.04, dist)
			}
			// Stem at base.
			if ny < -0.78 && ny > -0.96 && math.Abs(nx) < 0.035 {
				stemA := 1.0 - weatherSmoothstep(0.018, 0.035, math.Abs(nx))
				if stemA > alpha {
					alpha = stemA
				}
			}

			// Central midrib and diagonal lateral veins.
			midrib := 1.0 - weatherSmoothstep(0.015, 0.045, math.Abs(nx))
			lateral := 0.5 + 0.5*math.Sin((ny-math.Abs(nx)*1.3)*26.0)
			vein := weatherClamp01(0.6*midrib + 0.15*lateral)
			varNoise := weatherTileNoise(float64(x)/float64(size), float64(y)/float64(size), 6, s)
			shade := weatherClamp01(0.75 + 0.2*varNoise - 0.18*vein)

			baseImg.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(weatherClamp01(tint[0]*shade) * 255.0)),
				G: uint8(math.Round(weatherClamp01(tint[1]*shade) * 255.0)),
				B: uint8(math.Round(weatherClamp01(tint[2]*shade) * 255.0)),
				A: uint8(math.Round(weatherClamp01(alpha) * 255.0)),
			})
			emissiveImg.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
		}
	}
	return baseImg, emissiveImg
}

func genAshEmberTexture(tint [3]float64, seed int64, size int) (baseImg, emissiveImg *image.NRGBA) {
	baseImg = image.NewNRGBA(image.Rect(0, 0, size, size))
	emissiveImg = image.NewNRGBA(image.Rect(0, 0, size, size))
	s := uint64(seed) ^ 0x5050505

	for y := 0; y < size; y++ {
		ny := (float64(y)+0.5)/float64(size)*2.0 - 1.0
		for x := 0; x < size; x++ {
			nx := (float64(x)+0.5)/float64(size)*2.0 - 1.0
			// Slightly elongated irregular ember core + warm radial glow.
			n := weatherTileNoise(float64(x)/float64(size), float64(y)/float64(size), 6, s)
			r := math.Hypot(nx*1.15, ny*0.85) + (n-0.5)*0.18
			core := math.Exp(-r * r * 14.0)
			halo := math.Exp(-r*r*3.2) * (1.0 - weatherSmoothstep(0.65, 1.0, r))
			alpha := weatherClamp01(0.85*core + 0.55*halo)

			// White-hot center blending to orange-red ember tint.
			cr := weatherClamp01(tint[0] + core*(1.0-tint[0]))
			cg := weatherClamp01(tint[1] + core*(0.96-tint[1]))
			cb := weatherClamp01(tint[2] + core*(0.75-tint[2]))

			baseImg.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(cr * 255.0)),
				G: uint8(math.Round(cg * 255.0)),
				B: uint8(math.Round(cb * 255.0)),
				A: uint8(math.Round(alpha * 255.0)),
			})
			glow := weatherClamp01(core + 0.5*halo)
			emissiveImg.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(weatherClamp01(cr*glow) * 255.0)),
				G: uint8(math.Round(weatherClamp01(cg*glow) * 255.0)),
				B: uint8(math.Round(weatherClamp01(cb*glow) * 255.0)),
				A: 255,
			})
		}
	}
	return baseImg, emissiveImg
}

func genLightningCoreTexture(tint [3]float64, seed int64, size int) (baseImg, emissiveImg *image.NRGBA) {
	baseImg = image.NewNRGBA(image.Rect(0, 0, size, size))
	emissiveImg = image.NewNRGBA(image.Rect(0, 0, size, size))
	s := uint64(seed) ^ 0x6060606

	for y := 0; y < size; y++ {
		v := float64(y) / float64(size)
		jitter := (weatherTileNoise(0.5, v, 12, s) - 0.5) * 0.14
		for x := 0; x < size; x++ {
			u := float64(x) / float64(size)
			// Cross-bolt distance from centerline u=0.5.
			d := math.Abs((u - 0.5) + jitter)
			core := math.Exp(-(d * d) / (2.0 * 0.055 * 0.055))
			aura := math.Exp(-(d * d) / (2.0 * 0.22 * 0.22))
			alpha := weatherClamp01(0.95*core + 0.55*aura)

			cr := weatherClamp01(tint[0] + core*(1.0-tint[0]))
			cg := weatherClamp01(tint[1] + core*(1.0-tint[1]))
			cb := weatherClamp01(tint[2] + core*(1.0-tint[2]))

			baseImg.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(cr * 255.0)),
				G: uint8(math.Round(cg * 255.0)),
				B: uint8(math.Round(cb * 255.0)),
				A: uint8(math.Round(alpha * 255.0)),
			})
			em := weatherClamp01(core + 0.6*aura)
			emissiveImg.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(weatherClamp01(cr*em) * 255.0)),
				G: uint8(math.Round(weatherClamp01(cg*em) * 255.0)),
				B: uint8(math.Round(weatherClamp01(cb*em) * 255.0)),
				A: 255,
			})
		}
	}
	return baseImg, emissiveImg
}

func genFogCardTexture(tint [3]float64, seed int64, size int) (baseImg, emissiveImg *image.NRGBA) {
	baseImg = image.NewNRGBA(image.Rect(0, 0, size, size))
	emissiveImg = image.NewNRGBA(image.Rect(0, 0, size, size))
	s := uint64(seed) ^ 0x7070707

	for y := 0; y < size; y++ {
		ny := (float64(y)+0.5)/float64(size)*2.0 - 1.0
		v := float64(y) / float64(size)
		for x := 0; x < size; x++ {
			nx := (float64(x)+0.5)/float64(size)*2.0 - 1.0
			u := float64(x) / float64(size)
			r := math.Hypot(nx, ny)
			radial := 1.0 - weatherSmoothstep(0.15, 0.98, r)
			cloud := weatherTileFBM(u, v, 4, 4, s)
			alpha := weatherClamp01(radial * (0.45 + 0.55*cloud) * 0.85)
			lum := weatherClamp01(0.82 + 0.18*cloud)

			baseImg.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(weatherClamp01(tint[0]*lum) * 255.0)),
				G: uint8(math.Round(weatherClamp01(tint[1]*lum) * 255.0)),
				B: uint8(math.Round(weatherClamp01(tint[2]*lum) * 255.0)),
				A: uint8(math.Round(alpha * 255.0)),
			})
			emissiveImg.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
		}
	}
	return baseImg, emissiveImg
}

func genGodRayTexture(tint [3]float64, seed int64, size int) (baseImg, emissiveImg *image.NRGBA) {
	baseImg = image.NewNRGBA(image.Rect(0, 0, size, size))
	emissiveImg = image.NewNRGBA(image.Rect(0, 0, size, size))
	s := uint64(seed) ^ 0x8080808

	for y := 0; y < size; y++ {
		// v = 0 at source (top), v = 1 at ground (bottom).
		v := float64(y) / float64(size-1)
		// Smooth fade from source (0.8) down to ground (0.0).
		verticalFade := 0.8 * math.Pow(1.0-v, 1.35)
		for x := 0; x < size; x++ {
			u := float64(x) / float64(size-1)
			edgeU := math.Sin(u * math.Pi)
			// Soft volumetric shaft streaks along V.
			ray := 0.55 + 0.45*weatherTileFBM(u*2.5, v*0.5, 4, 3, s)
			alpha := weatherClamp01(verticalFade * math.Pow(edgeU, 0.9) * ray)
			lum := weatherClamp01(0.85 + 0.15*ray)

			baseImg.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(weatherClamp01(tint[0]*lum) * 255.0)),
				G: uint8(math.Round(weatherClamp01(tint[1]*lum) * 255.0)),
				B: uint8(math.Round(weatherClamp01(tint[2]*lum) * 255.0)),
				A: uint8(math.Round(alpha * 255.0)),
			})
			emissiveImg.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(weatherClamp01(tint[0]*lum*alpha) * 255.0)),
				G: uint8(math.Round(weatherClamp01(tint[1]*lum*alpha) * 255.0)),
				B: uint8(math.Round(weatherClamp01(tint[2]*lum*alpha) * 255.0)),
				A: 255,
			})
		}
	}
	return baseImg, emissiveImg
}
