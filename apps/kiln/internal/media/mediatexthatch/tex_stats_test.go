package mediatexthatch

import (
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func TestTexStatsSolidOpaque64x64(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	col := color.NRGBA{R: 120, G: 180, B: 60, A: 255}
	for y := range 64 {
		for x := range 64 {
			img.SetNRGBA(x, y, col)
		}
	}

	path := filepath.Join(t.TempDir(), "solid.png")
	if err := mediaexr.WritePNG(path, img); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	opts := DefaultTexStatsOptions()
	opts.MaxSize = 64
	opts.RequirePOT = true
	opts.RequireSquare = true
	opts.RequireMultipleOf4 = true
	opts.RequireOpaque = true
	opts.MaxSeamError = 0.01

	rep, err := InspectTexStatsFile(path, opts)
	if err != nil {
		t.Fatalf("InspectTexStatsFile: %v", err)
	}
	if rep.Input != path {
		t.Errorf("Input = %q, want %q", rep.Input, path)
	}
	if rep.FileBytes <= 0 {
		t.Errorf("FileBytes = %d, want > 0", rep.FileBytes)
	}
	if rep.Width != 64 || rep.Height != 64 {
		t.Errorf("dimensions = %dx%d, want 64x64", rep.Width, rep.Height)
	}
	if rep.AspectRatio != 1.0 {
		t.Errorf("AspectRatio = %v, want 1.0", rep.AspectRatio)
	}
	if !rep.IsPowerOfTwo || !rep.IsSquare || !rep.IsMultipleOf4 {
		t.Errorf("alignment flags = POT:%v Square:%v Mul4:%v, want all true", rep.IsPowerOfTwo, rep.IsSquare, rep.IsMultipleOf4)
	}
	if rep.HasTransparency || rep.AlphaKind != "opaque" {
		t.Errorf("alpha = hasTrans:%v kind:%q, want false/opaque", rep.HasTransparency, rep.AlphaKind)
	}
	if rep.OpaqueFraction != 1.0 || rep.TransparentFraction != 0.0 {
		t.Errorf("fractions = opaque:%v trans:%v, want 1/0", rep.OpaqueFraction, rep.TransparentFraction)
	}
	if rep.UniqueColors != 1 {
		t.Errorf("UniqueColors = %d, want 1", rep.UniqueColors)
	}
	if rep.IsGrayscale {
		t.Errorf("IsGrayscale = true, want false")
	}
	wantRGBA := [4]uint8{120, 180, 60, 255}
	if rep.MinRGBA != wantRGBA || rep.MaxRGBA != wantRGBA {
		t.Errorf("MinRGBA=%v MaxRGBA=%v, want %v", rep.MinRGBA, rep.MaxRGBA, wantRGBA)
	}
	if rep.SeamError != 0 {
		t.Errorf("SeamError = %v, want 0", rep.SeamError)
	}
	if rep.VRAM.BC7Bytes <= 0 || rep.VRAM.RGBA8Bytes <= rep.VRAM.BC7Bytes || rep.VRAM.BC7Bytes <= rep.VRAM.BC1Bytes || rep.VRAM.ASTC6x6Bytes <= 0 {
		t.Errorf("unexpected VRAM estimates: %+v", rep.VRAM)
	}
	if !rep.Pass || len(rep.Violations) != 0 {
		t.Errorf("Pass=%v Violations=%v, want true/empty", rep.Pass, rep.Violations)
	}
}

func TestTexStatsGradient50x30AndBudgetGates(t *testing.T) {
	w, h := 50, 30
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8(x * 255 / (w - 1))
			g := uint8(y * 255 / (h - 1))
			b := uint8(128)
			a := uint8(64 + (x+y)*180/(w+h-2))
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}

	opts := TexStatsOptions{
		MaxSize:            32,
		RequirePOT:         true,
		RequireSquare:      true,
		RequireMultipleOf4: true,
		RequireOpaque:      true,
		MaxSeamError:       0.05,
	}

	rep, err := InspectTexStats(img, opts)
	if err != nil {
		t.Fatalf("InspectTexStats: %v", err)
	}
	if rep.IsPowerOfTwo {
		t.Errorf("IsPowerOfTwo = true, want false")
	}
	if rep.IsSquare {
		t.Errorf("IsSquare = true, want false")
	}
	if rep.IsMultipleOf4 {
		t.Errorf("IsMultipleOf4 = true, want false")
	}
	if !rep.HasTransparency || rep.AlphaKind != "gradient" {
		t.Errorf("alpha = hasTrans:%v kind:%q, want true/gradient", rep.HasTransparency, rep.AlphaKind)
	}
	if rep.SeamError <= 0.05 {
		t.Errorf("SeamError = %v, want > 0.05", rep.SeamError)
	}
	if rep.Pass {
		t.Fatalf("Pass = true, want false")
	}
	if len(rep.Violations) != 6 {
		t.Fatalf("len(Violations) = %d (%v), want 6", len(rep.Violations), rep.Violations)
	}
	joined := strings.Join(rep.Violations, "\n")
	for _, want := range []string{"max-size", "power-of-two", "square", "multiple of 4", "transparency", "seam error"} {
		if !strings.Contains(joined, want) {
			t.Errorf("violations %q missing expected keyword %q", joined, want)
		}
	}
}

func TestTexStatsCutoutAndGrayscale(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			v := uint8((x + y) * 8)
			a := uint8(0)
			if x >= 4 && x < 12 && y >= 4 && y < 12 {
				a = 255
			}
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: a})
		}
	}

	rep, err := InspectTexStats(img, DefaultTexStatsOptions())
	if err != nil {
		t.Fatalf("InspectTexStats: %v", err)
	}
	if rep.AlphaKind != "cutout" || !rep.HasTransparency {
		t.Errorf("alpha = kind:%q hasTrans:%v, want cutout/true", rep.AlphaKind, rep.HasTransparency)
	}
	if math.Abs(rep.OpaqueFraction-0.25) > 1e-9 || math.Abs(rep.TransparentFraction-0.75) > 1e-9 {
		t.Errorf("fractions = opaque:%v trans:%v, want 0.25/0.75", rep.OpaqueFraction, rep.TransparentFraction)
	}
	if !rep.IsGrayscale {
		t.Errorf("IsGrayscale = false, want true")
	}
	if !rep.Pass {
		t.Errorf("Pass = false, want true")
	}
}

func TestTexStatsDeterminismAndJPEG(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 16))
	for y := range 16 {
		for x := range 32 {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 7), G: uint8(y * 15), B: 90, A: 255})
		}
	}

	opts := TexStatsOptions{RequirePOT: true, RequireMultipleOf4: true}
	r1, err := InspectTexStats(img, opts)
	if err != nil {
		t.Fatalf("first InspectTexStats: %v", err)
	}
	r2, err := InspectTexStats(img, opts)
	if err != nil {
		t.Fatalf("second InspectTexStats: %v", err)
	}
	if !reflect.DeepEqual(r1, r2) {
		t.Errorf("non-deterministic reports:\n%+v\nvs\n%+v", r1, r2)
	}

	jpgPath := filepath.Join(t.TempDir(), "sample.jpg")
	f, err := os.Create(jpgPath)
	if err != nil {
		t.Fatalf("create jpg: %v", err)
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 90}); err != nil {
		_ = f.Close()
		t.Fatalf("jpeg.Encode: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close jpg: %v", err)
	}

	rep, err := InspectTexStatsFile(jpgPath, opts)
	if err != nil {
		t.Fatalf("InspectTexStatsFile(jpg): %v", err)
	}
	if rep.Width != 32 || rep.Height != 16 || rep.AlphaKind != "opaque" || !rep.Pass {
		t.Errorf("unexpected JPEG report: %+v", rep)
	}
}

func TestTexStatsInvalidInputsAndOptions(t *testing.T) {
	validImg := image.NewNRGBA(image.Rect(0, 0, 8, 8))

	if _, err := InspectTexStats(nil, DefaultTexStatsOptions()); err == nil {
		t.Error("expected error for nil image")
	}
	if _, err := InspectTexStats(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexStatsOptions()); err == nil {
		t.Error("expected error for empty image")
	}
	if _, err := InspectTexStats(validImg, TexStatsOptions{MaxSize: -1}); err == nil {
		t.Error("expected error for negative MaxSize")
	}
	for _, bad := range []float64{-0.1, 1.1, math.NaN(), math.Inf(1)} {
		if _, err := InspectTexStats(validImg, TexStatsOptions{MaxSeamError: bad}); err == nil {
			t.Errorf("expected error for MaxSeamError=%v", bad)
		}
	}
	if _, err := InspectTexStatsFile("", DefaultTexStatsOptions()); err == nil {
		t.Error("expected error for empty path")
	}
	if _, err := InspectTexStatsFile(filepath.Join(t.TempDir(), "missing.png"), DefaultTexStatsOptions()); err == nil {
		t.Error("expected error for missing file")
	}
}
