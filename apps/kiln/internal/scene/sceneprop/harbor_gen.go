package sceneprop

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural coastal lighthouse, cliff beacon, and maritime navigation presets for BuildHarbor.
const (
	HarborTypeLighthouseTower = "lighthouse-tower"
	HarborTypeFoghornShed     = "foghorn-shed"
	HarborTypeBuoyBell        = "buoy-bell"
	HarborTypeSeaWall         = "sea-wall"
	HarborTypeLifeboatDavit   = "lifeboat-davit"
	HarborTypeHarborCrane     = "harbor-crane"
	HarborTypeAnchorMonument  = "anchor-monument"
	HarborTypeCoastalHeadland = "coastal-headland"
)

// Supported coastal material and atmosphere styles for BuildHarbor.
const (
	HarborStyleNewEngland    = "new-england"
	HarborStyleNordicStone   = "nordic-stone"
	HarborStyleWeatheredIron = "weathered-iron"
	HarborStyleStormBeacon   = "storm-beacon"
)

// Default parameters for procedural maritime navigation and harbor generation.
const (
	DefaultHarborType  = HarborTypeLighthouseTower
	DefaultHarborStyle = HarborStyleNewEngland
	DefaultHarborSeed  = int64(1)
)

// HarborTypes returns all 8 supported maritime navigation and coastal kit presets in canonical order.
func HarborTypes() []string {
	return []string{
		HarborTypeLighthouseTower,
		HarborTypeFoghornShed,
		HarborTypeBuoyBell,
		HarborTypeSeaWall,
		HarborTypeLifeboatDavit,
		HarborTypeHarborCrane,
		HarborTypeAnchorMonument,
		HarborTypeCoastalHeadland,
	}
}

// HarborStyles returns all 4 supported coastal material styles in canonical order.
func HarborStyles() []string {
	return []string{
		HarborStyleNewEngland,
		HarborStyleNordicStone,
		HarborStyleWeatheredIron,
		HarborStyleStormBeacon,
	}
}

// HarborOptions configures procedural coastal lighthouse, cliff beacon, and maritime navigation
// asset generation. All generated assets rest flush on y = 0 with deterministic CPU geometry,
// outward unit normals, UVs, tangents, and multi-material PBR slots.
type HarborOptions struct {
	Type   string  `json:"type,omitempty"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// HarborReport summarizes a generated procedural maritime navigation or coastal harbor asset.
type HarborReport struct {
	Type        string         `json:"type"`
	Style       string         `json:"style"`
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
	HasEmissive bool           `json:"hasEmissive"`
}

type hrbrMatDef struct {
	color       math3d.Vec4
	roughness   float32
	metallic    float32
	emissive    math3d.Vec3
	alphaBlend  bool
	doubleSided bool
}

type hrbrPalette struct {
	masonryPrimary  hrbrMatDef
	masonryStripe   hrbrMatDef
	coastalGranite  hrbrMatDef
	slateRoof       hrbrMatDef
	weatheredCopper hrbrMatDef
	marineBrass     hrbrMatDef
	rustedIron      hrbrMatDef
	weatheredTimber hrbrMatDef
	lanternGlass    hrbrMatDef
	fresnelBeacon   hrbrMatDef

	skyZenith  string
	skyHorizon string
	skyGround  string
	ambientHex string
	fogHex     string
	keyHex     string
	rimHex     string
	beaconHex  string
	ambInt     float32
	iblInt     float32
	keyInt     float32
	rimInt     float32
	beaconInt  float32
	fogDensity float32
	exposure   float32
}

type hrbrDims struct {
	Width  float64 `json:"-" yaml:"-" xml:"-"`
	Depth  float64 `json:"-" yaml:"-" xml:"-"`
	Height float64 `json:"-" yaml:"-" xml:"-"`
}

type hrbrResolved struct {
	preset  string
	style   string
	width   float64
	depth   float64
	height  float64
	seed    int64
	palette hrbrPalette
}

func hrbrDefaultDims(preset string) (hrbrDims, bool) {
	switch preset {
	case HarborTypeLighthouseTower:
		return hrbrDims{Width: 5.20, Depth: 5.20, Height: 15.60}, true
	case HarborTypeFoghornShed:
		return hrbrDims{Width: 4.80, Depth: 3.60, Height: 4.10}, true
	case HarborTypeBuoyBell:
		return hrbrDims{Width: 2.30, Depth: 2.30, Height: 4.60}, true
	case HarborTypeSeaWall:
		return hrbrDims{Width: 8.40, Depth: 3.20, Height: 2.80}, true
	case HarborTypeLifeboatDavit:
		return hrbrDims{Width: 5.40, Depth: 3.10, Height: 4.20}, true
	case HarborTypeHarborCrane:
		return hrbrDims{Width: 5.20, Depth: 7.40, Height: 8.60}, true
	case HarborTypeAnchorMonument:
		return hrbrDims{Width: 3.20, Depth: 2.40, Height: 3.40}, true
	case HarborTypeCoastalHeadland:
		return hrbrDims{Width: 18.00, Depth: 15.00, Height: 18.40}, true
	default:
		return hrbrDims{}, false
	}
}

func hrbrHexColor(hex string, alpha float32) math3d.Vec4 {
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

func hrbrHexEmissive(hex string, strength float32) math3d.Vec3 {
	c := hrbrHexColor(hex, 1)
	return math3d.Vec3{X: c.X * strength, Y: c.Y * strength, Z: c.Z * strength}
}

func hrbrResolvePalette(style string) (string, hrbrPalette, error) {
	s := strings.ToLower(strings.TrimSpace(style))
	if s == "" {
		s = DefaultHarborStyle
	}
	switch s {
	case HarborStyleNewEngland:
		return s, hrbrPalette{
			masonryPrimary:  hrbrMatDef{color: hrbrHexColor("#eceae2", 1), roughness: 0.78, metallic: 0.0},
			masonryStripe:   hrbrMatDef{color: hrbrHexColor("#b62e26", 1), roughness: 0.64, metallic: 0.04},
			coastalGranite:  hrbrMatDef{color: hrbrHexColor("#7f8284", 1), roughness: 0.90, metallic: 0.0},
			slateRoof:       hrbrMatDef{color: hrbrHexColor("#3a424c", 1), roughness: 0.82, metallic: 0.04},
			weatheredCopper: hrbrMatDef{color: hrbrHexColor("#4c8676", 1), roughness: 0.44, metallic: 0.72},
			marineBrass:     hrbrMatDef{color: hrbrHexColor("#c99d42", 1), roughness: 0.28, metallic: 0.92},
			rustedIron:      hrbrMatDef{color: hrbrHexColor("#363a40", 1), roughness: 0.52, metallic: 0.84},
			weatheredTimber: hrbrMatDef{color: hrbrHexColor("#7f5c3d", 1), roughness: 0.84, metallic: 0.0},
			lanternGlass:    hrbrMatDef{color: hrbrHexColor("#cbe8f5", 0.36), roughness: 0.08, metallic: 0.08, alphaBlend: true, doubleSided: true},
			fresnelBeacon:   hrbrMatDef{color: hrbrHexColor("#fff2be", 1), roughness: 0.14, metallic: 0.05, emissive: hrbrHexEmissive("#ffd86b", 4.8)},
			skyZenith:       "#386a9e",
			skyHorizon:      "#a8c8df",
			skyGround:       "#2b4152",
			ambientHex:      "#9ab5cb",
			fogHex:          "#b4cde0",
			keyHex:          "#fff2dc",
			rimHex:          "#9ec4e8",
			beaconHex:       "#ffd566",
			ambInt:          0.42,
			iblInt:          0.62,
			keyInt:          2.6,
			rimInt:          0.85,
			beaconInt:       3.2,
			fogDensity:      0.008,
			exposure:        1.05,
		}, nil
	case HarborStyleNordicStone:
		return s, hrbrPalette{
			masonryPrimary:  hrbrMatDef{color: hrbrHexColor("#9fa5ab", 1), roughness: 0.86, metallic: 0.0},
			masonryStripe:   hrbrMatDef{color: hrbrHexColor("#8e322a", 1), roughness: 0.72, metallic: 0.02},
			coastalGranite:  hrbrMatDef{color: hrbrHexColor("#5c636b", 1), roughness: 0.92, metallic: 0.0},
			slateRoof:       hrbrMatDef{color: hrbrHexColor("#2b323b", 1), roughness: 0.84, metallic: 0.04},
			weatheredCopper: hrbrMatDef{color: hrbrHexColor("#446c64", 1), roughness: 0.48, metallic: 0.70},
			marineBrass:     hrbrMatDef{color: hrbrHexColor("#b68f46", 1), roughness: 0.34, metallic: 0.88},
			rustedIron:      hrbrMatDef{color: hrbrHexColor("#2f343c", 1), roughness: 0.50, metallic: 0.86},
			weatheredTimber: hrbrMatDef{color: hrbrHexColor("#684e38", 1), roughness: 0.86, metallic: 0.0},
			lanternGlass:    hrbrMatDef{color: hrbrHexColor("#bdd8e6", 0.38), roughness: 0.10, metallic: 0.08, alphaBlend: true, doubleSided: true},
			fresnelBeacon:   hrbrMatDef{color: hrbrHexColor("#ffebc2", 1), roughness: 0.16, metallic: 0.05, emissive: hrbrHexEmissive("#ffca58", 4.4)},
			skyZenith:       "#2e4663",
			skyHorizon:      "#8ea2b5",
			skyGround:       "#24313d",
			ambientHex:      "#7f95ab",
			fogHex:          "#95a8ba",
			keyHex:          "#e8eef7",
			rimHex:          "#7ea4c9",
			beaconHex:       "#ffcb5c",
			ambInt:          0.38,
			iblInt:          0.56,
			keyInt:          2.2,
			rimInt:          0.95,
			beaconInt:       3.6,
			fogDensity:      0.012,
			exposure:        1.02,
		}, nil
	case HarborStyleWeatheredIron:
		return s, hrbrPalette{
			masonryPrimary:  hrbrMatDef{color: hrbrHexColor("#565c62", 1), roughness: 0.58, metallic: 0.64},
			masonryStripe:   hrbrMatDef{color: hrbrHexColor("#9a4c28", 1), roughness: 0.68, metallic: 0.38},
			coastalGranite:  hrbrMatDef{color: hrbrHexColor("#64625e", 1), roughness: 0.90, metallic: 0.02},
			slateRoof:       hrbrMatDef{color: hrbrHexColor("#35393e", 1), roughness: 0.62, metallic: 0.45},
			weatheredCopper: hrbrMatDef{color: hrbrHexColor("#4f7466", 1), roughness: 0.52, metallic: 0.68},
			marineBrass:     hrbrMatDef{color: hrbrHexColor("#b48636", 1), roughness: 0.36, metallic: 0.88},
			rustedIron:      hrbrMatDef{color: hrbrHexColor("#4c372d", 1), roughness: 0.62, metallic: 0.74},
			weatheredTimber: hrbrMatDef{color: hrbrHexColor("#5a4430", 1), roughness: 0.88, metallic: 0.0},
			lanternGlass:    hrbrMatDef{color: hrbrHexColor("#bed4d8", 0.40), roughness: 0.12, metallic: 0.08, alphaBlend: true, doubleSided: true},
			fresnelBeacon:   hrbrMatDef{color: hrbrHexColor("#ffd78a", 1), roughness: 0.16, metallic: 0.05, emissive: hrbrHexEmissive("#ff9d2e", 5.0)},
			skyZenith:       "#344454",
			skyHorizon:      "#9ca5ad",
			skyGround:       "#2a2e33",
			ambientHex:      "#8b959e",
			fogHex:          "#9ca6ad",
			keyHex:          "#ffe6c4",
			rimHex:          "#8da9bf",
			beaconHex:       "#ff9f33",
			ambInt:          0.36,
			iblInt:          0.54,
			keyInt:          2.3,
			rimInt:          0.80,
			beaconInt:       4.0,
			fogDensity:      0.013,
			exposure:        1.00,
		}, nil
	case HarborStyleStormBeacon:
		return s, hrbrPalette{
			masonryPrimary:  hrbrMatDef{color: hrbrHexColor("#383e46", 1), roughness: 0.72, metallic: 0.08},
			masonryStripe:   hrbrMatDef{color: hrbrHexColor("#d69622", 1), roughness: 0.48, metallic: 0.12},
			coastalGranite:  hrbrMatDef{color: hrbrHexColor("#333840", 1), roughness: 0.84, metallic: 0.04},
			slateRoof:       hrbrMatDef{color: hrbrHexColor("#222830", 1), roughness: 0.74, metallic: 0.08},
			weatheredCopper: hrbrMatDef{color: hrbrHexColor("#345c54", 1), roughness: 0.42, metallic: 0.76},
			marineBrass:     hrbrMatDef{color: hrbrHexColor("#cfa240", 1), roughness: 0.26, metallic: 0.92},
			rustedIron:      hrbrMatDef{color: hrbrHexColor("#242830", 1), roughness: 0.44, metallic: 0.88},
			weatheredTimber: hrbrMatDef{color: hrbrHexColor("#4c3a2b", 1), roughness: 0.82, metallic: 0.0},
			lanternGlass:    hrbrMatDef{color: hrbrHexColor("#a8d4e8", 0.34), roughness: 0.06, metallic: 0.10, alphaBlend: true, doubleSided: true},
			fresnelBeacon:   hrbrMatDef{color: hrbrHexColor("#e4f8ff", 1), roughness: 0.10, metallic: 0.04, emissive: hrbrHexEmissive("#9ee8ff", 6.2)},
			skyZenith:       "#141e2b",
			skyHorizon:      "#3c4e60",
			skyGround:       "#111820",
			ambientHex:      "#4d6378",
			fogHex:          "#3d4f61",
			keyHex:          "#b8d0e8",
			rimHex:          "#68a2cc",
			beaconHex:       "#8ee6ff",
			ambInt:          0.26,
			iblInt:          0.42,
			keyInt:          1.45,
			rimInt:          1.10,
			beaconInt:       5.4,
			fogDensity:      0.018,
			exposure:        1.12,
		}, nil
	default:
		return "", hrbrPalette{}, fmt.Errorf("scene: unsupported harbor style %q (want one of: %s)", style, strings.Join(HarborStyles(), ", "))
	}
}

func hrbrResolveOptions(opts HarborOptions) (hrbrResolved, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Type))
	if preset == "" {
		preset = DefaultHarborType
	}
	defs, ok := hrbrDefaultDims(preset)
	if !ok {
		return hrbrResolved{}, fmt.Errorf("scene: unsupported harbor type %q (want one of: %s)", opts.Type, strings.Join(HarborTypes(), ", "))
	}

	style, pal, err := hrbrResolvePalette(opts.Style)
	if err != nil {
		return hrbrResolved{}, err
	}

	w := defs.Width
	if opts.Width != 0 {
		if !IsPositiveFinite(opts.Width) {
			return hrbrResolved{}, fmt.Errorf("scene: harbor width must be positive, got %v", opts.Width)
		}
		w = opts.Width
	}
	d := defs.Depth
	if opts.Depth != 0 {
		if !IsPositiveFinite(opts.Depth) {
			return hrbrResolved{}, fmt.Errorf("scene: harbor depth must be positive, got %v", opts.Depth)
		}
		d = opts.Depth
	}
	h := defs.Height
	if opts.Height != 0 {
		if !IsPositiveFinite(opts.Height) {
			return hrbrResolved{}, fmt.Errorf("scene: harbor height must be positive, got %v", opts.Height)
		}
		h = opts.Height
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultHarborSeed
	}

	return hrbrResolved{
		preset:  preset,
		style:   style,
		width:   w,
		depth:   d,
		height:  h,
		seed:    seed,
		palette: pal,
	}, nil
}

// ============================================================================
// Deterministic RNG and geometry builders (all prefixed with hrbr)
// ============================================================================

type hrbrRNG struct {
	state uint64
}

func hrbrNewRNG(seed int64) *hrbrRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &hrbrRNG{state: s ^ 0x517cc1b727220a95}
}

func (r *hrbrRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *hrbrRNG) Float01() float64 {
	return float64(r.NextU64()>>11) / float64(1<<53)
}

func (r *hrbrRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float01()
}

type hrbrMeshBuf struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func hrbrNorm3(x, y, z float64) math3d.Vec3 {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
}

func (b *hrbrMeshBuf) AddTri(p0, p1, p2 [3]float64, uv0, uv1, uv2 [2]float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx := uy*vz - uz*vy
	ny := uz*vx - ux*vz
	nz := ux*vy - uy*vx
	if nx*nx+ny*ny+nz*nz < 1e-18 {
		return
	}
	n := hrbrNorm3(nx, ny, nz)
	base := uint32(len(b.Pos))
	b.Pos = append(b.Pos,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
	)
	b.Nrm = append(b.Nrm, n, n, n)
	b.Uv = append(b.Uv,
		math3d.Vec2{X: float32(uv0[0]), Y: float32(uv0[1])},
		math3d.Vec2{X: float32(uv1[0]), Y: float32(uv1[1])},
		math3d.Vec2{X: float32(uv2[0]), Y: float32(uv2[1])},
	)
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *hrbrMeshBuf) AddQuad(p0, p1, p2, p3 [3]float64, uv0, uv1, uv2, uv3 [2]float64) {
	b.AddTri(p0, p1, p2, uv0, uv1, uv2)
	b.AddTri(p0, p2, p3, uv0, uv2, uv3)
}

func (b *hrbrMeshBuf) AddBox(x0, x1, y0, y1, z0, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if dx < 1e-6 || dy < 1e-6 || dz < 1e-6 {
		return
	}
	// +Z front
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy})
	// -Z back
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dy}, [2]float64{0, dy})
	// +X right
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1},
		[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy})
	// -X left
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{dz, 0}, [2]float64{dz, dy}, [2]float64{0, dy})
	// +Y top
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz})
	// -Y bottom
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1},
		[2]float64{0, 0}, [2]float64{dx, 0}, [2]float64{dx, dz}, [2]float64{0, dz})
}

func (b *hrbrMeshBuf) AddTaperedBox(cx, cz, y0, y1, bw, bd, tw, td float64) {
	if y1 <= y0+1e-6 {
		return
	}
	hbw, hbd := bw*0.5, bd*0.5
	htw, htd := tw*0.5, td*0.5
	b0 := [3]float64{cx - hbw, y0, cz + hbd}
	b1 := [3]float64{cx + hbw, y0, cz + hbd}
	b2 := [3]float64{cx + hbw, y0, cz - hbd}
	b3 := [3]float64{cx - hbw, y0, cz - hbd}
	t0 := [3]float64{cx - htw, y1, cz + htd}
	t1 := [3]float64{cx + htw, y1, cz + htd}
	t2 := [3]float64{cx + htw, y1, cz - htd}
	t3 := [3]float64{cx - htw, y1, cz - htd}
	dy := y1 - y0
	b.AddQuad(b0, b1, t1, t0, [2]float64{0, 0}, [2]float64{bw, 0}, [2]float64{tw, dy}, [2]float64{0, dy})
	b.AddQuad(b1, b2, t2, t1, [2]float64{0, 0}, [2]float64{bd, 0}, [2]float64{td, dy}, [2]float64{0, dy})
	b.AddQuad(b2, b3, t3, t2, [2]float64{0, 0}, [2]float64{bw, 0}, [2]float64{tw, dy}, [2]float64{0, dy})
	b.AddQuad(b3, b0, t0, t3, [2]float64{0, 0}, [2]float64{bd, 0}, [2]float64{td, dy}, [2]float64{0, dy})
	b.AddQuad(t0, t1, t2, t3, [2]float64{0, 0}, [2]float64{tw, 0}, [2]float64{tw, td}, [2]float64{0, td})
	b.AddQuad(b3, b2, b1, b0, [2]float64{0, 0}, [2]float64{bw, 0}, [2]float64{bw, bd}, [2]float64{0, bd})
}

func (b *hrbrMeshBuf) AddCylinderY(cx, cz, y0, y1, rBot, rTop float64, segs int, capBot, capTop bool) {
	if segs < 6 {
		segs = 6
	}
	if y1 <= y0+1e-6 || (rBot < 1e-6 && rTop < 1e-6) {
		return
	}
	dy := y1 - y0
	dr := rBot - rTop
	slopeLen := math.Sqrt(dy*dy + dr*dr)
	ny := dr / slopeLen
	nr := dy / slopeLen
	circ := math.Pi * (rBot + rTop)

	// Smooth side strip.
	base := uint32(len(b.Pos))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := hrbrNorm3(ca*nr, ny, sa*nr)
		b.Pos = append(b.Pos,
			math3d.Vec3{X: float32(cx + rBot*ca), Y: float32(y0), Z: float32(cz + rBot*sa)},
			math3d.Vec3{X: float32(cx + rTop*ca), Y: float32(y1), Z: float32(cz + rTop*sa)},
		)
		b.Nrm = append(b.Nrm, n, n)
		b.Uv = append(b.Uv,
			math3d.Vec2{X: float32(u * circ), Y: 0},
			math3d.Vec2{X: float32(u * circ), Y: float32(dy)},
		)
	}
	for i := range segs {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		// Outward CCW winding when viewed from outside: (bot_i, top_i, top_next) and (bot_i, top_next, bot_next)
		// Wait: angle goes +X -> +Z (clockwise from +Y). Let's verify cross product:
		// p(ang) = (cos, y, sin). dp/dang = (-sin, 0, cos), dp/dy = (0, 1, 0).
		// dp/dang x dp/dy = (-cos, 0, -sin) -> INWARD!
		// So dp/dy x dp/dang = (cos, 0, sin) -> OUTWARD!
		// Therefore triangle (bot_i, top_i, bot_next) has (top_i - bot_i) x (bot_next - bot_i) = dp/dy x dp/dang = OUTWARD.
		b.Idx = append(b.Idx, i0, i1, i3, i0, i3, i2)
	}

	if capTop && rTop > 1e-5 {
		cIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)})
		b.Nrm = append(b.Nrm, math3d.Vec3{Y: 1})
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx + rTop*ca), Y: float32(y1), Z: float32(cz + rTop*sa)})
			b.Nrm = append(b.Nrm, math3d.Vec3{Y: 1})
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := range segs {
			next := (i + 1) % segs
			// Cross (p_next - c) x (p_i - c): +Y outward
			b.Idx = append(b.Idx, cIdx, ringStart+uint32(next), ringStart+uint32(i))
		}
	}

	if capBot && rBot > 1e-5 {
		cIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)})
		b.Nrm = append(b.Nrm, math3d.Vec3{Y: -1})
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		ringStart := uint32(len(b.Pos))
		for i := range segs {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx + rBot*ca), Y: float32(y0), Z: float32(cz + rBot*sa)})
			b.Nrm = append(b.Nrm, math3d.Vec3{Y: -1})
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := range segs {
			next := (i + 1) % segs
			// -Y outward
			b.Idx = append(b.Idx, cIdx, ringStart+uint32(i), ringStart+uint32(next))
		}
	}
}

func (b *hrbrMeshBuf) AddDome(cx, cy, cz, radius, height float64, stacks, slices int) {
	if stacks < 3 {
		stacks = 3
	}
	if slices < 8 {
		slices = 8
	}
	for s := range stacks {
		phi0 := float64(s) / float64(stacks) * (math.Pi * 0.5)
		phi1 := float64(s+1) / float64(stacks) * (math.Pi * 0.5)
		y0 := cy + height*math.Sin(phi0)
		y1 := cy + height*math.Sin(phi1)
		r0 := radius * math.Cos(phi0)
		r1 := radius * math.Cos(phi1)
		b.AddCylinderY(cx, cz, y0, y1, r0, r1, slices, false, false)
	}
}

func (b *hrbrMeshBuf) AddStrut(p0, p1 [3]float64, radius float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || radius < 1e-6 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length
	// Build orthonormal frame (u, v, a) with u x v = a.
	var rx, ry, rz float64
	if math.Abs(ay) < 0.9 {
		ry = 1
	} else {
		rx = 1
	}
	ux := ry*az - rz*ay
	uy := rz*ax - rx*az
	uz := rx*ay - ry*ax
	ul := math.Sqrt(ux*ux + uy*uy + uz*uz)
	ux, uy, uz = ux/ul, uy/ul, uz/ul
	vx := ay*uz - az*uy
	vy := az*ux - ax*uz
	vz := ax*uy - ay*ux

	base := uint32(len(b.Pos))
	circ := 2 * math.Pi * radius
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := ux*ca + vx*sa
		ny := uy*ca + vy*sa
		nz := uz*ca + vz*sa
		n := hrbrNorm3(nx, ny, nz)
		b.Pos = append(b.Pos,
			math3d.Vec3{X: float32(p0[0] + radius*nx), Y: float32(p0[1] + radius*ny), Z: float32(p0[2] + radius*nz)},
			math3d.Vec3{X: float32(p1[0] + radius*nx), Y: float32(p1[1] + radius*ny), Z: float32(p1[2] + radius*nz)},
		)
		b.Nrm = append(b.Nrm, n, n)
		b.Uv = append(b.Uv,
			math3d.Vec2{X: float32(t * circ), Y: 0},
			math3d.Vec2{X: float32(t * circ), Y: float32(length)},
		)
	}
	// Since u x v = a, dP/dang = (-u*sin + v*cos) and dP/dl = a.
	// dP/dang x dP/dl = (u*cos + v*sin) = outward normal!
	for i := range segs {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		b.Idx = append(b.Idx, i0, i2, i3, i0, i3, i1)
	}
}

func (b *hrbrMeshBuf) AddTorusY(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 8 {
		majorSegs = 8
	}
	if minorSegs < 6 {
		minorSegs = 6
	}
	ring := func(i, j int) ([3]float64, math3d.Vec3, [2]float64) {
		u := float64(i) / float64(majorSegs)
		v := float64(j) / float64(minorSegs)
		th := u * 2 * math.Pi
		ph := v * 2 * math.Pi
		ct, st := math.Cos(th), math.Sin(th)
		cp, sp := math.Cos(ph), math.Sin(ph)
		r := majorR + minorR*cp
		p := [3]float64{cx + r*ct, cy + minorR*sp, cz + r*st}
		n := hrbrNorm3(cp*ct, sp, cp*st)
		return p, n, [2]float64{u * 2 * math.Pi * majorR, v * 2 * math.Pi * minorR}
	}
	for i := range majorSegs {
		for j := range minorSegs {
			p00, n00, uv00 := ring(i, j)
			p10, n10, uv10 := ring(i+1, j)
			p11, n11, uv11 := ring(i+1, j+1)
			p01, n01, uv01 := ring(i, j+1)
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos,
				math3d.Vec3{X: float32(p00[0]), Y: float32(p00[1]), Z: float32(p00[2])},
				math3d.Vec3{X: float32(p10[0]), Y: float32(p10[1]), Z: float32(p10[2])},
				math3d.Vec3{X: float32(p11[0]), Y: float32(p11[1]), Z: float32(p11[2])},
				math3d.Vec3{X: float32(p01[0]), Y: float32(p01[1]), Z: float32(p01[2])},
			)
			b.Nrm = append(b.Nrm, n00, n10, n11, n01)
			b.Uv = append(b.Uv,
				math3d.Vec2{X: float32(uv00[0]), Y: float32(uv00[1])},
				math3d.Vec2{X: float32(uv10[0]), Y: float32(uv10[1])},
				math3d.Vec2{X: float32(uv11[0]), Y: float32(uv11[1])},
				math3d.Vec2{X: float32(uv01[0]), Y: float32(uv01[1])},
			)
			// Verify winding: dP/dph x dP/dth = outward normal.
			b.Idx = append(b.Idx, base, base+3, base+2, base, base+2, base+1)
		}
	}
}

func (b *hrbrMeshBuf) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, stacks, slices int) {
	if stacks < 4 {
		stacks = 4
	}
	if slices < 8 {
		slices = 8
	}
	pt := func(i, j int) ([3]float64, math3d.Vec3, [2]float64) {
		v := float64(i) / float64(stacks)
		u := float64(j) / float64(slices)
		phi := (v - 0.5) * math.Pi
		th := u * 2 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		ct, st := math.Cos(th), math.Sin(th)
		p := [3]float64{cx + rx*cp*ct, cy + ry*sp, cz + rz*cp*st}
		n := hrbrNorm3(cp*ct/max(1e-6, rx), sp/max(1e-6, ry), cp*st/max(1e-6, rz))
		return p, n, [2]float64{u, v}
	}
	for i := range stacks {
		for j := range slices {
			p00, n00, uv00 := pt(i, j)
			p01, n01, uv01 := pt(i, j+1)
			p11, n11, uv11 := pt(i+1, j+1)
			p10, n10, uv10 := pt(i+1, j)
			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos,
				math3d.Vec3{X: float32(p00[0]), Y: float32(p00[1]), Z: float32(p00[2])},
				math3d.Vec3{X: float32(p10[0]), Y: float32(p10[1]), Z: float32(p10[2])},
				math3d.Vec3{X: float32(p11[0]), Y: float32(p11[1]), Z: float32(p11[2])},
				math3d.Vec3{X: float32(p01[0]), Y: float32(p01[1]), Z: float32(p01[2])},
			)
			b.Nrm = append(b.Nrm, n00, n10, n11, n01)
			b.Uv = append(b.Uv,
				math3d.Vec2{X: float32(uv00[0]), Y: float32(uv00[1])},
				math3d.Vec2{X: float32(uv10[0]), Y: float32(uv10[1])},
				math3d.Vec2{X: float32(uv11[0]), Y: float32(uv11[1])},
				math3d.Vec2{X: float32(uv01[0]), Y: float32(uv01[1])},
			)
			if i < stacks-1 { // at the north pole p10 and p11 are one point
				b.Idx = append(b.Idx, base, base+1, base+2)
			}
			if i > 0 { // at the south pole p00 and p01 are one point
				b.Idx = append(b.Idx, base, base+2, base+3)
			}
		}
	}
}

func (b *hrbrMeshBuf) addConeAxisZ(cx, cy, z0, z1, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 8 {
		segs = 8
	}
	dz := z1 - z0
	if math.Abs(dz) < 1e-6 {
		return
	}
	sign := 1.0
	if dz < 0 {
		sign = -1.0
	}
	lenZ := math.Abs(dz)
	dr := r0 - r1
	slope := math.Sqrt(lenZ*lenZ + dr*dr)
	nz := sign * dr / slope
	nr := lenZ / slope
	circ := math.Pi * (r0 + r1)
	base := uint32(len(b.Pos))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := hrbrNorm3(ca*nr, sa*nr, nz)
		b.Pos = append(b.Pos,
			math3d.Vec3{X: float32(cx + r0*ca), Y: float32(cy + r0*sa), Z: float32(z0)},
			math3d.Vec3{X: float32(cx + r1*ca), Y: float32(cy + r1*sa), Z: float32(z1)},
		)
		b.Nrm = append(b.Nrm, n, n)
		b.Uv = append(b.Uv,
			math3d.Vec2{X: float32(u * circ), Y: 0},
			math3d.Vec2{X: float32(u * circ), Y: float32(lenZ)},
		)
	}
	for i := range segs {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		if sign > 0 {
			b.Idx = append(b.Idx, i0, i2, i3, i0, i3, i1)
		} else {
			b.Idx = append(b.Idx, i0, i1, i3, i0, i3, i2)
		}
	}
	if cap0 && r0 > 1e-5 {
		cIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z0)})
		b.Nrm = append(b.Nrm, math3d.Vec3{Z: float32(-sign)})
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		rs := uint32(len(b.Pos))
		for i := range segs {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx + r0*ca), Y: float32(cy + r0*sa), Z: float32(z0)})
			b.Nrm = append(b.Nrm, math3d.Vec3{Z: float32(-sign)})
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := range segs {
			next := (i + 1) % segs
			if sign > 0 {
				b.Idx = append(b.Idx, cIdx, rs+uint32(next), rs+uint32(i))
			} else {
				b.Idx = append(b.Idx, cIdx, rs+uint32(i), rs+uint32(next))
			}
		}
	}
	if cap1 && r1 > 1e-5 {
		cIdx := uint32(len(b.Pos))
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(z1)})
		b.Nrm = append(b.Nrm, math3d.Vec3{Z: float32(sign)})
		b.Uv = append(b.Uv, math3d.Vec2{X: 0.5, Y: 0.5})
		rs := uint32(len(b.Pos))
		for i := range segs {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			b.Pos = append(b.Pos, math3d.Vec3{X: float32(cx + r1*ca), Y: float32(cy + r1*sa), Z: float32(z1)})
			b.Nrm = append(b.Nrm, math3d.Vec3{Z: float32(sign)})
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := range segs {
			next := (i + 1) % segs
			if sign > 0 {
				b.Idx = append(b.Idx, cIdx, rs+uint32(i), rs+uint32(next))
			} else {
				b.Idx = append(b.Idx, cIdx, rs+uint32(next), rs+uint32(i))
			}
		}
	}
}

func (b *hrbrMeshBuf) InternalAppendTransformed(src *hrbrMeshBuf, ox, oy, oz, yaw float64) {
	if len(src.Pos) == 0 {
		return
	}
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	base := uint32(len(b.Pos))
	for i := range src.Pos {
		p := src.Pos[i]
		px := float64(p.X)*cy + float64(p.Z)*sy + ox
		py := float64(p.Y) + oy
		pz := -float64(p.X)*sy + float64(p.Z)*cy + oz
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})

		n := src.Nrm[i]
		nx := float64(n.X)*cy + float64(n.Z)*sy
		ny := float64(n.Y)
		nz := -float64(n.X)*sy + float64(n.Z)*cy
		b.Nrm = append(b.Nrm, hrbrNorm3(nx, ny, nz))
		b.Uv = append(b.Uv, src.Uv[i])
	}
	for _, id := range src.Idx {
		b.Idx = append(b.Idx, base+id)
	}
}

type hrbrBuilders struct {
	masonryPrimary  hrbrMeshBuf
	masonryStripe   hrbrMeshBuf
	coastalGranite  hrbrMeshBuf
	slateRoof       hrbrMeshBuf
	weatheredCopper hrbrMeshBuf
	marineBrass     hrbrMeshBuf
	rustedIron      hrbrMeshBuf
	weatheredTimber hrbrMeshBuf
	lanternGlass    hrbrMeshBuf
	fresnelBeacon   hrbrMeshBuf
}

func (bs *hrbrBuilders) allBufs() []*hrbrMeshBuf {
	return []*hrbrMeshBuf{
		&bs.masonryPrimary,
		&bs.masonryStripe,
		&bs.coastalGranite,
		&bs.slateRoof,
		&bs.weatheredCopper,
		&bs.marineBrass,
		&bs.rustedIron,
		&bs.weatheredTimber,
		&bs.lanternGlass,
		&bs.fresnelBeacon,
	}
}

func hrbrMergeBuilders(dst, src *hrbrBuilders, ox, oy, oz, yaw float64) {
	dBufs := dst.allBufs()
	sBufs := src.allBufs()
	for i := range dBufs {
		dBufs[i].InternalAppendTransformed(sBufs[i], ox, oy, oz, yaw)
	}
}

// ============================================================================
// Preset 1: lighthouse-tower
// ============================================================================

func hrbrBuildLighthouseTower(bs *hrbrBuilders, w, d, h float64, rng *hrbrRNG) {
	baseR := min(w, d) * 0.48
	plinthH := h * 0.08
	shaftBotY := plinthH
	galleryY := h * 0.72
	lanternBotY := galleryY + h*0.03
	lanternTopY := h * 0.87
	cupolaTopY := h * 0.96

	// Stepped granite foundation plinth grounded at Y = 0.
	bs.coastalGranite.AddCylinderY(0, 0, 0, plinthH*0.55, baseR*1.04, baseR*1.00, 16, true, true)
	bs.coastalGranite.AddCylinderY(0, 0, plinthH*0.55, plinthH, baseR*0.98, baseR*0.93, 16, false, true)

	// Tapered striped masonry tower shaft (5 alternating bands for classic coastal daymark).
	rShaftBot := baseR * 0.88
	rShaftTop := baseR * 0.56
	bands := 5
	for i := range bands {
		t0 := float64(i) / float64(bands)
		t1 := float64(i+1) / float64(bands)
		y0 := shaftBotY + (galleryY-shaftBotY)*t0
		y1 := shaftBotY + (galleryY-shaftBotY)*t1
		r0 := rShaftBot + (rShaftTop-rShaftBot)*t0
		r1 := rShaftBot + (rShaftTop-rShaftBot)*t1
		target := &bs.masonryPrimary
		if i%2 == 1 {
			target = &bs.masonryStripe
		}
		target.AddCylinderY(0, 0, y0, y1, r0, r1, 20, i == 0, i == bands-1)
	}

	// Entrance doorway housing on +Z side with timber door, stone lintel, and small steps.
	doorW := baseR * 0.44
	doorH := min(h*0.14, 2.25)
	doorZ := rShaftBot * 0.86
	bs.coastalGranite.AddBox(-doorW*0.64, doorW*0.64, 0, plinthH*0.45, doorZ, doorZ+0.55)
	bs.coastalGranite.AddBox(-doorW*0.56, doorW*0.56, plinthH*0.45, plinthH, doorZ-0.05, doorZ+0.36)
	bs.masonryPrimary.AddBox(-doorW*0.60, doorW*0.60, plinthH, plinthH+doorH+0.25, doorZ-0.25, doorZ+0.26)
	bs.slateRoof.AddTaperedBox(0, doorZ+0.02, plinthH+doorH+0.25, plinthH+doorH+0.52, doorW*1.32, 0.62, doorW*0.90, 0.34)
	bs.weatheredTimber.AddBox(-doorW*0.36, doorW*0.36, plinthH, plinthH+doorH, doorZ+0.20, doorZ+0.30)
	bs.marineBrass.AddEllipsoid(doorW*0.24, plinthH+doorH*0.48, doorZ+0.33, 0.04, 0.04, 0.04, 4, 8)

	// Recessed tower porthole/staircase windows spiraling up the shaft.
	for i := range 3 {
		frac := 0.28 + float64(i)*0.22
		wy := shaftBotY + (galleryY-shaftBotY)*frac
		wr := rShaftBot + (rShaftTop-rShaftBot)*frac
		ang := float64(i)*1.35 + rng.RangeF(-0.08, 0.08)
		wx := math.Sin(ang) * (wr - 0.04)
		wz := math.Cos(ang) * (wr - 0.04)
		var win hrbrBuilders
		win.coastalGranite.AddBox(-0.24, 0.24, -0.34, 0.34, -0.06, 0.09)
		win.rustedIron.AddBox(-0.18, 0.18, -0.28, 0.28, 0.04, 0.11)
		win.lanternGlass.AddBox(-0.14, 0.14, -0.24, 0.24, 0.08, 0.12)
		hrbrMergeBuilders(bs, &win, wx, wy, wz, ang)
	}

	// Corbeled gallery balcony deck and wrought-iron railing.
	galleryR := rShaftTop * 1.38
	bs.coastalGranite.AddCylinderY(0, 0, galleryY-h*0.035, galleryY, rShaftTop*1.02, galleryR, 20, true, false)
	bs.coastalGranite.AddCylinderY(0, 0, galleryY, lanternBotY, galleryR, galleryR, 20, false, true)
	railH := max(0.85, h*0.062)
	railR := galleryR * 0.94
	bs.rustedIron.AddTorusY(0, lanternBotY+railH, 0, railR, 0.036, 24, 8)
	bs.rustedIron.AddTorusY(0, lanternBotY+railH*0.52, 0, railR, 0.022, 24, 6)
	railPosts := 16
	for i := range railPosts {
		ang := float64(i) / float64(railPosts) * 2 * math.Pi
		px, pz := math.Cos(ang)*railR, math.Sin(ang)*railR
		bs.rustedIron.AddCylinderY(px, pz, lanternBotY, lanternBotY+railH, 0.032, 0.028, 6, false, true)
	}

	// Lower lantern parapet, glass lantern room, vertical mullions, and glowing Fresnel lens core.
	lanternR := rShaftTop * 0.82
	parapetTop := lanternBotY + (lanternTopY-lanternBotY)*0.24
	bs.rustedIron.AddCylinderY(0, 0, lanternBotY, parapetTop, lanternR*1.02, lanternR, 16, true, true)
	bs.lanternGlass.AddCylinderY(0, 0, parapetTop, lanternTopY, lanternR*0.95, lanternR*0.95, 16, false, false)
	mullions := 8
	for i := range mullions {
		ang := float64(i) / float64(mullions) * 2 * math.Pi
		mx, mz := math.Cos(ang)*lanternR*0.98, math.Sin(ang)*lanternR*0.98
		bs.rustedIron.AddCylinderY(mx, mz, parapetTop, lanternTopY, 0.035, 0.035, 6, false, false)
	}
	bs.rustedIron.AddTorusY(0, lanternTopY, 0, lanternR*1.02, 0.055, 20, 8)

	// Glowing Fresnel lens assembly inside the glass room.
	lensBot := parapetTop + (lanternTopY-parapetTop)*0.12
	lensTop := lanternTopY - (lanternTopY-parapetTop)*0.14
	lensR := lanternR * 0.50
	bs.marineBrass.AddCylinderY(0, 0, parapetTop, lensBot, lensR*0.72, lensR*0.86, 12, false, true)
	bs.fresnelBeacon.AddCylinderY(0, 0, lensBot, lensTop, lensR*0.92, lensR*0.92, 14, true, true)
	// Concentric brass Fresnel rings.
	for i := range 3 {
		ry := lensBot + (lensTop-lensBot)*(0.22+float64(i)*0.28)
		bs.marineBrass.AddTorusY(0, ry, 0, lensR*0.96, 0.024, 16, 6)
	}

	// Weathered copper cupola dome, ventilation ball, and brass lightning rod finial.
	domeH := cupolaTopY - lanternTopY
	bs.weatheredCopper.AddDome(0, lanternTopY, 0, lanternR*1.06, domeH, 6, 18)
	ballR := max(0.14, lanternR*0.18)
	bs.marineBrass.AddEllipsoid(0, cupolaTopY+ballR*0.8, 0, ballR, ballR, ballR, 6, 10)
	bs.marineBrass.AddCylinderY(0, 0, cupolaTopY+ballR*1.5, h, 0.032, 0.010, 8, false, true)
}

// ============================================================================
// Preset 2: foghorn-shed
// ============================================================================

func hrbrBuildFoghornShed(bs *hrbrBuilders, w, d, h float64, rng *hrbrRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := h * 0.14
	eaveY := h * 0.62
	ridgeY := h * 0.90

	// Granite foundation plinth grounded at Y = 0.
	bs.coastalGranite.AddBox(-hw*1.02, hw*1.02, 0, plinthH, -hd*1.02, hd*1.02)

	// Main stone walls and corner quoins.
	wallW := w * 0.94
	wallD := d * 0.92
	hww, hwd := wallW*0.5, wallD*0.5
	bs.masonryPrimary.AddBox(-hww, hww, plinthH, eaveY, -hwd, hwd)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			for q := range 4 {
				qy0 := plinthH + float64(q)*(eaveY-plinthH)*0.25
				qy1 := qy0 + (eaveY-plinthH)*0.21
				qw := 0.24
				if q%2 == 1 {
					qw = 0.30
				}
				bs.coastalGranite.AddBox(sx*hww-qw*0.5, sx*hww+qw*0.5, qy0, qy1, sz*hwd-0.16, sz*hwd+0.16)
			}
		}
	}

	// Gable end triangles along +X / -X (ridge runs along X).
	gableH := ridgeY - eaveY
	for _, sx := range []float64{-1, 1} {
		xOut := sx * hww
		xIn := sx * (hww - 0.18)
		pL := [3]float64{xOut, eaveY, -hwd}
		pR := [3]float64{xOut, eaveY, hwd}
		pT := [3]float64{xOut, ridgeY, 0}
		if sx > 0 {
			bs.masonryPrimary.AddTri(pR, pL, pT, [2]float64{0, 0}, [2]float64{wallD, 0}, [2]float64{wallD * 0.5, gableH})
		} else {
			bs.masonryPrimary.AddTri(pL, pR, pT, [2]float64{0, 0}, [2]float64{wallD, 0}, [2]float64{wallD * 0.5, gableH})
		}
		_ = xIn
	}

	// Pitched slate roof slabs with overhanging eaves and copper ridge cap.
	overhangX := 0.26
	overhangZ := 0.28
	roofLenX := wallW + overhangX*2
	slopeLen := math.Sqrt(hwd*hwd+gableH*gableH) + overhangZ
	slopeAng := math.Atan2(gableH, hwd)
	slabT := 0.12
	for _, sz := range []float64{-1, 1} {
		// Build sloped roof plane from ridge (z=0, y=ridgeY) down to eave.
		z0, y0 := 0.0, ridgeY+slabT*0.5
		z1 := sz * slopeLen * math.Cos(slopeAng)
		y1 := ridgeY - slopeLen*math.Sin(slopeAng) + slabT*0.5
		nx := 0.0
		ny := math.Cos(slopeAng) * slabT
		nz := sz * math.Sin(slopeAng) * slabT
		xL, xR := -roofLenX*0.5, roofLenX*0.5
		t0 := [3]float64{xL, y0, z0}
		t1 := [3]float64{xR, y0, z0}
		t2 := [3]float64{xR, y1, z1}
		t3 := [3]float64{xL, y1, z1}
		b0 := [3]float64{xL - nx, y0 - ny, z0 - nz}
		b1 := [3]float64{xR - nx, y0 - ny, z0 - nz}
		b2 := [3]float64{xR - nx, y1 - ny, z1 - nz}
		b3 := [3]float64{xL - nx, y1 - ny, z1 - nz}
		if sz > 0 {
			bs.slateRoof.AddQuad(t3, t2, t1, t0, [2]float64{0, 0}, [2]float64{roofLenX, 0}, [2]float64{roofLenX, slopeLen}, [2]float64{0, slopeLen})
			bs.slateRoof.AddQuad(b0, b1, b2, b3, [2]float64{0, 0}, [2]float64{roofLenX, 0}, [2]float64{roofLenX, slopeLen}, [2]float64{0, slopeLen})
			bs.slateRoof.AddQuad(b3, b2, t2, t3, [2]float64{0, 0}, [2]float64{roofLenX, 0}, [2]float64{roofLenX, slabT}, [2]float64{0, slabT})
			bs.slateRoof.AddQuad(b0, b3, t3, t0, [2]float64{0, 0}, [2]float64{slopeLen, 0}, [2]float64{slopeLen, slabT}, [2]float64{0, slabT})
			bs.slateRoof.AddQuad(b2, b1, t1, t2, [2]float64{0, 0}, [2]float64{slopeLen, 0}, [2]float64{slopeLen, slabT}, [2]float64{0, slabT})
		} else {
			bs.slateRoof.AddQuad(t0, t1, t2, t3, [2]float64{0, 0}, [2]float64{roofLenX, 0}, [2]float64{roofLenX, slopeLen}, [2]float64{0, slopeLen})
			bs.slateRoof.AddQuad(b3, b2, b1, b0, [2]float64{0, 0}, [2]float64{roofLenX, 0}, [2]float64{roofLenX, slopeLen}, [2]float64{0, slopeLen})
			bs.slateRoof.AddQuad(b2, b3, t3, t2, [2]float64{0, 0}, [2]float64{roofLenX, 0}, [2]float64{roofLenX, slabT}, [2]float64{0, slabT})
			bs.slateRoof.AddQuad(b3, b0, t0, t3, [2]float64{0, 0}, [2]float64{slopeLen, 0}, [2]float64{slopeLen, slabT}, [2]float64{0, slabT})
			bs.slateRoof.AddQuad(b1, b2, t2, t1, [2]float64{0, 0}, [2]float64{slopeLen, 0}, [2]float64{slopeLen, slabT}, [2]float64{0, slabT})
		}
	}
	bs.weatheredCopper.AddBox(-roofLenX*0.51, roofLenX*0.51, ridgeY+0.02, ridgeY+0.14, -0.09, 0.09)

	// Heavy weathered timber door on -X side and coastal window on +Z side.
	doorW := min(wallD*0.34, 1.05)
	doorH := min((eaveY-plinthH)*0.86, 1.95)
	bs.weatheredTimber.AddBox(-hww-0.06, -hww+0.04, plinthH, plinthH+doorH, -doorW*0.5, doorW*0.5)
	bs.rustedIron.AddBox(-hww-0.08, -hww-0.04, plinthH+doorH*0.22, plinthH+doorH*0.28, -doorW*0.44, doorW*0.44)
	bs.rustedIron.AddBox(-hww-0.08, -hww-0.04, plinthH+doorH*0.72, plinthH+doorH*0.78, -doorW*0.44, doorW*0.44)

	winW, winH := 0.72, 0.78
	winY := plinthH + (eaveY-plinthH)*0.52
	bs.coastalGranite.AddBox(-winW*0.58, winW*0.58, winY-winH*0.56, winY+winH*0.56, hwd-0.04, hwd+0.08)
	bs.lanternGlass.AddBox(-winW*0.44, winW*0.44, winY-winH*0.44, winY+winH*0.44, hwd+0.04, hwd+0.09)
	bs.rustedIron.AddBox(-0.025, 0.025, winY-winH*0.44, winY+winH*0.44, hwd+0.07, hwd+0.11)
	bs.rustedIron.AddBox(-winW*0.44, winW*0.44, winY-0.025, winY+0.025, hwd+0.07, hwd+0.11)

	// Roof-mounted twin brass acoustic foghorn trumpets pointing seaward (+Z).
	hornBaseY := ridgeY + 0.12
	hornCenterY := hornBaseY + (h-hornBaseY)*0.48
	bs.rustedIron.AddBox(-0.62, 0.62, ridgeY-0.05, hornBaseY+0.26, -0.28, 0.28)
	for _, sx := range []float64{-1, 1} {
		hx := sx * (0.42 + rng.RangeF(-0.02, 0.02))
		bs.rustedIron.AddCylinderY(hx, 0, hornBaseY, hornCenterY, 0.10, 0.08, 10, false, true)
		// Rear compression manifold and flared exponential brass horn bell pointing +Z.
		bs.rustedIron.addConeAxisZ(hx, hornCenterY, -0.34, 0.08, 0.12, 0.11, 12, true, false)
		bs.marineBrass.addConeAxisZ(hx, hornCenterY, 0.08, 0.72, 0.10, 0.21, 16, false, false)
		bs.marineBrass.addConeAxisZ(hx, hornCenterY, 0.72, 1.24, 0.21, 0.42, 18, false, true)
		bs.rustedIron.AddStrut([3]float64{hx, hornBaseY + 0.08, 0.18}, [3]float64{hx, hornCenterY - 0.12, 0.56}, 0.028, 6)
	}

	// Exhaust stack pipe on the side.
	bs.rustedIron.AddCylinderY(hww*0.58, -hwd*0.42, eaveY-0.1, h*0.98, 0.11, 0.10, 10, false, true)
	bs.weatheredCopper.AddCylinderY(hww*0.58, -hwd*0.42, h*0.98, h, 0.17, 0.04, 10, true, false)
}

// ============================================================================
// Preset 3: buoy-bell
// ============================================================================

func hrbrBuildBuoyBell(bs *hrbrBuilders, w, d, h float64, rng *hrbrRNG) {
	baseR := min(w, d) * 0.48
	skirtH := h * 0.12
	hullTopY := h * 0.34
	cageTopY := h * 0.80
	beaconTopY := h * 0.96

	// Grounded ballast skirt and riveted red/accent steel navigation buoy float hull.
	bs.rustedIron.AddCylinderY(0, 0, 0, skirtH, baseR*0.64, baseR*0.82, 18, true, false)
	bs.masonryStripe.AddCylinderY(0, 0, skirtH, hullTopY*0.76, baseR*0.96, baseR, 20, true, false)
	bs.masonryStripe.AddCylinderY(0, 0, hullTopY*0.76, hullTopY, baseR, baseR*0.74, 20, false, true)
	// Heavy fender ring around the buoy waist.
	bs.rustedIron.AddTorusY(0, hullTopY*0.72, 0, baseR*1.01, 0.055, 24, 8)
	// Mooring eye lugs around the rim.
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bs.rustedIron.AddBox(math.Cos(ang)*baseR*0.90-0.06, math.Cos(ang)*baseR*0.90+0.06,
			hullTopY*0.74, hullTopY*0.86, math.Sin(ang)*baseR*0.90-0.06, math.Sin(ang)*baseR*0.90+0.06)
	}

	// 4-leg tapered steel lattice cage tower with horizontal rings and X-bracing.
	legBotR := baseR * 0.58
	legTopR := baseR * 0.26
	tiers := 3
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		p0 := [3]float64{math.Cos(ang) * legBotR, hullTopY - 0.04, math.Sin(ang) * legBotR}
		p1 := [3]float64{math.Cos(ang) * legTopR, cageTopY, math.Sin(ang) * legTopR}
		bs.rustedIron.AddStrut(p0, p1, 0.048, 8)
	}
	for t := range tiers {
		f0 := float64(t) / float64(tiers)
		f1 := float64(t+1) / float64(tiers)
		y0 := hullTopY + (cageTopY-hullTopY)*f0
		y1 := hullTopY + (cageTopY-hullTopY)*f1
		r0 := legBotR + (legTopR-legBotR)*f0
		r1 := legBotR + (legTopR-legBotR)*f1
		for i := range 4 {
			a0 := float64(i)*math.Pi*0.5 + math.Pi*0.25
			a1 := float64((i+1)%4)*math.Pi*0.5 + math.Pi*0.25
			q00 := [3]float64{math.Cos(a0) * r0, y0, math.Sin(a0) * r0}
			q10 := [3]float64{math.Cos(a1) * r0, y0, math.Sin(a1) * r0}
			q01 := [3]float64{math.Cos(a0) * r1, y1, math.Sin(a0) * r1}
			q11 := [3]float64{math.Cos(a1) * r1, y1, math.Sin(a1) * r1}
			bs.rustedIron.AddStrut(q01, q11, 0.032, 6)
			if t > 0 {
				bs.rustedIron.AddStrut(q00, q11, 0.022, 6)
				bs.rustedIron.AddStrut(q10, q01, 0.022, 6)
			}
		}
	}

	// Suspended marine brass fog bell inside the lower-middle lattice cage with clapper hammers.
	bellTopY := hullTopY + (cageTopY-hullTopY)*0.54
	bellBotY := hullTopY + (cageTopY-hullTopY)*0.24
	bellR := legBotR * 0.44
	bs.rustedIron.AddCylinderY(0, 0, bellTopY, bellTopY+0.20, 0.04, 0.04, 8, false, true)
	bs.marineBrass.AddCylinderY(0, 0, bellBotY, bellBotY+(bellTopY-bellBotY)*0.28, bellR, bellR*0.72, 16, true, false)
	bs.marineBrass.AddCylinderY(0, 0, bellBotY+(bellTopY-bellBotY)*0.28, bellTopY, bellR*0.72, bellR*0.42, 16, false, true)
	bs.marineBrass.AddDome(0, bellTopY, 0, bellR*0.42, 0.09, 3, 12)
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + rng.RangeF(-0.04, 0.04)
		sr := bellR * 1.18
		bs.rustedIron.AddStrut([3]float64{math.Cos(ang) * sr, bellTopY + 0.04, math.Sin(ang) * sr},
			[3]float64{math.Cos(ang) * (bellR * 1.04), bellBotY + 0.06, math.Sin(ang) * (bellR * 1.04)}, 0.018, 6)
		bs.marineBrass.AddEllipsoid(math.Cos(ang)*(bellR*1.06), bellBotY+0.06, math.Sin(ang)*(bellR*1.06), 0.042, 0.042, 0.042, 4, 8)
	}

	// Top beacon lantern housing, protective glass lens, glowing emissive beacon core, and cap.
	bs.rustedIron.AddCylinderY(0, 0, cageTopY-0.06, cageTopY+0.08, legTopR*1.22, legTopR*1.12, 14, true, true)
	bs.fresnelBeacon.AddCylinderY(0, 0, cageTopY+0.08, beaconTopY-0.10, legTopR*0.58, legTopR*0.58, 12, true, true)
	bs.lanternGlass.AddCylinderY(0, 0, cageTopY+0.08, beaconTopY-0.06, legTopR*0.86, legTopR*0.86, 14, false, false)
	bs.weatheredCopper.AddDome(0, beaconTopY-0.06, 0, legTopR*0.98, h-beaconTopY+0.06, 4, 14)
}

// ============================================================================
// Preset 4: sea-wall
// ============================================================================

func hrbrBuildSeaWall(bs *hrbrBuilders, w, d, h float64, rng *hrbrRNG) {
	// Curved granite breakwater wall segment sweeping gently across X, battered on seaward (+Z) face.
	segs := 14
	arcSpan := 0.56 // radians
	curveR := w / (2.0 * math.Sin(arcSpan*0.5))
	zOffset := -curveR * math.Cos(arcSpan*0.5)
	wallThickBot := d * 0.66
	wallThickTop := d * 0.42
	copingH := h * 0.14
	bodyTopY := h - copingH
	apronH := h * 0.22

	ptArc := func(ang, rad, y float64) [3]float64 {
		return [3]float64{
			rad * math.Sin(ang),
			y,
			rad*math.Cos(ang) + zOffset,
		}
	}

	for i := range segs {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		a0 := (t0 - 0.5) * arcSpan
		a1 := (t1 - 0.5) * arcSpan

		rInBot := curveR - wallThickBot*0.5
		rOutBot := curveR + wallThickBot*0.5
		rInTop := curveR - wallThickTop*0.5
		rOutTop := curveR + wallThickTop*0.5

		// Main battered granite wall body.
		ib0 := ptArc(a0, rInBot, 0)
		ib1 := ptArc(a1, rInBot, 0)
		ob0 := ptArc(a0, rOutBot, 0)
		ob1 := ptArc(a1, rOutBot, 0)
		it0 := ptArc(a0, rInTop, bodyTopY)
		it1 := ptArc(a1, rInTop, bodyTopY)
		ot0 := ptArc(a0, rOutTop, bodyTopY)
		ot1 := ptArc(a1, rOutTop, bodyTopY)

		segLen := w / float64(segs)
		// Seaward (+Z/outer) face
		bs.coastalGranite.AddQuad(ob0, ob1, ot1, ot0, [2]float64{0, 0}, [2]float64{segLen, 0}, [2]float64{segLen, bodyTopY}, [2]float64{0, bodyTopY})
		// Harbor (-Z/inner) face
		bs.coastalGranite.AddQuad(ib1, ib0, it0, it1, [2]float64{0, 0}, [2]float64{segLen, 0}, [2]float64{segLen, bodyTopY}, [2]float64{0, bodyTopY})
		// Bottom face
		bs.coastalGranite.AddQuad(ib0, ib1, ob1, ob0, [2]float64{0, 0}, [2]float64{segLen, 0}, [2]float64{segLen, wallThickBot}, [2]float64{0, wallThickBot})
		if i == 0 {
			bs.coastalGranite.AddQuad(ib0, ob0, ot0, it0, [2]float64{0, 0}, [2]float64{wallThickBot, 0}, [2]float64{wallThickTop, bodyTopY}, [2]float64{0, bodyTopY})
		}
		if i == segs-1 {
			bs.coastalGranite.AddQuad(ob1, ib1, it1, ot1, [2]float64{0, 0}, [2]float64{wallThickBot, 0}, [2]float64{wallThickTop, bodyTopY}, [2]float64{0, bodyTopY})
		}

		// Overhanging wave-splash slate coping cap.
		cIn := rInTop - 0.08
		cOut := rOutTop + 0.22
		cbI0, cbI1 := ptArc(a0, cIn, bodyTopY), ptArc(a1, cIn, bodyTopY)
		cbO0, cbO1 := ptArc(a0, cOut, bodyTopY), ptArc(a1, cOut, bodyTopY)
		ctI0, ctI1 := ptArc(a0, cIn, h), ptArc(a1, cIn, h)
		ctO0, ctO1 := ptArc(a0, cOut+0.06, h), ptArc(a1, cOut+0.06, h)
		bs.slateRoof.AddQuad(cbO0, cbO1, ctO1, ctO0, [2]float64{0, 0}, [2]float64{segLen, 0}, [2]float64{segLen, copingH}, [2]float64{0, copingH})
		bs.slateRoof.AddQuad(cbI1, cbI0, ctI0, ctI1, [2]float64{0, 0}, [2]float64{segLen, 0}, [2]float64{segLen, copingH}, [2]float64{0, copingH})
		bs.slateRoof.AddQuad(ctO0, ctO1, ctI1, ctI0, [2]float64{0, 0}, [2]float64{segLen, 0}, [2]float64{segLen, cOut - cIn}, [2]float64{0, cOut - cIn})
		bs.slateRoof.AddQuad(cbI0, cbI1, cbO1, cbO0, [2]float64{0, 0}, [2]float64{segLen, 0}, [2]float64{segLen, cOut - cIn}, [2]float64{0, cOut - cIn})
		if i == 0 {
			bs.slateRoof.AddQuad(cbI0, cbO0, ctO0, ctI0, [2]float64{0, 0}, [2]float64{cOut - cIn, 0}, [2]float64{cOut - cIn, copingH}, [2]float64{0, copingH})
		}
		if i == segs-1 {
			bs.slateRoof.AddQuad(cbO1, cbI1, ctI1, ctO1, [2]float64{0, 0}, [2]float64{cOut - cIn, 0}, [2]float64{cOut - cIn, copingH}, [2]float64{0, copingH})
		}

		// Seaward rip-rap toe apron boulders.
		if i%2 == 0 {
			midA := 0.5 * (a0 + a1)
			bp := ptArc(midA, rOutBot+0.32+rng.RangeF(-0.08, 0.10), apronH*0.42)
			bs.coastalGranite.AddEllipsoid(bp[0], bp[1], bp[2], 0.42+rng.RangeF(-0.06, 0.08), apronH*0.52, 0.38, 4, 7)
		}
	}

	// Cast-iron mooring bollards along the quay top.
	bollardCount := max(3, int(math.Round(w/2.6)))
	for i := range bollardCount {
		frac := (float64(i) + 0.5) / float64(bollardCount)
		ang := (frac - 0.5) * arcSpan * 0.86
		p := ptArc(ang, curveR-wallThickTop*0.10, h)
		bs.rustedIron.AddCylinderY(p[0], p[2], h, h+0.08, 0.24, 0.22, 12, true, true)
		bs.rustedIron.AddCylinderY(p[0], p[2], h+0.08, h+0.46, 0.14, 0.16, 12, false, true)
		bs.rustedIron.AddCylinderY(p[0], p[2], h+0.46, h+0.56, 0.20, 0.18, 12, true, true)
		bs.marineBrass.AddEllipsoid(p[0], h+0.56, p[2], 0.10, 0.04, 0.10, 4, 8)
	}
}

// ============================================================================
// Preset 5: lifeboat-davit
// ============================================================================

func hrbrBuildLifeboatDavit(bs *hrbrBuilders, w, d, h float64, rng *hrbrRNG) {
	spanX := w * 0.72
	baseZ := -d * 0.26
	overhangZ := d * 0.20
	boatY := h * 0.36
	topY := h * 0.96

	// Paired steel gooseneck davit cranes on stone quay plinths.
	for _, sx := range []float64{-1, 1} {
		dx := sx * spanX * 0.5
		// Granite quay pad and bolted steel soleplate.
		bs.coastalGranite.AddBox(dx-0.46, dx+0.46, 0, 0.22, baseZ-0.46, baseZ+0.46)
		bs.rustedIron.AddBox(dx-0.36, dx+0.36, 0.22, 0.32, baseZ-0.36, baseZ+0.36)

		// Curved gooseneck davit arm built from joined heavy tubular segments.
		pts := [][3]float64{
			{dx, 0.32, baseZ},
			{dx, h * 0.44, baseZ + 0.04},
			{dx, h * 0.76, baseZ + (overhangZ-baseZ)*0.34},
			{dx, h * 0.93, baseZ + (overhangZ-baseZ)*0.76},
			{dx, topY, overhangZ},
		}
		for i := 0; i < len(pts)-1; i++ {
			bs.rustedIron.AddStrut(pts[i], pts[i+1], 0.11-float64(i)*0.012, 10)
		}
		// Rear angled hydraulic/brace strut and hand-crank winch drum.
		bs.rustedIron.AddStrut([3]float64{dx, 0.32, baseZ - 0.30}, [3]float64{dx, h * 0.58, baseZ + 0.12}, 0.055, 8)
		bs.marineBrass.addConeAxisZ(dx, 1.05, baseZ-0.28, baseZ-0.06, 0.14, 0.14, 12, true, true)
		bs.rustedIron.AddCylinderY(dx, overhangZ, topY-0.14, topY+0.06, 0.12, 0.10, 10, true, true)

		// Suspension steel wire falls and pulley block down to the lifeboat lifting hooks.
		hookX := dx * 0.88
		bs.rustedIron.AddStrut([3]float64{dx, topY - 0.06, overhangZ}, [3]float64{hookX, boatY + 0.72, overhangZ}, 0.020, 6)
		bs.marineBrass.AddBox(hookX-0.07, hookX+0.07, boatY+0.56, boatY+0.78, overhangZ-0.06, overhangZ+0.06)
	}

	// Horizontal steel tie-beam linking the two davit posts.
	bs.rustedIron.AddStrut([3]float64{-spanX * 0.5, 0.88, baseZ}, [3]float64{spanX * 0.5, 0.88, baseZ}, 0.048, 8)

	// Suspended clinker-built double-ended wooden rescue lifeboat.
	boatLen := w * 0.88
	boatBeam := min(d*0.48, 1.55)
	boatDepth := min(h*0.24, 0.86)
	hullSegs := 12
	strakes := 4
	keelY := boatY

	hullWidthAt := func(u, v float64) float64 {
		// u in [-1, 1] along X (bow/stern taper), v in [0, 1] keel to gunwale.
		longTaper := math.Pow(max(0, 1-u*u), 0.62)
		vertFlare := 0.25 + 0.75*math.Pow(v, 0.55)
		return boatBeam * 0.5 * longTaper * vertFlare
	}

	for s := range strakes {
		v0 := float64(s) / float64(strakes)
		v1 := float64(s+1) / float64(strakes)
		y0 := keelY + boatDepth*v0
		y1 := keelY + boatDepth*v1
		lapOut := float64(s) * 0.012
		mat := &bs.weatheredTimber
		if s == strakes-1 {
			mat = &bs.masonryStripe // painted rescue sheer strake
		}
		for i := range hullSegs {
			u0 := -1.0 + 2.0*float64(i)/float64(hullSegs)
			u1 := -1.0 + 2.0*float64(i+1)/float64(hullSegs)
			x0, x1 := u0*boatLen*0.5, u1*boatLen*0.5
			sheer0 := 0.14 * u0 * u0
			sheer1 := 0.14 * u1 * u1
			w00 := hullWidthAt(u0, v0) + lapOut
			w10 := hullWidthAt(u1, v0) + lapOut
			w01 := hullWidthAt(u0, v1) + lapOut
			w11 := hullWidthAt(u1, v1) + lapOut
			for _, side := range []float64{-1, 1} {
				p00 := [3]float64{x0, y0 + sheer0, overhangZ + side*w00}
				p10 := [3]float64{x1, y0 + sheer1, overhangZ + side*w10}
				p11 := [3]float64{x1, y1 + sheer1, overhangZ + side*w11}
				p01 := [3]float64{x0, y1 + sheer0, overhangZ + side*w01}
				if side > 0 {
					mat.AddQuad(p00, p10, p11, p01, [2]float64{0, 0}, [2]float64{0.5, 0}, [2]float64{0.5, 0.25}, [2]float64{0, 0.25})
					// Inner hull lining
					bs.weatheredTimber.AddQuad(p01, p11, p10, p00, [2]float64{0, 0}, [2]float64{0.5, 0}, [2]float64{0.5, 0.25}, [2]float64{0, 0.25})
				} else {
					mat.AddQuad(p10, p00, p01, p11, [2]float64{0, 0}, [2]float64{0.5, 0}, [2]float64{0.5, 0.25}, [2]float64{0, 0.25})
					bs.weatheredTimber.AddQuad(p11, p01, p00, p10, [2]float64{0, 0}, [2]float64{0.5, 0}, [2]float64{0.5, 0.25}, [2]float64{0, 0.25})
				}
			}
		}
	}

	// Timber keel bar, rowing thwarts (benches), and stowed wooden oars.
	bs.weatheredTimber.AddBox(-boatLen*0.44, boatLen*0.44, keelY-0.06, keelY+0.06, overhangZ-0.05, overhangZ+0.05)
	for _, tx := range []float64{-0.26, 0.0, 0.26} {
		bw := hullWidthAt(tx, 0.72) * 0.92
		bs.weatheredTimber.AddBox(tx*boatLen*0.5-0.14, tx*boatLen*0.5+0.14, keelY+boatDepth*0.64, keelY+boatDepth*0.70, overhangZ-bw, overhangZ+bw)
	}
	for _, oz := range []float64{-0.18, 0.18} {
		oarTilt := rng.RangeF(-0.02, 0.02)
		bs.weatheredTimber.AddStrut([3]float64{-boatLen * 0.34, keelY + boatDepth*0.76, overhangZ + oz + oarTilt},
			[3]float64{boatLen * 0.34, keelY + boatDepth*0.76, overhangZ + oz - oarTilt}, 0.026, 6)
	}
}

// ============================================================================
// Preset 6: harbor-crane
// ============================================================================

func hrbrBuildHarborCrane(bs *hrbrBuilders, w, d, h float64, rng *hrbrRNG) {
	portalW := w * 0.74
	portalD := min(w*0.74, d*0.52)
	portalH := h * 0.34
	slewY := portalH + 0.38
	cabTopY := slewY + h*0.24

	// 4-legged riveted steel portal gantry on rail bogie shoes grounded at Y = 0.
	hpw, hpd := portalW*0.5, portalD*0.5
	topPW, topPD := hpw*0.68, hpd*0.68
	for _, sx := range []float64{-1, 1} {
		// Rail bogie beam along Z.
		bs.rustedIron.AddBox(sx*hpw-0.24, sx*hpw+0.24, 0, 0.28, -hpd-0.22, hpd+0.22)
		for _, sz := range []float64{-1, 1} {
			// Tapered portal leg.
			bs.rustedIron.AddStrut([3]float64{sx * hpw, 0.24, sz * hpd}, [3]float64{sx * topPW, portalH, sz * topPD}, 0.16, 8)
		}
		// Side X-bracing.
		bs.rustedIron.AddStrut([3]float64{sx * hpw, 0.42, -hpd}, [3]float64{sx * topPW, portalH - 0.15, topPD}, 0.055, 6)
		bs.rustedIron.AddStrut([3]float64{sx * hpw, 0.42, hpd}, [3]float64{sx * topPW, portalH - 0.15, -topPD}, 0.055, 6)
	}
	// Portal deck slab and slewing turret ring.
	bs.rustedIron.AddBox(-topPW-0.25, topPW+0.25, portalH-0.22, portalH+0.12, -topPD-0.25, topPD+0.25)
	bs.marineBrass.AddCylinderY(0, 0, portalH+0.12, slewY, min(topPW, topPD)*0.78, min(topPW, topPD)*0.74, 16, true, true)

	// Revolving machinery house, glazed operator cab, and heavy rear counterweight block.
	cabW := min(portalW*0.62, 2.2)
	cabD := min(d*0.34, 2.5)
	bs.masonryStripe.AddBox(-cabW*0.5, cabW*0.5, slewY, cabTopY, -cabD*0.55, cabD*0.35)
	// Front glazed operator bay (+Z).
	bs.rustedIron.AddBox(-cabW*0.46, cabW*0.46, slewY, slewY+(cabTopY-slewY)*0.42, cabD*0.35, cabD*0.62)
	bs.lanternGlass.AddBox(-cabW*0.42, cabW*0.42, slewY+(cabTopY-slewY)*0.42, cabTopY-0.12, cabD*0.35, cabD*0.60)
	bs.rustedIron.AddBox(-cabW*0.48, cabW*0.48, cabTopY-0.12, cabTopY+0.06, -cabD*0.58, cabD*0.64)
	// Rear concrete/granite counterweight ballast block (-Z).
	bs.coastalGranite.AddBox(-cabW*0.54, cabW*0.54, slewY+0.08, cabTopY-0.10, -cabD*0.92, -cabD*0.54)
	// Warning roof beacon on cab.
	bs.fresnelBeacon.AddCylinderY(0, cabD*0.18, cabTopY+0.06, cabTopY+0.24, 0.09, 0.08, 10, true, true)

	// A-frame gantry mast above the cab and angled lattice jib boom projecting forward (+Z).
	apexY := cabTopY + h*0.18
	for _, sx := range []float64{-1, 1} {
		bs.rustedIron.AddStrut([3]float64{sx * cabW * 0.34, cabTopY, -cabD * 0.28}, [3]float64{sx * 0.24, apexY, 0.0}, 0.075, 8)
		bs.rustedIron.AddStrut([3]float64{sx * cabW * 0.34, cabTopY, cabD * 0.24}, [3]float64{sx * 0.24, apexY, 0.0}, 0.075, 8)
	}
	bs.rustedIron.AddStrut([3]float64{-0.28, apexY, 0}, [3]float64{0.28, apexY, 0}, 0.07, 8)

	boomBaseY := slewY + 0.42
	boomBaseZ := cabD * 0.38
	boomTipY := h * 0.98
	boomTipZ := d * 0.56
	boomSegs := 6
	for _, sx := range []float64{-1, 1} {
		// Upper and lower boom chords.
		bs.rustedIron.AddStrut([3]float64{sx * 0.46, boomBaseY, boomBaseZ}, [3]float64{sx * 0.20, boomTipY - 0.32, boomTipZ}, 0.068, 8)
		bs.rustedIron.AddStrut([3]float64{sx * 0.46, boomBaseY + 0.62, boomBaseZ - 0.22}, [3]float64{sx * 0.20, boomTipY, boomTipZ}, 0.068, 8)
		// Tie-back stay cable from A-frame apex to boom tip.
		bs.rustedIron.AddStrut([3]float64{sx * 0.22, apexY, 0}, [3]float64{sx * 0.20, boomTipY, boomTipZ}, 0.030, 6)
	}
	for i := range boomSegs {
		t0 := float64(i) / float64(boomSegs)
		t1 := float64(i+1) / float64(boomSegs)
		w0 := 0.46*(1-t0) + 0.20*t0
		w1 := 0.46*(1-t1) + 0.20*t1
		zL0 := boomBaseZ*(1-t0) + boomTipZ*t0
		yL0 := boomBaseY*(1-t0) + (boomTipY-0.32)*t0
		zU1 := (boomBaseZ-0.22)*(1-t1) + boomTipZ*t1
		yU1 := (boomBaseY+0.62)*(1-t1) + boomTipY*t1
		for _, sx := range []float64{-1, 1} {
			bs.rustedIron.AddStrut([3]float64{sx * w0, yL0, zL0}, [3]float64{sx * w1, yU1, zU1}, 0.032, 6)
		}
		bs.rustedIron.AddStrut([3]float64{-w1, yU1, zU1}, [3]float64{w1, yU1, zU1}, 0.032, 6)
	}

	// Head sheave, suspended hoist cable, and heavy forged hook block.
	hookY := max(portalH*0.65, h*0.30+rng.RangeF(-0.15, 0.15))
	bs.marineBrass.addConeAxisZ(0, boomTipY-0.12, boomTipZ-0.08, boomTipZ+0.08, 0.22, 0.22, 12, true, true)
	bs.rustedIron.AddStrut([3]float64{0, boomTipY - 0.14, boomTipZ}, [3]float64{0, hookY + 0.46, boomTipZ}, 0.026, 6)
	bs.masonryStripe.AddBox(-0.18, 0.18, hookY+0.12, hookY+0.52, boomTipZ-0.14, boomTipZ+0.14)
	bs.rustedIron.AddCylinderY(0, boomTipZ, hookY-0.06, hookY+0.12, 0.055, 0.055, 8, true, false)
	bs.rustedIron.AddStrut([3]float64{0, hookY - 0.06, boomTipZ}, [3]float64{0.14, hookY - 0.24, boomTipZ}, 0.048, 8)
	bs.rustedIron.AddStrut([3]float64{0.14, hookY - 0.24, boomTipZ}, [3]float64{0.02, hookY - 0.36, boomTipZ}, 0.044, 8)
	bs.rustedIron.AddStrut([3]float64{0.02, hookY - 0.36, boomTipZ}, [3]float64{-0.12, hookY - 0.24, boomTipZ}, 0.036, 8)
}

// ============================================================================
// Preset 7: anchor-monument
// ============================================================================

func hrbrBuildAnchorMonument(bs *hrbrBuilders, w, d, h float64, rng *hrbrRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := h * 0.22

	// Stepped coastal granite quay plinth grounded at Y = 0.
	bs.coastalGranite.AddBox(-hw, hw, 0, plinthH*0.52, -hd, hd)
	bs.coastalGranite.AddBox(-hw*0.86, hw*0.86, plinthH*0.52, plinthH, -hd*0.84, hd*0.84)
	// Brass dedication plaque on the +Z plinth face.
	bs.marineBrass.AddBox(-hw*0.32, hw*0.32, plinthH*0.26, plinthH*0.76, hd*0.82, hd*0.87)

	// Heavy weathered oak cradle timbers supporting the admiralty anchor.
	cradleY := plinthH + 0.24
	for _, sx := range []float64{-1, 1} {
		bs.weatheredTimber.AddBox(sx*hw*0.42-0.14, sx*hw*0.42+0.14, plinthH, cradleY, -hd*0.56, hd*0.56)
	}
	bs.weatheredTimber.AddBox(-hw*0.62, hw*0.62, plinthH, plinthH+0.16, -0.14, 0.14)

	// Oversized forged iron admiralty anchor leaning upright in the cradle.
	anchorBaseY := cradleY + 0.12
	shankTopY := h * 0.88
	tiltZ := -0.18
	shankBot := [3]float64{0, anchorBaseY + 0.16, 0.12}
	shankTop := [3]float64{0, shankTopY, tiltZ}
	bs.rustedIron.AddStrut(shankBot, shankTop, 0.11, 10)
	// Crown collar at bottom of shank.
	bs.rustedIron.AddEllipsoid(shankBot[0], shankBot[1]-0.06, shankBot[2], 0.18, 0.14, 0.18, 5, 10)

	// Curved anchor arms and triangular forged flukes on both sides (-X / +X).
	armSpan := w * 0.40
	for _, sx := range []float64{-1, 1} {
		p0 := shankBot
		p1 := [3]float64{sx * armSpan * 0.48, anchorBaseY + 0.18, 0.12}
		p2 := [3]float64{sx * armSpan * 0.84, anchorBaseY + 0.56, 0.08}
		p3 := [3]float64{sx * armSpan * 0.96, anchorBaseY + 0.98, 0.04}
		bs.rustedIron.AddStrut(p0, p1, 0.095, 8)
		bs.rustedIron.AddStrut(p1, p2, 0.085, 8)
		bs.rustedIron.AddStrut(p2, p3, 0.072, 8)
		// Broad palm/fluke blade at the arm tip.
		bs.rustedIron.AddTaperedBox(p3[0]-sx*0.04, p3[2], p3[1]-0.18, p3[1]+0.24, 0.34, 0.14, 0.06, 0.06)
	}

	// Timber-and-iron cross stock perpendicular to the arms near the top of the shank.
	stockY := shankTopY - (shankTopY-anchorBaseY)*0.16
	stockZ := tiltZ * 0.80
	bs.weatheredTimber.AddBox(-0.12, 0.12, stockY-0.11, stockY+0.11, stockZ-d*0.36, stockZ+d*0.36)
	for _, sz := range []float64{-1, 1} {
		bs.rustedIron.AddBox(-0.13, 0.13, stockY-0.12, stockY+0.12, stockZ+sz*d*0.26-0.05, stockZ+sz*d*0.26+0.05)
	}

	// Forged anchor ring shackle at top.
	ringY := shankTopY + 0.18
	bs.rustedIron.AddTorusY(0, ringY, tiltZ, 0.22, 0.055, 16, 8)

	// Draped heavy stud-link anchor chain cascading from the ring down onto the granite plinth.
	links := 9
	for i := range links {
		t := float64(i) / float64(links-1)
		lx := -hw*0.18 - t*hw*0.58 + rng.RangeF(-0.02, 0.02)
		ly := ringY*(1-t)*(1-t) + (plinthH+0.12)*(1-(1-t)*(1-t))
		lz := tiltZ*(1-t) + hd*0.42*t
		bs.rustedIron.AddTorusY(lx, max(plinthH+0.06, ly), lz, 0.11, 0.036, 12, 6)
	}
}

// ============================================================================
// Preset 8: coastal-headland (complete curated rocky headland vignette)
// ============================================================================

func hrbrBuildCoastalHeadland(bs *hrbrBuilders, w, d, h float64, rng *hrbrRNG) {
	hw, hd := w*0.5, d*0.5
	cliffH := h * 0.18

	// Multi-tiered sculpted rocky headland cliff base grounded flush at Y = 0.
	tiers := 3
	for t := range tiers {
		frac := float64(t) / float64(tiers)
		y0 := cliffH * frac
		y1 := cliffH * (frac + 1.0/float64(tiers))
		rBot := min(hw, hd) * (1.02 - frac*0.18)
		rTop := min(hw, hd) * (0.90 - frac*0.16)
		bs.coastalGranite.AddCylinderY(0, -hd*0.04, y0, y1, rBot, rTop, 14, true, t == tiers-1)
	}
	// Craggy basalt/granite headland boulders ringing the cliff skirt.
	for i := range 12 {
		ang := float64(i)/12.0*2*math.Pi + rng.RangeF(-0.12, 0.12)
		dist := min(hw, hd) * rng.RangeF(0.76, 0.94)
		bx := math.Cos(ang) * dist
		bz := math.Sin(ang)*dist - hd*0.04
		br := rng.RangeF(0.95, 1.65)
		bh := cliffH * rng.RangeF(0.45, 0.92)
		bs.coastalGranite.AddEllipsoid(bx, bh*0.46, bz, br, bh*0.54, br*0.85, 5, 8)
	}
	// Paved slate headland courtyard plaza atop the cliff.
	bs.slateRoof.AddCylinderY(0, -hd*0.04, cliffH-0.04, cliffH+0.08, min(hw, hd)*0.68, min(hw, hd)*0.66, 16, false, true)
	plazaY := cliffH + 0.08

	placeSub := func(ox, oy, oz, yaw float64, build func(sub *hrbrBuilders)) {
		var sub hrbrBuilders
		build(&sub)
		hrbrMergeBuilders(bs, &sub, ox, oy, oz, yaw)
	}

	// 1. Hero lighthouse tower rising from the headland summit.
	towerH := max(10.0, h-plazaY)
	placeSub(-hw*0.14, plazaY, -hd*0.16, 0.22, func(sub *hrbrBuilders) {
		hrbrBuildLighthouseTower(sub, 4.8, 4.8, towerH, rng)
	})

	// 2. Keeper's foghorn shed beside the lighthouse.
	placeSub(hw*0.24, plazaY, -hd*0.06, -0.35, func(sub *hrbrBuilders) {
		hrbrBuildFoghornShed(sub, 4.2, 3.2, 3.6, rng)
	})

	// 3. Curved granite sea wall guarding the seaward (+Z) cliff apron.
	placeSub(0, 0, hd*0.44, 0, func(sub *hrbrBuilders) {
		hrbrBuildSeaWall(sub, w*0.52, 2.4, cliffH*0.92, rng)
	})

	// 4. Admiralty anchor monument on the front-left headland terrace.
	placeSub(-hw*0.36, plazaY, hd*0.24, 0.55, func(sub *hrbrBuilders) {
		hrbrBuildAnchorMonument(sub, 2.4, 1.9, 2.6, rng)
	})

	// 5. Navigation bell buoy anchored off the lower rocky point (+X/+Z).
	placeSub(hw*0.56, 0, hd*0.46, -0.40, func(sub *hrbrBuilders) {
		hrbrBuildBuoyBell(sub, 2.0, 2.0, 4.0, rng)
	})
}

// ============================================================================
// Public entrypoint: BuildHarbor + companion SceneDoc / YAML
// ============================================================================

// BuildHarbor generates a procedural coastal lighthouse, cliff beacon, or maritime
// navigation asset as a multi-material scenemodel.Built grounded flush on y = 0.
func BuildHarbor(opts HarborOptions) (*scenemodel.Built, HarborReport, error) {
	norm, err := hrbrResolveOptions(opts)
	if err != nil {
		return nil, HarborReport{}, err
	}

	rng := hrbrNewRNG(norm.seed)
	var bs hrbrBuilders

	switch norm.preset {
	case HarborTypeLighthouseTower:
		hrbrBuildLighthouseTower(&bs, norm.width, norm.depth, norm.height, rng)
	case HarborTypeFoghornShed:
		hrbrBuildFoghornShed(&bs, norm.width, norm.depth, norm.height, rng)
	case HarborTypeBuoyBell:
		hrbrBuildBuoyBell(&bs, norm.width, norm.depth, norm.height, rng)
	case HarborTypeSeaWall:
		hrbrBuildSeaWall(&bs, norm.width, norm.depth, norm.height, rng)
	case HarborTypeLifeboatDavit:
		hrbrBuildLifeboatDavit(&bs, norm.width, norm.depth, norm.height, rng)
	case HarborTypeHarborCrane:
		hrbrBuildHarborCrane(&bs, norm.width, norm.depth, norm.height, rng)
	case HarborTypeAnchorMonument:
		hrbrBuildAnchorMonument(&bs, norm.width, norm.depth, norm.height, rng)
	case HarborTypeCoastalHeadland:
		hrbrBuildCoastalHeadland(&bs, norm.width, norm.depth, norm.height, rng)
	default:
		return nil, HarborReport{}, fmt.Errorf("scene: unsupported harbor type %q", norm.preset)
	}

	// Ground flush to y = 0 across all material buffers.
	minY := math.Inf(1)
	for _, buf := range bs.allBufs() {
		for _, p := range buf.Pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, buf := range bs.allBufs() {
			for i := range buf.Pos {
				buf.Pos[i].Y += shift
			}
		}
	}

	pal := norm.palette
	type hrbrSlot struct {
		name string
		buf  *hrbrMeshBuf
		def  hrbrMatDef
	}
	slots := []hrbrSlot{
		{"masonry_primary", &bs.masonryPrimary, pal.masonryPrimary},
		{"masonry_stripe", &bs.masonryStripe, pal.masonryStripe},
		{"coastal_granite", &bs.coastalGranite, pal.coastalGranite},
		{"slate_roof", &bs.slateRoof, pal.slateRoof},
		{"weathered_copper", &bs.weatheredCopper, pal.weatheredCopper},
		{"marine_brass", &bs.marineBrass, pal.marineBrass},
		{"rusted_iron", &bs.rustedIron, pal.rustedIron},
		{"weathered_timber", &bs.weatheredTimber, pal.weatheredTimber},
		{"lantern_glass", &bs.lanternGlass, pal.lanternGlass},
		{"fresnel_beacon", &bs.fresnelBeacon, pal.fresnelBeacon},
	}

	var (
		parts       []scenemodel.Part
		usedMats    []string
		totalVerts  int
		totalTris   int
		hasUVs      = true
		hasTangents = true
		hasEmissive = false
		bounds      = scenecore4.Box{
			Min: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
			Max: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
		}
	)

	nextID := uint32(1)
	for _, sl := range slots {
		if len(sl.buf.Pos) == 0 || len(sl.buf.Idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.buf.Pos,
			Normals:   sl.buf.Nrm,
			UVs:       sl.buf.Uv,
			Indices:   authorwinding.FaceOutward(sl.buf.Pos, sl.buf.Nrm, sl.buf.Idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, HarborReport{}, fmt.Errorf("scene: harbor %s %s tangents: %w", norm.preset, sl.name, err)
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
		if sl.def.emissive.X > 0 || sl.def.emissive.Y > 0 || sl.def.emissive.Z > 0 {
			hasEmissive = true
		}

		mat := scenemodel.Material{
			Name:        sl.name,
			BaseColor:   sl.def.color,
			Roughness:   sl.def.roughness,
			Metallic:    sl.def.metallic,
			Emissive:    sl.def.emissive,
			DoubleSided: sl.def.doubleSided,
		}
		if sl.def.alphaBlend {
			mat.AlphaMode = render3d.AlphaBlend
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   mat,
		})
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, HarborReport{}, fmt.Errorf("scene: harbor %q produced no geometry", norm.preset)
	}

	nodeName := "harbor_" + strings.ReplaceAll(norm.preset, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, HarborReport{}, err
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	report := HarborReport{
		Type:        norm.preset,
		Style:       norm.style,
		Width:       scenescatter.Round6(bounds.Max[0] - bounds.Min[0]),
		Depth:       scenescatter.Round6(bounds.Max[2] - bounds.Min[2]),
		Height:      scenescatter.Round6(bounds.Max[1] - bounds.Min[1]),
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
		HasEmissive: hasEmissive,
	}
	return built, report, nil
}

// BuildHarborSceneDoc builds an NSGo Game v4 SceneDoc framing a generated coastal
// harbor or lighthouse GLB asset with maritime sky, fog, and beacon accent lighting.
func BuildHarborSceneDoc(glbRelPath string, report HarborReport) *sceneformat.SceneDoc {
	_, pal, err := hrbrResolvePalette(report.Style)
	if err != nil {
		_, pal, _ = hrbrResolvePalette(DefaultHarborStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	spanX := max(0.5, report.Bounds.Max[0]-report.Bounds.Min[0])
	spanY := max(0.5, report.Bounds.Max[1]-report.Bounds.Min[1])
	spanZ := max(0.5, report.Bounds.Max[2]-report.Bounds.Min[2])
	radius := 0.5 * math.Sqrt(spanX*spanX+spanY*spanY+spanZ*spanZ)
	dist := max(3.0, radius*2.55)

	az := 0.48
	el := 0.22
	camX := cx + dist*math.Sin(az)*math.Cos(el)
	camY := max(0.9, cy+dist*math.Sin(el))
	camZ := cz + dist*math.Cos(az)*math.Cos(el)
	camPitch, camYaw := hrbrLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(max(160.0, dist*12.0))

	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.84)

	keyInt := pal.keyInt
	rimInt := pal.rimInt
	beaconInt := pal.beaconInt

	modelID := "harbor_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    hrbrRoundF32(camX),
			Y:    hrbrRoundF32(camY),
			PosZ: hrbrRoundF32(camZ),
			RotX: hrbrRoundF32(camPitch),
			RotY: hrbrRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "coastal_sun",
			Name: "Coastal Sun Key",
			X:    hrbrRoundF32(cx - dist*0.72),
			Y:    hrbrRoundF32(cy + dist*1.12),
			PosZ: hrbrRoundF32(cz + dist*0.58),
			RotX: -0.68,
			RotY: -0.64,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "sea_rim",
			Name: "Sea Horizon Rim",
			X:    hrbrRoundF32(cx + dist*0.84),
			Y:    hrbrRoundF32(cy + dist*0.48),
			PosZ: hrbrRoundF32(cz - dist*0.80),
			RotX: -0.30,
			RotY: 2.38,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.rimHex,
				Intensity: &rimInt,
			},
		},
		{
			ID:   "beacon_glow",
			Name: "Fresnel Beacon Glow",
			X:    hrbrRoundF32(cx),
			Y:    hrbrRoundF32(max(1.2, report.Bounds.Min[1]+spanY*0.80)),
			PosZ: hrbrRoundF32(cz + spanZ*0.12),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.beaconHex,
				Intensity: &beaconInt,
				Range:     hrbrRoundF32(max(8.0, radius*3.5)),
			},
		},
		{
			ID:    modelID,
			Name:  "Harbor " + report.Type,
			Model: glbRelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Coastal Harbor - " + report.Type,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:    "gradient",
				Zenith:  pal.skyZenith,
				Horizon: pal.skyHorizon,
				Ground:  pal.skyGround,
			},
			AmbientColor:     pal.ambientHex,
			AmbientIntensity: &ambInt,
			IBLIntensity:     &iblInt,
			Fog: &sceneformat.FogDoc{
				Mode:          sceneformat.FogExp2,
				Color:         pal.fogHex,
				Density:       fogDensity,
				MaxOpacity:    &fogMaxOp,
				HeightEnabled: true,
				HeightBase:    0,
				HeightFalloff: 0.18,
				HeightDensity: fogDensity,
			},
			Tonemapping: "aces",
			Exposure:    &expVal,
		},
		Layers: []sceneformat.LayerDoc{
			{
				Name:    "main",
				Objects: objects,
			},
		},
	}
}

// BuildHarborSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated coastal lighthouse or maritime navigation asset.
func BuildHarborSceneYAML(glbRelPath string, report HarborReport) ([]byte, error) {
	doc := BuildHarborSceneDoc(glbRelPath, report)
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate harbor scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode harbor scene: %w", err)
	}
	return raw, nil
}

func hrbrLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	if uy > 1 {
		uy = 1
	} else if uy < -1 {
		uy = -1
	}
	pitch = math.Asin(uy)
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

func hrbrRoundF32(v float64) float32 {
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return float32(r)
}
