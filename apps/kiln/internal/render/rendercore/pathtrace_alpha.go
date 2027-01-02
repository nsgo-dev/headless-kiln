package rendercore

import (
	"fmt"
	"image"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TraceTransparent recovers straight linear color and coverage from two identically sampled exposures. RenderCamera returns RGB only. With lighting fixed, white minus black is the fraction of the camera ray reaching the backdrop, including partial edge pixels. finish, when it is not nil, replaces the picture before its color is divided by that coverage.
func TraceTransparent(t *Tracer, b *scenemodel.Built, cam *scene3d.Camera, opts lightbake.CameraRenderOptions, finish FinishFunc) (*lightbake.CameraImage, *image.Alpha, error) {
	studio := *b
	env := &studio.Environment
	if env.Present && env.Doc.Sky != nil && env.IBLIntensity > 0 {
		if env.SkyKind != sceneformat.SkyColor {
			return nil, nil, fmt.Errorf("transparent path tracing needs a solid sky or iblIntensity: 0 to keep lighting independent of the backdrop")
		}
		// A uniform sky contributes the same radiance along every escaped secondary ray.
		env.Ambient.Color = env.Ambient.Color.Scale(env.Ambient.Intensity).Add(env.SkyColor.Scale(env.IBLIntensity))
		env.Ambient.Intensity = 1
	}
	if !env.Present {
		env.Ambient.Intensity = 0
	}
	env.Present = true
	env.IBLIntensity = 0
	env.Doc.Sky = &sceneformat.SkyDoc{Kind: sceneformat.SkyColor}
	env.SkyKind = sceneformat.SkyColor
	env.SkyColor = math3d.Vec3{}
	black, err := t.Render(&studio, cam, opts)
	if err != nil {
		return nil, nil, err
	}
	// Matching sample prefixes keep noise in the foreground from leaking into the alpha difference.
	opts.AdaptiveError = 0
	opts.SamplePlan = black.SamplePlan
	opts.Passes = 0
	env.SkyColor = math3d.Vec3One()
	white, err := t.Render(&studio, cam, opts)
	if err != nil {
		return nil, nil, err
	}
	if white.FallbackReason != "" {
		black.FallbackReason, black.Fallback = white.FallbackReason, white.Fallback
	}
	black.HardwareReadbacks += white.HardwareReadbacks
	black.HardwareLightSamples += white.HardwareLightSamples
	alpha := image.NewAlpha(image.Rect(0, 0, black.Width, black.Height))
	covered := make([]float32, len(black.Pix))
	for i, c := range black.Pix {
		diff := white.Pix[i].Sub(c)
		covered[i] = min(1, max(0, 1-(diff.X+diff.Y+diff.Z)/3))
	}
	if finish != nil {
		if black, err = finish(black); err != nil {
			return nil, nil, err
		}
	}
	for i, c := range black.Pix {
		a := covered[i]
		alpha.Pix[i] = uint8(255*a + .5)
		if alpha.Pix[i] == 0 {
			black.Pix[i] = math3d.Vec3{}
		} else if a < 1 {
			black.Pix[i] = c.Scale(1 / a)
		}
	}
	return black, alpha, nil
}
