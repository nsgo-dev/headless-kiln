package strokes

import (
	"math"
)

// modCtx is what a modifier sees of the frame it evaluates: the output frame, the layer's own time after Time Offset, the keyframe shown and the file's armature (nil for none).
type modCtx struct {
	doc   *Doc
	frame int
	t     float64
	key   int
	rig   *rig
}

func (m *Modifier) factor(def float64) float64 {
	if m.Factor != nil {
		return *m.Factor
	}
	return def
}

func (m *Modifier) apply(ss []estroke, c modCtx) []estroke {
	switch m.Type {
	case ModBuild:
		return m.build(ss, c)
	case ModArmature:
		// The armature poses on the file's frames, as Blender's does on the scene's, so a time modifier changes the drawings a layer shows but not the pose bending them.
		if c.rig != nil {
			c.rig.deform(ss, float64(c.frame))
		}
	case ModThickness:
		f := m.factor(1)
		for i := range ss {
			if m.Thickness > 0 {
				ss[i].thickness = m.Thickness
			}
			ss[i].thickness *= f
		}
	case ModNoise:
		m.noise(ss, c)
	case ModOffset:
		m.offset(ss, c)
	case ModSmooth:
		f, steps := m.factor(0.5), max(1, m.Steps)
		for i := range ss {
			for range steps {
				ss[i].pts = smooth(ss[i].pts, f, ss[i].cyclic)
			}
		}
	case ModSubdivide:
		for i := range ss {
			for range max(1, m.Level) {
				ss[i].pts = subdivide(ss[i].pts, ss[i].cyclic, m.Mode == "smooth")
			}
		}
	case ModSimplify:
		tol := m.Distance
		if tol == 0 {
			tol = 1
		}
		for i := range ss {
			ss[i].pts = simplify(ss[i].pts, tol)
		}
	case ModTint:
		tint, f := mustColor(m.Color, ""), m.factor(0.5)
		k := f * tint.A
		mix := func(c RGBA) RGBA {
			return RGBA{lerp(c.R, tint.R, k), lerp(c.G, tint.G, k), lerp(c.B, tint.B, k), c.A}
		}
		for i := range ss {
			if m.Target != "fill" {
				ss[i].color = mix(ss[i].color)
				for j := range ss[i].pts {
					ss[i].pts[j].vc = mix(ss[i].pts[j].vc)
				}
			}
			if m.Target != "stroke" {
				ss[i].fill = mix(ss[i].fill)
			}
		}
	case ModOpacity:
		f := m.factor(1)
		for i := range ss {
			if m.Target != "fill" {
				for j := range ss[i].pts {
					ss[i].pts[j].strength = math.Min(1, ss[i].pts[j].strength*f)
				}
			}
			if m.Target != "stroke" {
				ss[i].fill.A = math.Min(1, ss[i].fill.A*f)
			}
		}
	}
	return ss
}

// arcLengths returns the cumulative length at each point, closing the loop for a cyclic stroke (one more entry), and the total.
func arcLengths(pts []vpoint, cyclic bool) ([]float64, float64) {
	n := len(pts)
	if cyclic && n > 1 {
		n++
	}
	s := make([]float64, n)
	for i := 1; i < n; i++ {
		a, b := pts[i-1], pts[i%len(pts)]
		s[i] = s[i-1] + math.Hypot(b.x-a.x, b.y-a.y)
	}
	if n == 0 {
		return s, 0
	}
	return s, s[n-1]
}

// cut returns the part of the stroke between arc lengths from and to, opening a cyclic stroke at its first point.
func cut(e estroke, from, to float64) estroke {
	pts := e.pts
	if e.cyclic && len(pts) > 1 {
		pts = append(append([]vpoint(nil), pts...), pts[0])
	}
	s, total := arcLengths(pts, false)
	if from <= 0 && to >= total {
		return e
	}
	at := func(d float64) vpoint {
		for i := 1; i < len(pts); i++ {
			if d <= s[i] {
				seg := s[i] - s[i-1]
				if seg <= 0 {
					return pts[i]
				}
				return lerpPoint(pts[i-1], pts[i], (d-s[i-1])/seg)
			}
		}
		return pts[len(pts)-1]
	}
	out := []vpoint{at(from)}
	for i := range pts {
		if s[i] > from && s[i] < to {
			out = append(out, pts[i])
		}
	}
	out = append(out, at(to))
	e.pts, e.cyclic = out, false
	return e
}

// build is Grease Pencil's Build modifier: strokes drawn on (grow), erased from their start (shrink) or faded out over length frames after delay frames from the keyframe shown, one after another (sequential, by length) or all at once (concurrent).
func (m *Modifier) build(ss []estroke, c modCtx) []estroke {
	length := m.Length
	if length == 0 {
		length = 8
	}
	from := c.key
	if m.StartFrame > 0 {
		from = m.StartFrame
	}
	p := math.Max(0, math.Min(1, (c.t-float64(from)-m.Delay)/length))
	lens := make([]float64, len(ss))
	total := 0.0
	for i := range ss {
		_, lens[i] = arcLengths(ss[i].pts, ss[i].cyclic)
		total += lens[i]
	}
	// local is the stroke's own progress in [0, 1].
	cum := 0.0
	local := make([]float64, len(ss))
	for i := range ss {
		switch {
		case m.Mode == "concurrent":
			local[i] = p
		case lens[i] == 0 || total == 0:
			if p*total >= cum && p > 0 {
				local[i] = 1
			}
		default:
			local[i] = math.Max(0, math.Min(1, (p*total-cum)/lens[i]))
		}
		cum += lens[i]
	}
	out := ss[:0:0]
	for i, e := range ss {
		q := local[i]
		switch m.Transition {
		case "shrink":
			if q >= 1 {
				continue
			}
			if q > 0 {
				e = cut(e, q*lens[i], lens[i])
			}
		case "fade":
			if q >= 1 {
				continue
			}
			for j := range e.pts {
				e.pts[j].strength *= 1 - q
			}
			e.fill.A *= 1 - q
		default:
			if q <= 0 {
				continue
			}
			if q < 1 {
				e = cut(e, 0, q*lens[i])
			}
		}
		out = append(out, e)
	}
	return out
}

// normals returns each point's unit normal (the tangent turned a quarter clockwise in y-down pixels).
func normals(pts []vpoint, cyclic bool) [][2]float64 {
	n := len(pts)
	out := make([][2]float64, n)
	for i := range pts {
		a, b := i-1, i+1
		if cyclic {
			a, b = (i+n-1)%n, (i+1)%n
		}
		a, b = max(a, 0), min(b, n-1)
		dx, dy := pts[b].x-pts[a].x, pts[b].y-pts[a].y
		if l := math.Hypot(dx, dy); l > 0 {
			out[i] = [2]float64{-dy / l, dx / l}
		}
	}
	return out
}

// noise is Grease Pencil's Noise modifier: seeded value noise along each stroke's length displacing points along their normals and varying thickness and alpha, holding each pattern for step frames.
func (m *Modifier) noise(ss []estroke, c modCtx) {
	scale := 32.0
	if m.Scale != nil {
		scale = *m.Scale
	}
	step := 4
	if m.Step != nil {
		step = *m.Step
	}
	seed := uint64(m.Seed)
	if step > 0 {
		seed += uint64(int64(math.Floor(float64(c.frame-c.doc.Start)/float64(step)))) * 0x9e3779b97f4a7c15
	}
	for si := range ss {
		e := &ss[si]
		s, _ := arcLengths(e.pts, false)
		nrm := normals(e.pts, e.cyclic)
		for i := range e.pts {
			u := s[i]/scale + m.Offset
			p := &e.pts[i]
			if m.Amplitude != 0 {
				d := m.Amplitude * (2*valueNoise(seed, uint64(si), 0, u) - 1)
				p.x += nrm[i][0] * d
				p.y += nrm[i][1] * d
			}
			if m.Pressure != 0 {
				p.pressure = math.Max(0, p.pressure*(1+m.Pressure*(2*valueNoise(seed, uint64(si), 1, u)-1)))
			}
			if m.Strength != 0 {
				p.strength = math.Max(0, math.Min(1, p.strength*(1+m.Strength*(2*valueNoise(seed, uint64(si), 2, u)-1))))
			}
		}
	}
}

// valueNoise is smooth 1D value noise in [0, 1) at u, keyed by seed, stroke and channel.
func valueNoise(seed, stroke, channel uint64, u float64) float64 {
	i := math.Floor(u)
	f := u - i
	f = f * f * (3 - 2*f)
	k := uint64(int64(i))
	h := func(k uint64) float64 {
		return float64(splitmix(seed^splitmix(stroke*0x100000001b3+channel)^splitmix(k))>>11) / (1 << 53)
	}
	return lerp(h(k), h(k+1), f)
}

func splitmix(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
	x = (x ^ x>>27) * 0x94d049bb133111eb
	return x ^ x>>31
}

// offset is Grease Pencil's Offset modifier: scale and rotate about pivot, then move by location.
func (m *Modifier) offset(ss []estroke, c modCtx) {
	px, py := float64(c.doc.Width)/2, float64(c.doc.Height)/2
	if m.Pivot != nil {
		px, py = m.Pivot[0], m.Pivot[1]
	}
	sx, sy := 1.0, 1.0
	if m.Size != nil {
		sx, sy = m.Size[0], m.Size[1]
	}
	var lx, ly float64
	if m.Location != nil {
		lx, ly = m.Location[0], m.Location[1]
	}
	sin, cos := math.Sincos(m.Rotation * math.Pi / 180)
	k := math.Sqrt(math.Abs(sx * sy))
	for si := range ss {
		e := &ss[si]
		for i := range e.pts {
			p := &e.pts[i]
			x, y := (p.x-px)*sx, (p.y-py)*sy
			p.x, p.y = px+x*cos-y*sin+lx, py+x*sin+y*cos+ly
		}
		e.thickness *= k
	}
}

// smooth moves each point toward the midpoint of its neighbours by f, keeping an open stroke's ends.
func smooth(pts []vpoint, f float64, cyclic bool) []vpoint {
	n := len(pts)
	if n < 3 {
		return pts
	}
	out := append([]vpoint(nil), pts...)
	for i := range pts {
		if !cyclic && (i == 0 || i == n-1) {
			continue
		}
		a, b := pts[(i+n-1)%n], pts[(i+1)%n]
		out[i].x = lerp(pts[i].x, (a.x+b.x)/2, f)
		out[i].y = lerp(pts[i].y, (a.y+b.y)/2, f)
	}
	return out
}

// subdivide inserts a point in the middle of every segment; smooth also moves the old points to the cubic B-spline's (Catmull-Clark on a curve).
func subdivide(pts []vpoint, cyclic, smoothed bool) []vpoint {
	n := len(pts)
	if n < 2 {
		return pts
	}
	segs := n - 1
	if cyclic {
		segs = n
	}
	out := make([]vpoint, 0, n+segs)
	for i := range n {
		p := pts[i]
		if smoothed && (cyclic || (i > 0 && i < n-1)) {
			a, b := pts[(i+n-1)%n], pts[(i+1)%n]
			p.x = (a.x + 6*p.x + b.x) / 8
			p.y = (a.y + 6*p.y + b.y) / 8
		}
		out = append(out, p)
		if i < segs {
			out = append(out, lerpPoint(pts[i], pts[(i+1)%n], 0.5))
		}
	}
	return out
}

// simplify is Ramer-Douglas-Peucker with tolerance tol in pixels, Grease Pencil's adaptive simplify.
func simplify(pts []vpoint, tol float64) []vpoint {
	if len(pts) < 3 {
		return pts
	}
	keep := make([]bool, len(pts))
	keep[0], keep[len(pts)-1] = true, true
	var rec func(a, b int)
	rec = func(a, b int) {
		best, at := -1.0, -1
		ax, ay, bx, by := pts[a].x, pts[a].y, pts[b].x, pts[b].y
		dx, dy := bx-ax, by-ay
		l := math.Hypot(dx, dy)
		for i := a + 1; i < b; i++ {
			var d float64
			if l == 0 {
				d = math.Hypot(pts[i].x-ax, pts[i].y-ay)
			} else {
				d = math.Abs((pts[i].x-ax)*dy-(pts[i].y-ay)*dx) / l
			}
			if d > best {
				best, at = d, i
			}
		}
		if at >= 0 && best > tol {
			keep[at] = true
			rec(a, at)
			rec(at, b)
		}
	}
	rec(0, len(pts)-1)
	out := make([]vpoint, 0, len(pts))
	for i, k := range keep {
		if k {
			out = append(out, pts[i])
		}
	}
	return out
}
