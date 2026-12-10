package scene

import (
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	defaultAssetSkyKind          = sceneformat.SkyGradient
	defaultAssetAmbientIntensity = float32(0.3)
)

// BuildEnvironment builds a scenemodel.Environment from doc through NSGo Game's
// scenemodel.Build, so every defaulted field (such as ToneMap.Exposure,
// ToneMap.Operator, sky cubemaps and clear colors) matches what a *.scene.yaml
// file produces and cannot drift when upstream adds fields.
func BuildEnvironment(doc *sceneformat.EnvironmentDoc) (scenemodel.Environment, error) {
	b, err := scenemodel.Build(&sceneformat.SceneDoc{
		Version:     sceneformat.CurrentVersion,
		Environment: doc,
	}, scene3d.NewNode(""), nil)
	if err != nil {
		return scenemodel.Environment{}, err
	}
	return b.Environment, nil
}

// DefaultAssetEnvironmentDoc returns the default environment document shared by
// standalone model imports (ImportModelYAML) and source assets loaded via
// kiln.LoadAsset.
func DefaultAssetEnvironmentDoc() *sceneformat.EnvironmentDoc {
	ambient := defaultAssetAmbientIntensity
	return &sceneformat.EnvironmentDoc{
		Sky:              &sceneformat.SkyDoc{Kind: defaultAssetSkyKind},
		AmbientIntensity: &ambient,
	}
}

// DefaultAssetEnvironment builds DefaultAssetEnvironmentDoc through NSGo Game's
// scene builder so non-scene assets share the same environment defaults as
// scene files and imported models.
func DefaultAssetEnvironment() (scenemodel.Environment, error) {
	return BuildEnvironment(DefaultAssetEnvironmentDoc())
}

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
	if !env.Present && env.ToneMap == (render3d.ToneMapOptions{}) {
		// Hand-built scenes (such as from MergeAssemblyParts or WrapSculptAsScene)
		// start with a zero Environment whose ToneMap.Exposure is 0; seed from
		// NSGo Game's default scene environment so ToneMap and future defaults
		// match a loaded *.scene.yaml.
		if def, err := BuildEnvironment(nil); err == nil {
			env = def
		}
	}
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
