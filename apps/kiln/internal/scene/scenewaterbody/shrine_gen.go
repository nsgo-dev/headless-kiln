package scenewaterbody

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural fantasy RPG landmark and shrine types for BuildShrine.
const (
	ShrineTypeWayshrine       = "wayshrine"
	ShrineTypePortalGate      = "portal-gate"
	ShrineTypeCrystalPylon    = "crystal-pylon"
	ShrineTypeHealingFountain = "healing-fountain"
	ShrineTypeRunestone       = "runestone"
	ShrineTypeSummoningCircle = "summoning-circle"
	ShrineTypeFloatingIsland  = "floating-island"
)

// Supported magical alignment themes controlling stone, trim, crystal, and emissive rune palettes.
const (
	ShrineAlignmentArcane = "arcane"
	ShrineAlignmentHoly   = "holy"
	ShrineAlignmentNature = "nature"
	ShrineAlignmentFire   = "fire"
	ShrineAlignmentVoid   = "void"
	ShrineAlignmentFrost  = "frost"
)

// Defaults for procedural fantasy shrine generation.
const (
	DefaultShrineType      = ShrineTypeWayshrine
	DefaultShrineAlignment = ShrineAlignmentArcane
	DefaultShrineEmissive  = 2.8
	DefaultShrineScale     = 1.0
	DefaultShrineSeed      = int64(1)
)

// ShrineTypes returns all 7 supported procedural fantasy shrine and landmark types in canonical order.
func ShrineTypes() []string {
	return []string{
		ShrineTypeWayshrine,
		ShrineTypePortalGate,
		ShrineTypeCrystalPylon,
		ShrineTypeHealingFountain,
		ShrineTypeRunestone,
		ShrineTypeSummoningCircle,
		ShrineTypeFloatingIsland,
	}
}

// ShrineAlignments returns all 6 supported magical alignment palettes in canonical order.
func ShrineAlignments() []string {
	return []string{
		ShrineAlignmentArcane,
		ShrineAlignmentHoly,
		ShrineAlignmentNature,
		ShrineAlignmentFire,
		ShrineAlignmentVoid,
		ShrineAlignmentFrost,
	}
}

// ShrineSpec configures procedural fantasy RPG shrine, portal, fountain, runestone,
// summoning circle, and floating island generation.
type ShrineSpec struct {
	Type             string  `json:"type,omitempty"`
	Alignment        string  `json:"alignment,omitempty"`
	Emissive         float64 `json:"emissive,omitempty"`
	EmissiveExplicit bool    `json:"-"`
	Scale            float64 `json:"scale,omitempty"`
	Seed             int64   `json:"seed,omitempty"`
}

// ShrineSocketInfo describes a named interact or VFX attachment socket exported as an empty glTF node.
type ShrineSocketInfo struct {
	Name          string     `json:"name"`
	Parent        string     `json:"parent"`
	LocalPosition [3]float64 `json:"localPosition"`
	WorldPosition [3]float64 `json:"worldPosition"`
}

// ShrineStats summarizes a generated procedural fantasy shrine or landmark.
type ShrineStats struct {
	Type        string             `json:"type"`
	Alignment   string             `json:"alignment"`
	Emissive    float64            `json:"emissive"`
	Scale       float64            `json:"scale"`
	Seed        int64              `json:"seed"`
	Vertices    int                `json:"vertices"`
	Triangles   int                `json:"triangles"`
	Materials   []string           `json:"materials"`
	Sockets     []ShrineSocketInfo `json:"sockets"`
	Bounds      scenecore4.Box     `json:"bounds"`
	HasUVs      bool               `json:"hasUVs"`
	HasTangents bool               `json:"hasTangents"`
}

type shrineAlignmentPalette struct {
	stoneHex       string
	trimHex        string
	accentHex      string
	primaryGlowHex string
	secondGlowHex  string
	crystalHex     string
	energyHex      string
	stoneRoughness float32
	stoneMetallic  float32
	trimRoughness  float32
	trimMetallic   float32
	accentRough    float32
	accentMetallic float32
	energyAlpha    float32
}

func paletteForShrineAlignment(alignment string) (shrineAlignmentPalette, bool) {
	switch alignment {
	case ShrineAlignmentArcane:
		return shrineAlignmentPalette{
			stoneHex:       "#595466",
			trimHex:        "#3d3a4f",
			accentHex:      "#39445c",
			primaryGlowHex: "#9b5cff",
			secondGlowHex:  "#38e8ff",
			crystalHex:     "#7c8cff",
			energyHex:      "#5a9cff",
			stoneRoughness: 0.82,
			stoneMetallic:  0.04,
			trimRoughness:  0.34,
			trimMetallic:   0.65,
			accentRough:    0.68,
			accentMetallic: 0.12,
			energyAlpha:    0.58,
		}, true
	case ShrineAlignmentHoly:
		return shrineAlignmentPalette{
			stoneHex:       "#dfd9cc",
			trimHex:        "#d4a843",
			accentHex:      "#b89c68",
			primaryGlowHex: "#ffd86b",
			secondGlowHex:  "#fff8dc",
			crystalHex:     "#ffe9a8",
			energyHex:      "#ffe699",
			stoneRoughness: 0.64,
			stoneMetallic:  0.02,
			trimRoughness:  0.22,
			trimMetallic:   0.92,
			accentRough:    0.58,
			accentMetallic: 0.18,
			energyAlpha:    0.56,
		}, true
	case ShrineAlignmentNature:
		return shrineAlignmentPalette{
			stoneHex:       "#6c7462",
			trimHex:        "#4e5b44",
			accentHex:      "#45783e",
			primaryGlowHex: "#32e88a",
			secondGlowHex:  "#7effd4",
			crystalHex:     "#46d994",
			energyHex:      "#3ce0a8",
			stoneRoughness: 0.88,
			stoneMetallic:  0.0,
			trimRoughness:  0.62,
			trimMetallic:   0.25,
			accentRough:    0.86,
			accentMetallic: 0.0,
			energyAlpha:    0.58,
		}, true
	case ShrineAlignmentFire:
		return shrineAlignmentPalette{
			stoneHex:       "#3b3536",
			trimHex:        "#292224",
			accentHex:      "#5c362c",
			primaryGlowHex: "#ff6a1a",
			secondGlowHex:  "#ff2a14",
			crystalHex:     "#ff7b2e",
			energyHex:      "#ff5c26",
			stoneRoughness: 0.84,
			stoneMetallic:  0.08,
			trimRoughness:  0.38,
			trimMetallic:   0.72,
			accentRough:    0.76,
			accentMetallic: 0.10,
			energyAlpha:    0.60,
		}, true
	case ShrineAlignmentVoid:
		return shrineAlignmentPalette{
			stoneHex:       "#252030",
			trimHex:        "#342442",
			accentHex:      "#3f2650",
			primaryGlowHex: "#c828ff",
			secondGlowHex:  "#7b1aff",
			crystalHex:     "#a83cff",
			energyHex:      "#b533ff",
			stoneRoughness: 0.56,
			stoneMetallic:  0.18,
			trimRoughness:  0.28,
			trimMetallic:   0.78,
			accentRough:    0.66,
			accentMetallic: 0.15,
			energyAlpha:    0.62,
		}, true
	case ShrineAlignmentFrost:
		return shrineAlignmentPalette{
			stoneHex:       "#9eb0be",
			trimHex:        "#6d8499",
			accentHex:      "#b6ccd9",
			primaryGlowHex: "#6ce0ff",
			secondGlowHex:  "#e0f8ff",
			crystalHex:     "#9be8ff",
			energyHex:      "#7ce4ff",
			stoneRoughness: 0.58,
			stoneMetallic:  0.06,
			trimRoughness:  0.26,
			trimMetallic:   0.74,
			accentRough:    0.50,
			accentMetallic: 0.08,
			energyAlpha:    0.55,
		}, true
	default:
		return shrineAlignmentPalette{}, false
	}
}

type resolvedShrineSpec struct {
	shrineType string
	alignment  string
	palette    shrineAlignmentPalette
	emissive   float64
	scale      float64
	seed       int64
}

func resolveShrineSpec(spec ShrineSpec) (resolvedShrineSpec, error) {
	st := strings.ToLower(strings.TrimSpace(spec.Type))
	if st == "" {
		st = DefaultShrineType
	}
	validType := false
	for _, t := range ShrineTypes() {
		if st == t {
			validType = true
			break
		}
	}
	if !validType {
		return resolvedShrineSpec{}, fmt.Errorf("scene: unsupported shrine type %q (want one of: %s)", spec.Type, strings.Join(ShrineTypes(), ", "))
	}

	al := strings.ToLower(strings.TrimSpace(spec.Alignment))
	if al == "" {
		al = DefaultShrineAlignment
	}
	pal, ok := paletteForShrineAlignment(al)
	if !ok {
		return resolvedShrineSpec{}, fmt.Errorf("scene: unsupported shrine alignment %q (want one of: %s)", spec.Alignment, strings.Join(ShrineAlignments(), ", "))
	}

	emissive := spec.Emissive
	if !spec.EmissiveExplicit && emissive == 0 {
		emissive = DefaultShrineEmissive
	}
	if math.IsNaN(emissive) || math.IsInf(emissive, 0) || emissive < 0 {
		return resolvedShrineSpec{}, fmt.Errorf("scene: shrine emissive must be >= 0, got %v", spec.Emissive)
	}

	scale := spec.Scale
	if scale == 0 {
		scale = DefaultShrineScale
	}
	if !sceneprop.IsPositiveFinite(scale) {
		return resolvedShrineSpec{}, fmt.Errorf("scene: shrine scale must be positive, got %v", spec.Scale)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultShrineSeed
	}

	return resolvedShrineSpec{
		shrineType: st,
		alignment:  al,
		palette:    pal,
		emissive:   emissive,
		scale:      scale,
		seed:       seed,
	}, nil
}

// shrineMeshBuilder accumulates positions, normals, UVs, and triangle indices for one material slot.
type shrineMeshBuilder struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

func (b *shrineMeshBuilder) AddTri(p0, p1, p2, n [3]float64) {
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

func (b *shrineMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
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

func (b *shrineMeshBuilder) AddBox(x0, x1, y0, y1, z0, z1 float64) {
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

func (b *shrineMeshBuilder) AddOrientedBox(center [3]float64, hx, hy, hz, rx, ry, rz float64) {
	if hx <= 1e-9 || hy <= 1e-9 || hz <= 1e-9 {
		return
	}
	corners := [8][3]float64{
		{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz},
		{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {-hx, hy, -hz},
	}
	for i := range corners {
		corners[i] = sceneperf.RuinsTransform(corners[i], center, rx, ry, rz)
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

func (b *shrineMeshBuilder) AddTaperedBox(cx, cz, y0, y1, bx, bz, tx, tz float64) {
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

	fn := func(a, bp, c [3]float64) [3]float64 {
		e1 := [3]float64{bp[0] - a[0], bp[1] - a[1], bp[2] - a[2]}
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

// addLoftedRings connects a sequence of closed rings with equal vertex counts,
// optionally capping bottom and top.
func (b *shrineMeshBuilder) AddLoftedRings(rings [][][3]float64, capBottom, capTop bool) {
	if len(rings) < 2 {
		return
	}
	segs := len(rings[0])
	if segs < 3 {
		return
	}
	for ri := 0; ri < len(rings)-1; ri++ {
		r0 := rings[ri]
		r1 := rings[ri+1]
		if len(r0) != segs || len(r1) != segs {
			continue
		}
		for si := range segs {
			sn := (si + 1) % segs
			p0, p1, p2, p3 := r0[si], r0[sn], r1[sn], r1[si]
			e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
			e2 := [3]float64{p3[0] - p0[0], p3[1] - p0[1], p3[2] - p0[2]}
			n := scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))
			b.AddQuad(p0, p1, p2, p3, n)
		}
	}
	if capBottom {
		r := rings[0]
		var c [3]float64
		for _, p := range r {
			c[0] += p[0]
			c[1] += p[1]
			c[2] += p[2]
		}
		inv := 1.0 / float64(segs)
		c[0], c[1], c[2] = c[0]*inv, c[1]*inv, c[2]*inv
		for si := range segs {
			sn := (si + 1) % segs
			b.AddTri(c, r[sn], r[si], [3]float64{0, -1, 0})
		}
	}
	if capTop {
		r := rings[len(rings)-1]
		var c [3]float64
		for _, p := range r {
			c[0] += p[0]
			c[1] += p[1]
			c[2] += p[2]
		}
		inv := 1.0 / float64(segs)
		c[0], c[1], c[2] = c[0]*inv, c[1]*inv, c[2]*inv
		for si := range segs {
			sn := (si + 1) % segs
			b.AddTri(c, r[si], r[sn], [3]float64{0, 1, 0})
		}
	}
}

func (b *shrineMeshBuilder) AddRingToTip(ring [][3]float64, tip [3]float64) {
	segs := len(ring)
	if segs < 3 {
		return
	}
	for si := range segs {
		sn := (si + 1) % segs
		p0, p1 := ring[si], ring[sn]
		e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
		e2 := [3]float64{tip[0] - p0[0], tip[1] - p0[1], tip[2] - p0[2]}
		n := scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))
		b.AddTri(p0, p1, tip, n)
	}
}

func shrineCircleRing(cx, y, cz, r float64, segs int, phase float64) [][3]float64 {
	ring := make([][3]float64, segs)
	for i := range segs {
		ang := phase + 2.0*math.Pi*float64(i)/float64(segs)
		ring[i] = [3]float64{cx + r*math.Cos(ang), y, cz - r*math.Sin(ang)}
	}
	return ring
}

func (b *shrineMeshBuilder) AddCylinder(cx, cz, y0, y1, rBot, rTop float64, segs int, phase float64) {
	if y1 <= y0+1e-9 || segs < 3 {
		return
	}
	r0 := shrineCircleRing(cx, y0, cz, rBot, segs, phase)
	r1 := shrineCircleRing(cx, y1, cz, rTop, segs, phase)
	b.AddLoftedRings([][][3]float64{r0, r1}, true, true)
}

// addAnnulus emits a closed circular ring (hollow cylinder wall with top and bottom caps)
// from y0 to y1 with inner radius rIn and outer radius rOut.
func (b *shrineMeshBuilder) addAnnulus(cx, cz, y0, y1, rIn, rOut float64, segs int, phase float64) {
	if y1 <= y0+1e-9 || rOut <= rIn+1e-6 || segs < 3 {
		return
	}
	outBot := shrineCircleRing(cx, y0, cz, rOut, segs, phase)
	outTop := shrineCircleRing(cx, y1, cz, rOut, segs, phase)
	inBot := shrineCircleRing(cx, y0, cz, rIn, segs, phase)
	inTop := shrineCircleRing(cx, y1, cz, rIn, segs, phase)

	for si := range segs {
		sn := (si + 1) % segs
		// Outer wall.
		p0, p1, p2, p3 := outBot[si], outBot[sn], outTop[sn], outTop[si]
		e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
		e2 := [3]float64{p3[0] - p0[0], p3[1] - p0[1], p3[2] - p0[2]}
		b.AddQuad(p0, p1, p2, p3, scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2)))

		// Inner wall (facing inward).
		i0, i1, i2, i3 := inBot[sn], inBot[si], inTop[si], inTop[sn]
		ie1 := [3]float64{i1[0] - i0[0], i1[1] - i0[1], i1[2] - i0[2]}
		ie2 := [3]float64{i3[0] - i0[0], i3[1] - i0[1], i3[2] - i0[2]}
		b.AddQuad(i0, i1, i2, i3, scenescatter.CVecNormalize(scenescatter.SVecCross(ie1, ie2)))

		// Top cap.
		b.AddQuad(outTop[si], outTop[sn], inTop[sn], inTop[si], [3]float64{0, 1, 0})
		// Bottom cap.
		b.AddQuad(inBot[si], inBot[sn], outBot[sn], outBot[si], [3]float64{0, -1, 0})
	}
}

// addDoubleCrystal emits a levitating faceted double-terminated crystal centered at center,
// oriented along unit direction dir, with half-length halfLen and mid-radius radius.
func (b *shrineMeshBuilder) addDoubleCrystal(center, dir [3]float64, halfLen, radius float64, sides int, phase float64) {
	if sides < 4 {
		sides = 6
	}
	d := scenescatter.CVecNormalize(dir)
	up := [3]float64{0, 1, 0}
	if math.Abs(scenescatter.CVecDot(d, up)) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := scenescatter.CVecNormalize(scenescatter.SVecCross(up, d))
	v := scenescatter.CVecNormalize(scenescatter.SVecCross(d, u))

	makeRing := func(dist, rad float64) [][3]float64 {
		ring := make([][3]float64, sides)
		ox := center[0] + d[0]*dist
		oy := center[1] + d[1]*dist
		oz := center[2] + d[2]*dist
		for i := range sides {
			a := phase + 2.0*math.Pi*float64(i)/float64(sides)
			ca, sa := math.Cos(a), math.Sin(a)
			ring[i] = [3]float64{
				ox + (u[0]*ca-v[0]*sa)*rad,
				oy + (u[1]*ca-v[1]*sa)*rad,
				oz + (u[2]*ca-v[2]*sa)*rad,
			}
		}
		return ring
	}

	rBot := makeRing(-halfLen*0.38, radius*0.78)
	rMid := makeRing(0, radius)
	rTop := makeRing(halfLen*0.42, radius*0.84)
	botTip := [3]float64{center[0] - d[0]*halfLen, center[1] - d[1]*halfLen, center[2] - d[2]*halfLen}
	topTip := [3]float64{center[0] + d[0]*halfLen, center[1] + d[1]*halfLen, center[2] + d[2]*halfLen}

	b.AddLoftedRings([][][3]float64{rBot, rMid, rTop}, false, false)
	b.AddRingToTip(rTop, topTip)
	// Reverse rBot winding so bottom cone faces outward.
	revBot := make([][3]float64, sides)
	for i := range sides {
		revBot[i] = rBot[sides-1-i]
	}
	b.AddRingToTip(revBot, botTip)
}

// addCrystalStalactite emits a single-terminated faceted crystal prism from base along dir.
func (b *shrineMeshBuilder) addCrystalStalactite(base, dir [3]float64, length, radius float64, sides int, phase float64) {
	if sides < 4 {
		sides = 6
	}
	d := scenescatter.CVecNormalize(dir)
	up := [3]float64{0, 1, 0}
	if math.Abs(scenescatter.CVecDot(d, up)) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := scenescatter.CVecNormalize(scenescatter.SVecCross(up, d))
	v := scenescatter.CVecNormalize(scenescatter.SVecCross(d, u))

	makeRing := func(dist, rad float64) [][3]float64 {
		ring := make([][3]float64, sides)
		ox := base[0] + d[0]*dist
		oy := base[1] + d[1]*dist
		oz := base[2] + d[2]*dist
		for i := range sides {
			a := phase + 2.0*math.Pi*float64(i)/float64(sides)
			ca, sa := math.Cos(a), math.Sin(a)
			ring[i] = [3]float64{
				ox + (u[0]*ca-v[0]*sa)*rad,
				oy + (u[1]*ca-v[1]*sa)*rad,
				oz + (u[2]*ca-v[2]*sa)*rad,
			}
		}
		return ring
	}

	r0 := makeRing(0, radius)
	r1 := makeRing(length*0.62, radius*0.72)
	tip := [3]float64{base[0] + d[0]*length, base[1] + d[1]*length, base[2] + d[2]*length}
	b.AddLoftedRings([][][3]float64{r0, r1}, true, false)
	b.AddRingToTip(r1, tip)
}

// addCylinderBetween emits a closed N-sided tapered tube from p0 to p1.
func (b *shrineMeshBuilder) AddCylinderBetween(p0, p1 [3]float64, r0, r1 float64, segs int) {
	d := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	dist := math.Sqrt(scenescatter.CVecDot(d, d))
	if dist <= 1e-8 || segs < 3 {
		return
	}
	dn := [3]float64{d[0] / dist, d[1] / dist, d[2] / dist}
	up := [3]float64{0, 1, 0}
	if math.Abs(scenescatter.CVecDot(dn, up)) > 0.92 {
		up = [3]float64{1, 0, 0}
	}
	u := scenescatter.CVecNormalize(scenescatter.SVecCross(up, dn))
	v := scenescatter.CVecNormalize(scenescatter.SVecCross(dn, u))

	makeRing := func(orig [3]float64, rad float64) [][3]float64 {
		ring := make([][3]float64, segs)
		for i := range segs {
			a := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(a), math.Sin(a)
			ring[i] = [3]float64{
				orig[0] + (u[0]*ca-v[0]*sa)*rad,
				orig[1] + (u[1]*ca-v[1]*sa)*rad,
				orig[2] + (u[2]*ca-v[2]*sa)*rad,
			}
		}
		return ring
	}
	b.AddLoftedRings([][][3]float64{makeRing(p0, r0), makeRing(p1, r1)}, true, true)
}

// addStoneRock emits a faceted noise-displaced rock resting flush on yBase.
func (b *shrineMeshBuilder) addStoneRock(cx, yBase, cz, rx, ry, rz float64, rng *sceneperf.RockRNG, seed uint64) {
	dirs, indices := sceneperf.BuildGeodesicIcosphere(1)
	yaw := rng.RangeFloat(0, 2*math.Pi)
	pitch := rng.Signed(0.22)
	nOff := [3]float64{rng.RangeFloat(-15, 15), rng.RangeFloat(-15, 15), rng.RangeFloat(-15, 15)}

	pts := make([][3]float64, len(dirs))
	minY := math.Inf(1)
	for i, d := range dirs {
		n := sceneperf.RockFBM([3]float64{d[0]*2.0 + nOff[0], d[1]*2.0 + nOff[1], d[2]*2.0 + nOff[2]}, 3, seed)
		rad := max(0.55, 1.0+0.26*n)
		lp := [3]float64{d[0] * rad * rx, d[1] * rad * ry, d[2] * rad * rz}
		wp := sceneperf.RuinsTransform(lp, [3]float64{0, 0, 0}, pitch, yaw, 0)
		if wp[1] < minY {
			minY = wp[1]
		}
		pts[i] = wp
	}

	cutY := minY + 0.14*ry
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
		b.AddTri(p0, p1, p2, scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2)))
	}
}

// addRuneGlyph emits a carved geometric fantasy rune glyph (vertical stave + angled branches)
// centered at center, lying in the local XY plane facing +Z, rotated around Y by yaw.
func (b *shrineMeshBuilder) addRuneGlyph(center [3]float64, width, height, depth, yaw float64, variant int) {
	t := max(0.014, width*0.14)
	hd := depth * 0.5
	addStroke := func(lx, ly, hx, hy, rz float64) {
		c := sceneperf.RuinsTransform([3]float64{lx, ly, 0}, center, 0, yaw, 0)
		b.AddOrientedBox(c, hx, hy, hd, 0, yaw, rz)
	}
	// Central vertical stave.
	addStroke(0, 0, t*0.5, height*0.5, 0)
	switch variant % 4 {
	case 0:
		// Diamond + upper chevron.
		addStroke(width*0.24, height*0.20, width*0.28, t*0.45, -0.68)
		addStroke(-width*0.24, height*0.20, width*0.28, t*0.45, 0.68)
		addStroke(width*0.22, -height*0.16, width*0.26, t*0.45, 0.68)
		addStroke(-width*0.22, -height*0.16, width*0.26, t*0.45, -0.68)
	case 1:
		// Twin diagonal rune arms + crossbar.
		addStroke(width*0.22, height*0.26, width*0.28, t*0.45, 0.58)
		addStroke(-width*0.22, -height*0.22, width*0.28, t*0.45, 0.58)
		addStroke(0, 0, width*0.36, t*0.45, 0)
	case 2:
		// Arcane trident forks.
		addStroke(width*0.28, height*0.18, t*0.45, height*0.26, -0.25)
		addStroke(-width*0.28, height*0.18, t*0.45, height*0.26, 0.25)
		addStroke(0, -height*0.12, width*0.34, t*0.45, 0)
	case 3:
		// Hourglass sigil.
		addStroke(0, height*0.38, width*0.38, t*0.45, 0)
		addStroke(0, -height*0.38, width*0.38, t*0.45, 0)
		addStroke(0, 0, width*0.34, t*0.45, 0.78)
		addStroke(0, 0, width*0.34, t*0.45, -0.78)
	}
}

func (b *shrineMeshBuilder) scaleAndShift(scale, dy float64) {
	for i := range b.Pos {
		b.Pos[i].X = float32(float64(b.Pos[i].X) * scale)
		b.Pos[i].Y = float32(float64(b.Pos[i].Y)*scale + dy)
		b.Pos[i].Z = float32(float64(b.Pos[i].Z) * scale)
	}
}

type shrineSocketDef struct {
	name string
	pos  [3]float64
}

type shrineBuilderSet struct {
	stone           shrineMeshBuilder
	trim            shrineMeshBuilder
	accent          shrineMeshBuilder
	crystal         shrineMeshBuilder
	emissiveRune    shrineMeshBuilder
	emissiveSecond  shrineMeshBuilder
	energy          shrineMeshBuilder
	sockets         []shrineSocketDef
	accentName      string
	accentColorHex  string
	accentRoughness float32
	accentMetallic  float32
}

// BuildShrine generates a deterministic procedural fantasy RPG shrine, portal gate,
// crystal pylon, healing fountain, runestone, summoning circle, or floating island
// with glowing emissive runes, clean UVs, unit normals, glTF tangents, and named
// interact/VFX attachment sockets.
func BuildShrine(spec ShrineSpec) (*sceneclothedit1.Scene, ShrineStats, error) {
	norm, err := resolveShrineSpec(spec)
	if err != nil {
		return nil, ShrineStats{}, err
	}

	rng := sceneperf.NewRockRNG(norm.seed ^ 0x534852494e45)
	noiseSeed := uint64(norm.seed) ^ 0x9e3779b97f4a7c15
	bs := shrineBuilderSet{
		accentName:      "accent",
		accentColorHex:  norm.palette.accentHex,
		accentRoughness: norm.palette.accentRough,
		accentMetallic:  norm.palette.accentMetallic,
	}

	switch norm.shrineType {
	case ShrineTypeWayshrine:
		buildShrineWayshrine(&bs, rng, noiseSeed)
	case ShrineTypePortalGate:
		buildShrinePortalGate(&bs, rng, noiseSeed)
	case ShrineTypeCrystalPylon:
		buildShrineCrystalPylon(&bs, rng, noiseSeed)
	case ShrineTypeHealingFountain:
		buildShrineHealingFountain(&bs, rng, noiseSeed)
	case ShrineTypeRunestone:
		buildShrineRunestone(&bs, rng, noiseSeed)
	case ShrineTypeSummoningCircle:
		buildShrineSummoningCircle(&bs, rng, noiseSeed)
	case ShrineTypeFloatingIsland:
		buildShrineFloatingIsland(&bs, rng, noiseSeed)
	}

	builders := []*shrineMeshBuilder{
		&bs.stone, &bs.trim, &bs.accent, &bs.crystal,
		&bs.emissiveRune, &bs.emissiveSecond, &bs.energy,
	}

	// Compute raw Y extents to align to Y = 0:
	// - All grounded shrines rest flush with minY == 0.
	// - Floating island aligns its flat grassy top plateau to maxY == 0.
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, b := range builders {
		for _, p := range b.Pos {
			y := float64(p.Y)
			if y < minY {
				minY = y
			}
			if y > maxY {
				maxY = y
			}
		}
	}

	var dy float64
	if !math.IsInf(minY, 0) {
		if norm.shrineType == ShrineTypeFloatingIsland {
			dy = -maxY * norm.scale
		} else {
			dy = -minY * norm.scale
		}
	}
	for _, b := range builders {
		b.scaleAndShift(norm.scale, dy)
	}
	for i := range bs.sockets {
		bs.sockets[i].pos[0] *= norm.scale
		bs.sockets[i].pos[1] = bs.sockets[i].pos[1]*norm.scale + dy
		bs.sockets[i].pos[2] *= norm.scale
	}

	// Resolve alignment colors.
	stoneCol, err := scenescatter.ParseCurveColor(norm.palette.stoneHex)
	if err != nil {
		return nil, ShrineStats{}, err
	}
	trimCol, err := scenescatter.ParseCurveColor(norm.palette.trimHex)
	if err != nil {
		return nil, ShrineStats{}, err
	}
	accentCol, err := scenescatter.ParseCurveColor(bs.accentColorHex)
	if err != nil {
		return nil, ShrineStats{}, err
	}
	crystalCol, err := scenescatter.ParseCurveColor(norm.palette.crystalHex)
	if err != nil {
		return nil, ShrineStats{}, err
	}
	primaryGlowCol, err := scenescatter.ParseCurveColor(norm.palette.primaryGlowHex)
	if err != nil {
		return nil, ShrineStats{}, err
	}
	secondGlowCol, err := scenescatter.ParseCurveColor(norm.palette.secondGlowHex)
	if err != nil {
		return nil, ShrineStats{}, err
	}
	energyCol, err := scenescatter.ParseCurveColor(norm.palette.energyHex)
	if err != nil {
		return nil, ShrineStats{}, err
	}
	energyCol.W = norm.palette.energyAlpha

	emScale := float32(norm.emissive)
	primaryEm := math3d.Vec3{
		X: primaryGlowCol.X * emScale,
		Y: primaryGlowCol.Y * emScale,
		Z: primaryGlowCol.Z * emScale,
	}
	secondEm := math3d.Vec3{
		X: secondGlowCol.X * emScale,
		Y: secondGlowCol.Y * emScale,
		Z: secondGlowCol.Z * emScale,
	}
	crystalEm := math3d.Vec3{
		X: primaryGlowCol.X * emScale * 0.45,
		Y: primaryGlowCol.Y * emScale * 0.45,
		Z: primaryGlowCol.Z * emScale * 0.45,
	}
	energyEm := math3d.Vec3{
		X: energyCol.X * emScale * 0.72,
		Y: energyCol.Y * emScale * 0.72,
		Z: energyCol.Z * emScale * 0.72,
	}

	type slotSpec struct {
		name        string
		builder     *shrineMeshBuilder
		color       math3d.Vec4
		roughness   float32
		metallic    float32
		emissive    math3d.Vec3
		alphaMode   render3d.AlphaMode
		doubleSided bool
	}

	energySlotName := "portal_energy"
	if norm.shrineType == ShrineTypeHealingFountain {
		energySlotName = "healing_water"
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
			name:      bs.accentName,
			builder:   &bs.accent,
			color:     accentCol,
			roughness: bs.accentRoughness,
			metallic:  bs.accentMetallic,
		},
		{
			name:      "crystal",
			builder:   &bs.crystal,
			color:     crystalCol,
			roughness: 0.14,
			metallic:  0.12,
			emissive:  crystalEm,
		},
		{
			name:      "emissive_rune",
			builder:   &bs.emissiveRune,
			color:     primaryGlowCol,
			roughness: 0.16,
			metallic:  0.04,
			emissive:  primaryEm,
		},
		{
			name:      "emissive_accent",
			builder:   &bs.emissiveSecond,
			color:     secondGlowCol,
			roughness: 0.14,
			metallic:  0.04,
			emissive:  secondEm,
		},
		{
			name:        energySlotName,
			builder:     &bs.energy,
			color:       energyCol,
			roughness:   0.08,
			metallic:    0.04,
			emissive:    energyEm,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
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
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, ShrineStats{}, fmt.Errorf("scene: shrine %s %s tangents: %w", norm.shrineType, sl.name, err)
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
			Name:        sl.name,
			BaseColor:   sl.color,
			Roughness:   sl.roughness,
			Metallic:    sl.metallic,
			Emissive:    sl.emissive,
			AlphaMode:   sl.alphaMode,
			DoubleSided: sl.doubleSided,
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
		return nil, ShrineStats{}, fmt.Errorf("scene: shrine %q produced no geometry", norm.shrineType)
	}

	nodeName := "shrine_" + strings.ReplaceAll(norm.shrineType, "-", "_")
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, ShrineStats{}, err
	}

	objects := map[string]*scene3d.Node{
		nodeName: meshNode,
	}
	socketInfos := make([]ShrineSocketInfo, 0, len(bs.sockets))
	for _, sd := range bs.sockets {
		sn := scene3d.NewNode(sd.name)
		sn.SetPosition(math3d.Vec3{
			X: float32(sd.pos[0]),
			Y: float32(sd.pos[1]),
			Z: float32(sd.pos[2]),
		})
		if err := meshNode.AddChild(sn); err != nil {
			return nil, ShrineStats{}, err
		}
		objects[sd.name] = sn
		wt := sn.WorldTransform()
		socketInfos = append(socketInfos, ShrineSocketInfo{
			Name:          sd.name,
			Parent:        nodeName,
			LocalPosition: vec3ToArray64(sn.Local.Pos),
			WorldPosition: vec3ToArray64(wt.Pos),
		})
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: objects,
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
	stats := ShrineStats{
		Type:        norm.shrineType,
		Alignment:   norm.alignment,
		Emissive:    norm.emissive,
		Scale:       norm.scale,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Sockets:     socketInfos,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return sc, stats, nil
}

// ExportShrineGLB exports a shrine Scene to binary glTF 2.0 (.glb), preserving the
// shrine mesh node and attaching all empty interact/VFX socket nodes under it.
func ExportShrineGLB(sc *sceneclothedit1.Scene, stats ShrineStats) ([]byte, scenemodel.ExportReport, error) {
	if sc == nil || sc.Built == nil {
		return nil, scenemodel.ExportReport{}, fmt.Errorf("scene: nil shrine scene")
	}
	glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		return nil, report, err
	}
	if len(stats.Sockets) == 0 {
		return glb, report, nil
	}

	patched, added, err := injectShrineSocketNodes(glb, stats.Sockets)
	if err != nil {
		return nil, report, err
	}
	report.Nodes += added
	return patched, report, nil
}

// injectShrineSocketNodes appends empty glTF socket nodes under their parent node in the GLB.
func injectShrineSocketNodes(glb []byte, sockets []ShrineSocketInfo) ([]byte, int, error) {
	rawDoc, bin, err := scenecore3.UnpackGLB(glb)
	if err != nil {
		return nil, 0, fmt.Errorf("scene: unpack shrine glb: %w", err)
	}
	nodesRaw, ok := rawDoc["nodes"]
	if !ok {
		return nil, 0, fmt.Errorf("scene: shrine glb missing nodes array")
	}
	var nodes []map[string]any
	if err := json.Unmarshal(nodesRaw, &nodes); err != nil {
		return nil, 0, fmt.Errorf("scene: decode shrine glb nodes: %w", err)
	}

	nodeIndexByName := make(map[string]int, len(nodes))
	for i, n := range nodes {
		if name, ok := n["name"].(string); ok && name != "" {
			nodeIndexByName[name] = i
		}
	}

	added := 0
	for _, s := range sockets {
		parentIdx, ok := nodeIndexByName[s.Parent]
		if !ok {
			return nil, 0, fmt.Errorf("scene: shrine socket %q parent node %q not found in glb", s.Name, s.Parent)
		}
		sockNode := map[string]any{
			"name": s.Name,
		}
		if s.LocalPosition[0] != 0 || s.LocalPosition[1] != 0 || s.LocalPosition[2] != 0 {
			sockNode["translation"] = []float64{
				roundTurretCoord(s.LocalPosition[0]),
				roundTurretCoord(s.LocalPosition[1]),
				roundTurretCoord(s.LocalPosition[2]),
			}
		}
		childIdx := len(nodes)
		nodes = append(nodes, sockNode)
		nodeIndexByName[s.Name] = childIdx

		var children []int
		if rawChildren, exists := nodes[parentIdx]["children"]; exists {
			switch existing := rawChildren.(type) {
			case []any:
				for _, item := range existing {
					if f, ok := item.(float64); ok {
						children = append(children, int(f))
					}
				}
			case []int:
				children = append(children, existing...)
			}
		}
		children = append(children, childIdx)
		nodes[parentIdx]["children"] = children
		added++
	}

	encodedNodes, err := json.Marshal(nodes)
	if err != nil {
		return nil, 0, fmt.Errorf("scene: encode shrine glb nodes: %w", err)
	}
	rawDoc["nodes"] = encodedNodes
	jb, err := json.Marshal(rawDoc)
	if err != nil {
		return nil, 0, fmt.Errorf("scene: encode shrine glb json: %w", err)
	}
	return scenecore1.PackGLB(jb, bin), added, nil
}

func shrineRandInt(rng *sceneperf.RockRNG, n int) int {
	if n <= 1 {
		return 0
	}
	return int(rng.NextUint64() % uint64(n))
}

// buildShrineWayshrine builds a fantasy RPG fast-travel wayshrine:
// stepped stone pedestal + 4-pillar roofed alcove shrine + carved back stele +
// floating glowing beacon crystal + socket_interact & socket_vfx_beacon.
func buildShrineWayshrine(bs *shrineBuilderSet, rng *sceneperf.RockRNG, _ uint64) {
	bs.accentName = "roof_slate"
	wScale := rng.RangeFloat(0.95, 1.06)

	// 3-tier stepped octagonal stone pedestal (y = 0..0.52).
	bs.stone.AddCylinder(0, 0, 0.00, 0.18, 1.24*wScale, 1.18*wScale, 8, math.Pi/8)
	bs.stone.AddCylinder(0, 0, 0.18, 0.36, 1.00*wScale, 0.96*wScale, 8, math.Pi/8)
	bs.stone.AddCylinder(0, 0, 0.36, 0.52, 0.80*wScale, 0.78*wScale, 8, math.Pi/8)
	bs.trim.AddCylinder(0, 0, 0.48, 0.54, 0.82*wScale, 0.80*wScale, 8, math.Pi/8)

	// Central focus altar plinth beneath the floating crystal.
	bs.stone.AddTaperedBox(0, 0, 0.52, 1.08, 0.34, 0.34, 0.28, 0.28)
	bs.trim.AddBox(-0.32, 0.32, 1.06, 1.14, -0.32, 0.32)
	bs.emissiveRune.addAnnulus(0, 0, 1.14, 1.17, 0.16, 0.24, 16, 0)

	// 4 carved corner pillars supporting the alcove canopy.
	px, pz := 0.60*wScale, 0.56*wScale
	pillarCoords := [4][2]float64{{-px, pz}, {px, pz}, {px, -pz}, {-px, -pz}}
	for idx, pc := range pillarCoords {
		// Base plinth & shaft & capital.
		bs.trim.AddBox(pc[0]-0.14, pc[0]+0.14, 0.52, 0.66, pc[1]-0.14, pc[1]+0.14)
		bs.stone.AddTaperedBox(pc[0], pc[1], 0.66, 2.48, 0.11, 0.11, 0.095, 0.095)
		bs.trim.AddBox(pc[0]-0.14, pc[0]+0.14, 2.48, 2.62, pc[1]-0.14, pc[1]+0.14)

		// Glowing rune strip facing outward along the front pillars.
		if idx < 2 {
			bs.emissiveRune.AddBox(pc[0]-0.025, pc[0]+0.025, 0.88, 2.26, pc[1]+0.095, pc[1]+0.12)
		}
	}

	// Back alcove stone stele with inlaid glowing rune glyph.
	bs.stone.AddBox(-0.46*wScale, 0.46*wScale, 0.52, 2.48, -pz-0.08, -pz+0.08)
	bs.trim.AddBox(-0.52*wScale, 0.52*wScale, 2.38, 2.52, -pz-0.11, -pz+0.11)
	bs.emissiveRune.addRuneGlyph([3]float64{0, 1.72, -pz + 0.095}, 0.46, 0.92, 0.035, 0, shrineRandInt(rng, 4))

	// Carved cornice beams framing the roofed alcove.
	bs.stone.AddBox(-px-0.18, px+0.18, 2.62, 2.82, -pz-0.18, pz+0.18)
	bs.trim.AddBox(-px-0.22, px+0.22, 2.78, 2.88, -pz-0.22, pz+0.22)

	// Tiered fantasy shrine roof + ridge + finial spire.
	bs.accent.AddTaperedBox(0, 0, 2.88, 3.24, px+0.34, pz+0.32, px*0.65, pz*0.62)
	bs.accent.AddTaperedBox(0, 0, 3.24, 3.58, px*0.72, pz*0.68, 0.10, 0.10)
	bs.trim.AddBox(-0.14, 0.14, 3.56, 3.68, -0.14, 0.14)
	bs.crystal.addDoubleCrystal([3]float64{0, 3.86, 0}, [3]float64{0, 1, 0}, 0.22, 0.08, 6, 0)

	// Floating glowing beacon crystal inside the alcove + orbiting halo ring.
	beaconCenter := [3]float64{0, 1.82, 0.04}
	bs.crystal.addDoubleCrystal(beaconCenter, [3]float64{0, 1, 0}, 0.42, 0.17, 6, math.Pi/6)
	bs.emissiveSecond.addDoubleCrystal(beaconCenter, [3]float64{0, 1, 0}, 0.24, 0.10, 6, 0)
	bs.emissiveSecond.addAnnulus(beaconCenter[0], beaconCenter[2], beaconCenter[1]-0.025, beaconCenter[1]+0.025, 0.28, 0.33, 18, 0)

	bs.sockets = []shrineSocketDef{
		{name: "socket_interact", pos: [3]float64{0, 1.0, 1.22 * wScale}},
		{name: "socket_vfx_beacon", pos: beaconCenter},
	}
}

// buildShrinePortalGate builds a carved rune stone archway with shimmering emissive
// energy portal vortex sheet, stepped threshold, and socket_portal_center.
func buildShrinePortalGate(bs *shrineBuilderSet, rng *sceneperf.RockRNG, _ uint64) {
	bs.accentName = "arch_keystone"
	span := rng.RangeFloat(1.12, 1.24)
	archCenterY := 2.08
	archInnerR := span - 0.14
	archOuterR := span + 0.34

	// Broad 3-step threshold dais (y = 0..0.42).
	bs.stone.AddBox(-span-0.90, span+0.90, 0.00, 0.14, -1.05, 1.05)
	bs.stone.AddBox(-span-0.72, span+0.72, 0.14, 0.28, -0.86, 0.86)
	bs.stone.AddBox(-span-0.56, span+0.56, 0.28, 0.42, -0.68, 0.68)
	bs.trim.AddBox(-span-0.58, span+0.58, 0.38, 0.44, -0.70, 0.70)

	// Glowing threshold rune channel across the walkway.
	bs.emissiveRune.AddBox(-archInnerR*0.92, archInnerR*0.92, 0.42, 0.45, -0.08, 0.08)

	// Left and right carved jamb pillars + flanking buttresses.
	for _, side := range []float64{-1, 1} {
		px := side * (span + 0.12)
		bs.stone.AddTaperedBox(px, 0, 0.42, archCenterY, 0.32, 0.38, 0.27, 0.33)
		bs.trim.AddBox(px-0.36, px+0.36, 0.42, 0.56, -0.42, 0.42)
		bs.trim.AddBox(px-0.33, px+0.33, archCenterY-0.12, archCenterY+0.04, -0.38, 0.38)

		// Outer stepped buttress with glowing crystal sconce.
		bx := side * (span + 0.52)
		bs.stone.AddTaperedBox(bx, 0, 0.42, 1.48, 0.24, 0.28, 0.18, 0.22)
		bs.trim.AddBox(bx-0.21, bx+0.21, 1.46, 1.56, -0.25, 0.25)
		bs.crystal.addDoubleCrystal([3]float64{bx, 1.82, 0}, [3]float64{0, 1, 0}, 0.26, 0.10, 6, 0)

		// Carved glowing rune glyphs on front (+Z) and back (-Z) of each pillar.
		bs.emissiveRune.addRuneGlyph([3]float64{px, 1.28, 0.365}, 0.28, 0.74, 0.03, 0, int(side+2))
		bs.emissiveRune.addRuneGlyph([3]float64{px, 1.28, -0.365}, 0.28, 0.74, 0.03, math.Pi, int(side+3))
	}

	// Segmented semicircular rune stone archway voussoirs (0..pi).
	voussoirs := 11
	for i := range voussoirs {
		a0 := math.Pi * float64(i) / float64(voussoirs)
		a1 := math.Pi * float64(i+1) / float64(voussoirs)
		aMid := 0.5 * (a0 + a1)
		rMid := 0.5 * (archInnerR + archOuterR)
		cx := rMid * math.Cos(aMid)
		cy := archCenterY + rMid*math.Sin(aMid)
		chord := 2.0 * rMid * math.Sin(0.5*(a1-a0))
		radialThick := (archOuterR - archInnerR) * 0.5

		// Slightly proud keystone at top center.
		depthHalf := 0.32
		if i == voussoirs/2 {
			radialThick *= 1.28
			depthHalf = 0.38
			bs.accent.AddOrientedBox([3]float64{cx, cy, 0}, radialThick, chord*0.56, depthHalf, 0, 0, aMid)
			bs.emissiveSecond.addDoubleCrystal([3]float64{cx, cy, 0.40}, [3]float64{0, 1, 0}, 0.16, 0.08, 6, 0)
			bs.emissiveSecond.addDoubleCrystal([3]float64{cx, cy, -0.40}, [3]float64{0, 1, 0}, 0.16, 0.08, 6, 0)
		} else {
			bs.stone.AddOrientedBox([3]float64{cx, cy, 0}, radialThick, chord*0.54, depthHalf, 0, 0, aMid)
			// Glowing rune bar along each arch segment.
			bs.emissiveRune.AddOrientedBox([3]float64{cx, cy, depthHalf + 0.012}, radialThick*0.42, chord*0.24, 0.015, 0, 0, aMid)
			bs.emissiveRune.AddOrientedBox([3]float64{cx, cy, -depthHalf - 0.012}, radialThick*0.42, chord*0.24, 0.015, 0, 0, aMid)
		}
	}

	// Shimmering emissive energy portal vortex sheet filling the arch opening.
	// Built as concentric rippled radial rings from center out to the archway silhouette.
	vortexCenterY := 1.88
	vortexSegs := 24
	vortexRings := 5
	ringGrid := make([][][3]float64, vortexRings)
	for ri := range vortexRings {
		frac := float64(ri+1) / float64(vortexRings)
		ringGrid[ri] = make([][3]float64, vortexSegs)
		for si := range vortexSegs {
			ang := 2.0 * math.Pi * float64(si) / float64(vortexSegs)
			// Arch-shaped perimeter: circular top, slightly taller drop to threshold bottom.
			rx := archInnerR * 0.98
			ryTop := archInnerR * 0.98
			ryBot := vortexCenterY - 0.44
			px := rx * frac * math.Cos(ang)
			var py float64
			if math.Sin(ang) >= 0 {
				py = vortexCenterY + ryTop*frac*math.Sin(ang)
			} else {
				py = vortexCenterY + ryBot*frac*math.Sin(ang)
			}
			// Subtle spiral ripple in Z so the energy sheet catches specular highlights.
			pz := 0.06 * math.Sin(3.0*ang+frac*4.2) * (1.0 - 0.35*frac)
			ringGrid[ri][si] = [3]float64{px, py, pz}
		}
	}
	vCenter := [3]float64{0, vortexCenterY, 0.04}
	for si := range vortexSegs {
		sn := (si + 1) % vortexSegs
		bs.energy.AddTri(vCenter, ringGrid[0][si], ringGrid[0][sn], [3]float64{0, 0, 1})
	}
	for ri := 0; ri < vortexRings-1; ri++ {
		for si := range vortexSegs {
			sn := (si + 1) % vortexSegs
			p0, p1 := ringGrid[ri][si], ringGrid[ri][sn]
			p2, p3 := ringGrid[ri+1][sn], ringGrid[ri+1][si]
			e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
			e2 := [3]float64{p3[0] - p0[0], p3[1] - p0[1], p3[2] - p0[2]}
			n := scenescatter.CVecNormalize(scenescatter.SVecCross(e1, e2))
			if n[2] < 0 {
				n = [3]float64{-n[0], -n[1], -n[2]}
			}
			bs.energy.AddQuad(p0, p1, p2, p3, n)
		}
	}

	bs.sockets = []shrineSocketDef{
		{name: "socket_portal_center", pos: [3]float64{0, vortexCenterY, 0}},
		{name: "socket_interact", pos: [3]float64{0, 0.95, 1.12}},
	}
}

// buildShrineCrystalPylon builds a levitating faceted mana crystal spire hovering
// over a carved hexagonal plinth with an orbiting shard ring and socket_vfx_core.
func buildShrineCrystalPylon(bs *shrineBuilderSet, rng *sceneperf.RockRNG, _ uint64) {
	bs.accentName = "pylon_collar"

	// Carved hexagonal stepped stone plinth (y = 0..1.18).
	bs.stone.AddCylinder(0, 0, 0.00, 0.22, 1.05, 0.96, 6, 0)
	bs.stone.AddCylinder(0, 0, 0.22, 0.96, 0.72, 0.56, 6, 0)
	bs.trim.AddCylinder(0, 0, 0.94, 1.12, 0.64, 0.68, 6, 0)
	bs.stone.AddCylinder(0, 0, 1.12, 1.22, 0.58, 0.44, 6, 0)

	// 6 radial buttress fins + glowing vertical rune channels around the plinth.
	for i := range 6 {
		ang := float64(i) * math.Pi / 3.0
		fx := 0.72 * math.Cos(ang)
		fz := -0.72 * math.Sin(ang)
		bs.trim.AddOrientedBox([3]float64{fx, 0.54, fz}, 0.22, 0.34, 0.07, 0, ang, 0.22)
		rx := 0.65 * math.Cos(ang+math.Pi/6.0)
		rz := -0.65 * math.Sin(ang+math.Pi/6.0)
		bs.emissiveRune.AddOrientedBox([3]float64{rx, 0.58, rz}, 0.03, 0.28, 0.025, 0, ang+math.Pi/6.0, 0)
	}
	// Glowing levitation focus ring atop the plinth.
	bs.emissiveSecond.addAnnulus(0, 0, 1.22, 1.26, 0.24, 0.36, 18, 0)

	// Levitating faceted double-terminated mana crystal spire (y = 1.62..3.98).
	coreCenter := [3]float64{0, 2.78, 0}
	bs.crystal.addDoubleCrystal(coreCenter, [3]float64{0, 1, 0}, 1.18, 0.38, 6, math.Pi/6)
	bs.emissiveRune.addDoubleCrystal(coreCenter, [3]float64{0, 1, 0}, 0.86, 0.22, 6, 0)

	// Twin metallic containment rings framing the spire.
	bs.trim.addAnnulus(0, 0, 2.34, 2.42, 0.50, 0.58, 18, 0)
	bs.trim.addAnnulus(0, 0, 3.12, 3.20, 0.46, 0.54, 18, 0)

	// Orbiting ring of 6–8 tilted faceted crystal shards.
	shardCount := 6 + shrineRandInt(rng, 3)
	for i := range shardCount {
		ang := 2.0*math.Pi*float64(i)/float64(shardCount) + rng.Signed(0.12)
		orbitR := rng.RangeFloat(0.76, 0.96)
		sy := coreCenter[1] + rng.RangeFloat(-0.42, 0.42)
		sc := [3]float64{orbitR * math.Cos(ang), sy, -orbitR * math.Sin(ang)}
		tiltDir := scenescatter.CVecNormalize([3]float64{
			0.26 * math.Cos(ang),
			1.0,
			-0.26 * math.Sin(ang),
		})
		sLen := rng.RangeFloat(0.24, 0.38)
		sRad := rng.RangeFloat(0.075, 0.115)
		bs.crystal.addDoubleCrystal(sc, tiltDir, sLen, sRad, 5, ang)
		if i%2 == 0 {
			bs.emissiveSecond.addDoubleCrystal(sc, tiltDir, sLen*0.65, sRad*0.55, 5, ang)
		}
	}

	bs.sockets = []shrineSocketDef{
		{name: "socket_vfx_core", pos: coreCenter},
		{name: "socket_interact", pos: [3]float64{0, 1.0, 1.12}},
	}
}

// buildShrineHealingFountain builds a tiered circular stone basin with a central
// sculpted pedestal, translucent glowing healing water pools, and cascading streams.
func buildShrineHealingFountain(bs *shrineBuilderSet, rng *sceneperf.RockRNG, _ uint64) {
	bs.accentName = "fountain_crest"
	segs := 20

	// Broad circular stepped base (y = 0..0.28).
	bs.stone.AddCylinder(0, 0, 0.00, 0.14, 1.62, 1.58, segs, 0)
	bs.stone.AddCylinder(0, 0, 0.14, 0.28, 1.48, 1.44, segs, 0)

	// Lower circular stone basin (hollow rim wall y = 0.28..0.88) + carved lip trim.
	bs.stone.AddCylinder(0, 0, 0.28, 0.42, 1.40, 1.40, segs, 0)
	bs.stone.addAnnulus(0, 0, 0.42, 0.84, 1.18, 1.40, segs, 0)
	bs.trim.addAnnulus(0, 0, 0.82, 0.90, 1.14, 1.46, segs, 0)

	// 8 glowing rune plaques inlaid around the outer basin wall.
	for i := range 8 {
		ang := 2.0 * math.Pi * float64(i) / 8.0
		px := 1.41 * math.Cos(ang)
		pz := -1.41 * math.Sin(ang)
		bs.emissiveRune.AddOrientedBox([3]float64{px, 0.62, pz}, 0.025, 0.14, 0.09, 0, ang, 0)
	}

	// Central sculpted fluted pedestal rising through the lower basin (y = 0.42..1.68).
	bs.stone.AddCylinder(0, 0, 0.42, 0.72, 0.48, 0.36, 12, 0)
	bs.stone.AddCylinder(0, 0, 0.72, 1.44, 0.30, 0.24, 12, 0)
	bs.trim.AddCylinder(0, 0, 1.38, 1.54, 0.34, 0.44, 12, 0)

	// Upper circular catch basin (y = 1.54..1.94).
	bs.stone.AddCylinder(0, 0, 1.54, 1.66, 0.44, 0.74, 16, 0)
	bs.stone.addAnnulus(0, 0, 1.66, 1.90, 0.58, 0.74, 16, 0)
	bs.trim.addAnnulus(0, 0, 1.88, 1.95, 0.56, 0.78, 16, 0)

	// Crowned top finial pedestal + floating healing crystal orb.
	bs.stone.AddCylinder(0, 0, 1.66, 2.26, 0.20, 0.14, 12, 0)
	bs.accent.AddCylinder(0, 0, 2.22, 2.34, 0.22, 0.16, 12, 0)
	bs.crystal.addDoubleCrystal([3]float64{0, 2.58, 0}, [3]float64{0, 1, 0}, 0.26, 0.13, 6, 0)
	bs.emissiveSecond.addDoubleCrystal([3]float64{0, 2.58, 0}, [3]float64{0, 1, 0}, 0.16, 0.08, 6, math.Pi/6)

	// Translucent glowing healing water pools (lower y=0.76, upper y=1.84).
	bs.energy.AddCylinder(0, 0, 0.72, 0.77, 1.20, 1.20, segs, 0)
	bs.energy.AddCylinder(0, 0, 1.80, 1.85, 0.60, 0.60, 16, 0)

	// 4 arching translucent glowing water streams cascading from upper basin into lower pool.
	phase := rng.RangeFloat(0, math.Pi*0.25)
	for i := range 4 {
		ang := phase + float64(i)*math.Pi*0.5
		ca, sa := math.Cos(ang), -math.Sin(ang)
		pts := [][3]float64{
			{0.68 * ca, 1.86, 0.68 * sa},
			{0.84 * ca, 1.66, 0.84 * sa},
			{0.94 * ca, 1.28, 0.94 * sa},
			{0.98 * ca, 0.75, 0.98 * sa},
		}
		for pi := 0; pi < len(pts)-1; pi++ {
			bs.energy.AddCylinderBetween(pts[pi], pts[pi+1], 0.042, 0.048, 8)
		}
	}

	bs.sockets = []shrineSocketDef{
		{name: "socket_interact", pos: [3]float64{0, 0.92, 1.56}},
		{name: "socket_vfx_water", pos: [3]float64{0, 2.26, 0}},
	}
}

// buildShrineRunestone builds a tall standing monolithic menhir with glowing carved
// rune glyphs and a mossy stone ring base.
func buildShrineRunestone(bs *shrineBuilderSet, rng *sceneperf.RockRNG, noiseSeed uint64) {
	bs.accentName = "moss_turf"
	bs.accentColorHex = "#486e3b"
	bs.accentRoughness = 0.90
	bs.accentMetallic = 0.0

	// Low earthen/mossy mound inside the stone ring (y = 0..0.28).
	bs.accent.AddCylinder(0, 0, 0.00, 0.24, 1.18, 0.94, 14, 0)
	bs.stone.AddCylinder(0, 0, 0.00, 0.14, 1.32, 1.22, 14, 0)

	// Ring of 7–9 irregular weathered standing/seated border stones.
	ringStones := 7 + shrineRandInt(rng, 3)
	for i := range ringStones {
		ang := 2.0*math.Pi*float64(i)/float64(ringStones) + rng.Signed(0.14)
		dist := rng.RangeFloat(1.02, 1.24)
		sx := dist * math.Cos(ang)
		sz := -dist * math.Sin(ang)
		rx := rng.RangeFloat(0.20, 0.34)
		ry := rng.RangeFloat(0.18, 0.38)
		rz := rng.RangeFloat(0.18, 0.30)
		bs.stone.addStoneRock(sx, 0.0, sz, rx, ry, rz, rng, noiseSeed+uint64(i*37))
		if i%2 == 0 {
			bs.accent.addStoneRock(sx, ry*0.65, sz, rx*0.72, ry*0.28, rz*0.72, rng, noiseSeed+uint64(i*71+9))
		}
	}

	// Tall standing monolithic menhir (y = 0..3.78) sculpted from organic lofted rings.
	menhirHeight := rng.RangeFloat(3.55, 3.95)
	levels := 8
	segs := 10
	rings := make([][][3]float64, levels)
	for li := range levels {
		t := float64(li) / float64(levels-1)
		y := t * menhirHeight
		// Broad base, subtle shoulder swell at mid-height, tapered chiseled crest at top.
		widthX := 0.56*(1.0-0.42*t) + 0.08*math.Sin(t*math.Pi)
		depthZ := 0.30*(1.0-0.38*t) + 0.04*math.Sin(t*math.Pi)
		if li == levels-1 {
			widthX *= 0.42
			depthZ *= 0.45
		}
		ring := make([][3]float64, segs)
		for si := range segs {
			ang := 2.0 * math.Pi * float64(si) / float64(segs)
			ca, sa := math.Cos(ang), -math.Sin(ang)
			n := sceneperf.RockFBM([3]float64{ca * 1.8, t * 3.2, sa * 1.8}, 3, noiseSeed^0x2345)
			jitter := 1.0 + 0.11*n
			// Slight chiseled flattening on front (+Z) and back (-Z) faces for crisp rune inlays.
			x := ca * widthX * jitter
			z := sa * depthZ * jitter
			if math.Abs(z) > depthZ*0.86 {
				z = math.Copysign(depthZ*0.86, z)
			}
			ring[si] = [3]float64{x, y, z}
		}
		rings[li] = ring
	}
	bs.stone.AddLoftedRings(rings, true, true)

	// Carved stone trim collar around the menhir base.
	bs.trim.AddCylinder(0, 0, 0.12, 0.34, 0.66, 0.58, 8, math.Pi/8)

	// Glowing carved rune glyphs inlaid proudly on front (+Z) and back (-Z) faces.
	runeBaseY := [3]float64{1.05, 1.92, 2.74}
	for i, ry := range runeBaseY {
		t := ry / menhirHeight
		depthZ := (0.30*(1.0-0.38*t) + 0.04*math.Sin(t*math.Pi)) * 0.86
		bs.emissiveRune.addRuneGlyph([3]float64{0, ry, depthZ + 0.025}, 0.36, 0.62, 0.04, 0, i+shrineRandInt(rng, 4))
		bs.emissiveRune.addRuneGlyph([3]float64{0, ry, -depthZ - 0.025}, 0.36, 0.62, 0.04, math.Pi, i+1+shrineRandInt(rng, 4))
	}
	// Focal secondary glowing eye crystal embedded near upper crest.
	bs.emissiveSecond.addDoubleCrystal([3]float64{0, 2.05, 0.27}, [3]float64{0, 1, 0}, 0.16, 0.075, 6, 0)

	bs.sockets = []shrineSocketDef{
		{name: "socket_interact", pos: [3]float64{0, 1.1, 1.18}},
		{name: "socket_vfx_runes", pos: [3]float64{0, 1.92, 0}},
	}
}

// buildShrineSummoningCircle builds a low concentric carved stone floor dais,
// glowing arcane ring & 5-pointed star conduits, and 5 perimeter ritual braziers/candles.
func buildShrineSummoningCircle(bs *shrineBuilderSet, rng *sceneperf.RockRNG, _ uint64) {
	bs.accentName = "candle_wax"
	bs.accentColorHex = "#e8dfc8"
	bs.accentRoughness = 0.72
	bs.accentMetallic = 0.0

	segs := 24
	// Low concentric 2-step carved stone floor dais (y = 0..0.18).
	bs.stone.AddCylinder(0, 0, 0.00, 0.10, 1.86, 1.82, segs, 0)
	bs.stone.AddCylinder(0, 0, 0.10, 0.18, 1.56, 1.52, segs, 0)
	bs.trim.addAnnulus(0, 0, 0.16, 0.20, 1.44, 1.56, segs, 0)
	bs.trim.addAnnulus(0, 0, 0.16, 0.195, 0.68, 0.76, segs, 0)

	// Glowing concentric arcane rings inlaid slightly proud of the stone dais (y = 0.18..0.205).
	bs.emissiveRune.addAnnulus(0, 0, 0.18, 0.205, 1.24, 1.34, segs, 0)
	bs.emissiveRune.addAnnulus(0, 0, 0.18, 0.205, 0.56, 0.63, segs, 0)
	bs.emissiveSecond.addAnnulus(0, 0, 0.18, 0.21, 0.16, 0.24, 16, 0)

	// 5-pointed star arcane conduits connecting the 5 perimeter vertices.
	const points = 5
	phase := -math.Pi / 2.0
	verts := make([][2]float64, points)
	for i := range points {
		ang := phase + 2.0*math.Pi*float64(i)/float64(points)
		verts[i] = [2]float64{1.28 * math.Cos(ang), -1.28 * math.Sin(ang)}
	}
	for i := range points {
		a := verts[i]
		bPt := verts[(i+2)%points]
		bs.emissiveRune.AddCylinderBetween(
			[3]float64{a[0], 0.192, a[1]},
			[3]float64{bPt[0], 0.192, bPt[1]},
			0.022, 0.022, 6,
		)
	}

	// 5 perimeter ritual braziers / candle pedestals evenly spaced around the dais.
	for i := range points {
		ang := phase + 2.0*math.Pi*float64(i)/float64(points)
		pr := 1.58
		cx := pr * math.Cos(ang)
		cz := -pr * math.Sin(ang)

		// Carved stone brazier pedestal + trim bowl.
		bs.stone.AddCylinder(cx, cz, 0.10, 0.68, 0.20, 0.15, 8, ang)
		bs.trim.AddCylinder(cx, cz, 0.66, 0.78, 0.16, 0.24, 8, ang)
		bs.trim.addAnnulus(cx, cz, 0.78, 0.84, 0.18, 0.25, 8, ang)

		// Ritual candle cluster seated inside the bowl.
		for ci := range 3 {
			cAng := ang + float64(ci)*2.0*math.Pi/3.0
			cr := 0.075
			ccx := cx + cr*math.Cos(cAng)
			ccz := cz - cr*math.Sin(cAng)
			ch := rng.RangeFloat(0.14, 0.24)
			bs.accent.AddCylinder(ccx, ccz, 0.78, 0.78+ch, 0.036, 0.032, 8, 0)
			bs.emissiveSecond.addDoubleCrystal([3]float64{ccx, 0.78 + ch + 0.055, ccz}, [3]float64{0, 1, 0}, 0.058, 0.026, 5, cAng)
		}
		// Central ember crystal flame above each brazier.
		bs.emissiveRune.addDoubleCrystal([3]float64{cx, 1.02, cz}, [3]float64{0, 1, 0}, 0.13, 0.055, 6, ang)
	}

	bs.sockets = []shrineSocketDef{
		{name: "socket_vfx_center", pos: [3]float64{0, 0.24, 0}},
		{name: "socket_interact", pos: [3]float64{0, 0.85, 1.92}},
	}
}

// buildShrineFloatingIsland builds a craggy inverted-cone floating rock island
// with a lush grassy flat top strictly at y = 0 and hanging roots & glowing crystal stalactites.
func buildShrineFloatingIsland(bs *shrineBuilderSet, rng *sceneperf.RockRNG, noiseSeed uint64) {
	bs.accentName = "grass_top"
	bs.accentColorHex = "#4c8a3d"
	bs.accentRoughness = 0.88
	bs.accentMetallic = 0.0

	segs := 18
	baseR := rng.RangeFloat(1.95, 2.20)

	// Precompute organic coastline radius per angular segment so grass lip and cliff match cleanly.
	coastR := make([]float64, segs)
	for si := range segs {
		ang := 2.0 * math.Pi * float64(si) / float64(segs)
		n := sceneperf.RockFBM([3]float64{math.Cos(ang) * 1.7, 0.5, -math.Sin(ang) * 1.7}, 3, noiseSeed^0x1357)
		coastR[si] = baseR * (1.0 + 0.14*n)
	}

	// Lush grassy flat top plateau with top surface strictly at y = 0.0, overhanging cliff lip down to y = -0.22.
	grassTopRing := make([][3]float64, segs)
	grassMidRing := make([][3]float64, segs)
	grassBotRing := make([][3]float64, segs)
	for si := range segs {
		ang := 2.0 * math.Pi * float64(si) / float64(segs)
		ca, sa := math.Cos(ang), -math.Sin(ang)
		r := coastR[si]
		grassTopRing[si] = [3]float64{ca * r * 0.96, 0.0, sa * r * 0.96}
		grassMidRing[si] = [3]float64{ca * r * 1.03, -0.10, sa * r * 1.03}
		grassBotRing[si] = [3]float64{ca * r * 0.94, -0.24, sa * r * 0.94}
	}
	bs.accent.AddLoftedRings([][][3]float64{grassBotRing, grassMidRing, grassTopRing}, true, true)

	// Craggy inverted-cone floating rock island descending from y = -0.20 down to y = -2.85.
	rockLevels := []struct {
		y       float64
		rScale  float64
		cragAmp float64
	}{
		{-0.20, 0.94, 0.06},
		{-0.65, 0.84, 0.16},
		{-1.22, 0.66, 0.22},
		{-1.84, 0.44, 0.24},
		{-2.42, 0.22, 0.22},
	}
	rockRings := make([][][3]float64, len(rockLevels))
	for li, lv := range rockLevels {
		ring := make([][3]float64, segs)
		for si := range segs {
			ang := 2.0 * math.Pi * float64(si) / float64(segs)
			ca, sa := math.Cos(ang), -math.Sin(ang)
			n := sceneperf.RockFBM([3]float64{ca * 2.2, lv.y * 1.3, sa * 2.2}, 3, noiseSeed^0x7777)
			r := coastR[si] * lv.rScale * max(0.45, 1.0+lv.cragAmp*n)
			ring[si] = [3]float64{ca * r, lv.y, sa * r}
		}
		rockRings[li] = ring
	}
	// Loft rock rings from bottom up so outward normals face away from center.
	revRockRings := make([][][3]float64, len(rockRings))
	for i := range rockRings {
		revRockRings[i] = rockRings[len(rockRings)-1-i]
	}
	bs.stone.AddLoftedRings(revRockRings, false, true)
	// Taper bottom ring to craggy tip at y = -2.88.
	bottomTip := [3]float64{rng.Signed(0.08), -2.88, rng.Signed(0.08)}
	// Reverse bottom ring so outward normals point downward.
	revBottom := make([][3]float64, segs)
	for i := range segs {
		revBottom[i] = rockRings[len(rockRings)-1][segs-1-i]
	}
	bs.stone.AddRingToTip(revBottom, bottomTip)

	// Stratified rock trim ledges & glowing mana veins embedded in the cliff side.
	for i := range 5 {
		ang := 2.0*math.Pi*float64(i)/5.0 + rng.Signed(0.25)
		ly := rng.RangeFloat(-1.65, -0.55)
		rFrac := 0.85 + 0.35*ly/2.5
		r := baseR * max(0.35, rFrac)
		px, pz := r*math.Cos(ang), -r*math.Sin(ang)
		bs.trim.AddOrientedBox([3]float64{px, ly, pz}, 0.28, 0.09, 0.22, rng.Signed(0.15), ang, rng.Signed(0.15))
		bs.emissiveRune.AddOrientedBox([3]float64{px * 0.96, ly - 0.14, pz * 0.96}, 0.08, 0.22, 0.05, 0, ang, rng.Signed(0.3))
	}

	// Hanging root tendrils dangling from the underside cliff rim.
	rootCount := 6 + shrineRandInt(rng, 3)
	for i := range rootCount {
		ang := 2.0*math.Pi*float64(i)/float64(rootCount) + rng.Signed(0.22)
		rr := baseR * rng.RangeFloat(0.55, 0.86)
		p0 := [3]float64{rr * math.Cos(ang), -0.35, -rr * math.Sin(ang)}
		p1 := [3]float64{(rr + rng.Signed(0.15)) * math.Cos(ang+0.08), rng.RangeFloat(-1.35, -0.95), -(rr + rng.Signed(0.15)) * math.Sin(ang+0.08)}
		p2 := [3]float64{(rr - 0.14) * math.Cos(ang-0.06), rng.RangeFloat(-2.35, -1.70), -(rr - 0.14) * math.Sin(ang-0.06)}
		bs.trim.AddCylinderBetween(p0, p1, 0.055, 0.036, 6)
		bs.trim.AddCylinderBetween(p1, p2, 0.036, 0.015, 6)
	}

	// Hanging glowing crystal stalactites under the island core.
	bs.crystal.addCrystalStalactite([3]float64{0, -2.42, 0}, [3]float64{0, -1, 0}, 0.92, 0.22, 6, 0)
	bs.emissiveSecond.addCrystalStalactite([3]float64{0, -2.52, 0}, [3]float64{0, -1, 0}, 0.64, 0.13, 6, math.Pi/6)
	for i := range 5 {
		ang := 2.0*math.Pi*float64(i)/5.0 + 0.3
		cr := rng.RangeFloat(0.45, 1.05)
		cy := rng.RangeFloat(-1.85, -1.05)
		dir := scenescatter.CVecNormalize([3]float64{0.18 * math.Cos(ang), -1.0, -0.18 * math.Sin(ang)})
		cLen := rng.RangeFloat(0.48, 0.86)
		cRad := rng.RangeFloat(0.09, 0.15)
		bs.crystal.addCrystalStalactite([3]float64{cr * math.Cos(ang), cy, -cr * math.Sin(ang)}, dir, cLen, cRad, 5, ang)
		if i%2 == 0 {
			bs.emissiveRune.addCrystalStalactite([3]float64{cr * math.Cos(ang), cy - 0.05, -cr * math.Sin(ang)}, dir, cLen*0.72, cRad*0.58, 5, ang)
		}
	}

	bs.sockets = []shrineSocketDef{
		{name: "socket_spawn", pos: [3]float64{0, 0, 0}},
		{name: "socket_vfx_core", pos: [3]float64{0, -2.65, 0}},
	}
}
