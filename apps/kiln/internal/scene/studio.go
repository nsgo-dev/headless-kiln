package scene

import (
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// ApplyStudioLighting replaces b.Lights with a calibrated three-point lookdev rig (warm key with shadows, cool fill, neutral back rim) and ensures soft studio ambient fill and backdrop sky when the scene lacks one.
// The returned closure restores b.Lights and b.Environment verbatim.
func ApplyStudioLighting(b *scenemodel.Built) func() {
	if b == nil {
		return func() {}
	}
	origLights := b.Lights
	origEnv := b.Environment

	makeDir := func(name, color string, intensity float32, shadows bool, pitch, yaw float32) *scenemodel.Light {
		n := scene3d.NewNode(name)
		n.SetRotation(math3d.QuatFromEuler(pitch, yaw, 0))
		in := intensity
		return &scenemodel.Light{
			Node:   n,
			Object: name,
			Doc: sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     color,
				Intensity: &in,
				Shadows:   shadows,
			},
		}
	}

	b.Lights = []*scenemodel.Light{
		makeDir("_studio_key", "#fff4e6", 2.6, true, -0.65, 0.60),
		makeDir("_studio_fill", "#c8dcff", 0.9, false, -0.35, -0.85),
		makeDir("_studio_rim", "#ffe8d0", 1.3, false, -0.55, 2.75),
	}

	env := origEnv
	env.Present = true
	if env.Ambient.Intensity < 0.25 {
		env.Ambient = render3d.AmbientLight{
			Color:     math3d.Vec3{X: 0.92, Y: 0.95, Z: 1.0},
			Intensity: 0.25,
		}
	}
	if env.SkyKind == "" {
		env.SkyKind = sceneformat.SkyColor
		env.SkyColor = math3d.Vec3{X: 0.032, Y: 0.036, Z: 0.044}
		env.SkyClearColor = core.RGB(0x30343c)
	}
	b.Environment = env

	return func() {
		b.Lights = origLights
		b.Environment = origEnv
	}
}
