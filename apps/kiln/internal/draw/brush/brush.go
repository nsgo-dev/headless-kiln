// Package brush letters text with brush strokes: every letter is a list of strokes, each a curve with a pressure along it, and the letters are the ink they leave. One distance field holds them all, so strokes may cross, touch and double back.
package brush

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"
)

// Pt is a point of the writing plane, x to the right and y up.
type Pt struct{ X, Y float64 }

func (a Pt) add(b Pt) Pt           { return Pt{a.X + b.X, a.Y + b.Y} }
func (a Pt) sub(b Pt) Pt           { return Pt{a.X - b.X, a.Y - b.Y} }
func (a Pt) mul(s float64) Pt      { return Pt{a.X * s, a.Y * s} }
func (a Pt) len() float64          { return math.Hypot(a.X, a.Y) }
func lerp(a, b, t float64) float64 { return a + (b-a)*t }

// Mark is one stroke as it lies on the paper: points close together, the radius of the ink at each and how far along the stroke it is.
type Mark struct {
	Pts  []Pt
	R    []float64
	At   []float64
	Ring bool
	// Closed says the stroke ends where it starts.
	Closed bool
	// Runs says the brush lifts at the end, so the ink runs out.
	Runs   bool
	cuts   [2]*cut
	form   *form
	lo, hi Pt
}

// cut ends a stroke along the edge of a flat brush: the ink stops at p where n points away from it.
type cut struct{ p, n Pt }

// The ink's radius in hundredths of the letter's height, and how much thinner a stroke across the page is than one down it.
const (
	latinInk, kanaInk, kanjiInk = 8.8, 6.6, 5.4
	flat                        = .3
)

type rawStroke struct {
	pts    []Pt
	corner []bool
	end    byte
	dot    byte
	closed bool
}

func parse(s string) []rawStroke {
	var out []rawStroke
	for _, part := range strings.Split(s, ";") {
		var st rawStroke
		if c := part[0]; c == 'o' || c == 'O' {
			st.dot, part = c, part[1:]
		}
		if part[0] == '@' {
			st.closed, part = true, part[1:]
		}
		if c := part[len(part)-1]; c == '>' || c == '^' {
			st.end, part = c, part[:len(part)-1]
		}
		for _, w := range strings.FieldsFunc(part, func(r rune) bool { return r == ' ' || r == '!' }) {
			var p Pt
			if _, err := fmt.Sscanf(w, "%g,%g", &p.X, &p.Y); err != nil {
				panic("brush: " + s)
			}
			st.pts = append(st.pts, p)
		}
		st.corner = make([]bool, len(st.pts))
		k := 0
		for _, r := range part {
			switch r {
			case ',':
				k++
			case '!':
				st.corner[k-1] = true
			}
		}
		out = append(out, st)
	}
	return out
}

// curve runs a smooth line through pts, in straight pieces of about step.
func curve(pts []Pt, step float64, closed bool) []Pt {
	if closed {
		pts = append(slices.Clone(pts), pts[0])
	}
	if len(pts) < 3 {
		out := []Pt{pts[0]}
		n := max(1, int(math.Ceil(pts[1].sub(pts[0]).len()/step)))
		for i := 1; i <= n; i++ {
			out = append(out, pts[0].add(pts[1].sub(pts[0]).mul(float64(i)/float64(n))))
		}
		return out
	}
	n := len(pts)
	get := func(i int) Pt {
		switch {
		case closed:
			return pts[(i+n-1)%(n-1)]
		case i < 0:
			return pts[0].add(pts[0].sub(pts[1]))
		case i >= n:
			return pts[n-1].add(pts[n-1].sub(pts[n-2]))
		}
		return pts[i]
	}
	out := []Pt{pts[0]}
	for i := range n - 1 {
		p0, p1, p2, p3 := get(i-1), get(i), get(i+1), get(i+2)
		// Centripetal spacing keeps a curve through uneven points from overshooting.
		t1 := math.Sqrt(p1.sub(p0).len())
		t2 := t1 + math.Sqrt(p2.sub(p1).len())
		t3 := t2 + math.Sqrt(p3.sub(p2).len())
		k := max(1, int(math.Ceil(p2.sub(p1).len()/step)))
		for j := 1; j <= k; j++ {
			t := lerp(t1, t2, float64(j)/float64(k))
			mix := func(a, b Pt, ta, tb float64) Pt { return a.mul((tb - t) / (tb - ta)).add(b.mul((t - ta) / (tb - ta))) }
			a1, a2, a3 := mix(p0, p1, 0, t1), mix(p1, p2, t1, t2), mix(p2, p3, t2, t3)
			out = append(out, mix(mix(a1, a2, 0, t2), mix(a2, a3, t1, t3), t1, t2))
		}
	}
	return out
}

// mark lays one stroke with ink of radius r.
func (st rawStroke) mark(r float64) Mark {
	if st.dot != 0 {
		c := st.pts[0]
		if st.dot == 'o' {
			return Mark{Pts: []Pt{c.add(Pt{-.12 * r, .2 * r}), c.add(Pt{.14 * r, -.2 * r})}, R: []float64{1.1 * r, 1.15 * r}, At: []float64{0, r}}
		}
		m := Mark{Ring: true}
		const n = 24
		for i := range n + 1 {
			a := 2 * math.Pi * float64(i) / n
			m.Pts = append(m.Pts, c.add(Pt{1.55 * r * math.Sin(a), 1.55 * r * math.Cos(a)}))
			m.R = append(m.R, .62*r)
			m.At = append(m.At, 1.55*r*a)
		}
		return m
	}
	const step = 2
	var pts []Pt
	var bends []int
	for from, i := 0, 1; i < len(st.pts); i++ {
		if st.corner[i] || i == len(st.pts)-1 {
			piece := curve(st.pts[from:i+1], step, st.closed)
			if from > 0 {
				bends = append(bends, len(pts)-1)
				piece = piece[1:]
			}
			pts = append(pts, piece...)
			from = i
		}
	}
	m := Mark{Pts: pts, R: make([]float64, len(pts)), At: make([]float64, len(pts)), Runs: st.end != 0, Closed: st.closed}
	for i := 1; i < len(pts); i++ {
		m.At[i] = m.At[i-1] + pts[i].sub(pts[i-1]).len()
	}
	l := m.At[len(pts)-1]
	last := st.pts[len(st.pts)-1].sub(st.pts[len(st.pts)-2]).len()
	thin := make([]float64, len(pts))
	for i := range pts {
		before, after := max(i-1, 0), min(i+1, len(pts)-1)
		if st.closed {
			before, after = (i+len(pts)-2)%(len(pts)-1), (i+1)%(len(pts)-1)
		}
		d := pts[after].sub(pts[before])
		c := d.X / max(d.len(), 1e-9)
		thin[i] = 1 - flat*c*c
	}
	for i, s := range m.At {
		// The pressure follows the turn of the hand, not each piece of the curve.
		sum, w := 0.0, 0.0
		for j := range thin {
			away := math.Abs(m.At[j] - s)
			if st.closed {
				away = min(away, l-away)
			}
			if g := 1 - away/(1.6*r); g > 0 {
				sum, w = sum+g*thin[j], w+g
			}
		}
		k := .94 * sum / w
		if st.closed {
			m.R[i] = r * k
			continue
		}
		k *= 1 + .07*math.Exp(-s/(1.6*r))
		for _, b := range bends {
			k *= 1 + .12*math.Exp(-math.Abs(s-m.At[b])/(.9*r))
		}
		switch st.end {
		case 0:
			k *= 1 + .09*math.Exp(-(l-s)/(1.8*r))
		case '>':
			if t := (s/l - .45) / .55; t > 0 {
				k *= 1 - .8*math.Pow(t, 1.6)
			}
		case '^':
			if t := 1 - (l-s)/(1.1*last); t > 0 {
				k *= 1 - .88*math.Pow(t, .9)
			}
		}
		m.R[i] = r * k
	}
	return m
}

// chisel ends a mark along the edge of a flat brush that is held leaning a little to the right.
func (m *Mark) chisel(r float64, start, stop bool) {
	if m.Ring || m.Closed || len(m.Pts) < 3 {
		return
	}
	edge := Pt{math.Cos(.3), math.Sin(.3)}
	end := func(p, d Pt) cut {
		d = d.mul(1 / max(d.len(), 1e-9))
		n := Pt{-edge.Y, edge.X}
		// The edge lies as the hand holds it, unless the stroke runs along it: then across the stroke.
		c := d.X*n.X + d.Y*n.Y
		if c < 0 {
			n, c = n.mul(-1), -c
		}
		n = n.add(d.mul(max(0, .97-c) * 2.4))
		return cut{p.add(d.mul(.55 * r)), n.mul(1 / n.len())}
	}
	grow := func(p, d Pt) Pt { return p.add(d.mul(1.3 * r / max(d.len(), 1e-9))) }
	n := len(m.Pts)
	a, da := m.Pts[0], m.Pts[0].sub(m.Pts[2])
	z, dz := m.Pts[n-1], m.Pts[n-1].sub(m.Pts[n-3])
	if start {
		c := end(a, da)
		m.cuts[0] = &c
		m.Pts, m.R, m.At = append([]Pt{grow(a, da)}, m.Pts...), append([]float64{m.R[0]}, m.R...), append([]float64{-1.3 * r}, m.At...)
		n++
	}
	if stop && !m.Runs {
		c := end(z, dz)
		m.cuts[1] = &c
		m.Pts, m.R, m.At = append(m.Pts, grow(z, dz)), append(m.R, m.R[n-1]), append(m.At, m.At[n-1]+1.3*r)
	}
}

// entry gives a mark the slanted start, and the pressed end, of a brush held at an angle.
func (m *Mark) entry(r float64) {
	if m.Ring || len(m.Pts) < 3 {
		return
	}
	a := m.Pts[0]
	m.Pts = append([]Pt{a.add(Pt{-.5 * r, .5 * r})}, m.Pts...)
	m.R = append([]float64{.5 * r}, m.R...)
	m.At = append([]float64{-.7 * r}, m.At...)
	if n := len(m.Pts); !m.Runs {
		d := m.Pts[n-1].sub(m.Pts[n-3])
		if d.X > .8*d.len() {
			m.Pts = append(m.Pts, m.Pts[n-1].add(Pt{.22 * r, -.34 * r}))
			m.R = append(m.R, .8*r)
			m.At = append(m.At, m.At[n-1]+.4*r)
		}
	}
}

func (m *Mark) bounds() {
	m.lo, m.hi = Pt{math.Inf(1), math.Inf(1)}, Pt{math.Inf(-1), math.Inf(-1)}
	for i, p := range m.Pts {
		m.lo = Pt{min(m.lo.X, p.X-m.R[i]), min(m.lo.Y, p.Y-m.R[i])}
		m.hi = Pt{max(m.hi.X, p.X+m.R[i]), max(m.hi.Y, p.Y+m.R[i])}
	}
}

// glyph is a letter in hundredths, and box whether it fills a square of 100.
type glyph struct {
	marks []Mark
	ink   float64
	box   bool
	// clean says the letter stands straight, as printed.
	clean bool
}

func (g *glyph) moved(s float64, by Pt) *glyph {
	out := &glyph{ink: g.ink, box: g.box}
	for _, m := range g.marks {
		n := m
		n.Pts, n.R, n.At = slices.Clone(m.Pts), slices.Clone(m.R), slices.Clone(m.At)
		for i := range n.Pts {
			n.Pts[i] = n.Pts[i].mul(s).add(by)
			// Ink thins less than the letter shrinks.
			n.R[i] *= math.Pow(s, .7)
			n.At[i] *= s
		}
		for i, c := range m.cuts {
			if c != nil {
				n.cuts[i] = &cut{c.p.mul(s).add(by), c.n}
			}
		}
		out.marks = append(out.marks, n)
	}
	return out
}

func strokes(s string, r float64, slant bool) []Mark {
	var out []Mark
	for _, st := range parse(s) {
		out = append(out, st.mark(r))
	}
	// An end that lies within another stroke leaves no trace there, so that no corner of it shows beyond.
	within := make([][2]bool, len(out))
	for i := range out {
		for j := range out {
			if i == j || out[i].Ring || out[i].Closed || len(out[i].Pts) < 3 {
				continue
			}
			for e, p := range [2]Pt{out[i].Pts[0], out[i].Pts[len(out[i].Pts)-1]} {
				if d, _, _ := out[j].dist(p); d < -.55*r {
					within[i][e] = true
				}
			}
		}
	}
	for i := range out {
		m := &out[i]
		if slant {
			m.entry(r)
			continue
		}
		m.chisel(r, !within[i][0], !within[i][1])
		for e, in := range within[i] {
			if in {
				k := e * (len(m.Pts) - 1)
				m.R[k] = min(m.R[k], .7*r)
			}
		}
	}
	return out
}

// accented returns a Latin letter with its accent, in the middle over it or, a cedilla, under it.
func accented(r rune) (*glyph, bool) {
	for _, a := range accents {
		rs := []rune(a.letters)
		for i := 1; i < len(rs); i += 2 {
			if rs[i] != r {
				continue
			}
			base := rs[i-1]
			s := latin[base]
			if base == 'i' {
				s = "4,66 4,0"
			}
			g := &glyph{marks: strokes(s, latinInk, false), ink: latinInk}
			k := Ink{}
			k.Add(g.marks...)
			lo, hi := k.Bounds()
			by := Pt{(lo.X + hi.X) / 2, 0}
			if base < 'a' {
				by.Y = 32
			}
			if base == 'c' || base == 'C' {
				by.Y = 0
			}
			over := strokes(a.strokes, .72*latinInk, false)
			moveAll(over, by)
			g.marks = append(g.marks, over...)
			return g, true
		}
	}
	return nil, false
}

// letter returns the strokes of r, upright being a line of letters over each other.
func letter(r rune, upright bool) (*glyph, bool) {
	// The full-width signs of a Japanese keyboard are the same letters.
	switch {
	case r >= '！' && r < '～':
		r -= '！' - '!'
	case r == '￥':
		r = '¥'
	case r == '～':
		r = '〜'
	}
	if s, ok := latin[r]; ok {
		return &glyph{marks: strokes(s, latinInk, false), ink: latinInk}, true
	}
	if g, ok := accented(r); ok {
		return g, true
	}
	if s, ok := kanji[r]; ok {
		// The more strokes a letter has, the finer the brush that fits them in.
		ink := kanjiInk * min(1, 1.16-.035*float64(strings.Count(s, ";")+1))
		return &glyph{marks: strokes(s, ink, true), ink: ink, box: true}, true
	}
	if s, ok := turned[r]; ok && upright {
		return &glyph{marks: strokes(s, kanaInk, true), ink: kanaInk, box: true}, true
	}
	if s, ok := kana[r]; ok {
		g := &glyph{marks: strokes(s, kanaInk, true), ink: kanaInk, box: true}
		if upright && (r == '、' || r == '。') {
			g = g.moved(1, Pt{46, 62})
		}
		return g, true
	}
	if b, ok := small[r]; ok {
		g, _ := letter(b, upright)
		if upright {
			return g.moved(.72, Pt{24, 18}), true
		}
		return g.moved(.72, Pt{12, 0}), true
	}
	for i, pairs := range []string{voiced, halfVoiced} {
		rs := []rune(pairs)
		k := 1
		for k < len(rs) && rs[k] != r {
			k += 2
		}
		if k >= len(rs) {
			continue
		}
		g, ok := letter(rs[k-1], upright)
		if !ok {
			return nil, false
		}
		g = g.moved(.9, Pt{-2, 0})
		tail := "80,100 87,86;93,106 100,92"
		if i == 1 {
			tail = "O90,92"
		}
		g.marks = append(g.marks, strokes(tail, .8*kanaInk, false)...)
		return g, true
	}
	return nil, false
}

// Missing returns the characters of text that the brush has no strokes for.
func Missing(text string) []rune {
	var out []rune
	for _, r := range text {
		if _, ok := letter(r, false); !ok && !unicode.IsSpace(r) && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

// Letters returns every character there are strokes for, in order.
func Letters() []rune {
	var out []rune
	for _, m := range []map[rune]string{latin, kana, kanji} {
		for r := range m {
			out = append(out, r)
		}
	}
	for _, a := range accents {
		for i, r := range []rune(a.letters) {
			if i%2 == 1 {
				out = append(out, r)
			}
		}
	}
	for r := range small {
		out = append(out, r)
	}
	for _, s := range []string{voiced, halfVoiced} {
		for i, r := range []rune(s) {
			if i%2 == 1 {
				out = append(out, r)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
