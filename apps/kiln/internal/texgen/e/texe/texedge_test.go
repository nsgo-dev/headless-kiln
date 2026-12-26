package texe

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

func TestTexEdgeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "input.png")
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			if x < 16 {
				src.SetNRGBA(x, y, color.NRGBA{R: 30, G: 60, B: 90, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 230, G: 210, B: 180, A: 255})
			}
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// JSON output with Scharr method and mask style.
	maskOut := filepath.Join(dir, "mask.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texedge", inPath,
		"-method", "scharr",
		"-style", "mask",
		"-strength", "2.0",
		"-threshold", "0.05",
		"-wrap",
		"-o", maskOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texedge scharr exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tedgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texedge" || doc.Width != 32 || doc.Height != 32 ||
		doc.Method != "scharr" || doc.Style != "mask" ||
		doc.EdgePixelFraction <= 0 || doc.MeanStrength <= 0 || doc.PeakStrength < 0.9 ||
		doc.Output != maskOut {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	gotMask := clikittest.ReadNRGBA(t, maskOut)
	if gotMask.NRGBAAt(16, 16).R < 200 || gotMask.NRGBAAt(0, 16).R < 200 {
		t.Fatalf("expected strong edges at x=16 (%d) and wrapped seam x=0 (%d)",
			gotMask.NRGBAAt(16, 16).R, gotMask.NRGBAAt(0, 16).R)
	}

	// Text output with DoG method and ink style.
	inkOut := filepath.Join(dir, "ink.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texedge", inPath,
		"-method", "dog",
		"-style", "ink",
		"-sigma", "1.5",
		"-edge-color", "#1a1a2e",
		"-bg-color", "#f5f0e1",
		"-o", inkOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texedge dog ink exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), inkOut) ||
		!strings.Contains(stdout.String(), "method=dog") ||
		!strings.Contains(stdout.String(), "style=ink") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}

	// Overlay style with mix=0 must match input pixels bit-for-bit.
	ovOut := filepath.Join(dir, "overlay.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texedge", inPath,
		"-method", "laplacian",
		"-style", "overlay",
		"-mix", "0",
		"-o", ovOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texedge overlay exit %d, stderr=%s", code, stderr.String())
	}
	gotOv := clikittest.ReadNRGBA(t, ovOut)
	if !bytes.Equal(gotOv.Pix, src.Pix) {
		t.Fatal("expected overlay mix=0 CLI output to match input pixels")
	}

	// Alpha style produces transparent non-edge pixels and opaque edge pixels.
	alphaOut := filepath.Join(dir, "alpha.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texedge", inPath,
		"-style", "alpha",
		"-edge-color", "#224466",
		"-color-edges=false",
		"-o", alphaOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texedge alpha exit %d, stderr=%s", code, stderr.String())
	}
	gotAlpha := clikittest.ReadNRGBA(t, alphaOut)
	if gotAlpha.NRGBAAt(4, 16).A != 0 || gotAlpha.NRGBAAt(16, 16).A < 200 {
		t.Fatalf("expected alpha 0 away from edge and high at edge, got (4,16)=%d (16,16)=%d",
			gotAlpha.NRGBAAt(4, 16).A, gotAlpha.NRGBAAt(16, 16).A)
	}
}

func TestTexEdgeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texedge"},
		{"texedge", inPath},
		{"texedge", inPath, "-method", "prewitt", "-o", outPath},
		{"texedge", inPath, "-style", "sketch", "-o", outPath},
		{"texedge", inPath, "-strength", "0.05", "-o", outPath},
		{"texedge", inPath, "-strength", "25", "-o", outPath},
		{"texedge", inPath, "-threshold", "-0.1", "-o", outPath},
		{"texedge", inPath, "-threshold", "1.1", "-o", outPath},
		{"texedge", inPath, "-sigma", "0.1", "-o", outPath},
		{"texedge", inPath, "-sigma", "9.0", "-o", outPath},
		{"texedge", inPath, "-mix", "-0.1", "-o", outPath},
		{"texedge", inPath, "-mix", "1.1", "-o", outPath},
		{"texedge", inPath, "-edge-color", "#12345", "-o", outPath},
		{"texedge", inPath, "-bg-color", "nothex", "-o", outPath},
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
		"texedge", filepath.Join(dir, "missing.png"),
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil || errDoc.OK || errDoc.Command != "texedge" {
		t.Fatalf("expected failure json envelope, got %s (err=%v)", stdout.String(), err)
	}
}
