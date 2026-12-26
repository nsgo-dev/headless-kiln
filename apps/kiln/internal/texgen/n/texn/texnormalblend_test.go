package texn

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

func TestTexNormalBlendCLIOperations(t *testing.T) {
	dir := t.TempDir()
	basePath := filepath.Join(dir, "base.png")
	detailPath := filepath.Join(dir, "detail.png")
	maskPath := filepath.Join(dir, "mask.png")

	base := clikittest.SolidNRGBA(16, 16, color.NRGBA{R: 128, G: 128, B: 255, A: 255})
	detail := clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 200, G: 140, B: 220, A: 255})
	mask := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			if x < 8 {
				mask.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
			} else {
				mask.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
	}
	clikittest.WriteNRGBA(t, basePath, base)
	clikittest.WriteNRGBA(t, detailPath, detail)
	clikittest.WriteNRGBA(t, maskPath, mask)

	// End-to-end RNM with -detail-tile, -mask and -json.
	outJSON := filepath.Join(dir, "blended.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texnormalblend", basePath, detailPath,
		"-method", "rnm",
		"-detail-tile", "2",
		"-mask", maskPath,
		"-json",
		"-o", outJSON,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texnormalblend json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tnblResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texnormalblend" || doc.Width != 16 || doc.Height != 16 || doc.Method != "rnm" || doc.DetailTile != 2 || doc.Output != outJSON {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.MeanZ <= 0 || doc.MeanZ > 1 || doc.MeanTiltDeg <= 0 {
		t.Fatalf("unexpected normal stats: meanZ=%f meanTiltDeg=%f", doc.MeanZ, doc.MeanTiltDeg)
	}

	got := clikittest.ReadNRGBA(t, outJSON)
	if got.NRGBAAt(2, 8).R != 128 {
		t.Fatalf("expected masked-out left pixel to stay flat R=128, got %+v", got.NRGBAAt(2, 8))
	}
	if got.NRGBAAt(12, 8).R < 180 {
		t.Fatalf("expected masked-in right pixel to carry detail slope, got %+v", got.NRGBAAt(12, 8))
	}
	if got.NRGBAAt(12, 8).A != 255 {
		t.Fatalf("expected alpha=255, got %d", got.NRGBAAt(12, 8).A)
	}

	// Text mode with whiteout and -directx.
	outText := filepath.Join(dir, "whiteout.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texnormalblend", basePath, detailPath,
		"-method", "whiteout",
		"-directx",
		"-o", outText,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texnormalblend text exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outText) || !strings.Contains(stdout.String(), "method=whiteout") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
	gotWhiteout := clikittest.ReadNRGBA(t, outText)
	if gotWhiteout.NRGBAAt(4, 4).G >= 128 {
		t.Fatalf("expected -directx to invert G below 128, got %+v", gotWhiteout.NRGBAAt(4, 4))
	}
}

func TestTexNormalBlendCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	basePath := filepath.Join(dir, "base.png")
	detailPath := filepath.Join(dir, "detail.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, basePath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 255, A: 255}))
	clikittest.WriteNRGBA(t, detailPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 255, A: 255}))

	cases := [][]string{
		{"texnormalblend"},
		{"texnormalblend", basePath},
		{"texnormalblend", basePath, detailPath},
		{"texnormalblend", basePath, detailPath, "-method", "unknown", "-o", outPath},
		{"texnormalblend", basePath, detailPath, "-base-strength", "-0.1", "-o", outPath},
		{"texnormalblend", basePath, detailPath, "-base-strength", "5.0", "-o", outPath},
		{"texnormalblend", basePath, detailPath, "-detail-strength", "-0.1", "-o", outPath},
		{"texnormalblend", basePath, detailPath, "-detail-strength", "Inf", "-o", outPath},
		{"texnormalblend", basePath, detailPath, "-detail-tile-x", "0", "-o", outPath},
		{"texnormalblend", basePath, detailPath, "-detail-offset-y", "NaN", "-o", outPath},
		{"texnormalblend", basePath, detailPath, "-detail-tile", "0", "-o", outPath},
		{"texnormalblend", basePath, detailPath, "-detail-tile", "-1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
