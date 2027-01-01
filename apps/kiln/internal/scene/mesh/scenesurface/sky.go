package scenesurface

import (
	"context"
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
)

// Sky is the sky seen through a window: the light of the material at the horizon, its colour above. A pane of one colour reads as a board.
const Sky Surface = "sky"

var skyWords = map[string]bool{"sky": true, "dusk": true, "dawn": true, "sunset": true, "sunrise": true, "twilight": true}

// heavenly reports whether m is a lit sky by its name. In sky_blue the sky is a colour.
func heavenly(m *scenemodel.Material) bool {
	words := nameWords(m.Name)
	return max(m.Emissive.X, m.Emissive.Y, m.Emissive.Z) > 0 && !slices.Contains(words, "blue") && slices.ContainsFunc(words, func(w string) bool { return skyWords[w] })
}

// skyTexels is the height in texels of a sky's map, which changes only upwards.
const skyTexels = 256

// openSky gives the parts that surface calls Sky a map that fades from the light of their material at the foot to its colour at the top, and keeps the other passes off them.
func openSky(ctx context.Context, b *scenemodel.Built, surface map[*scenemodel.Part]Surface, name func(*scenemodel.Part) string, res *Result) error {
	panes := map[*scenemodel.Part]bool{}
	for p, s := range surface {
		if s == Sky {
			panes[p] = true
			surface[p] = Kept
		}
	}
	if len(panes) == 0 {
		return nil
	}
	if _, err := scenemeshops.ApplyMeshModifiersCtx(ctx, b, scenemesh.MeshProcessOptions{UnwrapUV: true, UVProject: func(p *scenemodel.Part, m render3d.Mesh, world math3d.Mat4) (lightbake.UnwrapResult, bool) {
		if !panes[p] {
			return lightbake.UnwrapResult{}, false
		}
		pos, _, _ := corners(m, world)
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, q := range pos {
			lo, hi = min(lo, q[1]), max(hi, q[1])
		}
		res.note(name(p), Sky, hi-lo)
		uv := make([]math3d.Vec2, len(pos))
		for i, q := range pos {
			uv[i] = math3d.Vec2{X: 0.5, Y: float32((hi - q[1]) / max(1e-6, hi-lo))}
		}
		return lightbake.UnwrapResult{UV2: uv, PerCorner: true}, true
	}}); err != nil {
		return err
	}
	drawn := map[[6]float32]*scenemodel.Texture{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			if !panes[p] || len(p.Mesh.UVs) == 0 {
				continue
			}
			m := &p.Material
			light := m.Emissive
			if max(light.X, light.Y, light.Z) <= 0 {
				// Only Options.As calls it a sky, so its colour is all there is to go by.
				light = math3d.Vec3{X: m.BaseColor.X, Y: m.BaseColor.Y, Z: m.BaseColor.Z}
			}
			strength := max(light.X, light.Y, light.Z, 1e-3)
			low, high := light.Scale(1/strength), math3d.Vec3{X: m.BaseColor.X, Y: m.BaseColor.Y, Z: m.BaseColor.Z}
			key := [6]float32{low.X, low.Y, low.Z, high.X, high.Y, high.Z}
			if drawn[key] == nil {
				drawn[key] = &scenemodel.Texture{Name: "sky", Image: fading(low, high), Sampler: render3d.SamplerLinearClamp(), Mipmaps: true}
			}
			m.EmissiveTexture, m.Emissive = drawn[key], math3d.Vec3{X: strength, Y: strength, Z: strength}
			m.BaseColor, m.Metallic, m.Roughness = math3d.Vec4{W: m.BaseColor.W}, 0, 1
		}
	}
	return nil
}

// fading is a picture that goes from the linear colour high at its top to low at its foot, most of the way in its lower half as a sky does.
func fading(low, high math3d.Vec3) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 4, skyTexels))
	for y := range skyTexels {
		t := 1 - (float64(y)+0.5)/skyTexels
		t = 1 - math.Pow(1-t, 1.7)
		for x := range 4 {
			o := img.PixOffset(x, y)
			for k, c := range [3][2]float32{{low.X, high.X}, {low.Y, high.Y}, {low.Z, high.Z}} {
				// Mixed as the eye sees them, or the brighter of the two would fill the picture.
				a, b := toSRGB(float64(c[0])), toSRGB(float64(c[1]))
				img.Pix[o+k] = uint8(math.Round(255 * min(1, max(0, a+(b-a)*t))))
			}
			img.Pix[o+3] = 255
		}
	}
	return img
}
