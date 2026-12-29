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
	mmsqDefaultPreset        = "ottoman"
	mmsqDefaultWidth         = 16.0
	mmsqDefaultDepth         = 16.0
	mmsqDefaultHallHeight    = 8.5
	mmsqDefaultDomeRadius    = 4.8
	mmsqDefaultMinarets      = 4
	mmsqDefaultMinaretHeight = 22.0
	mmsqDefaultSegments      = 20
	mmsqDefaultSeed          = int64(1)

	mmsqMinMinarets = 0
	mmsqMaxMinarets = 4
	mmsqMinSegments = 8
	mmsqMaxSegments = 48
)

// MeshMosqueOptions configures BuildMeshMosque and WriteMeshMosqueGLB.
type MeshMosqueOptions struct {
	Preset        string
	Width         float64
	Depth         float64
	HallHeight    float64
	DomeRadius    float64
	Minarets      int
	MinaretHeight float64
	Segments      int
	Seed          int64
	WallColor     string
	DomeColor     string
	TileColor     string
	GoldColor     string
	TrimColor     string
}

// DefaultMeshMosqueOptions returns the default procedural mosque landmark generator options.
func DefaultMeshMosqueOptions() MeshMosqueOptions {
	return MeshMosqueOptions{
		Preset:        mmsqDefaultPreset,
		Width:         mmsqDefaultWidth,
		Depth:         mmsqDefaultDepth,
		HallHeight:    mmsqDefaultHallHeight,
		DomeRadius:    mmsqDefaultDomeRadius,
		Minarets:      mmsqDefaultMinarets,
		MinaretHeight: mmsqDefaultMinaretHeight,
		Segments:      mmsqDefaultSegments,
		Seed:          mmsqDefaultSeed,
	}
}

// MeshMosqueReport summarizes a BuildMeshMosque or WriteMeshMosqueGLB run.
type MeshMosqueReport struct {
	Output        string     `json:"output,omitempty"`
	Preset        string     `json:"preset"`
	Width         float64    `json:"width"`
	Depth         float64    `json:"depth"`
	HallHeight    float64    `json:"hallHeight"`
	DomeRadius    float64    `json:"domeRadius"`
	Minarets      int        `json:"minarets"`
	MinaretHeight float64    `json:"minaretHeight"`
	Segments      int        `json:"segments"`
	Seed          int64      `json:"seed"`
	Vertices      int        `json:"vertices"`
	Triangles     int        `json:"triangles"`
	Submeshes     int        `json:"submeshes"`
	BoundsMin     [3]float64 `json:"boundsMin"`
	BoundsMax     [3]float64 `json:"boundsMax"`
}

type mmsqPalette struct {
	wallHex   string
	domeHex   string
	tileHex   string
	goldHex   string
	trimHex   string
	wallRough float32
	wallMetal float32
	domeRough float32
	domeMetal float32
	tileRough float32
	tileMetal float32
	trimRough float32
	trimMetal float32
	goldRough float32
	goldMetal float32
}

func mmsqPresetPalette(preset string) mmsqPalette {
	switch preset {
	case "persian":
		return mmsqPalette{
			wallHex: "#d6be96", domeHex: "#1c9ea8", tileHex: "#1b4e8c", goldHex: "#d8a832", trimHex: "#5a3d28",
			wallRough: 0.78, wallMetal: 0.0,
			domeRough: 0.22, domeMetal: 0.10,
			tileRough: 0.20, tileMetal: 0.08,
			trimRough: 0.68, trimMetal: 0.04,
			goldRough: 0.24, goldMetal: 0.88,
		}
	case "moorish":
		return mmsqPalette{
			wallHex: "#d8b480", domeHex: "#b85636", tileHex: "#a83828", goldHex: "#d4a438", trimHex: "#4e3322",
			wallRough: 0.82, wallMetal: 0.0,
			domeRough: 0.70, domeMetal: 0.0,
			tileRough: 0.42, tileMetal: 0.04,
			trimRough: 0.66, trimMetal: 0.04,
			goldRough: 0.26, goldMetal: 0.86,
		}
	case "mughal":
		return mmsqPalette{
			wallHex: "#edeae2", domeHex: "#f4f2ec", tileHex: "#a84438", goldHex: "#dca834", trimHex: "#c8b99e",
			wallRough: 0.36, wallMetal: 0.02,
			domeRough: 0.30, domeMetal: 0.04,
			tileRough: 0.48, tileMetal: 0.04,
			trimRough: 0.50, trimMetal: 0.04,
			goldRough: 0.22, goldMetal: 0.90,
		}
	case "sahel":
		return mmsqPalette{
			wallHex: "#b88a5c", domeHex: "#a6784c", tileHex: "#9c6c42", goldHex: "#d2a84a", trimHex: "#4a3220",
			wallRough: 0.92, wallMetal: 0.0,
			domeRough: 0.88, domeMetal: 0.0,
			tileRough: 0.86, tileMetal: 0.0,
			trimRough: 0.80, trimMetal: 0.0,
			goldRough: 0.32, goldMetal: 0.78,
		}
	default: // ottoman
		return mmsqPalette{
			wallHex: "#ded6c6", domeHex: "#6a747e", tileHex: "#245c8a", goldHex: "#d8a836", trimHex: "#54483e",
			wallRough: 0.76, wallMetal: 0.0,
			domeRough: 0.42, domeMetal: 0.52,
			tileRough: 0.24, tileMetal: 0.08,
			trimRough: 0.66, trimMetal: 0.06,
			goldRough: 0.24, goldMetal: 0.88,
		}
	}
}

type mmsqNormalizedOpts struct {
	preset        string
	width         float64
	depth         float64
	hallHeight    float64
	domeRadius    float64
	minarets      int
	minaretHeight float64
	segments      int
	seed          int64
	palette       mmsqPalette
	wallColor     [3]float64
	domeColor     [3]float64
	tileColor     [3]float64
	goldColor     [3]float64
	trimColor     [3]float64
}

func mmsqNormalizeOptions(opts MeshMosqueOptions) (mmsqNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mmsqDefaultPreset
	}
	switch preset {
	case "ottoman", "persian", "moorish", "mughal", "sahel":
	default:
		return mmsqNormalizedOpts{}, fmt.Errorf("gen mesh mosque: unsupported preset %q (want ottoman, persian, moorish, mughal, or sahel)", opts.Preset)
	}

	if !mmsqIsFinite(opts.Width) || opts.Width <= 0 {
		return mmsqNormalizedOpts{}, fmt.Errorf("gen mesh mosque: width must be finite and > 0, got %v", opts.Width)
	}
	if !mmsqIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mmsqNormalizedOpts{}, fmt.Errorf("gen mesh mosque: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mmsqIsFinite(opts.HallHeight) || opts.HallHeight <= 0 {
		return mmsqNormalizedOpts{}, fmt.Errorf("gen mesh mosque: hall-height must be finite and > 0, got %v", opts.HallHeight)
	}
	if !mmsqIsFinite(opts.DomeRadius) || opts.DomeRadius <= 0 {
		return mmsqNormalizedOpts{}, fmt.Errorf("gen mesh mosque: dome-radius must be finite and > 0, got %v", opts.DomeRadius)
	}
	if opts.Minarets < mmsqMinMinarets || opts.Minarets > mmsqMaxMinarets {
		return mmsqNormalizedOpts{}, fmt.Errorf("gen mesh mosque: minarets must be in [%d, %d], got %d", mmsqMinMinarets, mmsqMaxMinarets, opts.Minarets)
	}
	if !mmsqIsFinite(opts.MinaretHeight) || opts.MinaretHeight <= 0 {
		return mmsqNormalizedOpts{}, fmt.Errorf("gen mesh mosque: minaret-height must be finite and > 0, got %v", opts.MinaretHeight)
	}
	if opts.Segments < mmsqMinSegments || opts.Segments > mmsqMaxSegments {
		return mmsqNormalizedOpts{}, fmt.Errorf("gen mesh mosque: segments must be in [%d, %d], got %d", mmsqMinSegments, mmsqMaxSegments, opts.Segments)
	}

	pal := mmsqPresetPalette(preset)

	parseColor := func(raw, fallback, label string) ([3]float64, error) {
		c := strings.TrimSpace(raw)
		if c == "" {
			c = fallback
		}
		rgb, err := mmsqParseHexRGBLinear(c)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return rgb, nil
	}

	wallColor, err := parseColor(opts.WallColor, pal.wallHex, "wall-color")
	if err != nil {
		return mmsqNormalizedOpts{}, err
	}
	domeColor, err := parseColor(opts.DomeColor, pal.domeHex, "dome-color")
	if err != nil {
		return mmsqNormalizedOpts{}, err
	}
	tileColor, err := parseColor(opts.TileColor, pal.tileHex, "tile-color")
	if err != nil {
		return mmsqNormalizedOpts{}, err
	}
	goldColor, err := parseColor(opts.GoldColor, pal.goldHex, "gold-color")
	if err != nil {
		return mmsqNormalizedOpts{}, err
	}
	trimColor, err := parseColor(opts.TrimColor, pal.trimHex, "trim-color")
	if err != nil {
		return mmsqNormalizedOpts{}, err
	}

	// Clamp effective dome radius so it sits cleanly over the prayer hall roof.
	maxDomeR := 0.44 * math.Min(opts.Width, opts.Depth)
	effDomeR := math.Min(opts.DomeRadius, maxDomeR)

	return mmsqNormalizedOpts{
		preset:        preset,
		width:         opts.Width,
		depth:         opts.Depth,
		hallHeight:    opts.HallHeight,
		domeRadius:    effDomeR,
		minarets:      opts.Minarets,
		minaretHeight: opts.MinaretHeight,
		segments:      opts.Segments,
		seed:          opts.Seed,
		palette:       pal,
		wallColor:     wallColor,
		domeColor:     domeColor,
		tileColor:     tileColor,
		goldColor:     goldColor,
		trimColor:     trimColor,
	}, nil
}

type mmsqBuckets struct {
	wall *mmsqSubmesh
	dome *mmsqSubmesh
	tile *mmsqSubmesh
	trim *mmsqSubmesh
	gold *mmsqSubmesh
}

// BuildMeshMosque constructs a deterministic procedural multi-material architectural mosque landmark.
func BuildMeshMosque(opts MeshMosqueOptions) (*scenemodel.Built, MeshMosqueReport, error) {
	cfg, err := mmsqNormalizeOptions(opts)
	if err != nil {
		return nil, MeshMosqueReport{}, err
	}

	b := &mmsqBuckets{
		wall: &mmsqSubmesh{},
		dome: &mmsqSubmesh{},
		tile: &mmsqSubmesh{},
		trim: &mmsqSubmesh{},
		gold: &mmsqSubmesh{},
	}
	rng := mmsqNewRNG(cfg.seed)

	switch cfg.preset {
	case "ottoman":
		mmsqBuildOttoman(cfg, rng, b)
	case "persian":
		mmsqBuildPersian(cfg, rng, b)
	case "moorish":
		mmsqBuildMoorish(cfg, rng, b)
	case "mughal":
		mmsqBuildMughal(cfg, rng, b)
	case "sahel":
		mmsqBuildSahel(cfg, rng, b)
	}

	specs := []struct {
		name  string
		sub   *mmsqSubmesh
		color [3]float64
		rough float32
		metal float32
	}{
		{"mosque_wall", b.wall, cfg.wallColor, cfg.palette.wallRough, cfg.palette.wallMetal},
		{"mosque_dome", b.dome, cfg.domeColor, cfg.palette.domeRough, cfg.palette.domeMetal},
		{"mosque_tile", b.tile, cfg.tileColor, cfg.palette.tileRough, cfg.palette.tileMetal},
		{"mosque_trim", b.trim, cfg.trimColor, cfg.palette.trimRough, cfg.palette.trimMetal},
		{"mosque_gold", b.gold, cfg.goldColor, cfg.palette.goldRough, cfg.palette.goldMetal},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name:        sp.name,
				DoubleSided: sp.name == "mosque_dome" || sp.name == "mosque_wall", // seen from both sides
				BaseColor: math3d.Vec4{
					X: float32(sp.color[0]),
					Y: float32(sp.color[1]),
					Z: float32(sp.color[2]),
					W: 1.0,
				},
				Roughness: sp.rough,
				Metallic:  sp.metal,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("mosque")
	if err := root.AddChild(node); err != nil {
		return nil, MeshMosqueReport{}, fmt.Errorf("gen mesh mosque: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mosque": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "mosque",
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

	rep := MeshMosqueReport{
		Preset:        cfg.preset,
		Width:         cfg.width,
		Depth:         cfg.depth,
		HallHeight:    cfg.hallHeight,
		DomeRadius:    cfg.domeRadius,
		Minarets:      cfg.minarets,
		MinaretHeight: cfg.minaretHeight,
		Segments:      cfg.segments,
		Seed:          cfg.seed,
		Vertices:      totalVerts,
		Triangles:     totalTris,
		Submeshes:     len(parts),
		BoundsMin:     mmsqCleanVec3(bMin),
		BoundsMax:     mmsqCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshMosqueGLB generates a procedural mosque landmark and writes it atomically to outPath.
func WriteMeshMosqueGLB(outPath string, opts MeshMosqueOptions) (MeshMosqueReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshMosqueReport{}, errors.New("gen mesh mosque: output path is required")
	}

	built, rep, err := BuildMeshMosque(opts)
	if err != nil {
		return MeshMosqueReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshMosqueReport{}, fmt.Errorf("gen mesh mosque: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshMosqueReport{}, fmt.Errorf("gen mesh mosque: mkdir: %w", err)
	}
	if err := mmsqWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshMosqueReport{}, fmt.Errorf("gen mesh mosque: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Geometry primitives (all prefixed with mmsq)
// ============================================================================

type mmsqSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mmsqSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mmsqNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmsqSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mmsqSubmesh) AddQuadFlat(p0, p1, p2, p3 mmsqVec3, uScale, vScale float64) {
	nx, ny, nz := mmsqTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
	va := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, 0, 0)
	vb := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, uScale, 0)
	vc := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, uScale, vScale)
	vd := m.AddVertex(p3.x, p3.y, p3.z, nx, ny, nz, 0, vScale)
	m.AddTri(va, vb, vc)
	m.AddTri(va, vc, vd)
}

func (m *mmsqSubmesh) AddTriFlat(p0, p1, p2 mmsqVec3, u0, v0, u1, v1, u2, v2 float64) {
	nx, ny, nz := mmsqTriNormal(p0.x, p0.y, p0.z, p1.x, p1.y, p1.z, p2.x, p2.y, p2.z)
	va := m.AddVertex(p0.x, p0.y, p0.z, nx, ny, nz, u0, v0)
	vb := m.AddVertex(p1.x, p1.y, p1.z, nx, ny, nz, u1, v1)
	vc := m.AddVertex(p2.x, p2.y, p2.z, nx, ny, nz, u2, v2)
	m.AddTri(va, vb, vc)
}

type mmsqVec3 struct {
	x, y, z float64
}

func mmsqAdd(a, b mmsqVec3) mmsqVec3 { return mmsqVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mmsqSub(a, b mmsqVec3) mmsqVec3 { return mmsqVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mmsqScale(a mmsqVec3, s float64) mmsqVec3 { return mmsqVec3{a.x * s, a.y * s, a.z * s} }

func mmsqCross(a, b mmsqVec3) mmsqVec3 {
	return mmsqVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mmsqUnit(a mmsqVec3) mmsqVec3 {
	nx, ny, nz := mmsqNormalize3(a.x, a.y, a.z)
	return mmsqVec3{nx, ny, nz}
}

func mmsqOrthoBasis(axis mmsqVec3) (mmsqVec3, mmsqVec3, mmsqVec3) {
	w := mmsqUnit(axis)
	ref := mmsqVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mmsqVec3{1, 0, 0}
	}
	u := mmsqUnit(mmsqCross(ref, w))
	v := mmsqUnit(mmsqCross(w, u))
	return u, v, w
}

// mmsqAddBox adds an axis-aligned box centered in X/Z at (cx, cz) with bottom at y0.
func mmsqAddBox(m *mmsqSubmesh, cx, y0, cz, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hz := sx*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y1 := y0 + sy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.AddQuadFlat(mmsqVec3{x0, y0, z1}, mmsqVec3{x1, y0, z1}, mmsqVec3{x1, y1, z1}, mmsqVec3{x0, y1, z1}, sx, sy)
	// -Z back
	m.AddQuadFlat(mmsqVec3{x1, y0, z0}, mmsqVec3{x0, y0, z0}, mmsqVec3{x0, y1, z0}, mmsqVec3{x1, y1, z0}, sx, sy)
	// +X right
	m.AddQuadFlat(mmsqVec3{x1, y0, z1}, mmsqVec3{x1, y0, z0}, mmsqVec3{x1, y1, z0}, mmsqVec3{x1, y1, z1}, sz, sy)
	// -X left
	m.AddQuadFlat(mmsqVec3{x0, y0, z0}, mmsqVec3{x0, y0, z1}, mmsqVec3{x0, y1, z1}, mmsqVec3{x0, y1, z0}, sz, sy)
	// +Y top
	m.AddQuadFlat(mmsqVec3{x0, y1, z1}, mmsqVec3{x1, y1, z1}, mmsqVec3{x1, y1, z0}, mmsqVec3{x0, y1, z0}, sx, sz)
	// -Y bottom
	m.AddQuadFlat(mmsqVec3{x0, y0, z0}, mmsqVec3{x1, y0, z0}, mmsqVec3{x1, y0, z1}, mmsqVec3{x0, y0, z1}, sx, sz)
}

// mmsqAddTaperedBox adds a battered rectangular frustum centered at (cx, cz) from y0 to y0+sy.
func mmsqAddTaperedBox(m *mmsqSubmesh, cx, y0, cz, sx0, sz0, sx1, sz1, sy float64) {
	if sy <= 1e-8 {
		return
	}
	y1 := y0 + sy
	bx0, bx1 := cx-sx0*0.5, cx+sx0*0.5
	bz0, bz1 := cz-sz0*0.5, cz+sz0*0.5
	tx0, tx1 := cx-sx1*0.5, cx+sx1*0.5
	tz0, tz1 := cz-sz1*0.5, cz+sz1*0.5

	// +Z front
	m.AddQuadFlat(mmsqVec3{bx0, y0, bz1}, mmsqVec3{bx1, y0, bz1}, mmsqVec3{tx1, y1, tz1}, mmsqVec3{tx0, y1, tz1}, sx0, sy)
	// -Z back
	m.AddQuadFlat(mmsqVec3{bx1, y0, bz0}, mmsqVec3{bx0, y0, bz0}, mmsqVec3{tx0, y1, tz0}, mmsqVec3{tx1, y1, tz0}, sx0, sy)
	// +X right
	m.AddQuadFlat(mmsqVec3{bx1, y0, bz1}, mmsqVec3{bx1, y0, bz0}, mmsqVec3{tx1, y1, tz0}, mmsqVec3{tx1, y1, tz1}, sz0, sy)
	// -X left
	m.AddQuadFlat(mmsqVec3{bx0, y0, bz0}, mmsqVec3{bx0, y0, bz1}, mmsqVec3{tx0, y1, tz1}, mmsqVec3{tx0, y1, tz0}, sz0, sy)
	// +Y top
	if sx1 > 1e-6 && sz1 > 1e-6 {
		m.AddQuadFlat(mmsqVec3{tx0, y1, tz1}, mmsqVec3{tx1, y1, tz1}, mmsqVec3{tx1, y1, tz0}, mmsqVec3{tx0, y1, tz0}, sx1, sz1)
	}
	// -Y bottom
	if sx0 > 1e-6 && sz0 > 1e-6 {
		m.AddQuadFlat(mmsqVec3{bx0, y0, bz0}, mmsqVec3{bx1, y0, bz0}, mmsqVec3{bx1, y0, bz1}, mmsqVec3{bx0, y0, bz1}, sx0, sz0)
	}
}

type mmsqProfilePt struct {
	y      float64
	r      float64
	fluted bool
}

// mmsqAddLathe revolves a vertical profile around (cx, cz) with outward normals and UVs.
func mmsqAddLathe(m *mmsqSubmesh, cx, yBase, cz float64, pts []mmsqProfilePt, segments, fluteCount int, fluteAmp float64, capBottom, capTop bool) {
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

	evalR := func(pt mmsqProfilePt, theta float64) float64 {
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
					n0x, n0y, n0z = mmsqNormalize3(nr*c0+tang*s0, ny, nr*s0-tang*c0)
				}
				if r01 > 1e-6 {
					tang := d1 / r01
					n1x, n1y, n1z = mmsqNormalize3(nr*c1+tang*s1, ny, nr*s1-tang*c1)
				}
			}

			va := m.AddVertex(cx+r00*c0, yBase+p0.y, cz+r00*s0, n0x, n0y, n0z, u0, vCoords[i])
			vb := m.AddVertex(cx+r01*c1, yBase+p0.y, cz+r01*s1, n1x, n1y, n1z, u1, vCoords[i])
			vc := m.AddVertex(cx+r11*c1, yBase+p1.y, cz+r11*s1, n1x, n1y, n1z, u1, vCoords[i+1])
			vd := m.AddVertex(cx+r10*c0, yBase+p1.y, cz+r10*s0, n0x, n0y, n0z, u0, vCoords[i+1])

			if r00 > 1e-8 || r01 > 1e-8 {
				m.AddTri(va, vd, vc)
			}
			if r10 > 1e-8 || r11 > 1e-8 {
				m.AddTri(va, vc, vb)
			}
		}
	}

	if capBottom && pts[0].r > 1e-6 {
		y0 := yBase + pts[0].y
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
		y1 := yBase + last.y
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

// mmsqAddSemiDome adds a partial hemisphere dome spanning [startAngle, startAngle+arcAngle].
func mmsqAddSemiDome(m *mmsqSubmesh, cx, yBase, cz, radius, height, startAngle, arcAngle float64, segs int) {
	if radius <= 1e-6 || height <= 1e-6 || segs < 4 {
		return
	}
	rings := segs / 2
	if rings < 6 {
		rings = 6
	}
	arcSegs := segs / 2
	if arcSegs < 6 {
		arcSegs = 6
	}

	for r := 0; r < rings; r++ {
		phi0 := 0.5 * math.Pi * float64(r) / float64(rings)
		phi1 := 0.5 * math.Pi * float64(r+1) / float64(rings)
		rad0, y0 := radius*math.Cos(phi0), height*math.Sin(phi0)
		rad1, y1 := radius*math.Cos(phi1), height*math.Sin(phi1)
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)

		// Meridian normal components.
		nr0, ny0 := math.Cos(phi0)/radius, math.Sin(phi0)/height
		nr1, ny1 := math.Cos(phi1)/radius, math.Sin(phi1)/height

		for s := 0; s < arcSegs; s++ {
			t0 := startAngle + arcAngle*float64(s)/float64(arcSegs)
			t1 := startAngle + arcAngle*float64(s+1)/float64(arcSegs)
			u0 := float64(s) / float64(arcSegs)
			u1 := float64(s+1) / float64(arcSegs)

			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			va := m.AddVertex(cx+rad0*c0, yBase+y0, cz+rad0*s0, nr0*c0, ny0, nr0*s0, u0, v0)
			vb := m.AddVertex(cx+rad0*c1, yBase+y0, cz+rad0*s1, nr0*c1, ny0, nr0*s1, u1, v0)
			vc := m.AddVertex(cx+rad1*c1, yBase+y1, cz+rad1*s1, nr1*c1, ny1, nr1*s1, u1, v1)
			vd := m.AddVertex(cx+rad1*c0, yBase+y1, cz+rad1*s0, nr1*c0, ny1, nr1*s0, u0, v1)

			if rad0 > 1e-6 {
				m.AddTri(va, vd, vc)
			}
			if rad1 > 1e-6 {
				m.AddTri(va, vc, vb)
			}
		}
	}
}

// mmsqAddCylinderOriented adds a frustum or polygonal prism along p0 -> p1.
func mmsqAddCylinderOriented(m *mmsqSubmesh, p0, p1 mmsqVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mmsqSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mmsqOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mmsqVec3, rad, angle float64) mmsqVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mmsqAdd(base, mmsqAdd(mmsqScale(uAxis, rad*c), mmsqScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mmsqVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mmsqAdd(mmsqScale(uAxis, c), mmsqScale(vAxis, s))
		return mmsqUnit(mmsqAdd(mmsqScale(radDir, nr), mmsqScale(wAxis, nw)))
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
		nStart := mmsqScale(wAxis, -1)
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

// mmsqArchCurve evaluates a 2D arch curve (u in [-halfW, halfW], y >= springY) for styles:
// "round", "pointed", or "horseshoe". t in [0, 1] runs from left (-u) to right (+u).
func mmsqArchCurve(t, halfW, springY, apexY float64, style string) (float64, float64) {
	rise := apexY - springY
	switch style {
	case "pointed":
		// Two intersecting circular-like pointed curves meeting at apex.
		if t <= 0.5 {
			s := t * 2.0 // 0..1
			ang := math.Pi * 0.5 * s
			u := -halfW * math.Cos(ang)
			y := springY + rise*math.Pow(math.Sin(ang), 0.85)
			return u, y
		}
		s := (t - 0.5) * 2.0 // 0..1
		ang := math.Pi * 0.5 * (1.0 - s)
		u := halfW * math.Cos(ang)
		y := springY + rise*math.Pow(math.Sin(ang), 0.85)
		return u, y
	case "horseshoe":
		// Extends below center so the arch pinches inward near the imposts.
		ang := -0.20*math.Pi + t*(1.40*math.Pi)
		r := halfW * 1.12
		u := -r * math.Cos(ang)
		if u < -halfW*1.08 {
			u = -halfW * 1.08
		}
		if u > halfW*1.08 {
			u = halfW * 1.08
		}
		yNorm := (math.Sin(ang) + math.Sin(0.20*math.Pi)) / (1.0 + math.Sin(0.20*math.Pi))
		return u, springY + rise*yNorm
	default: // round
		ang := t * math.Pi
		return -halfW * math.Cos(ang), springY + rise*math.Sin(ang)
	}
}

// mmsqAddArchBay builds a full 3D arched bay (two piers + spandrel + intrados soffit).
// When alongX is true, the bay spans X with thickness in Z; otherwise it spans Z with thickness in X.
func mmsqAddArchBay(wall, accent *mmsqSubmesh, cx, y0, cz, bayW, wallH, thick, archW, archH float64, archStyle string, alongX bool, segs int) {
	if bayW <= 0 || wallH <= 0 || thick <= 0 {
		return
	}
	if archW > bayW*0.84 {
		archW = bayW * 0.84
	}
	if archH > wallH*0.86 {
		archH = wallH * 0.86
	}
	pierW := (bayW - archW) * 0.5
	springY := y0 + archH*0.58
	if archStyle == "horseshoe" {
		springY = y0 + archH*0.46
	}
	apexY := y0 + archH
	topY := y0 + wallH

	pt := func(u, y, v float64) mmsqVec3 {
		if alongX {
			return mmsqVec3{cx + u, y, cz + v}
		}
		return mmsqVec3{cx + v, y, cz + u}
	}

	// Left and right piers up to springY.
	pierH := springY - y0
	if pierW > 1e-4 && pierH > 1e-4 {
		if alongX {
			mmsqAddBox(wall, cx-(archW+pierW)*0.5, y0, cz, pierW, pierH, thick)
			mmsqAddBox(wall, cx+(archW+pierW)*0.5, y0, cz, pierW, pierH, thick)
		} else {
			mmsqAddBox(wall, cx, y0, cz-(archW+pierW)*0.5, thick, pierH, pierW)
			mmsqAddBox(wall, cx, y0, cz+(archW+pierW)*0.5, thick, pierH, pierW)
		}
	}

	// Arch spandrel and soffit segments from springY to topY.
	archSegs := segs / 2
	if archSegs < 8 {
		archSegs = 8
	}
	ht := thick * 0.5
	halfBay := bayW * 0.5
	halfArch := archW * 0.5

	for i := 0; i < archSegs; i++ {
		t0 := float64(i) / float64(archSegs)
		t1 := float64(i+1) / float64(archSegs)
		u0, ay0 := mmsqArchCurve(t0, halfArch, springY, apexY, archStyle)
		u1, ay1 := mmsqArchCurve(t1, halfArch, springY, apexY, archStyle)

		// Map outer boundary of spandrel smoothly from -halfBay..+halfBay.
		ou0 := -halfBay + bayW*t0
		ou1 := -halfBay + bayW*t1

		// Front face (+v) and back face (-v) of spandrel.
		if alongX {
			wall.AddQuadFlat(pt(u0, ay0, ht), pt(u1, ay1, ht), pt(ou1, topY, ht), pt(ou0, topY, ht), 1, 1)
			wall.AddQuadFlat(pt(u1, ay1, -ht), pt(u0, ay0, -ht), pt(ou0, topY, -ht), pt(ou1, topY, -ht), 1, 1)
			// Top cap
			wall.AddQuadFlat(pt(ou0, topY, ht), pt(ou1, topY, ht), pt(ou1, topY, -ht), pt(ou0, topY, -ht), 1, 1)
			// Intrados soffit (underside of arch)
			wall.AddQuadFlat(pt(u0, ay0, -ht), pt(u1, ay1, -ht), pt(u1, ay1, ht), pt(u0, ay0, ht), 1, 1)
		} else {
			wall.AddQuadFlat(pt(u1, ay1, ht), pt(u0, ay0, ht), pt(ou0, topY, ht), pt(ou1, topY, ht), 1, 1)
			wall.AddQuadFlat(pt(u0, ay0, -ht), pt(u1, ay1, -ht), pt(ou1, topY, -ht), pt(ou0, topY, -ht), 1, 1)
			wall.AddQuadFlat(pt(ou1, topY, ht), pt(ou0, topY, ht), pt(ou0, topY, -ht), pt(ou1, topY, -ht), 1, 1)
			wall.AddQuadFlat(pt(u1, ay1, -ht), pt(u0, ay0, -ht), pt(u0, ay0, ht), pt(u1, ay1, ht), 1, 1)
		}

		// Alternating striped voussoir accent blocks (Moorish / Persian / Mughal trim).
		if accent != nil && (archStyle != "horseshoe" || i%2 == 0) {
			rim := math.Min(0.18, pierW*0.45)
			if rim < 0.06 {
				rim = 0.06
			}
			// Outward normal in 2D (u, y) plane.
			du := u1 - u0
			dy := ay1 - ay0
			l := math.Hypot(du, dy)
			if l > 1e-6 {
				nu, ny := -dy/l, du/l
				ru0, ry0 := u0+nu*rim, math.Min(topY-0.02, ay0+ny*rim)
				ru1, ry1 := u1+nu*rim, math.Min(topY-0.02, ay1+ny*rim)
				vt := ht + 0.04
				if alongX {
					accent.AddQuadFlat(pt(u0, ay0, vt), pt(u1, ay1, vt), pt(ru1, ry1, vt), pt(ru0, ry0, vt), 1, 1)
					accent.AddQuadFlat(pt(u1, ay1, -vt), pt(u0, ay0, -vt), pt(ru0, ry0, -vt), pt(ru1, ry1, -vt), 1, 1)
				} else {
					accent.AddQuadFlat(pt(u1, ay1, vt), pt(u0, ay0, vt), pt(ru0, ry0, vt), pt(ru1, ry1, vt), 1, 1)
					accent.AddQuadFlat(pt(u0, ay0, -vt), pt(u1, ay1, -vt), pt(ru1, ry1, -vt), pt(ru0, ry0, -vt), 1, 1)
				}
			}
		}
	}

	// Side spandrel corner fill triangles/quads connecting piers to top outer corners.
	if pierW > 1e-4 {
		uL, ayL := mmsqArchCurve(0, halfArch, springY, apexY, archStyle)
		uR, ayR := mmsqArchCurve(1, halfArch, springY, apexY, archStyle)
		if alongX {
			// Left side edge (-halfBay)
			wall.AddQuadFlat(pt(-halfBay, springY, -ht), pt(-halfBay, springY, ht), pt(-halfBay, topY, ht), pt(-halfBay, topY, -ht), thick, topY-springY)
			wall.AddTriFlat(pt(-halfBay, springY, ht), pt(uL, ayL, ht), pt(-halfBay, topY, ht), 0, 0, 1, 0, 0, 1)
			wall.AddTriFlat(pt(uL, ayL, -ht), pt(-halfBay, springY, -ht), pt(-halfBay, topY, -ht), 1, 0, 0, 0, 0, 1)
			// Right side edge (+halfBay)
			wall.AddQuadFlat(pt(halfBay, springY, ht), pt(halfBay, springY, -ht), pt(halfBay, topY, -ht), pt(halfBay, topY, ht), thick, topY-springY)
			wall.AddTriFlat(pt(uR, ayR, ht), pt(halfBay, springY, ht), pt(halfBay, topY, ht), 0, 0, 1, 0, 1, 1)
			wall.AddTriFlat(pt(halfBay, springY, -ht), pt(uR, ayR, -ht), pt(halfBay, topY, -ht), 1, 0, 0, 0, 1, 1)
		} else {
			wall.AddQuadFlat(pt(-halfBay, springY, ht), pt(-halfBay, springY, -ht), pt(-halfBay, topY, -ht), pt(-halfBay, topY, ht), thick, topY-springY)
			wall.AddTriFlat(pt(uL, ayL, ht), pt(-halfBay, springY, ht), pt(-halfBay, topY, ht), 1, 0, 0, 0, 0, 1)
			wall.AddTriFlat(pt(-halfBay, springY, -ht), pt(uL, ayL, -ht), pt(-halfBay, topY, -ht), 0, 0, 1, 0, 0, 1)
			wall.AddQuadFlat(pt(halfBay, springY, -ht), pt(halfBay, springY, ht), pt(halfBay, topY, ht), pt(halfBay, topY, -ht), thick, topY-springY)
			wall.AddTriFlat(pt(halfBay, springY, ht), pt(uR, ayR, ht), pt(halfBay, topY, ht), 1, 0, 0, 0, 1, 1)
			wall.AddTriFlat(pt(uR, ayR, -ht), pt(halfBay, springY, -ht), pt(halfBay, topY, -ht), 0, 0, 1, 0, 1, 1)
		}
	}
}

// mmsqAddCrescentFinial builds a gilded brass Islamic alem finial (pole + stacked spheres + crescent moon).
func mmsqAddCrescentFinial(m *mmsqSubmesh, cx, yBase, cz, scale, yaw float64, segs int) {
	if scale <= 1e-4 {
		return
	}
	fSegs := segs / 2
	if fSegs < 8 {
		fSegs = 8
	}
	poleH := 1.15 * scale
	poleR := 0.045 * scale
	mmsqAddCylinderOriented(m, mmsqVec3{cx, yBase, cz}, mmsqVec3{cx, yBase + poleH, cz}, poleR*1.4, poleR*0.6, fSegs, yaw, false, true, true)

	// Two stacked brass orbs along the mast.
	for _, orb := range []struct {
		yFrac float64
		r     float64
	}{
		{0.28, 0.16 * scale},
		{0.58, 0.11 * scale},
	} {
		oy := yBase + orb.yFrac*poleH
		pts := []mmsqProfilePt{
			{y: -orb.r, r: poleR * 0.9},
			{y: -orb.r * 0.65, r: orb.r * 0.80},
			{y: 0, r: orb.r},
			{y: orb.r * 0.65, r: orb.r * 0.80},
			{y: orb.r, r: poleR * 0.8},
		}
		mmsqAddLathe(m, cx, oy, cz, pts, fSegs, 0, 0, false, false)
	}

	// Curved crescent moon (hilal) at top of mast.
	cY := yBase + poleH + 0.22*scale
	cR := 0.26 * scale
	dirX, dirZ := math.Cos(yaw), math.Sin(yaw)
	arcSteps := 10
	startAng := -0.78 * math.Pi
	endAng := 0.78 * math.Pi
	for i := 0; i < arcSteps; i++ {
		t0 := float64(i) / float64(arcSteps)
		t1 := float64(i+1) / float64(arcSteps)
		a0 := startAng + (endAng-startAng)*t0
		a1 := startAng + (endAng-startAng)*t1

		// Thickest at bottom (angle 0 -> -Y), tapering to pointed horns.
		w0 := 0.055 * scale * (0.25 + 0.75*math.Cos(a0*0.62))
		w1 := 0.055 * scale * (0.25 + 0.75*math.Cos(a1*0.62))

		p0 := mmsqVec3{cx + dirX*cR*math.Sin(a0), cY - cR*math.Cos(a0), cz + dirZ*cR*math.Sin(a0)}
		p1 := mmsqVec3{cx + dirX*cR*math.Sin(a1), cY - cR*math.Cos(a1), cz + dirZ*cR*math.Sin(a1)}
		mmsqAddCylinderOriented(m, p0, p1, w0, w1, 6, 0, false, i == 0, i == arcSteps-1)
	}
}

// mmsqAddLantern adds a hanging hexagonal gilded brass lantern suspended downward from yTop.
func mmsqAddLantern(m *mmsqSubmesh, cx, yTop, cz, scale float64) {
	if scale <= 1e-4 {
		return
	}
	rodH := 0.45 * scale
	bodyH := 0.52 * scale
	mmsqAddCylinderOriented(m, mmsqVec3{cx, yTop, cz}, mmsqVec3{cx, yTop - rodH, cz}, 0.025*scale, 0.025*scale, 6, 0, false, true, false)
	pts := []mmsqProfilePt{
		{y: -rodH - bodyH*1.15, r: 0.0},
		{y: -rodH - bodyH*0.92, r: 0.14 * scale},
		{y: -rodH - bodyH*0.65, r: 0.24 * scale},
		{y: -rodH - bodyH*0.20, r: 0.28 * scale},
		{y: -rodH - bodyH*0.05, r: 0.16 * scale},
		{y: -rodH, r: 0.04 * scale},
	}
	mmsqAddLathe(m, cx, yTop, cz, pts, 6, 0, 0, false, false)
}

// mmsqAddHippedRoof builds a four-sided hipped roof centered at (cx, cz) resting on y0.
func mmsqAddHippedRoof(m *mmsqSubmesh, cx, y0, cz, sx, sz, height float64) {
	if sx <= 0 || sz <= 0 || height <= 0 {
		return
	}
	hx, hz := sx*0.5, sz*0.5
	ridgeHalf := math.Max(0, (sx-sz)*0.5)
	y1 := y0 + height

	bl := mmsqVec3{cx - hx, y0, cz + hz}
	br := mmsqVec3{cx + hx, y0, cz + hz}
	tr := mmsqVec3{cx + hx, y0, cz - hz}
	tl := mmsqVec3{cx - hx, y0, cz - hz}
	rl := mmsqVec3{cx - ridgeHalf, y1, cz}
	rr := mmsqVec3{cx + ridgeHalf, y1, cz}

	if ridgeHalf > 1e-4 {
		m.AddQuadFlat(bl, br, rr, rl, sx, height)
		m.AddQuadFlat(tr, tl, rl, rr, sx, height)
	} else {
		apex := mmsqVec3{cx, y1, cz}
		m.AddTriFlat(bl, br, apex, 0, 0, 1, 0, 0.5, 1)
		m.AddTriFlat(tr, tl, apex, 0, 0, 1, 0, 0.5, 1)
	}
	m.AddTriFlat(br, tr, rr, 0, 0, 1, 0, 0.5, 1)
	m.AddTriFlat(tl, bl, rl, 0, 0, 1, 0, 0.5, 1)
	// Underside cap so roof is closed.
	m.AddQuadFlat(tl, tr, br, bl, sx, sz)
}

// mmsqMinaretPositions computes deterministic world (x, z) positions for 0..4 minarets.
func mmsqMinaretPositions(count int, halfW, frontZ, backZ float64) [][2]float64 {
	switch count {
	case 1:
		return [][2]float64{{halfW, frontZ}}
	case 2:
		return [][2]float64{{-halfW, frontZ}, {halfW, frontZ}}
	case 3:
		return [][2]float64{{-halfW, frontZ}, {halfW, frontZ}, {0, backZ}}
	case 4:
		return [][2]float64{{-halfW, frontZ}, {halfW, frontZ}, {-halfW, backZ}, {halfW, backZ}}
	default:
		return nil
	}
}

// ============================================================================
// Preset 1: Ottoman Grand Domed Mosque
// ============================================================================

func mmsqBuildOttoman(cfg mmsqNormalizedOpts, rng *mmsqRNG, b *mmsqBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.hallHeight
	R := cfg.domeRadius
	segs := cfg.segments

	// Grounded limestone plinth.
	plinthH := 0.55
	mmsqAddBox(b.wall, 0, 0, 0, W+1.2, plinthH, D+1.2)

	// Main square limestone prayer hall.
	hallY := plinthH
	mmsqAddBox(b.wall, 0, hallY, 0, W, H, D)

	// Horizontal cornice and Iznik blue tile frieze band near top of hall.
	mmsqAddBox(b.tile, 0, hallY+H*0.82, 0, W+0.12, H*0.08, D+0.12)
	mmsqAddBox(b.wall, 0, hallY+H-0.35, 0, W+0.45, 0.38, D+0.45)

	// Recessed arched windows along side and rear facades.
	winCount := 3
	if W >= 14 {
		winCount = 4
	}
	for i := 0; i < winCount; i++ {
		frac := (float64(i) + 0.5) / float64(winCount)
		wx := -W*0.42 + W*0.84*frac
		// Upper & lower window trim frames on +Z, -Z, +X, -X.
		for _, yFrac := range []float64{0.28, 0.62} {
			wy := hallY + H*yFrac
			mmsqAddBox(b.trim, wx, wy, -D*0.5-0.06, 0.85, 1.35, 0.14)
			mmsqAddBox(b.tile, wx, wy+0.12, -D*0.5-0.09, 0.62, 1.05, 0.08)
		}
		wz := -D*0.42 + D*0.84*frac
		for _, side := range []float64{-1, 1} {
			for _, yFrac := range []float64{0.28, 0.62} {
				wy := hallY + H*yFrac
				mmsqAddBox(b.trim, side*(W*0.5+0.06), wy, wz, 0.14, 1.35, 0.85)
				mmsqAddBox(b.tile, side*(W*0.5+0.09), wy+0.12, wz, 0.08, 1.05, 0.62)
			}
		}
	}

	// Octagonal transition drum & windowed circular dome drum.
	roofY := hallY + H
	drumH := math.Max(1.6, R*0.42)
	mmsqAddLathe(b.wall, 0, roofY, 0, []mmsqProfilePt{
		{y: 0, r: R * 1.18},
		{y: drumH * 0.45, r: R * 1.15},
		{y: drumH * 0.50, r: R * 1.04},
		{y: drumH, r: R * 1.02},
	}, segs, 0, 0, false, true)

	// Drum buttress ribs & tiled window niches around central dome drum.
	drumWindows := 12
	if segs < 12 {
		drumWindows = 8
	}
	for i := 0; i < drumWindows; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(drumWindows)
		px := (R * 1.05) * math.Cos(ang)
		pz := (R * 1.05) * math.Sin(ang)
		mmsqAddCylinderOriented(b.trim,
			mmsqVec3{px, roofY + drumH*0.48, pz},
			mmsqVec3{px, roofY + drumH*0.96, pz},
			0.14, 0.12, 6, ang, true, true, true)
	}

	// Central lead/slate hemisphere dome.
	domeBaseY := roofY + drumH
	domeH := R * 0.96
	domePts := make([]mmsqProfilePt, 0, 14)
	for i := 0; i <= 12; i++ {
		phi := 0.5 * math.Pi * float64(i) / 12.0
		domePts = append(domePts, mmsqProfilePt{
			y: domeH * math.Sin(phi),
			r: R * math.Cos(phi),
		})
	}
	mmsqAddLathe(b.dome, 0, domeBaseY, 0, domePts, segs, 0, 0, false, false)

	// Gilded brass crescent finial atop central dome.
	finialYaw := rng.Float64() * math.Pi
	mmsqAddCrescentFinial(b.gold, 0, domeBaseY+domeH-0.05, 0, math.Max(0.85, R*0.26), finialYaw, segs)

	// Cascading flanking semi-domes on +Z and -Z (and +X, -X for grand symmetry).
	semiR := R * 0.68
	semiH := semiR * 0.92
	semiY := roofY + drumH*0.18
	for _, sd := range []struct {
		cx, cz, startAng float64
	}{
		{0, R * 0.72, 0},
		{0, -R * 0.72, math.Pi},
		{R * 0.72, 0, -0.5 * math.Pi},
		{-R * 0.72, 0, 0.5 * math.Pi},
	} {
		mmsqAddSemiDome(b.dome, sd.cx, semiY, sd.cz, semiR, semiH, sd.startAng, math.Pi, segs)
	}

	// Four smaller corner domelets on the prayer hall roof.
	cornerDomeR := math.Min(R*0.34, math.Min(W, D)*0.14)
	cornerDomeH := cornerDomeR * 0.92
	cOffX := W*0.5 - cornerDomeR - 0.6
	cOffZ := D*0.5 - cornerDomeR - 0.6
	if cOffX > R*0.55 && cOffZ > R*0.55 {
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				cx, cz := sx*cOffX, sz*cOffZ
				mmsqAddLathe(b.wall, cx, roofY, cz, []mmsqProfilePt{
					{y: 0, r: cornerDomeR * 1.06},
					{y: 0.45, r: cornerDomeR * 1.02},
				}, segs/2, 0, 0, false, true)
				smallPts := make([]mmsqProfilePt, 0, 9)
				for i := 0; i <= 8; i++ {
					phi := 0.5 * math.Pi * float64(i) / 8.0
					smallPts = append(smallPts, mmsqProfilePt{y: cornerDomeH * math.Sin(phi), r: cornerDomeR * math.Cos(phi)})
				}
				mmsqAddLathe(b.dome, cx, roofY+0.45, cz, smallPts, segs/2, 0, 0, false, false)
				mmsqAddCrescentFinial(b.gold, cx, roofY+0.45+cornerDomeH-0.03, cz, 0.42, rng.Float64()*math.Pi, segs)
			}
		}
	}

	// Front arched courtyard arcade (sahn portico) on +Z.
	arcadeD := math.Max(3.6, D*0.32)
	arcadeH := math.Min(H*0.58, 5.0)
	arcadeZ := D*0.5 + arcadeD
	// Courtyard floor slab grounded at Y=0.
	mmsqAddBox(b.wall, 0, 0, D*0.5+arcadeD*0.5, W+0.8, plinthH*0.7, arcadeD+0.8)
	// Front arcade bays (5 arched openings across W).
	bays := 5
	bayW := W / float64(bays)
	for i := 0; i < bays; i++ {
		bx := -W*0.5 + bayW*(float64(i)+0.5)
		mmsqAddArchBay(b.wall, b.tile, bx, plinthH*0.7, arcadeZ, bayW, arcadeH, 0.55, bayW*0.72, arcadeH*0.78, "pointed", true, segs)
		// Small lead dome over each portico bay.
		bayDomeR := math.Min(bayW*0.42, arcadeD*0.32)
		bayDomePts := make([]mmsqProfilePt, 0, 7)
		for k := 0; k <= 6; k++ {
			phi := 0.5 * math.Pi * float64(k) / 6.0
			bayDomePts = append(bayDomePts, mmsqProfilePt{y: bayDomeR * 0.85 * math.Sin(phi), r: bayDomeR * math.Cos(phi)})
		}
		mmsqAddLathe(b.dome, bx, plinthH*0.7+arcadeH, arcadeZ-arcadeD*0.32, bayDomePts, segs/2, 0, 0, false, false)
		// Hanging gilded lantern in each bay.
		if i == 0 || i == bays/2 || i == bays-1 {
			mmsqAddLantern(b.gold, bx, plinthH*0.7+arcadeH*0.74, arcadeZ-0.05, 0.42+rng.Float64()*0.06)
		}
	}
	// Side arcade return walls connecting portico to hall.
	for _, sx := range []float64{-1, 1} {
		mmsqAddArchBay(b.wall, b.tile, sx*(W*0.5-0.28), plinthH*0.7, D*0.5+arcadeD*0.5, arcadeD, arcadeH, 0.55, arcadeD*0.66, arcadeH*0.78, "pointed", false, segs)
	}
	// Portico roof cornice slab.
	mmsqAddBox(b.wall, 0, plinthH*0.7+arcadeH-0.22, D*0.5+arcadeD*0.5, W+0.3, 0.25, arcadeD+0.3)

	// Carved entrance portal on +Z wall of prayer hall.
	mmsqAddBox(b.trim, 0, hallY, D*0.5+0.12, 2.4, arcadeH*0.72, 0.26)
	mmsqAddBox(b.tile, 0, hallY+arcadeH*0.72, D*0.5+0.14, 2.8, 0.55, 0.28)

	// Slender Ottoman pencil minarets with twin balconies (sherefe) & conical lead spires.
	minPositions := mmsqMinaretPositions(cfg.minarets, W*0.5+0.95, D*0.5+0.45, -D*0.5-0.45)
	for _, pos := range minPositions {
		mmsqAddOttomanMinaret(b, pos[0], pos[1], cfg.minaretHeight, segs, rng)
	}
}

func mmsqAddOttomanMinaret(b *mmsqBuckets, cx, cz, height float64, segs int, rng *mmsqRNG) {
	mSegs := segs
	if mSegs > 20 {
		mSegs = 20
	}
	baseR := math.Max(0.75, math.Min(1.25, height*0.052))
	shaftR := baseR * 0.64

	// Square stone plinth base grounded at Y=0.
	plinthH := height * 0.16
	mmsqAddBox(b.wall, cx, 0, cz, baseR*2.05, plinthH, baseR*2.05)

	// Tapered chamfered transition + tall fluted pencil shaft + twin sherefe balconies.
	balc1Y := height * 0.52
	balc2Y := height * 0.72
	spireBaseY := height * 0.80

	shaftPts := []mmsqProfilePt{
		{y: plinthH, r: baseR * 1.02},
		{y: plinthH + height*0.06, r: shaftR * 1.05},
		{y: balc1Y - 0.55, r: shaftR * 0.96, fluted: true},
		// First balcony corbel and parapet.
		{y: balc1Y - 0.15, r: shaftR * 1.42},
		{y: balc1Y + 0.38, r: shaftR * 1.44},
		{y: balc1Y + 0.42, r: shaftR * 0.92},
		{y: balc2Y - 0.50, r: shaftR * 0.86, fluted: true},
		// Second balcony corbel and parapet.
		{y: balc2Y - 0.12, r: shaftR * 1.32},
		{y: balc2Y + 0.34, r: shaftR * 1.34},
		{y: balc2Y + 0.38, r: shaftR * 0.80},
		{y: spireBaseY, r: shaftR * 0.76},
	}
	mmsqAddLathe(b.wall, cx, 0, cz, shaftPts, mSegs, 12, shaftR*0.04, false, true)

	// Carved balcony balustrade rings.
	mmsqAddLathe(b.trim, cx, balc1Y-0.16, cz, []mmsqProfilePt{
		{y: 0, r: shaftR * 1.46},
		{y: 0.14, r: shaftR * 1.48},
	}, mSegs, 0, 0, true, true)
	mmsqAddLathe(b.trim, cx, balc2Y-0.13, cz, []mmsqProfilePt{
		{y: 0, r: shaftR * 1.36},
		{y: 0.12, r: shaftR * 1.38},
	}, mSegs, 0, 0, true, true)

	// Tall slender conical lead spire.
	spireH := height - spireBaseY
	mmsqAddLathe(b.dome, cx, spireBaseY, cz, []mmsqProfilePt{
		{y: 0, r: shaftR * 0.82},
		{y: spireH * 0.12, r: shaftR * 0.72},
		{y: spireH, r: 0.02},
	}, mSegs, 0, 0, true, false)

	// Gilded brass finial atop spire.
	mmsqAddCrescentFinial(b.gold, cx, height-0.02, cz, math.Max(0.45, baseR*0.52), rng.Float64()*math.Pi, mSegs)
}

// ============================================================================
// Preset 2: Persian Turquoise-Tile Iwan Mosque
// ============================================================================

func mmsqBuildPersian(cfg mmsqNormalizedOpts, rng *mmsqRNG, b *mmsqBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.hallHeight
	R := cfg.domeRadius
	segs := cfg.segments

	// Grounded sandstone/brick sanctuary base.
	plinthH := 0.45
	mmsqAddBox(b.wall, 0, 0, 0, W+0.8, plinthH, D+0.8)
	hallY := plinthH
	mmsqAddBox(b.wall, 0, hallY, 0, W, H, D)

	// Cobalt & turquoise glazed tile dado and upper calligraphy frieze around sanctuary.
	mmsqAddBox(b.tile, 0, hallY+0.1, 0, W+0.08, H*0.16, D+0.08)
	mmsqAddBox(b.tile, 0, hallY+H*0.84, 0, W+0.10, H*0.12, D+0.10)

	// Tall tiled cylindrical drum beneath the bulbous dome.
	roofY := hallY + H
	drumH := math.Max(2.2, R*0.62)
	mmsqAddLathe(b.tile, 0, roofY, 0, []mmsqProfilePt{
		{y: 0, r: R * 0.94},
		{y: drumH * 0.85, r: R * 0.92},
		{y: drumH, r: R * 0.96},
	}, segs, 0, 0, false, true)
	// Decorative gilded calligraphy collar around drum.
	mmsqAddLathe(b.gold, 0, roofY+drumH*0.68, 0, []mmsqProfilePt{
		{y: 0, r: R * 0.95},
		{y: 0.24, r: R * 0.95},
	}, segs, 0, 0, true, true)

	// Ornate turquoise-tiled bulbous Persian dome (slightly bulging above drum, tapering to pointed ogee apex).
	domeBaseY := roofY + drumH
	domeH := R * 1.48
	bulbPts := make([]mmsqProfilePt, 0, 17)
	for i := 0; i <= 16; i++ {
		t := float64(i) / 16.0
		// Bulge out to 1.12*R at t=0.28, then curve smoothly to pointed apex.
		var rad float64
		if t < 0.28 {
			u := t / 0.28
			rad = R * (0.94 + 0.18*math.Sin(u*math.Pi*0.5))
		} else {
			u := (t - 0.28) / 0.72
			rad = R * 1.12 * math.Pow(math.Cos(u*math.Pi*0.5), 1.18)
		}
		bulbPts = append(bulbPts, mmsqProfilePt{y: domeH * t, r: rad})
	}
	mmsqAddLathe(b.dome, 0, domeBaseY, 0, bulbPts, segs, 0, 0, false, false)
	mmsqAddCrescentFinial(b.gold, 0, domeBaseY+domeH-0.05, 0, math.Max(0.9, R*0.28), rng.Float64()*math.Pi, segs)

	// Monumental pointed-arch iwan portal facade (pishtaq) rising above hall on +Z.
	iwanW := math.Min(W*0.68, 10.5)
	iwanH := H * 1.38
	iwanThick := 2.4
	iwanZ := D*0.5 + iwanThick*0.45
	// Main pointed-arch iwan frame.
	mmsqAddArchBay(b.wall, b.tile, 0, hallY, iwanZ, iwanW, iwanH, iwanThick, iwanW*0.64, iwanH*0.78, "pointed", true, segs)
	// Outer glazed tile pishtaq border frame.
	mmsqAddBox(b.tile, 0, hallY+iwanH-0.45, iwanZ+iwanThick*0.5+0.05, iwanW+0.3, 0.50, 0.14)
	for _, sx := range []float64{-1, 1} {
		mmsqAddBox(b.tile, sx*(iwanW*0.5+0.12), hallY, iwanZ+iwanThick*0.5+0.05, 0.34, iwanH, 0.14)
	}
	// Carved timber sanctuary doors inside the iwan recess.
	mmsqAddBox(b.trim, 0, hallY, D*0.5+0.15, iwanW*0.36, H*0.48, 0.24)
	// Hanging lantern inside iwan vault.
	mmsqAddLantern(b.gold, 0, hallY+iwanH*0.74, iwanZ+0.1, 0.58+rng.Float64()*0.08)

	// Courtyard (sahn) in front of the iwan with octagonal ablution fountain (howz) & side walls.
	courtD := math.Max(7.0, D*0.55)
	courtZ0 := D * 0.5
	mmsqAddBox(b.wall, 0, 0, courtZ0+courtD*0.5, W+0.6, plinthH*0.65, courtD+0.6)

	// Side courtyard arcades.
	sideH := H * 0.55
	sideBays := 3
	sideBayW := courtD / float64(sideBays)
	for _, sx := range []float64{-1, 1} {
		for i := 0; i < sideBays; i++ {
			bz := courtZ0 + sideBayW*(float64(i)+0.5)
			mmsqAddArchBay(b.wall, b.tile, sx*(W*0.5-0.35), plinthH*0.65, bz, sideBayW, sideH, 0.65, sideBayW*0.68, sideH*0.76, "pointed", false, segs)
		}
	}

	// Octagonal turquoise-tiled ablution fountain centered in courtyard.
	fZ := courtZ0 + courtD*0.56
	fR := math.Min(2.1, math.Min(W, courtD)*0.22)
	fY := plinthH * 0.65
	mmsqAddLathe(b.wall, 0, fY, fZ, []mmsqProfilePt{
		{y: 0, r: fR * 1.14},
		{y: 0.68, r: fR * 1.14},
		{y: 0.72, r: fR * 1.02},
	}, 8, 0, 0, false, true)
	// Turquoise water surface & central brass spout.
	mmsqAddLathe(b.dome, 0, fY+0.55, fZ, []mmsqProfilePt{
		{y: 0, r: fR * 0.96},
		{y: 0.06, r: fR * 0.96},
	}, 8, 0, 0, false, true)
	mmsqAddLathe(b.gold, 0, fY+0.58, fZ, []mmsqProfilePt{
		{y: 0, r: 0.22},
		{y: 0.55, r: 0.14},
		{y: 0.75, r: 0.32},
		{y: 0.85, r: 0.10},
		{y: 1.05, r: 0.04},
	}, 8, 0, 0, false, true)

	// Twin (or configured) turquoise-tiled Persian minarets flanking the iwan portal.
	minPositions := mmsqMinaretPositions(cfg.minarets, iwanW*0.5+0.85, iwanZ, -D*0.5-0.55)
	for _, pos := range minPositions {
		mmsqAddPersianMinaret(b, pos[0], pos[1], cfg.minaretHeight, segs, rng)
	}
}

func mmsqAddPersianMinaret(b *mmsqBuckets, cx, cz, height float64, segs int, rng *mmsqRNG) {
	mSegs := segs
	if mSegs > 20 {
		mSegs = 20
	}
	rBase := math.Max(0.82, math.Min(1.35, height*0.058))
	rTop := rBase * 0.74
	crownY := height * 0.78

	// Octagonal base + cylindrical tiled shaft.
	mmsqAddLathe(b.wall, cx, 0, cz, []mmsqProfilePt{
		{y: 0, r: rBase * 1.24},
		{y: height * 0.14, r: rBase * 1.16},
	}, 8, 0, 0, true, true)
	mmsqAddLathe(b.tile, cx, height*0.14, cz, []mmsqProfilePt{
		{y: 0, r: rBase},
		{y: crownY - height*0.14, r: rTop},
	}, mSegs, 0, 0, false, true)

	// Corbeled muqarnas-style gallery balcony.
	mmsqAddLathe(b.dome, cx, crownY, cz, []mmsqProfilePt{
		{y: 0, r: rTop * 0.98},
		{y: 0.45, r: rTop * 1.38},
		{y: 1.05, r: rTop * 1.40},
		{y: 1.12, r: rTop * 0.78},
	}, mSegs, 0, 0, false, true)

	// Open lantern pavilion columns & small turquoise bulbous cap.
	pavY := crownY + 1.10
	pavH := math.Max(1.4, height*0.10)
	for i := 0; i < 6; i++ {
		ang := 2.0 * math.Pi * float64(i) / 6.0
		px := cx + rTop*0.62*math.Cos(ang)
		pz := cz + rTop*0.62*math.Sin(ang)
		mmsqAddCylinderOriented(b.trim, mmsqVec3{px, pavY, pz}, mmsqVec3{px, pavY + pavH, pz}, 0.08, 0.08, 6, ang, false, true, true)
	}
	capY := pavY + pavH
	capH := math.Max(1.0, height-capY)
	mmsqAddLathe(b.dome, cx, capY, cz, []mmsqProfilePt{
		{y: 0, r: rTop * 0.80},
		{y: capH * 0.35, r: rTop * 0.86},
		{y: capH * 0.75, r: rTop * 0.44},
		{y: capH, r: 0.0},
	}, mSegs, 0, 0, true, false)

	mmsqAddCrescentFinial(b.gold, cx, capY+capH-0.04, cz, math.Max(0.45, rBase*0.48), rng.Float64()*math.Pi, mSegs)
}

// ============================================================================
// Preset 3: Moorish Horseshoe-Arch Courtyard Mosque
// ============================================================================

func mmsqBuildMoorish(cfg mmsqNormalizedOpts, rng *mmsqRNG, b *mmsqBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.hallHeight
	segs := cfg.segments

	// Grounded ochre sandstone base.
	plinthH := 0.42
	mmsqAddBox(b.wall, 0, 0, 0, W+0.8, plinthH, D+0.8)
	hallY := plinthH

	// Prayer hall main block with crenellated parapet.
	mmsqAddBox(b.wall, 0, hallY, 0, W, H, D)
	// Stepped merlons along top parapet.
	merlonStep := 1.4
	for x := -W * 0.46; x <= W*0.46+1e-6; x += merlonStep {
		for _, sz := range []float64{-1, 1} {
			mmsqAddBox(b.wall, x, hallY+H, sz*(D*0.5-0.18), 0.55, 0.52, 0.32)
		}
	}

	// Terracotta hipped roof over prayer hall.
	roofH := math.Max(2.6, cfg.domeRadius*0.72)
	mmsqAddHippedRoof(b.dome, 0, hallY+H, 0, W+0.6, D+0.6, roofH)
	// Small gilded brass finial at roof ridge center.
	mmsqAddCrescentFinial(b.gold, 0, hallY+H+roofH-0.02, 0, 0.72, rng.Float64()*math.Pi, segs)

	// Alternating striped horseshoe-arch colonnade along front (+Z) and courtyard.
	colD := math.Max(5.5, D*0.44)
	colH := H * 0.76
	mmsqAddBox(b.wall, 0, 0, D*0.5+colD*0.5, W+0.6, plinthH*0.7, colD+0.6)

	bays := 5
	if W < 12 {
		bays = 3
	}
	bayW := W / float64(bays)
	colBaseY := plinthH * 0.7

	// Front horseshoe-arch gallery on +Z edge of courtyard.
	frontZ := D*0.5 + colD
	for i := 0; i < bays; i++ {
		bx := -W*0.5 + bayW*(float64(i)+0.5)
		mmsqAddArchBay(b.wall, b.tile, bx, colBaseY, frontZ, bayW, colH, 0.62, bayW*0.74, colH*0.78, "horseshoe", true, segs)
		// Slender marble/timber colonnette shafts under imposts.
		for _, sx := range []float64{-1, 1} {
			px := bx + sx*(bayW*0.40)
			mmsqAddCylinderOriented(b.trim, mmsqVec3{px, colBaseY, frontZ + 0.34}, mmsqVec3{px, colBaseY + colH*0.44, frontZ + 0.34}, 0.14, 0.12, 10, 0, false, true, true)
		}
		if i == bays/2 {
			mmsqAddLantern(b.gold, bx, colBaseY+colH*0.76, frontZ, 0.52+rng.Float64()*0.06)
		}
	}

	// Inner row of horseshoe arches directly fronting the prayer hall.
	for i := 0; i < bays; i++ {
		bx := -W*0.5 + bayW*(float64(i)+0.5)
		mmsqAddArchBay(b.wall, b.tile, bx, hallY, D*0.5+0.45, bayW, colH, 0.52, bayW*0.72, colH*0.76, "horseshoe", true, segs)
	}
	// Side horseshoe-arch colonnades.
	sideBays := 2
	sideBayW := colD / float64(sideBays)
	for _, sx := range []float64{-1, 1} {
		for i := 0; i < sideBays; i++ {
			bz := D*0.5 + sideBayW*(float64(i)+0.5)
			mmsqAddArchBay(b.wall, b.tile, sx*(W*0.5-0.30), colBaseY, bz, sideBayW, colH, 0.60, sideBayW*0.70, colH*0.76, "horseshoe", false, segs)
		}
	}
	// Terracotta lean-to roof bands over courtyard colonnade perimeter.
	mmsqAddBox(b.dome, 0, colBaseY+colH, frontZ-0.35, W+0.4, 0.32, 1.3)
	for _, sx := range []float64{-1, 1} {
		mmsqAddBox(b.dome, sx*(W*0.5-0.45), colBaseY+colH, D*0.5+colD*0.5, 1.3, 0.32, colD+0.4)
	}

	// Carved cedar double doors on prayer hall +Z facade.
	mmsqAddBox(b.trim, 0, hallY, D*0.5+0.08, bayW*0.62, colH*0.64, 0.22)

	// Square tiered Moorish minaret tower(s) (Koutoubia / Giralda style).
	minPositions := mmsqMinaretPositions(cfg.minarets, W*0.5+1.35, D*0.5+1.2, -D*0.5-1.2)
	for _, pos := range minPositions {
		mmsqAddMoorishTower(b, pos[0], pos[1], cfg.minaretHeight, segs, rng)
	}
}

func mmsqAddMoorishTower(b *mmsqBuckets, cx, cz, height float64, segs int, rng *mmsqRNG) {
	baseW := math.Max(2.2, math.Min(3.8, height*0.16))
	tier1H := height * 0.72
	tier2H := height * 0.18
	capH := height - tier1H - tier2H

	// Main square sandstone shaft grounded at Y=0.
	mmsqAddBox(b.wall, cx, 0, cz, baseW, tier1H, baseW)
	// Decorative tile bands and blind horseshoe-arch trim panels on each face.
	mmsqAddBox(b.tile, cx, tier1H*0.86, cz, baseW+0.12, tier1H*0.07, baseW+0.12)
	mmsqAddBox(b.wall, cx, tier1H-0.25, cz, baseW+0.36, 0.30, baseW+0.36)

	for _, side := range []float64{-1, 1} {
		mmsqAddBox(b.trim, cx, tier1H*0.42, cz+side*(baseW*0.5+0.04), baseW*0.36, tier1H*0.24, 0.10)
		mmsqAddBox(b.trim, cx+side*(baseW*0.5+0.04), tier1H*0.42, cz, 0.10, tier1H*0.24, baseW*0.36)
	}

	// Upper smaller lantern tier.
	tier2W := baseW * 0.62
	mmsqAddBox(b.wall, cx, tier1H, cz, tier2W, tier2H, tier2W)
	mmsqAddBox(b.tile, cx, tier1H+tier2H*0.72, cz, tier2W+0.10, tier2H*0.18, tier2W+0.10)

	// Fluted terracotta/copper cupola cap.
	cupPts := make([]mmsqProfilePt, 0, 9)
	for i := 0; i <= 8; i++ {
		phi := 0.5 * math.Pi * float64(i) / 8.0
		cupPts = append(cupPts, mmsqProfilePt{y: capH * math.Sin(phi), r: tier2W * 0.48 * math.Cos(phi)})
	}
	mmsqAddLathe(b.dome, cx, tier1H+tier2H, cz, cupPts, segs/2, 0, 0, true, false)

	// Gilded brass stacked spheres & crescent finial (jamur).
	mmsqAddCrescentFinial(b.gold, cx, height-0.05, cz, math.Max(0.55, baseW*0.24), rng.Float64()*math.Pi, segs)
}

// ============================================================================
// Preset 4: Mughal Marble Onion-Dome Pavilion Mosque
// ============================================================================

func mmsqBuildMughal(cfg mmsqNormalizedOpts, rng *mmsqRNG, b *mmsqBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.hallHeight
	R := cfg.domeRadius
	segs := cfg.segments

	// Raised white marble plinth with front grand ceremonial stairs.
	plinthH := 1.45
	plinthW := W + 4.4
	plinthD := D + 4.4
	mmsqAddBox(b.wall, 0, 0, 0, plinthW, plinthH, plinthD)
	// Red sandstone plinth inlay trim band.
	mmsqAddBox(b.tile, 0, plinthH*0.45, 0, plinthW+0.08, 0.28, plinthD+0.08)

	// Front entry steps grounded at Y=0.
	steps := 5
	stepW := math.Min(W*0.42, 6.0)
	stepD := 2.4
	for i := 0; i < steps; i++ {
		sh := plinthH * float64(steps-i) / float64(steps)
		sd := stepD / float64(steps)
		sz := plinthD*0.5 + sd*(float64(i)+0.5)
		mmsqAddBox(b.wall, 0, 0, sz, stepW, sh, sd+0.02)
	}

	// Main white marble prayer hall.
	hallY := plinthH
	mmsqAddBox(b.wall, 0, hallY, 0, W, H, D)
	// Carved marble parapet & inlay frieze.
	mmsqAddBox(b.tile, 0, hallY+H*0.86, 0, W+0.10, H*0.07, D+0.10)
	mmsqAddBox(b.trim, 0, hallY+H, 0, W+0.35, 0.35, D+0.35)

	// Grand arched pishtaq entry portal on +Z rising above the roofline.
	pishW := math.Min(W*0.48, 7.6)
	pishH := H * 1.28
	pishThick := 1.85
	pishZ := D*0.5 + pishThick*0.42
	mmsqAddArchBay(b.wall, b.tile, 0, hallY, pishZ, pishW, pishH, pishThick, pishW*0.66, pishH*0.76, "pointed", true, segs)
	// Pishtaq flanking slender guldasta pinnacles.
	for _, sx := range []float64{-1, 1} {
		px := sx * (pishW * 0.5)
		mmsqAddCylinderOriented(b.wall, mmsqVec3{px, hallY, pishZ + pishThick*0.48}, mmsqVec3{px, hallY + pishH + 1.2, pishZ + pishThick*0.48}, 0.24, 0.18, 8, 0, false, true, true)
		mmsqAddCrescentFinial(b.gold, px, hallY+pishH+1.18, pishZ+pishThick*0.48, 0.34, rng.Float64()*math.Pi, segs)
	}
	// Carved double entrance doors & hanging lantern.
	mmsqAddBox(b.trim, 0, hallY, D*0.5+0.12, pishW*0.36, H*0.46, 0.24)
	mmsqAddLantern(b.gold, 0, hallY+pishH*0.72, pishZ+0.1, 0.54+rng.Float64()*0.06)

	// Tall fluted white marble central onion dome on high drum.
	roofY := hallY + H + 0.35
	mmsqAddMughalOnionDome(b, 0, roofY, 0, R, R*1.58, segs, 16, rng)

	// Flanking smaller onion domes on +/-X when hall is wide enough.
	sideR := R * 0.54
	sideOffX := W * 0.32
	if sideOffX > R*0.95+sideR*0.6 {
		for _, sx := range []float64{-1, 1} {
			mmsqAddMughalOnionDome(b, sx*sideOffX, roofY, 0, sideR, sideR*1.48, segs/2, 12, rng)
		}
	}

	// Four corner chhatri pavilions (octagonal colonnaded kiosks with mini onion domes).
	chR := math.Min(1.55, math.Min(W, D)*0.11)
	chH := math.Max(2.2, H*0.30)
	cX := W*0.5 - chR - 0.35
	cZ := D*0.5 - chR - 0.35
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mmsqAddChhatri(b, sx*cX, roofY, sz*cZ, chR, chH, segs/2, rng)
		}
	}

	// Slender corner Mughal minarets on the marble plinth corners.
	minPositions := mmsqMinaretPositions(cfg.minarets, plinthW*0.5-1.15, plinthD*0.5-1.15, -plinthD*0.5+1.15)
	for _, pos := range minPositions {
		mmsqAddMughalMinaret(b, pos[0], plinthH, pos[1], cfg.minaretHeight-plinthH, segs, rng)
	}
}

func mmsqAddMughalOnionDome(b *mmsqBuckets, cx, yBase, cz, radius, height float64, segs, flutes int, rng *mmsqRNG) {
	drumH := radius * 0.44
	mmsqAddLathe(b.wall, cx, yBase, cz, []mmsqProfilePt{
		{y: 0, r: radius * 0.90},
		{y: drumH, r: radius * 0.86},
	}, segs, 0, 0, false, true)
	mmsqAddLathe(b.tile, cx, yBase+drumH*0.72, cz, []mmsqProfilePt{
		{y: 0, r: radius * 0.89},
		{y: drumH * 0.20, r: radius * 0.89},
	}, segs, 0, 0, true, true)

	domeY := yBase + drumH
	pts := make([]mmsqProfilePt, 0, 17)
	for i := 0; i <= 16; i++ {
		t := float64(i) / 16.0
		var rad float64
		if t < 0.32 {
			u := t / 0.32
			rad = radius * (0.86 + 0.24*math.Sin(u*math.Pi*0.5))
		} else {
			u := (t - 0.32) / 0.68
			rad = radius * 1.10 * math.Pow(1.0-u, 0.85) * math.Cos(u*math.Pi*0.42)
		}
		pts = append(pts, mmsqProfilePt{y: height * t, r: rad, fluted: t > 0.08 && t < 0.88})
	}
	mmsqAddLathe(b.dome, cx, domeY, cz, pts, segs, flutes, radius*0.028, false, false)
	mmsqAddCrescentFinial(b.gold, cx, domeY+height-0.04, cz, math.Max(0.55, radius*0.26), rng.Float64()*math.Pi, segs)
}

func mmsqAddChhatri(b *mmsqBuckets, cx, yBase, cz, radius, colH float64, segs int, rng *mmsqRNG) {
	if segs < 8 {
		segs = 8
	}
	// Octagonal base & eaves ring.
	mmsqAddLathe(b.wall, cx, yBase, cz, []mmsqProfilePt{
		{y: 0, r: radius * 1.05},
		{y: 0.22, r: radius * 1.02},
	}, 8, 0, 0, true, true)

	for i := 0; i < 8; i++ {
		ang := 2.0 * math.Pi * float64(i) / 8.0
		px := cx + radius*0.82*math.Cos(ang)
		pz := cz + radius*0.82*math.Sin(ang)
		mmsqAddCylinderOriented(b.trim, mmsqVec3{px, yBase + 0.20, pz}, mmsqVec3{px, yBase + colH, pz}, 0.10, 0.09, 6, ang, false, true, true)
	}

	// Projecting chhajja eaves + small onion dome.
	eaveY := yBase + colH
	mmsqAddLathe(b.wall, cx, eaveY, cz, []mmsqProfilePt{
		{y: 0, r: radius * 1.22},
		{y: 0.24, r: radius * 0.94},
	}, 8, 0, 0, true, true)

	domeH := radius * 1.35
	pts := make([]mmsqProfilePt, 0, 11)
	for i := 0; i <= 10; i++ {
		t := float64(i) / 10.0
		var rad float64
		if t < 0.30 {
			rad = radius * (0.82 + 0.20*math.Sin((t/0.30)*math.Pi*0.5))
		} else {
			u := (t - 0.30) / 0.70
			rad = radius * 1.02 * math.Pow(1.0-u, 0.90)
		}
		pts = append(pts, mmsqProfilePt{y: domeH * t, r: rad})
	}
	mmsqAddLathe(b.dome, cx, eaveY+0.24, cz, pts, segs, 0, 0, false, false)
	mmsqAddCrescentFinial(b.gold, cx, eaveY+0.24+domeH-0.02, cz, 0.36, rng.Float64()*math.Pi, segs)
}

func mmsqAddMughalMinaret(b *mmsqBuckets, cx, yBase, cz, height float64, segs int, rng *mmsqRNG) {
	if height < 4.0 {
		height = 4.0
	}
	mSegs := segs
	if mSegs > 20 {
		mSegs = 20
	}
	rBase := math.Max(0.85, math.Min(1.30, height*0.062))
	rTop := rBase * 0.62
	balc1 := height * 0.36
	balc2 := height * 0.64
	topDeck := height * 0.84

	pts := []mmsqProfilePt{
		{y: 0, r: rBase * 1.15},
		{y: height * 0.08, r: rBase},
		{y: balc1 - 0.18, r: rBase * 0.88},
		{y: balc1, r: rBase * 1.18},
		{y: balc1 + 0.28, r: rBase * 1.18},
		{y: balc1 + 0.32, r: rBase * 0.84},
		{y: balc2 - 0.16, r: rBase * 0.74},
		{y: balc2, r: rBase * 1.04},
		{y: balc2 + 0.26, r: rBase * 1.04},
		{y: balc2 + 0.30, r: rBase * 0.70},
		{y: topDeck, r: rTop},
	}
	mmsqAddLathe(b.wall, cx, yBase, cz, pts, mSegs, 0, 0, true, true)
	// Red inlay horizontal trim rings at balconies.
	for _, by := range []float64{balc1, balc2} {
		mmsqAddLathe(b.tile, cx, yBase+by, cz, []mmsqProfilePt{
			{y: 0, r: rBase * 1.20},
			{y: 0.14, r: rBase * 1.20},
		}, mSegs, 0, 0, true, true)
	}
	// Open chhatri kiosk topping the minaret.
	mmsqAddChhatri(b, cx, yBase+topDeck, cz, rTop*1.12, height*0.11, mSegs/2, rng)
}

// ============================================================================
// Preset 5: Sahel Desert Adobe Mud-Brick Mosque
// ============================================================================

func mmsqBuildSahel(cfg mmsqNormalizedOpts, rng *mmsqRNG, b *mmsqBuckets) {
	W, D, H := cfg.width, cfg.depth, cfg.hallHeight
	segs := cfg.segments

	// Broad stepped earthen adobe platform grounded at Y=0.
	plinthH := 0.85
	mmsqAddTaperedBox(b.wall, 0, 0, 0, W+2.8, D+2.8, W+2.2, D+2.2, plinthH)

	// Battered (inward-tapered) mud-brick prayer hall.
	hallY := plinthH
	mmsqAddTaperedBox(b.wall, 0, hallY, 0, W, D, W*0.93, D*0.93, H)

	// Decorative recessed adobe plaster relief band around upper wall.
	mmsqAddTaperedBox(b.tile, 0, hallY+H*0.80, 0, W*0.96, D*0.96, W*0.95, D*0.95, H*0.09)

	// Buttressed pilasters along all four facades with conical pinnacle caps.
	buttressCountX := int(math.Max(4, math.Round(W/2.6)))
	for i := 0; i < buttressCountX; i++ {
		frac := (float64(i) + 0.5) / float64(buttressCountX)
		bx := -W*0.45 + W*0.90*frac
		for _, sz := range []float64{-1, 1} {
			bz := sz * (D*0.5 + 0.18)
			mmsqAddTaperedBox(b.wall, bx, hallY, bz, 0.85, 0.72, 0.48, 0.42, H+1.15)
			// Conical mud-brick pinnacle cap.
			mmsqAddLathe(b.dome, bx, hallY+H+1.12, bz*0.96, []mmsqProfilePt{
				{y: 0, r: 0.28},
				{y: 0.62, r: 0.04},
			}, 8, 0, 0, true, false)
		}
	}
	buttressCountZ := int(math.Max(4, math.Round(D/2.6)))
	for i := 0; i < buttressCountZ; i++ {
		frac := (float64(i) + 0.5) / float64(buttressCountZ)
		bz := -D*0.45 + D*0.90*frac
		for _, sx := range []float64{-1, 1} {
			bx := sx * (W*0.5 + 0.18)
			mmsqAddTaperedBox(b.wall, bx, hallY, bz, 0.72, 0.85, 0.42, 0.48, H+1.15)
			mmsqAddLathe(b.dome, bx*0.96, hallY+H+1.12, bz, []mmsqProfilePt{
				{y: 0, r: 0.28},
				{y: 0.62, r: 0.04},
			}, 8, 0, 0, true, false)
		}
	}

	// Projecting palm-timber toron beams jutting out from the prayer hall walls.
	rows := 3
	for r := 0; r < rows; r++ {
		ty := hallY + H*(0.30+0.22*float64(r))
		taper := 1.0 - 0.07*(0.30+0.22*float64(r))
		for i := 0; i < buttressCountX; i++ {
			frac := (float64(i) + 0.5) / float64(buttressCountX)
			bx := -W*0.42 + W*0.84*frac
			protrude := 0.58 + rng.Float64()*0.26
			for _, sz := range []float64{-1, 1} {
				zIn := sz * (D * 0.47 * taper)
				zOut := sz * (D*0.50*taper + protrude)
				mmsqAddCylinderOriented(b.trim, mmsqVec3{bx, ty, zIn}, mmsqVec3{bx, ty, zOut}, 0.075, 0.062, 6, 0, false, false, true)
			}
		}
		for i := 0; i < buttressCountZ; i++ {
			frac := (float64(i) + 0.5) / float64(buttressCountZ)
			bz := -D*0.42 + D*0.84*frac
			protrude := 0.58 + rng.Float64()*0.26
			for _, sx := range []float64{-1, 1} {
				xIn := sx * (W * 0.47 * taper)
				xOut := sx * (W*0.50*taper + protrude)
				mmsqAddCylinderOriented(b.trim, mmsqVec3{xIn, ty, bz}, mmsqVec3{xOut, ty, bz}, 0.075, 0.062, 6, 0, false, false, true)
			}
		}
	}

	// Sculpted entry portal on +Z with timber lintels and adobe steps.
	mmsqAddTaperedBox(b.wall, 0, hallY, D*0.5+0.45, 3.6, 1.2, 3.1, 1.0, H*0.62)
	mmsqAddBox(b.trim, 0, hallY, D*0.5+0.96, 1.8, H*0.42, 0.22)
	mmsqAddBox(b.wall, 0, 0, D*0.5+1.65, 3.8, plinthH*0.55, 1.2)

	// Sculpted central adobe rooftop cupola / ventilation dome.
	roofY := hallY + H
	cupR := math.Min(cfg.domeRadius*0.55, math.Min(W, D)*0.18)
	mmsqAddLathe(b.dome, 0, roofY, 0, []mmsqProfilePt{
		{y: 0, r: cupR * 1.10},
		{y: cupR * 0.45, r: cupR * 0.92},
		{y: cupR * 0.95, r: cupR * 0.48},
		{y: cupR * 1.25, r: 0.06},
	}, segs/2, 0, 0, true, false)
	mmsqAddCrescentFinial(b.gold, 0, roofY+cupR*1.22, 0, 0.48, rng.Float64()*math.Pi, segs)

	// Tapered stepped Sahel mud-brick minaret towers with dense projecting toron beams & pinnacle finials.
	minPositions := mmsqMinaretPositions(cfg.minarets, W*0.42, D*0.42, -D*0.42)
	for idx, pos := range minPositions {
		th := cfg.minaretHeight
		// Slight authentic height variation when multiple towers exist.
		if idx == 2 {
			th *= 1.08
		}
		mmsqAddSahelTower(b, pos[0], hallY, pos[1], th-hallY, segs, rng)
	}
}

func mmsqAddSahelTower(b *mmsqBuckets, cx, yBase, cz, height float64, segs int, rng *mmsqRNG) {
	if height < 4.0 {
		height = 4.0
	}
	baseW := math.Max(2.4, math.Min(4.2, height*0.22))
	tiers := 3
	tierH := height * 0.84 / float64(tiers)

	curY := yBase
	curW := baseW
	for t := 0; t < tiers; t++ {
		nextW := curW * 0.78
		mmsqAddTaperedBox(b.wall, cx, curY, cz, curW, curW, nextW, nextW, tierH)

		// Projecting timber toron beams on all 4 sides of each tier.
		beamRows := 3
		for r := 0; r < beamRows; r++ {
			frac := (float64(r) + 0.5) / float64(beamRows)
			by := curY + tierH*frac
			halfSpan := 0.5 * (curW*(1.0-frac) + nextW*frac)
			for _, off := range []float64{-0.32, 0, 0.32} {
				prot := 0.52 + rng.Float64()*0.24
				u := off * curW
				mmsqAddCylinderOriented(b.trim, mmsqVec3{cx + u, by, cz + halfSpan - 0.1}, mmsqVec3{cx + u, by, cz + halfSpan + prot}, 0.07, 0.055, 6, 0, false, false, true)
				mmsqAddCylinderOriented(b.trim, mmsqVec3{cx + u, by, cz - halfSpan + 0.1}, mmsqVec3{cx + u, by, cz - halfSpan - prot}, 0.07, 0.055, 6, 0, false, false, true)
				mmsqAddCylinderOriented(b.trim, mmsqVec3{cx + halfSpan - 0.1, by, cz + u}, mmsqVec3{cx + halfSpan + prot, by, cz + u}, 0.07, 0.055, 6, 0, false, false, true)
				mmsqAddCylinderOriented(b.trim, mmsqVec3{cx - halfSpan + 0.1, by, cz + u}, mmsqVec3{cx - halfSpan - prot, by, cz + u}, 0.07, 0.055, 6, 0, false, false, true)
			}
		}

		// Corner pinnacle spurs at tier step.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mmsqAddTaperedBox(b.tile, cx+sx*nextW*0.44, curY+tierH, cz+sz*nextW*0.44, 0.36, 0.36, 0.10, 0.10, 0.55)
			}
		}

		curY += tierH
		curW = nextW * 0.90
	}

	// Conical adobe crown & brass/ostrich-egg finial.
	capH := math.Max(1.2, yBase+height-curY)
	mmsqAddLathe(b.dome, cx, curY, cz, []mmsqProfilePt{
		{y: 0, r: curW * 0.58},
		{y: capH * 0.55, r: curW * 0.34},
		{y: capH, r: 0.06},
	}, 8, 0, 0, true, false)
	mmsqAddCrescentFinial(b.gold, cx, curY+capH-0.02, cz, math.Max(0.45, baseW*0.18), rng.Float64()*math.Pi, segs)
}

// ============================================================================
// Math, PRNG, color, and atomic I/O helpers
// ============================================================================

func mmsqTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mmsqNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mmsqNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mmsqRNG struct {
	state uint64
}

func mmsqNewRNG(seed int64) *mmsqRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mmsqRNG{state: s}
}

func (r *mmsqRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmsqRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mmsqCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mmsqCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mmsqCleanZero(v[0]), mmsqCleanZero(v[1]), mmsqCleanZero(v[2])}
}

func mmsqIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mmsqParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mmsqSRGBToLinear(float64(r) / 255.0),
		mmsqSRGBToLinear(float64(g) / 255.0),
		mmsqSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mmsqSRGBToLinear(c float64) float64 {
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

func mmsqWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshmosque-*.tmp")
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
