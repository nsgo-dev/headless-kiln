package fontatlas

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/text"
	"github.com/nsgo-dev/nsgo/core"
)

// pixel5x6 is a capital pixel font drawn for these tests, '#' marking ink: the first six rows sit on rows 1 to 6 of an 8x8 cell, the baseline under row 6, and a seventh row descends to row 7.
var pixel5x6 = map[rune][]string{
	' ':  {"....."},
	'!':  {"#", "#", "#", "#", ".", "#"},
	'\'': {"#", "#"},
	',':  {"..", "..", "..", "..", ".#", ".#", "#."},
	'-':  {"...", "...", "###"},
	'.':  {".", ".", ".", ".", ".", "#"},
	'0':  {".###.", "#..##", "#.#.#", "##..#", "#...#", ".###."},
	'1':  {".#.", "##.", ".#.", ".#.", ".#.", "###"},
	'2':  {".###.", "#...#", "...#.", "..#..", ".#...", "#####"},
	'3':  {"####.", "....#", ".###.", "....#", "....#", "####."},
	'4':  {"...#.", "..##.", ".#.#.", "#####", "...#.", "...#."},
	'5':  {"#####", "#....", "####.", "....#", "....#", "####."},
	'6':  {".###.", "#....", "####.", "#...#", "#...#", ".###."},
	'7':  {"#####", "....#", "...#.", "..#..", "..#..", "..#.."},
	'8':  {".###.", "#...#", ".###.", "#...#", "#...#", ".###."},
	'9':  {".###.", "#...#", "#...#", ".####", "....#", ".###."},
	':':  {".", "#", ".", ".", "#", "."},
	'?':  {".###.", "#...#", "...#.", "..#..", ".....", "..#.."},
	'A':  {".###.", "#...#", "#...#", "#####", "#...#", "#...#"},
	'B':  {"####.", "#...#", "####.", "#...#", "#...#", "####."},
	'C':  {".###.", "#...#", "#....", "#....", "#...#", ".###."},
	'D':  {"####.", "#...#", "#...#", "#...#", "#...#", "####."},
	'E':  {"#####", "#....", "####.", "#....", "#....", "#####"},
	'F':  {"#####", "#....", "####.", "#....", "#....", "#...."},
	'G':  {".###.", "#....", "#.###", "#...#", "#...#", ".###."},
	'H':  {"#...#", "#...#", "#####", "#...#", "#...#", "#...#"},
	'I':  {"###", ".#.", ".#.", ".#.", ".#.", "###"},
	'J':  {"..###", "...#.", "...#.", "...#.", "#..#.", ".##.."},
	'K':  {"#...#", "#..#.", "###..", "#..#.", "#...#", "#...#"},
	'L':  {"#....", "#....", "#....", "#....", "#....", "#####"},
	'M':  {"#...#", "##.##", "#.#.#", "#...#", "#...#", "#...#"},
	'N':  {"#...#", "##..#", "#.#.#", "#..##", "#...#", "#...#"},
	'O':  {".###.", "#...#", "#...#", "#...#", "#...#", ".###."},
	'P':  {"####.", "#...#", "#...#", "####.", "#....", "#...."},
	'Q':  {".###.", "#...#", "#...#", "#...#", "#..#.", ".##.#"},
	'R':  {"####.", "#...#", "#...#", "####.", "#..#.", "#...#"},
	'S':  {".####", "#....", ".###.", "....#", "....#", "####."},
	'T':  {"#####", "..#..", "..#..", "..#..", "..#..", "..#.."},
	'U':  {"#...#", "#...#", "#...#", "#...#", "#...#", ".###."},
	'V':  {"#...#", "#...#", "#...#", ".#.#.", ".#.#.", "..#.."},
	'W':  {"#...#", "#...#", "#...#", "#.#.#", "##.##", "#...#"},
	'X':  {"#...#", ".#.#.", "..#..", "..#..", ".#.#.", "#...#"},
	'Y':  {"#...#", ".#.#.", "..#..", "..#..", "..#..", "..#.."},
	'Z':  {"#####", "...#.", "..#..", ".#...", "#....", "#####"},
}

// pixelOrder is the sheet's order, the charset pixelCharset gives in code point order: 11 columns by 4 rows.
const (
	pixelOrder   = " !',-.0123456789:?ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	pixelCharset = "32,33,39,44-46,48-58,63,65-90"
)

// pixelInk is the colour of ink on cell row y: light gold above, deep amber from row 4 down.
func pixelInk(y int) color.NRGBA {
	if y <= 3 {
		return color.NRGBA{255, 224, 138, 255}
	}
	return color.NRGBA{240, 140, 44, 255}
}

// drawGlyph draws r's art with its top-left at x, y.
func drawGlyph(img *image.NRGBA, r rune, x, y int) {
	for j, row := range pixel5x6[r] {
		for i, c := range row {
			if c == '#' {
				img.SetNRGBA(x+i, y+1+j, pixelInk(1+j))
			}
		}
	}
}

// gridSheet draws the order's glyphs in cols columns of 8x8 cells with spacing and margin, over bg.
func gridSheet(order string, cols, spacing, margin int, bg color.NRGBA) *image.NRGBA {
	n := len([]rune(order))
	rows := (n + cols - 1) / cols
	img := image.NewNRGBA(image.Rect(0, 0, 2*margin+cols*8+(cols-1)*spacing, 2*margin+rows*8+(rows-1)*spacing))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = bg.R, bg.G, bg.B, bg.A
	}
	for i, r := range []rune(order) {
		drawGlyph(img, r, margin+(i%cols)*(8+spacing), margin+(i/cols)*(8+spacing))
	}
	return img
}

// artWidth is the inked width of r's art.
func artWidth(r rune) int {
	w := 0
	for _, row := range pixel5x6[r] {
		w = max(w, strings.LastIndexByte(row, '#')+1)
	}
	return w
}

// separatorSheet draws the order's glyphs in one row, each run of art columns, or three for the space, after a guide column of sep, LÖVE's image font layout.
func separatorSheet(order string, sep color.NRGBA) *image.NRGBA {
	w := 1
	for _, r := range order {
		w += max(artWidth(r), 3*boolInt(r == ' ')) + 1
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, 8))
	x := 0
	for _, r := range order {
		for y := range 8 {
			img.SetNRGBA(x, y, sep)
		}
		drawGlyph(img, r, x+1, 0)
		x += max(artWidth(r), 3*boolInt(r == ' ')) + 1
	}
	for y := range 8 {
		img.SetNRGBA(x, y, sep)
	}
	return img
}

func mustOrder(t *testing.T, spec string) []rune {
	t.Helper()
	chars, err := ParseCharsetOrder(spec)
	if err != nil {
		t.Fatal(err)
	}
	return chars
}

func sheetOpts() SheetOptions {
	return SheetOptions{File: "pixel5x6.png", Name: "pixel5x6", Baseline: -1, LetterSpacing: 1, SpaceWidth: -1, Padding: DefaultPadding}
}

func buildSheet(t *testing.T, img image.Image, chars []rune, opts SheetOptions) (*Atlas, *SheetInfo, []diag.Diagnostic) {
	t.Helper()
	a, info, ds, err := BuildFromImage(img, chars, opts)
	if err != nil {
		t.Fatalf("BuildFromImage: %v", err)
	}
	return a, info, ds
}

// bmChar is a char record of a BMFont file.
type bmChar struct{ x, y, w, h, xoffset, yoffset, xadvance int }

func bmChars(t *testing.T, fnt []byte) (map[rune]bmChar, map[string]int) {
	t.Helper()
	chars := map[rune]bmChar{}
	common := map[string]int{}
	ints := func(m map[string]string) map[string]int {
		out := map[string]int{}
		for k, v := range m {
			if n, err := strconv.Atoi(v); err == nil {
				out[k] = n
			}
		}
		return out
	}
	for _, m := range parseBMFont(t, fnt) {
		f := ints(m)
		switch m[""] {
		case "char":
			chars[rune(f["id"])] = bmChar{f["x"], f["y"], f["width"], f["height"], f["xoffset"], f["yoffset"], f["xadvance"]}
		case "common":
			common = f
		}
	}
	return chars, common
}

// checkGlyphPixels holds every glyph of the art to the atlas: the BMFont record's rectangle holds exactly the art's pixels, trimmed to its ink, placed yoffset rows below the top of a line whose cell top is top rows above it.
func checkGlyphPixels(t *testing.T, a *Atlas, order string, top int) {
	t.Helper()
	chars, _ := bmChars(t, a.BMFont("x.png"))
	for _, r := range order {
		if r == ' ' {
			continue
		}
		c, ok := chars[r]
		if !ok {
			t.Errorf("%q: no char record", r)
			continue
		}
		art := pixel5x6[r]
		firstRow := slices.IndexFunc(art, func(s string) bool { return strings.Contains(s, "#") })
		lastRow := len(art) - 1
		for !strings.Contains(art[lastRow], "#") {
			lastRow--
		}
		firstCol := 9
		for _, row := range art {
			if i := strings.IndexByte(row, '#'); i >= 0 {
				firstCol = min(firstCol, i)
			}
		}
		if c.w != artWidth(r)-firstCol || c.h != lastRow-firstRow+1 || c.yoffset != 1+firstRow-top {
			t.Errorf("%q: char %+v, want %dx%d at yoffset %d", r, c, artWidth(r)-firstCol, lastRow-firstRow+1, 1+firstRow-top)
			continue
		}
		for y := range c.h {
			for x := range c.w {
				got := a.Image.NRGBAAt(c.x+x, c.y+y)
				want := color.NRGBA{}
				if art[firstRow+y][firstCol+x] == '#' {
					want = pixelInk(1 + firstRow + y)
				}
				if got != want {
					t.Fatalf("%q pixel %d,%d: %v, want %v", r, x, y, got, want)
				}
			}
		}
	}
}

// TestSheetGridRoundTrip builds the test font from a grid, and from the same grid as cells, as cells with spacing and margin, on an opaque background keyed out by -separator, and as LÖVE's separator layout: every glyph's pixels come through exactly, advances are the ink width plus the letter spacing, the baseline is the row most glyphs end on, and all of these write the same atlas and BMFont file.
func TestSheetGridRoundTrip(t *testing.T) {
	chars := mustOrder(t, pixelCharset)
	if string(chars) != pixelOrder {
		t.Fatalf("charset %q, want the sheet's order %q", string(chars), pixelOrder)
	}
	gridOpts := sheetOpts()
	gridOpts.Columns, gridOpts.Rows = 11, 4
	a, info, ds := buildSheet(t, gridSheet(pixelOrder, 11, 0, 0, color.NRGBA{}), chars, gridOpts)
	if len(ds) != 0 {
		t.Fatalf("diagnostics %v", ds)
	}
	if info.Slicing != SliceGrid || info.Cells != 44 || info.CellW != 8 || info.CellH != 8 || info.Base != 7 || info.LineHeight != 8 || info.SpaceAdvance != 4 || !slices.Equal(info.Baselines, []int{6, 6, 6, 6}) {
		t.Errorf("info %+v", info)
	}
	if len(a.Glyphs) != 44 || len(a.Missing) != 0 || !a.Sheet || a.Mode != ModePixel {
		t.Errorf("%d glyphs, missing %v, sheet %v, mode %s", len(a.Glyphs), a.Missing, a.Sheet, a.Mode)
	}
	checkGlyphPixels(t, a, pixelOrder, 0)
	fnt := a.BMFont("pixel5x6.png")
	chars2, common := bmChars(t, fnt)
	if common["lineHeight"] != 8 || common["base"] != 7 || common["alphaChnl"] != 0 || common["redChnl"] != 0 {
		t.Errorf("common %v", common)
	}
	for r, adv := range map[rune]int{'A': 6, 'I': 4, '!': 2, ',': 3, ' ': 4, '1': 4} {
		if chars2[r].xadvance != adv || chars2[r].xoffset != 0 {
			t.Errorf("%q: %+v, want xadvance %d", r, chars2[r], adv)
		}
	}
	if !bytes.Contains(fnt, []byte(" smooth=0 aa=0 ")) || bytes.Contains(fnt, []byte("distanceField")) {
		t.Errorf("BMFont header:\n%s", fnt[:200])
	}

	cellOpts := sheetOpts()
	cellOpts.CellW, cellOpts.CellH = 8, 8
	spaced := cellOpts
	spaced.Spacing, spaced.Margin = 2, 3
	bg := color.NRGBA{20, 22, 48, 255}
	keyed := cellOpts
	keyed.Separator = &bg
	magenta := color.NRGBA{255, 0, 255, 255}
	explicit := sheetOpts()
	explicit.Separator = &magenta
	for _, c := range []struct {
		name    string
		img     image.Image
		opts    SheetOptions
		slicing string
	}{
		{"cell", gridSheet(pixelOrder, 11, 0, 0, color.NRGBA{}), cellOpts, SliceCell},
		{"spacing", gridSheet(pixelOrder, 11, 2, 3, color.NRGBA{}), spaced, SliceCell},
		{"background", gridSheet(pixelOrder, 11, 0, 0, bg), keyed, SliceCell},
		{"separator", separatorSheet(pixelOrder, magenta), sheetOpts(), SliceSeparator},
		{"explicit separator", separatorSheet(pixelOrder, magenta), explicit, SliceSeparator},
	} {
		b, info, ds := buildSheet(t, c.img, chars, c.opts)
		if len(ds) != 0 || info.Slicing != c.slicing || info.Cells != 44 {
			t.Errorf("%s: %d cells by %s, diagnostics %v", c.name, info.Cells, info.Slicing, ds)
		}
		if !bytes.Equal(b.BMFont("pixel5x6.png"), fnt) || !bytes.Equal(b.Image.Pix, a.Image.Pix) {
			t.Errorf("%s: the atlas differs from the grid's", c.name)
		}
	}
	if _, info, _ := buildSheet(t, separatorSheet(pixelOrder, magenta), chars, sheetOpts()); info.Separator != "#ff00ff" {
		t.Errorf("separator taken from the first pixel: %q", info.Separator)
	}
}

// TestSheetGaps detects the cells by transparent gaps: the space takes no cell, each row of cells is trimmed to its ink and has its own baseline, and the glyphs keep their pixels one row higher in a 7-pixel line.
func TestSheetGaps(t *testing.T) {
	chars := mustOrder(t, pixelCharset)
	a, info, ds := buildSheet(t, gridSheet(pixelOrder, 11, 0, 0, color.NRGBA{}), chars, sheetOpts())
	if len(ds) != 0 {
		t.Fatalf("diagnostics %v", ds)
	}
	// The first row holds the comma, whose tail is the only ink on row 7.
	if info.Slicing != SliceGaps || info.Cells != 43 || info.Separator != "" || info.Base != 6 || info.LineHeight != 7 || !slices.Equal(info.Baselines, []int{5, 5, 5, 5}) {
		t.Errorf("info %+v", info)
	}
	checkGlyphPixels(t, a, pixelOrder, 1)
	if a.glyph(' ') == nil || a.glyph(' ').Plane != nil {
		t.Error("no blank space glyph")
	}
}

// TestSheetDiagnostics reports a charset longer or shorter than the sheet, an empty cell, ink in the spacing between cells and soft alpha under the pixel type, each at its cell.
func TestSheetDiagnostics(t *testing.T) {
	chars := mustOrder(t, pixelCharset)
	grid := sheetOpts()
	grid.Columns, grid.Rows = 11, 4
	find := func(ds []diag.Diagnostic, code string) *diag.Diagnostic {
		for i := range ds {
			if ds[i].Code == code {
				return &ds[i]
			}
		}
		t.Errorf("no %s in %v", code, ds)
		return &diag.Diagnostic{}
	}

	a, _, ds := buildSheet(t, gridSheet(pixelOrder, 11, 0, 0, color.NRGBA{}), append(slices.Clone(chars), '~', 'a'), grid)
	if d := find(ds, diag.CodeFontatlasGlyphCount); d.Severity != diag.Warning || d.Field != "cells[44]" || d.Object != "U+007E '~'" || d.File != "pixel5x6.png" || !strings.Contains(d.Message, "46 characters for the sheet's 44 cells") {
		t.Errorf("long charset: %+v", d)
	}
	if !slices.Equal(a.Missing, []rune{'a', '~'}) {
		t.Errorf("missing %q", a.Missing)
	}
	if _, _, ds := buildSheet(t, gridSheet(pixelOrder, 11, 0, 0, color.NRGBA{}), chars[:40], grid); find(ds, diag.CodeFontatlasGlyphCount).Field != "cells[40]" {
		t.Errorf("short charset: %v", ds)
	}
	_, _, ds = buildSheet(t, gridSheet(pixelOrder, 11, 0, 0, color.NRGBA{}), chars[:40], sheetOpts())
	if d := find(ds, diag.CodeFontatlasGlyphCount); d.Severity != diag.Error {
		t.Errorf("detected cells and a short charset: %+v", d)
	}

	holed := strings.Replace(pixelOrder, "B", "~", 1)
	a, _, ds = buildSheet(t, gridSheet(holed, 11, 0, 0, color.NRGBA{}), chars, grid)
	if d := find(ds, diag.CodeFontatlasEmptyCell); d.Field != "cells[19]" || d.Object != "U+0042 'B'" || !strings.Contains(d.Message, "8x8 cell at 64,8") {
		t.Errorf("empty cell: %+v", d)
	}
	if !slices.Equal(a.Missing, []rune{'B'}) || a.glyph('B') != nil {
		t.Errorf("missing %q", a.Missing)
	}

	spaced := sheetOpts()
	spaced.CellW, spaced.CellH, spaced.Spacing = 8, 8, 2
	img := gridSheet(pixelOrder, 11, 2, 0, color.NRGBA{})
	img.SetNRGBA(98, 12, color.NRGBA{255, 255, 255, 255}) // in the gutter right of 'C', cell 20 at 90,10
	if d := find(buildSheetDiags(t, img, chars, spaced), diag.CodeFontatlasCellOverflow); d.Field != "cells[20]" || d.Object != "U+0043 'C'" || !strings.Contains(d.Message, "1 pixels next to the 8x8 cell at 90,10") {
		t.Errorf("overflow: %+v", d)
	}

	soft := gridSheet(pixelOrder, 11, 0, 0, color.NRGBA{})
	soft.SetNRGBA(8, 1, color.NRGBA{255, 224, 138, 128}) // the top of '!', cell 1
	if d := find(buildSheetDiags(t, soft, chars, grid), diag.CodeFontatlasSoftAlpha); d.Field != "cells[1]" || d.Object != "U+0021 '!'" || d.Severity != diag.Warning {
		t.Errorf("soft alpha: %+v", d)
	}
	alpha := grid
	alpha.Mode = ModeAlpha
	if ds := buildSheetDiags(t, soft, chars, alpha); len(ds) != 0 {
		t.Errorf("alpha type: %v", ds)
	}
}

func buildSheetDiags(t *testing.T, img image.Image, chars []rune, opts SheetOptions) []diag.Diagnostic {
	t.Helper()
	_, _, ds := buildSheet(t, img, chars, opts)
	return ds
}

// TestSheetAdvances covers -monospace, -space-width, -letter-spacing and -baseline.
func TestSheetAdvances(t *testing.T) {
	chars := mustOrder(t, pixelCharset)
	img := gridSheet(pixelOrder, 11, 0, 0, color.NRGBA{})
	opts := sheetOpts()
	opts.Columns, opts.Rows = 11, 4
	for _, c := range []struct {
		name  string
		edit  func(*SheetOptions)
		want  map[rune][2]int // xadvance, xoffset
		base  int
		space int
	}{
		{"monospace", func(o *SheetOptions) { o.Monospace = true }, map[rune][2]int{'A': {6, 0}, 'I': {6, 1}, '!': {6, 2}, ',': {6, 1}}, 7, 6},
		{"space width", func(o *SheetOptions) { o.SpaceWidth = 3 }, map[rune][2]int{'A': {6, 0}}, 7, 3},
		{"letter spacing", func(o *SheetOptions) { o.LetterSpacing = 2 }, map[rune][2]int{'A': {7, 0}, 'I': {5, 0}}, 7, 5},
		{"baseline", func(o *SheetOptions) { o.Baseline = 5 }, map[rune][2]int{'A': {6, 0}}, 6, 4},
	} {
		o := opts
		c.edit(&o)
		a, info, _ := buildSheet(t, img, chars, o)
		recs, common := bmChars(t, a.BMFont("x.png"))
		for r, w := range c.want {
			if got := recs[r]; got.xadvance != w[0] || got.xoffset != w[1] {
				t.Errorf("%s %q: %+v, want xadvance %d xoffset %d", c.name, r, got, w[0], w[1])
			}
		}
		if common["base"] != c.base || recs[' '].xadvance != c.space || info.SpaceAdvance != c.space || common["lineHeight"] != 8 {
			t.Errorf("%s: common %v, space %+v", c.name, common, recs[' '])
		}
	}
}

// TestSheetErrors rejects a repeated character, a grid that does not divide the sheet and a baseline outside the cells.
func TestSheetErrors(t *testing.T) {
	img := gridSheet(pixelOrder, 11, 0, 0, color.NRGBA{})
	chars := mustOrder(t, pixelCharset)
	grid := sheetOpts()
	grid.Columns, grid.Rows = 11, 4
	bad := grid
	bad.Columns = 7
	low := grid
	low.Baseline = 8
	for name, c := range map[string]struct {
		chars []rune
		opts  SheetOptions
		want  string
	}{
		"repeat":   {append(slices.Clone(chars), 'A'), grid, "lists U+0041 'A' twice"},
		"grid":     {chars, bad, "does not split into 7 cells"},
		"baseline": {chars, low, "baseline row 8"},
		"type":     {chars, func() SheetOptions { o := grid; o.Mode = ModeMSDF; return o }(), "want pixel or alpha"},
	} {
		if _, _, _, err := BuildFromImage(img, c.chars, c.opts); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

// TestSheetCharsetOrder keeps the order of -charset and -charset-file, which ParseCharset sorts.
func TestSheetCharsetOrder(t *testing.T) {
	if got := mustOrder(t, "90,65-67,0x30"); string(got) != "ZABC0" {
		t.Errorf("order %q", string(got))
	}
	if got := CharsetOrderFromText("HI\nAB A\r\n"); string(got) != "HIAB A" {
		t.Errorf("text order %q", string(got))
	}
	if got, _ := ParseCharset("90,65-67,0x30,65"); string(got) != "0ABCZ" {
		t.Errorf("sorted %q", string(got))
	}
}

// TestSheetLoadsInNSGoGame loads the font with NSGo Game's LoadBMFontImage and lays out a string: each glyph lands at the advances and offsets the sheet gives, and its frame in the page holds its pixels.
func TestSheetLoadsInNSGoGame(t *testing.T) {
	grid := sheetOpts()
	grid.Columns, grid.Rows = 11, 4
	a, _, _ := buildSheet(t, gridSheet(pixelOrder, 11, 0, 0, color.NRGBA{}), mustOrder(t, pixelCharset), grid)
	var page bytes.Buffer
	if err := png.Encode(&page, a.Image); err != nil {
		t.Fatal(err)
	}
	f, err := text.LoadBMFontImage(core.ImageSource{Data: page.Bytes()}, a.BMFont("pixel5x6.png"))
	if err != nil {
		t.Fatalf("LoadBMFontImage: %v", err)
	}
	if f.LineHeight != 8 || f.Base != 7 || len(f.Glyphs) != 44 || f.Face != "pixel5x6" {
		t.Errorf("font: line %v base %v, %d glyphs, face %q", f.LineHeight, f.Base, len(f.Glyphs), f.Face)
	}
	const s = "HI, A1!"
	placed := f.Layout(s, 0, 0, text.Options{})
	// H 6, I 4, comma 3, space 4, A 6, 1 4: the pens before each visible glyph.
	wantX := []float32{0, 6, 10, 17, 23, 27}
	wantY := []float32{1, 1, 5, 1, 1, 1}
	if len(placed) != len(wantX) {
		t.Fatalf("%d placements, want %d", len(placed), len(wantX))
	}
	for i, p := range placed {
		if p.X != wantX[i] || p.Y != wantY[i] {
			t.Errorf("%q at %v,%v, want %v,%v", p.Rune, p.X, p.Y, wantX[i], wantY[i])
		}
		fr := p.Glyph.Frame
		g := a.glyph(p.Rune)
		if int(fr.X) != g.Rect.X || int(fr.Y) != g.Rect.Y || int(fr.W) != g.Rect.W || int(fr.H) != g.Rect.H {
			t.Errorf("%q frame %+v, atlas %+v", p.Rune, fr, g.Rect)
		}
	}
	if w := f.Measure(s, text.Options{}).Width; w != 29 {
		t.Errorf("width %v, want 29", w)
	}
}

// TestSheetDeterministic builds twice and gets the same bytes, and holds a preview at 1x to a tolerant golden.
func TestSheetDeterministic(t *testing.T) {
	chars := mustOrder(t, pixelCharset)
	var out [2][]byte
	var a *Atlas
	for i := range out {
		a, _, _ = buildSheet(t, gridSheet(pixelOrder, 11, 0, 0, color.NRGBA{}), chars, sheetOpts())
		var b bytes.Buffer
		if err := png.Encode(&b, a.Image); err != nil {
			t.Fatal(err)
		}
		layout, err := a.JSON()
		if err != nil {
			t.Fatal(err)
		}
		out[i] = append(append(b.Bytes(), a.BMFont("x.png")...), layout...)
	}
	if !bytes.Equal(out[0], out[1]) {
		t.Error("two builds differ")
	}
	preview := a.RenderPixels("KILN 42!", 1)
	if b := preview.Bounds(); b.Dx() != 44 || b.Dy() != 11 {
		t.Errorf("preview %v", b)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "sheet-preview.png"), preview, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}

// TestPixelSheetFixture holds testdata/pixel5x6.png, the sheet kiln fontatlas -image reads in the CLI tests and docs, to the art above; UPDATE_GOLDEN=1 writes it.
func TestPixelSheetFixture(t *testing.T) {
	path := filepath.Join("testdata", "pixel5x6.png")
	img := gridSheet(pixelOrder, 11, 0, 0, color.NRGBA{})
	if gametest.ShouldUpdateGolden() {
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(toNRGBA(got).Pix, img.Pix) {
		t.Error("testdata/pixel5x6.png is not the test font's art; rerun with UPDATE_GOLDEN=1")
	}
}
