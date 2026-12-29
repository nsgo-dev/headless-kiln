package authormeshcatapult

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
	mcstDefaultPreset      = "medieval"
	mcstDefaultWidth       = 18.0
	mcstDefaultDepth       = 18.0
	mcstDefaultWallHeight  = 5.5
	mcstDefaultKeepHeight  = 12.0
	mcstDefaultTowerRadius = 2.0
	mcstDefaultTowers      = 4
	mcstDefaultBattlements = true
	mcstDefaultSegments    = 16
	mcstDefaultSeed        = int64(1)

	mcstMinTowers   = 0
	mcstMaxTowers   = 8
	mcstMinSegments = 8
	mcstMaxSegments = 64
)

// MeshCastleOptions configures BuildMeshCastle and WriteMeshCastleGLB.
type MeshCastleOptions struct {
	Preset      string
	Width       float64
	Depth       float64
	WallHeight  float64
	KeepHeight  float64
	TowerRadius float64
	Towers      int
	Battlements bool
	Segments    int
	Seed        int64
	StoneColor  string
	RoofColor   string
	TrimColor   string
	GateColor   string
	BannerColor string
}

// DefaultMeshCastleOptions returns the default procedural castle landmark generator options.
func DefaultMeshCastleOptions() MeshCastleOptions {
	return MeshCastleOptions{
		Preset:      mcstDefaultPreset,
		Width:       mcstDefaultWidth,
		Depth:       mcstDefaultDepth,
		WallHeight:  mcstDefaultWallHeight,
		KeepHeight:  mcstDefaultKeepHeight,
		TowerRadius: mcstDefaultTowerRadius,
		Towers:      mcstDefaultTowers,
		Battlements: mcstDefaultBattlements,
		Segments:    mcstDefaultSegments,
		Seed:        mcstDefaultSeed,
	}
}

// MeshCastleReport summarizes a BuildMeshCastle or WriteMeshCastleGLB run.
type MeshCastleReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	WallHeight  float64    `json:"wallHeight"`
	KeepHeight  float64    `json:"keepHeight"`
	TowerRadius float64    `json:"towerRadius"`
	Towers      int        `json:"towers"`
	Battlements bool       `json:"battlements"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mcstPalette struct {
	stone     string
	roof      string
	trim      string
	gate      string
	banner    string
	courtyard string
}

func mcstPresetPalette(preset string) mcstPalette {
	switch preset {
	case "fairytale":
		return mcstPalette{
			stone:     "#e8e2d5",
			roof:      "#28548a",
			trim:      "#d4b86a",
			gate:      "#5c3e26",
			banner:    "#c8324c",
			courtyard: "#cbc3b4",
		}
	case "ruined":
		return mcstPalette{
			stone:     "#6e7062",
			roof:      "#464b46",
			trim:      "#525a48",
			gate:      "#3c3026",
			banner:    "#5c4a3a",
			courtyard: "#5a5e50",
		}
	case "kasbah":
		return mcstPalette{
			stone:     "#c89d6c",
			roof:      "#a86a42",
			trim:      "#e0c49a",
			gate:      "#4f3420",
			banner:    "#b83c24",
			courtyard: "#b58a5c",
		}
	case "dread":
		return mcstPalette{
			stone:     "#23222a",
			roof:      "#1a1c22",
			trim:      "#363240",
			gate:      "#1f1e24",
			banner:    "#d9264e",
			courtyard: "#1c1b22",
		}
	default: // medieval
		return mcstPalette{
			stone:     "#8c887e",
			roof:      "#3d4c5c",
			trim:      "#6a665e",
			gate:      "#4a3525",
			banner:    "#a82424",
			courtyard: "#747066",
		}
	}
}

type mcstNormalizedOpts struct {
	preset         string
	width          float64
	depth          float64
	wallHeight     float64
	keepHeight     float64
	towerRadius    float64
	towers         int
	battlements    bool
	segments       int
	seed           int64
	stoneColor     [3]float64
	roofColor      [3]float64
	trimColor      [3]float64
	gateColor      [3]float64
	bannerColor    [3]float64
	courtyardColor [3]float64
}

func mcstNormalizeOptions(opts MeshCastleOptions) (mcstNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mcstDefaultPreset
	}
	switch preset {
	case "medieval", "fairytale", "ruined", "kasbah", "dread":
	default:
		return mcstNormalizedOpts{}, fmt.Errorf("gen mesh castle: unsupported preset %q (want medieval, fairytale, ruined, kasbah, or dread)", opts.Preset)
	}

	if !mcstIsFinite(opts.Width) || opts.Width <= 0 {
		return mcstNormalizedOpts{}, fmt.Errorf("gen mesh castle: width must be finite and > 0, got %v", opts.Width)
	}
	if !mcstIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mcstNormalizedOpts{}, fmt.Errorf("gen mesh castle: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mcstIsFinite(opts.WallHeight) || opts.WallHeight <= 0 {
		return mcstNormalizedOpts{}, fmt.Errorf("gen mesh castle: wall-height must be finite and > 0, got %v", opts.WallHeight)
	}
	if !mcstIsFinite(opts.KeepHeight) || opts.KeepHeight <= 0 {
		return mcstNormalizedOpts{}, fmt.Errorf("gen mesh castle: keep-height must be finite and > 0, got %v", opts.KeepHeight)
	}
	if !mcstIsFinite(opts.TowerRadius) || opts.TowerRadius <= 0 {
		return mcstNormalizedOpts{}, fmt.Errorf("gen mesh castle: tower-radius must be finite and > 0, got %v", opts.TowerRadius)
	}
	if opts.Towers < mcstMinTowers || opts.Towers > mcstMaxTowers {
		return mcstNormalizedOpts{}, fmt.Errorf("gen mesh castle: towers must be in [%d, %d], got %d", mcstMinTowers, mcstMaxTowers, opts.Towers)
	}
	if opts.Segments < mcstMinSegments || opts.Segments > mcstMaxSegments {
		return mcstNormalizedOpts{}, fmt.Errorf("gen mesh castle: segments must be in [%d, %d], got %d", mcstMinSegments, mcstMaxSegments, opts.Segments)
	}

	pal := mcstPresetPalette(preset)

	parseOrDefault := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mcstParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	stoneColor, err := parseOrDefault(opts.StoneColor, pal.stone, "stone-color")
	if err != nil {
		return mcstNormalizedOpts{}, err
	}
	roofColor, err := parseOrDefault(opts.RoofColor, pal.roof, "roof-color")
	if err != nil {
		return mcstNormalizedOpts{}, err
	}
	trimColor, err := parseOrDefault(opts.TrimColor, pal.trim, "trim-color")
	if err != nil {
		return mcstNormalizedOpts{}, err
	}
	gateColor, err := parseOrDefault(opts.GateColor, pal.gate, "gate-color")
	if err != nil {
		return mcstNormalizedOpts{}, err
	}
	bannerColor, err := parseOrDefault(opts.BannerColor, pal.banner, "banner-color")
	if err != nil {
		return mcstNormalizedOpts{}, err
	}
	courtyardColor, err := mcstParseHexRGBLinear(pal.courtyard)
	if err != nil {
		return mcstNormalizedOpts{}, err
	}

	return mcstNormalizedOpts{
		preset:         preset,
		width:          opts.Width,
		depth:          opts.Depth,
		wallHeight:     opts.WallHeight,
		keepHeight:     opts.KeepHeight,
		towerRadius:    opts.TowerRadius,
		towers:         opts.Towers,
		battlements:    opts.Battlements,
		segments:       opts.Segments,
		seed:           opts.Seed,
		stoneColor:     stoneColor,
		roofColor:      roofColor,
		trimColor:      trimColor,
		gateColor:      gateColor,
		bannerColor:    bannerColor,
		courtyardColor: courtyardColor,
	}, nil
}

type mcstMeshes struct {
	stone     *mcstSubmesh
	roof      *mcstSubmesh
	trim      *mcstSubmesh
	gate      *mcstSubmesh
	banner    *mcstSubmesh
	courtyard *mcstSubmesh
}

// BuildMeshCastle constructs a deterministic procedural castle landmark model.
func BuildMeshCastle(opts MeshCastleOptions) (*scenemodel.Built, MeshCastleReport, error) {
	cfg, err := mcstNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCastleReport{}, err
	}

	ms := &mcstMeshes{
		stone:     &mcstSubmesh{},
		roof:      &mcstSubmesh{},
		trim:      &mcstSubmesh{},
		gate:      &mcstSubmesh{},
		banner:    &mcstSubmesh{},
		courtyard: &mcstSubmesh{},
	}
	rng := mcstNewRNG(cfg.seed)

	switch cfg.preset {
	case "medieval":
		mcstBuildMedieval(cfg, rng, ms)
	case "fairytale":
		mcstBuildFairytale(cfg, rng, ms)
	case "ruined":
		mcstBuildRuined(cfg, rng, ms)
	case "kasbah":
		mcstBuildKasbah(cfg, rng, ms)
	case "dread":
		mcstBuildDread(cfg, rng, ms)
	}

	stoneRough, stoneMetal := float32(0.84), float32(0.02)
	roofRough, roofMetal := float32(0.58), float32(0.12)
	trimRough, trimMetal := float32(0.72), float32(0.08)
	gateRough, gateMetal := float32(0.55), float32(0.35)
	bannerRough, bannerMetal := float32(0.74), float32(0.04)
	courtRough, courtMetal := float32(0.88), float32(0.02)
	var bannerEmissive math3d.Vec3

	switch cfg.preset {
	case "fairytale":
		stoneRough = 0.72
		roofRough, roofMetal = 0.44, 0.16
		trimRough, trimMetal = 0.36, 0.58
		bannerRough = 0.65
	case "ruined":
		stoneRough = 0.92
		roofRough = 0.86
		trimRough = 0.90
		gateRough, gateMetal = 0.80, 0.25
		courtRough = 0.94
	case "kasbah":
		stoneRough = 0.90
		roofRough = 0.84
		trimRough = 0.86
		gateRough, gateMetal = 0.72, 0.12
		courtRough = 0.92
	case "dread":
		stoneRough, stoneMetal = 0.34, 0.24
		roofRough, roofMetal = 0.28, 0.86
		trimRough, trimMetal = 0.38, 0.62
		gateRough, gateMetal = 0.32, 0.88
		bannerRough, bannerMetal = 0.25, 0.05
		bannerEmissive = math3d.Vec3{
			X: float32(cfg.bannerColor[0] * 2.4),
			Y: float32(cfg.bannerColor[1] * 2.4),
			Z: float32(cfg.bannerColor[2] * 2.4),
		}
		courtRough, courtMetal = 0.48, 0.18
	}

	type mcstSpec struct {
		sub *mcstSubmesh
		mat scenemodel.Material
	}
	specs := []mcstSpec{
		{
			sub: ms.stone,
			mat: scenemodel.Material{
				Name:      "castle_stone",
				BaseColor: mcstVec4(cfg.stoneColor),
				Roughness: stoneRough,
				Metallic:  stoneMetal,
			},
		},
		{
			sub: ms.roof,
			mat: scenemodel.Material{
				Name:      "castle_roof",
				BaseColor: mcstVec4(cfg.roofColor),
				Roughness: roofRough,
				Metallic:  roofMetal,
			},
		},
		{
			sub: ms.trim,
			mat: scenemodel.Material{
				Name:      "castle_trim",
				BaseColor: mcstVec4(cfg.trimColor),
				Roughness: trimRough,
				Metallic:  trimMetal,
			},
		},
		{
			sub: ms.gate,
			mat: scenemodel.Material{
				Name:      "castle_gate",
				BaseColor: mcstVec4(cfg.gateColor),
				Roughness: gateRough,
				Metallic:  gateMetal,
			},
		},
		{
			sub: ms.banner,
			mat: scenemodel.Material{
				Name:      "castle_banner",
				BaseColor: mcstVec4(cfg.bannerColor),
				Roughness: bannerRough,
				Metallic:  bannerMetal,
				Emissive:  bannerEmissive,
			},
		},
		{
			sub: ms.courtyard,
			mat: scenemodel.Material{
				Name:      "castle_courtyard",
				BaseColor: mcstVec4(cfg.courtyardColor),
				Roughness: courtRough,
				Metallic:  courtMetal,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.WithArea(sp.sub.positions, sp.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("castle")
	if err := root.AddChild(node); err != nil {
		return nil, MeshCastleReport{}, fmt.Errorf("gen mesh castle: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"castle": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "castle",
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

	rep := MeshCastleReport{
		Preset:      cfg.preset,
		Width:       cfg.width,
		Depth:       cfg.depth,
		WallHeight:  cfg.wallHeight,
		KeepHeight:  cfg.keepHeight,
		TowerRadius: cfg.towerRadius,
		Towers:      cfg.towers,
		Battlements: cfg.battlements,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mcstCleanVec3(bMin),
		BoundsMax:   mcstCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshCastleGLB generates a procedural castle landmark and writes it atomically to outPath.
func WriteMeshCastleGLB(outPath string, opts MeshCastleOptions) (MeshCastleReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCastleReport{}, errors.New("gen mesh castle: output path is required")
	}

	built, rep, err := BuildMeshCastle(opts)
	if err != nil {
		return MeshCastleReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCastleReport{}, fmt.Errorf("gen mesh castle: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCastleReport{}, fmt.Errorf("gen mesh castle: mkdir: %w", err)
	}
	if err := mcstWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCastleReport{}, fmt.Errorf("gen mesh castle: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mcstVec4(c [3]float64) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(c[0]),
		Y: float32(c[1]),
		Z: float32(c[2]),
		W: 1.0,
	}
}

// mcstSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mcstSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcstSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcstNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcstSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mcstSubmesh) AddQuad(a, b, c, d mcstVec3, ua, va, ub, vb, uc, vc, ud, vd float64) {
	nx, ny, nz := mcstTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, ua, va)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, ub, vb)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, uc, vc)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, ud, vd)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

type mcstVec3 struct {
	x, y, z float64
}

func mcstAdd(a, b mcstVec3) mcstVec3 { return mcstVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mcstSub(a, b mcstVec3) mcstVec3 { return mcstVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mcstScale(a mcstVec3, s float64) mcstVec3 { return mcstVec3{a.x * s, a.y * s, a.z * s} }

func mcstCross(a, b mcstVec3) mcstVec3 {
	return mcstVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mcstUnit(a mcstVec3) mcstVec3 {
	nx, ny, nz := mcstNormalize3(a.x, a.y, a.z)
	return mcstVec3{nx, ny, nz}
}

func mcstOrthoBasis(axis mcstVec3) (mcstVec3, mcstVec3, mcstVec3) {
	w := mcstUnit(axis)
	ref := mcstVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mcstVec3{1, 0, 0}
	}
	u := mcstUnit(mcstCross(ref, w))
	v := mcstUnit(mcstCross(w, u))
	return u, v, w
}

func mcstRotY(p mcstVec3, cx, cz, angle float64) mcstVec3 {
	if math.Abs(angle) < 1e-12 {
		return p
	}
	c, s := math.Cos(angle), math.Sin(angle)
	dx, dz := p.x-cx, p.z-cz
	return mcstVec3{
		x: cx + dx*c + dz*s,
		y: p.y,
		z: cz - dx*s + dz*c,
	}
}

// mcstAddBox adds a rectangular prism grounded at y0 with dimensions (sx, sy, sz) rotated around Y.
func mcstAddBox(m *mcstSubmesh, cx, y0, cz, sx, sy, sz, rotY float64) {
	mcstAddTaperedBox(m, cx, y0, cz, sx, sz, sx, sz, sy, rotY)
}

// mcstAddTaperedBox adds a battered/tapered rectangular prism from y0 to y0+sy.
func mcstAddTaperedBox(m *mcstSubmesh, cx, y0, cz, sx0, sz0, sx1, sz1, sy, rotY float64) {
	if sx0 <= 1e-6 && sx1 <= 1e-6 || sz0 <= 1e-6 && sz1 <= 1e-6 || sy <= 1e-6 {
		return
	}
	hx0, hz0 := 0.5*sx0, 0.5*sz0
	hx1, hz1 := 0.5*sx1, 0.5*sz1
	y1 := y0 + sy

	pt := func(x, y, z float64) mcstVec3 {
		return mcstRotY(mcstVec3{cx + x, y, cz + z}, cx, cz, rotY)
	}

	bFL := pt(-hx0, y0, hz0)
	bFR := pt(hx0, y0, hz0)
	bBR := pt(hx0, y0, -hz0)
	bBL := pt(-hx0, y0, -hz0)

	tFL := pt(-hx1, y1, hz1)
	tFR := pt(hx1, y1, hz1)
	tBR := pt(hx1, y1, -hz1)
	tBL := pt(-hx1, y1, -hz1)

	uvScale := 0.25
	uX := math.Max(sx0, sx1) * uvScale
	uZ := math.Max(sz0, sz1) * uvScale
	vY := sy * uvScale

	// Front (+Z), Back (-Z), Right (+X), Left (-X), Top (+Y), Bottom (-Y).
	m.AddQuad(bFL, bFR, tFR, tFL, 0, 0, uX, 0, uX, vY, 0, vY)
	m.AddQuad(bBR, bBL, tBL, tBR, 0, 0, uX, 0, uX, vY, 0, vY)
	m.AddQuad(bFR, bBR, tBR, tFR, 0, 0, uZ, 0, uZ, vY, 0, vY)
	m.AddQuad(bBL, bFL, tFL, tBL, 0, 0, uZ, 0, uZ, vY, 0, vY)
	if sx1 > 1e-6 && sz1 > 1e-6 {
		m.AddQuad(tFL, tFR, tBR, tBL, 0, 0, uX, 0, uX, uZ, 0, uZ)
	}
	if sx0 > 1e-6 && sz0 > 1e-6 {
		m.AddQuad(bBL, bBR, bFR, bFL, 0, 0, uX, 0, uX, uZ, 0, uZ)
	}
}

// mcstAddPitchedRoof adds a 4-sided hipped or gabled roof prism over a rectangular footprint.
func mcstAddPitchedRoof(m *mcstSubmesh, cx, y0, cz, sx, sz, h, ridgeRatio float64) {
	if sx <= 1e-6 || sz <= 1e-6 || h <= 1e-6 {
		return
	}
	hx, hz := 0.5*sx, 0.5*sz
	rx := hx * ridgeRatio
	if rx < 0 {
		rx = 0
	}
	y1 := y0 + h

	bFL := mcstVec3{cx - hx, y0, cz + hz}
	bFR := mcstVec3{cx + hx, y0, cz + hz}
	bBR := mcstVec3{cx + hx, y0, cz - hz}
	bBL := mcstVec3{cx - hx, y0, cz - hz}
	rL := mcstVec3{cx - rx, y1, cz}
	rR := mcstVec3{cx + rx, y1, cz}

	uX := sx * 0.3
	uZ := sz * 0.3
	vH := math.Hypot(hz, h) * 0.3

	// Front slope (+Z) and back slope (-Z).
	m.AddQuad(bFL, bFR, rR, rL, 0, 0, uX, 0, uX*(0.5+0.5*ridgeRatio), vH, uX*(0.5-0.5*ridgeRatio), vH)
	m.AddQuad(bBR, bBL, rL, rR, 0, 0, uX, 0, uX*(0.5+0.5*ridgeRatio), vH, uX*(0.5-0.5*ridgeRatio), vH)

	// Right and left triangular hip/gable ends.
	addTriFace := func(a, b, c mcstVec3) {
		nx, ny, nz := mcstTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
		ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, 0, 0)
		ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, uZ, 0)
		ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, 0.5*uZ, vH)
		m.AddTri(ia, ib, ic)
	}
	addTriFace(bFR, bBR, rR)
	addTriFace(bBL, bFL, rL)

	// Underside cap (-Y).
	m.AddQuad(bBL, bBR, bFR, bFL, 0, 0, uX, 0, uX, uZ, 0, uZ)
}

// mcstAddCylinder adds a vertical cylinder, frustum, or cone from y0 to y0+h.
func mcstAddCylinder(m *mcstSubmesh, cx, y0, cz, r0, r1, h float64, segs int, flatSides, capBottom, capTop bool) {
	if h <= 1e-6 || segs < 3 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	y1 := y0 + h
	dr := r1 - r0
	lenM := math.Hypot(h, dr)
	nr := h / lenM
	ny := -dr / lenM

	for s := 0; s < segs; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(segs)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
		u0 := float64(s) / float64(segs)
		u1 := float64(s+1) / float64(segs)

		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		n0x, n0y, n0z := nr*c0, ny, nr*s0
		n1x, n1y, n1z := nr*c1, ny, nr*s1
		if flatSides {
			tm := 0.5 * (t0 + t1)
			cm, sm := math.Cos(tm), math.Sin(tm)
			n0x, n0y, n0z = nr*cm, ny, nr*sm
			n1x, n1y, n1z = n0x, n0y, n0z
		}

		if r1 <= 1e-6 {
			// True cone to apex.
			tm := 0.5 * (t0 + t1)
			naX, naY, naZ := nr*math.Cos(tm), ny, nr*math.Sin(tm)
			va := m.AddVertex(cx+r0*c0, y0, cz+r0*s0, n0x, n0y, n0z, u0, 0)
			vb := m.AddVertex(cx+r0*c1, y0, cz+r0*s1, n1x, n1y, n1z, u1, 0)
			vc := m.AddVertex(cx, y1, cz, naX, naY, naZ, 0.5*(u0+u1), 1)
			m.AddTri(va, vc, vb)
		} else if r0 <= 1e-6 {
			// Inverted cone from apex.
			tm := 0.5 * (t0 + t1)
			naX, naY, naZ := nr*math.Cos(tm), ny, nr*math.Sin(tm)
			va := m.AddVertex(cx, y0, cz, naX, naY, naZ, 0.5*(u0+u1), 0)
			vc := m.AddVertex(cx+r1*c1, y1, cz+r1*s1, n1x, n1y, n1z, u1, 1)
			vd := m.AddVertex(cx+r1*c0, y1, cz+r1*s0, n0x, n0y, n0z, u0, 1)
			m.AddTri(va, vd, vc)
		} else {
			va := m.AddVertex(cx+r0*c0, y0, cz+r0*s0, n0x, n0y, n0z, u0, 0)
			vb := m.AddVertex(cx+r0*c1, y0, cz+r0*s1, n1x, n1y, n1z, u1, 0)
			vc := m.AddVertex(cx+r1*c1, y1, cz+r1*s1, n1x, n1y, n1z, u1, 1)
			vd := m.AddVertex(cx+r1*c0, y1, cz+r1*s0, n0x, n0y, n0z, u0, 1)
			m.AddTri(va, vd, vc)
			m.AddTri(va, vc, vb)
		}
	}

	if capBottom && r0 > 1e-6 {
		center := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segs)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+r0*c, y0, cz+r0*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segs; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}

	if capTop && r1 > 1e-6 {
		center := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segs)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+r1*c, y1, cz+r1*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segs; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

// mcstAddCylinderOriented adds a frustum or spike along p0 -> p1.
func mcstAddCylinderOriented(m *mcstSubmesh, p0, p1 mcstVec3, r0, r1 float64, sides int, capStart, capEnd bool) {
	axis := mcstSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	uAxis, vAxis, wAxis := mcstOrthoBasis(axis)
	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mcstVec3, rad, angle float64) mcstVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mcstAdd(base, mcstAdd(mcstScale(uAxis, rad*c), mcstScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mcstVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mcstAdd(mcstScale(uAxis, c), mcstScale(vAxis, s))
		return mcstUnit(mcstAdd(mcstScale(radDir, nr), mcstScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(sides)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		if r1 <= 1e-6 {
			a := ringPt(p0, r0, t0)
			b := ringPt(p0, r0, t1)
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			nm := ringNorm(0.5 * (t0 + t1))
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(p1.x, p1.y, p1.z, nm.x, nm.y, nm.z, 0.5*(u0+u1), 1)
			m.AddTri(va, vb, vc)
		} else {
			a := ringPt(p0, r0, t0)
			b := ringPt(p0, r0, t1)
			c := ringPt(p1, r1, t1)
			d := ringPt(p1, r1, t0)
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
		nStart := mcstScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(sides)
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
			t := 2.0 * math.Pi * float64(s) / float64(sides)
			pt := ringPt(p1, r1, t)
			ring[s] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(t), 0.5+0.5*math.Sin(t))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}
}

// mcstAddDome adds a hemisphere/onion cupola resting at y0 with base radius r and height h.
func mcstAddDome(m *mcstSubmesh, cx, y0, cz, r, h float64, segs int) {
	if r <= 1e-6 || h <= 1e-6 || segs < 4 {
		return
	}
	rings := 6
	for i := 0; i < rings; i++ {
		phi0 := 0.5 * math.Pi * float64(i) / float64(rings)
		phi1 := 0.5 * math.Pi * float64(i+1) / float64(rings)
		r0 := r * math.Cos(phi0)
		r1 := r * math.Cos(phi1)
		py0 := y0 + h*math.Sin(phi0)
		py1 := y0 + h*math.Sin(phi1)
		mcstAddCylinder(m, cx, py0, cz, r0, r1, py1-py0, segs, false, i == 0, false)
	}
}

// mcstAddArchOpening builds a solid wall block facing +Z with a real semicircular arched opening.
func mcstAddArchOpening(m *mcstSubmesh, cx, y0, cz, totalW, totalH, thickness, openW, openH float64, archSegs int) {
	if openW >= totalW*0.92 {
		openW = totalW * 0.80
	}
	archR := 0.5 * openW
	springY := y0 + openH - archR
	if springY < y0+0.2 {
		springY = y0 + 0.2
		archR = math.Min(archR, openH-0.2)
	}
	if y0+totalH < springY+archR+0.25 {
		totalH = (springY - y0) + archR + 0.25
	}

	// Left and right solid piers.
	pierW := 0.5 * (totalW - openW)
	mcstAddBox(m, cx-0.5*openW-0.5*pierW, y0, cz, pierW, totalH, thickness, 0)
	mcstAddBox(m, cx+0.5*openW+0.5*pierW, y0, cz, pierW, totalH, thickness, 0)

	// Upper header above the arch crown.
	crownY := springY + archR
	headerH := (y0 + totalH) - crownY
	if headerH > 1e-4 {
		mcstAddBox(m, cx, crownY, cz, openW, headerH, thickness, 0)
	}

	// Arch spandrel segments connecting the semicircular intrados to crownY.
	if archSegs < 6 {
		archSegs = 6
	}
	hz := 0.5 * thickness
	for i := 0; i < archSegs; i++ {
		a0 := math.Pi * float64(i) / float64(archSegs)
		a1 := math.Pi * float64(i+1) / float64(archSegs)
		// a=0 is +X side, a=Pi is -X side.
		x0 := cx + archR*math.Cos(a0)
		ya0 := springY + archR*math.Sin(a0)
		x1 := cx + archR*math.Cos(a1)
		ya1 := springY + archR*math.Sin(a1)

		// Front face (+Z): BL=(x1, ya1), BR=(x0, ya0), TR=(x0, crownY), TL=(x1, crownY)
		m.AddQuad(
			mcstVec3{x1, ya1, cz + hz},
			mcstVec3{x0, ya0, cz + hz},
			mcstVec3{x0, crownY, cz + hz},
			mcstVec3{x1, crownY, cz + hz},
			0, 0, 1, 0, 1, 1, 0, 1,
		)
		// Back face (-Z):
		m.AddQuad(
			mcstVec3{x0, ya0, cz - hz},
			mcstVec3{x1, ya1, cz - hz},
			mcstVec3{x1, crownY, cz - hz},
			mcstVec3{x0, crownY, cz - hz},
			0, 0, 1, 0, 1, 1, 0, 1,
		)
		// Underside intrados facing into the arch:
		m.AddQuad(
			mcstVec3{x0, ya0, cz + hz},
			mcstVec3{x1, ya1, cz + hz},
			mcstVec3{x1, ya1, cz - hz},
			mcstVec3{x0, ya0, cz - hz},
			0, 0, 1, 0, 1, 1, 0, 1,
		)
	}
}

// mcstAddBattlements places merlons along a straight wall segment from (x0,z0) to (x1,z1).
func mcstAddBattlements(m *mcstSubmesh, x0, z0, x1, z1, yBase, thickness, merlonW, merlonH, gapW float64, stepped, jagged bool, rng *mcstRNG) {
	dx, dz := x1-x0, z1-z0
	dist := math.Hypot(dx, dz)
	if dist < merlonW {
		return
	}
	angle := math.Atan2(-dz, dx)
	step := merlonW + gapW
	count := int(math.Floor((dist + gapW) / step))
	if count < 1 {
		count = 1
	}
	actualSpan := float64(count)*merlonW + float64(count-1)*gapW
	startOff := 0.5 * (dist - actualSpan)
	ux, uz := dx/dist, dz/dist

	for i := 0; i < count; i++ {
		if jagged && rng.Float64() < 0.34 {
			continue
		}
		d := startOff + float64(i)*step + 0.5*merlonW
		mx := x0 + ux*d
		mz := z0 + uz*d
		h := merlonH
		if jagged {
			h *= 0.45 + 0.60*rng.Float64()
		}
		mcstAddBox(m, mx, yBase, mz, merlonW, h, thickness, angle)
		if stepped {
			mcstAddBox(m, mx, yBase+h, mz, merlonW*0.56, h*0.48, thickness*0.92, angle)
		}
	}
}

// mcstAddCircularBattlements places merlons evenly around a circular tower parapet.
func mcstAddCircularBattlements(m *mcstSubmesh, cx, cz, yBase, radius, thickness, merlonH float64, count int, jagged bool, rng *mcstRNG) {
	if count < 4 || radius <= 1e-4 {
		return
	}
	arcW := 2.0 * math.Pi * radius / float64(count) * 0.56
	for i := 0; i < count; i++ {
		if jagged && rng.Float64() < 0.36 {
			continue
		}
		a := 2.0 * math.Pi * float64(i) / float64(count)
		mx := cx + (radius-0.5*thickness)*math.Cos(a)
		mz := cz + (radius-0.5*thickness)*math.Sin(a)
		h := merlonH
		if jagged {
			h *= 0.40 + 0.65*rng.Float64()
		}
		mcstAddBox(m, mx, yBase, mz, thickness, h, arcW, -a)
	}
}

// mcstAddBanner adds a flagpole and waving 3D pennant banner.
func mcstAddBanner(poleMesh, flagMesh *mcstSubmesh, x, y0, z, poleH, flagLen, flagH, dirAngle float64) {
	poleR := math.Max(0.035, poleH*0.02)
	mcstAddCylinder(poleMesh, x, y0, z, poleR*1.15, poleR*0.85, poleH, 8, false, false, true)

	// Pennant ribbon with slight horizontal wave (2 segments, double-sided thin prism).
	c, s := math.Cos(dirAngle), math.Sin(dirAngle)
	px, pz := -s, c // perpendicular for slight wave
	thick := 0.025
	topY := y0 + poleH - 0.06
	botY := topY - flagH
	midY := 0.5 * (topY + botY)

	p0Top := mcstVec3{x, topY, z}
	p0Bot := mcstVec3{x, botY, z}
	p1Top := mcstVec3{x + 0.55*flagLen*c + 0.08*flagLen*px, topY - 0.06*flagH, z + 0.55*flagLen*s + 0.08*flagLen*pz}
	p1Bot := mcstVec3{x + 0.55*flagLen*c + 0.08*flagLen*px, botY + 0.14*flagH, z + 0.55*flagLen*s + 0.08*flagLen*pz}
	p2Tip := mcstVec3{x + flagLen*c - 0.05*flagLen*px, midY, z + flagLen*s - 0.05*flagLen*pz}

	off := mcstVec3{px * thick, 0, pz * thick}
	negOff := mcstVec3{-px * thick, 0, -pz * thick}

	// Front side of pennant.
	flagMesh.AddQuad(mcstAdd(p0Bot, off), mcstAdd(p1Bot, off), mcstAdd(p1Top, off), mcstAdd(p0Top, off), 0, 0, 0.55, 0, 0.55, 1, 0, 1)
	// Back side of pennant.
	flagMesh.AddQuad(mcstAdd(p1Bot, negOff), mcstAdd(p0Bot, negOff), mcstAdd(p0Top, negOff), mcstAdd(p1Top, negOff), 0, 0, 0.55, 0, 0.55, 1, 0, 1)

	// Pennant triangular tip (both sides).
	addTri := func(a, b, c mcstVec3) {
		nx, ny, nz := mcstTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
		ia := flagMesh.AddVertex(a.x, a.y, a.z, nx, ny, nz, 0.55, 0)
		ib := flagMesh.AddVertex(b.x, b.y, b.z, nx, ny, nz, 1.0, 0.5)
		ic := flagMesh.AddVertex(c.x, c.y, c.z, nx, ny, nz, 0.55, 1)
		flagMesh.AddTri(ia, ib, ic)
	}
	addTri(mcstAdd(p1Bot, off), mcstAdd(p2Tip, off), mcstAdd(p1Top, off))
	addTri(mcstAdd(p1Top, negOff), mcstAdd(p2Tip, negOff), mcstAdd(p1Bot, negOff))
}

// mcstAddPortcullis adds vertical and horizontal iron bars inside a +Z gateway opening.
func mcstAddPortcullis(m *mcstSubmesh, cx, y0, cz, openW, openH float64) {
	barR := math.Max(0.035, openW*0.022)
	vBars := 5
	for i := 0; i < vBars; i++ {
		t := (float64(i) + 0.5) / float64(vBars)
		bx := cx - 0.5*openW + t*openW
		// Slightly raised portcullis so it clears the threshold dramatically.
		mcstAddCylinder(m, bx, y0+0.25*openH, cz, barR, barR, openH*0.72, 6, false, true, true)
	}
	hBars := 3
	for j := 0; j < hBars; j++ {
		by := y0 + 0.34*openH + float64(j)*openH*0.20
		mcstAddBox(m, cx, by, cz, openW*0.96, barR*1.6, barR*1.6, 0)
	}
}

// mcstTowerPositions computes deterministic perimeter tower positions for counts 0..8.
func mcstTowerPositions(w, d float64, count int) [][2]float64 {
	hw, hd := 0.5*w, 0.5*d
	all := [][2]float64{
		{-hw, hd},  // front-left
		{hw, hd},   // front-right
		{hw, -hd},  // back-right
		{-hw, -hd}, // back-left
		{0, -hd},   // back-center
		{-hw, 0},   // left-center
		{hw, 0},    // right-center
		{0, hd},    // front-center (offset/flank handled by caller if needed)
	}
	if count <= 0 {
		return nil
	}
	if count > len(all) {
		count = len(all)
	}
	return all[:count]
}

// mcstAddWallPerimeter builds the 4 curtain walls with a front (+Z) gatehouse gap.
func mcstAddWallPerimeter(stone, trim *mcstSubmesh, w, d, y0, wallH, wallT, gateW float64, battlements, stepped, jagged bool, rng *mcstRNG) {
	hw, hd := 0.5*w, 0.5*d

	// Back wall (-Z).
	mcstAddBox(stone, 0, y0, -hd, w, wallH, wallT, 0)
	// Left wall (-X) and Right wall (+X).
	mcstAddBox(stone, -hw, y0, 0, wallT, wallH, d, 0)
	mcstAddBox(stone, hw, y0, 0, wallT, wallH, d, 0)

	// Front wall (+Z) split left and right of gatehouse.
	sideSpan := 0.5 * (w - gateW)
	if sideSpan > 0.2 {
		mcstAddBox(stone, -0.5*gateW-0.5*sideSpan, y0, hd, sideSpan, wallH, wallT, 0)
		mcstAddBox(stone, 0.5*gateW+0.5*sideSpan, y0, hd, sideSpan, wallH, wallT, 0)
	}

	// Decorative stringcourse trim band near top of curtain walls.
	trimY := y0 + wallH*0.86
	trimH := math.Max(0.16, wallH*0.045)
	mcstAddBox(trim, 0, trimY, -hd, w+0.18, trimH, wallT+0.18, 0)
	mcstAddBox(trim, -hw, trimY, 0, wallT+0.18, trimH, d+0.18, 0)
	mcstAddBox(trim, hw, trimY, 0, wallT+0.18, trimH, d+0.18, 0)
	if sideSpan > 0.2 {
		mcstAddBox(trim, -0.5*gateW-0.5*sideSpan, trimY, hd, sideSpan+0.12, trimH, wallT+0.18, 0)
		mcstAddBox(trim, 0.5*gateW+0.5*sideSpan, trimY, hd, sideSpan+0.12, trimH, wallT+0.18, 0)
	}

	if battlements {
		mW := math.Max(0.55, wallT*0.58)
		mH := math.Max(0.65, wallH*0.16)
		mGap := mW * 0.72
		parapetT := wallT * 0.42
		yTop := y0 + wallH
		// Outer parapet battlements along all 4 sides.
		mcstAddBattlements(stone, -hw, -hd-0.5*wallT+0.5*parapetT, hw, -hd-0.5*wallT+0.5*parapetT, yTop, parapetT, mW, mH, mGap, stepped, jagged, rng)
		mcstAddBattlements(stone, -hw-0.5*wallT+0.5*parapetT, -hd, -hw-0.5*wallT+0.5*parapetT, hd, yTop, parapetT, mW, mH, mGap, stepped, jagged, rng)
		mcstAddBattlements(stone, hw+0.5*wallT-0.5*parapetT, -hd, hw+0.5*wallT-0.5*parapetT, hd, yTop, parapetT, mW, mH, mGap, stepped, jagged, rng)
		if sideSpan > 0.4 {
			mcstAddBattlements(stone, -hw, hd+0.5*wallT-0.5*parapetT, -0.5*gateW, hd+0.5*wallT-0.5*parapetT, yTop, parapetT, mW, mH, mGap, stepped, jagged, rng)
			mcstAddBattlements(stone, 0.5*gateW, hd+0.5*wallT-0.5*parapetT, hw, hd+0.5*wallT-0.5*parapetT, yTop, parapetT, mW, mH, mGap, stepped, jagged, rng)
		}
	}
}

// mcstBuildMedieval builds a classic square medieval stone castle with 4 corner watchtowers,
// conical slate roofs, arched gatehouse with portcullis, and central multi-story stone keep.
func mcstBuildMedieval(cfg mcstNormalizedOpts, rng *mcstRNG, ms *mcstMeshes) {
	w, d := cfg.width, cfg.depth
	wallH := cfg.wallHeight
	keepH := cfg.keepHeight
	tRad := cfg.towerRadius
	segs := cfg.segments
	wallT := math.Max(1.0, math.Min(w, d)*0.075)
	plinthH := 0.35

	// Grounded courtyard plinth and entry causeway.
	mcstAddBox(ms.courtyard, 0, 0, 0, w+tRad*1.4, plinthH, d+tRad*1.4, 0)
	mcstAddBox(ms.courtyard, 0, 0, 0.5*d+tRad*1.3, math.Max(3.2, w*0.24), plinthH*0.85, tRad*1.6, 0)

	// Gatehouse dimensions on +Z wall.
	gateW := math.Min(w*0.30, math.Max(3.6, tRad*2.2))
	gateH := wallH * 1.28
	gateD := wallT * 1.65

	// Curtain walls + battlements.
	mcstAddWallPerimeter(ms.stone, ms.trim, w, d, plinthH, wallH, wallT, gateW, cfg.battlements, false, false, rng)

	// Arched gatehouse with twin bastions, timber gate, portcullis, and flanking banners.
	openW := gateW * 0.46
	openH := math.Min(wallH*0.72, openW*1.32)
	mcstAddArchOpening(ms.stone, 0, plinthH, 0.5*d+0.15, gateW, gateH, gateD, openW, openH, segs/2+4)
	mcstAddBox(ms.trim, 0, plinthH+gateH*0.86, 0.5*d+0.15, gateW+0.24, 0.24, gateD+0.24, 0)
	// Twin gatehouse flanking turrets.
	for _, sign := range []float64{-1, 1} {
		gx := sign * (0.5*gateW + 0.15)
		gz := 0.5*d + 0.45*gateD
		mcstAddCylinder(ms.stone, gx, plinthH, gz, tRad*0.58, tRad*0.54, gateH*1.06, segs, false, true, true)
		mcstAddCylinder(ms.roof, gx, plinthH+gateH*1.06, gz, tRad*0.68, 0, tRad*1.15, segs, false, true, false)
	}
	if cfg.battlements {
		mcstAddBattlements(ms.stone, -0.5*gateW, 0.5*d+0.15+0.42*gateD, 0.5*gateW, 0.5*d+0.15+0.42*gateD, plinthH+gateH, gateD*0.22, 0.55, 0.72, 0.40, false, false, rng)
	}
	// Recessed timber doors and iron portcullis.
	mcstAddBox(ms.gate, 0, plinthH, 0.5*d-0.12*gateD, openW*0.96, openH*0.88, 0.22, 0)
	mcstAddPortcullis(ms.gate, 0, plinthH, 0.5*d+0.32*gateD, openW, openH)
	// Heraldic banners flanking the gatehouse.
	for _, sign := range []float64{-1, 1} {
		mcstAddBanner(ms.gate, ms.banner, sign*gateW*0.36, plinthH+gateH, 0.5*d+0.40*gateD, 2.2, 1.35, 0.65, 0.35+0.2*rng.Float64())
	}

	// Perimeter watchtowers with flared bases, corbel rings, battlements, and conical slate roofs.
	towerPts := mcstTowerPositions(w, d, cfg.towers)
	for i, pt := range towerPts {
		tx, tz := pt[0], pt[1]
		if i == 7 {
			// Avoid overlapping front gatehouse: offset to flank.
			tx = 0.28 * w
		}
		tH := wallH * (1.36 + (rng.Float64()-0.5)*0.06)
		// Flared plinth + main shaft + corbel gallery.
		mcstAddCylinder(ms.stone, tx, 0, tz, tRad*1.18, tRad*1.02, plinthH+wallH*0.20, segs, false, true, false)
		mcstAddCylinder(ms.stone, tx, plinthH+wallH*0.20, tz, tRad*1.02, tRad*0.96, tH-wallH*0.20, segs, false, false, true)
		mcstAddCylinder(ms.trim, tx, plinthH+tH-0.45, tz, tRad*0.98, tRad*1.12, 0.45, segs, false, true, true)
		if cfg.battlements {
			mcstAddCircularBattlements(ms.stone, tx, tz, plinthH+tH, tRad*1.10, 0.32, 0.68, 10, false, rng)
		}
		// Conical slate roof + finial.
		roofBaseY := plinthH + tH + 0.15
		roofH := tRad * 1.85
		mcstAddCylinder(ms.roof, tx, roofBaseY, tz, tRad*1.22, 0, roofH, segs, false, true, false)
		mcstAddCylinder(ms.trim, tx, roofBaseY+roofH-0.05, tz, 0.08, 0.02, 0.65, 8, false, false, true)
	}

	// Central multi-story stone keep.
	keepW := math.Min(w*0.44, math.Max(4.2, w-wallT*2-tRad*2.2))
	keepD := math.Min(d*0.44, math.Max(4.2, d-wallT*2-tRad*2.2))
	keepBaseH := keepH * 0.62
	keepUpperH := keepH * 0.38

	// Battered lower keep plinth + main story.
	mcstAddTaperedBox(ms.stone, 0, plinthH, -0.06*d, keepW*1.10, keepD*1.10, keepW, keepD, keepBaseH*0.25, 0)
	mcstAddBox(ms.stone, 0, plinthH+keepBaseH*0.25, -0.06*d, keepW, keepBaseH*0.75, keepD, 0)
	mcstAddBox(ms.trim, 0, plinthH+keepBaseH-0.25, -0.06*d, keepW+0.28, 0.28, keepD+0.28, 0)

	// Upper keep story setback.
	upW, upD := keepW*0.82, keepD*0.82
	mcstAddBox(ms.stone, 0, plinthH+keepBaseH, -0.06*d, upW, keepUpperH, upD, 0)
	mcstAddBox(ms.trim, 0, plinthH+keepH-0.26, -0.06*d, upW+0.24, 0.26, upD+0.24, 0)

	// 4 square corner turrets on the keep.
	ktSize := math.Max(0.95, upW*0.22)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			kx := sx * (0.5*upW + 0.05)
			kz := -0.06*d + sz*(0.5*upD+0.05)
			mcstAddBox(ms.stone, kx, plinthH+keepBaseH*0.85, kz, ktSize, keepUpperH+0.95, ktSize, 0)
			mcstAddPitchedRoof(ms.roof, kx, plinthH+keepBaseH*0.85+keepUpperH+0.95, kz, ktSize*1.18, ktSize*1.18, ktSize*1.10, 0.0)
		}
	}

	if cfg.battlements {
		ky := plinthH + keepH
		kcz := -0.06 * d
		mcstAddBattlements(ms.stone, -0.5*upW, kcz+0.5*upD-0.22, 0.5*upW, kcz+0.5*upD-0.22, ky, 0.42, 0.58, 0.72, 0.42, false, false, rng)
		mcstAddBattlements(ms.stone, -0.5*upW, kcz-0.5*upD+0.22, 0.5*upW, kcz-0.5*upD+0.22, ky, 0.42, 0.58, 0.72, 0.42, false, false, rng)
		mcstAddBattlements(ms.stone, -0.5*upW+0.22, kcz-0.5*upD, -0.5*upW+0.22, kcz+0.5*upD, ky, 0.42, 0.58, 0.72, 0.42, false, false, rng)
		mcstAddBattlements(ms.stone, 0.5*upW-0.22, kcz-0.5*upD, 0.5*upW-0.22, kcz+0.5*upD, ky, 0.42, 0.58, 0.72, 0.42, false, false, rng)
	}

	// Keep pitched roof + grand central banner.
	mcstAddPitchedRoof(ms.roof, 0, plinthH+keepH, -0.06*d, upW*0.86, upD*0.86, keepH*0.20, 0.45)
	mcstAddBanner(ms.gate, ms.banner, 0, plinthH+keepH+keepH*0.20, -0.06*d, 3.2, 2.2, 0.95, 0.25+0.2*rng.Float64())

	// Keep front entrance door + steps.
	mcstAddBox(ms.gate, 0, plinthH, -0.06*d+0.5*keepD+0.05, keepW*0.26, math.Min(2.8, keepBaseH*0.42), 0.24, 0)
	mcstAddBox(ms.trim, 0, plinthH, -0.06*d+0.5*keepD+0.55, keepW*0.36, 0.30, 0.95, 0)
}

// mcstBuildFairytale builds a romantic ivory fairytale chateau with slender tall towers,
// steep blue conical spires, protruding dormer turrets, arched entry bridge, and ornate pennants.
func mcstBuildFairytale(cfg mcstNormalizedOpts, rng *mcstRNG, ms *mcstMeshes) {
	w, d := cfg.width, cfg.depth
	wallH := cfg.wallHeight
	keepH := cfg.keepHeight
	tRad := cfg.towerRadius * 0.84 // slender ivory towers
	segs := cfg.segments
	wallT := math.Max(0.9, math.Min(w, d)*0.065)
	plinthH := 0.55

	// Elevated terraced stone courtyard.
	mcstAddBox(ms.courtyard, 0, 0, 0, w+tRad*1.4, plinthH, d+tRad*1.4, 0)
	mcstAddBox(ms.trim, 0, plinthH-0.12, 0, w+tRad*1.55, 0.14, d+tRad*1.55, 0)

	// Arched stone entry bridge in front of the +Z gate.
	gateW := math.Min(w*0.28, math.Max(3.4, tRad*2.4))
	bridgeLen := math.Max(3.6, d*0.28)
	bridgeW := gateW * 0.84
	bridgeZ := 0.5*d + 0.5*bridgeLen + 0.4
	// Bridge piers + arched span + timber walkway + low balustrades.
	mcstAddBox(ms.stone, 0, 0, bridgeZ-0.38*bridgeLen, bridgeW, plinthH+0.45, bridgeLen*0.24, 0)
	mcstAddBox(ms.stone, 0, 0, bridgeZ+0.38*bridgeLen, bridgeW, plinthH+0.45, bridgeLen*0.24, 0)
	mcstAddBox(ms.gate, 0, plinthH+0.32, bridgeZ, bridgeW*0.86, 0.18, bridgeLen, 0)
	for _, sign := range []float64{-1, 1} {
		mcstAddBox(ms.stone, sign*(0.5*bridgeW-0.16), plinthH+0.42, bridgeZ, 0.30, 0.72, bridgeLen, 0)
		mcstAddBox(ms.trim, sign*(0.5*bridgeW-0.16), plinthH+1.14, bridgeZ, 0.36, 0.12, bridgeLen+0.12, 0)
	}

	// Curtain walls.
	mcstAddWallPerimeter(ms.stone, ms.trim, w, d, plinthH, wallH, wallT, gateW, cfg.battlements, false, false, rng)

	// Ornate arched gatehouse with slender spirelets.
	gateH := wallH * 1.32
	openW := gateW * 0.48
	openH := math.Min(wallH*0.76, openW*1.45)
	mcstAddArchOpening(ms.stone, 0, plinthH, 0.5*d+0.12, gateW, gateH, wallT*1.45, openW, openH, segs/2+4)
	mcstAddPitchedRoof(ms.roof, 0, plinthH+gateH, 0.5*d+0.12, gateW*1.08, wallT*1.75, gateW*0.55, 0.55)
	mcstAddBox(ms.gate, 0, plinthH, 0.5*d-0.15, openW*0.92, openH*0.90, 0.20, 0)
	mcstAddBanner(ms.trim, ms.banner, 0, plinthH+gateH+gateW*0.55, 0.5*d+0.12, 2.4, 1.5, 0.55, 0.30)

	// Slender corner & perimeter towers with steep blue spires, dormer turrets, and pennants.
	towerPts := mcstTowerPositions(w, d, cfg.towers)
	for i, pt := range towerPts {
		tx, tz := pt[0], pt[1]
		if i == 7 {
			tx = 0.28 * w
		}
		tH := wallH * (1.62 + (rng.Float64()-0.5)*0.12)
		// Slender ivory shaft with gilded trim bands.
		mcstAddCylinder(ms.stone, tx, 0, tz, tRad*1.12, tRad*0.95, plinthH+tH*0.25, segs, false, true, false)
		mcstAddCylinder(ms.stone, tx, plinthH+tH*0.25, tz, tRad*0.95, tRad*0.92, tH*0.75, segs, false, false, true)
		mcstAddCylinder(ms.trim, tx, plinthH+tH*0.55, tz, tRad*1.02, tRad*1.02, 0.22, segs, false, true, true)
		mcstAddCylinder(ms.trim, tx, plinthH+tH-0.36, tz, tRad*0.94, tRad*1.16, 0.38, segs, false, true, true)

		// Steep blue conical spire.
		spireBaseY := plinthH + tH
		spireH := tRad * 2.85
		mcstAddCylinder(ms.roof, tx, spireBaseY, tz, tRad*1.20, 0, spireH, segs, false, true, false)
		mcstAddBanner(ms.trim, ms.banner, tx, spireBaseY+spireH-0.08, tz, 1.85, 1.35, 0.46, 0.4+0.3*rng.Float64())

		// Protruding dormer turret perched on the outward diagonal.
		ang := math.Atan2(tz, tx)
		dx := tx + tRad*0.92*math.Cos(ang)
		dz := tz + tRad*0.92*math.Sin(ang)
		dRad := tRad * 0.36
		dBaseY := plinthH + tH*0.72
		mcstAddCylinder(ms.stone, dx, dBaseY-0.55, dz, 0.08, dRad, 0.55, 10, false, false, false)
		mcstAddCylinder(ms.stone, dx, dBaseY, dz, dRad, dRad, tH*0.26, 10, false, false, true)
		mcstAddCylinder(ms.roof, dx, dBaseY+tH*0.26, dz, dRad*1.22, 0, dRad*2.4, 10, false, true, false)
	}

	// Grand multi-tiered chateau keep with tall central fairytale spire.
	keepW := math.Min(w*0.44, math.Max(4.0, w-wallT*2-tRad*2.4))
	keepD := math.Min(d*0.42, math.Max(4.0, d-wallT*2-tRad*2.4))
	kcz := -0.08 * d
	palaceH := keepH * 0.64

	mcstAddBox(ms.stone, 0, plinthH, kcz, keepW, palaceH, keepD, 0)
	mcstAddBox(ms.trim, 0, plinthH+palaceH*0.50, kcz, keepW+0.26, 0.22, keepD+0.26, 0)
	mcstAddBox(ms.trim, 0, plinthH+palaceH-0.22, kcz, keepW+0.30, 0.24, keepD+0.30, 0)
	mcstAddPitchedRoof(ms.roof, 0, plinthH+palaceH, kcz, keepW*1.08, keepD*1.08, keepH*0.26, 0.50)

	// Tall central royal spire tower rising above the palace roof.
	cRad := math.Min(keepW, keepD) * 0.24
	cShaftH := keepH * 0.42
	mcstAddCylinder(ms.stone, 0, plinthH+palaceH*0.82, kcz, cRad*1.05, cRad*0.95, cShaftH, segs, false, true, true)
	mcstAddCylinder(ms.trim, 0, plinthH+palaceH*0.82+cShaftH-0.32, kcz, cRad*0.98, cRad*1.18, 0.34, segs, false, true, true)
	cSpireBase := plinthH + palaceH*0.82 + cShaftH
	cSpireH := cRad * 3.1
	mcstAddCylinder(ms.roof, 0, cSpireBase, kcz, cRad*1.24, 0, cSpireH, segs, false, true, false)
	mcstAddBanner(ms.trim, ms.banner, 0, cSpireBase+cSpireH-0.08, kcz, 2.4, 1.85, 0.62, 0.25)

	// Flanking mini turrets on the palace corners.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			tx := sx * 0.52 * keepW
			tz := kcz + sz*0.52*keepD
			r := cRad * 0.52
			mcstAddCylinder(ms.stone, tx, plinthH+palaceH*0.55, tz, r, r, palaceH*0.58, 12, false, true, true)
			mcstAddCylinder(ms.roof, tx, plinthH+palaceH*1.13, tz, r*1.25, 0, r*2.7, 12, false, true, false)
		}
	}
}

// mcstBuildRuined builds a weathered hilltop ruined citadel with crumbled mossy walls,
// jagged broken battlements, a partially collapsed corner tower, and scattered fallen masonry blocks.
func mcstBuildRuined(cfg mcstNormalizedOpts, rng *mcstRNG, ms *mcstMeshes) {
	w, d := cfg.width, cfg.depth
	wallH := cfg.wallHeight
	keepH := cfg.keepHeight
	tRad := cfg.towerRadius
	segs := cfg.segments
	wallT := math.Max(1.0, math.Min(w, d)*0.078)
	plinthH := 0.32

	// Weathered uneven courtyard base.
	mcstAddBox(ms.courtyard, 0, 0, 0, w+tRad*1.3, plinthH, d+tRad*1.3, 0)

	hw, hd := 0.5*w, 0.5*d
	gateW := math.Min(w*0.28, math.Max(3.4, tRad*2.0))

	// Crumbled curtain walls built in stepped segments with a breach on the +X wall.
	buildRuinedWallRun := func(x0, z0, x1, z1, baseH float64, breachIdx int) {
		pieces := 5
		dx, dz := (x1-x0)/float64(pieces), (z1-z0)/float64(pieces)
		segLen := math.Hypot(dx, dz)
		angle := math.Atan2(-dz, dx)
		for i := 0; i < pieces; i++ {
			mx := x0 + (float64(i)+0.5)*dx
			mz := z0 + (float64(i)+0.5)*dz
			h := baseH * (0.76 + 0.26*rng.Float64())
			if i == breachIdx {
				h = baseH * (0.24 + 0.16*rng.Float64())
			}
			mcstAddBox(ms.stone, mx, plinthH, mz, segLen+0.06, h, wallT, angle)
			if cfg.battlements && i != breachIdx {
				mcstAddBattlements(ms.stone,
					x0+float64(i)*dx, z0+float64(i)*dz,
					x0+float64(i+1)*dx, z0+float64(i+1)*dz,
					plinthH+h, wallT*0.44, 0.55, 0.65, 0.45, false, true, rng)
			}
		}
	}

	buildRuinedWallRun(-hw, -hd, hw, -hd, wallH, -1)
	buildRuinedWallRun(-hw, -hd, -hw, hd, wallH, -1)
	buildRuinedWallRun(hw, -hd, hw, hd, wallH, 2) // breached right wall
	// Front walls flanking broken gatehouse.
	buildRuinedWallRun(-hw, hd, -0.5*gateW, hd, wallH*0.92, -1)
	buildRuinedWallRun(0.5*gateW, hd, hw, hd, wallH*0.86, -1)

	// Ruined gatehouse arch with broken lintel and weathered timber remnant.
	openW := gateW * 0.48
	openH := math.Min(wallH*0.70, openW*1.3)
	mcstAddArchOpening(ms.stone, 0, plinthH, hd+0.12, gateW, wallH*1.12, wallT*1.5, openW, openH, segs/2+4)
	mcstAddBox(ms.trim, 0, plinthH+wallH*0.92, hd+0.12, gateW+0.2, 0.22, wallT*1.65, 0)
	// Broken half-open timber gate door.
	mcstAddBox(ms.gate, -0.26*openW, plinthH, hd-0.10, openW*0.44, openH*0.72, 0.20, 0.32)
	// Tattered banner on surviving gatehouse corner.
	mcstAddBanner(ms.gate, ms.banner, -0.40*gateW, plinthH+wallH*1.12, hd+0.35, 1.9, 1.1, 0.48, 0.65)

	// Corner towers: one partially collapsed, others damaged.
	towerPts := mcstTowerPositions(w, d, cfg.towers)
	collapsedIdx := 1
	if len(towerPts) == 1 {
		collapsedIdx = 0
	}
	for i, pt := range towerPts {
		tx, tz := pt[0], pt[1]
		if i == 7 {
			tx = 0.28 * w
		}
		if i == collapsedIdx {
			// Partially collapsed corner tower with jagged rim blocks.
			collH := wallH * (0.58 + 0.14*rng.Float64())
			mcstAddCylinder(ms.stone, tx, 0, tz, tRad*1.16, tRad*0.98, plinthH+collH, segs, false, true, true)
			// Jagged surviving wall fragments on one half of the rim.
			for j := 0; j < 5; j++ {
				a := float64(j) * 0.48
				rx := tx + (tRad*0.80)*math.Cos(a)
				rz := tz + (tRad*0.80)*math.Sin(a)
				bh := 0.7 + 1.5*rng.Float64()
				mcstAddBox(ms.stone, rx, plinthH+collH, rz, 0.72, bh, 0.62, -a)
			}
			// Fallen rubble pile next to collapsed tower.
			for k := 0; k < 6; k++ {
				ang := rng.Float64() * 2.0 * math.Pi
				rad := tRad * (1.15 + 0.85*rng.Float64())
				bx := tx + rad*math.Cos(ang)
				bz := tz + rad*math.Sin(ang)
				bs := 0.55 + 0.65*rng.Float64()
				mcstAddBox(ms.stone, bx, 0, bz, bs*1.2, bs*0.7, bs, rng.Float64()*math.Pi)
			}
		} else {
			tH := wallH * (1.22 + (rng.Float64()-0.5)*0.16)
			mcstAddCylinder(ms.stone, tx, 0, tz, tRad*1.15, tRad*0.96, plinthH+tH, segs, false, true, true)
			mcstAddCylinder(ms.trim, tx, plinthH+tH-0.38, tz, tRad*0.98, tRad*1.08, 0.38, segs, false, true, true)
			if cfg.battlements {
				mcstAddCircularBattlements(ms.stone, tx, tz, plinthH+tH, tRad*1.06, 0.34, 0.62, 9, true, rng)
			}
			// Half the surviving towers retain a weathered roof cap.
			if i%2 == 0 {
				mcstAddCylinder(ms.roof, tx, plinthH+tH+0.1, tz, tRad*1.12, tRad*0.28, tRad*1.15, segs, false, true, true)
			}
		}
	}

	// Ruined central keep with jagged stepped upper walls.
	keepW := math.Min(w*0.42, math.Max(4.0, w-wallT*2-tRad*2.2))
	keepD := math.Min(d*0.42, math.Max(4.0, d-wallT*2-tRad*2.2))
	kcz := -0.06 * d
	mcstAddBox(ms.stone, 0, plinthH, kcz, keepW, keepH*0.66, keepD, 0)
	// Surviving partial upper keep corner rising to keepH.
	mcstAddBox(ms.stone, -0.22*keepW, plinthH+keepH*0.66, kcz-0.20*keepD, keepW*0.54, keepH*0.34, keepD*0.56, 0)
	mcstAddBox(ms.trim, -0.22*keepW, plinthH+keepH*0.64, kcz-0.20*keepD, keepW*0.58, 0.22, keepD*0.60, 0)
	if cfg.battlements {
		mcstAddBattlements(ms.stone, -0.49*keepW, kcz-0.48*keepD, 0.05*keepW, kcz-0.48*keepD, plinthH+keepH, 0.42, 0.55, 0.62, 0.45, false, true, rng)
	}

	// Scattered fallen masonry blocks across courtyard and breach.
	for i := 0; i < 14; i++ {
		bx := (rng.Float64() - 0.5) * (w * 0.85)
		bz := (rng.Float64() - 0.5) * (d * 0.85)
		// Keep clear of keep interior.
		if math.Abs(bx) < keepW*0.55 && math.Abs(bz-kcz) < keepD*0.55 {
			bx = hw + 0.8 + rng.Float64()*1.4
		}
		sx := 0.55 + 0.75*rng.Float64()
		sy := 0.35 + 0.50*rng.Float64()
		sz := 0.45 + 0.65*rng.Float64()
		mcstAddBox(ms.stone, bx, plinthH, bz, sx, sy, sz, rng.Float64()*math.Pi)
	}
}

// mcstBuildKasbah builds a desert sandstone/adobe kasbah fortress with battered tapering towers,
// geometric stepped parapet merlons, arched courtyard portal, and stepped central keep.
func mcstBuildKasbah(cfg mcstNormalizedOpts, rng *mcstRNG, ms *mcstMeshes) {
	w, d := cfg.width, cfg.depth
	wallH := cfg.wallHeight
	keepH := cfg.keepHeight
	tRad := cfg.towerRadius
	segs := cfg.segments
	wallT := math.Max(1.15, math.Min(w, d)*0.085)
	plinthH := 0.45

	// Desert stepped courtyard terrace + broad entry steps.
	mcstAddTaperedBox(ms.courtyard, 0, 0, 0, w+tRad*1.8, d+tRad*1.8, w+tRad*1.4, d+tRad*1.4, plinthH, 0)
	mcstAddBox(ms.courtyard, 0, 0, 0.5*d+tRad*1.2, math.Max(3.6, w*0.26), plinthH*0.55, tRad*1.4, 0)

	hw, hd := 0.5*w, 0.5*d
	gateW := math.Min(w*0.32, math.Max(3.8, tRad*2.2))

	// Battered tapering curtain walls.
	mcstAddTaperedBox(ms.stone, 0, plinthH, -hd, w+0.4, wallT*1.28, w, wallT*0.86, wallH, 0)
	mcstAddTaperedBox(ms.stone, -hw, plinthH, 0, wallT*1.28, d+0.4, wallT*0.86, d, wallH, 0)
	mcstAddTaperedBox(ms.stone, hw, plinthH, 0, wallT*1.28, d+0.4, wallT*0.86, d, wallH, 0)

	sideSpan := 0.5 * (w - gateW)
	if sideSpan > 0.2 {
		mcstAddTaperedBox(ms.stone, -0.5*gateW-0.5*sideSpan, plinthH, hd, sideSpan+0.2, wallT*1.28, sideSpan, wallT*0.86, wallH, 0)
		mcstAddTaperedBox(ms.stone, 0.5*gateW+0.5*sideSpan, plinthH, hd, sideSpan+0.2, wallT*1.28, sideSpan, wallT*0.86, wallH, 0)
	}

	// Decorative geometric sun-bleached frieze band near wall top.
	friezeY := plinthH + wallH*0.84
	mcstAddBox(ms.trim, 0, friezeY, -hd, w+0.16, 0.26, wallT*0.98, 0)
	mcstAddBox(ms.trim, -hw, friezeY, 0, wallT*0.98, 0.26, d+0.16, 0)
	mcstAddBox(ms.trim, hw, friezeY, 0, wallT*0.98, 0.26, d+0.16, 0)

	if cfg.battlements {
		mW := math.Max(0.60, wallT*0.55)
		mH := math.Max(0.50, wallH*0.12)
		parapetT := wallT * 0.36
		yTop := plinthH + wallH
		mcstAddBattlements(ms.stone, -hw, -hd-0.30*wallT, hw, -hd-0.30*wallT, yTop, parapetT, mW, mH, mW*0.55, true, false, rng)
		mcstAddBattlements(ms.stone, -hw-0.30*wallT, -hd, -hw-0.30*wallT, hd, yTop, parapetT, mW, mH, mW*0.55, true, false, rng)
		mcstAddBattlements(ms.stone, hw+0.30*wallT, -hd, hw+0.30*wallT, hd, yTop, parapetT, mW, mH, mW*0.55, true, false, rng)
		if sideSpan > 0.4 {
			mcstAddBattlements(ms.stone, -hw, hd+0.30*wallT, -0.5*gateW, hd+0.30*wallT, yTop, parapetT, mW, mH, mW*0.55, true, false, rng)
			mcstAddBattlements(ms.stone, 0.5*gateW, hd+0.30*wallT, hw, hd+0.30*wallT, yTop, parapetT, mW, mH, mW*0.55, true, false, rng)
		}
	}

	// Monumental arched courtyard portal (pishtaq) on +Z wall.
	portalH := wallH * 1.38
	openW := gateW * 0.48
	openH := math.Min(wallH*0.76, openW*1.35)
	mcstAddArchOpening(ms.stone, 0, plinthH, hd+0.25, gateW, portalH, wallT*1.45, openW, openH, segs/2+4)
	mcstAddBox(ms.trim, 0, plinthH+portalH-0.32, hd+0.25, gateW+0.30, 0.34, wallT*1.60, 0)
	mcstAddBox(ms.gate, 0, plinthH, hd-0.08, openW*0.95, openH*0.90, 0.24, 0)
	if cfg.battlements {
		mcstAddBattlements(ms.stone, -0.5*gateW, hd+0.25+0.45*wallT, 0.5*gateW, hd+0.25+0.45*wallT, plinthH+portalH, 0.36, 0.56, 0.48, 0.34, true, false, rng)
	}
	for _, sign := range []float64{-1, 1} {
		mcstAddBanner(ms.gate, ms.banner, sign*gateW*0.40, plinthH+portalH, hd+0.45, 2.0, 1.25, 0.60, 0.35)
	}

	// Battered tapering square corner towers with terracotta trim, stepped corner merlons, and cupolas.
	towerPts := mcstTowerPositions(w, d, cfg.towers)
	for i, pt := range towerPts {
		tx, tz := pt[0], pt[1]
		if i == 7 {
			tx = 0.28 * w
		}
		tH := wallH * (1.46 + (rng.Float64()-0.5)*0.08)
		baseS := tRad * 2.05
		topS := tRad * 1.52
		mcstAddTaperedBox(ms.stone, tx, 0, tz, baseS, baseS, topS, topS, plinthH+tH, 0)
		// Decorative frieze & terracotta cap band.
		mcstAddBox(ms.trim, tx, plinthH+tH*0.78, tz, topS*1.12, 0.26, topS*1.12, 0)
		mcstAddBox(ms.roof, tx, plinthH+tH-0.28, tz, topS*1.08, 0.30, topS*1.08, 0)
		// Stepped corner horn merlons at the 4 corners of each battered tower.
		if cfg.battlements {
			for _, sx := range []float64{-1, 1} {
				for _, sz := range []float64{-1, 1} {
					mx := tx + sx*0.42*topS
					mz := tz + sz*0.42*topS
					mcstAddBox(ms.stone, mx, plinthH+tH, mz, 0.44, 0.52, 0.44, 0)
					mcstAddBox(ms.trim, mx, plinthH+tH+0.52, mz, 0.26, 0.36, 0.26, 0)
				}
			}
		}
		// Small baked-terracotta dome cupola on tower roof.
		mcstAddDome(ms.roof, tx, plinthH+tH+0.02, tz, topS*0.32, topS*0.30, segs)
	}

	// Stepped adobe central keep (3 tapering tiers + central cupola).
	keepW := math.Min(w*0.46, math.Max(4.4, w-wallT*2-tRad*2.2))
	keepD := math.Min(d*0.46, math.Max(4.4, d-wallT*2-tRad*2.2))
	kcz := -0.06 * d

	t1H := keepH * 0.46
	t2H := keepH * 0.32
	t3H := keepH * 0.22
	mcstAddTaperedBox(ms.stone, 0, plinthH, kcz, keepW*1.08, keepD*1.08, keepW*0.92, keepD*0.92, t1H, 0)
	mcstAddBox(ms.trim, 0, plinthH+t1H-0.24, kcz, keepW*0.98, 0.26, keepD*0.98, 0)

	mcstAddTaperedBox(ms.stone, 0, plinthH+t1H, kcz, keepW*0.78, keepD*0.78, keepW*0.66, keepD*0.66, t2H, 0)
	mcstAddBox(ms.trim, 0, plinthH+t1H+t2H-0.22, kcz, keepW*0.72, 0.24, keepD*0.72, 0)

	mcstAddTaperedBox(ms.stone, 0, plinthH+t1H+t2H, kcz, keepW*0.52, keepD*0.52, keepW*0.44, keepD*0.44, t3H, 0)
	mcstAddDome(ms.roof, 0, plinthH+keepH, kcz, math.Min(keepW, keepD)*0.19, keepH*0.14, segs)
	mcstAddBanner(ms.gate, ms.banner, 0, plinthH+keepH+keepH*0.14, kcz, 2.1, 1.4, 0.60, 0.20)
}

// mcstBuildDread builds a dark volcanic obsidian fortress with spiked iron crown towers,
// narrow glowing red/violet slit windows, and jagged exterior buttresses.
func mcstBuildDread(cfg mcstNormalizedOpts, rng *mcstRNG, ms *mcstMeshes) {
	w, d := cfg.width, cfg.depth
	wallH := cfg.wallHeight
	keepH := cfg.keepHeight
	tRad := cfg.towerRadius
	segs := cfg.segments
	wallT := math.Max(1.1, math.Min(w, d)*0.08)
	plinthH := 0.50

	// Jagged volcanic basalt foundation + iron causeway.
	mcstAddTaperedBox(ms.courtyard, 0, 0, 0, w+tRad*2.0, d+tRad*2.0, w+tRad*1.3, d+tRad*1.3, plinthH, 0)
	mcstAddBox(ms.gate, 0, 0, 0.5*d+tRad*1.25, math.Max(3.2, w*0.22), plinthH*0.80, tRad*1.7, 0)

	hw, hd := 0.5*w, 0.5*d
	gateW := math.Min(w*0.30, math.Max(3.6, tRad*2.1))

	// Heavy obsidian curtain walls.
	mcstAddWallPerimeter(ms.stone, ms.trim, w, d, plinthH, wallH, wallT, gateW, false, false, false, rng)

	// Jagged exterior buttresses along all 4 walls.
	addButtressRow := func(x0, z0, x1, z1, outX, outZ float64, count int) {
		for i := 1; i <= count; i++ {
			t := float64(i) / float64(count+1)
			bx := x0 + (x1-x0)*t + outX*(0.5*wallT+0.42)
			bz := z0 + (z1-z0)*t + outZ*(0.5*wallT+0.42)
			ang := math.Atan2(outX, outZ)
			mcstAddTaperedBox(ms.trim, bx, plinthH, bz, 0.62, 1.10, 0.36, 0.42, wallH*0.92, ang)
			// Jagged spike on buttress top.
			mcstAddCylinderOriented(ms.roof,
				mcstVec3{bx, plinthH + wallH*0.90, bz},
				mcstVec3{bx + outX*0.28, plinthH + wallH*1.16, bz + outZ*0.28},
				0.20, 0.01, 6, false, false)
		}
	}
	addButtressRow(-hw, -hd, hw, -hd, 0, -1, 3)
	addButtressRow(-hw, -hd, -hw, hd, -1, 0, 3)
	addButtressRow(hw, -hd, hw, hd, 1, 0, 3)

	// Spiked iron parapet battlements along walls.
	if cfg.battlements {
		addSpikeLine := func(x0, z0, x1, z1 float64) {
			dist := math.Hypot(x1-x0, z1-z0)
			n := int(math.Max(2, math.Floor(dist/1.35)))
			for i := 0; i <= n; i++ {
				t := float64(i) / float64(n)
				sx := x0 + (x1-x0)*t
				sz := z0 + (z1-z0)*t
				mcstAddCylinder(ms.roof, sx, plinthH+wallH, sz, 0.16, 0.01, 0.95+0.25*rng.Float64(), 6, true, true, false)
			}
		}
		addSpikeLine(-hw, -hd, hw, -hd)
		addSpikeLine(-hw, -hd, -hw, hd)
		addSpikeLine(hw, -hd, hw, hd)
		addSpikeLine(-hw, hd, -0.5*gateW, hd)
		addSpikeLine(0.5*gateW, hd, hw, hd)
	}

	// Dread spiked gatehouse with iron portcullis and glowing slit windows.
	gateH := wallH * 1.38
	openW := gateW * 0.46
	openH := math.Min(wallH*0.74, openW*1.36)
	mcstAddArchOpening(ms.stone, 0, plinthH, hd+0.18, gateW, gateH, wallT*1.65, openW, openH, 8)
	mcstAddBox(ms.gate, 0, plinthH, hd-0.14, openW*0.95, openH*0.90, 0.24, 0)
	mcstAddPortcullis(ms.gate, 0, plinthH, hd+0.42*wallT, openW, openH)
	for _, sign := range []float64{-1, 1} {
		// Glowing slit windows flanking gate.
		mcstAddBox(ms.banner, sign*gateW*0.36, plinthH+gateH*0.48, hd+0.18+0.84*wallT, 0.20, gateH*0.32, 0.12, 0)
		// Twin tall iron horns atop gatehouse.
		mcstAddCylinderOriented(ms.roof,
			mcstVec3{sign * gateW * 0.42, plinthH + gateH, hd + 0.18},
			mcstVec3{sign * gateW * 0.52, plinthH + gateH + 2.4, hd + 0.45},
			0.34, 0.02, 6, true, false)
	}

	// Spiked iron crown towers with faceted obsidian shafts and glowing vertical slits.
	towerPts := mcstTowerPositions(w, d, cfg.towers)
	for i, pt := range towerPts {
		tx, tz := pt[0], pt[1]
		if i == 7 {
			tx = 0.28 * w
		}
		tH := wallH * (1.50 + (rng.Float64()-0.5)*0.10)
		// Faceted dark obsidian shaft (battered base + vertical body).
		mcstAddCylinder(ms.stone, tx, 0, tz, tRad*1.24, tRad*0.98, plinthH+tH*0.28, segs, true, true, false)
		mcstAddCylinder(ms.stone, tx, plinthH+tH*0.28, tz, tRad*0.98, tRad*0.92, tH*0.72, segs, true, false, true)
		mcstAddCylinder(ms.trim, tx, plinthH+tH-0.42, tz, tRad*0.96, tRad*1.16, 0.44, segs, true, true, true)

		// Glowing narrow vertical slit windows around the tower.
		for s := 0; s < 4; s++ {
			a := float64(s) * 0.5 * math.Pi
			wx := tx + (tRad*0.96)*math.Cos(a)
			wz := tz + (tRad*0.96)*math.Sin(a)
			mcstAddBox(ms.banner, wx, plinthH+tH*0.46, wz, 0.18, tH*0.28, 0.18, -a)
		}

		// Spiked iron crown ring flaring outward from tower top.
		crownSpikes := 8
		for s := 0; s < crownSpikes; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(crownSpikes)
			base := mcstVec3{tx + tRad*0.98*math.Cos(a), plinthH + tH, tz + tRad*0.98*math.Sin(a)}
			tip := mcstVec3{tx + tRad*1.38*math.Cos(a), plinthH + tH + tRad*1.25, tz + tRad*1.38*math.Sin(a)}
			mcstAddCylinderOriented(ms.roof, base, tip, tRad*0.17, 0.02, 6, true, false)
		}
		// Central jagged iron spire inside crown.
		mcstAddCylinder(ms.roof, tx, plinthH+tH, tz, tRad*0.52, 0.02, tRad*1.95, 8, true, true, false)
	}

	// Towering dark obsidian central citadel with jagged buttresses, glowing slits, and iron crown.
	keepW := math.Min(w*0.42, math.Max(4.0, w-wallT*2-tRad*2.2))
	keepD := math.Min(d*0.42, math.Max(4.0, d-wallT*2-tRad*2.2))
	kcz := -0.06 * d

	// Lower battered fortress block + tall upper obsidian spire.
	mcstAddTaperedBox(ms.stone, 0, plinthH, kcz, keepW*1.16, keepD*1.16, keepW*0.88, keepD*0.88, keepH*0.56, 0)
	mcstAddTaperedBox(ms.stone, 0, plinthH+keepH*0.56, kcz, keepW*0.76, keepD*0.76, keepW*0.52, keepD*0.52, keepH*0.44, 0)

	// 4 massive corner jagged buttresses hugging the citadel.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * 0.56 * keepW
			bz := kcz + sz*0.56*keepD
			mcstAddTaperedBox(ms.trim, bx, plinthH, bz, 0.85, 0.85, 0.38, 0.38, keepH*0.72, 0.25*math.Pi)
			mcstAddCylinderOriented(ms.roof,
				mcstVec3{bx, plinthH + keepH*0.70, bz},
				mcstVec3{bx + sx*0.55, plinthH + keepH*0.92, bz + sz*0.55},
				0.26, 0.02, 6, true, false)
		}
	}

	// Tall glowing red/violet slit windows on all 4 faces of the central citadel.
	slitH := keepH * 0.26
	slitY := plinthH + keepH*0.60
	mcstAddBox(ms.banner, 0, slitY, kcz+0.36*keepD, 0.24, slitH, 0.18, 0)
	mcstAddBox(ms.banner, 0, slitY, kcz-0.36*keepD, 0.24, slitH, 0.18, 0)
	mcstAddBox(ms.banner, 0.36*keepW, slitY, kcz, 0.18, slitH, 0.24, 0)
	mcstAddBox(ms.banner, -0.36*keepW, slitY, kcz, 0.18, slitH, 0.24, 0)

	// Spiked iron crown atop the obsidian citadel.
	citadelR := math.Min(keepW, keepD) * 0.30
	for s := 0; s < 8; s++ {
		a := 2.0 * math.Pi * float64(s) / 8.0
		base := mcstVec3{citadelR * math.Cos(a), plinthH + keepH, kcz + citadelR*math.Sin(a)}
		tip := mcstVec3{citadelR * 1.48 * math.Cos(a), plinthH + keepH + keepH*0.24, kcz + citadelR*1.48*math.Sin(a)}
		mcstAddCylinderOriented(ms.roof, base, tip, 0.24, 0.02, 6, true, false)
	}
	mcstAddCylinder(ms.roof, 0, plinthH+keepH, kcz, citadelR*0.60, 0.02, keepH*0.32, 8, true, true, false)
}

func mcstTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mcstNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mcstNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mcstRNG struct {
	state uint64
}

func mcstNewRNG(seed int64) *mcstRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcstRNG{state: s}
}

func (r *mcstRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcstRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mcstCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcstCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcstCleanZero(v[0]), mcstCleanZero(v[1]), mcstCleanZero(v[2])}
}

func mcstIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcstParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mcstSRGBToLinear(float64(r) / 255.0),
		mcstSRGBToLinear(float64(g) / 255.0),
		mcstSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mcstSRGBToLinear(c float64) float64 {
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

func mcstWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcastle-*.tmp")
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
