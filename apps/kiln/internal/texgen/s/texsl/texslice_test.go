package texsl

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"image/draw"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexSliceCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sheet.png")

	// 2x2 grid of 6x6 cells (12x12 image):
	// (0,0): red 4x4 centered at (1,1)..(4,4)
	// (1,0): empty
	// (0,1): green 6x6 full cell
	// (1,1): blue 2x3 at (2,2)..(3,4)
	src := image.NewNRGBA(image.Rect(0, 0, 12, 12))
	red := color.NRGBA{R: 240, G: 20, B: 20, A: 255}
	for y := 1; y <= 4; y++ {
		for x := 1; x <= 4; x++ {
			src.SetNRGBA(x, y, red)
		}
	}
	green := color.NRGBA{R: 20, G: 220, B: 40, A: 255}
	for y := 6; y < 12; y++ {
		for x := 0; x < 6; x++ {
			src.SetNRGBA(x, y, green)
		}
	}
	blue := color.NRGBA{R: 30, G: 60, B: 230, A: 255}
	for y := 8; y <= 10; y++ {
		for x := 8; x <= 9; x++ {
			src.SetNRGBA(x, y, blue)
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// JSON mode with -skip-empty, -trim, custom -prefix, col-major.
	outDirJSON := filepath.Join(dir, "frames_json")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texslice",
		"-in", inPath,
		"-out-dir", outDirJSON,
		"-cols", "2",
		"-rows", "2",
		"-skip-empty",
		"-trim",
		"-prefix", "anim_",
		"-order", "col-major",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texslice json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tslcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texslice" ||
		doc.SrcWidth != 12 || doc.SrcHeight != 12 ||
		doc.Cols != 2 || doc.Rows != 2 ||
		doc.CellWidth != 6 || doc.CellHeight != 6 ||
		doc.TotalCells != 4 || doc.WrittenFrames != 3 || doc.SkippedEmpty != 1 ||
		doc.Order != "col-major" || len(doc.Frames) != 3 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Frames[0].Filename != "anim_000.png" || doc.Frames[0].Width != 4 || doc.Frames[0].Height != 4 {
		t.Fatalf("unexpected frame 0: %+v", doc.Frames[0])
	}
	f0 := clikittest.ReadNRGBA(t, filepath.Join(outDirJSON, "anim_000.png"))
	if f0.Bounds().Dx() != 4 || f0.Bounds().Dy() != 4 || f0.NRGBAAt(0, 0) != red {
		t.Fatalf("frame 0 mismatch: size=%dx%d pixel=%+v", f0.Bounds().Dx(), f0.Bounds().Dy(), f0.NRGBAAt(0, 0))
	}
	f2 := clikittest.ReadNRGBA(t, filepath.Join(outDirJSON, "anim_002.png"))
	if f2.Bounds().Dx() != 2 || f2.Bounds().Dy() != 3 || f2.NRGBAAt(0, 0) != blue {
		t.Fatalf("frame 2 mismatch: size=%dx%d pixel=%+v", f2.Bounds().Dx(), f2.Bounds().Dy(), f2.NRGBAAt(0, 0))
	}

	// Plain text output with -max-frames.
	outDirText := filepath.Join(dir, "frames_text")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texslice",
		"-in", inPath,
		"-out-dir", outDirText,
		"-cols", "2",
		"-rows", "2",
		"-max-frames", "2",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texslice text exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDirText) || !strings.Contains(stdout.String(), "written=2") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexSliceCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outDir := filepath.Join(dir, "out")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texslice"},
		{"texslice", "-in", inPath},
		{"texslice", "-out-dir", outDir},
		{"texslice", "extra-arg", "-in", inPath, "-out-dir", outDir},
		{"texslice", "-in", inPath, "-out-dir", outDir, "-cols", "0"},
		{"texslice", "-in", inPath, "-out-dir", outDir, "-rows", "-1"},
		{"texslice", "-in", inPath, "-out-dir", outDir, "-margin", "-1"},
		{"texslice", "-in", inPath, "-out-dir", outDir, "-spacing", "-1"},
		{"texslice", "-in", inPath, "-out-dir", outDir, "-max-frames", "-1"},
		{"texslice", "-in", inPath, "-out-dir", outDir, "-order", "spiral"},
		{"texslice", "-in", inPath, "-out-dir", outDir, "-prefix", "bad/prefix_"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

// TestTexSliceUnpacksAsTexsheet holds texslice to the frames texsheet -mode unpack wrote, and checks that a grid that does not divide the sheet is reported.
func TestTexSliceUnpacksAsTexsheet(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "sheet.png")
	sheet := image.NewNRGBA(image.Rect(0, 0, 3*18+2*2, 2*16+2))
	for i := range 5 {
		s := clikittest.Sprite(18, 16, true)
		s.SetNRGBA(9, 8, color.NRGBA{R: uint8(50 * i), A: 255})
		at := image.Pt(i%3*20, i/3*18)
		draw.Draw(sheet, s.Bounds().Add(at), s, image.Point{}, draw.Src)
	}
	clikittest.WriteNRGBA(t, in, sheet)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texslice", "-in", in, "-cols", "3", "-rows", "2", "-spacing", "2", "-max-frames", "5", "-out-dir", dir}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d, %s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), "uneven") {
		t.Errorf("an even grid is called uneven: %q", stdout.String())
	}
	var frames []*image.NRGBA
	for i := range 5 {
		frames = append(frames, clikittest.ReadNRGBA(t, filepath.Join(dir, fmt.Sprintf("frame_%03d.png", i))))
	}
	if got, want := clikittest.Hash(frames...), "2c1821fe15130482"; got != want {
		t.Errorf("frames hash %s, want %s", got, want)
	}

	stdout.Reset()
	if code := Run([]string{"texslice", "-in", in, "-cols", "5", "-rows", "3", "-out-dir", dir}, nil, &stdout, &stderr); code != ExitOK || !strings.Contains(stdout.String(), "uneven grid leaves 3 px right and 1 px below") {
		t.Errorf("58x34 in 5x3 cells: exit %d, %q", code, stdout.String())
	}
}
