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

func TestTexHistCLIOperations(t *testing.T) {
	dir := t.TempDir()
	midPath := filepath.Join(dir, "mid.png")
	badPath := filepath.Join(dir, "bad.png")
	lowContrastPath := filepath.Join(dir, "low.png")

	clikittest.WriteNRGBA(t, midPath, clikittest.SolidNRGBA(16, 16, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	badImg := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			if x < 8 {
				badImg.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
			} else {
				badImg.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
	}
	clikittest.WriteNRGBA(t, badPath, badImg)

	lowImg := image.NewNRGBA(image.Rect(0, 0, 51, 8))
	for y := range 8 {
		for x := range 51 {
			v := uint8(100 + x)
			lowImg.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, lowContrastPath, lowImg)

	// Valid mid-gray albedo with -json.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texhist", midPath, "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texhist mid exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc thstResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texhist" || !doc.Pass || doc.Luma.P50 != 128 {
		t.Fatalf("unexpected mid doc: %+v", doc)
	}

	// Failing albedo without -strict exits 0, writes fixed PNG with -fix-pbr -o.
	fixedPath := filepath.Join(dir, "fixed.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texhist", badPath, "-fix-pbr", "-o", fixedPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texhist non-strict exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "FAIL") || !strings.Contains(stdout.String(), fixedPath) {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}

	// Re-auditing fixed PNG with -strict passes.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texhist", fixedPath, "-strict", "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texhist re-audit strict exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	doc = thstResult{}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal re-audit json: %v", err)
	}
	if !doc.OK || !doc.Pass || doc.DarkViolationPct != 0 || doc.BrightViolationPct != 0 {
		t.Fatalf("unexpected re-audit doc: %+v", doc)
	}

	// Failing albedo with -strict and -json exits ExitFailed and writes one JSON doc.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texhist", badPath, "-strict", "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("texhist strict exit %d, want ExitFailed; stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	doc = thstResult{}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal strict json: %v\n%s", err, stdout.String())
	}
	if doc.OK || doc.Pass || doc.Error == "" || doc.DarkViolationPct != 50.0 || doc.BrightViolationPct != 50.0 {
		t.Fatalf("unexpected strict doc: %+v", doc)
	}

	// Auto-levels output stretches low-contrast image.
	leveledPath := filepath.Join(dir, "leveled.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texhist", lowContrastPath, "-auto-levels", "-o", leveledPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texhist -auto-levels exit %d, stderr=%s", code, stderr.String())
	}
	gotLeveled := clikittest.ReadNRGBA(t, leveledPath)
	if gotLeveled.NRGBAAt(0, 0).R != 0 || gotLeveled.NRGBAAt(50, 0).R != 255 {
		t.Fatalf("expected auto-levels endpoints 0 and 255, got %d and %d",
			gotLeveled.NRGBAAt(0, 0).R, gotLeveled.NRGBAAt(50, 0).R)
	}
}

func TestTexHistCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	imgPath := filepath.Join(dir, "a.png")
	clikittest.WriteNRGBA(t, imgPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	usageCases := [][]string{
		{"texhist"},
		{"texhist", imgPath, imgPath},
		{"texhist", imgPath, "-type", "invalid"},
		{"texhist", imgPath, "-pbr-min", "-1"},
		{"texhist", imgPath, "-pbr-min", "255"},
		{"texhist", imgPath, "-pbr-max", "0"},
		{"texhist", imgPath, "-pbr-max", "256"},
		{"texhist", imgPath, "-pbr-min", "200", "-pbr-max", "100"},
		{"texhist", imgPath, "-auto-levels", "-equalize"},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
