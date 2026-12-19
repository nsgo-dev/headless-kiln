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

func TestTexFilterCLIAllOps(t *testing.T) {
	dir := t.TempDir()

	// Create a gradient heightmap with a pit and ridge for testing.
	heightPath := filepath.Join(dir, "height.png")
	hf := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			v := uint8((x*6 + y*2) % 256)
			hf.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	clitest3.WriteTestNRGBA(t, heightPath, hf)

	colorPath := filepath.Join(dir, "color.png")
	clitest3.WriteTestNRGBA(t, colorPath, clitest3.SolidNRGBA(16, 16, color.NRGBA{R: 255, G: 0, B: 0, A: 255}))

	cases := []struct {
		name string
		args []string
		op   string
	}{
		{
			name: "height-to-normal",
			args: []string{"texfilter", heightPath, "-op", "height-to-normal", "-strength", "3.0", "-wrap", "-json", "-o", filepath.Join(dir, "normal.png")},
			op:   "height-to-normal",
		},
		{
			name: "height-to-normal-directx",
			args: []string{"texfilter", heightPath, "-op", "height-to-normal", "-directx", "-json", "-o", filepath.Join(dir, "normal_dx.png")},
			op:   "height-to-normal",
		},
		{
			name: "normal-to-curvature",
			args: []string{"texfilter", filepath.Join(dir, "normal.png"), "-op", "normal-to-curvature", "-strength", "1.5", "-radius", "2", "-wrap", "-json", "-o", filepath.Join(dir, "curv.png")},
			op:   "normal-to-curvature",
		},
		{
			name: "normal-invert-y",
			args: []string{"texfilter", filepath.Join(dir, "normal.png"), "-op", "normal-invert-y", "-json", "-o", filepath.Join(dir, "normal_inv.png")},
			op:   "normal-invert-y",
		},
		{
			name: "ao-from-height",
			args: []string{"texfilter", heightPath, "-op", "ao-from-height", "-radius", "6", "-strength", "1.2", "-wrap", "-json", "-o", filepath.Join(dir, "ao.png")},
			op:   "ao-from-height",
		},
		{
			name: "seamless-blend",
			args: []string{"texfilter", heightPath, "-op", "seamless-blend", "-blend-width", "0.25", "-json", "-o", filepath.Join(dir, "seamless.png")},
			op:   "seamless-blend",
		},
		{
			name: "sharpen",
			args: []string{"texfilter", heightPath, "-op", "sharpen", "-strength", "1.2", "-radius", "1.5", "-json", "-o", filepath.Join(dir, "sharp.png")},
			op:   "sharpen",
		},
		{
			name: "blur",
			args: []string{"texfilter", heightPath, "-op", "blur", "-radius", "2.0", "-wrap", "-json", "-o", filepath.Join(dir, "blur.png")},
			op:   "blur",
		},
		{
			name: "roughness-invert",
			args: []string{"texfilter", heightPath, "-op", "roughness-invert", "-json", "-o", filepath.Join(dir, "gloss.png")},
			op:   "roughness-invert",
		},
		{
			name: "desaturate",
			args: []string{"texfilter", colorPath, "-op", "desaturate", "-amount", "1.0", "-json", "-o", filepath.Join(dir, "gray.png")},
			op:   "desaturate",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr)
			if code != clicore.ExitOK {
				t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}
			var doc clitexpack.TexfilterResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "texfilter" || doc.Op != tc.op {
				t.Fatalf("unexpected result doc: %+v", doc)
			}
			got := clitest3.ReadTestNRGBA(t, doc.File)
			if got.Bounds().Dx() != doc.Width || got.Bounds().Dy() != doc.Height {
				t.Fatalf("output size %dx%d != doc %dx%d", got.Bounds().Dx(), got.Bounds().Dy(), doc.Width, doc.Height)
			}
		})
	}

	// Verify desaturate Rec.709 red pixel output.
	gray := clitest3.ReadTestNRGBA(t, filepath.Join(dir, "gray.png"))
	if p := gray.NRGBAAt(8, 8); p != (color.NRGBA{R: 54, G: 54, B: 54, A: 255}) {
		t.Fatalf("desaturate red = %+v, want {54 54 54 255}", p)
	}

	// Verify seamless-blend reduced border seam delta on a linear gradient.
	gradPath := filepath.Join(dir, "grad.png")
	grad := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			grad.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 255 / 31), G: uint8(y * 255 / 31), B: 128, A: 255})
		}
	}
	clitest3.WriteTestNRGBA(t, gradPath, grad)
	seamlessGrad := filepath.Join(dir, "grad_seamless.png")
	var outBuf, errBuf bytes.Buffer
	if code := cliassetgraph.Run([]string{"texfilter", gradPath, "-op", "seamless-blend", "-o", seamlessGrad}, nil, &outBuf, &errBuf); code != clicore.ExitOK {
		t.Fatalf("plain seamless-blend failed: code=%d stderr=%s", code, errBuf.String())
	}
	sg := clitest3.ReadTestNRGBA(t, seamlessGrad)
	if math.Abs(float64(sg.NRGBAAt(0, 16).R)-float64(sg.NRGBAAt(31, 16).R)) > 12 {
		t.Fatalf("expected seamless border match, got x=0:%d x=31:%d", sg.NRGBAAt(0, 16).R, sg.NRGBAAt(31, 16).R)
	}
}

func TestTexFilterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clitest3.WriteTestNRGBA(t, inPath, clitest3.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texfilter"},
		{"texfilter", inPath, "-o", outPath},
		{"texfilter", inPath, "-op", "blur"},
		{"texfilter", inPath, "-op", "unknown-op", "-o", outPath},
		{"texfilter", inPath, "-op", "seamless-blend", "-blend-width", "0.9", "-o", outPath},
		{"texfilter", inPath, "-op", "desaturate", "-amount", "2.0", "-o", outPath},
		{"texfilter", inPath, "-op", "blur", "-radius", "-1", "-o", outPath},
		{"texfilter", inPath, "-op", "sharpen", "-strength", "-1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
