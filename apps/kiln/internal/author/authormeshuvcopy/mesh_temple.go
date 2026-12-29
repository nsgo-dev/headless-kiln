package authormeshuvcopy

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mtmpDefaultPreset   = "greek"
	mtmpDefaultLength   = 16.0
	mtmpDefaultWidth    = 10.0
	mtmpDefaultHeight   = 8.0
	mtmpDefaultColumnsX = 6
	mtmpDefaultColumnsZ = 10
	mtmpDefaultSteps    = 3
	mtmpDefaultDamage   = 0.0
	mtmpDefaultSegments = 16
	mtmpDefaultSeed     = int64(1)

	mtmpMinColumnsX = 2
	mtmpMaxColumnsX = 16
	mtmpMinColumnsZ = 2
	mtmpMaxColumnsZ = 24
	mtmpMinSteps    = 1
	mtmpMaxSteps    = 12
	mtmpMinSegments = 6
	mtmpMaxSegments = 48
)

// MeshTempleOptions configures BuildMeshTemple and WriteMeshTempleGLB.
type MeshTempleOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	ColumnsX    int
	ColumnsZ    int
	Steps       int
	Damage      float64
	Segments    int
	Seed        int64
	StoneColor  string
	RoofColor   string
	TrimColor   string
	AccentColor string
}

// DefaultMeshTempleOptions returns the default procedural temple landmark generator options.
func DefaultMeshTempleOptions() MeshTempleOptions {
	return MeshTempleOptions{
		Preset:   mtmpDefaultPreset,
		Length:   mtmpDefaultLength,
		Width:    mtmpDefaultWidth,
		Height:   mtmpDefaultHeight,
		ColumnsX: mtmpDefaultColumnsX,
		ColumnsZ: mtmpDefaultColumnsZ,
		Steps:    mtmpDefaultSteps,
		Damage:   mtmpDefaultDamage,
		Segments: mtmpDefaultSegments,
		Seed:     mtmpDefaultSeed,
	}
}

// MeshTempleReport summarizes a BuildMeshTemple or WriteMeshTempleGLB run.
type MeshTempleReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	ColumnsX  int        `json:"columnsX"`
	ColumnsZ  int        `json:"columnsZ"`
	Steps     int        `json:"steps"`
	Damage    float64    `json:"damage"`
	Segments  int        `json:"segments"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mtmpPalette struct {
	stoneHex   string
	roofHex    string
	trimHex    string
	accentHex  string
	stoneRough float32
	stoneMetal float32
	roofRough  float32
	roofMetal  float32
	trimRough  float32
	trimMetal  float32
	accRough   float32
	accMetal   float32
	accGlow    float32
}

func mtmpPresetPalette(preset string) mtmpPalette {
	switch preset {
	case "mayan":
		return mtmpPalette{
			stoneHex:   "#b7ad96",
			roofHex:    "#8f8672",
			trimHex:    "#3c8c6c",
			accentHex:  "#466b3a",
			stoneRough: 0.84,
			stoneMetal: 0.0,
			roofRough:  0.82,
			roofMetal:  0.0,
			trimRough:  0.38,
			trimMetal:  0.22,
			accRough:   0.86,
			accMetal:   0.0,
			accGlow:    0.0,
		}
	case "egyptian":
		return mtmpPalette{
			stoneHex:   "#d6b888",
			roofHex:    "#c2a16e",
			trimHex:    "#d4a838",
			accentHex:  "#2b5c8a",
			stoneRough: 0.78,
			stoneMetal: 0.0,
			roofRough:  0.76,
			roofMetal:  0.0,
			trimRough:  0.26,
			trimMetal:  0.88,
			accRough:   0.36,
			accMetal:   0.20,
			accGlow:    0.0,
		}
	case "asian":
		return mtmpPalette{
			stoneHex:   "#c6c2b8",
			roofHex:    "#2f4f4f",
			trimHex:    "#a8241e",
			accentHex:  "#e2a832",
			stoneRough: 0.74,
			stoneMetal: 0.0,
			roofRough:  0.36,
			roofMetal:  0.12,
			trimRough:  0.30,
			trimMetal:  0.10,
			accRough:   0.28,
			accMetal:   0.78,
			accGlow:    0.35,
		}
	case "ruined":
		return mtmpPalette{
			stoneHex:   "#8e948c",
			roofHex:    "#6d7569",
			trimHex:    "#4c7548",
			accentHex:  "#38e0c8",
			stoneRough: 0.86,
			stoneMetal: 0.0,
			roofRough:  0.88,
			roofMetal:  0.0,
			trimRough:  0.82,
			trimMetal:  0.12,
			accRough:   0.22,
			accMetal:   0.10,
			accGlow:    1.6,
		}
	default: // greek
		return mtmpPalette{
			stoneHex:   "#e8e2d5",
			roofHex:    "#b85a3a",
			trimHex:    "#c49a45",
			accentHex:  "#d96b27",
			stoneRough: 0.62,
			stoneMetal: 0.0,
			roofRough:  0.72,
			roofMetal:  0.0,
			trimRough:  0.32,
			trimMetal:  0.82,
			accRough:   0.35,
			accMetal:   0.10,
			accGlow:    0.55,
		}
	}
}

type mtmpNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	columnsX    int
	columnsZ    int
	steps       int
	damage      float64
	segments    int
	seed        int64
	stoneColor  [3]float64
	roofColor   [3]float64
	trimColor   [3]float64
	accentColor [3]float64
	palette     mtmpPalette
}

func mtmpNormalizeOptions(opts MeshTempleOptions) (mtmpNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mtmpDefaultPreset
	}
	switch preset {
	case "greek", "mayan", "egyptian", "asian", "ruined":
	default:
		return mtmpNormalizedOpts{}, fmt.Errorf("gen mesh temple: unsupported preset %q (want greek, mayan, egyptian, asian, or ruined)", opts.Preset)
	}

	if !mtmpIsFinite(opts.Length) || opts.Length <= 0 {
		return mtmpNormalizedOpts{}, fmt.Errorf("gen mesh temple: length must be finite and > 0, got %v", opts.Length)
	}
	if !mtmpIsFinite(opts.Width) || opts.Width <= 0 {
		return mtmpNormalizedOpts{}, fmt.Errorf("gen mesh temple: width must be finite and > 0, got %v", opts.Width)
	}
	if !mtmpIsFinite(opts.Height) || opts.Height <= 0 {
		return mtmpNormalizedOpts{}, fmt.Errorf("gen mesh temple: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.ColumnsX < mtmpMinColumnsX || opts.ColumnsX > mtmpMaxColumnsX {
		return mtmpNormalizedOpts{}, fmt.Errorf("gen mesh temple: columnsX must be in [%d, %d], got %d", mtmpMinColumnsX, mtmpMaxColumnsX, opts.ColumnsX)
	}
	if opts.ColumnsZ < mtmpMinColumnsZ || opts.ColumnsZ > mtmpMaxColumnsZ {
		return mtmpNormalizedOpts{}, fmt.Errorf("gen mesh temple: columnsZ must be in [%d, %d], got %d", mtmpMinColumnsZ, mtmpMaxColumnsZ, opts.ColumnsZ)
	}
	if opts.Steps < mtmpMinSteps || opts.Steps > mtmpMaxSteps {
		return mtmpNormalizedOpts{}, fmt.Errorf("gen mesh temple: steps must be in [%d, %d], got %d", mtmpMinSteps, mtmpMaxSteps, opts.Steps)
	}
	if !mtmpIsFinite(opts.Damage) || opts.Damage < 0 || opts.Damage > 1 {
		return mtmpNormalizedOpts{}, fmt.Errorf("gen mesh temple: damage must be finite and in [0, 1], got %v", opts.Damage)
	}
	if opts.Segments < mtmpMinSegments || opts.Segments > mtmpMaxSegments {
		return mtmpNormalizedOpts{}, fmt.Errorf("gen mesh temple: segments must be in [%d, %d], got %d", mtmpMinSegments, mtmpMaxSegments, opts.Segments)
	}

	pal := mtmpPresetPalette(preset)

	rawStone := strings.TrimSpace(opts.StoneColor)
	if rawStone == "" {
		rawStone = pal.stoneHex
	}
	stoneColor, err := mtmpParseHexRGBLinear(rawStone)
	if err != nil {
		return mtmpNormalizedOpts{}, diag.Usagef("-stone-color: %v", err)
	}

	rawRoof := strings.TrimSpace(opts.RoofColor)
	if rawRoof == "" {
		rawRoof = pal.roofHex
	}
	roofColor, err := mtmpParseHexRGBLinear(rawRoof)
	if err != nil {
		return mtmpNormalizedOpts{}, diag.Usagef("-roof-color: %v", err)
	}

	rawTrim := strings.TrimSpace(opts.TrimColor)
	if rawTrim == "" {
		rawTrim = pal.trimHex
	}
	trimColor, err := mtmpParseHexRGBLinear(rawTrim)
	if err != nil {
		return mtmpNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	rawAccent := strings.TrimSpace(opts.AccentColor)
	if rawAccent == "" {
		rawAccent = pal.accentHex
	}
	accentColor, err := mtmpParseHexRGBLinear(rawAccent)
	if err != nil {
		return mtmpNormalizedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	return mtmpNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		height:      opts.Height,
		columnsX:    opts.ColumnsX,
		columnsZ:    opts.ColumnsZ,
		steps:       opts.Steps,
		damage:      opts.Damage,
		segments:    opts.Segments,
		seed:        opts.Seed,
		stoneColor:  stoneColor,
		roofColor:   roofColor,
		trimColor:   trimColor,
		accentColor: accentColor,
		palette:     pal,
	}, nil
}

type mtmpBuckets struct {
	stone  *mtmpSubmesh
	roof   *mtmpSubmesh
	trim   *mtmpSubmesh
	accent *mtmpSubmesh
}

// BuildMeshTemple constructs a deterministic procedural temple landmark model with multi-material PBR groups.
func BuildMeshTemple(opts MeshTempleOptions) (*scenemodel.Built, MeshTempleReport, error) {
	cfg, err := mtmpNormalizeOptions(opts)
	if err != nil {
		return nil, MeshTempleReport{}, err
	}

	b := mtmpBuckets{
		stone:  &mtmpSubmesh{},
		roof:   &mtmpSubmesh{},
		trim:   &mtmpSubmesh{},
		accent: &mtmpSubmesh{},
	}
	rng := mtmpNewRNG(cfg.seed)

	switch cfg.preset {
	case "greek":
		mtmpBuildGreek(cfg, rng, b)
	case "mayan":
		mtmpBuildMayan(cfg, rng, b)
	case "egyptian":
		mtmpBuildEgyptian(cfg, rng, b)
	case "asian":
		mtmpBuildAsian(cfg, rng, b)
	case "ruined":
		mtmpBuildRuined(cfg, rng, b)
	}

	pal := cfg.palette
	var accEmissive math3d.Vec3
	if pal.accGlow > 0 {
		accEmissive = math3d.Vec3{
			X: float32(cfg.accentColor[0]) * pal.accGlow,
			Y: float32(cfg.accentColor[1]) * pal.accGlow,
			Z: float32(cfg.accentColor[2]) * pal.accGlow,
		}
	}

	entries := []struct {
		mesh *mtmpSubmesh
		mat  scenemodel.Material
	}{
		{
			mesh: b.stone,
			mat: scenemodel.Material{
				Name: "temple_stone",
				BaseColor: math3d.Vec4{
					X: float32(cfg.stoneColor[0]),
					Y: float32(cfg.stoneColor[1]),
					Z: float32(cfg.stoneColor[2]),
					W: 1.0,
				},
				Roughness: pal.stoneRough,
				Metallic:  pal.stoneMetal,
			},
		},
		{
			mesh: b.roof,
			mat: scenemodel.Material{
				Name: "temple_roof",
				BaseColor: math3d.Vec4{
					X: float32(cfg.roofColor[0]),
					Y: float32(cfg.roofColor[1]),
					Z: float32(cfg.roofColor[2]),
					W: 1.0,
				},
				Roughness: pal.roofRough,
				Metallic:  pal.roofMetal,
			},
		},
		{
			mesh: b.trim,
			mat: scenemodel.Material{
				Name: "temple_trim",
				BaseColor: math3d.Vec4{
					X: float32(cfg.trimColor[0]),
					Y: float32(cfg.trimColor[1]),
					Z: float32(cfg.trimColor[2]),
					W: 1.0,
				},
				Roughness: pal.trimRough,
				Metallic:  pal.trimMetal,
			},
		},
		{
			mesh: b.accent,
			mat: scenemodel.Material{
				Name: "temple_accent",
				BaseColor: math3d.Vec4{
					X: float32(cfg.accentColor[0]),
					Y: float32(cfg.accentColor[1]),
					Z: float32(cfg.accentColor[2]),
					W: 1.0,
				},
				Roughness: pal.accRough,
				Metallic:  pal.accMetal,
				Emissive:  accEmissive,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.mesh.positions,
				Normals:   e.mesh.normals,
				UVs:       e.mesh.uvs,
				Indices:   authorwinding.FaceOutward(e.mesh.positions, e.mesh.normals, e.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("temple")
	if err := root.AddChild(node); err != nil {
		return nil, MeshTempleReport{}, fmt.Errorf("gen mesh temple: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"temple": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "temple",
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

	rep := MeshTempleReport{
		Preset:    cfg.preset,
		Length:    cfg.length,
		Width:     cfg.width,
		Height:    cfg.height,
		ColumnsX:  cfg.columnsX,
		ColumnsZ:  cfg.columnsZ,
		Steps:     cfg.steps,
		Damage:    cfg.damage,
		Segments:  cfg.segments,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mtmpCleanVec3(bMin),
		BoundsMax: mtmpCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshTempleGLB generates a procedural temple landmark and writes it atomically to outPath.
func WriteMeshTempleGLB(outPath string, opts MeshTempleOptions) (MeshTempleReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshTempleReport{}, errors.New("gen mesh temple: output path is required")
	}

	built, rep, err := BuildMeshTemple(opts)
	if err != nil {
		return MeshTempleReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTempleReport{}, fmt.Errorf("gen mesh temple: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTempleReport{}, fmt.Errorf("gen mesh temple: mkdir: %w", err)
	}
	if err := mtmpWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTempleReport{}, fmt.Errorf("gen mesh temple: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mtmpSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mtmpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mtmpVec3 struct {
	x, y, z float64
}

func mtmpAdd(a, b mtmpVec3) mtmpVec3 { return mtmpVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mtmpSub(a, b mtmpVec3) mtmpVec3 { return mtmpVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mtmpScale(a mtmpVec3, s float64) mtmpVec3 { return mtmpVec3{a.x * s, a.y * s, a.z * s} }

func mtmpCross(a, b mtmpVec3) mtmpVec3 {
	return mtmpVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mtmpUnit(a mtmpVec3) mtmpVec3 {
	nx, ny, nz := mtmpNormalize3(a.x, a.y, a.z)
	return mtmpVec3{nx, ny, nz}
}

func mtmpOrthoBasis(axis mtmpVec3) (mtmpVec3, mtmpVec3, mtmpVec3) {
	w := mtmpUnit(axis)
	ref := mtmpVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mtmpVec3{1, 0, 0}
	}
	u := mtmpUnit(mtmpCross(ref, w))
	v := mtmpUnit(mtmpCross(w, u))
	return u, v, w
}

func (m *mtmpSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mtmpNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtmpSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mtmpSubmesh) AddFlatTri(a, b, c mtmpVec3, au, av, bu, bv, cu, cv float64) {
	n := mtmpUnit(mtmpCross(mtmpSub(b, a), mtmpSub(c, a)))
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, au, av)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, bu, bv)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, cu, cv)
	m.AddTri(ia, ib, ic)
}

func (m *mtmpSubmesh) AddQuad(a, b, c, d mtmpVec3, u0, v0, u1, v1 float64) {
	n := mtmpUnit(mtmpCross(mtmpSub(b, a), mtmpSub(c, a)))
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

// mtmpAddBoxY adds an axis-aligned box spanning [y0, y1] centered at (cx, cz) with full widths (sx, sz).
func mtmpAddBoxY(m *mtmpSubmesh, cx, y0, y1, cz, sx, sz float64) {
	if sx <= 1e-6 || sz <= 1e-6 || y1 <= y0+1e-6 {
		return
	}
	hx, hz := sx*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	z0, z1 := cz-hz, cz+hz
	dy := y1 - y0

	// Top (+Y)
	m.AddQuad(mtmpVec3{x0, y1, z1}, mtmpVec3{x1, y1, z1}, mtmpVec3{x1, y1, z0}, mtmpVec3{x0, y1, z0}, 0, 0, sx, sz)
	// Bottom (-Y)
	m.AddQuad(mtmpVec3{x0, y0, z0}, mtmpVec3{x1, y0, z0}, mtmpVec3{x1, y0, z1}, mtmpVec3{x0, y0, z1}, 0, 0, sx, sz)
	// Front (+Z)
	m.AddQuad(mtmpVec3{x0, y0, z1}, mtmpVec3{x1, y0, z1}, mtmpVec3{x1, y1, z1}, mtmpVec3{x0, y1, z1}, 0, 0, sx, dy)
	// Back (-Z)
	m.AddQuad(mtmpVec3{x1, y0, z0}, mtmpVec3{x0, y0, z0}, mtmpVec3{x0, y1, z0}, mtmpVec3{x1, y1, z0}, 0, 0, sx, dy)
	// Right (+X)
	m.AddQuad(mtmpVec3{x1, y0, z1}, mtmpVec3{x1, y0, z0}, mtmpVec3{x1, y1, z0}, mtmpVec3{x1, y1, z1}, 0, 0, sz, dy)
	// Left (-X)
	m.AddQuad(mtmpVec3{x0, y0, z0}, mtmpVec3{x0, y0, z1}, mtmpVec3{x0, y1, z1}, mtmpVec3{x0, y1, z0}, 0, 0, sz, dy)
}

// mtmpAddFrustumBox adds a battered/tapered rectangular prism from y0 (sx0 x sz0) to y1 (sx1 x sz1).
func mtmpAddFrustumBox(m *mtmpSubmesh, cx, y0, y1, cz, sx0, sz0, sx1, sz1 float64) {
	if y1 <= y0+1e-6 || (sx0 <= 1e-6 && sx1 <= 1e-6) || (sz0 <= 1e-6 && sz1 <= 1e-6) {
		return
	}
	b0 := mtmpVec3{cx - sx0*0.5, y0, cz - sz0*0.5}
	b1 := mtmpVec3{cx + sx0*0.5, y0, cz - sz0*0.5}
	b2 := mtmpVec3{cx + sx0*0.5, y0, cz + sz0*0.5}
	b3 := mtmpVec3{cx - sx0*0.5, y0, cz + sz0*0.5}

	t0 := mtmpVec3{cx - sx1*0.5, y1, cz - sz1*0.5}
	t1 := mtmpVec3{cx + sx1*0.5, y1, cz - sz1*0.5}
	t2 := mtmpVec3{cx + sx1*0.5, y1, cz + sz1*0.5}
	t3 := mtmpVec3{cx - sx1*0.5, y1, cz + sz1*0.5}

	dy := y1 - y0
	avgX := 0.5 * (sx0 + sx1)
	avgZ := 0.5 * (sz0 + sz1)

	if sx1 > 1e-6 && sz1 > 1e-6 {
		m.AddQuad(t3, t2, t1, t0, 0, 0, sx1, sz1) // Top (+Y)
	}
	if sx0 > 1e-6 && sz0 > 1e-6 {
		m.AddQuad(b0, b1, b2, b3, 0, 0, sx0, sz0) // Bottom (-Y)
	}
	m.AddQuad(b3, b2, t2, t3, 0, 0, avgX, dy) // Front (+Z)
	m.AddQuad(b1, b0, t0, t1, 0, 0, avgX, dy) // Back (-Z)
	m.AddQuad(b2, b1, t1, t2, 0, 0, avgZ, dy) // Right (+X)
	m.AddQuad(b0, b3, t3, t0, 0, 0, avgZ, dy) // Left (-X)
}

// mtmpAddPyramid adds a 4-sided pyramid from base (sx x sz) at y0 to apex at (cx, y1, cz).
func mtmpAddPyramid(m *mtmpSubmesh, cx, y0, y1, cz, sx, sz float64) {
	if sx <= 1e-6 || sz <= 1e-6 || y1 <= y0+1e-6 {
		return
	}
	b0 := mtmpVec3{cx - sx*0.5, y0, cz - sz*0.5}
	b1 := mtmpVec3{cx + sx*0.5, y0, cz - sz*0.5}
	b2 := mtmpVec3{cx + sx*0.5, y0, cz + sz*0.5}
	b3 := mtmpVec3{cx - sx*0.5, y0, cz + sz*0.5}
	apex := mtmpVec3{cx, y1, cz}

	m.AddQuad(b0, b1, b2, b3, 0, 0, sx, sz)
	m.AddFlatTri(b3, b2, apex, 0, 0, sx, 0, sx*0.5, y1-y0)
	m.AddFlatTri(b2, b1, apex, 0, 0, sz, 0, sz*0.5, y1-y0)
	m.AddFlatTri(b1, b0, apex, 0, 0, sx, 0, sx*0.5, y1-y0)
	m.AddFlatTri(b0, b3, apex, 0, 0, sz, 0, sz*0.5, y1-y0)
}

// mtmpAddGablePrism adds a triangular gable prism along Z from z0 to z1 with ridge along X = cx.
func mtmpAddGablePrism(m *mtmpSubmesh, cx, yBase, yPeak, z0, z1, halfW float64) {
	if halfW <= 1e-6 || yPeak <= yBase+1e-6 || z1 <= z0+1e-6 {
		return
	}
	fl := mtmpVec3{cx - halfW, yBase, z1}
	fr := mtmpVec3{cx + halfW, yBase, z1}
	fp := mtmpVec3{cx, yPeak, z1}

	bl := mtmpVec3{cx - halfW, yBase, z0}
	br := mtmpVec3{cx + halfW, yBase, z0}
	bp := mtmpVec3{cx, yPeak, z0}

	dz := z1 - z0
	slope := math.Hypot(halfW, yPeak-yBase)

	// Front (+Z) and back (-Z) triangular tympanums.
	m.AddFlatTri(fl, fr, fp, 0, 0, 2*halfW, 0, halfW, yPeak-yBase)
	m.AddFlatTri(br, bl, bp, 0, 0, 2*halfW, 0, halfW, yPeak-yBase)
	// Bottom soffit (-Y).
	m.AddQuad(bl, br, fr, fl, 0, 0, 2*halfW, dz)
	// Right slope (+X, +Y) and left slope (-X, +Y).
	m.AddQuad(fr, br, bp, fp, 0, 0, dz, slope)
	m.AddQuad(bl, fl, fp, bp, 0, 0, dz, slope)
}

// mtmpAddFlutedColumn adds a vertical classical column shaft with optional fluting, taper, and caps.
func mtmpAddFlutedColumn(m *mtmpSubmesh, cx, cz, y0, y1, r0, r1 float64, segs, flutes int, fluteAmp float64, capBottom, capTop bool) {
	if y1 <= y0+1e-6 || segs < 3 || (r0 <= 1e-6 && r1 <= 1e-6) {
		return
	}
	dy := y1 - y0
	dr := r1 - r0
	lenM := math.Hypot(dy, dr)
	nr := dy / lenM
	ny := -dr / lenM

	evalR := func(baseR, theta float64) float64 {
		r := baseR
		if flutes > 0 && fluteAmp != 0 {
			r -= fluteAmp * (0.5 + 0.5*math.Cos(float64(flutes)*theta))
		}
		if r < 1e-5 {
			r = 1e-5
		}
		return r
	}

	for s := 0; s < segs; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(segs)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
		u0 := float64(s) / float64(segs)
		u1 := float64(s+1) / float64(segs)

		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		rb0, rb1 := evalR(r0, t0), evalR(r0, t1)
		rt0, rt1 := evalR(r1, t0), evalR(r1, t1)

		n0x, n0y, n0z := mtmpNormalize3(nr*c0, ny, nr*s0)
		n1x, n1y, n1z := mtmpNormalize3(nr*c1, ny, nr*s1)

		va := m.AddVertex(cx+rb0*c0, y0, cz+rb0*s0, n0x, n0y, n0z, u0, 0)
		vb := m.AddVertex(cx+rb1*c1, y0, cz+rb1*s1, n1x, n1y, n1z, u1, 0)
		vc := m.AddVertex(cx+rt1*c1, y1, cz+rt1*s1, n1x, n1y, n1z, u1, dy)
		vd := m.AddVertex(cx+rt0*c0, y1, cz+rt0*s0, n0x, n0y, n0z, u0, dy)

		// Outward winding around +Y (theta goes +X -> +Z, so (a -> d -> c) is outward).
		m.AddTri(va, vd, vc)
		m.AddTri(va, vc, vb)
	}

	if capBottom && r0 > 1e-6 {
		center := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segs)
			r := evalR(r0, t)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+r*c, y0, cz+r*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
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
			r := evalR(r1, t)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+r*c, y1, cz+r*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segs; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

// mtmpAddCylinderOriented adds a cylinder or frustum along p0 -> p1 with outward normals and UVs.
func mtmpAddCylinderOriented(m *mtmpSubmesh, p0, p1 mtmpVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mtmpSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mtmpOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mtmpVec3, rad, angle float64) mtmpVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mtmpAdd(base, mtmpAdd(mtmpScale(uAxis, rad*c), mtmpScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mtmpVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mtmpAdd(mtmpScale(uAxis, c), mtmpScale(vAxis, s))
		return mtmpUnit(mtmpAdd(mtmpScale(radDir, nr), mtmpScale(wAxis, nw)))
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
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, length)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, length)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mtmpScale(wAxis, -1)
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

// mtmpAddOctahedron adds a faceted crystal/finial octahedron centered at (cx, cy, cz).
func mtmpAddOctahedron(m *mtmpSubmesh, cx, cy, cz, rx, ry, rz float64) {
	top := mtmpVec3{cx, cy + ry, cz}
	bot := mtmpVec3{cx, cy - ry, cz}
	px := mtmpVec3{cx + rx, cy, cz}
	nx := mtmpVec3{cx - rx, cy, cz}
	pz := mtmpVec3{cx, cy, cz + rz}
	nz := mtmpVec3{cx, cy, cz - rz}

	// Upper 4 faces.
	m.AddFlatTri(pz, px, top, 0, 0, 1, 0, 0.5, 1)
	m.AddFlatTri(px, nz, top, 0, 0, 1, 0, 0.5, 1)
	m.AddFlatTri(nz, nx, top, 0, 0, 1, 0, 0.5, 1)
	m.AddFlatTri(nx, pz, top, 0, 0, 1, 0, 0.5, 1)
	// Lower 4 faces.
	m.AddFlatTri(px, pz, bot, 0, 0, 1, 0, 0.5, 1)
	m.AddFlatTri(nz, px, bot, 0, 0, 1, 0, 0.5, 1)
	m.AddFlatTri(nx, nz, bot, 0, 0, 1, 0, 0.5, 1)
	m.AddFlatTri(pz, nx, bot, 0, 0, 1, 0, 0.5, 1)
}

// mtmpAddStylobate builds a stepped crepidoma/stylobate platform from Y = 0 to yTop.
func mtmpAddStylobate(m *mtmpSubmesh, w, l, yTop float64, steps int, insetFrac float64) (topW, topL float64) {
	if steps < 1 {
		steps = 1
	}
	stepH := yTop / float64(steps)
	maxInsetW := w * insetFrac
	maxInsetL := l * insetFrac
	for i := 0; i < steps; i++ {
		t := 0.0
		if steps > 1 {
			t = float64(i) / float64(steps-1)
		}
		sw := w - maxInsetW*t
		sl := l - maxInsetL*t
		mtmpAddBoxY(m, 0, float64(i)*stepH, float64(i+1)*stepH, 0, sw, sl)
		topW, topL = sw, sl
	}
	return topW, topL
}

// mtmpAddClassicalColumn builds a complete Doric/Ionic column with plinth, fluted shaft, echinus, and abacus.
func mtmpAddClassicalColumn(m *mtmpSubmesh, cx, cz, yBase, yTop, rBase float64, segs int) {
	h := yTop - yBase
	if h <= 1e-4 {
		return
	}
	plinthH := math.Min(h*0.06, rBase*0.55)
	capH := math.Min(h*0.09, rBase*0.85)
	shaftY0 := yBase + plinthH
	shaftY1 := yTop - capH
	if shaftY1 <= shaftY0+1e-4 {
		mtmpAddFlutedColumn(m, cx, cz, yBase, yTop, rBase, rBase*0.88, segs, 0, 0, true, true)
		return
	}

	// Square plinth + torus base ring.
	mtmpAddBoxY(m, cx, yBase, yBase+plinthH*0.55, cz, rBase*2.45, rBase*2.45)
	mtmpAddFlutedColumn(m, cx, cz, yBase+plinthH*0.55, shaftY0, rBase*1.16, rBase*1.04, segs, 0, 0, false, true)

	// Fluted tapered shaft.
	flutes := 0
	fluteAmp := 0.0
	if segs >= 12 {
		flutes = segs / 2
		if flutes > 16 {
			flutes = 16
		}
		fluteAmp = rBase * 0.06
	}
	mtmpAddFlutedColumn(m, cx, cz, shaftY0, shaftY1, rBase, rBase*0.82, segs, flutes, fluteAmp, false, false)

	// Echinus + square abacus capital.
	echinusY1 := shaftY1 + capH*0.52
	mtmpAddFlutedColumn(m, cx, cz, shaftY1, echinusY1, rBase*0.84, rBase*1.18, segs, 0, 0, true, false)
	mtmpAddBoxY(m, cx, echinusY1, yTop, cz, rBase*2.45, rBase*2.45)
}

// mtmpAddBrazier adds a tripod ritual incense/ember brazier grounded at yBase.
func mtmpAddBrazier(trim, accent *mtmpSubmesh, cx, yBase, cz, radius, height float64, segs int) {
	bSegs := segs
	if bSegs > 16 {
		bSegs = 16
	}
	if bSegs < 6 {
		bSegs = 6
	}
	bowlY0 := yBase + height*0.42
	bowlY1 := yBase + height*0.86

	// Grounded tripod foot pads and three angled legs.
	footH := math.Max(height*0.05, radius*0.12)
	for i := 0; i < 3; i++ {
		a := 2.0*math.Pi*float64(i)/3.0 + math.Pi/6.0
		fx := cx + radius*0.92*math.Cos(a)
		fz := cz + radius*0.92*math.Sin(a)
		mtmpAddFlutedColumn(trim, fx, fz, yBase, yBase+footH, radius*0.15, radius*0.13, 6, 0, 0, true, true)
		p0 := mtmpVec3{fx, yBase + footH, fz}
		p1 := mtmpVec3{cx + radius*0.55*math.Cos(a), bowlY0 + height*0.12, cz + radius*0.55*math.Sin(a)}
		mtmpAddCylinderOriented(trim, p0, p1, radius*0.11, radius*0.09, 6, 0, false, true, true)
	}
	// Bronze basin + lip.
	mtmpAddFlutedColumn(trim, cx, cz, bowlY0, bowlY1, radius*0.52, radius, bSegs, 0, 0, true, true)
	mtmpAddFlutedColumn(trim, cx, cz, bowlY1*0.97, bowlY1+height*0.06, radius*1.08, radius*1.08, bSegs, 0, 0, true, true)
	// Glowing ember/incense mound.
	mtmpAddFlutedColumn(accent, cx, cz, bowlY1, yBase+height, radius*0.78, radius*0.20, bSegs, 0, 0, false, true)
}

// mtmpBuildGreek builds a Parthenon-inspired peripteral Greek temple:
// stepped marble stylobate, peristyle ring of fluted Doric columns, interior cella sanctuary,
// entablature with triglyph frieze, triangular pediments, and ribbed terracotta roof.
func mtmpBuildGreek(cfg mtmpNormalizedOpts, rng *mtmpRNG, b mtmpBuckets) {
	W, L, H := cfg.width, cfg.length, cfg.height
	yPlat := H * 0.14
	yColTop := H * 0.68
	yEntabTop := H * 0.80
	yPeak := H

	topW, topL := mtmpAddStylobate(b.stone, W, L, yPlat, cfg.steps, 0.12)

	// Peristyle column ring.
	marginX := math.Min(topW*0.09, topL*0.09)
	colSpanX := topW - 2*marginX
	colSpanZ := topL - 2*marginX
	stepX := colSpanX / float64(cfg.columnsX-1)
	stepZ := colSpanZ / float64(cfg.columnsZ-1)
	colR := math.Min(math.Min(stepX, stepZ)*0.24, math.Min(topW, topL)*0.055)
	if colR < 0.08 {
		colR = 0.08
	}

	placePeristyleCol := func(cx, cz float64) {
		if cfg.damage > 0 && rng.Float64() < cfg.damage*0.35 {
			snapH := yPlat + (yColTop-yPlat)*(0.30+0.50*rng.Float64())
			mtmpAddFlutedColumn(b.stone, cx, cz, yPlat, snapH, colR, colR*0.88, cfg.segments, 8, colR*0.05, true, true)
			return
		}
		mtmpAddClassicalColumn(b.stone, cx, cz, yPlat, yColTop, colR, cfg.segments)
	}

	for ix := 0; ix < cfg.columnsX; ix++ {
		cx := -colSpanX*0.5 + float64(ix)*stepX
		placePeristyleCol(cx, colSpanZ*0.5)
		placePeristyleCol(cx, -colSpanZ*0.5)
	}
	for iz := 1; iz < cfg.columnsZ-1; iz++ {
		cz := -colSpanZ*0.5 + float64(iz)*stepZ
		placePeristyleCol(-colSpanX*0.5, cz)
		placePeristyleCol(colSpanX*0.5, cz)
	}

	// Interior cella sanctuary walls with recessed front bronze double doors.
	cellaW := colSpanX * 0.56
	cellaL := colSpanZ * 0.62
	wallT := math.Max(colR*0.85, 0.18)
	cellaH := yColTop - 0.02*(yColTop-yPlat)
	// Rear wall, left wall, right wall.
	mtmpAddBoxY(b.stone, 0, yPlat, cellaH, -cellaL*0.5+wallT*0.5, cellaW, wallT)
	mtmpAddBoxY(b.stone, -cellaW*0.5+wallT*0.5, yPlat, cellaH, 0, wallT, cellaL)
	mtmpAddBoxY(b.stone, cellaW*0.5-wallT*0.5, yPlat, cellaH, 0, wallT, cellaL)
	// Front pronaos doorway walls + lintel + gilded bronze doors.
	doorW := cellaW * 0.36
	doorH := (cellaH - yPlat) * 0.72
	sideW := (cellaW - doorW) * 0.5
	frontZ := cellaL*0.5 - wallT*0.5
	mtmpAddBoxY(b.stone, -(doorW*0.5 + sideW*0.5), yPlat, cellaH, frontZ, sideW, wallT)
	mtmpAddBoxY(b.stone, doorW*0.5+sideW*0.5, yPlat, cellaH, frontZ, sideW, wallT)
	mtmpAddBoxY(b.stone, 0, yPlat+doorH, cellaH, frontZ, doorW, wallT)
	// Bronze door frame & twin leaves.
	mtmpAddBoxY(b.trim, 0, yPlat, yPlat+doorH, frontZ-wallT*0.15, doorW*0.94, wallT*0.35)
	mtmpAddBoxY(b.trim, -doorW*0.5, yPlat, yPlat+doorH+wallT*0.3, frontZ+wallT*0.35, wallT*0.35, wallT*0.4)
	mtmpAddBoxY(b.trim, doorW*0.5, yPlat, yPlat+doorH+wallT*0.3, frontZ+wallT*0.35, wallT*0.35, wallT*0.4)
	mtmpAddBoxY(b.trim, 0, yPlat+doorH, yPlat+doorH+wallT*0.35, frontZ+wallT*0.35, doorW+wallT*0.7, wallT*0.45)

	// Votive braziers flanking the pronaos entrance.
	brazierR := math.Min(colR*0.95, 0.32)
	brazierH := math.Min((yColTop-yPlat)*0.28, 1.25)
	mtmpAddBrazier(b.trim, b.accent, -doorW*0.72, yPlat, frontZ+colSpanZ*0.10, brazierR, brazierH, cfg.segments)
	mtmpAddBrazier(b.trim, b.accent, doorW*0.72, yPlat, frontZ+colSpanZ*0.10, brazierR, brazierH, cfg.segments)

	// Entablature: architrave + frieze with triglyph trim blocks + overhanging cornice.
	entabW := colSpanX + colR*2.8
	entabL := colSpanZ + colR*2.8
	archY1 := yColTop + (yEntabTop-yColTop)*0.38
	friezeY1 := yColTop + (yEntabTop-yColTop)*0.78
	mtmpAddBoxY(b.stone, 0, yColTop, archY1, 0, entabW, entabL)
	mtmpAddBoxY(b.stone, 0, archY1, friezeY1, 0, entabW*0.985, entabL*0.985)
	// Overhanging geison cornice.
	cornW := entabW * 1.05
	cornL := entabL * 1.05
	mtmpAddBoxY(b.stone, 0, friezeY1, yEntabTop, 0, cornW, cornL)

	// Triglyph relief blocks along front, back, and flanks.
	trigW := colR * 0.45
	trigD := colR * 0.14
	for ix := 0; ix < cfg.columnsX; ix++ {
		tx := -colSpanX*0.5 + float64(ix)*stepX
		mtmpAddBoxY(b.trim, tx, archY1+0.02, friezeY1-0.02, entabL*0.5, trigW, trigD)
		mtmpAddBoxY(b.trim, tx, archY1+0.02, friezeY1-0.02, -entabL*0.5, trigW, trigD)
	}
	for iz := 0; iz < cfg.columnsZ; iz++ {
		tz := -colSpanZ*0.5 + float64(iz)*stepZ
		mtmpAddBoxY(b.trim, entabW*0.5, archY1+0.02, friezeY1-0.02, tz, trigD, trigW)
		mtmpAddBoxY(b.trim, -entabW*0.5, archY1+0.02, friezeY1-0.02, tz, trigD, trigW)
	}

	// Triangular gable pediments (stone tympanum) and pitched terracotta roof deck.
	roofOverX := cornW * 0.525
	roofHalfL := cornL * 0.515
	pedimentPeak := yPeak - (yPeak-yEntabTop)*0.12
	mtmpAddGablePrism(b.stone, 0, yEntabTop, pedimentPeak, -cornL*0.485, cornL*0.485, cornW*0.49)

	// Terracotta roof slab resting atop the pediment slopes.
	roofThick := math.Max((yPeak-yEntabTop)*0.14, 0.12)
	mtmpAddGablePrism(b.roof, 0, yEntabTop+roofThick*0.25, yPeak-roofThick*0.18, -roofHalfL, roofHalfL, roofOverX)

	// Ridge beam and acroteria apex ornaments reaching exact Y = H.
	mtmpAddBoxY(b.trim, 0, yPeak-roofThick*0.55, yPeak-roofThick*0.12, 0, roofThick*0.9, roofHalfL*2.02)
	acroR := math.Min(colR*0.65, roofThick*1.4)
	mtmpAddOctahedron(b.trim, 0, yPeak-acroR, roofHalfL*0.96, acroR*0.75, acroR, acroR*0.55)
	mtmpAddOctahedron(b.trim, 0, yPeak-acroR, -roofHalfL*0.96, acroR*0.75, acroR, acroR*0.55)
}

// mtmpBuildMayan builds a Mesoamerican stepped jungle pyramid sanctuary:
// terraced limestone pyramid tiers, grand central staircase with feathered-serpent balustrades,
// jade-inlaid upper sanctuary chamber, perforated Mayan roof comb, and mossy jungle accents.
func mtmpBuildMayan(cfg mtmpNormalizedOpts, rng *mtmpRNG, b mtmpBuckets) {
	W, L, H := cfg.width, cfg.length, cfg.height
	tiers := cfg.steps
	if tiers < 2 {
		tiers = 2
	}
	ySummit := H * 0.62
	tierH := ySummit / float64(tiers)

	// Stepped battered limestone pyramid tiers with recessed tablero trim bands.
	topW, topL := W, L
	for i := 0; i < tiers; i++ {
		t0 := float64(i) / float64(tiers)
		t1 := float64(i+1) / float64(tiers)
		w0 := W * (1.0 - 0.54*t0)
		l0 := L * (1.0 - 0.54*t0)
		w1 := W * (1.0 - 0.54*t1)
		l1 := L * (1.0 - 0.54*t1)
		y0 := float64(i) * tierH
		y1 := float64(i+1) * tierH

		// Battered talud wall.
		mtmpAddFrustumBox(b.stone, 0, y0, y1-tierH*0.16, 0, w0, l0, w0*0.94, l0*0.94)
		// Upper tablero molding band (jade/carved trim) and terrace cap.
		mtmpAddBoxY(b.trim, 0, y1-tierH*0.16, y1-tierH*0.06, 0, w0*0.96, l0*0.96)
		mtmpAddBoxY(b.stone, 0, y1-tierH*0.06, y1, 0, w0*0.95, l0*0.95)
		topW, topL = w1, l1
	}
	if topW < W*0.36 {
		topW = W * 0.36
	}
	if topL < L*0.36 {
		topL = L * 0.36
	}

	// Grand central staircase climbing +Z face from Y = 0 to ySummit.
	stairW := math.Min(W*0.30, topW*0.62)
	zBottom := L * 0.52
	zTop := topL * 0.44
	numStairs := tiers * 4
	if numStairs < 8 {
		numStairs = 8
	}
	if numStairs > 36 {
		numStairs = 36
	}
	rise := ySummit / float64(numStairs)
	run := (zBottom - zTop) / float64(numStairs)
	for s := 0; s < numStairs; s++ {
		sy1 := float64(s+1) * rise
		szFront := zBottom - float64(s)*run
		szBack := zTop
		if szFront <= szBack+0.02 {
			continue
		}
		mtmpAddBoxY(b.stone, 0, float64(s)*rise, sy1, 0.5*(szFront+szBack), stairW, szFront-szBack)
	}

	// Flanking serpent balustrades (alfardas) with carved serpent heads at ground level.
	balW := stairW * 0.16
	for _, sign := range []float64{-1, 1} {
		bx := sign * (stairW*0.5 + balW*0.5)
		// Sloped ramp built as stepped stone segments along the staircase.
		segCount := tiers * 2
		for s := 0; s < segCount; s++ {
			f0 := float64(s) / float64(segCount)
			f1 := float64(s+1) / float64(segCount)
			sy0 := f0 * ySummit
			sy1 := f1*ySummit + rise*1.4
			sz0 := zBottom - f0*(zBottom-zTop)
			sz1 := zBottom - f1*(zBottom-zTop)
			mtmpAddBoxY(b.stone, bx, sy0, sy1, 0.5*(sz0+sz1), balW, math.Abs(sz0-sz1)+balW*0.6)
		}
		// Ground-level feathered-serpent head block + jade eye/crest accents.
		headH := math.Min(tierH*0.85, 1.1)
		headL := balW * 2.1
		mtmpAddBoxY(b.stone, bx, 0, headH, zBottom+headL*0.42, balW*1.35, headL)
		mtmpAddBoxY(b.trim, bx, headH*0.45, headH*0.82, zBottom+headL*0.88, balW*1.45, headL*0.24)
		mtmpAddBoxY(b.accent, bx, headH*0.82, headH*1.12, zBottom+headL*0.35, balW*1.1, headL*0.75)
	}

	// Upper sanctuary chamber on the summit terrace.
	sanW := topW * 0.78
	sanL := topL * 0.72
	sanY0 := ySummit
	sanY1 := H * 0.84
	wallT := math.Max(math.Min(sanW, sanL)*0.16, 0.25)
	doorW := sanW * 0.34
	doorH := (sanY1 - sanY0) * 0.68
	sideW := (sanW - doorW) * 0.5

	// Rear, left, right walls.
	mtmpAddBoxY(b.stone, 0, sanY0, sanY1, -sanL*0.5+wallT*0.5, sanW, wallT)
	mtmpAddBoxY(b.stone, -sanW*0.5+wallT*0.5, sanY0, sanY1, 0, wallT, sanL)
	mtmpAddBoxY(b.stone, sanW*0.5-wallT*0.5, sanY0, sanY1, 0, wallT, sanL)
	// Front portal piers + carved jade lintel.
	frontZ := sanL*0.5 - wallT*0.5
	mtmpAddBoxY(b.stone, -(doorW*0.5 + sideW*0.5), sanY0, sanY1, frontZ, sideW, wallT)
	mtmpAddBoxY(b.stone, doorW*0.5+sideW*0.5, sanY0, sanY1, frontZ, sideW, wallT)
	mtmpAddBoxY(b.trim, 0, sanY0+doorH, sanY0+doorH+wallT*0.55, frontZ+wallT*0.08, doorW+wallT*0.9, wallT*1.15)
	mtmpAddBoxY(b.stone, 0, sanY0+doorH+wallT*0.55, sanY1, frontZ, doorW, wallT)

	// Upper roof cornice slab.
	cornY1 := sanY1 + (H-sanY1)*0.22
	mtmpAddFrustumBox(b.roof, 0, sanY1, cornY1, 0, sanW*1.08, sanL*1.08, sanW*1.02, sanL*1.02)

	// Perforated Mayan roof comb (cresteria) rising to exact Y = H.
	combBaseY := cornY1
	combTopY := H
	combW := sanW * 0.86
	combD := wallT * 1.15
	piers := cfg.columnsX
	if piers < 3 {
		piers = 3
	}
	if piers > 9 {
		piers = 9
	}
	pierW := combW / float64(piers*2-1)
	for i := 0; i < piers; i++ {
		px := -combW*0.5 + pierW*0.5 + float64(i*2)*pierW
		// Taper outer piers slightly for stepped Mayan crest silhouette.
		distFrac := math.Abs(px) / (combW * 0.5)
		pTop := combTopY - (combTopY-combBaseY)*0.22*distFrac
		mtmpAddBoxY(b.roof, px, combBaseY, pTop, 0, pierW*0.92, combD)
	}
	// Horizontal comb lintel bars & crest cap reaching exact Y = H.
	midCombY := combBaseY + (combTopY-combBaseY)*0.48
	mtmpAddBoxY(b.trim, 0, midCombY-0.08, midCombY+0.08, 0, combW*0.96, combD*1.12)
	mtmpAddBoxY(b.roof, 0, combTopY-math.Max((combTopY-combBaseY)*0.14, 0.12), combTopY, 0, combW*0.62, combD*1.05)

	// Mossy jungle overgrowth clusters on terrace corners (deterministic via seed).
	mossCount := tiers*2 + int(cfg.damage*8)
	for i := 0; i < mossCount; i++ {
		tierIdx := i % tiers
		t0 := float64(tierIdx) / float64(tiers)
		tw := W * (1.0 - 0.54*t0) * 0.45
		tl := L * (1.0 - 0.54*t0) * 0.45
		sx := 0.35 + rng.Float64()*0.55
		sz := 0.35 + rng.Float64()*0.55
		sh := 0.14 + rng.Float64()*0.22
		mx := (rng.Float64()*2 - 1) * tw
		mz := (rng.Float64()*2 - 1) * tl
		my := float64(tierIdx+1) * tierH
		mtmpAddBoxY(b.accent, mx, my, my+sh, mz, sx, sz)
	}
}

// mtmpBuildEgyptian builds an Egyptian pylon sandstone temple:
// twin battered trapezoidal gateway pylons flanking a monumental portal, twin front obelisks,
// open courtyard colonnade, and enclosed inner hypostyle sanctuary.
func mtmpBuildEgyptian(cfg mtmpNormalizedOpts, rng *mtmpRNG, b mtmpBuckets) {
	W, L, H := cfg.width, cfg.length, cfg.height
	yPlat := H * 0.08

	// Low stepped sandstone foundation plinth.
	topW, topL := mtmpAddStylobate(b.stone, W, L, yPlat, cfg.steps, 0.05)

	// Twin battered trapezoidal gateway pylons at front (+Z).
	pylonZ := topL * 0.30
	pylonD := math.Min(topL*0.18, W*0.24)
	portalW := topW * 0.22
	pylonW := (topW - portalW) * 0.5
	pylonTopY := H * 0.94
	corniceTopY := H

	for _, sign := range []float64{-1, 1} {
		px := sign * (portalW*0.5 + pylonW*0.5)
		// Battered trapezoidal tower shaft.
		mtmpAddFrustumBox(b.stone, px, yPlat, pylonTopY, pylonZ, pylonW, pylonD, pylonW*0.78, pylonD*0.66)
		// Gilded torus molding collar + overhanging cavetto cornice reaching exact Y = H.
		mtmpAddBoxY(b.trim, px, pylonTopY-H*0.025, pylonTopY, pylonZ, pylonW*0.81, pylonD*0.69)
		mtmpAddFrustumBox(b.roof, px, pylonTopY, corniceTopY, pylonZ, pylonW*0.79, pylonD*0.67, pylonW*0.88, pylonD*0.76)
		// Lapis lazuli carved relief frieze band on front face.
		mtmpAddBoxY(b.accent, px, yPlat+(pylonTopY-yPlat)*0.68, yPlat+(pylonTopY-yPlat)*0.76, pylonZ+pylonD*0.38, pylonW*0.66, pylonD*0.08)
		// Recessed flagpole grooves (gold trim vertical strips).
		mtmpAddBoxY(b.trim, px-pylonW*0.16, yPlat, pylonTopY*0.86, pylonZ+pylonD*0.42, pylonW*0.05, pylonD*0.08)
		mtmpAddBoxY(b.trim, px+pylonW*0.16, yPlat, pylonTopY*0.86, pylonZ+pylonD*0.42, pylonW*0.05, pylonD*0.08)
	}

	// Monumental central portal lintel bridge + winged-sun gilded doorway.
	portalH := yPlat + (pylonTopY-yPlat)*0.56
	lintelTop := portalH + (pylonTopY-yPlat)*0.15
	mtmpAddBoxY(b.stone, 0, portalH, lintelTop, pylonZ, portalW*1.08, pylonD*0.78)
	mtmpAddBoxY(b.trim, 0, portalH-0.08, portalH+0.12, pylonZ+pylonD*0.40, portalW*1.12, pylonD*0.10)
	mtmpAddBoxY(b.accent, 0, portalH+0.12, lintelTop-0.08, pylonZ+pylonD*0.40, portalW*0.90, pylonD*0.08)

	// Twin monolithic obelisks standing in front of the pylons.
	obZ := topL*0.46 - pylonD*0.10
	obBaseW := math.Min(pylonW*0.26, topL*0.08)
	obH := H * 0.78
	for _, sign := range []float64{-1, 1} {
		ox := sign * (portalW*0.5 + pylonW*0.42)
		pedH := yPlat + H*0.10
		shaftTop := yPlat + obH*0.86
		mtmpAddBoxY(b.stone, ox, yPlat, pedH, obZ, obBaseW*1.45, obBaseW*1.45)
		mtmpAddFrustumBox(b.stone, ox, pedH, shaftTop, obZ, obBaseW, obBaseW, obBaseW*0.58, obBaseW*0.58)
		// Lapis cartouche band + gilded gold pyramidion tip.
		mtmpAddBoxY(b.accent, ox, pedH+(shaftTop-pedH)*0.72, pedH+(shaftTop-pedH)*0.80, obZ, obBaseW*0.70, obBaseW*0.70)
		mtmpAddPyramid(b.trim, ox, shaftTop, yPlat+obH, obZ, obBaseW*0.58, obBaseW*0.58)
	}

	// Open courtyard colonnade behind the pylons.
	courtZStart := pylonZ - pylonD*0.65
	sancZFront := -topL * 0.08
	courtLen := courtZStart - sancZFront
	colTopY := yPlat + (H-yPlat)*0.56
	courtCols := cfg.columnsZ / 2
	if courtCols < 2 {
		courtCols = 2
	}
	colR := math.Min(topW*0.048, courtLen/float64(courtCols*3))
	if colR < 0.10 {
		colR = 0.10
	}
	colX := topW * 0.36
	for i := 0; i < courtCols; i++ {
		t := 0.5
		if courtCols > 1 {
			t = float64(i) / float64(courtCols-1)
		}
		cz := sancZFront + colR*2.0 + t*(courtLen-colR*4.0)
		for _, sign := range []float64{-1, 1} {
			cx := sign * colX
			if cfg.damage > 0 && rng.Float64() < cfg.damage*0.3 {
				mtmpAddFlutedColumn(b.stone, cx, cz, yPlat, yPlat+(colTopY-yPlat)*0.55, colR, colR*0.9, cfg.segments, 0, 0, true, true)
				continue
			}
			// Papyrus-bud Egyptian column: stout base, cylindrical shaft, flared lotus capital.
			mtmpAddFlutedColumn(b.stone, cx, cz, yPlat, yPlat+colR*0.5, colR*1.28, colR*1.22, cfg.segments, 0, 0, true, true)
			mtmpAddFlutedColumn(b.stone, cx, cz, yPlat+colR*0.5, colTopY-colR*1.1, colR, colR*0.92, cfg.segments, 0, 0, false, false)
			mtmpAddFlutedColumn(b.stone, cx, cz, colTopY-colR*1.1, colTopY-colR*0.35, colR*0.92, colR*1.38, cfg.segments, 0, 0, false, true)
			mtmpAddBoxY(b.stone, cx, colTopY-colR*0.35, colTopY, cz, colR*2.1, colR*2.1)
		}
	}
	// Courtyard side architrave beams & perimeter walls.
	if courtLen > colR*2 {
		cMidZ := 0.5 * (courtZStart + sancZFront)
		mtmpAddBoxY(b.roof, -colX, colTopY, colTopY+colR*0.85, cMidZ, colR*2.1, courtLen)
		mtmpAddBoxY(b.roof, colX, colTopY, colTopY+colR*0.85, cMidZ, colR*2.1, courtLen)
		wallH := yPlat + (colTopY-yPlat)*0.72
		mtmpAddBoxY(b.stone, -topW*0.47, yPlat, wallH, cMidZ, topW*0.06, courtLen)
		mtmpAddBoxY(b.stone, topW*0.47, yPlat, wallH, cMidZ, topW*0.06, courtLen)
	}

	// Inner hypostyle sanctuary at rear (-Z).
	sancZBack := -topL * 0.48
	sancL := sancZFront - sancZBack
	sancW := topW * 0.84
	sancH := yPlat + (H-yPlat)*0.68
	sancMidZ := 0.5 * (sancZFront + sancZBack)
	wallT := math.Max(sancW*0.07, 0.25)

	// Battered outer sanctuary walls (back, left, right) + front portal wall.
	mtmpAddBoxY(b.stone, 0, yPlat, sancH, sancZBack+wallT*0.5, sancW, wallT)
	mtmpAddBoxY(b.stone, -sancW*0.5+wallT*0.5, yPlat, sancH, sancMidZ, wallT, sancL)
	mtmpAddBoxY(b.stone, sancW*0.5-wallT*0.5, yPlat, sancH, sancMidZ, wallT, sancL)

	sDoorW := sancW * 0.26
	sDoorH := (sancH - yPlat) * 0.72
	sSideW := (sancW - sDoorW) * 0.5
	mtmpAddBoxY(b.stone, -(sDoorW*0.5 + sSideW*0.5), yPlat, sancH, sancZFront-wallT*0.5, sSideW, wallT)
	mtmpAddBoxY(b.stone, sDoorW*0.5+sSideW*0.5, yPlat, sancH, sancZFront-wallT*0.5, sSideW, wallT)
	mtmpAddBoxY(b.stone, 0, yPlat+sDoorH, sancH, sancZFront-wallT*0.5, sDoorW, wallT)
	mtmpAddBoxY(b.trim, 0, yPlat+sDoorH-0.06, yPlat+sDoorH+0.16, sancZFront+0.02, sDoorW+wallT*0.8, wallT*0.35)

	// Sanctuary flat roof slab with cavetto cornice parapet.
	mtmpAddFrustumBox(b.roof, 0, sancH, sancH+H*0.06, sancMidZ, sancW*1.01, sancL*1.01, sancW*1.08, sancL*1.08)

	// Interior hypostyle columns & central offering altar.
	hypoCols := cfg.columnsX - 2
	if hypoCols < 2 {
		hypoCols = 2
	}
	for i := 0; i < hypoCols; i++ {
		t := float64(i) / float64(hypoCols-1)
		hx := -sancW*0.32 + t*sancW*0.64
		mtmpAddFlutedColumn(b.stone, hx, sancMidZ, yPlat, sancH, colR*0.85, colR*0.78, cfg.segments, 0, 0, true, true)
	}
	mtmpAddBoxY(b.trim, 0, yPlat, yPlat+H*0.14, sancZBack+sancL*0.35, sDoorW*0.55, sDoorW*0.42)
	mtmpAddBoxY(b.accent, 0, yPlat+H*0.14, yPlat+H*0.19, sancZBack+sancL*0.35, sDoorW*0.38, sDoorW*0.28)
}

// mtmpAddCurvedAsianRoof builds a parametric upturned-eaves East Asian hip-and-gable roof tier.
func mtmpAddCurvedAsianRoof(roof, trim *mtmpSubmesh, yEave, yRidge, halfW, halfL, ridgeHalfL, curveLift, thick float64, segU, segV int) {
	if segU < 4 {
		segU = 4
	}
	if segV < 4 {
		segV = 4
	}
	// Evaluate roof surface point for side signX in {-1, +1}, u in [0, 1] (0=ridge, 1=eave), v in [-1, 1] (along Z).
	evalSide := func(signX, u, v, yOff float64) mtmpVec3 {
		// Ridge spans [-ridgeHalfL, +ridgeHalfL]; flares smoothly to [-halfL, +halfL] at eave.
		zSpan := ridgeHalfL + (halfL-ridgeHalfL)*math.Pow(u, 0.85)
		z := v * zSpan
		x := signX * (halfW * u)
		// Concave swooping slope from ridge to eave + upturned corner flare near |v| -> 1 and u -> 1.
		slopeY := yRidge - (yRidge-yEave)*math.Pow(u, 0.72)
		cornerLift := curveLift * (u * u) * (0.35 + 0.65*v*v)
		return mtmpVec3{x, slopeY + cornerLift + yOff, z}
	}

	// Left and right main slopes (+X and -X).
	for _, signX := range []float64{1, -1} {
		for iu := 0; iu < segU; iu++ {
			u0 := float64(iu) / float64(segU)
			u1 := float64(iu+1) / float64(segU)
			for iv := 0; iv < segV; iv++ {
				v0 := -1.0 + 2.0*float64(iv)/float64(segV)
				v1 := -1.0 + 2.0*float64(iv+1)/float64(segV)

				p00 := evalSide(signX, u0, v0, 0)
				p10 := evalSide(signX, u1, v0, 0)
				p11 := evalSide(signX, u1, v1, 0)
				p01 := evalSide(signX, u0, v1, 0)

				b00 := evalSide(signX, u0, v0, -thick)
				b10 := evalSide(signX, u1, v0, -thick)
				b11 := evalSide(signX, u1, v1, -thick)
				b01 := evalSide(signX, u0, v1, -thick)

				if signX > 0 {
					// Top surface (+X, +Y).
					roof.AddQuad(p11, p10, p00, p01, u0*4, v0*4, u1*4, v1*4)
					// Underside soffit (-X, -Y).
					trim.AddQuad(b01, b00, b10, b11, u0*4, v0*4, u1*4, v1*4)
				} else {
					// Top surface (-X, +Y).
					roof.AddQuad(p01, p00, p10, p11, u0*4, v0*4, u1*4, v1*4)
					// Underside soffit (+X, -Y).
					trim.AddQuad(b11, b10, b00, b01, u0*4, v0*4, u1*4, v1*4)
				}
			}
		}
		// Eave fascia edge (u = 1).
		for iv := 0; iv < segV; iv++ {
			v0 := -1.0 + 2.0*float64(iv)/float64(segV)
			v1 := -1.0 + 2.0*float64(iv+1)/float64(segV)
			t0 := evalSide(signX, 1, v0, 0)
			t1 := evalSide(signX, 1, v1, 0)
			b0 := evalSide(signX, 1, v0, -thick)
			b1 := evalSide(signX, 1, v1, -thick)
			if signX > 0 {
				roof.AddQuad(b1, b0, t0, t1, 0, 0, 1, thick)
			} else {
				roof.AddQuad(b0, b1, t1, t0, 0, 0, 1, thick)
			}
		}
	}

	// Front (+Z) and Back (-Z) hipped skirt slopes connecting ridge ends to front/back eaves.
	evalEnd := func(signZ, u, s, yOff float64) mtmpVec3 {
		// u in [0, 1] from ridge end to front/back eave; s in [-1, 1] across X.
		xSpan := halfW * u
		x := s * xSpan
		z := signZ * (ridgeHalfL + (halfL-ridgeHalfL)*math.Pow(u, 0.85))
		slopeY := yRidge - (yRidge-yEave)*math.Pow(u, 0.72)
		cornerLift := curveLift * (u * u) * (0.35 + 0.65*s*s)
		return mtmpVec3{x, slopeY + cornerLift + yOff, z}
	}
	for _, signZ := range []float64{1, -1} {
		for iu := 0; iu < segU; iu++ {
			u0 := float64(iu) / float64(segU)
			u1 := float64(iu+1) / float64(segU)
			for is := 0; is < segV; is++ {
				s0 := -1.0 + 2.0*float64(is)/float64(segV)
				s1 := -1.0 + 2.0*float64(is+1)/float64(segV)

				p00 := evalEnd(signZ, u0, s0, 0)
				p10 := evalEnd(signZ, u1, s0, 0)
				p11 := evalEnd(signZ, u1, s1, 0)
				p01 := evalEnd(signZ, u0, s1, 0)

				b00 := evalEnd(signZ, u0, s0, -thick)
				b10 := evalEnd(signZ, u1, s0, -thick)
				b11 := evalEnd(signZ, u1, s1, -thick)
				b01 := evalEnd(signZ, u0, s1, -thick)

				if signZ > 0 {
					roof.AddQuad(p10, p11, p01, p00, u0*4, s0*4, u1*4, s1*4)
					trim.AddQuad(b00, b01, b11, b10, u0*4, s0*4, u1*4, s1*4)
				} else {
					roof.AddQuad(p00, p01, p11, p10, u0*4, s0*4, u1*4, s1*4)
					trim.AddQuad(b10, b11, b01, b00, u0*4, s0*4, u1*4, s1*4)
				}
			}
		}
		// Front/back eave fascia edge.
		for is := 0; is < segV; is++ {
			s0 := -1.0 + 2.0*float64(is)/float64(segV)
			s1 := -1.0 + 2.0*float64(is+1)/float64(segV)
			t0 := evalEnd(signZ, 1, s0, 0)
			t1 := evalEnd(signZ, 1, s1, 0)
			b0 := evalEnd(signZ, 1, s0, -thick)
			b1 := evalEnd(signZ, 1, s1, -thick)
			if signZ > 0 {
				roof.AddQuad(b0, b1, t1, t0, 0, 0, 1, thick)
			} else {
				roof.AddQuad(b1, b0, t0, t1, 0, 0, 1, thick)
			}
		}
	}

	// Main ridge beam along Z.
	mtmpAddBoxY(roof, 0, yRidge-thick*0.4, yRidge+thick*0.95, 0, thick*1.15, ridgeHalfL*2.08)
}

// mtmpBuildAsian builds an East Asian curved-roof shrine temple:
// raised granite stone platform with front stairs, red lacquered timber pillars with dougong brackets,
// sweeping two-tier upturned curved eaves tile roof, gilded ridge finials, and tripod incense brazier.
func mtmpBuildAsian(cfg mtmpNormalizedOpts, rng *mtmpRNG, b mtmpBuckets) {
	W, L, H := cfg.width, cfg.length, cfg.height
	yPlat := H * 0.16

	// Raised granite platform + front central steps.
	topW, topL := mtmpAddStylobate(b.stone, W*0.92, L*0.86, yPlat, cfg.steps, 0.06)
	stairW := topW * 0.28
	stairL := L * 0.12
	for s := 0; s < cfg.steps; s++ {
		f := float64(s+1) / float64(cfg.steps)
		sy0 := float64(s) * (yPlat / float64(cfg.steps))
		sy1 := f * yPlat
		szFront := topL*0.5 + stairL*(1.0-float64(s)/float64(cfg.steps))
		mtmpAddBoxY(b.stone, 0, sy0, sy1, 0.5*(topL*0.5+szFront), stairW, szFront-topL*0.5)
	}

	// Red lacquered timber veranda pillars on granite drum bases.
	yEave1 := H * 0.52
	colSpanX := topW * 0.78
	colSpanZ := topL * 0.76
	stepX := colSpanX / float64(cfg.columnsX-1)
	stepZ := colSpanZ / float64(cfg.columnsZ-1)
	colR := math.Min(math.Min(stepX, stepZ)*0.18, math.Min(topW, topL)*0.04)
	if colR < 0.08 {
		colR = 0.08
	}

	placeTimberPillar := func(cx, cz float64) {
		// Granite drum plinth.
		mtmpAddFlutedColumn(b.stone, cx, cz, yPlat, yPlat+colR*0.65, colR*1.45, colR*1.28, cfg.segments, 0, 0, true, true)
		// Red lacquered timber shaft.
		mtmpAddFlutedColumn(b.trim, cx, cz, yPlat+colR*0.65, yEave1-colR*0.8, colR, colR*0.92, cfg.segments, 0, 0, false, true)
		// Stepped dougong bracket cluster.
		mtmpAddBoxY(b.trim, cx, yEave1-colR*0.8, yEave1-colR*0.35, cz, colR*3.2, colR*2.4)
		mtmpAddBoxY(b.trim, cx, yEave1-colR*0.35, yEave1, cz, colR*4.2, colR*3.2)
	}

	for ix := 0; ix < cfg.columnsX; ix++ {
		cx := -colSpanX*0.5 + float64(ix)*stepX
		placeTimberPillar(cx, colSpanZ*0.5)
		placeTimberPillar(cx, -colSpanZ*0.5)
	}
	for iz := 1; iz < cfg.columnsZ-1; iz++ {
		cz := -colSpanZ*0.5 + float64(iz)*stepZ
		placeTimberPillar(-colSpanX*0.5, cz)
		placeTimberPillar(colSpanX*0.5, cz)
	}

	// Inner sanctuary hall walls (plaster/stone panels framed by red lacquer beams).
	hallW := colSpanX * 0.72
	hallL := colSpanZ * 0.70
	mtmpAddBoxY(b.stone, 0, yPlat, yEave1, 0, hallW, hallL)
	// Red lacquer horizontal tie beams & doorway frame.
	mtmpAddBoxY(b.trim, 0, yEave1-colR*1.1, yEave1, 0, colSpanX+colR*2.4, colSpanZ+colR*2.4)
	doorW := hallW * 0.34
	doorH := (yEave1 - yPlat) * 0.74
	mtmpAddBoxY(b.trim, 0, yPlat, yPlat+doorH, hallL*0.5+0.03, doorW, 0.12)
	mtmpAddBoxY(b.accent, 0, yPlat+doorH*0.82, yPlat+doorH*0.94, hallL*0.5+0.09, doorW*0.72, 0.08)

	// Upper clerestory drum supporting the main curved roof.
	yEave2 := H * 0.68
	mtmpAddBoxY(b.trim, 0, yEave1, yEave2, 0, hallW*0.82, hallL*0.80)

	// Lower skirt curved roof tier.
	roofSegs := cfg.segments / 2
	if roofSegs < 6 {
		roofSegs = 6
	}
	if roofSegs > 14 {
		roofSegs = 14
	}
	roofThick := math.Max(H*0.025, 0.10)
	mtmpAddCurvedAsianRoof(b.roof, b.trim, yEave1-H*0.03, yEave2+H*0.02, W*0.58, L*0.52, L*0.26, H*0.065, roofThick, roofSegs, roofSegs)

	// Upper sweeping curved roof tier.
	yRidge := H * 0.91
	ridgeHalfL := L * 0.22
	mtmpAddCurvedAsianRoof(b.roof, b.trim, yEave2-H*0.02, yRidge, W*0.46, L*0.42, ridgeHalfL, H*0.085, roofThick, roofSegs, roofSegs)

	// Ornamental gilded ridge finials (chiwen/shachihoko at both ridge ends + central jewel finial reaching Y = H).
	finialH := H - yRidge
	finialR := math.Min(finialH*0.42, roofThick*2.2)
	for _, signZ := range []float64{-1, 1} {
		fz := signZ * ridgeHalfL * 0.98
		mtmpAddBoxY(b.accent, 0, yRidge+roofThick*0.4, yRidge+finialH*0.78, fz, finialR*0.85, finialR*1.1)
		mtmpAddOctahedron(b.accent, 0, yRidge+finialH*0.78, fz+signZ*finialR*0.25, finialR*0.55, finialH*0.22, finialR*0.55)
	}
	// Central lotus jewel finial reaching exact Y = H.
	mtmpAddFlutedColumn(b.accent, 0, 0, yRidge+roofThick*0.5, yRidge+finialH*0.45, finialR*0.95, finialR*0.55, cfg.segments, 0, 0, true, true)
	mtmpAddOctahedron(b.accent, 0, yRidge+finialH*0.70, 0, finialR*0.65, finialH*0.30, finialR*0.65)

	// Tripod bronze incense brazier centered on the forecourt in front of the stairs.
	brazierZ := topL*0.5 + stairL + math.Min(W, L)*0.08
	brazierR := math.Min(W*0.055, 0.45)
	brazierH := math.Min(H*0.16, 1.35)
	_ = rng.Float64()
	mtmpAddBrazier(b.trim, b.accent, 0, 0, brazierZ, brazierR, brazierH, cfg.segments)
}

// mtmpBuildRuined builds an overgrown ancient / sunken ruined temple:
// weathered stepped stylobate, snapped mossy columns, half-collapsed roof pediment,
// fallen column drum blocks, and a glowing central emissive altar.
func mtmpBuildRuined(cfg mtmpNormalizedOpts, rng *mtmpRNG, b mtmpBuckets) {
	W, L, H := cfg.width, cfg.length, cfg.height
	effDmg := cfg.damage
	if effDmg < 0.45 {
		effDmg = 0.45
	}

	yPlat := H * 0.14
	yColTop := H * 0.68
	yEntabTop := H * 0.79
	yPeak := H

	topW, topL := mtmpAddStylobate(b.stone, W, L, yPlat, cfg.steps, 0.12)

	// Moss patches creeping across the weathered stylobate steps.
	for i := 0; i < 6+cfg.steps*2; i++ {
		mx := (rng.Float64()*2 - 1) * topW * 0.46
		mz := (rng.Float64()*2 - 1) * topL * 0.46
		mw := 0.45 + rng.Float64()*1.1
		ml := 0.45 + rng.Float64()*1.1
		mtmpAddBoxY(b.trim, mx, yPlat, yPlat+0.08+rng.Float64()*0.10, mz, mw, ml)
	}

	// Peristyle columns: rear section stays mostly upright to support the broken pediment;
	// middle & front columns are snapped at varying jagged heights or toppled into fallen drums.
	marginX := math.Min(topW*0.09, topL*0.09)
	colSpanX := topW - 2*marginX
	colSpanZ := topL - 2*marginX
	stepX := colSpanX / float64(cfg.columnsX-1)
	stepZ := colSpanZ / float64(cfg.columnsZ-1)
	colR := math.Min(math.Min(stepX, stepZ)*0.24, math.Min(topW, topL)*0.055)
	if colR < 0.08 {
		colR = 0.08
	}

	addFallenDrum := func(cx, cz float64) {
		drumLen := colR * (1.8 + rng.Float64()*2.0)
		ang := rng.Float64() * math.Pi * 2.0
		dx := math.Cos(ang) * drumLen * 0.5
		dz := math.Sin(ang) * drumLen * 0.5
		// Grounded at yPlat + colR*0.82 so cylinder rests on the stylobate.
		cy := yPlat + colR*0.86
		p0 := mtmpVec3{cx - dx, cy, cz - dz}
		p1 := mtmpVec3{cx + dx, cy, cz + dz}
		mtmpAddCylinderOriented(b.stone, p0, p1, colR*0.92, colR*0.88, cfg.segments, 0, false, true, true)
		// Moss cap on top of the fallen drum.
		mtmpAddBoxY(b.trim, cx, cy+colR*0.72, cy+colR*0.96, cz, colR*1.1, colR*1.1)
	}

	placeRuinedCol := func(cx, cz float64, rearAnchor bool) {
		if rearAnchor {
			mtmpAddClassicalColumn(b.stone, cx, cz, yPlat, yColTop, colR, cfg.segments)
			// Moss collar at base.
			mtmpAddFlutedColumn(b.trim, cx, cz, yPlat, yPlat+colR*0.7, colR*1.32, colR*1.18, cfg.segments, 0, 0, false, true)
			return
		}
		roll := rng.Float64()
		if roll < effDmg*0.35 {
			// Completely toppled: leave only plinth stump + nearby fallen drum.
			mtmpAddBoxY(b.stone, cx, yPlat, yPlat+colR*0.5, cz, colR*2.35, colR*2.35)
			mtmpAddBoxY(b.trim, cx, yPlat+colR*0.5, yPlat+colR*0.7, cz, colR*1.8, colR*1.8)
			offsetX := (rng.Float64()*2 - 1) * colR * 2.4
			offsetZ := (rng.Float64()*2 - 1) * colR * 2.4
			fx := math.Max(-topW*0.44, math.Min(topW*0.44, cx+offsetX))
			fz := math.Max(-topL*0.44, math.Min(topL*0.44, cz+offsetZ))
			addFallenDrum(fx, fz)
			return
		}
		if roll < effDmg*0.85 {
			// Snapped column shaft with mossy crown.
			frac := 0.22 + rng.Float64()*0.58
			snapY := yPlat + (yColTop-yPlat)*frac
			mtmpAddBoxY(b.stone, cx, yPlat, yPlat+colR*0.45, cz, colR*2.35, colR*2.35)
			mtmpAddFlutedColumn(b.stone, cx, cz, yPlat+colR*0.45, snapY, colR, colR*(1.0-0.16*frac), cfg.segments, 10, colR*0.05, false, true)
			mtmpAddFlutedColumn(b.trim, cx, cz, snapY, snapY+colR*0.32, colR*0.92, colR*0.68, cfg.segments, 0, 0, false, true)
			return
		}
		// Intact surviving column.
		mtmpAddClassicalColumn(b.stone, cx, cz, yPlat, yColTop, colR, cfg.segments)
		mtmpAddFlutedColumn(b.trim, cx, cz, yPlat, yPlat+colR*0.55, colR*1.28, colR*1.12, cfg.segments, 0, 0, false, true)
	}

	// Rear row anchors the surviving broken pediment.
	for ix := 0; ix < cfg.columnsX; ix++ {
		cx := -colSpanX*0.5 + float64(ix)*stepX
		placeRuinedCol(cx, -colSpanZ*0.5, true)
		placeRuinedCol(cx, colSpanZ*0.5, false)
	}
	for iz := 1; iz < cfg.columnsZ-1; iz++ {
		cz := -colSpanZ*0.5 + float64(iz)*stepZ
		// Keep rear-most flank pair intact to support the surviving partial roof bay.
		rearFlank := iz == 1
		placeRuinedCol(-colSpanX*0.5, cz, rearFlank)
		placeRuinedCol(colSpanX*0.5, cz, rearFlank)
	}

	// Broken rear entablature & half-collapsed triangular roof pediment.
	entabW := colSpanX + colR*2.6
	rearZ0 := -colSpanZ*0.5 - colR*1.4
	rearZ1 := -colSpanZ*0.5 + stepZ + colR*1.2
	if rearZ1 > 0 {
		rearZ1 = 0
	}
	mtmpAddBoxY(b.stone, 0, yColTop, yEntabTop, 0.5*(rearZ0+rearZ1), entabW, rearZ1-rearZ0)

	// Surviving rear gable pediment (partial span + jagged broken stone blocks + lichen roof deck).
	mtmpAddGablePrism(b.stone, 0, yEntabTop, yPeak-(yPeak-yEntabTop)*0.12, rearZ0+0.12, rearZ1-0.12, entabW*0.48)
	mtmpAddGablePrism(b.roof, 0, yEntabTop+0.08, yPeak, rearZ0, rearZ1, entabW*0.52)
	// Moss draping over the broken pediment edge.
	mtmpAddBoxY(b.trim, -entabW*0.18, yEntabTop, yEntabTop+0.28, rearZ1, entabW*0.26, 0.35)
	mtmpAddBoxY(b.trim, entabW*0.22, yEntabTop, yEntabTop+0.24, rearZ1, entabW*0.20, 0.30)

	// Extra fallen rubble blocks around the forecourt.
	for i := 0; i < 4; i++ {
		rx := (rng.Float64()*2 - 1) * topW * 0.36
		rz := colSpanZ*0.15 + rng.Float64()*colSpanZ*0.28
		rw := colR * (1.2 + rng.Float64()*1.4)
		rl := colR * (1.2 + rng.Float64()*1.4)
		rh := colR * (0.8 + rng.Float64()*0.9)
		mtmpAddBoxY(b.stone, rx, yPlat, yPlat+rh, rz, rw, rl)
	}

	// Glowing central sanctuary altar with levitating emissive crystal obelisk.
	altarZ := colSpanZ * 0.04
	daisW := math.Min(colSpanX*0.36, 3.2)
	daisL := math.Min(colSpanZ*0.24, 2.8)
	daisH := math.Min((yColTop-yPlat)*0.16, 0.55)
	mtmpAddBoxY(b.stone, 0, yPlat, yPlat+daisH*0.55, altarZ, daisW, daisL)
	mtmpAddBoxY(b.stone, 0, yPlat+daisH*0.55, yPlat+daisH, altarZ, daisW*0.76, daisL*0.76)

	// Carved stone altar pedestal + moss/bronze trim ring.
	pedY0 := yPlat + daisH
	pedY1 := pedY0 + math.Min((yColTop-yPlat)*0.24, 1.05)
	mtmpAddFrustumBox(b.stone, 0, pedY0, pedY1, altarZ, daisW*0.42, daisL*0.42, daisW*0.34, daisL*0.34)
	mtmpAddBoxY(b.trim, 0, pedY1, pedY1+0.12, altarZ, daisW*0.44, daisL*0.44)

	// Glowing emissive rune core and floating crystal above the altar.
	runeR := math.Min(daisW*0.14, 0.38)
	mtmpAddBoxY(b.accent, 0, pedY1+0.12, pedY1+0.22, altarZ, daisW*0.30, daisL*0.30)
	crysMidY := pedY1 + 0.35 + runeR*1.65
	mtmpAddOctahedron(b.accent, 0, crysMidY, altarZ, runeR*0.78, runeR*1.65, runeR*0.78)
}

func mtmpNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mtmpRNG struct {
	state uint64
}

func mtmpNewRNG(seed int64) *mtmpRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mtmpRNG{state: s}
}

func (r *mtmpRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mtmpRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mtmpCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mtmpCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mtmpCleanZero(v[0]), mtmpCleanZero(v[1]), mtmpCleanZero(v[2])}
}

func mtmpIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtmpParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mtmpSRGBToLinear(float64(r) / 255.0),
		mtmpSRGBToLinear(float64(g) / 255.0),
		mtmpSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mtmpSRGBToLinear(c float64) float64 {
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

func mtmpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtemple-*.tmp")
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
