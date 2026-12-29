package scenebiome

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

// Supported procedural combat arena layouts for BuildArena.
const (
	ArenaTypeColosseum  = "colosseum"
	ArenaTypeCourtyard  = "courtyard"
	ArenaTypeTempleRing = "temple-ring"
	ArenaTypeSciFiDeck  = "scifi-deck"
	ArenaTypeLavaPit    = "lava-pit"
	ArenaTypeRooftop    = "rooftop"
)

// Default parameters and validation bounds for procedural combat arena generation.
const (
	DefaultArenaType   = ArenaTypeColosseum
	DefaultArenaRadius = 18.0
	MinArenaRadius     = 8.0
	MaxArenaRadius     = 64.0
	DefaultArenaCover  = 0.5
	DefaultArenaSpawns = 4
	MinArenaSpawns     = 2
	MaxArenaSpawns     = 16
	DefaultArenaSeed   = int64(1)
)

// ArenaTypes returns all 6 supported combat arena layouts in canonical order.
func ArenaTypes() []string {
	return []string{
		ArenaTypeColosseum,
		ArenaTypeCourtyard,
		ArenaTypeTempleRing,
		ArenaTypeSciFiDeck,
		ArenaTypeLavaPit,
		ArenaTypeRooftop,
	}
}

// ArenaSpec configures procedural boss-fight and symmetric PvP combat arena generation.
// The main fighting floor rests at Y = 0; foundations, moats, or chasms may extend below Y = 0.
type ArenaSpec struct {
	Type   string   `json:"type,omitempty"`
	Radius float64  `json:"radius,omitempty"`
	Cover  *float64 `json:"cover,omitempty"`
	Spawns int      `json:"spawns,omitempty"`
	Seed   int64    `json:"seed,omitempty"`
}

// ArenaSpawn describes one symmetric player/fighter spawn point on the arena floor.
type ArenaSpawn struct {
	Name     string     `json:"name"`
	Index    int        `json:"index"`
	Team     int        `json:"team"`
	Position [3]float64 `json:"position"`
	Yaw      float64    `json:"yaw"`
}

// ArenaPickupPad describes a symmetric pickup/powerup pad placed in the arena.
type ArenaPickupPad struct {
	Name     string     `json:"name"`
	Kind     string     `json:"kind"`
	Position [3]float64 `json:"position"`
}

// ArenaCover describes a tactical cover obstacle placed symmetrically on the fighting floor.
type ArenaCover struct {
	Kind     string     `json:"kind"`
	Position [3]float64 `json:"position"`
	Radius   float64    `json:"radius"`
	Height   float64    `json:"height"`
	Yaw      float64    `json:"yaw"`
}

// ArenaSocket describes an empty glTF socket node exported inside the arena GLB.
type ArenaSocket struct {
	Name          string     `json:"name"`
	Parent        string     `json:"parent"`
	LocalPosition [3]float64 `json:"localPosition"`
	Rotation      [4]float64 `json:"rotation,omitempty"`
}

// ArenaStats summarizes the generated combat arena layout, gameplay sockets, and mesh stats.
type ArenaStats struct {
	Type           string           `json:"type"`
	Radius         float64          `json:"radius"`
	Cover          float64          `json:"cover"`
	Seed           int64            `json:"seed"`
	PlayableRadius float64          `json:"playableRadius"`
	Spawns         []ArenaSpawn     `json:"spawns"`
	BossPosition   [3]float64       `json:"bossPosition"`
	PickupPads     []ArenaPickupPad `json:"pickupPads"`
	CoverPositions []ArenaCover     `json:"coverPositions"`
	Sockets        []ArenaSocket    `json:"sockets"`
	Materials      []string         `json:"materials"`
	Vertices       int              `json:"vertices"`
	Triangles      int              `json:"triangles"`
	Bounds         scenecore4.Box   `json:"bounds"`
	HasUVs         bool             `json:"hasUVs"`
	HasTangents    bool             `json:"hasTangents"`
}

type resolvedArenaSpec struct {
	arenaType string
	radius    float64
	cover     float64
	spawns    int
	seed      int64
}

func resolveArenaSpec(spec ArenaSpec) (resolvedArenaSpec, error) {
	arenaType := strings.ToLower(strings.TrimSpace(spec.Type))
	if arenaType == "" {
		arenaType = DefaultArenaType
	}
	validType := false
	for _, t := range ArenaTypes() {
		if arenaType == t {
			validType = true
			break
		}
	}
	if !validType {
		return resolvedArenaSpec{}, fmt.Errorf("scene: unsupported arena type %q (want one of: %s)", spec.Type, strings.Join(ArenaTypes(), ", "))
	}

	radius := spec.Radius
	if radius == 0 {
		radius = DefaultArenaRadius
	}
	if !sceneprop.IsPositiveFinite(radius) || radius < MinArenaRadius || radius > MaxArenaRadius {
		return resolvedArenaSpec{}, fmt.Errorf("scene: arena radius must be between %.0f and %.0f metres, got %v", MinArenaRadius, MaxArenaRadius, spec.Radius)
	}

	cover := DefaultArenaCover
	if spec.Cover != nil {
		cover = *spec.Cover
	}
	if math.IsNaN(cover) || math.IsInf(cover, 0) || cover < 0 || cover > 1 {
		return resolvedArenaSpec{}, fmt.Errorf("scene: arena cover must be between 0 and 1, got %v", cover)
	}

	spawns := spec.Spawns
	if spawns == 0 {
		spawns = DefaultArenaSpawns
	}
	if spawns < MinArenaSpawns || spawns > MaxArenaSpawns {
		return resolvedArenaSpec{}, fmt.Errorf("scene: arena spawns must be between %d and %d, got %d", MinArenaSpawns, MaxArenaSpawns, spec.Spawns)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultArenaSeed
	}

	return resolvedArenaSpec{
		arenaType: arenaType,
		radius:    radius,
		cover:     cover,
		spawns:    spawns,
		seed:      seed,
	}, nil
}

// arenaMeshBuilder extends campMeshBuilder with architectural rings, arcs, ramps, rotated boxes, and faceted boulders.
type arenaMeshBuilder struct {
	sceneobject.CampMeshBuilder
}

func (b *arenaMeshBuilder) addDisc(cx, cz, yBot, yTop, radius float64, segs int) {
	if segs < 3 || radius <= 1e-6 || yTop <= yBot {
		return
	}
	rings := []sceneprop.LatheRing{
		{Y: yBot, R: radius},
		{Y: yTop, R: radius},
	}
	b.AddLatheAt(cx, cz, rings, segs, true, true)
}

func (b *arenaMeshBuilder) AddQuad(p0, p1, p2, p3, n [3]float64) {
	b.AddTri(p0, p1, p2, n)
	b.AddTri(p0, p2, p3, n)
}

// addArcRing emits a solid annular arc prism spanning [angStart, angEnd] from rInner to rOuter and yBot to yTop.
func (b *arenaMeshBuilder) addArcRing(cx, cz, yBot, yTop, rInner, rOuter, angStart, angEnd float64, segs int, capEnds bool) {
	if segs < 1 || rOuter <= rInner+1e-6 || yTop <= yBot {
		return
	}
	span := angEnd - angStart
	if math.Abs(span) <= 1e-6 {
		return
	}
	up := [3]float64{0, 1, 0}
	down := [3]float64{0, -1, 0}
	for i := 0; i < segs; i++ {
		a0 := angStart + span*float64(i)/float64(segs)
		a1 := angStart + span*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		in0B := [3]float64{cx + rInner*c0, yBot, cz + rInner*s0}
		in1B := [3]float64{cx + rInner*c1, yBot, cz + rInner*s1}
		out0B := [3]float64{cx + rOuter*c0, yBot, cz + rOuter*s0}
		out1B := [3]float64{cx + rOuter*c1, yBot, cz + rOuter*s1}

		in0T := [3]float64{cx + rInner*c0, yTop, cz + rInner*s0}
		in1T := [3]float64{cx + rInner*c1, yTop, cz + rInner*s1}
		out0T := [3]float64{cx + rOuter*c0, yTop, cz + rOuter*s0}
		out1T := [3]float64{cx + rOuter*c1, yTop, cz + rOuter*s1}

		// Top face (+Y)
		b.AddQuad(in0T, in1T, out1T, out0T, up)
		// Bottom face (-Y)
		b.AddQuad(out0B, out1B, in1B, in0B, down)

		// Outer cylindrical face
		am := 0.5 * (a0 + a1)
		nOut := [3]float64{math.Cos(am), 0, math.Sin(am)}
		b.AddQuad(out0B, out0T, out1T, out1B, nOut)

		// Inner cylindrical face
		nIn := [3]float64{-math.Cos(am), 0, -math.Sin(am)}
		b.AddQuad(in1B, in1T, in0T, in0B, nIn)

		if capEnds && i == 0 {
			nStart := [3]float64{math.Sin(a0), 0, -math.Cos(a0)}
			b.AddQuad(in0B, in0T, out0T, out0B, nStart)
		}
		if capEnds && i == segs-1 {
			nEnd := [3]float64{-math.Sin(a1), 0, math.Cos(a1)}
			b.AddQuad(out1B, out1T, in1T, in1B, nEnd)
		}
	}
}

func (b *arenaMeshBuilder) AddRing(cx, cz, yBot, yTop, rInner, rOuter float64, segs int) {
	b.addArcRing(cx, cz, yBot, yTop, rInner, rOuter, 0, 2*math.Pi, segs, false)
}

func (b *arenaMeshBuilder) AddRotatedBox(cx, yBot, cz, sx, sy, sz, yaw float64) {
	cy, syw := math.Cos(yaw), math.Sin(yaw)
	ax := [3]float64{cy, 0, -syw}
	ay := [3]float64{0, 1, 0}
	az := [3]float64{syw, 0, cy}
	b.AddOrientedBox([3]float64{cx, yBot + sy*0.5, cz}, ax, ay, az, sx, sy, sz)
}

// addRamp emits a solid wedge ramp ascending from yBot at local -Z to yTop at local +Z, rotated by yaw around Y.
func (b *arenaMeshBuilder) addRamp(cx, cz, yBot, yTop, width, length, yaw float64) {
	hw := width * 0.5
	hl := length * 0.5
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	xform := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			cx + lx*cy + lz*sy,
			ly,
			cz - lx*sy + lz*cy,
		}
	}
	rotN := func(nx, ny, nz float64) [3]float64 {
		n, _ := sceneobject.CampNorm([3]float64{nx*cy + nz*sy, ny, -nx*sy + nz*cy})
		return n
	}

	bl := xform(-hw, yBot, -hl)
	br := xform(hw, yBot, -hl)
	fl := xform(-hw, yBot, hl)
	fr := xform(hw, yBot, hl)
	tl := xform(-hw, yTop, hl)
	tr := xform(hw, yTop, hl)

	// Bottom (-Y)
	b.AddQuad(bl, fl, fr, br, [3]float64{0, -1, 0})
	// High back wall (+Z)
	b.AddQuad(fl, tl, tr, fr, rotN(0, 0, 1))
	// Sloped walking surface
	slopeN := rotN(0, length, -(yTop - yBot))
	b.AddQuad(bl, br, tr, tl, slopeN)
	// Left & right triangular side walls
	b.AddTri(bl, tl, fl, rotN(-1, 0, 0))
	b.AddTri(br, fr, tr, rotN(1, 0, 0))
}

// addBoulder emits a faceted rock/obsidian cover boulder resting flush on yBot.
func (b *arenaMeshBuilder) AddBoulder(cx, yBot, cz, rx, ry, rz float64, rng *sceneprop.PropRNG) {
	const (
		stacks = 4
		slices = 7
	)
	pts := make([][][3]float64, stacks+1)
	for st := 0; st <= stacks; st++ {
		v := float64(st) / float64(stacks)
		phi := v * math.Pi
		sinP := math.Sin(phi)
		cosP := math.Cos(phi)
		ring := make([][3]float64, slices)
		for sl := 0; sl < slices; sl++ {
			theta := float64(sl) / float64(slices) * 2 * math.Pi
			jitter := 1.0
			if st > 0 && st < stacks {
				jitter = 0.82 + 0.34*rng.Float64()
			}
			px := cx + rx*sinP*math.Cos(theta)*jitter
			pz := cz + rz*sinP*math.Sin(theta)*jitter
			// Flatten bottom half slightly so the boulder sits firmly on the ground.
			rawY := -cosP
			if rawY < -0.55 {
				rawY = -0.55 + (rawY+0.55)*0.25
			}
			py := yBot + (rawY+0.70)/1.70*ry*jitter
			if st == 0 {
				py = yBot
			}
			ring[sl] = [3]float64{px, py, pz}
		}
		pts[st] = ring
	}
	for st := 0; st < stacks; st++ {
		for sl := 0; sl < slices; sl++ {
			slNext := (sl + 1) % slices
			p00 := pts[st][sl]
			p01 := pts[st][slNext]
			p10 := pts[st+1][sl]
			p11 := pts[st+1][slNext]
			if st > 0 {
				n1, _ := sceneobject.CampNorm(sceneobject.CampCross(
					[3]float64{p01[0] - p00[0], p01[1] - p00[1], p01[2] - p00[2]},
					[3]float64{p10[0] - p00[0], p10[1] - p00[1], p10[2] - p00[2]},
				))
				b.AddTri(p00, p01, p10, n1)
			}
			if st < stacks-1 {
				n2, _ := sceneobject.CampNorm(sceneobject.CampCross(
					[3]float64{p01[0] - p10[0], p01[1] - p10[1], p01[2] - p10[2]},
					[3]float64{p11[0] - p10[0], p11[1] - p10[1], p11[2] - p10[2]},
				))
				b.AddTri(p10, p01, p11, n2)
			}
		}
	}
}

type arenaBuilders struct {
	floor  arenaMeshBuilder
	wall   arenaMeshBuilder
	trim   arenaMeshBuilder
	cover  arenaMeshBuilder
	metal  arenaMeshBuilder
	accent arenaMeshBuilder
	hazard arenaMeshBuilder
	water  arenaMeshBuilder
}

type arenaPalette struct {
	floor  sceneobject.FurnitureMatDef
	wall   sceneobject.FurnitureMatDef
	trim   sceneobject.FurnitureMatDef
	cover  sceneobject.FurnitureMatDef
	metal  sceneobject.FurnitureMatDef
	accent sceneobject.FurnitureMatDef
	hazard sceneobject.FurnitureMatDef
	water  sceneobject.FurnitureMatDef
}

func resolveArenaPalette(arenaType string) arenaPalette {
	switch arenaType {
	case ArenaTypeColosseum:
		return arenaPalette{
			floor:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#c9a876"), Roughness: 0.92, Metallic: 0.0},
			wall:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#b8a68e"), Roughness: 0.86, Metallic: 0.0},
			trim:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#8a7760"), Roughness: 0.80, Metallic: 0.05},
			cover:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#c2b39c"), Roughness: 0.84, Metallic: 0.0},
			metal:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#383a3e"), Roughness: 0.42, Metallic: 0.86},
			accent: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#8c2424"), Roughness: 0.85, Metallic: 0.0},
			hazard: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#f2a83b"), Roughness: 0.35, Metallic: 0.1, Emissive: sceneobject.FurnEmissive("#ff9428", 2.0)},
			water:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#204a5a"), Roughness: 0.14, Metallic: 0.1},
		}
	case ArenaTypeCourtyard:
		return arenaPalette{
			floor:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#7a7d80"), Roughness: 0.88, Metallic: 0.0},
			wall:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#666a70"), Roughness: 0.86, Metallic: 0.0},
			trim:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#4d5056"), Roughness: 0.82, Metallic: 0.05},
			cover:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#84888d"), Roughness: 0.85, Metallic: 0.0},
			metal:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#3a3e44"), Roughness: 0.40, Metallic: 0.85},
			accent: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#2e4d7b"), Roughness: 0.84, Metallic: 0.0},
			hazard: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#e8b84b"), Roughness: 0.36, Metallic: 0.25, Emissive: sceneobject.FurnEmissive("#f0b238", 1.6)},
			water:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#1d5a6e"), Roughness: 0.12, Metallic: 0.08},
		}
	case ArenaTypeTempleRing:
		return arenaPalette{
			floor:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#8f897e"), Roughness: 0.84, Metallic: 0.0},
			wall:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#736e66"), Roughness: 0.88, Metallic: 0.0},
			trim:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#a68548"), Roughness: 0.42, Metallic: 0.72},
			cover:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#9b9487"), Roughness: 0.84, Metallic: 0.0},
			metal:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#5c4a32"), Roughness: 0.38, Metallic: 0.82},
			accent: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#2d5a4e"), Roughness: 0.78, Metallic: 0.10},
			hazard: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#ff7b24"), Roughness: 0.28, Metallic: 0.0, Emissive: sceneobject.FurnEmissive("#ff781c", 3.0)},
			water:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#14262e"), Roughness: 0.15, Metallic: 0.10},
		}
	case ArenaTypeSciFiDeck:
		return arenaPalette{
			floor:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#2d333d"), Roughness: 0.48, Metallic: 0.68},
			wall:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#3c4452"), Roughness: 0.44, Metallic: 0.76},
			trim:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#1c2028"), Roughness: 0.52, Metallic: 0.82},
			cover:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#26b8e6"), Roughness: 0.18, Metallic: 0.15, Emissive: sceneobject.FurnEmissive("#24c8ff", 2.4)},
			metal:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#647082"), Roughness: 0.32, Metallic: 0.90},
			accent: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#e89a24"), Roughness: 0.40, Metallic: 0.30, Emissive: sceneobject.FurnEmissive("#ff9818", 1.8)},
			hazard: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#24d4ff"), Roughness: 0.20, Metallic: 0.10, Emissive: sceneobject.FurnEmissive("#20d8ff", 2.8)},
			water:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#143448"), Roughness: 0.12, Metallic: 0.20},
		}
	case ArenaTypeLavaPit:
		return arenaPalette{
			floor:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#302c2b"), Roughness: 0.92, Metallic: 0.04},
			wall:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#262221"), Roughness: 0.94, Metallic: 0.02},
			trim:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#4a3b34"), Roughness: 0.86, Metallic: 0.05},
			cover:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#1b191d"), Roughness: 0.34, Metallic: 0.18},
			metal:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#3d3532"), Roughness: 0.48, Metallic: 0.78},
			accent: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#6e2e1d"), Roughness: 0.82, Metallic: 0.05},
			hazard: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#ff4e0d"), Roughness: 0.22, Metallic: 0.0, Emissive: sceneobject.FurnEmissive("#ff4808", 3.6)},
			water:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#ff5c14"), Roughness: 0.20, Metallic: 0.0, Emissive: sceneobject.FurnEmissive("#ff5410", 3.2)},
		}
	default: // rooftop
		return arenaPalette{
			floor:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#5b5e63"), Roughness: 0.88, Metallic: 0.0},
			wall:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#6f737a"), Roughness: 0.85, Metallic: 0.0},
			trim:   sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#d8dce2"), Roughness: 0.72, Metallic: 0.0},
			cover:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#7c858e"), Roughness: 0.46, Metallic: 0.68},
			metal:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#383d44"), Roughness: 0.38, Metallic: 0.86},
			accent: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#d6a324"), Roughness: 0.65, Metallic: 0.05},
			hazard: sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#e8382c"), Roughness: 0.32, Metallic: 0.10, Emissive: sceneobject.FurnEmissive("#ff3428", 2.2)},
			water:  sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#284654"), Roughness: 0.14, Metallic: 0.10},
		}
	}
}

// ArenaYawQuat is the glTF rotation turning a marker's +Z forward by yaw radians about +Y, so yaw = atan2(dx, dz) faces it along (dx, dz).
func ArenaYawQuat(yaw float64) [4]float64 {
	half := yaw * 0.5
	return [4]float64{0, roundArenaCoord(math.Sin(half)), 0, roundArenaCoord(math.Cos(half))}
}

func roundArenaCoord(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return 0
	}
	return r
}

// buildSymmetricSpawns generates N rotationally symmetric spawn points on a circle of radius spawnR at y = 0.
func buildSymmetricSpawns(n int, spawnR, baseAngle float64) []ArenaSpawn {
	spawns := make([]ArenaSpawn, n)
	for i := 0; i < n; i++ {
		ang := baseAngle + float64(i)*2*math.Pi/float64(n)
		x := roundArenaCoord(spawnR * math.Cos(ang))
		z := roundArenaCoord(spawnR * math.Sin(ang))
		yaw := roundArenaCoord(math.Atan2(-x, -z))
		spawns[i] = ArenaSpawn{
			Name:     fmt.Sprintf("socket_spawn_%02d", i),
			Index:    i,
			Team:     i % 2,
			Position: [3]float64{x, 0, z},
			Yaw:      yaw,
		}
	}
	return spawns
}

// ArenaPickupKinds are the pickup kinds arenas and `kiln spawns` cycle through, in order.
var ArenaPickupKinds = []string{"health", "ammo", "armor", "powerup"}

// buildSymmetricPickups generates count rotationally symmetric pickup pads on a circle of radius pickupR at y = 0.
func buildSymmetricPickups(count int, pickupR, baseAngle float64) []ArenaPickupPad {
	kinds := ArenaPickupKinds
	pads := make([]ArenaPickupPad, count)
	for i := 0; i < count; i++ {
		ang := baseAngle + float64(i)*2*math.Pi/float64(count)
		x := roundArenaCoord(pickupR * math.Cos(ang))
		z := roundArenaCoord(pickupR * math.Sin(ang))
		pads[i] = ArenaPickupPad{
			Name:     fmt.Sprintf("socket_pickup_%02d", i),
			Kind:     kinds[i%len(kinds)],
			Position: [3]float64{x, 0, z},
		}
	}
	return pads
}

// addSpawnAndPickupPads emits inlaid floor pads for every spawn point and pickup location.
func addSpawnAndPickupPads(ab *arenaBuilders, spawns []ArenaSpawn, pickups []ArenaPickupPad) {
	for _, sp := range spawns {
		ab.trim.AddRing(sp.Position[0], sp.Position[2], 0.0, 0.04, 0.72, 0.96, 12)
		ab.accent.addDisc(sp.Position[0], sp.Position[2], 0.0, 0.025, 0.72, 12)
	}
	for _, pk := range pickups {
		ab.metal.addDisc(pk.Position[0], pk.Position[2], 0.0, 0.06, 0.68, 8)
		ab.hazard.AddRing(pk.Position[0], pk.Position[2], 0.04, 0.09, 0.42, 0.62, 8)
	}
}

// BuildArena generates a deterministic, ground-aligned (Y = 0 fighting floor) procedural combat
// arena with symmetric spawn points, tactical cover scaling with Cover [0..1], pickup pads,
// boss/objective center pad, multi-material PBR geometry, UVs, unit normals, glTF tangents,
// and glTF empty socket nodes.
func BuildArena(spec ArenaSpec) (*sceneclothedit1.Scene, ArenaStats, error) {
	norm, err := resolveArenaSpec(spec)
	if err != nil {
		return nil, ArenaStats{}, err
	}

	rng := sceneprop.NewPropRNG(norm.seed)
	var ab arenaBuilders

	var (
		playableRadius float64
		bossPos        [3]float64
		spawns         []ArenaSpawn
		pickups        []ArenaPickupPad
		covers         []ArenaCover
	)

	switch norm.arenaType {
	case ArenaTypeColosseum:
		playableRadius, bossPos, spawns, pickups, covers = buildArenaColosseum(&ab, norm, rng)
	case ArenaTypeCourtyard:
		playableRadius, bossPos, spawns, pickups, covers = buildArenaCourtyard(&ab, norm, rng)
	case ArenaTypeTempleRing:
		playableRadius, bossPos, spawns, pickups, covers = buildArenaTempleRing(&ab, norm, rng)
	case ArenaTypeSciFiDeck:
		playableRadius, bossPos, spawns, pickups, covers = buildArenaSciFiDeck(&ab, norm, rng)
	case ArenaTypeLavaPit:
		playableRadius, bossPos, spawns, pickups, covers = buildArenaLavaPit(&ab, norm, rng)
	case ArenaTypeRooftop:
		playableRadius, bossPos, spawns, pickups, covers = buildArenaRooftop(&ab, norm, rng)
	}

	addSpawnAndPickupPads(&ab, spawns, pickups)

	pal := resolveArenaPalette(norm.arenaType)
	liquid := "water"
	if norm.arenaType == ArenaTypeLavaPit {
		liquid = "lava"
	}
	type slotSpec struct {
		name    string
		builder *arenaMeshBuilder
		mat     sceneobject.FurnitureMatDef
	}
	slots := []slotSpec{
		{name: "floor", builder: &ab.floor, mat: pal.floor},
		{name: "wall", builder: &ab.wall, mat: pal.wall},
		{name: "trim", builder: &ab.trim, mat: pal.trim},
		{name: "cover", builder: &ab.cover, mat: pal.cover},
		{name: "metal", builder: &ab.metal, mat: pal.metal},
		{name: "accent", builder: &ab.accent, mat: pal.accent},
		{name: "hazard", builder: &ab.hazard, mat: pal.hazard},
		{name: liquid, builder: &ab.water, mat: pal.water},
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
			return nil, ArenaStats{}, fmt.Errorf("scene: arena %s %s tangents: %w", norm.arenaType, sl.name, err)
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
		return nil, ArenaStats{}, fmt.Errorf("scene: arena %q produced no geometry", norm.arenaType)
	}

	nodeName := "arena_" + strings.ReplaceAll(norm.arenaType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, ArenaStats{}, err
	}

	sockets := make([]ArenaSocket, 0, len(spawns)+len(pickups)+1)
	for _, sp := range spawns {
		sockets = append(sockets, ArenaSocket{
			Name:          sp.Name,
			Parent:        nodeName,
			LocalPosition: sp.Position,
			Rotation:      ArenaYawQuat(sp.Yaw),
		})
	}
	sockets = append(sockets, ArenaSocket{
		Name:          "socket_boss",
		Parent:        nodeName,
		LocalPosition: bossPos,
	})
	for _, pk := range pickups {
		sockets = append(sockets, ArenaSocket{
			Name:          pk.Name,
			Parent:        nodeName,
			LocalPosition: pk.Position,
		})
	}

	objects := map[string]*scene3d.Node{nodeName: meshNode}
	for _, sock := range sockets {
		sNode := scene3d.NewNode(sock.Name)
		sNode.SetPosition(math3d.Vec3{
			X: float32(sock.LocalPosition[0]),
			Y: float32(sock.LocalPosition[1]),
			Z: float32(sock.LocalPosition[2]),
		})
		if err := meshNode.AddChild(sNode); err != nil {
			return nil, ArenaStats{}, err
		}
		objects[sock.Name] = sNode
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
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
	stats := ArenaStats{
		Type:           norm.arenaType,
		Radius:         norm.radius,
		Cover:          norm.cover,
		Seed:           norm.seed,
		PlayableRadius: roundArenaCoord(playableRadius),
		Spawns:         spawns,
		BossPosition:   bossPos,
		PickupPads:     pickups,
		CoverPositions: covers,
		Sockets:        sockets,
		Materials:      usedMats,
		Vertices:       totalVerts,
		Triangles:      totalTris,
		Bounds:         bounds,
		HasUVs:         hasUVs,
		HasTangents:    hasTangents,
	}
	return sc, stats, nil
}

// ExportArenaGLB exports the built arena to GLB and injects its empty glTF socket nodes
// (socket_spawn_00..NN, socket_boss, socket_pickup_*) as children of the arena mesh node.
func ExportArenaGLB(sc *sceneclothedit1.Scene, stats ArenaStats) ([]byte, scenemodel.ExportReport, error) {
	if sc == nil || sc.Built == nil {
		return nil, scenemodel.ExportReport{}, fmt.Errorf("scene: cannot export nil arena scene")
	}
	glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		return nil, scenemodel.ExportReport{}, err
	}
	if len(stats.Sockets) == 0 {
		return glb, report, nil
	}
	patched, added, err := injectArenaSocketNodes(glb, stats.Sockets)
	if err != nil {
		return nil, report, err
	}
	report.Nodes += added
	return patched, report, nil
}

// injectArenaSocketNodes appends empty glTF socket nodes under their parent node in the GLB.
func injectArenaSocketNodes(glb []byte, sockets []ArenaSocket) ([]byte, int, error) {
	rawDoc, bin, err := scenecore3.UnpackGLB(glb)
	if err != nil {
		return nil, 0, fmt.Errorf("scene: unpack arena glb: %w", err)
	}
	nodesRaw, ok := rawDoc["nodes"]
	if !ok {
		return nil, 0, fmt.Errorf("scene: arena glb missing nodes array")
	}
	var nodes []map[string]any
	if err := json.Unmarshal(nodesRaw, &nodes); err != nil {
		return nil, 0, fmt.Errorf("scene: decode arena glb nodes: %w", err)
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
			return nil, 0, fmt.Errorf("scene: arena socket %q parent node %q not found in glb", s.Name, s.Parent)
		}
		sockNode := map[string]any{
			"name": s.Name,
		}
		if s.LocalPosition[0] != 0 || s.LocalPosition[1] != 0 || s.LocalPosition[2] != 0 {
			sockNode["translation"] = []float64{
				roundArenaCoord(s.LocalPosition[0]),
				roundArenaCoord(s.LocalPosition[1]),
				roundArenaCoord(s.LocalPosition[2]),
			}
		}
		if s.Rotation != ([4]float64{}) && !(s.Rotation[0] == 0 && s.Rotation[1] == 0 && s.Rotation[2] == 0 && s.Rotation[3] == 1) {
			sockNode["rotation"] = []float64{
				roundArenaCoord(s.Rotation[0]),
				roundArenaCoord(s.Rotation[1]),
				roundArenaCoord(s.Rotation[2]),
				roundArenaCoord(s.Rotation[3]),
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
		return nil, 0, fmt.Errorf("scene: encode arena glb nodes: %w", err)
	}
	rawDoc["nodes"] = encodedNodes
	jb, err := json.Marshal(rawDoc)
	if err != nil {
		return nil, 0, fmt.Errorf("scene: encode arena glb json: %w", err)
	}
	return scenecore1.PackGLB(jb, bin), added, nil
}

// ---------------------------------------------------------------------------
// 1. Colosseum: circular sandy fighting pit, terraced stone spectator stands,
//    4 gated fighter tunnels with portcullis bars, and symmetric cover pillars.
// ---------------------------------------------------------------------------

func buildArenaColosseum(ab *arenaBuilders, spec resolvedArenaSpec, rng *sceneprop.PropRNG) (
	playableR float64, bossPos [3]float64, spawns []ArenaSpawn, pickups []ArenaPickupPad, covers []ArenaCover,
) {
	R := spec.radius
	playableR = R * 0.94

	// Sandy fighting pit floor with top surface strictly at y = 0.
	ab.floor.addDisc(0, 0, -0.6, 0.0, R+0.4, 36)
	// Central stone gladiator medallion inlay.
	ab.trim.AddRing(0, 0, 0.0, 0.03, 1.6, 2.3, 24)
	ab.accent.addDisc(0, 0, 0.0, 0.02, 1.6, 24)

	// Inner podium wall segmented into 4 arcs leaving 4 cardinal gated fighter tunnels.
	gateHalfAng := math.Min(0.18, 2.2/R)
	podiumR0 := R
	podiumR1 := R + 1.0
	podiumH := 2.3
	for q := 0; q < 4; q++ {
		a0 := float64(q)*math.Pi*0.5 + gateHalfAng
		a1 := float64(q+1)*math.Pi*0.5 - gateHalfAng
		ab.wall.addArcRing(0, 0, -0.4, podiumH, podiumR0, podiumR1, a0, a1, 8, true)
		ab.trim.addArcRing(0, 0, podiumH, podiumH+0.25, podiumR0-0.12, podiumR1+0.12, a0, a1, 8, true)
	}

	// 4 cardinal gated fighter tunnels with stone lintels and dark iron portcullis bars.
	for q := 0; q < 4; q++ {
		ang := float64(q) * math.Pi * 0.5
		cx := (podiumR0 + 0.5) * math.Cos(ang)
		cz := (podiumR0 + 0.5) * math.Sin(ang)
		yaw := -ang
		gateW := 2.0 * R * math.Sin(gateHalfAng)
		gateH := podiumH - 0.15
		// Top arch lintel over the tunnel opening.
		ab.trim.AddRotatedBox(cx, gateH, cz, 1.25, 0.45, gateW+0.4, yaw)
		// Dark tunnel backdrop behind the portcullis.
		bx := (podiumR1 + 0.45) * math.Cos(ang)
		bz := (podiumR1 + 0.45) * math.Sin(ang)
		ab.wall.AddRotatedBox(bx, 0, bz, 0.6, gateH+0.4, gateW+0.2, yaw)
		// Iron portcullis vertical bars and crossbars.
		const barCount = 5
		for bi := 0; bi < barCount; bi++ {
			off := -gateW*0.38 + gateW*0.76*float64(bi)/float64(barCount-1)
			px := (podiumR0 + 0.35) * math.Cos(ang)
			pz := (podiumR0 + 0.35) * math.Sin(ang)
			// Offset perpendicular to radial direction.
			px += -math.Sin(ang) * off
			pz += math.Cos(ang) * off
			ab.metal.addDisc(px, pz, 0.0, gateH, 0.05, 6)
		}
		for _, hy := range []float64{0.6, 1.35} {
			ab.metal.AddRotatedBox((podiumR0+0.35)*math.Cos(ang), hy, (podiumR0+0.35)*math.Sin(ang), 0.09, 0.09, gateW*0.92, yaw)
		}
	}

	// 5 terraced concentric stone spectator stands rising outward around the pit.
	const tiers = 5
	tierDepth := 1.15
	tierRise := 0.85
	for t := 0; t < tiers; t++ {
		rIn := podiumR1 + float64(t)*tierDepth
		rOut := rIn + tierDepth
		hTop := podiumH + float64(t+1)*tierRise
		ab.wall.AddRing(0, 0, -0.4, hTop, rIn, rOut, 36)
		ab.trim.AddRing(0, 0, hTop, hTop+0.12, rIn-0.05, rIn+0.22, 36)
	}

	// Outer colosseum arcade wall & 16 perimeter colonnade columns with banners.
	outerR := podiumR1 + float64(tiers)*tierDepth
	outerBaseH := podiumH + float64(tiers)*tierRise
	ab.wall.AddRing(0, 0, -0.4, outerBaseH+1.2, outerR, outerR+1.1, 36)
	ab.trim.AddRing(0, 0, outerBaseH+1.2, outerBaseH+1.55, outerR-0.15, outerR+1.25, 36)
	const colCount = 16
	for i := 0; i < colCount; i++ {
		ang := float64(i) * 2 * math.Pi / float64(colCount)
		px := (outerR + 0.45) * math.Cos(ang)
		pz := (outerR + 0.45) * math.Sin(ang)
		ab.cover.addDisc(px, pz, outerBaseH+1.55, outerBaseH+4.6, 0.36, 8)
		ab.trim.AddRotatedBox(px, outerBaseH+4.6, pz, 0.9, 0.28, 0.9, -ang)
		if i%2 == 0 {
			// Crimson spectator banner hanging inward from the upper rim.
			bx := (outerR - 0.15) * math.Cos(ang)
			bz := (outerR - 0.15) * math.Sin(ang)
			ab.accent.AddRotatedBox(bx, outerBaseH+1.6, bz, 0.08, 2.2, 0.85, -ang)
		}
	}

	// Symmetric perimeter & mid-ring cover pillars scaling cleanly with spec.cover.
	covers = placeRadialCoverPillars(ab, R, spec.cover, rng, "pillar", func(cx, cz, rad, h, yaw float64, idx int) {
		ab.trim.AddRotatedBox(cx, 0, cz, rad*2.2, 0.32, rad*2.2, yaw)
		ab.cover.addDisc(cx, cz, 0.32, h-0.24, rad, 10)
		ab.trim.AddRotatedBox(cx, h-0.24, cz, rad*2.15, 0.24, rad*2.15, yaw)
	})

	bossPos = [3]float64{0, 0, 0}
	spawns = buildSymmetricSpawns(spec.spawns, playableR*0.78, math.Pi*0.25)
	pickups = buildSymmetricPickups(4, playableR*0.46, 0)
	return
}

// ---------------------------------------------------------------------------
// 2. Courtyard: symmetric square medieval/castle stone courtyard, central
//    fountain/monument, 4 corner sniper balconies & ramps, waist-high cover.
// ---------------------------------------------------------------------------

func buildArenaCourtyard(ab *arenaBuilders, spec resolvedArenaSpec, rng *sceneprop.PropRNG) (
	playableR float64, bossPos [3]float64, spawns []ArenaSpawn, pickups []ArenaPickupPad, covers []ArenaCover,
) {
	R := spec.radius
	playableR = R * 0.90

	// Square stone flagstone courtyard floor at y = 0.
	ab.floor.AddBox(-R-0.8, R+0.8, -0.6, 0.0, -R-0.8, R+0.8)

	// Central octagonal stone fountain & monument.
	fountR := math.Min(2.8, R*0.18)
	ab.trim.addDisc(0, 0, 0.0, 0.22, fountR+0.55, 8)
	ab.wall.AddRing(0, 0, 0.22, 0.95, fountR-0.38, fountR, 8)
	ab.water.addDisc(0, 0, 0.22, 0.78, fountR-0.36, 8)
	// Central obelisk/spire rising from fountain basin.
	ab.cover.addDisc(0, 0, 0.22, 2.2, 0.52, 8)
	ab.trim.AddLatheAt(0, 0, []sceneprop.LatheRing{
		{Y: 2.2, R: 0.56},
		{Y: 2.45, R: 0.42},
		{Y: 3.35, R: 0.08},
	}, 8, true, true)
	bossPos = [3]float64{0, 0.22, 0}

	// Perimeter castle curtain walls with crenellated battlements.
	wallT := 1.4
	wallH := 5.2
	ab.wall.AddBox(-R-wallT, R+wallT, -0.5, wallH, -R-wallT, -R)
	ab.wall.AddBox(-R-wallT, R+wallT, -0.5, wallH, R, R+wallT)
	ab.wall.AddBox(-R-wallT, -R, -0.5, wallH, -R, R)
	ab.wall.AddBox(R, R+wallT, -0.5, wallH, -R, R)

	// Battlement merlons along all 4 perimeter walls.
	merlonStep := 2.4
	merlonN := max(int(math.Floor((2*R)/merlonStep)), 4)
	for i := 0; i < merlonN; i++ {
		t := -R + (float64(i)+0.5)*(2*R)/float64(merlonN)
		ab.trim.AddBox(t-0.55, t+0.55, wallH, wallH+0.75, -R-wallT, -R-wallT+0.55)
		ab.trim.AddBox(t-0.55, t+0.55, wallH, wallH+0.75, R+wallT-0.55, R+wallT)
		ab.trim.AddBox(-R-wallT, -R-wallT+0.55, wallH, wallH+0.75, t-0.55, t+0.55)
		ab.trim.AddBox(R+wallT-0.55, R+wallT, wallH, wallH+0.75, t-0.55, t+0.55)
	}

	// 4 symmetric corner sniper balconies at y = 3.0m with low stone parapets and 8 access ramps.
	balSize := math.Min(5.2, R*0.32)
	balY := 3.0
	rampLen := math.Min(5.6, R*0.36)
	rampW := 1.9
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			x0, x1 := sx*(R-balSize), sx*R
			if x0 > x1 {
				x0, x1 = x1, x0
			}
			z0, z1 := sz*(R-balSize), sz*R
			if z0 > z1 {
				z0, z1 = z1, z0
			}
			// Solid balcony platform + trim cornice.
			ab.wall.AddBox(x0, x1, 0, balY, z0, z1)
			ab.trim.AddBox(x0-0.12, x1+0.12, balY-0.25, balY+0.05, z0-0.12, z1+0.12)
			// Waist-high sniper parapet on the inner corner edges.
			parH := 1.05
			innerX := sx * (R - balSize)
			innerZ := sz * (R - balSize)
			ab.trim.AddBox(innerX-0.22, innerX+0.22, balY, balY+parH, z0+rampW, z1-0.2)
			ab.trim.AddBox(x0+rampW, x1-0.2, balY, balY+parH, innerZ-0.22, innerZ+0.22)
			// Corner banner pole + pennant.
			ab.metal.addDisc(sx*(R-0.6), sz*(R-0.6), balY, balY+4.2, 0.08, 6)
			ab.accent.AddBox(sx*(R-0.6)-0.05, sx*(R-0.6)+0.05, balY+2.4, balY+4.0, sz*(R-0.6)-0.45, sz*(R-0.6)+0.45)

			// Ramp along X leading up to the balcony from courtyard floor.
			rampCX := sx * (R - balSize - rampLen*0.5)
			rampCZ := sz * (R - rampW*0.55)
			yawX := math.Pi * 0.5
			if sx < 0 {
				yawX = -math.Pi * 0.5
			}
			ab.trim.addRamp(rampCX, rampCZ, 0, balY, rampW, rampLen, yawX)

			// Ramp along Z leading up to the balcony from courtyard floor.
			ramp2CX := sx * (R - rampW*0.55)
			ramp2CZ := sz * (R - balSize - rampLen*0.5)
			yawZ := 0.0
			if sz < 0 {
				yawZ = math.Pi
			}
			ab.trim.addRamp(ramp2CX, ramp2CZ, 0, balY, rampW, rampLen, yawZ)
		}
	}

	// Symmetric waist-high stone cover walls arranged in 4-fold symmetry across the courtyard lanes.
	covers = placeRadialCoverPillars(ab, R*0.88, spec.cover, rng, "wall", func(cx, cz, rad, h, yaw float64, idx int) {
		wallW := rad * 3.0
		wallD := 0.55
		wallH := 1.15
		ab.cover.AddRotatedBox(cx, 0, cz, wallW, wallH, wallD, yaw)
		ab.trim.AddRotatedBox(cx, wallH, cz, wallW+0.14, 0.14, wallD+0.14, yaw)
	})

	spawns = buildSymmetricSpawns(spec.spawns, playableR*0.72, 0)
	pickups = buildSymmetricPickups(4, playableR*0.46, math.Pi*0.25)
	return
}

// ---------------------------------------------------------------------------
// 3. Temple-Ring: elevated circular stone boss-arena dais over chasm, outer
//    pillared colonnade, ceremonial entrance bridge with braziers.
// ---------------------------------------------------------------------------

func buildArenaTempleRing(ab *arenaBuilders, spec resolvedArenaSpec, rng *sceneprop.PropRNG) (
	playableR float64, bossPos [3]float64, spawns []ArenaSpawn, pickups []ArenaPickupPad, covers []ArenaCover,
) {
	R := spec.radius
	playableR = R * 0.90

	// Elevated circular stone dais with fighting floor at y = 0 and deep cliff pedestal down to y = -4.0.
	ab.floor.addDisc(0, 0, -0.5, 0.0, R, 36)
	ab.wall.AddLatheAt(0, 0, []sceneprop.LatheRing{
		{Y: -4.0, R: R * 0.72},
		{Y: -1.6, R: R * 0.94},
		{Y: -0.5, R: R + 0.35},
		{Y: 0.0, R: R + 0.35},
	}, 36, true, false)
	// Rim around the fighting floor.
	ab.wall.AddLatheAt(0, 0, []sceneprop.LatheRing{{Y: 0.0, R: R + 0.35}, {Y: 0.0, R: R}}, 36, false, false)

	// Inlaid bronze/gold ceremonial rune rings on the dais floor + raised center boss altar step.
	ab.trim.AddRing(0, 0, 0.0, 0.03, R*0.32, R*0.35, 32)
	ab.trim.AddRing(0, 0, 0.0, 0.03, R*0.64, R*0.67, 32)
	ab.wall.addDisc(0, 0, 0.0, 0.25, 2.4, 16)
	ab.trim.AddRing(0, 0, 0.24, 0.30, 1.85, 2.45, 16)
	bossPos = [3]float64{0, 0.25, 0}

	// Outer pillared temple colonnade along the dais perimeter, leaving a wide opening at +Z for the bridge.
	const colCount = 16
	colR := R - 0.65
	colH := 5.4
	for i := 0; i < colCount; i++ {
		ang := float64(i) * 2 * math.Pi / float64(colCount)
		// Leave ceremonial opening around +Z (ang ≈ pi/2).
		if math.Abs(ang-math.Pi*0.5) < 0.32 {
			continue
		}
		px := colR * math.Cos(ang)
		pz := colR * math.Sin(ang)
		// Stepped plinth, tapered fluted column, capital.
		ab.trim.AddRotatedBox(px, 0, pz, 1.15, 0.38, 1.15, -ang)
		h := colH
		if i%5 == 2 {
			// Occasional weathered broken column for dramatic silhouette while keeping symmetry.
			h = colH * 0.68
		}
		ab.wall.AddLatheAt(px, pz, []sceneprop.LatheRing{
			{Y: 0.38, R: 0.44},
			{Y: h - 0.32, R: 0.36},
		}, 10, true, true)
		if h == colH {
			ab.trim.AddRotatedBox(px, h-0.32, pz, 1.18, 0.32, 1.18, -ang)
		}
	}
	// Curved stone architrave crown segments connecting intact colonnade arcs.
	ab.wall.addArcRing(0, 0, colH, colH+0.72, colR-0.55, colR+0.55, math.Pi*0.64, math.Pi*2.36, 24, true)
	ab.trim.addArcRing(0, 0, colH+0.72, colH+0.96, colR-0.68, colR+0.68, math.Pi*0.64, math.Pi*2.36, 24, true)

	// Ceremonial stone entrance bridge extending along +Z from z = R to z = R + 10.
	bridgeLen := 10.0
	bridgeW := 4.4
	ab.floor.AddBox(-bridgeW*0.5, bridgeW*0.5, -0.7, 0.0, R-0.4, R+bridgeLen)
	// Bridge balustrades & stone support piers descending into the chasm.
	for _, sx := range []float64{-1, 1} {
		bx := sx * (bridgeW*0.5 - 0.25)
		ab.wall.AddBox(bx-0.25, bx+0.25, 0.0, 0.95, R-0.2, R+bridgeLen)
		for _, bz := range []float64{R + 2.5, R + 7.5} {
			ab.wall.AddBox(bx-0.45, bx+0.45, -4.0, 0.0, bz-0.45, bz+0.45)
			// Glowing brazier pedestal flanking the bridge.
			ab.metal.addDisc(bx, bz, 0.95, 1.55, 0.38, 8)
			ab.hazard.addDisc(bx, bz, 1.52, 1.78, 0.28, 8)
		}
	}

	// Symmetric temple obelisk cover pillars inside the dais.
	covers = placeRadialCoverPillars(ab, R*0.86, spec.cover, rng, "pillar", func(cx, cz, rad, h, yaw float64, idx int) {
		ab.trim.AddRotatedBox(cx, 0, cz, rad*2.1, 0.34, rad*2.1, yaw)
		ab.cover.AddLatheAt(cx, cz, []sceneprop.LatheRing{
			{Y: 0.34, R: rad * 0.98},
			{Y: h - 0.45, R: rad * 0.72},
			{Y: h, R: 0.08},
		}, 4, true, true)
	})

	spawns = buildSymmetricSpawns(spec.spawns, playableR*0.76, math.Pi*0.25)
	pickups = buildSymmetricPickups(4, playableR*0.44, 0)
	return
}

// ---------------------------------------------------------------------------
// 4. SciFi-Deck: symmetric multi-level hexagonal starship combat deck with
//    jump-ramps, energy shield cover barriers, and glowing hazard trims.
// ---------------------------------------------------------------------------

func buildArenaSciFiDeck(ab *arenaBuilders, spec resolvedArenaSpec, rng *sceneprop.PropRNG) (
	playableR float64, bossPos [3]float64, spawns []ArenaSpawn, pickups []ArenaPickupPad, covers []ArenaCover,
) {
	R := spec.radius
	playableR = R * 0.88

	// Hexagonal metallic main combat deck with top surface at y = 0.
	ab.floor.addDisc(0, 0, -0.7, 0.0, R+0.6, 6)
	ab.trim.AddRing(0, 0, -0.7, 0.06, R*0.86, R+0.65, 6)
	// Glowing cyan perimeter hazard trim inlay.
	ab.hazard.AddRing(0, 0, 0.0, 0.05, R*0.84, R*0.87, 6)

	// Central hexagonal holographic core pedestal.
	ab.metal.addDisc(0, 0, 0.0, 0.18, 2.2, 6)
	ab.hazard.AddRing(0, 0, 0.16, 0.24, 1.55, 2.05, 6)
	bossPos = [3]float64{0, 0.18, 0}

	// Raised upper hexagonal catwalk ring (y = 2.6m) & outer starship bulkhead ribs.
	catY := 2.6
	catIn := R * 0.82
	catOut := R + 2.4
	ab.wall.AddRing(0, 0, catY-0.35, catY, catIn, catOut, 6)
	ab.hazard.AddRing(0, 0, catY-0.05, catY+0.08, catIn-0.08, catIn+0.12, 6)
	// Outer bulkhead wall rising behind the catwalk.
	ab.wall.AddRing(0, 0, -0.7, catY+3.2, catOut, catOut+1.1, 6)
	ab.accent.AddRing(0, 0, catY+1.4, catY+1.65, catOut-0.08, catOut+0.06, 6)

	// 6 symmetric jump-ramps ascending from lower deck (y=0) to the upper hex catwalk (y=2.6m),
	// plus 6 heavy structural bulkhead support ribs at the hex vertices.
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		// Structural support pillar at each hex vertex.
		vx := (catOut - 0.35) * math.Cos(ang)
		vz := (catOut - 0.35) * math.Sin(ang)
		ab.metal.AddRotatedBox(vx, 0, vz, 0.9, catY+3.2, 0.9, -ang)

		// Jump-ramp centered at mid-edge angle.
		midAng := ang + math.Pi/6.0
		rampLen := math.Min(4.8, R*0.28)
		rampDist := catIn*math.Cos(math.Pi/6.0) - rampLen*0.48
		rx := rampDist * math.Cos(midAng)
		rz := rampDist * math.Sin(midAng)
		// Local +Z points radially outward along midAng.
		rampYaw := math.Atan2(math.Cos(midAng), math.Sin(midAng))
		ab.metal.addRamp(rx, rz, 0, catY, 2.2, rampLen, rampYaw)
		// Glowing booster chevron strip along the ramp sides.
		ab.accent.AddRotatedBox(rx, 0.05, rz, 2.35, 0.14, rampLen*0.85, rampYaw)
	}

	// Symmetric glowing energy-shield cover barriers in 6-fold hex symmetry.
	covers = placeHexCoverBarriers(ab, R*0.76, spec.cover, rng)

	spawns = buildSymmetricSpawns(spec.spawns, playableR*0.72, 0)
	pickups = buildSymmetricPickups(6, playableR*0.44, math.Pi/6.0)
	return
}

// ---------------------------------------------------------------------------
// 5. Lava-Pit: volcanic island arena surrounded by glowing molten lava moat,
//    4 narrow stone bridges, caldera rim wall, and obsidian cover boulders.
// ---------------------------------------------------------------------------

func buildArenaLavaPit(ab *arenaBuilders, spec resolvedArenaSpec, rng *sceneprop.PropRNG) (
	playableR float64, bossPos [3]float64, spawns []ArenaSpawn, pickups []ArenaPickupPad, covers []ArenaCover,
) {
	R := spec.radius
	playableR = R * 0.92

	// Central volcanic basalt island with fighting floor strictly at y = 0.
	ab.floor.addDisc(0, 0, -1.6, 0.0, R, 24)
	ab.wall.AddRing(0, 0, -1.6, 0.12, R-0.55, R+0.25, 24)

	// Glowing molten lava moat below the island floor (y = -1.2) extending outward to the caldera wall.
	moatOut := R + 9.5
	ab.water.AddRing(0, 0, -1.8, -1.2, R-0.2, moatOut+0.5, 32)
	// Glowing lava fissure rings & central volcanic rune dais.
	ab.hazard.AddRing(0, 0, 0.0, 0.03, 1.9, 2.25, 16)
	ab.trim.addDisc(0, 0, 0.0, 0.16, 1.9, 16)
	bossPos = [3]float64{0, 0.16, 0}

	// Outer jagged volcanic caldera rim encircling the lava moat.
	ab.wall.AddRing(0, 0, -1.8, 4.8, moatOut, moatOut+3.4, 24)
	const cragCount = 12
	for i := 0; i < cragCount; i++ {
		ang := float64(i) * 2 * math.Pi / float64(cragCount)
		cragR := moatOut + 1.8
		cx := cragR * math.Cos(ang)
		cz := cragR * math.Sin(ang)
		h := 2.4 + 2.2*float64(i%3)/2.0
		ab.cover.AddLatheAt(cx, cz, []sceneprop.LatheRing{
			{Y: 4.5, R: 1.9},
			{Y: 4.5 + h, R: 0.35},
		}, 6, true, true)
	}

	// 4 narrow symmetric stone bridges crossing the lava moat at cardinal directions.
	bridgeW := 2.6
	bridgeLen := moatOut - R + 1.2
	for q := 0; q < 4; q++ {
		ang := float64(q) * math.Pi * 0.5
		midR := R + bridgeLen*0.5 - 0.5
		bx := midR * math.Cos(ang)
		bz := midR * math.Sin(ang)
		yaw := math.Atan2(math.Cos(ang), math.Sin(ang))
		ab.trim.AddRotatedBox(bx, -0.55, bz, bridgeW, 0.55, bridgeLen, yaw)
		// Bridge side stone curbs.
		for _, side := range []float64{-1, 1} {
			ox := bx - math.Sin(ang)*side*(bridgeW*0.5-0.16)
			oz := bz + math.Cos(ang)*side*(bridgeW*0.5-0.16)
			ab.wall.AddRotatedBox(ox, 0.0, oz, 0.28, 0.38, bridgeLen, yaw)
		}
		// Twin ember braziers flanking the bridgehead on the island edge.
		for _, side := range []float64{-1, 1} {
			px := (R-0.4)*math.Cos(ang) - math.Sin(ang)*side*(bridgeW*0.5+0.45)
			pz := (R-0.4)*math.Sin(ang) + math.Cos(ang)*side*(bridgeW*0.5+0.45)
			ab.metal.addDisc(px, pz, 0.0, 1.05, 0.34, 6)
			ab.hazard.addDisc(px, pz, 1.02, 1.28, 0.26, 6)
		}
	}

	// Symmetric obsidian cover boulders placed on the volcanic island.
	covers = placeRadialCoverPillars(ab, R*0.86, spec.cover, rng, "boulder", func(cx, cz, rad, h, yaw float64, idx int) {
		ab.cover.AddBoulder(cx, 0.0, cz, rad*1.25, h*0.75, rad*1.05, rng)
		// Base ember rim glow at boulder foot.
		ab.hazard.AddRing(cx, cz, 0.0, 0.04, rad*0.9, rad*1.12, 8)
	})

	spawns = buildSymmetricSpawns(spec.spawns, playableR*0.74, math.Pi*0.25)
	pickups = buildSymmetricPickups(4, playableR*0.46, 0)
	return
}

// ---------------------------------------------------------------------------
// 6. Rooftop: urban skyscraper helipad battle arena with perimeter parapet
//    walls, AC-unit cover crates, and rooftop access stairwell housings.
// ---------------------------------------------------------------------------

func buildArenaRooftop(ab *arenaBuilders, spec resolvedArenaSpec, rng *sceneprop.PropRNG) (
	playableR float64, bossPos [3]float64, spawns []ArenaSpawn, pickups []ArenaPickupPad, covers []ArenaCover,
) {
	R := spec.radius
	playableR = R * 0.90

	// Concrete rooftop deck at y = 0 and skyscraper upper facade slab extending down to y = -4.0.
	ab.floor.AddBox(-R, R, -0.5, 0.0, -R, R)
	ab.wall.AddBox(-R-0.6, R+0.6, -4.0, -0.5, -R-0.6, R+0.6)

	// Painted circular helipad ring and crisp center "H" marking at y = 0..0.03.
	heliR := math.Min(6.5, R*0.40)
	ab.accent.AddRing(0, 0, 0.0, 0.025, heliR-0.45, heliR, 32)
	hHalf := heliR * 0.42
	barW := math.Max(0.45, heliR*0.11)
	ab.trim.AddBox(-hHalf-barW*0.5, -hHalf+barW*0.5, 0.0, 0.025, -hHalf*1.25, hHalf*1.25)
	ab.trim.AddBox(hHalf-barW*0.5, hHalf+barW*0.5, 0.0, 0.025, -hHalf*1.25, hHalf*1.25)
	ab.trim.AddBox(-hHalf, hHalf, 0.0, 0.025, -barW*0.5, barW*0.5)
	bossPos = [3]float64{0, 0.025, 0}

	// Perimeter concrete parapet walls (height 1.25m) + metal top guard rail.
	parT := 0.55
	parH := 1.25
	ab.wall.AddBox(-R-parT, R+parT, 0, parH, -R-parT, -R)
	ab.wall.AddBox(-R-parT, R+parT, 0, parH, R, R+parT)
	ab.wall.AddBox(-R-parT, -R, 0, parH, -R, R)
	ab.wall.AddBox(R, R+parT, 0, parH, -R, R)
	// Coping trim along parapet top.
	ab.trim.AddBox(-R-parT-0.06, R+parT+0.06, parH, parH+0.12, -R-parT-0.06, -R+0.06)
	ab.trim.AddBox(-R-parT-0.06, R+parT+0.06, parH, parH+0.12, R-0.06, R+parT+0.06)
	ab.trim.AddBox(-R-parT-0.06, -R+0.06, parH, parH+0.12, -R, R)
	ab.trim.AddBox(R-0.06, R+parT+0.06, parH, parH+0.12, -R, R)

	// 4 corner rooftop beacon/antenna masts with red aviation warning lights.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mx := sx * (R + 0.15)
			mz := sz * (R + 0.15)
			ab.metal.addDisc(mx, mz, parH+0.12, parH+4.2, 0.09, 6)
			ab.hazard.addDisc(mx, mz, parH+4.15, parH+4.45, 0.16, 8)
		}
	}

	// Symmetric twin rooftop access stairwell bulkheads on -Z and +Z edges (preserving bilateral PvP fairness).
	swW := math.Min(4.6, R*0.28)
	swD := math.Min(3.4, R*0.22)
	swH := 2.85
	for _, sz := range []float64{-1, 1} {
		cz := sz * (R - swD*0.5 - 0.15)
		z0, z1 := cz-swD*0.5, cz+swD*0.5
		ab.wall.AddBox(-swW*0.5, swW*0.5, 0, swH, z0, z1)
		ab.trim.AddBox(-swW*0.5-0.12, swW*0.5+0.12, swH, swH+0.18, z0-0.12, z1+0.12)
		// Steel access door facing arena center.
		doorZ := cz - sz*(swD*0.5+0.04)
		ab.metal.AddBox(-0.62, 0.62, 0.0, 2.15, doorZ-0.06, doorZ+0.06)
		// Roof exhaust vent box atop the stairwell housing.
		ab.cover.AddBox(-0.8, 0.8, swH+0.18, swH+0.78, cz-0.6, cz+0.6)
	}

	// Symmetric AC-unit / HVAC cover crates around the helipad.
	covers = placeRadialCoverPillars(ab, R*0.86, spec.cover, rng, "crate", func(cx, cz, rad, h, yaw float64, idx int) {
		w := rad * 2.3
		d := rad * 1.6
		ch := 1.25
		// Concrete plinth + sheet-metal AC unit housing + top fan grille.
		ab.wall.AddRotatedBox(cx, 0, cz, w+0.16, 0.14, d+0.16, yaw)
		ab.cover.AddRotatedBox(cx, 0.14, cz, w, ch, d, yaw)
		ab.metal.addDisc(cx, cz, 0.14+ch, 0.14+ch+0.08, min(w, d)*0.34, 10)
	})

	spawns = buildSymmetricSpawns(spec.spawns, playableR*0.74, math.Pi*0.25)
	pickups = buildSymmetricPickups(4, playableR*0.48, 0)
	return
}

// ---------------------------------------------------------------------------
// Symmetric Cover Placement Helpers
// ---------------------------------------------------------------------------

// placeRadialCoverPillars places symmetric 4-fold cover groups whose count scales cleanly with cover in [0..1].
func placeRadialCoverPillars(
	ab *arenaBuilders,
	R float64,
	cover float64,
	rng *sceneprop.PropRNG,
	kind string,
	emit func(cx, cz, rad, h, yaw float64, idx int),
) []ArenaCover {
	if cover <= 0 {
		return nil
	}
	groups := int(math.Ceil(cover * 4.0))
	if groups < 1 {
		groups = 1
	}
	if groups > 4 {
		groups = 4
	}

	// Each group defines a symmetric 4-fold ring at safe radial fractions that never overlap
	// the central boss pad (r < 0.22*R) or outer spawn ring (r ≈ 0.72..0.78*R).
	type ringSpec struct {
		rFrac    float64
		angShift float64
		rad      float64
		height   float64
	}
	ringDefs := []ringSpec{
		{rFrac: 0.56, angShift: math.Pi * 0.125, rad: 0.72, height: 2.8},
		{rFrac: 0.36, angShift: math.Pi * 0.375, rad: 0.62, height: 2.3},
		{rFrac: 0.64, angShift: math.Pi * 0.375, rad: 0.68, height: 2.5},
		{rFrac: 0.44, angShift: math.Pi * 0.125, rad: 0.58, height: 2.1},
	}

	covers := make([]ArenaCover, 0, groups*4)
	idx := 0
	for g := 0; g < groups; g++ {
		rd := ringDefs[g]
		// Deterministic small seed-based variation shared across all 4 symmetric copies.
		rJitter := 1.0 + (rng.Float64()-0.5)*0.08
		angJitter := (rng.Float64() - 0.5) * 0.10
		dist := R * rd.rFrac * rJitter
		for q := 0; q < 4; q++ {
			ang := float64(q)*math.Pi*0.5 + rd.angShift + angJitter
			cx := roundArenaCoord(dist * math.Cos(ang))
			cz := roundArenaCoord(dist * math.Sin(ang))
			yaw := roundArenaCoord(-ang)
			emit(cx, cz, rd.rad, rd.height, yaw, idx)
			covers = append(covers, ArenaCover{
				Kind:     kind,
				Position: [3]float64{cx, 0, cz},
				Radius:   rd.rad,
				Height:   rd.height,
				Yaw:      yaw,
			})
			idx++
		}
	}
	return covers
}

// placeHexCoverBarriers places 6-fold symmetric glowing energy-shield barriers for scifi-deck.
func placeHexCoverBarriers(ab *arenaBuilders, R float64, cover float64, rng *sceneprop.PropRNG) []ArenaCover {
	if cover <= 0 {
		return nil
	}
	groups := int(math.Ceil(cover * 3.0))
	if groups < 1 {
		groups = 1
	}
	if groups > 3 {
		groups = 3
	}

	type hexRing struct {
		rFrac    float64
		angShift float64
		width    float64
		height   float64
	}
	ringDefs := []hexRing{
		{rFrac: 0.58, angShift: 0.0, width: 2.2, height: 1.35},
		{rFrac: 0.36, angShift: math.Pi / 6.0, width: 1.85, height: 1.25},
		{rFrac: 0.66, angShift: math.Pi / 6.0, width: 2.0, height: 1.30},
	}

	covers := make([]ArenaCover, 0, groups*6)
	for g := 0; g < groups; g++ {
		rd := ringDefs[g]
		rJitter := 1.0 + (rng.Float64()-0.5)*0.06
		dist := R * rd.rFrac * rJitter
		for k := 0; k < 6; k++ {
			ang := float64(k)*math.Pi/3.0 + rd.angShift
			cx := roundArenaCoord(dist * math.Cos(ang))
			cz := roundArenaCoord(dist * math.Sin(ang))
			// Tangent orientation perpendicular to the radial direction.
			yaw := roundArenaCoord(math.Atan2(math.Cos(ang), math.Sin(ang)))
			// Metallic emitter base + glowing cyan energy shield barrier pane.
			ab.metal.AddRotatedBox(cx, 0, cz, rd.width, 0.28, 0.42, yaw)
			ab.cover.AddRotatedBox(cx, 0.28, cz, rd.width*0.92, rd.height-0.28, 0.12, yaw)
			ab.hazard.AddRotatedBox(cx, rd.height-0.06, cz, rd.width*0.94, 0.06, 0.16, yaw)

			covers = append(covers, ArenaCover{
				Kind:     "barrier",
				Position: [3]float64{cx, 0, cz},
				Radius:   rd.width * 0.5,
				Height:   rd.height,
				Yaw:      yaw,
			})
		}
	}
	return covers
}

// ---------------------------------------------------------------------------
// Optional Ready-to-Render NSGo Game Scene (.scene.yaml)
// ---------------------------------------------------------------------------

func arenaMoodFor(arenaType string) (preset string, opts scenelighting.MoodOptions) {
	switch arenaType {
	case ArenaTypeColosseum:
		return "desert", scenelighting.MoodOptions{Intensity: 1.05, Fog: 0.35}
	case ArenaTypeCourtyard:
		return "sunset", scenelighting.MoodOptions{Intensity: 1.05, Fog: 0.35}
	case ArenaTypeTempleRing:
		return "dungeon", scenelighting.MoodOptions{Intensity: 1.25, Fog: 0.45}
	case ArenaTypeSciFiDeck:
		return "cyberpunk", scenelighting.MoodOptions{Intensity: 1.10, Fog: 0.40}
	case ArenaTypeLavaPit:
		return "dungeon", scenelighting.MoodOptions{Intensity: 1.15, Fog: 0.40}
	default: // rooftop
		return "sunset", scenelighting.MoodOptions{Intensity: 1.0, Fog: 0.30}
	}
}

// BuildArenaSceneYAML constructs and validates a ready-to-render NSGo Game version-4
// SceneDoc referencing glbRef, framed by an overview camera and calibrated arena mood lighting.
func BuildArenaSceneYAML(glbRef string, stats ArenaStats) ([]byte, error) {
	r := stats.Radius
	if r <= 0 {
		r = DefaultArenaRadius
	}
	maxH := stats.Bounds.Max[1]
	if maxH < 4.0 {
		maxH = 4.0
	}

	// Overview camera positioned above and outside the arena rim looking down at the fighting center.
	ovX := r * 1.45
	ovY := math.Max(r*0.95, maxH+6.0)
	ovZ := r * 1.45
	ovPitch, ovYaw := LookAtEuler(ovX, ovY, ovZ, 0, 0.8, 0)

	// Secondary hero combat camera positioned near ground level looking across the boss pad.
	heroX := -r * 0.72
	heroY := 3.2
	heroZ := r * 0.72
	heroPitch, heroYaw := LookAtEuler(heroX, heroY, heroZ, 0, 1.4, 0)

	fov := float32(50)
	near := float32(0.2)
	far := float32(math.Max(400, r*18))

	title := strings.ToUpper(stats.Type[:1]) + stats.Type[1:] + " Arena"
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Layers: []sceneformat.LayerDoc{
			{
				Name: "main",
				Objects: []sceneformat.ObjectDoc{
					{
						ID:   "overview_cam",
						Name: "Overview Camera",
						X:    RoundF32Signed(ovX),
						Y:    RoundF32Signed(ovY),
						PosZ: RoundF32Signed(ovZ),
						RotX: RoundF32Signed(ovPitch),
						RotY: RoundF32Signed(ovYaw),
						Camera: &sceneformat.Camera3DDoc{
							FOV:     &fov,
							Near:    &near,
							Far:     &far,
							Current: true,
						},
					},
					{
						ID:   "arena_cam",
						Name: "Arena Hero Camera",
						X:    RoundF32Signed(heroX),
						Y:    RoundF32Signed(heroY),
						PosZ: RoundF32Signed(heroZ),
						RotX: RoundF32Signed(heroPitch),
						RotY: RoundF32Signed(heroYaw),
						Camera: &sceneformat.Camera3DDoc{
							FOV:  &fov,
							Near: &near,
							Far:  &far,
						},
					},
					{
						ID:     "arena",
						Name:   title,
						Groups: []string{"arena", stats.Type},
						Model:  glbRef,
					},
				},
			},
		},
	}

	moodPreset, moodOpts := arenaMoodFor(stats.Type)
	if _, err := scenelighting.ApplyMood(doc, moodPreset, moodOpts); err != nil {
		return nil, fmt.Errorf("scene: apply arena mood %q: %w", moodPreset, err)
	}
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate arena scene: %w", err)
	}
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode arena scene: %w", err)
	}
	return encoded, nil
}
