package mediatexfoam

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func makeGrayHeight(w, h int, fn func(x, y int) float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := mediatexpack.QuantizeU8(mediatexpack.Clamp01(fn(x, y)))
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	return img
}

func decodeNormalPixel(c color.NRGBA) (nx, ny, nz float64) {
	nx = (float64(c.R)/255.0)*2.0 - 1.0
	ny = (float64(c.G)/255.0)*2.0 - 1.0
	nz = (float64(c.B)/255.0)*2.0 - 1.0
	return nx, ny, nz
}

func TestFilterHeightToNormal(t *testing.T) {
	// Flat heightmap -> unit +Z normal (128, 128, 255).
	flat := makeGrayHeight(16, 16, func(x, y int) float64 { return 0.5 })
	nFlat, err := FilterTexture(flat, TexFilterOptions{Op: TexFilterHeightToNormal})
	if err != nil {
		t.Fatalf("flat height-to-normal: %v", err)
	}
	got := nFlat.NRGBAAt(8, 8)
	if got != (color.NRGBA{R: 128, G: 128, B: 255, A: 255}) {
		t.Fatalf("flat normal = %+v, want {128 128 255 255}", got)
	}

	// Sloped ramp rising in +X and +Y_img.
	ramp := makeGrayHeight(32, 32, func(x, y int) float64 {
		return 0.5*float64(x)/31.0 + 0.5*float64(y)/31.0
	})
	nGL, err := FilterTexture(ramp, TexFilterOptions{
		Op:          TexFilterHeightToNormal,
		Strength:    8.0,
		StrengthSet: true,
	})
	if err != nil {
		t.Fatalf("ramp height-to-normal GL: %v", err)
	}
	nDX, err := FilterTexture(ramp, TexFilterOptions{
		Op:          TexFilterHeightToNormal,
		Strength:    8.0,
		StrengthSet: true,
		DirectX:     true,
	})
	if err != nil {
		t.Fatalf("ramp height-to-normal DX: %v", err)
	}

	nx, ny, nz := decodeNormalPixel(nGL.NRGBAAt(16, 16))
	length := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if math.Abs(length-1.0) > 0.03 {
		t.Fatalf("normal not unit length: (%v,%v,%v) len=%v", nx, ny, nz, length)
	}
	if nz <= 0 {
		t.Fatalf("expected +Z normal, got nz=%v", nz)
	}
	// Height rises in +X -> surface normal tilts toward -X.
	if nx >= -0.05 {
		t.Fatalf("expected nx < -0.05 for +X rising ramp, got %v", nx)
	}
	// Height rises in +Y_img (downward) -> OpenGL (+Y up) normal tilts upward (ny > 0).
	if ny <= 0.05 {
		t.Fatalf("expected OpenGL ny > 0.05 for +Y_img rising ramp, got %v", ny)
	}
	// DirectX flips Y sign.
	nxDX, nyDX, nzDX := decodeNormalPixel(nDX.NRGBAAt(16, 16))
	if math.Abs(nxDX-nx) > 0.02 || math.Abs(nzDX-nz) > 0.02 || nyDX >= -0.05 {
		t.Fatalf("DirectX normal mismatch: GL=(%.3f,%.3f,%.3f) DX=(%.3f,%.3f,%.3f)", nx, ny, nz, nxDX, nyDX, nzDX)
	}

	// Periodic sine wave with -wrap: left and right edges should match smoothly.
	sine := makeGrayHeight(32, 32, func(x, y int) float64 {
		return 0.5 + 0.4*math.Sin(2*math.Pi*float64(x)/32.0)
	})
	nWrap, err := FilterTexture(sine, TexFilterOptions{
		Op:          TexFilterHeightToNormal,
		Strength:    4.0,
		StrengthSet: true,
		Wrap:        true,
	})
	if err != nil {
		t.Fatalf("wrap height-to-normal: %v", err)
	}
	// At x=0 and x=31 of sin(2*pi*x/32), slope is maximal positive, so R < 128 on both edges.
	if nWrap.NRGBAAt(0, 16).R >= 120 || nWrap.NRGBAAt(31, 16).R >= 120 {
		t.Fatalf("expected periodic wrapped slope at borders, got x=0:%v x=31:%v", nWrap.NRGBAAt(0, 16), nWrap.NRGBAAt(31, 16))
	}
}

func TestFilterNormalInvertYInvolution(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 12, 12))
	for y := range 12 {
		for x := range 12 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 19) % 256),
				G: uint8((y * 23) % 256),
				B: 240,
				A: uint8(100 + x*10),
			})
		}
	}
	once, err := FilterTexture(src, TexFilterOptions{Op: TexFilterNormalInvertY})
	if err != nil {
		t.Fatalf("first invert-y: %v", err)
	}
	for y := range 12 {
		for x := range 12 {
			a := src.NRGBAAt(x, y)
			b := once.NRGBAAt(x, y)
			if b.R != a.R || b.G != 255-a.G || b.B != a.B || b.A != a.A {
				t.Fatalf("pixel (%d,%d) = %+v, want G inverted from %+v", x, y, b, a)
			}
		}
	}
	twice, err := FilterTexture(once, TexFilterOptions{Op: TexFilterNormalInvertY})
	if err != nil {
		t.Fatalf("second invert-y: %v", err)
	}
	if !bytes.Equal(twice.Pix, src.Pix) {
		t.Fatalf("normal-invert-y is not an exact involution")
	}
}

func TestFilterNormalToCurvature(t *testing.T) {
	// Heightfield with a horizontal ridge at y=10 and a horizontal groove at y=22,
	// plus flat areas around y=2 and y=30.
	hf := makeGrayHeight(32, 32, func(x, y int) float64 {
		ridge := 0.45 * math.Exp(-math.Pow(float64(y-10)/2.0, 2))
		groove := -0.45 * math.Exp(-math.Pow(float64(y-22)/2.0, 2))
		return 0.5 + ridge + groove
	})
	nrm, err := FilterTexture(hf, TexFilterOptions{
		Op:          TexFilterHeightToNormal,
		Strength:    6.0,
		StrengthSet: true,
	})
	if err != nil {
		t.Fatalf("height-to-normal: %v", err)
	}
	curv, err := FilterTexture(nrm, TexFilterOptions{
		Op:          TexFilterNormalToCurvature,
		Strength:    2.0,
		StrengthSet: true,
		Radius:      2.0,
		RadiusSet:   true,
	})
	if err != nil {
		t.Fatalf("normal-to-curvature: %v", err)
	}

	flatVal := curv.NRGBAAt(16, 2).R
	ridgeVal := curv.NRGBAAt(16, 10).R
	grooveVal := curv.NRGBAAt(16, 22).R

	if math.Abs(float64(flatVal)-128) > 2 {
		t.Fatalf("flat curvature = %d, want ~128", flatVal)
	}
	if ridgeVal <= 150 {
		t.Fatalf("expected convex ridge brighter than flat (>150), got %d", ridgeVal)
	}
	if grooveVal >= 105 {
		t.Fatalf("expected concave groove darker than flat (<105), got %d", grooveVal)
	}

	// Also verify vertical ridge/groove along X.
	hfX := makeGrayHeight(32, 32, func(x, y int) float64 {
		ridge := 0.45 * math.Exp(-math.Pow(float64(x-10)/2.0, 2))
		groove := -0.45 * math.Exp(-math.Pow(float64(x-22)/2.0, 2))
		return 0.5 + ridge + groove
	})
	nrmX, _ := FilterTexture(hfX, TexFilterOptions{Op: TexFilterHeightToNormal, Strength: 6.0, StrengthSet: true})
	curvX, _ := FilterTexture(nrmX, TexFilterOptions{Op: TexFilterNormalToCurvature, Strength: 2.0, StrengthSet: true, Radius: 2.0, RadiusSet: true})
	if curvX.NRGBAAt(10, 16).R <= 150 || curvX.NRGBAAt(22, 16).R >= 105 {
		t.Fatalf("vertical ridge/groove curvature unexpected: ridge=%d groove=%d", curvX.NRGBAAt(10, 16).R, curvX.NRGBAAt(22, 16).R)
	}
}

func TestFilterAOFromHeight(t *testing.T) {
	// Flat plane with a deep pit at (16, 16) and a flat corner at (2, 2).
	hf := makeGrayHeight(32, 32, func(x, y int) float64 {
		dx := float64(x - 16)
		dy := float64(y - 16)
		d := math.Hypot(dx, dy)
		if d < 4.0 {
			return 0.05
		}
		return 0.9
	})
	ao, err := FilterTexture(hf, TexFilterOptions{
		Op:          TexFilterAOFromHeight,
		Radius:      8.0,
		RadiusSet:   true,
		Strength:    1.2,
		StrengthSet: true,
	})
	if err != nil {
		t.Fatalf("ao-from-height: %v", err)
	}
	flatAO := ao.NRGBAAt(2, 2).R
	pitAO := ao.NRGBAAt(16, 16).R
	if flatAO < 250 {
		t.Fatalf("expected flat plane AO near 255, got %d", flatAO)
	}
	if pitAO >= 180 {
		t.Fatalf("expected pit AO significantly darker than flat (<180), got %d (flat=%d)", pitAO, flatAO)
	}
}

func TestFilterSeamlessBlend(t *testing.T) {
	// Non-tileable 2D linear gradient: huge seam at x=0 vs x=W-1 and y=0 vs y=H-1.
	const w, h = 64, 64
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 255 / (w - 1)),
				G: uint8(y * 255 / (h - 1)),
				B: uint8((x + y) * 127 / (w + h - 2)),
				A: 255,
			})
		}
	}

	seamDelta := func(im *image.NRGBA) (xMax, yMax float64) {
		for y := range h {
			a := im.NRGBAAt(0, y)
			b := im.NRGBAAt(w-1, y)
			d := math.Abs(float64(a.R)-float64(b.R)) + math.Abs(float64(a.G)-float64(b.G)) + math.Abs(float64(a.B)-float64(b.B))
			if d > xMax {
				xMax = d
			}
		}
		for x := range w {
			a := im.NRGBAAt(x, 0)
			b := im.NRGBAAt(x, h-1)
			d := math.Abs(float64(a.R)-float64(b.R)) + math.Abs(float64(a.G)-float64(b.G)) + math.Abs(float64(a.B)-float64(b.B))
			if d > yMax {
				yMax = d
			}
		}
		return xMax, yMax
	}

	origX, origY := seamDelta(src)
	if origX < 250 || origY < 250 {
		t.Fatalf("test setup expected large seam, got origX=%.1f origY=%.1f", origX, origY)
	}

	blended, err := FilterTexture(src, TexFilterOptions{
		Op:            TexFilterSeamlessBlend,
		BlendWidth:    0.2,
		BlendWidthSet: true,
	})
	if err != nil {
		t.Fatalf("seamless-blend: %v", err)
	}
	newX, newY := seamDelta(blended)
	if newX > 12 || newY > 12 {
		t.Fatalf("seamless-blend did not eliminate border seam: orig=(%.1f, %.1f) blended=(%.1f, %.1f)", origX, origY, newX, newY)
	}
}

func TestFilterSharpenAndBlur(t *testing.T) {
	// Image with a sharp vertical step at x=8 and an impulse at x=0.
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			v := uint8(80)
			if x >= 8 {
				v = 180
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 200})
		}
	}

	sharp, err := FilterTexture(src, TexFilterOptions{
		Op:          TexFilterSharpen,
		Strength:    1.5,
		StrengthSet: true,
		Radius:      1.0,
		RadiusSet:   true,
	})
	if err != nil {
		t.Fatalf("sharpen: %v", err)
	}
	// Just left of the edge should be darker than 80; just right should be brighter than 180.
	if sharp.NRGBAAt(7, 8).R >= 80 || sharp.NRGBAAt(8, 8).R <= 180 {
		t.Fatalf("sharpen did not boost edge contrast: left=%d right=%d", sharp.NRGBAAt(7, 8).R, sharp.NRGBAAt(8, 8).R)
	}
	if sharp.NRGBAAt(8, 8).A != 200 {
		t.Fatalf("sharpen altered alpha: got %d, want 200", sharp.NRGBAAt(8, 8).A)
	}

	// Blur smooths the step edge.
	blurred, err := FilterTexture(src, TexFilterOptions{
		Op:        TexFilterBlur,
		Radius:    2.0,
		RadiusSet: true,
	})
	if err != nil {
		t.Fatalf("blur: %v", err)
	}
	if blurred.NRGBAAt(7, 8).R <= 80 || blurred.NRGBAAt(8, 8).R >= 180 {
		t.Fatalf("blur did not smooth step edge: left=%d right=%d", blurred.NRGBAAt(7, 8).R, blurred.NRGBAAt(8, 8).R)
	}

	// Blur with wrap: impulse at x=0 bleeds into x=15.
	imp := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		imp.SetNRGBA(0, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	}
	bWrap, err := FilterTexture(imp, TexFilterOptions{Op: TexFilterBlur, Radius: 2.0, RadiusSet: true, Wrap: true})
	if err != nil {
		t.Fatalf("blur wrap: %v", err)
	}
	bClamp, err := FilterTexture(imp, TexFilterOptions{Op: TexFilterBlur, Radius: 2.0, RadiusSet: true, Wrap: false})
	if err != nil {
		t.Fatalf("blur clamp: %v", err)
	}
	if bWrap.NRGBAAt(15, 8).R == 0 {
		t.Fatalf("expected wrapped blur to bleed from x=0 to x=15")
	}
	if bClamp.NRGBAAt(15, 8).R != 0 {
		t.Fatalf("expected clamped blur not to bleed from x=0 to x=15, got %d", bClamp.NRGBAAt(15, 8).R)
	}
}

func TestFilterRoughnessInvertInvolution(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	for y := range 10 {
		for x := range 10 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 25),
				G: uint8(y * 25),
				B: uint8((x + y) * 12),
				A: 123,
			})
		}
	}
	once, err := FilterTexture(src, TexFilterOptions{Op: TexFilterRoughnessInvert})
	if err != nil {
		t.Fatalf("roughness-invert: %v", err)
	}
	for y := range 10 {
		for x := range 10 {
			a := src.NRGBAAt(x, y)
			b := once.NRGBAAt(x, y)
			if b.R != 255-a.R || b.G != 255-a.G || b.B != 255-a.B || b.A != a.A {
				t.Fatalf("pixel (%d,%d) = %+v, want inverted RGB from %+v", x, y, b, a)
			}
		}
	}
	twice, err := FilterTexture(once, TexFilterOptions{Op: TexFilterRoughnessInvert})
	if err != nil {
		t.Fatalf("second roughness-invert: %v", err)
	}
	if !bytes.Equal(twice.Pix, src.Pix) {
		t.Fatalf("roughness-invert is not an exact involution")
	}
}

func TestFilterDesaturate(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 210})
	src.SetNRGBA(1, 0, color.NRGBA{R: 0, G: 255, B: 0, A: 220})
	src.SetNRGBA(2, 0, color.NRGBA{R: 0, G: 0, B: 255, A: 230})

	full, err := FilterTexture(src, TexFilterOptions{Op: TexFilterDesaturate, Amount: 1.0, AmountSet: true})
	if err != nil {
		t.Fatalf("desaturate full: %v", err)
	}
	// Rec.709: R=0.2126*255=54, G=0.7152*255=182, B=0.0722*255=18.
	want := []color.NRGBA{
		{R: 54, G: 54, B: 54, A: 210},
		{R: 182, G: 182, B: 182, A: 220},
		{R: 18, G: 18, B: 18, A: 230},
	}
	for x, w := range want {
		if got := full.NRGBAAt(x, 0); got != w {
			t.Fatalf("pixel %d = %+v, want %+v", x, got, w)
		}
	}

	none, err := FilterTexture(src, TexFilterOptions{Op: TexFilterDesaturate, Amount: 0.0, AmountSet: true})
	if err != nil {
		t.Fatalf("desaturate zero: %v", err)
	}
	if !bytes.Equal(none.Pix, src.Pix) {
		t.Fatalf("desaturate amount=0 modified pixels")
	}
}

func TestFilterDeterminismAndValidation(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x*11 + y*7) % 256),
				G: uint8((x*5 + y*13) % 256),
				B: uint8((x*3 + y*17) % 256),
				A: 255,
			})
		}
	}

	ops := []TexFilterOp{
		TexFilterHeightToNormal,
		TexFilterNormalToCurvature,
		TexFilterNormalInvertY,
		TexFilterAOFromHeight,
		TexFilterSeamlessBlend,
		TexFilterSharpen,
		TexFilterBlur,
		TexFilterRoughnessInvert,
		TexFilterDesaturate,
	}
	for _, op := range ops {
		a, err := FilterTexture(src, TexFilterOptions{Op: op})
		if err != nil {
			t.Fatalf("op %s first run: %v", op, err)
		}
		b, err := FilterTexture(src, TexFilterOptions{Op: op})
		if err != nil {
			t.Fatalf("op %s second run: %v", op, err)
		}
		if !bytes.Equal(a.Pix, b.Pix) {
			t.Fatalf("op %s is non-deterministic", op)
		}
	}

	if _, err := FilterTexture(nil, TexFilterOptions{Op: TexFilterBlur}); err == nil {
		t.Fatalf("expected error on nil image")
	}
	if _, err := FilterTexture(src, TexFilterOptions{Op: "bogus"}); err == nil {
		t.Fatalf("expected error on unknown op")
	}
	if _, err := FilterTexture(src, TexFilterOptions{Op: TexFilterSeamlessBlend, BlendWidth: 0.01, BlendWidthSet: true}); err == nil {
		t.Fatalf("expected error on blend-width < 0.05")
	}
	if _, err := FilterTexture(src, TexFilterOptions{Op: TexFilterDesaturate, Amount: 1.5, AmountSet: true}); err == nil {
		t.Fatalf("expected error on amount > 1")
	}
}
