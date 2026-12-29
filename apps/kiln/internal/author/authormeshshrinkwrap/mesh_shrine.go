package authormeshshrinkwrap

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
	mshrnDefaultPreset       = "shinto"
	mshrnDefaultWidth        = 3.2
	mshrnDefaultDepth        = 3.6
	mshrnDefaultHeight       = 3.4
	mshrnDefaultSteps        = 3
	mshrnDefaultLanternCount = 2
	mshrnDefaultSegments     = 16
	mshrnDefaultStoneColor   = "#9a968e"
	mshrnDefaultWoodColor    = "#b83224"
	mshrnDefaultRoofColor    = "#3e464f"
	mshrnDefaultGlowColor    = "#ffb84d"
	mshrnDefaultSeed         = int64(1)

	mshrnMinSteps        = 0
	mshrnMaxSteps        = 8
	mshrnMinLanternCount = 0
	mshrnMaxLanternCount = 6
	mshrnMinSegments     = 6
	mshrnMaxSegments     = 64
	mshrnGlowStrength    = 1.85
)

// MeshShrineOptions configures BuildMeshShrine and WriteMeshShrineGLB.
type MeshShrineOptions struct {
	Preset       string
	Width        float64
	Depth        float64
	Height       float64
	Steps        int
	LanternCount int
	Segments     int
	StoneColor   string
	WoodColor    string
	RoofColor    string
	GlowColor    string
	Seed         int64
}

// DefaultMeshShrineOptions returns the default procedural shrine generator options.
func DefaultMeshShrineOptions() MeshShrineOptions {
	return MeshShrineOptions{
		Preset:       mshrnDefaultPreset,
		Width:        mshrnDefaultWidth,
		Depth:        mshrnDefaultDepth,
		Height:       mshrnDefaultHeight,
		Steps:        mshrnDefaultSteps,
		LanternCount: mshrnDefaultLanternCount,
		Segments:     mshrnDefaultSegments,
		StoneColor:   mshrnDefaultStoneColor,
		WoodColor:    mshrnDefaultWoodColor,
		RoofColor:    mshrnDefaultRoofColor,
		GlowColor:    mshrnDefaultGlowColor,
		Seed:         mshrnDefaultSeed,
	}
}

// MeshShrineReport summarizes a BuildMeshShrine or WriteMeshShrineGLB run.
type MeshShrineReport struct {
	Output       string     `json:"output,omitempty"`
	Preset       string     `json:"preset"`
	Width        float64    `json:"width"`
	Depth        float64    `json:"depth"`
	Height       float64    `json:"height"`
	Steps        int        `json:"steps"`
	LanternCount int        `json:"lanternCount"`
	Segments     int        `json:"segments"`
	Vertices     int        `json:"vertices"`
	Triangles    int        `json:"triangles"`
	Submeshes    int        `json:"submeshes"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
}

type mshrnNormalizedOpts struct {
	preset       string
	width        float64
	depth        float64
	height       float64
	steps        int
	lanternCount int
	segments     int
	stoneColor   [3]float64
	woodColor    [3]float64
	roofColor    [3]float64
	glowColor    [3]float64
	seed         int64
}

func mshrnNormalizeOptions(opts MeshShrineOptions) (mshrnNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mshrnDefaultPreset
	}
	switch preset {
	case "shinto", "wayside", "waypoint", "forest", "oasis":
	default:
		return mshrnNormalizedOpts{}, fmt.Errorf("gen mesh shrine: unsupported preset %q (want shinto, wayside, waypoint, forest, or oasis)", opts.Preset)
	}

	if !mshrnIsFinite(opts.Width) || opts.Width <= 0 {
		return mshrnNormalizedOpts{}, fmt.Errorf("gen mesh shrine: width must be finite and > 0, got %v", opts.Width)
	}
	if !mshrnIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mshrnNormalizedOpts{}, fmt.Errorf("gen mesh shrine: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mshrnIsFinite(opts.Height) || opts.Height <= 0 {
		return mshrnNormalizedOpts{}, fmt.Errorf("gen mesh shrine: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Steps < mshrnMinSteps || opts.Steps > mshrnMaxSteps {
		return mshrnNormalizedOpts{}, fmt.Errorf("gen mesh shrine: steps must be in [%d, %d], got %d", mshrnMinSteps, mshrnMaxSteps, opts.Steps)
	}
	if opts.LanternCount < mshrnMinLanternCount || opts.LanternCount > mshrnMaxLanternCount {
		return mshrnNormalizedOpts{}, fmt.Errorf("gen mesh shrine: lantern-count must be in [%d, %d], got %d", mshrnMinLanternCount, mshrnMaxLanternCount, opts.LanternCount)
	}
	if opts.Segments < mshrnMinSegments || opts.Segments > mshrnMaxSegments {
		return mshrnNormalizedOpts{}, fmt.Errorf("gen mesh shrine: segments must be in [%d, %d], got %d", mshrnMinSegments, mshrnMaxSegments, opts.Segments)
	}

	rawStone := strings.TrimSpace(opts.StoneColor)
	if rawStone == "" {
		rawStone = mshrnDefaultStoneColor
	}
	stoneColor, err := mshrnParseHexRGBLinear(rawStone)
	if err != nil {
		return mshrnNormalizedOpts{}, diag.Usagef("-stone-color: %v", err)
	}

	rawWood := strings.TrimSpace(opts.WoodColor)
	if rawWood == "" {
		rawWood = mshrnDefaultWoodColor
	}
	woodColor, err := mshrnParseHexRGBLinear(rawWood)
	if err != nil {
		return mshrnNormalizedOpts{}, diag.Usagef("-wood-color: %v", err)
	}

	rawRoof := strings.TrimSpace(opts.RoofColor)
	if rawRoof == "" {
		rawRoof = mshrnDefaultRoofColor
	}
	roofColor, err := mshrnParseHexRGBLinear(rawRoof)
	if err != nil {
		return mshrnNormalizedOpts{}, diag.Usagef("-roof-color: %v", err)
	}

	rawGlow := strings.TrimSpace(opts.GlowColor)
	if rawGlow == "" {
		rawGlow = mshrnDefaultGlowColor
	}
	glowColor, err := mshrnParseHexRGBLinear(rawGlow)
	if err != nil {
		return mshrnNormalizedOpts{}, diag.Usagef("-glow-color: %v", err)
	}

	return mshrnNormalizedOpts{
		preset:       preset,
		width:        opts.Width,
		depth:        opts.Depth,
		height:       opts.Height,
		steps:        opts.Steps,
		lanternCount: opts.LanternCount,
		segments:     opts.Segments,
		stoneColor:   stoneColor,
		woodColor:    woodColor,
		roofColor:    roofColor,
		glowColor:    glowColor,
		seed:         opts.Seed,
	}, nil
}

// BuildMeshShrine constructs a deterministic procedural shrine POI prop model.
func BuildMeshShrine(opts MeshShrineOptions) (*scenemodel.Built, MeshShrineReport, error) {
	cfg, err := mshrnNormalizeOptions(opts)
	if err != nil {
		return nil, MeshShrineReport{}, err
	}

	stone := &mshrnSubmesh{}
	wood := &mshrnSubmesh{}
	roof := &mshrnSubmesh{}
	glow := &mshrnSubmesh{}
	rng := mshrnNewRNG(cfg.seed)

	switch cfg.preset {
	case "shinto":
		mshrnBuildShinto(cfg, rng, stone, wood, roof, glow)
	case "wayside":
		mshrnBuildWayside(cfg, rng, stone, wood, roof, glow)
	case "waypoint":
		mshrnBuildWaypoint(cfg, rng, stone, wood, roof, glow)
	case "forest":
		mshrnBuildForest(cfg, rng, stone, wood, roof, glow)
	case "oasis":
		mshrnBuildOasis(cfg, rng, stone, wood, roof, glow)
	}

	stoneMat, woodMat, roofMat, glowMat := mshrnBuildMaterials(cfg)

	type mshrnGroup struct {
		mesh *mshrnSubmesh
		mat  scenemodel.Material
	}
	groups := []mshrnGroup{
		{stone, stoneMat},
		{wood, woodMat},
		{roof, roofMat},
		{glow, glowMat},
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	for _, g := range groups {
		if len(g.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   authorwinding.FaceOutward(g.mesh.positions, g.mesh.normals, g.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("shrine")
	if err := root.AddChild(node); err != nil {
		return nil, MeshShrineReport{}, fmt.Errorf("gen mesh shrine: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"shrine": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "shrine",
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

	rep := MeshShrineReport{
		Preset:       cfg.preset,
		Width:        cfg.width,
		Depth:        cfg.depth,
		Height:       cfg.height,
		Steps:        cfg.steps,
		LanternCount: cfg.lanternCount,
		Segments:     cfg.segments,
		Vertices:     totalVerts,
		Triangles:    totalTris,
		Submeshes:    len(parts),
		BoundsMin:    mshrnCleanVec3(bMin),
		BoundsMax:    mshrnCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshShrineGLB generates a procedural shrine prop and writes it atomically to outPath.
func WriteMeshShrineGLB(outPath string, opts MeshShrineOptions) (MeshShrineReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshShrineReport{}, errors.New("gen mesh shrine: output path is required")
	}

	built, rep, err := BuildMeshShrine(opts)
	if err != nil {
		return MeshShrineReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshShrineReport{}, fmt.Errorf("gen mesh shrine: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshShrineReport{}, fmt.Errorf("gen mesh shrine: mkdir: %w", err)
	}
	if err := mshrnWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshShrineReport{}, fmt.Errorf("gen mesh shrine: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mshrnBuildMaterials(cfg mshrnNormalizedOpts) (scenemodel.Material, scenemodel.Material, scenemodel.Material, scenemodel.Material) {
	stoneRough, stoneMetal := float32(0.84), float32(0.04)
	woodRough, woodMetal := float32(0.54), float32(0.06)
	roofRough, roofMetal := float32(0.46), float32(0.24)
	glowRough, glowMetal := float32(0.22), float32(0.05)

	switch cfg.preset {
	case "wayside":
		// Wrought-iron grate uses wood slot with higher metalness.
		woodRough, woodMetal = 0.42, 0.72
		roofRough, roofMetal = 0.62, 0.08
	case "waypoint":
		stoneRough, stoneMetal = 0.78, 0.08
		woodRough, woodMetal = 0.34, 0.78
		roofRough, roofMetal = 0.48, 0.32
		glowRough, glowMetal = 0.14, 0.10
	case "forest":
		stoneRough, stoneMetal = 0.90, 0.02
		woodRough, woodMetal = 0.82, 0.02
		roofRough, roofMetal = 0.86, 0.02
		glowRough, glowMetal = 0.28, 0.02
	case "oasis":
		stoneRough, stoneMetal = 0.86, 0.04
		// Gilded solar emblem and bronze brazier frames.
		woodRough, woodMetal = 0.28, 0.85
		roofRough, roofMetal = 0.44, 0.48
	}

	stoneMat := scenemodel.Material{
		Name: "shrine_stone",
		BaseColor: math3d.Vec4{
			X: float32(cfg.stoneColor[0]),
			Y: float32(cfg.stoneColor[1]),
			Z: float32(cfg.stoneColor[2]),
			W: 1.0,
		},
		Roughness: stoneRough,
		Metallic:  stoneMetal,
	}
	woodMat := scenemodel.Material{
		Name:        "shrine_wood",
		DoubleSided: true,
		BaseColor: math3d.Vec4{
			X: float32(cfg.woodColor[0]),
			Y: float32(cfg.woodColor[1]),
			Z: float32(cfg.woodColor[2]),
			W: 1.0,
		},
		Roughness: woodRough,
		Metallic:  woodMetal,
	}
	roofMat := scenemodel.Material{
		Name: "shrine_roof",
		BaseColor: math3d.Vec4{
			X: float32(cfg.roofColor[0]),
			Y: float32(cfg.roofColor[1]),
			Z: float32(cfg.roofColor[2]),
			W: 1.0,
		},
		Roughness: roofRough,
		Metallic:  roofMetal,
	}
	glowMat := scenemodel.Material{
		Name: "shrine_glow",
		BaseColor: math3d.Vec4{
			X: float32(cfg.glowColor[0]),
			Y: float32(cfg.glowColor[1]),
			Z: float32(cfg.glowColor[2]),
			W: 1.0,
		},
		Emissive: math3d.Vec3{
			X: float32(cfg.glowColor[0] * mshrnGlowStrength),
			Y: float32(cfg.glowColor[1] * mshrnGlowStrength),
			Z: float32(cfg.glowColor[2] * mshrnGlowStrength),
		},
		Roughness: glowRough,
		Metallic:  glowMetal,
	}
	return stoneMat, woodMat, roofMat, glowMat
}

// --- Geometry submesh and vector primitives ---

type mshrnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mshrnSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mshrnNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mshrnSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mshrnSubmesh) AddFlatQuad(a, b, c, d mshrnVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mshrnTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, u1, v0)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

func (m *mshrnSubmesh) AddFlatTri(a, b, c mshrnVec3, au, av, bu, bv, cu, cv float64) {
	nx, ny, nz := mshrnTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, au, av)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, bu, bv)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, cu, cv)
	m.AddTri(ia, ib, ic)
}

type mshrnVec3 struct {
	x, y, z float64
}

func mshrnAdd(a, b mshrnVec3) mshrnVec3 { return mshrnVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mshrnSub(a, b mshrnVec3) mshrnVec3 { return mshrnVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mshrnScale(a mshrnVec3, s float64) mshrnVec3 { return mshrnVec3{a.x * s, a.y * s, a.z * s} }

func mshrnCross(a, b mshrnVec3) mshrnVec3 {
	return mshrnVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mshrnLen(a mshrnVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mshrnUnit(a mshrnVec3) mshrnVec3 {
	nx, ny, nz := mshrnNormalize3(a.x, a.y, a.z)
	return mshrnVec3{nx, ny, nz}
}

func mshrnOrthoBasis(axis mshrnVec3) (mshrnVec3, mshrnVec3, mshrnVec3) {
	w := mshrnUnit(axis)
	ref := mshrnVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mshrnVec3{1, 0, 0}
	}
	u := mshrnUnit(mshrnCross(ref, w))
	v := mshrnUnit(mshrnCross(w, u))
	return u, v, w
}

// mshrnAddBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mshrnAddBox(m *mshrnSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	p000 := mshrnVec3{x0, y0, z0}
	p100 := mshrnVec3{x1, y0, z0}
	p110 := mshrnVec3{x1, y1, z0}
	p010 := mshrnVec3{x0, y1, z0}
	p001 := mshrnVec3{x0, y0, z1}
	p101 := mshrnVec3{x1, y0, z1}
	p111 := mshrnVec3{x1, y1, z1}
	p011 := mshrnVec3{x0, y1, z1}

	// +Z front
	m.AddFlatQuad(p001, p101, p111, p011, 0, 0, 1, 1)
	// -Z back
	m.AddFlatQuad(p100, p000, p010, p110, 0, 0, 1, 1)
	// +X right
	m.AddFlatQuad(p101, p100, p110, p111, 0, 0, 1, 1)
	// -X left
	m.AddFlatQuad(p000, p001, p011, p010, 0, 0, 1, 1)
	// +Y top
	m.AddFlatQuad(p011, p111, p110, p010, 0, 0, 1, 1)
	// -Y bottom
	m.AddFlatQuad(p000, p100, p101, p001, 0, 0, 1, 1)
}

// mshrnAddTaperedBox adds a vertically tapered frustum box from y0 to y0+h.
func mshrnAddTaperedBox(m *mshrnSubmesh, cx, y0, cz, sx0, sz0, sx1, sz1, h float64) {
	if h <= 1e-8 {
		return
	}
	y1 := y0 + h
	hx0, hz0 := sx0*0.5, sz0*0.5
	hx1, hz1 := sx1*0.5, sz1*0.5

	b00 := mshrnVec3{cx - hx0, y0, cz - hz0}
	b10 := mshrnVec3{cx + hx0, y0, cz - hz0}
	b11 := mshrnVec3{cx + hx0, y0, cz + hz0}
	b01 := mshrnVec3{cx - hx0, y0, cz + hz0}

	t00 := mshrnVec3{cx - hx1, y1, cz - hz1}
	t10 := mshrnVec3{cx + hx1, y1, cz - hz1}
	t11 := mshrnVec3{cx + hx1, y1, cz + hz1}
	t01 := mshrnVec3{cx - hx1, y1, cz + hz1}

	m.AddFlatQuad(b01, b11, t11, t01, 0, 0, 1, 1) // +Z
	m.AddFlatQuad(b10, b00, t00, t10, 0, 0, 1, 1) // -Z
	m.AddFlatQuad(b11, b10, t10, t11, 0, 0, 1, 1) // +X
	m.AddFlatQuad(b00, b01, t01, t00, 0, 0, 1, 1) // -X
	if sx1 > 1e-6 && sz1 > 1e-6 {
		m.AddFlatQuad(t01, t11, t10, t00, 0, 0, 1, 1) // +Y
	}
	if sx0 > 1e-6 && sz0 > 1e-6 {
		m.AddFlatQuad(b00, b10, b11, b01, 0, 0, 1, 1) // -Y
	}
}

// mshrnAddCylinderOriented builds a frustum or polygonal prism along p0 -> p1.
func mshrnAddCylinderOriented(m *mshrnSubmesh, p0, p1 mshrnVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mshrnSub(p1, p0)
	length := mshrnLen(axis)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mshrnOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mshrnVec3, rad, angle float64) mshrnVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mshrnAdd(base, mshrnAdd(mshrnScale(uAxis, rad*c), mshrnScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mshrnVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mshrnAdd(mshrnScale(uAxis, c), mshrnScale(vAxis, s))
		return mshrnUnit(mshrnAdd(mshrnScale(radDir, nr), mshrnScale(wAxis, nw)))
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
		nStart := mshrnScale(wAxis, -1)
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

type mshrnProfilePt struct {
	y float64
	r float64
}

// mshrnAddLathe revolves a vertical profile around (cx, cz).
func mshrnAddLathe(m *mshrnSubmesh, cx, cz float64, pts []mshrnProfilePt, segments int, capBottom, capTop bool) {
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
		p0, p1 := pts[i], pts[i+1]
		dy, dr := p1.y-p0.y, p1.r-p0.r
		lenM := math.Hypot(dy, dr)
		if lenM < 1e-9 {
			continue
		}
		nr, ny := dy/lenM, -dr/lenM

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

			if p0.r > 1e-8 {
				m.AddTri(va, vd, vc)
			}
			if p1.r > 1e-8 {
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

// mshrnAddCurvedBeam sweeps a rectangular cross-section (width 2*halfW along side, height 2*halfH along up) along pts.
func mshrnAddCurvedBeam(m *mshrnSubmesh, pts []mshrnVec3, halfW, halfH float64, sideHint mshrnVec3) {
	if len(pts) < 2 || halfW <= 1e-8 || halfH <= 1e-8 {
		return
	}
	rings := make([][4]mshrnVec3, len(pts))
	for i, p := range pts {
		var tangent mshrnVec3
		switch i {
		case 0:
			tangent = mshrnSub(pts[1], pts[0])
		case len(pts) - 1:
			tangent = mshrnSub(pts[i], pts[i-1])
		default:
			tangent = mshrnSub(pts[i+1], pts[i-1])
		}
		tDir := mshrnUnit(tangent)
		side := mshrnCross(tDir, sideHint)
		if mshrnLen(side) < 1e-5 {
			side, _, _ = mshrnOrthoBasis(tDir)
		} else {
			side = mshrnUnit(side)
		}
		up := mshrnUnit(mshrnCross(side, tDir))
		// 4 corners in CCW order looking along +tDir.
		rings[i] = [4]mshrnVec3{
			mshrnAdd(p, mshrnAdd(mshrnScale(side, -halfW), mshrnScale(up, -halfH))),
			mshrnAdd(p, mshrnAdd(mshrnScale(side, halfW), mshrnScale(up, -halfH))),
			mshrnAdd(p, mshrnAdd(mshrnScale(side, halfW), mshrnScale(up, halfH))),
			mshrnAdd(p, mshrnAdd(mshrnScale(side, -halfW), mshrnScale(up, halfH))),
		}
	}

	nSegs := len(pts) - 1
	for i := 0; i < nSegs; i++ {
		v0 := float64(i) / float64(nSegs)
		v1 := float64(i+1) / float64(nSegs)
		r0, r1 := rings[i], rings[i+1]
		for k := 0; k < 4; k++ {
			kn := (k + 1) % 4
			m.AddFlatQuad(r0[kn], r0[k], r1[k], r1[kn], 1, v0, 0, v1)
		}
	}
	// Start and end caps.
	rStart := rings[0]
	m.AddFlatQuad(rStart[0], rStart[3], rStart[2], rStart[1], 0, 0, 1, 1)
	rEnd := rings[len(rings)-1]
	m.AddFlatQuad(rEnd[0], rEnd[1], rEnd[2], rEnd[3], 0, 0, 1, 1)
}

// mshrnAddGableRoof builds a pitched roof with optional upward-curved eaves along X, ridge along Z.
func mshrnAddGableRoof(m *mshrnSubmesh, cx, yBase, cz, width, depth, ridgeH, curveLift, thickness float64) {
	halfW := width * 0.5
	halfD := depth * 0.5
	steps := 4
	// Build two sloped slabs (-X and +X) with slight upward curve near eaves.
	for _, sign := range []float64{-1, 1} {
		for i := 0; i < steps; i++ {
			t0 := float64(i) / float64(steps)
			t1 := float64(i+1) / float64(steps)
			x0 := cx + sign*t0*halfW
			x1 := cx + sign*t1*halfW
			y0 := yBase + ridgeH*(1.0-t0) + curveLift*t0*t0
			y1 := yBase + ridgeH*(1.0-t1) + curveLift*t1*t1

			aTop := mshrnVec3{x0, y0 + thickness, cz - halfD}
			bTop := mshrnVec3{x0, y0 + thickness, cz + halfD}
			cTop := mshrnVec3{x1, y1 + thickness, cz + halfD}
			dTop := mshrnVec3{x1, y1 + thickness, cz - halfD}

			aBot := mshrnVec3{x0, y0, cz - halfD}
			bBot := mshrnVec3{x0, y0, cz + halfD}
			cBot := mshrnVec3{x1, y1, cz + halfD}
			dBot := mshrnVec3{x1, y1, cz - halfD}

			if sign > 0 {
				m.AddFlatQuad(aTop, bTop, cTop, dTop, t0, 0, t1, 1)
				m.AddFlatQuad(dBot, cBot, bBot, aBot, t0, 0, t1, 1)
				m.AddFlatQuad(bBot, cBot, cTop, bTop, t0, 0, t1, 1)
				m.AddFlatQuad(dBot, aBot, aTop, dTop, t0, 0, t1, 1)
			} else {
				m.AddFlatQuad(dTop, cTop, bTop, aTop, t0, 0, t1, 1)
				m.AddFlatQuad(aBot, bBot, cBot, dBot, t0, 0, t1, 1)
				m.AddFlatQuad(cBot, bBot, bTop, cTop, t0, 0, t1, 1)
				m.AddFlatQuad(aBot, dBot, dTop, aTop, t0, 0, t1, 1)
			}
			if i == steps-1 {
				if sign > 0 {
					m.AddFlatQuad(cBot, dBot, dTop, cTop, 0, 0, 1, 1)
				} else {
					m.AddFlatQuad(dBot, cBot, cTop, dTop, 0, 0, 1, 1)
				}
			}
		}
	}
	// Front and back gable triangular walls.
	eaveY := yBase + curveLift
	peakY := yBase + ridgeH
	m.AddFlatTri(
		mshrnVec3{cx - halfW*0.86, eaveY, cz + halfD*0.92},
		mshrnVec3{cx + halfW*0.86, eaveY, cz + halfD*0.92},
		mshrnVec3{cx, peakY, cz + halfD*0.92},
		0, 0, 1, 0, 0.5, 1,
	)
	m.AddFlatTri(
		mshrnVec3{cx + halfW*0.86, eaveY, cz - halfD*0.92},
		mshrnVec3{cx - halfW*0.86, eaveY, cz - halfD*0.92},
		mshrnVec3{cx, peakY, cz - halfD*0.92},
		0, 0, 1, 0, 0.5, 1,
	)
}

// mshrnAddCrystalPrism builds a faceted double-terminated crystal centered at (cx, cy, cz).
func mshrnAddCrystalPrism(m *mshrnSubmesh, cx, cy, cz, radius, halfH float64, sides int) {
	if sides < 4 {
		sides = 6
	}
	midH := halfH * 0.45
	topTip := mshrnVec3{cx, cy + halfH, cz}
	botTip := mshrnVec3{cx, cy - halfH, cz}

	for i := 0; i < sides; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(sides)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(sides)
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)

		b0 := mshrnVec3{cx + radius*math.Cos(a0), cy - midH, cz + radius*math.Sin(a0)}
		b1 := mshrnVec3{cx + radius*math.Cos(a1), cy - midH, cz + radius*math.Sin(a1)}
		t0 := mshrnVec3{cx + radius*math.Cos(a0), cy + midH, cz + radius*math.Sin(a0)}
		t1 := mshrnVec3{cx + radius*math.Cos(a1), cy + midH, cz + radius*math.Sin(a1)}

		m.AddFlatQuad(b1, b0, t0, t1, u0, 0.25, u1, 0.75)
		m.AddFlatTri(t1, t0, topTip, u0, 0.75, u1, 0.75, 0.5*(u0+u1), 1.0)
		m.AddFlatTri(b0, b1, botTip, u0, 0.25, u1, 0.25, 0.5*(u0+u1), 0.0)
	}
}

// mshrnAddStoneLantern builds a classic stone tōrō lantern grounded at yBase.
func mshrnAddStoneLantern(stone, roof, glow *mshrnSubmesh, cx, yBase, cz, height float64, segs int) {
	latheSegs := segs
	if latheSegs > 16 {
		latheSegs = 16
	}
	if latheSegs < 6 {
		latheSegs = 6
	}
	rBase := height * 0.24
	rShaft := height * 0.095
	rPlat := height * 0.22
	rCap := height * 0.28

	// Hexagonal base, column shaft, and firebox platform.
	baseProfile := []mshrnProfilePt{
		{y: yBase, r: rBase},
		{y: yBase + height*0.10, r: rBase * 0.96},
		{y: yBase + height*0.15, r: rShaft * 1.25},
		{y: yBase + height*0.48, r: rShaft},
		{y: yBase + height*0.54, r: rPlat},
		{y: yBase + height*0.60, r: rPlat * 0.96},
	}
	mshrnAddLathe(stone, cx, cz, baseProfile, 6, true, true)

	// Corner firebox pillars around the glowing lantern core.
	fbY0 := yBase + height*0.60
	fbY1 := yBase + height*0.78
	pillarRing := rPlat * 0.68
	for i := 0; i < 4; i++ {
		ang := math.Pi*0.25 + float64(i)*math.Pi*0.5
		px := cx + pillarRing*math.Cos(ang)
		pz := cz + pillarRing*math.Sin(ang)
		mshrnAddCylinderOriented(stone, mshrnVec3{px, fbY0, pz}, mshrnVec3{px, fbY1, pz}, height*0.024, height*0.024, 6, ang, true, false, false)
	}

	// Emissive warm lantern core.
	mshrnAddCylinderOriented(glow, mshrnVec3{cx, fbY0 + height*0.02, cz}, mshrnVec3{cx, fbY1 - height*0.02, cz}, rPlat*0.42, rPlat*0.42, latheSegs, 0, false, true, true)

	// Pagoda umbrella cap + lotus jewel finial.
	capProfile := []mshrnProfilePt{
		{y: fbY1, r: rCap},
		{y: yBase + height*0.82, r: rCap * 0.98},
		{y: yBase + height*0.91, r: rCap * 0.36},
		{y: yBase + height*0.94, r: rCap * 0.18},
		{y: yBase + height*0.97, r: rCap * 0.22},
		{y: yBase + height*1.00, r: 0.002},
	}
	mshrnAddLathe(roof, cx, cz, capProfile, 6, true, false)
}

// mshrnAddBrazier builds a stepped desert sandstone & gilded bronze brazier with glowing embers.
func mshrnAddBrazier(stone, wood, glow *mshrnSubmesh, cx, yBase, cz, height float64, segs int) {
	bSegs := segs
	if bSegs > 16 {
		bSegs = 16
	}
	if bSegs < 6 {
		bSegs = 6
	}
	rBase := height * 0.32
	mshrnAddTaperedBox(stone, cx, yBase, cz, rBase*2.0, rBase*2.0, rBase*1.72, rBase*1.72, height*0.16)
	mshrnAddTaperedBox(stone, cx, yBase+height*0.16, cz, rBase*1.45, rBase*1.45, rBase*1.12, rBase*1.12, height*0.48)
	mshrnAddTaperedBox(stone, cx, yBase+height*0.64, cz, rBase*1.58, rBase*1.58, rBase*1.64, rBase*1.64, height*0.10)

	// Bronze/gilded bowl rim.
	bowl := []mshrnProfilePt{
		{y: yBase + height*0.74, r: rBase * 0.72},
		{y: yBase + height*0.86, r: rBase * 0.96},
		{y: yBase + height*0.92, r: rBase * 0.92},
	}
	mshrnAddLathe(wood, cx, cz, bowl, bSegs, true, true)

	// Glowing ember mound.
	ember := []mshrnProfilePt{
		{y: yBase + height*0.86, r: rBase * 0.78},
		{y: yBase + height*0.95, r: rBase * 0.54},
		{y: yBase + height*1.00, r: 0.004},
	}
	mshrnAddLathe(glow, cx, cz, ember, bSegs, false, false)
}

// --- Preset builders ---

// mshrnBuildShinto constructs a Japanese Shinto torii entrance gate, stone pathway steps,
// miniature curved-roof timber hokora shrine house on a stone pedestal, offering box,
// and flanking stone tōrō lanterns.
func mshrnBuildShinto(cfg mshrnNormalizedOpts, rng *mshrnRNG, stone, wood, roof, glow *mshrnSubmesh) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	// Rear stone sanctuary terrace + front stone pathway steps.
	terraceH := math.Min(0.18*H, 0.14*float64(cfg.steps)+0.10)
	if cfg.steps == 0 {
		terraceH = 0.08 * H
	}
	terraceW := W * 0.76
	terraceD := D * 0.46
	terraceZ := -D * 0.22
	mshrnAddTaperedBox(stone, 0, 0, terraceZ, terraceW*1.04, terraceD*1.04, terraceW, terraceD, terraceH)

	// Stone pathway flagstone base from front to terrace.
	pathStartZ := D * 0.46
	pathEndZ := terraceZ + terraceD*0.5
	mshrnAddBox(stone, 0, 0.025, 0.5*(pathStartZ+pathEndZ), W*0.42, 0.05, math.Abs(pathStartZ-pathEndZ))

	if cfg.steps > 0 {
		stepRun := (D * 0.18) / float64(cfg.steps)
		stepRise := terraceH / float64(cfg.steps)
		for i := 0; i < cfg.steps; i++ {
			sh := stepRise * float64(i+1)
			sz := pathEndZ + stepRun*(float64(cfg.steps-i)-0.5)
			sw := W*0.44 + float64(cfg.steps-1-i)*0.04
			mshrnAddBox(stone, 0, sh*0.5, sz, sw, sh, stepRun*1.06)
		}
	}

	// Vermilion Torii entrance gate at front (+Z side), reaching exact Y = H.
	toriiZ := D * 0.30
	spanHalf := W * 0.34
	pillarR := math.Min(W, H) * 0.046
	tilt := spanHalf * 0.06
	pillarTopY := H * 0.89

	for _, sign := range []float64{-1, 1} {
		// Dark stone kamebara pillar base.
		mshrnAddCylinderOriented(stone,
			mshrnVec3{sign * spanHalf, 0, toriiZ},
			mshrnVec3{sign * spanHalf, H * 0.11, toriiZ},
			pillarR*1.42, pillarR*1.26, segs, 0, false, true, true)
		// Slightly inward-leaning vermilion hashira pillar.
		mshrnAddCylinderOriented(wood,
			mshrnVec3{sign * spanHalf, H * 0.09, toriiZ},
			mshrnVec3{sign * (spanHalf - tilt), pillarTopY, toriiZ},
			pillarR, pillarR*0.90, segs, 0, false, false, true)
		// Daiwa collar ring near top of pillar.
		mshrnAddCylinderOriented(roof,
			mshrnVec3{sign * (spanHalf - tilt*0.92), pillarTopY - H*0.04, toriiZ},
			mshrnVec3{sign * (spanHalf - tilt), pillarTopY, toriiZ},
			pillarR*1.12, pillarR*1.12, segs, 0, false, true, true)
	}

	// Lower tie-beam (nuki) extending past both pillars + central gakuzuka strut.
	nukiY := H * 0.72
	mshrnAddBox(wood, 0, nukiY, toriiZ, spanHalf*2.58, H*0.055, pillarR*1.25)
	// Central tablet strut between nuki and shimaki.
	mshrnAddBox(wood, 0, H*0.805, toriiZ, pillarR*1.7, H*0.13, pillarR*1.35)
	mshrnAddBox(roof, 0, H*0.805, toriiZ+pillarR*0.72, pillarR*1.25, H*0.095, pillarR*0.35)

	// Curved upper lintel: shimaki (vermilion wood) + kasagi (dark roof cap) reaching Y = H.
	curvePts := 9
	lintelHalfW := spanHalf * 1.48
	kasagiHalfH := H * 0.026
	shimakiHalfH := H * 0.022
	kasagiPts := make([]mshrnVec3, curvePts)
	shimakiPts := make([]mshrnVec3, curvePts)
	lift := H * 0.075
	baseKasagiY := H - kasagiHalfH - lift
	for i := 0; i < curvePts; i++ {
		u := -1.0 + 2.0*float64(i)/float64(curvePts-1)
		x := u * lintelHalfW
		curve := lift * u * u
		kasagiPts[i] = mshrnVec3{x, baseKasagiY + curve, toriiZ}
		shimakiPts[i] = mshrnVec3{x, baseKasagiY - kasagiHalfH - shimakiHalfH*0.85 + curve*0.82, toriiZ}
	}
	mshrnAddCurvedBeam(wood, shimakiPts, pillarR*1.18, shimakiHalfH, mshrnVec3{0, 1, 0})
	mshrnAddCurvedBeam(roof, kasagiPts, pillarR*1.42, kasagiHalfH, mshrnVec3{0, 1, 0})

	// Miniature timber Hokora shrine house on stone pedestal at rear (-Z).
	hokoraZ := terraceZ - terraceD*0.06
	pedH := H * 0.14
	hokW := W * 0.44
	hokD := D * 0.30
	mshrnAddTaperedBox(stone, 0, terraceH, hokoraZ, hokW*1.16, hokD*1.18, hokW*1.04, hokD*1.06, pedH)

	bodyY0 := terraceH + pedH
	bodyH := H * 0.30
	mshrnAddBox(wood, 0, bodyY0+bodyH*0.5, hokoraZ, hokW*0.84, bodyH, hokD*0.78)
	// Front veranda deck and posts.
	verandaZ := hokoraZ + hokD*0.44
	mshrnAddBox(wood, 0, bodyY0+bodyH*0.08, verandaZ, hokW*0.92, bodyH*0.14, hokD*0.24)
	for _, sign := range []float64{-1, 1} {
		mshrnAddCylinderOriented(wood,
			mshrnVec3{sign * hokW * 0.38, bodyY0 + bodyH*0.12, verandaZ + hokD*0.06},
			mshrnVec3{sign * hokW * 0.38, bodyY0 + bodyH*0.98, verandaZ + hokD*0.06},
			hokW*0.032, hokW*0.030, 8, 0, false, false, true)
	}
	// Warm sanctuary interior glow behind doorway frame.
	mshrnAddBox(glow, 0, bodyY0+bodyH*0.50, hokoraZ+hokD*0.395, hokW*0.28, bodyH*0.54, 0.04)

	// Curved overhanging hokora roof + ridge beam.
	roofBaseY := bodyY0 + bodyH*0.92
	roofRidgeH := H * 0.18
	mshrnAddGableRoof(roof, 0, roofBaseY, hokoraZ+hokD*0.06, hokW*1.36, hokD*1.34, roofRidgeH, H*0.035, H*0.025)
	mshrnAddBox(roof, 0, roofBaseY+roofRidgeH+H*0.03, hokoraZ+hokD*0.06, hokW*0.12, H*0.045, hokD*1.38)

	// Offering box (saisen-bako) in front of the hokora.
	boxW := hokW * 0.56
	boxH := H * 0.10
	boxD := hokD * 0.30
	boxZ := terraceZ + terraceD*0.30
	mshrnAddTaperedBox(wood, 0, terraceH, boxZ, boxW, boxD, boxW*1.06, boxD*1.06, boxH)
	// Slatted top grate bars.
	for i := -1; i <= 1; i++ {
		mshrnAddBox(roof, float64(i)*boxW*0.26, terraceH+boxH+0.012, boxZ, boxW*0.09, 0.022, boxD*0.92)
	}

	// Flanking stone tōrō lanterns along the approach.
	mshrnPlaceFlankingLanterns(cfg, rng, stone, roof, glow, W*0.40, 0.04*D, -D*0.12, 0.38*H, segs)
}

// mshrnBuildWayside constructs a medieval European carved stone roadside niche pillar
// on a stepped plinth with pitched slate cap, wrought-iron candle grate, and glowing votive candles.
func mshrnBuildWayside(cfg mshrnNormalizedOpts, rng *mshrnRNG, stone, wood, roof, glow *mshrnSubmesh) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	// Stepped octagonal/square stone plinth grounded at Y = 0.
	baseW := math.Min(W, D) * 0.66
	plinthH := H * 0.16
	stepCount := cfg.steps
	if stepCount == 0 {
		mshrnAddTaperedBox(stone, 0, 0, 0, baseW, baseW, baseW*0.92, baseW*0.92, plinthH)
	} else {
		tierH := plinthH / float64(stepCount)
		for i := 0; i < stepCount; i++ {
			frac := float64(i) / float64(stepCount)
			tw := baseW * (1.0 - 0.32*frac)
			mshrnAddTaperedBox(stone, 0, float64(i)*tierH, 0, tw, tw, tw*0.96, tw*0.96, tierH)
		}
	}

	// Chamfered stone shaft rising from plinth to niche sill.
	shaftY0 := plinthH
	shaftH := H * 0.28
	shaftW := baseW * 0.44
	mshrnAddTaperedBox(stone, 0, shaftY0, 0, shaftW*1.12, shaftW*1.12, shaftW, shaftW, shaftH)

	// Carved projecting sill corbel below the niche.
	sillY0 := shaftY0 + shaftH
	sillH := H * 0.055
	nicheW := baseW * 0.62
	nicheD := baseW * 0.56
	mshrnAddTaperedBox(stone, 0, sillY0, 0, shaftW*1.04, shaftW*1.04, nicheW*1.08, nicheD*1.08, sillH)

	// Recessed stone shrine alcove (back wall + left/right side walls + top lintel).
	alcY0 := sillY0 + sillH
	alcH := H * 0.27
	wallT := nicheW * 0.16
	mshrnAddBox(stone, 0, alcY0+alcH*0.5, -nicheD*0.5+wallT*0.5, nicheW, alcH, wallT)
	mshrnAddBox(stone, -nicheW*0.5+wallT*0.5, alcY0+alcH*0.5, 0, wallT, alcH, nicheD)
	mshrnAddBox(stone, nicheW*0.5-wallT*0.5, alcY0+alcH*0.5, 0, wallT, alcH, nicheD)
	// Cornice lintel above niche.
	lintelY0 := alcY0 + alcH
	lintelH := H * 0.04
	mshrnAddTaperedBox(stone, 0, lintelY0, 0, nicheW*1.04, nicheD*1.04, nicheW*1.14, nicheD*1.14, lintelH)

	// Wrought-iron protective candle grate (vertical bars + horizontal crossbars) across niche opening.
	grateZ := nicheD*0.5 - wallT*0.35
	innerW := nicheW - wallT*2.0
	barR := math.Max(0.008, innerW*0.025)
	barCount := 5
	for i := 0; i < barCount; i++ {
		bx := -innerW*0.42 + innerW*0.84*float64(i)/float64(barCount-1)
		mshrnAddCylinderOriented(wood, mshrnVec3{bx, alcY0, grateZ}, mshrnVec3{bx, alcY0 + alcH, grateZ}, barR, barR, 6, 0, false, false, false)
	}
	for _, frac := range []float64{0.25, 0.72} {
		by := alcY0 + alcH*frac
		mshrnAddCylinderOriented(wood, mshrnVec3{-innerW * 0.5, by, grateZ}, mshrnVec3{innerW * 0.5, by, grateZ}, barR*1.15, barR*1.15, 6, 0, false, true, true)
	}

	// Glowing votive candles inside the stone alcove.
	candleCount := 3
	for i := 0; i < candleCount; i++ {
		u := float64(i) - 1.0
		cx := u * innerW * 0.24
		cz := -nicheD*0.06 + (rng.Float64()-0.5)*nicheD*0.12
		ch := alcH * (0.34 - 0.06*math.Abs(u) + rng.Float64()*0.05)
		cr := innerW * 0.075
		mshrnAddCylinderOriented(stone, mshrnVec3{cx, alcY0, cz}, mshrnVec3{cx, alcY0 + ch, cz}, cr, cr*0.92, segs/2+4, 0, false, false, true)
		// Teardrop glowing flame.
		flame := []mshrnProfilePt{
			{y: alcY0 + ch, r: cr * 0.36},
			{y: alcY0 + ch + ch*0.18, r: cr * 0.52},
			{y: alcY0 + ch + ch*0.46, r: 0.002},
		}
		mshrnAddLathe(glow, cx, cz, flame, 8, false, false)
	}

	// Pitched slate roof cap + wrought-iron/stone cross finial reaching exact Y = H.
	roofY0 := lintelY0 + lintelH
	roofH := H * 0.13
	mshrnAddGableRoof(roof, 0, roofY0, 0, nicheW*1.36, nicheD*1.32, roofH, 0.0, H*0.022)
	// Ridge cap + cross finial reaching exact Y = H.
	finBase := roofY0 + roofH + H*0.015
	finTop := H
	crossArmY := finBase + (finTop-finBase)*0.62
	crossW := nicheW * 0.28
	crossT := math.Max(0.02, nicheW*0.055)
	mshrnAddBox(wood, 0, 0.5*(finBase+finTop), 0, crossT, finTop-finBase, crossT)
	mshrnAddBox(wood, 0, crossArmY, 0, crossW, crossT*0.92, crossT*0.92)

	// Optional flanking roadside stone candle bollards.
	mshrnPlaceFlankingLanterns(cfg, rng, stone, roof, glow, math.Max(nicheW*0.95, W*0.36), D*0.18, -D*0.18, H*0.34, segs)
}

// mshrnBuildWaypoint constructs an RPG fast-travel/healing shrine with circular rune-inscribed dais,
// 4 curved stone guardian arches, and a floating glowing crystalline focus prism.
func mshrnBuildWaypoint(cfg mshrnNormalizedOpts, rng *mshrnRNG, stone, wood, roof, glow *mshrnSubmesh) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments
	radius := math.Min(W, D) * 0.48

	// Circular stepped rune-inscribed stone dais grounded at Y = 0.
	daisH := H * 0.14
	tiers := cfg.steps
	if tiers == 0 {
		tiers = 1
	}
	tierH := daisH / float64(tiers)
	for i := 0; i < tiers; i++ {
		rOut := radius * (1.0 - 0.18*float64(i)/float64(tiers))
		y0 := float64(i) * tierH
		y1 := y0 + tierH
		mshrnAddCylinderOriented(stone, mshrnVec3{0, y0, 0}, mshrnVec3{0, y1, 0}, rOut, rOut*0.98, segs, 0, false, i == 0, true)
	}

	// Inner dark carved rune ring + emissive inlaid rune segments.
	innerR := radius * 0.66
	mshrnAddCylinderOriented(roof, mshrnVec3{0, daisH, 0}, mshrnVec3{0, daisH + H*0.018, 0}, innerR, innerR*0.97, segs, 0, false, false, true)

	runeCount := 8
	for i := 0; i < runeCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(runeCount)
		rx := innerR * 0.80 * math.Cos(ang)
		rz := innerR * 0.80 * math.Sin(ang)
		mshrnAddCylinderOriented(glow,
			mshrnVec3{rx, daisH + H*0.016, rz},
			mshrnVec3{rx, daisH + H*0.028, rz},
			innerR*0.065, innerR*0.045, 6, ang, true, false, true)
	}

	// Central focus pedestal beneath the levitating crystal.
	mshrnAddCylinderOriented(stone, mshrnVec3{0, daisH + H*0.018, 0}, mshrnVec3{0, daisH + H*0.14, 0}, radius*0.24, radius*0.16, 8, math.Pi/8.0, true, false, true)
	mshrnAddCylinderOriented(wood, mshrnVec3{0, daisH + H*0.14, 0}, mshrnVec3{0, daisH + H*0.165, 0}, radius*0.19, radius*0.18, segs, 0, false, true, true)

	// 4 curved stone guardian arches rising from diagonal plinths toward the crown at Y = H.
	archR := radius * 0.78
	crownR := radius * 0.16
	beamHalfW := radius * 0.085
	beamHalfH := radius * 0.065
	archPtsCount := 9
	for k := 0; k < 4; k++ {
		ang := math.Pi*0.25 + float64(k)*math.Pi*0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Base plinth block for each arch leg.
		px, pz := archR*ca, archR*sa
		mshrnAddCylinderOriented(stone, mshrnVec3{px, daisH * 0.5, pz}, mshrnVec3{px, daisH + H*0.12, pz}, radius*0.14, radius*0.12, 6, ang, true, true, true)

		pts := make([]mshrnVec3, archPtsCount)
		for i := 0; i < archPtsCount; i++ {
			t := float64(i) / float64(archPtsCount-1)
			// Smooth S-curve rising vertically then arching inward toward the apex.
			r := archR*(1.0-t*t) + crownR*(t*t)
			y := daisH + H*0.10 + (H-beamHalfH-(daisH+H*0.10))*math.Sin(t*math.Pi*0.5)
			pts[i] = mshrnVec3{r * ca, y, r * sa}
		}
		sideHint := mshrnVec3{-sa, 0, ca}
		mshrnAddCurvedBeam(stone, pts, beamHalfW, beamHalfH, sideHint)
		// Carved keystone trim near top of arch.
		topPt := pts[archPtsCount-1]
		mshrnAddCylinderOriented(roof,
			mshrnVec3{topPt.x, topPt.y - beamHalfH*1.2, topPt.z},
			mshrnVec3{topPt.x, H, topPt.z},
			beamHalfW*0.95, beamHalfW*0.42, 6, ang, true, true, true)
	}

	// Floating glowing crystalline focus prism + orbiting crystal shards.
	crysY := daisH + H*0.44
	crysR := radius * 0.16
	crysHalfH := H * 0.17
	mshrnAddCrystalPrism(glow, 0, crysY, 0, crysR, crysHalfH, 6)

	// Metallic containment ring around the floating crystal.
	ringSegs := segs
	ringPts := make([]mshrnVec3, ringSegs+1)
	ringR := crysR * 1.65
	for i := 0; i <= ringSegs; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(ringSegs)
		ringPts[i] = mshrnVec3{ringR * math.Cos(a), crysY + 0.04*H*math.Sin(a), ringR * math.Sin(a)}
	}
	mshrnAddCurvedBeam(wood, ringPts, radius*0.022, radius*0.018, mshrnVec3{0, 1, 0})

	// 2 smaller orbiting shards.
	for i := 0; i < 2; i++ {
		ang := rng.Float64()*math.Pi + float64(i)*math.Pi
		sx := crysR * 2.1 * math.Cos(ang)
		sz := crysR * 2.1 * math.Sin(ang)
		sy := crysY + (float64(i)*2.0-1.0)*H*0.06
		mshrnAddCrystalPrism(glow, sx, sy, sz, crysR*0.36, crysHalfH*0.38, 5)
	}

	// Optional perimeter rune obelisks around the dais.
	if cfg.lanternCount > 0 {
		obR := radius * 1.12
		obH := H * 0.34
		for i := 0; i < cfg.lanternCount; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(cfg.lanternCount)
			ox, oz := obR*math.Cos(ang), obR*math.Sin(ang)
			mshrnAddCylinderOriented(stone, mshrnVec3{ox, 0, oz}, mshrnVec3{ox, obH * 0.72, oz}, radius*0.09, radius*0.06, 6, ang, true, true, true)
			mshrnAddCrystalPrism(glow, ox, obH*0.86, oz, radius*0.055, obH*0.14, 5)
		}
	}
}

// mshrnBuildForest constructs an ancient moss-draped weathered stone woodland shrine
// with an overhanging root/branch arch, stacked offering stones, and a soft bioluminescent firefly lantern.
func mshrnBuildForest(cfg mshrnNormalizedOpts, rng *mshrnRNG, stone, wood, roof, glow *mshrnSubmesh) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	// Organic stepped weathered mossy stone base grounded at Y = 0.
	baseW := W * 0.72
	baseD := D * 0.68
	baseH := H * 0.14
	tiers := cfg.steps
	if tiers == 0 {
		tiers = 1
	}
	tierH := baseH / float64(tiers)
	for i := 0; i < tiers; i++ {
		frac := float64(i) / float64(tiers)
		jx := (rng.Float64() - 0.5) * W * 0.03
		jz := (rng.Float64() - 0.5) * D * 0.03
		tw := baseW * (1.0 - 0.20*frac)
		td := baseD * (1.0 - 0.20*frac)
		mshrnAddTaperedBox(stone, jx, float64(i)*tierH, jz, tw, td, tw*0.94, td*0.94, tierH)
		// Moss cap lip on each tier.
		mshrnAddBox(roof, jx, float64(i+1)*tierH+0.008, jz, tw*0.95, 0.018, td*0.95)
	}

	// Central weathered woodland stone shrine cairn/alcove.
	cairnY0 := baseH
	cairnW := W * 0.36
	cairnD := D * 0.32
	cairnH := H * 0.42
	mshrnAddTaperedBox(stone, 0, cairnY0, -D*0.06, cairnW*1.10, cairnD*1.10, cairnW*0.94, cairnD*0.94, cairnH*0.26)
	// Side pillars and back slab forming mossy stone niche.
	alcY0 := cairnY0 + cairnH*0.26
	alcH := cairnH * 0.52
	pillarW := cairnW * 0.22
	mshrnAddBox(stone, -cairnW*0.36, alcY0+alcH*0.5, -D*0.06, pillarW, alcH, cairnD*0.76)
	mshrnAddBox(stone, cairnW*0.36, alcY0+alcH*0.5, -D*0.06, pillarW, alcH, cairnD*0.76)
	mshrnAddBox(stone, 0, alcY0+alcH*0.5, -D*0.06-cairnD*0.34, cairnW*0.86, alcH, cairnD*0.20)
	// Heavy mossy capstone slab.
	capY0 := alcY0 + alcH
	mshrnAddTaperedBox(stone, 0, capY0, -D*0.06, cairnW*1.28, cairnD*1.22, cairnW*1.04, cairnD*0.98, cairnH*0.22)
	mshrnAddTaperedBox(roof, 0, capY0+cairnH*0.20, -D*0.06, cairnW*1.12, cairnD*1.06, cairnW*0.82, cairnD*0.78, cairnH*0.10)

	// Stacked offering stone cairns flanking the shrine.
	for _, sign := range []float64{-1, 1} {
		sx := sign * W * 0.28
		sz := D * 0.14
		cy := baseH
		r := W * 0.085
		for k := 0; k < 4; k++ {
			sh := H * (0.055 - float64(k)*0.008)
			ox := sx + (rng.Float64()-0.5)*r*0.25
			oz := sz + (rng.Float64()-0.5)*r*0.25
			mshrnAddCylinderOriented(stone, mshrnVec3{ox, cy, oz}, mshrnVec3{ox, cy + sh, oz}, r, r*0.84, 7, rng.Float64(), true, true, true)
			cy += sh * 0.92
			r *= 0.74
		}
	}

	// Overhanging gnarled root/branch arch rising from both sides and arching to exact Y = H.
	archSpan := W * 0.44
	archPts := 11
	branchR := math.Min(W, H) * 0.055
	rootBaseH := branchR * 1.6
	pts := make([]mshrnVec3, archPts)
	for i := 0; i < archPts; i++ {
		t := float64(i) / float64(archPts-1)
		ang := math.Pi * t
		x := -archSpan * math.Cos(ang)
		y := rootBaseH + (H-branchR*1.15-rootBaseH)*math.Sin(ang)
		z := -D*0.02 + math.Sin(ang*2.0)*D*0.06
		pts[i] = mshrnVec3{x, y, z}
	}
	// Grounded vertical root trunks connecting Y = 0 to both arch ends.
	mshrnAddCylinderOriented(wood, mshrnVec3{pts[0].x, 0, pts[0].z}, pts[0], branchR*1.45, branchR*1.35, 8, 0, false, true, false)
	mshrnAddCylinderOriented(wood, mshrnVec3{pts[archPts-1].x, 0, pts[archPts-1].z}, pts[archPts-1], branchR*1.45, branchR*1.35, 8, 0, false, true, false)
	for i := 0; i < archPts-1; i++ {
		tMid := (float64(i) + 0.5) / float64(archPts-1)
		// Thicker roots near ground, slender gnarled arch at top.
		r0 := branchR * (1.35 - 0.55*math.Sin(math.Pi*float64(i)/float64(archPts-1)))
		r1 := branchR * (1.35 - 0.55*math.Sin(math.Pi*float64(i+1)/float64(archPts-1)))
		mshrnAddCylinderOriented(wood, pts[i], pts[i+1], r0, r1, 8, tMid, false, false, false)
	}
	// Moss drape cushions perched along the upper arch reaching exact Y = H.
	topIdx := archPts / 2
	topPt := pts[topIdx]
	mshrnAddTaperedBox(roof, topPt.x, topPt.y, topPt.z, W*0.26, D*0.18, W*0.16, D*0.12, H-topPt.y)

	// Hanging bioluminescent firefly lantern suspended beneath the branch arch.
	hangY1 := topPt.y - branchR*0.6
	hangY0 := hangY1 - H*0.14
	mshrnAddCylinderOriented(wood, mshrnVec3{0, hangY0 + H*0.04, 0.04 * D}, mshrnVec3{0, hangY1, 0.04 * D}, 0.012, 0.012, 6, 0, false, false, false)
	// Bioluminescent orb + protective mossy cap.
	orbR := math.Min(W, H) * 0.055
	orbProfile := []mshrnProfilePt{
		{y: hangY0 - orbR, r: 0.002},
		{y: hangY0 - orbR*0.5, r: orbR * 0.86},
		{y: hangY0, r: orbR},
		{y: hangY0 + orbR*0.5, r: orbR * 0.86},
		{y: hangY0 + orbR, r: 0.002},
	}
	mshrnAddLathe(glow, 0, 0.04*D, orbProfile, segs, false, false)
	mshrnAddCylinderOriented(roof, mshrnVec3{0, hangY0 + orbR*0.7, 0.04 * D}, mshrnVec3{0, hangY0 + orbR*1.4, 0.04 * D}, orbR*1.3, orbR*0.2, 8, 0, false, true, true)

	// Soft glowing crystal/firefly offering inside the stone alcove.
	mshrnAddCrystalPrism(glow, 0, alcY0+alcH*0.36, -D*0.04, cairnW*0.12, alcH*0.28, 6)

	// Optional flanking mossy stone trail lanterns.
	mshrnPlaceFlankingLanterns(cfg, rng, stone, roof, glow, W*0.42, D*0.26, -D*0.16, H*0.30, segs)
}

// mshrnBuildOasis constructs a carved desert sandstone sun-disc altar with flanking stepped braziers
// and a gilded solar emblem.
func mshrnBuildOasis(cfg mshrnNormalizedOpts, rng *mshrnRNG, stone, wood, roof, glow *mshrnSubmesh) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	segs := cfg.segments

	// Stepped desert sandstone terrace grounded at Y = 0.
	terraceH := H * 0.16
	tiers := cfg.steps
	if tiers == 0 {
		tiers = 1
	}
	tierH := terraceH / float64(tiers)
	for i := 0; i < tiers; i++ {
		frac := float64(i) / float64(tiers)
		tw := W * (0.94 - 0.16*frac)
		td := D * (0.90 - 0.16*frac)
		mshrnAddTaperedBox(stone, 0, float64(i)*tierH, 0, tw, td, tw*0.97, td*0.97, tierH)
	}

	// Flanking low desert parapet wing walls.
	for _, sign := range []float64{-1, 1} {
		mshrnAddTaperedBox(stone, sign*W*0.36, terraceH, -D*0.06, W*0.12, D*0.46, W*0.10, D*0.42, H*0.18)
		mshrnAddBox(roof, sign*W*0.36, terraceH+H*0.19, -D*0.06, W*0.13, H*0.025, D*0.45)
	}

	// Central carved sandstone altar table.
	altarZ := D * 0.08
	altarW := W * 0.38
	altarD := D * 0.24
	altarH := H * 0.24
	mshrnAddTaperedBox(stone, 0, terraceH, altarZ, altarW*0.92, altarD*0.92, altarW*0.78, altarD*0.78, altarH*0.80)
	mshrnAddTaperedBox(roof, 0, terraceH+altarH*0.80, altarZ, altarW*1.08, altarD*1.10, altarW*1.02, altarD*1.04, altarH*0.20)
	// Gilded offering bowl on altar.
	mshrnAddCylinderOriented(wood, mshrnVec3{0, terraceH + altarH, altarZ}, mshrnVec3{0, terraceH + altarH + H*0.055, altarZ}, altarW*0.18, altarW*0.26, segs, 0, false, true, true)
	mshrnAddCylinderOriented(glow, mshrnVec3{0, terraceH + altarH + H*0.04, altarZ}, mshrnVec3{0, terraceH + altarH + H*0.075, altarZ}, altarW*0.19, altarW*0.10, segs, 0, false, false, true)

	// Monumental carved sandstone sun-disc stele at rear (-Z) with gilded solar emblem reaching Y = H.
	steleZ := -D * 0.16
	discR := math.Min(W*0.28, (H-terraceH)*0.40)
	discCenterY := H - discR*1.08
	// Stele pedestal supporting the sun-disc.
	mshrnAddTaperedBox(stone, 0, terraceH, steleZ, discR*1.65, D*0.18, discR*1.35, D*0.15, discCenterY-terraceH)
	// Main circular carved stone sun-disc (oriented along Z axis).
	mshrnAddCylinderOriented(stone, mshrnVec3{0, discCenterY, steleZ - D*0.06}, mshrnVec3{0, discCenterY, steleZ + D*0.06}, discR, discR, segs, 0, false, true, true)
	// Recessed bronze/sandstone inner relief ring.
	mshrnAddCylinderOriented(roof, mshrnVec3{0, discCenterY, steleZ + D*0.05}, mshrnVec3{0, discCenterY, steleZ + D*0.085}, discR*0.76, discR*0.74, segs, 0, false, false, true)

	// Gilded solar emblem: 12 radial sun-rays + outer gilded halo ring reaching exact Y = H.
	rayCount := 12
	rayOuterR := H - discCenterY
	for i := 0; i < rayCount; i++ {
		ang := math.Pi*0.5 + 2.0*math.Pi*float64(i)/float64(rayCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := mshrnVec3{discR * 0.34 * ca, discCenterY + discR*0.34*sa, steleZ + D*0.08}
		p1 := mshrnVec3{rayOuterR * ca, discCenterY + rayOuterR*sa, steleZ + D*0.08}
		mshrnAddCylinderOriented(wood, p0, p1, discR*0.065, discR*0.018, 5, ang, true, true, true)
	}
	// Radiant glowing solar core at center of sun-disc.
	mshrnAddCylinderOriented(glow, mshrnVec3{0, discCenterY, steleZ + D*0.065}, mshrnVec3{0, discCenterY, steleZ + D*0.12}, discR*0.28, discR*0.22, segs, 0, false, false, true)

	// Flanking stepped desert braziers.
	brazierCount := cfg.lanternCount
	if brazierCount > 0 {
		bHeight := H * 0.36
		pairs := (brazierCount + 1) / 2
		placed := 0
		for p := 0; p < pairs && placed < brazierCount; p++ {
			t := 0.5
			if pairs > 1 {
				t = float64(p) / float64(pairs-1)
			}
			bz := D*0.30 - t*D*0.42
			bx := W * (0.36 + (rng.Float64()-0.5)*0.02)
			for _, sign := range []float64{-1, 1} {
				if placed >= brazierCount {
					break
				}
				mshrnAddBrazier(stone, wood, glow, sign*bx, 0, bz, bHeight, segs)
				placed++
			}
		}
	}
}

// mshrnPlaceFlankingLanterns arranges cfg.lanternCount stone lanterns symmetrically on left/right sides.
func mshrnPlaceFlankingLanterns(cfg mshrnNormalizedOpts, rng *mshrnRNG, stone, roof, glow *mshrnSubmesh, xOffset, zFront, zBack, lanternH float64, segs int) {
	if cfg.lanternCount <= 0 {
		return
	}
	pairs := (cfg.lanternCount + 1) / 2
	placed := 0
	for p := 0; p < pairs && placed < cfg.lanternCount; p++ {
		t := 0.5
		if pairs > 1 {
			t = float64(p) / float64(pairs-1)
		}
		lz := zFront + (zBack-zFront)*t
		lx := xOffset + (rng.Float64()-0.5)*0.04
		for _, sign := range []float64{-1, 1} {
			if placed >= cfg.lanternCount {
				break
			}
			mshrnAddStoneLantern(stone, roof, glow, sign*lx, 0, lz, lanternH, segs)
			placed++
		}
	}
}

// --- Math, RNG, color, and atomic file helpers ---

func mshrnTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mshrnNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mshrnNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mshrnRNG struct {
	state uint64
}

func mshrnNewRNG(seed int64) *mshrnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mshrnRNG{state: s}
}

func (r *mshrnRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mshrnRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mshrnCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mshrnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mshrnCleanZero(v[0]), mshrnCleanZero(v[1]), mshrnCleanZero(v[2])}
}

func mshrnIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mshrnParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mshrnSRGBToLinear(float64(r) / 255.0),
		mshrnSRGBToLinear(float64(g) / 255.0),
		mshrnSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mshrnSRGBToLinear(c float64) float64 {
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

func mshrnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshshrine-*.tmp")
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
