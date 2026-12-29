package scenevertex

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Supported underground mine presets for BuildMine.
const (
	MineTypePortal         = "mine-portal"
	MineTypeTimberFrame    = "timber-frame"
	MineTypeOreVein        = "ore-vein"
	MineTypeHoist          = "mine-hoist"
	MineTypeOreCartDump    = "ore-cart-dump"
	MineTypeRailSwitch     = "rail-switch"
	MineTypeExplosiveCrate = "explosive-crate"
	MineTypeChamber        = "mine-chamber"
)

// Supported ore mineral variants for BuildMine.
const (
	MineOreGold    = "gold"
	MineOreIron    = "iron"
	MineOreCrystal = "crystal"
	MineOreCoal    = "coal"
	MineOreMithril = "mithril"
)

// Default parameters and validation limits for procedural mine generation.
const (
	DefaultMineType = MineTypePortal
	DefaultMineOre  = MineOreGold
	DefaultMineSeed = int64(1)

	mineMinDim     = 0.15
	mineMaxDim     = 50.0
	mineRailGauge  = 0.60
	mineRailHeight = 0.065
)

// MineTypes returns all 8 supported underground mine preset names in canonical order.
func MineTypes() []string {
	return []string{
		MineTypePortal,
		MineTypeTimberFrame,
		MineTypeOreVein,
		MineTypeHoist,
		MineTypeOreCartDump,
		MineTypeRailSwitch,
		MineTypeExplosiveCrate,
		MineTypeChamber,
	}
}

// MineOres returns all 5 supported ore mineral variant names in canonical order.
func MineOres() []string {
	return []string{
		MineOreGold,
		MineOreIron,
		MineOreCrystal,
		MineOreCoal,
		MineOreMithril,
	}
}

// DefaultMineDimensions returns the canonical (width, depth, height) in metres for a mine preset.
func DefaultMineDimensions(mineType string) (width, depth, height float64, ok bool) {
	switch strings.ToLower(strings.TrimSpace(mineType)) {
	case MineTypePortal:
		return 4.6, 3.2, 3.6, true
	case MineTypeTimberFrame:
		return 2.8, 1.6, 2.9, true
	case MineTypeOreVein:
		return 1.8, 1.5, 1.4, true
	case MineTypeHoist:
		return 2.6, 2.2, 3.8, true
	case MineTypeOreCartDump:
		return 2.8, 3.4, 3.0, true
	case MineTypeRailSwitch:
		return 2.6, 4.4, 0.85, true
	case MineTypeExplosiveCrate:
		return 1.6, 1.3, 1.1, true
	case MineTypeChamber:
		return 6.4, 8.0, 3.6, true
	default:
		return 0, 0, 0, false
	}
}

// MineSpec configures procedural underground mine, shaft, ore vein and mining machinery generation.
// All generated assets rest flush on Y = 0 and face +Z.
type MineSpec struct {
	Type   string  `json:"type,omitempty"`
	Ore    string  `json:"ore,omitempty"`
	Width  float64 `json:"width,omitempty"`
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Seed   int64   `json:"seed,omitempty"`
}

// MineStats summarizes a generated underground mine asset.
type MineStats struct {
	Type        string         `json:"type"`
	Ore         string         `json:"ore"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Seed        int64          `json:"seed"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Materials   []string       `json:"materials"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasNormals  bool           `json:"hasNormals"`
	HasTangents bool           `json:"hasTangents"`
}

type mineResolvedSpec struct {
	mineType string
	ore      string
	width    float64
	depth    float64
	height   float64
	seed     int64
	oreMat   sceneobject.FurnitureMatDef
}

func mineOreMaterial(ore string) (sceneobject.FurnitureMatDef, bool) {
	switch ore {
	case MineOreGold:
		return sceneobject.FurnitureMatDef{
			Color:     sceneobject.FurnColor("#e4b63a"),
			Roughness: 0.26,
			Metallic:  0.94,
			Emissive:  sceneobject.FurnEmissive("#ffbe38", 0.22),
		}, true
	case MineOreIron:
		return sceneobject.FurnitureMatDef{
			Color:     sceneobject.FurnColor("#7e8792"),
			Roughness: 0.44,
			Metallic:  0.86,
		}, true
	case MineOreCrystal:
		return sceneobject.FurnitureMatDef{
			Color:     sceneobject.FurnColor("#38e4ff"),
			Roughness: 0.12,
			Metallic:  0.14,
			Emissive:  sceneobject.FurnEmissive("#26d8ff", 2.4),
		}, true
	case MineOreCoal:
		return sceneobject.FurnitureMatDef{
			Color:     sceneobject.FurnColor("#1d1f24"),
			Roughness: 0.68,
			Metallic:  0.10,
		}, true
	case MineOreMithril:
		return sceneobject.FurnitureMatDef{
			Color:     sceneobject.FurnColor("#b8dcff"),
			Roughness: 0.18,
			Metallic:  0.92,
			Emissive:  sceneobject.FurnEmissive("#78c2ff", 1.15),
		}, true
	default:
		return sceneobject.FurnitureMatDef{}, false
	}
}

func mineResolveSpec(spec MineSpec) (mineResolvedSpec, error) {
	mType := strings.ToLower(strings.TrimSpace(spec.Type))
	if mType == "" {
		mType = DefaultMineType
	}
	defW, defD, defH, ok := DefaultMineDimensions(mType)
	if !ok {
		return mineResolvedSpec{}, fmt.Errorf("scene: unsupported mine type %q (want one of: %s)", spec.Type, strings.Join(MineTypes(), ", "))
	}

	ore := strings.ToLower(strings.TrimSpace(spec.Ore))
	if ore == "" {
		ore = DefaultMineOre
	}
	oreMat, ok := mineOreMaterial(ore)
	if !ok {
		return mineResolvedSpec{}, fmt.Errorf("scene: unsupported mine ore %q (want one of: %s)", spec.Ore, strings.Join(MineOres(), ", "))
	}

	w := spec.Width
	if w == 0 {
		w = defW
	}
	if !sceneprop.IsPositiveFinite(w) || w < mineMinDim || w > mineMaxDim {
		return mineResolvedSpec{}, fmt.Errorf("scene: mine width must be between %.2f and %.0f metres, got %v", mineMinDim, mineMaxDim, spec.Width)
	}

	d := spec.Depth
	if d == 0 {
		d = defD
	}
	if !sceneprop.IsPositiveFinite(d) || d < mineMinDim || d > mineMaxDim {
		return mineResolvedSpec{}, fmt.Errorf("scene: mine depth must be between %.2f and %.0f metres, got %v", mineMinDim, mineMaxDim, spec.Depth)
	}

	h := spec.Height
	if h == 0 {
		h = defH
	}
	if !sceneprop.IsPositiveFinite(h) || h < mineMinDim || h > mineMaxDim {
		return mineResolvedSpec{}, fmt.Errorf("scene: mine height must be between %.2f and %.0f metres, got %v", mineMinDim, mineMaxDim, spec.Height)
	}

	seed := spec.Seed
	if seed == 0 {
		seed = DefaultMineSeed
	}

	return mineResolvedSpec{
		mineType: mType,
		ore:      ore,
		width:    w,
		depth:    d,
		height:   h,
		seed:     seed,
		oreMat:   oreMat,
	}, nil
}

// mineMeshBuilder extends campMeshBuilder with beam struts, faceted crystals, and jagged rocks.
type mineMeshBuilder struct {
	sceneobject.CampMeshBuilder
}

func (b *mineMeshBuilder) mineAddQuad(p0, p1, p2, p3, n [3]float64) {
	b.AddTri(p0, p1, p2, n)
	b.AddTri(p0, p2, p3, n)
}

func (b *mineMeshBuilder) mineAddRotBox(cx, yBot, cz, sx, sy, sz, yaw float64) {
	cy, syw := math.Cos(yaw), math.Sin(yaw)
	ax := [3]float64{cy, 0, -syw}
	ay := [3]float64{0, 1, 0}
	az := [3]float64{syw, 0, cy}
	b.AddOrientedBox([3]float64{cx, yBot + sy*0.5, cz}, ax, ay, az, sx, sy, sz)
}

// mineAddBeam emits an oriented rectangular beam connecting p0 to p1 with cross-section (thickU, thickV).
func (b *mineMeshBuilder) mineAddBeam(p0, p1 [3]float64, thickU, thickV float64) {
	dx := p1[0] - p0[0]
	dy := p1[1] - p0[1]
	dz := p1[2] - p0[2]
	axis, length := sceneobject.CampNorm([3]float64{dx, dy, dz})
	if length <= 1e-6 || thickU <= 1e-6 || thickV <= 1e-6 {
		return
	}
	uAxis, vAxis := sceneobject.CampBasis(axis)
	center := [3]float64{
		0.5 * (p0[0] + p1[0]),
		0.5 * (p0[1] + p1[1]),
		0.5 * (p0[2] + p1[2]),
	}
	b.AddOrientedBox(center, uAxis, vAxis, axis, thickU, thickV, length)
}

// mineAddRockChunk emits a jagged faceted slate boulder resting firmly at yBot.
func (b *mineMeshBuilder) mineAddRockChunk(cx, yBot, cz, rx, ry, rz float64, rng *sceneprop.PropRNG) {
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
			theta := float64(sl)/float64(slices)*2*math.Pi + float64(st)*0.22
			jitter := 1.0
			if st > 0 && st < stacks {
				jitter = 0.74 + 0.48*rng.Float64()
			} else if st == stacks {
				jitter = 0.85 + 0.25*rng.Float64()
			}
			px := cx + rx*sinP*math.Cos(theta)*jitter
			pz := cz + rz*sinP*math.Sin(theta)*jitter
			rawY := -cosP
			if rawY < -0.50 {
				rawY = -0.50 + (rawY+0.50)*0.20
			}
			py := yBot + (rawY+0.62)/1.62*ry*jitter
			if st == 0 {
				py = yBot
			}
			ring[sl] = [3]float64{px, py, pz}
		}
		if st == stacks {
			// The slices meet in one apex at their mean height, so that the boulder is closed.
			apex := 0.0
			for _, p := range ring {
				apex += p[1] / slices
			}
			for sl := range ring {
				ring[sl] = [3]float64{cx, apex, cz}
			}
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
					[3]float64{p10[0] - p00[0], p10[1] - p00[1], p10[2] - p00[2]},
					[3]float64{p01[0] - p00[0], p01[1] - p00[1], p01[2] - p00[2]},
				))
				b.AddTri(p00, p10, p01, n1)
			}
			if st < stacks-1 {
				n2, _ := sceneobject.CampNorm(sceneobject.CampCross(
					[3]float64{p11[0] - p10[0], p11[1] - p10[1], p11[2] - p10[2]},
					[3]float64{p01[0] - p10[0], p01[1] - p10[1], p01[2] - p10[2]},
				))
				b.AddTri(p10, p11, p01, n2)
			}
		}
	}
}

// mineAddCrystal emits a faceted hexagonal crystal shard growing from base along dir.
func (b *mineMeshBuilder) mineAddCrystal(base, dir [3]float64, length, radius float64, sides int) {
	if sides < 4 {
		sides = 5
	}
	axis, l := sceneobject.CampNorm(dir)
	if l <= 1e-6 || length <= 1e-6 || radius <= 1e-6 {
		return
	}
	uAxis, vAxis := sceneobject.CampBasis(axis)
	shaftLen := length * 0.72
	rMid := radius * 0.88

	ringPt := func(dist, r, ang float64) [3]float64 {
		c, s := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			base[0] + axis[0]*dist + r*(c*uAxis[0]+s*vAxis[0]),
			base[1] + axis[1]*dist + r*(c*uAxis[1]+s*vAxis[1]),
			base[2] + axis[2]*dist + r*(c*uAxis[2]+s*vAxis[2]),
		}
	}

	tip := [3]float64{
		base[0] + axis[0]*length,
		base[1] + axis[1]*length,
		base[2] + axis[2]*length,
	}
	negAxis := [3]float64{-axis[0], -axis[1], -axis[2]}

	for i := 0; i < sides; i++ {
		a0 := float64(i) / float64(sides) * 2 * math.Pi
		a1 := float64(i+1) / float64(sides) * 2 * math.Pi
		b0 := ringPt(0, radius, a0)
		b1 := ringPt(0, radius, a1)
		m0 := ringPt(shaftLen, rMid, a0)
		m1 := ringPt(shaftLen, rMid, a1)

		// Side prism facet.
		ns, _ := sceneobject.CampNorm(sceneobject.CampCross(
			[3]float64{b1[0] - b0[0], b1[1] - b0[1], b1[2] - b0[2]},
			[3]float64{m0[0] - b0[0], m0[1] - b0[1], m0[2] - b0[2]},
		))
		b.mineAddQuad(b0, b1, m1, m0, ns)

		// Pyramidal tip facet.
		nt, _ := sceneobject.CampNorm(sceneobject.CampCross(
			[3]float64{m1[0] - m0[0], m1[1] - m0[1], m1[2] - m0[2]},
			[3]float64{tip[0] - m0[0], tip[1] - m0[1], tip[2] - m0[2]},
		))
		b.AddTri(m0, m1, tip, nt)

		// Base cap.
		b.AddTri(base, b1, b0, negAxis)
	}
}

type mineBuilders struct {
	rock     mineMeshBuilder
	floor    mineMeshBuilder
	timber   mineMeshBuilder
	plank    mineMeshBuilder
	iron     mineMeshBuilder
	ore      mineMeshBuilder
	lantern  mineMeshBuilder
	rope     mineMeshBuilder
	dynamite mineMeshBuilder
	brass    mineMeshBuilder
}

// BuildMine generates a deterministic procedural underground mine asset according to spec.
func BuildMine(spec MineSpec) (*sceneclothedit1.Scene, MineStats, error) {
	norm, err := mineResolveSpec(spec)
	if err != nil {
		return nil, MineStats{}, err
	}

	rng := sceneprop.NewPropRNG(norm.seed)
	var mb mineBuilders

	switch norm.mineType {
	case MineTypePortal:
		mineBuildPortal(&mb, norm.width, norm.depth, norm.height, rng)
	case MineTypeTimberFrame:
		mineBuildTimberFrame(&mb, norm.width, norm.depth, norm.height, rng)
	case MineTypeOreVein:
		mineBuildOreVein(&mb, norm.width, norm.depth, norm.height, rng)
	case MineTypeHoist:
		mineBuildHoist(&mb, norm.width, norm.depth, norm.height, rng)
	case MineTypeOreCartDump:
		mineBuildOreCartDump(&mb, norm.width, norm.depth, norm.height, rng)
	case MineTypeRailSwitch:
		mineBuildRailSwitch(&mb, norm.width, norm.depth, norm.height, rng)
	case MineTypeExplosiveCrate:
		mineBuildExplosiveCrate(&mb, norm.width, norm.depth, norm.height, rng)
	case MineTypeChamber:
		mineBuildChamber(&mb, norm.width, norm.depth, norm.height, rng)
	}

	type mineSlot struct {
		name    string
		builder *mineMeshBuilder
		mat     sceneobject.FurnitureMatDef
	}
	slots := []mineSlot{
		{
			name:    "slate_rock",
			builder: &mb.rock,
			mat:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#454950"), Roughness: 0.92, Metallic: 0.04},
		},
		{
			name:    "rock_floor",
			builder: &mb.floor,
			mat:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#3c3936"), Roughness: 0.95, Metallic: 0.02},
		},
		{
			name:    "mine_timber",
			builder: &mb.timber,
			mat:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#5a3e28"), Roughness: 0.84, Metallic: 0.02},
		},
		{
			name:    "plank_wood",
			builder: &mb.plank,
			mat:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#755537"), Roughness: 0.82, Metallic: 0.02},
		},
		{
			name:    "forged_iron",
			builder: &mb.iron,
			mat:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#32363c"), Roughness: 0.42, Metallic: 0.88},
		},
		{
			name:    "ore_" + norm.ore,
			builder: &mb.ore,
			mat:     norm.oreMat,
		},
		{
			name:    "lantern_glow",
			builder: &mb.lantern,
			mat:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#ffba4e"), Roughness: 0.18, Metallic: 0.0, Emissive: sceneobject.FurnEmissive("#ff9a2e", 3.4)},
		},
		{
			name:    "hemp_rope",
			builder: &mb.rope,
			mat:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#9a8258"), Roughness: 0.90, Metallic: 0.0},
		},
		{
			name:    "dynamite_red",
			builder: &mb.dynamite,
			mat:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#b82b24"), Roughness: 0.62, Metallic: 0.04},
		},
		{
			name:    "brass_fittings",
			builder: &mb.brass,
			mat:     sceneobject.FurnitureMatDef{Color: sceneobject.FurnColor("#b8923a"), Roughness: 0.32, Metallic: 0.86},
		},
	}

	// Ground-align exact minimum Y flush onto Y = 0.
	minY := math.Inf(1)
	for _, sl := range slots {
		for _, p := range sl.builder.Pos {
			minY = min(minY, float64(p.Y))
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
		hasNormals  = true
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
			return nil, MineStats{}, fmt.Errorf("scene: mine %s %s tangents: %w", norm.mineType, sl.name, err)
		}
		if len(mesh.UVs) != len(mesh.Positions) {
			hasUVs = false
		}
		if len(mesh.Normals) != len(mesh.Positions) {
			hasNormals = false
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
		return nil, MineStats{}, fmt.Errorf("scene: mine %q produced no geometry", norm.mineType)
	}

	nodeName := "mine_" + strings.ReplaceAll(norm.mineType, "-", "_")
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, MineStats{}, err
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
	stats := MineStats{
		Type:        norm.mineType,
		Ore:         norm.ore,
		Width:       norm.width,
		Depth:       norm.depth,
		Height:      norm.height,
		Seed:        norm.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Materials:   usedMats,
		Bounds:      bounds,
		HasUVs:      hasUVs,
		HasNormals:  hasNormals,
		HasTangents: hasTangents,
	}
	return sc, stats, nil
}

// ---------------------------------------------------------------------------
// Shared Mining Prop & Structural Sub-Builders
// ---------------------------------------------------------------------------

// mineAddLantern emits a hanging or standing mining oil lantern suspended from topY (hanging=true)
// or resting at baseY (hanging=false).
func mineAddLantern(mb *mineBuilders, cx, refY, cz, scale float64, hanging bool) {
	bodyH := 0.24 * scale
	baseH := 0.055 * scale
	capH := 0.065 * scale
	rad := 0.078 * scale

	var baseY float64
	if hanging {
		chainLen := 0.22 * scale
		mb.iron.AddTube([3]float64{cx, refY, cz}, [3]float64{cx, refY - chainLen, cz}, 0.008*scale, 0.008*scale, 6, true, true)
		mb.iron.AddTorus([3]float64{cx, refY - chainLen - 0.02*scale, cz}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.025*scale, 0.006*scale, 10, 6)
		baseY = refY - chainLen - 0.04*scale - capH - bodyH - baseH
	} else {
		baseY = refY
	}

	// Brass oil reservoir base.
	mb.brass.AddLatheAt(cx, cz, []sceneprop.LatheRing{
		{Y: baseY, R: rad * 1.15},
		{Y: baseY + baseH*0.65, R: rad * 1.22},
		{Y: baseY + baseH, R: rad * 0.95},
	}, 10, true, true)

	// Glowing lantern glass globe.
	glassBot := baseY + baseH
	glassTop := glassBot + bodyH
	mb.lantern.AddLatheAt(cx, cz, []sceneprop.LatheRing{
		{Y: glassBot, R: rad * 0.78},
		{Y: glassBot + bodyH*0.5, R: rad * 0.90},
		{Y: glassTop, R: rad * 0.74},
	}, 10, true, true)

	// Brass hood & chimney vent cap.
	mb.brass.AddLatheAt(cx, cz, []sceneprop.LatheRing{
		{Y: glassTop, R: rad * 1.18},
		{Y: glassTop + capH*0.6, R: rad * 0.78},
		{Y: glassTop + capH, R: rad * 0.42},
	}, 10, true, true)

	// Four forged iron protective cage rods around the glass.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		rx := cx + math.Cos(ang)*rad*1.04
		rz := cz + math.Sin(ang)*rad*1.04
		mb.iron.AddTube([3]float64{rx, glassBot, rz}, [3]float64{rx, glassTop, rz}, 0.007*scale, 0.007*scale, 5, true, true)
	}
	if !hanging {
		// Top bail ring for carrying.
		mb.iron.AddTorus([3]float64{cx, glassTop + capH + 0.03*scale, cz}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.035*scale, 0.007*scale, 10, 6)
	}
}

// mineAddTimberArch emits one modular underground mine support frame centered at (cx, cz).
func mineAddTimberArch(mb *mineBuilders, cx, cz, spanW, frameH, depth, postThick float64, withBrackets, withLagging bool, rng *sceneprop.PropRNG) {
	halfSpan := spanW * 0.5
	batter := spanW * 0.055
	capThick := postThick * 1.08
	capY := frameH - capThick*0.5

	// Sole plates on floor (y=0).
	soleH := postThick * 0.35
	for _, side := range []float64{-1, 1} {
		px := cx + side*(halfSpan-postThick*0.5)
		mb.timber.AddBox(px-postThick*0.75, px+postThick*0.75, 0, soleH, cz-postThick*0.75, cz+postThick*0.75)

		// Upright slightly battered timber post.
		p0 := [3]float64{px, soleH, cz}
		p1 := [3]float64{cx + side*(halfSpan-postThick*0.5-batter), frameH - capThick, cz}
		mb.timber.mineAddBeam(p0, p1, postThick, postThick)

		// Diagonal knee brace between post and cap beam.
		braceDrop := min(frameH*0.28, spanW*0.28)
		braceSpan := min(spanW*0.24, braceDrop*0.95)
		b0 := [3]float64{cx + side*(halfSpan-postThick-batter*0.72), frameH - capThick - braceDrop, cz}
		b1 := [3]float64{cx + side*(halfSpan-postThick-batter-braceSpan), frameH - capThick, cz}
		mb.timber.mineAddBeam(b0, b1, postThick*0.68, postThick*0.72)

		if withBrackets {
			// Forged iron L-bracket and bolts at post-to-cap corner.
			bx := cx + side*(halfSpan-postThick*0.5-batter)
			bt := postThick * 0.14
			mb.iron.AddBox(bx-postThick*0.58, bx+postThick*0.58, frameH-capThick-postThick*0.55, frameH-capThick+postThick*0.55, cz-postThick*0.56-bt, cz-postThick*0.56)
			mb.iron.AddBox(bx-postThick*0.58, bx+postThick*0.58, frameH-capThick-postThick*0.55, frameH-capThick+postThick*0.55, cz+postThick*0.56, cz+postThick*0.56+bt)
			// Iron base strap.
			mb.iron.AddBox(px-postThick*0.58, px+postThick*0.58, soleH, soleH+postThick*0.45, cz-postThick*0.56-bt, cz+postThick*0.56+bt)
		}
	}

	// Heavy horizontal cap beam with slight overhang.
	overhang := postThick * 0.55
	mb.timber.AddBox(
		cx-halfSpan+batter-overhang, cx+halfSpan-batter+overhang,
		capY-capThick*0.5, capY+capThick*0.5,
		cz-postThick*0.54, cz+postThick*0.54,
	)

	if withLagging && depth > postThick*1.2 {
		halfD := depth * 0.5
		plankT := postThick * 0.24
		// Overhead ceiling lagging planks.
		nTop := 6
		usableW := (spanW - 2*batter) * 0.92
		plankW := usableW / float64(nTop) * 0.86
		for i := 0; i < nTop; i++ {
			t := (float64(i) + 0.5) / float64(nTop)
			px := cx - usableW*0.5 + t*usableW
			jitterZ := (rng.Float64() - 0.5) * 0.06
			mb.plank.AddBox(px-plankW*0.5, px+plankW*0.5, frameH, frameH+plankT, cz-halfD+jitterZ, cz+halfD+jitterZ)
		}
		// Side lagging planks along upper half of posts.
		nSide := 4
		for _, side := range []float64{-1, 1} {
			for i := 0; i < nSide; i++ {
				frac := 0.28 + 0.62*float64(i)/float64(nSide-1)
				py := soleH + frac*(frameH-capThick-soleH)
				px := cx + side*(halfSpan-batter*frac+plankT*0.55)
				jitterZ := (rng.Float64() - 0.5) * 0.05
				mb.plank.AddBox(px-plankT*0.5, px+plankT*0.5, py-plankT*1.4, py+plankT*1.4, cz-halfD+jitterZ, cz+halfD+jitterZ)
			}
		}
	}
}

// mineAddRailSegment emits narrow-gauge wooden sleepers and twin forged iron rails from (x0,z0) to (x1,z1).
func mineAddRailSegment(mb *mineBuilders, x0, z0, x1, z1, gauge float64, sleepers int) {
	dx := x1 - x0
	dz := z1 - z0
	length := math.Hypot(dx, dz)
	if length <= 1e-4 {
		return
	}
	dirX, dirZ := dx/length, dz/length
	rightX, rightZ := dirZ, -dirX
	yaw := math.Atan2(dirX, dirZ)

	sleeperH := 0.055
	sleeperW := gauge + 0.42
	sleeperD := 0.11
	if sleepers < 2 {
		sleepers = max(2, int(math.Round(length/0.46)))
	}
	for i := 0; i < sleepers; i++ {
		t := (float64(i) + 0.5) / float64(sleepers)
		sx := x0 + dx*t
		sz := z0 + dz*t
		mb.timber.mineAddRotBox(sx, 0, sz, sleeperW, sleeperH, sleeperD, yaw)
		// Iron rail tie plates on each sleeper.
		for _, side := range []float64{-0.5, 0.5} {
			px := sx + rightX*side*gauge
			pz := sz + rightZ*side*gauge
			mb.iron.mineAddRotBox(px, sleeperH, pz, 0.09, 0.012, 0.09, yaw)
		}
	}

	// Twin forged iron rails resting on sleeper top.
	railY := sleeperH + mineRailHeight*0.5
	for _, side := range []float64{-0.5, 0.5} {
		offX := rightX * side * gauge
		offZ := rightZ * side * gauge
		// Rail base flange & head beam.
		mb.iron.mineAddBeam(
			[3]float64{x0 + offX, sleeperH + 0.012, z0 + offZ},
			[3]float64{x1 + offX, sleeperH + 0.012, z1 + offZ},
			0.055, 0.022,
		)
		mb.iron.mineAddBeam(
			[3]float64{x0 + offX, railY + 0.014, z0 + offZ},
			[3]float64{x1 + offX, railY + 0.014, z1 + offZ},
			0.036, mineRailHeight*0.72,
		)
	}
}

// ---------------------------------------------------------------------------
// 8 Underground Mine Preset Builders
// ---------------------------------------------------------------------------

// 1. mine-portal: timber-framed tunnel entrance arch in rough rock face, cross-beams,
// hanging lantern, warning plank, and narrow-gauge rail stub.
func mineBuildPortal(mb *mineBuilders, w, d, h float64, rng *sceneprop.PropRNG) {
	portalW := w * 0.52
	portalH := h * 0.72
	postT := clampF(portalW*0.085, 0.14, 0.28)
	tunnelD := d * 0.62

	// Packed gravel floor apron inside and extending out in front of the portal.
	mb.floor.AddBox(-w*0.48, w*0.48, 0, 0.04, -tunnelD*0.65, d*0.48)

	// Two timber portal support frames (front entrance + interior frame) with overhead lagging.
	mineAddTimberArch(mb, 0, 0.18*d, portalW, portalH, tunnelD*0.55, postT, true, true, rng)
	mineAddTimberArch(mb, 0, -tunnelD*0.32, portalW*0.98, portalH*0.98, tunnelD*0.45, postT*0.94, true, true, rng)

	// Longitudinal cross-beams tying front and rear portal frames.
	for _, side := range []float64{-1, 1} {
		bx := side * (portalW*0.5 - postT*0.8)
		mb.timber.mineAddBeam(
			[3]float64{bx, portalH - postT*0.5, -tunnelD * 0.45},
			[3]float64{bx, portalH - postT*0.5, 0.18*d + postT*0.6},
			postT*0.75, postT*0.75,
		)
	}

	// Dark recessed rock back wall sealing the tunnel interior.
	mb.rock.AddBox(-portalW*0.52, portalW*0.52, 0.04, portalH+0.15, -tunnelD*0.66, -tunnelD*0.52)

	// Rough rock hillside face flanking left, right, and overarching brow above the portal.
	sideRockW := (w - portalW) * 0.55
	for _, side := range []float64{-1, 1} {
		baseX := side * (portalW*0.5 + sideRockW*0.46)
		mb.rock.mineAddRockChunk(baseX, 0, -0.05*d, sideRockW*0.75, h*0.78, tunnelD*0.66, rng)
		mb.rock.mineAddRockChunk(baseX*0.92, h*0.42, -0.10*d, sideRockW*0.65, h*0.52, tunnelD*0.58, rng)
		mb.rock.mineAddRockChunk(side*(portalW*0.5+sideRockW*0.72), 0, 0.22*d, sideRockW*0.42, h*0.34, d*0.24, rng)
	}
	// Rocky hillside brow cresting over the timber cap beam.
	for i := -2; i <= 2; i++ {
		bx := float64(i) * (w * 0.17)
		browH := (h - portalH) * (1.15 - 0.12*math.Abs(float64(i)))
		mb.rock.mineAddRockChunk(bx, portalH-0.08, -0.12*d, w*0.18, max(0.35, browH), tunnelD*0.58, rng)
	}

	// A couple of small ore crystals peeking from the hillside rock cheek.
	mb.ore.mineAddCrystal([3]float64{-portalW*0.52 - 0.18, h * 0.36, 0.24 * d}, [3]float64{0.3, 0.4, 0.85}, 0.24, 0.065, 5)
	mb.ore.mineAddCrystal([3]float64{-portalW*0.52 - 0.24, h * 0.31, 0.22 * d}, [3]float64{-0.2, 0.5, 0.80}, 0.18, 0.05, 5)

	// Weathered wooden warning plank mounted across the upper front lintel with iron bolts.
	signW := portalW * 0.56
	signH := postT * 1.25
	signY := portalH - postT*0.48
	signZ := 0.18*d + postT*0.62
	mb.plank.AddBox(-signW*0.5, signW*0.5, signY-signH*0.5, signY+signH*0.5, signZ, signZ+0.045)
	// Red danger border strips & iron mounting bolts.
	mb.dynamite.AddBox(-signW*0.46, signW*0.46, signY+signH*0.32, signY+signH*0.42, signZ+0.042, signZ+0.052)
	mb.dynamite.AddBox(-signW*0.46, signW*0.46, signY-signH*0.42, signY-signH*0.32, signZ+0.042, signZ+0.052)
	for _, bx := range []float64{-signW * 0.42, signW * 0.42} {
		mb.iron.AddBox(bx-0.025, bx+0.025, signY-0.025, signY+0.025, signZ+0.04, signZ+0.068)
	}

	// Hanging warm oil lantern suspended from a forged iron hook on the right beam.
	lanternX := portalW*0.5 - postT*1.35
	lanternZ := 0.18*d + postT*0.35
	mb.iron.mineAddBeam(
		[3]float64{portalW*0.5 - postT*0.5, portalH - postT*0.95, lanternZ},
		[3]float64{lanternX, portalH - postT*0.95, lanternZ},
		0.025, 0.025,
	)
	mineAddLantern(mb, lanternX, portalH-postT*0.95, lanternZ, 1.0, true)

	// Narrow-gauge rail stub emerging from the tunnel mouth toward +Z.
	mineAddRailSegment(mb, 0, -tunnelD*0.52, 0, d*0.46, min(mineRailGauge, portalW*0.34), 6)
}

// 2. timber-frame: modular underground mine tunnel support arch with posts, cap beam,
// diagonal knee braces, lagging planks, and forged iron brackets.
func mineBuildTimberFrame(mb *mineBuilders, w, d, h float64, rng *sceneprop.PropRNG) {
	postT := clampF(min(w, h)*0.085, 0.12, 0.28)
	mineAddTimberArch(mb, 0, 0, w, h, d, postT, true, true, rng)
}

// 3. ore-vein: jagged dark rock cluster embedded with crystalline/metallic ore chunks.
func mineBuildOreVein(mb *mineBuilders, w, d, h float64, rng *sceneprop.PropRNG) {
	// Primary host slate rock cluster resting on Y = 0.
	mb.rock.mineAddRockChunk(0, 0, 0, w*0.38, h*0.86, d*0.38, rng)
	mb.rock.mineAddRockChunk(-w*0.24, 0, d*0.12, w*0.26, h*0.62, d*0.28, rng)
	mb.rock.mineAddRockChunk(w*0.25, 0, -d*0.10, w*0.28, h*0.68, d*0.26, rng)
	mb.rock.mineAddRockChunk(w*0.14, 0, d*0.24, w*0.20, h*0.40, d*0.20, rng)
	mb.rock.mineAddRockChunk(-w*0.18, 0, -d*0.22, w*0.22, h*0.48, d*0.22, rng)

	// Scattered slate rubble fragments around the base.
	for i := 0; i < 6; i++ {
		ang := float64(i)/6.0*2*math.Pi + rng.RangeF(-0.25, 0.25)
		dist := rng.RangeF(0.32, 0.48)
		rx := math.Cos(ang) * w * dist
		rz := math.Sin(ang) * d * dist
		mb.rock.mineAddRockChunk(rx, 0, rz, w*rng.RangeF(0.06, 0.11), h*rng.RangeF(0.08, 0.16), d*rng.RangeF(0.06, 0.11), rng)
	}

	// Protruding crystalline / metallic ore shards erupting from the rock faces.
	shardCount := 14
	for i := 0; i < shardCount; i++ {
		ang := float64(i)/float64(shardCount)*2*math.Pi + rng.RangeF(-0.18, 0.18)
		elev := rng.RangeF(0.28, 0.78)
		rFrac := rng.RangeF(0.14, 0.34)
		bx := math.Cos(ang) * w * rFrac
		bz := math.Sin(ang) * d * rFrac
		by := h * elev * 0.72
		dir := [3]float64{
			math.Cos(ang) * rng.RangeF(0.45, 0.95),
			rng.RangeF(0.35, 1.05),
			math.Sin(ang) * rng.RangeF(0.45, 0.95),
		}
		shardLen := min(w, h) * rng.RangeF(0.22, 0.44)
		shardRad := min(w, h) * rng.RangeF(0.045, 0.095)
		sides := 5 + i%2
		mb.ore.mineAddCrystal([3]float64{bx, by, bz}, dir, shardLen, shardRad, sides)
	}
	// Hero crown crystal cluster near the top center.
	mb.ore.mineAddCrystal([3]float64{0, h * 0.58, 0}, [3]float64{0.12, 1.0, 0.08}, h*0.46, min(w, d)*0.095, 6)
	mb.ore.mineAddCrystal([3]float64{-w * 0.08, h * 0.52, d * 0.06}, [3]float64{-0.35, 0.92, 0.25}, h*0.36, min(w, d)*0.075, 6)
}

// 4. mine-hoist: wooden/iron A-frame shaft headframe & hand-crank winch hoist with
// rope drum, pulley wheel, and suspended ore bucket.
func mineBuildHoist(mb *mineBuilders, w, d, h float64, rng *sceneprop.PropRNG) {
	beamT := clampF(min(w, d)*0.065, 0.10, 0.20)
	halfW := w * 0.46
	halfD := d * 0.44
	collarH := beamT * 1.1

	// Timber shaft collar curbing around the shaft opening at Y = 0.
	mb.timber.AddBox(-halfW, halfW, 0, collarH, -halfD, -halfD+beamT*1.3)
	mb.timber.AddBox(-halfW, halfW, 0, collarH, halfD-beamT*1.3, halfD)
	mb.timber.AddBox(-halfW, -halfW+beamT*1.3, 0, collarH, -halfD+beamT*1.3, halfD-beamT*1.3)
	mb.timber.AddBox(halfW-beamT*1.3, halfW, 0, collarH, -halfD+beamT*1.3, halfD-beamT*1.3)
	// Dark shaft floor pit recess inside collar.
	mb.floor.AddBox(-halfW+beamT, halfW-beamT, 0, 0.03, -halfD+beamT, halfD-beamT)

	// A-frame legs on left (-X) and right (+X) sides converging to the crown beam.
	crownY := h - beamT*0.75
	topSpanX := halfW * 0.55
	for _, side := range []float64{-1, 1} {
		bx := side * (halfW - beamT*0.65)
		tx := side * topSpanX
		mb.timber.mineAddBeam([3]float64{bx, collarH, -halfD + beamT*0.65}, [3]float64{tx, crownY, 0}, beamT, beamT)
		mb.timber.mineAddBeam([3]float64{bx, collarH, halfD - beamT*0.65}, [3]float64{tx, crownY, 0}, beamT, beamT)
		// Horizontal side tie midway up each A-frame.
		midY := collarH + (crownY-collarH)*0.48
		midX := 0.5 * (bx + tx)
		midZ := (halfD - beamT*0.65) * 0.52
		mb.timber.mineAddBeam([3]float64{midX, midY, -midZ}, [3]float64{midX, midY, midZ}, beamT*0.75, beamT*0.75)
		// Iron apex gusset plate.
		mb.iron.AddBox(tx-beamT*0.7, tx+beamT*0.7, crownY-beamT*0.9, crownY+beamT*0.5, -beamT*0.8, beamT*0.8)
	}

	// Heavy horizontal crown beam spanning across the A-frame tops.
	mb.timber.AddBox(-topSpanX-beamT*1.2, topSpanX+beamT*1.2, crownY-beamT*0.55, crownY+beamT*0.55, -beamT*0.65, beamT*0.65)

	// Overhead forged iron pulley wheel (sheave) suspended below the crown beam.
	pulleyY := crownY - beamT*1.35
	pulleyR := min(w, h) * 0.105
	// Pulley clevis hanger brackets.
	for _, ox := range []float64{-0.055, 0.055} {
		mb.iron.AddBox(ox-0.014, ox+0.014, pulleyY-0.04, crownY-beamT*0.4, -0.04, 0.04)
	}
	mb.iron.AddTube([3]float64{-0.07, pulleyY, 0}, [3]float64{0.07, pulleyY, 0}, 0.022, 0.022, 10, true, true)
	mb.iron.AddTorus([3]float64{0, pulleyY, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, [3]float64{1, 0, 0}, pulleyR, 0.024, 18, 8)
	// Pulley spokes.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.25
		dy := math.Cos(ang) * pulleyR * 0.92
		dz := math.Sin(ang) * pulleyR * 0.92
		mb.iron.AddTube([3]float64{0, pulleyY - dy, -dz}, [3]float64{0, pulleyY + dy, dz}, 0.012, 0.012, 6, true, true)
	}

	// Hand-crank winch drum mounted on front timber pedestals (+Z side).
	winchZ := halfD * 0.72
	winchY := collarH + h*0.22
	drumHalfW := topSpanX * 0.78
	for _, side := range []float64{-1, 1} {
		px := side * (drumHalfW + beamT*0.55)
		mb.timber.AddBox(px-beamT*0.48, px+beamT*0.48, collarH, winchY+beamT*0.55, winchZ-beamT*0.48, winchZ+beamT*0.48)
		mb.iron.AddBox(px-beamT*0.54, px+beamT*0.54, winchY-0.045, winchY+0.055, winchZ-0.055, winchZ+0.055)
	}
	// Wooden rope drum & iron axle.
	drumR := 0.12
	mb.timber.AddTube([3]float64{-drumHalfW, winchY, winchZ}, [3]float64{drumHalfW, winchY, winchZ}, drumR, drumR, 14, true, true)
	mb.iron.AddTube([3]float64{-drumHalfW - 0.18, winchY, winchZ}, [3]float64{drumHalfW + 0.24, winchY, winchZ}, 0.024, 0.024, 10, true, true)
	// Forged iron crank arm & wooden handle on +X side.
	crankX := drumHalfW + 0.22
	mb.iron.AddTube([3]float64{crankX, winchY, winchZ}, [3]float64{crankX, winchY + 0.26, winchZ + 0.08}, 0.018, 0.018, 8, true, true)
	mb.plank.AddTube([3]float64{crankX, winchY + 0.26, winchZ + 0.08}, [3]float64{crankX + 0.18, winchY + 0.26, winchZ + 0.08}, 0.024, 0.024, 8, true, true)

	// Coiled hemp rope wraps on the drum.
	for k := -4; k <= 4; k++ {
		mb.rope.AddTorus(
			[3]float64{float64(k) * 0.032, winchY, winchZ},
			[3]float64{0, 1, 0}, [3]float64{0, 0, 1}, [3]float64{1, 0, 0},
			drumR+0.014, 0.014, 14, 6,
		)
	}

	// Taut hoist rope from winch drum up to pulley wheel and down to suspended ore bucket.
	bucketBotY := collarH + h*0.18
	bucketH := min(0.46, h*0.15)
	bucketTopY := bucketBotY + bucketH
	mb.rope.AddTube([3]float64{0, winchY + drumR, winchZ}, [3]float64{0, pulleyY + pulleyR*0.2, pulleyR}, 0.016, 0.016, 8, true, true)
	mb.rope.AddTube([3]float64{0, pulleyY - pulleyR*0.1, -pulleyR * 0.15}, [3]float64{0, bucketTopY + 0.22, 0}, 0.016, 0.016, 8, true, true)

	// Suspended wooden ore bucket banded with forged iron hoops and filled with ore chunks.
	bRadBot := min(w, d) * 0.095
	bRadTop := bRadBot * 1.24
	mb.plank.AddLatheAt(0, 0, []sceneprop.LatheRing{
		{Y: bucketBotY, R: bRadBot},
		{Y: bucketTopY, R: bRadTop},
		{Y: bucketTopY, R: bRadTop * 0.88},
		{Y: bucketBotY + 0.04, R: bRadBot * 0.84},
	}, 14, true, true)
	mb.iron.AddTorus([3]float64{0, bucketBotY + bucketH*0.22, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, bRadBot*1.08, 0.012, 16, 6)
	mb.iron.AddTorus([3]float64{0, bucketTopY - bucketH*0.20, 0}, [3]float64{1, 0, 0}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, bRadTop*0.98, 0.012, 16, 6)
	// Iron bail handle arch.
	prev := [3]float64{-bRadTop, bucketTopY, 0}
	for i := 1; i <= 8; i++ {
		ang := math.Pi * (1.0 - float64(i)/8.0)
		cur := [3]float64{math.Cos(ang) * bRadTop, bucketTopY + math.Sin(ang)*0.22, 0}
		mb.iron.AddTube(prev, cur, 0.011, 0.011, 6, true, true)
		prev = cur
	}
	// Ore chunks piled inside the bucket.
	for i := 0; i < 6; i++ {
		ang := float64(i) / 6.0 * 2 * math.Pi
		ox := math.Cos(ang) * bRadTop * 0.36
		oz := math.Sin(ang) * bRadTop * 0.36
		mb.ore.mineAddCrystal([3]float64{ox, bucketTopY - 0.04, oz}, [3]float64{ox * 2, 1.0, oz * 2}, 0.14+rng.RangeF(0, 0.06), 0.045, 5)
	}
}

// 5. ore-cart-dump: wooden ore chute / hopper tipple with support trestle, slanted metal chute,
// and spilled ore pile at base.
func mineBuildOreCartDump(mb *mineBuilders, w, d, h float64, rng *sceneprop.PropRNG) {
	postT := clampF(min(w, d)*0.06, 0.10, 0.18)
	trestleW := w * 0.66
	trestleD := d * 0.44
	trestleZ := -d * 0.18
	deckY := h * 0.56

	// Four timber trestle support posts resting on Y = 0.
	halfTW := trestleW * 0.5
	halfTD := trestleD * 0.5
	corners := [][2]float64{
		{-halfTW, trestleZ - halfTD},
		{halfTW, trestleZ - halfTD},
		{-halfTW, trestleZ + halfTD},
		{halfTW, trestleZ + halfTD},
	}
	for _, c := range corners {
		mb.timber.AddBox(c[0]-postT*0.5, c[0]+postT*0.5, 0, deckY, c[1]-postT*0.5, c[1]+postT*0.5)
	}
	// Horizontal stringers & diagonal X-bracing on left, right, and back bays.
	mb.timber.AddBox(-halfTW-postT*0.6, halfTW+postT*0.6, deckY-postT, deckY, trestleZ-halfTD-postT*0.5, trestleZ-halfTD+postT*0.5)
	mb.timber.AddBox(-halfTW-postT*0.6, halfTW+postT*0.6, deckY-postT, deckY, trestleZ+halfTD-postT*0.5, trestleZ+halfTD+postT*0.5)
	for _, sx := range []float64{-halfTW, halfTW} {
		mb.timber.AddBox(sx-postT*0.5, sx+postT*0.5, deckY-postT, deckY, trestleZ-halfTD, trestleZ+halfTD)
		mb.timber.mineAddBeam([3]float64{sx, postT, trestleZ - halfTD}, [3]float64{sx, deckY - postT, trestleZ + halfTD}, postT*0.55, postT*0.55)
		mb.timber.mineAddBeam([3]float64{sx, postT, trestleZ + halfTD}, [3]float64{sx, deckY - postT, trestleZ - halfTD}, postT*0.55, postT*0.55)
	}
	// Rear X-bracing.
	mb.timber.mineAddBeam([3]float64{-halfTW, postT, trestleZ - halfTD}, [3]float64{halfTW, deckY - postT, trestleZ - halfTD}, postT*0.55, postT*0.55)
	mb.timber.mineAddBeam([3]float64{halfTW, postT, trestleZ - halfTD}, [3]float64{-halfTW, deckY - postT, trestleZ - halfTD}, postT*0.55, postT*0.55)

	// Wooden hopper bin on top of the trestle.
	hopTopY := h
	hopWallT := 0.08
	mb.plank.AddBox(-halfTW, halfTW, deckY, deckY+0.09, trestleZ-halfTD, trestleZ+halfTD)
	// Back, left, and right hopper walls.
	mb.plank.AddBox(-halfTW, halfTW, deckY, hopTopY, trestleZ-halfTD, trestleZ-halfTD+hopWallT)
	mb.plank.AddBox(-halfTW, -halfTW+hopWallT, deckY, hopTopY, trestleZ-halfTD, trestleZ+halfTD)
	mb.plank.AddBox(halfTW-hopWallT, halfTW, deckY, hopTopY, trestleZ-halfTD, trestleZ+halfTD)
	// Front partial wall leaving discharge mouth open at bottom.
	mouthH := (hopTopY - deckY) * 0.48
	mb.plank.AddBox(-halfTW, halfTW, deckY+mouthH, hopTopY, trestleZ+halfTD-hopWallT, trestleZ+halfTD)

	// Forged iron corner straps reinforcing the hopper.
	for _, yFrac := range []float64{0.25, 0.78} {
		sy := deckY + (hopTopY-deckY)*yFrac
		mb.iron.AddBox(-halfTW-0.02, halfTW+0.02, sy-0.035, sy+0.035, trestleZ-halfTD-0.02, trestleZ-halfTD+0.02)
		mb.iron.AddBox(-halfTW-0.02, -halfTW+0.02, sy-0.035, sy+0.035, trestleZ-halfTD, trestleZ+halfTD)
		mb.iron.AddBox(halfTW-0.02, halfTW+0.02, sy-0.035, sy+0.035, trestleZ-halfTD, trestleZ+halfTD)
	}

	// Slanted forged-iron ore chute extending from hopper mouth toward +Z.
	chuteW := trestleW * 0.62
	chuteZ0 := trestleZ + halfTD - 0.12
	chuteZ1 := d * 0.28
	chuteY0 := deckY + 0.05
	chuteY1 := max(0.32, h*0.18)
	mb.iron.mineAddBeam([3]float64{0, chuteY0, chuteZ0}, [3]float64{0, chuteY1, chuteZ1}, chuteW, 0.045)
	// Raised iron side lips along the chute.
	lipH := 0.18
	for _, side := range []float64{-0.5, 0.5} {
		lx := side * (chuteW - 0.03)
		mb.iron.mineAddBeam([3]float64{lx, chuteY0 + lipH*0.5, chuteZ0}, [3]float64{lx, chuteY1 + lipH*0.5, chuteZ1}, 0.035, lipH)
	}
	// Front support struts under the chute lip.
	for _, side := range []float64{-0.45, 0.45} {
		mb.timber.mineAddBeam(
			[3]float64{side * chuteW, 0, chuteZ1 - 0.16},
			[3]float64{side * chuteW, chuteY1 + 0.04, chuteZ1 - 0.16},
			postT*0.65, postT*0.65,
		)
	}
	// Discharge gate lever on the right side of the hopper.
	mb.iron.mineAddBeam(
		[3]float64{halfTW + 0.06, deckY + mouthH*0.6, trestleZ + halfTD},
		[3]float64{halfTW + 0.22, deckY + mouthH*1.35, trestleZ + halfTD + 0.34},
		0.028, 0.028,
	)

	// Ore loaded inside the hopper top.
	for i := 0; i < 8; i++ {
		ox := rng.RangeF(-halfTW*0.65, halfTW*0.65)
		oz := trestleZ + rng.RangeF(-halfTD*0.55, halfTD*0.55)
		mb.ore.mineAddRockChunk(ox, deckY+0.10, oz, 0.22, 0.24, 0.22, rng)
	}

	// Spilled ore & gravel pile resting on Y = 0 at the base of the chute.
	pileZ := chuteZ1 + 0.28
	pileR := min(w*0.36, 0.95)
	mb.floor.mineAddRockChunk(0, 0, pileZ, pileR, 0.34, pileR*0.82, rng)
	mb.rock.mineAddRockChunk(-pileR*0.32, 0, pileZ+0.12, pileR*0.48, 0.26, pileR*0.44, rng)
	mb.rock.mineAddRockChunk(pileR*0.34, 0, pileZ-0.06, pileR*0.42, 0.22, pileR*0.42, rng)
	for i := 0; i < 10; i++ {
		ang := float64(i)/10.0*2*math.Pi + rng.RangeF(-0.2, 0.2)
		dist := rng.RangeF(0.08, pileR*0.68)
		ox := math.Cos(ang) * dist
		oz := pileZ + math.Sin(ang)*dist*0.75
		oy := max(0.04, 0.28*(1.0-dist/(pileR*0.85)))
		mb.ore.mineAddCrystal([3]float64{ox, oy, oz}, [3]float64{math.Cos(ang) * 0.4, 0.9, math.Sin(ang) * 0.4}, rng.RangeF(0.14, 0.26), rng.RangeF(0.04, 0.07), 5)
	}
}

// 6. rail-switch: narrow-gauge mine-cart Y-junction / rail switch with wooden sleepers,
// iron rails, and manual switch lever stand.
func mineBuildRailSwitch(mb *mineBuilders, w, d, h float64, rng *sceneprop.PropRNG) {
	halfD := d * 0.5
	gauge := min(mineRailGauge, w*0.30)
	sleeperH := 0.055
	divergeX := min(w*0.32, d*0.26)

	// Subtle gravel ballast bed resting on Y = 0.
	mb.floor.AddBox(-gauge*0.95, divergeX+gauge*0.95, 0, 0.025, -halfD, halfD)

	// Wooden sleepers widening across the turnout junction.
	nSleepers := max(8, int(math.Round(d/0.40)))
	for i := 0; i < nSleepers; i++ {
		t := (float64(i) + 0.5) / float64(nSleepers)
		sz := -halfD + t*d
		// Turnout begins around t = 0.25 and curves toward +X.
		branchX := 0.0
		if t > 0.25 {
			u := (t - 0.25) / 0.75
			branchX = divergeX * u * u
		}
		xMin := -gauge*0.5 - 0.22
		xMax := branchX + gauge*0.5 + 0.22
		jitter := (rng.Float64() - 0.5) * 0.015
		mb.timber.AddBox(xMin+jitter, xMax+jitter, 0.025, 0.025+sleeperH, sz-0.055, sz+0.055)
	}

	// Straight main line twin iron rails along X = 0.
	railY := 0.025 + sleeperH
	for _, side := range []float64{-0.5, 0.5} {
		rx := side * gauge
		mb.iron.mineAddBeam([3]float64{rx, railY + 0.012, -halfD}, [3]float64{rx, railY + 0.012, halfD}, 0.052, 0.020)
		mb.iron.mineAddBeam([3]float64{rx, railY + 0.042, -halfD}, [3]float64{rx, railY + 0.042, halfD}, 0.034, mineRailHeight*0.72)
	}

	// Curved diverging branch rails from t = 0.22 to t = 1.0.
	segs := 10
	zStart := -halfD + 0.22*d
	zSpan := halfD - zStart
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		z0 := zStart + u0*zSpan
		z1 := zStart + u1*zSpan
		cx0 := divergeX * u0 * u0
		cx1 := divergeX * u1 * u1
		// Tangent perpendicular for rail offset.
		dx := cx1 - cx0
		dz := z1 - z0
		segLen := math.Hypot(dx, dz)
		rightX, rightZ := dz/segLen, -dx/segLen

		for _, side := range []float64{-0.5, 0.5} {
			p0 := [3]float64{cx0 + rightX*side*gauge, railY + 0.042, z0 + rightZ*side*gauge}
			p1 := [3]float64{cx1 + rightX*side*gauge, railY + 0.042, z1 + rightZ*side*gauge}
			mb.iron.mineAddBeam(p0, p1, 0.034, mineRailHeight*0.72)
		}
	}

	// Tie bar connecting the movable switch blades near the point of switch.
	switchZ := zStart + 0.14*zSpan
	standX := -gauge*0.5 - 0.42
	mb.iron.mineAddBeam([3]float64{standX, railY + 0.025, switchZ}, [3]float64{gauge * 0.5, railY + 0.025, switchZ}, 0.028, 0.024)

	// Manual switch lever stand on the -X side.
	standH := max(0.55, h)
	// Extended switch-stand timber sleeper.
	mb.timber.AddBox(standX-0.22, -gauge*0.5, 0.025, 0.025+sleeperH, switchZ-0.14, switchZ+0.14)
	// Cast iron harp housing base.
	mb.iron.AddBox(standX-0.12, standX+0.12, railY, railY+0.16, switchZ-0.10, switchZ+0.10)
	// Slanted throw lever arm.
	leverTop := [3]float64{standX - 0.08, standH, switchZ + 0.16}
	mb.iron.mineAddBeam([3]float64{standX, railY + 0.12, switchZ}, leverTop, 0.028, 0.028)
	// Red weighted ball & target vane at top of switch lever.
	mb.dynamite.AddLatheAt(leverTop[0], leverTop[2], []sceneprop.LatheRing{
		{Y: leverTop[1] - 0.06, R: 0.02},
		{Y: leverTop[1], R: 0.068},
		{Y: leverTop[1] + 0.06, R: 0.02},
	}, 10, true, true)
	mb.dynamite.AddBox(standX-0.02, standX+0.02, railY+0.26, railY+0.44, switchZ-0.09, switchZ+0.09)
	mb.iron.AddTube([3]float64{standX, railY + 0.14, switchZ}, [3]float64{standX, railY + 0.46, switchZ}, 0.016, 0.016, 8, true, true)
}

// 7. explosive-crate: mining dynamite crate, plunger detonator box, pickaxe, and lantern prop cluster.
func mineBuildExplosiveCrate(mb *mineBuilders, w, d, h float64, rng *sceneprop.PropRNG) {
	// Open-slatted wooden dynamite crate positioned slightly left of center.
	crateW := clampF(w*0.44, 0.42, 0.90)
	crateD := clampF(d*0.46, 0.36, 0.78)
	crateH := clampF(h*0.48, 0.34, 0.70)
	cx, cz := -w*0.14, -d*0.04
	postT := 0.045
	slatT := 0.024

	// Crate bottom deck.
	mb.plank.AddBox(cx-crateW*0.5, cx+crateW*0.5, 0, slatT*1.4, cz-crateD*0.5, cz+crateD*0.5)
	// Four corner posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := cx + sx*(crateW*0.5-postT*0.5)
			pz := cz + sz*(crateD*0.5-postT*0.5)
			mb.timber.AddBox(px-postT*0.5, px+postT*0.5, 0, crateH, pz-postT*0.5, pz+postT*0.5)
		}
	}
	// Horizontal side slats (3 tiers).
	for i := 0; i < 3; i++ {
		sy0 := slatT*1.4 + float64(i)*(crateH-slatT*1.4)/3.0 + 0.012
		sy1 := sy0 + (crateH-slatT*1.4)/3.0 - 0.024
		mb.plank.AddBox(cx-crateW*0.5, cx+crateW*0.5, sy0, sy1, cz-crateD*0.5, cz-crateD*0.5+slatT)
		mb.plank.AddBox(cx-crateW*0.5, cx+crateW*0.5, sy0, sy1, cz+crateD*0.5-slatT, cz+crateD*0.5)
		mb.plank.AddBox(cx-crateW*0.5, cx-crateW*0.5+slatT, sy0, sy1, cz-crateD*0.5, cz+crateD*0.5)
		mb.plank.AddBox(cx+crateW*0.5-slatT, cx+crateW*0.5, sy0, sy1, cz-crateD*0.5, cz+crateD*0.5)
	}
	// Propped lid plank resting askew on the rear edge of the crate.
	mb.plank.mineAddRotBox(cx-crateW*0.08, crateH, cz-crateD*0.26, crateW*0.92, slatT, crateD*0.48, 0.18)

	// Bundled red dynamite sticks packed upright & stacked inside the crate.
	stickR := 0.024
	stickH := crateH * 0.72
	for row := 0; row < 2; row++ {
		for col := 0; col < 4; col++ {
			sx := cx - crateW*0.28 + float64(col)*crateW*0.18 + rng.RangeF(-0.008, 0.008)
			sz := cz + crateD*0.06 + float64(row)*crateD*0.18 + rng.RangeF(-0.008, 0.008)
			mb.dynamite.AddTube([3]float64{sx, slatT * 1.4, sz}, [3]float64{sx, slatT*1.4 + stickH, sz}, stickR, stickR, 8, true, true)
			// Short hemp fuse on each stick.
			mb.rope.AddTube([3]float64{sx, slatT*1.4 + stickH, sz}, [3]float64{sx + 0.015, slatT*1.4 + stickH + 0.06, sz + 0.01}, 0.005, 0.005, 5, true, true)
		}
	}
	// Iron binding band around a loose bundle resting on the ground in front of the crate.
	bx, bz := cx+crateW*0.18, cz+crateD*0.5+0.14
	for k := -1; k <= 1; k++ {
		mb.dynamite.AddTube([3]float64{bx - 0.14, stickR + float64(scenesculpt.AbsInt(k))*0.004, bz + float64(k)*0.042}, [3]float64{bx + 0.14, stickR + float64(scenesculpt.AbsInt(k))*0.004, bz + float64(k)*0.042}, stickR, stickR, 8, true, true)
	}
	mb.iron.AddBox(bx-0.02, bx+0.02, 0.002, stickR*2.1, bz-0.072, bz+0.072)

	// Plunger detonator box (blasting machine) to the right of the crate.
	detW := clampF(w*0.19, 0.22, 0.36)
	detD := clampF(d*0.22, 0.18, 0.32)
	detH := clampF(h*0.36, 0.28, 0.48)
	dx, dz := cx+crateW*0.5+detW*0.85, cz+0.06
	mb.timber.AddBox(dx-detW*0.5, dx+detW*0.5, 0, detH, dz-detD*0.5, dz+detD*0.5)
	// Iron corner trim on detonator box.
	mb.iron.AddBox(dx-detW*0.52, dx+detW*0.52, 0, 0.035, dz-detD*0.52, dz+detD*0.52)
	mb.iron.AddBox(dx-detW*0.52, dx+detW*0.52, detH-0.035, detH, dz-detD*0.52, dz+detD*0.52)
	// Brass binding posts & iron T-handle plunger rod.
	for _, bxOff := range []float64{-detW * 0.28, detW * 0.28} {
		mb.brass.AddTube([3]float64{dx + bxOff, detH, dz + detD*0.22}, [3]float64{dx + bxOff, detH + 0.045, dz + detD*0.22}, 0.015, 0.015, 8, true, true)
	}
	plungerTop := detH + detH*0.62
	mb.iron.AddTube([3]float64{dx, detH, dz}, [3]float64{dx, plungerTop, dz}, 0.016, 0.016, 8, true, true)
	mb.plank.AddTube([3]float64{dx - detW*0.42, plungerTop, dz}, [3]float64{dx + detW*0.42, plungerTop, dz}, 0.022, 0.022, 8, true, true)

	// Mining pickaxe leaning against the left side of the crate.
	pickBase := [3]float64{cx - crateW*0.5 - 0.22, 0.02, cz + crateD*0.28}
	pickHead := [3]float64{cx - crateW*0.5 + 0.02, min(h*0.92, crateH+0.42), cz - crateD*0.08}
	mb.plank.AddTube(pickBase, pickHead, 0.022, 0.020, 8, true, true)
	// Forged iron eye collar & curved double-pointed pick head.
	mb.iron.AddBox(pickHead[0]-0.045, pickHead[0]+0.045, pickHead[1]-0.045, pickHead[1]+0.045, pickHead[2]-0.045, pickHead[2]+0.045)
	mb.iron.AddTube(pickHead, [3]float64{pickHead[0] - 0.14, pickHead[1] - 0.08, pickHead[2] - 0.24}, 0.030, 0.006, 6, true, true)
	mb.iron.AddTube(pickHead, [3]float64{pickHead[0] + 0.12, pickHead[1] - 0.06, pickHead[2] + 0.24}, 0.030, 0.008, 6, true, true)

	// Standing warm mining lantern resting beside the detonator.
	mineAddLantern(mb, dx-detW*0.15, 0, dz+detD*0.5+0.16, 0.92, false)
}

// 8. mine-chamber: complete miniature underground mine shaft diorama combining rock floor,
// timber support frames, narrow-gauge rails, glowing ore veins, and lantern lighting.
func mineBuildChamber(mb *mineBuilders, w, d, h float64, rng *sceneprop.PropRNG) {
	halfW := w * 0.5
	halfD := d * 0.5
	shaftW := w * 0.64
	shaftH := h * 0.80
	postT := clampF(shaftW*0.055, 0.14, 0.24)

	// Uneven packed rock floor slab.
	mb.floor.AddBox(-halfW, halfW, 0, 0.08, -halfD, halfD)

	// Rough jagged slate side walls and vaulted rock back wall (front +Z open for diorama viewing).
	nWallBays := 4
	wallW := (w - shaftW) * 0.52
	for i := 0; i < nWallBays; i++ {
		zPos := -halfD + (float64(i)+0.5)/float64(nWallBays)*d
		for _, side := range []float64{-1, 1} {
			wx := side * (shaftW*0.5 + wallW*0.44)
			mb.rock.mineAddRockChunk(wx, 0.04, zPos, wallW*0.72, h*0.62, d/float64(nWallBays)*0.68, rng)
			mb.rock.mineAddRockChunk(wx*0.96, h*0.46, zPos, wallW*0.64, h*0.54, d/float64(nWallBays)*0.64, rng)
		}
		// Overhead cavern ceiling rock crown.
		mb.rock.mineAddRockChunk(0, shaftH+0.04, zPos, shaftW*0.60, (h-shaftH)*1.15, d/float64(nWallBays)*0.62, rng)
	}
	// Back rock wall sealing -Z end.
	mb.rock.AddBox(-halfW, halfW, 0.04, h*0.92, -halfD, -halfD+0.42)
	mb.rock.mineAddRockChunk(0, 0.06, -halfD+0.36, shaftW*0.44, shaftH*0.72, 0.52, rng)

	// Three evenly spaced modular timber support frames along the chamber depth.
	frameZs := []float64{-d * 0.30, 0, d * 0.30}
	for idx, fz := range frameZs {
		mineAddTimberArch(mb, 0, fz, shaftW, shaftH, d*0.28, postT, true, true, rng)
		// Hang warm oil lanterns alternating left and right on the frames.
		side := 1.0
		if idx%2 == 1 {
			side = -1.0
		}
		lx := side * (shaftW*0.5 - postT*1.45)
		mb.iron.mineAddBeam(
			[3]float64{side * (shaftW*0.5 - postT*0.5), shaftH - postT*1.05, fz},
			[3]float64{lx, shaftH - postT*1.05, fz},
			0.024, 0.024,
		)
		mineAddLantern(mb, lx, shaftH-postT*1.05, fz, 0.95, true)
	}

	// Narrow-gauge rails running straight through the center of the chamber floor.
	mineAddRailSegment(mb, 0, -halfD+0.55, 0, halfD-0.12, min(mineRailGauge, shaftW*0.28), max(8, int(math.Round(d/0.55))))

	// Embedded ore veins protruding from both left and right rock walls.
	oreSpots := []struct {
		x, y, z float64
		dir     [3]float64
	}{
		{-shaftW*0.48 - 0.05, shaftH * 0.34, -d * 0.16, [3]float64{0.85, 0.40, 0.15}},
		{-shaftW*0.48 - 0.02, shaftH * 0.52, d * 0.14, [3]float64{0.80, 0.35, -0.20}},
		{shaftW*0.48 + 0.05, shaftH * 0.40, -d * 0.06, [3]float64{-0.85, 0.45, 0.18}},
		{shaftW*0.48 + 0.04, shaftH * 0.28, d * 0.22, [3]float64{-0.82, 0.50, -0.15}},
		{0, shaftH * 0.46, -halfD + 0.56, [3]float64{0.15, 0.38, 0.90}},
	}
	for _, sp := range oreSpots {
		for k := 0; k < 3; k++ {
			off := [3]float64{
				sp.x + rng.RangeF(-0.14, 0.14),
				sp.y + rng.RangeF(-0.14, 0.14),
				sp.z + rng.RangeF(-0.18, 0.18),
			}
			dir := [3]float64{
				sp.dir[0] + rng.RangeF(-0.22, 0.22),
				sp.dir[1] + rng.RangeF(-0.18, 0.28),
				sp.dir[2] + rng.RangeF(-0.22, 0.22),
			}
			mb.ore.mineAddCrystal(off, dir, rng.RangeF(0.24, 0.42), rng.RangeF(0.055, 0.09), 5+k%2)
		}
	}

	// Small supply crate & spilled ore mound tucked beside the right wall.
	crateX := shaftW*0.5 - postT - 0.38
	crateZ := d * 0.16
	mb.plank.AddBox(crateX-0.24, crateX+0.24, 0.08, 0.52, crateZ-0.22, crateZ+0.22)
	mb.iron.AddBox(crateX-0.25, crateX+0.25, 0.10, 0.14, crateZ-0.23, crateZ+0.23)
	mb.iron.AddBox(crateX-0.25, crateX+0.25, 0.44, 0.48, crateZ-0.23, crateZ+0.23)
}

func mineTitleForType(mineType string) string {
	parts := strings.Split(mineType, "-")
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

// ---------------------------------------------------------------------------
// Optional Ready-to-Render NSGo Game Scene (.scene.yaml)
// ---------------------------------------------------------------------------

// BuildMineSceneYAML constructs and validates a ready-to-render NSGo Game version-4
// SceneDoc referencing glbRef, framed with moody underground lantern lighting.
func BuildMineSceneYAML(glbRef string, stats MineStats) ([]byte, error) {
	cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
	cy := 0.5 * (stats.Bounds.Min[1] + stats.Bounds.Max[1])
	cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])
	spanX := max(0.5, stats.Bounds.Max[0]-stats.Bounds.Min[0])
	spanY := max(0.5, stats.Bounds.Max[1]-stats.Bounds.Min[1])
	spanZ := max(0.5, stats.Bounds.Max[2]-stats.Bounds.Min[2])
	diagSpan := math.Sqrt(spanX*spanX + spanY*spanY + spanZ*spanZ)

	// Hero 3/4 front-right camera framing the underground prop cleanly.
	camX := cx + diagSpan*0.62
	camY := max(cy+spanY*0.32, diagSpan*0.36)
	camZ := cz + diagSpan*0.95
	camPitch, camYaw := scenebiome.LookAtEuler(camX, camY, camZ, cx, cy, cz)

	// Closer detail camera from the opposite front-left angle.
	detX := cx - diagSpan*0.52
	detY := max(cy+spanY*0.18, 0.85)
	detZ := cz + diagSpan*0.72
	detPitch, detYaw := scenebiome.LookAtEuler(detX, detY, detZ, cx, cy*0.92, cz)

	fov := float32(45)
	near := float32(0.05)
	far := float32(math.Max(150, diagSpan*25))
	lanternIntensity := float32(3.6)

	title := mineTitleForType(stats.Type)
	doc := &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    title,
		Layers: []sceneformat.LayerDoc{
			{
				Name: "main",
				Objects: []sceneformat.ObjectDoc{
					{
						ID:   "mine_cam",
						Name: "Mine Hero Camera",
						X:    scenebiome.RoundF32Signed(camX),
						Y:    scenebiome.RoundF32Signed(camY),
						PosZ: scenebiome.RoundF32Signed(camZ),
						RotX: scenebiome.RoundF32Signed(camPitch),
						RotY: scenebiome.RoundF32Signed(camYaw),
						Camera: &sceneformat.Camera3DDoc{
							FOV:     &fov,
							Near:    &near,
							Far:     &far,
							Current: true,
						},
					},
					{
						ID:   "detail_cam",
						Name: "Mine Detail Camera",
						X:    scenebiome.RoundF32Signed(detX),
						Y:    scenebiome.RoundF32Signed(detY),
						PosZ: scenebiome.RoundF32Signed(detZ),
						RotX: scenebiome.RoundF32Signed(detPitch),
						RotY: scenebiome.RoundF32Signed(detYaw),
						Camera: &sceneformat.Camera3DDoc{
							FOV:  &fov,
							Near: &near,
							Far:  &far,
						},
					},
					{
						ID:     "mine_asset",
						Name:   title,
						Groups: []string{"mine", stats.Type, stats.Ore},
						Model:  glbRef,
					},
				},
			},
		},
	}

	if _, err := scenelighting.ApplyMood(doc, "dungeon", scenelighting.MoodOptions{Intensity: 1.10, Fog: 0.38}); err != nil {
		return nil, fmt.Errorf("scene: apply mine mood: %w", err)
	}
	doc.Layers[0].Objects = append(doc.Layers[0].Objects, sceneformat.ObjectDoc{
		ID:   "lantern_light",
		Name: "Underground Lantern Light",
		X:    scenebiome.RoundF32Signed(cx + spanX*0.35),
		Y:    scenebiome.RoundF32Signed(max(stats.Bounds.Max[1]*0.78, 1.2)),
		PosZ: scenebiome.RoundF32Signed(cz + spanZ*0.42),
		Light: &sceneformat.LightDoc{
			Kind:      "point",
			Color:     "#ffaa44",
			Intensity: &lanternIntensity,
		},
	})
	if err := sceneformat.Validate(doc); err != nil {
		return nil, fmt.Errorf("scene: validate mine scene: %w", err)
	}
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("scene: encode mine scene: %w", err)
	}
	return encoded, nil
}
