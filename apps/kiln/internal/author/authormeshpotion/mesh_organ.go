package authormeshpotion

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
	morgDefaultPreset   = "cathedral"
	morgDefaultBench    = true
	morgDefaultSegments = 16
	morgDefaultSeed     = int64(1)

	morgMinSegments  = 6
	morgMaxSegments  = 48
	morgMinPipeCount = 5
	morgMaxPipeCount = 96
	morgMinManuals   = 1
	morgMaxManuals   = 5
)

// MeshOrganOptions configures BuildMeshOrgan and WriteMeshOrganGLB.
type MeshOrganOptions struct {
	Preset    string
	Width     float64
	Depth     float64
	Height    float64
	PipeCount int
	Manuals   int
	Bench     bool
	Segments  int
	Seed      int64
	WoodColor string
	PipeColor string
	GoldColor string
	KeyColor  string
	GlowColor string
}

// DefaultMeshOrganOptions returns the default procedural pipe/console organ generator options.
func DefaultMeshOrganOptions() MeshOrganOptions {
	return MeshOrganOptions{
		Preset:   morgDefaultPreset,
		Bench:    morgDefaultBench,
		Segments: morgDefaultSegments,
		Seed:     morgDefaultSeed,
	}
}

// MeshOrganReport summarizes a BuildMeshOrgan or WriteMeshOrganGLB run.
type MeshOrganReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	PipeCount int        `json:"pipeCount"`
	Manuals   int        `json:"manuals"`
	Bench     bool       `json:"bench"`
	Segments  int        `json:"segments"`
	Materials []string   `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type morgPresetSpec struct {
	width     float64
	depth     float64
	height    float64
	pipeCount int
	manuals   int
	woodHex   string
	pipeHex   string
	goldHex   string
	keyHex    string
	glowHex   string
	woodRough float32
	woodMetal float32
	pipeRough float32
	pipeMetal float32
	goldRough float32
	goldMetal float32
	glowPower float32
}

func morgPresetDefaults(preset string) (morgPresetSpec, bool) {
	switch preset {
	case "cathedral":
		return morgPresetSpec{
			width: 3.60, depth: 1.80, height: 5.20,
			pipeCount: 31, manuals: 3,
			woodHex: "#4a2e1b", pipeHex: "#c8cfd6", goldHex: "#d4a83c",
			keyHex: "#f4efe2", glowHex: "#ffcf78",
			woodRough: 0.44, woodMetal: 0.04,
			pipeRough: 0.22, pipeMetal: 0.88,
			goldRough: 0.24, goldMetal: 0.90,
			glowPower: 1.8,
		}, true
	case "hammond":
		return morgPresetSpec{
			width: 1.24, depth: 0.72, height: 1.08,
			pipeCount: 18, manuals: 2,
			woodHex: "#6b3e26", pipeHex: "#b8bec4", goldHex: "#c6a048",
			keyHex: "#f5eedc", glowHex: "#ff9b3d",
			woodRough: 0.36, woodMetal: 0.05,
			pipeRough: 0.28, pipeMetal: 0.82,
			goldRough: 0.30, goldMetal: 0.82,
			glowPower: 2.2,
		}, true
	case "baroque":
		return morgPresetSpec{
			width: 2.40, depth: 1.25, height: 3.60,
			pipeCount: 25, manuals: 2,
			woodHex: "#e8dfc8", pipeHex: "#d4d8dc", goldHex: "#e6be4a",
			keyHex: "#f7f3e8", glowHex: "#ffe09a",
			woodRough: 0.34, woodMetal: 0.06,
			pipeRough: 0.20, pipeMetal: 0.90,
			goldRough: 0.20, goldMetal: 0.94,
			glowPower: 1.6,
		}, true
	case "haunted":
		return morgPresetSpec{
			width: 3.40, depth: 1.85, height: 5.40,
			pipeCount: 29, manuals: 3,
			woodHex: "#1e1918", pipeHex: "#4a4e52", goldHex: "#6e5a3e",
			keyHex: "#dfd6be", glowHex: "#ff8c28",
			woodRough: 0.68, woodMetal: 0.08,
			pipeRough: 0.56, pipeMetal: 0.74,
			goldRough: 0.52, goldMetal: 0.72,
			glowPower: 2.8,
		}, true
	case "theater":
		return morgPresetSpec{
			width: 2.60, depth: 1.65, height: 2.15,
			pipeCount: 27, manuals: 3,
			woodHex: "#5c1f24", pipeHex: "#cfd2c8", goldHex: "#e2b644",
			keyHex: "#f6f0e4", glowHex: "#ffb84d",
			woodRough: 0.28, woodMetal: 0.08,
			pipeRough: 0.22, pipeMetal: 0.88,
			goldRough: 0.22, goldMetal: 0.92,
			glowPower: 2.5,
		}, true
	default:
		return morgPresetSpec{}, false
	}
}

type morgNormalizedOpts struct {
	preset    string
	spec      morgPresetSpec
	width     float64
	depth     float64
	height    float64
	pipeCount int
	manuals   int
	bench     bool
	segments  int
	seed      int64
	woodColor [3]float64
	pipeColor [3]float64
	goldColor [3]float64
	keyColor  [3]float64
	glowColor [3]float64
}

func morgNormalizeOptions(opts MeshOrganOptions) (morgNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = morgDefaultPreset
	}
	spec, ok := morgPresetDefaults(preset)
	if !ok {
		return morgNormalizedOpts{}, fmt.Errorf("gen mesh organ: unsupported preset %q (want cathedral, hammond, baroque, haunted, or theater)", opts.Preset)
	}

	width := opts.Width
	if !morgIsFinite(width) || width < 0 {
		return morgNormalizedOpts{}, fmt.Errorf("gen mesh organ: width must be 0 or finite > 0, got %v", opts.Width)
	}
	if width == 0 {
		width = spec.width
	}

	depth := opts.Depth
	if !morgIsFinite(depth) || depth < 0 {
		return morgNormalizedOpts{}, fmt.Errorf("gen mesh organ: depth must be 0 or finite > 0, got %v", opts.Depth)
	}
	if depth == 0 {
		depth = spec.depth
	}

	height := opts.Height
	if !morgIsFinite(height) || height < 0 {
		return morgNormalizedOpts{}, fmt.Errorf("gen mesh organ: height must be 0 or finite > 0, got %v", opts.Height)
	}
	if height == 0 {
		height = spec.height
	}

	pipeCount := opts.PipeCount
	if pipeCount == 0 {
		pipeCount = spec.pipeCount
	}
	if pipeCount < morgMinPipeCount || pipeCount > morgMaxPipeCount {
		return morgNormalizedOpts{}, fmt.Errorf("gen mesh organ: pipe-count must be 0 or in [%d, %d], got %d", morgMinPipeCount, morgMaxPipeCount, opts.PipeCount)
	}

	manuals := opts.Manuals
	if manuals == 0 {
		manuals = spec.manuals
	}
	if manuals < morgMinManuals || manuals > morgMaxManuals {
		return morgNormalizedOpts{}, fmt.Errorf("gen mesh organ: manuals must be 0 or in [%d, %d], got %d", morgMinManuals, morgMaxManuals, opts.Manuals)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = morgDefaultSegments
	}
	if segments < morgMinSegments || segments > morgMaxSegments {
		return morgNormalizedOpts{}, fmt.Errorf("gen mesh organ: segments must be in [%d, %d], got %d", morgMinSegments, morgMaxSegments, opts.Segments)
	}

	parseColor := func(override, fallback, label string) ([3]float64, error) {
		raw := strings.TrimSpace(override)
		if raw == "" {
			raw = fallback
		}
		c, err := morgParseHexRGBLinear(raw)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	woodColor, err := parseColor(opts.WoodColor, spec.woodHex, "wood-color")
	if err != nil {
		return morgNormalizedOpts{}, err
	}
	pipeColor, err := parseColor(opts.PipeColor, spec.pipeHex, "pipe-color")
	if err != nil {
		return morgNormalizedOpts{}, err
	}
	goldColor, err := parseColor(opts.GoldColor, spec.goldHex, "gold-color")
	if err != nil {
		return morgNormalizedOpts{}, err
	}
	keyColor, err := parseColor(opts.KeyColor, spec.keyHex, "key-color")
	if err != nil {
		return morgNormalizedOpts{}, err
	}
	glowColor, err := parseColor(opts.GlowColor, spec.glowHex, "glow-color")
	if err != nil {
		return morgNormalizedOpts{}, err
	}

	return morgNormalizedOpts{
		preset:    preset,
		spec:      spec,
		width:     width,
		depth:     depth,
		height:    height,
		pipeCount: pipeCount,
		manuals:   manuals,
		bench:     opts.Bench,
		segments:  segments,
		seed:      opts.Seed,
		woodColor: woodColor,
		pipeColor: pipeColor,
		goldColor: goldColor,
		keyColor:  keyColor,
		glowColor: glowColor,
	}, nil
}

type morgBuckets struct {
	wood  *morgSubmesh
	pipes *morgSubmesh
	gold  *morgSubmesh
	ivory *morgSubmesh
	ebony *morgSubmesh
	glow  *morgSubmesh
}

// BuildMeshOrgan constructs a deterministic procedural multi-material pipe or console organ model.
func BuildMeshOrgan(opts MeshOrganOptions) (*scenemodel.Built, MeshOrganReport, error) {
	cfg, err := morgNormalizeOptions(opts)
	if err != nil {
		return nil, MeshOrganReport{}, err
	}

	b := &morgBuckets{
		wood:  &morgSubmesh{},
		pipes: &morgSubmesh{},
		gold:  &morgSubmesh{},
		ivory: &morgSubmesh{},
		ebony: &morgSubmesh{},
		glow:  &morgSubmesh{},
	}
	rng := morgNewRNG(cfg.seed)

	switch cfg.preset {
	case "cathedral":
		morgBuildCathedral(cfg, rng, b)
	case "hammond":
		morgBuildHammond(cfg, rng, b)
	case "baroque":
		morgBuildBaroque(cfg, rng, b)
	case "haunted":
		morgBuildHaunted(cfg, rng, b)
	case "theater":
		morgBuildTheater(cfg, rng, b)
	}

	type morgMatSlot struct {
		name      string
		mesh      *morgSubmesh
		color     math3d.Vec4
		metallic  float32
		roughness float32
		emissive  math3d.Vec3
	}

	ebonyLin := [3]float64{
		morgSRGBToLinear(24.0 / 255.0),
		morgSRGBToLinear(23.0 / 255.0),
		morgSRGBToLinear(26.0 / 255.0),
	}

	slots := []morgMatSlot{
		{
			name: "organ_wood",
			mesh: b.wood,
			color: math3d.Vec4{
				X: float32(cfg.woodColor[0]),
				Y: float32(cfg.woodColor[1]),
				Z: float32(cfg.woodColor[2]),
				W: 1.0,
			},
			metallic:  cfg.spec.woodMetal,
			roughness: cfg.spec.woodRough,
		},
		{
			name: "organ_pipes",
			mesh: b.pipes,
			color: math3d.Vec4{
				X: float32(cfg.pipeColor[0]),
				Y: float32(cfg.pipeColor[1]),
				Z: float32(cfg.pipeColor[2]),
				W: 1.0,
			},
			metallic:  cfg.spec.pipeMetal,
			roughness: cfg.spec.pipeRough,
		},
		{
			name: "organ_gold",
			mesh: b.gold,
			color: math3d.Vec4{
				X: float32(cfg.goldColor[0]),
				Y: float32(cfg.goldColor[1]),
				Z: float32(cfg.goldColor[2]),
				W: 1.0,
			},
			metallic:  cfg.spec.goldMetal,
			roughness: cfg.spec.goldRough,
		},
		{
			name: "organ_ivory",
			mesh: b.ivory,
			color: math3d.Vec4{
				X: float32(cfg.keyColor[0]),
				Y: float32(cfg.keyColor[1]),
				Z: float32(cfg.keyColor[2]),
				W: 1.0,
			},
			metallic:  0.02,
			roughness: 0.24,
		},
		{
			name: "organ_ebony",
			mesh: b.ebony,
			color: math3d.Vec4{
				X: float32(ebonyLin[0]),
				Y: float32(ebonyLin[1]),
				Z: float32(ebonyLin[2]),
				W: 1.0,
			},
			metallic:  0.04,
			roughness: 0.30,
		},
		{
			name: "organ_glow",
			mesh: b.glow,
			color: math3d.Vec4{
				X: float32(cfg.glowColor[0]),
				Y: float32(cfg.glowColor[1]),
				Z: float32(cfg.glowColor[2]),
				W: 1.0,
			},
			metallic:  0.0,
			roughness: 0.20,
			emissive: math3d.Vec3{
				X: float32(cfg.glowColor[0]) * cfg.spec.glowPower,
				Y: float32(cfg.glowColor[1]) * cfg.spec.glowPower,
				Z: float32(cfg.glowColor[2]) * cfg.spec.glowPower,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	usedMats := make([]string, 0, len(slots))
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
			Material: scenemodel.Material{
				Name:      sl.name,
				BaseColor: sl.color,
				Metallic:  sl.metallic,
				Roughness: sl.roughness,
				Emissive:  sl.emissive,
			},
		})
		usedMats = append(usedMats, sl.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("organ")
	if err := root.AddChild(node); err != nil {
		return nil, MeshOrganReport{}, fmt.Errorf("gen mesh organ: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"organ": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "organ",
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

	rep := MeshOrganReport{
		Preset:    cfg.preset,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		PipeCount: cfg.pipeCount,
		Manuals:   cfg.manuals,
		Bench:     cfg.bench,
		Segments:  cfg.segments,
		Materials: usedMats,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: morgCleanVec3(bMin),
		BoundsMax: morgCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshOrganGLB generates a procedural organ model and writes it atomically to outPath.
func WriteMeshOrganGLB(outPath string, opts MeshOrganOptions) (MeshOrganReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshOrganReport{}, errors.New("gen mesh organ: output path is required")
	}

	built, rep, err := BuildMeshOrgan(opts)
	if err != nil {
		return MeshOrganReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshOrganReport{}, fmt.Errorf("gen mesh organ: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshOrganReport{}, fmt.Errorf("gen mesh organ: mkdir: %w", err)
	}
	if err := morgWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshOrganReport{}, fmt.Errorf("gen mesh organ: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Geometry primitives (morg* prefix)
// ============================================================================

type morgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *morgSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = morgNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *morgSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *morgSubmesh) AddQuad(a, b, c, d morgVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := morgTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, u1, v0)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

type morgVec3 struct {
	x, y, z float64
}

func morgAdd(a, b morgVec3) morgVec3 { return morgVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func morgSub(a, b morgVec3) morgVec3 { return morgVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func morgScale(a morgVec3, s float64) morgVec3 { return morgVec3{a.x * s, a.y * s, a.z * s} }

func morgCross(a, b morgVec3) morgVec3 {
	return morgVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func morgUnit(a morgVec3) morgVec3 {
	nx, ny, nz := morgNormalize3(a.x, a.y, a.z)
	return morgVec3{nx, ny, nz}
}

func morgOrthoBasis(axis morgVec3) (morgVec3, morgVec3, morgVec3) {
	w := morgUnit(axis)
	ref := morgVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = morgVec3{1, 0, 0}
	}
	u := morgUnit(morgCross(ref, w))
	v := morgUnit(morgCross(w, u))
	return u, v, w
}

// morgAddBox adds an axis-aligned box centered at (cx, cy, cz) with size (sx, sy, sz).
func morgAddBox(m *morgSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.AddQuad(morgVec3{x0, y0, z1}, morgVec3{x1, y0, z1}, morgVec3{x1, y1, z1}, morgVec3{x0, y1, z1}, 0, 0, 1, 1)
	// -Z back
	m.AddQuad(morgVec3{x1, y0, z0}, morgVec3{x0, y0, z0}, morgVec3{x0, y1, z0}, morgVec3{x1, y1, z0}, 0, 0, 1, 1)
	// +X right
	m.AddQuad(morgVec3{x1, y0, z1}, morgVec3{x1, y0, z0}, morgVec3{x1, y1, z0}, morgVec3{x1, y1, z1}, 0, 0, 1, 1)
	// -X left
	m.AddQuad(morgVec3{x0, y0, z0}, morgVec3{x0, y0, z1}, morgVec3{x0, y1, z1}, morgVec3{x0, y1, z0}, 0, 0, 1, 1)
	// +Y top
	m.AddQuad(morgVec3{x0, y1, z1}, morgVec3{x1, y1, z1}, morgVec3{x1, y1, z0}, morgVec3{x0, y1, z0}, 0, 0, 1, 1)
	// -Y bottom
	m.AddQuad(morgVec3{x0, y0, z0}, morgVec3{x1, y0, z0}, morgVec3{x1, y0, z1}, morgVec3{x0, y0, z1}, 0, 0, 1, 1)
}

// morgAddBoxMinMax adds an axis-aligned box spanning [x0,x1] x [y0,y1] x [z0,z1].
func morgAddBoxMinMax(m *morgSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	morgAddBox(m, 0.5*(x0+x1), 0.5*(y0+y1), 0.5*(z0+z1), x1-x0, y1-y0, z1-z0)
}

// morgAddOrientedBox adds an oriented box centered at center with orthonormal right, up, fwd axes.
func morgAddOrientedBox(m *morgSubmesh, center, right, up, fwd morgVec3, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	rx := morgScale(morgUnit(right), sx*0.5)
	uy := morgScale(morgUnit(up), sy*0.5)
	fz := morgScale(morgUnit(fwd), sz*0.5)

	pt := func(sr, su, sf float64) morgVec3 {
		return morgAdd(center, morgAdd(morgScale(rx, sr), morgAdd(morgScale(uy, su), morgScale(fz, sf))))
	}

	// +fwd
	m.AddQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), 0, 0, 1, 1)
	// -fwd
	m.AddQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), 0, 0, 1, 1)
	// +right
	m.AddQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), 0, 0, 1, 1)
	// -right
	m.AddQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), 0, 0, 1, 1)
	// +up
	m.AddQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), 0, 0, 1, 1)
	// -up
	m.AddQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), 0, 0, 1, 1)
}

// morgAddCylinderOriented adds a cylinder or frustum along p0 -> p1 with outward unit normals and UVs.
func morgAddCylinderOriented(m *morgSubmesh, p0, p1 morgVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := morgSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := morgOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base morgVec3, rad, angle float64) morgVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return morgAdd(base, morgAdd(morgScale(uAxis, rad*c), morgScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) morgVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := morgAdd(morgScale(uAxis, c), morgScale(vAxis, s))
		return morgUnit(morgAdd(morgScale(radDir, nr), morgScale(wAxis, nw)))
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
			if r0 > 1e-8 || r1 > 1e-8 {
				m.AddTri(va, vb, vc)
				m.AddTri(va, vc, vd)
			}
		} else {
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
	}

	if capStart && r0 > 1e-6 {
		nStart := morgScale(wAxis, -1)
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

type morgProfilePt struct {
	y float64
	r float64
}

// morgAddLatheAt revolves a vertical profile around the axis (cx, *, cz).
func morgAddLatheAt(m *morgSubmesh, cx, cz float64, pts []morgProfilePt, segments int, capBottom, capTop bool) {
	if len(pts) < 2 || segments < 3 {
		return
	}

	vCoords := make([]float64, len(pts))
	totalArc := 0.0
	for i := 1; i < len(pts); i++ {
		totalArc += math.Hypot(pts[i].y-pts[i-1].y, pts[i].r-pts[i-1].r)
		vCoords[i] = totalArc
	}
	if totalArc < 1e-9 {
		totalArc = 1.0
	}
	for i := range vCoords {
		vCoords[i] /= totalArc
	}

	for i := 0; i < len(pts)-1; i++ {
		p0 := pts[i]
		p1 := pts[i+1]
		dy := p1.y - p0.y
		dr := p1.r - p0.r
		lenM := math.Hypot(dy, dr)
		if lenM < 1e-9 {
			continue
		}
		nr := dy / lenM
		ny := -dr / lenM

		for s := 0; s < segments; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segments)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segments)
			u0 := float64(s) / float64(segments)
			u1 := float64(s+1) / float64(segments)

			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			va := m.AddVertex(cx+p0.r*c0, p0.y, cz+p0.r*s0, nr*c0, ny, nr*s0, u0, vCoords[i])
			vb := m.AddVertex(cx+p0.r*c1, p0.y, cz+p0.r*s1, nr*c1, ny, nr*s1, u1, vCoords[i])
			vc := m.AddVertex(cx+p1.r*c1, p1.y, cz+p1.r*s1, nr*c1, ny, nr*s1, u1, vCoords[i+1])
			vd := m.AddVertex(cx+p1.r*c0, p1.y, cz+p1.r*s0, nr*c0, ny, nr*s0, u0, vCoords[i+1])

			if p0.r > 1e-8 || p1.r > 1e-8 {
				m.AddTri(va, vd, vc)
				m.AddTri(va, vc, vb)
			}
		}
	}

	if capBottom && pts[0].r > 1e-6 {
		y0 := pts[0].y
		center := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+pts[0].r*c, y0, cz+pts[0].r*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}

	last := pts[len(pts)-1]
	if capTop && last.r > 1e-6 {
		y1 := last.y
		center := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+last.r*c, y1, cz+last.r*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

// ============================================================================
// Musical & architectural organ components
// ============================================================================

// morgAddOrganPipe builds a realistic flue organ pipe: conical toe foot, recessed mouth band,
// cylindrical resonator shaft, and crown collar.
func morgAddOrganPipe(pipes, gold, ebony *morgSubmesh, cx, baseY, cz, radius, totalH float64, segs int, gildedLip, gothicCorroded bool, rng *morgRNG) {
	if radius <= 1e-5 || totalH <= 1e-4 {
		return
	}
	pipeSegs := segs
	if pipeSegs > 20 {
		pipeSegs = 20
	}
	if pipeSegs < 6 {
		pipeSegs = 6
	}

	footH := math.Min(totalH*0.24, math.Max(radius*4.5, totalH*0.14))
	lipH := math.Min(totalH*0.045, radius*1.3)
	toeR := radius * 0.24

	// Subtle age lean for haunted preset.
	leanX := 0.0
	leanZ := 0.0
	if gothicCorroded {
		leanX = (rng.Float64() - 0.5) * radius * 0.45
		leanZ = (rng.Float64() - 0.5) * radius * 0.30
	}

	pToe := morgVec3{cx, baseY, cz}
	pMouth0 := morgVec3{cx + leanX*0.2, baseY + footH, cz + leanZ*0.2}
	pMouth1 := morgVec3{cx + leanX*0.25, baseY + footH + lipH, cz + leanZ*0.25}
	pTop := morgVec3{cx + leanX, baseY + totalH, cz + leanZ}

	// Conical foot.
	morgAddCylinderOriented(pipes, pToe, pMouth0, toeR, radius, pipeSegs, 0, false, true, false)

	// Mouth labium band (gilded brass accent or dark bevel).
	lipTarget := gold
	if !gildedLip {
		lipTarget = ebony
	}
	morgAddCylinderOriented(lipTarget, pMouth0, pMouth1, radius*1.03, radius*1.03, pipeSegs, 0, false, false, false)

	// Dark recessed flue mouth slot on +Z front face.
	mouthW := radius * 1.15
	morgAddBox(ebony, pMouth0.x, pMouth0.y+lipH*0.5, pMouth0.z+radius*0.86, mouthW, lipH*0.75, radius*0.28)

	// Main resonator cylinder.
	topR := radius
	if gothicCorroded {
		topR = radius * 0.94
	}
	morgAddCylinderOriented(pipes, pMouth1, pTop, radius, topR, pipeSegs, 0, false, false, true)

	// Decorative gilded crown ring near pipe top.
	if gildedLip && totalH > radius*6 {
		ringY0 := baseY + totalH - math.Min(radius*0.7, totalH*0.03)
		morgAddCylinderOriented(gold,
			morgVec3{cx + leanX*0.97, ringY0, cz + leanZ*0.97},
			pTop,
			topR*1.06, topR*1.06, pipeSegs, 0, false, false, true)
	}
}

// morgAddGothicArch builds a pointed lancet arch rib centered at (cx, baseY, z) rising by archH.
func morgAddGothicArch(m *morgSubmesh, cx, baseY, z, spanW, archH, depth, thick float64, segs int) {
	steps := segs / 2
	if steps < 4 {
		steps = 4
	}
	if steps > 12 {
		steps = 12
	}
	halfW := spanW * 0.5
	for _, side := range []float64{-1, 1} {
		for i := 0; i < steps; i++ {
			t0 := float64(i) / float64(steps)
			t1 := float64(i+1) / float64(steps)
			// Pointed gothic curve: x tapers toward 0, y rises steeply then meets at apex.
			x0 := cx + side*halfW*math.Cos(t0*math.Pi*0.5)
			y0 := baseY + archH*math.Sin(t0*math.Pi*0.5)
			x1 := cx + side*halfW*math.Cos(t1*math.Pi*0.5)
			y1 := baseY + archH*math.Sin(t1*math.Pi*0.5)

			mid := morgVec3{0.5 * (x0 + x1), 0.5 * (y0 + y1), z}
			dir := morgVec3{x1 - x0, y1 - y0, 0}
			segLen := math.Hypot(dir.x, dir.y)
			if segLen < 1e-6 {
				continue
			}
			right := morgUnit(dir)
			fwd := morgVec3{0, 0, 1}
			up := morgUnit(morgCross(fwd, right))
			morgAddOrientedBox(m, mid, right, up, fwd, segLen*1.08, thick, depth)
		}
	}
}

// morgAddSpireFinial adds a carved gothic pinnacle / baroque finial rising from baseY to topY.
func morgAddSpireFinial(wood, gold *morgSubmesh, cx, baseY, cz, baseR, topY float64, segs int, ornateBall bool) {
	h := topY - baseY
	if h <= 1e-4 || baseR <= 1e-5 {
		return
	}
	fSegs := segs
	if fSegs > 14 {
		fSegs = 14
	}
	if fSegs < 6 {
		fSegs = 6
	}
	if ornateBall {
		pts := []morgProfilePt{
			{y: baseY, r: baseR},
			{y: baseY + h*0.18, r: baseR * 0.72},
			{y: baseY + h*0.34, r: baseR * 1.05},
			{y: baseY + h*0.52, r: baseR * 0.42},
			{y: baseY + h*0.68, r: baseR * 0.65},
			{y: baseY + h*0.84, r: baseR * 0.24},
			{y: topY, r: baseR * 0.04},
		}
		morgAddLatheAt(gold, cx, cz, pts, fSegs, true, true)
	} else {
		// Gothic spire shaft + gilded crocket finial tip.
		morgAddCylinderOriented(wood,
			morgVec3{cx, baseY, cz},
			morgVec3{cx, baseY + h*0.72, cz},
			baseR, baseR*0.26, 6, 0, true, true, false)
		morgAddCylinderOriented(gold,
			morgVec3{cx, baseY + h*0.70, cz},
			morgVec3{cx, topY, cz},
			baseR*0.34, baseR*0.03, 6, 0, true, false, true)
	}
}

// morgAddManualKeyboard builds one realistic keyboard manual with cheek blocks, white ivory keys,
// and raised ebony sharp/flat keys in authentic 2+3 octave groupings.
func morgAddManualKeyboard(wood, ivory, ebony *morgSubmesh, cx, baseY, frontZ, kbW, kbD, keyH float64, whiteKeys int) {
	if whiteKeys < 14 {
		whiteKeys = 14
	}
	cheekW := math.Max(0.028, kbW*0.04)
	playW := kbW - 2*cheekW
	if playW <= 0.05 {
		playW = kbW * 0.9
		cheekW = (kbW - playW) * 0.5
	}

	// Keybed frame under keys.
	morgAddBox(wood, cx, baseY-keyH*0.55, frontZ-kbD*0.5, kbW, keyH*0.9, kbD*1.04)
	// Left & right cheek blocks.
	for _, sign := range []float64{-1, 1} {
		morgAddBox(wood, cx+sign*(playW*0.5+cheekW*0.5), baseY+keyH*0.45, frontZ-kbD*0.48, cheekW, keyH*2.1, kbD*1.02)
	}

	// White ivory keys.
	pitch := playW / float64(whiteKeys)
	wKeyW := pitch * 0.88
	startX := cx - playW*0.5 + pitch*0.5
	for i := 0; i < whiteKeys; i++ {
		kx := startX + float64(i)*pitch
		morgAddBox(ivory, kx, baseY+keyH*0.35, frontZ-kbD*0.48, wKeyW, keyH*0.75, kbD*0.94)
	}

	// Ebony black sharp/flat keys (skip positions 2 and 6 in each 7-key octave).
	bKeyW := pitch * 0.58
	bKeyD := kbD * 0.60
	bKeyH := keyH * 0.65
	for i := 0; i < whiteKeys-1; i++ {
		octPos := i % 7
		if octPos == 2 || octPos == 6 {
			continue
		}
		bx := startX + (float64(i)+0.5)*pitch
		morgAddBox(ebony, bx, baseY+keyH*0.95, frontZ-kbD+bKeyD*0.52, bKeyW, bKeyH, bKeyD)
	}
}

// morgAddPedalboard builds a floor-mounted organ pedalboard grounded at Y = 0.
func morgAddPedalboard(wood, ivory, ebony *morgSubmesh, cx, frontZ, pbW, pbD float64, pedalCount int) {
	if pedalCount < 12 {
		pedalCount = 12
	}
	frameH := 0.055
	// Rear heel rail and side cheeks grounded at Y = 0.
	morgAddBoxMinMax(wood, cx-pbW*0.5, 0, frontZ-pbD, cx+pbW*0.5, frameH, frontZ-pbD+0.07)
	morgAddBoxMinMax(wood, cx-pbW*0.5, 0, frontZ-pbD, cx-pbW*0.5+0.05, frameH*1.2, frontZ)
	morgAddBoxMinMax(wood, cx+pbW*0.5-0.05, 0, frontZ-pbD, cx+pbW*0.5, frameH*1.2, frontZ)
	// Front toe rail.
	morgAddBoxMinMax(wood, cx-pbW*0.5, 0, frontZ-0.05, cx+pbW*0.5, frameH*0.75, frontZ)

	innerW := pbW - 0.12
	pitch := innerW / float64(pedalCount)
	startX := cx - innerW*0.5 + pitch*0.5
	for i := 0; i < pedalCount; i++ {
		px := startX + float64(i)*pitch
		// Natural pedal bar.
		morgAddBoxMinMax(ivory, px-pitch*0.30, 0.020, frontZ-pbD+0.06, px+pitch*0.30, 0.052, frontZ-0.05)
		// Raised sharp pedal cap on standard 2+3 pattern.
		octPos := i % 7
		if i < pedalCount-1 && octPos != 2 && octPos != 6 {
			sx := px + 0.5*pitch
			morgAddBoxMinMax(ebony, sx-pitch*0.24, 0.052, frontZ-pbD+0.06, sx+pitch*0.24, 0.092, frontZ-pbD+0.24)
		}
	}
}

// morgAddOrganBench builds a grounded organ bench at (cx, cz), Y in [0, benchH].
func morgAddOrganBench(wood, gold *morgSubmesh, cx, cz, benchW, benchD, benchH float64, turnedLegs, gildedTrim bool, segs int) {
	seatThick := math.Max(0.036, benchH*0.075)
	seatY0 := benchH - seatThick
	// Molded seat plank.
	morgAddBoxMinMax(wood, cx-benchW*0.5, seatY0, cz-benchD*0.5, cx+benchW*0.5, benchH, cz+benchD*0.5)
	// Under-seat apron rails.
	apronH := benchH * 0.11
	morgAddBoxMinMax(wood, cx-benchW*0.46, seatY0-apronH, cz-benchD*0.40, cx+benchW*0.46, seatY0, cz+benchD*0.40)

	if gildedTrim {
		morgAddBoxMinMax(gold, cx-benchW*0.505, seatY0+seatThick*0.25, cz+benchD*0.50, cx+benchW*0.505, seatY0+seatThick*0.65, cz+benchD*0.515)
		morgAddBoxMinMax(gold, cx-benchW*0.505, seatY0+seatThick*0.25, cz-benchD*0.515, cx+benchW*0.505, seatY0+seatThick*0.65, cz-benchD*0.50)
	}

	if turnedLegs {
		legSegs := segs
		if legSegs > 14 {
			legSegs = 14
		}
		if legSegs < 6 {
			legSegs = 6
		}
		legR := math.Min(benchD*0.11, 0.032)
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				lx := cx + sx*(benchW*0.42)
				lz := cz + sz*(benchD*0.34)
				pts := []morgProfilePt{
					{y: 0, r: legR * 0.72},
					{y: benchH * 0.10, r: legR * 0.85},
					{y: benchH * 0.45, r: legR * 0.92},
					{y: benchH * 0.68, r: legR * 1.15},
					{y: benchH * 0.82, r: legR * 0.82},
					{y: seatY0, r: legR * 1.05},
				}
				morgAddLatheAt(wood, lx, lz, pts, legSegs, true, true)
				// Brass foot ferrule.
				morgAddCylinderOriented(gold,
					morgVec3{lx, 0, lz},
					morgVec3{lx, benchH * 0.08, lz},
					legR*0.76, legR*0.84, legSegs, 0, false, true, false)
			}
		}
	} else {
		// Side trestle legs with bottom shoes grounded at Y = 0.
		legThick := math.Max(0.035, benchW*0.035)
		for _, sign := range []float64{-1, 1} {
			lx := cx + sign*(benchW*0.44)
			// Foot shoe.
			morgAddBoxMinMax(wood, lx-legThick*0.75, 0, cz-benchD*0.48, lx+legThick*0.75, 0.045, cz+benchD*0.48)
			// Upright panel.
			morgAddBoxMinMax(wood, lx-legThick*0.5, 0.045, cz-benchD*0.38, lx+legThick*0.5, seatY0, cz+benchD*0.38)
		}
		// Lower stretcher bar.
		morgAddBoxMinMax(wood, cx-benchW*0.44, benchH*0.24, cz-0.025, cx+benchW*0.44, benchH*0.32, cz+0.025)
	}
}

// morgAddDrawstopBank adds a grid of ivory drawstop knobs with brass ferrules on a flanking jamb.
func morgAddDrawstopBank(wood, gold, ivory *morgSubmesh, cx, baseY, cz, bankW, bankH, bankD float64, cols, rows int, segs int, rng *morgRNG) {
	morgAddBox(wood, cx, baseY+bankH*0.5, cz, bankW, bankH, bankD)
	knobSegs := segs / 2
	if knobSegs < 6 {
		knobSegs = 6
	}
	if knobSegs > 12 {
		knobSegs = 12
	}
	knobR := math.Min(bankW/float64(cols+1), bankH/float64(rows+1)) * 0.30
	if knobR < 0.008 {
		knobR = 0.008
	}
	for r := 0; r < rows; r++ {
		ky := baseY + bankH*(float64(r)+0.5)/float64(rows)
		for c := 0; c < cols; c++ {
			kx := cx - bankW*0.5 + bankW*(float64(c)+0.5)/float64(cols)
			// Deterministic drawstop pull depth.
			pull := 0.015 + rng.Float64()*0.028
			zBase := cz + bankD*0.5
			morgAddCylinderOriented(gold,
				morgVec3{kx, ky, zBase},
				morgVec3{kx, ky, zBase + pull*0.75},
				knobR*0.48, knobR*0.48, knobSegs, 0, false, false, false)
			morgAddCylinderOriented(ivory,
				morgVec3{kx, ky, zBase + pull*0.72},
				morgVec3{kx, ky, zBase + pull + knobR*0.85},
				knobR*0.95, knobR*1.05, knobSegs, 0, false, true, true)
		}
	}
}

// morgAddCandelabra builds a 3-branch wrought-iron/brass candelabra sconce with wax candles and glowing flames.
func morgAddCandelabra(gold, ivory, glow *morgSubmesh, cx, baseY, cz, scale float64, segs int, rng *morgRNG) {
	cSegs := segs / 2
	if cSegs < 6 {
		cSegs = 6
	}
	if cSegs > 12 {
		cSegs = 12
	}

	// Wall mounting bracket & stem.
	morgAddBox(gold, cx, baseY, cz-0.06*scale, 0.08*scale, 0.24*scale, 0.04*scale)
	morgAddCylinderOriented(gold,
		morgVec3{cx, baseY, cz - 0.04*scale},
		morgVec3{cx, baseY + 0.06*scale, cz + 0.14*scale},
		0.022*scale, 0.018*scale, cSegs, 0, false, true, true)

	// Three candle branches (left, center-tall, right).
	branchOffsets := [][3]float64{
		{-0.14 * scale, 0.12 * scale, 0.14 * scale},
		{0.0, 0.18 * scale, 0.17 * scale},
		{0.14 * scale, 0.12 * scale, 0.14 * scale},
	}
	stemTop := morgVec3{cx, baseY + 0.06*scale, cz + 0.14*scale}
	for _, off := range branchOffsets {
		cupPos := morgVec3{cx + off[0], baseY + off[1], cz + off[2]}
		// Iron arm.
		morgAddCylinderOriented(gold, stemTop, cupPos, 0.014*scale, 0.012*scale, cSegs, 0, false, true, true)
		// Drip cup.
		morgAddCylinderOriented(gold,
			morgVec3{cupPos.x, cupPos.y - 0.015*scale, cupPos.z},
			morgVec3{cupPos.x, cupPos.y + 0.020*scale, cupPos.z},
			0.020*scale, 0.044*scale, cSegs, 0, false, true, true)
		// Wax candle shaft (varied height).
		candleH := (0.16 + rng.Float64()*0.10) * scale
		candleTopY := cupPos.y + 0.020*scale + candleH
		morgAddCylinderOriented(ivory,
			morgVec3{cupPos.x, cupPos.y + 0.020*scale, cupPos.z},
			morgVec3{cupPos.x, candleTopY, cupPos.z},
			0.022*scale, 0.020*scale, cSegs, 0, false, false, true)
		// Eerie flickering teardrop flame.
		flameH := (0.065 + rng.Float64()*0.025) * scale
		flamePts := []morgProfilePt{
			{y: candleTopY, r: 0.004 * scale},
			{y: candleTopY + flameH*0.28, r: 0.018 * scale},
			{y: candleTopY + flameH*0.62, r: 0.013 * scale},
			{y: candleTopY + flameH, r: 0.002 * scale},
		}
		morgAddLatheAt(glow, cupPos.x, cupPos.z, flamePts, cSegs, true, true)
	}
}

// ============================================================================
// Preset builders
// ============================================================================

// morgBuildCathedral constructs a monumental carved-oak Gothic cathedral pipe organ with
// tiered pipe towers, gilded Gothic tracery arches, recessed multi-manual console,
// flanking drawstop jambs, foot pedalboard, and organ bench.
func morgBuildCathedral(cfg morgNormalizedOpts, rng *morgRNG, b *morgBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	caseD := D * 0.58
	caseZ := -D*0.5 + caseD*0.5 // Rear main case center
	frontCaseZ := caseZ + caseD*0.5

	lowerH := H * 0.38
	pipeBaseY := lowerH + H*0.02
	corniceY := H * 0.87

	// 1. Grounded plinth base & carved lower organ case.
	morgAddBoxMinMax(b.wood, -W*0.48, 0, caseZ-caseD*0.52, W*0.48, H*0.045, frontCaseZ+caseD*0.04)
	morgAddBoxMinMax(b.wood, -W*0.45, H*0.045, caseZ-caseD*0.48, W*0.45, lowerH, frontCaseZ)

	// Gilded impost molding cornice separating lower case from upper pipe loft.
	morgAddBoxMinMax(b.wood, -W*0.50, lowerH, caseZ-caseD*0.52, W*0.50, pipeBaseY, frontCaseZ+caseD*0.14)
	morgAddBoxMinMax(b.gold, -W*0.505, lowerH+H*0.005, frontCaseZ+caseD*0.12, W*0.505, pipeBaseY-H*0.003, frontCaseZ+caseD*0.16)

	// Upper backbox & dark recessed shadow backing behind pipes.
	morgAddBoxMinMax(b.wood, -W*0.46, pipeBaseY, caseZ-caseD*0.48, W*0.46, corniceY, caseZ+caseD*0.08)
	morgAddBoxMinMax(b.ebony, -W*0.44, pipeBaseY, caseZ+caseD*0.08, W*0.44, corniceY-H*0.02, caseZ+caseD*0.14)

	// Side case cheeks rising up to cornice.
	for _, sign := range []float64{-1, 1} {
		x0 := sign*W*0.46 - W*0.03
		x1 := sign*W*0.46 + W*0.03
		morgAddBoxMinMax(b.wood, x0, pipeBaseY, caseZ-caseD*0.48, x1, corniceY, frontCaseZ+caseD*0.08)
	}

	// 2. Five-bay Gothic facade: 3 projecting towers (left, center, right) + 2 recessed flats.
	towerCenters := []float64{-W * 0.36, 0, W * 0.36}
	towerWidths := []float64{W * 0.22, W * 0.24, W * 0.22}
	towerTops := []float64{H * 0.90, H * 0.94, H * 0.90}

	// Vertical carved pilasters framing the bays.
	pilasterXs := []float64{-W * 0.47, -W * 0.24, -W * 0.13, W * 0.13, W * 0.24, W * 0.47}
	for _, px := range pilasterXs {
		morgAddBoxMinMax(b.wood, px-W*0.018, H*0.045, frontCaseZ-0.04, px+W*0.018, corniceY, frontCaseZ+caseD*0.12)
		morgAddBoxMinMax(b.gold, px-W*0.012, lowerH, frontCaseZ+caseD*0.10, px+W*0.012, corniceY-H*0.01, frontCaseZ+caseD*0.13)
	}

	// Projecting tower corbels & crowns + Gothic pinnacles reaching exact H.
	for i := 0; i < 3; i++ {
		tx := towerCenters[i]
		tw := towerWidths[i]
		ttop := towerTops[i]
		tz := frontCaseZ + caseD*0.14

		// Corbel pedestal under tower.
		morgAddCylinderOriented(b.wood,
			morgVec3{tx, lowerH - H*0.05, tz},
			morgVec3{tx, pipeBaseY, tz},
			tw*0.24, tw*0.48, 8, 0, true, true, true)
		// Tower crown entablature.
		morgAddBoxMinMax(b.wood, tx-tw*0.54, ttop-H*0.035, caseZ, tx+tw*0.54, ttop, tz+tw*0.36)
		morgAddBoxMinMax(b.gold, tx-tw*0.56, ttop-H*0.025, tz+tw*0.33, tx+tw*0.56, ttop-H*0.005, tz+tw*0.39)

		// Pointed Gothic tracery arch under each tower crown.
		morgAddGothicArch(b.gold, tx, ttop-H*0.13, tz+tw*0.26, tw*0.88, H*0.10, 0.04, 0.026, segs)

		// Central spire pinnacle (center tower reaches exact H).
		spireTop := H * 0.96
		if i == 1 {
			spireTop = H
		}
		morgAddSpireFinial(b.wood, b.gold, tx, ttop, tz+tw*0.10, tw*0.11, spireTop, segs, false)
	}

	// Connecting flat cornices & Gothic tracery arches.
	flatRanges := [][2]float64{{-W * 0.23, -W * 0.14}, {W * 0.14, W * 0.23}}
	for _, fr := range flatRanges {
		fx := 0.5 * (fr[0] + fr[1])
		fw := fr[1] - fr[0]
		morgAddBoxMinMax(b.wood, fr[0]-0.02, H*0.80, caseZ, fr[1]+0.02, H*0.84, frontCaseZ+caseD*0.09)
		morgAddGothicArch(b.gold, fx, H*0.71, frontCaseZ+caseD*0.08, fw*0.95, H*0.09, 0.035, 0.022, segs)
	}

	// 3. Graduated gleaming tin/brass organ pipes across towers and flats.
	totalPipes := cfg.pipeCount
	// Distribute across 5 bays: 3 towers + 2 flats.
	centerN := int(math.Max(3, math.Round(float64(totalPipes)*0.24)))
	if centerN%2 == 0 {
		centerN++
	}
	sideTowerN := int(math.Max(3, math.Round(float64(totalPipes)*0.20)))
	if sideTowerN%2 == 0 {
		sideTowerN++
	}
	flatN := (totalPipes - centerN - 2*sideTowerN) / 2
	if flatN < 2 {
		flatN = 2
	}

	// Place pipes in the 3 semicircular towers.
	towerCounts := []int{sideTowerN, centerN, sideTowerN}
	for ti := 0; ti < 3; ti++ {
		n := towerCounts[ti]
		tx := towerCenters[ti]
		tw := towerWidths[ti] * 0.82
		maxPipeH := towerTops[ti] - H*0.045 - pipeBaseY
		tz := frontCaseZ + caseD*0.12
		arcDepth := tw * 0.24
		pipeR := math.Min(tw/(float64(n)*2.25), W*0.028)
		for i := 0; i < n; i++ {
			u := 0.0
			if n > 1 {
				u = float64(i)/float64(n-1)*2.0 - 1.0 // -1 .. +1
			}
			px := tx + u*(tw*0.46)
			pz := tz + math.Cos(u*math.Pi*0.5)*arcDepth
			// Tallest pipe in center of each tower (classic cathedral miter).
			pH := maxPipeH * (1.0 - 0.18*math.Abs(u))
			morgAddOrganPipe(b.pipes, b.gold, b.ebony, px, pipeBaseY, pz, pipeR*(1.0-0.12*math.Abs(u)), pH, segs, true, false, rng)
		}
	}

	// Place pipes in the 2 connecting flats (descending toward center).
	for fi, fr := range flatRanges {
		fw := fr[1] - fr[0]
		pipeR := math.Min(fw/(float64(flatN)*2.3), W*0.020)
		maxFlatH := H*0.79 - pipeBaseY
		for i := 0; i < flatN; i++ {
			t := 0.5
			if flatN > 1 {
				t = float64(i) / float64(flatN-1)
			}
			px := fr[0] + pipeR*1.3 + t*(fw-pipeR*2.6)
			// Symmetric V-arch slope.
			slope := t
			if fi == 1 {
				slope = 1.0 - t
			}
			pH := maxFlatH * (0.70 + 0.28*slope)
			morgAddOrganPipe(b.pipes, b.gold, b.ebony, px, pipeBaseY, frontCaseZ+caseD*0.03, pipeR, pH, segs, true, false, rng)
		}
	}

	// 4. Recessed multi-manual keyboard console projecting at +Z.
	consoleW := math.Min(W*0.48, 1.75)
	consoleD := D * 0.32
	consoleFrontZ := frontCaseZ + consoleD
	consoleBaseY := math.Min(H*0.16, 0.78)
	manualStepY := 0.068
	manualStepZ := 0.115

	// Console side jamb pedestals grounded at Y = 0.
	jambW := consoleW * 0.16
	for _, sign := range []float64{-1, 1} {
		jx := sign * (consoleW*0.5 - jambW*0.5)
		morgAddBoxMinMax(b.wood, jx-jambW*0.5, 0, frontCaseZ-0.02, jx+jambW*0.5, consoleBaseY+float64(cfg.manuals)*manualStepY+0.26, consoleFrontZ)
		// Flanking drawstop knob banks.
		morgAddDrawstopBank(b.wood, b.gold, b.ivory,
			jx, consoleBaseY+0.06, consoleFrontZ-0.04,
			jambW*0.86, float64(cfg.manuals)*manualStepY+0.18, 0.05,
			2, 4, segs, rng)
	}

	// Tiered manuals (ivory + ebony keys).
	kbW := consoleW - 2*jambW
	kbD := math.Min(consoleD*0.56, 0.24)
	for mIdx := 0; mIdx < cfg.manuals; mIdx++ {
		my := consoleBaseY + float64(mIdx)*manualStepY
		mz := consoleFrontZ - float64(mIdx)*manualStepZ
		morgAddManualKeyboard(b.wood, b.ivory, b.ebony, 0, my, mz, kbW, kbD, 0.024, 32)
	}

	// Slanted music desk & warm console reading lamp above top manual.
	deskY := consoleBaseY + float64(cfg.manuals)*manualStepY + 0.14
	deskZ := consoleFrontZ - float64(cfg.manuals-1)*manualStepZ - kbD*0.65
	morgAddOrientedBox(b.wood,
		morgVec3{0, deskY, deskZ},
		morgVec3{1, 0, 0},
		morgUnit(morgVec3{0, 0.92, -0.39}),
		morgUnit(morgVec3{0, 0.39, 0.92}),
		kbW*0.72, 0.28, 0.022)
	// Music desk ledge + brass lamp bar + glowing diffuser.
	morgAddBox(b.gold, 0, deskY-0.12, deskZ+0.06, kbW*0.74, 0.022, 0.045)
	morgAddCylinderOriented(b.gold,
		morgVec3{-kbW * 0.22, deskY + 0.17, deskZ + 0.04},
		morgVec3{kbW * 0.22, deskY + 0.17, deskZ + 0.04},
		0.016, 0.016, 8, 0, false, true, true)
	morgAddBox(b.glow, 0, deskY+0.155, deskZ+0.04, kbW*0.40, 0.016, 0.018)

	// 5. Foot pedalboard & expression swell shoes at floor level.
	pbW := kbW * 0.96
	pbD := math.Min(D*0.30, 0.56)
	morgAddPedalboard(b.wood, b.ivory, b.ebony, 0, consoleFrontZ+pbD*0.45, pbW, pbD, 20)
	// Twin expression swell pedals above pedalboard.
	for _, sign := range []float64{-1, 1} {
		morgAddOrientedBox(b.gold,
			morgVec3{sign * 0.11, 0.22, frontCaseZ + 0.10},
			morgVec3{1, 0, 0},
			morgUnit(morgVec3{0, 0.85, 0.52}),
			morgUnit(morgVec3{0, -0.52, 0.85}),
			0.09, 0.022, 0.22)
	}

	// 6. Optional matching carved oak organ bench.
	if cfg.bench {
		benchW := consoleW * 0.86
		benchD := math.Min(D*0.22, 0.38)
		benchH := math.Min(consoleBaseY*0.78, 0.62)
		benchZ := consoleFrontZ + pbD*0.52 + benchD*0.55
		morgAddOrganBench(b.wood, b.gold, 0, benchZ, benchW, benchD, benchH, false, true, segs)
	}
}

// morgBuildHammond constructs a classic 1950s walnut Hammond B-3 jazz tonewheel organ
// on four turned legs with dual 61-key manuals, harmonic drawbars, swell pedal, and bench.
func morgBuildHammond(cfg morgNormalizedOpts, rng *morgRNG, b *morgBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	legH := H * 0.54
	cabTopY := H * 0.91
	cabDepth := D * 0.86
	cabZ := -D * 0.06

	// 1. Four signature turned walnut legs grounded at Y = 0 + lower side stretchers.
	legR := math.Min(W*0.036, 0.044)
	legSegs := segs
	if legSegs > 16 {
		legSegs = 16
	}
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * (W * 0.43)
			lz := cabZ + sz*(cabDepth*0.38)
			pts := []morgProfilePt{
				{y: 0, r: legR * 0.62},
				{y: legH * 0.12, r: legR * 0.78},
				{y: legH * 0.40, r: legR * 0.88},
				{y: legH * 0.62, r: legR * 1.15},
				{y: legH * 0.78, r: legR * 0.82},
				{y: legH, r: legR * 1.05},
			}
			morgAddLatheAt(b.wood, lx, lz, pts, legSegs, true, true)
			// Satin brass foot ferrule.
			morgAddCylinderOriented(b.gold,
				morgVec3{lx, 0, lz},
				morgVec3{lx, legH * 0.09, lz},
				legR*0.66, legR*0.76, legSegs, 0, false, true, false)
		}
		// Side stretcher connecting front & back leg.
		morgAddBoxMinMax(b.wood, sx*W*0.43-legR*0.45, legH*0.26, cabZ-cabDepth*0.38, sx*W*0.43+legR*0.45, legH*0.33, cabZ+cabDepth*0.38)
	}
	// Rear modesty panel & tonewheel generator housing under console.
	morgAddBoxMinMax(b.wood, -W*0.45, legH*0.28, cabZ-cabDepth*0.44, W*0.45, legH, cabZ-cabDepth*0.34)

	// 2. Main walnut console cabinet with overhanging top lid and side cheek blocks.
	morgAddBoxMinMax(b.wood, -W*0.49, legH, cabZ-cabDepth*0.46, W*0.49, cabTopY, cabZ+cabDepth*0.18)
	// Side cheeks extending forward around manuals.
	cheekW := W * 0.055
	for _, sign := range []float64{-1, 1} {
		x0 := sign*W*0.49 - cheekW
		x1 := sign * W * 0.49
		if sign < 0 {
			x0, x1 = sign*W*0.49, sign*W*0.49+cheekW
		}
		morgAddBoxMinMax(b.wood, x0, legH, cabZ+cabDepth*0.16, x1, cabTopY, cabZ+cabDepth*0.50)
	}
	// Overhanging walnut top lid.
	morgAddBoxMinMax(b.wood, -W*0.50, cabTopY, cabZ-cabDepth*0.48, W*0.50, cabTopY+H*0.032, cabZ+cabDepth*0.28)
	// Decorative brass Hammond nameplate strip on rear/front rail.
	morgAddBoxMinMax(b.gold, -W*0.16, cabTopY-H*0.04, cabZ+cabDepth*0.275, W*0.16, cabTopY-H*0.015, cabZ+cabDepth*0.295)

	// 3. Tiered 61-key manuals (default 2).
	kbW := W - 2*cheekW - 0.02
	kbD := cabDepth * 0.34
	manualBaseY := legH + H*0.04
	manualStepY := math.Min(H*0.075, (cabTopY-manualBaseY-H*0.12)/float64(cfg.manuals))
	if manualStepY < 0.045 {
		manualStepY = 0.045
	}
	for mIdx := 0; mIdx < cfg.manuals; mIdx++ {
		my := manualBaseY + float64(mIdx)*manualStepY
		mz := cabZ + cabDepth*0.48 - float64(mIdx)*(kbD*0.42)
		morgAddManualKeyboard(b.wood, b.ivory, b.ebony, 0, my, mz, kbW, kbD, 0.020, 36)
	}

	// 4. Iconic Hammond harmonic drawbars (mapped from pipeCount, clamped 9..36).
	drawbars := cfg.pipeCount
	if drawbars < 9 {
		drawbars = 9
	}
	if drawbars > 36 {
		drawbars = 36
	}
	barRailY := cabTopY - H*0.055
	barZ := cabZ + cabDepth*0.22
	barSpan := kbW * 0.88
	barPitch := barSpan / float64(drawbars)
	// Dark recessed drawbar bezel.
	morgAddBox(b.ebony, 0, barRailY, barZ, barSpan+0.04, H*0.045, 0.04)
	for i := 0; i < drawbars; i++ {
		bx := -barSpan*0.5 + (float64(i)+0.5)*barPitch
		// Jazz registration pull-out (longer on lower harmonics).
		pull := 0.018 + (0.048 * rng.Float64())
		if i%9 < 3 {
			pull += 0.024
		}
		morgAddBox(b.pipes, bx, barRailY, barZ+pull*0.5, barPitch*0.42, 0.008, pull)
		// Colored drawbar tip (brown/gold for sub-octaves, ivory for fundamentals, ebony for harmonics).
		tipTarget := b.ivory
		switch i % 9 {
		case 0, 1:
			tipTarget = b.gold
		case 4, 6, 7:
			tipTarget = b.ebony
		}
		morgAddBox(tipTarget, bx, barRailY, barZ+pull+0.008, barPitch*0.64, 0.018, 0.016)
	}

	// Rotary vibrato dial + glowing amber pilot indicator lamp on right cheek.
	morgAddCylinderOriented(b.ebony,
		morgVec3{-W * 0.42, cabTopY - H*0.06, cabZ + cabDepth*0.36},
		morgVec3{-W * 0.42, cabTopY - H*0.02, cabZ + cabDepth*0.36},
		0.022, 0.018, 10, 0, false, false, true)
	morgAddCylinderOriented(b.glow,
		morgVec3{W * 0.40, cabTopY - H*0.04, cabZ + cabDepth*0.29},
		morgVec3{W * 0.40, cabTopY - H*0.04, cabZ + cabDepth*0.32},
		0.010, 0.008, 8, 0, false, false, true)

	// 5. Folding walnut music rack reaching exact Y = H.
	rackH := H - (cabTopY + H*0.032)
	if rackH > 0.02 {
		morgAddOrientedBox(b.wood,
			morgVec3{0, cabTopY + H*0.032 + rackH*0.5, cabZ + cabDepth*0.04},
			morgVec3{1, 0, 0},
			morgUnit(morgVec3{0, 0.96, -0.28}),
			morgUnit(morgVec3{0, 0.28, 0.96}),
			W*0.56, rackH*1.04, 0.018)
		// Ensure exact top Y = H with trim lip.
		morgAddBoxMinMax(b.gold, -W*0.28, H-0.012, cabZ+cabDepth*0.02, W*0.28, H, cabZ+cabDepth*0.04)
	}

	// 6. Bass pedalboard & right-hand metallic expression swell pedal.
	pbW := W * 0.72
	pbD := D * 0.52
	morgAddPedalboard(b.wood, b.ivory, b.ebony, -W*0.06, cabZ+cabDepth*0.52, pbW, pbD, 16)
	morgAddOrientedBox(b.pipes,
		morgVec3{W * 0.34, 0.14, cabZ + cabDepth*0.26},
		morgVec3{1, 0, 0},
		morgUnit(morgVec3{0, 0.86, 0.51}),
		morgUnit(morgVec3{0, -0.51, 0.86}),
		0.10, 0.024, 0.24)

	// 7. Classic walnut B-3 bench with turned legs.
	if cfg.bench {
		benchW := W * 0.88
		benchD := math.Min(D*0.46, 0.36)
		benchH := legH * 0.96
		benchZ := cabZ + cabDepth*0.54 + benchD*0.62
		morgAddOrganBench(b.wood, b.gold, 0, benchZ, benchW, benchD, benchH, true, false, segs)
	}
}

// morgBuildBaroque constructs an ornate gilded cream-and-gold chamber pipe organ with
// symmetrical mitered pipe flats, gilded pipe shades, and carved crest finials.
func morgBuildBaroque(cfg morgNormalizedOpts, rng *morgRNG, b *morgBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	caseD := D * 0.58
	caseZ := -D*0.5 + caseD*0.5
	frontZ := caseZ + caseD*0.5

	lowerH := H * 0.36
	pipeBaseY := lowerH + H*0.025
	corniceY := H * 0.86

	// 1. Cream-lacquered base plinth & gilded paneled wainscot.
	morgAddBoxMinMax(b.wood, -W*0.47, 0, caseZ-caseD*0.50, W*0.47, H*0.045, frontZ+0.04)
	morgAddBoxMinMax(b.gold, -W*0.48, H*0.040, frontZ+0.03, W*0.48, H*0.052, frontZ+0.055)
	morgAddBoxMinMax(b.wood, -W*0.44, H*0.045, caseZ-caseD*0.46, W*0.44, lowerH, frontZ)

	// Ornate gold-leaf belt cornice.
	morgAddBoxMinMax(b.wood, -W*0.49, lowerH, caseZ-caseD*0.50, W*0.49, pipeBaseY, frontZ+caseD*0.14)
	morgAddBoxMinMax(b.gold, -W*0.50, lowerH+H*0.004, frontZ+caseD*0.12, W*0.50, pipeBaseY-H*0.002, frontZ+caseD*0.17)

	// Upper case back & shadow niche.
	morgAddBoxMinMax(b.wood, -W*0.45, pipeBaseY, caseZ-caseD*0.46, W*0.45, corniceY, caseZ+caseD*0.06)
	morgAddBoxMinMax(b.ebony, -W*0.43, pipeBaseY, caseZ+caseD*0.06, W*0.43, corniceY-H*0.02, caseZ+caseD*0.12)

	// Gilded fluted baroque pilasters & carved side ear wings.
	for _, sign := range []float64{-1, 1} {
		// Outer pilasters.
		morgAddBoxMinMax(b.wood, sign*W*0.45-W*0.03, pipeBaseY, caseZ-caseD*0.46, sign*W*0.45+W*0.03, corniceY, frontZ+caseD*0.08)
		morgAddBoxMinMax(b.gold, sign*W*0.45-W*0.015, pipeBaseY, frontZ+caseD*0.07, sign*W*0.45+W*0.015, corniceY, frontZ+caseD*0.11)
		// Ornate gilded side scrollwork ear wings.
		morgAddBoxMinMax(b.gold, sign*W*0.48, pipeBaseY+H*0.06, frontZ-0.02, sign*W*0.50, corniceY-H*0.06, frontZ+0.04)
	}

	// 2. Symmetrical 3-turret + 2-flat Baroque facade with gilded crest pediment & finials.
	turretXs := []float64{-W * 0.34, 0, W * 0.34}
	turretWs := []float64{W * 0.21, W * 0.24, W * 0.21}
	turretTops := []float64{H * 0.87, H * 0.91, H * 0.87}

	for i := 0; i < 3; i++ {
		tx := turretXs[i]
		tw := turretWs[i]
		tt := turretTops[i]
		tz := frontZ + caseD*0.12

		// Turret crown & bright gold-leaf entablature.
		morgAddBoxMinMax(b.wood, tx-tw*0.54, tt-H*0.035, caseZ, tx+tw*0.54, tt, tz+tw*0.30)
		morgAddBoxMinMax(b.gold, tx-tw*0.57, tt-H*0.028, tz+tw*0.26, tx+tw*0.57, tt+H*0.004, tz+tw*0.34)
		// Gilded arched pipe shade filigree.
		morgAddGothicArch(b.gold, tx, tt-H*0.11, tz+tw*0.22, tw*0.86, H*0.08, 0.032, 0.024, segs)

		// Carved Baroque urn/crest finial (center finial reaches exact H).
		finTop := H * 0.95
		if i == 1 {
			finTop = H
		}
		morgAddSpireFinial(b.wood, b.gold, tx, tt, tz+tw*0.08, tw*0.13, finTop, segs, true)
	}

	// 3. Symmetrical mitered burnished-tin pipe flats & turrets.
	totalPipes := cfg.pipeCount
	centerN := int(math.Max(3, math.Round(float64(totalPipes)*0.26)))
	if centerN%2 == 0 {
		centerN++
	}
	sideN := int(math.Max(3, math.Round(float64(totalPipes)*0.20)))
	if sideN%2 == 0 {
		sideN++
	}
	flatN := (totalPipes - centerN - 2*sideN) / 2
	if flatN < 2 {
		flatN = 2
	}

	turretCounts := []int{sideN, centerN, sideN}
	for ti := 0; ti < 3; ti++ {
		n := turretCounts[ti]
		tx := turretXs[ti]
		tw := turretWs[ti] * 0.80
		maxH := turretTops[ti] - H*0.042 - pipeBaseY
		tz := frontZ + caseD*0.10
		pipeR := math.Min(tw/(float64(n)*2.2), W*0.028)
		for i := 0; i < n; i++ {
			u := 0.0
			if n > 1 {
				u = float64(i)/float64(n-1)*2.0 - 1.0
			}
			px := tx + u*tw*0.45
			pz := tz + math.Cos(u*math.Pi*0.5)*tw*0.20
			pH := maxH * (1.0 - 0.16*math.Abs(u))
			morgAddOrganPipe(b.pipes, b.gold, b.ebony, px, pipeBaseY, pz, pipeR*(1.0-0.10*math.Abs(u)), pH, segs, true, false, rng)
		}
	}

	flatBounds := [][2]float64{{-W * 0.22, -W * 0.13}, {W * 0.13, W * 0.22}}
	for _, fb := range flatBounds {
		fw := fb[1] - fb[0]
		fx := 0.5 * (fb[0] + fb[1])
		// Gilded flat cornice + arch shade.
		morgAddBoxMinMax(b.wood, fb[0]-0.02, H*0.79, caseZ, fb[1]+0.02, H*0.825, frontZ+caseD*0.08)
		morgAddBoxMinMax(b.gold, fb[0]-0.02, H*0.795, frontZ+caseD*0.07, fb[1]+0.02, H*0.815, frontZ+caseD*0.10)
		morgAddGothicArch(b.gold, fx, H*0.72, frontZ+caseD*0.07, fw*0.92, H*0.075, 0.028, 0.020, segs)

		pipeR := math.Min(fw/(float64(flatN)*2.3), W*0.020)
		maxFlatH := H*0.785 - pipeBaseY
		for i := 0; i < flatN; i++ {
			t := 0.5
			if flatN > 1 {
				t = float64(i) / float64(flatN-1)
			}
			// Symmetrical mitered V-dip in each flat.
			distMid := math.Abs(t - 0.5)
			px := fb[0] + pipeR*1.25 + t*(fw-pipeR*2.5)
			pH := maxFlatH * (0.72 + 0.52*distMid)
			morgAddOrganPipe(b.pipes, b.gold, b.ebony, px, pipeBaseY, frontZ+caseD*0.02, pipeR, pH, segs, true, false, rng)
		}
	}

	// 4. Built-in Baroque keyboard console with flanking gilt drawstop knobs.
	consoleW := math.Min(W*0.58, 1.48)
	consoleD := D * 0.30
	consoleFrontZ := frontZ + consoleD
	consoleBaseY := math.Min(H*0.21, 0.76)
	jambW := consoleW * 0.16
	manualStepY := 0.064
	manualStepZ := 0.105

	for _, sign := range []float64{-1, 1} {
		jx := sign * (consoleW*0.5 - jambW*0.5)
		morgAddBoxMinMax(b.wood, jx-jambW*0.5, 0, frontZ-0.02, jx+jambW*0.5, consoleBaseY+float64(cfg.manuals)*manualStepY+0.20, consoleFrontZ)
		morgAddDrawstopBank(b.wood, b.gold, b.ivory,
			jx, consoleBaseY+0.04, consoleFrontZ-0.04,
			jambW*0.84, float64(cfg.manuals)*manualStepY+0.14, 0.045,
			2, 3, segs, rng)
	}

	kbW := consoleW - 2*jambW
	kbD := math.Min(consoleD*0.58, 0.22)
	for mIdx := 0; mIdx < cfg.manuals; mIdx++ {
		my := consoleBaseY + float64(mIdx)*manualStepY
		mz := consoleFrontZ - float64(mIdx)*manualStepZ
		morgAddManualKeyboard(b.wood, b.ivory, b.ebony, 0, my, mz, kbW, kbD, 0.022, 28)
	}

	// Ornate gilded music stand + warm console lamp.
	deskY := consoleBaseY + float64(cfg.manuals)*manualStepY + 0.12
	deskZ := consoleFrontZ - float64(cfg.manuals-1)*manualStepZ - kbD*0.62
	morgAddOrientedBox(b.gold,
		morgVec3{0, deskY, deskZ},
		morgVec3{1, 0, 0},
		morgUnit(morgVec3{0, 0.92, -0.39}),
		morgUnit(morgVec3{0, 0.39, 0.92}),
		kbW*0.68, 0.24, 0.018)
	morgAddBox(b.glow, 0, deskY+0.13, deskZ+0.03, kbW*0.34, 0.016, 0.016)

	// 5. Compact chamber pedalboard & optional cream-and-gold bench.
	pbW := kbW * 0.90
	pbD := math.Min(D*0.32, 0.46)
	morgAddPedalboard(b.wood, b.ivory, b.ebony, 0, consoleFrontZ+pbD*0.42, pbW, pbD, 16)

	if cfg.bench {
		benchW := consoleW * 0.84
		benchD := math.Min(D*0.26, 0.34)
		benchH := math.Min(consoleBaseY*0.76, 0.58)
		benchZ := consoleFrontZ + pbD*0.48 + benchD*0.58
		morgAddOrganBench(b.wood, b.gold, 0, benchZ, benchW, benchD, benchH, true, true, segs)
	}
}

// morgBuildHaunted constructs a dark Gothic vampire-manor towering blackened-oak & corroded-iron
// pipe organ with wrought-iron candelabra sconces and eerie flickering candles.
func morgBuildHaunted(cfg morgNormalizedOpts, rng *morgRNG, b *morgBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	caseD := D * 0.58
	caseZ := -D*0.5 + caseD*0.5
	frontZ := caseZ + caseD*0.5

	lowerH := H * 0.36
	pipeBaseY := lowerH + H*0.02
	corniceY := H * 0.84

	// 1. Heavy blackened-oak stepped plinth & brooding casework.
	morgAddBoxMinMax(b.wood, -W*0.49, 0, caseZ-caseD*0.52, W*0.49, H*0.05, frontZ+caseD*0.05)
	morgAddBoxMinMax(b.wood, -W*0.45, H*0.05, caseZ-caseD*0.48, W*0.45, lowerH, frontZ)
	morgAddBoxMinMax(b.wood, -W*0.50, lowerH, caseZ-caseD*0.52, W*0.50, pipeBaseY, frontZ+caseD*0.14)

	// Upper blackened backbox + eerie recessed glow slit behind pipes.
	morgAddBoxMinMax(b.wood, -W*0.46, pipeBaseY, caseZ-caseD*0.48, W*0.46, corniceY, caseZ+caseD*0.08)
	morgAddBoxMinMax(b.ebony, -W*0.44, pipeBaseY, caseZ+caseD*0.08, W*0.44, corniceY-H*0.02, caseZ+caseD*0.14)
	// Subtle haunted backlit slit deep inside central pipe niche.
	morgAddBox(b.glow, 0, pipeBaseY+(corniceY-pipeBaseY)*0.42, caseZ+caseD*0.145, W*0.14, (corniceY-pipeBaseY)*0.55, 0.015)

	// Jagged Gothic buttress pilasters & iron strapping bands.
	pilasterXs := []float64{-W * 0.47, -W * 0.25, -W * 0.13, W * 0.13, W * 0.25, W * 0.47}
	for _, px := range pilasterXs {
		morgAddBoxMinMax(b.wood, px-W*0.022, 0, frontZ-0.04, px+W*0.022, corniceY, frontZ+caseD*0.12)
		// Corroded iron strapping collars.
		for _, bandFrac := range []float64{0.25, 0.55, 0.80} {
			by := H * bandFrac
			morgAddBox(b.gold, px, by, frontZ+caseD*0.06, W*0.052, H*0.016, caseD*0.16)
		}
		// Tall sharp Gothic needle spire atop outer & inner pilasters.
		spireTop := H * 0.93
		if math.Abs(px) < W*0.20 {
			spireTop = H * 0.96
		}
		morgAddSpireFinial(b.wood, b.gold, px, corniceY, frontZ+caseD*0.06, W*0.026, spireTop, segs, false)
	}

	// 2. Three towering haunted pipe towers + jagged Gothic lancet arches.
	towerXs := []float64{-W * 0.36, 0, W * 0.36}
	towerWs := []float64{W * 0.21, W * 0.24, W * 0.21}
	towerTops := []float64{H * 0.87, H * 0.90, H * 0.87}

	for i := 0; i < 3; i++ {
		tx := towerXs[i]
		tw := towerWs[i]
		tt := towerTops[i]
		tz := frontZ + caseD*0.14

		morgAddBoxMinMax(b.wood, tx-tw*0.52, tt-H*0.032, caseZ, tx+tw*0.52, tt, tz+tw*0.32)
		morgAddGothicArch(b.gold, tx, tt-H*0.15, tz+tw*0.24, tw*0.86, H*0.12, 0.042, 0.028, segs)

		spireTop := H * 0.95
		if i == 1 {
			spireTop = H // Exact height H
		}
		morgAddSpireFinial(b.wood, b.gold, tx, tt, tz+tw*0.10, tw*0.10, spireTop, segs, false)
	}

	// 3. Corroded-iron organ pipes with subtle age lean & iron retaining crossbars.
	totalPipes := cfg.pipeCount
	centerN := int(math.Max(3, math.Round(float64(totalPipes)*0.25)))
	if centerN%2 == 0 {
		centerN++
	}
	sideN := int(math.Max(3, math.Round(float64(totalPipes)*0.20)))
	if sideN%2 == 0 {
		sideN++
	}
	flatN := (totalPipes - centerN - 2*sideN) / 2
	if flatN < 2 {
		flatN = 2
	}

	towerCounts := []int{sideN, centerN, sideN}
	for ti := 0; ti < 3; ti++ {
		n := towerCounts[ti]
		tx := towerXs[ti]
		tw := towerWs[ti] * 0.82
		maxH := towerTops[ti] - H*0.04 - pipeBaseY
		tz := frontZ + caseD*0.11
		pipeR := math.Min(tw/(float64(n)*2.2), W*0.028)
		for i := 0; i < n; i++ {
			u := 0.0
			if n > 1 {
				u = float64(i)/float64(n-1)*2.0 - 1.0
			}
			px := tx + u*tw*0.45
			pz := tz + math.Cos(u*math.Pi*0.5)*tw*0.22
			pH := maxH * (1.0 - 0.16*math.Abs(u))
			morgAddOrganPipe(b.pipes, b.gold, b.ebony, px, pipeBaseY, pz, pipeR*(1.0-0.10*math.Abs(u)), pH, segs, false, true, rng)
		}
		// Corroded iron retaining bar across the pipe tower.
		morgAddBox(b.gold, tx, pipeBaseY+maxH*0.52, tz+tw*0.24, tw*1.04, 0.028, 0.028)
	}

	flatBounds := [][2]float64{{-W * 0.23, -W * 0.14}, {W * 0.14, W * 0.23}}
	for _, fb := range flatBounds {
		fw := fb[1] - fb[0]
		pipeR := math.Min(fw/(float64(flatN)*2.3), W*0.020)
		maxFlatH := H*0.77 - pipeBaseY
		for i := 0; i < flatN; i++ {
			t := 0.5
			if flatN > 1 {
				t = float64(i) / float64(flatN-1)
			}
			px := fb[0] + pipeR*1.25 + t*(fw-pipeR*2.5)
			pH := maxFlatH * (0.68 + 0.30*math.Abs(t-0.5)*2.0)
			morgAddOrganPipe(b.pipes, b.gold, b.ebony, px, pipeBaseY, frontZ+caseD*0.03, pipeR, pH, segs, false, true, rng)
		}
	}

	// 4. Flanking wrought-iron candelabra sconces with flickering candles!
	candelabraY := lowerH + H*0.04
	candelabraScale := math.Max(0.75, math.Min(1.35, H/4.5))
	for _, sign := range []float64{-1, 1} {
		morgAddCandelabra(b.gold, b.ivory, b.glow, sign*W*0.38, candelabraY, frontZ+caseD*0.14, candelabraScale, segs, rng)
	}

	// 5. Recessed Gothic console with bone-ivory & obsidian manuals + drawstop jambs.
	consoleW := math.Min(W*0.48, 1.72)
	consoleD := D * 0.32
	consoleFrontZ := frontZ + consoleD
	consoleBaseY := math.Min(H*0.155, 0.78)
	manualStepY := 0.068
	manualStepZ := 0.115
	jambW := consoleW * 0.16

	for _, sign := range []float64{-1, 1} {
		jx := sign * (consoleW*0.5 - jambW*0.5)
		morgAddBoxMinMax(b.wood, jx-jambW*0.5, 0, frontZ-0.02, jx+jambW*0.5, consoleBaseY+float64(cfg.manuals)*manualStepY+0.28, consoleFrontZ)
		morgAddDrawstopBank(b.wood, b.gold, b.ivory,
			jx, consoleBaseY+0.06, consoleFrontZ-0.04,
			jambW*0.86, float64(cfg.manuals)*manualStepY+0.18, 0.05,
			2, 4, segs, rng)
	}

	kbW := consoleW - 2*jambW
	kbD := math.Min(consoleD*0.56, 0.24)
	for mIdx := 0; mIdx < cfg.manuals; mIdx++ {
		my := consoleBaseY + float64(mIdx)*manualStepY
		mz := consoleFrontZ - float64(mIdx)*manualStepZ
		morgAddManualKeyboard(b.wood, b.ivory, b.ebony, 0, my, mz, kbW, kbD, 0.024, 30)
	}

	// Gothic music desk with twin small console candles.
	deskY := consoleBaseY + float64(cfg.manuals)*manualStepY + 0.15
	deskZ := consoleFrontZ - float64(cfg.manuals-1)*manualStepZ - kbD*0.64
	morgAddOrientedBox(b.wood,
		morgVec3{0, deskY, deskZ},
		morgVec3{1, 0, 0},
		morgUnit(morgVec3{0, 0.92, -0.39}),
		morgUnit(morgVec3{0, 0.39, 0.92}),
		kbW*0.70, 0.28, 0.024)

	// 6. Pedalboard & optional gothic bench.
	pbW := kbW * 0.95
	pbD := math.Min(D*0.30, 0.54)
	morgAddPedalboard(b.wood, b.ivory, b.ebony, 0, consoleFrontZ+pbD*0.44, pbW, pbD, 20)

	if cfg.bench {
		benchW := consoleW * 0.86
		benchD := math.Min(D*0.22, 0.38)
		benchH := math.Min(consoleBaseY*0.78, 0.62)
		benchZ := consoleFrontZ + pbD*0.50 + benchD*0.55
		morgAddOrganBench(b.wood, b.gold, 0, benchZ, benchW, benchD, benchH, false, false, segs)
	}
}

// morgBuildTheater constructs a flamboyant 1920s silent-cinema Wurlitzer horseshoe-console
// theater organ with wraparound glowing stop-tabs, illuminated Art Deco music desk, and
// decorative sunburst chamber pipe crest.
func morgBuildTheater(cfg morgNormalizedOpts, rng *morgRNG, b *morgBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	// Console body fills lower ~64% of height; decorative Art Deco sunburst pipe crest rises to exact H.
	consoleH := H * 0.64
	consoleD := D * 0.62
	consoleZ := -D*0.5 + consoleD*0.5
	frontZ := consoleZ + consoleD*0.5

	// 1. Stepped Art Deco horseshoe console cabinet grounded at Y = 0.
	// Base plinth with gold waterfall strips.
	morgAddBoxMinMax(b.wood, -W*0.48, 0, consoleZ-consoleD*0.50, W*0.48, H*0.055, frontZ)
	morgAddBoxMinMax(b.gold, -W*0.49, H*0.02, consoleZ-consoleD*0.51, W*0.49, H*0.042, frontZ+0.015)

	// Main central console body.
	morgAddBoxMinMax(b.wood, -W*0.42, H*0.055, consoleZ-consoleD*0.48, W*0.42, consoleH, consoleZ+consoleD*0.06)

	// Curved/angled horseshoe side wings wrapping forward around the organist (+Z).
	wingLen := consoleD * 0.56
	wingThick := W * 0.14
	for _, sign := range []float64{-1, 1} {
		// Angled Art Deco cheek wing.
		wx := sign * (W * 0.40)
		wz := consoleZ + consoleD*0.26
		angle := sign * 0.28
		c, s := math.Cos(angle), math.Sin(angle)
		right := morgVec3{c, 0, s}
		fwd := morgVec3{-s, 0, c}
		morgAddOrientedBox(b.wood,
			morgVec3{wx, consoleH * 0.52, wz},
			right, morgVec3{0, 1, 0}, fwd,
			wingThick, consoleH*0.94, wingLen)

		// Three stepped vertical Art Deco gold waterfall trim bars on outer cheek.
		for k := 0; k < 3; k++ {
			barH := consoleH * (0.76 - float64(k)*0.12)
			offZ := wz - wingLen*0.24 + float64(k)*wingLen*0.24
			morgAddBox(b.gold, sign*(W*0.475-float64(k)*0.015), barH*0.5+H*0.055, offZ, 0.024, barH, 0.042)
		}
	}

	// Molded horseshoe top cap rail.
	morgAddBoxMinMax(b.wood, -W*0.49, consoleH, consoleZ-consoleD*0.50, W*0.49, consoleH+H*0.035, consoleZ+consoleD*0.18)
	morgAddBoxMinMax(b.gold, -W*0.50, consoleH+H*0.010, consoleZ+consoleD*0.16, W*0.50, consoleH+H*0.028, consoleZ+consoleD*0.20)

	// 2. Wraparound semicircular double-tier glowing Wurlitzer horseshoe stop-tab bolster!
	bolsterR := W * 0.36
	bolsterCenterZ := consoleZ + consoleD*0.36
	tabCount := 24
	for tier := 0; tier < 2; tier++ {
		ty := consoleH - H*0.06 - float64(tier)*H*0.055
		rad := bolsterR - float64(tier)*0.055
		for i := 0; i < tabCount; i++ {
			// Semicircular arc from -145 deg to -35 deg (facing +Z towards organist).
			frac := float64(i) / float64(tabCount-1)
			ang := -math.Pi*0.86 + frac*(math.Pi*0.72)
			tx := rad * math.Cos(ang)
			tz := bolsterCenterZ + rad*math.Sin(ang)

			// Radial inward direction toward organist.
			inDir := morgUnit(morgVec3{-math.Cos(ang), 0, -math.Sin(ang)})
			tang := morgUnit(morgVec3{-math.Sin(ang), 0, math.Cos(ang)})
			up := morgUnit(morgAdd(morgVec3{0, 0.85, 0}, morgScale(inDir, 0.52)))

			// Backing rail segment.
			morgAddOrientedBox(b.ebony, morgVec3{tx, ty, tz}, tang, up, inDir, 0.042, 0.044, 0.032)
			// Illuminated stop-tab tongue (alternating glowing backlit tabs and crisp ivory tongues).
			tabTarget := b.ivory
			if (i+tier)%3 == 0 {
				tabTarget = b.glow
			}
			morgAddOrientedBox(tabTarget,
				morgAdd(morgVec3{tx, ty, tz}, morgScale(inDir, 0.024)),
				tang, up, inDir,
				0.028, 0.036, 0.014)
		}
	}

	// Illuminated glow cove strip running along the underside of the horseshoe bolster.
	for i := 0; i < 12; i++ {
		frac := (float64(i) + 0.5) / 12.0
		ang := -math.Pi*0.84 + frac*(math.Pi*0.68)
		gx := (bolsterR - 0.03) * math.Cos(ang)
		gz := bolsterCenterZ + (bolsterR-0.03)*math.Sin(ang)
		tang := morgUnit(morgVec3{-math.Sin(ang), 0, math.Cos(ang)})
		inDir := morgUnit(morgVec3{-math.Cos(ang), 0, -math.Sin(ang)})
		morgAddOrientedBox(b.glow, morgVec3{gx, consoleH - H*0.025, gz}, tang, morgVec3{0, 1, 0}, inDir, 0.095, 0.018, 0.018)
	}

	// 3. Multi-manual keyboards recessed inside the horseshoe (default 3).
	kbW := W * 0.54
	kbD := math.Min(consoleD*0.24, 0.21)
	manualBaseY := H * 0.30
	manualStepY := math.Min(0.062, (consoleH-H*0.18-manualBaseY)/float64(cfg.manuals))
	if manualStepY < 0.045 {
		manualStepY = 0.045
	}
	manualStepZ := 0.095
	for mIdx := 0; mIdx < cfg.manuals; mIdx++ {
		my := manualBaseY + float64(mIdx)*manualStepY
		mz := frontZ - 0.04 - float64(mIdx)*manualStepZ
		morgAddManualKeyboard(b.wood, b.ivory, b.ebony, 0, my, mz, kbW, kbD, 0.022, 30)
		// Row of ivory thumb pistons under each keyslip.
		for p := -3; p <= 3; p++ {
			px := float64(p) * (kbW * 0.09)
			morgAddCylinderOriented(b.ivory,
				morgVec3{px, my - 0.010, mz - kbD*0.18},
				morgVec3{px, my - 0.010, mz - kbD*0.10},
				0.007, 0.007, 6, 0, false, false, true)
		}
	}

	// 4. Illuminated Art Deco music desk centered above horseshoe.
	deskY := consoleH + H*0.10
	deskZ := consoleZ + consoleD*0.02
	morgAddOrientedBox(b.wood,
		morgVec3{0, deskY, deskZ},
		morgVec3{1, 0, 0},
		morgUnit(morgVec3{0, 0.90, -0.43}),
		morgUnit(morgVec3{0, 0.43, 0.90}),
		kbW*0.72, H*0.14, 0.024)
	morgAddBox(b.gold, 0, deskY-H*0.06, deskZ+0.05, kbW*0.75, 0.024, 0.048)
	// Glowing Art Deco translucent music desk header bar.
	morgAddBox(b.glow, 0, deskY+H*0.072, deskZ-0.02, kbW*0.58, 0.028, 0.024)

	// 5. Decorative Art Deco sunburst display pipe crest rising behind the console to exact Y = H.
	crestBaseY := consoleH + H*0.035
	crestZ := consoleZ - consoleD*0.30
	crestW := W * 0.84
	maxPipeH := H - crestBaseY
	nPipes := cfg.pipeCount
	pipeR := math.Min(crestW/(float64(nPipes)*2.2), W*0.025)
	for i := 0; i < nPipes; i++ {
		u := 0.0
		if nPipes > 1 {
			u = float64(i)/float64(nPipes-1)*2.0 - 1.0
		}
		px := u * (crestW * 0.48)
		// Art Deco stepped sunburst silhouette reaching exact H at center.
		step := math.Floor(math.Abs(u)*4.0) / 4.0
		pH := maxPipeH * (1.0 - 0.42*step)
		if i == nPipes/2 {
			pH = maxPipeH
		}
		morgAddOrganPipe(b.pipes, b.gold, b.ebony, px, crestBaseY, crestZ, pipeR*(1.0-0.15*math.Abs(u)), pH, segs, true, false, rng)
	}
	// Art Deco gold chevron crossbar across display pipes.
	morgAddBox(b.gold, 0, crestBaseY+maxPipeH*0.38, crestZ+pipeR*1.4, crestW*0.96, 0.032, 0.024)

	// 6. Wide theater pedalboard & triple expression swell shoes.
	pbW := kbW * 1.04
	pbD := math.Min(D*0.34, 0.54)
	morgAddPedalboard(b.wood, b.ivory, b.ebony, 0, frontZ+pbD*0.42, pbW, pbD, 20)
	for _, ox := range []float64{-0.16, 0, 0.16} {
		morgAddOrientedBox(b.gold,
			morgVec3{ox, 0.18, consoleZ + consoleD*0.18},
			morgVec3{1, 0, 0},
			morgUnit(morgVec3{0, 0.85, 0.52}),
			morgUnit(morgVec3{0, -0.52, 0.85}),
			0.085, 0.022, 0.22)
	}

	// 7. Matching Art Deco theater organ bench.
	if cfg.bench {
		benchW := W * 0.62
		benchD := math.Min(D*0.24, 0.38)
		benchH := math.Min(manualBaseY*0.86, 0.58)
		benchZ := frontZ + pbD*0.48 + benchD*0.56
		morgAddOrganBench(b.wood, b.gold, 0, benchZ, benchW, benchD, benchH, false, true, segs)
	}
}

// ============================================================================
// Math, RNG, color, and atomic I/O helpers (morg* prefix)
// ============================================================================

func morgTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return morgNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func morgNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type morgRNG struct {
	state uint64
}

func morgNewRNG(seed int64) *morgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &morgRNG{state: s}
}

func (r *morgRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *morgRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func morgCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func morgCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{morgCleanZero(v[0]), morgCleanZero(v[1]), morgCleanZero(v[2])}
}

func morgIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func morgParseHexRGBLinear(raw string) ([3]float64, error) {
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
		morgSRGBToLinear(float64(r) / 255.0),
		morgSRGBToLinear(float64(g) / 255.0),
		morgSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func morgSRGBToLinear(c float64) float64 {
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

func morgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshorgan-*.tmp")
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
