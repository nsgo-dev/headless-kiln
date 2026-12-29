package authormeshdam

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
	mcnmDefaultPreset       = "artdeco"
	mcnmDefaultWidth        = 14.0
	mcnmDefaultDepth        = 12.0
	mcnmDefaultHeight       = 10.0
	mcnmDefaultMarqueeDepth = 2.6
	mcnmDefaultBladeHeight  = 6.5
	mcnmDefaultPosters      = 4
	mcnmDefaultSegments     = 16
	mcnmDefaultSeed         = int64(1)

	mcnmMinPosters  = 0
	mcnmMaxPosters  = 12
	mcnmMinSegments = 6
	mcnmMaxSegments = 48
)

// MeshCinemaOptions configures BuildMeshCinema and WriteMeshCinemaGLB.
type MeshCinemaOptions struct {
	Preset       string
	Width        float64
	Depth        float64
	Height       float64
	MarqueeDepth float64
	BladeHeight  float64
	Posters      int
	Segments     int
	Seed         int64
	WallColor    string
	MarqueeColor string
	TrimColor    string
	GlassColor   string
	NeonColor    string
}

// DefaultMeshCinemaOptions returns the default procedural urban cinema generator options.
func DefaultMeshCinemaOptions() MeshCinemaOptions {
	return MeshCinemaOptions{
		Preset:       mcnmDefaultPreset,
		Width:        mcnmDefaultWidth,
		Depth:        mcnmDefaultDepth,
		Height:       mcnmDefaultHeight,
		MarqueeDepth: mcnmDefaultMarqueeDepth,
		BladeHeight:  mcnmDefaultBladeHeight,
		Posters:      mcnmDefaultPosters,
		Segments:     mcnmDefaultSegments,
		Seed:         mcnmDefaultSeed,
	}
}

// MeshCinemaReport summarizes a BuildMeshCinema or WriteMeshCinemaGLB run.
type MeshCinemaReport struct {
	Output       string     `json:"output,omitempty"`
	Preset       string     `json:"preset"`
	Width        float64    `json:"width"`
	Depth        float64    `json:"depth"`
	Height       float64    `json:"height"`
	MarqueeDepth float64    `json:"marqueeDepth"`
	BladeHeight  float64    `json:"bladeHeight"`
	Posters      int        `json:"posters"`
	Segments     int        `json:"segments"`
	Seed         int64      `json:"seed"`
	Vertices     int        `json:"vertices"`
	Triangles    int        `json:"triangles"`
	Submeshes    int        `json:"submeshes"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
}

type mcnmPresetPalette struct {
	wallHex      string
	marqueeHex   string
	trimHex      string
	glassHex     string
	neonHex      string
	wallRough    float32
	wallMetal    float32
	marqueeRough float32
	marqueeMetal float32
	trimRough    float32
	trimMetal    float32
	glassRough   float32
	glassMetal   float32
	neonEmissive float32
}

func mcnmPaletteForPreset(preset string) mcnmPresetPalette {
	switch preset {
	case "drivein":
		return mcnmPresetPalette{
			wallHex:      "#e6e2d6",
			marqueeHex:   "#2c5570",
			trimHex:      "#b2bac4",
			glassHex:     "#2b4354",
			neonHex:      "#ff5478",
			wallRough:    0.78,
			wallMetal:    0.04,
			marqueeRough: 0.36,
			marqueeMetal: 0.62,
			trimRough:    0.40,
			trimMetal:    0.82,
			glassRough:   0.12,
			glassMetal:   0.18,
			neonEmissive: 1.9,
		}
	case "multiplex":
		return mcnmPresetPalette{
			wallHex:      "#3c4450",
			marqueeHex:   "#adb7c2",
			trimHex:      "#232933",
			glassHex:     "#32688c",
			neonHex:      "#38c8ff",
			wallRough:    0.58,
			wallMetal:    0.25,
			marqueeRough: 0.28,
			marqueeMetal: 0.84,
			trimRough:    0.34,
			trimMetal:    0.76,
			glassRough:   0.08,
			glassMetal:   0.22,
			neonEmissive: 2.0,
		}
	case "indie":
		return mcnmPresetPalette{
			wallHex:      "#994333",
			marqueeHex:   "#f0e6d2",
			trimHex:      "#293d33",
			glassHex:     "#25343c",
			neonHex:      "#ffca5c",
			wallRough:    0.84,
			wallMetal:    0.02,
			marqueeRough: 0.38,
			marqueeMetal: 0.35,
			trimRough:    0.46,
			trimMetal:    0.45,
			glassRough:   0.12,
			glassMetal:   0.15,
			neonEmissive: 1.85,
		}
	case "cyberpunk":
		return mcnmPresetPalette{
			wallHex:      "#1d2029",
			marqueeHex:   "#2c3342",
			trimHex:      "#00d8f5",
			glassHex:     "#162638",
			neonHex:      "#ff2a9d",
			wallRough:    0.46,
			wallMetal:    0.52,
			marqueeRough: 0.34,
			marqueeMetal: 0.72,
			trimRough:    0.26,
			trimMetal:    0.86,
			glassRough:   0.09,
			glassMetal:   0.28,
			neonEmissive: 2.3,
		}
	default: // artdeco
		return mcnmPresetPalette{
			wallHex:      "#d9c3a0",
			marqueeHex:   "#8a241e",
			trimHex:      "#d6aa42",
			glassHex:     "#243a4b",
			neonHex:      "#ffad36",
			wallRough:    0.72,
			wallMetal:    0.05,
			marqueeRough: 0.34,
			marqueeMetal: 0.58,
			trimRough:    0.26,
			trimMetal:    0.88,
			glassRough:   0.10,
			glassMetal:   0.20,
			neonEmissive: 2.0,
		}
	}
}

type mcnmNormalizedOpts struct {
	preset       string
	width        float64
	depth        float64
	height       float64
	marqueeDepth float64
	bladeHeight  float64
	posters      int
	segments     int
	seed         int64
	wallColor    [3]float64
	marqueeColor [3]float64
	trimColor    [3]float64
	glassColor   [3]float64
	neonColor    [3]float64
	palette      mcnmPresetPalette
}

func mcnmNormalizeOptions(opts MeshCinemaOptions) (mcnmNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mcnmDefaultPreset
	}
	switch preset {
	case "artdeco", "drivein", "multiplex", "indie", "cyberpunk":
	default:
		return mcnmNormalizedOpts{}, fmt.Errorf("gen mesh cinema: unsupported preset %q (want artdeco, drivein, multiplex, indie, or cyberpunk)", opts.Preset)
	}

	if !mcnmIsFinite(opts.Width) || opts.Width <= 0 {
		return mcnmNormalizedOpts{}, fmt.Errorf("gen mesh cinema: width must be finite and > 0, got %v", opts.Width)
	}
	if !mcnmIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mcnmNormalizedOpts{}, fmt.Errorf("gen mesh cinema: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mcnmIsFinite(opts.Height) || opts.Height <= 0 {
		return mcnmNormalizedOpts{}, fmt.Errorf("gen mesh cinema: height must be finite and > 0, got %v", opts.Height)
	}
	if !mcnmIsFinite(opts.MarqueeDepth) || opts.MarqueeDepth <= 0 {
		return mcnmNormalizedOpts{}, fmt.Errorf("gen mesh cinema: marquee-depth must be finite and > 0, got %v", opts.MarqueeDepth)
	}
	if !mcnmIsFinite(opts.BladeHeight) || opts.BladeHeight < 0 {
		return mcnmNormalizedOpts{}, fmt.Errorf("gen mesh cinema: blade-height must be finite and >= 0, got %v", opts.BladeHeight)
	}
	if opts.Posters < mcnmMinPosters || opts.Posters > mcnmMaxPosters {
		return mcnmNormalizedOpts{}, fmt.Errorf("gen mesh cinema: posters must be in [%d, %d], got %d", mcnmMinPosters, mcnmMaxPosters, opts.Posters)
	}
	if opts.Segments < mcnmMinSegments || opts.Segments > mcnmMaxSegments {
		return mcnmNormalizedOpts{}, fmt.Errorf("gen mesh cinema: segments must be in [%d, %d], got %d", mcnmMinSegments, mcnmMaxSegments, opts.Segments)
	}

	pal := mcnmPaletteForPreset(preset)
	resolveColor := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mcnmParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	wallCol, err := resolveColor(opts.WallColor, pal.wallHex, "wall-color")
	if err != nil {
		return mcnmNormalizedOpts{}, err
	}
	marqueeCol, err := resolveColor(opts.MarqueeColor, pal.marqueeHex, "marquee-color")
	if err != nil {
		return mcnmNormalizedOpts{}, err
	}
	trimCol, err := resolveColor(opts.TrimColor, pal.trimHex, "trim-color")
	if err != nil {
		return mcnmNormalizedOpts{}, err
	}
	glassCol, err := resolveColor(opts.GlassColor, pal.glassHex, "glass-color")
	if err != nil {
		return mcnmNormalizedOpts{}, err
	}
	neonCol, err := resolveColor(opts.NeonColor, pal.neonHex, "neon-color")
	if err != nil {
		return mcnmNormalizedOpts{}, err
	}

	return mcnmNormalizedOpts{
		preset:       preset,
		width:        opts.Width,
		depth:        opts.Depth,
		height:       opts.Height,
		marqueeDepth: opts.MarqueeDepth,
		bladeHeight:  opts.BladeHeight,
		posters:      opts.Posters,
		segments:     opts.Segments,
		seed:         opts.Seed,
		wallColor:    wallCol,
		marqueeColor: marqueeCol,
		trimColor:    trimCol,
		glassColor:   glassCol,
		neonColor:    neonCol,
		palette:      pal,
	}, nil
}

type mcnmBuilderSet struct {
	wall    *mcnmSubmesh
	marquee *mcnmSubmesh
	trim    *mcnmSubmesh
	glass   *mcnmSubmesh
	neon    *mcnmSubmesh
}

// BuildMeshCinema constructs a deterministic procedural urban cinema building GLB model.
func BuildMeshCinema(opts MeshCinemaOptions) (*scenemodel.Built, MeshCinemaReport, error) {
	cfg, err := mcnmNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCinemaReport{}, err
	}

	ms := mcnmBuilderSet{
		wall:    &mcnmSubmesh{},
		marquee: &mcnmSubmesh{},
		trim:    &mcnmSubmesh{},
		glass:   &mcnmSubmesh{},
		neon:    &mcnmSubmesh{},
	}
	rng := mcnmNewRNG(cfg.seed)

	switch cfg.preset {
	case "artdeco":
		mcnmBuildArtDeco(cfg, rng, &ms)
	case "drivein":
		mcnmBuildDriveIn(cfg, rng, &ms)
	case "multiplex":
		mcnmBuildMultiplex(cfg, rng, &ms)
	case "indie":
		mcnmBuildIndie(cfg, rng, &ms)
	case "cyberpunk":
		mcnmBuildCyberpunk(cfg, rng, &ms)
	}

	pal := cfg.palette
	type mcnmSlot struct {
		mesh *mcnmSubmesh
		mat  scenemodel.Material
	}
	slots := []mcnmSlot{
		{
			mesh: ms.wall,
			mat: scenemodel.Material{
				Name:      "cinema_wall",
				BaseColor: math3d.Vec4{X: float32(cfg.wallColor[0]), Y: float32(cfg.wallColor[1]), Z: float32(cfg.wallColor[2]), W: 1},
				Roughness: pal.wallRough,
				Metallic:  pal.wallMetal,
			},
		},
		{
			mesh: ms.marquee,
			mat: scenemodel.Material{
				Name:      "cinema_marquee",
				BaseColor: math3d.Vec4{X: float32(cfg.marqueeColor[0]), Y: float32(cfg.marqueeColor[1]), Z: float32(cfg.marqueeColor[2]), W: 1},
				Roughness: pal.marqueeRough,
				Metallic:  pal.marqueeMetal,
			},
		},
		{
			mesh: ms.trim,
			mat: scenemodel.Material{
				Name:      "cinema_trim",
				BaseColor: math3d.Vec4{X: float32(cfg.trimColor[0]), Y: float32(cfg.trimColor[1]), Z: float32(cfg.trimColor[2]), W: 1},
				Roughness: pal.trimRough,
				Metallic:  pal.trimMetal,
			},
		},
		{
			mesh: ms.glass,
			mat: scenemodel.Material{
				Name:      "cinema_glass",
				BaseColor: math3d.Vec4{X: float32(cfg.glassColor[0]), Y: float32(cfg.glassColor[1]), Z: float32(cfg.glassColor[2]), W: 1},
				Roughness: pal.glassRough,
				Metallic:  pal.glassMetal,
			},
		},
		{
			mesh: ms.neon,
			mat: scenemodel.Material{
				Name:      "cinema_neon",
				BaseColor: math3d.Vec4{X: float32(cfg.neonColor[0]), Y: float32(cfg.neonColor[1]), Z: float32(cfg.neonColor[2]), W: 1},
				Roughness: 0.18,
				Metallic:  0.05,
				Emissive: math3d.Vec3{
					X: float32(cfg.neonColor[0]) * pal.neonEmissive,
					Y: float32(cfg.neonColor[1]) * pal.neonEmissive,
					Z: float32(cfg.neonColor[2]) * pal.neonEmissive,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   sl.mesh.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cinema")
	if err := root.AddChild(node); err != nil {
		return nil, MeshCinemaReport{}, fmt.Errorf("gen mesh cinema: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cinema": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cinema",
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

	rep := MeshCinemaReport{
		Preset:       cfg.preset,
		Width:        cfg.width,
		Depth:        cfg.depth,
		Height:       cfg.height,
		MarqueeDepth: cfg.marqueeDepth,
		BladeHeight:  cfg.bladeHeight,
		Posters:      cfg.posters,
		Segments:     cfg.segments,
		Seed:         cfg.seed,
		Vertices:     totalVerts,
		Triangles:    totalTris,
		Submeshes:    len(parts),
		BoundsMin:    mcnmCleanVec3(bMin),
		BoundsMax:    mcnmCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshCinemaGLB generates a procedural cinema building and writes it atomically to outPath.
func WriteMeshCinemaGLB(outPath string, opts MeshCinemaOptions) (MeshCinemaReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCinemaReport{}, errors.New("gen mesh cinema: output path is required")
	}

	built, rep, err := BuildMeshCinema(opts)
	if err != nil {
		return MeshCinemaReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCinemaReport{}, fmt.Errorf("gen mesh cinema: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCinemaReport{}, fmt.Errorf("gen mesh cinema: mkdir: %w", err)
	}
	if err := mcnmWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCinemaReport{}, fmt.Errorf("gen mesh cinema: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mcnmSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mcnmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mcnmVec3 struct {
	x, y, z float64
}

func mcnmAdd(a, b mcnmVec3) mcnmVec3 { return mcnmVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mcnmSub(a, b mcnmVec3) mcnmVec3 { return mcnmVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mcnmScale(a mcnmVec3, s float64) mcnmVec3 { return mcnmVec3{a.x * s, a.y * s, a.z * s} }

func mcnmDot(a, b mcnmVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mcnmCross(a, b mcnmVec3) mcnmVec3 {
	return mcnmVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mcnmUnit(a mcnmVec3) mcnmVec3 {
	nx, ny, nz := mcnmNormalize3(a.x, a.y, a.z)
	return mcnmVec3{nx, ny, nz}
}

func mcnmOrthoBasis(axis mcnmVec3) (mcnmVec3, mcnmVec3, mcnmVec3) {
	w := mcnmUnit(axis)
	ref := mcnmVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mcnmVec3{1, 0, 0}
	}
	u := mcnmUnit(mcnmCross(ref, w))
	v := mcnmUnit(mcnmCross(w, u))
	return u, v, w
}

func (m *mcnmSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcnmNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcnmSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

// mcnmAddQuadOriented emits a quad whose winding is verified against desired outward normal n.
func mcnmAddQuadOriented(m *mcnmSubmesh, a, b, c, d, n mcnmVec3, u0, v0, u1, v1 float64) {
	n = mcnmUnit(n)
	cross := mcnmCross(mcnmSub(b, a), mcnmSub(c, a))
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	if mcnmDot(cross, n) >= 0 {
		m.AddTri(ia, ib, ic)
		m.AddTri(ia, ic, id)
	} else {
		m.AddTri(ia, id, ic)
		m.AddTri(ia, ic, ib)
	}
}

// mcnmAddBox adds an axis-aligned box with outward normals and UVs.
func mcnmAddBox(m *mcnmSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	x0, x1 := cx-0.5*sx, cx+0.5*sx
	y0, y1 := cy-0.5*sy, cy+0.5*sy
	z0, z1 := cz-0.5*sz, cz+0.5*sz

	// +Z front
	mcnmAddQuadOriented(m,
		mcnmVec3{x0, y0, z1}, mcnmVec3{x1, y0, z1}, mcnmVec3{x1, y1, z1}, mcnmVec3{x0, y1, z1},
		mcnmVec3{0, 0, 1}, 0, 0, sx, sy)
	// -Z back
	mcnmAddQuadOriented(m,
		mcnmVec3{x1, y0, z0}, mcnmVec3{x0, y0, z0}, mcnmVec3{x0, y1, z0}, mcnmVec3{x1, y1, z0},
		mcnmVec3{0, 0, -1}, 0, 0, sx, sy)
	// +X right
	mcnmAddQuadOriented(m,
		mcnmVec3{x1, y0, z1}, mcnmVec3{x1, y0, z0}, mcnmVec3{x1, y1, z0}, mcnmVec3{x1, y1, z1},
		mcnmVec3{1, 0, 0}, 0, 0, sz, sy)
	// -X left
	mcnmAddQuadOriented(m,
		mcnmVec3{x0, y0, z0}, mcnmVec3{x0, y0, z1}, mcnmVec3{x0, y1, z1}, mcnmVec3{x0, y1, z0},
		mcnmVec3{-1, 0, 0}, 0, 0, sz, sy)
	// +Y top
	mcnmAddQuadOriented(m,
		mcnmVec3{x0, y1, z1}, mcnmVec3{x1, y1, z1}, mcnmVec3{x1, y1, z0}, mcnmVec3{x0, y1, z0},
		mcnmVec3{0, 1, 0}, 0, 0, sx, sz)
	// -Y bottom
	mcnmAddQuadOriented(m,
		mcnmVec3{x0, y0, z0}, mcnmVec3{x1, y0, z0}, mcnmVec3{x1, y0, z1}, mcnmVec3{x0, y0, z1},
		mcnmVec3{0, -1, 0}, 0, 0, sx, sz)
}

func mcnmAddBoxMinMax(m *mcnmSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	mcnmAddBox(m, 0.5*(x0+x1), 0.5*(y0+y1), 0.5*(z0+z1), x1-x0, y1-y0, z1-z0)
}

// mcnmAddHexahedron adds a 6-faced tilted/tapered block defined by bottom quad (b0..b3) and top quad (t0..t3).
func mcnmAddHexahedron(m *mcnmSubmesh, b0, b1, b2, b3, t0, t1, t2, t3 mcnmVec3) {
	center := mcnmScale(
		mcnmAdd(mcnmAdd(mcnmAdd(b0, b1), mcnmAdd(b2, b3)), mcnmAdd(mcnmAdd(t0, t1), mcnmAdd(t2, t3))),
		0.125,
	)
	emitFace := func(a, b, c, d mcnmVec3) {
		fc := mcnmScale(mcnmAdd(mcnmAdd(a, b), mcnmAdd(c, d)), 0.25)
		n := mcnmCross(mcnmSub(b, a), mcnmSub(c, a))
		if mcnmDot(n, mcnmSub(fc, center)) < 0 {
			n = mcnmScale(n, -1)
		}
		mcnmAddQuadOriented(m, a, b, c, d, n, 0, 0, 1, 1)
	}
	emitFace(b0, b1, b2, b3)
	emitFace(t0, t3, t2, t1)
	emitFace(b0, b1, t1, t0)
	emitFace(b1, b2, t2, t1)
	emitFace(b2, b3, t3, t2)
	emitFace(b3, b0, t0, t3)
}

// mcnmAddPrismY extrudes a convex polygon in XZ from y0 to y1 with outward normals and UVs.
func mcnmAddPrismY(m *mcnmSubmesh, poly [][2]float64, y0, y1 float64) {
	n := len(poly)
	if n < 3 || y1 <= y0+1e-8 {
		return
	}
	var cx, cz float64
	for _, p := range poly {
		cx += p[0]
		cz += p[1]
	}
	cx /= float64(n)
	cz /= float64(n)

	// Side walls.
	for i := 0; i < n; i++ {
		p0 := poly[i]
		p1 := poly[(i+1)%n]
		dx := p1[0] - p0[0]
		dz := p1[1] - p0[1]
		segLen := math.Hypot(dx, dz)
		if segLen < 1e-8 {
			continue
		}
		// Candidate normal perpendicular to edge in XZ, oriented away from centroid.
		nx, nz := dz/segLen, -dx/segLen
		mx, mz := 0.5*(p0[0]+p1[0]), 0.5*(p0[1]+p1[1])
		if nx*(mx-cx)+nz*(mz-cz) < 0 {
			nx, nz = -nx, -nz
		}
		mcnmAddQuadOriented(m,
			mcnmVec3{p0[0], y0, p0[1]},
			mcnmVec3{p1[0], y0, p1[1]},
			mcnmVec3{p1[0], y1, p1[1]},
			mcnmVec3{p0[0], y1, p0[1]},
			mcnmVec3{nx, 0, nz}, 0, 0, segLen, y1-y0)
	}

	// Top and bottom fans.
	topCenter := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	botCenter := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	for i := 0; i < n; i++ {
		p0 := poly[i]
		p1 := poly[(i+1)%n]
		a := mcnmVec3{p0[0], y1, p0[1]}
		b := mcnmVec3{p1[0], y1, p1[1]}
		c := mcnmVec3{cx, y1, cz}
		t0 := m.AddVertex(p0[0], y1, p0[1], 0, 1, 0, p0[0]-cx, p0[1]-cz)
		t1 := m.AddVertex(p1[0], y1, p1[1], 0, 1, 0, p1[0]-cx, p1[1]-cz)
		if mcnmCross(mcnmSub(a, c), mcnmSub(b, c)).y >= 0 {
			m.AddTri(topCenter, t0, t1)
		} else {
			m.AddTri(topCenter, t1, t0)
		}

		b0 := m.AddVertex(p0[0], y0, p0[1], 0, -1, 0, p0[0]-cx, p0[1]-cz)
		b1 := m.AddVertex(p1[0], y0, p1[1], 0, -1, 0, p1[0]-cx, p1[1]-cz)
		if mcnmCross(mcnmSub(a, c), mcnmSub(b, c)).y >= 0 {
			m.AddTri(botCenter, b1, b0)
		} else {
			m.AddTri(botCenter, b0, b1)
		}
	}
}

// mcnmAddCylinder adds a frustum/cylinder along p0 -> p1 with outward normals and UVs.
func mcnmAddCylinder(m *mcnmSubmesh, p0, p1 mcnmVec3, r0, r1 float64, sides int, flatSides, capStart, capEnd bool) {
	axis := mcnmSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mcnmOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mcnmVec3, rad, angle float64) mcnmVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mcnmAdd(base, mcnmAdd(mcnmScale(uAxis, rad*c), mcnmScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mcnmVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mcnmAdd(mcnmScale(uAxis, c), mcnmScale(vAxis, s))
		return mcnmUnit(mcnmAdd(mcnmScale(radDir, nr), mcnmScale(wAxis, nw)))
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

		if flatSides {
			n := ringNorm(0.5 * (t0 + t1))
			mcnmAddQuadOriented(m, a, b, c, d, n, u0, 0, u1, 1)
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
		nStart := mcnmScale(wAxis, -1)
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

// mcnmAddBulb adds a compact emissive marquee bulb sphere at (cx, cy, cz).
func mcnmAddBulb(m *mcnmSubmesh, cx, cy, cz, r float64) {
	if r <= 1e-6 {
		return
	}
	const segs = 6
	const rings = 4
	for j := 0; j < rings; j++ {
		phi0 := -0.5*math.Pi + math.Pi*float64(j)/float64(rings)
		phi1 := -0.5*math.Pi + math.Pi*float64(j+1)/float64(rings)
		c0, s0 := math.Cos(phi0), math.Sin(phi0)
		c1, s1 := math.Cos(phi1), math.Sin(phi1)
		v0 := float64(j) / float64(rings)
		v1 := float64(j+1) / float64(rings)
		for i := 0; i < segs; i++ {
			t0 := 2.0 * math.Pi * float64(i) / float64(segs)
			t1 := 2.0 * math.Pi * float64(i+1) / float64(segs)
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)

			p00 := mcnmVec3{cx + r*c0*math.Cos(t0), cy + r*s0, cz + r*c0*math.Sin(t0)}
			p10 := mcnmVec3{cx + r*c0*math.Cos(t1), cy + r*s0, cz + r*c0*math.Sin(t1)}
			p11 := mcnmVec3{cx + r*c1*math.Cos(t1), cy + r*s1, cz + r*c1*math.Sin(t1)}
			p01 := mcnmVec3{cx + r*c1*math.Cos(t0), cy + r*s1, cz + r*c1*math.Sin(t0)}

			n := mcnmUnit(mcnmSub(mcnmScale(mcnmAdd(mcnmAdd(p00, p10), mcnmAdd(p11, p01)), 0.25), mcnmVec3{cx, cy, cz}))
			if j == 0 {
				ia := m.AddVertex(p00.x, p00.y, p00.z, 0, -1, 0, u0, v0)
				ib := m.AddVertex(p11.x, p11.y, p11.z, n.x, n.y, n.z, u1, v1)
				ic := m.AddVertex(p01.x, p01.y, p01.z, n.x, n.y, n.z, u0, v1)
				if mcnmDot(mcnmCross(mcnmSub(p11, p00), mcnmSub(p01, p00)), n) >= 0 {
					m.AddTri(ia, ib, ic)
				} else {
					m.AddTri(ia, ic, ib)
				}
			} else if j == rings-1 {
				ia := m.AddVertex(p00.x, p00.y, p00.z, n.x, n.y, n.z, u0, v0)
				ib := m.AddVertex(p10.x, p10.y, p10.z, n.x, n.y, n.z, u1, v0)
				ic := m.AddVertex(p01.x, p01.y, p01.z, 0, 1, 0, u0, v1)
				if mcnmDot(mcnmCross(mcnmSub(p10, p00), mcnmSub(p01, p00)), n) >= 0 {
					m.AddTri(ia, ib, ic)
				} else {
					m.AddTri(ia, ic, ib)
				}
			} else {
				mcnmAddQuadOriented(m, p00, p10, p11, p01, n, u0, v0, u1, v1)
			}
		}
	}
}

// mcnmAddCurvedWall builds a thickened circular arc wall centered at (cx, cz) from angle a0 to a1.
// Angle 0 points along +Z, +angle turns toward +X: (x = cx + r*sin(a), z = cz + r*cos(a)).
func mcnmAddCurvedWall(m *mcnmSubmesh, cx, cz, rIn, rOut, y0, y1, a0, a1 float64, segs int) {
	if segs < 2 || rOut <= rIn+1e-6 || y1 <= y0+1e-6 {
		return
	}
	for i := 0; i < segs; i++ {
		t0 := a0 + (a1-a0)*float64(i)/float64(segs)
		t1 := a0 + (a1-a0)*float64(i+1)/float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		s0, c0 := math.Sin(t0), math.Cos(t0)
		s1, c1 := math.Sin(t1), math.Cos(t1)
		tm := 0.5 * (t0 + t1)
		sm, cm := math.Sin(tm), math.Cos(tm)

		o0b := mcnmVec3{cx + rOut*s0, y0, cz + rOut*c0}
		o1b := mcnmVec3{cx + rOut*s1, y0, cz + rOut*c1}
		o1t := mcnmVec3{cx + rOut*s1, y1, cz + rOut*c1}
		o0t := mcnmVec3{cx + rOut*s0, y1, cz + rOut*c0}

		i0b := mcnmVec3{cx + rIn*s0, y0, cz + rIn*c0}
		i1b := mcnmVec3{cx + rIn*s1, y0, cz + rIn*c1}
		i1t := mcnmVec3{cx + rIn*s1, y1, cz + rIn*c1}
		i0t := mcnmVec3{cx + rIn*s0, y1, cz + rIn*c0}

		// Outer, inner, top, bottom.
		mcnmAddQuadOriented(m, o0b, o1b, o1t, o0t, mcnmVec3{sm, 0, cm}, u0, 0, u1, 1)
		mcnmAddQuadOriented(m, i1b, i0b, i0t, i1t, mcnmVec3{-sm, 0, -cm}, u0, 0, u1, 1)
		mcnmAddQuadOriented(m, o0t, o1t, i1t, i0t, mcnmVec3{0, 1, 0}, u0, 0, u1, 1)
		mcnmAddQuadOriented(m, i0b, i1b, o1b, o0b, mcnmVec3{0, -1, 0}, u0, 0, u1, 1)

		if i == 0 {
			mcnmAddQuadOriented(m, i0b, o0b, o0t, i0t, mcnmVec3{-c0, 0, s0}, 0, 0, 1, 1)
		}
		if i == segs-1 {
			mcnmAddQuadOriented(m, o1b, i1b, i1t, o1t, mcnmVec3{c1, 0, -s1}, 0, 0, 1, 1)
		}
	}
}

// mcnmAddPosterLightbox places a framed illuminated movie poster case facing +Z at (cx, cy, frontZ).
func mcnmAddPosterLightbox(ms *mcnmBuilderSet, cx, cy, frontZ, pw, ph, depth float64) {
	frameT := math.Min(pw, ph) * 0.08
	// Outer brass/metal frame.
	mcnmAddBox(ms.trim, cx, cy+0.5*(ph-frameT), frontZ+0.5*depth, pw, frameT, depth)
	mcnmAddBox(ms.trim, cx, cy-0.5*(ph-frameT), frontZ+0.5*depth, pw, frameT, depth)
	mcnmAddBox(ms.trim, cx-0.5*(pw-frameT), cy, frontZ+0.5*depth, frameT, ph-2*frameT, depth)
	mcnmAddBox(ms.trim, cx+0.5*(pw-frameT), cy, frontZ+0.5*depth, frameT, ph-2*frameT, depth)
	// Backlit emissive poster panel.
	mcnmAddBox(ms.neon, cx, cy, frontZ+depth*0.35, pw-2.1*frameT, ph-2.1*frameT, depth*0.35)
	// Protective glass cover.
	mcnmAddBox(ms.glass, cx, cy, frontZ+depth*0.82, pw-2.0*frameT, ph-2.0*frameT, depth*0.18)
}

// mcnmAddDoubleDoors adds a pair of framed glass-and-brass cinema lobby doors facing +Z.
func mcnmAddDoubleDoors(ms *mcnmBuilderSet, cx, baseY, z, totalW, totalH, thick float64) {
	frameW := math.Min(totalW*0.06, 0.14)
	leafW := 0.5 * (totalW - 3*frameW)
	// Outer door jambs & lintel.
	mcnmAddBoxMinMax(ms.trim, cx-0.5*totalW, baseY, z-0.5*thick, cx-0.5*totalW+frameW, baseY+totalH, z+0.5*thick)
	mcnmAddBoxMinMax(ms.trim, cx+0.5*totalW-frameW, baseY, z-0.5*thick, cx+0.5*totalW, baseY+totalH, z+0.5*thick)
	mcnmAddBoxMinMax(ms.trim, cx-0.5*totalW, baseY+totalH-frameW, z-0.5*thick, cx+0.5*totalW, baseY+totalH, z+0.5*thick)
	// Center mullion.
	mcnmAddBoxMinMax(ms.trim, cx-0.4*frameW, baseY, z-0.45*thick, cx+0.4*frameW, baseY+totalH-frameW, z+0.45*thick)

	for _, sign := range []float64{-1, 1} {
		lx := cx + sign*(0.5*leafW+0.5*frameW)
		// Kickplate at bottom.
		kickH := totalH * 0.18
		mcnmAddBox(ms.trim, lx, baseY+0.5*kickH, z, leafW, kickH, thick*0.85)
		// Glazed door leaf.
		glassH := totalH - kickH - frameW*1.4
		mcnmAddBox(ms.glass, lx, baseY+kickH+0.5*glassH, z, leafW*0.92, glassH, thick*0.35)
		// Horizontal push bar & vertical pull handle.
		barY := baseY + totalH*0.44
		mcnmAddBox(ms.trim, lx, barY, z+0.62*thick, leafW*0.78, 0.045, 0.04)
		handleX := cx + sign*(0.85*frameW+0.09)
		mcnmAddCylinder(ms.trim,
			mcnmVec3{handleX, barY - 0.18, z + 0.72*thick},
			mcnmVec3{handleX, barY + 0.24, z + 0.72*thick},
			0.022, 0.022, 8, false, true, true)
	}
}

// mcnmBuildArtDeco builds a 1930s Art Deco neon movie palace with stepped terracotta facade,
// fluted pilasters, cantilevered triangular marquee with chasing bulbs, vertical neon blade tower,
// recessed glass-and-brass central ticket booth, movie poster lightboxes, and double brass lobby doors.
func mcnmBuildArtDeco(cfg mcnmNormalizedOpts, rng *mcnmRNG, ms *mcnmBuilderSet) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	mD := cfg.marqueeDepth
	frontZ := 0.5 * D
	backZ := -0.5 * D

	// Subtle seed variation.
	crownBias := 1.0 + (rng.Float64()-0.5)*0.04
	plinthH := math.Min(0.32, H*0.04)
	lobbyH := math.Min(H*0.38, 4.0)
	recessDepth := math.Min(D*0.24, 2.8)
	lobbyW := W * 0.56

	// Grounded sidewalk plinth & entrance threshold.
	mcnmAddBoxMinMax(ms.trim, -0.5*W-0.2, 0, backZ, 0.5*W+0.2, plinthH, frontZ+0.35)

	// Main auditorium volume behind the recessed lobby.
	audH := H * 0.84
	mcnmAddBoxMinMax(ms.wall, -0.5*W, plinthH, backZ, 0.5*W, audH, frontZ-recessDepth)

	// Left and right flanking ground-floor facade piers framing the recessed lobby.
	wingW := 0.5 * (W - lobbyW)
	mcnmAddBoxMinMax(ms.wall, -0.5*W, plinthH, frontZ-recessDepth, -0.5*lobbyW, lobbyH, frontZ)
	mcnmAddBoxMinMax(ms.wall, 0.5*lobbyW, plinthH, frontZ-recessDepth, 0.5*W, lobbyH, frontZ)

	// Upper front facade wall above the lobby recess.
	mcnmAddBoxMinMax(ms.wall, -0.5*W, lobbyH, frontZ-recessDepth, 0.5*W, H*0.82, frontZ)

	// Stepped Art Deco ziggurat facade tiers.
	tier1W := W * 0.72
	tier1H := H * 0.91
	tier2W := W * 0.42 * crownBias
	tier2H := H
	mcnmAddBoxMinMax(ms.wall, -0.5*tier1W, H*0.82, frontZ-1.4, 0.5*tier1W, tier1H, frontZ+0.12)
	mcnmAddBoxMinMax(ms.wall, -0.5*tier2W, tier1H, frontZ-1.2, 0.5*tier2W, tier2H, frontZ+0.24)

	// Horizontal brass Art Deco cornice trims on every stepped tier.
	mcnmAddBoxMinMax(ms.trim, -0.5*W-0.12, H*0.81, frontZ-0.25, 0.5*W+0.12, H*0.835, frontZ+0.22)
	mcnmAddBoxMinMax(ms.trim, -0.5*tier1W-0.10, tier1H-0.14, frontZ-1.45, 0.5*tier1W+0.10, tier1H+0.08, frontZ+0.28)
	mcnmAddBoxMinMax(ms.trim, -0.5*tier2W-0.10, tier2H-0.16, frontZ-1.25, 0.5*tier2W+0.10, tier2H+0.06, frontZ+0.36)

	// Fluted vertical Art Deco pilasters across the front facade.
	pilasterCount := 6
	if W >= 16 {
		pilasterCount = 8
	}
	for i := 0; i < pilasterCount; i++ {
		frac := float64(i) / float64(pilasterCount-1)
		px := -0.46*W + frac*0.92*W
		pTop := H * 0.82
		if math.Abs(px) < 0.48*tier1W {
			pTop = tier1H
		}
		if math.Abs(px) < 0.46*tier2W {
			pTop = tier2H - 0.14
		}
		pBot := lobbyH
		if math.Abs(px) > 0.5*lobbyW {
			pBot = plinthH
		}
		pW := math.Max(0.32, W*0.028)
		mcnmAddBoxMinMax(ms.wall, px-0.5*pW, pBot, frontZ-0.05, px+0.5*pW, pTop, frontZ+0.28)
		// Twin vertical fluted brass ribs per pilaster.
		for _, off := range []float64{-0.26 * pW, 0.26 * pW} {
			mcnmAddBoxMinMax(ms.trim, px+off-0.04, pBot, frontZ+0.26, px+off+0.04, pTop, frontZ+0.36)
		}
	}

	// Decorative Art Deco sunburst neon vertical fins on central crown.
	for i := -2; i <= 2; i++ {
		fx := float64(i) * (tier2W * 0.15)
		fh := (tier2H - lobbyH - 1.2) * (1.0 - 0.14*math.Abs(float64(i)))
		if fh > 0.6 {
			mcnmAddBox(ms.neon, fx, lobbyH+1.2+0.5*fh, frontZ+0.30, 0.09, fh, 0.08)
		}
	}

	// Recessed lobby back wall, terrazzo soffit, and double brass lobby doors.
	doorZ := frontZ - recessDepth + 0.08
	doorH := math.Min(lobbyH-0.5, 2.75)
	doorPairW := math.Min(lobbyW*0.36, 2.4)
	for _, sign := range []float64{-1, 1} {
		dx := sign * (lobbyW * 0.25)
		mcnmAddDoubleDoors(ms, dx, plinthH, doorZ, doorPairW, doorH, 0.14)
	}
	// Lobby ceiling soffit glow strip.
	mcnmAddBox(ms.neon, 0, lobbyH-0.08, frontZ-0.5*recessDepth, lobbyW*0.86, 0.08, recessDepth*0.72)

	// Recessed glass-and-brass central ticket booth.
	boothZ := frontZ - recessDepth*0.32
	boothR := math.Min(lobbyW*0.14, 0.95)
	boothH := math.Min(lobbyH-0.45, 2.65)
	boothSides := 6
	boothBasePoly := make([][2]float64, boothSides)
	boothGlassPoly := make([][2]float64, boothSides)
	for i := 0; i < boothSides; i++ {
		a := math.Pi/6.0 + 2.0*math.Pi*float64(i)/float64(boothSides)
		boothBasePoly[i] = [2]float64{boothR * math.Cos(a), boothZ + boothR*math.Sin(a)}
		boothGlassPoly[i] = [2]float64{boothR * 0.92 * math.Cos(a), boothZ + boothR*0.92*math.Sin(a)}
	}
	// Wainscot base, brass counter ledge, glass cabin, corner mullions, and stepped brass cap.
	mcnmAddPrismY(ms.wall, boothBasePoly, plinthH, plinthH+boothH*0.38)
	mcnmAddPrismY(ms.trim, boothBasePoly, plinthH+boothH*0.38, plinthH+boothH*0.43)
	mcnmAddPrismY(ms.glass, boothGlassPoly, plinthH+boothH*0.43, plinthH+boothH*0.88)
	mcnmAddPrismY(ms.trim, boothBasePoly, plinthH+boothH*0.88, plinthH+boothH)
	for i := 0; i < boothSides; i++ {
		p := boothBasePoly[i]
		mcnmAddCylinder(ms.trim,
			mcnmVec3{p[0], plinthH + boothH*0.43, p[1]},
			mcnmVec3{p[0], plinthH + boothH*0.88, p[1]},
			0.038, 0.038, 6, true, true, true)
	}
	// Glowing interior ticket-booth pendant globe.
	mcnmAddBulb(ms.neon, 0, plinthH+boothH*0.76, boothZ, boothR*0.22)

	// Framed movie poster lightboxes on flanking facade wings.
	if cfg.posters > 0 {
		leftCount := (cfg.posters + 1) / 2
		rightCount := cfg.posters / 2
		placeWingPosters := func(xStart, xEnd float64, count int) {
			if count <= 0 {
				return
			}
			span := math.Abs(xEnd - xStart)
			pw := math.Min((span*0.82)/float64(count), 1.15)
			ph := math.Min(lobbyH*0.56, pw*1.45)
			cy := plinthH + lobbyH*0.44 + (rng.Float64()-0.5)*0.08
			for i := 0; i < count; i++ {
				t := (float64(i) + 0.5) / float64(count)
				cx := xStart + (xEnd-xStart)*t
				mcnmAddPosterLightbox(ms, cx, cy, frontZ, pw, ph, 0.14)
			}
		}
		placeWingPosters(-0.5*W+0.25, -0.5*lobbyW-0.25, leftCount)
		placeWingPosters(0.5*lobbyW+0.25, 0.5*W-0.25, rightCount)
	}

	// Cantilevered illuminated triangular/trapezoidal marquee canopy.
	marqY0 := lobbyH - 0.05
	marqH := math.Min(1.45, H*0.16)
	marqY1 := marqY0 + marqH
	marqBackW := math.Min(W*0.76, lobbyW+wingW*0.9)
	marqProwW := marqBackW * 0.28
	marqPoly := [][2]float64{
		{-0.5 * marqBackW, frontZ - 0.10},
		{0.5 * marqBackW, frontZ - 0.10},
		{0.5 * marqProwW, frontZ + mD},
		{-0.5 * marqProwW, frontZ + mD},
	}
	mcnmAddPrismY(ms.marquee, marqPoly, marqY0, marqY1)

	// Upper and lower brass marquee trim lips.
	lipPoly := [][2]float64{
		{-0.5*marqBackW - 0.10, frontZ - 0.10},
		{0.5*marqBackW + 0.10, frontZ - 0.10},
		{0.5*marqProwW + 0.10, frontZ + mD + 0.10},
		{-0.5*marqProwW - 0.10, frontZ + mD + 0.10},
	}
	mcnmAddPrismY(ms.trim, lipPoly, marqY0-0.08, marqY0+0.04)
	mcnmAddPrismY(ms.trim, lipPoly, marqY1-0.04, marqY1+0.10)

	// Illuminated backlit marquee panels + letter-track rails on front, left, and right angled faces.
	addMarqueeFacePanel := func(p0, p1 [2]float64) {
		dx := p1[0] - p0[0]
		dz := p1[1] - p0[1]
		segLen := math.Hypot(dx, dz)
		if segLen < 0.4 {
			return
		}
		nx, nz := dz/segLen, -dx/segLen
		mx, mz := 0.5*(p0[0]+p1[0]), 0.5*(p0[1]+p1[1])
		if nx*mx+nz*(mz-frontZ) < 0 {
			nx, nz = -nx, -nz
		}
		// Inset ends slightly.
		inset := 0.08
		q0x, q0z := p0[0]+dx*inset, p0[1]+dz*inset
		q1x, q1z := p1[0]-dx*inset, p1[1]-dz*inset
		off := 0.055
		a := mcnmVec3{q0x + nx*off, marqY0 + marqH*0.18, q0z + nz*off}
		b := mcnmVec3{q1x + nx*off, marqY0 + marqH*0.18, q1z + nz*off}
		c := mcnmVec3{q1x + nx*off, marqY1 - marqH*0.18, q1z + nz*off}
		d := mcnmVec3{q0x + nx*off, marqY1 - marqH*0.18, q0z + nz*off}
		mcnmAddQuadOriented(ms.neon, a, b, c, d, mcnmVec3{nx, 0, nz}, 0, 0, segLen, marqH*0.64)

		// Three horizontal letter-track rails across the backlit face.
		for r := 1; r <= 3; r++ {
			ry := marqY0 + marqH*(0.18+0.64*float64(r)/4.0)
			mcnmAddCylinder(ms.trim,
				mcnmVec3{q0x + nx*(off+0.025), ry, q0z + nz*(off+0.025)},
				mcnmVec3{q1x + nx*(off+0.025), ry, q1z + nz*(off+0.025)},
				0.014, 0.014, 6, true, true, true)
		}

		// Chasing bulb rows along top and bottom marquee edges.
		bulbCount := int(math.Max(4, math.Round(segLen/0.34)))
		for bi := 0; bi <= bulbCount; bi++ {
			bt := float64(bi) / float64(bulbCount)
			bx := p0[0] + dx*bt + nx*0.11
			bz := p0[1] + dz*bt + nz*0.11
			mcnmAddBulb(ms.neon, bx, marqY1+0.05, bz, 0.055)
			mcnmAddBulb(ms.neon, bx, marqY0-0.04, bz, 0.055)
		}
	}
	addMarqueeFacePanel(marqPoly[1], marqPoly[2])
	addMarqueeFacePanel(marqPoly[2], marqPoly[3])
	addMarqueeFacePanel(marqPoly[3], marqPoly[0])

	// Cantilevered steel tie-rods anchoring the marquee to the upper facade.
	for _, sign := range []float64{-1, 1} {
		mcnmAddCylinder(ms.trim,
			mcnmVec3{sign * marqBackW * 0.34, marqY1 + 0.05, frontZ + mD*0.55},
			mcnmVec3{sign * marqBackW * 0.34, marqY1 + 1.85, frontZ + 0.05},
			0.045, 0.045, 8, false, true, true)
	}

	// Tall vertical Art Deco neon blade sign tower.
	if cfg.bladeHeight > 0 {
		bladeY0 := marqY1 + 0.10
		bladeY1 := bladeY0 + cfg.bladeHeight
		bladeW := math.Min(0.55, W*0.045)
		bladeDepth := math.Min(mD*0.62, 1.55)
		bladeZ0 := frontZ + 0.35
		bladeZ1 := bladeZ0 + bladeDepth

		// Main blade casing.
		mcnmAddBoxMinMax(ms.marquee, -0.5*bladeW, bladeY0, bladeZ0, 0.5*bladeW, bladeY1, bladeZ1)
		// Stepped Art Deco cap and finial spire.
		mcnmAddBoxMinMax(ms.trim, -0.6*bladeW, bladeY1, bladeZ0-0.05, 0.6*bladeW, bladeY1+0.24, bladeZ1+0.08)
		mcnmAddCylinder(ms.trim,
			mcnmVec3{0, bladeY1 + 0.24, 0.5 * (bladeZ0 + bladeZ1)},
			mcnmVec3{0, bladeY1 + 0.95, 0.5 * (bladeZ0 + bladeZ1)},
			0.09, 0.015, 8, false, true, true)

		// Steel mounting brackets linking blade back to facade.
		for k := 0; k < 3; k++ {
			by := bladeY0 + cfg.bladeHeight*(0.2+0.3*float64(k))
			if by < tier2H-0.2 {
				mcnmAddBox(ms.trim, 0, by, frontZ+0.20, bladeW*0.7, 0.14, 0.42)
			}
		}

		// Vertical neon border tubes & stacked emissive letter blocks on both sides + front spine.
		mcnmAddCylinder(ms.neon,
			mcnmVec3{0, bladeY0 + 0.15, bladeZ1 + 0.07},
			mcnmVec3{0, bladeY1 - 0.15, bladeZ1 + 0.07},
			0.055, 0.055, 8, false, true, true)

		letterCount := int(math.Max(4, math.Min(8, math.Floor(cfg.bladeHeight/0.85))))
		for i := 0; i < letterCount; i++ {
			ly := bladeY0 + 0.45 + (cfg.bladeHeight-0.9)*(float64(i)+0.5)/float64(letterCount)
			lh := math.Min(0.46, (cfg.bladeHeight-0.9)/float64(letterCount)*0.62)
			for _, sign := range []float64{-1, 1} {
				mcnmAddBox(ms.neon, sign*(0.5*bladeW+0.04), ly, 0.5*(bladeZ0+bladeZ1), 0.06, lh, bladeDepth*0.62)
			}
		}
	}
}

// mcnmBuildDriveIn builds a retro 1950s outdoor drive-in theater with a giant tilted truss-backed
// movie screen, glowing screen face, retro neon sign frame, rear projection booth, and speaker-post rows.
func mcnmBuildDriveIn(cfg mcnmNormalizedOpts, rng *mcnmRNG, ms *mcnmBuilderSet) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	screenZ := -0.32 * D
	screenBotY := math.Max(2.2, H*0.28)
	screenTopY := H
	screenH := screenTopY - screenBotY
	tiltOffset := screenH * 0.09 // tilted slightly downward toward +Z viewers

	// Concrete screen foundation pad grounded at Y = 0.
	mcnmAddBoxMinMax(ms.wall, -0.52*W, 0, screenZ-2.0, 0.52*W, 0.35, screenZ+1.2)

	// Giant tilted screen backing shell (hexahedron tilted forward at top).
	thick := 0.55
	b0 := mcnmVec3{-0.5 * W, screenBotY, screenZ - thick}
	b1 := mcnmVec3{0.5 * W, screenBotY, screenZ - thick}
	b2 := mcnmVec3{0.5 * W, screenBotY, screenZ}
	b3 := mcnmVec3{-0.5 * W, screenBotY, screenZ}
	t0 := mcnmVec3{-0.5 * W, screenTopY, screenZ - thick + tiltOffset}
	t1 := mcnmVec3{0.5 * W, screenTopY, screenZ - thick + tiltOffset}
	t2 := mcnmVec3{0.5 * W, screenTopY, screenZ + tiltOffset}
	t3 := mcnmVec3{-0.5 * W, screenTopY, screenZ + tiltOffset}
	mcnmAddHexahedron(ms.marquee, b0, b1, b2, b3, t0, t1, t2, t3)

	// Glowing movie screen face recessed inside a dark border frame.
	padX := W * 0.055
	padY := screenH * 0.08
	zAt := func(y float64) float64 {
		frac := (y - screenBotY) / screenH
		return screenZ + tiltOffset*frac + 0.06
	}
	sb := screenBotY + padY
	st := screenTopY - padY
	screenNormal := mcnmUnit(mcnmVec3{0, -tiltOffset, screenH})
	mcnmAddQuadOriented(ms.neon,
		mcnmVec3{-0.5*W + padX, sb, zAt(sb)},
		mcnmVec3{0.5*W - padX, sb, zAt(sb)},
		mcnmVec3{0.5*W - padX, st, zAt(st)},
		mcnmVec3{-0.5*W + padX, st, zAt(st)},
		screenNormal, 0, 0, 1, 1)

	// Retro 1950s wing fins flanking the screen.
	for _, sign := range []float64{-1, 1} {
		xIn := sign * 0.5 * W
		xOut := sign * (0.5*W + math.Min(1.2, W*0.09))
		mcnmAddBoxMinMax(ms.marquee, xIn, screenBotY+0.4, screenZ-0.35, xOut, screenTopY-0.5, screenZ+0.35)
		mcnmAddCylinder(ms.neon,
			mcnmVec3{xOut, screenBotY + 0.6, screenZ + 0.38},
			mcnmVec3{xOut, screenTopY - 0.7, screenZ + 0.38},
			0.06, 0.06, 8, false, true, true)
	}

	// Exposed steel structural truss tower behind the screen.
	trussCols := 4
	if W >= 16 {
		trussCols = 5
	}
	rearZ := screenZ - math.Max(1.8, D*0.18)
	for i := 0; i < trussCols; i++ {
		frac := float64(i) / float64(trussCols-1)
		tx := -0.44*W + frac*0.88*W
		// Front & rear vertical steel columns.
		mcnmAddCylinder(ms.trim, mcnmVec3{tx, 0.35, screenZ - 0.45}, mcnmVec3{tx, screenTopY - 0.3, screenZ - 0.45 + tiltOffset}, 0.16, 0.14, 8, true, true, true)
		mcnmAddCylinder(ms.trim, mcnmVec3{tx, 0.35, rearZ}, mcnmVec3{tx, screenTopY * 0.86, rearZ + 0.3}, 0.15, 0.12, 8, true, true, true)
		// Diagonal side-frame truss struts.
		levels := 4
		for lv := 0; lv < levels; lv++ {
			yA := 0.35 + (screenTopY*0.85-0.35)*float64(lv)/float64(levels)
			yB := 0.35 + (screenTopY*0.85-0.35)*float64(lv+1)/float64(levels)
			mcnmAddCylinder(ms.trim, mcnmVec3{tx, yA, screenZ - 0.45}, mcnmVec3{tx, yA, rearZ}, 0.08, 0.08, 6, true, true, true)
			mcnmAddCylinder(ms.trim, mcnmVec3{tx, yA, rearZ}, mcnmVec3{tx, yB, screenZ - 0.45}, 0.07, 0.07, 6, true, true, true)
		}
		// Horizontal girts & X-bracing between adjacent columns.
		if i < trussCols-1 {
			nx := -0.44*W + (float64(i+1)/float64(trussCols-1))*0.88*W
			for lv := 1; lv <= 3; lv++ {
				yL := screenBotY*0.4 + (screenTopY-screenBotY*0.4)*float64(lv)/3.5
				mcnmAddCylinder(ms.trim, mcnmVec3{tx, yL, rearZ}, mcnmVec3{nx, yL, rearZ}, 0.075, 0.075, 6, true, true, true)
			}
			mcnmAddCylinder(ms.trim, mcnmVec3{tx, 0.5, rearZ}, mcnmVec3{nx, screenBotY + 1.5, rearZ}, 0.06, 0.06, 6, true, true, true)
			mcnmAddCylinder(ms.trim, mcnmVec3{nx, 0.5, rearZ}, mcnmVec3{tx, screenBotY + 1.5, rearZ}, 0.06, 0.06, 6, true, true, true)
		}
	}

	// Retro 1950s neon marquee crest / sign frame above or below screen.
	if cfg.bladeHeight > 0 {
		crestH := math.Min(cfg.bladeHeight*0.45, 2.8)
		crestW := W * 0.62
		crestY0 := screenTopY + 0.15
		crestY1 := crestY0 + crestH
		crestZ := screenZ + tiltOffset
		mcnmAddBoxMinMax(ms.marquee, -0.5*crestW, crestY0, crestZ-0.35, 0.5*crestW, crestY1, crestZ+0.15)
		mcnmAddBoxMinMax(ms.trim, -0.52*crestW, crestY0-0.08, crestZ-0.38, 0.52*crestW, crestY0+0.06, crestZ+0.20)
		mcnmAddBoxMinMax(ms.trim, -0.52*crestW, crestY1-0.06, crestZ-0.38, 0.52*crestW, crestY1+0.08, crestZ+0.20)
		// Retro horizontal neon bars across the crest.
		for k := 0; k < 3; k++ {
			ny := crestY0 + crestH*(0.24+0.26*float64(k))
			mcnmAddCylinder(ms.neon,
				mcnmVec3{-0.46 * crestW, ny, crestZ + 0.22},
				mcnmVec3{0.46 * crestW, ny, crestZ + 0.22},
				0.065, 0.065, 8, false, true, true)
		}
	}

	// Rear projection booth & snack bar building at +Z end of lot.
	boothW := math.Min(W*0.46, 6.2)
	boothD := math.Min(D*0.24, 3.2)
	boothH := math.Min(H*0.34, 3.2)
	boothZ := 0.5*D - 0.5*boothD
	mcnmAddBoxMinMax(ms.wall, -0.5*boothW, 0, boothZ-0.5*boothD, 0.5*boothW, boothH, boothZ+0.5*boothD)
	// Sweeping mid-century cantilevered visor roof.
	mcnmAddBoxMinMax(ms.marquee, -0.5*boothW-0.5, boothH, boothZ-0.5*boothD-cfg.marqueeDepth*0.45, 0.5*boothW+0.5, boothH+0.26, boothZ+0.5*boothD+0.4)
	// Projection port windows facing the screen (-Z).
	for i := -1; i <= 1; i++ {
		wx := float64(i) * (boothW * 0.24)
		mcnmAddBox(ms.trim, wx, boothH*0.66, boothZ-0.5*boothD-0.04, 0.92, 0.62, 0.10)
		mcnmAddBox(ms.glass, wx, boothH*0.66, boothZ-0.5*boothD-0.07, 0.78, 0.48, 0.06)
	}
	// Neon snack-bar fascia bar.
	mcnmAddBox(ms.neon, 0, boothH+0.13, boothZ-0.5*boothD-cfg.marqueeDepth*0.45-0.03, boothW*0.86, 0.12, 0.06)

	// Speaker-post parking rows between screen and projection booth.
	postPairs := cfg.posters
	if postPairs < 2 {
		postPairs = 2
	}
	rows := 2
	if postPairs >= 6 {
		rows = 3
	}
	perRow := (postPairs + rows - 1) / rows
	zStart := screenZ + 2.2
	zEnd := boothZ - 0.5*boothD - 1.6
	if zEnd <= zStart+0.5 {
		zEnd = zStart + 1.5
	}
	for r := 0; r < rows; r++ {
		rz := zStart + (zEnd-zStart)*(float64(r)+0.5)/float64(rows)
		for c := 0; c < perRow; c++ {
			fx := (float64(c) + 0.5) / float64(perRow)
			px := -0.42*W + fx*0.84*W + (rng.Float64()-0.5)*0.12
			postH := 1.15
			// Concrete footing + steel pipe + twin angled car speakers + glowing row marker cap.
			mcnmAddCylinder(ms.wall, mcnmVec3{px, 0, rz}, mcnmVec3{px, 0.16, rz}, 0.16, 0.13, 8, false, true, true)
			mcnmAddCylinder(ms.trim, mcnmVec3{px, 0.16, rz}, mcnmVec3{px, postH, rz}, 0.04, 0.04, 8, false, true, true)
			mcnmAddBox(ms.trim, px, postH+0.04, rz, 0.24, 0.10, 0.10)
			for _, side := range []float64{-1, 1} {
				mcnmAddBox(ms.marquee, px+side*0.17, postH-0.02, rz, 0.11, 0.18, 0.12)
			}
			mcnmAddBulb(ms.neon, px, postH+0.13, rz, 0.045)
		}
	}
}

// mcnmBuildMultiplex builds a modern curved-glass atrium cinema complex with a sweeping metal
// roof canopy, lit lobby columns, digital billboard fascia, and plaza poster kiosks.
func mcnmBuildMultiplex(cfg mcnmNormalizedOpts, rng *mcnmRNG, ms *mcnmBuilderSet) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	mD := cfg.marqueeDepth
	frontZ := 0.5 * D
	backZ := -0.5 * D
	segs := cfg.segments

	// Grounded architectural plaza slab.
	plinthH := 0.24
	mcnmAddBoxMinMax(ms.trim, -0.52*W, 0, backZ, 0.52*W, plinthH, frontZ+mD+0.4)

	// Main modern dark-panel auditorium block.
	audFrontZ := frontZ - D*0.14
	mcnmAddBoxMinMax(ms.wall, -0.5*W, plinthH, backZ, 0.5*W, H, audFrontZ)

	// Architectural vertical cladding reveal ribs along main block.
	ribCount := 7
	for i := 0; i < ribCount; i++ {
		rx := -0.46*W + (float64(i)/float64(ribCount-1))*0.92*W
		mcnmAddBoxMinMax(ms.trim, rx-0.07, plinthH, audFrontZ-0.02, rx+0.07, H, audFrontZ+0.10)
	}
	// Rooftop parapet trim and HVAC penthouse units.
	mcnmAddBoxMinMax(ms.marquee, -0.51*W, H, backZ-0.08, 0.51*W, H+0.28, audFrontZ+0.08)
	mcnmAddBoxMinMax(ms.wall, -0.28*W, H+0.28, backZ+1.0, 0.12*W, H+1.15, backZ+3.6)

	// Curved-glass atrium drum projecting from the front facade.
	atriumR := math.Min(W*0.36, mD+D*0.18)
	atriumH := H * 0.68
	atriumCZ := audFrontZ
	mcnmAddCurvedWall(ms.glass, 0, atriumCZ, atriumR-0.14, atriumR, plinthH, atriumH, -0.46*math.Pi, 0.46*math.Pi, segs)

	// Curtain-wall radial mullions and horizontal transoms on the curved glass atrium.
	mullionCount := segs/2 + 1
	if mullionCount < 5 {
		mullionCount = 5
	}
	for i := 0; i < mullionCount; i++ {
		a := -0.46*math.Pi + 0.92*math.Pi*float64(i)/float64(mullionCount-1)
		mx := (atriumR + 0.03) * math.Sin(a)
		mz := atriumCZ + (atriumR+0.03)*math.Cos(a)
		mcnmAddCylinder(ms.trim, mcnmVec3{mx, plinthH, mz}, mcnmVec3{mx, atriumH, mz}, 0.055, 0.055, 6, true, true, true)
	}
	for lv := 1; lv <= 2; lv++ {
		ty := plinthH + (atriumH-plinthH)*float64(lv)/3.0
		mcnmAddCurvedWall(ms.trim, 0, atriumCZ, atriumR-0.02, atriumR+0.06, ty-0.05, ty+0.05, -0.46*math.Pi, 0.46*math.Pi, segs)
	}

	// Sweeping cantilevered brushed-metal roof canopy over the curved atrium.
	canopyR := atriumR + mD*0.52
	canopyY0 := atriumH - 0.12
	canopyY1 := atriumH + 0.42
	mcnmAddCurvedWall(ms.marquee, 0, atriumCZ, 0.25, canopyR, canopyY0, canopyY1, -0.50*math.Pi, 0.50*math.Pi, segs)
	// Glowing LED soffit arc under the sweeping canopy edge.
	mcnmAddCurvedWall(ms.neon, 0, atriumCZ, canopyR-0.28, canopyR-0.08, canopyY0-0.06, canopyY0, -0.48*math.Pi, 0.48*math.Pi, segs)

	// Lit lobby columns supporting the sweeping canopy.
	colCount := 4
	if W >= 16 {
		colCount = 6
	}
	collarShift := (rng.Float64() - 0.5) * 0.25
	for i := 0; i < colCount; i++ {
		a := -0.42*math.Pi + 0.84*math.Pi*float64(i)/float64(colCount-1)
		cr := canopyR - 0.35
		cx := cr * math.Sin(a)
		cz := atriumCZ + cr*math.Cos(a)
		mcnmAddCylinder(ms.trim, mcnmVec3{cx, plinthH, cz}, mcnmVec3{cx, canopyY0, cz}, 0.20, 0.18, 12, false, true, true)
		// Glowing architectural collar ring on each column.
		cy := plinthH + (canopyY0-plinthH)*0.72 + collarShift
		mcnmAddCylinder(ms.neon, mcnmVec3{cx, cy - 0.14, cz}, mcnmVec3{cx, cy + 0.14, cz}, 0.225, 0.225, 12, false, true, true)
	}

	// Double glass entrance doors centered at the atrium apex.
	mcnmAddDoubleDoors(ms, 0, plinthH, atriumCZ+atriumR+0.02, 2.6, 2.55, 0.14)

	// Wide digital billboard fascia mounted on the upper auditorium facade.
	billW := W * 0.78
	billH := math.Max(1.6, H*0.22)
	billY := atriumH + 0.55 + 0.5*billH
	if billY+0.5*billH > H-0.15 {
		billY = H - 0.15 - 0.5*billH
	}
	mcnmAddBox(ms.trim, 0, billY, audFrontZ+0.18, billW+0.32, billH+0.28, 0.28)
	mcnmAddBox(ms.neon, 0, billY, audFrontZ+0.32, billW, billH, 0.08)

	// Illuminated plaza poster kiosks flanking the atrium.
	if cfg.posters > 0 {
		leftCount := (cfg.posters + 1) / 2
		rightCount := cfg.posters / 2
		placeKiosks := func(sign float64, count int) {
			for i := 0; i < count; i++ {
				kx := sign * (atriumR + 0.65 + float64(i)*1.35)
				if math.Abs(kx) > 0.48*W {
					kx = sign * (0.48*W - 0.35*float64(i))
				}
				kz := audFrontZ + 0.20
				mcnmAddPosterLightbox(ms, kx, plinthH+1.45, kz, 1.05, 1.55, 0.18)
			}
		}
		placeKiosks(-1, leftCount)
		placeKiosks(1, rightCount)
	}

	// Modern illuminated vertical multiplex pylon sign on one corner.
	if cfg.bladeHeight > 0 {
		px := 0.44 * W
		pz := audFrontZ + 0.55
		pylonH := H + cfg.bladeHeight*0.55
		mcnmAddBoxMinMax(ms.marquee, px-0.38, plinthH, pz-0.24, px+0.38, pylonH, pz+0.24)
		mcnmAddBoxMinMax(ms.neon, px-0.18, plinthH+1.2, pz+0.24, px+0.18, pylonH-0.4, pz+0.32)
		mcnmAddBoxMinMax(ms.neon, px+0.38, plinthH+1.2, pz-0.14, px+0.44, pylonH-0.4, pz+0.14)
	}
}

// mcnmBuildIndie builds a compact red-brick neighborhood cinema with classic rectangular backlit
// marquee, striped storefronts awnings, recessed entryway, framed poster cases, and vintage blade sign.
func mcnmBuildIndie(cfg mcnmNormalizedOpts, rng *mcnmRNG, ms *mcnmBuilderSet) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	mD := cfg.marqueeDepth
	frontZ := 0.5 * D
	backZ := -0.5 * D

	plinthH := 0.28
	entryH := math.Min(H*0.42, 3.6)
	entryW := W * 0.42
	recessD := math.Min(D*0.18, 2.0)

	// Stone water-table base.
	mcnmAddBoxMinMax(ms.trim, -0.5*W-0.08, 0, backZ, 0.5*W+0.08, plinthH, frontZ+0.18)

	// Compact red-brick main building with recessed entrance vestibule.
	mcnmAddBoxMinMax(ms.wall, -0.5*W, plinthH, backZ, 0.5*W, H, frontZ-recessD)
	mcnmAddBoxMinMax(ms.wall, -0.5*W, plinthH, frontZ-recessD, -0.5*entryW, entryH, frontZ)
	mcnmAddBoxMinMax(ms.wall, 0.5*entryW, plinthH, frontZ-recessD, 0.5*W, entryH, frontZ)
	mcnmAddBoxMinMax(ms.wall, -0.5*W, entryH, frontZ-recessD, 0.5*W, H, frontZ)

	// Brick corner quoins & stepped cornice parapet.
	quoinH := 0.42
	for y := plinthH; y < H-0.4; y += quoinH * 1.8 {
		for _, sign := range []float64{-1, 1} {
			mcnmAddBox(ms.trim, sign*(0.5*W+0.02), y+0.5*quoinH, frontZ-0.12, 0.22, quoinH, 0.34)
		}
	}
	mcnmAddBoxMinMax(ms.trim, -0.51*W, H-0.22, backZ-0.08, 0.51*W, H+0.14, frontZ+0.16)
	// Central stepped neighborhood parapet crest.
	mcnmAddBoxMinMax(ms.wall, -0.26*W, H+0.14, frontZ-0.55, 0.26*W, H+0.95, frontZ+0.08)
	mcnmAddBoxMinMax(ms.trim, -0.28*W, H+0.92, frontZ-0.60, 0.28*W, H+1.06, frontZ+0.16)

	// Upper-story projection-room & office windows along front brick facade.
	winCount := 3
	if W >= 14 {
		winCount = 4
	}
	winY := entryH + (H-entryH)*0.56
	for i := 0; i < winCount; i++ {
		wx := -0.34*W + (float64(i)/float64(winCount-1))*0.68*W
		mcnmAddBox(ms.trim, wx, winY, frontZ+0.04, 1.32, 1.65, 0.14)
		mcnmAddBox(ms.glass, wx, winY, frontZ+0.07, 1.08, 1.42, 0.08)
		mcnmAddBox(ms.trim, wx, winY-0.88, frontZ+0.10, 1.48, 0.14, 0.22)
	}

	// Recessed entryway double doors and compact side ticket window.
	mcnmAddDoubleDoors(ms, 0, plinthH, frontZ-recessD+0.08, math.Min(entryW*0.62, 2.2), math.Min(entryH-0.45, 2.55), 0.12)
	mcnmAddBox(ms.trim, -0.5*entryW+0.12, plinthH+1.25, frontZ-0.45*recessD, 0.16, 1.15, 0.95)
	mcnmAddBox(ms.glass, -0.5*entryW+0.16, plinthH+1.25, frontZ-0.45*recessD, 0.08, 0.95, 0.78)
	mcnmAddBox(ms.neon, 0, entryH-0.06, frontZ-0.5*recessD, entryW*0.80, 0.08, recessD*0.70)

	// Classic rectangular backlit neighborhood marquee.
	marqW := math.Min(W*0.66, entryW+3.2)
	marqY0 := entryH - 0.05
	marqH := math.Min(1.35, H*0.16)
	marqY1 := marqY0 + marqH
	mcnmAddBoxMinMax(ms.marquee, -0.5*marqW, marqY0, frontZ-0.05, 0.5*marqW, marqY1, frontZ+mD)
	mcnmAddBoxMinMax(ms.trim, -0.5*marqW-0.10, marqY0-0.08, frontZ-0.05, 0.5*marqW+0.10, marqY0+0.04, frontZ+mD+0.10)
	mcnmAddBoxMinMax(ms.trim, -0.5*marqW-0.10, marqY1-0.04, frontZ-0.05, 0.5*marqW+0.10, marqY1+0.10, frontZ+mD+0.10)

	// Backlit translucent marquee reader boards (front + left + right) with letter rails & bulbs.
	mcnmAddBox(ms.neon, 0, 0.5*(marqY0+marqY1), frontZ+mD+0.04, marqW*0.90, marqH*0.68, 0.06)
	for _, sign := range []float64{-1, 1} {
		mcnmAddBox(ms.neon, sign*(0.5*marqW+0.04), 0.5*(marqY0+marqY1), frontZ+0.5*mD, 0.06, marqH*0.68, mD*0.82)
	}
	for r := 1; r <= 3; r++ {
		ry := marqY0 + marqH*(0.16+0.68*float64(r)/4.0)
		mcnmAddBox(ms.trim, 0, ry, frontZ+mD+0.08, marqW*0.91, 0.025, 0.025)
	}
	bulbN := int(math.Max(6, math.Round(marqW/0.40)))
	for i := 0; i <= bulbN; i++ {
		bx := -0.48*marqW + (float64(i)/float64(bulbN))*0.96*marqW
		mcnmAddBulb(ms.neon, bx, marqY1+0.06, frontZ+mD+0.09, 0.048)
		mcnmAddBulb(ms.neon, bx, marqY0-0.05, frontZ+mD+0.09, 0.048)
	}

	// Striped storefront awnings over the left and right wings.
	wingSpan := 0.5*(W-entryW) - 0.25
	if wingSpan > 0.6 {
		stripes := 5
		awnDepth := math.Min(mD*0.58, 1.35)
		awnYTop := entryH - 0.15
		awnYBot := entryH - 0.95
		for _, sign := range []float64{-1, 1} {
			xInner := sign * (0.5*entryW + 0.10)
			xOuter := sign * (0.5*W - 0.15)
			xMin, xMax := math.Min(xInner, xOuter), math.Max(xInner, xOuter)
			sw := (xMax - xMin) / float64(stripes)
			for s := 0; s < stripes; s++ {
				sx0 := xMin + float64(s)*sw
				sx1 := sx0 + sw
				target := ms.marquee
				if s%2 == 1 {
					target = ms.trim
				}
				mcnmAddHexahedron(target,
					mcnmVec3{sx0, awnYBot, frontZ + awnDepth},
					mcnmVec3{sx1, awnYBot, frontZ + awnDepth},
					mcnmVec3{sx1, awnYBot + 0.10, frontZ + awnDepth},
					mcnmVec3{sx0, awnYBot + 0.10, frontZ + awnDepth},
					mcnmVec3{sx0, awnYTop - 0.10, frontZ},
					mcnmVec3{sx1, awnYTop - 0.10, frontZ},
					mcnmVec3{sx1, awnYTop, frontZ},
					mcnmVec3{sx0, awnYTop, frontZ},
				)
			}
		}
	}

	// Framed movie poster lightboxes below the striped awnings.
	if cfg.posters > 0 {
		leftCount := (cfg.posters + 1) / 2
		rightCount := cfg.posters / 2
		placeIndiePosters := func(x0, x1 float64, count int) {
			if count <= 0 || math.Abs(x1-x0) < 0.5 {
				return
			}
			span := math.Abs(x1 - x0)
			pw := math.Min((span*0.80)/float64(count), 1.05)
			ph := math.Min((entryH-1.2)*0.82, pw*1.45)
			cy := plinthH + 1.25 + (rng.Float64()-0.5)*0.06
			for i := 0; i < count; i++ {
				cx := x0 + (x1-x0)*(float64(i)+0.5)/float64(count)
				mcnmAddPosterLightbox(ms, cx, cy, frontZ, pw, ph, 0.12)
			}
		}
		placeIndiePosters(-0.5*W+0.25, -0.5*entryW-0.25, leftCount)
		placeIndiePosters(0.5*entryW+0.25, 0.5*W-0.25, rightCount)
	}

	// Compact neighborhood vertical neon blade sign.
	if cfg.bladeHeight > 0 {
		bh := math.Min(cfg.bladeHeight, H*0.85)
		by0 := marqY1 + 0.12
		by1 := by0 + bh
		mcnmAddBoxMinMax(ms.trim, -0.22, by0, frontZ+0.25, 0.22, by1, frontZ+1.20)
		mcnmAddBoxMinMax(ms.neon, -0.26, by0+0.25, frontZ+0.40, 0.26, by1-0.25, frontZ+1.08)
	}
}

// mcnmBuildCyberpunk builds a dark armored urban holo-cinema with layered neon sign blades,
// a sweeping curved LED screen facade, heavy rain-canopy overhang, and holographic poster totems.
func mcnmBuildCyberpunk(cfg mcnmNormalizedOpts, rng *mcnmRNG, ms *mcnmBuilderSet) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	mD := cfg.marqueeDepth
	frontZ := 0.5 * D
	backZ := -0.5 * D
	segs := cfg.segments

	plinthH := 0.26
	canopyY := math.Min(H*0.36, 3.8)

	// Dark armored plinth grounded at Y = 0.
	mcnmAddBoxMinMax(ms.wall, -0.52*W, 0, backZ, 0.52*W, plinthH, frontZ+mD*0.5)

	// Main armored dark-metal cinema bunker hull.
	mcnmAddBoxMinMax(ms.wall, -0.5*W, plinthH, backZ, 0.5*W, H, frontZ)

	// Heavy angled exoskeleton buttress ribs flanking the facade.
	for _, sign := range []float64{-1, 1} {
		rx := sign * 0.48 * W
		mcnmAddHexahedron(ms.marquee,
			mcnmVec3{rx - 0.35, plinthH, frontZ - 0.2},
			mcnmVec3{rx + 0.35, plinthH, frontZ - 0.2},
			mcnmVec3{rx + 0.35, plinthH, frontZ + 0.85},
			mcnmVec3{rx - 0.35, plinthH, frontZ + 0.85},
			mcnmVec3{rx - 0.35, H, frontZ - 0.2},
			mcnmVec3{rx + 0.35, H, frontZ - 0.2},
			mcnmVec3{rx + 0.35, H, frontZ + 0.25},
			mcnmVec3{rx - 0.35, H, frontZ + 0.25},
		)
		// Cyan metallic accent strips embedded in buttresses.
		mcnmAddBox(ms.trim, rx, 0.5*(plinthH+H), frontZ+0.42, 0.12, H-plinthH-0.4, 0.14)
	}

	// Curved LED screen facade sweeping across the upper front elevation.
	ledY0 := canopyY + 0.75
	ledY1 := H - 0.45
	if ledY1 > ledY0+0.8 {
		ledR := W * 0.56
		ledCZ := frontZ - ledR*0.72
		mcnmAddCurvedWall(ms.marquee, 0, ledCZ, ledR-0.25, ledR, ledY0-0.18, ledY1+0.18, -0.26*math.Pi, 0.26*math.Pi, segs)
		mcnmAddCurvedWall(ms.neon, 0, ledCZ, ledR-0.02, ledR+0.08, ledY0, ledY1, -0.24*math.Pi, 0.24*math.Pi, segs)
		// Outer holo-glass louver bands over the curved LED screen.
		mcnmAddCurvedWall(ms.glass, 0, ledCZ, ledR+0.09, ledR+0.14, ledY0+0.1, ledY1-0.1, -0.24*math.Pi, 0.24*math.Pi, segs)
		// Horizontal cyan scanline frame bars.
		for lv := 0; lv <= 2; lv++ {
			sy := ledY0 + (ledY1-ledY0)*float64(lv)/2.0
			mcnmAddCurvedWall(ms.trim, 0, ledCZ, ledR+0.06, ledR+0.18, sy-0.06, sy+0.06, -0.26*math.Pi, 0.26*math.Pi, segs)
		}
	}

	// Heavy angled armored rain-canopy overhang.
	canW := W * 0.88
	mcnmAddHexahedron(ms.marquee,
		mcnmVec3{-0.5 * canW, canopyY - 0.15, frontZ},
		mcnmVec3{0.5 * canW, canopyY - 0.15, frontZ},
		mcnmVec3{0.5 * canW, canopyY - 0.42, frontZ + mD},
		mcnmVec3{-0.5 * canW, canopyY - 0.42, frontZ + mD},
		mcnmVec3{-0.5 * canW, canopyY + 0.35, frontZ},
		mcnmVec3{0.5 * canW, canopyY + 0.35, frontZ},
		mcnmVec3{0.5 * canW, canopyY + 0.08, frontZ + mD},
		mcnmVec3{-0.5 * canW, canopyY + 0.08, frontZ + mD},
	)
	// Neon under-canopy edge strip & cyan fascia rail.
	mcnmAddBox(ms.neon, 0, canopyY-0.44, frontZ+mD-0.14, canW*0.92, 0.08, 0.14)
	mcnmAddBox(ms.trim, 0, canopyY-0.16, frontZ+mD+0.04, canW+0.08, 0.12, 0.08)

	// Recessed armored glass airlock lobby entrance.
	mcnmAddBox(ms.glass, 0, plinthH+0.5*(canopyY-plinthH-0.25), frontZ+0.04, W*0.44, canopyY-plinthH-0.35, 0.12)
	mcnmAddDoubleDoors(ms, 0, plinthH, frontZ+0.12, 2.6, math.Min(canopyY-0.6, 2.7), 0.16)

	// Layered neon magenta/cyan vertical and horizontal sign blades.
	if cfg.bladeHeight > 0 {
		bladeJitter := (rng.Float64() - 0.5) * 0.6
		// Tall primary right-hand blade tower.
		bx := 0.48 * W
		by0 := canopyY + 0.4
		by1 := by0 + cfg.bladeHeight + bladeJitter
		if by1 < by0+1.5 {
			by1 = by0 + 1.5
		}
		mcnmAddBoxMinMax(ms.marquee, bx-0.18, by0, frontZ+0.4, bx+0.18, by1, frontZ+1.85)
		mcnmAddBoxMinMax(ms.neon, bx-0.22, by0+0.3, frontZ+0.55, bx+0.22, by1-0.3, frontZ+1.70)
		mcnmAddBoxMinMax(ms.trim, bx-0.24, by0-0.08, frontZ+0.35, bx+0.24, by0+0.08, frontZ+1.92)
		mcnmAddBoxMinMax(ms.trim, bx-0.24, by1-0.08, frontZ+0.35, bx+0.24, by1+0.08, frontZ+1.92)

		// Secondary offset left-hand vertical holo-blade.
		lx := -0.48 * W
		ly0 := canopyY + 0.9
		ly1 := ly0 + cfg.bladeHeight*0.72
		mcnmAddBoxMinMax(ms.marquee, lx-0.16, ly0, frontZ+0.35, lx+0.16, ly1, frontZ+1.55)
		mcnmAddBoxMinMax(ms.trim, lx-0.20, ly0+0.25, frontZ+0.48, lx+0.20, ly1-0.25, frontZ+1.42)
		mcnmAddBox(ms.neon, lx, 0.5*(ly0+ly1), frontZ+1.58, 0.14, (ly1-ly0)*0.84, 0.10)
	}

	// Holographic poster totems flanking the entrance under the rain canopy.
	if cfg.posters > 0 {
		leftCount := (cfg.posters + 1) / 2
		rightCount := cfg.posters / 2
		placeHoloPosters := func(x0, x1 float64, count int) {
			if count <= 0 {
				return
			}
			span := math.Abs(x1 - x0)
			pw := math.Min((span*0.78)/float64(count), 1.0)
			ph := math.Min(canopyY*0.58, pw*1.5)
			for i := 0; i < count; i++ {
				cx := x0 + (x1-x0)*(float64(i)+0.5)/float64(count)
				mcnmAddPosterLightbox(ms, cx, plinthH+0.5*ph+0.35, frontZ+0.12, pw, ph, 0.14)
			}
		}
		placeHoloPosters(-0.44*W, -0.24*W, leftCount)
		placeHoloPosters(0.24*W, 0.44*W, rightCount)
	}

	// Rooftop armored comms masts & cooling vents.
	mcnmAddBoxMinMax(ms.marquee, -0.35*W, H, backZ+1.2, 0.35*W, H+0.85, backZ+3.8)
	for _, sign := range []float64{-1, 1} {
		ax := sign * (0.32*W + rng.Float64()*0.3)
		az := backZ + 2.2
		ah := 1.8 + rng.Float64()*1.2
		mcnmAddCylinder(ms.trim, mcnmVec3{ax, H + 0.85, az}, mcnmVec3{ax, H + 0.85 + ah, az}, 0.06, 0.02, 8, false, true, true)
		mcnmAddBulb(ms.neon, ax, H+0.85+ah+0.06, az, 0.08)
	}
}

func mcnmNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mcnmRNG struct {
	state uint64
}

func mcnmNewRNG(seed int64) *mcnmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcnmRNG{state: s}
}

func (r *mcnmRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcnmRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mcnmCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcnmCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcnmCleanZero(v[0]), mcnmCleanZero(v[1]), mcnmCleanZero(v[2])}
}

func mcnmIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcnmParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mcnmSRGBToLinear(float64(r) / 255.0),
		mcnmSRGBToLinear(float64(g) / 255.0),
		mcnmSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mcnmSRGBToLinear(c float64) float64 {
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

func mcnmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcinema-*.tmp")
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
