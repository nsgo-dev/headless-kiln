package renderlookdev

import (
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// LookdevBallsOptions configures the Blender/VFX lookdev calibration overlay.
type LookdevBallsOptions struct {
	// ToneMap overrides b.Environment.ToneMap when non-nil (for CLI -exposure, -tonemap, -gamma overrides).
	ToneMap *render3d.ToneMapOptions
	// FalseColor applies the false-color exposure heatmap instead of standard tone mapping.
	FalseColor bool
	// Look applies a Blender-style contrast look ("none", "punchy", "high-contrast", "medium-high", "low-contrast").
	Look string
}

// EffectiveToneMap resolves the effective tone-mapping configuration from b.Environment.ToneMap
// with any CLI exposure, tonemap, or gamma overrides from o applied, without mutating b.
func EffectiveToneMap(b *scenemodel.Built, o rendercore.Options) render3d.ToneMapOptions {
	var tm render3d.ToneMapOptions
	if b != nil {
		tm = b.Environment.ToneMap
	}
	if o.ExposureSet {
		tm.Exposure = render3d.ExposureFromEV(o.ExposureEV)
	}
	if o.ToneMap != "" {
		if op, fc, err := rendercore.ParseToneMap(o.ToneMap); err == nil && !fc {
			tm.Operator = op
		}
	}
	if o.Gamma > 0 {
		tm.Gamma = o.Gamma
	}
	return tm
}

// lookdevCheckerChips defines the compact 6-chip chromatic Color Checker plus 18% middle-grey reference chip
// in scene-referred linear RGB (Red, Green, Blue, Cyan, Magenta, Yellow, 18% Grey).
var LookdevCheckerChips = [7]math3d.Vec3{
	{X: 0.60, Y: 0.06, Z: 0.06}, // Red
	{X: 0.08, Y: 0.45, Z: 0.08}, // Green
	{X: 0.06, Y: 0.10, Z: 0.55}, // Blue
	{X: 0.06, Y: 0.45, Z: 0.55}, // Cyan
	{X: 0.50, Y: 0.08, Z: 0.40}, // Magenta
	{X: 0.65, Y: 0.55, Z: 0.05}, // Yellow
	{X: 0.18, Y: 0.18, Z: 0.18}, // 18% Middle Grey
}

type lookdevBallsLayout struct {
	Radius    int `json:"-" yaml:"-" xml:"-"`
	PanelRect image.Rectangle
	ChromeCX  float64 `json:"-" yaml:"-" xml:"-"`
	ChromeCY  float64
	MatteCX   float64
	MatteCY   float64 `json:"-" yaml:"-" xml:"-"`
	StripRect image.Rectangle
	Valid     bool `json:"-" yaml:"-" xml:"-"`
}

func ComputeLookdevBallsLayout(w, h int) lookdevBallsLayout {
	if w < 32 || h < 32 {
		return lookdevBallsLayout{}
	}
	minDim := min(w, h)
	r := int(math.Round(float64(minDim) * 0.075))
	if r < 10 {
		r = 10
	}
	if r > 64 {
		r = 64
	}

	// Ensure the full 2-sphere + strip panel fits comfortably inside small frames.
	maxRByW := (w - 16) / 5
	maxRByH := (h - 16) / 3
	if maxRByW < r {
		r = maxRByW
	}
	if maxRByH < r {
		r = maxRByH
	}
	if r < 6 {
		return lookdevBallsLayout{}
	}

	gap := max(4, r/3)
	pad := max(4, r/4)
	stripGap := max(3, r/5)
	stripH := max(6, int(math.Round(float64(r)*0.34)))
	margin := max(4, r/3)

	contentW := 4*r + gap
	contentH := 2*r + stripGap + stripH
	panelW := contentW + 2*pad
	panelH := contentH + 2*pad

	px0 := w - margin - panelW
	py0 := h - margin - panelH
	if px0 < 0 {
		px0 = 0
	}
	if py0 < 0 {
		py0 = 0
	}
	px1 := min(w, px0+panelW)
	py1 := min(h, py0+panelH)

	chromeCX := float64(px0+pad+r) - 0.5
	chromeCY := float64(py0+pad+r) - 0.5
	matteCX := float64(px0+pad+3*r+gap) - 0.5
	matteCY := chromeCY

	stripY0 := py0 + pad + 2*r + stripGap
	stripRect := image.Rect(px0+pad, stripY0, min(px1-pad, px0+pad+contentW), min(py1-pad, stripY0+stripH))

	return lookdevBallsLayout{
		Radius:    r,
		PanelRect: image.Rect(px0, py0, px1, py1),
		ChromeCX:  chromeCX,
		ChromeCY:  chromeCY,
		MatteCX:   matteCX,
		MatteCY:   matteCY,
		StripRect: stripRect,
		Valid:     true,
	}
}

func LookdevHasNonZeroSH(sh render3d.IrradianceSH) bool {
	for i := range sh.Coeff {
		for j := range 3 {
			if sh.Coeff[i][j] != 0 {
				return true
			}
		}
	}
	return false
}

func BlendOverlayPixel(dst image.Image, x, y int, src color.RGBA) {
	if src.A == 0 {
		return
	}
	if src.A == 255 {
		PutOverlayPixel(dst, x, y, src)
		return
	}
	a := float64(src.A) / 255.0
	invA := 1.0 - a
	switch im := dst.(type) {
	case *image.RGBA:
		off := im.PixOffset(x, y)
		im.Pix[off+0] = ClampByte(float64(src.R)*a + float64(im.Pix[off+0])*invA)
		im.Pix[off+1] = ClampByte(float64(src.G)*a + float64(im.Pix[off+1])*invA)
		im.Pix[off+2] = ClampByte(float64(src.B)*a + float64(im.Pix[off+2])*invA)
		outA := a + (float64(im.Pix[off+3])/255.0)*invA
		im.Pix[off+3] = ClampByte(outA * 255.0)
	case *image.RGBA64:
		off := im.PixOffset(x, y)
		dr := float64(uint16(im.Pix[off+0])<<8 | uint16(im.Pix[off+1]))
		dg := float64(uint16(im.Pix[off+2])<<8 | uint16(im.Pix[off+3]))
		db := float64(uint16(im.Pix[off+4])<<8 | uint16(im.Pix[off+5]))
		da := float64(uint16(im.Pix[off+6])<<8 | uint16(im.Pix[off+7]))
		sr := float64(uint16(src.R) * 257)
		sg := float64(uint16(src.G) * 257)
		sb := float64(uint16(src.B) * 257)
		rr := uint16(math.Round(rendercore.Clamp01f64((sr*a+dr*invA)/65535.0) * 65535.0))
		gg := uint16(math.Round(rendercore.Clamp01f64((sg*a+dg*invA)/65535.0) * 65535.0))
		bb := uint16(math.Round(rendercore.Clamp01f64((sb*a+db*invA)/65535.0) * 65535.0))
		aa := uint16(math.Round(rendercore.Clamp01f64(a+(da/65535.0)*invA) * 65535.0))
		im.Pix[off+0], im.Pix[off+1] = uint8(rr>>8), uint8(rr)
		im.Pix[off+2], im.Pix[off+3] = uint8(gg>>8), uint8(gg)
		im.Pix[off+4], im.Pix[off+5] = uint8(bb>>8), uint8(bb)
		im.Pix[off+6], im.Pix[off+7] = uint8(aa>>8), uint8(aa)
	}
}
