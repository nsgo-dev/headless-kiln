package render

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// ToneMapFalseColor maps scene-referred linear luminance stops relative to 18% middle grey to Blender-style False Color exposure bands.
const ToneMapFalseColor = "falsecolor"

// Blender AgX / Filmic contrast look names.
const (
	LookNone         = "none"
	LookPunchy       = "punchy"
	LookHighContrast = "high-contrast"
	LookMediumHigh   = "medium-high"
	LookLowContrast  = "low-contrast"
)

// ParseLook normalizes and validates a -look flag value. Empty string resolves to LookNone.
func ParseLook(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", LookNone:
		return LookNone, nil
	case LookPunchy:
		return LookPunchy, nil
	case LookHighContrast:
		return LookHighContrast, nil
	case LookMediumHigh:
		return LookMediumHigh, nil
	case LookLowContrast:
		return LookLowContrast, nil
	default:
		return "", fmt.Errorf("look %q must be none, punchy, high-contrast, medium-high or low-contrast", s)
	}
}

// sCurveContrast applies a C1-continuous symmetric power S-curve centered at 0.5 to x in [0,1].
// power > 1 increases contrast; power < 1 decreases contrast; power == 1 is identity.
func sCurveContrast(x, power float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	if x <= 0.5 {
		return 0.5 * math.Pow(2*x, power)
	}
	return 1.0 - 0.5*math.Pow(2*(1-x), power)
}

// ApplyLookRGB applies a Blender-style AgX/Filmic contrast and saturation look transform to display-referred [0,1] RGB.
// Deterministic on CPU; LookNone or "" returns the input unchanged.
func ApplyLookRGB(r, g, b float64, look string) (float64, float64, float64) {
	switch look {
	case "", LookNone:
		return r, g, b
	case LookLowContrast:
		return sCurveContrast(r, 0.78), sCurveContrast(g, 0.78), sCurveContrast(b, 0.78)
	case LookMediumHigh:
		r = sCurveContrast(r, 1.18)
		g = sCurveContrast(g, 1.18)
		b = sCurveContrast(b, 1.18)
		return applySaturationRGB(r, g, b, 1.06)
	case LookHighContrast:
		r = sCurveContrast(r, 1.42)
		g = sCurveContrast(g, 1.42)
		b = sCurveContrast(b, 1.42)
		return applySaturationRGB(r, g, b, 1.12)
	case LookPunchy:
		// Blender AgX Punchy: deepen toe via power curve + S-curve contrast + Rec.709 saturation boost.
		r = sCurveContrast(math.Pow(clamp01f64(r), 1.12), 1.25)
		g = sCurveContrast(math.Pow(clamp01f64(g), 1.12), 1.25)
		b = sCurveContrast(math.Pow(clamp01f64(b), 1.12), 1.25)
		return applySaturationRGB(r, g, b, 1.30)
	default:
		return r, g, b
	}
}

func applySaturationRGB(r, g, b, sat float64) (float64, float64, float64) {
	if sat == 1.0 {
		return clamp01f64(r), clamp01f64(g), clamp01f64(b)
	}
	luma := 0.2126*r + 0.7152*g + 0.0722*b
	return clamp01f64(luma + (r-luma)*sat),
		clamp01f64(luma + (g-luma)*sat),
		clamp01f64(luma + (b-luma)*sat)
}

// ApplyLookImage applies a Blender-style contrast look in place to an *image.RGBA or *image.RGBA64 image.
// No-op when look is "" or LookNone.
func ApplyLookImage(img image.Image, look string) {
	if img == nil || look == "" || look == LookNone {
		return
	}
	switch im := img.(type) {
	case *image.RGBA:
		for i := 0; i < len(im.Pix); i += 4 {
			r, g, b := ApplyLookRGB(float64(im.Pix[i])/255.0, float64(im.Pix[i+1])/255.0, float64(im.Pix[i+2])/255.0, look)
			im.Pix[i] = uint8(math.Round(clamp01f64(r) * 255.0))
			im.Pix[i+1] = uint8(math.Round(clamp01f64(g) * 255.0))
			im.Pix[i+2] = uint8(math.Round(clamp01f64(b) * 255.0))
		}
	case *image.RGBA64:
		for i := 0; i < len(im.Pix); i += 8 {
			r0 := float64(uint16(im.Pix[i])<<8|uint16(im.Pix[i+1])) / 65535.0
			g0 := float64(uint16(im.Pix[i+2])<<8|uint16(im.Pix[i+3])) / 65535.0
			b0 := float64(uint16(im.Pix[i+4])<<8|uint16(im.Pix[i+5])) / 65535.0
			r, g, b := ApplyLookRGB(r0, g0, b0, look)
			rv := uint16(math.Round(clamp01f64(r) * 65535.0))
			gv := uint16(math.Round(clamp01f64(g) * 65535.0))
			bv := uint16(math.Round(clamp01f64(b) * 65535.0))
			im.Pix[i], im.Pix[i+1] = uint8(rv>>8), uint8(rv)
			im.Pix[i+2], im.Pix[i+3] = uint8(gv>>8), uint8(gv)
			im.Pix[i+4], im.Pix[i+5] = uint8(bv>>8), uint8(bv)
		}
	}
}

// ParseToneMap parses a -tonemap flag value into a render3d.ToneMapOperator or falsecolor mode.
func ParseToneMap(s string) (op render3d.ToneMapOperator, falseColor bool, err error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "":
		return render3d.ToneMapNone, false, nil
	case "none", "standard":
		return render3d.ToneMapNone, false, nil
	case "reinhard":
		return render3d.ToneMapReinhard, false, nil
	case "aces":
		return render3d.ToneMapACES, false, nil
	case "neutral":
		return render3d.ToneMapNeutral, false, nil
	case "agx":
		return render3d.ToneMapAgX, false, nil
	case ToneMapFalseColor:
		return render3d.ToneMapNone, true, nil
	default:
		return render3d.ToneMapNone, false, fmt.Errorf("tonemap %q must be none, reinhard, aces, neutral, agx or falsecolor", s)
	}
}

// ApplyColorManagementOverride temporarily overrides b.Environment.ToneMap from o and returns a restore function.
func ApplyColorManagementOverride(b *scenemodel.Built, o Options) func() {
	if b == nil || (!o.ExposureSet && o.ToneMap == "" && o.Gamma <= 0) {
		return func() {}
	}
	orig := b.Environment.ToneMap
	tm := orig
	if o.ExposureSet {
		tm.Exposure = render3d.ExposureFromEV(o.ExposureEV)
	}
	if o.ToneMap != "" {
		if op, fc, err := ParseToneMap(o.ToneMap); err == nil && !fc {
			tm.Operator = op
		}
	}
	if o.Gamma > 0 {
		tm.Gamma = o.Gamma
	}
	b.Environment.ToneMap = tm
	return func() {
		b.Environment.ToneMap = orig
	}
}

type falseColorStop struct {
	ev  float64
	rgb math3d.Vec3
}

// falseColorStops mirrors Blender's AgX/Filmic False Color exposure stop ramp relative to 18% middle grey (0 EV).
var falseColorStops = []falseColorStop{
	{-10.0, math3d.Vec3{X: 0.00, Y: 0.00, Z: 0.00}}, // black (crushed)
	{-6.5, math3d.Vec3{X: 0.25, Y: 0.00, Z: 0.45}},  // deep purple
	{-4.5, math3d.Vec3{X: 0.00, Y: 0.08, Z: 0.85}},  // dark blue
	{-2.5, math3d.Vec3{X: 0.00, Y: 0.58, Z: 0.95}},  // cyan
	{-1.0, math3d.Vec3{X: 0.15, Y: 0.78, Z: 0.40}},  // teal-green
	{-0.35, math3d.Vec3{X: 0.50, Y: 0.50, Z: 0.50}}, // 18% middle grey low edge
	{+0.35, math3d.Vec3{X: 0.50, Y: 0.50, Z: 0.50}}, // 18% middle grey high edge
	{+1.5, math3d.Vec3{X: 0.65, Y: 0.88, Z: 0.12}},  // yellow-green
	{+3.0, math3d.Vec3{X: 1.00, Y: 0.78, Z: 0.00}},  // yellow-orange
	{+5.0, math3d.Vec3{X: 1.00, Y: 0.16, Z: 0.00}},  // red (near clip)
	{+6.5, math3d.Vec3{X: 1.00, Y: 1.00, Z: 1.00}},  // white (clipped)
}

// ApplyFalseColor maps a linear RGB radiance value (multiplied by exposure) to display sRGB [0,1] false-color stops relative to 18% middle grey.
func ApplyFalseColor(lin math3d.Vec3, exposure float32) math3d.Vec3 {
	if exposure < 0 || math.IsNaN(float64(exposure)) || math.IsInf(float64(exposure), 0) {
		exposure = 1
	}
	luma := (0.2126*float64(lin.X) + 0.7152*float64(lin.Y) + 0.0722*float64(lin.Z)) * float64(exposure)
	if luma <= 1e-6 {
		return falseColorStops[0].rgb
	}
	ev := math.Log2(luma / 0.18)
	if ev <= falseColorStops[0].ev {
		return falseColorStops[0].rgb
	}
	last := falseColorStops[len(falseColorStops)-1]
	if ev >= last.ev {
		return last.rgb
	}
	for i := 0; i < len(falseColorStops)-1; i++ {
		a, b := falseColorStops[i], falseColorStops[i+1]
		if ev >= a.ev && ev <= b.ev {
			span := b.ev - a.ev
			t := float32(0)
			if span > 0 {
				t = float32((ev - a.ev) / span)
			}
			return math3d.Vec3{
				X: a.rgb.X + (b.rgb.X-a.rgb.X)*t,
				Y: a.rgb.Y + (b.rgb.Y-a.rgb.Y)*t,
				Z: a.rgb.Z + (b.rgb.Z-a.rgb.Z)*t,
			}
		}
	}
	return last.rgb
}

// FalseColorImage converts a LinearImage into an 8-bit False Color exposure heatmap image.
func FalseColorImage(lin *LinearImage, exposure float32) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, lin.Width, lin.Height))
	for y := range lin.Height {
		for x := range lin.Width {
			off := (y*lin.Width + x) * 4
			c := ApplyFalseColor(math3d.Vec3{X: lin.Pix[off], Y: lin.Pix[off+1], Z: lin.Pix[off+2]}, exposure)
			out.SetRGBA(x, y, color.RGBA{
				R: uint8(math.Round(float64(clamp01f32(c.X)) * 255)),
				G: uint8(math.Round(float64(clamp01f32(c.Y)) * 255)),
				B: uint8(math.Round(float64(clamp01f32(c.Z)) * 255)),
				A: 255,
			})
		}
	}
	return out
}
