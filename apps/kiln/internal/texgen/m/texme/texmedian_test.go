package texme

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

func TestTexMedianCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "fireflies.png")
	const w, h = 24, 24
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(110)
			if (x+y)%2 == 0 {
				v = 114
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	src.SetNRGBA(5, 5, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	src.SetNRGBA(14, 12, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	clikittest.WriteNRGBA(t, inPath, src)

	outPath := filepath.Join(dir, "despeckled.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texmedian",
		"-in", inPath,
		"-out", outPath,
		"-radius", "1",
		"-percentile", "0.5",
		"-threshold", "0.2",
		"-mix", "1.0",
		"-wrap=true",
		"-filter-alpha=false",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texmedian exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tmedResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texmedian" || doc.Width != w || doc.Height != h ||
		doc.Radius != 1 || doc.Percentile != 0.5 || doc.Threshold != 0.2 ||
		doc.Mix != 1.0 || !doc.Wrap || doc.FilterAlpha || doc.Output != outPath {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.ModifiedPixels != 2 {
		t.Fatalf("expected ModifiedPixels=2, got %d", doc.ModifiedPixels)
	}
	if doc.MaxDelta < 100 {
		t.Fatalf("expected MaxDelta >= 100, got %d", doc.MaxDelta)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.NRGBAAt(5, 5).R > 120 || got.NRGBAAt(14, 12).R > 120 {
		t.Fatalf("fireflies were not removed in output PNG")
	}
	if got.NRGBAAt(1, 1) != src.NRGBAAt(1, 1) {
		t.Fatalf("expected non-firefly detail preserved")
	}

	// Plain text output mode.
	textOut := filepath.Join(dir, "median_text.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texmedian",
		"-in", inPath,
		"-out", textOut,
		"-radius", "2",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texmedian text exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), textOut) ||
		!strings.Contains(stdout.String(), "radius=2") ||
		!strings.Contains(stdout.String(), "wrap=true") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexMedianCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texmedian"},
		{"texmedian", "-in", inPath},
		{"texmedian", "-out", outPath},
		{"texmedian", "-in", inPath, "-out", outPath, "extra"},
		{"texmedian", "-in", inPath, "-out", outPath, "-radius", "0"},
		{"texmedian", "-in", inPath, "-out", outPath, "-radius", "17"},
		{"texmedian", "-in", inPath, "-out", outPath, "-percentile", "-0.1"},
		{"texmedian", "-in", inPath, "-out", outPath, "-percentile", "1.1"},
		{"texmedian", "-in", inPath, "-out", outPath, "-threshold", "-0.1"},
		{"texmedian", "-in", inPath, "-out", outPath, "-threshold", "1.5"},
		{"texmedian", "-in", inPath, "-out", outPath, "-mix", "-0.1"},
		{"texmedian", "-in", inPath, "-out", outPath, "-mix", "1.2"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
