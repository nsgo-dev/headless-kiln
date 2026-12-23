package texe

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

func TestTexEmbossCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "albedo.png")
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			c := color.NRGBA{R: 70, G: 60, B: 50, A: 255}
			if x >= 8 && x < 24 && y >= 8 && y < 24 {
				c = color.NRGBA{R: 210, G: 190, B: 170, A: 255}
			}
			if x < 2 && y < 2 {
				c.A = 0
			}
			src.SetNRGBA(x, y, c)
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	outPath := filepath.Join(dir, "emboss.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texemboss", inPath,
		"-light-angle", "315",
		"-light-elevation", "45",
		"-strength", "2.5",
		"-ambient", "0.3",
		"-specular", "0.25",
		"-blend", "replace",
		"-light-color", "#fff8e8",
		"-shadow-color", "#101828",
		"-wrap=true",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texemboss exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tembResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texemboss" || doc.Width != 32 || doc.Height != 32 ||
		doc.Angle != 315 || doc.Elevation != 45 || doc.Strength != 2.5 ||
		doc.Blend != "replace" || !doc.Tileable || doc.Output != outPath ||
		doc.LightColor != "#fff8e8" || doc.ShadowColor != "#101828" {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.MaxShade <= doc.MinShade {
		t.Fatalf("expected non-zero shading range: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.NRGBAAt(0, 0).A != 0 || got.NRGBAAt(16, 16).A != 255 {
		t.Fatalf("expected alpha preserved in output")
	}
	if got.NRGBAAt(16, 8).R <= got.NRGBAAt(16, 24).R {
		t.Fatalf("expected top edge brighter than bottom edge: top=%+v bottom=%+v",
			got.NRGBAAt(16, 8), got.NRGBAAt(16, 24))
	}

	// Text output with overlay blend and -wrap=false.
	overlayOut := filepath.Join(dir, "overlay.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texemboss", inPath,
		"-blend", "overlay",
		"-wrap=false",
		"-o", overlayOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texemboss overlay exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), overlayOut) ||
		!strings.Contains(stdout.String(), "blend=overlay") ||
		!strings.Contains(stdout.String(), "tile=false") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexEmbossCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texemboss"},
		{"texemboss", inPath},
		{"texemboss", inPath, "-light-elevation", "4", "-o", outPath},
		{"texemboss", inPath, "-light-elevation", "90", "-o", outPath},
		{"texemboss", inPath, "-strength", "0", "-o", outPath},
		{"texemboss", inPath, "-ambient", "-0.1", "-o", outPath},
		{"texemboss", inPath, "-ambient", "1.5", "-o", outPath},
		{"texemboss", inPath, "-specular", "-0.1", "-o", outPath},
		{"texemboss", inPath, "-specular", "1.5", "-o", outPath},
		{"texemboss", inPath, "-blend", "screen", "-o", outPath},
		{"texemboss", inPath, "-light-color", "nope", "-o", outPath},
		{"texemboss", inPath, "-shadow-color", "#12345", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
