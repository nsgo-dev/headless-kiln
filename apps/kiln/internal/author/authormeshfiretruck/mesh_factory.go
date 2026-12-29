package authormeshfiretruck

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
	mfctDefaultPreset      = "brick"
	mfctDefaultLength      = 24.0
	mfctDefaultWidth       = 14.0
	mfctDefaultHeight      = 9.0
	mfctDefaultStacks      = 2
	mfctDefaultStackHeight = 22.0
	mfctDefaultBays        = 5
	mfctDefaultSegments    = 16
	mfctDefaultSeed        = int64(1)

	mfctMinStacks   = 0
	mfctMaxStacks   = 8
	mfctMinBays     = 2
	mfctMaxBays     = 12
	mfctMinSegments = 8
	mfctMaxSegments = 48
)

// MeshFactoryOptions configures BuildMeshFactory and WriteMeshFactoryGLB.
type MeshFactoryOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	Stacks      int
	StackHeight float64
	Bays        int
	Segments    int
	Seed        int64
	WallColor   string
	RoofColor   string
	MetalColor  string
	GlassColor  string
	AccentColor string
}

// DefaultMeshFactoryOptions returns the default procedural industrial factory options.
func DefaultMeshFactoryOptions() MeshFactoryOptions {
	return MeshFactoryOptions{
		Preset:      mfctDefaultPreset,
		Length:      mfctDefaultLength,
		Width:       mfctDefaultWidth,
		Height:      mfctDefaultHeight,
		Stacks:      mfctDefaultStacks,
		StackHeight: mfctDefaultStackHeight,
		Bays:        mfctDefaultBays,
		Segments:    mfctDefaultSegments,
		Seed:        mfctDefaultSeed,
	}
}

// MeshFactoryReport summarizes a BuildMeshFactory or WriteMeshFactoryGLB run.
type MeshFactoryReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Stacks      int        `json:"stacks"`
	StackHeight float64    `json:"stackHeight"`
	Bays        int        `json:"bays"`
	Segments    int        `json:"segments"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mfctSlot int

const (
	mfctSlotWall mfctSlot = iota
	mfctSlotRoof
	mfctSlotMetal
	mfctSlotGlass
	mfctSlotAccent
	mfctSlotCount
)

type mfctPalette struct {
	wallHex     string
	roofHex     string
	metalHex    string
	glassHex    string
	accentHex   string
	wallRough   float32
	wallMetal   float32
	roofRough   float32
	roofMetal   float32
	metalRough  float32
	metalMetal  float32
	glassRough  float32
	glassMetal  float32
	accentRough float32
	accentMetal float32
	emissScale  float32
}

func mfctPresetPalette(preset string) mfctPalette {
	switch preset {
	case "foundry":
		return mfctPalette{
			wallHex:     "#3a3e44",
			roofHex:     "#2b2e33",
			metalHex:    "#4e545c",
			glassHex:    "#4a6274",
			accentHex:   "#ff6a18",
			wallRough:   0.62,
			wallMetal:   0.65,
			roofRough:   0.58,
			roofMetal:   0.70,
			metalRough:  0.42,
			metalMetal:  0.84,
			glassRough:  0.18,
			glassMetal:  0.12,
			accentRough: 0.25,
			accentMetal: 0.05,
			emissScale:  2.4,
		}
	case "assembly":
		return mfctPalette{
			wallHex:     "#dce2e8",
			roofHex:     "#8b95a0",
			metalHex:    "#5c6670",
			glassHex:    "#4f86a8",
			accentHex:   "#38b8ff",
			wallRough:   0.46,
			wallMetal:   0.18,
			roofRough:   0.55,
			roofMetal:   0.32,
			metalRough:  0.34,
			metalMetal:  0.82,
			glassRough:  0.10,
			glassMetal:  0.15,
			accentRough: 0.22,
			accentMetal: 0.10,
			emissScale:  1.4,
		}
	case "chemical":
		return mfctPalette{
			wallHex:     "#9ea4aa",
			roofHex:     "#59626b",
			metalHex:    "#7c8791",
			glassHex:    "#507c92",
			accentHex:   "#ff4b2b",
			wallRough:   0.74,
			wallMetal:   0.12,
			roofRough:   0.60,
			roofMetal:   0.45,
			metalRough:  0.36,
			metalMetal:  0.86,
			glassRough:  0.14,
			glassMetal:  0.12,
			accentRough: 0.28,
			accentMetal: 0.08,
			emissScale:  1.8,
		}
	case "steampunk":
		return mfctPalette{
			wallHex:     "#7b3c2c",
			roofHex:     "#3d6d5c",
			metalHex:    "#b8883a",
			glassHex:    "#6e9498",
			accentHex:   "#ff9d2e",
			wallRough:   0.76,
			wallMetal:   0.08,
			roofRough:   0.44,
			roofMetal:   0.62,
			metalRough:  0.28,
			metalMetal:  0.88,
			glassRough:  0.16,
			glassMetal:  0.10,
			accentRough: 0.26,
			accentMetal: 0.10,
			emissScale:  2.0,
		}
	default: // brick
		return mfctPalette{
			wallHex:     "#8e3c2d",
			roofHex:     "#3c434a",
			metalHex:    "#383c40",
			glassHex:    "#6b8fa3",
			accentHex:   "#e84824",
			wallRough:   0.82,
			wallMetal:   0.05,
			roofRough:   0.68,
			roofMetal:   0.18,
			metalRough:  0.42,
			metalMetal:  0.82,
			glassRough:  0.14,
			glassMetal:  0.10,
			accentRough: 0.28,
			accentMetal: 0.08,
			emissScale:  1.6,
		}
	}
}

type mfctNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	stacks      int
	stackHeight float64
	bays        int
	segments    int
	seed        int64
	palette     mfctPalette
	wallColor   [3]float64
	roofColor   [3]float64
	metalColor  [3]float64
	glassColor  [3]float64
	accentColor [3]float64
}

func mfctNormalizeOptions(opts MeshFactoryOptions) (mfctNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mfctDefaultPreset
	}
	switch preset {
	case "brick", "foundry", "assembly", "chemical", "steampunk":
	default:
		return mfctNormalizedOpts{}, fmt.Errorf("gen mesh factory: unsupported preset %q (want brick, foundry, assembly, chemical, or steampunk)", opts.Preset)
	}

	if !mfctIsFinite(opts.Length) || opts.Length <= 0 {
		return mfctNormalizedOpts{}, fmt.Errorf("gen mesh factory: length must be finite and > 0, got %v", opts.Length)
	}
	if !mfctIsFinite(opts.Width) || opts.Width <= 0 {
		return mfctNormalizedOpts{}, fmt.Errorf("gen mesh factory: width must be finite and > 0, got %v", opts.Width)
	}
	if !mfctIsFinite(opts.Height) || opts.Height <= 0 {
		return mfctNormalizedOpts{}, fmt.Errorf("gen mesh factory: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Stacks < mfctMinStacks || opts.Stacks > mfctMaxStacks {
		return mfctNormalizedOpts{}, fmt.Errorf("gen mesh factory: stacks must be in [%d, %d], got %d", mfctMinStacks, mfctMaxStacks, opts.Stacks)
	}
	if !mfctIsFinite(opts.StackHeight) || opts.StackHeight <= 0 {
		return mfctNormalizedOpts{}, fmt.Errorf("gen mesh factory: stack-height must be finite and > 0, got %v", opts.StackHeight)
	}
	if opts.Bays < mfctMinBays || opts.Bays > mfctMaxBays {
		return mfctNormalizedOpts{}, fmt.Errorf("gen mesh factory: bays must be in [%d, %d], got %d", mfctMinBays, mfctMaxBays, opts.Bays)
	}
	if opts.Segments < mfctMinSegments || opts.Segments > mfctMaxSegments {
		return mfctNormalizedOpts{}, fmt.Errorf("gen mesh factory: segments must be in [%d, %d], got %d", mfctMinSegments, mfctMaxSegments, opts.Segments)
	}

	pal := mfctPresetPalette(preset)
	parseOptColor := func(override, fallback, label string) ([3]float64, error) {
		raw := strings.TrimSpace(override)
		if raw == "" {
			raw = fallback
		}
		c, err := mfctParseHexRGBLinear(raw)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	wallColor, err := parseOptColor(opts.WallColor, pal.wallHex, "wall-color")
	if err != nil {
		return mfctNormalizedOpts{}, err
	}
	roofColor, err := parseOptColor(opts.RoofColor, pal.roofHex, "roof-color")
	if err != nil {
		return mfctNormalizedOpts{}, err
	}
	metalColor, err := parseOptColor(opts.MetalColor, pal.metalHex, "metal-color")
	if err != nil {
		return mfctNormalizedOpts{}, err
	}
	glassColor, err := parseOptColor(opts.GlassColor, pal.glassHex, "glass-color")
	if err != nil {
		return mfctNormalizedOpts{}, err
	}
	accentColor, err := parseOptColor(opts.AccentColor, pal.accentHex, "accent-color")
	if err != nil {
		return mfctNormalizedOpts{}, err
	}

	return mfctNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		height:      opts.Height,
		stacks:      opts.Stacks,
		stackHeight: opts.StackHeight,
		bays:        opts.Bays,
		segments:    opts.Segments,
		seed:        opts.Seed,
		palette:     pal,
		wallColor:   wallColor,
		roofColor:   roofColor,
		metalColor:  metalColor,
		glassColor:  glassColor,
		accentColor: accentColor,
	}, nil
}

// BuildMeshFactory constructs a deterministic procedural multi-material industrial factory landmark model.
func BuildMeshFactory(opts MeshFactoryOptions) (*scenemodel.Built, MeshFactoryReport, error) {
	cfg, err := mfctNormalizeOptions(opts)
	if err != nil {
		return nil, MeshFactoryReport{}, err
	}

	b := mfctNewBuilder()
	rng := mfctNewRNG(cfg.seed)

	switch cfg.preset {
	case "brick":
		mfctBuildBrick(b, cfg, rng)
	case "foundry":
		mfctBuildFoundry(b, cfg, rng)
	case "assembly":
		mfctBuildAssembly(b, cfg, rng)
	case "chemical":
		mfctBuildChemical(b, cfg, rng)
	case "steampunk":
		mfctBuildSteampunk(b, cfg, rng)
	}

	matDefs := [mfctSlotCount]scenemodel.Material{
		mfctSlotWall: {
			Name:      "factory_wall",
			BaseColor: math3d.Vec4{X: float32(cfg.wallColor[0]), Y: float32(cfg.wallColor[1]), Z: float32(cfg.wallColor[2]), W: 1},
			Roughness: cfg.palette.wallRough,
			Metallic:  cfg.palette.wallMetal,
		},
		mfctSlotRoof: {
			Name:        "factory_roof",
			DoubleSided: true,
			BaseColor:   math3d.Vec4{X: float32(cfg.roofColor[0]), Y: float32(cfg.roofColor[1]), Z: float32(cfg.roofColor[2]), W: 1},
			Roughness:   cfg.palette.roofRough,
			Metallic:    cfg.palette.roofMetal,
		},
		mfctSlotMetal: {
			Name:      "factory_metal",
			BaseColor: math3d.Vec4{X: float32(cfg.metalColor[0]), Y: float32(cfg.metalColor[1]), Z: float32(cfg.metalColor[2]), W: 1},
			Roughness: cfg.palette.metalRough,
			Metallic:  cfg.palette.metalMetal,
		},
		mfctSlotGlass: {
			Name:      "factory_glass",
			BaseColor: math3d.Vec4{X: float32(cfg.glassColor[0]), Y: float32(cfg.glassColor[1]), Z: float32(cfg.glassColor[2]), W: 1},
			Roughness: cfg.palette.glassRough,
			Metallic:  cfg.palette.glassMetal,
		},
		mfctSlotAccent: {
			Name:      "factory_accent",
			BaseColor: math3d.Vec4{X: float32(cfg.accentColor[0]), Y: float32(cfg.accentColor[1]), Z: float32(cfg.accentColor[2]), W: 1},
			Roughness: cfg.palette.accentRough,
			Metallic:  cfg.palette.accentMetal,
			Emissive: math3d.Vec3{
				X: float32(cfg.accentColor[0]) * cfg.palette.emissScale,
				Y: float32(cfg.accentColor[1]) * cfg.palette.emissScale,
				Z: float32(cfg.accentColor[2]) * cfg.palette.emissScale,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, mfctSlotCount)
	usedMats := make([]string, 0, mfctSlotCount)
	for s := mfctSlot(0); s < mfctSlotCount; s++ {
		sub := &b.slots[s]
		if len(sub.positions) == 0 || len(sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sub.positions,
				Normals:   sub.normals,
				UVs:       sub.uvs,
				Indices:   authorwinding.WithArea(sub.positions, sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   matDefs[s],
		})
		usedMats = append(usedMats, matDefs[s].Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("factory")
	if err := root.AddChild(node); err != nil {
		return nil, MeshFactoryReport{}, fmt.Errorf("gen mesh factory: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"factory": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "factory",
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

	rep := MeshFactoryReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		Stacks:      cfg.stacks,
		StackHeight: cfg.stackHeight,
		Bays:        cfg.bays,
		Segments:    cfg.segments,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   usedMats,
		BoundsMin:   mfctCleanVec3(bMin),
		BoundsMax:   mfctCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshFactoryGLB generates a procedural industrial factory landmark and writes it atomically to outPath.
func WriteMeshFactoryGLB(outPath string, opts MeshFactoryOptions) (MeshFactoryReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshFactoryReport{}, errors.New("gen mesh factory: output path is required")
	}

	built, rep, err := BuildMeshFactory(opts)
	if err != nil {
		return MeshFactoryReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshFactoryReport{}, fmt.Errorf("gen mesh factory: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshFactoryReport{}, fmt.Errorf("gen mesh factory: mkdir: %w", err)
	}
	if err := mfctWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshFactoryReport{}, fmt.Errorf("gen mesh factory: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mfctSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mfctSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mfctBuilder struct {
	slots [mfctSlotCount]mfctSubmesh
}

func mfctNewBuilder() *mfctBuilder {
	return &mfctBuilder{}
}

func (m *mfctSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mfctNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mfctSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mfctVec3 struct {
	x, y, z float64
}

func mfctAdd(a, b mfctVec3) mfctVec3 { return mfctVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mfctSub(a, b mfctVec3) mfctVec3 { return mfctVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mfctScale(a mfctVec3, s float64) mfctVec3 { return mfctVec3{a.x * s, a.y * s, a.z * s} }

func mfctCross(a, b mfctVec3) mfctVec3 {
	return mfctVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mfctUnit(a mfctVec3) mfctVec3 {
	nx, ny, nz := mfctNormalize3(a.x, a.y, a.z)
	return mfctVec3{nx, ny, nz}
}

func mfctOrthoBasis(axis mfctVec3) (mfctVec3, mfctVec3, mfctVec3) {
	w := mfctUnit(axis)
	ref := mfctVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mfctVec3{1, 0, 0}
	}
	u := mfctUnit(mfctCross(ref, w))
	v := mfctUnit(mfctCross(w, u))
	return u, v, w
}

// addQuad emits a flat-shaded outward quad given vertices p0, p1, p2, p3 in CCW order when viewed from outside.
func (b *mfctBuilder) AddQuad(slot mfctSlot, p0, p1, p2, p3 mfctVec3, uScale, vScale float64) {
	m := &b.slots[slot]
	e1 := mfctSub(p1, p0)
	e2 := mfctSub(p3, p0)
	n := mfctUnit(mfctCross(e1, e2))
	ia := m.AddVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
	ib := m.AddVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, uScale, 0)
	ic := m.AddVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, uScale, vScale)
	id := m.AddVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, 0, vScale)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

// addTriFlat emits a flat-shaded outward triangle given vertices p0, p1, p2 in CCW order.
func (b *mfctBuilder) AddTriFlat(slot mfctSlot, p0, p1, p2 mfctVec3, u0, v0, u1, v1, u2, v2 float64) {
	m := &b.slots[slot]
	n := mfctUnit(mfctCross(mfctSub(p1, p0), mfctSub(p2, p0)))
	ia := m.AddVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, u0, v0)
	ib := m.AddVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, u1, v1)
	ic := m.AddVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, u2, v2)
	m.AddTri(ia, ib, ic)
}

// addBoxY adds an axis-aligned box with bottom face at y0, centered at (cx, cz), dimensions (sx, sy, sz).
func (b *mfctBuilder) AddBoxY(slot mfctSlot, cx, y0, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hz := sx*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y1 := y0 + sy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	b.AddQuad(slot, mfctVec3{x0, y0, z1}, mfctVec3{x1, y0, z1}, mfctVec3{x1, y1, z1}, mfctVec3{x0, y1, z1}, sx*0.25, sy*0.25)
	// -Z back
	b.AddQuad(slot, mfctVec3{x1, y0, z0}, mfctVec3{x0, y0, z0}, mfctVec3{x0, y1, z0}, mfctVec3{x1, y1, z0}, sx*0.25, sy*0.25)
	// +X right
	b.AddQuad(slot, mfctVec3{x1, y0, z1}, mfctVec3{x1, y0, z0}, mfctVec3{x1, y1, z0}, mfctVec3{x1, y1, z1}, sz*0.25, sy*0.25)
	// -X left
	b.AddQuad(slot, mfctVec3{x0, y0, z0}, mfctVec3{x0, y0, z1}, mfctVec3{x0, y1, z1}, mfctVec3{x0, y1, z0}, sz*0.25, sy*0.25)
	// +Y top
	b.AddQuad(slot, mfctVec3{x0, y1, z1}, mfctVec3{x1, y1, z1}, mfctVec3{x1, y1, z0}, mfctVec3{x0, y1, z0}, sx*0.25, sz*0.25)
	// -Y bottom
	b.AddQuad(slot, mfctVec3{x0, y0, z0}, mfctVec3{x1, y0, z0}, mfctVec3{x1, y0, z1}, mfctVec3{x0, y0, z1}, sx*0.25, sz*0.25)
}

// addBoxCenter adds an axis-aligned box centered at (cx, cy, cz).
func (b *mfctBuilder) AddBoxCenter(slot mfctSlot, cx, cy, cz, sx, sy, sz float64) {
	b.AddBoxY(slot, cx, cy-sy*0.5, cz, sx, sy, sz)
}

// addGableRoof adds a pitched gable roof centered at (cx, cz), base at y0, ridge height sy, running along X.
func (b *mfctBuilder) AddGableRoof(roofSlot, gableSlot mfctSlot, cx, y0, cz, sx, sy, sz, overhang float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx := sx*0.5 + overhang
	hz := sz*0.5 + overhang
	x0, x1 := cx-hx, cx+hx
	z0, z1 := cz-hz, cz+hz
	yPeak := y0 + sy
	slopeLen := math.Hypot(hz, sy)

	// +Z roof slope
	b.AddQuad(roofSlot,
		mfctVec3{x0, y0, z1}, mfctVec3{x1, y0, z1},
		mfctVec3{x1, yPeak, cz}, mfctVec3{x0, yPeak, cz},
		(x1-x0)*0.25, slopeLen*0.25)
	// -Z roof slope
	b.AddQuad(roofSlot,
		mfctVec3{x1, y0, z0}, mfctVec3{x0, y0, z0},
		mfctVec3{x0, yPeak, cz}, mfctVec3{x1, yPeak, cz},
		(x1-x0)*0.25, slopeLen*0.25)
	// Bottom soffit
	b.AddQuad(roofSlot,
		mfctVec3{x0, y0, z0}, mfctVec3{x1, y0, z0},
		mfctVec3{x1, y0, z1}, mfctVec3{x0, y0, z1},
		(x1-x0)*0.25, (z1-z0)*0.25)

	// +X gable triangle
	b.AddTriFlat(gableSlot, mfctVec3{x1, y0, z1}, mfctVec3{x1, y0, z0}, mfctVec3{x1, yPeak, cz}, 0, 0, 1, 0, 0.5, 1)
	// -X gable triangle
	b.AddTriFlat(gableSlot, mfctVec3{x0, y0, z0}, mfctVec3{x0, y0, z1}, mfctVec3{x0, yPeak, cz}, 0, 0, 1, 0, 0.5, 1)
}

// addSawtoothBay adds one sawtooth roof bay spanning [x0, x1] along X, [z0, z1] along Z,
// rising vertically at x0 to y0+rise (glazed skylight face) and sloping down to y0 at x1.
func (b *mfctBuilder) addSawtoothBay(roofSlot, glassSlot, frameSlot mfctSlot, x0, x1, y0, rise, z0, z1 float64) {
	yTop := y0 + rise
	spanX := x1 - x0
	spanZ := z1 - z0
	slopeLen := math.Hypot(spanX, rise)

	// Sloped opaque roof face facing +X/+Y.
	b.AddQuad(roofSlot,
		mfctVec3{x0, yTop, z1}, mfctVec3{x1, y0, z1},
		mfctVec3{x1, y0, z0}, mfctVec3{x0, yTop, z0},
		slopeLen*0.25, spanZ*0.25)

	// Vertical glazed skylight face at x0 facing -X.
	frameMargin := math.Min(0.18, rise*0.14)
	b.AddQuad(glassSlot,
		mfctVec3{x0, y0 + frameMargin, z0 + frameMargin},
		mfctVec3{x0, y0 + frameMargin, z1 - frameMargin},
		mfctVec3{x0, yTop - frameMargin, z1 - frameMargin},
		mfctVec3{x0, yTop - frameMargin, z0 + frameMargin},
		spanZ*0.4, rise*0.4)

	// Skylight mullions & ridge cap.
	b.AddBoxY(frameSlot, x0, yTop-frameMargin, 0.5*(z0+z1), frameMargin*1.4, frameMargin*1.4, spanZ)
	b.AddBoxY(frameSlot, x0, y0, 0.5*(z0+z1), frameMargin*1.2, frameMargin, spanZ)
	mullions := 4
	for i := 0; i <= mullions; i++ {
		mz := z0 + spanZ*float64(i)/float64(mullions)
		b.AddBoxY(frameSlot, x0, y0, mz, frameMargin*1.2, rise, frameMargin*0.9)
	}

	// End gable triangles at +Z and -Z.
	b.AddTriFlat(roofSlot, mfctVec3{x0, y0, z1}, mfctVec3{x1, y0, z1}, mfctVec3{x0, yTop, z1}, 0, 0, 1, 0, 0, 1)
	b.AddTriFlat(roofSlot, mfctVec3{x1, y0, z0}, mfctVec3{x0, y0, z0}, mfctVec3{x0, yTop, z0}, 0, 0, 1, 0, 1, 1)
}

// addCylinderOriented adds a frustum or prism from p0 to p1 with outward normals and UVs.
func (b *mfctBuilder) AddCylinderOriented(slot mfctSlot, p0, p1 mfctVec3, r0, r1 float64, sides int, flatSides, capStart, capEnd bool) {
	m := &b.slots[slot]
	axis := mfctSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mfctOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mfctVec3, rad, angle float64) mfctVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mfctAdd(base, mfctAdd(mfctScale(uAxis, rad*c), mfctScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mfctVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mfctAdd(mfctScale(uAxis, c), mfctScale(vAxis, s))
		return mfctUnit(mfctAdd(mfctScale(radDir, nr), mfctScale(wAxis, nw)))
	}

	for s := 0; s < sides; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(sides)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(sides)
		u0 := float64(s) / float64(sides)
		u1 := float64(s+1) / float64(sides)

		a := ringPt(p0, r0, t0)
		bp := ringPt(p0, r0, t1)
		c := ringPt(p1, r1, t1)
		d := ringPt(p1, r1, t0)

		if flatSides {
			n := ringNorm(0.5 * (t0 + t1))
			va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, 0)
			vb := m.AddVertex(bp.x, bp.y, bp.z, n.x, n.y, n.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(bp.x, bp.y, bp.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mfctScale(wAxis, -1)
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

// addFrustum adds a vertical tapered cylinder centered at (cx, cz) from y0 to y1.
func (b *mfctBuilder) AddFrustum(slot mfctSlot, cx, cz, y0, y1, r0, r1 float64, sides int, capBot, capTop bool) {
	b.AddCylinderOriented(slot, mfctVec3{cx, y0, cz}, mfctVec3{cx, y1, cz}, r0, r1, sides, false, capBot, capTop)
}

// addDome adds a hemispherical/ellipsoidal dome rising upward from y0.
func (b *mfctBuilder) AddDome(slot mfctSlot, cx, y0, cz, radXZ, radY float64, segs, rings int) {
	m := &b.slots[slot]
	if segs < 6 || rings < 2 || radXZ <= 1e-6 || radY <= 1e-6 {
		return
	}
	for r := 0; r < rings; r++ {
		phi0 := 0.5 * math.Pi * float64(r) / float64(rings)
		phi1 := 0.5 * math.Pi * float64(r+1) / float64(rings)
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)

		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)

		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)

			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			// Outward normal for ellipsoid (x/a, y/b, z/a).
			n00x, n00y, n00z := mfctNormalize3(cp0*c0/radXZ, sp0/radY, cp0*s0/radXZ)
			n10x, n10y, n10z := mfctNormalize3(cp0*c1/radXZ, sp0/radY, cp0*s1/radXZ)
			n11x, n11y, n11z := mfctNormalize3(cp1*c1/radXZ, sp1/radY, cp1*s1/radXZ)
			n01x, n01y, n01z := mfctNormalize3(cp1*c0/radXZ, sp1/radY, cp1*s0/radXZ)

			va := m.AddVertex(cx+radXZ*cp0*c0, y0+radY*sp0, cz+radXZ*cp0*s0, n00x, n00y, n00z, u0, v0)
			vb := m.AddVertex(cx+radXZ*cp0*c1, y0+radY*sp0, cz+radXZ*cp0*s1, n10x, n10y, n10z, u1, v0)
			vc := m.AddVertex(cx+radXZ*cp1*c1, y0+radY*sp1, cz+radXZ*cp1*s1, n11x, n11y, n11z, u1, v1)
			vd := m.AddVertex(cx+radXZ*cp1*c0, y0+radY*sp1, cz+radXZ*cp1*s0, n01x, n01y, n01z, u0, v1)

			m.AddTri(va, vd, vc)
			if r < rings-1 {
				m.AddTri(va, vc, vb)
			}
		}
	}
}

// addWindowZ places a framed multi-pane industrial window on a +/-Z facade.
func (b *mfctBuilder) addWindowZ(frameSlot, paneSlot mfctSlot, cx, y0, wallZ, faceSign, w, h float64, cols, rows int) {
	depth := 0.14
	frameT := 0.08
	zMid := wallZ + faceSign*depth*0.45

	// Backing glass or glowing pane.
	b.AddBoxY(paneSlot, cx, y0+frameT*0.5, wallZ+faceSign*0.03, w-frameT, h-frameT, 0.06)

	// Outer perimeter frame.
	b.AddBoxY(frameSlot, cx, y0, zMid, w, frameT, depth)
	b.AddBoxY(frameSlot, cx, y0+h-frameT, zMid, w, frameT, depth)
	b.AddBoxY(frameSlot, cx-w*0.5+frameT*0.5, y0, zMid, frameT, h, depth)
	b.AddBoxY(frameSlot, cx+w*0.5-frameT*0.5, y0, zMid, frameT, h, depth)

	// Internal mullions.
	for c := 1; c < cols; c++ {
		mx := cx - w*0.5 + w*float64(c)/float64(cols)
		b.AddBoxY(frameSlot, mx, y0+frameT*0.5, zMid, frameT*0.55, h-frameT, depth*0.8)
	}
	for r := 1; r < rows; r++ {
		my := y0 + h*float64(r)/float64(rows)
		b.AddBoxY(frameSlot, cx, my-frameT*0.25, zMid, w-frameT, frameT*0.55, depth*0.8)
	}
}

// addWindowX places a framed multi-pane industrial window on a +/-X facade.
func (b *mfctBuilder) addWindowX(frameSlot, paneSlot mfctSlot, wallX, y0, cz, faceSign, w, h float64, cols, rows int) {
	depth := 0.14
	frameT := 0.08
	xMid := wallX + faceSign*depth*0.45

	b.AddBoxY(paneSlot, wallX+faceSign*0.03, y0+frameT*0.5, cz, 0.06, h-frameT, w-frameT)
	b.AddBoxY(frameSlot, xMid, y0, cz, depth, frameT, w)
	b.AddBoxY(frameSlot, xMid, y0+h-frameT, cz, depth, frameT, w)
	b.AddBoxY(frameSlot, xMid, y0, cz-w*0.5+frameT*0.5, depth, h, frameT)
	b.AddBoxY(frameSlot, xMid, y0, cz+w*0.5-frameT*0.5, depth, h, frameT)

	for c := 1; c < cols; c++ {
		mz := cz - w*0.5 + w*float64(c)/float64(cols)
		b.AddBoxY(frameSlot, xMid, y0+frameT*0.5, mz, depth*0.8, h-frameT, frameT*0.55)
	}
	for r := 1; r < rows; r++ {
		my := y0 + h*float64(r)/float64(rows)
		b.AddBoxY(frameSlot, xMid, my-frameT*0.25, cz, depth*0.8, frameT*0.55, w-frameT)
	}
}

// addLadder builds a vertical industrial ladder with side rails and rungs.
func (b *mfctBuilder) addLadder(slot mfctSlot, x, z, y0, y1, width, offsetX, offsetZ float64) {
	if y1 <= y0+0.4 {
		return
	}
	railR := 0.035
	rungR := 0.025
	// Perpendicular vector to (offsetX, offsetZ) in XZ plane.
	px, pz := -offsetZ, offsetX
	plen := math.Hypot(px, pz)
	if plen < 1e-6 {
		px, pz = 1, 0
	} else {
		px /= plen
		pz /= plen
	}
	hw := width * 0.5
	l0 := mfctVec3{x - px*hw, y0, z - pz*hw}
	l1 := mfctVec3{x - px*hw, y1, z - pz*hw}
	r0 := mfctVec3{x + px*hw, y0, z + pz*hw}
	r1 := mfctVec3{x + px*hw, y1, z + pz*hw}

	b.AddCylinderOriented(slot, l0, l1, railR, railR, 6, true, true, true)
	b.AddCylinderOriented(slot, r0, r1, railR, railR, 6, true, true, true)

	rungStep := 0.42
	for y := y0 + 0.35; y < y1-0.15; y += rungStep {
		a := mfctVec3{x - px*hw, y, z - pz*hw}
		c := mfctVec3{x + px*hw, y, z + pz*hw}
		b.AddCylinderOriented(slot, a, c, rungR, rungR, 6, true, false, false)
	}
}

// addCogwheel builds a procedural mechanical gear oriented with its axle along axis.
func (b *mfctBuilder) addCogwheel(slot mfctSlot, center, axis mfctVec3, outerR, thickness float64, teeth, spokes, segs int, rotOffset float64) {
	if outerR <= 1e-4 || thickness <= 1e-4 || teeth < 6 {
		return
	}
	uAxis, vAxis, wAxis := mfctOrthoBasis(axis)
	halfT := thickness * 0.5
	pFront := mfctAdd(center, mfctScale(wAxis, halfT))
	pBack := mfctAdd(center, mfctScale(wAxis, -halfT))

	rimOuter := outerR * 0.84
	rimInner := outerR * 0.64
	hubR := outerR * 0.24

	// Central hub & axle boss.
	b.AddCylinderOriented(slot, mfctAdd(center, mfctScale(wAxis, -halfT*1.35)), mfctAdd(center, mfctScale(wAxis, halfT*1.35)), hubR, hubR, segs, false, true, true)

	// Spokes radiating from hub to inner rim.
	if spokes < 3 {
		spokes = 4
	}
	spokeR := outerR * 0.065
	for i := 0; i < spokes; i++ {
		a := rotOffset + 2.0*math.Pi*float64(i)/float64(spokes)
		dir := mfctAdd(mfctScale(uAxis, math.Cos(a)), mfctScale(vAxis, math.Sin(a)))
		s0 := mfctAdd(center, mfctScale(dir, hubR*0.8))
		s1 := mfctAdd(center, mfctScale(dir, rimInner*1.06))
		b.AddCylinderOriented(slot, s0, s1, spokeR, spokeR, 6, true, false, false)
	}

	// Rim ring built from trapezoidal segments so the center stays open.
	ringSegs := segs
	if ringSegs < teeth {
		ringSegs = teeth
	}
	for i := 0; i < ringSegs; i++ {
		a0 := rotOffset + 2.0*math.Pi*float64(i)/float64(ringSegs)
		a1 := rotOffset + 2.0*math.Pi*float64(i+1)/float64(ringSegs)
		d0 := mfctAdd(mfctScale(uAxis, math.Cos(a0)), mfctScale(vAxis, math.Sin(a0)))
		d1 := mfctAdd(mfctScale(uAxis, math.Cos(a1)), mfctScale(vAxis, math.Sin(a1)))

		fi0 := mfctAdd(pFront, mfctScale(d0, rimInner))
		fi1 := mfctAdd(pFront, mfctScale(d1, rimInner))
		fo0 := mfctAdd(pFront, mfctScale(d0, rimOuter))
		fo1 := mfctAdd(pFront, mfctScale(d1, rimOuter))

		bi0 := mfctAdd(pBack, mfctScale(d0, rimInner))
		bi1 := mfctAdd(pBack, mfctScale(d1, rimInner))
		bo0 := mfctAdd(pBack, mfctScale(d0, rimOuter))
		bo1 := mfctAdd(pBack, mfctScale(d1, rimOuter))

		b.AddQuad(slot, fi0, fo0, fo1, fi1, 1, 1)
		b.AddQuad(slot, bi1, bo1, bo0, bi0, 1, 1)
		b.AddQuad(slot, fo0, bo0, bo1, fo1, 1, 1)
		b.AddQuad(slot, bi0, fi0, fi1, bi1, 1, 1)
	}

	// Gear teeth protruding radially from rimOuter to outerR.
	toothHalfAng := math.Pi / float64(teeth) * 0.42
	tipHalfAng := toothHalfAng * 0.68
	for i := 0; i < teeth; i++ {
		ac := rotOffset + 2.0*math.Pi*float64(i)/float64(teeth)
		dirA0 := mfctAdd(mfctScale(uAxis, math.Cos(ac-toothHalfAng)), mfctScale(vAxis, math.Sin(ac-toothHalfAng)))
		dirA1 := mfctAdd(mfctScale(uAxis, math.Cos(ac+toothHalfAng)), mfctScale(vAxis, math.Sin(ac+toothHalfAng)))
		dirT0 := mfctAdd(mfctScale(uAxis, math.Cos(ac-tipHalfAng)), mfctScale(vAxis, math.Sin(ac-tipHalfAng)))
		dirT1 := mfctAdd(mfctScale(uAxis, math.Cos(ac+tipHalfAng)), mfctScale(vAxis, math.Sin(ac+tipHalfAng)))

		fb0 := mfctAdd(pFront, mfctScale(dirA0, rimOuter*0.98))
		fb1 := mfctAdd(pFront, mfctScale(dirA1, rimOuter*0.98))
		ft0 := mfctAdd(pFront, mfctScale(dirT0, outerR))
		ft1 := mfctAdd(pFront, mfctScale(dirT1, outerR))

		bb0 := mfctAdd(pBack, mfctScale(dirA0, rimOuter*0.98))
		bb1 := mfctAdd(pBack, mfctScale(dirA1, rimOuter*0.98))
		bt0 := mfctAdd(pBack, mfctScale(dirT0, outerR))
		bt1 := mfctAdd(pBack, mfctScale(dirT1, outerR))

		// Front, back, tip, and two tooth flanks.
		b.AddQuad(slot, fb0, ft0, ft1, fb1, 1, 1)
		b.AddQuad(slot, bb1, bt1, bt0, bb0, 1, 1)
		b.AddQuad(slot, ft0, bt0, bt1, ft1, 1, 1)
		b.AddQuad(slot, fb0, bb0, bt0, ft0, 1, 1)
		b.AddQuad(slot, ft1, bt1, bb1, fb1, 1, 1)
	}
}

// mfctBuildBrick constructs a Victorian red-brick textile/machine mill with sawtooth skylight roof bays,
// tall tapered masonry smokestack chimneys with iron banding, multi-pane industrial windows, and loading annex.
func mfctBuildBrick(b *mfctBuilder, cfg mfctNormalizedOpts, rng *mfctRNG) {
	L, W, H := cfg.length, cfg.width, cfg.height
	bays := cfg.bays
	segs := cfg.segments

	plinthH := math.Min(0.55, H*0.08)
	// Grounded stone/brick foundation plinth.
	b.AddBoxY(mfctSlotMetal, 0, 0, 0, L+0.5, plinthH, W+0.5)
	// Main red-brick mill hall.
	b.AddBoxY(mfctSlotWall, 0, plinthH, 0, L, H-plinthH, W)

	// Stepped brick cornice around roofline.
	corniceH := math.Min(0.45, H*0.055)
	b.AddBoxY(mfctSlotWall, 0, H-corniceH, 0, L+0.36, corniceH, W+0.36)
	b.AddBoxY(mfctSlotMetal, 0, H, 0, L+0.44, 0.14, W+0.44)

	// Rhythmic pilasters & multi-pane industrial windows on +/-Z facades.
	bayW := L / float64(bays)
	pilasterW := math.Min(0.55, bayW*0.14)
	for i := 0; i <= bays; i++ {
		px := -L*0.5 + float64(i)*bayW
		b.AddBoxY(mfctSlotWall, px, plinthH, W*0.5+0.09, pilasterW, H-plinthH, 0.22)
		b.AddBoxY(mfctSlotWall, px, plinthH, -W*0.5-0.09, pilasterW, H-plinthH, 0.22)
	}

	winW := bayW * 0.58
	tier1Y := plinthH + (H-plinthH)*0.12
	tier1H := (H - plinthH) * 0.34
	tier2Y := plinthH + (H-plinthH)*0.55
	tier2H := (H - plinthH) * 0.32
	for i := 0; i < bays; i++ {
		bx := -L*0.5 + (float64(i)+0.5)*bayW
		for _, sign := range []float64{1, -1} {
			b.addWindowZ(mfctSlotMetal, mfctSlotGlass, bx, tier1Y, sign*W*0.5, sign, winW, tier1H, 3, 3)
			b.addWindowZ(mfctSlotMetal, mfctSlotGlass, bx, tier2Y, sign*W*0.5, sign, winW, tier2H, 3, 3)
			// Stone/metal sills.
			b.AddBoxY(mfctSlotMetal, bx, tier1Y-0.09, sign*(W*0.5+0.11), winW+0.16, 0.09, 0.22)
			b.AddBoxY(mfctSlotMetal, bx, tier2Y-0.09, sign*(W*0.5+0.11), winW+0.16, 0.09, 0.22)
		}
	}

	// End-wall windows on +X facade.
	endCols := 2
	if W >= 16 {
		endCols = 3
	}
	endSpan := W / float64(endCols)
	for i := 0; i < endCols; i++ {
		bz := -W*0.5 + (float64(i)+0.5)*endSpan
		b.addWindowX(mfctSlotMetal, mfctSlotGlass, L*0.5, tier2Y, bz, 1, endSpan*0.55, tier2H, 3, 2)
	}

	// Sawtooth skylight roof bays along X.
	sawRise := math.Min(3.4, math.Max(1.6, H*0.30))
	for i := 0; i < bays; i++ {
		x0 := -L*0.5 + float64(i)*bayW
		x1 := x0 + bayW
		b.addSawtoothBay(mfctSlotRoof, mfctSlotGlass, mfctSlotMetal, x0, x1, H+0.12, sawRise, -W*0.48, W*0.48)
	}

	// Loading annex on -X end with roll-up bay door, canopy, and dock warning lights.
	annexL := math.Max(3.6, L*0.20)
	annexW := W * 0.68
	annexH := H * 0.56
	annexCX := -L*0.5 - annexL*0.5
	b.AddBoxY(mfctSlotMetal, annexCX, 0, 0, annexL+0.3, plinthH, annexW+0.3)
	b.AddBoxY(mfctSlotWall, annexCX, plinthH, 0, annexL, annexH-plinthH, annexW)
	b.AddBoxY(mfctSlotRoof, annexCX, annexH, 0, annexL+0.3, 0.28, annexW+0.3)
	// Roll-up freight door on -X face of annex.
	doorW := math.Min(3.6, annexW*0.46)
	doorH := math.Min(3.4, (annexH-plinthH)*0.76)
	doorX := -L*0.5 - annexL
	b.AddBoxY(mfctSlotMetal, doorX-0.05, plinthH, 0, 0.14, doorH, doorW)
	// Loading canopy & concrete dock pad.
	b.AddBoxY(mfctSlotMetal, doorX-0.9, plinthH+doorH+0.15, 0, 1.8, 0.16, doorW+1.2)
	b.AddBoxY(mfctSlotWall, doorX-0.8, 0, 0, 1.6, plinthH*1.4, doorW+1.0)
	// Glowing safety dock lamps flanking the loading bay.
	for _, sign := range []float64{-1, 1} {
		b.AddBoxY(mfctSlotAccent, doorX-0.14, plinthH+doorH*0.85, sign*(doorW*0.5+0.28), 0.18, 0.28, 0.18)
	}

	// Tall tapered red-brick masonry smokestack chimneys with iron banding.
	if cfg.stacks > 0 {
		stackBaseR := math.Max(0.85, math.Min(1.65, W*0.10))
		stackTopR := stackBaseR * 0.56
		pedH := math.Min(3.2, cfg.stackHeight*0.18)
		spacing := math.Max(stackBaseR*3.4, L*0.18)
		startX := L*0.36 - float64(cfg.stacks-1)*spacing*0.5
		if startX-stackBaseR < -L*0.42 {
			startX = -L*0.42 + stackBaseR
		}
		stackZ := -W*0.5 - stackBaseR*1.25

		for i := 0; i < cfg.stacks; i++ {
			sx := startX + float64(i)*spacing
			jitterH := cfg.stackHeight * (1.0 - float64(i%2)*0.04 + (rng.Float64()-0.5)*0.025)
			if i == 0 {
				jitterH = cfg.stackHeight
			}
			// Square brick pedestal + connecting flue duct.
			b.AddBoxY(mfctSlotWall, sx, 0, stackZ, stackBaseR*2.3, pedH, stackBaseR*2.3)
			b.AddBoxY(mfctSlotWall, sx, plinthH, -W*0.5-stackBaseR*0.6, stackBaseR*1.3, pedH*0.72, stackBaseR*1.25)

			// Tapered brick chimney shaft.
			shaftTop := jitterH - 0.55
			if shaftTop <= pedH+0.5 {
				shaftTop = pedH + 0.5
			}
			b.AddFrustum(mfctSlotWall, sx, stackZ, pedH, shaftTop, stackBaseR, stackTopR, segs, false, true)

			// Corbeled brick crown at top.
			b.AddFrustum(mfctSlotWall, sx, stackZ, shaftTop-0.35, jitterH-0.15, stackTopR*1.04, stackTopR*1.24, segs, true, true)
			b.AddFrustum(mfctSlotMetal, sx, stackZ, jitterH-0.15, jitterH, stackTopR*1.24, stackTopR*1.12, segs, false, true)

			// Iron reinforcement bands spaced up the shaft.
			bands := 4
			for k := 1; k <= bands; k++ {
				t := float64(k) / float64(bands+1)
				by := pedH + (shaftTop-pedH)*t
				br := stackBaseR*(1-t) + stackTopR*t
				b.AddFrustum(mfctSlotMetal, sx, stackZ, by-0.10, by+0.10, br+0.06, br+0.06, segs, true, true)
			}

			// Aviation warning beacon dome on crown rim.
			b.AddDome(mfctSlotAccent, sx+stackTopR*0.85, jitterH, stackZ, 0.16, 0.22, 8, 3)
		}
	}
}

// mfctBuildFoundry constructs a heavy dark-corrugated steel smelter hall with high monitor roof vent,
// twin blast exhaust stacks, external slag/cooling silos, and glowing orange furnace window slits.
func mfctBuildFoundry(b *mfctBuilder, cfg mfctNormalizedOpts, rng *mfctRNG) {
	L, W, H := cfg.length, cfg.width, cfg.height
	bays := cfg.bays
	segs := cfg.segments

	plinthH := math.Min(0.65, H*0.08)
	// Heavy reinforced concrete pad & smelter hall shell.
	b.AddBoxY(mfctSlotMetal, 0, 0, 0, L+0.6, plinthH, W+0.6)
	b.AddBoxY(mfctSlotWall, 0, plinthH, 0, L, H-plinthH, W)

	// Exterior vertical steel I-beam ribs & horizontal girts per bay.
	bayW := L / float64(bays)
	for i := 0; i <= bays; i++ {
		px := -L*0.5 + float64(i)*bayW
		b.AddBoxY(mfctSlotMetal, px, plinthH, W*0.5+0.14, 0.34, H-plinthH, 0.30)
		b.AddBoxY(mfctSlotMetal, px, plinthH, -W*0.5-0.14, 0.34, H-plinthH, 0.30)
	}
	b.AddBoxY(mfctSlotMetal, 0, plinthH+(H-plinthH)*0.52, W*0.5+0.10, L+0.3, 0.22, 0.22)
	b.AddBoxY(mfctSlotMetal, 0, plinthH+(H-plinthH)*0.52, -W*0.5-0.10, L+0.3, 0.22, 0.22)

	// Glowing orange furnace window slits along lower and upper bays.
	slitW := bayW * 0.64
	lowSlitY := plinthH + (H-plinthH)*0.18
	highSlitY := plinthH + (H-plinthH)*0.68
	for i := 0; i < bays; i++ {
		bx := -L*0.5 + (float64(i)+0.5)*bayW
		for _, sign := range []float64{1, -1} {
			b.addWindowZ(mfctSlotMetal, mfctSlotAccent, bx, lowSlitY, sign*W*0.5, sign, slitW, 0.85, 4, 1)
			b.addWindowZ(mfctSlotMetal, mfctSlotAccent, bx, highSlitY, sign*W*0.5, sign, slitW, 0.65, 4, 1)
		}
	}

	// Main pitched corrugated roof.
	roofRise := math.Max(1.8, H*0.26)
	b.AddGableRoof(mfctSlotRoof, mfctSlotWall, 0, H, 0, L, roofRise, W, 0.45)

	// High clerestory monitor roof vent along the ridge with glowing furnace heat vents.
	monL := L * 0.88
	monW := W * 0.28
	monBaseY := H + roofRise*0.62
	monH := math.Max(1.6, H*0.24)
	b.AddBoxY(mfctSlotMetal, 0, monBaseY, 0, monL, monH, monW)
	b.AddGableRoof(mfctSlotRoof, mfctSlotMetal, 0, monBaseY+monH, 0, monL, monH*0.38, monW, 0.28)
	// Glowing heat slits along both sides of monitor vent.
	for _, sign := range []float64{1, -1} {
		b.AddBoxY(mfctSlotAccent, 0, monBaseY+monH*0.24, sign*(monW*0.5+0.04), monL*0.90, monH*0.42, 0.08)
	}

	// Attached control booth on +X end with glazed observation window.
	boothL := math.Max(3.2, L*0.16)
	boothW := W * 0.42
	boothH := H * 0.48
	boothX := L*0.5 + boothL*0.5
	b.AddBoxY(mfctSlotWall, boothX, 0, W*0.18, boothL, boothH, boothW)
	b.AddBoxY(mfctSlotRoof, boothX, boothH, W*0.18, boothL+0.25, 0.22, boothW+0.25)
	b.addWindowX(mfctSlotMetal, mfctSlotGlass, L*0.5+boothL, boothH*0.38, W*0.18, 1, boothW*0.66, boothH*0.42, 3, 1)

	// External cylindrical slag / cooling silos on -X end.
	siloCount := 2
	if W >= 15 {
		siloCount = 3
	}
	siloR := math.Min(2.1, W/(float64(siloCount)*2.6))
	siloTop := H * 0.92
	hopperH := siloR * 1.1
	siloX := -L*0.5 - siloR*1.65
	for i := 0; i < siloCount; i++ {
		sz := -W*0.32 + (W*0.64)*float64(i)/float64(math.Max(1, float64(siloCount-1)))
		if siloCount == 1 {
			sz = 0
		}
		// Steel support legs.
		for k := 0; k < 4; k++ {
			a := 2.0*math.Pi*float64(k)/4.0 + math.Pi*0.25
			lx := siloX + siloR*0.78*math.Cos(a)
			lz := sz + siloR*0.78*math.Sin(a)
			b.AddCylinderOriented(mfctSlotMetal, mfctVec3{lx, 0, lz}, mfctVec3{lx, hopperH + 0.5, lz}, 0.14, 0.14, 8, false, true, true)
		}
		// Conical hopper + cylindrical silo tank + conical cap.
		b.AddFrustum(mfctSlotMetal, siloX, sz, hopperH*0.45, hopperH+0.4, siloR*0.25, siloR, segs, true, false)
		b.AddFrustum(mfctSlotMetal, siloX, sz, hopperH+0.4, siloTop, siloR, siloR, segs, false, true)
		b.AddFrustum(mfctSlotRoof, siloX, sz, siloTop, siloTop+siloR*0.55, siloR*1.04, siloR*0.15, segs, false, true)
		// Overhead exhaust/feed duct into main smelter hall.
		b.AddCylinderOriented(mfctSlotMetal,
			mfctVec3{siloX + siloR*0.6, siloTop - 0.6, sz},
			mfctVec3{-L * 0.5, H * 0.78, sz},
			0.34, 0.34, 10, false, true, true)
	}

	// Heavy blast exhaust stacks along -Z yard.
	if cfg.stacks > 0 {
		baseR := math.Max(0.95, math.Min(1.75, W*0.11))
		topR := baseR * 0.72
		spacing := math.Max(baseR*3.6, L*0.22)
		startX := -float64(cfg.stacks-1) * spacing * 0.5
		stackZ := -W*0.5 - baseR*1.5

		for i := 0; i < cfg.stacks; i++ {
			sx := startX + float64(i)*spacing
			sh := cfg.stackHeight * (1.0 + (rng.Float64()-0.5)*0.03)
			if i == 0 {
				sh = cfg.stackHeight
			}
			// Flared steel base + cylindrical exhaust stack.
			b.AddFrustum(mfctSlotMetal, sx, stackZ, 0, H*0.35, baseR*1.32, baseR, segs, true, false)
			b.AddFrustum(mfctSlotMetal, sx, stackZ, H*0.35, sh, baseR, topR, segs, false, true)
			// Sloped breech duct from smelter hall into stack.
			b.AddCylinderOriented(mfctSlotMetal,
				mfctVec3{sx, H * 0.55, -W * 0.5},
				mfctVec3{sx, H * 0.30, stackZ + baseR*0.5},
				baseR*0.58, baseR*0.52, 10, false, true, true)
			// Expansion rings & glowing warning beacon.
			for k := 1; k <= 3; k++ {
				t := float64(k) / 4.0
				ry := H*0.35 + (sh-H*0.35)*t
				rr := baseR*(1-t) + topR*t
				b.AddFrustum(mfctSlotWall, sx, stackZ, ry-0.12, ry+0.12, rr+0.12, rr+0.12, segs, true, true)
			}
			b.AddDome(mfctSlotAccent, sx, sh, stackZ+topR*0.78, 0.18, 0.24, 8, 3)
		}
	}
}

// mfctBuildAssembly constructs a modern clean-tech manufacturing plant with glass office front,
// white clad production bays, rooftop air-handling units, and elevated pipe bridge.
func mfctBuildAssembly(b *mfctBuilder, cfg mfctNormalizedOpts, rng *mfctRNG) {
	L, W, H := cfg.length, cfg.width, cfg.height
	bays := cfg.bays
	segs := cfg.segments

	plinthH := math.Min(0.40, H*0.06)
	// Clean concrete plinth & white-clad main production hall.
	b.AddBoxY(mfctSlotRoof, 0, 0, 0, L+0.4, plinthH, W+0.4)
	b.AddBoxY(mfctSlotWall, 0, plinthH, 0, L, H-plinthH, W)

	// Flat membrane roof with architectural parapet and metallic coping.
	parapetH := 0.55
	b.AddBoxY(mfctSlotRoof, 0, H, 0, L-0.3, 0.18, W-0.3)
	b.AddBoxY(mfctSlotWall, 0, H, W*0.5-0.15, L, parapetH, 0.30)
	b.AddBoxY(mfctSlotWall, 0, H, -W*0.5+0.15, L, parapetH, 0.30)
	b.AddBoxY(mfctSlotWall, L*0.5-0.15, H, 0, 0.30, parapetH, W)
	b.AddBoxY(mfctSlotWall, -L*0.5+0.15, H, 0, 0.30, parapetH, W)
	b.AddBoxY(mfctSlotMetal, 0, H+parapetH, 0, L+0.12, 0.12, W+0.12)

	// Modular bay reveal columns & high clerestory ribbon windows on side/rear walls.
	bayW := L / float64(bays)
	for i := 0; i <= bays; i++ {
		px := -L*0.5 + float64(i)*bayW
		b.AddBoxY(mfctSlotMetal, px, plinthH, -W*0.5-0.06, 0.22, H-plinthH, 0.14)
		b.AddBoxY(mfctSlotMetal, px, plinthH, W*0.5+0.06, 0.22, H-plinthH, 0.14)
	}
	ribbonY := plinthH + (H-plinthH)*0.64
	ribbonH := (H - plinthH) * 0.22
	for i := 0; i < bays; i++ {
		bx := -L*0.5 + (float64(i)+0.5)*bayW
		b.addWindowZ(mfctSlotMetal, mfctSlotGlass, bx, ribbonY, -W*0.5, -1, bayW*0.78, ribbonH, 4, 1)
	}

	// Modern two-story glass office front wing on +Z facade.
	offL := L * 0.62
	offW := math.Max(3.6, W*0.30)
	offH := H * 0.84
	offZ := W*0.5 + offW*0.5
	b.AddBoxY(mfctSlotWall, -L*0.10, 0, offZ, offL, offH, offW)
	b.AddBoxY(mfctSlotMetal, -L*0.10, offH, offZ, offL+0.22, 0.24, offW+0.22)

	// Floor-to-ceiling curtain wall glazing on office front (+Z) and ends.
	curtainZ := W*0.5 + offW
	b.addWindowZ(mfctSlotMetal, mfctSlotGlass, -L*0.10, plinthH, curtainZ, 1, offL*0.92, offH-plinthH-0.35, 6, 2)
	b.addWindowX(mfctSlotMetal, mfctSlotGlass, -L*0.10+offL*0.5, plinthH, offZ, 1, offW*0.80, offH-plinthH-0.35, 2, 2)
	b.addWindowX(mfctSlotMetal, mfctSlotGlass, -L*0.10-offL*0.5, plinthH, offZ, -1, offW*0.80, offH-plinthH-0.35, 2, 2)

	// Cantilevered entrance canopy & illuminated accent light strip.
	b.AddBoxY(mfctSlotMetal, -L*0.10, offH*0.44, curtainZ+1.1, offL*0.38, 0.18, 2.2)
	b.AddBoxY(mfctSlotAccent, -L*0.10, offH-0.12, curtainZ+0.14, offL*0.76, 0.18, 0.10)

	// Rooftop air-handling units (AHUs) + skylight strips.
	ahuCount := 3
	if bays >= 7 {
		ahuCount = 4
	}
	ahuW := math.Min(3.2, L*0.12)
	ahuD := math.Min(2.4, W*0.22)
	ahuH := math.Max(1.3, H*0.16)
	for i := 0; i < ahuCount; i++ {
		ax := -L*0.32 + (L*0.64)*float64(i)/float64(math.Max(1, float64(ahuCount-1)))
		az := -W*0.18 + (rng.Float64()-0.5)*0.4
		b.AddBoxY(mfctSlotMetal, ax, H+0.18, az, ahuW, ahuH, ahuD)
		// Twin cylindrical exhaust fan cowls on top of each AHU.
		b.AddFrustum(mfctSlotRoof, ax-ahuW*0.22, az, H+0.18+ahuH, H+0.18+ahuH+0.42, ahuD*0.22, ahuD*0.20, 12, false, true)
		b.AddFrustum(mfctSlotRoof, ax+ahuW*0.22, az, H+0.18+ahuH, H+0.18+ahuH+0.42, ahuD*0.22, ahuD*0.20, 12, false, true)
	}
	// Rooftop skylight monitor strip.
	b.AddBoxY(mfctSlotGlass, 0, H+0.18, W*0.20, L*0.72, 0.42, W*0.14)
	b.AddBoxY(mfctSlotMetal, 0, H+0.60, W*0.20, L*0.74, 0.08, W*0.16)

	// Elevated utility pipe bridge along +X side.
	bridgeX := L*0.5 + 2.8
	bridgeY := H * 0.68
	bridgeLen := W * 1.15
	gantryCount := 4
	for i := 0; i < gantryCount; i++ {
		gz := -bridgeLen*0.5 + bridgeLen*float64(i)/float64(gantryCount-1)
		// H-frame portal support.
		b.AddBoxY(mfctSlotMetal, bridgeX-0.9, 0, gz, 0.24, bridgeY+0.6, 0.24)
		b.AddBoxY(mfctSlotMetal, bridgeX+0.9, 0, gz, 0.24, bridgeY+0.6, 0.24)
		b.AddBoxY(mfctSlotMetal, bridgeX, bridgeY, gz, 2.0, 0.24, 0.24)
	}
	// Parallel utility pipes running along the elevated bridge + cross-feed into plant.
	for k := -1; k <= 1; k++ {
		px := bridgeX + float64(k)*0.55
		b.AddCylinderOriented(mfctSlotMetal,
			mfctVec3{px, bridgeY + 0.45, -bridgeLen * 0.52},
			mfctVec3{px, bridgeY + 0.45, bridgeLen * 0.52},
			0.18, 0.18, 10, false, true, true)
	}
	b.AddCylinderOriented(mfctSlotMetal,
		mfctVec3{L * 0.5, bridgeY + 0.45, 0},
		mfctVec3{bridgeX + 0.55, bridgeY + 0.45, 0},
		0.24, 0.24, 10, false, true, true)

	// Clean-room exhaust scrubber towers / vent stacks.
	if cfg.stacks > 0 {
		baseR := math.Max(0.65, math.Min(1.25, W*0.08))
		spacing := math.Max(baseR*3.4, L*0.16)
		startX := L*0.26 - float64(cfg.stacks-1)*spacing*0.5
		stackZ := -W*0.5 - baseR*1.5
		for i := 0; i < cfg.stacks; i++ {
			sx := startX + float64(i)*spacing
			sh := cfg.stackHeight
			if i > 0 {
				sh = cfg.stackHeight * (0.94 + (rng.Float64()-0.5)*0.04)
			}
			// Scrubber housing base + sleek stainless exhaust stack.
			b.AddFrustum(mfctSlotWall, sx, stackZ, 0, H*0.42, baseR*1.45, baseR*1.45, segs, true, true)
			b.AddFrustum(mfctSlotMetal, sx, stackZ, H*0.42, sh, baseR, baseR*0.85, segs, false, true)
			b.AddDome(mfctSlotAccent, sx, sh, stackZ+baseR*0.7, 0.14, 0.18, 8, 3)
		}
	}
}

// mfctBuildChemical constructs an industrial steel-frame processing facility with clustered
// cylindrical storage tanks, distillation columns, overhead pipe racks, and catwalk ladders.
func mfctBuildChemical(b *mfctBuilder, cfg mfctNormalizedOpts, rng *mfctRNG) {
	L, W, H := cfg.length, cfg.width, cfg.height
	bays := cfg.bays
	segs := cfg.segments

	// Concrete containment pad with low bund curbs.
	padH := 0.35
	b.AddBoxY(mfctSlotWall, 0, 0, 0, L+1.2, padH, W+1.2)
	b.AddBoxY(mfctSlotWall, 0, padH, W*0.5+0.45, L+1.2, 0.30, 0.30)
	b.AddBoxY(mfctSlotWall, 0, padH, -W*0.5-0.45, L+1.2, 0.30, 0.30)

	// Open multi-tier steel-frame processing structure on the -X half.
	frameL := L * 0.48
	frameW := W * 0.72
	frameCX := -L * 0.24
	tiers := 3
	tierH := (H - padH) / float64(tiers)
	colCols := bays/2 + 2
	if colCols < 3 {
		colCols = 3
	}

	for c := 0; c < colCols; c++ {
		cx := frameCX - frameL*0.5 + frameL*float64(c)/float64(colCols-1)
		for _, cz := range []float64{-frameW * 0.5, 0, frameW * 0.5} {
			b.AddBoxY(mfctSlotMetal, cx, padH, cz, 0.26, H-padH, 0.26)
		}
	}
	// Grated catwalk decks & handrails at each tier.
	for t := 1; t <= tiers; t++ {
		ty := padH + float64(t)*tierH
		b.AddBoxY(mfctSlotRoof, frameCX, ty-0.14, 0, frameL+0.2, 0.14, frameW+0.2)
		// Perimeter safety handrails.
		b.AddBoxY(mfctSlotMetal, frameCX, ty+0.95, frameW*0.5+0.08, frameL+0.2, 0.08, 0.08)
		b.AddBoxY(mfctSlotMetal, frameCX, ty+0.95, -frameW*0.5-0.08, frameL+0.2, 0.08, 0.08)
		b.AddBoxY(mfctSlotMetal, frameCX-frameL*0.5-0.08, ty+0.95, 0, 0.08, 0.08, frameW+0.2)
	}
	// Catwalk ladder up the +Z face of the steel frame.
	b.addLadder(mfctSlotMetal, frameCX-frameL*0.25, frameW*0.5+0.22, padH, H+0.9, 0.55, 0, 1)

	// Compact control house inside/beside frame with glazed windows.
	ctrlL := math.Max(3.2, frameL*0.36)
	ctrlW := math.Max(3.0, frameW*0.42)
	ctrlH := tierH * 1.15
	b.AddBoxY(mfctSlotWall, frameCX-frameL*0.22, padH, frameW*0.18, ctrlL, ctrlH, ctrlW)
	b.addWindowZ(mfctSlotMetal, mfctSlotGlass, frameCX-frameL*0.22, padH+ctrlH*0.35, frameW*0.18+ctrlW*0.5, 1, ctrlL*0.72, ctrlH*0.44, 3, 1)

	// Clustered vertical domed storage tanks on +X half.
	tankBaseX := L * 0.24
	tankR := math.Min(2.4, math.Min(L*0.10, W*0.20))
	tankH := H * 0.72
	tankOffsets := [][2]float64{
		{-tankR * 1.25, -tankR * 1.20},
		{tankR * 1.25, -tankR * 1.20},
		{-tankR * 1.25, tankR * 1.20},
		{tankR * 1.25, tankR * 1.20},
	}
	for idx, off := range tankOffsets {
		tx := tankBaseX + off[0]
		tz := off[1]
		th := tankH * (0.90 + 0.16*float64(idx%2) + (rng.Float64()-0.5)*0.04)
		b.AddFrustum(mfctSlotWall, tx, tz, padH, padH+th, tankR, tankR, segs, true, true)
		b.AddDome(mfctSlotRoof, tx, padH+th, tz, tankR, tankR*0.36, segs, 4)
		// Welded reinforcement ring & access ladder.
		b.AddFrustum(mfctSlotMetal, tx, tz, padH+th*0.5-0.08, padH+th*0.5+0.08, tankR+0.07, tankR+0.07, segs, true, true)
		if idx < 2 {
			b.addLadder(mfctSlotMetal, tx, tz-tankR-0.16, padH, padH+th+0.2, 0.45, 0, -1)
		}
	}

	// Horizontal pressure vessel on concrete saddles in front yard (+Z).
	vesselR := math.Min(1.2, W*0.10)
	vesselLen := math.Min(6.5, L*0.28)
	vX := frameCX + frameL*0.20
	vZ := W*0.5 - vesselR*1.4
	vY := padH + vesselR*1.35
	b.AddCylinderOriented(mfctSlotMetal,
		mfctVec3{vX - vesselLen*0.5, vY, vZ},
		mfctVec3{vX + vesselLen*0.5, vY, vZ},
		vesselR, vesselR, segs, false, true, true)
	// Concrete saddles.
	b.AddBoxY(mfctSlotWall, vX-vesselLen*0.32, padH, vZ, 0.45, vesselR*0.9, vesselR*1.6)
	b.AddBoxY(mfctSlotWall, vX+vesselLen*0.32, padH, vZ, 0.45, vesselR*0.9, vesselR*1.6)

	// Overhead pipe rack linking steel frame and tank farm.
	rackY := H * 0.62
	rackX0 := frameCX + frameL*0.42
	rackX1 := tankBaseX + tankR*1.25
	for i := 0; i < 3; i++ {
		rx := rackX0 + (rackX1-rackX0)*float64(i)/2.0
		b.AddBoxY(mfctSlotMetal, rx, padH, -1.0, 0.22, rackY-padH+0.4, 0.22)
		b.AddBoxY(mfctSlotMetal, rx, padH, 1.0, 0.22, rackY-padH+0.4, 0.22)
		b.AddBoxY(mfctSlotMetal, rx, rackY, 0, 0.24, 0.22, 2.3)
	}
	for k := -1; k <= 1; k++ {
		pz := float64(k) * 0.62
		b.AddCylinderOriented(mfctSlotMetal,
			mfctVec3{frameCX, rackY + 0.34, pz},
			mfctVec3{tankBaseX + tankR*1.25, rackY + 0.34, pz},
			0.17, 0.17, 10, false, true, true)
	}

	// Tall distillation / fractionation columns rising to stackHeight.
	if cfg.stacks > 0 {
		colR := math.Max(0.70, math.Min(1.35, W*0.09))
		spacing := math.Max(colR*3.2, L*0.15)
		startX := frameCX - float64(cfg.stacks-1)*spacing*0.5
		colZ := -W*0.5 + colR*1.4
		for i := 0; i < cfg.stacks; i++ {
			cx := startX + float64(i)*spacing
			ch := cfg.stackHeight * (1.0 - float64(i%2)*0.08 + (rng.Float64()-0.5)*0.03)
			if i == 0 {
				ch = cfg.stackHeight
			}
			// Base skirt + main column + domed top + upper flare/vent tip.
			b.AddFrustum(mfctSlotWall, cx, colZ, padH, padH+2.0, colR*1.22, colR, segs, true, false)
			b.AddFrustum(mfctSlotMetal, cx, colZ, padH+2.0, ch-colR*0.9, colR, colR*0.88, segs, false, true)
			b.AddDome(mfctSlotMetal, cx, ch-colR*0.9, colZ, colR*0.88, colR*0.55, segs, 4)

			// Flanged distillation tray platforms & maintenance ladder.
			rings := 3
			for r := 1; r <= rings; r++ {
				ry := padH + 2.0 + (ch-padH-3.0)*float64(r)/float64(rings+1)
				b.AddFrustum(mfctSlotRoof, cx, colZ, ry-0.10, ry+0.10, colR*1.32, colR*1.32, segs, true, true)
			}
			b.addLadder(mfctSlotMetal, cx, colZ-colR-0.20, padH, ch-colR*0.9, 0.48, 0, -1)

			// Overhead condenser return pipe into frame & glowing beacon/flare at top.
			b.AddCylinderOriented(mfctSlotMetal,
				mfctVec3{cx, ch * 0.72, colZ + colR*0.8},
				mfctVec3{cx, rackY + 0.34, 0},
				0.18, 0.18, 8, false, true, true)
			b.AddDome(mfctSlotAccent, cx, ch-colR*0.35, colZ, 0.22, 0.35, 8, 3)
		}
	}
}

// mfctBuildSteampunk constructs an ornate brick-and-brass clockwork manufactory with exposed
// giant exterior cogwheels, copper boiler domes, and riveted steam chimneys.
func mfctBuildSteampunk(b *mfctBuilder, cfg mfctNormalizedOpts, rng *mfctRNG) {
	L, W, H := cfg.length, cfg.width, cfg.height
	bays := cfg.bays
	segs := cfg.segments

	plinthH := math.Min(0.65, H*0.08)
	// Heavy riveted stone/iron plinth & Victorian brick manufactory hall.
	b.AddBoxY(mfctSlotMetal, 0, 0, 0, L+0.6, plinthH, W+0.6)
	b.AddBoxY(mfctSlotWall, 0, plinthH, 0, L, H-plinthH, W)

	// Brass cornice bands & buttresses along the bays.
	b.AddBoxY(mfctSlotMetal, 0, plinthH+(H-plinthH)*0.50, 0, L+0.28, 0.24, W+0.28)
	b.AddBoxY(mfctSlotMetal, 0, H-0.28, 0, L+0.42, 0.32, W+0.42)

	bayW := L / float64(bays)
	for i := 0; i <= bays; i++ {
		px := -L*0.5 + float64(i)*bayW
		b.AddBoxY(mfctSlotWall, px, plinthH, W*0.5+0.12, 0.50, H-plinthH, 0.28)
		b.AddBoxY(mfctSlotWall, px, plinthH, -W*0.5-0.12, 0.50, H-plinthH, 0.28)
		b.AddBoxY(mfctSlotMetal, px, H-0.15, W*0.5+0.18, 0.62, 0.28, 0.38)
		b.AddBoxY(mfctSlotMetal, px, H-0.15, -W*0.5-0.18, 0.62, 0.28, 0.38)
	}

	// Steep oxidized-copper pitched roof with skylight ridge & dormer vents.
	roofRise := math.Max(2.6, H*0.36)
	b.AddGableRoof(mfctSlotRoof, mfctSlotWall, 0, H, 0, L, roofRise, W, 0.55)
	// Glazed skylight lantern along the ridge.
	b.AddBoxY(mfctSlotGlass, 0, H+roofRise*0.72, 0, L*0.64, roofRise*0.36, W*0.18)
	b.AddBoxY(mfctSlotMetal, 0, H+roofRise*1.08, 0, L*0.68, 0.16, W*0.22)

	// Glowing amber furnace windows along lower bays & glass windows on upper bays.
	winW := bayW * 0.52
	for i := 0; i < bays; i++ {
		bx := -L*0.5 + (float64(i)+0.5)*bayW
		b.addWindowZ(mfctSlotMetal, mfctSlotAccent, bx, plinthH+(H-plinthH)*0.12, -W*0.5, -1, winW, (H-plinthH)*0.30, 2, 2)
		b.addWindowZ(mfctSlotMetal, mfctSlotGlass, bx, plinthH+(H-plinthH)*0.56, -W*0.5, -1, winW, (H-plinthH)*0.28, 3, 2)
		if i == 0 || i == bays-1 {
			b.addWindowZ(mfctSlotMetal, mfctSlotGlass, bx, plinthH+(H-plinthH)*0.56, W*0.5, 1, winW, (H-plinthH)*0.28, 3, 2)
		}
	}

	// Giant interlocking exterior brass cogwheels mounted on +Z main facade.
	gearZ := W*0.5 + 0.55
	bigR := math.Min(H*0.42, L*0.18)
	medR := bigR * 0.68
	smallR := bigR * 0.46
	gearY := plinthH + (H-plinthH)*0.54
	rotSeed := rng.Float64() * 0.6

	// Main central giant cogwheel.
	b.addCogwheel(mfctSlotMetal, mfctVec3{0, gearY, gearZ}, mfctVec3{0, 0, 1}, bigR, 0.46, 16, 6, segs, rotSeed)
	b.AddCylinderOriented(mfctSlotMetal, mfctVec3{0, gearY, W * 0.42}, mfctVec3{0, gearY, gearZ + 0.45}, bigR*0.12, bigR*0.12, 10, false, true, true)
	// Meshing secondary cogwheel to the right (+X).
	medX := bigR*0.86 + medR*0.84
	medY := gearY - bigR*0.22
	b.addCogwheel(mfctSlotMetal, mfctVec3{medX, medY, gearZ + 0.08}, mfctVec3{0, 0, 1}, medR, 0.38, 12, 5, segs, -rotSeed*1.3+0.15)
	b.AddCylinderOriented(mfctSlotMetal, mfctVec3{medX, medY, W * 0.42}, mfctVec3{medX, medY, gearZ + 0.42}, medR*0.14, medR*0.14, 10, false, true, true)
	// Meshing upper-left cogwheel (-X).
	smX := -(bigR*0.80 + smallR*0.80)
	smY := gearY + bigR*0.36
	b.addCogwheel(mfctSlotMetal, mfctVec3{smX, smY, gearZ + 0.06}, mfctVec3{0, 0, 1}, smallR, 0.34, 10, 4, segs, -rotSeed*1.6+0.3)
	b.AddCylinderOriented(mfctSlotMetal, mfctVec3{smX, smY, W * 0.42}, mfctVec3{smX, smY, gearZ + 0.38}, smallR*0.15, smallR*0.15, 10, false, true, true)

	// Glowing furnace grate under the main gearworks on +Z facade.
	b.addWindowZ(mfctSlotMetal, mfctSlotAccent, 0, plinthH+0.25, W*0.5, 1, L*0.24, H*0.22, 4, 2)

	// Copper boiler domes on -X and +X boiler annexes.
	boilerR := math.Min(3.0, W*0.26)
	boilerH := H * 0.52
	for _, sign := range []float64{-1, 1} {
		bx := sign * (L*0.5 + boilerR*0.85)
		b.AddFrustum(mfctSlotWall, bx, 0, 0, boilerH, boilerR*1.06, boilerR, segs, true, true)
		b.AddFrustum(mfctSlotMetal, bx, 0, boilerH-0.15, boilerH+0.15, boilerR*1.10, boilerR*1.10, segs, true, true)
		b.AddDome(mfctSlotRoof, bx, boilerH+0.10, 0, boilerR, boilerR*0.92, segs, 6)
		// Brass finial spire on copper dome.
		b.AddFrustum(mfctSlotMetal, bx, 0, boilerH+boilerR*0.95, boilerH+boilerR*1.45, 0.24, 0.06, 10, true, true)
		// Glowing boiler core porthole.
		b.AddCylinderOriented(mfctSlotAccent,
			mfctVec3{bx + sign*boilerR*0.85, boilerH * 0.55, 0},
			mfctVec3{bx + sign*(boilerR*1.08), boilerH * 0.55, 0},
			boilerR*0.24, boilerR*0.24, 12, false, true, true)
		// Curved brass steam manifold pipe into main hall.
		b.AddCylinderOriented(mfctSlotMetal,
			mfctVec3{bx, boilerH + boilerR*0.55, 0},
			mfctVec3{sign * L * 0.45, H * 0.85, 0},
			0.28, 0.28, 10, false, true, true)
	}

	// Riveted iron-and-brass steam chimneys rising to stackHeight.
	if cfg.stacks > 0 {
		baseR := math.Max(0.85, math.Min(1.50, W*0.10))
		topR := baseR * 0.65
		spacing := math.Max(baseR*3.5, L*0.22)
		startX := -float64(cfg.stacks-1) * spacing * 0.5
		stackZ := -W*0.5 - baseR*1.35

		for i := 0; i < cfg.stacks; i++ {
			sx := startX + float64(i)*spacing
			sh := cfg.stackHeight * (1.0 + (rng.Float64()-0.5)*0.03)
			if i == 0 {
				sh = cfg.stackHeight
			}
			// Brick base + riveted metal shaft + flared brass bell-mouth crown.
			b.AddBoxY(mfctSlotWall, sx, 0, stackZ, baseR*2.3, H*0.30, baseR*2.3)
			b.AddFrustum(mfctSlotMetal, sx, stackZ, H*0.30, sh-0.8, baseR, topR, segs, false, true)
			b.AddFrustum(mfctSlotMetal, sx, stackZ, sh-0.8, sh, topR, topR*1.45, segs, true, true)
			// Riveted steam pressure collars.
			for k := 1; k <= 3; k++ {
				t := float64(k) / 4.0
				ry := H*0.30 + (sh-0.8-H*0.30)*t
				rr := baseR*(1-t) + topR*t
				b.AddFrustum(mfctSlotRoof, sx, stackZ, ry-0.14, ry+0.14, rr+0.14, rr+0.14, segs, true, true)
			}
			// Glowing amber lantern beacon on stack rim.
			b.AddDome(mfctSlotAccent, sx, sh, stackZ+topR*1.1, 0.18, 0.26, 8, 3)
		}
	}
}

func mfctNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mfctRNG struct {
	state uint64
}

func mfctNewRNG(seed int64) *mfctRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mfctRNG{state: s}
}

func (r *mfctRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfctRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mfctCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mfctCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mfctCleanZero(v[0]), mfctCleanZero(v[1]), mfctCleanZero(v[2])}
}

func mfctIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mfctParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mfctSRGBToLinear(float64(r) / 255.0),
		mfctSRGBToLinear(float64(g) / 255.0),
		mfctSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mfctSRGBToLinear(c float64) float64 {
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

func mfctWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshfactory-*.tmp")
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
