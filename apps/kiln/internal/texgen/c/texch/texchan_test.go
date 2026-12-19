package texch

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexChanCLISwizzleAndNormalOps(t *testing.T) {
	dir := t.TempDir()

	srcPath := filepath.Join(dir, "src.png")
	clikittest.WriteNRGBA(t, srcPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 200, G: 100, B: 50, A: 180}))

	maskPath := filepath.Join(dir, "mask.png")
	clikittest.WriteNRGBA(t, maskPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 90, G: 90, B: 90, A: 255}))

	// Swizzle + alpha injection + JSON output.
	outSwizzle := filepath.Join(dir, "swizzled.png")
	var stdout, stderr bytes.Buffer
	code := Run([]string{"texchan", srcPath, "-swizzle", "bgra", "-alpha", maskPath, "-json", "-o", outSwizzle}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("swizzle exit %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tchnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texchan" || doc.Swizzle != "bgra" || !doc.AlphaInjected || doc.Width != 8 || doc.Height != 8 {
		t.Fatalf("unexpected json result: %+v", doc)
	}
	got := clikittest.ReadNRGBA(t, outSwizzle).NRGBAAt(4, 4)
	if got != (color.NRGBA{R: 50, G: 100, B: 200, A: 90}) {
		t.Fatalf("swizzled pixel = %+v, want {50 100 200 90}", got)
	}

	// Normal map flip-normal-y + renormalize + plain text output.
	normalPath := filepath.Join(dir, "normal.png")
	clikittest.WriteNRGBA(t, normalPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 210, G: 180, B: 200, A: 255}))
	outNorm := filepath.Join(dir, "normal_dx.png")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"texchan", normalPath, "-flip-normal-y", "-renormalize", "-o", outNorm}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("normal exit %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "flip-normal-y") || !strings.Contains(stdout.String(), "renormalized") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
	np := clikittest.ReadNRGBA(t, outNorm).NRGBAAt(2, 2)
	nx := float64(np.R)/255.0*2.0 - 1.0
	ny := float64(np.G)/255.0*2.0 - 1.0
	nz := float64(np.B)/255.0*2.0 - 1.0
	if l := math.Sqrt(nx*nx + ny*ny + nz*nz); math.Abs(l-1.0) > 0.02 || ny >= 0 {
		t.Fatalf("unexpected renormalized flipped normal %+v (len=%.4f ny=%.4f)", np, l, ny)
	}

	// Premultiply -> Unpremultiply round-trip.
	outPre := filepath.Join(dir, "premul.png")
	outUnpre := filepath.Join(dir, "unpremul.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texchan", srcPath, "-premul", "-o", outPre}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("premul exit %d: stderr=%s", code, stderr.String())
	}
	if p := clikittest.ReadNRGBA(t, outPre).NRGBAAt(0, 0); p.R >= 200 {
		t.Fatalf("expected premultiplied R < 200, got %+v", p)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texchan", outPre, "-unpremul", "-o", outUnpre}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("unpremul exit %d: stderr=%s", code, stderr.String())
	}
	up := clikittest.ReadNRGBA(t, outUnpre).NRGBAAt(0, 0)
	if math.Abs(float64(up.R)-200) > 2 || math.Abs(float64(up.G)-100) > 2 || math.Abs(float64(up.B)-50) > 2 {
		t.Fatalf("unpremul round-trip = %+v, want ~{200 100 50 180}", up)
	}
}

func TestTexChanCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, image.NewNRGBA(image.Rect(0, 0, 2, 2)))

	cases := [][]string{
		{"texchan"},
		{"texchan", inPath},
		{"texchan", inPath, "-swizzle", "rgb", "-o", outPath},
		{"texchan", inPath, "-swizzle", "rgza", "-o", outPath},
		{"texchan", inPath, "-premul", "-unpremul", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
