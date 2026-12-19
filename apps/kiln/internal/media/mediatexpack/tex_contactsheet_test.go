package mediatexpack

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tcshSolid(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	tcshFillNRGBA(img, c)
	return img
}

func TestTexContactSheetGridLayoutAndExactColors(t *testing.T) {
	red := color.NRGBA{R: 230, G: 30, B: 30, A: 255}
	green := color.NRGBA{R: 30, G: 220, B: 40, A: 255}
	blue := color.NRGBA{R: 30, G: 70, B: 235, A: 255}
	gold := color.NRGBA{R: 240, G: 200, B: 20, A: 255}

	inputs := []TexContactSheetInput{
		{Name: "f0", Image: tcshSolid(8, 8, red)},
		{Name: "f1", Image: tcshSolid(8, 8, green)},
		{Name: "f2", Image: tcshSolid(8, 8, blue)},
		{Name: "f3", Image: tcshSolid(8, 8, gold)},
	}
	opts := DefaultTexContactSheetOptions()
	opts.Cols = 2
	opts.Padding = 2
	opts.Margin = 4

	sheet, rep, err := TexContactSheet(inputs, opts)
	if err != nil {
		t.Fatalf("TexContactSheet: %v", err)
	}
	if sheet.Bounds().Dx() != 26 || sheet.Bounds().Dy() != 26 {
		t.Fatalf("expected 26x26 output, got %dx%d", sheet.Bounds().Dx(), sheet.Bounds().Dy())
	}
	if rep.OutWidth != 26 || rep.OutHeight != 26 || rep.Cols != 2 || rep.Rows != 2 ||
		rep.CellWidth != 8 || rep.CellHeight != 8 || rep.FrameCount != 4 ||
		rep.Padding != 2 || rep.Margin != 4 || rep.Align != TexContactSheetAlignCenter {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if len(rep.Cells) != 4 {
		t.Fatalf("expected 4 cells, got %d", len(rep.Cells))
	}

	wantPos := [][2]int{{4, 4}, {14, 4}, {4, 14}, {14, 14}}
	wantCol := []color.NRGBA{red, green, blue, gold}
	for i := range 4 {
		c := rep.Cells[i]
		wx, wy := wantPos[i][0], wantPos[i][1]
		if c.Index != i || c.X != wx || c.Y != wy || c.Width != 8 || c.Height != 8 {
			t.Fatalf("cell %d mismatch: got %+v want (%d,%d,8x8)", i, c, wx, wy)
		}
		if math.Abs(c.U0-float64(wx)/26.0) > 1e-9 || math.Abs(c.V0-float64(wy)/26.0) > 1e-9 ||
			math.Abs(c.U1-float64(wx+8)/26.0) > 1e-9 || math.Abs(c.V1-float64(wy+8)/26.0) > 1e-9 {
			t.Fatalf("cell %d UV mismatch: %+v", i, c)
		}
		// Check corners and center of each placed frame.
		for _, pt := range [][2]int{{wx, wy}, {wx + 7, wy + 7}, {wx + 4, wy + 4}} {
			if got := sheet.NRGBAAt(pt[0], pt[1]); got != wantCol[i] {
				t.Fatalf("cell %d pixel (%d,%d) = %+v, want %+v", i, pt[0], pt[1], got, wantCol[i])
			}
		}
	}
	// Margin and gutter pixels should remain transparent.
	if got := sheet.NRGBAAt(0, 0); got != (color.NRGBA{}) {
		t.Fatalf("margin pixel (0,0) = %+v, want transparent", got)
	}
	if got := sheet.NRGBAAt(12, 6); got != (color.NRGBA{}) {
		t.Fatalf("gutter pixel (12,6) = %+v, want transparent", got)
	}
}

func TestTexContactSheetAutoCols(t *testing.T) {
	c := color.NRGBA{R: 100, G: 150, B: 200, A: 255}
	inputs := make([]TexContactSheetInput, 5)
	for i := range inputs {
		inputs[i] = TexContactSheetInput{Image: tcshSolid(4, 4, c)}
	}
	_, rep, err := TexContactSheet(inputs, DefaultTexContactSheetOptions())
	if err != nil {
		t.Fatalf("TexContactSheet: %v", err)
	}
	if rep.Cols != 3 || rep.Rows != 2 || rep.OutWidth != 12 || rep.OutHeight != 8 {
		t.Fatalf("expected 3x2 grid (12x8), got %dx%d (%dx%d)", rep.Cols, rep.Rows, rep.OutWidth, rep.OutHeight)
	}
	if rep.Cells[0].Name != "frame_000" || rep.Cells[4].Col != 1 || rep.Cells[4].Row != 1 {
		t.Fatalf("unexpected auto-named cells: %+v", rep.Cells)
	}
}

func TestTexContactSheetAspectResizeAndAlignBottomCenter(t *testing.T) {
	teal := color.NRGBA{R: 20, G: 190, B: 180, A: 255}
	// 8x4 aspect 2:1 inside 16x16 cell -> bilinear resize to 16x8.
	inputs := []TexContactSheetInput{
		{Name: "wide", Image: tcshSolid(8, 4, teal)},
	}
	opts := DefaultTexContactSheetOptions()
	opts.CellWidth = 16
	opts.CellHeight = 16
	opts.Align = TexContactSheetAlignBottomCenter

	sheet, rep, err := TexContactSheet(inputs, opts)
	if err != nil {
		t.Fatalf("TexContactSheet: %v", err)
	}
	if rep.OutWidth != 16 || rep.OutHeight != 16 || rep.CellWidth != 16 || rep.CellHeight != 16 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	// Top half (y=0..7) must be transparent; bottom half (y=8..15) must be teal.
	for y := range 8 {
		if got := sheet.NRGBAAt(8, y); got.A != 0 {
			t.Fatalf("expected transparent at (8,%d), got %+v", y, got)
		}
	}
	for y := 8; y < 16; y++ {
		if got := sheet.NRGBAAt(0, y); got != teal {
			t.Fatalf("expected teal at (0,%d), got %+v", y, got)
		}
		if got := sheet.NRGBAAt(15, y); got != teal {
			t.Fatalf("expected teal at (15,%d), got %+v", y, got)
		}
	}

	// Verify top-left alignment places the 16x8 resized frame at y=0..7.
	opts.Align = TexContactSheetAlignTopLeft
	sheetTL, _, err := TexContactSheet(inputs, opts)
	if err != nil {
		t.Fatalf("TexContactSheet top-left: %v", err)
	}
	if got := sheetTL.NRGBAAt(8, 0); got != teal {
		t.Fatalf("top-left (8,0) = %+v, want teal", got)
	}
	if got := sheetTL.NRGBAAt(8, 15); got.A != 0 {
		t.Fatalf("top-left (8,15) = %+v, want transparent", got)
	}

	// Verify bottom-center with auto cell sizing (no resize) aligns smaller frame to cell bottom.
	small := color.NRGBA{R: 255, G: 80, B: 0, A: 255}
	autoInputs := []TexContactSheetInput{
		{Name: "big", Image: tcshSolid(12, 12, teal)},
		{Name: "small", Image: tcshSolid(4, 4, small)},
	}
	autoOpts := DefaultTexContactSheetOptions()
	autoOpts.Cols = 2
	autoOpts.Align = TexContactSheetAlignBottomCenter
	autoSheet, _, err := TexContactSheet(autoInputs, autoOpts)
	if err != nil {
		t.Fatalf("TexContactSheet auto bottom-center: %v", err)
	}
	// Second cell is x=[12..23], y=[0..11]; 4x4 bottom-center lands at x=[16..19], y=[8..11].
	if got := autoSheet.NRGBAAt(16, 7); got.A != 0 {
		t.Fatalf("expected transparent above small frame at (16,7), got %+v", got)
	}
	if got := autoSheet.NRGBAAt(16, 8); got != small {
		t.Fatalf("expected small frame at (16,8), got %+v", got)
	}
	if got := autoSheet.NRGBAAt(19, 11); got != small {
		t.Fatalf("expected small frame at (19,11), got %+v", got)
	}
}

func TestTexContactSheetPowerOfTwoAndBgColor(t *testing.T) {
	red := color.NRGBA{R: 200, G: 20, B: 20, A: 255}
	bg := color.NRGBA{R: 0x20, G: 0x20, B: 0x20, A: 255}
	inputs := []TexContactSheetInput{
		{Name: "a", Image: tcshSolid(10, 10, red)},
		{Name: "b", Image: tcshSolid(10, 10, red)},
	}
	opts := DefaultTexContactSheetOptions()
	opts.Cols = 2
	opts.Padding = 2
	opts.BgColor = "#202020"
	opts.PowerOfTwo = true

	sheet, rep, err := TexContactSheet(inputs, opts)
	if err != nil {
		t.Fatalf("TexContactSheet: %v", err)
	}
	// Raw size: 22x10 -> PoT: 32x16.
	if rep.OutWidth != 32 || rep.OutHeight != 16 || !rep.PowerOfTwo {
		t.Fatalf("expected 32x16 PoT, got %dx%d pot=%v", rep.OutWidth, rep.OutHeight, rep.PowerOfTwo)
	}
	// Gutter between cells (x=10, y=5) and PoT padding region (x=30, y=14) filled with #202020.
	if got := sheet.NRGBAAt(10, 5); got != bg {
		t.Fatalf("gutter pixel = %+v, want %+v", got, bg)
	}
	if got := sheet.NRGBAAt(30, 14); got != bg {
		t.Fatalf("PoT pad pixel = %+v, want %+v", got, bg)
	}
	// Top-left anchored: cell 0 starts at (0,0), U1 = 10/32, V1 = 10/16.
	if rep.Cells[0].X != 0 || rep.Cells[0].Y != 0 ||
		math.Abs(rep.Cells[0].U1-10.0/32.0) > 1e-9 || math.Abs(rep.Cells[0].V1-10.0/16.0) > 1e-9 {
		t.Fatalf("unexpected PoT cell 0 UVs: %+v", rep.Cells[0])
	}
}

func TestTexContactSheetDeterminism(t *testing.T) {
	inputs := []TexContactSheetInput{
		{Name: "a", Image: tcshSolid(6, 4, color.NRGBA{R: 120, G: 40, B: 200, A: 200})},
		{Name: "b", Image: tcshSolid(4, 6, color.NRGBA{R: 40, G: 210, B: 90, A: 255})},
	}
	opts := DefaultTexContactSheetOptions()
	opts.CellWidth = 10
	opts.CellHeight = 10
	opts.Padding = 2
	opts.Margin = 1
	opts.BgColor = "#102030ff"
	opts.PowerOfTwo = true

	img1, rep1, err := TexContactSheet(inputs, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	img2, rep2, err := TexContactSheet(inputs, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("non-deterministic pixel output")
	}
	b1, _ := json.Marshal(rep1)
	b2, _ := json.Marshal(rep2)
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic report output")
	}
}

func TestTexContactSheetFilesAndManifest(t *testing.T) {
	dir := t.TempDir()
	f0 := filepath.Join(dir, "walk_00.png")
	f1 := filepath.Join(dir, "walk_01.png")
	if err := mediaexr.WritePNG(f0, tcshSolid(8, 8, color.NRGBA{R: 255, G: 0, B: 0, A: 255})); err != nil {
		t.Fatalf("write f0: %v", err)
	}
	if err := mediaexr.WritePNG(f1, tcshSolid(8, 8, color.NRGBA{R: 0, G: 255, B: 0, A: 255})); err != nil {
		t.Fatalf("write f1: %v", err)
	}

	outPath := filepath.Join(dir, "out", "sheet.png")
	manifestPath := filepath.Join(dir, "out", "sheet.json")
	opts := DefaultTexContactSheetOptions()
	opts.Cols = 2
	opts.ManifestPath = manifestPath

	rep, err := TexContactSheetFiles([]string{f0, f1}, outPath, opts)
	if err != nil {
		t.Fatalf("TexContactSheetFiles: %v", err)
	}
	if rep.OutPath != outPath || rep.ManifestPath != manifestPath || rep.OutWidth != 16 || rep.OutHeight != 8 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	rawManifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var parsed TexContactSheetReport
	if err := json.Unmarshal(rawManifest, &parsed); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	if len(parsed.Cells) != 2 || parsed.Cells[0].Name != "walk_00" || parsed.Cells[1].Name != "walk_01" {
		t.Fatalf("unexpected manifest cells: %+v", parsed.Cells)
	}
}

func TestTexContactSheetErrors(t *testing.T) {
	validInput := []TexContactSheetInput{{Name: "a", Image: tcshSolid(4, 4, color.NRGBA{R: 1, G: 2, B: 3, A: 255})}}

	if _, _, err := TexContactSheet(nil, DefaultTexContactSheetOptions()); err == nil {
		t.Fatalf("expected error on empty inputs")
	}
	if _, _, err := TexContactSheet([]TexContactSheetInput{{Name: "nil"}}, DefaultTexContactSheetOptions()); err == nil {
		t.Fatalf("expected error on nil image")
	}

	badOpts := []TexContactSheetOptions{
		{Cols: -1},
		{CellWidth: -1},
		{CellHeight: -1},
		{Padding: -1},
		{Margin: -1},
		{Align: "diagonal"},
		{BgColor: "red"},
		{BgColor: "#12345"},
		{BgColor: "#zzzzzz"},
	}
	for i, opts := range badOpts {
		if _, _, err := TexContactSheet(validInput, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}

	if _, err := TexContactSheetFiles(nil, "out.png", DefaultTexContactSheetOptions()); err == nil {
		t.Fatalf("expected error on empty inPaths")
	}
	if _, err := TexContactSheetFiles([]string{"missing.png"}, "", DefaultTexContactSheetOptions()); err == nil {
		t.Fatalf("expected error on empty outPath")
	}
	if _, err := TexContactSheetFiles([]string{filepath.Join(t.TempDir(), "nope.png")}, filepath.Join(t.TempDir(), "out.png"), DefaultTexContactSheetOptions()); err == nil {
		t.Fatalf("expected error on missing input file")
	}
}
