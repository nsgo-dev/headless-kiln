package authorseamrepair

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
	mbzrDefaultPreset   = "souk"
	mbzrDefaultLength   = 12.0
	mbzrDefaultWidth    = 6.4
	mbzrDefaultHeight   = 4.2
	mbzrDefaultStalls   = 4
	mbzrDefaultLanterns = true
	mbzrDefaultAwnings  = true
	mbzrDefaultSegments = 12
	mbzrDefaultSeed     = int64(1)

	mbzrMinStalls   = 1
	mbzrMaxStalls   = 12
	mbzrMinSegments = 6
	mbzrMaxSegments = 32
)

// MeshBazaarOptions configures BuildMeshBazaar and WriteMeshBazaarGLB.
type MeshBazaarOptions struct {
	Preset       string
	Length       float64
	Width        float64
	Height       float64
	Stalls       int
	Lanterns     bool
	Awnings      bool
	Segments     int
	Seed         int64
	WallColor    string
	AwningAColor string
	AwningBColor string
	WoodColor    string
	LightColor   string
}

// DefaultMeshBazaarOptions returns the default procedural bazaar environment-kit generator options.
func DefaultMeshBazaarOptions() MeshBazaarOptions {
	return MeshBazaarOptions{
		Preset:   mbzrDefaultPreset,
		Length:   mbzrDefaultLength,
		Width:    mbzrDefaultWidth,
		Height:   mbzrDefaultHeight,
		Stalls:   mbzrDefaultStalls,
		Lanterns: mbzrDefaultLanterns,
		Awnings:  mbzrDefaultAwnings,
		Segments: mbzrDefaultSegments,
		Seed:     mbzrDefaultSeed,
	}
}

// MeshBazaarReport summarizes a BuildMeshBazaar or WriteMeshBazaarGLB run.
type MeshBazaarReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Stalls    int        `json:"stalls"`
	Lanterns  bool       `json:"lanterns"`
	Awnings   bool       `json:"awnings"`
	Segments  int        `json:"segments"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mbzrPalette struct {
	wall    string
	awningA string
	awningB string
	wood    string
	light   string
}

func mbzrPresetPalette(preset string) mbzrPalette {
	switch preset {
	case "medieval":
		return mbzrPalette{
			wall:    "#8c867c",
			awningA: "#9e2b25",
			awningB: "#e3d5b8",
			wood:    "#6b472a",
			light:   "#ffae42",
		}
	case "nightmarket":
		return mbzrPalette{
			wall:    "#464a52",
			awningA: "#c92424",
			awningB: "#e0a526",
			wood:    "#4e3222",
			light:   "#ff5e3a",
		}
	case "moroccan":
		return mbzrPalette{
			wall:    "#c46d4e",
			awningA: "#1d6f8a",
			awningB: "#d98a2b",
			wood:    "#5e3d28",
			light:   "#ffc45c",
		}
	case "cyberpunk":
		return mbzrPalette{
			wall:    "#2c313b",
			awningA: "#3a4859",
			awningB: "#c92a76",
			wood:    "#4a505c",
			light:   "#22e5ff",
		}
	default: // souk
		return mbzrPalette{
			wall:    "#d6b88c",
			awningA: "#b83a2a",
			awningB: "#d89b38",
			wood:    "#6f4a2e",
			light:   "#ffb84d",
		}
	}
}

type mbzrNormalizedOpts struct {
	preset   string
	length   float64
	width    float64
	height   float64
	stalls   int
	lanterns bool
	awnings  bool
	segments int
	seed     int64
	wall     [3]float64
	awningA  [3]float64
	awningB  [3]float64
	wood     [3]float64
	light    [3]float64
}

func mbzrNormalizeOptions(opts MeshBazaarOptions) (mbzrNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mbzrDefaultPreset
	}
	switch preset {
	case "souk", "medieval", "nightmarket", "moroccan", "cyberpunk":
	default:
		return mbzrNormalizedOpts{}, fmt.Errorf("gen mesh bazaar: unsupported preset %q (want souk, medieval, nightmarket, moroccan, or cyberpunk)", opts.Preset)
	}

	if !mbzrIsFinite(opts.Length) || opts.Length <= 0 {
		return mbzrNormalizedOpts{}, fmt.Errorf("gen mesh bazaar: length must be finite and > 0, got %v", opts.Length)
	}
	if !mbzrIsFinite(opts.Width) || opts.Width <= 0 {
		return mbzrNormalizedOpts{}, fmt.Errorf("gen mesh bazaar: width must be finite and > 0, got %v", opts.Width)
	}
	if !mbzrIsFinite(opts.Height) || opts.Height <= 0 {
		return mbzrNormalizedOpts{}, fmt.Errorf("gen mesh bazaar: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Stalls < mbzrMinStalls || opts.Stalls > mbzrMaxStalls {
		return mbzrNormalizedOpts{}, fmt.Errorf("gen mesh bazaar: stalls must be in [%d, %d], got %d", mbzrMinStalls, mbzrMaxStalls, opts.Stalls)
	}
	if opts.Segments < mbzrMinSegments || opts.Segments > mbzrMaxSegments {
		return mbzrNormalizedOpts{}, fmt.Errorf("gen mesh bazaar: segments must be in [%d, %d], got %d", mbzrMinSegments, mbzrMaxSegments, opts.Segments)
	}

	pal := mbzrPresetPalette(preset)
	resolveColor := func(flagName, raw, fallback string) ([3]float64, error) {
		v := strings.TrimSpace(raw)
		if v == "" {
			v = fallback
		}
		c, err := mbzrParseHexRGBLinear(v)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", flagName, err)
		}
		return c, nil
	}

	wallCol, err := resolveColor("wall-color", opts.WallColor, pal.wall)
	if err != nil {
		return mbzrNormalizedOpts{}, err
	}
	awningACol, err := resolveColor("awning-a-color", opts.AwningAColor, pal.awningA)
	if err != nil {
		return mbzrNormalizedOpts{}, err
	}
	awningBCol, err := resolveColor("awning-b-color", opts.AwningBColor, pal.awningB)
	if err != nil {
		return mbzrNormalizedOpts{}, err
	}
	woodCol, err := resolveColor("wood-color", opts.WoodColor, pal.wood)
	if err != nil {
		return mbzrNormalizedOpts{}, err
	}
	lightCol, err := resolveColor("light-color", opts.LightColor, pal.light)
	if err != nil {
		return mbzrNormalizedOpts{}, err
	}

	return mbzrNormalizedOpts{
		preset:   preset,
		length:   opts.Length,
		width:    opts.Width,
		height:   opts.Height,
		stalls:   opts.Stalls,
		lanterns: opts.Lanterns,
		awnings:  opts.Awnings,
		segments: opts.Segments,
		seed:     opts.Seed,
		wall:     wallCol,
		awningA:  awningACol,
		awningB:  awningBCol,
		wood:     woodCol,
		light:    lightCol,
	}, nil
}

type mbzrMeshSet struct {
	wall    *mbzrSubmesh
	wood    *mbzrSubmesh
	awningA *mbzrSubmesh
	awningB *mbzrSubmesh
	wares   *mbzrSubmesh
	light   *mbzrSubmesh
}

// BuildMeshBazaar constructs a deterministic procedural bazaar environment-kit model.
func BuildMeshBazaar(opts MeshBazaarOptions) (*scenemodel.Built, MeshBazaarReport, error) {
	cfg, err := mbzrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshBazaarReport{}, err
	}

	ms := &mbzrMeshSet{
		wall:    &mbzrSubmesh{},
		wood:    &mbzrSubmesh{},
		awningA: &mbzrSubmesh{},
		awningB: &mbzrSubmesh{},
		wares:   &mbzrSubmesh{},
		light:   &mbzrSubmesh{},
	}
	rng := mbzrNewRNG(cfg.seed)

	switch cfg.preset {
	case "souk":
		mbzrBuildSouk(cfg, rng, ms)
	case "medieval":
		mbzrBuildMedieval(cfg, rng, ms)
	case "nightmarket":
		mbzrBuildNightMarket(cfg, rng, ms)
	case "moroccan":
		mbzrBuildMoroccan(cfg, rng, ms)
	case "cyberpunk":
		mbzrBuildCyberpunk(cfg, rng, ms)
	}

	wallRough, wallMetal := float32(0.84), float32(0.04)
	woodRough, woodMetal := float32(0.76), float32(0.05)
	awningRough, awningMetal := float32(0.88), float32(0.02)
	waresColor := math3d.Vec4{X: 0.54, Y: 0.36, Z: 0.12, W: 1.0} // burnished brass
	waresRough, waresMetal := float32(0.32), float32(0.82)
	emissiveGain := float32(1.6)

	switch cfg.preset {
	case "medieval":
		wallRough, wallMetal = 0.88, 0.04
		waresColor = math3d.Vec4{X: 0.24, Y: 0.22, Z: 0.20, W: 1.0} // wrought iron & goods
		waresRough, waresMetal = 0.45, 0.72
		emissiveGain = 1.5
	case "nightmarket":
		wallRough, wallMetal = 0.70, 0.08
		waresColor = math3d.Vec4{X: 0.48, Y: 0.46, Z: 0.44, W: 1.0} // steel pots & fittings
		waresRough, waresMetal = 0.34, 0.80
		emissiveGain = 1.8
	case "moroccan":
		wallRough, wallMetal = 0.78, 0.05
		waresColor = math3d.Vec4{X: 0.62, Y: 0.42, Z: 0.14, W: 1.0} // hammered brass
		waresRough, waresMetal = 0.28, 0.86
		emissiveGain = 1.6
	case "cyberpunk":
		wallRough, wallMetal = 0.48, 0.65
		woodRough, woodMetal = 0.42, 0.58
		awningRough, awningMetal = 0.38, 0.74
		waresColor = math3d.Vec4{X: 0.26, Y: 0.30, Z: 0.35, W: 1.0} // brushed industrial alloy
		waresRough, waresMetal = 0.34, 0.85
		emissiveGain = 2.2
	}

	matDefs := []struct {
		mesh *mbzrSubmesh
		mat  scenemodel.Material
	}{
		{
			mesh: ms.wall,
			mat: scenemodel.Material{
				Name:      "bazaar_wall",
				BaseColor: math3d.Vec4{X: float32(cfg.wall[0]), Y: float32(cfg.wall[1]), Z: float32(cfg.wall[2]), W: 1.0},
				Roughness: wallRough,
				Metallic:  wallMetal,
			},
		},
		{
			mesh: ms.wood,
			mat: scenemodel.Material{
				Name:      "bazaar_wood",
				BaseColor: math3d.Vec4{X: float32(cfg.wood[0]), Y: float32(cfg.wood[1]), Z: float32(cfg.wood[2]), W: 1.0},
				Roughness: woodRough,
				Metallic:  woodMetal,
			},
		},
		{
			mesh: ms.awningA,
			mat: scenemodel.Material{
				Name:        "bazaar_awning_a",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(cfg.awningA[0]), Y: float32(cfg.awningA[1]), Z: float32(cfg.awningA[2]), W: 1.0},
				Roughness:   awningRough,
				Metallic:    awningMetal,
			},
		},
		{
			mesh: ms.awningB,
			mat: scenemodel.Material{
				Name:        "bazaar_awning_b",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(cfg.awningB[0]), Y: float32(cfg.awningB[1]), Z: float32(cfg.awningB[2]), W: 1.0},
				Roughness:   awningRough,
				Metallic:    awningMetal,
			},
		},
		{
			mesh: ms.wares,
			mat: scenemodel.Material{
				Name:      "bazaar_wares",
				BaseColor: waresColor,
				Roughness: waresRough,
				Metallic:  waresMetal,
			},
		},
		{
			mesh: ms.light,
			mat: scenemodel.Material{
				Name:      "bazaar_light",
				BaseColor: math3d.Vec4{X: float32(cfg.light[0]), Y: float32(cfg.light[1]), Z: float32(cfg.light[2]), W: 1.0},
				Emissive: math3d.Vec3{
					X: float32(cfg.light[0]) * emissiveGain,
					Y: float32(cfg.light[1]) * emissiveGain,
					Z: float32(cfg.light[2]) * emissiveGain,
				},
				Roughness: 0.25,
				Metallic:  0.05,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.mesh.positions,
				Normals:   def.mesh.normals,
				UVs:       def.mesh.uvs,
				Indices:   authorwinding.FaceOutward(def.mesh.positions, def.mesh.normals, def.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("bazaar")
	if err := root.AddChild(node); err != nil {
		return nil, MeshBazaarReport{}, fmt.Errorf("gen mesh bazaar: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bazaar": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "bazaar",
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

	rep := MeshBazaarReport{
		Preset:    cfg.preset,
		Length:    cfg.length,
		Width:     cfg.width,
		Height:    cfg.height,
		Stalls:    cfg.stalls,
		Lanterns:  cfg.lanterns,
		Awnings:   cfg.awnings,
		Segments:  cfg.segments,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mbzrCleanVec3(bMin),
		BoundsMax: mbzrCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshBazaarGLB generates a procedural bazaar environment kit and writes it atomically to outPath.
func WriteMeshBazaarGLB(outPath string, opts MeshBazaarOptions) (MeshBazaarReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshBazaarReport{}, errors.New("gen mesh bazaar: output path is required")
	}

	built, rep, err := BuildMeshBazaar(opts)
	if err != nil {
		return MeshBazaarReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshBazaarReport{}, fmt.Errorf("gen mesh bazaar: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBazaarReport{}, fmt.Errorf("gen mesh bazaar: mkdir: %w", err)
	}
	if err := mbzrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBazaarReport{}, fmt.Errorf("gen mesh bazaar: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mbzrSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mbzrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mbzrSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mbzrNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mbzrSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mbzrSubmesh) AddFlatQuad(p0, p1, p2, p3 mbzrVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mbzrTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
	ia := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, u0, v0)
	ib := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, u1, v0)
	ic := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, u1, v1)
	id := m.AddVertex(p3.x, p3.y, p3.z, nx, ny, nz, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

type mbzrVec3 struct {
	x, y, z float64
}

func mbzrAdd(a, b mbzrVec3) mbzrVec3 { return mbzrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mbzrSub(a, b mbzrVec3) mbzrVec3 { return mbzrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mbzrScale(a mbzrVec3, s float64) mbzrVec3 { return mbzrVec3{a.x * s, a.y * s, a.z * s} }

func mbzrCross(a, b mbzrVec3) mbzrVec3 {
	return mbzrVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mbzrUnit(a mbzrVec3) mbzrVec3 {
	nx, ny, nz := mbzrNormalize3(a.x, a.y, a.z)
	return mbzrVec3{nx, ny, nz}
}

func mbzrOrthoBasis(axis mbzrVec3) (mbzrVec3, mbzrVec3, mbzrVec3) {
	w := mbzrUnit(axis)
	ref := mbzrVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mbzrVec3{1, 0, 0}
	}
	u := mbzrUnit(mbzrCross(ref, w))
	v := mbzrUnit(mbzrCross(w, u))
	return u, v, w
}

// mbzrAddBox adds an axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz).
func mbzrAddBox(m *mbzrSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +X
	m.AddFlatQuad(mbzrVec3{x1, y0, z1}, mbzrVec3{x1, y0, z0}, mbzrVec3{x1, y1, z0}, mbzrVec3{x1, y1, z1}, 0, 0, sz, sy)
	// -X
	m.AddFlatQuad(mbzrVec3{x0, y0, z0}, mbzrVec3{x0, y0, z1}, mbzrVec3{x0, y1, z1}, mbzrVec3{x0, y1, z0}, 0, 0, sz, sy)
	// +Y
	m.AddFlatQuad(mbzrVec3{x0, y1, z1}, mbzrVec3{x1, y1, z1}, mbzrVec3{x1, y1, z0}, mbzrVec3{x0, y1, z0}, 0, 0, sx, sz)
	// -Y
	m.AddFlatQuad(mbzrVec3{x0, y0, z0}, mbzrVec3{x1, y0, z0}, mbzrVec3{x1, y0, z1}, mbzrVec3{x0, y0, z1}, 0, 0, sx, sz)
	// +Z
	m.AddFlatQuad(mbzrVec3{x0, y0, z1}, mbzrVec3{x1, y0, z1}, mbzrVec3{x1, y1, z1}, mbzrVec3{x0, y1, z1}, 0, 0, sx, sy)
	// -Z
	m.AddFlatQuad(mbzrVec3{x1, y0, z0}, mbzrVec3{x0, y0, z0}, mbzrVec3{x0, y1, z0}, mbzrVec3{x1, y1, z0}, 0, 0, sx, sy)
}

// mbzrAddBoxRotY adds a Y-axis rotated box centered at (cx, cy, cz).
func mbzrAddBoxRotY(m *mbzrSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c, s := math.Cos(yaw), math.Sin(yaw)
	pt := func(lx, ly, lz float64) mbzrVec3 {
		return mbzrVec3{
			x: cx + lx*c + lz*s,
			y: cy + ly,
			z: cz - lx*s + lz*c,
		}
	}
	// +X
	m.AddFlatQuad(pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), 0, 0, sz, sy)
	// -X
	m.AddFlatQuad(pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), 0, 0, sz, sy)
	// +Y
	m.AddFlatQuad(pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz), 0, 0, sx, sz)
	// -Y
	m.AddFlatQuad(pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz), 0, 0, sx, sz)
	// +Z
	m.AddFlatQuad(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), 0, 0, sx, sy)
	// -Z
	m.AddFlatQuad(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), 0, 0, sx, sy)
}

// mbzrAddCylinder adds an oriented frustum/cylinder from p0 to p1 with outward normals and UVs.
func mbzrAddCylinder(m *mbzrSubmesh, p0, p1 mbzrVec3, r0, r1 float64, sides int, cap0, cap1 bool) {
	axis := mbzrSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mbzrOrthoBasis(axis)
	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mbzrVec3, rad, angle float64) mbzrVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mbzrAdd(base, mbzrAdd(mbzrScale(uAxis, rad*c), mbzrScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mbzrVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mbzrAdd(mbzrScale(uAxis, c), mbzrScale(vAxis, s))
		return mbzrUnit(mbzrAdd(mbzrScale(radDir, nr), mbzrScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(sides)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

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
		if r0 > 1e-8 || r1 > 1e-8 {
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if cap0 && r0 > 1e-6 {
		nStart := mbzrScale(wAxis, -1)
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

	if cap1 && r1 > 1e-6 {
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

// mbzrAddArchRib builds a transverse masonry arch rib spanning X from -halfSpan to +halfSpan at Z=[z0, z1].
// If pointed is true, uses a pointed Islamic/Gothic arch profile; otherwise semicircular.
func mbzrAddArchRib(m *mbzrSubmesh, halfSpan, springY, crownY, thick, z0, z1 float64, segs int, pointed bool) {
	if segs < 4 || halfSpan <= 0 || crownY <= springY {
		return
	}
	rise := crownY - springY
	evalArch := func(u float64, rOffset float64) (float64, float64) {
		// u in [0, 1] from -X springer to +X springer.
		angle := math.Pi * (1.0 - u)
		x := math.Cos(angle) * (halfSpan + rOffset)
		y := springY + math.Sin(angle)*(rise+rOffset)
		if pointed {
			// Blend smoothly toward a pointed apex at u=0.5.
			d := math.Abs(u - 0.5)
			peak := (1.0 - 2.0*d) * (rise * 0.22)
			y += peak
		}
		return x, y
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		ix0, iy0 := evalArch(u0, 0)
		ix1, iy1 := evalArch(u1, 0)
		ox0, oy0 := evalArch(u0, thick)
		ox1, oy1 := evalArch(u1, thick)

		// Intrados (inner face looking down into alley).
		m.AddFlatQuad(
			mbzrVec3{ix0, iy0, z1},
			mbzrVec3{ix0, iy0, z0},
			mbzrVec3{ix1, iy1, z0},
			mbzrVec3{ix1, iy1, z1},
			u1, 0, u0, 1,
		)
		// Extrados (outer top face).
		m.AddFlatQuad(
			mbzrVec3{ox0, oy0, z0},
			mbzrVec3{ox0, oy0, z1},
			mbzrVec3{ox1, oy1, z1},
			mbzrVec3{ox1, oy1, z0},
			u1, 0, u0, 1,
		)
		// Front face (+Z).
		m.AddFlatQuad(
			mbzrVec3{ox0, oy0, z1},
			mbzrVec3{ix0, iy0, z1},
			mbzrVec3{ix1, iy1, z1},
			mbzrVec3{ox1, oy1, z1},
			u1, 0, u0, 1,
		)
		// Back face (-Z).
		m.AddFlatQuad(
			mbzrVec3{ix0, iy0, z0},
			mbzrVec3{ox0, oy0, z0},
			mbzrVec3{ox1, oy1, z0},
			mbzrVec3{ix1, iy1, z0},
			u1, 0, u0, 1,
		)
	}
}

// mbzrAddSideArchOpening builds a wall bay along X=xFace spanning Z=[z0, z1] with an arched cutout.
func mbzrAddSideArchOpening(m *mbzrSubmesh, xInner, xOuter, z0, z1, springY, archTopY, wallTopY float64, segs int, horseshoe bool) {
	if segs < 4 || z1 <= z0 {
		return
	}
	zMid := 0.5 * (z0 + z1)
	halfOpen := (z1 - z0) * 0.38
	rise := archTopY - springY
	if rise < 0.05 {
		rise = 0.05
	}

	// Left and right piers up to springY.
	pierW := (z1-z0)*0.5 - halfOpen
	if pierW > 0.02 {
		thick := math.Abs(xOuter - xInner)
		cx := 0.5 * (xInner + xOuter)
		mbzrAddBox(m, cx, springY*0.5, z0+pierW*0.5, thick, springY, pierW)
		mbzrAddBox(m, cx, springY*0.5, z1-pierW*0.5, thick, springY, pierW)
	}

	// Spandrel above the arch curve up to wallTopY.
	xMin, xMax := xInner, xOuter
	if xMin > xMax {
		xMin, xMax = xMax, xMin
	}
	evalCurve := func(u float64) (float64, float64) {
		if horseshoe {
			// Horseshoe arch spans -20 deg to +200 deg.
			startA := -0.10 * math.Pi
			endA := 1.10 * math.Pi
			a := endA - u*(endA-startA)
			z := zMid - math.Cos(a)*halfOpen
			y := springY + math.Sin(a)*rise
			if y < springY*0.85 {
				y = springY * 0.85
			}
			return z, y
		}
		a := math.Pi * (1.0 - u)
		z := zMid + math.Cos(a)*halfOpen
		y := springY + math.Sin(a)*rise
		return z, y
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		cz0, cy0 := evalCurve(u0)
		cz1, cy1 := evalCurve(u1)

		// Inner face (facing -X if xMax>0, or +X).
		// Always emit both X=xMin and X=xMax spandrel faces with outward normals.
		m.AddFlatQuad(
			mbzrVec3{xMax, cy0, cz0},
			mbzrVec3{xMax, cy1, cz1},
			mbzrVec3{xMax, wallTopY, cz1},
			mbzrVec3{xMax, wallTopY, cz0},
			u0, 0, u1, 1,
		)
		m.AddFlatQuad(
			mbzrVec3{xMin, cy1, cz1},
			mbzrVec3{xMin, cy0, cz0},
			mbzrVec3{xMin, wallTopY, cz0},
			mbzrVec3{xMin, wallTopY, cz1},
			u0, 0, u1, 1,
		)
		// Underside of arch soffit.
		m.AddFlatQuad(
			mbzrVec3{xMin, cy0, cz0},
			mbzrVec3{xMin, cy1, cz1},
			mbzrVec3{xMax, cy1, cz1},
			mbzrVec3{xMax, cy0, cz0},
			u0, 0, u1, 1,
		)
		// Top coping.
		m.AddFlatQuad(
			mbzrVec3{xMin, wallTopY, cz1},
			mbzrVec3{xMin, wallTopY, cz0},
			mbzrVec3{xMax, wallTopY, cz0},
			mbzrVec3{xMax, wallTopY, cz1},
			u0, 0, u1, 1,
		)
	}

	// Solid corner spandrel blocks above piers.
	if pierW > 0.02 && wallTopY > springY {
		thick := xMax - xMin
		cx := 0.5 * (xMin + xMax)
		h := wallTopY - springY
		mbzrAddBox(m, cx, springY+h*0.5, z0+pierW*0.5, thick, h, pierW)
		mbzrAddBox(m, cx, springY+h*0.5, z1-pierW*0.5, thick, h, pierW)
	}
}

// mbzrAddDrapedCanopy builds a thickened sagging cloth canopy spanning X=[x0, x1], Z=[z0, z1].
func mbzrAddDrapedCanopy(m *mbzrSubmesh, x0, x1, z0, z1, yEdge, sag, thick float64, segsU, segsV int) {
	if segsU < 2 {
		segsU = 2
	}
	if segsV < 2 {
		segsV = 2
	}
	eval := func(u, v float64) mbzrVec3 {
		x := x0 + (x1-x0)*u
		z := z0 + (z1-z0)*v
		cat := 4.0 * u * (1.0 - u)
		ripple := 0.08 * sag * math.Sin(v*math.Pi*3.0) * cat
		y := yEdge - sag*cat + ripple
		return mbzrVec3{x, y, z}
	}

	halfT := thick * 0.5
	for i := 0; i < segsU; i++ {
		u0 := float64(i) / float64(segsU)
		u1 := float64(i+1) / float64(segsU)
		for j := 0; j < segsV; j++ {
			v0 := float64(j) / float64(segsV)
			v1 := float64(j+1) / float64(segsV)

			p00 := eval(u0, v0)
			p10 := eval(u1, v0)
			p11 := eval(u1, v1)
			p01 := eval(u0, v1)

			// Top surface.
			m.AddFlatQuad(
				mbzrVec3{p00.x, p00.y + halfT, p00.z},
				mbzrVec3{p01.x, p01.y + halfT, p01.z},
				mbzrVec3{p11.x, p11.y + halfT, p11.z},
				mbzrVec3{p10.x, p10.y + halfT, p10.z},
				u0, v0, u1, v1,
			)
			// Bottom surface.
			m.AddFlatQuad(
				mbzrVec3{p10.x, p10.y - halfT, p10.z},
				mbzrVec3{p00.x, p00.y - halfT, p00.z},
				mbzrVec3{p01.x, p01.y - halfT, p01.z},
				mbzrVec3{p11.x, p11.y - halfT, p11.z},
				u1, v0, u0, v1,
			)
		}
	}
}

// mbzrAddPitchedAwning builds a striped sloped awning sloping from (xBack, yHigh) to (xFront, yLow) across Z=[z0, z1].
func mbzrAddPitchedAwning(matA, matB *mbzrSubmesh, xBack, xFront, z0, z1, yHigh, yLow, thick float64, stripes int) {
	if stripes < 2 {
		stripes = 2
	}
	dz := (z1 - z0) / float64(stripes)
	halfT := thick * 0.5
	valanceH := math.Abs(yHigh-yLow) * 0.28
	if valanceH < 0.08 {
		valanceH = 0.08
	}

	for i := 0; i < stripes; i++ {
		target := matA
		if i%2 == 1 {
			target = matB
		}
		sz0 := z0 + float64(i)*dz
		sz1 := sz0 + dz

		// Ensure consistent outward winding regardless of xFront > xBack or xFront < xBack.
		xMin, xMax := xBack, xFront
		yAtMin, yAtMax := yHigh, yLow
		if xFront < xBack {
			xMin, xMax = xFront, xBack
			yAtMin, yAtMax = yLow, yHigh
		}

		// Top sloped face.
		target.AddFlatQuad(
			mbzrVec3{xMin, yAtMin + halfT, sz1},
			mbzrVec3{xMax, yAtMax + halfT, sz1},
			mbzrVec3{xMax, yAtMax + halfT, sz0},
			mbzrVec3{xMin, yAtMin + halfT, sz0},
			0, 0, 1, 1,
		)
		// Bottom sloped face.
		target.AddFlatQuad(
			mbzrVec3{xMax, yAtMax - halfT, sz0},
			mbzrVec3{xMin, yAtMin - halfT, sz0},
			mbzrVec3{xMin, yAtMin - halfT, sz1},
			mbzrVec3{xMax, yAtMax - halfT, sz1},
			1, 0, 0, 1,
		)
		// Front valance flap hanging at xFront.
		mbzrAddBox(target, xFront, yLow-valanceH*0.5, 0.5*(sz0+sz1), thick*1.2, valanceH, dz*0.96)
	}
}

// mbzrAddCableArc adds a sagging catenary cable between p0 and p1.
func mbzrAddCableArc(m *mbzrSubmesh, p0, p1 mbzrVec3, sag, radius float64, steps int) {
	if steps < 3 || radius <= 0 {
		return
	}
	pts := make([]mbzrVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		pts[i] = mbzrVec3{
			x: p0.x + (p1.x-p0.x)*t,
			y: p0.y + (p1.y-p0.y)*t - sag*4.0*t*(1.0-t),
			z: p0.z + (p1.z-p0.z)*t,
		}
		if pts[i].y < radius*2.0 {
			pts[i].y = radius * 2.0
		}
	}
	for i := 0; i < steps; i++ {
		mbzrAddCylinder(m, pts[i], pts[i+1], radius, radius, 6, true, true)
	}
}

// mbzrAddBrassLantern builds a hanging hexagonal brass lantern with glowing glass core and suspension chain.
func mbzrAddBrassLantern(wares, light *mbzrSubmesh, cx, hangY, cz, scale float64, segs int) {
	chainLen := 0.32 * scale
	topY := hangY - chainLen
	bodyH := 0.34 * scale
	bodyR := 0.11 * scale
	botY := topY - bodyH
	if botY < 0.25 {
		return
	}

	// Suspension rod/chain.
	mbzrAddCylinder(wares, mbzrVec3{cx, hangY, cz}, mbzrVec3{cx, topY + 0.08*scale, cz}, 0.012*scale, 0.012*scale, 6, true, true)
	// Pointed dome cap.
	mbzrAddCylinder(wares, mbzrVec3{cx, topY, cz}, mbzrVec3{cx, topY + 0.09*scale, cz}, bodyR*1.15, 0.018*scale, 6, true, true)
	// Glowing lantern glass core.
	mbzrAddCylinder(light, mbzrVec3{cx, botY + 0.04*scale, cz}, mbzrVec3{cx, topY, cz}, bodyR*0.72, bodyR*0.86, 6, true, true)
	// Bottom finial.
	mbzrAddCylinder(wares, mbzrVec3{cx, botY - 0.05*scale, cz}, mbzrVec3{cx, botY + 0.04*scale, cz}, 0.014*scale, bodyR*0.82, 6, true, true)
	// Corner frame ribs.
	ribs := 6
	if segs < 8 {
		ribs = 4
	}
	for i := 0; i < ribs; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(ribs)
		rx0 := cx + math.Cos(a)*bodyR*0.78
		rz0 := cz + math.Sin(a)*bodyR*0.78
		rx1 := cx + math.Cos(a)*bodyR*0.92
		rz1 := cz + math.Sin(a)*bodyR*0.92
		mbzrAddCylinder(wares, mbzrVec3{rx0, botY + 0.04*scale, rz0}, mbzrVec3{rx1, topY, rz1}, 0.01*scale, 0.01*scale, 4, false, false)
	}
}

// mbzrAddPaperLantern builds an East Asian glowing ribbed paper lantern with dark wood caps and tassel.
func mbzrAddPaperLantern(wood, light *mbzrSubmesh, cx, cy, cz, r, h float64, segs int) {
	if cy-h*0.6 < 0.2 {
		return
	}
	sides := segs
	if sides > 12 {
		sides = 12
	}
	// Three stacked frustums approximating an oval paper globe.
	y0 := cy - h*0.5
	y1 := cy - h*0.25
	y2 := cy + h*0.25
	y3 := cy + h*0.5
	mbzrAddCylinder(light, mbzrVec3{cx, y0, cz}, mbzrVec3{cx, y1, cz}, r*0.55, r*0.96, sides, true, false)
	mbzrAddCylinder(light, mbzrVec3{cx, y1, cz}, mbzrVec3{cx, y2, cz}, r*0.96, r*0.96, sides, false, false)
	mbzrAddCylinder(light, mbzrVec3{cx, y2, cz}, mbzrVec3{cx, y3, cz}, r*0.96, r*0.55, sides, false, true)
	// Top and bottom lacquered wooden rims + hanging tassel.
	mbzrAddCylinder(wood, mbzrVec3{cx, y3, cz}, mbzrVec3{cx, y3 + h*0.09, cz}, r*0.58, r*0.52, sides, true, true)
	mbzrAddCylinder(wood, mbzrVec3{cx, y0 - h*0.08, cz}, mbzrVec3{cx, y0, cz}, r*0.50, r*0.56, sides, true, true)
	mbzrAddCylinder(wood, mbzrVec3{cx, y0 - h*0.26, cz}, mbzrVec3{cx, y0 - h*0.08, cz}, r*0.14, r*0.06, 6, true, true)
}

// mbzrAddSpiceBasket builds a tapered woven basket filled with a conical spice mound.
func mbzrAddSpiceBasket(wood, spice *mbzrSubmesh, cx, y0, cz, r, h float64, segs int) {
	sides := segs
	if sides > 12 {
		sides = 12
	}
	mbzrAddCylinder(wood, mbzrVec3{cx, y0, cz}, mbzrVec3{cx, y0 + h, cz}, r*0.76, r, sides, true, true)
	// Rim ring.
	mbzrAddCylinder(wood, mbzrVec3{cx, y0 + h*0.88, cz}, mbzrVec3{cx, y0 + h*1.04, cz}, r*1.05, r*1.05, sides, true, true)
	// Heaped spice cone.
	mbzrAddCylinder(spice, mbzrVec3{cx, y0 + h*0.96, cz}, mbzrVec3{cx, y0 + h*1.42, cz}, r*0.88, r*0.06, sides, false, true)
}

// mbzrAddBarrel builds a bulged wooden barrel with two metallic hoops.
func mbzrAddBarrel(wood, hoop *mbzrSubmesh, cx, y0, cz, r, h float64, segs int) {
	sides := segs
	if sides > 12 {
		sides = 12
	}
	mbzrAddCylinder(wood, mbzrVec3{cx, y0, cz}, mbzrVec3{cx, y0 + h*0.5, cz}, r*0.86, r, sides, true, false)
	mbzrAddCylinder(wood, mbzrVec3{cx, y0 + h*0.5, cz}, mbzrVec3{cx, y0 + h, cz}, r, r*0.86, sides, false, true)
	mbzrAddCylinder(hoop, mbzrVec3{cx, y0 + h*0.22, cz}, mbzrVec3{cx, y0 + h*0.28, cz}, r*0.96, r*0.97, sides, true, true)
	mbzrAddCylinder(hoop, mbzrVec3{cx, y0 + h*0.72, cz}, mbzrVec3{cx, y0 + h*0.78, cz}, r*0.97, r*0.96, sides, true, true)
}

// mbzrAddUrn builds a tapered brass/ceramic urn.
func mbzrAddUrn(wares *mbzrSubmesh, cx, y0, cz, r, h float64, segs int) {
	sides := segs
	if sides > 12 {
		sides = 12
	}
	mbzrAddCylinder(wares, mbzrVec3{cx, y0, cz}, mbzrVec3{cx, y0 + h*0.12, cz}, r*0.62, r*0.52, sides, true, false)
	mbzrAddCylinder(wares, mbzrVec3{cx, y0 + h*0.12, cz}, mbzrVec3{cx, y0 + h*0.55, cz}, r*0.52, r, sides, false, false)
	mbzrAddCylinder(wares, mbzrVec3{cx, y0 + h*0.55, cz}, mbzrVec3{cx, y0 + h*0.82, cz}, r, r*0.36, sides, false, false)
	mbzrAddCylinder(wares, mbzrVec3{cx, y0 + h*0.82, cz}, mbzrVec3{cx, y0 + h, cz}, r*0.36, r*0.52, sides, false, true)
}

// mbzrAddRolledCarpet builds a rolled woven carpet resting on the ground or leaning.
func mbzrAddRolledCarpet(mat *mbzrSubmesh, cx, y0, cz, r, length, yaw float64, segs int) {
	sides := segs
	if sides > 10 {
		sides = 10
	}
	dx := math.Sin(yaw) * length * 0.5
	dz := math.Cos(yaw) * length * 0.5
	p0 := mbzrVec3{cx - dx, y0 + r, cz - dz}
	p1 := mbzrVec3{cx + dx, y0 + r, cz + dz}
	mbzrAddCylinder(mat, p0, p1, r, r, sides, true, true)
}

// mbzrBuildSouk builds a Middle Eastern vaulted sandstone souk bazaar arcade.
func mbzrBuildSouk(cfg mbzrNormalizedOpts, rng *mbzrRNG, ms *mbzrMeshSet) {
	L, W, H := cfg.length, cfg.width, cfg.height
	halfL, halfW := L*0.5, W*0.5
	floorH := 0.14
	alcoveDepth := W * 0.24
	streetHalfW := halfW - alcoveDepth
	wallThick := 0.26
	springY := H * 0.62
	archTopY := H * 0.84

	// Grounded sandstone street paving and side curbs.
	mbzrAddBox(ms.wall, 0, floorH*0.5, 0, W, floorH, L)
	for _, sign := range []float64{-1, 1} {
		// Raised alcove plinths.
		mbzrAddBox(ms.wall, sign*(streetHalfW+alcoveDepth*0.5), floorH+0.05, 0, alcoveDepth, 0.10, L)
		// Outer backing walls enclosing the recessed merchant alcoves.
		mbzrAddBox(ms.wall, sign*(halfW-wallThick*0.5), H*0.48, 0, wallThick, H*0.96, L)
		// Parapet roof slab over alcoves.
		mbzrAddBox(ms.wall, sign*(streetHalfW+alcoveDepth*0.5), H*0.94, 0, alcoveDepth, H*0.12, L)
	}

	bayLen := L / float64(cfg.stalls)
	for i := 0; i < cfg.stalls; i++ {
		z0 := -halfL + float64(i)*bayLen
		z1 := z0 + bayLen
		zMid := 0.5 * (z0 + z1)

		// Overhead pointed sandstone vault ribs spanning the bazaar street.
		ribThick := math.Min(0.32, bayLen*0.14)
		mbzrAddArchRib(ms.wall, streetHalfW+0.12, springY, H*0.92, ribThick, z0-ribThick*0.45, z0+ribThick*0.45, cfg.segments, true)
		if i == cfg.stalls-1 {
			mbzrAddArchRib(ms.wall, streetHalfW+0.12, springY, H*0.92, ribThick, z1-ribThick*0.45, z1+ribThick*0.45, cfg.segments, true)
		}

		// Overhead draped sun-cloth canopies between arch ribs.
		if cfg.awnings {
			canopyMat := ms.awningA
			if i%2 == 1 {
				canopyMat = ms.awningB
			}
			sag := H * (0.11 + rng.Float64()*0.04)
			mbzrAddDrapedCanopy(canopyMat, -(streetHalfW + 0.05), streetHalfW+0.05, z0+ribThick*0.5, z1-ribThick*0.5, springY+0.12, sag, 0.03, 8, 4)
		}

		// Hanging brass lantern at the center of each bay.
		if cfg.lanterns {
			mbzrAddBrassLantern(ms.wares, ms.light, 0, H*0.90, zMid, 0.95+rng.Float64()*0.15, cfg.segments)
		}

		// Recessed merchant alcoves on both sides of the street.
		for _, sign := range []float64{-1, 1} {
			xFace := sign * streetHalfW
			xOuter := sign * (streetHalfW + wallThick)
			mbzrAddSideArchOpening(ms.wall, xFace, xOuter, z0, z1, springY*0.78, archTopY*0.86, H*0.94, cfg.segments, false)

			// Partition wall between adjacent stalls.
			mbzrAddBox(ms.wall, sign*(streetHalfW+alcoveDepth*0.5), H*0.46, z0, alcoveDepth, H*0.92, 0.16)

			// Timber counter inside the alcove.
			counterX := sign * (streetHalfW + alcoveDepth*0.36)
			counterH := 0.78
			mbzrAddBox(ms.wood, counterX, floorH+0.10+counterH*0.5, zMid, alcoveDepth*0.46, counterH, bayLen*0.64)

			// Stacked spice baskets along the street edge of the alcove.
			basketX := sign * (streetHalfW - 0.24)
			for b := 0; b < 2; b++ {
				bz := zMid + (float64(b)-0.5)*bayLen*0.34 + (rng.Float64()-0.5)*0.08
				spiceMat := ms.awningB
				if (i+b)%2 == 1 {
					spiceMat = ms.awningA
				}
				mbzrAddSpiceBasket(ms.wood, spiceMat, basketX, floorH, bz, 0.19+rng.Float64()*0.04, 0.28+rng.Float64()*0.06, cfg.segments)
			}

			// Rolled woven carpets & brass urn.
			carpetMat := ms.awningA
			if i%2 == 0 {
				carpetMat = ms.awningB
			}
			mbzrAddRolledCarpet(carpetMat, sign*(streetHalfW-0.16), floorH, z0+bayLen*0.20, 0.085, 0.72, rng.Float64()*0.35, cfg.segments)
			mbzrAddUrn(ms.wares, counterX, floorH+0.10+counterH, zMid+bayLen*0.18, 0.13, 0.36, cfg.segments)

			if cfg.lanterns {
				mbzrAddBrassLantern(ms.wares, ms.light, sign*(streetHalfW-0.28), springY*0.82, zMid, 0.65, cfg.segments)
			}
		}
	}
}

// mbzrBuildMedieval builds a cobbled village market square row of timber merchant stalls.
func mbzrBuildMedieval(cfg mbzrNormalizedOpts, rng *mbzrRNG, ms *mbzrMeshSet) {
	L, W, H := cfg.length, cfg.width, cfg.height
	halfL, halfW := L*0.5, W*0.5
	floorH := 0.12
	stallDepth := W * 0.28
	streetHalfW := halfW - stallDepth

	// Cobblestone road bed and timber curbstones.
	mbzrAddBox(ms.wall, 0, floorH*0.5, 0, W, floorH, L)
	for _, sign := range []float64{-1, 1} {
		mbzrAddBox(ms.wall, sign*streetHalfW, floorH+0.04, 0, 0.18, 0.08, L)
	}

	bayLen := L / float64(cfg.stalls)
	stallH := H * 0.82
	eaveFrontH := H * 0.64
	postW := 0.12

	for i := 0; i < cfg.stalls; i++ {
		z0 := -halfL + float64(i)*bayLen + 0.10
		z1 := -halfL + float64(i+1)*bayLen - 0.10
		zMid := 0.5 * (z0 + z1)
		sLen := z1 - z0
		if sLen < 0.6 {
			sLen = 0.6
		}

		for _, sign := range []float64{-1, 1} {
			xFront := sign * (streetHalfW + 0.14)
			xBack := sign * (halfW - 0.18)

			// Four corner timber posts.
			for _, pz := range []float64{z0 + postW*0.5, z1 - postW*0.5} {
				mbzrAddBox(ms.wood, xFront, floorH+eaveFrontH*0.5, pz, postW, eaveFrontH, postW)
				mbzrAddBox(ms.wood, xBack, floorH+stallH*0.5, pz, postW, stallH, postW)
				// Sloped side rafter.
				mbzrAddCylinder(ms.wood,
					mbzrVec3{xBack, floorH + stallH, pz},
					mbzrVec3{xFront - sign*0.24, floorH + eaveFrontH, pz},
					0.045, 0.045, 6, true, true)
			}

			// Top longitudinal beams and back wooden rail.
			mbzrAddBox(ms.wood, xFront, floorH+eaveFrontH, zMid, postW*0.9, postW*0.9, sLen)
			mbzrAddBox(ms.wood, xBack, floorH+stallH, zMid, postW*0.9, postW*0.9, sLen)
			mbzrAddBox(ms.wood, xBack, floorH+0.95, zMid, 0.06, 0.72, sLen-postW)

			// Wooden display counter with trestle legs and front fascia plank.
			counterX := 0.5 * (xFront + xBack)
			counterW := math.Abs(xBack-xFront) * 0.72
			counterH := 0.84
			mbzrAddBox(ms.wood, counterX, floorH+counterH, zMid, counterW, 0.08, sLen*0.88)
			mbzrAddBox(ms.wood, xFront+sign*0.10, floorH+counterH*0.5, zMid, 0.06, counterH, sLen*0.86)

			// Striped pitched canvas awning.
			if cfg.awnings {
				mat1, mat2 := ms.awningA, ms.awningB
				if (i+int(sign+1))%2 == 1 {
					mat1, mat2 = ms.awningB, ms.awningA
				}
				mbzrAddPitchedAwning(mat1, mat2, xBack+sign*0.14, xFront-sign*0.32, z0-0.06, z1+0.06, floorH+stallH+0.05, floorH+eaveFrontH-0.04, 0.035, 6)
			}

			// Crates, barrels, and display wares.
			crateX := xFront - sign*0.28
			mbzrAddBoxRotY(ms.wood, crateX, floorH+0.22, z0+sLen*0.24, 0.42, 0.44, 0.42, (rng.Float64()-0.5)*0.35)
			mbzrAddBarrel(ms.wood, ms.wares, crateX, floorH, z1-sLen*0.22, 0.24, 0.62, cfg.segments)

			// Wares on counter (spice baskets & iron/brass pots).
			mbzrAddSpiceBasket(ms.wood, ms.awningB, counterX, floorH+counterH+0.04, zMid-sLen*0.20, 0.16, 0.20, cfg.segments)
			mbzrAddUrn(ms.wares, counterX, floorH+counterH+0.04, zMid+sLen*0.18, 0.12, 0.30, cfg.segments)

			// Hanging lantern from front timber bracket.
			if cfg.lanterns {
				mbzrAddCylinder(ms.wares,
					mbzrVec3{xFront, floorH + eaveFrontH - 0.12, zMid},
					mbzrVec3{xFront - sign*0.38, floorH + eaveFrontH - 0.12, zMid},
					0.018, 0.018, 6, true, true)
				mbzrAddBrassLantern(ms.wares, ms.light, xFront-sign*0.34, floorH+eaveFrontH-0.12, zMid, 0.62, cfg.segments)
			}
		}
	}
}

// mbzrBuildNightMarket builds an East Asian night-market lantern street.
func mbzrBuildNightMarket(cfg mbzrNormalizedOpts, rng *mbzrRNG, ms *mbzrMeshSet) {
	L, W, H := cfg.length, cfg.width, cfg.height
	halfL, halfW := L*0.5, W*0.5
	floorH := 0.12
	boothDepth := W * 0.27
	streetHalfW := halfW - boothDepth

	// Dark alley stone pavement.
	mbzrAddBox(ms.wall, 0, floorH*0.5, 0, W, floorH, L)

	bayLen := L / float64(cfg.stalls)
	boothH := H * 0.78
	eaveH := H * 0.62

	for i := 0; i < cfg.stalls; i++ {
		z0 := -halfL + float64(i)*bayLen + 0.08
		z1 := -halfL + float64(i+1)*bayLen - 0.08
		zMid := 0.5 * (z0 + z1)
		bLen := z1 - z0

		for _, sign := range []float64{-1, 1} {
			xFront := sign * (streetHalfW + 0.10)
			xBack := sign * (halfW - 0.16)

			// Timber booth frame and back wall.
			for _, pz := range []float64{z0 + 0.07, z1 - 0.07} {
				mbzrAddBox(ms.wood, xFront, floorH+eaveH*0.5, pz, 0.11, eaveH, 0.11)
				mbzrAddBox(ms.wood, xBack, floorH+boothH*0.5, pz, 0.11, boothH, 0.11)
			}
			mbzrAddBox(ms.wood, xBack, floorH+boothH*0.5, zMid, 0.08, boothH, bLen)
			mbzrAddBox(ms.wood, xFront, floorH+eaveH, zMid, 0.10, 0.12, bLen)

			// Serving counter & steam-pot cauldrons.
			counterX := xFront + sign*boothDepth*0.35
			counterH := 0.86
			mbzrAddBox(ms.wood, counterX, floorH+counterH*0.5, zMid, boothDepth*0.62, counterH, bLen*0.92)
			// Metallic steam pots embedded on counter.
			mbzrAddCylinder(ms.wares, mbzrVec3{counterX, floorH + counterH, zMid - bLen*0.18}, mbzrVec3{counterX, floorH + counterH + 0.24, zMid - bLen*0.18}, 0.18, 0.20, cfg.segments, true, true)
			mbzrAddCylinder(ms.wares, mbzrVec3{counterX, floorH + counterH, zMid + bLen*0.18}, mbzrVec3{counterX, floorH + counterH + 0.20, zMid + bLen*0.18}, 0.15, 0.17, cfg.segments, true, true)

			// Sloped booth rain-eaves & vertical fabric noren signage banners.
			if cfg.awnings {
				mbzrAddPitchedAwning(ms.wall, ms.wood, xBack+sign*0.12, xFront-sign*0.36, z0-0.06, z1+0.06, floorH+boothH+0.08, floorH+eaveH-0.06, 0.05, 5)
				// Hanging vertical signage banners flanking each booth.
				bannerMat := ms.awningA
				if i%2 == 1 {
					bannerMat = ms.awningB
				}
				mbzrAddBox(bannerMat, xFront-sign*0.28, floorH+eaveH-0.44, z0+0.24, 0.03, 0.68, 0.34)
				mbzrAddBox(ms.awningB, xFront-sign*0.28, floorH+eaveH-0.38, z1-0.24, 0.03, 0.56, 0.30)
			}

			// Tall pole extending up to H for overhead lantern cables.
			mbzrAddCylinder(ms.wood,
				mbzrVec3{xFront, floorH + eaveH, z0 + 0.07},
				mbzrVec3{xFront, H * 0.96, z0 + 0.07},
				0.05, 0.04, 8, true, true)
		}

		// Overhead crisscrossing paper lantern strings.
		if cfg.lanterns {
			pL := mbzrVec3{-streetHalfW - 0.10, H * 0.94, z0 + 0.07}
			pR := mbzrVec3{streetHalfW + 0.10, H * 0.94, z1 - 0.07}
			sag := H * (0.10 + rng.Float64()*0.03)
			mbzrAddCableArc(ms.wares, pL, pR, sag, 0.014, 10)

			// Place 3 glowing red-and-gold paper lanterns along the crossing cable.
			for k := 1; k <= 3; k++ {
				t := float64(k) / 4.0
				lx := pL.x + (pR.x-pL.x)*t
				ly := pL.y + (pR.y-pL.y)*t - sag*4.0*t*(1.0-t) - 0.24
				lz := pL.z + (pR.z-pL.z)*t
				mbzrAddPaperLantern(ms.wood, ms.light, lx, ly, lz, 0.15, 0.30, cfg.segments)
			}

			// Reverse diagonal string for bustling crisscross density.
			pL2 := mbzrVec3{-streetHalfW - 0.10, H * 0.90, z1 - 0.07}
			pR2 := mbzrVec3{streetHalfW + 0.10, H * 0.90, z0 + 0.07}
			mbzrAddCableArc(ms.wares, pL2, pR2, sag*0.85, 0.012, 8)
			lx := 0.5 * (pL2.x + pR2.x)
			ly := 0.5*(pL2.y+pR2.y) - sag*0.85 - 0.22
			lz := 0.5 * (pL2.z + pR2.z)
			mbzrAddPaperLantern(ms.wood, ms.light, lx, ly, lz, 0.14, 0.28, cfg.segments)
		}
	}
}

// mbzrBuildMoroccan builds a Moroccan terracotta archway courtyard with mosaic fountain centerpiece.
func mbzrBuildMoroccan(cfg mbzrNormalizedOpts, rng *mbzrRNG, ms *mbzrMeshSet) {
	L, W, H := cfg.length, cfg.width, cfg.height
	halfL, halfW := L*0.5, W*0.5
	floorH := 0.14
	alcoveDepth := W * 0.22
	courtHalfW := halfW - alcoveDepth
	wallThick := 0.24
	springY := H * 0.56
	archTopY := H * 0.80

	// Tiled courtyard floor and geometric border band.
	mbzrAddBox(ms.wall, 0, floorH*0.5, 0, W, floorH, L)
	mbzrAddBox(ms.awningA, 0, floorH+0.015, 0, courtHalfW*1.85, 0.03, L*0.92)
	mbzrAddBox(ms.wall, 0, floorH+0.025, 0, courtHalfW*1.65, 0.02, L*0.86)

	// Central octagonal mosaic fountain centerpiece.
	fR := math.Min(courtHalfW*0.44, L*0.14)
	if fR < 0.45 {
		fR = 0.45
	}
	// Outer stepped basin wall + mosaic trim ring.
	mbzrAddCylinder(ms.wall, mbzrVec3{0, floorH, 0}, mbzrVec3{0, floorH + 0.46, 0}, fR, fR*1.04, 8, true, true)
	mbzrAddCylinder(ms.awningA, mbzrVec3{0, floorH + 0.44, 0}, mbzrVec3{0, floorH + 0.52, 0}, fR*1.08, fR*1.08, 8, true, true)
	// Central pedestal and tiered brass water spout.
	mbzrAddCylinder(ms.wall, mbzrVec3{0, floorH + 0.46, 0}, mbzrVec3{0, floorH + 1.05, 0}, fR*0.26, fR*0.18, 8, true, true)
	mbzrAddCylinder(ms.awningA, mbzrVec3{0, floorH + 1.02, 0}, mbzrVec3{0, floorH + 1.18, 0}, fR*0.18, fR*0.48, 8, true, true)
	mbzrAddCylinder(ms.wares, mbzrVec3{0, floorH + 1.18, 0}, mbzrVec3{0, floorH + 1.56, 0}, fR*0.10, fR*0.04, 8, true, true)

	// Terracotta horseshoe-arch colonnade along both sides.
	bayLen := L / float64(cfg.stalls)
	for _, sign := range []float64{-1, 1} {
		// Backing wall & tiled roof cornice.
		mbzrAddBox(ms.wall, sign*(halfW-wallThick*0.5), H*0.48, 0, wallThick, H*0.96, L)
		mbzrAddBox(ms.wall, sign*(courtHalfW+alcoveDepth*0.5), H*0.94, 0, alcoveDepth, H*0.12, L)
		// Geometric cobalt/saffron tile frieze band along upper cornice.
		mbzrAddBox(ms.awningA, sign*(courtHalfW-0.02), H*0.87, 0, 0.06, 0.18, L)
		mbzrAddBox(ms.awningB, sign*(courtHalfW-0.03), H*0.93, 0, 0.06, 0.09, L)
	}

	for i := 0; i < cfg.stalls; i++ {
		z0 := -halfL + float64(i)*bayLen
		z1 := z0 + bayLen
		zMid := 0.5 * (z0 + z1)

		// Draped silk awnings spanning high over the courtyard.
		if cfg.awnings {
			silkMat := ms.awningB
			if i%2 == 1 {
				silkMat = ms.awningA
			}
			sag := H * (0.10 + rng.Float64()*0.03)
			mbzrAddDrapedCanopy(silkMat, -(courtHalfW + 0.04), courtHalfW+0.04, z0+0.18, z1-0.18, H*0.86, sag, 0.025, 8, 4)
		}

		for _, sign := range []float64{-1, 1} {
			xFace := sign * courtHalfW
			xOuter := sign * (courtHalfW + wallThick)
			mbzrAddSideArchOpening(ms.wall, xFace, xOuter, z0, z1, springY, archTopY, H*0.94, cfg.segments, true)

			// Brass urns and spice baskets flanking the horseshoe arches.
			mbzrAddUrn(ms.wares, sign*(courtHalfW-0.22), floorH, z0+0.26, 0.16, 0.52, cfg.segments)
			mbzrAddSpiceBasket(ms.wood, ms.awningB, sign*(courtHalfW+0.36), floorH, zMid, 0.20, 0.30, cfg.segments)
			mbzrAddRolledCarpet(ms.awningA, sign*(courtHalfW+0.42), floorH, zMid+bayLen*0.24, 0.08, 0.68, rng.Float64()*0.4, cfg.segments)

			if cfg.lanterns {
				mbzrAddBrassLantern(ms.wares, ms.light, sign*(courtHalfW-0.18), archTopY*0.92, zMid, 0.72, cfg.segments)
			}
		}
	}
}

// mbzrBuildCyberpunk builds a dense sci-fi neon cyberpunk black-market alley.
func mbzrBuildCyberpunk(cfg mbzrNormalizedOpts, rng *mbzrRNG, ms *mbzrMeshSet) {
	L, W, H := cfg.length, cfg.width, cfg.height
	halfL, halfW := L*0.5, W*0.5
	floorH := 0.14
	boothDepth := W * 0.26
	streetHalfW := halfW - boothDepth

	// Industrial street deck with recessed center channel and side walkways.
	mbzrAddBox(ms.wall, 0, floorH*0.5, 0, W, floorH, L)
	for _, sign := range []float64{-1, 1} {
		mbzrAddBox(ms.wall, sign*(streetHalfW+boothDepth*0.5), floorH+0.06, 0, boothDepth, 0.12, L)
		// Continuous utility conduit pipe along curb.
		mbzrAddCylinder(ms.wares,
			mbzrVec3{sign * (streetHalfW + 0.04), floorH + 0.12, -halfL},
			mbzrVec3{sign * (streetHalfW + 0.04), floorH + 0.12, halfL},
			0.055, 0.055, 8, true, true)
	}

	bayLen := L / float64(cfg.stalls)
	boothH := H * 0.84
	canopyY := H * 0.66

	for i := 0; i < cfg.stalls; i++ {
		z0 := -halfL + float64(i)*bayLen
		z1 := z0 + bayLen
		zMid := 0.5 * (z0 + z1)

		// Overhead steel gantry beam spanning the alley.
		mbzrAddBox(ms.wall, 0, H*0.94, z0+0.12, W*0.96, 0.22, 0.20)
		if i == cfg.stalls-1 {
			mbzrAddBox(ms.wall, 0, H*0.94, z1-0.12, W*0.96, 0.22, 0.20)
		}

		// Overhead sagging cable bundles crisscrossing the alley.
		pA := mbzrVec3{-streetHalfW, H * 0.90, z0 + 0.15}
		pB := mbzrVec3{streetHalfW, H * 0.86, z1 - 0.15}
		mbzrAddCableArc(ms.wares, pA, pB, H*0.09, 0.028, 8)
		mbzrAddCableArc(ms.wares,
			mbzrVec3{-streetHalfW, H * 0.87, z1 - 0.15},
			mbzrVec3{streetHalfW, H * 0.91, z0 + 0.15},
			H*0.07, 0.022, 8)

		for _, sign := range []float64{-1, 1} {
			xFront := sign * (streetHalfW + 0.06)
			xBack := sign * (halfW - 0.14)

			// Heavy steel kiosk shell & vertical I-beam pillars.
			mbzrAddBox(ms.wall, xBack, floorH+boothH*0.5, zMid, 0.24, boothH, bayLen-0.06)
			mbzrAddBox(ms.wall, xFront, floorH+H*0.48, z0+0.10, 0.16, H*0.96, 0.16)
			if i == cfg.stalls-1 {
				mbzrAddBox(ms.wall, xFront, floorH+H*0.48, z1-0.10, 0.16, H*0.96, 0.16)
			}

			// Corrugated metallic vendor shutters (half-open roll-up shutter at top of kiosk).
			shutterH := boothH * 0.34
			mbzrAddBox(ms.wares, xFront+sign*0.08, floorH+boothH-shutterH*0.5, zMid, 0.08, shutterH, bayLen*0.84)
			// Vendor counter & tech crates.
			counterX := xFront + sign*boothDepth*0.36
			mbzrAddBox(ms.wood, counterX, floorH+0.12+0.45, zMid, boothDepth*0.58, 0.90, bayLen*0.84)
			mbzrAddBoxRotY(ms.wood, xFront-sign*0.26, floorH+0.26, z0+bayLen*0.24, 0.44, 0.52, 0.44, (rng.Float64()-0.5)*0.25)

			// Corrugated angled rain canopies.
			if cfg.awnings {
				mbzrAddPitchedAwning(ms.awningA, ms.wares, xFront+sign*0.16, xFront-sign*0.62, z0+0.06, z1-0.06, floorH+canopyY+0.18, floorH+canopyY-0.12, 0.045, 7)
			}

			// Glowing neon kanji/holo signboards and counter strip lights.
			if cfg.lanterns {
				// Projecting vertical neon signboard.
				signX := xFront - sign*0.52
				signY := H * (0.64 + rng.Float64()*0.10)
				signH := H * 0.34
				signZ := z0 + bayLen*0.25
				mbzrAddBox(ms.wares, signX, signY, signZ, 0.08, signH+0.08, 0.38)
				glowMat := ms.light
				if (i+int(sign+1))%2 == 1 {
					// Accent holo border + glowing core.
					mbzrAddBox(ms.awningB, signX, signY, signZ, 0.10, signH*0.92, 0.32)
				}
				mbzrAddBox(glowMat, signX, signY, signZ, 0.11, signH*0.82, 0.24)

				// Under-canopy horizontal neon light bar.
				mbzrAddBox(ms.light, xFront-sign*0.18, floorH+canopyY-0.18, zMid, 0.06, 0.06, bayLen*0.66)
			}
		}

		// Overhead holographic banner suspended from gantry.
		if cfg.lanterns && i%2 == 0 {
			mbzrAddBox(ms.wares, 0, H*0.82, z0+0.12, streetHalfW*1.15, 0.42, 0.08)
			mbzrAddBox(ms.light, 0, H*0.82, z0+0.12, streetHalfW*1.04, 0.30, 0.11)
		}
	}
}

func mbzrTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mbzrNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mbzrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mbzrRNG struct {
	state uint64
}

func mbzrNewRNG(seed int64) *mbzrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mbzrRNG{state: s}
}

func (r *mbzrRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mbzrRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mbzrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mbzrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mbzrCleanZero(v[0]), mbzrCleanZero(v[1]), mbzrCleanZero(v[2])}
}

func mbzrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbzrParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mbzrSRGBToLinear(float64(r) / 255.0),
		mbzrSRGBToLinear(float64(g) / 255.0),
		mbzrSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mbzrSRGBToLinear(c float64) float64 {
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

func mbzrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshbazaar-*.tmp")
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
