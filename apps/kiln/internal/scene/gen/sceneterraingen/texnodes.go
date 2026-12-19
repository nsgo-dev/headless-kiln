package sceneterraingen

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// periodicVoronoiEx evaluates a seamlessly tileable 2D Voronoi field with the chosen distance metric and smooth_f1 smoothing,
// returning [f1, edge (f2-f1), cellHash, f2, smooth_f1, f2_minus_f1].
// When metric is metricEuclidean, f1, edge and cellHash match periodicVoronoiAniso bit-for-bit.
func periodicVoronoiEx(u, v float64, px, py int, seed uint64, metric int, smoothness float64) [6]float64 {
	px, py = max(px, 1), max(py, 1)
	fx := u * float64(px)
	fy := v * float64(py)
	cx := int(math.Floor(fx))
	cy := int(math.Floor(fy))

	d1 := 1e9
	d2 := 1e9
	smoothD := 8.0
	bestHash := 0.5
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx := cx + dx
			ny := cy + dy
			wx := sceneproctex.ModInt(nx, px)
			wy := sceneproctex.ModInt(ny, py)
			jx := sceneproctex.Hash2D(wx, wy, seed^0x13579bdf)
			jy := sceneproctex.Hash2D(wx, wy, seed^0x2468ace1)
			ptx := float64(nx) + 0.15 + 0.70*jx
			pty := float64(ny) + 0.15 + 0.70*jy
			ddx := ptx - fx
			ddy := pty - fy
			var dist float64
			switch metric {
			case sceneassembly.MetricManhattan:
				dist = math.Abs(ddx) + math.Abs(ddy)
			case sceneassembly.MetricChebychev:
				dist = max(math.Abs(ddx), math.Abs(ddy))
			default:
				dist = math.Sqrt(ddx*ddx + ddy*ddy)
			}
			if dist < d1 {
				d2 = d1
				d1 = dist
				bestHash = sceneproctex.Hash2D(wx, wy, seed^0xfeedface)
			} else if dist < d2 {
				d2 = dist
			}
			if smoothness > 0 {
				h := sceneproctex.Smoothstep(0.0, 1.0, 0.5+0.5*(smoothD-dist)/smoothness)
				correction := smoothness * h * (1.0 - h) / (1.0 + 3.0*smoothness)
				smoothD = sceneproctex.LerpF64(smoothD, dist, h) - correction
			}
		}
	}
	f1 := scenesculpt.ClampF64(d1, 0, 1)
	f2 := scenesculpt.ClampF64(d2, 0, 1)
	edge := scenesculpt.ClampF64(d2-d1, 0, 1)
	sf1 := f1
	if smoothness > 0 {
		sf1 = scenesculpt.ClampF64(smoothD, 0, 1)
	}
	return [6]float64{f1, edge, bestHash, f2, sf1, edge}
}

// periodicPerlinSigned evaluates seamlessly tileable 2D gradient Perlin noise in [-1, 1].
func periodicPerlinSigned(u, v float64, px, py int, seed uint64) float64 {
	px, py = max(px, 1), max(py, 1)
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	dx := fx - float64(x0)
	dy := fy - float64(y0)
	tx := sceneproctex.Fade5(dx)
	ty := sceneproctex.Fade5(dy)

	ix0 := sceneproctex.ModInt(x0, px)
	ix1 := sceneproctex.ModInt(x0+1, px)
	iy0 := sceneproctex.ModInt(y0, py)
	iy1 := sceneproctex.ModInt(y0+1, py)

	n00 := perlinGradDot(ix0, iy0, dx, dy, seed)
	n10 := perlinGradDot(ix1, iy0, dx-1, dy, seed)
	n01 := perlinGradDot(ix0, iy1, dx, dy-1, seed)
	n11 := perlinGradDot(ix1, iy1, dx-1, dy-1, seed)

	val := sceneproctex.LerpF64(sceneproctex.LerpF64(n00, n10, tx), sceneproctex.LerpF64(n01, n11, tx), ty)
	return scenesculpt.ClampF64(val*math.Sqrt2, -1, 1)
}

func perlinGradDot(ix, iy int, dx, dy float64, seed uint64) float64 {
	ang := sceneproctex.Hash2D(ix, iy, seed) * 2.0 * math.Pi
	return math.Cos(ang)*dx + math.Sin(ang)*dy
}

func octavePeriod(base int, lacunarity float64, octave int) int {
	if octave == 0 {
		return max(base, 1)
	}
	p := int(math.Round(float64(base) * math.Pow(lacunarity, float64(octave))))
	return max(p, 1)
}

// periodicFBMCustom evaluates tileable value fBm with configurable lacunarity and gain.
func periodicFBMCustom(u, v float64, px, py, octaves int, lacunarity, gain float64, seed uint64) float64 {
	var sum, norm float64
	amp := 1.0
	for i := 0; i < octaves; i++ {
		ox := octavePeriod(px, lacunarity, i)
		oy := octavePeriod(py, lacunarity, i)
		sum += amp * sceneproctex.PeriodicValueNoiseAniso(u, v, ox, oy, seed+uint64(i)*0x100000001b3)
		norm += amp
		amp *= gain
	}
	if norm == 0 {
		return 0.5
	}
	return scenesculpt.ClampF64(sum/norm, 0, 1)
}

// periodicPerlinFBM evaluates tileable gradient Perlin fBm with configurable lacunarity and gain, returning [0, 1].
func periodicPerlinFBM(u, v float64, px, py, octaves int, lacunarity, gain float64, seed uint64) float64 {
	var sum, norm float64
	amp := 1.0
	for i := 0; i < octaves; i++ {
		ox := octavePeriod(px, lacunarity, i)
		oy := octavePeriod(py, lacunarity, i)
		n := 0.5 + 0.5*periodicPerlinSigned(u, v, ox, oy, seed+uint64(i)*0x100000001b3)
		sum += amp * n
		norm += amp
		amp *= gain
	}
	if norm == 0 {
		return 0.5
	}
	return scenesculpt.ClampF64(sum/norm, 0, 1)
}

// periodicMusgrave evaluates tileable Musgrave multifractal noise in [0, 1].
func periodicMusgrave(u, v float64, px, py, octaves int, lacunarity, gain float64, seed uint64) float64 {
	val := 1.0
	amp := 1.0
	for i := 0; i < octaves; i++ {
		ox := octavePeriod(px, lacunarity, i)
		oy := octavePeriod(py, lacunarity, i)
		n := periodicPerlinSigned(u, v, ox, oy, seed+uint64(i)*0x100000001b3)
		val *= max(0.0, 1.0+amp*n)
		amp *= gain
	}
	return scenesculpt.ClampF64(val*0.5, 0, 1)
}

// periodicRidged evaluates tileable Musgrave ridged multifractal noise in [0, 1].
func periodicRidged(u, v float64, px, py, octaves int, lacunarity, gain float64, seed uint64) float64 {
	var sum, norm float64
	amp := 1.0
	weight := 1.0
	for i := 0; i < octaves; i++ {
		ox := octavePeriod(px, lacunarity, i)
		oy := octavePeriod(py, lacunarity, i)
		n := periodicPerlinSigned(u, v, ox, oy, seed+uint64(i)*0x100000001b3)
		sig := 1.0 - math.Abs(n)
		sig *= sig
		sig *= weight
		weight = scenesculpt.ClampF64(sig*2.0, 0, 1)
		sum += sig * amp
		norm += amp
		amp *= gain
	}
	if norm == 0 {
		return 0
	}
	return scenesculpt.ClampF64(sum/norm, 0, 1)
}

// periodicHeteroTerrain evaluates tileable Musgrave heterogeneous terrain noise in [0, 1].
func periodicHeteroTerrain(u, v float64, px, py, octaves int, lacunarity, gain float64, seed uint64) float64 {
	n0 := periodicPerlinSigned(u, v, px, py, seed)
	val := (n0 + 1.0) * 0.5
	norm := 1.0
	amp := gain
	for i := 1; i < octaves; i++ {
		ox := octavePeriod(px, lacunarity, i)
		oy := octavePeriod(py, lacunarity, i)
		n := periodicPerlinSigned(u, v, ox, oy, seed+uint64(i)*0x100000001b3)
		val += (n + 1.0) * 0.5 * amp * val
		norm += amp
		amp *= gain
	}
	return scenesculpt.ClampF64(val/norm, 0, 1)
}

// texWave evaluates a seamlessly tileable Blender-style Wave Texture, returning [bands, rings].
func texWave(l *sceneassembly.TexLayer, u, v float64, px, py int, seed uint64, warp float64) [6]float64 {
	dist := 0.0
	if l.Distortion != 0 {
		dpx := max(px/2, 1)
		dpy := max(py/2, 1)
		dist = l.Distortion * (sceneproctex.PeriodicFBMAniso(u, v, dpx, dpy, l.Detail, seed^0x3a5c7e91) - 0.5)
	}

	// Bands: integer wavevector projected from (px, py) by angle so the phase is strictly periodic on [0, 1)^2.
	ku := math.Round(float64(px) * math.Cos(l.Angle))
	kv := math.Round(float64(py) * math.Sin(l.Angle))
	if ku == 0 && kv == 0 {
		ku = float64(max(px, 1))
	}
	pBands := u*ku + v*kv + dist + warp

	// Rings: radial distance from tile center (0.5, 0.5) is symmetric across u=0/1 and v=0/1.
	du := (u - 0.5) * float64(px)
	dv := (v - 0.5) * float64(py)
	pRings := math.Hypot(du, dv) + dist + warp

	return [6]float64{waveProfile(l.Wave, pBands), waveProfile(l.Wave, pRings)}
}

func waveProfile(wave int, p float64) float64 {
	t := p - math.Floor(p)
	switch wave {
	case 1: // triangle
		return 1.0 - math.Abs(2.0*t-1.0)
	case 2: // saw
		return t
	default: // sine
		return 0.5 + 0.5*math.Sin(p*2.0*math.Pi)
	}
}

// texChecker evaluates a crisp seamlessly tileable checkerboard of 2*px by 2*py squares.
func texChecker(u, v float64, px, py int) float64 {
	nu := max(px, 1) * 2
	nv := max(py, 1) * 2
	ix := int(math.Floor(u * float64(nu)))
	iy := int(math.Floor(v * float64(nv)))
	return float64((ix + iy) & 1)
}

// texLinearGradient evaluates a linear gradient across [0, 1), optionally tiled by px and rotated by angle.
func texLinearGradient(u, v float64, px, py int, angle float64) float64 {
	if angle == 0 {
		fx := u * float64(max(px, 1))
		if px <= 1 {
			return scenesculpt.ClampF64(fx, 0, 1)
		}
		return fx - math.Floor(fx)
	}
	c, s := math.Cos(angle), math.Sin(angle)
	t := (u-0.5)*c + (v-0.5)*s + 0.5
	if px > 1 {
		ft := t * float64(px)
		return ft - math.Floor(ft)
	}
	return scenesculpt.ClampF64(t, 0, 1)
}

// texSphericalGradient evaluates Blender's quadratic spherical gradient (1 at cell center, 0 at boundary).
func texSphericalGradient(u, v float64, px, py int) float64 {
	fx := u*float64(max(px, 1)) - math.Floor(u*float64(max(px, 1)))
	fy := v*float64(max(py, 1)) - math.Floor(v*float64(max(py, 1)))
	d := math.Hypot(fx-0.5, fy-0.5) * 2.0
	r := max(1.0-d, 0.0)
	return r * r
}

// texDiagonalGradient evaluates Blender's diagonal gradient 0.5*(x + y) per cell.
func texDiagonalGradient(u, v float64, px, py int) float64 {
	fx := u*float64(max(px, 1)) - math.Floor(u*float64(max(px, 1)))
	fy := v*float64(max(py, 1)) - math.Floor(v*float64(max(py, 1)))
	return 0.5 * (fx + fy)
}

// rampColorEx evaluates a colour ramp with optional custom stop positions and interpolation mode.
// For evenly-spaced linear ramps it delegates to rampColor so existing presets remain bit-exact.
func rampColorEx(stops [][3]float64, pos []float64, interp int, f, cov float64) ([3]float64, float64) {
	if len(stops) == 1 || (len(pos) == 0 && interp == sceneassembly.RampLinear) {
		return rampColor(stops, f, cov)
	}
	n := len(stops)
	stopPos := func(k int) float64 {
		if len(pos) == n {
			return pos[k]
		}
		return float64(k) / float64(n-1)
	}
	pFirst, pLast := stopPos(0), stopPos(n-1)
	if f <= pFirst {
		return stops[0], cov
	}
	if f >= pLast {
		return stops[n-1], cov
	}
	i := 0
	for i < n-2 && f > stopPos(i+1) {
		i++
	}
	p0, p1 := stopPos(i), stopPos(i+1)
	t := 0.0
	if p1 > p0 {
		t = (f - p0) / (p1 - p0)
	}
	switch interp {
	case sceneassembly.RampConstant:
		return stops[i], cov
	case sceneassembly.RampEase:
		u := t * t * (3.0 - 2.0*t)
		return sceneproctex.LerpRGB(stops[i], stops[i+1], u), cov
	case sceneassembly.RampBSpline:
		c0 := stops[max(0, i-1)]
		c1 := stops[i]
		c2 := stops[i+1]
		c3 := stops[min(n-1, i+2)]
		t2 := t * t
		t3 := t2 * t
		w0 := (1.0 - 3.0*t + 3.0*t2 - t3) / 6.0
		w1 := (4.0 - 6.0*t2 + 3.0*t3) / 6.0
		w2 := (1.0 + 3.0*t + 3.0*t2 - 3.0*t3) / 6.0
		w3 := t3 / 6.0
		var out [3]float64
		for k := range 3 {
			out[k] = w0*c0[k] + w1*c1[k] + w2*c2[k] + w3*c3[k]
		}
		return out, cov
	default:
		return sceneproctex.LerpRGB(stops[i], stops[i+1], t), cov
	}
}

// evalMapRange maps f from [fromMin, fromMax] to [toMin, toMax] with optional clamping and interpolation.
func evalMapRange(f float64, r [4]float64, clamp bool, interp, steps int) float64 {
	fromMin, fromMax, toMin, toMax := r[0], r[1], r[2], r[3]
	if fromMax == fromMin {
		return toMin
	}
	t := (f - fromMin) / (fromMax - fromMin)
	if clamp {
		t = scenesculpt.ClampF64(t, 0, 1)
	}
	switch interp {
	case sceneassembly.MapInterpStepped:
		n := steps
		if n < 2 {
			n = 4
		}
		tc := scenesculpt.ClampF64(t, 0, 1)
		t = float64(min(int(math.Floor(tc*float64(n))), n-1)) / float64(n-1)
	case sceneassembly.MapInterpSmoothstep:
		tc := scenesculpt.ClampF64(t, 0, 1)
		t = tc * tc * (3.0 - 2.0*tc)
	case sceneassembly.MapInterpSmootherstep:
		tc := scenesculpt.ClampF64(t, 0, 1)
		t = sceneproctex.Fade5(tc)
	}
	out := toMin + t*(toMax-toMin)
	if clamp {
		lo, hi := min(toMin, toMax), max(toMin, toMax)
		out = scenesculpt.ClampF64(out, lo, hi)
	}
	return out
}

// evalMathOp applies a Blender-style unary or binary scalar math operation.
func evalMathOp(op int, a, b float64) float64 {
	switch op {
	case sceneassembly.MathAbs:
		return math.Abs(a)
	case sceneassembly.MathSin:
		return math.Sin(a)
	case sceneassembly.MathCos:
		return math.Cos(a)
	case sceneassembly.MathFract:
		return a - math.Floor(a)
	case sceneassembly.MathSnap:
		if b == 0 {
			return 0
		}
		return math.Floor(a/b) * b
	case sceneassembly.MathMin:
		return min(a, b)
	case sceneassembly.MathMax:
		return max(a, b)
	case sceneassembly.MathPingPong:
		if b == 0 {
			return 0
		}
		s := math.Abs(b)
		t := a / (2.0 * s)
		f := (t - math.Floor(t)) * 2.0 * s
		return s - math.Abs(f-s)
	}
	return a
}

// applyHSV shifts hue (in [0, 1] wrapping) and scales saturation and value of an RGB colour.
func applyHSV(c [3]float64, hsv [3]float64) [3]float64 {
	h, s, v := texRGBToHSV(c)
	h = h + hsv[0]
	h = h - math.Floor(h)
	s = scenesculpt.ClampF64(s*hsv[1], 0, 1)
	v = max(v*hsv[2], 0)
	return sceneproctex.ClampRGB(texHSVToRGB(h, s, v))
}

func texRGBToHSV(c [3]float64) (h, s, v float64) {
	r, g, b := c[0], c[1], c[2]
	hi := max(r, max(g, b))
	lo := min(r, min(g, b))
	v = hi
	d := hi - lo
	if hi > 0 {
		s = d / hi
	}
	if d == 0 {
		return 0, s, v
	}
	switch hi {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6.0
		}
	case g:
		h = (b-r)/d + 2.0
	default:
		h = (r-g)/d + 4.0
	}
	h /= 6.0
	return h, s, v
}

func texHSVToRGB(h, s, v float64) [3]float64 {
	if s == 0 {
		return [3]float64{v, v, v}
	}
	hf := (h - math.Floor(h)) * 6.0
	i := int(math.Floor(hf))
	f := hf - float64(i)
	p := v * (1.0 - s)
	q := v * (1.0 - s*f)
	t := v * (1.0 - s*(1.0-f))
	switch i % 6 {
	case 0:
		return [3]float64{v, t, p}
	case 1:
		return [3]float64{q, v, p}
	case 2:
		return [3]float64{p, v, t}
	case 3:
		return [3]float64{p, q, v}
	case 4:
		return [3]float64{t, p, v}
	default:
		return [3]float64{v, p, q}
	}
}

// applyBrightnessContrast applies Blender's Bright/Contrast transform: out = (1 + contrast)*c + brightness - 0.5*contrast.
func applyBrightnessContrast(c [3]float64, bc [2]float64) [3]float64 {
	a := 1.0 + bc[1]
	b := bc[0] - 0.5*bc[1]
	return sceneproctex.ClampRGB([3]float64{a*c[0] + b, a*c[1] + b, a*c[2] + b})
}
