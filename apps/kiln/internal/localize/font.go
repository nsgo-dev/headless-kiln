package localize

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/fontatlas"
)

// Font is one parsed font of a fallback chain, with its metrics in ems.
type Font struct {
	Name                       string // what the caller called it, for reports
	Family                     string
	f                          *sfnt.Font
	upem                       float64
	ascent, descent, lineSpace float64
	xHeight, capHeight         float64 // ems, from OS/2 or measured from x and H
	bold                       bool    // the subfamily names a bold or heavier weight
}

// ParseFont parses TrueType or OpenType data (the first font of a collection).
func ParseFont(name string, data []byte) (*Font, error) {
	f, err := fontatlas.ParseFont(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	var b sfnt.Buffer
	upem := float64(f.UnitsPerEm())
	// A ppem equal to the units per em returns raw font units, as fontatlas reads them, so metrics and outlines stay exact.
	m, err := f.Metrics(&b, fixed.Int26_6(f.UnitsPerEm()), font.HintingNone)
	if err != nil {
		return nil, fmt.Errorf("%s: metrics: %w", name, err)
	}
	ft := &Font{Name: name, f: f, upem: upem, ascent: float64(m.Ascent) / upem, descent: float64(m.Descent) / upem, lineSpace: float64(m.Height) / upem, xHeight: float64(m.XHeight) / upem, capHeight: float64(m.CapHeight) / upem}
	if fam, err := f.Name(&b, sfnt.NameIDFamily); err == nil {
		ft.Family = fam
	}
	if sub, err := f.Name(&b, sfnt.NameIDSubfamily); err == nil {
		ft.bold = boldName(sub)
	}
	if ft.lineSpace <= 0 {
		ft.lineSpace = ft.ascent + ft.descent
	}
	return ft, nil
}

// boldName reports whether a font subfamily such as "Bold Italic" or "Black" names a weight of bold or heavier, which WCAG 1.4.3 counts as large text from 14 points.
func boldName(sub string) bool {
	s := strings.ToLower(sub)
	for _, w := range []string{"bold", "black", "heavy"} {
		if strings.Contains(s, w) {
			return !strings.Contains(s, "semibold") && !strings.Contains(s, "demibold")
		}
	}
	return false
}

// glyph is a rune resolved to the font of the chain that has it.
type glyph struct {
	font    int
	index   sfnt.GlyphIndex
	advance float64 // ems
}

// Chain resolves each rune to the first font that has a glyph for it: the primary font for the scripts it covers, then each fallback in order. It is not safe for concurrent use.
type Chain struct {
	Fonts []*Font
	buf   sfnt.Buffer
	cache map[rune]glyphLookup
	kerns map[[3]int]float64
}

type glyphLookup struct {
	g  glyph
	ok bool
}

// NewChain returns a chain over fonts, the primary first.
func NewChain(fonts ...*Font) (*Chain, error) {
	if len(fonts) == 0 {
		return nil, errors.New("localize: a font chain needs at least one font")
	}
	return &Chain{Fonts: fonts, cache: map[rune]glyphLookup{}, kerns: map[[3]int]float64{}}, nil
}

// lookup returns the glyph for r; ok is false when no font of the chain has one.
func (c *Chain) lookup(r rune) (glyph, bool) {
	if l, ok := c.cache[r]; ok {
		return l.g, l.ok
	}
	var l glyphLookup
	for i, ft := range c.Fonts {
		gi, err := ft.f.GlyphIndex(&c.buf, r)
		if err != nil || gi == 0 {
			continue
		}
		adv, err := ft.f.GlyphAdvance(&c.buf, gi, fixed.Int26_6(ft.f.UnitsPerEm()), font.HintingNone)
		if err != nil {
			continue
		}
		l = glyphLookup{g: glyph{font: i, index: gi, advance: float64(adv) / ft.upem}, ok: true}
		break
	}
	c.cache[r] = l
	return l.g, l.ok
}

// kern returns the kerning in ems between two glyphs drawn side by side, zero across fonts.
func (c *Chain) kern(a, b glyph) float64 {
	if a.font != b.font {
		return 0
	}
	key := [3]int{a.font, int(a.index), int(b.index)}
	if k, ok := c.kerns[key]; ok {
		return k
	}
	ft := c.Fonts[a.font]
	k, err := ft.f.Kern(&c.buf, a.index, b.index, fixed.Int26_6(ft.f.UnitsPerEm()), font.HintingNone)
	v := 0.0
	if err == nil {
		v = float64(k) / ft.upem
	}
	c.kerns[key] = v
	return v
}

// Has reports whether some font of the chain has a glyph for r.
func (c *Chain) Has(r rune) bool {
	_, ok := c.lookup(r)
	return ok
}

// invisible reports runes that are laid out without a glyph: controls and format characters such as joiners and direction marks.
func invisible(r rune) bool {
	return unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
}

// Script names the script of r for missing-glyph reports.
func Script(r rune) string {
	for _, s := range scriptNames {
		if unicode.Is(s.table, r) {
			return s.name
		}
	}
	if rtlRune(r) {
		return "Arabic"
	}
	return "Common"
}

var scriptNames = []struct {
	name  string
	table *unicode.RangeTable
}{
	{"Latin", unicode.Latin}, {"Greek", unicode.Greek}, {"Cyrillic", unicode.Cyrillic},
	{"Arabic", unicode.Arabic}, {"Hebrew", unicode.Hebrew}, {"Thai", unicode.Thai},
	{"Han", unicode.Han}, {"Hiragana", unicode.Hiragana}, {"Katakana", unicode.Katakana}, {"Hangul", unicode.Hangul},
	{"Devanagari", unicode.Devanagari}, {"Bengali", unicode.Bengali}, {"Tamil", unicode.Tamil},
	{"Georgian", unicode.Georgian}, {"Armenian", unicode.Armenian}, {"Ethiopic", unicode.Ethiopic},
}
