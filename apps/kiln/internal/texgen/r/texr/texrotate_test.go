package texr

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

func TestTexRotateCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rect.png")
	src := image.NewNRGBA(image.Rect(0, 0, 16, 8))
	for y := range 8 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 255) / 15),
				G: uint8((y * 255) / 7),
				B: 128,
				A: 255,
			})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// 1. 90 deg rotation with -expand and -json.
	out90 := filepath.Join(dir, "rot90.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texrotate",
		"-in", inPath,
		"-out", out90,
		"-angle", "90",
		"-filter", "bicubic",
		"-border", "clamp",
		"-expand",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texrotate 90 exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc trotResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texrotate" || doc.Output != out90 ||
		doc.SrcWidth != 16 || doc.SrcHeight != 8 || doc.OutWidth != 8 || doc.OutHeight != 16 ||
		doc.Angle != 90 || doc.Filter != "bicubic" || doc.Border != "clamp" || !doc.Expand || doc.NormalMap {
		t.Fatalf("unexpected json doc: %+v", doc)
	}
	got90 := clikittest.ReadNRGBA(t, out90)
	if got90.Bounds().Dx() != 8 || got90.Bounds().Dy() != 16 {
		t.Fatalf("expected 8x16 output image, got %v", got90.Bounds())
	}

	// 2. Normal-map rotation with plain text output.
	normIn := filepath.Join(dir, "normal.png")
	clikittest.WriteNRGBA(t, normIn, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 200, G: 128, B: 200, A: 255}))
	normOut := filepath.Join(dir, "normal_rot.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texrotate",
		"-in", normIn,
		"-out", normOut,
		"-angle", "90",
		"-normal-map",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texrotate normal-map exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), normOut) || !strings.Contains(stdout.String(), "normalMap=true") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
	gotNorm := clikittest.ReadNRGBA(t, normOut)
	c := gotNorm.NRGBAAt(4, 4)
	nx := float64(c.R)/255.0*2.0 - 1.0
	ny := float64(c.G)/255.0*2.0 - 1.0
	nz := float64(c.B)/255.0*2.0 - 1.0
	if math.Abs(nx) > 0.03 || ny > -0.6 || math.Abs(math.Sqrt(nx*nx+ny*ny+nz*nz)-1.0) > 0.02 {
		t.Fatalf("unexpected rotated normal pixel %+v (n=%.3f,%.3f,%.3f)", c, nx, ny, nz)
	}
}

func TestTexRotateCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texrotate"},
		{"texrotate", "-in", inPath},
		{"texrotate", "-out", outPath},
		{"texrotate", "-in", inPath, "-out", outPath, "extra"},
		{"texrotate", "-in", inPath, "-out", outPath, "-filter", "lanczos"},
		{"texrotate", "-in", inPath, "-out", outPath, "-border", "mirror"},
		{"texrotate", "-in", inPath, "-out", outPath, "-pivot-x", "-0.1"},
		{"texrotate", "-in", inPath, "-out", outPath, "-pivot-y", "1.5"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}

	// Verify -json failure output.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texrotate", "-in", filepath.Join(dir, "missing.png"), "-out", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want %d", code, ExitFailed)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Command != "texrotate" || errDoc.Error == "" {
		t.Fatalf("unexpected error json doc: %+v", errDoc)
	}
}
