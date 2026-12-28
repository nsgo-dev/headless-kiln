package scenepyramid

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

// Supported procedural prison, cellblock, and detention facility prop presets for BuildPrison.
const (
	PrisonTypeCellBars           = "cell-bars"
	PrisonTypeBunkCot            = "bunk-cot"
	PrisonTypeGuardTower         = "guard-tower"
	PrisonTypeInterrogationTable = "interrogation-table"
	PrisonTypeSecurityGate       = "security-gate"
	PrisonTypeCafeteriaBench     = "cafeteria-bench"
	PrisonTypeSearchlightPost    = "searchlight-post"
	PrisonTypeCellblockWing      = "cellblock-wing"
)

// Supported architectural and material styles for BuildPrison.
const (
	PrisonStyleConcreteModern = "concrete-modern"
	PrisonStyleIronVintage    = "iron-vintage"
	PrisonStyleSciFiDetention = "scifi-detention"
	PrisonStyleRustAbandoned  = "rust-abandoned"
)

// Default parameters for procedural prison and detention facility generation.
const (
	DefaultPrisonType  = PrisonTypeCellBars
	DefaultPrisonStyle = PrisonStyleConcreteModern
	DefaultPrisonSeed  = int64(1)
)

// PrisonTypes returns all 8 supported prison preset names in canonical order.
func PrisonTypes() []string {
	return []string{
		PrisonTypeCellBars,
		PrisonTypeBunkCot,
		PrisonTypeGuardTower,
		PrisonTypeInterrogationTable,
		PrisonTypeSecurityGate,
		PrisonTypeCafeteriaBench,
		PrisonTypeSearchlightPost,
		PrisonTypeCellblockWing,
	}
}

// PrisonStyles returns all 4 supported prison architectural style names in canonical order.
func PrisonStyles() []string {
	return []string{
		PrisonStyleConcreteModern,
		PrisonStyleIronVintage,
		PrisonStyleSciFiDetention,
		PrisonStyleRustAbandoned,
	}
}

// PrisonOptions configures procedural prison, cellblock, and detention facility prop generation.
// All assets rest flush on Y = 0 and face +Z.
type PrisonOptions struct {
	Type   string  `json:"type"`
	Style  string  `json:"style,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// PrisonReport summarizes a generated procedural prison or detention facility asset.
type PrisonReport struct {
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

type prsnMatDef struct {
	color        math3d.Vec4
	roughness    float32
	metallic     float32
	emissive     math3d.Vec3
	transmission float32
}

type prsnPalette struct {
	concrete        prsnMatDef
	darkIron        prsnMatDef
	stainlessSteel  prsnMatDef
	paintedSteel    prsnMatDef
	drabMattress    prsnMatDef
	foldedBlanket   prsnMatDef
	rubberDark      prsnMatDef
	securityGlass   prsnMatDef
	lampGlow        prsnMatDef
	searchlightGlow prsnMatDef
	statusRed       prsnMatDef
	statusGreen     prsnMatDef
	keyLightHex     string
	fillLightHex    string
	fogHex          string
	zenithHex       string
	horizonHex      string
}

type prsnResolvedOpts struct {
	assetType string
	style     string
	width     float64
	depth     float64
	height    float64
	seed      int64
	palette   prsnPalette
}

func prsnDefaultDims(assetType string) (w, d, h float64) {
	switch assetType {
	case PrisonTypeCellBars:
		return 3.20, 0.48, 2.85
	case PrisonTypeBunkCot:
		return 2.10, 0.92, 1.88
	case PrisonTypeGuardTower:
		return 3.80, 3.80, 7.60
	case PrisonTypeInterrogationTable:
		return 1.90, 1.50, 2.35
	case PrisonTypeSecurityGate:
		return 2.60, 0.65, 2.65
	case PrisonTypeCafeteriaBench:
		return 2.40, 1.55, 0.78
	case PrisonTypeSearchlightPost:
		return 1.35, 1.35, 5.80
	case PrisonTypeCellblockWing:
		return 8.40, 6.20, 3.20
	default:
		return 2.40, 1.40, 2.40
	}
}

func prsnHexColor(hex string) math3d.Vec4 {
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

func prsnHexEmissive(hex string, strength float32) math3d.Vec3 {
	c := prsnHexColor(hex)
	return math3d.Vec3{X: c.X * strength, Y: c.Y * strength, Z: c.Z * strength}
}

func prsnResolvePalette(style string) (prsnPalette, bool) {
	switch style {
	case PrisonStyleConcreteModern:
		return prsnPalette{
			concrete:        prsnMatDef{color: prsnHexColor("#7a7e82"), roughness: 0.88, metallic: 0.0},
			darkIron:        prsnMatDef{color: prsnHexColor("#2c3138"), roughness: 0.46, metallic: 0.84},
			stainlessSteel:  prsnMatDef{color: prsnHexColor("#bfc6ce"), roughness: 0.28, metallic: 0.92},
			paintedSteel:    prsnMatDef{color: prsnHexColor("#4c5660"), roughness: 0.44, metallic: 0.55},
			drabMattress:    prsnMatDef{color: prsnHexColor("#8c8e84"), roughness: 0.90, metallic: 0.0},
			foldedBlanket:   prsnMatDef{color: prsnHexColor("#4a5448"), roughness: 0.92, metallic: 0.0},
			rubberDark:      prsnMatDef{color: prsnHexColor("#1c1e22"), roughness: 0.80, metallic: 0.0},
			securityGlass:   prsnMatDef{color: prsnHexColor("#223846"), roughness: 0.08, metallic: 0.14, transmission: 0.48},
			lampGlow:        prsnMatDef{color: prsnHexColor("#f0f5ff"), roughness: 0.20, metallic: 0.0, emissive: prsnHexEmissive("#dce8ff", 3.0)},
			searchlightGlow: prsnMatDef{color: prsnHexColor("#fff8e8"), roughness: 0.16, metallic: 0.0, emissive: prsnHexEmissive("#fff4d8", 4.2)},
			statusRed:       prsnMatDef{color: prsnHexColor("#ff2c24"), roughness: 0.20, metallic: 0.0, emissive: prsnHexEmissive("#ff241c", 3.6)},
			statusGreen:     prsnMatDef{color: prsnHexColor("#24e868"), roughness: 0.20, metallic: 0.0, emissive: prsnHexEmissive("#20e460", 3.4)},
			keyLightHex:     "#dce6f5",
			fillLightHex:    "#9ab0c8",
			fogHex:          "#161a20",
			zenithHex:       "#0a0d12",
			horizonHex:      "#1d232b",
		}, true
	case PrisonStyleIronVintage:
		return prsnPalette{
			concrete:        prsnMatDef{color: prsnHexColor("#6c665c"), roughness: 0.90, metallic: 0.0},
			darkIron:        prsnMatDef{color: prsnHexColor("#1e2022"), roughness: 0.54, metallic: 0.86},
			stainlessSteel:  prsnMatDef{color: prsnHexColor("#9ca09c"), roughness: 0.38, metallic: 0.86},
			paintedSteel:    prsnMatDef{color: prsnHexColor("#3a443c"), roughness: 0.56, metallic: 0.48},
			drabMattress:    prsnMatDef{color: prsnHexColor("#9a907a"), roughness: 0.92, metallic: 0.0},
			foldedBlanket:   prsnMatDef{color: prsnHexColor("#5e523c"), roughness: 0.94, metallic: 0.0},
			rubberDark:      prsnMatDef{color: prsnHexColor("#201c18"), roughness: 0.84, metallic: 0.0},
			securityGlass:   prsnMatDef{color: prsnHexColor("#2a322e"), roughness: 0.14, metallic: 0.10, transmission: 0.40},
			lampGlow:        prsnMatDef{color: prsnHexColor("#ffe4a8"), roughness: 0.24, metallic: 0.0, emissive: prsnHexEmissive("#ffcf78", 2.9)},
			searchlightGlow: prsnMatDef{color: prsnHexColor("#ffecc0"), roughness: 0.18, metallic: 0.0, emissive: prsnHexEmissive("#ffdf9c", 3.8)},
			statusRed:       prsnMatDef{color: prsnHexColor("#e02418"), roughness: 0.24, metallic: 0.0, emissive: prsnHexEmissive("#e02014", 3.1)},
			statusGreen:     prsnMatDef{color: prsnHexColor("#2cc454"), roughness: 0.24, metallic: 0.0, emissive: prsnHexEmissive("#28be4e", 2.8)},
			keyLightHex:     "#f5deb8",
			fillLightHex:    "#8c9eb4",
			fogHex:          "#1a1714",
			zenithHex:       "#0d0b0a",
			horizonHex:      "#24201b",
		}, true
	case PrisonStyleSciFiDetention:
		return prsnPalette{
			concrete:        prsnMatDef{color: prsnHexColor("#343c48"), roughness: 0.72, metallic: 0.12},
			darkIron:        prsnMatDef{color: prsnHexColor("#1a222c"), roughness: 0.34, metallic: 0.90},
			stainlessSteel:  prsnMatDef{color: prsnHexColor("#cfd9e4"), roughness: 0.20, metallic: 0.96},
			paintedSteel:    prsnMatDef{color: prsnHexColor("#2b3b4e"), roughness: 0.32, metallic: 0.72},
			drabMattress:    prsnMatDef{color: prsnHexColor("#667486"), roughness: 0.82, metallic: 0.0},
			foldedBlanket:   prsnMatDef{color: prsnHexColor("#2c4a64"), roughness: 0.84, metallic: 0.0},
			rubberDark:      prsnMatDef{color: prsnHexColor("#141820"), roughness: 0.74, metallic: 0.0},
			securityGlass:   prsnMatDef{color: prsnHexColor("#18566e"), roughness: 0.06, metallic: 0.18, transmission: 0.56},
			lampGlow:        prsnMatDef{color: prsnHexColor("#98ecff"), roughness: 0.16, metallic: 0.0, emissive: prsnHexEmissive("#52dcff", 3.6)},
			searchlightGlow: prsnMatDef{color: prsnHexColor("#e2f8ff"), roughness: 0.14, metallic: 0.0, emissive: prsnHexEmissive("#9eeeff", 4.6)},
			statusRed:       prsnMatDef{color: prsnHexColor("#ff1e56"), roughness: 0.16, metallic: 0.0, emissive: prsnHexEmissive("#ff184e", 4.0)},
			statusGreen:     prsnMatDef{color: prsnHexColor("#14f4a8"), roughness: 0.16, metallic: 0.0, emissive: prsnHexEmissive("#10f0a0", 3.9)},
			keyLightHex:     "#bce4ff",
			fillLightHex:    "#ff8c52",
			fogHex:          "#0e1622",
			zenithHex:       "#060a12",
			horizonHex:      "#152234",
		}, true
	case PrisonStyleRustAbandoned:
		return prsnPalette{
			concrete:        prsnMatDef{color: prsnHexColor("#54564e"), roughness: 0.95, metallic: 0.0},
			darkIron:        prsnMatDef{color: prsnHexColor("#3e2a1e"), roughness: 0.78, metallic: 0.62},
			stainlessSteel:  prsnMatDef{color: prsnHexColor("#726458"), roughness: 0.66, metallic: 0.68},
			paintedSteel:    prsnMatDef{color: prsnHexColor("#4e4638"), roughness: 0.82, metallic: 0.34},
			drabMattress:    prsnMatDef{color: prsnHexColor("#746c5a"), roughness: 0.96, metallic: 0.0},
			foldedBlanket:   prsnMatDef{color: prsnHexColor("#443c30"), roughness: 0.96, metallic: 0.0},
			rubberDark:      prsnMatDef{color: prsnHexColor("#221f1c"), roughness: 0.90, metallic: 0.0},
			securityGlass:   prsnMatDef{color: prsnHexColor("#2e3630"), roughness: 0.36, metallic: 0.08, transmission: 0.24},
			lampGlow:        prsnMatDef{color: prsnHexColor("#d8c688"), roughness: 0.38, metallic: 0.0, emissive: prsnHexEmissive("#c8ae5c", 1.8)},
			searchlightGlow: prsnMatDef{color: prsnHexColor("#e4d8a4"), roughness: 0.32, metallic: 0.0, emissive: prsnHexEmissive("#d4be74", 2.2)},
			statusRed:       prsnMatDef{color: prsnHexColor("#b83020"), roughness: 0.34, metallic: 0.0, emissive: prsnHexEmissive("#cc2c18", 2.1)},
			statusGreen:     prsnMatDef{color: prsnHexColor("#388848"), roughness: 0.36, metallic: 0.0, emissive: prsnHexEmissive("#349646", 1.6)},
			keyLightHex:     "#c0c6ae",
			fillLightHex:    "#906848",
			fogHex:          "#141612",
			zenithHex:       "#090b08",
			horizonHex:      "#1d201a",
		}, true
	default:
		return prsnPalette{}, false
	}
}

func prsnIsPositiveFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func prsnResolveOpts(opts PrisonOptions) (prsnResolvedOpts, error) {
	assetType := strings.ToLower(strings.TrimSpace(opts.Type))
	if assetType == "" {
		assetType = DefaultPrisonType
	}
	validType := false
	for _, t := range PrisonTypes() {
		if assetType == t {
			validType = true
			break
		}
	}
	if !validType {
		return prsnResolvedOpts{}, fmt.Errorf("scene: unsupported prison type %q (want one of: %s)", opts.Type, strings.Join(PrisonTypes(), ", "))
	}

	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = DefaultPrisonStyle
	}
	palette, ok := prsnResolvePalette(style)
	if !ok {
		return prsnResolvedOpts{}, fmt.Errorf("scene: unsupported prison style %q (want one of: %s)", opts.Style, strings.Join(PrisonStyles(), ", "))
	}

	defW, defD, defH := prsnDefaultDims(assetType)
	w := opts.Width
	if w == 0 {
		w = defW
	} else if !prsnIsPositiveFinite(w) {
		return prsnResolvedOpts{}, fmt.Errorf("scene: prison width must be positive, got %v", opts.Width)
	}
	d := opts.Depth
	if d == 0 {
		d = defD
	} else if !prsnIsPositiveFinite(d) {
		return prsnResolvedOpts{}, fmt.Errorf("scene: prison depth must be positive, got %v", opts.Depth)
	}
	h := opts.Height
	if h == 0 {
		h = defH
	} else if !prsnIsPositiveFinite(h) {
		return prsnResolvedOpts{}, fmt.Errorf("scene: prison height must be positive, got %v", opts.Height)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultPrisonSeed
	}

	return prsnResolvedOpts{
		assetType: assetType,
		style:     style,
		width:     w,
		depth:     d,
		height:    h,
		seed:      seed,
		palette:   palette,
	}, nil
}

// prsnRNG is a deterministic xorshift64* PRNG for prison prop variation.
type prsnRNG struct {
	state uint64
}

func prsnNewRNG(seed int64) *prsnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &prsnRNG{state: s}
}

func (r *prsnRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *prsnRNG) NextF() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *prsnRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextF()
}

// prsnMeshBuilder accumulates indexed triangle geometry with world-scale UVs and unit normals.
type prsnMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func prsnNormalize3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func prsnCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func prsnSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func prsnAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func prsnScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func prsnClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func prsnTriplanarUV(p, n [3]float64) math3d.Vec2 {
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

func (b *prsnMeshBuilder) AddVertex(p, n [3]float64, uv math3d.Vec2) uint32 {
	id := uint32(len(b.Pos))
	b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
	b.Uv = append(b.Uv, uv)
	return id
}

func (b *prsnMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nn := prsnNormalize3(n)
	i0 := b.AddVertex(p0, nn, prsnTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, prsnTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, prsnTriplanarUV(p2, nn))
	b.Idx = append(b.Idx, i0, i1, i2)
}

func (b *prsnMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nn := prsnNormalize3(n)
	i0 := b.AddVertex(p0, nn, prsnTriplanarUV(p0, nn))
	i1 := b.AddVertex(p1, nn, prsnTriplanarUV(p1, nn))
	i2 := b.AddVertex(p2, nn, prsnTriplanarUV(p2, nn))
	i3 := b.AddVertex(p3, nn, prsnTriplanarUV(p3, nn))
	b.Idx = append(b.Idx, i0, i1, i2, i0, i2, i3)
}

// addBox emits a closed axis-aligned box [x0,x1] x [y0,y1] x [z0,z1].
func (b *prsnMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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
func (b *prsnMeshBuilder) AddRotatedBoxY(cx, cz, sx, sz, y0, y1, yawRad float64) {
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
func (b *prsnMeshBuilder) AddTaperedBox(cx, cz, y0, y1, sx0, sz0, sx1, sz1 float64) {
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
		n := prsnCross3(prsnSub3(p1, p0), prsnSub3(p3, p0))
		b.AddQuad(p0, p1, p2, p3, n)
	}
	addSide(b0, b1, t1, t0)
	addSide(b1, b2, t2, t1)
	addSide(b2, b3, t3, t2)
	addSide(b3, b0, t0, t3)
}

// addCylinderY emits a closed vertical cylinder or frustum along Y.
func (b *prsnMeshBuilder) AddCylinderY(cx, cz, y0, y1, r0, r1 float64, segs int) {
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
		n := prsnNormalize3([3]float64{math.Cos(am) * dy, dr, math.Sin(am) * dy})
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
func (b *prsnMeshBuilder) AddFrustum(a, end [3]float64, rA, rB float64, segs int) {
	if segs < 5 || (rA <= 1e-7 && rB <= 1e-7) {
		return
	}
	axis := prsnSub3(end, a)
	length := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if length < 1e-7 {
		return
	}
	dir := prsnScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u := prsnNormalize3(prsnCross3(ref, dir))
	v := prsnNormalize3(prsnCross3(dir, u))
	dr := rA - rB
	for i := range segs {
		th0 := 2.0 * math.Pi * float64(i) / float64(segs)
		th1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(th0), math.Sin(th0)
		c1, s1 := math.Cos(th1), math.Sin(th1)
		rad0 := prsnAdd3(prsnScale3(u, c0), prsnScale3(v, s0))
		rad1 := prsnAdd3(prsnScale3(u, c1), prsnScale3(v, s1))
		p00 := prsnAdd3(a, prsnScale3(rad0, rA))
		p10 := prsnAdd3(a, prsnScale3(rad1, rA))
		p11 := prsnAdd3(end, prsnScale3(rad1, rB))
		p01 := prsnAdd3(end, prsnScale3(rad0, rB))
		radM := prsnNormalize3(prsnAdd3(rad0, rad1))
		n := prsnNormalize3(prsnAdd3(prsnScale3(radM, length), prsnScale3(dir, dr)))
		b.AddQuad(p00, p10, p11, p01, n)
		if rA > 1e-6 {
			b.AddTri(a, p10, p00, prsnScale3(dir, -1))
		}
		if rB > 1e-6 {
			b.AddTri(end, p01, p11, dir)
		}
	}
}

// addStrut emits a closed cylinder between points a and end of radius r.
func (b *prsnMeshBuilder) AddStrut(a, end [3]float64, r float64, segs int) {
	b.AddFrustum(a, end, r, r, segs)
}

// addEllipsoid emits a closed ellipsoid centered at (cx, cy, cz).
func (b *prsnMeshBuilder) AddEllipsoid(cx, cy, cz, rx, ry, rz float64, rings, segs int) {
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
				n := prsnCross3(prsnSub3(p11, p00), prsnSub3(p10, p00))
				b.AddTri(p00, p11, p10, n)
			} else if r == rings-1 {
				n := prsnCross3(prsnSub3(p01, p00), prsnSub3(p10, p00))
				b.AddTri(p00, p01, p10, n)
			} else {
				n := prsnCross3(prsnSub3(p01, p00), prsnSub3(p10, p00))
				b.AddQuad(p00, p01, p11, p10, n)
			}
		}
	}
}

// addTorusY emits a closed torus lying in the XZ plane centered at (cx, cy, cz).
func (b *prsnMeshBuilder) AddTorusY(cx, cy, cz, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 6 || minSegs < 5 || majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	for i := range majSegs {
		a0 := 2.0 * math.Pi * float64(i) / float64(majSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(majSegs)
		p0 := [3]float64{cx + majorR*math.Cos(a0), cy, cz + majorR*math.Sin(a0)}
		p1 := [3]float64{cx + majorR*math.Cos(a1), cy, cz + majorR*math.Sin(a1)}
		b.AddStrut(p0, p1, minorR, minSegs)
	}
}

type prsnBuilders struct {
	concrete        prsnMeshBuilder
	darkIron        prsnMeshBuilder
	stainlessSteel  prsnMeshBuilder
	paintedSteel    prsnMeshBuilder
	drabMattress    prsnMeshBuilder
	foldedBlanket   prsnMeshBuilder
	rubberDark      prsnMeshBuilder
	securityGlass   prsnMeshBuilder
	lampGlow        prsnMeshBuilder
	searchlightGlow prsnMeshBuilder
	statusRed       prsnMeshBuilder
	statusGreen     prsnMeshBuilder
}

func prsnMergeMesh(dst, src *prsnMeshBuilder, ox, oy, oz, yaw float64) {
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
		nn := prsnNormalize3([3]float64{nx, ny, nz})
		dst.Pos = append(dst.Pos, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
		dst.Nrm = append(dst.Nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
		dst.Uv = append(dst.Uv, src.Uv[i])
	}
	for _, idx := range src.Idx {
		dst.Idx = append(dst.Idx, base+idx)
	}
}

func prsnMergeBuilders(dst, src *prsnBuilders, ox, oy, oz, yaw float64) {
	prsnMergeMesh(&dst.concrete, &src.concrete, ox, oy, oz, yaw)
	prsnMergeMesh(&dst.darkIron, &src.darkIron, ox, oy, oz, yaw)
	prsnMergeMesh(&dst.stainlessSteel, &src.stainlessSteel, ox, oy, oz, yaw)
	prsnMergeMesh(&dst.paintedSteel, &src.paintedSteel, ox, oy, oz, yaw)
	prsnMergeMesh(&dst.drabMattress, &src.drabMattress, ox, oy, oz, yaw)
	prsnMergeMesh(&dst.foldedBlanket, &src.foldedBlanket, ox, oy, oz, yaw)
	prsnMergeMesh(&dst.rubberDark, &src.rubberDark, ox, oy, oz, yaw)
	prsnMergeMesh(&dst.securityGlass, &src.securityGlass, ox, oy, oz, yaw)
	prsnMergeMesh(&dst.lampGlow, &src.lampGlow, ox, oy, oz, yaw)
	prsnMergeMesh(&dst.searchlightGlow, &src.searchlightGlow, ox, oy, oz, yaw)
	prsnMergeMesh(&dst.statusRed, &src.statusRed, ox, oy, oz, yaw)
	prsnMergeMesh(&dst.statusGreen, &src.statusGreen, ox, oy, oz, yaw)
}

// BuildPrison generates a deterministic, ground-aligned (Y=0) procedural prison,
// cellblock, or detention facility prop with rich PBR materials, clean UVs,
// outward unit normals, and glTF tangents.
func BuildPrison(opts PrisonOptions) (*scenemodel.Built, PrisonReport, error) {
	norm, err := prsnResolveOpts(opts)
	if err != nil {
		return nil, PrisonReport{}, err
	}

	rng := prsnNewRNG(norm.seed)
	var pb prsnBuilders

	switch norm.assetType {
	case PrisonTypeCellBars:
		prsnBuildCellBars(&pb, norm.width, norm.depth, norm.height, rng)
	case PrisonTypeBunkCot:
		prsnBuildBunkCot(&pb, norm.width, norm.depth, norm.height, rng)
	case PrisonTypeGuardTower:
		prsnBuildGuardTower(&pb, norm.width, norm.depth, norm.height, rng)
	case PrisonTypeInterrogationTable:
		prsnBuildInterrogationTable(&pb, norm.width, norm.depth, norm.height, rng)
	case PrisonTypeSecurityGate:
		prsnBuildSecurityGate(&pb, norm.width, norm.depth, norm.height, rng)
	case PrisonTypeCafeteriaBench:
		prsnBuildCafeteriaBench(&pb, norm.width, norm.depth, norm.height, rng)
	case PrisonTypeSearchlightPost:
		prsnBuildSearchlightPost(&pb, norm.width, norm.depth, norm.height, rng)
	case PrisonTypeCellblockWing:
		prsnBuildCellblockWing(&pb, norm.width, norm.depth, norm.height, rng)
	}

	type prsnSlot struct {
		name    string
		builder *prsnMeshBuilder
		mat     prsnMatDef
	}
	pal := norm.palette
	slots := []prsnSlot{
		{name: "poured_concrete", builder: &pb.concrete, mat: pal.concrete},
		{name: "dark_iron", builder: &pb.darkIron, mat: pal.darkIron},
		{name: "stainless_steel", builder: &pb.stainlessSteel, mat: pal.stainlessSteel},
		{name: "painted_steel", builder: &pb.paintedSteel, mat: pal.paintedSteel},
		{name: "drab_mattress", builder: &pb.drabMattress, mat: pal.drabMattress},
		{name: "folded_blanket", builder: &pb.foldedBlanket, mat: pal.foldedBlanket},
		{name: "rubber_dark", builder: &pb.rubberDark, mat: pal.rubberDark},
		{name: "security_glass", builder: &pb.securityGlass, mat: pal.securityGlass},
		{name: "lamp_glow", builder: &pb.lampGlow, mat: pal.lampGlow},
		{name: "searchlight_glow", builder: &pb.searchlightGlow, mat: pal.searchlightGlow},
		{name: "status_red", builder: &pb.statusRed, mat: pal.statusRed},
		{name: "status_green", builder: &pb.statusGreen, mat: pal.statusGreen},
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
			Indices:   sl.builder.Idx,
		})
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, PrisonReport{}, fmt.Errorf("scene: prison %s %s tangents: %w", norm.assetType, sl.name, err)
		}
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if len(mesh.Tangents) != len(mesh.Positions) {
			hasTangents = false
		}
		if sl.mat.emissive.X > 0 || sl.mat.emissive.Y > 0 || sl.mat.emissive.Z > 0 {
			hasEmissive = true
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
		return nil, PrisonReport{}, fmt.Errorf("scene: prison %q produced no geometry", norm.assetType)
	}

	nodeName := "prison_" + strings.ReplaceAll(norm.assetType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, PrisonReport{}, err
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

	report := PrisonReport{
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

func prsnRoundF32(v float64) float32 {
	return float32(math.Round(v*1000.0) / 1000.0)
}

func prsnLookAtEuler(cx, cy, cz, tx, ty, tz float64) (pitch, yaw float64) {
	dx, dy, dz := tx-cx, ty-cy, tz-cz
	dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if dist < 1e-9 {
		return 0, 0
	}
	ux, uy, uz := dx/dist, dy/dist, dz/dist
	pitch = math.Asin(prsnClamp(uy, -1, 1))
	yaw = math.Atan2(-ux, -uz)
	return pitch, yaw
}

// BuildPrisonSceneDoc constructs a companion NSGo Game v4 SceneDoc with moody
// detention lighting, atmospheric fog, and 3/4 hero camera framing.
func BuildPrisonSceneDoc(report PrisonReport, modelPath string) (*sceneformat.SceneDoc, error) {
	if strings.TrimSpace(modelPath) == "" {
		return nil, fmt.Errorf("scene: prison scene model path cannot be empty")
	}
	pal, ok := prsnResolvePalette(report.Style)
	if !ok {
		pal, _ = prsnResolvePalette(DefaultPrisonStyle)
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
	camY := cy + radius*0.42
	camZ := cz + camDist*0.76
	camPitch, camYaw := prsnLookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(42)
	near := float32(0.05)
	far := float32(max(120.0, camDist*8.0))
	ambInt := float32(0.36)
	iblInt := float32(0.55)
	expVal := float32(1.06)
	fogDensity := float32(0.014)
	fogMaxOp := float32(0.75)
	keyInt := float32(1.90)
	fillInt := float32(1.30)

	modelID := "prison_" + strings.ReplaceAll(report.Type, "-", "_")

	objects := []sceneformat.ObjectDoc{
		{
			ID:   "hero_cam",
			Name: "Hero Camera",
			X:    prsnRoundF32(camX),
			Y:    prsnRoundF32(camY),
			PosZ: prsnRoundF32(camZ),
			RotX: prsnRoundF32(camPitch),
			RotY: prsnRoundF32(camYaw),
			Camera: &sceneformat.Camera3DDoc{
				FOV:     &fov,
				Near:    &near,
				Far:     &far,
				Current: true,
			},
		},
		{
			ID:   "cellblock_key",
			Name: "Cellblock Overhead Key",
			X:    prsnRoundF32(cx + radius*0.55),
			Y:    prsnRoundF32(cy + radius*1.85 + 1.5),
			PosZ: prsnRoundF32(cz + radius*0.85),
			RotX: -0.94,
			RotY: 0.42,
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightDirectional,
				Color:     pal.keyLightHex,
				Intensity: &keyInt,
				Shadows:   true,
			},
		},
		{
			ID:   "corridor_fill",
			Name: "Corridor Security Fill",
			X:    prsnRoundF32(cx - radius*0.80),
			Y:    prsnRoundF32(max(2.1, dy*0.88)),
			PosZ: prsnRoundF32(cz + radius*0.70),
			Light: &sceneformat.LightDoc{
				Kind:      sceneformat.LightPoint,
				Color:     pal.fillLightHex,
				Intensity: &fillInt,
				Range:     prsnRoundF32(max(8.0, radius*4.2)),
			},
		},
		{
			ID:    modelID,
			Name:  "Prison " + report.Type,
			Model: modelPath,
		},
	}

	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Prison Facility - " + report.Type,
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

// BuildPrisonSceneYAML builds, validates, and encodes the companion NSGo Game v4
// `.scene.yaml` for a generated prison asset.
func BuildPrisonSceneYAML(report PrisonReport, modelPath string) ([]byte, error) {
	doc, err := BuildPrisonSceneDoc(report, modelPath)
	if err != nil {
		return nil, err
	}
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate prison scene: %w", err)
	}
	raw, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode prison scene: %w", err)
	}
	return raw, nil
}

// ============================================================================
// Preset 1: cell-bars (steel-barred detention front wall with sliding gate)
// ============================================================================

func prsnBuildCellBars(pb *prsnBuilders, w, d, h float64, rng *prsnRNG) {
	hw, hd := w*0.5, d*0.5
	pierW := prsnClamp(w*0.09, 0.18, 0.34)
	lintelH := prsnClamp(h*0.11, 0.22, 0.38)
	curbH := 0.08

	// 1. Concrete floor curb, left/right structural jamb piers, and overhead lintel beam.
	pb.concrete.AddBox(-hw, hw, 0, curbH, -hd, hd)
	pb.concrete.AddBox(-hw, -hw+pierW, curbH, h, -hd, hd)
	pb.concrete.AddBox(hw-pierW, hw, curbH, h, -hd, hd)
	pb.concrete.AddBox(-hw+pierW, hw-pierW, h-lintelH, h, -hd, hd)

	// Stainless wall-anchor plates bolted to the inner jamb faces.
	innerL := -hw + pierW
	innerR := hw - pierW
	innerTop := h - lintelH
	innerW := innerR - innerL
	for _, py := range []float64{curbH + 0.35, (curbH + innerTop) * 0.5, innerTop - 0.35} {
		pb.stainlessSteel.AddBox(innerL-0.01, innerL+0.02, py-0.08, py+0.08, -0.09, 0.09)
		pb.stainlessSteel.AddBox(innerR-0.02, innerR+0.01, py-0.08, py+0.08, -0.09, 0.09)
	}

	// 2. Heavy dark-iron perimeter channel frame & central lock-box mullion.
	frameT := 0.065
	frameZ := prsnClamp(d*0.24, 0.08, 0.14)
	pb.darkIron.AddBox(innerL, innerL+frameT, curbH, innerTop, -frameZ*0.5, frameZ*0.5)
	pb.darkIron.AddBox(innerR-frameT, innerR, curbH, innerTop, -frameZ*0.5, frameZ*0.5)
	pb.darkIron.AddBox(innerL, innerR, innerTop-frameT, innerTop, -frameZ*0.5, frameZ*0.5)
	pb.darkIron.AddBox(innerL, innerR, curbH, curbH+0.04, -frameZ*0.5, frameZ*0.5)

	// Overhead sliding-gate track shroud box mounted below the lintel.
	trackH := 0.14
	trackY0 := innerTop - frameT - trackH
	pb.paintedSteel.AddBox(innerL+frameT, innerR-frameT, trackY0, innerTop-frameT, -frameZ*0.72, frameZ*0.85)
	pb.darkIron.AddBox(innerL+frameT, innerR-frameT, trackY0-0.02, trackY0, -0.025, 0.075)

	// Split opening into left fixed barred bay (~56%) and right sliding cell gate (~44%).
	mullionW := 0.12
	mullionX := innerL + innerW*0.54
	pb.darkIron.AddBox(mullionX-mullionW*0.5, mullionX+mullionW*0.5, curbH+0.04, trackY0, -frameZ*0.60, frameZ*0.60)

	// 3. Left fixed barred bay: vertical cylindrical steel bars + 3 horizontal flat crossbars.
	fixedX0 := innerL + frameT
	fixedX1 := mullionX - mullionW*0.5
	fixedSpan := fixedX1 - fixedX0
	barR := 0.018
	fixedBars := max(6, int(math.Round(fixedSpan/0.14)))
	barY0 := curbH + 0.04
	barY1 := trackY0

	// Horizontal flat steel crossbars across the fixed bay.
	crossYs := []float64{
		barY0 + (barY1-barY0)*0.22,
		barY0 + (barY1-barY0)*0.52,
		barY0 + (barY1-barY0)*0.82,
	}
	for _, cy := range crossYs {
		pb.darkIron.AddBox(fixedX0, fixedX1, cy-0.032, cy+0.032, -0.028, 0.028)
	}
	for i := 1; i < fixedBars; i++ {
		bx := fixedX0 + float64(i)*fixedSpan/float64(fixedBars)
		pb.darkIron.AddCylinderY(bx, 0, barY0, barY1, barR, barR, 8)
	}

	// 4. Food pass slot (bean-hole) integrated into the fixed bay with stainless drop-tray shelf.
	slotCX := 0.5 * (fixedX0 + fixedX1)
	slotW := min(0.42, fixedSpan*0.42)
	slotY0 := prsnClamp(h*0.36, 0.88, 1.12)
	slotY1 := slotY0 + 0.22
	pb.paintedSteel.AddBox(slotCX-slotW*0.5-0.03, slotCX+slotW*0.5+0.03, slotY0-0.03, slotY1+0.03, -0.055, 0.055)
	// Hinged stainless-steel food pass tray jutting slightly to corridor (+Z) side.
	pb.stainlessSteel.AddBox(slotCX-slotW*0.5, slotCX+slotW*0.5, slotY0, slotY0+0.022, -0.05, 0.19)
	// Drop-door latch bar & hinge knuckles.
	pb.stainlessSteel.AddCylinderY(slotCX-slotW*0.42, 0.058, slotY0-0.02, slotY0+0.03, 0.014, 0.014, 6)
	pb.stainlessSteel.AddCylinderY(slotCX+slotW*0.42, 0.058, slotY0-0.02, slotY0+0.03, 0.014, 0.014, 6)
	pb.darkIron.AddBox(slotCX-0.06, slotCX+0.06, slotY1+0.01, slotY1+0.05, 0.05, 0.08)

	// 5. Right sliding cell gate (slightly offset in +Z on the slide rail, small seed-varied slide crack).
	gateX0 := mullionX + mullionW*0.5
	gateX1 := innerR - frameT
	gateSpan := gateX1 - gateX0
	gateZ := 0.048
	slideCrack := rng.RangeF(0.0, 0.03)
	gx0 := gateX0 - slideCrack
	gx1 := gateX1 - slideCrack
	kickH := barY0 + (barY1-barY0)*0.24

	// Gate perimeter stiles & rails.
	pb.darkIron.AddBox(gx0, gx0+0.048, barY0, barY1, gateZ-0.026, gateZ+0.026)
	pb.darkIron.AddBox(gx1-0.048, gx1, barY0, barY1, gateZ-0.026, gateZ+0.026)
	pb.darkIron.AddBox(gx0, gx1, barY0, barY0+0.048, gateZ-0.026, gateZ+0.026)
	pb.darkIron.AddBox(gx0, gx1, barY1-0.048, barY1, gateZ-0.026, gateZ+0.026)
	// Lower solid painted-steel kickplate on the sliding gate.
	pb.paintedSteel.AddBox(gx0+0.045, gx1-0.045, barY0+0.045, kickH, gateZ-0.016, gateZ+0.016)
	// Gate middle & upper crossbars + vertical steel bars.
	for _, cy := range []float64{kickH, barY0 + (barY1-barY0)*0.56, barY0 + (barY1-barY0)*0.84} {
		pb.darkIron.AddBox(gx0+0.04, gx1-0.04, cy-0.026, cy+0.026, gateZ-0.024, gateZ+0.024)
	}
	gateBars := max(5, int(math.Round(gateSpan/0.135)))
	for i := 1; i < gateBars; i++ {
		bx := gx0 + float64(i)*gateSpan/float64(gateBars)
		pb.darkIron.AddCylinderY(bx, gateZ, kickH, barY1-0.04, barR*0.92, barR*0.92, 8)
	}
	// Stainless vertical pull handle on the gate latch stile.
	handleX := gx0 + 0.08
	handleY0 := prsnClamp(h*0.38, 0.92, 1.15)
	pb.stainlessSteel.AddCylinderY(handleX, gateZ+0.065, handleY0, handleY0+0.26, 0.012, 0.012, 8)
	pb.stainlessSteel.AddBox(handleX-0.012, handleX+0.012, handleY0, handleY0+0.024, gateZ+0.02, gateZ+0.07)
	pb.stainlessSteel.AddBox(handleX-0.012, handleX+0.012, handleY0+0.236, handleY0+0.26, gateZ+0.02, gateZ+0.07)

	// 6. Heavy central lock housing bolted to the mullion with deadbolt & status LEDs.
	lockY0 := prsnClamp(h*0.36, 0.90, 1.12)
	lockY1 := lockY0 + 0.34
	pb.paintedSteel.AddBox(mullionX-0.11, mullionX+0.11, lockY0, lockY1, -0.07, 0.11)
	pb.stainlessSteel.AddBox(mullionX-0.065, mullionX+0.065, lockY0+0.06, lockY1-0.06, 0.105, 0.122)
	// Keyhole cylinder & deadbolt slide indicator.
	pb.darkIron.AddFrustum([3]float64{mullionX, lockY0 + 0.14, 0.115}, [3]float64{mullionX, lockY0 + 0.14, 0.136}, 0.022, 0.022, 10)
	// Red locked & green unlocked status indicator LEDs on the lock housing and overhead track box.
	pb.statusRed.AddEllipsoid(mullionX-0.032, lockY1-0.04, 0.124, 0.014, 0.014, 0.010, 4, 8)
	pb.statusGreen.AddEllipsoid(mullionX+0.032, lockY1-0.04, 0.124, 0.014, 0.014, 0.010, 4, 8)
	pb.statusRed.AddBox(mullionX-0.08, mullionX+0.08, trackY0+0.04, trackY0+0.10, frameZ*0.84, frameZ*0.88)
}

// ============================================================================
// Preset 2: bunk-cot (bolted two-tier steel prison bunk bed)
// ============================================================================

func prsnBuildBunkCot(pb *prsnBuilders, w, d, h float64, rng *prsnRNG) {
	hw, hd := w*0.5, d*0.5
	postS := 0.052
	plateS := 0.12
	plateH := 0.018

	// 1. Four corner steel posts with bolted floor anchor footplates resting flush on Y = 0.
	postXs := []float64{-hw + postS*0.5, hw - postS*0.5}
	postZs := []float64{-hd + postS*0.5, hd - postS*0.5}
	for _, px := range postXs {
		for _, pz := range postZs {
			pb.darkIron.AddBox(px-plateS*0.5, px+plateS*0.5, 0, plateH, pz-plateS*0.5, pz+plateS*0.5)
			pb.stainlessSteel.AddCylinderY(px-plateS*0.32, pz+plateS*0.32, plateH, plateH+0.012, 0.009, 0.009, 6)
			pb.stainlessSteel.AddCylinderY(px+plateS*0.32, pz-plateS*0.32, plateH, plateH+0.012, 0.009, 0.009, 6)
			pb.darkIron.AddBox(px-postS*0.5, px+postS*0.5, plateH, h, pz-postS*0.5, pz+postS*0.5)
		}
	}

	// 2. Wall-mount steel anchor brackets bolted along rear (-Z) posts.
	for _, px := range postXs {
		for _, by := range []float64{h * 0.28, h * 0.76} {
			pb.darkIron.AddBox(px-0.045, px+0.045, by-0.06, by+0.06, -hd-0.04, -hd+0.02)
			pb.stainlessSteel.AddFrustum([3]float64{px, by, -hd - 0.048}, [3]float64{px, by, -hd - 0.032}, 0.012, 0.012, 6)
		}
	}

	// End-frame horizontal stabilizer rails on left (-X) and right (+X) sides.
	lowerY := prsnClamp(h*0.24, 0.36, 0.52)
	upperY := prsnClamp(h*0.70, 1.18, 1.48)
	for _, px := range postXs {
		pb.darkIron.AddBox(px-0.022, px+0.022, lowerY+0.24, lowerY+0.28, -hd+postS, hd-postS)
		pb.darkIron.AddBox(px-0.022, px+0.022, upperY+0.24, upperY+0.28, -hd+postS, hd-postS)
	}

	// 3. Lower and upper steel bed pans, angle-iron frames, thin mattresses, pillows, and folded blankets.
	bunkYs := []float64{lowerY, upperY}
	for tier, by := range bunkYs {
		railH := 0.065
		// Perimeter angle-iron frame rails.
		pb.darkIron.AddBox(-hw+postS, hw-postS, by-railH, by, hd-postS-0.03, hd-0.01)
		pb.darkIron.AddBox(-hw+postS, hw-postS, by-railH, by, -hd+0.01, -hd+postS+0.03)
		pb.darkIron.AddBox(-hw+0.01, -hw+postS+0.03, by-railH, by, -hd+postS, hd-postS)
		pb.darkIron.AddBox(hw-postS-0.03, hw-0.01, by-railH, by, -hd+postS, hd-postS)
		// Solid perforated painted-steel bunk deck pan.
		pb.paintedSteel.AddBox(-hw+postS, hw-postS, by-0.025, by, -hd+postS, hd-postS)

		// Upper bunk safety guard rail on the front (+Z) side.
		if tier == 1 {
			guardX0 := -hw + postS
			guardX1 := hw - 0.52
			pb.darkIron.AddBox(guardX0, guardX1, by+0.22, by+0.255, hd-0.045, hd-0.015)
			for _, gx := range []float64{guardX0 + 0.20, 0.5 * (guardX0 + guardX1), guardX1 - 0.04} {
				pb.darkIron.AddBox(gx-0.016, gx+0.016, by, by+0.24, hd-0.042, hd-0.018)
			}
		}

		// Thin institutional mattress resting on the steel pan.
		matH := 0.115
		matX0 := -hw + postS + 0.03
		matX1 := hw - postS - 0.03
		matZ0 := -hd + postS + 0.03
		matZ1 := hd - postS - 0.03
		pb.drabMattress.AddBox(matX0, matX1, by, by+matH*0.76, matZ0, matZ1)
		pb.drabMattress.AddTaperedBox(0, 0, by+matH*0.76, by+matH, matX1-matX0, matZ1-matZ0, (matX1-matX0)*0.96, (matZ1-matZ0)*0.94)

		// Thin rectangular institutional pillow at the head (-X) end.
		pilYaw := rng.RangeF(-0.07, 0.07)
		pilCX := matX0 + 0.24
		pilCZ := rng.RangeF(-0.04, 0.04)
		pb.drabMattress.AddRotatedBoxY(pilCX, pilCZ, 0.34, (matZ1-matZ0)*0.72, by+matH, by+matH+0.075, pilYaw)

		// Neatly folded institutional wool blanket at the foot (+X) end.
		blkYaw := rng.RangeF(-0.05, 0.05)
		blkCX := matX1 - 0.28
		pb.foldedBlanket.AddRotatedBoxY(blkCX, 0, 0.44, (matZ1-matZ0)*0.84, by+matH, by+matH+0.085, blkYaw)
		// Second fold layer on top for crisp silhouette.
		pb.foldedBlanket.AddRotatedBoxY(blkCX+0.01, 0, 0.40, (matZ1-matZ0)*0.80, by+matH+0.085, by+matH+0.125, blkYaw*0.6)
	}

	// 4. Built-in vertical steel climb ladder welded to the front-right side.
	ladX0 := hw - 0.48
	ladX1 := hw - 0.12
	ladZ := hd + 0.025
	pb.darkIron.AddBox(ladX0-0.018, ladX0+0.018, plateH, upperY+0.18, ladZ-0.018, ladZ+0.018)
	pb.darkIron.AddBox(ladX1-0.018, ladX1+0.018, plateH, upperY+0.18, ladZ-0.018, ladZ+0.018)
	// Ladder standoff brackets welded to bunk frame.
	for _, ly := range []float64{lowerY - 0.02, upperY - 0.02} {
		pb.darkIron.AddBox(ladX0-0.016, ladX0+0.016, ly-0.016, ly+0.016, hd-0.02, ladZ)
		pb.darkIron.AddBox(ladX1-0.016, ladX1+0.016, ly-0.016, ly+0.016, hd-0.02, ladZ)
	}
	rungs := 5
	for i := range rungs {
		ry := 0.24 + float64(i)*(upperY-0.18)/float64(rungs-1)
		pb.stainlessSteel.AddStrut([3]float64{ladX0, ry, ladZ}, [3]float64{ladX1, ry, ladZ}, 0.013, 8)
	}
}

// ============================================================================
// Preset 3: guard-tower (elevated concrete-and-steel perimeter watchtower)
// ============================================================================

func prsnBuildGuardTower(pb *prsnBuilders, w, d, h float64, rng *prsnRNG) {
	hw, hd := w*0.5, d*0.5
	padH := 0.24
	deckY := h * 0.56
	deckT := 0.24
	boothH := h * 0.28
	roofY0 := deckY + boothH
	roofTopY := roofY0 + h*0.075

	// 1. Poured concrete foundation slab resting flush on Y = 0.
	pb.concrete.AddBox(-hw*0.92, hw*0.92, 0, padH, -hd*0.92, hd*0.92)

	// 2. Four battered concrete corner piers & central vertical concrete access shaft.
	pierSpanX := hw * 0.68
	pierSpanZ := hd * 0.68
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			pb.concrete.AddTaperedBox(sx*pierSpanX, sz*pierSpanZ, padH, deckY-deckT, 0.52, 0.52, 0.38, 0.38)
		}
	}
	// Central concrete stairwell/ladder core shaft with steel access door at ground level.
	coreW := min(w, d) * 0.28
	pb.concrete.AddBox(-coreW*0.5, coreW*0.5, padH, deckY-deckT, -coreW*0.5, coreW*0.5)
	pb.paintedSteel.AddBox(-coreW*0.32, coreW*0.32, padH, padH+1.95, coreW*0.48, coreW*0.54)
	pb.stainlessSteel.AddBox(coreW*0.18, coreW*0.24, padH+0.92, padH+1.06, coreW*0.54, coreW*0.58)

	// Diagonal dark-iron structural X-bracing between corner piers on all 4 sides.
	brY0 := padH + 0.30
	brYm := 0.5 * (brY0 + deckY - deckT - 0.20)
	brY1 := deckY - deckT - 0.20
	for _, level := range [][2]float64{{brY0, brYm}, {brYm, brY1}} {
		yA, yB := level[0], level[1]
		// Horizontal tie beams.
		pb.darkIron.AddStrut([3]float64{-pierSpanX, yB, pierSpanZ}, [3]float64{pierSpanX, yB, pierSpanZ}, 0.045, 6)
		pb.darkIron.AddStrut([3]float64{-pierSpanX, yB, -pierSpanZ}, [3]float64{pierSpanX, yB, -pierSpanZ}, 0.045, 6)
		pb.darkIron.AddStrut([3]float64{-pierSpanX, yB, -pierSpanZ}, [3]float64{-pierSpanX, yB, pierSpanZ}, 0.045, 6)
		pb.darkIron.AddStrut([3]float64{pierSpanX, yB, -pierSpanZ}, [3]float64{pierSpanX, yB, pierSpanZ}, 0.045, 6)
		// Cross-braces on front/back and left/right.
		for _, sz := range []float64{-1, 1} {
			pb.darkIron.AddStrut([3]float64{-pierSpanX, yA, sz * pierSpanZ}, [3]float64{pierSpanX, yB, sz * pierSpanZ}, 0.036, 6)
			pb.darkIron.AddStrut([3]float64{pierSpanX, yA, sz * pierSpanZ}, [3]float64{-pierSpanX, yB, sz * pierSpanZ}, 0.036, 6)
		}
		for _, sx := range []float64{-1, 1} {
			pb.darkIron.AddStrut([3]float64{sx * pierSpanX, yA, -pierSpanZ}, [3]float64{sx * pierSpanX, yB, pierSpanZ}, 0.036, 6)
			pb.darkIron.AddStrut([3]float64{sx * pierSpanX, yA, pierSpanZ}, [3]float64{sx * pierSpanX, yB, -pierSpanZ}, 0.036, 6)
		}
	}

	// 3. Cantilevered concrete-and-steel perimeter catwalk deck & fenced safety railing.
	pb.concrete.AddTaperedBox(0, 0, deckY-deckT-0.26, deckY-deckT, w*0.80, d*0.80, w, d)
	pb.concrete.AddBox(-hw, hw, deckY-deckT, deckY, -hd, hd)
	pb.darkIron.AddBox(-hw-0.02, hw+0.02, deckY-0.08, deckY+0.02, -hd-0.02, hd+0.02)

	railH := 1.05
	railYTop := deckY + railH
	railYMid := deckY + railH*0.52
	// Perimeter top/mid rails & toe kickboard on all 4 edges.
	pb.darkIron.AddBox(-hw, hw, railYTop-0.035, railYTop, hd-0.04, hd)
	pb.darkIron.AddBox(-hw, hw, railYTop-0.035, railYTop, -hd, -hd+0.04)
	pb.darkIron.AddBox(-hw, -hw+0.04, railYTop-0.035, railYTop, -hd, hd)
	pb.darkIron.AddBox(hw-0.04, hw, railYTop-0.035, railYTop, -hd, hd)

	pb.darkIron.AddBox(-hw, hw, railYMid-0.022, railYMid+0.022, hd-0.035, hd-0.005)
	pb.darkIron.AddBox(-hw, hw, railYMid-0.022, railYMid+0.022, -hd+0.005, -hd+0.035)
	pb.darkIron.AddBox(-hw+0.005, -hw+0.035, railYMid-0.022, railYMid+0.022, -hd, hd)
	pb.darkIron.AddBox(hw-0.035, hw-0.005, railYMid-0.022, railYMid+0.022, -hd, hd)

	// Vertical safety balusters around the catwalk perimeter.
	balCount := 7
	for i := range balCount {
		t := -1.0 + 2.0*float64(i)/float64(balCount-1)
		bx := t * (hw - 0.03)
		bz := t * (hd - 0.03)
		pb.darkIron.AddBox(bx-0.018, bx+0.018, deckY, railYTop, hd-0.038, hd-0.002)
		pb.darkIron.AddBox(bx-0.018, bx+0.018, deckY, railYTop, -hd+0.002, -hd+0.038)
		if i > 0 && i < balCount-1 {
			pb.darkIron.AddBox(-hw+0.002, -hw+0.038, deckY, railYTop, bz-0.018, bz+0.018)
			pb.darkIron.AddBox(hw-0.038, hw-0.002, deckY, railYTop, bz-0.018, bz+0.018)
		}
	}

	// 4. Guard booth cab: concrete lower parapet, wrap-around security glass windows, dark-iron corner mullions.
	cabHW := hw * 0.62
	cabHD := hd * 0.62
	parapetY := deckY + boothH*0.42
	pb.concrete.AddBox(-cabHW, cabHW, deckY, parapetY, -cabHD, cabHD)
	// Wrap-around tinted security glass glazing recessed slightly inside mullions.
	pb.securityGlass.AddBox(-cabHW+0.04, cabHW-0.04, parapetY, roofY0-0.06, -cabHD+0.04, cabHD-0.04)
	// Four dark-iron corner mullions + mid-span mullions + upper fascia band.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			pb.darkIron.AddBox(sx*cabHW-0.06, sx*cabHW+0.06, parapetY, roofY0, sz*cabHD-0.06, sz*cabHD+0.06)
		}
		pb.darkIron.AddBox(sx*cabHW-0.04, sx*cabHW+0.04, parapetY, roofY0, -0.04, 0.04)
	}
	for _, sz := range []float64{-1, 1} {
		pb.darkIron.AddBox(-0.04, 0.04, parapetY, roofY0, sz*cabHD-0.04, sz*cabHD+0.04)
	}
	pb.paintedSteel.AddBox(-cabHW-0.03, cabHW+0.03, roofY0-0.12, roofY0, -cabHD-0.03, cabHD+0.03)

	// 5. Overhanging tapered metal roof canopy + rooftop warning beacon & communications antenna.
	pb.paintedSteel.AddBox(-hw*0.86, hw*0.86, roofY0, roofY0+0.10, -hd*0.86, hd*0.86)
	pb.paintedSteel.AddTaperedBox(0, 0, roofY0+0.10, roofTopY, w*0.84, d*0.84, w*0.26, d*0.26)

	// Rooftop rotating warning beacon pedestal & glowing red dome.
	beaconY := roofTopY
	pb.darkIron.AddCylinderY(0, 0, beaconY, beaconY+0.18, 0.16, 0.13, 12)
	pb.statusRed.AddCylinderY(0, 0, beaconY+0.18, beaconY+0.36, 0.11, 0.10, 12)
	pb.darkIron.AddCylinderY(0, 0, beaconY+0.36, beaconY+0.40, 0.11, 0.04, 12)
	// Side stainless radio mast rising to full height h.
	pb.stainlessSteel.AddCylinderY(cabHW*0.35, -cabHD*0.35, roofTopY-0.04, h, 0.018, 0.008, 8)

	// 6. Catwalk-mounted perimeter swivel spotlight on front (+Z) railing.
	spotX := rng.RangeF(-0.35, 0.35)
	pb.darkIron.AddCylinderY(spotX, hd-0.02, railYTop, railYTop+0.20, 0.03, 0.03, 8)
	pb.paintedSteel.AddFrustum([3]float64{spotX, railYTop + 0.24, hd - 0.08}, [3]float64{spotX, railYTop + 0.18, hd + 0.22}, 0.10, 0.15, 12)
	pb.searchlightGlow.AddFrustum([3]float64{spotX, railYTop + 0.185, hd + 0.20}, [3]float64{spotX, railYTop + 0.175, hd + 0.24}, 0.13, 0.13, 12)
}

// ============================================================================
// Preset 4: interrogation-table (bolted steel table, twin chairs, gooseneck lamp)
// ============================================================================

func prsnBuildInterrogationTable(pb *prsnBuilders, w, d, h float64, rng *prsnRNG) {
	tableW := min(w*0.72, 1.48)
	tableD := min(d*0.56, 0.86)
	tableH := 0.76
	topT := 0.055
	htw, htd := tableW*0.5, tableD*0.5

	// 1. Bolted steel interrogation table resting flush on Y = 0.
	pb.paintedSteel.AddBox(-htw, htw, tableH-topT, tableH, -htd, htd)
	// Stainless perimeter trim band around tabletop.
	pb.stainlessSteel.AddBox(-htw-0.008, htw+0.008, tableH-topT*0.75, tableH-0.008, -htd-0.008, htd+0.008)

	// Heavy twin bolted pedestal legs + central steel modesty baffle.
	legXOff := htw - 0.16
	for _, sx := range []float64{-1, 1} {
		lx := sx * legXOff
		pb.darkIron.AddBox(lx-0.08, lx+0.08, 0, 0.022, -htd+0.08, htd-0.08)
		pb.darkIron.AddBox(lx-0.04, lx+0.04, 0.022, tableH-topT, -htd+0.14, htd-0.14)
		// Floor anchor bolts.
		for _, bz := range []float64{-htd + 0.12, htd - 0.12} {
			pb.stainlessSteel.AddCylinderY(lx, bz, 0.022, 0.036, 0.011, 0.011, 6)
		}
	}
	pb.paintedSteel.AddBox(-legXOff+0.04, legXOff-0.04, 0.24, tableH-topT-0.04, -0.022, 0.022)

	// 2. Bolted stainless-steel handcuff anchor ring on the suspect (+Z) side of the table.
	ringZ := htd - 0.14
	pb.stainlessSteel.AddBox(-0.06, 0.06, tableH, tableH+0.014, ringZ-0.045, ringZ+0.045)
	pb.stainlessSteel.AddBox(-0.022, 0.022, tableH+0.014, tableH+0.048, ringZ-0.014, ringZ+0.014)
	pb.stainlessSteel.AddTorusY(0, tableH+0.038, ringZ+0.032, 0.042, 0.009, 12, 6)

	// 3. Twin bolted institutional steel chairs facing each other across the table.
	buildChair := func(cx, cz, yaw float64) {
		var ch prsnBuilders
		seatW, seatD := 0.44, 0.42
		seatY := 0.45
		backTopY := 0.84
		hsw, hsd := seatW*0.5, seatD*0.5
		// Four tubular dark-iron legs with rubber foot pads resting on Y = 0.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				lx := sx * (hsw - 0.03)
				lz := sz * (hsd - 0.03)
				ch.rubberDark.AddCylinderY(lx, lz, 0, 0.018, 0.022, 0.020, 8)
				ch.darkIron.AddCylinderY(lx, lz, 0.018, seatY, 0.016, 0.016, 8)
			}
		}
		// Under-seat cross braces.
		ch.darkIron.AddBox(-hsw+0.03, hsw-0.03, 0.18, 0.205, -hsd+0.03, -hsd+0.055)
		ch.darkIron.AddBox(-hsw+0.03, hsw-0.03, 0.18, 0.205, hsd-0.055, hsd-0.03)
		// Contoured painted-steel seat pan.
		ch.paintedSteel.AddBox(-hsw, hsw, seatY, seatY+0.032, -hsd, hsd)
		// Rear backrest uprights & curved slat panel on -Z local side.
		for _, sx := range []float64{-1, 1} {
			lx := sx * (hsw - 0.03)
			ch.darkIron.AddCylinderY(lx, -hsd+0.03, seatY, backTopY, 0.015, 0.015, 8)
		}
		ch.paintedSteel.AddBox(-hsw+0.02, hsw-0.02, seatY+0.16, backTopY-0.03, -hsd+0.01, -hsd+0.042)
		prsnMergeBuilders(pb, &ch, cx, 0, cz, yaw)
	}

	chairZ := htd + 0.30
	// Suspect chair (+Z facing -Z) with subtle seed yaw variation; detective chair (-Z facing +Z).
	buildChair(rng.RangeF(-0.04, 0.04), chairZ, math.Pi+rng.RangeF(-0.14, 0.14))
	buildChair(rng.RangeF(-0.04, 0.04), -chairZ, rng.RangeF(-0.10, 0.10))

	// 4. Floor-anchored overhead steel gooseneck lamp mast arcing over the table center.
	mastX := -htw - 0.14
	if mastX < -w*0.48 {
		mastX = -w * 0.45
	}
	lampTopY := max(h, 2.05)
	pb.darkIron.AddCylinderY(mastX, 0, 0, 0.032, 0.14, 0.12, 12)
	pb.darkIron.AddCylinderY(mastX, 0, 0.032, lampTopY-0.22, 0.028, 0.024, 10)
	// Curved gooseneck arm built from 4 articulated steel conduit segments arcing to (0, lampTopY, 0).
	arcPts := [][3]float64{
		{mastX, lampTopY - 0.22, 0},
		{mastX * 0.86, lampTopY - 0.04, 0},
		{mastX * 0.42, lampTopY, 0},
		{0, lampTopY - 0.08, 0},
		{0, lampTopY - 0.34, 0},
	}
	for i := range len(arcPts) - 1 {
		pb.darkIron.AddStrut(arcPts[i], arcPts[i+1], 0.020, 8)
	}
	// Wide conical painted-steel interrogation lamp shade & glowing downward bulb.
	shadeTopY := lampTopY - 0.34
	shadeBotY := shadeTopY - 0.20
	pb.darkIron.AddCylinderY(0, 0, shadeTopY, shadeTopY+0.06, 0.045, 0.035, 10)
	pb.paintedSteel.AddCylinderY(0, 0, shadeBotY, shadeTopY, 0.24, 0.055, 16)
	pb.lampGlow.AddEllipsoid(0, shadeBotY+0.03, 0, 0.065, 0.075, 0.065, 6, 12)
}

// ============================================================================
// Preset 5: security-gate (reinforced double-bar corridor airlock door)
// ============================================================================

func prsnBuildSecurityGate(pb *prsnBuilders, w, d, h float64, rng *prsnRNG) {
	hw, hd := w*0.5, d*0.5
	pilW := prsnClamp(w*0.16, 0.28, 0.48)
	lintelH := prsnClamp(h*0.15, 0.32, 0.48)
	sillH := 0.035

	// 1. Heavy poured-concrete corridor bulkhead pilasters, lintel, and stainless threshold sill.
	pb.concrete.AddBox(-hw, -hw+pilW, 0, h, -hd, hd)
	pb.concrete.AddBox(hw-pilW, hw, 0, h, -hd, hd)
	pb.concrete.AddBox(-hw+pilW, hw-pilW, h-lintelH, h, -hd, hd)
	pb.stainlessSteel.AddBox(-hw+pilW, hw-pilW, 0, sillH, -hd*0.72, hd*0.72)

	// Inner dark-iron armored doorframe lining.
	openL := -hw + pilW
	openR := hw - pilW
	openTop := h - lintelH
	frameT := 0.07
	pb.darkIron.AddBox(openL, openL+frameT, sillH, openTop, -hd*0.65, hd*0.65)
	pb.darkIron.AddBox(openR-frameT, openR, sillH, openTop, -hd*0.65, hd*0.65)
	pb.darkIron.AddBox(openL, openR, openTop-frameT, openTop, -hd*0.65, hd*0.65)

	// 2. Reinforced double-leaf airlock door with lower armor plates, upper bar grilles & vision slits.
	doorL := openL + frameT
	doorR := openR - frameT
	doorTop := openTop - frameT
	doorMid := 0.5 * (doorL + doorR)
	gap := 0.018
	doorT := 0.095
	midY := sillH + (doorTop-sillH)*0.52

	// Central rubber airlock gasket seal.
	pb.rubberDark.AddBox(doorMid-gap, doorMid+gap, sillH, doorTop, -doorT*0.56, doorT*0.56)

	for _, side := range []struct{ x0, x1 float64 }{
		{doorL + 0.008, doorMid - gap},
		{doorMid + gap, doorR - 0.008},
	} {
		// Lower solid armored painted-steel leaf panel.
		pb.paintedSteel.AddBox(side.x0, side.x1, sillH+0.01, midY, -doorT*0.5, doorT*0.5)
		// Heavy horizontal armor reinforcement ribs on both faces.
		pb.darkIron.AddBox(side.x0+0.03, side.x1-0.03, sillH+0.14, sillH+0.24, -doorT*0.62, doorT*0.62)
		pb.darkIron.AddBox(side.x0+0.03, side.x1-0.03, midY-0.10, midY+0.02, -doorT*0.62, doorT*0.62)

		// Upper doorframe stiles & header framing the security-bar grille + tinted vision glass.
		stileW := 0.09
		pb.paintedSteel.AddBox(side.x0, side.x0+stileW, midY, doorTop-0.01, -doorT*0.5, doorT*0.5)
		pb.paintedSteel.AddBox(side.x1-stileW, side.x1, midY, doorTop-0.01, -doorT*0.5, doorT*0.5)
		pb.paintedSteel.AddBox(side.x0, side.x1, doorTop-0.12, doorTop-0.01, -doorT*0.5, doorT*0.5)

		// Tinted security glass vision pane recessed inside the upper leaf.
		gx0, gx1 := side.x0+stileW, side.x1-stileW
		gy0, gy1 := midY+0.02, doorTop-0.12
		pb.securityGlass.AddBox(gx0, gx1, gy0, gy1, -0.015, 0.015)

		// Vertical dark-iron reinforcement bars protecting the vision glass on both faces.
		bars := 4
		for i := 1; i < bars; i++ {
			bx := gx0 + float64(i)*(gx1-gx0)/float64(bars)
			pb.darkIron.AddCylinderY(bx, 0.036, gy0, gy1, 0.014, 0.014, 8)
			pb.darkIron.AddCylinderY(bx, -0.036, gy0, gy1, 0.014, 0.014, 8)
		}
		pb.darkIron.AddBox(gx0, gx1, 0.5*(gy0+gy1)-0.018, 0.5*(gy0+gy1)+0.018, -0.044, 0.044)
	}

	// Heavy stainless-steel panic push bars & electromagnetic locking bolt across the center seam.
	pushY := sillH + (doorTop-sillH)*0.44
	pb.stainlessSteel.AddBox(doorL+0.12, doorMid-0.08, pushY-0.024, pushY+0.024, doorT*0.5, doorT*0.5+0.065)
	pb.stainlessSteel.AddBox(doorMid+0.08, doorR-0.12, pushY-0.024, pushY+0.024, doorT*0.5, doorT*0.5+0.065)
	pb.stainlessSteel.AddBox(doorMid-0.11, doorMid+0.11, pushY+0.14, pushY+0.20, doorT*0.48, doorT*0.5+0.045)

	// 3. Overhead dual status indicator light box mounted on the front (+Z) lintel.
	indY0 := openTop + lintelH*0.24
	indY1 := openTop + lintelH*0.76
	pb.darkIron.AddBox(-0.28, 0.28, indY0, indY1, hd, hd+0.09)
	pb.statusRed.AddBox(-0.22, -0.04, indY0+0.03, indY1-0.03, hd+0.08, hd+0.11)
	pb.statusGreen.AddBox(0.04, 0.22, indY0+0.03, indY1-0.03, hd+0.08, hd+0.11)

	// 4. Right pilaster wall-mounted stainless keypad, card reader & intercom speaker.
	kpX := hw - pilW*0.5
	kpY0 := prsnClamp(h*0.44, 1.05, 1.32)
	pb.darkIron.AddBox(kpX-0.085, kpX+0.085, kpY0, kpY0+0.26, hd, hd+0.045)
	pb.stainlessSteel.AddBox(kpX-0.072, kpX+0.072, kpY0+0.015, kpY0+0.245, hd+0.042, hd+0.055)
	// 3x4 keypad rubber button matrix.
	for row := range 4 {
		for col := range 3 {
			bx := kpX - 0.036 + float64(col)*0.036
			by := kpY0 + 0.045 + float64(row)*0.034
			pb.rubberDark.AddBox(bx-0.011, bx+0.011, by-0.011, by+0.011, hd+0.052, hd+0.065)
		}
	}
	// Keypad ready LED (green) and locked LED (red).
	pb.statusGreen.AddBox(kpX-0.045, kpX-0.012, kpY0+0.195, kpY0+0.222, hd+0.054, hd+0.066)
	pb.statusRed.AddBox(kpX+0.012, kpX+0.045, kpY0+0.195, kpY0+0.222, hd+0.054, hd+0.066)

	// Left pilaster intercom grille & alarm pull box.
	icX := -hw + pilW*0.5
	pb.paintedSteel.AddBox(icX-0.07, icX+0.07, kpY0+0.04, kpY0+0.22, hd, hd+0.04)
	pb.darkIron.AddBox(icX-0.045, icX+0.045, kpY0+0.07, kpY0+0.19, hd+0.038, hd+0.048)
	_ = rng.NextF()
}

// ============================================================================
// Preset 6: cafeteria-bench (bolted stainless prison mess table + swivel stools)
// ============================================================================

func prsnBuildCafeteriaBench(pb *prsnBuilders, w, d, h float64, rng *prsnRNG) {
	hw := w * 0.5
	tableD := min(d*0.50, 0.78)
	htd := tableD * 0.5
	topT := 0.048
	seatH := prsnClamp(h*0.58, 0.42, 0.48)

	// 1. Brushed stainless-steel mess hall tabletop with rolled edge lip & tray divider ribs.
	pb.stainlessSteel.AddBox(-hw, hw, h-topT, h, -htd, htd)
	// Rolled perimeter edge trim.
	pb.darkIron.AddBox(-hw+0.02, hw-0.02, h-topT-0.028, h-topT, -htd+0.02, htd-0.02)
	// Subtle embossed stainless tray-divider ribs down the centerline and cross bays.
	pb.stainlessSteel.AddBox(-hw+0.04, hw-0.04, h, h+0.008, -0.010, 0.010)

	// 2. Heavy dark-iron bolted pedestal underframe resting flush on Y = 0.
	legX := hw * 0.62
	pb.darkIron.AddBox(-legX, legX, 0.20, 0.27, -0.04, 0.04)
	pb.darkIron.AddBox(-legX, legX, h-topT-0.09, h-topT-0.02, -0.05, 0.05)
	for _, sx := range []float64{-1, 1} {
		px := sx * legX
		// Flanged bolted floor plate at Y = 0.
		pb.darkIron.AddBox(px-0.11, px+0.11, 0, 0.022, -0.24, 0.24)
		for _, bz := range []float64{-0.18, 0.18} {
			pb.stainlessSteel.AddCylinderY(px-0.07, bz, 0.022, 0.036, 0.011, 0.011, 6)
			pb.stainlessSteel.AddCylinderY(px+0.07, bz, 0.022, 0.036, 0.011, 0.011, 6)
		}
		// Vertical steel column & upper T-bracket supporting tabletop.
		pb.darkIron.AddCylinderY(px, 0, 0.022, h-topT-0.02, 0.052, 0.052, 12)
		pb.darkIron.AddBox(px-0.04, px+0.04, h-topT-0.07, h-topT-0.02, -htd+0.08, htd-0.08)
	}

	// 3. Six attached cantilevered swivel stools (3 per long side).
	stoolCols := 3
	if w < 1.65 {
		stoolCols = 2
	}
	stoolZOff := max(htd+0.24, d*0.5-0.17)
	seatR := 0.165
	for _, sz := range []float64{-1, 1} {
		for i := range stoolCols {
			t := -1.0 + 2.0*float64(i)/float64(max(1, stoolCols-1))
			sx := t * (hw - 0.34)
			swivel := rng.RangeF(-0.18, 0.18)
			armZ0 := sz * 0.035
			armZ1 := sz * stoolZOff
			stoolX := sx + math.Sin(swivel)*0.05

			// Horizontal cantilevered steel swing arm from central spine to stool stem.
			pb.darkIron.AddStrut([3]float64{sx, 0.235, armZ0}, [3]float64{stoolX, 0.235, armZ1}, 0.024, 8)
			// Vertical swivel stem rising from swing arm to seat pan.
			pb.darkIron.AddCylinderY(stoolX, armZ1, 0.21, seatH-0.025, 0.024, 0.022, 10)
			// Swivel collar sleeve.
			pb.stainlessSteel.AddCylinderY(stoolX, armZ1, 0.20, 0.27, 0.032, 0.032, 10)
			// Circular dished stainless-steel stool seat.
			pb.darkIron.AddCylinderY(stoolX, armZ1, seatH-0.032, seatH-0.014, seatR*0.72, seatR*0.92, 16)
			pb.stainlessSteel.AddCylinderY(stoolX, armZ1, seatH-0.014, seatH, seatR, seatR*0.96, 16)
		}
	}
}

// ============================================================================
// Preset 7: searchlight-post (tall galvanized floodlight mast + razor-wire crown)
// ============================================================================

func prsnBuildSearchlightPost(pb *prsnBuilders, w, d, h float64, rng *prsnRNG) {
	baseW := min(w*0.62, 0.86)
	baseD := min(d*0.62, 0.86)
	baseH := 0.42

	// 1. Beveled poured-concrete pedestal base resting flush on Y = 0.
	pb.concrete.AddBox(-baseW*0.5, baseW*0.5, 0, baseH*0.76, -baseD*0.5, baseD*0.5)
	pb.concrete.AddTaperedBox(0, 0, baseH*0.76, baseH, baseW, baseD, baseW*0.74, baseD*0.74)

	// Bolted steel mast flange & corner anchor bolts.
	pb.darkIron.AddCylinderY(0, 0, baseH, baseH+0.04, 0.22, 0.20, 12)
	for i := range 6 {
		a := 2.0 * math.Pi * float64(i) / 6.0
		pb.stainlessSteel.AddCylinderY(math.Cos(a)*0.16, math.Sin(a)*0.16, baseH+0.04, baseH+0.065, 0.012, 0.012, 6)
	}

	// 2. Tall tapered galvanized stainless-steel yard floodlight mast.
	armY := h - 0.52
	pb.stainlessSteel.AddCylinderY(0, 0, baseH+0.04, armY+0.12, 0.115, 0.068, 14)

	// Base electrical junction box with conduit pipe & red power status indicator.
	pb.paintedSteel.AddBox(-0.18, 0.18, baseH+0.36, baseH+0.88, 0.09, 0.26)
	pb.darkIron.AddCylinderY(0.11, 0.14, baseH, baseH+0.40, 0.018, 0.018, 8)
	pb.statusRed.AddEllipsoid(0.08, baseH+0.78, 0.265, 0.018, 0.018, 0.012, 4, 8)

	// Alternating welded steel climbing pegs up the mast shaft.
	pegStart := baseH + 1.15
	pegEnd := armY - 0.95
	pegSteps := max(6, int(math.Round((pegEnd-pegStart)/0.38)))
	for i := range pegSteps {
		py := pegStart + float64(i)*(pegEnd-pegStart)/float64(max(1, pegSteps-1))
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		pb.darkIron.AddStrut([3]float64{side * 0.07, py, 0}, [3]float64{side * 0.23, py, 0}, 0.011, 6)
		pb.darkIron.AddStrut([3]float64{side * 0.23, py, 0}, [3]float64{side * 0.23, py + 0.04, 0}, 0.011, 6)
	}

	// 3. Anti-climb razor-wire coil crown mounted on angled Y-outrigger collar below the floodlights.
	crownY := armY - 0.62
	crownR := min(w, d) * 0.42
	if crownR < 0.36 {
		crownR = 0.36
	}
	pb.darkIron.AddCylinderY(0, 0, crownY-0.08, crownY+0.06, 0.11, 0.11, 10)
	// Four angled outrigger arms holding the concertina coil ring.
	for i := range 4 {
		a := math.Pi*0.25 + float64(i)*math.Pi*0.5
		c, s := math.Cos(a), math.Sin(a)
		pb.darkIron.AddStrut([3]float64{c * 0.08, crownY - 0.04, s * 0.08}, [3]float64{c * crownR, crownY + 0.24, s * crownR}, 0.016, 6)
	}
	// Helical concertina razor-wire coil built from continuous stainless wire segments.
	coilSegs := 48
	coilTurns := 8.0
	coilMinorR := 0.11
	var prev [3]float64
	for i := 0; i <= coilSegs; i++ {
		t := float64(i) / float64(coilSegs)
		theta := t * 2.0 * math.Pi
		phi := t * coilTurns * 2.0 * math.Pi
		rLocal := crownR + coilMinorR*math.Cos(phi)
		pt := [3]float64{
			rLocal * math.Cos(theta),
			crownY + 0.22 + coilMinorR*math.Sin(phi),
			rLocal * math.Sin(theta),
		}
		if i > 0 {
			pb.stainlessSteel.AddStrut(prev, pt, 0.008, 5)
		}
		prev = pt
	}

	// 4. Top horizontal steel crossarm mounting twin swiveling halogen floodlight housings.
	armW := max(w*0.86, 1.05)
	pb.darkIron.AddBox(-armW*0.5, armW*0.5, armY-0.045, armY+0.045, -0.045, 0.045)
	// Diagonal gusset braces under crossarm.
	for _, sx := range []float64{-1, 1} {
		pb.darkIron.AddStrut([3]float64{0, armY - 0.34, 0}, [3]float64{sx * armW * 0.36, armY - 0.03, 0}, 0.018, 6)
	}

	for _, sx := range []float64{-1, 1} {
		lx := sx * (armW*0.5 - 0.14)
		yawOff := sx*0.18 + rng.RangeF(-0.08, 0.08)
		c, s := math.Cos(yawOff), math.Sin(yawOff)
		fwd := [3]float64{s, -0.28, c}
		fwd = prsnNormalize3(fwd)

		// Mounting yoke & pivot stem.
		pb.darkIron.AddCylinderY(lx, 0, armY+0.045, armY+0.18, 0.022, 0.022, 8)
		// Deep conical/cylindrical floodlight shroud aimed outward and slightly downward.
		backPt := [3]float64{lx - fwd[0]*0.18, armY + 0.24 - fwd[1]*0.18, -fwd[2] * 0.18}
		frontPt := [3]float64{lx + fwd[0]*0.16, armY + 0.24 + fwd[1]*0.16, fwd[2] * 0.16}
		lensPt := [3]float64{lx + fwd[0]*0.18, armY + 0.24 + fwd[1]*0.18, fwd[2] * 0.18}
		pb.paintedSteel.AddFrustum(backPt, frontPt, 0.12, 0.19, 14)
		pb.searchlightGlow.AddFrustum(frontPt, lensPt, 0.165, 0.165, 14)
		pb.securityGlass.AddFrustum(lensPt, prsnAdd3(lensPt, prsnScale3(fwd, 0.018)), 0.175, 0.175, 14)
	}

	// 5. Top lightning rod & red aviation warning beacon reaching full height h.
	pb.stainlessSteel.AddCylinderY(0, 0, armY+0.045, h-0.08, 0.022, 0.012, 8)
	pb.statusRed.AddEllipsoid(0, h-0.04, 0, 0.045, 0.055, 0.045, 5, 10)
}

// ============================================================================
// Preset 8: cellblock-wing (complete curated detention cellblock vignette)
// ============================================================================

func prsnBuildCellblockWing(pb *prsnBuilders, w, d, h float64, rng *prsnRNG) {
	hw, hd := w*0.5, d*0.5
	slabH := 0.14
	wallT := 0.24
	ceilH := 0.22
	ceilY0 := h - ceilH

	// 1. Poured-concrete cellblock floor slab resting flush on Y = 0 with corridor drainage grate.
	pb.concrete.AddBox(-hw, hw, 0, slabH, -hd, hd)
	pb.darkIron.AddBox(-hw+0.60, hw-0.60, slabH, slabH+0.012, 0.40, 0.62)

	// 2. Structural poured-concrete back (-Z) wall, left (-X) cell wall, and cell divider pier.
	pb.concrete.AddBox(-hw, hw, slabH, ceilY0, -hd, -hd+wallT)
	pb.concrete.AddBox(-hw, -hw+wallT, slabH, ceilY0, -hd+wallT, hd)
	// Internal divider wall separating the left holding cell from the right interrogation/airlock bay.
	cellW := prsnClamp(w*0.44, 3.10, 4.20)
	cellD := prsnClamp(d*0.48, 2.50, 3.30)
	cellDivX := -hw + wallT + cellW
	pb.concrete.AddBox(cellDivX-0.12, cellDivX+0.12, slabH, ceilY0, -hd+wallT, -hd+wallT+cellD)

	// High barred clerestory slit window along the back concrete wall.
	winY0 := ceilY0 - 0.68
	winY1 := ceilY0 - 0.24
	pb.darkIron.AddBox(-hw+1.0, -hw+2.6, winY0, winY1, -hd+wallT-0.02, -hd+wallT+0.04)
	pb.securityGlass.AddBox(-hw+1.06, -hw+2.54, winY0+0.04, winY1-0.04, -hd+wallT-0.01, -hd+wallT+0.02)
	for i := 1; i < 6; i++ {
		bx := -hw + 1.06 + float64(i)*1.48/6.0
		pb.darkIron.AddCylinderY(bx, -hd+wallT+0.025, winY0+0.03, winY1-0.03, 0.012, 0.012, 6)
	}

	// 3. Cutaway overhead ceiling soffit beams & caged fluorescent cellblock strip lights.
	pb.concrete.AddBox(-hw, hw, ceilY0, h, -hd, -hd+cellD+0.55)
	for _, bx := range []float64{-hw + 0.40, cellDivX, hw - 0.40} {
		pb.darkIron.AddBox(bx-0.10, bx+0.10, ceilY0-0.12, ceilY0, -hd+wallT, -hd+cellD+0.55)
	}
	for _, lx := range []float64{-hw + wallT + cellW*0.5, cellDivX + (hw-cellDivX)*0.5} {
		lz := -hd + wallT + cellD*0.55
		pb.darkIron.AddBox(lx-0.64, lx+0.64, ceilY0-0.05, ceilY0, lz-0.14, lz+0.14)
		pb.lampGlow.AddBox(lx-0.58, lx+0.58, ceilY0-0.075, ceilY0-0.035, lz-0.09, lz+0.09)
	}

	placeSub := func(ox, oy, oz, yaw float64, build func(sub *prsnBuilders)) {
		var sub prsnBuilders
		build(&sub)
		prsnMergeBuilders(pb, &sub, ox, oy, oz, yaw)
	}

	clearH := ceilY0 - slabH

	// 4. Detention cell front wall (cell-bars) enclosing the left cell bay.
	cellFrontZ := -hd + wallT + cellD
	placeSub(-hw+wallT+cellW*0.5, slabH, cellFrontZ, 0, func(sub *prsnBuilders) {
		prsnBuildCellBars(sub, cellW, 0.42, clearH, rng)
	})

	// 5. Two-tier prison bunk cot bolted against the back-left cell wall.
	bunkW := min(2.05, cellW-0.95)
	placeSub(-hw+wallT+bunkW*0.5+0.16, slabH, -hd+wallT+0.54, 0, func(sub *prsnBuilders) {
		prsnBuildBunkCot(sub, bunkW, 0.88, min(1.86, clearH-0.55), rng)
	})

	// Compact stainless-steel institutional cell sink/toilet combo in the cell's back-right corner.
	sinkX := cellDivX - 0.42
	sinkZ := -hd + wallT + 0.34
	pb.stainlessSteel.AddBox(sinkX-0.24, sinkX+0.24, slabH, slabH+0.84, sinkZ-0.22, sinkZ+0.22)
	pb.stainlessSteel.AddCylinderY(sinkX, sinkZ+0.22, slabH+0.08, slabH+0.42, 0.16, 0.18, 12)

	// 6. Reinforced security-gate corridor airlock framing the right-rear cellblock exit.
	gateW := min(2.55, hw-cellDivX-0.30)
	placeSub(cellDivX+0.15+gateW*0.5, slabH, -hd+wallT+0.36, 0, func(sub *prsnBuilders) {
		prsnBuildSecurityGate(sub, gateW, 0.56, min(2.58, clearH), rng)
	})

	// 7. Interrogation corner in the foreground-right bay with bolted steel table, twin chairs & gooseneck lamp.
	interX := cellDivX + (hw-cellDivX)*0.52
	interZ := hd - 1.35
	placeSub(interX, slabH, interZ, 0, func(sub *prsnBuilders) {
		prsnBuildInterrogationTable(sub, min(1.85, (hw-cellDivX)*0.82), 1.45, min(2.25, clearH-0.15), rng)
	})
}
