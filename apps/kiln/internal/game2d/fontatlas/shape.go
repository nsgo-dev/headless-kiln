package fontatlas

import (
	"math"
	"slices"
)

// The geometry below follows Viktor Chlumsky's msdfgen (MIT): edge segments with signed and pseudo distances, the simple edge colouring and the legacy clash correction. Shapes are in em units with Y up, oriented so that the signed distance is positive inside.

type vec struct{ x, y float64 }

func (a vec) add(b vec) vec         { return vec{a.x + b.x, a.y + b.y} }
func (a vec) sub(b vec) vec         { return vec{a.x - b.x, a.y - b.y} }
func (a vec) mul(s float64) vec     { return vec{a.x * s, a.y * s} }
func (a vec) dot(b vec) float64     { return a.x*b.x + a.y*b.y }
func (a vec) cross(b vec) float64   { return a.x*b.y - a.y*b.x }
func (a vec) length() float64       { return math.Hypot(a.x, a.y) }
func mix(a, b vec, t float64) vec   { return vec{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t} }
func (a vec) isZero() bool          { return a.x == 0 && a.y == 0 }
func nonZeroSign(v float64) float64 { return float64(2*boolInt(v > 0) - 1) }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (a vec) normalize() vec {
	l := a.length()
	if l == 0 {
		return vec{0, 1}
	}
	return vec{a.x / l, a.y / l}
}

// orthonormal is the unit normal on the right of a, which points inside for the clockwise outer contours of a positive-inside shape.
func (a vec) orthonormal() vec {
	l := a.length()
	if l == 0 {
		return vec{0, -1}
	}
	return vec{a.y / l, -a.x / l}
}

// edgeColor is the set of MSDF channels an edge contributes to.
type edgeColor uint8

const (
	colorBlack   edgeColor = 0
	colorRed     edgeColor = 1
	colorGreen   edgeColor = 2
	colorYellow  edgeColor = 3
	colorBlue    edgeColor = 4
	colorMagenta edgeColor = 5
	colorCyan    edgeColor = 6
	colorWhite   edgeColor = 7
)

// signedDist orders candidate edges: the smaller absolute distance wins, and on a tie the edge met more orthogonally (smaller dot) wins.
type signedDist struct{ dist, dot float64 }

func (a signedDist) less(b signedDist) bool {
	da, db := math.Abs(a.dist), math.Abs(b.dist)
	return da < db || (da == db && a.dot < b.dot)
}

var farDist = signedDist{dist: -math.MaxFloat64 / 2, dot: 1}

// edge is a line (order 1), quadratic (order 2) or cubic (order 3) Bezier segment.
type edge struct {
	order int
	p     [4]vec
	color edgeColor
}

func (e *edge) end() vec { return e.p[e.order] }

func (e *edge) point(t float64) vec {
	switch e.order {
	case 1:
		return mix(e.p[0], e.p[1], t)
	case 2:
		return mix(mix(e.p[0], e.p[1], t), mix(e.p[1], e.p[2], t), t)
	default:
		p12 := mix(e.p[1], e.p[2], t)
		return mix(mix(mix(e.p[0], e.p[1], t), p12, t), mix(p12, mix(e.p[2], e.p[3], t), t), t)
	}
}

func (e *edge) direction(t float64) vec {
	switch e.order {
	case 1:
		return e.p[1].sub(e.p[0])
	case 2:
		d := mix(e.p[1].sub(e.p[0]), e.p[2].sub(e.p[1]), t)
		if d.isZero() {
			return e.p[2].sub(e.p[0])
		}
		return d
	default:
		d := mix(mix(e.p[1].sub(e.p[0]), e.p[2].sub(e.p[1]), t), mix(e.p[2].sub(e.p[1]), e.p[3].sub(e.p[2]), t), t)
		if d.isZero() {
			if t == 0 {
				return e.p[2].sub(e.p[0])
			}
			if t == 1 {
				return e.p[3].sub(e.p[1])
			}
		}
		return d
	}
}

// signedDistance returns the true signed distance from o to the edge and the curve parameter of the nearest point, which lies outside [0, 1] when the nearest point is an endpoint the edge would extend past.
func (e *edge) signedDistance(o vec) (signedDist, float64) {
	switch e.order {
	case 1:
		aq := o.sub(e.p[0])
		ab := e.p[1].sub(e.p[0])
		param := aq.dot(ab) / ab.dot(ab)
		eq := e.p[0]
		if param > 0.5 {
			eq = e.p[1]
		}
		eq = eq.sub(o)
		endpoint := eq.length()
		if param > 0 && param < 1 {
			ortho := ab.orthonormal().dot(aq)
			if math.Abs(ortho) < endpoint {
				return signedDist{ortho, 0}, param
			}
		}
		return signedDist{nonZeroSign(aq.cross(ab)) * endpoint, math.Abs(ab.normalize().dot(eq.normalize()))}, param
	case 2:
		return e.quadDistance(o)
	default:
		return e.cubicDistance(o)
	}
}

func (e *edge) quadDistance(o vec) (signedDist, float64) {
	p0, p1, p2 := e.p[0], e.p[1], e.p[2]
	qa := p0.sub(o)
	ab := p1.sub(p0)
	br := p2.sub(p1).sub(ab)
	a := br.dot(br)
	b := 3 * ab.dot(br)
	c := 2*ab.dot(ab) + qa.dot(br)
	d := qa.dot(ab)
	var t [3]float64
	n := solveCubic(&t, a, b, c, d)

	epDir := e.direction(0)
	minDistance := nonZeroSign(epDir.cross(qa)) * qa.length()
	param := -qa.dot(epDir) / epDir.dot(epDir)
	{
		epDir = e.direction(1)
		p2o := p2.sub(o)
		if dist := p2o.length(); dist < math.Abs(minDistance) {
			minDistance = nonZeroSign(epDir.cross(p2o)) * dist
			param = o.sub(p1).dot(epDir) / epDir.dot(epDir)
		}
	}
	for i := range n {
		if t[i] > 0 && t[i] < 1 {
			qe := qa.add(ab.mul(2 * t[i])).add(br.mul(t[i] * t[i]))
			if dist := qe.length(); dist <= math.Abs(minDistance) {
				minDistance = nonZeroSign(ab.add(br.mul(t[i])).cross(qe)) * dist
				param = t[i]
			}
		}
	}
	return e.finishDistance(o, minDistance, param)
}

const (
	cubicSearchStarts = 4
	cubicSearchSteps  = 4
)

func (e *edge) cubicDistance(o vec) (signedDist, float64) {
	p0, p1, p2, p3 := e.p[0], e.p[1], e.p[2], e.p[3]
	qa := p0.sub(o)
	ab := p1.sub(p0)
	br := p2.sub(p1).sub(ab)
	as := p3.sub(p2).sub(p2.sub(p1)).sub(br)

	epDir := e.direction(0)
	minDistance := nonZeroSign(epDir.cross(qa)) * qa.length()
	param := -qa.dot(epDir) / epDir.dot(epDir)
	{
		epDir = e.direction(1)
		p3o := p3.sub(o)
		if dist := p3o.length(); dist < math.Abs(minDistance) {
			minDistance = nonZeroSign(epDir.cross(p3o)) * dist
			param = epDir.sub(p3o).dot(epDir) / epDir.dot(epDir)
		}
	}
	at := func(t float64) (qe, d1, d2 vec) {
		qe = qa.add(ab.mul(3 * t)).add(br.mul(3 * t * t)).add(as.mul(t * t * t))
		d1 = ab.mul(3).add(br.mul(6 * t)).add(as.mul(3 * t * t))
		d2 = br.mul(6).add(as.mul(6 * t))
		return
	}
	for i := 0; i <= cubicSearchStarts; i++ {
		t := float64(i) / cubicSearchStarts
		qe, d1, d2 := at(t)
		improved := t - qe.dot(d1)/(d1.dot(d1)+qe.dot(d2))
		if !(improved > 0 && improved < 1) {
			continue
		}
		for step := cubicSearchSteps; ; {
			t = improved
			qe, d1, d2 = at(t)
			step--
			if step == 0 {
				break
			}
			improved = t - qe.dot(d1)/(d1.dot(d1)+qe.dot(d2))
			if !(improved > 0 && improved < 1) {
				break
			}
		}
		if dist := qe.length(); dist < math.Abs(minDistance) {
			minDistance = nonZeroSign(d1.cross(qe)) * dist
			param = t
		}
	}
	return e.finishDistance(o, minDistance, param)
}

func (e *edge) finishDistance(o vec, minDistance, param float64) (signedDist, float64) {
	if param >= 0 && param <= 1 {
		return signedDist{minDistance, 0}, param
	}
	if param < 0.5 {
		return signedDist{minDistance, math.Abs(e.direction(0).normalize().dot(e.p[0].sub(o).normalize()))}, param
	}
	return signedDist{minDistance, math.Abs(e.direction(1).normalize().dot(e.end().sub(o).normalize()))}, param
}

// toPseudo replaces an endpoint distance by the distance to the edge's tangent line extended past that endpoint, which keeps corners sharp in each channel.
func (e *edge) toPseudo(d *signedDist, o vec, param float64) {
	switch {
	case param < 0:
		dir := e.direction(0).normalize()
		aq := o.sub(e.p[0])
		if aq.dot(dir) < 0 {
			if pd := aq.cross(dir); math.Abs(pd) <= math.Abs(d.dist) {
				*d = signedDist{pd, 0}
			}
		}
	case param > 1:
		dir := e.direction(1).normalize()
		bq := o.sub(e.end())
		if bq.dot(dir) > 0 {
			if pd := bq.cross(dir); math.Abs(pd) <= math.Abs(d.dist) {
				*d = signedDist{pd, 0}
			}
		}
	}
}

// splitAt splits the edge at t by de Casteljau subdivision.
func (e *edge) splitAt(t float64) (edge, edge) {
	a, b := edge{order: e.order, color: e.color}, edge{order: e.order, color: e.color}
	switch e.order {
	case 1:
		m := e.point(t)
		a.p[0], a.p[1] = e.p[0], m
		b.p[0], b.p[1] = m, e.p[1]
	case 2:
		p01, p12 := mix(e.p[0], e.p[1], t), mix(e.p[1], e.p[2], t)
		m := mix(p01, p12, t)
		a.p[0], a.p[1], a.p[2] = e.p[0], p01, m
		b.p[0], b.p[1], b.p[2] = m, p12, e.p[2]
	default:
		p01, p12, p23 := mix(e.p[0], e.p[1], t), mix(e.p[1], e.p[2], t), mix(e.p[2], e.p[3], t)
		p012, p123 := mix(p01, p12, t), mix(p12, p23, t)
		m := mix(p012, p123, t)
		a.p[0], a.p[1], a.p[2], a.p[3] = e.p[0], p01, p012, m
		b.p[0], b.p[1], b.p[2], b.p[3] = m, p123, p23, e.p[3]
	}
	return a, b
}

func (e *edge) splitThirds() [3]edge {
	first, rest := e.splitAt(1.0 / 3)
	second, third := rest.splitAt(0.5)
	return [3]edge{first, second, third}
}

func (e *edge) reverse() {
	slices.Reverse(e.p[:e.order+1])
}

// extendBounds grows b by the exact extent of the edge, using the roots of its derivative for curves.
func (e *edge) extendBounds(b *bounds) {
	b.add(e.p[0])
	b.add(e.end())
	var ts []float64
	switch e.order {
	case 2:
		for _, ax := range [2]func(vec) float64{func(v vec) float64 { return v.x }, func(v vec) float64 { return v.y }} {
			den := ax(e.p[0]) - 2*ax(e.p[1]) + ax(e.p[2])
			if den != 0 {
				ts = append(ts, (ax(e.p[0])-ax(e.p[1]))/den)
			}
		}
	case 3:
		for _, ax := range [2]func(vec) float64{func(v vec) float64 { return v.x }, func(v vec) float64 { return v.y }} {
			a0 := ax(e.p[1]) - ax(e.p[0])
			a1 := 2 * (ax(e.p[2]) - ax(e.p[1]) - a0)
			a2 := ax(e.p[3]) - 3*ax(e.p[2]) + 3*ax(e.p[1]) - ax(e.p[0])
			var r [2]float64
			n := solveQuadratic(&r, a2, a1, a0)
			ts = append(ts, r[:max(n, 0)]...)
		}
	}
	for _, t := range ts {
		if t > 0 && t < 1 {
			b.add(e.point(t))
		}
	}
}

type bounds struct{ l, b, r, t float64 }

func emptyBounds() bounds {
	return bounds{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
}

func (bb *bounds) add(p vec) {
	bb.l, bb.b = min(bb.l, p.x), min(bb.b, p.y)
	bb.r, bb.t = max(bb.r, p.x), max(bb.t, p.y)
}

func (bb bounds) empty() bool { return bb.l > bb.r }

type contour struct{ edges []edge }

// shape is a glyph outline in em units, Y up.
type shape struct{ contours []contour }

func (s *shape) bounds() bounds {
	b := emptyBounds()
	for ci := range s.contours {
		for ei := range s.contours[ci].edges {
			s.contours[ci].edges[ei].extendBounds(&b)
		}
	}
	return b
}

const flattenSteps = 32

// polyline appends the contour flattened into points, without repeating the closing point.
func (c *contour) polyline(dst []vec) []vec {
	for ei := range c.edges {
		e := &c.edges[ei]
		if e.order == 1 {
			dst = append(dst, e.p[0])
			continue
		}
		for i := range flattenSteps {
			dst = append(dst, e.point(float64(i)/flattenSteps))
		}
	}
	return dst
}

// signedArea is positive for counter-clockwise contours.
func signedArea(poly []vec) float64 {
	area := 0.0
	for i := range poly {
		a, b := poly[i], poly[(i+1)%len(poly)]
		area += a.x*b.y - b.x*a.y
	}
	return area / 2
}

// orient reverses every contour when the outline as a whole runs counter-clockwise (CFF fonts, or TrueType fonts drawn the PostScript way), so that the distances come out positive inside.
func (s *shape) orient() {
	total := 0.0
	var poly []vec
	for ci := range s.contours {
		poly = s.contours[ci].polyline(poly[:0])
		total += signedArea(poly)
	}
	if total <= 0 {
		return
	}
	for ci := range s.contours {
		edges := s.contours[ci].edges
		slices.Reverse(edges)
		for ei := range edges {
			edges[ei].reverse()
		}
	}
}

// crossing is where a flattened contour crosses a scanline, with +1 for an upward and -1 for a downward crossing.
type crossing struct {
	x   float64
	dir int
}

// filler answers the nonzero point-in-shape test from flattened contours, the reference the distance signs are corrected against.
type filler struct{ polys [][]vec }

func newFiller(s *shape) *filler {
	f := &filler{}
	for ci := range s.contours {
		if p := s.contours[ci].polyline(nil); len(p) >= 2 {
			f.polys = append(f.polys, p)
		}
	}
	return f
}

func (f *filler) row(y float64, dst []crossing) []crossing {
	dst = dst[:0]
	for _, poly := range f.polys {
		for i := range poly {
			a, b := poly[i], poly[(i+1)%len(poly)]
			if (a.y <= y && y < b.y) || (b.y <= y && y < a.y) {
				x := a.x + (y-a.y)/(b.y-a.y)*(b.x-a.x)
				dir := 1
				if b.y < a.y {
					dir = -1
				}
				dst = append(dst, crossing{x, dir})
			}
		}
	}
	slices.SortFunc(dst, func(p, q crossing) int {
		switch {
		case p.x < q.x:
			return -1
		case p.x > q.x:
			return 1
		}
		return p.dir - q.dir
	})
	return dst
}

func filledAt(row []crossing, x float64) bool {
	w := 0
	for _, c := range row {
		if c.x >= x {
			break
		}
		w += c.dir
	}
	return w != 0
}

// isCorner reports whether two unit directions meet at a corner: they turn back, or turn by more than the angle whose sine is crossThreshold.
func isCorner(a, b vec, crossThreshold float64) bool {
	return a.dot(b) <= 0 || math.Abs(a.cross(b)) > crossThreshold
}

// colorSeed is the deterministic state of msdfgen's colour choices.
type colorSeed uint64

func (s *colorSeed) switchColor(c *edgeColor) {
	if *c == colorBlack || *c == colorWhite {
		start := [3]edgeColor{colorCyan, colorMagenta, colorYellow}
		*c = start[*s%3]
		*s /= 3
		return
	}
	shifted := int(*c) << (1 + (*s & 1))
	*c = edgeColor((shifted | shifted>>3) & int(colorWhite))
	*s >>= 1
}

func (s *colorSeed) switchColorBanned(c *edgeColor, banned edgeColor) {
	combined := *c & banned
	if combined == colorRed || combined == colorGreen || combined == colorBlue {
		*c = combined ^ colorWhite
		return
	}
	s.switchColor(c)
}

// angleThreshold is msdfgen's default: directions turning by more than about 8 degrees start a new colour.
const angleThreshold = 3.0

// colorEdges is msdfgen's edgeColoringSimple: edges between two corners share a colour, colours switch at every corner so that the two edges meeting there have different colours (and so at least one channel each), and a smooth contour stays white.
func (s *shape) colorEdges() {
	crossThreshold := math.Sin(angleThreshold)
	var seed colorSeed
	for ci := range s.contours {
		c := &s.contours[ci]
		if len(c.edges) == 0 {
			continue
		}
		var corners []int
		prev := c.edges[len(c.edges)-1].direction(1)
		for i := range c.edges {
			if isCorner(prev.normalize(), c.edges[i].direction(0).normalize(), crossThreshold) {
				corners = append(corners, i)
			}
			prev = c.edges[i].direction(1)
		}
		switch len(corners) {
		case 0:
			for i := range c.edges {
				c.edges[i].color = colorWhite
			}
		case 1:
			// A teardrop: spread three colours along the contour so the single corner still separates two of them.
			colors := [3]edgeColor{colorWhite, colorWhite, colorWhite}
			seed.switchColor(&colors[0])
			colors[2] = colors[0]
			seed.switchColor(&colors[2])
			corner := corners[0]
			if m := len(c.edges); m >= 3 {
				for i := range m {
					c.edges[(corner+i)%m].color = colors[1+int(3+2.875*float64(i)/float64(m-1)-1.4375+0.5)-3]
				}
			} else {
				var parts []edge
				for _, e := range c.edges {
					th := e.splitThirds()
					parts = append(parts, th[:]...)
				}
				if len(c.edges) == 1 {
					for i := range parts {
						parts[i].color = colors[i]
					}
				} else {
					// Two edges: start the colour run at the corner.
					if corner == 1 {
						parts = append(parts[3:], parts[:3]...)
					}
					for i := range parts {
						parts[i].color = colors[i/2]
					}
				}
				c.edges = parts
			}
		default:
			m := len(c.edges)
			start := corners[0]
			spline := 0
			color := colorWhite
			seed.switchColor(&color)
			initial := color
			for i := range m {
				index := (start + i) % m
				if spline+1 < len(corners) && corners[spline+1] == index {
					spline++
					banned := colorBlack
					if spline == len(corners)-1 {
						banned = initial
					}
					seed.switchColorBanned(&color, banned)
				}
				c.edges[index].color = color
			}
		}
	}
}

// solveQuadratic solves a*x^2 + b*x + c = 0, returning -1 for infinitely many solutions.
func solveQuadratic(x *[2]float64, a, b, c float64) int {
	if a == 0 || math.Abs(b) > 1e12*math.Abs(a) {
		if b == 0 {
			if c == 0 {
				return -1
			}
			return 0
		}
		x[0] = -c / b
		return 1
	}
	dscr := b*b - 4*a*c
	switch {
	case dscr > 0:
		dscr = math.Sqrt(dscr)
		x[0] = (-b + dscr) / (2 * a)
		x[1] = (-b - dscr) / (2 * a)
		return 2
	case dscr == 0:
		x[0] = -b / (2 * a)
		return 1
	}
	return 0
}

func solveCubicNormed(x *[3]float64, a, b, c float64) int {
	a2 := a * a
	q := (a2 - 3*b) / 9
	r := (a*(2*a2-9*b) + 27*c) / 54
	r2, q3 := r*r, q*q*q
	a /= 3
	if r2 < q3 {
		t := math.Acos(max(-1, min(1, r/math.Sqrt(q3))))
		q = -2 * math.Sqrt(q)
		x[0] = q*math.Cos(t/3) - a
		x[1] = q*math.Cos((t+2*math.Pi)/3) - a
		x[2] = q*math.Cos((t-2*math.Pi)/3) - a
		return 3
	}
	u := math.Cbrt(math.Abs(r) + math.Sqrt(r2-q3))
	if r >= 0 {
		u = -u
	}
	v := 0.0
	if u != 0 {
		v = q / u
	}
	x[0] = (u + v) - a
	if u == v || math.Abs(u-v) < 1e-12*math.Abs(u+v) {
		x[1] = -0.5*(u+v) - a
		return 2
	}
	return 1
}

// solveCubic solves a*x^3 + b*x^2 + c*x + d = 0, falling back to the quadratic when a is negligible.
func solveCubic(x *[3]float64, a, b, c, d float64) int {
	if a != 0 {
		if bn := b / a; math.Abs(bn) < 1e6 {
			return solveCubicNormed(x, bn, c/a, d/a)
		}
	}
	var q [2]float64
	n := solveQuadratic(&q, b, c, d)
	x[0], x[1] = q[0], q[1]
	return max(n, 0)
}
