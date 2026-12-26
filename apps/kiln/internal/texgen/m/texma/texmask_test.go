package texma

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

func TestTexMaskCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "decal.png")
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			if x >= 8 && x < 24 && y >= 8 && y < 24 {
				src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
			}
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// Erode + -json, inverted.
	eroded := filepath.Join(dir, "erode.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texmask", inPath, "-mode", "erode", "-invert", "-json", "-o", eroded}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texmask erode exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc tmskResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texmask" || doc.Mode != "erode" || doc.Source != "luma" || doc.Width != 32 || doc.Height != 32 || doc.Output != eroded {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	got := clikittest.ReadNRGBA(t, eroded)
	if got.NRGBAAt(16, 16).R != 0 || got.NRGBAAt(8, 16).R != 255 || got.NRGBAAt(0, 0).R != 255 {
		t.Fatalf("unexpected inverted erosion: center=%d edge=%d corner=%d", got.NRGBAAt(16, 16).R, got.NRGBAAt(8, 16).R, got.NRGBAAt(0, 0).R)
	}

	// Dilate by the alpha.
	grown := filepath.Join(dir, "dilate.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texmask", inPath, "-mode", "dilate", "-source", "alpha", "-radius", "3", "-o", grown}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texmask dilate exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), grown) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}
	got = clikittest.ReadNRGBA(t, grown)
	if got.NRGBAAt(5, 16).R != 255 || got.NRGBAAt(4, 16).R != 0 {
		t.Fatalf("unexpected dilation by 3 px: %d, %d", got.NRGBAAt(5, 16).R, got.NRGBAAt(4, 16).R)
	}
}

// TestTexMaskDrawsWhatItDid holds the erode and dilate masks to what they were when texmask also drew threshold, sdf and sobel masks.
func TestTexMaskDrawsWhatItDid(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.png"), filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, in, clikittest.Sprite(37, 29, true))
	for _, c := range []struct{ args, want string }{
		{"-mode erode -source alpha", "3a4405f5ae858121"},
		{"-mode dilate -source alpha -radius 3 -invert", "94b911f0789e0a28"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"texmask", in, "-o", out}, strings.Fields(c.args)...), nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%s: exit %d, %s", c.args, code, stderr.String())
		}
		if got := clikittest.Hash(clikittest.ReadNRGBA(t, out)); got != c.want {
			t.Errorf("texmask %s: hash %s, want %s", c.args, got, c.want)
		}
	}
}

// TestTexMaskMovedModes asks for the modes other commands took over: each exits 2 and names the command.
func TestTexMaskMovedModes(t *testing.T) {
	for args, want := range map[string]string{
		"-mode threshold":              "kiln texthreshold",
		"-mode SDF":                    "kiln texsdf",
		"-mode sobel":                  "kiln texedge",
		"":                             "kiln texsdf",
		"-mode threshold -softness .1": "kiln texthreshold",
		"-mode sdf -spread 8":          "kiln texsdf",
	} {
		var stdout, stderr bytes.Buffer
		code := Run(append([]string{"texmask", "in.png", "-o", "out.png"}, strings.Fields(args)...), nil, &stdout, &stderr)
		if code != ExitUsage || !strings.Contains(stderr.String(), want) {
			t.Errorf("texmask %s: exit %d, stderr %q lacks %q", args, code, stderr.String(), want)
		}
	}
}

func TestTexMaskCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texmask"},
		{"texmask", inPath},
		{"texmask", inPath, "-mode", "unknown", "-o", outPath},
		{"texmask", inPath, "-mode", "erode", "-source", "cmyk", "-o", outPath},
		{"texmask", inPath, "-mode", "erode", "-threshold", "-0.1", "-o", outPath},
		{"texmask", inPath, "-mode", "erode", "-threshold", "1.5", "-o", outPath},
		{"texmask", inPath, "-mode", "erode", "-radius", "0", "-o", outPath},
		{"texmask", inPath, "-mode", "erode", "-radius", "40", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
