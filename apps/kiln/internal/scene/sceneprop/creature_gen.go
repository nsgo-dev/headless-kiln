package sceneprop

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported procedural stylized game creature archetypes for BuildCreature.
const (
	CreatureTypeQuadruped      = "quadruped"
	CreatureTypeSpider         = "spider"
	CreatureTypeSlime          = "slime"
	CreatureTypeGolem          = "golem"
	CreatureTypeWyvern         = "wyvern"
	CreatureTypeMimic          = "mimic"
	CreatureTypeSkeletonMinion = "skeleton-minion"
	CreatureTypeFloatingEye    = "floating-eye"
)

// Supported elemental/color palettes for BuildCreature.
const (
	CreaturePaletteForest = "forest"
	CreaturePaletteFire   = "fire"
	CreaturePaletteIce    = "ice"
	CreaturePaletteShadow = "shadow"
	CreaturePalettePoison = "poison"
	CreaturePaletteArcane = "arcane"
	CreaturePaletteBone   = "bone"
)

// Default parameters for procedural game creature generation.
const (
	DefaultCreatureType      = CreatureTypeQuadruped
	DefaultCreaturePalette   = CreaturePaletteForest
	DefaultCreatureScale     = 1.0
	DefaultCreatureSpikiness = 0.4
	DefaultCreatureSeed      = int64(1)
)

// CreatureTypes returns all 8 procedural creature archetype names in canonical order.
func CreatureTypes() []string {
	return []string{
		CreatureTypeQuadruped,
		CreatureTypeSpider,
		CreatureTypeSlime,
		CreatureTypeGolem,
		CreatureTypeWyvern,
		CreatureTypeMimic,
		CreatureTypeSkeletonMinion,
		CreatureTypeFloatingEye,
	}
}

// CreaturePalettes returns all 7 elemental creature palette names in canonical order.
func CreaturePalettes() []string {
	return []string{
		CreaturePaletteForest,
		CreaturePaletteFire,
		CreaturePaletteIce,
		CreaturePaletteShadow,
		CreaturePalettePoison,
		CreaturePaletteArcane,
		CreaturePaletteBone,
	}
}

// CreatureSpec configures procedural stylized game creature and monster generation.
// All creatures are ground-aligned (min Y = 0), face +Z, and have bilateral X-symmetry.
type CreatureSpec struct {
	Type      string  `json:"type"`
	Palette   string  `json:"palette,omitempty"`
	Scale     float64 `json:"scale,omitempty"`
	Spikiness float64 `json:"spikiness,omitempty"`
	Seed      int64   `json:"seed,omitempty"`
}

// CreatureHitbox describes a suggested gameplay collision volume in creature-local space.
type CreatureHitbox struct {
	Name   string     `json:"name"`
	Shape  string     `json:"shape"` // "box" or "sphere"
	Center [3]float64 `json:"center"`
	Size   [3]float64 `json:"size,omitempty"`
	Radius float64    `json:"radius,omitempty"`
}

// CreatureSocket describes a suggested attachment or VFX socket point in creature-local space.
type CreatureSocket struct {
	Name     string     `json:"name"`
	Position [3]float64 `json:"position"`
	Forward  [3]float64 `json:"forward"`
}

// CreatureStats summarizes a generated procedural game creature.
type CreatureStats struct {
	Type        string           `json:"type"`
	Palette     string           `json:"palette"`
	Scale       float64          `json:"scale"`
	Spikiness   float64          `json:"spikiness"`
	Seed        int64            `json:"seed"`
	Vertices    int              `json:"vertices"`
	Triangles   int              `json:"triangles"`
	Materials   []string         `json:"materials"`
	Bounds      scenecore4.Box   `json:"bounds"`
	HasTangents bool             `json:"hasTangents"`
	Hitboxes    []CreatureHitbox `json:"hitboxes"`
	Sockets     []CreatureSocket `json:"sockets"`
}

type creatureMaterialSlot struct {
	color        math3d.Vec4
	metallic     float32
	roughness    float32
	transmission float32
	ior          float32
	emissive     math3d.Vec3
}

type creaturePalettePreset struct {
	skin   creatureMaterialSlot
	chitin creatureMaterialSlot
	horn   creatureMaterialSlot
	eye    creatureMaterialSlot
	core   creatureMaterialSlot
	accent creatureMaterialSlot
}

type resolvedCreatureSpec struct {
	creatureType string
	paletteName  string
	scale        float64
	spikiness    float64
	seed         int64
	palette      creaturePalettePreset
}

func creatureColor(hex string) math3d.Vec4 {
	c, err := scenescatter.ParseCurveColor(hex)
	if err != nil {
		return math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}
	}
	return c
}

func creatureEmissive(hex string, strength float32) math3d.Vec3 {
	c := creatureColor(hex)
	return math3d.Vec3{X: c.X * strength, Y: c.Y * strength, Z: c.Z * strength}
}

func resolveCreaturePalettePreset(name string) (creaturePalettePreset, bool) {
	switch name {
	case CreaturePaletteForest:
		return creaturePalettePreset{
			skin:   creatureMaterialSlot{color: creatureColor("#4b6b45"), metallic: 0.02, roughness: 0.76},
			chitin: creatureMaterialSlot{color: creatureColor("#2e442c"), metallic: 0.14, roughness: 0.42},
			horn:   creatureMaterialSlot{color: creatureColor("#cbb992"), metallic: 0.04, roughness: 0.38},
			eye:    creatureMaterialSlot{color: creatureColor("#f2b738"), metallic: 0.05, roughness: 0.12, emissive: creatureEmissive("#f2b738", 1.8)},
			core:   creatureMaterialSlot{color: creatureColor("#4ce67a"), metallic: 0.02, roughness: 0.16, emissive: creatureEmissive("#4ce67a", 2.4)},
			accent: creatureMaterialSlot{color: creatureColor("#5c3034"), metallic: 0.02, roughness: 0.68},
		}, true
	case CreaturePaletteFire:
		return creaturePalettePreset{
			skin:   creatureMaterialSlot{color: creatureColor("#7a2c24"), metallic: 0.04, roughness: 0.70},
			chitin: creatureMaterialSlot{color: creatureColor("#2e2022"), metallic: 0.30, roughness: 0.36},
			horn:   creatureMaterialSlot{color: creatureColor("#3b2824"), metallic: 0.12, roughness: 0.32},
			eye:    creatureMaterialSlot{color: creatureColor("#ffbe2e"), metallic: 0.04, roughness: 0.10, emissive: creatureEmissive("#ffaa1a", 2.4)},
			core:   creatureMaterialSlot{color: creatureColor("#ff521b"), metallic: 0.02, roughness: 0.14, emissive: creatureEmissive("#ff4810", 3.2)},
			accent: creatureMaterialSlot{color: creatureColor("#3d1414"), metallic: 0.02, roughness: 0.64},
		}, true
	case CreaturePaletteIce:
		return creaturePalettePreset{
			skin:   creatureMaterialSlot{color: creatureColor("#7ba7c2"), metallic: 0.06, roughness: 0.48},
			chitin: creatureMaterialSlot{color: creatureColor("#3c6e91"), metallic: 0.24, roughness: 0.22},
			horn:   creatureMaterialSlot{color: creatureColor("#d4f0ff"), metallic: 0.10, roughness: 0.16},
			eye:    creatureMaterialSlot{color: creatureColor("#5ce8ff"), metallic: 0.04, roughness: 0.08, emissive: creatureEmissive("#5ce8ff", 2.2)},
			core:   creatureMaterialSlot{color: creatureColor("#8cf4ff"), metallic: 0.02, roughness: 0.12, emissive: creatureEmissive("#6beeff", 2.8)},
			accent: creatureMaterialSlot{color: creatureColor("#1d3247"), metallic: 0.04, roughness: 0.56},
		}, true
	case CreaturePaletteShadow:
		return creaturePalettePreset{
			skin:   creatureMaterialSlot{color: creatureColor("#2d2638"), metallic: 0.05, roughness: 0.68},
			chitin: creatureMaterialSlot{color: creatureColor("#1b1626"), metallic: 0.36, roughness: 0.28},
			horn:   creatureMaterialSlot{color: creatureColor("#7e728e"), metallic: 0.10, roughness: 0.34},
			eye:    creatureMaterialSlot{color: creatureColor("#d94cff"), metallic: 0.04, roughness: 0.10, emissive: creatureEmissive("#d94cff", 2.4)},
			core:   creatureMaterialSlot{color: creatureColor("#982ef2"), metallic: 0.02, roughness: 0.14, emissive: creatureEmissive("#982ef2", 3.0)},
			accent: creatureMaterialSlot{color: creatureColor("#120e18"), metallic: 0.02, roughness: 0.72},
		}, true
	case CreaturePalettePoison:
		return creaturePalettePreset{
			skin:   creatureMaterialSlot{color: creatureColor("#577533"), metallic: 0.04, roughness: 0.54},
			chitin: creatureMaterialSlot{color: creatureColor("#3f274d"), metallic: 0.22, roughness: 0.30},
			horn:   creatureMaterialSlot{color: creatureColor("#b8b36c"), metallic: 0.04, roughness: 0.36},
			eye:    creatureMaterialSlot{color: creatureColor("#c8ff29"), metallic: 0.04, roughness: 0.10, emissive: creatureEmissive("#b8ff1a", 2.3)},
			core:   creatureMaterialSlot{color: creatureColor("#6aff38"), metallic: 0.02, roughness: 0.14, emissive: creatureEmissive("#52ff24", 2.9)},
			accent: creatureMaterialSlot{color: creatureColor("#522140"), metallic: 0.02, roughness: 0.60},
		}, true
	case CreaturePaletteArcane:
		return creaturePalettePreset{
			skin:   creatureMaterialSlot{color: creatureColor("#3d4a8a"), metallic: 0.10, roughness: 0.52},
			chitin: creatureMaterialSlot{color: creatureColor("#c9a248"), metallic: 0.78, roughness: 0.26},
			horn:   creatureMaterialSlot{color: creatureColor("#dfd8f2"), metallic: 0.12, roughness: 0.28},
			eye:    creatureMaterialSlot{color: creatureColor("#47f0e2"), metallic: 0.05, roughness: 0.08, emissive: creatureEmissive("#47f0e2", 2.4)},
			core:   creatureMaterialSlot{color: creatureColor("#e854ff"), metallic: 0.04, roughness: 0.12, emissive: creatureEmissive("#e854ff", 3.0)},
			accent: creatureMaterialSlot{color: creatureColor("#1e2046"), metallic: 0.06, roughness: 0.58},
		}, true
	case CreaturePaletteBone:
		return creaturePalettePreset{
			skin:   creatureMaterialSlot{color: creatureColor("#d4c9b2"), metallic: 0.02, roughness: 0.72},
			chitin: creatureMaterialSlot{color: creatureColor("#594d42"), metallic: 0.52, roughness: 0.44},
			horn:   creatureMaterialSlot{color: creatureColor("#ede6d5"), metallic: 0.03, roughness: 0.42},
			eye:    creatureMaterialSlot{color: creatureColor("#5ef2d6"), metallic: 0.04, roughness: 0.10, emissive: creatureEmissive("#4ce8cc", 2.1)},
			core:   creatureMaterialSlot{color: creatureColor("#45b6ff"), metallic: 0.02, roughness: 0.14, emissive: creatureEmissive("#3aa8ff", 2.6)},
			accent: creatureMaterialSlot{color: creatureColor("#1c1816"), metallic: 0.02, roughness: 0.82},
		}, true
	default:
		return creaturePalettePreset{}, false
	}
}

func resolveCreatureSpec(spec CreatureSpec) (resolvedCreatureSpec, error) {
	cType := strings.ToLower(strings.TrimSpace(spec.Type))
	if cType == "" {
		cType = DefaultCreatureType
	}
	validType := false
	for _, t := range CreatureTypes() {
		if cType == t {
			validType = true
			break
		}
	}
	if !validType {
		return resolvedCreatureSpec{}, fmt.Errorf("scene: unsupported creature type %q (want one of: %s)", spec.Type, strings.Join(CreatureTypes(), ", "))
	}

	palName := strings.ToLower(strings.TrimSpace(spec.Palette))
	if palName == "" {
		palName = DefaultCreaturePalette
	}
	pal, ok := resolveCreaturePalettePreset(palName)
	if !ok {
		return resolvedCreatureSpec{}, fmt.Errorf("scene: unsupported creature palette %q (want one of: %s)", spec.Palette, strings.Join(CreaturePalettes(), ", "))
	}

	scale := spec.Scale
	if scale == 0 {
		scale = DefaultCreatureScale
	}
	if !IsPositiveFinite(scale) {
		return resolvedCreatureSpec{}, fmt.Errorf("scene: creature scale must be positive, got %v", spec.Scale)
	}

	if math.IsNaN(spec.Spikiness) || math.IsInf(spec.Spikiness, 0) || spec.Spikiness < 0 || spec.Spikiness > 1 {
		return resolvedCreatureSpec{}, fmt.Errorf("scene: creature spikiness must be in [0, 1], got %v", spec.Spikiness)
	}

	return resolvedCreatureSpec{
		creatureType: cType,
		paletteName:  palName,
		scale:        scale,
		spikiness:    spec.Spikiness,
		seed:         spec.Seed,
		palette:      pal,
	}, nil
}

// creatureMeshBuilder extends vehicleMeshBuilder with organic creature primitives
// (tapered limbs, spikes, curved horns, deformed domes, wing membranes, and vertical grounding).
type creatureMeshBuilder struct {
	VehicleMeshBuilder
}

func (b *creatureMeshBuilder) TranslateY(dy float64) {
	if math.Abs(dy) <= 1e-12 {
		return
	}
	fdy := float32(dy)
	for i := range b.Pos {
		b.Pos[i].Y += fdy
	}
}

func (b *creatureMeshBuilder) MinY() float64 {
	m := math.Inf(1)
	for _, p := range b.Pos {
		if float64(p.Y) < m {
			m = float64(p.Y)
		}
	}
	return m
}

func (b *creatureMeshBuilder) addMirroredEllipsoid(center [3]float64, rx, ry, rz float64, latSegs, lonSegs int) {
	b.AddUVSphere(center, rx, ry, rz, latSegs, lonSegs)
	b.AddUVSphere(vMirrorX(center), rx, ry, rz, latSegs, lonSegs)
}

// addTaperedLimb emits a continuous multi-segment organic limb or tentacle with smooth joint caps.
func (b *creatureMeshBuilder) addTaperedLimb(pts [][3]float64, radii []float64, segs int) {
	if len(pts) < 2 || len(pts) != len(radii) {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		b.AddCylinderAxis(pts[i], pts[i+1], radii[i], radii[i+1], segs, i == 0, i == len(pts)-2)
		if i > 0 && radii[i] > 1e-5 {
			b.AddUVSphere(pts[i], radii[i]*1.04, radii[i]*1.04, radii[i]*1.04, 6, max(8, segs))
		}
	}
}

func (b *creatureMeshBuilder) addMirroredTaperedLimb(pts [][3]float64, radii []float64, segs int) {
	b.addTaperedLimb(pts, radii, segs)
	mPts := make([][3]float64, len(pts))
	for i, p := range pts {
		mPts[i] = vMirrorX(p)
	}
	b.addTaperedLimb(mPts, radii, segs)
}

// addSpike emits a crisp tapered horn/fang/claw/spike cone from base to tip.
func (b *creatureMeshBuilder) addSpike(base, tip [3]float64, baseR float64, segs int) {
	if baseR <= 1e-6 || vVecLen(VVecSub(tip, base)) <= 1e-6 {
		return
	}
	b.AddCylinderAxis(base, tip, baseR, 0, max(5, segs), true, false)
}

func (b *creatureMeshBuilder) addMirroredSpike(base, tip [3]float64, baseR float64, segs int) {
	b.addSpike(base, tip, baseR, segs)
	b.addSpike(vMirrorX(base), vMirrorX(tip), baseR, segs)
}

// addCurvedHorn emits a 2-segment curved horn or fang from base through mid to a sharp tip.
func (b *creatureMeshBuilder) addCurvedHorn(base, mid, tip [3]float64, rBase, rMid float64, segs int) {
	s := max(6, segs)
	b.AddCylinderAxis(base, mid, rBase, rMid, s, true, false)
	b.AddCylinderAxis(mid, tip, rMid, 0, s, false, false)
}

func (b *creatureMeshBuilder) addMirroredCurvedHorn(base, mid, tip [3]float64, rBase, rMid float64, segs int) {
	b.addCurvedHorn(base, mid, tip, rBase, rMid, segs)
	b.addCurvedHorn(vMirrorX(base), vMirrorX(mid), vMirrorX(tip), rBase, rMid, segs)
}

// addDeformedDome emits a closed organic ellipsoid deformed by an X-symmetric radial field.
// The deform callback receives unit sphere direction (dx, dy, dz) and returns a positive radius multiplier.
func (b *creatureMeshBuilder) addDeformedDome(center [3]float64, rx, ry, rz float64, latSegs, lonSegs int, deform func(dx, dy, dz float64) float64) {
	if rx <= 1e-9 || ry <= 1e-9 || rz <= 1e-9 || latSegs < 4 || lonSegs < 6 {
		return
	}
	pts := make([][][3]float64, latSegs+1)
	for lat := 0; lat <= latSegs; lat++ {
		phi := -0.5*math.Pi + math.Pi*float64(lat)/float64(latSegs)
		cp, sp := math.Cos(phi), math.Sin(phi)
		pts[lat] = make([][3]float64, lonSegs+1)
		for lon := 0; lon <= lonSegs; lon++ {
			theta := 2.0 * math.Pi * float64(lon) / float64(lonSegs)
			ct, st := math.Cos(theta), math.Sin(theta)
			dx, dy, dz := cp*ct, sp, -cp*st
			scale := 1.0
			if deform != nil {
				// Enforce bilateral X symmetry by passing |dx|.
				scale = deform(math.Abs(dx), dy, dz)
				if scale < 0.15 {
					scale = 0.15
				}
			}
			pts[lat][lon] = [3]float64{
				center[0] + rx*dx*scale,
				center[1] + ry*dy*scale,
				center[2] + rz*dz*scale,
			}
		}
	}

	// Compute smooth outward normals via finite differences on the deformed grid.
	nrms := make([][][3]float64, latSegs+1)
	for lat := 0; lat <= latSegs; lat++ {
		nrms[lat] = make([][3]float64, lonSegs+1)
		for lon := 0; lon <= lonSegs; lon++ {
			if lat == 0 {
				nrms[lat][lon] = [3]float64{0, -1, 0}
				continue
			}
			if lat == latSegs {
				nrms[lat][lon] = [3]float64{0, 1, 0}
				continue
			}
			lonPrev := (lon - 1 + lonSegs) % lonSegs
			lonNext := (lon + 1) % lonSegs
			du := VVecSub(pts[lat][lonNext], pts[lat][lonPrev])
			dv := VVecSub(pts[lat+1][lon], pts[lat-1][lon])
			n := scenescatter.SVecCross(du, dv)
			if scenescatter.CVecDot(n, n) <= 1e-18 {
				n = VVecSub(pts[lat][lon], center)
			}
			if scenescatter.CVecDot(n, VVecSub(pts[lat][lon], center)) < 0 {
				n = PVecScale(n, -1)
			}
			nrms[lat][lon] = scenescatter.CVecNormalize(n)
		}
	}

	for lat := range latSegs {
		v0 := float32(float64(lat) / float64(latSegs))
		v1 := float32(float64(lat+1) / float64(latSegs))
		for lon := range lonSegs {
			u0 := float32(float64(lon) / float64(lonSegs))
			u1 := float32(float64(lon+1) / float64(lonSegs))

			p00, n00 := pts[lat][lon], nrms[lat][lon]
			p10, n10 := pts[lat][lon+1], nrms[lat][lon+1]
			p11, n11 := pts[lat+1][lon+1], nrms[lat+1][lon+1]
			p01, n01 := pts[lat+1][lon], nrms[lat+1][lon]

			if lat == 0 {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos,
					math3d.Vec3{X: float32(p00[0]), Y: float32(p00[1]), Z: float32(p00[2])},
					math3d.Vec3{X: float32(p11[0]), Y: float32(p11[1]), Z: float32(p11[2])},
					math3d.Vec3{X: float32(p01[0]), Y: float32(p01[1]), Z: float32(p01[2])},
				)
				b.Nrm = append(b.Nrm,
					math3d.Vec3{X: float32(n00[0]), Y: float32(n00[1]), Z: float32(n00[2])},
					math3d.Vec3{X: float32(n11[0]), Y: float32(n11[1]), Z: float32(n11[2])},
					math3d.Vec3{X: float32(n01[0]), Y: float32(n01[1]), Z: float32(n01[2])},
				)
				b.Uv = append(b.Uv,
					math3d.Vec2{X: 0.5 * (u0 + u1), Y: v0},
					math3d.Vec2{X: u1, Y: v1},
					math3d.Vec2{X: u0, Y: v1},
				)
				b.Idx = append(b.Idx, base, base+1, base+2)
				continue
			}
			if lat == latSegs-1 {
				base := uint32(len(b.Pos))
				b.Pos = append(b.Pos,
					math3d.Vec3{X: float32(p00[0]), Y: float32(p00[1]), Z: float32(p00[2])},
					math3d.Vec3{X: float32(p10[0]), Y: float32(p10[1]), Z: float32(p10[2])},
					math3d.Vec3{X: float32(p01[0]), Y: float32(p01[1]), Z: float32(p01[2])},
				)
				b.Nrm = append(b.Nrm,
					math3d.Vec3{X: float32(n00[0]), Y: float32(n00[1]), Z: float32(n00[2])},
					math3d.Vec3{X: float32(n10[0]), Y: float32(n10[1]), Z: float32(n10[2])},
					math3d.Vec3{X: float32(n01[0]), Y: float32(n01[1]), Z: float32(n01[2])},
				)
				b.Uv = append(b.Uv,
					math3d.Vec2{X: u0, Y: v0},
					math3d.Vec2{X: u1, Y: v0},
					math3d.Vec2{X: 0.5 * (u0 + u1), Y: v1},
				)
				b.Idx = append(b.Idx, base, base+1, base+2)
				continue
			}

			base := uint32(len(b.Pos))
			b.Pos = append(b.Pos,
				math3d.Vec3{X: float32(p00[0]), Y: float32(p00[1]), Z: float32(p00[2])},
				math3d.Vec3{X: float32(p10[0]), Y: float32(p10[1]), Z: float32(p10[2])},
				math3d.Vec3{X: float32(p11[0]), Y: float32(p11[1]), Z: float32(p11[2])},
				math3d.Vec3{X: float32(p01[0]), Y: float32(p01[1]), Z: float32(p01[2])},
			)
			b.Nrm = append(b.Nrm,
				math3d.Vec3{X: float32(n00[0]), Y: float32(n00[1]), Z: float32(n00[2])},
				math3d.Vec3{X: float32(n10[0]), Y: float32(n10[1]), Z: float32(n10[2])},
				math3d.Vec3{X: float32(n11[0]), Y: float32(n11[1]), Z: float32(n11[2])},
				math3d.Vec3{X: float32(n01[0]), Y: float32(n01[1]), Z: float32(n01[2])},
			)
			b.Uv = append(b.Uv,
				math3d.Vec2{X: u0, Y: v0},
				math3d.Vec2{X: u1, Y: v0},
				math3d.Vec2{X: u1, Y: v1},
				math3d.Vec2{X: u0, Y: v1},
			)
			b.Idx = append(b.Idx, base, base+1, base+2, base, base+2, base+3)
		}
	}
}

// addMembraneQuad emits a thickened double-sided wing membrane quad and its X = 0 mirror.
func (b *creatureMeshBuilder) addMirroredMembraneQuad(p0, p1, p2, p3 [3]float64, thickness float64) {
	emitOne := func(a, c, d, e [3]float64) {
		n := scenescatter.SVecCross(VVecSub(c, a), VVecSub(d, a))
		if scenescatter.CVecDot(n, n) <= 1e-18 {
			return
		}
		n = scenescatter.CVecNormalize(n)
		ht := thickness * 0.5
		offPos := PVecScale(n, ht)
		offNeg := PVecScale(n, -ht)
		a0, c0, d0, e0 := PVecAdd(a, offPos), PVecAdd(c, offPos), PVecAdd(d, offPos), PVecAdd(e, offPos)
		a1, c1, d1, e1 := PVecAdd(a, offNeg), PVecAdd(c, offNeg), PVecAdd(d, offNeg), PVecAdd(e, offNeg)
		b.AddQuad(a0, c0, d0, e0, n)
		b.AddQuad(e1, d1, c1, a1, PVecScale(n, -1))
	}
	emitOne(p0, p1, p2, p3)
	emitOne(vMirrorX(p0), vMirrorX(p1), vMirrorX(p2), vMirrorX(p3))
}

type creatureBuilders struct {
	skin   creatureMeshBuilder
	chitin creatureMeshBuilder
	horn   creatureMeshBuilder
	eye    creatureMeshBuilder
	core   creatureMeshBuilder
	accent creatureMeshBuilder
}

func (cb *creatureBuilders) All() []*creatureMeshBuilder {
	return []*creatureMeshBuilder{&cb.skin, &cb.chitin, &cb.horn, &cb.eye, &cb.core, &cb.accent}
}

// BuildCreature generates a deterministic, ground-aligned (min Y = 0), +Z-facing,
// bilaterally X-symmetric stylized game creature with distinct PBR material slots
// ("skin", "chitin", "horn", "eye", "core", "accent"), clean UVs, unit normals,
// glTF tangents, and suggested gameplay hitboxes and socket points.
func BuildCreature(spec CreatureSpec) (*sceneclothedit1.Scene, CreatureStats, error) {
	norm, err := resolveCreatureSpec(spec)
	if err != nil {
		return nil, CreatureStats{}, err
	}

	rng := NewPropRNG(norm.seed)
	var cb creatureBuilders
	var hitboxes []CreatureHitbox
	var sockets []CreatureSocket

	switch norm.creatureType {
	case CreatureTypeQuadruped:
		hitboxes, sockets = buildCreatureQuadruped(&cb, norm.scale, norm.spikiness, rng)
	case CreatureTypeSpider:
		hitboxes, sockets = buildCreatureSpider(&cb, norm.scale, norm.spikiness, rng)
	case CreatureTypeSlime:
		hitboxes, sockets = buildCreatureSlime(&cb, norm.scale, norm.spikiness, rng)
	case CreatureTypeGolem:
		hitboxes, sockets = buildCreatureGolem(&cb, norm.scale, norm.spikiness, rng)
	case CreatureTypeWyvern:
		hitboxes, sockets = buildCreatureWyvern(&cb, norm.scale, norm.spikiness, rng)
	case CreatureTypeMimic:
		hitboxes, sockets = buildCreatureMimic(&cb, norm.scale, norm.spikiness, rng)
	case CreatureTypeSkeletonMinion:
		hitboxes, sockets = buildCreatureSkeletonMinion(&cb, norm.scale, norm.spikiness, rng)
	case CreatureTypeFloatingEye:
		hitboxes, sockets = buildCreatureFloatingEye(&cb, norm.scale, norm.spikiness, rng)
	}

	// Ground-align every builder so the lowest vertex sits exactly at Y = 0.
	globalMinY := math.Inf(1)
	for _, b := range cb.All() {
		if len(b.Pos) > 0 {
			globalMinY = min(globalMinY, b.MinY())
		}
	}
	if !math.IsInf(globalMinY, 0) && math.Abs(globalMinY) > 1e-9 {
		shiftY := -globalMinY
		for _, b := range cb.All() {
			b.TranslateY(shiftY)
		}
		for i := range hitboxes {
			hitboxes[i].Center[1] += shiftY
		}
		for i := range sockets {
			if sockets[i].Name != "socket_root" {
				sockets[i].Position[1] += shiftY
			}
		}
	}

	// Tailor surface properties to archetype-specific physical materials while keeping palette tint.
	pal := norm.palette
	switch norm.creatureType {
	case CreatureTypeSlime:
		pal.skin.roughness = 0.09
		pal.skin.metallic = 0.02
		pal.skin.transmission = 0.56
		pal.skin.ior = 1.38
	case CreatureTypeGolem:
		pal.skin.roughness = 0.88
		pal.skin.metallic = 0.04
		pal.chitin.roughness = 0.24
		pal.chitin.metallic = 0.32
	case CreatureTypeSpider:
		pal.chitin.roughness = 0.26
		pal.chitin.metallic = 0.18
	case CreatureTypeMimic:
		pal.skin.roughness = 0.78
		pal.skin.metallic = 0.02
		pal.chitin.roughness = 0.34
		pal.chitin.metallic = 0.86
	case CreatureTypeSkeletonMinion:
		pal.skin.roughness = 0.74
		pal.skin.metallic = 0.02
	}

	type slotEntry struct {
		name    string
		builder *creatureMeshBuilder
		mat     creatureMaterialSlot
	}
	slots := []slotEntry{
		{name: "skin", builder: &cb.skin, mat: pal.skin},
		{name: "chitin", builder: &cb.chitin, mat: pal.chitin},
		{name: "horn", builder: &cb.horn, mat: pal.horn},
		{name: "eye", builder: &cb.eye, mat: pal.eye},
		{name: "core", builder: &cb.core, mat: pal.core},
		{name: "accent", builder: &cb.accent, mat: pal.accent},
	}

	var (
		parts       []scenemodel.Part
		matNames    = make(map[uint32]string)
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
			return nil, CreatureStats{}, fmt.Errorf("scene: creature %s %s tangents: %w", norm.creatureType, sl.name, err)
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
			Transmission: sl.mat.transmission,
			IOR:          sl.mat.ior,
			Emissive:     sl.mat.emissive,
			// The wing membranes of a wyvern are two sheets with nothing between their edges.
			DoubleSided: sl.name == "accent" && norm.creatureType == CreatureTypeWyvern,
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
		return nil, CreatureStats{}, fmt.Errorf("scene: creature %q produced no geometry", norm.creatureType)
	}

	nodeName := "creature_" + strings.ReplaceAll(norm.creatureType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, CreatureStats{}, err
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
	stats := CreatureStats{
		Type:        norm.creatureType,
		Palette:     norm.paletteName,
		Scale:       norm.scale,
		Spikiness:   norm.spikiness,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasTangents: hasTangents,
		Hitboxes:    hitboxes,
		Sockets:     sockets,
	}
	return sc, stats, nil
}

// buildCreatureQuadruped builds a wolf/hound/beast silhouette: muscular torso,
// tapered tail, 4 articulated-look legs with clawed paws, arched neck, snouted head,
// pointed ears, glowing eyes, and optional dorsal spikes/horns/plates.
func buildCreatureQuadruped(cb *creatureBuilders, s, spike float64, rng *PropRNG) ([]CreatureHitbox, []CreatureSocket) {
	bodyLen := rng.RangeF(1.05, 1.18) * s
	legH := rng.RangeF(0.62, 0.70) * s
	chestY := legH + 0.14*s
	rumpY := legH + 0.11*s

	// Muscular chest, tapered waist, and rounded haunches.
	cb.skin.AddUVSphere([3]float64{0, chestY, bodyLen * 0.24}, 0.27*s, 0.24*s, 0.32*s, 10, 14)
	cb.skin.AddUVSphere([3]float64{0, chestY - 0.02*s, -0.02 * bodyLen}, 0.21*s, 0.20*s, 0.30*s, 8, 12)
	cb.skin.AddUVSphere([3]float64{0, rumpY, -bodyLen * 0.30}, 0.23*s, 0.21*s, 0.27*s, 10, 14)

	// Chest ruff / shoulder mantle (chitin/armored fur).
	cb.chitin.AddUVSphere([3]float64{0, chestY + 0.04*s, bodyLen * 0.32}, 0.29*s, 0.22*s, 0.20*s, 8, 12)

	// Arched neck leading up and forward (+Z).
	neckBase := [3]float64{0, chestY + 0.10*s, bodyLen * 0.40}
	neckMid := [3]float64{0, chestY + 0.25*s, bodyLen * 0.52}
	headCtr := [3]float64{0, chestY + 0.34*s, bodyLen * 0.62}
	cb.skin.addTaperedLimb([][3]float64{neckBase, neckMid, headCtr}, []float64{0.18 * s, 0.14 * s, 0.13 * s}, 10)

	// Cranium, tapered snout, lower jaw, and nose.
	cb.skin.AddUVSphere(headCtr, 0.16*s, 0.15*s, 0.18*s, 10, 14)
	snoutTip := [3]float64{0, headCtr[1] - 0.03*s, headCtr[2] + 0.30*s}
	cb.skin.AddCylinderAxis(
		[3]float64{0, headCtr[1] - 0.01*s, headCtr[2] + 0.08*s},
		snoutTip,
		0.105*s, 0.055*s, 10, true, true,
	)
	cb.skin.AddCylinderAxis(
		[3]float64{0, headCtr[1] - 0.07*s, headCtr[2] + 0.06*s},
		[3]float64{0, headCtr[1] - 0.08*s, headCtr[2] + 0.26*s},
		0.075*s, 0.042*s, 8, true, true,
	)
	cb.accent.AddUVSphere([3]float64{0, snoutTip[1] + 0.02*s, snoutTip[2] + 0.02*s}, 0.036*s, 0.028*s, 0.030*s, 6, 8)

	// Pointed ears (mirrored) + glowing eyes + twin fangs.
	cb.skin.addMirroredSpike(
		[3]float64{0.095 * s, headCtr[1] + 0.10*s, headCtr[2] - 0.02*s},
		[3]float64{0.155 * s, headCtr[1] + 0.29*s, headCtr[2] - 0.06*s},
		0.055*s, 6,
	)
	cb.eye.addMirroredEllipsoid([3]float64{0.095 * s, headCtr[1] + 0.04*s, headCtr[2] + 0.12*s}, 0.034*s, 0.026*s, 0.030*s, 6, 8)
	cb.horn.addMirroredSpike(
		[3]float64{0.042 * s, headCtr[1] - 0.04*s, headCtr[2] + 0.22*s},
		[3]float64{0.045 * s, headCtr[1] - 0.11*s, headCtr[2] + 0.24*s},
		0.016*s, 5,
	)

	// Front articulated legs (shoulder -> elbow -> wrist -> paw).
	frontX := 0.22 * s
	frontZ := bodyLen * 0.28
	frontPts := [][3]float64{
		{frontX, chestY - 0.02*s, frontZ},
		{frontX + 0.02*s, legH * 0.56, frontZ - 0.05*s},
		{frontX, legH * 0.16, frontZ + 0.03*s},
		{frontX, 0.045 * s, frontZ + 0.06*s},
	}
	cb.skin.addMirroredTaperedLimb(frontPts, []float64{0.105 * s, 0.075 * s, 0.056 * s, 0.050 * s}, 8)

	// Rear articulated legs (hip -> stifle -> hock -> paw).
	rearX := 0.21 * s
	rearZ := -bodyLen * 0.30
	rearPts := [][3]float64{
		{rearX, rumpY - 0.02*s, rearZ},
		{rearX + 0.02*s, legH * 0.58, rearZ + 0.06*s},
		{rearX, legH * 0.26, rearZ - 0.11*s},
		{rearX, 0.045 * s, rearZ - 0.04*s},
	}
	cb.skin.addMirroredTaperedLimb(rearPts, []float64{0.115 * s, 0.080 * s, 0.056 * s, 0.050 * s}, 8)

	// Broad paws + 3 claws per paw (mirrored).
	for _, paw := range [][3]float64{
		{frontX, 0.042 * s, frontZ + 0.09*s},
		{rearX, 0.042 * s, rearZ - 0.01*s},
	} {
		cb.skin.addMirroredEllipsoid(paw, 0.068*s, 0.042*s, 0.095*s, 6, 8)
		for _, cx := range []float64{-0.035 * s, 0, 0.035 * s} {
			cb.horn.addMirroredSpike(
				[3]float64{paw[0] + cx, paw[1] - 0.01*s, paw[2] + 0.07*s},
				[3]float64{paw[0] + cx*1.15, paw[1] - 0.025*s, paw[2] + 0.14*s},
				0.014*s, 5,
			)
		}
	}

	// Tapered curving tail.
	tailLift := rng.RangeF(0.10, 0.24) * s
	tailPts := [][3]float64{
		{0, rumpY + 0.04*s, -bodyLen * 0.48},
		{0, rumpY + 0.08*s + tailLift*0.4, -bodyLen * 0.72},
		{0, rumpY + 0.06*s + tailLift, -bodyLen * 0.96},
		{0, rumpY + 0.14*s + tailLift*1.1, -bodyLen * 1.14},
	}
	cb.skin.addTaperedLimb(tailPts, []float64{0.085 * s, 0.068 * s, 0.048 * s, 0.020 * s}, 8)

	// Spikiness: dorsal spine spikes, brow horns, shoulder armor plates, and tail barb.
	if spike > 0.02 {
		numSpines := 3 + int(math.Round(spike*4))
		for i := range numSpines {
			t := float64(i) / float64(max(1, numSpines-1))
			z := bodyLen*0.34 - t*bodyLen*0.72
			y := chestY + 0.20*s - t*0.04*s
			h := (0.08 + 0.18*spike) * s * (1.0 - 0.35*math.Abs(t-0.3))
			cb.horn.addSpike([3]float64{0, y, z}, [3]float64{0, y + h, z - h*0.45}, (0.032+0.022*spike)*s, 6)
		}
		// Swept brow horns.
		hLen := (0.12 + 0.24*spike) * s
		cb.horn.addMirroredCurvedHorn(
			[3]float64{0.08 * s, headCtr[1] + 0.11*s, headCtr[2] + 0.03*s},
			[3]float64{0.16 * s, headCtr[1] + 0.16*s + hLen*0.4, headCtr[2] - 0.06*s},
			[3]float64{0.20 * s, headCtr[1] + 0.18*s + hLen*0.85, headCtr[2] - 0.16*s - hLen*0.4},
			(0.028+0.018*spike)*s, (0.018+0.010*spike)*s, 6,
		)
		// Armored shoulder plates.
		cb.chitin.addMirroredEllipsoid([3]float64{frontX + 0.05*s, chestY + 0.02*s, frontZ}, (0.07+0.05*spike)*s, (0.11+0.04*spike)*s, (0.14+0.05*spike)*s, 6, 8)
		// Tail barb.
		tip := tailPts[len(tailPts)-1]
		cb.horn.addSpike(tip, [3]float64{0, tip[1] + 0.06*s*spike, tip[2] - (0.08+0.12*spike)*s}, (0.025+0.015*spike)*s, 6)
	}

	hitboxes := []CreatureHitbox{
		{Name: "body", Shape: "box", Center: [3]float64{0, chestY, 0}, Size: [3]float64{0.58 * s, 0.52 * s, bodyLen * 0.95}},
		{Name: "head", Shape: "sphere", Center: headCtr, Radius: 0.22 * s},
	}
	sockets := []CreatureSocket{
		{Name: "socket_root", Position: [3]float64{0, 0, 0}, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_head", Position: headCtr, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_mouth", Position: snoutTip, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_back", Position: [3]float64{0, chestY + 0.24*s, 0}, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_tail", Position: tailPts[len(tailPts)-1], Forward: [3]float64{0, 0, -1}},
	}
	return hitboxes, sockets
}

// buildCreatureSpider builds an arachnid with cephalothorax, bulbous abdomen,
// 8 jointed multi-segment chitin legs, fangs/chelicerae, and a glowing eye cluster.
func buildCreatureSpider(cb *creatureBuilders, s, spike float64, rng *PropRNG) ([]CreatureHitbox, []CreatureSocket) {
	bodyY := rng.RangeF(0.46, 0.54) * s
	abdomenR := rng.RangeF(0.36, 0.42) * s

	// Cephalothorax (front carapace) + pedicel waist + bulbous abdomen (rear).
	cephCtr := [3]float64{0, bodyY, 0.26 * s}
	cb.chitin.AddUVSphere(cephCtr, 0.25*s, 0.18*s, 0.26*s, 10, 14)
	cb.skin.AddCylinderAxis([3]float64{0, bodyY - 0.02*s, 0.04 * s}, [3]float64{0, bodyY, -0.10 * s}, 0.09*s, 0.10*s, 8, true, true)
	abdCtr := [3]float64{0, bodyY + 0.10*s, -0.44 * s}
	cb.skin.AddUVSphere(abdCtr, abdomenR*0.92, abdomenR*0.84, abdomenR*1.12, 12, 16)

	// Chitin dorsal stripes across the abdomen + rear spinnerets.
	for i := range 3 {
		t := float64(i) - 1.0
		cb.chitin.AddUVSphere([3]float64{0, abdCtr[1] + abdomenR*0.52 - math.Abs(t)*0.06*s, abdCtr[2] + t*0.18*s}, abdomenR*0.72, 0.07*s, 0.08*s, 6, 10)
	}
	cb.chitin.addMirroredSpike(
		[3]float64{0.06 * s, abdCtr[1] - 0.04*s, abdCtr[2] - abdomenR*1.02},
		[3]float64{0.09 * s, abdCtr[1] - 0.08*s, abdCtr[2] - abdomenR*1.28},
		0.036*s, 6,
	)

	// Chelicerae (fang bases) + curved sharp fangs + pedipalps.
	cb.chitin.addMirroredEllipsoid([3]float64{0.075 * s, bodyY - 0.06*s, cephCtr[2] + 0.23*s}, 0.055*s, 0.065*s, 0.075*s, 6, 8)
	cb.horn.addMirroredCurvedHorn(
		[3]float64{0.072 * s, bodyY - 0.10*s, cephCtr[2] + 0.28*s},
		[3]float64{0.065 * s, bodyY - 0.18*s, cephCtr[2] + 0.34*s},
		[3]float64{0.032 * s, bodyY - 0.24*s, cephCtr[2] + 0.28*s},
		0.030*s, 0.018*s, 6,
	)
	cb.chitin.addMirroredTaperedLimb([][3]float64{
		{0.14 * s, bodyY - 0.05*s, cephCtr[2] + 0.20*s},
		{0.20 * s, bodyY - 0.02*s, cephCtr[2] + 0.34*s},
		{0.15 * s, bodyY - 0.14*s, cephCtr[2] + 0.42*s},
	}, []float64{0.032 * s, 0.026 * s, 0.016 * s}, 6)

	// Cluster of 6 glowing eyes on front of cephalothorax (2 large primary + 4 secondary).
	cb.eye.addMirroredEllipsoid([3]float64{0.058 * s, bodyY + 0.04*s, cephCtr[2] + 0.24*s}, 0.044*s, 0.044*s, 0.036*s, 8, 10)
	cb.eye.addMirroredEllipsoid([3]float64{0.125 * s, bodyY + 0.065*s, cephCtr[2] + 0.20*s}, 0.028*s, 0.028*s, 0.024*s, 6, 8)
	cb.eye.addMirroredEllipsoid([3]float64{0.095 * s, bodyY + 0.105*s, cephCtr[2] + 0.21*s}, 0.022*s, 0.022*s, 0.020*s, 6, 8)

	// 8 jointed multi-segment chitin legs (4 mirrored pairs).
	legSpecs := []struct {
		rootZ  float64
		reachX float64
		reachZ float64
		kneeY  float64
	}{
		{0.34, 0.86, 0.72, 0.84},
		{0.26, 1.02, 0.28, 0.90},
		{0.16, 1.00, -0.22, 0.88},
		{0.06, 0.84, -0.74, 0.82},
	}
	for _, ls := range legSpecs {
		p0 := [3]float64{0.19 * s, bodyY - 0.03*s, ls.rootZ * s}
		p1 := [3]float64{ls.reachX * 0.56 * s, ls.kneeY * s, (ls.rootZ + (ls.reachZ-ls.rootZ)*0.46) * s}
		p2 := [3]float64{ls.reachX * 0.84 * s, bodyY * 0.78, (ls.rootZ + (ls.reachZ-ls.rootZ)*0.78) * s}
		p3 := [3]float64{ls.reachX * s, 0, ls.reachZ * s}
		cb.chitin.addMirroredTaperedLimb([][3]float64{p0, p1, p2, p3}, []float64{0.052 * s, 0.044 * s, 0.032 * s, 0.012 * s}, 7)
		cb.skin.addMirroredEllipsoid(p1, 0.050*s, 0.050*s, 0.050*s, 6, 8)

		if spike > 0.05 {
			// Spiked knee barbs pointing upward/outward.
			cb.horn.addMirroredSpike(
				p1,
				[3]float64{p1[0] + 0.04*s*spike, p1[1] + (0.08+0.14*spike)*s, p1[2]},
				(0.018+0.014*spike)*s, 5,
			)
		}
	}

	// Spikiness: dorsal abdomen thorns and cephalothorax crown spikes.
	if spike > 0.02 {
		for i := range 3 {
			zOff := (float64(i) - 1.0) * 0.22 * s
			h := (0.09 + 0.18*spike) * s
			cb.horn.addSpike(
				[3]float64{0, abdCtr[1] + abdomenR*0.76, abdCtr[2] + zOff},
				[3]float64{0, abdCtr[1] + abdomenR*0.76 + h, abdCtr[2] + zOff - h*0.35},
				(0.032+0.022*spike)*s, 6,
			)
			cb.horn.addMirroredSpike(
				[3]float64{abdomenR * 0.65, abdCtr[1] + abdomenR*0.42, abdCtr[2] + zOff},
				[3]float64{abdomenR*0.65 + h*0.65, abdCtr[1] + abdomenR*0.42 + h*0.65, abdCtr[2] + zOff - h*0.2},
				(0.026+0.018*spike)*s, 5,
			)
		}
		// Glowing venom core accent on abdomen dorsum.
		cb.core.AddUVSphere([3]float64{0, abdCtr[1] + abdomenR*0.74, abdCtr[2]}, (0.07+0.04*spike)*s, 0.04*s, (0.10+0.04*spike)*s, 6, 10)
	}

	hitboxes := []CreatureHitbox{
		{Name: "cephalothorax", Shape: "sphere", Center: cephCtr, Radius: 0.28 * s},
		{Name: "abdomen", Shape: "sphere", Center: abdCtr, Radius: abdomenR},
		{Name: "legs_envelope", Shape: "box", Center: [3]float64{0, bodyY * 0.85, -0.05 * s}, Size: [3]float64{2.0 * s, bodyY * 1.7, 1.55 * s}},
	}
	sockets := []CreatureSocket{
		{Name: "socket_root", Position: [3]float64{0, 0, 0}, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_head", Position: cephCtr, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_fangs", Position: [3]float64{0, bodyY - 0.14*s, cephCtr[2] + 0.32*s}, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_back", Position: [3]float64{0, abdCtr[1] + abdomenR*0.84, abdCtr[2]}, Forward: [3]float64{0, 0, 1}},
	}
	return hitboxes, sockets
}

// buildCreatureSlime builds an organic metaball-like translucent glossy domed
// gelatinous body with an inner floating glowing core and expressive eyes.
func buildCreatureSlime(cb *creatureBuilders, s, spike float64, rng *PropRNG) ([]CreatureHitbox, []CreatureSocket) {
	rx := rng.RangeF(0.56, 0.64) * s
	ry := rng.RangeF(0.48, 0.56) * s
	rz := rng.RangeF(0.54, 0.62) * s
	rippleAmp := rng.RangeF(0.05, 0.09)
	domeCtr := [3]float64{0, ry * 0.68, 0}

	// Organic flattened-base metaball dome with gentle symmetric gelatinous ripples.
	cb.skin.addDeformedDome(domeCtr, rx, ry, rz, 14, 20, func(ax, dy, dz float64) float64 {
		// Flatten the bottom into a wide puddle-like foot and round the upper dome.
		baseFlare := 1.0
		if dy < 0 {
			baseFlare = 1.0 + 0.24*(-dy) - 0.34*(dy*dy)
		} else {
			baseFlare = 1.0 - 0.10*dy*dy
		}
		ripple := rippleAmp * math.Sin(ax*6.0+dz*3.5) * (1.0 - math.Abs(dy))
		return baseFlare + ripple
	})

	// Secondary symmetric metaball gel lobes along the lower flank for organic silhouette.
	cb.skin.addMirroredEllipsoid([3]float64{rx * 0.68, ry * 0.26, -0.06 * s}, rx*0.36, ry*0.28, rz*0.34, 8, 12)
	cb.skin.AddUVSphere([3]float64{0, ry * 0.24, -rz * 0.62}, rx*0.34, ry*0.24, rz*0.32, 8, 12)

	// Inner floating glowing core + tiny suspended bubbles/crystals visible through translucent gel.
	coreCtr := [3]float64{0, ry * 0.80, -0.02 * s}
	cb.core.AddUVSphere(coreCtr, 0.18*s, 0.16*s, 0.18*s, 10, 12)
	cb.core.addMirroredEllipsoid([3]float64{0.20 * s, ry * 0.56, -0.10 * s}, 0.055*s, 0.055*s, 0.055*s, 6, 8)
	cb.core.AddUVSphere([3]float64{0, ry * 1.12, -0.08 * s}, 0.045*s, 0.045*s, 0.045*s, 6, 8)

	// Expressive eyes on front (+Z) face: glowing sclera/iris + dark pupils.
	eyeY := ry * 0.84
	eyeZ := rz * 0.82
	cb.eye.addMirroredEllipsoid([3]float64{0.17 * s, eyeY, eyeZ}, 0.082*s, 0.095*s, 0.055*s, 8, 10)
	cb.accent.addMirroredEllipsoid([3]float64{0.16 * s, eyeY - 0.005*s, eyeZ + 0.036*s}, 0.042*s, 0.056*s, 0.028*s, 6, 8)

	// Expressive stylized curved smile/mouth indent on front face.
	cb.accent.addTaperedLimb([][3]float64{
		{-0.10 * s, eyeY - 0.14*s, eyeZ + 0.04*s},
		{0, eyeY - 0.17*s, eyeZ + 0.07*s},
		{0.10 * s, eyeY - 0.14*s, eyeZ + 0.04*s},
	}, []float64{0.018 * s, 0.022 * s, 0.018 * s}, 6)

	// Spikiness: crystalline/gelatinous crown spikes erupting symmetrically from the dome.
	if spike > 0.02 {
		hTop := (0.14 + 0.28*spike) * s
		cb.horn.addSpike([3]float64{0, domeCtr[1] + ry*0.76, -0.04 * s}, [3]float64{0, domeCtr[1] + ry*0.76 + hTop, -0.10 * s}, (0.06+0.04*spike)*s, 6)
		cb.horn.addMirroredSpike(
			[3]float64{rx * 0.44, domeCtr[1] + ry*0.54, -0.08 * s},
			[3]float64{rx*0.44 + hTop*0.55, domeCtr[1] + ry*0.54 + hTop*0.78, -0.14 * s},
			(0.05+0.03*spike)*s, 6,
		)
		cb.chitin.addMirroredSpike(
			[3]float64{rx * 0.62, domeCtr[1] + ry*0.18, -0.22 * s},
			[3]float64{rx*0.62 + hTop*0.65, domeCtr[1] + ry*0.18 + hTop*0.45, -0.34 * s},
			(0.045+0.025*spike)*s, 6,
		)
	}

	hitboxes := []CreatureHitbox{
		{Name: "body", Shape: "sphere", Center: domeCtr, Radius: max(rx, ry)},
		{Name: "core", Shape: "sphere", Center: coreCtr, Radius: 0.18 * s},
	}
	sockets := []CreatureSocket{
		{Name: "socket_root", Position: [3]float64{0, 0, 0}, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_core", Position: coreCtr, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_head", Position: [3]float64{0, eyeY, eyeZ}, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_top", Position: [3]float64{0, domeCtr[1] + ry*0.92, 0}, Forward: [3]float64{0, 0, 1}},
	}
	return hitboxes, sockets
}

// buildCreatureGolem builds a hulking broad-shouldered rock/crystal elemental with
// massive forearms, blocky faceted torso, glowing rune core, and stout grounded legs.
func buildCreatureGolem(cb *creatureBuilders, s, spike float64, rng *PropRNG) ([]CreatureHitbox, []CreatureSocket) {
	shoulderW := rng.RangeF(0.62, 0.70) * s
	legH := 0.72 * s

	// Stout grounded stone legs + heavy slab feet.
	legX := 0.25 * s
	cb.skin.AddMirroredBox(legX-0.13*s, legX+0.13*s, 0, 0.14*s, -0.18*s, 0.24*s)
	cb.skin.AddMirroredBox(legX-0.11*s, legX+0.11*s, 0.12*s, legH, -0.12*s, 0.13*s)
	cb.chitin.AddMirroredBox(legX-0.13*s, legX+0.13*s, 0.34*s, 0.50*s, -0.14*s, 0.17*s)

	// Blocky pelvis + massive V-tapered faceted rock torso.
	cb.skin.AddBox(-0.34*s, 0.34*s, legH-0.06*s, legH+0.20*s, -0.20*s, 0.20*s)
	waistY := legH + 0.16*s
	chestTopY := legH + 0.96*s
	torsoSection := func(y, hw, hd float64) [][3]float64 {
		return [][3]float64{
			{-hw * 0.72, y, hd},
			{hw * 0.72, y, hd},
			{hw, y, hd * 0.35},
			{hw * 0.85, y, -hd},
			{-hw * 0.85, y, -hd},
			{-hw, y, hd * 0.35},
		}
	}
	cb.skin.AddLoftClosed([][][3]float64{
		torsoSection(waistY, 0.32*s, 0.21*s),
		torsoSection(waistY+0.36*s, 0.52*s, 0.31*s),
		torsoSection(chestTopY, 0.58*s, 0.30*s),
	}, true, true)

	// Glowing chest rune core + crystalline/armored bezel frame.
	coreCtr := [3]float64{0, waistY + 0.44*s, 0.30 * s}
	cb.core.AddUVSphere(coreCtr, 0.15*s, 0.17*s, 0.08*s, 8, 10)
	cb.chitin.AddMirroredBox(0.14*s, 0.24*s, coreCtr[1]-0.18*s, coreCtr[1]+0.18*s, 0.24*s, 0.34*s)
	cb.chitin.AddBox(-0.22*s, 0.22*s, coreCtr[1]+0.14*s, coreCtr[1]+0.22*s, 0.24*s, 0.34*s)
	cb.chitin.AddBox(-0.22*s, 0.22*s, coreCtr[1]-0.22*s, coreCtr[1]-0.14*s, 0.24*s, 0.34*s)

	// Hunched blocky stone head + brow plate + glowing eyes.
	headCtr := [3]float64{0, chestTopY + 0.14*s, 0.14 * s}
	cb.skin.AddBox(-0.18*s, 0.18*s, chestTopY-0.02*s, chestTopY+0.32*s, -0.04*s, 0.30*s)
	cb.chitin.AddBox(-0.20*s, 0.20*s, chestTopY+0.19*s, chestTopY+0.28*s, 0.08*s, 0.34*s)
	cb.eye.AddMirroredBox(0.045*s, 0.13*s, chestTopY+0.11*s, chestTopY+0.17*s, 0.28*s, 0.33*s)

	// Broad boulder shoulders + thick upper arms + massive oversized rocky forearms & fists.
	shY := chestTopY - 0.10*s
	cb.chitin.addMirroredEllipsoid([3]float64{shoulderW, shY, 0.02 * s}, 0.24*s, 0.22*s, 0.24*s, 8, 10)
	elbowPt := [3]float64{shoulderW + 0.12*s, waistY + 0.18*s, 0.04 * s}
	wristPt := [3]float64{shoulderW + 0.16*s, legH * 0.56, 0.16 * s}
	cb.skin.AddMirroredCylinderAxis([3]float64{shoulderW, shY - 0.06*s, 0.02 * s}, elbowPt, 0.15*s, 0.13*s, 8, true, true)
	cb.skin.AddMirroredCylinderAxis(elbowPt, wristPt, 0.17*s, 0.21*s, 8, true, true)
	// Glowing forearm rune bands + heavy stone fists.
	cb.core.addMirroredEllipsoid([3]float64{shoulderW + 0.14*s, legH * 0.88, 0.11 * s}, 0.18*s, 0.04*s, 0.18*s, 6, 8)
	fistCtr := [3]float64{wristPt[0], wristPt[1] - 0.12*s, wristPt[2] + 0.04*s}
	cb.skin.AddMirroredBox(fistCtr[0]-0.17*s, fistCtr[0]+0.17*s, fistCtr[1]-0.14*s, fistCtr[1]+0.14*s, fistCtr[2]-0.16*s, fistCtr[2]+0.18*s)
	cb.chitin.AddMirroredBox(fistCtr[0]-0.18*s, fistCtr[0]+0.18*s, fistCtr[1]-0.12*s, fistCtr[1]+0.06*s, fistCtr[2]+0.12*s, fistCtr[2]+0.21*s)

	// Spikiness: crystal/rock shards erupting from shoulders, back, crown, and forearms.
	if spike > 0.02 {
		shardH := (0.16 + 0.34*spike) * s
		cb.horn.addMirroredSpike(
			[3]float64{shoulderW + 0.04*s, shY + 0.14*s, -0.02 * s},
			[3]float64{shoulderW + 0.14*s + shardH*0.4, shY + 0.14*s + shardH, -0.10 * s},
			(0.065+0.035*spike)*s, 5,
		)
		cb.core.addMirroredSpike(
			[3]float64{shoulderW - 0.08*s, shY + 0.16*s, -0.08 * s},
			[3]float64{shoulderW - 0.02*s, shY + 0.16*s + shardH*0.82, -0.18 * s},
			(0.045+0.025*spike)*s, 5,
		)
		// Dorsal back crystals.
		cb.horn.addSpike(
			[3]float64{0, chestTopY - 0.06*s, -0.22 * s},
			[3]float64{0, chestTopY + shardH*0.9, -0.36 * s},
			(0.075+0.035*spike)*s, 5,
		)
		// Forearm rock spurs.
		cb.horn.addMirroredSpike(
			[3]float64{elbowPt[0] + 0.10*s, elbowPt[1], elbowPt[2] - 0.08*s},
			[3]float64{elbowPt[0] + 0.22*s + shardH*0.35, elbowPt[1] + 0.06*s, elbowPt[2] - 0.22*s},
			(0.045+0.025*spike)*s, 5,
		)
	}

	hitboxes := []CreatureHitbox{
		{Name: "torso", Shape: "box", Center: [3]float64{0, waistY + 0.40*s, 0}, Size: [3]float64{1.16 * s, 0.88 * s, 0.64 * s}},
		{Name: "head", Shape: "box", Center: headCtr, Size: [3]float64{0.40 * s, 0.36 * s, 0.38 * s}},
	}
	sockets := []CreatureSocket{
		{Name: "socket_root", Position: [3]float64{0, 0, 0}, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_core", Position: coreCtr, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_head", Position: headCtr, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_hand_l", Position: fistCtr, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_hand_r", Position: vMirrorX(fistCtr), Forward: [3]float64{0, 0, 1}},
		{Name: "socket_back", Position: [3]float64{0, waistY + 0.50*s, -0.30 * s}, Forward: [3]float64{0, 0, -1}},
	}
	return hitboxes, sockets
}

// buildCreatureWyvern builds a serpentine winged dragon/drake with swept leathery
// wings, horned head, spiked tail, and taloned hind legs.
func buildCreatureWyvern(cb *creatureBuilders, s, spike float64, rng *PropRNG) ([]CreatureHitbox, []CreatureSocket) {
	wingSpan := rng.RangeF(1.38, 1.56) * s
	bodyY := 0.88 * s

	// Serpentine chest, torso, and long S-curved tail.
	spinePts := [][3]float64{
		{0, bodyY + 0.14*s, 0.42 * s},
		{0, bodyY + 0.04*s, 0.08 * s},
		{0, bodyY - 0.08*s, -0.32 * s},
		{0, bodyY - 0.24*s, -0.78 * s},
		{0, bodyY - 0.18*s, -1.24 * s},
		{0, bodyY - 0.04*s, -1.62 * s},
	}
	spineRad := []float64{0.22 * s, 0.24 * s, 0.19 * s, 0.13 * s, 0.085 * s, 0.032 * s}
	cb.skin.addTaperedLimb(spinePts, spineRad, 10)
	// Ventral armored belly plates along chest.
	cb.chitin.AddUVSphere([3]float64{0, bodyY - 0.04*s, 0.20 * s}, 0.21*s, 0.16*s, 0.34*s, 8, 12)

	// Sinuous neck curving up and forward (+Z) to a fierce horned dragon head.
	neckPts := [][3]float64{
		{0, bodyY + 0.16*s, 0.40 * s},
		{0, bodyY + 0.42*s, 0.62 * s},
		{0, bodyY + 0.66*s, 0.72 * s},
		{0, bodyY + 0.72*s, 0.86 * s},
	}
	cb.skin.addTaperedLimb(neckPts, []float64{0.16 * s, 0.13 * s, 0.11 * s, 0.105 * s}, 9)

	headCtr := neckPts[len(neckPts)-1]
	snoutTip := [3]float64{0, headCtr[1] - 0.03*s, headCtr[2] + 0.38*s}
	cb.skin.AddUVSphere(headCtr, 0.14*s, 0.13*s, 0.17*s, 8, 12)
	cb.skin.AddCylinderAxis([3]float64{0, headCtr[1], headCtr[2] + 0.08*s}, snoutTip, 0.095*s, 0.048*s, 8, true, true)
	cb.skin.AddCylinderAxis([3]float64{0, headCtr[1] - 0.07*s, headCtr[2] + 0.06*s}, [3]float64{0, headCtr[1] - 0.08*s, headCtr[2] + 0.32*s}, 0.070*s, 0.036*s, 8, true, true)

	// Glowing eyes + twin swept-back horns + fangs.
	cb.eye.addMirroredEllipsoid([3]float64{0.085 * s, headCtr[1] + 0.035*s, headCtr[2] + 0.11*s}, 0.032*s, 0.024*s, 0.032*s, 6, 8)
	hornScale := 1.0 + 0.65*spike
	cb.horn.addMirroredCurvedHorn(
		[3]float64{0.08 * s, headCtr[1] + 0.09*s, headCtr[2] - 0.02*s},
		[3]float64{0.17 * s, headCtr[1] + 0.22*s*hornScale, headCtr[2] - 0.18*s*hornScale},
		[3]float64{0.23 * s, headCtr[1] + 0.30*s*hornScale, headCtr[2] - 0.38*s*hornScale},
		0.038*s, 0.022*s, 6,
	)
	cb.horn.addMirroredSpike(
		[3]float64{0.042 * s, headCtr[1] - 0.04*s, headCtr[2] + 0.28*s},
		[3]float64{0.044 * s, headCtr[1] - 0.11*s, headCtr[2] + 0.30*s},
		0.015*s, 5,
	)

	// Swept leathery wings (mirrored): wing arm, wrist claw, 3 finger spars, and thickened membranes.
	wRoot := [3]float64{0.18 * s, bodyY + 0.16*s, 0.28 * s}
	wElbow := [3]float64{wingSpan * 0.38, bodyY + 0.42*s, 0.12 * s}
	wWrist := [3]float64{wingSpan * 0.66, bodyY + 0.72*s, 0.26 * s}
	cb.skin.addMirroredTaperedLimb([][3]float64{wRoot, wElbow, wWrist}, []float64{0.082 * s, 0.062 * s, 0.046 * s}, 8)
	cb.horn.addMirroredSpike(wWrist, [3]float64{wWrist[0] + 0.04*s, wWrist[1] + 0.12*s, wWrist[2] + 0.14*s}, 0.026*s, 5)

	fTip1 := [3]float64{wingSpan, bodyY + 0.86*s, -0.08 * s}
	fTip2 := [3]float64{wingSpan * 0.86, bodyY + 0.48*s, -0.44 * s}
	fTip3 := [3]float64{wingSpan * 0.56, bodyY + 0.18*s, -0.52 * s}
	flankPt := [3]float64{0.18 * s, bodyY - 0.02*s, -0.26 * s}
	for _, tip := range [][3]float64{fTip1, fTip2, fTip3} {
		cb.chitin.AddMirroredCylinderAxis(wWrist, tip, 0.028*s, 0.012*s, 6, true, true)
	}
	// Thickened leathery wing membrane panels.
	cb.accent.addMirroredMembraneQuad(wWrist, fTip1, fTip2, wElbow, 0.022*s)
	cb.accent.addMirroredMembraneQuad(wWrist, fTip2, fTip3, wElbow, 0.022*s)
	cb.accent.addMirroredMembraneQuad(wElbow, fTip3, flankPt, wRoot, 0.022*s)

	// Two muscular hind legs with taloned feet grounded at Y = 0.
	legPts := [][3]float64{
		{0.20 * s, bodyY - 0.04*s, -0.10 * s},
		{0.26 * s, bodyY * 0.56, 0.04 * s},
		{0.24 * s, bodyY * 0.28, -0.16 * s},
		{0.24 * s, 0.045 * s, -0.02 * s},
	}
	cb.skin.addMirroredTaperedLimb(legPts, []float64{0.115 * s, 0.082 * s, 0.058 * s, 0.052 * s}, 8)
	footCtr := [3]float64{0.24 * s, 0.04 * s, 0.02 * s}
	cb.skin.addMirroredEllipsoid(footCtr, 0.075*s, 0.040*s, 0.10*s, 6, 8)
	for _, cx := range []float64{-0.045 * s, 0, 0.045 * s} {
		cb.horn.addMirroredSpike(
			[3]float64{footCtr[0] + cx, footCtr[1], footCtr[2] + 0.08*s},
			[3]float64{footCtr[0] + cx*1.3, footCtr[1] - 0.02*s, footCtr[2] + 0.19*s},
			0.018*s, 5,
		)
	}

	// Tail spade tip + optional dorsal spines & glowing throat core.
	tailTip := spinePts[len(spinePts)-1]
	cb.horn.addSpike(tailTip, [3]float64{0, tailTip[1] + 0.08*s, tailTip[2] - (0.18+0.14*spike)*s}, (0.05+0.03*spike)*s, 5)
	if spike > 0.02 {
		for i := 0; i < len(spinePts)-1; i++ {
			p := spinePts[i]
			h := (0.08 + 0.18*spike) * s * (1.0 - 0.12*float64(i))
			cb.horn.addSpike([3]float64{0, p[1] + spineRad[i]*0.8, p[2]}, [3]float64{0, p[1] + spineRad[i]*0.8 + h, p[2] - h*0.45}, (0.030+0.018*spike)*s, 5)
		}
		cb.core.AddUVSphere([3]float64{0, bodyY + 0.08*s, 0.36 * s}, 0.08*s, 0.08*s, 0.08*s, 6, 8)
	}

	hitboxes := []CreatureHitbox{
		{Name: "body", Shape: "box", Center: [3]float64{0, bodyY, -0.10 * s}, Size: [3]float64{0.58 * s, 0.56 * s, 1.20 * s}},
		{Name: "head", Shape: "sphere", Center: headCtr, Radius: 0.22 * s},
		{Name: "wingspan", Shape: "box", Center: [3]float64{0, bodyY + 0.42*s, -0.10 * s}, Size: [3]float64{wingSpan * 2.0, 0.85 * s, 0.90 * s}},
	}
	sockets := []CreatureSocket{
		{Name: "socket_root", Position: [3]float64{0, 0, 0}, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_head", Position: headCtr, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_mouth", Position: snoutTip, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_back", Position: [3]float64{0, bodyY + 0.28*s, 0.08 * s}, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_tail", Position: tailTip, Forward: [3]float64{0, 0, -1}},
	}
	return hitboxes, sockets
}

// buildCreatureMimic builds a fanged monster treasure chest with hinged toothy jaw,
// curling tongue, glowing interior eyes, and metallic iron bands.
func buildCreatureMimic(cb *creatureBuilders, s, spike float64, rng *PropRNG) ([]CreatureHitbox, []CreatureSocket) {
	halfW := rng.RangeF(0.46, 0.52) * s
	halfD := rng.RangeF(0.32, 0.36) * s
	baseH := 0.44 * s
	lidOpenRad := rng.RangeF(0.68, 0.82) // ~39–47 degrees open

	// Lower chest wooden box (hollow-looking with dark interior recessed floor).
	wallT := 0.06 * s
	cb.skin.AddBox(-halfW, halfW, 0, 0.08*s, -halfD, halfD)
	cb.skin.AddBox(-halfW, halfW, 0.06*s, baseH, -halfD, -halfD+wallT)
	cb.skin.AddBox(-halfW, halfW, 0.06*s, baseH, halfD-wallT, halfD)
	cb.skin.AddBox(-halfW, -halfW+wallT, 0.06*s, baseH, -halfD+wallT, halfD-wallT)
	cb.skin.AddBox(halfW-wallT, halfW, 0.06*s, baseH, -halfD+wallT, halfD-wallT)

	// Dark maw interior + glowing inner throat core.
	cb.accent.AddBox(-halfW+wallT*0.8, halfW-wallT*0.8, 0.08*s, baseH-0.06*s, -halfD+wallT*0.8, halfD-wallT*0.8)
	cb.core.AddUVSphere([3]float64{0, baseH * 0.52, -halfD * 0.30}, halfW*0.38, 0.12*s, 0.12*s, 8, 10)

	// Metallic iron bands and side carry rings on the chest base.
	cb.chitin.AddMirroredBox(halfW-0.08*s, halfW+0.025*s, 0, baseH+0.01*s, -halfD-0.02*s, halfD+0.02*s)
	cb.chitin.AddBox(-halfW-0.02*s, halfW+0.02*s, 0.01*s, 0.07*s, halfD-0.01*s, halfD+0.025*s)
	cb.chitin.AddBox(-halfW-0.02*s, halfW+0.02*s, baseH-0.06*s, baseH+0.01*s, halfD-0.01*s, halfD+0.025*s)
	// Lock plate on front lip.
	cb.chitin.AddBox(-0.075*s, 0.075*s, baseH-0.14*s, baseH+0.02*s, halfD+0.01*s, halfD+0.045*s)

	// Hinged pitched upper lid rotating about (0, baseH, -halfD).
	hingeY := baseH
	hingeZ := -halfD
	cosA, sinA := math.Cos(lidOpenRad), math.Sin(lidOpenRad)
	rotLid := func(x, ly, lz float64) [3]float64 {
		// Local lid coords: ly >= 0 upward, lz >= 0 forward from hinge.
		// Rotating backward/upward around +X: y' = ly*cosA + lz*sinA, z' = -ly*sinA + lz*cosA.
		return [3]float64{
			x,
			hingeY + ly*cosA + lz*sinA,
			hingeZ - ly*sinA + lz*cosA,
		}
	}
	lidAx := [3]float64{1, 0, 0}
	lidAy := [3]float64{0, cosA, -sinA}
	lidAz := [3]float64{0, sinA, cosA}

	// Main arched wooden lid planks + iron bands.
	lidDepth := halfD * 2.0
	lidH := 0.24 * s
	cb.skin.AddOrientedBox(rotLid(0, lidH*0.5, lidDepth*0.5), lidAx, lidAy, lidAz, halfW*2.0, lidH, lidDepth)
	cb.skin.AddOrientedBox(rotLid(0, lidH+0.04*s, lidDepth*0.5), lidAx, lidAy, lidAz, halfW*1.96, 0.08*s, lidDepth*0.72)
	cb.chitin.AddMirroredOrientedBox(rotLid(halfW-0.04*s, lidH*0.52, lidDepth*0.5), lidAx, lidAy, lidAz, 0.09*s, lidH+0.03*s, lidDepth+0.04*s)
	cb.chitin.AddOrientedBox(rotLid(0, lidH*0.52, lidDepth*0.5), lidAx, lidAy, lidAz, 0.08*s, lidH+0.12*s, lidDepth+0.04*s)

	// Rows of sharp conical fangs along both lower lip and upper lid rim.
	const numFrontTeeth = 6
	for i := range numFrontTeeth {
		u := (float64(i)+0.5)/float64(numFrontTeeth)*2.0 - 1.0
		tx := u * (halfW - 0.10*s)
		toothH := (0.095 + 0.045*math.Abs(math.Cos(u*math.Pi)) + 0.03*spike) * s
		// Lower teeth pointing up.
		cb.horn.addSpike([3]float64{tx, baseH - 0.01*s, halfD - 0.03*s}, [3]float64{tx, baseH + toothH, halfD - 0.01*s}, 0.026*s, 5)
		// Upper teeth pointing down from lid rim.
		uBase := rotLid(tx, 0.01*s, lidDepth-0.03*s)
		uTip := rotLid(tx, -toothH, lidDepth-0.01*s)
		cb.horn.addSpike(uBase, uTip, 0.026*s, 5)
	}
	// Side teeth along both jaws (mirrored).
	for _, zFrac := range []float64{0.35, 0.65} {
		lz := lidDepth * zFrac
		wz := -halfD + lz
		th := (0.085 + 0.025*spike) * s
		cb.horn.addMirroredSpike([3]float64{halfW - 0.03*s, baseH - 0.01*s, wz}, [3]float64{halfW - 0.02*s, baseH + th, wz}, 0.024*s, 5)
		cb.horn.addMirroredSpike(rotLid(halfW-0.03*s, 0.01*s, lz), rotLid(halfW-0.02*s, -th, lz), 0.024*s, 5)
	}

	// Long curling fleshy tongue undulating forward out of the open maw (+Z).
	tonguePts := [][3]float64{
		{0, baseH * 0.62, -halfD * 0.15},
		{0, baseH * 0.96, halfD * 0.55},
		{0, baseH * 0.88, halfD * 1.18},
		{0, baseH * 0.52, halfD * 1.62},
		{0, baseH * 0.64, halfD * 1.92},
	}
	cb.accent.addTaperedLimb(tonguePts, []float64{0.11 * s, 0.095 * s, 0.075 * s, 0.052 * s, 0.024 * s}, 8)

	// Glowing interior monster eyes peering out beneath the raised lid.
	eyePos := rotLid(0.16*s, 0.02*s, lidDepth*0.62)
	cb.eye.addMirroredEllipsoid(eyePos, 0.068*s, 0.055*s, 0.055*s, 8, 10)
	cb.eye.AddUVSphere(rotLid(0, 0.03*s, lidDepth*0.72), 0.045*s, 0.042*s, 0.042*s, 6, 8)

	// Spikiness: iron corner studs, dorsal lid spines, and stubby clawed mimic legs.
	if spike > 0.02 {
		sh := (0.08 + 0.16*spike) * s
		for _, frac := range []float64{0.25, 0.55, 0.82} {
			cb.horn.addMirroredSpike(rotLid(halfW-0.04*s, lidH, lidDepth*frac), rotLid(halfW+0.04*s, lidH+sh, lidDepth*frac), (0.024+0.014*spike)*s, 5)
		}
		// Stubby clawed corner legs peeking under the chest.
		for _, sz := range []float64{-halfD * 0.72, halfD * 0.72} {
			cb.horn.addMirroredSpike(
				[3]float64{halfW * 0.92, 0.09 * s, sz},
				[3]float64{halfW*0.92 + (0.08+0.12*spike)*s, 0.01 * s, sz + 0.05*s},
				(0.030+0.015*spike)*s, 5,
			)
		}
	}

	hitboxes := []CreatureHitbox{
		{Name: "chest", Shape: "box", Center: [3]float64{0, baseH * 0.5, 0}, Size: [3]float64{halfW * 2.05, baseH, halfD * 2.05}},
		{Name: "jaw", Shape: "box", Center: [3]float64{0, baseH + 0.26*s, 0.05 * s}, Size: [3]float64{halfW * 2.0, 0.45 * s, halfD * 2.2}},
	}
	sockets := []CreatureSocket{
		{Name: "socket_root", Position: [3]float64{0, 0, 0}, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_mouth", Position: [3]float64{0, baseH * 0.85, halfD * 0.9}, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_lid", Position: rotLid(0, lidH+0.08*s, lidDepth*0.5), Forward: lidAz},
		{Name: "socket_top", Position: rotLid(0, lidH+0.10*s, lidDepth*0.35), Forward: [3]float64{0, 0, 1}},
	}
	return hitboxes, sockets
}

// buildCreatureSkeletonMinion builds a stylized undead warrior with skull, dark
// recessed eye sockets, ribcage, pelvis, and articulated limb bones.
func buildCreatureSkeletonMinion(cb *creatureBuilders, s, spike float64, rng *PropRNG) ([]CreatureHitbox, []CreatureSocket) {
	legH := rng.RangeF(0.76, 0.82) * s
	hipY := legH
	shoulderY := hipY + 0.52*s
	headCtr := [3]float64{0, shoulderY + 0.24*s, 0.03 * s}

	// Stylized skull: rounded cranium, cheekbones, jawbone, teeth, dark sockets, glowing pinpoints.
	cb.skin.AddUVSphere(headCtr, 0.145*s, 0.165*s, 0.155*s, 10, 14)
	cb.skin.AddBox(-0.085*s, 0.085*s, headCtr[1]-0.18*s, headCtr[1]-0.08*s, headCtr[2]-0.04*s, headCtr[2]+0.12*s)
	// Dark recessed eye sockets + tiny glowing undead eye pinpoints + nasal cavity.
	cb.accent.addMirroredEllipsoid([3]float64{0.055 * s, headCtr[1] + 0.01*s, headCtr[2] + 0.125*s}, 0.042*s, 0.044*s, 0.032*s, 6, 8)
	cb.eye.addMirroredEllipsoid([3]float64{0.055 * s, headCtr[1] + 0.01*s, headCtr[2] + 0.148*s}, 0.018*s, 0.018*s, 0.016*s, 6, 8)
	cb.accent.addSpike([3]float64{0, headCtr[1] - 0.06*s, headCtr[2] + 0.145*s}, [3]float64{0, headCtr[1] - 0.01*s, headCtr[2] + 0.155*s}, 0.022*s, 4)
	// Stylized teeth row.
	for i := range 4 {
		tx := (float64(i) - 1.5) * 0.034 * s
		cb.horn.AddBox(tx-0.012*s, tx+0.012*s, headCtr[1]-0.12*s, headCtr[1]-0.08*s, headCtr[2]+0.11*s, headCtr[2]+0.135*s)
	}

	// Vertebral spine column + spectral chest core.
	cb.skin.AddCylinderAxis([3]float64{0, hipY, -0.04 * s}, [3]float64{0, shoulderY + 0.12*s, 0}, 0.036*s, 0.032*s, 8, true, true)
	for i := range 6 {
		vy := hipY + 0.08*s + float64(i)*0.08*s
		cb.skin.AddUVSphere([3]float64{0, vy, -0.035 * s}, 0.046*s, 0.024*s, 0.042*s, 6, 8)
	}
	coreCtr := [3]float64{0, hipY + 0.34*s, 0.02 * s}
	cb.core.AddUVSphere(coreCtr, 0.075*s, 0.095*s, 0.065*s, 8, 10)

	// Sternum + 4 symmetric pairs of curved ribs wrapping around the chest.
	cb.skin.AddBox(-0.032*s, 0.032*s, hipY+0.24*s, shoulderY-0.02*s, 0.10*s, 0.135*s)
	for ri := range 4 {
		ry := hipY + 0.24*s + float64(ri)*0.078*s
		w := (0.145 + 0.025*math.Sin(float64(ri)*0.9)) * s
		ribPts := [][3]float64{
			{0.02 * s, ry, -0.04 * s},
			{w * 0.85, ry, -0.02 * s},
			{w, ry - 0.01*s, 0.06 * s},
			{0.03 * s, ry - 0.02*s, 0.12 * s},
		}
		cb.skin.addMirroredTaperedLimb(ribPts, []float64{0.020 * s, 0.022 * s, 0.020 * s, 0.016 * s}, 6)
	}
	// Clavicles.
	cb.skin.AddMirroredCylinderAxis([3]float64{0.02 * s, shoulderY, 0.08 * s}, [3]float64{0.23 * s, shoulderY + 0.01*s, 0}, 0.022*s, 0.024*s, 6, true, true)

	// Pelvis bone.
	cb.skin.AddBox(-0.14*s, 0.14*s, hipY-0.07*s, hipY+0.05*s, -0.08*s, 0.08*s)
	cb.skin.addMirroredEllipsoid([3]float64{0.13 * s, hipY, 0}, 0.06*s, 0.07*s, 0.08*s, 6, 8)

	// Skeletal arms (humerus -> elbow -> forearm -> skeletal hand).
	armPts := [][3]float64{
		{0.23 * s, shoulderY, 0},
		{0.28 * s, shoulderY - 0.28*s, -0.02 * s},
		{0.30 * s, shoulderY - 0.52*s, 0.10 * s},
	}
	cb.skin.addMirroredTaperedLimb(armPts, []float64{0.036 * s, 0.030 * s, 0.026 * s}, 7)
	cb.skin.addMirroredEllipsoid(armPts[0], 0.048*s, 0.048*s, 0.048*s, 6, 8)
	handPos := armPts[2]
	cb.skin.AddMirroredBox(handPos[0]-0.035*s, handPos[0]+0.035*s, handPos[1]-0.07*s, handPos[1]+0.02*s, handPos[2]-0.025*s, handPos[2]+0.045*s)

	// Skeletal legs (femur -> knee -> tibia -> skeletal feet resting at Y = 0).
	legPts := [][3]float64{
		{0.12 * s, hipY - 0.04*s, 0},
		{0.13 * s, hipY * 0.50, 0.03 * s},
		{0.12 * s, 0.05 * s, -0.01 * s},
	}
	cb.skin.addMirroredTaperedLimb(legPts, []float64{0.042 * s, 0.036 * s, 0.032 * s}, 7)
	cb.skin.addMirroredEllipsoid(legPts[1], 0.046*s, 0.046*s, 0.046*s, 6, 8)
	cb.skin.AddMirroredBox(0.075*s, 0.165*s, 0, 0.055*s, -0.06*s, 0.14*s)

	// Spikiness: ragged armor pauldrons, skull horns, and spinal spikes.
	if spike > 0.02 {
		cb.chitin.addMirroredEllipsoid([3]float64{0.25 * s, shoulderY + 0.04*s, 0}, (0.08+0.05*spike)*s, (0.06+0.03*spike)*s, (0.09+0.04*spike)*s, 6, 8)
		hLen := (0.10 + 0.20*spike) * s
		cb.horn.addMirroredCurvedHorn(
			[3]float64{0.08 * s, headCtr[1] + 0.12*s, headCtr[2] + 0.02*s},
			[3]float64{0.15 * s, headCtr[1] + 0.18*s + hLen*0.4, headCtr[2] - 0.03*s},
			[3]float64{0.18 * s, headCtr[1] + 0.22*s + hLen*0.85, headCtr[2] - 0.10*s},
			(0.024+0.014*spike)*s, (0.015+0.008*spike)*s, 6,
		)
		for i := range 3 {
			sy := hipY + 0.18*s + float64(i)*0.14*s
			cb.horn.addSpike([3]float64{0, sy, -0.06 * s}, [3]float64{0, sy + 0.04*s, -0.06*s - (0.06+0.12*spike)*s}, (0.020+0.012*spike)*s, 5)
		}
	}

	hitboxes := []CreatureHitbox{
		{Name: "torso", Shape: "box", Center: [3]float64{0, hipY + 0.28*s, 0}, Size: [3]float64{0.44 * s, 0.60 * s, 0.30 * s}},
		{Name: "head", Shape: "sphere", Center: headCtr, Radius: 0.17 * s},
	}
	sockets := []CreatureSocket{
		{Name: "socket_root", Position: [3]float64{0, 0, 0}, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_head", Position: headCtr, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_chest", Position: coreCtr, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_hand_l", Position: handPos, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_hand_r", Position: vMirrorX(handPos), Forward: [3]float64{0, 0, 1}},
		{Name: "socket_back", Position: [3]float64{0, hipY + 0.36*s, -0.10 * s}, Forward: [3]float64{0, 0, -1}},
	}
	return hitboxes, sockets
}

// buildCreatureFloatingEye builds a beholder-style central orb with a giant glowing
// iris/pupil, fanged grin, grounding lower tendrils, and radial writhing eyestalks.
func buildCreatureFloatingEye(cb *creatureBuilders, s, spike float64, rng *PropRNG) ([]CreatureHitbox, []CreatureSocket) {
	orbR := rng.RangeF(0.46, 0.52) * s
	orbY := orbR + 0.34*s
	orbCtr := [3]float64{0, orbY, 0}

	// Central organic orb with subtle symmetric cranial ridges.
	cb.skin.addDeformedDome(orbCtr, orbR, orbR*0.96, orbR*0.98, 12, 18, func(ax, dy, dz float64) float64 {
		ridge := 0.04 * math.Cos(ax*8.0) * math.Cos(dy*5.0)
		return 1.0 + ridge
	})

	// Giant central eye (+Z): chitinous eyelid rim, glowing iris, dark slit/round pupil, inner arcane ring.
	eyeCenter := [3]float64{0, orbY + 0.04*s, orbR * 0.78}
	cb.chitin.AddTorus(
		[3]float64{0, eyeCenter[1], orbR * 0.86},
		[3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1},
		orbR*0.44, 0.055*s, 18, 8,
	)
	cb.eye.AddUVSphere(eyeCenter, orbR*0.40, orbR*0.40, orbR*0.24, 10, 14)
	cb.core.AddUVSphere([3]float64{0, eyeCenter[1], eyeCenter[2] + orbR*0.18}, orbR*0.24, orbR*0.24, orbR*0.09, 8, 12)
	cb.accent.AddUVSphere([3]float64{0, eyeCenter[1], eyeCenter[2] + orbR*0.23}, orbR*0.10, orbR*0.17, orbR*0.06, 8, 10)

	// Lower fanged grin/maw beneath the giant eye.
	mawY := orbY - orbR*0.42
	mawZ := orbR * 0.78
	cb.accent.AddUVSphere([3]float64{0, mawY, mawZ - 0.04*s}, orbR*0.40, orbR*0.16, 0.14*s, 8, 10)
	for i := range 5 {
		u := (float64(i) - 2.0) / 2.0
		tx := u * orbR * 0.32
		tz := mawZ + (1.0-u*u)*0.08*s
		th := (0.075 + 0.03*spike) * s
		cb.horn.addSpike([3]float64{tx, mawY + 0.08*s, tz}, [3]float64{tx, mawY + 0.08*s - th, tz + 0.02*s}, 0.022*s, 5)
		cb.horn.addSpike([3]float64{tx, mawY - 0.08*s, tz}, [3]float64{tx, mawY - 0.08*s + th*0.8, tz + 0.02*s}, 0.020*s, 5)
	}

	// 4 lower curling support tendrils whose tips rest at Y = 0 so the orb hovers above ground.
	for _, pair := range []struct {
		X0, Z0, X1, Z1 float64 `json:"-" yaml:"-" xml:"-"`
	}{
		{0.24, 0.18, 0.34, 0.28},
		{0.26, -0.20, 0.38, -0.32},
	} {
		tPts := [][3]float64{
			{pair.X0 * s, orbY - orbR*0.78, pair.Z0 * s},
			{(pair.X0 + 0.10) * s, orbY * 0.42, (pair.Z0 + 0.06) * s},
			{pair.X1 * s, 0.02 * s, pair.Z1 * s},
		}
		cb.skin.addMirroredTaperedLimb(tPts, []float64{0.062 * s, 0.044 * s, 0.022 * s}, 7)
	}

	// Radial writhing eyestalks: 3 symmetric pairs + 1 top-center crown stalk (7 total).
	stalkAngles := []struct {
		angDeg float64
		zBias  float64
		reach  float64
	}{
		{28, 0.12, 0.62},
		{62, -0.04, 0.68},
		{98, -0.18, 0.60},
	}
	for _, sa := range stalkAngles {
		rad := sa.angDeg * math.Pi / 180.0
		sx := math.Sin(rad)
		sy := math.Cos(rad)
		p0 := [3]float64{sx * orbR * 0.85, orbY + sy*orbR*0.82, sa.zBias * s}
		p1 := [3]float64{sx * (orbR + sa.reach*0.48*s), orbY + sy*(orbR+sa.reach*0.58*s), (sa.zBias - 0.08) * s}
		p2 := [3]float64{sx * (orbR + sa.reach*0.86*s), orbY + sy*(orbR+sa.reach*0.82*s) + 0.08*s, (sa.zBias + 0.18) * s}
		cb.skin.addMirroredTaperedLimb([][3]float64{p0, p1, p2}, []float64{0.056 * s, 0.042 * s, 0.036 * s}, 7)
		cb.chitin.addMirroredEllipsoid(p2, 0.072*s, 0.072*s, 0.072*s, 6, 8)
		cb.eye.addMirroredEllipsoid([3]float64{p2[0], p2[1], p2[2] + 0.045*s}, 0.046*s, 0.046*s, 0.040*s, 6, 8)
	}
	// Top-center crown eyestalk.
	c0 := [3]float64{0, orbY + orbR*0.88, -0.04 * s}
	c1 := [3]float64{0, orbY + orbR + 0.30*s, -0.14 * s}
	c2 := [3]float64{0, orbY + orbR + 0.56*s, 0.08 * s}
	cb.skin.addTaperedLimb([][3]float64{c0, c1, c2}, []float64{0.062 * s, 0.046 * s, 0.038 * s}, 7)
	cb.chitin.AddUVSphere(c2, 0.080*s, 0.080*s, 0.080*s, 6, 8)
	cb.eye.AddUVSphere([3]float64{0, c2[1], c2[2] + 0.05*s}, 0.052*s, 0.052*s, 0.044*s, 6, 8)

	// Spikiness: armored chitinous brow ridges and rear carapace thorns.
	if spike > 0.02 {
		sh := (0.10 + 0.22*spike) * s
		cb.horn.addMirroredSpike(
			[3]float64{orbR * 0.72, orbY + 0.06*s, -orbR * 0.35},
			[3]float64{orbR*0.72 + sh*0.75, orbY + 0.06*s + sh*0.3, -orbR*0.35 - sh*0.65},
			(0.042+0.025*spike)*s, 5,
		)
		cb.horn.addSpike(
			[3]float64{0, orbY + 0.08*s, -orbR * 0.90},
			[3]float64{0, orbY + 0.14*s, -orbR*0.90 - sh},
			(0.050+0.028*spike)*s, 5,
		)
		cb.chitin.addMirroredEllipsoid([3]float64{orbR * 0.42, eyeCenter[1] + orbR*0.36, orbR * 0.62}, (0.10+0.04*spike)*s, 0.055*s, 0.09*s, 6, 8)
	}

	hitboxes := []CreatureHitbox{
		{Name: "orb", Shape: "sphere", Center: orbCtr, Radius: orbR * 1.05},
		{Name: "eyestalks", Shape: "box", Center: [3]float64{0, orbY + orbR*0.6, 0}, Size: [3]float64{orbR * 3.8, orbR * 2.2, orbR * 2.2}},
	}
	sockets := []CreatureSocket{
		{Name: "socket_root", Position: [3]float64{0, 0, 0}, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_eye", Position: [3]float64{0, eyeCenter[1], eyeCenter[2] + orbR*0.26}, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_mouth", Position: [3]float64{0, mawY, mawZ + 0.10*s}, Forward: [3]float64{0, 0, 1}},
		{Name: "socket_top", Position: c2, Forward: [3]float64{0, 0, 1}},
	}
	return hitboxes, sockets
}
