package texg

import (
	"bytes"
	"encoding/json"
	"image"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
)

func TestTexGradientCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "particle_glow.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "tex", "gradient",
		"-type", "quadratic-radial",
		"-stops", "0:#112233,#f60:0.5,1:#ffffff",
		"-dither",
		"-angle", "30",
		"-center-x", "0.5",
		"-center-y", "0.5",
		"-scale", "1.2",
		"-repeat", "clamp",
		"-alpha-from-fac",
		"-width", "96",
		"-height", "64",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex gradient exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tgradResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Type != "quadratic-radial" || doc.Repeat != "clamp" ||
		doc.Width != 96 || doc.Height != 64 || doc.StopCount != 3 || !doc.Dither || !doc.AlphaFromFac {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.Bounds().Dx() != 96 || got.Bounds().Dy() != 64 {
		t.Fatalf("unexpected output size: %v", got.Bounds())
	}

	// Text mode using -size shorthand and pingpong repeat.
	diamondOut := filepath.Join(dir, "diamond.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "tex", "gradient",
		"-type", "diamond",
		"-repeat", "pingpong",
		"-invert",
		"-size", "64",
		"-o", diamondOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen tex gradient text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), diamondOut) || !strings.Contains(stdout.String(), "type=diamond") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotDiamond := clikittest.ReadNRGBA(t, diamondOut)
	if gotDiamond.Bounds().Dx() != 64 || gotDiamond.Bounds().Dy() != 64 {
		t.Fatalf("unexpected diamond size: %v", gotDiamond.Bounds())
	}
}

func TestTexGradientCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.png")

	cases := [][]string{
		{"gen", "tex", "gradient"},
		{"gen", "tex", "gradient", "extra-arg", "-o", outPath},
		{"gen", "tex", "gradient", "-type", "unknown", "-o", outPath},
		{"gen", "tex", "gradient", "-type", "spherical", "-o", outPath},
		{"gen", "tex", "gradient", "-repeat", "mirror", "-o", outPath},
		{"gen", "tex", "gradient", "-stops", "red,blue", "-o", outPath},
		{"gen", "tex", "gradient", "-exponent", "2", "-o", outPath},
		{"gen", "tex", "gradient", "-cells", "4", "-o", outPath},
		{"gen", "tex", "gradient", "-type", "checker", "-invert", "-o", outPath},
		{"gen", "tex", "gradient", "-type", "checker", "-line-width", "4", "-o", outPath},
		{"gen", "tex", "gradient", "-type", "easing", "-lut", "-o", outPath},
		{"gen", "tex", "gradient", "-lut", "-invert", "-o", outPath},
		{"gen", "tex", "gradient", "-size", "0", "-o", outPath},
		{"gen", "tex", "gradient", "-width", "0", "-o", outPath},
		{"gen", "tex", "gradient", "-height", "8192", "-o", outPath},
		{"gen", "tex", "gradient", "-center-x", "-0.1", "-o", outPath},
		{"gen", "tex", "gradient", "-center-y", "1.5", "-o", outPath},
		{"gen", "tex", "gradient", "-scale", "0", "-o", outPath},
		{"gen", "tex", "gradient", "-scale", "-2", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

// TestTexGradientMeansTheSameWithLUT draws each type -lut takes both ways: the first stop is where it is in both, so the images differ by the color mix alone, which black and white stops hide at the ends.
func TestTexGradientMeansTheSameWithLUT(t *testing.T) {
	dir := t.TempDir()
	draw := func(args ...string) *image.NRGBA {
		t.Helper()
		out := filepath.Join(dir, "g.png")
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"gen", "tex", "gradient", "-size", "64", "-o", out}, args...), nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%v: exit %d, stderr=%s", args, code, stderr.String())
		}
		return clikittest.ReadNRGBA(t, out)
	}
	for _, kind := range tgradLUTTypes {
		field, ramp := draw("-type", kind, "-angle", "0"), draw("-type", kind, "-lut")
		for y := 0; y < 64; y++ {
			for x := 0; x < 64; x++ {
				// The field mixes linear light, so its gray is the ramp's as light; the sweep's seam is left out.
				if kind == "angular" && (y == 31 || y == 32) {
					continue
				}
				f, r := float64(field.NRGBAAt(x, y).R)/255, float64(ramp.NRGBAAt(x, y).R)/255
				if light := math.Pow((f+0.055)/1.055, 2.4); f > 0.05 && math.Abs(light-r) > 0.05 {
					t.Fatalf("%s at %d,%d: field %.3f of the way, ramp %.3f", kind, x, y, light, r)
				}
			}
		}
	}
}

func TestTexGradientStopsTakeBothOrders(t *testing.T) {
	for spec, want := range map[string][2]string{
		"#112233,#445566":             {"#112233,#445566", "#112233,#445566"},
		"0:#112233, #f60:0.5 ,1:#fff": {"#112233:0,#ff6600:0.5,#ffffff:1", "0:#112233,0.5:#ff6600,1:#ffffff"},
		"112233:0.2,0.4:abc8":         {"112233:0.2,#aabbcc88:0.4", "0.2:112233,0.4:#aabbcc88"},
		"red":                         {"red", "red"},
	} {
		if got := [2]string{tgradStops(spec, true), tgradStops(spec, false)}; got != want {
			t.Errorf("%q: got %q, want %q", spec, got, want)
		}
	}
}
