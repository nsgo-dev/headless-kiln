package texco

import (
	"bytes"
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func TestTexContactSheetCLIOperations(t *testing.T) {
	dir := t.TempDir()
	red := color.NRGBA{R: 230, G: 20, B: 20, A: 255}
	green := color.NRGBA{R: 20, G: 220, B: 40, A: 255}
	blue := color.NRGBA{R: 30, G: 60, B: 230, A: 255}
	gold := color.NRGBA{R: 240, G: 200, B: 20, A: 255}

	f0 := filepath.Join(dir, "f0.png")
	f1 := filepath.Join(dir, "f1.png")
	f2 := filepath.Join(dir, "f2.png")
	f3 := filepath.Join(dir, "f3.png")
	clikittest.WriteNRGBA(t, f0, clikittest.SolidNRGBA(8, 8, red))
	clikittest.WriteNRGBA(t, f1, clikittest.SolidNRGBA(8, 8, green))
	clikittest.WriteNRGBA(t, f2, clikittest.SolidNRGBA(8, 8, blue))
	clikittest.WriteNRGBA(t, f3, clikittest.SolidNRGBA(8, 8, gold))

	// 1. Positional files + -manifest + -json + padding + margin + bg-color.
	outPos := filepath.Join(dir, "sheet_pos.png")
	manifestPos := filepath.Join(dir, "sheet_pos.json")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texcontactsheet",
		"-out", outPos,
		"-cols", "2",
		"-padding", "2",
		"-margin", "4",
		"-bg-color", "#202020",
		"-align", "bottom-center",
		"-manifest", manifestPos,
		"-json",
		f0, f1, f2, f3,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcontactsheet json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcshResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texcontactsheet" ||
		doc.OutWidth != 26 || doc.OutHeight != 26 ||
		doc.Cols != 2 || doc.Rows != 2 ||
		doc.CellWidth != 8 || doc.CellHeight != 8 ||
		doc.FrameCount != 4 || doc.Padding != 2 || doc.Margin != 4 ||
		doc.Align != mediatexpack.TexContactSheetAlignBottomCenter ||
		len(doc.Cells) != 4 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	img := clikittest.ReadNRGBA(t, outPos)
	if img.Bounds().Dx() != 26 || img.Bounds().Dy() != 26 {
		t.Fatalf("expected 26x26 image, got %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
	if got := img.NRGBAAt(4, 4); got != red {
		t.Fatalf("cell 0 pixel (4,4) = %+v, want red", got)
	}
	if got := img.NRGBAAt(14, 14); got != gold {
		t.Fatalf("cell 3 pixel (14,14) = %+v, want gold", got)
	}
	if got := img.NRGBAAt(0, 0); got != (color.NRGBA{R: 0x20, G: 0x20, B: 0x20, A: 255}) {
		t.Fatalf("margin pixel (0,0) = %+v, want #202020", got)
	}

	rawManifest, err := os.ReadFile(manifestPos)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var mDoc mediatexpack.TexContactSheetReport
	if err := json.Unmarshal(rawManifest, &mDoc); err != nil {
		t.Fatalf("unmarshal manifest: %v", err)
	}
	if len(mDoc.Cells) != 4 || mDoc.Cells[0].Name != "f0" || mDoc.Cells[3].Name != "f3" {
		t.Fatalf("unexpected manifest cells: %+v", mDoc.Cells)
	}

	// 2. -in-dir mode (ignores non-image files, sorts by filename) + -pot + plain text output.
	framesDir := filepath.Join(dir, "frames")
	if err := os.MkdirAll(framesDir, 0o755); err != nil {
		t.Fatalf("mkdir frames: %v", err)
	}
	clikittest.WriteNRGBA(t, filepath.Join(framesDir, "02_second.png"), clikittest.SolidNRGBA(6, 6, green))
	clikittest.WriteNRGBA(t, filepath.Join(framesDir, "01_first.png"), clikittest.SolidNRGBA(6, 6, red))
	if err := os.WriteFile(filepath.Join(framesDir, "notes.txt"), []byte("ignore"), 0o644); err != nil {
		t.Fatalf("write notes.txt: %v", err)
	}

	outDirSheet := filepath.Join(dir, "sheet_dir.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texcontactsheet",
		"-in-dir", framesDir,
		"-out", outDirSheet,
		"-pot",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcontactsheet -in-dir exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDirSheet) || !strings.Contains(stdout.String(), "frames=2") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	dirImg := clikittest.ReadNRGBA(t, outDirSheet)
	// 2 frames -> auto cols=2, rows=1 -> raw 12x6 -> PoT 16x8.
	if dirImg.Bounds().Dx() != 16 || dirImg.Bounds().Dy() != 8 {
		t.Fatalf("expected 16x8 PoT sheet, got %dx%d", dirImg.Bounds().Dx(), dirImg.Bounds().Dy())
	}
	// Sorted order: 01_first (red) at (0,0), 02_second (green) at (6,0).
	if got := dirImg.NRGBAAt(0, 0); got != red {
		t.Fatalf("first sorted frame pixel = %+v, want red", got)
	}
	if got := dirImg.NRGBAAt(6, 0); got != green {
		t.Fatalf("second sorted frame pixel = %+v, want green", got)
	}
}

func TestTexContactSheetCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	usageCases := [][]string{
		{"texcontactsheet"},
		{"texcontactsheet", inPath},
		{"texcontactsheet", "-out", outPath},
		{"texcontactsheet", "-out", outPath, "-cols", "-1", inPath},
		{"texcontactsheet", "-out", outPath, "-cell-width", "-1", inPath},
		{"texcontactsheet", "-out", outPath, "-cell-height", "-1", inPath},
		{"texcontactsheet", "-out", outPath, "-padding", "-1", inPath},
		{"texcontactsheet", "-out", outPath, "-margin", "-1", inPath},
		{"texcontactsheet", "-out", outPath, "-align", "diagonal", inPath},
		{"texcontactsheet", "-out", outPath, "-bg-color", "magenta", inPath},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Empty -in-dir should fail cleanly with ExitFailed.
	emptyDir := filepath.Join(dir, "empty")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatalf("mkdir empty: %v", err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texcontactsheet", "-in-dir", emptyDir, "-out", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("empty -in-dir: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
