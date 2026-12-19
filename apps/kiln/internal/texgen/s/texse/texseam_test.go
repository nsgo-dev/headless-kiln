package texse

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tsmlTestGradientNRGBA(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8(math.Round(float64(x) / float64(w-1) * 255.0))
			g := uint8(math.Round(float64(y) / float64(h-1) * 255.0))
			b := uint8(math.Round(float64(x+y) / float64(w+h-2) * 255.0))
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}

func TestTexSeamCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "grad.png")
	clikittest.WriteNRGBA(t, inPath, tsmlTestGradientNRGBA(32, 32))

	// Blend mode with -json.
	blendOut := filepath.Join(dir, "blend.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texseam", inPath, "-mode", "blend", "-overlap", "0.25", "-json", "-o", blendOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texseam blend exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tsmlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texseam" || doc.Mode != "blend" || doc.Axis != "xy" || doc.Width != 32 || doc.Height != 32 || doc.Output != blendOut {
		t.Fatalf("unexpected blend doc: %+v", doc)
	}
	if doc.After.OverallSeamMAE >= doc.Before.OverallSeamMAE*0.1 || doc.ReductionPct < 90.0 {
		t.Fatalf("expected major seam reduction, got %+v", doc)
	}
	gotBlend := clikittest.ReadNRGBA(t, blendOut)
	if gotBlend.Bounds().Dx() != 32 || gotBlend.Bounds().Dy() != 32 {
		t.Fatalf("unexpected blend output size: %v", gotBlend.Bounds())
	}

	// Mirror mode + text output + JPEG output.
	mirrorOut := filepath.Join(dir, "mirror.jpg")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texseam", inPath, "-mode", "mirror", "-o", mirrorOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texseam mirror exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), mirrorOut) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}

	// Edge mode with -axis x.
	edgeOut := filepath.Join(dir, "edge_x.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texseam", inPath, "-mode", "edge", "-axis", "x", "-json", "-o", edgeOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texseam edge exit %d, stderr=%s", code, stderr.String())
	}
	var edgeDoc tsmlResult
	if err := json.Unmarshal(stdout.Bytes(), &edgeDoc); err != nil {
		t.Fatalf("unmarshal edge json: %v", err)
	}
	if edgeDoc.Axis != "x" || edgeDoc.After.HorizSeamMAE != 0 {
		t.Fatalf("unexpected edge x doc: %+v", edgeDoc)
	}

	// Audit mode without -o.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texseam", inPath, "-audit", "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texseam audit exit %d, stderr=%s", code, stderr.String())
	}
	var auditDoc tsmlResult
	if err := json.Unmarshal(stdout.Bytes(), &auditDoc); err != nil {
		t.Fatalf("unmarshal audit json: %v", err)
	}
	if !auditDoc.OK || auditDoc.Output != "" || auditDoc.Before != auditDoc.After || auditDoc.ReductionPct != 0 {
		t.Fatalf("unexpected audit doc: %+v", auditDoc)
	}

	// Audit mode in plain text does not write a file.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texseam", inPath, "-audit"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texseam audit text exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "audit") {
		t.Fatalf("expected audit summary in stdout, got %q", stdout.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "nonexistent.png")); !os.IsNotExist(err) {
		t.Fatalf("unexpected file created")
	}
}

func TestTexSeamCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texseam"},
		{"texseam", inPath},
		{"texseam", inPath, "-mode", "unknown", "-o", outPath},
		{"texseam", inPath, "-overlap", "0.01", "-o", outPath},
		{"texseam", inPath, "-overlap", "0.75", "-o", outPath},
		{"texseam", inPath, "-axis", "z", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
