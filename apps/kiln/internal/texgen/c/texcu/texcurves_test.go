package texcu

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexCurvesCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "input.png")
	src := image.NewNRGBA(image.Rect(0, 0, 32, 16))
	for y := range 16 {
		for x := range 32 {
			v := uint8((x * 255) / 31)
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 210})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// Default preset (s-curve) with -json.
	scurveOut := filepath.Join(dir, "scurve.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texcurves", inPath,
		"-o", scurveOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcurves s-curve exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tcrvCurvesResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texcurves" || doc.Width != 32 || doc.Height != 16 ||
		doc.Preset != "s-curve" || doc.MasterPoints != 4 ||
		doc.ContrastAfter <= doc.ContrastBefore || doc.Output != scurveOut {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	// Custom master curve + per-channel split with text output.
	customOut := filepath.Join(dir, "custom.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texcurves", inPath,
		"-points", "0:0,0.5:0.75,1:1",
		"-r", "0:0,0.75:0.9,1:1",
		"-o", customOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcurves custom exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), customOut) || !strings.Contains(stdout.String(), "preset=custom") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	gotCustom := clikittest.ReadNRGBA(t, customOut)
	midPx := gotCustom.NRGBAAt(16, 8)
	if math.Abs(float64(midPx.G)-195.0) > 6 || midPx.R <= midPx.G || midPx.A != 210 {
		t.Fatalf("unexpected custom curve mid pixel: %+v", midPx)
	}

	// Mix=0 produces bit-for-bit identity.
	idOut := filepath.Join(dir, "identity.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texcurves", inPath,
		"-preset", "solarize",
		"-mix", "0",
		"-o", idOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texcurves mix=0 exit %d, stderr=%s", code, stderr.String())
	}
	gotID := clikittest.ReadNRGBA(t, idOut)
	if !bytes.Equal(gotID.Pix, src.Pix) {
		t.Fatal("expected mix=0 CLI output to match input pixels bit-for-bit")
	}
}

func TestTexCurvesCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texcurves"},
		{"texcurves", inPath},
		{"texcurves", inPath, "-preset", "unknown", "-o", outPath},
		{"texcurves", inPath, "-points", "0:0,0.5:0.5,0.5:0.7,1:1", "-o", outPath},
		{"texcurves", inPath, "-points", "0.5:0.5", "-o", outPath},
		{"texcurves", inPath, "-points", "0:0,1.2:1", "-o", outPath},
		{"texcurves", inPath, "-r", "0:0,0.8:0.5,0.2:0.5,1:1", "-o", outPath},
		{"texcurves", inPath, "-g", "bad", "-o", outPath},
		{"texcurves", inPath, "-b", "0:-0.1,1:1", "-o", outPath},
		{"texcurves", inPath, "-mix", "-0.1", "-o", outPath},
		{"texcurves", inPath, "-mix", "1.1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file returns ExitFailed with JSON envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texcurves", filepath.Join(dir, "missing.png"),
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil || errDoc.OK || errDoc.Command != "texcurves" {
		t.Fatalf("expected failure json envelope, got %s (err=%v)", stdout.String(), err)
	}
}
