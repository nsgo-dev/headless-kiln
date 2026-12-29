package authormeshweld

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mwflDefaultPreset     = "cliff"
	mwflDefaultWidth      = 4.5
	mwflDefaultHeight     = 6.0
	mwflDefaultDepth      = 4.5
	mwflDefaultTiers      = 3
	mwflDefaultPoolRadius = 2.0
	mwflDefaultFoamAmount = 0.7
	mwflDefaultSegments   = 20
	mwflDefaultSeed       = int64(1)
	mwflDefaultRockColor  = "#464b50"
	mwflDefaultWaterColor = "#2c7da0"
	mwflDefaultFoamColor  = "#e6f2f8"
	mwflDefaultMossColor  = "#3f6b3a"

	mwflMinTiers    = 1
	mwflMaxTiers    = 8
	mwflMinSegments = 8
	mwflMaxSegments = 64
)

// MeshWaterfallOptions configures BuildMeshWaterfall and WriteMeshWaterfallGLB.
type MeshWaterfallOptions struct {
	Preset     string
	Width      float64
	Height     float64
	Depth      float64
	Tiers      int
	PoolRadius float64
	FoamAmount float64
	Segments   int
	Seed       int64
	RockColor  string
	WaterColor string
	FoamColor  string
	MossColor  string
}

// DefaultMeshWaterfallOptions returns the default procedural waterfall environment mesh options.
func DefaultMeshWaterfallOptions() MeshWaterfallOptions {
	return MeshWaterfallOptions{
		Preset:     mwflDefaultPreset,
		Width:      mwflDefaultWidth,
		Height:     mwflDefaultHeight,
		Depth:      mwflDefaultDepth,
		Tiers:      mwflDefaultTiers,
		PoolRadius: mwflDefaultPoolRadius,
		FoamAmount: mwflDefaultFoamAmount,
		Segments:   mwflDefaultSegments,
		Seed:       mwflDefaultSeed,
		RockColor:  mwflDefaultRockColor,
		WaterColor: mwflDefaultWaterColor,
		FoamColor:  mwflDefaultFoamColor,
		MossColor:  mwflDefaultMossColor,
	}
}

// MeshWaterfallReport summarizes a BuildMeshWaterfall or WriteMeshWaterfallGLB run.
type MeshWaterfallReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Width      float64    `json:"width"`
	Height     float64    `json:"height"`
	Depth      float64    `json:"depth"`
	Tiers      int        `json:"tiers"`
	PoolRadius float64    `json:"poolRadius"`
	FoamAmount float64    `json:"foamAmount"`
	Segments   int        `json:"segments"`
	Seed       int64      `json:"seed"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type mwflNormalizedOpts struct {
	preset     string
	width      float64
	height     float64
	depth      float64
	tiers      int
	poolRadius float64
	foamAmount float64
	segments   int
	seed       int64
	rockColor  [3]float64
	waterColor [3]float64
	foamColor  [3]float64
	mossColor  [3]float64
}

func mwflNormalizeOptions(opts MeshWaterfallOptions) (mwflNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mwflDefaultPreset
	}
	switch preset {
	case "cliff", "tiered", "cave", "frozen", "arcane":
	default:
		return mwflNormalizedOpts{}, fmt.Errorf("gen mesh waterfall: unsupported preset %q (want cliff, tiered, cave, frozen, or arcane)", opts.Preset)
	}

	if !mwflIsFinite(opts.Width) || opts.Width <= 0 {
		return mwflNormalizedOpts{}, fmt.Errorf("gen mesh waterfall: width must be finite and > 0, got %v", opts.Width)
	}
	if !mwflIsFinite(opts.Height) || opts.Height <= 0 {
		return mwflNormalizedOpts{}, fmt.Errorf("gen mesh waterfall: height must be finite and > 0, got %v", opts.Height)
	}
	if !mwflIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mwflNormalizedOpts{}, fmt.Errorf("gen mesh waterfall: depth must be finite and > 0, got %v", opts.Depth)
	}
	if opts.Tiers < mwflMinTiers || opts.Tiers > mwflMaxTiers {
		return mwflNormalizedOpts{}, fmt.Errorf("gen mesh waterfall: tiers must be in [%d, %d], got %d", mwflMinTiers, mwflMaxTiers, opts.Tiers)
	}
	if !mwflIsFinite(opts.PoolRadius) || opts.PoolRadius <= 0 {
		return mwflNormalizedOpts{}, fmt.Errorf("gen mesh waterfall: pool-radius must be finite and > 0, got %v", opts.PoolRadius)
	}
	if !mwflIsFinite(opts.FoamAmount) || opts.FoamAmount < 0 || opts.FoamAmount > 1 {
		return mwflNormalizedOpts{}, fmt.Errorf("gen mesh waterfall: foam-amount must be in [0, 1], got %v", opts.FoamAmount)
	}
	if opts.Segments < mwflMinSegments || opts.Segments > mwflMaxSegments {
		return mwflNormalizedOpts{}, fmt.Errorf("gen mesh waterfall: segments must be in [%d, %d], got %d", mwflMinSegments, mwflMaxSegments, opts.Segments)
	}

	rawRock := strings.TrimSpace(opts.RockColor)
	if rawRock == "" {
		rawRock = mwflDefaultRockColor
	}
	rockColor, err := mwflParseHexRGBLinear(rawRock)
	if err != nil {
		return mwflNormalizedOpts{}, diag.Usagef("-rock-color: %v", err)
	}

	rawWater := strings.TrimSpace(opts.WaterColor)
	if rawWater == "" {
		rawWater = mwflDefaultWaterColor
	}
	waterColor, err := mwflParseHexRGBLinear(rawWater)
	if err != nil {
		return mwflNormalizedOpts{}, diag.Usagef("-water-color: %v", err)
	}

	rawFoam := strings.TrimSpace(opts.FoamColor)
	if rawFoam == "" {
		rawFoam = mwflDefaultFoamColor
	}
	foamColor, err := mwflParseHexRGBLinear(rawFoam)
	if err != nil {
		return mwflNormalizedOpts{}, diag.Usagef("-foam-color: %v", err)
	}

	rawMoss := strings.TrimSpace(opts.MossColor)
	if rawMoss == "" {
		rawMoss = mwflDefaultMossColor
	}
	mossColor, err := mwflParseHexRGBLinear(rawMoss)
	if err != nil {
		return mwflNormalizedOpts{}, diag.Usagef("-moss-color: %v", err)
	}

	return mwflNormalizedOpts{
		preset:     preset,
		width:      opts.Width,
		height:     opts.Height,
		depth:      opts.Depth,
		tiers:      opts.Tiers,
		poolRadius: opts.PoolRadius,
		foamAmount: opts.FoamAmount,
		segments:   opts.Segments,
		seed:       opts.Seed,
		rockColor:  rockColor,
		waterColor: waterColor,
		foamColor:  foamColor,
		mossColor:  mossColor,
	}, nil
}

// BuildMeshWaterfall constructs a deterministic procedural waterfall environment model.
func BuildMeshWaterfall(opts MeshWaterfallOptions) (*scenemodel.Built, MeshWaterfallReport, error) {
	cfg, err := mwflNormalizeOptions(opts)
	if err != nil {
		return nil, MeshWaterfallReport{}, err
	}

	rock := &mwflSubmesh{}
	water := &mwflSubmesh{}
	foam := &mwflSubmesh{}
	trim := &mwflSubmesh{}
	rng := mwflNewRNG(cfg.seed)

	switch cfg.preset {
	case "cliff":
		mwflBuildCliff(cfg, rng, rock, water, foam, trim)
	case "tiered":
		mwflBuildTiered(cfg, rng, rock, water, foam, trim)
	case "cave":
		mwflBuildCave(cfg, rng, rock, water, foam, trim)
	case "frozen":
		mwflBuildFrozen(cfg, rng, rock, water, foam, trim)
	case "arcane":
		mwflBuildArcane(cfg, rng, rock, water, foam, trim)
	}

	rockMat, waterMat, foamMat, trimMat := mwflMaterialsForPreset(cfg)

	type partSpec struct {
		mesh *mwflSubmesh
		mat  scenemodel.Material
	}
	specs := []partSpec{
		{mesh: rock, mat: rockMat},
		{mesh: water, mat: waterMat},
		{mesh: foam, mat: foamMat},
		{mesh: trim, mat: trimMat},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, s := range specs {
		if len(s.mesh.positions) == 0 || len(s.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("waterfall")
	if err := root.AddChild(node); err != nil {
		return nil, MeshWaterfallReport{}, fmt.Errorf("gen mesh waterfall: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"waterfall": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "waterfall",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
		for _, v := range p.Mesh.Positions {
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			if x < bMin[0] {
				bMin[0] = x
			}
			if y < bMin[1] {
				bMin[1] = y
			}
			if z < bMin[2] {
				bMin[2] = z
			}
			if x > bMax[0] {
				bMax[0] = x
			}
			if y > bMax[1] {
				bMax[1] = y
			}
			if z > bMax[2] {
				bMax[2] = z
			}
		}
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := MeshWaterfallReport{
		Preset:     cfg.preset,
		Width:      cfg.width,
		Height:     cfg.height,
		Depth:      cfg.depth,
		Tiers:      cfg.tiers,
		PoolRadius: cfg.poolRadius,
		FoamAmount: cfg.foamAmount,
		Segments:   cfg.segments,
		Seed:       cfg.seed,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  mwflCleanVec3(bMin),
		BoundsMax:  mwflCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshWaterfallGLB generates a procedural waterfall environment mesh and writes it atomically to outPath.
func WriteMeshWaterfallGLB(outPath string, opts MeshWaterfallOptions) (MeshWaterfallReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshWaterfallReport{}, errors.New("gen mesh waterfall: output path is required")
	}

	built, rep, err := BuildMeshWaterfall(opts)
	if err != nil {
		return MeshWaterfallReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshWaterfallReport{}, fmt.Errorf("gen mesh waterfall: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshWaterfallReport{}, fmt.Errorf("gen mesh waterfall: mkdir: %w", err)
	}
	if err := mwflWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshWaterfallReport{}, fmt.Errorf("gen mesh waterfall: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mwflMaterialsForPreset(cfg mwflNormalizedOpts) (scenemodel.Material, scenemodel.Material, scenemodel.Material, scenemodel.Material) {
	rockMat := scenemodel.Material{
		Name:        "waterfall_rock",
		DoubleSided: true,
		BaseColor: math3d.Vec4{
			X: float32(cfg.rockColor[0]),
			Y: float32(cfg.rockColor[1]),
			Z: float32(cfg.rockColor[2]),
			W: 1.0,
		},
		Roughness:          0.52,
		Metallic:           0.04,
		Clearcoat:          0.25,
		ClearcoatRoughness: 0.35,
	}

	waterMat := scenemodel.Material{
		Name: "waterfall_water",
		BaseColor: math3d.Vec4{
			X: float32(cfg.waterColor[0]),
			Y: float32(cfg.waterColor[1]),
			Z: float32(cfg.waterColor[2]),
			W: 0.88,
		},
		Roughness:          0.08,
		Metallic:           0.0,
		Clearcoat:          0.90,
		ClearcoatRoughness: 0.06,
		Transmission:       0.32,
		IOR:                1.333,
		DoubleSided:        true,
	}

	foamMat := scenemodel.Material{
		Name: "waterfall_foam",
		BaseColor: math3d.Vec4{
			X: float32(cfg.foamColor[0]),
			Y: float32(cfg.foamColor[1]),
			Z: float32(cfg.foamColor[2]),
			W: 1.0,
		},
		Roughness: 0.78,
		Metallic:  0.0,
	}

	trimMat := scenemodel.Material{
		Name: "waterfall_moss",
		BaseColor: math3d.Vec4{
			X: float32(cfg.mossColor[0]),
			Y: float32(cfg.mossColor[1]),
			Z: float32(cfg.mossColor[2]),
			W: 1.0,
		},
		Roughness: 0.84,
		Metallic:  0.0,
	}

	switch cfg.preset {
	case "frozen":
		rockMat.Roughness = 0.62
		rockMat.Clearcoat = 0.35
		waterMat.Name = "waterfall_ice"
		waterMat.Roughness = 0.12
		waterMat.Clearcoat = 0.95
		waterMat.ClearcoatRoughness = 0.08
		waterMat.Transmission = 0.48
		waterMat.IOR = 1.31
		foamMat.Name = "waterfall_frost"
		foamMat.Roughness = 0.65
		trimMat.Name = "waterfall_snow"
		// Blend snow trim brightly toward frost/snow luminance while preserving user tint.
		trimMat.BaseColor = math3d.Vec4{
			X: float32(0.78 + 0.22*cfg.mossColor[0]),
			Y: float32(0.84 + 0.16*cfg.mossColor[1]),
			Z: float32(0.90 + 0.10*cfg.mossColor[2]),
			W: 1.0,
		}
		trimMat.Roughness = 0.74
	case "arcane":
		rockMat.Name = "waterfall_obsidian"
		rockMat.Roughness = 0.38
		rockMat.Metallic = 0.18
		rockMat.Clearcoat = 0.40
		waterMat.Name = "waterfall_mana"
		waterMat.Roughness = 0.10
		waterMat.Transmission = 0.25
		waterMat.Emissive = math3d.Vec3{
			X: float32(cfg.waterColor[0]*0.85 + 0.12),
			Y: float32(cfg.waterColor[1]*1.15 + 0.18),
			Z: float32(cfg.waterColor[2]*1.35 + 0.25),
		}
		foamMat.Name = "waterfall_arcane_mist"
		foamMat.Roughness = 0.55
		foamMat.Emissive = math3d.Vec3{
			X: float32(cfg.foamColor[0] * 0.45),
			Y: float32(cfg.foamColor[1] * 0.65),
			Z: float32(cfg.foamColor[2] * 0.85),
		}
		trimMat.Name = "waterfall_runes"
		trimMat.Roughness = 0.28
		trimMat.Metallic = 0.32
		trimMat.Emissive = math3d.Vec3{
			X: float32(cfg.mossColor[0]*0.75 + 0.28),
			Y: float32(cfg.mossColor[1]*0.55 + 0.12),
			Z: float32(cfg.mossColor[2]*1.25 + 0.55),
		}
	case "cave":
		rockMat.Roughness = 0.46
		rockMat.Clearcoat = 0.38
		trimMat.Roughness = 0.80
	}

	return rockMat, waterMat, foamMat, trimMat
}

// mwflSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mwflSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mwflSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mwflNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mwflSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mwflSubmesh) AddFlatQuad(a, b, c, d mwflVec3, ua, va, ub, vb, uc, vc, ud, vd float64) {
	n := mwflUnit(mwflCross(mwflSub(b, a), mwflSub(c, a)))
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, ua, va)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, ub, vb)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, uc, vc)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, ud, vd)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

type mwflVec3 struct {
	x, y, z float64
}

func mwflAdd(a, b mwflVec3) mwflVec3 { return mwflVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mwflSub(a, b mwflVec3) mwflVec3 { return mwflVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mwflScale(a mwflVec3, s float64) mwflVec3 { return mwflVec3{a.x * s, a.y * s, a.z * s} }

func mwflLerp(a, b mwflVec3, t float64) mwflVec3 {
	return mwflVec3{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, a.z + (b.z-a.z)*t}
}

func mwflCross(a, b mwflVec3) mwflVec3 {
	return mwflVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mwflUnit(a mwflVec3) mwflVec3 {
	nx, ny, nz := mwflNormalize3(a.x, a.y, a.z)
	return mwflVec3{nx, ny, nz}
}

func mwflOrthoBasis(axis mwflVec3) (mwflVec3, mwflVec3, mwflVec3) {
	w := mwflUnit(axis)
	ref := mwflVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mwflVec3{1, 0, 0}
	}
	u := mwflUnit(mwflCross(ref, w))
	v := mwflUnit(mwflCross(w, u))
	return u, v, w
}

// mwflBuildCliff builds a tall sculpted rock cliff face with an upper stream lip,
// curved falling water ribbon sheet, splash mist/foam mound, and lower rock-rimmed plunge pool.
func mwflBuildCliff(cfg mwflNormalizedOpts, rng *mwflRNG, rock, water, foam, trim *mwflSubmesh) {
	W, H, D := cfg.width, cfg.height, cfg.depth
	segs := cfg.segments
	poolR := cfg.poolRadius

	cliffZFront := -0.18 * D
	cliffZBack := -0.50 * D
	lipY := 0.89 * H
	streamW := 0.34 * W
	poolZ := cliffZFront + poolR*0.62
	poolY := 0.06 * H

	// Main sculpted cliff wall with carved central stream notch at the top.
	mwflAddCliffBlock(rock, W, H, cliffZBack, cliffZFront, segs, cfg.seed, func(u, v float64) (float64, float64) {
		// u in [-1, 1] across width, v in [0, 1] bottom to top.
		centerDist := math.Abs(u)
		// Slight forward overhang near crest, wider rocky talus base at bottom.
		zPush := 0.14*D*(1.0-v)*(1.0-v) + 0.06*D*math.Sin(v*math.Pi)
		// Carved channel recess down the center where the waterfall drops.
		notchMask := mwflSmoothstep(0.42, 0.14, centerDist)
		zPush -= 0.10 * D * notchMask * (0.35 + 0.65*v)
		// Horizontal rock strata ridges.
		strata := 0.035 * D * math.Sin(v*14.0+mwflFBM2(u*2.5, v*3.0, cfg.seed)*2.2)
		fissure := 0.055 * D * (mwflFBM2(u*4.2, v*5.5, cfg.seed+17) - 0.5)
		// Top elevation: recessed at the central stream lip, higher on flanking shoulders.
		yTop := H - 0.11*H*notchMask - 0.05*H*(1.0-notchMask)*mwflFBM2(u*3.1, 1.7, cfg.seed+31)
		return zPush + strata + fissure, yTop
	})

	// Flanking rock buttresses on left and right sides of the cliff base.
	for _, sign := range []float64{-1, 1} {
		bx := sign * (0.38*W + rng.RangeF(-0.04, 0.04)*W)
		bz := cliffZFront + 0.12*D
		mwflAddRockBoulder(rock, mwflVec3{bx, 0.22 * H, bz}, 0.24*W, 0.26*H, 0.24*D, segs/2+4, cfg.seed+int64(sign*101), 0.22, true)
		// Moss cap on buttress shoulder.
		mwflAddMossCap(trim, mwflVec3{bx, 0.42 * H, bz}, 0.18*W, 0.05*H, 0.16*D, segs/2+4, cfg.seed+int64(sign*211))
	}

	// Moss patches along upper cliff shoulders.
	for _, sign := range []float64{-1, 1} {
		mx := sign * 0.34 * W
		mz := 0.5 * (cliffZBack + cliffZFront)
		mwflAddMossCap(trim, mwflVec3{mx, 0.96 * H, mz}, 0.22*W, 0.04*H, 0.16*D, segs/2+4, cfg.seed+int64(sign*307))
	}

	// Upper stream feeding the lip.
	mwflAddStreamBed(water, 0, lipY+0.01*H, cliffZBack+0.05*D, cliffZFront-0.02*D, streamW*0.92, streamW*0.98, segs/2+4, cfg.seed+41)

	// Main curved falling water ribbon from lip down to plunge pool.
	mwflAddWaterRibbon(water,
		streamW*0.92, streamW*1.18,
		mwflVec3{0, lipY, cliffZFront - 0.02*D},
		mwflVec3{0, poolY - 0.01*H, poolZ - 0.12*poolR},
		0.18*D, 0.035*D,
		segs, segs, cfg.seed+53, 0.025*D)

	// Subtle flanking side trickles.
	for _, sign := range []float64{-1, 1} {
		sx := sign * (streamW*0.62 + rng.RangeF(0.01, 0.04)*W)
		mwflAddWaterRibbon(water,
			streamW*0.18, streamW*0.24,
			mwflVec3{sx, lipY - 0.04*H, cliffZFront + 0.01*D},
			mwflVec3{sx * 1.08, poolY, poolZ - 0.22*poolR},
			0.11*D, 0.018*D,
			segs/2+2, segs/2+4, cfg.seed+int64(sign*73), 0.015*D)
	}

	// Lower rock-rimmed plunge pool.
	mwflAddWaterPool(water, 0, poolZ, poolY, poolR, poolR*0.86, segs, 0.012*H, cfg.seed+89)
	mwflAddPoolBasin(rock, 0, poolZ, 0, poolY+0.04*H, poolR*1.08, poolR*0.94, segs, cfg.seed+97)
	mwflAddPoolRim(rock, trim, 0, poolZ, poolR, poolY, segs, rng, cfg.seed+113, "moss")

	// Splash mist/foam mound and frothy concentric spray at impact point.
	if cfg.foamAmount > 0 {
		impactZ := poolZ - 0.12*poolR
		mwflAddFoamMound(foam, 0, poolY, impactZ, streamW*0.72, 0.11*H, 0.34*poolR, cfg.foamAmount, segs, rng, cfg.seed+131)
		mwflAddFoamRing(foam, 0, poolY+0.008*H, impactZ, streamW*0.62, 0.16*poolR, cfg.foamAmount, segs, cfg.seed+149)
	}
}

// mwflBuildTiered builds a multi-step cascading waterfall with intermediate catch pools,
// stepping stones, and frothy spill sheets.
func mwflBuildTiered(cfg mwflNormalizedOpts, rng *mwflRNG, rock, water, foam, trim *mwflSubmesh) {
	W, H, D := cfg.width, cfg.height, cfg.depth
	segs := cfg.segments
	tiers := cfg.tiers
	poolR := cfg.poolRadius

	zStart := -0.44 * D
	zEnd := 0.26 * D
	basePoolY := 0.05 * H
	topY := H

	// Step heights & depths descend smoothly from back (-Z) to front (+Z).
	stepDZ := (zEnd - zStart) / float64(tiers+1)
	stepDH := (topY - basePoolY) / float64(tiers)

	// Upper backing rock ridge reaching exact Y = H.
	mwflAddRockSlab(rock, 0, 0, topY, zStart, 0.48*W, math.Max(0.18*D, stepDZ*0.75), segs, cfg.seed+11, 0.14)
	mwflAddMossCap(trim, mwflVec3{-0.28 * W, topY * 0.99, zStart}, 0.18*W, 0.035*H, 0.14*D, segs/2+4, cfg.seed+13)
	mwflAddMossCap(trim, mwflVec3{0.28 * W, topY * 0.99, zStart}, 0.18*W, 0.035*H, 0.14*D, segs/2+4, cfg.seed+17)

	prevLipY := topY - 0.04*H
	prevLipZ := zStart + 0.12*D
	streamW := 0.30 * W

	for t := 0; t < tiers; t++ {
		frac := float64(t+1) / float64(tiers)
		ledgeY := topY - stepDH*float64(t+1)
		if t == tiers-1 {
			ledgeY = basePoolY
		}
		ledgeZ := zStart + stepDZ*float64(t+1)
		ledgeW := W * (0.44 + 0.08*frac)
		ledgeDepth := math.Max(stepDZ*0.82, 0.18*D)

		// Alternate subtle lateral meander so tiers look natural.
		xOff := math.Sin(float64(t+1)*1.35+float64(cfg.seed)*0.3) * 0.09 * W
		if t == tiers-1 {
			xOff = 0
		}

		// Sculpted rock ledge supporting the catch pool.
		if t < tiers-1 {
			mwflAddRockSlab(rock, xOff, 0, ledgeY+0.03*H, ledgeZ, ledgeW, ledgeDepth, segs, cfg.seed+int64(t*37+23), 0.16)
			// Intermediate catch pool surface.
			catchR := math.Min(ledgeW*0.62, ledgeDepth*0.72)
			mwflAddWaterPool(water, xOff, ledgeZ, ledgeY+0.035*H, catchR*1.15, catchR*0.85, segs, 0.008*H, cfg.seed+int64(t*41+29))

			// Flanking mossy boulders on each terrace.
			for _, sign := range []float64{-1, 1} {
				bx := xOff + sign*ledgeW*0.78
				bz := ledgeZ + rng.RangeF(-0.15, 0.15)*ledgeDepth
				mwflAddRockBoulder(rock, mwflVec3{bx, ledgeY + 0.06*H, bz}, 0.14*W, 0.09*H, 0.13*D, segs/2+4, cfg.seed+int64(t*53+int(sign)*7), 0.22, false)
				mwflAddMossCap(trim, mwflVec3{bx, ledgeY + 0.13*H, bz}, 0.10*W, 0.028*H, 0.09*D, segs/2+4, cfg.seed+int64(t*59+int(sign)*11))
			}
		}

		// Frothy spill water sheet connecting previous lip down into this tier's pool.
		nextW := streamW * (1.0 + 0.14*frac)
		targetZ := ledgeZ - 0.04*D
		if t == tiers-1 {
			targetZ = ledgeZ + 0.08*poolR
		}
		mwflAddWaterRibbon(water,
			streamW, nextW,
			mwflVec3{xOff * 0.4, prevLipY, prevLipZ},
			mwflVec3{xOff, ledgeY + 0.025*H, targetZ},
			0.11*D, 0.028*D,
			segs, segs/2+6, cfg.seed+int64(t*67+31), 0.022*D)

		// Foam splash at tier impact.
		if cfg.foamAmount > 0 {
			mwflAddFoamMound(foam, xOff, ledgeY+0.03*H, targetZ, nextW*0.64, 0.065*H, 0.16*D, cfg.foamAmount, segs/2+6, rng, cfg.seed+int64(t*71+43))
		}

		prevLipY = ledgeY + 0.035*H
		prevLipZ = ledgeZ + ledgeDepth*0.62
		streamW = nextW
	}

	// Bottom plunge pool, rim boulders, and stepping stones.
	poolZ := zEnd + poolR*0.36
	mwflAddWaterPool(water, 0, poolZ, basePoolY, poolR, poolR*0.88, segs, 0.010*H, cfg.seed+211)
	mwflAddPoolBasin(rock, 0, poolZ, 0, basePoolY+0.04*H, poolR*1.08, poolR*0.95, segs, cfg.seed+223)
	mwflAddPoolRim(rock, trim, 0, poolZ, poolR, basePoolY, segs, rng, cfg.seed+227, "moss")

	// Stepping stones arcing across the foreground of the lower pool.
	stoneCount := 4
	for i := 0; i < stoneCount; i++ {
		st := (float64(i)/float64(stoneCount-1) - 0.5) * 1.25
		sx := st * poolR * 0.85
		sz := poolZ + poolR*0.42 + math.Cos(st*2.0)*0.12*poolR
		mwflAddRockSlab(rock, sx, 0, basePoolY+0.045*H, sz, 0.14*poolR, 0.11*poolR, segs/2+4, cfg.seed+int64(241+i*13), 0.12)
		mwflAddMossCap(trim, mwflVec3{sx, basePoolY + 0.048*H, sz}, 0.09*poolR, 0.015*H, 0.07*poolR, segs/2+2, cfg.seed+int64(263+i*17))
	}
}

// mwflBuildCave builds an overhanging mossy cavern arch with split water curtains
// and a recessed dark grotto behind the falls.
func mwflBuildCave(cfg mwflNormalizedOpts, rng *mwflRNG, rock, water, foam, trim *mwflSubmesh) {
	W, H, D := cfg.width, cfg.height, cfg.depth
	segs := cfg.segments
	poolR := cfg.poolRadius

	archZ := -0.05 * D
	grottoBackZ := -0.48 * D
	poolZ := archZ + poolR*0.42
	poolY := 0.055 * H
	archSpanX := 0.36 * W
	archSpringY := 0.52 * H
	archCrownY := 0.88 * H

	// Recessed dark grotto back wall (concave rock shell behind the falls).
	mwflAddCliffBlock(rock, W*0.96, H*0.94, grottoBackZ-0.10*D, grottoBackZ+0.12*D, segs, cfg.seed+19, func(u, v float64) (float64, float64) {
		// Concave recess in center so a true dark cavern opens behind the curtain.
		recess := -0.18 * D * mwflSmoothstep(0.75, 0.15, math.Abs(u)) * mwflSmoothstep(0.95, 0.20, v)
		noise := 0.05 * D * (mwflFBM2(u*4.0, v*4.0, cfg.seed+23) - 0.5)
		return recess + noise, H * 0.94
	})

	// Left and right cavern rock pillars framing the grotto opening.
	for _, sign := range []float64{-1, 1} {
		px := sign * archSpanX
		mwflAddRockSlab(rock, px, 0, archSpringY+0.10*H, archZ, 0.22*W, 0.34*D, segs, cfg.seed+int64(sign*41), 0.20)
		// Side cavern wall bridging pillar to back grotto wall.
		mwflAddRockSlab(rock, sign*(archSpanX+0.04*W), 0, H*0.86, 0.5*(archZ+grottoBackZ), 0.16*W, 0.26*D, segs/2+4, cfg.seed+int64(sign*53), 0.18)
	}

	// Overhanging cavern roof arch spanning from left pillar to right pillar, reaching Y = H.
	archSegs := segs
	if archSegs < 12 {
		archSegs = 12
	}
	for i := 0; i < archSegs; i++ {
		t0 := float64(i) / float64(archSegs)
		t1 := float64(i+1) / float64(archSegs)
		tm := 0.5 * (t0 + t1)
		a0 := math.Pi * (1.0 - t0)
		a1 := math.Pi * (1.0 - t1)
		am := 0.5 * (a0 + a1)

		x0 := archSpanX * math.Cos(a0)
		y0 := archSpringY + (archCrownY-archSpringY)*math.Sin(a0)
		x1 := archSpanX * math.Cos(a1)
		y1 := archSpringY + (archCrownY-archSpringY)*math.Sin(a1)

		cx := 0.5 * (x0 + x1)
		cy := 0.5 * (y0 + y1)
		// Overhanging brow thickness reaches Y = H at the crown.
		crownBoost := 0.12 * H * math.Sin(am)
		blockH := 0.14*H + crownBoost
		blockW := math.Hypot(x1-x0, y1-y0)*0.72 + 0.05*W
		overhangZ := archZ + 0.10*D*math.Sin(am)
		mwflAddRockBoulder(rock, mwflVec3{cx, cy + blockH*0.38, overhangZ}, blockW, blockH*0.62, 0.30*D, segs/2+4, cfg.seed+int64(71+i*13), 0.18, false)

		// Mossy overhang cap and hanging moss tendrils along the cavern brow.
		if i%2 == 0 {
			mwflAddMossCap(trim, mwflVec3{cx, math.Min(H, cy+blockH*0.88), overhangZ + 0.04*D}, blockW*0.85, 0.045*H, 0.18*D, segs/2+2, cfg.seed+int64(131+i*17))
		}
		if tm > 0.15 && tm < 0.85 && i%3 == 1 {
			// Hanging moss curtain tendril.
			topP := mwflVec3{cx, cy + 0.02*H, overhangZ + 0.16*D}
			botP := mwflVec3{cx, cy - (0.09+rng.Float64()*0.08)*H, overhangZ + 0.17*D}
			mwflAddCylinderOriented(trim, topP, botP, 0.028*W, 0.008*W, 6, rng.Float64()*math.Pi, false, true, true)
		}
	}

	// Rock divider boss on arch lip that splits the water into twin curtains.
	mwflAddRockBoulder(rock, mwflVec3{0, archCrownY + 0.02*H, archZ + 0.10*D}, 0.09*W, 0.08*H, 0.14*D, segs/2+4, cfg.seed+191, 0.22, false)
	mwflAddMossCap(trim, mwflVec3{0, archCrownY + 0.09*H, archZ + 0.11*D}, 0.08*W, 0.03*H, 0.10*D, segs/2+2, cfg.seed+197)

	// Split water curtains (left, right, and narrow central veil).
	curtains := []struct {
		xOff float64
		w0   float64
		w1   float64
		yTop float64
	}{
		{xOff: -0.17 * W, w0: 0.18 * W, w1: 0.23 * W, yTop: archCrownY - 0.03*H},
		{xOff: 0.17 * W, w0: 0.18 * W, w1: 0.23 * W, yTop: archCrownY - 0.03*H},
		{xOff: 0.0, w0: 0.07 * W, w1: 0.10 * W, yTop: archCrownY - 0.05*H},
	}
	for idx, c := range curtains {
		mwflAddWaterRibbon(water,
			c.w0, c.w1,
			mwflVec3{c.xOff, c.yTop, archZ + 0.14*D},
			mwflVec3{c.xOff * 1.05, poolY - 0.01*H, archZ + 0.34*D},
			0.12*D, 0.026*D,
			segs/2+6, segs, cfg.seed+int64(211+idx*29), 0.022*D)
		if cfg.foamAmount > 0 {
			mwflAddFoamMound(foam, c.xOff*1.05, poolY, archZ+0.34*D, c.w1*0.65, 0.08*H, 0.18*poolR, cfg.foamAmount, segs/2+6, rng, cfg.seed+int64(251+idx*31))
		}
	}

	// Grotto plunge pool extending into foreground.
	mwflAddWaterPool(water, 0, poolZ, poolY, poolR*1.05, poolR*0.95, segs, 0.010*H, cfg.seed+307)
	mwflAddPoolBasin(rock, 0, poolZ, 0, poolY+0.04*H, poolR*1.12, poolR*1.02, segs, cfg.seed+311)
	mwflAddPoolRim(rock, trim, 0, poolZ, poolR, poolY, segs, rng, cfg.seed+317, "moss")
}

// mwflBuildFrozen builds a winter waterfall with jagged translucent/glossy ice curtains,
// icicle stalactites, and snow-dusted ledges.
func mwflBuildFrozen(cfg mwflNormalizedOpts, rng *mwflRNG, rock, water, foam, trim *mwflSubmesh) {
	W, H, D := cfg.width, cfg.height, cfg.depth
	segs := cfg.segments
	poolR := cfg.poolRadius

	cliffZFront := -0.18 * D
	cliffZBack := -0.50 * D
	lipY := 0.88 * H
	poolZ := cliffZFront + poolR*0.58
	poolY := 0.055 * H

	// Craggy frost-bitten cliff face.
	mwflAddCliffBlock(rock, W, H, cliffZBack, cliffZFront, segs, cfg.seed+7, func(u, v float64) (float64, float64) {
		ledge := 0.08 * D * math.Floor(v*4.0+0.5) / 4.0
		crag := 0.075 * D * (mwflFBM2(u*5.0, v*4.5, cfg.seed+13) - 0.5)
		yTop := H - 0.08*H*mwflSmoothstep(0.45, 0.10, math.Abs(u))
		return ledge + crag, yTop
	})

	// Snow-dusted upper crest and intermediate snow shelves (trim submesh).
	mwflAddMossCap(trim, mwflVec3{-0.30 * W, 0.98 * H, 0.5 * (cliffZBack + cliffZFront)}, 0.24*W, 0.05*H, 0.20*D, segs/2+4, cfg.seed+31)
	mwflAddMossCap(trim, mwflVec3{0.30 * W, 0.98 * H, 0.5 * (cliffZBack + cliffZFront)}, 0.24*W, 0.05*H, 0.20*D, segs/2+4, cfg.seed+37)
	for _, sign := range []float64{-1, 1} {
		mwflAddRockSlab(rock, sign*0.33*W, 0, 0.45*H, cliffZFront+0.08*D, 0.18*W, 0.18*D, segs/2+4, cfg.seed+int64(sign*43), 0.20)
		mwflAddMossCap(trim, mwflVec3{sign * 0.33 * W, 0.47 * H, cliffZFront + 0.09*D}, 0.17*W, 0.045*H, 0.16*D, segs/2+4, cfg.seed+int64(sign*47))
	}

	// Jagged frozen ice curtains (multi-sheet faceted glossy cascades).
	mwflAddWaterRibbon(water,
		0.36*W, 0.44*W,
		mwflVec3{0, lipY, cliffZFront + 0.01*D},
		mwflVec3{0, poolY, poolZ - 0.16*poolR},
		0.14*D, 0.055*D,
		segs, segs, cfg.seed+61, 0.055*D)

	// Flanking frozen ice pillars/organs along the curtain edges.
	pillarCount := 6
	for i := 0; i < pillarCount; i++ {
		t := float64(i)/float64(pillarCount-1) - 0.5
		px := t * 0.54 * W
		topY := lipY - math.Abs(t)*0.12*H
		botY := poolY + rng.RangeF(0.0, 0.18)*H
		pz := cliffZFront + 0.08*D + (0.5-math.Abs(t))*0.10*D
		rTop := (0.032 + rng.Float64()*0.020) * W
		rBot := rTop * (0.45 + rng.Float64()*0.35)
		mwflAddCylinderOriented(water,
			mwflVec3{px, topY, pz},
			mwflVec3{px + rng.RangeF(-0.02, 0.02)*W, botY, pz + 0.06*D},
			rTop, rBot, 6, rng.Float64()*math.Pi, true, true, true)
	}

	// Hanging icicle stalactites along the upper cliff lip and mid-cliff ledges.
	icicleCount := 12
	for i := 0; i < icicleCount; i++ {
		t := (float64(i)+0.5)/float64(icicleCount) - 0.5
		ix := t * 0.78 * W
		iyTop := lipY + rng.RangeF(-0.06, 0.04)*H
		icicleLen := (0.14 + rng.Float64()*0.22) * H
		iz := cliffZFront + 0.12*D + rng.RangeF(-0.03, 0.05)*D
		rBase := (0.014 + rng.Float64()*0.014) * W
		mwflAddCylinderOriented(water,
			mwflVec3{ix, iyTop, iz},
			mwflVec3{ix, math.Max(poolY+0.02*H, iyTop-icicleLen), iz},
			rBase, 0.002*W, 5, rng.Float64()*math.Pi, true, true, true)
	}

	// Frozen ice plunge pool + snow-dusted boulders + crystalline frost mounds.
	mwflAddWaterPool(water, 0, poolZ, poolY, poolR, poolR*0.86, segs, 0.006*H, cfg.seed+101)
	mwflAddPoolBasin(rock, 0, poolZ, 0, poolY+0.04*H, poolR*1.08, poolR*0.94, segs, cfg.seed+103)
	mwflAddPoolRim(rock, trim, 0, poolZ, poolR, poolY, segs, rng, cfg.seed+107, "snow")

	if cfg.foamAmount > 0 {
		mwflAddFoamMound(foam, 0, poolY, poolZ-0.14*poolR, 0.28*W, 0.10*H, 0.24*poolR, cfg.foamAmount, segs, rng, cfg.seed+127)
	}
}

// mwflBuildArcane builds a fantasy carved/floating stone conduit pouring glowing
// cyan/violet luminescent mana cascades into a rune-ringed basin.
func mwflBuildArcane(cfg mwflNormalizedOpts, rng *mwflRNG, rock, water, foam, trim *mwflSubmesh) {
	W, H, D := cfg.width, cfg.height, cfg.depth
	segs := cfg.segments
	poolR := cfg.poolRadius

	conduitZ := -0.22 * D
	basinZ := 0.12 * D
	basinY := 0.08 * H
	spoutY := 0.80 * H

	// Carved monolithic obsidian/stone backing obelisk + terraced pedestal (grounded at Y=0, crest at Y=H).
	mwflAddRockSlab(rock, 0, 0, 0.44*H, conduitZ-0.10*D, 0.34*W, 0.24*D, 8, cfg.seed+5, 0.04)
	mwflAddCylinderOriented(rock,
		mwflVec3{0, 0.42 * H, conduitZ - 0.12*D},
		mwflVec3{0, H, conduitZ - 0.12*D},
		0.18*W, 0.10*W, 8, math.Pi/8.0, true, true, true)

	// Carved projecting stone conduit trough at spoutY.
	mwflAddBox(rock, mwflVec3{0, spoutY - 0.04*H, conduitZ + 0.06*D}, 0.28*W, 0.07*H, 0.28*D)
	for _, sign := range []float64{-1, 1} {
		// Raised trough side walls.
		mwflAddBox(rock, mwflVec3{sign * 0.125 * W, spoutY + 0.025*H, conduitZ + 0.06*D}, 0.035*W, 0.08*H, 0.28*D)
		// Floating carved stone conduit pylons flanking the main monolith.
		pylonX := sign * (0.34*W + rng.RangeF(-0.02, 0.02)*W)
		pylonBaseY := (0.48 + rng.Float64()*0.10) * H
		pylonTopY := (0.86 + rng.Float64()*0.06) * H
		mwflAddCylinderOriented(rock,
			mwflVec3{pylonX, pylonBaseY, conduitZ + 0.02*D},
			mwflVec3{pylonX, pylonTopY, conduitZ + 0.02*D},
			0.055*W, 0.038*W, 6, math.Pi/6.0, true, true, true)
		// Inverted tapered bottom tip so the pylon clearly floats.
		mwflAddCylinderOriented(rock,
			mwflVec3{pylonX, pylonBaseY, conduitZ + 0.02*D},
			mwflVec3{pylonX, pylonBaseY - 0.10*H, conduitZ + 0.02*D},
			0.055*W, 0.008*W, 6, math.Pi/6.0, true, true, true)
		// Glowing arcane crystal core atop each floating pylon.
		mwflAddCylinderOriented(trim,
			mwflVec3{pylonX, pylonTopY + 0.02*H, conduitZ + 0.02*D},
			mwflVec3{pylonX, pylonTopY + 0.11*H, conduitZ + 0.02*D},
			0.030*W, 0.004*W, 6, 0, true, true, true)
	}

	// Floating arcane halo ring framing the upper conduit spout.
	mwflAddTorusOriented(trim,
		mwflVec3{0, spoutY + 0.08*H, conduitZ + 0.10*D},
		mwflVec3{0, 0.15, 1},
		0.24*W, 0.016*W, segs, 8)

	// Glowing mana stream in trough + main luminescent cascade into the rune basin.
	mwflAddStreamBed(water, 0, spoutY+0.01*H, conduitZ-0.06*D, conduitZ+0.19*D, 0.21*W, 0.21*W, segs/2+4, cfg.seed+31)
	mwflAddWaterRibbon(water,
		0.21*W, 0.28*W,
		mwflVec3{0, spoutY, conduitZ + 0.19*D},
		mwflVec3{0, basinY - 0.01*H, basinZ - 0.10*poolR},
		0.16*D, 0.030*D,
		segs, segs, cfg.seed+37, 0.018*D)

	// Secondary side mana streams pouring from floating pylons into the basin.
	for _, sign := range []float64{-1, 1} {
		mwflAddWaterRibbon(water,
			0.06*W, 0.09*W,
			mwflVec3{sign * 0.28 * W, 0.56 * H, conduitZ + 0.08*D},
			mwflVec3{sign * 0.22 * W, basinY, basinZ - 0.16*poolR},
			0.10*D, 0.018*D,
			segs/2+2, segs/2+4, cfg.seed+int64(sign*53), 0.012*D)
	}

	// Carved octagonal/circular stone basin grounded at Y = 0.
	mwflAddPoolBasin(rock, 0, basinZ, 0, basinY+0.05*H, poolR*1.12, poolR*1.12, segs, cfg.seed+71)
	mwflAddWaterPool(water, 0, basinZ, basinY, poolR*0.98, poolR*0.98, segs, 0.008*H, cfg.seed+73)

	// Glowing rune ring inlaid atop the basin rim + radial rune glyphs.
	mwflAddTorusOriented(trim,
		mwflVec3{0, basinY + 0.055*H, basinZ},
		mwflVec3{0, 1, 0},
		poolR*1.04, 0.018*H, segs, 6)

	runeCount := 8
	for i := 0; i < runeCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(runeCount)
		rx := (poolR * 1.15) * math.Cos(ang)
		rz := basinZ + (poolR*1.15)*math.Sin(ang)
		// Carved stone rune plinth + glowing rune shard.
		mwflAddCylinderOriented(rock,
			mwflVec3{rx, 0, rz},
			mwflVec3{rx, basinY + 0.07*H, rz},
			0.07*poolR, 0.055*poolR, 6, ang, true, true, true)
		mwflAddCylinderOriented(trim,
			mwflVec3{rx, basinY + 0.07*H, rz},
			mwflVec3{rx, basinY + 0.16*H, rz},
			0.032*poolR, 0.005*poolR, 5, ang, true, true, true)
	}

	// Luminescent arcane mist/foam at cascade impact.
	if cfg.foamAmount > 0 {
		mwflAddFoamMound(foam, 0, basinY, basinZ-0.10*poolR, 0.22*W, 0.09*H, 0.22*poolR, cfg.foamAmount, segs, rng, cfg.seed+97)
		mwflAddFoamRing(foam, 0, basinY+0.008*H, basinZ-0.10*poolR, 0.24*W, 0.16*poolR, cfg.foamAmount, segs, cfg.seed+101)
	}
}

// mwflAddCliffBlock builds a closed, sculpted 3D cliff block grounded at Y = 0.
// dispFn receives u in [-1, 1] and v in [0, 1] and returns (zOffset, topY).
func mwflAddCliffBlock(m *mwflSubmesh, width, height, zBack, zFront float64, segs int, seed int64, dispFn func(u, v float64) (float64, float64)) {
	uSegs := segs
	vSegs := segs
	if uSegs < 8 {
		uSegs = 8
	}
	if vSegs < 8 {
		vSegs = 8
	}

	halfW := 0.5 * width
	grid := make([][]mwflVec3, vSegs+1)
	topRow := make([]mwflVec3, uSegs+1)
	botRow := make([]mwflVec3, uSegs+1)

	for iv := 0; iv <= vSegs; iv++ {
		v := float64(iv) / float64(vSegs)
		grid[iv] = make([]mwflVec3, uSegs+1)
		for iu := 0; iu <= uSegs; iu++ {
			u := -1.0 + 2.0*float64(iu)/float64(uSegs)
			zOff, yTop := dispFn(u, v)
			if yTop < 0.1*height {
				yTop = 0.1 * height
			}
			y := v * yTop
			if iv == 0 {
				y = 0
			}
			x := u * halfW
			// Taper side edges gently inward toward back so cliff looks natural.
			edgeFalloff := 1.0 - 0.18*u*u
			z := zFront + zOff*edgeFalloff
			if z < zBack+0.08*(zFront-zBack) {
				z = zBack + 0.08*(zFront-zBack)
			}
			grid[iv][iu] = mwflVec3{x, y, z}
		}
	}

	for iu := 0; iu <= uSegs; iu++ {
		topRow[iu] = grid[vSegs][iu]
		botRow[iu] = grid[0][iu]
	}

	// Front sculpted cliff face (facing +Z).
	for iv := 0; iv < vSegs; iv++ {
		v0 := float64(iv) / float64(vSegs)
		v1 := float64(iv+1) / float64(vSegs)
		for iu := 0; iu < uSegs; iu++ {
			u0 := float64(iu) / float64(uSegs)
			u1 := float64(iu+1) / float64(uSegs)
			p00 := grid[iv][iu]
			p10 := grid[iv][iu+1]
			p11 := grid[iv+1][iu+1]
			p01 := grid[iv+1][iu]
			m.AddFlatQuad(p00, p10, p11, p01, u0, v0, u1, v0, u1, v1, u0, v1)
		}
	}

	// Back wall (facing -Z), top plateau (facing +Y), bottom base (facing -Y).
	for iu := 0; iu < uSegs; iu++ {
		u0 := float64(iu) / float64(uSegs)
		u1 := float64(iu+1) / float64(uSegs)
		b0 := mwflVec3{botRow[iu].x, 0, zBack}
		b1 := mwflVec3{botRow[iu+1].x, 0, zBack}
		t0 := mwflVec3{topRow[iu].x, topRow[iu].y, zBack}
		t1 := mwflVec3{topRow[iu+1].x, topRow[iu+1].y, zBack}

		// Back face (-Z).
		m.AddFlatQuad(b1, b0, t0, t1, u1, 0, u0, 0, u0, 1, u1, 1)
		// Top plateau (+Y).
		m.AddFlatQuad(topRow[iu], topRow[iu+1], t1, t0, u0, 0, u1, 0, u1, 1, u0, 1)
		// Bottom face (-Y).
		m.AddFlatQuad(b0, b1, botRow[iu+1], botRow[iu], u0, 0, u1, 0, u1, 1, u0, 1)
	}

	// Left (-X) and Right (+X) side walls.
	for iv := 0; iv < vSegs; iv++ {
		v0 := float64(iv) / float64(vSegs)
		v1 := float64(iv+1) / float64(vSegs)

		// Left side (-X).
		lf0 := grid[iv][0]
		lf1 := grid[iv+1][0]
		lb0 := mwflVec3{lf0.x, lf0.y, zBack}
		lb1 := mwflVec3{lf1.x, lf1.y, zBack}
		m.AddFlatQuad(lb0, lf0, lf1, lb1, 0, v0, 1, v0, 1, v1, 0, v1)

		// Right side (+X).
		rf0 := grid[iv][uSegs]
		rf1 := grid[iv+1][uSegs]
		rb0 := mwflVec3{rf0.x, rf0.y, zBack}
		rb1 := mwflVec3{rf1.x, rf1.y, zBack}
		m.AddFlatQuad(rf0, rb0, rb1, rf1, 0, v0, 1, v0, 1, v1, 0, v1)
	}
	_ = seed
}

// mwflAddWaterRibbon builds a curved parabolic waterfall ribbon sheet with thickness,
// side walls, ripples, outward normals, and flowing UVs.
func mwflAddWaterRibbon(m *mwflSubmesh, width0, width1 float64, startPt, endPt mwflVec3, archOut, thickness float64, uSegs, vSegs int, seed int64, rippleAmp float64) {
	if uSegs < 4 {
		uSegs = 4
	}
	if vSegs < 4 {
		vSegs = 4
	}

	front := make([][]mwflVec3, vSegs+1)
	back := make([][]mwflVec3, vSegs+1)

	for iv := 0; iv <= vSegs; iv++ {
		v := float64(iv) / float64(vSegs)
		// Smooth parabolic arc: water launches horizontally at the crest then accelerates vertically.
		w := width0 + (width1-width0)*v
		cx := startPt.x + (endPt.x-startPt.x)*v
		// Gravity curve for Y: starts flatter at lip, steepens down.
		yCurve := v * v
		cy := startPt.y + (endPt.y-startPt.y)*(0.25*v+0.75*yCurve)
		// Forward parabolic throw in Z.
		cz := startPt.z + (endPt.z-startPt.z)*math.Pow(v, 0.72) + archOut*math.Sin(v*math.Pi)

		front[iv] = make([]mwflVec3, uSegs+1)
		back[iv] = make([]mwflVec3, uSegs+1)
		for iu := 0; iu <= uSegs; iu++ {
			uFrac := float64(iu) / float64(uSegs)
			uSigned := uFrac - 0.5
			x := cx + uSigned*w
			// Vertical flow flutes & organic ripple along the water sheet.
			flute := rippleAmp * math.Sin(uSigned*18.0+float64(seed)*0.7) * math.Sin(v*math.Pi)
			wave := rippleAmp * 0.65 * (mwflFBM2(uSigned*6.0, v*5.0, seed+19) - 0.5) * math.Sin(v*math.Pi)
			// Taper thickness slightly toward left/right edges for a natural sheet profile.
			edgeThick := thickness * (0.45 + 0.55*math.Cos(uSigned*math.Pi))
			zb := cz + flute*0.5 - 0.5*edgeThick
			// Ripples deeper than the sheet is thick would carry its front through its back and turn it inside out there.
			zf := math.Max(cz+flute+wave+0.5*edgeThick, zb+0.25*edgeThick)
			front[iv][iu] = mwflVec3{x, cy, zf}
			back[iv][iu] = mwflVec3{x, cy, zb}
		}
	}

	// Front face (+Z outward) and Back face (-Z outward).
	for iv := 0; iv < vSegs; iv++ {
		v0 := float64(iv) / float64(vSegs)
		v1 := float64(iv+1) / float64(vSegs)
		for iu := 0; iu < uSegs; iu++ {
			u0 := float64(iu) / float64(uSegs)
			u1 := float64(iu+1) / float64(uSegs)
			// Front: iv increases downward (Y decreases), so CCW facing +Z is (p00, p01, p11, p10).
			m.AddFlatQuad(front[iv][iu], front[iv+1][iu], front[iv+1][iu+1], front[iv][iu+1], u0, v0, u0, v1, u1, v1, u1, v0)
			// Back: CCW facing -Z is reverse order.
			m.AddFlatQuad(back[iv][iu+1], back[iv+1][iu+1], back[iv+1][iu], back[iv][iu], u1, v0, u1, v1, u0, v1, u0, v0)
		}
	}

	// Left and right side edges of the ribbon.
	for iv := 0; iv < vSegs; iv++ {
		v0 := float64(iv) / float64(vSegs)
		v1 := float64(iv+1) / float64(vSegs)
		m.AddFlatQuad(back[iv][0], back[iv+1][0], front[iv+1][0], front[iv][0], 0, v0, 0, v1, 1, v1, 1, v0)
		m.AddFlatQuad(front[iv][uSegs], front[iv+1][uSegs], back[iv+1][uSegs], back[iv][uSegs], 0, v0, 0, v1, 1, v1, 1, v0)
	}
}

// mwflAddStreamBed builds a flat flowing upper water stream strip feeding the waterfall lip.
func mwflAddStreamBed(m *mwflSubmesh, cx, y, z0, z1, w0, w1 float64, segs int, seed int64) {
	if segs < 4 {
		segs = 4
	}
	for i := 0; i < segs; i++ {
		t0 := float64(i) / float64(segs)
		t1 := float64(i+1) / float64(segs)
		za := z0 + (z1-z0)*t0
		zb := z0 + (z1-z0)*t1
		wa := 0.5 * (w0 + (w1-w0)*t0)
		wb := 0.5 * (w0 + (w1-w0)*t1)
		ra := 0.006 * math.Sin(t0*12.0+float64(seed))
		rb := 0.006 * math.Sin(t1*12.0+float64(seed))
		p00 := mwflVec3{cx - wa, y + ra, za}
		p10 := mwflVec3{cx + wa, y + ra, za}
		p11 := mwflVec3{cx + wb, y + rb, zb}
		p01 := mwflVec3{cx - wb, y + rb, zb}
		// Facing +Y.
		m.AddFlatQuad(p00, p01, p11, p10, 0, t0, 0, t1, 1, t1, 1, t0)
	}
}

// mwflAddWaterPool builds a glossy rippled elliptical water surface at ySurface.
func mwflAddWaterPool(m *mwflSubmesh, cx, cz, ySurface, rx, rz float64, segs int, rippleAmp float64, seed int64) {
	if segs < 8 {
		segs = 8
	}
	rings := 5
	ringVerts := make([][]mwflVec3, rings+1)
	for r := 0; r <= rings; r++ {
		rf := float64(r) / float64(rings)
		ringVerts[r] = make([]mwflVec3, segs+1)
		for s := 0; s <= segs; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(segs)
			c, sn := math.Cos(a), math.Sin(a)
			// Organic edge variation on outer rings.
			edgeJitter := 1.0 + 0.05*rf*(mwflFBM2(c*2.0, sn*2.0, seed)-0.5)
			px := cx + rx*rf*edgeJitter*c
			pz := cz + rz*rf*edgeJitter*sn
			py := ySurface + rippleAmp*math.Sin(rf*14.0+float64(seed)*0.3)*(1.0-0.6*rf)
			ringVerts[r][s] = mwflVec3{px, py, pz}
		}
	}

	for r := 0; r < rings; r++ {
		r0 := float64(r) / float64(rings)
		r1 := float64(r+1) / float64(rings)
		for s := 0; s < segs; s++ {
			a0 := 2.0 * math.Pi * float64(s) / float64(segs)
			a1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u00, v00 := 0.5+0.5*r0*math.Cos(a0), 0.5+0.5*r0*math.Sin(a0)
			u01, v01 := 0.5+0.5*r0*math.Cos(a1), 0.5+0.5*r0*math.Sin(a1)
			u11, v11 := 0.5+0.5*r1*math.Cos(a1), 0.5+0.5*r1*math.Sin(a1)
			u10, v10 := 0.5+0.5*r1*math.Cos(a0), 0.5+0.5*r1*math.Sin(a0)

			// Facing +Y: (inner0, outer0, outer1, inner1) is CCW when viewed from +Y.
			m.AddFlatQuad(ringVerts[r][s], ringVerts[r+1][s], ringVerts[r+1][s+1], ringVerts[r][s+1], u00, v00, u10, v10, u11, v11, u01, v01)
		}
	}
}

// mwflAddPoolBasin builds a grounded rock basin bed and outer rim beneath the plunge pool.
func mwflAddPoolBasin(m *mwflSubmesh, cx, cz, yBottom, yRim, rx, rz float64, segs int, seed int64) {
	if segs < 8 {
		segs = 8
	}
	innerScale := 0.84
	for s := 0; s < segs; s++ {
		a0 := 2.0 * math.Pi * float64(s) / float64(segs)
		a1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
		u0 := float64(s) / float64(segs)
		u1 := float64(s+1) / float64(segs)

		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		j0 := 1.0 + 0.06*(mwflFBM2(c0*2.5, s0*2.5, seed)-0.5)
		j1 := 1.0 + 0.06*(mwflFBM2(c1*2.5, s1*2.5, seed)-0.5)

		ob0 := mwflVec3{cx + rx*j0*c0, yBottom, cz + rz*j0*s0}
		ob1 := mwflVec3{cx + rx*j1*c1, yBottom, cz + rz*j1*s1}
		ot0 := mwflVec3{cx + rx*j0*c0, yRim, cz + rz*j0*s0}
		ot1 := mwflVec3{cx + rx*j1*c1, yRim, cz + rz*j1*s1}
		it0 := mwflVec3{cx + rx*innerScale*j0*c0, yRim, cz + rz*innerScale*j0*s0}
		it1 := mwflVec3{cx + rx*innerScale*j1*c1, yRim, cz + rz*innerScale*j1*s1}
		ib0 := mwflVec3{cx + rx*innerScale*j0*c0, yBottom + 0.25*(yRim-yBottom), cz + rz*innerScale*j0*s0}
		ib1 := mwflVec3{cx + rx*innerScale*j1*c1, yBottom + 0.25*(yRim-yBottom), cz + rz*innerScale*j1*s1}

		// Outer basin wall.
		m.AddFlatQuad(ob1, ob0, ot0, ot1, u1, 0, u0, 0, u0, 1, u1, 1)
		// Rim top ledge (+Y).
		m.AddFlatQuad(it0, it1, ot1, ot0, u0, 0, u1, 0, u1, 1, u0, 1)
		// Inner basin wall.
		m.AddFlatQuad(ib0, ib1, it1, it0, u0, 0, u1, 0, u1, 1, u0, 1)
	}

	// Flat bottom cap grounded at yBottom (-Y).
	center := m.AddVertex(cx, yBottom, cz, 0, -1, 0, 0.5, 0.5)
	ring := make([]uint32, segs+1)
	for s := 0; s <= segs; s++ {
		a := 2.0 * math.Pi * float64(s) / float64(segs)
		c, sn := math.Cos(a), math.Sin(a)
		j := 1.0 + 0.06*(mwflFBM2(c*2.5, sn*2.5, seed)-0.5)
		ring[s] = m.AddVertex(cx+rx*j*c, yBottom, cz+rz*j*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
	}
	for s := 0; s < segs; s++ {
		m.AddTri(center, ring[s], ring[s+1])
	}
}

// mwflAddPoolRim places sculpted boulders and moss/snow caps around the plunge pool perimeter.
func mwflAddPoolRim(rock, trim *mwflSubmesh, cx, cz, poolR, poolY float64, segs int, rng *mwflRNG, seed int64, trimStyle string) {
	boulderCount := 12
	if segs < 12 {
		boulderCount = 8
	}
	for i := 0; i < boulderCount; i++ {
		ang := -0.35*math.Pi + 1.70*math.Pi*float64(i)/float64(boulderCount-1)
		rDist := poolR * (0.98 + rng.RangeF(-0.04, 0.08))
		bx := cx + rDist*math.Cos(ang)
		bz := cz + rDist*0.86*math.Sin(ang)
		rx := poolR * (0.16 + rng.Float64()*0.10)
		ry := math.Max(poolY*1.6, poolR*(0.11+rng.Float64()*0.09))
		rz := poolR * (0.15 + rng.Float64()*0.10)
		mwflAddRockBoulder(rock, mwflVec3{bx, ry * 0.55, bz}, rx, ry, rz, segs/2+4, seed+int64(i*19), 0.24, true)
		if i%2 == 0 {
			capH := ry * 0.30
			if trimStyle == "snow" {
				capH = ry * 0.36
			}
			mwflAddMossCap(trim, mwflVec3{bx, ry * 1.15, bz}, rx*0.78, capH, rz*0.78, segs/2+2, seed+int64(i*29+7))
		}
	}
}

// mwflAddRockBoulder builds a displaced rock boulder sphere, optionally grounded at Y >= 0.
func mwflAddRockBoulder(m *mwflSubmesh, center mwflVec3, rx, ry, rz float64, segs int, seed int64, jaggedness float64, ground bool) {
	if segs < 6 {
		segs = 6
	}
	latSegs := segs / 2
	if latSegs < 4 {
		latSegs = 4
	}
	lonSegs := segs

	grid := make([][]mwflVec3, latSegs+1)
	for il := 0; il <= latSegs; il++ {
		phi := math.Pi * float64(il) / float64(latSegs)
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		grid[il] = make([]mwflVec3, lonSegs+1)
		for io := 0; io <= lonSegs; io++ {
			theta := 2.0 * math.Pi * float64(io) / float64(lonSegs)
			if io == lonSegs {
				theta = 0
			}
			cT, sT := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sinP*cT, cosP, sinP*sT
			nVal := mwflFBM2(nx*2.4+nz*1.3, ny*2.4-nz*1.1, seed) - 0.5
			scale := 1.0 + jaggedness*nVal*2.0
			px := center.x + rx*scale*nx
			py := center.y + ry*scale*ny
			pz := center.z + rz*scale*nz
			if ground && py < 0 {
				py = 0
			}
			grid[il][io] = mwflVec3{px, py, pz}
		}
	}

	for il := 0; il < latSegs; il++ {
		v0 := float64(il) / float64(latSegs)
		v1 := float64(il+1) / float64(latSegs)
		for io := 0; io < lonSegs; io++ {
			u0 := float64(io) / float64(lonSegs)
			u1 := float64(io+1) / float64(lonSegs)
			p00 := grid[il][io]
			p10 := grid[il+1][io]
			p11 := grid[il+1][io+1]
			p01 := grid[il][io+1]
			// Outward CCW winding on sphere.
			m.AddFlatQuad(p00, p01, p11, p10, u0, v0, u1, v0, u1, v1, u0, v1)
		}
	}
}

// mwflAddMossCap builds a soft pillowed moss or snow drift cap atop rocks and ledges.
func mwflAddMossCap(m *mwflSubmesh, center mwflVec3, rx, ry, rz float64, segs int, seed int64) {
	if segs < 6 {
		segs = 6
	}
	rings := 4
	grid := make([][]mwflVec3, rings+1)
	for r := 0; r <= rings; r++ {
		rf := float64(r) / float64(rings)
		grid[r] = make([]mwflVec3, segs+1)
		for s := 0; s <= segs; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(segs)
			if s == segs {
				a = 0
			}
			c, sn := math.Cos(a), math.Sin(a)
			j := 1.0 + 0.16*rf*(mwflFBM2(c*2.2, sn*2.2, seed)-0.5)
			px := center.x + rx*rf*j*c
			pz := center.z + rz*rf*j*sn
			dome := math.Cos(rf * math.Pi * 0.5)
			py := center.y + ry*dome*(0.85+0.30*mwflFBM2(px*1.5, pz*1.5, seed+7))
			if py < 0 {
				py = 0
			}
			grid[r][s] = mwflVec3{px, py, pz}
		}
	}

	for r := 0; r < rings; r++ {
		r0 := float64(r) / float64(rings)
		r1 := float64(r+1) / float64(rings)
		for s := 0; s < segs; s++ {
			a0 := 2.0 * math.Pi * float64(s) / float64(segs)
			a1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u00, v00 := 0.5+0.5*r0*math.Cos(a0), 0.5+0.5*r0*math.Sin(a0)
			u01, v01 := 0.5+0.5*r0*math.Cos(a1), 0.5+0.5*r0*math.Sin(a1)
			u11, v11 := 0.5+0.5*r1*math.Cos(a1), 0.5+0.5*r1*math.Sin(a1)
			u10, v10 := 0.5+0.5*r1*math.Cos(a0), 0.5+0.5*r1*math.Sin(a0)
			m.AddFlatQuad(grid[r][s], grid[r][s+1], grid[r+1][s+1], grid[r+1][s], u00, v00, u01, v01, u11, v11, u10, v10)
		}
	}
}

// mwflAddRockSlab builds a sculpted vertical rock terrace/pillar slab from y0 to y1.
func mwflAddRockSlab(m *mwflSubmesh, cx, y0, y1, cz, rx, rz float64, segs int, seed int64, roughness float64) {
	if segs < 6 || y1 <= y0 {
		return
	}
	vSegs := 4
	grid := make([][]mwflVec3, vSegs+1)
	for iv := 0; iv <= vSegs; iv++ {
		vf := float64(iv) / float64(vSegs)
		y := y0 + (y1-y0)*vf
		taper := 1.0 - 0.08*vf
		grid[iv] = make([]mwflVec3, segs+1)
		for s := 0; s <= segs; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(segs)
			if s == segs {
				a = 0
			}
			c, sn := math.Cos(a), math.Sin(a)
			n := 1.0 + roughness*(mwflFBM2(c*2.4+vf*1.7, sn*2.4-vf*1.3, seed)-0.5)*2.0
			grid[iv][s] = mwflVec3{cx + rx*taper*n*c, y, cz + rz*taper*n*sn}
		}
	}

	// Side walls.
	for iv := 0; iv < vSegs; iv++ {
		v0 := float64(iv) / float64(vSegs)
		v1 := float64(iv+1) / float64(vSegs)
		for s := 0; s < segs; s++ {
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			// Outward CCW around Y axis.
			m.AddFlatQuad(grid[iv][s+1], grid[iv][s], grid[iv+1][s], grid[iv+1][s+1], u1, v0, u0, v0, u0, v1, u1, v1)
		}
	}

	// Top cap (+Y).
	topCenter := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	topRing := make([]uint32, segs+1)
	for s := 0; s <= segs; s++ {
		p := grid[vSegs][s]
		a := 2.0 * math.Pi * float64(s) / float64(segs)
		topRing[s] = m.AddVertex(p.x, p.y, p.z, 0, 1, 0, 0.5+0.5*math.Cos(a), 0.5+0.5*math.Sin(a))
	}
	for s := 0; s < segs; s++ {
		m.AddTri(topCenter, topRing[s+1], topRing[s])
	}

	// Bottom cap (-Y).
	botCenter := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	botRing := make([]uint32, segs+1)
	for s := 0; s <= segs; s++ {
		p := grid[0][s]
		a := 2.0 * math.Pi * float64(s) / float64(segs)
		botRing[s] = m.AddVertex(p.x, p.y, p.z, 0, -1, 0, 0.5+0.5*math.Cos(a), 0.5+0.5*math.Sin(a))
	}
	for s := 0; s < segs; s++ {
		m.AddTri(botCenter, botRing[s], botRing[s+1])
	}
}

// mwflAddFoamMound builds billowy aerated splash foam/mist mounds at waterfall impact points.
func mwflAddFoamMound(m *mwflSubmesh, cx, cy, cz, rx, ry, rz, foamAmount float64, segs int, rng *mwflRNG, seed int64) {
	if foamAmount <= 0 {
		return
	}
	scale := 0.55 + 0.65*foamAmount
	puffCount := 3 + int(math.Round(foamAmount*5.0))
	puffSegs := segs / 2
	if puffSegs < 6 {
		puffSegs = 6
	}
	for i := 0; i < puffCount; i++ {
		t := 0.0
		if puffCount > 1 {
			t = float64(i)/float64(puffCount-1) - 0.5
		}
		px := cx + t*rx*1.45*scale + rng.RangeF(-0.12, 0.12)*rx
		pz := cz + rng.RangeF(-0.35, 0.35)*rz*scale
		prx := rx * (0.34 + rng.Float64()*0.26) * scale
		pry := ry * (0.55 + rng.Float64()*0.55) * scale
		prz := rz * (0.38 + rng.Float64()*0.28) * scale
		mwflAddRockBoulder(m, mwflVec3{px, cy + pry*0.25, pz}, prx, pry, prz, puffSegs, seed+int64(i*23), 0.20, true)
	}
}

// mwflAddFoamRing builds a frothy concentric aerated spray ring on the plunge pool surface.
func mwflAddFoamRing(m *mwflSubmesh, cx, cy, cz, rx, rz, foamAmount float64, segs int, seed int64) {
	if foamAmount <= 0 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	inner := 0.62
	outer := 0.92 + 0.30*foamAmount
	for s := 0; s < segs; s++ {
		a0 := 2.0 * math.Pi * float64(s) / float64(segs)
		a1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		j0 := 1.0 + 0.14*(mwflFBM2(c0*3.0, s0*3.0, seed)-0.5)
		j1 := 1.0 + 0.14*(mwflFBM2(c1*3.0, s1*3.0, seed)-0.5)

		p00 := mwflVec3{cx + rx*inner*j0*c0, cy, cz + rz*inner*j0*s0}
		p01 := mwflVec3{cx + rx*inner*j1*c1, cy, cz + rz*inner*j1*s1}
		p11 := mwflVec3{cx + rx*outer*j1*c1, cy, cz + rz*outer*j1*s1}
		p10 := mwflVec3{cx + rx*outer*j0*c0, cy, cz + rz*outer*j0*s0}
		u0 := float64(s) / float64(segs)
		u1 := float64(s+1) / float64(segs)
		m.AddFlatQuad(p00, p10, p11, p01, u0, 0, u0, 1, u1, 1, u1, 0)
	}
}

// mwflAddBox adds an axis-aligned closed box centered at center with extents (sx, sy, sz).
func mwflAddBox(m *mwflSubmesh, center mwflVec3, sx, sy, sz float64) {
	hx, hy, hz := 0.5*sx, 0.5*sy, 0.5*sz
	x0, x1 := center.x-hx, center.x+hx
	y0, y1 := center.y-hy, center.y+hy
	z0, z1 := center.z-hz, center.z+hz
	if y0 < 0 {
		y0 = 0
	}

	// +Z front
	m.AddFlatQuad(mwflVec3{x0, y0, z1}, mwflVec3{x1, y0, z1}, mwflVec3{x1, y1, z1}, mwflVec3{x0, y1, z1}, 0, 0, 1, 0, 1, 1, 0, 1)
	// -Z back
	m.AddFlatQuad(mwflVec3{x1, y0, z0}, mwflVec3{x0, y0, z0}, mwflVec3{x0, y1, z0}, mwflVec3{x1, y1, z0}, 0, 0, 1, 0, 1, 1, 0, 1)
	// +X right
	m.AddFlatQuad(mwflVec3{x1, y0, z1}, mwflVec3{x1, y0, z0}, mwflVec3{x1, y1, z0}, mwflVec3{x1, y1, z1}, 0, 0, 1, 0, 1, 1, 0, 1)
	// -X left
	m.AddFlatQuad(mwflVec3{x0, y0, z0}, mwflVec3{x0, y0, z1}, mwflVec3{x0, y1, z1}, mwflVec3{x0, y1, z0}, 0, 0, 1, 0, 1, 1, 0, 1)
	// +Y top
	m.AddFlatQuad(mwflVec3{x0, y1, z1}, mwflVec3{x1, y1, z1}, mwflVec3{x1, y1, z0}, mwflVec3{x0, y1, z0}, 0, 0, 1, 0, 1, 1, 0, 1)
	// -Y bottom
	m.AddFlatQuad(mwflVec3{x0, y0, z0}, mwflVec3{x1, y0, z0}, mwflVec3{x1, y0, z1}, mwflVec3{x0, y0, z1}, 0, 0, 1, 0, 1, 1, 0, 1)
}

// mwflAddCylinderOriented adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mwflAddCylinderOriented(m *mwflSubmesh, p0, p1 mwflVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mwflSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mwflOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mwflVec3, rad, angle float64) mwflVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mwflAdd(base, mwflAdd(mwflScale(uAxis, rad*c), mwflScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mwflVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mwflAdd(mwflScale(uAxis, c), mwflScale(vAxis, s))
		return mwflUnit(mwflAdd(mwflScale(radDir, nr), mwflScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
		t1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		b := ringPt(p0, r0, t1)
		c := ringPt(p1, r1, t1)
		d := ringPt(p1, r1, t0)

		if flatSides {
			n := ringNorm(0.5 * (t0 + t1))
			va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mwflScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p0, r0, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}

	if capEnd && r1 > 1e-6 {
		center := m.AddVertex(p1.x, p1.y, p1.z, wAxis.x, wAxis.y, wAxis.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

// mwflAddTorusOriented builds a closed torus ring centered at center with normal along axis.
func mwflAddTorusOriented(m *mwflSubmesh, center, axis mwflVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mwflOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mwflVec3, mwflVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mwflAdd(mwflScale(uAxis, ca), mwflScale(vAxis, sa))
		n := mwflUnit(mwflAdd(mwflScale(radDir, cb), mwflScale(wAxis, sb)))
		p := mwflAdd(center, mwflAdd(mwflScale(radDir, majorR+minorR*cb), mwflScale(wAxis, minorR*sb)))
		return p, n
	}

	for i := 0; i < majorSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			b0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			b1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)

			p00, n00 := ringPtNorm(a0, b0)
			p10, n10 := ringPtNorm(a1, b0)
			p11, n11 := ringPtNorm(a1, b1)
			p01, n01 := ringPtNorm(a0, b1)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)

			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}
}

func mwflSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		return 0
	}
	t := (x - edge0) / (edge1 - edge0)
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return t * t * (3.0 - 2.0*t)
}

func mwflHash2(ix, iz int64, seed int64) float64 {
	h := uint64(ix)*0x9e3779b97f4a7c15 ^ uint64(iz)*0xbf58476d1ce4e5b9 ^ uint64(seed)*0x94d049bb133111eb
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) / (1 << 53)
}

func mwflValueNoise2(x, z float64, seed int64) float64 {
	ix := int64(math.Floor(x))
	iz := int64(math.Floor(z))
	fx := x - float64(ix)
	fz := z - float64(iz)
	ux := fx * fx * (3.0 - 2.0*fx)
	uz := fz * fz * (3.0 - 2.0*fz)

	n00 := mwflHash2(ix, iz, seed)
	n10 := mwflHash2(ix+1, iz, seed)
	n01 := mwflHash2(ix, iz+1, seed)
	n11 := mwflHash2(ix+1, iz+1, seed)

	nx0 := n00 + (n10-n00)*ux
	nx1 := n01 + (n11-n01)*ux
	return nx0 + (nx1-nx0)*uz
}

func mwflFBM2(x, z float64, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	freq := 1.0
	norm := 0.0
	for i := 0; i < 3; i++ {
		sum += amp * mwflValueNoise2(x*freq, z*freq, seed+int64(i*97))
		norm += amp
		amp *= 0.5
		freq *= 2.03
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func mwflNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mwflRNG struct {
	state uint64
}

func mwflNewRNG(seed int64) *mwflRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mwflRNG{state: s}
}

func (r *mwflRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mwflRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func (r *mwflRNG) RangeF(min, max float64) float64 {
	return min + (max-min)*r.Float64()
}

func mwflCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mwflCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mwflCleanZero(v[0]), mwflCleanZero(v[1]), mwflCleanZero(v[2])}
}

func mwflIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mwflParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	r, errR := strconv.ParseUint(s[0:2], 16, 8)
	g, errG := strconv.ParseUint(s[2:4], 16, 8)
	b, errB := strconv.ParseUint(s[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	return [3]float64{
		mwflSRGBToLinear(float64(r) / 255.0),
		mwflSRGBToLinear(float64(g) / 255.0),
		mwflSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mwflSRGBToLinear(c float64) float64 {
	if c <= 0 {
		return 0
	}
	if c >= 1 {
		return 1
	}
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mwflWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshwaterfall-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
