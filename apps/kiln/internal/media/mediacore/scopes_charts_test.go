package mediacore

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func TestScopeValidateMode(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
	}{
		{"", ScopeModeHistogram},
		{"histogram", ScopeModeHistogram},
		{"WAVEFORM", ScopeModeWaveform},
		{" parade ", ScopeModeParade},
		{"VectorScope", ScopeModeVectorscope},
		{"all", ScopeModeAll},
	} {
		got, err := ValidateScopeMode(tc.in)
		if err != nil {
			t.Fatalf("ValidateScopeMode(%q): unexpected err %v", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("ValidateScopeMode(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if _, err := ValidateScopeMode("bogus"); err == nil {
		t.Errorf("ValidateScopeMode(bogus): expected error, got nil")
	}
}

func TestScopeWaveformAndParade(t *testing.T) {
	// Left half bright red, right half dark blue.
	src := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for y := range 32 {
		for x := range 64 {
			if x < 32 {
				src.SetRGBA(x, y, color.RGBA{R: 255, G: 0, B: 0, A: 255})
			} else {
				src.SetRGBA(x, y, color.RGBA{R: 0, G: 0, B: 200, A: 255})
			}
		}
	}

	wf1 := RenderWaveformChart(src)
	wf2 := RenderWaveformChart(src)
	if wf1.Bounds().Dx() != 512 || wf1.Bounds().Dy() != 256 {
		t.Fatalf("waveform dims = %v, want 512x256", wf1.Bounds())
	}
	if !bytes.Equal(wf1.Pix, wf2.Pix) {
		t.Errorf("RenderWaveformChart is not deterministic")
	}

	// Parade: red panel (left third) should have bright pixels near top (100 IRE),
	// while green panel (middle third) should stay at 0 IRE.
	par1 := RenderParadeChart(src)
	par2 := RenderParadeChart(src)
	if par1.Bounds().Dx() != 512 || par1.Bounds().Dy() != 256 {
		t.Fatalf("parade dims = %v, want 512x256", par1.Bounds())
	}
	if !bytes.Equal(par1.Pix, par2.Pix) {
		t.Errorf("RenderParadeChart is not deterministic")
	}
	// Check top row of red panel (x around 40, y around 22) has red energy > background.
	topRed := par1.RGBAAt(40, 22)
	if topRed.R <= scopeBgColor.R+40 {
		t.Errorf("expected strong red trace at top of R parade panel, got %+v", topRed)
	}
	// Middle panel (green) at same y=22 should remain dark background/grid.
	topGreen := par1.RGBAAt(210, 22)
	if topGreen.G > scopeGridColor.G+10 {
		t.Errorf("expected no green trace at 100 IRE in G parade panel, got %+v", topGreen)
	}
}

func TestScopeVectorscope(t *testing.T) {
	// Pure red image should accumulate near the Rec.709 red vector (Cb < 0, Cr > 0).
	redImg := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			redImg.SetRGBA(x, y, color.RGBA{R: 255, G: 0, B: 0, A: 255})
		}
	}
	vs1 := RenderVectorscopeChart(redImg)
	vs2 := RenderVectorscopeChart(redImg)
	if vs1.Bounds().Dx() != 512 || vs1.Bounds().Dy() != 256 {
		t.Fatalf("vectorscope dims = %v, want 512x256", vs1.Bounds())
	}
	if !bytes.Equal(vs1.Pix, vs2.Pix) {
		t.Errorf("RenderVectorscopeChart is not deterministic")
	}

	// Verify pixel lands at expected (Cb, Cr) coordinate for (1, 0, 0).
	const padT, padB = 24, 12
	plotH := 256 - padT - padB
	cx, cy := 512/2, padT+plotH/2
	rad := plotH/2 - 4
	cb, cr := rgbToRec709CbCr(1, 0, 0)
	rx := cx + int(math.Round(cb*2.0*float64(rad)))
	ry := cy - int(math.Round(cr*2.0*float64(rad)))
	got := vs1.RGBAAt(rx, ry)
	if got.R < 200 {
		t.Errorf("expected bright red trace at (%d,%d), got %+v", rx, ry, got)
	}
}

func TestScopeAllQuadAndLinear(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 32, 16))
	for y := range 16 {
		for x := range 32 {
			src.SetRGBA(x, y, color.RGBA{
				R: uint8(x * 8),
				G: uint8(y * 16),
				B: uint8(255 - x*8),
				A: 255,
			})
		}
	}
	quad1 := RenderAllScopesChart(src)
	quad2 := RenderAllScopesChart(src)
	if quad1.Bounds().Dx() != 1024 || quad1.Bounds().Dy() != 512 {
		t.Fatalf("all-scopes quad dims = %v, want 1024x512", quad1.Bounds())
	}
	if !bytes.Equal(quad1.Pix, quad2.Pix) {
		t.Errorf("RenderAllScopesChart is not deterministic")
	}

	// Linear HDR image with radiance > 1.0 across all modes.
	lin := mediaexr.NewLinearImage(16, 8)
	for i := range 16 * 8 {
		lin.Pix[i*4+0] = float32(i%16) * 0.25
		lin.Pix[i*4+1] = 0.5
		lin.Pix[i*4+2] = 0.2
		lin.Pix[i*4+3] = 1
	}
	for _, tc := range []struct {
		mode string
		w, h int
	}{
		{ScopeModeHistogram, 512, 256},
		{ScopeModeWaveform, 512, 256},
		{ScopeModeParade, 512, 256},
		{ScopeModeVectorscope, 512, 256},
		{ScopeModeAll, 1024, 512},
	} {
		out, err := RenderLinearScopeChart(lin, tc.mode)
		if err != nil {
			t.Fatalf("RenderLinearScopeChart(%q): %v", tc.mode, err)
		}
		if out.Bounds().Dx() != tc.w || out.Bounds().Dy() != tc.h {
			t.Errorf("RenderLinearScopeChart(%q) dims = %v, want %dx%d", tc.mode, out.Bounds(), tc.w, tc.h)
		}
	}
}
