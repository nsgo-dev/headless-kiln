package scenelighting

import (
	"fmt"
	"io/fs"
	"math"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// Calibrated studio lighting rig style names.
const (
	LightingStyleThreePoint = "3-point"
	LightingStyleRembrandt  = "rembrandt"
	LightingStyleProduct    = "product"
	LightingStyleSilhouette = "silhouette"
	LightingStyleOutdoorSun = "outdoor"
	LightingStyleCyberDual  = "cyber-dual"
)

// lightingRigAliases maps the earlier style names to the ones kiln studio's presets share.
var lightingRigAliases = map[string]string{"three-point": LightingStyleThreePoint, "outdoor-sun": LightingStyleOutdoorSun}

// Default correlated color temperatures (Kelvin) and valid range for KelvinToLinearRGB.
const (
	DefaultKeyKelvin  = 5600.0
	DefaultFillKelvin = 7500.0
	DefaultRimKelvin  = 6500.0
	MinKelvin         = 1000.0
	MaxKelvin         = 40000.0
)

// LightingRigStyle describes a built-in calibrated studio light-rig preset.
type LightingRigStyle struct {
	Name            string  `json:"name"`
	Summary         string  `json:"summary"`
	DefaultContrast float64 `json:"defaultContrast"`
	DefaultKeyK     float64 `json:"defaultKeyKelvin,omitempty"`
	DefaultFillK    float64 `json:"defaultFillKelvin,omitempty"`
	DefaultRimK     float64 `json:"defaultRimKelvin,omitempty"`
	LightCount      int     `json:"lightCount"`
}

// LightingRigOptions configures ApplyLightingRig and BuildLookdevStage.
type LightingRigOptions struct {
	// Style selects the rig preset (empty defaults to LightingStyleThreePoint).
	Style string
	// KeyKelvin overrides the key light color temperature in Kelvin (0 uses the style default).
	KeyKelvin float64
	// FillKelvin overrides the fill light color temperature in Kelvin (0 uses the style default).
	FillKelvin float64
	// RimKelvin overrides the rim light color temperature in Kelvin (0 uses the style default).
	RimKelvin float64
	// Contrast sets the key:fill intensity ratio (0 uses the style default).
	Contrast float64
	// AzimuthDeg rotates the entire rig around the world Y axis in degrees.
	AzimuthDeg float64
	// ElevationDeg offsets every rig light's elevation angle in degrees (clamped to [-85, 85]).
	ElevationDeg float64
	// Intensity multiplies all rig light and ambient intensities (>= 0).
	Intensity float64
	// SubjectCenter is the world-space center the rig aims at.
	SubjectCenter [3]float64
	// SubjectRadius is the bounding sphere radius used to place lights (<= 0 defaults to 1.5 m).
	SubjectRadius float64
}

// DefaultLightingRigOptions returns neutral defaults for the classic three-point studio rig.
func DefaultLightingRigOptions() LightingRigOptions {
	return LightingRigOptions{
		Style:     LightingStyleThreePoint,
		Intensity: 1.0,
	}
}

// RigLightReport describes one calibrated light emitted by ApplyLightingRig.
type RigLightReport struct {
	ID           string     `json:"id"`
	Role         string     `json:"role"`
	Kind         string     `json:"kind"`
	ColorHex     string     `json:"colorHex"`
	ColorLinear  [3]float64 `json:"colorLinear"`
	Kelvin       float64    `json:"kelvin,omitempty"`
	Intensity    float32    `json:"intensity"`
	AzimuthDeg   float64    `json:"azimuthDeg"`
	ElevationDeg float64    `json:"elevationDeg"`
	Position     [3]float32 `json:"position"`
	Direction    [3]float32 `json:"direction"`
	Rotation     [3]float32 `json:"rotation"`
	Shadows      bool       `json:"shadows,omitempty"`
}

// LightingSceneSummary reports structural counts and framing bounds of the validated output scene.
type LightingSceneSummary struct {
	Name          string     `json:"name"`
	Version       int        `json:"version"`
	Valid         bool       `json:"valid"`
	Layers        int        `json:"layers"`
	Objects       int        `json:"objects"`
	Cameras       int        `json:"cameras"`
	Lights        int        `json:"lights"`
	SubjectCenter [3]float64 `json:"subjectCenter"`
	SubjectRadius float64    `json:"subjectRadius"`
}

// LightingRigReport summarizes the calibrated rig applied to a SceneDoc.
type LightingRigReport struct {
	Style              string               `json:"style"`
	IntensityScale     float64              `json:"intensityScale"`
	ContrastRatio      float64              `json:"contrastRatio"`
	AzimuthDeg         float64              `json:"azimuthDeg"`
	ElevationDeg       float64              `json:"elevationDeg"`
	RecommendedEV100   float64              `json:"recommendedEV100"`
	ExposureMultiplier float32              `json:"exposureMultiplier"`
	Tonemapping        string               `json:"tonemapping"`
	LightsReplaced     int                  `json:"lightsReplaced"`
	TargetLayer        string               `json:"targetLayer"`
	Lights             []RigLightReport     `json:"lights"`
	Scene              LightingSceneSummary `json:"scene"`
	VersionUpgraded    bool                 `json:"versionUpgraded,omitempty"`
}

type rigLightTemplate struct {
	id                string
	role              string // "key", "fill", "rim", "bounce"
	azimuthDeg        float64
	elevationDeg      float64
	weight            float64 // multiplier relative to key (for key/rim/bounce) or fill (for fill)
	defaultHex        string  // optional fixed hex color (used by cyber-dual when Kelvin not overridden)
	defaultKelvin     float64 // per-light fallback Kelvin when style default is overridden
	shadows           bool
	shadowMaxDistance float32
	shadowSoftness    float32
}

type rigStyleDefinition struct {
	meta             LightingRigStyle
	baseKeyIntensity float64
	ambientColor     string
	ambientIntensity float32
	iblIntensity     float32
	tonemapping      sceneformat.TonemapMode
	exposure         float32
	sky              MoodSkySpec
	lights           []rigLightTemplate
}

var lightingRigStyles = []rigStyleDefinition{
	{
		meta: LightingRigStyle{
			Name:            LightingStyleThreePoint,
			Summary:         "Classic Blender Tri-Lighting: warm key (+45 deg/+35 deg), cool opposite fill (-45 deg/+15 deg) and crisp back rim (160 deg/+45 deg)",
			DefaultContrast: 3.0,
			DefaultKeyK:     DefaultKeyKelvin,
			DefaultFillK:    DefaultFillKelvin,
			DefaultRimK:     DefaultRimKelvin,
			LightCount:      3,
		},
		baseKeyIntensity: 3.0,
		ambientColor:     "#dce6f5",
		ambientIntensity: 0.24,
		iblIntensity:     0.45,
		tonemapping:      sceneformat.TonemapACES,
		exposure:         1.0,
		sky: MoodSkySpec{
			Kind:    sceneformat.SkyGradient,
			Zenith:  "#1e232c",
			Horizon: "#2f3642",
			Ground:  "#171a20",
		},
		lights: []rigLightTemplate{
			{
				id:                "rig_key",
				role:              "key",
				azimuthDeg:        45,
				elevationDeg:      35,
				weight:            1.0,
				shadows:           true,
				shadowMaxDistance: 24,
				shadowSoftness:    1.4,
			},
			{
				id:           "rig_fill",
				role:         "fill",
				azimuthDeg:   -45,
				elevationDeg: 15,
				weight:       1.0,
			},
			{
				id:           "rig_rim",
				role:         "rim",
				azimuthDeg:   160,
				elevationDeg: 45,
				weight:       0.55,
			},
		},
	},
	{
		meta: LightingRigStyle{
			Name:            LightingStyleRembrandt,
			Summary:         "High-contrast 4:1 dramatic key, subtle bounce fill and tight separation rim",
			DefaultContrast: 4.0,
			DefaultKeyK:     4800,
			DefaultFillK:    7800,
			DefaultRimK:     5800,
			LightCount:      3,
		},
		baseKeyIntensity: 3.6,
		ambientColor:     "#9eb0cc",
		ambientIntensity: 0.14,
		iblIntensity:     0.28,
		tonemapping:      sceneformat.TonemapACES,
		exposure:         1.02,
		sky: MoodSkySpec{
			Kind:    sceneformat.SkyGradient,
			Zenith:  "#12151c",
			Horizon: "#202530",
			Ground:  "#0e1015",
		},
		lights: []rigLightTemplate{
			{
				id:                "rig_key",
				role:              "key",
				azimuthDeg:        52,
				elevationDeg:      42,
				weight:            1.0,
				shadows:           true,
				shadowMaxDistance: 24,
				shadowSoftness:    1.2,
			},
			{
				id:           "rig_fill",
				role:         "fill",
				azimuthDeg:   -55,
				elevationDeg: 10,
				weight:       1.0,
			},
			{
				id:           "rig_rim",
				role:         "rim",
				azimuthDeg:   -155,
				elevationDeg: 38,
				weight:       0.42,
			},
		},
	},
	{
		meta: LightingRigStyle{
			Name:            LightingStyleProduct,
			Summary:         "Soft even high-key studio lighting with overhead softbox, dual side fills and subtle back rim",
			DefaultContrast: 1.8,
			DefaultKeyK:     5600,
			DefaultFillK:    6200,
			DefaultRimK:     6500,
			LightCount:      4,
		},
		baseKeyIntensity: 2.6,
		ambientColor:     "#f2f5fa",
		ambientIntensity: 0.40,
		iblIntensity:     0.70,
		tonemapping:      sceneformat.TonemapAgX,
		exposure:         0.96,
		sky: MoodSkySpec{
			Kind:    sceneformat.SkyGradient,
			Zenith:  "#68707d",
			Horizon: "#8e96a3",
			Ground:  "#505660",
		},
		lights: []rigLightTemplate{
			{
				id:                "rig_key_softbox",
				role:              "key",
				azimuthDeg:        15,
				elevationDeg:      68,
				weight:            1.0,
				shadows:           true,
				shadowMaxDistance: 24,
				shadowSoftness:    2.0,
			},
			{
				id:           "rig_fill_left",
				role:         "fill",
				azimuthDeg:   -60,
				elevationDeg: 22,
				weight:       0.55,
			},
			{
				id:           "rig_fill_right",
				role:         "fill",
				azimuthDeg:   60,
				elevationDeg: 22,
				weight:       0.45,
			},
			{
				id:           "rig_rim",
				role:         "rim",
				azimuthDeg:   180,
				elevationDeg: 36,
				weight:       0.45,
			},
		},
	},
	{
		meta: LightingRigStyle{
			Name:            LightingStyleSilhouette,
			Summary:         "Strong dual back-rim lights with minimal front fill to inspect game asset silhouette readability",
			DefaultContrast: 8.0,
			DefaultKeyK:     6500,
			DefaultFillK:    7000,
			DefaultRimK:     6500,
			LightCount:      3,
		},
		baseKeyIntensity: 3.8,
		ambientColor:     "#7c8aa3",
		ambientIntensity: 0.08,
		iblIntensity:     0.15,
		tonemapping:      sceneformat.TonemapACES,
		exposure:         1.05,
		sky: MoodSkySpec{
			Kind:    sceneformat.SkyGradient,
			Zenith:  "#0c0e14",
			Horizon: "#181c26",
			Ground:  "#090b10",
		},
		lights: []rigLightTemplate{
			{
				id:                "rig_rim_left",
				role:              "rim",
				azimuthDeg:        -140,
				elevationDeg:      30,
				weight:            1.0,
				shadows:           true,
				shadowMaxDistance: 24,
				shadowSoftness:    1.1,
			},
			{
				id:           "rig_rim_right",
				role:         "rim",
				azimuthDeg:   140,
				elevationDeg: 30,
				weight:       0.92,
			},
			{
				id:           "rig_fill_front",
				role:         "fill",
				azimuthDeg:   0,
				elevationDeg: 15,
				weight:       1.0,
			},
		},
	},
	{
		meta: LightingRigStyle{
			Name:            LightingStyleOutdoorSun,
			Summary:         "Physically-inspired directional sun key, cool sky hemisphere fill and warm ground bounce",
			DefaultContrast: 3.5,
			DefaultKeyK:     5500,
			DefaultFillK:    9500,
			DefaultRimK:     3400,
			LightCount:      3,
		},
		baseKeyIntensity: 4.0,
		ambientColor:     "#b8d4f5",
		ambientIntensity: 0.34,
		iblIntensity:     0.65,
		tonemapping:      sceneformat.TonemapAgX,
		exposure:         0.94,
		sky: MoodSkySpec{
			Kind:    sceneformat.SkyGradient,
			Zenith:  "#346cb8",
			Horizon: "#b9d4ee",
			Ground:  "#786c5c",
		},
		lights: []rigLightTemplate{
			{
				id:                "rig_sun_key",
				role:              "key",
				azimuthDeg:        40,
				elevationDeg:      50,
				weight:            1.0,
				shadows:           true,
				shadowMaxDistance: 40,
				shadowSoftness:    1.0,
			},
			{
				id:           "rig_sky_fill",
				role:         "fill",
				azimuthDeg:   -40,
				elevationDeg: 70,
				weight:       1.0,
			},
			{
				id:           "rig_ground_bounce",
				role:         "bounce",
				azimuthDeg:   -140,
				elevationDeg: -30,
				weight:       0.22,
			},
		},
	},
	{
		meta: LightingRigStyle{
			Name:            LightingStyleCyberDual,
			Summary:         "Split complementary cyan/magenta opposing key and rim lights for sci-fi and stylized assets",
			DefaultContrast: 3.0,
			LightCount:      3,
		},
		baseKeyIntensity: 3.2,
		ambientColor:     "#3a2d6b",
		ambientIntensity: 0.20,
		iblIntensity:     0.32,
		tonemapping:      sceneformat.TonemapACES,
		exposure:         1.04,
		sky: MoodSkySpec{
			Kind:    sceneformat.SkyGradient,
			Zenith:  "#0b091c",
			Horizon: "#23153d",
			Ground:  "#100c1e",
		},
		lights: []rigLightTemplate{
			{
				id:                "rig_cyber_key",
				role:              "key",
				azimuthDeg:        50,
				elevationDeg:      32,
				weight:            1.0,
				defaultHex:        "#28e8ff",
				shadows:           true,
				shadowMaxDistance: 24,
				shadowSoftness:    1.3,
			},
			{
				id:           "rig_cyber_fill",
				role:         "fill",
				azimuthDeg:   -45,
				elevationDeg: 15,
				weight:       1.0,
				defaultHex:   "#6848d0",
			},
			{
				id:           "rig_cyber_rim",
				role:         "rim",
				azimuthDeg:   -140,
				elevationDeg: 38,
				weight:       0.90,
				defaultHex:   "#ff2ec4",
			},
		},
	},
}

// LightingRigStyles returns metadata for all built-in studio light-rig styles in canonical order.
func LightingRigStyles() []LightingRigStyle {
	out := make([]LightingRigStyle, len(lightingRigStyles))
	for i, s := range lightingRigStyles {
		out[i] = s.meta
	}
	return out
}

// LightingRigStyleNames returns the canonical names of all built-in light-rig styles.
func LightingRigStyleNames() []string {
	names := make([]string, len(lightingRigStyles))
	for i, s := range lightingRigStyles {
		names[i] = s.meta.Name
	}
	return names
}

// LookupLightingRigStyle looks up a built-in light-rig style by name (case-insensitive).
func LookupLightingRigStyle(name string) (LightingRigStyle, error) {
	def, err := lookupRigDefinition(name)
	if err != nil {
		return LightingRigStyle{}, err
	}
	return def.meta, nil
}

func lookupRigDefinition(name string) (rigStyleDefinition, error) {
	norm := strings.ToLower(strings.TrimSpace(name))
	if norm == "" {
		norm = LightingStyleThreePoint
	}
	if alias, ok := lightingRigAliases[norm]; ok {
		norm = alias
	}
	for _, s := range lightingRigStyles {
		if s.meta.Name == norm {
			return s, nil
		}
	}
	return rigStyleDefinition{}, fmt.Errorf("unknown lighting rig style %q (want one of: %s)", name, strings.Join(LightingRigStyleNames(), ", "))
}

// KelvinToLinearRGB converts a correlated color temperature in Kelvin to normalized linear sRGB (D65)
// using the Kang et al. (2002) CIE 1931 Planckian locus chromaticity approximation.
// The peak channel is normalized to 1.0 so luminance is controlled independently by light intensity.
func KelvinToLinearRGB(kelvin float64) [3]float64 {
	if math.IsNaN(kelvin) || math.IsInf(kelvin, 0) {
		return [3]float64{1, 1, 1}
	}
	t := kelvin
	if t < 1667 {
		t = 1667
	} else if t > 25000 {
		t = 25000
	}

	invT := 1.0 / t
	invT2 := invT * invT
	invT3 := invT2 * invT

	var x float64
	if t <= 4000 {
		x = -0.2661239e9*invT3 - 0.2343589e6*invT2 + 0.8776956e3*invT + 0.179910
	} else {
		x = -3.0258469e9*invT3 + 2.1070379e6*invT2 + 0.2226347e3*invT + 0.240390
	}

	x2 := x * x
	x3 := x2 * x
	var y float64
	switch {
	case t <= 2222:
		y = -1.1063814*x3 - 1.34811020*x2 + 2.18555832*x - 0.20219683
	case t <= 4000:
		y = -0.9549476*x3 - 1.37418593*x2 + 2.09137015*x - 0.16748867
	default:
		y = 3.0817580*x3 - 5.87338670*x2 + 3.75112997*x - 0.37001483
	}

	// CIE xyY (with Y = 1) to CIE XYZ.
	bigX := x / y
	bigY := 1.0
	bigZ := (1.0 - x - y) / y

	// CIE XYZ to linear sRGB (IEC 61966-2-1, D65 white point).
	r := 3.2404542*bigX - 1.5371385*bigY - 0.4985314*bigZ
	g := -0.9692660*bigX + 1.8760108*bigY + 0.0415560*bigZ
	b := 0.0556434*bigX - 0.2040259*bigY + 1.0572252*bigZ

	if r < 0 {
		r = 0
	}
	if g < 0 {
		g = 0
	}
	if b < 0 {
		b = 0
	}
	peak := math.Max(r, math.Max(g, b))
	if peak <= 0 {
		return [3]float64{1, 1, 1}
	}
	return [3]float64{r / peak, g / peak, b / peak}
}

// LinearToSRGB encodes a single linear RGB channel in [0, 1] using the IEC 61966-2-1 sRGB transfer function.
func LinearToSRGB(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

// SRGBToLinear decodes a single sRGB channel in [0, 1] into linear RGB.
func SRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// LinearRGBToHex converts a linear RGB triplet in [0, 1] to an sRGB #rrggbb hex color string.
func LinearRGBToHex(rgb [3]float64) string {
	r := clampByte(math.Round(LinearToSRGB(rgb[0]) * 255.0))
	g := clampByte(math.Round(LinearToSRGB(rgb[1]) * 255.0))
	b := clampByte(math.Round(LinearToSRGB(rgb[2]) * 255.0))
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}

// KelvinToHex converts a color temperature in Kelvin to an sRGB #rrggbb hex string.
func KelvinToHex(kelvin float64) string {
	return LinearRGBToHex(KelvinToLinearRGB(kelvin))
}

// HexToLinearRGB parses an sRGB #rrggbb hex string into linear RGB.
func HexToLinearRGB(hex string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return [3]float64{1, 1, 1}
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{1, 1, 1}
	}
	return [3]float64{
		SRGBToLinear(float64(r) / 255.0),
		SRGBToLinear(float64(g) / 255.0),
		SRGBToLinear(float64(b) / 255.0),
	}
}

// ApplyLightingRig injects or replaces a calibrated studio light rig in doc while preserving
// existing models, meshes, cameras, materials, hierarchies and practical local lights.
func ApplyLightingRig(doc *sceneformat.SceneDoc, opts LightingRigOptions) (LightingRigReport, error) {
	if doc == nil {
		return LightingRigReport{}, fmt.Errorf("scene document is nil")
	}
	if err := validateLightingRigOptions(opts); err != nil {
		return LightingRigReport{}, err
	}

	def, err := lookupRigDefinition(opts.Style)
	if err != nil {
		return LightingRigReport{}, err
	}

	contrast := opts.Contrast
	if contrast == 0 {
		contrast = def.meta.DefaultContrast
	}
	radius := opts.SubjectRadius
	if radius <= 0 {
		radius = 1.5
	}
	rigDist := math.Max(radius*3.0, 3.0)

	report := LightingRigReport{
		Style:              def.meta.Name,
		IntensityScale:     roundRig4(opts.Intensity),
		ContrastRatio:      roundRig4(contrast),
		AzimuthDeg:         roundRig4(opts.AzimuthDeg),
		ElevationDeg:       roundRig4(opts.ElevationDeg),
		ExposureMultiplier: def.exposure,
		Tonemapping:        string(def.tonemapping),
	}

	if doc.Version < sceneformat.CurrentVersion {
		doc.Version = sceneformat.CurrentVersion
		report.VersionUpgraded = true
	}

	// Update environment while preserving unrelated post-processing settings and any authored sky.
	env := doc.Environment
	if env == nil {
		env = &sceneformat.EnvironmentDoc{}
		doc.Environment = env
	}
	if env.Sky == nil {
		env.Sky = &sceneformat.SkyDoc{
			Kind:    def.sky.Kind,
			Zenith:  def.sky.Zenith,
			Horizon: def.sky.Horizon,
			Ground:  def.sky.Ground,
		}
	}
	env.AmbientColor = def.ambientColor
	ambInt := roundFloat32(float64(def.ambientIntensity) * opts.Intensity)
	env.AmbientIntensity = &ambInt
	iblInt := roundFloat32(float64(def.iblIntensity) * opts.Intensity)
	env.IBLIntensity = &iblInt
	env.Tonemapping = def.tonemapping
	expVal := roundFloat32(float64(def.exposure))
	env.Exposure = &expVal

	if len(doc.Layers) == 0 {
		doc.Layers = []sceneformat.LayerDoc{{Name: "main"}}
	}

	// Remove any previously injected rig_* lights and standalone top-level directional lights.
	targetLayerIdx := 0
	foundLightLayer := false
	for li := range doc.Layers {
		kept := make([]sceneformat.ObjectDoc, 0, len(doc.Layers[li].Objects))
		for _, obj := range doc.Layers[li].Objects {
			if isReplaceableRigLight(obj) {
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

	usedIDs := map[string]bool{}
	scenefbx.WalkDoc(doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
		usedIDs[o.ID] = true
	})

	keyIntensity := def.baseKeyIntensity * opts.Intensity
	fillIntensity := (def.baseKeyIntensity / contrast) * opts.Intensity

	newObjects := make([]sceneformat.ObjectDoc, 0, len(def.lights))
	lightReports := make([]RigLightReport, 0, len(def.lights))
	var effectiveIlluminance float64

	for _, tmpl := range def.lights {
		id := uniqueMoodID(tmpl.id, usedIDs)
		usedIDs[id] = true

		azDeg := normalizeAngleDeg(tmpl.azimuthDeg + opts.AzimuthDeg)
		elDeg := clampFloat64(tmpl.elevationDeg+opts.ElevationDeg, -85, 85)
		azRad := azDeg * math.Pi / 180.0
		elRad := elDeg * math.Pi / 180.0

		cosEl := math.Cos(elRad)
		sinEl := math.Sin(elRad)
		sinAz := math.Sin(azRad)
		cosAz := math.Cos(azRad)

		// Direction vector pointing from the subject toward the light source.
		fromSubject := [3]float64{cosEl * sinAz, sinEl, cosEl * cosAz}
		// Light travel direction pointing from the light toward the subject.
		lightDir := [3]float32{
			roundSignedFloat32(-fromSubject[0]),
			roundSignedFloat32(-fromSubject[1]),
			roundSignedFloat32(-fromSubject[2]),
		}
		pos := [3]float32{
			roundSignedFloat32(opts.SubjectCenter[0] + fromSubject[0]*rigDist),
			roundSignedFloat32(opts.SubjectCenter[1] + fromSubject[1]*rigDist),
			roundSignedFloat32(opts.SubjectCenter[2] + fromSubject[2]*rigDist),
		}
		rot := [3]float32{
			roundSignedFloat32(-elRad),
			roundSignedFloat32(azRad),
			0,
		}

		var intensityVal float64
		switch tmpl.role {
		case "fill":
			intensityVal = fillIntensity * tmpl.weight
			effectiveIlluminance += intensityVal * 0.50
		case "key":
			intensityVal = keyIntensity * tmpl.weight
			effectiveIlluminance += intensityVal
		case "rim":
			intensityVal = keyIntensity * tmpl.weight
			effectiveIlluminance += intensityVal * 0.30
		default: // "bounce"
			intensityVal = keyIntensity * tmpl.weight
			effectiveIlluminance += intensityVal * 0.25
		}
		intensity := roundFloat32(intensityVal)

		hexColor, linRGB, usedKelvin := resolveRigLightColor(def.meta, tmpl, opts)

		lightDoc := &sceneformat.LightDoc{
			Kind:      sceneformat.LightDirectional,
			Color:     hexColor,
			Intensity: &intensity,
			Shadows:   tmpl.shadows,
		}
		if tmpl.shadows && (tmpl.shadowMaxDistance > 0 || tmpl.shadowSoftness > 0) {
			shadowDist := tmpl.shadowMaxDistance
			if minDist := float32(math.Ceil(rigDist * 3.0)); minDist > shadowDist {
				shadowDist = minDist
			}
			lightDoc.Shadow = sceneformat.ShadowSettings{
				MaxDistance: shadowDist,
				Softness:    tmpl.shadowSoftness,
			}
		}

		newObjects = append(newObjects, sceneformat.ObjectDoc{
			ID:    id,
			X:     pos[0],
			Y:     pos[1],
			PosZ:  pos[2],
			RotX:  rot[0],
			RotY:  rot[1],
			RotZ:  rot[2],
			Light: lightDoc,
		})

		lightReports = append(lightReports, RigLightReport{
			ID:           id,
			Role:         tmpl.role,
			Kind:         string(sceneformat.LightDirectional),
			ColorHex:     hexColor,
			ColorLinear:  [3]float64{roundRig4(linRGB[0]), roundRig4(linRGB[1]), roundRig4(linRGB[2])},
			Kelvin:       usedKelvin,
			Intensity:    intensity,
			AzimuthDeg:   roundRig4(azDeg),
			ElevationDeg: roundRig4(elDeg),
			Position:     pos,
			Direction:    lightDir,
			Rotation:     rot,
			Shadows:      tmpl.shadows,
		})
	}

	// Insert rig lights right after leading cameras in the target layer.
	objs := doc.Layers[targetLayerIdx].Objects
	insertAt := 0
	for insertAt < len(objs) && objs[insertAt].Camera != nil && objs[insertAt].Mesh == "" && objs[insertAt].Model == "" {
		insertAt++
	}
	merged := make([]sceneformat.ObjectDoc, 0, len(objs)+len(newObjects))
	merged = append(merged, objs[:insertAt]...)
	merged = append(merged, newObjects...)
	merged = append(merged, objs[insertAt:]...)
	doc.Layers[targetLayerIdx].Objects = merged

	report.TargetLayer = doc.Layers[targetLayerIdx].Name
	report.Lights = lightReports
	report.RecommendedEV100 = computeRecommendedEV100(effectiveIlluminance + float64(ambInt))

	if err := sceneformat.Validate(doc); err != nil {
		return LightingRigReport{}, fmt.Errorf("validate lighting scene: %w", err)
	}

	report.Scene = summarizeLightingScene(doc, opts.SubjectCenter, radius)
	return report, nil
}

// BuildLookdevStage probes a standalone 3D asset (.glb, .gltf, .obj or .stl) in fsys,
// auto-frames its bounding sphere with a lookdev camera, and applies a calibrated studio light rig.
// sceneModelRef is the model path written into the generated SceneDoc (defaults to path.Base(modelPath)).
func BuildLookdevStage(fsys fs.FS, modelPath, sceneModelRef string, opts LightingRigOptions) (*sceneformat.SceneDoc, LightingRigReport, []diag.Diagnostic, error) {
	if fsys == nil {
		return nil, LightingRigReport{}, nil, fmt.Errorf("scene: nil filesystem")
	}
	if err := validateLightingRigOptions(opts); err != nil {
		return nil, LightingRigReport{}, nil, err
	}
	if _, err := lookupRigDefinition(opts.Style); err != nil {
		return nil, LightingRigReport{}, nil, err
	}

	clean := path.Clean(filepath.ToSlash(modelPath))
	if !fs.ValidPath(clean) || clean == "." {
		return nil, LightingRigReport{}, nil, fmt.Errorf("scene: invalid model path %q", modelPath)
	}
	ext := strings.ToLower(path.Ext(clean))
	switch ext {
	case ".glb", ".gltf", ".obj", ".stl":
	default:
		return nil, LightingRigReport{}, nil, fmt.Errorf("scene: asset %q must end with .glb, .gltf, .obj or .stl", modelPath)
	}
	if _, err := fs.Stat(fsys, clean); err != nil {
		return nil, LightingRigReport{}, nil, err
	}

	dir := path.Dir(clean)
	base := path.Base(clean)
	stem := strings.TrimSuffix(base, path.Ext(base))
	subFS := fsys
	if dir != "." {
		var err error
		subFS, err = fs.Sub(fsys, dir)
		if err != nil {
			return nil, LightingRigReport{}, nil, err
		}
	}

	// Probe the asset in-memory to measure exact world bounding box and bounding sphere.
	probeYAML := scenecore8.WrapModelYAML("Probe", "asset", base)
	probePath := path.Join(dir, "_kiln_lighting_probe.scene.yaml")
	sc, ds, err := sceneclothedit1.LoadBytes(probePath, []byte(probeYAML), scenecore2.LoadOptions{FS: subFS, SkipAutoLightmaps: true})
	ds = scenecore4.WrappedModelDiagnostics(probePath, clean, ds)
	if err != nil {
		return nil, LightingRigReport{}, ds, err
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return nil, LightingRigReport{}, ds, scenecore2.ErrNotBuilt
	}

	center := [3]float64{0, 0, 0}
	radius := 1.0
	if bounds, ok, _ := scenecore8.TargetBounds(sc.Built, "asset"); ok {
		c := bounds.Center()
		sz := bounds.Size()
		center = [3]float64{roundRig4(float64(c.X)), roundRig4(float64(c.Y)), roundRig4(float64(c.Z))}
		rad := math.Sqrt(float64(sz.X)*float64(sz.X)+float64(sz.Y)*float64(sz.Y)+float64(sz.Z)*float64(sz.Z)) * 0.5
		radius = roundRig4(math.Max(rad, scenecore4.MinFrameRadius))
	}

	// Frame a flattering 3/4 lookdev camera on the bounding sphere.
	camDist := radius * 3.1
	dirX, dirY, dirZ := 0.55, 0.34, 0.76
	dirLen := math.Sqrt(dirX*dirX + dirY*dirY + dirZ*dirZ)
	dirX, dirY, dirZ = dirX/dirLen, dirY/dirLen, dirZ/dirLen
	camPos := [3]float64{
		center[0] + dirX*camDist,
		center[1] + dirY*camDist,
		center[2] + dirZ*camDist,
	}
	toX, toY, toZ := center[0]-camPos[0], center[1]-camPos[1], center[2]-camPos[2]
	camYaw := math.Atan2(-toX, -toZ)
	camPitch := math.Atan2(toY, math.Sqrt(toX*toX+toZ*toZ))

	fov := float32(40)
	camDoc := &sceneformat.Camera3DDoc{
		FOV:     &fov,
		Near:    scenecore4.ImportCameraNear(camDist),
		Current: true,
	}

	modelRef := strings.TrimSpace(sceneModelRef)
	if modelRef == "" {
		modelRef = base
	}
	assetID := scenecore2.SanitizeImportID(stem)

	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    assetID,
		Layers: []sceneformat.LayerDoc{
			{
				Name: "main",
				Objects: []sceneformat.ObjectDoc{
					{
						ID:     "cam",
						X:      roundSignedFloat32(camPos[0]),
						Y:      roundSignedFloat32(camPos[1]),
						PosZ:   roundSignedFloat32(camPos[2]),
						RotX:   roundSignedFloat32(camPitch),
						RotY:   roundSignedFloat32(camYaw),
						Camera: camDoc,
					},
					{
						ID:    assetID,
						Model: modelRef,
					},
				},
			},
		},
	}

	opts.SubjectCenter = center
	opts.SubjectRadius = radius
	report, err := ApplyLightingRig(doc, opts)
	if err != nil {
		return nil, LightingRigReport{}, ds, err
	}
	return doc, report, ds, nil
}

func validateLightingRigOptions(opts LightingRigOptions) error {
	if math.IsNaN(opts.Intensity) || math.IsInf(opts.Intensity, 0) || opts.Intensity < 0 {
		return fmt.Errorf("intensity must be finite and >= 0, got %v", opts.Intensity)
	}
	if math.IsNaN(opts.Contrast) || math.IsInf(opts.Contrast, 0) || opts.Contrast < 0 {
		return fmt.Errorf("contrast ratio must be finite and >= 0, got %v", opts.Contrast)
	}
	if math.IsNaN(opts.AzimuthDeg) || math.IsInf(opts.AzimuthDeg, 0) {
		return fmt.Errorf("azimuth must be finite, got %v", opts.AzimuthDeg)
	}
	if math.IsNaN(opts.ElevationDeg) || math.IsInf(opts.ElevationDeg, 0) {
		return fmt.Errorf("elevation must be finite, got %v", opts.ElevationDeg)
	}
	for _, kv := range []struct {
		name string
		val  float64
	}{
		{"key-kelvin", opts.KeyKelvin},
		{"fill-kelvin", opts.FillKelvin},
		{"rim-kelvin", opts.RimKelvin},
	} {
		if math.IsNaN(kv.val) || math.IsInf(kv.val, 0) {
			return fmt.Errorf("%s must be finite, got %v", kv.name, kv.val)
		}
		if kv.val != 0 && (kv.val < MinKelvin || kv.val > MaxKelvin) {
			return fmt.Errorf("%s must be between %.0f and %.0f K, got %v", kv.name, MinKelvin, MaxKelvin, kv.val)
		}
	}
	return nil
}

func resolveRigLightColor(meta LightingRigStyle, tmpl rigLightTemplate, opts LightingRigOptions) (string, [3]float64, float64) {
	var overrideK float64
	var styleK float64
	switch tmpl.role {
	case "key":
		overrideK = opts.KeyKelvin
		styleK = meta.DefaultKeyK
	case "fill":
		overrideK = opts.FillKelvin
		styleK = meta.DefaultFillK
	default: // "rim" or "bounce"
		overrideK = opts.RimKelvin
		styleK = meta.DefaultRimK
	}
	if overrideK > 0 {
		lin := KelvinToLinearRGB(overrideK)
		return LinearRGBToHex(lin), lin, roundRig4(overrideK)
	}
	if tmpl.defaultHex != "" {
		return tmpl.defaultHex, HexToLinearRGB(tmpl.defaultHex), 0
	}
	k := tmpl.defaultKelvin
	if k <= 0 {
		k = styleK
	}
	if k <= 0 {
		k = DefaultKeyKelvin
	}
	lin := KelvinToLinearRGB(k)
	return LinearRGBToHex(lin), lin, roundRig4(k)
}

// computeRecommendedEV100 computes a physically-grounded incident-meter EV100 value
// from the rig's effective studio illuminance (mapping 1.0 intensity unit to 250 lux,
// using the ISO 2720 calibration constant C = 250 so EV100 = log2(E_lux / 2.5)).
func computeRecommendedEV100(effectiveIntensity float64) float64 {
	if effectiveIntensity <= 0 {
		return 0
	}
	lux := effectiveIntensity * 250.0
	ev := math.Log2(lux / 2.5)
	return roundRig4(ev)
}

func isReplaceableRigLight(obj sceneformat.ObjectDoc) bool {
	if obj.Light == nil {
		return false
	}
	if len(obj.Children) > 0 || obj.Mesh != "" || obj.Model != "" || obj.Camera != nil || obj.CSG != nil || obj.GridMap != "" || obj.Terrain != "" {
		return false
	}
	if strings.HasPrefix(obj.ID, "rig_") {
		return true
	}
	return obj.Light.Kind == sceneformat.LightDirectional
}

func summarizeLightingScene(doc *sceneformat.SceneDoc, center [3]float64, radius float64) LightingSceneSummary {
	var objects, cameras, lights int
	scenefbx.WalkDoc(doc, func(o, _ *sceneformat.ObjectDoc, _ string) {
		objects++
		if o.Camera != nil {
			cameras++
		}
		if o.Light != nil {
			lights++
		}
	})
	return LightingSceneSummary{
		Name:          doc.Name,
		Version:       doc.Version,
		Valid:         true,
		Layers:        len(doc.Layers),
		Objects:       objects,
		Cameras:       cameras,
		Lights:        lights,
		SubjectCenter: [3]float64{roundRig4(center[0]), roundRig4(center[1]), roundRig4(center[2])},
		SubjectRadius: roundRig4(radius),
	}
}

func normalizeAngleDeg(deg float64) float64 {
	a := math.Mod(deg+180.0, 360.0)
	if a < 0 {
		a += 360.0
	}
	a -= 180.0
	if a == -180.0 {
		return 180.0
	}
	return a
}

func clampFloat64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v)
}

func roundRig4(v float64) float64 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return r
}

func roundSignedFloat32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
