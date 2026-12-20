package fontatlas

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"image/color"
	"maps"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// ModePixel is the type of an image font whose pixels are each opaque or fully transparent, drawn without smoothing.
const ModePixel = "pixel"

// Slicings of a glyph sheet.
const (
	SliceGrid      = "grid"      // a number of columns and rows
	SliceCell      = "cell"      // a cell size
	SliceSeparator = "separator" // the runs between full rows and columns of a guide colour
	SliceGaps      = "gaps"      // the runs between fully transparent rows and columns
)

// SheetOptions configures BuildFromImage.
type SheetOptions struct {
	File string // the sheet's path, named by diagnostics
	Name string // the font's face name
	Mode string // ModePixel (the default) or ModeAlpha
	// Columns and Rows split the sheet into a grid, and CellW and CellH cut cells of that size; with neither, the cells are detected.
	Columns, Rows int
	CellW, CellH  int
	Spacing       int // pixels between fixed cells
	Margin        int // pixels around the fixed cells
	// Separator is the guide colour. With fixed cells its pixels are background; otherwise the cells are the runs between its full rows and columns. Nil, without fixed cells, takes the top-left pixel's colour when that pixel is not transparent and detects the cells by fully transparent gaps when it is.
	Separator     *color.NRGBA
	Baseline      int  // the row glyphs stand on, from 0 at the top of their cell; negative finds it
	LetterSpacing int  // pixels between glyphs, added to each glyph's width for its advance
	SpaceWidth    int  // the space's advance in pixels; negative for the default
	Monospace     bool // every glyph advances as far as the widest
	Padding       int
	MaxSize       int
	Pow2          bool
}

// SheetInfo says how BuildFromImage read a sheet; sizes are in pixels.
type SheetInfo struct {
	Slicing   string `json:"slicing"`
	Separator string `json:"separator,omitempty"` // #rrggbb or #rrggbbaa, the guide or background colour
	Cells     int    `json:"cells"`
	CellW     int    `json:"cellWidth,omitempty"` // fixed cells only
	CellH     int    `json:"cellHeight,omitempty"`
	// Baselines holds the baseline row of each row of cells, from 0 at its top.
	Baselines    []int `json:"baselines"`
	LineHeight   int   `json:"lineHeight"`
	Base         int   `json:"base"`
	SpaceAdvance int   `json:"spaceAdvance"`
}

// ParseSheetMode validates an image font's type: pixel, the default, or alpha.
func ParseSheetMode(raw string) (string, error) {
	switch m := strings.ToLower(strings.TrimSpace(raw)); m {
	case ModePixel, "":
		return ModePixel, nil
	case ModeAlpha:
		return m, nil
	}
	return "", fmt.Errorf("unknown image font type %q (want pixel or alpha)", raw)
}

// sheetCell is a cell of the sheet, [x0, x1) x [y0, y1), in row row of cells.
type sheetCell struct {
	x0, y0, x1, y1 int
	row            int
}

// ink is the part of a cell that holds pixels, relative to the cell; soft marks pixels that are neither opaque nor transparent.
type ink struct {
	x0, x1, top, bottom int // columns [x0, x1), rows top to bottom inclusive
	empty, soft         bool
}

type sheet struct {
	img *image.NRGBA
	sep *color.NRGBA
	// bySep splits detected cells at the separator colour; otherwise at fully transparent pixels.
	bySep bool
}

func (s *sheet) isSep(x, y int) bool {
	if s.sep == nil {
		return false
	}
	p := s.img.Pix[s.img.PixOffset(x, y):]
	return p[0] == s.sep.R && p[1] == s.sep.G && p[2] == s.sep.B && p[3] == s.sep.A
}

func (s *sheet) alpha(x, y int) uint8 { return s.img.Pix[s.img.PixOffset(x, y)+3] }

// inked reports whether the pixel is part of a glyph: not transparent and not the separator colour.
func (s *sheet) inked(x, y int) bool { return s.alpha(x, y) != 0 && !s.isSep(x, y) }

// guide reports whether the pixel splits detected cells.
func (s *sheet) guide(x, y int) bool {
	if s.bySep {
		return s.isSep(x, y)
	}
	return s.alpha(x, y) == 0
}

func (s *sheet) ink(c sheetCell) ink {
	b := ink{x0: c.x1, x1: c.x0, top: c.y1, bottom: c.y0 - 1, empty: true}
	for y := c.y0; y < c.y1; y++ {
		for x := c.x0; x < c.x1; x++ {
			if !s.inked(x, y) {
				continue
			}
			b.empty = false
			b.x0, b.x1 = min(b.x0, x), max(b.x1, x+1)
			b.top, b.bottom = min(b.top, y), max(b.bottom, y)
			if s.alpha(x, y) != 255 {
				b.soft = true
			}
		}
	}
	if b.empty {
		return ink{empty: true}
	}
	b.x0, b.x1, b.top, b.bottom = b.x0-c.x0, b.x1-c.x0, b.top-c.y0, b.bottom-c.y0
	return b
}

// crop copies the inked part of a cell, clearing separator pixels.
func (s *sheet) crop(c sheetCell, b ink) *image.NRGBA {
	w, h := b.x1-b.x0, b.bottom-b.top+1
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			sx, sy := c.x0+b.x0+x, c.y0+b.top+y
			if s.isSep(sx, sy) {
				continue
			}
			copy(out.Pix[out.PixOffset(x, y):][:4], s.img.Pix[s.img.PixOffset(sx, sy):][:4])
		}
	}
	return out
}

// toNRGBA copies an image to non-premultiplied 8-bit colour with its origin at 0,0; NRGBA and paletted PNGs keep their exact values.
func toNRGBA(src image.Image) *image.NRGBA {
	b := src.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := range b.Dy() {
		for x := range b.Dx() {
			c := color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			copy(out.Pix[out.PixOffset(x, y):][:4], []uint8{c.R, c.G, c.B, c.A})
		}
	}
	return out
}

func hexColor(c color.NRGBA) string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

func charName(r rune) string { return fmt.Sprintf("%#U", r) }

// fixedSpan splits n pixels into count cells of size with spacing between them and margin around them: given count, it returns the size; given size, the count.
func fixedSpan(axis string, n, count, size, spacing, margin int) (int, int, error) {
	if count > 0 {
		avail := n - 2*margin - (count-1)*spacing
		if avail < count || avail%count != 0 {
			return 0, 0, fmt.Errorf("the sheet's %d pixel %s does not split into %d cells with %d pixels between them and %d around them", n, axis, count, spacing, margin)
		}
		return count, avail / count, nil
	}
	count = (n - 2*margin + spacing) / (size + spacing)
	if count < 1 {
		return 0, 0, fmt.Errorf("the sheet's %d pixel %s holds no %d pixel cell with a %d pixel margin", n, axis, size, margin)
	}
	return count, size, nil
}

// BuildFromImage makes an image font from a glyph sheet: chars, in order, take the cells read left to right and top to bottom, and each glyph is the cell's pixels trimmed to its ink, copied exactly. Diagnostics report the sheet's problems; the error is for a sheet or charset no font can come from.
func BuildFromImage(src image.Image, chars []rune, opts SheetOptions) (*Atlas, *SheetInfo, []diag.Diagnostic, error) {
	mode, err := ParseSheetMode(opts.Mode)
	if err != nil {
		return nil, nil, nil, err
	}
	if len(chars) == 0 {
		return nil, nil, nil, errors.New("the charset is empty")
	}
	seen := map[rune]bool{}
	for _, r := range chars {
		if seen[r] {
			return nil, nil, nil, fmt.Errorf("the charset lists %s twice; each character takes the next cell, so list it once", charName(r))
		}
		seen[r] = true
	}
	if opts.Spacing < 0 || opts.Margin < 0 || opts.LetterSpacing < 0 || opts.Padding < 0 {
		return nil, nil, nil, errors.New("spacing, margin, letter spacing and padding must be 0 or more")
	}
	if opts.MaxSize == 0 {
		opts.MaxSize = DefaultMaxSize
	}
	s := &sheet{img: toNRGBA(src), sep: opts.Separator}
	w, h := s.img.Bounds().Dx(), s.img.Bounds().Dy()
	if w == 0 || h == 0 {
		return nil, nil, nil, errors.New("the sheet is empty")
	}
	info := &SheetInfo{}
	fixed := opts.Columns > 0 || opts.Rows > 0 || opts.CellW > 0 || opts.CellH > 0
	var cells []sheetCell
	var rowH []int // height of each row of cells
	var ds []diag.Diagnostic
	located := func(sev, code string, cell int, r rune, msg, fix string) {
		d := diag.Diagnostic{Severity: sev, Code: code, Stage: diag.StageBuild, File: opts.File, Field: fmt.Sprintf("cells[%d]", cell), Message: msg, Fix: fix}
		if r >= 0 {
			d.Object = charName(r)
		}
		ds = append(ds, d)
	}

	if fixed {
		info.Slicing = SliceCell
		if opts.Columns > 0 || opts.Rows > 0 {
			info.Slicing = SliceGrid
			if opts.Columns <= 0 || opts.Rows <= 0 || opts.CellW > 0 || opts.CellH > 0 {
				return nil, nil, nil, errors.New("a grid needs columns and rows, and no cell size")
			}
		} else if opts.CellW <= 0 || opts.CellH <= 0 {
			return nil, nil, nil, errors.New("a cell size needs a width and a height")
		}
		cols, cw, err := fixedSpan("width", w, opts.Columns, opts.CellW, opts.Spacing, opts.Margin)
		if err != nil {
			return nil, nil, nil, err
		}
		rows, ch, err := fixedSpan("height", h, opts.Rows, opts.CellH, opts.Spacing, opts.Margin)
		if err != nil {
			return nil, nil, nil, err
		}
		if opts.Baseline >= ch {
			return nil, nil, nil, fmt.Errorf("baseline row %d is outside the %d pixel tall cells", opts.Baseline, ch)
		}
		info.CellW, info.CellH = cw, ch
		for r := range rows {
			rowH = append(rowH, ch)
			for c := range cols {
				x0, y0 := opts.Margin+c*(cw+opts.Spacing), opts.Margin+r*(ch+opts.Spacing)
				cells = append(cells, sheetCell{x0: x0, y0: y0, x1: x0 + cw, y1: y0 + ch, row: r})
			}
		}
		// Ink between or around the cells belongs to the nearest cell's glyph, which then spills over its border.
		spill := map[int]int{}
		for y := range h {
			for x := range w {
				cx, cy := x-opts.Margin, y-opts.Margin
				c, r := min(max(cx, 0)/(cw+opts.Spacing), cols-1), min(max(cy, 0)/(ch+opts.Spacing), rows-1)
				if cx >= 0 && cy >= 0 && cx-c*(cw+opts.Spacing) < cw && cy-r*(ch+opts.Spacing) < ch {
					continue
				}
				if s.inked(x, y) {
					spill[r*cols+c]++
				}
			}
		}
		for _, i := range slices.Sorted(maps.Keys(spill)) {
			r := rune(-1)
			if i < len(chars) {
				r = chars[i]
			}
			c := cells[i]
			located(diag.Warning, diag.CodeFontatlasCellOverflow, i, r,
				fmt.Sprintf("%d pixels next to the %dx%d cell at %d,%d lie in the spacing or margin outside it and are left out", spill[i], c.x1-c.x0, c.y1-c.y0, c.x0, c.y0),
				"keep each glyph inside its cell, or set -grid, -cell, -spacing and -margin to the sheet's layout")
		}
	} else {
		if opts.Separator == nil && s.img.Pix[3] != 0 {
			c := color.NRGBA{s.img.Pix[0], s.img.Pix[1], s.img.Pix[2], s.img.Pix[3]}
			s.sep = &c
		}
		s.bySep = s.sep != nil
		info.Slicing = SliceGaps
		if s.bySep {
			info.Slicing = SliceSeparator
		}
		for y0 := 0; y0 < h; {
			if s.rowGuide(y0, 0, w) {
				y0++
				continue
			}
			y1 := y0 + 1
			for y1 < h && !s.rowGuide(y1, 0, w) {
				y1++
			}
			row := len(rowH)
			rowH = append(rowH, y1-y0)
			for x0 := 0; x0 < w; {
				if s.colGuide(x0, y0, y1) {
					x0++
					continue
				}
				x1 := x0 + 1
				for x1 < w && !s.colGuide(x1, y0, y1) {
					x1++
				}
				cells = append(cells, sheetCell{x0: x0, y0: y0, x1: x1, y1: y1, row: row})
				x0 = x1
			}
			y0 = y1
		}
	}
	if s.sep != nil {
		info.Separator = hexColor(*s.sep)
	}
	info.Cells = len(cells)

	// Transparent gaps cannot find an empty cell, so the space takes none.
	slots := chars
	if info.Slicing == SliceGaps {
		slots = slices.DeleteFunc(slices.Clone(chars), func(r rune) bool { return r == ' ' })
	}
	inks := make([]ink, len(cells))
	for i, c := range cells {
		inks[i] = s.ink(c)
	}
	sev := diag.Warning
	if !fixed {
		sev = diag.Error
	}
	var missing []rune
	if len(slots) > len(cells) {
		rest := slots[len(cells):]
		missing = append(missing, rest...)
		names := make([]string, 0, min(len(rest), 8))
		for _, r := range rest[:min(len(rest), 8)] {
			names = append(names, charName(r))
		}
		more := ""
		if len(rest) > 8 {
			more = fmt.Sprintf(" and %d more", len(rest)-8)
		}
		located(sev, diag.CodeFontatlasGlyphCount, len(cells), rest[0],
			fmt.Sprintf("the charset has %d characters for the sheet's %d cells; %s%s have no cell and are left out", len(slots), len(cells), strings.Join(names, ", "), more),
			"list the sheet's characters in its order with -charset or -charset-file, or fix the slicing")
	} else if extra := len(cells) - len(slots); extra > 0 {
		first, drawn := -1, 0
		for i := len(slots); i < len(cells); i++ {
			if !fixed || !inks[i].empty {
				drawn++
				if first < 0 {
					first = i
				}
			}
		}
		if drawn > 0 {
			c := cells[first]
			located(sev, diag.CodeFontatlasGlyphCount, first, -1,
				fmt.Sprintf("the sheet has %d cells with pixels after the charset's %d characters, from the %dx%d cell at %d,%d, and they are left out", drawn, len(slots), c.x1-c.x0, c.y1-c.y0, c.x0, c.y0),
				"list the sheet's characters in its order with -charset or -charset-file, or fix the slicing")
		}
	}

	// The baseline is the row most glyphs stand on, the lower on a tie: in fixed cells one row for all, in detected rows one per row.
	baselines := make([]int, len(rowH))
	if opts.Baseline >= 0 {
		for i := range baselines {
			baselines[i] = opts.Baseline
		}
	} else {
		counts := make([]map[int]int, len(rowH))
		for i := range counts {
			counts[i] = map[int]int{}
		}
		for i, r := range slots[:min(len(slots), len(cells))] {
			if inks[i].empty || r == ' ' {
				continue
			}
			row := cells[i].row
			if fixed {
				row = 0
			}
			counts[row][inks[i].bottom]++
		}
		for i := range baselines {
			src := counts[i]
			if fixed {
				src = counts[0]
			}
			best, bestN := rowH[i]-1, 0
			for b, n := range src {
				if n > bestN || (n == bestN && b > best) {
					best, bestN = b, n
				}
			}
			baselines[i] = best
		}
	}
	info.Baselines = baselines
	base, descent := 1, 0
	for i, b := range baselines {
		base = max(base, b+1)
		descent = max(descent, rowH[i]-(b+1))
	}
	lineHeight := base + descent
	info.LineHeight, info.Base = lineHeight, base

	type made struct {
		g   Glyph
		img *image.NRGBA
	}
	var glyphs []made
	var soft []rune
	softCell := -1
	maxW := 0
	for i, r := range slots[:min(len(slots), len(cells))] {
		b := inks[i]
		if b.empty {
			if r == ' ' {
				continue
			}
			c := cells[i]
			missing = append(missing, r)
			located(diag.Warning, diag.CodeFontatlasEmptyCell, i, r,
				fmt.Sprintf("the %dx%d cell at %d,%d for %s has no pixels, so the font leaves the character out", c.x1-c.x0, c.y1-c.y0, c.x0, c.y0, charName(r)),
				"draw the glyph in its cell, or take the character out of the charset")
			continue
		}
		if b.soft && mode == ModePixel {
			soft = append(soft, r)
			if softCell < 0 {
				softCell = i
			}
		}
		if r != ' ' {
			maxW = max(maxW, b.x1-b.x0)
		}
	}
	if len(soft) > 0 {
		names := make([]string, 0, min(len(soft), 8))
		for _, r := range soft[:min(len(soft), 8)] {
			names = append(names, string(r))
		}
		located(diag.Warning, diag.CodeFontatlasSoftAlpha, softCell, soft[0],
			fmt.Sprintf("%d glyphs (%s) have pixels that are neither opaque nor transparent, which the pixel type keeps as drawn but marks unsmoothed", len(soft), strings.Join(names, " ")),
			"use -type alpha for a sheet with soft edges, or redraw those pixels fully opaque or fully transparent")
	}
	advance := func(w int) int {
		if opts.Monospace {
			return maxW + opts.LetterSpacing
		}
		return w + opts.LetterSpacing
	}
	spaceAdvance := opts.SpaceWidth
	if spaceAdvance < 0 {
		spaceAdvance = (maxW+1)/2 + opts.LetterSpacing
		if opts.Monospace {
			spaceAdvance = advance(0)
		}
	}
	em := float64(lineHeight)
	for i, r := range slots[:min(len(slots), len(cells))] {
		b := inks[i]
		if b.empty {
			continue
		}
		gw, gh := b.x1-b.x0, b.bottom-b.top+1
		left := 0
		if opts.Monospace {
			left = (maxW - gw) / 2
		}
		adv := advance(gw)
		if r == ' ' && opts.SpaceWidth >= 0 {
			adv = opts.SpaceWidth
		}
		bl := baselines[cells[i].row]
		g := Glyph{Unicode: r, Advance: float64(adv) / em, cell: cell{left: left, bottom: bl - b.bottom, w: gw, h: gh, scale: em}}
		glyphs = append(glyphs, made{g, s.crop(cells[i], b)})
	}
	if len(glyphs) == 0 {
		return nil, nil, ds, errors.New("no cell the charset maps holds any pixels")
	}
	// Every font gets a space, which text needs, even when the charset leaves it out; a space whose cell holds pixels is a glyph like the others.
	if !slices.ContainsFunc(glyphs, func(m made) bool { return m.g.Unicode == ' ' }) {
		glyphs = append(glyphs, made{g: Glyph{Unicode: ' ', Advance: float64(spaceAdvance) / em}})
	}
	for _, m := range glyphs {
		if m.g.Unicode == ' ' {
			info.SpaceAdvance = int(m.g.Advance*em + 0.5)
		}
	}
	slices.SortFunc(glyphs, func(a, b made) int { return cmp.Compare(a.g.Unicode, b.g.Unicode) })

	a := &Atlas{
		Mode:        mode,
		Family:      opts.Name,
		EmSize:      em,
		Padding:     opts.Padding,
		Metrics:     Metrics{LineHeight: 1, Ascender: float64(base) / em, Descender: -float64(descent) / em},
		KerningNote: "a glyph sheet has no kerning",
		Sheet:       true,
	}
	images := make([]*image.NRGBA, len(glyphs))
	var outlined []int
	for i, m := range glyphs {
		a.Glyphs = append(a.Glyphs, m.g)
		if m.img != nil {
			images[i] = m.img
			outlined = append(outlined, i)
		}
	}
	slices.Sort(missing)
	a.Missing = missing
	if err := a.pack(Options{MaxSize: opts.MaxSize, Padding: opts.Padding, Pow2: opts.Pow2}, outlined, images); err != nil {
		return nil, nil, ds, err
	}
	diag.Sort(ds)
	return a, info, ds, nil
}

func (s *sheet) rowGuide(y, x0, x1 int) bool {
	for x := x0; x < x1; x++ {
		if !s.guide(x, y) {
			return false
		}
	}
	return true
}

func (s *sheet) colGuide(x, y0, y1 int) bool {
	for y := y0; y < y1; y++ {
		if !s.guide(x, y) {
			return false
		}
	}
	return true
}

// RenderPixels draws one line of an image font's text at a whole-number scale, each texel a square block, over a background dark for light glyphs and light for dark ones.
func (a *Atlas) RenderPixels(text string, scale int) *image.NRGBA {
	scale = max(scale, 1)
	em := a.EmSize
	px := func(v float64) int { return int(v*em + 0.5) }
	base := px(a.Metrics.Ascender)
	margin := 2
	pen := 0
	type placed struct {
		g    *Glyph
		x, y int
	}
	var line []placed
	for _, r := range text {
		g := a.glyph(r)
		if g == nil {
			continue
		}
		if g.Plane != nil {
			line = append(line, placed{g, pen + g.cell.left, base - (g.cell.bottom + g.cell.h)})
		}
		pen += px(g.Advance)
	}
	w, h := (pen+2*margin)*scale, (px(a.Metrics.LineHeight)+2*margin)*scale
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	var lum, weight float64
	for i := 0; i < len(a.Image.Pix); i += 4 {
		p := a.Image.Pix[i:]
		al := float64(p[3])
		lum += al * (0.299*float64(p[0]) + 0.587*float64(p[1]) + 0.114*float64(p[2]))
		weight += al
	}
	bg := [3]float64{246, 246, 246}
	if weight > 0 && lum/weight >= 128 {
		bg = [3]float64{28, 30, 36}
	}
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = uint8(bg[0]), uint8(bg[1]), uint8(bg[2]), 255
	}
	for _, p := range line {
		rc := p.g.Rect
		for ty := range rc.H {
			for tx := range rc.W {
				src := a.Image.Pix[a.Image.PixOffset(rc.X+tx, rc.Y+ty):]
				al := float64(src[3]) / 255
				if al == 0 {
					continue
				}
				var c [4]uint8
				for k := range 3 {
					c[k] = uint8(float64(src[k])*al + bg[k]*(1-al) + 0.5)
				}
				c[3] = 255
				x0, y0 := (margin+p.x+tx)*scale, (margin+p.y+ty)*scale
				for y := y0; y < y0+scale; y++ {
					for x := x0; x < x0+scale; x++ {
						if x >= 0 && y >= 0 && x < w && y < h {
							copy(img.Pix[img.PixOffset(x, y):][:4], c[:])
						}
					}
				}
			}
		}
	}
	return img
}
