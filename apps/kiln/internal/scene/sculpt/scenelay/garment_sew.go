package scenelay

import (
	"math"
	"slices"
)

// loop is one closed edge of the cloth: its points, the length up to each and its whole length.
type loop struct {
	pts   []Vec
	cum   []float64
	total float64
}

// sew walks along every edge of the cloth, so that stitches and ornaments know how far along it they are.
func (g *Garment) sew() {
	mid := g.plan.ease + g.plan.thick
	step := .6 * g.cell
	taken := map[[3]int32]bool{}
	key := func(p Vec) [3]int32 { return g.bucket(p) }
	near := func(p Vec) bool {
		k := key(p)
		for x := int32(-1); x <= 1; x++ {
			for y := int32(-1); y <= 1; y++ {
				for z := int32(-1); z <= 1; z++ {
					if taken[[3]int32{k[0] + x, k[1] + y, k[2] + z}] {
						return true
					}
				}
			}
		}
		return false
	}
	for z := 2; z < g.n[2]-3; z++ {
		for y := 2; y < g.n[1]-3; y++ {
			for x := 2; x < g.n[0]-3; x++ {
				i := g.at(x, y, z)
				if math.Abs(float64(g.h[i])-mid) > g.cell || math.Abs(float64(g.e[i])) > g.cell {
					continue
				}
				p, ok := g.onEdge(g.node(x, y, z), mid)
				if !ok || near(p) {
					continue
				}
				l := loop{pts: []Vec{p}}
				from, dir := p, Vec{}
				for range 40_000 {
					t := g.edgeDir(p)
					if dot(t, dir) < 0 {
						t = mul(t, -1)
					}
					q, ok := g.onEdge(add(p, mul(t, step)), mid)
					if !ok || norm(sub(q, p)) < .1*step {
						break
					}
					dir, p = unit(sub(q, p)), q
					if len(l.pts) > 4 && norm(sub(p, from)) < .9*step {
						break
					}
					l.pts = append(l.pts, p)
				}
				for _, q := range l.pts {
					taken[key(q)] = true
				}
				if len(l.pts) < 8 {
					continue
				}
				l.cum = make([]float64, len(l.pts))
				for k := 1; k < len(l.pts); k++ {
					l.cum[k] = l.cum[k-1] + norm(sub(l.pts[k], l.pts[k-1]))
				}
				l.total = l.cum[len(l.cum)-1] + norm(sub(l.pts[len(l.pts)-1], l.pts[0]))
				g.loops = append(g.loops, l)
			}
		}
	}
	g.places = g.placesOf(g.loops)
}

// edgePlaces are the points of a garment's edges by the bucket they lie in, for along, which asks for thousands of buckets a point: ids holds those of bucket (x, y, z), counted from lo, from starts at (z*n[1]+y)*n[0]+x to the next, each its loop<<20 and its number in it, in the order of the loops.
type edgePlaces struct {
	lo, n       [3]int32
	starts, ids []int32
}

func (g *Garment) placesOf(loops []loop) edgePlaces {
	lo, hi := [3]int32{math.MaxInt32, math.MaxInt32, math.MaxInt32}, [3]int32{math.MinInt32, math.MinInt32, math.MinInt32}
	total := 0
	for n := range loops {
		for _, q := range loops[n].pts {
			for k, c := range g.bucket(q) {
				lo[k], hi[k] = min(lo[k], c), max(hi[k], c)
			}
			total++
		}
	}
	if total == 0 {
		return edgePlaces{}
	}
	e := edgePlaces{lo: lo, n: [3]int32{hi[0] - lo[0] + 1, hi[1] - lo[1] + 1, hi[2] - lo[2] + 1}, ids: make([]int32, total)}
	e.starts = make([]int32, int(e.n[0])*int(e.n[1])*int(e.n[2])+1)
	at := func(q Vec) int32 {
		b := g.bucket(q)
		return ((b[2]-lo[2])*e.n[1]+b[1]-lo[1])*e.n[0] + b[0] - lo[0]
	}
	for n := range loops {
		for _, q := range loops[n].pts {
			e.starts[at(q)+1]++
		}
	}
	for i := range len(e.starts) - 1 {
		e.starts[i+1] += e.starts[i]
	}
	next := slices.Clone(e.starts)
	for n := range loops {
		for k, q := range loops[n].pts {
			i := at(q)
			e.ids[next[i]] = int32(n)<<20 | int32(k)
			next[i]++
		}
	}
	return e
}

func (g *Garment) bucket(p Vec) [3]int32 {
	s := 3 * g.cell
	return [3]int32{int32(math.Floor((p[0] - g.org[0]) / s)), int32(math.Floor((p[1] - g.org[1]) / s)), int32(math.Floor((p[2] - g.org[2]) / s))}
}

// rise is the gradient of a at p.
func (g *Garment) rise(a []float32, p Vec) Vec {
	h := .25 * g.cell
	var s Vec
	for k := range 3 {
		u, v := p, p
		u[k] += h
		v[k] -= h
		s[k] = (g.value(a, u) - g.value(a, v)) / (2 * h)
	}
	return s
}

// edgeDir is the direction of the edge at p.
func (g *Garment) edgeDir(p Vec) Vec { return unit(cross(g.rise(g.h, p), g.rise(g.e, p))) }

// onEdge moves p onto the edge of the cloth's face, and reports false when there is none near.
func (g *Garment) onEdge(p Vec, mid float64) (Vec, bool) {
	from := p
	for range 12 {
		h, e := g.value(g.h, p)-mid, g.value(g.e, p)
		if math.Abs(h) < 1e-3*g.cell && math.Abs(e) < 1e-3*g.cell {
			break
		}
		a, b := g.rise(g.h, p), g.rise(g.e, p)
		aa, ab, bb := dot(a, a), dot(a, b), dot(b, b)
		det := aa*bb - ab*ab
		if det < 1e-3*aa*bb || aa < 1e-4 || bb < 1e-4 {
			return p, false
		}
		// The shortest step that brings both to 0.
		u, v := (bb*h-ab*e)/det, (aa*e-ab*h)/det
		p = sub(p, add(mul(a, u), mul(b, v)))
		if norm(sub(p, from)) > 4*g.cell {
			return p, false
		}
	}
	return p, math.Abs(g.value(g.h, p)-mid) < .05*g.cell && math.Abs(g.value(g.e, p)) < .05*g.cell
}

// along is how far down its edge the place of an edge nearest p lies, and how long that edge is, looked for within reach.
func (g *Garment) along(p Vec, reach float64) (at, total float64, ok bool) {
	c := g.bucket(p)
	e := &g.places
	best, near := math.Inf(1), math.Inf(1)
	var n, k int
	rings := int32(math.Ceil(reach/(3*g.cell))) + 1
	for r := int32(0); r <= rings; r++ {
		if best < float64(r-1)*3*g.cell {
			break
		}
		for z := max(-r, e.lo[2]-c[2]); z <= min(r, e.lo[2]+e.n[2]-1-c[2]); z++ {
			for y := max(-r, e.lo[1]-c[1]); y <= min(r, e.lo[1]+e.n[1]-1-c[1]); y++ {
				step := int32(1)
				if max(z, -z) < r && max(y, -y) < r {
					step = 2 * r
				}
				row := ((c[2]+z-e.lo[2])*e.n[1]+c[1]+y-e.lo[1])*e.n[0] + c[0] - e.lo[0]
				for x := -r; x <= r; x += max(step, 1) {
					if b := c[0] + x - e.lo[0]; b < 0 || b >= e.n[0] {
						continue
					}
					for _, id := range e.ids[e.starts[row+x]:e.starts[row+x+1]] {
						l, i := int(id>>20), int(id&(1<<20-1))
						off := sub(p, g.loops[l].pts[i])
						if dot(off, off) > near {
							continue
						}
						if d := norm(off); d < best {
							// A little more than its square, so that no rounding leaves out one as near.
							best, near, n, k = d, d*d*(1+1e-12), l, i
						}
					}
				}
			}
		}
	}
	if math.IsInf(best, 1) {
		return 0, 0, false
	}
	l := &g.loops[n]
	m := len(l.pts)
	at = l.cum[k]
	// Between the two places beside it, whichever p lies beside.
	for _, j := range []int{k - 1, k} {
		a, b := (j+m)%m, (j+1)%m
		ab := sub(l.pts[b], l.pts[a])
		if t := dot(sub(p, l.pts[a]), ab) / max(dot(ab, ab), 1e-18); t >= 0 && t <= 1 {
			at = l.cum[a] + t*norm(ab)
			break
		}
	}
	return at, l.total, true
}

// Seam is how far in from the edge of the sheet it lies on p is, and how far along that.
func (g *Garment) Seam(p Vec) Seam {
	total := 1.0
	if len(g.loops) > 0 {
		total = g.loops[0].total
		for k := range g.loops {
			total = max(total, g.loops[k].total)
		}
	}
	pl, ok := g.find(p)
	if !ok {
		return Seam{Depth: clear, Total: total}
	}
	s := Seam{Depth: g.depth(&pl), Total: total}
	if s.Depth < 12*g.cell {
		if at, all, ok := g.along(p, max(s.Depth, 0)+4*g.cell); ok {
			s.Along, s.Total = at, all
		}
	}
	return s
}

// depth is how far in from the edge of the topmost sheet at pl the place lies.
func (g *Garment) depth(pl *place) float64 {
	p := &g.plan
	h, e, _, lap, over, neck, rim := g.fields(pl)
	out := p.ease + p.thick
	if g.neck != nil && rim > 0 && h > out+.3*p.thick && math.Abs(neck-p.neckGap-p.thick/2) < p.thick {
		// The foot of the collar is sewn on, not hemmed.
		return min(rim, max(p.collar+out-h, 0))
	}
	if g.over != nil && over > -.5*p.thick && h > out+.35*p.thick {
		return over
	}
	if g.lap != nil && lap > -.5*p.thick && h > out+.45*g.lapUp(max(lap, 0)) {
		return min(e, lap)
	}
	return e
}

// stud is a button or a knot: a disc or a ball sewn on at a point, square to normal, and the bars of a knot's loops.
type stud struct {
	at, normal Vec
	size       float64
	bars       [][2]Vec
	// reach is how far from at any of it lies at most.
	reach float64
}

// measure sets s.reach.
func (s *stud) measure() {
	// A disc stands up to .23 of its size off at, and half its size to the sides; a knot is a ball of .4 about a point .2 up.
	s.reach = .61 * s.size
	for _, b := range s.bars {
		for _, end := range b {
			s.reach = max(s.reach, norm(sub(end, s.at))+.16*s.size)
		}
	}
}

// nearStud is the least of d and p's distances from studs. Most places a garment is looked at are far from every button, so one that lies too far off to be nearer is not measured.
func nearStud(studs []stud, p Vec, d float64) float64 {
	for k := range studs {
		s := &studs[k]
		if room := d + s.reach; room > 0 {
			if q := sub(p, s.at); dot(q, q) > room*room {
				continue
			}
		}
		d = min(d, s.dist(p))
	}
	return d
}

func (s *stud) dist(p Vec) float64 {
	q := sub(p, s.at)
	if s.bars == nil {
		up := dot(q, s.normal)
		r := .09 * s.size
		side := norm(sub(q, mul(s.normal, up)))
		a, b := side-s.size/2+r, math.Abs(up-.06*s.size)-.17*s.size+r
		return min(max(a, b), 0) + math.Hypot(max(a, 0), max(b, 0)) - r
	}
	d := norm(sub(q, mul(s.normal, .2*s.size))) - .4*s.size
	for _, b := range s.bars {
		ab := sub(b[1], b[0])
		t := clamp01(dot(sub(p, b[0]), ab) / max(dot(ab, ab), 1e-18))
		d = min(d, norm(sub(p, lerp(b[0], b[1], t)))-.15*s.size)
	}
	return d
}

func (s *stud) box() (lo, hi Vec) {
	r := 2.6 * s.size
	if s.bars == nil {
		r = .6 * s.size
	}
	return sub(s.at, Vec{r, r, r}), add(s.at, Vec{r, r, r})
}

// face is the place of the cloth's front over (x, y), and the direction it faces.
func (g *Garment) face(x, y, sign float64) (at, normal Vec, ok bool) {
	z := g.hi[2] + g.cell
	if sign < 0 {
		z = g.lo[2] - g.cell
	}
	p := Vec{x, y, z}
	far := math.Abs(z - g.plan.c[2])
	t := 0.0
	for range 400 {
		at = Vec{x, y, z - sign*t}
		d := g.Dist(at)
		if d < 1e-4*g.plan.half {
			break
		}
		if t += max(.6*d, 2e-4*g.plan.half); t > far {
			return p, Vec{}, false
		}
	}
	h := .5 * g.cell
	for k := range 3 {
		u, v := at, at
		u[k] += h
		v[k] -= h
		normal[k] = g.Dist(u) - g.Dist(v)
	}
	return at, unit(normal), true
}

// button sews the buttons on down the front.
func (g *Garment) button() {
	p := &g.plan
	if p.buttons == 0 || p.style.low {
		return
	}
	top, low := min(p.v, p.throat)-.9*p.buttonSize, p.hem+max(p.corner, .1*(p.throat-p.hem))+p.buttonSize
	if p.name != "waistcoat" && p.waist > low && p.hem < p.waist {
		// A long front is buttoned to a little below the waist.
		low = max(low, p.waist-.16*p.tall)
	}
	if p.name == "cape" {
		top, low = p.throat-.5*p.buttonSize, p.throat-.5*p.buttonSize
	}
	var studs []stud
	sides := []float64{1}
	inset := 0.0
	if p.style.front == "open" && p.name != "cape" {
		inset = p.open/2 + .5*p.buttonSize + .12*p.half
		if p.knots {
			sides = []float64{1, -1}
		}
	}
	for k := range p.buttons {
		y := top
		if p.buttons > 1 {
			y = top + (low-top)*float64(k)/float64(p.buttons-1)
		} else if p.name != "cape" {
			y = (top + low) / 2
		}
		for _, side := range sides {
			x := p.c[0] + side*inset
			if p.style.front == "crossed" {
				// Along the edge that crosses over, past the breast.
				x = p.c[0] + smax((y-p.v)*p.lean()*1.15, -.74*p.half, .3*p.half) + .1*p.half
			}
			at, n, ok := g.face(x, y, 1)
			if !ok {
				continue
			}
			s := stud{at: at, normal: n, size: p.buttonSize}
			if p.knots {
				s.bars = [][2]Vec{}
				for _, way := range []float64{-1, 1} {
					if inset > 0 && way == -side {
						continue
					}
					last := at
					for j := 1; j <= 3; j++ {
						q, m, ok := g.face(x+way*.65*float64(j)*p.buttonSize, y, 1)
						if !ok || norm(sub(q, last)) > 1.3*p.buttonSize {
							break
						}
						q = add(q, mul(m, .04*p.buttonSize))
						s.bars = append(s.bars, [2]Vec{last, q})
						last = q
					}
				}
			}
			s.measure()
			studs = append(studs, s)
		}
	}
	g.studs = studs
}

// Patch is a place on a garment that an ornament fills: the buttons themselves, a round one on the back or the chest, or the band along the hem.
type Patch struct {
	g *Garment
	// at is the middle of a round one, with its plane's axes u and v, and r its radius; from is where a band along the hem starts, and width how wide the ornament's run is.
	kind        int
	at, n, u, v Vec
	r, width    float64
	from        float64
}

const (
	patchStuds = iota
	patchRound
	patchHem
)

// Studs are the garment's buttons, nil without any.
func (g *Garment) Studs() *Patch {
	if len(g.studs) == 0 {
		return nil
	}
	return &Patch{g: g, kind: patchStuds, at: g.studs[0].at}
}

// Round is the round ornament on the back or the chest, size of its radius wide, and its run in from the rim.
func (g *Garment) Round(back bool, part, run float64) (*Patch, error) {
	p := &g.plan
	key, sign := "chest", 1.0
	if back {
		key, sign = "back", -1
	}
	x := p.c[0]
	y := p.waist + .55*(p.sideAt-p.waist)
	if p.style.low {
		y = p.top - .5*(p.top-p.hem)
	}
	if !back && p.style.front != "closed" {
		// An open front has no middle: it sits on the wearer's left breast.
		x += p.open/2 + .55*p.half
		y = p.v
	}
	at, n, ok := g.face(x, y, sign)
	if !ok {
		return nil, &Error{Key: key, Index: -1, Msg: "there is no cloth there for an ornament", Fix: "drop " + key + ", or close the garment"}
	}
	r := p.emblem / 2
	if !back {
		r *= .62
	}
	u := unit(cross(Vec{0, 1, 0}, n))
	return &Patch{g: g, kind: patchRound, at: at, n: n, u: u, v: cross(n, u), r: r * part, width: r * part * run}, nil
}

// Hem is the band along the hem, width wide and from up from its edge.
func (g *Garment) Hem(from, width float64) *Patch {
	at := g.plan.c
	if len(g.loops) > 0 {
		at = g.loops[0].pts[0]
		for _, q := range g.loops[0].pts {
			if q[1] < at[1] {
				at = q
			}
		}
	}
	return &Patch{g: g, kind: patchHem, at: at, from: from, width: width}
}

// HemWidth is how wide a band along the hem comes out when nothing says.
func (g *Garment) HemWidth() float64 { return min(.3*g.plan.half, .25*(g.plan.throat-g.plan.hem)) }

func (c *Patch) On(g *Garment) *Patch {
	out := *c
	out.g = g
	return &out
}

func (c *Patch) At() Vec { return c.at }

// Width is how wide the ornament's run is.
func (c *Patch) Width() float64 { return c.width }

func (c *Patch) Dist(p Vec) float64 { return c.Under(p, math.Inf(1)) }

func (c *Patch) Under(p Vec, lose float64) float64 {
	if c.kind == patchStuds {
		return nearStud(c.g.studs, p, math.Inf(1))
	}
	d := c.g.Under(p, lose)
	if d > lose {
		return d
	}
	return max(d, -c.Seam(p).Depth)
}

func (c *Patch) Interval(p Vec, r float64) (lo, hi float64) {
	if c.kind == patchStuds {
		d := c.Dist(p)
		return d - r, d + r
	}
	lo, hi = c.g.Interval(p, r)
	return lo, max(hi, clear)
}

func (c *Patch) Bounds() (lo, hi Vec) {
	switch c.kind {
	case patchRound:
		r := Vec{1.2 * c.r, 1.2 * c.r, 1.2 * c.r}
		return sub(c.at, r), add(c.at, r)
	case patchStuds:
		lo, hi = c.g.studs[0].box()
		for k := range c.g.studs {
			l, h := c.g.studs[k].box()
			for j := range 3 {
				lo[j], hi[j] = min(lo[j], l[j]), max(hi[j], h[j])
			}
		}
		return lo, hi
	}
	return c.g.Bounds()
}

func (c *Patch) Thickness() float64      { return c.g.plan.thick }
func (c *Patch) Thickened(float64) Layer { return c }
func (c *Patch) Over(Solid) Layer        { return c }
func (c *Patch) Ground(p Vec) Vec        { return p }
func (c *Patch) Fine(Vec, float64) Fine  { return Fine{} }

func (c *Patch) Seam(p Vec) Seam {
	if c.kind == patchHem {
		s := c.g.Seam(p)
		s.Depth = -clear
		if pl, ok := c.g.find(p); ok {
			s.Depth = c.g.read(c.g.hem, &pl) - c.from
		}
		return s
	}
	q := sub(p, c.at)
	round := 2 * math.Pi * (c.r - c.width/2)
	s := Seam{Depth: c.r - norm(q), Total: round, Along: round * (.5 + math.Atan2(dot(q, c.u), dot(q, c.v))/(2*math.Pi))}
	if dot(q, c.n) < -.6*c.r {
		s.Depth = -clear
	}
	return s
}
