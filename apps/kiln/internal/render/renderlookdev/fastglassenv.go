package renderlookdev

import (
	"image/color"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// Use the same exposure and display conversion for the visible sky and rays that reach it through glass.
func PreviewSkyColor(sky [3]float32, tone render3d.ToneMapOptions) color.RGBA {
	c := render3d.ApplyToneMap(math3d.Vec3{X: sky[0], Y: sky[1], Z: sky[2]}, tone)
	return color.RGBA{R: ClampByte(float64(c.X) * 255), G: ClampByte(float64(c.Y) * 255), B: ClampByte(float64(c.Z) * 255), A: 255}
}

func (f *TransmissionFrame) SkyLight(viewDir math3d.Vec3, roughness float32) math3d.Vec3 {
	env := f.Environment
	dir := f.ToWorld.TransformDir(viewDir).Norm()
	cube := env.SkyCubemap
	radiance := cube.SampleLOD(dir, roughness*float32(cube.MipLevels()-1))
	if roughness > 0 && env.IBLPrefilter != nil {
		// The first prefiltered mip can be much smaller than the sky. Blend into it continuously.
		pre := env.IBLPrefilter
		lod := roughness * float32(pre.MipLevels()-1)
		filtered := pre.SampleLOD(dir, lod)
		mix := min(1, roughness*float32(max(1, pre.MipLevels()-1)))
		for i := range radiance {
			radiance[i] += mix * (filtered[i] - radiance[i])
		}
	} else if roughness > .08 && cube.MipLevels() == 1 {
		// Unfiltered skies have no mip chain. Symmetric world-axis samples avoid a rotating tangent seam.
		radius := .5 * roughness * roughness
		for _, axis := range []math3d.Vec3{{X: radius}, {Y: radius}, {Z: radius}} {
			a, b := cube.Sample(dir.Add(axis)), cube.Sample(dir.Sub(axis))
			for i := range radiance {
				radiance[i] += a[i] + b[i]
			}
		}
		for i := range radiance {
			radiance[i] /= 7
		}
	}
	c := PreviewSkyColor(radiance, env.ToneMap)
	return math3d.Vec3{X: float32(PreviewLinear[c.R]), Y: float32(PreviewLinear[c.G]), Z: float32(PreviewLinear[c.B])}
}

func (f *TransmissionFrame) GlassBackground(hit rendercore.GlassRay, x, y int, z, roughness float32, part int32, closed bool) math3d.Vec3 {
	outside := func() math3d.Vec3 {
		var fallback math3d.Vec3
		if f.Environment != nil {
			fallback = f.SkyLight(hit.Outgoing, roughness)
		} else {
			fallback = f.Sample(float32(x), float32(y), z, x, y, roughness, part)
		}
		c, _ := f.Scene.Sample(hit.Exit, hit.Outgoing, fallback, roughness, part)
		return c
	}
	if hit.Sky {
		return outside()
	}
	u, v := hit.U, hit.V
	bg := f.Sample(u, v, z, x, y, roughness, part)
	if (!closed && f.Environment == nil) || (u == float32(x) && v == float32(y)) {
		return bg
	}
	w, h := float32(f.Background.Rect.Dx()), float32(f.Background.Rect.Dy())
	edge := min(u+.5, w-u-.5, v+.5, h-v-.5)
	fade := rendercore.Clamp01f32(edge / (.06 * min(w, h)))
	if fade >= 1 {
		return bg
	}
	fade = fade * fade * (3 - 2*fade)
	return bg.Scale(fade).Add(outside().Scale(1 - fade))
}
