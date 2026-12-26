package texco

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexColorGradeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 180, G: 120, B: 80, A: 210}))

	// Preset noir with -json produces monochrome output and preserves alpha.
	noirOut := filepath.Join(dir, "noir.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texcolorgrade", "-in", inPath, "-o", noirOut, "-preset", "noir", "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcolorgrade noir exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tcgdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texcolorgrade" || doc.Width != 8 || doc.Height != 8 || doc.Preset != "noir" || doc.Output != noirOut {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	if doc.MeanSatAfter != 0 {
		t.Fatalf("noir MeanSatAfter = %v, want 0", doc.MeanSatAfter)
	}
	noirImg := clikittest.ReadNRGBA(t, noirOut)
	p := noirImg.NRGBAAt(0, 0)
	if p.R != p.G || p.G != p.B || p.A != 210 {
		t.Fatalf("noir pixel = %+v, want grayscale with A=210", p)
	}

	// Preset noir with explicit -saturation 1.0 override retains color.
	overrideOut := filepath.Join(dir, "noir_color.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texcolorgrade", "-in", inPath, "-o", overrideOut, "-preset", "noir", "-saturation", "1.0", "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcolorgrade override exit %d, stderr=%s", code, stderr.String())
	}
	var overDoc tcgdResult
	if err := json.Unmarshal(stdout.Bytes(), &overDoc); err != nil {
		t.Fatalf("unmarshal override json: %v", err)
	}
	if overDoc.MeanSatAfter <= 0 {
		t.Fatalf("expected non-zero saturation with explicit -saturation 1.0 override, got %v", overDoc.MeanSatAfter)
	}

	// Plain text output with full ASC-CDL and balance flags.
	gradeOut := filepath.Join(dir, "graded.png")
	stdout.Reset()
	stderr.Reset()
	args := []string{
		"texcolorgrade",
		"-in", inPath,
		"-o", gradeOut,
		"-preset", "cinematic",
		"-exposure", "0.4",
		"-temperature", "0.2",
		"-tint", "-0.1",
		"-lift", "0.02,0.0,-0.02",
		"-gamma", "1.05,1.0,0.95",
		"-gain", "1.1,1.0,0.9",
		"-contrast", "1.15",
		"-saturation", "1.1",
		"-vibrance", "0.3",
	}
	if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcolorgrade plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), gradeOut) || !strings.Contains(stdout.String(), "preset=cinematic") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func TestTexColorGradeCLIUsageAndFailureErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	usageCases := [][]string{
		{"texcolorgrade"},
		{"texcolorgrade", "-in", inPath},
		{"texcolorgrade", "-o", outPath},
		{"texcolorgrade", "-in", inPath, "-o", outPath, "extra-arg"},
		{"texcolorgrade", "-in", inPath, "-o", outPath, "-preset", "bogus"},
		{"texcolorgrade", "-in", inPath, "-o", outPath, "-exposure", "10"},
		{"texcolorgrade", "-in", inPath, "-o", outPath, "-temperature", "2"},
		{"texcolorgrade", "-in", inPath, "-o", outPath, "-tint", "-2"},
		{"texcolorgrade", "-in", inPath, "-o", outPath, "-lift", "0,0"},
		{"texcolorgrade", "-in", inPath, "-o", outPath, "-lift", "2,0,0"},
		{"texcolorgrade", "-in", inPath, "-o", outPath, "-gamma", "0,1,1"},
		{"texcolorgrade", "-in", inPath, "-o", outPath, "-gamma", "a,b,c"},
		{"texcolorgrade", "-in", inPath, "-o", outPath, "-gain", "-1,1,1"},
		{"texcolorgrade", "-in", inPath, "-o", outPath, "-contrast", "5"},
		{"texcolorgrade", "-in", inPath, "-o", outPath, "-saturation", "-0.5"},
		{"texcolorgrade", "-in", inPath, "-o", outPath, "-vibrance", "1.5"},
		{"texcolorgrade", "-in", inPath, "-o", outPath, "-brightness", "1.5"},
		{"texcolorgrade", "-in", inPath, "-o", outPath, "-hsv-saturation", "-1"},
		{"texcolorgrade", "-in", inPath, "-o", outPath, "-value", "-1"},
		{"texcolorgrade", "-in", inPath, "-o", outPath, "-tint-color", "red"},
		{"texcolorgrade", "-in", inPath, "-o", outPath, "-tint-color", "#ff0000", "-tint-strength", "2"},
		{"texcolorgrade", "-in", inPath, "-o", outPath, "-tint-strength", "0.5"},
	}

	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file returns ExitFailed with valid -json error envelope.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"texcolorgrade", "-in", filepath.Join(dir, "missing.png"), "-exposure", "1", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var doc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("missing input json unmarshal: %v\n%s", err, stdout.String())
	}
	if doc.OK || doc.Command != "texcolorgrade" || doc.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", doc)
	}
}
