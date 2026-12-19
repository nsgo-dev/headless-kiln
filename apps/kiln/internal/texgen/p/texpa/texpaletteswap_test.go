package texpa

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexPaletteSwapCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")

	src := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for y := range 2 {
		src.SetNRGBA(0, y, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
		src.SetNRGBA(1, y, color.NRGBA{R: 136, G: 0, B: 0, A: 255})
		src.SetNRGBA(2, y, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
		src.SetNRGBA(3, y, color.NRGBA{R: 255, G: 0, B: 0, A: 0})
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// 1. Exact mode with -map and -json.
	exactOut := filepath.Join(dir, "exact.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texpaletteswap",
		"-in", inPath,
		"-out", exactOut,
		"-map", "#ff0000=#0066ff,#880000=#002288",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texpaletteswap exact exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tpswResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texpaletteswap" || doc.Mode != "exact" ||
		doc.Width != 4 || doc.Height != 2 || doc.PairCount != 2 ||
		doc.SwappedPixels != 4 || doc.TotalPixels != 8 || doc.Output != exactOut {
		t.Fatalf("unexpected exact doc: %+v", doc)
	}
	gotExact := clikittest.ReadNRGBA(t, exactOut)
	if got := gotExact.NRGBAAt(0, 0); got != (color.NRGBA{R: 0, G: 102, B: 255, A: 255}) {
		t.Fatalf("pixel (0,0) got %+v, want #0066ff", got)
	}
	if got := gotExact.NRGBAAt(1, 0); got != (color.NRGBA{R: 0, G: 34, B: 136, A: 255}) {
		t.Fatalf("pixel (1,0) got %+v, want #002288", got)
	}
	if got := gotExact.NRGBAAt(2, 0); got != (color.NRGBA{R: 0, G: 255, B: 0, A: 255}) {
		t.Fatalf("green pixel (2,0) modified: got %+v", got)
	}
	if got := gotExact.NRGBAAt(3, 0); got.A != 0 {
		t.Fatalf("transparent pixel (3,0) alpha modified: got %+v", got)
	}

	// 2. Nearest mode with -from-palette/-to-palette and plain text output.
	nearestOut := filepath.Join(dir, "nearest.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texpaletteswap",
		"-in", inPath,
		"-out", nearestOut,
		"-from-palette", "#ff0000,#00ff00",
		"-to-palette", "#0000ff,#ffff00",
		"-mode", "nearest",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texpaletteswap nearest exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), nearestOut) ||
		!strings.Contains(stdout.String(), "mode=nearest") ||
		!strings.Contains(stdout.String(), "swapped=6/8") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}

	// 3. Preserve-luma mode with -tolerance, -softness, -strength.
	lumaOut := filepath.Join(dir, "luma.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texpaletteswap",
		"-in", inPath,
		"-out", lumaOut,
		"-map", "#ff0000=#0066ff",
		"-mode", "preserve-luma",
		"-tolerance", "0.6",
		"-softness", "0.1",
		"-strength", "0.9",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texpaletteswap preserve-luma exit %d, stderr=%s", code, stderr.String())
	}
	var lumaDoc tpswResult
	if err := json.Unmarshal(stdout.Bytes(), &lumaDoc); err != nil {
		t.Fatalf("unmarshal preserve-luma json: %v\n%s", err, stdout.String())
	}
	if !lumaDoc.OK || lumaDoc.Mode != "preserve-luma" || lumaDoc.SwappedPixels != 4 {
		t.Fatalf("unexpected preserve-luma doc: %+v", lumaDoc)
	}
}

func TestTexPaletteSwapCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 255, G: 0, B: 0, A: 255}))

	cases := [][]string{
		{"texpaletteswap"},
		{"texpaletteswap", "extra-pos", "-in", inPath, "-out", outPath, "-map", "#ff0000=#0000ff"},
		{"texpaletteswap", "-out", outPath, "-map", "#ff0000=#0000ff"},
		{"texpaletteswap", "-in", inPath, "-map", "#ff0000=#0000ff"},
		{"texpaletteswap", "-in", inPath, "-out", outPath},
		{"texpaletteswap", "-in", inPath, "-out", outPath, "-map", "bad"},
		{"texpaletteswap", "-in", inPath, "-out", outPath, "-map", "#zzzzzz=#0000ff"},
		{"texpaletteswap", "-in", inPath, "-out", outPath, "-from-palette", "#ff0000"},
		{"texpaletteswap", "-in", inPath, "-out", outPath, "-from-palette", "#ff0000,#00ff00", "-to-palette", "#0000ff"},
		{"texpaletteswap", "-in", inPath, "-out", outPath, "-map", "#ff0000=#0000ff", "-from-palette", "#ff0000", "-to-palette", "#0000ff"},
		{"texpaletteswap", "-in", inPath, "-out", outPath, "-map", "#ff0000=#0000ff", "-mode", "invalid"},
		{"texpaletteswap", "-in", inPath, "-out", outPath, "-map", "#ff0000=#0000ff", "-tolerance", "-0.1"},
		{"texpaletteswap", "-in", inPath, "-out", outPath, "-map", "#ff0000=#0000ff", "-tolerance", "1.75"},
		{"texpaletteswap", "-in", inPath, "-out", outPath, "-map", "#ff0000=#0000ff", "-softness", "1.1"},
		{"texpaletteswap", "-in", inPath, "-out", outPath, "-map", "#ff0000=#0000ff", "-strength", "-0.1"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
