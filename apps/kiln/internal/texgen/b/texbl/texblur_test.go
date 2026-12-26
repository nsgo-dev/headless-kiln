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

	// Gaussian + -wrap + -json.
	gaussOut := filepath.Join(dir, "gauss.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texblur", inPath, "-mode", "gaussian", "-radius", "2.5", "-wrap", "-json", "-o", gaussOut}, nil, &stdout, &stderr); code != ExitOK {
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
		{"texblur", inPath, "-amount", "101", "-o", outPath},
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

// TestTexBlurCLIMergedModes covers the modes and flags that kiln texblur2d, texbilateral and texsharpen had: zoom and spin with -samples and the centre, -premultiply, -iterations, -sigma-space, highpass, laplacian and -luma-only.
func TestTexBlurCLIMergedModes(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			if x >= 4 && x < 12 && y >= 4 && y < 12 {
				src.SetNRGBA(x, y, color.NRGBA{R: 220, G: 90, B: 40, A: 200})
			}
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	run := func(args ...string) tblrResult {
		t.Helper()
		out := filepath.Join(dir, "out.png")
		var stdout, stderr bytes.Buffer
		full := append([]string{"texblur", inPath, "-json", "-o", out}, args...)
		if code := Run(full, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%v: exit %d, stderr=%s", full, code, stderr.String())
		}
		var doc tblrResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
		}
		return doc
	}

	if doc := run("-mode", "zoom", "-strength", "0.3", "-samples", "8", "-center-x", "0.25", "-center-y", "0.75"); doc.Mode != "zoom" || doc.Samples != 8 || doc.Strength != 0.3 || len(doc.Center) != 2 || doc.Center[0] != 0.25 || doc.Center[1] != 0.75 {
		t.Fatalf("zoom report: %+v", doc.TexBlurReport)
	}
	if doc := run("-mode", "spin", "-angle", "30"); doc.Mode != "spin" || doc.Samples != 16 || doc.Strength != 0 {
		t.Fatalf("spin report: %+v", doc.TexBlurReport)
	}
	if doc := run("-mode", "box", "-iterations", "3", "-premultiply", "-preserve-alpha=false"); doc.Iterations != 3 || !doc.Premultiplied {
		t.Fatalf("box report: %+v", doc.TexBlurReport)
	}
	px := clikittest.ReadNRGBA(t, filepath.Join(dir, "out.png")).NRGBAAt(3, 8)
	if px.A == 0 || px.R != 220 || px.G != 90 || px.B != 40 {
		t.Fatalf("premultiplied box blur fringe = %+v, want the square's colour with some alpha", px)
	}
	if doc := run("-mode", "bilateral", "-radius", "3", "-sigma-space", "1.5", "-iterations", "2", "-wrap"); doc.SigmaSpace != 1.5 || doc.Iterations != 2 {
		t.Fatalf("bilateral report: %+v", doc.TexBlurReport)
	}
	if doc := run("-mode", "highpass", "-radius", "1", "-amount", "8", "-luma-only"); doc.Mode != "highpass" || !doc.LumaOnly {
		t.Fatalf("highpass report: %+v", doc.TexBlurReport)
	}
	if px := clikittest.ReadNRGBA(t, filepath.Join(dir, "out.png")).NRGBAAt(0, 0); px.R != 128 || px.G != 128 || px.B != 128 {
		t.Fatalf("highpass flat area = %+v, want neutral grey", px)
	}
	if doc := run("-mode", "laplacian", "-threshold", "0.01"); doc.Mode != "laplacian" || doc.LumaOnly {
		t.Fatalf("laplacian report: %+v", doc.TexBlurReport)
	}

	// The default report has none of the new fields.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texblur", inPath, "-json", "-o", filepath.Join(dir, "plain.png")}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("plain texblur: exit %d, stderr=%s", code, stderr.String())
	}
	for _, field := range []string{"sigmaSpace", "iterations", "samples", "strength", "center", "premultiplied", "lumaOnly"} {
		if strings.Contains(stdout.String(), `"`+field+`"`) {
			t.Errorf("default report has %q: %s", field, stdout.String())
		}
	}

	outPath := filepath.Join(dir, "bad.png")
	for _, args := range [][]string{
		{"-mode", "gaussian", "-sigma-space", "2"},
		{"-mode", "unsharp", "-iterations", "2"},
		{"-iterations", "0"},
		{"-mode", "gaussian", "-samples", "8"},
		{"-mode", "zoom", "-samples", "200"},
		{"-mode", "zoom", "-strength", "0"},
		{"-strength", "2"},
		{"-mode", "spin", "-center-x", "NaN"},
		{"-mode", "highpass", "-premultiply"},
		{"-mode", "box", "-luma-only"},
		{"-o", filepath.Join(t.TempDir(), "x.glb")},
	} {
		stdout.Reset()
		stderr.Reset()
		full := append([]string{"texblur", inPath, "-o", outPath}, args...)
		if code := Run(full, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("%v: exit %d, want usage; stderr=%s", full, code, stderr.String())
		}
	}
}
