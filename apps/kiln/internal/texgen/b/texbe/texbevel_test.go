package texbe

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

func TestTexBevelCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "icon.png")
	src := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := 16; y < 48; y++ {
		for x := 16; x < 48; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
		}
	}
	clikittest.WriteNRGBA(t, inPath, src)

	embOut := filepath.Join(dir, "emb.png")
	nrmOut := filepath.Join(dir, "nrm.png")
	hgtOut := filepath.Join(dir, "hgt.png")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"texbevel", inPath,
		"-profile", "smooth",
		"-width", "8",
		"-strength", "6",
		"-o", embOut,
		"-normal-out", nrmOut,
		"-height-out", hgtOut,
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texbevel exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc tbvlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "texbevel" || doc.Profile != "smooth" || doc.ImgWidth != 64 || doc.ImgHeight != 64 || doc.ForegroundPixels != 32*32 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Output != embOut || doc.NormalOut != nrmOut || doc.HeightOut != hgtOut {
		t.Fatalf("unexpected output paths in doc: %+v", doc)
	}

	gotHgt := clikittest.ReadNRGBA(t, hgtOut)
	if gotHgt.NRGBAAt(4, 4).R != 0 || gotHgt.NRGBAAt(32, 32).R != 255 {
		t.Fatalf("unexpected heightmap values: out=%d center=%d", gotHgt.NRGBAAt(4, 4).R, gotHgt.NRGBAAt(32, 32).R)
	}
	gotNrm := clikittest.ReadNRGBA(t, nrmOut)
	if c := gotNrm.NRGBAAt(32, 32); c.R != 128 || c.G != 128 || c.B != 255 {
		t.Fatalf("unexpected center normal: %+v", c)
	}
	gotEmb := clikittest.ReadNRGBA(t, embOut)
	if gotEmb.NRGBAAt(4, 4).A != 0 || gotEmb.NRGBAAt(32, 32).A != 255 {
		t.Fatalf("expected embossed alpha preserved")
	}

	// DirectX normal-only output in text mode.
	dxOut := filepath.Join(dir, "nrm_dx.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"texbevel", inPath, "-profile", "chisel", "-directx", "-normal-out", dxOut}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texbevel directx exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), dxOut) {
		t.Fatalf("expected %q in stdout, got %q", dxOut, stdout.String())
	}
}

func TestTexBevelCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	clikittest.WriteNRGBA(t, inPath, clikittest.SolidNRGBA(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255}))

	cases := [][]string{
		{"texbevel"},
		{"texbevel", inPath},
		{"texbevel", inPath, "-profile", "invalid", "-o", outPath},
		{"texbevel", inPath, "-source", "r", "-o", outPath},
		{"texbevel", inPath, "-width", "0.5", "-o", outPath},
		{"texbevel", inPath, "-width", "200", "-o", outPath},
		{"texbevel", inPath, "-cutoff", "-0.1", "-o", outPath},
		{"texbevel", inPath, "-cutoff", "1.5", "-o", outPath},
		{"texbevel", inPath, "-strength", "0.01", "-o", outPath},
		{"texbevel", inPath, "-strength", "64", "-o", outPath},
		{"texbevel", inPath, "-light-elevation", "1", "-o", outPath},
		{"texbevel", inPath, "-light-elevation", "90", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
