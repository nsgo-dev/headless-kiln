package authormeshobservatory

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
	mmslDefaultPreset   = "classical"
	mmslDefaultWidth    = 5.6
	mmslDefaultDepth    = 7.2
	mmslDefaultHeight   = 5.4
	mmslDefaultSteps    = 3
	mmslDefaultColumns  = 4
	mmslDefaultDoorOpen = 0.0
	mmslDefaultSegments = 16
	mmslDefaultSeed     = int64(1)

	mmslMinSteps    = 1
	mmslMaxSteps    = 8
	mmslMinColumns  = 2
	mmslMaxColumns  = 16
	mmslMinSegments = 6
	mmslMaxSegments = 48
)

// MeshMausoleumOptions configures BuildMeshMausoleum and WriteMeshMausoleumGLB.
type MeshMausoleumOptions struct {
	Preset      string
	Width       float64
	Depth       float64
	Height      float64
	Steps       int
	Columns     int
	DoorOpen    float64
	Segments    int
	Seed        int64
	StoneColor  string
	RoofColor   string
	MetalColor  string
	AccentColor string
	GlowColor   string
}

// DefaultMeshMausoleumOptions returns the default procedural mausoleum generator options.
// Empty color strings select the authentic palette for the chosen preset.
func DefaultMeshMausoleumOptions() MeshMausoleumOptions {
	return MeshMausoleumOptions{
		Preset:   mmslDefaultPreset,
		Width:    mmslDefaultWidth,
		Depth:    mmslDefaultDepth,
		Height:   mmslDefaultHeight,
		Steps:    mmslDefaultSteps,
		Columns:  mmslDefaultColumns,
		DoorOpen: mmslDefaultDoorOpen,
		Segments: mmslDefaultSegments,
		Seed:     mmslDefaultSeed,
	}
}

// MeshMausoleumReport summarizes a BuildMeshMausoleum or WriteMeshMausoleumGLB run.
type MeshMausoleumReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Steps     int        `json:"steps"`
	Columns   int        `json:"columns"`
	DoorOpen  float64    `json:"doorOpen"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmslPalette struct {
	stone  string
	roof   string
	metal  string
	accent string
	glow   string
}

func mmslPresetPalette(preset string) mmslPalette {
	switch preset {
	case "gothic":
		return mmslPalette{
			stone:  "#585c63",
			roof:   "#2e343d",
			metal:  "#23262b",
			accent: "#72767e",
			glow:   "#4a9eff",
		}
	case "egyptian":
		return mmslPalette{
			stone:  "#d4b886",
			roof:   "#b89660",
			metal:  "#7a582e",
			accent: "#e2b23b",
			glow:   "#ffae38",
		}
	case "rotunda":
		return mmslPalette{
			stone:  "#dcd5c9",
			roof:   "#4b8b78",
			metal:  "#6c5234",
			accent: "#b5aca0",
			glow:   "#ffd58a",
		}
	case "ruined":
		return mmslPalette{
			stone:  "#6e7069",
			roof:   "#3c4146",
			metal:  "#3d3028",
			accent: "#4d6b3c",
			glow:   "#46f09a",
		}
	default: // classical
		return mmslPalette{
			stone:  "#e5e0d8",
			roof:   "#5b6068",
			metal:  "#6e5134",
			accent: "#8a8782",
			glow:   "#ffb85c",
		}
	}
}

type mmslNormalizedOpts struct {
	preset      string
	width       float64
	depth       float64
	height      float64
	steps       int
	columns     int
	doorOpen    float64
	segments    int
	seed        int64
	stoneColor  [3]float64
	roofColor   [3]float64
	metalColor  [3]float64
	accentColor [3]float64
	glowColor   [3]float64
}

func mmslNormalizeOptions(opts MeshMausoleumOptions) (mmslNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mmslDefaultPreset
	}
	switch preset {
	case "classical", "gothic", "egyptian", "rotunda", "ruined":
	default:
		return mmslNormalizedOpts{}, fmt.Errorf("gen mesh mausoleum: unsupported preset %q (want classical, gothic, egyptian, rotunda, or ruined)", opts.Preset)
	}

	if !mmslIsFinite(opts.Width) || opts.Width <= 0 {
		return mmslNormalizedOpts{}, fmt.Errorf("gen mesh mausoleum: width must be finite and > 0, got %v", opts.Width)
	}
	if !mmslIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mmslNormalizedOpts{}, fmt.Errorf("gen mesh mausoleum: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mmslIsFinite(opts.Height) || opts.Height <= 0 {
		return mmslNormalizedOpts{}, fmt.Errorf("gen mesh mausoleum: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Steps < mmslMinSteps || opts.Steps > mmslMaxSteps {
		return mmslNormalizedOpts{}, fmt.Errorf("gen mesh mausoleum: steps must be in [%d, %d], got %d", mmslMinSteps, mmslMaxSteps, opts.Steps)
	}
	if opts.Columns < mmslMinColumns || opts.Columns > mmslMaxColumns {
		return mmslNormalizedOpts{}, fmt.Errorf("gen mesh mausoleum: columns must be in [%d, %d], got %d", mmslMinColumns, mmslMaxColumns, opts.Columns)
	}
	if !mmslIsFinite(opts.DoorOpen) || opts.DoorOpen < 0 || opts.DoorOpen > 1 {
		return mmslNormalizedOpts{}, fmt.Errorf("gen mesh mausoleum: door-open must be in [0, 1], got %v", opts.DoorOpen)
	}
	if opts.Segments < mmslMinSegments || opts.Segments > mmslMaxSegments {
		return mmslNormalizedOpts{}, fmt.Errorf("gen mesh mausoleum: segments must be in [%d, %d], got %d", mmslMinSegments, mmslMaxSegments, opts.Segments)
	}

	pal := mmslPresetPalette(preset)
	resolveColor := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mmslParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	stoneColor, err := resolveColor(opts.StoneColor, pal.stone, "stone-color")
	if err != nil {
		return mmslNormalizedOpts{}, err
	}
	roofColor, err := resolveColor(opts.RoofColor, pal.roof, "roof-color")
	if err != nil {
		return mmslNormalizedOpts{}, err
	}
	metalColor, err := resolveColor(opts.MetalColor, pal.metal, "metal-color")
	if err != nil {
		return mmslNormalizedOpts{}, err
	}
	accentColor, err := resolveColor(opts.AccentColor, pal.accent, "accent-color")
	if err != nil {
		return mmslNormalizedOpts{}, err
	}
	glowColor, err := resolveColor(opts.GlowColor, pal.glow, "glow-color")
	if err != nil {
		return mmslNormalizedOpts{}, err
	}

	return mmslNormalizedOpts{
		preset:      preset,
		width:       opts.Width,
		depth:       opts.Depth,
		height:      opts.Height,
		steps:       opts.Steps,
		columns:     opts.Columns,
		doorOpen:    opts.DoorOpen,
		segments:    opts.Segments,
		seed:        opts.Seed,
		stoneColor:  stoneColor,
		roofColor:   roofColor,
		metalColor:  metalColor,
		accentColor: accentColor,
		glowColor:   glowColor,
	}, nil
}

type mmslGroups struct {
	stone  *mmslSubmesh
	roof   *mmslSubmesh
	metal  *mmslSubmesh
	accent *mmslSubmesh
	glow   *mmslSubmesh
}

// BuildMeshMausoleum constructs a deterministic procedural mausoleum landmark model.
func BuildMeshMausoleum(opts MeshMausoleumOptions) (*scenemodel.Built, MeshMausoleumReport, error) {
	cfg, err := mmslNormalizeOptions(opts)
	if err != nil {
		return nil, MeshMausoleumReport{}, err
	}

	g := &mmslGroups{
		stone:  &mmslSubmesh{},
		roof:   &mmslSubmesh{},
		metal:  &mmslSubmesh{},
		accent: &mmslSubmesh{},
		glow:   &mmslSubmesh{},
	}
	rng := mmslNewRNG(cfg.seed)

	switch cfg.preset {
	case "classical":
		mmslBuildClassical(cfg, rng, g)
	case "gothic":
		mmslBuildGothic(cfg, rng, g)
	case "egyptian":
		mmslBuildEgyptian(cfg, rng, g)
	case "rotunda":
		mmslBuildRotunda(cfg, rng, g)
	case "ruined":
		mmslBuildRuined(cfg, rng, g)
	}

	stoneRough, stoneMetal := float32(0.68), float32(0.02)
	roofRough, roofMetal := float32(0.62), float32(0.08)
	metalRough, metalMetal := float32(0.32), float32(0.86)
	accentRough, accentMetal := float32(0.72), float32(0.04)
	glowRough := float32(0.20)
	glowStrength := float32(1.85)

	switch cfg.preset {
	case "classical":
		stoneRough = 0.48
		roofRough = 0.66
		metalRough, metalMetal = 0.30, 0.85
		accentRough = 0.62
	case "gothic":
		stoneRough = 0.80
		roofRough = 0.58
		metalRough, metalMetal = 0.42, 0.88
		accentRough = 0.78
		glowStrength = 2.2
	case "egyptian":
		stoneRough = 0.84
		roofRough = 0.82
		metalRough, metalMetal = 0.34, 0.82
		accentRough, accentMetal = 0.24, 0.90 // gilded solar disk & trim
		glowStrength = 1.6
	case "rotunda":
		stoneRough = 0.54
		roofRough, roofMetal = 0.42, 0.68 // patinated copper dome
		metalRough, metalMetal = 0.32, 0.84
		accentRough = 0.58
	case "ruined":
		stoneRough = 0.88
		roofRough = 0.78
		metalRough, metalMetal = 0.56, 0.76 // weathered rusted iron
		accentRough = 0.90                  // moss & lichen
		glowStrength = 2.4
	}

	matDefs := []struct {
		sub *mmslSubmesh
		mat scenemodel.Material
	}{
		{
			sub: g.stone,
			mat: scenemodel.Material{
				Name:      "mausoleum_stone",
				BaseColor: math3d.Vec4{X: float32(cfg.stoneColor[0]), Y: float32(cfg.stoneColor[1]), Z: float32(cfg.stoneColor[2]), W: 1},
				Roughness: stoneRough,
				Metallic:  stoneMetal,
			},
		},
		{
			sub: g.roof,
			mat: scenemodel.Material{
				Name:      "mausoleum_roof",
				BaseColor: math3d.Vec4{X: float32(cfg.roofColor[0]), Y: float32(cfg.roofColor[1]), Z: float32(cfg.roofColor[2]), W: 1},
				Roughness: roofRough,
				Metallic:  roofMetal,
			},
		},
		{
			sub: g.metal,
			mat: scenemodel.Material{
				Name:      "mausoleum_metal",
				BaseColor: math3d.Vec4{X: float32(cfg.metalColor[0]), Y: float32(cfg.metalColor[1]), Z: float32(cfg.metalColor[2]), W: 1},
				Roughness: metalRough,
				Metallic:  metalMetal,
			},
		},
		{
			sub: g.accent,
			mat: scenemodel.Material{
				Name:      "mausoleum_accent",
				BaseColor: math3d.Vec4{X: float32(cfg.accentColor[0]), Y: float32(cfg.accentColor[1]), Z: float32(cfg.accentColor[2]), W: 1},
				Roughness: accentRough,
				Metallic:  accentMetal,
			},
		},
		{
			sub: g.glow,
			mat: scenemodel.Material{
				Name:      "mausoleum_glow",
				BaseColor: math3d.Vec4{X: float32(cfg.glowColor[0]), Y: float32(cfg.glowColor[1]), Z: float32(cfg.glowColor[2]), W: 1},
				Roughness: glowRough,
				Metallic:  0,
				Emissive: math3d.Vec3{
					X: float32(cfg.glowColor[0]) * glowStrength,
					Y: float32(cfg.glowColor[1]) * glowStrength,
					Z: float32(cfg.glowColor[2]) * glowStrength,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	for _, md := range matDefs {
		if len(md.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: md.sub.positions,
				Normals:   md.sub.normals,
				UVs:       md.sub.uvs,
				Indices:   md.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   md.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("mausoleum")
	if err := root.AddChild(node); err != nil {
		return nil, MeshMausoleumReport{}, fmt.Errorf("gen mesh mausoleum: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mausoleum": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "mausoleum",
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

	rep := MeshMausoleumReport{
		Preset:    cfg.preset,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Steps:     cfg.steps,
		Columns:   cfg.columns,
		DoorOpen:  cfg.doorOpen,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mmslCleanVec3(bMin),
		BoundsMax: mmslCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshMausoleumGLB generates a procedural mausoleum landmark and writes it atomically to outPath.
func WriteMeshMausoleumGLB(outPath string, opts MeshMausoleumOptions) (MeshMausoleumReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshMausoleumReport{}, errors.New("gen mesh mausoleum: output path is required")
	}

	built, rep, err := BuildMeshMausoleum(opts)
	if err != nil {
		return MeshMausoleumReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshMausoleumReport{}, fmt.Errorf("gen mesh mausoleum: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshMausoleumReport{}, fmt.Errorf("gen mesh mausoleum: mkdir: %w", err)
	}
	if err := mmslWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshMausoleumReport{}, fmt.Errorf("gen mesh mausoleum: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Low-level mesh builder primitives (prefix: mmsl)
// ---------------------------------------------------------------------------

type mmslVec3 struct {
	x, y, z float64
}

func mmslAdd(a, b mmslVec3) mmslVec3 { return mmslVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mmslSub(a, b mmslVec3) mmslVec3 { return mmslVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mmslScale(a mmslVec3, s float64) mmslVec3 { return mmslVec3{a.x * s, a.y * s, a.z * s} }

func mmslCross(a, b mmslVec3) mmslVec3 {
	return mmslVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mmslUnit(a mmslVec3) mmslVec3 {
	nx, ny, nz := mmslNormalize3(a.x, a.y, a.z)
	return mmslVec3{nx, ny, nz}
}

func mmslOrthoBasis(axis mmslVec3) (mmslVec3, mmslVec3, mmslVec3) {
	w := mmslUnit(axis)
	ref := mmslVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mmslVec3{1, 0, 0}
	}
	u := mmslUnit(mmslCross(ref, w))
	v := mmslUnit(mmslCross(w, u))
	return u, v, w
}

type mmslSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mmslSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mmslNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmslSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mmslSubmesh) AddFlatQuad(p0, p1, p2, p3 mmslVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mmslTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
	a := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, u0, v0)
	b := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, u1, v0)
	c := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, u1, v1)
	d := m.AddVertex(p3.x, p3.y, p3.z, nx, ny, nz, u0, v1)
	m.AddTri(a, b, c)
	m.AddTri(a, c, d)
}

func (m *mmslSubmesh) AddFlatTri(p0, p1, p2 mmslVec3, u0, v0, u1, v1, u2, v2 float64) {
	nx, ny, nz := mmslTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
	a := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, u0, v0)
	b := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, u1, v1)
	c := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, u2, v2)
	m.AddTri(a, b, c)
}

// mmslAddBox adds an axis-aligned box spanning [x0,x1] x [y0,y1] x [z0,z1] with outward normals and metric UVs.
func mmslAddBox(m *mmslSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0+1e-8 || y1 <= y0+1e-8 || z1 <= z0+1e-8 {
		return
	}
	wx, wy, wz := x1-x0, y1-y0, z1-z0
	// Front (+Z)
	m.AddFlatQuad(mmslVec3{x0, y0, z1}, mmslVec3{x1, y0, z1}, mmslVec3{x1, y1, z1}, mmslVec3{x0, y1, z1}, 0, 0, wx, wy)
	// Back (-Z)
	m.AddFlatQuad(mmslVec3{x1, y0, z0}, mmslVec3{x0, y0, z0}, mmslVec3{x0, y1, z0}, mmslVec3{x1, y1, z0}, 0, 0, wx, wy)
	// Right (+X)
	m.AddFlatQuad(mmslVec3{x1, y0, z1}, mmslVec3{x1, y0, z0}, mmslVec3{x1, y1, z0}, mmslVec3{x1, y1, z1}, 0, 0, wz, wy)
	// Left (-X)
	m.AddFlatQuad(mmslVec3{x0, y0, z0}, mmslVec3{x0, y0, z1}, mmslVec3{x0, y1, z1}, mmslVec3{x0, y1, z0}, 0, 0, wz, wy)
	// Top (+Y)
	m.AddFlatQuad(mmslVec3{x0, y1, z1}, mmslVec3{x1, y1, z1}, mmslVec3{x1, y1, z0}, mmslVec3{x0, y1, z0}, 0, 0, wx, wz)
	// Bottom (-Y)
	m.AddFlatQuad(mmslVec3{x0, y0, z0}, mmslVec3{x1, y0, z0}, mmslVec3{x1, y0, z1}, mmslVec3{x0, y0, z1}, 0, 0, wx, wz)
}

// mmslAddOrientedBox adds a box centered at center with half-extents (hx, hy, hz) rotated by yaw (Y), pitch (X), roll (Z).
func mmslAddOrientedBox(m *mmslSubmesh, center mmslVec3, hx, hy, hz, yaw, pitch, roll float64) {
	if hx <= 1e-8 || hy <= 1e-8 || hz <= 1e-8 {
		return
	}
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	cr, sr := math.Cos(roll), math.Sin(roll)

	// R = Ry(yaw) * Rx(pitch) * Rz(roll)
	rx := mmslVec3{
		x: cy*cr + sy*sp*sr,
		y: cp * sr,
		z: -sy*cr + cy*sp*sr,
	}
	ry := mmslVec3{
		x: -cy*sr + sy*sp*cr,
		y: cp * cr,
		z: sy*sr + cy*sp*cr,
	}
	rz := mmslVec3{
		x: sy * cp,
		y: -sp,
		z: cy * cp,
	}

	pt := func(sx, sy2, sz float64) mmslVec3 {
		return mmslAdd(center, mmslAdd(mmslAdd(mmslScale(rx, sx*hx), mmslScale(ry, sy2*hy)), mmslScale(rz, sz*hz)))
	}

	p000 := pt(-1, -1, -1)
	p100 := pt(1, -1, -1)
	p110 := pt(1, 1, -1)
	p010 := pt(-1, 1, -1)
	p001 := pt(-1, -1, 1)
	p101 := pt(1, -1, 1)
	p111 := pt(1, 1, 1)
	p011 := pt(-1, 1, 1)

	wx, wy, wz := 2*hx, 2*hy, 2*hz
	m.AddFlatQuad(p001, p101, p111, p011, 0, 0, wx, wy) // +Z
	m.AddFlatQuad(p100, p000, p010, p110, 0, 0, wx, wy) // -Z
	m.AddFlatQuad(p101, p100, p110, p111, 0, 0, wz, wy) // +X
	m.AddFlatQuad(p000, p001, p011, p010, 0, 0, wz, wy) // -X
	m.AddFlatQuad(p011, p111, p110, p010, 0, 0, wx, wz) // +Y
	m.AddFlatQuad(p000, p100, p101, p001, 0, 0, wx, wz) // -Y
}

// mmslAddBatteredBox adds a trapezoidal frustum box centered at (cx, cz) from y0 to y1,
// tapering from (w0, d0) at y0 to (w1, d1) at y1.
func mmslAddBatteredBox(m *mmslSubmesh, cx, cz, y0, y1, w0, d0, w1, d1 float64) {
	if y1 <= y0+1e-8 || w0 <= 1e-8 || d0 <= 1e-8 || w1 <= 1e-8 || d1 <= 1e-8 {
		return
	}
	hx0, hz0 := 0.5*w0, 0.5*d0
	hx1, hz1 := 0.5*w1, 0.5*d1

	b00 := mmslVec3{cx - hx0, y0, cz - hz0}
	b10 := mmslVec3{cx + hx0, y0, cz - hz0}
	b11 := mmslVec3{cx + hx0, y0, cz + hz0}
	b01 := mmslVec3{cx - hx0, y0, cz + hz0}

	t00 := mmslVec3{cx - hx1, y1, cz - hz1}
	t10 := mmslVec3{cx + hx1, y1, cz - hz1}
	t11 := mmslVec3{cx + hx1, y1, cz + hz1}
	t01 := mmslVec3{cx - hx1, y1, cz + hz1}

	h := y1 - y0
	m.AddFlatQuad(b01, b11, t11, t01, 0, 0, w0, h)  // +Z
	m.AddFlatQuad(b10, b00, t00, t10, 0, 0, w0, h)  // -Z
	m.AddFlatQuad(b11, b10, t10, t11, 0, 0, d0, h)  // +X
	m.AddFlatQuad(b00, b01, t01, t00, 0, 0, d0, h)  // -X
	m.AddFlatQuad(t01, t11, t10, t00, 0, 0, w1, d1) // +Y
	m.AddFlatQuad(b00, b10, b11, b01, 0, 0, w0, d0) // -Y
}

// mmslAddGablePrism adds a triangular prism along Z in [z0, z1] with base width [x0, x1] at yBase and ridge at yPeak.
func mmslAddGablePrism(m *mmslSubmesh, x0, x1, yBase, yPeak, z0, z1 float64) {
	if x1 <= x0+1e-8 || yPeak <= yBase+1e-8 || z1 <= z0+1e-8 {
		return
	}
	xm := 0.5 * (x0 + x1)
	dz := z1 - z0
	dx := x1 - x0
	dy := yPeak - yBase
	slope := math.Hypot(0.5*dx, dy)

	fL := mmslVec3{x0, yBase, z1}
	fR := mmslVec3{x1, yBase, z1}
	fT := mmslVec3{xm, yPeak, z1}
	bL := mmslVec3{x0, yBase, z0}
	bR := mmslVec3{x1, yBase, z0}
	bT := mmslVec3{xm, yPeak, z0}

	// Front (+Z) and back (-Z) gable triangles
	m.AddFlatTri(fL, fR, fT, 0, 0, dx, 0, 0.5*dx, dy)
	m.AddFlatTri(bR, bL, bT, 0, 0, dx, 0, 0.5*dx, dy)
	// Right slope
	m.AddFlatQuad(fR, bR, bT, fT, 0, 0, dz, slope)
	// Left slope
	m.AddFlatQuad(bL, fL, fT, bT, 0, 0, dz, slope)
	// Bottom
	m.AddFlatQuad(bL, bR, fR, fL, 0, 0, dx, dz)
}

type mmslProfilePt struct {
	y      float64
	r      float64
	fluted bool
}

// mmslAddLatheAt revolves a vertical profile around (cx, cz) with optional fluting and clean UVs.
func mmslAddLatheAt(m *mmslSubmesh, cx, cz float64, pts []mmslProfilePt, segments, fluteCount int, fluteAmp float64, capBottom, capTop bool) {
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

	evalR := func(pt mmslProfilePt, theta float64) float64 {
		r := pt.r
		if pt.fluted && fluteCount > 0 && fluteAmp != 0 {
			r += fluteAmp * math.Cos(float64(fluteCount)*theta)
		}
		if r < 0 {
			r = 0
		}
		return r
	}

	for i := 0; i < len(pts)-1; i++ {
		p0, p1 := pts[i], pts[i+1]
		dy, dr := p1.y-p0.y, p1.r-p0.r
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

			r00 := evalR(p0, t0)
			r01 := evalR(p0, t1)
			r10 := evalR(p1, t0)
			r11 := evalR(p1, t1)

			n0x, n0y, n0z := nr*c0, ny, nr*s0
			n1x, n1y, n1z := nr*c1, ny, nr*s1
			if (p0.fluted || p1.fluted) && fluteCount > 0 && fluteAmp != 0 {
				d0 := -float64(fluteCount) * fluteAmp * math.Sin(float64(fluteCount)*t0)
				d1 := -float64(fluteCount) * fluteAmp * math.Sin(float64(fluteCount)*t1)
				if r00 > 1e-6 {
					tang := d0 / r00
					n0x, n0y, n0z = mmslNormalize3(nr*c0+tang*s0, ny, nr*s0-tang*c0)
				}
				if r01 > 1e-6 {
					tang := d1 / r01
					n1x, n1y, n1z = mmslNormalize3(nr*c1+tang*s1, ny, nr*s1-tang*c1)
				}
			}

			va := m.AddVertex(cx+r00*c0, p0.y, cz+r00*s0, n0x, n0y, n0z, u0, vCoords[i])
			vb := m.AddVertex(cx+r01*c1, p0.y, cz+r01*s1, n1x, n1y, n1z, u1, vCoords[i])
			vc := m.AddVertex(cx+r11*c1, p1.y, cz+r11*s1, n1x, n1y, n1z, u1, vCoords[i+1])
			vd := m.AddVertex(cx+r10*c0, p1.y, cz+r10*s0, n0x, n0y, n0z, u0, vCoords[i+1])

			if r00 > 1e-8 || r01 > 1e-8 {
				m.AddTri(va, vd, vc)
			}
			if r10 > 1e-8 || r11 > 1e-8 {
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
			r := evalR(pts[0], t)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+r*c, y0, cz+r*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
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
			r := evalR(last, t)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+r*c, y1, cz+r*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

// mmslAddCylinderOriented adds a frustum/prism from p0 to p1 with outward normals and UVs.
func mmslAddCylinderOriented(m *mmslSubmesh, p0, p1 mmslVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mmslSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mmslOrthoBasis(axis)
	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mmslVec3, rad, angle float64) mmslVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mmslAdd(base, mmslAdd(mmslScale(uAxis, rad*c), mmslScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mmslVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mmslAdd(mmslScale(uAxis, c), mmslScale(vAxis, s))
		return mmslUnit(mmslAdd(mmslScale(radDir, nr), mmslScale(wAxis, nw)))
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
		nStart := mmslScale(wAxis, -1)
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

// ---------------------------------------------------------------------------
// Shared architectural sub-assemblies
// ---------------------------------------------------------------------------

// mmslAddSteppedPlinth builds a rectangular stepped plinth grounded at Y = 0 up to plinthH.
// Returns the top platform extents (topW, topD).
func mmslAddSteppedPlinth(stone, accent *mmslSubmesh, W, D, plinthH float64, steps int) (float64, float64) {
	stepH := plinthH / float64(steps)
	insetPerStep := math.Min(W, D) * 0.036
	topW, topD := W, D
	for i := 0; i < steps; i++ {
		y0 := float64(i) * stepH
		y1 := y0 + stepH
		w := W - 2.0*insetPerStep*float64(i)
		d := D - 2.0*insetPerStep*float64(i)
		target := accent
		if i == steps-1 {
			target = stone
		}
		mmslAddBox(target, -0.5*w, y0, -0.5*d, 0.5*w, y1, 0.5*d)
		topW, topD = w, d
	}
	return topW, topD
}

// mmslAddFlutedColumn builds a classical fluted column with plinth, torus base, fluted shaft, and capital.
func mmslAddFlutedColumn(m *mmslSubmesh, cx, cz, y0, y1, radius float64, segments int) {
	h := y1 - y0
	if h <= 1e-6 || radius <= 1e-6 {
		return
	}
	plinthH := h * 0.055
	abacusH := h * 0.055
	plinthW := radius * 2.55

	// Square plinth & abacus
	mmslAddBox(m, cx-0.5*plinthW, y0, cz-0.5*plinthW, cx+0.5*plinthW, y0+plinthH, cz+0.5*plinthW)
	mmslAddBox(m, cx-0.5*plinthW, y1-abacusH, cz-0.5*plinthW, cx+0.5*plinthW, y1, cz+0.5*plinthW)

	colSegs := segments
	if colSegs < 12 {
		colSegs = 12
	}
	fluteCount := 12
	if colSegs < 16 {
		fluteCount = 8
	}

	profile := []mmslProfilePt{
		{y: y0 + plinthH, r: radius * 1.24},
		{y: y0 + plinthH + h*0.030, r: radius * 1.28},
		{y: y0 + plinthH + h*0.055, r: radius * 1.12},
		{y: y0 + plinthH + h*0.080, r: radius * 1.02, fluted: true},
		{y: y0 + h*0.48, r: radius * 0.96, fluted: true},
		{y: y1 - abacusH - h*0.095, r: radius * 0.88, fluted: true},
		{y: y1 - abacusH - h*0.075, r: radius * 0.94},
		{y: y1 - abacusH - h*0.045, r: radius * 1.06},
		{y: y1 - abacusH, r: radius * 1.24},
	}
	mmslAddLatheAt(m, cx, cz, profile, colSegs, fluteCount, radius*0.045, true, true)
}

// mmslAddUrn builds a carved classical memorial urn / acroterion at (cx, cz) from y0 to y1.
func mmslAddUrn(m *mmslSubmesh, cx, cz, y0, y1, radius float64, segments int) {
	h := y1 - y0
	if h <= 1e-6 || radius <= 1e-6 {
		return
	}
	profile := []mmslProfilePt{
		{y: y0, r: radius * 0.72},
		{y: y0 + h*0.10, r: radius * 0.68},
		{y: y0 + h*0.20, r: radius * 0.34},
		{y: y0 + h*0.32, r: radius * 0.44},
		{y: y0 + h*0.52, r: radius * 1.00},
		{y: y0 + h*0.68, r: radius * 0.92},
		{y: y0 + h*0.80, r: radius * 0.56},
		{y: y0 + h*0.88, r: radius * 0.70},
		{y: y0 + h*0.94, r: radius * 0.32},
		{y: y1, r: radius * 0.06},
	}
	mmslAddLatheAt(m, cx, cz, profile, segments, 0, 0, true, true)
}

// mmslAddSarcophagus builds an interior stone sarcophagus with stepped base and pitched lid.
func mmslAddSarcophagus(stone, accent *mmslSubmesh, cx, cz, floorY, w, d, h, lidShiftX, lidYaw float64) {
	baseH := h * 0.18
	bodyH := h * 0.56
	lidH := h * 0.26

	// Stepped bier
	mmslAddBox(accent, cx-0.56*w, floorY, cz-0.55*d, cx+0.56*w, floorY+baseH, cz+0.55*d)
	// Main stone chest
	mmslAddBox(stone, cx-0.48*w, floorY+baseH, cz-0.48*d, cx+0.48*w, floorY+baseH+bodyH, cz+0.48*d)
	// Carved accent relief bands
	mmslAddBox(accent, cx-0.50*w, floorY+baseH+bodyH*0.84, cz-0.50*d, cx+0.50*w, floorY+baseH+bodyH, cz+0.50*d)
	// Lid (optionally displaced/rotated for ruined preset)
	if math.Abs(lidShiftX) < 1e-6 && math.Abs(lidYaw) < 1e-6 {
		mmslAddBox(accent, cx-0.52*w, floorY+baseH+bodyH, cz-0.51*d, cx+0.52*w, floorY+baseH+bodyH+lidH*0.42, cz+0.51*d)
		mmslAddGablePrism(stone, cx-0.50*w, cx+0.50*w, floorY+baseH+bodyH+lidH*0.42, floorY+h, cz-0.49*d, cz+0.49*d)
	} else {
		lidCenter := mmslVec3{cx + lidShiftX, floorY + baseH + bodyH + 0.5*lidH, cz}
		mmslAddOrientedBox(stone, lidCenter, 0.52*w, 0.5*lidH, 0.50*d, lidYaw, 0, 0.04)
	}
}

// mmslAddChamberWithDoorway builds a hollow stone crypt chamber with a front doorway opening on +Z.
func mmslAddChamberWithDoorway(stone *mmslSubmesh, x0, x1, y0, y1, z0, z1, wallT, doorW, doorH float64) {
	// Back wall (-Z)
	mmslAddBox(stone, x0, y0, z0, x1, y1, z0+wallT)
	// Left wall (-X)
	mmslAddBox(stone, x0, y0, z0+wallT, x0+wallT, y1, z1)
	// Right wall (+X)
	mmslAddBox(stone, x1-wallT, y0, z0+wallT, x1, y1, z1)
	// Front wall flanking the doorway (+Z)
	halfDoor := 0.5 * doorW
	if -halfDoor > x0+wallT {
		mmslAddBox(stone, x0+wallT, y0, z1-wallT, -halfDoor, y1, z1)
	}
	if halfDoor < x1-wallT {
		mmslAddBox(stone, halfDoor, y0, z1-wallT, x1-wallT, y1, z1)
	}
	// Front lintel above doorway
	if y0+doorH < y1 {
		mmslAddBox(stone, -halfDoor, y0+doorH, z1-wallT, halfDoor, y1, z1)
	}
	// Interior floor slab & ceiling slab
	mmslAddBox(stone, x0+wallT, y0, z0+wallT, x1-wallT, y0+0.08, z1-wallT)
	mmslAddBox(stone, x0, y1-wallT*0.6, z0, x1, y1, z1)
}

// mmslAddDoubleDoors adds hinged bronze or wrought-iron double crypt doors at zFront.
func mmslAddDoubleDoors(metal, accent *mmslSubmesh, doorW, doorH, floorY, zFront, doorOpen float64, barred bool, leftExtraYaw, rightExtraYaw float64) {
	leafW := 0.5*doorW - 0.015
	leafT := 0.09
	maxAngle := 1.28 // ~73 degrees inward swing
	leftAngle := doorOpen*maxAngle + leftExtraYaw
	rightAngle := -(doorOpen*maxAngle + rightExtraYaw)

	buildLeaf := func(hingeX, dirX, angle float64) {
		ca, sa := math.Cos(angle), math.Sin(angle)
		// Local vector along door leaf from hinge toward center is (dirX*ca, 0, -dirX*sa)
		leafPos := func(uAlong, vY, wNorm float64) mmslVec3 {
			return mmslVec3{
				x: hingeX + dirX*uAlong*ca + wNorm*sa,
				y: floorY + vY,
				z: zFront - dirX*uAlong*sa + wNorm*ca,
			}
		}

		if barred {
			// Wrought-iron gate frame + vertical bars + crossbars
			frameBar := 0.06
			// Outer vertical stiles
			mmslAddOrientedBox(metal, leafPos(frameBar*0.5, 0.5*doorH, 0), frameBar*0.5, 0.5*doorH, leafT*0.5, angle, 0, 0)
			mmslAddOrientedBox(metal, leafPos(leafW-frameBar*0.5, 0.5*doorH, 0), frameBar*0.5, 0.5*doorH, leafT*0.5, angle, 0, 0)
			// Horizontal rails (bottom, middle, top)
			for _, ry := range []float64{0.08 * doorH, 0.48 * doorH, 0.94 * doorH} {
				mmslAddOrientedBox(metal, leafPos(0.5*leafW, ry, 0), 0.5*leafW, 0.045, leafT*0.55, angle, 0, 0)
			}
			// Vertical spear bars
			barCount := 4
			for i := 1; i <= barCount; i++ {
				u := leafW * float64(i) / float64(barCount+1)
				p0 := leafPos(u, 0.08*doorH, 0)
				p1 := leafPos(u, 0.94*doorH, 0)
				mmslAddCylinderOriented(metal, p0, p1, 0.022, 0.022, 6, 0, true, true, true)
				// Spear finial tip
				mmslAddCylinderOriented(accent, leafPos(u, 0.94*doorH, 0), leafPos(u, 1.01*doorH, 0), 0.032, 0.004, 4, 0, true, true, true)
			}
		} else {
			// Heavy paneled bronze door leaf
			mmslAddOrientedBox(metal, leafPos(0.5*leafW, 0.5*doorH, 0), 0.5*leafW, 0.5*doorH, leafT*0.5, angle, 0, 0)
			// Raised decorative panels on front face
			for _, py := range []float64{0.27 * doorH, 0.71 * doorH} {
				mmslAddOrientedBox(accent, leafPos(0.5*leafW, py, leafT*0.58), 0.34*leafW, 0.16*doorH, 0.022, angle, 0, 0)
			}
			// Pull ring / handle boss
			boss := leafPos(0.82*leafW, 0.46*doorH, leafT*0.72)
			mmslAddOrientedBox(accent, boss, 0.055, 0.055, 0.035, angle, 0, 0)
		}
	}

	buildLeaf(-0.5*doorW, 1.0, leftAngle)
	buildLeaf(0.5*doorW, -1.0, rightAngle)
}

// ---------------------------------------------------------------------------
// Preset 1: Classical Neoclassical Marble Columned Mausoleum
// ---------------------------------------------------------------------------

func mmslBuildClassical(cfg mmslNormalizedOpts, rng *mmslRNG, g *mmslGroups) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	plinthH := H * 0.14
	colTopY := H * 0.67
	entabH := H * 0.10
	pedBaseY := colTopY + entabH
	pedPeakY := H * 0.92
	urnTopY := H // Exact top at Y = H

	// 1. Stepped granite plinth grounded at Y = 0
	topW, topD := mmslAddSteppedPlinth(g.stone, g.accent, W, D, plinthH, cfg.steps)

	// 2. Portico & cella layout
	porticoD := topD * 0.28
	cellaZ0 := -0.5 * topD
	cellaZ1 := 0.5*topD - porticoD
	cellaW := topW * 0.84
	wallT := math.Max(0.28, topW*0.075)
	doorW := math.Min(cellaW*0.44, 1.85)
	doorH := (colTopY - plinthH) * 0.80

	// Hollow cella with recessed doorway
	mmslAddChamberWithDoorway(g.stone, -0.5*cellaW, 0.5*cellaW, plinthH, colTopY, cellaZ0, cellaZ1, wallT, doorW, doorH)

	// Carved doorway surround jambs and lintel
	frameT := 0.14
	mmslAddBox(g.accent, -0.5*doorW-frameT, plinthH, cellaZ1-0.06, -0.5*doorW, plinthH+doorH+frameT, cellaZ1+0.09)
	mmslAddBox(g.accent, 0.5*doorW, plinthH, cellaZ1-0.06, 0.5*doorW+frameT, plinthH+doorH+frameT, cellaZ1+0.09)
	mmslAddBox(g.accent, -0.5*doorW-frameT*1.4, plinthH+doorH, cellaZ1-0.06, 0.5*doorW+frameT*1.4, plinthH+doorH+frameT*1.3, cellaZ1+0.13)

	// Corner pilasters on cella exterior
	pilW := wallT * 0.85
	for _, sx := range []float64{-1, 1} {
		px := sx * (0.5*cellaW - 0.35*pilW)
		for _, pz := range []float64{cellaZ0 + 0.35*pilW, 0.5 * (cellaZ0 + cellaZ1), cellaZ1 - 0.35*pilW} {
			mmslAddBox(g.stone, px-0.5*pilW, plinthH, pz-0.5*pilW, px+0.5*pilW, colTopY, pz+0.5*pilW)
		}
	}

	// 3. Fluted marble portico columns across front edge
	colZ := 0.5*topD - topW*0.075
	colSpan := topW * 0.82
	colR := math.Min(topW*0.052, colSpan/(float64(cfg.columns)*2.9))
	if colR < 0.11 {
		colR = 0.11
	}
	for i := 0; i < cfg.columns; i++ {
		t := 0.5
		if cfg.columns > 1 {
			t = float64(i) / float64(cfg.columns-1)
		}
		cx := -0.5*colSpan + t*colSpan
		// Slight deterministic seed variation in flute/plinth micro-alignment
		_ = rng.Float64()
		mmslAddFlutedColumn(g.stone, cx, colZ, plinthH, colTopY, colR, cfg.segments)
	}

	// 4. Entablature (architrave + frieze + overhanging cornice)
	entabW := topW * 0.94
	entabD := topD * 0.96
	mmslAddBox(g.stone, -0.5*entabW, colTopY, -0.5*entabD, 0.5*entabW, colTopY+entabH*0.55, 0.5*entabD)
	mmslAddBox(g.accent, -0.5*entabW*1.02, colTopY+entabH*0.55, -0.5*entabD*1.01, 0.5*entabW*1.02, colTopY+entabH*0.76, 0.5*entabD*1.01)
	mmslAddBox(g.stone, -0.5*entabW*1.07, colTopY+entabH*0.76, -0.5*entabD*1.04, 0.5*entabW*1.07, pedBaseY, 0.5*entabD*1.04)

	// 5. Triangular gable pediment & pitched roof slabs
	pedW := entabW * 1.04
	pedD := entabD * 1.02
	mmslAddGablePrism(g.stone, -0.5*pedW, 0.5*pedW, pedBaseY, pedPeakY, -0.5*pedD, 0.5*pedD)

	// Overhanging roof slopes on top of pediment
	slopeDx := 0.5 * pedW * 1.06
	slopeDy := pedPeakY - pedBaseY
	slopeLen := math.Hypot(slopeDx, slopeDy)
	slopeAngle := math.Atan2(slopeDy, slopeDx)
	roofThick := 0.14
	for _, side := range []float64{-1, 1} {
		cx := side * 0.5 * slopeDx
		cy := pedBaseY + 0.5*slopeDy + roofThick*0.6
		roll := -side * slopeAngle
		mmslAddOrientedBox(g.roof, mmslVec3{cx, cy, 0}, 0.5*slopeLen, 0.5*roofThick, 0.5*pedD*1.04, 0, 0, roll)
	}

	// 6. Carved roof acroteria urns (apex reaches exact Y = H)
	urnR := math.Min(topW*0.048, 0.24)
	urnPedH := (urnTopY - pedPeakY) * 0.24
	// Front & rear apex acroteria
	for _, uz := range []float64{0.5*pedD - 0.18, -0.5*pedD + 0.18} {
		mmslAddBox(g.stone, -urnR*0.85, pedPeakY-0.05, uz-urnR*0.85, urnR*0.85, pedPeakY+urnPedH, uz+urnR*0.85)
		mmslAddUrn(g.accent, 0, uz, pedPeakY+urnPedH, urnTopY, urnR, cfg.segments)
	}
	// Corner acroteria urns
	cornerUrnH := (urnTopY - pedPeakY) * 0.85
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			ux := sx * (0.5*pedW - 0.12)
			uz := sz * (0.5*pedD - 0.14)
			mmslAddUrn(g.accent, ux, uz, pedBaseY, pedBaseY+cornerUrnH, urnR*0.78, cfg.segments)
		}
	}

	// 7. Heavy bronze double crypt doors
	mmslAddDoubleDoors(g.metal, g.accent, doorW, doorH, plinthH, cellaZ1-0.04, cfg.doorOpen, false, 0, 0)

	// 8. Interior stone sarcophagus & warm memorial glow
	sarcZ := 0.5*(cellaZ0+cellaZ1) - 0.15
	sarcW := math.Min(cellaW*0.36, 1.35)
	sarcD := math.Min((cellaZ1-cellaZ0)*0.54, 2.35)
	sarcH := (colTopY - plinthH) * 0.36
	mmslAddSarcophagus(g.stone, g.accent, 0, sarcZ, plinthH+0.08, sarcW, sarcD, sarcH, 0, 0)

	// Warm interior memorial sconce / transom glow
	glowY := plinthH + doorH + frameT*0.45
	mmslAddBox(g.glow, -0.32*doorW, glowY, cellaZ1+0.02, 0.32*doorW, glowY+0.12, cellaZ1+0.08)
	// Interior sanctuary brazier glow behind sarcophagus
	mmslAddBox(g.glow, -0.30*sarcW, plinthH+0.12, cellaZ0+wallT+0.12, 0.30*sarcW, plinthH+0.42, cellaZ0+wallT+0.36)
}

// ---------------------------------------------------------------------------
// Preset 2: Gothic Pointed-Arch Crypt Tomb
// ---------------------------------------------------------------------------

func mmslAddPointedArchExtrusion(m *mmslSubmesh, cx, ySpring, z0, z1, innerHalfW, thickness, archH float64, segs int) {
	halfSegs := segs / 2
	if halfSegs < 4 {
		halfSegs = 4
	}
	for _, side := range []float64{-1, 1} {
		for i := 0; i < halfSegs; i++ {
			t0 := float64(i) / float64(halfSegs)
			t1 := float64(i+1) / float64(halfSegs)
			// Pointed lancet curve: x tapers from innerHalfW to 0 as sin/cos blend
			evalInner := func(t float64) (float64, float64) {
				ang := t * (math.Pi * 0.5)
				x := side * innerHalfW * math.Cos(ang)
				y := ySpring + archH*math.Sin(ang)
				return cx + x, y
			}
			evalOuter := func(t float64) (float64, float64) {
				ang := t * (math.Pi * 0.5)
				x := side * (innerHalfW + thickness) * math.Cos(ang)
				y := ySpring + (archH+thickness)*math.Sin(ang)
				return cx + x, y
			}
			ix0, iy0 := evalInner(t0)
			ix1, iy1 := evalInner(t1)
			ox0, oy0 := evalOuter(t0)
			ox1, oy1 := evalOuter(t1)

			if side > 0 {
				// Front (+Z)
				m.AddFlatQuad(mmslVec3{ix0, iy0, z1}, mmslVec3{ox0, oy0, z1}, mmslVec3{ox1, oy1, z1}, mmslVec3{ix1, iy1, z1}, 0, t0, 1, t1)
				// Back (-Z)
				m.AddFlatQuad(mmslVec3{ox0, oy0, z0}, mmslVec3{ix0, iy0, z0}, mmslVec3{ix1, iy1, z0}, mmslVec3{ox1, oy1, z0}, 0, t0, 1, t1)
				// Outer extrados
				m.AddFlatQuad(mmslVec3{ox0, oy0, z1}, mmslVec3{ox0, oy0, z0}, mmslVec3{ox1, oy1, z0}, mmslVec3{ox1, oy1, z1}, 0, t0, 1, t1)
				// Inner intrados
				m.AddFlatQuad(mmslVec3{ix0, iy0, z0}, mmslVec3{ix0, iy0, z1}, mmslVec3{ix1, iy1, z1}, mmslVec3{ix1, iy1, z0}, 0, t0, 1, t1)
			} else {
				// Front (+Z)
				m.AddFlatQuad(mmslVec3{ox0, oy0, z1}, mmslVec3{ix0, iy0, z1}, mmslVec3{ix1, iy1, z1}, mmslVec3{ox1, oy1, z1}, 0, t0, 1, t1)
				// Back (-Z)
				m.AddFlatQuad(mmslVec3{ix0, iy0, z0}, mmslVec3{ox0, oy0, z0}, mmslVec3{ox1, oy1, z0}, mmslVec3{ix1, iy1, z0}, 0, t0, 1, t1)
				// Outer extrados
				m.AddFlatQuad(mmslVec3{ox0, oy0, z0}, mmslVec3{ox0, oy0, z1}, mmslVec3{ox1, oy1, z1}, mmslVec3{ox1, oy1, z0}, 0, t0, 1, t1)
				// Inner intrados
				m.AddFlatQuad(mmslVec3{ix0, iy0, z1}, mmslVec3{ix0, iy0, z0}, mmslVec3{ix1, iy1, z0}, mmslVec3{ix1, iy1, z1}, 0, t0, 1, t1)
			}
		}
	}
}

func mmslBuildGothic(cfg mmslNormalizedOpts, rng *mmslRNG, g *mmslGroups) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	plinthH := H * 0.11
	eaveY := H * 0.58
	ridgeY := H * 0.94
	crestTopY := H

	topW, topD := mmslAddSteppedPlinth(g.stone, g.accent, W, D, plinthH, cfg.steps)

	bodyW := topW * 0.78
	bodyD := topD * 0.86
	wallT := math.Max(0.30, bodyW*0.09)
	doorW := math.Min(bodyW*0.46, 1.75)
	doorH := (eaveY - plinthH) * 0.76

	// 1. Tall stone crypt chamber with front portal opening
	mmslAddChamberWithDoorway(g.stone, -0.5*bodyW, 0.5*bodyW, plinthH, eaveY, -0.5*bodyD, 0.5*bodyD, wallT, doorW, doorH)

	// 2. Stepped Gothic corner buttresses & soaring corner pinnacles
	butW := bodyW * 0.13
	pinnacleBaseY := eaveY + (ridgeY-eaveY)*0.12
	pinnacleTopY := H * 0.98
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * (0.5*bodyW + 0.35*butW)
			bz := sz * (0.5*bodyD + 0.25*butW)
			// Lower thick buttress stage
			mmslAddBox(g.stone, bx-0.65*butW, plinthH, bz-0.65*butW, bx+0.65*butW, plinthH+(eaveY-plinthH)*0.48, bz+0.65*butW)
			// Upper recessed buttress stage
			mmslAddBox(g.stone, bx-0.48*butW, plinthH+(eaveY-plinthH)*0.48, bz-0.48*butW, bx+0.48*butW, pinnacleBaseY, bz+0.48*butW)
			// Pinnacle collar & pointed spire
			mmslAddBox(g.accent, bx-0.54*butW, pinnacleBaseY-0.12, bz-0.54*butW, bx+0.54*butW, pinnacleBaseY+0.06, bz+0.54*butW)
			mmslAddCylinderOriented(g.stone,
				mmslVec3{bx, pinnacleBaseY + 0.06, bz},
				mmslVec3{bx, pinnacleTopY, bz},
				0.42*butW, 0.02, 4, math.Pi*0.25, true, true, true)
			// Gargoyle-style corbel projecting outward from eave corner
			corbelY := eaveY - 0.18
			corbelLen := butW * 1.45
			mmslAddOrientedBox(g.accent, mmslVec3{bx + sx*corbelLen*0.45, corbelY, bz}, 0.5*corbelLen, 0.11, 0.12, 0, 0, sx*0.18)
		}
	}

	// Side wall intermediate buttresses + lancet niches based on columns count
	sideBays := cfg.columns / 2
	if sideBays < 1 {
		sideBays = 1
	}
	for i := 1; i <= sideBays; i++ {
		t := float64(i) / float64(sideBays+1)
		bz := -0.5*bodyD + t*bodyD
		for _, sx := range []float64{-1, 1} {
			bx := sx * (0.5*bodyW + 0.22*butW)
			mmslAddBox(g.stone, bx-0.36*butW, plinthH, bz-0.32*butW, bx+0.36*butW, eaveY*0.96, bz+0.32*butW)
			// Side gargoyle corbel
			mmslAddOrientedBox(g.accent, mmslVec3{bx + sx*butW*0.55, eaveY - 0.15, bz}, 0.45*butW, 0.09, 0.10, 0, 0, sx*0.14)
		}
		// Glowing narrow side stained-glass lancet between buttresses
		if i == 1 {
			winZ := -0.5*bodyD + 0.5*bodyD/float64(sideBays+1)
			winY0 := plinthH + (eaveY-plinthH)*0.36
			winY1 := plinthH + (eaveY-plinthH)*0.78
			for _, sx := range []float64{-1, 1} {
				wx := sx * (0.5*bodyW + 0.02)
				mmslAddBox(g.glow, wx-0.02, winY0, winZ-0.14, wx+0.02, winY1, winZ+0.14)
				mmslAddBox(g.metal, wx-0.03, winY0, winZ-0.02, wx+0.03, winY1, winZ+0.02)
			}
		}
	}

	// 3. Steep Gothic stone gable & pitched slate roof
	mmslAddGablePrism(g.stone, -0.5*bodyW, 0.5*bodyW, eaveY, ridgeY, -0.5*bodyD, 0.5*bodyD)

	slopeDx := 0.5*bodyW + 0.22
	slopeDy := ridgeY - eaveY
	slopeLen := math.Hypot(slopeDx, slopeDy)
	slopeAngle := math.Atan2(slopeDy, slopeDx)
	roofT := 0.14
	for _, side := range []float64{-1, 1} {
		cx := side * 0.5 * slopeDx
		cy := eaveY + 0.5*slopeDy + roofT*0.55
		mmslAddOrientedBox(g.roof, mmslVec3{cx, cy, 0}, 0.5*slopeLen, 0.5*roofT, 0.5*bodyD*1.04, 0, 0, -side*slopeAngle)
	}
	// Wrought-iron ridge cresting & front gothic cross reaching exact Y = H
	mmslAddBox(g.metal, -0.05, ridgeY, -0.5*bodyD, 0.05, ridgeY+0.14, 0.5*bodyD)
	finialZ := 0.5*bodyD - 0.08
	mmslAddBox(g.metal, -0.04, ridgeY, finialZ-0.04, 0.04, crestTopY, finialZ+0.04)
	mmslAddBox(g.metal, -0.22, ridgeY+(crestTopY-ridgeY)*0.55, finialZ-0.035, 0.22, ridgeY+(crestTopY-ridgeY)*0.68, finialZ+0.035)

	// 4. Nested pointed-arch entrance portal (+Z)
	archSpringY := plinthH + doorH*0.64
	archH := doorH * 0.42
	portalZ0 := 0.5*bodyD - 0.05
	portalZ1 := 0.5*bodyD + 0.34
	mmslAddPointedArchExtrusion(g.stone, 0, archSpringY, portalZ0, portalZ1, 0.5*doorW, 0.24, archH, cfg.segments)
	mmslAddPointedArchExtrusion(g.accent, 0, archSpringY, portalZ0+0.08, portalZ1+0.12, 0.5*doorW+0.18, 0.14, archH+0.16, cfg.segments)
	// Portal side colonnettes
	for _, sx := range []float64{-1, 1} {
		mmslAddCylinderOriented(g.accent,
			mmslVec3{sx * (0.5*doorW + 0.12), plinthH, portalZ1 - 0.10},
			mmslVec3{sx * (0.5*doorW + 0.12), archSpringY, portalZ1 - 0.10},
			0.09, 0.085, 8, 0, false, true, true)
	}

	// 5. Glowing stained-glass lancet window in the upper front gable
	lancetBaseY := eaveY + 0.10
	lancetH := (ridgeY - eaveY) * 0.54
	lancetW := bodyW * 0.22
	lancetZ := 0.5*bodyD + 0.03
	mmslAddBox(g.glow, -0.5*lancetW, lancetBaseY, lancetZ-0.03, 0.5*lancetW, lancetBaseY+lancetH*0.62, lancetZ+0.03)
	mmslAddGablePrism(g.glow, -0.5*lancetW, 0.5*lancetW, lancetBaseY+lancetH*0.62, lancetBaseY+lancetH, lancetZ-0.03, lancetZ+0.03)
	// Tracery frame & mullion cross
	mmslAddPointedArchExtrusion(g.metal, 0, lancetBaseY+lancetH*0.56, lancetZ-0.04, lancetZ+0.06, 0.5*lancetW, 0.08, lancetH*0.44, cfg.segments)
	mmslAddBox(g.metal, -0.025, lancetBaseY, lancetZ-0.02, 0.025, lancetBaseY+lancetH, lancetZ+0.06)
	mmslAddBox(g.metal, -0.5*lancetW, lancetBaseY+lancetH*0.45, lancetZ-0.02, 0.5*lancetW, lancetBaseY+lancetH*0.50, lancetZ+0.06)

	// 6. Wrought-iron barred portal gate
	_ = rng.Float64()
	mmslAddDoubleDoors(g.metal, g.accent, doorW, doorH*0.92, plinthH, 0.5*bodyD-0.04, cfg.doorOpen, true, 0, 0)

	// 7. Interior gothic stone sarcophagus
	mmslAddSarcophagus(g.stone, g.accent, 0, -0.08*bodyD, plinthH+0.08, bodyW*0.36, bodyD*0.46, (eaveY-plinthH)*0.34, 0, 0)
}

// ---------------------------------------------------------------------------
// Preset 3: Egyptian Stepped Sandstone Tomb Pavilion
// ---------------------------------------------------------------------------

func mmslAddLotusColumn(stone, accent *mmslSubmesh, cx, cz, y0, y1, radius float64, segments int) {
	h := y1 - y0
	if h <= 1e-6 || radius <= 1e-6 {
		return
	}
	colSegs := segments
	if colSegs < 12 {
		colSegs = 12
	}
	profile := []mmslProfilePt{
		{y: y0, r: radius * 1.42},
		{y: y0 + h*0.06, r: radius * 1.38},
		{y: y0 + h*0.10, r: radius * 1.10},
		{y: y0 + h*0.14, r: radius * 1.04, fluted: true},
		{y: y0 + h*0.55, r: radius * 0.96, fluted: true},
		{y: y0 + h*0.76, r: radius * 0.86, fluted: true},
		// Necking & bulbous lotus bud capital
		{y: y0 + h*0.80, r: radius * 0.88},
		{y: y0 + h*0.88, r: radius * 1.30, fluted: true},
		{y: y0 + h*0.95, r: radius * 1.08},
		{y: y1, r: radius * 1.05},
	}
	mmslAddLatheAt(stone, cx, cz, profile, colSegs, 8, radius*0.055, true, true)
	// Gilded necking band
	bandProfile := []mmslProfilePt{
		{y: y0 + h*0.76, r: radius * 0.94},
		{y: y0 + h*0.81, r: radius * 0.94},
	}
	mmslAddLatheAt(accent, cx, cz, bandProfile, colSegs, 0, 0, true, true)
	// Square abacus block
	abW := radius * 2.15
	mmslAddBox(stone, cx-0.5*abW, y1-h*0.045, cz-0.5*abW, cx+0.5*abW, y1, cz+0.5*abW)
}

func mmslBuildEgyptian(cfg mmslNormalizedOpts, rng *mmslRNG, g *mmslGroups) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	plinthH := H * 0.16
	mastabaTopY := H * 0.80
	corniceTopY := H * 0.94
	parapetTopY := H // Exact Y = H

	// 1. Broad stepped desert limestone terrace
	topW, topD := mmslAddSteppedPlinth(g.stone, g.roof, W, D, plinthH, cfg.steps)

	// 2. Battered mastaba-mausoleum main block (recessed behind front portico)
	porticoD := topD * 0.24
	bodyZ0 := -0.5 * topD * 0.94
	bodyZ1 := 0.5*topD*0.94 - porticoD
	bodyD := bodyZ1 - bodyZ0
	bodyCz := 0.5 * (bodyZ0 + bodyZ1)
	bodyW0 := topW * 0.90
	bodyW1 := bodyW0 * 0.84
	bodyD1 := bodyD * 0.88

	// Hollow-looking recessed sanctuary: build left, right, back battered wings around doorway
	doorW := math.Min(bodyW1*0.38, 1.80)
	doorH := (mastabaTopY - plinthH) * 0.68
	// Solid battered rear & side walls
	mmslAddBatteredBox(g.stone, 0, bodyCz-0.14*bodyD, plinthH, mastabaTopY, bodyW0, bodyD*0.72, bodyW1, bodyD1*0.72)
	// Front battered pylons flanking the recessed doorway
	pylonW0 := 0.5*(bodyW0-doorW) - 0.02
	pylonW1 := 0.5*(bodyW1-doorW) - 0.02
	if pylonW0 > 0.2 && pylonW1 > 0.2 {
		for _, sx := range []float64{-1, 1} {
			px := sx * (0.5*doorW + 0.5*pylonW0)
			mmslAddBatteredBox(g.stone, px, bodyZ1-0.18*bodyD, plinthH, mastabaTopY, pylonW0, bodyD*0.36, pylonW1, bodyD1*0.36)
		}
	}
	// Heavy lintel spanning above the doorway
	mmslAddBox(g.stone, -0.5*bodyW1, plinthH+doorH, bodyZ1-0.36*bodyD, 0.5*bodyW1, mastabaTopY, bodyZ1-0.02)

	// 3. Cavetto cornice overhanging all four sides
	torusY := mastabaTopY
	mmslAddBox(g.accent, -0.5*bodyW1*1.03, torusY-0.08, bodyZ0-0.04, 0.5*bodyW1*1.03, torusY+0.06, 0.5*topD*0.92)
	// Concave flaring cavetto profile approximated with 3 stepped outward-flaring battered tiers
	cH := corniceTopY - torusY
	tiers := 3
	for i := 0; i < tiers; i++ {
		t0 := float64(i) / float64(tiers)
		t1 := float64(i+1) / float64(tiers)
		f0 := 1.0 + 0.14*t0*t0
		f1 := 1.0 + 0.14*t1*t1
		yA := torusY + t0*cH
		yB := torusY + t1*cH
		czMid := 0.5 * (bodyZ0 + 0.5*topD*0.90)
		dBase := 0.5*topD*0.90 - bodyZ0
		mmslAddBatteredBox(g.stone, 0, czMid, yA, yB, bodyW1*f0, dBase*f0, bodyW1*f1, dBase*f1)
	}
	// Recessed flat sandstone roof deck & low crowning parapet reaching exact Y = H
	czMid := 0.5 * (bodyZ0 + 0.5*topD*0.90)
	dTop := (0.5*topD*0.90 - bodyZ0) * 1.12
	wTop := bodyW1 * 1.12
	mmslAddBox(g.roof, -0.5*wTop*0.94, corniceTopY, czMid-0.5*dTop*0.94, 0.5*wTop*0.94, corniceTopY+(parapetTopY-corniceTopY)*0.45, czMid+0.5*dTop*0.94)
	// Front & side crowning parapet blocks
	mmslAddBox(g.stone, -0.5*wTop, corniceTopY, czMid+0.5*dTop-0.22, 0.5*wTop, parapetTopY, czMid+0.5*dTop)
	mmslAddBox(g.stone, -0.5*wTop, corniceTopY, czMid-0.5*dTop, 0.5*wTop, parapetTopY, czMid-0.5*dTop+0.22)
	mmslAddBox(g.stone, -0.5*wTop, corniceTopY, czMid-0.5*dTop, -0.5*wTop+0.22, parapetTopY, czMid+0.5*dTop)
	mmslAddBox(g.stone, 0.5*wTop-0.22, corniceTopY, czMid-0.5*dTop, 0.5*wTop, parapetTopY, czMid+0.5*dTop)

	// 4. Flanking lotus columns across front portico
	colZ := 0.5 * topD * 0.84
	colSpan := bodyW1 * 0.84
	colR := math.Min(bodyW1*0.058, colSpan/(float64(cfg.columns)*2.8))
	if colR < 0.12 {
		colR = 0.12
	}
	for i := 0; i < cfg.columns; i++ {
		t := 0.5
		if cfg.columns > 1 {
			t = float64(i) / float64(cfg.columns-1)
		}
		cx := -0.5*colSpan + t*colSpan
		_ = rng.Float64()
		mmslAddLotusColumn(g.stone, g.accent, cx, colZ, plinthH, mastabaTopY, colR, cfg.segments)
	}

	// 5. Gilded winged solar disk lintel above the portal
	lintelY := plinthH + doorH + (mastabaTopY-(plinthH+doorH))*0.48
	lintelZ := bodyZ1 + 0.06
	diskR := math.Min(doorW*0.16, (mastabaTopY-(plinthH+doorH))*0.34)
	// Central solar disk (flattened cylinder facing +Z)
	mmslAddCylinderOriented(g.accent,
		mmslVec3{0, lintelY, lintelZ - 0.04},
		mmslVec3{0, lintelY, lintelZ + 0.12},
		diskR, diskR*0.88, cfg.segments, 0, false, true, true)
	// Warm glowing solar core
	mmslAddCylinderOriented(g.glow,
		mmslVec3{0, lintelY, lintelZ + 0.10},
		mmslVec3{0, lintelY, lintelZ + 0.15},
		diskR*0.52, diskR*0.44, cfg.segments, 0, false, true, true)
	// Sweeping gilded wings flanking the solar disk
	wingSpan := doorW * 0.56
	for _, sx := range []float64{-1, 1} {
		mmslAddOrientedBox(g.accent, mmslVec3{sx * (diskR + 0.45*wingSpan), lintelY + 0.04, lintelZ + 0.04}, 0.48*wingSpan, diskR*0.42, 0.045, 0, 0, sx*0.09)
		mmslAddOrientedBox(g.accent, mmslVec3{sx * (diskR + 0.52*wingSpan), lintelY - 0.05, lintelZ + 0.02}, 0.42*wingSpan, diskR*0.24, 0.035, 0, 0, sx*0.14)
	}

	// 6. Bronze double tomb doors & interior glow
	mmslAddDoubleDoors(g.metal, g.accent, doorW, doorH, plinthH, bodyZ1-0.06, cfg.doorOpen, false, 0, 0)
	// Interior brazier glow visible when doors open + flanking portal braziers
	for _, sx := range []float64{-1, 1} {
		bx := sx * (0.5*doorW + 0.32)
		bz := colZ + 0.20
		mmslAddCylinderOriented(g.metal, mmslVec3{bx, plinthH, bz}, mmslVec3{bx, plinthH + 0.65, bz}, 0.14, 0.20, 8, 0, true, true, true)
		mmslAddCylinderOriented(g.glow, mmslVec3{bx, plinthH + 0.65, bz}, mmslVec3{bx, plinthH + 0.82, bz}, 0.16, 0.05, 8, 0, false, true, true)
	}
}

// ---------------------------------------------------------------------------
// Preset 4: Domed Byzantine / Classical Rotunda Mausoleum
// ---------------------------------------------------------------------------

func mmslBuildRotunda(cfg mmslNormalizedOpts, rng *mmslRNG, g *mmslGroups) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	outerR := 0.5 * math.Min(W, D)
	plinthH := H * 0.13
	colTopY := H * 0.56
	drumTopY := H * 0.68
	domeTopY := H * 0.90
	finialTopY := H // Exact Y = H

	segs := cfg.segments
	if segs < 12 {
		segs = 12
	}

	// 1. Circular stepped plinth grounded at Y = 0
	stepH := plinthH / float64(cfg.steps)
	inset := outerR * 0.055
	topR := outerR
	for i := 0; i < cfg.steps; i++ {
		y0 := float64(i) * stepH
		y1 := y0 + stepH
		r := outerR - inset*float64(i)
		target := g.accent
		if i == cfg.steps-1 {
			target = g.stone
		}
		mmslAddLatheAt(target, 0, 0, []mmslProfilePt{{y: y0, r: r}, {y: y1, r: r}}, segs, 0, 0, true, true)
		topR = r
	}

	// 2. Circular pillared colonnade
	colCount := cfg.columns
	if colCount < 6 {
		colCount = 6
	}
	ringR := topR * 0.84
	colR := math.Min(topR*0.095, (2.0*math.Pi*ringR)/(float64(colCount)*5.2))
	if colR < 0.10 {
		colR = 0.10
	}
	// Offset angles so there is a centered front entrance bay facing +Z (angle = pi/2)
	angleStep := 2.0 * math.Pi / float64(colCount)
	startAngle := math.Pi*0.5 + 0.5*angleStep
	for i := 0; i < colCount; i++ {
		a := startAngle + float64(i)*angleStep
		cx := ringR * math.Cos(a)
		cz := ringR * math.Sin(a)
		_ = rng.Float64()
		mmslAddFlutedColumn(g.stone, cx, cz, plinthH, colTopY, colR, segs)
	}

	// 3. Stone balustrade connecting all bays except the front entrance bay (i == colCount-1 -> 0)
	balH := (colTopY - plinthH) * 0.24
	for i := 0; i < colCount-1; i++ {
		a0 := startAngle + float64(i)*angleStep
		a1 := startAngle + float64(i+1)*angleStep
		aMid := 0.5 * (a0 + a1)
		p0 := mmslVec3{ringR * math.Cos(a0), plinthH, ringR * math.Sin(a0)}
		p1 := mmslVec3{ringR * math.Cos(a1), plinthH, ringR * math.Sin(a1)}
		chord := math.Hypot(p1.x-p0.x, p1.z-p0.z) - 2.0*colR
		if chord <= 0.15 {
			continue
		}
		midX := ringR * math.Cos(aMid)
		midZ := ringR * math.Sin(aMid)
		yaw := math.Atan2(-(p1.z - p0.z), p1.x-p0.x)
		// Bottom rail & top handrail
		mmslAddOrientedBox(g.accent, mmslVec3{midX, plinthH + 0.08, midZ}, 0.5*chord, 0.08, 0.11, yaw, 0, 0)
		mmslAddOrientedBox(g.accent, mmslVec3{midX, plinthH + balH, midZ}, 0.5*chord, 0.06, 0.13, yaw, 0, 0)
		// Baluster spindles
		spindles := 3
		for s := 1; s <= spindles; s++ {
			f := float64(s) / float64(spindles+1)
			sa := a0 + f*(a1-a0)
			sx, sz := ringR*math.Cos(sa), ringR*math.Sin(sa)
			mmslAddCylinderOriented(g.stone,
				mmslVec3{sx, plinthH + 0.14, sz},
				mmslVec3{sx, plinthH + balH - 0.04, sz},
				0.045, 0.038, 6, 0, false, true, true)
		}
	}

	// Front wrought-iron entrance gate spanning the +Z entrance bay
	gateW := 2.0*ringR*math.Sin(0.5*angleStep) - 2.0*colR
	if gateW > 0.5 {
		gateZ := ringR * math.Cos(0.5*angleStep)
		mmslAddDoubleDoors(g.metal, g.accent, gateW, (colTopY-plinthH)*0.68, plinthH, gateZ, cfg.doorOpen, true, 0, 0)
	}

	// 4. Circular entablature ring & drum
	drumR := ringR * 1.06
	drumProfile := []mmslProfilePt{
		{y: colTopY, r: drumR * 0.96},
		{y: colTopY + (drumTopY-colTopY)*0.35, r: drumR * 0.96},
		{y: colTopY + (drumTopY-colTopY)*0.55, r: drumR * 1.08},
		{y: colTopY + (drumTopY-colTopY)*0.72, r: drumR * 1.08},
		{y: colTopY + (drumTopY-colTopY)*0.78, r: drumR * 0.92},
		{y: drumTopY, r: drumR * 0.90},
	}
	mmslAddLatheAt(g.stone, 0, 0, drumProfile, segs, 0, 0, true, true)

	// 5. Ribbed patinated copper dome
	domeR := drumR * 0.89
	domeH := domeTopY - drumTopY
	domeSteps := 10
	domePts := make([]mmslProfilePt, 0, domeSteps+1)
	for i := 0; i <= domeSteps; i++ {
		t := float64(i) / float64(domeSteps)
		ang := t * (math.Pi * 0.5)
		r := domeR * math.Cos(ang)
		if i == domeSteps {
			r = domeR * 0.14
		}
		y := drumTopY + domeH*math.Sin(ang)
		domePts = append(domePts, mmslProfilePt{y: y, r: r, fluted: i > 0 && i < domeSteps})
	}
	ribCount := colCount
	if ribCount < 8 {
		ribCount = 8
	}
	mmslAddLatheAt(g.roof, 0, 0, domePts, segs*2, ribCount, domeR*0.025, true, true)

	// Raised bronze meridian ribs over the copper dome
	for i := 0; i < ribCount; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(ribCount)
		ca, sa := math.Cos(a), math.Sin(a)
		for j := 0; j < 6; j++ {
			t0 := float64(j) / 6.0 * (math.Pi * 0.46)
			t1 := float64(j+1) / 6.0 * (math.Pi * 0.46)
			p0 := mmslVec3{(domeR + 0.03) * math.Cos(t0) * ca, drumTopY + domeH*math.Sin(t0), (domeR + 0.03) * math.Cos(t0) * sa}
			p1 := mmslVec3{(domeR + 0.03) * math.Cos(t1) * ca, drumTopY + domeH*math.Sin(t1), (domeR + 0.03) * math.Cos(t1) * sa}
			mmslAddCylinderOriented(g.metal, p0, p1, 0.035, 0.030, 6, 0, true, true, true)
		}
	}

	// Lantern cupola & spire reaching exact Y = H
	cupolaR := domeR * 0.18
	cupolaH := (finialTopY - domeTopY) * 0.55
	mmslAddLatheAt(g.metal, 0, 0, []mmslProfilePt{
		{y: domeTopY - 0.04, r: cupolaR * 1.15},
		{y: domeTopY + cupolaH*0.18, r: cupolaR},
		{y: domeTopY + cupolaH*0.75, r: cupolaR * 0.95},
		{y: domeTopY + cupolaH, r: cupolaR * 1.10},
		{y: finialTopY - (finialTopY-domeTopY)*0.22, r: cupolaR * 0.25},
		{y: finialTopY, r: 0.015},
	}, segs, 0, 0, true, true)
	// Warm lantern glow cylinder inside cupola
	mmslAddLatheAt(g.glow, 0, 0, []mmslProfilePt{
		{y: domeTopY + cupolaH*0.20, r: cupolaR * 0.72},
		{y: domeTopY + cupolaH*0.72, r: cupolaR * 0.72},
	}, segs, 0, 0, true, true)

	// 6. Central memorial pedestal & classical urn
	pedH := (colTopY - plinthH) * 0.30
	pedR := topR * 0.24
	mmslAddBox(g.accent, -pedR, plinthH, -pedR, pedR, plinthH+pedH*0.28, pedR)
	mmslAddBox(g.stone, -pedR*0.78, plinthH+pedH*0.28, -pedR*0.78, pedR*0.78, plinthH+pedH*0.86, pedR*0.78)
	mmslAddBox(g.accent, -pedR*0.92, plinthH+pedH*0.86, -pedR*0.92, pedR*0.92, plinthH+pedH, pedR*0.92)
	mmslAddUrn(g.accent, 0, 0, plinthH+pedH, plinthH+pedH+(colTopY-plinthH)*0.40, pedR*0.64, segs)
	// Subtle floor votive ring glow around pedestal
	mmslAddLatheAt(g.glow, 0, 0, []mmslProfilePt{
		{y: plinthH + 0.02, r: pedR * 1.18},
		{y: plinthH + 0.06, r: pedR * 1.12},
	}, segs, 0, 0, true, true)
}

// ---------------------------------------------------------------------------
// Preset 5: Overgrown Ruined Vampire-Crypt Mausoleum
// ---------------------------------------------------------------------------

func mmslBuildRuined(cfg mmslNormalizedOpts, rng *mmslRNG, g *mmslGroups) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	plinthH := H * 0.14
	colTopY := H * 0.66
	entabH := H * 0.09
	pedBaseY := colTopY + entabH
	pedPeakY := H // Remaining broken gable peak reaches exact Y = H

	// 1. Cracked, weathered stepped plinth grounded at Y = 0
	topW, topD := mmslAddSteppedPlinth(g.stone, g.accent, W, D, plinthH, cfg.steps)

	porticoD := topD * 0.28
	cellaZ0 := -0.5 * topD
	cellaZ1 := 0.5*topD - porticoD
	cellaW := topW * 0.84
	wallT := math.Max(0.28, topW*0.075)
	doorW := math.Min(cellaW*0.44, 1.85)
	doorH := (colTopY - plinthH) * 0.78

	// 2. Ancient crypt walls with partial roof breach on the right side
	mmslAddChamberWithDoorway(g.stone, -0.5*cellaW, 0.5*cellaW, plinthH, colTopY, cellaZ0, cellaZ1, wallT, doorW, doorH)

	// 3. Portico columns: intact left columns, leaning column, and snapped column with fallen drum
	colZ := 0.5*topD - topW*0.08
	colSpan := topW * 0.82
	colR := math.Min(topW*0.052, colSpan/(float64(cfg.columns)*2.9))
	if colR < 0.11 {
		colR = 0.11
	}
	for i := 0; i < cfg.columns; i++ {
		t := 0.5
		if cfg.columns > 1 {
			t = float64(i) / float64(cfg.columns-1)
		}
		cx := -0.5*colSpan + t*colSpan
		switch {
		case i == cfg.columns-1:
			// Snapped column stub + fallen drum on the steps
			stubTop := plinthH + (colTopY-plinthH)*(0.38+0.14*rng.Float64())
			mmslAddFlutedColumn(g.stone, cx, colZ, plinthH, stubTop, colR, cfg.segments)
			fallenZ := colZ + 0.45 + 0.15*rng.Float64()
			mmslAddCylinderOriented(g.stone,
				mmslVec3{cx - 0.35, plinthH + colR, fallenZ},
				mmslVec3{cx + 0.55, plinthH + colR, fallenZ + 0.18},
				colR*0.95, colR*0.92, cfg.segments, 0, false, true, true)
		case i == cfg.columns-2 && cfg.columns >= 3:
			// Leaning/tilted column
			leanX := 0.24 + 0.10*rng.Float64()
			leanZ := 0.10 * (rng.Float64() - 0.5)
			mmslAddCylinderOriented(g.stone,
				mmslVec3{cx, plinthH, colZ},
				mmslVec3{cx + leanX, colTopY - 0.04, colZ + leanZ},
				colR*1.02, colR*0.88, cfg.segments, 0, false, true, true)
			mmslAddBox(g.stone, cx-colR*1.25, plinthH, colZ-colR*1.25, cx+colR*1.25, plinthH+0.18, colZ+colR*1.25)
		default:
			mmslAddFlutedColumn(g.stone, cx, colZ, plinthH, colTopY, colR, cfg.segments)
		}
	}

	// 4. Broken entablature & fractured pediment (left side intact to Y = H, right side collapsed)
	entabW := topW * 0.94
	entabD := topD * 0.96
	// Intact left entablature spanning to slightly past center
	mmslAddBox(g.stone, -0.5*entabW, colTopY, -0.5*entabD, 0.18*entabW, pedBaseY, 0.5*entabD)
	// Broken rear-right entablature stub
	mmslAddBox(g.stone, 0.18*entabW, colTopY, -0.5*entabD, 0.5*entabW, pedBaseY, 0.05*entabD)

	// Fractured gable: left half remains intact up to peak Y = H
	pedW := entabW * 1.02
	pedD := entabD * 1.00
	halfPedW := 0.5 * pedW
	// Left slope prism (from -halfPedW to +0.08*pedW)
	mmslAddGablePrism(g.stone, -halfPedW, halfPedW*0.35, pedBaseY, pedPeakY, -0.5*pedD, 0.5*pedD)
	// Intact left slate roof slab + sagging/slipped rear-right slate slab
	slopeDx := halfPedW * 1.04
	slopeDy := pedPeakY - pedBaseY
	slopeLen := math.Hypot(slopeDx, slopeDy)
	slopeAngle := math.Atan2(slopeDy, slopeDx)
	mmslAddOrientedBox(g.roof, mmslVec3{-0.5 * slopeDx, pedBaseY + 0.5*slopeDy + 0.06, 0}, 0.5*slopeLen, 0.07, 0.5*pedD*1.02, 0, 0, slopeAngle)
	mmslAddOrientedBox(g.roof, mmslVec3{0.28 * slopeDx, pedBaseY + 0.42*slopeDy, -0.22 * pedD}, 0.34*slopeLen, 0.07, 0.28*pedD, 0.08, 0.04, -slopeAngle*1.12)

	// 5. Overgrown moss/ivy patches & scattered stone rubble blocks
	for i := 0; i < 9; i++ {
		rx := (rng.Float64() - 0.5) * topW * 0.90
		rz := (rng.Float64() - 0.5) * topD * 0.90
		ry := plinthH
		if i%3 == 0 {
			ry = pedBaseY - 0.06
			rx = -0.35*topW + rng.Float64()*0.45*topW
		}
		mw := 0.28 + rng.Float64()*0.42
		md := 0.24 + rng.Float64()*0.38
		mh := 0.06 + rng.Float64()*0.09
		mmslAddOrientedBox(g.accent, mmslVec3{rx, ry + 0.5*mh, rz}, 0.5*mw, 0.5*mh, 0.5*md, rng.Float64()*math.Pi, 0, 0)
	}
	// Fallen rubble stones near the broken right corner
	for i := 0; i < 6; i++ {
		bx := 0.18*topW + rng.Float64()*0.32*topW
		bz := 0.20*topD + rng.Float64()*0.28*topD
		bs := 0.14 + rng.Float64()*0.18
		mmslAddOrientedBox(g.stone, mmslVec3{bx, plinthH + 0.5*bs, bz}, bs, 0.55*bs, 0.8*bs, rng.Float64()*math.Pi, 0.15*(rng.Float64()-0.5), 0.15*(rng.Float64()-0.5))
	}

	// 6. Ajar wrought-iron crypt door (naturally ajar even at doorOpen == 0)
	effectiveOpen := cfg.doorOpen
	if effectiveOpen < 0.35 {
		effectiveOpen = 0.35
	}
	mmslAddDoubleDoors(g.metal, g.accent, doorW, doorH, plinthH, cellaZ1-0.04, effectiveOpen, true, 0.12, -0.22)

	// 7. Disturbed interior sarcophagus & eerie spectral interior glow
	sarcZ := 0.5*(cellaZ0+cellaZ1) - 0.12
	sarcW := math.Min(cellaW*0.36, 1.32)
	sarcD := math.Min((cellaZ1-cellaZ0)*0.52, 2.25)
	sarcH := (colTopY - plinthH) * 0.36
	mmslAddSarcophagus(g.stone, g.accent, 0, sarcZ, plinthH+0.08, sarcW, sarcD, sarcH, 0.16, 0.14)

	// Eerie interior spectral glow spilling from inside the open sarcophagus and doorway threshold
	mmslAddBox(g.glow, -0.34*sarcW, plinthH+0.08+sarcH*0.62, sarcZ-0.38*sarcD, 0.34*sarcW, plinthH+0.08+sarcH*0.80, sarcZ+0.38*sarcD)
	mmslAddBox(g.glow, -0.36*doorW, plinthH+0.09, cellaZ1-wallT-0.25, 0.36*doorW, plinthH+0.15, cellaZ1+0.10)
}

// ---------------------------------------------------------------------------
// Deterministic utilities (prefix: mmsl)
// ---------------------------------------------------------------------------

func mmslTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mmslNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mmslNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mmslRNG struct {
	state uint64
}

func mmslNewRNG(seed int64) *mmslRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mmslRNG{state: s}
}

func (r *mmslRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmslRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mmslCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mmslCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mmslCleanZero(v[0]), mmslCleanZero(v[1]), mmslCleanZero(v[2])}
}

func mmslIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mmslParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mmslSRGBToLinear(float64(r) / 255.0),
		mmslSRGBToLinear(float64(g) / 255.0),
		mmslSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mmslSRGBToLinear(c float64) float64 {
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

func mmslWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshmausoleum-*.tmp")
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
