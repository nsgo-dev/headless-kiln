package texw

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexWarpCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "stripes.png")
	const w, h = 32, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		c := color.NRGBA{R: 255, G: 64, B: 32, A: 255}
		if y >= h/2 {
			c = color.NRGBA{R: 32, G: 128, B: 255, A: 255}
		}
		for x := range w {
			src.SetNRGBA(x, y, c)
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// 1. Polar mode with -json.
	polarOut := filepath.Join(dir, "polar.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texwarp",
		"-in", inPath,
		"-o", polarOut,
		"-mode", "polar",
		"-radius", "0.5",
		"-border", "transparent",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texwarp polar exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc twarpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texwarp" || doc.Output != polarOut ||
		doc.Width != w || doc.Height != h || doc.Mode != "polar" || doc.Border != "transparent" ||
		doc.MaxDisplacement <= 0 || doc.MeanDisplacement <= 0 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	gotPolar := clikittest.ReadNRGBA(t, polarOut)
	if gotPolar.Bounds().Dx() != w || gotPolar.Bounds().Dy() != h {
		t.Fatalf("unexpected polar bounds: %v", gotPolar.Bounds())
	}
	if gotPolar.NRGBAAt(0, 0).A != 0 {
		t.Fatalf("expected transparent corner in polar output, got %+v", gotPolar.NRGBAAt(0, 0))
	}

	// 2. Turbulence mode with plain text output.
	turbOut := filepath.Join(dir, "turb.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texwarp",
		"-in", inPath,
		"-o", turbOut,
		"-mode", "turbulence",
		"-strength", "0.1",
		"-frequency", "3",
		"-seed", "7",
		"-border", "wrap",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texwarp turbulence exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), turbOut) || !strings.Contains(stdout.String(), "mode=turbulence") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexWarpCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texwarp"},
		{"texwarp", "-in", inPath},
		{"texwarp", "-o", outPath},
		{"texwarp", "-in", inPath, "-o", outPath, "extra"},
		{"texwarp", "-in", inPath, "-o", outPath, "-mode", "vortex"},
		{"texwarp", "-in", inPath, "-o", outPath, "-border", "mirror"},
		{"texwarp", "-in", inPath, "-o", outPath, "-strength", "3.1"},
		{"texwarp", "-in", inPath, "-o", outPath, "-frequency", "0"},
		{"texwarp", "-in", inPath, "-o", outPath, "-radius", "0"},
		{"texwarp", "-in", inPath, "-o", outPath, "-center-x", "NaN"},
		{"texwarp", "-in", inPath, "-o", outPath, "-center-y", "+Inf"},
		{"texwarp", "-in", inPath, "-o", outPath, "-mix", "1.1"},
		{"texwarp", "-in", inPath, "-o", outPath, "-angle", "90"},
		{"texwarp", "-in", inPath, "-o", outPath, "-mode", "swirl", "-angle", "1441"},
		{"texwarp", "-in", inPath, "-o", outPath, "-mode", "swirl", "-strength", "1"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}

	// Verify -json failure output on missing input.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texwarp", "-in", filepath.Join(dir, "missing.png"), "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want %d", code, ExitFailed)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Command != "texwarp" || errDoc.Error == "" {
		t.Fatalf("unexpected error json doc: %+v", errDoc)
	}
}
