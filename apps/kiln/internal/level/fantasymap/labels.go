package fantasymap

import (
	"image"
	"math"
	"slices"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/gofont/gosmallcaps"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

const (
	fontRegular = iota
	fontBold
	fontSmallCaps
	fontItalic
	fontCount
)

var (
	fontsOnce sync.Once
	fonts     [fontCount]*opentype.Font
)

// The Go fonts ship inside golang.org/x/image, so labels need no font file.
func loadFonts() {
	fontsOnce.Do(func() {
		for i, ttf := range [][]byte{goregular.TTF, gobold.TTF, gosmallcaps.TTF, goitalic.TTF} {
			// Parsing the embedded Go fonts cannot fail.
			fonts[i], _ = opentype.Parse(ttf)
		}
	})
}

type rect struct{ x0, y0, x1, y1 float64 }

func (a rect) overlaps(b rect) bool { return a.x0 < b.x1 && b.x0 < a.x1 && a.y0 < b.y1 && b.y0 < a.y1 }

// text is a rendered string: its coverage mask and where its box's top-left corner goes.
type text struct {
	mask      *image.Alpha
	x, y      int
	col       rgb
	alpha     float64
	halo      *image.Alpha
	haloCol   rgb
	haloAlpha float64
}

// labelSet places labels apart from each other, from settlement icons and from the decorations.
type labelSet struct {
	d         *drawer
	obstacles []rect
	placed    []Label
	texts     []text
	seas      []Sea
	faces     map[[2]int]font.Face
}

func newLabelSet(d *drawer) *labelSet {
	loadFonts()
	return &labelSet{d: d, faces: map[[2]int]font.Face{}}
}

func (l *labelSet) face(f int, px float64) font.Face {
	k := [2]int{f, int(math.Round(px * 4))}
	if fc, ok := l.faces[k]; ok {
		return fc
	}
	// NewFace never fails for a parsed font in golang.org/x/image v0.49.0.
	fc, _ := opentype.NewFace(fonts[f], &opentype.FaceOptions{Size: float64(k[1]) / 4, DPI: 72, Hinting: font.HintingNone})
	l.faces[k] = fc
	return fc
}

// render draws s in face with spacing extra pixels between letters into a mask padded by pad, returning it.
func render(fc font.Face, s string, spacing float64, pad int) *image.Alpha {
	met := fc.Metrics()
	asc, desc := met.Ascent.Ceil(), met.Descent.Ceil()
	width := measure(fc, s, spacing)
	img := image.NewAlpha(image.Rect(0, 0, int(math.Ceil(width))+2*pad+2, asc+desc+2*pad))
	dr := &font.Drawer{Dst: img, Src: image.Opaque, Face: fc, Dot: fixed.Point26_6{X: fixed.I(pad + 1), Y: fixed.I(pad + asc)}}
	if spacing == 0 {
		dr.DrawString(s)
		return img
	}
	for _, r := range s {
		dr.DrawString(string(r))
		dr.Dot.X += fixed.Int26_6(math.Round(spacing * 64))
	}
	return img
}

func measure(fc font.Face, s string, spacing float64) float64 {
	if spacing == 0 {
		return float64(font.MeasureString(fc, s)) / 64
	}
	w := 0.0
	n := 0
	for _, r := range s {
		w += float64(font.MeasureString(fc, string(r))) / 64
		n++
	}
	return w + spacing*float64(max(n-1, 0))
}

// dilate grows mask by radius r pixels, for a halo.
func dilate(mask *image.Alpha, r float64) *image.Alpha {
	b := mask.Bounds()
	out := image.NewAlpha(b)
	ri := int(math.Ceil(r))
	for y := range b.Dy() {
		for x := range b.Dx() {
			best := uint8(0)
			for dy := -ri; dy <= ri; dy++ {
				for dx := -ri; dx <= ri; dx++ {
					if float64(dx*dx+dy*dy) > r*r+0.5 {
						continue
					}
					xx, yy := x+dx, y+dy
					if xx < 0 || yy < 0 || xx >= b.Dx() || yy >= b.Dy() {
						continue
					}
					best = max(best, mask.Pix[yy*mask.Stride+xx])
				}
			}
			out.Pix[y*out.Stride+x] = best
		}
	}
	return out
}

// bounds is the inner frame labels stay within.
func (l *labelSet) bounds() rect {
	f := l.d.frame + 2
	return rect{f, f, float64(l.d.w) - f, float64(l.d.h) - f}
}

func (l *labelSet) fits(r rect) bool {
	b := l.bounds()
	if r.x0 < b.x0 || r.y0 < b.y0 || r.x1 > b.x1 || r.y1 > b.y1 {
		return false
	}
	for _, o := range l.obstacles {
		if r.overlaps(o) {
			return false
		}
	}
	return true
}

// prepared is a label rendered and ready to place by its box's top-left corner.
type prepared struct {
	mask, halo *image.Alpha
	w, h       float64 // the tight text box, used for placement
	pad        int
}

func (l *labelSet) prepare(f int, px, spacing float64, s string) prepared {
	fc := l.face(f, px)
	pad := int(math.Ceil(math.Max(1, 1.6*l.d.s)))
	mask := render(fc, s, spacing, pad)
	met := fc.Metrics()
	return prepared{mask: mask, halo: dilate(mask, float64(pad)), w: measure(fc, s, spacing) + 2, h: float64(met.Ascent.Ceil() + met.Descent.Ceil()), pad: pad}
}

// commit records a label whose tight box has its top-left corner at (x, y).
func (l *labelSet) commit(p prepared, x, y float64, col rgb, alpha float64, haloAlpha float64, lab Label) {
	r := rect{x, y, x + p.w, y + p.h}
	l.obstacles = append(l.obstacles, r)
	lab.X, lab.Y, lab.W, lab.H = r.x0, r.y0, p.w, p.h
	l.placed = append(l.placed, lab)
	ox, oy := int(math.Round(x))-p.pad, int(math.Round(y))-p.pad
	l.texts = append(l.texts, text{mask: p.mask, x: ox, y: oy, col: col, alpha: alpha, halo: p.halo, haloCol: l.d.pal.paper, haloAlpha: haloAlpha})
}

// draw composites every label, halos first so no halo covers another label's letters.
func (l *labelSet) draw() {
	for _, t := range l.texts {
		l.composite(l.d.c, nil, t.halo, t.x, t.y, t.haloCol, t.haloAlpha)
	}
	for _, t := range l.texts {
		l.composite(l.d.c, nil, t.mask, t.x, t.y, t.col, t.alpha)
	}
}

func (l *labelSet) composite(c *canvas, layer []float64, mask *image.Alpha, ox, oy int, col rgb, alpha float64) {
	b := mask.Bounds()
	for y := range b.Dy() {
		for x := range b.Dx() {
			a := float64(mask.Pix[y*mask.Stride+x]) / 255 * alpha
			if a <= 0 {
				continue
			}
			px, py := ox+x, oy+y
			if px < 0 || py < 0 || px >= l.d.w || py >= l.d.h {
				continue
			}
			if c != nil {
				c.blend(px, py, col, a)
			}
			if layer != nil {
				i := 4 * (py*l.d.w + px)
				for k := range 3 {
					layer[i+k] = col[k]*a + layer[i+k]*(1-a)
				}
				layer[i+3] = a + layer[i+3]*(1-a)
			}
		}
	}
}

// layer returns the labels alone over transparent pixels.
func (l *labelSet) layer() *image.NRGBA {
	buf := make([]float64, 4*l.d.w*l.d.h)
	for _, t := range l.texts {
		l.composite(nil, buf, t.halo, t.x, t.y, t.haloCol, t.haloAlpha)
	}
	for _, t := range l.texts {
		l.composite(nil, buf, t.mask, t.x, t.y, t.col, t.alpha)
	}
	img := image.NewNRGBA(image.Rect(0, 0, l.d.w, l.d.h))
	for i := 0; i < l.d.w*l.d.h; i++ {
		a := buf[4*i+3]
		if a <= 0 {
			continue
		}
		c := toNRGBA(rgb{buf[4*i] / a, buf[4*i+1] / a, buf[4*i+2] / a}, a)
		img.Pix[4*i], img.Pix[4*i+1], img.Pix[4*i+2], img.Pix[4*i+3] = c.R, c.G, c.B, c.A
	}
	return img
}

// iconRadius is the radius of a settlement's icon.
func (d *drawer) iconRadius(kind string) float64 {
	switch kind {
	case "capital":
		return math.Max(2.5, 8*d.s)
	case "town":
		return math.Max(1.8, 5.2*d.s)
	}
	return math.Max(1.2, 3*d.s)
}

// settlementIcons draws a starred ring for capitals, a ringed dot for towns and a dot for villages, each on a paper halo, and keeps labels off them.
func (d *drawer) settlementIcons() {
	lw := math.Max(0.6, 1.4*d.s)
	for _, st := range d.m.Settlements {
		x, y := d.m.Pos(st.Cell)
		r := d.iconRadius(st.Kind)
		d.c.fill([]poly{circle(x, y, r+lw*1.6)}, d.pal.paper, 0.9, nil)
		switch st.Kind {
		case "capital":
			ring := circle(x, y, r)
			ring = append(ring, ring[0])
			d.c.fill(strokeW(ring, lw), d.pal.ink, 1, nil)
			d.c.fill([]poly{star(x, y, r*0.78, r*0.33)}, d.pal.ink, 1, nil)
		case "town":
			ring := circle(x, y, r)
			ring = append(ring, ring[0])
			d.c.fill(strokeW(ring, lw), d.pal.ink, 1, nil)
			d.c.fill([]poly{circle(x, y, r*0.45)}, d.pal.ink, 1, nil)
		default:
			d.c.fill([]poly{circle(x, y, r)}, d.pal.ink, 1, nil)
		}
		e := r + lw
		d.labels.obstacles = append(d.labels.obstacles, rect{x - e, y - e, x + e, y + e})
	}
}

// star is a five-pointed star polygon, wound like circle.
func star(cx, cy, ro, ri float64) poly {
	p := make(poly, 10)
	for k := range 10 {
		r := ro
		if k%2 == 1 {
			r = ri
		}
		t := -math.Pi/2 - math.Pi*float64(k)/5
		p[k] = [2]float64{cx + r*math.Cos(t), cy + r*math.Sin(t)}
	}
	return p
}

// placeLabels names the kingdoms, then capitals, towns and villages, then the open seas, each where it overlaps nothing placed before it; a label with no free place is left out.
func (d *drawer) placeLabels() {
	if min(d.w, d.h) < 160 {
		return
	}
	l := d.labels
	m := d.m
	fs := math.Max(8, 15*d.s)
	ink := d.pal.ink
	kingdomInk := d.pal.ink
	if d.style == StyleParchment {
		kingdomInk = mix(d.pal.border, d.pal.ink, 0.4)
	}
	for k, kd := range m.Kingdoms {
		for _, scale := range []float64{1, 0.8, 0.62} {
			px := math.Max(10, 34*d.s) * scale
			p := l.prepare(fontSmallCaps, px, px*0.22, kd.Short)
			done := false
			for _, c := range d.kingdomSpots(k) {
				x, y := m.Pos(c)
				if l.fits(rect{x - p.w/2, y - p.h/2, x + p.w/2, y + p.h/2}) {
					l.commit(p, x-p.w/2, y-p.h/2, kingdomInk, 0.82, 0.45, Label{Text: kd.Short, Kind: "kingdom", Ref: k})
					done = true
					break
				}
			}
			if done {
				break
			}
		}
	}
	order := make([]int, len(m.Settlements))
	for i := range order {
		order[i] = i
	}
	rank := map[string]int{"capital": 0, "town": 1, "village": 2}
	slices.SortStableFunc(order, func(a, b int) int { return rank[m.Settlements[a].Kind] - rank[m.Settlements[b].Kind] })
	for _, i := range order {
		st := m.Settlements[i]
		f, px := fontRegular, fs
		switch st.Kind {
		case "capital":
			f, px = fontBold, fs*1.2
		case "village":
			px = fs * 0.85
		}
		p := l.prepare(f, px, 0, st.Name)
		x, y := m.Pos(st.Cell)
		r := d.iconRadius(st.Kind) + math.Max(1.5, 3*d.s)
		cands := [][2]float64{
			{x + r, y - p.h/2}, {x - r - p.w, y - p.h/2}, {x - p.w/2, y - r - p.h}, {x - p.w/2, y + r},
			{x + r*0.7, y - r*0.7 - p.h}, {x + r*0.7, y + r*0.7}, {x - r*0.7 - p.w, y - r*0.7 - p.h}, {x - r*0.7 - p.w, y + r*0.7},
		}
		for _, c := range cands {
			if l.fits(rect{c[0], c[1], c[0] + p.w, c[1] + p.h}) {
				l.commit(p, c[0], c[1], ink, 1, 0.75, Label{Text: st.Name, Kind: st.Kind, Ref: i})
				break
			}
		}
	}
	d.seaLabels(fs)
}

// kingdomSpots lists cells of kingdom k farthest inside it first, spread apart, as places for its name.
func (d *drawer) kingdomSpots(k int) []int {
	m := d.m
	inside := m.distanceTo(func(i int) bool { return int(m.Region[i]) != k })
	var cells []int
	for i, r := range m.Region {
		if int(r) == k && m.inMargin(i) {
			cells = append(cells, i)
		}
	}
	slices.SortStableFunc(cells, func(a, b int) int {
		switch {
		case inside[a] > inside[b]:
			return -1
		case inside[a] < inside[b]:
			return 1
		}
		return 0
	})
	var spots []int
	gap := math.Max(2, inside[firstOr(cells, 0)]*0.6)
	for _, c := range cells {
		if len(spots) == 24 {
			break
		}
		ok := true
		for _, s := range spots {
			if m.cellDist(s, c) < gap {
				ok = false
				break
			}
		}
		if ok {
			spots = append(spots, c)
		}
	}
	return spots
}

func firstOr(s []int, def int) int {
	if len(s) == 0 {
		return def
	}
	return s[0]
}

// seaLabels names up to three stretches of open sea, farthest from land first.
func (d *drawer) seaLabels(fs float64) {
	l := d.labels
	m := d.m
	step := max(4, int(8*d.s))
	type spot struct {
		x, y int
		dist float64
	}
	var spots []spot
	b := l.bounds()
	for y := int(b.y0); y < int(b.y1); y += step {
		for x := int(b.x0); x < int(b.x1); x += step {
			if dd := d.seaDist[y*d.w+x]; dd > 0 && m.Ocean[m.cellAt(float64(x), float64(y))] {
				// Open water away from the frame as well as from land.
				edge := math.Min(math.Min(float64(x)-b.x0, b.x1-float64(x)), math.Min(float64(y)-b.y0, b.y1-float64(y)))
				spots = append(spots, spot{x, y, math.Min(dd, 1.5*edge)})
			}
		}
	}
	slices.SortStableFunc(spots, func(a, b spot) int {
		switch {
		case a.dist > b.dist:
			return -1
		case a.dist < b.dist:
			return 1
		}
		return 0
	})
	names := newNamer(d.rng.Fork("seas"))
	var chosen []spot
	px := fs * 1.35
	for _, sp := range spots {
		if len(chosen) == 3 {
			break
		}
		far := true
		for _, c := range chosen {
			if math.Hypot(float64(c.x-sp.x), float64(c.y-sp.y)) < float64(d.w)/3 {
				far = false
			}
		}
		if !far {
			continue
		}
		cu := int(d.rng.Uint64() % uint64(len(cultures)))
		root := names.root(cu)
		var name string
		switch {
		case sp.dist > 0.12*float64(min(d.w, d.h)):
			name = root + " Ocean"
		case sp.dist > 0.06*float64(min(d.w, d.h)):
			name = "The " + root + " Sea"
		default:
			name = "Gulf of " + root
		}
		p := l.prepare(fontItalic, px, px*0.15, name)
		if sp.dist < p.w*0.45 {
			continue
		}
		r := rect{float64(sp.x) - p.w/2, float64(sp.y) - p.h/2, float64(sp.x) + p.w/2, float64(sp.y) + p.h/2}
		if !l.fits(r) {
			continue
		}
		chosen = append(chosen, sp)
		col := d.pal.river
		if d.style == StyleInk {
			col = d.pal.ink
		}
		l.commit(p, r.x0, r.y0, col, 0.8, 0.0, Label{Text: name, Kind: "sea", Ref: -1})
		l.seas = append(l.seas, Sea{Name: strings.TrimSpace(name), X: float64(sp.x), Y: float64(sp.y)})
	}
}
