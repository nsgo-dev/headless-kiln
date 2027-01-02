package cadcore

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/draw/brush"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/draw/typeface"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Typefaces and alignments a text primitive accepts. The fonts are the Go fonts (BSD licence), embedded so a file builds the same everywhere.
var (
	fontNames  = []string{"regular", "bold", "italic", "bolditalic", "mono", "monobold"}
	textAligns = []string{"left", "center", "right"}
	fontTTFs   = map[string][]byte{"regular": goregular.TTF, "bold": gobold.TTF, "italic": goitalic.TTF, "bolditalic": gobolditalic.TTF, "mono": gomono.TTF, "monobold": gomonobold.TTF}
)

// BrushFont is the typeface that is no font: lettering by brush strokes of kiln's own (draw/brush), for signs, lanterns and menus painted by hand.
const BrushFont = "brush"

// TextOptions describes one line of extruded text, or with BrushFont or a Face one or more.
type TextOptions struct {
	Text string
	Font string // one of fontNames or BrushFont, "" for regular
	// Face is a font file that draws the text instead of Font, or with BrushFont the letters the brush has no strokes for.
	Face  *typeface.Face
	Size  float64 // em size
	Depth float64 // extrusion
	Align string  // left, center or right of the origin, "" for center
	// Segs is how many straight pieces approximate each curve of a glyph outline.
	Segs int
	// Vertical runs the lines of BrushFont or a Face downwards, each to the left of the last.
	Vertical bool
}

// brushText is Text by brush: all its ink is one field, so strokes that cross or touch are one outline.
func brushText(o TextOptions) (*PolyMesh, error) {
	ink, err := brush.Text{Text: o.Text, Vertical: o.Vertical, Align: o.Align, Font: o.Face}.Ink()
	if err != nil {
		return nil, err
	}
	cells := 18.0
	if o.Face != nil {
		// The lines of a font are finer than the brush's, and closer.
		cells = 36
	}
	var loops [][]Vec2
	for _, l := range ink.Outlines(1/(cells*float64(o.Segs)), .005/float64(o.Segs)) {
		loop := make([]Vec2, len(l))
		for i, p := range l {
			loop[i] = Vec2{p.X, p.Y}.Scale(o.Size)
		}
		// What is smaller than a dot of the brush's tip is a crumb of the grid, which no one sees.
		if math.Abs(signedArea2D(loop)) > 1e-5*o.Size*o.Size {
			loops = append(loops, loop)
		}
	}
	return solidText(o, loops, true)
}

// faceText is Text by a font file.
func faceText(o TextOptions) (*PolyMesh, error) {
	outlines, err := o.Face.Lay(typeface.Text{Text: o.Text, Vertical: o.Vertical, Align: o.Align}, o.Segs)
	if err != nil {
		return nil, err
	}
	loops := make([][]Vec2, len(outlines))
	for i, l := range outlines {
		for _, p := range l {
			loops[i] = append(loops[i], Vec2{p.X, p.Y}.Scale(o.Size))
		}
	}
	return solidText(o, loops, false)
}

// solidText extrudes outlines that do not touch each other.
func solidText(o TextOptions, loops [][]Vec2, smooth bool) (*PolyMesh, error) {
	parents := NestLoops(loops)
	out := NewPolyMesh()
	for i, l := range loops {
		if parents[i] != -1 {
			continue
		}
		var holes [][]Vec2
		for j, h := range loops {
			if parents[j] == i {
				holes = append(holes, h)
			}
		}
		g, err := Extrude2D(l, holes, o.Depth)
		if err != nil {
			return nil, fmt.Errorf("text %q: %w", o.Text, err)
		}
		for fi := range g.Faces {
			if tag := g.Faces[fi].Tag; tag == "sides" || tag == "inner" {
				g.Faces[fi].Smooth = smooth
			}
		}
		out.Merge(g)
	}
	return out, nil
}

// Text builds a line of text as a solid: the glyph outlines lie in the XZ plane, reading from above with the baseline along +X and letters rising toward -Z, extruded along Y and centred on Y=0 like extrude2d. The line sits on the origin by textAlign along X and by half its cap height along Z. Each outline with its counters is one watertight shell, and touching letters are unioned.
func Text(o TextOptions) (*PolyMesh, error) {
	if strings.TrimSpace(o.Text) == "" {
		return nil, fmt.Errorf("text is empty")
	}
	if !(o.Size > 0) || !(o.Depth > 0) {
		return nil, fmt.Errorf("text size and depth must be positive, got size %g and depth %g", o.Size, o.Depth)
	}
	if o.Segs < 1 || o.Segs > 64 {
		return nil, fmt.Errorf("text segments must be 1 to 64, got %d", o.Segs)
	}
	if o.Font == BrushFont {
		if o.Segs > 16 {
			return nil, fmt.Errorf("brush text takes 1 to 16 segments, got %d", o.Segs)
		}
		return brushText(o)
	}
	if o.Face != nil {
		return faceText(o)
	}
	if o.Vertical {
		return nil, fmt.Errorf("vertical text needs font: brush or a font file")
	}
	if strings.ContainsAny(o.Text, "\n\r") {
		return nil, fmt.Errorf("text is one line; use one part per line, or font: brush or a font file, which write several")
	}
	name := o.Font
	if name == "" {
		name = "regular"
	}
	ttf, ok := fontTTFs[name]
	if !ok {
		return nil, fmt.Errorf("unknown font %q", o.Font)
	}
	f, err := sfnt.Parse(ttf)
	if err != nil {
		return nil, fmt.Errorf("font %s: %w", name, err)
	}
	var buf sfnt.Buffer
	upem := fixed.I(int(f.UnitsPerEm()))
	// One pixel per font unit, so outlines come back in font units; s scales them to the em size.
	s := o.Size / float64(f.UnitsPerEm())
	met, err := f.Metrics(&buf, upem, font.HintingNone)
	if err != nil {
		return nil, fmt.Errorf("font %s: %w", name, err)
	}
	capH := float64(met.CapHeight) / 64 * s
	if capH <= 0 {
		capH = 0.7 * o.Size
	}

	// Lay out the glyph outlines as closed loops in font units scaled to size, y up.
	var loops [][]Vec2
	pen := 0.0
	var prev sfnt.GlyphIndex
	for i, r := range o.Text {
		gi, err := f.GlyphIndex(&buf, r)
		if err != nil || gi == 0 {
			return nil, fmt.Errorf("font %s has no glyph for %q%s", name, r, brushHint(o.Text))
		}
		if i > 0 {
			if k, err := f.Kern(&buf, prev, gi, upem, font.HintingNone); err == nil {
				pen += float64(k) / 64 * s
			}
		}
		segs, err := f.LoadGlyph(&buf, gi, upem, nil)
		if err != nil {
			return nil, fmt.Errorf("font %s, glyph %q: %w", name, r, err)
		}
		pt := func(p fixed.Point26_6) Vec2 { return Vec2{pen + float64(p.X)/64*s, -float64(p.Y) / 64 * s} }
		for _, l := range FlattenOutline(segs, pt, o.Segs) {
			loops = append(loops, l.Pts)
		}
		adv, err := f.GlyphAdvance(&buf, gi, upem, font.HintingNone)
		if err != nil {
			return nil, fmt.Errorf("font %s, glyph %q: %w", name, r, err)
		}
		pen += float64(adv) / 64 * s
		prev = gi
	}
	if len(loops) == 0 {
		return nil, fmt.Errorf("text %q has no visible glyphs", o.Text)
	}

	var dx float64
	switch o.Align {
	case "left":
	case "right":
		dx = -pen
	default:
		dx = -pen / 2
	}
	for _, l := range loops {
		for i := range l {
			l[i] = l[i].Add(Vec2{dx, -capH / 2})
		}
	}

	parents := NestLoops(loops)
	holes := make(map[int][][]Vec2)
	for i, l := range loops {
		if parents[i] >= 0 {
			holes[parents[i]] = append(holes[parents[i]], l)
		}
	}
	out := NewPolyMesh()
	for i, l := range loops {
		if parents[i] != -1 {
			continue
		}
		g, err := Extrude2D(l, holes[i], o.Depth)
		if err != nil {
			return nil, fmt.Errorf("text %q: %w", o.Text, err)
		}
		for fi := range g.Faces {
			if g.Faces[fi].Tag == "sides" {
				g.Faces[fi].Smooth = false
			}
		}
		if len(out.Faces) > 0 && BoxesOverlap(out.Bounds(), g.Bounds(), 0) {
			// Kerned or slanted letters can touch, which two merged shells would leave non-manifold.
			u, err := Boolean(out, g, BoolUnion)
			if err != nil {
				return nil, fmt.Errorf("text %q: joining letters: %w", o.Text, err)
			}
			out = u
			continue
		}
		out.Merge(g)
	}
	return out, nil
}

// brushHint names BrushFont when it writes all of text, which a font could not, or else a font file that does.
func brushHint(text string) string {
	if len(brush.Missing(text)) > 0 {
		return typeface.Hint(text, false)
	}
	return "; font: brush writes it"
}

// ParseFont splits the name of a font as files and flags give it: one of fontNames, a font file, BrushFont, or BrushFont with a colon and the font file for letters the brush does not know.
func ParseFont(s string) (name, file string, ok bool) {
	switch byBrush, file := brush.Named(s); {
	case byBrush:
		return BrushFont, file, true
	case file != "":
		return "", file, true
	}
	return s, "", slices.Contains(fontNames, s)
}

// TextFont returns the embedded Go font a text primitive names, "" for regular.
func TextFont(name string) ([]byte, bool) {
	if name == "" {
		name = "regular"
	}
	ttf, ok := fontTTFs[name]
	return ttf, ok
}

// TextFontNames lists the embedded fonts TextFont accepts.
func TextFontNames() []string { return slices.Clone(fontNames) }

// OutlineLoop is one closed contour of a flattened glyph outline. Corner marks the points where two outline segments meet; the points between them lie inside one curve, where the outline is smooth.
type OutlineLoop struct {
	Pts    []Vec2
	Corner []bool
}

// FlattenOutline flattens glyph segments into closed loops, mapping each point through pt and cutting every quadratic and cubic curve into segs straight pieces. Loops with fewer than three points are dropped.
func FlattenOutline(glyph sfnt.Segments, pt func(fixed.Point26_6) Vec2, segs int) []OutlineLoop {
	var loops []OutlineLoop
	var cur OutlineLoop
	add := func(p Vec2, corner bool) {
		cur.Pts = append(cur.Pts, p)
		cur.Corner = append(cur.Corner, corner)
	}
	flush := func() {
		if n := len(cur.Pts); n > 1 && cur.Pts[0] == cur.Pts[n-1] {
			cur.Pts, cur.Corner = cur.Pts[:n-1], cur.Corner[:n-1]
		}
		if len(cur.Pts) >= 3 {
			loops = append(loops, cur)
		}
		cur = OutlineLoop{}
	}
	for _, sg := range glyph {
		switch sg.Op {
		case sfnt.SegmentOpMoveTo:
			flush()
			add(pt(sg.Args[0]), true)
		case sfnt.SegmentOpLineTo:
			add(pt(sg.Args[0]), true)
		case sfnt.SegmentOpQuadTo:
			p0, c, p1 := cur.Pts[len(cur.Pts)-1], pt(sg.Args[0]), pt(sg.Args[1])
			for k := 1; k <= segs; k++ {
				t := float64(k) / float64(segs)
				u := 1 - t
				add(p0.Scale(u*u).Add(c.Scale(2*u*t)).Add(p1.Scale(t*t)), k == segs)
			}
		case sfnt.SegmentOpCubeTo:
			p0, c0, c1, p1 := cur.Pts[len(cur.Pts)-1], pt(sg.Args[0]), pt(sg.Args[1]), pt(sg.Args[2])
			for k := 1; k <= segs; k++ {
				t := float64(k) / float64(segs)
				u := 1 - t
				add(p0.Scale(u*u*u).Add(c0.Scale(3*u*u*t)).Add(c1.Scale(3*u*t*t)).Add(p1.Scale(t*t*t)), k == segs)
			}
		}
	}
	flush()
	return loops
}

// NestLoops sorts closed loops into outlines and counters: a loop inside an odd number of others is a counter (the hole of an o) and belongs to the smallest outline around it. It returns, for each loop, -1 for an outline, the index of its outline for a counter, and -2 for a counter no outline holds.
func NestLoops(loops [][]Vec2) []int {
	depthOf := make([]int, len(loops))
	areas := make([]float64, len(loops))
	for i, l := range loops {
		areas[i] = math.Abs(signedArea2D(l))
		for j, o := range loops {
			if i != j && pointInPoly2D(l[0], o) {
				depthOf[i]++
			}
		}
	}
	parents := make([]int, len(loops))
	for i, l := range loops {
		parents[i] = -1
		if depthOf[i]%2 == 0 {
			continue
		}
		parents[i] = -2
		for j, o := range loops {
			if depthOf[j] == depthOf[i]-1 && pointInPoly2D(l[0], o) && (parents[i] < 0 || areas[j] < areas[parents[i]]) {
				parents[i] = j
			}
		}
	}
	return parents
}

// TriangulatePolygon2D triangulates a counter-clockwise outline with clockwise holes, returning triangles that index the outline's points followed by each hole's in turn.
func TriangulatePolygon2D(outer []Vec2, holes [][]Vec2) ([][3]int, error) {
	if len(holes) == 0 {
		tris := earClip2D(outer)
		if len(tris) == 0 {
			return nil, fmt.Errorf("failed to ear-clip polygon")
		}
		return tris, nil
	}
	return triangulatePolyWithHoles2D(outer, holes)
}

// pointInPoly2D reports whether p lies inside the closed polygon poly, by ray crossing.
func pointInPoly2D(p Vec2, poly []Vec2) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < (b.X-a.X)*(p.Y-a.Y)/(b.Y-a.Y)+a.X {
			in = !in
		}
	}
	return in
}
