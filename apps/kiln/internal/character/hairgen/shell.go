package hairgen

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"math"
	"slices"
)

// V3 is a point or direction in metres, Y up, the character facing +Z.
type V3 = [3]float64

// Tri is a triangle in world space.
type Tri = [3]V3

func add(a, b V3) V3           { return V3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b V3) V3           { return V3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale(a V3, s float64) V3 { return V3{a[0] * s, a[1] * s, a[2] * s} }
func dot(a, b V3) float64      { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b V3) V3 {
	return V3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func length(a V3) float64 { return math.Sqrt(dot(a, a)) }
func norm(a V3) V3 {
	l := length(a)
	if l == 0 {
		return a
	}
	return scale(a, 1/l)
}
func lerp(a, b, t float64) float64 { return a + (b-a)*t }
func lerp3(a, b V3, t float64) V3  { return add(a, scale(sub(b, a), t)) }
func smoothstep(e0, e1, x float64) float64 {
	t := min(max((x-e0)/(e1-e0), 0), 1)
	return t * t * (3 - 2*t)
}

// worldMask is a view's hair sampled on a grid in world X and Y, 1 the hair, row 0 the highest.
type worldMask struct {
	x0, y0, px float64
	w, h       int
	bits       []bool
}

func (m *worldMask) at(x, y float64) bool {
	i, j := int(math.Floor((x-m.x0)/m.px)), int(math.Floor((m.y0-y)/m.px))
	if i < 0 || j < 0 || i >= m.w || j >= m.h {
		return false
	}
	return m.bits[j*m.w+i]
}

// opened is m without its parts thinner than r metres across: strands flying loose and the ahoge, which the shell does not follow.
func (m *worldMask) opened(r float64) *worldMask {
	inv := make([]bool, len(m.bits))
	for i, b := range m.bits {
		inv[i] = !b
	}
	toBack := mediacore.MaskEDT(inv, m.w, m.h)
	core := make([]bool, len(m.bits))
	rp := r / m.px
	for i, d := range toBack {
		core[i] = d > rp
	}
	toCore := mediacore.MaskEDT(core, m.w, m.h)
	out := *m
	out.bits = make([]bool, len(m.bits))
	for i, d := range toCore {
		out.bits[i] = m.bits[i] && d <= rp+0.5
	}
	return &out
}

// rowExtent is the leftmost and rightmost hair of row y, false with none.
func (m *worldMask) rowExtent(y float64) (lo, hi float64, ok bool) {
	j := int(math.Floor((m.y0 - y) / m.px))
	if j < 0 || j >= m.h {
		return 0, 0, false
	}
	l, r := -1, -1
	for i := range m.w {
		if m.bits[j*m.w+i] {
			if l < 0 {
				l = i
			}
			r = i
		}
	}
	if l < 0 {
		return 0, 0, false
	}
	return m.x0 + float64(l)*m.px, m.x0 + float64(r+1)*m.px, true
}

// cylMap is the farthest surface from the head's axis at each angle round it and height: angle 0 faces +Z, a quarter turn +X.
type cylMap struct {
	ax, az  float64
	y0, dy  float64
	nt, ny  int
	rho     []float64
	present []bool
}

const cylTurns = 360

func newCylMap(ax, az, y0, y1, dy float64) *cylMap {
	ny := int(math.Ceil((y1-y0)/dy)) + 1
	return &cylMap{ax: ax, az: az, y0: y0, dy: dy, nt: cylTurns, ny: ny, rho: make([]float64, cylTurns*ny), present: make([]bool, cylTurns*ny)}
}

func (c *cylMap) angle(t int) float64 { return (float64(t) + 0.5) / float64(c.nt) * 2 * math.Pi }
func (c *cylMap) y(j int) float64     { return c.y0 + float64(j)*c.dy }

// polar is p's angle round the axis, height and distance from it.
func (c *cylMap) polar(p V3) (th, y, r float64) {
	dx, dz := p[0]-c.ax, p[2]-c.az
	th = math.Atan2(dx, dz)
	if th < 0 {
		th += 2 * math.Pi
	}
	return th, p[1], math.Hypot(dx, dz)
}

// point is the point at angle th, height y and distance r.
func (c *cylMap) point(th, y, r float64) V3 {
	return V3{c.ax + r*math.Sin(th), y, c.az + r*math.Cos(th)}
}

// draw rasterizes t into the map, keeping each cell's farthest surface; maxR skips what lies farther from the axis.
func (c *cylMap) draw(t Tri, maxR float64) {
	var th, ys, rs [3]float64
	for k, p := range t {
		th[k], ys[k], rs[k] = c.polar(p)
		if rs[k] > maxR {
			return
		}
	}
	// A triangle across the seam at angle 0 is drawn once each side of it.
	lo, hi := min(th[0], th[1], th[2]), max(th[0], th[1], th[2])
	if hi-lo > math.Pi {
		for k := range th {
			if th[k] > math.Pi {
				th[k] -= 2 * math.Pi
			}
		}
	}
	for _, shift := range []float64{0, 2 * math.Pi} {
		var u [3]float64
		for k := range th {
			u[k] = (th[k]+shift)/(2*math.Pi)*float64(c.nt) - 0.5
		}
		var v [3]float64
		for k := range ys {
			v[k] = (ys[k] - c.y0) / c.dy
		}
		i0, i1 := int(math.Ceil(min(u[0], u[1], u[2]))), int(math.Floor(max(u[0], u[1], u[2])))
		j0, j1 := int(math.Ceil(min(v[0], v[1], v[2]))), int(math.Floor(max(v[0], v[1], v[2])))
		area := (u[1]-u[0])*(v[2]-v[0]) - (u[2]-u[0])*(v[1]-v[0])
		if i1 < 0 || i0 >= c.nt {
			continue
		}
		for j := max(j0, 0); j <= min(j1, c.ny-1); j++ {
			for i := max(i0, 0); i <= min(i1, c.nt-1); i++ {
				x, y := float64(i), float64(j)
				var r float64
				if math.Abs(area) < 1e-12 {
					r = max(rs[0], rs[1], rs[2])
				} else {
					b1 := ((x-u[0])*(v[2]-v[0]) - (u[2]-u[0])*(y-v[0])) / area
					b2 := ((u[1]-u[0])*(y-v[0]) - (x-u[0])*(v[1]-v[0])) / area
					b0 := 1 - b1 - b2
					if b0 < -1e-6 || b1 < -1e-6 || b2 < -1e-6 {
						continue
					}
					r = b0*rs[0] + b1*rs[1] + b2*rs[2]
				}
				at := j*c.nt + i
				if !c.present[at] || r > c.rho[at] {
					c.rho[at], c.present[at] = r, true
				}
			}
		}
	}
}

// at is the map's distance at angle th and height y, nearest cell, false where nothing was drawn.
func (c *cylMap) at(th, y float64) (float64, bool) {
	j := int(math.Round((y - c.y0) / c.dy))
	if j < 0 || j >= c.ny {
		return 0, false
	}
	i := int(math.Floor(th/(2*math.Pi)*float64(c.nt))) % c.nt
	if i < 0 {
		i += c.nt
	}
	return c.rho[j*c.nt+i], c.present[j*c.nt+i]
}

// shell is the hair's outer surface as its distance from the head's axis at each angle and height, on a cylMap's grid, and where on it the views see hair.
type shell struct {
	*cylMap
	// top is the highest row the shell reaches, where it closes over the crown.
	top int
	// hair is whether the views see hair at each cell.
	hair []bool
	// bottom is, at each angle, the lowest height the hair hangs to without a break from the crown.
	bottom []float64
	// under is, at each angle, how low the hair hangs under the chin, where locks reaching round from the sides fill angles the face breaks from the crown; chin is that height.
	under []float64
	chin  float64
}

// underAt is the hair's lowest height under the chin at angle th, interpolated.
func (s *shell) underAt(th float64) float64 {
	ft := th/(2*math.Pi)*float64(s.nt) - 0.5
	i := int(math.Floor(ft))
	ft -= float64(i)
	get := func(i int) float64 { return s.under[((i%s.nt)+s.nt)%s.nt] }
	return lerp(get(i), get(i+1), ft)
}

// rhoAt is the shell's distance at angle th and height y, interpolated.
func (s *shell) rhoAt(th, y float64) float64 {
	fy := (y - s.y0) / s.dy
	j := int(math.Floor(fy))
	fy -= float64(j)
	ft := th/(2*math.Pi)*float64(s.nt) - 0.5
	i := int(math.Floor(ft))
	ft -= float64(i)
	get := func(i, j int) float64 {
		j = min(max(j, 0), s.ny-1)
		i = ((i % s.nt) + s.nt) % s.nt
		return s.rho[j*s.nt+i]
	}
	a := lerp(get(i, j), get(i+1, j), ft)
	b := lerp(get(i, j+1), get(i+1, j+1), ft)
	return lerp(a, b, fy)
}

// bottomAt is the hair's lowest height at angle th, interpolated.
func (s *shell) bottomAt(th float64) float64 {
	ft := th/(2*math.Pi)*float64(s.nt) - 0.5
	i := int(math.Floor(ft))
	ft -= float64(i)
	get := func(i int) float64 { return s.bottom[((i%s.nt)+s.nt)%s.nt] }
	return lerp(get(i), get(i+1), ft)
}

// shellSpec is what buildShell fits the shell to.
type shellSpec struct {
	ax, az     float64
	front      *worldMask
	back       *worldMask
	frontFull  *worldMask
	backFull   *worldMask
	scalp, cl  *cylMap // the scalp, and what the hair clears below it
	thick      float64
	yLo, yHi   float64
	backVolume float64
	// frontVolume is how deep in front the cross-section reaches, as a share of its half-width: the face side of a bob hugs the cheeks.
	frontVolume float64
	outset      float64
	// chin is the face's lowest height, under which locks may reach round to the front.
	chin float64
}

// buildShell lays the hair's outer surface over the scalp: at each height a cross-section as wide as the views' hair to either side, as deep in front as the scalp plus the hair's thickness and behind as round as the hair is wide, never under the scalp or the body plus that thickness; then reads at each angle how far down the views see hair on it.
func buildShell(sp shellSpec) *shell {
	c := newCylMap(sp.ax, sp.az, sp.yLo, sp.yHi, sp.scalp.dy)
	s := &shell{cylMap: c, top: -1, hair: make([]bool, c.nt*c.ny), bottom: make([]float64, c.nt)}
	// The hair over the crown is about as thick as anywhere: what the views show higher, flyaway strands drawn over the top, no clump follows.
	crown := math.Inf(-1)
	for k, ok := range sp.scalp.present {
		if ok {
			crown = max(crown, sp.scalp.y(k/sp.scalp.nt))
		}
	}
	base := func(th, y float64) float64 {
		r := 0.0
		if v, ok := sp.scalp.at(th, y); ok {
			r = v
		}
		if v, ok := sp.cl.at(th, y); ok {
			r = max(r, v)
		}
		return r
	}
	const n = 2.2
	wl, wr := make([]float64, c.ny), make([]float64, c.ny)
	have := make([]bool, c.ny)
	for j := range c.ny {
		y := c.y(j)
		if y > crown+sp.thick {
			continue
		}
		var los, his []float64
		for _, m := range []*worldMask{sp.front, sp.back} {
			if lo, hi, ok := m.rowExtent(y); ok {
				los, his = append(los, lo), append(his, hi)
			}
		}
		if len(los) == 0 {
			continue
		}
		var lo, hi float64
		for k := range los {
			lo += los[k] / float64(len(los))
			hi += his[k] / float64(len(his))
		}
		// The clumps stand proud of the shell by outset, so the shell sits that far inside the silhouette.
		wl[j], wr[j], have[j] = max(sp.ax-lo-sp.outset, 0), max(hi-sp.ax-sp.outset, 0), true
		s.top = j
	}
	// With no row of hair over the scalp, as when the views' hair lies wholly above or below it, there is no shell to lay; the angles' walks below start at the top row.
	if s.top < 0 {
		return s
	}
	// Smooth the widths over a few rows; single rows of the views' paint step.
	smooth := func(v []float64, k int) []float64 {
		out := slices.Clone(v)
		for j := range v {
			if !have[j] {
				continue
			}
			acc, nn := 0.0, 0.0
			for d := -k; d <= k; d++ {
				if jj := j + d; jj >= 0 && jj < len(v) && have[jj] {
					acc += v[jj]
					nn++
				}
			}
			out[j] = acc / nn
		}
		return out
	}
	wl, wr = smooth(wl, 3), smooth(wr, 3)
	// The top rounds over the crown rather than ending in a flat row.
	if s.top >= 0 {
		hb := 1.5 * sp.thick
		for j := range c.ny {
			if d := c.y(s.top) - c.y(j); have[j] && d < hb {
				f := math.Sqrt(max(1-math.Pow(1-d/hb, 2), 0.04))
				wl[j], wr[j] = wl[j]*f, wr[j]*f
			}
		}
	}
	for j := range c.ny {
		if !have[j] {
			continue
		}
		y := c.y(j)
		// In front the hair hugs the scalp, which the max below keeps it over; the cross-section itself only bulges to the sides and behind.
		front := sp.frontVolume * (wl[j] + wr[j]) / 2
		back := max(base(math.Pi, y)+sp.thick, sp.backVolume*(wl[j]+wr[j])/2)
		for i := range c.nt {
			th := c.angle(i)
			sx, cz := math.Sin(th), math.Cos(th)
			a := wr[j]
			if sx < 0 {
				a = wl[j]
			}
			b := front
			if cz < 0 {
				b = back
			}
			// The superellipse |x/a|^n + |z/b|^n = 1 along direction (sx, cz).
			e := 0.0
			if a > 0 && b > 0 {
				e = math.Pow(math.Pow(math.Abs(sx)/a, n)+math.Pow(math.Abs(cz)/b, n), -1/n)
			}
			r := e
			if bb := base(th, y); bb > 0 {
				r = max(r, bb+sp.thick)
			}
			// Over the crown's top the scalp has no rows: the hair there rounds over it as a cap of its thickness.
			if d := y - crown; d > 0 {
				r = max(r, math.Sqrt(max(sp.thick*sp.thick-d*d, 0)))
			}
			c.rho[j*c.nt+i], c.present[j*c.nt+i] = r, true
		}
	}
	// Smooth the shell over angle and height.
	tmp := make([]float64, len(c.rho))
	for range 2 {
		for j := range c.ny {
			for i := range c.nt {
				acc, nn := 0.0, 0.0
				for d := -3; d <= 3; d++ {
					acc += c.rho[j*c.nt+((i+d+c.nt)%c.nt)]
					nn++
				}
				tmp[j*c.nt+i] = acc / nn
			}
		}
		for j := range c.ny {
			for i := range c.nt {
				acc, nn := 0.0, 0.0
				for d := -2; d <= 2; d++ {
					if jj := j + d; jj >= 0 && jj < c.ny && have[jj] {
						acc += tmp[jj*c.nt+i]
						nn++
					}
				}
				if nn > 0 {
					c.rho[j*c.nt+i] = acc / nn
				}
			}
		}
	}
	// Never under the scalp or the body.
	for j := range c.ny {
		if !have[j] {
			continue
		}
		for i := range c.nt {
			if bb := base(c.angle(i), c.y(j)); bb > 0 {
				c.rho[j*c.nt+i] = max(c.rho[j*c.nt+i], bb+0.6*sp.thick)
			}
		}
	}
	// Where the views see hair on the shell: a point facing front is the front view's, facing back the back view's, and at the sides either's; their whole hair, tips and all.
	fo, bo := sp.frontFull, sp.backFull
	for j := range c.ny {
		if !have[j] {
			continue
		}
		for i := range c.nt {
			th := c.angle(i)
			// A little inside the clumps over the shell, so its outermost cells, on the views' outline, read as hair.
			p := c.point(th, c.y(j), 0.94*(c.rho[j*c.nt+i]+sp.outset))
			cz := math.Cos(th)
			var on bool
			switch {
			case math.Abs(cz) < 0.25:
				on = fo.at(p[0], p[1]) || bo.at(p[0], p[1])
			case cz > 0:
				on = fo.at(p[0], p[1])
			default:
				on = bo.at(p[0], p[1])
			}
			s.hair[j*c.nt+i] = on
		}
	}
	// How far down the hair hangs at each angle: from the top through the hair, over gaps no longer than a few millimetres.
	gap := int(math.Ceil(0.006 / c.dy))
	lead := int(math.Ceil(0.03 / c.dy))
	for i := range c.nt {
		// The hair may start a little under the top at this angle, where the other view's crown is higher.
		first := s.top
		for first > s.top-lead && first > 0 && !s.hair[first*c.nt+i] {
			first--
		}
		last, miss := s.top, 0
		if s.hair[first*c.nt+i] {
			last = first
		}
		for j := first; j >= 0; j-- {
			if s.hair[j*c.nt+i] {
				last, miss = j, 0
			} else if miss++; miss > gap {
				break
			}
		}
		s.bottom[i] = c.y(last)
	}
	// Under the chin the hair is no longer broken by the face: cells there reached from the hair hanging from the crown, down or round the head, hang too.
	s.chin = sp.chin
	s.under = slices.Clone(s.bottom)
	reach := make([]bool, c.nt*c.ny)
	lastRow := make([]int, c.nt)
	jChin := min(int(math.Floor((sp.chin-c.y0)/c.dy)), c.ny-1)
	for i := range c.nt {
		lastRow[i] = -1
	}
	for j := jChin; j >= 0; j-- {
		y := c.y(j)
		for i := range c.nt {
			k := j*c.nt + i
			if !s.hair[k] {
				continue
			}
			// Hanging straight down from the crown, or within a gap under a reached cell.
			reach[k] = s.bottom[i] <= y+float64(gap)*c.dy || lastRow[i] >= 0 && lastRow[i]-j <= gap+1
		}
		// Round the head along the row, both ways.
		for range 2 {
			for i := range 2 * c.nt {
				a, b := i%c.nt, (i+1)%c.nt
				if reach[j*c.nt+a] && s.hair[j*c.nt+b] {
					reach[j*c.nt+b] = true
				}
			}
			for i := 2*c.nt - 1; i >= 0; i-- {
				a, b := (i+1)%c.nt, i%c.nt
				if reach[j*c.nt+a] && s.hair[j*c.nt+b] {
					reach[j*c.nt+b] = true
				}
			}
		}
		for i := range c.nt {
			if reach[j*c.nt+i] {
				lastRow[i] = j
				s.under[i] = min(s.under[i], y)
			}
		}
	}
	// Smooth both edges over a couple of degrees.
	for _, e := range [][]float64{s.bottom, s.under} {
		b := slices.Clone(e)
		for i := range c.nt {
			acc := 0.0
			for d := -2; d <= 2; d++ {
				acc += b[(i+d+c.nt)%c.nt]
			}
			e[i] = acc / 5
		}
	}
	return s
}

// tip is a local lowest point of the hair's lower edge round the head: a clump's end.
type tip struct {
	// at is the tip's angle, from and to its span's ends, the highest points of the edge either side of it.
	at, from, to float64
	y            float64
}

// findTips reads the tips along the shell's lower edge: its lowest points with at least prominence metres of edge above them either side before a lower one.
func findTips(s *shell, prominence float64) []tip {
	n := s.nt
	b := s.bottom
	// Start the walk at the edge's highest point, which no tip can be.
	start := 0
	for i := range n {
		if b[i] > b[start] {
			start = i
		}
	}
	at := func(k int) float64 { return b[(start+k)%n] }
	// Candidate tips: strict local minima over a few degrees.
	var cand []int
	for k := 0; k < n; k++ {
		v := at(k)
		lowest := true
		for d := -4; d <= 4 && lowest; d++ {
			if d != 0 && at((k+d+n)%n) < v {
				lowest = false
			}
		}
		if lowest && (len(cand) == 0 || k-cand[len(cand)-1] > 4) {
			cand = append(cand, k)
		}
	}
	// Keep a candidate when the edge rises prominence above it on both sides before reaching a lower point.
	var keep []int
	for _, k := range cand {
		v := at(k)
		rise := func(dir int) bool {
			hi := v
			for d := 1; d < n; d++ {
				w := at(((k+dir*d)%n + n) % n)
				if w < v {
					break
				}
				hi = max(hi, w)
				if hi-v >= prominence {
					return true
				}
			}
			return hi-v >= prominence
		}
		if rise(1) && rise(-1) {
			keep = append(keep, k)
		}
	}
	tips := make([]tip, len(keep))
	for i, k := range keep {
		tips[i] = tip{at: s.angle((start + k) % n), y: at(k)}
	}
	// Each tip's span runs to the edge's highest point between it and its neighbours.
	for i, k := range keep {
		for side, j := range []int{(i - 1 + len(keep)) % len(keep), (i + 1) % len(keep)} {
			a, bk := keep[j], k
			if side == 1 {
				a, bk = k, keep[j]
			}
			if bk <= a {
				bk += n
			}
			best := a
			for q := a; q <= bk; q++ {
				if at(q%n) > at(best%n) {
					best = q
				}
			}
			ang := s.angle((start + best) % n)
			if side == 0 {
				tips[i].from = ang
			} else {
				tips[i].to = ang
			}
		}
		if len(keep) == 1 {
			tips[i].from, tips[i].to = tips[i].at-math.Pi, tips[i].at+math.Pi
		}
	}
	return tips
}
