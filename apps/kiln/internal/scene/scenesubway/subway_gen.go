package scenesubway

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural metro / subway station and underground transit prop presets for BuildSubway.
const (
	SubwayTypeTurnstile       = "turnstile"
	SubwayTypeTicketKiosk     = "ticket-kiosk"
	SubwayTypePlatformBench   = "platform-bench"
	SubwayTypeTilePillar      = "tile-pillar"
	SubwayTypeRouteSign       = "route-sign"
	SubwayTypeSubwayCar       = "subway-car"
	SubwayTypeEscalatorBank   = "escalator-bank"
	SubwayTypeStationPlatform = "station-platform"
)

// Supported architectural and material styles for BuildSubway.
const (
	SubwayStyleNYCTile       = "nyc-tile"
	SubwayStyleTokyoModern   = "tokyo-modern"
	SubwayStyleLondonRetro   = "london-retro"
	SubwayStyleAbandonedRust = "abandoned-rust"
)

// Default parameters for procedural metro / subway asset generation.
const (
	DefaultSubwayType  = SubwayTypeTurnstile
	DefaultSubwayStyle = SubwayStyleNYCTile
	DefaultSubwaySeed  = int64(1)
)

// SubwayTypes returns all 8 supported subway preset names in canonical order.
func SubwayTypes() []string {
	return []string{
		SubwayTypeTurnstile,
		SubwayTypeTicketKiosk,
		SubwayTypePlatformBench,
		SubwayTypeTilePillar,
		SubwayTypeRouteSign,
		SubwayTypeSubwayCar,
		SubwayTypeEscalatorBank,
		SubwayTypeStationPlatform,
	}
}

// SubwayStyles returns all 4 supported subway architectural style names in canonical order.
func SubwayStyles() []string {
	return []string{
		SubwayStyleNYCTile,
		SubwayStyleTokyoModern,
		SubwayStyleLondonRetro,
		SubwayStyleAbandonedRust,
	}
}

// SubwayOptions configures procedural metro / subway station and transit prop generation.
// All assets rest flush on Y = 0 and face +Z.
type SubwayOptions struct {
	Type   string  `json:"type"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// SubwayReport summarizes a generated procedural subway station or transit prop asset.
type SubwayReport struct {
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
	HasTangents bool           `json:"hasTangents"`
}

type subwMatDef struct {
	color        math3d.Vec4
	roughness    float32
	metallic     float32
	emissive     math3d.Vec3
	transmission float32
}

type subwPalette struct {
	ceramicTile  subwMatDef
	tileTrim     subwMatDef
	brushedSteel subwMatDef
	darkIron     subwMatDef
	concrete     subwMatDef
	safetyYellow subwMatDef
	oakWood      subwMatDef
	rubberDark   subwMatDef
	tintedGlass  subwMatDef
	lightboxGlow subwMatDef
	ledGreen     subwMatDef
	ledRed       subwMatDef
	keyLightHex  string
	fillLightHex string
	fogHex       string
	zenithHex    string
	horizonHex   string
}

type subwResolvedOpts struct {
	assetType string
	style     string
	width     float64
	depth     float64
	height    float64
	seed      int64
	palette   subwPalette
}

func subwDefaultDims(assetType string) (w, d, h float64) {
	switch assetType {
	case SubwayTypeTurnstile:
		return 2.85, 1.35, 1.08
	case SubwayTypeTicketKiosk:
		return 1.16, 0.84, 2.18
	case SubwayTypePlatformBench:
		return 2.40, 0.68, 0.86
	case SubwayTypeTilePillar:
		return 0.68, 0.68, 3.40
	case SubwayTypeRouteSign:
		return 2.60, 0.28, 1.45
	case SubwayTypeSubwayCar:
		return 2.96, 14.80, 3.65
	case SubwayTypeEscalatorBank:
		return 2.45, 6.80, 3.50
	case SubwayTypeStationPlatform:
		return 9.60, 6.40, 3.80
	default:
		return 2.40, 1.40, 2.20
	}
}

func subwHexColor(hex string) math3d.Vec4 {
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

func subwHexEmissive(hex string, strength float32) math3d.Vec3 {
	c := subwHexColor(hex)
	return math3d.Vec3{X: c.X * strength, Y: c.Y * strength, Z: c.Z * strength}
}

func subwResolvePalette(style string) (subwPalette, bool) {
	switch style {
	case SubwayStyleNYCTile:
		return subwPalette{
			ceramicTile:  subwMatDef{color: subwHexColor("#e4e0d4"), roughness: 0.26, metallic: 0.0},
			tileTrim:     subwMatDef{color: subwHexColor("#1d5fa8"), roughness: 0.30, metallic: 0.08},
			brushedSteel: subwMatDef{color: subwHexColor("#b4bcc4"), roughness: 0.30, metallic: 0.90},
			darkIron:     subwMatDef{color: subwHexColor("#222a26"), roughness: 0.50, metallic: 0.82},
			concrete:     subwMatDef{color: subwHexColor("#686a6c"), roughness: 0.88, metallic: 0.0},
			safetyYellow: subwMatDef{color: subwHexColor("#f0b818"), roughness: 0.44, metallic: 0.0},
			oakWood:      subwMatDef{color: subwHexColor("#7a502c"), roughness: 0.68, metallic: 0.0},
			rubberDark:   subwMatDef{color: subwHexColor("#1a1c1e"), roughness: 0.78, metallic: 0.0},
			tintedGlass:  subwMatDef{color: subwHexColor("#1d3342"), roughness: 0.08, metallic: 0.14, transmission: 0.46},
			lightboxGlow: subwMatDef{color: subwHexColor("#f4f8ff"), roughness: 0.22, metallic: 0.0, emissive: subwHexEmissive("#e6f0ff", 2.8)},
			ledGreen:     subwMatDef{color: subwHexColor("#28e868"), roughness: 0.20, metallic: 0.0, emissive: subwHexEmissive("#24e860", 3.4)},
			ledRed:       subwMatDef{color: subwHexColor("#ff3028"), roughness: 0.20, metallic: 0.0, emissive: subwHexEmissive("#ff2820", 3.4)},
			keyLightHex:  "#e8f0ff",
			fillLightHex: "#ffdca8",
			fogHex:       "#141a22",
			zenithHex:    "#0a0e14",
			horizonHex:   "#1a222c",
		}, true
	case SubwayStyleTokyoModern:
		return subwPalette{
			ceramicTile:  subwMatDef{color: subwHexColor("#edf1f5"), roughness: 0.18, metallic: 0.04},
			tileTrim:     subwMatDef{color: subwHexColor("#1ca878"), roughness: 0.24, metallic: 0.16},
			brushedSteel: subwMatDef{color: subwHexColor("#cdd4dc"), roughness: 0.22, metallic: 0.94},
			darkIron:     subwMatDef{color: subwHexColor("#2c323b"), roughness: 0.36, metallic: 0.86},
			concrete:     subwMatDef{color: subwHexColor("#8a9098"), roughness: 0.76, metallic: 0.0},
			safetyYellow: subwMatDef{color: subwHexColor("#ffd21e"), roughness: 0.36, metallic: 0.0},
			oakWood:      subwMatDef{color: subwHexColor("#b28a58"), roughness: 0.56, metallic: 0.0},
			rubberDark:   subwMatDef{color: subwHexColor("#1f2228"), roughness: 0.72, metallic: 0.0},
			tintedGlass:  subwMatDef{color: subwHexColor("#22445c"), roughness: 0.06, metallic: 0.16, transmission: 0.54},
			lightboxGlow: subwMatDef{color: subwHexColor("#ffffff"), roughness: 0.16, metallic: 0.0, emissive: subwHexEmissive("#f0f8ff", 3.4)},
			ledGreen:     subwMatDef{color: subwHexColor("#18f09c"), roughness: 0.18, metallic: 0.0, emissive: subwHexEmissive("#18f09c", 3.8)},
			ledRed:       subwMatDef{color: subwHexColor("#ff2c54"), roughness: 0.18, metallic: 0.0, emissive: subwHexEmissive("#ff2c54", 3.6)},
			keyLightHex:  "#f5faff",
			fillLightHex: "#bce4ff",
			fogHex:       "#18202c",
			zenithHex:    "#0e141e",
			horizonHex:   "#222e3d",
		}, true
	case SubwayStyleLondonRetro:
		return subwPalette{
			ceramicTile:  subwMatDef{color: subwHexColor("#e2d4b8"), roughness: 0.28, metallic: 0.0},
			tileTrim:     subwMatDef{color: subwHexColor("#a82024"), roughness: 0.26, metallic: 0.10},
			brushedSteel: subwMatDef{color: subwHexColor("#9fa4a8"), roughness: 0.36, metallic: 0.86},
			darkIron:     subwMatDef{color: subwHexColor("#1c2434"), roughness: 0.44, metallic: 0.84},
			concrete:     subwMatDef{color: subwHexColor("#625e56"), roughness: 0.86, metallic: 0.0},
			safetyYellow: subwMatDef{color: subwHexColor("#e0a618"), roughness: 0.46, metallic: 0.0},
			oakWood:      subwMatDef{color: subwHexColor("#683c20"), roughness: 0.62, metallic: 0.0},
			rubberDark:   subwMatDef{color: subwHexColor("#1e1b1a"), roughness: 0.80, metallic: 0.0},
			tintedGlass:  subwMatDef{color: subwHexColor("#223438"), roughness: 0.10, metallic: 0.12, transmission: 0.44},
			lightboxGlow: subwMatDef{color: subwHexColor("#fff0d0"), roughness: 0.24, metallic: 0.0, emissive: subwHexEmissive("#ffe4b0", 2.7)},
			ledGreen:     subwMatDef{color: subwHexColor("#34d862"), roughness: 0.22, metallic: 0.0, emissive: subwHexEmissive("#30d85c", 3.0)},
			ledRed:       subwMatDef{color: subwHexColor("#e82424"), roughness: 0.22, metallic: 0.0, emissive: subwHexEmissive("#e82424", 3.2)},
			keyLightHex:  "#ffe8c4",
			fillLightHex: "#a8c0e0",
			fogHex:       "#1c1816",
			zenithHex:    "#100d0c",
			horizonHex:   "#26201c",
		}, true
	case SubwayStyleAbandonedRust:
		return subwPalette{
			ceramicTile:  subwMatDef{color: subwHexColor("#8e8878"), roughness: 0.72, metallic: 0.0},
			tileTrim:     subwMatDef{color: subwHexColor("#5e4832"), roughness: 0.78, metallic: 0.18},
			brushedSteel: subwMatDef{color: subwHexColor("#6e5c50"), roughness: 0.68, metallic: 0.68},
			darkIron:     subwMatDef{color: subwHexColor("#3c2b22"), roughness: 0.76, metallic: 0.64},
			concrete:     subwMatDef{color: subwHexColor("#4c4c48"), roughness: 0.94, metallic: 0.0},
			safetyYellow: subwMatDef{color: subwHexColor("#9c7824"), roughness: 0.76, metallic: 0.0},
			oakWood:      subwMatDef{color: subwHexColor("#463526"), roughness: 0.90, metallic: 0.0},
			rubberDark:   subwMatDef{color: subwHexColor("#22201e"), roughness: 0.88, metallic: 0.0},
			tintedGlass:  subwMatDef{color: subwHexColor("#2c3430"), roughness: 0.34, metallic: 0.08, transmission: 0.24},
			lightboxGlow: subwMatDef{color: subwHexColor("#c8be96"), roughness: 0.42, metallic: 0.0, emissive: subwHexEmissive("#b8a870", 1.2)},
			ledGreen:     subwMatDef{color: subwHexColor("#3a7848"), roughness: 0.36, metallic: 0.0, emissive: subwHexEmissive("#348a44", 1.1)},
			ledRed:       subwMatDef{color: subwHexColor("#a83424"), roughness: 0.34, metallic: 0.0, emissive: subwHexEmissive("#c8321e", 1.8)},
			keyLightHex:  "#b8c2a8",
			fillLightHex: "#8c6444",
			fogHex:       "#121410",
			zenithHex:    "#080a08",
			horizonHex:   "#1a1d18",
		}, true
	default:
		return subwPalette{}, false
	}
}

func subwIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func subwResolveOpts(opts SubwayOptions) (subwResolvedOpts, error) {
	assetType := strings.ToLower(strings.TrimSpace(opts.Type))
	if assetType == "" {
		assetType = DefaultSubwayType
	}
	validType := false
	for _, t := range SubwayTypes() {
		if assetType == t {
			validType = true
			break
		}
	}
	if !validType {
		return subwResolvedOpts{}, fmt.Errorf("scene: unsupported subway type %q (want one of: %s)", opts.Type, strings.Join(SubwayTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultSubwayStyle
	}
	palette, ok := subwResolvePalette(style)
	if !ok {
		return subwResolvedOpts{}, fmt.Errorf("scene: unsupported subway style %q (want one of: %s)", opts.Style, strings.Join(SubwayStyles(), ", "))
	}

	defW, defD, defH := subwDefaultDims(assetType)
	w := opts.Width
	if w == 0 {
		w = defW
	} else if !subwIsPositiveFinite(w) {
		return subwResolvedOpts{}, fmt.Errorf("scene: subway width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defD
	} else if !subwIsPositiveFinite(d) {
		return subwResolvedOpts{}, fmt.Errorf("scene: subway depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defH
	} else if !subwIsPositiveFinite(h) {
		return subwResolvedOpts{}, fmt.Errorf("scene: subway height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultSubwaySeed
	}

	return subwResolvedOpts{
		assetType: assetType,
		style:     style,
		width:     w,
		depth:     d,
		height:    h,
		seed:      seed,
		palette:   palette,
	}, nil
}

// subwRNG is a deterministic xorshift64* PRNG for subway prop variation.
type subwRNG struct {
	state uint64
}

func subwNewRNG(seed int64) *subwRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &subwRNG{state: s}
}

func (r *subwRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *subwRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *subwRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// subwMeshBuilder accumulates indexed triangle geometry with world-scale UVs and unit normals.
type subwMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func subwNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func subwCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func subwSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func subwAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func subwScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func subwClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func subwTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *subwMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *subwMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := subwNormalize3(n)
	i0 := b.AddVertex(p0, nn, subwTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, subwTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, subwTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *subwMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := subwNormalize3(n)
	i0 := b.AddVertex(p0, nn, subwTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, subwTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, subwTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, subwTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

// addBox emits a closed axis-aligned box [x0,x1] x [y0,y1] x [z0,z1].
func (b *subwMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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

// addRotatedBoxY emits a box centered at (cx, cz) spanning [y0, y1] rotated around Y by yawRad.
func (b *subwMeshBuilder) AddRotatedBoxY(cx, cz, sx, sz, y0, y1, yawRad float64) {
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

// addTaperedBox emits a closed frustum box centered at (cx, cz) from y0 (sx0, sz0) to y1 (sx1, sz1).
func (b *subwMeshBuilder) AddTaperedBox(cx, cz, y0, y1, sx0, sz0, sx1, sz1 float64) {
	if y1 <= y0+1e-7 || (sx0 <= 1e-7 && sx1 <= 1e-7) || (sz0 <= 1e-7 && sz1 <= 1e-7) {
		return
	}
	hx0, hz0 := sx0*0.5, sz0*0.5
	hx1, hz1 := sx1*0.5, sz1*0.5
	b0 := [3]float64{cx - hx0, y0, cz + hz0}
	b1 := [3]float64{cx + hx0, y0, cz + hz0}
	b2 := [3]float64{cx + hx0, y0, cz - hz0}
	b3 := [3]float64{cx - hx0, y0, cz - hz0}
	t0 := [3]float64{cx - hx1, y1, cz + hz1}
	t1 := [3]float64{cx + hx1, y1, cz + hz1}
	t2 := [3]float64{cx + hx1, y1, cz - hz1}
	t3 := [3]float64{cx - hx1, y1, cz - hz1}
	b.AddQuad(t0, t1, t2, t3, [3]float64{0, 1, 0})
	b.AddQuad(b3, b2, b1, b0, [3]float64{0, -1, 0})
	addSide := func(p0, p1, p2, p3 [3]float64) {
		n := subwCross3(subwSub3(p1, p0), subwSub3(p3, p0))
		b.AddQuad(p0, p1, p2, p3, n)
	}
	addSide(b0, b1, t1, t0)
	addSide(b1, b2, t2, t1)
	addSide(b2, b3, t3, t2)
	addSide(b3, b0, t0, t3)
}

// addSlopedPrismZ emits a closed sloped rectangular beam spanning X in [x0,x1]
// whose bottom/top profiles run from (z0, y0Bot..y0Top) to (z1, y1Bot..y1Top).
func (b *subwMeshBuilder) addSlopedPrismZ(x0, x1, z0, y0Bot, y0Top, z1, y1Bot, y1Top float64) {
	if x1 <= x0+1e-7 || math.Abs(z1-z0) < 1e-7 {
		return
	}
	if z0 > z1 {
		z0, z1 = z1, z0
		y0Bot, y1Bot = y1Bot, y0Bot
		y0Top, y1Top = y1Top, y0Top
	}
	p000 := [3]float64{x0, y0Bot, z0}
	p100 := [3]float64{x1, y0Bot, z0}
	p110 := [3]float64{x1, y0Top, z0}
	p010 := [3]float64{x0, y0Top, z0}
	p001 := [3]float64{x0, y1Bot, z1}
	p101 := [3]float64{x1, y1Bot, z1}
	p111 := [3]float64{x1, y1Top, z1}
	p011 := [3]float64{x0, y1Top, z1}

	addFace := func(a, c0, c1, d [3]float64) {
		n := subwCross3(subwSub3(c0, a), subwSub3(d, a))
		b.AddQuad(a, c0, c1, d, n)
	}
	// Top, bottom, front (+Z = z1), back (-Z = z0), right (+X), left (-X).
	addFace(p011, p111, p110, p010)
	addFace(p000, p100, p101, p001)
	addFace(p001, p101, p111, p011)
	addFace(p100, p000, p010, p110)
	addFace(p101, p100, p110, p111)
	addFace(p000, p001, p011, p010)
}

// addCylinderY emits a closed vertical cylinder or frustum along Y.
func (b *subwMeshBuilder) AddCylinderY(cx, cz, y0, y1, r0, r1 float64, segs int) {
	if segs < 5 || y1 <= y0+1e-7 || (r0 <= 1e-7 && r1 <= 1e-7) {
		return
	}
	dy := y1 - y0
	dr := r0 - r1
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
		p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
		p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
		p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}
		am := 0.5 * (a0 + a1)
		n := subwNormalize3([3]float64{math.Cos(am) * dy, dr, math.Sin(am) * dy})
		b.AddQuad(p00, p01, p11, p10, n)
		if r1 > 1e-6 {
			b.AddTri([3]float64{cx, y1, cz}, p11, p01, [3]float64{0, 1, 0})
		}
		if r0 > 1e-6 {
			b.AddTri([3]float64{cx, y0, cz}, p00, p10, [3]float64{0, -1, 0})
		}
	}
}

// addFrustum emits a closed circular frustum from point a (radius rA) to point b (radius rB).
func (b *subwMeshBuilder) AddFrustum(a, end [3]float64, rA, rB float64, segs int) {
	if segs < 5 || (rA <= 1e-7 && rB <= 1e-7) {
		return
	}
	axis := subwSub3(end, a)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-7 {
		return
	}
	dir := subwScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := subwNormalize3(subwCross3(ref, dir))
	v := subwNormalize3(subwCross3(dir, u))
	dr := rA - rB
	for i := range segs {
		th0 := 2.0 * math.Pi * float64(i) / float64(segs)
		th1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(th0), math.Sin(th0)
		c1, s1 := math.Cos(th1), math.Sin(th1)
		rad0 := subwAdd3(subwScale3(u, c0), subwScale3(v, s0))
		rad1 := subwAdd3(subwScale3(u, c1), subwScale3(v, s1))
		p00 := subwAdd3(a, subwScale3(rad0, rA))
		p10 := subwAdd3(a, subwScale3(rad1, rA))
		p11 := subwAdd3(end, subwScale3(rad1, rB))
		p01 := subwAdd3(end, subwScale3(rad0, rB))
		radM := subwNormalize3(subwAdd3(rad0, rad1))
		n := subwNormalize3(subwAdd3(subwScale3(radM, length), subwScale3(dir, dr)))
		b.AddQuad(p00, p10, p11, p01, n)
		if rA > 1e-6 {
			b.AddTri(a, p10, p00, subwScale3(dir, -1))
		}
		if rB > 1e-6 {
			b.AddTri(end, p01, p11, dir)
		}
	}
}

// addStrut emits a closed cylinder between points a and b of radius r.
func (b *subwMeshBuilder) AddStrut(a, end [3]float64, r float64, segs int) {
	b.AddFrustum(a, end, r, r, segs)
}

// addEllipsoid emits a closed ellipsoid centered at (cx, cy, cz).
func (b *subwMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 5 || rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 {
		return
	}
	pt := func(phi, th float64) [3]float64 {
		sp, cp := math.Sin(phi), math.Cos(phi)
		return [3]float64{
			cx + rx*sp*math.Cos(th),
			cy + ry*cp,
			cz + rz*sp*math.Sin(th),
		}
	}
	for r := range rings {
		phi0 := math.Pi * float64(r) / float64(rings)
		phi1 := math.Pi * float64(r+1) / float64(rings)
		for s := range segs {
			th0 := 2.0 * math.Pi * float64(s) / float64(segs)
			th1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			p00 := pt(phi0, th0)
			p01 := pt(phi0, th1)
			p10 := pt(phi1, th0)
			p11 := pt(phi1, th1)
			if r == 0 {
				n := subwCross3(subwSub3(p11, p00), subwSub3(p10, p00))
				b.AddTri(p00, p11, p10, n)
			} else if r == rings-1 {
				n := subwCross3(subwSub3(p01, p00), subwSub3(p10, p00))
				b.AddTri(p00, p01, p10, n)
			} else {
				n := subwCross3(subwSub3(p01, p00), subwSub3(p10, p00))
				b.AddQuad(p00, p01, p11, p10, n)
			}
		}
	}
}

type subwBuilders struct {
	ceramicTile  subwMeshBuilder
	tileTrim     subwMeshBuilder
	brushedSteel subwMeshBuilder
	darkIron     subwMeshBuilder
	concrete     subwMeshBuilder
	safetyYellow subwMeshBuilder
	oakWood      subwMeshBuilder
	rubberDark   subwMeshBuilder
	tintedGlass  subwMeshBuilder
	lightboxGlow subwMeshBuilder
	ledGreen     subwMeshBuilder
	ledRed       subwMeshBuilder
}

func subwMergeMesh(dst, src *subwMeshBuilder, ox, oy, oz, yaw float64) {
	if len(src.Pos) == 0 || len(src.Idx) == 0 {
		return
	}
	c, s := math.Cos(yaw), math.Sin(yaw)
	base := uint32(len(dst.Pos))
	for i := range src.Pos {
		p := src.Pos[i]
		n := src.Nrm[i]
		px := float64(p.X)*c + float64(p.Z)*s + ox
		py := float64(p.Y) + oy
		pz := -float64(p.X)*s + float64(p.Z)*c + oz
		nx := float64(n.X)*c + float64(n.Z)*s
		ny := float64(n.Y)
		nz := -float64(n.X)*s + float64(n.Z)*c
		nn := subwNormalize3([3]float64{nx, ny, nz})
		dst.Pos = append(dst.Pos, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
		dst.Nrm = append(dst.Nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
		dst.Uv = append(dst.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		dst.Idx = append(dst.Idx, base+idx)
	}
}

func subwMergeBuilders(dst, src *subwBuilders, ox, oy, oz, yaw float64) {
	subwMergeMesh(&dst.ceramicTile, &src.ceramicTile, ox, oy, oz, yaw)
	subwMergeMesh(&dst.tileTrim, &src.tileTrim, ox, oy, oz, yaw)
	subwMergeMesh(&dst.brushedSteel, &src.brushedSteel, ox, oy, oz, yaw)
	subwMergeMesh(&dst.darkIron, &src.darkIron, ox, oy, oz, yaw)
	subwMergeMesh(&dst.concrete, &src.concrete, ox, oy, oz, yaw)
	subwMergeMesh(&dst.safetyYellow, &src.safetyYellow, ox, oy, oz, yaw)
	subwMergeMesh(&dst.oakWood, &src.oakWood, ox, oy, oz, yaw)
	subwMergeMesh(&dst.rubberDark, &src.rubberDark, ox, oy, oz, yaw)
	subwMergeMesh(&dst.tintedGlass, &src.tintedGlass, ox, oy, oz, yaw)
	subwMergeMesh(&dst.lightboxGlow, &src.lightboxGlow, ox, oy, oz, yaw)
	subwMergeMesh(&dst.ledGreen, &src.ledGreen, ox, oy, oz, yaw)
	subwMergeMesh(&dst.ledRed, &src.ledRed, ox, oy, oz, yaw)
}

// BuildSubway generates a deterministic, ground-aligned (Y=0) procedural metro / subway
// station prop or complete platform vignette with rich PBR materials, clean UVs,
// outward unit normals, and glTF tangents.
func BuildSubway(opts SubwayOptions) (*scenemodel.Built, SubwayReport, error) {
	norm, err := subwResolveOpts(opts)
	if err != nil {
		return nil, SubwayReport{}, err
	}

	rng := subwNewRNG(norm.seed)
	var sb subwBuilders

	switch norm.assetType {
	case SubwayTypeTurnstile:
		subwBuildTurnstile(&sb, norm.width, norm.depth, norm.height, rng)
	case SubwayTypeTicketKiosk:
		subwBuildTicketKiosk(&sb, norm.width, norm.depth, norm.height, rng)
	case SubwayTypePlatformBench:
		subwBuildPlatformBench(&sb, norm.width, norm.depth, norm.height, rng)
	case SubwayTypeTilePillar:
		subwBuildTilePillar(&sb, norm.width, norm.depth, norm.height, rng)
	case SubwayTypeRouteSign:
		subwBuildRouteSign(&sb, norm.width, norm.depth, norm.height, rng)
	case SubwayTypeSubwayCar:
		subwBuildSubwayCar(&sb, norm.width, norm.depth, norm.height, rng)
	case SubwayTypeEscalatorBank:
		subwBuildEscalatorBank(&sb, norm.width, norm.depth, norm.height, rng)
	case SubwayTypeStationPlatform:
		subwBuildStationPlatform(&sb, norm.width, norm.depth, norm.height, rng)
	}

	type subwSlot struct {
		name    string
		builder *subwMeshBuilder
		mat     subwMatDef
	}
	pal := norm.palette
	slots := []subwSlot{
		{name: "ceramic_tile", builder: &sb.ceramicTile, mat: pal.ceramicTile},
		{name: "tile_trim", builder: &sb.tileTrim, mat: pal.tileTrim},
		{name: "brushed_steel", builder: &sb.brushedSteel, mat: pal.brushedSteel},
		{name: "dark_iron", builder: &sb.darkIron, mat: pal.darkIron},
		{name: "concrete", builder: &sb.concrete, mat: pal.concrete},
		{name: "safety_yellow", builder: &sb.safetyYellow, mat: pal.safetyYellow},
		{name: "oak_wood", builder: &sb.oakWood, mat: pal.oakWood},
		{name: "rubber_dark", builder: &sb.rubberDark, mat: pal.rubberDark},
		{name: "tinted_glass", builder: &sb.tintedGlass, mat: pal.tintedGlass},
		{name: "lightbox_glow", builder: &sb.lightboxGlow, mat: pal.lightboxGlow},
		{name: "led_green", builder: &sb.ledGreen, mat: pal.ledGreen},
		{name: "led_red", builder: &sb.ledRed, mat: pal.ledRed},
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
			Indices:   sl.builder.Idx,
		})
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, SubwayReport{}, fmt.Errorf("scene: subway %s %s tangents: %w", norm.assetType, sl.name, err)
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
			Emissive:     sl.mat.emissive,
			Transmission: sl.mat.transmission,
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
		return nil, SubwayReport{}, fmt.Errorf("scene: subway %q produced no geometry", norm.assetType)
	}

	nodeName := "subway_" + strings.ReplaceAll(norm.assetType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, SubwayReport{}, err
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

	report := SubwayReport{
		Type:        norm.assetType,
		Style:       norm.style,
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
	return built, report, nil
}

func subwRoundF32(v float64) float32 {
	return float32(math.Round(v*1000.0) / 1000.0)
}

func subwLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(subwClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

// BuildSubwaySceneDoc constructs a companion NSGo Game v4 SceneDoc with underground
// transit lighting, subtle station atmosphere, and 3/4 hero camera framing.
func BuildSubwaySceneDoc(report SubwayReport, modelPath string) (*sceneformat.SceneDoc, error) {
	if strings.TrimSpace(modelPath) == "" {
		return nil, fmt.Errorf("scene: subway scene model path cannot be empty")
	}
	pal, ok := subwResolvePalette(report.Style)
	if !ok {
		pal, _ = subwResolvePalette(DefaultSubwayStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	dx := report.Bounds.Max[0] - report.Bounds.Min[0]
	dy := report.Bounds.Max[1] - report.Bounds.Min[1]
	dz := report.Bounds.Max[2] - report.Bounds.Min[2]
	radius := 0.5 * math.Sqrt(dx*dx+dy*dy+dz*dz)
	if radius < 0.75 {
		radius = 0.75
	}

	camDist := radius * 2.55
	camX := cx + camDist*0.64
	camY := cy + radius*0.44
	camZ := cz + camDist*0.76
	camPitch, camYaw := subwLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(42)
	near := float32(0.05)
	far := float32(max(120.0, camDist*8.0))
	ambInt := float32(0.45)
	iblInt := float32(0.65)
	expVal := float32(1.05)
	fogDensity := float32(0.012)
	fogMaxOp := float32(0.72)
	keyInt := float32(1.85)
	fillInt := float32(1.25)

	modelID := "subway_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    subwRoundF32(camX),
			Y:    subwRoundF32(camY),
			PosZ: subwRoundF32(camZ),
			RotX: subwRoundF32(camPitch),
			RotY: subwRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "station_overhead_key",
			Name: "Station Overhead Key",
			X:    subwRoundF32(cx + radius*0.5),
			Y:    subwRoundF32(cy + radius*1.8 + 1.5),
			PosZ: subwRoundF32(cz + radius*0.8),
			RotX: -0.92,
			RotY: 0.45,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyLightHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "platform_fill",
			Name: "Platform Fluorescent Fill",
			X:    subwRoundF32(cx - radius*0.85),
			Y:    subwRoundF32(max(2.2, dy*0.90)),
			PosZ: subwRoundF32(cz + radius*0.65),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillLightHex,
				Intensity: &fillInt,
				Range:     subwRoundF32(max(8.0, radius*4.0)),
			},
		},
		{
			ID:    modelID,
			Name:  "Subway " + report.Type,
			Model: modelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Subway Station - " + report.Type,
		Environment: &sceneformat.EnvironmentDoc{
			Sky: &sceneformat.SkyDoc{
				Kind:    "gradient",
				Zenith:  pal.zenithHex,
				Horizon: pal.horizonHex,
				Ground:  pal.zenithHex,
			},
			AmbientColor:     pal.horizonHex,
			AmbientIntensity: &ambInt,
			IBLIntensity:     &iblInt,
			Fog: &sceneformat.FogDoc{
				Mode:       sceneformat.FogExp2,
				Color:      pal.fogHex,
				Density:    fogDensity,
				MaxOpacity: &fogMaxOp,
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
	}, nil
}

// BuildSubwaySceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated subway asset.
func BuildSubwaySceneYAML(report SubwayReport, modelPath string) ([]byte, error) {
	doc, err := BuildSubwaySceneDoc(report, modelPath)
	if err != nil {
		return nil, err
	}
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate subway scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode subway scene: %w", err)
	}
	return raw, nil
}

// ============================================================================
// Preset 1: turnstile (bank of 3 stainless-steel transit fare gates)
// ============================================================================

func subwBuildTurnstile(sb *subwBuilders, w, d, h float64, rng *subwRNG) {
	hw, hd := w*0.5, d*0.5
	const lanes = 3
	const pillars = lanes + 1

	// Floor steel baseplate & rubber cable conduit mat resting flush on Y = 0.
	baseH := 0.025
	sb.darkIron.AddBox(-hw, hw, 0, baseH, -hd, hd)
	sb.rubberDark.AddBox(-hw+0.04, hw-0.04, baseH, baseH+0.008, -hd+0.04, hd-0.04)

	pedW := subwClamp(w*0.095, 0.16, 0.28)
	laneW := (w - float64(pillars)*pedW) / float64(lanes)
	if laneW < 0.35 {
		pedW = w * 0.08
		laneW = (w - float64(pillars)*pedW) / float64(lanes)
	}
	bodyH := h - 0.08
	noseD := d * 0.14

	// 4 stainless-steel turnstile pedestals forming 3 transit fare lanes.
	pedCenters := make([]float64, pillars)
	for i := range pillars {
		px := -hw + pedW*0.5 + float64(i)*(pedW+laneW)
		pedCenters[i] = px

		// Dark iron kickplate plinth.
		sb.darkIron.AddBox(px-pedW*0.48, px+pedW*0.48, baseH, baseH+0.08, -hd+0.04, hd-0.04)

		// Main brushed steel cabinet housing.
		sb.brushedSteel.AddBox(px-pedW*0.50, px+pedW*0.50, baseH+0.08, bodyH, -hd+noseD, hd-noseD)
		// Rounded/tapered front (+Z) and rear (-Z) stainless bullnose ends.
		sb.brushedSteel.AddTaperedBox(px, hd-noseD*0.5, baseH+0.08, bodyH, pedW*0.92, noseD, pedW*0.74, noseD*0.85)
		sb.brushedSteel.AddTaperedBox(px, -hd+noseD*0.5, baseH+0.08, bodyH, pedW*0.92, noseD, pedW*0.74, noseD*0.85)

		// Top dark bezel cap and beveled stainless top deck.
		sb.darkIron.AddBox(px-pedW*0.46, px+pedW*0.46, bodyH, h-0.02, -hd+noseD*0.7, hd-noseD*0.7)
		sb.brushedSteel.AddTaperedBox(px, 0, h-0.02, h, pedW*0.88, d-noseD*1.5, pedW*0.76, d-noseD*1.8)

		// Recessed side service panel seam & transit line accent strip.
		sb.tileTrim.AddBox(px-pedW*0.515, px+pedW*0.515, bodyH*0.56, bodyH*0.64, -hd+noseD*1.3, hd-noseD*1.3)

		// Front-facing contactless RFID card reader pad mounted atop the +Z nose.
		readerZ := hd - noseD*1.1
		sb.darkIron.AddBox(px-pedW*0.36, px+pedW*0.36, h-0.02, h+0.012, readerZ-0.11, readerZ+0.11)
		sb.tileTrim.AddBox(px-pedW*0.30, px+pedW*0.30, h+0.012, h+0.020, readerZ-0.085, readerZ+0.085)
		sb.lightboxGlow.AddBox(px-pedW*0.18, px+pedW*0.18, h+0.020, h+0.026, readerZ-0.045, readerZ+0.045)

		// Front (+Z) and rear (-Z) status LED indicator faces.
		isClosedEdge := i == pillars-1
		for _, sz := range []float64{1, -1} {
			ledZ := sz * (hd - noseD*0.12)
			sb.darkIron.AddBox(px-pedW*0.30, px+pedW*0.30, bodyH*0.62, bodyH*0.84, ledZ-0.02, ledZ+0.02)
			if isClosedEdge {
				sb.ledRed.AddBox(px-pedW*0.20, px+pedW*0.20, bodyH*0.67, bodyH*0.79, ledZ-0.026, ledZ+0.026)
			} else {
				sb.ledGreen.AddBox(px-pedW*0.20, px+pedW*0.20, bodyH*0.67, bodyH*0.79, ledZ-0.026, ledZ+0.026)
			}
		}
	}

	// Paired translucent swing barrier paddles in each of the 3 lanes.
	for l := range lanes {
		xLeft := pedCenters[l] + pedW*0.50
		xRight := pedCenters[l+1] - pedW*0.50
		wingW := (xRight-xLeft)*0.48 - 0.015
		if wingW < 0.12 {
			wingW = 0.12
		}
		wingY0 := baseH + 0.16
		wingY1 := bodyH - 0.06
		// Lane 2 is closed (barriers straight across); lanes 0 & 1 have slight natural swing angle.
		yawMag := 0.0
		if l < 2 {
			yawMag = 0.12 + rng.RangeF(0.0, 0.10)
		}

		// Left and right stainless hinge drums + tinted glass paddles with yellow warning strips.
		for side, hx := range []float64{xLeft, xRight} {
			dir := 1.0
			if side == 1 {
				dir = -1.0
			}
			yaw := dir * yawMag
			sb.brushedSteel.AddCylinderY(hx, 0, wingY0-0.03, wingY1+0.03, 0.032, 0.032, 10)
			cx := hx + dir*wingW*0.5*math.Cos(yaw)
			cz := -math.Sin(yaw) * dir * wingW * 0.5
			sb.tintedGlass.AddRotatedBoxY(cx, cz, wingW, 0.022, wingY0, wingY1, yaw)
			sb.safetyYellow.AddRotatedBoxY(cx, cz, wingW*0.92, 0.028, wingY0+(wingY1-wingY0)*0.46, wingY0+(wingY1-wingY0)*0.54, yaw)
		}
	}
}

// ============================================================================
// Preset 2: ticket-kiosk (touchscreen automated fare vending machine)
// ============================================================================

func subwBuildTicketKiosk(sb *subwBuilders, w, d, h float64, rng *subwRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.10
	hoodH := h * 0.15
	cabTop := h - hoodH

	// Bolted dark-iron base plinth resting flush on Y = 0.
	sb.darkIron.AddBox(-hw*0.96, hw*0.96, 0, plinthH, -hd*0.92, hd*0.86)

	// Main stainless steel vending cabinet + colored transit side cheeks.
	sb.brushedSteel.AddBox(-hw*0.94, hw*0.94, plinthH, cabTop, -hd, hd*0.62)
	sb.tileTrim.AddBox(-hw, -hw*0.92, plinthH+0.04, cabTop+hoodH*0.65, -hd*0.94, hd*0.76)
	sb.tileTrim.AddBox(hw*0.92, hw, plinthH+0.04, cabTop+hoodH*0.65, -hd*0.94, hd*0.76)

	// Upper protective hood awning projecting forward over the touchscreen.
	sb.brushedSteel.addSlopedPrismZ(-hw, hw, -hd, cabTop, h, hd, cabTop+hoodH*0.25, h-hoodH*0.18)
	// Backlit overhead "TICKETS" header marquee lightbox on front of hood.
	sb.darkIron.AddBox(-hw*0.86, hw*0.86, cabTop+hoodH*0.30, h-hoodH*0.24, hd*0.94, hd+0.02)
	sb.lightboxGlow.AddBox(-hw*0.78, hw*0.78, cabTop+hoodH*0.38, h-hoodH*0.32, hd+0.005, hd+0.032)

	// Recessed upper touchscreen bezel & glowing backlit display.
	scrY0 := h * 0.50
	scrY1 := cabTop - 0.08
	sb.darkIron.AddBox(-hw*0.76, hw*0.76, scrY0, scrY1, hd*0.58, hd*0.70)
	sb.lightboxGlow.AddBox(-hw*0.66, hw*0.66, scrY0+0.04, scrY1-0.04, hd*0.68, hd*0.715)
	// Decorative UI header bar & route button strips on the screen glass.
	sb.tileTrim.AddBox(-hw*0.64, hw*0.64, scrY1-0.11, scrY1-0.05, hd*0.71, hd*0.725)
	sb.tintedGlass.AddBox(-hw*0.68, hw*0.68, scrY0+0.03, scrY1-0.03, hd*0.715, hd*0.728)

	// Angled transaction console shelf below screen (coin slot, bill acceptor, NFC, keypad).
	shelfY0 := h * 0.36
	shelfY1 := scrY0 - 0.03
	sb.brushedSteel.addSlopedPrismZ(-hw*0.88, hw*0.88, hd*0.58, shelfY0, shelfY1, hd*0.86, shelfY0, shelfY0+0.07)

	// Coin slot bezel & stainless insertion plate (left side of console).
	coinX := -hw * 0.48
	sb.darkIron.AddBox(coinX-0.07, coinX+0.07, shelfY0+0.05, shelfY0+0.13, hd*0.68, hd*0.80)
	sb.brushedSteel.AddBox(coinX-0.025, coinX+0.025, shelfY0+0.07, shelfY0+0.135, hd*0.76, hd*0.815)

	// Bill acceptor mouth with glowing green status LED (center-left).
	billX := -hw * 0.10
	sb.darkIron.AddBox(billX-0.10, billX+0.10, shelfY0+0.05, shelfY0+0.12, hd*0.68, hd*0.82)
	sb.ledGreen.AddBox(billX-0.07, billX+0.07, shelfY0+0.10, shelfY0+0.125, hd*0.79, hd*0.83)

	// Contactless card reader pad & numeric PIN keypad (right side).
	nfcX := hw * 0.42
	sb.tileTrim.AddBox(nfcX-0.11, nfcX+0.11, shelfY0+0.05, shelfY0+0.11, hd*0.68, hd*0.81)
	sb.lightboxGlow.AddBox(nfcX-0.06, nfcX+0.06, shelfY0+0.105, shelfY0+0.118, hd*0.71, hd*0.78)

	// Recessed lower ticket & change collection hopper with yellow trim lip.
	hopY0 := plinthH + 0.14
	hopY1 := shelfY0 - 0.08
	sb.darkIron.AddBox(-hw*0.72, hw*0.72, hopY0, hopY1, hd*0.56, hd*0.68)
	sb.rubberDark.AddBox(-hw*0.62, hw*0.62, hopY0+0.03, hopY1-0.03, hd*0.62, hd*0.69)
	sb.safetyYellow.AddBox(-hw*0.70, hw*0.70, hopY0-0.02, hopY0+0.02, hd*0.64, hd*0.72)

	// Subtle side ventilation louvers on the lower steel cabinet.
	ventCount := 4 + int(rng.NextU64()%2)
	for i := range ventCount {
		vy := plinthH + 0.18 + float64(i)*0.075
		sb.darkIron.AddBox(-hw-0.008, -hw+0.01, vy, vy+0.025, -hd*0.55, hd*0.15)
		sb.darkIron.AddBox(hw-0.01, hw+0.008, vy, vy+0.025, -hd*0.55, hd*0.15)
	}
}

// ============================================================================
// Preset 3: platform-bench (slatted steel-and-oak metro waiting bench)
// ============================================================================

func subwBuildPlatformBench(sb *subwBuilders, w, d, h float64, rng *subwRNG) {
	hw, hd := w*0.5, d*0.5
	seatY := h * 0.52
	if seatY < 0.40 {
		seatY = 0.40
	}
	armY := seatY + 0.19

	// 3 bolted cast-iron leg frames resting flush on Y = 0.
	legXs := []float64{-hw + 0.24, 0, hw - 0.24}
	for _, lx := range legXs {
		// Floor anchor foot plate & bolts.
		sb.darkIron.AddBox(lx-0.055, lx+0.055, 0, 0.028, -hd*0.88, hd*0.88)
		for _, bz := range []float64{-hd * 0.72, hd * 0.72} {
			sb.brushedSteel.AddCylinderY(lx, bz, 0.028, 0.044, 0.014, 0.014, 6)
		}
		// Front and rear cast-iron leg uprights + lower stretcher bar.
		sb.darkIron.AddBox(lx-0.032, lx+0.032, 0.028, seatY-0.02, hd*0.56, hd*0.76)
		sb.darkIron.AddBox(lx-0.032, lx+0.032, 0.028, seatY-0.02, -hd*0.76, -hd*0.56)
		sb.darkIron.AddBox(lx-0.026, lx+0.026, 0.16, 0.22, -hd*0.64, hd*0.64)
		// Seat support cradle bar.
		sb.darkIron.AddBox(lx-0.034, lx+0.034, seatY-0.055, seatY-0.005, -hd*0.82, hd*0.86)
		// Swept-back cast-iron backrest upright stanchion.
		sb.darkIron.addSlopedPrismZ(lx-0.028, lx+0.028, -hd*0.88, seatY+0.06, h-0.02, -hd*0.60, seatY-0.04, seatY+0.05)
	}

	// Longitudinal steel under-seat tie beam linking all 3 leg frames.
	sb.darkIron.AddBox(-hw+0.20, hw-0.20, seatY-0.08, seatY-0.04, -0.05, 0.05)

	// 5 oak seat slats with crisp gaps and brushed-steel end clamp straps.
	seatSlats := 5
	seatSpanZ := d * 0.72
	slatD := seatSpanZ/float64(seatSlats) - 0.016
	for i := range seatSlats {
		z0 := -hd*0.56 + float64(i)*(slatD+0.016)
		z1 := z0 + slatD
		yOff := rng.RangeF(-0.0015, 0.0015)
		sb.oakWood.AddBox(-hw, hw, seatY+yOff, seatY+0.034+yOff, z0, z1)
	}

	// 4 tilted oak backrest slats.
	backSlats := 4
	backH := h - (seatY + 0.09)
	slatH := backH/float64(backSlats) - 0.016
	for i := range backSlats {
		frac := float64(i) / float64(backSlats)
		y0 := seatY + 0.09 + float64(i)*(slatH+0.016)
		y1 := y0 + slatH
		zBack := -hd*0.64 - frac*hd*0.24
		sb.oakWood.AddBox(-hw, hw, y0, y1, zBack-0.030, zBack)
	}

	// End & center anti-sleep curved steel armrests.
	armXs := []float64{-hw + 0.04, -hw * 0.34, hw * 0.34, hw - 0.04}
	for _, ax := range armXs {
		sb.brushedSteel.AddStrut([3]float64{ax, seatY + 0.03, hd * 0.62}, [3]float64{ax, armY, hd * 0.50}, 0.018, 8)
		sb.brushedSteel.AddStrut([3]float64{ax, armY, hd * 0.50}, [3]float64{ax, armY, -hd * 0.58}, 0.018, 8)
		sb.brushedSteel.AddStrut([3]float64{ax, armY, -hd * 0.58}, [3]float64{ax, seatY + 0.08, -hd * 0.66}, 0.018, 8)
	}
}

// ============================================================================
// Preset 4: tile-pillar (tiled/riveted metro column with station plaque & lamp)
// ============================================================================

func subwBuildTilePillar(sb *subwBuilders, w, d, h float64, rng *subwRNG) {
	hw, hd := w*0.5, d*0.5
	plinthH := 0.28
	capH := 0.26
	shaftY0 := plinthH
	shaftY1 := h - capH

	// Concrete and dark-iron chamfered base plinth resting flush on Y = 0.
	sb.concrete.AddBox(-hw, hw, 0, plinthH*0.65, -hd, hd)
	sb.darkIron.AddTaperedBox(0, 0, plinthH*0.65, plinthH, w, d, w*0.86, d*0.86)

	// Glazed ceramic tile column shaft with subtle vertical tile courses.
	sw, sd := w*0.82, d*0.82
	hsw, hsd := sw*0.5, sd*0.5
	sb.ceramicTile.AddBox(-hsw, hsw, shaftY0, shaftY1, -hsd, hsd)

	// Riveted dark-iron corner angle brackets along all 4 vertical edges.
	ang := 0.055
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (hsw - ang*0.3)
			cz := sz * (hsd - ang*0.3)
			sb.darkIron.AddBox(cx-ang*0.5, cx+ang*0.5, shaftY0, shaftY1, cz-ang*0.5, cz+ang*0.5)
		}
	}
	// Rivet stud rows along the iron corner angles.
	rivetSteps := max(6, int((shaftY1-shaftY0)/0.34))
	for i := range rivetSteps {
		ry := shaftY0 + 0.16 + float64(i)*(shaftY1-shaftY0-0.32)/float64(max(1, rivetSteps-1))
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				sb.brushedSteel.AddEllipsoid(sx*(hsw+0.015), ry, sz*(hsd+0.015), 0.014, 0.014, 0.014, 4, 6)
			}
		}
	}

	// Horizontal transit-line ceramic mosaic frieze band near top of shaft.
	bandY0 := shaftY1 - 0.36
	bandY1 := shaftY1 - 0.14
	sb.tileTrim.AddBox(-hsw-0.012, hsw+0.012, bandY0, bandY1, -hsd-0.012, hsd+0.012)

	// Upper structural capital collar & ceiling steel I-beam stub.
	sb.darkIron.AddTaperedBox(0, 0, shaftY1, shaftY1+capH*0.55, sw*1.04, sd*1.04, w*1.06, d*1.06)
	sb.concrete.AddBox(-hw*1.06, hw*1.06, shaftY1+capH*0.55, h, -hd*1.06, hd*1.06)

	// Mounted enamel station name plaques on +Z and -Z faces.
	plaqueY0 := h * 0.54
	plaqueY1 := plaqueY0 + 0.32
	plaqueW := sw * 0.84
	for _, sz := range []float64{1, -1} {
		pz := sz * (hsd + 0.022)
		sb.darkIron.AddBox(-plaqueW*0.5, plaqueW*0.5, plaqueY0, plaqueY1, pz-0.016, pz+0.016)
		sb.tileTrim.AddBox(-plaqueW*0.44, plaqueW*0.44, plaqueY0+0.03, plaqueY1-0.03, pz-0.022, pz+0.022)
		sb.ceramicTile.AddBox(-plaqueW*0.36, plaqueW*0.36, plaqueY0+0.11, plaqueY1-0.11, pz-0.028, pz+0.028)
	}

	// Bulkhead mounted industrial metro lamp on +Z face above the station plaque.
	lampY := plaqueY1 + 0.28 + rng.RangeF(-0.02, 0.02)
	lampZ := hsd + 0.08
	sb.darkIron.AddBox(-0.09, 0.09, lampY-0.14, lampY+0.14, hsd, lampZ-0.02)
	sb.lightboxGlow.AddCylinderY(0, lampZ+0.01, lampY-0.11, lampY+0.11, 0.055, 0.055, 10)
	sb.darkIron.AddCylinderY(0, lampZ+0.01, lampY+0.11, lampY+0.14, 0.068, 0.068, 10)
	sb.darkIron.AddCylinderY(0, lampZ+0.01, lampY-0.14, lampY-0.11, 0.068, 0.068, 10)
	// Protective lamp cage ribs.
	for _, ox := range []float64{-0.065, 0.065} {
		sb.darkIron.AddStrut([3]float64{ox, lampY - 0.13, lampZ + 0.04}, [3]float64{ox, lampY + 0.13, lampZ + 0.04}, 0.008, 6)
	}
}

// ============================================================================
// Preset 5: route-sign (suspended illuminated overhead line-map lightbox)
// ============================================================================

func subwBuildRouteSign(sb *subwBuilders, w, d, h float64, rng *subwRNG) {
	hw, hd := w*0.5, d*0.5
	boxH := min(h*0.44, 0.62)
	if boxH < 0.36 {
		boxH = 0.36
	}

	// Extruded dark-iron & brushed-steel lightbox housing resting flush on Y = 0 (elevated when composed in station).
	sb.darkIron.AddBox(-hw, hw, 0, boxH, -hd, hd)
	sb.brushedSteel.AddBox(-hw-0.02, -hw+0.04, 0.01, boxH-0.01, -hd-0.01, hd+0.01)
	sb.brushedSteel.AddBox(hw-0.04, hw+0.02, 0.01, boxH-0.01, -hd-0.01, hd+0.01)

	// Dual-sided glowing backlit acrylic sign panels (+Z and -Z).
	sb.lightboxGlow.AddBox(-hw+0.06, hw-0.06, 0.045, boxH-0.045, -hd-0.012, hd+0.012)

	// Colored transit line header bar & glowing route line map with station stop nodes.
	lineY := boxH * 0.42
	for _, sz := range []float64{1, -1} {
		fz := sz * (hd + 0.016)
		sb.tileTrim.AddBox(-hw+0.08, hw-0.08, boxH-0.15, boxH-0.05, fz-0.008, fz+0.008)
		sb.tileTrim.AddBox(-hw+0.16, hw-0.16, lineY-0.022, lineY+0.022, fz-0.008, fz+0.008)
		// 6 circular station stop nodes along the route strip.
		stops := 6
		for i := range stops {
			sx := -hw + 0.28 + float64(i)*(w-0.56)/float64(stops-1)
			sb.safetyYellow.AddEllipsoid(sx, lineY, fz+sz*0.008, 0.032, 0.032, 0.014, 5, 8)
		}
		// Directional exit arrow indicator block on right end.
		sb.ledGreen.AddBox(hw-0.28, hw-0.12, 0.09, 0.19, fz-0.010, fz+0.010)
	}

	// Twin vertical steel suspension hanger rods rising to ceiling mount flanges at Y = h.
	rodX := hw * 0.72
	rodR := 0.018
	for _, rx := range []float64{-rodX, rodX} {
		// Lower clevis bracket on lightbox top.
		sb.darkIron.AddBox(rx-0.045, rx+0.045, boxH, boxH+0.06, -0.045, 0.045)
		// Vertical steel suspension rod.
		sb.brushedSteel.AddCylinderY(rx, 0, boxH+0.05, h-0.04, rodR, rodR, 10)
		// Upper ceiling mounting flange plate.
		sb.darkIron.AddBox(rx-0.08, rx+0.08, h-0.04, h, -0.08, 0.08)
	}
	// Central power conduit drop tube.
	conduitOff := rng.RangeF(-0.08, 0.08)
	sb.darkIron.AddCylinderY(conduitOff, 0, boxH, h-0.02, 0.014, 0.014, 8)
}

// ============================================================================
// Preset 6: subway-car (streamlined commuter rail car body with bogies)
// ============================================================================

func subwBuildSubwayCar(sb *subwBuilders, w, d, h float64, rng *subwRNG) {
	hw, hd := w*0.5, d*0.5
	wheelR := 0.42
	floorY := wheelR*2.0 + 0.24
	roofEaveY := h - 0.34
	roofTopY := h - 0.12
	gauge := 1.435

	// Dual bogie trucks with 4 flanged wheelsets resting flush on Y = 0.
	bogieZs := []float64{hd * 0.62, -hd * 0.62}
	for _, bz := range bogieZs {
		// Bogie bolster & side frames.
		sb.darkIron.AddBox(-gauge*0.58, gauge*0.58, wheelR-0.10, floorY-0.02, bz-1.20, bz+1.20)
		for _, az := range []float64{bz - 0.85, bz + 0.85} {
			// Axle shaft.
			sb.darkIron.AddStrut([3]float64{-gauge * 0.56, wheelR, az}, [3]float64{gauge * 0.56, wheelR, az}, 0.065, 10)
			// Left & right flanged steel wheels resting on Y = 0.
			for _, sx := range []float64{-1, 1} {
				wx := sx * gauge * 0.50
				sb.brushedSteel.AddFrustum([3]float64{wx - 0.06, wheelR, az}, [3]float64{wx + 0.06, wheelR, az}, wheelR, wheelR, 18)
				// Inner wheel flange.
				fx := wx - sx*0.055
				sb.darkIron.AddFrustum([3]float64{fx - 0.015, wheelR, az}, [3]float64{fx + 0.015, wheelR, az}, wheelR*1.05, wheelR*1.05, 18)
			}
		}
	}

	// Underbody traction inverter, air brake tanks, and battery equipment boxes.
	sb.darkIron.AddBox(-hw*0.80, hw*0.80, wheelR*0.95, floorY, -hd*0.36, hd*0.36)
	sb.darkIron.AddBox(-hw*0.76, hw*0.76, floorY-0.14, floorY, -hd+0.25, hd-0.25)

	// Main streamlined brushed-steel carbody shell.
	sb.brushedSteel.AddBox(-hw, hw, floorY, roofEaveY, -hd+0.35, hd-0.35)
	// Tapered chamfered roof crown.
	sb.brushedSteel.AddTaperedBox(0, 0, roofEaveY, roofTopY, w, d-0.70, w*0.76, d-1.10)

	// Front (+Z) and rear (-Z) slightly tapered cab bulkheads.
	sb.brushedSteel.AddTaperedBox(0, hd-0.18, floorY, roofEaveY, w, 0.36, w*0.94, 0.30)
	sb.brushedSteel.AddTaperedBox(0, -hd+0.18, floorY, roofEaveY, w, 0.36, w*0.94, 0.30)

	// Horizontal corrugated/ribbed side fluting & colored transit livery stripe along both sides.
	ribY0 := floorY + 0.14
	for i := range 4 {
		ry := ribY0 + float64(i)*0.18
		sb.brushedSteel.AddBox(-hw-0.025, -hw+0.005, ry, ry+0.045, -hd+0.42, hd-0.42)
		sb.brushedSteel.AddBox(hw-0.005, hw+0.025, ry, ry+0.045, -hd+0.42, hd-0.42)
	}
	stripeY0 := floorY + 0.90
	stripeY1 := stripeY0 + 0.24
	sb.tileTrim.AddBox(-hw-0.022, hw+0.022, stripeY0, stripeY1, -hd+0.36, hd-0.36)

	// 3 pairs of sliding double passenger doors + panoramic side windows on both sides.
	doorZs := []float64{-hd * 0.56, 0, hd * 0.56}
	doorW := 1.38
	doorY1 := roofEaveY - 0.16
	for _, dz := range doorZs {
		for _, sx := range []float64{-1, 1} {
			xOut := sx * (hw + 0.016)
			// Door recess frame & central rubber gasket.
			sb.darkIron.AddBox(xOut-0.015, xOut+0.015, floorY+0.06, doorY1, dz-doorW*0.5, dz+doorW*0.5)
			sb.brushedSteel.AddBox(xOut-0.010, xOut+0.010, floorY+0.08, doorY1-0.02, dz-doorW*0.48, dz-0.02)
			sb.brushedSteel.AddBox(xOut-0.010, xOut+0.010, floorY+0.08, doorY1-0.02, dz+0.02, dz+doorW*0.48)
			sb.rubberDark.AddBox(xOut-0.022, xOut+0.022, floorY+0.08, doorY1-0.02, dz-0.025, dz+0.025)
			// Upper door window panes.
			sb.tintedGlass.AddBox(xOut-0.024, xOut+0.024, stripeY1+0.08, doorY1-0.14, dz-doorW*0.40, dz-0.08)
			sb.tintedGlass.AddBox(xOut-0.024, xOut+0.024, stripeY1+0.08, doorY1-0.14, dz+0.08, dz+doorW*0.40)
			// Small door-closed indicator LED above door header.
			sb.ledRed.AddBox(xOut-0.026, xOut+0.026, doorY1+0.02, doorY1+0.07, dz-0.04, dz+0.04)
		}
	}

	// Side passenger windows between the sliding doors.
	winZs := []float64{-hd * 0.28, hd * 0.28}
	winW := d*0.28 - doorW - 0.36
	if winW < 0.80 {
		winW = 0.80
	}
	for _, wz := range winZs {
		for _, sx := range []float64{-1, 1} {
			xOut := sx * (hw + 0.016)
			sb.rubberDark.AddBox(xOut-0.018, xOut+0.018, stripeY1+0.04, doorY1-0.10, wz-winW*0.5, wz+winW*0.5)
			sb.tintedGlass.AddBox(xOut-0.024, xOut+0.024, stripeY1+0.08, doorY1-0.14, wz-winW*0.46, wz+winW*0.46)
		}
	}

	// Front (+Z) & rear (-Z) cab windshields, destination rollsigns, headlights, tail lights, couplers.
	for _, sz := range []float64{1, -1} {
		endZ := sz * hd
		// Cab windshield glass & center emergency door mullion.
		sb.rubberDark.AddBox(-hw*0.84, hw*0.84, stripeY1+0.08, roofEaveY-0.22, endZ-0.04, endZ+0.04)
		sb.tintedGlass.AddBox(-hw*0.78, hw*0.78, stripeY1+0.12, roofEaveY-0.26, endZ-0.05, endZ+0.05)
		sb.darkIron.AddBox(-0.24, 0.24, floorY+0.08, roofEaveY-0.16, endZ-0.055, endZ+0.055)
		// Overhead destination sign lightbox.
		sb.lightboxGlow.AddBox(-hw*0.48, hw*0.48, roofEaveY-0.18, roofEaveY-0.02, endZ-0.05, endZ+0.05)
		// Twin headlights (front) / red tail lights (rear).
		for _, lx := range []float64{-hw * 0.62, hw * 0.62} {
			if sz > 0 {
				sb.lightboxGlow.AddEllipsoid(lx, floorY+0.52, endZ+0.02, 0.13, 0.10, 0.05, 5, 10)
				sb.ledRed.AddEllipsoid(lx*1.12, floorY+0.72, endZ+0.02, 0.05, 0.05, 0.04, 4, 8)
			} else {
				sb.ledRed.AddEllipsoid(lx, floorY+0.52, endZ-0.02, 0.12, 0.09, 0.05, 5, 10)
			}
		}
		// Heavy rubber bumper & mechanical automatic coupler.
		sb.rubberDark.AddBox(-hw*0.86, hw*0.86, floorY-0.04, floorY+0.14, endZ-0.08, endZ+0.08)
		sb.darkIron.AddBox(-0.22, 0.22, floorY-0.24, floorY-0.04, endZ-0.18, endZ+0.18)
	}

	// Roof-mounted HVAC units.
	for _, hz := range []float64{-hd * 0.34, hd * 0.34} {
		hOff := rng.RangeF(-0.04, 0.04)
		sb.brushedSteel.AddBox(-hw*0.56, hw*0.56, roofTopY-0.02, h, hz-1.15+hOff, hz+1.15+hOff)
		sb.darkIron.AddBox(-hw*0.48, hw*0.48, h-0.04, h+0.01, hz-0.95+hOff, hz+0.95+hOff)
	}
}

// ============================================================================
// Preset 7: escalator-bank (stepped stainless escalator with glass balustrades)
// ============================================================================

func subwBuildEscalatorBank(sb *subwBuilders, w, d, h float64, rng *subwRNG) {
	hw, hd := w*0.5, d*0.5
	landD := min(d*0.18, 1.15)
	zLow := hd - landD
	zHigh := -hd + landD
	deckH := 0.26
	upperDeckY := h - 0.96
	if upperDeckY < 1.2 {
		upperDeckY = h * 0.68
	}
	balH := 0.94

	// Lower landing floor deck & yellow safety comb plate resting flush on Y = 0.
	sb.brushedSteel.AddBox(-hw, hw, 0, deckH, zLow, hd)
	sb.safetyYellow.AddBox(-hw+0.18, hw-0.18, deckH, deckH+0.018, zLow-0.04, zLow+0.20)

	// Upper landing deck, structural support pier to Y = 0, and upper yellow comb plate.
	sb.brushedSteel.AddBox(-hw, hw, upperDeckY-deckH, upperDeckY, -hd, zHigh)
	sb.concrete.AddBox(-hw*0.92, hw*0.92, 0, upperDeckY-deckH, -hd+0.06, zHigh+0.10)
	sb.safetyYellow.AddBox(-hw+0.18, hw-0.18, upperDeckY, upperDeckY+0.018, zHigh-0.20, zHigh+0.04)

	// Inclined structural steel truss body spanning between lower and upper landings.
	trussDepth := 0.52
	sb.brushedSteel.addSlopedPrismZ(-hw, hw, zHigh, upperDeckY-trussDepth, upperDeckY-0.04, zLow, 0, deckH-0.04)
	// Side stainless cladding trim skirts.
	sb.darkIron.addSlopedPrismZ(-hw-0.015, -hw+0.16, zHigh, upperDeckY-trussDepth, upperDeckY+0.08, zLow, 0, deckH+0.08)
	sb.darkIron.addSlopedPrismZ(hw-0.16, hw+0.015, zHigh, upperDeckY-trussDepth, upperDeckY+0.08, zLow, 0, deckH+0.08)

	// Stepped stainless escalator stairs with yellow step-edge demarcation strips.
	steps := max(14, int(math.Round((upperDeckY-deckH)/0.16)))
	stepRun := (zLow - zHigh) / float64(steps)
	stepRise := (upperDeckY - deckH) / float64(steps)
	stepX0 := -hw + 0.18
	stepX1 := hw - 0.18
	for i := range steps {
		zFront := zLow - float64(i)*stepRun
		zBack := zFront - stepRun - 0.02
		yBot := deckH + float64(i)*stepRise
		yTop := yBot + stepRise
		sb.brushedSteel.AddBox(stepX0, stepX1, yBot-0.04, yTop, zBack, zFront)
		sb.safetyYellow.AddBox(stepX0+0.02, stepX1-0.02, yTop-0.008, yTop+0.008, zFront-0.045, zFront+0.004)
	}

	// Left, center divider (for wide units), and right glass balustrades + rubber handrails.
	railXs := []float64{-hw + 0.08, hw - 0.08}
	if w >= 2.1 {
		railXs = []float64{-hw + 0.08, 0, hw - 0.08}
	}
	for _, rx := range railXs {
		// Sloped tinted glass balustrade panel.
		sb.tintedGlass.addSlopedPrismZ(rx-0.015, rx+0.015, zHigh, upperDeckY+0.04, upperDeckY+balH-0.06, zLow, deckH+0.04, deckH+balH-0.06)
		// Horizontal glass panels at lower and upper landings.
		sb.tintedGlass.AddBox(rx-0.015, rx+0.015, deckH+0.04, deckH+balH-0.06, zLow, hd-0.14)
		sb.tintedGlass.AddBox(rx-0.015, rx+0.015, upperDeckY+0.04, upperDeckY+balH-0.06, -hd+0.14, zHigh)

		// Continuous dark rubber handrail along slope and landings.
		sb.rubberDark.addSlopedPrismZ(rx-0.045, rx+0.045, zHigh, upperDeckY+balH-0.06, upperDeckY+balH, zLow, deckH+balH-0.06, deckH+balH)
		sb.rubberDark.AddBox(rx-0.045, rx+0.045, deckH+balH-0.06, deckH+balH, zLow, hd-0.06)
		sb.rubberDark.AddBox(rx-0.045, rx+0.045, upperDeckY+balH-0.06, upperDeckY+balH, -hd+0.06, zHigh)

		// Lower and upper curved newel returns.
		sb.rubberDark.AddCylinderY(rx, hd-0.06, deckH+0.24, deckH+balH, 0.048, 0.048, 10)
		sb.rubberDark.AddCylinderY(rx, -hd+0.06, upperDeckY+0.24, upperDeckY+balH, 0.048, 0.048, 10)
		// Lower newel stainless housing & directional status LED.
		sb.brushedSteel.AddBox(rx-0.07, rx+0.07, deckH, deckH+0.44, hd-0.14, hd)
		if rx < 0 {
			sb.ledGreen.AddBox(rx-0.04, rx+0.04, deckH+0.24, deckH+0.34, hd-0.01, hd+0.016)
		} else if rx > 0 {
			sb.ledRed.AddBox(rx-0.04, rx+0.04, deckH+0.24, deckH+0.34, hd-0.01, hd+0.016)
		}
	}
	_ = rng.NextF()
}

// ============================================================================
// Preset 8: station-platform (complete curated underground metro platform vignette)
// ============================================================================

func subwBuildStationPlatform(sb *subwBuilders, w, d, h float64, rng *subwRNG) {
	hw, hd := w*0.5, d*0.5
	trackD := min(d*0.26, 1.75)
	platZFront := hd - trackD
	platH := 0.85
	wallT := 0.24

	// 1. Trackbed gravel/concrete trough resting flush on Y = 0 along front (+Z) edge.
	sb.concrete.AddBox(-hw, hw, 0, 0.14, platZFront, hd)
	// Cross ties (sleepers) & dual steel running rails in the trackbed.
	tieCount := max(10, int(math.Round(w/0.65)))
	for i := range tieCount {
		tx := -hw + 0.30 + float64(i)*(w-0.60)/float64(max(1, tieCount-1))
		sb.oakWood.AddBox(tx-0.09, tx+0.09, 0.14, 0.22, platZFront+0.12, hd-0.12)
	}
	railCenterZ := 0.5 * (platZFront + hd)
	for _, rz := range []float64{railCenterZ - 0.52, railCenterZ + 0.52} {
		sb.brushedSteel.AddBox(-hw, hw, 0.22, 0.34, rz-0.035, rz+0.035)
	}

	// 2. Raised concrete metro platform deck with overhanging coping lip & tactile yellow warning strip.
	sb.concrete.AddBox(-hw, hw, 0, platH-0.08, -hd, platZFront-0.08)
	sb.concrete.AddBox(-hw, hw, platH-0.08, platH, -hd, platZFront+0.04)
	// Full-length tactile yellow safety edge strip with raised blister bumps.
	sb.safetyYellow.AddBox(-hw, hw, platH, platH+0.016, platZFront-0.46, platZFront-0.04)
	bumpCols := max(14, int(math.Round(w/0.55)))
	for i := range bumpCols {
		bx := -hw + 0.28 + float64(i)*(w-0.56)/float64(max(1, bumpCols-1))
		for _, bz := range []float64{platZFront - 0.34, platZFront - 0.16} {
			sb.safetyYellow.AddCylinderY(bx, bz, platH+0.016, platH+0.028, 0.028, 0.024, 6)
		}
	}

	// 3. Back (-Z) glazed ceramic tile station wall with transit line mosaic frieze & backlit ad lightboxes.
	sb.concrete.AddBox(-hw, hw, platH, platH+0.34, -hd, -hd+wallT+0.04)
	sb.ceramicTile.AddBox(-hw, hw, platH+0.34, h, -hd, -hd+wallT)
	sb.tileTrim.AddBox(-hw, hw, h-0.78, h-0.48, -hd+wallT-0.01, -hd+wallT+0.02)
	// Framed backlit underground map/poster lightboxes mounted on the back wall.
	for _, ax := range []float64{-hw * 0.44, hw * 0.16} {
		sb.darkIron.AddBox(ax-0.82, ax+0.82, platH+1.05, platH+2.15, -hd+wallT, -hd+wallT+0.06)
		sb.lightboxGlow.AddBox(ax-0.74, ax+0.74, platH+1.13, platH+2.07, -hd+wallT+0.05, -hd+wallT+0.075)
	}

	// 4. Cutaway overhead station ceiling soffit beams & recessed linear fluorescent lighting.
	ceilY0 := h - 0.24
	sb.concrete.AddBox(-hw, hw, ceilY0, h, -hd, platZFront-0.35)
	for _, bx := range []float64{-hw + 0.35, -hw * 0.32, hw * 0.32, hw - 0.35} {
		sb.darkIron.AddBox(bx-0.12, bx+0.12, ceilY0-0.14, ceilY0, -hd+wallT, platZFront-0.35)
	}
	for _, lx := range []float64{-hw * 0.52, 0, hw * 0.52} {
		sb.darkIron.AddBox(lx-0.75, lx+0.75, ceilY0-0.06, ceilY0, -0.45, -0.15)
		sb.lightboxGlow.AddBox(lx-0.68, lx+0.68, ceilY0-0.08, ceilY0-0.04, -0.40, -0.20)
	}

	placeSub := func(ox, oy, oz, yaw float64, build func(sub *subwBuilders)) {
		var sub subwBuilders
		build(&sub)
		subwMergeBuilders(sb, &sub, ox, oy, oz, yaw)
	}

	clearH := ceilY0 - platH

	// 5. Two structural tile pillars framing the hero platform bay.
	pillarZ := platZFront - 1.30
	for _, px := range []float64{-hw * 0.48, hw * 0.48} {
		placeSub(px, platH, pillarZ, 0, func(sub *subwBuilders) {
			subwBuildTilePillar(sub, 0.58, 0.58, clearH, rng)
		})
	}

	// 6. Slatted steel-and-oak metro waiting bench centered between the pillars.
	placeSub(-0.35, platH, -hd+wallT+0.55, 0, func(sub *subwBuilders) {
		subwBuildPlatformBench(sub, min(2.35, w*0.28), 0.66, 0.84, rng)
	})

	// 7. Suspended illuminated overhead route-sign lightbox hung from the ceiling soffit.
	signH := min(1.05, clearH*0.36)
	placeSub(0, ceilY0-signH, platZFront-1.25, 0, func(sub *subwBuilders) {
		subwBuildRouteSign(sub, min(2.50, w*0.30), 0.26, signH, rng)
	})

	// 8. Automated ticket kiosk placed against the back-left concourse wall.
	placeSub(-hw+1.05, platH, -hd+wallT+0.52, 0, func(sub *subwBuilders) {
		subwBuildTicketKiosk(sub, 1.08, 0.78, min(2.10, clearH-0.25), rng)
	})

	// 9. Bank of 3 stainless-steel transit turnstiles guarding the right-side station entry.
	placeSub(hw-1.65, platH, -hd+wallT+1.45, -math.Pi*0.5, func(sub *subwBuilders) {
		subwBuildTurnstile(sub, min(2.55, d*0.42), 1.22, 1.04, rng)
	})
}
