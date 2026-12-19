package cmdn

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

func TestNormDetailCLIOperations(t *testing.T) {
	dir := t.TempDir()
	basePath := filepath.Join(dir, "base.png")
	detailPath := filepath.Join(dir, "detail.png")
	maskPath := filepath.Join(dir, "mask.png")

	base := clikittest.SolidNRGBA(16, 16, color.NRGBA{R: 150, G: 120, B: 245, A: 215})
	detail := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			if x < 4 {
				detail.SetNRGBA(x, y, color.NRGBA{R: 128, G: 128, B: 255, A: 255})
			} else {
				detail.SetNRGBA(x, y, color.NRGBA{R: 180, G: 160, B: 230, A: 255})
			}
		}
	}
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

	// JSON output with mask and explicit scale-x / scale-y.
	outJSON := filepath.Join(dir, "combined.png")
	var stdout, stderr bytes.Buffer
	args := []string{
		"normdetail", basePath, detailPath,
		"-mode", "rnm",
		"-strength", "1.2",
		"-scale-x", "2",
		"-scale-y", "3",
		"-offset-x", "0.25",
		"-mask", maskPath,
		"-json",
		"-o", outJSON,
	}
	if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("normdetail json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc nrmdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "normdetail" || doc.BaseWidth != 16 || doc.BaseHeight != 16 ||
		doc.DetailWidth != 8 || doc.DetailHeight != 8 || doc.Mode != "rnm" ||
		doc.ScaleX != 2 || doc.ScaleY != 3 || doc.Output != outJSON || doc.MeanAngularDeviationDeg <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	got := clikittest.ReadNRGBA(t, outJSON)
	if got.NRGBAAt(0, 0).A != 215 || got.NRGBAAt(12, 12).A != 215 {
		t.Fatalf("expected base alpha 215 preserved")
	}

	// Plain text output with whiteout mode and DirectX flags.
	outPlain := filepath.Join(dir, "whiteout.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"normdetail", basePath, detailPath,
		"-mode", "whiteout",
		"-scale", "4",
		"-directx-base", "-directx-detail", "-directx-out",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("normdetail plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "mode=whiteout") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}

	// Zero strength preserves base normal.
	outZero := filepath.Join(dir, "zero.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"normdetail", basePath, detailPath,
		"-mode", "udn",
		"-strength", "0",
		"-json",
		"-o", outZero,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("normdetail zero exit %d, stderr=%s", code, stderr.String())
	}
	var zeroDoc nrmdResult
	if err := json.Unmarshal(stdout.Bytes(), &zeroDoc); err != nil {
		t.Fatalf("unmarshal zero json: %v", err)
	}
	if zeroDoc.MeanAngularDeviationDeg > 1e-4 {
		t.Fatalf("expected 0 deviation at strength 0, got %v", zeroDoc.MeanAngularDeviationDeg)
	}
}

func TestNormDetailCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	basePath := filepath.Join(dir, "base.png")
	detailPath := filepath.Join(dir, "detail.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, basePath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 255, A: 255}))
	clikittest.WriteNRGBA(t, detailPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 255, A: 255}))

	cases := [][]string{
		{"normdetail"},
		{"normdetail", basePath, "-o", outPath},
		{"normdetail", basePath, detailPath},
		{"normdetail", basePath, detailPath, "-mode", "invalid", "-o", outPath},
		{"normdetail", basePath, detailPath, "-strength", "-0.1", "-o", outPath},
		{"normdetail", basePath, detailPath, "-scale", "0", "-o", outPath},
		{"normdetail", basePath, detailPath, "-scale", "-2", "-o", outPath},
		{"normdetail", basePath, detailPath, "-scale-x", "0", "-o", outPath},
		{"normdetail", basePath, detailPath, "-scale-y", "-1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
