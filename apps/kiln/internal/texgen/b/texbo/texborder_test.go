package texbo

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

func TestTexBorderCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "icon.png")
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := 8; y < 24; y++ {
		for x := 8; x < 24; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 180, G: 90, B: 40, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	// JSON mode with rarity preset, rounded corners, and bg-color.
	outJSON := filepath.Join(dir, "legendary.png")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texborder",
		"-in", inPath,
		"-out", outJSON,
		"-style", "bevel",
		"-rarity", "legendary",
		"-thickness", "4",
		"-radius", "6",
		"-bg-color", "#1a1a24",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texborder exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tbrdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texborder" {
		t.Fatalf("unexpected result header: %+v", doc)
	}
	if doc.SrcWidth != 32 || doc.SrcHeight != 32 || doc.OutWidth != 32 || doc.OutHeight != 32 {
		t.Fatalf("unexpected dimensions: %+v", doc)
	}
	if doc.Style != "bevel" || doc.Rarity != "legendary" || doc.Color != "#f39c12" || doc.Thickness != 4 || doc.Radius != 6 || !doc.Inset {
		t.Fatalf("unexpected report fields: %+v", doc)
	}
	if doc.BorderPixels <= 0 {
		t.Fatalf("expected positive BorderPixels, got %d", doc.BorderPixels)
	}

	got := clikittest.ReadNRGBA(t, outJSON)
	if got.NRGBAAt(0, 0).A != 0 {
		t.Fatalf("expected rounded corner (0,0) to be transparent, got %+v", got.NRGBAAt(0, 0))
	}
	if got.NRGBAAt(6, 16).A != 255 {
		t.Fatalf("expected bg-color to fill transparent interior, got %+v", got.NRGBAAt(6, 16))
	}

	// Plain text mode with outset (-inset=false) and explicit -color overriding -rarity.
	outPlain := filepath.Join(dir, "outset.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"texborder",
		"-in", inPath,
		"-out", outPlain,
		"-style", "solid",
		"-rarity", "epic",
		"-color", "#ff0000",
		"-thickness", "4",
		"-inset=false",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texborder outset exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "40x40") || !strings.Contains(stdout.String(), "#ff0000") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	gotOutset := clikittest.ReadNRGBA(t, outPlain)
	if gotOutset.Bounds().Dx() != 40 || gotOutset.Bounds().Dy() != 40 {
		t.Fatalf("expected 40x40 outset image, got %v", gotOutset.Bounds())
	}
	if c := gotOutset.NRGBAAt(0, 0); c != (color.NRGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("expected red border at (0,0), got %+v", c)
	}
}

func TestTexBorderCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texborder"},
		{"texborder", "-in", inPath},
		{"texborder", "-out", outPath},
		{"texborder", "-in", inPath, "-out", outPath, "extra"},
		{"texborder", "-in", inPath, "-out", outPath, "-style", "unknown"},
		{"texborder", "-in", inPath, "-out", outPath, "-rarity", "unknown"},
		{"texborder", "-in", inPath, "-out", outPath, "-color", "not-a-color"},
		{"texborder", "-in", inPath, "-out", outPath, "-bg-color", "#123"},
		{"texborder", "-in", inPath, "-out", outPath, "-thickness", "0"},
		{"texborder", "-in", inPath, "-out", outPath, "-radius", "-1"},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
