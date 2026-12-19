package mediatexpixelscale

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tnfxMakeSlopeMap(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			nx := 0.4
			ny := -0.3
			nz := math.Sqrt(1.0 - nx*nx - ny*ny)
			img.SetNRGBA(x, y, color.NRGBA{
				R: tnfxEncodeChannel(nx),
				G: tnfxEncodeChannel(ny),
				B: tnfxEncodeChannel(nz),
				A: 255,
			})
		}
	}
	return img
}

func TestTexNormalFixRenormalizeWeakZ(t *testing.T) {
	// Unnormalized / weak-Z normal map: length is far from 1.
	const w, h = 16, 16
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// nx ~ +0.3, ny ~ +0.2, nz ~ +0.2 -> len ~ 0.41
			src.SetNRGBA(x, y, color.NRGBA{R: 166, G: 153, B: 153, A: 200})
		}
	}

	opts := DefaultTexNormalFixOptions()
	out, rep, err := TexNormalFix(src, opts)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rep.Width != w || rep.Height != h {
		t.Fatalf("unexpected dimensions: %+v", rep)
	}
	if rep.NonUnitBefore != w*h {
		t.Fatalf("expected all %d pixels non-unit before, got %d", w*h, rep.NonUnitBefore)
	}
	if rep.AvgLenBefore >= 0.6 {
		t.Fatalf("expected AvgLenBefore < 0.6, got %f", rep.AvgLenBefore)
	}
	if math.Abs(rep.AvgLenAfter-1.0) > 0.02 {
		t.Fatalf("expected AvgLenAfter ~ 1.0, got %f", rep.AvgLenAfter)
	}
	px := out.NRGBAAt(8, 8)
	if px.A != 255 {
		t.Fatalf("expected opaque alpha 255, got %d", px.A)
	}
}

func TestTexNormalFixStrengthZeroAndSteepen(t *testing.T) {
	src := tnfxMakeSlopeMap(16, 16)

	// Strength = 0 flattens completely to neutral (128, 128, 255).
	opts0 := DefaultTexNormalFixOptions()
	opts0.Strength = 0
	flat, rep0, err := TexNormalFix(src, opts0)
	if err != nil {
		t.Fatalf("strength=0 error: %v", err)
	}
	for y := range 16 {
		for x := range 16 {
			px := flat.NRGBAAt(x, y)
			if px != (color.NRGBA{R: 128, G: 128, B: 255, A: 255}) {
				t.Fatalf("at (%d,%d): want (128,128,255,255), got %+v", x, y, px)
			}
		}
	}
	if math.Abs(rep0.AvgZAfter-1.0) > 1e-6 || math.Abs(rep0.AvgLenAfter-1.0) > 1e-6 {
		t.Fatalf("expected AvgZAfter=1 and AvgLenAfter=1 for strength=0, got %+v", rep0)
	}

	// Strength = 1 vs Strength = 2 steepens slopes so AvgZAfter decreases.
	_, rep1, err := TexNormalFix(src, DefaultTexNormalFixOptions())
	if err != nil {
		t.Fatalf("strength=1 error: %v", err)
	}
	opts2 := DefaultTexNormalFixOptions()
	opts2.Strength = 2.0
	_, rep2, err := TexNormalFix(src, opts2)
	if err != nil {
		t.Fatalf("strength=2 error: %v", err)
	}
	if !(rep2.AvgZAfter < rep1.AvgZAfter-0.1) {
		t.Fatalf("expected strength=2 AvgZAfter (%f) strictly less than strength=1 (%f)", rep2.AvgZAfter, rep1.AvgZAfter)
	}
	if math.Abs(rep2.AvgLenAfter-1.0) > 0.02 {
		t.Fatalf("expected unit length after steepening, got %f", rep2.AvgLenAfter)
	}
}

func TestTexNormalFixFlipAxes(t *testing.T) {
	src := tnfxMakeSlopeMap(8, 8)
	orig := src.NRGBAAt(4, 4)
	origX := tnfxDecodeChannel(orig.R)
	origY := tnfxDecodeChannel(orig.G)

	optsY := DefaultTexNormalFixOptions()
	optsY.FlipY = true
	outY, repY, err := TexNormalFix(src, optsY)
	if err != nil {
		t.Fatalf("flip-y error: %v", err)
	}
	if !repY.FlipY || repY.FlipX {
		t.Fatalf("unexpected flip report: %+v", repY)
	}
	pxY := outY.NRGBAAt(4, 4)
	if math.Abs(tnfxDecodeChannel(pxY.R)-origX) > 0.02 {
		t.Fatalf("flip-y should preserve X: got %d vs %d", pxY.R, orig.R)
	}
	if math.Abs(tnfxDecodeChannel(pxY.G)-(-origY)) > 0.02 {
		t.Fatalf("flip-y should negate Y: got %f, want %f", tnfxDecodeChannel(pxY.G), -origY)
	}

	optsX := DefaultTexNormalFixOptions()
	optsX.FlipX = true
	outX, repX, err := TexNormalFix(src, optsX)
	if err != nil {
		t.Fatalf("flip-x error: %v", err)
	}
	if !repX.FlipX || repX.FlipY {
		t.Fatalf("unexpected flip report: %+v", repX)
	}
	pxX := outX.NRGBAAt(4, 4)
	if math.Abs(tnfxDecodeChannel(pxX.R)-(-origX)) > 0.02 {
		t.Fatalf("flip-x should negate X: got %f, want %f", tnfxDecodeChannel(pxX.R), -origX)
	}
	if math.Abs(tnfxDecodeChannel(pxX.G)-origY) > 0.02 {
		t.Fatalf("flip-x should preserve Y: got %d vs %d", pxX.G, orig.G)
	}
}

func TestTexNormalFixReconstructZ(t *testing.T) {
	// BC5-style 2-channel normal map with zeroed Blue channel (B=0 -> rz=-1).
	const w, h = 8, 8
	nx, ny := 0.6, 0.0
	wantZ := math.Sqrt(1.0 - nx*nx - ny*ny) // 0.8

	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{
				R: tnfxEncodeChannel(nx),
				G: tnfxEncodeChannel(ny),
				B: 0,
				A: 255,
			})
		}
	}

	opts := DefaultTexNormalFixOptions()
	opts.ReconstructZ = true
	out, rep, err := TexNormalFix(src, opts)
	if err != nil {
		t.Fatalf("reconstruct-z error: %v", err)
	}
	if !rep.ReconstructZ {
		t.Fatalf("expected ReconstructZ=true in report")
	}
	if rep.NegativeZBefore != w*h {
		t.Fatalf("expected NegativeZBefore=%d for B=0 input, got %d", w*h, rep.NegativeZBefore)
	}
	px := out.NRGBAAt(4, 4)
	gotZ := tnfxDecodeChannel(px.B)
	if math.Abs(gotZ-wantZ) > 0.02 {
		t.Fatalf("reconstructed Z mismatch: got %f (B=%d), want %f", gotZ, px.B, wantZ)
	}
	if math.Abs(rep.AvgLenAfter-1.0) > 0.02 {
		t.Fatalf("expected unit length after Z reconstruction, got %f", rep.AvgLenAfter)
	}
}

func TestTexNormalFixUnpackDXT5nm(t *testing.T) {
	// DXT5nm stores nx in Alpha and ny in Green; R and B are ignored/garbage.
	const w, h = 8, 8
	nx, ny := -0.5, 0.5
	wantZ := math.Sqrt(1.0 - nx*nx - ny*ny) // sqrt(0.5) ~ 0.7071

	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{
				R: 255,
				G: tnfxEncodeChannel(ny),
				B: 0,
				A: tnfxEncodeChannel(nx),
			})
		}
	}

	opts := DefaultTexNormalFixOptions()
	opts.UnpackDXT5nm = true
	out, rep, err := TexNormalFix(src, opts)
	if err != nil {
		t.Fatalf("unpack-dxt5nm error: %v", err)
	}
	if !rep.UnpackDXT5nm {
		t.Fatalf("expected UnpackDXT5nm=true in report")
	}
	px := out.NRGBAAt(3, 3)
	if px.A != 255 {
		t.Fatalf("expected opaque output alpha 255, got %d", px.A)
	}
	if math.Abs(tnfxDecodeChannel(px.R)-nx) > 0.02 {
		t.Fatalf("unpacked X mismatch: got %f, want %f", tnfxDecodeChannel(px.R), nx)
	}
	if math.Abs(tnfxDecodeChannel(px.G)-ny) > 0.02 {
		t.Fatalf("unpacked Y mismatch: got %f, want %f", tnfxDecodeChannel(px.G), ny)
	}
	if math.Abs(tnfxDecodeChannel(px.B)-wantZ) > 0.02 {
		t.Fatalf("unpacked Z mismatch: got %f, want %f", tnfxDecodeChannel(px.B), wantZ)
	}
	if math.Abs(rep.AvgLenAfter-1.0) > 0.02 {
		t.Fatalf("expected unit length after DXT5nm unpack, got %f", rep.AvgLenAfter)
	}
}

func TestTexNormalFixClampZ(t *testing.T) {
	// Negative Z normal (pointing backward into surface).
	const w, h = 8, 8
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// nx=0, ny=0, nz=-0.8
			src.SetNRGBA(x, y, color.NRGBA{
				R: 128,
				G: 128,
				B: tnfxEncodeChannel(-0.8),
				A: 255,
			})
		}
	}

	opts := DefaultTexNormalFixOptions()
	opts.ClampZ = 0.25
	out, rep, err := TexNormalFix(src, opts)
	if err != nil {
		t.Fatalf("clamp-z error: %v", err)
	}
	if rep.NegativeZBefore != w*h {
		t.Fatalf("expected NegativeZBefore=%d, got %d", w*h, rep.NegativeZBefore)
	}
	px := out.NRGBAAt(4, 4)
	if px.B < 128 {
		t.Fatalf("expected positive Z after clamp-z, got B=%d", px.B)
	}
	if rep.AvgZAfter <= 0 {
		t.Fatalf("expected positive AvgZAfter, got %f", rep.AvgZAfter)
	}
}

func TestTexNormalFixDeterministicAndFileRoundTrip(t *testing.T) {
	src := tnfxMakeSlopeMap(16, 16)
	opts := DefaultTexNormalFixOptions()
	opts.Strength = 1.5
	opts.FlipY = true

	out1, rep1, err := TexNormalFix(src, opts)
	if err != nil {
		t.Fatalf("run 1 error: %v", err)
	}
	out2, rep2, err := TexNormalFix(src, opts)
	if err != nil {
		t.Fatalf("run 2 error: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) {
		t.Fatalf("expected deterministic pixel output")
	}
	if rep1 != rep2 {
		t.Fatalf("expected deterministic report: %+v vs %+v", rep1, rep2)
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}
	repFile, err := TexNormalFixFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexNormalFixFile error: %v", err)
	}
	if repFile.Input != inPath || repFile.Output != outPath || repFile.Width != 16 || repFile.Height != 16 {
		t.Fatalf("unexpected file report: %+v", repFile)
	}
}

func TestTexNormalFixErrors(t *testing.T) {
	if _, _, err := TexNormalFix(nil, DefaultTexNormalFixOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	empty := image.NewNRGBA(image.Rect(0, 0, 0, 0))
	if _, _, err := TexNormalFix(empty, DefaultTexNormalFixOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	src := tnfxMakeSlopeMap(4, 4)
	badOpts := []TexNormalFixOptions{
		{Strength: -0.1, ClampZ: 0.01, Renormalize: true},
		{Strength: math.NaN(), ClampZ: 0.01, Renormalize: true},
		{Strength: math.Inf(1), ClampZ: 0.01, Renormalize: true},
		{Strength: 1.0, ClampZ: -0.01, Renormalize: true},
		{Strength: 1.0, ClampZ: 1.1, Renormalize: true},
		{Strength: 1.0, ClampZ: math.NaN(), Renormalize: true},
	}
	for i, opts := range badOpts {
		if _, _, err := TexNormalFix(src, opts); err == nil {
			t.Fatalf("case %d (%+v): expected validation error", i, opts)
		}
	}

	dir := t.TempDir()
	if _, err := TexNormalFixFile("", filepath.Join(dir, "out.png"), DefaultTexNormalFixOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := TexNormalFixFile(filepath.Join(dir, "in.png"), "", DefaultTexNormalFixOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := TexNormalFixFile(filepath.Join(dir, "in.png"), filepath.Join(dir, "out.bmp"), DefaultTexNormalFixOptions()); err == nil {
		t.Fatalf("expected error for unsupported output ext")
	}
}
