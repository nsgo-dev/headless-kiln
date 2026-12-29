package authormeshbathtub

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	maqdDefaultPreset     = "roman"
	maqdDefaultBays       = 4
	maqdDefaultTiers      = 2
	maqdDefaultBaySpan    = 4.5
	maqdDefaultHeight     = 9.0
	maqdDefaultWidth      = 2.2
	maqdDefaultWaterLevel = 0.72
	maqdDefaultDamage     = 0.0
	maqdDefaultSegments   = 16
	maqdDefaultSeed       = int64(1)

	maqdMinBays     = 1
	maqdMaxBays     = 16
	maqdMinTiers    = 1
	maqdMaxTiers    = 3
	maqdMinSegments = 6
	maqdMaxSegments = 48
)

// MeshAqueductOptions configures BuildMeshAqueduct and WriteMeshAqueductGLB.
type MeshAqueductOptions struct {
	Preset     string
	Bays       int
	Tiers      int
	BaySpan    float64
	Height     float64
	Width      float64
	WaterLevel float64
	Damage     float64
	Segments   int
	Seed       int64
	StoneColor string
	TrimColor  string
	WaterColor string
	MossColor  string
}

// DefaultMeshAqueductOptions returns the default procedural aqueduct generator options.
func DefaultMeshAqueductOptions() MeshAqueductOptions {
	return MeshAqueductOptions{
		Preset:     maqdDefaultPreset,
		Bays:       maqdDefaultBays,
		Tiers:      maqdDefaultTiers,
		BaySpan:    maqdDefaultBaySpan,
		Height:     maqdDefaultHeight,
		Width:      maqdDefaultWidth,
		WaterLevel: maqdDefaultWaterLevel,
		Damage:     maqdDefaultDamage,
		Segments:   maqdDefaultSegments,
		Seed:       maqdDefaultSeed,
	}
}

// MeshAqueductReport summarizes a BuildMeshAqueduct or WriteMeshAqueductGLB run.
type MeshAqueductReport struct {
	Output     string     `json:"output,omitempty"`
	Preset     string     `json:"preset"`
	Bays       int        `json:"bays"`
	Tiers      int        `json:"tiers"`
	BaySpan    float64    `json:"baySpan"`
	Height     float64    `json:"height"`
	Width      float64    `json:"width"`
	WaterLevel float64    `json:"waterLevel"`
	Damage     float64    `json:"damage"`
	Segments   int        `json:"segments"`
	Vertices   int        `json:"vertices"`
	Triangles  int        `json:"triangles"`
	Submeshes  int        `json:"submeshes"`
	BoundsMin  [3]float64 `json:"boundsMin"`
	BoundsMax  [3]float64 `json:"boundsMax"`
}

type maqdPalette struct {
	stoneHex   string
	trimHex    string
	waterHex   string
	mossHex    string
	stoneRough float32
	stoneMetal float32
	trimRough  float32
	trimMetal  float32
	waterRough float32
	waterMetal float32
	waterEmiss float32
	mossRough  float32
	mossMetal  float32
	mossEmiss  float32
}

func maqdPresetPalette(preset string) maqdPalette {
	switch preset {
	case "ruined":
		return maqdPalette{
			stoneHex:   "#a99f8d",
			trimHex:    "#bcb3a1",
			waterHex:   "#356975",
			mossHex:    "#566b3c",
			stoneRough: 0.90, stoneMetal: 0.00,
			trimRough: 0.82, trimMetal: 0.00,
			waterRough: 0.14, waterMetal: 0.04,
			mossRough: 0.92, mossMetal: 0.00,
		}
	case "flume":
		return maqdPalette{
			stoneHex:   "#7b5838",
			trimHex:    "#3c4045",
			waterHex:   "#3384a0",
			mossHex:    "#5d6c45",
			stoneRough: 0.82, stoneMetal: 0.00,
			trimRough: 0.50, trimMetal: 0.72,
			waterRough: 0.09, waterMetal: 0.05,
			mossRough: 0.90, mossMetal: 0.00,
		}
	case "industrial":
		return maqdPalette{
			stoneHex:   "#4e5760",
			trimHex:    "#858e96",
			waterHex:   "#2b7c9c",
			mossHex:    "#7d7971",
			stoneRough: 0.46, stoneMetal: 0.78,
			trimRough: 0.38, trimMetal: 0.84,
			waterRough: 0.10, waterMetal: 0.08,
			mossRough: 0.88, mossMetal: 0.05,
		}
	case "arcane":
		return maqdPalette{
			stoneHex:   "#ddd9d0",
			trimHex:    "#b8924a",
			waterHex:   "#3ee8ff",
			mossHex:    "#8b5cf6",
			stoneRough: 0.36, stoneMetal: 0.04,
			trimRough: 0.28, trimMetal: 0.88,
			waterRough: 0.12, waterMetal: 0.10, waterEmiss: 1.4,
			mossRough: 0.22, mossMetal: 0.15, mossEmiss: 0.75,
		}
	default: // roman
		return maqdPalette{
			stoneHex:   "#c9bca4",
			trimHex:    "#dcd2be",
			waterHex:   "#2a7a96",
			mossHex:    "#6f7a52",
			stoneRough: 0.84, stoneMetal: 0.00,
			trimRough: 0.72, trimMetal: 0.00,
			waterRough: 0.08, waterMetal: 0.05,
			mossRough: 0.90, mossMetal: 0.00,
		}
	}
}

type maqdNormalizedOpts struct {
	preset     string
	bays       int
	tiers      int
	baySpan    float64
	height     float64
	width      float64
	waterLevel float64
	damage     float64
	segments   int
	seed       int64
	stoneColor [3]float64
	trimColor  [3]float64
	waterColor [3]float64
	mossColor  [3]float64
	palette    maqdPalette
}

func maqdNormalizeOptions(opts MeshAqueductOptions) (maqdNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = maqdDefaultPreset
	}
	switch preset {
	case "roman", "ruined", "flume", "industrial", "arcane":
	default:
		return maqdNormalizedOpts{}, fmt.Errorf("gen mesh aqueduct: unsupported preset %q (want roman, ruined, flume, industrial, or arcane)", opts.Preset)
	}

	if opts.Bays < maqdMinBays || opts.Bays > maqdMaxBays {
		return maqdNormalizedOpts{}, fmt.Errorf("gen mesh aqueduct: bays must be in [%d, %d], got %d", maqdMinBays, maqdMaxBays, opts.Bays)
	}
	if opts.Tiers < maqdMinTiers || opts.Tiers > maqdMaxTiers {
		return maqdNormalizedOpts{}, fmt.Errorf("gen mesh aqueduct: tiers must be in [%d, %d], got %d", maqdMinTiers, maqdMaxTiers, opts.Tiers)
	}
	if !maqdIsFinite(opts.BaySpan) || opts.BaySpan <= 0 {
		return maqdNormalizedOpts{}, fmt.Errorf("gen mesh aqueduct: bay-span must be finite and > 0, got %v", opts.BaySpan)
	}
	if !maqdIsFinite(opts.Height) || opts.Height <= 0 {
		return maqdNormalizedOpts{}, fmt.Errorf("gen mesh aqueduct: height must be finite and > 0, got %v", opts.Height)
	}
	if !maqdIsFinite(opts.Width) || opts.Width <= 0 {
		return maqdNormalizedOpts{}, fmt.Errorf("gen mesh aqueduct: width must be finite and > 0, got %v", opts.Width)
	}
	if !maqdIsFinite(opts.WaterLevel) || opts.WaterLevel < 0 || opts.WaterLevel > 1 {
		return maqdNormalizedOpts{}, fmt.Errorf("gen mesh aqueduct: water-level must be in [0, 1], got %v", opts.WaterLevel)
	}
	if !maqdIsFinite(opts.Damage) || opts.Damage < 0 || opts.Damage > 1 {
		return maqdNormalizedOpts{}, fmt.Errorf("gen mesh aqueduct: damage must be in [0, 1], got %v", opts.Damage)
	}
	if opts.Segments < maqdMinSegments || opts.Segments > maqdMaxSegments {
		return maqdNormalizedOpts{}, fmt.Errorf("gen mesh aqueduct: segments must be in [%d, %d], got %d", maqdMinSegments, maqdMaxSegments, opts.Segments)
	}

	pal := maqdPresetPalette(preset)

	parseOrDefault := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := maqdParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	stoneColor, err := parseOrDefault(opts.StoneColor, pal.stoneHex, "stone-color")
	if err != nil {
		return maqdNormalizedOpts{}, err
	}
	trimColor, err := parseOrDefault(opts.TrimColor, pal.trimHex, "trim-color")
	if err != nil {
		return maqdNormalizedOpts{}, err
	}
	waterColor, err := parseOrDefault(opts.WaterColor, pal.waterHex, "water-color")
	if err != nil {
		return maqdNormalizedOpts{}, err
	}
	mossColor, err := parseOrDefault(opts.MossColor, pal.mossHex, "moss-color")
	if err != nil {
		return maqdNormalizedOpts{}, err
	}

	return maqdNormalizedOpts{
		preset:     preset,
		bays:       opts.Bays,
		tiers:      opts.Tiers,
		baySpan:    opts.BaySpan,
		height:     opts.Height,
		width:      opts.Width,
		waterLevel: opts.WaterLevel,
		damage:     opts.Damage,
		segments:   opts.Segments,
		seed:       opts.Seed,
		stoneColor: stoneColor,
		trimColor:  trimColor,
		waterColor: waterColor,
		mossColor:  mossColor,
		palette:    pal,
	}, nil
}

// BuildMeshAqueduct constructs a deterministic procedural aqueduct architectural GLB model.
func BuildMeshAqueduct(opts MeshAqueductOptions) (*scenemodel.Built, MeshAqueductReport, error) {
	cfg, err := maqdNormalizeOptions(opts)
	if err != nil {
		return nil, MeshAqueductReport{}, err
	}

	stone := &maqdSubmesh{}
	trim := &maqdSubmesh{}
	water := &maqdSubmesh{}
	moss := &maqdSubmesh{}
	rng := maqdNewRNG(cfg.seed)

	switch cfg.preset {
	case "roman":
		maqdBuildRoman(cfg, rng, stone, trim, water, moss, false)
	case "ruined":
		maqdBuildRoman(cfg, rng, stone, trim, water, moss, true)
	case "flume":
		maqdBuildFlume(cfg, rng, stone, trim, water, moss)
	case "industrial":
		maqdBuildIndustrial(cfg, rng, stone, trim, water, moss)
	case "arcane":
		maqdBuildArcane(cfg, rng, stone, trim, water, moss)
	}

	pal := cfg.palette
	stoneMat := scenemodel.Material{
		Name: "aqueduct_structure",
		BaseColor: math3d.Vec4{
			X: float32(cfg.stoneColor[0]),
			Y: float32(cfg.stoneColor[1]),
			Z: float32(cfg.stoneColor[2]),
			W: 1.0,
		},
		Roughness: pal.stoneRough,
		Metallic:  pal.stoneMetal,
	}
	trimMat := scenemodel.Material{
		Name: "aqueduct_trim",
		BaseColor: math3d.Vec4{
			X: float32(cfg.trimColor[0]),
			Y: float32(cfg.trimColor[1]),
			Z: float32(cfg.trimColor[2]),
			W: 1.0,
		},
		Roughness: pal.trimRough,
		Metallic:  pal.trimMetal,
	}
	waterMat := scenemodel.Material{
		Name: "aqueduct_water",
		BaseColor: math3d.Vec4{
			X: float32(cfg.waterColor[0]),
			Y: float32(cfg.waterColor[1]),
			Z: float32(cfg.waterColor[2]),
			W: 1.0,
		},
		Roughness: pal.waterRough,
		Metallic:  pal.waterMetal,
	}
	if pal.waterEmiss > 0 {
		waterMat.Emissive = math3d.Vec3{
			X: float32(cfg.waterColor[0]) * pal.waterEmiss,
			Y: float32(cfg.waterColor[1]) * pal.waterEmiss,
			Z: float32(cfg.waterColor[2]) * pal.waterEmiss,
		}
	}
	mossMat := scenemodel.Material{
		Name: "aqueduct_accent",
		BaseColor: math3d.Vec4{
			X: float32(cfg.mossColor[0]),
			Y: float32(cfg.mossColor[1]),
			Z: float32(cfg.mossColor[2]),
			W: 1.0,
		},
		Roughness: pal.mossRough,
		Metallic:  pal.mossMetal,
	}
	if pal.mossEmiss > 0 {
		mossMat.Emissive = math3d.Vec3{
			X: float32(cfg.mossColor[0]) * pal.mossEmiss,
			Y: float32(cfg.mossColor[1]) * pal.mossEmiss,
			Z: float32(cfg.mossColor[2]) * pal.mossEmiss,
		}
	}

	type maqdPartSpec struct {
		mesh *maqdSubmesh
		mat  scenemodel.Material
	}
	specs := []maqdPartSpec{
		{stone, stoneMat},
		{trim, trimMat},
		{water, waterMat},
		{moss, mossMat},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.mesh.positions,
				Normals:   sp.mesh.normals,
				UVs:       sp.mesh.uvs,
				Indices:   sp.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("aqueduct")
	if err := root.AddChild(node); err != nil {
		return nil, MeshAqueductReport{}, fmt.Errorf("gen mesh aqueduct: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"aqueduct": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "aqueduct",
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

	rep := MeshAqueductReport{
		Preset:     cfg.preset,
		Bays:       cfg.bays,
		Tiers:      cfg.tiers,
		BaySpan:    cfg.baySpan,
		Height:     cfg.height,
		Width:      cfg.width,
		WaterLevel: cfg.waterLevel,
		Damage:     cfg.damage,
		Segments:   cfg.segments,
		Vertices:   totalVerts,
		Triangles:  totalTris,
		Submeshes:  len(parts),
		BoundsMin:  maqdCleanVec3(bMin),
		BoundsMax:  maqdCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshAqueductGLB generates a procedural aqueduct GLB and writes it atomically to outPath.
func WriteMeshAqueductGLB(outPath string, opts MeshAqueductOptions) (MeshAqueductReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshAqueductReport{}, errors.New("gen mesh aqueduct: output path is required")
	}

	built, rep, err := BuildMeshAqueduct(opts)
	if err != nil {
		return MeshAqueductReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshAqueductReport{}, fmt.Errorf("gen mesh aqueduct: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshAqueductReport{}, fmt.Errorf("gen mesh aqueduct: mkdir: %w", err)
	}
	if err := maqdWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshAqueductReport{}, fmt.Errorf("gen mesh aqueduct: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// maqdSubmesh accumulates indexed triangles with outward unit normals and UVs.
type maqdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *maqdSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = maqdNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *maqdSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *maqdSubmesh) AddQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

type maqdVec3 struct {
	x, y, z float64
}

func maqdAdd(a, b maqdVec3) maqdVec3 { return maqdVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func maqdSub(a, b maqdVec3) maqdVec3 { return maqdVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func maqdScale(a maqdVec3, s float64) maqdVec3 { return maqdVec3{a.x * s, a.y * s, a.z * s} }

func maqdCross(a, b maqdVec3) maqdVec3 {
	return maqdVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func maqdUnit(a maqdVec3) maqdVec3 {
	nx, ny, nz := maqdNormalize3(a.x, a.y, a.z)
	return maqdVec3{nx, ny, nz}
}

func maqdOrthoBasis(axis maqdVec3) (maqdVec3, maqdVec3, maqdVec3) {
	w := maqdUnit(axis)
	ref := maqdVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = maqdVec3{1, 0, 0}
	}
	u := maqdUnit(maqdCross(ref, w))
	v := maqdUnit(maqdCross(w, u))
	return u, v, w
}

// maqdAddBox emits an axis-aligned box with outward unit normals and world-scaled UVs.
func maqdAddBox(m *maqdSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if dx < 1e-7 || dy < 1e-7 || dz < 1e-7 {
		return
	}
	// +Z face
	v0 := m.AddVertex(x0, y0, z1, 0, 0, 1, x0, y0)
	v1 := m.AddVertex(x1, y0, z1, 0, 0, 1, x1, y0)
	v2 := m.AddVertex(x1, y1, z1, 0, 0, 1, x1, y1)
	v3 := m.AddVertex(x0, y1, z1, 0, 0, 1, x0, y1)
	m.AddQuad(v0, v1, v2, v3)
	// -Z face
	v0 = m.AddVertex(x1, y0, z0, 0, 0, -1, x1, y0)
	v1 = m.AddVertex(x0, y0, z0, 0, 0, -1, x0, y0)
	v2 = m.AddVertex(x0, y1, z0, 0, 0, -1, x0, y1)
	v3 = m.AddVertex(x1, y1, z0, 0, 0, -1, x1, y1)
	m.AddQuad(v0, v1, v2, v3)
	// +X face
	v0 = m.AddVertex(x1, y0, z1, 1, 0, 0, z1, y0)
	v1 = m.AddVertex(x1, y0, z0, 1, 0, 0, z0, y0)
	v2 = m.AddVertex(x1, y1, z0, 1, 0, 0, z0, y1)
	v3 = m.AddVertex(x1, y1, z1, 1, 0, 0, z1, y1)
	m.AddQuad(v0, v1, v2, v3)
	// -X face
	v0 = m.AddVertex(x0, y0, z0, -1, 0, 0, z0, y0)
	v1 = m.AddVertex(x0, y0, z1, -1, 0, 0, z1, y0)
	v2 = m.AddVertex(x0, y1, z1, -1, 0, 0, z1, y1)
	v3 = m.AddVertex(x0, y1, z0, -1, 0, 0, z0, y1)
	m.AddQuad(v0, v1, v2, v3)
	// +Y face
	v0 = m.AddVertex(x0, y1, z1, 0, 1, 0, x0, z1)
	v1 = m.AddVertex(x1, y1, z1, 0, 1, 0, x1, z1)
	v2 = m.AddVertex(x1, y1, z0, 0, 1, 0, x1, z0)
	v3 = m.AddVertex(x0, y1, z0, 0, 1, 0, x0, z0)
	m.AddQuad(v0, v1, v2, v3)
	// -Y face
	v0 = m.AddVertex(x0, y0, z0, 0, -1, 0, x0, z0)
	v1 = m.AddVertex(x1, y0, z0, 0, -1, 0, x1, z0)
	v2 = m.AddVertex(x1, y0, z1, 0, -1, 0, x1, z1)
	v3 = m.AddVertex(x0, y0, z1, 0, -1, 0, x0, z1)
	m.AddQuad(v0, v1, v2, v3)
}

// maqdAddFlatQuad emits a flat-shaded quad with normal computed from (p0,p1,p2) CCW winding.
func maqdAddFlatQuad(m *maqdSubmesh, p0, p1, p2, p3 maqdVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := maqdTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
	a := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, u0, v0)
	b := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, u1, v0)
	c := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, u1, v1)
	d := m.AddVertex(p3.x, p3.y, p3.z, nx, ny, nz, u0, v1)
	m.AddQuad(a, b, c, d)
}

// maqdAddTaperedBox builds a vertical tapered rectangular frustum centered at (cx, cz) from y0 to y1.
func maqdAddTaperedBox(m *maqdSubmesh, cx, cz, y0, y1, hx0, hz0, hx1, hz1 float64) {
	if y1-y0 < 1e-7 {
		return
	}
	b0 := maqdVec3{cx - hx0, y0, cz + hz0}
	b1 := maqdVec3{cx + hx0, y0, cz + hz0}
	b2 := maqdVec3{cx + hx0, y0, cz - hz0}
	b3 := maqdVec3{cx - hx0, y0, cz - hz0}

	t0 := maqdVec3{cx - hx1, y1, cz + hz1}
	t1 := maqdVec3{cx + hx1, y1, cz + hz1}
	t2 := maqdVec3{cx + hx1, y1, cz - hz1}
	t3 := maqdVec3{cx - hx1, y1, cz - hz1}

	h := y1 - y0
	maqdAddFlatQuad(m, b0, b1, t1, t0, 0, 0, hx0*2, h) // +Z
	maqdAddFlatQuad(m, b1, b2, t2, t1, 0, 0, hz0*2, h) // +X
	maqdAddFlatQuad(m, b2, b3, t3, t2, 0, 0, hx0*2, h) // -Z
	maqdAddFlatQuad(m, b3, b0, t0, t3, 0, 0, hz0*2, h) // -X
	maqdAddFlatQuad(m, t0, t1, t2, t3, 0, 0, hx1*2, hz1*2)
	maqdAddFlatQuad(m, b3, b2, b1, b0, 0, 0, hx0*2, hz0*2)
}

// maqdAddOrientedBeam emits a rectangular beam along p0 -> p1 with half-extents halfU and halfV.
func maqdAddOrientedBeam(m *maqdSubmesh, p0, p1 maqdVec3, halfU, halfV float64) {
	axis := maqdSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-7 || halfU <= 0 || halfV <= 0 {
		return
	}
	uAxis, vAxis, wAxis := maqdOrthoBasis(axis)
	du := maqdScale(uAxis, halfU)
	dv := maqdScale(vAxis, halfV)

	c0 := maqdSub(maqdSub(p0, du), dv)
	c1 := maqdSub(maqdAdd(p0, du), dv)
	c2 := maqdAdd(maqdAdd(p0, du), dv)
	c3 := maqdAdd(maqdSub(p0, du), dv)

	d0 := maqdSub(maqdSub(p1, du), dv)
	d1 := maqdSub(maqdAdd(p1, du), dv)
	d2 := maqdAdd(maqdAdd(p1, du), dv)
	d3 := maqdAdd(maqdSub(p1, du), dv)

	// Side faces (outward normals)
	maqdAddFlatQuad(m, c0, c1, d1, d0, 0, 0, halfU*2, length)
	maqdAddFlatQuad(m, c1, c2, d2, d1, 0, 0, halfV*2, length)
	maqdAddFlatQuad(m, c2, c3, d3, d2, 0, 0, halfU*2, length)
	maqdAddFlatQuad(m, c3, c0, d0, d3, 0, 0, halfV*2, length)

	// Caps
	_ = wAxis
	maqdAddFlatQuad(m, c3, c2, c1, c0, 0, 0, halfU*2, halfV*2)
	maqdAddFlatQuad(m, d0, d1, d2, d3, 0, 0, halfU*2, halfV*2)
}

// maqdAddCylinderOriented adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func maqdAddCylinderOriented(m *maqdSubmesh, p0, p1 maqdVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := maqdSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := maqdOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base maqdVec3, rad, angle float64) maqdVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return maqdAdd(base, maqdAdd(maqdScale(uAxis, rad*c), maqdScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) maqdVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := maqdAdd(maqdScale(uAxis, c), maqdScale(vAxis, s))
		return maqdUnit(maqdAdd(maqdScale(radDir, nr), maqdScale(wAxis, nw)))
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
			vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, length)
			vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, length)
			m.AddQuad(va, vb, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, length)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, length)
			m.AddQuad(va, vb, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := maqdScale(wAxis, -1)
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

// maqdAddArchSpandrel builds a semicircular arch vault opening and solid spandrel wall above it.
func maqdAddArchSpandrel(m *maqdSubmesh, cx, ySpring, yTop, archR, halfSpan, zMin, zMax float64, segs int) {
	if archR <= 1e-5 || segs < 4 || yTop <= ySpring+archR {
		return
	}
	for s := 0; s < segs; s++ {
		a0 := math.Pi * (1.0 - float64(s)/float64(segs))
		a1 := math.Pi * (1.0 - float64(s+1)/float64(segs))
		x0 := cx + archR*math.Cos(a0)
		y0 := ySpring + archR*math.Sin(a0)
		x1 := cx + archR*math.Cos(a1)
		y1 := ySpring + archR*math.Sin(a1)

		// Front spandrel (+Z)
		f0 := m.AddVertex(x0, y0, zMax, 0, 0, 1, x0, y0)
		f1 := m.AddVertex(x1, y1, zMax, 0, 0, 1, x1, y1)
		f2 := m.AddVertex(x1, yTop, zMax, 0, 0, 1, x1, yTop)
		f3 := m.AddVertex(x0, yTop, zMax, 0, 0, 1, x0, yTop)
		m.AddQuad(f0, f1, f2, f3)

		// Back spandrel (-Z)
		b0 := m.AddVertex(x0, y0, zMin, 0, 0, -1, x0, y0)
		b1 := m.AddVertex(x0, yTop, zMin, 0, 0, -1, x0, yTop)
		b2 := m.AddVertex(x1, yTop, zMin, 0, 0, -1, x1, yTop)
		b3 := m.AddVertex(x1, y1, zMin, 0, 0, -1, x1, y1)
		m.AddQuad(b0, b1, b2, b3)

		// Top cap (+Y)
		t0 := m.AddVertex(x0, yTop, zMax, 0, 1, 0, x0, zMax)
		t1 := m.AddVertex(x1, yTop, zMax, 0, 1, 0, x1, zMax)
		t2 := m.AddVertex(x1, yTop, zMin, 0, 1, 0, x1, zMin)
		t3 := m.AddVertex(x0, yTop, zMin, 0, 1, 0, x0, zMin)
		m.AddQuad(t0, t1, t2, t3)

		// Barrel vault soffit (inward radial normals pointing toward arch center)
		n0x, n0y := -math.Cos(a0), -math.Sin(a0)
		n1x, n1y := -math.Cos(a1), -math.Sin(a1)
		u0 := float64(s) / float64(segs) * math.Pi * archR
		u1 := float64(s+1) / float64(segs) * math.Pi * archR
		s0 := m.AddVertex(x0, y0, zMin, n0x, n0y, 0, u0, zMin)
		s1 := m.AddVertex(x1, y1, zMin, n1x, n1y, 0, u1, zMin)
		s2 := m.AddVertex(x1, y1, zMax, n1x, n1y, 0, u1, zMax)
		s3 := m.AddVertex(x0, y0, zMax, n0x, n0y, 0, u0, zMax)
		m.AddQuad(s0, s1, s2, s3)
	}

	// Side spandrel shoulders if halfSpan > archR.
	if halfSpan > archR+1e-4 {
		maqdAddBox(m, cx-halfSpan, ySpring, zMin, cx-archR, yTop, zMax)
		maqdAddBox(m, cx+archR, ySpring, zMin, cx+halfSpan, yTop, zMax)
	}
}

// maqdAddArchVoussoirs adds protruding carved arch ring voussoirs and a raised crown keystone.
func maqdAddArchVoussoirs(m *maqdSubmesh, cx, ySpring, innerR, ringThick, zMin, zMax, protrude float64, count int) {
	if count < 5 || innerR <= 1e-4 || ringThick <= 1e-4 {
		return
	}
	if count%2 == 0 {
		count++
	}
	midIdx := count / 2
	gap := 0.012
	for i := 0; i < count; i++ {
		t0 := float64(i)/float64(count) + gap/float64(count)
		t1 := float64(i+1)/float64(count) - gap/float64(count)
		a0 := math.Pi * (1.0 - t0)
		a1 := math.Pi * (1.0 - t1)

		rOut := innerR + ringThick
		zPad := protrude
		if i == midIdx {
			rOut = innerR + ringThick*1.38
			zPad = protrude * 1.65
		}

		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		z0 := zMin - zPad
		z1 := zMax + zPad

		in0F := maqdVec3{cx + innerR*c0, ySpring + innerR*s0, z1}
		in1F := maqdVec3{cx + innerR*c1, ySpring + innerR*s1, z1}
		out1F := maqdVec3{cx + rOut*c1, ySpring + rOut*s1, z1}
		out0F := maqdVec3{cx + rOut*c0, ySpring + rOut*s0, z1}

		in0B := maqdVec3{cx + innerR*c0, ySpring + innerR*s0, z0}
		in1B := maqdVec3{cx + innerR*c1, ySpring + innerR*s1, z0}
		out1B := maqdVec3{cx + rOut*c1, ySpring + rOut*s1, z0}
		out0B := maqdVec3{cx + rOut*c0, ySpring + rOut*s0, z0}

		// Front and back faces
		maqdAddFlatQuad(m, in0F, in1F, out1F, out0F, 0, 0, 1, 1)
		maqdAddFlatQuad(m, in1B, in0B, out0B, out1B, 0, 0, 1, 1)
		// Outer extrados
		maqdAddFlatQuad(m, out0F, out1F, out1B, out0B, 0, 0, 1, 1)
		// Inner intrados
		maqdAddFlatQuad(m, in0B, in1B, in1F, in0F, 0, 0, 1, 1)
		// Side radial joints
		maqdAddFlatQuad(m, in0B, in0F, out0F, out0B, 0, 0, 1, 1)
		maqdAddFlatQuad(m, in1F, in1B, out1B, out1F, 0, 0, 1, 1)
	}
}

// maqdAddWaterStream creates a rippled glossy water or mana surface filling [x0,x1] x [z0,z1] at ySurface.
func maqdAddWaterStream(m *maqdSubmesh, x0, x1, yBottom, ySurface, z0, z1, waveAmp float64, segsX, segsZ int, phase float64) {
	if x1-x0 < 1e-4 || z1-z0 < 1e-4 || ySurface <= yBottom {
		return
	}
	if segsX < 4 {
		segsX = 4
	}
	if segsZ < 2 {
		segsZ = 2
	}

	waveY := func(x, z float64) float64 {
		if waveAmp <= 0 {
			return ySurface
		}
		return ySurface + waveAmp*(0.65*math.Sin(x*2.4+phase)+0.35*math.Cos(x*4.1-z*3.5+phase*1.7))
	}
	waveNorm := func(x, z float64) (float64, float64, float64) {
		if waveAmp <= 0 {
			return 0, 1, 0
		}
		dydx := waveAmp * (0.65*2.4*math.Cos(x*2.4+phase) - 0.35*4.1*math.Sin(x*4.1-z*3.5+phase*1.7))
		dydz := waveAmp * (0.35 * 3.5 * math.Sin(x*4.1-z*3.5+phase*1.7))
		return maqdNormalize3(-dydx, 1.0, -dydz)
	}

	grid := make([][]uint32, segsX+1)
	for ix := 0; ix <= segsX; ix++ {
		tx := float64(ix) / float64(segsX)
		x := x0 + (x1-x0)*tx
		grid[ix] = make([]uint32, segsZ+1)
		for iz := 0; iz <= segsZ; iz++ {
			tz := float64(iz) / float64(segsZ)
			z := z0 + (z1-z0)*tz
			y := waveY(x, z)
			nx, ny, nz := waveNorm(x, z)
			grid[ix][iz] = m.AddVertex(x, y, z, nx, ny, nz, x*0.5, z*0.5)
		}
	}
	for ix := 0; ix < segsX; ix++ {
		for iz := 0; iz < segsZ; iz++ {
			a := grid[ix][iz]
			b := grid[ix][iz+1]
			c := grid[ix+1][iz+1]
			d := grid[ix+1][iz]
			m.AddQuad(a, b, c, d)
		}
	}

	// End caps at x0 and x1 so water volume is solid at aqueduct ends/breaks.
	for iz := 0; iz < segsZ; iz++ {
		za := z0 + (z1-z0)*float64(iz)/float64(segsZ)
		zb := z0 + (z1-z0)*float64(iz+1)/float64(segsZ)
		// -X end cap
		maqdAddFlatQuad(m,
			maqdVec3{x0, yBottom, za},
			maqdVec3{x0, yBottom, zb},
			maqdVec3{x0, waveY(x0, zb), zb},
			maqdVec3{x0, waveY(x0, za), za},
			0, 0, 1, 1)
		// +X end cap
		maqdAddFlatQuad(m,
			maqdVec3{x1, yBottom, zb},
			maqdVec3{x1, yBottom, za},
			maqdVec3{x1, waveY(x1, za), za},
			maqdVec3{x1, waveY(x1, zb), zb},
			0, 0, 1, 1)
	}
}

// maqdAddRubblePile scatters weathered fallen masonry blocks grounded at Y = 0.
func maqdAddRubblePile(stone, moss *maqdSubmesh, cx, cz, spreadX, spreadZ float64, count int, rng *maqdRNG) {
	for i := 0; i < count; i++ {
		rx := cx + (rng.Float64()-0.5)*2.0*spreadX
		rz := cz + (rng.Float64()-0.5)*2.0*spreadZ
		sx := 0.22 + rng.Float64()*0.48
		sy := 0.16 + rng.Float64()*0.34
		sz := 0.20 + rng.Float64()*0.44
		target := stone
		if i%3 == 0 {
			target = moss
		}
		maqdAddTaperedBox(target, rx, rz, 0, sy, sx*0.5, sz*0.5, sx*0.38, sz*0.38)
	}
}

// maqdAddCrystal builds a faceted double-terminated hexagonal crystal centered at center.
func maqdAddCrystal(m *maqdSubmesh, center maqdVec3, totalH, radius float64, sides int) {
	if sides < 5 {
		sides = 6
	}
	halfH := totalH * 0.5
	midH := totalH * 0.16
	pBot := maqdVec3{center.x, center.y - halfH, center.z}
	pLow := maqdVec3{center.x, center.y - midH, center.z}
	pHigh := maqdVec3{center.x, center.y + midH, center.z}
	pTop := maqdVec3{center.x, center.y + halfH, center.z}
	maqdAddCylinderOriented(m, pBot, pLow, radius*0.04, radius, sides, 0, true, true, false)
	maqdAddCylinderOriented(m, pLow, pHigh, radius, radius, sides, 0, true, false, false)
	maqdAddCylinderOriented(m, pHigh, pTop, radius, radius*0.04, sides, 0, true, false, true)
}

// maqdAddJaggedBreak adds stepped broken masonry stones protruding horizontally from a collapsed bay edge.
func maqdAddJaggedBreak(stone, moss *maqdSubmesh, xEdge, dir, yBot, yTop, halfW float64, rng *maqdRNG) {
	courses := int(math.Max(3, math.Round((yTop-yBot)/0.45)))
	stepH := (yTop - yBot) / float64(courses)
	for c := 0; c < courses; c++ {
		yc0 := yBot + float64(c)*stepH
		yc1 := yc0 + stepH*0.95
		// Protrude further near the bottom and irregularly near the top.
		frac := float64(c) / float64(courses)
		reach := (0.25 + 0.55*(1.0-frac) + rng.Float64()*0.35) * (halfW * 0.85)
		zTrim := (rng.Float64() * 0.18) * halfW
		x0, x1 := xEdge, xEdge+dir*reach
		if x0 > x1 {
			x0, x1 = x1, x0
		}
		maqdAddBox(stone, x0, yc0, -halfW+zTrim, x1, yc1, halfW-zTrim)
		if rng.Float64() < 0.45 {
			maqdAddBox(moss, x0, yc1, -halfW+zTrim+0.05, x1, yc1+0.06, halfW-zTrim-0.05)
		}
	}
}

// maqdBuildRoman builds both the classic Roman multi-tier stone arcade ("roman")
// and the weathered broken span aqueduct ("ruined").
func maqdBuildRoman(cfg maqdNormalizedOpts, rng *maqdRNG, stone, trim, water, moss *maqdSubmesh, ruined bool) {
	totalLen := float64(cfg.bays) * cfg.baySpan
	xStart := -totalLen * 0.5
	H := cfg.height
	W := cfg.width
	halfW := W * 0.5

	effDamage := cfg.damage
	if ruined {
		effDamage = 0.35 + 0.65*cfg.damage
	}

	// Determine which bays are collapsed (only in ruined mode, or extreme damage > 0.65).
	collapsed := make([]bool, cfg.bays)
	if ruined {
		collapseCount := 1
		if cfg.bays >= 3 {
			collapseCount = 1 + int(math.Round(effDamage*float64(cfg.bays-2)*0.65))
		}
		if collapseCount > cfg.bays-1 && cfg.bays > 1 {
			collapseCount = cfg.bays - 1
		}
		// Pick deterministic central/offset collapse bays.
		centerBay := cfg.bays / 2
		for k := 0; k < collapseCount; k++ {
			offset := (k + 1) / 2
			if k%2 == 1 {
				offset = -offset
			}
			idx := (centerBay + offset + int(rng.NextUint64()%uint64(cfg.bays))) % cfg.bays
			if k == 0 {
				idx = centerBay
			}
			collapsed[idx] = true
		}
	}

	// Vertical budget: reserve top 14% for water channel (specus), divide remainder into tiers.
	channelH := math.Max(0.55, math.Min(1.35, H*0.14))
	arcadeTop := H - channelH
	tierBounds := make([]float64, cfg.tiers+1)
	tierBounds[0] = 0
	if cfg.tiers == 1 {
		tierBounds[1] = arcadeTop
	} else if cfg.tiers == 2 {
		tierBounds[1] = arcadeTop * 0.62
		tierBounds[2] = arcadeTop
	} else {
		tierBounds[1] = arcadeTop * 0.44
		tierBounds[2] = arcadeTop * 0.78
		tierBounds[3] = arcadeTop
	}

	pierW := math.Max(0.45, math.Min(cfg.baySpan*0.30, W*0.62))
	pierHalfX := pierW * 0.5

	// Build each tier.
	for t := 0; t < cfg.tiers; t++ {
		y0 := tierBounds[t]
		y1 := tierBounds[t+1]
		tierH := y1 - y0
		// Upper tiers step slightly narrower for classic Roman silhouette.
		tierScale := 1.0 - float64(t)*0.11
		tzHalf := halfW * tierScale
		corniceH := math.Min(0.24, tierH*0.075)
		archTop := y1 - corniceH

		// Higher tiers (t >= 1) subdivide each bay into 2 smaller gallery arches (Pont du Gard style).
		subArches := 1
		if t >= 1 {
			subArches = 2
		}
		subSpan := cfg.baySpan / float64(subArches)
		subPierHalfX := pierHalfX * math.Pow(0.72, float64(t))
		archClearHalf := subSpan*0.5 - subPierHalfX
		archR := math.Min(archClearHalf, (archTop-y0)*0.48)
		if archR < 0.25 {
			archR = math.Min(archClearHalf, 0.25)
		}
		ySpring := archTop - archR - math.Max(0.18, tierH*0.08)
		if ySpring < y0+0.25 {
			ySpring = y0 + 0.25
		}

		// Main piers at bay boundaries.
		for p := 0; p <= cfg.bays; p++ {
			px := xStart + float64(p)*cfg.baySpan
			leftCollapsed := p > 0 && collapsed[p-1]
			rightCollapsed := p < cfg.bays && collapsed[p]
			pierTop := archTop
			if ruined && leftCollapsed && rightCollapsed && t > 0 {
				// Isolated upper pier between two collapsed bays is truncated.
				pierTop = y0 + tierH*(0.25+0.35*rng.Float64())
			}

			// Base plinth and moss collar on ground tier.
			if t == 0 {
				plinthH := math.Min(0.48, tierH*0.12)
				maqdAddTaperedBox(stone, px, 0, 0, plinthH, pierHalfX*1.28, tzHalf*1.28, pierHalfX*1.12, tzHalf*1.12)
				// Buttresses on front (+Z) and back (-Z) faces.
				butW := pierHalfX * 0.72
				butD := tzHalf * 0.34
				maqdAddTaperedBox(stone, px, tzHalf+butD*0.35, 0, ySpring*0.92, butW, butD*0.55, butW*0.76, butD*0.28)
				maqdAddTaperedBox(stone, px, -(tzHalf + butD*0.35), 0, ySpring*0.92, butW, butD*0.55, butW*0.76, butD*0.28)

				// Moss/lichen accent patches at plinth base.
				mossH := plinthH * (0.45 + 0.35*effDamage)
				maqdAddBox(moss, px-pierHalfX*1.31, 0, -tzHalf*1.31, px+pierHalfX*1.31, mossH, -tzHalf*1.24)
				maqdAddBox(moss, px-pierHalfX*1.31, 0, tzHalf*1.24, px+pierHalfX*1.31, mossH, tzHalf*1.31)
			}

			// Pier shaft.
			maqdAddBox(stone, px-subPierHalfX, y0, -tzHalf, px+subPierHalfX, pierTop, tzHalf)

			// Impost capital molding at arch springing line.
			if pierTop >= ySpring {
				capH := math.Min(0.18, tierH*0.05)
				maqdAddBox(trim, px-subPierHalfX*1.16, ySpring-capH, -tzHalf*1.12, px+subPierHalfX*1.16, ySpring, tzHalf*1.12)
			}

			// Projecting cornice over intact pier.
			if pierTop >= archTop-1e-4 {
				maqdAddBox(trim, px-subPierHalfX*1.14, archTop, -tzHalf*1.16, px+subPierHalfX*1.14, y1, tzHalf*1.16)
			}
		}

		// Arches and spandrels per bay.
		for b := 0; b < cfg.bays; b++ {
			bx0 := xStart + float64(b)*cfg.baySpan
			bx1 := bx0 + cfg.baySpan
			if collapsed[b] {
				// Jagged broken stubs on both sides of the collapsed bay.
				maqdAddJaggedBreak(stone, moss, bx0+subPierHalfX, 1, ySpring, archTop, tzHalf*0.96, rng)
				maqdAddJaggedBreak(stone, moss, bx1-subPierHalfX, -1, ySpring, archTop, tzHalf*0.96, rng)
				if t == 0 {
					rubbleCount := 10 + int(math.Round(effDamage*14))
					maqdAddRubblePile(stone, moss, 0.5*(bx0+bx1), 0, cfg.baySpan*0.42, W*0.85, rubbleCount, rng)
				}
				continue
			}

			for sa := 0; sa < subArches; sa++ {
				cx := bx0 + (float64(sa)+0.5)*subSpan
				// Intermediate dwarf pier for subdivided upper gallery arches.
				if sa > 0 {
					ipx := bx0 + float64(sa)*subSpan
					maqdAddBox(stone, ipx-subPierHalfX, y0, -tzHalf, ipx+subPierHalfX, archTop, tzHalf)
					capH := math.Min(0.14, tierH*0.045)
					maqdAddBox(trim, ipx-subPierHalfX*1.14, ySpring-capH, -tzHalf*1.10, ipx+subPierHalfX*1.14, ySpring, tzHalf*1.10)
				}

				maqdAddArchSpandrel(stone, cx, ySpring, archTop, archR, subSpan*0.5-subPierHalfX, -tzHalf, tzHalf, cfg.segments)
				voussoirCount := 9
				if t > 0 {
					voussoirCount = 7
				}
				ringThick := math.Max(0.14, archR*0.18)
				maqdAddArchVoussoirs(trim, cx, ySpring, archR, ringThick, -tzHalf, tzHalf, 0.045, voussoirCount)
			}

			// Continuous projecting cornice ledge across the intact bay.
			maqdAddBox(trim, bx0+subPierHalfX*0.95, archTop, -tzHalf*1.16, bx1-subPierHalfX*0.95, y1, tzHalf*1.16)

			// Weathered moss tufts on cornice ledges when ruined or damaged.
			if effDamage > 0.15 {
				tufts := 1 + int(math.Round(effDamage*3))
				for k := 0; k < tufts; k++ {
					mx := bx0 + (0.15+0.7*rng.Float64())*cfg.baySpan
					mw := 0.28 + rng.Float64()*0.55
					side := 1.0
					if k%2 == 1 {
						side = -1.0
					}
					maqdAddBox(moss, mx-mw*0.5, y1-0.02, side*(tzHalf*0.92), mx+mw*0.5, y1+0.07, side*(tzHalf*1.15))
				}
			}
		}
	}

	// Top open water channel (specus) across intact bays.
	topScale := 1.0 - float64(cfg.tiers-1)*0.11
	chanHalfW := halfW * topScale * 0.94
	wallT := math.Max(0.18, chanHalfW*0.30)
	floorH := channelH * 0.24
	copingH := math.Min(0.14, channelH*0.16)
	wallTop := H - copingH
	waterFloor := arcadeTop + floorH
	waterAvailH := wallTop - waterFloor

	for b := 0; b < cfg.bays; b++ {
		if collapsed[b] {
			continue
		}
		bx0 := xStart + float64(b)*cfg.baySpan
		bx1 := bx0 + cfg.baySpan
		// Extend slightly onto end piers.
		if b == 0 {
			bx0 -= pierHalfX * 0.8
		}
		if b == cfg.bays-1 {
			bx1 += pierHalfX * 0.8
		}

		// Channel floor slab.
		maqdAddBox(stone, bx0, arcadeTop, -chanHalfW, bx1, waterFloor, chanHalfW)
		// Channel side parapet walls (+Z and -Z).
		maqdAddBox(stone, bx0, waterFloor, chanHalfW-wallT, bx1, wallTop, chanHalfW)
		maqdAddBox(stone, bx0, waterFloor, -chanHalfW, bx1, wallTop, -chanHalfW+wallT)
		// Top coping trim stones.
		maqdAddBox(trim, bx0, wallTop, chanHalfW-wallT*1.15, bx1, H, chanHalfW*1.08)
		maqdAddBox(trim, bx0, wallTop, -chanHalfW*1.08, bx1, H, -chanHalfW+wallT*1.15)

		// Flowing glossy water inside the channel.
		if cfg.waterLevel > 0 {
			wLevel := cfg.waterLevel
			if ruined {
				wLevel *= 0.45 // shallow stagnant pools in ruined channel
			}
			ySurf := waterFloor + waterAvailH*wLevel
			waveAmp := 0.018 * math.Min(1.0, waterAvailH)
			maqdAddWaterStream(water, bx0+0.02, bx1-0.02, waterFloor, ySurf,
				-chanHalfW+wallT+0.01, chanHalfW-wallT-0.01, waveAmp, 10, 4, rng.Float64()*6.28)
		}
	}

	// Extra light rubble on intact roman preset if user requested damage > 0.
	if !ruined && cfg.damage > 0.05 {
		maqdAddRubblePile(stone, moss, 0, 0, totalLen*0.38, W*0.95, 4+int(math.Round(cfg.damage*12)), rng)
	}
}

// maqdBuildFlume builds a frontier/mining wooden water flume on cross-braced A-frame timber bents.
func maqdBuildFlume(cfg maqdNormalizedOpts, rng *maqdRNG, wood, iron, water, moss *maqdSubmesh) {
	totalLen := float64(cfg.bays) * cfg.baySpan
	xStart := -totalLen * 0.5
	H := cfg.height
	W := cfg.width
	halfW := W * 0.5

	troughH := math.Max(0.55, math.Min(1.25, H*0.16))
	deckY := H - troughH
	postR := math.Max(0.08, math.Min(0.18, W*0.075))
	braceR := postR * 0.65
	footH := math.Min(0.35, deckY*0.08)

	// A-frame batter: wider footprint at ground level.
	topSpread := halfW * 0.85
	botSpread := halfW * (1.28 + 0.08*float64(cfg.tiers))

	// Timber bents at each pier station.
	for p := 0; p <= cfg.bays; p++ {
		px := xStart + float64(p)*cfg.baySpan
		jitter := (rng.Float64() - 0.5) * 0.02

		// Mossy stone footing pads grounded at Y = 0.
		for _, s := range []float64{-1, 1} {
			fz := s * botSpread
			maqdAddTaperedBox(moss, px, fz, 0, footH, postR*2.2, postR*2.2, postR*1.8, postR*1.8)
		}

		// Battered outer A-frame legs.
		for _, s := range []float64{-1, 1} {
			pBot := maqdVec3{px, footH * 0.85, s * botSpread}
			pTop := maqdVec3{px, deckY, s * topSpread}
			maqdAddOrientedBeam(wood, pBot, pTop, postR, postR)
		}

		// Inner vertical posts for wide flumes.
		if W >= 1.8 {
			innerZ := topSpread * 0.42
			for _, s := range []float64{-1, 1} {
				maqdAddTaperedBox(moss, px, s*innerZ, 0, footH*0.85, postR*1.6, postR*1.6, postR*1.3, postR*1.3)
				maqdAddOrientedBeam(wood, maqdVec3{px, footH * 0.75, s * innerZ}, maqdVec3{px, deckY, s * innerZ}, postR*0.82, postR*0.82)
			}
		}

		// Horizontal cap beam across top of bent.
		maqdAddBox(wood, px-postR*1.2, deckY-postR*1.6, -topSpread*1.22, px+postR*1.2, deckY, topSpread*1.22)
		// Iron tie straps on cap beam.
		for _, s := range []float64{-1, 1} {
			maqdAddBox(iron, px-postR*1.35, deckY-postR*1.75, s*topSpread-postR*0.6, px+postR*1.35, deckY+0.02, s*topSpread+postR*0.6)
		}

		// Tiered horizontal girts and X-bracing across the A-frame.
		tierStep := (deckY - footH) / float64(cfg.tiers)
		for t := 0; t < cfg.tiers; t++ {
			ty0 := footH + float64(t)*tierStep
			ty1 := footH + float64(t+1)*tierStep
			f0 := (ty0 - footH) / (deckY - footH)
			f1 := (ty1 - footH) / (deckY - footH)
			z0 := botSpread + (topSpread-botSpread)*f0
			z1 := botSpread + (topSpread-botSpread)*f1

			// Horizontal girt beam.
			if t > 0 {
				maqdAddBox(wood, px-braceR*1.1, ty0-braceR, -z0*1.04, px+braceR*1.1, ty0+braceR, z0*1.04)
			}
			// Cross-bracing X timbers.
			maqdAddOrientedBeam(wood,
				maqdVec3{px + postR*0.6 + jitter, ty0, -z0},
				maqdVec3{px + postR*0.6 + jitter, ty1, z1},
				braceR*0.7, braceR*0.7)
			maqdAddOrientedBeam(wood,
				maqdVec3{px - postR*0.6 + jitter, ty0, z0},
				maqdVec3{px - postR*0.6 + jitter, ty1, -z1},
				braceR*0.7, braceR*0.7)
			// Center iron bolt plate at X intersection.
			maqdAddBox(iron, px-postR*1.1, 0.5*(ty0+ty1)-braceR*1.1, -braceR*1.1, px+postR*1.1, 0.5*(ty0+ty1)+braceR*1.1, braceR*1.1)
		}
	}

	// Longitudinal stringers and diagonal longitudinal bracing between bents.
	for b := 0; b < cfg.bays; b++ {
		bx0 := xStart + float64(b)*cfg.baySpan
		bx1 := bx0 + cfg.baySpan
		for _, s := range []float64{-1, 1} {
			sz := s * topSpread * 0.72
			maqdAddBox(wood, bx0, deckY-postR*1.5, sz-postR*0.75, bx1, deckY, sz+postR*0.75)
			// Longitudinal knee braces from bent legs up to stringer.
			kneeY := deckY - math.Min(cfg.baySpan*0.32, (deckY-footH)*0.38)
			fK := (kneeY - footH) / (deckY - footH)
			zK := botSpread + (topSpread-botSpread)*fK
			maqdAddOrientedBeam(wood, maqdVec3{bx0, kneeY, s * zK}, maqdVec3{bx0 + cfg.baySpan*0.26, deckY - postR, sz}, braceR*0.75, braceR*0.75)
			maqdAddOrientedBeam(wood, maqdVec3{bx1, kneeY, s * zK}, maqdVec3{bx1 - cfg.baySpan*0.26, deckY - postR, sz}, braceR*0.75, braceR*0.75)
		}
	}

	// Planked wooden water trough running full length.
	troughHalfW := halfW * 0.80
	plankT := math.Max(0.07, troughHalfW*0.14)
	troughX0 := xStart - postR*1.4
	troughX1 := xStart + totalLen + postR*1.4

	// Bottom floor planks.
	maqdAddBox(wood, troughX0, deckY, -troughHalfW, troughX1, deckY+plankT, troughHalfW)
	// Side walls built as stacked horizontal planks for crisp silhouette.
	plankRows := 4
	wallH := troughH - plankT
	rowH := wallH / float64(plankRows)
	for r := 0; r < plankRows; r++ {
		ry0 := deckY + plankT + float64(r)*rowH
		ry1 := ry0 + rowH*0.92
		maqdAddBox(wood, troughX0, ry0, troughHalfW-plankT, troughX1, ry1, troughHalfW)
		maqdAddBox(wood, troughX0, ry0, -troughHalfW, troughX1, ry1, -troughHalfW+plankT)
	}

	// Exterior timber trough yokes & forged iron tension rods spaced along the flume.
	yokeCount := cfg.bays*3 + 1
	for yk := 0; yk < yokeCount; yk++ {
		yx := xStart + float64(yk)*totalLen/float64(yokeCount-1)
		yw := plankT * 0.75
		// Side cleats.
		maqdAddBox(wood, yx-yw, deckY, troughHalfW, yx+yw, H, troughHalfW+plankT*0.95)
		maqdAddBox(wood, yx-yw, deckY, -troughHalfW-plankT*0.95, yx+yw, H, -troughHalfW)
		// Top iron tie-rod across the open flume.
		maqdAddCylinderOriented(iron,
			maqdVec3{yx, H - plankT*0.6, -troughHalfW - plankT*1.05},
			maqdVec3{yx, H - plankT*0.6, troughHalfW + plankT*1.05},
			plankT*0.24, plankT*0.24, 8, 0, false, true, true)
	}

	// Flowing water inside the planked trough.
	if cfg.waterLevel > 0 {
		waterFloor := deckY + plankT
		ySurf := waterFloor + wallH*cfg.waterLevel
		maqdAddWaterStream(water, troughX0+0.02, troughX1-0.02, waterFloor, ySurf,
			-troughHalfW+plankT+0.01, troughHalfW-plankT-0.01, 0.022, cfg.bays*6, 4, rng.Float64()*6.28)
	}
}

// maqdBuildIndustrial builds a riveted steel girder viaduct carrying a pressurized iron water pipe
// and a cantilevered side maintenance catwalk with safety handrails.
func maqdBuildIndustrial(cfg maqdNormalizedOpts, rng *maqdRNG, steel, trim, water, concrete *maqdSubmesh) {
	totalLen := float64(cfg.bays) * cfg.baySpan
	xStart := -totalLen * 0.5
	H := cfg.height
	W := cfg.width
	halfW := W * 0.5

	pipeR := math.Max(0.32, math.Min(halfW*0.68, H*0.14))
	girderH := math.Max(0.38, math.Min(0.95, H*0.10))
	pipeCenterY := H - pipeR
	deckY := pipeCenterY - pipeR - 0.12
	girderBotY := deckY - girderH
	if girderBotY < 0.6 {
		girderBotY = 0.6
		deckY = girderBotY + girderH
		pipeCenterY = deckY + pipeR + 0.08
	}

	footH := math.Min(0.55, girderBotY*0.12)
	colR := math.Max(0.09, math.Min(0.20, W*0.085))
	braceR := colR * 0.58
	topZ := halfW * 0.72
	botZ := halfW * (1.05 + 0.06*float64(cfg.tiers))

	// Steel lattice trestle piers on concrete pedestals.
	for p := 0; p <= cfg.bays; p++ {
		px := xStart + float64(p)*cfg.baySpan
		pierHalfX := math.Max(0.22, math.Min(0.45, cfg.baySpan*0.09))

		// Concrete foundation pedestals grounded at Y = 0.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				maqdAddTaperedBox(concrete, px+sx*pierHalfX, sz*botZ, 0, footH, colR*2.1, colR*2.1, colR*1.65, colR*1.65)
			}
		}

		// 4 corner steel I-columns per trestle tower.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				p0 := maqdVec3{px + sx*pierHalfX, footH * 0.9, sz * botZ}
				p1 := maqdVec3{px + sx*pierHalfX, girderBotY, sz * topZ}
				maqdAddOrientedBeam(steel, p0, p1, colR, colR)
			}
		}

		// Pier cap steel bolster plate.
		maqdAddBox(trim, px-pierHalfX*1.35, girderBotY-colR*1.2, -topZ*1.22, px+pierHalfX*1.35, girderBotY, topZ*1.22)

		// Tiered horizontal struts and X-bracing on tower faces.
		tierStep := (girderBotY - footH) / float64(cfg.tiers)
		for t := 0; t < cfg.tiers; t++ {
			ty0 := footH + float64(t)*tierStep
			ty1 := footH + float64(t+1)*tierStep
			f0 := (ty0 - footH) / (girderBotY - footH)
			f1 := (ty1 - footH) / (girderBotY - footH)
			z0 := botZ + (topZ-botZ)*f0
			z1 := botZ + (topZ-botZ)*f1

			// Front/back (+Z/-Z) X-braces.
			for _, sz := range []float64{-1, 1} {
				maqdAddOrientedBeam(steel, maqdVec3{px - pierHalfX, ty0, sz * z0}, maqdVec3{px + pierHalfX, ty1, sz * z1}, braceR, braceR)
				maqdAddOrientedBeam(steel, maqdVec3{px + pierHalfX, ty0, sz * z0}, maqdVec3{px - pierHalfX, ty1, sz * z1}, braceR, braceR)
				if t > 0 {
					maqdAddOrientedBeam(steel, maqdVec3{px - pierHalfX, ty0, sz * z0}, maqdVec3{px + pierHalfX, ty0, sz * z0}, braceR*1.1, braceR*1.1)
				}
			}
			// Side (+X/-X) X-braces.
			for _, sx := range []float64{-1, 1} {
				maqdAddOrientedBeam(steel, maqdVec3{px + sx*pierHalfX, ty0, -z0}, maqdVec3{px + sx*pierHalfX, ty1, z1}, braceR, braceR)
				maqdAddOrientedBeam(steel, maqdVec3{px + sx*pierHalfX, ty0, z0}, maqdVec3{px + sx*pierHalfX, ty1, -z1}, braceR, braceR)
				if t > 0 {
					maqdAddOrientedBeam(steel, maqdVec3{px + sx*pierHalfX, ty0, -z0}, maqdVec3{px + sx*pierHalfX, ty0, z0}, braceR*1.1, braceR*1.1)
				}
			}
		}
	}

	// Longitudinal riveted steel plate girders + Warren truss diagonals across each bay.
	flangeH := girderH * 0.16
	webT := colR * 0.45
	for b := 0; b < cfg.bays; b++ {
		bx0 := xStart + float64(b)*cfg.baySpan
		bx1 := bx0 + cfg.baySpan
		for _, sz := range []float64{-1, 1} {
			gz := sz * topZ * 0.82
			// Top & bottom flanges + web.
			maqdAddBox(steel, bx0, girderBotY, gz-colR*0.9, bx1, girderBotY+flangeH, gz+colR*0.9)
			maqdAddBox(steel, bx0, deckY-flangeH, gz-colR*0.9, bx1, deckY, gz+colR*0.9)
			maqdAddBox(steel, bx0, girderBotY+flangeH, gz-webT, bx1, deckY-flangeH, gz+webT)

			// Vertical stiffener ribs along girder web.
			stiffeners := 4
			for s := 1; s < stiffeners; s++ {
				sx := bx0 + cfg.baySpan*float64(s)/float64(stiffeners)
				maqdAddBox(trim, sx-webT*0.6, girderBotY+flangeH, gz-colR*0.85, sx+webT*0.6, deckY-flangeH, gz+colR*0.85)
			}
		}
		// Cross-deck floor beams supporting pipe saddles.
		for k := 0; k < 3; k++ {
			kx := bx0 + cfg.baySpan*(float64(k)+0.5)/3.0
			maqdAddBox(steel, kx-colR*0.5, deckY-flangeH*1.2, -topZ*0.95, kx+colR*0.5, deckY, topZ*0.95)
			// Pipe saddle cradle.
			maqdAddBox(trim, kx-colR*0.45, deckY, -pipeR*0.78, kx+colR*0.45, pipeCenterY-pipeR*0.72, pipeR*0.78)
		}
	}

	// Main pressurized riveted iron water pipe spanning full length.
	pipeX0 := xStart - 0.35
	pipeX1 := xStart + totalLen + 0.35
	pipeZ := -halfW * 0.14
	maqdAddCylinderOriented(steel,
		maqdVec3{pipeX0, pipeCenterY, pipeZ},
		maqdVec3{pipeX1, pipeCenterY, pipeZ},
		pipeR, pipeR, cfg.segments, 0, false, true, true)

	// Bolted pipe flange collars & rivet rings at regular intervals.
	flangeCount := cfg.bays*2 + 1
	for f := 0; f < flangeCount; f++ {
		fx := xStart + float64(f)*totalLen/float64(flangeCount-1)
		maqdAddCylinderOriented(trim,
			maqdVec3{fx - 0.08, pipeCenterY, pipeZ},
			maqdVec3{fx + 0.08, pipeCenterY, pipeZ},
			pipeR*1.12, pipeR*1.12, cfg.segments, 0, false, true, true)
	}

	// Cantilevered side maintenance catwalk on +Z side with safety railings.
	catZ0 := pipeZ + pipeR + 0.14
	catZ1 := catZ0 + math.Max(0.55, W*0.36)
	catY := deckY + 0.04
	maqdAddBox(trim, pipeX0, catY-0.06, catZ0, pipeX1, catY, catZ1)

	// Catwalk railing stanchions and dual handrails.
	railH := math.Min(1.05, math.Max(0.75, H*0.11))
	postCount := cfg.bays*2 + 1
	for i := 0; i < postCount; i++ {
		rx := xStart + float64(i)*totalLen/float64(postCount-1)
		// Cantilever bracket under catwalk.
		maqdAddOrientedBeam(steel, maqdVec3{rx, girderBotY + flangeH, topZ * 0.8}, maqdVec3{rx, catY - 0.04, catZ1 - 0.04}, 0.035, 0.035)
		// Vertical railing post.
		maqdAddCylinderOriented(trim, maqdVec3{rx, catY, catZ1 - 0.04}, maqdVec3{rx, catY + railH, catZ1 - 0.04}, 0.025, 0.025, 6, 0, false, false, true)
	}
	// Top and mid handrails.
	maqdAddCylinderOriented(trim, maqdVec3{pipeX0, catY + railH, catZ1 - 0.04}, maqdVec3{pipeX1, catY + railH, catZ1 - 0.04}, 0.024, 0.024, 8, 0, false, true, true)
	maqdAddCylinderOriented(trim, maqdVec3{pipeX0, catY + railH*0.52, catZ1 - 0.04}, maqdVec3{pipeX1, catY + railH*0.52, catZ1 - 0.04}, 0.018, 0.018, 8, 0, false, true, true)

	// Pressurized water sight-flow gauges / overflow trough along pipe when waterLevel > 0.
	if cfg.waterLevel > 0 {
		troughZ0 := pipeZ - pipeR - 0.36
		troughZ1 := pipeZ - pipeR - 0.06
		maqdAddBox(trim, pipeX0, deckY, troughZ0, pipeX1, deckY+0.22, troughZ0+0.04)
		maqdAddBox(trim, pipeX0, deckY, troughZ1-0.04, pipeX1, deckY+0.22, troughZ1)
		maqdAddWaterStream(water, pipeX0+0.02, pipeX1-0.02, deckY+0.02, deckY+0.04+0.15*cfg.waterLevel,
			troughZ0+0.045, troughZ1-0.045, 0.01, cfg.bays*5, 2, rng.Float64()*6.28)
	}
}

// maqdBuildArcane builds an ornate carved marble and bronze fantasy conduit carrying a glowing
// cyan/violet luminescent mana stream with floating keystone crystals.
func maqdBuildArcane(cfg maqdNormalizedOpts, rng *maqdRNG, marble, bronze, mana, crystal *maqdSubmesh) {
	totalLen := float64(cfg.bays) * cfg.baySpan
	xStart := -totalLen * 0.5
	H := cfg.height
	W := cfg.width
	halfW := W * 0.5

	// Reserve top 15% for ornate mana conduit channel & bronze ribs.
	channelH := math.Max(0.60, math.Min(1.30, H*0.15))
	arcadeTop := H - channelH
	tierBounds := make([]float64, cfg.tiers+1)
	tierBounds[0] = 0
	for t := 1; t <= cfg.tiers; t++ {
		tierBounds[t] = arcadeTop * float64(t) / float64(cfg.tiers)
	}

	pierW := math.Max(0.46, math.Min(cfg.baySpan*0.26, W*0.58))
	pierHalfX := pierW * 0.5

	for t := 0; t < cfg.tiers; t++ {
		y0 := tierBounds[t]
		y1 := tierBounds[t+1]
		tierH := y1 - y0
		tierScale := 1.0 - float64(t)*0.09
		tzHalf := halfW * tierScale
		corniceH := math.Min(0.22, tierH*0.075)
		archTop := y1 - corniceH

		subArches := 1
		if t >= 1 {
			subArches = 2
		}
		subSpan := cfg.baySpan / float64(subArches)
		subPierHalfX := pierHalfX * math.Pow(0.75, float64(t))
		archClearHalf := subSpan*0.5 - subPierHalfX
		archR := math.Min(archClearHalf, (archTop-y0)*0.50)
		if archR < 0.25 {
			archR = math.Min(archClearHalf, 0.25)
		}
		ySpring := archTop - archR - math.Max(0.18, tierH*0.08)
		if ySpring < y0+0.25 {
			ySpring = y0 + 0.25
		}

		// Carved marble piers with bronze pilasters and capitals.
		for p := 0; p <= cfg.bays; p++ {
			px := xStart + float64(p)*cfg.baySpan
			if t == 0 {
				plinthH := math.Min(0.50, tierH*0.13)
				maqdAddTaperedBox(marble, px, 0, 0, plinthH, pierHalfX*1.32, tzHalf*1.32, pierHalfX*1.10, tzHalf*1.10)
				maqdAddBox(bronze, px-pierHalfX*1.16, plinthH*0.72, -tzHalf*1.16, px+pierHalfX*1.16, plinthH*0.86, tzHalf*1.16)
			}
			maqdAddBox(marble, px-subPierHalfX, y0, -tzHalf, px+subPierHalfX, archTop, tzHalf)

			// Fluted bronze vertical pilaster ribs on +Z and -Z faces.
			ribW := subPierHalfX * 0.24
			for _, sz := range []float64{-1, 1} {
				maqdAddBox(bronze, px-ribW, y0, sz*(tzHalf-0.02), px+ribW, ySpring, sz*(tzHalf+0.07))
			}

			// Ornate bronze capital & cornice.
			capH := math.Min(0.18, tierH*0.05)
			maqdAddBox(bronze, px-subPierHalfX*1.18, ySpring-capH, -tzHalf*1.15, px+subPierHalfX*1.18, ySpring, tzHalf*1.15)
			maqdAddBox(bronze, px-subPierHalfX*1.16, archTop, -tzHalf*1.20, px+subPierHalfX*1.16, y1, tzHalf*1.20)
		}

		// Arches, bronze trim moldings, and floating arcane keystone crystals.
		for b := 0; b < cfg.bays; b++ {
			bx0 := xStart + float64(b)*cfg.baySpan
			bx1 := bx0 + cfg.baySpan
			for sa := 0; sa < subArches; sa++ {
				cx := bx0 + (float64(sa)+0.5)*subSpan
				if sa > 0 {
					ipx := bx0 + float64(sa)*subSpan
					maqdAddBox(marble, ipx-subPierHalfX, y0, -tzHalf, ipx+subPierHalfX, archTop, tzHalf)
					maqdAddBox(bronze, ipx-subPierHalfX*1.14, ySpring-0.12, -tzHalf*1.12, ipx+subPierHalfX*1.14, ySpring, tzHalf*1.12)
				}
				maqdAddArchSpandrel(marble, cx, ySpring, archTop, archR, subSpan*0.5-subPierHalfX, -tzHalf, tzHalf, cfg.segments)
				maqdAddArchVoussoirs(bronze, cx, ySpring, archR, math.Max(0.12, archR*0.14), -tzHalf, tzHalf, 0.055, 9)

				// Floating glowing keystone crystal suspended inside the lower/main arch opening.
				if t == 0 {
					crysH := math.Min(archR*0.72, 0.95)
					crysR := crysH * 0.24
					hoverY := ySpring + archR*0.26 + (rng.Float64()-0.5)*0.08
					maqdAddCrystal(crystal, maqdVec3{cx, hoverY, 0}, crysH, crysR, 6)
				}
			}
			maqdAddBox(bronze, bx0+subPierHalfX*0.95, archTop, -tzHalf*1.18, bx1-subPierHalfX*0.95, y1, tzHalf*1.18)
		}
	}

	// Ornate carved marble conduit channel with bronze containment arches.
	topScale := 1.0 - float64(cfg.tiers-1)*0.09
	chanHalfW := halfW * topScale * 0.92
	wallT := math.Max(0.16, chanHalfW*0.28)
	floorH := channelH * 0.24
	copingH := math.Min(0.14, channelH*0.16)
	wallTop := H - copingH
	waterFloor := arcadeTop + floorH
	waterAvailH := wallTop - waterFloor

	x0 := xStart - pierHalfX*0.9
	x1 := xStart + totalLen + pierHalfX*0.9
	maqdAddBox(marble, x0, arcadeTop, -chanHalfW, x1, waterFloor, chanHalfW)
	maqdAddBox(marble, x0, waterFloor, chanHalfW-wallT, x1, wallTop, chanHalfW)
	maqdAddBox(marble, x0, waterFloor, -chanHalfW, x1, wallTop, -chanHalfW+wallT)
	maqdAddBox(bronze, x0, wallTop, chanHalfW-wallT*1.18, x1, H, chanHalfW*1.10)
	maqdAddBox(bronze, x0, wallTop, -chanHalfW*1.10, x1, H, -chanHalfW+wallT*1.18)

	// Pier top crystal finials along the parapet edges.
	for p := 0; p <= cfg.bays; p++ {
		px := xStart + float64(p)*cfg.baySpan
		for _, sz := range []float64{-1, 1} {
			pz := sz * (chanHalfW - wallT*0.45)
			maqdAddBox(bronze, px-0.12, H-0.02, pz-0.12, px+0.12, H+0.12, pz+0.12)
			maqdAddCrystal(crystal, maqdVec3{px, H + 0.34, pz}, 0.36, 0.08, 6)
		}
	}

	// Glowing luminescent mana stream.
	if cfg.waterLevel > 0 {
		ySurf := waterFloor + waterAvailH*cfg.waterLevel
		maqdAddWaterStream(mana, x0+0.02, x1-0.02, waterFloor, ySurf,
			-chanHalfW+wallT+0.01, chanHalfW-wallT-0.01, 0.024, cfg.bays*8, 4, rng.Float64()*6.28)
	}
}

func maqdTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return maqdNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func maqdNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type maqdRNG struct {
	state uint64
}

func maqdNewRNG(seed int64) *maqdRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &maqdRNG{state: s}
}

func (r *maqdRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *maqdRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func maqdCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func maqdCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{maqdCleanZero(v[0]), maqdCleanZero(v[1]), maqdCleanZero(v[2])}
}

func maqdIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func maqdParseHexRGBLinear(raw string) ([3]float64, error) {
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
		maqdSRGBToLinear(float64(r) / 255.0),
		maqdSRGBToLinear(float64(g) / 255.0),
		maqdSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func maqdSRGBToLinear(c float64) float64 {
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

func maqdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshaqueduct-*.tmp")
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
