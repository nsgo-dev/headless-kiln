// Package fontatlas bakes game UI font atlases from TrueType and OpenType fonts: plain alpha bitmaps, single-channel signed distance fields, and Chlumsky's multi-channel distance fields (MSDF, and MTSDF with the true distance in alpha), packed with the sprite atlas packer and described as BMFont text and msdf-atlas-gen JSON. BuildFromImage makes the same atlas from a hand-drawn glyph sheet instead, copying its pixels.
package fontatlas

import (
	"errors"
	"fmt"
	"image"
	"math"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// Atlas types, named as msdf-atlas-gen names them except alpha, which it calls softmask.
const (
	ModeAlpha = "alpha"
	ModeSDF   = "sdf"
	ModeMSDF  = "msdf"
	ModeMTSDF = "mtsdf"
)

// Defaults for Options.
const (
	DefaultEmSize  = 32.0
	DefaultPxRange = 4.0
	DefaultPadding = 1
	DefaultMaxSize = 2048
)

// maxKerningGlyphs bounds the all-pairs kerning query, which grows with the square of the glyph count.
const maxKerningGlyphs = 4096

// maxCharset bounds a charset so that a typo in a range cannot ask for a million glyphs.
const maxCharset = 65536

// Options configures Build.
type Options struct {
	Mode    string  // alpha, sdf, msdf or mtsdf
	EmSize  float64 // pixels per em
	PxRange float64 // distance field range in pixels, across both sides of the outline
	Padding int     // empty pixels between packed glyphs
	MaxSize int     // maximum atlas width and height
	Pow2    bool    // round the atlas up to powers of two
}

// Bounds is a rectangle; plane bounds are in ems from the pen position, Y up, and atlas bounds are in texels from the bottom-left corner, through the centres of the edge texels as msdf-atlas-gen writes them.
type Bounds struct {
	Left   float64 `json:"left"`
	Bottom float64 `json:"bottom"`
	Right  float64 `json:"right"`
	Top    float64 `json:"top"`
}

// Glyph is one character of the atlas.
type Glyph struct {
	Unicode rune
	Index   sfnt.GlyphIndex
	Advance float64 // ems
	Plane   *Bounds // nil for glyphs without an outline, such as the space
	Atlas   *Bounds
	Rect    mediasprite.SpriteRect // texels from the top-left corner; zero without an outline
	cell    cell
	shape   shape
}

// Kerning is a pair adjustment in ems; negative pulls the pair together.
type Kerning struct {
	First, Second rune
	Advance       float64
}

// Metrics are the font's vertical metrics in ems.
type Metrics struct {
	LineHeight         float64
	Ascender           float64
	Descender          float64 // negative below the baseline
	UnderlineY         float64
	UnderlineThickness float64
}

// Atlas is a baked font atlas.
type Atlas struct {
	Mode       string
	Family     string
	EmSize     float64
	PxRange    float64
	Padding    int
	Image      *image.NRGBA
	Glyphs     []Glyph // by code point
	Kerning    []Kerning
	Metrics    Metrics
	Missing    []rune // requested characters the font has no glyph for
	Efficiency float64
	// KerningNote explains an empty kerning list.
	KerningNote string
	// Sheet marks an image font, which BuildFromImage copies from a glyph sheet.
	Sheet bool
}

// ParseMode validates an atlas type name.
func ParseMode(raw string) (string, error) {
	switch m := strings.ToLower(strings.TrimSpace(raw)); m {
	case ModeAlpha, ModeSDF, ModeMSDF, ModeMTSDF:
		return m, nil
	case "":
		return ModeMSDF, nil
	}
	return "", fmt.Errorf("unknown atlas type %q (want alpha, sdf, msdf or mtsdf)", raw)
}

// Charset presets.
var presets = map[string][][2]rune{
	"ascii":  {{0x20, 0x7E}},
	"latin1": {{0x20, 0x7E}, {0xA0, 0xFF}},
	"kana":   {{0x3000, 0x303F}, {0x3040, 0x309F}, {0x30A0, 0x30FF}, {0xFF61, 0xFF9F}},
}

// PresetNames lists the charset presets.
func PresetNames() []string {
	names := make([]string, 0, len(presets))
	for n := range presets {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

// ParseCharset reads a comma-separated list of presets, code points and inclusive ranges, where a code point is decimal, 0x hexadecimal or U+ hexadecimal, as in "ascii,0x2014,U+3000-U+303F", and returns its distinct characters in code point order.
func ParseCharset(spec string) ([]rune, error) {
	order, err := ParseCharsetOrder(spec)
	if err != nil {
		return nil, err
	}
	return slices.Compact(slices.Sorted(slices.Values(order))), nil
}

// ParseCharsetOrder reads a charset as ParseCharset does but keeps its characters in the order the list gives them, each range ascending, repeats included.
func ParseCharsetOrder(spec string) ([]rune, error) {
	var out []rune
	set := map[rune]struct{}{}
	add := func(c rune) error {
		out = append(out, c)
		set[c] = struct{}{}
		if len(set) > maxCharset || len(out) > 4*maxCharset {
			return fmt.Errorf("charset holds more than %d characters", maxCharset)
		}
		return nil
	}
	for item := range strings.SplitSeq(spec, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if ranges, ok := presets[strings.ToLower(item)]; ok {
			for _, r := range ranges {
				for c := r[0]; c <= r[1]; c++ {
					if err := add(c); err != nil {
						return nil, err
					}
				}
			}
			continue
		}
		lo, hi := item, item
		if i := strings.Index(item[1:], "-"); i >= 0 {
			lo, hi = item[:i+1], item[i+2:]
		}
		a, err := parseCodepoint(lo)
		if err != nil {
			return nil, err
		}
		b, err := parseCodepoint(hi)
		if err != nil {
			return nil, err
		}
		if b < a {
			return nil, fmt.Errorf("charset range %q runs backwards", item)
		}
		if int(b-a) >= maxCharset {
			return nil, fmt.Errorf("charset range %q holds more than %d characters", item, maxCharset)
		}
		for c := a; c <= b; c++ {
			if err := add(c); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func parseCodepoint(s string) (rune, error) {
	s = strings.TrimSpace(s)
	base, digits := 10, s
	switch {
	case strings.HasPrefix(s, "0x"), strings.HasPrefix(s, "0X"), strings.HasPrefix(s, "U+"), strings.HasPrefix(s, "u+"):
		base, digits = 16, s[2:]
	}
	v, err := strconv.ParseUint(digits, base, 32)
	if err != nil || v > unicode.MaxRune {
		return 0, fmt.Errorf("charset entry %q is not a preset (%s), code point or range", s, strings.Join(PresetNames(), ", "))
	}
	return rune(v), nil
}

// CharsetFromText returns the distinct characters of text, leaving out control characters and the byte order mark.
func CharsetFromText(text string) []rune {
	return slices.Compact(slices.Sorted(slices.Values(CharsetOrderFromText(text))))
}

// CharsetOrderFromText returns the characters of text in order, repeats included, leaving out control characters, such as line breaks, and the byte order mark.
func CharsetOrderFromText(text string) []rune {
	var out []rune
	for _, r := range text {
		if r == utf8.RuneError || r == 0xFEFF || unicode.IsControl(r) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// ParseFont parses TrueType or OpenType data, taking the first font of a collection.
func ParseFont(data []byte) (*sfnt.Font, error) {
	f, err := sfnt.Parse(data)
	if err == nil {
		return f, nil
	}
	c, cerr := sfnt.ParseCollection(data)
	if cerr != nil {
		return nil, fmt.Errorf("parse font: %w", err)
	}
	return c.Font(0)
}

// Build bakes an atlas of chars from the font data.
func Build(data []byte, chars []rune, opts Options) (*Atlas, error) {
	mode, err := ParseMode(opts.Mode)
	if err != nil {
		return nil, err
	}
	if opts.EmSize <= 0 || opts.EmSize > 1024 {
		return nil, fmt.Errorf("em size must be in (0, 1024] pixels, got %g", opts.EmSize)
	}
	pxRange := opts.PxRange
	if mode == ModeAlpha {
		pxRange = 0
	} else if pxRange <= 0 || pxRange > 64 {
		return nil, fmt.Errorf("pixel range must be in (0, 64], got %g", pxRange)
	}
	if opts.Padding < 0 {
		return nil, fmt.Errorf("padding must be >= 0, got %d", opts.Padding)
	}
	if opts.MaxSize == 0 {
		opts.MaxSize = DefaultMaxSize
	}
	if len(chars) == 0 {
		return nil, errors.New("the charset is empty")
	}
	f, err := ParseFont(data)
	if err != nil {
		return nil, err
	}

	var b sfnt.Buffer
	upem := float64(f.UnitsPerEm())
	// A ppem equal to the units per em returns raw font units, so outlines and metrics stay exact.
	ppem := fixed.Int26_6(f.UnitsPerEm())
	a := &Atlas{Mode: mode, EmSize: opts.EmSize, PxRange: pxRange, Padding: opts.Padding}
	if name, err := f.Name(&b, sfnt.NameIDFamily); err == nil {
		a.Family = name
	}
	m, err := f.Metrics(&b, ppem, font.HintingNone)
	if err != nil {
		return nil, fmt.Errorf("font metrics: %w", err)
	}
	a.Metrics = Metrics{
		LineHeight: float64(m.Height) / upem,
		Ascender:   float64(m.Ascent) / upem,
		Descender:  -float64(m.Descent) / upem,
	}
	if post := f.PostTable(); post != nil {
		a.Metrics.UnderlineY = float64(post.UnderlinePosition) / upem
		a.Metrics.UnderlineThickness = float64(post.UnderlineThickness) / upem
	}

	for _, r := range slices.Compact(slices.Sorted(slices.Values(chars))) {
		gi, err := f.GlyphIndex(&b, r)
		if err != nil {
			return nil, fmt.Errorf("glyph index of U+%04X: %w", r, err)
		}
		if gi == 0 {
			a.Missing = append(a.Missing, r)
			continue
		}
		segs, err := f.LoadGlyph(&b, gi, ppem, nil)
		if err != nil {
			return nil, fmt.Errorf("outline of U+%04X: %w", r, err)
		}
		adv, err := f.GlyphAdvance(&b, gi, ppem, font.HintingNone)
		if err != nil {
			return nil, fmt.Errorf("advance of U+%04X: %w", r, err)
		}
		a.Glyphs = append(a.Glyphs, Glyph{Unicode: r, Index: gi, Advance: float64(adv) / upem, shape: shapeFromSegments(segs, upem)})
	}
	if len(a.Glyphs) == 0 {
		return nil, errors.New("the font has none of the requested characters")
	}

	if err := a.kern(f, &b, ppem, upem); err != nil {
		return nil, err
	}
	if err := a.bake(opts); err != nil {
		return nil, err
	}
	return a, nil
}

// shapeFromSegments converts sfnt segments in font units, Y down, to an em-space shape, Y up, dropping degenerate edges and closing open contours.
func shapeFromSegments(segs sfnt.Segments, upem float64) shape {
	pt := func(p fixed.Point26_6) vec { return vec{float64(p.X) / upem, -float64(p.Y) / upem} }
	var s shape
	var cur contour
	var start, pen vec
	flush := func() {
		if len(cur.edges) > 0 && pen != start {
			cur.edges = append(cur.edges, edge{order: 1, p: [4]vec{pen, start}})
		}
		if len(cur.edges) > 0 {
			s.contours = append(s.contours, cur)
		}
		cur = contour{}
	}
	for _, seg := range segs {
		e := edge{p: [4]vec{pen}}
		switch seg.Op {
		case sfnt.SegmentOpMoveTo:
			flush()
			start = pt(seg.Args[0])
			pen = start
			continue
		case sfnt.SegmentOpLineTo:
			e.order = 1
		case sfnt.SegmentOpQuadTo:
			e.order = 2
		case sfnt.SegmentOpCubeTo:
			e.order = 3
		}
		degenerate := true
		for i := 1; i <= e.order; i++ {
			e.p[i] = pt(seg.Args[i-1])
			if e.p[i] != pen {
				degenerate = false
			}
		}
		if degenerate {
			continue
		}
		cur.edges = append(cur.edges, e)
		pen = e.end()
	}
	flush()
	s.orient()
	return s
}

// kern queries every ordered pair of the atlas's glyphs; sfnt reads the GPOS pair adjustments when the font has them and the kern table otherwise.
func (a *Atlas) kern(f *sfnt.Font, b *sfnt.Buffer, ppem fixed.Int26_6, upem float64) error {
	if len(a.Glyphs) > maxKerningGlyphs {
		a.KerningNote = fmt.Sprintf("kerning skipped: more than %d glyphs", maxKerningGlyphs)
		return nil
	}
	for _, g0 := range a.Glyphs {
		for _, g1 := range a.Glyphs {
			k, err := f.Kern(b, g0.Index, g1.Index, ppem, font.HintingNone)
			if errors.Is(err, sfnt.ErrNotFound) || (err == nil && k == 0) {
				continue
			}
			if err != nil {
				return fmt.Errorf("kerning U+%04X U+%04X: %w", g0.Unicode, g1.Unicode, err)
			}
			a.Kerning = append(a.Kerning, Kerning{First: g0.Unicode, Second: g1.Unicode, Advance: float64(k) / upem})
		}
	}
	if len(a.Kerning) == 0 {
		a.KerningNote = "the font has no pair kerning in a kern table or GPOS PairPos lookup for these characters"
	}
	return nil
}

// bake colours, places and renders every glyph, then packs the cells.
func (a *Atlas) bake(opts Options) error {
	margin := a.PxRange / 2
	scale := a.EmSize
	var outlined []int
	for i := range a.Glyphs {
		g := &a.Glyphs[i]
		bb := g.shape.bounds()
		if bb.empty() {
			continue
		}
		left := int(math.Floor(bb.l*scale - margin))
		bottom := int(math.Floor(bb.b*scale - margin))
		right := max(int(math.Ceil(bb.r*scale+margin)), left+1)
		top := max(int(math.Ceil(bb.t*scale+margin)), bottom+1)
		g.cell = cell{left: left, bottom: bottom, w: right - left, h: top - bottom, scale: scale}
		if a.Mode == ModeMSDF || a.Mode == ModeMTSDF {
			g.shape.colorEdges()
		}
		outlined = append(outlined, i)
	}
	if len(outlined) == 0 {
		return errors.New("none of the requested characters has an outline")
	}

	images := make([]*image.NRGBA, len(a.Glyphs))
	var wg sync.WaitGroup
	next := make(chan int)
	for range min(runtime.GOMAXPROCS(0), len(outlined)) {
		wg.Go(func() {
			for i := range next {
				images[i] = a.renderCell(&a.Glyphs[i])
			}
		})
	}
	for _, i := range outlined {
		next <- i
	}
	close(next)
	wg.Wait()

	return a.pack(opts, outlined, images)
}

// pack places the cells of the outlined glyphs, whose pixels images holds by glyph index, in one atlas and sets each glyph's rectangle and bounds.
func (a *Atlas) pack(opts Options, outlined []int, images []*image.NRGBA) error {
	scale := a.EmSize
	// The packer only places the cells: its draw converts through premultiplied colour, which would lose the distance channels under a zero MTSDF alpha, and an image font's exact colours under partial alpha, so the cells are copied here.
	inputs := make([]mediasprite.SpriteAtlasInput, 0, len(outlined))
	for _, i := range outlined {
		c := a.Glyphs[i].cell
		inputs = append(inputs, mediasprite.SpriteAtlasInput{Name: glyphKey(i), Image: image.NewNRGBA(image.Rect(0, 0, c.w, c.h))})
	}
	packed, err := mediasprite.PackSpriteAtlas(inputs, mediasprite.SpriteAtlasOptions{MaxSize: opts.MaxSize, Pad: opts.Padding, Pow2: opts.Pow2})
	if err != nil {
		return err
	}
	a.Image = image.NewNRGBA(image.Rect(0, 0, packed.Width, packed.Height))
	a.Efficiency = packed.Efficiency
	for _, e := range packed.Entries {
		i, _ := strconv.Atoi(e.Name)
		g := &a.Glyphs[i]
		src := images[i]
		for y := range e.Frame.H {
			d := a.Image.PixOffset(e.Frame.X, e.Frame.Y+y)
			copy(a.Image.Pix[d:d+e.Frame.W*4], src.Pix[src.PixOffset(0, y):][:e.Frame.W*4])
		}
		g.Rect = e.Frame
		c := g.cell
		g.Plane = &Bounds{
			Left:   (float64(c.left) + 0.5) / scale,
			Bottom: (float64(c.bottom) + 0.5) / scale,
			Right:  (float64(c.left+c.w) - 0.5) / scale,
			Top:    (float64(c.bottom+c.h) - 0.5) / scale,
		}
		hh := float64(packed.Height)
		g.Atlas = &Bounds{
			Left:   float64(e.Frame.X) + 0.5,
			Bottom: hh - float64(e.Frame.Y+e.Frame.H) + 0.5,
			Right:  float64(e.Frame.X+e.Frame.W) - 0.5,
			Top:    hh - float64(e.Frame.Y) - 0.5,
		}
	}
	return nil
}

// glyphKey names a glyph for the packer by its index, zero-padded so names sort in index order.
func glyphKey(i int) string { return fmt.Sprintf("%08d", i) }

func (a *Atlas) renderCell(g *Glyph) *image.NRGBA {
	c := g.cell
	img := image.NewNRGBA(image.Rect(0, 0, c.w, c.h))
	switch a.Mode {
	case ModeAlpha:
		cov := coverage(&g.shape, c)
		for i, v := range cov.Pix {
			img.Pix[4*i], img.Pix[4*i+1], img.Pix[4*i+2], img.Pix[4*i+3] = 255, 255, 255, v
		}
	case ModeSDF:
		f := sdfField(&g.shape, c, a.PxRange)
		for i, v := range f.v {
			b := toByte(v)
			img.Pix[4*i], img.Pix[4*i+1], img.Pix[4*i+2], img.Pix[4*i+3] = b, b, b, b
		}
	default:
		f := msdfField(&g.shape, c, a.PxRange, a.Mode == ModeMTSDF)
		for i := range c.w * c.h {
			px := f.v[i*f.channels:][:f.channels]
			img.Pix[4*i], img.Pix[4*i+1], img.Pix[4*i+2], img.Pix[4*i+3] = toByte(px[0]), toByte(px[1]), toByte(px[2]), 255
			if f.channels == 4 {
				img.Pix[4*i+3] = toByte(px[3])
			}
		}
	}
	return img
}

// Width and Height of the atlas image.
func (a *Atlas) Width() int  { return a.Image.Bounds().Dx() }
func (a *Atlas) Height() int { return a.Image.Bounds().Dy() }

func (a *Atlas) glyph(r rune) *Glyph {
	i, ok := slices.BinarySearchFunc(a.Glyphs, r, func(g Glyph, r rune) int { return int(g.Unicode - r) })
	if !ok {
		return nil
	}
	return &a.Glyphs[i]
}

func (a *Atlas) kerning(first, second rune) float64 {
	i, ok := slices.BinarySearchFunc(a.Kerning, [2]rune{first, second}, func(k Kerning, p [2]rune) int {
		if k.First != p[0] {
			return int(k.First - p[0])
		}
		return int(k.Second - p[1])
	})
	if !ok {
		return 0
	}
	return a.Kerning[i].Advance
}
