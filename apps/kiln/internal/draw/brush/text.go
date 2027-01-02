package brush

import (
	"fmt"
	"math"
	"strings"
	"unicode"
)

// Text is lettering: one or more lines, which run down and follow one another to the left when it is Vertical.
type Text struct {
	Text     string
	Vertical bool
	// Align is left, right or, for anything else, center: where the lines of a text across the page lie, and where it lies on the origin.
	Align string
}

// The sizes of letters in ems: how high a capital and how wide the square of a kana is, and how far apart lines are.
const (
	capHeight = .74
	square    = .92
	lineStep  = 1.3
)

// Ink letters t with an em of 1, its middle on the origin: between the top of its first line and the foot of its last, and across by Align.
func (t Text) Ink() (*Ink, error) {
	if missing := Missing(t.Text); len(missing) > 0 {
		return nil, fmt.Errorf("the brush has no strokes for %s: it writes Latin letters, digits, hiragana, katakana and the kanji %s", quoted(missing), strings.Join(letters(kanji), ""))
	}
	lines := strings.Split(strings.Trim(strings.ReplaceAll(t.Text, "\r", ""), "\n"), "\n")
	out := &Ink{}
	n := 0
	for i, l := range lines {
		var marks []Mark
		if t.Vertical {
			marks = column(l, &n)
			moveAll(marks, Pt{-float64(i) * lineStep, 0})
		} else {
			var wide float64
			marks, wide = row(l, &n)
			by := Pt{0, -float64(i) * lineStep}
			switch t.Align {
			case "left":
			case "right":
				by.X = -wide
			default:
				by.X = -wide / 2
			}
			moveAll(marks, by)
		}
		out.Add(marks...)
	}
	if len(out.Marks) == 0 {
		return nil, fmt.Errorf("text is empty")
	}
	// The eye takes the ink itself for the block, not the line it stands on.
	lo, hi := out.Bounds()
	by := Pt{0, -(lo.Y + hi.Y) / 2}
	if t.Vertical {
		switch by.X = -(lo.X + hi.X) / 2; t.Align {
		case "left":
			by.X = -lo.X
		case "right":
			by.X = -hi.X
		}
	} else if len(lines) == 1 && !strings.ContainsFunc(lines[0], boxed) {
		// A line of Latin letters lies by its capitals, so that words beside each other share a line whatever hangs below it.
		by.Y = -capHeight / 2
	}
	moved := &Ink{Pool: .03}
	moveAll(out.Marks, by)
	moved.Add(out.Marks...)
	return moved, nil
}

func boxed(r rune) bool { return r > 0x2e80 }

func quoted(rs []rune) string {
	var out []string
	for _, r := range rs {
		out = append(out, string(r))
	}
	return strings.Join(out, " ")
}

// placed puts a letter of hundredths where it is written: a hair askew and uneven, as hands write, always the same for the n-th letter of a text.
func (g *glyph) placed(scale float64, by Pt, n int, r rune) []Mark {
	h := uint32(n)*2654435761 ^ uint32(r)*40503
	h ^= h >> 15
	h *= 2246822519
	h ^= h >> 13
	odd := func(k uint) float64 { return float64(h>>(8*k)&255)/127.5 - 1 }
	turn, scale := .016*odd(0), scale*(1+.018*odd(1))
	by.Y += .012 * odd(2)
	mid := Pt{50, 50}
	sin, cos := math.Sincos(turn)
	rot := func(p Pt) Pt { return Pt{p.X*cos - p.Y*sin, p.X*sin + p.Y*cos} }
	at := func(p Pt) Pt { return rot(p.sub(mid)).add(mid).mul(scale).add(by) }
	out := make([]Mark, len(g.marks))
	for i, m := range g.marks {
		for j := range m.Pts {
			m.Pts[j], m.R[j], m.At[j] = at(m.Pts[j]), m.R[j]*scale, m.At[j]*scale
		}
		for j, c := range m.cuts {
			if c != nil {
				m.cuts[j] = &cut{at(c.p), rot(c.n)}
			}
		}
		out[i] = m
	}
	return out
}

func moveAll(ms []Mark, by Pt) {
	for _, m := range ms {
		for i := range m.Pts {
			m.Pts[i] = m.Pts[i].add(by)
		}
		for _, c := range m.cuts {
			if c != nil {
				c.p = c.p.add(by)
			}
		}
	}
}

// column writes a line downwards, each letter in the middle of a square below the last.
func column(l string, n *int) []Mark {
	var out []Mark
	y := 0.0
	for _, r := range l {
		*n++
		g, ok := letter(r, true)
		if !ok {
			y -= .5
			continue
		}
		if g.box {
			y -= 1
			out = append(out, g.placed(square/100, Pt{-square / 2, y + (1-square)/2}, *n, r)...)
			continue
		}
		lo, hi := reach(g.marks)
		const s = capHeight / 100
		y -= (hi.Y-lo.Y)*s + .16
		out = append(out, g.placed(s, Pt{-(lo.X + hi.X) / 2 * s, y + .08 - lo.Y*s}, *n, r)...)
	}
	return out
}

// row writes a line across the page from x = 0 on y = 0 and returns how long it is. Letters that do not fill a square stand as far apart as they look even: by the space between them, not by their boxes.
func row(l string, n *int) ([]Mark, float64) {
	var out []Mark
	pen := 0.0
	var last *sides
	for _, r := range l {
		*n++
		g, ok := letter(r, false)
		switch {
		case !ok && boxed(r):
			pen, last = pen+1, nil
			continue
		case !ok:
			pen, last = pen+.3, nil
			continue
		case g.box:
			if last != nil {
				pen += .06
			}
			wide := 1.0
			if strings.ContainsRune("、。", r) {
				wide = .6
			}
			out = append(out, g.placed(square/100, Pt{pen + (1-square)/2, -.12 + (1-square)/2}, *n, r)...)
			pen, last = pen+wide, nil
			continue
		}
		const s = capHeight / 100
		at := sidesOf(g.marks)
		gap := 0.0
		if last != nil {
			gap = last.gap(at)
		}
		lo, hi := reach(g.marks)
		x := pen + gap*s - lo.X*s
		out = append(out, g.placed(s, Pt{x, 0}, *n, r)...)
		pen, last = x+hi.X*s, at
	}
	return out, pen
}

func reach(ms []Mark) (lo, hi Pt) {
	k := &Ink{}
	k.Add(ms...)
	return k.Bounds()
}

// sides are how far a letter's ink lies within its box on the left and on the right, in bands of its height.
type sides [30][2]float64

const bandHeight = 5

func sidesOf(ms []Mark) *sides {
	s := &sides{}
	lo, hi := reach(ms)
	for i := range s {
		s[i] = [2]float64{math.Inf(1), math.Inf(1)}
		y := float64(i-8)*bandHeight + bandHeight/2
		for _, m := range ms {
			for j, p := range m.Pts {
				if r := m.R[j] + bandHeight/2; math.Abs(p.Y-y) < r {
					w := math.Sqrt(r*r-(p.Y-y)*(p.Y-y)) * m.R[j] / r
					s[i][0], s[i][1] = min(s[i][0], p.X-w-lo.X), min(s[i][1], hi.X-p.X-w)
				}
			}
		}
	}
	return s
}

// gap is how far the box of the letter with sides b lies from that of the letter before it, with sides a, for the space between the two to look like any other.
func (a *sides) gap(b *sides) float64 {
	const even, least, deep = 17, 8, 30
	look := func(gap float64) (mean, close float64) {
		n := 0
		close = math.Inf(1)
		for i := range a {
			if math.IsInf(a[i][1], 1) && math.IsInf(b[i][0], 1) {
				continue
			}
			d := gap + min(a[i][1], deep) + min(b[i][0], deep)
			mean += min(d, deep)
			n++
			close = min(close, d)
		}
		return mean / float64(max(n, 1)), close
	}
	g := -40.0
	for ; g < 40; g += .5 {
		if mean, close := look(g); mean >= even && close >= least {
			break
		}
	}
	return g
}

func letters(m map[rune]string) []string {
	var out []string
	for _, r := range Letters() {
		if _, ok := m[r]; ok && !unicode.IsSpace(r) {
			out = append(out, string(r))
		}
	}
	return out
}
