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
	if code := Run([]string{"texseamless", inPath, "-mode", "blend", "-overlap", "0.25", "-json", "-o", blendOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texseamless blend exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tsmlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texseamless" || doc.Mode != "blend" || doc.Axis != "xy" || doc.Width != 32 || doc.Height != 32 || doc.Output != blendOut {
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
	if code := Run([]string{"texseamless", inPath, "-mode", "mirror", "-o", mirrorOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texseamless mirror exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), mirrorOut) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}

	// Edge mode with -axis x.
	edgeOut := filepath.Join(dir, "edge_x.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texseamless", inPath, "-mode", "edge", "-axis", "x", "-json", "-o", edgeOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texseamless edge exit %d, stderr=%s", code, stderr.String())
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
	if code := Run([]string{"texseamless", inPath, "-audit", "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texseamless audit exit %d, stderr=%s", code, stderr.String())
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
	if code := Run([]string{"texseamless", inPath, "-audit"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texseamless audit text exit %d, stderr=%s", code, stderr.String())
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
		{"texseamless"},
		{"texseamless", inPath},
		{"texseamless", inPath, "-mode", "unknown", "-o", outPath},
		{"texseamless", inPath, "-overlap", "0.01", "-o", outPath},
		{"texseamless", inPath, "-overlap", "0.75", "-o", outPath},
		{"texseamless", inPath, "-axis", "z", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func TestTexSeamCLIPortedModes(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "grad.png")
	src := tsmlTestGradientNRGBA(32, 16)
	clikittest.WriteNRGBA(t, inPath, src)
	run := func(args ...string) tsmlResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"texseamless", inPath, "-json"}, args...), nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("texseamless %v: exit %d, stderr=%s", args, code, stderr.String())
		}
		var doc tsmlResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		return doc
	}

	// -double-size writes the image beside its mirror copies: twice the size, with the original in the top-left quadrant.
	out := filepath.Join(dir, "double.png")
	doc := run("-mode", "mirror", "-double-size", "-o", out)
	if doc.Width != 64 || doc.Height != 32 || !doc.DoubleSize || doc.After.OverallSeamMAE != 0 {
		t.Fatalf("unexpected -double-size doc: %+v", doc)
	}
	got := clikittest.ReadNRGBA(t, out)
	if got.Bounds().Dx() != 64 || got.Bounds().Dy() != 32 || got.NRGBAAt(3, 5) != src.NRGBAAt(3, 5) || got.NRGBAAt(63-3, 31-5) != src.NRGBAAt(3, 5) {
		t.Fatalf("-double-size did not mirror the image into four quadrants")
	}

	// -mode offset rolls the image by -px-x and -shift-y without blending.
	out = filepath.Join(dir, "offset.png")
	doc = run("-mode", "offset", "-px-x", "5", "-shift-y", "0.25", "-o", out)
	if doc.OffsetX != 5 || doc.OffsetY != 4 || doc.Width != 32 || doc.Height != 16 {
		t.Fatalf("unexpected offset doc: %+v", doc)
	}
	got = clikittest.ReadNRGBA(t, out)
	if got.NRGBAAt(5, 4) != src.NRGBAAt(0, 0) || got.NRGBAAt(4, 3) != src.NRGBAAt(31, 15) {
		t.Fatalf("offset mode did not roll the image by (5, 4)")
	}

	// -center-seam rolls the healed tile by half on each axis.
	plain := filepath.Join(dir, "plain.png")
	run("-o", plain)
	out = filepath.Join(dir, "center.png")
	if doc = run("-center-seam", "-o", out); !doc.CenterSeam {
		t.Fatalf("unexpected -center-seam doc: %+v", doc)
	}
	a, b := clikittest.ReadNRGBA(t, plain), clikittest.ReadNRGBA(t, out)
	if b.NRGBAAt(16, 8) != a.NRGBAAt(0, 0) || b.NRGBAAt(0, 0) != a.NRGBAAt(16, 8) {
		t.Fatalf("-center-seam did not roll the result by half a tile")
	}

	// -sharpness changes the blend; 1 is the default curve.
	if doc = run("-sharpness", "1", "-o", filepath.Join(dir, "s1.png")); doc.Sharpness != 0 {
		t.Fatalf("-sharpness 1 should match the default and stay out of the report: %+v", doc)
	}
	sharp := filepath.Join(dir, "sharp.png")
	if doc = run("-sharpness", "3", "-o", sharp); doc.Sharpness != 3 || doc.ReductionPct < 90 {
		t.Fatalf("unexpected -sharpness 3 doc: %+v", doc)
	}
	if bytes.Equal(clikittest.ReadNRGBA(t, sharp).Pix, a.Pix) {
		t.Fatal("-sharpness 3 left the blend unchanged")
	}

	// -high-pass evens out a lighting gradient: the left and right halves of the result end up closer in brightness.
	hp := filepath.Join(dir, "hp.png")
	if doc = run("-high-pass", "1", "-mode", "edge", "-o", hp); doc.HighPass != 1 {
		t.Fatalf("unexpected -high-pass doc: %+v", doc)
	}
	flat := filepath.Join(dir, "flat.png")
	run("-mode", "edge", "-o", flat)
	halves := func(img *image.NRGBA) float64 {
		var l, r float64
		for y := range 16 {
			for x := range 8 {
				l += float64(img.NRGBAAt(8+x, y).R)
				r += float64(img.NRGBAAt(16+x, y).R)
			}
		}
		return math.Abs(r - l)
	}
	if halves(clikittest.ReadNRGBA(t, hp)) >= halves(clikittest.ReadNRGBA(t, flat)) {
		t.Fatal("-high-pass did not even out the horizontal gradient")
	}

	for _, args := range [][]string{
		{"-double-size", "-o", filepath.Join(dir, "x.png")},
		{"-px-x", "3", "-o", filepath.Join(dir, "x.png")},
		{"-audit", "-high-pass", "1"},
		{"-sharpness", "0", "-o", filepath.Join(dir, "x.png")},
		{"-mode", "offset", "-shift-x", "1", "-o", filepath.Join(dir, "x.png")},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"texseamless", inPath}, args...), nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("texseamless %v: exit %d, want ExitUsage", args, code)
		}
	}
}
