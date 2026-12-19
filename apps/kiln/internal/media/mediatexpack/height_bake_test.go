package mediatexpack

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func TestHeightBakeFlat(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
		}
	}

	normal, ao, curv, report, err := BakeHeightMaps(src, DefaultHeightBakeOptions())
	if err != nil {
		t.Fatalf("BakeHeightMaps flat: %v", err)
	}
	if report.Width != 16 || report.Height != 16 {
		t.Fatalf("unexpected dimensions %dx%d", report.Width, report.Height)
	}
	for y := range 16 {
		for x := range 16 {
			nc := normal.NRGBAAt(x, y)
			if nc.R != 128 || nc.G != 128 || nc.B != 255 || nc.A != 255 {
				t.Fatalf("flat normal at (%d,%d) = %v, want (128,128,255,255)", x, y, nc)
			}
			ac := ao.NRGBAAt(x, y)
			if ac.R != 255 || ac.G != 255 || ac.B != 255 || ac.A != 255 {
				t.Fatalf("flat ao at (%d,%d) = %v, want (255,255,255,255)", x, y, ac)
			}
			cc := curv.NRGBAAt(x, y)
			if cc.R != 128 || cc.G != 128 || cc.B != 128 || cc.A != 255 {
				t.Fatalf("flat curvature at (%d,%d) = %v, want (128,128,128,255)", x, y, cc)
			}
		}
	}
	if report.MeanAO != 1.0 {
		t.Fatalf("flat MeanAO = %v, want 1.0", report.MeanAO)
	}
	if math.Abs(report.MeanCurvature-128.0/255.0) > 1e-5 {
		t.Fatalf("flat MeanCurvature = %v, want ~0.501961", report.MeanCurvature)
	}
}

func TestHeightBakeConeAndDirectX(t *testing.T) {
	const size = 33
	const cx, cy = 16, 16
	src := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			dx := float64(x - cx)
			dy := float64(y - cy)
			dist := math.Sqrt(dx*dx + dy*dy)
			h := math.Max(0, 1.0-dist/14.0)
			v := uint8(math.Round(h * 255.0))
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	optsGL := DefaultHeightBakeOptions()
	optsGL.Tile = false
	normGL, _, _, _, err := BakeHeightMaps(src, optsGL)
	if err != nil {
		t.Fatalf("BakeHeightMaps OpenGL: %v", err)
	}

	// Left slope rises along +X -> normal points left (-X, R < 128).
	leftN := normGL.NRGBAAt(cx-5, cy)
	if leftN.R >= 128 {
		t.Fatalf("left slope normal R=%d, want < 128", leftN.R)
	}
	// Right slope falls along +X -> normal points right (+X, R > 128).
	rightN := normGL.NRGBAAt(cx+5, cy)
	if rightN.R <= 128 {
		t.Fatalf("right slope normal R=%d, want > 128", rightN.R)
	}
	// Top slope rises downward (+Y_img) -> OpenGL +Y points up (G > 128).
	topN := normGL.NRGBAAt(cx, cy-5)
	if topN.G <= 128 {
		t.Fatalf("top slope OpenGL normal G=%d, want > 128", topN.G)
	}
	// Bottom slope falls downward -> OpenGL +Y points down (G < 128).
	botN := normGL.NRGBAAt(cx, cy+5)
	if botN.G >= 128 {
		t.Fatalf("bottom slope OpenGL normal G=%d, want < 128", botN.G)
	}

	optsDX := optsGL
	optsDX.DirectX = true
	normDX, _, _, repDX, err := BakeHeightMaps(src, optsDX)
	if err != nil {
		t.Fatalf("BakeHeightMaps DirectX: %v", err)
	}
	if !repDX.DirectX {
		t.Fatalf("expected report.DirectX=true")
	}

	// DirectX preserves R and B identically and flips G around 127.5 (R+R, G_gl+G_dx == 255 +/- 1).
	for y := range size {
		for x := range size {
			gl := normGL.NRGBAAt(x, y)
			dx := normDX.NRGBAAt(x, y)
			if gl.R != dx.R || gl.B != dx.B {
				t.Fatalf("DirectX altered R/B at (%d,%d): gl=%v dx=%v", x, y, gl, dx)
			}
			sumG := int(gl.G) + int(dx.G)
			if sumG < 254 || sumG > 256 {
				t.Fatalf("DirectX did not flip G cleanly at (%d,%d): gl.G=%d dx.G=%d (sum=%d)", x, y, gl.G, dx.G, sumG)
			}
		}
	}
	if normDX.NRGBAAt(cx, cy-5).G >= 128 {
		t.Fatalf("top slope DirectX normal G=%d, want < 128", normDX.NRGBAAt(cx, cy-5).G)
	}
}

func TestHeightBakePitVsPeakAOAndCurvature(t *testing.T) {
	const size = 32
	src := image.NewNRGBA(image.Rect(0, 0, size, size))
	peakX, peakY := 8, 16
	pitX, pitY := 24, 16

	for y := range size {
		for x := range size {
			h := 0.5
			dPeak := math.Hypot(float64(x-peakX), float64(y-peakY))
			if dPeak < 6.0 {
				h += 0.45 * (1.0 - dPeak/6.0)
			}
			dPit := math.Hypot(float64(x-pitX), float64(y-pitY))
			if dPit < 6.0 {
				h -= 0.45 * (1.0 - dPit/6.0)
			}
			v := uint8(math.Round(Clamp01(h) * 255.0))
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	_, ao, curv, _, err := BakeHeightMaps(src, DefaultHeightBakeOptions())
	if err != nil {
		t.Fatalf("BakeHeightMaps pit/peak: %v", err)
	}

	peakAO := ao.NRGBAAt(peakX, peakY).R
	pitAO := ao.NRGBAAt(pitX, pitY).R
	if pitAO >= peakAO {
		t.Fatalf("expected pit AO (%d) < peak AO (%d)", pitAO, peakAO)
	}
	if pitAO >= 180 {
		t.Fatalf("expected noticeable occlusion in pit, got AO=%d", pitAO)
	}
	if peakAO != 255 {
		t.Fatalf("expected unoccluded peak AO=255, got %d", peakAO)
	}

	peakCurv := curv.NRGBAAt(peakX, peakY).R
	pitCurv := curv.NRGBAAt(pitX, pitY).R
	if peakCurv <= 128 {
		t.Fatalf("expected convex peak curvature > 128, got %d", peakCurv)
	}
	if pitCurv >= 128 {
		t.Fatalf("expected concave pit curvature < 128, got %d", pitCurv)
	}
}

func TestHeightBakeTileSeamlessContinuity(t *testing.T) {
	const size = 24
	const shift = 12
	makeWave := func(offsetX, offsetY int) *image.NRGBA {
		img := image.NewNRGBA(image.Rect(0, 0, size, size))
		for y := range size {
			for x := range size {
				ux := float64((x+offsetX)%size) / float64(size)
				uy := float64((y+offsetY)%size) / float64(size)
				h := 0.5 + 0.25*math.Sin(2*math.Pi*ux) + 0.25*math.Cos(2*math.Pi*uy)
				v := uint8(math.Round(Clamp01(h) * 255.0))
				img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
			}
		}
		return img
	}

	orig := makeWave(0, 0)
	shifted := makeWave(shift, shift)

	optsTile := DefaultHeightBakeOptions()
	optsTile.Tile = true
	n1, ao1, c1, _, err := BakeHeightMaps(orig, optsTile)
	if err != nil {
		t.Fatalf("BakeHeightMaps orig: %v", err)
	}
	n2, ao2, c2, _, err := BakeHeightMaps(shifted, optsTile)
	if err != nil {
		t.Fatalf("BakeHeightMaps shifted: %v", err)
	}

	for y := range size {
		for x := range size {
			sx := (x + shift) % size
			sy := (y + shift) % size
			if n1.NRGBAAt(sx, sy) != n2.NRGBAAt(x, y) {
				t.Fatalf("tiled normal discontinuity at (%d,%d): orig=%v shifted=%v", x, y, n1.NRGBAAt(sx, sy), n2.NRGBAAt(x, y))
			}
			if ao1.NRGBAAt(sx, sy) != ao2.NRGBAAt(x, y) {
				t.Fatalf("tiled AO discontinuity at (%d,%d): orig=%v shifted=%v", x, y, ao1.NRGBAAt(sx, sy), ao2.NRGBAAt(x, y))
			}
			if c1.NRGBAAt(sx, sy) != c2.NRGBAAt(x, y) {
				t.Fatalf("tiled curvature discontinuity at (%d,%d): orig=%v shifted=%v", x, y, c1.NRGBAAt(sx, sy), c2.NRGBAAt(x, y))
			}
		}
	}

	// Non-tiled mode clamps borders, so border pixels diverge from the tiled result.
	optsClamp := DefaultHeightBakeOptions()
	optsClamp.Tile = false
	nClamp, _, _, _, err := BakeHeightMaps(orig, optsClamp)
	if err != nil {
		t.Fatalf("BakeHeightMaps clamp: %v", err)
	}
	if bytes.Equal(n1.Pix, nClamp.Pix) {
		t.Fatalf("expected non-tiled clamp mode to differ at borders from tiled mode")
	}
}

func TestHeightBakeFileRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	src := image.NewNRGBA(image.Rect(0, 0, 20, 16))
	for y := range 16 {
		for x := range 20 {
			h := 0.5 + 0.4*math.Sin(float64(x)*0.4)*math.Cos(float64(y)*0.5)
			v := uint8(math.Round(Clamp01(h) * 255.0))
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	pngPath := filepath.Join(dir, "height.png")
	if err := mediaexr.WritePNG(pngPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}
	jpgPath := filepath.Join(dir, "height.jpg")
	jf, err := os.Create(jpgPath)
	if err != nil {
		t.Fatalf("create jpg: %v", err)
	}
	if err := jpeg.Encode(jf, src, &jpeg.Options{Quality: 95}); err != nil {
		jf.Close()
		t.Fatalf("jpeg.Encode: %v", err)
	}
	if err := jf.Close(); err != nil {
		t.Fatalf("close jpg: %v", err)
	}

	outPNG1 := filepath.Join(dir, "out_png_1")
	outPNG2 := filepath.Join(dir, "out_png_2")
	opts := DefaultHeightBakeOptions()

	rep1, err := BakeHeightMapsFile(pngPath, outPNG1, opts)
	if err != nil {
		t.Fatalf("BakeHeightMapsFile PNG #1: %v", err)
	}
	rep2, err := BakeHeightMapsFile(pngPath, outPNG2, opts)
	if err != nil {
		t.Fatalf("BakeHeightMapsFile PNG #2: %v", err)
	}

	if rep1.Width != 20 || rep1.Height != 16 || rep1.Input != pngPath || rep1.OutDir != outPNG1 {
		t.Fatalf("unexpected report: %+v", rep1)
	}
	if rep1.MeanAO != rep2.MeanAO || rep1.MeanCurvature != rep2.MeanCurvature {
		t.Fatalf("non-deterministic stats: %+v vs %+v", rep1, rep2)
	}

	for _, name := range []string{"normal.png", "ao.png", "curvature.png"} {
		b1, err := os.ReadFile(filepath.Join(outPNG1, name))
		if err != nil {
			t.Fatalf("read %s #1: %v", name, err)
		}
		b2, err := os.ReadFile(filepath.Join(outPNG2, name))
		if err != nil {
			t.Fatalf("read %s #2: %v", name, err)
		}
		if !bytes.Equal(b1, b2) {
			t.Fatalf("non-deterministic output bytes for %s", name)
		}
	}

	// Verify heightbake.json manifest.
	rawManifest, err := os.ReadFile(filepath.Join(outPNG1, "heightbake.json"))
	if err != nil {
		t.Fatalf("read heightbake.json: %v", err)
	}
	var manifest HeightBakeReport
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatalf("unmarshal heightbake.json: %v", err)
	}
	if manifest.NormalPath != rep1.NormalPath || manifest.AOPath != rep1.AOPath || manifest.CurvaturePath != rep1.CurvaturePath {
		t.Fatalf("manifest paths mismatch: %+v vs %+v", manifest, rep1)
	}

	// JPEG round-trip.
	outJPG := filepath.Join(dir, "out_jpg")
	repJPG, err := BakeHeightMapsFile(jpgPath, outJPG, opts)
	if err != nil {
		t.Fatalf("BakeHeightMapsFile JPEG: %v", err)
	}
	if repJPG.Width != 20 || repJPG.Height != 16 {
		t.Fatalf("unexpected JPEG dimensions: %+v", repJPG)
	}
	for _, path := range []string{repJPG.NormalPath, repJPG.AOPath, repJPG.CurvaturePath} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("missing JPEG bake output %s: %v", path, err)
		}
	}
}

func TestHeightBakeValidationErrors(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))

	if _, _, _, _, err := BakeHeightMaps(nil, DefaultHeightBakeOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}

	badOpts := []HeightBakeOptions{
		{Strength: 0.05, StrengthSet: true},
		{Strength: 64.0, StrengthSet: true},
		{Strength: math.NaN(), StrengthSet: true},
		{AORadius: 0, AORadiusSet: true},
		{AORadius: 33, AORadiusSet: true},
		{AOStrength: -0.1, AOStrengthSet: true},
		{AOStrength: 5.0, AOStrengthSet: true},
		{CurvatureStrength: 0.05, CurvatureStrengthSet: true},
		{CurvatureStrength: 20.0, CurvatureStrengthSet: true},
	}
	for i, opts := range badOpts {
		if _, _, _, _, err := BakeHeightMaps(src, opts); err == nil {
			t.Fatalf("case %d (%+v): expected validation error", i, opts)
		}
	}

	if _, err := BakeHeightMapsFile("", t.TempDir(), DefaultHeightBakeOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := BakeHeightMapsFile("missing.png", "", DefaultHeightBakeOptions()); err == nil {
		t.Fatalf("expected error for empty output dir")
	}
}
