package texpr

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

func TestTexPremulCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			if x < 2 && y < 2 {
				src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 128})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
			}
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// 1. Premultiply with JSON output.
	premulOut := filepath.Join(dir, "premul.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texpremul",
		"-in", inPath,
		"-out", premulOut,
		"-mode", "premultiply",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texpremul premultiply exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tprmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texpremul" || doc.Mode != "premultiply" ||
		doc.Width != 4 || doc.Height != 4 || doc.SemiTransparentPixels != 4 || doc.TransparentPixels != 12 ||
		doc.Output != premulOut {
		t.Fatalf("unexpected premultiply doc: %+v", doc)
	}
	gotPremul := clikittest.ReadNRGBA(t, premulOut)
	if p := gotPremul.NRGBAAt(0, 0); p.R != 128 || p.G != 0 || p.B != 0 || p.A != 128 {
		t.Fatalf("expected premultiplied pixel (128,0,0,128), got %+v", p)
	}

	// 2. Unpremultiply with bleed and JSON output.
	unpremulOut := filepath.Join(dir, "unpremul.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texpremul",
		"-in", premulOut,
		"-out", unpremulOut,
		"-mode", "unpremultiply",
		"-bleed", "2",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texpremul unpremultiply exit %d, stderr=%s", code, stderr.String())
	}
	var unDoc tprmResult
	if err := json.Unmarshal(stdout.Bytes(), &unDoc); err != nil {
		t.Fatalf("unmarshal unpremultiply json: %v\n%s", err, stdout.String())
	}
	if !unDoc.OK || unDoc.Mode != "unpremultiply" || unDoc.BledPixels != 12 {
		t.Fatalf("unexpected unpremultiply doc: %+v", unDoc)
	}
	gotUn := clikittest.ReadNRGBA(t, unpremulOut)
	if p := gotUn.NRGBAAt(0, 0); p != (color.NRGBA{R: 255, G: 0, B: 0, A: 128}) {
		t.Fatalf("expected restored straight red (255,0,0,128), got %+v", p)
	}
	if p := gotUn.NRGBAAt(2, 0); p != (color.NRGBA{R: 255, G: 0, B: 0, A: 0}) {
		t.Fatalf("expected bled transparent pixel (255,0,0,0), got %+v", p)
	}

	// 3. Bleed mode with plain text output.
	bleedOut := filepath.Join(dir, "bleed.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texpremul",
		"-in", inPath,
		"-out", bleedOut,
		"-mode", "bleed",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texpremul bleed exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), bleedOut) ||
		!strings.Contains(stdout.String(), "mode=bleed") ||
		!strings.Contains(stdout.String(), "bled=12") {
		t.Fatalf("unexpected bleed text output: %q", stdout.String())
	}

	// 4. Flatten mode over white matte.
	flatOut := filepath.Join(dir, "flat.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texpremul",
		"-in", inPath,
		"-out", flatOut,
		"-mode", "flatten",
		"-bg-color", "#ffffff",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texpremul flatten exit %d, stderr=%s", code, stderr.String())
	}
	var flatDoc tprmResult
	if err := json.Unmarshal(stdout.Bytes(), &flatDoc); err != nil {
		t.Fatalf("unmarshal flatten json: %v\n%s", err, stdout.String())
	}
	if !flatDoc.OK || flatDoc.OpaquePixels != 16 || flatDoc.TransparentPixels != 0 {
		t.Fatalf("unexpected flatten doc: %+v", flatDoc)
	}
	gotFlat := clikittest.ReadNRGBA(t, flatOut)
	if p := gotFlat.NRGBAAt(3, 3); p != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("expected white flattened background, got %+v", p)
	}
}

func TestTexPremulCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texpremul"},
		{"texpremul", "-in", inPath},
		{"texpremul", "-out", outPath},
		{"texpremul", "-in", inPath, "-out", outPath, "extra"},
		{"texpremul", "-in", inPath, "-out", outPath, "-mode", "invalid"},
		{"texpremul", "-in", inPath, "-out", outPath, "-bleed", "-1"},
		{"texpremul", "-in", inPath, "-out", outPath, "-mode", "flatten", "-bg-color", "bad"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stdout=%q stderr=%q)",
				args, ExitUsage, code, stdout.String(), stderr.String())
		}
	}

	// A bleed has nothing to fill once premultiply zeroes transparent pixels or flatten leaves none, so asking for one is an error rather than a no-op.
	for _, mode := range []string{"premultiply", "flatten"} {
		var stdout, stderr bytes.Buffer
		args := []string{"texpremul", "-in", inPath, "-out", outPath, "-mode", mode, "-bleed", "4"}
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage || !strings.Contains(stderr.String(), "-bleed applies to -mode bleed and unpremultiply only") {
			t.Fatalf("args %v: exit %d, stderr %q, want a usage error about -bleed", args, code, stderr.String())
		}
	}
}
