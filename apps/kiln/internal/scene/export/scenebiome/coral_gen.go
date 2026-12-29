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

// Supported procedural underwater coral reef, kelp forest, sunken wreck, and abyssal prop presets for BuildCoral.
const (
	CoralTypeStaghornCoral = "staghorn-coral"
	CoralTypeBrainCoral    = "brain-coral"
	CoralTypeKelpForest    = "kelp-forest"
	CoralTypeAnemone       = "anemone"
	CoralTypeSeaArch       = "sea-arch"
	CoralTypeSunkenAnchor  = "sunken-anchor"
	CoralTypeAbyssalVent   = "abyssal-vent"
	CoralTypeReefDiorama   = "reef-diorama"
)

// Supported underwater biome zone palettes for BuildCoral.
const (
	CoralZoneTropical = "tropical"
	CoralZoneKelpCold = "kelp-cold"
	CoralZoneAbyssal  = "abyssal"
	CoralZoneBleached = "bleached"
)

// Default parameters for procedural underwater reef prop generation.
const (
	DefaultCoralType = CoralTypeStaghornCoral
	DefaultCoralZone = CoralZoneTropical
	DefaultCoralGlow = 1.0
	DefaultCoralSeed = int64(1)
)

// CoralTypes returns all 8 supported underwater coral reef and abyssal prop presets in canonical order.
func CoralTypes() []string {
	return []string{
		CoralTypeStaghornCoral,
		CoralTypeBrainCoral,
		CoralTypeKelpForest,
		CoralTypeAnemone,
		CoralTypeSeaArch,
		CoralTypeSunkenAnchor,
		CoralTypeAbyssalVent,
		CoralTypeReefDiorama,
	}
}

// CoralZones returns all 4 supported underwater biome zone palettes in canonical order.
func CoralZones() []string {
	return []string{
		CoralZoneTropical,
		CoralZoneKelpCold,
		CoralZoneAbyssal,
		CoralZoneBleached,
	}
}

// CoralSpec configures procedural underwater coral reef, kelp forest, sunken wreck, and abyssal prop generation.
// All assets are ground-aligned with their bottom resting flush on Y = 0 and front facing +Z.
type CoralSpec struct {
	Type   string   `json:"type"`
	Zone   string   `json:"zone,omitempty"`
	Glow   *float64 `json:"glow,omitempty"`
	Width  float64  `json:"width,omitempty"`
	Depth  float64  `json:"depth,omitempty"`
	Height float64  `json:"height,omitempty"`
	Seed   int64    `json:"seed,omitempty"`
}

// CoralStats summarizes a generated procedural underwater reef or abyssal prop asset.
type CoralStats struct {
	Type        string         `json:"type"`
	Zone        string         `json:"zone"`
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

type coralMatDef struct {
	Color     math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	Roughness float32     `json:"-" yaml:"-" xml:"-"`
	Metallic  float32     `json:"-" yaml:"-" xml:"-"`
	Emissive  math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

type coralPalette struct {
	coralPink     coralMatDef
	coralOrange   coralMatDef
	coralPurple   coralMatDef
	reefLimestone coralMatDef
	seabedSand    coralMatDef
	kelpFrond     coralMatDef
	kelpBladder   coralMatDef
	anemoneBody   coralMatDef
	biolumGlow    coralMatDef
	rustedIron    coralMatDef
	barnacleCrust coralMatDef
	abyssalCrust  coralMatDef
	ventGlow      coralMatDef
}

type coralResolvedSpec struct {
	assetType string
	zone      string
	glow      float64
	width     float64
	depth     float64
	height    float64
	seed      int64
	palette   coralPalette
}

func coralDefaultDims(assetType string) (w, d, h float64) {
	switch assetType {
	case CoralTypeStaghornCoral:
		return 2.8, 2.6, 2.4
	case CoralTypeBrainCoral:
		return 2.8, 2.6, 1.8
	case CoralTypeKelpForest:
		return 3.2, 3.0, 5.6
	case CoralTypeAnemone:
		return 2.4, 2.4, 1.7
	case CoralTypeSeaArch:
		return 6.8, 3.2, 4.8
	case CoralTypeSunkenAnchor:
		return 3.4, 3.0, 2.6
	case CoralTypeAbyssalVent:
		return 3.4, 3.2, 4.6
	case CoralTypeReefDiorama:
		return 13.0, 11.5, 5.6
	default:
		return 3.0, 3.0, 3.0
	}
}

func coralHexColor(hex string) math3d.Vec4 {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) != 6 {
		return math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}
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
		W: 1,
	}
}

func coralEmissive(hex string, strength float32) math3d.Vec3 {
	if strength <= 0 {
		return math3d.Vec3{}
	}
	c := coralHexColor(hex)
	return math3d.Vec3{X: c.X * strength, Y: c.Y * strength, Z: c.Z * strength}
}

func coralResolvePalette(zone string, glow float64) (coralPalette, bool) {
	g := float32(glow)
	switch zone {
	case CoralZoneTropical:
		return coralPalette{
			coralPink:     coralMatDef{Color: coralHexColor("#f25c84"), Roughness: 0.62, Metallic: 0.0},
			coralOrange:   coralHexColorMat("#f07c3c", 0.66, 0.0),
			coralPurple:   coralHexColorMat("#9c4ed6", 0.64, 0.0),
			reefLimestone: coralHexColorMat("#8f8a7c", 0.88, 0.0),
			seabedSand:    coralHexColorMat("#d8cba4", 0.92, 0.0),
			kelpFrond:     coralHexColorMat("#3d7842", 0.56, 0.0),
			kelpBladder:   coralHexColorMat("#7ca03e", 0.42, 0.0),
			anemoneBody:   coralHexColorMat("#c8467a", 0.48, 0.0),
			biolumGlow:    coralMatDef{Color: coralHexColor("#4ef2e4"), Roughness: 0.24, Metallic: 0.0, Emissive: coralEmissive("#36f0e0", 2.2*g)},
			rustedIron:    coralHexColorMat("#5b4338", 0.56, 0.76),
			barnacleCrust: coralHexColorMat("#cbc4b2", 0.84, 0.0),
			abyssalCrust:  coralHexColorMat("#383a44", 0.86, 0.12),
			ventGlow:      coralMatDef{Color: coralHexColor("#ff7b2e"), Roughness: 0.22, Metallic: 0.0, Emissive: coralEmissive("#ff6820", 2.6*g)},
		}, true
	case CoralZoneKelpCold:
		return coralPalette{
			coralPink:     coralHexColorMat("#c96b76", 0.66, 0.0),
			coralOrange:   coralHexColorMat("#c47a44", 0.70, 0.0),
			coralPurple:   coralHexColorMat("#6c5c9c", 0.68, 0.0),
			reefLimestone: coralHexColorMat("#54626b", 0.88, 0.0),
			seabedSand:    coralHexColorMat("#7e8a88", 0.92, 0.0),
			kelpFrond:     coralHexColorMat("#2f5e3e", 0.52, 0.0),
			kelpBladder:   coralHexColorMat("#6a843c", 0.40, 0.0),
			anemoneBody:   coralHexColorMat("#7a5c88", 0.50, 0.0),
			biolumGlow:    coralMatDef{Color: coralHexColor("#62d8ff"), Roughness: 0.24, Metallic: 0.0, Emissive: coralEmissive("#42c8ff", 2.0*g)},
			rustedIron:    coralHexColorMat("#463b36", 0.58, 0.74),
			barnacleCrust: coralHexColorMat("#a6b0ae", 0.84, 0.0),
			abyssalCrust:  coralHexColorMat("#2d363e", 0.86, 0.14),
			ventGlow:      coralMatDef{Color: coralHexColor("#38d6c4"), Roughness: 0.22, Metallic: 0.0, Emissive: coralEmissive("#24c8b8", 2.4*g)},
		}, true
	case CoralZoneAbyssal:
		return coralPalette{
			coralPink:     coralHexColorMat("#9e3474", 0.58, 0.0),
			coralOrange:   coralHexColorMat("#c44e2e", 0.62, 0.0),
			coralPurple:   coralHexColorMat("#563298", 0.60, 0.0),
			reefLimestone: coralHexColorMat("#2d323e", 0.88, 0.06),
			seabedSand:    coralHexColorMat("#282e38", 0.92, 0.04),
			kelpFrond:     coralHexColorMat("#1f4a44", 0.54, 0.0),
			kelpBladder:   coralHexColorMat("#2e7268", 0.42, 0.0),
			anemoneBody:   coralHexColorMat("#542a68", 0.44, 0.0),
			biolumGlow:    coralMatDef{Color: coralHexColor("#38f8d8"), Roughness: 0.20, Metallic: 0.0, Emissive: coralEmissive("#24ffe0", 2.8*g)},
			rustedIron:    coralHexColorMat("#3a2e2c", 0.60, 0.72),
			barnacleCrust: coralHexColorMat("#686e78", 0.84, 0.0),
			abyssalCrust:  coralHexColorMat("#1e2128", 0.86, 0.16),
			ventGlow:      coralMatDef{Color: coralHexColor("#ff6a1c"), Roughness: 0.18, Metallic: 0.0, Emissive: coralEmissive("#ff5814", 3.1*g)},
		}, true
	case CoralZoneBleached:
		return coralPalette{
			coralPink:     coralHexColorMat("#e4ddd2", 0.78, 0.0),
			coralOrange:   coralHexColorMat("#ddd4c2", 0.80, 0.0),
			coralPurple:   coralHexColorMat("#cfc9c4", 0.78, 0.0),
			reefLimestone: coralHexColorMat("#a6a094", 0.90, 0.0),
			seabedSand:    coralHexColorMat("#dcd6c4", 0.92, 0.0),
			kelpFrond:     coralHexColorMat("#6e7a62", 0.64, 0.0),
			kelpBladder:   coralHexColorMat("#8c9274", 0.54, 0.0),
			anemoneBody:   coralHexColorMat("#c8c2bc", 0.62, 0.0),
			biolumGlow:    coralMatDef{Color: coralHexColor("#b6e6e2"), Roughness: 0.30, Metallic: 0.0, Emissive: coralEmissive("#8ed8d2", 1.2*g)},
			rustedIron:    coralHexColorMat("#6e5a4e", 0.62, 0.68),
			barnacleCrust: coralHexColorMat("#e6e0d4", 0.86, 0.0),
			abyssalCrust:  coralHexColorMat("#5c5a56", 0.88, 0.08),
			ventGlow:      coralMatDef{Color: coralHexColor("#d8a480"), Roughness: 0.28, Metallic: 0.0, Emissive: coralEmissive("#d49266", 1.4*g)},
		}, true
	default:
		return coralPalette{}, false
	}
}

func coralHexColorMat(hex string, roughness, metallic float32) coralMatDef {
	return coralMatDef{
		Color:     coralHexColor(hex),
		Roughness: roughness,
		Metallic:  metallic,
	}
}

func coralIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func coralResolveSpec(spec CoralSpec) (coralResolvedSpec, error) {
	assetType := strings.ToLower(strings.TrimSpace(spec.Type))
	if assetType == "" {
		assetType = DefaultCoralType
	}
	validType := false
	for _, t := range CoralTypes() {
		if assetType == t {
			validType = true
			break
		}
	}
	if !validType {
		return coralResolvedSpec{}, fmt.Errorf("scene: unsupported coral type %q (want one of: %s)", spec.Type, strings.Join(CoralTypes(), ", "))
	}

	zone := strings.ToLower(strings.TrimSpace(spec.Zone))
	if zone == "" {
		zone = DefaultCoralZone
	}

	glow := DefaultCoralGlow
	if spec.Glow != nil {
		glow = *spec.Glow
		if math.IsNaN(glow) || math.IsInf(glow, 0) || glow < 0 || glow > 3 {
			return coralResolvedSpec{}, fmt.Errorf("scene: coral glow must be within [0, 3], got %v", glow)
		}
	}

	palette, ok := coralResolvePalette(zone, glow)
	if !ok {
		return coralResolvedSpec{}, fmt.Errorf("scene: unsupported coral zone %q (want one of: %s)", spec.Zone, strings.Join(CoralZones(), ", "))
	}

	defW, defD, defH := coralDefaultDims(assetType)
	w := spec.Width
	if w == 0 {
		w = defW
	} else if !coralIsPositiveFinite(w) {
		return coralResolvedSpec{}, fmt.Errorf("scene: coral width must be positive, got %v", spec.Width)
	}
	d := spec.Depth
	if d == 0 {
		d = defD
	} else if !coralIsPositiveFinite(d) {
		return coralResolvedSpec{}, fmt.Errorf("scene: coral depth must be positive, got %v", spec.Depth)
	}
	h := spec.Height
	if h == 0 {
		h = defH
	} else if !coralIsPositiveFinite(h) {
		return coralResolvedSpec{}, fmt.Errorf("scene: coral height must be positive, got %v", spec.Height)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultCoralSeed
	}

	return coralResolvedSpec{
		assetType: assetType,
		zone:      zone,
		glow:      glow,
		width:     w,
		depth:     d,
		height:    h,
		seed:      seed,
		palette:   palette,
	}, nil
}

// coralRNG is a deterministic xorshift64* PRNG for underwater reef variation.
type coralRNG struct {
	state uint64
}

func coralNewRNG(seed int64) *coralRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &coralRNG{state: s}
}

func (r *coralRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *coralRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *coralRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// coralMeshBuilder accumulates indexed triangle geometry with clean UVs and outward unit normals.
type coralMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func coralNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func coralCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func coralDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func coralSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func coralAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func coralScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func coralOrthoBasis(dir [3]float64) (u, v [3]float64) {
	d := coralNormalize3(dir)
	up := [3]float64{0, 1, 0}
	if math.Abs(d[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u = coralNormalize3(coralCross3(up, d))
	v = coralNormalize3(coralCross3(d, u))
	return u, v
}

func coralTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *coralMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	nn := coralNormalize3(n)
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *coralMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := coralNormalize3(n)
	i0 := b.AddVertex(p0, nn, coralTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, coralTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, coralTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *coralMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := coralNormalize3(n)
	i0 := b.AddVertex(p0, nn, coralTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, coralTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, coralTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, coralTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *coralMeshBuilder) AddDoubleQuad(p0, p1, p2, p3 [3]float64) {
	n := coralNormalize3(coralCross3(coralSub3(p1, p0), coralSub3(p2, p0)))
	b.AddQuad(p0, p1, p2, p3, n)
	negN := [3]float64{-n[0], -n[1], -n[2]}
	b.AddQuad(p0, p3, p2, p1, negN)
}

func (b *coralMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	// +Y
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	// -Y
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
	// +Z
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	// -Z
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	// +X
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	// -X
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
}

func (b *coralMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 3 {
		rings = 3
	}
	if segs < 5 {
		segs = 5
	}
	base := uint32(len(b.Pos))
	for i := 0; i <= rings; i++ {
		v := float64(i) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := [3]float64{cx + rx*nx, cy + ry*ny, cz + rz*nz}
			n := coralNormalize3([3]float64{nx / max(rx, 1e-4), ny / max(ry, 1e-4), nz / max(rz, 1e-4)})
			b.AddVertex(p, n, math3d.Vec2{X: float32(u * 2), Y: float32(v)})
		}
	}
	stride := uint32(segs + 1)
	for i := 0; i < rings; i++ {
		for j := 0; j < segs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			c := a + stride
			b.Idx = append(b.Idx, a, a+1, c+1, a, c+1, c)
		}
	}
}

// addRock appends an organic displaced reef rock boulder grounded at minY = cy - ry*0.65.
func (b *coralMeshBuilder) addRock(cx, cy, cz, rx, ry, rz float64, rng *coralRNG) {
	rings, segs := 6, 10
	p0 := rng.RangeF(0, 6.28)
	p1 := rng.RangeF(0, 6.28)
	p2 := rng.RangeF(0, 6.28)

	pts := make([][3]float64, (rings+1)*(segs+1))
	for i := 0; i <= rings; i++ {
		v := float64(i) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			disp := 1.0 + 0.14*math.Sin(3*theta+p0)*sp + 0.10*math.Cos(2*phi+p1) + 0.08*math.Sin(4*theta-2*phi+p2)*sp
			if ny < -0.2 {
				// Flatten underside so reef rocks sit firmly on the seabed.
				ny = -0.2 + (ny+0.2)*0.45
			}
			pts[i*(segs+1)+j] = [3]float64{
				cx + rx*nx*disp,
				cy + ry*ny*disp,
				cz + rz*nz*disp,
			}
		}
	}

	for i := 0; i < rings; i++ {
		for j := 0; j < segs; j++ {
			a := pts[i*(segs+1)+j]
			bb := pts[i*(segs+1)+j+1]
			c := pts[(i+1)*(segs+1)+j+1]
			d := pts[(i+1)*(segs+1)+j]
			n := coralNormalize3(coralCross3(coralSub3(bb, a), coralSub3(c, a)))
			if coralDot3(n, coralSub3(a, [3]float64{cx, cy, cz})) < 0 {
				n = [3]float64{-n[0], -n[1], -n[2]}
				b.AddQuad(a, d, c, bb, n)
			} else {
				b.AddQuad(a, bb, c, d, n)
			}
		}
	}
}

// addCylinderY appends a vertical tapered cylinder between y0 and y1 with optional end caps.
func (b *coralMeshBuilder) AddCylinderY(cx, cz, y0, y1, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 5 {
		segs = 5
	}
	dy := y1 - y0
	if dy <= 1e-6 {
		return
	}
	slope := (r0 - r1) / dy
	base := uint32(len(b.Pos))
	for j := 0; j <= segs; j++ {
		u := float64(j) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := coralNormalize3([3]float64{ca, slope, sa})
		b.AddVertex([3]float64{cx + r0*ca, y0, cz + r0*sa}, n, math3d.Vec2{X: float32(u * 2), Y: 0})
		b.AddVertex([3]float64{cx + r1*ca, y1, cz + r1*sa}, n, math3d.Vec2{X: float32(u * 2), Y: float32(dy)})
	}
	for j := 0; j < segs; j++ {
		i0 := base + uint32(j*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		b.Idx = append(b.Idx, i0, i2, i3, i0, i3, i1)
	}
	if capTop && r1 > 1e-5 {
		cIdx := b.AddVertex([3]float64{cx, y1, cz}, [3]float64{0, 1, 0}, math3d.Vec2{X: 0.5, Y: 0.5})
		rimBase := uint32(len(b.Pos))
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.AddVertex([3]float64{cx + r1*ca, y1, cz + r1*sa}, [3]float64{0, 1, 0}, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for j := 0; j < segs; j++ {
			b.Idx = append(b.Idx, cIdx, rimBase+uint32(j+1), rimBase+uint32(j))
		}
	}
	if capBot && r0 > 1e-5 {
		cIdx := b.AddVertex([3]float64{cx, y0, cz}, [3]float64{0, -1, 0}, math3d.Vec2{X: 0.5, Y: 0.5})
		rimBase := uint32(len(b.Pos))
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.AddVertex([3]float64{cx + r0*ca, y0, cz + r0*sa}, [3]float64{0, -1, 0}, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for j := 0; j < segs; j++ {
			b.Idx = append(b.Idx, cIdx, rimBase+uint32(j), rimBase+uint32(j+1))
		}
	}
}

// addTube sweeps a circular cross-section along pts with per-point radii.
func (b *coralMeshBuilder) AddTube(pts [][3]float64, radii []float64, segs int, capStart, capEnd bool) {
	nPts := len(pts)
	if nPts < 2 || len(radii) != nPts {
		return
	}
	if segs < 5 {
		segs = 5
	}

	// Parallel-transport frame along the polyline to prevent twist artifacts.
	tangents := make([][3]float64, nPts)
	for i := range nPts {
		var d [3]float64
		switch {
		case i == 0:
			d = coralSub3(pts[1], pts[0])
		case i == nPts-1:
			d = coralSub3(pts[nPts-1], pts[nPts-2])
		default:
			d = coralSub3(pts[i+1], pts[i-1])
		}
		tangents[i] = coralNormalize3(d)
	}

	uVecs := make([][3]float64, nPts)
	vVecs := make([][3]float64, nPts)
	uVecs[0], vVecs[0] = coralOrthoBasis(tangents[0])
	for i := 1; i < nPts; i++ {
		t := tangents[i]
		prevU := uVecs[i-1]
		proj := coralSub3(prevU, coralScale3(t, coralDot3(prevU, t)))
		if math.Sqrt(coralDot3(proj, proj)) < 1e-6 {
			uVecs[i], vVecs[i] = coralOrthoBasis(t)
		} else {
			uVecs[i] = coralNormalize3(proj)
			vVecs[i] = coralNormalize3(coralCross3(t, uVecs[i]))
		}
	}

	base := uint32(len(b.Pos))
	dist := 0.0
	for i := range nPts {
		if i > 0 {
			d := coralSub3(pts[i], pts[i-1])
			dist += math.Sqrt(coralDot3(d, d))
		}
		r := max(radii[i], 1e-4)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := coralAdd3(coralScale3(uVecs[i], ca), coralScale3(vVecs[i], sa))
			p := coralAdd3(pts[i], coralScale3(radial, r))
			b.AddVertex(p, radial, math3d.Vec2{X: float32(u), Y: float32(dist * 2)})
		}
	}

	stride := uint32(segs + 1)
	for i := 0; i < nPts-1; i++ {
		for j := 0; j < segs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			c := a + stride
			b.Idx = append(b.Idx, a, a+1, c+1, a, c+1, c)
		}
	}

	if capStart && radii[0] > 1e-5 {
		n := coralScale3(tangents[0], -1)
		cIdx := b.AddVertex(pts[0], n, math3d.Vec2{X: 0.5, Y: 0.5})
		rim := uint32(len(b.Pos))
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			radial := coralAdd3(coralScale3(uVecs[0], math.Cos(ang)), coralScale3(vVecs[0], math.Sin(ang)))
			p := coralAdd3(pts[0], coralScale3(radial, radii[0]))
			b.AddVertex(p, n, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for j := 0; j < segs; j++ {
			b.Idx = append(b.Idx, cIdx, rim+uint32(j+1), rim+uint32(j))
		}
	}
	if capEnd && radii[nPts-1] > 1e-5 {
		n := tangents[nPts-1]
		cIdx := b.AddVertex(pts[nPts-1], n, math3d.Vec2{X: 0.5, Y: 0.5})
		rim := uint32(len(b.Pos))
		for j := 0; j <= segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			radial := coralAdd3(coralScale3(uVecs[nPts-1], math.Cos(ang)), coralScale3(vVecs[nPts-1], math.Sin(ang)))
			p := coralAdd3(pts[nPts-1], coralScale3(radial, radii[nPts-1]))
			b.AddVertex(p, n, math3d.Vec2{X: float32(0.5 + 0.5*math.Cos(ang)), Y: float32(0.5 + 0.5*math.Sin(ang))})
		}
		for j := 0; j < segs; j++ {
			b.Idx = append(b.Idx, cIdx, rim+uint32(j), rim+uint32(j+1))
		}
	}
}

// addTorus appends a torus centered at center with ring axis normal, major radius R, and tube radius r.
func (b *coralMeshBuilder) AddTorus(center, axis [3]float64, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 8 {
		majSegs = 8
	}
	if minSegs < 5 {
		minSegs = 5
	}
	uAxis, vAxis := coralOrthoBasis(axis)
	wAxis := coralNormalize3(axis)

	base := uint32(len(b.Pos))
	for i := 0; i <= majSegs; i++ {
		u := float64(i) / float64(majSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		ringDir := coralAdd3(coralScale3(uAxis, ct), coralScale3(vAxis, st))
		ringCenter := coralAdd3(center, coralScale3(ringDir, majorR))
		for j := 0; j <= minSegs; j++ {
			v := float64(j) / float64(minSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := coralNormalize3(coralAdd3(coralScale3(ringDir, cp), coralScale3(wAxis, sp)))
			p := coralAdd3(ringCenter, coralScale3(n, minorR))
			b.AddVertex(p, n, math3d.Vec2{X: float32(u * 4), Y: float32(v)})
		}
	}
	stride := uint32(minSegs + 1)
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			c := a + stride
			b.Idx = append(b.Idx, a, c, c+1, a, c+1, a+1)
		}
	}
}

// addRibbon appends a double-sided undulating botanical ribbon (e.g. kelp frond) along a centerline.
func (b *coralMeshBuilder) addRibbon(pts [][3]float64, widths []float64, sideDir [3]float64, ruffleAmp float64) {
	n := len(pts)
	if n < 2 || len(widths) != n {
		return
	}
	side := coralNormalize3(sideDir)
	for i := 0; i < n-1; i++ {
		t0 := float64(i) / float64(n-1)
		t1 := float64(i+1) / float64(n-1)
		w0, w1 := widths[i]*0.5, widths[i+1]*0.5
		r0 := ruffleAmp * math.Sin(t0*math.Pi*5.0)
		r1 := ruffleAmp * math.Sin(t1*math.Pi*5.0)

		p0L := coralAdd3(pts[i], coralScale3(side, -w0))
		p0R := coralAdd3(pts[i], coralScale3(side, w0))
		p0L[1] += r0
		p0R[1] -= r0

		p1L := coralAdd3(pts[i+1], coralScale3(side, -w1))
		p1R := coralAdd3(pts[i+1], coralScale3(side, w1))
		p1L[1] += r1
		p1R[1] -= r1

		b.AddDoubleQuad(p0L, p0R, p1R, p1L)
	}
}

type coralBuilders struct {
	coralPink     coralMeshBuilder
	coralOrange   coralMeshBuilder
	coralPurple   coralMeshBuilder
	reefLimestone coralMeshBuilder
	seabedSand    coralMeshBuilder
	kelpFrond     coralMeshBuilder
	kelpBladder   coralMeshBuilder
	anemoneBody   coralMeshBuilder
	biolumGlow    coralMeshBuilder
	rustedIron    coralMeshBuilder
	barnacleCrust coralMeshBuilder
	abyssalCrust  coralMeshBuilder
	ventGlow      coralMeshBuilder
}

func coralMergeBuilder(dst, src *coralMeshBuilder, ox, oy, oz float64) {
	if len(src.Pos) == 0 {
		return
	}
	base := uint32(len(dst.Pos))
	fx, fy, fz := float32(ox), float32(oy), float32(oz)
	for _, p := range src.Pos {
		dst.Pos = append(dst.Pos, math3d.Vec3{X: p.X + fx, Y: p.Y + fy, Z: p.Z + fz})
	}
	dst.Nrm = append(dst.Nrm, src.Nrm...)
	dst.Uv = append(dst.Uv, src.Uv...)
	for _, idx := range src.Idx {
		dst.Idx = append(dst.Idx, base+idx)
	}
}

func coralMergeInto(dst, src *coralBuilders, ox, oy, oz float64) {
	coralMergeBuilder(&dst.coralPink, &src.coralPink, ox, oy, oz)
	coralMergeBuilder(&dst.coralOrange, &src.coralOrange, ox, oy, oz)
	coralMergeBuilder(&dst.coralPurple, &src.coralPurple, ox, oy, oz)
	coralMergeBuilder(&dst.reefLimestone, &src.reefLimestone, ox, oy, oz)
	coralMergeBuilder(&dst.seabedSand, &src.seabedSand, ox, oy, oz)
	coralMergeBuilder(&dst.kelpFrond, &src.kelpFrond, ox, oy, oz)
	coralMergeBuilder(&dst.kelpBladder, &src.kelpBladder, ox, oy, oz)
	coralMergeBuilder(&dst.anemoneBody, &src.anemoneBody, ox, oy, oz)
	coralMergeBuilder(&dst.biolumGlow, &src.biolumGlow, ox, oy, oz)
	coralMergeBuilder(&dst.rustedIron, &src.rustedIron, ox, oy, oz)
	coralMergeBuilder(&dst.barnacleCrust, &src.barnacleCrust, ox, oy, oz)
	coralMergeBuilder(&dst.abyssalCrust, &src.abyssalCrust, ox, oy, oz)
	coralMergeBuilder(&dst.ventGlow, &src.ventGlow, ox, oy, oz)
}

// BuildCoral generates a procedural underwater coral reef, kelp forest, sunken wreck, or abyssal prop
// with distinct PBR materials, clean UVs, outward unit normals, and glTF tangents.
func BuildCoral(spec CoralSpec) (*sceneclothedit1.Scene, CoralStats, error) {
	norm, err := coralResolveSpec(spec)
	if err != nil {
		return nil, CoralStats{}, err
	}

	rng := coralNewRNG(norm.seed)
	var cb coralBuilders

	switch norm.assetType {
	case CoralTypeStaghornCoral:
		coralBuildStaghorn(&cb, norm.width, norm.depth, norm.height, rng)
	case CoralTypeBrainCoral:
		coralBuildBrainCoral(&cb, norm.width, norm.depth, norm.height, rng)
	case CoralTypeKelpForest:
		coralBuildKelpForest(&cb, norm.width, norm.depth, norm.height, rng)
	case CoralTypeAnemone:
		coralBuildAnemone(&cb, norm.width, norm.depth, norm.height, rng)
	case CoralTypeSeaArch:
		coralBuildSeaArch(&cb, norm.width, norm.depth, norm.height, rng)
	case CoralTypeSunkenAnchor:
		coralBuildSunkenAnchor(&cb, norm.width, norm.depth, norm.height, rng)
	case CoralTypeAbyssalVent:
		coralBuildAbyssalVent(&cb, norm.width, norm.depth, norm.height, rng)
	case CoralTypeReefDiorama:
		coralBuildReefDiorama(&cb, norm.width, norm.depth, norm.height, rng)
	}

	type coralSlot struct {
		name    string
		builder *coralMeshBuilder
		mat     coralMatDef
	}
	pal := norm.palette
	slots := []coralSlot{
		{name: "coral_pink", builder: &cb.coralPink, mat: pal.coralPink},
		{name: "coral_orange", builder: &cb.coralOrange, mat: pal.coralOrange},
		{name: "coral_purple", builder: &cb.coralPurple, mat: pal.coralPurple},
		{name: "reef_limestone", builder: &cb.reefLimestone, mat: pal.reefLimestone},
		{name: "seabed_sand", builder: &cb.seabedSand, mat: pal.seabedSand},
		{name: "kelp_frond", builder: &cb.kelpFrond, mat: pal.kelpFrond},
		{name: "kelp_bladder", builder: &cb.kelpBladder, mat: pal.kelpBladder},
		{name: "anemone_body", builder: &cb.anemoneBody, mat: pal.anemoneBody},
		{name: "biolum_glow", builder: &cb.biolumGlow, mat: pal.biolumGlow},
		{name: "rusted_iron", builder: &cb.rustedIron, mat: pal.rustedIron},
		{name: "barnacle_crust", builder: &cb.barnacleCrust, mat: pal.barnacleCrust},
		{name: "abyssal_crust", builder: &cb.abyssalCrust, mat: pal.abyssalCrust},
		{name: "vent_glow", builder: &cb.ventGlow, mat: pal.ventGlow},
	}

	// Enforce exact Y=0 ground alignment across all material builders.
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
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, CoralStats{}, fmt.Errorf("scene: coral %s %s tangents: %w", norm.assetType, sl.name, err)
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
			Name:      sl.name,
			BaseColor: sl.mat.Color,
			Roughness: sl.mat.Roughness,
			Metallic:  sl.mat.Metallic,
			Emissive:  sl.mat.Emissive,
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
		return nil, CoralStats{}, fmt.Errorf("scene: coral %q produced no geometry", norm.assetType)
	}

	nodeName := "coral_" + strings.ReplaceAll(norm.assetType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, CoralStats{}, err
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
	stats := CoralStats{
		Type:        norm.assetType,
		Zone:        norm.zone,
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

// BuildCoralSceneDoc constructs and validates a companion NSGo Game v4 .scene.yaml
// showcasing the generated underwater reef asset with blue-teal underwater lighting and hero framing.
func BuildCoralSceneDoc(stats CoralStats, modelPath string) (*sceneformat.SceneDoc, []byte, error) {
	if strings.TrimSpace(modelPath) == "" {
		return nil, nil, fmt.Errorf("scene: coral scene model path cannot be empty")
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

	camDist := radius * 2.55
	camX := cx + camDist*0.62
	camY := max(0.55, cy+radius*0.42)
	camZ := cz + camDist*0.78
	camPitch, camYaw := LookAtEuler(camX, camY, camZ, cx, cy, cz)

	ovX := cx - camDist*0.68
	ovY := cy + radius*1.22
	ovZ := cz + camDist*0.64
	ovPitch, ovYaw := LookAtEuler(ovX, ovY, ovZ, cx, cy, cz)

	fov := float32(44)
	near := float32(0.05)
	far := float32(math.Max(180, camDist*16))

	zenith, horizon, ground := "#085a82", "#1a9ab0", "#0b3d4f"
	ambientColor, sunColor, fillColor, rimColor := "#5cc4d8", "#aef6ff", "#2e9cb8", "#36d8d0"
	glowColor := "#42f5e6"
	sunInt := float32(2.8)
	fillInt := float32(1.05)
	rimInt := float32(0.90)
	ambInt := float32(0.46)
	iblInt := float32(0.65)
	expVal := float32(1.0)

	switch stats.Zone {
	case CoralZoneKelpCold:
		zenith, horizon, ground = "#083c52", "#1a6e7c", "#0a2a36"
		ambientColor, sunColor, fillColor, rimColor = "#4a92a4", "#9adce8", "#266e80", "#42a4b4"
		glowColor = "#58d4ff"
		sunInt = float32(2.2)
		ambInt = float32(0.38)
	case CoralZoneAbyssal:
		zenith, horizon, ground = "#030a18", "#081c30", "#050d18"
		ambientColor, sunColor, fillColor, rimColor = "#1a3c58", "#4492b8", "#164864", "#28b8b0"
		glowColor = "#ff7834"
		sunInt = float32(1.1)
		fillInt = float32(0.55)
		ambInt = float32(0.22)
		iblInt = float32(0.35)
	case CoralZoneBleached:
		zenith, horizon, ground = "#146e92", "#58b4c8", "#42707a"
		ambientColor, sunColor, fillColor, rimColor = "#88c8d4", "#daf8ff", "#5aa8bc", "#74c2cc"
		glowColor = "#a8e8e2"
		sunInt = float32(3.0)
		ambInt = float32(0.52)
	}

	ptInt := float32(math.Max(0.25, stats.Glow*2.0))
	ptRange := float32(math.Max(4.0, radius*5.5))

	sunPos := [3]float64{cx + radius*2.4, cy + radius*4.2, cz + radius*1.8}
	sunPitch, sunYaw := LookAtEuler(sunPos[0], sunPos[1], sunPos[2], cx, cy, cz)

	fillPos := [3]float64{cx - radius*2.6, cy + radius*2.2, cz + radius*2.2}
	fillPitch, fillYaw := LookAtEuler(fillPos[0], fillPos[1], fillPos[2], cx, cy, cz)

	rimPos := [3]float64{cx - radius*1.8, cy + radius*1.4, cz - radius*3.0}
	rimPitch, rimYaw := LookAtEuler(rimPos[0], rimPos[1], rimPos[2], cx, cy, cz)

	assetID := "coral_" + strings.ReplaceAll(stats.Type, "-", "_")
	title := "Coral " + strings.ToUpper(stats.Type[:1]) + stats.Type[1:]

	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:    sceneformat.SkyGradient,
				Zenith:  zenith,
				Horizon: horizon,
				Ground:  ground,
			},
			AmbientColor:     ambientColor,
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
						Name: "Underwater Hero Camera",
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
						Name: "Underwater Overview Camera",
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
						ID:   "caustic_sun",
						Name: "Surface Caustic Sun",
						X:    RoundF32Signed(sunPos[0]),
						Y:    RoundF32Signed(sunPos[1]),
						PosZ: RoundF32Signed(sunPos[2]),
						RotX: RoundF32Signed(sunPitch),
						RotY: RoundF32Signed(sunYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     sunColor,
							Intensity: &sunInt,
							Shadows:   true,
							Shadow: sceneformat.ShadowSettings{
								MaxDistance: float32(math.Ceil(radius * 12)),
								Softness:    1.4,
							},
						},
					},
					{
						ID:   "ocean_fill",
						Name: "Deep Teal Ocean Fill",
						X:    RoundF32Signed(fillPos[0]),
						Y:    RoundF32Signed(fillPos[1]),
						PosZ: RoundF32Signed(fillPos[2]),
						RotX: RoundF32Signed(fillPitch),
						RotY: RoundF32Signed(fillYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     fillColor,
							Intensity: &fillInt,
						},
					},
					{
						ID:   "reef_rim",
						Name: "Underwater Rim Scatter",
						X:    RoundF32Signed(rimPos[0]),
						Y:    RoundF32Signed(rimPos[1]),
						PosZ: RoundF32Signed(rimPos[2]),
						RotX: RoundF32Signed(rimPitch),
						RotY: RoundF32Signed(rimYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     rimColor,
							Intensity: &rimInt,
						},
					},
					{
						ID:   "biolum_point",
						Name: "Bioluminescent Reef Glow",
						X:    RoundF32Signed(cx + radius*0.18),
						Y:    RoundF32Signed(cy + dy*0.15),
						PosZ: RoundF32Signed(cz + radius*0.42),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightPoint,
							Color:     glowColor,
							Intensity: &ptInt,
							Range:     ptRange,
						},
					},
					{
						ID:     assetID,
						Name:   title,
						Groups: []string{"coral", stats.Type, stats.Zone},
						Model:  modelPath,
					},
				},
			},
		},
	}

	if err := sceneformat.Validate(doc); err != nil {
		return nil, nil, fmt.Errorf("scene: validate coral scene: %w", err)
	}
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, nil, fmt.Errorf("scene: encode coral scene: %w", err)
	}
	return doc, encoded, nil
}

// ============================================================================
// Shared procedural underwater helpers
// ============================================================================

// coralAddBranch recursively generates antler-like branching staghorn coral limbs.
func coralAddBranch(mb *coralMeshBuilder, origin, dir [3]float64, length, radius float64, depth int, rng *coralRNG) {
	if depth <= 0 || length < 0.05 || radius < 0.008 {
		return
	}
	d := coralNormalize3(dir)
	u, v := coralOrthoBasis(d)
	curveU := rng.RangeF(-0.18, 0.18) * length
	curveV := rng.RangeF(-0.18, 0.18) * length

	segs := 5
	pts := make([][3]float64, segs+1)
	radii := make([]float64, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		arch := math.Sin(t * math.Pi * 0.5)
		p := coralAdd3(origin, coralScale3(d, length*t))
		p = coralAdd3(p, coralScale3(u, curveU*t*t))
		p = coralAdd3(p, coralScale3(v, curveV*t*t))
		p[1] += arch * length * 0.08
		pts[i] = p
		radii[i] = radius * (1.0 - 0.52*t)
	}
	mb.AddTube(pts, radii, 7, false, true)

	// Rounded coral polyp tip.
	tip := pts[segs]
	tipR := radii[segs] * 1.05
	mb.AddEllipsoid(tip[0], tip[1], tip[2], tipR, tipR, tipR, 4, 6)

	if depth == 1 {
		return
	}

	// Fork into 2-3 upward-splaying sub-branches.
	forks := 2
	if depth >= 3 && rng.NextF() > 0.35 {
		forks = 3
	}
	baseAng := rng.RangeF(0, 2*math.Pi)
	for k := range forks {
		startIdx := max(2, segs-1)
		if k == 2 {
			startIdx = max(2, segs-2)
		}
		ang := baseAng + float64(k)*(2*math.Pi/float64(forks)) + rng.RangeF(-0.28, 0.28)
		splay := rng.RangeF(0.36, 0.62)
		radial := coralAdd3(coralScale3(u, math.Cos(ang)), coralScale3(v, math.Sin(ang)))
		childDir := coralNormalize3(coralAdd3(coralAdd3(d, coralScale3(radial, splay)), [3]float64{0, 0.28, 0}))
		childLen := length * rng.RangeF(0.56, 0.74)
		childR := radii[startIdx] * rng.RangeF(0.76, 0.92)
		coralAddBranch(mb, pts[startIdx], childDir, childLen, childR, depth-1, rng)
	}
}

// coralAddTubeSponge appends a tapered hollow-look tubular reef sponge cluster.
func coralAddTubeSponge(mb *coralMeshBuilder, x, y, z, h, r float64, count int, rng *coralRNG) {
	for i := range count {
		ang := float64(i)/float64(max(1, count))*2*math.Pi + rng.RangeF(-0.3, 0.3)
		dist := r * rng.RangeF(0.3, 1.35)
		if i == 0 {
			dist = 0
		}
		ox := x + math.Cos(ang)*dist
		oz := z + math.Sin(ang)*dist
		th := h * rng.RangeF(0.55, 1.05)
		if i == 0 {
			th = h
		}
		tr := r * rng.RangeF(0.68, 1.0)
		leanX := math.Cos(ang) * th * rng.RangeF(0.06, 0.18)
		leanZ := math.Sin(ang) * th * rng.RangeF(0.06, 0.18)

		pts := make([][3]float64, 5)
		radii := make([]float64, 5)
		for s := range 5 {
			t := float64(s) / 4.0
			pts[s] = [3]float64{
				ox + leanX*t*t,
				y + th*t,
				oz + leanZ*t*t,
			}
			// Swell slightly in mid-body and flare at the osculum rim.
			radii[s] = tr * (0.65 + 0.35*math.Sin(t*math.Pi*0.75) + 0.15*t)
		}
		mb.AddTube(pts, radii, 8, false, false)
		// Flared osculum lip ring at top of sponge tube.
		top := pts[4]
		mb.AddTorus(top, [3]float64{leanX * 0.25, 1, leanZ * 0.25}, radii[4]*0.86, radii[4]*0.22, 10, 6)
	}
}

// coralAddBarnacleCluster appends small conical calcareous barnacles on a surface point.
func coralAddBarnacleCluster(mb *coralMeshBuilder, x, y, z, scale float64, count int, rng *coralRNG) {
	for range count {
		bx := x + rng.RangeF(-scale, scale)
		bz := z + rng.RangeF(-scale, scale)
		br := scale * rng.RangeF(0.18, 0.36)
		bh := br * rng.RangeF(0.85, 1.45)
		mb.AddCylinderY(bx, bz, y-bh*0.15, y+bh, br, br*0.42, 6, false, true)
	}
}

// coralAddStarfish appends a 5-armed sculpted sea star resting at (x, y, z) facing normal up.
func coralAddStarfish(mb *coralMeshBuilder, center, up [3]float64, radius, rot float64) {
	u, v := coralOrthoBasis(up)
	n := coralNormalize3(up)
	mb.AddEllipsoid(center[0], center[1], center[2], radius*0.26, radius*0.14, radius*0.26, 4, 8)
	for i := range 5 {
		ang := rot + float64(i)*2*math.Pi/5.0
		armDir := coralAdd3(coralScale3(u, math.Cos(ang)), coralScale3(v, math.Sin(ang)))
		pts := [][3]float64{
			center,
			coralAdd3(coralAdd3(center, coralScale3(armDir, radius*0.45)), coralScale3(n, radius*0.03)),
			coralAdd3(center, coralScale3(armDir, radius)),
		}
		radii := []float64{radius * 0.18, radius * 0.12, radius * 0.03}
		mb.AddTube(pts, radii, 6, false, true)
	}
}

// coralAddRippledSandPad appends a gently rippled seabed sand mound grounded at Y=0.
func coralAddRippledSandPad(mb *coralMeshBuilder, w, d, baseH float64, nx, nz int) {
	if nx < 6 {
		nx = 6
	}
	if nz < 6 {
		nz = 6
	}
	hw, hd := w*0.5, d*0.5
	topY := func(ix, iz int) float64 {
		u := float64(ix)/float64(nx)*2 - 1
		v := float64(iz)/float64(nz)*2 - 1
		r2 := u*u + v*v
		edge := max(0.0, 1.0-r2*0.65)
		ripple := 0.035 * math.Sin(u*math.Pi*4.0+v*1.4) * edge
		return max(0.04, baseH*(0.45+0.55*edge)+ripple)
	}

	grid := make([][3]float64, (nx+1)*(nz+1))
	for ix := 0; ix <= nx; ix++ {
		x := -hw + w*float64(ix)/float64(nx)
		for iz := 0; iz <= nz; iz++ {
			z := -hd + d*float64(iz)/float64(nz)
			grid[ix*(nz+1)+iz] = [3]float64{x, topY(ix, iz), z}
		}
	}

	// Top surface.
	for ix := 0; ix < nx; ix++ {
		for iz := 0; iz < nz; iz++ {
			p00 := grid[ix*(nz+1)+iz]
			p10 := grid[(ix+1)*(nz+1)+iz]
			p11 := grid[(ix+1)*(nz+1)+iz+1]
			p01 := grid[ix*(nz+1)+iz+1]
			n := coralNormalize3(coralCross3(coralSub3(p01, p00), coralSub3(p10, p00)))
			if n[1] < 0 {
				n = [3]float64{-n[0], -n[1], -n[2]}
			}
			mb.AddQuad(p00, p01, p11, p10, n)
		}
	}

	// Skirt walls down to Y=0 and flat bottom cap.
	for ix := 0; ix < nx; ix++ {
		a := grid[ix*(nz+1)]
		bb := grid[(ix+1)*(nz+1)]
		mb.AddQuad([3]float64{bb[0], 0, bb[2]}, [3]float64{a[0], 0, a[2]}, a, bb, [3]float64{0, 0, -1})

		c := grid[ix*(nz+1)+nz]
		dd := grid[(ix+1)*(nz+1)+nz]
		mb.AddQuad([3]float64{c[0], 0, c[2]}, [3]float64{dd[0], 0, dd[2]}, dd, c, [3]float64{0, 0, 1})
	}
	for iz := 0; iz < nz; iz++ {
		a := grid[iz]
		bb := grid[iz+1]
		mb.AddQuad([3]float64{a[0], 0, a[2]}, [3]float64{bb[0], 0, bb[2]}, bb, a, [3]float64{-1, 0, 0})

		c := grid[nx*(nz+1)+iz]
		dd := grid[nx*(nz+1)+iz+1]
		mb.AddQuad([3]float64{dd[0], 0, dd[2]}, [3]float64{c[0], 0, c[2]}, c, dd, [3]float64{1, 0, 0})
	}
	mb.AddQuad(
		[3]float64{-hw, 0, -hd}, [3]float64{hw, 0, -hd},
		[3]float64{hw, 0, hd}, [3]float64{-hw, 0, hd},
		[3]float64{0, -1, 0},
	)
}

// ============================================================================
// Preset 1: staghorn-coral
// ============================================================================

func coralBuildStaghorn(cb *coralBuilders, w, d, h float64, rng *coralRNG) {
	rx, rz := w*0.5, d*0.5
	rockH := min(0.55, h*0.24)

	// Encrusted limestone reef rock base.
	cb.reefLimestone.addRock(0, rockH*0.55, 0, rx*0.72, rockH*0.70, rz*0.72, rng)
	cb.reefLimestone.addRock(-rx*0.36, rockH*0.36, rz*0.22, rx*0.38, rockH*0.48, rz*0.36, rng)
	cb.reefLimestone.addRock(rx*0.34, rockH*0.34, -rz*0.24, rx*0.36, rockH*0.44, rz*0.34, rng)
	coralAddBarnacleCluster(&cb.barnacleCrust, -rx*0.28, rockH*0.45, rz*0.32, rx*0.18, 6, rng)
	coralAddBarnacleCluster(&cb.barnacleCrust, rx*0.26, rockH*0.42, rz*0.24, rx*0.16, 5, rng)

	// Primary branching staghorn coral colony radiating from the limestone crown.
	primaryStems := 5
	stemLen := (h - rockH*0.85) * 0.46
	stemR := min(rx, rz) * 0.085
	for i := range primaryStems {
		ang := float64(i)/float64(primaryStems)*2*math.Pi + rng.RangeF(-0.22, 0.22)
		ox := math.Cos(ang) * rx * rng.RangeF(0.08, 0.28)
		oz := math.Sin(ang) * rz * rng.RangeF(0.08, 0.28)
		dir := coralNormalize3([3]float64{math.Cos(ang) * 0.42, 0.92, math.Sin(ang) * 0.42})
		coralAddBranch(&cb.coralPink, [3]float64{ox, rockH * 0.72, oz}, dir, stemLen*rng.RangeF(0.88, 1.12), stemR, 3, rng)
	}

	// Central upright hero antler stem.
	coralAddBranch(&cb.coralPink, [3]float64{0, rockH * 0.78, 0}, [3]float64{0.05, 1, -0.04}, stemLen*1.12, stemR*1.12, 3, rng)

	// Secondary accent coral sprouts in orange and purple around the reef skirts.
	coralAddBranch(&cb.coralOrange, [3]float64{-rx * 0.34, rockH * 0.48, rz * 0.24}, [3]float64{-0.35, 0.90, 0.25}, stemLen*0.58, stemR*0.72, 2, rng)
	coralAddBranch(&cb.coralPurple, [3]float64{rx * 0.32, rockH * 0.46, -rz * 0.20}, [3]float64{0.32, 0.90, -0.24}, stemLen*0.54, stemR*0.68, 2, rng)
}

// ============================================================================
// Preset 2: brain-coral
// ============================================================================

func coralBuildBrainCoral(cb *coralBuilders, w, d, h float64, rng *coralRNG) {
	rx, rz := w*0.5, d*0.5
	baseH := min(0.24, h*0.14)

	// Seabed sand & limestone footing.
	coralAddRippledSandPad(&cb.seabedSand, w*0.96, d*0.96, baseH, 8, 8)
	cb.reefLimestone.addRock(0, baseH+0.12, 0, rx*0.64, 0.22, rz*0.60, rng)

	// Sculpted dome-shaped ribbed brain coral boulder.
	domeRx := rx * 0.56
	domeRz := rz * 0.54
	domeRy := max(0.55, (h-baseH)*0.78)
	coralAddBrainDome(&cb.coralOrange, -rx*0.06, baseH+0.12, -rz*0.04, domeRx, domeRy, domeRz, rng)

	// Secondary smaller pink brain coral dome nestled beside the main boulder.
	coralAddBrainDome(&cb.coralPink, rx*0.42, baseH+0.08, rz*0.26, domeRx*0.46, domeRy*0.48, domeRz*0.46, rng)

	// Tubular sponge clusters flanking the brain coral.
	coralAddTubeSponge(&cb.coralPurple, -rx*0.50, baseH+0.06, -rz*0.22, max(0.55, h*0.52), min(0.11, rx*0.09), 5, rng)
	coralAddTubeSponge(&cb.coralPurple, rx*0.36, baseH+0.06, -rz*0.38, max(0.42, h*0.38), min(0.09, rx*0.075), 4, rng)

	// Scattered reef pebbles around the perimeter.
	for i := range 8 {
		ang := float64(i)/8.0*2*math.Pi + rng.RangeF(-0.25, 0.25)
		px := math.Cos(ang) * rx * rng.RangeF(0.58, 0.84)
		pz := math.Sin(ang) * rz * rng.RangeF(0.58, 0.84)
		pr := min(rx, rz) * rng.RangeF(0.08, 0.16)
		cb.reefLimestone.addRock(px, baseH+pr*0.35, pz, pr*1.2, pr*0.65, pr, rng)
	}
}

func coralAddBrainDome(mb *coralMeshBuilder, cx, baseY, cz, rx, ry, rz float64, rng *coralRNG) {
	rings, segs := 14, 24
	phase := rng.RangeF(0, 6.28)
	pts := make([][3]float64, (rings+1)*(segs+1))

	for i := 0; i <= rings; i++ {
		v := float64(i) / float64(rings)
		phi := v * math.Pi * 0.54 // Dome hemisphere slightly tucked at the base.
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= segs; j++ {
			u := float64(j) / float64(segs)
			theta := u * 2 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			// Meandering brain-coral ridge folds.
			meander := math.Sin(theta*7.0+2.2*math.Sin(phi*5.0+phase)) * math.Cos(phi*6.0+1.5*math.Cos(theta*4.0))
			ridge := 1.0 + 0.065*meander*math.Sin(phi*math.Pi)
			pts[i*(segs+1)+j] = [3]float64{
				cx + rx*sp*ct*ridge,
				baseY + ry*cp*ridge,
				cz + rz*sp*st*ridge,
			}
		}
	}

	center := [3]float64{cx, baseY + ry*0.2, cz}
	for i := 0; i < rings; i++ {
		for j := 0; j < segs; j++ {
			a := pts[i*(segs+1)+j]
			bb := pts[i*(segs+1)+j+1]
			c := pts[(i+1)*(segs+1)+j+1]
			d := pts[(i+1)*(segs+1)+j]
			n := coralNormalize3(coralCross3(coralSub3(bb, a), coralSub3(c, a)))
			if coralDot3(n, coralSub3(a, center)) < 0 {
				n = [3]float64{-n[0], -n[1], -n[2]}
				mb.AddQuad(a, d, c, bb, n)
			} else {
				mb.AddQuad(a, bb, c, d, n)
			}
		}
	}
}

// ============================================================================
// Preset 3: kelp-forest
// ============================================================================

func coralBuildKelpForest(cb *coralBuilders, w, d, h float64, rng *coralRNG) {
	rx, rz := w*0.5, d*0.5
	rockH := min(0.55, h*0.12)

	// Rocky seafloor holdfast boulders.
	cb.reefLimestone.addRock(0, rockH*0.5, 0, rx*0.72, rockH*0.65, rz*0.68, rng)
	cb.reefLimestone.addRock(-rx*0.42, rockH*0.35, rz*0.26, rx*0.36, rockH*0.46, rz*0.34, rng)
	cb.reefLimestone.addRock(rx*0.38, rockH*0.38, -rz*0.24, rx*0.38, rockH*0.48, rz*0.36, rng)

	stipeCount := 7
	currentAngle := rng.RangeF(-0.35, 0.35)
	swayDirX, swayDirZ := math.Cos(currentAngle), math.Sin(currentAngle)

	for i := range stipeCount {
		ang := float64(i)/float64(stipeCount)*2*math.Pi + rng.RangeF(-0.25, 0.25)
		dist := min(rx, rz) * rng.RangeF(0.10, 0.56)
		if i == 0 {
			dist = 0
		}
		ox := math.Cos(ang) * dist
		oz := math.Sin(ang) * dist
		baseY := rockH * 0.65
		stipeH := h * rng.RangeF(0.68, 1.0)
		if i == 0 {
			stipeH = h * 0.98
		}
		phase := rng.RangeF(0, 6.28)
		swayAmp := min(rx, rz) * rng.RangeF(0.18, 0.34)

		// Root-like holdfast tendrils gripping the rock.
		for k := range 4 {
			ha := float64(k)*math.Pi*0.5 + phase
			hPts := [][3]float64{
				{ox, baseY + 0.14, oz},
				{ox + math.Cos(ha)*0.16, baseY + 0.04, oz + math.Sin(ha)*0.16},
				{ox + math.Cos(ha)*0.30, rockH * 0.18, oz + math.Sin(ha)*0.30},
			}
			cb.kelpFrond.AddTube(hPts, []float64{0.035, 0.025, 0.012}, 5, false, true)
		}

		// Swaying central kelp stipe.
		steps := 12
		pts := make([][3]float64, steps+1)
		radii := make([]float64, steps+1)
		for s := 0; s <= steps; s++ {
			t := float64(s) / float64(steps)
			wave := math.Sin(t*math.Pi*2.0+phase)*swayAmp*t + swayAmp*0.55*t*t
			pts[s] = [3]float64{
				ox + swayDirX*wave + math.Cos(ang)*0.08*t,
				baseY + (stipeH-baseY)*t,
				oz + swayDirZ*wave + math.Sin(ang)*0.08*t,
			}
			radii[s] = 0.036 * (1.0 - 0.55*t)
		}
		cb.kelpFrond.AddTube(pts, radii, 6, false, true)

		// Alternating gas-bladder bulbs and ribbon fronds streaming from the stipe.
		for s := 2; s <= steps; s++ {
			t := float64(s) / float64(steps)
			anchor := pts[s]
			leafAng := float64(s)*2.1 + phase
			leafDirX := swayDirX*0.65 + math.Cos(leafAng)*0.55
			leafDirZ := swayDirZ*0.65 + math.Sin(leafAng)*0.55
			ld := coralNormalize3([3]float64{leafDirX, 0.25 - 0.18*t, leafDirZ})

			// Gas-bladder pneumatocyst bulb at the frond base.
			bulbPos := coralAdd3(anchor, coralScale3(ld, 0.06))
			bulbR := 0.042 * (0.75 + 0.35*(1.0-t))
			cb.kelpBladder.AddEllipsoid(bulbPos[0], bulbPos[1], bulbPos[2], bulbR*1.25, bulbR*0.85, bulbR*0.85, 4, 6)

			// Undulating ribbon leaf frond.
			leafLen := min(rx, rz) * rng.RangeF(0.42, 0.72) * (0.65 + 0.45*math.Sin(t*math.Pi))
			leafPts := make([][3]float64, 6)
			leafWidths := make([]float64, 6)
			for ls := range 6 {
				lt := float64(ls) / 5.0
				p := coralAdd3(bulbPos, coralScale3(ld, leafLen*lt))
				p[1] += math.Sin(lt*math.Pi)*0.08 - lt*lt*0.12
				leafPts[ls] = p
				leafWidths[ls] = leafLen * 0.24 * math.Sin(lt*math.Pi*0.88+0.12)
			}
			side := coralNormalize3(coralCross3(ld, [3]float64{0, 1, 0}))
			cb.kelpFrond.addRibbon(leafPts, leafWidths, side, 0.03)
		}
	}
}

// ============================================================================
// Preset 4: anemone
// ============================================================================

func coralBuildAnemone(cb *coralBuilders, w, d, h float64, rng *coralRNG) {
	rx, rz := w*0.5, d*0.5
	rockH := min(0.45, h*0.28)

	// Reef rock base with barnacles.
	cb.reefLimestone.addRock(0, rockH*0.52, 0, rx*0.80, rockH*0.65, rz*0.78, rng)
	cb.reefLimestone.addRock(rx*0.38, rockH*0.34, rz*0.28, rx*0.36, rockH*0.42, rz*0.34, rng)
	coralAddBarnacleCluster(&cb.barnacleCrust, -rx*0.36, rockH*0.40, rz*0.34, rx*0.16, 6, rng)

	// Central hero fleshy sea anemone.
	coralAddSingleAnemone(cb, 0, rockH*0.68, 0, min(rx, rz)*0.44, max(0.65, h-rockH*0.72), 18, rng)

	// Companion smaller anemones nestled on the reef rock.
	coralAddSingleAnemone(cb, -rx*0.38, rockH*0.48, rz*0.24, min(rx, rz)*0.26, max(0.42, (h-rockH)*0.56), 12, rng)
	coralAddSingleAnemone(cb, rx*0.36, rockH*0.46, -rz*0.22, min(rx, rz)*0.24, max(0.38, (h-rockH)*0.50), 10, rng)
}

func coralAddSingleAnemone(cb *coralBuilders, cx, baseY, cz, rad, h float64, tentacles int, rng *coralRNG) {
	stalkH := h * 0.44
	// Fleshy fluted column stalk & oral disc.
	cb.anemoneBody.AddCylinderY(cx, cz, baseY, baseY+stalkH*0.55, rad*0.58, rad*0.44, 12, false, false)
	cb.anemoneBody.AddCylinderY(cx, cz, baseY+stalkH*0.55, baseY+stalkH, rad*0.44, rad*0.76, 12, false, true)
	cb.anemoneBody.AddEllipsoid(cx, baseY+stalkH, cz, rad*0.76, stalkH*0.22, rad*0.76, 5, 12)

	// Radial multi-ring crown of glowing bioluminescent tentacles.
	rings := 2
	for rIdx := range rings {
		ringFrac := 0.45 + 0.45*float64(rIdx)
		nT := tentacles
		if rIdx == 0 {
			nT = max(6, tentacles/2)
		}
		for i := range nT {
			ang := float64(i)/float64(nT)*2*math.Pi + float64(rIdx)*0.32 + rng.RangeF(-0.12, 0.12)
			ca, sa := math.Cos(ang), math.Sin(ang)
			tLen := h * (0.62 - 0.10*float64(rIdx)) * rng.RangeF(0.84, 1.16)
			start := [3]float64{cx + ca*rad*0.62*ringFrac, baseY + stalkH*0.96, cz + sa*rad*0.62*ringFrac}
			splay := 0.28 + 0.34*float64(rIdx)

			// Lower fleshy tentacle stalk.
			pts := make([][3]float64, 5)
			radii := make([]float64, 5)
			for s := range 5 {
				t := float64(s) / 4.0
				out := splay * tLen * (t + 0.35*t*t)
				sway := 0.06 * tLen * math.Sin(t*math.Pi+ang)
				pts[s] = [3]float64{
					start[0] + ca*out - sa*sway,
					start[1] + tLen*t*(1.0-0.18*t*float64(rIdx)),
					start[2] + sa*out + ca*sway,
				}
				radii[s] = rad * 0.085 * (1.0 - 0.45*t)
			}
			cb.anemoneBody.AddTube(pts[:4], radii[:4], 6, false, false)
			// Glowing bioluminescent upper tentacle segment & bulbous tip.
			cb.biolumGlow.AddTube(pts[3:], radii[3:], 6, false, true)
			tip := pts[4]
			tipR := radii[4] * 1.65
			cb.biolumGlow.AddEllipsoid(tip[0], tip[1], tip[2], tipR, tipR*1.15, tipR, 4, 6)
		}
	}
}

// ============================================================================
// Preset 5: sea-arch
// ============================================================================

func coralBuildSeaArch(cb *coralBuilders, w, d, h float64, rng *coralRNG) {
	hw, hd := w*0.5, d*0.5
	span := hw * 0.74
	archH := h * 0.88

	// Sandy seabed footings under each arch pier.
	cb.seabedSand.AddEllipsoid(-span, 0.12, 0, hw*0.36, 0.18, hd*0.62, 4, 10)
	cb.seabedSand.AddEllipsoid(span, 0.12, 0, hw*0.36, 0.18, hd*0.62, 4, 10)

	// Eroded limestone arch spine swept as a thick irregular organic tube.
	archSteps := 18
	pts := make([][3]float64, archSteps+1)
	radii := make([]float64, archSteps+1)
	baseR := min(hw*0.30, hd*0.44)
	for i := 0; i <= archSteps; i++ {
		t := float64(i) / float64(archSteps)
		ang := math.Pi * (1.0 - t)
		x := math.Cos(ang) * span
		y := math.Sin(ang) * archH
		zOff := math.Sin(t*math.Pi*2.0) * hd * 0.12
		pts[i] = [3]float64{x, y, zOff}
		// Thicker piers at base, naturally eroded thinner keystone bridge.
		erosion := 1.0 - 0.36*math.Sin(t*math.Pi) + 0.08*math.Sin(t*math.Pi*7.0)
		radii[i] = baseR * erosion
	}
	cb.reefLimestone.AddTube(pts, radii, 10, true, true)

	// Stratified limestone boulders buttressing both piers and crowning the arch.
	cb.reefLimestone.addRock(-span, baseR*0.52, 0, baseR*1.35, baseR*0.75, baseR*1.25, rng)
	cb.reefLimestone.addRock(span, baseR*0.52, 0, baseR*1.35, baseR*0.75, baseR*1.25, rng)
	cb.reefLimestone.addRock(0, archH+baseR*0.18, 0, baseR*1.15, baseR*0.55, baseR*0.95, rng)

	// Clinging tube sponge clusters on the arch legs.
	coralAddTubeSponge(&cb.coralPurple, -span+baseR*0.72, baseR*0.75, hd*0.18, h*0.18, baseR*0.14, 4, rng)
	coralAddTubeSponge(&cb.coralPurple, span-baseR*0.72, baseR*0.85, -hd*0.16, h*0.16, baseR*0.13, 4, rng)

	// Staghorn coral sprouts cresting the arch shoulders.
	coralAddBranch(&cb.coralPink, [3]float64{-span * 0.45, archH * 0.86, 0.08}, [3]float64{-0.25, 0.95, 0.18}, h*0.18, baseR*0.11, 2, rng)
	coralAddBranch(&cb.coralPink, [3]float64{span * 0.42, archH * 0.88, -0.06}, [3]float64{0.28, 0.94, -0.15}, h*0.16, baseR*0.10, 2, rng)

	// Barnacle encrustation & 5-armed starfish accents.
	coralAddBarnacleCluster(&cb.barnacleCrust, -span*0.86, baseR*0.92, baseR*0.45, baseR*0.26, 6, rng)
	coralAddBarnacleCluster(&cb.barnacleCrust, span*0.86, baseR*0.84, baseR*0.42, baseR*0.24, 6, rng)
	coralAddStarfish(&cb.coralOrange, [3]float64{-span * 0.68, baseR * 1.15, baseR * 0.68}, [3]float64{0.2, 0.5, 0.84}, baseR*0.38, 0.35)
	coralAddStarfish(&cb.coralOrange, [3]float64{span * 0.56, baseR * 1.25, baseR * 0.62}, [3]float64{-0.15, 0.55, 0.82}, baseR*0.34, 1.1)
}

// ============================================================================
// Preset 6: sunken-anchor
// ============================================================================

func coralBuildSunkenAnchor(cb *coralBuilders, w, d, h float64, rng *coralRNG) {
	rx, rz := w*0.5, d*0.5
	sandH := min(0.26, h*0.12)

	// Rippled sandy seabed mound with limestone rocks.
	coralAddRippledSandPad(&cb.seabedSand, w*0.96, d*0.92, sandH, 8, 8)
	cb.reefLimestone.addRock(-rx*0.44, sandH+0.12, -rz*0.28, rx*0.26, 0.24, rz*0.24, rng)
	cb.reefLimestone.addRock(rx*0.46, sandH+0.08, rz*0.26, rx*0.22, 0.18, rz*0.20, rng)

	// Tilted ship's anchor resting half-buried in the sand.
	shankLen := max(1.4, h*0.88)
	shankR := min(rx, rz) * 0.068
	tilt := 0.38 // Leaning ~22 degrees so one fluke buries into the sand.
	ct, st := math.Cos(tilt), math.Sin(tilt)
	anchorPt := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			lx*ct - ly*st - rx*0.08,
			sandH + 0.14 + lx*st + ly*ct,
			lz,
		}
	}

	// Central tapered iron shank.
	shankPts := [][3]float64{
		anchorPt(0, 0, 0),
		anchorPt(0, shankLen*0.5, 0),
		anchorPt(0, shankLen, 0),
	}
	cb.rustedIron.AddTube(shankPts, []float64{shankR * 1.25, shankR, shankR * 0.78}, 8, true, true)

	// Crossbar stock near top of shank with bulbous end caps.
	stockHalf := shankLen * 0.34
	stockY := shankLen * 0.80
	cb.rustedIron.AddTube(
		[][3]float64{anchorPt(0, stockY, -stockHalf), anchorPt(0, stockY, stockHalf)},
		[]float64{shankR * 0.62, shankR * 0.62}, 7, true, true,
	)
	for _, sgn := range []float64{-1, 1} {
		ep := anchorPt(0, stockY, sgn*stockHalf)
		cb.rustedIron.AddEllipsoid(ep[0], ep[1], ep[2], shankR*0.95, shankR*0.95, shankR*0.95, 4, 6)
	}

	// Top shackle ring.
	ringPos := anchorPt(0, shankLen+shankR*1.9, 0)
	cb.rustedIron.AddTorus(ringPos, [3]float64{0, 0, 1}, shankR*2.0, shankR*0.48, 14, 6)

	// Twin curved arms and pointed triangular flukes.
	armSpan := shankLen * 0.48
	for _, sgn := range []float64{-1, 1} {
		armPts := make([][3]float64, 6)
		armRadii := make([]float64, 6)
		for s := range 6 {
			t := float64(s) / 5.0
			lx := sgn * armSpan * math.Sin(t*math.Pi*0.52)
			ly := shankLen * 0.34 * (1.0 - math.Cos(t*math.Pi*0.58))
			armPts[s] = anchorPt(lx, ly, 0)
			armRadii[s] = shankR * (1.15 - 0.50*t)
		}
		cb.rustedIron.AddTube(armPts, armRadii, 7, true, true)

		// Spade-shaped anchor fluke blade at the arm tip.
		tip := armPts[5]
		prev := armPts[4]
		dir := coralNormalize3(coralSub3(tip, prev))
		flukeTip := coralAdd3(tip, coralScale3(dir, shankR*3.4))
		side := [3]float64{0, 0, 1}
		flukeL := coralAdd3(tip, coralScale3(side, -shankR*2.0))
		flukeR := coralAdd3(tip, coralScale3(side, shankR*2.0))
		cb.rustedIron.AddDoubleQuad(flukeL, flukeR, flukeTip, flukeTip)
	}

	// Heavy interlocking iron chain links trailing across the sandy seabed.
	linkR := shankR * 1.35
	linkTube := shankR * 0.36
	for i := range 9 {
		t := float64(i) / 8.0
		lx := ringPos[0] + rx*0.68*t + math.Sin(t*math.Pi)*0.16
		ly := max(sandH+linkTube*1.2, ringPos[1]*(1.0-t)*(1.0-t)+sandH*t)
		lz := ringPos[2] + rz*0.62*t
		axis := [3]float64{0, 1, 0}
		if i%2 == 1 {
			axis = [3]float64{0.6, 0.2, 0.78}
		}
		cb.rustedIron.AddTorus([3]float64{lx, ly, lz}, axis, linkR, linkTube, 10, 6)
	}

	// Barnacle encrustation & coral sprouts growing from the weathered anchor.
	midShank := anchorPt(0, shankLen*0.42, 0)
	coralAddBarnacleCluster(&cb.barnacleCrust, midShank[0], midShank[1], midShank[2], shankR*1.8, 7, rng)
	coralAddBranch(&cb.coralPink, anchorPt(armSpan*0.55, shankLen*0.22, 0), [3]float64{0.25, 0.94, 0.22}, shankLen*0.26, shankR*0.48, 2, rng)
	coralAddBranch(&cb.coralPurple, anchorPt(-armSpan*0.32, shankLen*0.16, 0.08), [3]float64{-0.22, 0.92, 0.30}, shankLen*0.20, shankR*0.42, 2, rng)
}

// ============================================================================
// Preset 7: abyssal-vent
// ============================================================================

func coralBuildAbyssalVent(cb *coralBuilders, w, d, h float64, rng *coralRNG) {
	rx, rz := w*0.5, d*0.5

	// Fractured dark hydrothermal sulfide base mound.
	cb.abyssalCrust.addRock(0, h*0.10, 0, rx*0.86, h*0.14, rz*0.84, rng)
	cb.abyssalCrust.addRock(-rx*0.40, h*0.07, rz*0.28, rx*0.40, h*0.10, rz*0.36, rng)
	cb.abyssalCrust.addRock(rx*0.42, h*0.07, -rz*0.24, rx*0.38, h*0.10, rz*0.36, rng)

	// Main black-smoker chimney spire with stepped mineral crust tiers.
	coralAddChimneySpire(cb, 0, h*0.08, 0, min(rx, rz)*0.42, h*0.92, 6, rng)

	// Two shorter satellite chimneys.
	coralAddChimneySpire(cb, -rx*0.44, h*0.06, rz*0.22, min(rx, rz)*0.24, h*0.54, 4, rng)
	coralAddChimneySpire(cb, rx*0.40, h*0.06, -rz*0.26, min(rx, rz)*0.22, h*0.46, 4, rng)

	// Bioluminescent hydrothermal tube-worm clusters hugging the warm lower flanges.
	for i := range 10 {
		ang := float64(i)/10.0*2*math.Pi + rng.RangeF(-0.2, 0.2)
		dist := min(rx, rz) * rng.RangeF(0.36, 0.62)
		wx, wz := math.Cos(ang)*dist, math.Sin(ang)*dist
		wy := h * 0.14
		wh := h * rng.RangeF(0.08, 0.15)
		cb.barnacleCrust.AddCylinderY(wx, wz, wy, wy+wh, 0.032, 0.024, 6, false, false)
		cb.biolumGlow.AddEllipsoid(wx, wy+wh+0.02, wz, 0.042, 0.055, 0.042, 4, 6)
	}
}

func coralAddChimneySpire(cb *coralBuilders, cx, baseY, cz, baseR, height float64, tiers int, rng *coralRNG) {
	tierH := height / float64(tiers)
	for i := range tiers {
		t0 := float64(i) / float64(tiers)
		t1 := float64(i+1) / float64(tiers)
		y0 := baseY + t0*height
		y1 := baseY + t1*height
		r0 := baseR * (1.0 - 0.56*t0) * rng.RangeF(0.92, 1.08)
		r1 := baseR * (1.0 - 0.56*t1) * rng.RangeF(0.88, 1.04)

		// Chimney shaft tier.
		cb.abyssalCrust.AddCylinderY(cx, cz, y0, y1, r0, r1, 10, false, false)

		// Protruding horizontal mineral crust flange ring at each tier.
		flangeR := r1 * rng.RangeF(1.16, 1.38)
		cb.abyssalCrust.AddTorus([3]float64{cx, y1 - tierH*0.18, cz}, [3]float64{0, 1, 0}, flangeR*0.84, tierH*0.22, 10, 6)
		if i%2 == 1 {
			coralAddBarnacleCluster(&cb.barnacleCrust, cx+r1*0.6, y1-tierH*0.2, cz, r1*0.35, 4, rng)
		}

		// Glowing volcanic mineral fissure veins peeking between crust tiers.
		if i > 0 && i < tiers {
			cb.ventGlow.AddTorus([3]float64{cx, y0 + tierH*0.04, cz}, [3]float64{0, 1, 0}, r0*0.92, tierH*0.07, 10, 5)
		}
	}

	// Glowing volcanic vent throat & rim at the chimney apex.
	topY := baseY + height
	topR := baseR * 0.42
	cb.abyssalCrust.AddTorus([3]float64{cx, topY, cz}, [3]float64{0, 1, 0}, topR*0.92, topR*0.28, 12, 6)
	cb.ventGlow.AddCylinderY(cx, cz, topY-tierH*0.35, topY+tierH*0.06, topR*0.62, topR*0.54, 10, false, true)
	cb.ventGlow.AddEllipsoid(cx, topY+tierH*0.10, cz, topR*0.52, topR*0.35, topR*0.52, 4, 8)
}

// ============================================================================
// Preset 8: reef-diorama
// ============================================================================

func coralBuildReefDiorama(cb *coralBuilders, w, d, h float64, rng *coralRNG) {
	hw, hd := w*0.5, d*0.5
	baseH := 0.28

	// Rippled seabed sand plateau grounded cleanly at Y=0.
	coralAddRippledSandPad(&cb.seabedSand, w, d, baseH, 14, 14)

	// Perimeter limestone reef shelves.
	cb.reefLimestone.addRock(-hw*0.52, baseH+0.12, -hd*0.48, hw*0.34, 0.36, hd*0.30, rng)
	cb.reefLimestone.addRock(hw*0.46, baseH+0.14, -hd*0.46, hw*0.36, 0.40, hd*0.28, rng)

	placeSub := func(ox, oy, oz float64, build func(sub *coralBuilders)) {
		var sub coralBuilders
		build(&sub)
		coralMergeInto(cb, &sub, ox, oy, oz)
	}

	// 1. Coral-encrusted sea arch framing the back-right horizon.
	placeSub(hw*0.26, baseH-0.02, -hd*0.38, func(sub *coralBuilders) {
		coralBuildSeaArch(sub, min(5.4, w*0.42), min(2.4, d*0.22), min(4.2, h*0.76), rng)
	})

	// 2. Tall swaying kelp forest rising along the back-left ridge.
	placeSub(-hw*0.44, baseH-0.02, -hd*0.32, func(sub *coralBuilders) {
		coralBuildKelpForest(sub, min(2.8, w*0.24), min(2.6, d*0.24), min(5.2, h*0.94), rng)
	})

	// 3. Hero staghorn coral colony in the center-left foreground.
	placeSub(-hw*0.28, baseH-0.02, hd*0.22, func(sub *coralBuilders) {
		coralBuildStaghorn(sub, min(2.6, w*0.22), min(2.4, d*0.22), min(2.3, h*0.44), rng)
	})

	// 4. Ribbed brain coral & tube sponge cluster in the center-right.
	placeSub(hw*0.18, baseH-0.02, hd*0.14, func(sub *coralBuilders) {
		coralBuildBrainCoral(sub, min(2.6, w*0.22), min(2.4, d*0.22), min(1.7, h*0.34), rng)
	})

	// 5. Bioluminescent sea anemone cluster nestled in the front-center reef rock.
	placeSub(-hw*0.02, baseH-0.02, hd*0.44, func(sub *coralBuilders) {
		coralBuildAnemone(sub, min(2.0, w*0.18), min(2.0, d*0.18), min(1.5, h*0.28), rng)
	})

	// 6. Weathered sunken ship's anchor & chain resting in the front-right sandy clearing.
	placeSub(hw*0.48, baseH-0.02, hd*0.38, func(sub *coralBuilders) {
		coralBuildSunkenAnchor(sub, min(2.6, w*0.22), min(2.4, d*0.22), min(2.1, h*0.38), rng)
	})
}
