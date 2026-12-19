package texw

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

func TestTexWeatherCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "panel.png")
	src := image.NewNRGBA(image.Rect(0, 0, 48, 48))
	for y := range 48 {
		for x := range 48 {
			a := uint8(255)
			if x < 4 && y < 4 {
				a = 0
			}
			src.SetNRGBA(x, y, color.NRGBA{R: 120, G: 120, B: 120, A: a})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	outPath := filepath.Join(dir, "rust.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texweather", inPath,
		"-mode", "rust",
		"-amount", "0.6",
		"-scale", "1.5",
		"-seed", "11",
		"-tile=true",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texweather exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc twthResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texweather" || doc.Mode != "rust" || doc.Width != 48 || doc.Height != 48 || doc.Seed != 11 || !doc.Tileable || doc.Coverage <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: got %q want %q", doc.Output, outPath)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.NRGBAAt(1, 1).A != 0 || got.NRGBAAt(24, 24).A != 255 {
		t.Fatalf("expected alpha preserved in output")
	}

	// Text mode with non-tileable scratches.
	scratchOut := filepath.Join(dir, "scratches.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texweather", inPath,
		"-mode", "scratches",
		"-tile=false",
		"-o", scratchOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texweather scratches exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), scratchOut) || !strings.Contains(stdout.String(), "mode=scratches") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexWeatherCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texweather"},
		{"texweather", inPath},
		{"texweather", inPath, "-mode", "invalid", "-o", outPath},
		{"texweather", inPath, "-amount", "-0.1", "-o", outPath},
		{"texweather", inPath, "-amount", "1.5", "-o", outPath},
		{"texweather", inPath, "-scale", "0", "-o", outPath},
		{"texweather", inPath, "-scale", "-1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
