package scenebiome

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural fantasy crystal and arcane prop presets for BuildCrystal.
const (
	CrystalTypeCluster         = "cluster"
	CrystalTypeGeode           = "geode"
	CrystalTypeRunestone       = "runestone"
	CrystalTypeMagicPortal     = "magic-portal"
	CrystalTypeFloatingObelisk = "floating-obelisk"
	CrystalTypeManaLantern     = "mana-lantern"
	CrystalTypeLeyPylon        = "ley-pylon"
)

// Supported mineral and arcane crystal color palettes for BuildCrystal.
const (
	CrystalColorAmethyst = "amethyst"
	CrystalColorAzure    = "azure"
	CrystalColorEmerald  = "emerald"
	CrystalColorCrimson  = "crimson"
	CrystalColorAmber    = "amber"
	CrystalColorFrost    = "frost"
	CrystalColorVoid     = "void"
)

// Default parameters for procedural fantasy crystal and arcane prop generation.
const (
	DefaultCrystalType   = CrystalTypeCluster
	DefaultCrystalColor  = CrystalColorAmethyst
	DefaultCrystalGlow   = 1.2
	DefaultCrystalShards = 7
	DefaultCrystalSeed   = int64(1)
)

// CrystalTypes returns all 7 supported fantasy crystal and arcane prop presets in canonical order.
func CrystalTypes() []string {
	return []string{
		CrystalTypeCluster,
		CrystalTypeGeode,
		CrystalTypeRunestone,
		CrystalTypeMagicPortal,
		CrystalTypeFloatingObelisk,
		CrystalTypeManaLantern,
		CrystalTypeLeyPylon,
	}
}

// CrystalColors returns all 7 supported crystal color palettes in canonical order.
func CrystalColors() []string {
	return []string{
		CrystalColorAmethyst,
		CrystalColorAzure,
		CrystalColorEmerald,
		CrystalColorCrimson,
		CrystalColorAmber,
		CrystalColorFrost,
		CrystalColorVoid,
	}
}

// DefaultCrystalHeight returns the default target height (in metres) for crystalType.
func DefaultCrystalHeight(crystalType string) float64 {
	switch strings.ToLower(strings.TrimSpace(crystalType)) {
	case CrystalTypeGeode:
		return 1.1
	case CrystalTypeRunestone:
		return 2.4
	case CrystalTypeMagicPortal:
		return 3.4
	case CrystalTypeFloatingObelisk:
		return 3.2
	case CrystalTypeManaLantern:
		return 1.8
	case CrystalTypeLeyPylon:
		return 3.6
	default: // cluster
		return 1.6
	}
}

// CrystalSpec configures procedural fantasy crystal cluster, geode, runestone, and arcane prop generation.
// All assets are ground-aligned with their bottom resting flush on Y = 0 and front facing +Z.
type CrystalSpec struct {
	Type   string   `json:"type,omitempty"`
	Color  string   `json:"color,omitempty"`
	Glow   *float64 `json:"glow,omitempty"`
	Shards int      `json:"shards,omitempty"`
	Height float64  `json:"height,omitempty"`
	Seed   int64    `json:"seed,omitempty"`
}

// CrystalStats summarizes a generated procedural crystal or arcane prop asset.
type CrystalStats struct {
	Type        string         `json:"type"`
	Color       string         `json:"color"`
	Glow        float64        `json:"glow"`
	Shards      int            `json:"shards"`
	Height      float64        `json:"height"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type crystColorTheme struct {
	crystalHex string
	coreHex    string
	vortexHex  string
	lightHex   string
	roughness  float32
	metallic   float32
	basaltHex  string
	stoneHex   string
	metalHex   string
	bronzeHex  string
}

type crystMatDef struct {
	Color     math3d.Vec4 `json:"-" yaml:"-" xml:"-"`
	Roughness float32     `json:"-" yaml:"-" xml:"-"`
	Metallic  float32     `json:"-" yaml:"-" xml:"-"`
	Emissive  math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
}

type crystResolvedSpec struct {
	crystalType string
	color       string
	theme       crystColorTheme
	glow        float64
	shards      int
	height      float64
	seed        int64
}

func crystColorForTheme(name string) (crystColorTheme, bool) {
	switch name {
	case CrystalColorAmethyst:
		return crystColorTheme{
			crystalHex: "#8c44d8",
			coreHex:    "#cc6eff",
			vortexHex:  "#a048ff",
			lightHex:   "#b85cff",
			roughness:  0.14,
			metallic:   0.10,
			basaltHex:  "#2b2833",
			stoneHex:   "#595566",
			metalHex:   "#2e313b",
			bronzeHex:  "#b58a42",
		}, true
	case CrystalColorAzure:
		return crystColorTheme{
			crystalHex: "#287ee8",
			coreHex:    "#5ce0ff",
			vortexHex:  "#38b4ff",
			lightHex:   "#4cc4ff",
			roughness:  0.12,
			metallic:   0.12,
			basaltHex:  "#242b36",
			stoneHex:   "#545f6e",
			metalHex:   "#2b3440",
			bronzeHex:  "#bfa054",
		}, true
	case CrystalColorEmerald:
		return crystColorTheme{
			crystalHex: "#1ea866",
			coreHex:    "#4aff9e",
			vortexHex:  "#2be084",
			lightHex:   "#3ef296",
			roughness:  0.14,
			metallic:   0.10,
			basaltHex:  "#252e29",
			stoneHex:   "#566159",
			metalHex:   "#2b332e",
			bronzeHex:  "#b89344",
		}, true
	case CrystalColorCrimson:
		return crystColorTheme{
			crystalHex: "#c9263c",
			coreHex:    "#ff4d5e",
			vortexHex:  "#e82c42",
			lightHex:   "#ff3e52",
			roughness:  0.15,
			metallic:   0.12,
			basaltHex:  "#2e2426",
			stoneHex:   "#5c5052",
			metalHex:   "#30292b",
			bronzeHex:  "#c2883c",
		}, true
	case CrystalColorAmber:
		return crystColorTheme{
			crystalHex: "#d9881c",
			coreHex:    "#ffca42",
			vortexHex:  "#f2a024",
			lightHex:   "#ffb833",
			roughness:  0.15,
			metallic:   0.14,
			basaltHex:  "#302a23",
			stoneHex:   "#665c4e",
			metalHex:   "#332d27",
			bronzeHex:  "#cca048",
		}, true
	case CrystalColorFrost:
		return crystColorTheme{
			crystalHex: "#86d6f0",
			coreHex:    "#d4f8ff",
			vortexHex:  "#7ce4ff",
			lightHex:   "#9eeeff",
			roughness:  0.10,
			metallic:   0.08,
			basaltHex:  "#333e47",
			stoneHex:   "#7c8c99",
			metalHex:   "#445361",
			bronzeHex:  "#9fb4c4",
		}, true
	case CrystalColorVoid:
		return crystColorTheme{
			crystalHex: "#4e1f78",
			coreHex:    "#b434ff",
			vortexHex:  "#7e1aff",
			lightHex:   "#a02eff",
			roughness:  0.12,
			metallic:   0.20,
			basaltHex:  "#1d1924",
			stoneHex:   "#3a3347",
			metalHex:   "#221c2b",
			bronzeHex:  "#8a6a9c",
		}, true
	default:
		return crystColorTheme{}, false
	}
}

func crystResolveSpec(spec CrystalSpec) (crystResolvedSpec, error) {
	ct := strings.ToLower(strings.TrimSpace(spec.Type))
	if ct == "" {
		ct = DefaultCrystalType
	}
	validType := false
	for _, t := range CrystalTypes() {
		if ct == t {
			validType = true
			break
		}
	}
	if !validType {
		return crystResolvedSpec{}, fmt.Errorf("scene: unknown crystal type %q (supported: %s)", spec.Type, strings.Join(CrystalTypes(), ", "))
	}

	col := strings.ToLower(strings.TrimSpace(spec.Color))
	if col == "" {
		col = DefaultCrystalColor
	}
	theme, ok := crystColorForTheme(col)
	if !ok {
		return crystResolvedSpec{}, fmt.Errorf("scene: unknown crystal color %q (supported: %s)", spec.Color, strings.Join(CrystalColors(), ", "))
	}

	glow := DefaultCrystalGlow
	if spec.Glow != nil {
		glow = *spec.Glow
	}
	if math.IsNaN(glow) || math.IsInf(glow, 0) || glow < 0 || glow > 3 {
		return crystResolvedSpec{}, fmt.Errorf("scene: crystal glow must be between 0 and 3, got %v", glow)
	}

	shards := spec.Shards
	if shards == 0 {
		shards = DefaultCrystalShards
	}
	if shards < 1 || shards > 64 {
		return crystResolvedSpec{}, fmt.Errorf("scene: crystal shards must be between 1 and 64, got %d", shards)
	}

	height := spec.Height
	if height == 0 {
		height = DefaultCrystalHeight(ct)
	}
	if !sceneprop.IsPositiveFinite(height) {
		return crystResolvedSpec{}, fmt.Errorf("scene: crystal height must be positive, got %v", spec.Height)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultCrystalSeed
	}

	return crystResolvedSpec{
		crystalType: ct,
		color:       col,
		theme:       theme,
		glow:        glow,
		shards:      shards,
		height:      height,
		seed:        seed,
	}, nil
}

// crystRNG is a small deterministic xorshift64* PRNG for crystal generation.
type crystRNG struct {
	state uint64
}

func crystNewRNG(seed int64) *crystRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &crystRNG{state: s}
}

func (r *crystRNG) NextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *crystRNG) Float64() float64 {
	return float64(r.NextU64()>>11) / (1 << 53)
}

func (r *crystRNG) RangeF(lo, hi float64) float64 {
	return lo + r.Float64()*(hi-lo)
}

func crystHexColor(hex string) math3d.Vec4 {
	c := sceneobject.FurnColor(hex)
	return c
}

func crystEmissive(hex string, scale float64) math3d.Vec3 {
	if scale <= 0 {
		return math3d.Vec3{}
	}
	return sceneobject.FurnEmissive(hex, float32(scale))
}

func crystNorm(v [3]float64) ([3]float64, float64) {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}, 0
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}, l
}

func crystCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func crystDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func crystSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func crystAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func crystScale(v [3]float64, s float64) [3]float64 {
	return [3]float64{v[0] * s, v[1] * s, v[2] * s}
}

func crystBasis(dir [3]float64) (u, v [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u, _ = crystNorm(crystCross(ref, dir))
	v, _ = crystNorm(crystCross(dir, u))
	return u, v
}

// crystMesh accumulates flat-faceted and smooth procedural geometry for one material slot.
type crystMesh struct {
	Pos []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Nrm []math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Uv  []math3d.Vec2 `json:"-" yaml:"-" xml:"-"`
	Idx []uint32      `json:"-" yaml:"-" xml:"-"`
}

// addFlatTri appends a single triangle with its own flat geometric face normal and planar UVs.
func (m *crystMesh) addFlatTri(p0, p1, p2 [3]float64) {
	e1 := crystSub(p1, p0)
	e2 := crystSub(p2, p0)
	n, l := crystNorm(crystCross(e1, e2))
	if l <= 1e-10 {
		return
	}
	uAxis, vAxis := crystBasis(n)
	uvOf := func(p [3]float64) math3d.Vec2 {
		return math3d.Vec2{
			X: float32(crystDot(p, uAxis)),
			Y: float32(crystDot(p, vAxis)),
		}
	}
	base := uint32(len(m.Pos))
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	m.Pos = append(m.Pos,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
	)
	m.Nrm = append(m.Nrm, nv, nv, nv)
	m.Uv = append(m.Uv, uvOf(p0), uvOf(p1), uvOf(p2))
	m.Idx = append(m.Idx, base, base+1, base+2)
}

// addFlatQuad appends a crisp flat-shaded quad (p0, p1, p2, p3 in CCW order) with explicit UV bounds.
func (m *crystMesh) addFlatQuad(p0, p1, p2, p3 [3]float64) {
	e1 := crystSub(p1, p0)
	e2 := crystSub(p3, p0)
	n, l := crystNorm(crystCross(e1, e2))
	if l <= 1e-10 {
		// Fall back to second diagonal if first corner is degenerate.
		e1 = crystSub(p2, p1)
		e2 = crystSub(p3, p1)
		n, l = crystNorm(crystCross(e1, e2))
		if l <= 1e-10 {
			return
		}
	}
	uAxis, vAxis := crystBasis(n)
	uvOf := func(p [3]float64) math3d.Vec2 {
		return math3d.Vec2{
			X: float32(crystDot(p, uAxis)),
			Y: float32(crystDot(p, vAxis)),
		}
	}
	base := uint32(len(m.Pos))
	nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	m.Pos = append(m.Pos,
		math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
		math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
		math3d.Vec3{X: float32(p2[0]), Y: float32(p2[1]), Z: float32(p2[2])},
		math3d.Vec3{X: float32(p3[0]), Y: float32(p3[1]), Z: float32(p3[2])},
	)
	m.Nrm = append(m.Nrm, nv, nv, nv, nv)
	m.Uv = append(m.Uv, uvOf(p0), uvOf(p1), uvOf(p2), uvOf(p3))
	m.Idx = append(m.Idx, base, base+1, base+2, base, base+2, base+3)
}

// addBox appends an axis-aligned flat-faceted box.
func (m *crystMesh) AddBox(x0, x1, y0, y1, z0, z1 float64) {
	p000 := [3]float64{x0, y0, z0}
	p100 := [3]float64{x1, y0, z0}
	p110 := [3]float64{x1, y1, z0}
	p010 := [3]float64{x0, y1, z0}
	p001 := [3]float64{x0, y0, z1}
	p101 := [3]float64{x1, y0, z1}
	p111 := [3]float64{x1, y1, z1}
	p011 := [3]float64{x0, y1, z1}

	m.addFlatQuad(p001, p101, p111, p011) // +Z
	m.addFlatQuad(p100, p000, p010, p110) // -Z
	m.addFlatQuad(p101, p100, p110, p111) // +X
	m.addFlatQuad(p000, p001, p011, p010) // -X
	m.addFlatQuad(p011, p111, p110, p010) // +Y
	m.addFlatQuad(p000, p100, p101, p001) // -Y
}

// addPrism appends a vertical flat-faceted polygonal frustum between y0 and y1 with optional caps.
func (m *crystMesh) AddPrism(cx, cz, y0, y1, r0, r1 float64, sides int, yaw float64, capBot, capTop bool) {
	if sides < 3 {
		sides = 3
	}
	bot := make([][3]float64, sides)
	top := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := yaw + float64(i)/float64(sides)*2*math.Pi
		c, s := math.Cos(ang), math.Sin(ang)
		bot[i] = [3]float64{cx + r0*c, y0, cz + r0*s}
		top[i] = [3]float64{cx + r1*c, y1, cz + r1*s}
	}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		m.addFlatQuad(bot[i], bot[j], top[j], top[i])
	}
	if capBot && r0 > 1e-6 {
		center := [3]float64{cx, y0, cz}
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			m.addFlatTri(center, bot[j], bot[i])
		}
	}
	if capTop && r1 > 1e-6 {
		center := [3]float64{cx, y1, cz}
		for i := 0; i < sides; i++ {
			j := (i + 1) % sides
			m.addFlatTri(center, top[i], top[j])
		}
	}
}

// addCrystalSpire appends a faceted quartz-style crystal spire starting at base along dir.
// Every side and tip facet is emitted with its own crisp flat face normal so mineral facets glint cleanly.
func (m *crystMesh) addCrystalSpire(base, dir [3]float64, length, baseR, shoulderR float64, sides int, roll, tipRatio, apexJitter float64, rng *crystRNG) {
	if sides < 4 {
		sides = 5
	}
	axis, l := crystNorm(dir)
	if l <= 1e-9 || length <= 1e-6 || baseR <= 1e-6 {
		return
	}
	uAxis, vAxis := crystBasis(axis)

	shaftLen := length * (1.0 - tipRatio)
	shoulderCenter := crystAdd(base, crystScale(axis, shaftLen))

	// Slight asymmetric apex offset mimics natural quartz termination.
	axOffU := rng.RangeF(-apexJitter, apexJitter) * shoulderR
	axOffV := rng.RangeF(-apexJitter, apexJitter) * shoulderR
	apex := crystAdd(crystAdd(base, crystScale(axis, length)), crystAdd(crystScale(uAxis, axOffU), crystScale(vAxis, axOffV)))

	botRing := make([][3]float64, sides)
	topRing := make([][3]float64, sides)
	// Per-face subtle angular & radial asymmetry like real hexagonal/pentagonal mineral growth.
	for i := 0; i < sides; i++ {
		ang := roll + float64(i)/float64(sides)*2*math.Pi + rng.RangeF(-0.08, 0.08)
		rScale := rng.RangeF(0.88, 1.12)
		c, s := math.Cos(ang), math.Sin(ang)
		radial := crystAdd(crystScale(uAxis, c), crystScale(vAxis, s))
		botRing[i] = crystAdd(base, crystScale(radial, baseR*rScale))
		// Subtle shoulder height variation per vertex creates authentic mineral cleavage edges.
		hOff := rng.RangeF(-0.04, 0.04) * length
		topRing[i] = crystAdd(crystAdd(shoulderCenter, crystScale(axis, hOff)), crystScale(radial, shoulderR*rScale))
	}

	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		// Side shaft facet (outward CCW when viewed from outside).
		m.addFlatQuad(botRing[i], botRing[j], topRing[j], topRing[i])
		// Pyramidal tip facet.
		m.addFlatTri(topRing[i], topRing[j], apex)
		// Bottom base cap.
		m.addFlatTri(base, botRing[j], botRing[i])
	}
}

// addBipyramid appends a double-ended faceted crystal diamond/bipyramid centered at center along dir.
func (m *crystMesh) addBipyramid(center, dir [3]float64, halfLen, radius float64, sides int, roll float64) {
	if sides < 4 {
		sides = 6
	}
	axis, l := crystNorm(dir)
	if l <= 1e-9 || halfLen <= 1e-6 || radius <= 1e-6 {
		return
	}
	uAxis, vAxis := crystBasis(axis)
	topApex := crystAdd(center, crystScale(axis, halfLen))
	botApex := crystAdd(center, crystScale(axis, -halfLen))
	ring := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := roll + float64(i)/float64(sides)*2*math.Pi
		c, s := math.Cos(ang), math.Sin(ang)
		ring[i] = crystAdd(center, crystAdd(crystScale(uAxis, radius*c), crystScale(vAxis, radius*s)))
	}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		m.addFlatTri(ring[i], ring[j], topApex)
		m.addFlatTri(ring[j], ring[i], botApex)
	}
}

// addFacetedRock appends a craggy displaced faceted boulder flattened on its bottom at y = baseY.
func (m *crystMesh) addFacetedRock(cx, baseY, cz, rx, ry, rz float64, rings, segs int, rough float64, rng *crystRNG) {
	if rings < 3 {
		rings = 4
	}
	if segs < 5 {
		segs = 8
	}
	cy := baseY + ry*0.65
	grid := make([][][3]float64, rings+1)
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sinP := math.Sin(phi)
		cosP := math.Cos(phi)
		grid[r] = make([][3]float64, segs)
		for s := 0; s < segs; s++ {
			theta := float64(s) / float64(segs) * 2 * math.Pi
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			// Deterministic angular hash for craggy faceted rock displacement.
			disp := 1.0 + rough*(math.Sin(theta*3.0+phi*2.0+float64(rng.state&0xff)*0.03)*0.5+
				math.Cos(theta*5.0-phi*3.0)*0.3+rng.RangeF(-0.25, 0.25))
			px := cx + nx*rx*disp
			py := cy + ny*ry*disp
			pz := cz + nz*rz*disp
			if py < baseY {
				py = baseY
			}
			grid[r][s] = [3]float64{px, py, pz}
		}
	}
	// Ensure poles are single shared points so rock stays watertight.
	topPole := [3]float64{cx, max(baseY+0.02, cy+ry*(1.0+rng.RangeF(-rough*0.4, rough*0.4))), cz}
	botPole := [3]float64{cx, baseY, cz}
	for s := 0; s < segs; s++ {
		grid[0][s] = topPole
		grid[rings][s] = botPole
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			p00 := grid[r][s]
			p01 := grid[r][sn]
			p10 := grid[r+1][s]
			p11 := grid[r+1][sn]
			if r == 0 {
				m.addFlatTri(p00, p11, p10)
			} else if r == rings-1 {
				m.addFlatTri(p00, p01, p10)
			} else {
				m.addFlatQuad(p00, p01, p11, p10)
			}
		}
	}
}

// addRing appends a faceted torus/focusing ring centered at center with normal axis.
func (m *crystMesh) AddRing(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	ax, l := crystNorm(axis)
	if l <= 1e-9 || majorR <= 1e-6 || minorR <= 1e-6 {
		return
	}
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	uAxis, vAxis := crystBasis(ax)
	rings := make([][][3]float64, majorSegs)
	for i := 0; i < majorSegs; i++ {
		theta := float64(i) / float64(majorSegs) * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := crystAdd(crystScale(uAxis, ct), crystScale(vAxis, st))
		ringCenter := crystAdd(center, crystScale(radDir, majorR))
		rings[i] = make([][3]float64, minorSegs)
		for j := 0; j < minorSegs; j++ {
			phi := float64(j)/float64(minorSegs)*2*math.Pi + math.Pi/float64(minorSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			off := crystAdd(crystScale(radDir, minorR*cp), crystScale(ax, minorR*sp))
			rings[i][j] = crystAdd(ringCenter, off)
		}
	}
	for i := 0; i < majorSegs; i++ {
		in := (i + 1) % majorSegs
		for j := 0; j < minorSegs; j++ {
			jn := (j + 1) % minorSegs
			m.addFlatQuad(rings[i][j], rings[in][j], rings[in][jn], rings[i][jn])
		}
	}
}

// addBeam appends a flat-faceted 4-sided or N-sided strut between p0 and p1.
func (m *crystMesh) AddBeam(p0, p1 [3]float64, r0, r1 float64, sides int) {
	if sides < 3 {
		sides = 4
	}
	axis, l := crystNorm(crystSub(p1, p0))
	if l <= 1e-9 {
		return
	}
	uAxis, vAxis := crystBasis(axis)
	ring0 := make([][3]float64, sides)
	ring1 := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i)/float64(sides)*2*math.Pi + math.Pi/float64(sides)
		c, s := math.Cos(ang), math.Sin(ang)
		rad := crystAdd(crystScale(uAxis, c), crystScale(vAxis, s))
		ring0[i] = crystAdd(p0, crystScale(rad, r0))
		ring1[i] = crystAdd(p1, crystScale(rad, r1))
	}
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		m.addFlatQuad(ring0[i], ring0[j], ring1[j], ring1[i])
		m.addFlatTri(p0, ring0[j], ring0[i])
		m.addFlatTri(p1, ring1[i], ring1[j])
	}
}

type crystBuilders struct {
	crystal crystMesh
	core    crystMesh
	vortex  crystMesh
	basalt  crystMesh
	stone   crystMesh
	metal   crystMesh
	bronze  crystMesh
}

func (cb *crystBuilders) AllMeshes() []*crystMesh {
	return []*crystMesh{
		&cb.crystal,
		&cb.core,
		&cb.vortex,
		&cb.basalt,
		&cb.stone,
		&cb.metal,
		&cb.bronze,
	}
}

// BuildCrystal generates a procedural fantasy crystal cluster, geode, runestone, or arcane prop.
func BuildCrystal(spec CrystalSpec) (*sceneclothedit1.Scene, CrystalStats, error) {
	norm, err := crystResolveSpec(spec)
	if err != nil {
		return nil, CrystalStats{}, err
	}

	rng := crystNewRNG(norm.seed)
	var cb crystBuilders

	switch norm.crystalType {
	case CrystalTypeCluster:
		crystBuildCluster(&cb, norm.height, norm.shards, rng)
	case CrystalTypeGeode:
		crystBuildGeode(&cb, norm.height, norm.shards, rng)
	case CrystalTypeRunestone:
		crystBuildRunestone(&cb, norm.height, norm.shards, rng)
	case CrystalTypeMagicPortal:
		crystBuildMagicPortal(&cb, norm.height, norm.shards, rng)
	case CrystalTypeFloatingObelisk:
		crystBuildFloatingObelisk(&cb, norm.height, norm.shards, rng)
	case CrystalTypeManaLantern:
		crystBuildManaLantern(&cb, norm.height, norm.shards, rng)
	case CrystalTypeLeyPylon:
		crystBuildLeyPylon(&cb, norm.height, norm.shards, rng)
	}

	// Ground-align lowest vertex to Y = 0 and normalize overall height to norm.height.
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, cm := range cb.AllMeshes() {
		for _, p := range cm.Pos {
			minY = min(minY, float64(p.Y))
			maxY = max(maxY, float64(p.Y))
		}
	}
	if !math.IsInf(minY, 1) && !math.IsInf(maxY, -1) {
		rawH := maxY - minY
		scale := 1.0
		if rawH > 1e-6 && spec.Height > 0 {
			scale = norm.height / rawH
		}
		for _, cm := range cb.AllMeshes() {
			for i := range cm.Pos {
				cm.Pos[i].X = float32(float64(cm.Pos[i].X) * scale)
				cm.Pos[i].Y = float32((float64(cm.Pos[i].Y) - minY) * scale)
				cm.Pos[i].Z = float32(float64(cm.Pos[i].Z) * scale)
			}
		}
	}

	t := norm.theme
	type crystSlot struct {
		name string
		mesh *crystMesh
		mat  crystMatDef
	}
	slots := []crystSlot{
		{
			name: "crystal_faceted",
			mesh: &cb.crystal,
			mat: crystMatDef{
				Color:     crystHexColor(t.crystalHex),
				Roughness: t.roughness,
				Metallic:  t.metallic,
				Emissive:  crystEmissive(t.coreHex, norm.glow*0.32),
			},
		},
		{
			name: "crystal_core",
			mesh: &cb.core,
			mat: crystMatDef{
				Color:     crystHexColor(t.coreHex),
				Roughness: max(0.08, t.roughness-0.04),
				Metallic:  0.05,
				Emissive:  crystEmissive(t.coreHex, norm.glow*2.2),
			},
		},
		{
			name: "portal_vortex",
			mesh: &cb.vortex,
			mat: crystMatDef{
				Color:     crystHexColor(t.vortexHex),
				Roughness: 0.16,
				Metallic:  0.10,
				Emissive:  crystEmissive(t.vortexHex, norm.glow*2.6),
			},
		},
		{
			name: "basalt_rock",
			mesh: &cb.basalt,
			mat: crystMatDef{
				Color:     crystHexColor(t.basaltHex),
				Roughness: 0.88,
				Metallic:  0.04,
			},
		},
		{
			name: "carved_stone",
			mesh: &cb.stone,
			mat: crystMatDef{
				Color:     crystHexColor(t.stoneHex),
				Roughness: 0.78,
				Metallic:  0.05,
			},
		},
		{
			name: "arcane_metal",
			mesh: &cb.metal,
			mat: crystMatDef{
				Color:     crystHexColor(t.metalHex),
				Roughness: 0.36,
				Metallic:  0.86,
			},
		},
		{
			name: "bronze_trim",
			mesh: &cb.bronze,
			mat: crystMatDef{
				Color:     crystHexColor(t.bronzeHex),
				Roughness: 0.28,
				Metallic:  0.88,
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
		if len(sl.mesh.Pos) == 0 || len(sl.mesh.Idx) == 0 {
			continue
		}
		mesh := sceneuvupright.Mesh(render3d.Mesh{
			Positions: sl.mesh.Pos,
			Normals:   sl.mesh.Nrm,
			UVs:       sl.mesh.Uv,
			Indices:   authorwinding.FaceOutward(sl.mesh.Pos, sl.mesh.Nrm, sl.mesh.Idx),
		})
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if err := sceneuvpack.RegeneratePartTangents(&mesh); err != nil {
			return nil, CrystalStats{}, fmt.Errorf("scene: crystal %s %s tangents: %w", norm.crystalType, sl.name, err)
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
			BaseColor: sl.mat.Color,
			Roughness: sl.mat.Roughness,
			Metallic:  sl.mat.Metallic,
			Emissive:  sl.mat.Emissive,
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
		return nil, CrystalStats{}, fmt.Errorf("scene: crystal %q (%s) produced no geometry", norm.crystalType, norm.color)
	}

	nodeName := "crystal_" + norm.crystalType + "_" + norm.color
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, CrystalStats{}, err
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

	actualHeight := bounds.Max[1] - bounds.Min[1]
	sc := &sceneclothedit1.Scene{
		Path:          nodeName + ".glb",
		Built:         built,
		MaterialNames: matNames,
	}
	stats := CrystalStats{
		Type:        norm.crystalType,
		Color:       norm.color,
		Glow:        norm.glow,
		Shards:      norm.shards,
		Height:      actualHeight,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasTangents: hasTangents,
	}
	return sc, stats, nil
}

// ---------------------------------------------------------------------------
// Preset 1: cluster — radiating bouquet of faceted quartz spires on basalt matrix
// ---------------------------------------------------------------------------

func crystBuildCluster(cb *crystBuilders, h float64, shards int, rng *crystRNG) {
	baseR := h * 0.44
	rockH := h * 0.24

	// Rough dark basalt stone matrix base.
	cb.basalt.addFacetedRock(0, 0, 0, baseR, rockH, baseR*0.92, 4, 9, 0.22, rng)
	for i := 0; i < 3; i++ {
		ang := float64(i)/3.0*2*math.Pi + rng.RangeF(-0.3, 0.3)
		dist := baseR * rng.RangeF(0.45, 0.72)
		cb.basalt.addFacetedRock(
			math.Cos(ang)*dist, 0, math.Sin(ang)*dist,
			baseR*rng.RangeF(0.32, 0.48), rockH*rng.RangeF(0.55, 0.85), baseR*rng.RangeF(0.30, 0.46),
			3, 7, 0.24, rng,
		)
	}

	// Central hero crystal spire + inner glowing core crystal.
	heroTilt := rng.RangeF(0.03, 0.11)
	heroAz := rng.RangeF(0, 2*math.Pi)
	heroDir := [3]float64{math.Sin(heroTilt) * math.Cos(heroAz), math.Cos(heroTilt), math.Sin(heroTilt) * math.Sin(heroAz)}
	heroLen := h * 0.90
	heroBase := [3]float64{0, rockH * 0.45, 0}
	heroR := h * 0.135
	cb.crystal.addCrystalSpire(heroBase, heroDir, heroLen, heroR, heroR*0.86, 6, rng.RangeF(0, math.Pi), 0.22, 0.16, rng)

	// Glowing core energy shard rising from the heart of the cluster.
	coreDir := [3]float64{-heroDir[0] * 0.8, 0.99, -heroDir[2] * 0.8}
	cb.core.addCrystalSpire([3]float64{0, rockH * 0.55, 0}, coreDir, heroLen*0.72, heroR*0.62, heroR*0.48, 5, rng.RangeF(0, math.Pi), 0.26, 0.10, rng)

	// Radiating secondary & tertiary spires.
	secCount := max(1, shards-1)
	for i := 0; i < secCount; i++ {
		frac := float64(i) / float64(secCount)
		az := frac*2*math.Pi + rng.RangeF(-0.22, 0.22)
		polar := rng.RangeF(0.24, 0.86)
		dir := [3]float64{
			math.Sin(polar) * math.Cos(az),
			math.Cos(polar),
			math.Sin(polar) * math.Sin(az),
		}
		offsetR := baseR * rng.RangeF(0.14, 0.54)
		origin := [3]float64{
			math.Cos(az) * offsetR,
			rockH * rng.RangeF(0.32, 0.62),
			math.Sin(az) * offsetR,
		}
		spireLen := h * rng.RangeF(0.36, 0.74)
		rBase := h * rng.RangeF(0.055, 0.105)
		sides := 6
		if i%3 == 1 {
			sides = 5
		}
		target := &cb.crystal
		if i%4 == 0 {
			target = &cb.core
			spireLen *= 0.82
		}
		target.addCrystalSpire(origin, dir, spireLen, rBase, rBase*rng.RangeF(0.76, 0.94), sides, rng.RangeF(0, math.Pi), rng.RangeF(0.18, 0.28), 0.18, rng)
	}

	// Small mineral splinters tucked around the basalt rim.
	splinters := max(4, shards)
	for i := 0; i < splinters; i++ {
		az := float64(i)/float64(splinters)*2*math.Pi + rng.RangeF(-0.25, 0.25)
		polar := rng.RangeF(0.55, 1.15)
		dir := [3]float64{math.Sin(polar) * math.Cos(az), math.Cos(polar), math.Sin(polar) * math.Sin(az)}
		dist := baseR * rng.RangeF(0.45, 0.78)
		origin := [3]float64{math.Cos(az) * dist, rockH * rng.RangeF(0.20, 0.48), math.Sin(az) * dist}
		cb.crystal.addCrystalSpire(origin, dir, h*rng.RangeF(0.14, 0.28), h*0.032, h*0.026, 5, rng.RangeF(0, math.Pi), 0.28, 0.12, rng)
	}
}

// ---------------------------------------------------------------------------
// Preset 2: geode — split-open hollowed basalt rock shell lined with mini crystal teeth
// ---------------------------------------------------------------------------

func crystBuildGeode(cb *crystBuilders, h float64, shards int, rng *crystRNG) {
	rx := h * 0.52
	ry := h * 0.50
	rz := h * 0.46
	cy := ry * 0.94

	rings := 8
	segs := 14
	thickness := h * 0.12

	// Build a thick open-front ovoid rock shell (front +Z hemisphere sliced open).
	// Parameterize cavity opening around -Z back hemisphere: u in [0, 1] from back pole to cut rim.
	outer := make([][][3]float64, rings+1)
	inner := make([][][3]float64, rings+1)
	for r := 0; r <= rings; r++ {
		// phi goes from 0 (back pole -Z) to ~0.62*Pi (open rim facing +Z)
		t := float64(r) / float64(rings)
		phi := t * 0.62 * math.Pi
		sinP := math.Sin(phi)
		cosP := math.Cos(phi)
		outer[r] = make([][3]float64, segs)
		inner[r] = make([][3]float64, segs)
		for s := 0; s < segs; s++ {
			theta := float64(s) / float64(segs) * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			rough := 1.0 + 0.08*math.Sin(theta*3.0+phi*4.0) + 0.05*math.Cos(theta*5.0-phi*2.0)
			if r == 0 {
				rough = 1.0
			}
			// Outer surface point (centered around back -Z)
			ox := rx * sinP * ct * rough
			oy := cy + ry*sinP*st*rough
			oz := -rz * cosP * rough
			if oy < 0 {
				oy = 0
			}
			outer[r][s] = [3]float64{ox, oy, oz}

			// Inner cavity surface point (shrunk radially inward)
			irx := max(0.05, rx-thickness)
			iry := max(0.05, ry-thickness)
			irz := max(0.05, rz-thickness)
			ix := irx * sinP * ct
			iy := cy + iry*sinP*st
			iz := -irz * cosP
			if iy < thickness*0.4 {
				iy = thickness * 0.4
			}
			inner[r][s] = [3]float64{ix, iy, iz}
		}
	}

	// Emit outer basalt shell, inner carved-stone lining, and jagged rim connecting them.
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			// Outer shell faces outward.
			if r == 0 {
				cb.basalt.addFlatTri(outer[0][0], outer[1][sn], outer[1][s])
				cb.stone.addFlatTri(inner[0][0], inner[1][s], inner[1][sn])
			} else {
				cb.basalt.addFlatQuad(outer[r][s], outer[r][sn], outer[r+1][sn], outer[r+1][s])
				// Inner cavity faces inward.
				cb.stone.addFlatQuad(inner[r][s], inner[r+1][s], inner[r+1][sn], inner[r][sn])
			}
		}
	}
	// Exposed mineral crust rim connecting outer[rings] and inner[rings].
	for s := 0; s < segs; s++ {
		sn := (s + 1) % segs
		cb.stone.addFlatQuad(outer[rings][s], outer[rings][sn], inner[rings][sn], inner[rings][s])
	}

	// Populate dense mini crystal teeth pointing radially inward toward the cavity center.
	teethCount := max(18, shards*3)
	center := [3]float64{0, cy, rz * 0.12}
	for i := 0; i < teethCount; i++ {
		// Fibonacci-like distribution over the inner shell.
		u := (float64(i) + 0.5) / float64(teethCount)
		phi := math.Sqrt(u) * 0.54 * math.Pi
		theta := float64(i)*2.399963229728653 + rng.RangeF(-0.18, 0.18)
		irx := max(0.05, rx-thickness*0.95)
		iry := max(0.05, ry-thickness*0.95)
		irz := max(0.05, rz-thickness*0.95)
		origin := [3]float64{
			irx * math.Sin(phi) * math.Cos(theta),
			max(thickness*0.45, cy+iry*math.Sin(phi)*math.Sin(theta)),
			-irz * math.Cos(phi),
		}
		inDir, _ := crystNorm(crystSub(center, origin))
		// Add slight organic angular jitter.
		inDir, _ = crystNorm([3]float64{
			inDir[0] + rng.RangeF(-0.22, 0.22),
			inDir[1] + rng.RangeF(-0.22, 0.22),
			inDir[2] + rng.RangeF(-0.22, 0.22),
		})
		toothLen := h * rng.RangeF(0.11, 0.24)
		toothR := h * rng.RangeF(0.032, 0.062)
		target := &cb.crystal
		if i%3 == 0 {
			target = &cb.core
		}
		target.addCrystalSpire(origin, inDir, toothLen, toothR, toothR*0.82, 5+i%2, rng.RangeF(0, math.Pi), 0.30, 0.12, rng)
	}

	// Small cracked-off companion rock chunk resting beside the geode on y = 0.
	cb.basalt.addFacetedRock(rx*1.05, 0, rz*0.35, h*0.18, h*0.13, h*0.16, 3, 7, 0.22, rng)
	cb.crystal.addCrystalSpire([3]float64{rx * 1.02, h * 0.08, rz * 0.36}, [3]float64{-0.25, 0.92, 0.28}, h*0.16, h*0.035, h*0.028, 5, 0.4, 0.28, 0.1, rng)
}

// ---------------------------------------------------------------------------
// Preset 3: runestone — tall carved standing monolith slab with glowing rune bands
// ---------------------------------------------------------------------------

func crystBuildRunestone(cb *crystBuilders, h float64, shards int, rng *crystRNG) {
	plinthH := h * 0.12
	slabW := h * 0.34
	slabD := h * 0.16
	slabH := h - plinthH

	// Two-tiered rough-carved stone plinth resting on y = 0.
	cb.basalt.AddPrism(0, 0, 0, plinthH*0.55, slabW*0.95, slabW*0.86, 6, math.Pi/6, true, true)
	cb.stone.AddPrism(0, 0, plinthH*0.55, plinthH, slabW*0.78, slabW*0.72, 6, math.Pi/6, true, true)

	// Carved standing monolith slab with beveled chamfered corners and peaked crown.
	levels := []struct {
		y  float64
		w  float64
		d  float64
		ch float64
	}{
		{plinthH, slabW * 0.50, slabD * 0.50, slabD * 0.14},
		{plinthH + slabH*0.45, slabW * 0.46, slabD * 0.46, slabD * 0.14},
		{plinthH + slabH*0.84, slabW * 0.38, slabD * 0.40, slabD * 0.12},
		{plinthH + slabH*0.96, slabW * 0.16, slabD * 0.22, slabD * 0.06},
		{h, slabW * 0.04, slabD * 0.08, slabD * 0.02},
	}

	octRing := func(y, hw, hd, ch float64) [][3]float64 {
		return [][3]float64{
			{-hw + ch, y, hd},
			{hw - ch, y, hd},
			{hw, y, hd - ch},
			{hw, y, -hd + ch},
			{hw - ch, y, -hd},
			{-hw + ch, y, -hd},
			{-hw, y, -hd + ch},
			{-hw, y, hd - ch},
		}
	}

	rings := make([][][3]float64, len(levels))
	for i, lv := range levels {
		rings[i] = octRing(lv.y, lv.w, lv.d, lv.ch)
	}
	for i := 0; i < len(rings)-1; i++ {
		for s := 0; s < 8; s++ {
			sn := (s + 1) % 8
			cb.stone.addFlatQuad(rings[i][s], rings[i][sn], rings[i+1][sn], rings[i+1][s])
		}
	}
	// Cap top peak.
	topC := [3]float64{0, h, 0}
	last := rings[len(rings)-1]
	for s := 0; s < 8; s++ {
		sn := (s + 1) % 8
		cb.stone.addFlatTri(topC, last[s], last[sn])
	}

	// Bronze waist binding collar around the lower monolith.
	bandY := plinthH + slabH*0.18
	cb.bronze.AddBox(-slabW*0.51, slabW*0.51, bandY, bandY+h*0.03, -slabD*0.52, slabD*0.52)

	// Recessed/inlaid glowing arcane rune bands & geometric glyphs on front (+Z) and back (-Z).
	runeThick := h * 0.014
	for _, zSign := range []float64{1, -1} {
		// Central vertical rune channel.
		zBase := zSign * (slabD*0.48 + runeThick*0.4)
		zTop := zSign * (slabD*0.40 + runeThick*0.4)
		pBot := [3]float64{0, plinthH + slabH*0.24, zBase}
		pTop := [3]float64{0, plinthH + slabH*0.78, zTop}
		cb.core.AddBeam(pBot, pTop, runeThick, runeThick*0.85, 4)

		// Three geometric rune chevrons / glyphs along the vertical spine.
		for g := 0; g < 3; g++ {
			frac := 0.34 + float64(g)*0.17
			gy := plinthH + slabH*frac
			gz := zSign * (slabD*(0.48-0.08*frac) + runeThick*0.45)
			span := slabW * (0.24 - 0.03*float64(g))
			dy := slabH * 0.055
			cb.core.AddBeam([3]float64{0, gy + dy, gz}, [3]float64{-span, gy, gz}, runeThick*0.85, runeThick*0.75, 4)
			cb.core.AddBeam([3]float64{0, gy + dy, gz}, [3]float64{span, gy, gz}, runeThick*0.85, runeThick*0.75, 4)
			if g == 1 {
				// Central diamond glyph.
				cb.core.AddBeam([3]float64{-span, gy, gz}, [3]float64{0, gy - dy, gz}, runeThick*0.8, runeThick*0.8, 4)
				cb.core.AddBeam([3]float64{span, gy, gz}, [3]float64{0, gy - dy, gz}, runeThick*0.8, runeThick*0.8, 4)
			}
		}
	}

	// Flanking crystal growths wedged into the stone plinth corners.
	flankCount := max(2, min(shards, 8))
	for i := 0; i < flankCount; i++ {
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		az := rng.RangeF(-0.6, 0.6)
		if side < 0 {
			az += math.Pi
		}
		dist := slabW * rng.RangeF(0.55, 0.80)
		origin := [3]float64{math.Cos(az) * dist, plinthH * 0.5, math.Sin(az) * dist * 0.65}
		dir := [3]float64{math.Cos(az) * 0.35, 0.92, math.Sin(az) * 0.25}
		cb.crystal.addCrystalSpire(origin, dir, h*rng.RangeF(0.16, 0.30), h*0.038, h*0.030, 6, rng.RangeF(0, math.Pi), 0.25, 0.14, rng)
	}
}

// ---------------------------------------------------------------------------
// Preset 4: magic-portal — carved stone archway, inlaid runes, braziers & vortex
// ---------------------------------------------------------------------------

func crystBuildMagicPortal(cb *crystBuilders, h float64, shards int, rng *crystRNG) {
	daisH := h * 0.08
	archR := h * 0.36
	archThick := h * 0.12
	archDepth := h * 0.14
	archCenterY := daisH + h*0.44

	// Stepped stone threshold dais resting on y = 0.
	cb.basalt.AddBox(-archR*1.65, archR*1.65, 0, daisH*0.5, -archDepth*2.2, archDepth*2.2)
	cb.stone.AddBox(-archR*1.45, archR*1.45, daisH*0.5, daisH, -archDepth*1.75, archDepth*1.75)

	// Segmented carved stone archway (voussoir blocks around the portal ring).
	segs := 16
	inR := archR - archThick*0.5
	outR := archR + archThick*0.5
	for i := 0; i < segs; i++ {
		// Sweep from -0.18*Pi (right base) over the top to 1.18*Pi (left base).
		a0 := -0.18*math.Pi + float64(i)/float64(segs)*1.36*math.Pi
		a1 := -0.18*math.Pi + float64(i+1)/float64(segs)*1.36*math.Pi
		// Slight pointed Gothic peak boost at the top (a ~ Pi/2).
		peakBoost := func(a float64) float64 {
			s := math.Max(0, math.Sin(a))
			return math.Pow(s, 3.0) * h * 0.09
		}
		pIn0 := [3]float64{math.Cos(a0) * inR, max(daisH, archCenterY+math.Sin(a0)*inR+peakBoost(a0)), 0}
		pIn1 := [3]float64{math.Cos(a1) * inR, max(daisH, archCenterY+math.Sin(a1)*inR+peakBoost(a1)), 0}
		pOut0 := [3]float64{math.Cos(a0) * outR, max(daisH, archCenterY+math.Sin(a0)*outR+peakBoost(a0)), 0}
		pOut1 := [3]float64{math.Cos(a1) * outR, max(daisH, archCenterY+math.Sin(a1)*outR+peakBoost(a1)), 0}

		hd := archDepth * 0.5
		if i == segs/2-1 || i == segs/2 {
			// Prominent keystone depth.
			hd *= 1.22
		}
		fIn0, fIn1 := [3]float64{pIn0[0], pIn0[1], hd}, [3]float64{pIn1[0], pIn1[1], hd}
		fOut0, fOut1 := [3]float64{pOut0[0], pOut0[1], hd}, [3]float64{pOut1[0], pOut1[1], hd}
		bIn0, bIn1 := [3]float64{pIn0[0], pIn0[1], -hd}, [3]float64{pIn1[0], pIn1[1], -hd}
		bOut0, bOut1 := [3]float64{pOut0[0], pOut0[1], -hd}, [3]float64{pOut1[0], pOut1[1], -hd}

		cb.stone.addFlatQuad(fIn0, fOut0, fOut1, fIn1)   // Front
		cb.stone.addFlatQuad(bOut0, bIn0, bIn1, bOut1)   // Back
		cb.stone.addFlatQuad(fOut0, bOut0, bOut1, fOut1) // Outer rim
		cb.stone.addFlatQuad(bIn0, fIn0, fIn1, bIn1)     // Inner intrados

		// Inlaid glowing rune stone on alternating voussoirs (front & back).
		if i%2 == 1 {
			am := 0.5 * (a0 + a1)
			rm := archR
			rx := math.Cos(am) * rm
			ry := max(daisH+0.1, archCenterY+math.Sin(am)*rm+peakBoost(am))
			for _, zs := range []float64{1, -1} {
				cb.core.addBipyramid([3]float64{rx, ry, zs * (hd + h*0.008)}, [3]float64{-math.Sin(am), math.Cos(am), 0}, h*0.036, h*0.018, 4, 0)
			}
		}
	}

	// Shimmering emissive vortex plane inside the arch (double-sided radial energy fan).
	vortexCenter := [3]float64{0, archCenterY + h*0.02, 0}
	vortexSegs := 18
	vortexRings := 3
	for r := 0; r < vortexRings; r++ {
		r0 := float64(r) / float64(vortexRings) * (inR * 0.98)
		r1 := float64(r+1) / float64(vortexRings) * (inR * 0.98)
		for s := 0; s < vortexSegs; s++ {
			a0 := float64(s) / float64(vortexSegs) * 2 * math.Pi
			a1 := float64(s+1) / float64(vortexSegs) * 2 * math.Pi
			pt := func(rad, a float64) [3]float64 {
				boost := math.Pow(math.Max(0, math.Sin(a)), 3.0) * h * 0.08 * (rad / inR)
				y := max(daisH+0.02, vortexCenter[1]+math.Sin(a)*rad+boost)
				// Subtle swirling depth ripple in Z.
				zRip := math.Sin(a*3.0+rad*6.0) * h * 0.012
				return [3]float64{math.Cos(a) * rad, y, zRip}
			}
			p00, p01 := pt(r0, a0), pt(r0, a1)
			p10, p11 := pt(r1, a0), pt(r1, a1)
			if r == 0 {
				cb.vortex.addFlatTri(vortexCenter, p10, p11)
				cb.vortex.addFlatTri(vortexCenter, p11, p10)
			} else {
				cb.vortex.addFlatQuad(p00, p10, p11, p01)
				cb.vortex.addFlatQuad(p01, p11, p10, p00)
			}
		}
	}

	// Flanking crystal braziers on both sides of the dais.
	brazierPerSide := max(2, min(shards/2, 5))
	for _, side := range []float64{-1, 1} {
		bx := side * (outR + h*0.14)
		bz := archDepth * 0.75
		pedH := h * 0.24
		cb.stone.AddPrism(bx, bz, daisH, daisH+pedH, h*0.10, h*0.075, 6, 0, true, true)
		cb.bronze.AddPrism(bx, bz, daisH+pedH, daisH+pedH+h*0.06, h*0.075, h*0.115, 6, 0, true, true)
		// Mini crystal bouquet inside each brazier.
		for k := 0; k < brazierPerSide; k++ {
			az := float64(k)/float64(brazierPerSide)*2*math.Pi + rng.RangeF(-0.2, 0.2)
			tilt := rng.RangeF(0.08, 0.42)
			dir := [3]float64{math.Sin(tilt) * math.Cos(az), math.Cos(tilt), math.Sin(tilt) * math.Sin(az)}
			target := &cb.crystal
			if k == 0 {
				target = &cb.core
			}
			target.addCrystalSpire([3]float64{bx, daisH + pedH + h*0.03, bz}, dir, h*rng.RangeF(0.14, 0.24), h*0.030, h*0.024, 5, rng.RangeF(0, math.Pi), 0.26, 0.12, rng)
		}
	}
}

// ---------------------------------------------------------------------------
// Preset 5: floating-obelisk — fractured levitating dark-stone obelisk & orbiting shards
// ---------------------------------------------------------------------------

func crystBuildFloatingObelisk(cb *crystBuilders, h float64, shards int, rng *crystRNG) {
	pedH := h * 0.18
	pedR := h * 0.24

	// Grounded stepped octagonal stone pedestal base with glowing energy well.
	cb.basalt.AddPrism(0, 0, 0, pedH*0.55, pedR, pedR*0.86, 8, math.Pi/8, true, true)
	cb.stone.AddPrism(0, 0, pedH*0.55, pedH, pedR*0.80, pedR*0.66, 8, math.Pi/8, true, true)
	cb.core.AddPrism(0, 0, pedH, pedH+h*0.015, pedR*0.42, pedR*0.36, 8, math.Pi/8, true, true)
	// Bronze corner brackets around pedestal.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bx, bz := math.Cos(ang)*pedR*0.72, math.Sin(ang)*pedR*0.72
		cb.bronze.AddBeam([3]float64{bx * 1.15, pedH * 0.45, bz * 1.15}, [3]float64{bx, pedH + h*0.04, bz}, h*0.022, h*0.016, 4)
	}

	// Glowing core energy ring & metallic gimbal hovering in the levitation gap.
	ringY := pedH + h*0.14
	cb.core.AddRing([3]float64{0, ringY, 0}, [3]float64{0, 1, 0}, pedR*0.78, h*0.016, 16, 6)
	cb.metal.AddRing([3]float64{0, ringY, 0}, [3]float64{0.18, 0.98, 0.08}, pedR*0.95, h*0.018, 16, 6)

	// Hovering fractured dark-stone obelisk: lower tail, main shaft, and floating pyramidion capstone.
	obBaseY := pedH + h*0.16
	obMidY := pedH + h*0.28
	obTopY := h * 0.84
	obRBot := h * 0.125
	obRTop := h * 0.082

	// Lower inverted pyramid tail pointing toward the pedestal well.
	cb.basalt.AddPrism(0, 0, obBaseY, obMidY, h*0.018, obRBot, 4, math.Pi/4, true, true)
	// Main dark-stone obelisk body.
	cb.basalt.AddPrism(0, 0, obMidY, obTopY, obRBot, obRTop, 4, math.Pi/4, true, true)

	// Glowing energy core crystal inside the fracture gap between shaft and capstone.
	gapY := obTopY + h*0.045
	cb.core.addBipyramid([3]float64{0, gapY, 0}, [3]float64{0, 1, 0}, h*0.055, obRTop*0.58, 6, 0)

	// Floating pyramidion capstone hovering above the fracture gap.
	capBotY := obTopY + h*0.075
	cb.basalt.AddPrism(0, 0, capBotY, h, obRTop*0.92, 0.004, 4, math.Pi/4, true, true)

	// Glowing vertical rune channels inlaid on all 4 obelisk faces.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		nx, nz := math.Cos(ang), math.Sin(ang)
		distBot := obRBot*0.72 + h*0.008
		distTop := obRTop*0.72 + h*0.008
		cb.core.AddBeam(
			[3]float64{nx * distBot, obMidY + h*0.06, nz * distBot},
			[3]float64{nx * distTop, obTopY - h*0.04, nz * distTop},
			h*0.012, h*0.010, 4,
		)
	}

	// Orbiting faceted crystal shards suspended in a tilted spiral halo around the obelisk.
	for i := 0; i < shards; i++ {
		frac := float64(i) / float64(shards)
		ang := frac*2*math.Pi + rng.RangeF(-0.18, 0.18)
		orbitR := pedR * rng.RangeF(1.05, 1.55)
		sy := pedH + h*0.26 + frac*h*0.46 + rng.RangeF(-0.04, 0.04)*h
		pos := [3]float64{math.Cos(ang) * orbitR, sy, math.Sin(ang) * orbitR}
		dir := [3]float64{
			-math.Sin(ang)*0.25 + rng.RangeF(-0.15, 0.15),
			0.92,
			math.Cos(ang)*0.25 + rng.RangeF(-0.15, 0.15),
		}
		target := &cb.crystal
		if i%3 == 0 {
			target = &cb.core
		}
		target.addBipyramid(pos, dir, h*rng.RangeF(0.065, 0.125), h*rng.RangeF(0.024, 0.044), 5+i%2, rng.RangeF(0, math.Pi))
	}
}

// ---------------------------------------------------------------------------
// Preset 6: mana-lantern — wrought-iron & bronze lantern housing a glowing mana crystal
// ---------------------------------------------------------------------------

func crystBuildManaLantern(cb *crystBuilders, h float64, shards int, rng *crystRNG) {
	baseH := h * 0.16
	postH := h * 0.34
	cageBotY := baseH + postH
	cageTopY := h * 0.84
	cageR := h * 0.16

	// Heavy octagonal stone & iron pedestal base resting on y = 0.
	cb.stone.AddPrism(0, 0, 0, baseH*0.55, h*0.22, h*0.18, 8, math.Pi/8, true, true)
	cb.metal.AddPrism(0, 0, baseH*0.55, baseH, h*0.17, h*0.11, 8, math.Pi/8, true, true)

	// Fluted wrought-iron pedestal column with bronze collar rings.
	cb.metal.AddPrism(0, 0, baseH, cageBotY-h*0.04, h*0.065, h*0.052, 8, 0, true, true)
	cb.bronze.AddRing([3]float64{0, baseH + postH*0.35, 0}, [3]float64{0, 1, 0}, h*0.068, h*0.016, 12, 6)
	cb.bronze.AddRing([3]float64{0, cageBotY - h*0.04, 0}, [3]float64{0, 1, 0}, h*0.088, h*0.018, 12, 6)

	// Flared bronze & iron brazier dish under the crystal chamber.
	cb.bronze.AddPrism(0, 0, cageBotY-h*0.04, cageBotY+h*0.02, h*0.08, cageR*1.05, 6, 0, true, true)

	// Wrought-iron lantern cage ribs (6 angled structural bars) + upper collar ring.
	cageSegs := 6
	midY := 0.5 * (cageBotY + cageTopY)
	for i := 0; i < cageSegs; i++ {
		ang := float64(i) / float64(cageSegs) * 2 * math.Pi
		c, s := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{c * cageR * 0.96, cageBotY + h*0.01, s * cageR * 0.96}
		pMid := [3]float64{c * cageR * 1.12, midY, s * cageR * 1.12}
		p1 := [3]float64{c * cageR * 0.90, cageTopY, s * cageR * 0.90}
		cb.metal.AddBeam(p0, pMid, h*0.016, h*0.014, 4)
		cb.metal.AddBeam(pMid, p1, h*0.014, h*0.016, 4)
	}
	cb.bronze.AddRing([3]float64{0, cageTopY, 0}, [3]float64{0, 1, 0}, cageR*0.92, h*0.018, 12, 6)

	// Peaked wrought-iron lantern hood and bronze finial spire.
	cb.metal.AddPrism(0, 0, cageTopY, h*0.93, cageR*1.08, h*0.045, 6, 0, true, true)
	cb.bronze.AddPrism(0, 0, h*0.93, h, h*0.042, 0.004, 6, 0, true, true)

	// Faceted glowing mana crystal core suspended inside the cage.
	coreLen := (cageTopY - cageBotY) * 0.42
	cb.core.addBipyramid([3]float64{0, midY, 0}, [3]float64{0, 1, 0}, coreLen, cageR*0.48, 6, 0)
	// Outer translucent-look faceted crystal shards cradling the glowing core.
	studs := max(3, min(shards, 6))
	for i := 0; i < studs; i++ {
		ang := float64(i)/float64(studs)*2*math.Pi + math.Pi/6
		origin := [3]float64{math.Cos(ang) * cageR * 0.36, cageBotY + h*0.02, math.Sin(ang) * cageR * 0.36}
		dir := [3]float64{math.Cos(ang) * 0.22, 0.96, math.Sin(ang) * 0.22}
		cb.crystal.addCrystalSpire(origin, dir, coreLen*1.15, h*0.032, h*0.022, 5, rng.RangeF(0, math.Pi), 0.30, 0.08, rng)
	}
}

// ---------------------------------------------------------------------------
// Preset 7: ley-pylon — tall crystalline waypoint beacon with focusing rings & apex crystal
// ---------------------------------------------------------------------------

func crystBuildLeyPylon(cb *crystBuilders, h float64, shards int, rng *crystRNG) {
	daisH := h * 0.10
	daisR := h * 0.30
	spireBotY := daisH
	spireTopY := h * 0.80

	// Stepped hexagonal stone dais resting on y = 0.
	cb.basalt.AddPrism(0, 0, 0, daisH*0.5, daisR, daisR*0.90, 6, 0, true, true)
	cb.stone.AddPrism(0, 0, daisH*0.5, daisH, daisR*0.84, daisR*0.74, 6, 0, true, true)

	// Radial glowing ley-line rune channels across the dais.
	for i := 0; i < 6; i++ {
		ang := float64(i) / 6.0 * 2 * math.Pi
		c, s := math.Cos(ang), math.Sin(ang)
		cb.core.AddBeam(
			[3]float64{c * daisR * 0.22, daisH + h*0.006, s * daisR * 0.22},
			[3]float64{c * daisR * 0.72, daisH + h*0.006, s * daisR * 0.72},
			h*0.010, h*0.008, 4,
		)
	}

	// Central towering faceted crystal spire & glowing inner conduit.
	cb.crystal.addCrystalSpire([3]float64{0, spireBotY, 0}, [3]float64{0, 1, 0}, spireTopY-spireBotY, h*0.10, h*0.055, 6, 0, 0.18, 0.04, rng)
	cb.core.AddPrism(0, 0, spireBotY, spireTopY-h*0.08, h*0.048, h*0.026, 6, math.Pi/6, true, true)

	// Three carved stone buttress fins bracing the lower pylon.
	for i := 0; i < 3; i++ {
		ang := float64(i)/3.0*2*math.Pi + math.Pi/6
		c, s := math.Cos(ang), math.Sin(ang)
		pFoot := [3]float64{c * daisR * 0.62, daisH, s * daisR * 0.62}
		pMid := [3]float64{c * h * 0.10, h * 0.42, s * h * 0.10}
		cb.stone.AddBeam(pFoot, pMid, h*0.044, h*0.024, 4)
		// Small satellite crystal growing from each buttress foot.
		cb.crystal.addCrystalSpire(pFoot, [3]float64{c * 0.35, 0.92, s * 0.35}, h*0.18, h*0.030, h*0.022, 5, rng.RangeF(0, math.Pi), 0.26, 0.10, rng)
	}

	// Three ascending metallic focusing rings with bronze emitter prongs.
	ringHeights := []float64{h * 0.34, h * 0.54, h * 0.72}
	ringRadii := []float64{h * 0.19, h * 0.16, h * 0.13}
	ringTilts := [][3]float64{
		{0.08, 0.99, 0.04},
		{-0.10, 0.99, 0.06},
		{0.04, 0.99, -0.09},
	}
	for i := 0; i < 3; i++ {
		center := [3]float64{0, ringHeights[i], 0}
		cb.metal.AddRing(center, ringTilts[i], ringRadii[i], h*0.015, 14, 6)
		// Bronze emitter nodes around each ring.
		for k := 0; k < 4; k++ {
			ang := float64(k)*math.Pi*0.5 + float64(i)*0.4
			nx, nz := math.Cos(ang)*ringRadii[i], math.Sin(ang)*ringRadii[i]
			cb.bronze.addBipyramid([3]float64{nx, ringHeights[i], nz}, [3]float64{0, 1, 0}, h*0.026, h*0.014, 4, 0)
		}
	}

	// Glowing apex beacon crystal hovering/mounted above the spire crown.
	apexCenterY := h * 0.895
	apexHalf := h * 0.105
	cb.core.addBipyramid([3]float64{0, apexCenterY, 0}, [3]float64{0, 1, 0}, apexHalf, h*0.068, 6, 0)
	// Metallic crown prongs cradling the apex crystal.
	prongCount := max(3, min(shards, 6))
	for i := 0; i < prongCount; i++ {
		ang := float64(i) / float64(prongCount) * 2 * math.Pi
		c, s := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{c * h * 0.075, spireTopY - h*0.04, s * h * 0.075}
		p1 := [3]float64{c * h * 0.105, apexCenterY + h*0.02, s * h * 0.105}
		cb.bronze.AddBeam(p0, p1, h*0.012, h*0.008, 4)
	}
}

// BuildCrystalSceneYAML constructs and validates a ready-to-render NSGo Game version-4
// SceneDoc referencing glbRef, framed with moody arcane cavern lighting and a color-matched point light.
func BuildCrystalSceneYAML(glbRef string, stats CrystalStats) ([]byte, error) {
	theme, ok := crystColorForTheme(stats.Color)
	if !ok {
		theme, _ = crystColorForTheme(DefaultCrystalColor)
	}

	w := stats.Bounds.Max[0] - stats.Bounds.Min[0]
	d := stats.Bounds.Max[2] - stats.Bounds.Min[2]
	h := stats.Bounds.Max[1] - stats.Bounds.Min[1]
	cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
	cy := max(0.35, stats.Bounds.Min[1]+h*0.48)
	cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])
	radius := max(1.0, 0.5*math.Sqrt(w*w+d*d+h*h))

	// Moody 3/4 arcane hero camera.
	camX := cx + radius*1.40
	camY := max(0.8, cy+radius*0.55)
	camZ := cz + radius*1.85
	pitch, yaw := LookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(42)
	near := float32(0.05)
	far := float32(math.Max(120, radius*25))

	// Arcane point light matching -color, scaled by glow intensity.
	ptIntensity := float32(math.Max(0.4, stats.Glow*2.4))
	ptRange := float32(math.Max(4.0, radius*6.0))

	title := "Crystal " + stats.Type
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Layers: []sceneformat.LayerDoc{
			{
				Name: "main",
				Objects: []sceneformat.ObjectDoc{
					{
						ID:   "crystal_cam",
						Name: "Crystal Hero Camera",
						X:    RoundF32Signed(camX),
						Y:    RoundF32Signed(camY),
						PosZ: RoundF32Signed(camZ),
						RotX: RoundF32Signed(pitch),
						RotY: RoundF32Signed(yaw),
						Camera: &sceneformat.Camera3DDoc{
							FOV:     &fov,
							Near:    &near,
							Far:     &far,
							Current: true,
						},
					},
					{
						ID:   "crystal_glow_light",
						Name: "Arcane Crystal Point Light",
						X:    RoundF32Signed(cx + radius*0.25),
						Y:    RoundF32Signed(cy + h*0.18),
						PosZ: RoundF32Signed(cz + radius*0.55),
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightPoint,
							Color:     theme.lightHex,
							Intensity: &ptIntensity,
							Range:     ptRange,
						},
					},
					{
						ID:     "crystal_asset",
						Name:   title,
						Groups: []string{"crystal", stats.Type, stats.Color},
						Model:  glbRef,
					},
				},
			},
		},
	}

	if _, err := scenelighting.ApplyMood(doc, "dungeon", scenelighting.MoodOptions{Intensity: 0.90, Fog: 0.30}); err != nil {
		return nil, fmt.Errorf("scene: apply crystal mood: %w", err)
	}
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate crystal scene: %w", err)
	}
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode crystal scene: %w", err)
	}
	return encoded, nil
}
