package texbl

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

func TestTexBlurCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			v := uint8(40)
			if x >= 8 {
				v = 220
			}
			a := uint8(120)
			if x >= 8 {
				a = 240
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: a})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// Gaussian + -tile + -json.
	gaussOut := filepath.Join(dir, "gauss.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texblur", inPath, "-mode", "gaussian", "-radius", "2.5", "-tile", "-json", "-o", gaussOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texblur gaussian exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tblrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texblur" || doc.Mode != "gaussian" || doc.Width != 16 || doc.Height != 16 || !doc.Tile || doc.Output != gaussOut {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	gotGauss := clikittest.ReadNRGBA(t, gaussOut)
	if gotGauss.NRGBAAt(0, 0).A != 120 || gotGauss.NRGBAAt(8, 0).A != 240 {
		t.Fatalf("expected alpha preserved by default")
	}

	// Bilateral with -preserve-alpha=false.
	bilatOut := filepath.Join(dir, "bilat.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texblur", inPath, "-mode", "bilateral", "-radius", "2", "-sigma-color", "0.2", "-preserve-alpha=false", "-o", bilatOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texblur bilateral exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), bilatOut) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}

	// Directional + JPEG output.
	dirOut := filepath.Join(dir, "dir.jpg")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texblur", inPath, "-mode", "directional", "-radius", "3", "-angle", "45", "-o", dirOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texblur directional exit %d, stderr=%s", code, stderr.String())
	}

	// Unsharp mask.
	sharpOut := filepath.Join(dir, "sharp.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texblur", inPath, "-mode", "unsharp", "-radius", "1.5", "-amount", "1.5", "-threshold", "0.05", "-o", sharpOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texblur unsharp exit %d, stderr=%s", code, stderr.String())
	}
}

func TestTexBlurCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texblur"},
		{"texblur", inPath},
		{"texblur", inPath, "-mode", "unknown", "-o", outPath},
		{"texblur", inPath, "-radius", "0.1", "-o", outPath},
		{"texblur", inPath, "-radius", "100", "-o", outPath},
		{"texblur", inPath, "-sigma-color", "0.001", "-o", outPath},
		{"texblur", inPath, "-sigma-color", "2.0", "-o", outPath},
		{"texblur", inPath, "-amount", "-1", "-o", outPath},
		{"texblur", inPath, "-amount", "6", "-o", outPath},
		{"texblur", inPath, "-threshold", "-0.1", "-o", outPath},
		{"texblur", inPath, "-threshold", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
