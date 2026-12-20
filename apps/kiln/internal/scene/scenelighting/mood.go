package scenelighting

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// MoodLightSpec describes one calibrated directional light in a mood preset.
type MoodLightSpec struct {
	ID                string                `json:"id"`
	Role              string                `json:"role"`
	Kind              sceneformat.LightKind `json:"kind"`
	Color             string                `json:"color"`
	Intensity         float32               `json:"intensity"`
	Position          [3]float32            `json:"position"`
	Rotation          [3]float32            `json:"rotation"`
	Shadows           bool                  `json:"shadows,omitempty"`
	ShadowMaxDistance float32               `json:"shadowMaxDistance,omitempty"`
	ShadowSoftness    float32               `json:"shadowSoftness,omitempty"`
}

// MoodSkySpec describes the sky backdrop of a mood preset.
type MoodSkySpec struct {
	Kind    sceneformat.SkyKind `json:"kind"`
	Zenith  string              `json:"zenith,omitempty"`
	Horizon string              `json:"horizon,omitempty"`
	Ground  string              `json:"ground,omitempty"`
}

// MoodFogSpec describes distance and height fog parameters of a mood preset.
type MoodFogSpec struct {
	Mode          sceneformat.FogMode `json:"mode"`
	Color         string              `json:"color"`
	Start         float32             `json:"start,omitempty"`
	End           float32             `json:"end,omitempty"`
	Density       float32             `json:"density,omitempty"`
	MaxOpacity    float32             `json:"maxOpacity,omitempty"`
	HeightEnabled bool                `json:"heightEnabled,omitempty"`
	HeightBase    float32             `json:"heightBase,omitempty"`
	HeightFalloff float32             `json:"heightFalloff,omitempty"`
	HeightDensity float32             `json:"heightDensity,omitempty"`
}

// MoodLookSpec describes tone mapping, exposure and color-grading adjustments of a mood preset.
type MoodLookSpec struct {
	Tonemapping sceneformat.TonemapMode `json:"tonemapping"`
	Exposure    float32                 `json:"exposure"`
	Brightness  float32                 `json:"brightness"`
	Contrast    float32                 `json:"contrast"`
	Saturation  float32                 `json:"saturation"`
}

// MoodPreset is a calibrated game-environment atmosphere, lighting and color-management preset.
type MoodPreset struct {
	Name             string          `json:"name"`
	Summary          string          `json:"summary"`
	Sky              MoodSkySpec     `json:"sky"`
	AmbientColor     string          `json:"ambientColor"`
	AmbientIntensity float32         `json:"ambientIntensity"`
	IBLIntensity     float32         `json:"iblIntensity"`
	Fog              MoodFogSpec     `json:"fog"`
	Look             MoodLookSpec    `json:"look"`
	Lights           []MoodLightSpec `json:"lights"`
	Post             MoodPostSpec    `json:"post"`
}

// MoodOptions configures ApplyMood multipliers and the post-processing profile. Post is a MoodPostNames level: empty or none keeps the scene's post-processing as it is, preset writes the preset's profile and subtle and strong scale it. LUT is the slash-separated path from the project root the scene names for the profile's colour grade; ApplyMood only names it, and the caller writes MoodPostLUT's bytes there.
type MoodOptions struct {
	// Intensity multiplies preset light, ambient and IBL intensities. Zero turns lighting off; negative is invalid.
	Intensity float64
	// Fog multiplies preset fog strength (density for exp/exp2, inverse distance for linear). Zero disables fog; negative is invalid.
	Fog  float64
	Post string
	LUT  string
}

// DefaultMoodOptions returns neutral 1.0 multipliers for ApplyMood.
func DefaultMoodOptions() MoodOptions {
	return MoodOptions{Intensity: 1, Fog: 1}
}

// MoodApplyReport summarizes the changes ApplyMood made to a SceneDoc.
type MoodApplyReport struct {
	Preset          string   `json:"preset"`
	IntensityScale  float64  `json:"intensityScale"`
	FogScale        float64  `json:"fogScale"`
	LightsReplaced  int      `json:"lightsReplaced"`
	LightsAdded     []string `json:"lightsAdded"`
	TargetLayer     string   `json:"targetLayer"`
	FogMode         string   `json:"fogMode"`
	Tonemapping     string   `json:"tonemapping"`
	Exposure        float32  `json:"exposure"`
	VersionUpgraded bool     `json:"versionUpgraded,omitempty"`
	Post            string   `json:"post,omitempty"`
	PostFields      []string `json:"postFields,omitempty"`
	LUT             string   `json:"lut,omitempty"`
}

// moodPresets holds the built-in calibrated game-environment presets in canonical display order.
var moodPresets = []MoodPreset{
	{
		Name:    "dungeon",
		Summary: "Dim warm torch key, cool blue shadow fill, dense cave fog and moody low exposure",
		Sky: MoodSkySpec{
			Kind:    sceneformat.SkyGradient,
			Zenith:  "#080a0f",
			Horizon: "#141820",
			Ground:  "#070608",
		},
		AmbientColor:     "#223048",
		AmbientIntensity: 0.22,
		IBLIntensity:     0.25,
		Fog: MoodFogSpec{
			Mode:          sceneformat.FogExp2,
			Color:         "#161a24",
			Density:       0.065,
			MaxOpacity:    0.92,
			HeightEnabled: true,
			HeightBase:    0.0,
			HeightFalloff: 0.35,
			HeightDensity: 0.035,
		},
		Look: MoodLookSpec{
			Tonemapping: sceneformat.TonemapACES,
			Exposure:    0.78,
			Brightness:  0.96,
			Contrast:    1.12,
			Saturation:  0.92,
		},
		Lights: []MoodLightSpec{
			{
				ID:                "mood_key",
				Role:              "key",
				Kind:              sceneformat.LightDirectional,
				Color:             "#ff9d4a",
				Intensity:         1.85,
				Position:          [3]float32{-2.2, 3.6, 2.4},
				Rotation:          [3]float32{-0.68, -0.58, 0},
				Shadows:           true,
				ShadowMaxDistance: 18,
				ShadowSoftness:    1.6,
			},
			{
				ID:        "mood_fill",
				Role:      "fill",
				Kind:      sceneformat.LightDirectional,
				Color:     "#4a6fa5",
				Intensity: 0.55,
				Position:  [3]float32{2.6, 1.8, 1.6},
				Rotation:  [3]float32{-0.32, 0.85, 0},
			},
			{
				ID:        "mood_rim",
				Role:      "rim",
				Kind:      sceneformat.LightDirectional,
				Color:     "#6d84b0",
				Intensity: 0.65,
				Position:  [3]float32{1.2, 2.8, -2.8},
				Rotation:  [3]float32{-0.52, 2.65, 0},
			},
		},
	},
	{
		Name:    "forest",
		Summary: "Dappled golden-green sun key, soft sky bounce fill, misty forest fog and balanced exposure",
		Sky: MoodSkySpec{
			Kind:    sceneformat.SkyGradient,
			Zenith:  "#3b6fa0",
			Horizon: "#9ec2b8",
			Ground:  "#263522",
		},
		AmbientColor:     "#6e8c72",
		AmbientIntensity: 0.42,
		IBLIntensity:     0.65,
		Fog: MoodFogSpec{
			Mode:          sceneformat.FogExp,
			Color:         "#9db8a8",
			Density:       0.018,
			MaxOpacity:    0.65,
			HeightEnabled: true,
			HeightBase:    0.5,
			HeightFalloff: 0.25,
			HeightDensity: 0.014,
		},
		Look: MoodLookSpec{
			Tonemapping: sceneformat.TonemapACES,
			Exposure:    1.02,
			Brightness:  1.0,
			Contrast:    1.04,
			Saturation:  1.06,
		},
		Lights: []MoodLightSpec{
			{
				ID:                "mood_key",
				Role:              "key",
				Kind:              sceneformat.LightDirectional,
				Color:             "#f5eab8",
				Intensity:         2.85,
				Position:          [3]float32{3.4, 5.2, 2.6},
				Rotation:          [3]float32{-0.82, 0.62, 0},
				Shadows:           true,
				ShadowMaxDistance: 32,
				ShadowSoftness:    1.4,
			},
			{
				ID:        "mood_fill",
				Role:      "fill",
				Kind:      sceneformat.LightDirectional,
				Color:     "#88b8d4",
				Intensity: 0.95,
				Position:  [3]float32{-3.0, 2.8, 1.8},
				Rotation:  [3]float32{-0.45, -0.88, 0},
			},
			{
				ID:        "mood_rim",
				Role:      "rim",
				Kind:      sceneformat.LightDirectional,
				Color:     "#a4c88c",
				Intensity: 0.85,
				Position:  [3]float32{-1.6, 2.4, -3.2},
				Rotation:  [3]float32{-0.48, -2.58, 0},
			},
		},
	},
	{
		Name:    "desert",
		Summary: "Harsh high-angle warm sun, sand-bounce warm fill, dusty amber haze and bright HDR exposure",
		Sky: MoodSkySpec{
			Kind:    sceneformat.SkyGradient,
			Zenith:  "#2864a8",
			Horizon: "#e5c898",
			Ground:  "#b58952",
		},
		AmbientColor:     "#d8b688",
		AmbientIntensity: 0.46,
		IBLIntensity:     0.75,
		Fog: MoodFogSpec{
			Mode:          sceneformat.FogLinear,
			Color:         "#d9b98b",
			Start:         18.0,
			End:           95.0,
			MaxOpacity:    0.78,
			HeightEnabled: true,
			HeightBase:    0.0,
			HeightFalloff: 0.18,
			HeightDensity: 0.008,
		},
		Look: MoodLookSpec{
			Tonemapping: sceneformat.TonemapAgX,
			Exposure:    1.18,
			Brightness:  1.02,
			Contrast:    1.10,
			Saturation:  1.08,
		},
		Lights: []MoodLightSpec{
			{
				ID:                "mood_key",
				Role:              "key",
				Kind:              sceneformat.LightDirectional,
				Color:             "#fff1cf",
				Intensity:         4.20,
				Position:          [3]float32{1.8, 6.8, 1.6},
				Rotation:          [3]float32{-1.18, 0.42, 0},
				Shadows:           true,
				ShadowMaxDistance: 45,
				ShadowSoftness:    0.9,
			},
			{
				ID:        "mood_fill",
				Role:      "fill",
				Kind:      sceneformat.LightDirectional,
				Color:     "#e0a868",
				Intensity: 1.25,
				Position:  [3]float32{-2.6, 0.8, 2.2},
				Rotation:  [3]float32{0.22, -0.78, 0},
			},
			{
				ID:        "mood_rim",
				Role:      "rim",
				Kind:      sceneformat.LightDirectional,
				Color:     "#ffdfa8",
				Intensity: 1.10,
				Position:  [3]float32{-1.4, 3.6, -2.8},
				Rotation:  [3]float32{-0.64, -2.62, 0},
			},
		},
	},
	{
		Name:    "cyberpunk",
		Summary: "Cyan neon key and magenta rim lights, deep indigo ambient, thick neon night fog and punchy contrast",
		Sky: MoodSkySpec{
			Kind:    sceneformat.SkyGradient,
			Zenith:  "#09061a",
			Horizon: "#251242",
			Ground:  "#0d0a1a",
		},
		AmbientColor:     "#241b4e",
		AmbientIntensity: 0.30,
		IBLIntensity:     0.40,
		Fog: MoodFogSpec{
			Mode:          sceneformat.FogExp2,
			Color:         "#24143e",
			Density:       0.048,
			MaxOpacity:    0.88,
			HeightEnabled: true,
			HeightBase:    0.2,
			HeightFalloff: 0.30,
			HeightDensity: 0.028,
		},
		Look: MoodLookSpec{
			Tonemapping: sceneformat.TonemapACES,
			Exposure:    1.06,
			Brightness:  1.0,
			Contrast:    1.22,
			Saturation:  1.24,
		},
		Lights: []MoodLightSpec{
			{
				ID:                "mood_key",
				Role:              "key",
				Kind:              sceneformat.LightDirectional,
				Color:             "#3cf0ff",
				Intensity:         2.65,
				Position:          [3]float32{-2.8, 4.2, 3.0},
				Rotation:          [3]float32{-0.64, -0.68, 0},
				Shadows:           true,
				ShadowMaxDistance: 25,
				ShadowSoftness:    1.2,
			},
			{
				ID:        "mood_fill",
				Role:      "fill",
				Kind:      sceneformat.LightDirectional,
				Color:     "#6a44cc",
				Intensity: 0.90,
				Position:  [3]float32{2.8, 1.6, 2.2},
				Rotation:  [3]float32{-0.28, 0.78, 0},
			},
			{
				ID:        "mood_rim",
				Role:      "rim",
				Kind:      sceneformat.LightDirectional,
				Color:     "#ff2eb8",
				Intensity: 2.35,
				Position:  [3]float32{2.2, 3.2, -3.0},
				Rotation:  [3]float32{-0.56, 2.42, 0},
			},
		},
	},
	{
		Name:    "snow",
		Summary: "Crisp high-key cool sun, bright ice-blue ambient fill and frosty whiteout distance fog",
		Sky: MoodSkySpec{
			Kind:    sceneformat.SkyGradient,
			Zenith:  "#7ba4cc",
			Horizon: "#dce8f2",
			Ground:  "#cad6e0",
		},
		AmbientColor:     "#bdd6ee",
		AmbientIntensity: 0.62,
		IBLIntensity:     0.85,
		Fog: MoodFogSpec{
			Mode:          sceneformat.FogExp,
			Color:         "#d8e4ee",
			Density:       0.026,
			MaxOpacity:    0.86,
			HeightEnabled: true,
			HeightBase:    0.0,
			HeightFalloff: 0.20,
			HeightDensity: 0.012,
		},
		Look: MoodLookSpec{
			Tonemapping: sceneformat.TonemapAgX,
			Exposure:    1.14,
			Brightness:  1.04,
			Contrast:    0.98,
			Saturation:  0.88,
		},
		Lights: []MoodLightSpec{
			{
				ID:                "mood_key",
				Role:              "key",
				Kind:              sceneformat.LightDirectional,
				Color:             "#eef6ff",
				Intensity:         3.15,
				Position:          [3]float32{2.6, 5.4, 3.0},
				Rotation:          [3]float32{-0.86, 0.52, 0},
				Shadows:           true,
				ShadowMaxDistance: 36,
				ShadowSoftness:    1.3,
			},
			{
				ID:        "mood_fill",
				Role:      "fill",
				Kind:      sceneformat.LightDirectional,
				Color:     "#9ec4e8",
				Intensity: 1.35,
				Position:  [3]float32{-3.0, 2.2, 2.0},
				Rotation:  [3]float32{-0.36, -0.84, 0},
			},
			{
				ID:        "mood_rim",
				Role:      "rim",
				Kind:      sceneformat.LightDirectional,
				Color:     "#d6ecff",
				Intensity: 1.15,
				Position:  [3]float32{-1.5, 3.0, -3.2},
				Rotation:  [3]float32{-0.54, -2.65, 0},
			},
		},
	},
	{
		Name:    "sunset",
		Summary: "Low-angle golden-orange sun, purple-blue twilight fill and warm atmospheric haze",
		Sky: MoodSkySpec{
			Kind:    sceneformat.SkyGradient,
			Zenith:  "#2b3464",
			Horizon: "#f28c4b",
			Ground:  "#3b242c",
		},
		AmbientColor:     "#6e5880",
		AmbientIntensity: 0.38,
		IBLIntensity:     0.60,
		Fog: MoodFogSpec{
			Mode:          sceneformat.FogLinear,
			Color:         "#d87e52",
			Start:         12.0,
			End:           75.0,
			MaxOpacity:    0.76,
			HeightEnabled: true,
			HeightBase:    0.0,
			HeightFalloff: 0.22,
			HeightDensity: 0.012,
		},
		Look: MoodLookSpec{
			Tonemapping: sceneformat.TonemapACES,
			Exposure:    1.05,
			Brightness:  1.0,
			Contrast:    1.10,
			Saturation:  1.14,
		},
		Lights: []MoodLightSpec{
			{
				ID:                "mood_key",
				Role:              "key",
				Kind:              sceneformat.LightDirectional,
				Color:             "#ff9642",
				Intensity:         3.40,
				Position:          [3]float32{-4.2, 2.1, 2.4},
				Rotation:          [3]float32{-0.32, -0.98, 0},
				Shadows:           true,
				ShadowMaxDistance: 40,
				ShadowSoftness:    1.5,
			},
			{
				ID:        "mood_fill",
				Role:      "fill",
				Kind:      sceneformat.LightDirectional,
				Color:     "#6a72b8",
				Intensity: 0.95,
				Position:  [3]float32{3.4, 3.0, 1.8},
				Rotation:  [3]float32{-0.52, 0.92, 0},
			},
			{
				ID:        "mood_rim",
				Role:      "rim",
				Kind:      sceneformat.LightDirectional,
				Color:     "#ffb46e",
				Intensity: 1.45,
				Position:  [3]float32{1.8, 2.2, -3.4},
				Rotation:  [3]float32{-0.38, 2.52, 0},
			},
		},
	},
	{
		Name:    "horror",
		Summary: "Cold pale moonlight key, near-black ambient and heavy desaturated claustrophobic fog",
		Sky: MoodSkySpec{
			Kind:    sceneformat.SkyGradient,
			Zenith:  "#05070a",
			Horizon: "#14191f",
			Ground:  "#050607",
		},
		AmbientColor:     "#161e26",
		AmbientIntensity: 0.12,
		IBLIntensity:     0.14,
		Fog: MoodFogSpec{
			Mode:          sceneformat.FogExp2,
			Color:         "#161c22",
			Density:       0.088,
			MaxOpacity:    0.96,
			HeightEnabled: true,
			HeightBase:    0.0,
			HeightFalloff: 0.40,
			HeightDensity: 0.048,
		},
		Look: MoodLookSpec{
			Tonemapping: sceneformat.TonemapACES,
			Exposure:    0.72,
			Brightness:  0.92,
			Contrast:    1.18,
			Saturation:  0.58,
		},
		Lights: []MoodLightSpec{
			{
				ID:                "mood_key",
				Role:              "key",
				Kind:              sceneformat.LightDirectional,
				Color:             "#b8cee0",
				Intensity:         1.55,
				Position:          [3]float32{-2.0, 4.6, 2.2},
				Rotation:          [3]float32{-0.84, -0.62, 0},
				Shadows:           true,
				ShadowMaxDistance: 16,
				ShadowSoftness:    1.8,
			},
			{
				ID:        "mood_fill",
				Role:      "fill",
				Kind:      sceneformat.LightDirectional,
				Color:     "#2b3946",
				Intensity: 0.32,
				Position:  [3]float32{2.6, 1.6, 1.8},
				Rotation:  [3]float32{-0.30, 0.86, 0},
			},
			{
				ID:        "mood_rim",
				Role:      "rim",
				Kind:      sceneformat.LightDirectional,
				Color:     "#7e98ad",
				Intensity: 0.78,
				Position:  [3]float32{1.4, 2.8, -2.6},
				Rotation:  [3]float32{-0.54, 2.60, 0},
			},
		},
	},
}

// MoodPresets returns a defensive copy of all built-in atmosphere presets in canonical order.
func MoodPresets() []MoodPreset {
	out := make([]MoodPreset, len(moodPresets))
	for i, p := range moodPresets {
		p.Lights = append([]MoodLightSpec(nil), p.Lights...)
		p.Post = moodPostProfiles[p.Name]
		out[i] = p
	}
	return out
}

// MoodPresetNames returns the canonical names of all built-in mood presets.
func MoodPresetNames() []string {
	names := make([]string, len(moodPresets))
	for i, p := range moodPresets {
		names[i] = p.Name
	}
	return names
}

// LookupMoodPreset looks up a built-in mood preset by name (case-insensitive).
func LookupMoodPreset(name string) (MoodPreset, error) {
	norm := strings.ToLower(strings.TrimSpace(name))
	for _, p := range moodPresets {
		if p.Name == norm {
			p.Lights = append([]MoodLightSpec(nil), p.Lights...)
			p.Post = moodPostProfiles[p.Name]
			return p, nil
		}
	}
	return MoodPreset{}, fmt.Errorf("unknown mood preset %q (want one of: %s)", name, strings.Join(MoodPresetNames(), ", "))
}

// ApplyMood applies a calibrated atmosphere, lighting and look preset to doc in place while
// preserving all existing meshes, models, materials, cameras, transforms, practical local lights
// and non-atmosphere metadata. It returns a summary report and validates the resulting document.
func ApplyMood(doc *sceneformat.SceneDoc, presetName string, opts MoodOptions) (MoodApplyReport, error) {
	if doc == nil {
		return MoodApplyReport{}, fmt.Errorf("scene document is nil")
	}
	if math.IsNaN(opts.Intensity) || math.IsInf(opts.Intensity, 0) || opts.Intensity < 0 {
		return MoodApplyReport{}, fmt.Errorf("intensity multiplier must be finite and >= 0, got %v", opts.Intensity)
	}
	if math.IsNaN(opts.Fog) || math.IsInf(opts.Fog, 0) || opts.Fog < 0 {
		return MoodApplyReport{}, fmt.Errorf("fog multiplier must be finite and >= 0, got %v", opts.Fog)
	}

	preset, err := LookupMoodPreset(presetName)
	if err != nil {
		return MoodApplyReport{}, err
	}
	postName, postScale, err := lookupMoodPost(opts.Post)
	if err != nil {
		return MoodApplyReport{}, err
	}

	report := MoodApplyReport{
		Preset:         preset.Name,
		IntensityScale: opts.Intensity,
		FogScale:       opts.Fog,
		Tonemapping:    string(preset.Look.Tonemapping),
		Exposure:       preset.Look.Exposure,
	}

	if doc.Version < sceneformat.CurrentVersion {
		doc.Version = sceneformat.CurrentVersion
		report.VersionUpgraded = true
	}

	// Update environment while preserving unrelated post-processing settings (SSAO, SSR, Glow, Antialiasing, Lens, ScreenEffects, AutoExposure); a post level other than none then writes the fields its profile owns.
	env := doc.Environment
	if env == nil {
		env = &sceneformat.EnvironmentDoc{}
		doc.Environment = env
	}

	env.Sky = &sceneformat.SkyDoc{
		Kind:    preset.Sky.Kind,
		Zenith:  preset.Sky.Zenith,
		Horizon: preset.Sky.Horizon,
		Ground:  preset.Sky.Ground,
	}
	env.AmbientColor = preset.AmbientColor
	ambInt := roundFloat32(float64(preset.AmbientIntensity) * opts.Intensity)
	env.AmbientIntensity = &ambInt
	iblInt := roundFloat32(float64(preset.IBLIntensity) * opts.Intensity)
	env.IBLIntensity = &iblInt

	env.Fog = buildMoodFog(preset.Fog, opts.Fog)
	report.FogMode = string(env.Fog.Mode)

	env.Tonemapping = preset.Look.Tonemapping
	expVal := roundFloat32(float64(preset.Look.Exposure))
	env.Exposure = &expVal

	var prevLUT string
	var prevLUTStrength *float32
	if env.Adjustments != nil {
		prevLUT = env.Adjustments.LUT
		if env.Adjustments.LUTStrength != nil {
			v := *env.Adjustments.LUTStrength
			prevLUTStrength = &v
		}
	}
	env.Adjustments = &sceneformat.ColorAdjustDoc{
		Brightness:  preset.Look.Brightness,
		Contrast:    preset.Look.Contrast,
		Saturation:  preset.Look.Saturation,
		LUT:         prevLUT,
		LUTStrength: prevLUTStrength,
	}
	if postScale > 0 {
		fields, err := applyMoodPost(env, preset.Name, preset.Post, postScale, opts.LUT)
		if err != nil {
			return MoodApplyReport{}, err
		}
		report.Post, report.PostFields = postName, fields
		if preset.Post.Tint > 0 {
			report.LUT = opts.LUT
		}
	}

	// Ensure at least one layer exists.
	if len(doc.Layers) == 0 {
		doc.Layers = []sceneformat.LayerDoc{{Name: "main"}}
	}

	// Remove standalone directional lights (and any previously managed mood_* lights) while keeping
	// all meshes, models, cameras, hierarchies and practical point/spot/area lights untouched.
	targetLayerIdx := 0
	foundLightLayer := false
	for li := range doc.Layers {
		kept := make([]sceneformat.ObjectDoc, 0, len(doc.Layers[li].Objects))
		for _, obj := range doc.Layers[li].Objects {
			if isReplaceableMoodLight(obj) {
				if !foundLightLayer {
					targetLayerIdx = li
					foundLightLayer = true
				}
				report.LightsReplaced++
				continue
			}
			kept = append(kept, obj)
		}
		doc.Layers[li].Objects = kept
	}

	// Collect all remaining object IDs across the scene so newly added mood lights never collide.
	usedIDs := map[string]bool{}
	scenefbx.WalkDoc(doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
		usedIDs[o.ID] = true
	})

	newLights := make([]sceneformat.ObjectDoc, 0, len(preset.Lights))
	for _, spec := range preset.Lights {
		id := uniqueMoodID(spec.ID, usedIDs)
		usedIDs[id] = true
		intensity := roundFloat32(float64(spec.Intensity) * opts.Intensity)
		lightDoc := &sceneformat.LightDoc{
			Kind:      spec.Kind,
			Color:     spec.Color,
			Intensity: &intensity,
			Shadows:   spec.Shadows,
		}
		if spec.Shadows && (spec.ShadowMaxDistance > 0 || spec.ShadowSoftness > 0) {
			lightDoc.Shadow = sceneformat.ShadowSettings{
				MaxDistance: spec.ShadowMaxDistance,
				Softness:    spec.ShadowSoftness,
			}
		}
		newLights = append(newLights, sceneformat.ObjectDoc{
			ID:    id,
			X:     spec.Position[0],
			Y:     spec.Position[1],
			PosZ:  spec.Position[2],
			RotX:  spec.Rotation[0],
			RotY:  spec.Rotation[1],
			RotZ:  spec.Rotation[2],
			Light: lightDoc,
		})
		report.LightsAdded = append(report.LightsAdded, id)
	}

	// Insert mood lights right after leading cameras (or at the front) in the target layer for readability.
	objs := doc.Layers[targetLayerIdx].Objects
	insertAt := 0
	for insertAt < len(objs) && objs[insertAt].Camera != nil && objs[insertAt].Mesh == "" && objs[insertAt].Model == "" {
		insertAt++
	}
	merged := make([]sceneformat.ObjectDoc, 0, len(objs)+len(newLights))
	merged = append(merged, objs[:insertAt]...)
	merged = append(merged, newLights...)
	merged = append(merged, objs[insertAt:]...)
	doc.Layers[targetLayerIdx].Objects = merged
	report.TargetLayer = doc.Layers[targetLayerIdx].Name

	if err := sceneformat.Validate(doc); err != nil {
		return MoodApplyReport{}, fmt.Errorf("validate mood scene: %w", err)
	}
	return report, nil
}

// buildMoodFog converts a MoodFogSpec into a validated FogDoc scaled by fogMult.
func buildMoodFog(spec MoodFogSpec, fogMult float64) *sceneformat.FogDoc {
	if fogMult == 0 || spec.Mode == "" || spec.Mode == sceneformat.FogOff {
		return &sceneformat.FogDoc{Mode: sceneformat.FogOff}
	}

	fog := &sceneformat.FogDoc{
		Mode:  spec.Mode,
		Color: spec.Color,
	}
	if spec.MaxOpacity > 0 {
		op := spec.MaxOpacity
		if op > 1 {
			op = 1
		}
		fog.MaxOpacity = &op
	}

	switch spec.Mode {
	case sceneformat.FogLinear:
		start := roundFloat32(float64(spec.Start) / fogMult)
		end := roundFloat32(float64(spec.End) / fogMult)
		if end <= start {
			end = start + 1
		}
		fog.Start = start
		fog.End = end
	case sceneformat.FogExp, sceneformat.FogExp2:
		fog.Density = roundFloat32(float64(spec.Density) * fogMult)
	}

	if spec.HeightEnabled {
		fog.HeightEnabled = true
		fog.HeightBase = spec.HeightBase
		fog.HeightFalloff = spec.HeightFalloff
		fog.HeightDensity = roundFloat32(float64(spec.HeightDensity) * fogMult)
	}
	return fog
}

// isReplaceableMoodLight reports whether obj is a standalone top-level directional light
// that should be replaced when applying a mood preset. Objects with geometry, cameras,
// children, or practical point/spot/area lights are preserved.
func isReplaceableMoodLight(obj sceneformat.ObjectDoc) bool {
	if obj.Light == nil || obj.Light.Kind != sceneformat.LightDirectional {
		return false
	}
	if len(obj.Children) > 0 || obj.Mesh != "" || obj.Model != "" || obj.Camera != nil || obj.CSG != nil || obj.GridMap != "" || obj.Terrain != "" {
		return false
	}
	return true
}

func uniqueMoodID(base string, used map[string]bool) string {
	if !used[base] {
		return base
	}
	for i := 1; ; i++ {
		cand := fmt.Sprintf("%s_%d", base, i)
		if !used[cand] {
			return cand
		}
	}
}

// roundFloat32 rounds v to 4 decimal places for clean, deterministic YAML output.
func roundFloat32(v float64) float32 {
	if v < 0 {
		v = 0
	}
	return float32(math.Round(v*10000) / 10000)
}
