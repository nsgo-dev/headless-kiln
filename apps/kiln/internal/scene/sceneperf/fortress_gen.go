package sceneperf

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural medieval fortress pieces for BuildFortress.
const (
	FortressPieceKeep        = "keep"
	FortressPieceGatehouse   = "gatehouse"
	FortressPieceCornerTower = "corner-tower"
	FortressPieceCurtainWall = "curtain-wall"
	FortressPieceBarbican    = "barbican"
	FortressPieceFortress    = "fortress"
)

// Supported fortress material themes for BuildFortress.
const (
	FortressThemeStone     = "stone"
	FortressThemeSandstone = "sandstone"
	FortressThemeObsidian  = "obsidian"
	FortressThemeSnow      = "snow"
)

// Defaults for procedural fortress generation.
const (
	DefaultFortressPiece = FortressPieceFortress
	DefaultFortressTheme = FortressThemeStone
	DefaultFortressScale = 1.0
	DefaultFortressSeed  = int64(1)

	defaultFortressWallHeight  = 6.5
	defaultFortressTowerHeight = 12.0
)

// FortressPieces returns all 6 supported fortress pieces in canonical order.
func FortressPieces() []string {
	return []string{
		FortressPieceKeep,
		FortressPieceGatehouse,
		FortressPieceCornerTower,
		FortressPieceCurtainWall,
		FortressPieceBarbican,
		FortressPieceFortress,
	}
}

// FortressThemes returns all 4 supported fortress material themes in canonical order.
func FortressThemes() []string {
	return []string{
		FortressThemeStone,
		FortressThemeSandstone,
		FortressThemeObsidian,
		FortressThemeSnow,
	}
}

// FortressSpec configures procedural medieval castle, keep, gatehouse, curtain wall,
// barbican, or full walled citadel generation.
// Generated structures are grounded flush on Y = 0 with bottom-center pivot near (0, 0, 0).
type FortressSpec struct {
	Piece       string  `json:"piece,omitempty"`
	Theme       string  `json:"theme,omitempty"`
	Size        float64 `json:"size,omitempty"`
	WallHeight  float64 `json:"wallHeight,omitempty"`
	TowerHeight float64 `json:"towerHeight,omitempty"`
	Scale       float64 `json:"scale,omitempty"`
	Seed        int64   `json:"seed,omitempty"`
}

// FortressGateOpening describes the passable archway or entry portal opening dimensions.
type FortressGateOpening struct {
	Width  float64        `json:"width"`
	Height float64        `json:"height"`
	Depth  float64        `json:"depth"`
	Center [3]float64     `json:"center"`
	Bounds scenecore4.Box `json:"bounds"`
}

// FortressStats summarizes a generated procedural medieval fortress piece.
type FortressStats struct {
	Piece           string               `json:"piece"`
	Theme           string               `json:"theme"`
	Size            float64              `json:"size"`
	WallHeight      float64              `json:"wallHeight"`
	TowerHeight     float64              `json:"towerHeight"`
	Scale           float64              `json:"scale"`
	Seed            int64                `json:"seed"`
	Vertices        int                  `json:"vertices"`
	Triangles       int                  `json:"triangles"`
	Materials       []string             `json:"materials"`
	Bounds          scenecore4.Box       `json:"bounds"`
	CourtyardBounds *scenecore4.Box      `json:"courtyardBounds,omitempty"`
	RampartBounds   *scenecore4.Box      `json:"rampartBounds,omitempty"`
	GateOpening     *FortressGateOpening `json:"gateOpening,omitempty"`
	HasUVs          bool                 `json:"hasUVs"`
	HasTangents     bool                 `json:"hasTangents"`
}

type fortressThemePalette struct {
	stoneColor       string
	trimColor        string
	roofColor        string
	woodColor        string
	ironColor        string
	bannerColor      string
	snowColor        string
	emissiveColor    string
	stoneRoughness   float32
	stoneMetallic    float32
	trimRoughness    float32
	trimMetallic     float32
	roofRoughness    float32
	roofMetallic     float32
	emissiveStrength float32
	hasSnowCap       bool
	alwaysBraziers   bool
}

func paletteForFortressTheme(theme string) (fortressThemePalette, bool) {
	switch theme {
	case FortressThemeStone:
		return fortressThemePalette{
			stoneColor:       "#7d807d",
			trimColor:        "#5c605e",
			roofColor:        "#394654",
			woodColor:        "#5b3c24",
			ironColor:        "#2d3034",
			bannerColor:      "#9c2424",
			snowColor:        "#edf3f8",
			emissiveColor:    "#ff9a2e",
			stoneRoughness:   0.88,
			stoneMetallic:    0.0,
			trimRoughness:    0.82,
			trimMetallic:     0.04,
			roofRoughness:    0.72,
			roofMetallic:     0.08,
			emissiveStrength: 2.6,
		}, true
	case FortressThemeSandstone:
		return fortressThemePalette{
			stoneColor:       "#cfa975",
			trimColor:        "#b0854e",
			roofColor:        "#8c5434",
			woodColor:        "#6e4729",
			ironColor:        "#3e362e",
			bannerColor:      "#c4821c",
			snowColor:        "#f2e6cf",
			emissiveColor:    "#ffb340",
			stoneRoughness:   0.86,
			stoneMetallic:    0.0,
			trimRoughness:    0.78,
			trimMetallic:     0.03,
			roofRoughness:    0.76,
			roofMetallic:     0.04,
			emissiveStrength: 2.6,
		}, true
	case FortressThemeObsidian:
		return fortressThemePalette{
			stoneColor:       "#24222b",
			trimColor:        "#17151c",
			roofColor:        "#1e1826",
			woodColor:        "#332724",
			ironColor:        "#3c3846",
			bannerColor:      "#6b1838",
			snowColor:        "#3a3644",
			emissiveColor:    "#ff4a18",
			stoneRoughness:   0.42,
			stoneMetallic:    0.18,
			trimRoughness:    0.34,
			trimMetallic:     0.28,
			roofRoughness:    0.38,
			roofMetallic:     0.22,
			emissiveStrength: 3.6,
			alwaysBraziers:   true,
		}, true
	case FortressThemeSnow:
		return fortressThemePalette{
			stoneColor:       "#8a9299",
			trimColor:        "#636c75",
			roofColor:        "#415266",
			woodColor:        "#4e3828",
			ironColor:        "#2e343b",
			bannerColor:      "#234f8c",
			snowColor:        "#eff5fa",
			emissiveColor:    "#ffaa44",
			stoneRoughness:   0.84,
			stoneMetallic:    0.0,
			trimRoughness:    0.78,
			trimMetallic:     0.05,
			roofRoughness:    0.70,
			roofMetallic:     0.06,
			emissiveStrength: 2.8,
			hasSnowCap:       true,
		}, true
	default:
		return fortressThemePalette{}, false
	}
}

func defaultFortressSize(piece string) float64 {
	switch piece {
	case FortressPieceKeep:
		return 10.0
	case FortressPieceGatehouse:
		return 12.0
	case FortressPieceCornerTower:
		return 5.0
	case FortressPieceCurtainWall:
		return 12.0
	case FortressPieceBarbican:
		return 10.0
	case FortressPieceFortress:
		return 32.0
	default:
		return 12.0
	}
}

func defaultFortressTowerH(piece string) float64 {
	switch piece {
	case FortressPieceKeep:
		return 14.0
	case FortressPieceGatehouse:
		return 10.5
	case FortressPieceCornerTower:
		return 11.5
	case FortressPieceFortress:
		return 12.5
	default:
		return defaultFortressTowerHeight
	}
}

type resolvedFortressSpec struct {
	piece       string
	theme       string
	palette     fortressThemePalette
	size        float64
	wallHeight  float64
	towerHeight float64
	scale       float64
	seed        int64
}

func resolveFortressSpec(spec FortressSpec) (resolvedFortressSpec, error) {
	piece := strings.ToLower(strings.TrimSpace(spec.Piece))
	if piece == "" {
		piece = DefaultFortressPiece
	}
	validPiece := false
	for _, p := range FortressPieces() {
		if piece == p {
			validPiece = true
			break
		}
	}
	if !validPiece {
		return resolvedFortressSpec{}, fmt.Errorf("scene: unsupported fortress piece %q (want one of: %s)", spec.Piece, strings.Join(FortressPieces(), ", "))
	}

	theme := strings.ToLower(strings.TrimSpace(spec.Theme))
	if theme == "" {
		theme = DefaultFortressTheme
	}
	pal, ok := paletteForFortressTheme(theme)
	if !ok {
		return resolvedFortressSpec{}, fmt.Errorf("scene: unsupported fortress theme %q (want one of: %s)", spec.Theme, strings.Join(FortressThemes(), ", "))
	}

	size := spec.Size
	if size == 0 {
		size = defaultFortressSize(piece)
	}
	if !sceneprop.IsPositiveFinite(size) || size < 2.5 || size > 120.0 {
		return resolvedFortressSpec{}, fmt.Errorf("scene: fortress size must be between 2.5 and 120 metres, got %v", spec.Size)
	}

	wallH := spec.WallHeight
	if wallH == 0 {
		wallH = defaultFortressWallHeight
	}
	if !sceneprop.IsPositiveFinite(wallH) || wallH < 2.5 || wallH > 40.0 {
		return resolvedFortressSpec{}, fmt.Errorf("scene: fortress wall-height must be between 2.5 and 40 metres, got %v", spec.WallHeight)
	}

	towerH := spec.TowerHeight
	if towerH == 0 {
		towerH = defaultFortressTowerH(piece)
	}
	if !sceneprop.IsPositiveFinite(towerH) || towerH < 4.0 || towerH > 60.0 {
		return resolvedFortressSpec{}, fmt.Errorf("scene: fortress tower-height must be between 4 and 60 metres, got %v", spec.TowerHeight)
	}

	scale := spec.Scale
	if scale == 0 {
		scale = DefaultFortressScale
	}
	if !sceneprop.IsPositiveFinite(scale) {
		return resolvedFortressSpec{}, fmt.Errorf("scene: fortress scale must be positive, got %v", spec.Scale)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultFortressSeed
	}

	return resolvedFortressSpec{
		piece:       piece,
		theme:       theme,
		palette:     pal,
		size:        size,
		wallHeight:  wallH,
		towerHeight: towerH,
		scale:       scale,
		seed:        seed,
	}, nil
}

// fortressMeshBuilder accumulates geometry for a single material slot.
type fortressMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func (b *fortressMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
	nu := scenescatter.CVecNormalize(n)
	if scenescatter.CVecDot(nu, nu) <= 1e-12 {
		return
	}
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

func (b *fortressMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	nu := scenescatter.CVecNormalize(n)
	if scenescatter.CVecDot(nu, nu) <= 1e-12 {
		return
	}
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

func (b *fortressMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
	if x1 <= x0+1e-7 || y1 <= y0+1e-7 || z1 <= z0+1e-7 {
		return
	}
	b.AddQuad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{0, 0, 1})
	b.AddQuad([3]float64{x1, y0, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{0, 0, -1})
	b.AddQuad([3]float64{x1, y0, z1}, [3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{1, 0, 0})
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0}, [3]float64{-1, 0, 0})
	b.AddQuad([3]float64{x0, y1, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{0, 1, 0})
	b.AddQuad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1}, [3]float64{0, -1, 0})
}

func (b *fortressMeshBuilder) AddTaperedBox(cx, cz, y0, y1, bx, bz, tx, tz float64) {
	if y1 <= y0+1e-7 || bx <= 1e-7 || bz <= 1e-7 {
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

	fn := func(a, bPt, c [3]float64) [3]float64 {
		e1 := [3]float64{bPt[0] - a[0], bPt[1] - a[1], bPt[2] - a[2]}
		e2 := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
		return scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))
	}
	b.AddQuad(b0, b1, t1, t0, fn(b0, b1, t1))
	b.AddQuad(b1, b2, t2, t1, fn(b1, b2, t2))
	b.AddQuad(b2, b3, t3, t2, fn(b2, b3, t3))
	b.AddQuad(b3, b0, t0, t3, fn(b3, b0, t0))
	if tx > 1e-6 && tz > 1e-6 {
		b.AddQuad(t0, t1, t2, t3, [3]float64{0, 1, 0})
	}
	b.AddQuad(b3, b2, b1, b0, [3]float64{0, -1, 0})
}

func (b *fortressMeshBuilder) AddOrientedBox(center [3]float64, hx, hy, hz, rx, ry, rz float64) {
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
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
		{0, 1, 2, 3},
		{5, 4, 7, 6},
		{1, 5, 6, 2},
		{4, 0, 3, 7},
		{3, 2, 6, 7},
		{4, 5, 1, 0},
	}
	for _, f := range faces {
		p0, p1, p2, p3 := corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]]
		e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
		e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
		n := scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))
		b.AddQuad(p0, p1, p2, p3, n)
	}
}

func (b *fortressMeshBuilder) AddCylinder(cx, cz, y0, y1, rBot, rTop float64, segs int, capBot, capTop bool) {
	if y1 <= y0+1e-7 || segs < 3 || (rBot <= 1e-7 && rTop <= 1e-7) {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p0 := [3]float64{cx + rBot*c0, y0, cz - rBot*s0}
		p1 := [3]float64{cx + rBot*c1, y0, cz - rBot*s1}
		p2 := [3]float64{cx + rTop*c1, y1, cz - rTop*s1}
		p3 := [3]float64{cx + rTop*c0, y1, cz - rTop*s0}

		if rTop <= 1e-6 {
			apex := [3]float64{cx, y1, cz}
			e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
			e2 := [3]float64{apex[0] - p0[0], apex[1] - p0[1], apex[2] - p0[2]}
			b.AddTri(p0, p1, apex, scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2)))
		} else if rBot <= 1e-6 {
			apex := [3]float64{cx, y0, cz}
			e1 := [3]float64{p2[0] - apex[0], p2[1] - apex[1], p2[2] - apex[2]}
			e2 := [3]float64{p3[0] - apex[0], p3[1] - apex[1], p3[2] - apex[2]}
			b.AddTri(apex, p2, p3, scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2)))
		} else {
			e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
			e2 := [3]float64{p3[0] - p0[0], p3[1] - p0[1], p3[2] - p0[2]}
			b.AddQuad(p0, p1, p2, p3, scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2)))
		}
		if capTop && rTop > 1e-6 {
			b.AddTri([3]float64{cx, y1, cz}, p3, p2, [3]float64{0, 1, 0})
		}
		if capBot && rBot > 1e-6 {
			b.AddTri([3]float64{cx, y0, cz}, p1, p0, [3]float64{0, -1, 0})
		}
	}
}

func (b *fortressMeshBuilder) addHollowRing(cx, cz, y0, y1, rInner, rOuter float64, segs int) {
	if y1 <= y0+1e-7 || rOuter <= rInner+1e-6 || segs < 3 {
		return
	}
	for i := range segs {
		a0 := 2.0 * math.Pi * float64(i) / float64(segs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		am := 0.5 * (a0 + a1)
		outN := [3]float64{math.Cos(am), 0, -math.Sin(am)}
		inN := [3]float64{-math.Cos(am), 0, math.Sin(am)}

		ob0 := [3]float64{cx + rOuter*c0, y0, cz - rOuter*s0}
		ob1 := [3]float64{cx + rOuter*c1, y0, cz - rOuter*s1}
		ot1 := [3]float64{cx + rOuter*c1, y1, cz - rOuter*s1}
		ot0 := [3]float64{cx + rOuter*c0, y1, cz - rOuter*s0}

		ib0 := [3]float64{cx + rInner*c0, y0, cz - rInner*s0}
		ib1 := [3]float64{cx + rInner*c1, y0, cz - rInner*s1}
		it1 := [3]float64{cx + rInner*c1, y1, cz - rInner*s1}
		it0 := [3]float64{cx + rInner*c0, y1, cz - rInner*s0}

		b.AddQuad(ob0, ob1, ot1, ot0, outN)
		b.AddQuad(ib1, ib0, it0, it1, inN)
		b.AddQuad(ot0, ot1, it1, it0, [3]float64{0, 1, 0})
		b.AddQuad(ib0, ib1, ob1, ob0, [3]float64{0, -1, 0})
	}
}

// addArchwayWallZ emits a wall spanning X in [cx-halfW, cx+halfW], Z in [z0, z1], Y in [y0, yTop],
// with a true open semicircular arched tunnel along Z of width 2*archHalfW, spring height archSpringY,
// and crown height archSpringY + archRise.
func (b *fortressMeshBuilder) addArchwayWallZ(cx, z0, z1, y0, yTop, halfW, archHalfW, archSpringY, archRise float64, segs int) {
	if halfW <= archHalfW+0.05 || yTop <= archSpringY+archRise+0.05 || z1 <= z0+1e-6 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	// Left and right solid piers from y0 up to archSpringY.
	b.AddBox(cx-halfW, cx-archHalfW, y0, archSpringY, z0, z1)
	b.AddBox(cx+archHalfW, cx+halfW, y0, archSpringY, z0, z1)

	// Upper spandrel masonry above the arch curve up to yTop, plus vaulted soffit underside.
	archCrownY := archSpringY + archRise
	// Side pier extensions above archSpringY outside the arch span.
	b.AddBox(cx-halfW, cx-archHalfW, archSpringY, yTop, z0, z1)
	b.AddBox(cx+archHalfW, cx+halfW, archSpringY, yTop, z0, z1)

	for i := range segs {
		t0 := math.Pi * float64(i) / float64(segs)
		t1 := math.Pi * float64(i+1) / float64(segs)
		// Sweep from left (+pi -> -archHalfW) to right (0 -> +archHalfW) or vice versa.
		ax0 := cx + math.Cos(math.Pi-t0)*archHalfW
		ay0 := archSpringY + math.Sin(t0)*archRise
		ax1 := cx + math.Cos(math.Pi-t1)*archHalfW
		ay1 := archSpringY + math.Sin(t1)*archRise

		// Front (+z1) spandrel quad from arch curve up to yTop.
		b.AddQuad(
			[3]float64{ax0, ay0, z1},
			[3]float64{ax1, ay1, z1},
			[3]float64{ax1, yTop, z1},
			[3]float64{ax0, yTop, z1},
			[3]float64{0, 0, 1},
		)
		// Back (z0) spandrel quad.
		b.AddQuad(
			[3]float64{ax1, ay1, z0},
			[3]float64{ax0, ay0, z0},
			[3]float64{ax0, yTop, z0},
			[3]float64{ax1, yTop, z0},
			[3]float64{0, 0, -1},
		)
		// Top (+Y) deck strip above spandrel.
		b.AddQuad(
			[3]float64{ax0, yTop, z1},
			[3]float64{ax1, yTop, z1},
			[3]float64{ax1, yTop, z0},
			[3]float64{ax0, yTop, z0},
			[3]float64{0, 1, 0},
		)
		// Inner vaulted arch soffit (facing inward toward passage center).
		tm := 0.5 * (t0 + t1)
		soffitN := scenescatter.CVecNormalize([3]float64{-math.Cos(math.Pi-tm) * archRise, -math.Sin(tm) * archHalfW, 0})
		b.AddQuad(
			[3]float64{ax0, ay0, z0},
			[3]float64{ax1, ay1, z0},
			[3]float64{ax1, ay1, z1},
			[3]float64{ax0, ay0, z1},
			soffitN,
		)
	}
	_ = archCrownY
}

// fortressSlots holds the named PBR material builders for a fortress piece.
type fortressSlots struct {
	stone    fortressMeshBuilder
	trim     fortressMeshBuilder
	roof     fortressMeshBuilder
	wood     fortressMeshBuilder
	iron     fortressMeshBuilder
	banner   fortressMeshBuilder
	snow     fortressMeshBuilder
	emissive fortressMeshBuilder

	courtyardBounds *scenecore4.Box
	rampartBounds   *scenecore4.Box
	gateOpening     *FortressGateOpening
}

func (s *fortressSlots) addSnowCapBox(hasSnow bool, x0, x1, y0, z0, z1, thickness float64) {
	if !hasSnow || thickness <= 1e-6 {
		return
	}
	s.snow.AddBox(x0-0.02, x1+0.02, y0, y0+thickness, z0-0.02, z1+0.02)
}

func (s *fortressSlots) addArchVoussoirsZ(cx, zFace, zDir, archHalfW, archSpringY, archRise, depth, ringW float64, segs int) {
	z0 := zFace
	z1 := zFace + zDir*depth
	if z0 > z1 {
		z0, z1 = z1, z0
	}
	// Side jamb pilasters up to spring line.
	s.trim.AddBox(cx-archHalfW-ringW, cx-archHalfW+0.02, 0, archSpringY, z0, z1)
	s.trim.AddBox(cx+archHalfW-0.02, cx+archHalfW+ringW, 0, archSpringY, z0, z1)

	for i := range segs {
		t0 := math.Pi * float64(i) / float64(segs)
		t1 := math.Pi * float64(i+1) / float64(segs)
		inX0 := cx + math.Cos(math.Pi-t0)*archHalfW
		inY0 := archSpringY + math.Sin(t0)*archRise
		inX1 := cx + math.Cos(math.Pi-t1)*archHalfW
		inY1 := archSpringY + math.Sin(t1)*archRise

		outX0 := cx + math.Cos(math.Pi-t0)*(archHalfW+ringW)
		outY0 := archSpringY + math.Sin(t0)*(archRise+ringW)
		outX1 := cx + math.Cos(math.Pi-t1)*(archHalfW+ringW)
		outY1 := archSpringY + math.Sin(t1)*(archRise+ringW)

		// Front and back faces of voussoir ring.
		s.trim.AddQuad([3]float64{inX0, inY0, z1}, [3]float64{inX1, inY1, z1}, [3]float64{outX1, outY1, z1}, [3]float64{outX0, outY0, z1}, [3]float64{0, 0, 1})
		s.trim.AddQuad([3]float64{inX1, inY1, z0}, [3]float64{inX0, inY0, z0}, [3]float64{outX0, outY0, z0}, [3]float64{outX1, outY1, z0}, [3]float64{0, 0, -1})

		tm := 0.5 * (t0 + t1)
		outN := scenescatter.CVecNormalize([3]float64{math.Cos(math.Pi-tm) * archRise, math.Sin(tm) * archHalfW, 0})
		s.trim.AddQuad([3]float64{outX0, outY0, z1}, [3]float64{outX1, outY1, z1}, [3]float64{outX1, outY1, z0}, [3]float64{outX0, outY0, z0}, outN)
	}
}

// addPortcullisZ adds an iron portcullis grille with spiked bottom tips at Z = zPos.
func (s *fortressSlots) addPortcullisZ(cx, zPos, archHalfW, yBot, yTop float64) {
	if yTop <= yBot+0.2 || archHalfW <= 0.3 {
		return
	}
	barR := 0.045
	count := max(5, int(math.Round((2*archHalfW)/0.38)))
	if count%2 == 0 {
		count++
	}
	span := archHalfW * 1.88
	for i := range count {
		t := float64(i) / float64(count-1)
		bx := cx - span*0.5 + t*span
		s.iron.AddCylinder(bx, zPos, yBot+0.18, yTop, barR, barR, 6, false, true)
		// Pointed downward spike tip.
		s.iron.AddCylinder(bx, zPos, yBot, yBot+0.18, 0, barR*1.2, 6, false, false)
	}
	// Horizontal iron crossbars.
	h := yTop - yBot
	rows := max(3, int(math.Round(h/0.65)))
	for r := range rows {
		by := yBot + 0.25 + (h-0.35)*float64(r)/float64(max(1, rows-1))
		s.iron.AddBox(cx-archHalfW+0.04, cx+archHalfW-0.04, by-0.04, by+0.04, zPos-0.055, zPos+0.055)
	}
}

// addBrazier emits a wrought-iron fire brazier with glowing embers resting on yBase.
func (s *fortressSlots) addBrazier(cx, yBase, cz, height float64) {
	bowlR := height * 0.34
	bowlY0 := yBase + height*0.56
	bowlY1 := yBase + height*0.92
	// Pedestal foot and shaft.
	s.iron.AddCylinder(cx, cz, yBase, yBase+height*0.10, bowlR*0.85, bowlR*0.55, 8, true, true)
	s.iron.AddCylinder(cx, cz, yBase+height*0.08, bowlY0, bowlR*0.22, bowlR*0.18, 8, false, false)
	// Flared fire bowl.
	s.iron.AddCylinder(cx, cz, bowlY0, bowlY1, bowlR*0.48, bowlR, 8, true, true)
	// Glowing ember mound inside bowl.
	s.emissive.AddCylinder(cx, cz, bowlY1-0.02, bowlY1+height*0.16, bowlR*0.72, bowlR*0.18, 8, false, true)
}

// addBannerStandard emits a freestanding heraldic banner standard resting on yBase.
func (s *fortressSlots) addBannerStandard(cx, yBase, cz, poleH, clothW, clothH, yaw float64) {
	// Stone plinth & timber pole.
	s.trim.AddBox(cx-0.32, cx+0.32, yBase, yBase+0.28, cz-0.32, cz+0.32)
	s.wood.AddCylinder(cx, cz, yBase+0.26, yBase+poleH, 0.06, 0.045, 8, true, true)
	// Iron finial spearhead.
	s.iron.AddCylinder(cx, cz, yBase+poleH, yBase+poleH+0.35, 0.08, 0, 6, true, false)

	// Crossbar and hanging cloth pennant rotated by yaw.
	barY := yBase + poleH - 0.35
	s.wood.AddOrientedBox([3]float64{cx, barY, cz}, clothW*0.58, 0.04, 0.04, 0, yaw, 0)
	// Cloth banner panel offset slightly forward of pole.
	offZ := 0.08
	bx := cx + math.Sin(yaw)*offZ
	bz := cz + math.Cos(yaw)*offZ
	s.banner.AddOrientedBox([3]float64{bx, barY - clothH*0.52, bz}, clothW*0.48, clothH*0.48, 0.025, 0, yaw, 0)
	// Bottom swallowtail trim band.
	s.trim.AddOrientedBox([3]float64{bx, barY - clothH*0.98, bz}, clothW*0.36, 0.06, 0.03, 0, yaw, 0)
}

// addArrowSlit emits a vertical cruciform arrow-slit embrasure on a wall face.
// face: 0=+Z, 1=-Z, 2=+X, 3=-X.
func (s *fortressSlots) addArrowSlit(face int, wallCoord, uCenter, yCenter, slitH float64) {
	slitW := max(0.14, slitH*0.11)
	frame := 0.10
	depth := 0.14
	y0 := yCenter - slitH*0.5
	y1 := yCenter + slitH*0.5
	crossY := yCenter + slitH*0.12

	addRect := func(b *fortressMeshBuilder, u0, u1, ry0, ry1, d0, d1 float64) {
		switch face {
		case 0: // +Z
			b.AddBox(u0, u1, ry0, ry1, wallCoord+d0, wallCoord+d1)
		case 1: // -Z
			b.AddBox(u0, u1, ry0, ry1, wallCoord-d1, wallCoord-d0)
		case 2: // +X
			b.AddBox(wallCoord+d0, wallCoord+d1, ry0, ry1, u0, u1)
		case 3: // -X
			b.AddBox(wallCoord-d1, wallCoord-d0, ry0, ry1, u0, u1)
		}
	}

	// Dark iron-backed slit recess.
	addRect(&s.iron, uCenter-slitW*0.5, uCenter+slitW*0.5, y0, y1, -0.02, 0.05)
	addRect(&s.iron, uCenter-slitW*1.8, uCenter+slitW*1.8, crossY-slitW*0.45, crossY+slitW*0.45, -0.02, 0.05)

	// Carved stone surround jambs, sill, and lintel.
	addRect(&s.trim, uCenter-slitW*0.5-frame, uCenter-slitW*0.5, y0-frame, y1+frame, -0.02, depth)
	addRect(&s.trim, uCenter+slitW*0.5, uCenter+slitW*0.5+frame, y0-frame, y1+frame, -0.02, depth)
	addRect(&s.trim, uCenter-slitW*0.5-frame, uCenter+slitW*0.5+frame, y0-frame, y0, -0.02, depth*1.2)
	addRect(&s.trim, uCenter-slitW*0.5-frame, uCenter+slitW*0.5+frame, y1, y1+frame, -0.02, depth*1.2)
}

// addCrenellatedParapetLine emits a linear parapet wall with merlons, embrasures,
// stone coping caps, and optional snow caps along either X or Z.
func (s *fortressSlots) addCrenellatedParapetLine(
	alongX bool,
	u0, u1 float64,
	v0, v1 float64,
	yBase, breastH, merlonH float64,
	hasSnow bool,
) {
	span := u1 - u0
	if span <= 0.4 {
		return
	}
	// Continuous breastwork wall.
	if alongX {
		s.stone.AddBox(u0, u1, yBase, yBase+breastH, v0, v1)
		s.trim.AddBox(u0, u1, yBase+breastH, yBase+breastH+0.08, v0-0.04, v1+0.04)
	} else {
		s.stone.AddBox(v0, v1, yBase, yBase+breastH, u0, u1)
		s.trim.AddBox(v0-0.04, v1+0.04, yBase+breastH, yBase+breastH+0.08, u0, u1)
	}

	// Merlons & embrasures along the top of the breastwork.
	pitch := 1.45
	count := max(2, int(math.Round(span/pitch)))
	step := span / float64(count)
	merlonW := step * 0.58
	mY0 := yBase + breastH + 0.08
	mY1 := mY0 + merlonH
	for i := range count {
		mc := u0 + (float64(i)+0.5)*step
		mu0 := mc - merlonW*0.5
		mu1 := mc + merlonW*0.5
		if alongX {
			s.stone.AddBox(mu0, mu1, mY0, mY1, v0, v1)
			s.trim.AddBox(mu0-0.04, mu1+0.04, mY1, mY1+0.10, v0-0.05, v1+0.05)
			s.addSnowCapBox(hasSnow, mu0-0.03, mu1+0.03, mY1+0.10, v0-0.04, v1+0.04, 0.10)
		} else {
			s.stone.AddBox(v0, v1, mY0, mY1, mu0, mu1)
			s.trim.AddBox(v0-0.05, v1+0.05, mY1, mY1+0.10, mu0-0.04, mu1+0.04)
			s.addSnowCapBox(hasSnow, v0-0.04, v1+0.04, mY1+0.10, mu0-0.03, mu1+0.03, 0.10)
		}
	}
}

// addMachicolationCorbelsLine emits projecting stone corbels under a parapet cornice.
func (s *fortressSlots) addMachicolationCorbelsLine(alongX bool, u0, u1, vFace, vDir, yTop float64) {
	span := u1 - u0
	if span <= 0.6 {
		return
	}
	count := max(2, int(math.Round(span/0.95)))
	step := span / float64(count)
	corbelW := min(0.26, step*0.32)
	for i := range count {
		uc := u0 + (float64(i)+0.5)*step
		// Two-tier stepped stone corbel bracket.
		for tier := range 2 {
			proj := 0.22 + float64(tier)*0.22
			ty0 := yTop - 0.72 + float64(tier)*0.34
			ty1 := ty0 + 0.36
			va := vFace
			vb := vFace + vDir*proj
			if va > vb {
				va, vb = vb, va
			}
			if alongX {
				s.trim.AddBox(uc-corbelW*0.5, uc+corbelW*0.5, ty0, ty1, va, vb)
			} else {
				s.trim.AddBox(va, vb, ty0, ty1, uc-corbelW*0.5, uc+corbelW*0.5)
			}
		}
	}
}

// addCurtainWallSegment builds a defensive curtain wall along X or Z with battered plinth,
// walkable interior parapet wall-walk, exterior crenellations, machicolations, arrow slits,
// and an optional interior stone stair stub.
func addCurtainWallSegment(
	s *fortressSlots,
	alongX bool,
	u0, u1 float64,
	vCenter, wallThick, wallH float64,
	outerDir float64, // +1 or -1 along the perpendicular axis
	withStair bool,
	hasSnow bool,
) scenecore4.Box {
	span := u1 - u0
	halfT := wallThick * 0.5
	vMin := vCenter - halfT
	vMax := vCenter + halfT

	// Battered base plinth on the outer side.
	plinthH := min(1.4, wallH*0.22)
	outerB := vCenter + outerDir*halfT
	outerPlinth := vCenter + outerDir*(halfT+0.36)
	pv0, pv1 := vMin, vMax
	if outerDir > 0 {
		pv1 = outerPlinth
	} else {
		pv0 = outerPlinth
	}
	if alongX {
		s.trim.AddBox(u0, u1, 0, plinthH, pv0, pv1)
		s.stone.AddBox(u0, u1, plinthH, wallH, vMin, vMax)
		// Walkable parapet deck paving slab.
		s.trim.AddBox(u0, u1, wallH-0.12, wallH, vMin-0.02, vMax+0.02)
	} else {
		s.trim.AddBox(pv0, pv1, 0, plinthH, u0, u1)
		s.stone.AddBox(vMin, vMax, plinthH, wallH, u0, u1)
		s.trim.AddBox(vMin-0.02, vMax+0.02, wallH-0.12, wallH, u0, u1)
	}

	// Exterior buttress pilasters along outer wall face.
	buttressCount := max(2, int(math.Round(span/4.5)))
	for i := 1; i < buttressCount; i++ {
		bu := u0 + span*float64(i)/float64(buttressCount)
		ba := outerB
		bb := outerB + outerDir*0.38
		if ba > bb {
			ba, bb = bb, ba
		}
		if alongX {
			s.trim.AddBox(bu-0.30, bu+0.30, 0, wallH*0.86, ba, bb)
		} else {
			s.trim.AddBox(ba, bb, 0, wallH*0.86, bu-0.30, bu+0.30)
		}
	}

	// Arrow slits along outer face at mid-upper elevation.
	slitFace := 0
	if alongX {
		if outerDir < 0 {
			slitFace = 1
		}
	} else {
		if outerDir > 0 {
			slitFace = 2
		} else {
			slitFace = 3
		}
	}
	slitCount := max(2, int(math.Round(span/3.4)))
	for i := range slitCount {
		su := u0 + span*(float64(i)+0.5)/float64(slitCount)
		s.addArrowSlit(slitFace, outerB, su, wallH*0.62, min(1.5, wallH*0.24))
	}

	// Machicolation corbels under exterior parapet overhang.
	s.addMachicolationCorbelsLine(alongX, u0+0.3, u1-0.3, outerB, outerDir, wallH)

	// Exterior crenellated parapet (slightly overhanging outer face).
	parapetThick := min(0.55, wallThick*0.24)
	pvA := outerB + outerDir*0.24 - parapetThick*0.5
	pvB := pvA + parapetThick
	if outerDir > 0 {
		pvA = outerB + 0.36 - parapetThick
		pvB = outerB + 0.36
	} else {
		pvA = outerB - 0.36
		pvB = outerB - 0.36 + parapetThick
	}
	s.addCrenellatedParapetLine(alongX, u0, u1, pvA, pvB, wallH, 0.95, 0.85, hasSnow)

	// Low interior safety curb along the walkable wall-walk edge.
	innerB := vCenter - outerDir*halfT
	cvA := innerB
	cvB := innerB + outerDir*0.28
	if cvA > cvB {
		cvA, cvB = cvB, cvA
	}
	if alongX {
		s.trim.AddBox(u0, u1, wallH, wallH+0.42, cvA, cvB)
	} else {
		s.trim.AddBox(cvA, cvB, wallH, wallH+0.42, u0, u1)
	}

	// Optional interior stone access stair stub descending from wall-walk into courtyard.
	if withStair && span >= 5.0 {
		stairLen := min(span*0.46, wallH*1.05)
		stairW := 1.45
		steps := max(6, int(math.Round(wallH/0.38)))
		stairU0 := u0 + span*0.18
		svA := innerB
		svB := innerB - outerDir*stairW
		if svA > svB {
			svA, svB = svB, svA
		}
		for st := range steps {
			t0 := float64(st) / float64(steps)
			t1 := float64(st+1) / float64(steps)
			stepH := wallH * t1
			su0 := stairU0 + stairLen*t0
			su1 := stairU0 + stairLen*t1
			if alongX {
				s.stone.AddBox(su0, su1, 0, stepH, svA, svB)
				s.trim.AddBox(su0, su1, stepH-0.06, stepH+0.02, svA-0.03, svB+0.03)
			} else {
				s.stone.AddBox(svA, svB, 0, stepH, su0, su1)
				s.trim.AddBox(svA-0.03, svB+0.03, stepH-0.06, stepH+0.02, su0, su1)
			}
		}
		// Outer handrail cheek parapet on stair.
		cheekA := innerB - outerDir*(stairW-0.18)
		cheekB := innerB - outerDir*stairW
		if cheekA > cheekB {
			cheekA, cheekB = cheekB, cheekA
		}
		if alongX {
			s.trim.AddBox(stairU0, stairU0+stairLen, 0, wallH*0.55, cheekA, cheekB)
		} else {
			s.trim.AddBox(cheekA, cheekB, 0, wallH*0.55, stairU0, stairU0+stairLen)
		}
	}

	// Walkable wall-walk bounds.
	walkMinV := min(innerB+outerDir*0.28, outerB-outerDir*parapetThick)
	walkMaxV := max(innerB+outerDir*0.28, outerB-outerDir*parapetThick)
	if alongX {
		return scenecore4.Box{
			Min: [3]float64{u0, wallH, walkMinV},
			Max: [3]float64{u1, wallH + 1.8, walkMaxV},
		}
	}
	return scenecore4.Box{
		Min: [3]float64{walkMinV, wallH, u0},
		Max: [3]float64{walkMaxV, wallH + 1.8, u1},
	}
}

// addWatchTower emits a cylindrical or octagonal watchtower centered at (cx, cz)
// with battered plinth, arrow slits, machicolation corbel ring with murder-holes,
// crenellated parapet, and either a conical slate roof or open watch parapet.
func addWatchTower(
	s *fortressSlots,
	cx, cz, radius, towerH float64,
	segs int,
	withConicalRoof bool,
	hasSnow bool,
	withBrazier bool,
) scenecore4.Box {
	plinthH := min(1.6, towerH*0.16)
	machY := towerH - 1.35
	parapetY := towerH
	parapetTop := parapetY + 0.95
	merlonTop := parapetTop + 0.78

	// Battered foundation plinth resting on Y = 0.
	s.trim.AddCylinder(cx, cz, 0, plinthH, radius*1.16, radius*1.02, segs, true, true)
	// Main masonry shaft.
	s.stone.AddCylinder(cx, cz, plinthH, machY, radius, radius*0.97, segs, false, true)
	// Decorative mid-height stringcourse ring.
	midY := towerH * 0.52
	s.trim.AddCylinder(cx, cz, midY-0.16, midY+0.16, radius*1.04, radius*1.04, segs, true, true)

	// Arrow slits around tower shaft.
	slitCount := 4
	if segs >= 12 {
		slitCount = 6
	}
	for i := range slitCount {
		ang := 2.0 * math.Pi * float64(i) / float64(slitCount)
		sx := cx + math.Cos(ang)*(radius*0.98)
		sz := cz - math.Sin(ang)*(radius*0.98)
		// Recessed dark iron slit + stone surround oriented radially.
		s.iron.AddOrientedBox([3]float64{sx, towerH * 0.66, sz}, 0.08, 0.72, 0.11, 0, ang, 0)
		s.trim.AddOrientedBox([3]float64{sx, towerH * 0.66, sz}, 0.06, 0.84, 0.22, 0, ang, 0)
	}

	// Projecting machicolation collar supported by radial stone corbels with murder-holes between them.
	overhangR := radius * 1.15
	corbelCount := max(8, segs)
	for i := range corbelCount {
		ang := 2.0 * math.Pi * float64(i) / float64(corbelCount)
		rc := radius * 1.03
		s.trim.AddOrientedBox(
			[3]float64{cx + math.Cos(ang)*rc, machY + 0.32, cz - math.Sin(ang)*rc},
			radius*0.20, 0.34, 0.16,
			0, ang, 0,
		)
		// Murder-hole dark drop recess slot between adjacent corbels on the overhang soffit.
		angMid := ang + math.Pi/float64(corbelCount)
		rm := radius * 1.04
		s.iron.AddOrientedBox(
			[3]float64{cx + math.Cos(angMid)*rm, machY + 0.56, cz - math.Sin(angMid)*rm},
			radius*0.10, 0.06, 0.16,
			0, angMid, 0,
		)
	}
	// Overhanging machicolation gallery band + walkable upper floor deck.
	s.stone.AddCylinder(cx, cz, machY+0.58, parapetY, overhangR*0.96, overhangR, segs, true, true)
	s.trim.AddCylinder(cx, cz, parapetY-0.10, parapetY, overhangR*1.03, overhangR*1.03, segs, true, true)

	// Hollow crenellated parapet ring around the top deck.
	innerR := overhangR * 0.78
	s.stone.addHollowRing(cx, cz, parapetY, parapetTop, innerR, overhangR, segs)

	// Radial merlons around perimeter.
	merlonCount := max(8, segs)
	for i := range merlonCount {
		if i%2 != 0 && merlonCount > 8 {
			continue
		}
		ang := 2.0 * math.Pi * float64(i) / float64(merlonCount)
		rm := 0.5 * (innerR + overhangR)
		mw := (2.0 * math.Pi * overhangR / float64(merlonCount)) * 0.62
		mt := overhangR - innerR
		s.stone.AddOrientedBox([3]float64{cx + math.Cos(ang)*rm, parapetTop + 0.38, cz - math.Sin(ang)*rm}, mt*0.5, 0.38, mw*0.5, 0, ang, 0)
		s.trim.AddOrientedBox([3]float64{cx + math.Cos(ang)*rm, merlonTop + 0.04, cz - math.Sin(ang)*rm}, mt*0.58, 0.06, mw*0.56, 0, ang, 0)
		if hasSnow {
			s.snow.AddOrientedBox([3]float64{cx + math.Cos(ang)*rm, merlonTop + 0.14, cz - math.Sin(ang)*rm}, mt*0.52, 0.05, mw*0.52, 0, ang, 0)
		}
	}

	if withConicalRoof {
		roofBaseY := parapetTop + 0.25
		roofH := radius * 1.95
		roofR := overhangR * 1.08
		// Timber eaves ring.
		s.wood.AddCylinder(cx, cz, roofBaseY-0.18, roofBaseY+0.04, roofR*0.94, roofR*0.98, segs, true, true)
		// Conical slate roof.
		s.roof.AddCylinder(cx, cz, roofBaseY, roofBaseY+roofH, roofR, 0, segs, true, false)
		if hasSnow {
			// Frost cap over upper 45% of conical roof.
			s.snow.AddCylinder(cx, cz, roofBaseY+roofH*0.54, roofBaseY+roofH+0.05, roofR*0.48, 0, segs, false, false)
		}
		// Iron finial spike at apex.
		s.iron.AddCylinder(cx, cz, roofBaseY+roofH-0.05, roofBaseY+roofH+1.15, 0.06, 0.01, 6, true, true)
	} else if withBrazier {
		s.addBrazier(cx, parapetY, cz, 1.35)
	}

	return scenecore4.Box{
		Min: [3]float64{cx - innerR, parapetY, cz - innerR},
		Max: [3]float64{cx + innerR, merlonTop, cz + innerR},
	}
}

// ---------------------------------------------------------------------------
// 1. keep — central stone donjon tower
// ---------------------------------------------------------------------------

func buildFortressKeep(s *fortressSlots, norm resolvedFortressSpec, cx, cz float64) {
	W := norm.size
	D := norm.size
	H := norm.towerHeight
	halfW := W * 0.5
	halfD := D * 0.5
	plinthH := min(1.8, H*0.14)

	// Battered stone foundation plinth resting on Y = 0.
	s.trim.AddTaperedBox(cx, cz, 0, plinthH, halfW+0.55, halfD+0.55, halfW+0.05, halfD+0.05)

	// Main donjon stone tower body.
	s.stone.AddBox(cx-halfW, cx+halfW, plinthH, H, cz-halfD, cz+halfD)
	// Walkable roof deck paving.
	s.trim.AddBox(cx-halfW, cx+halfW, H-0.14, H, cz-halfD, cz+halfD)

	// Stringcourse trim bands wrapping the keep.
	for _, frac := range []float64{0.42, 0.76} {
		by := H * frac
		s.trim.AddBox(cx-halfW-0.14, cx+halfW+0.14, by-0.14, by+0.14, cz-halfD-0.14, cz+halfD+0.14)
	}

	// Stepped vertical stone buttresses on all 4 facades.
	for _, sign := range []float64{-1, 1} {
		for _, off := range []float64{-0.26, 0.26} {
			// Front & back (+Z / -Z).
			bx := cx + off*W
			bz0 := cz + sign*halfD
			bz1 := cz + sign*(halfD+0.62)
			if bz0 > bz1 {
				bz0, bz1 = bz1, bz0
			}
			s.trim.AddBox(bx-0.42, bx+0.42, 0, H*0.52, bz0, bz1)
			bzMid1 := cz + sign*(halfD+0.36)
			if sign > 0 {
				s.trim.AddBox(bx-0.36, bx+0.36, H*0.52, H*0.86, cz+halfD, bzMid1)
			} else {
				s.trim.AddBox(bx-0.36, bx+0.36, H*0.52, H*0.86, bzMid1, cz-halfD)
			}

			// Left & right (+X / -X).
			rz := cz + off*D
			rx0 := cx + sign*halfW
			rx1 := cx + sign*(halfW+0.62)
			if rx0 > rx1 {
				rx0, rx1 = rx1, rx0
			}
			s.trim.AddBox(rx0, rx1, 0, H*0.52, rz-0.42, rz+0.42)
			rxMid1 := cx + sign*(halfW+0.36)
			if sign > 0 {
				s.trim.AddBox(cx+halfW, rxMid1, H*0.52, H*0.86, rz-0.36, rz+0.36)
			} else {
				s.trim.AddBox(rxMid1, cx-halfW, H*0.52, H*0.86, rz-0.36, rz+0.36)
			}
		}
	}

	// 4 corner turrets rising above the keep battlement crown.
	turretR := max(1.05, W*0.14)
	turretH := H + 2.2
	turretSegs := 12
	if norm.seed%2 == 0 {
		turretSegs = 8
	}
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			tx := cx + sx*(halfW-turretR*0.25)
			tz := cz + sz*(halfD-turretR*0.25)
			addWatchTower(s, tx, tz, turretR, turretH, turretSegs, true, norm.palette.hasSnowCap, false)
		}
	}

	// Arched entry door on +Z facade.
	doorHalfW := min(1.35, W*0.16)
	doorSpringY := 2.15
	doorRise := doorHalfW * 0.85
	doorTotalH := doorSpringY + doorRise
	portalZ := cz + halfD
	s.addArchVoussoirsZ(cx, portalZ, 1, doorHalfW, doorSpringY, doorRise, 0.36, 0.28, 10)
	// Heavy oak double doors recessed inside the stone portal.
	s.wood.AddBox(cx-doorHalfW+0.04, cx+doorHalfW-0.04, 0, doorSpringY+doorRise*0.88, portalZ-0.05, portalZ+0.12)
	// Iron hinge straps and center seam bar.
	s.iron.AddBox(cx-0.05, cx+0.05, 0, doorSpringY+doorRise*0.84, portalZ+0.10, portalZ+0.18)
	for _, hy := range []float64{0.65, 1.55, 2.35} {
		if hy < doorTotalH-0.25 {
			s.iron.AddBox(cx-doorHalfW+0.10, cx+doorHalfW-0.10, hy-0.05, hy+0.05, portalZ+0.10, portalZ+0.17)
		}
	}
	// Flanking entry braziers.
	s.addBrazier(cx-doorHalfW-0.85, 0, portalZ+0.75, 1.35)
	s.addBrazier(cx+doorHalfW+0.85, 0, portalZ+0.75, 1.35)

	// Arrow-slit embrasures on upper stories across all 4 facades.
	for _, storyFrac := range []float64{0.56, 0.82} {
		sy := H * storyFrac
		slitH := min(1.45, H*0.12)
		s.addArrowSlit(0, cz+halfD, cx, sy, slitH)
		s.addArrowSlit(1, cz-halfD, cx, sy, slitH)
		s.addArrowSlit(2, cx+halfW, cz, sy, slitH)
		s.addArrowSlit(3, cx-halfW, cz, sy, slitH)
	}

	// Corbeled machicolation overhang + crenellated battlement crown on all 4 sides.
	pThick := 0.58
	s.addMachicolationCorbelsLine(true, cx-halfW+turretR, cx+halfW-turretR, cz+halfD, 1, H)
	s.addMachicolationCorbelsLine(true, cx-halfW+turretR, cx+halfW-turretR, cz-halfD, -1, H)
	s.addMachicolationCorbelsLine(false, cz-halfD+turretR, cz+halfD-turretR, cx+halfW, 1, H)
	s.addMachicolationCorbelsLine(false, cz-halfD+turretR, cz+halfD-turretR, cx-halfW, -1, H)

	s.addCrenellatedParapetLine(true, cx-halfW+turretR*0.6, cx+halfW-turretR*0.6, cz+halfD+0.25-pThick, cz+halfD+0.25, H, 1.0, 0.90, norm.palette.hasSnowCap)
	s.addCrenellatedParapetLine(true, cx-halfW+turretR*0.6, cx+halfW-turretR*0.6, cz-halfD-0.25, cz-halfD-0.25+pThick, H, 1.0, 0.90, norm.palette.hasSnowCap)
	s.addCrenellatedParapetLine(false, cz-halfD+turretR*0.6, cz+halfD-turretR*0.6, cx+halfW+0.25-pThick, cx+halfW+0.25, H, 1.0, 0.90, norm.palette.hasSnowCap)
	s.addCrenellatedParapetLine(false, cz-halfD+turretR*0.6, cz+halfD-turretR*0.6, cx-halfW-0.25, cx-halfW-0.25+pThick, H, 1.0, 0.90, norm.palette.hasSnowCap)

	// Central flagpole & fluttering heraldic banner rising from the keep roof.
	poleH := max(4.2, H*0.36)
	s.trim.AddBox(cx-0.55, cx+0.55, H, H+0.35, cz-0.55, cz+0.55)
	s.wood.AddCylinder(cx, cz, H+0.30, H+poleH, 0.09, 0.06, 8, true, true)
	s.iron.AddCylinder(cx, cz, H+poleH, H+poleH+0.45, 0.11, 0, 6, true, false)
	// Horizontal pennant flying in +X direction.
	flagY := H + poleH - 0.85
	s.banner.AddBox(cx+0.06, cx+2.45, flagY-0.55, flagY+0.55, cz-0.03, cz+0.03)
	s.trim.AddBox(cx+2.40, cx+2.75, flagY-0.36, flagY+0.36, cz-0.035, cz+0.035)

	if s.rampartBounds == nil {
		rb := scenecore4.Box{
			Min: [3]float64{cx - halfW + pThick, H, cz - halfD + pThick},
			Max: [3]float64{cx + halfW - pThick, H + 1.9, cz + halfD - pThick},
		}
		s.rampartBounds = &rb
	}
	if s.gateOpening == nil {
		s.gateOpening = &FortressGateOpening{
			Width:  doorHalfW * 2,
			Height: doorTotalH,
			Depth:  0.40,
			Center: [3]float64{cx, doorTotalH * 0.5, portalZ},
			Bounds: scenecore4.Box{
				Min: [3]float64{cx - doorHalfW, 0, portalZ - 0.05},
				Max: [3]float64{cx + doorHalfW, doorTotalH, portalZ + 0.35},
			},
		}
	}
}

// ---------------------------------------------------------------------------
// 2. gatehouse — twin flanking drum towers + arched tunnel + portcullis + machicolation
// ---------------------------------------------------------------------------

func buildFortressGatehouse(s *fortressSlots, norm resolvedFortressSpec, cx, cz float64) {
	span := norm.size
	towerH := norm.towerHeight
	bridgeH := min(towerH-1.8, max(norm.wallHeight, towerH*0.74))

	drumR := max(1.75, span*0.21)
	drumOffsetX := max(drumR+1.65, span*0.5-drumR)
	tunnelDepth := drumR * 1.95
	z0 := cz - tunnelDepth*0.5
	z1 := cz + tunnelDepth*0.5

	// True open arched tunnel passage between the twin drum towers.
	archHalfW := min(drumOffsetX-drumR*0.78, max(1.5, span*0.18))
	archSpringY := min(bridgeH*0.48, 2.8)
	archRise := min(archHalfW*0.92, bridgeH-archSpringY-1.15)
	if archRise < 0.8 {
		archRise = 0.8
	}
	archTotalH := archSpringY + archRise

	// Central arched bridge block with real open vaulted passage.
	s.stone.addArchwayWallZ(cx, z0, z1, 0, bridgeH, drumOffsetX-drumR*0.35, archHalfW, archSpringY, archRise, 12)
	// Walkable deck paving atop the gatehouse bridge.
	s.trim.AddBox(cx-drumOffsetX+drumR*0.35, cx+drumOffsetX-drumR*0.35, bridgeH-0.12, bridgeH, z0, z1)

	// Carved stone arch voussoirs on both outer (+Z) and inner (-Z) portals.
	s.addArchVoussoirsZ(cx, z1, 1, archHalfW, archSpringY, archRise, 0.32, 0.30, 12)
	s.addArchVoussoirsZ(cx, z0, -1, archHalfW, archSpringY, archRise, 0.32, 0.30, 12)

	// Iron portcullis grille partially raised in the front tunnel throat (leaves lower passage dramatic & visible).
	portcullisZ := z1 - 0.55
	portcullisBot := archSpringY * 0.52
	portcullisTop := archTotalH - 0.12
	s.addPortcullisZ(cx, portcullisZ, archHalfW, portcullisBot, portcullisTop)

	// Projecting machicolation gallery overhang above the outer (+Z) portal.
	machSpanHalf := archHalfW + 1.0
	s.addMachicolationCorbelsLine(true, cx-machSpanHalf, cx+machSpanHalf, z1, 1, bridgeH)
	s.stone.AddBox(cx-machSpanHalf, cx+machSpanHalf, bridgeH-0.10, bridgeH+0.95, z1, z1+0.68)
	// Murder-hole slot underside of machicolation overhang.
	s.iron.AddBox(cx-archHalfW*0.75, cx+archHalfW*0.75, bridgeH-0.16, bridgeH-0.08, z1+0.12, z1+0.52)

	// Crenellated parapets on front (+Z) and back (-Z) edges of the gatehouse bridge.
	s.addCrenellatedParapetLine(true, cx-machSpanHalf, cx+machSpanHalf, z1+0.14, z1+0.68, bridgeH, 0.95, 0.85, norm.palette.hasSnowCap)
	s.addCrenellatedParapetLine(true, cx-drumOffsetX+drumR*0.5, cx+drumOffsetX-drumR*0.5, z0, z0+0.48, bridgeH, 0.85, 0.72, norm.palette.hasSnowCap)

	// Twin flanking cylindrical drum towers.
	for _, sign := range []float64{-1, 1} {
		tx := cx + sign*drumOffsetX
		addWatchTower(s, tx, cz, drumR, towerH, 16, false, norm.palette.hasSnowCap, norm.palette.alwaysBraziers)
	}

	// Flanking braziers & banners at outer portal entrance.
	s.addBrazier(cx-archHalfW-0.75, 0, z1+0.85, 1.40)
	s.addBrazier(cx+archHalfW+0.75, 0, z1+0.85, 1.40)
	// Heraldic banners mounted on the front face of each drum tower.
	for _, sign := range []float64{-1, 1} {
		bx := cx + sign*drumOffsetX
		bz := cz + drumR + 0.16
		by := towerH * 0.62
		s.wood.AddBox(bx-0.65, bx+0.65, by+0.95, by+1.05, bz-0.06, bz+0.08)
		s.banner.AddBox(bx-0.55, bx+0.55, by-0.95, by+0.95, bz, bz+0.06)
	}

	rb := scenecore4.Box{
		Min: [3]float64{cx - drumOffsetX + drumR*0.4, bridgeH, z0 + 0.48},
		Max: [3]float64{cx + drumOffsetX - drumR*0.4, bridgeH + 1.8, z1 + 0.14},
	}
	if s.rampartBounds == nil {
		s.rampartBounds = &rb
	}
	s.gateOpening = &FortressGateOpening{
		Width:  archHalfW * 2,
		Height: archTotalH,
		Depth:  tunnelDepth,
		Center: [3]float64{cx, archTotalH * 0.5, cz},
		Bounds: scenecore4.Box{
			Min: [3]float64{cx - archHalfW, 0, z0},
			Max: [3]float64{cx + archHalfW, archTotalH, z1},
		},
	}
}

// ---------------------------------------------------------------------------
// 3. corner-tower — cylindrical or octagonal watchtower
// ---------------------------------------------------------------------------

func buildFortressCornerTower(s *fortressSlots, norm resolvedFortressSpec) {
	radius := norm.size * 0.5
	segs := 16
	if norm.seed%2 == 0 {
		segs = 8 // octagonal watchtower variant
	}
	withRoof := (norm.seed % 3) != 0
	rb := addWatchTower(s, 0, 0, radius, norm.towerHeight, segs, withRoof, norm.palette.hasSnowCap, true)
	s.rampartBounds = &rb
}

// ---------------------------------------------------------------------------
// 4. curtain-wall — defensive stone wall with walkable wall-walk + stair stub
// ---------------------------------------------------------------------------

func buildFortressCurtainWall(s *fortressSlots, norm resolvedFortressSpec) {
	halfLen := norm.size * 0.5
	wallThick := max(2.2, min(3.4, norm.wallHeight*0.38))
	rb := addCurtainWallSegment(s, true, -halfLen, halfLen, 0, wallThick, norm.wallHeight, 1, true, norm.palette.hasSnowCap)
	s.rampartBounds = &rb
	if norm.palette.alwaysBraziers {
		s.addBrazier(-halfLen*0.55, norm.wallHeight, 0, 1.25)
		s.addBrazier(halfLen*0.55, norm.wallHeight, 0, 1.25)
	}
}

// ---------------------------------------------------------------------------
// 5. barbican — fortified outer gate outpost + flanking walls + drawbridge deck
// ---------------------------------------------------------------------------

func buildFortressBarbican(s *fortressSlots, norm resolvedFortressSpec) {
	W := norm.size
	D := norm.size
	halfW := W * 0.5
	halfD := D * 0.5
	wallH := norm.wallHeight
	wallT := max(1.8, min(2.6, W*0.20))

	// Front (+Z) outer gate wall with true arched opening.
	archHalfW := min(halfW-wallT-0.6, max(1.4, W*0.20))
	archSpringY := min(wallH*0.48, 2.6)
	archRise := min(archHalfW*0.90, wallH-archSpringY-0.95)
	if archRise < 0.75 {
		archRise = 0.75
	}
	archTotalH := archSpringY + archRise

	frontZ0 := halfD - wallT
	frontZ1 := halfD
	s.stone.addArchwayWallZ(0, frontZ0, frontZ1, 0, wallH, halfW, archHalfW, archSpringY, archRise, 10)
	s.addArchVoussoirsZ(0, frontZ1, 1, archHalfW, archSpringY, archRise, 0.28, 0.26, 10)
	s.addPortcullisZ(0, frontZ1-0.45, archHalfW, archSpringY*0.48, archTotalH-0.12)
	s.addMachicolationCorbelsLine(true, -archHalfW-0.8, archHalfW+0.8, frontZ1, 1, wallH)
	s.addCrenellatedParapetLine(true, -halfW, halfW, frontZ1-0.22, frontZ1+0.36, wallH, 0.90, 0.80, norm.palette.hasSnowCap)

	// Rear (-Z) inner connecting archway wall.
	backZ0 := -halfD
	backZ1 := -halfD + wallT
	s.stone.addArchwayWallZ(0, backZ0, backZ1, 0, wallH, halfW, archHalfW, archSpringY, archRise, 10)
	s.addArchVoussoirsZ(0, backZ0, -1, archHalfW, archSpringY, archRise, 0.24, 0.24, 10)
	s.addCrenellatedParapetLine(true, -halfW, halfW, backZ0-0.25, backZ0+0.30, wallH, 0.85, 0.75, norm.palette.hasSnowCap)

	// Left (-X) and right (+X) flanking defensive walls.
	addCurtainWallSegment(s, false, -halfD+wallT*0.5, halfD-wallT*0.5, -halfW+wallT*0.5, wallT, wallH, -1, false, norm.palette.hasSnowCap)
	addCurtainWallSegment(s, false, -halfD+wallT*0.5, halfD-wallT*0.5, halfW-wallT*0.5, wallT, wallH, 1, false, norm.palette.hasSnowCap)

	// Front corner bartizan turrets.
	turretR := max(1.15, wallT*0.68)
	for _, sign := range []float64{-1, 1} {
		addWatchTower(s, sign*halfW, halfD, turretR, wallH+2.0, 10, true, norm.palette.hasSnowCap, false)
	}

	// Drawbridge timber deck extending forward in +Z from the outer gate threshold.
	bridgeLen := max(3.6, D*0.48)
	bridgeHalfW := archHalfW * 0.96
	deckTopY := 0.24
	// Stone abutment piers under the drawbridge threshold and outer lip.
	s.trim.AddBox(-bridgeHalfW-0.25, bridgeHalfW+0.25, 0, deckTopY-0.06, frontZ1, frontZ1+0.55)
	s.trim.AddBox(-bridgeHalfW-0.25, bridgeHalfW+0.25, 0, deckTopY-0.06, frontZ1+bridgeLen-0.50, frontZ1+bridgeLen)
	// Longitudinal timber stringers.
	for _, sx := range []float64{-bridgeHalfW * 0.82, 0, bridgeHalfW * 0.82} {
		s.wood.AddBox(sx-0.12, sx+0.12, 0.02, deckTopY-0.06, frontZ1-0.20, frontZ1+bridgeLen)
	}
	// Transverse oak deck planks with subtle plank spacing.
	plankCount := max(8, int(math.Round(bridgeLen/0.36)))
	plankStep := bridgeLen / float64(plankCount)
	for i := range plankCount {
		pz0 := frontZ1 + float64(i)*plankStep + 0.02
		pz1 := pz0 + plankStep - 0.04
		s.wood.AddBox(-bridgeHalfW, bridgeHalfW, deckTopY-0.08, deckTopY, pz0, pz1)
	}
	// Side timber curb rails & transverse iron straps.
	s.wood.AddBox(-bridgeHalfW-0.14, -bridgeHalfW+0.04, deckTopY, deckTopY+0.18, frontZ1, frontZ1+bridgeLen)
	s.wood.AddBox(bridgeHalfW-0.04, bridgeHalfW+0.14, deckTopY, deckTopY+0.18, frontZ1, frontZ1+bridgeLen)
	for _, f := range []float64{0.25, 0.55, 0.85} {
		sz := frontZ1 + bridgeLen*f
		s.iron.AddBox(-bridgeHalfW, bridgeHalfW, deckTopY, deckTopY+0.03, sz-0.05, sz+0.05)
	}

	// Angled iron drawbridge chains from deck outer corners up to stone chain-ports above the gate arch.
	chainTopY := min(wallH-0.45, archTotalH+0.95)
	for _, sign := range []float64{-1, 1} {
		cx := sign * (bridgeHalfW - 0.06)
		p0 := [3]float64{cx, deckTopY + 0.14, frontZ1 + bridgeLen*0.82}
		p1 := [3]float64{cx, chainTopY, frontZ1 + 0.08}
		dx := p1[0] - p0[0]
		dy := p1[1] - p0[1]
		dz := p1[2] - p0[2]
		chainLen := math.Sqrt(dx*dx + dy*dy + dz*dz)
		pitch := math.Atan2(dz, dy)
		mid := [3]float64{0.5 * (p0[0] + p1[0]), 0.5 * (p0[1] + p1[1]), 0.5 * (p0[2] + p1[2])}
		s.iron.AddOrientedBox(mid, 0.045, chainLen*0.5, 0.045, pitch, 0, 0)
		// Chain port collar on wall face.
		s.iron.AddBox(cx-0.14, cx+0.14, chainTopY-0.14, chainTopY+0.14, frontZ1-0.04, frontZ1+0.16)
	}

	// Flanking entrance braziers.
	s.addBrazier(-bridgeHalfW-0.65, 0, frontZ1+bridgeLen-0.25, 1.35)
	s.addBrazier(bridgeHalfW+0.65, 0, frontZ1+bridgeLen-0.25, 1.35)

	cb := scenecore4.Box{
		Min: [3]float64{-halfW + wallT, 0, -halfD + wallT},
		Max: [3]float64{halfW - wallT, wallH, halfD - wallT},
	}
	rb := scenecore4.Box{
		Min: [3]float64{-halfW, wallH, -halfD},
		Max: [3]float64{halfW, wallH + 1.75, halfD},
	}
	s.courtyardBounds = &cb
	s.rampartBounds = &rb
	s.gateOpening = &FortressGateOpening{
		Width:  archHalfW * 2,
		Height: archTotalH,
		Depth:  wallT,
		Center: [3]float64{0, archTotalH * 0.5, 0.5 * (frontZ0 + frontZ1)},
		Bounds: scenecore4.Box{
			Min: [3]float64{-archHalfW, 0, frontZ0},
			Max: [3]float64{archHalfW, archTotalH, frontZ1},
		},
	}
}

// ---------------------------------------------------------------------------
// 6. fortress — complete assembled walled citadel
// ---------------------------------------------------------------------------

func buildFortressCitadel(s *fortressSlots, norm resolvedFortressSpec) {
	span := max(18.0, norm.size)
	halfSpan := span * 0.5
	wallH := norm.wallHeight
	towerH := max(norm.towerHeight, wallH+3.0)
	wallT := max(2.2, min(3.2, span*0.08))
	cornerR := max(2.4, min(4.0, span*0.105))

	// 1. 4 Corner Watchtowers at (+/-halfSpan, +/-halfSpan).
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			addWatchTower(s, sx*halfSpan, sz*halfSpan, cornerR, towerH, 14, true, norm.palette.hasSnowCap, false)
		}
	}

	// 2. Front Gatehouse centered on South (+Z) wall.
	ghSpec := norm
	ghSpec.size = max(9.5, min(14.0, span*0.36))
	ghSpec.towerHeight = max(towerH-0.5, wallH+3.5)
	ghHalfW := ghSpec.size * 0.5
	buildFortressGatehouse(s, ghSpec, 0, halfSpan)

	// 3. 4 Curtain Walls connecting the 4 corner towers (South split around the gatehouse).
	wallMargin := cornerR * 0.65
	// North (-Z) full curtain wall.
	addCurtainWallSegment(s, true, -halfSpan+wallMargin, halfSpan-wallMargin, -halfSpan, wallT, wallH, -1, false, norm.palette.hasSnowCap)
	// West (-X) and East (+X) curtain walls with interior access stairs.
	addCurtainWallSegment(s, false, -halfSpan+wallMargin, halfSpan-wallMargin, -halfSpan, wallT, wallH, -1, true, norm.palette.hasSnowCap)
	addCurtainWallSegment(s, false, -halfSpan+wallMargin, halfSpan-wallMargin, halfSpan, wallT, wallH, 1, true, norm.palette.hasSnowCap)
	// South (+Z) left and right wings flanking the gatehouse.
	southGap := ghHalfW - 0.6
	if halfSpan-wallMargin > southGap+0.8 {
		addCurtainWallSegment(s, true, -halfSpan+wallMargin, -southGap, halfSpan, wallT, wallH, 1, false, norm.palette.hasSnowCap)
		addCurtainWallSegment(s, true, southGap, halfSpan-wallMargin, halfSpan, wallT, wallH, 1, false, norm.palette.hasSnowCap)
	}

	// 4. Central Keep positioned in the inner courtyard (offset slightly toward -Z for a front bailey plaza).
	keepSpec := norm
	keepSpec.size = max(6.8, min(12.5, span*0.32))
	keepSpec.towerHeight = max(towerH+3.5, wallH+7.5)
	keepZ := -span * 0.12
	// Save gatehouse opening so keep's door doesn't overwrite the primary fortress gate opening.
	savedGate := s.gateOpening
	buildFortressKeep(s, keepSpec, 0, keepZ)
	s.gateOpening = savedGate

	// 5. Courtyard stone plaza paving slabs & avenue from gatehouse to keep.
	courtHalf := halfSpan - wallT*0.5 - 0.5
	s.trim.AddBox(-courtHalf, courtHalf, 0, 0.06, -courtHalf, courtHalf)
	// Raised central avenue cobble runner leading from front gatehouse to keep entrance.
	s.stone.AddBox(-2.2, 2.2, 0.04, 0.10, keepZ+keepSpec.size*0.5, halfSpan-wallT*0.5)

	// 6. Courtyard heraldic banners lining the approach avenue + corner braziers.
	bannerZ1 := keepZ + keepSpec.size*0.5 + (halfSpan-(keepZ+keepSpec.size*0.5))*0.30
	bannerZ2 := keepZ + keepSpec.size*0.5 + (halfSpan-(keepZ+keepSpec.size*0.5))*0.64
	bannerX := min(courtHalf-1.8, max(3.2, span*0.14))
	for _, bz := range []float64{bannerZ1, bannerZ2} {
		s.addBannerStandard(-bannerX, 0, bz, 4.4, 1.05, 1.85, math.Pi*0.5)
		s.addBannerStandard(bannerX, 0, bz, 4.4, 1.05, 1.85, -math.Pi*0.5)
	}
	// Courtyard corner braziers (glowing embers, especially prominent in obsidian theme).
	brazierOff := courtHalf - 2.0
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			s.addBrazier(sx*brazierOff, 0, sz*brazierOff, 1.45)
		}
	}

	cb := scenecore4.Box{
		Min: [3]float64{-courtHalf, 0, -courtHalf},
		Max: [3]float64{courtHalf, wallH, courtHalf},
	}
	rb := scenecore4.Box{
		Min: [3]float64{-halfSpan - wallT*0.5, wallH, -halfSpan - wallT*0.5},
		Max: [3]float64{halfSpan + wallT*0.5, wallH + 1.8, halfSpan + wallT*0.5},
	}
	s.courtyardBounds = &cb
	s.rampartBounds = &rb
}

func scaleBox(b *scenecore4.Box, s float64) *scenecore4.Box {
	if b == nil {
		return nil
	}
	out := scenecore4.Box{
		Min: [3]float64{b.Min[0] * s, b.Min[1] * s, b.Min[2] * s},
		Max: [3]float64{b.Max[0] * s, b.Max[1] * s, b.Max[2] * s},
	}
	return &out
}

func scaleGateOpening(g *FortressGateOpening, s float64) *FortressGateOpening {
	if g == nil {
		return nil
	}
	return &FortressGateOpening{
		Width:  g.Width * s,
		Height: g.Height * s,
		Depth:  g.Depth * s,
		Center: [3]float64{g.Center[0] * s, g.Center[1] * s, g.Center[2] * s},
		Bounds: *scaleBox(&g.Bounds, s),
	}
}

// BuildFortress generates a deterministic procedural medieval castle, keep, gatehouse,
// corner watchtower, curtain wall, barbican, or complete walled citadel grounded on Y = 0
// with world-scale UVs, unit normals, glTF tangents, and named PBR materials.
func BuildFortress(spec FortressSpec) (*sceneclothedit1.Scene, FortressStats, error) {
	norm, err := resolveFortressSpec(spec)
	if err != nil {
		return nil, FortressStats{}, err
	}

	var slots fortressSlots
	switch norm.piece {
	case FortressPieceKeep:
		buildFortressKeep(&slots, norm, 0, 0)
	case FortressPieceGatehouse:
		buildFortressGatehouse(&slots, norm, 0, 0)
	case FortressPieceCornerTower:
		buildFortressCornerTower(&slots, norm)
	case FortressPieceCurtainWall:
		buildFortressCurtainWall(&slots, norm)
	case FortressPieceBarbican:
		buildFortressBarbican(&slots, norm)
	case FortressPieceFortress:
		buildFortressCitadel(&slots, norm)
	}

	parseHex := func(hex string) math3d.Vec4 {
		c, err := scenescatter.ParseCurveColor(hex)
		if err != nil {
			return math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}
		}
		return c
	}

	pal := norm.palette
	emCol := parseHex(pal.emissiveColor)

	type slotDef struct {
		name      string
		builder   *fortressMeshBuilder
		color     math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}
	defs := []slotDef{
		{
			name:      "stone",
			builder:   &slots.stone,
			color:     parseHex(pal.stoneColor),
			roughness: pal.stoneRoughness,
			metallic:  pal.stoneMetallic,
		},
		{
			name:      "trim",
			builder:   &slots.trim,
			color:     parseHex(pal.trimColor),
			roughness: pal.trimRoughness,
			metallic:  pal.trimMetallic,
		},
		{
			name:      "roof",
			builder:   &slots.roof,
			color:     parseHex(pal.roofColor),
			roughness: pal.roofRoughness,
			metallic:  pal.roofMetallic,
		},
		{
			name:      "wood",
			builder:   &slots.wood,
			color:     parseHex(pal.woodColor),
			roughness: 0.80,
			metallic:  0.0,
		},
		{
			name:      "iron",
			builder:   &slots.iron,
			color:     parseHex(pal.ironColor),
			roughness: 0.36,
			metallic:  0.82,
		},
		{
			name:      "banner",
			builder:   &slots.banner,
			color:     parseHex(pal.bannerColor),
			roughness: 0.88,
			metallic:  0.0,
		},
		{
			name:      "snow",
			builder:   &slots.snow,
			color:     parseHex(pal.snowColor),
			roughness: 0.88,
			metallic:  0.0,
		},
		{
			name:      "emissive",
			builder:   &slots.emissive,
			color:     emCol,
			roughness: 0.25,
			metallic:  0.0,
			emissive: math3d.Vec3{
				X: emCol.X * pal.emissiveStrength,
				Y: emCol.Y * pal.emissiveStrength,
				Z: emCol.Z * pal.emissiveStrength,
			},
		},
	}

	// Compute global minY before scaling so we can ground strictly at Y = 0.
	minY := math.Inf(1)
	for _, sl := range defs {
		for _, p := range sl.builder.Pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, FortressStats{}, fmt.Errorf("scene: fortress %q produced no geometry", norm.piece)
	}
	yShift := -minY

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

	scF := float32(norm.scale)
	yShiftF := float32(yShift)
	nextID := uint32(1)

	for _, sl := range defs {
		if len(sl.builder.Pos) == 0 || len(sl.builder.Idx) == 0 {
			continue
		}
		if yShift != 0 || norm.scale != 1.0 {
			for i := range sl.builder.Pos {
				p := sl.builder.Pos[i]
				sl.builder.Pos[i] = math3d.Vec3{
					X: p.X * scF,
					Y: (p.Y + yShiftF) * scF,
					Z: p.Z * scF,
				}
				if norm.scale != 1.0 {
					sl.builder.Uv[i] = math3d.Vec2{
						X: sl.builder.Uv[i].X * scF,
						Y: sl.builder.Uv[i].Y * scF,
					}
				}
			}
		}

		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.builder.Pos,
			Normals:   sl.builder.Nrm,
			UVs:       sl.builder.Uv,
			Indices:   sl.builder.Idx,
		})
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, FortressStats{}, fmt.Errorf("scene: fortress %s %s tangents: %w", norm.piece, sl.name, err)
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
		usedMats = append(usedMats, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
		nextID++
	}

	nodeName := "fortress_" + strings.ReplaceAll(norm.piece, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, FortressStats{}, err
	}

	matNames := make(map[uint32]string, len(parts))
	for _, p := range parts {
		matNames[p.MaterialID] = p.Material.Name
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

	stats := FortressStats{
		Piece:           norm.piece,
		Theme:           norm.theme,
		Size:            norm.size,
		WallHeight:      norm.wallHeight,
		TowerHeight:     norm.towerHeight,
		Scale:           norm.scale,
		Seed:            norm.seed,
		Vertices:        totalVerts,
		Triangles:       totalTris,
		Materials:       usedMats,
		Bounds:          bounds,
		CourtyardBounds: scaleBox(slots.courtyardBounds, norm.scale),
		RampartBounds:   scaleBox(slots.rampartBounds, norm.scale),
		GateOpening:     scaleGateOpening(slots.gateOpening, norm.scale),
		HasUVs:          hasUVs,
		HasTangents:     hasTangents,
	}

	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	return sc, stats, nil
}
