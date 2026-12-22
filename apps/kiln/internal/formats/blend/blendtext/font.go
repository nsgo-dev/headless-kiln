package blendtext

import (
	"fmt"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend/blendcurve"
	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Font is a TrueType or OpenType font as a text object lays it out: its glyph outlines and advances in font units, and the measures Blender scales and aligns them by.
type Font struct {
	f   *sfnt.Font
	buf sfnt.Buffer
	// unit is one font unit in 26.6, the ppem that returns outlines in font units.
	unit fixed.Int26_6
	// height is the font's bounding box height (head yMax - yMin), the font units a text size of 1 spans; ascent and descent are hhea's, descent positive below the baseline.
	height, ascent, descent float64
	glyphs                  map[rune]*glyph
}

// glyph is one character's outline contours as Bezier splines in font units, Y up, and its advance.
type glyph struct {
	contours [][]blendcurve.Point
	advance  float64
}

// ParseFont parses a TrueType or OpenType font.
func ParseFont(data []byte) (*Font, error) {
	f, err := sfnt.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("blendtext: %w", err)
	}
	ft := &Font{f: f, unit: fixed.I(int(f.UnitsPerEm())), glyphs: map[rune]*glyph{}}
	b, err := f.Bounds(&ft.buf, ft.unit, font.HintingNone)
	if err != nil {
		return nil, fmt.Errorf("blendtext: %w", err)
	}
	m, err := f.Metrics(&ft.buf, ft.unit, font.HintingNone)
	if err != nil {
		return nil, fmt.Errorf("blendtext: %w", err)
	}
	ft.height = float64(b.Max.Y-b.Min.Y) / 64
	ft.ascent, ft.descent = float64(m.Ascent)/64, float64(m.Descent)/64
	if ft.height <= 0 {
		return nil, fmt.Errorf("blendtext: the font's bounding box is empty")
	}
	return ft, nil
}

// glyph returns r's outline and advance, nil when the font has no glyph for it.
func (ft *Font) glyph(r rune) *glyph {
	if g, ok := ft.glyphs[r]; ok {
		return g
	}
	ft.glyphs[r] = nil
	gi, err := ft.f.GlyphIndex(&ft.buf, r)
	if err != nil || (gi == 0 && !unicode.IsSpace(r)) {
		return nil
	}
	adv, err := ft.f.GlyphAdvance(&ft.buf, gi, ft.unit, font.HintingNone)
	if err != nil {
		return nil
	}
	g := &glyph{advance: float64(adv) / 64}
	if segs, err := ft.f.LoadGlyph(&ft.buf, gi, ft.unit, nil); err == nil {
		g.contours = contours(segs)
	}
	ft.glyphs[r] = g
	return g
}

// contours turns a glyph's outline into closed Bezier splines as Blender converts a font outline: a point at each segment end, a line's handles a third of the way along it and marked as vector handles, a quadratic segment raised to the cubic with the same curve. The point that closes a contour where it started is dropped.
func contours(segs sfnt.Segments) [][]blendcurve.Point {
	var out [][]blendcurve.Point
	start := 0
	for i := 1; i <= len(segs); i++ {
		if i == len(segs) || segs[i].Op == sfnt.SegmentOpMoveTo {
			if c := contour(segs[start:i]); len(c) > 0 {
				out = append(out, c)
			}
			start = i
		}
	}
	return out
}

// seg is one outline segment in font units, Y up: its op, control points and end point.
type seg struct {
	op   sfnt.SegmentOp
	args [3]blendcurve.Vec3
	n    int
}

func (s *seg) end() *blendcurve.Vec3 { return &s.args[s.n-1] }

// contour converts one contour, starting with its move.
func contour(in sfnt.Segments) []blendcurve.Point {
	if len(in) == 0 || in[0].Op != sfnt.SegmentOpMoveTo {
		return nil
	}
	ss := make([]seg, len(in))
	for i, s := range in {
		n := map[sfnt.SegmentOp]int{sfnt.SegmentOpMoveTo: 1, sfnt.SegmentOpLineTo: 1, sfnt.SegmentOpQuadTo: 2, sfnt.SegmentOpCubeTo: 3}[s.Op]
		ss[i] = seg{op: s.Op, n: n}
		for k := range n {
			ss[i].args[k] = blendcurve.Vec3{float64(s.Args[k].X) / 64, -float64(s.Args[k].Y) / 64, 0}
		}
	}
	impliedPoints(ss)
	lerp := func(a, b blendcurve.Vec3, t float64) blendcurve.Vec3 {
		return blendcurve.Vec3{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, 0}
	}
	p0 := ss[0].args[0]
	cur := []blendcurve.Point{{Pos: p0, Left: p0, Right: p0, Weight: 1, Radius: 1}}
	for _, s := range ss[1:] {
		prev := &cur[len(cur)-1]
		a := prev.Pos
		var next blendcurve.Point
		switch s.op {
		case sfnt.SegmentOpLineTo:
			b := s.args[0]
			prev.Right, prev.RightVector = lerp(a, b, 1.0/3), true
			next = blendcurve.Point{Pos: b, Left: lerp(b, a, 1.0/3), LeftVector: true}
		case sfnt.SegmentOpQuadTo:
			c, b := s.args[0], s.args[1]
			prev.Right = lerp(a, c, 2.0/3)
			next = blendcurve.Point{Pos: b, Left: lerp(b, c, 2.0/3)}
		case sfnt.SegmentOpCubeTo:
			prev.Right = s.args[0]
			next = blendcurve.Point{Pos: s.args[2], Left: s.args[1]}
		default:
			continue
		}
		next.Right, next.Weight, next.Radius = next.Pos, 1, 1
		cur = append(cur, next)
	}
	n := len(cur)
	switch {
	case n > 1 && cur[n-1].Pos == cur[0].Pos:
		cur[0].Left, cur[0].LeftVector = cur[n-1].Left, cur[n-1].LeftVector
		cur = cur[:n-1]
	case n > 1:
		// An outline left open closes with a line.
		a, b := cur[n-1].Pos, cur[0].Pos
		cur[n-1].Right, cur[n-1].RightVector = lerp(a, b, 1.0/3), true
		cur[0].Left, cur[0].LeftVector = lerp(b, a, 1.0/3), true
	}
	return cur
}

// impliedPoints restores the on-curve points TrueType leaves implied between two off-curve points to their exact midpoint: sfnt works them out in whole font units, truncating a half unit, where Blender keeps it. A point that is the truncated midpoint of the control points either side of it is taken as implied.
func impliedPoints(ss []seg) {
	n := len(ss)
	if n < 2 {
		return
	}
	closed := *ss[n-1].end() == ss[0].args[0]
	fix := func(p *blendcurve.Vec3, c0, c1 blendcurve.Vec3) {
		for k := range 2 {
			a, b := int64(c0[k]), int64(c1[k])
			if float64(a) != c0[k] || float64(b) != c1[k] || (a+b)/2 != int64(p[k]) || float64(int64(p[k])) != p[k] {
				return
			}
		}
		for k := range 2 {
			p[k] = (c0[k] + c1[k]) / 2
		}
	}
	for i := 1; i+1 < n; i++ {
		if ss[i].op == sfnt.SegmentOpQuadTo && ss[i+1].op == sfnt.SegmentOpQuadTo {
			fix(ss[i].end(), ss[i].args[0], ss[i+1].args[0])
		}
	}
	if closed && ss[n-1].op == sfnt.SegmentOpQuadTo && ss[1].op == sfnt.SegmentOpQuadTo {
		fix(&ss[0].args[0], ss[n-1].args[0], ss[1].args[0])
		*ss[n-1].end() = ss[0].args[0]
	}
}
