package texa

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexAOCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "height.png")
	src := image.NewNRGBA(image.Rect(0, 0, 48, 48))
	for y := range 48 {
		for x := range 48 {
			d := math.Hypot(float64(x)-24.0, float64(y)-24.0)
			v := uint8(230)
			if d < 6.0 {
				v = 20
			}
			a := uint8(255)
			if x < 2 && y < 2 {
				a = 0
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: a})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	outPath := filepath.Join(dir, "ao.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texao", inPath,
		"-radius", "10",
		"-dirs", "16",
		"-height-scale", "10",
		"-strength", "1.2",
		"-bias", "0.05",
		"-exponent", "1.1",
		"-wrap=true",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texao exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc txaoResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texao" || doc.Width != 48 || doc.Height != 48 || doc.Radius != 10 || doc.Dirs != 16 || !doc.Tileable || doc.Invert {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: got %q want %q", doc.Output, outPath)
	}
	if !(doc.MinAO < doc.MeanAO && doc.MeanAO < doc.MaxAO) {
		t.Fatalf("expected MinAO < MeanAO < MaxAO, got %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.NRGBAAt(0, 0).A != 0 || got.NRGBAAt(24, 24).A != 255 {
		t.Fatalf("expected alpha preserved in output")
	}
	if got.NRGBAAt(24, 24).R >= got.NRGBAAt(2, 2).R {
		t.Fatalf("expected pit center darker than plateau")
	}

	// Text mode with inverted cavity mask.
	cavPath := filepath.Join(dir, "cavity.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texao", inPath,
		"-invert",
		"-wrap=false",
		"-o", cavPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texao invert exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), cavPath) || !strings.Contains(stdout.String(), "invert=true") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	cav := clikittest.ReadNRGBA(t, cavPath)
	if cav.NRGBAAt(24, 24).R <= cav.NRGBAAt(2, 2).R {
		t.Fatalf("expected cavity pit center brighter than plateau")
	}
}

func TestTexAOCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texao"},
		{"texao", inPath},
		{"texao", inPath, "-radius", "0", "-o", outPath},
		{"texao", inPath, "-radius", "65", "-o", outPath},
		{"texao", inPath, "-dirs", "3", "-o", outPath},
		{"texao", inPath, "-dirs", "33", "-o", outPath},
		{"texao", inPath, "-height-scale", "0", "-o", outPath},
		{"texao", inPath, "-strength", "-0.1", "-o", outPath},
		{"texao", inPath, "-bias", "-0.1", "-o", outPath},
		{"texao", inPath, "-bias", "0.95", "-o", outPath},
		{"texao", inPath, "-exponent", "0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
