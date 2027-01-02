// Package typeface reads the letters of a font file, TrueType, OpenType or one font of a collection, as outlines that neither cross nor overlap.
package typeface

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Pt is a point of the writing plane in ems, x to the right and y up.
type Pt struct{ X, Y float64 }

// Face is one font of a file.
type Face struct {
	// Name is how the font was asked for.
	Name string
	f    *sfnt.Font
	buf  sfnt.Buffer
}

// Extensions end the name of a font file.
var Extensions = []string{".ttf", ".otf", ".ttc", ".otc"}

// split takes the number of a font in a collection off a reference: fonts.ttc#2.
func split(ref string) (file string, n int, err error) {
	i := strings.LastIndexByte(ref, '#')
	if i < 0 || slices.Contains(Extensions, strings.ToLower(filepath.Ext(ref))) {
		return ref, 0, nil
	}
	n, err = strconv.Atoi(ref[i+1:])
	if err != nil || n < 0 {
		return "", 0, fmt.Errorf("font %s: after # comes the number of a font in the collection, from 0", ref)
	}
	return ref[:i], n, nil
}

// IsFile reports whether ref names a font file, with or without the number of a font in it.
func IsFile(ref string) bool {
	if i := strings.LastIndexByte(ref, '#'); i >= 0 && slices.Contains(Extensions, strings.ToLower(filepath.Ext(ref[:i]))) {
		return true
	}
	return slices.Contains(Extensions, strings.ToLower(filepath.Ext(ref)))
}

// Load reads the font ref names: the path of a file, relative to dir unless it is absolute, and for another font of a collection than its first # and the font's number.
func Load(ref, dir string) (*Face, error) {
	file, n, err := split(ref)
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(file) && !strings.HasPrefix(file, "/") {
		file = filepath.Join(dir, file)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return Parse(ref, data, n)
}

// Parse reads the n-th font, from 0, of a file's data.
func Parse(name string, data []byte, n int) (*Face, error) {
	c, err := sfnt.ParseCollection(data)
	if err != nil {
		return nil, fmt.Errorf("font %s: %w", name, err)
	}
	if n >= c.NumFonts() {
		if c.NumFonts() == 1 {
			return nil, fmt.Errorf("font %s: the file holds one font, number 0", name)
		}
		return nil, fmt.Errorf("font %s: the file holds %d fonts, numbers 0 to %d", name, c.NumFonts(), c.NumFonts()-1)
	}
	f, err := c.Font(n)
	if err != nil {
		return nil, fmt.Errorf("font %s: %w", name, err)
	}
	return &Face{Name: name, f: f}, nil
}

// Font is the font as the sfnt package reads it.
func (f *Face) Font() *sfnt.Font { return f.f }

// Has reports whether the font draws r.
func (f *Face) Has(r rune) bool {
	gi, err := f.f.GlyphIndex(&f.buf, r)
	return err == nil && gi != 0
}

// Missing returns the characters of text that the font does not draw.
func (f *Face) Missing(text string) []rune {
	var out []rune
	for _, r := range text {
		if !unicode.IsSpace(r) && !f.Has(r) && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

// Glyph is a letter that stands on y = 0 from x = 0, and how far on the next one starts.
type Glyph struct {
	Loops   [][]Pt
	Advance float64
}

// Glyph returns r with each curve of its outline cut into segs straight pieces.
func (f *Face) Glyph(r rune, segs int) (Glyph, error) {
	gi, err := f.f.GlyphIndex(&f.buf, r)
	if err != nil || gi == 0 {
		return Glyph{}, fmt.Errorf("font %s has no %q", f.Name, r)
	}
	// One pixel to a font unit, so that nothing is rounded.
	upem := fixed.I(int(f.f.UnitsPerEm()))
	s := 1 / (64 * float64(f.f.UnitsPerEm()))
	adv, err := f.f.GlyphAdvance(&f.buf, gi, upem, font.HintingNone)
	if err != nil {
		return Glyph{}, fmt.Errorf("font %s, %q: %w", f.Name, r, err)
	}
	g := Glyph{Advance: float64(adv) * s}
	in, err := f.f.LoadGlyph(&f.buf, gi, upem, nil)
	if err != nil {
		if errors.Is(err, sfnt.ErrColoredGlyph) {
			return Glyph{}, fmt.Errorf("font %s has only a coloured picture of %q", f.Name, r)
		}
		return Glyph{}, fmt.Errorf("font %s, %q: %w", f.Name, r, err)
	}
	g.Loops = Union(flatten(in, s, segs))
	return g, nil
}

// flatten turns an outline into closed loops.
func flatten(in sfnt.Segments, s float64, segs int) [][]Pt {
	var loops [][]Pt
	var cur []Pt
	pt := func(p fixed.Point26_6) Pt { return Pt{float64(p.X) * s, -float64(p.Y) * s} }
	flush := func() {
		if n := len(cur); n > 1 && cur[0] == cur[n-1] {
			cur = cur[:n-1]
		}
		if len(cur) >= 3 {
			loops = append(loops, cur)
		}
		cur = nil
	}
	for _, sg := range in {
		switch sg.Op {
		case sfnt.SegmentOpMoveTo:
			flush()
			cur = append(cur, pt(sg.Args[0]))
		case sfnt.SegmentOpLineTo:
			cur = append(cur, pt(sg.Args[0]))
		case sfnt.SegmentOpQuadTo:
			a, b, c := cur[len(cur)-1], pt(sg.Args[0]), pt(sg.Args[1])
			for k := 1; k <= segs; k++ {
				t := float64(k) / float64(segs)
				u := 1 - t
				cur = append(cur, Pt{u*u*a.X + 2*u*t*b.X + t*t*c.X, u*u*a.Y + 2*u*t*b.Y + t*t*c.Y})
			}
		case sfnt.SegmentOpCubeTo:
			a, b, c, d := cur[len(cur)-1], pt(sg.Args[0]), pt(sg.Args[1]), pt(sg.Args[2])
			for k := 1; k <= segs; k++ {
				t := float64(k) / float64(segs)
				u := 1 - t
				cur = append(cur, Pt{u*u*u*a.X + 3*u*u*t*b.X + 3*u*t*t*c.X + t*t*t*d.X, u*u*u*a.Y + 3*u*u*t*b.Y + 3*u*t*t*c.Y + t*t*t*d.Y})
			}
		}
	}
	flush()
	return loops
}
