package typeface

import (
	"fmt"
	"math"
	"strings"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// Text is one or more lines, which run down and follow one another to the left when it is Vertical.
type Text struct {
	Text     string
	Vertical bool
	// Align is left, right or, for anything else, center: where the lines of a text across the page lie, and where it lies on the origin.
	Align string
}

// How far apart lines are, and the letters of a line that runs down beyond the ink of one that fills no square.
const (
	lineStep = 1.25
	under    = .14
)

// Boxed reports whether r fills a square as Chinese, Japanese and Korean letters do.
func Boxed(r rune) bool { return r > 0x2e80 }

// Signs that lie on their side, or in the other corner of their square, in a line that runs down.
const (
	turned   = "ー〜～…‥—–-()[]{}<>（）［］｛｝「」『』〈〉《》【】〔〕〖〗"
	cornered = "、。，．"
	little   = "ぁぃぅぇぉっゃゅょゎァィゥェォッャュョヮヵヶ"
)

// Foot is where the square of a letter starts, a little under the line it stands on.
const Foot = -.12

// Stand changes r to how it is written in a line that runs down: a dash or a bracket on its side, a full stop in the upper corner of its square.
func (g *Glyph) Stand(r rune) {
	switch {
	case strings.ContainsRune(turned, r):
		for _, l := range g.Loops {
			for i, p := range l {
				l[i] = Pt{g.Advance/2 + p.Y - Foot - .5, g.Advance/2 - p.X + Foot + .5}
			}
		}
	case strings.ContainsRune(cornered, r):
		move(g.Loops, Pt{.55, .55})
	case strings.ContainsRune(little, r):
		move(g.Loops, Pt{.09, .09})
	}
}

// Lines splits a text, without empty lines before and after it.
func Lines(text string) []string {
	return strings.Split(strings.Trim(strings.ReplaceAll(text, "\r", ""), "\n"), "\n")
}

// Lay returns the outlines of t in ems, none crossing another, its middle on the origin: between the top of its first line and the foot of its last, and across by Align. A single line without a boxed letter lies by its capitals, so that words beside each other share a line.
func (f *Face) Lay(t Text, segs int) ([][]Pt, error) {
	if missing := f.Missing(t.Text); len(missing) > 0 {
		return nil, fmt.Errorf("font %s has no %s%s", f.Name, Quoted(missing), Hint(t.Text, false))
	}
	capital := f.Capital()
	var letters [][][]Pt
	var err error
	lines := Lines(t.Text)
	for i, l := range lines {
		var got [][][]Pt
		var by Pt
		if t.Vertical {
			got, err = f.column(l, segs)
			by.X = -float64(i) * lineStep
		} else {
			var wide float64
			got, wide, err = f.row(l, segs)
			by.Y = -float64(i) * lineStep
			switch t.Align {
			case "left":
			case "right":
				by.X = -wide
			default:
				by.X = -wide / 2
			}
		}
		if err != nil {
			return nil, err
		}
		for _, g := range got {
			move(g, by)
		}
		letters = append(letters, got...)
	}
	out := join(letters)
	if len(out) == 0 {
		return nil, fmt.Errorf("text %q has no visible letters in font %s", t.Text, f.Name)
	}
	lo, hi := Bounds(out)
	by := Pt{0, -(lo.Y + hi.Y) / 2}
	if t.Vertical {
		switch by.X = -(lo.X + hi.X) / 2; t.Align {
		case "left":
			by.X = -lo.X
		case "right":
			by.X = -hi.X
		}
	} else if len(lines) == 1 && !strings.ContainsFunc(lines[0], Boxed) {
		by.Y = -capital / 2
	}
	move(out, by)
	return out, nil
}

// Capital is how high the font's capitals are.
func (f *Face) Capital() float64 {
	upem := fixed.I(int(f.f.UnitsPerEm()))
	if met, err := f.f.Metrics(&f.buf, upem, font.HintingNone); err == nil && met.CapHeight > 0 {
		return float64(met.CapHeight) / float64(upem)
	}
	return .7
}

// row writes a line across the page from x = 0 on y = 0 and returns how long it is.
func (f *Face) row(l string, segs int) ([][][]Pt, float64, error) {
	var out [][][]Pt
	upem := fixed.I(int(f.f.UnitsPerEm()))
	pen, last := 0.0, rune(-1)
	for _, r := range l {
		if unicode.IsSpace(r) && !f.Has(r) {
			pen, last = pen+f.space(r), -1
			continue
		}
		g, err := f.Glyph(r, segs)
		if err != nil {
			return nil, 0, err
		}
		if last >= 0 {
			a, _ := f.f.GlyphIndex(&f.buf, last)
			b, _ := f.f.GlyphIndex(&f.buf, r)
			if k, err := f.f.Kern(&f.buf, a, b, upem, font.HintingNone); err == nil {
				pen += float64(k) / (64 * float64(f.f.UnitsPerEm()))
			}
		}
		move(g.Loops, Pt{pen, 0})
		out = append(out, g.Loops)
		pen, last = pen+g.Advance, r
	}
	return out, pen, nil
}

func (f *Face) space(r rune) float64 {
	if Boxed(r) || r == '\u3000' {
		return 1
	}
	return .3
}

// column writes a line downwards from y = 0, each letter in the middle of x = 0.
func (f *Face) column(l string, segs int) ([][][]Pt, error) {
	var out [][][]Pt
	y := 0.0
	for _, r := range l {
		if unicode.IsSpace(r) {
			y -= max(f.space(r), .5)
			continue
		}
		g, err := f.Glyph(r, segs)
		if err != nil {
			return nil, err
		}
		if len(g.Loops) == 0 {
			y -= .5
			continue
		}
		g.Stand(r)
		move(g.Loops, Pt{-g.Advance / 2, 0})
		if Boxed(r) {
			move(g.Loops, Pt{0, y - 1 - Foot})
			y--
		} else {
			lo, hi := Bounds(g.Loops)
			y -= hi.Y - lo.Y + under
			move(g.Loops, Pt{-(lo.X + hi.X) / 2, y + under/2 - lo.Y})
		}
		out = append(out, g.Loops)
	}
	return out, nil
}

// join puts letters together, and makes those that touch one outline.
func join(letters [][][]Pt) [][]Pt {
	var out [][]Pt
	type box struct{ lo, hi Pt }
	boxes := make([]box, len(letters))
	group := make([]int, len(letters))
	for i, l := range letters {
		lo, hi := Bounds(l)
		boxes[i], group[i] = box{lo, hi}, i
		for j := range i {
			if b := boxes[j]; lo.X <= b.hi.X && b.lo.X <= hi.X && lo.Y <= b.hi.Y && b.lo.Y <= hi.Y {
				for k, was := 0, group[j]; k <= i; k++ {
					if group[k] == was {
						group[k] = i
					}
				}
			}
		}
	}
	for g := range letters {
		var loops [][]Pt
		n := 0
		for i, l := range letters {
			if group[i] == g {
				loops, n = append(loops, l...), n+1
			}
		}
		if n > 1 {
			loops = Union(loops)
		}
		out = append(out, loops...)
	}
	return out
}

// Bounds are the corners of the box around the loops.
func Bounds(loops [][]Pt) (lo, hi Pt) {
	lo, hi = Pt{math.Inf(1), math.Inf(1)}, Pt{math.Inf(-1), math.Inf(-1)}
	for _, l := range loops {
		for _, p := range l {
			lo, hi = Pt{min(lo.X, p.X), min(lo.Y, p.Y)}, Pt{max(hi.X, p.X), max(hi.Y, p.Y)}
		}
	}
	return lo, hi
}

func move(loops [][]Pt, by Pt) {
	for _, l := range loops {
		for i := range l {
			l[i].X += by.X
			l[i].Y += by.Y
		}
	}
}

// Quoted lists characters for a message, no more than a dozen of them.
func Quoted(rs []rune) string {
	var out []string
	for i, r := range rs {
		if i == 12 {
			out = append(out, fmt.Sprintf("and %d more", len(rs)-i))
			break
		}
		out = append(out, string(r))
	}
	return strings.Join(out, " ")
}
