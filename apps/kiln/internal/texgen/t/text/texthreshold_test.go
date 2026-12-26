package text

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

func TestTexThresholdCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "foliage.png")
	const w, h = 32, 16
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if x < w/2 {
				src.SetNRGBA(x, y, color.NRGBA{R: 35, G: 45, B: 30, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 210, G: 235, B: 195, A: 255})
			}
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// Otsu cutout with JSON output.
	outPath := filepath.Join(dir, "cutout.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texthreshold", inPath,
		"-method", "otsu",
		"-channel", "luma",
		"-output", "cutout",
		"-softness", "0",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texthreshold exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tthrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texthreshold" || doc.Width != w || doc.Height != h ||
		doc.Method != "otsu" || doc.Channel != "luma" || doc.Output != "cutout" ||
		doc.OutputPath != outPath {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.PassFraction != 0.5 || doc.MeanMask != 0.5 {
		t.Fatalf("expected passFraction=0.5 meanMask=0.5, got pass=%v mean=%v", doc.PassFraction, doc.MeanMask)
	}
	if doc.ResolvedCutoff <= 0.2 || doc.ResolvedCutoff >= 0.8 {
		t.Fatalf("unexpected Otsu resolvedCutoff: %v", doc.ResolvedCutoff)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.NRGBAAt(2, 8).A != 0 || got.NRGBAAt(2, 8).R != 35 {
		t.Fatalf("expected dark side RGB preserved and alpha=0, got %+v", got.NRGBAAt(2, 8))
	}
	if got.NRGBAAt(w-2, 8).A != 255 || got.NRGBAAt(w-2, 8).G != 235 {
		t.Fatalf("expected bright side RGB preserved and alpha=255, got %+v", got.NRGBAAt(w-2, 8))
	}

	// Duotone + invert in text mode.
	duoPath := filepath.Join(dir, "duotone.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texthreshold", inPath,
		"-method", "fixed",
		"-cutoff", "0.5",
		"-output", "duotone",
		"-fg", "#FF8800",
		"-bg-color", "#112233",
		"-invert",
		"-o", duoPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texthreshold duotone exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), duoPath) ||
		!strings.Contains(stdout.String(), "method=fixed") ||
		!strings.Contains(stdout.String(), "output=duotone") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	duo := clikittest.ReadNRGBA(t, duoPath)
	if duo.NRGBAAt(2, 8) != (color.NRGBA{R: 0xFF, G: 0x88, B: 0x00, A: 255}) {
		t.Fatalf("expected inverted dark side -> fg color, got %+v", duo.NRGBAAt(2, 8))
	}
	if duo.NRGBAAt(w-2, 8) != (color.NRGBA{R: 0x11, G: 0x22, B: 0x33, A: 255}) {
		t.Fatalf("expected inverted bright side -> bg color, got %+v", duo.NRGBAAt(w-2, 8))
	}
}

func TestTexThresholdCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texthreshold"},
		{"texthreshold", inPath},
		{"texthreshold", inPath, "-method", "unknown", "-o", outPath},
		{"texthreshold", inPath, "-channel", "alpha2", "-o", outPath},
		{"texthreshold", inPath, "-output", "raw", "-o", outPath},
		{"texthreshold", inPath, "-cutoff", "-0.1", "-o", outPath},
		{"texthreshold", inPath, "-cutoff", "1.5", "-o", outPath},
		{"texthreshold", inPath, "-low", "0.8", "-high", "0.5", "-o", outPath},
		{"texthreshold", inPath, "-softness", "1.2", "-o", outPath},
		{"texthreshold", inPath, "-window", "14", "-o", outPath},
		{"texthreshold", inPath, "-window", "1", "-o", outPath},
		{"texthreshold", inPath, "-bias", "0.8", "-o", outPath},
		{"texthreshold", inPath, "-fg", "nothex", "-o", outPath},
		{"texthreshold", inPath, "-bg-color", "#12345", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

// TestTexthresholdMasksAsTexmask holds texthreshold to the masks texmask -mode threshold wrote.
func TestTexthresholdMasksAsTexmask(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.png"), filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, in, clikittest.Sprite(37, 29, true))
	for _, c := range []struct{ args, want string }{
		{"-channel red -cutoff 0.3", "e0ef7746010e3660"},
		{"-cutoff 0.4 -softness 0.2", "a1ff08b698ad5f07"},
		{"-channel alpha -cutoff 0.5 -softness 0.8 -invert", "342a89078505ace8"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"texthreshold", in, "-o", out}, strings.Fields(c.args)...), nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%s: exit %d, %s", c.args, code, stderr.String())
		}
		if got := clikittest.Hash(clikittest.ReadNRGBA(t, out)); got != c.want {
			t.Errorf("texthreshold %s: hash %s, want %s", c.args, got, c.want)
		}
	}
}
