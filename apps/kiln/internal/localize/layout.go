package localize

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"
)

// SizeStep is the granularity in pixels of the auto-shrink search: the fitted size is the largest multiple of it below the maximum (or the maximum itself) at which the text fits.
const SizeStep = 0.5

// Horizontal alignments; start and end follow each paragraph's direction.
const (
	AlignStart  = "start"
	AlignEnd    = "end"
	AlignLeft   = "left"
	AlignRight  = "right"
	AlignCenter = "center"
)

// Vertical alignments of the text block in its box.
const (
	VAlignTop    = "top"
	VAlignMiddle = "middle"
	VAlignBottom = "bottom"
)

// Style is how one text box lays its text out. Sizes are em sizes in pixels.
type Style struct {
	Width, Height    float64
	MinSize, MaxSize float64
	Align, VAlign    string
	Direction        string // DirAuto, DirLTR or DirRTL
	MaxLines         int    // 0 for no limit beyond the height
	LineSpacing      float64
}

// Placed is one glyph at its pen position in pixels from the box's top left, on its baseline.
type Placed struct {
	Font  int
	Index uint16
	X, Y  float64
}

// Fit is the layout of one text in one box.
type Fit struct {
	Size      float64 // em size in pixels
	Lines     []string
	Widths    []float64 // pixel width of each line, trailing spaces excluded
	Height    float64   // pixel height of the text block
	Overflow  bool      // the text does not fit even at MinSize
	Reason    string    // why it overflows
	Direction string    // of the first paragraph
	Missing   []rune    // runes no font of the chain has, sorted
	Glyphs    []Placed
}

// paragraph is one line of the source text, shaped and resolved for direction, with the break opportunities line wrapping may use.
type paragraph struct {
	runes   []rune // shaped, logical order
	levels  []uint8
	dir     string
	glyphs  []glyph
	ok      []bool // the rune has a glyph
	breakAt []bool // a line may end after this rune
}

// Layout fits text into a box of style st, shrinking from MaxSize toward MinSize until it fits.
func Layout(c *Chain, text string, st Style) (Fit, error) {
	if st.MinSize <= 0 || st.MaxSize < st.MinSize {
		return Fit{}, fmt.Errorf("localize: size range [%g, %g] must be positive and ascending", st.MinSize, st.MaxSize)
	}
	if st.Width <= 0 || st.Height <= 0 {
		return Fit{}, fmt.Errorf("localize: box %gx%g must have a positive size", st.Width, st.Height)
	}
	if st.LineSpacing <= 0 {
		st.LineSpacing = 1
	}
	var paras []paragraph
	missing := map[rune]bool{}
	for _, src := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		p := prepare(c, []rune(src), st.Direction)
		for i, r := range p.runes {
			if !p.ok[i] && !invisible(r) {
				missing[r] = true
			}
		}
		paras = append(paras, p)
	}
	fit := Fit{Direction: paras[0].dir}
	for r := range missing {
		fit.Missing = append(fit.Missing, r)
	}
	slices.Sort(fit.Missing)

	size := st.MaxSize
	for {
		lines, ok, reason := wrapAll(c, paras, st, size)
		if ok || size <= st.MinSize {
			fit.Size = size
			fit.Overflow = !ok
			fit.Reason = reason
			place(c, &fit, paras, lines, st)
			return fit, nil
		}
		// Step down the grid of SizeStep multiples, ending at the minimum exactly.
		next := math.Ceil(size/SizeStep)*SizeStep - SizeStep
		size = max(st.MinSize, next)
	}
}

func prepare(c *Chain, src []rune, dir string) paragraph {
	runes := ShapeArabic(src)
	if dir == "" || dir == DirAuto {
		dir = ParagraphDirection(runes)
	}
	p := paragraph{runes: runes, dir: dir, levels: BidiLevels(runes, dir)}
	p.glyphs = make([]glyph, len(runes))
	p.ok = make([]bool, len(runes))
	for i, r := range runes {
		if invisible(r) {
			continue
		}
		p.glyphs[i], p.ok[i] = c.lookup(r)
	}
	p.breakAt = make([]bool, len(runes))
	for i := range runes {
		if i+1 < len(runes) {
			p.breakAt[i] = canBreak(runes[i], runes[i+1])
		}
	}
	return p
}

// canBreak reports whether a line may end between a and b: after a run of spaces, and between characters of scripts written without spaces (Han, kana) unless a closing mark follows or an opening mark precedes, as Japanese kinsoku rules ask. Thai and other scripts that need a dictionary to find word ends break only at spaces.
func canBreak(a, b rune) bool {
	if unicode.IsSpace(b) || b == 0x00A0 || b == 0x202F || b == 0x2060 || a == 0x00A0 || a == 0x202F || a == 0x2060 {
		return false
	}
	if unicode.IsSpace(a) {
		return true
	}
	if noBreakBefore(b) || noBreakAfter(a) {
		return false
	}
	return breaksPerCharacter(a) || breaksPerCharacter(b)
}

// breaksPerCharacter reports runes of scripts that wrap between any two characters: Han, Hiragana, Katakana, CJK punctuation and fullwidth forms.
func breaksPerCharacter(r rune) bool {
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) ||
		(r >= 0x3000 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFFEF) || r == 0x30FC
}

func noBreakBefore(r rune) bool {
	return strings.ContainsRune("、。，．・：；？！ー）」』】〕〉》｝］)]}>,.;:!?%‰々ゝゞヽヾぁぃぅぇぉっゃゅょゎァィゥェォッャュョヮヵヶ", r)
}

func noBreakAfter(r rune) bool {
	return strings.ContainsRune("（「『【〔〈《｛［([{<", r)
}

// line is a span [start, end) of one paragraph's runes.
type line struct {
	para, start, end int
	width            float64 // ems, trailing spaces excluded
}

// wrapAll breaks every paragraph into lines at size and reports whether they fit the box.
func wrapAll(c *Chain, paras []paragraph, st Style, size float64) ([]line, bool, string) {
	maxW := st.Width / size
	var lines []line
	reason := ""
	for pi, p := range paras {
		for _, l := range wrap(c, p, maxW) {
			l.para = pi
			if l.width > maxW+1e-9 && reason == "" {
				reason = fmt.Sprintf("%q is %.1fpx wide, wider than the box (%gpx) and has no break opportunity", string(p.runes[l.start:l.end]), l.width*size, st.Width)
			}
			lines = append(lines, l)
		}
	}
	if reason != "" {
		return lines, false, reason
	}
	if st.MaxLines > 0 && len(lines) > st.MaxLines {
		return lines, false, fmt.Sprintf("needs %d lines, more than maxLines %d", len(lines), st.MaxLines)
	}
	if h := blockHeight(c, len(lines), st, size); h > st.Height+1e-9 {
		return lines, false, fmt.Sprintf("%d lines are %.1fpx tall, taller than the box (%gpx)", len(lines), h, st.Height)
	}
	return lines, true, ""
}

// blockHeight is the pixel height of n lines: the primary font's ascent and descent plus n-1 line advances.
func blockHeight(c *Chain, n int, st Style, size float64) float64 {
	f := c.Fonts[0]
	return (f.ascent + f.descent + float64(max(0, n-1))*f.lineSpace*st.LineSpacing) * size
}

// wrap breaks a paragraph greedily at its break opportunities into lines no wider than maxW ems where it can.
func wrap(c *Chain, p paragraph, maxW float64) []line {
	n := len(p.runes)
	if n == 0 {
		return []line{{}}
	}
	var out []line
	for start := 0; start < n; {
		end := -1
		for e := start + 1; e <= n; e++ {
			if e < n && !p.breakAt[e-1] {
				continue
			}
			if measure(c, p, start, e) <= maxW+1e-9 {
				end = e
				continue
			}
			if end < 0 {
				end = e // the first span is wider than the box on its own: the line overflows
			}
			break
		}
		out = append(out, line{start: start, end: end, width: measure(c, p, start, end)})
		start = end
	}
	return out
}

// measure returns the advance width in ems of runes [start, end) of p, trailing spaces excluded.
func measure(c *Chain, p paragraph, start, end int) float64 {
	for end > start && unicode.IsSpace(p.runes[end-1]) {
		end--
	}
	w := 0.0
	var prev glyph
	havePrev := false
	for i := start; i < end; i++ {
		if !p.ok[i] {
			continue
		}
		g := p.glyphs[i]
		if havePrev {
			w += c.kern(prev, g)
		}
		w += g.advance
		prev, havePrev = g, true
	}
	return w
}

// place positions the glyphs of every line in visual order inside the box.
func place(c *Chain, fit *Fit, paras []paragraph, lines []line, st Style) {
	size := fit.Size
	f := c.Fonts[0]
	fit.Height = blockHeight(c, len(lines), st, size)
	top := 0.0
	switch st.VAlign {
	case VAlignTop:
	case VAlignBottom:
		top = st.Height - fit.Height
	default:
		top = (st.Height - fit.Height) / 2
	}
	for li, l := range lines {
		p := paras[l.para]
		fit.Lines = append(fit.Lines, strings.TrimRightFunc(string(p.runes[l.start:l.end]), unicode.IsSpace))
		w := l.width * size
		fit.Widths = append(fit.Widths, w)
		baseline := top + (f.ascent+float64(li)*f.lineSpace*st.LineSpacing)*size
		x := 0.0
		align := st.Align
		switch align {
		case AlignStart, "":
			align = AlignLeft
			if p.dir == DirRTL {
				align = AlignRight
			}
		case AlignEnd:
			align = AlignRight
			if p.dir == DirRTL {
				align = AlignLeft
			}
		}
		switch align {
		case AlignRight:
			x = st.Width - w
		case AlignCenter:
			x = (st.Width - w) / 2
		}
		// Trailing spaces stay at the logical end of the line, so they are left out before reordering.
		end := l.end
		for end > l.start && unicode.IsSpace(p.runes[end-1]) {
			end--
		}
		levels := p.levels[l.start:end]
		var prev glyph
		havePrev := false
		for _, vi := range visualIndices(levels) {
			i := l.start + vi
			if !p.ok[i] {
				continue
			}
			g := p.glyphs[i]
			if levels[vi]%2 == 1 {
				if m, ok := mirrored[p.runes[i]]; ok {
					if mg, ok := c.lookup(m); ok {
						g = mg
					}
				}
			}
			if havePrev {
				x += c.kern(prev, g) * size
			}
			fit.Glyphs = append(fit.Glyphs, Placed{Font: g.font, Index: uint16(g.index), X: x, Y: baseline})
			x += g.advance * size
			prev, havePrev = g, true
		}
	}
}
