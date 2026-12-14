package render

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func TestColorMgmtParseAndOverride(t *testing.T) {
	for _, tc := range []struct {
		in      string
		wantOp  render3d.ToneMapOperator
		wantFC  bool
		wantErr bool
	}{
		{"", render3d.ToneMapNone, false, false},
		{"none", render3d.ToneMapNone, false, false},
		{"standard", render3d.ToneMapNone, false, false},
		{"reinhard", render3d.ToneMapReinhard, false, false},
		{"aces", render3d.ToneMapACES, false, false},
		{"neutral", render3d.ToneMapNeutral, false, false},
		{"agx", render3d.ToneMapAgX, false, false},
		{"falsecolor", render3d.ToneMapNone, true, false},
		{"bogus", render3d.ToneMapNone, false, true},
	} {
		op, fc, err := ParseToneMap(tc.in)
		if (err != nil) != tc.wantErr {
			t.Fatalf("ParseToneMap(%q) err=%v wantErr=%v", tc.in, err, tc.wantErr)
		}
		if !tc.wantErr && (op != tc.wantOp || fc != tc.wantFC) {
			t.Fatalf("ParseToneMap(%q) = (%v, %v), want (%v, %v)", tc.in, op, fc, tc.wantOp, tc.wantFC)
		}
	}

	b := &scenemodel.Built{}
	b.Environment.ToneMap = render3d.ToneMapOptions{Operator: render3d.ToneMapNone, Exposure: 1.0, Gamma: 2.2}
	restore := ApplyColorManagementOverride(b, Options{ExposureSet: true, ExposureEV: 1.0, ToneMap: "agx", Gamma: 2.4})
	if b.Environment.ToneMap.Operator != render3d.ToneMapAgX {
		t.Fatalf("ToneMap.Operator = %v, want AgX", b.Environment.ToneMap.Operator)
	}
	if math.Abs(float64(b.Environment.ToneMap.Exposure-2.0)) > 1e-4 {
		t.Fatalf("ToneMap.Exposure = %v, want 2.0", b.Environment.ToneMap.Exposure)
	}
	if b.Environment.ToneMap.Gamma != 2.4 {
		t.Fatalf("ToneMap.Gamma = %v, want 2.4", b.Environment.ToneMap.Gamma)
	}
	restore()
	if b.Environment.ToneMap.Operator != render3d.ToneMapNone || b.Environment.ToneMap.Exposure != 1.0 || b.Environment.ToneMap.Gamma != 2.2 {
		t.Fatalf("restore failed: %+v", b.Environment.ToneMap)
	}
}

func TestFalseColor(t *testing.T) {
	mid := ApplyFalseColor(math3d.Vec3{X: 0.18, Y: 0.18, Z: 0.18}, 1.0)
	if math.Abs(float64(mid.X-0.5)) > 1e-3 || math.Abs(float64(mid.Y-0.5)) > 1e-3 || math.Abs(float64(mid.Z-0.5)) > 1e-3 {
		t.Fatalf("18%% grey false color = %v, want ~0.5 grey", mid)
	}
	clip := ApplyFalseColor(math3d.Vec3{X: 100, Y: 100, Z: 100}, 1.0)
	if clip.X < 0.99 || clip.Y < 0.99 || clip.Z < 0.99 {
		t.Fatalf("clipped false color = %v, want white", clip)
	}
	lin := &LinearImage{Width: 2, Height: 1, Pix: []float32{0, 0, 0, 1, 0.18, 0.18, 0.18, 1}}
	img := FalseColorImage(lin, 1.0)
	if img.RGBAAt(0, 0) != (color.RGBA{0, 0, 0, 255}) {
		t.Fatalf("zero radiance pixel = %v, want black", img.RGBAAt(0, 0))
	}
	if c := img.RGBAAt(1, 0); c.R < 120 || c.R > 135 {
		t.Fatalf("18%% grey pixel = %v, want ~128", c)
	}
}

func TestLookParseAndCurves(t *testing.T) {
	for _, valid := range []string{"", "none", "punchy", "high-contrast", "medium-high", "low-contrast"} {
		got, err := ParseLook(valid)
		if err != nil {
			t.Fatalf("ParseLook(%q) unexpected error: %v", valid, err)
		}
		if valid == "" && got != LookNone {
			t.Fatalf("ParseLook(\"\") = %q, want %q", got, LookNone)
		}
	}
	if _, err := ParseLook("cinematic"); err == nil {
		t.Fatalf("ParseLook(\"cinematic\") succeeded, want error")
	}

	// LookNone must be exact identity.
	r, g, b := ApplyLookRGB(0.25, 0.50, 0.75, LookNone)
	if r != 0.25 || g != 0.50 || b != 0.75 {
		t.Fatalf("LookNone altered RGB: (%v,%v,%v)", r, g, b)
	}

	// Contrast looks must preserve 0 and 1 endpoints.
	for _, look := range []string{LookPunchy, LookHighContrast, LookMediumHigh, LookLowContrast} {
		r0, g0, b0 := ApplyLookRGB(0, 0, 0, look)
		r1, g1, b1 := ApplyLookRGB(1, 1, 1, look)
		if r0 != 0 || g0 != 0 || b0 != 0 || r1 != 1 || g1 != 1 || b1 != 1 {
			t.Fatalf("look %q broke endpoints: 0->(%v,%v,%v) 1->(%v,%v,%v)", look, r0, g0, b0, r1, g1, b1)
		}
	}

	// High contrast darkens shadows (0.25) and brightens highlights (0.75) relative to low contrast.
	loDark, _, _ := ApplyLookRGB(0.25, 0.25, 0.25, LookLowContrast)
	hiDark, _, _ := ApplyLookRGB(0.25, 0.25, 0.25, LookHighContrast)
	if !(hiDark < 0.25 && 0.25 < loDark) {
		t.Fatalf("expected hiDark < 0.25 < loDark, got hi=%v lo=%v", hiDark, loDark)
	}
	loBright, _, _ := ApplyLookRGB(0.75, 0.75, 0.75, LookLowContrast)
	hiBright, _, _ := ApplyLookRGB(0.75, 0.75, 0.75, LookHighContrast)
	if !(loBright < 0.75 && 0.75 < hiBright) {
		t.Fatalf("expected loBright < 0.75 < hiBright, got lo=%v hi=%v", loBright, hiBright)
	}

	// Punchy increases chroma separation on colored midtones.
	pr, pg, pb := ApplyLookRGB(0.65, 0.45, 0.35, LookPunchy)
	if (pr - pb) <= (0.65 - 0.35) {
		t.Fatalf("expected punchy to increase R-B spread, got (%v,%v,%v)", pr, pg, pb)
	}

	// ApplyLookImage preserves alpha and is deterministic.
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.SetRGBA(0, 0, color.RGBA{R: 180, G: 110, B: 80, A: 200})
	img.SetRGBA(1, 0, color.RGBA{R: 64, G: 64, B: 64, A: 255})
	ApplyLookImage(img, LookPunchy)
	if img.RGBAAt(0, 0).A != 200 {
		t.Fatalf("ApplyLookImage altered alpha: got %d, want 200", img.RGBAAt(0, 0).A)
	}
}
