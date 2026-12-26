package texr

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTexRoughCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "albedo.png")
	src := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	for y := range 40 {
		for x := range 40 {
			v := uint8((x * 255) / 39)
			a := uint8(255)
			if x < 4 && y < 4 {
				a = 0
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: a})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	outPath := filepath.Join(dir, "rough.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texroughness", inPath,
		"-min", "0.15",
		"-max", "0.9",
		"-invert-luma=true",
		"-variance-weight", "0.4",
		"-edge-polish", "-0.2",
		"-radius", "3",
		"-contrast", "1.1",
		"-exponent", "0.95",
		"-wrap=true",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texroughness exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc trghResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texroughness" || doc.Width != 40 || doc.Height != 40 || doc.Min != 0.15 || doc.Max != 0.9 || doc.Gloss || !doc.Tileable {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != outPath {
		t.Fatalf("unexpected output path: got %q want %q", doc.Output, outPath)
	}
	if doc.MinValue < 0.15-1.0/255.0 || doc.MaxValue > 0.9+1.0/255.0 {
		t.Fatalf("values out of configured range: %+v", doc)
	}

	got := clikittest.ReadNRGBA(t, outPath)
	if got.NRGBAAt(1, 1).A != 0 || got.NRGBAAt(20, 20).A != 255 {
		t.Fatalf("expected alpha preserved in output")
	}
	c := got.NRGBAAt(20, 20)
	if c.R != c.G || c.G != c.B {
		t.Fatalf("expected grayscale RGB, got %+v", c)
	}

	// Text output with -gloss and -wrap=false.
	glossOut := filepath.Join(dir, "gloss.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texroughness", inPath,
		"-gloss",
		"-wrap=false",
		"-o", glossOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texroughness gloss exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), glossOut) || !strings.Contains(stdout.String(), "gloss=") || !strings.Contains(stdout.String(), "tile=false") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestTexRoughCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texroughness"},
		{"texroughness", inPath},
		{"texroughness", inPath, "-min", "-0.1", "-o", outPath},
		{"texroughness", inPath, "-max", "1.2", "-o", outPath},
		{"texroughness", inPath, "-min", "0.8", "-max", "0.3", "-o", outPath},
		{"texroughness", inPath, "-variance-weight", "1.5", "-o", outPath},
		{"texroughness", inPath, "-edge-polish", "-1.5", "-o", outPath},
		{"texroughness", inPath, "-radius", "0", "-o", outPath},
		{"texroughness", inPath, "-contrast", "0", "-o", outPath},
		{"texroughness", inPath, "-exponent", "-0.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func TestTexRoughCLIPresetAndJPEG(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "albedo.png")
	src := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			v := uint8((x * 255) / 23)
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	outPath := filepath.Join(dir, "rough.jpg")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texroughness", inPath, "-preset", "stone", "-max", "0.9", "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texroughness -preset stone exit %d, stderr=%s", code, stderr.String())
	}
	var doc trghResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	// stone's minimum applies, while the explicit -max overrides its 0.95.
	if doc.Preset != "stone" || doc.Min != 0.6 || doc.Max != 0.9 || doc.Output != outPath {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := jpeg.Decode(bytes.NewReader(data)); err != nil {
		t.Fatalf("rough.jpg does not decode as JPEG: %v", err)
	}

	if code := Run([]string{"texroughness", inPath, "-preset", "glass", "-o", filepath.Join(dir, "x.png")}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("texroughness -preset glass: exit %d, want ExitUsage", code)
	}
}
