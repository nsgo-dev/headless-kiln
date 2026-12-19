package renderpasses

import (
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// FalseColorImage converts a LinearImage into an 8-bit False Color exposure heatmap image.
func FalseColorImage(lin *LinearImage, exposure float32) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, lin.Width, lin.Height))
	for y := range lin.Height {
		for x := range lin.Width {
			off := (y*lin.Width + x) * 4
			c := rendercore.ApplyFalseColor(math3d.Vec3{X: lin.Pix[off], Y: lin.Pix[off+1], Z: lin.Pix[off+2]}, exposure)
			out.SetRGBA(x, y, color.RGBA{
				R: uint8(math.Round(float64(rendercore.Clamp01f32(c.X)) * 255)),
				G: uint8(math.Round(float64(rendercore.Clamp01f32(c.Y)) * 255)),
				B: uint8(math.Round(float64(rendercore.Clamp01f32(c.Z)) * 255)),
				A: 255,
			})
		}
	}
	return out
}
