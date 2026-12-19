package authornormal

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MaterialCategory groups calibrated PBR presets by physical class.
type MaterialCategory string

const (
	MaterialCategoryMetals  MaterialCategory = "metals"
	MaterialCategoryNatural MaterialCategory = "natural"
	MaterialCategorySciFi   MaterialCategory = "scifi"
	// MaterialCategoryCharacter holds skin, eye and hair, which carry a character shading role for material -export.
	MaterialCategoryCharacter MaterialCategory = "character"
)

// MaterialCategories returns all preset categories in canonical display order.
func MaterialCategories() []MaterialCategory {
	return []MaterialCategory{
		MaterialCategoryMetals,
		MaterialCategoryNatural,
		MaterialCategorySciFi,
		MaterialCategoryCharacter,
	}
}

// ParseMaterialCategory parses a -category flag value. Empty selects all categories.
func ParseMaterialCategory(s string) (MaterialCategory, error) {
	switch MaterialCategory(strings.ToLower(strings.TrimSpace(s))) {
	case "":
		return "", nil
	case MaterialCategoryMetals:
		return MaterialCategoryMetals, nil
	case MaterialCategoryNatural:
		return MaterialCategoryNatural, nil
	case MaterialCategorySciFi:
		return MaterialCategorySciFi, nil
	case MaterialCategoryCharacter:
		return MaterialCategoryCharacter, nil
	default:
		return "", fmt.Errorf("unknown category %q (want metals, natural, scifi or character)", s)
	}
}

// MaterialPreset describes one physically calibrated metallic-roughness PBR preset.
// Color values are linear RGB in [0, 1]; Alpha is in (0, 1].
type MaterialPreset struct {
	Name               string           `json:"name"`
	Category           MaterialCategory `json:"category"`
	Description        string           `json:"description"`
	BaseColor          [4]float64       `json:"baseColor"`
	Metallic           float64          `json:"metallic"`
	Roughness          float64          `json:"roughness"`
	IOR                float64          `json:"ior"`
	Transmission       float64          `json:"transmission,omitempty"`
	Clearcoat          float64          `json:"clearcoat,omitempty"`
	ClearcoatRoughness float64          `json:"clearcoatRoughness,omitempty"`
	AlphaMode          string           `json:"alphaMode"`
	DoubleSided        bool             `json:"doubleSided,omitempty"`
	Emissive           [3]float64       `json:"emissive"`
	EmissiveStrength   float64          `json:"emissiveStrength,omitempty"`
	// Shading is the character shading role and its parameters, which applying the preset tags the material with (extras.kiln_shading) for material -export.
	Shading *CharacterShading `json:"shading,omitempty"`
}

// calibratedMaterialPresets holds the built-in library of physically calibrated
// real-world and stylized game PBR presets in canonical order.
var calibratedMaterialPresets = []MaterialPreset{
	// Metals (metallic >= 0.85)
	{
		Name:        "gold",
		Category:    MaterialCategoryMetals,
		Description: "Polished 24k metallic gold",
		BaseColor:   [4]float64{1.000, 0.766, 0.336, 1.0},
		Metallic:    1.0,
		Roughness:   0.18,
		IOR:         1.5,
		AlphaMode:   "opaque",
	},
	{
		Name:        "silver",
		Category:    MaterialCategoryMetals,
		Description: "Polished sterling silver",
		BaseColor:   [4]float64{0.972, 0.960, 0.915, 1.0},
		Metallic:    1.0,
		Roughness:   0.14,
		IOR:         1.5,
		AlphaMode:   "opaque",
	},
	{
		Name:        "copper",
		Category:    MaterialCategoryMetals,
		Description: "Clean milled copper",
		BaseColor:   [4]float64{0.955, 0.637, 0.538, 1.0},
		Metallic:    1.0,
		Roughness:   0.22,
		IOR:         1.5,
		AlphaMode:   "opaque",
	},
	{
		Name:        "bronze",
		Category:    MaterialCategoryMetals,
		Description: "Cast architectural bronze",
		BaseColor:   [4]float64{0.714, 0.428, 0.181, 1.0},
		Metallic:    0.95,
		Roughness:   0.32,
		IOR:         1.5,
		AlphaMode:   "opaque",
	},
	{
		Name:        "iron",
		Category:    MaterialCategoryMetals,
		Description: "Forged dark iron",
		BaseColor:   [4]float64{0.560, 0.570, 0.580, 1.0},
		Metallic:    0.95,
		Roughness:   0.42,
		IOR:         1.5,
		AlphaMode:   "opaque",
	},
	{
		Name:        "brushed-steel",
		Category:    MaterialCategoryMetals,
		Description: "Satin brushed stainless steel",
		BaseColor:   [4]float64{0.770, 0.780, 0.780, 1.0},
		Metallic:    0.96,
		Roughness:   0.30,
		IOR:         1.5,
		AlphaMode:   "opaque",
	},
	{
		Name:        "chrome",
		Category:    MaterialCategoryMetals,
		Description: "Mirror-finish plated chrome",
		BaseColor:   [4]float64{0.850, 0.860, 0.870, 1.0},
		Metallic:    1.0,
		Roughness:   0.05,
		IOR:         1.5,
		AlphaMode:   "opaque",
	},
	{
		Name:        "titanium",
		Category:    MaterialCategoryMetals,
		Description: "Bead-blasted aerospace titanium",
		BaseColor:   [4]float64{0.542, 0.497, 0.449, 1.0},
		Metallic:    0.95,
		Roughness:   0.28,
		IOR:         1.5,
		AlphaMode:   "opaque",
	},
	{
		Name:        "rusted-iron",
		Category:    MaterialCategoryMetals,
		Description: "Weathered oxidized iron surface",
		BaseColor:   [4]float64{0.360, 0.140, 0.065, 1.0},
		Metallic:    0.85,
		Roughness:   0.78,
		IOR:         1.5,
		AlphaMode:   "opaque",
	},

	// Dielectrics / Natural (metallic <= 0.1)
	{
		Name:        "oak-wood",
		Category:    MaterialCategoryNatural,
		Description: "Satin natural oak timber",
		BaseColor:   [4]float64{0.350, 0.210, 0.105, 1.0},
		Metallic:    0.0,
		Roughness:   0.58,
		IOR:         1.5,
		AlphaMode:   "opaque",
	},
	{
		Name:               "dark-walnut",
		Category:           MaterialCategoryNatural,
		Description:        "Oiled dark walnut hardwood",
		BaseColor:          [4]float64{0.115, 0.062, 0.032, 1.0},
		Metallic:           0.0,
		Roughness:          0.48,
		IOR:                1.5,
		Clearcoat:          0.15,
		ClearcoatRoughness: 0.25,
		AlphaMode:          "opaque",
	},
	{
		Name:        "stone",
		Category:    MaterialCategoryNatural,
		Description: "Rough-hewn architectural limestone",
		BaseColor:   [4]float64{0.260, 0.255, 0.245, 1.0},
		Metallic:    0.0,
		Roughness:   0.85,
		IOR:         1.5,
		AlphaMode:   "opaque",
	},
	{
		Name:        "granite",
		Category:    MaterialCategoryNatural,
		Description: "Honed grey granite",
		BaseColor:   [4]float64{0.210, 0.215, 0.220, 1.0},
		Metallic:    0.0,
		Roughness:   0.62,
		IOR:         1.52,
		AlphaMode:   "opaque",
	},
	{
		Name:               "marble",
		Category:           MaterialCategoryNatural,
		Description:        "Polished white Carrara marble",
		BaseColor:          [4]float64{0.780, 0.765, 0.740, 1.0},
		Metallic:           0.0,
		Roughness:          0.18,
		IOR:                1.49,
		Clearcoat:          0.25,
		ClearcoatRoughness: 0.12,
		AlphaMode:          "opaque",
	},
	{
		Name:        "clay",
		Category:    MaterialCategoryNatural,
		Description: "Unglazed terracotta clay",
		BaseColor:   [4]float64{0.440, 0.205, 0.130, 1.0},
		Metallic:    0.0,
		Roughness:   0.82,
		IOR:         1.5,
		AlphaMode:   "opaque",
	},
	{
		Name:        "leather",
		Category:    MaterialCategoryNatural,
		Description: "Supple tanned saddle leather",
		BaseColor:   [4]float64{0.145, 0.075, 0.042, 1.0},
		Metallic:    0.0,
		Roughness:   0.52,
		IOR:         1.48,
		AlphaMode:   "opaque",
	},
	{
		Name:        "cloth",
		Category:    MaterialCategoryNatural,
		Description: "Woven matte cotton fabric",
		BaseColor:   [4]float64{0.240, 0.260, 0.300, 1.0},
		Metallic:    0.0,
		Roughness:   0.90,
		IOR:         1.45,
		AlphaMode:   "opaque",
		DoubleSided: true,
	},
	{
		Name:        "rubber",
		Category:    MaterialCategoryNatural,
		Description: "Vulcanized matte black rubber",
		BaseColor:   [4]float64{0.040, 0.042, 0.045, 1.0},
		Metallic:    0.0,
		Roughness:   0.72,
		IOR:         1.52,
		AlphaMode:   "opaque",
	},
	{
		Name:               "plastic-gloss",
		Category:           MaterialCategoryNatural,
		Description:        "Injection-molded glossy ABS plastic",
		BaseColor:          [4]float64{0.620, 0.120, 0.120, 1.0},
		Metallic:           0.0,
		Roughness:          0.15,
		IOR:                1.46,
		Clearcoat:          0.35,
		ClearcoatRoughness: 0.08,
		AlphaMode:          "opaque",
	},
	{
		Name:        "plastic-matte",
		Category:    MaterialCategoryNatural,
		Description: "Bead-textured matte polymer",
		BaseColor:   [4]float64{0.420, 0.440, 0.460, 1.0},
		Metallic:    0.0,
		Roughness:   0.62,
		IOR:         1.46,
		AlphaMode:   "opaque",
	},

	// Glass / Emissive / Sci-Fi
	{
		Name:         "clear-glass",
		Category:     MaterialCategorySciFi,
		Description:  "Optical crown glass (IOR 1.5, alpha blend)",
		BaseColor:    [4]float64{0.950, 0.980, 0.980, 0.18},
		Metallic:     0.0,
		Roughness:    0.04,
		IOR:          1.5,
		Transmission: 0.92,
		AlphaMode:    "blend",
		DoubleSided:  true,
	},
	{
		Name:         "frosted-glass",
		Category:     MaterialCategorySciFi,
		Description:  "Acid-etched translucent frosted glass",
		BaseColor:    [4]float64{0.900, 0.940, 0.960, 0.45},
		Metallic:     0.0,
		Roughness:    0.38,
		IOR:          1.5,
		Transmission: 0.72,
		AlphaMode:    "blend",
		DoubleSided:  true,
	},
	{
		Name:             "neon-cyan",
		Category:         MaterialCategorySciFi,
		Description:      "Emissive cyan neon light strip",
		BaseColor:        [4]float64{0.050, 0.850, 0.950, 1.0},
		Metallic:         0.0,
		Roughness:        0.20,
		IOR:              1.5,
		AlphaMode:        "opaque",
		Emissive:         [3]float64{0.040, 0.880, 1.000},
		EmissiveStrength: 3.0,
	},
	{
		Name:             "neon-magenta",
		Category:         MaterialCategorySciFi,
		Description:      "Emissive magenta neon light strip",
		BaseColor:        [4]float64{0.920, 0.060, 0.680, 1.0},
		Metallic:         0.0,
		Roughness:        0.20,
		IOR:              1.5,
		AlphaMode:        "opaque",
		Emissive:         [3]float64{1.000, 0.050, 0.720},
		EmissiveStrength: 3.0,
	},
	{
		Name:             "hologram",
		Category:         MaterialCategorySciFi,
		Description:      "Translucent emissive holographic projection",
		BaseColor:        [4]float64{0.120, 0.750, 0.980, 0.38},
		Metallic:         0.0,
		Roughness:        0.18,
		IOR:              1.35,
		AlphaMode:        "blend",
		DoubleSided:      true,
		Emissive:         [3]float64{0.100, 0.780, 1.000},
		EmissiveStrength: 2.2,
	},
	{
		Name:             "lava-glow",
		Category:         MaterialCategorySciFi,
		Description:      "Incandescent molten basalt crust",
		BaseColor:        [4]float64{0.120, 0.045, 0.030, 1.0},
		Metallic:         0.0,
		Roughness:        0.76,
		IOR:              1.5,
		AlphaMode:        "opaque",
		Emissive:         [3]float64{1.000, 0.240, 0.020},
		EmissiveStrength: 4.0,
	},

	// Character (metallic 0; shading roles for material -export)
	{
		Name:        "skin",
		Category:    MaterialCategoryCharacter,
		Description: "Light-medium human skin with subsurface scattering",
		BaseColor:   [4]float64{0.694, 0.391, 0.275, 1.0},
		Metallic:    0.0,
		Roughness:   0.45,
		IOR:         1.4,
		AlphaMode:   "opaque",
		Shading:     characterShading(ShadingSkin),
	},
	{
		Name:               "eye",
		Category:           MaterialCategoryCharacter,
		Description:        "Eyeball: sclera under a clear, wet cornea",
		BaseColor:          [4]float64{0.800, 0.770, 0.730, 1.0},
		Metallic:           0.0,
		Roughness:          0.25,
		IOR:                1.376,
		Clearcoat:          1.0,
		ClearcoatRoughness: 0.02,
		AlphaMode:          "opaque",
		Shading:            characterShading(ShadingEye),
	},
	{
		Name:        "hair",
		Category:    MaterialCategoryCharacter,
		Description: "Dark brown keratin hair with shifted highlights",
		BaseColor:   [4]float64{0.085, 0.045, 0.024, 1.0},
		Metallic:    0.0,
		Roughness:   0.40,
		IOR:         1.55,
		AlphaMode:   "opaque",
		DoubleSided: true,
		Shading:     characterShading(ShadingHair),
	},
}

func characterShading(role string) *CharacterShading {
	s := DefaultCharacterShading(role)
	return &s
}

// MaterialPresets returns presets matching category (or all presets when category is empty).
func MaterialPresets(category MaterialCategory) []MaterialPreset {
	out := make([]MaterialPreset, 0, len(calibratedMaterialPresets))
	for _, p := range calibratedMaterialPresets {
		if category == "" || p.Category == category {
			out = append(out, p)
		}
	}
	return out
}

// MaterialPresetNames returns all preset names in canonical order.
func MaterialPresetNames() []string {
	out := make([]string, len(calibratedMaterialPresets))
	for i, p := range calibratedMaterialPresets {
		out[i] = p.Name
	}
	return out
}

// LookupMaterialPreset looks up a calibrated preset by name (case-insensitive).
func LookupMaterialPreset(name string) (MaterialPreset, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	for _, p := range calibratedMaterialPresets {
		if p.Name == key {
			return p, true
		}
	}
	return MaterialPreset{}, false
}

// MaterialAdjustOptions holds optional non-destructive overrides applied on top of a preset.
type MaterialAdjustOptions struct {
	// Tint is an optional sRGB hex color (#RRGGBB or #RRGGBBAA) whose linear RGB
	// multiplies the preset's BaseColor.
	Tint string
	// RoughnessDelta is added to the preset's Roughness and clamped to [0, 1].
	RoughnessDelta float64
	// EmissiveScale multiplies the preset's emissive output when HasEmissiveScale is true.
	EmissiveScale    float64
	HasEmissiveScale bool
}

// MaterialApplyOptions configures ApplyMaterialPreset.
type MaterialApplyOptions struct {
	Preset string
	// Slot optionally selects one material slot by exact name or 0-based index.
	// When empty, every material slot in the model is updated.
	Slot string
	MaterialAdjustOptions
}

// MaterialApplyReport summarizes what ApplyMaterialPreset changed.
type MaterialApplyReport struct {
	Preset        string   `json:"preset"`
	Category      string   `json:"category"`
	TotalSlots    int      `json:"totalSlots"`
	MatchedSlots  []string `json:"matchedSlots"`
	ModifiedParts int      `json:"modifiedParts"`
}

// SwatchReport summarizes a generated lookdev material swatch GLB.
type SwatchReport struct {
	Preset    string `json:"preset"`
	Category  string `json:"category"`
	Vertices  int    `json:"vertices"`
	Triangles int    `json:"triangles"`
}

// ResolveMaterialPreset converts a preset and optional adjustments into a scenemodel.Material.
func ResolveMaterialPreset(preset MaterialPreset, adj MaterialAdjustOptions) (scenemodel.Material, error) {
	if math.IsNaN(adj.RoughnessDelta) || math.IsInf(adj.RoughnessDelta, 0) {
		return scenemodel.Material{}, fmt.Errorf("roughness-delta must be finite, got %v", adj.RoughnessDelta)
	}
	emScale := 1.0
	if adj.HasEmissiveScale {
		if math.IsNaN(adj.EmissiveScale) || math.IsInf(adj.EmissiveScale, 0) || adj.EmissiveScale < 0 {
			return scenemodel.Material{}, fmt.Errorf("emissive-scale must be finite and >= 0, got %v", adj.EmissiveScale)
		}
		emScale = adj.EmissiveScale
	}

	r, g, b, a := preset.BaseColor[0], preset.BaseColor[1], preset.BaseColor[2], preset.BaseColor[3]
	if strings.TrimSpace(adj.Tint) != "" {
		tr, tg, tb, ta, hasA, err := scenelod.ParseHexColorRGBA(adj.Tint)
		if err != nil {
			return scenemodel.Material{}, fmt.Errorf("tint: %w", err)
		}
		r = authormorph.Clamp01(r * srgbChannelToLinear(tr))
		g = authormorph.Clamp01(g * srgbChannelToLinear(tg))
		b = authormorph.Clamp01(b * srgbChannelToLinear(tb))
		if hasA {
			a = authormorph.Clamp01(a * ta)
		}
	}

	alphaMode, err := scenelod.ParseAlphaMode(preset.AlphaMode)
	if err != nil {
		return scenemodel.Material{}, err
	}

	strength := preset.EmissiveStrength
	if strength == 0 && (preset.Emissive[0] > 0 || preset.Emissive[1] > 0 || preset.Emissive[2] > 0) {
		strength = 1.0
	}
	emMult := strength * emScale

	mat := scenemodel.Material{
		Name:               preset.Name,
		BaseColor:          math3d.Vec4{X: float32(r), Y: float32(g), Z: float32(b), W: float32(a)},
		Metallic:           float32(authormorph.Clamp01(preset.Metallic)),
		Roughness:          float32(authormorph.Clamp01(preset.Roughness + adj.RoughnessDelta)),
		IOR:                float32(preset.IOR),
		Transmission:       float32(authormorph.Clamp01(preset.Transmission)),
		Clearcoat:          float32(authormorph.Clamp01(preset.Clearcoat)),
		ClearcoatRoughness: float32(authormorph.Clamp01(preset.ClearcoatRoughness)),
		AlphaMode:          alphaMode,
		DoubleSided:        preset.DoubleSided,
		Emissive: math3d.Vec3{
			X: float32(preset.Emissive[0] * emMult),
			Y: float32(preset.Emissive[1] * emMult),
			Z: float32(preset.Emissive[2] * emMult),
		},
	}
	if alphaMode == render3d.AlphaMask {
		mat.AlphaCutoff = 0.5
	}
	return mat, nil
}

// ApplyMaterialPreset applies a calibrated PBR preset to all material slots or one
// named/indexed slot in b, preserving geometry, UVs, skinning, animations and unrelated slots.
func ApplyMaterialPreset(b *scenemodel.Built, opts MaterialApplyOptions) (MaterialApplyReport, error) {
	var rep MaterialApplyReport
	if b == nil {
		return rep, errors.New("author: nil built scene")
	}
	preset, ok := LookupMaterialPreset(opts.Preset)
	if !ok {
		return rep, fmt.Errorf("unknown material preset %q (available: %s)", opts.Preset, strings.Join(MaterialPresetNames(), ", "))
	}
	resolved, err := ResolveMaterialPreset(preset, opts.MaterialAdjustOptions)
	if err != nil {
		return rep, err
	}

	hydrateBuiltMaterialNames(b)

	type slotEntry struct {
		index int
		id    uint32
		name  string
	}
	var slots []slotEntry
	seenID := map[uint32]bool{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !seenID[p.MaterialID] {
				seenID[p.MaterialID] = true
				slots = append(slots, slotEntry{
					index: len(slots),
					id:    p.MaterialID,
					name:  p.Material.Name,
				})
			}
		}
	}

	rep.Preset = preset.Name
	rep.Category = string(preset.Category)
	rep.TotalSlots = len(slots)

	if len(slots) == 0 {
		return rep, errors.New("model has no material slots")
	}

	selectedIDs := map[uint32]bool{}
	slotFilter := strings.TrimSpace(opts.Slot)
	if slotFilter == "" {
		for _, s := range slots {
			selectedIDs[s.id] = true
			rep.MatchedSlots = append(rep.MatchedSlots, s.name)
		}
	} else {
		// Exact slot name match first.
		for _, s := range slots {
			if s.name == slotFilter {
				selectedIDs[s.id] = true
				rep.MatchedSlots = append(rep.MatchedSlots, s.name)
			}
		}
		// Fallback to 0-based numeric slot index.
		if len(selectedIDs) == 0 {
			if idx, perr := strconv.Atoi(slotFilter); perr == nil {
				if idx < 0 || idx >= len(slots) {
					return rep, fmt.Errorf("material slot index %d out of range [0, %d] (available: %s)", idx, len(slots)-1, formatSlotChoices(slots))
				}
				s := slots[idx]
				selectedIDs[s.id] = true
				rep.MatchedSlots = append(rep.MatchedSlots, s.name)
			} else {
				return rep, fmt.Errorf("material slot %q not found (available: %s)", slotFilter, formatSlotChoices(slots))
			}
		}
	}

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !selectedIDs[p.MaterialID] {
				continue
			}
			updated := resolved
			if p.Material.Name != "" {
				updated.Name = p.Material.Name
			}
			p.Material = updated
			rep.ModifiedParts++
		}
	}
	return rep, nil
}

func formatSlotChoices[T interface {
	~struct {
		index int
		id    uint32
		name  string
	}
}](slots []T) string {
	parts := make([]string, len(slots))
	for i, s := range slots {
		v := struct {
			index int
			id    uint32
			name  string
		}(s)
		parts[i] = fmt.Sprintf("%d:%s", v.index, v.name)
	}
	return strings.Join(parts, ", ")
}

// hydrateBuiltMaterialNames fills empty Material.Name fields from source glTF materials
// or a stable material_<id> fallback so slot selection matches kiln matops list.
func hydrateBuiltMaterialNames(b *scenemodel.Built) {
	if b == nil {
		return
	}
	partNames := map[*scenemodel.Part]string{}
	if len(b.Models) > 0 {
		byNode := make(map[*scene3d.Node]*scenemodel.Drawable, len(b.Drawables))
		for _, d := range b.Drawables {
			if d != nil && d.Node != nil {
				byNode[d.Node] = d
			}
		}
		modelKeys := make([]string, 0, len(b.Models))
		for k := range b.Models {
			modelKeys = append(modelKeys, k)
		}
		sort.Strings(modelKeys)
		for _, mk := range modelKeys {
			m := b.Models[mk]
			if m == nil || m.Doc == nil {
				continue
			}
			for ni, n := range m.Nodes {
				if n == nil || ni >= len(m.Doc.Nodes) {
					continue
				}
				d := byNode[n]
				if d == nil {
					continue
				}
				meshIdx := m.Doc.Nodes[ni].Mesh
				if meshIdx < 0 || meshIdx >= len(m.Doc.Meshes) {
					continue
				}
				var mats []int
				for _, prim := range m.Doc.Meshes[meshIdx].Primitives {
					if prim.Mode == gltf.ModeTriangles || prim.Mode == gltf.ModeTriangleStrip || prim.Mode == gltf.ModeTriangleFan {
						mats = append(mats, prim.Material)
					}
				}
				if len(mats) != len(d.Parts) {
					continue
				}
				for pi, mi := range mats {
					if mi < 0 || mi >= len(m.Doc.Materials) {
						continue
					}
					name := m.Doc.Materials[mi].Name
					if name == "" {
						name = fmt.Sprintf("material_%d", mi)
					}
					partNames[&d.Parts[pi]] = name
				}
			}
		}
	}

	idNames := map[uint32]string{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.Material.Name != "" {
				if _, ok := idNames[p.MaterialID]; !ok {
					idNames[p.MaterialID] = p.Material.Name
				}
				continue
			}
			if n := partNames[p]; n != "" {
				p.Material.Name = n
				if _, ok := idNames[p.MaterialID]; !ok {
					idNames[p.MaterialID] = n
				}
				continue
			}
			if n, ok := idNames[p.MaterialID]; ok {
				p.Material.Name = n
			} else {
				n = fmt.Sprintf("material_%d", p.MaterialID)
				p.Material.Name = n
				idNames[p.MaterialID] = n
			}
		}
	}
}

// BuildMaterialSwatch generates a deterministic lookdev shader-ball orb with the given
// calibrated PBR preset applied, resting on y = 0 with smooth normals, UVs and tangents.
func BuildMaterialSwatch(presetName string, adj MaterialAdjustOptions) (*scenemodel.Built, SwatchReport, error) {
	var rep SwatchReport
	preset, ok := LookupMaterialPreset(presetName)
	if !ok {
		return nil, rep, fmt.Errorf("unknown material preset %q (available: %s)", presetName, strings.Join(MaterialPresetNames(), ", "))
	}
	mat, err := ResolveMaterialPreset(preset, adj)
	if err != nil {
		return nil, rep, err
	}

	const (
		segments = 48
		rings    = 32
		radius   = 0.5
		centerY  = 0.5
	)

	vertCount := (rings + 1) * (segments + 1)
	positions := make([]math3d.Vec3, 0, vertCount)
	normals := make([]math3d.Vec3, 0, vertCount)
	uvs := make([]math3d.Vec2, 0, vertCount)
	tangents := make([]math3d.Vec4, 0, vertCount)

	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi // 0 at +Y pole, pi at -Y pole
		sinPhi := math.Sin(phi)
		cosPhi := math.Cos(phi)

		for s := 0; s <= segments; s++ {
			u := float64(s) / float64(segments)
			theta := u * 2.0 * math.Pi
			sinTheta := math.Sin(theta)
			cosTheta := math.Cos(theta)

			nx := sinPhi * cosTheta
			ny := cosPhi
			nz := sinPhi * sinTheta

			positions = append(positions, math3d.Vec3{
				X: float32(radius * nx),
				Y: float32(centerY + radius*ny),
				Z: float32(radius * nz),
			})
			normals = append(normals, math3d.Vec3{
				X: float32(nx),
				Y: float32(ny),
				Z: float32(nz),
			})
			uvs = append(uvs, math3d.Vec2{
				X: float32(u),
				Y: float32(v),
			})
			// Tangent along increasing theta (longitude): (-sinTheta, 0, cosTheta).
			tangents = append(tangents, math3d.Vec4{
				X: float32(-sinTheta),
				Y: 0,
				Z: float32(cosTheta),
				W: 1,
			})
		}
	}

	indices := make([]uint32, 0, rings*segments*6)
	stride := uint32(segments + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segments; s++ {
			a := uint32(r)*stride + uint32(s)
			b := a + stride
			c := b + 1
			d := a + 1
			if r < rings-1 {
				indices = append(indices, a, c, b)
			}
			if r > 0 {
				indices = append(indices, a, d, c)
			}
		}
	}

	nodeName := "swatch_" + strings.ReplaceAll(preset.Name, "-", "_")
	node := scene3d.NewNode(nodeName)
	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Tangents:  tangents,
		Indices:   indices,
	}
	built := &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{Objects: map[string]*scene3d.Node{nodeName: node}},
		Drawables: []*scenemodel.Drawable{
			{
				Object: nodeName,
				Node:   node,
				Parts: []scenemodel.Part{
					{
						Mesh:       mesh,
						MeshID:     1,
						Material:   mat,
						MaterialID: 1,
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
	rep = SwatchReport{
		Preset:    preset.Name,
		Category:  string(preset.Category),
		Vertices:  len(positions),
		Triangles: len(indices) / 3,
	}
	return built, rep, nil
}

func srgbChannelToLinear(c float64) float64 {
	c = authormorph.Clamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}
