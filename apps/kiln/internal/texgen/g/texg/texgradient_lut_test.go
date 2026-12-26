package texg

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexGradientLUTCLIOperations(t *testing.T) {
	dir := t.TempDir()

	// Linear ramp with explicit stops, angle, smooth, and -json.
	linOut := filepath.Join(dir, "linear.png")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"gen", "tex", "gradient", "-lut",
		"-type", "linear",
		"-width", "32",
		"-height", "16",
		"-stops", "#ff0000:0,#00ff00:0.5,#0000ff:1",
		"-angle", "90",
		"-exponent", "1.5",
		"-smooth",
		"-json",
		"-o", linOut,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("gen tex gradient -lut linear exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tgradRampResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Type != "linear" || doc.Width != 32 || doc.Height != 16 || doc.StopCount != 3 || doc.AngleDeg != 90 || doc.Gamma != 1.5 || doc.Output != linOut {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	gotLin := clikittest.ReadNRGBA(t, linOut)
	if gotLin.NRGBAAt(16, 0) != (color.NRGBA{255, 0, 0, 255}) {
		t.Fatalf("expected red at top of 90-deg linear ramp, got %v", gotLin.NRGBAAt(16, 0))
	}
	if gotLin.NRGBAAt(16, 15) != (color.NRGBA{0, 0, 255, 255}) {
		t.Fatalf("expected blue at bottom of 90-deg linear ramp, got %v", gotLin.NRGBAAt(16, 15))
	}

	// Radial particle glow with alpha stops and human-readable output.
	radOut := filepath.Join(dir, "glow.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "gradient", "-lut",
		"-type", "radial",
		"-width", "33",
		"-height", "33",
		"-stops", "#ffffffff,#ffffff00",
		"-exponent", "2.0",
		"-o", radOut,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("gen tex gradient -lut radial exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), radOut) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}
	gotRad := clikittest.ReadNRGBA(t, radOut)
	if gotRad.NRGBAAt(16, 16).A != 255 || gotRad.NRGBAAt(0, 0).A != 0 {
		t.Fatalf("unexpected radial alpha: center=%d corner=%d", gotRad.NRGBAAt(16, 16).A, gotRad.NRGBAAt(0, 0).A)
	}

	// Grid calibration texture.
	gridOut := filepath.Join(dir, "grid.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"gen", "tex", "gradient",
		"-type", "grid",
		"-width", "64",
		"-height", "64",
		"-cells", "8",
		"-line-width", "2",
		"-o", gridOut,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("gen tex gradient -lut grid exit %d, stderr=%s", code, stderr.String())
	}
	gotGrid := clikittest.ReadNRGBA(t, gridOut)
	if gotGrid.NRGBAAt(0, 4) != (color.NRGBA{255, 255, 255, 255}) {
		t.Fatalf("expected grid line pixel white, got %v", gotGrid.NRGBAAt(0, 4))
	}
	if gotGrid.NRGBAAt(4, 4) != (color.NRGBA{0, 0, 0, 255}) {
		t.Fatalf("expected grid interior pixel black, got %v", gotGrid.NRGBAAt(4, 4))
	}
}

func TestTexGradientLUTCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "gradient", "-lut"},
		{"gen", "tex", "gradient", "-lut", "extra-arg", "-o", outPath},
		{"gen", "tex", "gradient", "-lut", "-type", "bogus", "-o", outPath},
		{"gen", "tex", "gradient", "-lut", "-width", "0", "-o", outPath},
		{"gen", "tex", "gradient", "-lut", "-width", "5000", "-o", outPath},
		{"gen", "tex", "gradient", "-lut", "-height", "0", "-o", outPath},
		{"gen", "tex", "gradient", "-lut", "-exponent", "0.05", "-o", outPath},
		{"gen", "tex", "gradient", "-lut", "-exponent", "9.0", "-o", outPath},
		{"gen", "tex", "gradient", "-type", "checker", "-cells", "1", "-o", outPath},
		{"gen", "tex", "gradient", "-type", "checker", "-cells", "256", "-o", outPath},
		{"gen", "tex", "gradient", "-type", "grid", "-line-width", "0", "-o", outPath},
		{"gen", "tex", "gradient", "-type", "grid", "-line-width", "32", "-o", outPath},
		{"gen", "tex", "gradient", "-lut", "-stops", "#ffffff", "-o", outPath},
		{"gen", "tex", "gradient", "-lut", "-stops", "nothex,#ffffff", "-o", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

// TestTexGradientLUTCLIGradient writes the ramp beside its PNG as an NSGo Game gradient resource and reports how it was written.
func TestTexGradientLUTCLIGradient(t *testing.T) {
	dir := t.TempDir()
	grad := filepath.Join(dir, "fire.gradient.yaml")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"gen", "tex", "gradient", "-lut", "-width", "8", "-height", "8", "-stops", "#000000,#ff4000:0.5,#ffffff", "-gradient", grad, "-o", filepath.Join(dir, "fire.png"), "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("gen tex gradient -lut -gradient exit %d, stderr=%s", code, stderr.String())
	}
	var doc tgradRampResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Gradient == nil || doc.Gradient.File != grad || !doc.Gradient.Exact || doc.Gradient.Stops != 3 || doc.Gradient.MaxError > 1 {
		t.Fatalf("gradient report %+v", doc.Gradient)
	}
	for _, args := range [][]string{{"-gradient", grad}, {"-lut", "-gradient", filepath.Join(dir, "fire.yaml")}, {"-type", "checker", "-gradient", grad}} {
		stderr.Reset()
		code := Run(append([]string{"gen", "tex", "gradient", "-o", filepath.Join(dir, "x.png")}, args...), nil, &stdout, &stderr)
		if code != ExitUsage || !strings.Contains(stderr.String(), "-gradient") {
			t.Errorf("gen tex gradient -lut %v: exit %d, stderr=%s", args, code, stderr.String())
		}
	}
}
