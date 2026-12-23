package texh

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexheightbakeOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "height.png")
	src := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			dx := float64(x - 12)
			dy := float64(y - 12)
			h := math.Max(0, 1.0-math.Hypot(dx, dy)/10.0)
			v := uint8(math.Round(h * 255.0))
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// OpenGL default with -json.
	outGL := filepath.Join(dir, "out_gl")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texheightbake", inPath, "-out-dir", outGL, "-strength", "6", "-ao-radius", "6", "-ao-strength", "2.0", "-curvature-strength", "5.0", "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texheightbake gl exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc thbkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texheightbake" || doc.Width != 24 || doc.Height != 24 || doc.DirectX || !doc.Tile || doc.Strength != 6 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	for _, name := range []string{"normal.png", "ao.png", "curvature.png", "heightbake.json"} {
		if _, err := os.Stat(filepath.Join(outGL, name)); err != nil {
			t.Fatalf("missing output %s: %v", name, err)
		}
	}
	normGL := clikittest.ReadNRGBA(t, filepath.Join(outGL, "normal.png"))

	// DirectX + -wrap=false + text output.
	outDX := filepath.Join(dir, "out_dx")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texheightbake", inPath, "-out-dir", outDX, "-strength", "6", "-directx", "-wrap=false"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texheightbake dx exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDX) || !strings.Contains(stdout.String(), "directx") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	normDX := clikittest.ReadNRGBA(t, filepath.Join(outDX, "normal.png"))
	if normGL.NRGBAAt(12, 8).G <= 128 || normDX.NRGBAAt(12, 8).G >= 128 {
		t.Fatalf("expected DirectX to flip G on top slope: gl=%v dx=%v", normGL.NRGBAAt(12, 8), normDX.NRGBAAt(12, 8))
	}
}

func TestTexheightbakeUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outDir := filepath.Join(dir, "out")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texheightbake"},
		{"texheightbake", inPath},
		{"texheightbake", inPath, "extra.png", "-out-dir", outDir},
		{"texheightbake", inPath, "-out-dir", outDir, "-strength", "0.05"},
		{"texheightbake", inPath, "-out-dir", outDir, "-strength", "40"},
		{"texheightbake", inPath, "-out-dir", outDir, "-ao-radius", "0"},
		{"texheightbake", inPath, "-out-dir", outDir, "-ao-radius", "64"},
		{"texheightbake", inPath, "-out-dir", outDir, "-ao-strength", "-0.5"},
		{"texheightbake", inPath, "-out-dir", outDir, "-ao-strength", "5"},
		{"texheightbake", inPath, "-out-dir", outDir, "-curvature-strength", "0.05"},
		{"texheightbake", inPath, "-out-dir", outDir, "-curvature-strength", "20"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
