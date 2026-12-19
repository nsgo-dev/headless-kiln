package clitests11

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
)

func TestTexBlendCLI(t *testing.T) {
	dir := t.TempDir()

	basePath := filepath.Join(dir, "base.png")
	layerPath := filepath.Join(dir, "layer.png")
	maskPath := filepath.Join(dir, "mask.png")
	flatNormalPath := filepath.Join(dir, "flat_n.png")
	detailNormalPath := filepath.Join(dir, "detail_n.png")

	clitest3.WriteTestNRGBA(t, basePath, clitest3.SolidNRGBA(16, 16, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))
	clitest3.WriteTestNRGBA(t, layerPath, clitest3.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	mask := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			v := uint8(0)
			if x >= 8 {
				v = 255
			}
			mask.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	clitest3.WriteTestNRGBA(t, maskPath, mask)

	clitest3.WriteTestNRGBA(t, flatNormalPath, clitest3.SolidNRGBA(16, 16, color.NRGBA{R: 128, G: 128, B: 255, A: 255}))
	clitest3.WriteTestNRGBA(t, detailNormalPath, clitest3.SolidNRGBA(8, 8, color.NRGBA{R: 180, G: 100, B: 240, A: 255}))

	// 1. Multiply with -json and -tile-layer 2.
	mulOut := filepath.Join(dir, "mul.png")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"texblend", basePath, layerPath,
		"-mode", "multiply",
		"-factor", "1.0",
		"-tile-layer", "2",
		"-o", mulOut,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("multiply exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc clitexpack.TexblendResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texblend" || doc.Mode != "multiply" || doc.Width != 16 || doc.Height != 16 || doc.TileLayer != 2 || doc.HasMask || doc.Output != mulOut {
		t.Fatalf("unexpected texblend json result: %+v", doc)
	}
	mulImg := clitest3.ReadTestNRGBA(t, mulOut)
	if p := mulImg.NRGBAAt(8, 8); math.Abs(float64(p.R)-64) > 1 {
		t.Fatalf("multiply pixel = %+v, want R~64", p)
	}

	// 2. Masked blend: left half stays base (128), right half becomes multiply (~64).
	maskOut := filepath.Join(dir, "masked.png")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"texblend", basePath, layerPath,
		"-mode", "multiply",
		"-mask", maskPath,
		"-o", maskOut,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("masked exit %d, stderr=%s", code, stderr.String())
	}
	var maskDoc clitexpack.TexblendResult
	if err := json.Unmarshal(stdout.Bytes(), &maskDoc); err != nil {
		t.Fatalf("unmarshal masked json: %v", err)
	}
	if !maskDoc.HasMask {
		t.Fatalf("expected hasMask=true, got %+v", maskDoc)
	}
	maskImg := clitest3.ReadTestNRGBA(t, maskOut)
	if left := maskImg.NRGBAAt(2, 8); left.R != 128 {
		t.Fatalf("masked left pixel = %+v, want untouched base R=128", left)
	}
	if right := maskImg.NRGBAAt(12, 8); math.Abs(float64(right.R)-64) > 1 {
		t.Fatalf("masked right pixel = %+v, want blended R~64", right)
	}

	// 3. Reoriented Normal Mapping (normal-rnm) with -tile-layer 2 and -directx.
	rnmOut := filepath.Join(dir, "rnm.png")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"texblend", flatNormalPath, detailNormalPath,
		"-mode", "normal-rnm",
		"-tile-layer", "2",
		"-directx",
		"-o", rnmOut,
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("normal-rnm exit %d, stderr=%s", code, stderr.String())
	}
	rnmImg := clitest3.ReadTestNRGBA(t, rnmOut)
	p := rnmImg.NRGBAAt(4, 4)
	nx := (float64(p.R)/255.0)*2.0 - 1.0
	ny := (float64(p.G)/255.0)*2.0 - 1.0
	nz := (float64(p.B)/255.0)*2.0 - 1.0
	if l := math.Sqrt(nx*nx + ny*ny + nz*nz); math.Abs(l-1.0) > 0.03 {
		t.Fatalf("normal-rnm output not unit length: %+v (len=%.3f)", p, l)
	}
}

func TestTexBlendCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.png")
	b := filepath.Join(dir, "b.png")
	out := filepath.Join(dir, "out.png")
	clitest3.WriteTestNRGBA(t, a, clitest3.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))
	clitest3.WriteTestNRGBA(t, b, clitest3.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texblend"},
		{"texblend", a, "-o", out},
		{"texblend", a, b},
		{"texblend", a, b, "-mode", "invalid-mode", "-o", out},
		{"texblend", a, b, "-factor", "1.5", "-o", out},
		{"texblend", a, b, "-factor", "-0.2", "-o", out},
		{"texblend", a, b, "-tile-layer", "0", "-o", out},
		{"texblend", a, b, "-tile-layer", "-2", "-o", out},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
