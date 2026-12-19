package mediatexdelight

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var (
	tcbmColPX = color.NRGBA{R: 255, G: 0, B: 0, A: 255}     // +X red
	tcbmColNX = color.NRGBA{R: 0, G: 255, B: 0, A: 255}     // -X green
	tcbmColPY = color.NRGBA{R: 0, G: 0, B: 255, A: 255}     // +Y blue
	tcbmColNY = color.NRGBA{R: 139, G: 69, B: 19, A: 255}   // -Y brown
	tcbmColPZ = color.NRGBA{R: 255, G: 255, B: 255, A: 255} // +Z white
	tcbmColNZ = color.NRGBA{R: 255, G: 255, B: 0, A: 255}   // -Z yellow
)

// tcbmMakeDirectionalEquirect builds a synthetic 2:1 equirectangular sky where
// every pixel is colored by its dominant cardinal axis (+X red, -X green,
// +Y blue, -Y brown, +Z white, -Z yellow).
func tcbmMakeDirectionalEquirect(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		v := (float64(y) + 0.5) / float64(h)
		lat := (0.5 - v) * math.Pi
		sinLat := math.Sin(lat)
		cosLat := math.Cos(lat)
		for x := range w {
			u := (float64(x) + 0.5) / float64(w)
			lon := (u - 0.5) * 2.0 * math.Pi
			dx := cosLat * math.Sin(lon)
			dy := sinLat
			dz := cosLat * math.Cos(lon)
			img.SetNRGBA(x, y, tcbmCardinalColor(dx, dy, dz))
		}
	}
	return img
}

func tcbmCardinalColor(x, y, z float64) color.NRGBA {
	ax, ay, az := math.Abs(x), math.Abs(y), math.Abs(z)
	if ax >= ay && ax >= az {
		if x >= 0 {
			return tcbmColPX
		}
		return tcbmColNX
	}
	if ay >= ax && ay >= az {
		if y >= 0 {
			return tcbmColPY
		}
		return tcbmColNY
	}
	if z >= 0 {
		return tcbmColPZ
	}
	return tcbmColNZ
}

func tcbmAssertColorNear(t *testing.T, label string, got, want color.NRGBA, tol int) {
	t.Helper()
	diff := func(a, b uint8) int {
		d := int(a) - int(b)
		if d < 0 {
			return -d
		}
		return d
	}
	if diff(got.R, want.R) > tol || diff(got.G, want.G) > tol ||
		diff(got.B, want.B) > tol || diff(got.A, want.A) > tol {
		t.Fatalf("%s: got %+v, want %+v (tol=%d)", label, got, want, tol)
	}
}

func TestTexCubemapCardinalLayouts(t *testing.T) {
	eq := tcbmMakeDirectionalEquirect(128, 64)
	const faceSize = 32
	mid := faceSize / 2

	wantFaces := map[string]color.NRGBA{
		"px": tcbmColPX,
		"nx": tcbmColNX,
		"py": tcbmColPY,
		"ny": tcbmColNY,
		"pz": tcbmColPZ,
		"nz": tcbmColNZ,
	}

	// 1. hcross: 4*F x 3*F
	hcross, faces, rep, err := TexCubemapFromEquirect(eq, TexCubemapOptions{
		Layout:   TexCubemapLayoutHCross,
		FaceSize: faceSize,
		Filter:   TexCubemapFilterBilinear,
	})
	if err != nil {
		t.Fatalf("hcross: %v", err)
	}
	if hcross.Bounds().Dx() != 4*faceSize || hcross.Bounds().Dy() != 3*faceSize {
		t.Fatalf("hcross bounds: got %v, want %dx%d", hcross.Bounds(), 4*faceSize, 3*faceSize)
	}
	if rep.Layout != TexCubemapLayoutHCross || rep.FaceSize != faceSize ||
		rep.OutWidth != 4*faceSize || rep.OutHeight != 3*faceSize {
		t.Fatalf("unexpected hcross report: %+v", rep)
	}
	for name, want := range wantFaces {
		tcbmAssertColorNear(t, "face "+name, faces[name].NRGBAAt(mid, mid), want, 2)
	}
	tcbmAssertColorNear(t, "hcross py", hcross.NRGBAAt(1*faceSize+mid, 0*faceSize+mid), tcbmColPY, 2)
	tcbmAssertColorNear(t, "hcross nx", hcross.NRGBAAt(0*faceSize+mid, 1*faceSize+mid), tcbmColNX, 2)
	tcbmAssertColorNear(t, "hcross pz", hcross.NRGBAAt(1*faceSize+mid, 1*faceSize+mid), tcbmColPZ, 2)
	tcbmAssertColorNear(t, "hcross px", hcross.NRGBAAt(2*faceSize+mid, 1*faceSize+mid), tcbmColPX, 2)
	tcbmAssertColorNear(t, "hcross nz", hcross.NRGBAAt(3*faceSize+mid, 1*faceSize+mid), tcbmColNZ, 2)
	tcbmAssertColorNear(t, "hcross ny", hcross.NRGBAAt(1*faceSize+mid, 2*faceSize+mid), tcbmColNY, 2)
	// Empty corner tile is transparent black.
	tcbmAssertColorNear(t, "hcross empty", hcross.NRGBAAt(mid, mid), color.NRGBA{}, 0)

	// 2. vcross: 3*F x 4*F
	vcross, _, vrep, err := TexCubemapFromEquirect(eq, TexCubemapOptions{
		Layout:   TexCubemapLayoutVCross,
		FaceSize: faceSize,
	})
	if err != nil {
		t.Fatalf("vcross: %v", err)
	}
	if vcross.Bounds().Dx() != 3*faceSize || vcross.Bounds().Dy() != 4*faceSize {
		t.Fatalf("vcross bounds: got %v, want %dx%d", vcross.Bounds(), 3*faceSize, 4*faceSize)
	}
	if vrep.OutWidth != 3*faceSize || vrep.OutHeight != 4*faceSize {
		t.Fatalf("unexpected vcross report: %+v", vrep)
	}
	tcbmAssertColorNear(t, "vcross py", vcross.NRGBAAt(1*faceSize+mid, 0*faceSize+mid), tcbmColPY, 2)
	tcbmAssertColorNear(t, "vcross nx", vcross.NRGBAAt(0*faceSize+mid, 1*faceSize+mid), tcbmColNX, 2)
	tcbmAssertColorNear(t, "vcross pz", vcross.NRGBAAt(1*faceSize+mid, 1*faceSize+mid), tcbmColPZ, 2)
	tcbmAssertColorNear(t, "vcross px", vcross.NRGBAAt(2*faceSize+mid, 1*faceSize+mid), tcbmColPX, 2)
	tcbmAssertColorNear(t, "vcross ny", vcross.NRGBAAt(1*faceSize+mid, 2*faceSize+mid), tcbmColNY, 2)
	tcbmAssertColorNear(t, "vcross nz", vcross.NRGBAAt(1*faceSize+mid, 3*faceSize+mid), tcbmColNZ, 2)

	// 3. strip: 6*F x F (px, nx, py, ny, pz, nz)
	strip, _, srep, err := TexCubemapFromEquirect(eq, TexCubemapOptions{
		Layout:   TexCubemapLayoutStrip,
		FaceSize: faceSize,
	})
	if err != nil {
		t.Fatalf("strip: %v", err)
	}
	if strip.Bounds().Dx() != 6*faceSize || strip.Bounds().Dy() != faceSize {
		t.Fatalf("strip bounds: got %v, want %dx%d", strip.Bounds(), 6*faceSize, faceSize)
	}
	if srep.OutWidth != 6*faceSize || srep.OutHeight != faceSize {
		t.Fatalf("unexpected strip report: %+v", srep)
	}
	for i, name := range tcbmFaceOrder {
		tcbmAssertColorNear(t, "strip "+name, strip.NRGBAAt(i*faceSize+mid, mid), wantFaces[name], 2)
	}

	// 4. faces layout
	comp, faceMap, frep, err := TexCubemapFromEquirect(eq, TexCubemapOptions{
		Layout:   TexCubemapLayoutFaces,
		FaceSize: faceSize,
		Prefix:   "env",
	})
	if err != nil {
		t.Fatalf("faces: %v", err)
	}
	if comp != nil {
		t.Fatalf("expected nil composite for faces layout")
	}
	if len(frep.Faces) != 6 || frep.Faces[0] != "env_px.png" || frep.Faces[5] != "env_nz.png" {
		t.Fatalf("unexpected faces filenames: %+v", frep.Faces)
	}
	for name, want := range wantFaces {
		tcbmAssertColorNear(t, "faces "+name, faceMap[name].NRGBAAt(mid, mid), want, 2)
	}
}

func TestTexCubemapRoundTrip(t *testing.T) {
	eq := tcbmMakeDirectionalEquirect(128, 64)

	for _, layout := range []string{TexCubemapLayoutStrip, TexCubemapLayoutHCross, TexCubemapLayoutVCross} {
		t.Run(layout, func(t *testing.T) {
			cube, _, _, err := TexCubemapFromEquirect(eq, TexCubemapOptions{
				Layout:   layout,
				FaceSize: 32,
				Filter:   TexCubemapFilterBilinear,
			})
			if err != nil {
				t.Fatalf("forward %s: %v", layout, err)
			}

			back, rep, err := TexCubemapToEquirect(cube, TexCubemapOptions{
				FaceSize: 32,
				Filter:   TexCubemapFilterBilinear,
			})
			if err != nil {
				t.Fatalf("reverse %s: %v", layout, err)
			}
			if back.Bounds().Dx() != 64 || back.Bounds().Dy() != 32 {
				t.Fatalf("round-trip bounds: got %v, want 64x32", back.Bounds())
			}
			if rep.Layout != TexCubemapLayoutEquirect || rep.OutWidth != 64 || rep.OutHeight != 32 {
				t.Fatalf("unexpected round-trip report: %+v", rep)
			}

			// Check poles and all 4 horizon cardinals in the 64x32 equirect output.
			tcbmAssertColorNear(t, "north pole +Y", back.NRGBAAt(32, 1), tcbmColPY, 2)
			tcbmAssertColorNear(t, "south pole -Y", back.NRGBAAt(32, 30), tcbmColNY, 2)
			tcbmAssertColorNear(t, "front +Z", back.NRGBAAt(32, 16), tcbmColPZ, 2)
			tcbmAssertColorNear(t, "right +X", back.NRGBAAt(48, 16), tcbmColPX, 2)
			tcbmAssertColorNear(t, "left -X", back.NRGBAAt(16, 16), tcbmColNX, 2)
			tcbmAssertColorNear(t, "back -Z", back.NRGBAAt(0, 16), tcbmColNZ, 2)
		})
	}
}

func TestTexCubemapYawRotation(t *testing.T) {
	eq := tcbmMakeDirectionalEquirect(128, 64)
	const faceSize = 32
	mid := faceSize / 2

	_, faces, rep, err := TexCubemapFromEquirect(eq, TexCubemapOptions{
		Layout:    TexCubemapLayoutStrip,
		FaceSize:  faceSize,
		RotateYaw: 90,
	})
	if err != nil {
		t.Fatalf("yaw=90: %v", err)
	}
	if rep.Yaw != 90 {
		t.Fatalf("expected yaw=90 in report, got %v", rep.Yaw)
	}

	// +90° yaw shifts horizon cardinals by 90° while keeping +Y and -Y poles fixed.
	tcbmAssertColorNear(t, "yaw90 pz -> +X red", faces["pz"].NRGBAAt(mid, mid), tcbmColPX, 2)
	tcbmAssertColorNear(t, "yaw90 px -> -Z yellow", faces["px"].NRGBAAt(mid, mid), tcbmColNZ, 2)
	tcbmAssertColorNear(t, "yaw90 nz -> -X green", faces["nz"].NRGBAAt(mid, mid), tcbmColNX, 2)
	tcbmAssertColorNear(t, "yaw90 nx -> +Z white", faces["nx"].NRGBAAt(mid, mid), tcbmColPZ, 2)
	tcbmAssertColorNear(t, "yaw90 py -> +Y blue", faces["py"].NRGBAAt(mid, mid), tcbmColPY, 2)
	tcbmAssertColorNear(t, "yaw90 ny -> -Y brown", faces["ny"].NRGBAAt(mid, mid), tcbmColNY, 2)
}

func TestTexCubemapDeterminismAndFileIO(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sky_eq.png")
	if err := mediaexr.WritePNG(inPath, tcbmMakeDirectionalEquirect(64, 32)); err != nil {
		t.Fatalf("write input: %v", err)
	}

	out1 := filepath.Join(dir, "hcross1.png")
	out2 := filepath.Join(dir, "hcross2.png")
	opts := TexCubemapOptions{
		Layout:   TexCubemapLayoutHCross,
		FaceSize: 0, // auto: 32/2 = 16
		Filter:   TexCubemapFilterBilinear,
	}
	rep1, err := TexCubemapFile(inPath, out1, opts)
	if err != nil {
		t.Fatalf("TexCubemapFile 1: %v", err)
	}
	rep2, err := TexCubemapFile(inPath, out2, opts)
	if err != nil {
		t.Fatalf("TexCubemapFile 2: %v", err)
	}
	if rep1.FaceSize != 16 || rep1.OutWidth != 64 || rep1.OutHeight != 48 || rep1.Output != out1 {
		t.Fatalf("unexpected report 1: %+v", rep1)
	}
	if rep2.FaceSize != 16 {
		t.Fatalf("unexpected report 2: %+v", rep2)
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("non-deterministic PNG output")
	}

	// Faces directory output.
	facesDir := filepath.Join(dir, "faces")
	frep, err := TexCubemapFile(inPath, facesDir, TexCubemapOptions{
		Layout:   TexCubemapLayoutFaces,
		FaceSize: 16,
		Filter:   TexCubemapFilterNearest,
		Prefix:   "noon",
	})
	if err != nil {
		t.Fatalf("TexCubemapFile faces: %v", err)
	}
	if frep.OutDir != facesDir || len(frep.Faces) != 6 {
		t.Fatalf("unexpected faces report: %+v", frep)
	}
	for _, fn := range frep.Faces {
		if _, err := os.Stat(filepath.Join(facesDir, fn)); err != nil {
			t.Fatalf("missing face file %s: %v", fn, err)
		}
	}

	// Reverse hcross -> equirect file output.
	eqOut := filepath.Join(dir, "back_eq.png")
	erep, err := TexCubemapFile(out1, eqOut, TexCubemapOptions{
		Layout: TexCubemapLayoutEquirect,
	})
	if err != nil {
		t.Fatalf("TexCubemapFile equirect: %v", err)
	}
	if erep.Layout != TexCubemapLayoutEquirect || erep.OutWidth != 32 || erep.OutHeight != 16 || erep.Output != eqOut {
		t.Fatalf("unexpected equirect report: %+v", erep)
	}
}

func TestTexCubemapErrors(t *testing.T) {
	eq := tcbmMakeDirectionalEquirect(64, 32)

	if _, _, _, err := TexCubemapFromEquirect(nil, DefaultTexCubemapOptions()); err == nil {
		t.Fatalf("expected error for nil input")
	}
	if _, _, err := TexCubemapToEquirect(nil, DefaultTexCubemapOptions()); err == nil {
		t.Fatalf("expected error for nil cubemap input")
	}
	if _, _, _, err := TexCubemapFromEquirect(eq, TexCubemapOptions{Layout: "bogus"}); err == nil {
		t.Fatalf("expected error for invalid layout")
	}
	if _, _, _, err := TexCubemapFromEquirect(eq, TexCubemapOptions{Layout: TexCubemapLayoutEquirect}); err == nil {
		t.Fatalf("expected error for equirect layout in TexCubemapFromEquirect")
	}
	if _, _, _, err := TexCubemapFromEquirect(eq, TexCubemapOptions{Filter: "cubic"}); err == nil {
		t.Fatalf("expected error for invalid filter")
	}
	if _, _, _, err := TexCubemapFromEquirect(eq, TexCubemapOptions{FaceSize: 8}); err == nil {
		t.Fatalf("expected error for face-size < 16")
	}
	if _, _, _, err := TexCubemapFromEquirect(eq, TexCubemapOptions{FaceSize: 4096}); err == nil {
		t.Fatalf("expected error for face-size > 2048")
	}
	if _, _, _, err := TexCubemapFromEquirect(eq, TexCubemapOptions{RotateYaw: math.NaN()}); err == nil {
		t.Fatalf("expected error for NaN yaw")
	}
	if _, _, _, err := TexCubemapFromEquirect(eq, TexCubemapOptions{Layout: TexCubemapLayoutFaces, Prefix: "bad/name"}); err == nil {
		t.Fatalf("expected error for prefix with path separator")
	}
	// Bad aspect ratio for equirect reverse conversion.
	square := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	if _, _, err := TexCubemapToEquirect(square, DefaultTexCubemapOptions()); err == nil {
		t.Fatalf("expected error for non-cubemap aspect ratio")
	}
	if _, err := TexCubemapFile("", "out.png", DefaultTexCubemapOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := TexCubemapFile("in.png", "", DefaultTexCubemapOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
