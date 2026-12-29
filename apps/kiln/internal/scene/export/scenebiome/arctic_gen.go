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

// Supported procedural arctic outpost, igloo, iceberg, glacier arch, and snow prop presets for BuildArctic.
const (
	ArcticTypeIgloo         = "igloo"
	ArcticTypeIceberg       = "iceberg"
	ArcticTypeGlacierArch   = "glacier-arch"
	ArcticTypePolarCabin    = "polar-cabin"
	ArcticTypeDogSled       = "dog-sled"
	ArcticTypeSnowPine      = "snow-pine"
	ArcticTypeIceCrystal    = "ice-crystal"
	ArcticTypeArcticOutpost = "arctic-outpost"
)

// Supported polar lighting and material palettes for BuildArctic.
const (
	ArcticPaletteDaylight = "daylight"
	ArcticPaletteAurora   = "aurora"
	ArcticPaletteBlizzard = "blizzard"
	ArcticPaletteTwilight = "twilight"
)

// Default parameters for procedural arctic asset generation.
const (
	DefaultArcticType    = ArcticTypeIgloo
	DefaultArcticPalette = ArcticPaletteDaylight
	DefaultArcticSnow    = 0.7
	DefaultArcticSeed    = int64(1)
)

// ArcticTypes returns all 8 supported arctic preset names in canonical order.
func ArcticTypes() []string {
	return []string{
		ArcticTypeIgloo,
		ArcticTypeIceberg,
		ArcticTypeGlacierArch,
		ArcticTypePolarCabin,
		ArcticTypeDogSled,
		ArcticTypeSnowPine,
		ArcticTypeIceCrystal,
		ArcticTypeArcticOutpost,
	}
}

// ArcticPalettes returns all 4 supported arctic color palettes in canonical order.
func ArcticPalettes() []string {
	return []string{
		ArcticPaletteDaylight,
		ArcticPaletteAurora,
		ArcticPaletteBlizzard,
		ArcticPaletteTwilight,
	}
}

// ArcticSpec configures procedural arctic outpost, igloo, iceberg, glacier arch, and snow prop generation.
// All assets are ground-aligned with their bottom resting flush on Y = 0 and front facing +Z.
type ArcticSpec struct {
	Type    string   `json:"type"`
	Palette string   `json:"palette,omitempty"`
	Snow    *float64 `json:"snow,omitempty"`
	Width   float64  `json:"width,omitempty"`
	Depth   float64  `json:"depth,omitempty"`
	Height  float64  `json:"height,omitempty"`
	Seed    int64    `json:"seed,omitempty"`
}

// ArcticStats summarizes a generated procedural arctic asset.
type ArcticStats struct {
	Type        string         `json:"type"`
	Palette     string         `json:"palette"`
	Snow        float64        `json:"snow"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasTangents bool           `json:"hasTangents"`
}

type arcMatDef struct {
	color     math3d.Vec4
	emissive  math3d.Vec3
	roughness float32
	metallic  float32
}

type arcPalette struct {
	packedSnow     arcMatDef
	glacialIce     arcMatDef
	deepIce        arcMatDef
	frostRock      arcMatDef
	hullPaint      arcMatDef
	darkSteel      arcMatDef
	spruceBark     arcMatDef
	spruceNeedles  arcMatDef
	expeditionWood arcMatDef
	canvasPack     arcMatDef
	warmGlow       arcMatDef
	auroraGlow     arcMatDef
}

type arcResolvedSpec struct {
	assetType string
	paletteID string
	snow      float64
	width     float64
	depth     float64
	height    float64
	seed      int64
	palette   arcPalette
}

func arcDefaultDims(assetType string) (w, d, h float64) {
	switch assetType {
	case ArcticTypeIgloo:
		return 3.8, 4.4, 2.4
	case ArcticTypeIceberg:
		return 5.6, 4.8, 4.6
	case ArcticTypeGlacierArch:
		return 6.2, 3.2, 4.4
	case ArcticTypePolarCabin:
		return 5.2, 4.2, 4.4
	case ArcticTypeDogSled:
		return 1.15, 2.9, 1.15
	case ArcticTypeSnowPine:
		return 2.8, 2.8, 5.2
	case ArcticTypeIceCrystal:
		return 2.4, 2.4, 2.8
	case ArcticTypeArcticOutpost:
		return 12.8, 10.8, 5.4
	default:
		return 3.5, 3.5, 3.0
	}
}

func arcHexColor(hex string) math3d.Vec4 {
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

func arcEmissive(hex string, scale float32) math3d.Vec3 {
	c := arcHexColor(hex)
	return math3d.Vec3{X: c.X * scale, Y: c.Y * scale, Z: c.Z * scale}
}

func arcResolvePalette(name string) (arcPalette, bool) {
	switch name {
	case ArcticPaletteDaylight:
		return arcPalette{
			packedSnow:     arcMatDef{color: arcHexColor("#eef4fa"), roughness: 0.90, metallic: 0.0},
			glacialIce:     arcMatDef{color: arcHexColor("#5ec2dc"), roughness: 0.18, metallic: 0.05},
			deepIce:        arcMatDef{color: arcHexColor("#2a7da6"), roughness: 0.24, metallic: 0.05},
			frostRock:      arcMatDef{color: arcHexColor("#4c5664"), roughness: 0.92, metallic: 0.0},
			hullPaint:      arcMatDef{color: arcHexColor("#e65222"), roughness: 0.42, metallic: 0.25},
			darkSteel:      arcMatDef{color: arcHexColor("#2f3640"), roughness: 0.46, metallic: 0.85},
			spruceBark:     arcMatDef{color: arcHexColor("#463529"), roughness: 0.90, metallic: 0.0},
			spruceNeedles:  arcMatDef{color: arcHexColor("#254a3c"), roughness: 0.78, metallic: 0.0},
			expeditionWood: arcMatDef{color: arcHexColor("#8a623c"), roughness: 0.76, metallic: 0.0},
			canvasPack:     arcMatDef{color: arcHexColor("#d6c7a8"), roughness: 0.88, metallic: 0.0},
			warmGlow:       arcMatDef{color: arcHexColor("#ffc466"), emissive: arcEmissive("#ff9c32", 1.8), roughness: 0.25, metallic: 0.0},
			auroraGlow:     arcMatDef{color: arcHexColor("#8ce8ff"), emissive: arcEmissive("#4cd4ff", 1.1), roughness: 0.20, metallic: 0.05},
		}, true
	case ArcticPaletteAurora:
		return arcPalette{
			packedSnow:     arcMatDef{color: arcHexColor("#c4e0e4"), roughness: 0.88, metallic: 0.0},
			glacialIce:     arcMatDef{color: arcHexColor("#38baa8"), roughness: 0.16, metallic: 0.06},
			deepIce:        arcMatDef{color: arcHexColor("#1b526e"), roughness: 0.22, metallic: 0.06},
			frostRock:      arcMatDef{color: arcHexColor("#384452"), roughness: 0.92, metallic: 0.0},
			hullPaint:      arcMatDef{color: arcHexColor("#d63a2c"), roughness: 0.40, metallic: 0.28},
			darkSteel:      arcMatDef{color: arcHexColor("#252d38"), roughness: 0.44, metallic: 0.86},
			spruceBark:     arcMatDef{color: arcHexColor("#382b24"), roughness: 0.90, metallic: 0.0},
			spruceNeedles:  arcMatDef{color: arcHexColor("#1c403a"), roughness: 0.78, metallic: 0.0},
			expeditionWood: arcMatDef{color: arcHexColor("#785436"), roughness: 0.78, metallic: 0.0},
			canvasPack:     arcMatDef{color: arcHexColor("#b8c0b4"), roughness: 0.88, metallic: 0.0},
			warmGlow:       arcMatDef{color: arcHexColor("#ffbd52"), emissive: arcEmissive("#ff9624", 2.2), roughness: 0.22, metallic: 0.0},
			auroraGlow:     arcMatDef{color: arcHexColor("#44f4a4"), emissive: arcEmissive("#28e890", 2.1), roughness: 0.18, metallic: 0.05},
		}, true
	case ArcticPaletteBlizzard:
		return arcPalette{
			packedSnow:     arcMatDef{color: arcHexColor("#d4dce4"), roughness: 0.93, metallic: 0.0},
			glacialIce:     arcMatDef{color: arcHexColor("#7aa2b8"), roughness: 0.22, metallic: 0.04},
			deepIce:        arcMatDef{color: arcHexColor("#3e5c72"), roughness: 0.28, metallic: 0.04},
			frostRock:      arcMatDef{color: arcHexColor("#525a62"), roughness: 0.94, metallic: 0.0},
			hullPaint:      arcMatDef{color: arcHexColor("#cc3820"), roughness: 0.46, metallic: 0.22},
			darkSteel:      arcMatDef{color: arcHexColor("#363d45"), roughness: 0.50, metallic: 0.82},
			spruceBark:     arcMatDef{color: arcHexColor("#403630"), roughness: 0.92, metallic: 0.0},
			spruceNeedles:  arcMatDef{color: arcHexColor("#2a4440"), roughness: 0.82, metallic: 0.0},
			expeditionWood: arcMatDef{color: arcHexColor("#7a5c44"), roughness: 0.80, metallic: 0.0},
			canvasPack:     arcMatDef{color: arcHexColor("#c4c2b8"), roughness: 0.90, metallic: 0.0},
			warmGlow:       arcMatDef{color: arcHexColor("#ffd078"), emissive: arcEmissive("#ffaa38", 2.0), roughness: 0.25, metallic: 0.0},
			auroraGlow:     arcMatDef{color: arcHexColor("#a8d6f0"), emissive: arcEmissive("#78bce8", 1.2), roughness: 0.24, metallic: 0.04},
		}, true
	case ArcticPaletteTwilight:
		return arcPalette{
			packedSnow:     arcMatDef{color: arcHexColor("#d8cce0"), roughness: 0.89, metallic: 0.0},
			glacialIce:     arcMatDef{color: arcHexColor("#6480c4"), roughness: 0.18, metallic: 0.06},
			deepIce:        arcMatDef{color: arcHexColor("#2e3c72"), roughness: 0.24, metallic: 0.06},
			frostRock:      arcMatDef{color: arcHexColor("#423e54"), roughness: 0.92, metallic: 0.0},
			hullPaint:      arcMatDef{color: arcHexColor("#c84228"), roughness: 0.42, metallic: 0.26},
			darkSteel:      arcMatDef{color: arcHexColor("#282838"), roughness: 0.46, metallic: 0.86},
			spruceBark:     arcMatDef{color: arcHexColor("#3c2e2c"), roughness: 0.90, metallic: 0.0},
			spruceNeedles:  arcMatDef{color: arcHexColor("#243642"), roughness: 0.78, metallic: 0.0},
			expeditionWood: arcMatDef{color: arcHexColor("#7c543c"), roughness: 0.78, metallic: 0.0},
			canvasPack:     arcMatDef{color: arcHexColor("#c6b8be"), roughness: 0.88, metallic: 0.0},
			warmGlow:       arcMatDef{color: arcHexColor("#ffa642"), emissive: arcEmissive("#ff8220", 2.3), roughness: 0.22, metallic: 0.0},
			auroraGlow:     arcMatDef{color: arcHexColor("#a68cff"), emissive: arcEmissive("#8266ff", 1.6), roughness: 0.20, metallic: 0.05},
		}, true
	default:
		return arcPalette{}, false
	}
}

func arcIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func arcResolveSpec(spec ArcticSpec) (arcResolvedSpec, error) {
	assetType := strings.ToLower(strings.TrimSpace(spec.Type))
	if assetType == "" {
		assetType = DefaultArcticType
	}
	validType := false
	for _, t := range ArcticTypes() {
		if assetType == t {
			validType = true
			break
		}
	}
	if !validType {
		return arcResolvedSpec{}, fmt.Errorf("scene: unsupported arctic type %q (want one of: %s)", spec.Type, strings.Join(ArcticTypes(), ", "))
	}

	paletteID := strings.ToLower(strings.TrimSpace(spec.Palette))
	if paletteID == "" {
		paletteID = DefaultArcticPalette
	}
	palette, ok := arcResolvePalette(paletteID)
	if !ok {
		return arcResolvedSpec{}, fmt.Errorf("scene: unsupported arctic palette %q (want one of: %s)", spec.Palette, strings.Join(ArcticPalettes(), ", "))
	}

	snow := DefaultArcticSnow
	if spec.Snow != nil {
		snow = *spec.Snow
		if math.IsNaN(snow) || math.IsInf(snow, 0) || snow < 0 || snow > 1 {
			return arcResolvedSpec{}, fmt.Errorf("scene: arctic snow must be within 0..1, got %v", snow)
		}
	}

	defW, defD, defH := arcDefaultDims(assetType)
	w := spec.Width
	if w == 0 {
		w = defW
	} else if !arcIsPositiveFinite(w) {
		return arcResolvedSpec{}, fmt.Errorf("scene: arctic width must be positive, got %v", spec.Width)
	}
	d := spec.Depth
	if d == 0 {
		d = defD
	} else if !arcIsPositiveFinite(d) {
		return arcResolvedSpec{}, fmt.Errorf("scene: arctic depth must be positive, got %v", spec.Depth)
	}
	h := spec.Height
	if h == 0 {
		h = defH
	} else if !arcIsPositiveFinite(h) {
		return arcResolvedSpec{}, fmt.Errorf("scene: arctic height must be positive, got %v", spec.Height)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultArcticSeed
	}

	return arcResolvedSpec{
		assetType: assetType,
		paletteID: paletteID,
		snow:      snow,
		width:     w,
		depth:     d,
		height:    h,
		seed:      seed,
		palette:   palette,
	}, nil
}

// arcRNG is a deterministic xorshift64* PRNG for arctic prop variation.
type arcRNG struct {
	state uint64
}

func arcNewRNG(seed int64) *arcRNG {
	s := uint64(seed) ^ 0xa0761d6478bd642f
	if s == 0 {
		s = 0x123456789abcdef1
	}
	return &arcRNG{state: s}
}

func (r *arcRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *arcRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *arcRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// arcMeshBuilder accumulates indexed triangle geometry with clean world-scale UVs and unit normals.
type arcMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func arcNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func arcCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func arcSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func arcAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func arcScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func arcDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func arcTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *arcMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *arcMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := arcNormalize3(n)
	i0 := b.AddVertex(p0, nn, arcTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, arcTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, arcTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *arcMeshBuilder) AddTriFlat(p0, p1, p2 [3]float64) {
	n := arcCross3(arcSub3(p1, p0), arcSub3(p2, p0))
	if math.Sqrt(arcDot3(n, n)) < 1e-10 {
		return
	}
	b.AddTri(p0, p1, p2, n)
}

func (b *arcMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := arcNormalize3(n)
	i0 := b.AddVertex(p0, nn, arcTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, arcTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, arcTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, arcTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

func (b *arcMeshBuilder) AddQuadFlat(p0, p1, p2, p3 [3]float64) {
	n := arcCross3(arcSub3(p1, p0), arcSub3(p2, p0))
	if math.Sqrt(arcDot3(n, n)) < 1e-10 {
		n = arcCross3(arcSub3(p2, p0), arcSub3(p3, p0))
	}
	if math.Sqrt(arcDot3(n, n)) < 1e-10 {
		return
	}
	b.AddQuad(p0, p1, p2, p3, n)
}

// addBox emits an axis-aligned closed box [x0,x1] x [y0,y1] x [z0,z1].
func (b *arcMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
	if x1 <= x0+1e-7 || y1 <= y0+1e-7 || z1 <= z0+1e-7 {
		return
	}
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
}

// addRotatedBoxY emits a closed box centered at (cx, cz) spanning [y0, y1] rotated around Y by yawRad.
func (b *arcMeshBuilder) AddRotatedBoxY(cx, cz, sx, sz, y0, y1, yawRad float64) {
	if sx <= 1e-7 || sz <= 1e-7 || y1 <= y0+1e-7 {
		return
	}
	hx, hz := sx*0.5, sz*0.5
	c, s := math.Cos(yawRad), math.Sin(yawRad)
	xf := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{cx + lx*c + lz*s, ly, cz - lx*s + lz*c}
	}
	nxf := func(nx, ny, nz float64) [3]float64 {
		return [3]float64{nx*c + nz*s, ny, -nx*s + nz*c}
	}
	b.AddQuad(xf(-hx, y1, hz), xf(hx, y1, hz), xf(hx, y1, -hz), xf(-hx, y1, -hz), [3]float64{0, 1, 0})
	b.AddQuad(xf(-hx, y0, -hz), xf(hx, y0, -hz), xf(hx, y0, hz), xf(-hx, y0, hz), [3]float64{0, -1, 0})
	b.AddQuad(xf(-hx, y0, hz), xf(hx, y0, hz), xf(hx, y1, hz), xf(-hx, y1, hz), nxf(0, 0, 1))
	b.AddQuad(xf(hx, y0, -hz), xf(-hx, y0, -hz), xf(-hx, y1, -hz), xf(hx, y1, -hz), nxf(0, 0, -1))
	b.AddQuad(xf(hx, y0, hz), xf(hx, y0, -hz), xf(hx, y1, -hz), xf(hx, y1, hz), nxf(1, 0, 0))
	b.AddQuad(xf(-hx, y0, -hz), xf(-hx, y0, hz), xf(-hx, y1, hz), xf(-hx, y1, -hz), nxf(-1, 0, 0))
}

// addBeam emits a closed rectangular beam from p0 to p1 with cross-section (width, thickness).
func (b *arcMeshBuilder) AddBeam(p0, p1, upHint [3]float64, width, thickness float64) {
	axis := arcSub3(p1, p0)
	length := math.Sqrt(arcDot3(axis, axis))
	if length <= 1e-7 || width <= 1e-7 || thickness <= 1e-7 {
		return
	}
	dir := arcScale3(axis, 1.0/length)
	up := arcNormalize3(upHint)
	if math.Abs(arcDot3(dir, up)) > 0.96 {
		if math.Abs(dir[1]) < 0.9 {
			up = [3]float64{0, 1, 0}
		} else {
			up = [3]float64{1, 0, 0}
		}
	}
	u := arcNormalize3(arcCross3(dir, up))
	v := arcNormalize3(arcCross3(u, dir))
	hu := arcScale3(u, width*0.5)
	hv := arcScale3(v, thickness*0.5)

	pt := func(base [3]float64, su, sv float64) [3]float64 {
		return arcAdd3(base, arcAdd3(arcScale3(hu, su), arcScale3(hv, sv)))
	}
	a0, a1, a2, a3 := pt(p0, -1, -1), pt(p0, 1, -1), pt(p0, 1, 1), pt(p0, -1, 1)
	b0, b1, b2, b3 := pt(p1, -1, -1), pt(p1, 1, -1), pt(p1, 1, 1), pt(p1, -1, 1)

	b.AddQuad(a3, a2, b2, b3, v)
	b.AddQuad(a0, b0, b1, a1, arcScale3(v, -1))
	b.AddQuad(a1, b1, b2, a2, u)
	b.AddQuad(a0, a3, b3, b0, arcScale3(u, -1))
	b.AddQuad(a0, a1, a2, a3, arcScale3(dir, -1))
	b.AddQuad(b0, b3, b2, b1, dir)
}

// addCylinder emits a closed vertical tapered cylinder centered at (cx, cz) from y0 (rBot) to y1 (rTop).
func (b *arcMeshBuilder) AddCylinder(cx, cz, y0, y1, rBot, rTop float64, segs int) {
	if y1 <= y0+1e-7 || segs < 3 || (rBot <= 1e-7 && rTop <= 1e-7) {
		return
	}
	botPts := make([][3]float64, segs)
	topPts := make([][3]float64, segs)
	for i := range segs {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		botPts[i] = [3]float64{cx + rBot*ca, y0, cz + rBot*sa}
		topPts[i] = [3]float64{cx + rTop*ca, y1, cz + rTop*sa}
	}
	for i := range segs {
		j := (i + 1) % segs
		if rTop > 1e-6 && rBot > 1e-6 {
			b.AddQuadFlat(botPts[j], botPts[i], topPts[i], topPts[j])
		} else if rTop <= 1e-6 {
			b.AddTriFlat(botPts[j], botPts[i], [3]float64{cx, y1, cz})
		} else {
			b.AddTriFlat([3]float64{cx, y0, cz}, topPts[i], topPts[j])
		}
	}
	if rTop > 1e-6 {
		cTop := [3]float64{cx, y1, cz}
		for i := range segs {
			j := (i + 1) % segs
			b.AddTri(cTop, topPts[j], topPts[i], [3]float64{0, 1, 0})
		}
	}
	if rBot > 1e-6 {
		cBot := [3]float64{cx, y0, cz}
		for i := range segs {
			j := (i + 1) % segs
			b.AddTri(cBot, botPts[i], botPts[j], [3]float64{0, -1, 0})
		}
	}
}

// addTube emits a closed tapered tube from p0 (r0) to p1 (r1).
func (b *arcMeshBuilder) AddTube(p0, p1 [3]float64, r0, r1 float64, segs int) {
	axis := arcSub3(p1, p0)
	length := math.Sqrt(arcDot3(axis, axis))
	if length <= 1e-7 || segs < 3 || (r0 <= 1e-7 && r1 <= 1e-7) {
		return
	}
	dir := arcScale3(axis, 1.0/length)
	up := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := arcNormalize3(arcCross3(dir, up))
	v := arcNormalize3(arcCross3(u, dir))

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := range segs {
		ang := 2 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		off := arcAdd3(arcScale3(u, ca), arcScale3(v, sa))
		ring0[i] = arcAdd3(p0, arcScale3(off, r0))
		ring1[i] = arcAdd3(p1, arcScale3(off, r1))
	}
	for i := range segs {
		j := (i + 1) % segs
		if r0 > 1e-6 && r1 > 1e-6 {
			b.AddQuadFlat(ring0[i], ring0[j], ring1[j], ring1[i])
		} else if r1 <= 1e-6 {
			b.AddTriFlat(ring0[i], ring0[j], p1)
		} else {
			b.AddTriFlat(p0, ring1[j], ring1[i])
		}
	}
	if r0 > 1e-6 {
		n0 := arcScale3(dir, -1)
		for i := range segs {
			j := (i + 1) % segs
			b.AddTri(p0, ring0[j], ring0[i], n0)
		}
	}
	if r1 > 1e-6 {
		for i := range segs {
			j := (i + 1) % segs
			b.AddTri(p1, ring1[i], ring1[j], dir)
		}
	}
}

// addEllipsoid emits a closed ellipsoid centered at (cx, cy, cz) with radii (rx, ry, rz).
func (b *arcMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, stacks, slices int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || stacks < 2 || slices < 3 {
		return
	}
	pt := func(phi, theta float64) ([3]float64, [3]float64) {
		sp, cp := math.Sin(phi), math.Cos(phi)
		st, ct := math.Sin(theta), math.Cos(theta)
		p := [3]float64{cx + rx*sp*ct, cy + ry*cp, cz + rz*sp*st}
		n := arcNormalize3([3]float64{sp * ct / rx, cp / ry, sp * st / rz})
		return p, n
	}
	for s := range stacks {
		phi0 := math.Pi * float64(s) / float64(stacks)
		phi1 := math.Pi * float64(s+1) / float64(stacks)
		for j := range slices {
			th0 := 2 * math.Pi * float64(j) / float64(slices)
			th1 := 2 * math.Pi * float64(j+1) / float64(slices)
			p00, n00 := pt(phi0, th0)
			p01, n01 := pt(phi0, th1)
			p10, n10 := pt(phi1, th0)
			p11, n11 := pt(phi1, th1)
			if s == 0 {
				i0 := b.AddVertex(p00, n00, arcTriplanarUV(p00, n00))
				i1 := b.AddVertex(p11, n11, arcTriplanarUV(p11, n11))
				i2 := b.AddVertex(p10, n10, arcTriplanarUV(p10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else if s == stacks-1 {
				i0 := b.AddVertex(p00, n00, arcTriplanarUV(p00, n00))
				i1 := b.AddVertex(p01, n01, arcTriplanarUV(p01, n01))
				i2 := b.AddVertex(p10, n10, arcTriplanarUV(p10, n10))
				b.Idx = append(b.Idx, i0, i1, i2)
			} else {
				i00 := b.AddVertex(p00, n00, arcTriplanarUV(p00, n00))
				i01 := b.AddVertex(p01, n01, arcTriplanarUV(p01, n01))
				i11 := b.AddVertex(p11, n11, arcTriplanarUV(p11, n11))
				i10 := b.AddVertex(p10, n10, arcTriplanarUV(p10, n10))
				b.Idx = append(b.Idx, i00, i01, i11, i00, i11, i10)
			}
		}
	}
}

// addSnowMound emits a flat-bottomed snowdrift dome resting at yBase.
func (b *arcMeshBuilder) addSnowMound(cx, yBase, cz, rx, ry, rz float64, stacks, slices int) {
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 || stacks < 2 || slices < 4 {
		return
	}
	ringPts := make([][][3]float64, stacks+1)
	for s := range stacks + 1 {
		t := float64(s) / float64(stacks)
		phi := 0.5 * math.Pi * t
		rScale := math.Sin(phi)
		y := yBase + ry*math.Cos(phi)
		ring := make([][3]float64, slices)
		for j := range slices {
			th := 2 * math.Pi * float64(j) / float64(slices)
			ring[j] = [3]float64{cx + rx*rScale*math.Cos(th), y, cz + rz*rScale*math.Sin(th)}
		}
		ringPts[s] = ring
	}
	apex := [3]float64{cx, yBase + ry, cz}
	for j := range slices {
		jn := (j + 1) % slices
		b.AddTriFlat(apex, ringPts[1][jn], ringPts[1][j])
	}
	for s := 1; s < stacks; s++ {
		for j := range slices {
			jn := (j + 1) % slices
			b.AddQuadFlat(ringPts[s][j], ringPts[s][jn], ringPts[s+1][jn], ringPts[s+1][j])
		}
	}
	// Bottom cap.
	cBot := [3]float64{cx, yBase, cz}
	last := ringPts[stacks]
	for j := range slices {
		jn := (j + 1) % slices
		b.AddTri(cBot, last[j], last[jn], [3]float64{0, -1, 0})
	}
}

// addCurvedBlock emits a closed curved snow/ice block spanning [ang0, ang1] around Y,
// from (y0, rIn0..rOut0) to (y1, rIn1..rOut1).
func (b *arcMeshBuilder) addCurvedBlock(cx, cz, y0, y1, rIn0, rOut0, rIn1, rOut1, ang0, ang1 float64) {
	if y1 <= y0+1e-7 || rOut0 <= rIn0+1e-7 || rOut1 <= rIn1+1e-7 || ang1 <= ang0+1e-7 {
		return
	}
	c0, s0 := math.Cos(ang0), math.Sin(ang0)
	c1, s1 := math.Cos(ang1), math.Sin(ang1)

	bIn0 := [3]float64{cx + rIn0*c0, y0, cz + rIn0*s0}
	bOut0 := [3]float64{cx + rOut0*c0, y0, cz + rOut0*s0}
	bIn1 := [3]float64{cx + rIn0*c1, y0, cz + rIn0*s1}
	bOut1 := [3]float64{cx + rOut0*c1, y0, cz + rOut0*s1}

	tIn0 := [3]float64{cx + rIn1*c0, y1, cz + rIn1*s0}
	tOut0 := [3]float64{cx + rOut1*c0, y1, cz + rOut1*s0}
	tIn1 := [3]float64{cx + rIn1*c1, y1, cz + rIn1*s1}
	tOut1 := [3]float64{cx + rOut1*c1, y1, cz + rOut1*s1}

	// Outer face
	b.AddQuadFlat(bOut1, bOut0, tOut0, tOut1)
	// Inner face
	b.AddQuadFlat(bIn0, bIn1, tIn1, tIn0)
	// Top face
	b.AddQuadFlat(tOut1, tOut0, tIn0, tIn1)
	// Bottom face
	b.AddQuadFlat(bIn1, bIn0, bOut0, bOut1)
	// End cap at ang0
	b.AddQuadFlat(bOut0, bIn0, tIn0, tOut0)
	// End cap at ang1
	b.AddQuadFlat(bIn1, bOut1, tOut1, tIn1)
}

// addFacetedRock emits a multi-faceted angular rock or iceberg chunk centered at (cx, cy, cz).
func (b *arcMeshBuilder) addFacetedRock(cx, cy, cz, rx, ry, rz float64, rng *arcRNG) {
	stacks := 3
	slices := 7
	rings := make([][][3]float64, stacks-1)
	for s := 1; s < stacks; s++ {
		phi := math.Pi * float64(s) / float64(stacks)
		sp, cp := math.Sin(phi), math.Cos(phi)
		ring := make([][3]float64, slices)
		for j := range slices {
			th := 2*math.Pi*float64(j)/float64(slices) + rng.RangeF(-0.14, 0.14)
			rad := rng.RangeF(0.74, 1.18)
			yJit := rng.RangeF(-0.14, 0.14) * ry
			ring[j] = [3]float64{
				cx + rx*sp*rad*math.Cos(th),
				cy + ry*cp + yJit,
				cz + rz*sp*rad*math.Sin(th),
			}
		}
		rings[s-1] = ring
	}
	top := [3]float64{cx + rng.RangeF(-0.15, 0.15)*rx, cy + ry*rng.RangeF(0.88, 1.12), cz + rng.RangeF(-0.15, 0.15)*rz}
	bot := [3]float64{cx, cy - ry*0.92, cz}

	for j := range slices {
		jn := (j + 1) % slices
		b.AddTriFlat(top, rings[0][jn], rings[0][j])
		b.AddQuadFlat(rings[0][j], rings[0][jn], rings[1][jn], rings[1][j])
		b.AddTriFlat(bot, rings[1][j], rings[1][jn])
	}
}

// addCrystalSpike emits a faceted polygonal crystal or icicle spire from base along dir.
func (b *arcMeshBuilder) addCrystalSpike(base, dir [3]float64, length, rBase, rShoulder float64, sides int, twist float64) {
	if length <= 1e-6 || sides < 3 {
		return
	}
	d := arcNormalize3(dir)
	up := [3]float64{0, 1, 0}
	if math.Abs(d[1]) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := arcNormalize3(arcCross3(d, up))
	v := arcNormalize3(arcCross3(u, d))

	shoulderPos := arcAdd3(base, arcScale3(d, length*0.72))
	tipPos := arcAdd3(base, arcScale3(d, length))

	ringB := make([][3]float64, sides)
	ringS := make([][3]float64, sides)
	for i := range sides {
		ang := twist + 2*math.Pi*float64(i)/float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		off := arcAdd3(arcScale3(u, ca), arcScale3(v, sa))
		ringB[i] = arcAdd3(base, arcScale3(off, rBase))
		ringS[i] = arcAdd3(shoulderPos, arcScale3(off, rShoulder))
	}
	for i := range sides {
		j := (i + 1) % sides
		b.AddQuadFlat(ringB[i], ringB[j], ringS[j], ringS[i])
		b.AddTriFlat(ringS[i], ringS[j], tipPos)
		b.AddTri(base, ringB[j], ringB[i], arcScale3(d, -1))
	}
}

type arcBuilders struct {
	packedSnow     arcMeshBuilder
	glacialIce     arcMeshBuilder
	deepIce        arcMeshBuilder
	frostRock      arcMeshBuilder
	hullPaint      arcMeshBuilder
	darkSteel      arcMeshBuilder
	spruceBark     arcMeshBuilder
	spruceNeedles  arcMeshBuilder
	expeditionWood arcMeshBuilder
	canvasPack     arcMeshBuilder
	warmGlow       arcMeshBuilder
	auroraGlow     arcMeshBuilder
}

// BuildArctic generates a procedural arctic prop or polar outpost diorama as a Kiln Scene.
func BuildArctic(spec ArcticSpec) (*sceneclothedit1.Scene, ArcticStats, error) {
	norm, err := arcResolveSpec(spec)
	if err != nil {
		return nil, ArcticStats{}, err
	}

	rng := arcNewRNG(norm.seed)
	var ab arcBuilders

	switch norm.assetType {
	case ArcticTypeIgloo:
		arcBuildIgloo(&ab, norm.width, norm.depth, norm.height, norm.snow, rng)
	case ArcticTypeIceberg:
		arcBuildIceberg(&ab, norm.width, norm.depth, norm.height, norm.snow, rng)
	case ArcticTypeGlacierArch:
		arcBuildGlacierArch(&ab, norm.width, norm.depth, norm.height, norm.snow, rng)
	case ArcticTypePolarCabin:
		arcBuildPolarCabin(&ab, norm.width, norm.depth, norm.height, norm.snow, rng)
	case ArcticTypeDogSled:
		arcBuildDogSled(&ab, norm.width, norm.depth, norm.height, norm.snow, rng)
	case ArcticTypeSnowPine:
		arcBuildSnowPine(&ab, norm.width, norm.depth, norm.height, norm.snow, rng)
	case ArcticTypeIceCrystal:
		arcBuildIceCrystal(&ab, norm.width, norm.depth, norm.height, norm.snow, rng)
	case ArcticTypeArcticOutpost:
		arcBuildArcticOutpost(&ab, norm.width, norm.depth, norm.height, norm.snow, rng)
	}

	type arcSlot struct {
		name    string
		builder *arcMeshBuilder
		mat     arcMatDef
	}
	pal := norm.palette
	slots := []arcSlot{
		{name: "packed_snow", builder: &ab.packedSnow, mat: pal.packedSnow},
		{name: "glacial_ice", builder: &ab.glacialIce, mat: pal.glacialIce},
		{name: "deep_ice", builder: &ab.deepIce, mat: pal.deepIce},
		{name: "frost_rock", builder: &ab.frostRock, mat: pal.frostRock},
		{name: "hull_paint", builder: &ab.hullPaint, mat: pal.hullPaint},
		{name: "dark_steel", builder: &ab.darkSteel, mat: pal.darkSteel},
		{name: "spruce_bark", builder: &ab.spruceBark, mat: pal.spruceBark},
		{name: "spruce_needles", builder: &ab.spruceNeedles, mat: pal.spruceNeedles},
		{name: "expedition_wood", builder: &ab.expeditionWood, mat: pal.expeditionWood},
		{name: "canvas_pack", builder: &ab.canvasPack, mat: pal.canvasPack},
		{name: "warm_glow", builder: &ab.warmGlow, mat: pal.warmGlow},
		{name: "aurora_glow", builder: &ab.auroraGlow, mat: pal.auroraGlow},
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
			return nil, ArcticStats{}, fmt.Errorf("scene: arctic %s %s tangents: %w", norm.assetType, sl.name, err)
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
			BaseColor: sl.mat.color,
			Emissive:  sl.mat.emissive,
			Roughness: sl.mat.roughness,
			Metallic:  sl.mat.metallic,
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
		return nil, ArcticStats{}, fmt.Errorf("scene: arctic %q produced no geometry", norm.assetType)
	}

	nodeName := "arctic_" + strings.ReplaceAll(norm.assetType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, ArcticStats{}, err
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
	stats := ArcticStats{
		Type:        norm.assetType,
		Palette:     norm.paletteID,
		Snow:        norm.snow,
		Width:       bounds.Max[0] - bounds.Min[0],
		Depth:       bounds.Max[2] - bounds.Min[2],
		Height:      bounds.Max[1] - bounds.Min[1],
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasTangents: hasTangents,
	}
	return sc, stats, nil
}

// BuildArcticSceneDoc constructs and validates a companion NSGo Game v4 .scene.yaml
// showcasing the generated arctic asset with polar or aurora lighting and hero framing.
func BuildArcticSceneDoc(stats ArcticStats, modelPath string) (*sceneformat.SceneDoc, []byte, error) {
	if strings.TrimSpace(modelPath) == "" {
		return nil, nil, fmt.Errorf("scene: arctic scene model path cannot be empty")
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

	// Primary 3/4 polar hero camera.
	camDist := radius * 2.55
	camX := cx + camDist*0.64
	camY := cy + radius*0.44
	camZ := cz + camDist*0.78
	camPitch, camYaw := LookAtEuler(camX, camY, camZ, cx, cy, cz)

	// Secondary elevated overview camera.
	ovX := cx - camDist*0.72
	ovY := cy + radius*1.28
	ovZ := cz + camDist*0.64
	ovPitch, ovYaw := LookAtEuler(ovX, ovY, ovZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(math.Max(200, camDist*16))

	var (
		skyZenith, skyHorizon, skyGround string
		ambColor                         string
		keyColor, fillColor, rimColor    string
		keyInt, fillInt, rimInt          float32
		ambInt, iblInt, expVal           float32
	)
	switch stats.Palette {
	case ArcticPaletteAurora:
		skyZenith, skyHorizon, skyGround = "#091426", "#143a42", "#1a2838"
		ambColor = "#2a5462"
		keyColor, fillColor, rimColor = "#b8d8ff", "#4ef2a8", "#ffad5c"
		keyInt, fillInt, rimInt = 1.65, 1.35, 0.95
		ambInt, iblInt, expVal = 0.30, 0.55, 1.05
	case ArcticPaletteBlizzard:
		skyZenith, skyHorizon, skyGround = "#4a5c70", "#b8c6d4", "#9aa8b8"
		ambColor = "#9eb0c2"
		keyColor, fillColor, rimColor = "#dce6f2", "#8fa4ba", "#c8d8e8"
		keyInt, fillInt, rimInt = 2.1, 1.15, 0.75
		ambInt, iblInt, expVal = 0.45, 0.60, 0.98
	case ArcticPaletteTwilight:
		skyZenith, skyHorizon, skyGround = "#1b2248", "#d88c7e", "#484e6e"
		ambColor = "#7a6e96"
		keyColor, fillColor, rimColor = "#ffbfa0", "#6c86d4", "#b498e8"
		keyInt, fillInt, rimInt = 2.35, 1.05, 0.85
		ambInt, iblInt, expVal = 0.34, 0.58, 1.02
	default: // daylight
		skyZenith, skyHorizon, skyGround = "#2b6cb0", "#d6ecfa", "#dce6f0"
		ambColor = "#c8e0f8"
		keyColor, fillColor, rimColor = "#f5faff", "#9ec8f5", "#b8e4ff"
		keyInt, fillInt, rimInt = 2.95, 1.10, 0.85
		ambInt, iblInt, expVal = 0.42, 0.72, 1.0
	}

	keyPos := [3]float64{cx + radius*3.1, cy + radius*3.2, cz + radius*2.5}
	keyPitch, keyYaw := LookAtEuler(keyPos[0], keyPos[1], keyPos[2], cx, cy, cz)

	fillPos := [3]float64{cx - radius*2.8, cy + radius*2.6, cz + radius*1.8}
	fillPitch, fillYaw := LookAtEuler(fillPos[0], fillPos[1], fillPos[2], cx, cy, cz)

	rimPos := [3]float64{cx - radius*1.8, cy + radius*1.9, cz - radius*3.2}
	rimPitch, rimYaw := LookAtEuler(rimPos[0], rimPos[1], rimPos[2], cx, cy, cz)

	assetID := "arctic_" + strings.ReplaceAll(stats.Type, "-", "_")
	title := "Arctic " + strings.ToUpper(stats.Type[:1]) + stats.Type[1:]

	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:    sceneformat.SkyGradient,
				Zenith:  skyZenith,
				Horizon: skyHorizon,
				Ground:  skyGround,
			},
			AmbientColor:     ambColor,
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
						Name: "Polar Hero Camera",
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
						Name: "Polar Overview Camera",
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
						ID:   "polar_key",
						Name: "Polar Key Light",
						X:    RoundF32Signed(keyPos[0]),
						Y:    RoundF32Signed(keyPos[1]),
						PosZ: RoundF32Signed(keyPos[2]),
						RotX: RoundF32Signed(keyPitch),
						RotY: RoundF32Signed(keyYaw),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     keyColor,
							Intensity: &keyInt,
							Shadows:   true,
							Shadow: sceneformat.ShadowSettings{
								MaxDistance: float32(math.Ceil(radius * 12)),
								Softness:    1.4,
							},
						},
					},
					{
						ID:   "aurora_fill",
						Name: "Polar Sky Fill",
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
						ID:   "ice_rim",
						Name: "Glacial Rim Light",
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
						ID:     assetID,
						Name:   title,
						Groups: []string{"arctic", stats.Type, stats.Palette},
						Model:  modelPath,
					},
				},
			},
		},
	}

	if err := sceneformat.Validate(doc); err != nil {
		return nil, nil, fmt.Errorf("scene: validate arctic scene: %w", err)
	}
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, nil, fmt.Errorf("scene: encode arctic scene: %w", err)
	}
	return doc, encoded, nil
}

// ============================================================================
// Preset 1: igloo (staggered snow-block dome, tunnel vestibule, glowing doorway)
// ============================================================================

func arcBuildIgloo(ab *arcBuilders, w, d, h, snow float64, rng *arcRNG) {
	domeR := min(w*0.44, d*0.38)
	domeH := h * 0.94
	wallT := max(0.18, domeR*0.14)
	domeCZ := -d * 0.10

	// Grounded icy packed-snow foundation ring.
	ab.deepIce.AddCylinder(0, domeCZ, 0, 0.08, domeR+0.12, domeR+0.08, 20)

	// Staggered curved snow-block rings forming the igloo dome.
	courses := 7
	doorHalfAng := 0.38 // opening facing +Z (angle = pi/2 in XZ where x=cos, z=sin)
	for c := range courses {
		t0 := float64(c) / float64(courses)
		t1 := float64(c+1) / float64(courses)
		phi0 := t0 * (math.Pi * 0.48)
		phi1 := t1 * (math.Pi * 0.48)

		y0 := 0.06 + domeH*math.Sin(phi0)
		y1 := 0.06 + domeH*math.Sin(phi1)
		rOut0 := domeR * math.Cos(phi0)
		rOut1 := domeR * math.Cos(phi1)
		rIn0 := max(0.08, rOut0-wallT)
		rIn1 := max(0.06, rOut1-wallT)

		blocksInRing := max(6, int(math.Round(16.0*math.Cos((phi0+phi1)*0.5))))
		stagger := 0.0
		if c%2 == 1 {
			stagger = math.Pi / float64(blocksInRing)
		}
		gap := 0.014
		step := 2 * math.Pi / float64(blocksInRing)

		for bi := range blocksInRing {
			a0 := stagger + float64(bi)*step + gap
			a1 := stagger + float64(bi+1)*step - gap
			midA := 0.5 * (a0 + a1)
			// Normalize angle difference to +Z (pi/2)
			diff := math.Atan2(math.Sin(midA-math.Pi*0.5), math.Cos(midA-math.Pi*0.5))
			// Carve doorway cutout in the lower 3 courses facing +Z.
			if c < 3 && math.Abs(diff) < doorHalfAng {
				continue
			}
			jit := rng.RangeF(-0.018, 0.022)
			// Place a couple of translucent glacial-ice window blocks in upper courses.
			if (c == 4 && bi%5 == 1) || (c == 5 && bi%4 == 0) {
				ab.glacialIce.addCurvedBlock(0, domeCZ, y0, y1-0.012, rIn0, rOut0+jit, rIn1, rOut1+jit, a0, a1)
			} else {
				ab.packedSnow.addCurvedBlock(0, domeCZ, y0, y1-0.012, rIn0, rOut0+jit, rIn1, rOut1+jit, a0, a1)
			}
		}
	}

	// Keystone crown snow block capping the dome apex.
	crownY0 := 0.06 + domeH*math.Sin(math.Pi*0.46)
	ab.packedSnow.AddCylinder(0, domeCZ, crownY0, h, domeR*0.24, domeR*0.16, 10)
	// Small vent hole collar of glacial ice.
	ab.glacialIce.AddCylinder(0, domeCZ, h-0.03, h+0.04, domeR*0.09, domeR*0.07, 8)

	// Arched tunnel entrance vestibule projecting toward +Z.
	tunW := domeR * 0.72
	tunH := domeH * 0.54
	tunZ0 := domeCZ + domeR*0.76
	tunZ1 := domeCZ + domeR + d*0.28
	tunRings := 4
	archSegs := 7
	ringLen := (tunZ1 - tunZ0) / float64(tunRings)
	archT := wallT * 0.85
	archR := tunW * 0.5
	archCenterY := tunH * 0.42

	for ri := range tunRings {
		z0 := tunZ0 + float64(ri)*ringLen + 0.01
		z1 := tunZ0 + float64(ri+1)*ringLen - 0.01
		// Left and right lower tunnel side walls.
		ab.packedSnow.AddBox(-archR-archT, -archR, 0.04, archCenterY, z0, z1)
		ab.packedSnow.AddBox(archR, archR+archT, 0.04, archCenterY, z0, z1)

		// Barrel-vault arch blocks over the tunnel.
		for si := range archSegs {
			a0 := math.Pi * float64(si) / float64(archSegs)
			a1 := math.Pi * float64(si+1) / float64(archSegs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)
			rIn := archR
			rOut := archR + archT + rng.RangeF(-0.01, 0.015)

			// 8 corners of the arch voussoir block.
			pIn0F := [3]float64{rIn * c0, archCenterY + rIn*s0, z1}
			pOut0F := [3]float64{rOut * c0, archCenterY + rOut*s0, z1}
			pIn1F := [3]float64{rIn * c1, archCenterY + rIn*s1, z1}
			pOut1F := [3]float64{rOut * c1, archCenterY + rOut*s1, z1}

			pIn0B := [3]float64{rIn * c0, archCenterY + rIn*s0, z0}
			pOut0B := [3]float64{rOut * c0, archCenterY + rOut*s0, z0}
			pIn1B := [3]float64{rIn * c1, archCenterY + rIn*s1, z0}
			pOut1B := [3]float64{rOut * c1, archCenterY + rOut*s1, z0}

			target := &ab.packedSnow
			if ri == tunRings-1 && si == archSegs/2 {
				target = &ab.glacialIce
			}
			target.AddQuadFlat(pOut0F, pOut1F, pOut1B, pOut0B)
			target.AddQuadFlat(pIn1F, pIn0F, pIn0B, pIn1B)
			target.AddQuadFlat(pIn0F, pOut0F, pOut1F, pIn1F)
			target.AddQuadFlat(pOut0B, pIn0B, pIn1B, pOut1B)
			target.AddQuadFlat(pIn0B, pOut0B, pOut0F, pIn0F)
			target.AddQuadFlat(pOut1B, pIn1B, pIn1F, pOut1F)
		}
	}

	// Warm glowing interior doorway recessed inside the tunnel entrance.
	glowZ := tunZ0 + (tunZ1-tunZ0)*0.22
	ab.warmGlow.AddBox(-archR*0.92, archR*0.92, 0.08, archCenterY+archR*0.78, glowZ-0.08, glowZ+0.04)
	// Threshold snow/ice step at tunnel mouth.
	ab.glacialIce.AddBox(-archR-archT*0.6, archR+archT*0.6, 0, 0.10, tunZ1-0.08, tunZ1+0.18)

	// Snowdrift skirt wrapping around the dome and vestibule, scaled by snow (0..1).
	if snow > 0.01 {
		driftCount := 9
		for i := range driftCount {
			ang := 2*math.Pi*float64(i)/float64(driftCount) + rng.RangeF(-0.18, 0.18)
			// Keep clear of the front tunnel entrance mouth.
			diff := math.Atan2(math.Sin(ang-math.Pi*0.5), math.Cos(ang-math.Pi*0.5))
			if math.Abs(diff) < 0.45 {
				continue
			}
			dist := domeR * (0.94 + 0.14*snow)
			dx := dist * math.Cos(ang)
			dz := domeCZ + dist*math.Sin(ang)
			rx := domeR * rng.RangeF(0.28, 0.46) * (0.55 + 0.45*snow)
			ry := (0.14 + 0.42*snow) * rng.RangeF(0.75, 1.25)
			rz := domeR * rng.RangeF(0.26, 0.44) * (0.55 + 0.45*snow)
			ab.packedSnow.addSnowMound(dx, 0, dz, rx, ry, rz, 4, 8)
		}
		// Side drifts hugging the vestibule tunnel walls.
		ab.packedSnow.addSnowMound(-archR-archT-0.18, 0, 0.5*(tunZ0+tunZ1), 0.36+0.28*snow, 0.16+0.34*snow, (tunZ1-tunZ0)*0.52, 4, 8)
		ab.packedSnow.addSnowMound(archR+archT+0.18, 0, 0.5*(tunZ0+tunZ1), 0.36+0.28*snow, 0.16+0.34*snow, (tunZ1-tunZ0)*0.52, 4, 8)
	}
}

// ============================================================================
// Preset 2: iceberg (faceted glacial cleavage planes, snow shelves, waterline)
// ============================================================================

func arcBuildIceberg(ab *arcBuilders, w, d, h, snow float64, rng *arcRNG) {
	// Broad submerged/waterline glacial skirt resting at Y = 0.
	skirtSides := 11
	skirtH := h * 0.20
	botRing := make([][3]float64, skirtSides)
	topRing := make([][3]float64, skirtSides)
	for i := range skirtSides {
		ang := 2*math.Pi*float64(i)/float64(skirtSides) + rng.RangeF(-0.10, 0.10)
		rad := rng.RangeF(0.82, 1.06)
		rx := w * 0.5 * rad
		rz := d * 0.5 * rad
		botRing[i] = [3]float64{rx * math.Cos(ang), 0, rz * math.Sin(ang)}
		topRing[i] = [3]float64{rx * 0.84 * math.Cos(ang), skirtH * rng.RangeF(0.78, 1.22), rz * 0.84 * math.Sin(ang)}
	}
	cBot := [3]float64{0, 0, 0}
	cTop := [3]float64{0, skirtH, 0}
	for i := range skirtSides {
		j := (i + 1) % skirtSides
		ab.deepIce.AddQuadFlat(botRing[j], botRing[i], topRing[i], topRing[j])
		ab.deepIce.AddTri(cBot, botRing[i], botRing[j], [3]float64{0, -1, 0})
		ab.deepIce.AddTriFlat(cTop, topRing[j], topRing[i])
	}

	// Helper to emit a dramatic faceted glacial spire with cleavage planes.
	addIcePeak := func(cx, cz, yBase, peakH, rx, rz float64, sides int, target *arcMeshBuilder) {
		midY := yBase + peakH*rng.RangeF(0.42, 0.58)
		upperY := yBase + peakH*rng.RangeF(0.78, 0.88)
		r0 := make([][3]float64, sides)
		r1 := make([][3]float64, sides)
		r2 := make([][3]float64, sides)
		for i := range sides {
			ang := 2*math.Pi*float64(i)/float64(sides) + rng.RangeF(-0.14, 0.14)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad0 := rng.RangeF(0.84, 1.16)
			rad1 := rad0 * rng.RangeF(0.62, 0.82)
			rad2 := rad1 * rng.RangeF(0.36, 0.56)
			r0[i] = [3]float64{cx + rx*rad0*ca, yBase, cz + rz*rad0*sa}
			r1[i] = [3]float64{cx + rx*rad1*ca, midY + rng.RangeF(-0.12, 0.16)*peakH, cz + rz*rad1*sa}
			r2[i] = [3]float64{cx + rx*rad2*ca, upperY + rng.RangeF(-0.08, 0.10)*peakH, cz + rz*rad2*sa}
		}
		apex := [3]float64{cx + rng.RangeF(-0.16, 0.16)*rx, yBase + peakH, cz + rng.RangeF(-0.16, 0.16)*rz}
		cBase := [3]float64{cx, yBase, cz}
		for i := range sides {
			j := (i + 1) % sides
			target.AddQuadFlat(r0[j], r0[i], r1[i], r1[j])
			target.AddQuadFlat(r1[j], r1[i], r2[i], r2[j])
			target.AddTriFlat(r2[j], r2[i], apex)
			target.AddTri(cBase, r0[i], r0[j], [3]float64{0, -1, 0})
		}
	}

	// Primary towering turquoise-blue glacial peak.
	addIcePeak(-w*0.08, -d*0.06, skirtH*0.65, h-skirtH*0.65, w*0.34, d*0.32, 7, &ab.glacialIce)
	// Secondary flanking cleavage ridge.
	addIcePeak(w*0.22, d*0.10, skirtH*0.55, (h-skirtH*0.55)*0.72, w*0.24, d*0.26, 6, &ab.glacialIce)
	// Back-left deep-ice buttress.
	addIcePeak(-w*0.24, d*0.14, skirtH*0.45, (h-skirtH*0.45)*0.56, w*0.20, d*0.20, 6, &ab.deepIce)
	// Sharp crystalline cleavage shard jutting forward.
	ab.glacialIce.addCrystalSpike(
		[3]float64{w * 0.06, skirtH * 0.7, d * 0.22},
		[3]float64{0.18, 0.92, 0.34},
		h*0.48, w*0.13, w*0.08, 5, rng.RangeF(0, math.Pi),
	)

	// Embedded glacial moraine rock inclusions along the waterline shelf.
	ab.frostRock.addFacetedRock(-w*0.28, skirtH*0.55, -d*0.18, w*0.11, skirtH*0.55, d*0.10, rng)
	ab.frostRock.addFacetedRock(w*0.26, skirtH*0.48, d*0.22, w*0.09, skirtH*0.46, d*0.08, rng)

	// Snow-dusted top shelves and saddle drifts scaled by snow (0..1).
	if snow > 0.01 {
		shelfH := (0.14 + 0.38*snow) * (h / 4.6)
		ab.packedSnow.addSnowMound(w*0.14, skirtH*0.92, d*0.08, w*0.22*(0.65+0.35*snow), shelfH, d*0.20*(0.65+0.35*snow), 3, 7)
		ab.packedSnow.addSnowMound(-w*0.18, skirtH*0.96, d*0.14, w*0.18*(0.65+0.35*snow), shelfH*0.85, d*0.16*(0.65+0.35*snow), 3, 7)
		ab.packedSnow.addSnowMound(0.0, skirtH*0.88, -d*0.18, w*0.20*(0.65+0.35*snow), shelfH*0.75, d*0.15*(0.65+0.35*snow), 3, 6)
	}
}

// ============================================================================
// Preset 3: glacier-arch (carved blue-ice archway, icicle teeth, snow abutments)
// ============================================================================

func arcBuildGlacierArch(ab *arcBuilders, w, d, h, snow float64, rng *arcRNG) {
	halfSpan := w * 0.36
	archCrownY := h * 0.86
	archThickY := h * 0.24
	archDepth := d * 0.62

	// Rocky permafrost footings and deep-ice lower piers at left (-X) and right (+X).
	for _, side := range []float64{-1, 1} {
		px := side * (halfSpan + w*0.06)
		ab.frostRock.addFacetedRock(px, h*0.14, 0, w*0.16, h*0.18, d*0.36, rng)
		ab.deepIce.AddCylinder(px, 0, 0, h*0.34, w*0.18, w*0.14, 7)
		// Snow-covered abutment drifts hugging each pier.
		if snow > 0.01 {
			ab.packedSnow.addSnowMound(px+side*w*0.05, 0, d*0.14, w*0.18*(0.6+0.4*snow), (0.28+0.55*snow)*(h/4.4), d*0.30*(0.6+0.4*snow), 4, 8)
			ab.packedSnow.addSnowMound(px+side*w*0.04, 0, -d*0.16, w*0.16*(0.6+0.4*snow), (0.24+0.46*snow)*(h/4.4), d*0.26*(0.6+0.4*snow), 4, 8)
		}
	}

	// Curved faceted blue-ice arch segments spanning from left pier to right pier.
	segs := 14
	profileSides := 6
	rings := make([][][3]float64, segs+1)
	for i := range segs + 1 {
		t := float64(i) / float64(segs)
		ang := math.Pi * (1.0 - t) // pi (left) -> 0 (right)
		cx := (halfSpan + w*0.04) * math.Cos(ang)
		cy := 0.20 + (archCrownY-0.20)*math.Sin(ang)

		// Tangent along arch curve.
		tx := -(halfSpan + w*0.04) * math.Sin(ang)
		ty := (archCrownY - 0.20) * math.Cos(ang)
		tang := arcNormalize3([3]float64{tx, ty, 0})
		normIn := [3]float64{-tang[1], tang[0], 0} // points radially outward from arch center

		// Slightly thicker at the springings, sculpted narrower at the crown.
		taper := 1.0 - 0.26*math.Sin(ang)
		radN := archThickY * 0.56 * taper
		radZ := archDepth * 0.50 * (0.82 + 0.18*math.Cos(ang)*math.Cos(ang))

		ring := make([][3]float64, profileSides)
		for j := range profileSides {
			pa := 2 * math.Pi * float64(j) / float64(profileSides)
			jit := rng.RangeF(0.88, 1.12)
			rn := radN * math.Cos(pa) * jit
			rz := radZ * math.Sin(pa) * jit
			ring[j] = [3]float64{
				cx + normIn[0]*rn,
				max(0.0, cy+normIn[1]*rn),
				rz,
			}
		}
		rings[i] = ring
	}

	for i := range segs {
		target := &ab.glacialIce
		if i < 2 || i >= segs-2 {
			target = &ab.deepIce
		}
		for j := range profileSides {
			jn := (j + 1) % profileSides
			target.AddQuadFlat(rings[i][j], rings[i+1][j], rings[i+1][jn], rings[i][jn])
		}
	}
	// Close the arch underneath, where it stands in the piers.
	for _, foot := range []struct {
		ring [][3]float64
		step int
	}{{rings[0], 1}, {rings[segs], profileSides - 1}} {
		var center [3]float64
		for _, p := range foot.ring {
			center = arcAdd3(center, arcScale3(p, 1.0/float64(profileSides)))
		}
		for j := range profileSides {
			ab.deepIce.AddTriFlat(center, foot.ring[j], foot.ring[(j+foot.step)%profileSides])
		}
	}

	// Snow blanket draped along the upper arch crest, scaled by snow (0..1).
	if snow > 0.01 {
		for i := 2; i <= segs-2; i++ {
			t := float64(i) / float64(segs)
			ang := math.Pi * (1.0 - t)
			cx := (halfSpan + w*0.04) * math.Cos(ang)
			cy := 0.20 + (archCrownY-0.20)*math.Sin(ang) + archThickY*0.42
			ab.packedSnow.addSnowMound(cx, cy-0.06, rng.RangeF(-0.08, 0.08)*d, w*0.085, (0.10+0.26*snow)*(h/4.4), archDepth*0.44*(0.65+0.35*snow), 3, 6)
		}
	}

	// Hanging icicle teeth suspended from the arch underside.
	icicleCount := 11
	for i := range icicleCount {
		t := 0.16 + 0.68*float64(i)/float64(icicleCount-1)
		ang := math.Pi * (1.0 - t)
		cx := (halfSpan + w*0.04) * math.Cos(ang)
		cy := 0.20 + (archCrownY-0.20)*math.Sin(ang) - archThickY*0.36
		cz := rng.RangeF(-archDepth*0.28, archDepth*0.28)
		icLen := h * rng.RangeF(0.11, 0.24) * (0.7 + 0.3*math.Sin(ang))
		icRad := w * rng.RangeF(0.016, 0.028)
		target := &ab.glacialIce
		if i%3 == 0 {
			target = &ab.deepIce
		}
		target.addCrystalSpike(
			[3]float64{cx, cy + 0.06, cz},
			[3]float64{rng.RangeF(-0.04, 0.04), -1, rng.RangeF(-0.04, 0.04)},
			icLen, icRad, icRad*0.42, 5, rng.RangeF(0, math.Pi),
		)
	}
}

// ============================================================================
// Preset 4: polar-cabin (steel-stilt arctic research station module)
// ============================================================================

func arcBuildPolarCabin(ab *arcBuilders, w, d, h, snow float64, rng *arcRNG) {
	stiltH := h * 0.24
	bodyW := w * 0.84
	bodyD := d * 0.72
	bodyH := h * 0.50
	bodyCZ := -d * 0.08
	floorY := stiltH
	roofBaseY := floorY + bodyH
	roofPeakY := roofBaseY + h*0.14

	// 1. Elevated steel stilts with footing pads and diagonal cross-bracing.
	stiltXs := []float64{-bodyW * 0.42, 0, bodyW * 0.42}
	stiltZs := []float64{bodyCZ - bodyD*0.38, bodyCZ + bodyD*0.38}
	stiltR := max(0.065, min(w, d)*0.020)
	for _, sx := range stiltXs {
		for _, sz := range stiltZs {
			ab.darkSteel.AddCylinder(sx, sz, 0, floorY+0.08, stiltR, stiltR, 8)
			ab.darkSteel.AddBox(sx-stiltR*2.2, sx+stiltR*2.2, 0, 0.06, sz-stiltR*2.2, sz+stiltR*2.2)
		}
	}
	// Under-chassis steel frame girders.
	ab.darkSteel.AddBox(-bodyW*0.48, bodyW*0.48, floorY-0.12, floorY, bodyCZ-bodyD*0.46, bodyCZ+bodyD*0.46)
	// Diagonal cross-braces between front and back stilt bays.
	for i := range len(stiltXs) - 1 {
		x0, x1 := stiltXs[i], stiltXs[i+1]
		for _, sz := range stiltZs {
			ab.darkSteel.AddBeam([3]float64{x0, 0.08, sz}, [3]float64{x1, floorY - 0.08, sz}, [3]float64{0, 0, 1}, 0.045, 0.045)
			ab.darkSteel.AddBeam([3]float64{x1, 0.08, sz}, [3]float64{x0, floorY - 0.08, sz}, [3]float64{0, 0, 1}, 0.045, 0.045)
		}
	}

	// 2. Insulated orange/red expedition hull module with structural steel ribs.
	hx, hz := bodyW*0.5, bodyD*0.5
	ab.hullPaint.AddBox(-hx, hx, floorY, roofBaseY, bodyCZ-hz, bodyCZ+hz)

	// Structural vertical steel ribs around the cabin perimeter.
	ribW := 0.09
	for _, rx := range []float64{-hx, -hx * 0.34, hx * 0.34, hx} {
		ab.darkSteel.AddBox(rx-ribW*0.5, rx+ribW*0.5, floorY-0.02, roofBaseY+0.02, bodyCZ-hz-0.04, bodyCZ+hz+0.04)
	}
	// Horizontal base & eave trim bands.
	ab.darkSteel.AddBox(-hx-0.05, hx+0.05, floorY, floorY+0.12, bodyCZ-hz-0.05, bodyCZ+hz+0.05)
	ab.darkSteel.AddBox(-hx-0.05, hx+0.05, roofBaseY-0.10, roofBaseY+0.04, bodyCZ-hz-0.05, bodyCZ+hz+0.05)

	// 3. Sloped snow-shedding roof (sloping higher at front +Z, shedding toward back -Z).
	ovX := hx + 0.24
	ovZ0 := bodyCZ - hz - 0.22
	ovZ1 := bodyCZ + hz + 0.24
	roofBackY := roofBaseY + 0.08
	roofFrontY := roofPeakY
	roofT := 0.14

	// Construct sloped roof slab as a closed wedge-prism.
	rB0 := [3]float64{-ovX, roofBackY, ovZ0}
	rB1 := [3]float64{ovX, roofBackY, ovZ0}
	rF1 := [3]float64{ovX, roofFrontY, ovZ1}
	rF0 := [3]float64{-ovX, roofFrontY, ovZ1}
	tB0 := [3]float64{-ovX, roofBackY + roofT, ovZ0}
	tB1 := [3]float64{ovX, roofBackY + roofT, ovZ0}
	tF1 := [3]float64{ovX, roofFrontY + roofT, ovZ1}
	tF0 := [3]float64{-ovX, roofFrontY + roofT, ovZ1}

	ab.darkSteel.AddQuadFlat(tF0, tF1, tB1, tB0)
	ab.darkSteel.AddQuadFlat(rB0, rB1, rF1, rF0)
	ab.darkSteel.AddQuadFlat(rF0, rF1, tF1, tF0)
	ab.darkSteel.AddQuadFlat(rB1, rB0, tB0, tB1)
	ab.darkSteel.AddQuadFlat(rF1, rB1, tB1, tF1)
	ab.darkSteel.AddQuadFlat(rB0, rF0, tF0, tB0)

	// Fill gable side walls between roofBaseY and sloped roof underside.
	ab.hullPaint.AddTriFlat([3]float64{-hx, roofBaseY, bodyCZ - hz}, [3]float64{-hx, roofBaseY, bodyCZ + hz}, [3]float64{-hx, roofFrontY, bodyCZ + hz})
	ab.hullPaint.AddTriFlat([3]float64{hx, roofBaseY, bodyCZ + hz}, [3]float64{hx, roofBaseY, bodyCZ - hz}, [3]float64{hx, roofFrontY, bodyCZ + hz})
	ab.hullPaint.AddQuadFlat(
		[3]float64{-hx, roofBaseY, bodyCZ + hz},
		[3]float64{hx, roofBaseY, bodyCZ + hz},
		[3]float64{hx, roofFrontY, bodyCZ + hz},
		[3]float64{-hx, roofFrontY, bodyCZ + hz},
	)

	// Sloped snow cap atop roof scaled by snow (0..1).
	if snow > 0.01 {
		sT := 0.05 + 0.24*snow
		sB0 := [3]float64{-ovX + 0.04, roofBackY + roofT + sT*0.7, ovZ0 + 0.04}
		sB1 := [3]float64{ovX - 0.04, roofBackY + roofT + sT*0.7, ovZ0 + 0.04}
		sF1 := [3]float64{ovX - 0.04, roofFrontY + roofT + sT, ovZ1 - 0.04}
		sF0 := [3]float64{-ovX + 0.04, roofFrontY + roofT + sT, ovZ1 - 0.04}
		ab.packedSnow.AddQuadFlat(sF0, sF1, sB1, sB0)
		ab.packedSnow.AddQuadFlat(tF0, tF1, sF1, sF0)
		ab.packedSnow.AddQuadFlat(tB1, tB0, sB0, sB1)
		ab.packedSnow.AddQuadFlat(tF1, tB1, sB1, sF1)
		ab.packedSnow.AddQuadFlat(tB0, tF0, sF0, sB0)
	}

	// 4. Recessed warm glowing windows on front, left, and right walls.
	winY0 := floorY + bodyH*0.32
	winY1 := floorY + bodyH*0.76
	// Front windows (left and right of center airlock door).
	for _, wx := range []float64{-hx * 0.64, hx * 0.64} {
		ww := bodyW * 0.19
		ab.darkSteel.AddBox(wx-ww*0.5-0.06, wx+ww*0.5+0.06, winY0-0.06, winY1+0.06, bodyCZ+hz, bodyCZ+hz+0.08)
		ab.warmGlow.AddBox(wx-ww*0.5, wx+ww*0.5, winY0, winY1, bodyCZ+hz+0.04, bodyCZ+hz+0.09)
	}
	// Side observation windows.
	sideW := bodyD * 0.34
	for _, side := range []float64{-1, 1} {
		xOut := side * hx
		ab.darkSteel.AddBox(xOut-0.06, xOut+0.06, winY0-0.06, winY1+0.06, bodyCZ-sideW*0.5-0.06, bodyCZ+sideW*0.5+0.06)
		ab.warmGlow.AddBox(xOut+side*0.02, xOut+side*0.08, winY0, winY1, bodyCZ-sideW*0.5, bodyCZ+sideW*0.5)
	}

	// 5. Front airlock door, elevated landing platform, and entry stairs down to Y = 0.
	doorW := bodyW * 0.22
	doorH := bodyH * 0.80
	ab.darkSteel.AddBox(-doorW*0.5-0.08, doorW*0.5+0.08, floorY, floorY+doorH+0.08, bodyCZ+hz, bodyCZ+hz+0.12)
	ab.hullPaint.AddBox(-doorW*0.5, doorW*0.5, floorY+0.04, floorY+doorH, bodyCZ+hz+0.06, bodyCZ+hz+0.13)
	// Porthole window on airlock door.
	ab.warmGlow.AddBox(-doorW*0.24, doorW*0.24, floorY+doorH*0.56, floorY+doorH*0.82, bodyCZ+hz+0.11, bodyCZ+hz+0.15)

	// Entry landing deck & stairs.
	landZ0 := bodyCZ + hz
	landZ1 := landZ0 + d*0.18
	stairW := doorW * 1.25
	ab.darkSteel.AddBox(-stairW*0.55, stairW*0.55, floorY-0.08, floorY, landZ0, landZ1)
	ab.darkSteel.AddCylinder(-stairW*0.48, landZ1-0.06, 0, floorY, 0.04, 0.04, 6)
	ab.darkSteel.AddCylinder(stairW*0.48, landZ1-0.06, 0, floorY, 0.04, 0.04, 6)

	stairZEnd := landZ1 + d*0.24
	steps := 5
	for si := range steps {
		t := float64(si+1) / float64(steps+1)
		sy := floorY * (1.0 - t)
		sz := landZ1 + (stairZEnd-landZ1)*t
		ab.expeditionWood.AddBox(-stairW*0.46, stairW*0.46, sy-0.04, sy+0.02, sz-0.09, sz+0.09)
	}
	// Stair stringers and handrails.
	for _, side := range []float64{-1, 1} {
		rx := side * stairW * 0.50
		ab.darkSteel.AddBeam([3]float64{rx, floorY - 0.04, landZ1}, [3]float64{rx, 0.04, stairZEnd}, [3]float64{0, 1, 0}, 0.05, 0.08)
		ab.darkSteel.AddBeam([3]float64{rx, floorY + 0.72, landZ0}, [3]float64{rx, floorY + 0.72, landZ1}, [3]float64{0, 1, 0}, 0.035, 0.035)
		ab.darkSteel.AddBeam([3]float64{rx, floorY + 0.72, landZ1}, [3]float64{rx, 0.72, stairZEnd}, [3]float64{0, 1, 0}, 0.035, 0.035)
		ab.darkSteel.AddCylinder(rx, landZ1, floorY, floorY+0.74, 0.025, 0.025, 6)
		ab.darkSteel.AddCylinder(rx, stairZEnd, 0, 0.74, 0.025, 0.025, 6)
	}

	// 6. Roof comms antenna mast, dish, dipole crossbars, and glowing beacon.
	mastX := -hx * 0.56
	mastZ := bodyCZ - hz*0.22
	mastBaseY := roofBaseY + (roofFrontY-roofBaseY)*((mastZ-ovZ0)/(ovZ1-ovZ0)) + roofT
	mastTopY := h
	ab.darkSteel.AddCylinder(mastX, mastZ, mastBaseY-0.04, mastTopY-0.10, 0.045, 0.028, 8)
	// Cross dipole rods.
	ab.darkSteel.AddBeam([3]float64{mastX - 0.42, mastTopY - 0.34, mastZ}, [3]float64{mastX + 0.42, mastTopY - 0.34, mastZ}, [3]float64{0, 1, 0}, 0.024, 0.024)
	ab.darkSteel.AddBeam([3]float64{mastX, mastTopY - 0.48, mastZ - 0.32}, [3]float64{mastX, mastTopY - 0.48, mastZ + 0.32}, [3]float64{0, 1, 0}, 0.024, 0.024)
	// Angled comms dish.
	dishCenter := [3]float64{mastX + 0.16, mastBaseY + (mastTopY-mastBaseY)*0.52, mastZ + 0.14}
	ab.darkSteel.AddTube(
		[3]float64{mastX, dishCenter[1], mastZ},
		dishCenter, 0.03, 0.03, 6,
	)
	ab.packedSnow.AddTube(
		dishCenter,
		arcAdd3(dishCenter, [3]float64{0.10, 0.08, 0.12}),
		0.08, 0.34, 10,
	)
	// Glowing comms beacon tip.
	ab.auroraGlow.AddEllipsoid(mastX, mastTopY-0.05, mastZ, 0.065, 0.065, 0.065, 5, 8)

	// 7. Ground snowdrifts around stilts, scaled by snow.
	if snow > 0.01 {
		ab.packedSnow.addSnowMound(-hx*0.85, 0, bodyCZ-hz*0.45, 0.55+0.35*snow, 0.12+0.26*snow, 0.65+0.35*snow, 3, 7)
		ab.packedSnow.addSnowMound(hx*0.82, 0, bodyCZ+hz*0.15, 0.48+0.32*snow, 0.10+0.22*snow, 0.58+0.32*snow, 3, 7)
		_ = rng.NextF()
	}
}

// ============================================================================
// Preset 5: dog-sled (wooden runners, slat deck, handlebar, cargo packs, rope)
// ============================================================================

func arcBuildDogSled(ab *arcBuilders, w, d, h, snow float64, rng *arcRNG) {
	halfTrack := w * 0.38
	runnerW := max(0.05, w*0.052)
	runnerH := max(0.04, h*0.042)
	zRear := -d * 0.50
	zFlatFront := d * 0.22
	zBowTip := d * 0.50
	deckY := h * 0.24
	railTopY := h * 0.56
	handleY := h * 0.96

	// 1. Pair of curved wooden runners with steel underside shoes.
	for _, side := range []float64{-1, 1} {
		rx := side * halfTrack
		// Steel shoe strip resting flush on Y = 0.
		ab.darkSteel.AddBox(rx-runnerW*0.48, rx+runnerW*0.48, 0, 0.014, zRear, zFlatFront)
		// Main flat wooden runner.
		ab.expeditionWood.AddBox(rx-runnerW*0.5, rx+runnerW*0.5, 0.014, runnerH+0.014, zRear, zFlatFront)

		// Upturned curved front bow segments rising from zFlatFront to zBowTip.
		bowSegs := 6
		prev := [3]float64{rx, runnerH*0.5 + 0.014, zFlatFront}
		for bi := 1; bi <= bowSegs; bi++ {
			t := float64(bi) / float64(bowSegs)
			nz := zFlatFront + (zBowTip-zFlatFront)*math.Sin(t*math.Pi*0.52)
			ny := runnerH*0.5 + 0.014 + (railTopY-runnerH)*math.Pow(t, 1.75)
			curr := [3]float64{rx, ny, nz}
			ab.expeditionWood.AddBeam(prev, curr, [3]float64{1, 0, 0}, runnerH, runnerW)
			prev = curr
		}
	}

	// Front brushbow crossbar joining the two upturned runner tips.
	ab.expeditionWood.AddBeam(
		[3]float64{-halfTrack, railTopY, zBowTip * 0.96},
		[3]float64{halfTrack, railTopY, zBowTip * 0.96},
		[3]float64{0, 1, 0}, 0.045, 0.045,
	)

	// 2. Vertical stanchions, cross-benches, side rails, and lashed slat deck.
	stanchionCount := 5
	zDeckStart := zRear + d*0.14
	zDeckEnd := zFlatFront - d*0.02
	for i := range stanchionCount {
		t := float64(i) / float64(stanchionCount-1)
		sz := zDeckStart + (zDeckEnd-zDeckStart)*t
		for _, side := range []float64{-1, 1} {
			rx := side * halfTrack
			ab.expeditionWood.AddBox(rx-0.028, rx+0.028, runnerH, railTopY, sz-0.028, sz+0.028)
		}
		// Transverse deck support bench.
		ab.expeditionWood.AddBox(-halfTrack-0.02, halfTrack+0.02, deckY-0.035, deckY, sz-0.032, sz+0.032)
	}

	// Longitudinal top side rails running from rear handlebar stanchions to front brushbow.
	for _, side := range []float64{-1, 1} {
		rx := side * halfTrack
		ab.expeditionWood.AddBeam(
			[3]float64{rx, railTopY, zDeckStart},
			[3]float64{rx, railTopY, zBowTip * 0.96},
			[3]float64{0, 1, 0}, 0.042, 0.042,
		)
	}

	// Lashed longitudinal slat deck planks.
	slatCount := 5
	slatSpan := halfTrack * 1.72
	for i := range slatCount {
		t := -0.5 + float64(i)/float64(slatCount-1)
		sx := t * slatSpan
		ab.expeditionWood.AddBox(sx-0.045, sx+0.045, deckY, deckY+0.026, zDeckStart-0.04, zDeckEnd+0.12)
	}

	// 3. Push handlebar uprights & crossbar at rear.
	for _, side := range []float64{-1, 1} {
		rx := side * halfTrack
		ab.expeditionWood.AddBeam(
			[3]float64{rx, deckY, zDeckStart},
			[3]float64{rx, handleY, zRear + d*0.05},
			[3]float64{1, 0, 0}, 0.042, 0.042,
		)
	}
	ab.expeditionWood.AddBeam(
		[3]float64{-halfTrack - 0.04, handleY, zRear + d*0.05},
		[3]float64{halfTrack + 0.04, handleY, zRear + d*0.05},
		[3]float64{0, 1, 0}, 0.044, 0.044,
	)
	// Steel snow-brake bar between rear runners.
	ab.darkSteel.AddBox(-halfTrack*0.7, halfTrack*0.7, 0.05, 0.09, zRear+0.04, zRear+0.10)

	// 4. Canvas cargo packs lashed onto the slat deck + straps.
	cargoY := deckY + 0.026
	// Main rear expedition cargo bundle.
	ab.canvasPack.AddEllipsoid(0, cargoY+h*0.18, zDeckStart+(zDeckEnd-zDeckStart)*0.34, halfTrack*0.86, h*0.20, (zDeckEnd-zDeckStart)*0.34, 6, 10)
	// Secondary forward supply pack.
	ab.canvasPack.AddEllipsoid(rng.RangeF(-0.04, 0.04), cargoY+h*0.14, zDeckStart+(zDeckEnd-zDeckStart)*0.76, halfTrack*0.74, h*0.15, (zDeckEnd-zDeckStart)*0.22, 6, 10)
	// High-vis expedition lashing straps & supply crate accent.
	for _, lz := range []float64{zDeckStart + (zDeckEnd-zDeckStart)*0.24, zDeckStart + (zDeckEnd-zDeckStart)*0.46, zDeckStart + (zDeckEnd-zDeckStart)*0.74} {
		ab.hullPaint.AddBox(-halfTrack*0.92, halfTrack*0.92, cargoY+0.02, cargoY+h*0.34, lz-0.028, lz+0.028)
	}

	// 5. Coiled expedition rope ring resting at the front of the deck.
	ropeCZ := zDeckEnd + 0.14
	ropeCY := deckY + 0.06
	ropeR := halfTrack * 0.44
	ropeSegs := 12
	for i := range ropeSegs {
		a0 := 2 * math.Pi * float64(i) / float64(ropeSegs)
		a1 := 2 * math.Pi * float64(i+1) / float64(ropeSegs)
		p0 := [3]float64{ropeR * math.Cos(a0), ropeCY, ropeCZ + ropeR*math.Sin(a0)}
		p1 := [3]float64{ropeR * math.Cos(a1), ropeCY, ropeCZ + ropeR*math.Sin(a1)}
		ab.canvasPack.AddTube(p0, p1, 0.032, 0.032, 6)
	}

	// Small warm brass/amber expedition lantern clipped to rear upright.
	ab.darkSteel.AddCylinder(halfTrack+0.06, zDeckStart, railTopY-0.08, railTopY+0.12, 0.048, 0.042, 8)
	ab.warmGlow.AddCylinder(halfTrack+0.06, zDeckStart, railTopY-0.04, railTopY+0.08, 0.052, 0.052, 8)

	// Optional snow dusting on cargo pack top and bow, scaled by snow.
	if snow > 0.05 {
		ab.packedSnow.addSnowMound(0, cargoY+h*0.30, zDeckStart+(zDeckEnd-zDeckStart)*0.34, halfTrack*0.62*snow, 0.04+0.08*snow, (zDeckEnd-zDeckStart)*0.24*snow, 3, 7)
	}
}

// ============================================================================
// Preset 6: snow-pine (boreal evergreen spruce with drooping snowy bough skirts)
// ============================================================================

func arcBuildSnowPine(ab *arcBuilders, w, d, h, snow float64, rng *arcRNG) {
	baseR := min(w, d) * 0.5
	trunkRBot := max(0.11, baseR*0.14)
	trunkRTop := max(0.03, trunkRBot*0.26)

	// Dark bark trunk with root flare resting at Y = 0.
	ab.spruceBark.AddCylinder(0, 0, 0, h*0.12, trunkRBot*1.45, trunkRBot, 8)
	ab.spruceBark.AddCylinder(0, 0, h*0.10, h*0.92, trunkRBot, trunkRTop, 8)

	// Helper to emit a scalloped drooping evergreen bough skirt & matching snow blanket.
	addBoughTier := func(yBot, yTop, rOuter, rInner float64, lobes int, twist float64) {
		pts := lobes * 2
		botRing := make([][3]float64, pts)
		topRing := make([][3]float64, pts)
		for i := range pts {
			ang := twist + 2*math.Pi*float64(i)/float64(pts)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := rOuter
			droop := -0.08 * (yTop - yBot)
			if i%2 == 1 {
				rad = rOuter * 0.72
				droop = 0.04 * (yTop - yBot)
			}
			rad *= rng.RangeF(0.92, 1.08)
			botRing[i] = [3]float64{rad * ca, yBot + droop, rad * sa}
			topRing[i] = [3]float64{rInner * ca, yTop, rInner * sa}
		}
		cBot := [3]float64{0, yBot + (yTop-yBot)*0.18, 0}
		for i := range pts {
			j := (i + 1) % pts
			ab.spruceNeedles.AddQuadFlat(botRing[j], botRing[i], topRing[i], topRing[j])
			ab.spruceNeedles.AddTriFlat(cBot, botRing[i], botRing[j])
		}
		// Flat top of a tier, which a tier above covers and the spire tip leaves open.
		addTop := func(b *arcMeshBuilder, ring [][3]float64) {
			for i := 1; i < pts-1; i++ {
				b.AddTriFlat(ring[0], ring[i+1], ring[i])
			}
		}
		addTop(&ab.spruceNeedles, topRing)

		// Heavy snow blanket perched on the upper surface of the drooping boughs.
		if snow > 0.01 {
			snowT := (0.04 + 0.14*snow) * (h / 5.2)
			sBot := make([][3]float64, pts)
			sTop := make([][3]float64, pts)
			sFoot := make([][3]float64, pts)
			sScale := 0.80 + 0.22*snow
			for i := range pts {
				// The rim of the snow comes down on the boughs right below it, a little into them, so that their tips stay green; thick snow reaches over the tips and curls in to them.
				tip := math.Hypot(botRing[i][0], botRing[i][2])
				in := max(0, (1-sScale)/(1-rInner/tip))
				sFoot[i] = arcAdd3(botRing[i], arcScale3(arcSub3(topRing[i], botRing[i]), in))
				if in > 0 {
					sFoot[i][1] -= snowT * 0.2
				}
				sBot[i] = [3]float64{botRing[i][0] * sScale, botRing[i][1] + snowT*0.72, botRing[i][2] * sScale}
				sTop[i] = [3]float64{topRing[i][0] * 1.05, topRing[i][1] + snowT, topRing[i][2] * 1.05}
			}
			for i := range pts {
				j := (i + 1) % pts
				ab.packedSnow.AddQuadFlat(sBot[j], sBot[i], sTop[i], sTop[j])
				ab.packedSnow.AddQuadFlat(sFoot[j], sFoot[i], sBot[i], sBot[j])
			}
			addTop(&ab.packedSnow, sTop)
		}
	}

	// 6 stacked tiers tapering to the spire tip.
	tiers := 6
	startY := h * 0.18
	spanH := h - startY
	for ti := range tiers {
		f0 := float64(ti) / float64(tiers)
		f1 := float64(ti+1) / float64(tiers)
		yBot := startY + spanH*f0*0.86
		yTop := startY + spanH*min(1.0, f1*0.92+0.14)
		rOut := baseR * (1.0 - 0.78*f0)
		rIn := rOut * 0.16
		if ti == tiers-1 {
			rIn = 0.02
			yTop = h
		}
		addBoughTier(yBot, yTop, rOut, rIn, max(5, 8-ti/2), rng.RangeF(0, math.Pi))
	}

	// Subtle hanging frost icicles from the lowest bough tier.
	for i := range 5 {
		ang := 2*math.Pi*float64(i)/5.0 + rng.RangeF(-0.2, 0.2)
		r := baseR * 0.72
		ab.glacialIce.addCrystalSpike(
			[3]float64{r * math.Cos(ang), startY + 0.02, r * math.Sin(ang)},
			[3]float64{0, -1, 0},
			h*rng.RangeF(0.05, 0.09), 0.022, 0.01, 4, 0,
		)
	}

	// Base snowdrift mound around trunk roots, scaled by snow.
	if snow > 0.01 {
		ab.packedSnow.addSnowMound(0, 0, 0, baseR*(0.42+0.24*snow), 0.10+0.24*snow, baseR*(0.42+0.24*snow), 4, 8)
	}
}

// ============================================================================
// Preset 7: ice-crystal (jagged frost-blue ice spikes & frozen rock outcrops)
// ============================================================================

func arcBuildIceCrystal(ab *arcBuilders, w, d, h, snow float64, rng *arcRNG) {
	baseR := min(w, d) * 0.5

	// Frozen permafrost rock outcrop cluster resting on Y = 0.
	ab.frostRock.addFacetedRock(0, h*0.12, 0, baseR*0.72, h*0.16, baseR*0.68, rng)
	ab.frostRock.addFacetedRock(-baseR*0.42, h*0.09, baseR*0.24, baseR*0.38, h*0.12, baseR*0.34, rng)
	ab.frostRock.addFacetedRock(baseR*0.38, h*0.10, -baseR*0.26, baseR*0.40, h*0.13, baseR*0.36, rng)

	// Central hero crystal spire reaching full height h.
	ab.glacialIce.addCrystalSpike(
		[3]float64{0, h * 0.08, 0},
		[3]float64{rng.RangeF(-0.08, 0.08), 1.0, rng.RangeF(-0.08, 0.08)},
		h*0.92, baseR*0.24, baseR*0.18, 6, rng.RangeF(0, math.Pi),
	)

	// Inner luminous frost-core crystals nestled around the base.
	for i := range 3 {
		ang := 2*math.Pi*float64(i)/3.0 + rng.RangeF(-0.2, 0.2)
		dir := [3]float64{0.28 * math.Cos(ang), 0.92, 0.28 * math.Sin(ang)}
		ab.auroraGlow.addCrystalSpike(
			[3]float64{baseR * 0.14 * math.Cos(ang), h * 0.10, baseR * 0.14 * math.Sin(ang)},
			dir,
			h*rng.RangeF(0.38, 0.54), baseR*0.12, baseR*0.09, 5, rng.RangeF(0, math.Pi),
		)
	}

	// Ring of 8 jagged outward-radiating frost-blue and deep-ice spikes.
	spikeCount := 8
	for i := range spikeCount {
		ang := 2*math.Pi*float64(i)/float64(spikeCount) + rng.RangeF(-0.18, 0.18)
		tilt := rng.RangeF(0.26, 0.62)
		dir := [3]float64{math.Sin(tilt) * math.Cos(ang), math.Cos(tilt), math.Sin(tilt) * math.Sin(ang)}
		rOff := baseR * rng.RangeF(0.22, 0.44)
		spLen := h * rng.RangeF(0.34, 0.72)
		spRad := baseR * rng.RangeF(0.11, 0.19)
		target := &ab.glacialIce
		if i%3 == 1 {
			target = &ab.deepIce
		}
		target.addCrystalSpike(
			[3]float64{rOff * math.Cos(ang), h * 0.06, rOff * math.Sin(ang)},
			dir,
			spLen, spRad, spRad*0.72, 6, rng.RangeF(0, math.Pi),
		)
	}

	// Snowdrift pockets packed between the frozen rock outcrops, scaled by snow.
	if snow > 0.01 {
		for i := range 4 {
			ang := 2*math.Pi*float64(i)/4.0 + 0.4
			ab.packedSnow.addSnowMound(
				baseR*0.52*math.Cos(ang), 0, baseR*0.52*math.Sin(ang),
				baseR*(0.24+0.18*snow), 0.08+0.20*snow, baseR*(0.22+0.16*snow),
				3, 6,
			)
		}
	}
}

// ============================================================================
// Preset 8: arctic-outpost (complete miniature polar expedition diorama)
// ============================================================================

func arcBuildArcticOutpost(ab *arcBuilders, w, d, h, snow float64, rng *arcRNG) {
	hw, hd := w*0.5, d*0.5
	iceBaseH := 0.22
	snowDeckH := 0.06 + 0.14*snow

	// Grounded polar ice shelf slab + packed snowfield deck.
	ab.deepIce.AddBox(-hw, hw, 0, iceBaseH, -hd, hd)
	ab.packedSnow.AddBox(-hw*0.97, hw*0.97, iceBaseH*0.5, iceBaseH+snowDeckH, -hd*0.96, hd*0.96)
	fieldY := iceBaseH + snowDeckH

	// Helper to build a sub-preset and merge translated into ab.
	placeSub := func(ox, oy, oz float64, build func(sub *arcBuilders)) {
		var sub arcBuilders
		build(&sub)
		merge := func(dst, src *arcMeshBuilder) {
			base := uint32(len(dst.Pos))
			for i := range src.Pos {
				p := src.Pos[i]
				dst.Pos = append(dst.Pos, math3d.Vec3{
					X: p.X + float32(ox),
					Y: p.Y + float32(oy),
					Z: p.Z + float32(oz),
				})
				dst.Nrm = append(dst.Nrm, src.Nrm[i])
				dst.Uv = append(dst.Uv, src.Uv[i])
			}
			for _, idx := range src.Idx {
				dst.Idx = append(dst.Idx, base+idx)
			}
		}
		merge(&ab.packedSnow, &sub.packedSnow)
		merge(&ab.glacialIce, &sub.glacialIce)
		merge(&ab.deepIce, &sub.deepIce)
		merge(&ab.frostRock, &sub.frostRock)
		merge(&ab.hullPaint, &sub.hullPaint)
		merge(&ab.darkSteel, &sub.darkSteel)
		merge(&ab.spruceBark, &sub.spruceBark)
		merge(&ab.spruceNeedles, &sub.spruceNeedles)
		merge(&ab.expeditionWood, &sub.expeditionWood)
		merge(&ab.canvasPack, &sub.canvasPack)
		merge(&ab.warmGlow, &sub.warmGlow)
		merge(&ab.auroraGlow, &sub.auroraGlow)
	}

	// 1. Polar research cabin anchored on the back-left quadrant.
	placeSub(-hw*0.36, fieldY, -hd*0.24, func(sub *arcBuilders) {
		arcBuildPolarCabin(sub, min(4.8, w*0.38), min(3.8, d*0.36), min(4.3, h-fieldY), snow, rng)
	})

	// 2. Snow-block igloo with glowing doorway in the front-right snowfield.
	placeSub(hw*0.38, fieldY, hd*0.20, func(sub *arcBuilders) {
		arcBuildIgloo(sub, min(3.2, w*0.26), min(3.6, d*0.34), 2.1, snow, rng)
	})

	// 3. Wooden expedition dog sled staged in the front-left yard.
	placeSub(-hw*0.34, fieldY, hd*0.44, func(sub *arcBuilders) {
		arcBuildDogSled(sub, 1.05, 2.5, 1.05, snow, rng)
	})

	// 4. Glacial iceberg anchoring the back-right horizon edge.
	placeSub(hw*0.44, fieldY, -hd*0.44, func(sub *arcBuilders) {
		arcBuildIceberg(sub, min(3.8, w*0.30), min(3.2, d*0.30), min(3.8, h-fieldY), snow, rng)
	})

	// 5. Three snow-laden boreal spruce pines framing the outpost flanks.
	pineSpots := [][3]float64{
		{-hw * 0.78, -hd * 0.56, 3.8},
		{-hw * 0.80, hd * 0.14, 3.1},
		{hw * 0.78, hd * 0.56, 3.3},
	}
	for _, ps := range pineSpots {
		placeSub(ps[0], fieldY, ps[1], func(sub *arcBuilders) {
			arcBuildSnowPine(sub, 1.9, 1.9, min(ps[2], h-fieldY), snow, rng)
		})
	}

	// 6. Ice crystal cluster outcrop near the front-center edge.
	placeSub(hw*0.02, fieldY, hd*0.64, func(sub *arcBuilders) {
		arcBuildIceCrystal(sub, 1.4, 1.4, 1.5, snow, rng)
	})

	// 7. High-vis expedition trail marker poles guiding between cabin, sled, and igloo.
	markerSpots := [][2]float64{
		{-hw * 0.08, hd * 0.18},
		{hw * 0.08, hd * 0.12},
		{-hw * 0.14, hd * 0.42},
	}
	for _, ms := range markerSpots {
		ab.darkSteel.AddCylinder(ms[0], ms[1], fieldY, fieldY+1.15, 0.025, 0.022, 6)
		ab.hullPaint.AddBox(ms[0], ms[0]+0.24, fieldY+0.92, fieldY+1.10, ms[1]-0.015, ms[1]+0.015)
	}
}
