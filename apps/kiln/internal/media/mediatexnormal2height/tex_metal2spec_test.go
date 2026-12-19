package mediatexnormal2height

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tm2sMakeSolid(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func tm2sAbsDiffU8(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func TestTexMetal2SpecDielectricAndMetal(t *testing.T) {
	// Pure dielectric (m=0) bright red baseColor with semi-transparent alpha.
	redBase := tm2sMakeSolid(8, 8, color.NRGBA{R: 255, G: 0, B: 0, A: 180})
	metalZero := tm2sMakeSolid(8, 8, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
	roughMid := tm2sMakeSolid(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255})

	opts := DefaultTexMetal2SpecOptions()
	out, rep, err := TexMetal2Spec(redBase, metalZero, roughMid, nil, opts)
	if err != nil {
		t.Fatalf("TexMetal2Spec dielectric: %v", err)
	}
	if rep.Width != 8 || rep.Height != 8 || rep.UsedORM || rep.PackGlossInAlpha {
		t.Fatalf("unexpected dielectric report: %+v", rep)
	}

	// Diffuse red: linear 1.0 * (1 - 0.04) = 0.96 -> sRGB ~ 0.9822 -> 250.
	expRedDiff := tm2sQuantizeU8(tm2sLinearToSRGB(0.96))
	dp := out.Diffuse.NRGBAAt(4, 4)
	if tm2sAbsDiffU8(dp.R, expRedDiff) > 1 || dp.G != 0 || dp.B != 0 || dp.A != 180 {
		t.Fatalf("dielectric diffuse got %+v, want R≈%d G=0 B=0 A=180", dp, expRedDiff)
	}

	// Specular neutral gray for linear 0.04 -> IEC sRGB ~ 56.
	expSpecGray := tm2sQuantizeU8(tm2sLinearToSRGB(0.04))
	sp := out.Specular.NRGBAAt(4, 4)
	if sp.R != expSpecGray || sp.G != expSpecGray || sp.B != expSpecGray || sp.A != 255 {
		t.Fatalf("dielectric specular got %+v, want neutral gray (%d,%d,%d,255)", sp, expSpecGray, expSpecGray, expSpecGray)
	}

	// Pure gold metal (m=1): diffuse is black (0,0,0), specular is exact gold baseColor.
	gold := color.NRGBA{R: 255, G: 215, B: 64, A: 255}
	goldBase := tm2sMakeSolid(8, 8, gold)
	metalOne := tm2sMakeSolid(8, 8, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	outGold, repGold, err := TexMetal2Spec(goldBase, metalOne, nil, nil, opts)
	if err != nil {
		t.Fatalf("TexMetal2Spec gold: %v", err)
	}
	gdp := outGold.Diffuse.NRGBAAt(2, 2)
	if gdp != (color.NRGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Fatalf("pure metal diffuse got %+v, want black (0,0,0,255)", gdp)
	}
	gsp := outGold.Specular.NRGBAAt(2, 2)
	if tm2sAbsDiffU8(gsp.R, gold.R) > 1 || tm2sAbsDiffU8(gsp.G, gold.G) > 1 || tm2sAbsDiffU8(gsp.B, gold.B) > 1 || gsp.A != 255 {
		t.Fatalf("pure metal specular got %+v, want gold %+v", gsp, gold)
	}
	if repGold.MeanSpecLuma <= rep.MeanSpecLuma {
		t.Fatalf("expected gold metal MeanSpecLuma (%v) > dielectric (%v)", repGold.MeanSpecLuma, rep.MeanSpecLuma)
	}
}

func TestTexMetal2SpecGlossinessAndPackAlpha(t *testing.T) {
	base := tm2sMakeSolid(8, 8, color.NRGBA{R: 200, G: 120, B: 80, A: 255})
	// roughness = 0.25 -> 64/255 ≈ 0.25098 -> glossiness ≈ 0.749 -> ~191.
	rough := tm2sMakeSolid(8, 8, color.NRGBA{R: 64, G: 64, B: 64, A: 255})

	opts := DefaultTexMetal2SpecOptions()
	opts.PackGlossInAlpha = true

	out, rep, err := TexMetal2Spec(base, nil, rough, nil, opts)
	if err != nil {
		t.Fatalf("TexMetal2Spec pack alpha: %v", err)
	}
	if !rep.PackGlossInAlpha {
		t.Fatalf("expected PackGlossInAlpha=true in report")
	}
	if math.Abs(rep.MeanGlossiness-0.75) > 0.01 {
		t.Fatalf("MeanGlossiness got %v, want ~0.75", rep.MeanGlossiness)
	}

	gp := out.Glossiness.NRGBAAt(3, 3)
	if tm2sAbsDiffU8(gp.R, 191) > 1 || gp.R != gp.G || gp.G != gp.B || gp.A != 255 {
		t.Fatalf("glossiness pixel got %+v, want opaque grayscale ~191", gp)
	}
	sp := out.Specular.NRGBAAt(3, 3)
	if sp.A != gp.R {
		t.Fatalf("specular.A got %d, want packed glossiness %d", sp.A, gp.R)
	}
}

func TestTexMetal2SpecORMInput(t *testing.T) {
	// Left half dielectric (m=0), right half pure metal (m=1), roughness=0.25 everywhere.
	// AO (R channel) varies wildly and must not affect metal/rough extraction.
	const w, h = 16, 8
	base := tm2sMakeSolid(w, h, color.NRGBA{R: 240, G: 190, B: 60, A: 255})
	orm := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			m := uint8(0)
			if x >= w/2 {
				m = 255
			}
			orm.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 17) % 256), // AO (ignored)
				G: 64,                    // Roughness ~ 0.25
				B: m,                     // Metallic
				A: 255,
			})
		}
	}

	opts := DefaultTexMetal2SpecOptions()
	out, rep, err := TexMetal2Spec(base, nil, nil, orm, opts)
	if err != nil {
		t.Fatalf("TexMetal2Spec ORM: %v", err)
	}
	if !rep.UsedORM {
		t.Fatalf("expected UsedORM=true")
	}
	if math.Abs(rep.MeanGlossiness-0.75) > 0.01 {
		t.Fatalf("ORM MeanGlossiness got %v, want ~0.75", rep.MeanGlossiness)
	}

	// Left pixel: dielectric -> non-black diffuse, neutral gray specular.
	leftDiff := out.Diffuse.NRGBAAt(2, 2)
	leftSpec := out.Specular.NRGBAAt(2, 2)
	if leftDiff.R < 200 || leftSpec.R != leftSpec.G || leftSpec.G != leftSpec.B {
		t.Fatalf("ORM dielectric pixel unexpected: diff=%+v spec=%+v", leftDiff, leftSpec)
	}

	// Right pixel: metal -> black diffuse, tinted gold specular.
	rightDiff := out.Diffuse.NRGBAAt(12, 2)
	rightSpec := out.Specular.NRGBAAt(12, 2)
	if rightDiff.R != 0 || rightDiff.G != 0 || rightDiff.B != 0 {
		t.Fatalf("ORM metal diffuse got %+v, want black", rightDiff)
	}
	if tm2sAbsDiffU8(rightSpec.R, 240) > 1 || tm2sAbsDiffU8(rightSpec.G, 190) > 1 || tm2sAbsDiffU8(rightSpec.B, 60) > 1 {
		t.Fatalf("ORM metal specular got %+v, want ~(240,190,60)", rightSpec)
	}
}

func TestTexMetal2SpecDeterminismAndFiles(t *testing.T) {
	base := image.NewNRGBA(image.Rect(0, 0, 12, 10))
	orm := image.NewNRGBA(image.Rect(0, 0, 6, 5)) // Intentionally half-res to exercise resampling.
	for y := range 10 {
		for x := range 12 {
			base.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 20),
				G: uint8(y * 25),
				B: uint8((x + y) * 10),
				A: 255,
			})
		}
	}
	for y := range 5 {
		for x := range 6 {
			orm.SetNRGBA(x, y, color.NRGBA{
				R: 255,
				G: uint8(x * 40),
				B: uint8(y * 60),
				A: 255,
			})
		}
	}

	opts := DefaultTexMetal2SpecOptions()
	opts.PackGlossInAlpha = true
	opts.Prefix = "armor"

	out1, rep1, err := TexMetal2Spec(base, nil, nil, orm, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	out2, rep2, err := TexMetal2Spec(base, nil, nil, orm, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(out1.Diffuse.Pix, out2.Diffuse.Pix) ||
		!bytes.Equal(out1.Specular.Pix, out2.Specular.Pix) ||
		!bytes.Equal(out1.Glossiness.Pix, out2.Glossiness.Pix) ||
		rep1.MeanGlossiness != rep2.MeanGlossiness ||
		rep1.MeanSpecLuma != rep2.MeanSpecLuma {
		t.Fatalf("TexMetal2Spec is not deterministic")
	}

	dir := t.TempDir()
	basePath := filepath.Join(dir, "base.png")
	ormPath := filepath.Join(dir, "orm.png")
	if err := mediaexr.WritePNG(basePath, base); err != nil {
		t.Fatalf("write base: %v", err)
	}
	if err := mediaexr.WritePNG(ormPath, orm); err != nil {
		t.Fatalf("write orm: %v", err)
	}

	outDir := filepath.Join(dir, "specgloss")
	fileRep, err := TexMetal2SpecFiles(basePath, "", "", ormPath, outDir, opts)
	if err != nil {
		t.Fatalf("TexMetal2SpecFiles: %v", err)
	}
	if len(fileRep.Files) != 3 {
		t.Fatalf("expected 3 output files, got %v", fileRep.Files)
	}
	wantNames := []string{"armor_diffuse.png", "armor_specular.png", "armor_glossiness.png"}
	for i, want := range wantNames {
		if filepath.Base(fileRep.Files[i]) != want {
			t.Fatalf("file[%d] got %q, want %q", i, filepath.Base(fileRep.Files[i]), want)
		}
		img, err := tm2sDecodeImage(fileRep.Files[i])
		if err != nil {
			t.Fatalf("decode output %s: %v", fileRep.Files[i], err)
		}
		if img.Bounds().Dx() != 12 || img.Bounds().Dy() != 10 {
			t.Fatalf("output %s size %v, want 12x10", want, img.Bounds())
		}
	}
}

func TestTexMetal2SpecErrors(t *testing.T) {
	valid := tm2sMakeSolid(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
	empty := image.NewNRGBA(image.Rect(0, 0, 0, 0))

	if _, _, err := TexMetal2Spec(nil, nil, nil, nil, DefaultTexMetal2SpecOptions()); err == nil {
		t.Fatalf("expected error for nil baseColor")
	}
	if _, _, err := TexMetal2Spec(empty, nil, nil, nil, DefaultTexMetal2SpecOptions()); err == nil {
		t.Fatalf("expected error for empty baseColor")
	}
	if _, _, err := TexMetal2Spec(valid, empty, nil, nil, DefaultTexMetal2SpecOptions()); err == nil {
		t.Fatalf("expected error for empty metallic")
	}

	badOpts := []TexMetal2SpecOptions{
		{DielectricF0: -0.01, DefaultMetallic: 0, DefaultRoughness: 0.5},
		{DielectricF0: 1.5, DefaultMetallic: 0, DefaultRoughness: 0.5},
		{DielectricF0: math.NaN(), DefaultMetallic: 0, DefaultRoughness: 0.5},
		{DielectricF0: 0.04, DefaultMetallic: -0.1, DefaultRoughness: 0.5},
		{DielectricF0: 0.04, DefaultMetallic: 1.1, DefaultRoughness: 0.5},
		{DielectricF0: 0.04, DefaultMetallic: 0, DefaultRoughness: -0.2},
		{DielectricF0: 0.04, DefaultMetallic: 0, DefaultRoughness: 2.0},
		{DielectricF0: 0.04, DefaultMetallic: 0, DefaultRoughness: 0.5, Prefix: "../../bad"},
		{DielectricF0: 0.04, DefaultMetallic: 0, DefaultRoughness: 0.5, Prefix: "a/b"},
	}
	for i, opts := range badOpts {
		if _, _, err := TexMetal2Spec(valid, nil, nil, nil, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error", i, opts)
		}
	}

	dir := t.TempDir()
	if _, err := TexMetal2SpecFiles("", "", "", "", dir, DefaultTexMetal2SpecOptions()); err == nil {
		t.Fatalf("expected error for empty basePath")
	}
	if _, err := TexMetal2SpecFiles(filepath.Join(dir, "missing.png"), "", "", "", dir, DefaultTexMetal2SpecOptions()); err == nil {
		t.Fatalf("expected error for missing basePath")
	}
	if _, err := TexMetal2SpecFiles(filepath.Join(dir, "missing.png"), "", "", "", "", DefaultTexMetal2SpecOptions()); err == nil {
		t.Fatalf("expected error for empty outDir")
	}
}
