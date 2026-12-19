package pixellint

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
)

// maxScale is the largest art pixel detectScale considers.
const maxScale = 16

// scaleInfo is a sprite's pixel grid: art pixels of s by s image pixels whose columns start px and rows py image pixels, modulo s, from the sprite's corner; up is a non-whole-number upscale factor found instead, 0 when none.
type scaleInfo struct {
	s, px, py int
	up        float64
}

// key is the colour of an image pixel packed into one number, 0 for every fully transparent pixel.
func key(img *image.NRGBA, x, y int) uint32 {
	i := img.PixOffset(x, y)
	p := img.Pix[i : i+4 : i+4]
	if p[3] == 0 {
		return 0
	}
	return uint32(p[0])<<24 | uint32(p[1])<<16 | uint32(p[2])<<8 | uint32(p[3])
}

// line is one row (or column) of the sprite as an accessor of n pixels.
type line struct {
	n  int
	at func(i int) uint32
}

// lines returns the sprite's rows, then its columns.
func lines(img *image.NRGBA, r image.Rectangle) (rows, cols []line) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		rows = append(rows, line{r.Dx(), func(i int) uint32 { return key(img, r.Min.X+i, y) }})
	}
	for x := r.Min.X; x < r.Max.X; x++ {
		cols = append(cols, line{r.Dy(), func(i int) uint32 { return key(img, x, r.Min.Y+i) }})
	}
	return rows, cols
}

// runs calls fn for every run of one colour along l.
func (l line) runs(fn func(start, length int)) {
	start := 0
	for i := 1; i <= l.n; i++ {
		if i == l.n || l.at(i) != l.at(start) {
			fn(start, i-start)
			start = i
		}
	}
}

// interiorGCD is the greatest common divisor of the lengths of l's runs that touch neither end, 0 when there are none.
func (l line) interiorGCD() int {
	g := 0
	l.runs(func(start, length int) {
		if start > 0 && start+length < l.n {
			g = gcd(g, length)
		}
	})
	return g
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// detectScale finds the sprite's art pixel size: the largest s up to maxScale that divides the run-length GCD of at least 60% of the rows and columns with interior runs, which is the most common GCD's own scale, so a few mixels or a run that happens to be twice as long do not move it. At scale 1 it also looks for a non-whole-number upscale.
func detectScale(img *image.NRGBA, r image.Rectangle) scaleInfo {
	rows, cols := lines(img, r)
	var gs []int
	for _, l := range append(rows, cols...) {
		if g := l.interiorGCD(); g > 0 {
			gs = append(gs, g)
		}
	}
	s := 1
	for c := min(maxScale, max(1, min(r.Dx(), r.Dy())/2)); c >= 2 && len(gs) > 0; c-- {
		n := 0
		for _, g := range gs {
			if g%c == 0 {
				n++
			}
		}
		if n*10 >= len(gs)*6 {
			s = c
			break
		}
	}
	sc := scaleInfo{s: s}
	if s > 1 {
		sc.px, sc.py = gridPhase(img, r, s)
		return sc
	}
	fx, fy := nonInteger(rows), nonInteger(cols)
	switch {
	case fx > 0 && fy > 0:
		sc.up = math.Round((fx+fy)*50) / 100
	default:
		sc.up = max(fx, fy)
	}
	return sc
}

// gridPhase is where the art pixel grid of size s starts along x and y: the commonest offset, modulo s, of the runs that start inside the sprite, the smaller on a tie.
func gridPhase(img *image.NRGBA, r image.Rectangle, s int) (px, py int) {
	if s <= 1 {
		return 0, 0
	}
	rows, cols := lines(img, r)
	phase := func(ls []line) int {
		count := make([]int, s)
		for _, l := range ls {
			l.runs(func(start, _ int) {
				if start > 0 {
					count[start%s]++
				}
			})
		}
		best := 0
		for i, c := range count {
			if c > count[best] {
				best = i
			}
		}
		return best
	}
	return phase(rows), phase(cols)
}

// nonInteger looks for a non-whole-number upscale along one axis. The places where any line changes colour lie one pixel apart in art drawn at 1x; a sprite enlarged by f with nearest-neighbour sampling changes colour only every floor(f) or ceil(f) pixels. It returns f, rounded to hundredths, or 0.
func nonInteger(ls []line) float64 {
	if len(ls) == 0 {
		return 0
	}
	n := ls[0].n
	boundary := make([]bool, n)
	for _, l := range ls {
		for i := 1; i < n; i++ {
			if l.at(i) != l.at(i-1) {
				boundary[i] = true
			}
		}
	}
	var pos []int
	for i, b := range boundary {
		if b {
			pos = append(pos, i)
		}
	}
	if len(pos) < 6 {
		return 0
	}
	gaps := len(pos) - 1
	ones := 0
	for i := 1; i < len(pos); i++ {
		if pos[i]-pos[i-1] == 1 {
			ones++
		}
	}
	if ones*4 >= gaps*3 {
		return 0
	}
	f := float64(pos[len(pos)-1]-pos[0]) / float64(gaps)
	if f < 1.1 || math.Abs(f-math.Round(f)) < 0.1 {
		return 0
	}
	k := int(f)
	within := 0
	for i := 1; i < len(pos); i++ {
		if g := pos[i] - pos[i-1]; g == k || g == k+1 {
			within++
		}
	}
	if within*10 < gaps*9 {
		return 0
	}
	return math.Round(f*100) / 100
}

// mixels flags pixels off the art pixel grid: at a colour change between grid lines, the shorter of the two runs it separates (the later on a tie) was drawn at another scale. At scale 1, with a detected scale, it reports a non-whole-number upscale instead.
func mixels(img *image.NRGBA, r image.Rectangle, sc scaleInfo, auto bool) ([]Issue, float64) {
	s := sc.s
	if s <= 1 {
		if !auto || sc.up == 0 {
			return nil, 0
		}
		lo, hi := math.Floor(sc.up), math.Ceil(sc.up)
		msg := fmt.Sprintf("the sprite looks upscaled by %gx, not a whole number: its art pixels are %g or %g image pixels wide; redraw or rescale it by a whole factor", sc.up, lo, hi)
		return []Issue{newIssue(RuleMixels, msg, []image.Rectangle{r})}, sc.up
	}
	w, h := r.Dx(), r.Dy()
	flagged := make([]bool, w*h)
	scan := func(n, phase int, at func(i int) uint32, mark func(i int)) {
		type run struct{ start, length int }
		var rs []run
		line{n, at}.runs(func(start, length int) { rs = append(rs, run{start, length}) })
		for i := 1; i < len(rs); i++ {
			if ((rs[i].start-phase)%s+s)%s == 0 {
				continue
			}
			pick := rs[i]
			if rs[i-1].length < rs[i].length {
				pick = rs[i-1]
			}
			for j := pick.start; j < pick.start+pick.length; j++ {
				mark(j)
			}
		}
	}
	for y := 0; y < h; y++ {
		scan(w, sc.px, func(i int) uint32 { return key(img, r.Min.X+i, r.Min.Y+y) }, func(i int) { flagged[y*w+i] = true })
	}
	for x := 0; x < w; x++ {
		scan(h, sc.py, func(i int) uint32 { return key(img, r.Min.X+x, r.Min.Y+i) }, func(i int) { flagged[i*w+x] = true })
	}
	var out []Issue
	for _, comp := range components(w, h, flagged) {
		marks := make([]image.Rectangle, len(comp))
		for i, p := range comp {
			marks[i] = image.Rect(r.Min.X+p%w, r.Min.Y+p/w, r.Min.X+p%w+1, r.Min.Y+p/w+1)
		}
		out = append(out, newIssue(RuleMixels, fmt.Sprintf("%s drawn off the sprite's %dx art pixel grid", plural(len(comp), "pixel"), s), marks))
	}
	return out, 0
}

// components returns the 8-connected groups of set cells of a w x h grid, each as cell indices in reading order, the groups in the order of their first cell.
func components(w, h int, set []bool) [][]int {
	seen := make([]bool, len(set))
	var out [][]int
	for start := range set {
		if !set[start] || seen[start] {
			continue
		}
		comp := []int{start}
		seen[start] = true
		for q := 0; q < len(comp); q++ {
			x, y := comp[q]%w, comp[q]/w
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					nx, ny := x+dx, y+dy
					if nx < 0 || ny < 0 || nx >= w || ny >= h {
						continue
					}
					if j := ny*w + nx; set[j] && !seen[j] {
						seen[j] = true
						comp = append(comp, j)
					}
				}
			}
		}
		slices.Sort(comp)
		out = append(out, comp)
	}
	return out
}

// grid is the sprite at one sample per art pixel, so the other rules see a 2x sprite as the art it was drawn as.
type grid struct {
	w, h   int
	c      []color.NRGBA
	k      []uint32
	r      image.Rectangle
	s      int
	sx, sy int // where art pixel 0 starts relative to r.Min, in (-s, 0]
}

func newGrid(img *image.NRGBA, r image.Rectangle, sc scaleInfo) *grid {
	s := max(sc.s, 1)
	g := &grid{r: r, s: s}
	if sc.px > 0 {
		g.sx = sc.px - s
	}
	if sc.py > 0 {
		g.sy = sc.py - s
	}
	g.w = (r.Dx() - g.sx + s - 1) / s
	g.h = (r.Dy() - g.sy + s - 1) / s
	g.c = make([]color.NRGBA, g.w*g.h)
	g.k = make([]uint32, g.w*g.h)
	for ly := 0; ly < g.h; ly++ {
		for lx := 0; lx < g.w; lx++ {
			cell := g.cell(lx, ly)
			x, y := (cell.Min.X+cell.Max.X)/2, (cell.Min.Y+cell.Max.Y)/2
			x, y = min(x, cell.Max.X-1), min(y, cell.Max.Y-1)
			i := ly*g.w + lx
			g.c[i] = img.NRGBAAt(x, y)
			g.k[i] = key(img, x, y)
		}
	}
	return g
}

// cell is the image rectangle of art pixel (lx, ly).
func (g *grid) cell(lx, ly int) image.Rectangle {
	x0, y0 := g.r.Min.X+g.sx+lx*g.s, g.r.Min.Y+g.sy+ly*g.s
	return image.Rect(x0, y0, x0+g.s, y0+g.s).Intersect(g.r)
}

// in reports whether (x, y) is an art pixel of the grid.
func (g *grid) in(x, y int) bool { return x >= 0 && y >= 0 && x < g.w && y < g.h }

// key is the packed colour of art pixel (x, y), 0 when it is transparent or outside the sprite.
func (g *grid) key(x, y int) uint32 {
	if !g.in(x, y) {
		return 0
	}
	return g.k[y*g.w+x]
}

// alpha is the alpha of art pixel (x, y), 0 outside the sprite.
func (g *grid) alpha(x, y int) uint8 {
	if !g.in(x, y) {
		return 0
	}
	return g.c[y*g.w+x].A
}

// marks returns the image rectangles of art pixel indices.
func (g *grid) marks(idx []int) []image.Rectangle {
	out := make([]image.Rectangle, len(idx))
	for i, p := range idx {
		out[i] = g.cell(p%g.w, p/g.w)
	}
	return out
}

// colorCount is how many distinct colours the visible art pixels have, alpha aside.
func (g *grid) colorCount() int {
	seen := map[[3]uint8]bool{}
	for _, c := range g.c {
		if c.A > 0 {
			seen[[3]uint8{c.R, c.G, c.B}] = true
		}
	}
	return len(seen)
}
