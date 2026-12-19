package cmdm

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func TestMipChainCLIJSONAndStrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "leaf.png")
	outDir := filepath.Join(dir, "mips")
	stripPath := filepath.Join(dir, "strip.png")

	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			a := uint8(0)
			dx := float64(x) - 15.5
			dy := float64(y) - 15.5
			if dx*dx+dy*dy <= 10*10 {
				a = 255
			}
			src.SetNRGBA(x, y, color.NRGBA{R: 50, G: 180, B: 60, A: a})
		}
	}
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"mipchain",
		"-out-dir", outDir,
		"-filter", "bilinear",
		"-colorspace", "srgb",
		"-alpha-cutoff", "0.5",
		"-strip", stripPath,
		"-json",
		inPath,
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit %d, want 0; stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mipcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "mipchain" {
		t.Fatalf("unexpected envelope: %+v", doc.Result)
	}
	if len(doc.Levels) != 6 {
		t.Fatalf("got %d levels for 32x32, want 6", len(doc.Levels))
	}
	if doc.Filter != "bilinear" || doc.ColorSpace != "srgb" {
		t.Errorf("got filter=%q colorspace=%q", doc.Filter, doc.ColorSpace)
	}
	if doc.TotalBytes <= 0 {
		t.Errorf("expected TotalBytes > 0, got %d", doc.TotalBytes)
	}

	// Verify strip dimensions: 32 + 16 + 8 + 4 + 2 + 1 = 63 x 32.
	sf, err := os.Open(stripPath)
	if err != nil {
		t.Fatalf("open strip: %v", err)
	}
	stripImg, err := png.Decode(sf)
	sf.Close()
	if err != nil {
		t.Fatalf("decode strip: %v", err)
	}
	if stripImg.Bounds().Dx() != 63 || stripImg.Bounds().Dy() != 32 {
		t.Errorf("strip dims = %dx%d, want 63x32", stripImg.Bounds().Dx(), stripImg.Bounds().Dy())
	}

	if _, err := os.Stat(filepath.Join(outDir, "mipchain.json")); err != nil {
		t.Errorf("mipchain.json missing: %v", err)
	}
}

func TestMipChainCLIHumanOutput(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "normal.png")
	outDir := filepath.Join(dir, "mips")

	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{R: 128, G: 128, B: 255, A: 255})
		}
	}
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"mipchain",
		"-out-dir", outDir,
		"-colorspace", "normal",
		"-min-size", "4",
		"-max-levels", "3",
		inPath,
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit %d, want 0; stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "wrote 3 mip levels") || !strings.Contains(out, "mip_00.png") {
		t.Errorf("unexpected human output:\n%s", out)
	}
}

func TestMipChainCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"mipchain"},
		{"mipchain", "in.png"},
		{"mipchain", "-out-dir", "out", "-filter", "bogus", "in.png"},
		{"mipchain", "-out-dir", "out", "-colorspace", "bogus", "in.png"},
		{"mipchain", "-out-dir", "out", "-min-size", "0", "in.png"},
		{"mipchain", "-out-dir", "out", "-max-levels", "-1", "in.png"},
		{"mipchain", "-out-dir", "out", "-alpha-cutoff", "2.0", "in.png"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, strings.NewReader(""), &stdout, &stderr)
		if code != ExitUsage {
			t.Errorf("args %v: exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}

	// Verify -json failure envelope on usage error.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"mipchain", "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("exit %d, want %d", code, ExitUsage)
	}
	var doc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("invalid json on error: %v\n%s", err, stdout.String())
	}
	if doc.OK || doc.Command != "mipchain" || doc.Error == "" {
		t.Errorf("unexpected failure envelope: %+v", doc)
	}
}
