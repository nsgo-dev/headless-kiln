package mediatexspecaa

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func TestTexMipFiltersBoundsAndFileIO(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 8))
	for y := range 8 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 16),
				G: uint8(y * 32),
				B: 128,
				A: 255,
			})
		}
	}

	for _, filter := range []string{"box", "bilinear", "lanczos"} {
		t.Run(filter, func(t *testing.T) {
			opts := mediacore.DefaultTexMipOptions()
			opts.Filter = filter
			opts.MaxLevels = 3
			mips, rep, err := mediacore.TexMip(src, opts)
			if err != nil {
				t.Fatalf("TexMip filter=%s failed: %v", filter, err)
			}
			if len(mips) != 3 || rep.LevelCount != 3 || rep.Filter != filter {
				t.Fatalf("unexpected filter=%s result: len=%d rep=%+v", filter, len(mips), rep)
			}
		})
	}

	// Test MinSize stops early
	optsMin := mediacore.DefaultTexMipOptions()
	optsMin.MinSize = 4
	mipsMin, _, err := mediacore.TexMip(src, optsMin)
	if err != nil {
		t.Fatalf("TexMip MinSize=4 failed: %v", err)
	}
	// 16x8 -> 8x4 -> 4x2 (both <= 4, stop!) => 3 levels
	if len(mipsMin) != 3 {
		t.Fatalf("MinSize=4 on 16x8 produced %d levels, want 3", len(mipsMin))
	}

	// Test TexMipFile with StripPath
	dir := t.TempDir()
	inPath := filepath.Join(dir, "albedo.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input PNG: %v", err)
	}
	outDir := filepath.Join(dir, "mips")
	stripPath := filepath.Join(dir, "strip", "preview.png")

	fOpts := mediacore.DefaultTexMipOptions()
	fOpts.Filter = "lanczos"
	fOpts.Prefix = "lvl_"
	fOpts.StripPath = stripPath
	rep, err := TexMipFile(inPath, outDir, fOpts)
	if err != nil {
		t.Fatalf("TexMipFile failed: %v", err)
	}
	if rep.LevelCount != 5 || rep.Strip != stripPath || rep.OutDir != outDir {
		t.Fatalf("unexpected TexMipFile report: %+v", rep)
	}
	for _, lvl := range rep.Levels {
		p := filepath.Join(outDir, lvl.Filename)
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("missing mip file %s: %v", p, err)
		}
	}

	// Verify strip dimensions: width = 16+8+4+2+1 = 31, height = 8.
	sf, err := os.Open(stripPath)
	if err != nil {
		t.Fatalf("open strip PNG: %v", err)
	}
	defer sf.Close()
	stripImg, _, err := image.Decode(sf)
	if err != nil {
		t.Fatalf("decode strip PNG: %v", err)
	}
	if stripImg.Bounds().Dx() != 31 || stripImg.Bounds().Dy() != 8 {
		t.Fatalf("strip bounds %dx%d, want 31x8", stripImg.Bounds().Dx(), stripImg.Bounds().Dy())
	}
}
