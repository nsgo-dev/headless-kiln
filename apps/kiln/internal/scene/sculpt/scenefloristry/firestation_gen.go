package scenefloristry

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural fire station, emergency, and rescue prop presets for BuildFirestation.
const (
	FirestationTypeFireHydrant     = "fire-hydrant"
	FirestationTypeHoseReel        = "hose-reel"
	FirestationTypeAlarmBox        = "alarm-box"
	FirestationTypeFirePoleBay     = "fire-pole-bay"
	FirestationTypeGearLocker      = "gear-locker"
	FirestationTypeRescueRack      = "rescue-rack"
	FirestationTypeDispatchConsole = "dispatch-console"
	FirestationTypeFirehouseBay    = "firehouse-bay"
)

// Supported architectural and material styles for BuildFirestation.
const (
	FirestationStyleClassicRed    = "classic-red"
	FirestationStyleBrickHeritage = "brick-heritage"
	FirestationStyleModernSteel   = "modern-steel"
	FirestationStyleNightAlert    = "night-alert"
)

// Default parameters for procedural fire station asset generation.
const (
	DefaultFirestationType  = FirestationTypeFireHydrant
	DefaultFirestationStyle = FirestationStyleClassicRed
	DefaultFirestationSeed  = int64(1)
)

// FirestationTypes returns all 8 supported fire station preset names in canonical order.
func FirestationTypes() []string {
	return []string{
		FirestationTypeFireHydrant,
		FirestationTypeHoseReel,
		FirestationTypeAlarmBox,
		FirestationTypeFirePoleBay,
		FirestationTypeGearLocker,
		FirestationTypeRescueRack,
		FirestationTypeDispatchConsole,
		FirestationTypeFirehouseBay,
	}
}

// FirestationStyles returns all 4 supported fire station style names in canonical order.
func FirestationStyles() []string {
	return []string{
		FirestationStyleClassicRed,
		FirestationStyleBrickHeritage,
		FirestationStyleModernSteel,
		FirestationStyleNightAlert,
	}
}

// FirestationOptions configures procedural fire station, emergency, and rescue prop generation.
// All assets rest flush on Y = 0 and face +Z.
type FirestationOptions struct {
	Type   string  `json:"type"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// FirestationReport summarizes a generated procedural fire station or rescue prop asset.
type FirestationReport struct {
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

type fstaMatDef struct {
	color        math3d.Vec4
	roughness    float32
	metallic     float32
	emissive     math3d.Vec3
	transmission float32
}

type fstaPalette struct {
	redEnamel        fstaMatDef
	polishedBrass    fstaMatDef
	brushedSteel     fstaMatDef
	castIron         fstaMatDef
	redBrick         fstaMatDef
	concrete         fstaMatDef
	canvasHose       fstaMatDef
	reflectiveYellow fstaMatDef
	blackRubber      fstaMatDef
	woodHandle       fstaMatDef
	clearGlass       fstaMatDef
	beaconEmissive   fstaMatDef
	screenEmissive   fstaMatDef

	skyZenith    string
	skyHorizon   string
	skyGround    string
	ambientHex   string
	fogHex       string
	keyLightHex  string
	fillLightHex string
	alertHex     string
	ambInt       float32
	iblInt       float32
	keyInt       float32
	fillInt      float32
	alertInt     float32
	fogDensity   float32
	exposure     float32
}

type fstaResolvedOpts struct {
	assetType string
	style     string
	width     float64
	depth     float64
	height    float64
	defW      float64
	defD      float64
	defH      float64
	seed      int64
	palette   fstaPalette
}

func fstaDefaultDims(assetType string) (w, d, h float64, ok bool) {
	switch assetType {
	case FirestationTypeFireHydrant:
		return 0.64, 0.64, 0.92, true
	case FirestationTypeHoseReel:
		return 0.96, 0.52, 1.24, true
	case FirestationTypeAlarmBox:
		return 0.54, 0.54, 2.36, true
	case FirestationTypeFirePoleBay:
		return 2.80, 2.60, 3.85, true
	case FirestationTypeGearLocker:
		return 2.16, 0.68, 2.16, true
	case FirestationTypeRescueRack:
		return 2.30, 0.84, 2.26, true
	case FirestationTypeDispatchConsole:
		return 2.46, 1.16, 1.56, true
	case FirestationTypeFirehouseBay:
		return 8.80, 6.80, 4.20, true
	default:
		return 0, 0, 0, false
	}
}

func fstaHexColor(hex string) math3d.Vec4 {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) != 6 {
		return math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}
	}
	parseByte := func(s string) float32 {
		var v uint8
		for i := range 2 {
			v <<= 4
			ch := s[i]
			switch {
			case ch >= '0' && ch <= '9':
				v |= ch - '0'
			case ch >= 'a' && ch <= 'f':
				v |= ch - 'a' + 10
			case ch >= 'A' && ch <= 'F':
				v |= ch - 'A' + 10
			}
		}
		return float32(v) / 255.0
	}
	return math3d.Vec4{
		X: parseByte(hex[0:2]),
		Y: parseByte(hex[2:4]),
		Z: parseByte(hex[4:6]),
		W: 1.0,
	}
}

func fstaResolvePalette(style string) (fstaPalette, bool) {
	switch style {
	case FirestationStyleClassicRed:
		return fstaPalette{
			redEnamel:        fstaMatDef{color: fstaHexColor("#c41e1e"), roughness: 0.28, metallic: 0.14},
			polishedBrass:    fstaMatDef{color: fstaHexColor("#d8a83c"), roughness: 0.18, metallic: 0.94},
			brushedSteel:     fstaMatDef{color: fstaHexColor("#b4bcc4"), roughness: 0.32, metallic: 0.86},
			castIron:         fstaMatDef{color: fstaHexColor("#2f343a"), roughness: 0.56, metallic: 0.65},
			redBrick:         fstaMatDef{color: fstaHexColor("#963d2d"), roughness: 0.84, metallic: 0.0},
			concrete:         fstaMatDef{color: fstaHexColor("#7f8284"), roughness: 0.86, metallic: 0.0},
			canvasHose:       fstaMatDef{color: fstaHexColor("#cfc3a4"), roughness: 0.82, metallic: 0.0},
			reflectiveYellow: fstaMatDef{color: fstaHexColor("#f0c419"), roughness: 0.34, metallic: 0.16, emissive: math3d.Vec3{X: 0.10, Y: 0.08, Z: 0.01}},
			blackRubber:      fstaMatDef{color: fstaHexColor("#1c1e22"), roughness: 0.78, metallic: 0.03},
			woodHandle:       fstaMatDef{color: fstaHexColor("#8e5b32"), roughness: 0.66, metallic: 0.0},
			clearGlass:       fstaMatDef{color: fstaHexColor("#cce0ea"), roughness: 0.08, metallic: 0.05, transmission: 0.48},
			beaconEmissive:   fstaMatDef{color: fstaHexColor("#ff2a24"), roughness: 0.16, metallic: 0.05, emissive: math3d.Vec3{X: 2.20, Y: 0.22, Z: 0.14}},
			screenEmissive:   fstaMatDef{color: fstaHexColor("#1e8cb8"), roughness: 0.15, metallic: 0.05, emissive: math3d.Vec3{X: 0.18, Y: 0.95, Z: 1.25}},
			skyZenith:        "#3e6fa8",
			skyHorizon:       "#c8d6e4",
			skyGround:        "#525458",
			ambientHex:       "#b8c2cc",
			fogHex:           "#cad4de",
			keyLightHex:      "#fff2de",
			fillLightHex:     "#c8dcff",
			alertHex:         "#ff3b2f",
			ambInt:           0.46,
			iblInt:           0.58,
			keyInt:           2.15,
			fillInt:          1.10,
			alertInt:         1.30,
			fogDensity:       0.009,
			exposure:         1.02,
		}, true
	case FirestationStyleBrickHeritage:
		return fstaPalette{
			redEnamel:        fstaMatDef{color: fstaHexColor("#8f1a1c"), roughness: 0.34, metallic: 0.12},
			polishedBrass:    fstaMatDef{color: fstaHexColor("#b88930"), roughness: 0.26, metallic: 0.90},
			brushedSteel:     fstaMatDef{color: fstaHexColor("#8f969c"), roughness: 0.40, metallic: 0.80},
			castIron:         fstaMatDef{color: fstaHexColor("#252426"), roughness: 0.62, metallic: 0.68},
			redBrick:         fstaMatDef{color: fstaHexColor("#7b3124"), roughness: 0.88, metallic: 0.0},
			concrete:         fstaMatDef{color: fstaHexColor("#757068"), roughness: 0.88, metallic: 0.0},
			canvasHose:       fstaMatDef{color: fstaHexColor("#bcae8c"), roughness: 0.86, metallic: 0.0},
			reflectiveYellow: fstaMatDef{color: fstaHexColor("#d9a21b"), roughness: 0.40, metallic: 0.14, emissive: math3d.Vec3{X: 0.07, Y: 0.05, Z: 0.01}},
			blackRubber:      fstaMatDef{color: fstaHexColor("#222020"), roughness: 0.82, metallic: 0.02},
			woodHandle:       fstaMatDef{color: fstaHexColor("#6b4020"), roughness: 0.62, metallic: 0.0},
			clearGlass:       fstaMatDef{color: fstaHexColor("#d6d8cc"), roughness: 0.12, metallic: 0.04, transmission: 0.42},
			beaconEmissive:   fstaMatDef{color: fstaHexColor("#ff3c1f"), roughness: 0.20, metallic: 0.05, emissive: math3d.Vec3{X: 2.00, Y: 0.34, Z: 0.12}},
			screenEmissive:   fstaMatDef{color: fstaHexColor("#2fa866"), roughness: 0.18, metallic: 0.05, emissive: math3d.Vec3{X: 0.22, Y: 1.05, Z: 0.46}},
			skyZenith:        "#5a6e8a",
			skyHorizon:       "#d8c6b2",
			skyGround:        "#584c44",
			ambientHex:       "#c4b8a8",
			fogHex:           "#d4c8ba",
			keyLightHex:      "#ffe4bd",
			fillLightHex:     "#ffcf9c",
			alertHex:         "#ff5028",
			ambInt:           0.44,
			iblInt:           0.52,
			keyInt:           2.05,
			fillInt:          1.15,
			alertInt:         1.40,
			fogDensity:       0.011,
			exposure:         1.00,
		}, true
	case FirestationStyleModernSteel:
		return fstaPalette{
			redEnamel:        fstaMatDef{color: fstaHexColor("#dc2626"), roughness: 0.22, metallic: 0.18},
			polishedBrass:    fstaMatDef{color: fstaHexColor("#e2bc4b"), roughness: 0.14, metallic: 0.96},
			brushedSteel:     fstaMatDef{color: fstaHexColor("#ccd4dc"), roughness: 0.24, metallic: 0.90},
			castIron:         fstaMatDef{color: fstaHexColor("#3a424d"), roughness: 0.44, metallic: 0.72},
			redBrick:         fstaMatDef{color: fstaHexColor("#6b737d"), roughness: 0.76, metallic: 0.05},
			concrete:         fstaMatDef{color: fstaHexColor("#9ca2a8"), roughness: 0.78, metallic: 0.0},
			canvasHose:       fstaMatDef{color: fstaHexColor("#d6d8dc"), roughness: 0.74, metallic: 0.0},
			reflectiveYellow: fstaMatDef{color: fstaHexColor("#d8f018"), roughness: 0.26, metallic: 0.20, emissive: math3d.Vec3{X: 0.16, Y: 0.20, Z: 0.02}},
			blackRubber:      fstaMatDef{color: fstaHexColor("#171a20"), roughness: 0.72, metallic: 0.04},
			woodHandle:       fstaMatDef{color: fstaHexColor("#c47c24"), roughness: 0.52, metallic: 0.04},
			clearGlass:       fstaMatDef{color: fstaHexColor("#d4ecfa"), roughness: 0.06, metallic: 0.06, transmission: 0.55},
			beaconEmissive:   fstaMatDef{color: fstaHexColor("#ff1828"), roughness: 0.12, metallic: 0.06, emissive: math3d.Vec3{X: 2.50, Y: 0.16, Z: 0.22}},
			screenEmissive:   fstaMatDef{color: fstaHexColor("#22b8f0"), roughness: 0.12, metallic: 0.06, emissive: math3d.Vec3{X: 0.16, Y: 1.15, Z: 1.55}},
			skyZenith:        "#4c82bd",
			skyHorizon:       "#dce6f0",
			skyGround:        "#5c646e",
			ambientHex:       "#cad6e2",
			fogHex:           "#d8e2ec",
			keyLightHex:      "#f8fbff",
			fillLightHex:     "#b8d8ff",
			alertHex:         "#ff2233",
			ambInt:           0.50,
			iblInt:           0.68,
			keyInt:           2.25,
			fillInt:          1.25,
			alertInt:         1.45,
			fogDensity:       0.008,
			exposure:         1.05,
		}, true
	case FirestationStyleNightAlert:
		return fstaPalette{
			redEnamel:        fstaMatDef{color: fstaHexColor("#b01818"), roughness: 0.26, metallic: 0.18},
			polishedBrass:    fstaMatDef{color: fstaHexColor("#cf9e36"), roughness: 0.18, metallic: 0.94},
			brushedSteel:     fstaMatDef{color: fstaHexColor("#96a2b0"), roughness: 0.30, metallic: 0.88},
			castIron:         fstaMatDef{color: fstaHexColor("#222832"), roughness: 0.50, metallic: 0.70},
			redBrick:         fstaMatDef{color: fstaHexColor("#682820"), roughness: 0.82, metallic: 0.0},
			concrete:         fstaMatDef{color: fstaHexColor("#525862"), roughness: 0.72, metallic: 0.04},
			canvasHose:       fstaMatDef{color: fstaHexColor("#a89f88"), roughness: 0.82, metallic: 0.0},
			reflectiveYellow: fstaMatDef{color: fstaHexColor("#ffdd22"), roughness: 0.28, metallic: 0.18, emissive: math3d.Vec3{X: 0.42, Y: 0.34, Z: 0.04}},
			blackRubber:      fstaMatDef{color: fstaHexColor("#14171c"), roughness: 0.74, metallic: 0.04},
			woodHandle:       fstaMatDef{color: fstaHexColor("#784b26"), roughness: 0.64, metallic: 0.0},
			clearGlass:       fstaMatDef{color: fstaHexColor("#9ab8cc"), roughness: 0.08, metallic: 0.05, transmission: 0.50},
			beaconEmissive:   fstaMatDef{color: fstaHexColor("#ff2218"), roughness: 0.12, metallic: 0.05, emissive: math3d.Vec3{X: 3.60, Y: 0.28, Z: 0.18}},
			screenEmissive:   fstaMatDef{color: fstaHexColor("#28c4ff"), roughness: 0.12, metallic: 0.05, emissive: math3d.Vec3{X: 0.28, Y: 1.55, Z: 2.10}},
			skyZenith:        "#0c1428",
			skyHorizon:       "#1e2a42",
			skyGround:        "#141820",
			ambientHex:       "#384866",
			fogHex:           "#182236",
			keyLightHex:      "#9ab8e8",
			fillLightHex:     "#ff3828",
			alertHex:         "#ff261c",
			ambInt:           0.26,
			iblInt:           0.36,
			keyInt:           1.15,
			fillInt:          1.85,
			alertInt:         2.80,
			fogDensity:       0.018,
			exposure:         1.10,
		}, true
	default:
		return fstaPalette{}, false
	}
}

func fstaResolveOpts(opts FirestationOptions) (fstaResolvedOpts, error) {
	assetType := strings.ToLower(strings.TrimSpace(opts.Type))
	if assetType == "" {
		assetType = DefaultFirestationType
	}
	defW, defD, defH, ok := fstaDefaultDims(assetType)
	if !ok {
		return fstaResolvedOpts{}, fmt.Errorf("scene: unknown firestation type %q (want one of: %s)",
			opts.Type, strings.Join(FirestationTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultFirestationStyle
	}
	pal, ok := fstaResolvePalette(style)
	if !ok {
		return fstaResolvedOpts{}, fmt.Errorf("scene: unknown firestation style %q (want one of: %s)",
			opts.Style, strings.Join(FirestationStyles(), ", "))
	}

	if opts.Width < 0 || math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) {
		return fstaResolvedOpts{}, fmt.Errorf("scene: firestation width must be positive, got %v", opts.Width)
	}
	if opts.Depth < 0 || math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) {
		return fstaResolvedOpts{}, fmt.Errorf("scene: firestation depth must be positive, got %v", opts.Depth)
	}
	if opts.Height < 0 || math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) {
		return fstaResolvedOpts{}, fmt.Errorf("scene: firestation height must be positive, got %v", opts.Height)
	}

	w, d, h := defW, defD, defH
	if opts.Width > 0 {
		w = opts.Width
	}
	if opts.Depth > 0 {
		d = opts.Depth
	}
	if opts.Height > 0 {
		h = opts.Height
	}
	seed := opts.Seed
	if seed == 0 {
		seed = DefaultFirestationSeed
	}

	return fstaResolvedOpts{
		assetType: assetType,
		style:     style,
		width:     w,
		depth:     d,
		height:    h,
		defW:      defW,
		defD:      defD,
		defH:      defH,
		seed:      seed,
		palette:   pal,
	}, nil
}

// fstaRNG is a deterministic xorshift64* PRNG for repeatable procedural variation.
type fstaRNG struct {
	state uint64
}

func fstaNewRNG(seed int64) *fstaRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &fstaRNG{state: s}
}

func (r *fstaRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *fstaRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *fstaRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// fstaMeshBuilder accumulates indexed triangle geometry with world-scale UVs and outward unit normals.
type fstaMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

type fstaBuilders struct {
	redEnamel        fstaMeshBuilder
	polishedBrass    fstaMeshBuilder
	brushedSteel     fstaMeshBuilder
	castIron         fstaMeshBuilder
	redBrick         fstaMeshBuilder
	concrete         fstaMeshBuilder
	canvasHose       fstaMeshBuilder
	reflectiveYellow fstaMeshBuilder
	blackRubber      fstaMeshBuilder
	woodHandle       fstaMeshBuilder
	clearGlass       fstaMeshBuilder
	beaconEmissive   fstaMeshBuilder
	screenEmissive   fstaMeshBuilder
}

func fstaNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func fstaCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func fstaSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func fstaAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func fstaScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func fstaClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func fstaTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *fstaMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *fstaMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := fstaNormalize3(n)
	i0 := b.AddVertex(p0, nn, fstaTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, fstaTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, fstaTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *fstaMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := fstaNormalize3(n)
	i0 := b.AddVertex(p0, nn, fstaTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, fstaTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, fstaTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, fstaTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

// addBox emits a closed axis-aligned box [x0,x1] x [y0,y1] x [z0,z1].
func (b *fstaMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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
func (b *fstaMeshBuilder) AddRotatedBoxY(cx, cz, sx, sz, y0, y1, yawRad float64) {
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
func (b *fstaMeshBuilder) AddTaperedBox(cx, cz, y0, y1, sx0, sz0, sx1, sz1 float64) {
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
		n := fstaCross3(fstaSub3(p1, p0), fstaSub3(p3, p0))
		b.AddQuad(p0, p1, p2, p3, n)
	}
	addSide(b0, b1, t1, t0)
	addSide(b1, b2, t2, t1)
	addSide(b2, b3, t3, t2)
	addSide(b3, b0, t0, t3)
}

// addCylinderY emits a closed vertical cylinder or frustum along Y.
func (b *fstaMeshBuilder) AddCylinderY(cx, cz, y0, y1, r0, r1 float64, segs int) {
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
		n := fstaNormalize3([3]float64{math.Cos(am) * dy, dr, math.Sin(am) * dy})
		b.AddQuad(p00, p01, p11, p10, n)
		if r1 > 1e-6 {
			b.AddTri([3]float64{cx, y1, cz}, p11, p01, [3]float64{0, 1, 0})
		}
		if r0 > 1e-6 {
			b.AddTri([3]float64{cx, y0, cz}, p00, p10, [3]float64{0, -1, 0})
		}
	}
}

// addFrustum emits a closed circular frustum from point a (radius rA) to point end (radius rB).
func (b *fstaMeshBuilder) AddFrustum(a, end [3]float64, rA, rB float64, segs int) {
	if segs < 5 || (rA <= 1e-7 && rB <= 1e-7) {
		return
	}
	axis := fstaSub3(end, a)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-7 {
		return
	}
	dir := fstaScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := fstaNormalize3(fstaCross3(ref, dir))
	v := fstaNormalize3(fstaCross3(dir, u))
	dr := rA - rB
	for i := range segs {
		th0 := 2.0 * math.Pi * float64(i) / float64(segs)
		th1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(th0), math.Sin(th0)
		c1, s1 := math.Cos(th1), math.Sin(th1)

		rad0 := fstaAdd3(fstaScale3(u, c0), fstaScale3(v, s0))
		rad1 := fstaAdd3(fstaScale3(u, c1), fstaScale3(v, s1))
		p00 := fstaAdd3(a, fstaScale3(rad0, rA))
		p10 := fstaAdd3(a, fstaScale3(rad1, rA))
		p11 := fstaAdd3(end, fstaScale3(rad1, rB))
		p01 := fstaAdd3(end, fstaScale3(rad0, rB))

		thm := 0.5 * (th0 + th1)
		radM := fstaAdd3(fstaScale3(u, math.Cos(thm)), fstaScale3(v, math.Sin(thm)))
		n := fstaNormalize3(fstaAdd3(fstaScale3(radM, length), fstaScale3(dir, dr)))
		b.AddQuad(p00, p10, p11, p01, n)
		if rB > 1e-6 {
			b.AddTri(end, p01, p11, dir)
		}
		if rA > 1e-6 {
			b.AddTri(a, p10, p00, fstaScale3(dir, -1))
		}
	}
}

// addSphere emits a UV sphere or hemisphere dome centered at (cx, cy, cz) with radii (rx, ry, rz).
// If upperOnly is true, emits only the upper hemisphere with a flat bottom cap.
func (b *fstaMeshBuilder) AddSphere(cx, cy, cz, rx, ry, rz float64, segs, rings int, upperOnly bool) {
	if segs < 6 || rings < 3 || rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 {
		return
	}
	latStart := -0.5 * math.Pi
	if upperOnly {
		latStart = 0
	}
	latEnd := 0.5 * math.Pi
	for r := range rings {
		la0 := latStart + (latEnd-latStart)*float64(r)/float64(rings)
		la1 := latStart + (latEnd-latStart)*float64(r+1)/float64(rings)
		cla0, sla0 := math.Cos(la0), math.Sin(la0)
		cla1, sla1 := math.Cos(la1), math.Sin(la1)
		for i := range segs {
			lo0 := 2.0 * math.Pi * float64(i) / float64(segs)
			lo1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			clo0, slo0 := math.Cos(lo0), math.Sin(lo0)
			clo1, slo1 := math.Cos(lo1), math.Sin(lo1)

			p00 := [3]float64{cx + rx*cla0*clo0, cy + ry*sla0, cz + rz*cla0*slo0}
			p10 := [3]float64{cx + rx*cla0*clo1, cy + ry*sla0, cz + rz*cla0*slo1}
			p11 := [3]float64{cx + rx*cla1*clo1, cy + ry*sla1, cz + rz*cla1*slo1}
			p01 := [3]float64{cx + rx*cla1*clo0, cy + ry*sla1, cz + rz*cla1*slo0}

			lam := 0.5 * (la0 + la1)
			lom := 0.5 * (lo0 + lo1)
			n := fstaNormalize3([3]float64{
				math.Cos(lam) * math.Cos(lom) / rx,
				math.Sin(lam) / ry,
				math.Cos(lam) * math.Sin(lom) / rz,
			})
			if r == rings-1 {
				b.AddTri(p00, p01, p10, n)
			} else if !upperOnly && r == 0 {
				b.AddTri(p00, p11, p10, n)
			} else {
				b.AddQuad(p00, p01, p11, p10, n)
			}
		}
	}
	if upperOnly {
		center := [3]float64{cx, cy, cz}
		for i := range segs {
			lo0 := 2.0 * math.Pi * float64(i) / float64(segs)
			lo1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			p0 := [3]float64{cx + rx*math.Cos(lo0), cy, cz + rz*math.Sin(lo0)}
			p1 := [3]float64{cx + rx*math.Cos(lo1), cy, cz + rz*math.Sin(lo1)}
			b.AddTri(center, p0, p1, [3]float64{0, -1, 0})
		}
	}
}

// addTorusY emits a torus lying in the XZ plane centered at (cx, cy, cz) with major radius R and minor radius r.
func (b *fstaMeshBuilder) AddTorusY(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 8 || minorSegs < 5 || majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	pt := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		rr := majorR + minorR*cv
		p := [3]float64{cx + rr*cu, cy + minorR*sv, cz + rr*su}
		n := [3]float64{cv * cu, sv, cv * su}
		return p, fstaNormalize3(n)
	}
	for i := range majorSegs {
		u0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		u1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		for j := range minorSegs {
			v0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			v1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			p00, _ := pt(u0, v0)
			p10, _ := pt(u1, v0)
			p11, _ := pt(u1, v1)
			p01, _ := pt(u0, v1)
			_, nm := pt(0.5*(u0+u1), 0.5*(v0+v1))
			b.AddQuad(p00, p01, p11, p10, nm)
		}
	}
}

// addTorusAxisX emits a torus whose symmetry axis is along X (ring lies in the YZ plane).
func (b *fstaMeshBuilder) addTorusAxisX(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 8 || minorSegs < 5 || majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	pt := func(u, v float64) ([3]float64, [3]float64) {
		cu, su := math.Cos(u), math.Sin(u)
		cv, sv := math.Cos(v), math.Sin(v)
		rr := majorR + minorR*cv
		p := [3]float64{cx + minorR*sv, cy + rr*cu, cz + rr*su}
		n := [3]float64{sv, cv * cu, cv * su}
		return p, fstaNormalize3(n)
	}
	for i := range majorSegs {
		u0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		u1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		for j := range minorSegs {
			v0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			v1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			p00, _ := pt(u0, v0)
			p10, _ := pt(u1, v0)
			p11, _ := pt(u1, v1)
			p01, _ := pt(u0, v1)
			_, nm := pt(0.5*(u0+u1), 0.5*(v0+v1))
			b.AddQuad(p00, p10, p11, p01, nm)
		}
	}
}

// translateAndRotateBuilders copies geometry from src into dst with a yaw rotation around Y followed by translation (tx, ty, tz).
func fstaStampBuilders(dst, src *fstaBuilders, tx, ty, tz, yawRad float64) {
	c, s := math.Cos(yawRad), math.Sin(yawRad)
	stampOne := func(d, srcB *fstaMeshBuilder) {
		if len(srcB.Pos) == 0 {
			return
		}
		base := uint32(len(d.Pos))
		for i, p := range srcB.Pos {
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			rx := px*c + pz*s + tx
			ry := py + ty
			rz := -px*s + pz*c + tz
			n := srcB.Nrm[i]
			nx, ny, nz := float64(n.X), float64(n.Y), float64(n.Z)
			rnx := nx*c + nz*s
			rnz := -nx*s + nz*c
			nn := fstaNormalize3([3]float64{rnx, ny, rnz})
			d.Pos = append(d.Pos, math3d.Vec3{X: float32(rx), Y: float32(ry), Z: float32(rz)})
			d.Nrm = append(d.Nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
			d.Uv = append(d.Uv, srcB.Uv[i])
		}
		for _, id := range srcB.Idx {
			d.Idx = append(d.Idx, base+id)
		}
	}
	stampOne(&dst.redEnamel, &src.redEnamel)
	stampOne(&dst.polishedBrass, &src.polishedBrass)
	stampOne(&dst.brushedSteel, &src.brushedSteel)
	stampOne(&dst.castIron, &src.castIron)
	stampOne(&dst.redBrick, &src.redBrick)
	stampOne(&dst.concrete, &src.concrete)
	stampOne(&dst.canvasHose, &src.canvasHose)
	stampOne(&dst.reflectiveYellow, &src.reflectiveYellow)
	stampOne(&dst.blackRubber, &src.blackRubber)
	stampOne(&dst.woodHandle, &src.woodHandle)
	stampOne(&dst.clearGlass, &src.clearGlass)
	stampOne(&dst.beaconEmissive, &src.beaconEmissive)
	stampOne(&dst.screenEmissive, &src.screenEmissive)
}

// ============================================================================
// Preset 1: fire-hydrant
// Cast-iron street fire hydrant with domed bonnet, twin side hose nozzles,
// steamer cap, mounting bolts, and sidewalk concrete plinth.
// ============================================================================
func fstaBuildFireHydrant(fb *fstaBuilders, rng *fstaRNG) {
	// Concrete sidewalk mounting pad.
	fb.concrete.AddBox(-0.32, 0.32, 0.0, 0.055, -0.32, 0.32)
	// Lower flanged base ring.
	fb.castIron.AddCylinderY(0, 0, 0.055, 0.105, 0.21, 0.20, 18)
	fb.redEnamel.AddCylinderY(0, 0, 0.105, 0.155, 0.175, 0.150, 18)

	// 8 hex mounting bolts around the base flange.
	for i := range 8 {
		a := 2.0 * math.Pi * float64(i) / 8.0
		bx := 0.182 * math.Cos(a)
		bz := 0.182 * math.Sin(a)
		fb.brushedSteel.AddCylinderY(bx, bz, 0.105, 0.132, 0.017, 0.017, 6)
	}

	// Main fluted/ribbed hydrant barrel.
	fb.redEnamel.AddCylinderY(0, 0, 0.155, 0.65, 0.132, 0.128, 20)
	// Vertical cast-iron stiffening ribs along the barrel.
	for i := range 6 {
		a := math.Pi/6.0 + 2.0*math.Pi*float64(i)/6.0
		rx := 0.130 * math.Cos(a)
		rz := 0.130 * math.Sin(a)
		fb.redEnamel.AddCylinderY(rx, rz, 0.165, 0.635, 0.014, 0.014, 8)
	}

	// Reflective safety collar band around mid-barrel.
	fb.reflectiveYellow.AddCylinderY(0, 0, 0.27, 0.32, 0.136, 0.136, 20)

	// Upper bonnet flange collar with bolts.
	fb.redEnamel.AddCylinderY(0, 0, 0.65, 0.695, 0.165, 0.165, 20)
	for i := range 8 {
		a := math.Pi/8.0 + 2.0*math.Pi*float64(i)/8.0
		bx := 0.148 * math.Cos(a)
		bz := 0.148 * math.Sin(a)
		fb.brushedSteel.AddCylinderY(bx, bz, 0.695, 0.715, 0.012, 0.012, 6)
	}

	// Domed bonnet & pentagonal operating nut on top.
	fb.redEnamel.AddSphere(0, 0.695, 0, 0.145, 0.145, 0.145, 20, 8, true)
	fb.polishedBrass.AddCylinderY(0, 0, 0.825, 0.855, 0.048, 0.042, 12)
	fb.polishedBrass.AddCylinderY(0, 0, 0.855, 0.915, 0.032, 0.028, 5)

	// Twin side 2.5" hose nozzles (+X and -X) with brass threaded rings, caps & lug ears.
	nozzleY := 0.51 + rng.RangeF(-0.01, 0.01)
	for _, sign := range []float64{-1.0, 1.0} {
		// Nozzle collar.
		fb.redEnamel.AddFrustum([3]float64{sign * 0.11, nozzleY, 0}, [3]float64{sign * 0.195, nozzleY, 0}, 0.064, 0.058, 14)
		// Brass threaded ring.
		fb.polishedBrass.AddFrustum([3]float64{sign * 0.195, nozzleY, 0}, [3]float64{sign * 0.228, nozzleY, 0}, 0.056, 0.056, 14)
		// Nozzle cap & pentagonal wrench nut.
		fb.castIron.AddFrustum([3]float64{sign * 0.228, nozzleY, 0}, [3]float64{sign * 0.262, nozzleY, 0}, 0.062, 0.056, 14)
		fb.polishedBrass.AddFrustum([3]float64{sign * 0.262, nozzleY, 0}, [3]float64{sign * 0.292, nozzleY, 0}, 0.024, 0.022, 5)
		// Chain anchor ring.
		fb.castIron.AddFrustum([3]float64{sign * 0.23, nozzleY - 0.06, 0}, [3]float64{sign * 0.15, nozzleY - 0.13, 0.03}, 0.008, 0.008, 6)
	}

	// Large front 4.5" steamer nozzle (+Z) with brass coupling and heavy steamer cap.
	steamerY := 0.49
	fb.redEnamel.AddFrustum([3]float64{0, steamerY, 0.11}, [3]float64{0, steamerY, 0.19}, 0.088, 0.082, 16)
	fb.polishedBrass.AddFrustum([3]float64{0, steamerY, 0.19}, [3]float64{0, steamerY, 0.225}, 0.080, 0.080, 16)
	fb.castIron.AddFrustum([3]float64{0, steamerY, 0.225}, [3]float64{0, steamerY, 0.268}, 0.086, 0.078, 16)
	fb.polishedBrass.AddFrustum([3]float64{0, steamerY, 0.268}, [3]float64{0, steamerY, 0.305}, 0.030, 0.026, 5)
	// Cap grip lugs.
	for i := range 4 {
		a := math.Pi/4.0 + 0.5*math.Pi*float64(i)
		fb.castIron.AddFrustum(
			[3]float64{0.068 * math.Cos(a), steamerY + 0.068*math.Sin(a), 0.245},
			[3]float64{0.095 * math.Cos(a), steamerY + 0.095*math.Sin(a), 0.245},
			0.012, 0.010, 6,
		)
	}
}

// ============================================================================
// Preset 2: hose-reel
// Red steel cabinet & drum reel wound with canvas fire hose and brass shutoff nozzle.
// ============================================================================
func fstaBuildHoseReel(fb *fstaBuilders, rng *fstaRNG) {
	// Steel floor plinth & recessed cabinet box (open-front framed cabinet).
	fb.castIron.AddBox(-0.48, 0.48, 0.0, 0.06, -0.26, 0.26)
	// Cabinet back wall, sides, top, bottom.
	fb.redEnamel.AddBox(-0.46, 0.46, 0.06, 1.22, -0.24, -0.19) // back
	fb.redEnamel.AddBox(-0.46, -0.41, 0.06, 1.22, -0.24, 0.22) // left wall
	fb.redEnamel.AddBox(0.41, 0.46, 0.06, 1.22, -0.24, 0.22)   // right wall
	fb.redEnamel.AddBox(-0.46, 0.46, 1.17, 1.24, -0.24, 0.24)  // top cap
	fb.redEnamel.AddBox(-0.46, 0.46, 0.06, 0.11, -0.24, 0.22)  // bottom deck
	// Front cabinet bezel frame & glazed inspection panel on left door.
	fb.redEnamel.AddBox(-0.46, -0.38, 0.11, 1.17, 0.20, 0.24)
	fb.redEnamel.AddBox(0.38, 0.46, 0.11, 1.17, 0.20, 0.24)
	fb.redEnamel.AddBox(-0.38, 0.38, 1.10, 1.17, 0.20, 0.24)
	fb.reflectiveYellow.AddBox(-0.42, 0.42, 1.18, 1.22, 0.24, 0.25)

	// Half-open glass cabinet door swung out on the left edge for visual depth.
	doorYaw := 0.55 + rng.RangeF(-0.08, 0.08)
	fb.redEnamel.AddRotatedBoxY(-0.44, 0.24, 0.03, 0.04, 0.12, 1.14, doorYaw)
	fb.clearGlass.AddRotatedBoxY(-0.56, 0.34, 0.012, 0.24, 0.22, 1.04, doorYaw)

	// Internal steel swing-arm bracket & horizontal axle.
	reelY := 0.64
	reelZ := 0.02
	fb.brushedSteel.AddBox(-0.41, -0.26, reelY-0.04, reelY+0.04, -0.18, reelZ+0.04)
	fb.brushedSteel.AddFrustum([3]float64{-0.28, reelY, reelZ}, [3]float64{0.22, reelY, reelZ}, 0.026, 0.026, 12)

	// Twin red steel drum reel flanges.
	fb.redEnamel.AddFrustum([3]float64{-0.21, reelY, reelZ}, [3]float64{-0.185, reelY, reelZ}, 0.31, 0.31, 24)
	fb.redEnamel.AddFrustum([3]float64{0.115, reelY, reelZ}, [3]float64{0.14, reelY, reelZ}, 0.31, 0.31, 24)
	// Drum hub core.
	fb.castIron.AddFrustum([3]float64{-0.185, reelY, reelZ}, [3]float64{0.115, reelY, reelZ}, 0.10, 0.10, 16)

	// Concentric wound canvas fire hose coils between flanges.
	for layer := range 3 {
		majR := 0.145 + float64(layer)*0.052
		for coil := range 5 {
			cx := -0.15 + float64(coil)*0.058
			fb.canvasHose.addTorusAxisX(cx, reelY, reelZ, majR, 0.028, 22, 8)
		}
	}

	// Water supply standpipe & brass gate valve with red handwheel on the right interior.
	pipeX := 0.30
	fb.brushedSteel.AddCylinderY(pipeX, -0.10, 0.11, 0.96, 0.024, 0.024, 12)
	fb.polishedBrass.AddCylinderY(pipeX, -0.10, 0.72, 0.80, 0.036, 0.036, 12)
	fb.polishedBrass.AddFrustum([3]float64{pipeX, 0.76, -0.10}, [3]float64{pipeX, 0.76, 0.06}, 0.016, 0.016, 10)
	// Red valve handwheel.
	fb.redEnamel.AddFrustum([3]float64{pipeX, 0.76, 0.06}, [3]float64{pipeX, 0.76, 0.085}, 0.09, 0.09, 16)
	fb.polishedBrass.AddFrustum([3]float64{pipeX, 0.76, 0.085}, [3]float64{pipeX, 0.76, 0.105}, 0.022, 0.018, 8)

	// Brass shutoff nozzle resting in vertical clip on right side.
	nozX := 0.31
	nozZ := 0.10
	fb.polishedBrass.AddCylinderY(nozX, nozZ, 0.24, 0.32, 0.032, 0.032, 12)
	fb.polishedBrass.AddCylinderY(nozX, nozZ, 0.32, 0.56, 0.028, 0.016, 12)
	fb.blackRubber.AddCylinderY(nozX, nozZ, 0.54, 0.59, 0.024, 0.026, 12) // bumper tip
	// Shutoff bail lever handle.
	fb.castIron.AddBox(nozX-0.01, nozX+0.01, 0.36, 0.48, nozZ+0.02, nozZ+0.07)
	// Trailing hose segment from reel to nozzle.
	fb.canvasHose.AddFrustum([3]float64{0.08, reelY - 0.24, reelZ + 0.12}, [3]float64{nozX, 0.24, nozZ}, 0.026, 0.026, 10)
}

// ============================================================================
// Preset 3: alarm-box
// Classic cast-iron street call-box post with pull-lever housing and glowing red beacon globe.
// ============================================================================
func fstaBuildAlarmBox(fb *fstaBuilders, rng *fstaRNG) {
	// Concrete sidewalk curb base.
	fb.concrete.AddBox(-0.27, 0.27, 0.0, 0.06, -0.27, 0.27)
	// Fluted cast-iron octagonal pedestal base.
	fb.castIron.AddCylinderY(0, 0, 0.06, 0.14, 0.21, 0.19, 8)
	fb.castIron.AddCylinderY(0, 0, 0.14, 0.46, 0.165, 0.125, 8)
	fb.castIron.AddCylinderY(0, 0, 0.46, 0.52, 0.14, 0.105, 12)
	// Main vertical cast-iron post column.
	fb.castIron.AddCylinderY(0, 0, 0.52, 1.88, 0.068, 0.056, 14)
	// Reflective safety band on post.
	fb.reflectiveYellow.AddCylinderY(0, 0, 0.84, 0.92, 0.070, 0.070, 14)

	// Classic red fire alarm pull-box housing mounted at ergonomic height (1.12m - 1.56m).
	boxY0, boxY1 := 1.12, 1.56
	fb.redEnamel.AddBox(-0.145, 0.145, boxY0, boxY1, 0.02, 0.22)
	// Peaked heritage roof hood over pull-box.
	fb.redEnamel.AddTaperedBox(0, 0.12, boxY1, boxY1+0.10, 0.31, 0.23, 0.14, 0.14)
	// Brass trim bezel & recessed faceplate on front (+Z).
	fb.polishedBrass.AddBox(-0.125, 0.125, boxY0+0.03, boxY1-0.03, 0.215, 0.232)
	fb.castIron.AddBox(-0.105, 0.105, boxY0+0.06, boxY1-0.06, 0.228, 0.242)
	// Pull-down white/brass T-handle lever.
	leverDrop := rng.RangeF(0.0, 0.015)
	fb.brushedSteel.AddBox(-0.055, 0.055, boxY0+0.19-leverDrop, boxY0+0.23-leverDrop, 0.240, 0.285)
	fb.polishedBrass.AddBox(-0.020, 0.020, boxY0+0.12-leverDrop, boxY0+0.20-leverDrop, 0.245, 0.275)
	// Small brass instruction plaque above lever.
	fb.reflectiveYellow.AddBox(-0.085, 0.085, boxY1-0.14, boxY1-0.075, 0.240, 0.248)
	// Side brass alarm bell dome.
	fb.polishedBrass.AddSphere(0.155, 1.38, 0.12, 0.045, 0.065, 0.065, 12, 6, false)

	// Upper lantern collar & decorative crown bracket.
	fb.castIron.AddCylinderY(0, 0, 1.88, 1.98, 0.092, 0.115, 12)
	fb.polishedBrass.AddCylinderY(0, 0, 1.98, 2.02, 0.118, 0.108, 14)

	// Glowing red emergency beacon globe + protective cast-iron guard ribs.
	fb.beaconEmissive.AddSphere(0, 2.15, 0, 0.115, 0.145, 0.115, 18, 10, false)
	for i := range 4 {
		a := math.Pi/4.0 + 0.5*math.Pi*float64(i)
		cx, cz := 0.128*math.Cos(a), 0.128*math.Sin(a)
		fb.castIron.AddFrustum([3]float64{cx * 0.85, 2.01, cz * 0.85}, [3]float64{cx, 2.15, cz}, 0.008, 0.008, 6)
		fb.castIron.AddFrustum([3]float64{cx, 2.15, cz}, [3]float64{cx * 0.55, 2.30, cz * 0.55}, 0.008, 0.008, 6)
	}
	// Finial cap above globe.
	fb.castIron.AddCylinderY(0, 0, 2.285, 2.325, 0.062, 0.032, 12)
	fb.polishedBrass.AddCylinderY(0, 0, 2.325, 2.36, 0.022, 0.004, 8)
}

// ============================================================================
// Preset 4: fire-pole-bay
// Two-level steel mezzanine opening with polished brass sliding fire pole,
// safety rail, and rubber landing mat.
// ============================================================================
func fstaBuildFirePoleBay(fb *fstaBuilders, rng *fstaRNG) {
	// Ground apparatus bay floor pad.
	fb.concrete.AddBox(-1.40, 1.40, 0.0, 0.08, -1.30, 1.30)

	// Thick circular black rubber landing mat with yellow hazard rim.
	fb.reflectiveYellow.AddCylinderY(0, 0, 0.08, 0.115, 0.72, 0.70, 28)
	fb.blackRubber.AddCylinderY(0, 0, 0.08, 0.145, 0.64, 0.62, 28)

	// Polished brass sliding fire pole spanning ground to upper ceiling frame.
	poleR := 0.044
	fb.polishedBrass.AddCylinderY(0, 0, 0.14, 3.85, poleR, poleR, 20)
	// Base floor flange & upper ceiling mount collar.
	fb.polishedBrass.AddCylinderY(0, 0, 0.14, 0.185, 0.11, 0.07, 18)
	fb.polishedBrass.AddTorusY(0, 2.86, 0, 0.52, 0.032, 24, 8)

	// Four structural steel mezzanine corner columns with bolted base plates.
	colCoords := [][2]float64{{-1.24, -1.14}, {1.24, -1.14}, {-1.24, 1.14}, {1.24, 1.14}}
	for _, cc := range colCoords {
		fb.castIron.AddBox(cc[0]-0.11, cc[0]+0.11, 0.08, 0.11, cc[1]-0.11, cc[1]+0.11)
		fb.brushedSteel.AddBox(cc[0]-0.07, cc[0]+0.07, 0.11, 2.74, cc[1]-0.07, cc[1]+0.07)
	}

	// Upper mezzanine steel deck at y = 2.74..2.90 with square cutout around the pole ([-0.56, 0.56] x [-0.56, 0.56]).
	deckY0, deckY1 := 2.74, 2.90
	fb.castIron.AddBox(-1.38, 1.38, deckY0, deckY1, -1.28, -0.56) // back slab
	fb.castIron.AddBox(-1.38, 1.38, deckY0, deckY1, 0.56, 1.28)   // front slab
	fb.castIron.AddBox(-1.38, -0.56, deckY0, deckY1, -0.56, 0.56) // left slab
	fb.castIron.AddBox(0.56, 1.38, deckY0, deckY1, -0.56, 0.56)   // right slab
	// High-vis yellow fascia edge trim along the mezzanine deck perimeter.
	fb.reflectiveYellow.AddBox(-1.39, 1.39, deckY0, deckY1, 1.27, 1.30)
	fb.reflectiveYellow.AddBox(-0.56, 0.56, deckY0, deckY1+0.02, -0.58, -0.54)
	fb.reflectiveYellow.AddBox(-0.56, 0.56, deckY0, deckY1+0.02, 0.54, 0.58)
	fb.reflectiveYellow.AddBox(-0.58, -0.54, deckY0, deckY1+0.02, -0.56, 0.56)
	fb.reflectiveYellow.AddBox(0.54, 0.58, deckY0, deckY1+0.02, -0.56, 0.56)

	// Safety guardrails around the pole cutout and mezzanine perimeter (y = 2.90..3.85).
	railTop := 3.82
	railMid := 3.38
	postCoords := [][2]float64{
		{-0.60, -0.60}, {0.60, -0.60}, {-0.60, 0.60}, {0.60, 0.60},
		{-1.30, -1.20}, {1.30, -1.20}, {-1.30, 1.20}, {1.30, 1.20},
	}
	for _, pc := range postCoords {
		fb.reflectiveYellow.AddCylinderY(pc[0], pc[1], deckY1, railTop, 0.022, 0.022, 10)
	}
	// Cutout inner guardrails on back, left, right (front open for firefighter jump-in).
	for _, ry := range []float64{railMid, railTop} {
		fb.reflectiveYellow.AddFrustum([3]float64{-0.60, ry, -0.60}, [3]float64{0.60, ry, -0.60}, 0.018, 0.018, 10)
		fb.reflectiveYellow.AddFrustum([3]float64{-0.60, ry, -0.60}, [3]float64{-0.60, ry, 0.60}, 0.018, 0.018, 10)
		fb.reflectiveYellow.AddFrustum([3]float64{0.60, ry, -0.60}, [3]float64{0.60, ry, 0.60}, 0.018, 0.018, 10)
		// Outer mezzanine back & side rails.
		fb.redEnamel.AddFrustum([3]float64{-1.30, ry, -1.20}, [3]float64{1.30, ry, -1.20}, 0.020, 0.020, 10)
		fb.redEnamel.AddFrustum([3]float64{-1.30, ry, -1.20}, [3]float64{-1.30, ry, 1.20}, 0.020, 0.020, 10)
		fb.redEnamel.AddFrustum([3]float64{1.30, ry, -1.20}, [3]float64{1.30, ry, 1.20}, 0.020, 0.020, 10)
	}

	// Overhead steel mounting yoke & emergency alert indicator light.
	fb.brushedSteel.AddBox(-0.62, 0.62, 3.78, 3.85, -0.05, 0.05)
	_ = rng.NextF()
	fb.beaconEmissive.AddSphere(0, 2.70, 1.24, 0.065, 0.055, 0.065, 14, 8, false)
	fb.castIron.AddBox(-0.08, 0.08, 2.72, 2.76, 1.16, 1.28)
}

// ============================================================================
// Preset 5: gear-locker
// Open-mesh red steel turnout-gear locker rack with helmets, boots,
// breathing tanks, and reflective coats.
// ============================================================================
func fstaBuildGearLocker(fb *fstaBuilders, rng *fstaRNG) {
	const bays = 3
	bayW := 0.70
	totalW := float64(bays) * bayW // 2.10m
	xStart := -totalW * 0.5

	// Heavy steel base plinth & bench seat front lip.
	fb.castIron.AddBox(xStart-0.03, xStart+totalW+0.03, 0.0, 0.07, -0.34, 0.34)
	fb.redEnamel.AddBox(xStart-0.03, xStart+totalW+0.03, 0.07, 0.12, -0.32, 0.32)

	// Locker top header beam & upper helmet shelf (y=1.68).
	fb.redEnamel.AddBox(xStart-0.03, xStart+totalW+0.03, 2.10, 2.16, -0.32, 0.28)
	fb.redEnamel.AddBox(xStart, xStart+totalW, 1.66, 1.70, -0.30, 0.26)
	// Lower boot grating shelf (y=0.38).
	fb.brushedSteel.AddBox(xStart, xStart+totalW, 0.36, 0.39, -0.30, 0.28)

	// Vertical frame posts & open-mesh side/back divider grids.
	for i := 0; i <= bays; i++ {
		px := xStart + float64(i)*bayW
		fb.redEnamel.AddBox(px-0.022, px+0.022, 0.07, 2.16, -0.32, -0.27)
		fb.redEnamel.AddBox(px-0.022, px+0.022, 0.07, 2.16, 0.23, 0.28)
		// Open-mesh horizontal & vertical side divider bars.
		for r := range 6 {
			ry := 0.38 + float64(r)*0.28
			fb.redEnamel.AddBox(px-0.008, px+0.008, ry, ry+0.016, -0.28, 0.24)
		}
		for c := range 3 {
			cz := -0.20 + float64(c)*0.18
			fb.redEnamel.AddBox(px-0.008, px+0.008, 0.12, 2.10, cz, cz+0.014)
		}
	}
	// Open-mesh rear wall grid bars.
	for r := range 7 {
		ry := 0.26 + float64(r)*0.28
		fb.redEnamel.AddBox(xStart, xStart+totalW, ry, ry+0.016, -0.30, -0.28)
	}
	for c := range 10 {
		cx := xStart + 0.10 + float64(c)*0.21
		fb.redEnamel.AddBox(cx, cx+0.014, 0.12, 2.10, -0.30, -0.28)
	}

	// Populate each bay with turnout coat, firefighter helmet, rubber boots, and SCBA breathing tank.
	for i := range bays {
		cx := xStart + (float64(i)+0.5)*bayW
		jitter := rng.RangeF(-0.025, 0.025)

		// Steel hanging rod.
		fb.brushedSteel.AddFrustum([3]float64{cx - 0.32, 1.60, -0.04}, [3]float64{cx + 0.32, 1.60, -0.04}, 0.014, 0.014, 8)

		// Hanging turnout coat (heavy canvas body + sleeves + high-vis yellow reflective bands).
		coatX := cx - 0.10 + jitter
		fb.canvasHose.AddTaperedBox(coatX, -0.04, 0.72, 1.54, 0.34, 0.18, 0.28, 0.14)
		// Reflective lime-yellow safety stripes around torso & hem.
		fb.reflectiveYellow.AddBox(coatX-0.172, coatX+0.172, 0.80, 0.87, -0.135, 0.055)
		fb.reflectiveYellow.AddBox(coatX-0.160, coatX+0.160, 1.12, 1.18, -0.125, 0.045)
		// Silver clasps down front.
		for k := range 3 {
			cy := 0.96 + float64(k)*0.16
			fb.brushedSteel.AddBox(coatX-0.015, coatX+0.015, cy, cy+0.035, 0.045, 0.068)
		}

		// SCBA breathing air cylinder tank mounted on right side of bay.
		tankX := cx + 0.17
		fb.reflectiveYellow.AddCylinderY(tankX, -0.10, 0.92, 1.44, 0.076, 0.076, 14)
		fb.reflectiveYellow.AddSphere(tankX, 1.44, -0.10, 0.076, 0.065, 0.076, 14, 6, true)
		fb.blackRubber.AddCylinderY(tankX, -0.10, 0.89, 0.93, 0.079, 0.079, 14)
		fb.polishedBrass.AddCylinderY(tankX, -0.10, 1.50, 1.57, 0.022, 0.018, 10)
		// Tank valve wheel.
		fb.castIron.AddFrustum([3]float64{tankX, 1.55, -0.10}, [3]float64{tankX, 1.55, -0.03}, 0.025, 0.025, 10)

		// Firefighter helmet on upper shelf (y = 1.70).
		helmX := cx + jitter*0.6
		helmZ := 0.02
		fb.redEnamel.AddCylinderY(helmX, helmZ, 1.70, 1.73, 0.175, 0.165, 18)                    // brim
		fb.redEnamel.AddBox(helmX-0.13, helmX+0.13, 1.70, 1.725, helmZ-0.21, helmZ-0.10)         // rear ducktail
		fb.redEnamel.AddSphere(helmX, 1.725, helmZ, 0.125, 0.135, 0.145, 16, 8, true)            // crown
		fb.polishedBrass.AddBox(helmX-0.055, helmX+0.055, 1.74, 1.85, helmZ+0.125, helmZ+0.145)  // front shield
		fb.reflectiveYellow.AddBox(helmX-0.128, helmX+0.128, 1.76, 1.79, helmZ-0.04, helmZ+0.05) // side stripe

		// Pair of black rubber turnout boots with yellow safety trim on bottom floor & boot shelf.
		for _, bxOff := range []float64{-0.11, 0.11} {
			bx := cx + bxOff
			// Boot shaft.
			fb.blackRubber.AddCylinderY(bx, 0.02, 0.12, 0.35, 0.058, 0.064, 12)
			// Boot toe box.
			fb.blackRubber.AddBox(bx-0.058, bx+0.058, 0.12, 0.20, 0.02, 0.18)
			// Yellow safety toe & cuff stripe.
			fb.reflectiveYellow.AddBox(bx-0.060, bx+0.060, 0.12, 0.145, 0.02, 0.185)
			fb.reflectiveYellow.AddCylinderY(bx, 0.02, 0.31, 0.34, 0.065, 0.066, 12)
		}
	}
}

// ============================================================================
// Preset 6: rescue-rack
// Steel equipment rack holding extension ladders, fire axes, halligan bars,
// and red fire extinguishers.
// ============================================================================
func fstaBuildRescueRack(fb *fstaBuilders, rng *fstaRNG) {
	// Heavy-duty freestanding steel rack frame.
	fb.castIron.AddBox(-1.15, 1.15, 0.0, 0.07, -0.42, 0.42)
	// Four vertical red steel uprights.
	uprightX := []float64{-1.08, -0.36, 0.36, 1.08}
	for _, ux := range uprightX {
		fb.redEnamel.AddBox(ux-0.032, ux+0.032, 0.07, 2.04, -0.34, -0.28)
		fb.redEnamel.AddBox(ux-0.032, ux+0.032, 0.07, 1.12, 0.24, 0.30)
		// Angled A-frame side brace.
		fb.redEnamel.AddFrustum([3]float64{ux, 1.12, 0.27}, [3]float64{ux, 2.00, -0.31}, 0.022, 0.022, 8)
	}
	// Horizontal crossbars & storage shelves.
	fb.redEnamel.AddBox(-1.10, 1.10, 1.98, 2.04, -0.35, -0.27)
	fb.redEnamel.AddBox(-1.10, 1.10, 1.24, 1.30, -0.35, -0.27)
	fb.brushedSteel.AddBox(-1.08, 1.08, 0.07, 0.11, -0.34, 0.30) // lower extinguisher deck
	fb.brushedSteel.AddBox(-1.08, 0.36, 0.72, 0.76, -0.32, 0.22) // mid tool tray
	fb.reflectiveYellow.AddBox(-1.12, 1.12, 0.07, 0.11, 0.29, 0.33)

	// Extension aluminum ladder mounted vertically/slightly angled on the right bay (x = 0.52..0.98).
	ladX0, ladX1 := 0.54, 0.96
	for _, lx := range []float64{ladX0, ladX1} {
		// Base section rail.
		fb.brushedSteel.AddFrustum([3]float64{lx, 0.07, 0.24}, [3]float64{lx, 2.24, -0.18}, 0.024, 0.024, 8)
		// Fly (extension) rail slightly offset in Z.
		fb.brushedSteel.AddFrustum([3]float64{lx, 0.32, 0.12}, [3]float64{lx, 2.26, -0.26}, 0.020, 0.020, 8)
		// Black rubber ladder feet.
		fb.blackRubber.AddBox(lx-0.032, lx+0.032, 0.07, 0.13, 0.20, 0.28)
	}
	// 8 ladder rungs.
	for r := range 8 {
		t := 0.10 + float64(r)*0.115
		ry := 0.07 + t*(2.24-0.07)
		rz := 0.24 + t*(-0.18-0.24)
		fb.brushedSteel.AddFrustum([3]float64{ladX0, ry, rz}, [3]float64{ladX1, ry, rz}, 0.013, 0.013, 8)
	}

	// Pair of pickhead fire axes hung on the central tool bay (x = -0.20, 0.16).
	for _, axX := range []float64{-0.20, 0.14} {
		jitter := rng.RangeF(-0.015, 0.015)
		x := axX + jitter
		// Hickory wood / fiberglass handle.
		fb.woodHandle.AddCylinderY(x, -0.20, 0.86, 1.76, 0.018, 0.020, 10)
		// Red-painted steel axe head + polished cutting blade + rear pick spike.
		fb.redEnamel.AddBox(x-0.022, x+0.022, 1.66, 1.78, -0.25, -0.14)
		fb.brushedSteel.AddBox(x-0.008, x+0.008, 1.64, 1.80, -0.14, -0.05)                                  // blade
		fb.brushedSteel.AddFrustum([3]float64{x, 1.72, -0.24}, [3]float64{x, 1.70, -0.32}, 0.018, 0.004, 6) // pick
	}

	// Steel Halligan forcible-entry bar mounted between the axes.
	hx := -0.03
	fb.castIron.AddCylinderY(hx, -0.20, 0.84, 1.68, 0.016, 0.016, 10)
	// Adze & pike head at top.
	fb.brushedSteel.AddBox(hx-0.03, hx+0.03, 1.65, 1.72, -0.29, -0.10)
	// Fork claw at bottom.
	fb.brushedSteel.AddBox(hx-0.04, hx+0.04, 0.78, 0.86, -0.22, -0.17)

	// Three pressurized red fire extinguishers on the left lower deck (x = -0.92, -0.68, -0.44).
	for i := range 3 {
		ex := -0.92 + float64(i)*0.24
		ez := 0.06
		// Cylinder body & domed top.
		fb.redEnamel.AddCylinderY(ex, ez, 0.11, 0.56, 0.082, 0.082, 16)
		fb.redEnamel.AddSphere(ex, 0.56, ez, 0.082, 0.065, 0.082, 16, 6, true)
		fb.reflectiveYellow.AddBox(ex-0.055, ex+0.055, 0.28, 0.44, ez+0.075, ez+0.088) // instruction label
		// Brass valve assembly & squeeze levers.
		fb.polishedBrass.AddCylinderY(ex, ez, 0.62, 0.68, 0.022, 0.020, 10)
		fb.brushedSteel.AddBox(ex-0.01, ex+0.01, 0.66, 0.70, ez-0.09, ez+0.02)
		fb.brushedSteel.AddBox(ex-0.01, ex+0.01, 0.62, 0.65, ez-0.08, ez+0.02)
		// Black rubber discharge hose & horn.
		fb.blackRubber.AddFrustum([3]float64{ex + 0.02, 0.64, ez}, [3]float64{ex + 0.095, 0.48, ez + 0.02}, 0.012, 0.012, 8)
		fb.blackRubber.AddFrustum([3]float64{ex + 0.095, 0.48, ez + 0.02}, [3]float64{ex + 0.095, 0.28, ez + 0.02}, 0.014, 0.032, 10)
	}
}

// ============================================================================
// Preset 7: dispatch-console
// Multi-screen emergency dispatch desk with glowing city map monitors,
// radio handset, and status alarm light.
// ============================================================================
func fstaBuildDispatchConsole(fb *fstaBuilders, rng *fstaRNG) {
	// Left & right equipment pedestal cabinets + rear cable spine.
	fb.castIron.AddBox(-1.22, -0.68, 0.0, 0.74, -0.54, 0.42)
	fb.castIron.AddBox(0.68, 1.22, 0.0, 0.74, -0.54, 0.42)
	fb.castIron.AddBox(-0.68, 0.68, 0.16, 0.74, -0.54, -0.34)
	// Red enamel cabinet drawer fronts with brushed steel handles.
	for _, sideX := range []float64{-0.95, 0.95} {
		for d := range 3 {
			dy0 := 0.08 + float64(d)*0.21
			fb.redEnamel.AddBox(sideX-0.23, sideX+0.23, dy0, dy0+0.18, 0.42, 0.45)
			fb.brushedSteel.AddBox(sideX-0.09, sideX+0.09, dy0+0.08, dy0+0.11, 0.45, 0.475)
		}
	}

	// Main contoured desktop slab with dark rubber work mat.
	fb.brushedSteel.AddBox(-1.23, 1.23, 0.74, 0.80, -0.56, 0.52)
	fb.blackRubber.AddBox(-0.66, 0.66, 0.80, 0.815, -0.18, 0.44)

	// Rear angled switchboard riser turret.
	fb.castIron.AddBox(-1.18, 1.18, 0.80, 0.96, -0.54, -0.22)
	fb.redEnamel.AddBox(-1.18, 1.18, 0.94, 0.98, -0.54, -0.20)
	// Illuminated dispatch alert switch buttons along turret face.
	for i := range 10 {
		bx := -0.90 + float64(i)*0.20
		if i%3 == 0 {
			fb.beaconEmissive.AddBox(bx-0.035, bx+0.035, 0.84, 0.89, -0.22, -0.19)
		} else {
			fb.reflectiveYellow.AddBox(bx-0.035, bx+0.035, 0.84, 0.89, -0.22, -0.19)
		}
	}

	// Three widescreen monitors on brushed steel stands: center city map + angled left/right status monitors.
	// Center tactical city map monitor.
	fb.brushedSteel.AddCylinderY(0, -0.34, 0.96, 1.18, 0.032, 0.032, 10)
	fb.castIron.AddBox(-0.42, 0.42, 1.02, 1.48, -0.36, -0.30)
	fb.screenEmissive.AddBox(-0.39, 0.39, 1.05, 1.45, -0.30, -0.288)
	// Red incident marker blip on city map screen.
	blipX := rng.RangeF(-0.18, 0.18)
	fb.beaconEmissive.AddBox(blipX-0.035, blipX+0.035, 1.22, 1.29, -0.288, -0.280)

	// Left & right angled wing monitors.
	for _, sign := range []float64{-1.0, 1.0} {
		mx := sign * 0.78
		mz := -0.22
		yaw := -sign * 0.34
		fb.brushedSteel.AddCylinderY(mx, mz-0.03, 0.96, 1.16, 0.026, 0.026, 10)
		fb.castIron.AddRotatedBoxY(mx, mz, 0.62, 0.055, 1.02, 1.42, yaw)
		fb.screenEmissive.AddRotatedBoxY(mx-sign*0.012, mz+0.026, 0.56, 0.014, 1.05, 1.39, yaw)
	}

	// Dispatch keyboard & trackball unit in center.
	fb.castIron.AddBox(-0.26, 0.22, 0.815, 0.845, 0.10, 0.30)
	fb.brushedSteel.AddBox(-0.24, 0.20, 0.845, 0.855, 0.12, 0.28)
	fb.blackRubber.AddSphere(0.32, 0.83, 0.20, 0.038, 0.026, 0.038, 12, 6, true)

	// Radio base unit & handset on left wing + gooseneck dispatch microphone on right wing.
	fb.castIron.AddBox(-1.02, -0.74, 0.80, 0.90, 0.04, 0.30)
	fb.blackRubber.AddFrustum([3]float64{-0.96, 0.92, 0.08}, [3]float64{-0.80, 0.92, 0.26}, 0.026, 0.026, 10) // handset
	fb.polishedBrass.AddCylinderY(-0.78, 0.12, 0.90, 0.93, 0.018, 0.018, 8)                                   // volume knob
	// Gooseneck mic on right side.
	fb.castIron.AddCylinderY(0.84, 0.16, 0.80, 0.84, 0.055, 0.048, 12)
	fb.brushedSteel.AddFrustum([3]float64{0.84, 0.84, 0.16}, [3]float64{0.76, 1.04, 0.20}, 0.008, 0.008, 8)
	fb.blackRubber.AddSphere(0.75, 1.05, 0.21, 0.024, 0.028, 0.024, 10, 6, false)

	// Top-mounted red emergency status alarm light above the center monitor.
	fb.castIron.AddCylinderY(0, -0.33, 1.48, 1.50, 0.068, 0.064, 14)
	fb.beaconEmissive.AddCylinderY(0, -0.33, 1.50, 1.56, 0.054, 0.046, 14)
}

// ============================================================================
// Preset 8: firehouse-bay
// Complete curated firehouse apparatus bay vignette combining fire pole bay,
// gear lockers, hose reel, rescue rack, and dispatch console.
// ============================================================================
func fstaBuildFirehouseBay(fb *fstaBuilders, rng *fstaRNG) {
	// Apparatus bay concrete floor slab (8.80m x 6.80m).
	fb.concrete.AddBox(-4.40, 4.40, 0.0, 0.12, -3.40, 3.40)

	// Yellow painted apparatus lane stripes & floor drain grate in the center bay.
	fb.reflectiveYellow.AddBox(-1.60, -1.46, 0.12, 0.128, -2.60, 3.20)
	fb.reflectiveYellow.AddBox(1.46, 1.60, 0.12, 0.128, -2.60, 3.20)
	fb.castIron.AddBox(-0.42, 0.42, 0.12, 0.132, 0.40, 1.05)

	// Heritage/modern brick back wall & side half-walls with structural steel columns and header beam.
	fb.redBrick.AddBox(-4.40, 4.40, 0.12, 4.05, -3.40, -3.12) // rear wall
	fb.redBrick.AddBox(-4.40, -4.12, 0.12, 4.05, -3.40, 2.60) // left wall
	fb.redBrick.AddBox(4.12, 4.40, 0.12, 4.05, -3.40, 1.60)   // right wall
	// Overhead apparatus bay header beam & steel roof trusses.
	fb.redEnamel.AddBox(-4.40, 4.40, 3.82, 4.20, 2.40, 2.75) // front bay door lintel
	fb.brushedSteel.AddBox(-4.40, 4.40, 3.92, 4.12, -3.15, -2.90)
	fb.brushedSteel.AddBox(-4.40, 4.40, 3.92, 4.12, -0.30, -0.05)
	// Front bay entrance steel columns.
	fb.castIron.AddBox(-4.38, -4.08, 0.12, 3.82, 2.42, 2.72)
	fb.castIron.AddBox(4.08, 4.38, 0.12, 3.82, 2.42, 2.72)
	// Overhead emergency red turnout light bar on the front lintel.
	fb.castIron.AddBox(-1.20, 1.20, 3.68, 3.82, 2.68, 2.82)
	fb.beaconEmissive.AddBox(-1.05, -0.35, 3.70, 3.80, 2.80, 2.86)
	fb.beaconEmissive.AddBox(0.35, 1.05, 3.70, 3.80, 2.80, 2.86)

	// 1) Fire Pole Bay in the left-rear mezzanine corner.
	var poleFB fstaBuilders
	fstaBuildFirePoleBay(&poleFB, rng)
	fstaStampBuilders(fb, &poleFB, -2.65, 0.12, -1.75, 0)

	// 2) Turnout Gear Locker along the right-rear wall, facing -X into the bay.
	var lockerFB fstaBuilders
	fstaBuildGearLocker(&lockerFB, rng)
	fstaStampBuilders(fb, &lockerFB, 3.65, 0.12, -1.50, -0.5*math.Pi)

	// 3) Rescue Equipment Rack against the center-rear wall, facing +Z.
	var rackFB fstaBuilders
	fstaBuildRescueRack(&rackFB, rng)
	fstaStampBuilders(fb, &rackFB, 0.55, 0.12, -2.62, 0)

	// 4) Fire Hose Reel mounted along the left wall, facing +X into the bay.
	var reelFB fstaBuilders
	fstaBuildHoseReel(&reelFB, rng)
	fstaStampBuilders(fb, &reelFB, -3.76, 0.12, 1.15, 0.5*math.Pi)

	// 5) Emergency Dispatch Console in the front-right watch office alcove, angled toward bay center.
	var consoleFB fstaBuilders
	fstaBuildDispatchConsole(&consoleFB, rng)
	fstaStampBuilders(fb, &consoleFB, 2.75, 0.12, 1.35, -0.65)

	// 6) Classic street Fire Hydrant on the front-left apron outside the bay entrance.
	var hydFB fstaBuilders
	fstaBuildFireHydrant(&hydFB, rng)
	fstaStampBuilders(fb, &hydFB, -3.60, 0.12, 2.95, 0.20)
}

// BuildFirestation generates a deterministic, ground-aligned (Y=0) procedural fire station,
// emergency, or rescue prop asset with rich PBR materials, clean UVs, outward unit normals,
// and glTF tangents.
func BuildFirestation(opts FirestationOptions) (*scenemodel.Built, FirestationReport, error) {
	norm, err := fstaResolveOpts(opts)
	if err != nil {
		return nil, FirestationReport{}, err
	}

	rng := fstaNewRNG(norm.seed)
	var fb fstaBuilders

	switch norm.assetType {
	case FirestationTypeFireHydrant:
		fstaBuildFireHydrant(&fb, rng)
	case FirestationTypeHoseReel:
		fstaBuildHoseReel(&fb, rng)
	case FirestationTypeAlarmBox:
		fstaBuildAlarmBox(&fb, rng)
	case FirestationTypeFirePoleBay:
		fstaBuildFirePoleBay(&fb, rng)
	case FirestationTypeGearLocker:
		fstaBuildGearLocker(&fb, rng)
	case FirestationTypeRescueRack:
		fstaBuildRescueRack(&fb, rng)
	case FirestationTypeDispatchConsole:
		fstaBuildDispatchConsole(&fb, rng)
	case FirestationTypeFirehouseBay:
		fstaBuildFirehouseBay(&fb, rng)
	}

	type fstaSlot struct {
		name    string
		builder *fstaMeshBuilder
		mat     fstaMatDef
	}
	pal := norm.palette
	slots := []fstaSlot{
		{name: "red_enamel", builder: &fb.redEnamel, mat: pal.redEnamel},
		{name: "polished_brass", builder: &fb.polishedBrass, mat: pal.polishedBrass},
		{name: "brushed_steel", builder: &fb.brushedSteel, mat: pal.brushedSteel},
		{name: "cast_iron", builder: &fb.castIron, mat: pal.castIron},
		{name: "red_brick", builder: &fb.redBrick, mat: pal.redBrick},
		{name: "concrete", builder: &fb.concrete, mat: pal.concrete},
		{name: "canvas_hose", builder: &fb.canvasHose, mat: pal.canvasHose},
		{name: "reflective_yellow", builder: &fb.reflectiveYellow, mat: pal.reflectiveYellow},
		{name: "black_rubber", builder: &fb.blackRubber, mat: pal.blackRubber},
		{name: "wood_handle", builder: &fb.woodHandle, mat: pal.woodHandle},
		{name: "clear_glass", builder: &fb.clearGlass, mat: pal.clearGlass},
		{name: "beacon_emissive", builder: &fb.beaconEmissive, mat: pal.beaconEmissive},
		{name: "screen_emissive", builder: &fb.screenEmissive, mat: pal.screenEmissive},
	}

	// Apply optional non-uniform dimension scaling if caller overrode width, depth, or height.
	sx := norm.width / norm.defW
	sy := norm.height / norm.defH
	sz := norm.depth / norm.defD
	if math.Abs(sx-1.0) > 1e-6 || math.Abs(sy-1.0) > 1e-6 || math.Abs(sz-1.0) > 1e-6 {
		invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
		for _, sl := range slots {
			for i := range sl.builder.Pos {
				p := sl.builder.Pos[i]
				sl.builder.Pos[i] = math3d.Vec3{
					X: float32(float64(p.X) * sx),
					Y: float32(float64(p.Y) * sy),
					Z: float32(float64(p.Z) * sz),
				}
				n := sl.builder.Nrm[i]
				nn := fstaNormalize3([3]float64{
					float64(n.X) * invX,
					float64(n.Y) * invY,
					float64(n.Z) * invZ,
				})
				sl.builder.Nrm[i] = math3d.Vec3{
					X: float32(nn[0]),
					Y: float32(nn[1]),
					Z: float32(nn[2]),
				}
			}
		}
	}

	// Enforce exact Y = 0 ground alignment across all builders.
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
			return nil, FirestationReport{}, fmt.Errorf("scene: firestation %s %s tangents: %w", norm.assetType, sl.name, err)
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
		if sl.mat.emissive.X > 0 || sl.mat.emissive.Y > 0 || sl.mat.emissive.Z > 0 {
			hasEmissive = true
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
		return nil, FirestationReport{}, fmt.Errorf("scene: firestation %q produced no geometry", norm.assetType)
	}

	nodeName := "firestation_" + strings.ReplaceAll(norm.assetType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, FirestationReport{}, err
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

	report := FirestationReport{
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
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
		HasEmissive: hasEmissive,
	}
	return built, report, nil
}

func fstaRoundF32(v float64) float32 {
	r := math.Round(v*1000.0) / 1000.0
	if r == 0 {
		return 0
	}
	return float32(r)
}

func fstaLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(fstaClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

// BuildFirestationSceneDoc constructs a companion NSGo Game v4 SceneDoc with firehouse
// lighting, emergency beacon accent, and 3/4 hero camera framing.
func BuildFirestationSceneDoc(report FirestationReport, modelPath string) (*sceneformat.SceneDoc, error) {
	if strings.TrimSpace(modelPath) == "" {
		return nil, fmt.Errorf("scene: firestation scene model path cannot be empty")
	}
	pal, ok := fstaResolvePalette(report.Style)
	if !ok {
		pal, _ = fstaResolvePalette(DefaultFirestationStyle)
	}

	cx := 0.5 * (report.Bounds.Min[0] + report.Bounds.Max[0])
	cy := 0.5 * (report.Bounds.Min[1] + report.Bounds.Max[1])
	cz := 0.5 * (report.Bounds.Min[2] + report.Bounds.Max[2])

	dx := report.Bounds.Max[0] - report.Bounds.Min[0]
	dy := report.Bounds.Max[1] - report.Bounds.Min[1]
	dz := report.Bounds.Max[2] - report.Bounds.Min[2]
	radius := 0.5 * math.Sqrt(dx*dx+dy*dy+dz*dz)
	if radius < 0.65 {
		radius = 0.65
	}

	camDist := radius * 2.55
	camX := cx + camDist*0.60
	camY := max(0.55, cy+radius*0.42)
	camZ := cz + camDist*0.78
	camPitch, camYaw := fstaLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(42)
	near := float32(0.05)
	far := float32(max(120.0, camDist*8.0))
	ambInt := pal.ambInt
	iblInt := pal.iblInt
	expVal := pal.exposure
	fogDensity := pal.fogDensity
	fogMaxOp := float32(0.75)
	keyInt := pal.keyInt
	fillInt := pal.fillInt
	alertInt := pal.alertInt

	modelID := "firestation_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    fstaRoundF32(camX),
			Y:    fstaRoundF32(camY),
			PosZ: fstaRoundF32(camZ),
			RotX: fstaRoundF32(camPitch),
			RotY: fstaRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "firehouse_key",
			Name: "Firehouse Bay Key",
			X:    fstaRoundF32(cx + radius*0.65),
			Y:    fstaRoundF32(cy + radius*1.85 + 1.4),
			PosZ: fstaRoundF32(cz + radius*0.85),
			RotX: -0.88,
			RotY: 0.48,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyLightHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "firehouse_fill",
			Name: "Station Fill Light",
			X:    fstaRoundF32(cx - radius*0.85),
			Y:    fstaRoundF32(max(1.8, dy*0.95)),
			PosZ: fstaRoundF32(cz + radius*0.65),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillLightHex,
				Intensity: &fillInt,
				Range:     fstaRoundF32(max(7.0, radius*4.0)),
			},
		},
		{
			ID:   "emergency_beacon_accent",
			Name: "Emergency Beacon Accent",
			X:    fstaRoundF32(cx + dx*0.28),
			Y:    fstaRoundF32(max(1.2, dy*0.88)),
			PosZ: fstaRoundF32(cz + dz*0.36),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.alertHex,
				Intensity: &alertInt,
				Range:     fstaRoundF32(max(5.0, radius*2.8)),
			},
		},
		{
			ID:    modelID,
			Name:  "Firestation " + report.Type,
			Model: modelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Firestation - " + report.Type,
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
				HeightFalloff: 0.25,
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
	}, nil
}

// BuildFirestationSceneYAML constructs, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated fire station or rescue prop asset.
func BuildFirestationSceneYAML(report FirestationReport, modelPath string) ([]byte, error) {
	doc, err := BuildFirestationSceneDoc(report, modelPath)
	if err != nil {
		return nil, err
	}
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate firestation scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode firestation scene: %w", err)
	}
	return raw, nil
}
