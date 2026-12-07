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
