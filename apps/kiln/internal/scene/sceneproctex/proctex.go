package sceneproctex

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ProcTexPreset identifies a built-in deterministic procedural PBR surface preset.
type ProcTexPreset string

const (
	PresetBrushedMetal ProcTexPreset = "brushed-metal"
	PresetPaintedMetal ProcTexPreset = "painted-metal"
	PresetLeather      ProcTexPreset = "leather"
	PresetWood         ProcTexPreset = "wood"
	PresetFabric       ProcTexPreset = "fabric"
	PresetStone        ProcTexPreset = "stone"
	PresetBrick        ProcTexPreset = "brick"
	PresetTiles        ProcTexPreset = "tiles"
	PresetPlanks       ProcTexPreset = "planks"
	PresetCobblestone  ProcTexPreset = "cobblestone"
	PresetMetalPlate   ProcTexPreset = "metal-plate"
	PresetStylizedFlat ProcTexPreset = "stylized-flat"
	PresetStylizedToon ProcTexPreset = "stylized-toon"
	PresetConcrete     ProcTexPreset = "concrete"
	PresetBark         ProcTexPreset = "bark"
	PresetSandRipples  ProcTexPreset = "sand-ripples"
	PresetHexScifi     ProcTexPreset = "hex-scifi"
)

var InternalProcTexPresets = []ProcTexPreset{
	PresetBrushedMetal, PresetPaintedMetal, PresetLeather, PresetWood, PresetFabric, PresetStone,
	PresetBrick, PresetTiles, PresetPlanks, PresetCobblestone, PresetMetalPlate, PresetStylizedFlat, PresetStylizedToon,
	PresetConcrete, PresetBark, PresetSandRipples, PresetHexScifi,
}

// ProcTexPresets returns the canonical ordered list of built-in procedural PBR preset names.
func ProcTexPresets() []string {
	out := make([]string, len(InternalProcTexPresets))
	for i, p := range InternalProcTexPresets {
		out[i] = string(p)
	}
	return out
}

// ParseProcTexPreset validates and normalizes a procedural PBR preset name.
func ParseProcTexPreset(name string) (ProcTexPreset, error) {
	p := ProcTexPreset(strings.ToLower(strings.TrimSpace(name)))
	if slices.Contains(InternalProcTexPresets, p) {
		return p, nil
	}
	return "", fmt.Errorf("unknown procedural material preset %q (valid: %s)", name, strings.Join(ProcTexPresets(), ", "))
}

// ParseTextureSize parses a texture size written N (square) or WxH, each side a power of two from 64 to MaxTextureSize.
func ParseTextureSize(s string) (w, h int, err error) {
	ws, hs, wide := strings.Cut(strings.ToLower(strings.TrimSpace(s)), "x")
	w, err1 := strconv.Atoi(ws)
	h, err2 := w, error(nil)
	if wide {
		h, err2 = strconv.Atoi(hs)
	}
	if err1 != nil || err2 != nil || !scenecore5.IsValidTextureSize(w) || !scenecore5.IsValidTextureSize(h) {
		return 0, 0, fmt.Errorf("size must be N or WxH with powers of two from 64 to %d, got %q", scenecore3.MaxTextureSize, s)
	}
	return w, h, nil
}

// ParseHexColorRGB parses a CSS hex color (#rgb or #rrggbb) into sRGB components in [0, 1].
func ParseHexColorRGB(s string) ([3]float64, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	switch len(raw) {
	case 3:
		r, err1 := strconv.ParseUint(raw[0:1]+raw[0:1], 16, 8)
		g, err2 := strconv.ParseUint(raw[1:2]+raw[1:2], 16, 8)
		b, err3 := strconv.ParseUint(raw[2:3]+raw[2:3], 16, 8)
		if err1 != nil || err2 != nil || err3 != nil {
			return [3]float64{}, fmt.Errorf("invalid hex color %q", s)
		}
		return [3]float64{float64(r) / 255.0, float64(g) / 255.0, float64(b) / 255.0}, nil
	case 6:
		r, err1 := strconv.ParseUint(raw[0:2], 16, 8)
		g, err2 := strconv.ParseUint(raw[2:4], 16, 8)
		b, err3 := strconv.ParseUint(raw[4:6], 16, 8)
		if err1 != nil || err2 != nil || err3 != nil {
			return [3]float64{}, fmt.Errorf("invalid hex color %q", s)
		}
		return [3]float64{float64(r) / 255.0, float64(g) / 255.0, float64(b) / 255.0}, nil
	default:
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #rrggbb or #rgb)", s)
	}
}

// ProcTexResult holds the synthesized deterministic PBR maps and summary statistics.
type ProcTexResult struct {
	Preset ProcTexPreset
	// Name is the preset's name or the stack's.
	Name string
	// Width and Height are the maps' size in texels.
	Width, Height int
	Seed          int64
	BaseColor     *image.NRGBA // sRGB albedo
	Normal        *image.NRGBA // glTF +Y tangent-space normal map (RNM-blended with BaseNormalMap if provided)
	ORM           *image.NRGBA // Linear packed R=AO, G=Roughness, B=Metallic
	// HeightMap is the stack's height field, normalized to its full 16-bit range.
	HeightMap *image.Gray16
	// Emissive is the sRGB emission map, nil when the stack gives off no light.
	Emissive      *image.NRGBA
	MeanRoughness float64
	MeanMetallic  float64
	MeanAO        float64
	MeanWear      float64
	MeanGrime     float64
	// Strips are a trim sheet's bands, top first.
	Strips []scenecore3.TrimStrip
}

type PresetSpec struct {
	BaseColor      [3]float64 `json:"-" yaml:"-" xml:"-"` // sRGB [0,1]
	SecondaryColor [3]float64 // sRGB [0,1] (bare metal for painted-metal, grain/highlight for others)
	GrimeColor     [3]float64 `json:"-" yaml:"-" xml:"-"` // sRGB [0,1]
	RoughMin       float64    `json:"-" yaml:"-" xml:"-"`
	RoughMax       float64    `json:"-" yaml:"-" xml:"-"`
	Metallic       float64
	WearRoughness  float64
	WearMetallic   float64 `json:"-" yaml:"-" xml:"-"`
	BumpStrength   float64 `json:"-" yaml:"-" xml:"-"`
	EdgeWear       float64
	CreviceGrime   float64
	Chip           bool `json:"-" yaml:"-" xml:"-"` // edge wear chips through to a recessed substrate instead of polishing
}

func DefaultPresetSpec(p ProcTexPreset) (PresetSpec, error) {
	switch p {
	case PresetBrushedMetal:
		return PresetSpec{
			BaseColor:      [3]float64{0.72, 0.75, 0.78},
			SecondaryColor: [3]float64{0.88, 0.90, 0.93},
			GrimeColor:     [3]float64{0.18, 0.19, 0.21},
			RoughMin:       0.20,
			RoughMax:       0.40,
			Metallic:       0.94,
			WearRoughness:  0.14,
			WearMetallic:   0.98,
			BumpStrength:   0.35,
			EdgeWear:       0.35,
			CreviceGrime:   0.30,
		}, nil
	case PresetPaintedMetal:
		return PresetSpec{
			BaseColor:      [3]float64{0.23, 0.36, 0.48},
			SecondaryColor: [3]float64{0.74, 0.77, 0.80},
			GrimeColor:     [3]float64{0.15, 0.13, 0.11},
			RoughMin:       0.32,
			RoughMax:       0.48,
			Metallic:       0.05,
			WearRoughness:  0.22,
			WearMetallic:   0.92,
			BumpStrength:   0.45,
			EdgeWear:       0.75,
			CreviceGrime:   0.50,
			Chip:           true,
		}, nil
	case PresetLeather:
		return PresetSpec{
			BaseColor:      [3]float64{0.42, 0.27, 0.16},
			SecondaryColor: [3]float64{0.58, 0.40, 0.25},
			GrimeColor:     [3]float64{0.14, 0.09, 0.06},
			RoughMin:       0.45,
			RoughMax:       0.74,
			Metallic:       0.0,
			WearRoughness:  0.34,
			WearMetallic:   0.0,
			BumpStrength:   0.85,
			EdgeWear:       0.40,
			CreviceGrime:   0.35,
		}, nil
	case PresetWood:
		return PresetSpec{
			BaseColor:      [3]float64{0.52, 0.35, 0.21},
			SecondaryColor: [3]float64{0.28, 0.17, 0.09},
			GrimeColor:     [3]float64{0.15, 0.11, 0.07},
			RoughMin:       0.42,
			RoughMax:       0.76,
			Metallic:       0.0,
			WearRoughness:  0.36,
			WearMetallic:   0.0,
			BumpStrength:   0.55,
			EdgeWear:       0.30,
			CreviceGrime:   0.35,
		}, nil
	case PresetFabric:
		return PresetSpec{
			BaseColor:      [3]float64{0.30, 0.36, 0.44},
			SecondaryColor: [3]float64{0.44, 0.50, 0.58},
			GrimeColor:     [3]float64{0.14, 0.16, 0.19},
			RoughMin:       0.78,
			RoughMax:       0.96,
			Metallic:       0.0,
			WearRoughness:  0.88,
			WearMetallic:   0.0,
			BumpStrength:   0.75,
			EdgeWear:       0.20,
			CreviceGrime:   0.30,
		}, nil
	case PresetStone:
		return PresetSpec{
			BaseColor:      [3]float64{0.51, 0.50, 0.47},
			SecondaryColor: [3]float64{0.68, 0.66, 0.62},
			GrimeColor:     [3]float64{0.21, 0.21, 0.17},
			RoughMin:       0.72,
			RoughMax:       0.95,
			Metallic:       0.0,
			WearRoughness:  0.65,
			WearMetallic:   0.0,
			BumpStrength:   1.0,
			EdgeWear:       0.35,
			CreviceGrime:   0.50,
		}, nil
	case PresetBrick:
		return PresetSpec{
			BaseColor:      [3]float64{0.55, 0.24, 0.16},
			SecondaryColor: [3]float64{0.72, 0.69, 0.63},
			GrimeColor:     [3]float64{0.16, 0.13, 0.11},
			RoughMin:       0.72,
			RoughMax:       0.95,
			WearRoughness:  0.80,
			BumpStrength:   1.0,
			EdgeWear:       0.30,
			CreviceGrime:   0.50,
		}, nil
	case PresetTiles:
		return PresetSpec{
			BaseColor:      [3]float64{0.86, 0.85, 0.82},
			SecondaryColor: [3]float64{0.42, 0.41, 0.39},
			GrimeColor:     [3]float64{0.18, 0.17, 0.16},
			RoughMin:       0.12,
			RoughMax:       0.90,
			WearRoughness:  0.30,
			BumpStrength:   0.8,
			EdgeWear:       0.20,
			CreviceGrime:   0.45,
		}, nil
	case PresetPlanks:
		return PresetSpec{
			BaseColor:      [3]float64{0.60, 0.42, 0.26},
			SecondaryColor: [3]float64{0.36, 0.23, 0.13},
			GrimeColor:     [3]float64{0.12, 0.09, 0.06},
			RoughMin:       0.45,
			RoughMax:       0.75,
			WearRoughness:  0.38,
			BumpStrength:   0.8,
			EdgeWear:       0.30,
			CreviceGrime:   0.40,
		}, nil
	case PresetCobblestone:
		return PresetSpec{
			BaseColor:      [3]float64{0.50, 0.49, 0.46},
			SecondaryColor: [3]float64{0.30, 0.26, 0.21},
			GrimeColor:     [3]float64{0.14, 0.12, 0.10},
			RoughMin:       0.70,
			RoughMax:       0.95,
			WearRoughness:  0.60,
			BumpStrength:   1.2,
			EdgeWear:       0.30,
			CreviceGrime:   0.55,
		}, nil
	case PresetMetalPlate:
		return PresetSpec{
			BaseColor:      [3]float64{0.55, 0.57, 0.60},
			SecondaryColor: [3]float64{0.82, 0.84, 0.86},
			GrimeColor:     [3]float64{0.14, 0.14, 0.15},
			RoughMin:       0.30,
			RoughMax:       0.55,
			Metallic:       0.90,
			WearRoughness:  0.20,
			WearMetallic:   0.95,
			BumpStrength:   0.7,
			EdgeWear:       0.40,
			CreviceGrime:   0.45,
		}, nil
	case PresetStylizedFlat:
		return PresetSpec{
			BaseColor:      [3]float64{0.36, 0.55, 0.42},
			SecondaryColor: [3]float64{0.62, 0.80, 0.60},
			GrimeColor:     [3]float64{0.16, 0.25, 0.20},
			RoughMin:       0.90,
			RoughMax:       0.90,
			WearRoughness:  0.90,
			BumpStrength:   0.5,
		}, nil
	case PresetStylizedToon:
		return PresetSpec{
			BaseColor:      [3]float64{0.85, 0.45, 0.30},
			SecondaryColor: [3]float64{0.98, 0.80, 0.55},
			GrimeColor:     [3]float64{0.35, 0.12, 0.10},
			RoughMin:       0.85,
			RoughMax:       0.85,
			WearRoughness:  0.85,
			BumpStrength:   0.3,
		}, nil
	case PresetConcrete:
		return PresetSpec{
			BaseColor:      [3]float64{0.51, 0.505, 0.49},
			SecondaryColor: [3]float64{0.62, 0.61, 0.58},
			GrimeColor:     [3]float64{0.28, 0.27, 0.25},
			RoughMin:       0.72,
			RoughMax:       0.92,
			WearRoughness:  0.70,
			BumpStrength:   4.0,
			EdgeWear:       0.25,
			CreviceGrime:   0.45,
		}, nil
	case PresetBark:
		return PresetSpec{
			BaseColor:      [3]float64{0.34, 0.25, 0.18},
			SecondaryColor: [3]float64{0.10, 0.07, 0.05},
			GrimeColor:     [3]float64{0.30, 0.36, 0.24},
			RoughMin:       0.78,
			RoughMax:       0.96,
			WearRoughness:  0.80,
			BumpStrength:   2.4,
			CreviceGrime:   0.40,
		}, nil
	case PresetSandRipples:
		return PresetSpec{
			BaseColor:      [3]float64{0.84, 0.74, 0.54},
			SecondaryColor: [3]float64{0.63, 0.51, 0.34},
			GrimeColor:     [3]float64{0.45, 0.36, 0.24},
			RoughMin:       0.76,
			RoughMax:       0.90,
			WearRoughness:  0.80,
			BumpStrength:   2.2,
			CreviceGrime:   0.30,
		}, nil
	case PresetHexScifi:
		return PresetSpec{
			BaseColor:      [3]float64{0.25, 0.27, 0.30},
			SecondaryColor: [3]float64{0.68, 0.72, 0.78},
			GrimeColor:     [3]float64{0.08, 0.11, 0.14},
			RoughMin:       0.30,
			RoughMax:       0.48,
			Metallic:       0.84,
			WearRoughness:  0.18,
			WearMetallic:   0.95,
			BumpStrength:   1.8,
			EdgeWear:       0.45,
			CreviceGrime:   0.40,
		}, nil
	default:
		return PresetSpec{}, fmt.Errorf("unknown procedural material preset %q", p)
	}
}

// BlendNormalsRNM combines a base tangent-space normal with a detail tangent-space normal
// using Reoriented Normal Mapping (RNM, Barré-Brisebois & Hill). Both inputs and output
// are unit vectors in glTF tangent space (+Z pointing outward from the surface).
func BlendNormalsRNM(base, detail [3]float64) [3]float64 {
	b := scenesculpt.Unit3(base)
	d := scenesculpt.Unit3(detail)
	t := [3]float64{b[0], b[1], b[2] + 1.0}
	u := [3]float64{-d[0], -d[1], d[2]}
	if t[2] <= 1e-6 {
		return d
	}
	k := (t[0]*u[0] + t[1]*u[1] + t[2]*u[2]) / t[2]
	r := [3]float64{
		t[0]*k - u[0],
		t[1]*k - u[1],
		t[2]*k - u[2],
	}
	return scenesculpt.Unit3(r)
}

type TexelSurface struct {
	ColorLin    [3]float64 `json:"-" yaml:"-" xml:"-"`
	EmissiveLin [3]float64 `json:"-" yaml:"-" xml:"-"`
	Roughness   float64
	Metallic    float64 `json:"-" yaml:"-" xml:"-"`
	Height      float64
	DetailTone  float64 // [-1, 1] relative luminance shift for modulating baked BaseColorMap
}

// ApplyProcTexToBuilt assigns res's BaseColor, Normal, and packed ORM textures to every drawable part
// in b (optionally regenerating glTF tangents on parts with UVs). If repeat is true, textures use
// repeating linear samplers; otherwise clamped linear samplers.
func ApplyProcTexToBuilt(b *scenemodel.Built, res *ProcTexResult, name string, repeat bool) error {
	if b == nil {
		return errors.New("proctex: nil built scene")
	}
	if res == nil {
		return errors.New("proctex: nil procedural texture result")
	}
	if name == "" {
		name = res.Name
	}
	sampler := render3d.SamplerLinearClamp()
	if repeat {
		sampler = render3d.SamplerLinearRepeat()
	}
	baseTex := &scenemodel.Texture{
		Name:    name + "_baseColor",
		Image:   res.BaseColor,
		Sampler: sampler,
		Mipmaps: true,
	}
	normTex := &scenemodel.Texture{
		Name:    name + "_normal",
		Image:   res.Normal,
		Sampler: sampler,
		Mipmaps: true,
	}
	ormTex := &scenemodel.Texture{
		Name:    name + "_orm",
		Image:   res.ORM,
		Sampler: sampler,
		Mipmaps: true,
	}
	var emisTex *scenemodel.Texture
	if res.Emissive != nil {
		emisTex = &scenemodel.Texture{
			Name:    name + "_emissive",
			Image:   res.Emissive,
			Sampler: sampler,
			Mipmaps: true,
		}
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if emisTex != nil {
				p.Material.EmissiveTexture = emisTex
				p.Material.Emissive = math3d.Vec3{X: 1, Y: 1, Z: 1}
			}
			p.Material.BaseColorTexture = baseTex
			p.Material.BaseColor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
			p.Material.NormalTexture = normTex
			p.Material.NormalScale = 1
			p.Material.MetallicRoughnessTexture = ormTex
			p.Material.RoughnessTexture = nil
			p.Material.Roughness = 1
			p.Material.Metallic = 1
			p.Material.OcclusionTexture = ormTex
			p.Material.OcclusionStrength = 1
			p.VertexColors = nil
			p.Mesh.Colors = nil
			if len(p.Mesh.UVs) == len(p.Mesh.Positions) && len(p.Mesh.Positions) > 0 {
				_ = scenemesh.GltfTangents(&p.Mesh)
			}
		}
	}
	return nil
}

// FormatProcTexMaterialYAML returns a standard NSGo Game *.material.yaml referencing the synthesized PBR maps; emissiveRel is "" for a material that gives off no light. NSGo Game materials take no height map, so the height map is not referenced. A non-nil triplanar is the repeats per object-space metre along U and V of an object-space triplanar projection (uv.triplanar), which reads no mesh UVs.
func FormatProcTexMaterialYAML(name, baseColorRel, normalRel, ormRel, emissiveRel string, repeat bool, triplanar *[2]float64) string {
	var b strings.Builder
	fmt.Fprintf(&b, "type: material\n")
	fmt.Fprintf(&b, "version: 1\n")
	if name != "" {
		fmt.Fprintf(&b, "name: %q\n", name)
	}
	fmt.Fprintf(&b, "baseColor: '#ffffff'\n")
	fmt.Fprintf(&b, "texture: %q\n", baseColorRel)
	fmt.Fprintf(&b, "roughness: 1\n")
	fmt.Fprintf(&b, "metallic: 1\n")
	if normalRel != "" {
		fmt.Fprintf(&b, "normalMap:\n")
		fmt.Fprintf(&b, "  texture: %q\n", normalRel)
		fmt.Fprintf(&b, "  scale: 1\n")
	}
	if ormRel != "" {
		fmt.Fprintf(&b, "ormMap: %q\n", ormRel)
	}
	if emissiveRel != "" {
		// A strength makes NSGo Game emit the map at full white; without one the map is multiplied by no emission.
		fmt.Fprintf(&b, "emissiveMap:\n")
		fmt.Fprintf(&b, "  texture: %q\n", emissiveRel)
		fmt.Fprintf(&b, "  strength: 1\n")
	}
	if repeat {
		fmt.Fprintf(&b, "repeat: true\n")
	}
	if triplanar != nil {
		fmt.Fprintf(&b, "uv:\n")
		fmt.Fprintf(&b, "  triplanar: true\n")
		fmt.Fprintf(&b, "  scale: [%s, %s]\n", strconv.FormatFloat(triplanar[0], 'g', 6, 64), strconv.FormatFloat(triplanar[1], 'g', 6, 64))
	}
	return b.String()
}

// --- Deterministic periodic 2D noise and Voronoi primitives ---

func Hash2D(ix, iy int, seed uint64) float64 {
	h := scenesculpt.Splitmix64(uint64(int64(ix))*0x9e3779b185ebca87 ^ uint64(int64(iy))*0xc2b2ae3d27d4eb4f ^ seed)
	return float64(h>>11) * (1.0 / (1 << 53))
}

func ModInt(a, n int) int {
	r := a % n
	if r < 0 {
		r += n
	}
	return r
}

func MaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func Fade5(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func Smoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := scenesculpt.ClampF64((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func LerpF64(a, b, t float64) float64 {
	return a + (b-a)*t
}

func PeriodicValueNoiseAniso(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := Fade5(fx - float64(x0))
	ty := Fade5(fy - float64(y0))

	ix0 := ModInt(x0, px)
	ix1 := ModInt(x0+1, px)
	iy0 := ModInt(y0, py)
	iy1 := ModInt(y0+1, py)

	c00 := Hash2D(ix0, iy0, seed)
	c10 := Hash2D(ix1, iy0, seed)
	c01 := Hash2D(ix0, iy1, seed)
	c11 := Hash2D(ix1, iy1, seed)

	return LerpF64(LerpF64(c00, c10, tx), LerpF64(c01, c11, tx), ty)
}

func PeriodicFBMAniso(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, norm float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * PeriodicValueNoiseAniso(u, v, px<<i, py<<i, seed+uint64(i)*0x100000001b3)
		norm += amp
		amp *= 0.5
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func PeriodicFBM(u, v float64, period, octaves int, seed uint64) float64 {
	return PeriodicFBMAniso(u, v, period, period, octaves, seed)
}

// periodicVoronoi evaluates a seamlessly tileable 2D Voronoi field of period cells per UV unit,
// returning (f1, edgeDist = f2 - f1, cellHash).
func PeriodicVoronoi(u, v float64, period int, seed uint64) (f1, edgeDist, cellHash float64) {
	return PeriodicVoronoiAniso(u, v, period, period, seed)
}

// periodicVoronoiAniso is periodicVoronoi with px cells across U and py down V.
func PeriodicVoronoiAniso(u, v float64, px, py int, seed uint64) (f1, edgeDist, cellHash float64) {
	px, py = max(px, 1), max(py, 1)
	fx := u * float64(px)
	fy := v * float64(py)
	cx := int(math.Floor(fx))
	cy := int(math.Floor(fy))

	d1 := 1e9
	d2 := 1e9
	bestHash := 0.5
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			nx := cx + dx
			ny := cy + dy
			wx := ModInt(nx, px)
			wy := ModInt(ny, py)
			jx := Hash2D(wx, wy, seed^0x13579bdf)
			jy := Hash2D(wx, wy, seed^0x2468ace1)
			px := float64(nx) + 0.15 + 0.70*jx
			py := float64(ny) + 0.15 + 0.70*jy
			ddx := px - fx
			ddy := py - fy
			dist := math.Sqrt(ddx*ddx + ddy*ddy)
			if dist < d1 {
				d2 = d1
				d1 = dist
				bestHash = Hash2D(wx, wy, seed^0xfeedface)
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	return scenesculpt.ClampF64(d1, 0, 1), scenesculpt.ClampF64(d2-d1, 0, 1), bestHash
}

// --- Image sampling and color helpers ---

func samplePixelRGBA(img image.Image, x, y, tw, th int) [4]float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return [4]float64{1, 1, 1, 1}
	}
	if w == tw && h == th {
		return ColorToNormRGBA(img.At(b.Min.X+x, b.Min.Y+y))
	}
	// Bilinear sampling when mask resolution differs from the target's.
	fx := (float64(x)+0.5)*float64(w)/float64(tw) - 0.5
	fy := (float64(y)+0.5)*float64(h)/float64(th) - 0.5
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)
	cx0 := ClampInt(x0, 0, w-1)
	cx1 := ClampInt(x0+1, 0, w-1)
	cy0 := ClampInt(y0, 0, h-1)
	cy1 := ClampInt(y0+1, 0, h-1)
	c00 := ColorToNormRGBA(img.At(b.Min.X+cx0, b.Min.Y+cy0))
	c10 := ColorToNormRGBA(img.At(b.Min.X+cx1, b.Min.Y+cy0))
	c01 := ColorToNormRGBA(img.At(b.Min.X+cx0, b.Min.Y+cy1))
	c11 := ColorToNormRGBA(img.At(b.Min.X+cx1, b.Min.Y+cy1))
	var out [4]float64
	for i := 0; i < 4; i++ {
		out[i] = LerpF64(LerpF64(c00[i], c10[i], tx), LerpF64(c01[i], c11[i], tx), ty)
	}
	return out
}

func ColorToNormRGBA(c color.Color) [4]float64 {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	return [4]float64{
		float64(n.R) / 255.0,
		float64(n.G) / 255.0,
		float64(n.B) / 255.0,
		float64(n.A) / 255.0,
	}
}

func SampleGray(img image.Image, x, y, tw, th int) float64 {
	rgba := samplePixelRGBA(img, x, y, tw, th)
	return rgba[0]
}

func SampleNormal(img image.Image, x, y, tw, th int) [3]float64 {
	rgba := samplePixelRGBA(img, x, y, tw, th)
	return scenesculpt.Unit3([3]float64{
		rgba[0]*2.0 - 1.0,
		rgba[1]*2.0 - 1.0,
		rgba[2]*2.0 - 1.0,
	})
}

func SampleSRGBLinear(img image.Image, x, y, tw, th int) [3]float64 {
	rgba := samplePixelRGBA(img, x, y, tw, th)
	return SrgbVecToLinear([3]float64{rgba[0], rgba[1], rgba[2]})
}

func ClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func ClampRGB(c [3]float64) [3]float64 {
	return [3]float64{scenesculpt.ClampF64(c[0], 0, 1), scenesculpt.ClampF64(c[1], 0, 1), scenesculpt.ClampF64(c[2], 0, 1)}
}

func LerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{LerpF64(a[0], b[0], t), LerpF64(a[1], b[1], t), LerpF64(a[2], b[2], t)}
}

func ScaleRGB(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func srgbFloatToLinear(c float64) float64 {
	c = scenesculpt.ClampF64(c, 0, 1)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func SrgbVecToLinear(c [3]float64) [3]float64 {
	return [3]float64{srgbFloatToLinear(c[0]), srgbFloatToLinear(c[1]), srgbFloatToLinear(c[2])}
}

func LinearFloatToSRGBByte(c float64) uint8 {
	c = scenesculpt.ClampF64(c, 0, 1)
	var s float64
	if c <= 0.0031308 {
		s = c * 12.92
	} else {
		s = 1.055*math.Pow(c, 1.0/2.4) - 0.055
	}
	return uint8(math.Round(scenesculpt.ClampF64(s, 0, 1) * 255.0))
}
