package mediatexspecaa

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tshMakeSolidNRGBA(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	tshFillNRGBA(img, c)
	return img
}

func tshReadNRGBA(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	img, err := tshDecodeImage(path)
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return tshToNRGBA(img)
}

func TestTexSheetPackUnpackAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	colors := []color.NRGBA{
		{R: 220, G: 30, B: 30, A: 255},
		{R: 30, G: 200, B: 40, A: 255},
		{R: 40, G: 80, B: 230, A: 255},
		{R: 235, G: 210, B: 20, A: 255},
		{R: 210, G: 40, B: 200, A: 255},
		{R: 30, G: 215, B: 220, A: 180},
	}

	framePaths := make([]string, len(colors))
	for i, c := range colors {
		p := filepath.Join(dir, fmt.Sprintf("src_%02d.png", i))
		if err := mediaexr.WritePNG(p, tshMakeSolidNRGBA(16, 16, c)); err != nil {
			t.Fatalf("write frame %d: %v", i, err)
		}
		framePaths[i] = p
	}

	// 1. Pack 6 x 16x16 frames with cols=3 -> exact 48x32 sheet + flipbook.json UV rects.
	sheetPath := filepath.Join(dir, "sheet.png")
	metaPath := filepath.Join(dir, "flipbook.json")
	report, err := PackFlipbookFiles(framePaths, sheetPath, FlipbookPackOptions{
		Cols:     3,
		MetaPath: metaPath,
	})
	if err != nil {
		t.Fatalf("PackFlipbookFiles: %v", err)
	}
	if report.Width != 48 || report.Height != 32 || report.Cols != 3 || report.Rows != 2 ||
		report.CellWidth != 16 || report.CellHeight != 16 || report.FrameCount != 6 || len(report.Frames) != 6 {
		t.Fatalf("unexpected pack report: %+v", report)
	}

	sheet := tshReadNRGBA(t, sheetPath)
	if sheet.Bounds().Dx() != 48 || sheet.Bounds().Dy() != 32 {
		t.Fatalf("sheet bounds = %v, want 48x32", sheet.Bounds())
	}

	// Verify pixel colors in all 6 cells.
	for i, want := range colors {
		col := i % 3
		row := i / 3
		cx := col*16 + 8
		cy := row*16 + 8
		if got := sheet.NRGBAAt(cx, cy); got != want {
			t.Fatalf("cell %d (%d,%d) pixel = %v, want %v", i, col, row, got, want)
		}
	}

	// Verify flipbook.json UV rects.
	rawMeta, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatalf("read meta: %v", err)
	}
	var parsed FlipbookPackReport
	if err := json.Unmarshal(rawMeta, &parsed); err != nil {
		t.Fatalf("unmarshal meta: %v", err)
	}
	if len(parsed.Frames) != 6 {
		t.Fatalf("meta frame count = %d, want 6", len(parsed.Frames))
	}
	for i, fm := range parsed.Frames {
		col := i % 3
		row := i / 3
		wantU0 := float64(col*16) / 48.0
		wantV0 := float64(row*16) / 32.0
		wantU1 := float64((col+1)*16) / 48.0
		wantV1 := float64((row+1)*16) / 32.0
		if fm.Index != i || fm.Col != col || fm.Row != row ||
			fm.X != col*16 || fm.Y != row*16 || fm.W != 16 || fm.H != 16 {
			t.Fatalf("frame %d meta mismatch: %+v", i, fm)
		}
		if math.Abs(fm.U0-wantU0) > 1e-9 || math.Abs(fm.V0-wantV0) > 1e-9 ||
			math.Abs(fm.U1-wantU1) > 1e-9 || math.Abs(fm.V1-wantV1) > 1e-9 {
			t.Fatalf("frame %d UV = (%v,%v)-(%v,%v), want (%v,%v)-(%v,%v)",
				i, fm.U0, fm.V0, fm.U1, fm.V1, wantU0, wantV0, wantU1, wantV1)
		}
	}

	// 2. Pack with padding=2, cell-size=8x8, bg=#112233 -> 3*8 + 2*2 = 28 wide, 2*8 + 1*2 = 18 high.
	paddedPath := filepath.Join(dir, "sheet_padded.png")
	paddedReport, err := PackFlipbookFiles(framePaths, paddedPath, FlipbookPackOptions{
		Cols:       3,
		CellWidth:  8,
		CellHeight: 8,
		Padding:    2,
		BgColor:    "#112233",
	})
	if err != nil {
		t.Fatalf("PackFlipbookFiles padded: %v", err)
	}
	if paddedReport.Width != 28 || paddedReport.Height != 18 || paddedReport.CellWidth != 8 || paddedReport.CellHeight != 8 {
		t.Fatalf("unexpected padded report: %+v", paddedReport)
	}
	paddedImg := tshReadNRGBA(t, paddedPath)
	if paddedImg.Bounds().Dx() != 28 || paddedImg.Bounds().Dy() != 18 {
		t.Fatalf("padded sheet bounds = %v, want 28x18", paddedImg.Bounds())
	}
	wantBg := color.NRGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xFF}
	if got := paddedImg.NRGBAAt(8, 0); got != wantBg {
		t.Fatalf("horizontal padding pixel (8,0) = %v, want %v", got, wantBg)
	}
	if got := paddedImg.NRGBAAt(0, 8); got != wantBg {
		t.Fatalf("vertical padding pixel (0,8) = %v, want %v", got, wantBg)
	}
	// Check opaque cell 0 (0..7, 0..7) and cell 4 (col 1, row 1 -> x=10, y=10).
	if got := paddedImg.NRGBAAt(4, 4); got != colors[0] {
		t.Fatalf("padded cell 0 pixel = %v, want %v", got, colors[0])
	}
	if got := paddedImg.NRGBAAt(14, 14); got != colors[4] {
		t.Fatalf("padded cell 4 pixel = %v, want %v", got, colors[4])
	}

	// 3. Unpack 48x32 sheet back into 6 individual 16x16 PNGs matching exact original colors.
	unpackDir := filepath.Join(dir, "unpacked")
	unpackRep, err := UnpackFlipbookFile(sheetPath, unpackDir, FlipbookUnpackOptions{
		Cols: 3,
		Rows: 2,
	})
	if err != nil {
		t.Fatalf("UnpackFlipbookFile: %v", err)
	}
	if unpackRep.CellWidth != 16 || unpackRep.CellHeight != 16 || unpackRep.FrameCount != 6 || len(unpackRep.Files) != 6 {
		t.Fatalf("unexpected unpack report: %+v", unpackRep)
	}
	for i, want := range colors {
		wantName := filepath.Join(unpackDir, fmt.Sprintf("frame_%03d.png", i))
		if unpackRep.Files[i] != wantName {
			t.Fatalf("file[%d] = %q, want %q", i, unpackRep.Files[i], wantName)
		}
		fr := tshReadNRGBA(t, unpackRep.Files[i])
		if fr.Bounds().Dx() != 16 || fr.Bounds().Dy() != 16 {
			t.Fatalf("unpacked frame %d bounds = %v, want 16x16", i, fr.Bounds())
		}
		if got := fr.NRGBAAt(0, 0); got != want {
			t.Fatalf("unpacked frame %d pixel(0,0) = %v, want %v", i, got, want)
		}
		if got := fr.NRGBAAt(15, 15); got != want {
			t.Fatalf("unpacked frame %d pixel(15,15) = %v, want %v", i, got, want)
		}
	}

	// 4. Unpack padded sheet with max-frames=4.
	unpackPadDir := filepath.Join(dir, "unpacked_padded")
	unpackPadRep, err := UnpackFlipbookFile(paddedPath, unpackPadDir, FlipbookUnpackOptions{
		Cols:      3,
		Rows:      2,
		Padding:   2,
		MaxFrames: 4,
	})
	if err != nil {
		t.Fatalf("UnpackFlipbookFile padded: %v", err)
	}
	if unpackPadRep.CellWidth != 8 || unpackPadRep.CellHeight != 8 || unpackPadRep.FrameCount != 4 || len(unpackPadRep.Files) != 4 {
		t.Fatalf("unexpected padded unpack report: %+v", unpackPadRep)
	}
	for i := range 4 {
		fr := tshReadNRGBA(t, unpackPadRep.Files[i])
		if got := fr.NRGBAAt(3, 3); got != colors[i] {
			t.Fatalf("unpacked padded frame %d pixel = %v, want %v", i, got, colors[i])
		}
	}

	// 5. Byte determinism: second pack and second unpack produce identical bytes.
	sheetPath2 := filepath.Join(dir, "sheet2.png")
	metaPath2 := filepath.Join(dir, "flipbook2.json")
	if _, err := PackFlipbookFiles(framePaths, sheetPath2, FlipbookPackOptions{
		Cols:     3,
		MetaPath: metaPath2,
	}); err != nil {
		t.Fatalf("PackFlipbookFiles second run: %v", err)
	}
	b1, _ := os.ReadFile(sheetPath)
	b2, _ := os.ReadFile(sheetPath2)
	if !bytes.Equal(b1, b2) {
		t.Fatalf("pack PNG bytes not deterministic")
	}
	unpackDir2 := filepath.Join(dir, "unpacked2")
	unpackRep2, err := UnpackFlipbookFile(sheetPath, unpackDir2, FlipbookUnpackOptions{Cols: 3, Rows: 2})
	if err != nil {
		t.Fatalf("UnpackFlipbookFile second run: %v", err)
	}
	for i := range unpackRep.Files {
		u1, _ := os.ReadFile(unpackRep.Files[i])
		u2, _ := os.ReadFile(unpackRep2.Files[i])
		if !bytes.Equal(u1, u2) {
			t.Fatalf("unpack frame %d bytes not deterministic", i)
		}
	}
}

func TestTexSheetAutoColsAndJPEGInput(t *testing.T) {
	dir := t.TempDir()
	jpgPath := filepath.Join(dir, "f0.jpg")
	f, err := os.Create(jpgPath)
	if err != nil {
		t.Fatalf("create jpg: %v", err)
	}
	if err := jpeg.Encode(f, tshMakeSolidNRGBA(10, 12, color.NRGBA{R: 120, G: 140, B: 160, A: 255}), &jpeg.Options{Quality: 95}); err != nil {
		f.Close()
		t.Fatalf("encode jpg: %v", err)
	}
	f.Close()

	frames := []string{jpgPath, jpgPath, jpgPath, jpgPath, jpgPath}
	outPath := filepath.Join(dir, "auto.png")
	rep, err := PackFlipbookFiles(frames, outPath, FlipbookPackOptions{})
	if err != nil {
		t.Fatalf("PackFlipbookFiles auto: %v", err)
	}
	// ceil(sqrt(5)) = 3 cols, 2 rows -> 30x24.
	if rep.Cols != 3 || rep.Rows != 2 || rep.Width != 30 || rep.Height != 24 {
		t.Fatalf("unexpected auto report: %+v", rep)
	}
}

func TestTexSheetValidationErrors(t *testing.T) {
	dir := t.TempDir()
	framePath := filepath.Join(dir, "f.png")
	if err := mediaexr.WritePNG(framePath, tshMakeSolidNRGBA(8, 8, color.NRGBA{R: 10, G: 20, B: 30, A: 255})); err != nil {
		t.Fatalf("write frame: %v", err)
	}

	if _, err := PackFlipbookFiles(nil, filepath.Join(dir, "o.png"), FlipbookPackOptions{}); err == nil {
		t.Fatalf("expected error for empty frames")
	}
	if _, err := PackFlipbookFiles([]string{framePath}, filepath.Join(dir, "o.jpg"), FlipbookPackOptions{}); err == nil {
		t.Fatalf("expected error for non-png output")
	}
	if _, err := PackFlipbookFiles([]string{framePath}, filepath.Join(dir, "o.png"), FlipbookPackOptions{BgColor: "notacolor"}); err == nil {
		t.Fatalf("expected error for invalid bg color")
	}
	if _, err := PackFlipbookFiles([]string{framePath}, filepath.Join(dir, "o.png"), FlipbookPackOptions{Padding: -1}); err == nil {
		t.Fatalf("expected error for negative padding")
	}

	if _, err := UnpackFlipbookFile(framePath, filepath.Join(dir, "u"), FlipbookUnpackOptions{Cols: 0, Rows: 1}); err == nil {
		t.Fatalf("expected error for cols=0")
	}
	if _, err := UnpackFlipbookFile(framePath, filepath.Join(dir, "u"), FlipbookUnpackOptions{Cols: 3, Rows: 1}); err == nil {
		t.Fatalf("expected error for non-divisible 8x8 sheet by 3 cols")
	}
}
