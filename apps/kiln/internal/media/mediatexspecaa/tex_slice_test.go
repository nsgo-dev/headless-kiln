package mediatexspecaa

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tslcMakeColorGrid(cellW, cellH, margin, spacing int, colors [2][2]color.NRGBA) *image.NRGBA {
	w := 2*margin + 2*cellW + spacing
	h := 2*margin + 2*cellH + spacing
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for row := range 2 {
		for col := range 2 {
			x0 := margin + col*(cellW+spacing)
			y0 := margin + row*(cellH+spacing)
			c := colors[row][col]
			for y := range cellH {
				for x := range cellW {
					img.SetNRGBA(x0+x, y0+y, c)
				}
			}
		}
	}
	return img
}

func TestTexSliceRowMajorAndColMajor(t *testing.T) {
	red := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
	green := color.NRGBA{R: 0, G: 255, B: 0, A: 255}
	blue := color.NRGBA{R: 0, G: 0, B: 255, A: 255}
	yellow := color.NRGBA{R: 255, G: 255, B: 0, A: 255}
	grid := tslcMakeColorGrid(4, 4, 0, 0, [2][2]color.NRGBA{
		{red, green},
		{blue, yellow},
	})

	opts := DefaultTexSliceOptions()
	opts.Cols = 2
	opts.Rows = 2
	opts.Order = TexSliceOrderRowMajor

	frames, report, err := TexSlice(grid, opts)
	if err != nil {
		t.Fatalf("TexSlice row-major: %v", err)
	}
	if report.SrcWidth != 8 || report.SrcHeight != 8 ||
		report.Cols != 2 || report.Rows != 2 ||
		report.CellWidth != 4 || report.CellHeight != 4 ||
		report.TotalCells != 4 || report.WrittenFrames != 4 ||
		report.SkippedEmpty != 0 || report.Order != TexSliceOrderRowMajor {
		t.Fatalf("unexpected row-major report: %+v", report)
	}
	wantRowColors := []color.NRGBA{red, green, blue, yellow}
	for i, want := range wantRowColors {
		got := frames[i].NRGBAAt(2, 2)
		if got != want {
			t.Fatalf("row-major frame %d color = %+v, want %+v", i, got, want)
		}
		if report.Frames[i].OpaquePixels != 16 || report.Frames[i].Width != 4 || report.Frames[i].Height != 4 {
			t.Fatalf("row-major frame %d meta = %+v", i, report.Frames[i])
		}
	}

	opts.Order = TexSliceOrderColMajor
	colFrames, colReport, err := TexSlice(grid, opts)
	if err != nil {
		t.Fatalf("TexSlice col-major: %v", err)
	}
	if colReport.Order != TexSliceOrderColMajor || colReport.WrittenFrames != 4 {
		t.Fatalf("unexpected col-major report: %+v", colReport)
	}
	wantColColors := []color.NRGBA{red, blue, green, yellow}
	for i, want := range wantColColors {
		got := colFrames[i].NRGBAAt(1, 1)
		if got != want {
			t.Fatalf("col-major frame %d color = %+v, want %+v", i, got, want)
		}
	}
	if colReport.Frames[1].Col != 0 || colReport.Frames[1].Row != 1 {
		t.Fatalf("col-major frame 1 col/row = (%d,%d), want (0,1)", colReport.Frames[1].Col, colReport.Frames[1].Row)
	}
}

func TestTexSliceMarginAndSpacing(t *testing.T) {
	c00 := color.NRGBA{R: 10, G: 20, B: 30, A: 255}
	c01 := color.NRGBA{R: 40, G: 50, B: 60, A: 255}
	c10 := color.NRGBA{R: 70, G: 80, B: 90, A: 255}
	c11 := color.NRGBA{R: 100, G: 110, B: 120, A: 255}
	// margin=2, spacing=3, cell=4x6 => width=2*2+2*4+3=15, height=2*2+2*6+3=19.
	grid := tslcMakeColorGrid(4, 6, 2, 3, [2][2]color.NRGBA{
		{c00, c01},
		{c10, c11},
	})

	opts := DefaultTexSliceOptions()
	opts.Cols = 2
	opts.Rows = 2
	opts.Margin = 2
	opts.Spacing = 3

	frames, report, err := TexSlice(grid, opts)
	if err != nil {
		t.Fatalf("TexSlice margin+spacing: %v", err)
	}
	if report.CellWidth != 4 || report.CellHeight != 6 {
		t.Fatalf("cell size = %dx%d, want 4x6", report.CellWidth, report.CellHeight)
	}
	wantColors := []color.NRGBA{c00, c01, c10, c11}
	wantOrigins := [][2]int{{2, 2}, {9, 2}, {2, 11}, {9, 11}}
	for i, want := range wantColors {
		if report.Frames[i].SrcX != wantOrigins[i][0] || report.Frames[i].SrcY != wantOrigins[i][1] {
			t.Fatalf("frame %d origin = (%d,%d), want (%d,%d)", i, report.Frames[i].SrcX, report.Frames[i].SrcY, wantOrigins[i][0], wantOrigins[i][1])
		}
		for y := range 6 {
			for x := range 4 {
				if got := frames[i].NRGBAAt(x, y); got != want {
					t.Fatalf("frame %d pixel (%d,%d) = %+v, want %+v", i, x, y, got, want)
				}
			}
		}
	}
}

func TestTexSliceSkipEmptyAndTrim(t *testing.T) {
	// 2x2 grid of 8x8 cells => 16x16 image.
	// Cell (0,0): opaque 3x4 box at local (2,1)..(4,4)
	// Cell (1,0): completely transparent
	// Cell (0,1): completely transparent
	// Cell (1,1): opaque 2x2 box at local (5,6)..(6,7)
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	c1 := color.NRGBA{R: 200, G: 100, B: 50, A: 255}
	for y := 1; y <= 4; y++ {
		for x := 2; x <= 4; x++ {
			img.SetNRGBA(x, y, c1)
		}
	}
	c2 := color.NRGBA{R: 50, G: 180, B: 220, A: 200}
	for y := 6; y <= 7; y++ {
		for x := 5; x <= 6; x++ {
			img.SetNRGBA(8+x, 8+y, c2)
		}
	}

	opts := DefaultTexSliceOptions()
	opts.Cols = 2
	opts.Rows = 2
	opts.SkipEmpty = true
	opts.Trim = true

	frames, report, err := TexSlice(img, opts)
	if err != nil {
		t.Fatalf("TexSlice skip-empty+trim: %v", err)
	}
	if report.WrittenFrames != 2 || report.SkippedEmpty != 2 {
		t.Fatalf("written=%d skipped=%d, want 2 and 2", report.WrittenFrames, report.SkippedEmpty)
	}
	if frames[0].Bounds().Dx() != 3 || frames[0].Bounds().Dy() != 4 {
		t.Fatalf("frame 0 trimmed size = %dx%d, want 3x4", frames[0].Bounds().Dx(), frames[0].Bounds().Dy())
	}
	if report.Frames[0].SrcX != 2 || report.Frames[0].SrcY != 1 || report.Frames[0].OpaquePixels != 12 {
		t.Fatalf("frame 0 meta = %+v", report.Frames[0])
	}
	if frames[1].Bounds().Dx() != 2 || frames[1].Bounds().Dy() != 2 {
		t.Fatalf("frame 1 trimmed size = %dx%d, want 2x2", frames[1].Bounds().Dx(), frames[1].Bounds().Dy())
	}
	if report.Frames[1].SrcX != 13 || report.Frames[1].SrcY != 14 || report.Frames[1].OpaquePixels != 4 {
		t.Fatalf("frame 1 meta = %+v", report.Frames[1])
	}

	// Trim without SkipEmpty keeps 1x1 for fully transparent frames.
	opts.SkipEmpty = false
	framesAll, reportAll, err := TexSlice(img, opts)
	if err != nil {
		t.Fatalf("TexSlice trim without skip-empty: %v", err)
	}
	if reportAll.WrittenFrames != 4 || reportAll.SkippedEmpty != 0 {
		t.Fatalf("written=%d skipped=%d, want 4 and 0", reportAll.WrittenFrames, reportAll.SkippedEmpty)
	}
	if framesAll[1].Bounds().Dx() != 1 || framesAll[1].Bounds().Dy() != 1 {
		t.Fatalf("empty trimmed frame size = %dx%d, want 1x1", framesAll[1].Bounds().Dx(), framesAll[1].Bounds().Dy())
	}
}

func TestTexSliceMaxFramesAndFileDeterminism(t *testing.T) {
	grid := tslcMakeColorGrid(4, 4, 0, 0, [2][2]color.NRGBA{
		{{R: 10, G: 20, B: 30, A: 255}, {R: 40, G: 50, B: 60, A: 255}},
		{{R: 70, G: 80, B: 90, A: 255}, {R: 100, G: 110, B: 120, A: 255}},
	})

	dir := t.TempDir()
	inPath := filepath.Join(dir, "sheet.png")
	if err := mediaexr.WritePNG(inPath, grid); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	opts := DefaultTexSliceOptions()
	opts.Cols = 2
	opts.Rows = 2
	opts.MaxFrames = 3
	opts.Prefix = "walk_"

	outDir1 := filepath.Join(dir, "out1")
	outDir2 := filepath.Join(dir, "out2")

	rep1, err := TexSliceFile(inPath, outDir1, opts)
	if err != nil {
		t.Fatalf("TexSliceFile 1: %v", err)
	}
	rep2, err := TexSliceFile(inPath, outDir2, opts)
	if err != nil {
		t.Fatalf("TexSliceFile 2: %v", err)
	}
	if rep1.WrittenFrames != 3 || len(rep1.Frames) != 3 {
		t.Fatalf("writtenFrames = %d, want 3", rep1.WrittenFrames)
	}
	if rep1.Input != inPath || rep1.OutDir != outDir1 {
		t.Fatalf("unexpected paths in report: input=%q outDir=%q", rep1.Input, rep1.OutDir)
	}
	for i := range 3 {
		name := rep1.Frames[i].Filename
		b1, err := os.ReadFile(filepath.Join(outDir1, name))
		if err != nil {
			t.Fatalf("read %s (run 1): %v", name, err)
		}
		b2, err := os.ReadFile(filepath.Join(outDir2, name))
		if err != nil {
			t.Fatalf("read %s (run 2): %v", name, err)
		}
		if !bytes.Equal(b1, b2) {
			t.Fatalf("frame %s bytes differ across runs", name)
		}
	}
	if _, err := os.Stat(filepath.Join(outDir1, "walk_003.png")); !os.IsNotExist(err) {
		t.Fatalf("walk_003.png should not exist when MaxFrames=3")
	}
	if rep2.WrittenFrames != 3 {
		t.Fatalf("rep2.WrittenFrames = %d, want 3", rep2.WrittenFrames)
	}
}

func TestTexSliceInvalidOptions(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))

	if _, _, err := TexSlice(nil, DefaultTexSliceOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}

	cases := []struct {
		name string
		mod  func(*TexSliceOptions)
	}{
		{"cols<=0", func(o *TexSliceOptions) { o.Cols = 0 }},
		{"rows<=0", func(o *TexSliceOptions) { o.Rows = -1 }},
		{"margin<0", func(o *TexSliceOptions) { o.Margin = -1 }},
		{"spacing<0", func(o *TexSliceOptions) { o.Spacing = -2 }},
		{"max-frames<0", func(o *TexSliceOptions) { o.MaxFrames = -1 }},
		{"bad-order", func(o *TexSliceOptions) { o.Order = "diagonal" }},
		{"bad-prefix", func(o *TexSliceOptions) { o.Prefix = "../../escape_" }},
		{"margin-too-large", func(o *TexSliceOptions) { o.Cols = 2; o.Rows = 2; o.Margin = 4 }},
		{"spacing-too-large", func(o *TexSliceOptions) { o.Cols = 2; o.Rows = 2; o.Spacing = 8 }},
	}

	for _, tc := range cases {
		opts := DefaultTexSliceOptions()
		tc.mod(&opts)
		if _, _, err := TexSlice(img, opts); err == nil {
			t.Fatalf("case %s: expected error, got nil", tc.name)
		}
	}
}
