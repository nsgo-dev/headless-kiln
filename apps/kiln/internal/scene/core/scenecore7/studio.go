package scenecore7

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ApplyStudioLightingWith replaces b.Lights with the selected studio lighting preset rotated around world Y by opts.RotateDeg degrees.
// The returned closure restores b.Lights and b.Environment verbatim.
func ApplyStudioLightingWith(b *scenemodel.Built, opts scenecore3.StudioOptions) func() {
	if b == nil {
		return func() {}
	}
	origLights := b.Lights
	origEnv := b.Environment

	rig := scenecore6.StudioRigFor(opts.Preset)
	yawOffset := float32(opts.RotateDeg * math.Pi / 180.0)

	makeDir := func(spec scenecore3.StudioLightSpec, scale float32) *scenemodel.Light {
		n := scene3d.NewNode(spec.Name)
		n.SetRotation(math3d.QuatFromEuler(spec.Pitch, spec.Yaw+yawOffset, 0))
		in := spec.Intensity * scale
		return &scenemodel.Light{
			Node:   n,
			Object: spec.Name,
			Doc: sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     spec.Color,
				Intensity: &in,
				Shadows:   spec.Shadows,
			},
		}
	}

	// Toon bands map N·L straight to flat colours with no energy-conserving specular to darken them, so a scene drawn all in toon shading takes the rig at about a quarter of the intensity, as kiln import -look toon lights it, and no tone mapping, so its textures keep their painted colours. Kiln's toon materials take the shadow colour's share from the key light alone, so the back rim adds nothing across the front. A scene that also draws PBR surfaces keeps the full rig, which those need.
	toon := scenecore5.AllToonShaded(b)
	scale := float32(1)
	if toon {
		scale = 0.27
	}
	lights := make([]*scenemodel.Light, len(rig.Lights))
	for i, spec := range rig.Lights {
		lights[i] = makeDir(spec, scale)
	}
	b.Lights = lights

	env := origEnv
	if !env.Present && env.ToneMap == (render3d.ToneMapOptions{}) {
		// Hand-built scenes (such as from MergeAssemblyParts or WrapSculptAsScene)
		// start with a zero Environment whose ToneMap.Exposure is 0; seed from
		// NSGo Game's default scene environment so ToneMap and future defaults
		// match a loaded *.scene.yaml.
		if def, err := scenecore3.BuildEnvironment(nil); err == nil {
			env = def
		}
	}
	env.Present = true
	if rig.FloorAmbient {
		if env.Ambient.Intensity < rig.AmbientInt {
			env.Ambient = render3d.AmbientLight{
				Color:     rig.AmbientColor,
				Intensity: rig.AmbientInt,
			}
		}
	} else {
		env.Ambient = render3d.AmbientLight{
			Color:     rig.AmbientColor,
			Intensity: rig.AmbientInt,
		}
	}
	if env.SkyKind == "" {
		env.SkyKind = sceneformat.SkyColor
		env.SkyColor = rig.SkyColor
		env.SkyClearColor = rig.SkyClear
	}
	if toon {
		env.ToneMap.Operator = render3d.ToneMapNone
	}
	b.Environment = env

	return func() {
		b.Lights = origLights
		b.Environment = origEnv
	}
}
