package scene

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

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

// StudioPresets lists all supported studio lighting preset names.
var StudioPresets = []string{
	StudioPreset3Point,
	StudioPresetRembrandt,
	StudioPresetRim,
	StudioPresetProduct,
	StudioPresetOutdoor,
	StudioPresetDramatic,
	StudioPresetFlat,
}

// ParseStudioPreset normalizes and validates a studio lighting preset name.
// Empty string defaults to StudioPreset3Point.
func ParseStudioPreset(s string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(s))
	if p == "" {
		return StudioPreset3Point, nil
	}
	for _, valid := range StudioPresets {
		if p == valid {
			return p, nil
		}
	}
	return "", fmt.Errorf("studio preset %q must be 3-point, rembrandt, rim, product, outdoor, dramatic or flat", s)
}

// StudioOptions configures ApplyStudioLightingWith.
type StudioOptions struct {
	// Preset selects the lighting rig preset (empty defaults to StudioPreset3Point).
	Preset string
	// RotateDeg rotates the entire studio light rig around the world Y axis in degrees.
	RotateDeg float64
}

type studioLightSpec struct {
	name      string
	color     string
	intensity float32
	shadows   bool
	pitch     float32
	yaw       float32
}

type studioRigSpec struct {
	lights       []studioLightSpec
	ambientColor math3d.Vec3
	ambientInt   float32
	// floorAmbient keeps the legacy behavior for 3-point (only raising ambient if below ambientInt).
	floorAmbient bool
	skyColor     math3d.Vec3
	skyClear     core.Color
}

func studioRigFor(preset string) studioRigSpec {
	switch preset {
	case StudioPresetRembrandt:
		return studioRigSpec{
			lights: []studioLightSpec{
				{"_studio_key", "#ffebd2", 3.2, true, -0.78, 0.78},
				{"_studio_fill", "#8aa8d6", 0.35, false, -0.25, -0.95},
				{"_studio_rim", "#ffd8b0", 0.9, false, -0.50, 2.65},
			},
			ambientColor: math3d.Vec3{X: 0.70, Y: 0.78, Z: 0.90},
			ambientInt:   0.10,
			skyColor:     math3d.Vec3{X: 0.018, Y: 0.020, Z: 0.026},
			skyClear:     core.RGB(0x1f222a),
		}
	case StudioPresetRim:
		return studioRigSpec{
			lights: []studioLightSpec{
				{"_studio_rim_left", "#d8ecff", 3.4, true, -0.45, 2.45},
				{"_studio_rim_right", "#ffe4c8", 3.0, false, -0.45, -2.45},
				{"_studio_fill", "#dce6f5", 0.7, false, -0.25, 0.10},
			},
			ambientColor: math3d.Vec3{X: 0.75, Y: 0.80, Z: 0.90},
			ambientInt:   0.12,
			skyColor:     math3d.Vec3{X: 0.014, Y: 0.016, Z: 0.022},
			skyClear:     core.RGB(0x1a1d26),
		}
	case StudioPresetProduct:
		return studioRigSpec{
			lights: []studioLightSpec{
				{"_studio_key_top", "#ffffff", 2.4, true, -1.05, 0.35},
				{"_studio_fill_left", "#f2f6ff", 1.4, false, -0.30, -1.10},
				{"_studio_fill_right", "#fff8f0", 1.3, false, -0.30, 1.20},
				{"_studio_kick_back", "#ffffff", 1.1, false, -0.55, 3.00},
			},
			ambientColor: math3d.Vec3{X: 0.96, Y: 0.97, Z: 0.99},
			ambientInt:   0.38,
			skyColor:     math3d.Vec3{X: 0.18, Y: 0.19, Z: 0.21},
			skyClear:     core.RGB(0x74777d),
		}
	case StudioPresetOutdoor:
		return studioRigSpec{
			lights: []studioLightSpec{
				{"_studio_sun", "#fff6e0", 3.5, true, -0.85, 0.70},
				{"_studio_sky_fill", "#9ec5ff", 0.95, false, -1.20, -1.20},
				{"_studio_ground_bounce", "#c8b498", 0.40, false, 0.55, -0.70},
			},
			ambientColor: math3d.Vec3{X: 0.78, Y: 0.88, Z: 1.0},
			ambientInt:   0.32,
			skyColor:     math3d.Vec3{X: 0.12, Y: 0.24, Z: 0.46},
			skyClear:     core.RGB(0x6188b8),
		}
	case StudioPresetDramatic:
		return studioRigSpec{
			lights: []studioLightSpec{
				{"_studio_key", "#ffdfb8", 3.8, true, -0.42, 1.25},
				{"_studio_rim", "#8ab8ff", 2.2, false, -0.60, -2.20},
			},
			ambientColor: math3d.Vec3{X: 0.55, Y: 0.62, Z: 0.78},
			ambientInt:   0.08,
			skyColor:     math3d.Vec3{X: 0.010, Y: 0.012, Z: 0.018},
			skyClear:     core.RGB(0x151820),
		}
	case StudioPresetFlat:
		return studioRigSpec{
			lights: []studioLightSpec{
				{"_studio_front_left", "#ffffff", 1.2, false, -0.35, 0.78},
				{"_studio_front_right", "#ffffff", 1.2, false, -0.35, -0.78},
				{"_studio_back_left", "#ffffff", 1.0, false, -0.35, 2.36},
				{"_studio_back_right", "#ffffff", 1.0, false, -0.35, -2.36},
			},
			ambientColor: math3d.Vec3{X: 1.0, Y: 1.0, Z: 1.0},
			ambientInt:   0.45,
			skyColor:     math3d.Vec3{X: 0.055, Y: 0.058, Z: 0.064},
			skyClear:     core.RGB(0x41444a),
		}
	default: // StudioPreset3Point
		return studioRigSpec{
			lights: []studioLightSpec{
				{"_studio_key", "#fff4e6", 2.6, true, -0.65, 0.60},
				{"_studio_fill", "#c8dcff", 0.9, false, -0.35, -0.85},
				{"_studio_rim", "#ffe8d0", 1.3, false, -0.55, 2.75},
			},
			ambientColor: math3d.Vec3{X: 0.92, Y: 0.95, Z: 1.0},
			ambientInt:   0.25,
			floorAmbient: true,
			skyColor:     math3d.Vec3{X: 0.032, Y: 0.036, Z: 0.044},
			skyClear:     core.RGB(0x30343c),
		}
	}
}

// ApplyStudioLighting replaces b.Lights with a calibrated three-point lookdev rig (warm key with shadows, cool fill, neutral back rim, at about a quarter of the intensity for a scene drawn all in toon shading) and ensures soft studio ambient fill and backdrop sky when the scene lacks one.
// The returned closure restores b.Lights and b.Environment verbatim.
func ApplyStudioLighting(b *scenemodel.Built) func() {
	return ApplyStudioLightingWith(b, StudioOptions{Preset: StudioPreset3Point})
}

// ApplyStudioLightingWith replaces b.Lights with the selected studio lighting preset rotated around world Y by opts.RotateDeg degrees.
// The returned closure restores b.Lights and b.Environment verbatim.
func ApplyStudioLightingWith(b *scenemodel.Built, opts StudioOptions) func() {
	if b == nil {
		return func() {}
	}
	origLights := b.Lights
	origEnv := b.Environment

	rig := studioRigFor(opts.Preset)
	yawOffset := float32(opts.RotateDeg * math.Pi / 180.0)

	makeDir := func(spec studioLightSpec, scale float32) *scenemodel.Light {
		n := scene3d.NewNode(spec.name)
		n.SetRotation(math3d.QuatFromEuler(spec.pitch, spec.yaw+yawOffset, 0))
		in := spec.intensity * scale
		return &scenemodel.Light{
			Node:   n,
			Object: spec.name,
			Doc: sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     spec.color,
				Intensity: &in,
				Shadows:   spec.shadows,
			},
		}
	}

	// Toon bands map N·L straight to flat colours with no energy-conserving specular to darken them, so a scene drawn all in toon shading takes the rig at about a quarter of the intensity, as kiln import -look toon lights it, and no tone mapping, so its textures keep their painted colours. Kiln's toon materials take the shadow colour's share from the key light alone, so the back rim adds nothing across the front. A scene that also draws PBR surfaces keeps the full rig, which those need.
	toon := allToonShaded(b)
	scale := float32(1)
	if toon {
		scale = 0.27
	}
	lights := make([]*scenemodel.Light, len(rig.lights))
	for i, spec := range rig.lights {
		lights[i] = makeDir(spec, scale)
	}
	b.Lights = lights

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
	if rig.floorAmbient {
		if env.Ambient.Intensity < rig.ambientInt {
			env.Ambient = render3d.AmbientLight{
				Color:     rig.ambientColor,
				Intensity: rig.ambientInt,
			}
		}
	} else {
		env.Ambient = render3d.AmbientLight{
			Color:     rig.ambientColor,
			Intensity: rig.ambientInt,
		}
	}
	if env.SkyKind == "" {
		env.SkyKind = sceneformat.SkyColor
		env.SkyColor = rig.skyColor
		env.SkyClearColor = rig.skyClear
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

// ApplyHDRIOverride replaces b.Environment's sky cubemap and IBL with the equirectangular HDR/EXR file at opts.Path,
// preserving tone mapping, fog, post-processing and other environment fields.
// The returned closure restores b.Environment verbatim.
func ApplyHDRIOverride(b *scenemodel.Built, opts HDRIOptions) (func(), error) {
	if b == nil || strings.TrimSpace(opts.Path) == "" {
		return func() {}, nil
	}
	absPath, err := filepath.Abs(opts.Path)
	if err != nil {
		return nil, fmt.Errorf("hdri %q: %w", opts.Path, err)
	}
	if _, err := os.Stat(absPath); err != nil {
		return nil, fmt.Errorf("hdri %q: %w", opts.Path, err)
	}
	strength := float32(1.0)
	if opts.StrengthSet {
		strength = opts.Strength
	}
	yawRad := float32(opts.RotateDeg * math.Pi / 180.0)
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:     sceneformat.SkyHDR,
				HDR:      filepath.Base(absPath),
				Rotation: [3]float32{0, yawRad, 0},
			},
			IBLIntensity: &strength,
		},
	}
	assets := scenemodel.NewAssets(os.DirFS(filepath.Dir(absPath)))
	builtHDR, err := scenemodel.Build(doc, scene3d.NewNode(""), assets)
	if err != nil {
		return nil, fmt.Errorf("hdri %q: %w", opts.Path, err)
	}

	origEnv := b.Environment
	env := origEnv
	if !env.Present && env.ToneMap == (render3d.ToneMapOptions{}) {
		if def, derr := BuildEnvironment(nil); derr == nil {
			env = def
		}
	}
	env.Present = true
	env.SkyKind = builtHDR.Environment.SkyKind
	env.SkyCubemap = builtHDR.Environment.SkyCubemap
	env.IBLIrradiance = builtHDR.Environment.IBLIrradiance
	env.IBLPrefilter = builtHDR.Environment.IBLPrefilter
	env.IBLIntensity = builtHDR.Environment.IBLIntensity
	b.Environment = env

	return func() {
		b.Environment = origEnv
	}, nil
}

// allToonShaded reports whether b draws a visible lit part and every visible lit part draws with toon shading; unlit parts take no light and do not count.
func allToonShaded(b *scenemodel.Built) bool {
	any := false
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for _, p := range d.Parts {
			if p.Material.Unlit {
				continue
			}
			if p.Material.Shading != scenemodel.MaterialToon {
				return false
			}
			any = true
		}
	}
	return any
}
