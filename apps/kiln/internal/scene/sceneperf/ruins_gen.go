package sceneperf

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural ancient ruins and monument types for BuildRuins.
const (
	RuinTypeBrokenPillar  = "broken-pillar"
	RuinTypeRuinedArch    = "ruined-arch"
	RuinTypeObelisk       = "obelisk"
	RuinTypeAltar         = "altar"
	RuinTypeStoneCircle   = "stone-circle"
	RuinTypeCollapsedWall = "collapsed-wall"
	RuinTypeBrazier       = "brazier"
)

// Supported material/era themes for BuildRuins.
const (
	RuinEraGreek    = "greek"
	RuinEraMedieval = "medieval"
	RuinEraDesert   = "desert"
	RuinEraObsidian = "obsidian"
	RuinEraJungle   = "jungle"
)

// Defaults for procedural ruins generation.
const (
	DefaultRuinType   = RuinTypeBrokenPillar
	DefaultRuinEra    = RuinEraMedieval
	DefaultRuinDamage = 0.45
	DefaultRuinMoss   = 0.50
	DefaultRuinScale  = 1.0
	DefaultRuinSeed   = int64(1)
)

// RuinTypes returns all 7 supported procedural ruin types in canonical order.
func RuinTypes() []string {
	return []string{
		RuinTypeBrokenPillar,
		RuinTypeRuinedArch,
		RuinTypeObelisk,
		RuinTypeAltar,
		RuinTypeStoneCircle,
		RuinTypeCollapsedWall,
		RuinTypeBrazier,
	}
}

// RuinEras returns all 5 supported ruin material/era themes in canonical order.
func RuinEras() []string {
	return []string{
		RuinEraGreek,
		RuinEraMedieval,
		RuinEraDesert,
		RuinEraObsidian,
		RuinEraJungle,
	}
}

// RuinsSpec configures procedural ancient ruins and monument generation.
// Generated assets rest flush on Y = 0 with bottom-center pivot near (0, 0, 0)
// and, with MossVColor, carry baked COLOR_0 weathering channels (R=upward moss, G=ground dampness/dirt,
// B=edge wear/chip curvature, A=cavity AO).
type RuinsSpec struct {
	Type   string   `json:"type,omitempty"`
	Era    string   `json:"era,omitempty"`
	Damage *float64 `json:"damage,omitempty"`
	Moss   *float64 `json:"moss,omitempty"`
	Height float64  `json:"height,omitempty"`
	Scale  float64  `json:"scale,omitempty"`
	Seed   int64    `json:"seed,omitempty"`
	// MossVColor writes the weathering mask, its moss scaled by Moss, to COLOR_0, which glTF viewers multiply into the base colour.
	MossVColor bool `json:"mossVColor,omitempty"`
}

// RuinsStats summarizes a generated procedural ruin or monument.
type RuinsStats struct {
	Type            string         `json:"type"`
	Era             string         `json:"era"`
	Damage          float64        `json:"damage"`
	Moss            float64        `json:"moss"`
	Height          float64        `json:"height"`
	Scale           float64        `json:"scale"`
	Seed            int64          `json:"seed"`
	Vertices        int            `json:"vertices"`
	Triangles       int            `json:"triangles"`
	RubbleCount     int            `json:"rubbleCount"`
	Materials       []string       `json:"materials"`
	Bounds          scenecore4.Box `json:"bounds"`
	HasUVs          bool           `json:"hasUVs"`
	HasTangents     bool           `json:"hasTangents"`
	HasVertexColors bool           `json:"hasVertexColors"`
}

type ruinEraPalette struct {
	stoneColor       string
	trimColor        string
	rubbleColor      string
	emissiveColor    string
	stoneRoughness   float32
	stoneMetallic    float32
	trimRoughness    float32
	trimMetallic     float32
	rubbleRoughness  float32
	rubbleMetallic   float32
	emissiveStrength float32
	hasLavaCracks    bool
}

func paletteForRuinEra(era string) (ruinEraPalette, bool) {
	switch era {
	case RuinEraGreek:
		return ruinEraPalette{
			stoneColor:       "#e4dfd5",
			trimColor:        "#cfc8bc",
			rubbleColor:      "#b8b1a5",
			emissiveColor:    "#f2c96b",
			stoneRoughness:   0.62,
			stoneMetallic:    0.0,
			trimRoughness:    0.55,
			trimMetallic:     0.02,
			rubbleRoughness:  0.78,
			rubbleMetallic:   0.0,
			emissiveStrength: 2.2,
		}, true
	case RuinEraMedieval:
		return ruinEraPalette{
			stoneColor:       "#7d807a",
			trimColor:        "#5e625c",
			rubbleColor:      "#4d524c",
			emissiveColor:    "#ff8c3a",
			stoneRoughness:   0.88,
			stoneMetallic:    0.0,
			trimRoughness:    0.82,
			trimMetallic:     0.05,
			rubbleRoughness:  0.92,
			rubbleMetallic:   0.02,
			emissiveStrength: 2.8,
		}, true
	case RuinEraDesert:
		return ruinEraPalette{
			stoneColor:       "#cfa670",
			trimColor:        "#b38854",
			rubbleColor:      "#946e42",
			emissiveColor:    "#ffae42",
			stoneRoughness:   0.86,
			stoneMetallic:    0.0,
			trimRoughness:    0.78,
			trimMetallic:     0.04,
			rubbleRoughness:  0.90,
			rubbleMetallic:   0.0,
			emissiveStrength: 2.5,
		}, true
	case RuinEraObsidian:
		return ruinEraPalette{
			stoneColor:       "#25232a",
			trimColor:        "#1a1820",
			rubbleColor:      "#35313c",
			emissiveColor:    "#ff4d1a",
			stoneRoughness:   0.38,
			stoneMetallic:    0.18,
			trimRoughness:    0.32,
			trimMetallic:     0.28,
			rubbleRoughness:  0.52,
			rubbleMetallic:   0.12,
			emissiveStrength: 3.4,
			hasLavaCracks:    true,
		}, true
	case RuinEraJungle:
		return ruinEraPalette{
			stoneColor:       "#6c705e",
			trimColor:        "#545947",
			rubbleColor:      "#454a3b",
			emissiveColor:    "#38e89e",
			stoneRoughness:   0.90,
			stoneMetallic:    0.0,
			trimRoughness:    0.84,
			trimMetallic:     0.02,
			rubbleRoughness:  0.93,
			rubbleMetallic:   0.0,
			emissiveStrength: 2.6,
		}, true
	default:
		return ruinEraPalette{}, false
	}
}

func defaultRuinHeight(ruinType string) float64 {
	switch ruinType {
	case RuinTypeBrokenPillar:
		return 4.0
	case RuinTypeRuinedArch:
		return 4.2
	case RuinTypeObelisk:
		return 5.0
	case RuinTypeAltar:
		return 1.8
	case RuinTypeStoneCircle:
		return 3.6
	case RuinTypeCollapsedWall:
		return 3.2
	case RuinTypeBrazier:
		return 1.4
	default:
		return 3.5
	}
}

type resolvedRuinsSpec struct {
	ruinType string
	era      string
	palette  ruinEraPalette
	damage   float64
	moss     float64
	height   float64
	scale    float64
	seed     int64
}

func resolveRuinsSpec(spec RuinsSpec) (resolvedRuinsSpec, error) {
	rt := strings.ToLower(strings.TrimSpace(spec.Type))
	if rt == "" {
		rt = DefaultRuinType
	}
	validType := false
	for _, t := range RuinTypes() {
		if rt == t {
			validType = true
			break
		}
	}
	if !validType {
		return resolvedRuinsSpec{}, fmt.Errorf("scene: unsupported ruin type %q (want one of: %s)", spec.Type, strings.Join(RuinTypes(), ", "))
	}

	era := strings.ToLower(strings.TrimSpace(spec.Era))
	if era == "" {
		era = DefaultRuinEra
	}
	pal, ok := paletteForRuinEra(era)
	if !ok {
		return resolvedRuinsSpec{}, fmt.Errorf("scene: unsupported ruin era %q (want one of: %s)", spec.Era, strings.Join(RuinEras(), ", "))
	}

	damage := DefaultRuinDamage
	if spec.Damage != nil {
		damage = *spec.Damage
	}
	if math.IsNaN(damage) || math.IsInf(damage, 0) || damage < 0 || damage > 1 {
		return resolvedRuinsSpec{}, fmt.Errorf("scene: ruin damage must be in [0, 1], got %v", damage)
	}

	moss := DefaultRuinMoss
	if spec.Moss != nil {
		moss = *spec.Moss
	}
	if math.IsNaN(moss) || math.IsInf(moss, 0) || moss < 0 || moss > 1 {
		return resolvedRuinsSpec{}, fmt.Errorf("scene: ruin moss must be in [0, 1], got %v", moss)
	}

	height := spec.Height
	if height == 0 {
		height = defaultRuinHeight(rt)
	}
	if !sceneprop.IsPositiveFinite(height) {
		return resolvedRuinsSpec{}, fmt.Errorf("scene: ruin height must be positive, got %v", spec.Height)
	}

	scale := spec.Scale
	if scale == 0 {
		scale = DefaultRuinScale
	}
	if !sceneprop.IsPositiveFinite(scale) {
		return resolvedRuinsSpec{}, fmt.Errorf("scene: ruin scale must be positive, got %v", spec.Scale)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultRuinSeed
	}

	return resolvedRuinsSpec{
		ruinType: rt,
		era:      era,
		palette:  pal,
		damage:   damage,
		moss:     moss,
		height:   height,
		scale:    scale,
		seed:     seed,
	}, nil
}

// ruinsMeshBuilder accumulates vertices, normals, UVs, and indices for a single material slot.
type ruinsMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func (b *ruinsMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nu := scenescatter.CVecNormalize(n)
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	cross := scenescatter.SVecCross(e1, e2)
	if scenescatter.CVecDot(cross, cross) <= 1e-18 {
		return
	}
	if scenescatter.CVecDot(cross, nu) < 0 {
		p1, p2 = p2, p1
	}
	base := uint32(len(b.Pos))
	nf := math3d.Vec3{X: float32(nu[0]), Y: float32(nu[1]), Z: float32(nu[2])}
	for _, p := range [3][3]float64{p0, p1, p2} {
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		b.Nrm = append(b.Nrm, nf)
		b.Uv = append(b.Uv, sceneprop.WorldPlanarUV(p, nu))
	}
	b.Idx = append(b.Idx, base, base+1, base+2)
}

func (b *ruinsMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nu := scenescatter.CVecNormalize(n)
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	cross := scenescatter.SVecCross(e1, e2)
	if scenescatter.CVecDot(cross, cross) <= 1e-18 {
		return
	}
	if scenescatter.CVecDot(cross, nu) < 0 {
		p1, p3 = p3, p1
	}
	base := uint32(len(b.Pos))
	nf := math3d.Vec3{X: float32(nu[0]), Y: float32(nu[1]), Z: float32(nu[2])}
	for _, p := range [4][3]float64{p0, p1, p2, p3} {
		b.Pos = append(b.Pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		b.Nrm = append(b.Nrm, nf)
		b.Uv = append(b.Uv, sceneprop.WorldPlanarUV(p, nu))
	}
	b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
}

func (b *ruinsMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
	if x1 <= x0+1e-9 || y1 <= y0+1e-9 || z1 <= z0+1e-9 {
		return
	}
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
}

// addTaperedBox emits a 6-sided frustum centered at (cx, cz) from y0 to y1 with
// bottom half-extents (bx, bz) and top half-extents (tx, tz).
func (b *ruinsMeshBuilder) AddTaperedBox(cx, cz, y0, y1, bx, bz, tx, tz float64) {
	if y1 <= y0+1e-9 || bx <= 1e-9 || bz <= 1e-9 {
		return
	}
	b0 := [3]float64{cx - bx, y0, cz + bz}
	b1 := [3]float64{cx + bx, y0, cz + bz}
	b2 := [3]float64{cx + bx, y0, cz - bz}
	b3 := [3]float64{cx - bx, y0, cz - bz}

	t0 := [3]float64{cx - tx, y1, cz + tz}
	t1 := [3]float64{cx + tx, y1, cz + tz}
	t2 := [3]float64{cx + tx, y1, cz - tz}
	t3 := [3]float64{cx - tx, y1, cz - tz}

	faceNormal := func(a, bPt, c [3]float64) [3]float64 {
		e1 := [3]float64{bPt[0] - a[0], bPt[1] - a[1], bPt[2] - a[2]}
		e2 := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
		return scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))
	}

	b.AddQuad(b0, b1, t1, t0, faceNormal(b0, b1, t1))
	b.AddQuad(b1, b2, t2, t1, faceNormal(b1, b2, t2))
	b.AddQuad(b2, b3, t3, t2, faceNormal(b2, b3, t3))
	b.AddQuad(b3, b0, t0, t3, faceNormal(b3, b0, t0))
	if tx > 1e-6 && tz > 1e-6 {
		b.AddQuad(t0, t1, t2, t3, [3]float64{0, 1, 0})
	}
	b.AddQuad(b3, b2, b1, b0, [3]float64{0, -1, 0})
}

// addPyramid emits a 4-sided pyramid centered at (cx, cz) from y0 to y1.
func (b *ruinsMeshBuilder) AddPyramid(cx, cz, y0, y1, bx, bz float64) {
	if y1 <= y0+1e-9 || bx <= 1e-9 || bz <= 1e-9 {
		return
	}
	b0 := [3]float64{cx - bx, y0, cz + bz}
	b1 := [3]float64{cx + bx, y0, cz + bz}
	b2 := [3]float64{cx + bx, y0, cz - bz}
	b3 := [3]float64{cx - bx, y0, cz - bz}
	apex := [3]float64{cx, y1, cz}

	fn := func(a, bPt, c [3]float64) [3]float64 {
		e1 := [3]float64{bPt[0] - a[0], bPt[1] - a[1], bPt[2] - a[2]}
		e2 := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
		return scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))
	}
	b.AddTri(b0, b1, apex, fn(b0, b1, apex))
	b.AddTri(b1, b2, apex, fn(b1, b2, apex))
	b.AddTri(b2, b3, apex, fn(b2, b3, apex))
	b.AddTri(b3, b0, apex, fn(b3, b0, apex))
	b.AddQuad(b3, b2, b1, b0, [3]float64{0, -1, 0})
}

// ruinsTransform transforms a local point by Euler XYZ rotations (rx, ry, rz) and translation.
func RuinsTransform(p, center [3]float64, rx, ry, rz float64) [3]float64 {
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
	return [3]float64{x + center[0], y + center[1], z + center[2]}
}

// addOrientedBox emits a box centered at center with half-extents (hx, hy, hz)
// rotated by Euler angles (rx, ry, rz).
func (b *ruinsMeshBuilder) AddOrientedBox(center [3]float64, hx, hy, hz, rx, ry, rz float64) {
	if hx <= 1e-9 || hy <= 1e-9 || hz <= 1e-9 {
		return
	}
	corners := [8][3]float64{
		{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz},
		{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {-hx, hy, -hz},
	}
	for i := range corners {
		corners[i] = RuinsTransform(corners[i], center, rx, ry, rz)
	}
	faces := [6][4]int{
		{0, 1, 2, 3}, // +Z
		{5, 4, 7, 6}, // -Z
		{1, 5, 6, 2}, // +X
		{4, 0, 3, 7}, // -X
		{3, 2, 6, 7}, // +Y
		{4, 5, 1, 0}, // -Y
	}
	for _, f := range faces {
		p0, p1, p2, p3 := corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]]
		e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
		e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
		n := scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))
		b.AddQuad(p0, p1, p2, p3, n)
	}
}

// addOrientedTaperedBox emits a tapered prism centered at center (local Y in [-hy, +hy])
// with bottom half-extents (bx, bz) and top half-extents (tx, tz), rotated by (rx, ry, rz).
func (b *ruinsMeshBuilder) addOrientedTaperedBox(center [3]float64, hy, bx, bz, tx, tz, rx, ry, rz float64) {
	if hy <= 1e-9 || bx <= 1e-9 || bz <= 1e-9 {
		return
	}
	corners := [8][3]float64{
		{-bx, -hy, bz}, {bx, -hy, bz}, {tx, hy, tz}, {-tx, hy, tz},
		{-bx, -hy, -bz}, {bx, -hy, -bz}, {tx, hy, -tz}, {-tx, hy, -tz},
	}
	for i := range corners {
		corners[i] = RuinsTransform(corners[i], center, rx, ry, rz)
	}
	faces := [6][4]int{
		{0, 1, 2, 3}, // +Z
		{5, 4, 7, 6}, // -Z
		{1, 5, 6, 2}, // +X
		{4, 0, 3, 7}, // -X
		{3, 2, 6, 7}, // +Y
		{4, 5, 1, 0}, // -Y
	}
	for _, f := range faces {
		p0, p1, p2, p3 := corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]]
		e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
		e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
		n := scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))
		b.AddQuad(p0, p1, p2, p3, n)
	}
}

// addRubbleChunk emits an irregular faceted stone debris chunk at (cx, yBase, cz)
// with approximate radius r, flattened on the bottom so it rests stably on yBase.
func (b *ruinsMeshBuilder) addRubbleChunk(cx, yBase, cz, r float64, rng *RockRNG, seed uint64) {
	if r <= 1e-5 {
		return
	}
	dirs, indices := BuildGeodesicIcosphere(1)
	sx := r * rng.RangeFloat(0.85, 1.35)
	sy := r * rng.RangeFloat(0.55, 0.95)
	sz := r * rng.RangeFloat(0.85, 1.35)
	yaw := rng.RangeFloat(0, 2*math.Pi)
	pitch := rng.Signed(0.25)
	nOff := [3]float64{rng.RangeFloat(-20, 20), rng.RangeFloat(-20, 20), rng.RangeFloat(-20, 20)}

	pts := make([][3]float64, len(dirs))
	minY := math.Inf(1)
	for i, d := range dirs {
		n := RockFBM([3]float64{d[0]*2.1 + nOff[0], d[1]*2.1 + nOff[1], d[2]*2.1 + nOff[2]}, 3, seed)
		rad := max(0.52, 1.0+0.28*n)
		lp := [3]float64{d[0] * rad * sx, d[1] * rad * sy, d[2] * rad * sz}
		wp := RuinsTransform(lp, [3]float64{0, 0, 0}, pitch, yaw, 0)
		if wp[1] < minY {
			minY = wp[1]
		}
		pts[i] = wp
	}

	// Flatten bottom slightly so chunks seat solidly on yBase.
	cutY := minY + 0.14*sy
	for i := range pts {
		if pts[i][1] < cutY {
			pts[i][1] = cutY
		}
		pts[i][0] += cx
		pts[i][1] = pts[i][1] - cutY + yBase
		pts[i][2] += cz
	}

	for i := 0; i < len(indices); i += 3 {
		p0, p1, p2 := pts[indices[i]], pts[indices[i+1]], pts[indices[i+2]]
		e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
		e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
		n := scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))
		b.AddTri(p0, p1, p2, n)
	}
}

// addFlutedShaft emits a classical fluted column shaft from y0 with diagonal shear
// and jagged fractured top cap when fractured is true.
func (b *ruinsMeshBuilder) addFlutedShaft(
	cx, cz, y0, yTopBase, rBot, rTop float64,
	flutes int,
	fluteDepth float64,
	fractured bool,
	shearSlopeX, shearSlopeZ, jagAmp float64,
	noiseSeed uint64,
) {
	segs := max(16, flutes*2)
	rings := 6
	if fractured {
		rings = 8
	}

	topHeightAt := func(x, z float64) float64 {
		h := yTopBase
		if fractured {
			h += shearSlopeX*(x-cx) + shearSlopeZ*(z-cz)
			j := RockRidged([3]float64{x * 3.8, h * 1.5, z * 3.8}, 3, noiseSeed)
			h += (j - 0.5) * jagAmp
		}
		return max(y0+0.12, h)
	}

	// Precompute perimeter rings.
	ringPts := make([][][3]float64, rings+1)
	for ri := 0; ri <= rings; ri++ {
		v := float64(ri) / float64(rings)
		ringPts[ri] = make([][3]float64, segs)
		rBase := rBot + (rTop-rBot)*v
		for si := range segs {
			ang := 2.0 * math.Pi * float64(si) / float64(segs)
			// Concave classical fluting (cos^2 wave creating crisp arris ridges).
			fluteWave := math.Abs(math.Sin(float64(flutes) * ang * 0.5))
			r := rBase - fluteDepth*(1.0-fluteWave)*rBase
			x := cx + r*math.Cos(ang)
			z := cz - r*math.Sin(ang)
			maxH := topHeightAt(x, z)
			y := y0 + (maxH-y0)*v
			ringPts[ri][si] = [3]float64{x, y, z}
		}
	}

	// Emit shaft side quads.
	for ri := 0; ri < rings; ri++ {
		for si := range segs {
			sn := (si + 1) % segs
			p0 := ringPts[ri][si]
			p1 := ringPts[ri][sn]
			p2 := ringPts[ri+1][sn]
			p3 := ringPts[ri+1][si]
			e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
			e2 := [3]float64{p3[0] - p0[0], p3[1] - p0[1], p3[2] - p0[2]}
			n := scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))
			b.AddQuad(p0, p1, p2, p3, n)
		}
	}

	// Bottom cap.
	botCenter := [3]float64{cx, y0, cz}
	for si := range segs {
		sn := (si + 1) % segs
		b.AddTri(botCenter, ringPts[0][sn], ringPts[0][si], [3]float64{0, -1, 0})
	}

	// Top cap: flat if intact, or multi-ring jagged fracture surface if broken.
	if !fractured {
		topCenter := [3]float64{cx, yTopBase, cz}
		for si := range segs {
			sn := (si + 1) % segs
			b.AddTri(topCenter, ringPts[rings][si], ringPts[rings][sn], [3]float64{0, 1, 0})
		}
		return
	}

	// Jagged multi-ring fracture cap.
	innerRing := make([][3]float64, segs)
	for si := range segs {
		op := ringPts[rings][si]
		ix := cx + (op[0]-cx)*0.48
		iz := cz + (op[2]-cz)*0.48
		iy := topHeightAt(ix, iz) + 0.35*jagAmp*RockFBM([3]float64{ix * 4.5, iz * 4.5, 1.3}, 3, noiseSeed^0x55aa)
		innerRing[si] = [3]float64{ix, max(y0+0.12, iy), iz}
	}
	centerY := topHeightAt(cx, cz) + 0.45*jagAmp*RockFBM([3]float64{cx * 4.5, cz * 4.5, 2.7}, 3, noiseSeed^0xaa55)
	topCenter := [3]float64{cx, max(y0+0.12, centerY), cz}

	for si := range segs {
		sn := (si + 1) % segs
		// Outer-to-inner fracture ring.
		o0, o1 := ringPts[rings][si], ringPts[rings][sn]
		i0, i1 := innerRing[si], innerRing[sn]
		e1 := [3]float64{o1[0] - o0[0], o1[1] - o0[1], o1[2] - o0[2]}
		e2 := [3]float64{i0[0] - o0[0], i0[1] - o0[1], i0[2] - o0[2]}
		n1 := scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))
		if n1[1] < 0 {
			n1 = [3]float64{-n1[0], -n1[1], -n1[2]}
		}
		b.AddTri(o0, o1, i1, n1)
		b.AddTri(o0, i1, i0, n1)

		// Inner ring to center.
		ce1 := [3]float64{i1[0] - i0[0], i1[1] - i0[1], i1[2] - i0[2]}
		ce2 := [3]float64{topCenter[0] - i0[0], topCenter[1] - i0[1], topCenter[2] - i0[2]}
		n2 := scenescatter.CVecNormalize(scenescatter.SVecCross(ce1, ce2))
		if n2[1] < 0 {
			n2 = [3]float64{-n2[0], -n2[1], -n2[2]}
		}
		b.AddTri(i0, i1, topCenter, n2)
	}
}

// addFallenDrum emits a cylindrical/fluted broken column drum lying on the ground at (cx, cz).
func (b *ruinsMeshBuilder) addFallenDrum(cx, cz, radius, length, yaw, tilt float64, flutes int) {
	segs := max(12, flutes*2)
	halfL := length * 0.5
	center := [3]float64{cx, radius * 0.92, cz}

	// Build local cylinder along X axis (so lying on ground when rx=0, rz=tilt).
	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for si := range segs {
		ang := 2.0 * math.Pi * float64(si) / float64(segs)
		fluteWave := math.Abs(math.Sin(float64(flutes) * ang * 0.5))
		r := radius * (1.0 - 0.06*(1.0-fluteWave))
		ly := r * math.Sin(ang)
		lz := r * math.Cos(ang)
		ring0[si] = RuinsTransform([3]float64{-halfL, ly, lz}, center, 0, yaw, tilt)
		ring1[si] = RuinsTransform([3]float64{halfL, ly, lz}, center, 0, yaw, tilt)
	}
	c0 := RuinsTransform([3]float64{-halfL, 0, 0}, center, 0, yaw, tilt)
	c1 := RuinsTransform([3]float64{halfL, 0, 0}, center, 0, yaw, tilt)

	// Shift upward if tilted end dipped below Y=0.
	minY := math.Inf(1)
	for si := range segs {
		minY = min(minY, min(ring0[si][1], ring1[si][1]))
	}
	if minY < 0 {
		dy := -minY
		c0[1] += dy
		c1[1] += dy
		for si := range segs {
			ring0[si][1] += dy
			ring1[si][1] += dy
		}
	}

	for si := range segs {
		sn := (si + 1) % segs
		p0, p1, p2, p3 := ring0[si], ring1[si], ring1[sn], ring0[sn]
		e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
		e2 := [3]float64{p3[0] - p0[0], p3[1] - p0[1], p3[2] - p0[2]}
		n := scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))
		b.AddQuad(p0, p1, p2, p3, n)

		// End caps.
		e0a := [3]float64{ring0[sn][0] - c0[0], ring0[sn][1] - c0[1], ring0[sn][2] - c0[2]}
		e0b := [3]float64{ring0[si][0] - c0[0], ring0[si][1] - c0[1], ring0[si][2] - c0[2]}
		b.AddTri(c0, ring0[sn], ring0[si], scenescatter.CVecNormalize(scenescatter.SVecCross(e0a, e0b)))

		e1a := [3]float64{ring1[si][0] - c1[0], ring1[si][1] - c1[1], ring1[si][2] - c1[2]}
		e1b := [3]float64{ring1[sn][0] - c1[0], ring1[sn][1] - c1[1], ring1[sn][2] - c1[2]}
		b.AddTri(c1, ring1[si], ring1[sn], scenescatter.CVecNormalize(scenescatter.SVecCross(e1a, e1b)))
	}
}

// ruinsBuilderSet holds the four named material builders for a monument.
type ruinsBuilderSet struct {
	stone       ruinsMeshBuilder
	trim        ruinsMeshBuilder
	rubble      ruinsMeshBuilder
	emissive    ruinsMeshBuilder
	rubbleCount int
}

// BuildRuins generates a deterministic procedural ancient ruin or monument with
// clean UVs, unit normals, glTF tangents, ground alignment (Y = 0), and, with spec.MossVColor, baked COLOR_0
// weathering vertex colors (R=moss, G=ground dampness/dirt, B=edge curvature, A=cavity AO).
func BuildRuins(spec RuinsSpec) (*sceneclothedit1.Scene, RuinsStats, error) {
	norm, err := resolveRuinsSpec(spec)
	if err != nil {
		return nil, RuinsStats{}, err
	}

	rng := NewRockRNG(norm.seed ^ 0x5255494e53)
	noiseSeed := uint64(norm.seed) ^ 0x9e3779b97f4a7c15
	var bs ruinsBuilderSet

	switch norm.ruinType {
	case RuinTypeBrokenPillar:
		buildRuinBrokenPillar(&bs, norm, rng, noiseSeed)
	case RuinTypeRuinedArch:
		buildRuinArch(&bs, norm, rng, noiseSeed)
	case RuinTypeObelisk:
		buildRuinObelisk(&bs, norm, rng, noiseSeed)
	case RuinTypeAltar:
		buildRuinAltar(&bs, norm, rng, noiseSeed)
	case RuinTypeStoneCircle:
		buildRuinStoneCircle(&bs, norm, rng, noiseSeed)
	case RuinTypeCollapsedWall:
		buildRuinCollapsedWall(&bs, norm, rng, noiseSeed)
	case RuinTypeBrazier:
		buildRuinBrazier(&bs, norm, rng, noiseSeed)
	}

	builders := []*ruinsMeshBuilder{&bs.stone, &bs.trim, &bs.rubble, &bs.emissive}

	// Apply uniform scale and ground-align all builders so global minY == 0.
	applyRuinsScaleAndGround(builders, norm.scale)

	// Parse era colors.
	stoneCol, err := scenescatter.ParseCurveColor(norm.palette.stoneColor)
	if err != nil {
		return nil, RuinsStats{}, err
	}
	trimCol, err := scenescatter.ParseCurveColor(norm.palette.trimColor)
	if err != nil {
		return nil, RuinsStats{}, err
	}
	rubbleCol, err := scenescatter.ParseCurveColor(norm.palette.rubbleColor)
	if err != nil {
		return nil, RuinsStats{}, err
	}
	emissiveCol, err := scenescatter.ParseCurveColor(norm.palette.emissiveColor)
	if err != nil {
		return nil, RuinsStats{}, err
	}

	type slotSpec struct {
		name      string
		builder   *ruinsMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	slots := []slotSpec{
		{
			name:      "stone",
			builder:   &bs.stone,
			color:     stoneCol,
			roughness: norm.palette.stoneRoughness,
			metallic:  norm.palette.stoneMetallic,
		},
		{
			name:      "trim",
			builder:   &bs.trim,
			color:     trimCol,
			roughness: norm.palette.trimRoughness,
			metallic:  norm.palette.trimMetallic,
		},
		{
			name:      "rubble",
			builder:   &bs.rubble,
			color:     rubbleCol,
			roughness: norm.palette.rubbleRoughness,
			metallic:  norm.palette.rubbleMetallic,
		},
		{
			name:      "emissive",
			builder:   &bs.emissive,
			color:     emissiveCol,
			roughness: 0.25,
			metallic:  0.0,
			emissive: math3d.Vec3{
				X: emissiveCol.X * norm.palette.emissiveStrength,
				Y: emissiveCol.Y * norm.palette.emissiveStrength,
				Z: emissiveCol.Z * norm.palette.emissiveStrength,
			},
		},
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
			return nil, RuinsStats{}, fmt.Errorf("scene: ruins %s %s tangents: %w", norm.ruinType, sl.name, err)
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
		matNames[nextID] = sl.name
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, RuinsStats{}, fmt.Errorf("scene: ruin type %q produced no geometry", norm.ruinType)
	}

	bounds = scenecore4.Box{
		Min: scenecore2.Vec{scenescatter.Round6(bounds.Min[0]), scenescatter.Round6(bounds.Min[1]), scenescatter.Round6(bounds.Min[2])},
		Max: scenecore2.Vec{scenescatter.Round6(bounds.Max[0]), scenescatter.Round6(bounds.Max[1]), scenescatter.Round6(bounds.Max[2])},
	}

	// On request, bake COLOR_0 weathering vertex colors (R=moss, G=ground dampness, B=edge curvature, A=cavity AO).
	if spec.MossVColor {
		bakeRuinsVertexColors(parts, bounds, norm.moss, noiseSeed)
	}

	hasVColors := true
	for _, p := range parts {
		if len(p.VertexColors) != len(p.Mesh.Positions) || len(p.Mesh.LinearColors) != len(p.Mesh.Positions) {
			hasVColors = false
			break
		}
	}

	nodeName := "ruins_" + strings.ReplaceAll(norm.ruinType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, RuinsStats{}, err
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
	stats := RuinsStats{
		Type:            norm.ruinType,
		Era:             norm.era,
		Damage:          scenescatter.Round6(norm.damage),
		Moss:            scenescatter.Round6(norm.moss),
		Height:          scenescatter.Round6(norm.height),
		Scale:           scenescatter.Round6(norm.scale),
		Seed:            norm.seed,
		Vertices:        totalVerts,
		Triangles:       totalTris,
		RubbleCount:     bs.rubbleCount,
		Materials:       usedMats,
		Bounds:          bounds,
		HasUVs:          hasUVs,
		HasTangents:     hasTangents,
		HasVertexColors: hasVColors,
	}
	return sc, stats, nil
}

func applyRuinsScaleAndGround(builders []*ruinsMeshBuilder, scale float64) {
	minY := math.Inf(1)
	for _, b := range builders {
		for _, p := range b.Pos {
			y := float64(p.Y) * scale
			if y < minY {
				minY = y
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}
	for _, b := range builders {
		for i := range b.Pos {
			b.Pos[i].X = float32(float64(b.Pos[i].X) * scale)
			b.Pos[i].Y = float32(float64(b.Pos[i].Y)*scale - minY)
			b.Pos[i].Z = float32(float64(b.Pos[i].Z) * scale)
			b.Uv[i].X = float32(float64(b.Uv[i].X) * scale)
			b.Uv[i].Y = float32(float64(b.Uv[i].Y) * scale)
		}
	}
}

// bakeRuinsVertexColors bakes weathering masks into COLOR_0 for every part:
//   - R: upward-facing moss mask (scaled by moss in [0,1] and upward normal)
//   - G: ground-contact dirt/dampness gradient (strongest near Y = 0)
//   - B: edge chip/wear curvature (higher on exposed edges, corners, and fracture ridges)
//   - A: cavity AO (lower in recessed joints, undersides, and crevices; higher on exposed tops)
func bakeRuinsVertexColors(parts []scenemodel.Part, bounds scenecore4.Box, moss float64, noiseSeed uint64) {
	totalH := max(0.25, bounds.Max[1]-bounds.Min[1])
	dampH := max(0.32, totalH*0.28)

	// Build quantized spatial weld buckets across all parts to estimate local edge curvature & concavity.
	type weldKey struct{ x, y, z int32 }
	type weldAccum struct {
		nx, ny, nz float64
		count      int
		minDot     float64
	}
	const weldScale = 200.0 // 5mm quantization
	buckets := make(map[weldKey]*weldAccum, 2048)

	for pi := range parts {
		m := &parts[pi].Mesh
		for i, p := range m.Positions {
			n := m.Normals[i]
			k := weldKey{
				x: int32(math.Round(float64(p.X) * weldScale)),
				y: int32(math.Round(float64(p.Y) * weldScale)),
				z: int32(math.Round(float64(p.Z) * weldScale)),
			}
			acc := buckets[k]
			if acc == nil {
				acc = &weldAccum{minDot: 1.0}
				buckets[k] = acc
			}
			acc.nx += float64(n.X)
			acc.ny += float64(n.Y)
			acc.nz += float64(n.Z)
			acc.count++
		}
	}

	// Second pass: compute minimum dot product against welded average normal to detect sharp corners/edges.
	for pi := range parts {
		m := &parts[pi].Mesh
		for i, p := range m.Positions {
			n := m.Normals[i]
			k := weldKey{
				x: int32(math.Round(float64(p.X) * weldScale)),
				y: int32(math.Round(float64(p.Y) * weldScale)),
				z: int32(math.Round(float64(p.Z) * weldScale)),
			}
			acc := buckets[k]
			avgN := scenescatter.CVecNormalize([3]float64{acc.nx, acc.ny, acc.nz})
			d := avgN[0]*float64(n.X) + avgN[1]*float64(n.Y) + avgN[2]*float64(n.Z)
			if d < acc.minDot {
				acc.minDot = d
			}
		}
	}

	cx := 0.5 * (bounds.Min[0] + bounds.Max[0])
	cz := 0.5 * (bounds.Min[2] + bounds.Max[2])
	maxR := max(0.25, math.Hypot(bounds.Max[0]-bounds.Min[0], bounds.Max[2]-bounds.Min[2])*0.5)

	for pi := range parts {
		m := &parts[pi].Mesh
		nVerts := len(m.Positions)
		colors := make([]math3d.Vec4, nVerts)
		for i, p := range m.Positions {
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			n := m.Normals[i]
			ny := float64(n.Y)

			// Organic noise modulation at world position.
			nVal := 0.5 + 0.5*RockFBM([3]float64{px * 1.9, py * 1.9, pz * 1.9}, 3, noiseSeed)
			fineVal := 0.5 + 0.5*RockFBM([3]float64{px * 5.2, py * 5.2, pz * 5.2}, 2, noiseSeed^0x314159)

			// R: Upward-facing moss mask.
			upFactor := RockSmoothStep(0.15, 0.90, ny)
			rMoss := scenecore1.Clamp01(moss * upFactor * (0.68 + 0.32*nVal))

			// G: Ground-contact dirt / dampness gradient.
			gDirt := scenecore1.Clamp01(math.Exp(-max(0.0, py)/dampH) * (0.76 + 0.24*nVal))

			// B: Edge chip / wear curvature from welded normal divergence + fine chipping.
			k := weldKey{
				x: int32(math.Round(px * weldScale)),
				y: int32(math.Round(py * weldScale)),
				z: int32(math.Round(pz * weldScale)),
			}
			acc := buckets[k]
			// Sharp crease/corner has lower minDot -> higher edge sharpness.
			edgeSharp := scenecore1.Clamp01((1.0 - acc.minDot) * 1.45)
			bCurv := scenecore1.Clamp01(0.15*fineVal + 0.85*edgeSharp*(0.72+0.28*fineVal))

			// A: Cavity AO (darkened near ground contact, undersides, and inner recesses; bright on outer tops).
			hFrac := scenecore1.Clamp01(py / totalH)
			radialFrac := scenecore1.Clamp01(math.Hypot(px-cx, pz-cz) / maxR)
			skyAccess := 0.5 + 0.5*ny
			groundBounce := 0.52 + 0.48*RockSmoothStep(0.0, 0.22, hFrac)
			cavityPenalty := 0.14 * (1.0 - radialFrac) * (1.0 - hFrac)
			aAO := scenecore1.Clamp01((0.35+0.65*skyAccess)*groundBounce - cavityPenalty - 0.08*(1.0-nVal))

			colors[i] = math3d.Vec4{
				X: float32(rMoss),
				Y: float32(gDirt),
				Z: float32(bCurv),
				W: float32(aAO),
			}
		}
		parts[pi].VertexColors = colors
		parts[pi].Mesh.LinearColors = append(parts[pi].Mesh.LinearColors[:0], colors...)
	}
}

// ---------------------------------------------------------------------------
// 1. broken-pillar
// ---------------------------------------------------------------------------

func buildRuinBrokenPillar(bs *ruinsBuilderSet, norm resolvedRuinsSpec, rng *RockRNG, noiseSeed uint64) {
	H := norm.height
	rShaft := max(0.24, H*0.115)
	plinthW := rShaft * 1.65

	// 3-tier stepped classical plinth.
	t1H := H * 0.065
	t2H := H * 0.055
	t3H := H * 0.045
	bs.trim.AddBox(-plinthW, plinthW, 0, t1H, -plinthW, plinthW)
	bs.stone.AddTaperedBox(0, 0, t1H, t1H+t2H, plinthW*0.92, plinthW*0.92, plinthW*0.84, plinthW*0.84)
	bs.trim.AddTaperedBox(0, 0, t1H+t2H, t1H+t2H+t3H, plinthW*0.80, plinthW*0.80, rShaft*1.12, rShaft*1.12)

	baseTop := t1H + t2H + t3H
	flutes := 14
	if norm.era == RuinEraGreek {
		flutes = 16
	}

	fractured := norm.damage > 0.02
	shaftTop := H - H*0.09 // room for intact capital
	if fractured {
		// Damage lowers the surviving column shaft height and steepens the diagonal shear.
		shaftTop = baseTop + (H-baseTop)*(1.0-0.64*norm.damage)
	}
	shearDir := rng.RangeFloat(0, 2*math.Pi)
	shearMag := (0.28 + 0.65*norm.damage)
	shearX := math.Cos(shearDir) * shearMag
	shearZ := math.Sin(shearDir) * shearMag
	jagAmp := rShaft * (0.18 + 0.36*norm.damage)

	bs.stone.addFlutedShaft(
		0, 0, baseTop, shaftTop,
		rShaft, rShaft*0.90,
		flutes, 0.075,
		fractured, shearX, shearZ, jagAmp, noiseSeed,
	)

	// Intact classical capital when damage is near zero.
	if !fractured {
		capH := H * 0.09
		bs.trim.AddTaperedBox(0, 0, shaftTop, shaftTop+capH*0.55, rShaft*0.92, rShaft*0.92, rShaft*1.32, rShaft*1.32)
		bs.trim.AddBox(-rShaft*1.38, rShaft*1.38, shaftTop+capH*0.55, shaftTop+capH, -rShaft*1.38, rShaft*1.38)
	}

	// Obsidian era: glowing volcanic crack ribs embedded along plinth sides.
	if norm.palette.hasLavaCracks {
		crackW := plinthW * 0.06
		bs.emissive.AddBox(-crackW, crackW, t1H*0.2, t1H+t2H*0.9, plinthW*0.88, plinthW*1.01)
		bs.emissive.AddBox(-crackW, crackW, t1H*0.2, t1H+t2H*0.9, -plinthW*1.01, -plinthW*0.88)
	}

	// Fallen column drums when damaged.
	drumCount := 0
	if norm.damage >= 0.15 {
		drumCount = 1 + int(math.Floor(norm.damage*2.4))
	}
	for i := range drumCount {
		ang := shearDir + rng.Signed(0.75) + float64(i)*1.35
		dist := plinthW*1.35 + rShaft*1.1*float64(i) + rng.RangeFloat(0.15, 0.55)
		dx := math.Cos(ang) * dist
		dz := math.Sin(ang) * dist
		drumLen := rShaft * rng.RangeFloat(1.3, 2.2)
		drumR := rShaft * rng.RangeFloat(0.86, 0.96)
		yaw := ang + math.Pi*0.5 + rng.Signed(0.5)
		tilt := rng.Signed(0.08)
		bs.stone.addFallenDrum(dx, dz, drumR, drumLen, yaw, tilt, flutes)
		bs.rubbleCount++
	}

	// Scattered rubble chunks around plinth base.
	rubbleN := int(math.Round(norm.damage * 10.0))
	for i := range rubbleN {
		ang := rng.RangeFloat(0, 2*math.Pi)
		dist := plinthW*1.05 + rng.RangeFloat(0.1, plinthW*1.35)
		rr := rShaft * rng.RangeFloat(0.18, 0.42)
		bs.rubble.addRubbleChunk(math.Cos(ang)*dist, 0, math.Sin(ang)*dist, rr, rng, noiseSeed+uint64(i+1)*97)
		bs.rubbleCount++
	}
}

// ---------------------------------------------------------------------------
// 2. ruined-arch
// ---------------------------------------------------------------------------

func buildRuinArch(bs *ruinsBuilderSet, norm resolvedRuinsSpec, rng *RockRNG, noiseSeed uint64) {
	H := norm.height
	span := H * 0.56
	halfSpan := span * 0.5
	pierW := max(0.38, H*0.16)
	pierD := pierW * 1.15
	springY := H * 0.58
	archR := halfSpan
	archThick := pierW * 0.85

	// Twin weathered piers with stepped bases and impost capitals.
	for _, side := range []float64{-1, 1} {
		px := side * (halfSpan + pierW*0.5)
		baseH := H * 0.08
		bs.trim.AddBox(px-pierW*0.62, px+pierW*0.62, 0, baseH, -pierD*0.62, pierD*0.62)

		// Coursed masonry pier blocks.
		courses := 5
		courseH := (springY - baseH - H*0.06) / float64(courses)
		for ci := range courses {
			y0 := baseH + float64(ci)*courseH
			y1 := y0 + courseH - 0.012
			jitX := rng.Signed(0.015 * norm.damage)
			jitZ := rng.Signed(0.015 * norm.damage)
			bs.stone.AddBox(px-pierW*0.5+jitX, px+pierW*0.5+jitX, y0, y1, -pierD*0.5+jitZ, pierD*0.5+jitZ)
		}

		// Impost capital molding.
		impY0 := springY - H*0.06
		bs.trim.AddTaperedBox(px, 0, impY0, springY, pierW*0.52, pierD*0.52, pierW*0.62, pierD*0.60)

		if norm.palette.hasLavaCracks {
			bs.emissive.AddBox(px-0.025, px+0.025, baseH, impY0, pierD*0.48, pierD*0.52)
		}
	}

	// Voussoir stone arch blocks along semicircular curve (index 0..nVous-1, middle is keystone).
	nVous := 11
	midIdx := nVous / 2
	rMid := archR + archThick*0.5
	arcStep := math.Pi / float64(nVous)

	// Collapse threshold: higher damage drops blocks near the crown.
	collapseRadius := int(math.Floor(norm.damage * 4.5))
	fallenVous := 0

	for i := range nVous {
		distFromKey := scenesculpt.AbsInt(i - midIdx)
		// Drop blocks near crown when damage is high; keep at least 2 springing blocks on each pier.
		if norm.damage > 0.30 && distFromKey < collapseRadius && i >= 2 && i <= nVous-3 {
			// Place collapsed voussoir as fallen stone near base.
			fx := rng.Signed(halfSpan * 1.15)
			fz := rng.Signed(pierD * 1.4)
			fy := archThick * 0.35
			bs.rubble.AddOrientedBox(
				[3]float64{fx, fy, fz},
				archThick*0.45, archThick*0.32, pierD*0.42,
				rng.Signed(0.4), rng.RangeFloat(0, math.Pi), rng.Signed(0.35),
			)
			fallenVous++
			bs.rubbleCount++
			continue
		}

		ang := math.Pi - (float64(i)+0.5)*arcStep
		cx := math.Cos(ang) * rMid
		cy := springY + math.Sin(ang)*rMid

		isKeystone := i == midIdx
		radialH := archThick * 0.5
		tangW := rMid * arcStep * 0.48
		depthH := pierD * 0.48
		target := &bs.stone

		if isKeystone {
			// Slightly oversized, chipped keystone at the crown.
			radialH *= 1.24 - 0.14*norm.damage
			tangW *= 1.12
			depthH *= 1.08
			target = &bs.trim
		}

		tilt := rng.Signed(0.06 * norm.damage)
		target.AddOrientedBox(
			[3]float64{cx, cy, 0},
			radialH, tangW, depthH,
			0, 0, ang+tilt,
		)
	}

	// Scattered rubble chunks around both pier bases.
	rubbleN := int(math.Round(norm.damage*9.0)) + fallenVous
	for i := range rubbleN {
		side := -1.0
		if i%2 == 1 {
			side = 1.0
		}
		rx := side*halfSpan*rng.RangeFloat(0.2, 1.45) + rng.Signed(0.35)
		rz := rng.Signed(pierD * 1.6)
		rr := pierW * rng.RangeFloat(0.16, 0.38)
		bs.rubble.addRubbleChunk(rx, 0, rz, rr, rng, noiseSeed+uint64(i+1)*131)
		bs.rubbleCount++
	}
}

// ---------------------------------------------------------------------------
// 3. obelisk
// ---------------------------------------------------------------------------

func buildRuinObelisk(bs *ruinsBuilderSet, norm resolvedRuinsSpec, rng *RockRNG, noiseSeed uint64) {
	H := norm.height
	baseW := max(0.36, H*0.13)
	pedW := baseW * 1.65

	// 3-tier stepped pedestal.
	p1H := H * 0.055
	p2H := H * 0.085
	p3H := H * 0.040
	bs.trim.AddBox(-pedW, pedW, 0, p1H, -pedW, pedW)
	bs.stone.AddTaperedBox(0, 0, p1H, p1H+p2H, pedW*0.86, pedW*0.86, pedW*0.78, pedW*0.78)
	bs.trim.AddBox(-pedW*0.82, pedW*0.82, p1H+p2H, p1H+p2H+p3H, -pedW*0.82, pedW*0.82)

	shaftY0 := p1H + p2H + p3H
	capH := H * 0.14
	shaftY1 := H - capH

	// Recessed rune band splits the shaft into lower, recessed band, and upper sections.
	bandY0 := shaftY0 + (shaftY1-shaftY0)*0.56
	bandY1 := bandY0 + (shaftY1-shaftY0)*0.11

	taperAt := func(y float64) float64 {
		u := scenecore1.Clamp01((y - shaftY0) / max(1e-6, shaftY1-shaftY0))
		return baseW * (1.0 - 0.36*u)
	}

	wBot := taperAt(shaftY0)
	wBand0 := taperAt(bandY0)
	wBand1 := taperAt(bandY1)
	wTop := taperAt(shaftY1)

	// Lower monolithic shaft.
	bs.stone.AddTaperedBox(0, 0, shaftY0, bandY0, wBot, wBot, wBand0, wBand0)
	// Recessed rune band core (inset by 10%).
	bs.trim.AddTaperedBox(0, 0, bandY0, bandY1, wBand0*0.90, wBand0*0.90, wBand1*0.90, wBand1*0.90)

	// Carved glowing rune glyphs around all 4 faces of the recessed band.
	bandMidW := 0.5*(wBand0+wBand1)*0.93 + 0.012
	glyphH := (bandY1 - bandY0) * 0.62
	glyphY0 := bandY0 + (bandY1-bandY0-glyphH)*0.5
	glyphY1 := glyphY0 + glyphH
	for _, s := range []float64{-0.45, 0.0, 0.45} {
		gw := bandMidW * 0.14
		off := s * bandMidW
		// +Z and -Z faces
		bs.emissive.AddBox(off-gw, off+gw, glyphY0, glyphY1, bandMidW-0.015, bandMidW+0.018)
		bs.emissive.AddBox(off-gw, off+gw, glyphY0, glyphY1, -bandMidW-0.018, -bandMidW+0.015)
		// +X and -X faces
		bs.emissive.AddBox(bandMidW-0.015, bandMidW+0.018, glyphY0, glyphY1, off-gw, off+gw)
		bs.emissive.AddBox(-bandMidW-0.018, -bandMidW+0.015, glyphY0, glyphY1, off-gw, off+gw)
	}

	// Upper monolithic shaft.
	bs.stone.AddTaperedBox(0, 0, bandY1, shaftY1, wBand1, wBand1, wTop, wTop)

	// Pyramidal cap (pyramidion) — slightly chipped/truncated when damage is high.
	if norm.damage > 0.60 {
		truncY := shaftY1 + capH*(1.0-0.38*(norm.damage-0.60)/0.40)
		bs.trim.AddTaperedBox(0, 0, shaftY1, truncY, wTop, wTop, wTop*0.32, wTop*0.32)
	} else {
		bs.trim.AddPyramid(0, 0, shaftY1, shaftY1+capH, wTop, wTop)
	}

	// Obsidian lava crack seam down shaft.
	if norm.palette.hasLavaCracks {
		bs.emissive.AddBox(-0.02, 0.02, shaftY0+0.1, bandY0-0.05, wBot*0.90, wBot*1.01)
		bs.emissive.AddBox(-0.02, 0.02, shaftY0+0.1, bandY0-0.05, -wBot*1.01, -wBot*0.90)
	}

	// Chipped base rubble scaled by damage.
	rubbleN := int(math.Round(norm.damage * 8.0))
	for i := range rubbleN {
		ang := rng.RangeFloat(0, 2*math.Pi)
		dist := pedW*1.08 + rng.RangeFloat(0.05, pedW*0.95)
		rr := baseW * rng.RangeFloat(0.18, 0.42)
		bs.rubble.addRubbleChunk(math.Cos(ang)*dist, 0, math.Sin(ang)*dist, rr, rng, noiseSeed+uint64(i+1)*149)
		bs.rubbleCount++
	}
}

// ---------------------------------------------------------------------------
// 4. altar
// ---------------------------------------------------------------------------

func buildRuinAltar(bs *ruinsBuilderSet, norm resolvedRuinsSpec, rng *RockRNG, noiseSeed uint64) {
	H := norm.height
	daisW := max(1.6, H*1.35)
	daisD := daisW * 0.85

	// 3-tier stepped ceremonial dais.
	s1H := H * 0.14
	s2H := H * 0.14
	s3H := H * 0.12
	bs.stone.AddBox(-daisW, daisW, 0, s1H, -daisD, daisD)
	bs.trim.AddBox(-daisW*0.86, daisW*0.86, s1H, s1H+s2H, -daisD*0.86, daisD*0.86)
	bs.stone.AddBox(-daisW*0.74, daisW*0.74, s1H+s2H, s1H+s2H+s3H, -daisD*0.74, daisD*0.74)

	daisTop := s1H + s2H + s3H

	// Glowing rune ring inlaid flush on top dais around the central altar.
	ringR := min(daisW, daisD) * 0.56
	ringW := max(0.04, ringR*0.07)
	ringSegs := 20
	for i := range ringSegs {
		// Higher damage breaks/dims a few ring segments.
		if norm.damage > 0.35 && rng.Float64() < norm.damage*0.32 {
			continue
		}
		a0 := 2.0 * math.Pi * float64(i) / float64(ringSegs)
		a1 := 2.0 * math.Pi * (float64(i) + 0.72) / float64(ringSegs)
		am := 0.5 * (a0 + a1)
		segLen := ringR * (a1 - a0) * 0.5
		cx := math.Cos(am) * ringR
		cz := math.Sin(am) * ringR
		bs.emissive.AddOrientedBox(
			[3]float64{cx, daisTop + 0.012, cz},
			ringW*0.5, 0.012, segLen,
			0, -am, 0,
		)
	}

	// Carved sacrificial/magic altar slab at center.
	slabW := daisW * 0.36
	slabD := daisD * 0.28
	altarTop := H
	pedTop := daisTop + (altarTop-daisTop)*0.72

	// Twin carved stone supports + central core.
	bs.stone.AddTaperedBox(-slabW*0.62, 0, daisTop, pedTop, slabW*0.24, slabD*0.78, slabW*0.20, slabD*0.70)
	bs.stone.AddTaperedBox(slabW*0.62, 0, daisTop, pedTop, slabW*0.24, slabD*0.78, slabW*0.20, slabD*0.70)
	bs.trim.AddBox(-slabW*0.44, slabW*0.44, daisTop, pedTop-0.02, -slabD*0.55, slabD*0.55)

	// Beveled overhanging sacrificial tabletop.
	tableThick := altarTop - pedTop
	bs.trim.AddTaperedBox(0, 0, pedTop, pedTop+tableThick*0.45, slabW*0.92, slabD*0.90, slabW*1.06, slabD*1.04)
	bs.stone.AddBox(-slabW*1.06, slabW*1.06, pedTop+tableThick*0.45, altarTop, -slabD*1.04, slabD*1.04)
	// Glowing carved channel on tabletop.
	bs.emissive.AddBox(-slabW*0.68, slabW*0.68, altarTop-0.005, altarTop+0.016, -slabD*0.10, slabD*0.10)

	// 4 corner braziers on the top dais.
	bxOff := daisW * 0.62
	bzOff := daisD * 0.60
	brazH := (altarTop - daisTop) * 0.72
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx, cz := sx*bxOff, sz*bzOff
			tiltX := rng.Signed(0.08 * norm.damage)
			tiltZ := rng.Signed(0.08 * norm.damage)
			bs.trim.addOrientedTaperedBox(
				[3]float64{cx, daisTop + brazH*0.38, cz},
				brazH*0.38, 0.14, 0.14, 0.10, 0.10, tiltX, 0, tiltZ,
			)
			// Fire bowl.
			bowlY := daisTop + brazH*0.86
			bs.rubble.addOrientedTaperedBox(
				[3]float64{cx, bowlY, cz},
				brazH*0.14, 0.11, 0.11, 0.21, 0.21, tiltX, 0, tiltZ,
			)
			// Glowing embers inside bowl.
			bs.emissive.AddOrientedBox(
				[3]float64{cx, bowlY + brazH*0.10, cz},
				0.13, 0.045, 0.13, tiltX, rng.RangeFloat(0, math.Pi), tiltZ,
			)
		}
	}

	// Scattered weathering rubble at dais base.
	rubbleN := int(math.Round(norm.damage * 7.0))
	for i := range rubbleN {
		ang := rng.RangeFloat(0, 2*math.Pi)
		rx := math.Cos(ang) * (daisW * rng.RangeFloat(0.95, 1.35))
		rz := math.Sin(ang) * (daisD * rng.RangeFloat(0.95, 1.35))
		rr := H * rng.RangeFloat(0.07, 0.16)
		bs.rubble.addRubbleChunk(rx, 0, rz, rr, rng, noiseSeed+uint64(i+1)*163)
		bs.rubbleCount++
	}
}

// ---------------------------------------------------------------------------
// 5. stone-circle
// ---------------------------------------------------------------------------

func buildRuinStoneCircle(bs *ruinsBuilderSet, norm resolvedRuinsSpec, rng *RockRNG, noiseSeed uint64) {
	H := norm.height
	circleR := max(2.2, H*0.85)
	bays := 6
	sarsenW := H * 0.16
	sarsenD := H * 0.11
	lintelH := H * 0.14
	uprightH := H - lintelH

	for bi := range bays {
		bayAng := 2.0 * math.Pi * float64(bi) / float64(bays)
		halfSpread := (math.Pi / float64(bays)) * 0.44

		// Decide whether this trilithon bay is intact, tilted, or collapsed.
		bayRoll := rng.Float64()
		lintelFallen := norm.damage > 0.20 && bayRoll < norm.damage*0.75

		var leftTop, rightTop [3]float64
		for si, side := range []float64{-1, 1} {
			ang := bayAng + side*halfSpread
			ux := math.Cos(ang) * circleR
			uz := math.Sin(ang) * circleR

			// Individual sarsen height and tilt controlled by damage.
			hFrac := 1.0
			if lintelFallen && rng.Float64() < norm.damage*0.65 {
				hFrac = rng.RangeFloat(0.45, 0.85)
			}
			sh := uprightH * hFrac
			tiltRad := rng.Signed(0.24 * norm.damage)
			tiltTan := rng.Signed(0.14 * norm.damage)

			// Place tapered megalith sarsen facing radial direction.
			center := [3]float64{ux, sh * 0.5, uz}
			bs.stone.addOrientedTaperedBox(
				center,
				sh*0.5, sarsenD*0.5, sarsenW*0.5, sarsenD*0.40, sarsenW*0.42,
				tiltTan, -ang, tiltRad,
			)
			topPt := RuinsTransform([3]float64{0, sh * 0.5, 0}, center, tiltTan, -ang, tiltRad)
			if si == 0 {
				leftTop = topPt
			} else {
				rightTop = topPt
			}
		}

		// Lintel spanning across the pair of uprights (or fallen nearby).
		lintelLen := circleR * halfSpread * 2.45
		if !lintelFallen {
			mid := [3]float64{
				0.5 * (leftTop[0] + rightTop[0]),
				0.5*(leftTop[1]+rightTop[1]) + lintelH*0.46,
				0.5 * (leftTop[2] + rightTop[2]),
			}
			bs.trim.AddOrientedBox(
				mid,
				sarsenD*0.58, lintelH*0.5, lintelLen*0.5,
				rng.Signed(0.03*norm.damage), -bayAng, rng.Signed(0.03*norm.damage),
			)
		} else {
			// Fallen lintel resting on the ground slightly outside/inside the ring.
			fallR := circleR + rng.Signed(H*0.32)
			fx := math.Cos(bayAng) * fallR
			fz := math.Sin(bayAng) * fallR
			bs.trim.AddOrientedBox(
				[3]float64{fx, lintelH * 0.5, fz},
				sarsenD*0.55, lintelH*0.5, lintelLen*0.46,
				rng.Signed(0.08), -bayAng+rng.Signed(0.45), rng.Signed(0.06),
			)
			bs.rubbleCount++
		}
	}

	// Central low weathered monolith / altar stone.
	bs.trim.AddOrientedBox(
		[3]float64{0, H * 0.08, 0},
		H*0.22, H*0.08, H*0.14,
		rng.Signed(0.04*norm.damage), rng.RangeFloat(0, math.Pi), rng.Signed(0.04*norm.damage),
	)
	if norm.palette.hasLavaCracks {
		bs.emissive.AddBox(-H*0.16, H*0.16, H*0.155, H*0.17, -0.03, 0.03)
	}

	// Scattered megalith rubble chunks.
	rubbleN := int(math.Round(norm.damage * 10.0))
	for i := range rubbleN {
		ang := rng.RangeFloat(0, 2*math.Pi)
		dist := circleR * rng.RangeFloat(0.45, 1.32)
		rr := H * rng.RangeFloat(0.06, 0.14)
		bs.rubble.addRubbleChunk(math.Cos(ang)*dist, 0, math.Sin(ang)*dist, rr, rng, noiseSeed+uint64(i+1)*179)
		bs.rubbleCount++
	}
}

// ---------------------------------------------------------------------------
// 6. collapsed-wall
// ---------------------------------------------------------------------------

func buildRuinCollapsedWall(bs *ruinsBuilderSet, norm resolvedRuinsSpec, rng *RockRNG, noiseSeed uint64) {
	H := norm.height
	W := max(2.8, H*1.45)
	D := max(0.45, H*0.20)
	courses := 7
	cols := 8
	courseH := (H * 0.82) / float64(courses)
	blockW := W / float64(cols)

	// Jagged stepped collapse profile along X (breach near center-right).
	breachCenter := rng.RangeFloat(-0.18, 0.22) * W
	maxCoursesAt := func(x float64) int {
		if norm.damage <= 0.02 {
			return courses
		}
		dist := math.Abs(x-breachCenter) / (W * 0.5)
		// Deeper breach in the middle, jagged steps toward ends.
		drop := norm.damage * (0.78*math.Exp(-dist*dist*2.2) + 0.25*RockFBM([3]float64{x * 1.4, 0.5, 0.2}, 2, noiseSeed))
		keep := int(math.Round(float64(courses) * scenecore1.Clamp01(1.0-drop)))
		return max(1, min(courses, keep))
	}

	// Foundation footing plinth.
	bs.trim.AddBox(-W*0.52, W*0.52, 0, courseH*0.55, -D*0.62, D*0.62)
	footY := courseH * 0.55

	// Staggered coursed ashlar masonry blocks.
	for row := range courses {
		stagger := 0.0
		if row%2 == 1 {
			stagger = blockW * 0.5
		}
		y0 := footY + float64(row)*courseH
		y1 := y0 + courseH - 0.012
		for col := -1; col <= cols; col++ {
			x0 := -W*0.5 + float64(col)*blockW + stagger
			x1 := x0 + blockW - 0.014
			if x1 <= -W*0.5+0.05 || x0 >= W*0.5-0.05 {
				continue
			}
			x0 = max(x0, -W*0.5)
			x1 = min(x1, W*0.5)
			midX := 0.5 * (x0 + x1)
			if row >= maxCoursesAt(midX) {
				continue
			}
			jitZ := rng.Signed(0.022 * (0.3 + norm.damage))
			bs.stone.AddBox(x0, x1, y0, y1, -D*0.5+jitZ, D*0.5+jitZ)
		}
	}

	// Crenellations (merlons) along surviving full-height top sections.
	merlonCount := 5
	merlonW := (W / float64(merlonCount)) * 0.52
	merlonH := H * 0.18
	wallTop := footY + float64(courses)*courseH
	for mi := range merlonCount {
		mx := -W*0.5 + (float64(mi)+0.5)*(W/float64(merlonCount))
		if maxCoursesAt(mx) < courses {
			continue
		}
		if norm.damage > 0.15 && rng.Float64() < norm.damage*0.45 {
			continue
		}
		bs.trim.AddBox(mx-merlonW*0.5, mx+merlonW*0.5, wallTop, wallTop+merlonH, -D*0.54, D*0.54)
	}

	if norm.palette.hasLavaCracks {
		bs.emissive.AddBox(breachCenter-0.03, breachCenter+0.03, footY, footY+courseH*1.5, D*0.48, D*0.53)
	}

	// Base debris pile clustered around the breach and wall footings.
	rubbleN := int(math.Round(2 + norm.damage*14.0))
	if norm.damage <= 0.02 {
		rubbleN = 0
	}
	for i := range rubbleN {
		rx := breachCenter + rng.Signed(W*0.42)
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		rz := side * (D*0.62 + rng.RangeFloat(0.05, D*1.65))
		rr := D * rng.RangeFloat(0.22, 0.52)
		bs.rubble.addRubbleChunk(rx, 0, rz, rr, rng, noiseSeed+uint64(i+1)*197)
		bs.rubbleCount++
	}
}

// ---------------------------------------------------------------------------
// 7. brazier
// ---------------------------------------------------------------------------

func buildRuinBrazier(bs *ruinsBuilderSet, norm resolvedRuinsSpec, rng *RockRNG, noiseSeed uint64) {
	H := norm.height
	bowlR := max(0.32, H*0.34)
	bowlY0 := H * 0.56
	bowlY1 := H * 0.88
	legFootR := bowlR * 1.15

	// 3 splayed carved tripod legs with foot pads resting on Y = 0.
	legW := bowlR * 0.16
	legD := bowlR * 0.14
	for i := range 3 {
		ang := 2.0*math.Pi*float64(i)/3.0 + rng.Signed(0.06*norm.damage)
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Foot pad resting on Y = 0.
		fx, fz := ca*legFootR, sa*legFootR
		bs.rubble.AddOrientedBox(
			[3]float64{fx, H * 0.035, fz},
			legW*0.85, H*0.035, legD*0.85,
			0, -ang, 0,
		)

		// Angled tripod leg from foot pad up to bowl rim support.
		topR := bowlR * 0.78
		tx, tz := ca*topR, sa*topR
		dx := tx - fx
		dy := bowlY0 - H*0.04
		dz := tz - fz
		legLen := math.Sqrt(dx*dx + dy*dy + dz*dz)
		slopeAngle := math.Atan2(math.Hypot(dx, dz), dy)
		mid := [3]float64{0.5 * (fx + tx), 0.5 * (H*0.04 + bowlY0), 0.5 * (fz + tz)}
		bs.rubble.AddOrientedBox(
			mid,
			legD*0.5, legLen*0.52, legW*0.5,
			0, -ang, slopeAngle+rng.Signed(0.05*norm.damage),
		)
	}

	// Decorative ring collar uniting the 3 legs mid-height.
	collarY := H * 0.34
	collarR := bowlR * 0.82
	collarSegs := 12
	for i := range collarSegs {
		a0 := 2.0 * math.Pi * float64(i) / float64(collarSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(collarSegs)
		am := 0.5 * (a0 + a1)
		segLen := collarR * (a1 - a0) * 0.55
		bs.trim.AddOrientedBox(
			[3]float64{math.Cos(am) * collarR, collarY, math.Sin(am) * collarR},
			legD*0.42, H*0.038, segLen,
			0, -am, 0,
		)
	}

	// Carved fluted/faceted fire bowl (outer flared shell + thick rim + inner recessed bed).
	bowlTiltX := rng.Signed(0.07 * norm.damage)
	bowlTiltZ := rng.Signed(0.07 * norm.damage)
	bowlSegs := 12
	rBot := bowlR * 0.48
	rTop := bowlR
	rInner := bowlR * 0.84
	bedY := bowlY0 + (bowlY1-bowlY0)*0.42

	xformBowl := func(p [3]float64) [3]float64 {
		rel := [3]float64{p[0], p[1] - bowlY0, p[2]}
		return RuinsTransform(rel, [3]float64{0, bowlY0, 0}, bowlTiltX, 0, bowlTiltZ)
	}

	for i := range bowlSegs {
		a0 := 2.0 * math.Pi * float64(i) / float64(bowlSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(bowlSegs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		ob0 := xformBowl([3]float64{rBot * c0, bowlY0, -rBot * s0})
		ob1 := xformBowl([3]float64{rBot * c1, bowlY0, -rBot * s1})
		ot1 := xformBowl([3]float64{rTop * c1, bowlY1, -rTop * s1})
		ot0 := xformBowl([3]float64{rTop * c0, bowlY1, -rTop * s0})

		it0 := xformBowl([3]float64{rInner * c0, bowlY1, -rInner * s0})
		it1 := xformBowl([3]float64{rInner * c1, bowlY1, -rInner * s1})
		ib0 := xformBowl([3]float64{rBot * 0.85 * c0, bedY, -rBot * 0.85 * s0})
		ib1 := xformBowl([3]float64{rBot * 0.85 * c1, bedY, -rBot * 0.85 * s1})

		// Outer flared wall.
		e1 := [3]float64{ob1[0] - ob0[0], ob1[1] - ob0[1], ob1[2] - ob0[2]}
		e2 := [3]float64{ot0[0] - ob0[0], ot0[1] - ob0[1], ot0[2] - ob0[2]}
		bs.stone.AddQuad(ob0, ob1, ot1, ot0, scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2)))

		// Bottom underside cap.
		botC := xformBowl([3]float64{0, bowlY0, 0})
		bs.stone.AddTri(botC, ob1, ob0, [3]float64{0, -1, 0})

		// Thick top rim.
		bs.trim.AddQuad(ot0, ot1, it1, it0, [3]float64{0, 1, 0})

		// Inner sloped pit wall.
		ie1 := [3]float64{it1[0] - it0[0], it1[1] - it0[1], it1[2] - it0[2]}
		ie2 := [3]float64{ib0[0] - it0[0], ib0[1] - it0[1], ib0[2] - it0[2]}
		bs.rubble.AddQuad(it0, it1, ib1, ib0, scenescatter.CVecNormalize(scenescatter.SVecCross(ie1, ie2)))

		// Glowing ember bed disk.
		bedC := xformBowl([3]float64{0, bedY + 0.03, 0})
		bs.emissive.AddTri(bedC, ib0, ib1, [3]float64{0, 1, 0})
	}

	// Stacked glowing coals & charred ember chunks heaped inside the bowl.
	coalCount := 12
	for i := range coalCount {
		ang := rng.RangeFloat(0, 2*math.Pi)
		rad := bowlR * rng.RangeFloat(0.0, 0.55)
		cx := math.Cos(ang) * rad
		cz := math.Sin(ang) * rad
		cy := bedY + (1.0-rad/bowlR)*H*0.12
		cr := bowlR * rng.RangeFloat(0.10, 0.20)
		target := &bs.emissive
		if i%3 == 0 {
			target = &bs.rubble
		}
		target.addRubbleChunk(cx, cy, cz, cr, rng, noiseSeed+uint64(i+1)*211)
	}

	// Spilled coal/stone rubble at tripod base when damaged.
	rubbleN := int(math.Round(norm.damage * 6.0))
	for i := range rubbleN {
		ang := rng.RangeFloat(0, 2*math.Pi)
		dist := legFootR * rng.RangeFloat(0.55, 1.35)
		rr := bowlR * rng.RangeFloat(0.10, 0.22)
		bs.rubble.addRubbleChunk(math.Cos(ang)*dist, 0, math.Sin(ang)*dist, rr, rng, noiseSeed+uint64(i+1)*223)
		bs.rubbleCount++
	}
}
