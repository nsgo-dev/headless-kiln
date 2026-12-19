package faceart

import (
	"errors"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"image"
	"math"
	"slices"
	"sort"
)

// raster is an image's pixels as sRGB floats.
type raster struct {
	w, h int
	px   []RGB
}

func newRaster(img image.Image) *raster {
	b := img.Bounds()
	r := &raster{w: b.Dx(), h: b.Dy(), px: make([]RGB, b.Dx()*b.Dy())}
	for y := range r.h {
		for x := range r.w {
			cr, cg, cb, ca := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			if ca == 0 {
				r.px[y*r.w+x] = RGB{1, 1, 1}
				continue
			}
			// Un-premultiply over white, the concept sheets' backdrop.
			a := float64(ca) / 0xffff
			f := func(c uint32) float64 { return float64(c)/0xffff + (1 - a) }
			r.px[y*r.w+x] = RGB{f(cr), f(cg), f(cb)}
		}
	}
	return r
}

func (r *raster) at(x, y int) RGB {
	if x < 0 || y < 0 || x >= r.w || y >= r.h {
		return RGB{1, 1, 1}
	}
	return r.px[y*r.w+x]
}

func luma(c RGB) float64 { return 0.299*c[0] + 0.587*c[1] + 0.114*c[2] }

// The pixel classes the reader tells apart. Skin is a warm light colour; the lash line dark and not blue; the iris blue; the eye's white light and neutral or cool.
func isSkin(c RGB) bool {
	return luma(c) > 0.68 && c[0]-c[2] > 0.05 && c[0] > 0.82
}

func isDark(c RGB) bool { return luma(c) < 0.42 && c[2]-c[0] < 0.1 }

func isIris(c RGB) bool {
	return (c[2]-c[0] > 0.1 && !isWhite(c)) || (luma(c) < 0.5 && c[2] > c[0]+0.05)
}

func isWhite(c RGB) bool {
	return min(c[0], c[1], c[2]) > 0.8 && c[0]-c[2] < 0.05
}

// components labels the 8-connected runs of set, returning each as its pixel indices, largest first.
func components(w, h int, set []bool) [][]int {
	seen := make([]bool, len(set))
	var out [][]int
	for start := range set {
		if !set[start] || seen[start] {
			continue
		}
		seen[start] = true
		stack := []int{start}
		var comp []int
		for len(stack) > 0 {
			i := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			comp = append(comp, i)
			x, y := i%w, i/w
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					nx, ny := x+dx, y+dy
					if nx < 0 || ny < 0 || nx >= w || ny >= h {
						continue
					}
					j := ny*w + nx
					if set[j] && !seen[j] {
						seen[j] = true
						stack = append(stack, j)
					}
				}
			}
		}
		out = append(out, comp)
	}
	sort.SliceStable(out, func(a, b int) bool { return len(out[a]) > len(out[b]) })
	return out
}

type box struct{ x0, y0, x1, y1 int }

func boxOf(w int, comp []int) box {
	b := box{math.MaxInt, math.MaxInt, -1, -1}
	for _, i := range comp {
		x, y := i%w, i/w
		b.x0, b.y0, b.x1, b.y1 = min(b.x0, x), min(b.y0, y), max(b.x1, x), max(b.y1, y)
	}
	return b
}

func (b box) cx() float64 { return float64(b.x0+b.x1+1) / 2 }
func (b box) cy() float64 { return float64(b.y0+b.y1+1) / 2 }

// Detect reads the face of the character a concept front view draws on a plain backdrop: the figure's box from its silhouette, the two upper lash lines as the largest dark marks in the top of the figure, and from them each eye's fissure, iris, pupil, highlights and colours, the brows above them and the mouth, blush and nose below.
func Detect(img image.Image) (*Face, error) {
	r := newRaster(img)
	mask, _ := mediacore.KeyMask(img, img.Bounds(), mediacore.KeyAuto, nil, mediacore.ReferenceBackgroundTolerance)
	mediacore.DropSmallParts(mask, 0.05)
	fig := box{math.MaxInt, math.MaxInt, -1, -1}
	for i, on := range mask.Bits {
		if on {
			x, y := i%r.w, i/r.w
			fig.x0, fig.y0, fig.x1, fig.y1 = min(fig.x0, x), min(fig.y0, y), max(fig.x1, x), max(fig.y1, y)
		}
	}
	if fig.x1 < 0 {
		return nil, errors.New("faceart: the image has no subject")
	}
	H := float64(fig.y1 - fig.y0 + 1)
	f := &Face{Figure: image.Rect(fig.x0, fig.y0, fig.x1+1, fig.y1+1), Top: Pt{0, float64(fig.y0)}}

	// The lash lines: the two largest dark marks in the head's band, side by side.
	y0, y1 := fig.y0+int(0.03*H), fig.y0+int(0.2*H)
	dark := make([]bool, r.w*r.h)
	for y := y0; y < y1; y++ {
		for x := fig.x0; x <= fig.x1; x++ {
			dark[y*r.w+x] = mask.Bits[y*r.w+x] && isDark(r.at(x, y))
		}
	}
	comps := components(r.w, r.h, dark)
	var lashes []box
	for i := 0; i < len(comps) && i < 8; i++ {
		if len(comps[i]) < 12 {
			break
		}
		lashes = append(lashes, boxOf(r.w, comps[i]))
	}
	pair := [2]int{-1, -1}
	best := math.Inf(-1)
	for i := range lashes {
		for j := i + 1; j < len(lashes); j++ {
			a, b := lashes[i], lashes[j]
			if math.Abs(a.cy()-b.cy()) > 0.03*H || math.Abs(a.cx()-b.cx()) < 0.02*H {
				continue
			}
			// The earliest pair holds the largest marks; prefer it unless its sizes differ wildly.
			wa, wb := float64(a.x1-a.x0+1), float64(b.x1-b.x0+1)
			score := -float64(i+j) - 4*math.Abs(wa-wb)/max(wa, wb)
			if score > best {
				best, pair = score, [2]int{i, j}
			}
		}
	}
	if pair[0] < 0 {
		return nil, fmt.Errorf("faceart: found no pair of eyes in the top fifth of the figure (%d dark marks)", len(lashes))
	}
	la, lb := lashes[pair[0]], lashes[pair[1]]
	if la.cx() > lb.cx() {
		la, lb = lb, la
	}
	mid := (la.cx() + lb.cx()) / 2
	for k, lb := range [2]box{la, lb} {
		e, err := r.readEye(lb, mid, dark)
		if err != nil {
			return nil, fmt.Errorf("faceart: eye %d: %w", k, err)
		}
		f.Eyes[k] = *e
	}
	f.Skin = r.skinColor(f)
	for k := range 2 {
		f.Brows[k] = r.readBrow(f, k)
	}
	if err := r.readMouth(f); err != nil {
		return nil, err
	}
	r.readCheeks(f)
	r.readChin(f, mask.Bits)
	r.readHairline(f)
	return f, nil
}

// readHairline follows the skin up the centre line from between the brows to where the hair starts.
func (r *raster) readHairline(f *Face) {
	x := int((f.Eyes[0].Center().X + f.Eyes[1].Center().X) / 2)
	top := min(f.Eyes[0].Center().Y, f.Eyes[1].Center().Y)
	for _, b := range f.Brows {
		for _, q := range b.Line {
			top = min(top, q.Y)
		}
	}
	y := int(top)
	miss, hl := 0, y
	for ; y > int(f.Top.Y) && miss < 3; y-- {
		n := 0
		for dx := -2; dx <= 2; dx++ {
			if isSkin(r.at(x+dx, y)) {
				n++
			}
		}
		if n >= 3 {
			hl, miss = y, 0
		} else {
			miss++
		}
	}
	f.Hairline = Pt{float64(x), float64(hl)}
}

// readEye reads the eye whose upper lash line has box lb; mid is the x between the eyes, which says which corner is inner.
func (r *raster) readEye(lb box, mid float64, dark []bool) (*Eye, error) {
	ew := lb.x1 - lb.x0 + 1
	ylim := min(lb.y0+int(1.3*float64(ew)), r.h-1)
	type col struct {
		ok                         bool
		lashTop, top, bot, lowLash float64
	}
	cols := make([]col, ew)
	for i := range ew {
		x := lb.x0 + i
		y := lb.y0
		for y <= ylim && !dark[y*r.w+x] {
			y++
		}
		if y > ylim || float64(y-lb.y0) > 0.6*float64(ew) {
			continue
		}
		c := col{lashTop: float64(y)}
		// The lash line's run, allowing a pixel's gap.
		for y <= ylim && (isDark(r.at(x, y)) || isDark(r.at(x, y+1)) && !isIris(r.at(x, y))) {
			y++
		}
		c.top = float64(y)
		// The fissure runs down to the first skin, or to the lower lid's line.
		yy := y
		for yy <= ylim && !isSkin(r.at(x, yy)) && !(yy > y+1 && isDark(r.at(x, yy)) && !isIris(r.at(x, yy))) {
			yy++
		}
		c.bot = float64(yy)
		for yy <= ylim && isDark(r.at(x, yy)) {
			yy++
		}
		c.lowLash = float64(yy) - c.bot
		c.ok = c.bot-c.top >= 2
		cols[i] = c
	}
	first, last := -1, -1
	for i, c := range cols {
		if c.ok {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 || last-first < 6 {
		return nil, errors.New("no eye opening under the lash line")
	}
	// A column inside the span that found nothing takes its neighbours' values.
	for i := first; i <= last; i++ {
		if !cols[i].ok {
			j := i + 1
			for j <= last && !cols[j].ok {
				j++
			}
			cols[i] = cols[i-1]
			if j <= last {
				t := 1 / float64(j-i+1)
				cols[i].top = cols[i-1].top + (cols[j].top-cols[i-1].top)*t
				cols[i].bot = cols[i-1].bot + (cols[j].bot-cols[i-1].bot)*t
				cols[i].lashTop = cols[i-1].lashTop + (cols[j].lashTop-cols[i-1].lashTop)*t
			}
			cols[i].ok = true
		}
	}
	e := &Eye{}
	xAt := func(i int) float64 { return float64(lb.x0 + i) }
	innerLeft := math.Abs(xAt(first)-mid) < math.Abs(xAt(last)-mid)
	// The corners: where the lids meet, half a pixel outside the last open columns.
	cornerY := func(i int) float64 { return (cols[i].top + cols[i].bot) / 2 }
	left, right := Pt{xAt(first), cornerY(first)}, Pt{xAt(last) + 1, cornerY(last)}
	sample := func(get func(c col) float64) []float64 {
		out := make([]float64, EyeSamples)
		for s := range EyeSamples {
			t := float64(s) / float64(EyeSamples-1)
			if !innerLeft {
				t = 1 - t
			}
			fx := float64(first) + t*float64(last+1-first) - 0.5
			i0 := min(max(int(math.Floor(fx)), first), last)
			i1 := min(i0+1, last)
			a := fx - float64(i0)
			out[s] = get(cols[i0])*(1-a) + get(cols[i1])*a
		}
		return out
	}
	tops, bots := sample(func(c col) float64 { return c.top }), sample(func(c col) float64 { return c.bot })
	lashTops := sample(func(c col) float64 { return c.lashTop })
	lows := sample(func(c col) float64 { return c.lowLash })
	smooth(tops, 2)
	smooth(bots, 2)
	smooth(lashTops, 2)
	smooth(lows, 1)
	e.Inner, e.Outer = left, right
	if !innerLeft {
		e.Inner, e.Outer = right, left
	}
	for s := range EyeSamples {
		t := float64(s) / float64(EyeSamples-1)
		x := e.Inner.X + (e.Outer.X-e.Inner.X)*t
		e.Upper = append(e.Upper, Pt{x, tops[s]})
		e.Lower = append(e.Lower, Pt{x, bots[s]})
		e.Lash = append(e.Lash, max(tops[s]-lashTops[s], 0.5))
		e.LowerLash = append(e.LowerLash, lows[s])
	}
	// The lids meet at the corners.
	for _, k := range []int{0, EyeSamples - 1} {
		c := e.Inner
		if k > 0 {
			c = e.Outer
		}
		e.Upper[k], e.Lower[k] = c, c
	}
	// The flick: the lash line's dark run in its outermost column.
	wx := lb.x0
	if innerLeft {
		wx = lb.x1
	}
	e.Wing = e.Outer
	var wy, wn float64
	for y := lb.y0; y <= ylim; y++ {
		if dark[y*r.w+wx] {
			wy, wn = wy+float64(y)+0.5, wn+1
		}
	}
	if wn > 0 && math.Abs(float64(wx)-e.Outer.X) > 1 {
		e.Wing = Pt{float64(wx) + 0.5, wy / wn}
	}
	r.readIris(e)
	e.LashColor = r.meanWhere(lb, func(x, y int, c RGB) bool { return dark[y*r.w+x] && luma(c) < 0.3 })
	if e.LashColor == (RGB{}) {
		e.LashColor = RGB{0.18, 0.13, 0.12}
	}
	e.LowerLashColor = r.meanWhere(box{lb.x0, lb.y0, lb.x1, ylim}, func(x, y int, c RGB) bool {
		s := (float64(x) - e.Inner.X) / (e.Outer.X - e.Inner.X)
		if s < 0 || s > 1 {
			return false
		}
		yl := sampleAt(e.Lower, s)
		return float64(y) >= yl-0.5 && float64(y) <= yl+2 && isDark(c)
	})
	if e.LowerLashColor == (RGB{}) {
		e.LowerLashColor = mixRGB(e.LashColor, RGB{0.6, 0.4, 0.35}, 0.4)
	}
	return e, nil
}

// smooth runs a [1 2 1] filter over v n times, keeping its ends.
func smooth(v []float64, n int) {
	for range n {
		prev := v[0]
		for i := 1; i < len(v)-1; i++ {
			cur := v[i]
			v[i] = (prev + 2*cur + v[i+1]) / 4
			prev = cur
		}
	}
}

// sampleAt is the y of polyline ps, sampled at even steps, at fraction s.
func sampleAt(ps []Pt, s float64) float64 {
	f := s * float64(len(ps)-1)
	i := min(max(int(f), 0), len(ps)-2)
	a := f - float64(i)
	return ps[i].Y*(1-a) + ps[i+1].Y*a
}

func mixRGB(a, b RGB, t float64) RGB {
	return RGB{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

// meanWhere is the mean colour of the pixels of b that keep says to.
func (r *raster) meanWhere(b box, keep func(x, y int, c RGB) bool) RGB {
	var sum RGB
	n := 0
	for y := max(b.y0, 0); y <= min(b.y1, r.h-1); y++ {
		for x := max(b.x0, 0); x <= min(b.x1, r.w-1); x++ {
			c := r.at(x, y)
			if keep(x, y, c) {
				for k := range 3 {
					sum[k] += c[k]
				}
				n++
			}
		}
	}
	if n == 0 {
		return RGB{}
	}
	return RGB{sum[0] / float64(n), sum[1] / float64(n), sum[2] / float64(n)}
}

// inFissure reports whether pixel (x, y)'s centre lies between e's lids.
func (e *Eye) inFissure(x, y float64) bool {
	s := (x - e.Inner.X) / (e.Outer.X - e.Inner.X)
	if s < 0 || s > 1 {
		return false
	}
	return y >= sampleAt(e.Upper, s) && y <= sampleAt(e.Lower, s)
}

// readIris fits the iris, its pupil and highlights inside e's fissure and samples their colours.
func (r *raster) readIris(e *Eye) {
	bx := box{int(min(e.Inner.X, e.Outer.X)), math.MaxInt, int(max(e.Inner.X, e.Outer.X)), -1}
	for _, p := range e.Upper {
		bx.y0 = min(bx.y0, int(p.Y))
	}
	for _, p := range e.Lower {
		bx.y1 = max(bx.y1, int(math.Ceil(p.Y)))
	}
	rows := map[int][2]int{}
	bottom := -1
	var irisPx []int
	for y := bx.y0; y <= bx.y1; y++ {
		for x := bx.x0; x <= bx.x1; x++ {
			if !e.inFissure(float64(x)+0.5, float64(y)+0.5) || !isIris(r.at(x, y)) {
				continue
			}
			irisPx = append(irisPx, y*r.w+x)
			rw, ok := rows[y]
			if !ok {
				rw = [2]int{x, x}
			}
			rows[y] = [2]int{min(rw[0], x), max(rw[1], x)}
			bottom = max(bottom, y)
		}
	}
	w := e.Width()
	if len(irisPx) < 10 {
		c := e.Center()
		e.Iris = Ellipse{c, 0.3 * w, 0.36 * w}
	} else {
		// The widest rows give the width; the iris's bottom its lowest row.
		var widths []float64
		var centers []float64
		for _, rw := range rows {
			widths = append(widths, float64(rw[1]-rw[0]+1))
		}
		slices.Sort(widths)
		width := widths[int(0.9*float64(len(widths)-1))]
		for _, rw := range rows {
			if float64(rw[1]-rw[0]+1) >= 0.9*width {
				centers = append(centers, float64(rw[0]+rw[1]+1)/2)
			}
		}
		slices.Sort(centers)
		rx := width / 2
		ry := 1.12 * rx
		e.Iris = Ellipse{Pt{centers[len(centers)/2], float64(bottom+1) - ry}, rx, ry}
	}
	ir := e.Iris
	inIris := func(x, y int, k float64) bool {
		dx, dy := (float64(x)+0.5-ir.C.X)/ir.RX, (float64(y)+0.5-ir.C.Y)/ir.RY
		return dx*dx+dy*dy <= k*k && e.inFissure(float64(x)+0.5, float64(y)+0.5)
	}
	ib := box{int(ir.C.X - ir.RX), int(ir.C.Y - ir.RY), int(ir.C.X + ir.RX), int(ir.C.Y + ir.RY)}
	// The pupil: the darkest eighth of the iris's inner part.
	var ls []float64
	for y := ib.y0; y <= ib.y1; y++ {
		for x := ib.x0; x <= ib.x1; x++ {
			if inIris(x, y, 0.7) {
				ls = append(ls, luma(r.at(x, y)))
			}
		}
	}
	if len(ls) > 0 {
		slices.Sort(ls)
		cut := ls[len(ls)/8]
		var sx, sy, n float64
		for y := ib.y0; y <= ib.y1; y++ {
			for x := ib.x0; x <= ib.x1; x++ {
				if inIris(x, y, 0.7) && luma(r.at(x, y)) <= cut {
					sx, sy, n = sx+float64(x)+0.5, sy+float64(y)+0.5, n+1
				}
			}
		}
		rad := math.Sqrt(n / math.Pi)
		e.Pupil = Ellipse{Pt{sx / n, sy / n}, max(rad, 0.22*ir.RX), max(rad*1.25, 0.3*ir.RY)}
		e.PupilColor = r.meanWhere(ib, func(x, y int, c RGB) bool { return inIris(x, y, 0.7) && luma(c) <= cut })
	}
	// Highlights: near-white specks inside the iris.
	hl := make([]bool, r.w*r.h)
	for y := ib.y0; y <= ib.y1; y++ {
		for x := ib.x0; x <= ib.x1; x++ {
			c := r.at(x, y)
			// The glow anime irises draw at their bottom is part of the gradient, not a highlight.
			if inIris(x, y, 1.05) && float64(y) < ir.C.Y+0.3*ir.RY && luma(c) > 0.86 && max(c[0], c[1], c[2])-min(c[0], c[1], c[2]) < 0.16 {
				hl[y*r.w+x] = true
			}
		}
	}
	for _, comp := range components(r.w, r.h, hl) {
		if len(comp) < 2 {
			break
		}
		var sx, sy float64
		for _, i := range comp {
			sx, sy = sx+float64(i%r.w)+0.5, sy+float64(i/r.w)+0.5
		}
		n := float64(len(comp))
		rad := math.Sqrt(n / math.Pi)
		e.Highlights = append(e.Highlights, Ellipse{Pt{sx / n, sy / n}, rad, rad})
		if len(e.Highlights) == 3 {
			break
		}
	}
	band := func(lo, hi float64) RGB {
		return r.meanWhere(ib, func(x, y int, c RGB) bool {
			v := (float64(y) + 0.5 - ir.C.Y) / ir.RY
			return v >= lo && v <= hi && inIris(x, y, 0.92) && !hl[y*r.w+x] && isIris(c) && luma(c) > 0.12
		})
	}
	e.IrisTop, e.IrisBottom = band(-0.75, -0.25), band(0.35, 0.85)
	e.IrisRim = r.meanWhere(ib, func(x, y int, c RGB) bool {
		dx, dy := (float64(x)+0.5-ir.C.X)/ir.RX, (float64(y)+0.5-ir.C.Y)/ir.RY
		d := math.Hypot(dx, dy)
		return d > 0.8 && d <= 1 && math.Abs(dy) < 0.6 && e.inFissure(float64(x)+0.5, float64(y)+0.5) && isIris(c)
	})
	e.White = r.meanWhere(box{int(min(e.Inner.X, e.Outer.X)), bx.y0, int(max(e.Inner.X, e.Outer.X)), bx.y1}, func(x, y int, c RGB) bool {
		return e.inFissure(float64(x)+0.5, float64(y)+0.5) && !inIris(x, y, 1.1) && isWhite(c)
	})
	defaults := []struct {
		c *RGB
		d RGB
	}{{&e.IrisTop, RGB{0.12, 0.2, 0.45}}, {&e.IrisBottom, RGB{0.5, 0.8, 0.95}}, {&e.IrisRim, RGB{0.1, 0.15, 0.35}}, {&e.PupilColor, RGB{0.08, 0.1, 0.25}}, {&e.White, RGB{0.97, 0.96, 0.97}}}
	for _, d := range defaults {
		if *d.c == (RGB{}) {
			*d.c = d.d
		}
	}
}

// skinColor is the median colour of the skin between the eyes and below them.
func (r *raster) skinColor(f *Face) RGB {
	a, b := f.Eyes[0], f.Eyes[1]
	var cs []RGB
	x0, x1 := int(a.Center().X), int(b.Center().X)
	y0 := int(min(a.Center().Y, b.Center().Y))
	y1 := y0 + int(0.8*math.Abs(b.Center().X-a.Center().X))
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if c := r.at(x, y); isSkin(c) && !a.inFissure(float64(x), float64(y)) && !b.inFissure(float64(x), float64(y)) {
				cs = append(cs, c)
			}
		}
	}
	if len(cs) == 0 {
		return RGB{0.99, 0.9, 0.85}
	}
	slices.SortFunc(cs, func(p, q RGB) int { return cmpF(luma(p), luma(q)) })
	// The upper quartile: the lit skin, not the blush or shading.
	return cs[3*len(cs)/4]
}

func cmpF(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// readBrow reads the brow above eye k: the longest mark darker than the skin in the band above the lash line, or, failing that, an arc placed by the eye.
func (r *raster) readBrow(f *Face, k int) Brow {
	e := &f.Eyes[k]
	w := e.Width()
	top := math.Inf(1)
	for s, p := range e.Upper {
		top = min(top, p.Y-e.Lash[s])
	}
	bx := box{int(min(e.Inner.X, e.Outer.X) - 0.15*w), int(top - 0.8*w), int(max(e.Inner.X, e.Outer.X) + 0.15*w), int(top - 0.2*w)}
	skinL := luma(f.Skin)
	set := make([]bool, r.w*r.h)
	for y := max(bx.y0, 0); y <= bx.y1; y++ {
		for x := max(bx.x0, 0); x <= min(bx.x1, r.w-1); x++ {
			c := r.at(x, y)
			if luma(c) < skinL-0.1 && c[2]-c[0] < 0.12 && !isDark(c) {
				set[y*r.w+x] = true
			}
		}
	}
	var best []int
	bestScore := 0.0
	for _, comp := range components(r.w, r.h, set) {
		cb := boxOf(r.w, comp)
		cw, ch := float64(cb.x1-cb.x0+1), float64(cb.y1-cb.y0+1)
		if cw < 0.4*w || ch > 0.45*w {
			continue
		}
		// Long and thin.
		score := cw / (1 + ch)
		if score > bestScore {
			best, bestScore = comp, score
		}
	}
	color := mixRGB(f.Skin, RGB{0.45, 0.5, 0.55}, 0.6)
	if best != nil {
		color = RGB{}
		n := 0.0
		cols := map[int][]int{}
		for _, i := range best {
			x, y := i%r.w, i/r.w
			cols[x] = append(cols[x], y)
			c := r.at(x, y)
			for j := range 3 {
				color[j] += c[j]
			}
			n++
		}
		for j := range 3 {
			color[j] /= n
		}
		xs := make([]int, 0, len(cols))
		for x := range cols {
			xs = append(xs, x)
		}
		slices.Sort(xs)
		var line []Pt
		var thick []float64
		for _, x := range xs {
			ys := cols[x]
			lo, hi := slices.Min(ys), slices.Max(ys)
			line = append(line, Pt{float64(x) + 0.5, float64(lo+hi+1) / 2})
			thick = append(thick, float64(hi-lo+1))
		}
		// Inner end first.
		if math.Abs(line[0].X-e.Inner.X) > math.Abs(line[len(line)-1].X-e.Inner.X) {
			slices.Reverse(line)
			slices.Reverse(thick)
		}
		return resampleBrow(line, thick, color)
	}
	// No brow drawn apart from the hair: an arc a third of the eye's width above the lash line.
	var line []Pt
	var thick []float64
	for s := range 9 {
		t := float64(s) / 8
		x := e.Inner.X + (e.Outer.X-e.Inner.X)*(t*1.05-0.02)
		y := top - 0.35*w - 0.12*w*math.Sin(math.Pi*(0.3+0.7*t))
		line = append(line, Pt{x, y})
		thick = append(thick, 0.06*w*(1-0.5*t))
	}
	return Brow{Line: line, Thick: thick, Color: color}
}

// resampleBrow evens a brow's line to 9 points by length, smoothing its thickness.
func resampleBrow(line []Pt, thick []float64, c RGB) Brow {
	cum := []float64{0}
	for i := 1; i < len(line); i++ {
		cum = append(cum, cum[i-1]+math.Hypot(line[i].X-line[i-1].X, line[i].Y-line[i-1].Y))
	}
	total := cum[len(cum)-1]
	var out []Pt
	var th []float64
	for s := range 9 {
		d := total * float64(s) / 8
		i := 0
		for i < len(cum)-2 && cum[i+1] < d {
			i++
		}
		a := 0.0
		if cum[i+1] > cum[i] {
			a = (d - cum[i]) / (cum[i+1] - cum[i])
		}
		out = append(out, lerpPt(line[i], line[i+1], a))
		th = append(th, thick[i]*(1-a)+thick[i+1]*a)
	}
	ys := make([]float64, len(out))
	for i, p := range out {
		ys[i] = p.Y
	}
	smooth(ys, 2)
	smooth(th, 2)
	for i := range out {
		out[i].Y = ys[i]
	}
	return Brow{Line: out, Thick: th, Color: c}
}

// readMouth reads the closed mouth's line: the pixels redder and darker than the skin in the band below the eyes, on the centre line between them.
func (r *raster) readMouth(f *Face) error {
	a, b := f.Eyes[0].Center(), f.Eyes[1].Center()
	d := b.X - a.X
	cx := (a.X + b.X) / 2
	ey := (a.Y + b.Y) / 2
	bx := box{int(cx - 0.45*d), int(ey + 0.45*d), int(cx + 0.45*d), int(ey + 1.05*d)}
	skin := f.Skin
	set := make([]bool, r.w*r.h)
	for y := bx.y0; y <= bx.y1; y++ {
		for x := bx.x0; x <= bx.x1; x++ {
			c := r.at(x, y)
			if luma(c) < luma(skin)-0.06 && (c[0]-c[1]) > (skin[0]-skin[1])+0.04 {
				set[y*r.w+x] = true
			}
		}
	}
	var best []int
	bestScore := 0.0
	for _, comp := range components(r.w, r.h, set) {
		cb := boxOf(r.w, comp)
		cw := float64(cb.x1 - cb.x0 + 1)
		// Wide and thin, near the centre line and where an anime face's mouth sits, about six tenths of the eyes' spacing below them; the chin's shadow below it is wide too, but thick and lower.
		ch := float64(cb.y1 - cb.y0 + 1)
		score := cw / (1 + ch/(0.05*d)) / (1 + math.Abs(cb.cx()-cx)/(0.1*d)) / (1 + math.Abs(cb.cy()-(ey+0.6*d))/(0.12*d))
		if cw >= 0.15*d && score > bestScore {
			best, bestScore = comp, score
		}
	}
	if best == nil {
		return errors.New("faceart: found no mouth below the eyes")
	}
	cols := map[int][2]float64{}
	var col RGB
	for _, i := range best {
		x, y := i%r.w, i/r.w
		c := r.at(x, y)
		// Weight each pixel by how much darker than the skin it is, so the line's centre is where it is darkest.
		wgt := max(luma(skin)-luma(c), 0)
		s := cols[x]
		cols[x] = [2]float64{s[0] + wgt*(float64(y)+0.5), s[1] + wgt}
		for k := range 3 {
			col[k] += c[k]
		}
	}
	for k := range 3 {
		col[k] /= float64(len(best))
	}
	xs := make([]int, 0, len(cols))
	for x := range cols {
		xs = append(xs, x)
	}
	slices.Sort(xs)
	var line []Pt
	for _, x := range xs {
		s := cols[x]
		line = append(line, Pt{float64(x) + 0.5, s[0] / s[1]})
	}
	// Nine points evenly across the line's width.
	x0, x1 := line[0].X-0.5, line[len(line)-1].X+0.5
	var out []Pt
	for s := range 9 {
		x := x0 + (x1-x0)*float64(s)/8
		j := 0
		for j < len(line)-2 && line[j+1].X < x {
			j++
		}
		t := 0.0
		if line[j+1].X > line[j].X {
			t = min(max((x-line[j].X)/(line[j+1].X-line[j].X), 0), 1)
		}
		out = append(out, Pt{x, line[j].Y + (line[j+1].Y-line[j].Y)*t})
	}
	ys := make([]float64, len(out))
	for i, p := range out {
		ys[i] = p.Y
	}
	smooth(ys, 2)
	for i := range out {
		out[i].Y = ys[i]
	}
	cb := boxOf(r.w, best)
	f.Mouth = Mouth{Line: out, Thick: max(1, float64(len(best))/float64(len(xs))), Color: col, Center: Pt{(x0 + x1) / 2, (out[0].Y+out[8].Y)/4 + out[4].Y/2}}
	f.Mouth.Lip = r.meanWhere(box{cb.x0, cb.y1 + 1, cb.x1, cb.y1 + 1 + int(0.08*d)}, func(x, y int, c RGB) bool { return isSkin(c) || luma(c) > 0.6 })
	if f.Mouth.Lip == (RGB{}) {
		f.Mouth.Lip = skin
	}
	return nil
}

// readCheeks finds the blush under each eye and the nose's mark between the eyes and the mouth.
func (r *raster) readCheeks(f *Face) {
	skin := f.Skin
	f.Blush = mixRGB(skin, RGB{0.98, 0.7, 0.68}, 0.5)
	f.BlushR = 0.25 * f.Eyes[0].Width()
	var bsum RGB
	bn := 0.0
	for k := range 2 {
		e := &f.Eyes[k]
		c := e.Center()
		w := e.Width()
		bx := box{int(c.X - 0.6*w), int(c.Y + 0.35*w), int(c.X + 0.6*w), int(f.Mouth.Center.Y)}
		var sx, sy, n float64
		for y := bx.y0; y <= bx.y1; y++ {
			for x := bx.x0; x <= bx.x1; x++ {
				p := r.at(x, y)
				if isSkin(p) && p[0]-p[1] > skin[0]-skin[1]+0.06 {
					sx, sy, n = sx+float64(x), sy+float64(y), n+1
					for j := range 3 {
						bsum[j] += p[j]
					}
					bn++
				}
			}
		}
		if n > 5 {
			f.BlushAt[k] = Pt{sx/n + 0.5, sy/n + 0.5}
			f.BlushR = max(f.BlushR, math.Sqrt(n/math.Pi))
		} else {
			f.BlushAt[k] = Pt{c.X, c.Y + 0.6*w}
		}
	}
	if bn > 0 {
		f.Blush = RGB{bsum[0] / bn, bsum[1] / bn, bsum[2] / bn}
	}
	a, b := f.Eyes[0].Center(), f.Eyes[1].Center()
	cx := (a.X + b.X) / 2
	y0, y1 := int(max(a.Y, b.Y)+0.2*(b.X-a.X)), int(f.Mouth.Center.Y-0.1*(b.X-a.X))
	var sx, sy, sw float64
	for y := y0; y <= y1; y++ {
		for x := int(cx - 0.12*(b.X-a.X)); x <= int(cx+0.12*(b.X-a.X)); x++ {
			p := r.at(x, y)
			wgt := max(luma(skin)-luma(p)-0.03, 0)
			sx, sy, sw = sx+wgt*(float64(x)+0.5), sy+wgt*(float64(y)+0.5), sw+wgt
		}
	}
	f.Nose = Pt{cx, (float64(y0) + float64(y1)) / 2}
	if sw > 0 {
		f.Nose = Pt{sx / sw, sy / sw}
	}
}

// readChin finds the chin on the mouth's column: the strongest step from the face's light skin to the darker neck below the mouth.
func (r *raster) readChin(f *Face, mask []bool) {
	d := f.Eyes[1].Center().X - f.Eyes[0].Center().X
	x := int(f.Mouth.Center.X)
	y0, y1 := int(f.Mouth.Center.Y+0.15*d), int(f.Mouth.Center.Y+0.9*d)
	bestY, best := y0+int(0.4*d), 0.0
	for y := y0; y < y1; y++ {
		var up, down float64
		for dx := -2; dx <= 2; dx++ {
			up += luma(r.at(x+dx, y-1)) + luma(r.at(x+dx, y-2))
			down += luma(r.at(x+dx, y+1)) + luma(r.at(x+dx, y+2))
		}
		if step := up - down; step > best {
			best, bestY = step, y
		}
	}
	f.Chin = Pt{f.Mouth.Center.X, float64(bestY) + 0.5}
	f.Top = Pt{f.Chin.X, float64(f.Figure.Min.Y)}
	_ = mask
}
