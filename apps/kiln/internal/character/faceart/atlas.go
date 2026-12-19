package faceart

import (
	"fmt"
	"image"
	"image/draw"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo/core"
)

// cellKind is what a cell of the atlas holds.
type cellKind int

const (
	cellWhite cellKind = iota
	cellIris
	cellLashes
	cellBrow
	cellMouthInside
	cellMouthLine
	cellCavity
)

// Cell is a rectangle of the atlas: the window Win of its source space, concept pixels for the eyes and brows and the mouth's own coordinates for the mouth, drawn at K atlas texels per source unit, at At.
type Cell struct {
	Name string
	Kind cellKind
	Eye  int
	Win  [4]float64
	K    float64
	At   image.Point
	Size image.Point
}

// The atlas's texel densities: texels per concept pixel for the eyes and brows. A concept pixel is about a millimetre on a character's face, which a 1200-pixel close-up shows at five or six pixels.
const (
	eyeTexels  = 12
	browTexels = 10
	// AtlasSize is the face parts atlas's side.
	AtlasSize = 2048
	cellPad   = 4
	// atlasSS is the supersampling the atlas is drawn with: softraster's fills cover whole pixels, so their edges are smoothed by drawing at this many times the resolution and averaging down.
	atlasSS = 4
)

// layout packs the cells into the atlas in shelves, tallest first, and sets every part's UVs.
func (k *Kit) layout() {
	order := make([]int, len(k.Cells))
	for i := range order {
		order[i] = i
		c := &k.Cells[i]
		c.Size = image.Pt(int(math.Ceil((c.Win[2]-c.Win[0])*c.K)), int(math.Ceil((c.Win[3]-c.Win[1])*c.K)))
	}
	slices.SortStableFunc(order, func(a, b int) int { return k.Cells[b].Size.Y - k.Cells[a].Size.Y })
	x, y, shelf := cellPad, cellPad, 0
	for _, i := range order {
		c := &k.Cells[i]
		if x+c.Size.X+cellPad > AtlasSize {
			x, y, shelf = cellPad, y+shelf+2*cellPad, 0
		}
		c.At = image.Pt(x, y)
		x += c.Size.X + 2*cellPad
		shelf = max(shelf, c.Size.Y)
	}
	for pi := range k.Parts {
		p := &k.Parts[pi]
		if p.cell < 0 {
			continue
		}
		c := k.Cells[p.cell]
		p.UV = make([]V2, len(p.src))
		for v, s := range p.src {
			p.UV[v] = V2{(float64(c.At.X) + (s[0]-c.Win[0])*c.K) / AtlasSize, (float64(c.At.Y) + (s[1]-c.Win[1])*c.K) / AtlasSize}
		}
	}
}

// Fits reports whether every cell lies inside the atlas.
func (k *Kit) Fits() error {
	for _, c := range k.Cells {
		if c.At.X+c.Size.X > AtlasSize || c.At.Y+c.Size.Y > AtlasSize {
			return fmt.Errorf("faceart: the %s cell does not fit the %d-texel atlas", c.Name, AtlasSize)
		}
	}
	return nil
}

func rgba(c RGB, a float64) core.Color {
	u := func(x float64) uint32 { return uint32(math.Round(255 * min(max(x, 0), 1))) }
	return core.RGBA(u(c[0])<<16|u(c[1])<<8|u(c[2]), float32(a))
}

// pen draws polygons into a cell, taking points in its source space.
type pen struct {
	d    core.Drawing
	c    Cell
	k    float64 // drawing pixels per source unit, the cell's density times the supersampling
	x, y float64
}

func newPen(c Cell) *pen { return &pen{c: c, k: c.K * atlasSS, x: c.Win[0], y: c.Win[1]} }

func (p *pen) pt(q Pt) (float32, float32) {
	// The cell's pad lies before its window.
	return float32((q.X-p.x)*p.k + cellPad*atlasSS), float32((q.Y-p.y)*p.k + cellPad*atlasSS)
}

// poly fills the polygon through ps in colour c.
func (p *pen) poly(ps []Pt, c core.Color) {
	if len(ps) < 3 {
		return
	}
	p.d.BeginPath()
	x, y := p.pt(ps[0])
	p.d.MoveTo(x, y)
	for _, q := range ps[1:] {
		x, y := p.pt(q)
		p.d.LineTo(x, y)
	}
	p.d.ClosePath()
	p.d.SetFillColor(c)
	p.d.Fill()
}

// ellipse is the polygon of an ellipse at n points.
func ellipse(e Ellipse, n int) []Pt {
	out := make([]Pt, n)
	for i := range n {
		a := 2 * math.Pi * float64(i) / float64(n)
		out[i] = Pt{e.C.X + e.RX*math.Cos(a), e.C.Y + e.RY*math.Sin(a)}
	}
	return out
}

// ellipseBand is the part of ellipse e between heights y0 and y1, as a polygon.
func ellipseBand(e Ellipse, y0, y1 float64) []Pt {
	y0, y1 = max(y0, e.C.Y-e.RY), min(y1, e.C.Y+e.RY)
	if y1 <= y0 {
		return nil
	}
	const steps = 6
	half := func(y float64) float64 {
		t := (y - e.C.Y) / e.RY
		return e.RX * math.Sqrt(max(1-t*t, 0))
	}
	var left, right []Pt
	for i := 0; i <= steps; i++ {
		y := lerp(y0, y1, float64(i)/steps)
		h := half(y)
		left = append(left, Pt{e.C.X - h, y})
		right = append(right, Pt{e.C.X + h, y})
	}
	slices.Reverse(right)
	return append(left, right...)
}

func mixRGBs(a, b RGB, t float64) RGB {
	return RGB{lerp(a[0], b[0], t), lerp(a[1], b[1], t), lerp(a[2], b[2], t)}
}

// saturate pushes c's channels away from their mean by f, clamped to [0, 1].
func saturate(c RGB, f float64) RGB {
	m := (c[0] + c[1] + c[2]) / 3
	var out RGB
	for i := range 3 {
		out[i] = min(max(m+(c[i]-m)*f, 0), 1)
	}
	return out
}

// Atlas draws every cell of the kit into the face parts atlas.
func (k *Kit) Atlas() *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, AtlasSize, AtlasSize))
	for _, c := range k.Cells {
		p := newPen(c)
		bg := core.Transparent
		switch c.Kind {
		case cellWhite:
			k.drawWhite(p, &k.Face.Eyes[c.Eye])
			bg = rgba(k.Face.Eyes[c.Eye].White, 1)
		case cellIris:
			k.drawIris(p, &k.Face.Eyes[c.Eye])
		case cellLashes:
			k.drawLashes(p, &k.Face.Eyes[c.Eye])
		case cellBrow:
			k.drawBrow(p, &k.Face.Brows[c.Eye], k.Face.Eyes[c.Eye].Width())
		case cellMouthInside:
			k.drawMouthInside(p)
		case cellMouthLine:
			k.drawMouthLine(p)
		case cellCavity:
			bg = rgba(cavityColor, 1)
		}
		// Each cell is drawn with its pad, the edge texels repeated by drawing past the window, so filtering at its border reads its own colours.
		w, h := c.Size.X+2*cellPad, c.Size.Y+2*cellPad
		img := rendercore.RasterDrawing(&p.d, w, h, atlasSS, bg)
		draw.Draw(out, image.Rect(c.At.X-cellPad, c.At.Y-cellPad, c.At.X+c.Size.X+cellPad, c.At.Y+c.Size.Y+cellPad), img, image.Point{}, draw.Src)
	}
	return out
}

// The mouth's colours, which a concept with its mouth closed does not show.
var (
	cavityColor = RGB{0.27, 0.09, 0.11}
	insideColor = RGB{0.46, 0.17, 0.19}
	tongueColor = RGB{0.88, 0.5, 0.52}
	teethColor  = RGB{0.98, 0.97, 0.96}
)

func (k *Kit) drawWhite(p *pen, e *Eye) {
	// The upper lid's shadow on the white, darkest under the lashes: bands under the fissure's top edge, each reaching up to the window's top.
	shade := RGB{0.62, 0.66, 0.8}
	h := 0.4 * (e.Center().Y - e.Upper[len(e.Upper)/2].Y)
	edge := slices.Clone(e.Upper)
	slices.SortFunc(edge, func(a, b Pt) int { return cmpF(a.X, b.X) })
	w := p.c.Win
	const n = 10
	for i := range n {
		off := h * float64(n-i) / n
		ps := []Pt{{w[0], w[1]}, {w[0], edge[0].Y + off}}
		for _, q := range edge {
			ps = append(ps, Pt{q.X, q.Y + off})
		}
		ps = append(ps, Pt{w[2], edge[len(edge)-1].Y + off}, Pt{w[2], w[1]})
		p.poly(ps, rgba(shade, 0.06))
	}
}

// irisSaturation is how much more saturated the iris is drawn than the concept's averages read.
const irisSaturation = 1.4

func (k *Kit) drawIris(p *pen, e *Eye) {
	ir := e.Iris
	// The colours the concept's iris was read as are its averages, duller than the paint they average: drawn back more saturated, the top deeper and the bottom brighter, as anime irises are.
	top := saturate(mixRGBs(e.IrisTop, RGB{}, 0.15), irisSaturation)
	bottom := saturate(e.IrisBottom, irisSaturation)
	// The gradient, top to bottom, as bands.
	const bands = 40
	for i := range bands {
		y0 := ir.C.Y - ir.RY + 2*ir.RY*float64(i)/bands
		y1 := ir.C.Y - ir.RY + 2*ir.RY*float64(i+1)/bands + 0.02
		t := (float64(i) + 0.5) / bands
		p.poly(ellipseBand(ir, y0, y1), rgba(mixRGBs(top, bottom, t*t), 1))
	}
	// Streaks out from the pupil, a little lighter and darker in turn, so the iris is not one smooth gradient.
	const streaks = 18
	for i := range streaks {
		a0 := 2 * math.Pi * (float64(i) + 0.15) / streaks
		a1 := 2 * math.Pi * (float64(i) + 0.75) / streaks
		r0, r1 := 0.33, 0.66
		c := mixRGBs(bottom, RGB{1, 1, 1}, 0.4)
		if i%2 == 1 {
			c = mixRGBs(top, RGB{}, 0.3)
		}
		at := func(a, r float64) Pt { return Pt{ir.C.X + ir.RX*r*math.Cos(a), ir.C.Y + ir.RY*r*math.Sin(a)} }
		p.poly([]Pt{at(a0, r0), at(a1, r0), at((a0+a1)/2+0.04, r1), at((a0+a1)/2-0.04, r1)}, rgba(c, 0.13))
	}
	// The bright crescent in the lower half, where light comes through the iris: along the iris's lower edge, inset, thickest at the bottom and tapering to points up its sides, in layers that brighten toward the edge.
	{
		glow := mixRGBs(bottom, RGB{1, 1, 1}, 0.4)
		const m = 40
		for _, l := range []struct{ th, a float64 }{{0.34, 0.3}, {0.24, 0.4}, {0.14, 0.5}} {
			var out, in []Pt
			for i := 0; i <= m; i++ {
				a := math.Pi * (0.04 + 0.92*float64(i)/m)
				x, y := ir.C.X-0.84*ir.RX*math.Cos(a), ir.C.Y+0.84*ir.RY*math.Sin(a)
				out = append(out, Pt{x, y})
				in = append(in, Pt{x, y - l.th*ir.RY*math.Pow(math.Sin(a), 2)})
			}
			slices.Reverse(in)
			p.poly(append(out, in...), rgba(glow, l.a))
		}
	}
	// The upper lid's shadow: a dark band across the iris's top, fading down.
	shadow := mixRGBs(top, RGB{}, 0.55)
	for i := range 6 {
		y1 := ir.C.Y - ir.RY + ir.RY*(0.25+0.08*float64(i))
		p.poly(ellipseBand(ir, ir.C.Y-ir.RY, y1), rgba(shadow, 0.16))
	}
	// The darker ring inside the rim, then the rim.
	ring := func(outer, inner Ellipse, c core.Color) {
		o, in := ellipse(outer, 96), ellipse(inner, 96)
		slices.Reverse(in)
		p.d.BeginPath()
		for i, q := range o {
			x, y := p.pt(q)
			if i == 0 {
				p.d.MoveTo(x, y)
			} else {
				p.d.LineTo(x, y)
			}
		}
		p.d.ClosePath()
		for i, q := range in {
			x, y := p.pt(q)
			if i == 0 {
				p.d.MoveTo(x, y)
			} else {
				p.d.LineTo(x, y)
			}
		}
		p.d.ClosePath()
		p.d.SetFillColor(c)
		p.d.Fill()
	}
	rim := max(0.09*ir.RX, 0.9)
	rc := mixRGBs(saturate(e.IrisRim, irisSaturation), RGB{}, 0.4)
	ring(ir, Ellipse{ir.C, ir.RX - 2.4*rim, ir.RY - 2.4*rim}, rgba(rc, 0.45))
	ring(ir, Ellipse{ir.C, ir.RX - rim, ir.RY - rim}, rgba(rc, 1))
	// The pupil, and its soft edge.
	pu := e.Pupil
	p.poly(ellipse(Ellipse{pu.C, pu.RX * 1.25, pu.RY * 1.25}, 64), rgba(e.PupilColor, 0.4))
	p.poly(ellipse(pu, 64), rgba(e.PupilColor, 1))
	for _, hl := range irisHighlights(e) {
		p.poly(ellipse(Ellipse{hl.C, hl.RX * 1.3, hl.RY * 1.3}, 48), rgba(RGB{1, 1, 1}, 0.35))
		p.poly(ellipse(hl, 48), rgba(RGB{1, 1, 1}, 1))
	}
}

// The highlights' sizes in the iris's half width: the primary's least radius, and the sparkles'.
const (
	primaryHighlight = 0.24
	sparkle          = 0.08
)

// irisHighlights is what an iris shows of the light: the concept's highlights inside the iris, the largest grown to a clear primary on the iris's upper side, and small sparkles where the concept shows fewer than two besides it.
func irisHighlights(e *Eye) []Ellipse {
	ir := e.Iris
	var hs []Ellipse
	for _, h := range e.Highlights {
		if dx, dy := (h.C.X-ir.C.X)/ir.RX, (h.C.Y-ir.C.Y)/ir.RY; dx*dx+dy*dy <= 0.8 {
			hs = append(hs, h)
		}
	}
	slices.SortStableFunc(hs, func(a, b Ellipse) int { return cmpF(b.RX*b.RY, a.RX*a.RY) })
	if len(hs) == 0 {
		hs = append(hs, Ellipse{Pt{ir.C.X + 0.3*ir.RX, ir.C.Y - 0.45*ir.RY}, 0, 0})
	}
	if hs[0].RX < primaryHighlight*ir.RX {
		hs[0].RX, hs[0].RY = primaryHighlight*ir.RX, primaryHighlight*ir.RX
	}
	if hs[0].C.Y > ir.C.Y-0.2*ir.RY {
		hs[0].C.Y = ir.C.Y - 0.45*ir.RY
	}
	// The sparkles: one low on the side away from the primary, one beside the primary.
	side := math.Copysign(1, hs[0].C.X-ir.C.X)
	extra := []Ellipse{
		{Pt{ir.C.X - side*0.38*ir.RX, ir.C.Y + 0.42*ir.RY}, sparkle * ir.RX, sparkle * ir.RX},
		{Pt{hs[0].C.X - side*0.45*ir.RX, hs[0].C.Y + 0.12*ir.RY}, 0.7 * sparkle * ir.RX, 0.7 * sparkle * ir.RX},
	}
	for len(hs) < 3 {
		hs = append(hs, extra[len(hs)-1])
	}
	return hs
}

// The drawn lash line's proportions, in the eye's widths: the line's thickness at its outer end, what it keeps of that at the inner end, the spikes' length, and the lower lash hint's thickness.
const (
	lashThick     = 0.1
	lashInnerKeep = 0.35
	lashSpike     = 0.1
	lowerHint     = 0.028
)

// lashProfile is the upper lash line's thickness at s of the way from the inner corner to the outer one: thin at the inner corner, swelling toward the outer.
func lashProfile(w, s float64) float64 {
	t := s * s * (3 - 2*s)
	return w * lashThick * (lashInnerKeep + (1-lashInnerKeep)*t)
}

func (k *Kit) drawLashes(p *pen, e *Eye) {
	// The upper lash line: a stroke whose lower edge overlaps the fissure's top a little, so the lid's edge never shows below it, tapering from the outer corner to a flick at the wing and thin toward the inner corner.
	w := e.Width()
	n := len(e.Upper)
	dir := outward(e)
	const overlap = 0.7
	var top, bot []Pt
	for i, q := range e.Upper {
		s := float64(i) / float64(n-1)
		top = append(top, Pt{q.X, q.Y - lashProfile(w, s)})
		bot = append(bot, Pt{q.X, q.Y + overlap})
	}
	wing := e.Wing
	if math.Hypot(wing.X-e.Outer.X, wing.Y-e.Outer.Y) < 0.05*w {
		wing = Pt{e.Outer.X + dir*0.12*w, e.Outer.Y - 0.08*w}
	}
	ps := append([]Pt{}, bot...)
	ps = append(ps, wing)
	for i := n - 1; i >= 0; i-- {
		ps = append(ps, top[i])
	}
	p.poly(smoothClosed(ps, 2), rgba(e.LashColor, 1))
	// A few short lashes off the line's outer third, leaning outward.
	for _, s := range []float64{0.6, 0.75, 0.9} {
		f := s * float64(n-1)
		i := min(int(f), n-2)
		a := f - float64(i)
		base := lerpPt(top[i], top[i+1], a)
		th := lashProfile(w, s)
		l := lashSpike * w * (0.7 + 0.6*s)
		ang := (25 + 40*s) * math.Pi / 180
		tip := Pt{base.X + dir*l*math.Sin(ang), base.Y - l*math.Cos(ang)}
		half := 0.45 * th
		p.poly([]Pt{{base.X - dir*half, base.Y + 0.6*th}, {base.X + dir*half, base.Y + 0.6*th}, tip}, rgba(e.LashColor, 1))
	}
	// The lower lash hint: a short thin line under the outer third, fading out at both ends.
	var lo, hi []Pt
	for i, q := range e.Lower {
		s := float64(i) / float64(len(e.Lower)-1)
		if s < 0.55 {
			continue
		}
		env := math.Sin(math.Pi * (s - 0.55) / 0.45)
		th := lowerHint * w * max(env, 0)
		lo = append(lo, Pt{q.X, q.Y - 0.2})
		hi = append(hi, Pt{q.X, q.Y + th})
	}
	if len(lo) > 1 {
		slices.Reverse(hi)
		p.poly(smoothClosed(append(lo, hi...), 2), rgba(e.LowerLashColor, 0.85))
	}
}

// smoothClosed rounds a closed polygon by Chaikin's corner cutting, n times.
func smoothClosed(ps []Pt, n int) []Pt {
	for range n {
		var out []Pt
		for i := range ps {
			a, b := ps[i], ps[(i+1)%len(ps)]
			out = append(out, lerpPt(a, b, 0.25), lerpPt(a, b, 0.75))
		}
		ps = out
	}
	return ps
}

// browThick is the most a brow is drawn thick, in its eye's widths: anime brows are thin strokes, thinner than a concept's soft-edged paint reads.
const browThick = 0.065

func (k *Kit) drawBrow(p *pen, b *Brow, eyeW float64) {
	line := basebodyLine(b.Line)
	var top, bot []Pt
	const n = 48
	for i := 0; i <= n; i++ {
		t := float64(i) / n
		q, nrm := line(t)
		// Blunt at the inner end, tapering to a point at the outer.
		env := math.Sqrt(min(t/0.12, 1)) * math.Pow(min((1-t)/0.45, 1), 0.7)
		th := min(sampleThick(b.Thick, t), browThick*eyeW) / 2 * max(env, 0.04)
		top = append(top, Pt{q.X + nrm.X*th, q.Y + nrm.Y*th})
		bot = append(bot, Pt{q.X - nrm.X*th, q.Y - nrm.Y*th})
	}
	slices.Reverse(bot)
	p.poly(smoothClosed(append(top, bot...), 1), rgba(b.Color, 1))
}

// sampleThick is a profile's value at t of the way along it.
func sampleThick(th []float64, t float64) float64 {
	if len(th) == 0 {
		return 0
	}
	f := t * float64(len(th)-1)
	i := min(int(f), len(th)-2)
	if i < 0 {
		return th[0]
	}
	return lerp(th[i], th[i+1], f-float64(i))
}

func (k *Kit) drawMouthInside(p *pen) {
	m := &k.Face.Mouth
	line := m.Color
	p.poly([]Pt{{-1, 0}, {1, 0}, {1, 1}, {-1, 1}}, rgba(line, 1))
	inner := func(t float64) float64 { return 0.95 * math.Pow(1-t, 0.08) }
	var ps []Pt
	const n = 24
	for i := 0; i <= n; i++ {
		c := -0.95 + 1.9*float64(i)/n
		ps = append(ps, Pt{c, 0})
	}
	for i := n; i >= 0; i-- {
		c := -0.95 + 1.9*float64(i)/n
		ps = append(ps, Pt{c * inner(0.9), 0.88})
	}
	p.poly(ps, rgba(insideColor, 1))
	// The tongue, at the bottom, under the inside's lower edge.
	var tg []Pt
	for _, q := range ellipse(Ellipse{Pt{0, 0.95}, 0.55, 0.42}, 64) {
		tg = append(tg, Pt{q.X, min(q.Y, 0.88)})
	}
	p.poly(tg, rgba(tongueColor, 1))
	// The upper teeth, a band under the upper edge.
	p.poly([]Pt{{-0.72, 0}, {0.72, 0}, {0.66, 0.13}, {-0.66, 0.13}}, rgba(teethColor, 1))
}

// mouthDarken is how far the drawn mouth line goes from the concept's line colour, an average of a thin line and the skin around it, toward the line's paint.
const mouthDarken = 0.4

func (k *Kit) drawMouthLine(p *pen) {
	m := &k.Face.Mouth
	c := rgba(mixRGBs(m.Color, RGB{0.5, 0.22, 0.22}, mouthDarken), 1)
	var top, bot []Pt
	const n = 64
	for i := 0; i <= n; i++ {
		x := -1.02 + 2.04*float64(i)/n
		t := 0.62 * math.Pow(max(1-math.Pow(math.Abs(x), 4), 0), 0.6)
		top = append(top, Pt{x, -t * lineV})
		bot = append(bot, Pt{x, t * lineV})
	}
	slices.Reverse(bot)
	p.poly(append(top, bot...), c)
	// The corners' tucks: short ticks curling up from each end.
	for _, s := range []float64{-1, 1} {
		p.poly([]Pt{{s * 0.93, 0.25 * lineV}, {s * 1.0, -0.1 * lineV}, {s * 1.05, -0.95 * lineV}, {s * 0.97, -0.3 * lineV}, {s * 0.9, -0.1 * lineV}}, c)
	}
}

// SkinTexture paints the head's skin: colour skin on the face and under the jaw, with the concept's blush on the face's front island, and colour hair above hairline, the world height where the hair starts on the forehead, and over the back, top and upper sides of the head, which show only through gaps in the hair.
func (k *Kit) SkinTexture(skin, hair RGB, hairline float64, size int) *image.RGBA {
	var d core.Drawing
	s := float64(size * atlasSS)
	h := k.Head
	f, fr := k.Face, k.Frame
	uv := func(q Pt) (float32, float32) {
		w := fr.World(q)
		t := h.FrontUV(w[0], w[1])
		return float32(t[0] * s), float32(t[1] * s)
	}
	poly := func(ps []Pt, c core.Color) {
		d.BeginPath()
		for i, q := range ps {
			x, y := uv(q)
			if i == 0 {
				d.MoveTo(x, y)
			} else {
				d.LineTo(x, y)
			}
		}
		d.ClosePath()
		d.SetFillColor(c)
		d.Fill()
	}
	rect := func(u0, v0, u1, v1 float64, c core.Color) {
		d.BeginPath()
		d.Rect(float32(u0*s), float32(v0*s), float32((u1-u0)*s), float32((v1-v0)*s))
		d.SetFillColor(c)
		d.Fill()
	}
	// The scalp: the back, the top and the sides' upper halves, fading into skin down the sides.
	rect(0.5, 0, 0.75, 0.25, rgba(hair, 1))
	rect(0.25, 0.5, 0.5, 0.75, rgba(hair, 1))
	for _, u0 := range []float64{0.75, 0} {
		v0 := 0.0
		if u0 == 0 {
			v0 = 0.5
		}
		const n = 8
		for i := range n {
			rect(u0, v0, u0+0.25, v0+0.125*(0.8+0.4*float64(i)/n), rgba(hair, 1.0/n*2))
		}
	}
	// Above the hairline on the front island, fading in over a centimetre.
	b := h.FrontBox
	for i := range 8 {
		y := hairline + 0.01*float64(i)/8
		v := 0.5 * (b[3] - y) / (b[3] - b[1])
		rect(0, 0, 0.5, max(v, 0), rgba(hair, 0.125))
	}
	// The blush: soft discs, stacked thin so they fade out.
	if f.BlushR > 0 {
		for _, c := range f.BlushAt {
			const n = 14
			for i := range n {
				r := f.BlushR * 1.5 * float64(n-i) / n
				poly(ellipse(Ellipse{c, r * 1.25, r * 0.8}, 64), rgba(f.Blush, 0.07))
			}
		}
	}
	// The nose: a small shade tick under its tip, soft-edged, toward the side the light falls away from.
	nose := f.Nose
	ew := (f.Eyes[0].Width() + f.Eyes[1].Width()) / 2
	shade := mixRGBs(skin, f.Mouth.Color, 0.6)
	shade = mixRGBs(shade, RGB{0.45, 0.25, 0.22}, 0.3)
	tick := Ellipse{Pt{nose.X - 0.02*ew, nose.Y + 0.02*ew}, 0.06 * ew, 0.035 * ew}
	for i := range 5 {
		sc := 1.6 - 0.15*float64(i)
		poly(ellipse(Ellipse{tick.C, tick.RX * sc, tick.RY * sc}, 32), rgba(shade, 0.08))
	}
	poly(ellipse(tick, 32), rgba(shade, 0.45))
	return rendercore.RasterDrawing(&d, size, size, atlasSS, rgba(skin, 1))
}
