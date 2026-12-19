package faceart

import (
	"image"
	"math"
)

// EyeArt redraws an eye of a concept at any resolution, for laying over a texture painted from the same concept: a concept gives an anime eye only a few dozen pixels, so a texture or close-up denser than that blurs its lash line, iris and highlights. It reads, at each of the eye's pixels, how much of it is lash line, iris and highlight, from the colours Detect measured there, and draws every edge where that share crosses a half, anti-aliased over the texel it is read for, so each edge is a smooth curve however far it is enlarged. Each side of an edge takes its region's own colours, spread from the pixels wholly inside it, and everything with no clear edge, the iris's gradient and streaks, the pupil, the lid's crease and shadow, is the concept as painted. So the art is the concept's own eye, line for line, only sharp: its lashes' spikes, flick and taper, its highlights and lower lash line are where and as the concept draws them.
type EyeArt struct {
	// Win is the window of concept pixels the art covers, x0, y0, x1, y1; it fades out over its outermost artFeather pixels.
	Win    [4]float64
	x0, y0 int
	w, h   int
	px     []RGB
	// lash, iris and glint are each pixel's share of lash line, iris and highlight; the cores how near the pixel a pure one lies within where Detect found them, which gates how sharply their edges are drawn.
	lash, iris, glint             []float64
	lashCore, irisCore, glintCore []float64
	// light, irisFill, lashFill and glintFill are each region's colours, spread over the window from its pure pixels.
	light, irisFill, lashFill, glintFill []RGB
}

// The art's proportions, in concept pixels unless said otherwise: how far past the fissure, lash line and wing the window reaches, in eye widths; how far it fades out at its edge; within and past the measured iris, in its radii, and past the fissure, in pixels, its rim is drawn, and past the fissure and lash line, in eye widths, the lash line's, so its spikes are and a lock of blue hair or a shadow beside the eye is not; how blue a white may be, and how wide an iris, in eye widths; the share above which a pixel is pure lash or iris, and below which pure skin or white; and the core shares between which an edge goes from as painted to fully sharp, so a faint mark such as the lid's crease, with no pure pixel near, stays as painted.
const (
	eyeArtMargin = 0.25
	artFeather   = 2.0
	artIrisGrow  = 1.1
	artIrisPad   = 1.5
	artSpike     = 0.12
	artIrisRim   = 0.92
	artWhiteBlue = 0.03
	artIrisMax   = 0.42
	artPure      = 0.85
	artClear     = 0.12
	artCoreLo    = 0.6
	artCoreHi    = 0.9
	// artEdgeLo and artEdgeHi are the rates, in share per pixel, between which a change in a share goes from shading to an edge.
	artEdgeLo = 0.15
	artEdgeHi = 0.3
	// artUnderLash is the least share of a pixel neither lash line nor highlight that its iris share is read from.
	artUnderLash = 0.2
)

// EyeArts reads both eyes of f from img, the image f was detected in; an eye Detect misread is nil.
func EyeArts(img image.Image, f *Face) [2]*EyeArt {
	r := newRaster(img)
	var out [2]*EyeArt
	for k := range out {
		if e := &f.Eyes[k]; artPlausible(e) {
			out[k] = newEyeArt(r, f, e)
		}
	}
	return out
}

// artPlausible reports whether Detect read e as an eye the art can redraw: an iris no wider than artIrisMax of the eye, centred between its corners, and a white no bluer than twice artWhiteBlue, which is the iris's own colour read as the white.
func artPlausible(e *Eye) bool {
	w := e.Width()
	x0, x1 := min(e.Inner.X, e.Outer.X), max(e.Inner.X, e.Outer.X)
	return w > 0 && e.Iris.RX <= artIrisMax*w && e.Iris.C.X > x0 && e.Iris.C.X < x1 && e.White[2]-e.White[0] <= 2*artWhiteBlue
}

func newEyeArt(r *raster, f *Face, e *Eye) *EyeArt {
	w := e.Width()
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	grow := func(p Pt) {
		x0, y0, x1, y1 = min(x0, p.X), min(y0, p.Y), max(x1, p.X), max(y1, p.Y)
	}
	for i, p := range e.Upper {
		grow(p)
		grow(Pt{p.X, p.Y - e.Lash[i]})
	}
	for _, p := range e.Lower {
		grow(p)
	}
	grow(e.Wing)
	m := eyeArtMargin * w
	a := &EyeArt{Win: [4]float64{math.Floor(x0 - m), math.Floor(y0 - m), math.Ceil(x1 + m), math.Ceil(y1 + m)}}
	// The grid holds two pixels past the window on every side, for the bicubic reads at its edge.
	a.x0, a.y0 = int(a.Win[0])-2, int(a.Win[1])-2
	a.w, a.h = int(a.Win[2]-a.Win[0])+4, int(a.Win[3]-a.Win[1])+4
	n := a.w * a.h
	a.px = make([]RGB, n)
	a.lash, a.iris = make([]float64, n), make([]float64, n)

	fissure := make([]V2, 0, 2*len(e.Upper))
	for _, q := range e.Upper {
		fissure = append(fissure, V2{q.X, q.Y})
	}
	for i := len(e.Lower) - 2; i > 0; i-- {
		fissure = append(fissure, V2{e.Lower[i].X, e.Lower[i].Y})
	}
	band := make([]V2, 0, 2*len(e.Upper))
	for _, q := range e.Upper {
		band = append(band, V2{q.X, q.Y})
	}
	for i := len(e.Upper) - 1; i >= 0; i-- {
		band = append(band, V2{e.Upper[i].X, e.Upper[i].Y - e.Lash[i]})
	}
	ir := e.Iris
	// Blue against the white sets the iris share, dark against the white and skin the lash line's, of what is not iris. A white read bluer than artWhiteBlue is the iris's paler part.
	blue := func(c RGB) float64 { return c[2] - c[0] }
	// The iris's own blue runs from its top's to its bottom's, often far paler, so each pixel is weighed against the blue at its height.
	b0 := min(blue(e.White), artWhiteBlue)
	bTop, bBot := blue(e.IrisTop), blue(e.IrisBottom)
	// Edges are drawn only where Detect found the iris and the lash line, so a lock of hair or a shadow beside the eye stays as painted: about the iris within the fissure, and about the fissure and the lash line out to their spikes.
	irisZone, lashZone, glintZone, irisIn := make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)
	a.glint = make([]float64, n)
	l0 := (luma(e.White) + luma(f.Skin)) / 2
	l1 := luma(e.LashColor)
	for j := range a.h {
		for i := range a.w {
			o := j*a.w + i
			c := r.at(a.x0+i, a.y0+j)
			a.px[o] = c
			q := V2{float64(a.x0+i) + 0.5, float64(a.y0+j) + 0.5}
			dx, dy := (q[0]-ir.C.X)/ir.RX, (q[1]-ir.C.Y)/ir.RY
			b1 := bTop + (bBot-bTop)*clamp01((dy+0.5)/1.2)
			if b1 > b0 {
				a.iris[o] = clamp01((blue(c) - b0) / (b1 - b0))
			}
			inF := inPoly(fissure, q)
			outF := 0.0
			if !inF {
				outF = polyDist(fissure, q)
			}
			// The iris's edge is drawn about its rim only: within, its paler parts are as painted, however near white.
			rr := math.Hypot(dx, dy)
			fz := 1 - smoothstep(artIrisPad, 2*artIrisPad, outF)
			irisIn[o] = 1 - smoothstep(artIrisRim-0.15, artIrisRim, rr)
			irisZone[o] = smoothstep(artIrisRim-0.15, artIrisRim, rr) * (1 - smoothstep(artIrisGrow, artIrisGrow+0.15, rr)) * fz
			// A highlight's edge is drawn only about the highlights Detect found: within the iris, the paler parts of its gradient can be as light.
			for _, h := range e.Highlights {
				r := max(1.5*h.RX, 1)
				glintZone[o] = max(glintZone[o], (1-smoothstep(r+1, r+2, math.Hypot(q[0]-h.C.X, q[1]-h.C.Y)))*fz)
			}
			outB := 0.0
			if !inPoly(band, q) {
				outB = polyDist(band, q)
			}
			lashZone[o] = 1 - smoothstep(artSpike*w, 2*artSpike*w, min(outF, outB))
			if l0 > l1 {
				a.lash[o] = clamp01((l0-luma(c))/(l0-l1)) * (1 - a.iris[o])
			}
			// About a highlight, what is neither iris nor lash line is the highlight.
			a.glint[o] = clamp01(1-a.iris[o]-a.lash[o]) * glintZone[o]
		}
	}
	// The iris runs on under the lash line and the highlights, so its share is of what is neither; where the pixel is all lash line or highlight it says nothing, and their edges are drawn over it.
	for o := range a.iris {
		a.iris[o] = clamp01(a.iris[o] / max(1-a.lash[o]-a.glint[o], artUnderLash))
		// A highlight within the rim lies on the iris, so about its edge what is not highlight is iris, however pale its read.
		a.iris[o] = max(a.iris[o], glintZone[o]*irisIn[o])
	}
	a.lashCore, a.irisCore, a.glintCore = a.core(a.lash), a.core(a.iris), a.core(a.glint)
	for o := range n {
		a.lashCore[o] *= lashZone[o]
		a.irisCore[o] *= irisZone[o]
	}
	a.light = a.spread(func(o int) bool { return a.lash[o] < artClear && a.iris[o] < artClear }, e.White)
	a.irisFill = a.spread(func(o int) bool { return a.iris[o] > artPure && a.glint[o] < artClear }, mixRGBs(e.IrisTop, e.IrisBottom, 0.5))
	a.glintFill = a.spread(func(o int) bool { return a.glint[o] > artPure }, RGB{1, 1, 1})
	a.lashFill = a.spread(func(o int) bool { return a.lash[o] > artPure }, e.LashColor)
	return a
}

func clamp01(v float64) float64 { return min(max(v, 0), 1) }

func smoothstep(a, b, x float64) float64 {
	t := clamp01((x - a) / (b - a))
	return t * t * (3 - 2*t)
}

// core is, at each pixel, the largest share of s within a pixel of it.
func (a *EyeArt) core(s []float64) []float64 {
	out := make([]float64, len(s))
	for j := range a.h {
		for i := range a.w {
			v := 0.0
			for dj := -1; dj <= 1; dj++ {
				for di := -1; di <= 1; di++ {
					if ii, jj := i+di, j+dj; ii >= 0 && jj >= 0 && ii < a.w && jj < a.h {
						v = max(v, s[jj*a.w+ii])
					}
				}
			}
			out[j*a.w+i] = v
		}
	}
	return out
}

// spread is the colours of the pixels seed picks, and at every other pixel the mean of its nearest seeds', spread out ring by ring; fallback everywhere when seed picks none.
func (a *EyeArt) spread(seed func(o int) bool, fallback RGB) []RGB {
	f := make([]RGB, len(a.px))
	set := make([]bool, len(a.px))
	seeded := false
	for o := range f {
		if seed(o) {
			f[o], set[o], seeded = a.px[o], true, true
		}
	}
	if !seeded {
		for o := range f {
			f[o] = fallback
		}
		return f
	}
	for {
		var fill []int
		var cols []RGB
		for o := range f {
			if set[o] {
				continue
			}
			i, j := o%a.w, o/a.w
			var s RGB
			k := 0.0
			for dj := -1; dj <= 1; dj++ {
				for di := -1; di <= 1; di++ {
					ii, jj := i+di, j+dj
					if ii < 0 || jj < 0 || ii >= a.w || jj >= a.h || !set[jj*a.w+ii] {
						continue
					}
					for ch := range 3 {
						s[ch] += f[jj*a.w+ii][ch]
					}
					k++
				}
			}
			if k > 0 {
				fill = append(fill, o)
				cols = append(cols, RGB{s[0] / k, s[1] / k, s[2] / k})
			}
		}
		if len(fill) == 0 {
			return f
		}
		for k, o := range fill {
			f[o], set[o] = cols[k], true
		}
	}
}

// Sample is the art's colour and coverage at concept point (x, y), drawn for a texel foot concept pixels across, which its edges are anti-aliased over. Coverage is 0 outside the window and falls to it over the window's edge.
func (a *EyeArt) Sample(x, y, foot float64) (RGB, float64) {
	if x <= a.Win[0] || x >= a.Win[2] || y <= a.Win[1] || y >= a.Win[3] {
		return RGB{}, 0
	}
	edge := min(x-a.Win[0], a.Win[2]-x, y-a.Win[1], a.Win[3]-y)
	cover := smoothstep(0, artFeather, edge)
	// The edges sharpen only inside the fade, so where the window cuts across hair or a brow its strands meet the texture's unbroken.
	inner := smoothstep(artFeather, 3*artFeather, edge)
	foot = max(foot, 1e-3)
	c := a.bicubicRGB(a.px, x, y)
	light, irisC, lashC, glintC := a.bilinearRGB(a.light, x, y), a.bilinearRGB(a.irisFill, x, y), a.bilinearRGB(a.lashFill, x, y), a.bilinearRGB(a.glintFill, x, y)
	// Each share's edge, drawn sharp as far as a pure pixel lies near.
	sharp := func(s, core []float64) (float64, float64) {
		v := a.bicubic(s, x, y)
		k := inner * smoothstep(artCoreLo, artCoreHi, a.bilinear(core, x, y))
		if k <= 0 {
			return v, v
		}
		const h = 0.25
		gx := (a.bicubic(s, x+h, y) - a.bicubic(s, x-h, y)) / (2 * h)
		gy := (a.bicubic(s, x, y+h) - a.bicubic(s, x, y-h)) / (2 * h)
		// Only a share that changes as fast as an edge between pure pixels does is an edge; shading that crosses a half slowly, a shadow beside the lashes or under a lock of hair, stays as painted.
		k *= smoothstep(artEdgeLo, artEdgeHi, math.Hypot(gx, gy))
		if k <= 0 {
			return v, v
		}
		g := math.Hypot(gx, gy) * foot
		cov := v
		if g > 1e-9 {
			cov = clamp01(0.5 + (v-0.5)/g)
		} else {
			cov = math.Round(v)
		}
		// Where the share changes slower than over the texel, the edge is already as sharp as the texel shows it.
		if g >= 1 {
			cov = v
		}
		return v, v + k*(cov-v)
	}
	iv, ic := sharp(a.iris, a.irisCore)
	lv, lc := sharp(a.lash, a.lashCore)
	hv, hc := sharp(a.glint, a.glintCore)
	// The painted colour, with each blend across an edge traded for the regions' own colours in the drawn shares.
	model := func(i, l, h float64, ch int) float64 {
		return l*lashC[ch] + (1-l)*(h*glintC[ch]+(1-h)*(i*irisC[ch]+(1-i)*light[ch]))
	}
	var out RGB
	for ch := range 3 {
		out[ch] = clamp01(c[ch] + model(ic, lc, hc, ch) - model(iv, lv, hv, ch))
	}
	return out, cover
}

// at clamps grid indices.
func (a *EyeArt) at(i, j int) int { return min(max(j, 0), a.h-1)*a.w + min(max(i, 0), a.w-1) }

func (a *EyeArt) bilinear(s []float64, x, y float64) float64 {
	gx, gy := x-float64(a.x0)-0.5, y-float64(a.y0)-0.5
	i0, j0 := int(math.Floor(gx)), int(math.Floor(gy))
	ax, ay := gx-float64(i0), gy-float64(j0)
	return (s[a.at(i0, j0)]*(1-ax)+s[a.at(i0+1, j0)]*ax)*(1-ay) + (s[a.at(i0, j0+1)]*(1-ax)+s[a.at(i0+1, j0+1)]*ax)*ay
}

func (a *EyeArt) bilinearRGB(s []RGB, x, y float64) RGB {
	gx, gy := x-float64(a.x0)-0.5, y-float64(a.y0)-0.5
	i0, j0 := int(math.Floor(gx)), int(math.Floor(gy))
	ax, ay := gx-float64(i0), gy-float64(j0)
	var out RGB
	for ch := range 3 {
		out[ch] = (s[a.at(i0, j0)][ch]*(1-ax)+s[a.at(i0+1, j0)][ch]*ax)*(1-ay) + (s[a.at(i0, j0+1)][ch]*(1-ax)+s[a.at(i0+1, j0+1)][ch]*ax)*ay
	}
	return out
}

// catmullRom is the Catmull-Rom weights of the four taps about fraction t.
func catmullRom(t float64) [4]float64 {
	t2, t3 := t*t, t*t*t
	return [4]float64{(-t3 + 2*t2 - t) / 2, (3*t3 - 5*t2 + 2) / 2, (-3*t3 + 4*t2 + t) / 2, (t3 - t2) / 2}
}

// bicubic is s's Catmull-Rom interpolation at (x, y), clamped to its four nearest pixels' range so it never rings.
func (a *EyeArt) bicubic(s []float64, x, y float64) float64 {
	gx, gy := x-float64(a.x0)-0.5, y-float64(a.y0)-0.5
	i0, j0 := int(math.Floor(gx)), int(math.Floor(gy))
	wx, wy := catmullRom(gx-float64(i0)), catmullRom(gy-float64(j0))
	v := 0.0
	lo, hi := math.Inf(1), math.Inf(-1)
	for j := range 4 {
		for i := range 4 {
			p := s[a.at(i0+i-1, j0+j-1)]
			v += wx[i] * wy[j] * p
			if i == 1 || i == 2 {
				if j == 1 || j == 2 {
					lo, hi = min(lo, p), max(hi, p)
				}
			}
		}
	}
	return min(max(v, lo), hi)
}

func (a *EyeArt) bicubicRGB(s []RGB, x, y float64) RGB {
	gx, gy := x-float64(a.x0)-0.5, y-float64(a.y0)-0.5
	i0, j0 := int(math.Floor(gx)), int(math.Floor(gy))
	wx, wy := catmullRom(gx-float64(i0)), catmullRom(gy-float64(j0))
	var v RGB
	lo, hi := RGB{math.Inf(1), math.Inf(1), math.Inf(1)}, RGB{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for j := range 4 {
		for i := range 4 {
			p := s[a.at(i0+i-1, j0+j-1)]
			for ch := range 3 {
				v[ch] += wx[i] * wy[j] * p[ch]
				if (i == 1 || i == 2) && (j == 1 || j == 2) {
					lo[ch], hi[ch] = min(lo[ch], p[ch]), max(hi[ch], p[ch])
				}
			}
		}
	}
	for ch := range 3 {
		v[ch] = min(max(v[ch], lo[ch]), hi[ch])
	}
	return v
}
