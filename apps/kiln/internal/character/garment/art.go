package garment

import (
	"image"
	"image/color"
	"math"
)

// stripeSpan is the distance from the collar's outer edge, in metres, its stripe texture's height spans; the stripes lie within it.
const stripeSpan = 0.04

// collarStripes are the sailor collar's two stripes, each from and to a distance from its outer edge in metres.
var collarStripes = [][2]float64{{0.0055, 0.009}, {0.0125, 0.016}}

// stripes is the collar's texture: its colour, with the stripes in white across it by distance from the edge, V = 0 at the edge, sharp at any size the collar is drawn.
func stripes(trim, white [3]float64) image.Image {
	const w, h = 4, 512
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		// Coverage of the stripes over the row, from 8 samples.
		cov := 0.0
		for s := range 8 {
			d := (float64(y) + (float64(s)+0.5)/8) / h * stripeSpan
			for _, st := range collarStripes {
				if d >= st[0] && d < st[1] {
					cov++
				}
			}
		}
		c := mix(trim, white, cov/8)
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// soleBand is a boot foot's texture across U, round the foot: white, with the sole's trim colour in a band about U = 0.75, the ring's underside.
func soleBand(boot, trim [3]float64) image.Image {
	const w, h = 512, 4
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		cov := 0.0
		for s := range 8 {
			u := (float64(x) + (float64(s)+0.5)/8) / w
			if math.Abs(u-0.75) < 0.15 {
				cov++
			}
		}
		c := mix(boot, trim, cov/8)
		for y := range h {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

// waveAspect is the wave motif's tile width in band heights: about the skirt's girth over waveRepeats, over the band's height.
const waveAspect = 3.4

// waveBand is the wave tier's texture, one tile of the motif across: the tier's colour, and over its lowest part (V from about 0.55 to 1, the hem at 1) a white hem line, a breaking wave that curls into a spiral and spray dots, all drawn as strokes in band heights so they keep their shape on the skirt.
func waveBand(base, white [3]float64) image.Image {
	const w, h = 1024, 256
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	A := waveAspect
	// The motif's strokes, a polyline each, in (x, b): x across the tile in band heights, b up from the hem in band heights.
	var strokes [][][2]float64
	crest := [2]float64{0.62 * A, 0.86}
	var rise [][2]float64
	for i := 0; i <= 40; i++ {
		x := crest[0] * float64(i) / 40
		rise = append(rise, [2]float64{x, 0.3 + (crest[1]-0.3)*math.Pow(x/crest[0], 2.4)})
	}
	// The curl: from the crest round a shrinking spiral toward the rise.
	c := [2]float64{0.5 * A, 0.6}
	r0 := math.Hypot(crest[0]-c[0], crest[1]-c[1])
	a0 := math.Atan2(crest[1]-c[1], crest[0]-c[0])
	for i := 1; i <= 60; i++ {
		t := float64(i) / 60
		a := a0 + t*1.3*2*math.Pi
		r := r0 * (1 - 0.8*t)
		rise = append(rise, [2]float64{c[0] + r*math.Cos(a)*1.25, c[1] + r*math.Sin(a)})
	}
	strokes = append(strokes, rise)
	var fall [][2]float64
	for i := 0; i <= 30; i++ {
		t := float64(i) / 30
		fall = append(fall, [2]float64{crest[0] + (A-crest[0])*t, 0.3 + (crest[1]-0.3)*math.Pow(1-t, 1.6)})
	}
	strokes = append(strokes, fall)
	// An echo under the rise.
	var echo [][2]float64
	for i := 0; i <= 30; i++ {
		x := 0.15*A + (0.5*A)*float64(i)/30
		echo = append(echo, [2]float64{x, 0.24 + 0.32*math.Pow((x-0.15*A)/(0.5*A), 2.2)})
	}
	strokes = append(strokes, echo)
	dots := [][3]float64{{0.16 * A, 0.78, 0.035}, {0.86 * A, 0.62, 0.03}, {0.93 * A, 0.86, 0.025}, {0.24 * A, 0.95, 0.025}}
	const half = 0.035
	// sd is the signed distance from (x, b) to the motif's white, negative inside.
	sd := func(x, b float64) float64 {
		d := math.Abs(b-0.09) - 0.04
		for _, dt := range dots {
			d = math.Min(d, math.Hypot(x-dt[0], b-dt[1])-dt[2])
		}
		for _, s := range strokes {
			for i := 0; i+1 < len(s); i++ {
				// Wrapped across the tile's edges, so the motif joins its neighbours.
				for _, off := range []float64{0, -A, A} {
					xx := x + off
					p, q := s[i], s[i+1]
					if xx < math.Min(p[0], q[0])-d-half || xx > math.Max(p[0], q[0])+d+half {
						continue
					}
					d = math.Min(d, dist2(xx, b, p, q)-half)
				}
			}
		}
		return d
	}
	// A pixel's size in band heights, for the strokes' antialiased edges.
	px := 2.2 / h
	for y := range h {
		for x := range w {
			v := (float64(y) + 0.5) / h
			// V runs 1 at the hem to 1 - 1/2.2 at the band's top.
			b := (1 - v) * 2.2
			cov := 0.0
			if b <= 1.1 {
				cov = clamp(0.5-sd((float64(x)+0.5)/w*A, b)/px, 0, 1)
			}
			img.SetNRGBA(x, y, mix(base, white, cov))
		}
	}
	return img
}

// dist2 is the distance from (x, y) to the segment a, b.
func dist2(x, y float64, a, b [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	l := dx*dx + dy*dy
	t := 0.0
	if l > 0 {
		t = clamp(((x-a[0])*dx+(y-a[1])*dy)/l, 0, 1)
	}
	return math.Hypot(x-(a[0]+t*dx), y-(a[1]+t*dy))
}

// mix blends sRGB colours a and b by t, as an opaque pixel.
func mix(a, b [3]float64, t float64) color.NRGBA {
	c := func(k int) uint8 { return uint8(math.Round(clamp(lerp(a[k], b[k], t), 0, 1) * 255)) }
	return color.NRGBA{c(0), c(1), c(2), 255}
}

// sheerBand is the sheer overskirt's tile, a repeat round the skirt across and its top to its hem down: the sheer's colour with a fine wave line along the hem and a few sparkles above it.
func sheerBand(base, white [3]float64) image.Image {
	const w, h = 512, 256
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	// The sparkles: fixed points in (x, v), from a small linear congruential sequence.
	var dots [][2]float64
	seed := uint32(7)
	next := func() float64 { seed = seed*1664525 + 1013904223; return float64(seed>>8) / (1 << 24) }
	for range 14 {
		dots = append(dots, [2]float64{next() * w, (0.35 + 0.4*next()) * h})
	}
	for y := range h {
		v := (float64(y) + 0.5) / h
		for x := range w {
			// The wave line's distance in pixels, by its slope-corrected vertical gap.
			k := 2 * math.Pi * 2 / w
			lineV := 0.86 + 0.035*math.Sin(k*float64(x))
			dy := (v - lineV) * h
			slope := 0.035 * h * k * math.Cos(k*float64(x))
			d := math.Abs(dy) / math.Sqrt(1+slope*slope)
			cov := clamp(1.6-d, 0, 1) * 0.85
			for _, p := range dots {
				dx, dd := float64(x)-p[0], float64(y)-p[1]
				// A four-pointed glint: bright at its centre, with thin arms.
				r := math.Hypot(dx, dd)
				arm := math.Min(math.Abs(dx), math.Abs(dd))
				cov = math.Max(cov, clamp(2.2-r, 0, 1)+clamp(1-arm, 0, 1)*clamp(1-r/7, 0, 1)*0.7)
			}
			img.SetNRGBA(x, y, mix(base, white, clamp(cov, 0, 1)))
		}
	}
	return img
}
