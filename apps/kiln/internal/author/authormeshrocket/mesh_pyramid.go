package authormeshrocket

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MeshPyramidStyle identifies one of the procedural pyramid monument presets.
type MeshPyramidStyle string

// Supported procedural pyramid styles.
const (
	MeshPyramidEgyptian MeshPyramidStyle = "egyptian"
	MeshPyramidMayan    MeshPyramidStyle = "mayan"
	MeshPyramidZiggurat MeshPyramidStyle = "ziggurat"
	MeshPyramidRuined   MeshPyramidStyle = "ruined"
	MeshPyramidScifi    MeshPyramidStyle = "scifi"
)

// Defaults and bounds for procedural pyramid generation.
const (
	DefaultMeshPyramidStyle       MeshPyramidStyle = MeshPyramidEgyptian
	DefaultMeshPyramidBase        float64          = 16.0
	DefaultMeshPyramidHeight      float64          = 11.0
	DefaultMeshPyramidTiers       int              = 6
	MinMeshPyramidTiers           int              = 3
	MaxMeshPyramidTiers           int              = 12
	DefaultMeshPyramidSeed        int64            = 1
	DefaultMeshPyramidStoneColor  string           = "#CFAF82"
	DefaultMeshPyramidTrimColor   string           = "#9C815B"
	DefaultMeshPyramidAccentColor string           = "#D4AF37"
)

// MeshPyramidStyles returns all supported pyramid styles in canonical order.
func MeshPyramidStyles() []MeshPyramidStyle {
	return []MeshPyramidStyle{
		MeshPyramidEgyptian,
		MeshPyramidMayan,
		MeshPyramidZiggurat,
		MeshPyramidRuined,
		MeshPyramidScifi,
	}
}

// MeshPyramidStyleNames returns all supported pyramid style names as strings in canonical order.
func MeshPyramidStyleNames() []string {
	styles := MeshPyramidStyles()
	out := make([]string, len(styles))
	for i, s := range styles {
		out[i] = string(s)
	}
	return out
}

// MeshPyramidOptions configures procedural Egyptian, Mayan, Mesopotamian ziggurat,
// ruined desert tomb, and sci-fi alien monolith pyramid generation.
type MeshPyramidOptions struct {
	Style       MeshPyramidStyle `json:"style,omitempty"`
	Base        float64          `json:"base,omitempty"`
	Height      float64          `json:"height,omitempty"`
	Tiers       int              `json:"tiers,omitempty"`
	Capstone    *bool            `json:"capstone,omitempty"`
	Glow        *bool            `json:"glow,omitempty"`
	StoneColor  string           `json:"stoneColor,omitempty"`
	TrimColor   string           `json:"trimColor,omitempty"`
	AccentColor string           `json:"accentColor,omitempty"`
	Seed        int64            `json:"seed,omitempty"`
}

// MeshPyramidReport summarizes a generated procedural pyramid GLB asset.
type MeshPyramidReport struct {
	Style       MeshPyramidStyle `json:"style"`
	Base        float64          `json:"base"`
	Height      float64          `json:"height"`
	Tiers       int              `json:"tiers"`
	Capstone    bool             `json:"capstone"`
	Glow        bool             `json:"glow"`
	StoneColor  string           `json:"stoneColor"`
	TrimColor   string           `json:"trimColor"`
	AccentColor string           `json:"accentColor"`
	Seed        int64            `json:"seed"`
	Meshes      int              `json:"meshes"`
	Materials   []string         `json:"materials"`
	Vertices    int              `json:"vertices"`
	Triangles   int              `json:"triangles"`
	Bounds      scenecore4.Box   `json:"bounds"`
	HasUVs      bool             `json:"hasUVs"`
	HasTangents bool             `json:"hasTangents"`
	HasEmissive bool             `json:"hasEmissive"`
}

type mpyrResolvedOpts struct {
	style       MeshPyramidStyle
	base        float64
	height      float64
	tiers       int
	capstone    bool
	glow        bool
	stoneHex    string
	trimHex     string
	accentHex   string
	stoneColor  math3d.Vec4
	trimColor   math3d.Vec4
	accentColor math3d.Vec4
	seed        int64
}

func mpyrIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func mpyrBoolOr(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

func mpyrSRGBToLinear(c float64) float32 {
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

func mpyrParseHexColor(raw string) (string, math3d.Vec4, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return "", math3d.Vec4{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return "", math3d.Vec4{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	canon := "#" + strings.ToUpper(s)
	return canon, math3d.Vec4{
		X: mpyrSRGBToLinear(r),
		Y: mpyrSRGBToLinear(g),
		Z: mpyrSRGBToLinear(b),
		W: 1.0,
	}, nil
}

func mpyrStylePalette(style MeshPyramidStyle) (stone, trim, accent string) {
	switch style {
	case MeshPyramidMayan:
		return "#9E9B8F", "#727065", "#C7A652"
	case MeshPyramidZiggurat:
		return "#B98C5E", "#8A623C", "#2F6690"
	case MeshPyramidRuined:
		return "#B89A72", "#7E6749", "#A8844A"
	case MeshPyramidScifi:
		return "#1F242D", "#394252", "#22D3EE"
	default:
		return DefaultMeshPyramidStoneColor, DefaultMeshPyramidTrimColor, DefaultMeshPyramidAccentColor
	}
}

func mpyrResolveOptions(opts MeshPyramidOptions) (mpyrResolvedOpts, error) {
	style := MeshPyramidStyle(strings.ToLower(strings.TrimSpace(string(opts.Style))))
	if style == "" {
		style = DefaultMeshPyramidStyle
	}
	switch style {
	case MeshPyramidEgyptian, MeshPyramidMayan, MeshPyramidZiggurat, MeshPyramidRuined, MeshPyramidScifi:
	default:
		return mpyrResolvedOpts{}, fmt.Errorf("author: unsupported pyramid style %q (want one of: %s)", opts.Style, strings.Join(MeshPyramidStyleNames(), ", "))
	}

	base := opts.Base
	if base == 0 {
		base = DefaultMeshPyramidBase
	} else if !mpyrIsPosFinite(base) {
		return mpyrResolvedOpts{}, fmt.Errorf("author: pyramid base must be positive, got %v", opts.Base)
	}

	height := opts.Height
	if height == 0 {
		height = DefaultMeshPyramidHeight
	} else if !mpyrIsPosFinite(height) {
		return mpyrResolvedOpts{}, fmt.Errorf("author: pyramid height must be positive, got %v", opts.Height)
	}

	tiers := opts.Tiers
	if tiers == 0 {
		tiers = DefaultMeshPyramidTiers
	}
	if tiers < MinMeshPyramidTiers || tiers > MaxMeshPyramidTiers {
		return mpyrResolvedOpts{}, fmt.Errorf("author: pyramid tiers must be between %d and %d, got %d", MinMeshPyramidTiers, MaxMeshPyramidTiers, tiers)
	}

	defStone, defTrim, defAccent := mpyrStylePalette(style)
	stoneRaw := strings.TrimSpace(opts.StoneColor)
	if stoneRaw == "" {
		stoneRaw = defStone
	}
	stoneHex, stoneCol, err := mpyrParseHexColor(stoneRaw)
	if err != nil {
		return mpyrResolvedOpts{}, diag.Usagef("-stone-color: %v", err)
	}

	trimRaw := strings.TrimSpace(opts.TrimColor)
	if trimRaw == "" {
		trimRaw = defTrim
	}
	trimHex, trimCol, err := mpyrParseHexColor(trimRaw)
	if err != nil {
		return mpyrResolvedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	accentRaw := strings.TrimSpace(opts.AccentColor)
	if accentRaw == "" {
		accentRaw = defAccent
	}
	accentHex, accentCol, err := mpyrParseHexColor(accentRaw)
	if err != nil {
		return mpyrResolvedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultMeshPyramidSeed
	}

	defaultGlow := style == MeshPyramidScifi
	return mpyrResolvedOpts{
		style:       style,
		base:        base,
		height:      height,
		tiers:       tiers,
		capstone:    mpyrBoolOr(opts.Capstone, true),
		glow:        mpyrBoolOr(opts.Glow, defaultGlow),
		stoneHex:    stoneHex,
		trimHex:     trimHex,
		accentHex:   accentHex,
		stoneColor:  stoneCol,
		trimColor:   trimCol,
		accentColor: accentCol,
		seed:        seed,
	}, nil
}

// mpyrRNG is a deterministic xorshift64* PRNG for organic block wear and rubble.
type mpyrRNG struct {
	state uint64
}

func mpyrNewRNG(seed int64) *mpyrRNG {
	s := uint64(seed) ^ 0x4d45534850595241
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &mpyrRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *mpyrRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mpyrRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mpyrRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// mpyrMeshBuilder accumulates vertices and triangle indices for one PBR material slot.
type mpyrMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type mpyrBuilderSet struct {
	stone     mpyrMeshBuilder
	stoneDark mpyrMeshBuilder
	trim      mpyrMeshBuilder
	accent    mpyrMeshBuilder
	doorway   mpyrMeshBuilder
	glow      mpyrMeshBuilder
}

func (bs *mpyrBuilderSet) AllBuilders() []*mpyrMeshBuilder {
	return []*mpyrMeshBuilder{
		&bs.stone,
		&bs.stoneDark,
		&bs.trim,
		&bs.accent,
		&bs.doorway,
		&bs.glow,
	}
}

func mpyrVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mpyrVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mpyrVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mpyrVecNorm(a [3]float64) [3]float64 {
	l := mpyrVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mpyrToVec3(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

func mpyrRotEuler(p [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return [3]float64{x, y, z}
}

func mpyrPlanarUV(p, n [3]float64, scale float64) math3d.Vec2 {
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	if ay >= ax && ay >= az {
		return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[2] * scale)}
	}
	if ax >= az {
		return math3d.Vec2{X: float32(p[2] * scale), Y: float32(p[1] * scale)}
	}
	return math3d.Vec2{X: float32(p[0] * scale), Y: float32(p[1] * scale)}
}

func (b *mpyrMeshBuilder) AddTri(a, c, d [3]float64, uvScale float64) {
	ab := mpyrVecSub(c, a)
	ac := mpyrVecSub(d, a)
	cr := mpyrVecCross(ab, ac)
	if mpyrVecLen(cr) < 1e-12 {
		return
	}
	n := mpyrVecNorm(cr)
	base := uint32(len(b.pos))
	nv := mpyrToVec3(n)
	b.pos = append(b.pos, mpyrToVec3(a), mpyrToVec3(c), mpyrToVec3(d))
	b.nrm = append(b.nrm, nv, nv, nv)
	b.uv = append(b.uv,
		mpyrPlanarUV(a, n, uvScale),
		mpyrPlanarUV(c, n, uvScale),
		mpyrPlanarUV(d, n, uvScale),
	)
	b.idx = append(b.idx, base, base+1, base+2)
}

func (b *mpyrMeshBuilder) AddQuad(a, c, d, e [3]float64, uvScale float64) {
	ab := mpyrVecSub(c, a)
	ad := mpyrVecSub(e, a)
	cr := mpyrVecCross(ab, ad)
	if mpyrVecLen(cr) < 1e-12 {
		cr = mpyrVecCross(mpyrVecSub(d, c), mpyrVecSub(e, c))
		if mpyrVecLen(cr) < 1e-12 {
			return
		}
	}
	n := mpyrVecNorm(cr)
	base := uint32(len(b.pos))
	nv := mpyrToVec3(n)
	b.pos = append(b.pos, mpyrToVec3(a), mpyrToVec3(c), mpyrToVec3(d), mpyrToVec3(e))
	b.nrm = append(b.nrm, nv, nv, nv, nv)
	b.uv = append(b.uv,
		mpyrPlanarUV(a, n, uvScale),
		mpyrPlanarUV(c, n, uvScale),
		mpyrPlanarUV(d, n, uvScale),
		mpyrPlanarUV(e, n, uvScale),
	)
	b.idx = append(b.idx, base, base+1, base+2, base, base+2, base+3)
}

// addBox appends an axis-aligned box with center (cx, cy, cz) and half-extents (hx, hy, hz).
func (b *mpyrMeshBuilder) AddBox(cx, cy, cz, hx, hy, hz, uvScale float64) {
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, uvScale)
	// -Z back
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, uvScale)
	// +X right
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, uvScale)
	// -X left
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, uvScale)
	// +Y top
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, uvScale)
	// -Y bottom
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, uvScale)
}

// addRotatedBox appends a box rotated by (rx, ry, rz) around its center (cx, cy, cz).
func (b *mpyrMeshBuilder) AddRotatedBox(cx, cy, cz, hx, hy, hz, rx, ry, rz, uvScale float64) {
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	xf := func(lx, ly, lz float64) [3]float64 {
		p := mpyrRotEuler([3]float64{lx, ly, lz}, rx, ry, rz)
		return [3]float64{cx + p[0], cy + p[1], cz + p[2]}
	}
	// +Z
	b.AddQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), uvScale)
	// -Z
	b.AddQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), uvScale)
	// +X
	b.AddQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), uvScale)
	// -X
	b.AddQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), uvScale)
	// +Y
	b.AddQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), uvScale)
	// -Y
	b.AddQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), uvScale)
}

// addFrustum appends a 4-sided truncated pyramid centered at (cx, cz) from y0 to y1.
func (b *mpyrMeshBuilder) AddFrustum(cx, cz, y0, y1, botHX, botHZ, topHX, topHZ, uvScale float64) {
	if y1-y0 <= 1e-6 || botHX <= 1e-6 || botHZ <= 1e-6 {
		return
	}
	b00 := [3]float64{cx - botHX, y0, cz + botHZ}
	b10 := [3]float64{cx + botHX, y0, cz + botHZ}
	b11 := [3]float64{cx + botHX, y0, cz - botHZ}
	b01 := [3]float64{cx - botHX, y0, cz - botHZ}

	t00 := [3]float64{cx - topHX, y1, cz + topHZ}
	t10 := [3]float64{cx + topHX, y1, cz + topHZ}
	t11 := [3]float64{cx + topHX, y1, cz - topHZ}
	t01 := [3]float64{cx - topHX, y1, cz - topHZ}

	// +Z front
	b.AddQuad(b00, b10, t10, t00, uvScale)
	// +X right
	b.AddQuad(b10, b11, t11, t10, uvScale)
	// -Z back
	b.AddQuad(b11, b01, t01, t11, uvScale)
	// -X left
	b.AddQuad(b01, b00, t00, t01, uvScale)
	// +Y top
	if topHX > 1e-6 && topHZ > 1e-6 {
		b.AddQuad(t00, t10, t11, t01, uvScale)
	}
	// -Y bottom
	b.AddQuad(b01, b11, b10, b00, uvScale)
}

// addApexPyramid appends a 4-sided pointed pyramid (pyramidion) centered at (cx, cz) from y0 to y1.
func (b *mpyrMeshBuilder) addApexPyramid(cx, cz, y0, y1, hx, hz, uvScale float64) {
	if y1-y0 <= 1e-6 || hx <= 1e-6 || hz <= 1e-6 {
		return
	}
	b00 := [3]float64{cx - hx, y0, cz + hz}
	b10 := [3]float64{cx + hx, y0, cz + hz}
	b11 := [3]float64{cx + hx, y0, cz - hz}
	b01 := [3]float64{cx - hx, y0, cz - hz}
	apex := [3]float64{cx, y1, cz}

	b.AddTri(b00, b10, apex, uvScale)
	b.AddTri(b10, b11, apex, uvScale)
	b.AddTri(b11, b01, apex, uvScale)
	b.AddTri(b01, b00, apex, uvScale)
	b.AddQuad(b01, b11, b10, b00, uvScale)
}

// addOrientedBeam appends a rectangular beam connecting p0 to p1 with thickness halfW x halfT.
func (b *mpyrMeshBuilder) AddOrientedBeam(p0, p1 [3]float64, halfW, halfT, uvScale float64) {
	dir := mpyrVecSub(p1, p0)
	length := mpyrVecLen(dir)
	if length < 1e-6 || halfW <= 1e-6 || halfT <= 1e-6 {
		return
	}
	u := mpyrVecNorm(dir)
	ref := [3]float64{0, 1, 0}
	if math.Abs(u[1]) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	side := mpyrVecNorm(mpyrVecCross(u, ref))
	up := mpyrVecNorm(mpyrVecCross(side, u))

	pt := func(base [3]float64, s, t float64) [3]float64 {
		return [3]float64{
			base[0] + side[0]*s + up[0]*t,
			base[1] + side[1]*s + up[1]*t,
			base[2] + side[2]*s + up[2]*t,
		}
	}

	a0 := pt(p0, -halfW, -halfT)
	a1 := pt(p0, halfW, -halfT)
	a2 := pt(p0, halfW, halfT)
	a3 := pt(p0, -halfW, halfT)

	b0 := pt(p1, -halfW, -halfT)
	b1 := pt(p1, halfW, -halfT)
	b2 := pt(p1, halfW, halfT)
	b3 := pt(p1, -halfW, halfT)

	// 4 longitudinal faces
	b.AddQuad(a0, a1, b1, b0, uvScale)
	b.AddQuad(a1, b1, b2, a2, uvScale)
	b.AddQuad(a2, b2, b3, a3, uvScale)
	b.AddQuad(a3, b3, b0, a0, uvScale)
	// Caps
	b.AddQuad(a3, a2, a1, a0, uvScale)
	b.AddQuad(b0, b1, b2, b3, uvScale)
}

// addPortal appends a recessed architectural doorway portal on the +Z face at zFront.
func mpyrAddFrontPortal(bs *mpyrBuilderSet, zFront, yBase, width, height, depth, uvScale float64, glowing bool) {
	jambW := width * 0.22
	lintelH := height * 0.20
	innerW := width - 2*jambW
	innerH := height - lintelH

	// Stepped threshold apron
	bs.stoneDark.AddBox(0, yBase+height*0.04, zFront+depth*0.65, width*0.64, height*0.04, depth*0.65, uvScale)

	// Flanking stone jambs
	bs.trim.AddBox(-(innerW*0.5 + jambW*0.5), yBase+innerH*0.5, zFront+depth*0.20, jambW*0.5, innerH*0.5, depth*0.55, uvScale)
	bs.trim.AddBox(innerW*0.5+jambW*0.5, yBase+innerH*0.5, zFront+depth*0.20, jambW*0.5, innerH*0.5, depth*0.55, uvScale)

	// Projecting lintel and cornice
	bs.trim.AddBox(0, yBase+innerH+lintelH*0.5, zFront+depth*0.24, width*0.58, lintelH*0.5, depth*0.62, uvScale)
	bs.stoneDark.AddBox(0, yBase+innerH+lintelH+lintelH*0.22, zFront+depth*0.28, width*0.64, lintelH*0.22, depth*0.68, uvScale)

	// Dark recessed interior tomb void
	bs.doorway.AddBox(0, yBase+innerH*0.5, zFront-depth*0.08, innerW*0.5, innerH*0.5, depth*0.24, uvScale)

	// Optional illuminated lintel trim
	if glowing {
		bs.glow.AddBox(0, yBase+innerH+lintelH*0.5, zFront+depth*0.88, width*0.42, lintelH*0.18, depth*0.06, uvScale)
	}
}

// mpyrBuildEgyptian builds a Giza-style 4-sided sandstone pyramid with stepped stone courses,
// golden pyramidion capstone, and recessed front tomb doorway portal.
func mpyrBuildEgyptian(bs *mpyrBuilderSet, opts mpyrResolvedOpts) {
	halfB := opts.base * 0.5
	h := opts.height
	uv := 1.0 / math.Max(opts.base*0.12, 0.5)

	// Broad foundation plinth
	plinthH := h * 0.035
	bs.stoneDark.AddBox(0, plinthH*0.5, 0, halfB*1.03, plinthH*0.5, halfB*1.03, uv)

	bodyY0 := plinthH
	bodyH := h - plinthH
	capFrac := 0.14
	if !opts.capstone {
		capFrac = 0.0
	}
	mainTopY := bodyY0 + bodyH*(1.0-capFrac)

	// Stepped ashlar courses with subtle batter on each course
	courses := max(opts.tiers*2, 10)
	courseH := (mainTopY - bodyY0) / float64(courses)
	for i := 0; i < courses; i++ {
		t0 := float64(i) / float64(courses) * (1.0 - capFrac)
		t1 := float64(i+1) / float64(courses) * (1.0 - capFrac)
		y0 := bodyY0 + float64(i)*courseH
		y1 := y0 + courseH
		botH := halfB * (1.0 - t0)
		topH := halfB * (1.0 - t1)
		// Slight stepped reveal between courses for readable masonry silhouette
		stepTop := topH + (botH-topH)*0.08
		target := &bs.stone
		if i%3 == 0 {
			target = &bs.stoneDark
		}
		target.AddFrustum(0, 0, y0, y1, botH, botH, stepTop, stepTop, uv)
	}

	// Pyramidion capstone (golden/polished accent, or glowing with -lit)
	if opts.capstone {
		capHalf := halfB * capFrac
		// Thin trim collar separating limestone casing from pyramidion
		collarH := bodyH * 0.014
		bs.trim.AddFrustum(0, 0, mainTopY-collarH*0.3, mainTopY+collarH*0.7, capHalf*1.03, capHalf*1.03, capHalf*1.00, capHalf*1.00, uv)
		capBuilder := &bs.accent
		if opts.glow {
			capBuilder = &bs.glow
		}
		capBuilder.addApexPyramid(0, 0, mainTopY+collarH*0.7, h, capHalf, capHalf, uv)
	} else {
		// Smooth stone apex without separate golden capstone
		capHalf := halfB * 0.08
		bs.stone.addApexPyramid(0, 0, mainTopY-bodyH*0.08, h, capHalf, capHalf, uv)
	}

	// Recessed front tomb doorway portal on +Z face
	doorH := math.Min(h*0.24, opts.base*0.18)
	doorW := doorH * 0.85
	doorDepth := opts.base * 0.06
	// Compute Z on pyramid slope at y = plinthH + doorH*0.5
	zAtDoor := halfB * (1.0 - (doorH*0.35)/bodyH)
	mpyrAddFrontPortal(bs, zAtDoor, plinthH, doorW, doorH, doorDepth, uv, opts.glow)

	// Flanking small mortuary offering pylons at the front approach
	pylonX := doorW * 0.95
	pylonZ := halfB*1.01 + doorDepth*0.2
	pylonH := doorH * 0.72
	pylonW := doorW * 0.24
	for _, sign := range []float64{-1, 1} {
		bs.trim.AddFrustum(sign*pylonX, pylonZ, plinthH, plinthH+pylonH, pylonW, pylonW, pylonW*0.72, pylonW*0.72, uv)
		bs.accent.addApexPyramid(sign*pylonX, pylonZ, plinthH+pylonH, plinthH+pylonH+pylonW*0.9, pylonW*0.72, pylonW*0.72, uv)
	}
}

// mpyrAddMayanStaircase appends one grand stepped staircase with flanking balustrades
// climbing from the ground up to the summit platform on one cardinal face (dir = 0:+Z, 1:+X, 2:-Z, 3:-X).
func mpyrAddMayanStaircase(bs *mpyrBuilderSet, dir int, baseHalf, topHalf, y0, y1, stairW, uv float64, glowing bool) {
	angle := float64(dir) * math.Pi * 0.5
	cosA, sinA := math.Cos(angle), math.Sin(angle)

	// Helper to place a box in local face coords (lx along face width, ly vertical, lz outward from center)
	placeBox := func(b *mpyrMeshBuilder, lx, ly, lz, hx, hy, hz float64) {
		wx := lx*cosA + lz*sinA
		wz := -lx*sinA + lz*cosA
		if dir%2 == 0 {
			b.AddBox(wx, ly, wz, hx, hy, hz, uv)
		} else {
			b.AddBox(wx, ly, wz, hz, hy, hx, uv)
		}
	}

	steps := 18
	stepH := (y1 - y0) / float64(steps)
	zStart := baseHalf * 1.07
	zEnd := topHalf * 1.02
	halfW := stairW * 0.5

	// Solid stepped ramp core
	for i := 0; i < steps; i++ {
		frac := float64(i) / float64(steps)
		sy0 := y0 + float64(i)*stepH
		zFront := zStart + (zEnd-zStart)*frac
		zBack := topHalf * 0.85
		zCenter := (zFront + zBack) * 0.5
		zHalf := math.Max((zFront-zBack)*0.5, stepH*0.6)
		// Just under the full rise, so no tread shares the plane of a terrace top.
		placeBox(&bs.stoneDark, 0, sy0+stepH*0.5-0.005, zCenter, halfW, stepH*0.5-0.005, zHalf)
	}

	// Flanking sloped alfarda balustrades
	balW := stairW * 0.14
	balH := (y1 - y0) * 0.08
	for _, side := range []float64{-1, 1} {
		lx := side * (halfW + balW*0.5)
		p0 := [3]float64{lx*cosA + zStart*sinA, y0 + balH*0.5, -lx*sinA + zStart*cosA}
		p1 := [3]float64{lx*cosA + zEnd*sinA, y1 + balH*0.5, -lx*sinA + zEnd*cosA}
		bs.trim.AddOrientedBeam(p0, p1, balW*0.5, balH*0.5, uv)

		// Serpent-head / plinth terminal block at foot of each balustrade
		placeBox(&bs.accent, lx, y0+balH*0.75, zStart+balW*0.55, balW*0.65, balH*0.75, balW*0.75)
		if glowing {
			placeBox(&bs.glow, lx, y0+balH*1.55, zStart+balW*0.55, balW*0.35, balH*0.18, balW*0.35)
		}
	}
}

// mpyrBuildMayan builds a Chichen-Itza style Mesoamerican stepped temple pyramid
// with terraced platforms, 4 balustraded grand staircases, and a summit sanctuary.
func mpyrBuildMayan(bs *mpyrBuilderSet, opts mpyrResolvedOpts) {
	halfB := opts.base * 0.5
	h := opts.height
	tiers := opts.tiers
	uv := 1.0 / math.Max(opts.base*0.12, 0.5)

	templeH := h * 0.22
	platformH := h - templeH
	topHalf := halfB * 0.34
	tierH := platformH / float64(tiers)

	// Stepped terraced platforms with battered talud wall & projecting cornice band
	for i := 0; i < tiers; i++ {
		t0 := float64(i) / float64(tiers)
		t1 := float64(i+1) / float64(tiers)
		y0 := float64(i) * tierH
		y1 := y0 + tierH
		// Terrace footprint shrinks linearly per tier
		tierBot := halfB + (topHalf-halfB)*t0
		tierTop := tierBot - (halfB-topHalf)*(t1-t0)*0.22

		corniceH := tierH * 0.16
		bs.stone.AddFrustum(0, 0, y0, y1-corniceH, tierBot, tierBot, tierTop, tierTop, uv)
		bs.trim.AddFrustum(0, 0, y1-corniceH, y1, tierTop*1.015, tierTop*1.015, tierTop*1.02, tierTop*1.02, uv)
	}

	// 4 grand balustraded staircases climbing all 4 cardinal faces
	stairW := opts.base * 0.22
	for dir := 0; dir < 4; dir++ {
		mpyrAddMayanStaircase(bs, dir, halfB, topHalf, 0, platformH, stairW, uv, opts.glow)
	}

	// Crowned rectangular stone summit temple sanctuary
	sancHX := topHalf * 0.72
	sancHZ := topHalf * 0.72
	sancBaseY := platformH
	wallH := templeH * 0.62
	friezeH := templeH * 0.22
	combH := templeH * 0.16

	// Sanctuary walls
	bs.stone.AddBox(0, sancBaseY+wallH*0.5, 0, sancHX, wallH*0.5, sancHZ, uv)
	// Decorative overhanging frieze & cornice
	bs.trim.AddBox(0, sancBaseY+wallH+friezeH*0.5, 0, sancHX*1.08, friezeH*0.5, sancHZ*1.08, uv)
	bs.accent.AddBox(0, sancBaseY+wallH+friezeH*0.5, 0, sancHX*1.10, friezeH*0.16, sancHZ*1.10, uv)
	// Roof comb / crest
	bs.stoneDark.AddBox(0, sancBaseY+wallH+friezeH+combH*0.5, 0, sancHX*0.82, combH*0.5, sancHZ*0.24, uv)

	// Recessed sanctuary portals on all 4 faces
	doorW := sancHX * 0.62
	doorH := wallH * 0.72
	for dir := 0; dir < 4; dir++ {
		switch dir {
		case 0:
			bs.doorway.AddBox(0, sancBaseY+doorH*0.5, sancHZ+0.02, doorW*0.5, doorH*0.5, 0.08, uv)
		case 1:
			bs.doorway.AddBox(sancHX+0.02, sancBaseY+doorH*0.5, 0, 0.08, doorH*0.5, doorW*0.5, uv)
		case 2:
			bs.doorway.AddBox(0, sancBaseY+doorH*0.5, -(sancHZ + 0.02), doorW*0.5, doorH*0.5, 0.08, uv)
		case 3:
			bs.doorway.AddBox(-(sancHX + 0.02), sancBaseY+doorH*0.5, 0, 0.08, doorH*0.5, doorW*0.5, uv)
		}
	}

	if opts.glow {
		bs.glow.AddBox(0, sancBaseY+wallH+friezeH+combH+0.06, 0, sancHX*0.55, 0.08, sancHZ*0.16, uv)
	}
}

// mpyrBuildZiggurat builds a Mesopotamian/Babylonian wide rectangular mudbrick stepped ziggurat
// with battered buttressed walls, triple converging front ramps/stairs, and a summit shrine.
func mpyrBuildZiggurat(bs *mpyrBuilderSet, opts mpyrResolvedOpts) {
	halfX := opts.base * 0.5
	halfZ := opts.base * 0.39 // Classic rectangular Mesopotamian footprint
	h := opts.height
	tiers := opts.tiers
	uv := 1.0 / math.Max(opts.base*0.12, 0.5)

	shrineH := h * 0.18
	bodyH := h - shrineH
	topHX := halfX * 0.36
	topHZ := halfZ * 0.36
	tierH := bodyH / float64(tiers)

	// Terraced mudbrick tiers with rhythmic vertical buttresses
	for i := 0; i < tiers; i++ {
		t0 := float64(i) / float64(tiers)
		y0 := float64(i) * tierH
		y1 := y0 + tierH
		hx0 := halfX + (topHX-halfX)*t0
		hz0 := halfZ + (topHZ-halfZ)*t0
		hx1 := hx0 * 0.94
		hz1 := hz0 * 0.94

		bs.stone.AddFrustum(0, 0, y0, y1, hx0, hz0, hx1, hz1, uv)
		// Crenelated parapet rim on each terrace
		parapetH := tierH * 0.10
		bs.trim.AddFrustum(0, 0, y1-parapetH, y1+parapetH*0.35, hx1*1.01, hz1*1.01, hx1*1.01, hz1*1.01, uv)

		// Vertical buttress pilasters along front/back and left/right walls
		numButtX := max(5-i/2, 3)
		buttW := hx0 * 0.07
		buttD := hz0 * 0.045
		for k := 0; k < numButtX; k++ {
			frac := float64(k)/float64(numButtX-1)*2.0 - 1.0
			bx := frac * (hx1 * 0.84)
			bs.stoneDark.AddBox(bx, (y0+y1)*0.5, hz1+buttD*0.35, buttW*0.5, tierH*0.48, buttD*0.5, uv)
			bs.stoneDark.AddBox(bx, (y0+y1)*0.5, -(hz1 + buttD*0.35), buttW*0.5, tierH*0.48, buttD*0.5, uv)
		}
		numButtZ := max(4-i/2, 2)
		for k := 0; k < numButtZ; k++ {
			frac := float64(k)/float64(numButtZ-1)*2.0 - 1.0
			bz := frac * (hz1 * 0.82)
			bs.stoneDark.AddBox(hx1+buttD*0.35, (y0+y1)*0.5, bz, buttD*0.5, tierH*0.48, buttW*0.5, uv)
			bs.stoneDark.AddBox(-(hx1 + buttD*0.35), (y0+y1)*0.5, bz, buttD*0.5, tierH*0.48, buttW*0.5, uv)
		}
	}

	// Triple converging front staircases on +Z face (meeting at an elevated landing gateway)
	landingTier := max(tiers/2, 1)
	landingY := float64(landingTier) * tierH
	tLand := float64(landingTier) / float64(tiers)
	landingZ := halfZ + (topHZ-halfZ)*tLand
	stairW := opts.base * 0.12

	// Central axial staircase climbing from ground in front (+Z) up to the landing
	steps := 14
	stepH := landingY / float64(steps)
	zFoot := halfZ * 1.42
	for i := 0; i < steps; i++ {
		frac := float64(i) / float64(steps)
		sy := float64(i) * stepH
		zf := zFoot + (landingZ-zFoot)*frac
		zb := landingZ * 0.85
		bs.stoneDark.AddBox(0, sy+stepH*0.5, (zf+zb)*0.5, stairW*0.5, stepH*0.5, math.Max((zf-zb)*0.5, stepH*0.5), uv)
	}
	// Central staircase parapet walls
	for _, side := range []float64{-1, 1} {
		lx := side * (stairW*0.5 + stairW*0.14)
		bs.trim.AddOrientedBeam([3]float64{lx, stepH, zFoot}, [3]float64{lx, landingY + stepH, landingZ}, stairW*0.12, stepH*1.1, uv)
	}

	// Left and right lateral converging staircases hugging the +Z front wall
	for _, side := range []float64{-1, 1} {
		xOuter := side * halfX * 0.86
		xInner := side * stairW * 0.62
		zWall := halfZ * 1.03
		for i := 0; i < steps; i++ {
			frac := float64(i) / float64(steps)
			sy := float64(i) * stepH
			xc := xOuter + (xInner-xOuter)*frac
			segW := math.Abs(xOuter-xInner)/float64(steps)*0.65 + stairW*0.12
			bs.stoneDark.AddBox(xc, sy+stepH*0.5, zWall, segW, stepH*0.5, stairW*0.42, uv)
		}
		bs.trim.AddOrientedBeam(
			[3]float64{xOuter, stepH, zWall + stairW*0.42},
			[3]float64{xInner, landingY + stepH, zWall + stairW*0.42},
			stairW*0.10, stepH*0.95, uv,
		)
	}

	// Gateway bastion at the triple-stair convergence landing
	gateW := stairW * 1.45
	gateH := tierH * 1.15
	bs.trim.AddBox(0, landingY+gateH*0.5, landingZ+stairW*0.25, gateW*0.5, gateH*0.5, stairW*0.35, uv)
	bs.doorway.AddBox(0, landingY+gateH*0.38, landingZ+stairW*0.58, gateW*0.26, gateH*0.38, stairW*0.08, uv)

	// Upper axial flight from landing to summit shrine
	upperSteps := 10
	upperH := (bodyH - landingY) / float64(upperSteps)
	for i := 0; i < upperSteps; i++ {
		frac := float64(i) / float64(upperSteps)
		sy := landingY + float64(i)*upperH
		zf := landingZ + (topHZ-landingZ)*frac + stairW*0.18
		zb := topHZ * 0.80
		bs.stoneDark.AddBox(0, sy+upperH*0.5, (zf+zb)*0.5, stairW*0.42, upperH*0.5, math.Max((zf-zb)*0.5, upperH*0.5), uv)
	}

	// Glazed-brick summit shrine (Babylonian Ishtar-blue accent trim)
	shHX := topHX * 0.72
	shHZ := topHZ * 0.72
	bs.stone.AddBox(0, bodyH+shrineH*0.42, 0, shHX, shrineH*0.42, shHZ, uv)
	bs.accent.AddBox(0, bodyH+shrineH*0.90, 0, shHX*1.06, shrineH*0.12, shHZ*1.06, uv)
	bs.doorway.AddBox(0, bodyH+shrineH*0.32, shHZ+0.03, shHX*0.34, shrineH*0.32, 0.08, uv)
	if opts.glow {
		bs.glow.AddBox(0, bodyH+shrineH*0.90, shHZ*1.07, shHX*0.65, shrineH*0.08, 0.06, uv)
	}
}

// mpyrBuildRuined builds a weathered ancient sandstone pyramid with partially collapsed
// missing top tiers, irregular chipped blocks driven by seed, scattered rubble, and a recessed crypt entrance.
func mpyrBuildRuined(bs *mpyrBuilderSet, opts mpyrResolvedOpts) {
	rng := mpyrNewRNG(opts.seed)
	halfB := opts.base * 0.5
	h := opts.height
	tiers := opts.tiers
	uv := 1.0 / math.Max(opts.base*0.12, 0.5)

	// Collapsed summit: top ~25-35% of tiers are broken away unevenly
	intactTiers := max(tiers-1, 2)
	tierH := (h * 0.82) / float64(tiers)

	// Build each tier out of discrete weathered stone blocks around the perimeter + core
	for i := 0; i < intactTiers; i++ {
		t0 := float64(i) / float64(tiers)
		y0 := float64(i) * tierH
		curHalf := halfB * (1.0 - t0*0.86)

		// Solid inner rubble core slightly inset so gaps between outer blocks look deep, not hollow
		coreInset := curHalf * 0.86
		coreH := tierH
		if i == intactTiers-1 {
			coreH = tierH * 0.72
		}
		bs.stoneDark.AddFrustum(0, 0, y0, y0+coreH, coreInset, coreInset, coreInset*0.92, coreInset*0.92, uv)

		// Outer perimeter ashlar courses with deterministic wear, chipping, and missing upper corner blocks
		blocksPerSide := max(8-i/2, 4)
		blockSpan := (2.0 * curHalf) / float64(blocksPerSide)
		blockD := math.Max(curHalf*0.18, 0.35)
		missingProb := 0.0
		if i >= intactTiers-2 {
			missingProb = 0.22 + 0.25*float64(i-(intactTiers-2))
		}

		for face := 0; face < 4; face++ {
			for k := 0; k < blocksPerSide; k++ {
				// Leave doorway opening on the +Z front face at ground tiers
				u := -curHalf + (float64(k)+0.5)*blockSpan
				if face == 0 && i < 2 && math.Abs(u) < opts.base*0.12 {
					continue
				}
				if rng.Unit() < missingProb {
					continue
				}
				// Slight organic size/position/tilt jitter
				wScale := rng.RangeF(0.84, 0.98)
				hScale := rng.RangeF(0.82, 1.02)
				if i == intactTiers-1 {
					hScale = rng.RangeF(0.45, 0.95)
				}
				bh := tierH * hScale
				jitterOut := rng.RangeF(-blockD*0.12, blockD*0.10)
				tiltX := rng.RangeF(-0.04, 0.04)
				tiltZ := rng.RangeF(-0.04, 0.04)

				var cx, cz, hx, hz float64
				switch face {
				case 0: // +Z
					cx, cz = u, curHalf-blockD*0.5+jitterOut
					hx, hz = blockSpan*0.5*wScale, blockD*0.5
				case 1: // +X
					cx, cz = curHalf-blockD*0.5+jitterOut, u
					hx, hz = blockD*0.5, blockSpan*0.5*wScale
				case 2: // -Z
					cx, cz = u, -(curHalf - blockD*0.5 + jitterOut)
					hx, hz = blockSpan*0.5*wScale, blockD*0.5
				case 3: // -X
					cx, cz = -(curHalf - blockD*0.5 + jitterOut), u
					hx, hz = blockD*0.5, blockSpan*0.5*wScale
				}
				target := &bs.stone
				if rng.Unit() < 0.28 {
					target = &bs.stoneDark
				} else if rng.Unit() < 0.14 {
					target = &bs.trim
				}
				target.AddRotatedBox(cx, y0+bh*0.5, cz, hx, bh*0.5, hz, tiltX, 0, tiltZ, uv)
			}
		}
	}

	// Jagged broken capstone remnants on top of the ruined summit
	summitY := float64(intactTiers) * tierH
	summitHalf := halfB * (1.0 - float64(intactTiers)/float64(tiers)*0.86)
	for k := 0; k < 5; k++ {
		bx := rng.RangeF(-summitHalf*0.55, summitHalf*0.55)
		bz := rng.RangeF(-summitHalf*0.55, summitHalf*0.55)
		bh := rng.RangeF(tierH*0.35, tierH*0.85)
		bw := rng.RangeF(summitHalf*0.22, summitHalf*0.42)
		bd := rng.RangeF(summitHalf*0.22, summitHalf*0.42)
		bs.stone.AddRotatedBox(bx, summitY+bh*0.4, bz, bw*0.5, bh*0.5, bd*0.5, rng.RangeF(-0.12, 0.12), rng.RangeF(-0.3, 0.3), rng.RangeF(-0.12, 0.12), uv)
	}

	// Scattered fallen rubble blocks around the base (strictly grounded at y >= 0)
	rubbleCount := 14
	for k := 0; k < rubbleCount; k++ {
		angle := rng.RangeF(0, 2*math.Pi)
		// Keep front crypt entrance clear
		if math.Abs(math.Sin(angle)) > 0.7 && math.Cos(angle) > -0.2 && math.Sin(angle) > 0 {
			angle += 0.9
		}
		dist := halfB * rng.RangeF(1.03, 1.24)
		rx := math.Cos(angle) * dist
		rz := math.Sin(angle) * dist
		rw := opts.base * rng.RangeF(0.03, 0.07)
		rh := opts.base * rng.RangeF(0.025, 0.055)
		rd := opts.base * rng.RangeF(0.03, 0.065)
		target := &bs.stone
		if k%3 == 0 {
			target = &bs.stoneDark
		}
		target.AddRotatedBox(rx, rh*0.5, rz, rw*0.5, rh*0.5, rd*0.5, 0, rng.RangeF(0, math.Pi), 0, uv)
	}

	// Dark recessed crypt entrance on +Z face with slightly weathered/tilted lintel
	doorH := math.Min(tierH*1.85, h*0.24)
	doorW := doorH * 0.88
	doorDepth := opts.base * 0.07
	mpyrAddFrontPortal(bs, halfB*0.95, 0, doorW, doorH, doorDepth, uv, opts.glow)
	// Decorative weathered accent emblem above crypt
	bs.accent.AddRotatedBox(0, doorH+doorH*0.14, halfB*0.95+doorDepth*0.65, doorW*0.22, doorH*0.07, doorDepth*0.15, 0, 0, rng.RangeF(-0.08, 0.08), uv)
}

// mpyrBuildScifi builds a futuristic obsidian/titanium alien monolith pyramid with
// segmented armor plating, recessed glowing energy channels up all 4 edges,
// and a levitating illuminated apex capstone.
func mpyrBuildScifi(bs *mpyrBuilderSet, opts mpyrResolvedOpts) {
	halfB := opts.base * 0.5
	h := opts.height
	uv := 1.0 / math.Max(opts.base*0.12, 0.5)

	// Beveled hexagonal/octagonal-feeling dark titanium foundation plinth
	plinthH := h * 0.05
	bs.trim.AddFrustum(0, 0, 0, plinthH, halfB*1.06, halfB*1.06, halfB*1.01, halfB*1.01, uv)

	bodyY0 := plinthH
	levGap := h * 0.055
	capH := h * 0.16
	if !opts.capstone {
		levGap = 0
		capH = 0
	}
	bodyTopY := h - capH - levGap
	bodyH := bodyTopY - bodyY0
	topRatio := (capH + levGap) / (h - plinthH)
	if !opts.capstone {
		topRatio = 0.04
	}
	topHalf := halfB * topRatio

	// Segmented obsidian armor shell with recessed energy seam bands
	bands := 5
	bandH := bodyH / float64(bands)
	seamH := bandH * 0.10
	energyTarget := &bs.accent
	if opts.glow {
		energyTarget = &bs.glow
	}

	for i := 0; i < bands; i++ {
		t0 := float64(i) / float64(bands)
		t1 := float64(i+1) / float64(bands)
		y0 := bodyY0 + float64(i)*bandH
		y1 := y0 + bandH
		h0 := halfB + (topHalf-halfB)*t0
		h1 := halfB + (topHalf-halfB)*t1

		// Main obsidian armor plate
		bs.stone.AddFrustum(0, 0, y0, y1-seamH, h0, h0, h1+(h0-h1)*0.12, h1+(h0-h1)*0.12, uv)
		// Recessed glowing horizontal energy seam
		if i < bands-1 {
			seamBot := h1 + (h0-h1)*0.12
			bs.stoneDark.AddFrustum(0, 0, y1-seamH, y1, seamBot*0.97, seamBot*0.97, h1*0.97, h1*0.97, uv)
			energyTarget.AddFrustum(0, 0, y1-seamH*0.72, y1-seamH*0.28, seamBot*0.995, seamBot*0.995, h1*0.995, h1*0.995, uv)
		}
	}

	// Metallic corner armor ribs + glowing energy channels running up all 4 diagonal edges
	edgeW := opts.base * 0.024
	corners := [][2]float64{{1, 1}, {1, -1}, {-1, -1}, {-1, 1}}
	for _, c := range corners {
		sx, sz := c[0], c[1]
		p0 := [3]float64{sx * halfB * 0.99, bodyY0, sz * halfB * 0.99}
		p1 := [3]float64{sx * topHalf * 0.99, bodyTopY, sz * topHalf * 0.99}
		// Dark titanium channel housing
		bs.trim.AddOrientedBeam(p0, p1, edgeW*1.35, edgeW*0.95, uv)
		// Glowing energy vein proud of the channel center
		p0Glow := [3]float64{sx * halfB * 1.01, bodyY0 + plinthH*0.3, sz * halfB * 1.01}
		p1Glow := [3]float64{sx * topHalf * 1.01, bodyTopY - plinthH*0.2, sz * topHalf * 1.01}
		energyTarget.AddOrientedBeam(p0Glow, p1Glow, edgeW*0.52, edgeW*0.52, uv)
	}

	// Levitating illuminated apex capstone floating above the truncated monolith summit
	if opts.capstone {
		// Recessed emitter socket on truncated summit
		bs.trim.AddFrustum(0, 0, bodyTopY, bodyTopY+levGap*0.18, topHalf*0.86, topHalf*0.86, topHalf*0.70, topHalf*0.70, uv)
		energyTarget.AddBox(0, bodyTopY+levGap*0.20, 0, topHalf*0.42, levGap*0.06, topHalf*0.42, uv)

		// Floating capstone: illuminated underside core + obsidian outer apex shell
		capY0 := bodyTopY + levGap
		capHalf := halfB * (capH / (h - plinthH))
		energyTarget.AddFrustum(0, 0, capY0-levGap*0.18, capY0+capH*0.12, capHalf*0.72, capHalf*0.72, capHalf*0.92, capHalf*0.92, uv)
		bs.stoneDark.addApexPyramid(0, 0, capY0+capH*0.10, h, capHalf, capHalf, uv)
		// Glowing corner veins on the levitating capstone
		for _, c := range corners {
			sx, sz := c[0], c[1]
			cp0 := [3]float64{sx * capHalf * 0.98, capY0 + capH*0.12, sz * capHalf * 0.98}
			cp1 := [3]float64{0, h, 0}
			energyTarget.AddOrientedBeam(cp0, cp1, edgeW*0.36, edgeW*0.36, uv)
		}
	}

	// Sleek recessed sci-fi portal gate on +Z face
	doorH := math.Min(h*0.25, opts.base*0.19)
	doorW := doorH * 0.80
	doorDepth := opts.base * 0.055
	zAtDoor := halfB * (1.0 - (doorH*0.32)/bodyH)
	mpyrAddFrontPortal(bs, zAtDoor, plinthH, doorW, doorH, doorDepth, uv, opts.glow)
}

func mpyrGroundBuilders(builders []*mpyrMeshBuilder) {
	minY := math.Inf(1)
	for _, b := range builders {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-6 {
		return
	}
	shift := float32(-minY)
	for _, b := range builders {
		for i := range b.pos {
			b.pos[i].Y += shift
		}
	}
}

func mpyrComputeTangents(mesh *render3d.Mesh) {
	if n := len(mesh.Positions); n > 0 && len(mesh.Normals) == n && len(mesh.UVs) == n && authorcore.GenerateGLTFAwareTangents(mesh) == nil {
		return
	}
	nVerts := len(mesh.Positions)
	if nVerts == 0 {
		return
	}
	tan1 := make([][3]float64, nVerts)
	tan2 := make([][3]float64, nVerts)

	for i := 0; i+2 < len(mesh.Indices); i += 3 {
		i0, i1, i2 := mesh.Indices[i], mesh.Indices[i+1], mesh.Indices[i+2]
		if int(i0) >= nVerts || int(i1) >= nVerts || int(i2) >= nVerts {
			continue
		}
		p0, p1, p2 := mesh.Positions[i0], mesh.Positions[i1], mesh.Positions[i2]
		u0, u1, u2 := mesh.UVs[i0], mesh.UVs[i1], mesh.UVs[i2]

		x1 := float64(p1.X - p0.X)
		y1 := float64(p1.Y - p0.Y)
		z1 := float64(p1.Z - p0.Z)
		x2 := float64(p2.X - p0.X)
		y2 := float64(p2.Y - p0.Y)
		z2 := float64(p2.Z - p0.Z)

		s1 := float64(u1.X - u0.X)
		t1 := float64(u1.Y - u0.Y)
		s2 := float64(u2.X - u0.X)
		t2 := float64(u2.Y - u0.Y)

		det := s1*t2 - s2*t1
		if math.Abs(det) < 1e-10 {
			continue
		}
		r := 1.0 / det
		sdir := [3]float64{(t2*x1 - t1*x2) * r, (t2*y1 - t1*y2) * r, (t2*z1 - t1*z2) * r}
		tdir := [3]float64{(s1*x2 - s2*x1) * r, (s1*y2 - s2*y1) * r, (s1*z2 - s2*z1) * r}

		for _, vi := range []uint32{i0, i1, i2} {
			tan1[vi][0] += sdir[0]
			tan1[vi][1] += sdir[1]
			tan1[vi][2] += sdir[2]
			tan2[vi][0] += tdir[0]
			tan2[vi][1] += tdir[1]
			tan2[vi][2] += tdir[2]
		}
	}

	tangents := make([]math3d.Vec4, nVerts)
	for i := 0; i < nVerts; i++ {
		n := [3]float64{float64(mesh.Normals[i].X), float64(mesh.Normals[i].Y), float64(mesh.Normals[i].Z)}
		t := tan1[i]
		dot := n[0]*t[0] + n[1]*t[1] + n[2]*t[2]
		ortho := [3]float64{t[0] - n[0]*dot, t[1] - n[1]*dot, t[2] - n[2]*dot}
		if mpyrVecLen(ortho) < 1e-8 {
			ref := [3]float64{1, 0, 0}
			if math.Abs(n[0]) > 0.9 {
				ref = [3]float64{0, 0, 1}
			}
			ortho = mpyrVecCross(n, ref)
		}
		ortho = mpyrVecNorm(ortho)
		c := mpyrVecCross(n, t)
		w := float32(1.0)
		if c[0]*tan2[i][0]+c[1]*tan2[i][1]+c[2]*tan2[i][2] < 0 {
			w = -1.0
		}
		tangents[i] = math3d.Vec4{
			X: float32(ortho[0]),
			Y: float32(ortho[1]),
			Z: float32(ortho[2]),
			W: w,
		}
	}
	mesh.Tangents = tangents
}

// BuildMeshPyramid generates a procedural pyramid monument as a multi-material scenemodel.Built.
func BuildMeshPyramid(opts MeshPyramidOptions) (*scenemodel.Built, MeshPyramidReport, error) {
	norm, err := mpyrResolveOptions(opts)
	if err != nil {
		return nil, MeshPyramidReport{}, err
	}

	var bs mpyrBuilderSet
	switch norm.style {
	case MeshPyramidEgyptian:
		mpyrBuildEgyptian(&bs, norm)
	case MeshPyramidMayan:
		mpyrBuildMayan(&bs, norm)
	case MeshPyramidZiggurat:
		mpyrBuildZiggurat(&bs, norm)
	case MeshPyramidRuined:
		mpyrBuildRuined(&bs, norm)
	case MeshPyramidScifi:
		mpyrBuildScifi(&bs, norm)
	}

	mpyrGroundBuilders(bs.AllBuilders())

	stoneDarkCol := math3d.Vec4{
		X: norm.stoneColor.X * 0.72,
		Y: norm.stoneColor.Y * 0.72,
		Z: norm.stoneColor.Z * 0.72,
		W: 1.0,
	}

	stoneRough := float32(0.88)
	stoneMetal := float32(0.02)
	trimRough := float32(0.76)
	trimMetal := float32(0.08)
	accentRough := float32(0.24)
	accentMetal := float32(0.86)
	if norm.style == MeshPyramidScifi {
		stoneRough = 0.34
		stoneMetal = 0.65
		trimRough = 0.28
		trimMetal = 0.82
	}

	var glowEmissive math3d.Vec3
	if norm.glow {
		glowEmissive = math3d.Vec3{
			X: min(max(norm.accentColor.X*0.92+0.08, 0), 1),
			Y: min(max(norm.accentColor.Y*0.92+0.08, 0), 1),
			Z: min(max(norm.accentColor.Z*0.92+0.08, 0), 1),
		}
	}

	type mpyrSlot struct {
		name      string
		builder   *mpyrMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []mpyrSlot{
		{
			name:      "pyramid_stone",
			builder:   &bs.stone,
			color:     norm.stoneColor,
			roughness: stoneRough,
			metallic:  stoneMetal,
		},
		{
			name:      "pyramid_stone_dark",
			builder:   &bs.stoneDark,
			color:     stoneDarkCol,
			roughness: min(stoneRough+0.05, 0.96),
			metallic:  stoneMetal,
		},
		{
			name:      "pyramid_trim",
			builder:   &bs.trim,
			color:     norm.trimColor,
			roughness: trimRough,
			metallic:  trimMetal,
		},
		{
			name:      "pyramid_accent",
			builder:   &bs.accent,
			color:     norm.accentColor,
			roughness: accentRough,
			metallic:  accentMetal,
		},
		{
			name:      "pyramid_doorway",
			builder:   &bs.doorway,
			color:     math3d.Vec4{X: 0.015, Y: 0.015, Z: 0.018, W: 1.0},
			roughness: 0.95,
			metallic:  0.00,
		},
		{
			name:      "pyramid_glow",
			builder:   &bs.glow,
			color:     norm.accentColor,
			roughness: 0.20,
			metallic:  0.10,
			emissive:  glowEmissive,
		},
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
		if len(sl.builder.pos) == 0 || len(sl.builder.idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.pos,
			Normals:   sl.builder.nrm,
			UVs:       sl.builder.uv,
			Indices:   authorwinding.FaceOutward(sl.builder.pos, sl.builder.nrm, sl.builder.idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		mpyrComputeTangents(&mesh)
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
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
		}

		mat := scenemodel.Material{
			Name:      sl.name,
			BaseColor: sl.color,
			Roughness: sl.roughness,
			Metallic:  sl.metallic,
			Emissive:  sl.emissive,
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
		return nil, MeshPyramidReport{}, fmt.Errorf("author: pyramid style %q produced no geometry", norm.style)
	}

	nodeName := "pyramid_" + string(norm.style)
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshPyramidReport{}, err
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

	report := MeshPyramidReport{
		Style:       norm.style,
		Base:        norm.base,
		Height:      norm.height,
		Tiers:       norm.tiers,
		Capstone:    norm.capstone,
		Glow:        norm.glow,
		StoneColor:  norm.stoneHex,
		TrimColor:   norm.trimHex,
		AccentColor: norm.accentHex,
		Seed:        norm.seed,
		Meshes:      len(parts),
		Materials:   usedMats,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
		HasEmissive: hasEmissive,
	}
	return built, report, nil
}

// WriteMeshPyramidGLB builds a procedural pyramid and writes it as a binary glTF (.glb) file.
func WriteMeshPyramidGLB(outPath string, opts MeshPyramidOptions) (MeshPyramidReport, int, error) {
	built, report, err := BuildMeshPyramid(opts)
	if err != nil {
		return MeshPyramidReport{}, 0, err
	}
	glbBytes, glbRep, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshPyramidReport{}, 0, fmt.Errorf("author: export pyramid GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshPyramidReport{}, 0, err
	}
	if err := mediaexr.WriteFile(outPath, glbBytes); err != nil {
		return MeshPyramidReport{}, 0, err
	}
	report.Meshes = glbRep.Meshes
	return report, len(glbBytes), nil
}
