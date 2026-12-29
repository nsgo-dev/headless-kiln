package authormeshchest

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
	mcthDefaultPreset      = "gothic"
	mcthDefaultLength      = 42.0
	mcthDefaultWidth       = 22.0
	mcthDefaultNaveHeight  = 16.0
	mcthDefaultSpireHeight = 38.0
	mcthDefaultBays        = 6
	mcthDefaultButtresses  = true
	mcthDefaultSegments    = 16
	mcthDefaultSeed        = int64(1)

	mcthMinBays     = 2
	mcthMaxBays     = 12
	mcthMinSegments = 8
	mcthMaxSegments = 48
)

// MeshCathedralOptions configures BuildMeshCathedral and WriteMeshCathedralGLB.
type MeshCathedralOptions struct {
	Preset      string
	Length      float64
	Width       float64
	NaveHeight  float64
	SpireHeight float64
	Bays        int
	Buttresses  bool
	Segments    int
	Seed        int64
	StoneColor  string
	RoofColor   string
	GlassColor  string
	TrimColor   string
}

// DefaultMeshCathedralOptions returns the default procedural cathedral landmark options.
func DefaultMeshCathedralOptions() MeshCathedralOptions {
	return MeshCathedralOptions{
		Preset:      mcthDefaultPreset,
		Length:      mcthDefaultLength,
		Width:       mcthDefaultWidth,
		NaveHeight:  mcthDefaultNaveHeight,
		SpireHeight: mcthDefaultSpireHeight,
		Bays:        mcthDefaultBays,
		Buttresses:  mcthDefaultButtresses,
		Segments:    mcthDefaultSegments,
		Seed:        mcthDefaultSeed,
	}
}

// MeshCathedralReport summarizes a BuildMeshCathedral or WriteMeshCathedralGLB run.
type MeshCathedralReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	NaveHeight  float64    `json:"naveHeight"`
	SpireHeight float64    `json:"spireHeight"`
	Bays        int        `json:"bays"`
	Buttresses  bool       `json:"buttresses"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mcthNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	naveHeight  float64
	spireHeight float64
	bays        int
	buttresses  bool
	segments    int
	seed        int64
	stoneColor  [3]float64
	roofColor   [3]float64
	glassColor  [3]float64
	trimColor   [3]float64
}

type mcthPresetPalette struct {
	stone string
	roof  string
	glass string
	trim  string
}

func mcthPaletteForPreset(preset string) mcthPresetPalette {
	switch preset {
	case "romanesque":
		return mcthPresetPalette{
			stone: "#c2b092",
			roof:  "#7a4b3a",
			glass: "#c89d54",
			trim:  "#4a3628",
		}
	case "byzantine":
		return mcthPresetPalette{
			stone: "#d6c3a5",
			roof:  "#b58a3c",
			glass: "#d9a441",
			trim:  "#5c4632",
		}
	case "ruined":
		return mcthPresetPalette{
			stone: "#8d8a80",
			roof:  "#4d544c",
			glass: "#526a7a",
			trim:  "#3b3530",
		}
	case "sanctum":
		return mcthPresetPalette{
			stone: "#3c4048",
			roof:  "#23262e",
			glass: "#b8283c",
			trim:  "#1c1d22",
		}
	default: // gothic
		return mcthPresetPalette{
			stone: "#cfc6b6",
			roof:  "#434c58",
			glass: "#3b6eb5",
			trim:  "#3a2d24",
		}
	}
}

func mcthNormalizeOptions(opts MeshCathedralOptions) (mcthNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mcthDefaultPreset
	}
	switch preset {
	case "gothic", "romanesque", "byzantine", "ruined", "sanctum":
	default:
		return mcthNormalizedOpts{}, fmt.Errorf("gen mesh cathedral: unsupported preset %q (want gothic, romanesque, byzantine, ruined, or sanctum)", opts.Preset)
	}

	if !mcthIsFinite(opts.Length) || opts.Length <= 0 {
		return mcthNormalizedOpts{}, fmt.Errorf("gen mesh cathedral: length must be finite and > 0, got %v", opts.Length)
	}
	if !mcthIsFinite(opts.Width) || opts.Width <= 0 {
		return mcthNormalizedOpts{}, fmt.Errorf("gen mesh cathedral: width must be finite and > 0, got %v", opts.Width)
	}
	if !mcthIsFinite(opts.NaveHeight) || opts.NaveHeight <= 0 {
		return mcthNormalizedOpts{}, fmt.Errorf("gen mesh cathedral: nave-height must be finite and > 0, got %v", opts.NaveHeight)
	}
	if !mcthIsFinite(opts.SpireHeight) || opts.SpireHeight <= 0 {
		return mcthNormalizedOpts{}, fmt.Errorf("gen mesh cathedral: spire-height must be finite and > 0, got %v", opts.SpireHeight)
	}
	if opts.SpireHeight < opts.NaveHeight {
		return mcthNormalizedOpts{}, fmt.Errorf("gen mesh cathedral: spire-height (%v) must be >= nave-height (%v)", opts.SpireHeight, opts.NaveHeight)
	}
	if opts.Bays < mcthMinBays || opts.Bays > mcthMaxBays {
		return mcthNormalizedOpts{}, fmt.Errorf("gen mesh cathedral: bays must be in [%d, %d], got %d", mcthMinBays, mcthMaxBays, opts.Bays)
	}
	if opts.Segments < mcthMinSegments || opts.Segments > mcthMaxSegments {
		return mcthNormalizedOpts{}, fmt.Errorf("gen mesh cathedral: segments must be in [%d, %d], got %d", mcthMinSegments, mcthMaxSegments, opts.Segments)
	}

	pal := mcthPaletteForPreset(preset)
	pickColor := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mcthParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	stoneColor, err := pickColor(opts.StoneColor, pal.stone, "stone-color")
	if err != nil {
		return mcthNormalizedOpts{}, err
	}
	roofColor, err := pickColor(opts.RoofColor, pal.roof, "roof-color")
	if err != nil {
		return mcthNormalizedOpts{}, err
	}
	glassColor, err := pickColor(opts.GlassColor, pal.glass, "glass-color")
	if err != nil {
		return mcthNormalizedOpts{}, err
	}
	trimColor, err := pickColor(opts.TrimColor, pal.trim, "trim-color")
	if err != nil {
		return mcthNormalizedOpts{}, err
	}

	return mcthNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		naveHeight:  opts.NaveHeight,
		spireHeight: opts.SpireHeight,
		bays:        opts.Bays,
		buttresses:  opts.Buttresses,
		segments:    opts.Segments,
		seed:        opts.Seed,
		stoneColor:  stoneColor,
		roofColor:   roofColor,
		glassColor:  glassColor,
		trimColor:   trimColor,
	}, nil
}

// BuildMeshCathedral constructs a deterministic procedural cathedral landmark model.
func BuildMeshCathedral(opts MeshCathedralOptions) (*scenemodel.Built, MeshCathedralReport, error) {
	cfg, err := mcthNormalizeOptions(opts)
	if err != nil {
		return nil, MeshCathedralReport{}, err
	}

	stone := &mcthSubmesh{}
	roof := &mcthSubmesh{}
	glass := &mcthSubmesh{}
	trim := &mcthSubmesh{}
	rng := mcthNewRNG(cfg.seed)

	switch cfg.preset {
	case "gothic":
		mcthBuildGothic(cfg, rng, stone, roof, glass, trim)
	case "romanesque":
		mcthBuildRomanesque(cfg, rng, stone, roof, glass, trim)
	case "byzantine":
		mcthBuildByzantine(cfg, rng, stone, roof, glass, trim)
	case "ruined":
		mcthBuildRuined(cfg, rng, stone, roof, glass, trim)
	case "sanctum":
		mcthBuildSanctum(cfg, rng, stone, roof, glass, trim)
	}

	stoneRough := float32(0.84)
	stoneMetal := float32(0.02)
	roofRough := float32(0.50)
	roofMetal := float32(0.14)
	glassRough := float32(0.18)
	glassMetal := float32(0.10)
	trimRough := float32(0.40)
	trimMetal := float32(0.62)
	var glassEmissive math3d.Vec3

	switch cfg.preset {
	case "byzantine":
		roofRough = 0.28
		roofMetal = 0.80
		glassEmissive = math3d.Vec3{
			X: float32(cfg.glassColor[0] * 0.35),
			Y: float32(cfg.glassColor[1] * 0.35),
			Z: float32(cfg.glassColor[2] * 0.35),
		}
	case "ruined":
		stoneRough = 0.92
		roofRough = 0.72
		roofMetal = 0.08
		glassRough = 0.36
		trimRough = 0.62
		trimMetal = 0.45
	case "sanctum":
		stoneRough = 0.76
		stoneMetal = 0.08
		roofRough = 0.38
		roofMetal = 0.34
		glassRough = 0.12
		glassMetal = 0.12
		trimRough = 0.30
		trimMetal = 0.82
		glassEmissive = math3d.Vec3{
			X: float32(cfg.glassColor[0] * 1.9),
			Y: float32(cfg.glassColor[1] * 1.9),
			Z: float32(cfg.glassColor[2] * 1.9),
		}
	case "gothic":
		glassEmissive = math3d.Vec3{
			X: float32(cfg.glassColor[0] * 0.25),
			Y: float32(cfg.glassColor[1] * 0.25),
			Z: float32(cfg.glassColor[2] * 0.25),
		}
	}

	mats := []struct {
		sub *mcthSubmesh
		mat scenemodel.Material
	}{
		{
			sub: stone,
			mat: scenemodel.Material{
				Name:      "cathedral_stone",
				BaseColor: math3d.Vec4{X: float32(cfg.stoneColor[0]), Y: float32(cfg.stoneColor[1]), Z: float32(cfg.stoneColor[2]), W: 1},
				Roughness: stoneRough,
				Metallic:  stoneMetal,
			},
		},
		{
			sub: roof,
			mat: scenemodel.Material{
				Name:        "cathedral_roof",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(cfg.roofColor[0]), Y: float32(cfg.roofColor[1]), Z: float32(cfg.roofColor[2]), W: 1},
				Roughness:   roofRough,
				Metallic:    roofMetal,
			},
		},
		{
			sub: glass,
			mat: scenemodel.Material{
				Name:      "cathedral_glass",
				BaseColor: math3d.Vec4{X: float32(cfg.glassColor[0]), Y: float32(cfg.glassColor[1]), Z: float32(cfg.glassColor[2]), W: 1},
				Roughness: glassRough,
				Metallic:  glassMetal,
				Emissive:  glassEmissive,
			},
		},
		{
			sub: trim,
			mat: scenemodel.Material{
				Name:      "cathedral_trim",
				BaseColor: math3d.Vec4{X: float32(cfg.trimColor[0]), Y: float32(cfg.trimColor[1]), Z: float32(cfg.trimColor[2]), W: 1},
				Roughness: trimRough,
				Metallic:  trimMetal,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(mats))
	for _, entry := range mats {
		if len(entry.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: entry.sub.positions,
				Normals:   entry.sub.normals,
				UVs:       entry.sub.uvs,
				Indices:   authorwinding.WithArea(entry.sub.positions, entry.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   entry.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cathedral")
	if err := root.AddChild(node); err != nil {
		return nil, MeshCathedralReport{}, fmt.Errorf("gen mesh cathedral: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cathedral": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cathedral",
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

	rep := MeshCathedralReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		NaveHeight:  cfg.naveHeight,
		SpireHeight: cfg.spireHeight,
		Bays:        cfg.bays,
		Buttresses:  cfg.buttresses,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mcthCleanVec3(bMin),
		BoundsMax:   mcthCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshCathedralGLB generates a procedural cathedral landmark and writes it atomically to outPath.
func WriteMeshCathedralGLB(outPath string, opts MeshCathedralOptions) (MeshCathedralReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshCathedralReport{}, errors.New("gen mesh cathedral: output path is required")
	}

	built, rep, err := BuildMeshCathedral(opts)
	if err != nil {
		return MeshCathedralReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshCathedralReport{}, fmt.Errorf("gen mesh cathedral: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshCathedralReport{}, fmt.Errorf("gen mesh cathedral: mkdir: %w", err)
	}
	if err := mcthWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshCathedralReport{}, fmt.Errorf("gen mesh cathedral: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mcthSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mcthSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mcthVec3 struct {
	x, y, z float64
}

func mcthAdd(a, b mcthVec3) mcthVec3 { return mcthVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mcthSub(a, b mcthVec3) mcthVec3 { return mcthVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mcthScale(a mcthVec3, s float64) mcthVec3 { return mcthVec3{a.x * s, a.y * s, a.z * s} }

func mcthDot(a, b mcthVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mcthCross(a, b mcthVec3) mcthVec3 {
	return mcthVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mcthUnit(a mcthVec3) mcthVec3 {
	nx, ny, nz := mcthNormalize3(a.x, a.y, a.z)
	return mcthVec3{nx, ny, nz}
}

func mcthOrthoBasis(axis mcthVec3) (mcthVec3, mcthVec3, mcthVec3) {
	w := mcthUnit(axis)
	ref := mcthVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mcthVec3{1, 0, 0}
	}
	u := mcthUnit(mcthCross(ref, w))
	v := mcthUnit(mcthCross(w, u))
	return u, v, w
}

func (m *mcthSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcthNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcthSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mcthSubmesh) AddFlatQuad(a, b, c, d, wantN mcthVec3, u0, v0, u1, v1 float64) {
	n := mcthUnit(wantN)
	gn := mcthCross(mcthSub(b, a), mcthSub(c, a))
	if mcthDot(gn, n) < 0 {
		b, d = d, b
	}
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

func (m *mcthSubmesh) AddFlatTri(a, b, c, wantN mcthVec3, ua, va, ub, vb, uc, vc float64) {
	n := mcthUnit(wantN)
	gn := mcthCross(mcthSub(b, a), mcthSub(c, a))
	if mcthDot(gn, n) < 0 {
		b, c = c, b
		ub, uc = uc, ub
		vb, vc = vc, vb
	}
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, ua, va)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, ub, vb)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, uc, vc)
	m.AddTri(ia, ib, ic)
}

// mcthAddBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mcthAddBox(m *mcthSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	uvScale := 0.25
	// +Z face
	m.AddFlatQuad(
		mcthVec3{x0, y0, z1}, mcthVec3{x1, y0, z1}, mcthVec3{x1, y1, z1}, mcthVec3{x0, y1, z1},
		mcthVec3{0, 0, 1}, 0, 0, sx*uvScale, sy*uvScale,
	)
	// -Z face
	m.AddFlatQuad(
		mcthVec3{x1, y0, z0}, mcthVec3{x0, y0, z0}, mcthVec3{x0, y1, z0}, mcthVec3{x1, y1, z0},
		mcthVec3{0, 0, -1}, 0, 0, sx*uvScale, sy*uvScale,
	)
	// +X face
	m.AddFlatQuad(
		mcthVec3{x1, y0, z1}, mcthVec3{x1, y0, z0}, mcthVec3{x1, y1, z0}, mcthVec3{x1, y1, z1},
		mcthVec3{1, 0, 0}, 0, 0, sz*uvScale, sy*uvScale,
	)
	// -X face
	m.AddFlatQuad(
		mcthVec3{x0, y0, z0}, mcthVec3{x0, y0, z1}, mcthVec3{x0, y1, z1}, mcthVec3{x0, y1, z0},
		mcthVec3{-1, 0, 0}, 0, 0, sz*uvScale, sy*uvScale,
	)
	// +Y face
	m.AddFlatQuad(
		mcthVec3{x0, y1, z1}, mcthVec3{x1, y1, z1}, mcthVec3{x1, y1, z0}, mcthVec3{x0, y1, z0},
		mcthVec3{0, 1, 0}, 0, 0, sx*uvScale, sz*uvScale,
	)
	// -Y face
	m.AddFlatQuad(
		mcthVec3{x0, y0, z0}, mcthVec3{x1, y0, z0}, mcthVec3{x1, y0, z1}, mcthVec3{x0, y0, z1},
		mcthVec3{0, -1, 0}, 0, 0, sx*uvScale, sz*uvScale,
	)
}

// mcthAddBoxRotatedY adds a box centered at (cx, cy, cz) rotated around Y by angle rad.
func mcthAddBoxRotatedY(m *mcthSubmesh, cx, cy, cz, sx, sy, sz, angle float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	ca, sa := math.Cos(angle), math.Sin(angle)
	xf := func(lx, ly, lz float64) mcthVec3 {
		return mcthVec3{
			x: cx + lx*ca - lz*sa,
			y: cy + ly,
			z: cz + lx*sa + lz*ca,
		}
	}
	nf := func(nx, ny, nz float64) mcthVec3 {
		return mcthVec3{nx*ca - nz*sa, ny, nx*sa + nz*ca}
	}
	uv := 0.25
	m.AddFlatQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), nf(0, 0, 1), 0, 0, sx*uv, sy*uv)
	m.AddFlatQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), nf(0, 0, -1), 0, 0, sx*uv, sy*uv)
	m.AddFlatQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), nf(1, 0, 0), 0, 0, sz*uv, sy*uv)
	m.AddFlatQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), nf(-1, 0, 0), 0, 0, sz*uv, sy*uv)
	m.AddFlatQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), nf(0, 1, 0), 0, 0, sx*uv, sz*uv)
	m.AddFlatQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), nf(0, -1, 0), 0, 0, sx*uv, sz*uv)
}

// mcthAddCylinder adds an oriented frustum or polygonal prism along p0 -> p1.
func mcthAddCylinder(m *mcthSubmesh, p0, p1 mcthVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mcthSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mcthOrthoBasis(axis)
	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mcthVec3, rad, angle float64) mcthVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mcthAdd(base, mcthAdd(mcthScale(uAxis, rad*c), mcthScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mcthVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mcthAdd(mcthScale(uAxis, c), mcthScale(vAxis, s))
		return mcthUnit(mcthAdd(mcthScale(radDir, nr), mcthScale(wAxis, nw)))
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
			m.AddFlatQuad(a, b, c, d, n, u0, 0, u1, 1)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
			if r0 > 1e-8 {
				m.AddTri(va, vb, vc)
			}
			if r1 > 1e-8 {
				m.AddTri(va, vc, vd)
			}
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mcthScale(wAxis, -1)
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

// mcthAddSpire adds a polygonal pyramid or octagonal spire from yBase to yBase+height.
func mcthAddSpire(m *mcthSubmesh, cx, yBase, cz, rBase, height float64, sides int, rotOffset float64) {
	if height <= 1e-6 || rBase <= 1e-6 || sides < 3 {
		return
	}
	apex := mcthVec3{cx, yBase + height, cz}
	for s := 0; s < sides; s++ {
		a0 := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
		a1 := rotOffset + 2.0*math.Pi*float64(s+1)/float64(sides)
		p0 := mcthVec3{cx + rBase*math.Cos(a0), yBase, cz + rBase*math.Sin(a0)}
		p1 := mcthVec3{cx + rBase*math.Cos(a1), yBase, cz + rBase*math.Sin(a1)}
		midA := 0.5 * (a0 + a1)
		outN := mcthUnit(mcthVec3{height * math.Cos(midA), rBase, height * math.Sin(midA)})
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)
		m.AddFlatTri(p0, p1, apex, outN, u0, 0, u1, 0, 0.5*(u0+u1), 1)
	}
	// Bottom cap so spire underside is closed.
	center := m.AddVertex(cx, yBase, cz, 0, -1, 0, 0.5, 0.5)
	ring := make([]uint32, sides+1)
	for s := 0; s <= sides; s++ {
		a := rotOffset + 2.0*math.Pi*float64(s)/float64(sides)
		c, sn := math.Cos(a), math.Sin(a)
		ring[s] = m.AddVertex(cx+rBase*c, yBase, cz+rBase*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
	}
	for s := 0; s < sides; s++ {
		m.AddTri(center, ring[s], ring[s+1])
	}
}

// mcthAddGableRoof adds a solid triangular prism pitched roof along either Z (alongZ=true) or X (alongZ=false).
func mcthAddGableRoof(roof, gableStone *mcthSubmesh, cx, yBase, cz, span, length, ridgeH float64, alongZ bool) {
	if span <= 1e-6 || length <= 1e-6 || ridgeH <= 1e-6 {
		return
	}
	hs := span * 0.5
	hl := length * 0.5
	uv := 0.2

	if alongZ {
		// Ridge runs along Z from cz-hl to cz+hl; span along X from cx-hs to cx+hs.
		l0 := mcthVec3{cx - hs, yBase, cz - hl}
		l1 := mcthVec3{cx - hs, yBase, cz + hl}
		r0 := mcthVec3{cx + hs, yBase, cz - hl}
		r1 := mcthVec3{cx + hs, yBase, cz + hl}
		t0 := mcthVec3{cx, yBase + ridgeH, cz - hl}
		t1 := mcthVec3{cx, yBase + ridgeH, cz + hl}

		nLeft := mcthUnit(mcthVec3{-ridgeH, hs, 0})
		nRight := mcthUnit(mcthVec3{ridgeH, hs, 0})
		slopeLen := math.Hypot(hs, ridgeH)

		roof.AddFlatQuad(l0, l1, t1, t0, nLeft, 0, 0, length*uv, slopeLen*uv)
		roof.AddFlatQuad(r1, r0, t0, t1, nRight, 0, 0, length*uv, slopeLen*uv)
		roof.AddFlatQuad(l0, r0, r1, l1, mcthVec3{0, -1, 0}, 0, 0, span*uv, length*uv)

		endMesh := roof
		if gableStone != nil {
			endMesh = gableStone
		}
		endMesh.AddFlatTri(l1, r1, t1, mcthVec3{0, 0, 1}, 0, 0, span*uv, 0, hs*uv, ridgeH*uv)
		endMesh.AddFlatTri(r0, l0, t0, mcthVec3{0, 0, -1}, 0, 0, span*uv, 0, hs*uv, ridgeH*uv)
		return
	}

	// Ridge runs along X from cx-hl to cx+hl; span along Z from cz-hs to cz+hs.
	b0 := mcthVec3{cx - hl, yBase, cz - hs}
	b1 := mcthVec3{cx + hl, yBase, cz - hs}
	f0 := mcthVec3{cx - hl, yBase, cz + hs}
	f1 := mcthVec3{cx + hl, yBase, cz + hs}
	t0 := mcthVec3{cx - hl, yBase + ridgeH, cz}
	t1 := mcthVec3{cx + hl, yBase + ridgeH, cz}

	nBack := mcthUnit(mcthVec3{0, hs, -ridgeH})
	nFront := mcthUnit(mcthVec3{0, hs, ridgeH})
	slopeLen := math.Hypot(hs, ridgeH)

	roof.AddFlatQuad(b1, b0, t0, t1, nBack, 0, 0, length*uv, slopeLen*uv)
	roof.AddFlatQuad(f0, f1, t1, t0, nFront, 0, 0, length*uv, slopeLen*uv)
	roof.AddFlatQuad(b0, b1, f1, f0, mcthVec3{0, -1, 0}, 0, 0, length*uv, span*uv)

	endMesh := roof
	if gableStone != nil {
		endMesh = gableStone
	}
	endMesh.AddFlatTri(f1, b1, t1, mcthVec3{1, 0, 0}, 0, 0, span*uv, 0, hs*uv, ridgeH*uv)
	endMesh.AddFlatTri(b0, f0, t0, mcthVec3{-1, 0, 0}, 0, 0, span*uv, 0, hs*uv, ridgeH*uv)
}

// mcthAddLeanToRoof adds a single-slope aisle roof leaning toward X=0 (sideSign = -1 for -X aisle, +1 for +X aisle).
func mcthAddLeanToRoof(roof *mcthSubmesh, xInner, xOuter, yOuter, yInner, z0, z1 float64) {
	if math.Abs(xOuter-xInner) < 1e-6 || math.Abs(z1-z0) < 1e-6 {
		return
	}
	a := mcthVec3{xOuter, yOuter, z0}
	b := mcthVec3{xOuter, yOuter, z1}
	c := mcthVec3{xInner, yInner, z1}
	d := mcthVec3{xInner, yInner, z0}
	dx := xOuter - xInner
	dy := yInner - yOuter
	n := mcthUnit(mcthVec3{dy * math.Copysign(1, dx), math.Abs(dx), 0})
	uv := 0.25
	roof.AddFlatQuad(a, b, c, d, n, 0, 0, math.Abs(z1-z0)*uv, math.Hypot(dx, dy)*uv)
	// End triangles closing the lean-to wedge.
	e0 := mcthVec3{xInner, yOuter, z0}
	e1 := mcthVec3{xInner, yOuter, z1}
	roof.AddFlatTri(a, e0, d, mcthVec3{0, 0, -1}, 0, 0, 1, 0, 1, 1)
	roof.AddFlatTri(b, c, e1, mcthVec3{0, 0, 1}, 0, 0, 1, 1, 1, 0)
}

// mcthAddDome builds a full or partial dome (startAngle..endAngle around Y) centered at (cx, yBase, cz).
func mcthAddDome(m *mcthSubmesh, cx, yBase, cz, radius, height float64, segs, rings int, startAngle, endAngle float64) {
	if radius <= 1e-6 || height <= 1e-6 || segs < 4 || rings < 3 {
		return
	}
	angleSpan := endAngle - startAngle
	if math.Abs(angleSpan) < 1e-6 {
		return
	}
	ptNorm := func(phi, theta float64) (mcthVec3, mcthVec3) {
		cp, sp := math.Cos(phi), math.Sin(phi)
		ct, st := math.Cos(theta), math.Sin(theta)
		p := mcthVec3{
			x: cx + radius*cp*ct,
			y: yBase + height*sp,
			z: cz + radius*cp*st,
		}
		// Ellipsoid outward normal.
		n := mcthUnit(mcthVec3{
			x: (cp * ct) / radius,
			y: sp / height,
			z: (cp * st) / radius,
		})
		return p, n
	}

	for r := 0; r < rings; r++ {
		phi0 := (math.Pi * 0.5) * float64(r) / float64(rings)
		phi1 := (math.Pi * 0.5) * float64(r+1) / float64(rings)
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		for s := 0; s < segs; s++ {
			t0 := startAngle + angleSpan*float64(s)/float64(segs)
			t1 := startAngle + angleSpan*float64(s+1)/float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			p00, n00 := ptNorm(phi0, t0)
			p10, n10 := ptNorm(phi0, t1)
			p11, n11 := ptNorm(phi1, t1)
			p01, n01 := ptNorm(phi1, t0)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)

			// Winding for outward normal when theta increases from +X toward +Z (clockwise from +Y):
			// (p01 - p00) x (p10 - p00) points outward.
			m.AddTri(va, vd, vc)
			if r < rings-1 {
				m.AddTri(va, vc, vb)
			}
		}
	}
}

// mcthAddArchRib builds a segmented pointed or rounded stone arch rib in the XY plane (facingZ=true) or ZY plane (facingZ=false).
func mcthAddArchRib(m *mcthSubmesh, cx, yBase, cz, span, archH, radius float64, facingZ, pointed bool, segs int) {
	if span <= 1e-6 || archH <= 1e-6 || radius <= 1e-6 {
		return
	}
	if segs < 6 {
		segs = 6
	}
	halfSpan := span * 0.5
	pts := make([]mcthVec3, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs) // 0..1
		var u, v float64
		if pointed {
			if t <= 0.5 {
				s := t * 2.0
				a := s * (math.Pi * 0.5)
				u = -halfSpan * math.Cos(a)
				v = archH * math.Pow(math.Sin(a), 0.78)
			} else {
				s := (1.0 - t) * 2.0
				a := s * (math.Pi * 0.5)
				u = halfSpan * math.Cos(a)
				v = archH * math.Pow(math.Sin(a), 0.78)
			}
		} else {
			a := math.Pi * (1.0 - t)
			u = halfSpan * math.Cos(a)
			v = archH * math.Sin(a)
		}
		if facingZ {
			pts[i] = mcthVec3{cx + u, yBase + v, cz}
		} else {
			pts[i] = mcthVec3{cx, yBase + v, cz + u}
		}
	}
	for i := 0; i < segs; i++ {
		mcthAddCylinder(m, pts[i], pts[i+1], radius, radius, 6, 0, true, i == 0, i == segs-1)
	}
}

// mcthAddFinialCross places a slender iron cross finial at (cx, yBase, cz) reaching yBase + h.
func mcthAddFinialCross(trim *mcthSubmesh, cx, yBase, cz, h float64) {
	if h <= 1e-6 {
		return
	}
	r := math.Max(0.045, h*0.045)
	mcthAddCylinder(trim, mcthVec3{cx, yBase, cz}, mcthVec3{cx, yBase + h, cz}, r*1.2, r*0.7, 6, 0, true, true, true)
	armY := yBase + h*0.66
	armHalf := h * 0.28
	mcthAddCylinder(trim, mcthVec3{cx - armHalf, armY, cz}, mcthVec3{cx + armHalf, armY, cz}, r*0.8, r*0.8, 6, 0, true, true, true)
	mcthAddCylinder(trim, mcthVec3{cx, armY, cz - armHalf*0.55}, mcthVec3{cx, armY, cz + armHalf*0.55}, r*0.7, r*0.7, 6, 0, true, true, true)
}

// mcthAddRidgeCrest places gothic iron cresting finials along a roof ridge.
func mcthAddRidgeCrest(trim *mcthSubmesh, cx, yRidge, c0, c1, h float64, alongZ bool) {
	span := math.Abs(c1 - c0)
	if span < 0.5 || h <= 1e-4 {
		return
	}
	count := int(span/1.6) + 1
	if count < 2 {
		count = 2
	}
	if alongZ {
		mcthAddBox(trim, cx, yRidge+h*0.18, 0.5*(c0+c1), h*0.18, h*0.26, span)
		for i := 0; i < count; i++ {
			t := float64(i) / float64(count-1)
			z := c0 + (c1-c0)*t
			mcthAddSpire(trim, cx, yRidge+h*0.28, z, h*0.14, h*0.72, 4, math.Pi/4.0)
		}
		return
	}
	mcthAddBox(trim, 0.5*(c0+c1), yRidge+h*0.18, cx, span, h*0.26, h*0.18)
	for i := 0; i < count; i++ {
		t := float64(i) / float64(count-1)
		x := c0 + (c1-c0)*t
		mcthAddSpire(trim, x, yRidge+h*0.28, cx, h*0.14, h*0.72, 4, math.Pi/4.0)
	}
}

// mcthAddRoseWindow places a circular rose window facing +Z or -Z with stone surround, stained glass, and radial tracery.
func mcthAddRoseWindow(stone, glass, trim *mcthSubmesh, cx, cy, cz, radius, depth float64, segs int, shattered bool, rng *mcthRNG) {
	if radius <= 1e-4 {
		return
	}
	if segs < 8 {
		segs = 8
	}
	ringSegs := segs
	ringThick := radius * 0.16
	// Outer stone ring made of segmented stone blocks.
	for s := 0; s < ringSegs; s++ {
		if shattered && rng.Float64() < 0.34 {
			continue
		}
		a0 := 2.0 * math.Pi * float64(s) / float64(ringSegs)
		a1 := 2.0 * math.Pi * float64(s+1) / float64(ringSegs)
		p0 := mcthVec3{cx + radius*math.Cos(a0), cy + radius*math.Sin(a0), cz}
		p1 := mcthVec3{cx + radius*math.Cos(a1), cy + radius*math.Sin(a1), cz}
		mcthAddCylinder(stone, p0, p1, ringThick, ringThick, 6, 0, true, true, true)
	}

	// Stained-glass disk (or remaining glass wedges if shattered).
	glassR := radius * 0.88
	if !shattered {
		mcthAddCylinder(glass, mcthVec3{cx, cy, cz - depth*0.35}, mcthVec3{cx, cy, cz + depth*0.22}, glassR, glassR, ringSegs, 0, false, true, true)
	} else {
		for s := 0; s < ringSegs; s++ {
			if rng.Float64() < 0.65 {
				continue
			}
			a0 := 2.0 * math.Pi * float64(s) / float64(ringSegs)
			a1 := 2.0 * math.Pi * float64(s+1) / float64(ringSegs)
			rIn := glassR * (0.35 + rng.Float64()*0.35)
			p0 := mcthVec3{cx + rIn*math.Cos(a0), cy + rIn*math.Sin(a0), cz + depth*0.1}
			p1 := mcthVec3{cx + glassR*math.Cos(a0), cy + glassR*math.Sin(a0), cz + depth*0.1}
			p2 := mcthVec3{cx + glassR*math.Cos(a1), cy + glassR*math.Sin(a1), cz + depth*0.1}
			glass.AddFlatTri(p0, p1, p2, mcthVec3{0, 0, 1}, 0.5, 0.5, 1, 0, 1, 1)
			glass.AddFlatTri(p0, p2, p1, mcthVec3{0, 0, -1}, 0.5, 0.5, 1, 1, 1, 0)
		}
	}

	// Radial iron/stone mullions and inner wheel hub.
	spokes := 12
	if ringSegs < 12 {
		spokes = 8
	}
	spokeR := radius * 0.042
	for s := 0; s < spokes; s++ {
		if shattered && rng.Float64() < 0.48 {
			continue
		}
		a := 2.0 * math.Pi * float64(s) / float64(spokes)
		endScale := 0.92
		if shattered {
			endScale = 0.45 + rng.Float64()*0.45
		}
		p0 := mcthVec3{cx, cy, cz + depth*0.26}
		p1 := mcthVec3{cx + radius*endScale*math.Cos(a), cy + radius*endScale*math.Sin(a), cz + depth*0.26}
		mcthAddCylinder(trim, p0, p1, spokeR, spokeR, 6, 0, true, true, true)
	}
	if !shattered {
		mcthAddCylinder(trim, mcthVec3{cx, cy, cz - depth*0.25}, mcthVec3{cx, cy, cz + depth*0.32}, radius*0.22, radius*0.22, 10, 0, false, true, true)
	}
}

// mcthAddLancetWindow places a framed stained-glass lancet or rounded window on a wall facing X or Z.
func mcthAddLancetWindow(stone, glass, trim *mcthSubmesh, cx, yBase, cz, w, h, depth float64, facingX, pointed, intact bool) {
	if w <= 1e-4 || h <= 1e-4 {
		return
	}
	frameT := math.Max(0.14, w*0.12)
	archH := w * 0.52
	if pointed {
		archH = w * 0.72
	}
	rectH := math.Max(h*0.45, h-archH)

	if facingX {
		// Window lies in YZ plane, protruding along X.
		mcthAddBox(stone, cx, yBase+frameT*0.5, cz, depth*1.2, frameT, w+frameT*2)
		mcthAddBox(stone, cx, yBase+rectH*0.5, cz-w*0.5-frameT*0.45, depth, rectH, frameT)
		mcthAddBox(stone, cx, yBase+rectH*0.5, cz+w*0.5+frameT*0.45, depth, rectH, frameT)
		mcthAddArchRib(stone, cx, yBase+rectH, cz, w+frameT, archH, frameT*0.65, false, pointed, 8)
		if intact {
			mcthAddBox(glass, cx, yBase+rectH*0.5+archH*0.18, cz, depth*0.45, rectH+archH*0.36, w*0.92)
			// Central vertical mullion + transom.
			mcthAddBox(trim, cx, yBase+rectH*0.5+archH*0.2, cz, depth*0.65, rectH+archH*0.4, frameT*0.45)
			mcthAddBox(trim, cx, yBase+rectH*0.55, cz, depth*0.65, frameT*0.42, w*0.92)
		}
		return
	}

	// Window lies in XY plane, protruding along Z.
	mcthAddBox(stone, cx, yBase+frameT*0.5, cz, w+frameT*2, frameT, depth*1.2)
	mcthAddBox(stone, cx-w*0.5-frameT*0.45, yBase+rectH*0.5, cz, frameT, rectH, depth)
	mcthAddBox(stone, cx+w*0.5+frameT*0.45, yBase+rectH*0.5, cz, frameT, rectH, depth)
	mcthAddArchRib(stone, cx, yBase+rectH, cz, w+frameT, archH, frameT*0.65, true, pointed, 8)
	if intact {
		mcthAddBox(glass, cx, yBase+rectH*0.5+archH*0.18, cz, w*0.92, rectH+archH*0.36, depth*0.45)
		mcthAddBox(trim, cx, yBase+rectH*0.5+archH*0.2, cz, frameT*0.45, rectH+archH*0.4, depth*0.65)
		mcthAddBox(trim, cx, yBase+rectH*0.55, cz, w*0.92, frameT*0.42, depth*0.65)
	}
}

// mcthAddPortal builds a recessed arched cathedral portal facing +Z with stepped jambs and dark timber doors.
func mcthAddPortal(stone, trim *mcthSubmesh, cx, yBase, cz, w, h, depth float64, pointed bool, segs int, openBroken bool) {
	archH := w * 0.50
	if pointed {
		archH = w * 0.68
	}
	jambH := math.Max(h*0.45, h-archH)

	// Stepped outer stone surround (3 recessed orders).
	for step := 0; step < 3; step++ {
		s := float64(step)
		sw := w + (2-s)*0.55
		sh := jambH + (2-s)*0.12
		sz := cz + (2-s)*depth*0.26
		jambW := 0.34
		mcthAddBox(stone, cx-sw*0.5-jambW*0.4, yBase+sh*0.5, sz, jambW, sh, depth*0.38)
		mcthAddBox(stone, cx+sw*0.5+jambW*0.4, yBase+sh*0.5, sz, jambW, sh, depth*0.38)
		mcthAddArchRib(stone, cx, yBase+sh, sz, sw+jambW*0.8, archH+0.18*(2-s), jambW*0.55, true, pointed, segs/2+4)
	}

	// Gable hood over pointed portal.
	if pointed {
		mcthAddBox(stone, cx, yBase+jambH+archH+0.45, cz+depth*0.42, w*0.22, 0.9, depth*0.36)
	}

	// Dark timber double doors.
	if !openBroken {
		mcthAddBox(trim, cx, yBase+jambH*0.5, cz-depth*0.05, w*0.92, jambH, depth*0.28)
		// Central trumeau stone pillar + iron hinge bands.
		mcthAddBox(stone, cx, yBase+jambH*0.5, cz+depth*0.10, w*0.10, jambH, depth*0.24)
		for _, frac := range []float64{0.25, 0.52, 0.78} {
			mcthAddBox(trim, cx, yBase+jambH*frac, cz+depth*0.14, w*0.88, 0.14, 0.10)
		}
	} else {
		// One weathered door slab hanging askew.
		mcthAddBoxRotatedY(trim, cx-w*0.25, yBase+jambH*0.46, cz+depth*0.18, w*0.42, jambH*0.92, depth*0.22, 0.42)
	}
}

// mcthAddFlyingButtress places an outer stone buttress pier with pinnacle and an inclined flying arch leaping to the nave clerestory.
func mcthAddFlyingButtress(stone, trim *mcthSubmesh, sideSign, xClerestory, xOuter, yBase, yWallTop, z, thickness float64, doubleTier bool, spiked bool) {
	pierW := thickness * 1.45
	pierH := yWallTop * 0.88
	pierX := xOuter * sideSign

	// Outer vertical buttress pier (stepped).
	mcthAddBox(stone, pierX, yBase+pierH*0.28, z, pierW*1.25, pierH*0.56, thickness*1.25)
	mcthAddBox(stone, pierX, yBase+pierH*0.72, z, pierW*0.96, pierH*0.48, thickness*0.98)

	// Pinnacle spirelet atop pier.
	pinH := math.Max(1.6, yWallTop*0.22)
	mcthAddSpire(stone, pierX, yBase+pierH, z, pierW*0.56, pinH, 4, math.Pi/4.0)
	if spiked {
		mcthAddFinialCross(trim, pierX, yBase+pierH+pinH*0.92, z, pinH*0.45)
	}

	// Flying arch strut(s) leaping from outer pier to clerestory wall.
	addFlyer := func(yOuter, yInner float64) {
		p0 := mcthVec3{pierX, yOuter, z}
		p1 := mcthVec3{xClerestory * sideSign, yInner, z}
		mid := mcthVec3{0.5 * (p0.x + p1.x), 0.5*(p0.y+p1.y) + thickness*0.65, z}
		r := thickness * 0.36
		mcthAddCylinder(stone, p0, mid, r, r, 6, 0, true, true, true)
		mcthAddCylinder(stone, mid, p1, r, r, 6, 0, true, true, true)
	}
	addFlyer(yBase+pierH*0.78, yWallTop*0.92)
	if doubleTier {
		addFlyer(yBase+pierH*0.54, yWallTop*0.68)
	}
}

// mcthAddApse builds an east choir apse extending toward -Z from zStart.
func mcthAddApse(stone, roof, glass, trim *mcthSubmesh, cx, yBase, zStart, radius, wallH, roofH float64, segs int, pointed, semiDome bool) {
	if radius <= 1e-4 || wallH <= 1e-4 {
		return
	}
	apseSegs := segs / 2
	if apseSegs < 5 {
		apseSegs = 5
	}
	// Semicircular/polygonal wall around -Z (theta from pi to 2*pi).
	for s := 0; s < apseSegs; s++ {
		a0 := math.Pi + math.Pi*float64(s)/float64(apseSegs)
		a1 := math.Pi + math.Pi*float64(s+1)/float64(apseSegs)
		am := 0.5 * (a0 + a1)
		x0, z0 := cx+radius*math.Cos(a0), zStart+radius*math.Sin(a0)
		x1, z1 := cx+radius*math.Cos(a1), zStart+radius*math.Sin(a1)
		chord := math.Hypot(x1-x0, z1-z0)
		mx, mz := 0.5*(x0+x1), 0.5*(z0+z1)
		wallThick := math.Max(0.45, radius*0.14)
		rot := math.Atan2(z1-z0, x1-x0)
		mcthAddBoxRotatedY(stone, mx, yBase+wallH*0.5, mz, chord+wallThick*0.4, wallH, wallThick, -rot)

		// Outer pilaster at each apse vertex.
		mcthAddBoxRotatedY(stone, x0, yBase+wallH*0.5, z0, wallThick*0.9, wallH*1.02, wallThick*1.1, -(a0 - math.Pi*0.5))

		// Apse lancet window pane.
		wx := cx + (radius+wallThick*0.25)*math.Cos(am)
		wz := zStart + (radius+wallThick*0.25)*math.Sin(am)
		mcthAddBoxRotatedY(glass, wx, yBase+wallH*0.56, wz, chord*0.46, wallH*0.48, wallThick*0.4, -rot)
		mcthAddBoxRotatedY(trim, wx, yBase+wallH*0.56, wz, chord*0.08, wallH*0.48, wallThick*0.55, -rot)
	}

	// Solid core infill so apse is never hollow from above or inside.
	mcthAddCylinder(stone, mcthVec3{cx, yBase, zStart}, mcthVec3{cx, yBase + wallH, zStart}, radius*0.95, radius*0.95, apseSegs*2, 0, true, true, true)

	if semiDome {
		mcthAddDome(roof, cx, yBase+wallH, zStart, radius*1.05, roofH, apseSegs, 6, math.Pi, 2.0*math.Pi)
	} else {
		// Conical roof over apse.
		mcthAddSpire(roof, cx, yBase+wallH, zStart, radius*1.08, roofH, apseSegs*2, 0)
		if pointed {
			mcthAddFinialCross(trim, cx, yBase+wallH+roofH*0.96, zStart, roofH*0.32)
		}
	}
}

// mcthBuildGothic builds a classic French/English Gothic cruciform limestone cathedral with twin west bell towers,
// pointed spires, crossing flèche, rose window, recessed pointed portals, flying buttresses, and steep slate roof.
func mcthBuildGothic(cfg mcthNormalizedOpts, rng *mcthRNG, stone, roof, glass, trim *mcthSubmesh) {
	L := cfg.length
	W := cfg.width
	naveH := cfg.naveHeight
	spireH := cfg.spireHeight
	bays := cfg.bays
	segs := cfg.segments

	plinthH := math.Max(0.6, naveH*0.045)
	naveW := W * 0.48
	aisleW := (W - naveW) * 0.5
	aisleH := naveH * 0.54
	roofH := naveW * 0.72
	transeptZ := -L * 0.10
	transeptSpan := W * 1.42
	transeptDepth := math.Min(L*0.24, naveW*1.05)

	// Stepped plinth grounded at Y = 0.
	mcthAddBox(stone, 0, plinthH*0.5, 0, W*1.12, plinthH, L*1.04)
	mcthAddBox(stone, 0, plinthH*0.5, transeptZ, transeptSpan*1.06, plinthH, transeptDepth*1.18)

	// Main central nave clerestory mass + side aisles.
	naveZ0 := -L * 0.40
	naveZ1 := L * 0.42
	naveLen := naveZ1 - naveZ0
	naveCenterZ := 0.5 * (naveZ0 + naveZ1)

	mcthAddBox(stone, 0, plinthH+naveH*0.5, naveCenterZ, naveW, naveH, naveLen)
	mcthAddGableRoof(roof, stone, 0, plinthH+naveH, naveCenterZ, naveW*1.06, naveLen*1.01, roofH, true)
	mcthAddRidgeCrest(trim, 0, plinthH+naveH+roofH, naveZ0+0.6, naveZ1-0.6, math.Max(0.55, roofH*0.14), true)

	// Side aisles + lean-to slate roofs.
	for _, sign := range []float64{-1, 1} {
		ax := sign * (naveW*0.5 + aisleW*0.5)
		mcthAddBox(stone, ax, plinthH+aisleH*0.5, naveCenterZ, aisleW, aisleH, naveLen*0.92)
		mcthAddLeanToRoof(roof, sign*naveW*0.5, sign*(naveW*0.5+aisleW*1.04), plinthH+aisleH, plinthH+aisleH+aisleW*0.42, naveZ0+naveLen*0.04, naveZ1-naveLen*0.04)
	}

	// Transept arms + gable roofs + transept rose windows.
	mcthAddBox(stone, 0, plinthH+naveH*0.5, transeptZ, transeptSpan, naveH, transeptDepth)
	mcthAddGableRoof(roof, stone, 0, plinthH+naveH, transeptZ, transeptDepth*1.06, transeptSpan*1.02, roofH*0.96, false)
	mcthAddRidgeCrest(trim, transeptZ, plinthH+naveH+roofH*0.96, -transeptSpan*0.47, transeptSpan*0.47, math.Max(0.5, roofH*0.13), false)

	for _, sign := range []float64{-1, 1} {
		tx := sign * (transeptSpan*0.5 + 0.15)
		mcthAddLancetWindow(stone, glass, trim, tx, plinthH+naveH*0.36, transeptZ, transeptDepth*0.38, naveH*0.48, 0.55, true, true, true)
	}

	// Lateral nave bays: clerestory lancets, aisle windows, and flying buttresses.
	baySpan := (naveLen * 0.80) / float64(bays)
	for i := 0; i < bays; i++ {
		z := naveZ0 + naveLen*0.10 + (float64(i)+0.5)*baySpan
		if math.Abs(z-transeptZ) < transeptDepth*0.55 {
			continue
		}
		for _, sign := range []float64{-1, 1} {
			// Clerestory lancet window.
			mcthAddLancetWindow(stone, glass, trim, sign*(naveW*0.5+0.12), plinthH+aisleH+naveH*0.08, z, baySpan*0.42, naveH*0.34, 0.45, true, true, true)
			// Aisle lancet window.
			mcthAddLancetWindow(stone, glass, trim, sign*(W*0.5+0.10), plinthH+aisleH*0.24, z, baySpan*0.40, aisleH*0.56, 0.42, true, true, true)

			if cfg.buttresses {
				bz := z - baySpan*0.5
				if math.Abs(bz-transeptZ) >= transeptDepth*0.55 {
					mcthAddFlyingButtress(stone, trim, sign, naveW*0.5, W*0.5+0.85, plinthH, plinthH+naveH, bz, math.Max(0.45, baySpan*0.13), false, false)
				}
			}
		}
	}

	// Polygonal east apse with conical slate roof.
	mcthAddApse(stone, roof, glass, trim, 0, plinthH, naveZ0, naveW*0.52, naveH*0.86, roofH*1.12, segs, true, false)

	// West facade block + twin towering bell towers with pointed spires.
	facadeZ := naveZ1
	towerW := W * 0.27
	towerX := W*0.5 - towerW*0.46
	towerShaftH := math.Max(naveH*1.28, spireH*0.56)
	spireConeH := spireH - plinthH - towerShaftH
	if spireConeH < naveH*0.25 {
		towerShaftH = (spireH - plinthH) * 0.62
		spireConeH = spireH - plinthH - towerShaftH
	}
	crossH := math.Min(spireConeH*0.16, 2.2)
	actualConeH := spireConeH - crossH*0.92

	// Central facade screen wall between towers.
	mcthAddBox(stone, 0, plinthH+naveH*0.58, facadeZ, W*0.48, naveH*1.16, towerW*0.62)

	// Twin west towers.
	for _, sign := range []float64{-1, 1} {
		tx := sign * towerX
		// Lower solid tower base.
		mcthAddBox(stone, tx, plinthH+towerShaftH*0.34, facadeZ, towerW*1.04, towerShaftH*0.68, towerW*1.04)
		// Belfry stage with stringcourse ledge.
		mcthAddBox(stone, tx, plinthH+towerShaftH*0.68, facadeZ, towerW*1.10, 0.45, towerW*1.10)
		mcthAddBox(stone, tx, plinthH+towerShaftH*0.84, facadeZ, towerW*0.94, towerShaftH*0.32, towerW*0.94)
		// Belfry louver windows on front and outer faces.
		belfryY := plinthH + towerShaftH*0.72
		mcthAddLancetWindow(stone, trim, trim, tx, belfryY, facadeZ+towerW*0.48, towerW*0.34, towerShaftH*0.22, 0.40, false, true, true)
		mcthAddLancetWindow(stone, trim, trim, tx+sign*towerW*0.48, belfryY, facadeZ, towerW*0.34, towerShaftH*0.22, 0.40, true, true, true)

		// Four corner pinnacles around spire base.
		for _, px := range []float64{-1, 1} {
			for _, pz := range []float64{-1, 1} {
				mcthAddSpire(stone, tx+px*towerW*0.42, plinthH+towerShaftH, facadeZ+pz*towerW*0.42, towerW*0.12, actualConeH*0.26, 4, math.Pi/4.0)
			}
		}

		// Octagonal pointed spire + iron cross reaching exact spireH.
		mcthAddSpire(roof, tx, plinthH+towerShaftH, facadeZ, towerW*0.47, actualConeH, 8, math.Pi/8.0)
		mcthAddFinialCross(trim, tx, plinthH+towerShaftH+actualConeH-crossH*0.08, facadeZ, crossH)
	}

	// West facade recessed triple pointed portals.
	portalZ := facadeZ + towerW*0.32
	mcthAddPortal(stone, trim, 0, plinthH, portalZ, naveW*0.34, naveH*0.40, 1.4, true, segs, false)
	for _, sign := range []float64{-1, 1} {
		mcthAddPortal(stone, trim, sign*towerX, plinthH, facadeZ+towerW*0.52, towerW*0.44, naveH*0.28, 1.0, true, segs, false)
	}

	// Grand circular west rose window.
	roseR := math.Min(naveW*0.25, naveH*0.19)
	mcthAddRoseWindow(stone, glass, trim, 0, plinthH+naveH*0.66, portalZ+0.15, roseR, 0.65, segs, false, rng)

	// Central crossing flèche needle spire.
	flecheBaseY := plinthH + naveH + roofH*0.88
	flecheH := math.Max(4.0, (spireH-flecheBaseY)*0.82)
	mcthAddCylinder(stone, mcthVec3{0, flecheBaseY - 0.5, transeptZ}, mcthVec3{0, flecheBaseY + flecheH*0.24, transeptZ}, naveW*0.11, naveW*0.09, 8, math.Pi/8.0, true, true, true)
	mcthAddSpire(roof, 0, flecheBaseY+flecheH*0.24, transeptZ, naveW*0.095, flecheH*0.64, 8, math.Pi/8.0)
	mcthAddFinialCross(trim, 0, flecheBaseY+flecheH*0.85, transeptZ, flecheH*0.15)
}

// mcthBuildRomanesque builds a heavy rounded-arch stone abbey basilica with thick buttressed walls,
// central square lantern tower, semicircular apse, and stout stair turrets.
func mcthBuildRomanesque(cfg mcthNormalizedOpts, rng *mcthRNG, stone, roof, glass, trim *mcthSubmesh) {
	L := cfg.length
	W := cfg.width
	naveH := cfg.naveHeight
	spireH := cfg.spireHeight
	bays := cfg.bays
	segs := cfg.segments

	plinthH := math.Max(0.75, naveH*0.055)
	naveW := W * 0.54
	aisleW := (W - naveW) * 0.5
	aisleH := naveH * 0.56
	roofH := naveW * 0.42 // Broader, lower-pitched Romanesque roof.
	transeptZ := -L * 0.08
	transeptSpan := W * 1.36
	transeptDepth := math.Min(L*0.26, naveW*0.95)

	// Heavy plinth.
	mcthAddBox(stone, 0, plinthH*0.5, 0, W*1.12, plinthH, L*1.04)
	mcthAddBox(stone, 0, plinthH*0.5, transeptZ, transeptSpan*1.06, plinthH, transeptDepth*1.16)

	naveZ0 := -L * 0.36
	naveZ1 := L * 0.44
	naveLen := naveZ1 - naveZ0
	naveCenterZ := 0.5 * (naveZ0 + naveZ1)

	// Thick stone nave + lower-pitched roof.
	mcthAddBox(stone, 0, plinthH+naveH*0.5, naveCenterZ, naveW, naveH, naveLen)
	mcthAddGableRoof(roof, stone, 0, plinthH+naveH, naveCenterZ, naveW*1.06, naveLen*1.01, roofH, true)

	// Side aisles.
	for _, sign := range []float64{-1, 1} {
		ax := sign * (naveW*0.5 + aisleW*0.5)
		mcthAddBox(stone, ax, plinthH+aisleH*0.5, naveCenterZ, aisleW, aisleH, naveLen*0.94)
		mcthAddLeanToRoof(roof, sign*naveW*0.5, sign*(naveW*0.5+aisleW*1.05), plinthH+aisleH, plinthH+aisleH+aisleW*0.32, naveZ0+naveLen*0.03, naveZ1-naveLen*0.03)
	}

	// Transept.
	mcthAddBox(stone, 0, plinthH+naveH*0.5, transeptZ, transeptSpan, naveH, transeptDepth)
	mcthAddGableRoof(roof, stone, 0, plinthH+naveH, transeptZ, transeptDepth*1.06, transeptSpan*1.01, roofH*0.95, false)

	// Thick wall buttress pilasters & rounded-arch windows along bays.
	baySpan := (naveLen * 0.82) / float64(bays)
	for i := 0; i < bays; i++ {
		z := naveZ0 + naveLen*0.09 + (float64(i)+0.5)*baySpan
		if math.Abs(z-transeptZ) < transeptDepth*0.56 {
			continue
		}
		for _, sign := range []float64{-1, 1} {
			mcthAddLancetWindow(stone, glass, trim, sign*(naveW*0.5+0.12), plinthH+aisleH+naveH*0.10, z, baySpan*0.36, naveH*0.26, 0.45, true, false, true)
			mcthAddLancetWindow(stone, glass, trim, sign*(W*0.5+0.10), plinthH+aisleH*0.28, z, baySpan*0.34, aisleH*0.44, 0.45, true, false, true)
			if cfg.buttresses {
				bz := z - baySpan*0.5
				if math.Abs(bz-transeptZ) >= transeptDepth*0.56 {
					// Stout flat Romanesque wall pilaster buttress.
					mcthAddBox(stone, sign*(W*0.5+0.42), plinthH+aisleH*0.52, bz, 0.85, aisleH*1.04, math.Max(0.65, baySpan*0.18))
					mcthAddBox(stone, sign*(naveW*0.5+0.32), plinthH+naveH*0.50, bz, 0.65, naveH*0.98, math.Max(0.55, baySpan*0.15))
				}
			}
		}
	}

	// Prominent semicircular east apse with semi-dome roof.
	mcthAddApse(stone, roof, glass, trim, 0, plinthH, naveZ0, naveW*0.54, naveH*0.82, naveW*0.42, segs, false, true)

	// Massive central square crossing lantern tower reaching spireH.
	lanternW := math.Min(naveW, transeptDepth) * 1.02
	lanternBaseY := plinthH + naveH
	lanternAvailH := spireH - lanternBaseY
	if lanternAvailH < 4.0 {
		lanternAvailH = 4.0
	}
	crossH := math.Min(lanternAvailH*0.14, 2.0)
	pyramidH := lanternAvailH * 0.34
	lanternWallH := lanternAvailH - pyramidH - crossH*0.92
	if lanternWallH < 2.0 {
		lanternWallH = lanternAvailH * 0.50
		pyramidH = lanternAvailH - lanternWallH - crossH*0.92
	}

	mcthAddBox(stone, 0, lanternBaseY+lanternWallH*0.5, transeptZ, lanternW, lanternWallH, lanternW)
	// Cornice collar around lantern tower.
	mcthAddBox(stone, 0, lanternBaseY+lanternWallH, transeptZ, lanternW*1.08, 0.5, lanternW*1.08)
	// Rounded belfry windows on all 4 sides of the lantern tower.
	winY := lanternBaseY + lanternWallH*0.36
	for _, sign := range []float64{-1, 1} {
		mcthAddLancetWindow(stone, glass, trim, sign*(lanternW*0.5+0.12), winY, transeptZ, lanternW*0.26, lanternWallH*0.46, 0.42, true, false, true)
		mcthAddLancetWindow(stone, glass, trim, 0, winY, transeptZ+sign*(lanternW*0.5+0.12), lanternW*0.26, lanternWallH*0.46, 0.42, false, false, true)
	}
	// Pyramidal roof + finial cross.
	mcthAddSpire(roof, 0, lanternBaseY+lanternWallH+0.25, transeptZ, lanternW*0.76, pyramidH-0.25, 4, math.Pi/4.0)
	mcthAddFinialCross(trim, 0, lanternBaseY+lanternWallH+pyramidH-crossH*0.08, transeptZ, crossH)

	// West facade: heavy rounded portal, oculus window, and twin stout round corner stair turrets.
	mcthAddPortal(stone, trim, 0, plinthH, naveZ1+0.2, naveW*0.36, naveH*0.36, 1.3, false, segs, false)
	mcthAddRoseWindow(stone, glass, trim, 0, plinthH+naveH*0.68, naveZ1+0.25, math.Min(naveW*0.18, naveH*0.15), 0.55, segs, false, rng)

	turretR := W * 0.11
	turretH := naveH * 1.18
	for _, sign := range []float64{-1, 1} {
		tx := sign * (W*0.5 - turretR*0.3)
		mcthAddCylinder(stone, mcthVec3{tx, plinthH, naveZ1}, mcthVec3{tx, plinthH + turretH, naveZ1}, turretR, turretR*0.95, segs, 0, false, true, true)
		mcthAddSpire(roof, tx, plinthH+turretH, naveZ1, turretR*1.08, turretR*2.2, segs, 0)
	}
}

// mcthBuildByzantine builds a grand central pendentive copper/gold domed cathedral flanked by
// cascading half-domes and four slender corner minarets/turrets.
func mcthBuildByzantine(cfg mcthNormalizedOpts, rng *mcthRNG, stone, roof, glass, trim *mcthSubmesh) {
	L := cfg.length
	W := cfg.width
	naveH := cfg.naveHeight
	spireH := cfg.spireHeight
	bays := cfg.bays
	segs := cfg.segments

	plinthH := math.Max(0.7, naveH*0.05)
	bodyW := W
	bodyL := L * 0.84
	mcthAddBox(stone, 0, plinthH*0.5, 0, bodyW*1.12, plinthH, L*1.02)

	// Main basilica hall block + side gallery blocks.
	mcthAddBox(stone, 0, plinthH+naveH*0.44, 0, bodyW, naveH*0.88, bodyL)
	// Upper square pendentive base platform supporting the central dome.
	squareSpan := math.Min(bodyW, bodyL) * 0.72
	mcthAddBox(stone, 0, plinthH+naveH*0.96, 0, squareSpan, naveH*0.24, squareSpan)

	// Corner heavy buttress piers if enabled.
	if cfg.buttresses {
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mcthAddBox(stone, sx*(bodyW*0.5+0.55), plinthH+naveH*0.42, sz*(bodyL*0.26), 1.1, naveH*0.84, 1.5)
			}
		}
	}

	// Lateral arched gallery windows.
	baySpan := (bodyL * 0.72) / float64(bays)
	for i := 0; i < bays; i++ {
		z := -bodyL*0.36 + (float64(i)+0.5)*baySpan
		for _, sign := range []float64{-1, 1} {
			mcthAddLancetWindow(stone, glass, trim, sign*(bodyW*0.5+0.12), plinthH+naveH*0.18, z, baySpan*0.42, naveH*0.32, 0.42, true, false, true)
			mcthAddLancetWindow(stone, glass, trim, sign*(bodyW*0.5+0.12), plinthH+naveH*0.56, z, baySpan*0.38, naveH*0.22, 0.40, true, false, true)
		}
	}

	// Central cylindrical windowed drum + grand copper/gold dome reaching spireH.
	drumBaseY := plinthH + naveH*1.08
	domeAvailH := spireH - drumBaseY
	if domeAvailH < 4.0 {
		domeAvailH = 4.0
	}
	finialH := math.Min(domeAvailH*0.14, 2.4)
	drumH := domeAvailH * 0.24
	domeH := domeAvailH - drumH - finialH*0.92
	domeR := squareSpan * 0.46

	mcthAddCylinder(stone, mcthVec3{0, drumBaseY, 0}, mcthVec3{0, drumBaseY + drumH, 0}, domeR*1.03, domeR*1.02, segs, 0, false, true, true)
	// Ring of drum windows around the dome base.
	drumWins := segs
	if drumWins > 20 {
		drumWins = 20
	}
	for i := 0; i < drumWins; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(drumWins)
		wx := (domeR * 1.04) * math.Cos(a)
		wz := (domeR * 1.04) * math.Sin(a)
		mcthAddBoxRotatedY(glass, wx, drumBaseY+drumH*0.52, wz, domeR*0.22, drumH*0.56, 0.32, -a+math.Pi*0.5)
	}

	// Grand central dome + exterior ribs + finial.
	domeY := drumBaseY + drumH
	mcthAddDome(roof, 0, domeY, 0, domeR*1.04, domeH, segs, segs/2+4, 0, 2.0*math.Pi)
	mcthAddFinialCross(trim, 0, domeY+domeH-finialH*0.08, 0, finialH)

	// Flanking eastern and western cascading half-domes.
	halfDomeR := domeR * 0.72
	halfDomeH := domeH * 0.56
	halfDomeY := plinthH + naveH*0.86
	// East half-dome (-Z)
	mcthAddDome(roof, 0, halfDomeY, -squareSpan*0.48, halfDomeR, halfDomeH, segs/2+2, 6, math.Pi, 2.0*math.Pi)
	// West half-dome (+Z)
	mcthAddDome(roof, 0, halfDomeY, squareSpan*0.48, halfDomeR, halfDomeH, segs/2+2, 6, 0, math.Pi)

	// Smaller north/south exedra domes.
	for _, sign := range []float64{-1, 1} {
		mcthAddDome(roof, sign*squareSpan*0.54, plinthH+naveH*0.84, 0, domeR*0.32, domeH*0.32, segs/2+2, 5, 0, 2.0*math.Pi)
	}

	// Triple rounded-arch west narthex portal.
	narthexZ := bodyL * 0.5
	mcthAddPortal(stone, trim, 0, plinthH, narthexZ+0.2, bodyW*0.22, naveH*0.38, 1.2, false, segs, false)
	for _, sign := range []float64{-1, 1} {
		mcthAddPortal(stone, trim, sign*bodyW*0.28, plinthH, narthexZ+0.15, bodyW*0.14, naveH*0.28, 0.9, false, segs, false)
	}

	// Four slender corner minarets / turrets with cantilevered balconies and pointed conical caps.
	minaretR := math.Max(0.75, math.Min(bodyW, bodyL)*0.055)
	minaretShaftH := spireH * (0.72 + (rng.Float64()-0.5)*0.02)
	minaretCapH := spireH * 0.22
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mx := sx * (bodyW*0.5 + minaretR*0.85)
			mz := sz * (bodyL*0.5 + minaretR*0.55)
			// Square plinth base.
			mcthAddBox(stone, mx, plinthH+naveH*0.22, mz, minaretR*2.5, naveH*0.44, minaretR*2.5)
			// Slender cylindrical shaft.
			mcthAddCylinder(stone, mcthVec3{mx, plinthH + naveH*0.40, mz}, mcthVec3{mx, plinthH + minaretShaftH, mz}, minaretR, minaretR*0.82, segs, 0, false, true, true)
			// Two cantilevered stone balconies.
			for _, bf := range []float64{0.62, 0.88} {
				by := plinthH + minaretShaftH*bf
				mcthAddCylinder(stone, mcthVec3{mx, by, mz}, mcthVec3{mx, by + 0.55, mz}, minaretR*1.42, minaretR*1.48, segs, 0, false, true, true)
				mcthAddCylinder(trim, mcthVec3{mx, by + 0.55, mz}, mcthVec3{mx, by + 0.95, mz}, minaretR*1.46, minaretR*1.46, segs, 0, false, false, true)
			}
			// Pointed conical copper cap.
			mcthAddSpire(roof, mx, plinthH+minaretShaftH, mz, minaretR*0.92, minaretCapH, segs, 0)
			mcthAddFinialCross(trim, mx, plinthH+minaretShaftH+minaretCapH*0.95, mz, minaretCapH*0.22)
		}
	}
}

// mcthBuildRuined builds a roofless weathered Gothic cathedral shell with broken vault ribs,
// shattered rose window frame, one collapsed bell tower, and scattered deterministic rubble.
func mcthBuildRuined(cfg mcthNormalizedOpts, rng *mcthRNG, stone, roof, glass, trim *mcthSubmesh) {
	L := cfg.length
	W := cfg.width
	naveH := cfg.naveHeight
	spireH := cfg.spireHeight
	bays := cfg.bays
	segs := cfg.segments

	plinthH := math.Max(0.55, naveH*0.04)
	naveW := W * 0.50
	wallT := math.Max(0.85, naveW*0.09)
	naveZ0 := -L * 0.40
	naveZ1 := L * 0.42
	naveLen := naveZ1 - naveZ0

	// Cracked floor plinth grounded at Y = 0.
	mcthAddBox(stone, 0, plinthH*0.5, 0, W*1.08, plinthH, L*1.02)

	// Roofless side nave walls built bay-by-bay with jagged weathered heights.
	baySpan := naveLen / float64(bays)
	for i := 0; i < bays; i++ {
		z := naveZ0 + (float64(i)+0.5)*baySpan
		for _, sign := range []float64{-1, 1} {
			wx := sign * (naveW*0.5 - wallT*0.5)
			hFrac := 0.52 + rng.Float64()*0.44
			if i == bays-1 && sign > 0 {
				hFrac = 0.35 + rng.Float64()*0.25 // Lower near collapsed tower.
			}
			segH := naveH * hFrac
			mcthAddBox(stone, wx, plinthH+segH*0.5, z, wallT, segH, baySpan*0.96)

			// Partial empty/shattered lancet frames.
			if segH > naveH*0.62 {
				intactPane := rng.Float64() < 0.25
				mcthAddLancetWindow(stone, glass, trim, sign*(naveW*0.5+0.08), plinthH+naveH*0.18, z, baySpan*0.42, naveH*0.36, 0.45, true, true, intactPane)
			}

			// Remaining weathered flying buttresses (some broken).
			if cfg.buttresses && rng.Float64() > 0.25 {
				bz := z - baySpan*0.5
				mcthAddFlyingButtress(stone, trim, sign, naveW*0.5, W*0.5+0.65, plinthH, plinthH+segH, bz, math.Max(0.42, baySpan*0.12), false, false)
			}
		}

		// Transverse Gothic vault ribs across the open roofless nave: some intact, some broken mid-span.
		ribY := plinthH + naveH*0.68
		ribType := rng.Float64()
		if ribType < 0.45 {
			// Intact exposed stone vault rib.
			mcthAddArchRib(stone, 0, ribY, z, naveW-wallT, naveW*0.42, wallT*0.36, true, true, segs)
		} else if ribType < 0.85 {
			// Broken rib stubs jutting from left and right walls.
			for _, sign := range []float64{-1, 1} {
				stubLen := naveW * (0.16 + rng.Float64()*0.18)
				p0 := mcthVec3{sign * (naveW*0.5 - wallT*0.5), ribY, z}
				p1 := mcthVec3{sign * (naveW*0.5 - wallT*0.5 - stubLen), ribY + stubLen*0.75, z}
				mcthAddCylinder(stone, p0, p1, wallT*0.36, wallT*0.26, 6, 0, true, true, true)
			}
		}
	}

	// Ruined east apse wall segments (no roof).
	apseR := naveW * 0.50
	for s := 0; s < 5; s++ {
		a0 := math.Pi + math.Pi*float64(s)/5.0
		a1 := math.Pi + math.Pi*float64(s+1)/5.0
		x0, z0 := apseR*math.Cos(a0), naveZ0+apseR*math.Sin(a0)
		x1, z1 := apseR*math.Cos(a1), naveZ0+apseR*math.Sin(a1)
		h := naveH * (0.35 + rng.Float64()*0.45)
		rot := math.Atan2(z1-z0, x1-x0)
		mcthAddBoxRotatedY(stone, 0.5*(x0+x1), plinthH+h*0.5, 0.5*(z0+z1), math.Hypot(x1-x0, z1-z0), h, wallT, -rot)
	}

	// West facade screen wall with shattered rose window and broken portal.
	facadeZ := naveZ1
	towerW := W * 0.27
	towerX := W*0.5 - towerW*0.46
	mcthAddBox(stone, 0, plinthH+naveH*0.50, facadeZ, W*0.46, naveH*1.00, towerW*0.52)
	mcthAddPortal(stone, trim, 0, plinthH, facadeZ+towerW*0.28, naveW*0.34, naveH*0.38, 1.3, true, segs, true)

	roseR := math.Min(naveW*0.24, naveH*0.18)
	mcthAddRoseWindow(stone, glass, trim, 0, plinthH+naveH*0.64, facadeZ+towerW*0.30, roseR, 0.60, segs, true, rng)

	// Surviving -X west tower with weathered roof spire reaching spireH.
	towerShaftH := math.Max(naveH*1.20, spireH*0.58)
	spireConeH := spireH - plinthH - towerShaftH
	if spireConeH < naveH*0.20 {
		towerShaftH = (spireH - plinthH) * 0.65
		spireConeH = spireH - plinthH - towerShaftH
	}
	txSurv := -towerX
	mcthAddBox(stone, txSurv, plinthH+towerShaftH*0.5, facadeZ, towerW, towerShaftH, towerW)
	mcthAddSpire(roof, txSurv, plinthH+towerShaftH, facadeZ, towerW*0.46, spireConeH, 8, math.Pi/8.0)

	// Collapsed +X west tower stump with jagged stepped stones.
	txColl := towerX
	stumpH := naveH * (0.48 + rng.Float64()*0.18)
	mcthAddBox(stone, txColl, plinthH+stumpH*0.5, facadeZ, towerW, stumpH, towerW)
	for k := 0; k < 4; k++ {
		ox := (rng.Float64() - 0.5) * towerW * 0.65
		oz := (rng.Float64() - 0.5) * towerW * 0.65
		sh := 0.8 + rng.Float64()*2.2
		mcthAddBoxRotatedY(stone, txColl+ox, plinthH+stumpH+sh*0.5, facadeZ+oz, towerW*0.35, sh, towerW*0.35, rng.Float64()*0.3)
	}

	// Scattered deterministic rubble piles (around collapsed tower and along open nave floor), grounded >= 0.
	rubbleCount := 24 + bays*2
	for i := 0; i < rubbleCount; i++ {
		var rx, rz float64
		if i < rubbleCount/2 {
			// Cluster near collapsed tower.
			rx = txColl + (rng.Float64()-0.45)*towerW*2.2
			rz = facadeZ + (rng.Float64()-0.5)*towerW*2.4
		} else {
			// Scattered inside roofless nave and aisles.
			rx = (rng.Float64() - 0.5) * W * 0.88
			rz = naveZ0 + rng.Float64()*naveLen
		}
		sx := 0.45 + rng.Float64()*1.35
		sy := 0.30 + rng.Float64()*0.95
		sz := 0.45 + rng.Float64()*1.25
		baseY := plinthH
		if math.Abs(rx) > W*0.52 || rz > L*0.50 || rz < -L*0.50 {
			baseY = 0
		}
		mcthAddBoxRotatedY(stone, rx, baseY+sy*0.5, rz, sx, sy, sz, rng.Float64()*math.Pi)
	}
}

// mcthBuildSanctum builds a dark-slate fantasy gothic citadel cathedral with towering needle spires,
// glowing stained-glass lancet windows, double-tiered flying buttresses, and iron ridge crests.
func mcthBuildSanctum(cfg mcthNormalizedOpts, rng *mcthRNG, stone, roof, glass, trim *mcthSubmesh) {
	L := cfg.length
	W := cfg.width
	naveH := cfg.naveHeight
	spireH := cfg.spireHeight
	bays := cfg.bays
	segs := cfg.segments

	plinthH := math.Max(0.9, naveH*0.06)
	naveW := W * 0.44 // Slender soaring nave proportions.
	aisleW := (W - naveW) * 0.5
	aisleH := naveH * 0.52
	roofH := naveW * 1.05 // Razor-steep dark gothic pitch.
	transeptZ := -L * 0.08
	transeptSpan := W * 1.46
	transeptDepth := math.Min(L*0.22, naveW*1.02)

	// Dramatic two-tier dark slate plinth.
	mcthAddBox(stone, 0, plinthH*0.30, 0, W*1.18, plinthH*0.60, L*1.08)
	mcthAddBox(stone, 0, plinthH*0.80, 0, W*1.08, plinthH*0.40, L*1.02)
	mcthAddBox(stone, 0, plinthH*0.50, transeptZ, transeptSpan*1.08, plinthH, transeptDepth*1.20)

	naveZ0 := -L * 0.40
	naveZ1 := L * 0.42
	naveLen := naveZ1 - naveZ0
	naveCenterZ := 0.5 * (naveZ0 + naveZ1)

	// Nave + razor-steep slate roof + tall iron ridge crests.
	mcthAddBox(stone, 0, plinthH+naveH*0.5, naveCenterZ, naveW, naveH, naveLen)
	mcthAddGableRoof(roof, stone, 0, plinthH+naveH, naveCenterZ, naveW*1.08, naveLen*1.01, roofH, true)
	mcthAddRidgeCrest(trim, 0, plinthH+naveH+roofH, naveZ0+0.5, naveZ1-0.5, math.Max(0.9, roofH*0.22), true)

	// Side aisles.
	for _, sign := range []float64{-1, 1} {
		ax := sign * (naveW*0.5 + aisleW*0.5)
		mcthAddBox(stone, ax, plinthH+aisleH*0.5, naveCenterZ, aisleW, aisleH, naveLen*0.92)
		mcthAddLeanToRoof(roof, sign*naveW*0.5, sign*(naveW*0.5+aisleW*1.06), plinthH+aisleH, plinthH+aisleH+aisleW*0.58, naveZ0+naveLen*0.04, naveZ1-naveLen*0.04)
	}

	// Transept + steep roof + iron ridge crest.
	mcthAddBox(stone, 0, plinthH+naveH*0.5, transeptZ, transeptSpan, naveH, transeptDepth)
	mcthAddGableRoof(roof, stone, 0, plinthH+naveH, transeptZ, transeptDepth*1.08, transeptSpan*1.02, roofH*0.98, false)
	mcthAddRidgeCrest(trim, transeptZ, plinthH+naveH+roofH*0.98, -transeptSpan*0.47, transeptSpan*0.47, math.Max(0.85, roofH*0.20), false)

	// Glowing tall lancet windows & double-tiered spiked flying buttresses.
	baySpan := (naveLen * 0.80) / float64(bays)
	for i := 0; i < bays; i++ {
		z := naveZ0 + naveLen*0.10 + (float64(i)+0.5)*baySpan
		if math.Abs(z-transeptZ) < transeptDepth*0.56 {
			continue
		}
		for _, sign := range []float64{-1, 1} {
			mcthAddLancetWindow(stone, glass, trim, sign*(naveW*0.5+0.12), plinthH+aisleH*0.92, z, baySpan*0.38, naveH*0.44, 0.48, true, true, true)
			mcthAddLancetWindow(stone, glass, trim, sign*(W*0.5+0.10), plinthH+aisleH*0.16, z, baySpan*0.36, aisleH*0.66, 0.45, true, true, true)
			if cfg.buttresses {
				bz := z - baySpan*0.5
				if math.Abs(bz-transeptZ) >= transeptDepth*0.56 {
					mcthAddFlyingButtress(stone, trim, sign, naveW*0.5, W*0.5+1.0, plinthH, plinthH+naveH, bz, math.Max(0.45, baySpan*0.13), true, true)
				}
			}
		}
	}

	// Polygonal east apse with tall needle cap.
	mcthAddApse(stone, roof, glass, trim, 0, plinthH, naveZ0, naveW*0.54, naveH*0.92, roofH*1.35, segs, true, false)

	// West facade + twin needle bell spires.
	facadeZ := naveZ1
	towerW := W * 0.25
	towerX := W*0.5 - towerW*0.44
	sideSpireTop := spireH * 0.88
	towerShaftH := math.Max(naveH*1.22, sideSpireTop*0.50)
	sideNeedleH := sideSpireTop - plinthH - towerShaftH
	if sideNeedleH < naveH*0.30 {
		towerShaftH = (sideSpireTop - plinthH) * 0.55
		sideNeedleH = sideSpireTop - plinthH - towerShaftH
	}

	mcthAddBox(stone, 0, plinthH+naveH*0.62, facadeZ, W*0.48, naveH*1.24, towerW*0.64)
	mcthAddPortal(stone, trim, 0, plinthH, facadeZ+towerW*0.34, naveW*0.36, naveH*0.42, 1.5, true, segs, false)
	mcthAddRoseWindow(stone, glass, trim, 0, plinthH+naveH*0.72, facadeZ+towerW*0.36, math.Min(naveW*0.26, naveH*0.20), 0.65, segs, false, rng)

	for _, sign := range []float64{-1, 1} {
		tx := sign * towerX
		mcthAddBox(stone, tx, plinthH+towerShaftH*0.5, facadeZ, towerW, towerShaftH, towerW)
		// Glowing vertical lancet slit on tower face.
		mcthAddLancetWindow(stone, glass, trim, tx, plinthH+towerShaftH*0.42, facadeZ+towerW*0.52, towerW*0.28, towerShaftH*0.44, 0.40, false, true, true)
		// Four spiked corner turret needles.
		for _, px := range []float64{-1, 1} {
			for _, pz := range []float64{-1, 1} {
				mcthAddSpire(roof, tx+px*towerW*0.44, plinthH+towerShaftH, facadeZ+pz*towerW*0.44, towerW*0.12, sideNeedleH*0.42, 4, math.Pi/4.0)
			}
		}
		mcthAddSpire(roof, tx, plinthH+towerShaftH, facadeZ, towerW*0.44, sideNeedleH*0.86, 8, math.Pi/8.0)
		mcthAddFinialCross(trim, tx, plinthH+towerShaftH+sideNeedleH*0.84, facadeZ, sideNeedleH*0.16)
	}

	// Soaring central crossing citadel needle spire reaching exact spireH.
	crossBaseY := plinthH + naveH + roofH*0.55
	crossAvailH := spireH - crossBaseY
	if crossAvailH < 5.0 {
		crossAvailH = 5.0
	}
	finialH := math.Min(crossAvailH*0.12, 2.6)
	drumH := crossAvailH * 0.28
	needleH := crossAvailH - drumH - finialH*0.92
	mcthAddCylinder(stone, mcthVec3{0, crossBaseY, transeptZ}, mcthVec3{0, crossBaseY + drumH, transeptZ}, naveW*0.30, naveW*0.24, 8, math.Pi/8.0, true, true, true)
	mcthAddSpire(roof, 0, crossBaseY+drumH, transeptZ, naveW*0.25, needleH, 8, math.Pi/8.0)
	mcthAddFinialCross(trim, 0, crossBaseY+drumH+needleH-finialH*0.08, transeptZ, finialH)
}

func mcthNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mcthRNG struct {
	state uint64
}

func mcthNewRNG(seed int64) *mcthRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcthRNG{state: s}
}

func (r *mcthRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcthRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mcthCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcthCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcthCleanZero(v[0]), mcthCleanZero(v[1]), mcthCleanZero(v[2])}
}

func mcthIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcthParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mcthSRGBToLinear(float64(r) / 255.0),
		mcthSRGBToLinear(float64(g) / 255.0),
		mcthSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mcthSRGBToLinear(c float64) float64 {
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

func mcthWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcathedral-*.tmp")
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
