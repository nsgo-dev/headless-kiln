package authormeshglobe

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MeshFountainStyle identifies one of the 5 procedural architectural fountain styles.
type MeshFountainStyle string

const (
	MeshFountainTiered MeshFountainStyle = "tiered"
	MeshFountainPlaza  MeshFountainStyle = "plaza"
	MeshFountainWall   MeshFountainStyle = "wall"
	MeshFountainZen    MeshFountainStyle = "zen"
	MeshFountainModern MeshFountainStyle = "modern"

	// DefaultMeshFountainStyle is the default fountain style when Style is empty.
	DefaultMeshFountainStyle MeshFountainStyle = MeshFountainTiered
	// DefaultMeshFountainRadius is the default outer basin radius in metres.
	DefaultMeshFountainRadius = 1.6
	// DefaultMeshFountainHeight is the default total fountain height in metres.
	DefaultMeshFountainHeight = 2.2
	// DefaultMeshFountainTiers is the default number of stacked water bowls for tiered/modern styles.
	DefaultMeshFountainTiers = 2
	// DefaultMeshFountainSegments is the default radial segment count for lathed basins and bowls.
	DefaultMeshFountainSegments = 20
	// DefaultMeshFountainSeed is the default deterministic RNG seed.
	DefaultMeshFountainSeed int64 = 1

	// DefaultMeshFountainStoneColor is the default hex albedo for carved stone or concrete.
	DefaultMeshFountainStoneColor = "#9b968c"
	// DefaultMeshFountainWaterColor is the default hex albedo for glossy translucent water.
	DefaultMeshFountainWaterColor = "#2b7ca8"
	// DefaultMeshFountainAccentColor is the default hex albedo for bronze, metal trim, or bamboo accents.
	DefaultMeshFountainAccentColor = "#5e6a52"
)

// MeshFountainStyles returns all 5 supported fountain styles in canonical order.
func MeshFountainStyles() []MeshFountainStyle {
	return []MeshFountainStyle{
		MeshFountainTiered,
		MeshFountainPlaza,
		MeshFountainWall,
		MeshFountainZen,
		MeshFountainModern,
	}
}

// MeshFountainStyleNames returns the canonical string names of all supported fountain styles.
func MeshFountainStyleNames() []string {
	styles := MeshFountainStyles()
	out := make([]string, len(styles))
	for i, s := range styles {
		out[i] = string(s)
	}
	return out
}

// MeshFountainOptions configures procedural architectural fountain generation.
type MeshFountainOptions struct {
	Style       MeshFountainStyle `json:"style,omitempty"`
	Radius      float64           `json:"radius,omitempty"`
	Height      float64           `json:"height,omitempty"`
	Tiers       int               `json:"tiers,omitempty"`
	Segments    int               `json:"segments,omitempty"`
	Water       *bool             `json:"water,omitempty"`
	StoneColor  string            `json:"stoneColor,omitempty"`
	WaterColor  string            `json:"waterColor,omitempty"`
	AccentColor string            `json:"accentColor,omitempty"`
	Seed        int64             `json:"seed,omitempty"`
}

// MeshFountainReport summarizes a generated procedural fountain asset.
type MeshFountainReport struct {
	Style       MeshFountainStyle `json:"style"`
	Radius      float64           `json:"radius"`
	Height      float64           `json:"height"`
	Tiers       int               `json:"tiers"`
	Segments    int               `json:"segments"`
	Water       bool              `json:"water"`
	StoneColor  string            `json:"stoneColor"`
	WaterColor  string            `json:"waterColor"`
	AccentColor string            `json:"accentColor"`
	Seed        int64             `json:"seed"`
	File        string            `json:"file,omitempty"`
	Bytes       int               `json:"bytes,omitempty"`
	Meshes      int               `json:"meshes"`
	Vertices    int               `json:"vertices"`
	Triangles   int               `json:"triangles"`
	Materials   []string          `json:"materials"`
	Bounds      scenecore4.Box    `json:"bounds"`
	HasUVs      bool              `json:"hasUVs"`
	HasTangents bool              `json:"hasTangents"`
}

type mfntResolvedOpts struct {
	style       MeshFountainStyle
	radius      float64
	height      float64
	tiers       int
	segments    int
	water       bool
	stoneHex    string
	waterHex    string
	accentHex   string
	stoneColor  math3d.Vec4
	waterColor  math3d.Vec4
	accentColor math3d.Vec4
	seed        int64
}

func mfntIsPosFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0
}

func mfntSrgbToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mfntParseHexColor(raw string, alpha float32) (math3d.Vec4, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return math3d.Vec4{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return math3d.Vec4{}, "", fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	lin := math3d.Vec4{
		X: float32(mfntSrgbToLinear(r)),
		Y: float32(mfntSrgbToLinear(g)),
		Z: float32(mfntSrgbToLinear(b)),
		W: alpha,
	}
	return lin, "#" + strings.ToLower(s), nil
}

func mfntResolveOptions(opts MeshFountainOptions) (mfntResolvedOpts, error) {
	style := MeshFountainStyle(strings.ToLower(strings.TrimSpace(string(opts.Style))))
	if style == "" {
		style = DefaultMeshFountainStyle
	}
	switch style {
	case MeshFountainTiered, MeshFountainPlaza, MeshFountainWall, MeshFountainZen, MeshFountainModern:
	default:
		return mfntResolvedOpts{}, fmt.Errorf("author: unsupported fountain style %q (want one of: %s)", opts.Style, strings.Join(MeshFountainStyleNames(), ", "))
	}

	radius := opts.Radius
	if radius == 0 {
		radius = DefaultMeshFountainRadius
	} else if !mfntIsPosFinite(radius) {
		return mfntResolvedOpts{}, fmt.Errorf("author: fountain radius must be positive, got %v", opts.Radius)
	}

	height := opts.Height
	if height == 0 {
		height = DefaultMeshFountainHeight
	} else if !mfntIsPosFinite(height) {
		return mfntResolvedOpts{}, fmt.Errorf("author: fountain height must be positive, got %v", opts.Height)
	}

	tiers := opts.Tiers
	if tiers == 0 {
		tiers = DefaultMeshFountainTiers
	}
	if tiers < 1 || tiers > 4 {
		return mfntResolvedOpts{}, fmt.Errorf("author: fountain tiers must be in [1, 4], got %d", opts.Tiers)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = DefaultMeshFountainSegments
	}
	if segments < 6 || segments > 128 {
		return mfntResolvedOpts{}, fmt.Errorf("author: fountain segments must be in [6, 128], got %d", opts.Segments)
	}

	water := true
	if opts.Water != nil {
		water = *opts.Water
	}

	stoneRaw := strings.TrimSpace(opts.StoneColor)
	if stoneRaw == "" {
		stoneRaw = DefaultMeshFountainStoneColor
	}
	stoneCol, stoneHex, err := mfntParseHexColor(stoneRaw, 1.0)
	if err != nil {
		return mfntResolvedOpts{}, diag.Usagef("-stone-color: %v", err)
	}

	waterRaw := strings.TrimSpace(opts.WaterColor)
	if waterRaw == "" {
		waterRaw = DefaultMeshFountainWaterColor
	}
	waterCol, waterHex, err := mfntParseHexColor(waterRaw, 0.72)
	if err != nil {
		return mfntResolvedOpts{}, diag.Usagef("-water-color: %v", err)
	}

	accentRaw := strings.TrimSpace(opts.AccentColor)
	if accentRaw == "" {
		accentRaw = DefaultMeshFountainAccentColor
	}
	accentCol, accentHex, err := mfntParseHexColor(accentRaw, 1.0)
	if err != nil {
		return mfntResolvedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultMeshFountainSeed
	}

	return mfntResolvedOpts{
		style:       style,
		radius:      radius,
		height:      height,
		tiers:       tiers,
		segments:    segments,
		water:       water,
		stoneHex:    stoneHex,
		waterHex:    waterHex,
		accentHex:   accentHex,
		stoneColor:  stoneCol,
		waterColor:  waterCol,
		accentColor: accentCol,
		seed:        seed,
	}, nil
}

// mfntRNG is a deterministic xorshift64* PRNG for subtle architectural variation.
type mfntRNG struct {
	state uint64
}

func mfntNewRNG(seed int64) *mfntRNG {
	s := uint64(seed) ^ 0x464f554e5441494e
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	r := &mfntRNG{state: s}
	r.NextU64()
	r.NextU64()
	return r
}

func (r *mfntRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mfntRNG) Unit() float64 {
	return float64(r.NextU64()>>11) / float64(uint64(1)<<53)
}

func (r *mfntRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Unit()*(hi-lo)
}

// mfntMeshBuilder accumulates indexed triangle geometry for a single PBR material slot.
type mfntMeshBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

type mfntBuilderSet struct {
	stone  mfntMeshBuilder
	accent mfntMeshBuilder
	water  mfntMeshBuilder
}

func (bs *mfntBuilderSet) AllBuilders() []*mfntMeshBuilder {
	return []*mfntMeshBuilder{&bs.stone, &bs.accent, &bs.water}
}

func mfntVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mfntVecSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mfntVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mfntVecDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mfntVecCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mfntVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mfntVecNorm(a [3]float64) [3]float64 {
	l := mfntVecLen(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mfntToVec3(a [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func (b *mfntMeshBuilder) AddVertex(p, n [3]float64, u, v float64) uint32 {
	idx := uint32(len(b.pos))
	b.pos = append(b.pos, mfntToVec3(p))
	b.nrm = append(b.nrm, mfntToVec3(mfntVecNorm(n)))
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (b *mfntMeshBuilder) AddTriFlat(a, c, d [3]float64, uvScale float64) {
	e1 := mfntVecSub(c, a)
	e2 := mfntVecSub(d, a)
	n := mfntVecCross(e1, e2)
	if mfntVecLen(n) < 1e-12 {
		return
	}
	n = mfntVecNorm(n)
	ax, ay, az := math.Abs(n[0]), math.Abs(n[1]), math.Abs(n[2])
	proj := func(p [3]float64) (float64, float64) {
		if ay >= ax && ay >= az {
			return p[0] * uvScale, p[2] * uvScale
		}
		if ax >= az {
			return p[2] * uvScale, p[1] * uvScale
		}
		return p[0] * uvScale, p[1] * uvScale
	}
	u0, v0 := proj(a)
	u1, v1 := proj(c)
	u2, v2 := proj(d)
	i0 := b.AddVertex(a, n, u0, v0)
	i1 := b.AddVertex(c, n, u1, v1)
	i2 := b.AddVertex(d, n, u2, v2)
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *mfntMeshBuilder) AddQuadFlat(a, c, d, e [3]float64, uvScale float64) {
	b.AddTriFlat(a, c, d, uvScale)
	b.AddTriFlat(a, d, e, uvScale)
}

// addBox appends an axis-aligned box with outward unit normals and planar UVs.
func (b *mfntMeshBuilder) AddBox(x0, y0, z0, x1, y1, z1 float64) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	if x1-x0 < 1e-7 || y1-y0 < 1e-7 || z1-z0 < 1e-7 {
		return
	}
	p000 := [3]float64{x0, y0, z0}
	p100 := [3]float64{x1, y0, z0}
	p110 := [3]float64{x1, y1, z0}
	p010 := [3]float64{x0, y1, z0}
	p001 := [3]float64{x0, y0, z1}
	p101 := [3]float64{x1, y0, z1}
	p111 := [3]float64{x1, y1, z1}
	p011 := [3]float64{x0, y1, z1}

	b.AddQuadFlat(p001, p101, p111, p011, 1.0) // +Z
	b.AddQuadFlat(p100, p000, p010, p110, 1.0) // -Z
	b.AddQuadFlat(p101, p100, p110, p111, 1.0) // +X
	b.AddQuadFlat(p000, p001, p011, p010, 1.0) // -X
	b.AddQuadFlat(p011, p111, p110, p010, 1.0) // +Y
	b.AddQuadFlat(p000, p100, p101, p001, 1.0) // -Y
}

// addFrustumBox appends a vertically tapered box (useful for plinths and obelisks).
func (b *mfntMeshBuilder) AddFrustumBox(x0, y0, z0, x1, y1, z1, topScaleX, topScaleZ float64) {
	cx := (x0 + x1) * 0.5
	cz := (z0 + z1) * 0.5
	hx := (x1 - x0) * 0.5
	hz := (z1 - z0) * 0.5
	tx := hx * topScaleX
	tz := hz * topScaleZ

	p000 := [3]float64{cx - hx, y0, cz - hz}
	p100 := [3]float64{cx + hx, y0, cz - hz}
	p101 := [3]float64{cx + hx, y0, cz + hz}
	p001 := [3]float64{cx - hx, y0, cz + hz}

	p010 := [3]float64{cx - tx, y1, cz - tz}
	p110 := [3]float64{cx + tx, y1, cz - tz}
	p111 := [3]float64{cx + tx, y1, cz + tz}
	p011 := [3]float64{cx - tx, y1, cz + tz}

	b.AddQuadFlat(p001, p101, p111, p011, 1.0)
	b.AddQuadFlat(p100, p000, p010, p110, 1.0)
	b.AddQuadFlat(p101, p100, p110, p111, 1.0)
	b.AddQuadFlat(p000, p001, p011, p010, 1.0)
	if tx > 1e-6 && tz > 1e-6 {
		b.AddQuadFlat(p011, p111, p110, p010, 1.0)
	}
	b.AddQuadFlat(p000, p100, p101, p001, 1.0)
}

// addCylinder appends a vertical cylinder/frustum with outward unit normals and clean cylindrical UVs.
func (b *mfntMeshBuilder) AddCylinder(cx, y0, cz, rBot, rTop, h float64, segs int, capBot, capTop bool) {
	if h <= 1e-7 || segs < 3 {
		return
	}
	y1 := y0 + h
	dr := rBot - rTop
	slopeLen := math.Hypot(h, dr)
	ny := dr / slopeLen
	nr := h / slopeLen

	for i := range segs {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := [3]float64{cx + rBot*c0, y0, cz + rBot*s0}
		p10 := [3]float64{cx + rBot*c1, y0, cz + rBot*s1}
		p11 := [3]float64{cx + rTop*c1, y1, cz + rTop*s1}
		p01 := [3]float64{cx + rTop*c0, y1, cz + rTop*s0}

		n0 := [3]float64{nr * c0, ny, nr * s0}
		n1 := [3]float64{nr * c1, ny, nr * s1}

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		i00 := b.AddVertex(p00, n0, u0, 0)
		i10 := b.AddVertex(p10, n1, u1, 0)
		i11 := b.AddVertex(p11, n1, u1, h)
		i01 := b.AddVertex(p01, n0, u0, h)
		// CCW outward when viewed from outside (+radial): (p00, p01, p11) and (p00, p11, p10)
		b.idx = append(b.idx, i00, i01, i11, i00, i11, i10)

		if capTop && rTop > 1e-6 {
			ct := [3]float64{cx, y1, cz}
			ic := b.AddVertex(ct, [3]float64{0, 1, 0}, 0.5, 0.5)
			ia := b.AddVertex(p01, [3]float64{0, 1, 0}, 0.5+0.5*c0, 0.5+0.5*s0)
			ib := b.AddVertex(p11, [3]float64{0, 1, 0}, 0.5+0.5*c1, 0.5+0.5*s1)
			b.idx = append(b.idx, ic, ib, ia)
		}
		if capBot && rBot > 1e-6 {
			cb := [3]float64{cx, y0, cz}
			ic := b.AddVertex(cb, [3]float64{0, -1, 0}, 0.5, 0.5)
			ia := b.AddVertex(p00, [3]float64{0, -1, 0}, 0.5+0.5*c0, 0.5+0.5*s0)
			ib := b.AddVertex(p10, [3]float64{0, -1, 0}, 0.5+0.5*c1, 0.5+0.5*s1)
			b.idx = append(b.idx, ic, ia, ib)
		}
	}
}

// addLathe revolves a 2D (radius, y) profile around the Y axis centered at (cx, cz).
// Profile points should run bottom-to-top on the exterior, then optionally wrap over a rim
// and down the interior cavity so outward normals point away from the solid wall.
func (b *mfntMeshBuilder) AddLathe(
	cx, cz float64,
	profile [][2]float64,
	segs int,
	fluteAmp float64,
	fluteFreq int,
	angleStart, angleEnd float64,
	wobbleAmp, wobblePhase float64,
) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	span := angleEnd - angleStart
	if math.Abs(span) < 1e-6 {
		return
	}
	fullCircle := math.Abs(math.Abs(span)-2.0*math.Pi) < 1e-4

	// Compute cumulative arc length along the profile for clean V coordinates.
	vCoords := make([]float64, len(profile))
	for j := 1; j < len(profile); j++ {
		dr := profile[j][0] - profile[j-1][0]
		dy := profile[j][1] - profile[j-1][1]
		vCoords[j] = vCoords[j-1] + math.Hypot(dr, dy)
	}

	evalRadius := func(r, theta float64) float64 {
		out := r
		if fluteAmp != 0 && fluteFreq > 0 && r > 1e-4 {
			out += fluteAmp * math.Sin(float64(fluteFreq)*theta)
		}
		if wobbleAmp != 0 && r > 1e-4 {
			out += wobbleAmp * math.Sin(3.0*theta+wobblePhase)
		}
		if out < 0 {
			out = 0
		}
		return out
	}

	for j := 0; j < len(profile)-1; j++ {
		r0, y0 := profile[j][0], profile[j][1]
		r1, y1 := profile[j+1][0], profile[j+1][1]
		dr := r1 - r0
		dy := y1 - y0
		segLen := math.Hypot(dr, dy)
		if segLen < 1e-8 {
			continue
		}
		// Outward 2D normal for a profile going upward along exterior (dy > 0 => nr > 0).
		// When going inward across a rim (dr < 0, dy = 0) => ny > 0 (+Y).
		// When going downward inside a cavity (dy < 0) => nr < 0 (pointing inward into cavity).
		nr := dy / segLen
		ny := -dr / segLen

		for i := range segs {
			t0 := float64(i) / float64(segs)
			t1 := float64(i+1) / float64(segs)
			a0 := angleStart + t0*span
			a1 := angleStart + t1*span
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			rr00 := evalRadius(r0, a0)
			rr10 := evalRadius(r0, a1)
			rr01 := evalRadius(r1, a0)
			rr11 := evalRadius(r1, a1)

			p00 := [3]float64{cx + rr00*c0, y0, cz + rr00*s0}
			p10 := [3]float64{cx + rr10*c1, y0, cz + rr10*s1}
			p11 := [3]float64{cx + rr11*c1, y1, cz + rr11*s1}
			p01 := [3]float64{cx + rr01*c0, y1, cz + rr01*s0}

			n0 := mfntVecNorm([3]float64{nr * c0, ny, nr * s0})
			n1 := mfntVecNorm([3]float64{nr * c1, ny, nr * s1})

			i00 := b.AddVertex(p00, n0, t0, vCoords[j])
			i10 := b.AddVertex(p10, n1, t1, vCoords[j])
			i11 := b.AddVertex(p11, n1, t1, vCoords[j+1])
			i01 := b.AddVertex(p01, n0, t0, vCoords[j+1])

			if rr00 > 1e-6 || rr10 > 1e-6 {
				b.idx = append(b.idx, i00, i01, i11)
			}
			if rr01 > 1e-6 || rr11 > 1e-6 {
				b.idx = append(b.idx, i00, i11, i10)
			}
		}
	}

	// Cap partial-revolution end planes so semi-circular wall basins are watertight.
	if !fullCircle && len(profile) >= 3 {
		for _, isEnd := range []bool{false, true} {
			ang := angleStart
			if isEnd {
				ang = angleEnd
			}
			ca, sa := math.Cos(ang), math.Sin(ang)
			// Compute centroid of profile in (r, y) for fan triangulation.
			var cr, cy float64
			for _, pt := range profile {
				cr += pt[0]
				cy += pt[1]
			}
			cr /= float64(len(profile))
			cy /= float64(len(profile))
			center := [3]float64{cx + cr*ca, cy, cz + cr*sa}
			for j := 0; j < len(profile)-1; j++ {
				pA := [3]float64{cx + profile[j][0]*ca, profile[j][1], cz + profile[j][0]*sa}
				pB := [3]float64{cx + profile[j+1][0]*ca, profile[j+1][1], cz + profile[j+1][0]*sa}
				if !isEnd {
					b.AddTriFlat(center, pB, pA, 1.0)
				} else {
					b.AddTriFlat(center, pA, pB, 1.0)
				}
			}
		}
	}
}

// addTubeBetween appends a cylindrical tube connecting p0 to p1.
func (b *mfntMeshBuilder) AddTubeBetween(p0, p1 [3]float64, r0, r1 float64, segs int, capEnds bool) {
	axis := mfntVecSub(p1, p0)
	length := mfntVecLen(axis)
	if length < 1e-7 || segs < 3 {
		return
	}
	dir := mfntVecScale(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mfntVecDot(dir, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mfntVecNorm(mfntVecCross(ref, dir))
	vAxis := mfntVecNorm(mfntVecCross(dir, uAxis))

	for i := range segs {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		d0 := mfntVecAdd(mfntVecScale(uAxis, c0), mfntVecScale(vAxis, s0))
		d1 := mfntVecAdd(mfntVecScale(uAxis, c1), mfntVecScale(vAxis, s1))

		q00 := mfntVecAdd(p0, mfntVecScale(d0, r0))
		q10 := mfntVecAdd(p0, mfntVecScale(d1, r0))
		q11 := mfntVecAdd(p1, mfntVecScale(d1, r1))
		q01 := mfntVecAdd(p1, mfntVecScale(d0, r1))

		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		i00 := b.AddVertex(q00, d0, u0, 0)
		i10 := b.AddVertex(q10, d1, u1, 0)
		i11 := b.AddVertex(q11, d1, u1, length)
		i01 := b.AddVertex(q01, d0, u0, length)
		b.idx = append(b.idx, i00, i10, i11, i00, i11, i01)

		if capEnds {
			if r0 > 1e-6 {
				negDir := mfntVecScale(dir, -1)
				ic := b.AddVertex(p0, negDir, 0.5, 0.5)
				ia := b.AddVertex(q00, negDir, 0.5+0.5*c0, 0.5+0.5*s0)
				ib := b.AddVertex(q10, negDir, 0.5+0.5*c1, 0.5+0.5*s1)
				b.idx = append(b.idx, ic, ib, ia)
			}
			if r1 > 1e-6 {
				ic := b.AddVertex(p1, dir, 0.5, 0.5)
				ia := b.AddVertex(q01, dir, 0.5+0.5*c0, 0.5+0.5*s0)
				ib := b.AddVertex(q11, dir, 0.5+0.5*c1, 0.5+0.5*s1)
				b.idx = append(b.idx, ic, ia, ib)
			}
		}
	}
}

// addEllipsoid appends a smooth UV-sphere/ellipsoid with outward unit normals.
func (b *mfntMeshBuilder) AddEllipsoid(center [3]float64, rx, ry, rz float64, rings, segs int) {
	if rings < 3 || segs < 4 || rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 {
		return
	}
	baseIdx := uint32(len(b.pos))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := [3]float64{
				center[0] + rx*nx,
				center[1] + ry*ny,
				center[2] + rz*nz,
			}
			n := mfntVecNorm([3]float64{nx / rx, ny / ry, nz / rz})
			b.AddVertex(p, n, u, v)
		}
	}
	stride := uint32(segs + 1)
	for r := range rings {
		for s := range segs {
			i00 := baseIdx + uint32(r)*stride + uint32(s)
			i10 := i00 + 1
			i01 := i00 + stride
			i11 := i01 + 1
			if r > 0 {
				b.idx = append(b.idx, i00, i10, i01)
			}
			if r < rings-1 {
				b.idx = append(b.idx, i10, i11, i01)
			}
		}
	}
}

// addWaterDisk appends a circular (or partial-arc) rippling water pool surface facing +Y.
func (b *mfntMeshBuilder) addWaterDisk(cx, y, cz, rOuter float64, segs, rings int, rippleAmp, phase, angleStart, angleEnd float64) {
	if rOuter <= 1e-6 || segs < 3 || rings < 1 {
		return
	}
	span := angleEnd - angleStart
	for ring := range rings {
		t0 := float64(ring) / float64(rings)
		t1 := float64(ring+1) / float64(rings)
		r0 := rOuter * t0
		r1 := rOuter * t1
		y0 := y + rippleAmp*math.Sin(t0*math.Pi*4.0+phase)*(1.0-t0*0.6)
		y1 := y + rippleAmp*math.Sin(t1*math.Pi*4.0+phase)*(1.0-t1*0.6)
		for i := range segs {
			a0 := angleStart + float64(i)*span/float64(segs)
			a1 := angleStart + float64(i+1)*span/float64(segs)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			p00 := [3]float64{cx + r0*c0, y0, cz + r0*s0}
			p10 := [3]float64{cx + r0*c1, y0, cz + r0*s1}
			p11 := [3]float64{cx + r1*c1, y1, cz + r1*s1}
			p01 := [3]float64{cx + r1*c0, y1, cz + r1*s0}

			nUp := [3]float64{0, 1, 0}
			if ring == 0 {
				ic := b.AddVertex([3]float64{cx, y0, cz}, nUp, 0.5, 0.5)
				ia := b.AddVertex(p01, nUp, 0.5+0.5*t1*c0, 0.5+0.5*t1*s0)
				ib := b.AddVertex(p11, nUp, 0.5+0.5*t1*c1, 0.5+0.5*t1*s1)
				b.idx = append(b.idx, ic, ib, ia)
			} else {
				i00 := b.AddVertex(p00, nUp, 0.5+0.5*t0*c0, 0.5+0.5*t0*s0)
				i10 := b.AddVertex(p10, nUp, 0.5+0.5*t0*c1, 0.5+0.5*t0*s1)
				i11 := b.AddVertex(p11, nUp, 0.5+0.5*t1*c1, 0.5+0.5*t1*s1)
				i01 := b.AddVertex(p01, nUp, 0.5+0.5*t1*c0, 0.5+0.5*t1*s0)
				b.idx = append(b.idx, i00, i11, i01, i00, i10, i11)
			}
		}
	}
}

// addWaterRect appends a subdivided rectangular water surface facing +Y with gentle wave ripples.
func (b *mfntMeshBuilder) addWaterRect(x0, x1, y, z0, z1 float64, nx, nz int, rippleAmp, phase float64) {
	if x1 <= x0 || z1 <= z0 || nx < 1 || nz < 1 {
		return
	}
	baseIdx := uint32(len(b.pos))
	for iz := 0; iz <= nz; iz++ {
		vz := float64(iz) / float64(nz)
		z := z0 + vz*(z1-z0)
		for ix := 0; ix <= nx; ix++ {
			ux := float64(ix) / float64(nx)
			x := x0 + ux*(x1-x0)
			wy := y + rippleAmp*math.Sin(ux*math.Pi*3.0+vz*math.Pi*2.0+phase)
			b.AddVertex([3]float64{x, wy, z}, [3]float64{0, 1, 0}, ux, vz)
		}
	}
	stride := uint32(nx + 1)
	for iz := range nz {
		for ix := range nx {
			i00 := baseIdx + uint32(iz)*stride + uint32(ix)
			i10 := i00 + 1
			i01 := i00 + stride
			i11 := i01 + 1
			b.idx = append(b.idx, i00, i01, i11, i00, i11, i10)
		}
	}
}

// addWaterArc appends a parabolic arching water stream tube from p0 to p1.
func (b *mfntMeshBuilder) addWaterArc(p0, p1 [3]float64, peakLift, radius float64, steps, radialSegs int) {
	if steps < 2 || radialSegs < 4 || radius <= 1e-6 {
		return
	}
	pts := make([][3]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		x := p0[0] + (p1[0]-p0[0])*t
		z := p0[2] + (p1[2]-p0[2])*t
		y := p0[1] + (p1[1]-p0[1])*t + 4.0*peakLift*t*(1.0-t)
		pts[i] = [3]float64{x, y, z}
	}
	for i := range steps {
		rA := radius * (1.0 - 0.15*float64(i)/float64(steps))
		rB := radius * (1.0 - 0.15*float64(i+1)/float64(steps))
		b.AddTubeBetween(pts[i], pts[i+1], rA, rB, radialSegs, false)
	}
}

func (b *mfntMeshBuilder) ShiftY(dy float64) {
	if dy == 0 {
		return
	}
	fdy := float32(dy)
	for i := range b.pos {
		b.pos[i].Y += fdy
	}
}

func mfntSetBoundsY(bs *mfntBuilderSet) (float64, float64) {
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range bs.AllBuilders() {
		for _, p := range b.pos {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	return minY, maxY
}

// mfntComputeTangents populates unit-length glTF-convention tangents on m.
func mfntComputeTangents(m *render3d.Mesh) {
	if n := len(m.Positions); n > 0 && len(m.Normals) == n && len(m.UVs) == n && authorcore.GenerateGLTFAwareTangents(m) == nil {
		return
	}
	n := len(m.Positions)
	if n == 0 || len(m.UVs) != n || len(m.Normals) != n {
		return
	}
	tan1 := make([][3]float64, n)
	tan2 := make([][3]float64, n)

	for i := 0; i+2 < len(m.Indices); i += 3 {
		i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
		uv0, uv1, uv2 := m.UVs[i0], m.UVs[i1], m.UVs[i2]

		x1, y1, z1 := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
		x2, y2, z2 := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
		s1, t1 := float64(uv1.X-uv0.X), float64(uv1.Y-uv0.Y)
		s2, t2 := float64(uv2.X-uv0.X), float64(uv2.Y-uv0.Y)

		det := s1*t2 - s2*t1
		if math.Abs(det) < 1e-12 {
			continue
		}
		r := 1.0 / det
		sdir := [3]float64{(t2*x1 - t1*x2) * r, (t2*y1 - t1*y2) * r, (t2*z1 - t1*z2) * r}
		tdir := [3]float64{(s1*x2 - s2*x1) * r, (s1*y2 - s2*y1) * r, (s1*z2 - s2*z1) * r}

		for _, vi := range []uint32{i0, i1, i2} {
			tan1[vi] = mfntVecAdd(tan1[vi], sdir)
			tan2[vi] = mfntVecAdd(tan2[vi], tdir)
		}
	}

	m.Tangents = make([]math3d.Vec4, n)
	for i := range n {
		nrm := mfntVecNorm([3]float64{float64(m.Normals[i].X), float64(m.Normals[i].Y), float64(m.Normals[i].Z)})
		t := tan1[i]
		t = mfntVecSub(t, mfntVecScale(nrm, mfntVecDot(nrm, t)))
		if mfntVecLen(t) < 1e-8 {
			ref := [3]float64{1, 0, 0}
			if math.Abs(mfntVecDot(nrm, ref)) > 0.9 {
				ref = [3]float64{0, 0, 1}
			}
			t = mfntVecNorm(mfntVecCross(ref, nrm))
			m.Tangents[i] = math3d.Vec4{X: float32(t[0]), Y: float32(t[1]), Z: float32(t[2]), W: 1}
			continue
		}
		t = mfntVecNorm(t)
		w := float32(1)
		if mfntVecDot(mfntVecCross(nrm, t), tan2[i]) < 0 {
			w = -1
		}
		m.Tangents[i] = math3d.Vec4{X: float32(t[0]), Y: float32(t[1]), Z: float32(t[2]), W: w}
	}
}

// -----------------------------------------------------------------------------
// Style 1: tiered — Classic European town-square stacked-bowl stone fountain
// -----------------------------------------------------------------------------

func mfntBuildTiered(bs *mfntBuilderSet, opts mfntResolvedOpts, rng *mfntRNG) {
	R := opts.radius
	H := opts.height
	segs := opts.segments
	tiers := opts.tiers
	phase := rng.RangeF(0, 2.0*math.Pi)

	stepH := H * 0.06
	basinH := H * 0.24
	wallT := R * 0.11
	innerR := R - wallT
	poolFloorY := stepH + 0.04*H
	basinTopY := stepH + basinH
	waterY := basinTopY - 0.045*H

	// Stepped outer stone basin with rolled coping rim and hollow water cavity.
	basinProfile := [][2]float64{
		{0.0, 0.0},
		{R * 1.06, 0.0},
		{R * 1.06, stepH},
		{R * 0.98, stepH},
		{R * 0.96, stepH + basinH*0.20},
		{R * 1.00, basinTopY - basinH*0.18},
		{R * 1.04, basinTopY - basinH*0.06},
		{R * 1.02, basinTopY},
		{innerR + wallT*0.15, basinTopY},
		{innerR, basinTopY - basinH*0.08},
		{innerR, poolFloorY},
		{0.0, poolFloorY},
	}
	bs.stone.AddLathe(0, 0, basinProfile, segs, 0, 0, 0, 2.0*math.Pi, 0, 0)

	// Decorative bronze/accent band around outer basin waist.
	bs.accent.AddCylinder(0, stepH+basinH*0.44, 0, R*0.995, R*0.995, basinH*0.10, segs, false, false)

	// Central fluted stone pedestal rising through the stacked tiers.
	finialBaseY := H * 0.88
	pedR := R * 0.22
	pedProfile := [][2]float64{
		{pedR * 1.35, poolFloorY},
		{pedR * 1.25, poolFloorY + H*0.06},
		{pedR * 0.92, poolFloorY + H*0.14},
		{pedR * 0.82, finialBaseY * 0.62},
		{pedR * 0.64, finialBaseY},
		{0.0, finialBaseY},
	}
	bs.stone.AddLathe(0, 0, pedProfile, segs, pedR*0.045, max(8, segs/2), 0, 2.0*math.Pi, 0, 0)

	// Stacked carved fluted stone bowls (1..4 tiers).
	bowlZoneBot := basinTopY + H*0.12
	bowlZoneTop := finialBaseY - H*0.04
	prevWaterY := waterY
	prevBowlR := innerR * 0.72
	for t := range tiers {
		frac := 0.5
		if tiers > 1 {
			frac = float64(t) / float64(tiers-1)
		}
		bowlY := bowlZoneBot + frac*(bowlZoneTop-bowlZoneBot)*0.82
		bowlR := R * (0.58 - 0.14*float64(t))
		if bowlR < R*0.20 {
			bowlR = R * 0.20
		}
		bowlDepth := H * (0.095 - 0.012*float64(t))
		if bowlDepth < H*0.05 {
			bowlDepth = H * 0.05
		}
		stemR := pedR * (0.85 - 0.12*float64(t))
		lipT := bowlR * 0.10

		bowlProfile := [][2]float64{
			{stemR, bowlY - bowlDepth*0.95},
			{bowlR * 0.48, bowlY - bowlDepth*0.72},
			{bowlR * 0.88, bowlY - bowlDepth*0.32},
			{bowlR * 1.03, bowlY - bowlDepth*0.05},
			{bowlR, bowlY},
			{bowlR - lipT, bowlY},
			{bowlR - lipT*1.3, bowlY - bowlDepth*0.38},
			{stemR * 0.92, bowlY - bowlDepth*0.52},
		}
		bs.stone.AddLathe(0, 0, bowlProfile, segs, bowlR*0.025, max(10, segs), 0, 2.0*math.Pi, 0, 0)

		// Accent spout collar beneath each bowl lip.
		bs.accent.AddCylinder(0, bowlY-bowlDepth*0.18, 0, bowlR*0.97, bowlR*0.99, bowlDepth*0.10, segs, false, false)

		if opts.water {
			tierWaterY := bowlY - bowlDepth*0.16
			bs.water.addWaterDisk(0, tierWaterY, 0, bowlR-lipT*0.85, segs, 3, H*0.004, phase+float64(t), 0, 2.0*math.Pi)

			// Cascading water streams spilling from this bowl to the tier below.
			jetCount := 6
			if segs >= 16 {
				jetCount = 8
			}
			for j := range jetCount {
				ang := float64(j)*2.0*math.Pi/float64(jetCount) + float64(t)*0.35
				ca, sa := math.Cos(ang), math.Sin(ang)
				pStart := [3]float64{(bowlR - lipT*0.4) * ca, bowlY - bowlDepth*0.04, (bowlR - lipT*0.4) * sa}
				landR := min(prevBowlR*0.88, bowlR*1.28)
				pEnd := [3]float64{landR * ca, prevWaterY, landR * sa}
				bs.water.addWaterArc(pStart, pEnd, H*0.025, max(0.012, R*0.011), 6, 6)
			}
			prevWaterY = tierWaterY
			prevBowlR = bowlR - lipT
		}
	}

	// Finial bronze/accent crown & top spout nozzle.
	finialH := H - finialBaseY
	bs.accent.AddCylinder(0, finialBaseY, 0, pedR*0.56, pedR*0.20, finialH*0.55, max(10, segs/2), true, true)
	bs.accent.AddEllipsoid([3]float64{0, finialBaseY + finialH*0.66, 0}, pedR*0.26, finialH*0.24, pedR*0.26, 6, max(10, segs/2))
	bs.accent.AddCylinder(0, finialBaseY+finialH*0.82, 0, pedR*0.11, pedR*0.06, finialH*0.18, 8, false, true)

	if opts.water {
		// Main basin water surface.
		bs.water.addWaterDisk(0, waterY, 0, innerR*0.995, segs, 4, H*0.006, phase, 0, 2.0*math.Pi)
		// Top plume arcing from finial into top bowl.
		topSpoutY := finialBaseY + finialH
		for j := range 4 {
			ang := float64(j) * math.Pi * 0.5
			ca, sa := math.Cos(ang), math.Sin(ang)
			p0 := [3]float64{0, topSpoutY, 0}
			p1 := [3]float64{prevBowlR * 0.55 * ca, prevWaterY, prevBowlR * 0.55 * sa}
			bs.water.addWaterArc(p0, p1, H*0.07, max(0.012, R*0.010), 7, 6)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 2: plaza — Broad octagonal civic fountain with bollards & central obelisk
// -----------------------------------------------------------------------------

func mfntBuildPlaza(bs *mfntBuilderSet, opts mfntResolvedOpts, rng *mfntRNG) {
	R := opts.radius
	H := opts.height
	segs := opts.segments
	phase := rng.RangeF(0, 2.0*math.Pi)

	octSegs := 8
	stepH := H * 0.07
	rimH := H * 0.22
	wallT := R * 0.13
	innerR := R - wallT
	poolFloorY := stepH + H*0.03
	rimTopY := stepH + rimH
	waterY := rimTopY - H*0.04

	// Low-rim octagonal civic stone basin with stepped skirt and broad seating coping.
	octProfile := [][2]float64{
		{0.0, 0.0},
		{R * 1.08, 0.0},
		{R * 1.08, stepH},
		{R * 1.00, stepH},
		{R * 0.98, rimTopY - rimH*0.22},
		{R * 1.03, rimTopY - rimH*0.08},
		{R * 1.03, rimTopY},
		{innerR, rimTopY},
		{innerR, poolFloorY},
		{0.0, poolFloorY},
	}
	bs.stone.AddLathe(0, 0, octProfile, octSegs, 0, 0, math.Pi/8.0, 2.0*math.Pi+math.Pi/8.0, 0, 0)

	// 4 corner carved stone bollards/buttresses with bronze accent caps.
	bollardR := R * 0.13
	bollardH := rimTopY + H*0.14
	for i := range 4 {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bx := (R * 0.94) * math.Cos(ang)
		bz := (R * 0.94) * math.Sin(ang)
		bs.stone.AddBox(bx-bollardR, 0, bz-bollardR, bx+bollardR, bollardH, bz+bollardR)
		bs.stone.AddFrustumBox(bx-bollardR*1.12, bollardH, bz-bollardR*1.12, bx+bollardR*1.12, bollardH+H*0.04, bz+bollardR*1.12, 0.78, 0.78)
		bs.accent.AddEllipsoid([3]float64{bx, bollardH + H*0.07, bz}, bollardR*0.52, H*0.045, bollardR*0.52, 6, max(8, segs/2))
	}

	// Central circular decorative dais (uses segments) + stepped plinth + tapered obelisk.
	daisR := R * 0.34
	bs.stone.AddCylinder(0, poolFloorY, 0, daisR, daisR*0.94, H*0.14, segs, false, true)
	plinthW := R * 0.24
	plinthBot := poolFloorY + H*0.14
	plinthTop := plinthBot + H*0.20
	bs.stone.AddFrustumBox(-plinthW, plinthBot, -plinthW, plinthW, plinthTop, plinthW, 0.86, 0.86)

	// Tapered civic stone obelisk shaft and pyramidion apex.
	obW := plinthW * 0.68
	obTopY := H * 0.88
	bs.stone.AddFrustumBox(-obW, plinthTop, -obW, obW, obTopY, obW, 0.56, 0.56)
	apexW := obW * 0.56
	bs.accent.AddFrustumBox(-apexW, obTopY, -apexW, apexW, H, apexW, 0.02, 0.02)

	// 4 cardinal bronze spout medallions & projecting nozzles on the central plinth.
	spoutY := plinthBot + (plinthTop-plinthBot)*0.65
	for i := range 4 {
		ang := float64(i) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		pBase := [3]float64{plinthW * 0.88 * ca, spoutY, plinthW * 0.88 * sa}
		pTip := [3]float64{(plinthW*0.88 + R*0.09) * ca, spoutY - H*0.015, (plinthW*0.88 + R*0.09) * sa}
		bs.accent.AddEllipsoid(pBase, R*0.055, H*0.045, R*0.055, 5, 8)
		bs.accent.AddTubeBetween(pBase, pTip, R*0.024, R*0.016, 8, true)

		if opts.water {
			pLand := [3]float64{innerR * 0.66 * ca, waterY, innerR * 0.66 * sa}
			bs.water.addWaterArc(pTip, pLand, H*0.08, max(0.014, R*0.013), 8, 6)
		}
	}

	if opts.water {
		bs.water.addWaterDisk(0, waterY, 0, innerR*0.99, octSegs, 4, H*0.005, phase, math.Pi/8.0, 2.0*math.Pi+math.Pi/8.0)
	}
}

// -----------------------------------------------------------------------------
// Style 3: wall — Recessed courtyard wall fountain with arched stone backplate
// -----------------------------------------------------------------------------

func mfntBuildWall(bs *mfntBuilderSet, opts mfntResolvedOpts, rng *mfntRNG) {
	R := opts.radius
	H := opts.height
	segs := opts.segments
	phase := rng.RangeF(0, 2.0*math.Pi)

	halfW := R * 0.92
	wallT := R * 0.22
	backZ0 := -wallT
	backZ1 := 0.0
	archStartY := H * 0.62
	archR := halfW * 0.88

	// Rectangular dado & main backplate wall up to the arch springline.
	bs.stone.AddBox(-halfW*1.06, 0, backZ0-0.03*R, halfW*1.06, H*0.08, backZ1+0.03*R)
	bs.stone.AddBox(-halfW, H*0.08, backZ0, halfW, archStartY, backZ1)

	// Flanking classical stone pilasters and cornice capitals.
	pilW := halfW * 0.16
	for _, sx := range []float64{-1, 1} {
		px0 := sx*(halfW-pilW*0.5) - pilW*0.5
		px1 := sx*(halfW-pilW*0.5) + pilW*0.5
		bs.stone.AddBox(px0, H*0.08, backZ0-0.02*R, px1, archStartY, backZ1+0.05*R)
		bs.stone.AddBox(px0-0.03*R, archStartY-0.04*H, backZ0-0.03*R, px1+0.03*R, archStartY+0.03*H, backZ1+0.07*R)
	}

	// Semicircular arched stone tympanum above archStartY.
	archSegs := max(10, segs/2)
	archH := H - archStartY
	for i := range archSegs {
		a0 := float64(i) * math.Pi / float64(archSegs)
		a1 := float64(i+1) * math.Pi / float64(archSegs)
		x0, y0 := archR*math.Cos(a0), archStartY+archH*math.Sin(a0)
		x1, y1 := archR*math.Cos(a1), archStartY+archH*math.Sin(a1)
		cFront := [3]float64{0, archStartY, backZ1}
		cBack := [3]float64{0, archStartY, backZ0}

		f0 := [3]float64{x0, y0, backZ1}
		f1 := [3]float64{x1, y1, backZ1}
		b0 := [3]float64{x0, y0, backZ0}
		b1 := [3]float64{x1, y1, backZ0}

		bs.stone.AddTriFlat(cFront, f0, f1, 1.0)
		bs.stone.AddTriFlat(cBack, b1, b0, 1.0)
		bs.stone.AddQuadFlat(f0, b0, b1, f1, 1.0)
	}

	// Accent keystone at the top of the arch.
	bs.accent.AddFrustumBox(-halfW*0.12, H-H*0.10, backZ0-0.02*R, halfW*0.12, H+H*0.02, backZ1+0.06*R, 1.18, 1.05)

	// Sculpted medallion boss & projecting bronze spout on the front wall face.
	spoutY := H * 0.56
	bossR := R * 0.16
	bs.accent.AddEllipsoid([3]float64{0, spoutY, backZ1 + 0.02*R}, bossR, bossR, bossR*0.45, 6, max(10, segs/2))
	spoutTip := [3]float64{0, spoutY - H*0.02, backZ1 + R*0.24}
	bs.accent.AddTubeBetween([3]float64{0, spoutY, backZ1}, spoutTip, R*0.036, R*0.024, 10, true)

	// Semi-circular lathed catch basin projecting into +Z, resting on a fluted corbel pedestal.
	basinR := R * 0.68
	basinWall := basinR * 0.14
	basinInnerR := basinR - basinWall
	basinTopY := H * 0.34
	basinBotY := H * 0.18
	waterY := basinTopY - H*0.035

	// Fluted stone corbel pedestal grounded at Y = 0.
	corbelProfile := [][2]float64{
		{0.0, 0.0},
		{basinR * 0.52, 0.0},
		{basinR * 0.44, basinBotY * 0.30},
		{basinR * 0.36, basinBotY * 0.75},
		{basinR * 0.56, basinBotY},
		{0.0, basinBotY},
	}
	bs.stone.AddLathe(0, backZ1, corbelProfile, max(8, segs/2), basinR*0.02, max(6, segs/2), 0, math.Pi, 0, 0)

	// Semi-circular basin (angle 0..Pi sweeps +X -> +Z -> -X).
	basinProfile := [][2]float64{
		{0.0, basinBotY},
		{basinR * 0.62, basinBotY},
		{basinR * 0.96, basinTopY - (basinTopY-basinBotY)*0.24},
		{basinR * 1.03, basinTopY - (basinTopY-basinBotY)*0.06},
		{basinR, basinTopY},
		{basinInnerR, basinTopY},
		{basinInnerR, basinBotY + (basinTopY-basinBotY)*0.22},
		{0.0, basinBotY + (basinTopY-basinBotY)*0.22},
	}
	bs.stone.AddLathe(0, backZ1, basinProfile, max(10, segs/2), 0, 0, 0, math.Pi, 0, 0)

	if opts.water {
		bs.water.addWaterDisk(0, waterY, backZ1, basinInnerR*0.99, max(10, segs/2), 3, H*0.004, phase, 0, math.Pi)
		// Vertical arching water stream falling from the spout nozzle into the catch basin.
		pLand := [3]float64{0, waterY, backZ1 + basinInnerR*0.54}
		bs.water.addWaterArc(spoutTip, pLand, H*0.02, max(0.015, R*0.016), 8, 8)
	}
}

// -----------------------------------------------------------------------------
// Style 4: zen — Japanese bamboo shishi-odoshi & carved stone tsukubai basin
// -----------------------------------------------------------------------------

func mfntBuildZen(bs *mfntBuilderSet, opts mfntResolvedOpts, rng *mfntRNG) {
	R := opts.radius
	H := opts.height
	segs := opts.segments
	phase := rng.RangeF(0, 2.0*math.Pi)

	// Low circular stone garden curb & smooth pebble bed grounded at Y = 0.
	bedH := H * 0.055
	bs.stone.AddCylinder(0, 0, 0, R, R*0.98, bedH, segs, true, true)

	// Deterministic ring of smooth river pebbles resting on the garden bed.
	pebbleCount := max(10, segs)
	for i := range pebbleCount {
		ang := float64(i)*2.0*math.Pi/float64(pebbleCount) + rng.RangeF(-0.18, 0.18)
		dist := R * rng.RangeF(0.56, 0.88)
		px := dist * math.Cos(ang)
		pz := dist * math.Sin(ang)
		rx := R * rng.RangeF(0.06, 0.11)
		rz := R * rng.RangeF(0.05, 0.09)
		ry := H * rng.RangeF(0.025, 0.045)
		bs.stone.AddEllipsoid([3]float64{px, bedH + ry*0.55, pz}, rx, ry, rz, 4, 7)
	}

	// Hand-carved circular stone tsukubai basin (with subtle organic wobble from seed).
	basinR := R * 0.46
	basinH := H * 0.34
	basinBotY := bedH
	basinTopY := basinBotY + basinH
	basinInnerR := basinR * 0.72
	waterY := basinTopY - basinH*0.18
	tsukubaiProfile := [][2]float64{
		{0.0, basinBotY},
		{basinR * 0.82, basinBotY},
		{basinR * 1.02, basinBotY + basinH*0.35},
		{basinR * 1.04, basinBotY + basinH*0.72},
		{basinR * 0.96, basinTopY},
		{basinInnerR + (basinR-basinInnerR)*0.22, basinTopY},
		{basinInnerR, basinTopY - basinH*0.14},
		{basinInnerR * 0.86, basinBotY + basinH*0.30},
		{0.0, basinBotY + basinH*0.26},
	}
	bs.stone.AddLathe(0, 0, tsukubaiProfile, segs, 0, 0, 0, 2.0*math.Pi, basinR*0.028, phase)

	// Bamboo supply post (kakehi) behind the basin (-Z) and upper horizontal spout.
	postZ := -basinR * 1.26
	postR := R * 0.048
	postH := H * 0.96
	bs.accent.AddCylinder(0, bedH, postZ, postR*1.08, postR, postH-bedH, 10, true, true)
	// Bamboo node rings along supply post.
	for _, frac := range []float64{0.28, 0.54, 0.78} {
		ny := bedH + (postH-bedH)*frac
		bs.accent.AddCylinder(0, ny, postZ, postR*1.18, postR*1.18, H*0.018, 10, true, true)
	}

	// Horizontal bamboo supply spout reaching over the basin.
	spoutY := H * 0.80
	spoutStart := [3]float64{0, spoutY + H*0.03, postZ}
	spoutTip := [3]float64{0, spoutY - H*0.03, -basinR * 0.34}
	bs.accent.AddTubeBetween(spoutStart, spoutTip, postR*0.78, postR*0.70, 10, true)

	// Twin vertical bamboo pivot posts flanking the shishi-odoshi clapper.
	pivotX := basinR * 0.38
	pivotZ := -basinR * 0.62
	pivotH := basinTopY + H*0.24
	for _, sx := range []float64{-1, 1} {
		bs.accent.AddCylinder(sx*pivotX, bedH, pivotZ, postR*0.72, postR*0.66, pivotH-bedH, 8, true, true)
	}
	// Horizontal pivot axle bar.
	axleY := pivotH - H*0.05
	bs.accent.AddTubeBetween([3]float64{-pivotX * 1.15, axleY, pivotZ}, [3]float64{pivotX * 1.15, axleY, pivotZ}, postR*0.32, postR*0.32, 8, true)

	// Tilted shishi-odoshi bamboo rocker chute pivoting across the axle.
	chuteBack := [3]float64{0, axleY - H*0.14, pivotZ - basinR*0.44}
	chuteFront := [3]float64{0, axleY + H*0.12, -basinR * 0.14}
	bs.accent.AddTubeBetween(chuteBack, chuteFront, postR*0.86, postR*0.82, 10, true)

	// Small strike stone under the rear tail of the bamboo rocker.
	bs.stone.AddEllipsoid([3]float64{0, bedH + H*0.06, pivotZ - basinR*0.44}, R*0.12, H*0.07, R*0.12, 5, 8)

	if opts.water {
		bs.water.addWaterDisk(0, waterY, 0, basinInnerR*0.98, segs, 3, H*0.004, phase, 0, 2.0*math.Pi)
		// Stream from upper bamboo supply spout into the bamboo rocker chute, then into the basin.
		bs.water.addWaterArc(spoutTip, chuteFront, H*0.015, max(0.011, R*0.010), 6, 6)
		bs.water.addWaterArc(chuteFront, [3]float64{0, waterY, basinInnerR * 0.18}, H*0.02, max(0.011, R*0.010), 7, 6)
	}
}

// -----------------------------------------------------------------------------
// Style 5: modern — Minimalist architectural stepped concrete cascade fountain
// -----------------------------------------------------------------------------

func mfntBuildModern(bs *mfntBuilderSet, opts mfntResolvedOpts, rng *mfntRNG) {
	R := opts.radius
	H := opts.height
	tiers := opts.tiers
	phase := rng.RangeF(0, 2.0*math.Pi)

	// Grounded broad rectangular reflection pool.
	halfW := R
	halfD := R * 0.85
	baseH := H * 0.18
	wallT := R * 0.10
	poolFloorY := H * 0.04
	baseWaterY := baseH - H*0.03

	// Pool floor slab + 4 crisp architectural perimeter walls.
	bs.stone.AddBox(-halfW, 0, -halfD, halfW, poolFloorY, halfD)
	bs.stone.AddBox(-halfW, poolFloorY, -halfD, halfW, baseH, -halfD+wallT) // back wall
	bs.stone.AddBox(-halfW, poolFloorY, halfD-wallT, halfW, baseH, halfD)   // front wall
	bs.stone.AddBox(-halfW, poolFloorY, -halfD+wallT, -halfW+wallT, baseH, halfD-wallT)
	bs.stone.AddBox(halfW-wallT, poolFloorY, -halfD+wallT, halfW, baseH, halfD-wallT)

	// Sleek dark metallic coping trim along front & side walls.
	trimH := H * 0.018
	bs.accent.AddBox(-halfW, baseH, halfD-wallT, halfW, baseH+trimH, halfD)

	if opts.water {
		bs.water.addWaterRect(-halfW+wallT, halfW-wallT, baseWaterY, -halfD+wallT, halfD-wallT, 8, 8, H*0.004, phase)
	}

	// Stepped cantilevered concrete cascade weir tiers descending toward +Z.
	prevWaterY := baseWaterY
	for t := range tiers {
		// t = 0 is lowest elevated weir; t = tiers-1 is the tallest rear monolith.
		frac := float64(t+1) / float64(tiers)
		tierTopY := baseH + (H-baseH)*frac
		tierHalfW := halfW * (0.76 - 0.11*float64(t))
		if tierHalfW < halfW*0.32 {
			tierHalfW = halfW * 0.32
		}
		zBack := -halfD + wallT*0.6
		zFront := halfD*0.32 - float64(t)*(halfD*0.28)
		if zFront <= zBack+R*0.26 {
			zFront = zBack + R*0.26
		}
		basinWall := R * 0.075
		lipY := tierTopY - H*0.028

		// Solid architectural concrete block supporting the tier basin.
		bs.stone.AddBox(-tierHalfW, poolFloorY, zBack, tierHalfW, lipY-H*0.04, zFront)
		// Side & back walls of the upper pool channel (front edge lowered as weir).
		bs.stone.AddBox(-tierHalfW, lipY-H*0.04, zBack, tierHalfW, tierTopY, zBack+basinWall)
		bs.stone.AddBox(-tierHalfW, lipY-H*0.04, zBack+basinWall, -tierHalfW+basinWall, tierTopY, zFront)
		bs.stone.AddBox(tierHalfW-basinWall, lipY-H*0.04, zBack+basinWall, tierHalfW, tierTopY, zFront)

		// Sleek metallic weir spillway lip across the front (+Z) edge.
		bs.accent.AddBox(-tierHalfW+basinWall, lipY-H*0.02, zFront-basinWall*0.4, tierHalfW-basinWall, lipY, zFront+R*0.04)

		if opts.water {
			tierWaterY := lipY + H*0.008
			bs.water.addWaterRect(-tierHalfW+basinWall, tierHalfW-basinWall, tierWaterY, zBack+basinWall, zFront, 6, 4, H*0.003, phase+float64(t))

			// Thin laminar water sheet cascading vertically from this weir lip into the pool below.
			sheetX0 := -tierHalfW + basinWall*1.15
			sheetX1 := tierHalfW - basinWall*1.15
			sheetZ := zFront + R*0.042
			sheetT := max(0.012, R*0.012)
			bs.water.AddBox(sheetX0, prevWaterY-H*0.01, sheetZ, sheetX1, tierWaterY, sheetZ+sheetT)
			prevWaterY = tierWaterY
		}
	}
}

// BuildMeshFountain generates a deterministic procedural architectural fountain aligned
// flush to y = 0 with outward unit normals, clean UVs, tangents, and multi-material PBR slots.
func BuildMeshFountain(opts MeshFountainOptions) (*scenemodel.Built, MeshFountainReport, error) {
	norm, err := mfntResolveOptions(opts)
	if err != nil {
		return nil, MeshFountainReport{}, err
	}

	rng := mfntNewRNG(norm.seed)
	var bs mfntBuilderSet

	switch norm.style {
	case MeshFountainTiered:
		mfntBuildTiered(&bs, norm, rng)
	case MeshFountainPlaza:
		mfntBuildPlaza(&bs, norm, rng)
	case MeshFountainWall:
		mfntBuildWall(&bs, norm, rng)
	case MeshFountainZen:
		mfntBuildZen(&bs, norm, rng)
	case MeshFountainModern:
		mfntBuildModern(&bs, norm, rng)
	}

	minY, _ := mfntSetBoundsY(&bs)
	if !math.IsInf(minY, 0) && minY != 0 {
		for _, b := range bs.AllBuilders() {
			b.ShiftY(-minY)
		}
	}

	accentRough := float32(0.34)
	accentMetal := float32(0.72)
	if norm.style == MeshFountainZen {
		// Bamboo accent: satin organic finish rather than bare bronze.
		accentRough = 0.56
		accentMetal = 0.06
	}

	type mfntMatSlot struct {
		name        string
		builder     *mfntMeshBuilder
		color       math3d.Vec4
		roughness   float32
		metallic    float32
		alphaMode   render3d.AlphaMode
		doubleSided bool
	}

	slots := []mfntMatSlot{
		{
			name:        "fountain_stone",
			doubleSided: true,
			builder:     &bs.stone,
			color:       norm.stoneColor,
			roughness:   0.82,
			metallic:    0.02,
		},
		{
			name:      "fountain_accent",
			builder:   &bs.accent,
			color:     norm.accentColor,
			roughness: accentRough,
			metallic:  accentMetal,
		},
		{
			name:        "fountain_water",
			builder:     &bs.water,
			color:       norm.waterColor,
			roughness:   0.08,
			metallic:    0.05,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
		},
	}

	var (
		parts       []scenemodel.Part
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
		mfntComputeTangents(&mesh)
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
			Name:        sl.name,
			BaseColor:   sl.color,
			Roughness:   sl.roughness,
			Metallic:    sl.metallic,
			AlphaMode:   sl.alphaMode,
			DoubleSided: sl.doubleSided,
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
		return nil, MeshFountainReport{}, fmt.Errorf("author: fountain %q produced no geometry", norm.style)
	}

	nodeName := "fountain_" + string(norm.style)
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, MeshFountainReport{}, err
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

	report := MeshFountainReport{
		Style:       norm.style,
		Radius:      norm.radius,
		Height:      norm.height,
		Tiers:       norm.tiers,
		Segments:    norm.segments,
		Water:       norm.water,
		StoneColor:  norm.stoneHex,
		WaterColor:  norm.waterHex,
		AccentColor: norm.accentHex,
		Seed:        norm.seed,
		Meshes:      len(parts),
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return built, report, nil
}

// WriteMeshFountainGLB builds the requested architectural fountain and writes it as a binary glTF (.glb) file.
func WriteMeshFountainGLB(path string, opts MeshFountainOptions) (MeshFountainReport, error) {
	if strings.TrimSpace(path) == "" {
		return MeshFountainReport{}, fmt.Errorf("author: fountain output path is empty")
	}
	built, report, err := BuildMeshFountain(opts)
	if err != nil {
		return MeshFountainReport{}, err
	}
	glbBytes, glbReport, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshFountainReport{}, fmt.Errorf("author: export fountain GLB: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return MeshFountainReport{}, err
	}
	if err := os.WriteFile(path, glbBytes, 0o644); err != nil {
		return MeshFountainReport{}, err
	}
	report.File = path
	report.Bytes = len(glbBytes)
	report.Meshes = glbReport.Meshes
	return report, nil
}
