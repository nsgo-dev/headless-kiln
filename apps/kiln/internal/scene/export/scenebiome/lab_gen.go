package scenebiome

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural sci-fi laboratory presets for BuildLab.
const (
	LabTypeCryoPod         = "cryo-pod"
	LabTypeServerRack      = "server-rack"
	LabTypeBioTank         = "bio-tank"
	LabTypeHoloTable       = "holo-table"
	LabTypeMedBay          = "med-bay"
	LabTypeLabBench        = "lab-bench"
	LabTypeContainmentDoor = "containment-door"
	LabTypeResearchBay     = "research-bay"
)

// Supported visual material themes for BuildLab.
const (
	LabThemeCleanWhite   = "clean-white"
	LabThemeClinicalTeal = "clinical-teal"
	LabThemeDarkOps      = "dark-ops"
	LabThemeAmberHazard  = "amber-hazard"
	LabThemeBioGreen     = "bio-green"
)

// Default parameters for procedural sci-fi laboratory generation.
const (
	DefaultLabType  = LabTypeCryoPod
	DefaultLabTheme = LabThemeCleanWhite
	DefaultLabGlow  = 1.5
	MinLabGlow      = 0.0
	MaxLabGlow      = 3.0
	DefaultLabSeed  = int64(1)
)

// LabTypes returns all 8 supported sci-fi laboratory preset names in canonical order.
func LabTypes() []string {
	return []string{
		LabTypeCryoPod,
		LabTypeServerRack,
		LabTypeBioTank,
		LabTypeHoloTable,
		LabTypeMedBay,
		LabTypeLabBench,
		LabTypeContainmentDoor,
		LabTypeResearchBay,
	}
}

// LabThemes returns all 5 supported sci-fi laboratory theme names in canonical order.
func LabThemes() []string {
	return []string{
		LabThemeCleanWhite,
		LabThemeClinicalTeal,
		LabThemeDarkOps,
		LabThemeAmberHazard,
		LabThemeBioGreen,
	}
}

// LabSpec configures procedural sci-fi research lab, cryo-pod, server rack, and
// bio-containment asset generation. All assets are ground-aligned with MinY = 0.
type LabSpec struct {
	Type   string   `json:"type"`
	Theme  string   `json:"theme,omitempty"`
	Glow   *float64 `json:"glow,omitempty"`
	Width  float64  `json:"width,omitempty"`
	Depth  float64  `json:"depth,omitempty"`
	Height float64  `json:"height,omitempty"`
	Seed   int64    `json:"seed,omitempty"`
}

// LabStats summarizes a generated procedural sci-fi laboratory asset.
type LabStats struct {
	Type        string         `json:"type"`
	Theme       string         `json:"theme"`
	Glow        float64        `json:"glow"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type labMatDef struct {
	color        math3d.Vec4
	roughness    float32
	metallic     float32
	transmission float32
	ior          float32
	doubleSided  bool
	emissive     math3d.Vec3
}

type labPalette struct {
	ceramicHull   labMatDef
	titaniumFrame labMatDef
	accentPanel   labMatDef
	darkRubber    labMatDef
	hazardStripe  labMatDef
	clearGlass    labMatDef
	bioGlow       labMatDef
	ledPrimary    labMatDef
	ledAlert      labMatDef
	darkScreen    labMatDef
	sceneRimHex   string
	sceneFillHex  string
}

type labResolvedSpec struct {
	assetType string
	theme     string
	glow      float64
	width     float64
	depth     float64
	height    float64
	seed      int64
	palette   labPalette
}

func labDefaultDims(assetType string) (w, d, h float64) {
	switch assetType {
	case LabTypeCryoPod:
		return 1.35, 1.45, 2.45
	case LabTypeServerRack:
		return 0.95, 1.15, 2.25
	case LabTypeBioTank:
		return 1.45, 1.45, 2.75
	case LabTypeHoloTable:
		return 2.20, 2.20, 1.48
	case LabTypeMedBay:
		return 2.40, 1.35, 1.85
	case LabTypeLabBench:
		return 2.20, 0.95, 1.65
	case LabTypeContainmentDoor:
		return 2.60, 0.55, 2.70
	case LabTypeResearchBay:
		return 6.80, 5.60, 2.85
	default:
		return 1.5, 1.5, 2.2
	}
}

func labIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func labHexColor(hex string, alpha float32) math3d.Vec4 {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) != 6 {
		return math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: alpha}
	}
	parseByte := func(s string) float32 {
		var v uint8
		for i := range 2 {
			v <<= 4
			c := s[i]
			switch {
			case c >= '0' && c <= '9':
				v |= c - '0'
			case c >= 'a' && c <= 'f':
				v |= c - 'a' + 10
			case c >= 'A' && c <= 'F':
				v |= c - 'A' + 10
			}
		}
		f := float64(v) / 255.0
		if f <= 0.04045 {
			return float32(f / 12.92)
		}
		return float32(math.Pow((f+0.055)/1.055, 2.4))
	}
	return math3d.Vec4{
		X: parseByte(hex[0:2]),
		Y: parseByte(hex[2:4]),
		Z: parseByte(hex[4:6]),
		W: alpha,
	}
}

func labHexEmissive(hex string, strength float32) math3d.Vec3 {
	if strength <= 0 {
		return math3d.Vec3{}
	}
	c := labHexColor(hex, 1)
	return math3d.Vec3{X: c.X * strength, Y: c.Y * strength, Z: c.Z * strength}
}

func labResolvePalette(theme string, glow float64) (string, labPalette, error) {
	t := strings.ToLower(strings.TrimSpace(theme))
	if t == "" {
		t = DefaultLabTheme
	}
	g := float32(glow)
	switch t {
	case LabThemeCleanWhite:
		return t, labPalette{
			ceramicHull:   labMatDef{color: labHexColor("#eef2f6", 1), roughness: 0.28, metallic: 0.08},
			titaniumFrame: labMatDef{color: labHexColor("#7a8694", 1), roughness: 0.30, metallic: 0.86},
			accentPanel:   labMatDef{color: labHexColor("#2496b8", 1), roughness: 0.38, metallic: 0.18},
			darkRubber:    labMatDef{color: labHexColor("#20252b", 1), roughness: 0.78, metallic: 0.04},
			hazardStripe:  labMatDef{color: labHexColor("#e6a817", 1), roughness: 0.42, metallic: 0.14},
			clearGlass:    labMatDef{color: labHexColor("#98e0f5", 0.40), roughness: 0.06, metallic: 0.06, transmission: 0.65, ior: 1.48, doubleSided: true},
			bioGlow:       labMatDef{color: labHexColor("#38e4ff", 0.85), roughness: 0.12, metallic: 0.04, doubleSided: true, emissive: labHexEmissive("#38e4ff", 2.2*g)},
			ledPrimary:    labMatDef{color: labHexColor("#29d8ff", 1), roughness: 0.16, metallic: 0.05, emissive: labHexEmissive("#29d8ff", 2.6*g)},
			ledAlert:      labMatDef{color: labHexColor("#ff6238", 1), roughness: 0.18, metallic: 0.05, emissive: labHexEmissive("#ff6238", 2.4*g)},
			darkScreen:    labMatDef{color: labHexColor("#101720", 1), roughness: 0.14, metallic: 0.18},
			sceneRimHex:   "#6ce6ff",
			sceneFillHex:  "#8ecae6",
		}, nil
	case LabThemeClinicalTeal:
		return t, labPalette{
			ceramicHull:   labMatDef{color: labHexColor("#ddebe9", 1), roughness: 0.30, metallic: 0.10},
			titaniumFrame: labMatDef{color: labHexColor("#5e767b", 1), roughness: 0.32, metallic: 0.84},
			accentPanel:   labMatDef{color: labHexColor("#127a7e", 1), roughness: 0.42, metallic: 0.14},
			darkRubber:    labMatDef{color: labHexColor("#1b2528", 1), roughness: 0.78, metallic: 0.04},
			hazardStripe:  labMatDef{color: labHexColor("#d9a126", 1), roughness: 0.42, metallic: 0.14},
			clearGlass:    labMatDef{color: labHexColor("#7ee6db", 0.42), roughness: 0.07, metallic: 0.06, transmission: 0.64, ior: 1.48, doubleSided: true},
			bioGlow:       labMatDef{color: labHexColor("#26f2cc", 0.85), roughness: 0.12, metallic: 0.04, doubleSided: true, emissive: labHexEmissive("#26f2cc", 2.2*g)},
			ledPrimary:    labMatDef{color: labHexColor("#2ef0c8", 1), roughness: 0.16, metallic: 0.05, emissive: labHexEmissive("#2ef0c8", 2.5*g)},
			ledAlert:      labMatDef{color: labHexColor("#ff9d2e", 1), roughness: 0.18, metallic: 0.05, emissive: labHexEmissive("#ff9d2e", 2.3*g)},
			darkScreen:    labMatDef{color: labHexColor("#0e1a1c", 1), roughness: 0.14, metallic: 0.18},
			sceneRimHex:   "#4ef5d6",
			sceneFillHex:  "#7ad4c8",
		}, nil
	case LabThemeDarkOps:
		return t, labPalette{
			ceramicHull:   labMatDef{color: labHexColor("#282e37", 1), roughness: 0.38, metallic: 0.36},
			titaniumFrame: labMatDef{color: labHexColor("#444d5b", 1), roughness: 0.28, metallic: 0.90},
			accentPanel:   labMatDef{color: labHexColor("#1a4668", 1), roughness: 0.34, metallic: 0.34},
			darkRubber:    labMatDef{color: labHexColor("#14171c", 1), roughness: 0.80, metallic: 0.05},
			hazardStripe:  labMatDef{color: labHexColor("#cc4420", 1), roughness: 0.40, metallic: 0.18},
			clearGlass:    labMatDef{color: labHexColor("#4288a8", 0.44), roughness: 0.07, metallic: 0.08, transmission: 0.56, ior: 1.50, doubleSided: true},
			bioGlow:       labMatDef{color: labHexColor("#24c8ff", 0.86), roughness: 0.12, metallic: 0.04, doubleSided: true, emissive: labHexEmissive("#24c8ff", 2.4*g)},
			ledPrimary:    labMatDef{color: labHexColor("#38b8ff", 1), roughness: 0.16, metallic: 0.05, emissive: labHexEmissive("#38b8ff", 2.7*g)},
			ledAlert:      labMatDef{color: labHexColor("#ff2a44", 1), roughness: 0.18, metallic: 0.05, emissive: labHexEmissive("#ff2a44", 2.6*g)},
			darkScreen:    labMatDef{color: labHexColor("#0a0e14", 1), roughness: 0.12, metallic: 0.22},
			sceneRimHex:   "#38b8ff",
			sceneFillHex:  "#4d6b88",
		}, nil
	case LabThemeAmberHazard:
		return t, labPalette{
			ceramicHull:   labMatDef{color: labHexColor("#cfd2d6", 1), roughness: 0.42, metallic: 0.20},
			titaniumFrame: labMatDef{color: labHexColor("#4f5256", 1), roughness: 0.36, metallic: 0.86},
			accentPanel:   labMatDef{color: labHexColor("#c47c18", 1), roughness: 0.44, metallic: 0.22},
			darkRubber:    labMatDef{color: labHexColor("#1d1e20", 1), roughness: 0.82, metallic: 0.04},
			hazardStripe:  labMatDef{color: labHexColor("#f2b418", 1), roughness: 0.40, metallic: 0.14},
			clearGlass:    labMatDef{color: labHexColor("#e8c47a", 0.42), roughness: 0.08, metallic: 0.06, transmission: 0.60, ior: 1.48, doubleSided: true},
			bioGlow:       labMatDef{color: labHexColor("#ffaa22", 0.86), roughness: 0.14, metallic: 0.04, doubleSided: true, emissive: labHexEmissive("#ffaa22", 2.3*g)},
			ledPrimary:    labMatDef{color: labHexColor("#ffb830", 1), roughness: 0.16, metallic: 0.05, emissive: labHexEmissive("#ffb830", 2.6*g)},
			ledAlert:      labMatDef{color: labHexColor("#ff3b22", 1), roughness: 0.18, metallic: 0.05, emissive: labHexEmissive("#ff3b22", 2.5*g)},
			darkScreen:    labMatDef{color: labHexColor("#171410", 1), roughness: 0.16, metallic: 0.18},
			sceneRimHex:   "#ffbe4f",
			sceneFillHex:  "#a0b4c8",
		}, nil
	case LabThemeBioGreen:
		return t, labPalette{
			ceramicHull:   labMatDef{color: labHexColor("#e2ebe4", 1), roughness: 0.32, metallic: 0.12},
			titaniumFrame: labMatDef{color: labHexColor("#5c6b64", 1), roughness: 0.32, metallic: 0.84},
			accentPanel:   labMatDef{color: labHexColor("#266a44", 1), roughness: 0.40, metallic: 0.18},
			darkRubber:    labMatDef{color: labHexColor("#1a221e", 1), roughness: 0.80, metallic: 0.04},
			hazardStripe:  labMatDef{color: labHexColor("#d8b620", 1), roughness: 0.42, metallic: 0.14},
			clearGlass:    labMatDef{color: labHexColor("#84f0a8", 0.42), roughness: 0.06, metallic: 0.06, transmission: 0.64, ior: 1.48, doubleSided: true},
			bioGlow:       labMatDef{color: labHexColor("#38ff7a", 0.86), roughness: 0.12, metallic: 0.04, doubleSided: true, emissive: labHexEmissive("#38ff7a", 2.3*g)},
			ledPrimary:    labMatDef{color: labHexColor("#44ff88", 1), roughness: 0.16, metallic: 0.05, emissive: labHexEmissive("#44ff88", 2.6*g)},
			ledAlert:      labMatDef{color: labHexColor("#ff8828", 1), roughness: 0.18, metallic: 0.05, emissive: labHexEmissive("#ff8828", 2.4*g)},
			darkScreen:    labMatDef{color: labHexColor("#0e1812", 1), roughness: 0.14, metallic: 0.18},
			sceneRimHex:   "#5aff96",
			sceneFillHex:  "#88c8a8",
		}, nil
	default:
		return "", labPalette{}, fmt.Errorf("scene: unsupported lab theme %q (want one of: %s)", theme, strings.Join(LabThemes(), ", "))
	}
}

func labResolveSpec(spec LabSpec) (labResolvedSpec, error) {
	assetType := strings.ToLower(strings.TrimSpace(spec.Type))
	if assetType == "" {
		assetType = DefaultLabType
	}
	validType := false
	for _, t := range LabTypes() {
		if assetType == t {
			validType = true
			break
		}
	}
	if !validType {
		return labResolvedSpec{}, fmt.Errorf("scene: unsupported lab type %q (want one of: %s)", spec.Type, strings.Join(LabTypes(), ", "))
	}

	glow := DefaultLabGlow
	if spec.Glow != nil {
		glow = *spec.Glow
	}
	if math.IsNaN(glow) || math.IsInf(glow, 0) || glow < MinLabGlow || glow > MaxLabGlow {
		return labResolvedSpec{}, fmt.Errorf("scene: lab glow must be in [%g, %g], got %v", MinLabGlow, MaxLabGlow, glow)
	}

	theme, palette, err := labResolvePalette(spec.Theme, glow)
	if err != nil {
		return labResolvedSpec{}, err
	}

	defW, defD, defH := labDefaultDims(assetType)
	w := spec.Width
	if w == 0 {
		w = defW
	} else if !labIsPositiveFinite(w) {
		return labResolvedSpec{}, fmt.Errorf("scene: lab width must be positive, got %v", spec.Width)
	}
	d := spec.Depth
	if d == 0 {
		d = defD
	} else if !labIsPositiveFinite(d) {
		return labResolvedSpec{}, fmt.Errorf("scene: lab depth must be positive, got %v", spec.Depth)
	}
	h := spec.Height
	if h == 0 {
		h = defH
	} else if !labIsPositiveFinite(h) {
		return labResolvedSpec{}, fmt.Errorf("scene: lab height must be positive, got %v", spec.Height)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultLabSeed
	}

	return labResolvedSpec{
		assetType: assetType,
		theme:     theme,
		glow:      glow,
		width:     w,
		depth:     d,
		height:    h,
		seed:      seed,
		palette:   palette,
	}, nil
}

// labRNG is a deterministic xorshift64* PRNG for lab prop variation.
type labRNG struct {
	state uint64
}

func labNewRNG(seed int64) *labRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &labRNG{state: s}
}

func (r *labRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *labRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *labRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

func (r *labRNG) IntN(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.NextU64() % uint64(n))
}

// labMeshBuilder accumulates indexed triangle geometry with clean world-scale UVs and outward unit normals.
type labMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type labBuilders struct {
	ceramicHull   labMeshBuilder
	titaniumFrame labMeshBuilder
	accentPanel   labMeshBuilder
	darkRubber    labMeshBuilder
	hazardStripe  labMeshBuilder
	clearGlass    labMeshBuilder
	bioGlow       labMeshBuilder
	ledPrimary    labMeshBuilder
	ledAlert      labMeshBuilder
	darkScreen    labMeshBuilder
}

func labNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func labCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func labSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func labAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func labScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func labTriplanarUV(p, n [3]float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	switch {
	case ay >= ax && ay >= az:
		return math3d.Vec2{X: float32(p[0]), Y: float32(p[2])}
	case ax >= ay && ax >= az:
		return math3d.Vec2{X: float32(p[2]), Y: float32(p[1])}
	default:
		return math3d.Vec2{X: float32(p[0]), Y: float32(p[1])}
	}
}

func (b *labMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *labMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := labNormalize3(n)
	i0 := b.AddVertex(p0, nn, labTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, labTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, labTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *labMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := labNormalize3(n)
	// Ensure winding aligns with desired outward normal n.
	edge1 := labSub3(p1, p0)
	edge2 := labSub3(p2, p0)
	faceN := labCross3(edge1, edge2)
	dot := faceN[0]*nn[0] + faceN[1]*nn[1] + faceN[2]*nn[2]
	if dot < 0 {
		p1, p3 = p3, p1
	}
	i0 := b.AddVertex(p0, nn, labTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, labTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, labTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, labTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

// addBox appends an axis-aligned box spanning [x0,x1] x [y0,y1] x [z0,z1].
func (b *labMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-6 || y1-y0 < 1e-6 || z1-z0 < 1e-6 {
		return
	}
	// +Z front
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	// -Z back
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	// +X right
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	// -X left
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
	// +Y top
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	// -Y bottom
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
}

// addRotatedBoxY appends a box centered at (cx, cz) spanning [y0, y1] rotated around Y by yaw radians.
func (b *labMeshBuilder) AddRotatedBoxY(cx, cz, w, d, y0, y1, yaw float64) {
	if w < 1e-6 || d < 1e-6 || y1 <= y0 {
		return
	}
	hw, hd := w*0.5, d*0.5
	c, s := math.Cos(yaw), math.Sin(yaw)
	pt := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{cx + lx*c + lz*s, ly, cz - lx*s + lz*c}
	}
	nrm := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{lx*c + lz*s, ly, -lx*s + lz*c}
	}
	b.AddQuad(pt(-hw, y0, hd), pt(hw, y0, hd), pt(hw, y1, hd), pt(-hw, y1, hd), nrm(0, 0, 1))
	b.AddQuad(pt(hw, y0, -hd), pt(-hw, y0, -hd), pt(-hw, y1, -hd), pt(hw, y1, -hd), nrm(0, 0, -1))
	b.AddQuad(pt(hw, y0, hd), pt(hw, y0, -hd), pt(hw, y1, -hd), pt(hw, y1, hd), nrm(1, 0, 0))
	b.AddQuad(pt(-hw, y0, -hd), pt(-hw, y0, hd), pt(-hw, y1, hd), pt(-hw, y1, -hd), nrm(-1, 0, 0))
	b.AddQuad(pt(-hw, y1, hd), pt(hw, y1, hd), pt(hw, y1, -hd), pt(-hw, y1, -hd), [3]float64{0, 1, 0})
	b.AddQuad(pt(-hw, y0, -hd), pt(hw, y0, -hd), pt(hw, y0, hd), pt(-hw, y0, hd), [3]float64{0, -1, 0})
}

// addSlantedBoxX appends a box spanning [x0, x1] centered at (zc, yc) tilted around X by pitch radians.
func (b *labMeshBuilder) addSlantedBoxX(x0, x1, zc, yc, thick, depth, pitch float64) {
	if x1 <= x0 || thick < 1e-6 || depth < 1e-6 {
		return
	}
	ht, hd := thick*0.5, depth*0.5
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	pt := func(x, ly, lz float64) [3]float64 {
		return [3]float64{x, yc + ly*cp - lz*sp, zc + ly*sp + lz*cp}
	}
	nrm := func(ly, lz float64) [3]float64 {
		return [3]float64{0, ly*cp - lz*sp, ly*sp + lz*cp}
	}
	b.AddQuad(pt(x0, ht, hd), pt(x1, ht, hd), pt(x1, ht, -hd), pt(x0, ht, -hd), nrm(1, 0))
	b.AddQuad(pt(x0, -ht, -hd), pt(x1, -ht, -hd), pt(x1, -ht, hd), pt(x0, -ht, hd), nrm(-1, 0))
	b.AddQuad(pt(x0, -ht, hd), pt(x1, -ht, hd), pt(x1, ht, hd), pt(x0, ht, hd), nrm(0, 1))
	b.AddQuad(pt(x1, -ht, -hd), pt(x0, -ht, -hd), pt(x0, ht, -hd), pt(x1, ht, -hd), nrm(0, -1))
	b.AddQuad(pt(x1, -ht, hd), pt(x1, -ht, -hd), pt(x1, ht, -hd), pt(x1, ht, hd), [3]float64{1, 0, 0})
	b.AddQuad(pt(x0, -ht, -hd), pt(x0, -ht, hd), pt(x0, ht, hd), pt(x0, ht, -hd), [3]float64{-1, 0, 0})
}

// addCylinderY appends a vertical capped cylinder/frustum centered at (cx, cz) from y0 to y1.
func (b *labMeshBuilder) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int) {
	if segs < 3 || y1 <= y0 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	dy := y1 - y0
	dr := rBot - rTop
	slopeLen := math.Sqrt(dy*dy + dr*dr)
	ny := dr / slopeLen
	nr := dy / slopeLen

	for i := range segs {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		n0 := labNormalize3([3]float64{c0 * nr, ny, s0 * nr})
		n1 := labNormalize3([3]float64{c1 * nr, ny, s1 * nr})

		u0 := float32(i) / float32(segs)
		u1 := float32(i+1) / float32(segs)
		v0 := float32(y0)
		v1 := float32(y1)

		i00 := b.AddVertex(p00, n0, math3d.Vec2{X: u0, Y: v0})
		i10 := b.AddVertex(p10, n1, math3d.Vec2{X: u1, Y: v0})
		i11 := b.AddVertex(p11, n1, math3d.Vec2{X: u1, Y: v1})
		i01 := b.AddVertex(p01, n0, math3d.Vec2{X: u0, Y: v1})
		// Outward CCW winding when viewed from outside (+X/+Z).
		b.Idx = append(b.Idx, i00, i01, i11, i00, i11, i10)

		if rTop > 1e-6 {
			ct := [3]float64{cx, y1, cz}
			b.AddTri(ct, p11, p01, [3]float64{0, 1, 0})
		}
		if rBot > 1e-6 {
			cb := [3]float64{cx, y0, cz}
			b.AddTri(cb, p00, p10, [3]float64{0, -1, 0})
		}
	}
}

// addRingY appends a hollow horizontal ring (annular prism) centered at (cx, cz) from y0 to y1.
func (b *labMeshBuilder) AddRingY(cx, cz, y0, y1, rInner, rOuter float64, segs int) {
	if segs < 3 || y1 <= y0 || rOuter <= rInner+1e-6 {
		return
	}
	for i := range segs {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		o00 := [3]float64{cx + rOuter*c0, y0, cz + rOuter*s0}
		o10 := [3]float64{cx + rOuter*c1, y0, cz + rOuter*s1}
		o11 := [3]float64{cx + rOuter*c1, y1, cz + rOuter*s1}
		o01 := [3]float64{cx + rOuter*c0, y1, cz + rOuter*s0}

		i00 := [3]float64{cx + rInner*c0, y0, cz + rInner*s0}
		i10 := [3]float64{cx + rInner*c1, y0, cz + rInner*s1}
		i11 := [3]float64{cx + rInner*c1, y1, cz + rInner*s1}
		i01 := [3]float64{cx + rInner*c0, y1, cz + rInner*s0}

		nOut := labNormalize3([3]float64{c0 + c1, 0, s0 + s1})
		nIn := [3]float64{-nOut[0], 0, -nOut[2]}

		b.AddQuad(o00, o01, o11, o10, nOut)
		b.AddQuad(i00, i10, i11, i01, nIn)
		b.AddQuad(i01, o01, o11, i11, [3]float64{0, 1, 0})
		b.AddQuad(i00, i10, o10, o00, [3]float64{0, -1, 0})
	}
}

// addStrut appends a capped cylindrical strut connecting point a to point b with radius r.
func (b *labMeshBuilder) AddStrut(a, ptB [3]float64, r float64, segs int) {
	if segs < 3 || r < 1e-6 {
		return
	}
	axis := labSub3(ptB, a)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-6 {
		return
	}
	dir := labScale3(axis, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	uAxis := labNormalize3(labCross3(up, dir))
	vAxis := labNormalize3(labCross3(dir, uAxis))

	for i := range segs {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		n0 := labAdd3(labScale3(uAxis, c0), labScale3(vAxis, s0))
		n1 := labAdd3(labScale3(uAxis, c1), labScale3(vAxis, s1))

		p00 := labAdd3(a, labScale3(n0, r))
		p10 := labAdd3(a, labScale3(n1, r))
		p11 := labAdd3(ptB, labScale3(n1, r))
		p01 := labAdd3(ptB, labScale3(n0, r))

		nMid := labNormalize3(labAdd3(n0, n1))
		b.AddQuad(p00, p10, p11, p01, nMid)
		b.AddTri(a, p10, p00, labScale3(dir, -1))
		b.AddTri(ptB, p01, p11, dir)
	}
}

// addSphere appends a UV sphere centered at (cx, cy, cz) with radius r.
func (b *labMeshBuilder) AddSphere(cx, cy, cz, r float64, stacks, slices int) {
	if r < 1e-6 || stacks < 3 || slices < 4 {
		return
	}
	for si := range stacks {
		phi0 := math.Pi * float64(si) / float64(stacks)
		phi1 := math.Pi * float64(si+1) / float64(stacks)
		y0, r0 := math.Cos(phi0), math.Sin(phi0)
		y1, r1 := math.Cos(phi1), math.Sin(phi1)

		for sl := range slices {
			th0 := 2 * math.Pi * float64(sl) / float64(slices)
			th1 := 2 * math.Pi * float64(sl+1) / float64(slices)
			c0, s0 := math.Cos(th0), math.Sin(th0)
			c1, s1 := math.Cos(th1), math.Sin(th1)

			n00 := [3]float64{r0 * c0, y0, r0 * s0}
			n10 := [3]float64{r0 * c1, y0, r0 * s1}
			n11 := [3]float64{r1 * c1, y1, r1 * s1}
			n01 := [3]float64{r1 * c0, y1, r1 * s0}

			p00 := [3]float64{cx + r*n00[0], cy + r*n00[1], cz + r*n00[2]}
			p10 := [3]float64{cx + r*n10[0], cy + r*n10[1], cz + r*n10[2]}
			p11 := [3]float64{cx + r*n11[0], cy + r*n11[1], cz + r*n11[2]}
			p01 := [3]float64{cx + r*n01[0], cy + r*n01[1], cz + r*n01[2]}

			if si > 0 {
				nAvg := labNormalize3(labAdd3(n00, labAdd3(n10, n11)))
				b.AddTri(p00, p11, p10, nAvg)
			}
			if si < stacks-1 {
				nAvg := labNormalize3(labAdd3(n00, labAdd3(n01, n11)))
				b.AddTri(p00, p01, p11, nAvg)
			}
		}
	}
}

// addArchZ appends a vertical arch / horseshoe ring in the YZ plane centered at (cx, cy, cz)
// with thickness along X (thickX), radial thickness (thickR), radius R, sweeping from ang0 to ang1.
func (b *labMeshBuilder) addArchYZ(cx, cy, cz, radius, thickX, thickR, ang0, ang1 float64, segs int) {
	if segs < 2 || radius < 1e-6 || thickX < 1e-6 || thickR < 1e-6 {
		return
	}
	hx := thickX * 0.5
	rIn := radius - thickR*0.5
	rOut := radius + thickR*0.5
	if rIn < 0.01 {
		rIn = 0.01
	}
	for i := range segs {
		a0 := ang0 + (ang1-ang0)*float64(i)/float64(segs)
		a1 := ang0 + (ang1-ang0)*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		// Coordinates: Z = cz + r*cos(a), Y = cy + r*sin(a)
		o0L := [3]float64{cx - hx, cy + rOut*s0, cz + rOut*c0}
		o0R := [3]float64{cx + hx, cy + rOut*s0, cz + rOut*c0}
		o1L := [3]float64{cx - hx, cy + rOut*s1, cz + rOut*c1}
		o1R := [3]float64{cx + hx, cy + rOut*s1, cz + rOut*c1}

		i0L := [3]float64{cx - hx, cy + rIn*s0, cz + rIn*c0}
		i0R := [3]float64{cx + hx, cy + rIn*s0, cz + rIn*c0}
		i1L := [3]float64{cx - hx, cy + rIn*s1, cz + rIn*c1}
		i1R := [3]float64{cx + hx, cy + rIn*s1, cz + rIn*c1}

		nOut := labNormalize3([3]float64{0, s0 + s1, c0 + c1})
		nIn := [3]float64{0, -nOut[1], -nOut[2]}

		b.AddQuad(o0L, o0R, o1R, o1L, nOut)
		b.AddQuad(i0L, i1L, i1R, i0R, nIn)
		b.AddQuad(i0L, o0L, o1L, i1L, [3]float64{-1, 0, 0})
		b.AddQuad(i0R, i1R, o1R, o0R, [3]float64{1, 0, 0})

		if i == 0 {
			nCap := labNormalize3([3]float64{0, -c0, s0})
			b.AddQuad(i0L, i0R, o0R, o0L, nCap)
		}
		if i == segs-1 {
			nCap := labNormalize3([3]float64{0, c1, -s1})
			b.AddQuad(i1L, o1L, o1R, i1R, nCap)
		}
	}
}

// labMergeBuilders transforms all geometry in src (rotate around Y by yaw, then translate by off) and appends into dst.
func labMergeBuilders(dst, src *labBuilders, off [3]float64, yaw float64) {
	mergeOne := func(d, s *labMeshBuilder) {
		if len(s.Pos) == 0 {
			return
		}
		base := uint32(len(d.Pos))
		c, sn := float32(math.Cos(yaw)), float32(math.Sin(yaw))
		ox, oy, oz := float32(off[0]), float32(off[1]), float32(off[2])
		for i := range s.Pos {
			p := s.Pos[i]
			n := s.Nrm[i]
			rp := math3d.Vec3{
				X: p.X*c + p.Z*sn + ox,
				Y: p.Y + oy,
				Z: -p.X*sn + p.Z*c + oz,
			}
			rn := math3d.Vec3{
				X: n.X*c + n.Z*sn,
				Y: n.Y,
				Z: -n.X*sn + n.Z*c,
			}
			d.Pos = append(d.Pos, rp)
			d.Nrm = append(d.Nrm, rn)
			d.Uv = append(d.Uv, s.Uv[i])
		}
		for _, id := range s.Idx {
			d.Idx = append(d.Idx, base+id)
		}
	}
	mergeOne(&dst.ceramicHull, &src.ceramicHull)
	mergeOne(&dst.titaniumFrame, &src.titaniumFrame)
	mergeOne(&dst.accentPanel, &src.accentPanel)
	mergeOne(&dst.darkRubber, &src.darkRubber)
	mergeOne(&dst.hazardStripe, &src.hazardStripe)
	mergeOne(&dst.clearGlass, &src.clearGlass)
	mergeOne(&dst.bioGlow, &src.bioGlow)
	mergeOne(&dst.ledPrimary, &src.ledPrimary)
	mergeOne(&dst.ledAlert, &src.ledAlert)
	mergeOne(&dst.darkScreen, &src.darkScreen)
}

// BuildLab generates a deterministic procedural sci-fi research laboratory asset
// with clean UVs, outward unit normals, glTF tangents, and distinct PBR materials.
func BuildLab(spec LabSpec) (*sceneclothedit1.Scene, LabStats, error) {
	norm, err := labResolveSpec(spec)
	if err != nil {
		return nil, LabStats{}, err
	}

	rng := labNewRNG(norm.seed)
	var lb labBuilders

	switch norm.assetType {
	case LabTypeCryoPod:
		labBuildCryoPod(&lb, norm.width, norm.depth, norm.height, rng)
	case LabTypeServerRack:
		labBuildServerRack(&lb, norm.width, norm.depth, norm.height, rng)
	case LabTypeBioTank:
		labBuildBioTank(&lb, norm.width, norm.depth, norm.height, rng)
	case LabTypeHoloTable:
		labBuildHoloTable(&lb, norm.width, norm.depth, norm.height, rng)
	case LabTypeMedBay:
		labBuildMedBay(&lb, norm.width, norm.depth, norm.height, rng)
	case LabTypeLabBench:
		labBuildLabBench(&lb, norm.width, norm.depth, norm.height, rng)
	case LabTypeContainmentDoor:
		labBuildContainmentDoor(&lb, norm.width, norm.depth, norm.height, rng)
	case LabTypeResearchBay:
		labBuildResearchBay(&lb, norm.width, norm.depth, norm.height, rng)
	}

	pal := norm.palette
	type labSlot struct {
		name    string
		builder *labMeshBuilder
		mat     labMatDef
	}
	slots := []labSlot{
		{name: "ceramic_hull", builder: &lb.ceramicHull, mat: pal.ceramicHull},
		{name: "titanium_frame", builder: &lb.titaniumFrame, mat: pal.titaniumFrame},
		{name: "accent_panel", builder: &lb.accentPanel, mat: pal.accentPanel},
		{name: "dark_rubber", builder: &lb.darkRubber, mat: pal.darkRubber},
		{name: "hazard_stripe", builder: &lb.hazardStripe, mat: pal.hazardStripe},
		{name: "clear_glass", builder: &lb.clearGlass, mat: pal.clearGlass},
		{name: "bio_glow", builder: &lb.bioGlow, mat: pal.bioGlow},
		{name: "led_primary", builder: &lb.ledPrimary, mat: pal.ledPrimary},
		{name: "led_alert", builder: &lb.ledAlert, mat: pal.ledAlert},
		{name: "dark_screen", builder: &lb.darkScreen, mat: pal.darkScreen},
	}

	// Enforce exact Y=0 ground alignment across all builders.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.builder.Pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-6 {
		shiftY := float32(-minY)
		for _, sl := range slots {
			for i := range sl.builder.Pos {
				sl.builder.Pos[i].Y += shiftY
			}
		}
	}

	var (
		parts       []scenemodel.Part
		matNames    = make(map[uint32]string)
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.builder.Pos) == 0 || len(sl.builder.Idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.Pos,
			Normals:   sl.builder.Nrm,
			UVs:       sl.builder.Uv,
			Indices:   authorwinding.FaceOutward(sl.builder.Pos, sl.builder.Nrm, sl.builder.Idx),
		})
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, LabStats{}, fmt.Errorf("scene: lab %s %s tangents: %w", norm.assetType, sl.name, err)
		}
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}
		for _, p := range mesh.Positions {
			bounds.Min[0] = min(bounds.Min[0], float64(p.X))
			bounds.Min[1] = min(bounds.Min[1], float64(p.Y))
			bounds.Min[2] = min(bounds.Min[2], float64(p.Z))
			bounds.Max[0] = max(bounds.Max[0], float64(p.X))
			bounds.Max[1] = max(bounds.Max[1], float64(p.Y))
			bounds.Max[2] = max(bounds.Max[2], float64(p.Z))
		}

		mat := scenemodel.Material{
			Name:         sl.name,
			BaseColor:    sl.mat.color,
			Roughness:    sl.mat.roughness,
			Metallic:     sl.mat.metallic,
			Transmission: sl.mat.transmission,
			IOR:          sl.mat.ior,
			DoubleSided:  sl.mat.doubleSided,
			Emissive:     sl.mat.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, LabStats{}, fmt.Errorf("scene: lab %q produced no geometry", norm.assetType)
	}

	nodeName := "lab_" + strings.ReplaceAll(norm.assetType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, LabStats{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	stats := LabStats{
		Type:        norm.assetType,
		Theme:       norm.theme,
		Glow:        norm.glow,
		Width:       bounds.Max[0] - bounds.Min[0],
		Depth:       bounds.Max[2] - bounds.Min[2],
		Height:      bounds.Max[1] - bounds.Min[1],
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return sc, stats, nil
}

// BuildLabSceneYAML constructs and validates a companion NSGo Game v4 .scene.yaml
// showcasing the generated sci-fi laboratory asset with cool clinical lighting and hero framing.
func BuildLabSceneYAML(modelPath string, stats LabStats) ([]byte, error) {
	if strings.TrimSpace(modelPath) == "" {
		return nil, fmt.Errorf("scene: lab scene model path cannot be empty")
	}
	_, pal, err := labResolvePalette(stats.Theme, stats.Glow)
	if err != nil {
		pal = labPalette{sceneRimHex: "#6ce6ff", sceneFillHex: "#8ecae6"}
	}

	cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
	cy := 0.5 * (stats.Bounds.Min[1] + stats.Bounds.Max[1])
	cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])

	dx := stats.Bounds.Max[0] - stats.Bounds.Min[0]
	dy := stats.Bounds.Max[1] - stats.Bounds.Min[1]
	dz := stats.Bounds.Max[2] - stats.Bounds.Min[2]
	radius := 0.5 * math.Sqrt(dx*dx+dy*dy+dz*dz)
	if radius < 0.75 {
		radius = 0.75
	}

	// Primary 3/4 clinical hero camera.
	camDist := radius * 2.65
	camX := cx + camDist*0.64
	camY := cy + radius*0.56
	camZ := cz + camDist*0.76
	camPitch, camYaw := LookAtEuler(camX, camY, camZ, cx, cy, cz)

	// Secondary elevated diagnostic overview camera.
	ovX := cx - camDist*0.70
	ovY := cy + radius*1.32
	ovZ := cz + camDist*0.66
	ovPitch, ovYaw := LookAtEuler(ovX, ovY, ovZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(math.Max(200, camDist*14))

	// Cool clinical sci-fi laboratory lighting: overhead daylight-white key, cool teal fill, crisp theme rim.
	keyInt := float32(2.6)
	fillInt := float32(1.15)
	rimInt := float32(1.55)
	ambInt := float32(0.32)
	iblInt := float32(0.70)
	expVal := float32(1.0)

	keyPos := [3]float64{cx + radius*2.8, cy + radius*4.4, cz + radius*2.4}
	keyPitch, keyYaw := LookAtEuler(keyPos[0], keyPos[1], keyPos[2], cx, cy, cz)

	fillPos := [3]float64{cx - radius*3.4, cy + radius*2.0, cz + radius*2.6}
	fillPitch, fillYaw := LookAtEuler(fillPos[0], fillPos[1], fillPos[2], cx, cy, cz)

	rimPos := [3]float64{cx - radius*1.6, cy + radius*3.2, cz - radius*3.8}
	rimPitch, rimYaw := LookAtEuler(rimPos[0], rimPos[1], rimPos[2], cx, cy, cz)

	assetID := "lab_" + strings.ReplaceAll(stats.Type, "-", "_")
	title := "Sci-Fi Lab " + strings.ToUpper(stats.Type[:1]) + stats.Type[1:] + " Showcase"

	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:    sceneformat.SkyGradient,
				Zenith:  "#101924",
				Horizon: "#203344",
				Ground:  "#13181e",
			},
			AmbientColor:     "#8aaec4",
			AmbientIntensity: &ambInt,
			IBLIntensity:     &iblInt,
			Tonemapping:      sceneformat.TonemapACES,
			Exposure:         &expVal,
		},
		Layers: []sceneformat.LayerDoc{
			{
				Name: "main",
				Objects: []sceneformat.ObjectDoc{
					{
						ID:   "hero_cam",
						Name: "Hero Camera",
						X:    RoundF32Signed(camX),
						Y:    RoundF32Signed(camY),
						PosZ: RoundF32Signed(camZ),
						RotX: RoundF32Signed(camPitch),
						RotY: RoundF32Signed(camYaw),
						Camera: &sceneformat.Camera3DDoc{
							FOV:     &fov,
							Near:    &near,
							Far:     &far,
							Current: true,
						},
					},
					{
						ID:   "overview_cam",
						Name: "Overview Camera",
						X:    RoundF32Signed(ovX),
						Y:    RoundF32Signed(ovY),
						PosZ: RoundF32Signed(ovZ),
						RotX: RoundF32Signed(ovPitch),
						RotY: RoundF32Signed(ovYaw),
						Camera: &sceneformat.Camera3DDoc{
							FOV:  &fov,
							Near: &near,
							Far:  &far,
						},
					},
					{
						ID:   "key_light",
						Name: "Clinical Overhead Key",
						X:    RoundF32Signed(keyPos[0]),
						Y:    RoundF32Signed(keyPos[1]),
						PosZ: RoundF32Signed(keyPos[2]),
						RotX: RoundF32Signed(keyPitch),
						RotY: RoundF32Signed(keyYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     "#e8f4ff",
							Intensity: &keyInt,
							Shadows:   true,
							Shadow: sceneformat.ShadowSettings{
								MaxDistance: float32(math.Ceil(radius * 12)),
								Softness:    1.4,
							},
						},
					},
					{
						ID:   "fill_light",
						Name: "Lab Cool Fill",
						X:    RoundF32Signed(fillPos[0]),
						Y:    RoundF32Signed(fillPos[1]),
						PosZ: RoundF32Signed(fillPos[2]),
						RotX: RoundF32Signed(fillPitch),
						RotY: RoundF32Signed(fillYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     pal.sceneFillHex,
							Intensity: &fillInt,
						},
					},
					{
						ID:   "rim_light",
						Name: "Containment Rim Light",
						X:    RoundF32Signed(rimPos[0]),
						Y:    RoundF32Signed(rimPos[1]),
						PosZ: RoundF32Signed(rimPos[2]),
						RotX: RoundF32Signed(rimPitch),
						RotY: RoundF32Signed(rimYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     pal.sceneRimHex,
							Intensity: &rimInt,
						},
					},
					{
						ID:     assetID,
						Name:   title,
						Groups: []string{"lab", stats.Type, stats.Theme},
						Model:  modelPath,
					},
				},
			},
		},
	}

	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate lab scene: %w", err)
	}
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode lab scene: %w", err)
	}
	return encoded, nil
}

// labBuildCryoPod builds a vertical sci-fi stasis/cryo chamber with heavy ribbed base pedestal,
// curved glass cylinder canopy, cooling conduit pipes, status monitor strip, and glowing frost interior core.
func labBuildCryoPod(lb *labBuilders, w, d, h float64, rng *labRNG) {
	baseR := min(w, d) * 0.46
	pedH := h * 0.17
	capH := h * 0.13
	chamberY0 := pedH
	chamberY1 := h - capH
	glassR := baseR * 0.72

	// Heavy ribbed octagonal base pedestal resting at Y=0.
	lb.darkRubber.AddCylinderY(0, 0, 0, pedH*0.24, baseR*1.04, baseR*1.02, 8)
	lb.titaniumFrame.AddCylinderY(0, 0, pedH*0.24, pedH*0.62, baseR*1.00, baseR*0.92, 8)
	lb.ceramicHull.AddCylinderY(0, 0, pedH*0.62, pedH, baseR*0.92, glassR*1.12, 16)

	// Radial cooling ribs around pedestal.
	ribCount := 8
	for i := range ribCount {
		ang := 2 * math.Pi * float64(i) / float64(ribCount)
		rx := math.Cos(ang) * baseR * 0.88
		rz := math.Sin(ang) * baseR * 0.88
		lb.titaniumFrame.AddRotatedBoxY(rx, rz, 0.06, baseR*0.24, pedH*0.18, pedH*0.94, -ang)
	}

	// Front step plate with hazard trim strip (+Z).
	lb.titaniumFrame.AddBox(-baseR*0.48, baseR*0.48, 0, pedH*0.36, baseR*0.72, d*0.50)
	lb.hazardStripe.AddBox(-baseR*0.42, baseR*0.42, pedH*0.36, pedH*0.42, baseR*0.80, d*0.48)

	// Rear armored spine column (-Z) housing cryo compressors.
	spineW := baseR * 0.92
	spineZ0 := -d * 0.48
	spineZ1 := -glassR * 0.66
	lb.ceramicHull.AddBox(-spineW*0.5, spineW*0.5, pedH*0.5, h-capH*0.35, spineZ0, spineZ1)
	lb.titaniumFrame.AddBox(-spineW*0.38, spineW*0.38, pedH*0.6, h-capH*0.5, spineZ0-0.03, spineZ0+0.04)
	// Horizontal heat-sink louvers on the rear spine.
	louverN := 6 + rng.IntN(3)
	for i := range louverN {
		ly := chamberY0 + (chamberY1-chamberY0)*(0.12+0.76*float64(i)/float64(max(1, louverN-1)))
		lb.darkRubber.AddBox(-spineW*0.34, spineW*0.34, ly, ly+0.03, spineZ0-0.045, spineZ0+0.01)
	}

	// Curved glass cylinder canopy enclosing the stasis chamber.
	lb.clearGlass.AddCylinderY(0, 0, chamberY0, chamberY1, glassR, glassR, 20)
	// Top and bottom sealing collar rings around glass cylinder.
	lb.titaniumFrame.AddRingY(0, 0, chamberY0, chamberY0+0.07, glassR*0.96, glassR*1.12, 20)
	lb.titaniumFrame.AddRingY(0, 0, chamberY1-0.07, chamberY1, glassR*0.96, glassR*1.12, 20)

	// Glowing frost-blue / theme interior stasis core & internal occupant cradle.
	coreR := glassR * 0.34
	lb.bioGlow.AddCylinderY(0, 0, chamberY0+0.08, chamberY1-0.08, coreR, coreR*0.88, 16)
	// Internal stasis emitter rings inside the chamber.
	for _, frac := range []float64{0.25, 0.50, 0.75} {
		ry := chamberY0 + (chamberY1-chamberY0)*frac
		lb.bioGlow.AddRingY(0, 0, ry-0.02, ry+0.02, coreR*1.15, glassR*0.82, 16)
	}
	// Internal contoured occupant cradle backing along -Z inside glass.
	lb.accentPanel.AddBox(-glassR*0.42, glassR*0.42, chamberY0+0.12, chamberY1-0.14, -glassR*0.72, -glassR*0.48)

	// Upper cryo canopy header cap with status monitor strip.
	lb.ceramicHull.AddCylinderY(0, 0, chamberY1, h-capH*0.25, glassR*1.14, baseR*0.96, 16)
	lb.titaniumFrame.AddCylinderY(0, 0, h-capH*0.25, h, baseR*0.90, baseR*0.74, 8)
	// Front status monitor strip on upper header (+Z).
	monW := glassR * 0.95
	lb.darkScreen.AddBox(-monW*0.5, monW*0.5, chamberY1+capH*0.18, chamberY1+capH*0.64, glassR*0.96, glassR*1.16)
	lb.ledPrimary.AddBox(-monW*0.42, monW*0.18, chamberY1+capH*0.32, chamberY1+capH*0.48, glassR*1.15, glassR*1.18)
	lb.ledAlert.AddBox(monW*0.24, monW*0.40, chamberY1+capH*0.32, chamberY1+capH*0.48, glassR*1.15, glassR*1.18)

	// Side cooling conduit pipes running along left (-X) and right (+X) flanks.
	for _, side := range []float64{-1, 1} {
		px := side * (glassR + 0.09)
		pz := -glassR * 0.25
		lb.titaniumFrame.AddCylinderY(px, pz, pedH*0.65, chamberY1+capH*0.35, 0.036, 0.036, 10)
		lb.titaniumFrame.AddStrut([3]float64{px, chamberY1 + capH*0.35, pz}, [3]float64{side * glassR * 0.85, chamberY1 + capH*0.35, pz}, 0.036, 10)
		lb.titaniumFrame.AddStrut([3]float64{px, pedH * 0.72, pz}, [3]float64{side * glassR * 0.85, pedH * 0.72, pz}, 0.036, 10)
		// Secondary flexible coolant hose.
		px2 := side * (glassR + 0.14)
		pz2 := -glassR * 0.48
		lb.darkRubber.AddCylinderY(px2, pz2, pedH*0.50, chamberY1+capH*0.15, 0.022, 0.022, 8)
		// Clamping collars.
		for _, cy := range []float64{chamberY0 + 0.35*(chamberY1-chamberY0), chamberY0 + 0.70*(chamberY1-chamberY0)} {
			lb.darkRubber.AddCylinderY(px, pz, cy-0.03, cy+0.03, 0.048, 0.048, 10)
		}
	}

	// Side external cryo-vitals mini-console on +X flank.
	cx := baseR * 0.92
	cz := baseR * 0.46
	lb.titaniumFrame.AddBox(cx-0.06, cx+0.06, 0, h*0.44, cz-0.06, cz+0.06)
	lb.ceramicHull.addSlantedBoxX(cx-0.14, cx+0.14, cz+0.02, h*0.46, 0.06, 0.22, 0.42)
	lb.darkScreen.addSlantedBoxX(cx-0.11, cx+0.11, cz+0.03, h*0.49, 0.018, 0.16, 0.42)
	lb.ledPrimary.addSlantedBoxX(cx-0.08, cx+0.08, cz+0.04, h*0.50, 0.010, 0.04, 0.42)
}

// labBuildServerRack builds a tall armored datacenter / AI mainframe cabinet with vented front rack blades,
// blinking status LED strips, rear power cabling conduits, and top cooling fan hood.
func labBuildServerRack(lb *labBuilders, w, d, h float64, rng *labRNG) {
	hw, hd := w*0.5, d*0.5
	footH := 0.06
	hoodH := h * 0.11
	cabY0 := footH
	cabY1 := h - hoodH

	// Four rubberized leveling feet + recessed dark plinth.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lb.darkRubber.AddCylinderY(sx*(hw-0.08), sz*(hd-0.08), 0, footH, 0.055, 0.050, 10)
		}
	}
	lb.titaniumFrame.AddBox(-hw+0.03, hw-0.03, footH*0.5, cabY0+0.06, -hd+0.03, hd-0.03)

	// Armored side panels and corner frame posts.
	postW := 0.065
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			x0 := sx*hw - (sx+1)*0.5*postW
			x1 := x0 + postW
			z0 := sz*hd - (sz+1)*0.5*postW
			z1 := z0 + postW
			lb.titaniumFrame.AddBox(x0, x1, cabY0, cabY1, z0, z1)
		}
	}
	// Side ceramic armor cladding with recessed accent channels.
	lb.ceramicHull.AddBox(-hw, -hw+0.04, cabY0+0.05, cabY1-0.05, -hd+postW, hd-postW)
	lb.ceramicHull.AddBox(hw-0.04, hw, cabY0+0.05, cabY1-0.05, -hd+postW, hd-postW)
	lb.accentPanel.AddBox(-hw-0.01, -hw+0.01, cabY0+0.20, cabY1-0.20, -hd*0.25, hd*0.25)
	lb.accentPanel.AddBox(hw-0.01, hw+0.01, cabY0+0.20, cabY1-0.20, -hd*0.25, hd*0.25)

	// Inner server chassis core.
	lb.darkScreen.AddBox(-hw+postW, hw-postW, cabY0+0.04, cabY1-0.04, -hd+postW, hd-postW*0.6)

	// Vented front rack blades (+Z) with pull handles and blinking LED strips.
	bladeCount := 10 + rng.IntN(3)
	bladeZoneY0 := cabY0 + 0.08
	bladeZoneY1 := cabY1 - 0.08
	bladePitch := (bladeZoneY1 - bladeZoneY0) / float64(bladeCount)
	bladeH := bladePitch * 0.80

	for bi := range bladeCount {
		by0 := bladeZoneY0 + float64(bi)*bladePitch
		by1 := by0 + bladeH
		// Blade faceplate.
		lb.titaniumFrame.AddBox(-hw+postW+0.01, hw-postW-0.01, by0, by1, hd-0.05, hd-0.01)
		// Recessed vent louver slot.
		lb.darkRubber.AddBox(-hw+postW+0.08, hw-postW-0.18, by0+bladeH*0.22, by1-bladeH*0.22, hd-0.015, hd+0.004)
		// Left and right rack pull handles.
		for _, side := range []float64{-1, 1} {
			hx := side * (hw - postW - 0.035)
			lb.ceramicHull.AddBox(hx-0.012, hx+0.012, by0+bladeH*0.18, by1-bladeH*0.18, hd-0.01, hd+0.032)
		}
		// Blinking status LEDs on right side of each blade.
		ledCount := 3
		for li := range ledCount {
			lx := hw - postW - 0.14 + float64(li)*0.028
			ly := by0 + bladeH*0.50
			roll := rng.IntN(5)
			if roll == 0 {
				lb.ledAlert.AddBox(lx, lx+0.016, ly-0.012, ly+0.012, hd-0.01, hd+0.010)
			} else if roll < 4 {
				lb.ledPrimary.AddBox(lx, lx+0.016, ly-0.012, ly+0.012, hd-0.01, hd+0.010)
			}
		}
	}

	// Vertical glowing status light strips framing the front bezel.
	for _, side := range []float64{-1, 1} {
		sx := side * (hw - postW*0.45)
		lb.ledPrimary.AddBox(sx-0.01, sx+0.01, cabY0+0.12, cabY1-0.12, hd-0.008, hd+0.008)
	}

	// Rear power cabling conduits & cooling ducts (-Z).
	lb.ceramicHull.AddBox(-hw+postW, hw-postW, cabY0+0.05, cabY1-0.05, -hd, -hd+0.04)
	for ci := range 3 {
		cx := -hw*0.50 + (w*0.50)*float64(ci)/2.0
		lb.darkRubber.AddCylinderY(cx, -hd-0.035, cabY0+0.06, cabY1-0.08, 0.026, 0.026, 8)
		lb.titaniumFrame.AddBox(cx-0.04, cx+0.04, cabY0+0.40, cabY0+0.46, -hd-0.065, -hd)
		lb.titaniumFrame.AddBox(cx-0.04, cx+0.04, cabY1-0.46, cabY1-0.40, -hd-0.065, -hd)
	}
	// Rear power distribution junction box.
	lb.accentPanel.AddBox(-hw*0.35, hw*0.35, cabY0+0.08, cabY0+0.34, -hd-0.08, -hd)

	// Top cooling fan hood.
	lb.ceramicHull.AddBox(-hw+0.01, hw-0.01, cabY1, h-0.03, -hd+0.01, hd-0.01)
	lb.titaniumFrame.AddBox(-hw+0.04, hw-0.04, h-0.03, h, -hd+0.04, hd-0.04)
	// Dual recessed top exhaust fan housings.
	fanR := min(hw*0.56, hd*0.38)
	for _, fz := range []float64{-hd * 0.36, hd * 0.36} {
		lb.darkRubber.AddRingY(0, fz, h-0.02, h+0.025, fanR*0.72, fanR, 16)
		lb.titaniumFrame.AddCylinderY(0, fz, h-0.025, h+0.01, fanR*0.22, fanR*0.22, 10)
		// Fan blades.
		for bi := range 4 {
			ang := float64(bi) * math.Pi * 0.5
			lb.titaniumFrame.AddRotatedBoxY(0, fz, fanR*1.35, 0.04, h-0.015, h+0.005, ang)
		}
	}
	// Front top thermal status bar.
	lb.ledPrimary.AddBox(-hw*0.45, hw*0.45, cabY1+hoodH*0.35, cabY1+hoodH*0.55, hd-0.01, hd+0.012)
}

// labBuildBioTank builds a tall cylindrical glowing specimen containment tank with bolted steel
// top/bottom caps, vertical support struts, suspended floating bio-specimen core, and control console base.
func labBuildBioTank(lb *labBuilders, w, d, h float64, rng *labRNG) {
	baseR := min(w, d) * 0.45
	baseH := h * 0.20
	capH := h * 0.14
	tankY0 := baseH
	tankY1 := h - capH
	glassR := baseR * 0.74
	fluidR := glassR * 0.86

	// Heavy octagonal base pedestal + bolted steel lower flange resting on Y=0.
	lb.darkRubber.AddCylinderY(0, 0, 0, baseH*0.20, baseR*1.04, baseR*1.02, 8)
	lb.ceramicHull.AddCylinderY(0, 0, baseH*0.20, baseH*0.78, baseR*0.98, baseR*0.88, 8)
	lb.titaniumFrame.AddCylinderY(0, 0, baseH*0.78, baseH, baseR*0.92, baseR*0.92, 16)

	// Bolted steel flange bolts on lower and upper caps.
	boltCount := 8
	for i := range boltCount {
		ang := 2*math.Pi*float64(i)/float64(boltCount) + math.Pi/8
		bx := math.Cos(ang) * baseR * 0.84
		bz := math.Sin(ang) * baseR * 0.84
		lb.titaniumFrame.AddCylinderY(bx, bz, baseH, baseH+0.035, 0.026, 0.024, 6)
		lb.titaniumFrame.AddCylinderY(bx, bz, tankY1-0.035, tankY1, 0.024, 0.026, 6)
	}

	// Cylindrical containment glass vessel & inner glowing bio-fluid column.
	lb.clearGlass.AddCylinderY(0, 0, tankY0, tankY1, glassR, glassR, 24)
	lb.bioGlow.AddCylinderY(0, 0, tankY0+0.05, tankY1-0.05, fluidR, fluidR, 20)

	// Suspended floating bio-specimen core inside the containment fluid.
	specY := tankY0 + (tankY1-tankY0)*0.52
	specR := fluidR * 0.40
	lb.accentPanel.AddSphere(0, specY, 0, specR, 10, 14)
	// Organic specimen lobes / tendrils around central nucleus.
	lobeCount := 5 + rng.IntN(3)
	for i := range lobeCount {
		ang := 2*math.Pi*float64(i)/float64(lobeCount) + rng.RangeF(-0.2, 0.2)
		ly := specY + rng.RangeF(-specR*0.9, specR*0.9)
		lr := specR * rng.RangeF(0.32, 0.52)
		lx := math.Cos(ang) * specR * 0.72
		lz := math.Sin(ang) * specR * 0.72
		lb.accentPanel.AddSphere(lx, ly, lz, lr, 7, 10)
		lb.bioGlow.AddSphere(lx*1.15, ly, lz*1.15, lr*0.42, 6, 8)
	}
	// Suspension tethers from top and bottom caps to specimen core.
	lb.titaniumFrame.AddCylinderY(0, 0, tankY0+0.02, specY-specR*0.7, 0.022, 0.016, 8)
	lb.titaniumFrame.AddCylinderY(0, 0, specY+specR*0.7, tankY1-0.02, 0.016, 0.022, 8)

	// 4 vertical external titanium support struts with mid-height clamping ring.
	strutCount := 4
	strutR := baseR * 0.86
	for i := range strutCount {
		ang := 2*math.Pi*float64(i)/float64(strutCount) + math.Pi*0.25
		sx := math.Cos(ang) * strutR
		sz := math.Sin(ang) * strutR
		lb.titaniumFrame.AddCylinderY(sx, sz, baseH*0.75, tankY1+capH*0.25, 0.042, 0.042, 10)
		// Strut tie-backs into top/bottom flanges.
		lb.titaniumFrame.AddStrut([3]float64{sx, tankY0 + 0.06, sz}, [3]float64{math.Cos(ang) * glassR, tankY0 + 0.06, math.Sin(ang) * glassR}, 0.028, 8)
		lb.titaniumFrame.AddStrut([3]float64{sx, tankY1 - 0.06, sz}, [3]float64{math.Cos(ang) * glassR, tankY1 - 0.06, math.Sin(ang) * glassR}, 0.028, 8)
	}
	midY := 0.5 * (tankY0 + tankY1)
	lb.titaniumFrame.AddRingY(0, 0, midY-0.03, midY+0.03, glassR*1.02, strutR+0.04, 20)

	// Bolted steel top cap & pressure dome.
	lb.titaniumFrame.AddCylinderY(0, 0, tankY1, tankY1+capH*0.32, baseR*0.92, baseR*0.90, 16)
	lb.ceramicHull.AddCylinderY(0, 0, tankY1+capH*0.32, tankY1+capH*0.78, baseR*0.86, baseR*0.58, 12)
	lb.titaniumFrame.AddCylinderY(0, 0, tankY1+capH*0.78, h, baseR*0.44, baseR*0.34, 12)
	lb.ledPrimary.AddRingY(0, 0, tankY1+capH*0.34, tankY1+capH*0.42, baseR*0.85, baseR*0.88, 16)

	// Front integrated control console jutting forward (+Z).
	conW := baseR * 0.96
	conZ0 := baseR * 0.72
	conZ1 := d * 0.50
	lb.ceramicHull.AddBox(-conW*0.5, conW*0.5, 0, baseH*0.95, conZ0, conZ1)
	lb.darkScreen.addSlantedBoxX(-conW*0.42, conW*0.42, 0.5*(conZ0+conZ1)+0.03, baseH*1.02, 0.04, (conZ1-conZ0)*0.95, 0.45)
	lb.ledPrimary.addSlantedBoxX(-conW*0.32, conW*0.10, 0.5*(conZ0+conZ1)+0.04, baseH*1.045, 0.015, 0.08, 0.45)
	lb.ledAlert.addSlantedBoxX(conW*0.18, conW*0.34, 0.5*(conZ0+conZ1)+0.04, baseH*1.045, 0.015, 0.08, 0.45)
}

// labBuildHoloTable builds an octagonal tactical & scientific briefing table with armored angled base,
// backlit glass tabletop, and floating holographic terrain/molecule projection above it.
func labBuildHoloTable(lb *labBuilders, w, d, h float64, rng *labRNG) {
	tableR := min(w, d) * 0.48
	tableY := h * 0.62
	if tableY < 0.78 {
		tableY = 0.78
	}
	rimH := 0.14
	baseR := tableR * 0.56

	// Armored angled octagonal pedestal base resting at Y=0.
	lb.darkRubber.AddCylinderY(0, 0, 0, 0.06, baseR*1.12, baseR*1.08, 8)
	lb.titaniumFrame.AddCylinderY(0, 0, 0.06, tableY*0.32, baseR*1.05, baseR*0.76, 8)
	lb.ceramicHull.AddCylinderY(0, 0, tableY*0.32, tableY-rimH, baseR*0.74, baseR*0.86, 8)

	// Four angled structural buttress legs radiating from pedestal.
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		lx := math.Cos(ang) * tableR * 0.52
		lz := math.Sin(ang) * tableR * 0.52
		lb.ceramicHull.AddRotatedBoxY(lx, lz, 0.18, tableR*0.48, 0.04, tableY-rimH*0.5, -ang)
		lb.accentPanel.AddRotatedBoxY(lx*1.12, lz*1.12, 0.10, tableR*0.22, 0.08, tableY-rimH*1.2, -ang)
	}

	// Octagonal tabletop rim and beveled housing.
	lb.ceramicHull.AddCylinderY(0, 0, tableY-rimH, tableY-0.02, tableR*0.86, tableR, 8)
	lb.titaniumFrame.AddRingY(0, 0, tableY-0.02, tableY+0.025, tableR*0.76, tableR, 8)

	// Four operator touch-control stations integrated into the bevel rim.
	for i := range 4 {
		ang := float64(i) * math.Pi * 0.5
		sx := math.Cos(ang) * tableR * 0.88
		sz := math.Sin(ang) * tableR * 0.88
		lb.darkScreen.AddRotatedBoxY(sx, sz, 0.42, 0.14, tableY+0.01, tableY+0.035, -ang)
		lb.ledPrimary.AddRotatedBoxY(sx, sz, 0.30, 0.04, tableY+0.032, tableY+0.042, -ang)
	}

	// Recessed backlit glass tabletop & hologram emitter well.
	lb.darkScreen.AddCylinderY(0, 0, tableY-0.06, tableY-0.015, tableR*0.76, tableR*0.76, 16)
	lb.clearGlass.AddCylinderY(0, 0, tableY-0.015, tableY+0.015, tableR*0.75, tableR*0.75, 16)
	lb.bioGlow.AddRingY(0, 0, tableY+0.015, tableY+0.03, tableR*0.54, tableR*0.60, 20)
	lb.bioGlow.AddRingY(0, 0, tableY+0.015, tableY+0.028, tableR*0.20, tableR*0.26, 16)

	// Floating holographic molecular/orbital terrain projection above tabletop.
	holoY0 := tableY + 0.12
	holoY1 := h
	holoMidY := 0.5 * (holoY0 + holoY1)
	holoR := tableR * 0.52

	// Central glowing holographic core sphere + orbiting data rings.
	lb.bioGlow.AddSphere(0, holoMidY, 0, holoR*0.24, 8, 12)
	lb.bioGlow.AddRingY(0, 0, holoMidY-0.014, holoMidY+0.014, holoR*0.78, holoR*0.86, 24)
	lb.bioGlow.AddRingY(0, 0, holoY0+0.04, holoY0+0.06, holoR*0.92, holoR*0.98, 24)

	// Orbiting molecular nodes and bond struts.
	nodeCount := 6 + rng.IntN(3)
	var nodes [][3]float64
	for i := range nodeCount {
		ang := 2 * math.Pi * float64(i) / float64(nodeCount)
		nr := holoR * (0.50 + 0.28*float64(i%2))
		ny := holoMidY + math.Sin(ang*2.0+rng.RangeF(-0.3, 0.3))*(holoY1-holoY0)*0.34
		pt := [3]float64{math.Cos(ang) * nr, ny, math.Sin(ang) * nr}
		nodes = append(nodes, pt)
		lb.bioGlow.AddSphere(pt[0], pt[1], pt[2], 0.045, 6, 8)
		lb.bioGlow.AddStrut([3]float64{0, holoMidY, 0}, pt, 0.012, 6)
	}
	for i := range len(nodes) {
		next := nodes[(i+1)%len(nodes)]
		lb.bioGlow.AddStrut(nodes[i], next, 0.010, 6)
	}
}

// labBuildMedBay builds a futuristic automated surgical/medical scanner bed with articulated
// overhead ring scanner arch, side vital-signs monitor arm, and padded white/teal couch.
func labBuildMedBay(lb *labBuilders, w, d, h float64, rng *labRNG) {
	hw, hd := w*0.5, d*0.5
	bedY := h * 0.44
	if bedY < 0.72 {
		bedY = 0.72
	}

	// Heavy clinical hydraulic base pedestal resting on Y=0.
	lb.darkRubber.AddBox(-hw*0.62, hw*0.62, 0, 0.06, -hd*0.58, hd*0.58)
	lb.ceramicHull.AddBox(-hw*0.54, hw*0.54, 0.06, bedY*0.62, -hd*0.48, hd*0.48)
	lb.titaniumFrame.AddBox(-hw*0.36, hw*0.36, bedY*0.62, bedY-0.08, -hd*0.32, hd*0.32)

	// Horizontal structural bed carriage & side rails.
	lb.ceramicHull.AddBox(-hw*0.92, hw*0.92, bedY-0.08, bedY+0.04, -hd*0.56, hd*0.56)
	for _, sz := range []float64{-1, 1} {
		rz := sz * (hd*0.56 + 0.03)
		lb.titaniumFrame.AddBox(-hw*0.86, hw*0.86, bedY-0.03, bedY+0.05, rz-0.025, rz+0.025)
		// Raised safety rail bar.
		lb.titaniumFrame.AddStrut([3]float64{-hw * 0.55, bedY + 0.16, rz}, [3]float64{hw * 0.35, bedY + 0.16, rz}, 0.018, 8)
		lb.titaniumFrame.AddCylinderY(-hw*0.50, rz, bedY+0.04, bedY+0.16, 0.016, 0.016, 8)
		lb.titaniumFrame.AddCylinderY(hw*0.30, rz, bedY+0.04, bedY+0.16, 0.016, 0.016, 8)
	}

	// Padded ergonomic medical couch mattress & angled headrest.
	lb.accentPanel.AddBox(-hw*0.84, hw*0.52, bedY+0.04, bedY+0.14, -hd*0.48, hd*0.48)
	// Angled headrest cushion at +X end.
	lb.accentPanel.AddBox(hw*0.54, hw*0.86, bedY+0.04, bedY+0.18, -hd*0.44, hd*0.44)
	lb.ceramicHull.AddBox(hw*0.64, hw*0.84, bedY+0.18, bedY+0.23, -hd*0.26, hd*0.26)

	// Articulated overhead ring scanner arch spanning across Z (YZ plane) mounted at mid-bed.
	archX := -hw*0.18 + rng.RangeF(-0.08, 0.08)
	archR := min(hd*0.92, (h-bedY)*0.86)
	archCY := bedY + 0.06
	lb.ceramicHull.addArchYZ(archX, archCY, 0, archR, 0.30, 0.16, -0.05, math.Pi+0.05, 18)
	lb.titaniumFrame.addArchYZ(archX, archCY, 0, archR+0.08, 0.20, 0.05, 0.05, math.Pi-0.05, 16)
	// Glowing inner diagnostic scanning emitter strip inside the arch bore.
	lb.bioGlow.addArchYZ(archX, archCY, 0, archR-0.085, 0.08, 0.03, 0.15, math.Pi-0.15, 16)
	// Top scanner status beacon.
	lb.ledPrimary.AddBox(archX-0.12, archX+0.12, archCY+archR+0.08, archCY+archR+0.12, -0.08, 0.08)

	// Side articulated vital-signs monitor arm on -Z flank near head end (+X).
	armBaseX := hw * 0.48
	armBaseZ := -hd * 0.56
	joint1 := [3]float64{armBaseX, bedY + 0.02, armBaseZ}
	joint2 := [3]float64{armBaseX + 0.12, bedY + 0.56, armBaseZ - 0.18}
	joint3 := [3]float64{armBaseX + 0.04, bedY + 0.68, armBaseZ - 0.04}
	lb.titaniumFrame.AddStrut(joint1, joint2, 0.028, 8)
	lb.titaniumFrame.AddStrut(joint2, joint3, 0.024, 8)
	lb.titaniumFrame.AddSphere(joint2[0], joint2[1], joint2[2], 0.042, 6, 8)

	// Floating vital-signs display monitor at joint3.
	monW, monH := 0.44, 0.30
	lb.ceramicHull.AddBox(joint3[0]-monW*0.5, joint3[0]+monW*0.5, joint3[1]-monH*0.5, joint3[1]+monH*0.5, joint3[2]-0.03, joint3[2]+0.02)
	lb.darkScreen.AddBox(joint3[0]-monW*0.44, joint3[0]+monW*0.44, joint3[1]-monH*0.42, joint3[1]+monH*0.42, joint3[2]+0.015, joint3[2]+0.032)
	lb.ledPrimary.AddBox(joint3[0]-monW*0.36, joint3[0]+monW*0.18, joint3[1]+0.02, joint3[1]+0.06, joint3[2]+0.030, joint3[2]+0.038)
	lb.ledPrimary.AddBox(joint3[0]-monW*0.36, joint3[0]+monW*0.26, joint3[1]-0.06, joint3[1]-0.02, joint3[2]+0.030, joint3[2]+0.038)
	lb.ledAlert.AddBox(joint3[0]+monW*0.24, joint3[0]+monW*0.36, joint3[1]+0.02, joint3[1]+0.08, joint3[2]+0.030, joint3[2]+0.038)

	// Base diagnostic strip LEDs along pedestal front (+Z).
	lb.ledPrimary.AddBox(-hw*0.42, hw*0.42, 0.14, 0.18, hd*0.47, hd*0.50)
}

// labBuildLabBench builds a clean-room laboratory workstation desk with reagent shelf,
// glowing sample vials, dual holographic monitors, microscope/analyzer rig, and under-desk storage drawers.
func labBuildLabBench(lb *labBuilders, w, d, h float64, rng *labRNG) {
	hw, hd := w*0.5, d*0.5
	deskY := h * 0.54
	if deskY < 0.78 {
		deskY = 0.78
	}
	shelfY := h * 0.84

	// Clean-room C-frame titanium legs with dark rubber feet.
	legW := 0.06
	for _, sx := range []float64{-1, 1} {
		lx := sx * (hw - 0.08)
		lb.darkRubber.AddBox(lx-legW*0.6, lx+legW*0.6, 0, 0.04, -hd+0.04, hd-0.04)
		lb.titaniumFrame.AddBox(lx-legW*0.5, lx+legW*0.5, 0.04, deskY-0.05, -hd+0.06, -hd+0.14)
		lb.titaniumFrame.AddBox(lx-legW*0.5, lx+legW*0.5, 0.04, deskY-0.05, hd-0.14, hd-0.06)
		lb.titaniumFrame.AddBox(lx-legW*0.5, lx+legW*0.5, 0.08, 0.14, -hd+0.12, hd-0.12)
	}
	// Rear modesty cross-beam.
	lb.titaniumFrame.AddBox(-hw+0.10, hw-0.10, deskY-0.22, deskY-0.05, -hd+0.08, -hd+0.14)

	// Under-desk storage drawer cabinets on left and right ends.
	cabW := w * 0.25
	for _, side := range []float64{-1, 1} {
		cx0 := side*(hw-0.14) - (side+1)*0.5*cabW
		cx1 := cx0 + cabW
		lb.ceramicHull.AddBox(cx0, cx1, 0.14, deskY-0.05, -hd+0.12, hd-0.10)
		// 3 stacked drawers with titanium pull handles.
		for di := range 3 {
			dy0 := 0.18 + float64(di)*(deskY-0.26)/3.0
			dy1 := dy0 + (deskY-0.26)/3.0 - 0.025
			lb.accentPanel.AddBox(cx0+0.02, cx1-0.02, dy0, dy1, hd-0.10, hd-0.075)
			lb.titaniumFrame.AddBox(0.5*(cx0+cx1)-0.08, 0.5*(cx0+cx1)+0.08, 0.5*(dy0+dy1)-0.012, 0.5*(dy0+dy1)+0.012, hd-0.075, hd-0.048)
		}
	}

	// Chemical-resistant worktop slab & dark work mat.
	lb.ceramicHull.AddBox(-hw, hw, deskY-0.05, deskY, -hd, hd)
	lb.darkScreen.AddBox(-hw*0.42, hw*0.42, deskY, deskY+0.008, -hd*0.65, hd*0.78)
	lb.accentPanel.AddBox(-hw, hw, deskY-0.03, deskY-0.01, hd-0.005, hd+0.012)

	// Rear upright posts supporting upper reagent shelf.
	for _, sx := range []float64{-1, 1} {
		px := sx * (hw - 0.14)
		lb.titaniumFrame.AddBox(px-0.03, px+0.03, deskY, h, -hd+0.04, -hd+0.10)
	}
	lb.ceramicHull.AddBox(-hw+0.08, hw-0.08, shelfY-0.03, shelfY, -hd+0.04, -hd+0.34)
	lb.titaniumFrame.AddBox(-hw+0.10, hw-0.10, h-0.05, h, -hd+0.04, -hd+0.12)
	// Under-shelf clean-room task LED bar.
	lb.ledPrimary.AddBox(-hw*0.78, hw*0.78, shelfY-0.045, shelfY-0.03, -hd+0.18, -hd+0.24)

	// Glowing sample vials & reagent flasks on the upper shelf.
	vialCount := 6 + rng.IntN(3)
	for vi := range vialCount {
		vx := -hw*0.72 + (w*0.72)*float64(vi)/float64(max(1, vialCount-1))
		vz := -hd + 0.20 + rng.RangeF(-0.04, 0.04)
		vh := 0.16 + rng.RangeF(0, 0.08)
		vr := 0.028 + rng.RangeF(0, 0.012)
		lb.clearGlass.AddCylinderY(vx, vz, shelfY, shelfY+vh, vr, vr*0.85, 10)
		lb.bioGlow.AddCylinderY(vx, vz, shelfY+0.01, shelfY+vh*0.72, vr*0.74, vr*0.68, 10)
		lb.darkRubber.AddCylinderY(vx, vz, shelfY+vh, shelfY+vh+0.028, vr*0.78, vr*0.72, 8)
	}

	// Dual angled holographic monitors mounted at center-left of bench.
	monStandX := -hw * 0.18
	monStandZ := -hd + 0.16
	lb.titaniumFrame.AddCylinderY(monStandX, monStandZ, deskY, deskY+0.36, 0.024, 0.024, 10)
	for _, side := range []float64{-1, 1} {
		mx := monStandX + side*0.26
		mz := monStandZ + 0.08
		yaw := -side * 0.18
		lb.titaniumFrame.AddRotatedBoxY(mx, mz, 0.44, 0.025, deskY+0.18, deskY+0.46, yaw)
		lb.darkScreen.AddRotatedBoxY(mx, mz+0.01, 0.40, 0.016, deskY+0.20, deskY+0.44, yaw)
		lb.bioGlow.AddRotatedBoxY(mx, mz+0.022, 0.34, 0.008, deskY+0.24, deskY+0.40, yaw)
	}

	// Microscope / bio-analyzer rig on the right (+X) side of desk.
	micX := hw * 0.56
	micZ := 0.04
	lb.ceramicHull.AddBox(micX-0.14, micX+0.14, deskY, deskY+0.05, micZ-0.16, micZ+0.16)
	lb.titaniumFrame.AddBox(micX-0.04, micX+0.04, deskY+0.05, deskY+0.34, micZ-0.14, micZ-0.08)
	lb.titaniumFrame.AddBox(micX-0.04, micX+0.04, deskY+0.28, deskY+0.34, micZ-0.14, micZ+0.06)
	// Specimen stage & glowing slide.
	lb.darkRubber.AddBox(micX-0.10, micX+0.10, deskY+0.12, deskY+0.14, micZ-0.06, micZ+0.10)
	lb.bioGlow.AddBox(micX-0.05, micX+0.05, deskY+0.14, deskY+0.152, micZ-0.02, micZ+0.05)
	// Objective turret & angled eyepiece tubes.
	lb.titaniumFrame.AddCylinderY(micX, micZ+0.02, deskY+0.19, deskY+0.28, 0.036, 0.032, 10)
	lb.titaniumFrame.AddStrut([3]float64{micX - 0.025, deskY + 0.31, micZ + 0.02}, [3]float64{micX - 0.025, deskY + 0.42, micZ + 0.14}, 0.016, 8)
	lb.titaniumFrame.AddStrut([3]float64{micX + 0.025, deskY + 0.31, micZ + 0.02}, [3]float64{micX + 0.025, deskY + 0.42, micZ + 0.14}, 0.016, 8)
	lb.ledAlert.AddBox(micX+0.08, micX+0.12, deskY+0.05, deskY+0.068, micZ+0.10, micZ+0.14)
}

// labBuildContainmentDoor builds a heavy sci-fi blast/airlock laboratory bulkhead doorframe
// with beveled sliding door leaves, glowing lock-status bar, keypad panel, and overhead warning light.
func labBuildContainmentDoor(lb *labBuilders, w, d, h float64, rng *labRNG) {
	hw, hd := w*0.5, d*0.5
	jambW := w * 0.16
	lintelH := h * 0.15
	openW := w - 2*jambW
	openH := h - lintelH

	// Threshold floor kickplate with hazard stripes at Y=0.
	lb.titaniumFrame.AddBox(-hw, hw, 0, 0.05, -hd, hd)
	lb.hazardStripe.AddBox(-openW*0.5, openW*0.5, 0.05, 0.065, -hd*0.85, hd*0.85)

	// Heavy beveled outer bulkhead doorframe jambs & overhead lintel.
	for _, side := range []float64{-1, 1} {
		x0 := side*hw - (side+1)*0.5*jambW
		x1 := x0 + jambW
		lb.ceramicHull.AddBox(x0, x1, 0.05, h, -hd, hd)
		// Inner titanium track channel & airtight rubber seal gasket.
		inX := side * openW * 0.5
		if side < 0 {
			lb.titaniumFrame.AddBox(inX-0.06, inX, 0.05, openH, -hd*0.65, hd*0.65)
			lb.darkRubber.AddBox(inX-0.015, inX+0.015, 0.05, openH, -hd*0.42, hd*0.42)
		} else {
			lb.titaniumFrame.AddBox(inX, inX+0.06, 0.05, openH, -hd*0.65, hd*0.65)
			lb.darkRubber.AddBox(inX-0.015, inX+0.015, 0.05, openH, -hd*0.42, hd*0.42)
		}
		// Outer armor ribs on jambs.
		for ri := range 3 {
			ry := 0.40 + float64(ri)*(openH-0.70)/2.0
			lb.titaniumFrame.AddBox(x0+0.03, x1-0.03, ry, ry+0.08, -hd-0.025, hd+0.025)
		}
	}
	// Overhead bulkhead lintel.
	lb.ceramicHull.AddBox(-hw, hw, openH, h, -hd, hd)
	lb.titaniumFrame.AddBox(-openW*0.52, openW*0.52, openH-0.06, openH+0.04, -hd*0.85, hd*0.85)

	// Dual beveled sliding blast door leaves meeting at center seam.
	seam := 0.025
	leafD := hd * 0.44
	for _, side := range []float64{-1, 1} {
		var lx0, lx1 float64
		if side < 0 {
			lx0 = -openW * 0.5
			lx1 = -seam * 0.5
		} else {
			lx0 = seam * 0.5
			lx1 = openW * 0.5
		}
		// Main blast leaf plate.
		lb.ceramicHull.AddBox(lx0, lx1, 0.065, openH-0.04, -leafD, leafD)
		// Raised armored horizontal stiffener ribs.
		lb.titaniumFrame.AddBox(lx0+0.04, lx1-0.04, openH*0.28, openH*0.36, -leafD-0.03, leafD+0.03)
		lb.titaniumFrame.AddBox(lx0+0.04, lx1-0.04, openH*0.64, openH*0.72, -leafD-0.03, leafD+0.03)
		// Accent lower panel & hazard stripe trim.
		lb.accentPanel.AddBox(lx0+0.06, lx1-0.06, 0.14, openH*0.26, -leafD-0.015, leafD+0.015)
		// Recessed armored observation window slit in upper half.
		winX0 := lx0 + (lx1-lx0)*0.22
		winX1 := lx1 - (lx1-lx0)*0.22
		lb.titaniumFrame.AddBox(winX0-0.03, winX1+0.03, openH*0.76, openH*0.90, -leafD-0.025, leafD+0.025)
		lb.clearGlass.AddBox(winX0, winX1, openH*0.78, openH*0.88, -leafD-0.03, leafD+0.03)
	}

	// Center interlocking lock-status bar & glowing vertical lock indicators.
	lb.titaniumFrame.AddBox(-0.07, 0.07, openH*0.42, openH*0.58, -leafD-0.045, leafD+0.045)
	if rng.IntN(2) == 0 {
		lb.ledPrimary.AddBox(-0.032, 0.032, openH*0.44, openH*0.56, -leafD-0.055, leafD+0.055)
	} else {
		lb.ledAlert.AddBox(-0.032, 0.032, openH*0.44, openH*0.56, -leafD-0.055, leafD+0.055)
	}
	// Horizontal glowing lock-status bar along lintel.
	lb.ledPrimary.AddBox(-openW*0.32, openW*0.32, openH+0.08, openH+0.13, hd-0.01, hd+0.025)
	lb.ledPrimary.AddBox(-openW*0.32, openW*0.32, openH+0.08, openH+0.13, -hd-0.025, -hd+0.01)

	// Biometric keypad panel on right jamb (+X, +Z face).
	kpX := hw - jambW*0.5
	kpY := min(openH*0.55, 1.32)
	lb.titaniumFrame.AddBox(kpX-0.11, kpX+0.11, kpY-0.16, kpY+0.16, hd, hd+0.055)
	lb.darkScreen.AddBox(kpX-0.085, kpX+0.085, kpY+0.02, kpY+0.12, hd+0.045, hd+0.065)
	lb.ledPrimary.AddBox(kpX-0.065, kpX+0.065, kpY-0.12, kpY-0.01, hd+0.045, hd+0.062)
	lb.ledAlert.AddBox(kpX+0.04, kpX+0.075, kpY+0.05, kpY+0.09, hd+0.055, hd+0.070)

	// Overhead warning light housing centered above lintel.
	lb.titaniumFrame.AddBox(-0.22, 0.22, h-0.14, h-0.02, hd, hd+0.10)
	lb.ledAlert.AddBox(-0.16, 0.16, h-0.12, h-0.04, hd+0.08, hd+0.13)
}

// labBuildResearchBay builds a complete miniature sci-fi lab room diorama combining paneled floor,
// L-shaped cutaway laboratory walls, cryo-pod, bio-tank, server rack, holo-table, and lab bench.
func labBuildResearchBay(lb *labBuilders, w, d, h float64, rng *labRNG) {
	hw, hd := w*0.5, d*0.5
	floorH := 0.14
	wallT := 0.20

	// Modular paneled clean-room floor slab resting on Y=0.
	lb.darkRubber.AddBox(-hw, hw, 0, floorH*0.35, -hd, hd)
	lb.ceramicHull.AddBox(-hw, hw, floorH*0.35, floorH, -hd, hd)

	// Recessed floor tile grid seams & glowing floor guide strips.
	cols := max(3, int(math.Round(w/1.4)))
	for ci := 1; ci < cols; ci++ {
		fx := -hw + w*float64(ci)/float64(cols)
		lb.titaniumFrame.AddBox(fx-0.02, fx+0.02, floorH-0.01, floorH+0.008, -hd+0.10, hd-0.10)
	}
	rows := max(3, int(math.Round(d/1.4)))
	for ri := 1; ri < rows; ri++ {
		fz := -hd + d*float64(ri)/float64(rows)
		lb.titaniumFrame.AddBox(-hw+0.10, hw-0.10, floorH-0.01, floorH+0.008, fz-0.02, fz+0.02)
	}
	// Illuminated floor perimeter guide strips.
	lb.ledPrimary.AddBox(-hw+0.35, hw-0.35, floorH-0.005, floorH+0.010, hd-0.38, hd-0.32)
	lb.hazardStripe.AddBox(-hw+0.25, hw-0.25, floorH-0.005, floorH+0.010, hd-0.18, hd-0.08)

	// Cutaway L-shaped back (-Z) and left (-X) laboratory bulkhead walls.
	lb.ceramicHull.AddBox(-hw, hw, floorH, h, -hd, -hd+wallT)
	lb.ceramicHull.AddBox(-hw, -hw+wallT, floorH, h, -hd+wallT, hd)
	// Wall base molding & accent stripe.
	lb.darkRubber.AddBox(-hw+wallT, hw, floorH, floorH+0.14, -hd+wallT, -hd+wallT+0.04)
	lb.darkRubber.AddBox(-hw+wallT, -hw+wallT+0.04, floorH, floorH+0.14, -hd+wallT, hd)
	lb.accentPanel.AddBox(-hw+wallT, hw, h*0.46, h*0.54, -hd+wallT-0.01, -hd+wallT+0.025)
	lb.accentPanel.AddBox(-hw+wallT-0.01, -hw+wallT+0.025, h*0.46, h*0.54, -hd+wallT, hd)

	// Structural vertical wall ribs & overhead light truss header.
	for ci := range 5 {
		rx := -hw + wallT + (w-wallT)*float64(ci)/4.0
		lb.titaniumFrame.AddBox(rx-0.06, rx+0.06, floorH, h, -hd+wallT-0.02, -hd+wallT+0.08)
	}
	for ri := range 4 {
		rz := -hd + wallT + (d-wallT)*float64(ri)/3.0
		lb.titaniumFrame.AddBox(-hw+wallT-0.02, -hw+wallT+0.08, floorH, h, rz-0.06, rz+0.06)
	}
	// Overhead ceiling header beam & clean-room LED strips.
	lb.titaniumFrame.AddBox(-hw, hw, h-0.16, h, -hd, -hd+wallT+0.24)
	lb.titaniumFrame.AddBox(-hw, -hw+wallT+0.24, h-0.16, h, -hd, hd)
	lb.ledPrimary.AddBox(-hw+0.60, hw-0.60, h-0.18, h-0.15, -hd+wallT+0.06, -hd+wallT+0.16)
	lb.ledPrimary.AddBox(-hw+wallT+0.06, -hw+wallT+0.16, h-0.18, h-0.15, -hd+0.60, hd-0.60)

	// Populate the research bay with scaled sub-props resting cleanly on floorH.
	usableH := h - floorH - 0.12

	// 1. Cryo-pod in back-left quadrant.
	var cryo labBuilders
	labBuildCryoPod(&cryo, min(1.25, w*0.20), min(1.30, d*0.24), min(2.25, usableH*0.92), rng)
	labMergeBuilders(lb, &cryo, [3]float64{-hw + wallT + 1.05, floorH, -hd + wallT + 1.00}, 0.28)

	// 2. Bio-tank in back-right quadrant.
	var bio labBuilders
	labBuildBioTank(&bio, min(1.30, w*0.21), min(1.30, d*0.24), min(2.40, usableH*0.96), rng)
	labMergeBuilders(lb, &bio, [3]float64{hw - 1.15, floorH, -hd + wallT + 1.05}, -0.35)

	// 3. Server rack along back-center-right wall.
	var srv labBuilders
	labBuildServerRack(&srv, min(0.90, w*0.15), min(1.00, d*0.20), min(2.15, usableH*0.88), rng)
	labMergeBuilders(lb, &srv, [3]float64{0.25, floorH, -hd + wallT + 0.72}, 0)

	// 4. Holo-table as centerpiece of the research bay floor.
	var holo labBuilders
	labBuildHoloTable(&holo, min(1.90, w*0.30), min(1.90, d*0.35), min(1.42, usableH*0.58), rng)
	labMergeBuilders(lb, &holo, [3]float64{0.55, floorH, 0.72}, 0)

	// 5. Lab bench along the left (-X) wall facing inward (+X).
	var bench labBuilders
	labBuildLabBench(&bench, min(2.00, d*0.38), min(0.88, w*0.16), min(1.58, usableH*0.65), rng)
	labMergeBuilders(lb, &bench, [3]float64{-hw + wallT + 0.65, floorH, 1.05}, math.Pi*0.5)
}
