package texh

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexHologramCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outRGBA := filepath.Join(dir, "holo_rgba.png")
	outEmissive := filepath.Join(dir, "holo_emissive.png")
	outAlpha := filepath.Join(dir, "holo_alpha.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "hologram",
		"-width", "96",
		"-height", "64",
		"-style", "hud",
		"-mode", "rgba",
		"-density", "1.2",
		"-glitch", "0.25",
		"-phase", "0.35",
		"-color", "#00E5FF",
		"-accent-color", "#FF3DF0",
		"-seed", "19",
		"-o", outRGBA,
		"-out-emissive", outEmissive,
		"-out-alpha", outAlpha,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex hologram exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc thlgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Style != "hud" || doc.Mode != "rgba" ||
		doc.Width != 96 || doc.Height != 64 || doc.Seed != 19 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outRGBA || doc.OutEmissive != outEmissive || doc.OutAlpha != outAlpha {
		t.Fatalf("unexpected output paths: %+v", doc)
	}
	if doc.Coverage <= 0.02 || doc.MeanLuminance <= 0 || doc.ContrastStdDev <= 0 {
		t.Fatalf("expected positive metrics, got %+v", doc)
	}

	gotRGBA := clikittest.ReadNRGBA(t, outRGBA)
	if gotRGBA.Bounds().Dx() != 96 || gotRGBA.Bounds().Dy() != 64 {
		t.Fatalf("unexpected rgba size: %v", gotRGBA.Bounds())
	}
	var hasTransparent, hasBright bool
	for i := 3; i < len(gotRGBA.Pix); i += 4 {
		if gotRGBA.Pix[i] == 0 {
			hasTransparent = true
		}
		if gotRGBA.Pix[i] >= 180 {
			hasBright = true
		}
	}
	if !hasTransparent || !hasBright {
		t.Fatalf("expected transparent background (A=0) and bright hologram lines (A>=180)")
	}

	gotEmissive := clikittest.ReadNRGBA(t, outEmissive)
	if gotEmissive.Bounds().Dx() != 96 || gotEmissive.Bounds().Dy() != 64 {
		t.Fatalf("unexpected emissive size: %v", gotEmissive.Bounds())
	}
	for i := 3; i < len(gotEmissive.Pix); i += 4 {
		if gotEmissive.Pix[i] != 255 {
			t.Fatalf("expected opaque emissive map (A=255), got %d", gotEmissive.Pix[i])
		}
	}

	gotAlpha := clikittest.ReadNRGBA(t, outAlpha)
	if gotAlpha.Bounds().Dx() != 96 || gotAlpha.Bounds().Dy() != 64 {
		t.Fatalf("unexpected alpha size: %v", gotAlpha.Bounds())
	}
	for i := 0; i < len(gotAlpha.Pix); i += 4 {
		if gotAlpha.Pix[i] != gotAlpha.Pix[i+1] || gotAlpha.Pix[i+1] != gotAlpha.Pix[i+2] || gotAlpha.Pix[i+3] != 255 {
			t.Fatalf("expected grayscale alpha map, got (%d,%d,%d,%d)",
				gotAlpha.Pix[i], gotAlpha.Pix[i+1], gotAlpha.Pix[i+2], gotAlpha.Pix[i+3])
		}
	}

	// Text mode with matrix style and emissive mode.
	matOut := filepath.Join(dir, "matrix_emissive.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "hologram",
		"-width", "64",
		"-height", "64",
		"-style", "matrix",
		"-mode", "emissive",
		"-phase", "0.5",
		"-o", matOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex hologram text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "style=matrix") || !strings.Contains(stdout.String(), "mode=emissive") {
		t.Fatalf("unexpected text summary: %s", stdout.String())
	}
}

func TestTexHologramCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.png")
	cases := [][]string{
		{"gen", "tex", "hologram"},
		{"gen", "tex", "hologram", "-o", out, "extra"},
		{"gen", "tex", "hologram", "-o", out, "-style", "unknown"},
		{"gen", "tex", "hologram", "-o", out, "-mode", "albedo"},
		{"gen", "tex", "hologram", "-o", out, "-width", "0"},
		{"gen", "tex", "hologram", "-o", out, "-height", "-10"},
		{"gen", "tex", "hologram", "-o", out, "-density", "0.1"},
		{"gen", "tex", "hologram", "-o", out, "-density", "3.0"},
		{"gen", "tex", "hologram", "-o", out, "-glitch", "1.5"},
		{"gen", "tex", "hologram", "-o", out, "-phase", "-0.1"},
		{"gen", "tex", "hologram", "-o", out, "-color", "zzzzzz"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code == ExitOK {
			t.Fatalf("expected error for args %v, got ExitOK", args)
		}
	}
}
