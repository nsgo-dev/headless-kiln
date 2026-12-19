package texco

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

func TestTexColorBlindCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "hud.png")
	const w, h = 16, 16
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			var c color.NRGBA
			switch {
			case x < 4:
				c = color.NRGBA{R: 255, G: 0, B: 0, A: 255}
			case x < 8:
				c = color.NRGBA{R: 0, G: 255, B: 0, A: 200}
			case x < 12:
				c = color.NRGBA{R: 0, G: 0, B: 255, A: 128}
			default:
				c = color.NRGBA{R: 128, G: 128, B: 128, A: 0}
			}
			src.SetNRGBA(x, y, c)
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// 1. Default deuteranopia simulate with -json.
	simOut := filepath.Join(dir, "deut_sim.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texcolorblind",
		"-in", inPath,
		"-out", simOut,
		"-type", "deuteranopia",
		"-mode", "simulate",
		"-severity", "1.0",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcolorblind simulate exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcbdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texcolorblind" || doc.Width != w || doc.Height != h ||
		doc.Type != "deuteranopia" || doc.Mode != "simulate" || doc.Severity != 1.0 ||
		doc.Output != simOut || doc.Input != inPath {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.MeanRGBDelta <= 0 || doc.MaxRGBDelta <= 0 {
		t.Fatalf("expected non-zero RGB delta: %+v", doc)
	}

	gotSim := clikittest.ReadNRGBA(t, simOut)
	if gotSim.NRGBAAt(0, 0).A != 255 || gotSim.NRGBAAt(5, 0).A != 200 ||
		gotSim.NRGBAAt(9, 0).A != 128 || gotSim.NRGBAAt(13, 0).A != 0 {
		t.Fatalf("expected alpha preserved in output")
	}

	// 2. Daltonize mode with plain text output.
	dalOut := filepath.Join(dir, "protan_dalton.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texcolorblind",
		"-in", inPath,
		"-out", dalOut,
		"-type", "protanopia",
		"-mode", "daltonize",
		"-severity", "0.8",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcolorblind daltonize exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), dalOut) ||
		!strings.Contains(stdout.String(), "type=protanopia") ||
		!strings.Contains(stdout.String(), "mode=daltonize") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}

	// 3. Achromatopsia produces monochrome output.
	achromOut := filepath.Join(dir, "achrom.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texcolorblind",
		"-in", inPath,
		"-out", achromOut,
		"-type", "achromatopsia",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcolorblind achromatopsia exit %d, stderr=%s", code, stderr.String())
	}
	gotAchrom := clikittest.ReadNRGBA(t, achromOut)
	for y := range h {
		for x := range w {
			c := gotAchrom.NRGBAAt(x, y)
			if c.R != c.G || c.G != c.B {
				t.Fatalf("achromatopsia pixel (%d,%d) not monochrome: %+v", x, y, c)
			}
		}
	}
}

func TestTexColorBlindCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 200, G: 80, B: 40, A: 255}))

	cases := [][]string{
		{"texcolorblind"},
		{"texcolorblind", "-in", inPath},
		{"texcolorblind", "-out", outPath},
		{"texcolorblind", "extra.png", "-in", inPath, "-out", outPath},
		{"texcolorblind", "-in", inPath, "-out", outPath, "-type", "invalid"},
		{"texcolorblind", "-in", inPath, "-out", outPath, "-mode", "invalid"},
		{"texcolorblind", "-in", inPath, "-out", outPath, "-severity", "-0.1"},
		{"texcolorblind", "-in", inPath, "-out", outPath, "-severity", "1.5"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Failure with -json emits a valid JSON error envelope.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"texcolorblind", "-in", filepath.Join(dir, "missing.png"), "-out", outPath, "-json"}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Command != "texcolorblind" || errDoc.Error == "" {
		t.Fatalf("unexpected error envelope: %+v", errDoc)
	}
}
