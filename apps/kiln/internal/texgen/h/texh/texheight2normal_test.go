package texh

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

func TestTexHeight2NormalCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "height.png")
	src := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			v := uint8(math.Round((0.5*float64(x)/23.0 + 0.5*float64(y)/23.0) * 255.0))
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// JSON output with Scharr, DirectX flip-y, blur, and clamp.
	outJSON := filepath.Join(dir, "normal_dx.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texheight2normal",
		"-in", inPath,
		"-out", outJSON,
		"-filter", "scharr",
		"-channel", "luma",
		"-strength", "6.0",
		"-flip-y",
		"-wrap=false",
		"-blur", "0.8",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texheight2normal json exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc th2nResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texheight2normal" || doc.Width != 24 || doc.Height != 24 ||
		doc.Filter != "scharr" || doc.Channel != "luma" || doc.Strength != 6.0 ||
		!doc.FlipY || doc.Wrap || doc.AvgZ <= 0 || doc.AvgZ >= 1.0 || doc.MaxSlope <= 0 ||
		doc.Input != inPath || doc.Output != outJSON {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	gotDX := clikittest.ReadNRGBA(t, outJSON)
	mid := gotDX.NRGBAAt(12, 12)
	if mid.R >= 128 || mid.G >= 128 || mid.B <= 128 || mid.A != 255 {
		t.Fatalf("expected DirectX flipped normal (R<128, G<128, B>128, A=255), got %v", mid)
	}

	// Plain text output with default sobel filter and invert.
	outText := filepath.Join(dir, "normal_inv.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texheight2normal",
		"-in", inPath,
		"-out", outText,
		"-invert",
		"-wrap=false",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texheight2normal text exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outText) ||
		!strings.Contains(stdout.String(), "filter=sobel") ||
		!strings.Contains(stdout.String(), "channel=luma") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	gotInv := clikittest.ReadNRGBA(t, outText)
	midInv := gotInv.NRGBAAt(12, 12)
	if midInv.R <= 128 || midInv.G >= 128 {
		t.Fatalf("expected inverted OpenGL normal (R>128, G<128), got %v", midInv)
	}
}

func TestTexHeight2NormalCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texheight2normal"},
		{"texheight2normal", "-in", inPath},
		{"texheight2normal", "-out", outPath},
		{"texheight2normal", "-in", inPath, "-out", outPath, "extra"},
		{"texheight2normal", "-in", inPath, "-out", outPath, "-filter", "laplacian"},
		{"texheight2normal", "-in", inPath, "-out", outPath, "-channel", "rgb"},
		{"texheight2normal", "-in", inPath, "-out", outPath, "-strength", "0"},
		{"texheight2normal", "-in", inPath, "-out", outPath, "-strength", "-2"},
		{"texheight2normal", "-in", inPath, "-out", outPath, "-blur", "-0.5"},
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
		"texheight2normal",
		"-in", filepath.Join(dir, "missing.png"),
		"-out", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil || errDoc.OK || errDoc.Command != "texheight2normal" {
		t.Fatalf("expected failure json envelope, got %s (err=%v)", stdout.String(), err)
	}
}
