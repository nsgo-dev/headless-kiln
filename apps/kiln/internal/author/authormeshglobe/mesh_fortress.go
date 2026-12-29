package authormeshglobe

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
	mfrtDefaultPreset       = "starfort"
	mfrtDefaultRadius       = 18.0
	mfrtDefaultWallHeight   = 6.0
	mfrtDefaultBastionCount = 5
	mfrtDefaultBastionDepth = 4.5
	mfrtDefaultTowers       = true
	mfrtDefaultSegments     = 16
	mfrtDefaultSeed         = int64(1)

	mfrtMinBastions = 3
	mfrtMaxBastions = 12
	mfrtMinSegments = 6
	mfrtMaxSegments = 64
)

// MeshFortressOptions configures BuildFortress and WriteFortressGLB.
type MeshFortressOptions struct {
	Preset       string
	Radius       float64
	WallHeight   float64
	BastionCount int
	BastionDepth float64
	Towers       bool
	Segments     int
	Seed         int64
	WallColor    string
	TrimColor    string
	RoofColor    string
	AccentColor  string
}

// DefaultMeshFortressOptions returns the default procedural fortress generator options.
func DefaultMeshFortressOptions() MeshFortressOptions {
	return MeshFortressOptions{
		Preset:       mfrtDefaultPreset,
		Radius:       mfrtDefaultRadius,
		WallHeight:   mfrtDefaultWallHeight,
		BastionCount: mfrtDefaultBastionCount,
		BastionDepth: mfrtDefaultBastionDepth,
		Towers:       mfrtDefaultTowers,
		Segments:     mfrtDefaultSegments,
		Seed:         mfrtDefaultSeed,
	}
}

// MeshFortressReport summarizes a BuildFortress or WriteFortressGLB run.
type MeshFortressReport struct {
	Output       string     `json:"output,omitempty"`
	Preset       string     `json:"preset"`
	Radius       float64    `json:"radius"`
	WallHeight   float64    `json:"wallHeight"`
	BastionCount int        `json:"bastionCount"`
	BastionDepth float64    `json:"bastionDepth"`
	Towers       bool       `json:"towers"`
	Segments     int        `json:"segments"`
	Seed         int64      `json:"seed"`
	WallColor    string     `json:"wallColor"`
	TrimColor    string     `json:"trimColor"`
	RoofColor    string     `json:"roofColor"`
	AccentColor  string     `json:"accentColor"`
	Vertices     int        `json:"vertices"`
	Triangles    int        `json:"triangles"`
	Submeshes    int        `json:"submeshes"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
}

type mfrtNormalizedOpts struct {
	preset         string
	radius         float64
	wallHeight     float64
	bastionCount   int
	bastionDepth   float64
	towers         bool
	segments       int
	seed           int64
	wallColorHex   string
	wallColor      [3]float64
	trimColorHex   string
	trimColor      [3]float64
	roofColorHex   string
	roofColor      [3]float64
	accentColorHex string
	accentColor    [3]float64
}

func mfrtDefaultPalette(preset string) (wall, trim, roof, accent string) {
	switch preset {
	case "seafort":
		return "#8a8d89", "#606462", "#3e464d", "#ffae38"
	case "stockade":
		return "#7a5638", "#96724d", "#4c3828", "#ff842b"
	case "stronghold":
		return "#5c6066", "#7a7e82", "#353940", "#ff681f"
	case "scifi":
		return "#4e5662", "#2e3540", "#3a4250", "#26e0ff"
	default: // starfort
		return "#b8a990", "#8e8474", "#984b36", "#d6302a"
	}
}

func mfrtNormalizeOptions(opts MeshFortressOptions) (mfrtNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mfrtDefaultPreset
	}
	switch preset {
	case "starfort", "seafort", "stockade", "stronghold", "scifi":
	default:
		return mfrtNormalizedOpts{}, fmt.Errorf("gen mesh fortress: unsupported preset %q (want starfort, seafort, stockade, stronghold, or scifi)", opts.Preset)
	}

	if !mfrtIsFinite(opts.Radius) || opts.Radius <= 0 {
		return mfrtNormalizedOpts{}, fmt.Errorf("gen mesh fortress: radius must be finite and > 0, got %v", opts.Radius)
	}
	if !mfrtIsFinite(opts.WallHeight) || opts.WallHeight <= 0 {
		return mfrtNormalizedOpts{}, fmt.Errorf("gen mesh fortress: wall-height must be finite and > 0, got %v", opts.WallHeight)
	}
	if opts.BastionCount < mfrtMinBastions || opts.BastionCount > mfrtMaxBastions {
		return mfrtNormalizedOpts{}, fmt.Errorf("gen mesh fortress: bastions must be in [%d, %d], got %d", mfrtMinBastions, mfrtMaxBastions, opts.BastionCount)
	}
	if !mfrtIsFinite(opts.BastionDepth) || opts.BastionDepth <= 0 {
		return mfrtNormalizedOpts{}, fmt.Errorf("gen mesh fortress: bastion-depth must be finite and > 0, got %v", opts.BastionDepth)
	}
	if opts.Segments < mfrtMinSegments || opts.Segments > mfrtMaxSegments {
		return mfrtNormalizedOpts{}, fmt.Errorf("gen mesh fortress: segments must be in [%d, %d], got %d", mfrtMinSegments, mfrtMaxSegments, opts.Segments)
	}

	defWall, defTrim, defRoof, defAccent := mfrtDefaultPalette(preset)
	wallHex, wallLin, err := mfrtResolveColor(opts.WallColor, defWall)
	if err != nil {
		return mfrtNormalizedOpts{}, diag.Usagef("-wall-color: %v", err)
	}
	trimHex, trimLin, err := mfrtResolveColor(opts.TrimColor, defTrim)
	if err != nil {
		return mfrtNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}
	roofHex, roofLin, err := mfrtResolveColor(opts.RoofColor, defRoof)
	if err != nil {
		return mfrtNormalizedOpts{}, diag.Usagef("-roof-color: %v", err)
	}
	accentHex, accentLin, err := mfrtResolveColor(opts.AccentColor, defAccent)
	if err != nil {
		return mfrtNormalizedOpts{}, diag.Usagef("-accent-color: %v", err)
	}

	return mfrtNormalizedOpts{
		preset:         preset,
		radius:         opts.Radius,
		wallHeight:     opts.WallHeight,
		bastionCount:   opts.BastionCount,
		bastionDepth:   opts.BastionDepth,
		towers:         opts.Towers,
		segments:       opts.Segments,
		seed:           opts.Seed,
		wallColorHex:   wallHex,
		wallColor:      wallLin,
		trimColorHex:   trimHex,
		trimColor:      trimLin,
		roofColorHex:   roofHex,
		roofColor:      roofLin,
		accentColorHex: accentHex,
		accentColor:    accentLin,
	}, nil
}

// BuildFortress constructs a deterministic multi-material procedural fortification model.
func BuildFortress(opts MeshFortressOptions) (*scenemodel.Built, MeshFortressReport, error) {
	cfg, err := mfrtNormalizeOptions(opts)
	if err != nil {
		return nil, MeshFortressReport{}, err
	}

	wall := &mfrtSubmesh{}
	trim := &mfrtSubmesh{}
	roof := &mfrtSubmesh{}
	accent := &mfrtSubmesh{}
	rng := mfrtNewRNG(cfg.seed)

	switch cfg.preset {
	case "starfort":
		mfrtBuildStarFort(cfg, rng, wall, trim, roof, accent)
	case "seafort":
		mfrtBuildSeaFort(cfg, rng, wall, trim, roof, accent)
	case "stockade":
		mfrtBuildStockade(cfg, rng, wall, trim, roof, accent)
	case "stronghold":
		mfrtBuildStronghold(cfg, rng, wall, trim, roof, accent)
	case "scifi":
		mfrtBuildSciFi(cfg, rng, wall, trim, roof, accent)
	}

	if len(wall.pos) == 0 || len(trim.pos) == 0 || len(roof.pos) == 0 || len(accent.pos) == 0 {
		return nil, MeshFortressReport{}, fmt.Errorf("gen mesh fortress: preset %q produced incomplete geometry", cfg.preset)
	}

	wallMat, trimMat, roofMat, accentMat := mfrtBuildMaterials(cfg)
	parts := []scenemodel.Part{
		{
			Mesh:       wall.ToMesh(),
			MeshID:     0,
			MaterialID: 0,
			Material:   wallMat,
		},
		{
			Mesh:       trim.ToMesh(),
			MeshID:     1,
			MaterialID: 1,
			Material:   trimMat,
		},
		{
			Mesh:       roof.ToMesh(),
			MeshID:     2,
			MaterialID: 2,
			Material:   roofMat,
		},
		{
			Mesh:       accent.ToMesh(),
			MeshID:     3,
			MaterialID: 3,
			Material:   accentMat,
		},
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("fortress")
	if err := root.AddChild(node); err != nil {
		return nil, MeshFortressReport{}, fmt.Errorf("gen mesh fortress: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"fortress": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "fortress",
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

	rep := MeshFortressReport{
		Preset:       cfg.preset,
		Radius:       cfg.radius,
		WallHeight:   cfg.wallHeight,
		BastionCount: cfg.bastionCount,
		BastionDepth: cfg.bastionDepth,
		Towers:       cfg.towers,
		Segments:     cfg.segments,
		Seed:         cfg.seed,
		WallColor:    cfg.wallColorHex,
		TrimColor:    cfg.trimColorHex,
		RoofColor:    cfg.roofColorHex,
		AccentColor:  cfg.accentColorHex,
		Vertices:     totalVerts,
		Triangles:    totalTris,
		Submeshes:    len(parts),
		BoundsMin:    mfrtCleanVec3(bMin),
		BoundsMax:    mfrtCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteFortressGLB generates a procedural fortress mesh and writes it atomically to outPath.
func WriteFortressGLB(outPath string, opts MeshFortressOptions) (MeshFortressReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshFortressReport{}, errors.New("gen mesh fortress: output path is required")
	}

	built, rep, err := BuildFortress(opts)
	if err != nil {
		return MeshFortressReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshFortressReport{}, fmt.Errorf("gen mesh fortress: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshFortressReport{}, fmt.Errorf("gen mesh fortress: mkdir: %w", err)
	}
	if err := mfrtWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshFortressReport{}, fmt.Errorf("gen mesh fortress: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mfrtBuildMaterials(cfg mfrtNormalizedOpts) (scenemodel.Material, scenemodel.Material, scenemodel.Material, scenemodel.Material) {
	wallMetal, wallRough := float32(0.04), float32(0.86)
	trimMetal, trimRough := float32(0.06), float32(0.82)
	roofMetal, roofRough := float32(0.10), float32(0.74)
	accentMetal, accentRough := float32(0.05), float32(0.55)
	var accentEmissive math3d.Vec3

	switch cfg.preset {
	case "seafort":
		wallMetal, wallRough = 0.05, 0.88
		trimMetal, trimRough = 0.14, 0.72
		roofMetal, roofRough = 0.72, 0.38
		accentMetal, accentRough = 0.0, 0.20
		accentEmissive = math3d.Vec3{
			X: float32(cfg.accentColor[0] * 1.8),
			Y: float32(cfg.accentColor[1] * 1.8),
			Z: float32(cfg.accentColor[2] * 1.8),
		}
	case "stockade":
		wallMetal, wallRough = 0.02, 0.90
		trimMetal, trimRough = 0.04, 0.84
		roofMetal, roofRough = 0.04, 0.86
		accentMetal, accentRough = 0.0, 0.25
		accentEmissive = math3d.Vec3{
			X: float32(cfg.accentColor[0] * 1.5),
			Y: float32(cfg.accentColor[1] * 1.5),
			Z: float32(cfg.accentColor[2] * 1.5),
		}
	case "stronghold":
		wallMetal, wallRough = 0.08, 0.82
		trimMetal, trimRough = 0.24, 0.62
		roofMetal, roofRough = 0.55, 0.45
		accentMetal, accentRough = 0.0, 0.18
		accentEmissive = math3d.Vec3{
			X: float32(cfg.accentColor[0] * 2.4),
			Y: float32(cfg.accentColor[1] * 2.4),
			Z: float32(cfg.accentColor[2] * 2.4),
		}
	case "scifi":
		wallMetal, wallRough = 0.62, 0.36
		trimMetal, trimRough = 0.42, 0.48
		roofMetal, roofRough = 0.78, 0.30
		accentMetal, accentRough = 0.0, 0.14
		accentEmissive = math3d.Vec3{
			X: float32(cfg.accentColor[0] * 2.8),
			Y: float32(cfg.accentColor[1] * 2.8),
			Z: float32(cfg.accentColor[2] * 2.8),
		}
	}

	wallMat := scenemodel.Material{
		Name:        "fortress_wall",
		DoubleSided: true,
		BaseColor:   math3d.Vec4{X: float32(cfg.wallColor[0]), Y: float32(cfg.wallColor[1]), Z: float32(cfg.wallColor[2]), W: 1},
		Metallic:    wallMetal,
		Roughness:   wallRough,
	}
	trimMat := scenemodel.Material{
		Name:      "fortress_trim",
		BaseColor: math3d.Vec4{X: float32(cfg.trimColor[0]), Y: float32(cfg.trimColor[1]), Z: float32(cfg.trimColor[2]), W: 1},
		Metallic:  trimMetal,
		Roughness: trimRough,
	}
	roofMat := scenemodel.Material{
		Name:      "fortress_roof",
		BaseColor: math3d.Vec4{X: float32(cfg.roofColor[0]), Y: float32(cfg.roofColor[1]), Z: float32(cfg.roofColor[2]), W: 1},
		Metallic:  roofMetal,
		Roughness: roofRough,
	}
	accentMat := scenemodel.Material{
		Name:      "fortress_accent",
		BaseColor: math3d.Vec4{X: float32(cfg.accentColor[0]), Y: float32(cfg.accentColor[1]), Z: float32(cfg.accentColor[2]), W: 1},
		Metallic:  accentMetal,
		Roughness: accentRough,
		Emissive:  accentEmissive,
	}
	return wallMat, trimMat, roofMat, accentMat
}

// ============================================================================
// Geometry Primitives
// ============================================================================

type mfrtVec2 struct {
	x, z float64
}

type mfrtVec3 struct {
	x, y, z float64
}

func mfrtAdd3(a, b mfrtVec3) mfrtVec3 { return mfrtVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mfrtSub3(a, b mfrtVec3) mfrtVec3 { return mfrtVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mfrtScale3(a mfrtVec3, s float64) mfrtVec3 { return mfrtVec3{a.x * s, a.y * s, a.z * s} }

func mfrtCross3(a, b mfrtVec3) mfrtVec3 {
	return mfrtVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mfrtUnit3(a mfrtVec3) mfrtVec3 {
	nx, ny, nz := mfrtNormalize3(a.x, a.y, a.z)
	return mfrtVec3{nx, ny, nz}
}

func mfrtOrthoBasis(axis mfrtVec3) (mfrtVec3, mfrtVec3, mfrtVec3) {
	w := mfrtUnit3(axis)
	ref := mfrtVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mfrtVec3{1, 0, 0}
	}
	u := mfrtUnit3(mfrtCross3(ref, w))
	v := mfrtUnit3(mfrtCross3(w, u))
	return u, v, w
}

type mfrtSubmesh struct {
	pos  []math3d.Vec3
	norm []math3d.Vec3
	uv   []math3d.Vec2
	idx  []uint32
}

func (m *mfrtSubmesh) ToMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: m.pos,
		Normals:   m.norm,
		UVs:       m.uv,
		Indices:   m.idx,
	})
}

func (m *mfrtSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mfrtNormalize3(nx, ny, nz)
	id := uint32(len(m.pos))
	m.pos = append(m.pos, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.norm = append(m.norm, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uv = append(m.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (m *mfrtSubmesh) AddTri(a, b, c uint32) {
	m.idx = append(m.idx, a, b, c)
}

// addQuad adds a flat-shaded quad (a,b,c,d in CCW outward order).
func (m *mfrtSubmesh) AddQuad(a, b, c, d mfrtVec3, u0, v0, u1, v1 float64) {
	ab := mfrtSub3(b, a)
	ac := mfrtSub3(c, a)
	n := mfrtUnit3(mfrtCross3(ab, ac))
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

// addFlatTri adds a flat-shaded triangle (a,b,c in CCW outward order).
func (m *mfrtSubmesh) AddFlatTri(a, b, c mfrtVec3, au, av, bu, bv, cu, cv float64) {
	n := mfrtUnit3(mfrtCross3(mfrtSub3(b, a), mfrtSub3(c, a)))
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, au, av)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, bu, bv)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, cu, cv)
	m.AddTri(ia, ib, ic)
}

func mfrtRotY(cx, cz, lx, lz, yaw float64) (float64, float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	return cx + lx*c - lz*s, cz + lx*s + lz*c
}

// mfrtAddFrustumBox adds a possibly tapered/battered rectangular prism seated at y0 with height sy and rotation yaw.
func mfrtAddFrustumBox(m *mfrtSubmesh, cx, y0, cz, botSX, botSZ, topSX, topSZ, sy, yaw float64) {
	if sy <= 1e-8 || (botSX <= 1e-8 && topSX <= 1e-8) || (botSZ <= 1e-8 && topSZ <= 1e-8) {
		return
	}
	bx, bz := botSX*0.5, botSZ*0.5
	tx, tz := topSX*0.5, topSZ*0.5
	y1 := y0 + sy

	pt := func(lx, y, lz float64) mfrtVec3 {
		wx, wz := mfrtRotY(cx, cz, lx, lz, yaw)
		return mfrtVec3{wx, y, wz}
	}

	b0 := pt(-bx, y0, -bz)
	b1 := pt(bx, y0, -bz)
	b2 := pt(bx, y0, bz)
	b3 := pt(-bx, y0, bz)

	t0 := pt(-tx, y1, -tz)
	t1 := pt(tx, y1, -tz)
	t2 := pt(tx, y1, tz)
	t3 := pt(-tx, y1, tz)

	// 4 side faces (CCW outward)
	m.AddQuad(b0, t0, t1, b1, 0, 0, botSX*0.25, sy*0.25) // -Z face
	m.AddQuad(b1, t1, t2, b2, 0, 0, botSZ*0.25, sy*0.25) // +X face
	m.AddQuad(b2, t2, t3, b3, 0, 0, botSX*0.25, sy*0.25) // +Z face
	m.AddQuad(b3, t3, t0, b0, 0, 0, botSZ*0.25, sy*0.25) // -X face

	// Top (+Y) and bottom (-Y)
	if topSX > 1e-6 && topSZ > 1e-6 {
		m.AddQuad(t0, t3, t2, t1, 0, 0, topSX*0.25, topSZ*0.25)
	}
	if botSX > 1e-6 && botSZ > 1e-6 {
		m.AddQuad(b0, b1, b2, b3, 0, 0, botSX*0.25, botSZ*0.25)
	}
}

func mfrtAddBox(m *mfrtSubmesh, cx, y0, cz, sx, sy, sz, yaw float64) {
	mfrtAddFrustumBox(m, cx, y0, cz, sx, sz, sx, sz, sy, yaw)
}

// mfrtAddWallSegment builds a battered wall from p0 to p1 with thickness at bottom and top.
func mfrtAddWallSegment(m *mfrtSubmesh, p0, p1 mfrtVec2, y0, height, botThick, topThick float64) {
	dx, dz := p1.x-p0.x, p1.z-p0.z
	length := math.Hypot(dx, dz)
	if length < 1e-6 || height < 1e-6 {
		return
	}
	cx := 0.5 * (p0.x + p1.x)
	cz := 0.5 * (p0.z + p1.z)
	yaw := math.Atan2(dz, dx)
	mfrtAddFrustumBox(m, cx, y0, cz, length, botThick, length, topThick, height, yaw)
}

// mfrtAddStarPrism extrudes a star-shaped 2D polygon (pts in CCW order when viewed from +Y, i.e., angle increasing in XZ with z=sin)
// from y0 to y1, scaling the top ring radially by topScale around (0,0).
func mfrtAddStarPrism(m *mfrtSubmesh, pts []mfrtVec2, y0, y1, topScale float64, capBottom, capTop bool) {
	n := len(pts)
	if n < 3 || y1 <= y0 {
		return
	}
	// Ensure consistent orientation by computing signed area in (x, z).
	area2 := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		area2 += pts[i].x*pts[j].z - pts[j].x*pts[i].z
	}
	// In right-handed Y-up: for outward side normals on edge i->j going up (y0->y1),
	// cross(b-a, top-a) points outward when polygon winds clockwise in (x,z) (area2 < 0).
	ring := make([]mfrtVec2, n)
	if area2 > 0 {
		for i := 0; i < n; i++ {
			ring[i] = pts[n-1-i]
		}
	} else {
		copy(ring, pts)
	}

	h := y1 - y0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		p0 := ring[i]
		p1 := ring[j]
		edgeLen := math.Hypot(p1.x-p0.x, p1.z-p0.z)
		a := mfrtVec3{p0.x, y0, p0.z}
		b := mfrtVec3{p1.x, y0, p1.z}
		c := mfrtVec3{p1.x * topScale, y1, p1.z * topScale}
		d := mfrtVec3{p0.x * topScale, y1, p0.z * topScale}
		m.AddQuad(a, b, c, d, 0, 0, edgeLen*0.25, h*0.25)
	}

	if capTop {
		center := m.AddVertex(0, y1, 0, 0, 1, 0, 0.5, 0.5)
		vtx := make([]uint32, n)
		for i := 0; i < n; i++ {
			px := ring[i].x * topScale
			pz := ring[i].z * topScale
			vtx[i] = m.AddVertex(px, y1, pz, 0, 1, 0, 0.5+px*0.03, 0.5+pz*0.03)
		}
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			m.AddTri(center, vtx[i], vtx[j])
		}
	}

	if capBottom {
		center := m.AddVertex(0, y0, 0, 0, -1, 0, 0.5, 0.5)
		vtx := make([]uint32, n)
		for i := 0; i < n; i++ {
			px := ring[i].x
			pz := ring[i].z
			vtx[i] = m.AddVertex(px, y0, pz, 0, -1, 0, 0.5+px*0.03, 0.5+pz*0.03)
		}
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			m.AddTri(center, vtx[j], vtx[i])
		}
	}
}

// mfrtAddCylinderOriented adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mfrtAddCylinderOriented(m *mfrtSubmesh, p0, p1 mfrtVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mfrtSub3(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mfrtOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mfrtVec3, rad, angle float64) mfrtVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mfrtAdd3(base, mfrtAdd3(mfrtScale3(uAxis, rad*c), mfrtScale3(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mfrtVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mfrtAdd3(mfrtScale3(uAxis, c), mfrtScale3(vAxis, s))
		return mfrtUnit3(mfrtAdd3(mfrtScale3(radDir, nr), mfrtScale3(wAxis, nw)))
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
		nStart := mfrtScale3(wAxis, -1)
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

func mfrtAddCylinderY(m *mfrtSubmesh, cx, y0, cz, r0, r1, height float64, sides int, rotOffset float64, flatSides, capBottom, capTop bool) {
	mfrtAddCylinderOriented(m, mfrtVec3{cx, y0, cz}, mfrtVec3{cx, y0 + height, cz}, r0, r1, sides, rotOffset, flatSides, capBottom, capTop)
}

func mfrtAddPyramidRoof(m *mfrtSubmesh, cx, y0, cz, sx, sz, height, yaw float64) {
	hx, hz := sx*0.5, sz*0.5
	pt := func(lx, y, lz float64) mfrtVec3 {
		wx, wz := mfrtRotY(cx, cz, lx, lz, yaw)
		return mfrtVec3{wx, y, wz}
	}
	b0 := pt(-hx, y0, -hz)
	b1 := pt(hx, y0, -hz)
	b2 := pt(hx, y0, hz)
	b3 := pt(-hx, y0, hz)
	apex := mfrtVec3{cx, y0 + height, cz}

	m.AddFlatTri(b0, apex, b1, 0, 0, 0.5, 1, 1, 0)
	m.AddFlatTri(b1, apex, b2, 0, 0, 0.5, 1, 1, 0)
	m.AddFlatTri(b2, apex, b3, 0, 0, 0.5, 1, 1, 0)
	m.AddFlatTri(b3, apex, b0, 0, 0, 0.5, 1, 1, 0)
	m.AddQuad(b0, b1, b2, b3, 0, 0, 1, 1)
}

func mfrtAddGableRoof(m *mfrtSubmesh, cx, y0, cz, sx, sz, height, yaw float64) {
	hx, hz := sx*0.5, sz*0.5
	pt := func(lx, y, lz float64) mfrtVec3 {
		wx, wz := mfrtRotY(cx, cz, lx, lz, yaw)
		return mfrtVec3{wx, y, wz}
	}
	b0 := pt(-hx, y0, -hz)
	b1 := pt(hx, y0, -hz)
	b2 := pt(hx, y0, hz)
	b3 := pt(-hx, y0, hz)
	r0 := pt(-hx, y0+height, 0)
	r1 := pt(hx, y0+height, 0)

	// Two sloped roof planes
	m.AddQuad(b0, r0, r1, b1, 0, 0, sx*0.25, hz*0.3)
	m.AddQuad(b2, r1, r0, b3, 0, 0, sx*0.25, hz*0.3)
	// Two triangular gables
	m.AddFlatTri(b3, r0, b0, 0, 0, 0.5, 1, 1, 0)
	m.AddFlatTri(b1, r1, b2, 0, 0, 0.5, 1, 1, 0)
	// Underside
	m.AddQuad(b0, b1, b2, b3, 0, 0, 1, 1)
}

func mfrtAddMerlons(m *mfrtSubmesh, p0, p1 mfrtVec2, yBase, merlonH, merlonDepth float64, count int) {
	if count <= 0 {
		return
	}
	dx, dz := p1.x-p0.x, p1.z-p0.z
	length := math.Hypot(dx, dz)
	if length < 1e-4 {
		return
	}
	yaw := math.Atan2(dz, dx)
	merlonW := (length / float64(count)) * 0.56
	for i := 0; i < count; i++ {
		t := (float64(i) + 0.5) / float64(count)
		mx := p0.x + dx*t
		mz := p0.z + dz*t
		mfrtAddBox(m, mx, yBase, mz, merlonW, merlonH, merlonDepth, yaw)
	}
}

func mfrtAddBrazier(trim, accent *mfrtSubmesh, cx, y0, cz, scale float64, segs int) {
	s := segs
	if s > 12 {
		s = 12
	}
	if s < 6 {
		s = 6
	}
	// Pedestal and iron bowl
	mfrtAddCylinderY(trim, cx, y0, cz, 0.48*scale, 0.36*scale, 0.55*scale, s, 0, true, true, true)
	mfrtAddCylinderY(trim, cx, y0+0.55*scale, cz, 0.30*scale, 0.62*scale, 0.35*scale, s, 0, true, true, true)
	// Glowing fire coal mound and flame core
	mfrtAddCylinderY(accent, cx, y0+0.84*scale, cz, 0.48*scale, 0.24*scale, 0.34*scale, s, 0, false, true, true)
	mfrtAddCylinderY(accent, cx, y0+1.14*scale, cz, 0.24*scale, 0.02*scale, 0.42*scale, s, 0, false, false, true)
}

func mfrtAddFlagpole(trim, accent *mfrtSubmesh, cx, y0, cz, poleH, flagW, flagH, yaw float64) {
	mfrtAddCylinderY(trim, cx, y0, cz, 0.10, 0.06, poleH, 8, 0, false, true, true)
	mfrtAddCylinderY(trim, cx, y0+poleH, cz, 0.12, 0.02, 0.22, 8, 0, false, true, true)
	// Two-segment fluttering banner
	fx1, fz1 := mfrtRotY(cx, cz, flagW*0.28, 0.04, yaw)
	mfrtAddBox(accent, fx1, y0+poleH-flagH-0.12, fz1, flagW*0.55, flagH, 0.04, yaw+0.08)
	fx2, fz2 := mfrtRotY(cx, cz, flagW*0.76, -0.05, yaw)
	mfrtAddBox(accent, fx2, y0+poleH-flagH-0.15, fz2, flagW*0.48, flagH*0.92, 0.04, yaw-0.12)
}

// ============================================================================
// Preset 1: Starfort (Vauban geometric pentagonal/N-gon star-fort)
// ============================================================================

func mfrtBuildStarFort(cfg mfrtNormalizedOpts, rng *mfrtRNG, wall, trim, roof, accent *mfrtSubmesh) {
	N := cfg.bastionCount
	R := cfg.radius
	H := cfg.wallHeight
	BD := cfg.bastionDepth
	segs := cfg.segments

	// Compute star-fort outer polygon: alternating bastion salient tips and curtain shoulders/flanks.
	step := 2.0 * math.Pi / float64(N)
	outerPts := make([]mfrtVec2, 0, N*3)
	bastionTips := make([]mfrtVec2, N)
	curtainMids := make([]mfrtVec2, N)

	for i := 0; i < N; i++ {
		aBase := float64(i) * step
		// Projecting spearhead bastion tip
		tipR := R + BD
		tip := mfrtVec2{tipR * math.Cos(aBase), tipR * math.Sin(aBase)}
		bastionTips[i] = tip

		// Left and right bastion shoulders framing the curtain wall
		shSpan := step * 0.24
		shR := R * 1.03
		shRgt := mfrtVec2{shR * math.Cos(aBase+shSpan), shR * math.Sin(aBase+shSpan)}
		shLft := mfrtVec2{shR * math.Cos(aBase-shSpan), shR * math.Sin(aBase-shSpan)}

		outerPts = append(outerPts, shLft, tip, shRgt)

		midA := aBase + step*0.5
		curtainMids[i] = mfrtVec2{R * 0.94 * math.Cos(midA), R * 0.94 * math.Sin(midA)}
	}

	// Sloped masonry scarp perimeter (battered walls from Y=0 to Y=H).
	scarpTopScale := 0.92
	mfrtAddStarPrism(wall, outerPts, 0, H, scarpTopScale, true, false)

	// Inner parade courtyard pavement and raised rampart terreplein deck.
	innerR := R * 0.64
	courtyardPts := make([]mfrtVec2, N*2)
	for i := 0; i < N*2; i++ {
		a := float64(i) * math.Pi / float64(N)
		courtyardPts[i] = mfrtVec2{innerR * math.Cos(a), innerR * math.Sin(a)}
	}
	mfrtAddStarPrism(trim, outerPts, H*0.76, H*0.86, scarpTopScale*0.97, false, true)
	mfrtAddStarPrism(trim, courtyardPts, 0, 0.22, 1.0, true, true)

	// Parapet rim and cannon embrasure merlons along the outer star edges.
	parapetH := H * 0.22
	parapetThick := math.Max(0.55, R*0.04)
	for i := 0; i < len(outerPts); i++ {
		j := (i + 1) % len(outerPts)
		p0 := mfrtVec2{outerPts[i].x * scarpTopScale, outerPts[i].z * scarpTopScale}
		p1 := mfrtVec2{outerPts[j].x * scarpTopScale, outerPts[j].z * scarpTopScale}
		mfrtAddWallSegment(wall, p0, p1, H*0.85, parapetH*0.55, parapetThick, parapetThick*0.85)
		mfrtAddMerlons(wall, p0, p1, H*0.85+parapetH*0.55, parapetH*0.65, parapetThick*0.82, 3)
	}

	// Stone gatehouse portal on curtain 0 (midway between bastion 0 and 1).
	gateMid := curtainMids[0]
	gateAngle := math.Atan2(gateMid.z, gateMid.x)
	gateW := math.Max(3.2, R*0.22)
	gateH := H * 0.88
	mfrtAddBox(wall, gateMid.x, 0, gateMid.z, 2.2, gateH*1.12, gateW*1.18, gateAngle)
	mfrtAddBox(roof, gateMid.x+math.Cos(gateAngle)*0.7, 0, gateMid.z+math.Sin(gateAngle)*0.7, 0.95, gateH*0.74, gateW*0.64, gateAngle)
	mfrtAddBox(trim, gateMid.x+math.Cos(gateAngle)*1.1, gateH*0.76, gateMid.z+math.Sin(gateAngle)*1.1, 0.45, 0.45, gateW*0.92, gateAngle)

	// Corner sentry bartizans and bastion cannons when towers are enabled.
	for i := 0; i < N; i++ {
		tip := bastionTips[i]
		a := float64(i) * step
		// Mounted bastion cannon near each salient
		canR := (R + BD*0.55) * scarpTopScale
		cx, cz := canR*math.Cos(a), canR*math.Sin(a)
		yawJitter := (rng.Float64() - 0.5) * 0.14
		ca := a + yawJitter
		mfrtAddBox(trim, cx, H*0.86, cz, 1.1, 0.45, 0.72, ca)
		p0 := mfrtVec3{cx - math.Cos(ca)*0.2, H*0.86 + 0.46, cz - math.Sin(ca)*0.2}
		p1 := mfrtVec3{cx + math.Cos(ca)*1.75, H*0.86 + 0.62, cz + math.Sin(ca)*1.75}
		mfrtAddCylinderOriented(roof, p0, p1, 0.22, 0.15, 10, 0, false, true, true)

		if cfg.towers {
			tx := tip.x * scarpTopScale * 0.96
			tz := tip.z * scarpTopScale * 0.96
			turR := math.Max(0.85, R*0.065)
			turH := H * 0.48
			tSegs := segs
			if tSegs > 16 {
				tSegs = 16
			}
			// Corbelled stone bartizan + conical terracotta roof + finial
			mfrtAddCylinderY(trim, tx, H*0.72, tz, turR*0.45, turR*1.08, H*0.22, tSegs, 0, false, true, true)
			mfrtAddCylinderY(wall, tx, H*0.94, tz, turR, turR, turH, tSegs, 0, false, true, true)
			mfrtAddCylinderY(roof, tx, H*0.94+turH, tz, turR*1.22, 0.04, turH*0.92, tSegs, 0, false, true, true)
			mfrtAddFlagpole(trim, accent, tx, H*0.94+turH*1.82, tz, 1.4, 0.95, 0.52, a+0.4)
		}
	}

	// Inner parade barracks block (offset slightly with deterministic seed jitter) + central flagstaff.
	bx := (rng.Float64() - 0.5) * R * 0.12
	bz := -R * 0.24
	barW := R * 0.46
	barD := R * 0.24
	barH := H * 0.66
	mfrtAddBox(wall, bx, 0.22, bz, barW, barH, barD, 0.0)
	mfrtAddGableRoof(roof, bx, 0.22+barH, bz, barW*1.06, barD*1.12, barH*0.48, 0.0)
	// Chimney and entrance steps
	mfrtAddBox(trim, bx+barW*0.30, 0.22+barH, bz-barD*0.18, 0.75, barH*0.68, 0.75, 0.0)
	mfrtAddBox(trim, bx, 0.22, bz+barD*0.55, barW*0.24, 0.45, 0.85, 0.0)

	// Central parade standard flagstaff & plinth.
	mfrtAddCylinderY(trim, 0, 0.22, R*0.14, 1.25, 0.95, 0.65, 8, 0, true, true, true)
	mfrtAddFlagpole(trim, accent, 0, 0.87, R*0.14, H*1.25, 2.2, 1.15, rng.Float64()*math.Pi*2.0)
}

// ============================================================================
// Preset 2: Seafort (coastal island artillery fortress)
// ============================================================================

func mfrtBuildSeaFort(cfg mfrtNormalizedOpts, rng *mfrtRNG, wall, trim, roof, accent *mfrtSubmesh) {
	N := cfg.bastionCount
	R := cfg.radius
	H := cfg.wallHeight
	BD := cfg.bastionDepth
	segs := cfg.segments

	// Wave-break granite/concrete seawall foundation plinth (grounded at Y=0).
	seawallR := R + BD*0.55
	mfrtAddCylinderY(wall, 0, 0, 0, seawallR*1.14, seawallR*0.98, H*0.30, segs, 0, true, true, true)
	// Armor-block riprap / wave-breaker apron ring
	mfrtAddCylinderY(trim, 0, 0, 0, seawallR*1.20, seawallR*1.12, H*0.12, segs, math.Pi/float64(segs), true, true, true)

	// Main casemated concrete fortress ring wall.
	mfrtAddCylinderY(wall, 0, H*0.30, 0, R*1.04, R*0.96, H*0.70, segs, 0, true, true, true)
	// Wide upper concrete gun deck
	mfrtAddCylinderY(trim, 0, H*0.98, 0, R*0.95, R*0.95, H*0.08, segs, 0, false, true, true)

	// Perimeter parapet blocks & gun casemate bastions.
	step := 2.0 * math.Pi / float64(N)
	for i := 0; i < N; i++ {
		a := float64(i) * step
		// Projecting casemate bunker bay
		bx := (R + BD*0.26) * math.Cos(a)
		bz := (R + BD*0.26) * math.Sin(a)
		bayW := math.Max(3.2, R*0.34)
		bayD := math.Max(2.6, BD*0.85)
		mfrtAddFrustumBox(wall, bx, 0, bz, bayD*1.15, bayW*1.12, bayD*0.95, bayW*0.96, H*1.06, a)
		// Dark recessed firing embrasure hood on outer face
		ex := (R + BD*0.66) * math.Cos(a)
		ez := (R + BD*0.66) * math.Sin(a)
		mfrtAddBox(trim, ex, H*0.56, ez, 0.55, H*0.24, bayW*0.56, a)

		if cfg.towers {
			// Rotating armored coastal artillery turret on top of each bastion casemate
			tx := (R + BD*0.18) * math.Cos(a)
			tz := (R + BD*0.18) * math.Sin(a)
			turR := math.Max(1.3, R*0.11)
			turH := H * 0.28
			tYaw := a + (rng.Float64()-0.5)*0.32
			mfrtAddCylinderY(trim, tx, H*1.06, tz, turR*1.08, turR*1.02, turH*0.30, 12, 0, false, true, true)
			mfrtAddCylinderY(roof, tx, H*1.06+turH*0.30, tz, turR, turR*0.82, turH, 10, tYaw, true, true, true)
			// Twin naval gun barrels
			for _, side := range []float64{-0.34, 0.34} {
				ox, oz := mfrtRotY(tx, tz, turR*0.45, side*turR, tYaw)
				ex2, ez2 := mfrtRotY(tx, tz, turR*0.45+turR*2.15, side*turR, tYaw)
				mfrtAddCylinderOriented(roof,
					mfrtVec3{ox, H*1.06 + turH*0.82, oz},
					mfrtVec3{ex2, H*1.06 + turH*1.14, ez2},
					turR*0.16, turR*0.11, 8, 0, false, true, true)
			}
		}
	}

	// Boat landing pier & concrete steps protruding along angle pi/N.
	pierA := step * 0.5
	px := (seawallR + BD*0.45) * math.Cos(pierA)
	pz := (seawallR + BD*0.45) * math.Sin(pierA)
	mfrtAddBox(trim, px, 0, pz, BD*1.15, H*0.26, math.Max(2.6, R*0.18), pierA)

	// Central armored observation & fire-control tower.
	obsR := R * 0.32
	obsH := H * 1.15
	mfrtAddCylinderY(wall, 0, H*1.04, 0, obsR*1.10, obsR*0.92, obsH*0.62, segs, 0, true, true, true)
	// Slotted rangefinder observation gallery
	mfrtAddCylinderY(trim, 0, H*1.04+obsH*0.62, 0, obsR*0.96, obsR*0.96, obsH*0.18, segs, 0, true, true, true)
	mfrtAddCylinderY(roof, 0, H*1.04+obsH*0.80, 0, obsR*1.04, obsR*0.72, obsH*0.22, segs, 0, true, true, true)
	// Coastal signal beacon housing (emissive accent)
	mfrtAddCylinderY(accent, 0, H*1.04+obsH*1.02, 0, obsR*0.36, obsR*0.32, obsH*0.24, 12, 0, false, true, true)
	mfrtAddCylinderY(roof, 0, H*1.04+obsH*1.26, 0, obsR*0.44, 0.04, obsH*0.18, 12, 0, false, true, true)
}

// ============================================================================
// Preset 3: Stockade (frontier sharpened-log timber palisade fort)
// ============================================================================

func mfrtBuildStockade(cfg mfrtNormalizedOpts, rng *mfrtRNG, wall, trim, roof, accent *mfrtSubmesh) {
	N := cfg.bastionCount
	R := cfg.radius
	H := cfg.wallHeight
	BD := cfg.bastionDepth
	segs := cfg.segments

	logSides := 7
	if segs >= 20 {
		logSides = 9
	}
	step := 2.0 * math.Pi / float64(N)
	corners := make([]mfrtVec2, N)
	for i := 0; i < N; i++ {
		a := float64(i) * step
		corners[i] = mfrtVec2{R * math.Cos(a), R * math.Sin(a)}
	}

	// Grounded earthen/packed-timber courtyard floor pad.
	mfrtAddStarPrism(trim, corners, 0, 0.14, 0.96, true, true)

	logR := math.Max(0.22, math.Min(0.38, R*0.022))
	gateGap := math.Max(3.4, R*0.22)

	// Palisade sharpened-log curtain walls + interior wooden catwalk rampart.
	for i := 0; i < N; i++ {
		p0 := corners[i]
		p1 := corners[(i+1)%N]
		dx, dz := p1.x-p0.x, p1.z-p0.z
		edgeLen := math.Hypot(dx, dz)
		yaw := math.Atan2(dz, dx)
		// Inward normal pointing toward center (0,0)
		midX, midZ := 0.5*(p0.x+p1.x), 0.5*(p0.z+p1.z)
		inLen := math.Hypot(midX, midZ)
		inx, inz := -midX/inLen, -midZ/inLen

		logCount := int(math.Round(edgeLen / (logR * 1.92)))
		if logCount < 4 {
			logCount = 4
		}
		for k := 0; k <= logCount; k++ {
			t := float64(k) / float64(logCount)
			distFromMid := math.Abs(t-0.5) * edgeLen
			// Leave opening on wall 0 for the heavy double timber gate
			if i == 0 && distFromMid < gateGap*0.5 {
				continue
			}
			lx := p0.x + dx*t
			lz := p0.z + dz*t
			lh := H * (0.94 + rng.Float64()*0.12)
			tipH := logR * 2.2
			mfrtAddCylinderY(wall, lx, 0, lz, logR, logR*0.92, lh-tipH, logSides, rng.Float64(), false, true, false)
			mfrtAddCylinderY(wall, lx, lh-tipH, lz, logR*0.92, 0.02, tipH, logSides, 0, false, false, true)
		}

		// Interior wooden catwalk plank deck and support posts
		walkH := H * 0.62
		walkOffset := 1.25
		wx0, wz0 := p0.x+inx*walkOffset, p0.z+inz*walkOffset
		wx1, wz1 := p1.x+inx*walkOffset, p1.z+inz*walkOffset
		mfrtAddWallSegment(trim, mfrtVec2{wx0, wz0}, mfrtVec2{wx1, wz1}, walkH, 0.24, 1.55, 1.55)
		// Vertical support timbers
		for _, frac := range []float64{0.2, 0.5, 0.8} {
			sx := wx0 + (wx1-wx0)*frac
			sz := wz0 + (wz1-wz0)*frac
			mfrtAddCylinderY(trim, sx, 0, sz, 0.16, 0.16, walkH, 6, 0, false, true, true)
		}

		// Heavy double timber gatehouse on wall 0
		if i == 0 {
			gateH := H * 0.78
			// Left & right massive gateposts
			for _, sign := range []float64{-0.5, 0.5} {
				gx := midX + (dx/edgeLen)*gateGap*sign
				gz := midZ + (dz/edgeLen)*gateGap*sign
				mfrtAddCylinderY(wall, gx, 0, gz, logR*1.65, logR*1.5, H*1.18, 8, 0, false, true, true)
			}
			// Overhead lintel timber bridge
			mfrtAddBox(wall, midX, gateH, midZ, gateGap*1.25, H*0.26, 1.4, yaw)
			// Double plank gate leaves (slightly angled/recessed)
			mfrtAddBox(roof, midX, 0, midZ, gateGap*0.96, gateH, 0.38, yaw)
			// Cross timber iron/wood braces
			mfrtAddBox(trim, midX-inx*0.24, gateH*0.30, midZ-inz*0.24, gateGap*0.92, 0.22, 0.12, yaw)
			mfrtAddBox(trim, midX-inx*0.24, gateH*0.70, midZ-inz*0.24, gateGap*0.92, 0.22, 0.12, yaw)
			// Flanking gate lanterns
			for _, sign := range []float64{-0.55, 0.55} {
				lx := midX + (dx/edgeLen)*gateGap*sign - inx*0.55
				lz := midZ + (dz/edgeLen)*gateGap*sign - inz*0.55
				mfrtAddBox(accent, lx, gateH*0.86, lz, 0.34, 0.48, 0.34, yaw)
			}
		}
	}

	// Corner blockhouse watchtowers when towers are enabled.
	if cfg.towers {
		twW := math.Max(2.8, BD*0.85)
		for i := 0; i < N; i++ {
			a := float64(i) * step
			tx := (R + BD*0.28) * math.Cos(a)
			tz := (R + BD*0.28) * math.Sin(a)
			// Ground timber base
			mfrtAddBox(wall, tx, 0, tz, twW, H*0.95, twW, a)
			// Overhanging upper blockhouse room
			mfrtAddBox(trim, tx, H*0.92, tz, twW*1.18, 0.28, twW*1.18, a)
			mfrtAddBox(wall, tx, H*0.95+0.25, tz, twW*1.14, H*0.48, twW*1.14, a)
			// Pyramidal shingle roof
			mfrtAddPyramidRoof(roof, tx, H*1.43+0.25, tz, twW*1.32, twW*1.32, H*0.46, a)
		}
	}

	// Interior frontier log cabin + central campfire brazier.
	cabW := R * 0.42
	cabD := R * 0.28
	cabH := H * 0.58
	cabYaw := (rng.Float64() - 0.5) * 0.25
	mfrtAddBox(wall, 0, 0.14, -R*0.24, cabW, cabH, cabD, cabYaw)
	mfrtAddGableRoof(roof, 0, 0.14+cabH, -R*0.24, cabW*1.10, cabD*1.14, cabH*0.52, cabYaw)
	// Central glowing campfire pit
	mfrtAddBrazier(trim, accent, 0, 0.14, R*0.18, math.Max(0.9, R*0.06), segs)
}

// ============================================================================
// Preset 4: Stronghold (monumental dwarven/fantasy carved stone bastion)
// ============================================================================

func mfrtBuildStronghold(cfg mfrtNormalizedOpts, rng *mfrtRNG, wall, trim, roof, accent *mfrtSubmesh) {
	N := cfg.bastionCount
	R := cfg.radius
	H := cfg.wallHeight
	BD := cfg.bastionDepth
	segs := cfg.segments

	step := 2.0 * math.Pi / float64(N)
	outerPts := make([]mfrtVec2, N)
	for i := 0; i < N; i++ {
		a := float64(i) * step
		outerPts[i] = mfrtVec2{R * math.Cos(a), R * math.Sin(a)}
	}

	// Monumental battered stone curtain enclosure + elevated courtyard deck.
	mfrtAddStarPrism(wall, outerPts, 0, H, 0.90, true, false)
	mfrtAddStarPrism(trim, outerPts, H*0.86, H*0.95, 0.89, false, true)
	mfrtAddStarPrism(trim, outerPts, 0, 0.35, 0.72, true, true)

	// Heavy notched battlements along every wall edge.
	for i := 0; i < N; i++ {
		p0 := mfrtVec2{outerPts[i].x * 0.90, outerPts[i].z * 0.90}
		p1 := mfrtVec2{outerPts[(i+1)%N].x * 0.90, outerPts[(i+1)%N].z * 0.90}
		mfrtAddMerlons(wall, p0, p1, H*0.95, H*0.22, math.Max(0.75, R*0.05), 5)
	}

	// Projecting carved stone corner bastions & watchtowers.
	for i := 0; i < N; i++ {
		a := float64(i) * step
		bx := (R + BD*0.35) * math.Cos(a)
		bz := (R + BD*0.35) * math.Sin(a)
		bw := math.Max(3.4, BD*0.92)
		mfrtAddFrustumBox(wall, bx, 0, bz, bw*1.18, bw*1.18, bw*0.92, bw*0.92, H*1.12, a)
		// Carved bevelled cornice trim band
		mfrtAddBox(trim, bx, H*1.08, bz, bw*1.02, H*0.10, bw*1.02, a)

		if cfg.towers {
			twH := H * (0.68 + rng.Float64()*0.08)
			mfrtAddFrustumBox(wall, bx, H*1.18, bz, bw*0.84, bw*0.84, bw*0.72, bw*0.72, twH, a)
			mfrtAddBox(roof, bx, H*1.18+twH, bz, bw*0.82, H*0.12, bw*0.82, a)
			mfrtAddBrazier(trim, accent, bx, H*1.18+twH+H*0.12, bz, math.Max(0.75, bw*0.22), segs)
		}
	}

	// Brazier-flanked grand dwarven gate on side 0 (between bastion 0 and 1).
	gateA := step * 0.5
	gx := R * 0.96 * math.Cos(gateA)
	gz := R * 0.96 * math.Sin(gateA)
	gateW := math.Max(4.2, R*0.28)
	// Stepped entrance causeway
	for s := 0; s < 3; s++ {
		off := BD*0.55 + float64(s)*1.25
		sx := (R + off) * math.Cos(gateA)
		sz := (R + off) * math.Sin(gateA)
		mfrtAddBox(trim, sx, 0, sz, 1.4, H*0.12*float64(3-s), gateW*(1.05+float64(s)*0.12), gateA)
	}
	// Towering carved gate pylons + iron-bound double gate
	mfrtAddFrustumBox(wall, gx, 0, gz, 2.8, gateW*1.32, 2.3, gateW*1.16, H*1.38, gateA)
	mfrtAddBox(trim, gx, H*1.36, gz, 2.55, H*0.14, gateW*1.24, gateA)
	mfrtAddBox(roof, gx+math.Cos(gateA)*0.95, 0, gz+math.Sin(gateA)*0.95, 1.1, H*0.88, gateW*0.64, gateA)
	// Twin roaring fire braziers flanking the grand gate
	for _, sign := range []float64{-0.62, 0.62} {
		fx, fz := mfrtRotY(gx, gz, BD*0.52, sign*gateW, gateA)
		mfrtAddBrazier(trim, accent, fx, 0, fz, math.Max(1.0, R*0.065), segs)
	}

	// Central stepped dwarven citadel keep.
	keepW := R * 0.56
	keepH1 := H * 1.15
	keepH2 := H * 0.72
	mfrtAddFrustumBox(wall, 0, 0.35, 0, keepW*1.12, keepW*1.12, keepW*0.92, keepW*0.92, keepH1, gateA)
	mfrtAddBox(trim, 0, 0.35+keepH1, 0, keepW*0.98, H*0.12, keepW*0.98, gateA)
	mfrtAddFrustumBox(wall, 0, 0.35+keepH1+H*0.12, 0, keepW*0.72, keepW*0.72, keepW*0.58, keepW*0.58, keepH2, gateA)
	mfrtAddPyramidRoof(roof, 0, 0.35+keepH1+H*0.12+keepH2, 0, keepW*0.68, keepW*0.68, H*0.42, gateA)
}

// ============================================================================
// Preset 5: SciFi (armored hexagonal/N-gon planetary defense citadel)
// ============================================================================

func mfrtBuildSciFi(cfg mfrtNormalizedOpts, rng *mfrtRNG, wall, trim, roof, accent *mfrtSubmesh) {
	N := cfg.bastionCount
	if N < 4 {
		N = 4
	}
	R := cfg.radius
	H := cfg.wallHeight
	BD := cfg.bastionDepth
	segs := cfg.segments

	step := 2.0 * math.Pi / float64(N)
	hullPts := make([]mfrtVec2, N)
	for i := 0; i < N; i++ {
		a := float64(i) * step
		hullPts[i] = mfrtVec2{R * math.Cos(a), R * math.Sin(a)}
	}

	// Armored foundation pad & aggressively sloped alloy blast walls.
	mfrtAddStarPrism(trim, hullPts, 0, H*0.16, 1.06, true, true)
	mfrtAddStarPrism(wall, hullPts, H*0.16, H, 0.84, false, true)
	// Upper recessed armored command deck
	mfrtAddStarPrism(trim, hullPts, H, H*1.08, 0.78, false, true)

	// Perimeter bastion sponsons, glowing conduit strips, and turret pylons.
	for i := 0; i < N; i++ {
		a := float64(i) * step
		sx := (R + BD*0.32) * math.Cos(a)
		sz := (R + BD*0.32) * math.Sin(a)
		sw := math.Max(2.8, BD*0.85)
		// Sloped armored sponson pylon
		mfrtAddFrustumBox(wall, sx, 0, sz, sw*1.25, sw*1.10, sw*0.86, sw*0.82, H*1.04, a)
		// Emissive energy conduit rib running up the outer face
		cx := (R + BD*0.72) * math.Cos(a)
		cz := (R + BD*0.72) * math.Sin(a)
		mfrtAddBox(accent, cx, H*0.18, cz, 0.36, H*0.74, 0.32, a)

		if cfg.towers {
			// Perimeter defense turret pylon
			pylH := H * 0.42
			tYaw := a + (rng.Float64()-0.5)*0.40
			mfrtAddCylinderY(trim, sx, H*1.04, sz, sw*0.34, sw*0.28, pylH*0.55, 8, a, true, true, true)
			mfrtAddBox(roof, sx, H*1.04+pylH*0.50, sz, sw*0.62, pylH*0.58, sw*0.48, tYaw)
			// Glowing sensor strip on turret
			mx, mz := mfrtRotY(sx, sz, sw*0.32, 0, tYaw)
			mfrtAddBox(accent, mx, H*1.04+pylH*0.76, mz, 0.14, 0.18, sw*0.34, tYaw)
			// Twin rail/plasma barrels
			for _, side := range []float64{-0.18, 0.18} {
				bx0, bz0 := mfrtRotY(sx, sz, sw*0.24, side*sw, tYaw)
				bx1, bz1 := mfrtRotY(sx, sz, sw*1.15, side*sw, tYaw)
				mfrtAddCylinderOriented(roof,
					mfrtVec3{bx0, H*1.04 + pylH*0.78, bz0},
					mfrtVec3{bx1, H*1.04 + pylH*0.92, bz1},
					0.14, 0.10, 6, 0, true, true, true)
			}
		}
	}

	// Armored blast bulkhead gate on face 0.
	gateA := step * 0.5
	gx := R * 0.92 * math.Cos(gateA)
	gz := R * 0.92 * math.Sin(gateA)
	gateW := math.Max(3.6, R*0.25)
	mfrtAddFrustumBox(roof, gx, 0, gz, 2.2, gateW*1.18, 1.6, gateW*0.96, H*0.84, gateA)
	mfrtAddBox(accent, gx+math.Cos(gateA)*0.92, H*0.72, gz+math.Sin(gateA)*0.92, 0.24, 0.22, gateW*0.78, gateA)

	// Central glowing planetary shield-emitter spire.
	coreR := R * 0.28
	spireH := H * 1.65
	mfrtAddCylinderY(wall, 0, H*1.08, 0, coreR*1.15, coreR*0.72, spireH*0.42, 6, 0, true, true, true)
	// Four emitter stabilization fins
	for f := 0; f < 4; f++ {
		fa := float64(f)*math.Pi*0.5 + math.Pi*0.25
		fx := coreR * 0.85 * math.Cos(fa)
		fz := coreR * 0.85 * math.Sin(fa)
		mfrtAddFrustumBox(roof, fx, H*1.08, fz, coreR*0.65, 0.45, coreR*0.22, 0.28, spireH*0.76, fa)
	}
	// Glowing energy core column & stacked emitter rings
	mfrtAddCylinderY(accent, 0, H*1.08+spireH*0.40, 0, coreR*0.36, coreR*0.18, spireH*0.60, segs, 0, false, true, true)
	for r := 0; r < 3; r++ {
		ry := H*1.08 + spireH*(0.52+float64(r)*0.16)
		rr := coreR * (0.58 - float64(r)*0.10)
		mfrtAddCylinderY(accent, 0, ry, 0, rr, rr*0.96, 0.26, segs, 0, false, true, true)
	}
	// Emitter tip cap
	mfrtAddCylinderY(roof, 0, H*1.08+spireH, 0, coreR*0.22, 0.03, spireH*0.18, 6, 0, true, true, true)

	// Offset comms array dish + antenna mast on upper command deck.
	commA := gateA + math.Pi
	cmx := R * 0.44 * math.Cos(commA)
	cmz := R * 0.44 * math.Sin(commA)
	mfrtAddCylinderY(trim, cmx, H*1.08, cmz, 0.48, 0.30, H*0.58, 8, 0, true, true, true)
	dishP0 := mfrtVec3{cmx, H*1.08 + H*0.58, cmz}
	dishP1 := mfrtVec3{cmx + math.Cos(commA)*0.95, H*1.08 + H*0.76, cmz + math.Sin(commA)*0.95}
	mfrtAddCylinderOriented(roof, dishP0, dishP1, 0.22, 1.35, 12, 0, false, true, true)
	mfrtAddCylinderOriented(accent, dishP0,
		mfrtVec3{cmx + math.Cos(commA)*1.45, H*1.08 + H*0.86, cmz + math.Sin(commA)*1.45},
		0.10, 0.04, 8, 0, false, true, true)
}

// ============================================================================
// Math, RNG, Color, and File Helpers
// ============================================================================

func mfrtNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mfrtRNG struct {
	state uint64
}

func mfrtNewRNG(seed int64) *mfrtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mfrtRNG{state: s}
}

func (r *mfrtRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mfrtRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mfrtCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mfrtCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mfrtCleanZero(v[0]), mfrtCleanZero(v[1]), mfrtCleanZero(v[2])}
}

func mfrtIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mfrtResolveColor(raw, fallback string) (string, [3]float64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		s = fallback
	}
	hexBody := strings.TrimPrefix(s, "#")
	if len(hexBody) != 6 {
		return "", [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	r, errR := strconv.ParseUint(hexBody[0:2], 16, 8)
	g, errG := strconv.ParseUint(hexBody[2:4], 16, 8)
	b, errB := strconv.ParseUint(hexBody[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return "", [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	canon := fmt.Sprintf("#%02x%02x%02x", r, g, b)
	lin := [3]float64{
		mfrtSRGBToLinear(float64(r) / 255.0),
		mfrtSRGBToLinear(float64(g) / 255.0),
		mfrtSRGBToLinear(float64(b) / 255.0),
	}
	return canon, lin, nil
}

func mfrtSRGBToLinear(c float64) float64 {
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

func mfrtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshfortress-*.tmp")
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
