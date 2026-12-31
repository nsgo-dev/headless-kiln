package scenecore3

import (
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	DefaultAssetSkyKind          = sceneformat.SkyGradient
	DefaultAssetAmbientIntensity = float32(0.3)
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

// Studio lighting preset names.
const (
	StudioPreset3Point    = "3-point"
	StudioPresetRembrandt = "rembrandt"
	StudioPresetRim       = "rim"
	StudioPresetProduct   = "product"
	StudioPresetOutdoor   = "outdoor"
	StudioPresetDramatic  = "dramatic"
	StudioPresetFlat      = "flat"
)

// StudioOptions configures ApplyStudioLightingWith.
type StudioOptions struct {
	// Preset selects the lighting rig preset (empty defaults to StudioPreset3Point).
	Preset string
	// RotateDeg rotates the entire studio light rig around the world Y axis in degrees.
	RotateDeg float64
	// Softbox surrounds the model with NSGo Game's studio room of softboxes, which metal and gloss reflect, and shows the rig's mid-grey StageClear behind it instead of the darker SkyClear. The directional lights dim by as much as the room adds. A toon scene takes the lights alone.
	Softbox bool
}

type StudioLightSpec struct {
	Name      string `json:"-" yaml:"-" xml:"-"`
	Color     string `json:"-" yaml:"-" xml:"-"`
	Intensity float32
	Shadows   bool
	Pitch     float32 `json:"-" yaml:"-" xml:"-"`
	Yaw       float32 `json:"-" yaml:"-" xml:"-"`
	// Beside is how many times as bright the light burns beside the softbox room of StudioOptions.Softbox, which dims it, so that it still models the shape; 0 is once.
	Beside float32 `json:"-" yaml:"-" xml:"-"`
}

// HDRIOptions configures ApplyHDRIOverride.
type HDRIOptions struct {
	// Path is a filesystem path to an equirectangular Radiance .hdr or OpenEXR .exr environment map.
	Path string
	// RotateDeg rotates the HDRI sky and IBL around the world Y axis in degrees.
	RotateDeg float64
	// Strength is the IBL intensity multiplier when StrengthSet is true (defaults to 1.0).
	Strength    float32
	StrengthSet bool
}
