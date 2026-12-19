package texh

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

func TestTexHaldCLIOperations(t *testing.T) {
	dir := t.TempDir()
	stripLUTPath := filepath.Join(dir, "strip16.png")
	haldLUTPath := filepath.Join(dir, "hald4.png")
	invHaldPath := filepath.Join(dir, "hald4_inv.png")
	inPath := filepath.Join(dir, "input.png")
	outStripPath := filepath.Join(dir, "out_strip.png")
	outHaldPath := filepath.Join(dir, "out_hald.png")

	// 1. Generate strip identity LUT with JSON output (auto-detects identity mode).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texhald",
		"-layout", "strip",
		"-size", "16",
		"-out", stripLUTPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texhald strip identity exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var stripDoc thldResult
	if err := json.Unmarshal(stdout.Bytes(), &stripDoc); err != nil {
		t.Fatalf("unmarshal strip identity json: %v\n%s", err, stdout.String())
	}
	if !stripDoc.OK || stripDoc.Command != "texhald" || stripDoc.Mode != "identity" ||
		stripDoc.Layout != "strip" || stripDoc.CubeSize != 16 ||
		stripDoc.Width != 256 || stripDoc.Height != 16 || stripDoc.Output != stripLUTPath {
		t.Fatalf("unexpected strip identity doc: %+v", stripDoc)
	}

	// 2. Generate Hald CLUT identity LUT (level 4 -> 64x64) with plain text output.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texhald",
		"-mode", "identity",
		"-layout", "hald",
		"-level", "4",
		"-out", haldLUTPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texhald hald identity exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "64x64") || !strings.Contains(stdout.String(), "layout=hald") {
		t.Fatalf("unexpected hald identity text output: %q", stdout.String())
	}
	haldImg := clikittest.ReadNRGBA(t, haldLUTPath)
	if haldImg.Bounds().Dx() != 64 || haldImg.Bounds().Dy() != 64 {
		t.Fatalf("hald output size: got %dx%d, want 64x64", haldImg.Bounds().Dx(), haldImg.Bounds().Dy())
	}

	// Create test input texture with gradient and varying alpha.
	src := image.NewNRGBA(image.Rect(0, 0, 24, 16))
	for y := range 16 {
		for x := range 24 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 255) / 23),
				G: uint8((y * 255) / 15),
				B: uint8(((x + y) * 255) / 38),
				A: uint8(100 + (x+y)%156),
			})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// 3. Apply strip identity LUT (auto-detects apply mode and strip layout).
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texhald",
		"-in", inPath,
		"-lut", stripLUTPath,
		"-out", outStripPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texhald apply strip exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var appStripDoc thldResult
	if err := json.Unmarshal(stdout.Bytes(), &appStripDoc); err != nil {
		t.Fatalf("unmarshal apply strip json: %v\n%s", err, stdout.String())
	}
	if !appStripDoc.OK || appStripDoc.Mode != "apply" || appStripDoc.Layout != "strip" ||
		appStripDoc.CubeSize != 16 || appStripDoc.MeanDeltaRGB >= 0.01 {
		t.Fatalf("unexpected apply strip doc: %+v", appStripDoc)
	}

	// 4. Apply inverted Hald CLUT at strength 0.5 with plain text output.
	invHald := image.NewNRGBA(haldImg.Bounds())
	for i := 0; i < len(haldImg.Pix); i += 4 {
		invHald.Pix[i+0] = 255 - haldImg.Pix[i+0]
		invHald.Pix[i+1] = 255 - haldImg.Pix[i+1]
		invHald.Pix[i+2] = 255 - haldImg.Pix[i+2]
		invHald.Pix[i+3] = 255
	}
	clikittest.WriteNRGBA(t, invHaldPath, invHald)

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texhald",
		"-in", inPath,
		"-lut", invHaldPath,
		"-strength", "0.5",
		"-out", outHaldPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texhald apply hald exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "mode=apply") ||
		!strings.Contains(stdout.String(), "layout=hald") ||
		!strings.Contains(stdout.String(), "strength=0.500") {
		t.Fatalf("unexpected apply hald text output: %q", stdout.String())
	}
	gotHald := clikittest.ReadNRGBA(t, outHaldPath)
	if gotHald.NRGBAAt(0, 0).A != src.NRGBAAt(0, 0).A {
		t.Fatalf("alpha not preserved: got %d, want %d", gotHald.NRGBAAt(0, 0).A, src.NRGBAAt(0, 0).A)
	}
}

func TestTexHaldCLIUsageAndFailureErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	badLUTPath := filepath.Join(dir, "bad_lut.png")
	outPath := filepath.Join(dir, "out.png")

	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 120, G: 80, B: 40, A: 255}))
	clikittest.WriteNRGBA(t, badLUTPath, clikittest.SolidNRGBA(20, 10, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	usageCases := [][]string{
		{"texhald"},
		{"texhald", "extra-arg", "-out", outPath},
		{"texhald", "-mode", "invalid", "-out", outPath},
		{"texhald", "-layout", "cube", "-out", outPath},
		{"texhald", "-size", "2", "-out", outPath},
		{"texhald", "-size", "65", "-out", outPath},
		{"texhald", "-level", "1", "-out", outPath},
		{"texhald", "-level", "17", "-out", outPath},
		{"texhald", "-strength", "-0.1", "-out", outPath},
		{"texhald", "-strength", "1.5", "-out", outPath},
		{"texhald", "-in", inPath, "-out", outPath},
		{"texhald", "-lut", badLUTPath, "-out", outPath},
		{"texhald", "-mode", "apply", "-in", inPath, "-out", outPath},
		{"texhald", "-mode", "apply", "-lut", badLUTPath, "-out", outPath},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Bad LUT dimensions should fail at runtime with ExitFailed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texhald",
		"-in", inPath,
		"-lut", badLUTPath,
		"-out", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad LUT dimensions: got exit %d, want ExitFailed (%d); stdout=%s stderr=%s", code, ExitFailed, stdout.String(), stderr.String())
	}
}
