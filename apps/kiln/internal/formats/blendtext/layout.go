// Package blendtext lays out Blender text objects (the text fields of OB_FONT's Curve data) into the glyph outlines Blender makes of them, as Bezier splines that blendcurve then fills, extrudes and bevels like any 2D curve's, so a converted .blend keeps its signs and titles.
//
// It is written from Blender's manual, the TrueType and OpenType specifications and the outlines Blender 5.2 makes of text (converted to curves through its Python API), matched numerically by the fixtures under formats/blend/testdata; it shares no code with Blender. A text size of 1 spans the font's bounding box height (head yMax - yMin), lines are the size times the line spacing apart, the top and bottom alignments use the font's hhea ascender and descender, and kerning tables are not applied, as Blender does not apply them.
package blendtext

import (
	"math"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendcurve"
)

// Character style flags (CharInfo.flag).
const (
	Bold      = 1 << 0
	Italic    = 1 << 1
	Underline = 1 << 2
	SmallCaps = 1 << 4
)

// Char is one character of the text and its style: flags, material slot and its own kerning (CharInfo.kern), which widens its advance by a 40th of it per unit.
type Char struct {
	Rune     rune
	Flags    int
	Material int
	Kern     float64
}

// Align is the horizontal alignment (Curve.spacemode).
type Align int

// Horizontal alignments.
const (
	Left Align = iota
	Center
	Right
	// Justify stretches the spaces of each line a text box wraps to the box's width.
	Justify
	// Flush spreads every line's characters to the box's width.
	Flush
)

// AlignY is the vertical alignment (Curve.align_y).
type AlignY int

// Vertical alignments.
const (
	TopBaseline AlignY = iota
	Top
	Middle
	BottomBaseline
	Bottom
)

// Overflow is what a text box does with lines below it (Curve.overflow).
type Overflow int

// Overflow modes.
const (
	Overflowing Overflow = iota
	ScaleToFit
	Truncate
)

// Box is a text box: its top left corner, width (0: no wrapping) and height (0: unbounded).
type Box struct{ X, Y, W, H float64 }

// Text is a text object's characters and layout settings, in Blender's terms.
type Text struct {
	Chars []Char
	// Fonts are the fonts by style: regular, bold, italic and bold italic; a style without one uses the regular font.
	Fonts                    [4]*Font
	Size                     float64
	CharSpacing, WordSpacing float64
	LineSpacing              float64
	Shear                    float64
	OffsetX, OffsetY         float64
	SmallCapsScale           float64
	UnderlinePosition        float64
	UnderlineHeight          float64
	Align                    Align
	AlignY                   AlignY
	Overflow                 Overflow
	Box                      Box
	// noWrap keeps lines from wrapping at the box width, which a text scaled to fit a box without a height does not.
	noWrap bool
	// BoxHeightTruncates makes the box height only truncate the text, leaving the vertical alignment as without a box, as String to Curves does.
	BoxHeightTruncates bool
	// Resolution is each glyph spline's Bezier resolution.
	Resolution int
	// Path, when set, is the curve the text follows (Curve.textoncurve), in the text's object space.
	Path *blendcurve.Path
}

// Result is a laid-out text: its glyph and underline splines, in character order, and the characters the fonts have no glyph for.
type Result struct {
	Splines []blendcurve.Spline
	Missing []rune
	// Truncated counts the lines a truncating text box left out.
	Truncated int
	// Glyphs are the characters as String to Curves places them, in character order; laid out only off a path.
	Glyphs []Glyph
}

// Glyph is one character of the laid-out text: its index in the text, its line, its pen position and its outline about that position, nil for a character without one such as a space. A line break and the space a text box wraps a line at are placed at the end of their line.
type Glyph struct {
	Index, Line int
	X, Y        float64
	Splines     []blendcurve.Spline
}

// placed is one character on its line: its font and glyph scale, its pen position along the line, its advance and the part of the advance its character spacing adds.
type placed struct {
	// i is the character's index in the text.
	i          int
	c          Char
	font       *Font
	g          *glyph
	scale      float64
	x          float64
	adv, extra float64
}

type line struct {
	chars []placed
	// width is the line's length from its first character's pen position to its last's advance, less that character's added spacing.
	width float64
	// wrapped marks a line the box ended, as opposed to a line break or the end of the text.
	wrapped bool
	// brk is the character that ended the line, a line break or the space the box wrapped it at, nil at the end of the text.
	brk *placed
}

// Layout lays the text out into splines. A text box that scales its text to fit lays it out at the largest size, up to Size, at which it fits: without a box height, every line within the box width, unwrapped; with one, a single line within the width, or the lines it wraps to within the height, the line spacing apart.
func (t *Text) Layout() Result {
	if t.Overflow == ScaleToFit && t.Box.W > 0 {
		fit := *t
		fit.Size *= t.fitScale()
		fit.Overflow, fit.noWrap = Overflowing, t.Box.H <= 0
		return fit.layout()
	}
	return t.layout()
}

// fitScale returns the share of Size a text box that scales its text to fit lays it out at. Every advance grows with the size, so laying the text out at a share s of it is laying it out at Size in a box 1/s as wide.
func (t *Text) fitScale() float64 {
	widths := func(boxW float64) []float64 {
		probe := *t
		probe.Box.W, probe.noWrap = boxW, boxW <= 0
		var res Result
		var ws []float64
		for _, ln := range probe.breakLines(&res, map[rune]bool{}) {
			w := 0.0
			if len(ln.chars) > 0 {
				last := ln.chars[len(ln.chars)-1]
				w = last.x + last.adv - last.extra
			}
			ws = append(ws, w)
		}
		return ws
	}
	if t.Box.H <= 0 {
		widest := 0.0
		for _, w := range widths(0) {
			widest = max(widest, w)
		}
		if widest <= t.Box.W {
			return 1
		}
		return t.Box.W / widest
	}
	fits := func(s float64) bool {
		ws := widths(t.Box.W / s)
		if len(ws) == 1 {
			return ws[0]*s <= t.Box.W
		}
		return float64(len(ws))*t.LineSpacing*t.Size*s <= t.Box.H
	}
	if fits(1) {
		return 1
	}
	lo, hi := 0.0, 1.0
	for range 60 {
		mid := (lo + hi) / 2
		if fits(mid) {
			lo = mid
		} else {
			hi = mid
		}
	}
	return lo
}

// breakLines measures the characters and breaks them into lines at line breaks and, in a text box, at the space before a character that would overflow it; the characters the fonts lack are added to res.Missing.
func (t *Text) breakLines(res *Result, missing map[rune]bool) []line {
	size := t.Size
	fontOf := func(c Char) *Font {
		if f := t.Fonts[c.Flags&(Bold|Italic)]; f != nil {
			return f
		}
		return t.Fonts[0]
	}
	// advance measures c with the pen at x on its line.
	advance := func(c Char, x float64) placed {
		p := placed{c: c, x: x, font: fontOf(c)}
		if c.Rune == '\t' {
			stop := 2 * size
			p.adv = (math.Floor(x/stop)+1)*stop - x
			return p
		}
		if p.font == nil {
			return p
		}
		r, sc := c.Rune, 1.0
		if c.Flags&SmallCaps != 0 && unicode.IsLower(r) {
			r, sc = unicode.ToUpper(r), t.SmallCapsScale
		}
		p.g = p.font.glyph(r)
		if p.g == nil {
			if !missing[c.Rune] {
				missing[c.Rune] = true
				res.Missing = append(res.Missing, c.Rune)
			}
			return p
		}
		p.scale = size / p.font.height * sc
		a := p.g.advance * p.scale
		if c.Rune == ' ' {
			a *= t.WordSpacing
		}
		a += a * c.Kern / 40
		if cs := t.CharSpacing; cs > 1 {
			p.extra = (cs - 1) * 0.5 * size
		} else {
			a *= cs
		}
		p.adv = a + p.extra
		return p
	}
	var lines []line
	var cur line
	x := 0.0
	for i := 0; i < len(t.Chars); i++ {
		c := t.Chars[i]
		if c.Rune == '\n' {
			cur.brk = &placed{i: i, c: c, x: x}
			lines = append(lines, cur)
			cur, x = line{}, 0
			continue
		}
		p := advance(c, x)
		p.i = i
		if t.Box.W > 0 && !t.noWrap && x+p.adv > t.Box.W && c.Rune != ' ' {
			// Wrap at the line's last space, which the break takes the place of; a line without one runs on.
			k := -1
			for j := len(cur.chars) - 1; j >= 0; j-- {
				if cur.chars[j].c.Rune == ' ' {
					k = j
					break
				}
			}
			if k >= 0 {
				rest := len(cur.chars) - k
				sp := cur.chars[k]
				cur.chars, cur.wrapped, cur.brk = cur.chars[:k], true, &sp
				lines = append(lines, cur)
				cur, x = line{}, 0
				i -= rest
				continue
			}
		}
		cur.chars = append(cur.chars, p)
		x += p.adv
	}
	return append(lines, cur)
}

func (t *Text) layout() Result {
	var res Result
	size := t.Size
	lines := t.breakLines(&res, map[rune]bool{})
	t.align(lines)
	asc, desc := 0.0, 0.0
	if f := t.Fonts[0]; f != nil {
		asc, desc = f.ascent*size/f.height, f.descent*size/f.height
	}
	ld := t.LineSpacing * size
	n := float64(len(lines) - 1)
	var dy float64
	switch t.AlignY {
	case Top:
		dy = -asc
	case Middle:
		dy = (n*ld + desc - asc) / 2
	case BottomBaseline:
		dy = n * ld
	case Bottom:
		dy = n*ld + desc
	}
	if t.Box.H > 0 && !t.BoxHeightTruncates {
		switch t.AlignY {
		case Top:
			dy += size
		case Middle:
			dy += size - t.Box.H/2
		case BottomBaseline, Bottom:
			dy += size - t.Box.H
		}
	}
	keep := len(lines)
	if t.Overflow == Truncate && t.Box.H > 0 {
		// A line is kept while the text size below its baseline stays within the box, as Blender keeps them.
		for i := range lines {
			if float64(i)*ld+size > t.Box.H+1e-6 {
				keep = i
				break
			}
		}
		res.Truncated = len(lines) - keep
	}
	var path *follow
	if t.Path != nil && len(t.Path.Points) > 1 {
		path = newFollow(t.Path)
	}
	for li := range lines[:keep] {
		ln := &lines[li]
		y := t.Box.Y + dy - float64(li)*ld + t.OffsetY
		k, along := 1.0, 0.0
		if path != nil {
			// Along a curve the line is squeezed to the curve's length when it is longer, and aligned within that length.
			if ln.width > path.length {
				k = path.length / ln.width
			}
			switch t.Align {
			case Center:
				along = path.length / 2
			case Right:
				along = path.length
			}
		}
		for ci, p := range ln.chars {
			ox := t.Box.X + p.x + t.OffsetX
			fr := frame{ox: ox, oy: y, c: 1}
			if path != nil {
				fr = path.frame((p.x+t.OffsetX)*k+along, (p.x+t.OffsetX+(p.adv-p.extra)/2)*k+along, y)
			}
			res.Splines = append(res.Splines, t.outline(p, fr)...)
			if path == nil {
				res.Glyphs = append(res.Glyphs, Glyph{Index: p.i, Line: li, X: ox, Y: y, Splines: t.outline(p, frame{c: 1})})
			}
			if p.c.Flags&Underline != 0 {
				x1 := p.x + p.adv - p.extra
				if ci+1 < len(ln.chars) {
					x1 = ln.chars[ci+1].x
				}
				y0 := size * (t.UnderlinePosition - 0.05 - t.UnderlineHeight)
				y1 := y0 + size*t.UnderlineHeight
				var pts []blendcurve.Point
				for _, q := range [][2]float64{{p.x, y0}, {x1, y0}, {x1, y1}, {p.x, y1}} {
					v := t.place(blendcurve.Vec3{q[0] - p.x, q[1], 0}, 1, fr)
					pts = append(pts, blendcurve.Point{Pos: v, Left: v, Right: v, Weight: 1, Radius: 1})
				}
				res.Splines = append(res.Splines, blendcurve.Spline{
					Type: blendcurve.Poly, Points: pts, Material: p.c.Material, Smooth: true, FillGroup: len(t.Chars) + p.i,
					U: blendcurve.Dir{Points: 4, Resolution: t.Resolution, Cyclic: true},
				})
			}
		}
		if b := ln.brk; b != nil && path == nil {
			res.Glyphs = append(res.Glyphs, Glyph{Index: b.i, Line: li, X: t.Box.X + b.x + t.OffsetX, Y: y})
		}
	}
	return res
}

// outline returns character p's glyph splines placed by frame fr.
func (t *Text) outline(p placed, fr frame) []blendcurve.Spline {
	if p.g == nil {
		return nil
	}
	var out []blendcurve.Spline
	for _, ct := range p.g.contours {
		pts := make([]blendcurve.Point, len(ct))
		for k, q := range ct {
			pts[k] = q
			pts[k].Pos = t.place(q.Pos, p.scale, fr)
			pts[k].Left = t.place(q.Left, p.scale, fr)
			pts[k].Right = t.place(q.Right, p.scale, fr)
		}
		out = append(out, blendcurve.Spline{
			Type: blendcurve.Bezier, Points: pts, Material: p.c.Material, Smooth: true, FillGroup: p.i,
			U: blendcurve.Dir{Points: len(pts), Resolution: t.Resolution, Cyclic: true},
		})
	}
	return out
}

// align moves each line's characters along it for the horizontal alignment: within the box's width when it has one, else about x = 0.
func (t *Text) align(lines []line) {
	w := t.Box.W
	for li := range lines {
		ln := &lines[li]
		if len(ln.chars) == 0 {
			continue
		}
		last := ln.chars[len(ln.chars)-1]
		// The line's break moves as one more character would, which only String to Curves, placing it, shows.
		ps := make([]*placed, 0, len(ln.chars)+1)
		for i := range ln.chars {
			ps = append(ps, &ln.chars[i])
		}
		if ln.brk != nil {
			ps = append(ps, ln.brk)
		}
		width := last.x + last.adv - last.extra
		ln.width = width
		var shift float64
		switch t.Align {
		case Center:
			shift = (w - width) / 2
			if w <= 0 {
				shift = -width / 2
			}
		case Right:
			shift = w - width
			if w <= 0 {
				shift = -width
			}
		case Justify:
			if w > 0 && ln.wrapped {
				spaces := 0
				for _, p := range ln.chars {
					if p.c.Rune == ' ' {
						spaces++
					}
				}
				if spaces > 0 {
					// Each space moves with the characters after it, which only String to Curves, placing the spaces, shows.
					add, acc := (w-width)/float64(spaces), 0.0
					for _, p := range ps {
						if p.c.Rune == ' ' && p != ln.brk {
							acc += add
						}
						p.x += acc
					}
				}
			}
		case Flush:
			if w > 0 && len(ln.chars) > 1 {
				add := (w - width) / float64(len(ln.chars)-1)
				for i, p := range ps {
					p.x += add * float64(i)
				}
			}
		}
		for _, p := range ps {
			p.x += shift
		}
	}
}

// frame is where a character goes: its pen position and the rotation of its baseline.
type frame struct{ ox, oy, c, s float64 }

// place maps a glyph point in font units (or, at scale 1, object units from the pen) to object space: scaled, sheared, turned by the frame and moved to its pen.
func (t *Text) place(q blendcurve.Vec3, scale float64, f frame) blendcurve.Vec3 {
	gx, gy := q[0]*scale, q[1]*scale
	lx, ly := gx+t.Shear*gy, gy
	return blendcurve.Vec3{f.ox + f.c*lx - f.s*ly, f.oy + f.s*lx + f.c*ly, 0}
}

// follow is the curve a text follows, as Blender lays text on it: its points joined by straight lines for where each character starts, and a uniform cubic B-spline over the same points, by point index, for the direction each character's baseline takes at its middle.
type follow struct {
	pts    []blendcurve.Vec3
	cum    []float64
	cyclic bool
	length float64
}

func newFollow(p *blendcurve.Path) *follow {
	f := &follow{cyclic: p.Cyclic}
	for _, q := range p.Points {
		f.pts = append(f.pts, q.Pos)
	}
	f.cum = make([]float64, len(f.pts)+1)
	n := len(f.pts)
	segs := n - 1
	if f.cyclic {
		segs = n
	}
	for i := range segs {
		a, b := f.pts[i], f.pts[(i+1)%n]
		f.cum[i+1] = f.cum[i] + math.Sqrt((b[0]-a[0])*(b[0]-a[0])+(b[1]-a[1])*(b[1]-a[1])+(b[2]-a[2])*(b[2]-a[2]))
	}
	f.cum = f.cum[:segs+1]
	f.length = f.cum[segs]
	return f
}

// at returns the point at distance d along the lines, clamped to the curve, and its point index with the fraction to the next.
func (f *follow) at(d float64) (blendcurve.Vec3, float64) {
	d = max(0, min(f.length, d))
	n := len(f.pts)
	segs := len(f.cum) - 1
	k := 0
	for k < segs-1 && f.cum[k+1] < d {
		k++
	}
	l := f.cum[k+1] - f.cum[k]
	t := 0.0
	if l > 0 {
		t = (d - f.cum[k]) / l
	}
	a, b := f.pts[k], f.pts[(k+1)%n]
	return blendcurve.Vec3{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, 0}, float64(k) + t
}

// direction returns the B-spline's direction in the XY plane at point index u, its ends repeated on an open curve.
func (f *follow) direction(u float64) (float64, float64) {
	n := len(f.pts)
	pt := func(i int) blendcurve.Vec3 {
		if f.cyclic {
			return f.pts[((i%n)+n)%n]
		}
		return f.pts[max(0, min(n-1, i))]
	}
	k := int(math.Floor(u))
	if !f.cyclic {
		k = min(k, n-2)
	}
	t := u - float64(k)
	w := [4]float64{-3 * (1 - t) * (1 - t), 9*t*t - 12*t, -9*t*t + 6*t + 3, 3 * t * t}
	var dx, dy float64
	for i, wi := range w {
		q := pt(k - 1 + i)
		dx += wi * q[0]
		dy += wi * q[1]
	}
	l := math.Hypot(dx, dy)
	if l == 0 {
		return 1, 0
	}
	return dx / l, dy / l
}

// frame places a character starting at distance d along the curve, its middle at mid, its baseline y off the curve.
func (f *follow) frame(d, mid, y float64) frame {
	p, _ := f.at(d)
	_, u := f.at(mid)
	c, s := f.direction(u)
	return frame{ox: p[0] - s*y, oy: p[1] + c*y, c: c, s: s}
}
