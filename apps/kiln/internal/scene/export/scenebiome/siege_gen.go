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

// Supported procedural medieval/fantasy siege engine presets for BuildSiege.
const (
	SiegeTypeCatapult      = "catapult"
	SiegeTypeTrebuchet     = "trebuchet"
	SiegeTypeBatteringRam  = "battering-ram"
	SiegeTypeSiegeTower    = "siege-tower"
	SiegeTypeBallista      = "ballista"
	SiegeTypeMantletShield = "mantlet-shield"
	SiegeTypeCannonBattery = "cannon-battery"
)

// Supported combat/mechanical states for procedural siege engines.
const (
	SiegeStateArmed   = "armed"
	SiegeStateFired   = "fired"
	SiegeStateResting = "resting"
)

// Supported material palettes for procedural siege engines.
const (
	SiegePaletteOak      = "oak"
	SiegePaletteIronclad = "ironclad"
	SiegePaletteRoyal    = "royal"
	SiegePaletteBurnt    = "burnt"
)

// Default parameters for procedural siege engine generation.
const (
	DefaultSiegeType    = SiegeTypeCatapult
	DefaultSiegeState   = SiegeStateArmed
	DefaultSiegePalette = SiegePaletteOak
	DefaultSiegeScale   = 1.0
	DefaultSiegeSeed    = int64(1)
)

// SiegeTypes returns all 7 supported siege engine presets in canonical order.
func SiegeTypes() []string {
	return []string{
		SiegeTypeCatapult,
		SiegeTypeTrebuchet,
		SiegeTypeBatteringRam,
		SiegeTypeSiegeTower,
		SiegeTypeBallista,
		SiegeTypeMantletShield,
		SiegeTypeCannonBattery,
	}
}

// SiegeStates returns all 3 supported siege engine mechanical states in canonical order.
func SiegeStates() []string {
	return []string{
		SiegeStateArmed,
		SiegeStateFired,
		SiegeStateResting,
	}
}

// SiegePalettes returns all 4 supported siege engine palettes in canonical order.
func SiegePalettes() []string {
	return []string{
		SiegePaletteOak,
		SiegePaletteIronclad,
		SiegePaletteRoyal,
		SiegePaletteBurnt,
	}
}

// SiegeSpec configures procedural medieval/fantasy siege engine generation.
// Generated engines face +Z, are centered around X = 0, Z = 0, and rest flush on Y = 0.
type SiegeSpec struct {
	Type    string  `json:"type,omitempty"`
	State   string  `json:"state,omitempty"`
	Scale   float64 `json:"scale,omitempty"`
	Palette string  `json:"palette,omitempty"`
	Seed    int64   `json:"seed,omitempty"`
}

// SiegeStats summarizes a generated procedural siege engine asset.
type SiegeStats struct {
	Type        string         `json:"type"`
	State       string         `json:"state"`
	Scale       float64        `json:"scale"`
	Palette     string         `json:"palette"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

type siegePaletteDefs struct {
	timberOak  sceneobject.FurnitureMatDef
	timberDark sceneobject.FurnitureMatDef
	iron       sceneobject.FurnitureMatDef
	bronze     sceneobject.FurnitureMatDef
	rope       sceneobject.FurnitureMatDef
	stone      sceneobject.FurnitureMatDef
	banner     sceneobject.FurnitureMatDef
}

type siegeResolvedSpec struct {
	siegeType string
	state     string
	scale     float64
	palette   string
	seed      int64
	mats      siegePaletteDefs
}

func siegeResolvePalette(palette string) (siegePaletteDefs, bool) {
	switch palette {
	case SiegePaletteOak:
		return siegePaletteDefs{
			timberOak:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#7a512d"), Roughness: 0.82, Metallic: 0.0},
			timberDark: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#4a2f19"), Roughness: 0.86, Metallic: 0.0},
			iron:       sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#34383e"), Roughness: 0.44, Metallic: 0.86},
			bronze:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#9c7840"), Roughness: 0.34, Metallic: 0.88},
			rope:       sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#b89b6a"), Roughness: 0.92, Metallic: 0.0},
			stone:      sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#78756e"), Roughness: 0.90, Metallic: 0.0},
			banner:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#9b2420"), Roughness: 0.86, Metallic: 0.0},
		}, true
	case SiegePaletteIronclad:
		return siegePaletteDefs{
			timberOak:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#4d4842"), Roughness: 0.84, Metallic: 0.04},
			timberDark: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#2c2a28"), Roughness: 0.88, Metallic: 0.08},
			iron:       sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#2b3038"), Roughness: 0.36, Metallic: 0.92},
			bronze:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#464e58"), Roughness: 0.32, Metallic: 0.90},
			rope:       sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#8b7b60"), Roughness: 0.90, Metallic: 0.0},
			stone:      sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#56585c"), Roughness: 0.88, Metallic: 0.0},
			banner:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#2d4158"), Roughness: 0.84, Metallic: 0.0},
		}, true
	case SiegePaletteRoyal:
		return siegePaletteDefs{
			timberOak:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#623c22"), Roughness: 0.78, Metallic: 0.0},
			timberDark: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#3a2314"), Roughness: 0.82, Metallic: 0.0},
			iron:       sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#4a525e"), Roughness: 0.32, Metallic: 0.90},
			bronze:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#c69a3b"), Roughness: 0.28, Metallic: 0.90},
			rope:       sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#c4af82"), Roughness: 0.90, Metallic: 0.0},
			stone:      sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#8d877a"), Roughness: 0.88, Metallic: 0.0},
			banner:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#233c7c"), Roughness: 0.84, Metallic: 0.0},
		}, true
	case SiegePaletteBurnt:
		return siegePaletteDefs{
			timberOak:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#3a2920"), Roughness: 0.90, Metallic: 0.0},
			timberDark: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#1d1714"), Roughness: 0.94, Metallic: 0.0},
			iron:       sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#252325"), Roughness: 0.56, Metallic: 0.80},
			bronze:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#6e4d32"), Roughness: 0.48, Metallic: 0.82},
			rope:       sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#766149"), Roughness: 0.94, Metallic: 0.0},
			stone:      sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#544f4b"), Roughness: 0.92, Metallic: 0.0},
			banner:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#782418"), Roughness: 0.90, Metallic: 0.0},
		}, true
	default:
		return siegePaletteDefs{}, false
	}
}

func siegeResolveSpec(spec SiegeSpec) (siegeResolvedSpec, error) {
	sType := strings.ToLower(strings.TrimSpace(spec.Type))
	if sType == "" {
		sType = DefaultSiegeType
	}
	validType := false
	for _, t := range SiegeTypes() {
		if sType == t {
			validType = true
			break
		}
	}
	if !validType {
		return siegeResolvedSpec{}, fmt.Errorf("scene: unsupported siege type %q (want one of: %s)", spec.Type, strings.Join(SiegeTypes(), ", "))
	}

	state := strings.ToLower(strings.TrimSpace(spec.State))
	if state == "" {
		state = DefaultSiegeState
	}
	validState := false
	for _, s := range SiegeStates() {
		if state == s {
			validState = true
			break
		}
	}
	if !validState {
		return siegeResolvedSpec{}, fmt.Errorf("scene: unsupported siege state %q (want one of: %s)", spec.State, strings.Join(SiegeStates(), ", "))
	}

	palette := strings.ToLower(strings.TrimSpace(spec.Palette))
	if palette == "" {
		palette = DefaultSiegePalette
	}
	mats, ok := siegeResolvePalette(palette)
	if !ok {
		return siegeResolvedSpec{}, fmt.Errorf("scene: unsupported siege palette %q (want one of: %s)", spec.Palette, strings.Join(SiegePalettes(), ", "))
	}

	scale := spec.Scale
	if scale == 0 {
		scale = DefaultSiegeScale
	}
	if !sceneprop.IsPositiveFinite(scale) {
		return siegeResolvedSpec{}, fmt.Errorf("scene: siege scale must be positive, got %v", spec.Scale)
	}

	return siegeResolvedSpec{
		siegeType: sType,
		state:     state,
		scale:     scale,
		palette:   palette,
		seed:      spec.Seed,
		mats:      mats,
	}, nil
}

// siegeMeshBuilder extends furnitureMeshBuilder with oriented beams, tapered tubes,
// ellipsoids, and irregular stone boulders for medieval siege machinery.
type siegeMeshBuilder struct {
	sceneobject.FurnitureMeshBuilder
}

func siegeNorm(v [3]float64) ([3]float64, float64) {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-12 {
		return [3]float64{0, 1, 0}, 0
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}, l
}

func siegeCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func siegeBasis(dir [3]float64) (u, v [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u, _ = siegeNorm(siegeCross(ref, dir))
	v, _ = siegeNorm(siegeCross(dir, u))
	return u, v
}

func siegeVecAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func siegeVecScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func siegeVecLerp(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func siegeRotX(p, pivot [3]float64, rad float64) [3]float64 {
	dy := p[1] - pivot[1]
	dz := p[2] - pivot[2]
	c, s := math.Cos(rad), math.Sin(rad)
	return [3]float64{
		p[0],
		pivot[1] + dy*c - dz*s,
		pivot[2] + dy*s + dz*c,
	}
}

func (b *siegeMeshBuilder) siegeAddTube(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis, length := siegeNorm([3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]})
	if length <= 1e-9 || (r0 <= 1e-9 && r1 <= 1e-9) {
		return
	}
	uAxis, vAxis := siegeBasis(axis)
	avgR := 0.5 * (r0 + r1)
	slope := (r0 - r1) / length

	ringPos := func(origin [3]float64, r, ang float64) [3]float64 {
		c, s := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			origin[0] + r*(c*uAxis[0]+s*vAxis[0]),
			origin[1] + r*(c*uAxis[1]+s*vAxis[1]),
			origin[2] + r*(c*uAxis[2]+s*vAxis[2]),
		}
	}
	ringNrm := func(ang float64) [3]float64 {
		c, s := math.Cos(ang), math.Sin(ang)
		rn := [3]float64{
			c*uAxis[0] + s*vAxis[0] + slope*axis[0],
			c*uAxis[1] + s*vAxis[1] + slope*axis[1],
			c*uAxis[2] + s*vAxis[2] + slope*axis[2],
		}
		n, _ := siegeNorm(rn)
		return n
	}

	base := uint32(len(b.Pos))
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		q0 := ringPos(p0, r0, ang)
		q1 := ringPos(p1, r1, ang)
		n := ringNrm(ang)
		uCoord := float32(t * 2 * math.Pi * max(avgR, 0.04))
		b.Pos = append(b.Pos,
			math3d.Vec3{X: float32(q0[0]), Y: float32(q0[1]), Z: float32(q0[2])},
			math3d.Vec3{X: float32(q1[0]), Y: float32(q1[1]), Z: float32(q1[2])},
		)
		nv := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
		b.Nrm = append(b.Nrm, nv, nv)
		b.Uv = append(b.Uv,
			math3d.Vec2{X: uCoord, Y: 0},
			math3d.Vec2{X: uCoord, Y: float32(length)},
		)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(2*i)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		b.Idx = append(b.Idx, i0, i2, i3, i0, i3, i1)
	}
	if cap0 && r0 > 1e-9 {
		n0 := [3]float64{-axis[0], -axis[1], -axis[2]}
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			b.AddTri(p0, ringPos(p0, r0, a1), ringPos(p0, r0, a0), n0)
		}
	}
	if cap1 && r1 > 1e-9 {
		for i := 0; i < segs; i++ {
			a0 := float64(i) / float64(segs) * 2 * math.Pi
			a1 := float64(i+1) / float64(segs) * 2 * math.Pi
			b.AddTri(p1, ringPos(p1, r1, a0), ringPos(p1, r1, a1), axis)
		}
	}
}

// siegeAddBeam emits an oriented rectangular beam from p0 to p1 with cross-section w x h.
func (b *siegeMeshBuilder) siegeAddBeam(p0, p1 [3]float64, w, h float64) {
	axis, length := siegeNorm([3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]})
	if length <= 1e-9 || w <= 1e-9 || h <= 1e-9 {
		return
	}
	uAxis, vAxis := siegeBasis(axis)
	hw, hh := w*0.5, h*0.5

	corner := func(origin [3]float64, su, sv float64) [3]float64 {
		return [3]float64{
			origin[0] + su*hw*uAxis[0] + sv*hh*vAxis[0],
			origin[1] + su*hw*uAxis[1] + sv*hh*vAxis[1],
			origin[2] + su*hw*uAxis[2] + sv*hh*vAxis[2],
		}
	}

	a0 := corner(p0, -1, -1)
	a1 := corner(p0, 1, -1)
	a2 := corner(p0, 1, 1)
	a3 := corner(p0, -1, 1)

	b0 := corner(p1, -1, -1)
	b1 := corner(p1, 1, -1)
	b2 := corner(p1, 1, 1)
	b3 := corner(p1, -1, 1)

	negU := [3]float64{-uAxis[0], -uAxis[1], -uAxis[2]}
	negV := [3]float64{-vAxis[0], -vAxis[1], -vAxis[2]}
	negA := [3]float64{-axis[0], -axis[1], -axis[2]}

	// 4 side faces (outward CCW).
	b.AddQuad(a0, a1, b1, b0, negV)
	b.AddQuad(a1, a2, b2, b1, uAxis)
	b.AddQuad(a2, a3, b3, b2, vAxis)
	b.AddQuad(a3, a0, b0, b3, negU)
	// End caps.
	b.AddQuad(a0, a3, a2, a1, negA)
	b.AddQuad(b0, b1, b2, b3, axis)
}

func (b *siegeMeshBuilder) siegeAddEllipsoid(cx, cy, cz, rx, ry, rz float64, segsU, segsV int) {
	if segsU < 6 {
		segsU = 6
	}
	if segsV < 4 {
		segsV = 4
	}
	if rx <= 1e-9 || ry <= 1e-9 || rz <= 1e-9 {
		return
	}
	base := uint32(len(b.Pos))
	for j := 0; j <= segsV; j++ {
		v := float64(j) / float64(segsV)
		phi := (v - 0.5) * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		for i := 0; i <= segsU; i++ {
			u := float64(i) / float64(segsU)
			theta := u * 2 * math.Pi
			ct, st := math.Cos(theta), math.Sin(theta)
			px := cx + rx*cp*ct
			py := cy + ry*sp
			pz := cz + rz*cp*st
			nx, ny, nz := (cp*ct)/rx, sp/ry, (cp*st)/rz
			n, _ := siegeNorm([3]float64{nx, ny, nz})
			b.Pos = append(b.Pos, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
			b.Nrm = append(b.Nrm, math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])})
			b.Uv = append(b.Uv, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := uint32(segsU + 1)
	for j := 0; j < segsV; j++ {
		for i := 0; i < segsU; i++ {
			i0 := base + uint32(j)*stride + uint32(i)
			i1 := i0 + 1
			i2 := i0 + stride
			i3 := i2 + 1
			b.Idx = append(b.Idx, i0, i2, i1, i1, i2, i3)
		}
	}
}

// siegeAddBoulder emits a faceted rough stone boulder with deterministic displacement
// and exact outward triangle normals.
func (b *siegeMeshBuilder) siegeAddBoulder(cx, cy, cz, r float64, rng *sceneprop.PropRNG) {
	const segsU, segsV = 10, 6
	if r <= 1e-9 {
		return
	}
	// Deterministic harmonic displacement amplitudes.
	p1 := rng.Float64() * 2 * math.Pi
	p2 := rng.Float64() * 2 * math.Pi
	p3 := rng.Float64() * 2 * math.Pi
	sx := 0.92 + rng.Float64()*0.18
	sy := 0.86 + rng.Float64()*0.20
	sz := 0.92 + rng.Float64()*0.18

	sample := func(i, j int) [3]float64 {
		u := float64(i%segsU) / float64(segsU)
		v := float64(j) / float64(segsV)
		phi := (v - 0.5) * math.Pi
		theta := u * 2 * math.Pi
		cp, sp := math.Cos(phi), math.Sin(phi)
		ct, st := math.Cos(theta), math.Sin(theta)
		jitter := 1.0 +
			0.11*math.Sin(3*theta+p1)*cp +
			0.09*math.Cos(2*phi+p2) +
			0.07*math.Sin(5*theta-3*phi+p3)*cp
		rr := r * jitter
		return [3]float64{
			cx + rr*sx*cp*ct,
			cy + rr*sy*sp,
			cz + rr*sz*cp*st,
		}
	}

	grid := make([][][3]float64, segsV+1)
	for j := 0; j <= segsV; j++ {
		grid[j] = make([][3]float64, segsU+1)
		for i := 0; i <= segsU; i++ {
			grid[j][i] = sample(i, j)
		}
	}

	emitTri := func(a, c, d [3]float64) {
		e1 := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
		e2 := [3]float64{d[0] - a[0], d[1] - a[1], d[2] - a[2]}
		n, l := siegeNorm(siegeCross(e1, e2))
		if l <= 1e-9 {
			return
		}
		// Ensure outward normal relative to boulder center.
		mid := [3]float64{(a[0]+c[0]+d[0])/3 - cx, (a[1]+c[1]+d[1])/3 - cy, (a[2]+c[2]+d[2])/3 - cz}
		if n[0]*mid[0]+n[1]*mid[1]+n[2]*mid[2] < 0 {
			c, d = d, c
			n = [3]float64{-n[0], -n[1], -n[2]}
		}
		b.AddTri(a, c, d, n)
	}

	for j := 0; j < segsV; j++ {
		for i := 0; i < segsU; i++ {
			p00 := grid[j][i]
			p10 := grid[j][i+1]
			p01 := grid[j+1][i]
			p11 := grid[j+1][i+1]
			if j > 0 {
				emitTri(p00, p01, p10)
			}
			if j < segsV-1 {
				emitTri(p10, p01, p11)
			}
		}
	}
}

type siegeBuilders struct {
	timberOak  siegeMeshBuilder
	timberDark siegeMeshBuilder
	iron       siegeMeshBuilder
	bronze     siegeMeshBuilder
	rope       siegeMeshBuilder
	stone      siegeMeshBuilder
	banner     siegeMeshBuilder
}

func (sb *siegeBuilders) siegeAllBuilders() []*siegeMeshBuilder {
	return []*siegeMeshBuilder{
		&sb.timberOak,
		&sb.timberDark,
		&sb.iron,
		&sb.bronze,
		&sb.rope,
		&sb.stone,
		&sb.banner,
	}
}

// BuildSiege generates a procedural medieval/fantasy siege engine asset and returns
// a renderable Scene together with geometry statistics.
func BuildSiege(spec SiegeSpec) (*sceneclothedit1.Scene, SiegeStats, error) {
	norm, err := siegeResolveSpec(spec)
	if err != nil {
		return nil, SiegeStats{}, err
	}

	rng := sceneprop.NewPropRNG(norm.seed)
	var sb siegeBuilders

	switch norm.siegeType {
	case SiegeTypeCatapult:
		siegeBuildCatapult(&sb, norm.state, rng)
	case SiegeTypeTrebuchet:
		siegeBuildTrebuchet(&sb, norm.state, rng)
	case SiegeTypeBatteringRam:
		siegeBuildBatteringRam(&sb, norm.state, rng)
	case SiegeTypeSiegeTower:
		siegeBuildSiegeTower(&sb, norm.state, rng)
	case SiegeTypeBallista:
		siegeBuildBallista(&sb, norm.state, rng)
	case SiegeTypeMantletShield:
		siegeBuildMantletShield(&sb, norm.state, rng)
	case SiegeTypeCannonBattery:
		siegeBuildCannonBattery(&sb, norm.state, rng)
	}

	type siegeMatSlot struct {
		name    string
		mat     sceneobject.FurnitureMatDef
		builder *siegeMeshBuilder
	}
	slots := []siegeMatSlot{
		{"timber_oak", norm.mats.timberOak, &sb.timberOak},
		{"timber_dark", norm.mats.timberDark, &sb.timberDark},
		{"iron_forged", norm.mats.iron, &sb.iron},
		{"bronze_cast", norm.mats.bronze, &sb.bronze},
		{"hemp_rope", norm.mats.rope, &sb.rope},
		{"stone_boulder", norm.mats.stone, &sb.stone},
		{"banner_cloth", norm.mats.banner, &sb.banner},
	}

	// Apply uniform scale and ground flush on Y = 0.
	scaleF := float32(norm.scale)
	minY := math.Inf(1)
	for _, sl := range slots {
		for i := range sl.builder.Pos {
			if norm.scale != 1.0 {
				sl.builder.Pos[i].X *= scaleF
				sl.builder.Pos[i].Y *= scaleF
				sl.builder.Pos[i].Z *= scaleF
			}
			if float64(sl.builder.Pos[i].Y) < minY {
				minY = float64(sl.builder.Pos[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sl := range slots {
			for i := range sl.builder.Pos {
				sl.builder.Pos[i].Y += shift
			}
		}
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
			return nil, SiegeStats{}, fmt.Errorf("scene: siege %s %s tangents: %w", norm.siegeType, sl.name, err)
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
		return nil, SiegeStats{}, fmt.Errorf("scene: siege %q (%s) produced no geometry", norm.siegeType, norm.palette)
	}

	nodeName := "siege_" + norm.siegeType + "_" + norm.state + "_" + norm.palette
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, SiegeStats{}, err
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
	stats := SiegeStats{
		Type:        norm.siegeType,
		State:       norm.state,
		Scale:       norm.scale,
		Palette:     norm.palette,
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

// --- Shared Siege Component Builders ---

// siegeAddWheel builds a heavy iron-rimmed medieval spoked wheel aligned with the X axle.
func siegeAddWheel(sb *siegeBuilders, cx, cy, cz, radius, width float64, spokes int) {
	if spokes < 4 {
		spokes = 4
	}
	hw := width * 0.5
	rimThick := max(0.055, radius*0.16)
	tireThick := max(0.018, radius*0.045)
	innerR := radius - rimThick
	hubR := max(0.08, radius*0.24)

	// Wooden hub & iron axle cap.
	sb.timberDark.siegeAddTube([3]float64{cx - hw*1.25, cy, cz}, [3]float64{cx + hw*1.25, cy, cz}, hubR, hubR, 12, true, true)
	sb.iron.siegeAddTube([3]float64{cx - hw*1.45, cy, cz}, [3]float64{cx + hw*1.45, cy, cz}, hubR*0.48, hubR*0.48, 10, true, true)

	// Radial wooden spokes.
	spokeW := max(0.036, radius*0.09)
	spokeH := max(0.032, width*0.45)
	for i := 0; i < spokes; i++ {
		ang := float64(i) / float64(spokes) * 2 * math.Pi
		p0 := [3]float64{cx, cy + math.Sin(ang)*hubR*0.8, cz + math.Cos(ang)*hubR*0.8}
		p1 := [3]float64{cx, cy + math.Sin(ang)*(innerR+0.02), cz + math.Cos(ang)*(innerR+0.02)}
		sb.timberOak.siegeAddBeam(p0, p1, spokeH, spokeW)
	}

	// Segmented wooden felloe rim and forged iron outer tire band.
	segs := max(12, spokes*2)
	for i := 0; i < segs; i++ {
		a0 := float64(i) / float64(segs) * 2 * math.Pi
		a1 := float64(i+1) / float64(segs) * 2 * math.Pi
		midR := 0.5 * (innerR + (radius - tireThick))
		p0 := [3]float64{cx, cy + math.Sin(a0)*midR, cz + math.Cos(a0)*midR}
		p1 := [3]float64{cx, cy + math.Sin(a1)*midR, cz + math.Cos(a1)*midR}
		sb.timberOak.siegeAddBeam(p0, p1, width, rimThick-tireThick+0.01)

		tireR := radius - tireThick*0.5
		t0 := [3]float64{cx, cy + math.Sin(a0)*tireR, cz + math.Cos(a0)*tireR}
		t1 := [3]float64{cx, cy + math.Sin(a1)*tireR, cz + math.Cos(a1)*tireR}
		sb.iron.siegeAddBeam(t0, t1, width*1.06, tireThick+0.008)
	}
}

// siegeAddChain builds a segmented forged iron chain between p0 and p1.
func siegeAddChain(sb *siegeBuilders, p0, p1 [3]float64, links int, linkR float64) {
	if links < 2 {
		links = 2
	}
	for i := 0; i < links; i++ {
		t0 := float64(i) / float64(links)
		t1 := float64(i+1) / float64(links)
		a := siegeVecLerp(p0, p1, t0)
		c := siegeVecLerp(p0, p1, t1)
		w := linkR * 1.4
		h := linkR * 0.85
		if i%2 == 1 {
			w, h = h, w
		}
		sb.iron.siegeAddBeam(a, c, w, h)
	}
}

// siegeAddBanner builds a vertical iron-tipped pole with a waving heraldic cloth pennant.
func siegeAddBanner(sb *siegeBuilders, x, yBot, z, poleH, flagW, flagH float64, rng *sceneprop.PropRNG) {
	sb.timberDark.siegeAddTube([3]float64{x, yBot, z}, [3]float64{x, yBot + poleH, z}, 0.028, 0.022, 8, true, true)
	sb.iron.siegeAddTube([3]float64{x, yBot + poleH, z}, [3]float64{x, yBot + poleH + 0.14, z}, 0.032, 0.004, 8, true, true)
	// Crossbar.
	yTop := yBot + poleH - 0.08
	sb.iron.siegeAddTube([3]float64{x, yTop, z}, [3]float64{x, yTop, z - flagW}, 0.016, 0.014, 6, true, true)

	// Waving banner strips.
	phase := rng.Float64() * 2 * math.Pi
	const strips = 5
	for i := 0; i < strips; i++ {
		t0 := float64(i) / float64(strips)
		t1 := float64(i+1) / float64(strips)
		z0 := z - t0*flagW
		z1 := z - t1*flagW
		wx0 := x + math.Sin(t0*3.2+phase)*0.045*t0
		wx1 := x + math.Sin(t1*3.2+phase)*0.045*t1
		drop0 := flagH * (1.0 - 0.25*t0)
		drop1 := flagH * (1.0 - 0.25*t1)
		p0 := [3]float64{wx0, yTop - drop0*0.5, z0}
		p1 := [3]float64{wx1, yTop - drop1*0.5, z1}
		sb.banner.siegeAddBeam(p0, p1, 0.022, 0.5*(drop0+drop1))
	}
}

// siegeAddIronBand adds a raised iron strap around an axis-aligned rectangular beam cross-section.
func siegeAddIronBand(sb *siegeBuilders, x0, x1, y0, y1, z0, z1, thick float64) {
	sb.iron.AddBox(x0-thick, x1+thick, y0-thick, y1+thick, z0-thick, z1+thick)
}

// --- Preset 1: Catapult (Wheeled Timber Onager) ---

func siegeBuildCatapult(sb *siegeBuilders, state string, rng *sceneprop.PropRNG) {
	wheelR := 0.44
	wheelW := 0.14
	axleY := wheelR
	chassisY0 := axleY + 0.04
	chassisY1 := chassisY0 + 0.22
	halfW := 0.78
	halfL := 1.65

	// Heavy timber axles & 4 iron-rimmed spoked wheels.
	for _, zAx := range []float64{-1.08, 1.08} {
		sb.timberDark.siegeAddTube([3]float64{-halfW - 0.28, axleY, zAx}, [3]float64{halfW + 0.28, axleY, zAx}, 0.075, 0.075, 10, true, true)
		siegeAddWheel(sb, -halfW-0.18, axleY, zAx, wheelR, wheelW, 8)
		siegeAddWheel(sb, halfW+0.18, axleY, zAx, wheelR, wheelW, 8)
	}

	// Longitudinal heavy oak side rails.
	railW := 0.20
	for _, sign := range []float64{-1, 1} {
		rx := sign * (halfW - railW*0.5)
		sb.timberOak.AddBeveledBox(rx-railW*0.5, rx+railW*0.5, chassisY0, chassisY1, -halfL, halfL, 0.015)
		// Iron end caps & corner brackets.
		siegeAddIronBand(sb, rx-railW*0.5, rx+railW*0.5, chassisY0, chassisY1, -halfL+0.06, -halfL+0.16, 0.014)
		siegeAddIronBand(sb, rx-railW*0.5, rx+railW*0.5, chassisY0, chassisY1, halfL-0.16, halfL-0.06, 0.014)
	}

	// Crossbeams tying the chassis together.
	for _, zb := range []float64{-1.42, -0.52, 0.48, 1.38} {
		sb.timberDark.AddBox(-halfW+railW, halfW-railW, chassisY0+0.02, chassisY1-0.02, zb-0.09, zb+0.09)
	}

	// Upright stopper frame (front-center) with padded crossbar & diagonal braces.
	frameZ := 0.56
	frameTopY := chassisY1 + 1.48
	for _, sign := range []float64{-1, 1} {
		px := sign * (halfW - railW*0.5)
		sb.timberOak.AddBeveledBox(px-0.095, px+0.095, chassisY1, frameTopY, frameZ-0.095, frameZ+0.095, 0.012)
		// Diagonal front & rear braces.
		sb.timberOak.siegeAddBeam([3]float64{px, chassisY1 + 0.04, 1.36}, [3]float64{px, frameTopY - 0.24, frameZ + 0.04}, 0.12, 0.12)
		sb.timberOak.siegeAddBeam([3]float64{px, chassisY1 + 0.04, -0.44}, [3]float64{px, frameTopY - 0.16, frameZ - 0.04}, 0.13, 0.13)
		siegeAddIronBand(sb, px-0.10, px+0.10, frameTopY-0.22, frameTopY-0.10, frameZ-0.10, frameZ+0.10, 0.012)
	}
	// Heavy top bumper crossbar + rope shock padding.
	sb.timberOak.AddBeveledBox(-halfW-0.04, halfW+0.04, frameTopY-0.22, frameTopY+0.02, frameZ-0.11, frameZ+0.11, 0.015)
	for i := -3; i <= 3; i++ {
		rx := float64(i) * 0.09
		sb.rope.siegeAddTube([3]float64{rx, frameTopY - 0.10, frameZ - 0.14}, [3]float64{rx, frameTopY - 0.10, frameZ + 0.14}, 0.055, 0.055, 8, true, true)
	}

	// Twisted hemp torsion skein between side rails near front.
	pivotZ := 0.86
	pivotY := chassisY0 + 0.14
	sb.rope.siegeAddTube([3]float64{-halfW + 0.04, pivotY, pivotZ}, [3]float64{halfW - 0.04, pivotY, pivotZ}, 0.14, 0.14, 12, true, true)
	for _, sign := range []float64{-1, 1} {
		// Bronze/iron torsion tightening caps outside rails.
		sb.bronze.siegeAddTube([3]float64{sign * (halfW - 0.02), pivotY, pivotZ}, [3]float64{sign * (halfW + 0.14), pivotY, pivotZ}, 0.12, 0.10, 10, true, true)
	}

	// Rear windlass drum, iron ratchet gear, and hand cranks.
	windZ := -1.36
	windY := chassisY1 + 0.24
	for _, sign := range []float64{-1, 1} {
		px := sign * (halfW - railW*0.5)
		sb.timberDark.AddBox(px-0.07, px+0.07, chassisY1, windY+0.14, windZ-0.09, windZ+0.09)
	}
	sb.timberDark.siegeAddTube([3]float64{-halfW + 0.05, windY, windZ}, [3]float64{halfW - 0.05, windY, windZ}, 0.10, 0.10, 12, true, true)
	sb.rope.siegeAddTube([3]float64{-0.28, windY, windZ}, [3]float64{0.28, windY, windZ}, 0.135, 0.135, 10, true, true)
	// Ratchet wheel and crank handles.
	sb.iron.siegeAddTube([3]float64{halfW - 0.02, windY, windZ}, [3]float64{halfW + 0.06, windY, windZ}, 0.19, 0.19, 12, true, true)
	for _, sign := range []float64{-1, 1} {
		sb.iron.siegeAddTube([3]float64{sign * halfW, windY, windZ}, [3]float64{sign * (halfW + 0.22), windY, windZ}, 0.032, 0.032, 8, true, true)
		sb.timberDark.siegeAddTube([3]float64{sign * (halfW + 0.18), windY - 0.24, windZ}, [3]float64{sign * (halfW + 0.18), windY + 0.24, windZ}, 0.028, 0.028, 8, true, true)
	}

	// Throwing arm angle driven by state (0 deg = horizontal pointing -Z; positive swings upward toward +Z).
	var armDeg float64
	switch state {
	case SiegeStateArmed:
		armDeg = 16.0 // Pulled down low toward rear windlass.
	case SiegeStateFired:
		armDeg = 82.0 // Slammed upright against front stopper crossbar.
	default: // resting
		armDeg = 38.0 // Mid-low resting position on rear prop.
	}
	armRad := armDeg * math.Pi / 180.0
	armLen := 2.45
	pivot := [3]float64{0, pivotY, pivotZ}
	// Direction along throwing arm from pivot toward spoon tip.
	dir := [3]float64{0, math.Sin(armRad), -math.Cos(armRad)}
	armTip := siegeVecAdd(pivot, siegeVecScale(dir, armLen))
	armMid := siegeVecAdd(pivot, siegeVecScale(dir, armLen*0.55))

	// Heavy tapered oak throwing arm + iron reinforcing bands.
	sb.timberOak.siegeAddBeam(pivot, armTip, 0.15, 0.15)
	for _, t := range []float64{0.25, 0.55, 0.82} {
		bp0 := siegeVecAdd(pivot, siegeVecScale(dir, armLen*t-0.04))
		bp1 := siegeVecAdd(pivot, siegeVecScale(dir, armLen*t+0.04))
		sb.iron.siegeAddBeam(bp0, bp1, 0.175, 0.175)
	}

	// Spoon cup at tip (timber bowl walls + iron cradle rim).
	upPerp := [3]float64{0, math.Cos(armRad), math.Sin(armRad)}
	cupCenter := siegeVecAdd(armTip, siegeVecScale(upPerp, 0.10))
	sb.timberDark.siegeAddTube(
		siegeVecAdd(cupCenter, siegeVecScale(upPerp, -0.06)),
		siegeVecAdd(cupCenter, siegeVecScale(upPerp, 0.16)),
		0.18, 0.30, 12, true, false,
	)
	sb.iron.siegeAddTube(
		siegeVecAdd(cupCenter, siegeVecScale(upPerp, 0.13)),
		siegeVecAdd(cupCenter, siegeVecScale(upPerp, 0.18)),
		0.31, 0.31, 12, false, false,
	)

	// State-dependent payload boulder & windlass pullback rope.
	switch state {
	case SiegeStateArmed:
		bPos := siegeVecAdd(cupCenter, siegeVecScale(upPerp, 0.18))
		sb.stone.siegeAddBoulder(bPos[0], bPos[1], bPos[2], 0.25, rng)
		// Taut pullback rope from arm tip hook down to windlass drum.
		sb.rope.siegeAddTube(armTip, [3]float64{0, windY + 0.08, windZ}, 0.024, 0.024, 8, true, true)
	case SiegeStateFired:
		// Slack rope hanging from windlass after release.
		sb.rope.siegeAddTube([3]float64{0, windY, windZ}, [3]float64{0, chassisY1 + 0.04, windZ + 0.32}, 0.022, 0.022, 8, true, true)
		// Spare boulder waiting beside the rear chassis on the ground.
		sb.stone.siegeAddBoulder(halfW+0.55, 0.22, -0.85, 0.23, rng)
	default: // resting
		// Rear timber prop supporting the resting arm.
		sb.timberDark.siegeAddBeam([3]float64{0, chassisY1, armMid[2]}, armMid, 0.09, 0.09)
		sb.stone.siegeAddBoulder(halfW+0.52, 0.23, -0.65, 0.24, rng)
		sb.stone.siegeAddBoulder(halfW+0.88, 0.20, -0.35, 0.20, rng)
	}

	// Heraldic war pennant on the right upright post.
	siegeAddBanner(sb, halfW-railW*0.5, frameTopY, frameZ, 0.95, 0.52, 0.32, rng)
}

// --- Preset 2: Trebuchet (Tall A-Frame Counterweight Trebuchet) ---

func siegeBuildTrebuchet(sb *siegeBuilders, state string, rng *sceneprop.PropRNG) {
	halfW := 1.15
	halfL := 2.65
	skidH := 0.24
	skidW := 0.24

	// Massive ground skids and cross-ties.
	for _, sign := range []float64{-1, 1} {
		sx := sign * (halfW - skidW*0.5)
		sb.timberOak.AddBeveledBox(sx-skidW*0.5, sx+skidW*0.5, 0, skidH, -halfL, halfL, 0.018)
		siegeAddIronBand(sb, sx-skidW*0.5, sx+skidW*0.5, 0, skidH, -halfL+0.12, -halfL+0.24, 0.014)
		siegeAddIronBand(sb, sx-skidW*0.5, sx+skidW*0.5, 0, skidH, halfL-0.24, halfL-0.12, 0.014)
	}
	for _, zTie := range []float64{-2.35, -1.15, 0.0, 1.15, 2.35} {
		sb.timberDark.AddBox(-halfW+skidW, halfW-skidW, 0.02, skidH-0.02, zTie-0.11, zTie+0.11)
	}

	// Central release trough (wooden chute running along the base).
	troughW := 0.56
	sb.timberDark.AddBox(-troughW*0.5, troughW*0.5, skidH-0.04, skidH+0.04, -halfL+0.25, halfL-0.35)
	for _, sign := range []float64{-1, 1} {
		sb.timberOak.AddBox(sign*(troughW*0.5-0.05), sign*(troughW*0.5+0.04), skidH, skidH+0.20, -halfL+0.25, halfL-0.35)
	}

	// Tall twin A-frame trestle towers supporting the main axle.
	apexY := 3.65
	apexZ := 0.35
	apexX := 0.62
	for _, sign := range []float64{-1, 1} {
		bx := sign * (halfW - skidW*0.5)
		ax := sign * apexX
		// Front & rear A-frame main legs.
		sb.timberOak.siegeAddBeam([3]float64{bx, skidH - 0.02, 2.05}, [3]float64{ax, apexY, apexZ}, 0.20, 0.20)
		sb.timberOak.siegeAddBeam([3]float64{bx, skidH - 0.02, -1.55}, [3]float64{ax, apexY, apexZ}, 0.20, 0.20)
		// Central vertical king-post & horizontal collar ties.
		sb.timberOak.siegeAddBeam([3]float64{bx, skidH - 0.02, apexZ}, [3]float64{ax, apexY - 0.06, apexZ}, 0.16, 0.16)
		midY := 1.85
		sb.timberDark.siegeAddBeam([3]float64{0.5 * (bx + ax), midY, -0.62}, [3]float64{0.5 * (bx + ax), midY, 1.22}, 0.13, 0.14)
		// Outer buttress strut.
		sb.timberOak.siegeAddBeam([3]float64{sign * (halfW + 0.42), 0.0, apexZ}, [3]float64{ax, apexY * 0.72, apexZ}, 0.15, 0.15)
		sb.timberDark.AddBox(sign*(halfW+0.28), sign*(halfW+0.56), 0, 0.14, apexZ-0.25, apexZ+0.25)
		// Iron apex bearing pillow block.
		sb.iron.AddBeveledBox(ax-0.14, ax+0.14, apexY-0.16, apexY+0.18, apexZ-0.16, apexZ+0.16, 0.015)
	}
	// Heavy iron main pivot axle.
	sb.iron.siegeAddTube([3]float64{-apexX - 0.22, apexY, apexZ}, [3]float64{apexX + 0.22, apexY, apexZ}, 0.095, 0.095, 12, true, true)

	// Throwing beam angle driven by state (0 deg = horizontal, negative dips long arm down to -Z).
	var beamDeg float64
	switch state {
	case SiegeStateArmed:
		beamDeg = -36.0 // Long arm cocked low near trough, counterweight lifted high.
	case SiegeStateFired:
		beamDeg = 72.0 // Long arm whipped upright, counterweight dropped low.
	default: // resting
		beamDeg = 6.0 // Balanced near horizontal.
	}
	beamRad := beamDeg * math.Pi / 180.0
	pivot := [3]float64{0, apexY, apexZ}
	// Vector along long arm (toward -Z when beamRad=0; +beamRad raises long arm upward).
	longDir := [3]float64{0, math.Sin(beamRad), -math.Cos(beamRad)}
	shortDir := [3]float64{0, -math.Sin(beamRad), math.Cos(beamRad)}

	longLen := 3.65
	shortLen := 1.12
	longTip := siegeVecAdd(pivot, siegeVecScale(longDir, longLen))
	shortTip := siegeVecAdd(pivot, siegeVecScale(shortDir, shortLen))

	// Heavy tapered throwing beam + iron hub collar.
	sb.timberOak.siegeAddBeam(shortTip, longTip, 0.20, 0.24)
	sb.iron.siegeAddTube(
		siegeVecAdd(pivot, siegeVecScale(shortDir, 0.30)),
		siegeVecAdd(pivot, siegeVecScale(longDir, 0.30)),
		0.17, 0.17, 10, true, true,
	)
	// Release iron finger pin at long tip.
	sb.iron.siegeAddTube(longTip, siegeVecAdd(longTip, siegeVecScale(longDir, 0.22)), 0.028, 0.014, 8, true, true)

	// Swinging counterweight box hanging vertically from shortTip.
	cwHangerLen := 0.85
	cwTopY := shortTip[1] - cwHangerLen
	cwBoxH := 0.92
	cwBotY := max(skidH+0.12, cwTopY-cwBoxH)
	cwTopY = cwBotY + cwBoxH
	cwHalfX := 0.44
	cwHalfZ := 0.48
	cwZ := shortTip[2]

	// Hanger beams & iron pivot straps from shortTip to counterweight box.
	for _, sign := range []float64{-1, 1} {
		sb.timberDark.siegeAddBeam([3]float64{sign * 0.20, shortTip[1], cwZ}, [3]float64{sign * cwHalfX, cwTopY, cwZ}, 0.09, 0.09)
		sb.iron.siegeAddBeam([3]float64{sign * 0.22, shortTip[1] + 0.06, cwZ}, [3]float64{sign * (cwHalfX + 0.02), cwTopY - 0.12, cwZ}, 0.03, 0.06)
	}
	// Trapezoidal-style heavy counterweight timber hopper + iron straps.
	sb.timberOak.AddBeveledBox(-cwHalfX, cwHalfX, cwBotY, cwTopY, cwZ-cwHalfZ, cwZ+cwHalfZ, 0.02)
	siegeAddIronBand(sb, -cwHalfX, cwHalfX, cwBotY+0.12, cwBotY+0.22, cwZ-cwHalfZ, cwZ+cwHalfZ, 0.016)
	siegeAddIronBand(sb, -cwHalfX, cwHalfX, cwTopY-0.22, cwTopY-0.12, cwZ-cwHalfZ, cwZ+cwHalfZ, 0.016)
	// Heaped stone ballast inside top of counterweight box.
	for i := 0; i < 6; i++ {
		bx := (rng.Float64() - 0.5) * cwHalfX * 1.3
		bz := cwZ + (rng.Float64()-0.5)*cwHalfZ*1.3
		sb.stone.siegeAddBoulder(bx, cwTopY+0.06, bz, 0.16+rng.Float64()*0.05, rng)
	}

	// Sling ropes and projectile boulder depending on state.
	switch state {
	case SiegeStateArmed:
		pouchPos := [3]float64{0, skidH + 0.24, -1.65}
		sb.stone.siegeAddBoulder(pouchPos[0], pouchPos[1], pouchPos[2], 0.26, rng)
		sb.rope.siegeAddTube(longTip, [3]float64{-0.10, pouchPos[1], pouchPos[2]}, 0.022, 0.022, 6, true, true)
		sb.rope.siegeAddTube(longTip, [3]float64{0.10, pouchPos[1], pouchPos[2]}, 0.022, 0.022, 6, true, true)
		// Leather/cloth sling pouch cradling boulder.
		sb.banner.AddBox(-0.22, 0.22, skidH+0.05, skidH+0.10, pouchPos[2]-0.22, pouchPos[2]+0.22)
	case SiegeStateFired:
		// Sling streaming forward (+Z) from top of thrown beam.
		streamEnd := [3]float64{0, longTip[1] - 0.45, longTip[2] + 1.85}
		sb.rope.siegeAddTube(longTip, streamEnd, 0.022, 0.020, 6, true, true)
		sb.rope.siegeAddTube(siegeVecAdd(longTip, [3]float64{0, -0.10, 0}), siegeVecAdd(streamEnd, [3]float64{0.12, -0.06, 0}), 0.022, 0.020, 6, true, true)
		sb.banner.siegeAddBeam(streamEnd, siegeVecAdd(streamEnd, [3]float64{0, -0.10, 0.30}), 0.22, 0.04)
	default: // resting
		// Sling hanging down from beam tip + spare boulders by the base.
		hangEnd := [3]float64{0, max(skidH+0.25, longTip[1]-1.65), longTip[2]}
		sb.rope.siegeAddTube(longTip, hangEnd, 0.022, 0.022, 6, true, true)
		sb.stone.siegeAddBoulder(halfW+0.60, 0.24, -1.2, 0.24, rng)
		sb.stone.siegeAddBoulder(halfW+0.92, 0.22, -0.82, 0.22, rng)
	}

	// Twin rear windlass wheels for cocking.
	for _, sign := range []float64{-1, 1} {
		siegeAddWheel(sb, sign*(halfW+0.12), skidH+0.55, -halfL+0.45, 0.48, 0.10, 8)
	}
	sb.timberDark.siegeAddTube([3]float64{-halfW - 0.18, skidH + 0.55, -halfL + 0.45}, [3]float64{halfW + 0.18, skidH + 0.55, -halfL + 0.45}, 0.08, 0.08, 10, true, true)

	// Heraldic war banner atop the right A-frame apex.
	siegeAddBanner(sb, apexX, apexY+0.16, apexZ, 1.10, 0.62, 0.36, rng)
}

// --- Preset 3: Battering Ram (Wheeled Penthouse Shed + Suspended Iron-Shod Log) ---

func siegeBuildBatteringRam(sb *siegeBuilders, state string, rng *sceneprop.PropRNG) {
	wheelR := 0.46
	wheelW := 0.16
	axleY := wheelR
	deckY := axleY + 0.12
	halfW := 1.05
	halfL := 1.85
	eaveY := deckY + 1.45
	ridgeY := eaveY + 1.15

	// 4 stout spoked wheels & heavy axles.
	for _, zAx := range []float64{-1.18, 1.18} {
		sb.timberDark.siegeAddTube([3]float64{-halfW - 0.24, axleY, zAx}, [3]float64{halfW + 0.24, axleY, zAx}, 0.085, 0.085, 10, true, true)
		siegeAddWheel(sb, -halfW-0.14, axleY, zAx, wheelR, wheelW, 8)
		siegeAddWheel(sb, halfW+0.14, axleY, zAx, wheelR, wheelW, 8)
	}

	// Lower timber chassis rails & end crossbeams.
	for _, sign := range []float64{-1, 1} {
		sx := sign * (halfW - 0.11)
		sb.timberOak.AddBeveledBox(sx-0.11, sx+0.11, deckY-0.14, deckY+0.06, -halfL, halfL, 0.015)
	}
	for _, zEnd := range []float64{-halfL + 0.15, halfL - 0.15} {
		sb.timberDark.AddBox(-halfW+0.18, halfW-0.18, deckY-0.12, deckY+0.04, zEnd-0.09, zEnd+0.09)
	}

	// 6 vertical penthouse frame posts, side shield planks, and pitched A-frame roof trusses.
	postZs := []float64{-1.55, 0.0, 1.55}
	for _, pz := range postZs {
		for _, sign := range []float64{-1, 1} {
			px := sign * (halfW - 0.11)
			sb.timberOak.AddBox(px-0.09, px+0.09, deckY+0.04, eaveY, pz-0.09, pz+0.09)
			// Pitched roof rafter from eave to ridge.
			sb.timberOak.siegeAddBeam([3]float64{sign * (halfW + 0.16), eaveY - 0.08, pz}, [3]float64{0, ridgeY, pz}, 0.14, 0.16)
		}
		// Collar tie beam near upper gable.
		sb.timberDark.AddBox(-0.56, 0.56, ridgeY-0.58, ridgeY-0.46, pz-0.06, pz+0.06)
	}
	// Heavy ridge beam & eave purlins.
	sb.timberDark.AddBeveledBox(-0.11, 0.11, ridgeY-0.14, ridgeY+0.10, -halfL-0.25, halfL+0.25, 0.015)
	for _, sign := range []float64{-1, 1} {
		px := sign * (halfW - 0.10)
		sb.timberOak.AddBox(px-0.08, px+0.08, eaveY-0.12, eaveY+0.04, -halfL-0.15, halfL+0.15)
		// Side protective timber shield skirt (deflects arrows/bolts).
		sb.timberOak.AddBox(sign*(halfW-0.02), sign*(halfW+0.05), deckY+0.06, eaveY-0.08, -halfL+0.08, halfL-0.08)
		// Iron reinforcement straps along side shield.
		for _, iy := range []float64{deckY + 0.35, deckY + 0.95} {
			sb.iron.AddBox(sign*(halfW+0.04), sign*(halfW+0.075), iy-0.04, iy+0.04, -halfL+0.06, halfL-0.06)
		}
	}

	// Overlapping plank pitched roof slopes & iron ridge straps.
	const planks = 6
	for _, sign := range []float64{-1, 1} {
		eavePt := [3]float64{sign * (halfW + 0.24), eaveY - 0.12, 0}
		ridgePt := [3]float64{sign * 0.04, ridgeY + 0.06, 0}
		for i := 0; i < planks; i++ {
			t0 := float64(i) / float64(planks)
			t1 := float64(i+1) / float64(planks)
			tm := 0.5 * (t0 + t1)
			pA := siegeVecLerp(eavePt, ridgePt, t0)
			pB := siegeVecLerp(eavePt, ridgePt, t1)
			pM := [3]float64{0.5 * (pA[0] + pB[0]), 0.5 * (pA[1] + pB[1]), 0}
			span := math.Hypot(pB[0]-pA[0], pB[1]-pA[1])
			_ = tm
			// Emit longitudinal plank running along Z.
			pStart := [3]float64{pM[0], pM[1], -halfL - 0.22}
			pEnd := [3]float64{pM[0], pM[1], halfL + 0.22}
			sb.timberOak.siegeAddBeam(pStart, pEnd, span*0.95, 0.07)
		}
		// Iron roof straps at front, center, rear.
		for _, sz := range []float64{-1.45, 0.0, 1.45} {
			sb.iron.siegeAddBeam([3]float64{sign * (halfW + 0.26), eaveY - 0.08, sz}, [3]float64{0, ridgeY + 0.10, sz}, 0.08, 0.04)
		}
	}

	// Suspended heavy oak battering log + forged iron ram head.
	// Pendulum swing offset driven by state.
	var swingZ, swingY float64
	switch state {
	case SiegeStateArmed:
		swingZ = -0.58 // Drawn back inside penthouse ready to swing.
		swingY = 0.14
	case SiegeStateFired:
		swingZ = 0.68 // Thrust forward past front eave in impact!
		swingY = 0.16
	default: // resting
		swingZ = 0.0 // Hanging dead-center at rest.
		swingY = 0.0
	}

	ramY := deckY + 0.62 + swingY
	ramR := 0.24
	ramBackZ := -1.48 + swingZ
	ramFrontZ := 1.62 + swingZ

	// Main battering log.
	sb.timberDark.siegeAddTube([3]float64{0, ramY, ramBackZ}, [3]float64{0, ramY, ramFrontZ}, ramR*0.92, ramR*1.02, 12, true, true)
	// Iron reinforcing hoops along the log.
	for _, hz := range []float64{-0.95, 0.0, 0.95} {
		sb.iron.siegeAddTube([3]float64{0, ramY, hz + swingZ - 0.05}, [3]float64{0, ramY, hz + swingZ + 0.05}, ramR+0.022, ramR+0.022, 12, true, true)
	}
	// Forged iron ram head at +Z tip (flared collar, brow cap, heavy impact snout, horn ridges).
	sb.iron.siegeAddTube([3]float64{0, ramY, ramFrontZ - 0.14}, [3]float64{0, ramY, ramFrontZ + 0.26}, ramR+0.03, ramR+0.08, 12, true, true)
	sb.iron.siegeAddTube([3]float64{0, ramY, ramFrontZ + 0.26}, [3]float64{0, ramY, ramFrontZ + 0.62}, ramR+0.08, ramR*0.72, 12, true, true)
	// Sculpted bronze/iron ram horns curling along the brow.
	for _, sign := range []float64{-1, 1} {
		sb.bronze.siegeAddTube(
			[3]float64{sign * 0.12, ramY + 0.18, ramFrontZ + 0.28},
			[3]float64{sign * 0.32, ramY + 0.06, ramFrontZ + 0.02},
			0.065, 0.038, 8, true, true,
		)
	}

	// Suspension chains & hemp lashing rings from ridge beam down to the battering log.
	for _, anchorZ := range []float64{-0.82, 0.82} {
		logZ := anchorZ + swingZ
		for _, sign := range []float64{-1, 1} {
			siegeAddChain(sb, [3]float64{sign * 0.10, ridgeY - 0.10, anchorZ}, [3]float64{sign * ramR, ramY + 0.08, logZ}, 7, 0.024)
		}
		sb.rope.siegeAddTube([3]float64{0, ramY, logZ - 0.09}, [3]float64{0, ramY, logZ + 0.09}, ramR+0.034, ramR+0.034, 12, true, true)
	}

	// Wheel chocks in resting state.
	if state == SiegeStateResting {
		for _, sign := range []float64{-1, 1} {
			sb.timberDark.AddBox(sign*(halfW+0.04), sign*(halfW+0.24), 0, 0.16, 1.54, 1.72)
		}
	}

	// Heraldic war banner at front gable peak.
	siegeAddBanner(sb, 0, ridgeY+0.06, halfL+0.12, 0.92, 0.56, 0.34, rng)
}

// --- Preset 4: Siege Tower (Tall Multi-Story Mobile Timber Assault Tower) ---

func siegeBuildSiegeTower(sb *siegeBuilders, state string, rng *sceneprop.PropRNG) {
	wheelR := 0.52
	wheelW := 0.20
	axleY := wheelR
	baseY := axleY + 0.16
	halfW := 1.45
	halfD := 1.45
	towerH := 5.60 // Base deck to top fighting platform.
	topW := 1.18
	topD := 1.18

	// 4 heavy iron-rimmed spoked wheels & massive undercarriage axles.
	for _, zAx := range []float64{-1.02, 1.02} {
		sb.timberDark.siegeAddTube([3]float64{-halfW - 0.26, axleY, zAx}, [3]float64{halfW + 0.26, axleY, zAx}, 0.10, 0.10, 10, true, true)
		siegeAddWheel(sb, -halfW-0.16, axleY, zAx, wheelR, wheelW, 10)
		siegeAddWheel(sb, halfW+0.16, axleY, zAx, wheelR, wheelW, 10)
	}

	// Heavy base sill platform.
	sb.timberDark.AddBeveledBox(-halfW-0.06, halfW+0.06, baseY-0.18, baseY+0.08, -halfD-0.06, halfD+0.06, 0.02)
	siegeAddIronBand(sb, -halfW-0.06, halfW+0.06, baseY-0.14, baseY-0.02, -halfD-0.06, halfD+0.06, 0.015)

	// 4 tapering main corner posts.
	topY := baseY + towerH
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p0 := [3]float64{sx * (halfW - 0.12), baseY, sz * (halfD - 0.12)}
			p1 := [3]float64{sx * (topW - 0.10), topY, sz * (topD - 0.10)}
			sb.timberOak.siegeAddBeam(p0, p1, 0.22, 0.22)
		}
	}

	// 3 interior plank floor decks + interior wooden ladder + X-bracing.
	const stories = 3
	for s := 1; s <= stories; s++ {
		t := float64(s) / float64(stories)
		y := baseY + t*towerH
		w := halfW + (topW-halfW)*t
		d := halfD + (topD-halfD)*t
		sb.timberDark.AddBox(-w+0.04, w-0.04, y-0.12, y, -d+0.04, d-0.04)

		// Diagonal X-bracing on open rear face (-Z) between stories.
		tPrev := float64(s-1) / float64(stories)
		yPrev := baseY + tPrev*towerH
		wPrev := halfW + (topW-halfW)*tPrev
		dPrev := halfD + (topD-halfD)*tPrev
		sb.timberOak.siegeAddBeam([3]float64{-wPrev + 0.12, yPrev + 0.08, -dPrev + 0.12}, [3]float64{w - 0.12, y - 0.08, -d + 0.12}, 0.11, 0.11)
		sb.timberOak.siegeAddBeam([3]float64{wPrev - 0.12, yPrev + 0.08, -dPrev + 0.12}, [3]float64{-w + 0.12, y - 0.08, -d + 0.12}, 0.11, 0.11)
	}

	// Interior assault ladder running up the rear-center bay.
	for _, lx := range []float64{-0.26, 0.26} {
		sb.timberDark.siegeAddBeam([3]float64{lx, baseY + 0.06, -0.55}, [3]float64{lx, topY, -0.25}, 0.07, 0.07)
	}
	for r := 1; r <= 14; r++ {
		tr := float64(r) / 15.0
		ry := baseY + 0.06 + tr*(towerH-0.12)
		rz := -0.55 + tr*0.30
		sb.timberOak.siegeAddTube([3]float64{-0.26, ry, rz}, [3]float64{0.26, ry, rz}, 0.026, 0.026, 6, true, true)
	}

	// Angled plank armor plating & forged iron bands on front (+Z) and both side walls.
	const courses = 10
	for c := 0; c < courses; c++ {
		t0 := float64(c) / float64(courses)
		t1 := float64(c+1) / float64(courses)
		tm := 0.5 * (t0 + t1)
		y0 := baseY + t0*towerH
		y1 := baseY + t1*towerH
		w := halfW + (topW-halfW)*tm
		d := halfD + (topD-halfD)*tm
		// Front armor course (+Z).
		sb.timberOak.AddBox(-w, w, y0+0.02, y1-0.01, d-0.03, d+0.06)
		// Side armor courses (-X, +X).
		sb.timberOak.AddBox(-w-0.06, -w+0.03, y0+0.02, y1-0.01, -d+0.06, d-0.02)
		sb.timberOak.AddBox(w-0.03, w+0.06, y0+0.02, y1-0.01, -d+0.06, d-0.02)
		if c%3 == 1 {
			// Iron strapping bands across front and sides.
			ym := 0.5 * (y0 + y1)
			sb.iron.AddBox(-w-0.07, w+0.07, ym-0.04, ym+0.04, d+0.04, d+0.085)
			sb.iron.AddBox(-w-0.085, -w-0.04, ym-0.04, ym+0.04, -d+0.04, d+0.05)
			sb.iron.AddBox(w+0.04, w+0.085, ym-0.04, ym+0.04, -d+0.04, d+0.05)
		}
	}

	// Crenelated top fighting platform (merlons on sides and rear; front has drawbridge opening).
	parapetH := 1.05
	// Rear & side parapets with crenelation notches.
	for _, sign := range []float64{-1, 1} {
		// Side base wall + 3 merlons.
		sb.timberOak.AddBox(sign*(topW-0.02), sign*(topW+0.10), topY, topY+parapetH*0.58, -topD-0.04, topD+0.04)
		for _, mz := range []float64{-0.82, 0.0, 0.82} {
			sb.timberOak.AddBeveledBox(sign*(topW-0.02), sign*(topW+0.11), topY+parapetH*0.58, topY+parapetH, mz-0.26, mz+0.26, 0.015)
		}
	}
	sb.timberOak.AddBox(-topW-0.04, topW+0.04, topY, topY+parapetH*0.58, -topD-0.10, -topD+0.02)
	for _, mx := range []float64{-0.82, 0.0, 0.82} {
		sb.timberOak.AddBeveledBox(mx-0.26, mx+0.26, topY+parapetH*0.58, topY+parapetH, -topD-0.11, -topD+0.02, 0.015)
	}
	// Front side cheek posts holding drawbridge pulleys.
	pulleyY := topY + parapetH + 0.55
	for _, sign := range []float64{-1, 1} {
		sb.timberDark.AddBox(sign*(topW-0.12), sign*(topW+0.06), topY, pulleyY, topD-0.14, topD+0.04)
		sb.iron.siegeAddTube([3]float64{sign * (topW - 0.03), pulleyY - 0.10, topD + 0.02}, [3]float64{sign * (topW - 0.03), pulleyY - 0.10, topD + 0.14}, 0.08, 0.08, 10, true, true)
	}

	// Hinged front drawbridge assault ramp (angle driven by state).
	// 0 deg = horizontal pointing +Z; 82 deg = raised upright as a shield.
	var rampDeg float64
	switch state {
	case SiegeStateArmed:
		rampDeg = 82.0 // Raised upright shielding the top deck.
	case SiegeStateFired:
		rampDeg = -6.0 // Dropped forward bridging onto enemy battlements.
	default: // resting
		rampDeg = 46.0 // Half-cocked resting angle.
	}
	rampRad := rampDeg * math.Pi / 180.0
	rampLen := 2.05
	rampW := topW*2.0 - 0.28
	hinge := [3]float64{0, topY + 0.04, topD + 0.04}
	rDir := [3]float64{0, math.Sin(rampRad), math.Cos(rampRad)}
	rUp := [3]float64{0, math.Cos(rampRad), -math.Sin(rampRad)}

	// Drawbridge side stringers, plank deck, iron hinges & cleats.
	for _, sign := range []float64{-1, 1} {
		p0 := [3]float64{sign * (rampW*0.5 - 0.07), hinge[1], hinge[2]}
		p1 := siegeVecAdd(p0, siegeVecScale(rDir, rampLen))
		sb.timberDark.siegeAddBeam(p0, p1, 0.12, 0.12)
		// Iron hinge knuckle.
		sb.iron.siegeAddTube([3]float64{sign * (rampW*0.5 - 0.16), hinge[1], hinge[2]}, [3]float64{sign * (rampW*0.5 + 0.06), hinge[1], hinge[2]}, 0.055, 0.055, 8, true, true)
		// Hoisting hemp rope from pulley to drawbridge tip.
		tipHook := siegeVecAdd(p0, siegeVecScale(rDir, rampLen*0.86))
		sb.rope.siegeAddTube([3]float64{sign * (topW - 0.03), pulleyY - 0.10, topD + 0.08}, tipHook, 0.024, 0.024, 8, true, true)
	}
	const deckPlanks = 8
	for i := 0; i < deckPlanks; i++ {
		t := (float64(i) + 0.5) / float64(deckPlanks)
		c := siegeVecAdd(hinge, siegeVecScale(rDir, t*rampLen))
		c = siegeVecAdd(c, siegeVecScale(rUp, 0.04))
		sb.timberOak.siegeAddBeam([3]float64{-rampW * 0.5, c[1], c[2]}, [3]float64{rampW * 0.5, c[1], c[2]}, 0.21, 0.07)
	}
	// Iron assault hooks at the drawbridge tip to latch onto castle walls.
	for _, sign := range []float64{-1, 1} {
		tip := siegeVecAdd([3]float64{sign * (rampW * 0.34), hinge[1], hinge[2]}, siegeVecScale(rDir, rampLen))
		sb.iron.siegeAddBeam(tip, siegeVecAdd(tip, siegeVecScale(rDir, 0.24)), 0.06, 0.05)
	}

	// Twin heraldic war banners on the rear top corners.
	for _, sign := range []float64{-1, 1} {
		siegeAddBanner(sb, sign*(topW+0.02), topY+parapetH, -topD-0.02, 1.35, 0.68, 0.40, rng)
	}
}

// --- Preset 5: Ballista (Heavy Torsion Siege Crossbow) ---

func siegeBuildBallista(sb *siegeBuilders, state string, rng *sceneprop.PropRNG) {
	wheelR := 0.42
	wheelW := 0.12
	axleY := wheelR
	halfAxle := 0.72

	// 2 spoked wheels on front axle + rear trail spade tripod leg.
	sb.timberDark.siegeAddTube([3]float64{-halfAxle - 0.18, axleY, 0.22}, [3]float64{halfAxle + 0.18, axleY, 0.22}, 0.065, 0.065, 10, true, true)
	siegeAddWheel(sb, -halfAxle-0.08, axleY, 0.22, wheelR, wheelW, 8)
	siegeAddWheel(sb, halfAxle+0.08, axleY, 0.22, wheelR, wheelW, 8)

	// Carriage cheek beams converging into rear trail spade.
	trailZ := -1.35
	for _, sign := range []float64{-1, 1} {
		sb.timberOak.siegeAddBeam([3]float64{sign * 0.42, axleY + 0.06, 0.22}, [3]float64{sign * 0.10, 0.14, trailZ}, 0.13, 0.15)
	}
	sb.iron.AddBeveledBox(-0.22, 0.22, 0.0, 0.22, trailZ-0.10, trailZ+0.06, 0.015)

	// Central upright swivel pedestal & iron elevation yoke.
	pedTopY := axleY + 0.68
	sb.timberOak.AddBeveledBox(-0.22, 0.22, axleY, pedTopY-0.14, 0.02, 0.42, 0.015)
	sb.iron.siegeAddTube([3]float64{0, pedTopY - 0.14, 0.22}, [3]float64{0, pedTopY + 0.06, 0.22}, 0.12, 0.10, 10, true, true)
	// Swivel U-yoke.
	for _, sign := range []float64{-1, 1} {
		sb.iron.AddBox(sign*0.13, sign*0.18, pedTopY+0.02, pedTopY+0.26, 0.12, 0.32)
	}

	// Grooved timber slide rail (stock) tilted upward slightly (+8 deg).
	stockPivot := [3]float64{0, pedTopY + 0.20, 0.22}
	elevRad := -8.0 * math.Pi / 180.0
	railBack := siegeRotX([3]float64{0, stockPivot[1], -1.15}, stockPivot, elevRad)
	railFront := siegeRotX([3]float64{0, stockPivot[1], 1.38}, stockPivot, elevRad)
	sb.timberOak.siegeAddBeam(railBack, railFront, 0.26, 0.16)
	// Raised side cheeks forming central bolt groove + iron guide strips.
	for _, sign := range []float64{-1, 1} {
		g0 := siegeRotX([3]float64{sign * 0.10, stockPivot[1] + 0.11, -1.12}, stockPivot, elevRad)
		g1 := siegeRotX([3]float64{sign * 0.10, stockPivot[1] + 0.11, 1.36}, stockPivot, elevRad)
		sb.timberDark.siegeAddBeam(g0, g1, 0.06, 0.07)
		i0 := siegeRotX([3]float64{sign * 0.135, stockPivot[1] + 0.08, -1.10}, stockPivot, elevRad)
		i1 := siegeRotX([3]float64{sign * 0.135, stockPivot[1] + 0.08, 1.35}, stockPivot, elevRad)
		sb.iron.siegeAddBeam(i0, i1, 0.02, 0.04)
	}
	// Rear windlass crank for drawing bowstring.
	sb.iron.siegeAddTube(
		siegeVecAdd(railBack, [3]float64{-0.26, 0.04, 0}),
		siegeVecAdd(railBack, [3]float64{0.26, 0.04, 0}),
		0.032, 0.032, 8, true, true,
	)

	// Twin upright torsion boxes flanking the front of the stock.
	boxZ := 1.05
	boxY := stockPivot[1] + 0.14
	for _, sign := range []float64{-1, 1} {
		bx := sign * 0.44
		// Top & bottom torsion box plates + outer upright stanchion.
		sb.timberOak.AddBeveledBox(bx-0.22, bx+0.22, boxY-0.36, boxY-0.24, boxZ-0.22, boxZ+0.22, 0.012)
		sb.timberOak.AddBeveledBox(bx-0.22, bx+0.22, boxY+0.24, boxY+0.36, boxZ-0.22, boxZ+0.22, 0.012)
		sb.timberDark.AddBox(sign*0.58, sign*0.66, boxY-0.26, boxY+0.26, boxZ-0.18, boxZ+0.18)
		// Vertical twisted hemp torsion skein + bronze top/bottom tension caps.
		sb.rope.siegeAddTube([3]float64{bx, boxY - 0.24, boxZ}, [3]float64{bx, boxY + 0.24, boxZ}, 0.11, 0.11, 10, true, true)
		sb.bronze.siegeAddTube([3]float64{bx, boxY + 0.36, boxZ}, [3]float64{bx, boxY + 0.46, boxZ}, 0.12, 0.10, 10, true, true)
		sb.bronze.siegeAddTube([3]float64{bx, boxY - 0.46, boxZ}, [3]float64{bx, boxY - 0.36, boxZ}, 0.10, 0.12, 10, true, true)
		// Iron corner plates on torsion frame.
		sb.iron.AddBox(bx-0.24, bx+0.24, boxY+0.22, boxY+0.38, boxZ+0.18, boxZ+0.24)
	}
	// Heavy cross-beam tying both torsion boxes together.
	sb.timberDark.AddBox(-0.66, 0.66, boxY-0.36, boxY-0.22, boxZ-0.16, boxZ+0.16)

	// Bow arm sweep & bowstring pullback driven by state.
	var sweepBack, stringPullZ float64
	switch state {
	case SiegeStateArmed:
		sweepBack = 0.62 // Arms flexed strongly backward.
		stringPullZ = -0.68
	case SiegeStateFired:
		sweepBack = 0.08 // Arms snapped forward.
		stringPullZ = 0.92
	default: // resting
		sweepBack = 0.24 // Arms relaxed.
		stringPullZ = 0.68
	}

	armLen := 1.18
	var leftTip, rightTip [3]float64
	for _, sign := range []float64{-1, 1} {
		rootPt := [3]float64{sign * 0.44, boxY, boxZ}
		tipPt := [3]float64{sign * (0.44 + armLen*0.92), boxY + 0.04, boxZ - sweepBack}
		sb.timberOak.siegeAddBeam(rootPt, tipPt, 0.09, 0.11)
		// Iron nock cap at bow tip.
		sb.iron.siegeAddTube(tipPt, siegeVecAdd(tipPt, [3]float64{sign * 0.08, 0, -0.02}), 0.05, 0.03, 8, true, true)
		if sign < 0 {
			leftTip = tipPt
		} else {
			rightTip = tipPt
		}
	}

	// Taut hemp bowstring.
	nockPt := siegeRotX([3]float64{0, stockPivot[1] + 0.14, stringPullZ}, stockPivot, elevRad)
	sb.rope.siegeAddTube(leftTip, nockPt, 0.020, 0.020, 8, true, true)
	sb.rope.siegeAddTube(rightTip, nockPt, 0.020, 0.020, 8, true, true)

	// Iron-tipped siege bolt (loaded in armed state, cleared in fired, spare quiver in resting).
	if state == SiegeStateArmed {
		boltTail := nockPt
		boltHead := siegeRotX([3]float64{0, stockPivot[1] + 0.14, stringPullZ + 2.05}, stockPivot, elevRad)
		boltTip := siegeRotX([3]float64{0, stockPivot[1] + 0.14, stringPullZ + 2.38}, stockPivot, elevRad)
		sb.timberDark.siegeAddTube(boltTail, boltHead, 0.032, 0.032, 8, true, true)
		sb.iron.siegeAddTube(boltHead, boltTip, 0.068, 0.005, 6, true, true)
		// Fletching vanes near bolt tail.
		f0 := siegeVecLerp(boltTail, boltHead, 0.06)
		f1 := siegeVecLerp(boltTail, boltHead, 0.20)
		sb.banner.siegeAddBeam(f0, f1, 0.15, 0.016)
	} else if state == SiegeStateResting {
		// Side ammo quiver box with 3 spare bolts.
		sb.timberDark.AddBeveledBox(0.45, 0.78, 0.0, 0.42, -0.85, -0.25, 0.015)
		for i := 0; i < 3; i++ {
			bx := 0.54 + float64(i)*0.08
			sb.timberOak.siegeAddTube([3]float64{bx, 0.08, -0.55}, [3]float64{bx + 0.04, 0.98, -0.45}, 0.026, 0.026, 6, true, true)
			sb.iron.siegeAddTube([3]float64{bx + 0.04, 0.98, -0.45}, [3]float64{bx + 0.05, 1.16, -0.43}, 0.048, 0.005, 6, true, true)
		}
	}

	// Small unit pennant behind the swivel yoke.
	siegeAddBanner(sb, -0.22, axleY+0.12, -0.32, 1.25, 0.46, 0.28, rng)
}

// --- Preset 6: Mantlet Shield (Mobile Wheeled Defensive Pavise Wall) ---

func siegeBuildMantletShield(sb *siegeBuilders, state string, rng *sceneprop.PropRNG) {
	wheelR := 0.34
	wheelW := 0.12
	axleY := wheelR
	halfW := 1.12
	wallH := 2.15

	// 2 front spoked wheels on timber axle.
	sb.timberDark.siegeAddTube([3]float64{-halfW - 0.12, axleY, 0.18}, [3]float64{halfW + 0.12, axleY, 0.18}, 0.055, 0.055, 10, true, true)
	siegeAddWheel(sb, -halfW-0.02, axleY, 0.18, wheelR, wheelW, 8)
	siegeAddWheel(sb, halfW+0.02, axleY, 0.18, wheelR, wheelW, 8)

	// Shield tilt angle & viewing shutter position driven by state.
	var tiltDeg, shutterOpen float64
	switch state {
	case SiegeStateArmed:
		tiltDeg = 12.0 // Steep assault angle (78 deg from ground).
		shutterOpen = 0.55
	case SiegeStateFired:
		tiltDeg = 22.0 // Planted combat stance with ground spikes + wide open slit.
		shutterOpen = 0.95
	default: // resting
		tiltDeg = 32.0 // Tilted back at rest with shutter closed.
		shutterOpen = 0.0
	}
	tiltRad := tiltDeg * math.Pi / 180.0
	pivot := [3]float64{0, 0.14, 0.32}

	pt := func(x, h, offZ float64) [3]float64 {
		// h runs from 0 (bottom of shield) to wallH (top), tilted backward (-Z) by tiltRad.
		s, c := math.Sin(tiltRad), math.Cos(tiltRad)
		return [3]float64{
			x,
			pivot[1] + h*c + offZ*s,
			pivot[2] - h*s + offZ*c,
		}
	}

	// Vertical oak planks with an archer viewing loophole slit near y = 1.48..1.66.
	const planks = 9
	plankW := (halfW * 2.0) / float64(planks)
	slitY0, slitY1 := 1.44, 1.64
	for i := 0; i < planks; i++ {
		px := -halfW + (float64(i)+0.5)*plankW
		inSlit := math.Abs(px) < 0.52
		if !inSlit {
			sb.timberOak.siegeAddBeam(pt(px, 0, 0), pt(px, wallH, 0), plankW*0.94, 0.10)
		} else {
			// Lower plank below slit & upper plank above slit.
			sb.timberOak.siegeAddBeam(pt(px, 0, 0), pt(px, slitY0, 0), plankW*0.94, 0.10)
			sb.timberOak.siegeAddBeam(pt(px, slitY1, 0), pt(px, wallH, 0), plankW*0.94, 0.10)
		}
	}

	// Horizontal rear crossbars & front forged iron reinforcement bands with iron studs.
	for _, bh := range []float64{0.26, 1.02, 1.38, 1.72, 1.98} {
		sb.timberDark.siegeAddBeam(pt(-halfW+0.04, bh, -0.09), pt(halfW-0.04, bh, -0.09), 0.11, 0.08)
		sb.iron.siegeAddBeam(pt(-halfW-0.02, bh, 0.065), pt(halfW+0.02, bh, 0.065), 0.075, 0.032)
		// Forged iron studs along each front band.
		for s := -4; s <= 4; s++ {
			sx := float64(s) * (halfW * 0.22)
			pStud := pt(sx, bh, 0.085)
			sb.iron.siegeAddEllipsoid(pStud[0], pStud[1], pStud[2], 0.026, 0.026, 0.022, 6, 4)
		}
	}

	// Hinged archer viewing slit shutter.
	shutterHinge := pt(0, slitY1, 0.06)
	shutterDrop := (slitY1 - slitY0 + 0.04)
	shutterAng := shutterOpen * (math.Pi * 0.48)
	shutterEnd := [3]float64{
		0,
		shutterHinge[1] - shutterDrop*math.Cos(shutterAng+tiltRad),
		shutterHinge[2] + shutterDrop*math.Sin(shutterAng+tiltRad),
	}
	sb.iron.siegeAddBeam(
		[3]float64{-0.54, 0.5 * (shutterHinge[1] + shutterEnd[1]), 0.5 * (shutterHinge[2] + shutterEnd[2])},
		[3]float64{0.54, 0.5 * (shutterHinge[1] + shutterEnd[1]), 0.5 * (shutterHinge[2] + shutterEnd[2])},
		shutterDrop, 0.045,
	)

	// Rear prop struts & iron ground shoes.
	strutSpread := 1.15
	if state == SiegeStateResting {
		strutSpread = 0.85
	}
	for _, sign := range []float64{-1, 1} {
		sx := sign * (halfW * 0.72)
		topAnchor := pt(sx, 1.38, -0.10)
		foot := [3]float64{sx, 0.04, topAnchor[2] - strutSpread}
		sb.timberOak.siegeAddBeam(topAnchor, foot, 0.10, 0.10)
		// Horizontal tie from axle to prop foot.
		sb.timberDark.siegeAddBeam([3]float64{sx, axleY, 0.18}, foot, 0.08, 0.08)
		sb.iron.AddBox(sx-0.07, sx+0.07, 0.0, 0.09, foot[2]-0.08, foot[2]+0.08)
	}

	// Front ground spikes deployed in fired state.
	if state == SiegeStateFired {
		for _, sx := range []float64{-0.75, 0.0, 0.75} {
			base := pt(sx, 0.08, 0.06)
			sb.iron.siegeAddTube(base, [3]float64{sx, 0.02, base[2] + 0.36}, 0.036, 0.008, 6, true, true)
		}
	}

	// Heraldic cloth crest draped on upper front face.
	crestTop := pt(0, 1.30, 0.09)
	crestBot := pt(0, 0.42, 0.09)
	sb.banner.siegeAddBeam(crestTop, crestBot, 0.58, 0.028)
	_ = rng
}

// --- Preset 7: Cannon Battery (Bombard Cannon + Oak Carriage + Cannonballs + Powder Barrel) ---

func siegeBuildCannonBattery(sb *siegeBuilders, state string, rng *sceneprop.PropRNG) {
	wheelR := 0.46
	wheelW := 0.14
	axleY := wheelR
	halfAxle := 0.68

	// Recoil offset & barrel elevation driven by state.
	var recoilZ, elevDeg float64
	switch state {
	case SiegeStateArmed:
		recoilZ = 0.0
		elevDeg = 14.0
	case SiegeStateFired:
		recoilZ = -0.34 // Recoiled backward with higher jump angle.
		elevDeg = 18.0
	default: // resting
		recoilZ = -0.06
		elevDeg = 0.0
	}

	// 2 heavy spoked wheels & iron-banded timber axle.
	axleZ := 0.32 + recoilZ
	sb.timberDark.siegeAddTube([3]float64{-halfAxle - 0.16, axleY, axleZ}, [3]float64{halfAxle + 0.16, axleY, axleZ}, 0.075, 0.075, 10, true, true)
	siegeAddWheel(sb, -halfAxle-0.06, axleY, axleZ, wheelR, wheelW, 10)
	siegeAddWheel(sb, halfAxle+0.06, axleY, axleZ, wheelR, wheelW, 10)

	// Stepped oak gun carriage cheeks (classic naval/siege stepped profile).
	cheekY0 := axleY + 0.02
	for _, sign := range []float64{-1, 1} {
		cx := sign * 0.34
		// Base step running full carriage length.
		sb.timberOak.AddBeveledBox(cx-0.08, cx+0.08, cheekY0-0.10, cheekY0+0.14, -1.05+recoilZ, 0.68+recoilZ, 0.012)
		// Middle step.
		sb.timberOak.AddBeveledBox(cx-0.08, cx+0.08, cheekY0+0.14, cheekY0+0.30, -0.62+recoilZ, 0.64+recoilZ, 0.012)
		// Top trunnion step.
		sb.timberOak.AddBeveledBox(cx-0.08, cx+0.08, cheekY0+0.30, cheekY0+0.46, -0.18+recoilZ, 0.60+recoilZ, 0.012)
		// Iron trunnion cap strap & rear drag ring.
		sb.iron.AddBox(cx-0.09, cx+0.09, cheekY0+0.44, cheekY0+0.50, 0.18+recoilZ, 0.42+recoilZ)
	}
	// Transom crossbeams & rear trail block resting on the ground.
	sb.timberDark.AddBox(-0.28, 0.28, cheekY0-0.06, cheekY0+0.10, -0.96+recoilZ, 0.56+recoilZ)
	sb.timberDark.AddBox(-0.42, 0.42, 0.0, cheekY0-0.04, -1.08+recoilZ, -0.82+recoilZ)

	// Elevation wooden quoin wedge under breech (dislodged in fired state).
	quoinZ := -0.44 + recoilZ
	if state == SiegeStateFired {
		quoinZ = -0.78 + recoilZ
	}
	sb.timberDark.AddBeveledBox(-0.14, 0.14, cheekY0+0.10, cheekY0+0.26, quoinZ-0.12, quoinZ+0.12, 0.01)

	// Forged bronze/cast-iron medieval bombard cannon barrel.
	trunnion := [3]float64{0, cheekY0 + 0.44, 0.30 + recoilZ}
	elevRad := -elevDeg * math.Pi / 180.0
	bPt := func(zOff float64) [3]float64 {
		return siegeRotX([3]float64{0, trunnion[1], trunnion[2] + zOff}, trunnion, elevRad)
	}

	// Cascabel breech knob.
	sb.bronze.siegeAddTube(bPt(-1.02), bPt(-0.88), 0.08, 0.14, 10, true, true)
	// Breech chamber (heavier rear section).
	sb.bronze.siegeAddTube(bPt(-0.88), bPt(-0.18), 0.25, 0.23, 14, true, true)
	// Main tapered barrel chase.
	sb.bronze.siegeAddTube(bPt(-0.18), bPt(1.08), 0.23, 0.175, 14, true, true)
	// Flared muzzle astragal & lip ring.
	sb.bronze.siegeAddTube(bPt(1.08), bPt(1.24), 0.175, 0.225, 14, true, true)
	sb.bronze.siegeAddTube(bPt(1.24), bPt(1.30), 0.225, 0.195, 14, true, true)
	// Dark recessed bore interior cap.
	sb.iron.siegeAddTube(bPt(1.26), bPt(1.31), 0.115, 0.115, 12, true, true)
	// Trunnion pins resting on carriage cheeks.
	sb.bronze.siegeAddTube([3]float64{-0.46, trunnion[1], trunnion[2]}, [3]float64{0.46, trunnion[1], trunnion[2]}, 0.068, 0.068, 10, true, true)
	// Forged iron reinforcing hoops along the bombard barrel.
	for _, hz := range []float64{-0.76, -0.30, 0.16, 0.64, 1.04} {
		r := 0.255 - (hz+0.88)*0.032
		sb.iron.siegeAddTube(bPt(hz-0.035), bPt(hz+0.035), r, r, 14, true, true)
	}
	// Wooden muzzle tampion plug when resting.
	if state == SiegeStateResting {
		sb.timberDark.siegeAddTube(bPt(1.28), bPt(1.40), 0.11, 0.13, 10, true, true)
	}

	// Pyramid stack of iron cannonballs on a timber cradle to the right (+X).
	stackX := 1.24
	stackZ := -0.25
	ballR := 0.115
	sb.timberDark.AddBox(stackX-0.40, stackX+0.40, 0.0, 0.08, stackZ-0.40, stackZ+0.40)
	// Layer 1 (3x3 = 9 balls).
	for ix := -1; ix <= 1; ix++ {
		for iz := -1; iz <= 1; iz++ {
			sb.iron.siegeAddEllipsoid(stackX+float64(ix)*ballR*2.02, 0.08+ballR, stackZ+float64(iz)*ballR*2.02, ballR, ballR, ballR, 10, 8)
		}
	}
	// Layer 2 (2x2 = 4 balls).
	layer2Y := 0.08 + ballR + ballR*math.Sqrt(2)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			sb.iron.siegeAddEllipsoid(stackX+sx*ballR*1.01, layer2Y, stackZ+sz*ballR*1.01, ballR, ballR, ballR, 10, 8)
		}
	}
	// Layer 3 (1 apex ball).
	sb.iron.siegeAddEllipsoid(stackX, layer2Y+ballR*math.Sqrt(2), stackZ, ballR, ballR, ballR, 10, 8)

	// Staved oak gunpowder barrel with iron hoops to the left (-X).
	barX := -1.22
	barZ := -0.45
	barH := 0.78
	sb.timberOak.AddLatheAt(barX, barZ, []sceneprop.LatheRing{
		{Y: 0.0, R: 0.24},
		{Y: barH * 0.20, R: 0.285},
		{Y: barH * 0.50, R: 0.305},
		{Y: barH * 0.80, R: 0.285},
		{Y: barH, R: 0.24},
	}, 12, true, true)
	for _, hy := range []float64{0.08, 0.24, 0.54, 0.70} {
		t := math.Abs(hy/barH - 0.5)
		hr := 0.312 - t*0.11
		sb.iron.siegeAddTube([3]float64{barX, hy - 0.02, barZ}, [3]float64{barX, hy + 0.02, barZ}, hr, hr, 12, false, false)
	}

	// Battery unit pennant behind the powder barrel.
	siegeAddBanner(sb, barX-0.18, 0.0, barZ-0.38, 1.75, 0.54, 0.32, rng)
}

// BuildSiegeSceneYAML constructs and validates a ready-to-render NSGo Game version-4
// SceneDoc referencing glbRef, framed with dramatic battlefield lighting and a hero 3/4 camera.
func BuildSiegeSceneYAML(glbRef string, stats SiegeStats) ([]byte, error) {
	w := stats.Bounds.Max[0] - stats.Bounds.Min[0]
	d := stats.Bounds.Max[2] - stats.Bounds.Min[2]
	h := stats.Bounds.Max[1] - stats.Bounds.Min[1]
	cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
	cy := max(0.5, stats.Bounds.Min[1]+h*0.42)
	cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])
	radius := max(1.8, 0.5*math.Sqrt(w*w+d*d+h*h))

	// Hero 3/4 battlefield camera looking toward the front (+Z) of the siege engine.
	camX := cx + radius*1.50
	camY := max(1.6, cy+radius*0.62)
	camZ := cz + radius*1.90
	pitch, yaw := LookAtEuler(camX, camY, camZ, cx, cy, cz)

	fov := float32(45)
	near := float32(0.1)
	far := float32(math.Max(250, radius*30))

	title := "Siege " + stats.Type
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Layers: []sceneformat.LayerDoc{
			{
				Name: "main",
				Objects: []sceneformat.ObjectDoc{
					{
						ID:   "siege_cam",
						Name: "Siege Hero Camera",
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
						ID:     "siege_engine",
						Name:   title,
						Groups: []string{"siege", stats.Type, stats.State, stats.Palette},
						Model:  glbRef,
					},
				},
			},
		},
	}

	moodPreset := "sunset"
	fogStrength := 0.30
	if stats.Palette == SiegePaletteBurnt {
		moodPreset = "dungeon"
		fogStrength = 0.40
	}
	if _, err := scenelighting.ApplyMood(doc, moodPreset, scenelighting.MoodOptions{Intensity: 1.15, Fog: fogStrength}); err != nil {
		return nil, fmt.Errorf("scene: apply siege mood: %w", err)
	}
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate siege scene: %w", err)
	}
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode siege scene: %w", err)
	}
	return encoded, nil
}
