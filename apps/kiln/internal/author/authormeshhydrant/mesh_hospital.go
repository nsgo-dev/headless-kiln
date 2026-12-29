package authormeshhydrant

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
	mhspDefaultPreset   = "modern"
	mhspDefaultWidth    = 24.0
	mhspDefaultDepth    = 18.0
	mhspDefaultHeight   = 16.0
	mhspDefaultStories  = 4
	mhspDefaultHelipad  = true
	mhspDefaultCanopy   = true
	mhspDefaultSegments = 16
	mhspDefaultSeed     = int64(1)

	mhspMinStories  = 1
	mhspMaxStories  = 12
	mhspMinSegments = 8
	mhspMaxSegments = 48
)

// MeshHospitalOptions configures BuildMeshHospital and WriteMeshHospitalGLB.
type MeshHospitalOptions struct {
	Preset     string
	Width      float64
	Depth      float64
	Height     float64
	Stories    int
	Helipad    bool
	Canopy     bool
	Segments   int
	Seed       int64
	WallColor  string
	GlassColor string
	CrossColor string
	RoofColor  string
	LightColor string
}

// DefaultMeshHospitalOptions returns default options for the procedural hospital civic building generator.
func DefaultMeshHospitalOptions() MeshHospitalOptions {
	return MeshHospitalOptions{
		Preset:   mhspDefaultPreset,
		Width:    mhspDefaultWidth,
		Depth:    mhspDefaultDepth,
		Height:   mhspDefaultHeight,
		Stories:  mhspDefaultStories,
		Helipad:  mhspDefaultHelipad,
		Canopy:   mhspDefaultCanopy,
		Segments: mhspDefaultSegments,
		Seed:     mhspDefaultSeed,
	}
}

// MeshHospitalReport summarizes a BuildMeshHospital or WriteMeshHospitalGLB run.
type MeshHospitalReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Stories   int        `json:"stories"`
	Helipad   bool       `json:"helipad"`
	Canopy    bool       `json:"canopy"`
	Segments  int        `json:"segments"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mhspPalette struct {
	wallHex   string
	glassHex  string
	crossHex  string
	roofHex   string
	lightHex  string
	wallRough float32
	wallMetal float32
	roofRough float32
	roofMetal float32
	crossEmit float32
	lightEmit float32
}

func mhspPresetPalette(preset string) mhspPalette {
	switch preset {
	case "historic":
		return mhspPalette{
			wallHex:   "#913e30",
			glassHex:  "#2b3c4d",
			crossHex:  "#c82424",
			roofHex:   "#d4cbb8",
			lightHex:  "#ffd28a",
			wallRough: 0.82,
			wallMetal: 0.04,
			roofRough: 0.68,
			roofMetal: 0.12,
			crossEmit: 0.15,
			lightEmit: 1.6,
		}
	case "field":
		return mhspPalette{
			wallHex:   "#586346",
			glassHex:  "#344854",
			crossHex:  "#d42620",
			roofHex:   "#4a5248",
			lightHex:  "#ffe699",
			wallRough: 0.88,
			wallMetal: 0.05,
			roofRough: 0.56,
			roofMetal: 0.42,
			crossEmit: 0.10,
			lightEmit: 1.5,
		}
	case "asylum":
		return mhspPalette{
			wallHex:   "#6d6b64",
			glassHex:  "#1e262b",
			crossHex:  "#8a2a24",
			roofHex:   "#3a3d40",
			lightHex:  "#b8c87a",
			wallRough: 0.90,
			wallMetal: 0.06,
			roofRough: 0.78,
			roofMetal: 0.25,
			crossEmit: 0.05,
			lightEmit: 1.2,
		}
	case "scifi":
		return mhspPalette{
			wallHex:   "#edf3f8",
			glassHex:  "#4db8d8",
			crossHex:  "#ff2e44",
			roofHex:   "#8ca0b3",
			lightHex:  "#38e8ff",
			wallRough: 0.28,
			wallMetal: 0.22,
			roofRough: 0.30,
			roofMetal: 0.72,
			crossEmit: 1.45,
			lightEmit: 2.2,
		}
	default: // modern
		return mhspPalette{
			wallHex:   "#e6eaee",
			glassHex:  "#3f6e8c",
			crossHex:  "#dc2424",
			roofHex:   "#7a848e",
			lightHex:  "#fff0cc",
			wallRough: 0.62,
			wallMetal: 0.08,
			roofRough: 0.40,
			roofMetal: 0.62,
			crossEmit: 0.85,
			lightEmit: 1.9,
		}
	}
}

type mhspNormalizedOpts struct {
	preset     string
	width      float64
	depth      float64
	height     float64
	stories    int
	helipad    bool
	canopy     bool
	segments   int
	seed       int64
	wallColor  [3]float64
	glassColor [3]float64
	crossColor [3]float64
	roofColor  [3]float64
	lightColor [3]float64
	palette    mhspPalette
}

func mhspNormalizeOptions(opts MeshHospitalOptions) (mhspNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mhspDefaultPreset
	}
	switch preset {
	case "modern", "historic", "field", "asylum", "scifi":
	default:
		return mhspNormalizedOpts{}, fmt.Errorf("gen mesh hospital: unsupported preset %q (want modern, historic, field, asylum, or scifi)", opts.Preset)
	}

	if !mhspIsFinite(opts.Width) || opts.Width <= 0 {
		return mhspNormalizedOpts{}, fmt.Errorf("gen mesh hospital: width must be finite and > 0, got %v", opts.Width)
	}
	if !mhspIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mhspNormalizedOpts{}, fmt.Errorf("gen mesh hospital: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mhspIsFinite(opts.Height) || opts.Height <= 0 {
		return mhspNormalizedOpts{}, fmt.Errorf("gen mesh hospital: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Stories < mhspMinStories || opts.Stories > mhspMaxStories {
		return mhspNormalizedOpts{}, fmt.Errorf("gen mesh hospital: stories must be in [%d, %d], got %d", mhspMinStories, mhspMaxStories, opts.Stories)
	}
	if opts.Segments < mhspMinSegments || opts.Segments > mhspMaxSegments {
		return mhspNormalizedOpts{}, fmt.Errorf("gen mesh hospital: segments must be in [%d, %d], got %d", mhspMinSegments, mhspMaxSegments, opts.Segments)
	}

	pal := mhspPresetPalette(preset)

	parseColor := func(raw, fallback, label string) ([3]float64, error) {
		v := strings.TrimSpace(raw)
		if v == "" {
			v = fallback
		}
		rgb, err := mhspParseHexRGBLinear(v)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return rgb, nil
	}

	wallColor, err := parseColor(opts.WallColor, pal.wallHex, "wall-color")
	if err != nil {
		return mhspNormalizedOpts{}, err
	}
	glassColor, err := parseColor(opts.GlassColor, pal.glassHex, "glass-color")
	if err != nil {
		return mhspNormalizedOpts{}, err
	}
	crossColor, err := parseColor(opts.CrossColor, pal.crossHex, "cross-color")
	if err != nil {
		return mhspNormalizedOpts{}, err
	}
	roofColor, err := parseColor(opts.RoofColor, pal.roofHex, "roof-color")
	if err != nil {
		return mhspNormalizedOpts{}, err
	}
	lightColor, err := parseColor(opts.LightColor, pal.lightHex, "light-color")
	if err != nil {
		return mhspNormalizedOpts{}, err
	}

	return mhspNormalizedOpts{
		preset:     preset,
		width:      opts.Width,
		depth:      opts.Depth,
		height:     opts.Height,
		stories:    opts.Stories,
		helipad:    opts.Helipad,
		canopy:     opts.Canopy,
		segments:   opts.Segments,
		seed:       opts.Seed,
		wallColor:  wallColor,
		glassColor: glassColor,
		crossColor: crossColor,
		roofColor:  roofColor,
		lightColor: lightColor,
		palette:    pal,
	}, nil
}

type mhspMeshSet struct {
	wall  *mhspSubmesh
	glass *mhspSubmesh
	cross *mhspSubmesh
	trim  *mhspSubmesh
	light *mhspSubmesh
}

// BuildMeshHospital constructs a deterministic procedural hospital civic building model.
func BuildMeshHospital(opts MeshHospitalOptions) (*scenemodel.Built, MeshHospitalReport, error) {
	cfg, err := mhspNormalizeOptions(opts)
	if err != nil {
		return nil, MeshHospitalReport{}, err
	}

	ms := &mhspMeshSet{
		wall:  &mhspSubmesh{},
		glass: &mhspSubmesh{},
		cross: &mhspSubmesh{},
		trim:  &mhspSubmesh{},
		light: &mhspSubmesh{},
	}
	rng := mhspNewRNG(cfg.seed)

	switch cfg.preset {
	case "modern":
		mhspBuildModern(cfg, rng, ms)
	case "historic":
		mhspBuildHistoric(cfg, rng, ms)
	case "field":
		mhspBuildField(cfg, rng, ms)
	case "asylum":
		mhspBuildAsylum(cfg, rng, ms)
	case "scifi":
		mhspBuildSciFi(cfg, rng, ms)
	}

	pal := cfg.palette
	mats := []struct {
		mesh *mhspSubmesh
		mat  scenemodel.Material
	}{
		{
			mesh: ms.wall,
			mat: scenemodel.Material{
				Name:        "hospital_wall",
				DoubleSided: true,
				BaseColor: math3d.Vec4{
					X: float32(cfg.wallColor[0]),
					Y: float32(cfg.wallColor[1]),
					Z: float32(cfg.wallColor[2]),
					W: 1.0,
				},
				Roughness: pal.wallRough,
				Metallic:  pal.wallMetal,
			},
		},
		{
			mesh: ms.glass,
			mat: scenemodel.Material{
				Name: "hospital_glass",
				BaseColor: math3d.Vec4{
					X: float32(cfg.glassColor[0]),
					Y: float32(cfg.glassColor[1]),
					Z: float32(cfg.glassColor[2]),
					W: 1.0,
				},
				Roughness: 0.14,
				Metallic:  0.35,
			},
		},
		{
			mesh: ms.cross,
			mat: scenemodel.Material{
				Name: "hospital_cross",
				BaseColor: math3d.Vec4{
					X: float32(cfg.crossColor[0]),
					Y: float32(cfg.crossColor[1]),
					Z: float32(cfg.crossColor[2]),
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: float32(cfg.crossColor[0]) * pal.crossEmit,
					Y: float32(cfg.crossColor[1]) * pal.crossEmit,
					Z: float32(cfg.crossColor[2]) * pal.crossEmit,
				},
				Roughness: 0.34,
				Metallic:  0.10,
			},
		},
		{
			mesh: ms.trim,
			mat: scenemodel.Material{
				Name:        "hospital_trim",
				DoubleSided: true,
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
			mesh: ms.light,
			mat: scenemodel.Material{
				Name: "hospital_light",
				BaseColor: math3d.Vec4{
					X: float32(cfg.lightColor[0]),
					Y: float32(cfg.lightColor[1]),
					Z: float32(cfg.lightColor[2]),
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: float32(cfg.lightColor[0]) * pal.lightEmit,
					Y: float32(cfg.lightColor[1]) * pal.lightEmit,
					Z: float32(cfg.lightColor[2]) * pal.lightEmit,
				},
				Roughness: 0.18,
				Metallic:  0.05,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(mats))
	for _, entry := range mats {
		if len(entry.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: entry.mesh.positions,
				Normals:   entry.mesh.normals,
				UVs:       entry.mesh.uvs,
				Indices:   authorwinding.FaceOutward(entry.mesh.positions, entry.mesh.normals, entry.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   entry.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("hospital")
	if err := root.AddChild(node); err != nil {
		return nil, MeshHospitalReport{}, fmt.Errorf("gen mesh hospital: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"hospital": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "hospital",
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

	rep := MeshHospitalReport{
		Preset:    cfg.preset,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Stories:   cfg.stories,
		Helipad:   cfg.helipad,
		Canopy:    cfg.canopy,
		Segments:  cfg.segments,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mhspCleanVec3(bMin),
		BoundsMax: mhspCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshHospitalGLB generates a procedural hospital building and writes it atomically to outPath.
func WriteMeshHospitalGLB(outPath string, opts MeshHospitalOptions) (MeshHospitalReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshHospitalReport{}, errors.New("gen mesh hospital: output path is required")
	}

	built, rep, err := BuildMeshHospital(opts)
	if err != nil {
		return MeshHospitalReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshHospitalReport{}, fmt.Errorf("gen mesh hospital: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshHospitalReport{}, fmt.Errorf("gen mesh hospital: mkdir: %w", err)
	}
	if err := mhspWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshHospitalReport{}, fmt.Errorf("gen mesh hospital: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mhspSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mhspSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mhspVec3 struct {
	x, y, z float64
}

func mhspAdd(a, b mhspVec3) mhspVec3 { return mhspVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mhspSub(a, b mhspVec3) mhspVec3 { return mhspVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mhspScale(a mhspVec3, s float64) mhspVec3 { return mhspVec3{a.x * s, a.y * s, a.z * s} }

func mhspCross(a, b mhspVec3) mhspVec3 {
	return mhspVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mhspUnit(a mhspVec3) mhspVec3 {
	nx, ny, nz := mhspNormalize3(a.x, a.y, a.z)
	return mhspVec3{nx, ny, nz}
}

func mhspOrthoBasis(axis mhspVec3) (mhspVec3, mhspVec3, mhspVec3) {
	w := mhspUnit(axis)
	ref := mhspVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mhspVec3{1, 0, 0}
	}
	u := mhspUnit(mhspCross(ref, w))
	v := mhspUnit(mhspCross(w, u))
	return u, v, w
}

func (m *mhspSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mhspNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mhspSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mhspSubmesh) AddQuad(a, b, c, d mhspVec3, uScale, vScale float64) {
	e1 := mhspSub(b, a)
	e2 := mhspSub(c, a)
	n := mhspUnit(mhspCross(e1, e2))
	va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
	vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, uScale, 0)
	vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, uScale, vScale)
	vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, vScale)
	m.AddTri(va, vb, vc)
	m.AddTri(va, vc, vd)
}

func (m *mhspSubmesh) AddFlatTri(a, b, c mhspVec3, au, av, bu, bv, cu, cv float64) {
	n := mhspUnit(mhspCross(mhspSub(b, a), mhspSub(c, a)))
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, au, av)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, bu, bv)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, cu, cv)
	m.AddTri(ia, ib, ic)
}

// mhspAddBox appends an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mhspAddBox(m *mhspSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-7 || sy <= 1e-7 || sz <= 1e-7 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	p000 := mhspVec3{x0, y0, z0}
	p100 := mhspVec3{x1, y0, z0}
	p110 := mhspVec3{x1, y1, z0}
	p010 := mhspVec3{x0, y1, z0}
	p001 := mhspVec3{x0, y0, z1}
	p101 := mhspVec3{x1, y0, z1}
	p111 := mhspVec3{x1, y1, z1}
	p011 := mhspVec3{x0, y1, z1}

	uX := math.Max(1, sx*0.25)
	uY := math.Max(1, sy*0.25)
	uZ := math.Max(1, sz*0.25)

	// +Z front
	m.AddQuad(p001, p101, p111, p011, uX, uY)
	// -Z back
	m.AddQuad(p100, p000, p010, p110, uX, uY)
	// +X right
	m.AddQuad(p101, p100, p110, p111, uZ, uY)
	// -X left
	m.AddQuad(p000, p001, p011, p010, uZ, uY)
	// +Y top
	m.AddQuad(p011, p111, p110, p010, uX, uZ)
	// -Y bottom
	m.AddQuad(p000, p100, p101, p001, uX, uZ)
}

func mhspAddBoxBounds(m *mhspSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	mhspAddBox(m, 0.5*(x0+x1), 0.5*(y0+y1), 0.5*(z0+z1), x1-x0, y1-y0, z1-z0)
}

// mhspAddBoxRotY appends a box rotated around the Y axis by yaw radians.
func mhspAddBoxRotY(m *mhspSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	if sx <= 1e-7 || sy <= 1e-7 || sz <= 1e-7 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c, s := math.Cos(yaw), math.Sin(yaw)
	xf := func(lx, ly, lz float64) mhspVec3 {
		return mhspVec3{
			x: cx + lx*c - lz*s,
			y: cy + ly,
			z: cz + lx*s + lz*c,
		}
	}
	p000 := xf(-hx, -hy, -hz)
	p100 := xf(hx, -hy, -hz)
	p110 := xf(hx, hy, -hz)
	p010 := xf(-hx, hy, -hz)
	p001 := xf(-hx, -hy, hz)
	p101 := xf(hx, -hy, hz)
	p111 := xf(hx, hy, hz)
	p011 := xf(-hx, hy, hz)

	uX := math.Max(1, sx*0.25)
	uY := math.Max(1, sy*0.25)
	uZ := math.Max(1, sz*0.25)

	m.AddQuad(p001, p101, p111, p011, uX, uY)
	m.AddQuad(p100, p000, p010, p110, uX, uY)
	m.AddQuad(p101, p100, p110, p111, uZ, uY)
	m.AddQuad(p000, p001, p011, p010, uZ, uY)
	m.AddQuad(p011, p111, p110, p010, uX, uZ)
	m.AddQuad(p000, p100, p101, p001, uX, uZ)
}

// mhspAddCylinderOriented builds a frustum or polygonal prism along p0 -> p1.
func mhspAddCylinderOriented(m *mhspSubmesh, p0, p1 mhspVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mhspSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mhspOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mhspVec3, rad, angle float64) mhspVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mhspAdd(base, mhspAdd(mhspScale(uAxis, rad*c), mhspScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mhspVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mhspAdd(mhspScale(uAxis, c), mhspScale(vAxis, s))
		return mhspUnit(mhspAdd(mhspScale(radDir, nr), mhspScale(wAxis, nw)))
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
		nStart := mhspScale(wAxis, -1)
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

func mhspAddCylinderY(m *mhspSubmesh, cx, y0, y1, cz, r0, r1 float64, sides int, rotOffset float64, flatSides, capBottom, capTop bool) {
	mhspAddCylinderOriented(m, mhspVec3{cx, y0, cz}, mhspVec3{cx, y1, cz}, r0, r1, sides, rotOffset, flatSides, capBottom, capTop)
}

// mhspAddGableRoof builds a pitched gable roof running along the X axis (ridge parallel to X) with optional center sag.
func mhspAddGableRoof(roof, gableWall *mhspSubmesh, cx, baseY, cz, width, depth, ridgeH, overhang, sagAmount float64, ridgeSegs int) {
	if ridgeSegs < 1 {
		ridgeSegs = 1
	}
	w := width + overhang*2
	d := depth + overhang*2
	hx := w * 0.5
	hz := d * 0.5
	x0 := cx - hx
	zFront := cz + hz
	zBack := cz - hz

	for i := 0; i < ridgeSegs; i++ {
		t0 := float64(i) / float64(ridgeSegs)
		t1 := float64(i+1) / float64(ridgeSegs)
		xa := x0 + w*t0
		xb := x0 + w*t1
		sag0 := sagAmount * 4.0 * t0 * (1.0 - t0)
		sag1 := sagAmount * 4.0 * t1 * (1.0 - t1)

		r0 := mhspVec3{xa, baseY + ridgeH - sag0, cz}
		r1 := mhspVec3{xb, baseY + ridgeH - sag1, cz}
		f0 := mhspVec3{xa, baseY - sag0*0.25, zFront}
		f1 := mhspVec3{xb, baseY - sag1*0.25, zFront}
		b0 := mhspVec3{xa, baseY - sag0*0.25, zBack}
		b1 := mhspVec3{xb, baseY - sag1*0.25, zBack}

		// Front slope (+Z)
		roof.AddQuad(f0, f1, r1, r0, 1, 1)
		// Back slope (-Z)
		roof.AddQuad(b1, b0, r0, r1, 1, 1)
		// Underside soffit so roof is closed from below
		roof.AddQuad(f1, f0, b0, b1, 1, 1)
	}

	// Gable end triangles at x0 and x0+w (using gableWall if provided, else roof).
	gTarget := gableWall
	if gTarget == nil {
		gTarget = roof
	}
	// -X gable
	gTarget.AddFlatTri(
		mhspVec3{cx - width*0.5, baseY, cz - depth*0.5},
		mhspVec3{cx - width*0.5, baseY, cz + depth*0.5},
		mhspVec3{cx - width*0.5, baseY + ridgeH, cz},
		0, 0, 1, 0, 0.5, 1,
	)
	// +X gable
	gTarget.AddFlatTri(
		mhspVec3{cx + width*0.5, baseY, cz + depth*0.5},
		mhspVec3{cx + width*0.5, baseY, cz - depth*0.5},
		mhspVec3{cx + width*0.5, baseY + ridgeH, cz},
		0, 0, 1, 0, 0.5, 1,
	)
}

// mhspAddGableRoofZ builds a pitched gable roof whose ridge runs along the Z axis.
func mhspAddGableRoofZ(roof, gableWall *mhspSubmesh, cx, baseY, cz, width, depth, ridgeH, overhang float64) {
	w := width + overhang*2
	d := depth + overhang*2
	hx := w * 0.5
	hz := d * 0.5

	rBack := mhspVec3{cx, baseY + ridgeH, cz - hz}
	rFront := mhspVec3{cx, baseY + ridgeH, cz + hz}
	lBack := mhspVec3{cx - hx, baseY, cz - hz}
	lFront := mhspVec3{cx - hx, baseY, cz + hz}
	rtBack := mhspVec3{cx + hx, baseY, cz - hz}
	rtFront := mhspVec3{cx + hx, baseY, cz + hz}

	// -X slope
	roof.AddQuad(lBack, lFront, rFront, rBack, 1, 1)
	// +X slope
	roof.AddQuad(rtFront, rtBack, rBack, rFront, 1, 1)
	// Soffit
	roof.AddQuad(lFront, lBack, rtBack, rtFront, 1, 1)

	gTarget := gableWall
	if gTarget == nil {
		gTarget = roof
	}
	// +Z gable
	gTarget.AddFlatTri(
		mhspVec3{cx - width*0.5, baseY, cz + depth*0.5},
		mhspVec3{cx + width*0.5, baseY, cz + depth*0.5},
		mhspVec3{cx, baseY + ridgeH, cz + depth*0.5},
		0, 0, 1, 0, 0.5, 1,
	)
	// -Z gable
	gTarget.AddFlatTri(
		mhspVec3{cx + width*0.5, baseY, cz - depth*0.5},
		mhspVec3{cx - width*0.5, baseY, cz - depth*0.5},
		mhspVec3{cx, baseY + ridgeH, cz - depth*0.5},
		0, 0, 1, 0, 0.5, 1,
	)
}

// mhspAddMedicalCrossZ places a 3D medical cross facing ±Z.
func mhspAddMedicalCrossZ(m *mhspSubmesh, cx, cy, cz, span, armWidth, depth float64) {
	mhspAddBox(m, cx, cy, cz, span, armWidth, depth)
	mhspAddBox(m, cx, cy, cz, armWidth, span, depth)
}

// mhspAddMedicalCrossY places a flat 3D medical cross lying horizontally facing +Y.
func mhspAddMedicalCrossY(m *mhspSubmesh, cx, cy, cz, span, armWidth, height float64) {
	mhspAddBox(m, cx, cy, cz, span, height, armWidth)
	mhspAddBox(m, cx, cy, cz, armWidth, height, span)
}

// mhspAddCurvedBand builds a curved cylindrical wall arc centered at (cx, cz) from y0 to y1.
func mhspAddCurvedBand(m *mhspSubmesh, cx, cz, y0, y1, rInner, rOuter, startAngle, endAngle float64, segs int) {
	if segs < 2 || rOuter <= rInner || y1 <= y0 {
		return
	}
	for i := 0; i < segs; i++ {
		t0 := startAngle + (endAngle-startAngle)*float64(i)/float64(segs)
		t1 := startAngle + (endAngle-startAngle)*float64(i+1)/float64(segs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		o00 := mhspVec3{cx + rOuter*c0, y0, cz + rOuter*s0}
		o10 := mhspVec3{cx + rOuter*c1, y0, cz + rOuter*s1}
		o11 := mhspVec3{cx + rOuter*c1, y1, cz + rOuter*s1}
		o01 := mhspVec3{cx + rOuter*c0, y1, cz + rOuter*s0}

		i00 := mhspVec3{cx + rInner*c0, y0, cz + rInner*s0}
		i10 := mhspVec3{cx + rInner*c1, y0, cz + rInner*s1}
		i11 := mhspVec3{cx + rInner*c1, y1, cz + rInner*s1}
		i01 := mhspVec3{cx + rInner*c0, y1, cz + rInner*s0}

		// Outer curved face (outward normal)
		m.AddQuad(o10, o00, o01, o11, 1, 1)
		// Inner curved face
		m.AddQuad(i00, i10, i11, i01, 1, 1)
		// Top rim
		m.AddQuad(o01, i01, i11, o11, 1, 1)
		// Bottom rim
		m.AddQuad(i00, o00, o10, i10, 1, 1)

		if i == 0 {
			m.AddQuad(o00, i00, i01, o01, 1, 1)
		}
		if i == segs-1 {
			m.AddQuad(i10, o10, o11, i11, 1, 1)
		}
	}
}

// mhspAddHelipad builds an elevated octagonal rooftop helipad with perimeter lights and H/cross markings.
func mhspAddHelipad(ms *mhspMeshSet, cx, roofY, cz, radius float64, deckH float64) {
	if radius < 1.2 {
		radius = 1.2
	}
	legH := deckH * 0.65
	deckY0 := roofY + legH
	deckY1 := roofY + deckH

	// 4 structural support piers under the helipad deck.
	pierOff := radius * 0.48
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mhspAddBoxBounds(ms.trim,
				cx+sx*pierOff-radius*0.09, roofY, cz+sz*pierOff-radius*0.09,
				cx+sx*pierOff+radius*0.09, deckY0+0.05, cz+sz*pierOff+radius*0.09,
			)
		}
	}

	// Octagonal landing deck + raised safety rim.
	mhspAddCylinderY(ms.trim, cx, deckY0, deckY1, cz, radius, radius, 8, math.Pi/8.0, true, true, true)
	mhspAddCylinderY(ms.wall, cx, deckY1, deckY1+0.06, cz, radius*0.84, radius*0.84, 8, math.Pi/8.0, true, false, true)

	// Bold H emblem + red cross accent on the pad surface.
	barH := 0.08
	markY := deckY1 + 0.06 + barH*0.5
	hSpan := radius * 0.92
	barW := radius * 0.16
	mhspAddBox(ms.cross, cx-hSpan*0.32, markY, cz, barW, barH, hSpan)
	mhspAddBox(ms.cross, cx+hSpan*0.32, markY, cz, barW, barH, hSpan)
	mhspAddBox(ms.cross, cx, markY, cz, hSpan*0.68, barH, barW)

	// 8 emissive perimeter landing lights at the octagon vertices.
	lightR := math.Max(0.14, radius*0.055)
	for i := 0; i < 8; i++ {
		ang := math.Pi/8.0 + 2.0*math.Pi*float64(i)/8.0
		lx := cx + radius*0.92*math.Cos(ang)
		lz := cz + radius*0.92*math.Sin(ang)
		mhspAddCylinderY(ms.trim, lx, deckY1, deckY1+0.12, lz, lightR*1.25, lightR*1.1, 6, 0, true, false, true)
		mhspAddCylinderY(ms.light, lx, deckY1+0.12, deckY1+0.28, lz, lightR, lightR*0.85, 6, 0, false, false, true)
	}
}

// mhspAddWindowZ places a framed window on a ±Z wall face (signZ = +1 for front, -1 for back).
func mhspAddWindowZ(glass, trim *mhspSubmesh, cx, cy, zFace, signZ, w, h float64, mullions, barred bool) {
	frameD := 0.14
	paneZ := zFace + signZ*0.04
	mhspAddBox(glass, cx, cy, paneZ, w, h, 0.08)

	// Sill and lintel.
	sillZ := zFace + signZ*(frameD*0.5)
	mhspAddBox(trim, cx, cy-h*0.5-0.06, sillZ, w+0.18, 0.12, frameD)
	mhspAddBox(trim, cx, cy+h*0.5+0.06, sillZ, w+0.16, 0.12, frameD*0.9)
	// Left & right jambs.
	mhspAddBox(trim, cx-w*0.5-0.04, cy, zFace+signZ*0.05, 0.08, h+0.04, 0.10)
	mhspAddBox(trim, cx+w*0.5+0.04, cy, zFace+signZ*0.05, 0.08, h+0.04, 0.10)

	if mullions {
		mhspAddBox(trim, cx, cy, zFace+signZ*0.07, 0.05, h, 0.06)
		mhspAddBox(trim, cx, cy, zFace+signZ*0.07, w, 0.05, 0.06)
	}
	if barred {
		barCount := 3
		for i := 0; i < barCount; i++ {
			bx := cx - w*0.32 + (w*0.64)*float64(i)/float64(barCount-1)
			mhspAddBox(trim, bx, cy, zFace+signZ*0.09, 0.035, h, 0.035)
		}
		mhspAddBox(trim, cx, cy, zFace+signZ*0.09, w, 0.035, 0.035)
	}
}

// mhspBuildModern builds a multi-story white concrete-and-glass urban medical center with
// cantilevered ER ambulance canopy, glowing red/white medical cross emblem, rooftop HVAC penthouses,
// and rooftop octagonal helipad with perimeter lights.
func mhspBuildModern(cfg mhspNormalizedOpts, rng *mhspRNG, ms *mhspMeshSet) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	stories := cfg.stories

	// Grounded concrete plinth.
	plinthH := math.Min(0.45, H*0.04)
	mhspAddBoxBounds(ms.trim, -W*0.52, 0, -D*0.52, W*0.52, plinthH, D*0.52)

	// Two-tier massing: wider ground podium + main multi-story medical tower.
	floorH := (H - plinthH) / float64(stories)
	podiumStories := 1
	if stories >= 4 {
		podiumStories = 2
	}
	podiumH := plinthH + floorH*float64(podiumStories)
	towerW := W * 0.88
	towerD := D * 0.84

	// Podium structural core.
	mhspAddBoxBounds(ms.wall, -W*0.5, plinthH, -D*0.5, W*0.5, podiumH, D*0.5)
	// Upper tower core (if stories > podiumStories).
	if stories > podiumStories {
		mhspAddBoxBounds(ms.wall, -towerW*0.5, podiumH, -towerD*0.5, towerW*0.5, H, towerD*0.5)
	}

	// Curtain-wall ribbon glazing, spandrel bands, and vertical concrete fins per story.
	baysX := int(math.Max(4, math.Round(W/3.6)))
	baysZ := int(math.Max(3, math.Round(D/3.6)))
	for s := 0; s < stories; s++ {
		yBot := plinthH + float64(s)*floorH
		yTop := yBot + floorH
		bw, bd := W, D
		if s >= podiumStories {
			bw, bd = towerW, towerD
		}

		// Recessed continuous curtain-wall glass band on all 4 facades.
		glassH := floorH * 0.62
		glassY := yBot + floorH*0.52
		mhspAddBox(ms.glass, 0, glassY, bd*0.5+0.02, bw*0.92, glassH, 0.08)
		mhspAddBox(ms.glass, 0, glassY, -bd*0.5-0.02, bw*0.92, glassH, 0.08)
		mhspAddBox(ms.glass, bw*0.5+0.02, glassY, 0, 0.08, glassH, bd*0.90)
		mhspAddBox(ms.glass, -bw*0.5-0.02, glassY, 0, 0.08, glassH, bd*0.90)

		// Floor slab spandrel ledge.
		mhspAddBox(ms.wall, 0, yTop-floorH*0.09, 0, bw+0.36, floorH*0.18, bd+0.36)

		// Vertical precast fins along front & back.
		for i := 0; i <= baysX; i++ {
			fx := -bw*0.46 + (bw*0.92)*float64(i)/float64(baysX)
			mhspAddBox(ms.wall, fx, glassY, bd*0.5+0.12, 0.24, glassH+0.16, 0.26)
			mhspAddBox(ms.wall, fx, glassY, -bd*0.5-0.12, 0.24, glassH+0.16, 0.26)
		}
		// Vertical fins along left & right.
		for i := 0; i <= baysZ; i++ {
			fz := -bd*0.45 + (bd*0.90)*float64(i)/float64(baysZ)
			mhspAddBox(ms.wall, bw*0.5+0.12, glassY, fz, 0.26, glassH+0.16, 0.24)
			mhspAddBox(ms.wall, -bw*0.5-0.12, glassY, fz, 0.26, glassH+0.16, 0.24)
		}
	}

	// Ground floor glazed emergency-room lobby vestibule.
	lobbyW := W * 0.34
	lobbyH := math.Min(floorH*0.86, 3.6)
	mhspAddBoxBounds(ms.glass, -lobbyW*0.5, plinthH, D*0.5, lobbyW*0.5, plinthH+lobbyH, D*0.5+0.45)
	mhspAddBox(ms.trim, 0, plinthH+lobbyH*0.5, D*0.5+0.48, 0.14, lobbyH, 0.12)

	// Glowing red/white medical cross emblem on the upper front facade.
	crossSpan := math.Min(W*0.20, H*0.24)
	if crossSpan < 1.6 {
		crossSpan = 1.6
	}
	crossZ := D*0.5 + 0.30
	if stories > podiumStories {
		crossZ = towerD*0.5 + 0.30
	}
	crossY := H - crossSpan*0.65
	if crossY < plinthH+crossSpan*0.6 {
		crossY = plinthH + (H-plinthH)*0.65
	}
	// White/steel signboard backplate + glowing red cross.
	mhspAddBox(ms.wall, 0, crossY, crossZ-0.06, crossSpan*1.32, crossSpan*1.32, 0.16)
	mhspAddMedicalCrossZ(ms.cross, 0, crossY, crossZ+0.12, crossSpan, crossSpan*0.30, 0.22)
	// Subtle light bar beneath the facade emblem.
	mhspAddBox(ms.light, 0, crossY-crossSpan*0.72, crossZ+0.06, crossSpan*1.1, 0.14, 0.12)

	// Cantilevered ER ambulance drive-through canopy.
	if cfg.canopy {
		canopyW := W * 0.48
		canopyD := math.Max(4.2, D*0.34)
		canopyY := plinthH + math.Min(floorH*1.08, 4.4)
		canopyThick := 0.55
		zStart := D * 0.5
		zEnd := zStart + canopyD

		// Cantilevered roof slab & steel fascia.
		mhspAddBoxBounds(ms.wall, -canopyW*0.5, canopyY, zStart, canopyW*0.5, canopyY+canopyThick, zEnd)
		mhspAddBoxBounds(ms.trim, -canopyW*0.52, canopyY-0.06, zEnd-0.22, canopyW*0.52, canopyY+canopyThick+0.08, zEnd+0.08)

		// Twin front structural steel piers (allowing ambulance drive-through along X).
		pierX := canopyW * 0.42
		for _, sx := range []float64{-1, 1} {
			mhspAddCylinderY(ms.trim, sx*pierX, 0, canopyY+0.05, zEnd-0.55, 0.28, 0.26, 8, 0, true, true, false)
			// Protective safety bollards flanking each pier.
			mhspAddCylinderY(ms.cross, sx*(pierX-0.75), 0, 0.95, zEnd-0.55, 0.11, 0.11, 8, 0, false, true, true)
		}

		// Emissive ER canopy underside light strips + red fascia medical cross.
		mhspAddBox(ms.light, -canopyW*0.20, canopyY-0.06, zStart+canopyD*0.5, canopyW*0.30, 0.10, canopyD*0.55)
		mhspAddBox(ms.light, canopyW*0.20, canopyY-0.06, zStart+canopyD*0.5, canopyW*0.30, 0.10, canopyD*0.55)
		// Red emergency fascia strip and mini cross.
		mhspAddBox(ms.cross, 0, canopyY+canopyThick*0.5, zEnd+0.12, canopyW*0.65, 0.24, 0.08)
		mhspAddMedicalCrossZ(ms.cross, 0, canopyY+canopyThick+0.55, zEnd-0.06, 0.95, 0.28, 0.18)
	}

	// Rooftop parapet wall.
	roofW, roofD := towerW, towerD
	if stories <= podiumStories {
		roofW, roofD = W, D
	}
	parapetH := 0.85
	parapetT := 0.35
	mhspAddBoxBounds(ms.wall, -roofW*0.5, H, roofD*0.5-parapetT, roofW*0.5, H+parapetH, roofD*0.5)
	mhspAddBoxBounds(ms.wall, -roofW*0.5, H, -roofD*0.5, roofW*0.5, H+parapetH, -roofD*0.5+parapetT)
	mhspAddBoxBounds(ms.wall, -roofW*0.5, H, -roofD*0.5, -roofW*0.5+parapetT, H+parapetH, roofD*0.5)
	mhspAddBoxBounds(ms.wall, roofW*0.5-parapetT, H, -roofD*0.5, roofW*0.5, H+parapetH, roofD*0.5)

	// Rooftop HVAC penthouses (deterministic jitter from seed).
	hvacJitterX := (rng.Float64() - 0.5) * roofW * 0.06
	hvacJitterZ := (rng.Float64() - 0.5) * roofD * 0.06
	hvacX := -roofW*0.26 + hvacJitterX
	hvacZ := -roofD*0.18 + hvacJitterZ
	hvacW := roofW * 0.28
	hvacD := roofD * 0.30
	hvacH := math.Max(1.6, H*0.11)
	mhspAddBoxBounds(ms.trim, hvacX-hvacW*0.5, H, hvacZ-hvacD*0.5, hvacX+hvacW*0.5, H+hvacH, hvacZ+hvacD*0.5)
	// Twin cooling fan cowlings atop HVAC penthouse.
	for _, sgn := range []float64{-0.24, 0.24} {
		mhspAddCylinderY(ms.trim, hvacX+sgn*hvacW, H+hvacH, H+hvacH+0.45, hvacZ, 0.55, 0.50, cfg.segments/2+4, 0, false, false, true)
	}
	// Secondary rooftop stair/elevator bulkhead.
	mhspAddBoxBounds(ms.wall, hvacX-hvacW*0.35, H, roofD*0.10, hvacX+hvacW*0.35, H+hvacH*1.15, roofD*0.36)

	// Rooftop octagonal helipad with perimeter lights.
	if cfg.helipad {
		padR := math.Min(roofW*0.24, roofD*0.36)
		padX := roofW * 0.20
		padZ := 0.0
		mhspAddHelipad(ms, padX, H, padZ, padR, 1.05)
	}
}

// mhspBuildHistoric builds a classic red-brick & limestone wing-plan city infirmary with
// porticoed main entrance, cupola clock spire, and symmetrical sash windows.
func mhspBuildHistoric(cfg mhspNormalizedOpts, rng *mhspRNG, ms *mhspMeshSet) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	stories := cfg.stories

	// Stepped limestone plinth foundation.
	plinthH := math.Min(0.65, H*0.06)
	mhspAddBoxBounds(ms.trim, -W*0.52, 0, -D*0.52, W*0.52, plinthH, D*0.52)

	// Wing-plan layout: central main block + left and right projecting wings.
	eaveH := H * 0.78
	roofH := H * 0.22
	centerW := W * 0.50
	centerD := D * 0.72
	wingW := W * 0.27
	wingD := D * 0.96
	wingX := W*0.5 - wingW*0.5

	// Brick massing.
	mhspAddBoxBounds(ms.wall, -centerW*0.5, plinthH, -centerD*0.5, centerW*0.5, eaveH, centerD*0.5)
	mhspAddBoxBounds(ms.wall, -wingX-wingW*0.5, plinthH, -wingD*0.5, -wingX+wingW*0.5, eaveH, wingD*0.5)
	mhspAddBoxBounds(ms.wall, wingX-wingW*0.5, plinthH, -wingD*0.5, wingX+wingW*0.5, eaveH, wingD*0.5)

	// Limestone stringcourses (belt courses) and cornice eaves.
	floorH := (eaveH - plinthH) / float64(stories)
	for s := 1; s <= stories; s++ {
		yBand := plinthH + float64(s)*floorH
		bandH := 0.22
		if s == stories {
			bandH = 0.36
		}
		mhspAddBox(ms.trim, 0, yBand, 0, centerW+0.30, bandH, centerD+0.30)
		mhspAddBox(ms.trim, -wingX, yBand, 0, wingW+0.30, bandH, wingD+0.30)
		mhspAddBox(ms.trim, wingX, yBand, 0, wingW+0.30, bandH, wingD+0.30)
	}

	// Symmetrical sash windows across all stories on center block & wings.
	winW := math.Min(1.25, centerW/7.0)
	winH := floorH * 0.56
	for s := 0; s < stories; s++ {
		wy := plinthH + (float64(s)+0.52)*floorH
		// Central facade: 4 windows (leaving center bay clear on ground floor for portico).
		for _, frac := range []float64{-0.36, -0.14, 0.14, 0.36} {
			if s == 0 && math.Abs(frac) < 0.20 {
				continue
			}
			wx := frac * centerW
			mhspAddWindowZ(ms.glass, ms.trim, wx, wy, centerD*0.5, 1, winW, winH, true, false)
			mhspAddWindowZ(ms.glass, ms.trim, wx, wy, -centerD*0.5, -1, winW, winH, true, false)
		}
		// Left and right wings: 2 front & back windows per wing.
		for _, side := range []float64{-1, 1} {
			cx := side * wingX
			for _, offset := range []float64{-wingW * 0.24, wingW * 0.24} {
				mhspAddWindowZ(ms.glass, ms.trim, cx+offset, wy, wingD*0.5, 1, winW, winH, true, false)
				mhspAddWindowZ(ms.glass, ms.trim, cx+offset, wy, -wingD*0.5, -1, winW, winH, true, false)
			}
		}
	}

	// Pitched gable roofs over central block and wings.
	mhspAddGableRoof(ms.trim, ms.wall, 0, eaveH, 0, centerW+0.2, centerD, roofH, 0.35, 0, 1)
	mhspAddGableRoofZ(ms.trim, ms.wall, -wingX, eaveH, 0, wingW, wingD, roofH*0.92, 0.35)
	mhspAddGableRoofZ(ms.trim, ms.wall, wingX, eaveH, 0, wingW, wingD, roofH*0.92, 0.35)

	// Brick chimneys with subtle seed-driven placement variation.
	chimJitter := (rng.Float64() - 0.5) * 0.4
	for _, side := range []float64{-1, 1} {
		cx := side * (wingX + chimJitter*0.25)
		cz := -wingD*0.22 + chimJitter
		mhspAddBoxBounds(ms.wall, cx-0.45, eaveH, cz-0.45, cx+0.45, H+1.1, cz+0.45)
		mhspAddBox(ms.trim, cx, H+1.15, cz, 1.05, 0.16, 1.05)
	}

	// Porticoed main entrance with columns, pediment, lanterns, and red cross medallion.
	if cfg.canopy {
		portW := math.Min(centerW*0.52, 6.4)
		portD := math.Max(2.8, D*0.18)
		portH := math.Min(eaveH-plinthH, floorH*1.35)
		zFront := centerD * 0.5
		zOuter := zFront + portD

		// Entrance steps and landing.
		mhspAddBoxBounds(ms.trim, -portW*0.55, 0, zFront, portW*0.55, plinthH, zOuter+0.55)
		mhspAddBoxBounds(ms.trim, -portW*0.48, 0, zOuter+0.55, portW*0.48, plinthH*0.5, zOuter+1.15)

		// 4 classical limestone columns.
		colTop := plinthH + portH
		for i := 0; i < 4; i++ {
			colX := -portW*0.42 + (portW*0.84)*float64(i)/3.0
			mhspAddCylinderY(ms.trim, colX, plinthH, colTop, zOuter-0.35, 0.24, 0.20, cfg.segments/2+4, 0, false, true, true)
			mhspAddBox(ms.trim, colX, plinthH+0.12, zOuter-0.35, 0.58, 0.24, 0.58)
			mhspAddBox(ms.trim, colX, colTop-0.10, zOuter-0.35, 0.56, 0.20, 0.56)
		}

		// Entablature and triangular pediment.
		mhspAddBoxBounds(ms.trim, -portW*0.52, colTop, zFront, portW*0.52, colTop+0.45, zOuter+0.15)
		mhspAddGableRoofZ(ms.trim, ms.wall, 0, colTop+0.45, zFront+portD*0.5, portW*1.04, portD, portW*0.24, 0.18)

		// Red cross medallion in the pediment + recessed double doors + warm entrance lanterns.
		mhspAddMedicalCrossZ(ms.cross, 0, colTop+0.45+portW*0.10, zOuter+0.18, math.Min(1.15, portW*0.20), math.Min(0.32, portW*0.06), 0.14)
		mhspAddBoxBounds(ms.glass, -1.1, plinthH, zFront, 1.1, plinthH+math.Min(2.7, portH*0.78), zFront+0.18)
		for _, sx := range []float64{-1, 1} {
			mhspAddBox(ms.light, sx*1.55, plinthH+2.0, zFront+0.22, 0.26, 0.42, 0.26)
		}
	} else {
		// Facade cross above door even without portico.
		mhspAddMedicalCrossZ(ms.cross, 0, plinthH+floorH*0.85, centerD*0.5+0.14, 1.2, 0.34, 0.16)
	}

	// Central cupola clock spire rising above the central roof ridge.
	cupBaseY := eaveH + roofH*0.55
	drumW := math.Min(centerW*0.26, 3.2)
	drumH := math.Max(2.2, H*0.16)
	mhspAddBoxBounds(ms.wall, -drumW*0.5, cupBaseY, -drumW*0.5, drumW*0.5, cupBaseY+drumH, drumW*0.5)
	mhspAddBox(ms.trim, 0, cupBaseY+drumH, 0, drumW+0.36, 0.24, drumW+0.36)

	// Glowing clock faces on +Z and -Z of the cupola drum.
	clockR := drumW * 0.30
	mhspAddCylinderOriented(ms.light, mhspVec3{0, cupBaseY + drumH*0.58, drumW * 0.5}, mhspVec3{0, cupBaseY + drumH*0.58, drumW*0.5 + 0.12}, clockR, clockR, cfg.segments, 0, false, false, true)
	mhspAddCylinderOriented(ms.light, mhspVec3{0, cupBaseY + drumH*0.58, -drumW * 0.5}, mhspVec3{0, cupBaseY + drumH*0.58, -drumW*0.5 - 0.12}, clockR, clockR, cfg.segments, 0, false, false, true)

	// Glazed lantern stage + domed spire.
	lanternY0 := cupBaseY + drumH + 0.12
	lanternY1 := lanternY0 + drumH*0.65
	lanternR := drumW * 0.38
	mhspAddCylinderY(ms.glass, 0, lanternY0, lanternY1, 0, lanternR, lanternR, cfg.segments, 0, false, false, false)
	mhspAddCylinderY(ms.trim, 0, lanternY1, lanternY1+drumH*0.95, 0, lanternR*1.12, 0.08, cfg.segments, 0, false, true, true)
	mhspAddCylinderY(ms.trim, 0, lanternY1+drumH*0.95, lanternY1+drumH*1.35, 0, 0.06, 0.02, 6, 0, false, false, true)

	// Optional modern retrofit helipad deck mounted on the right wing roof.
	if cfg.helipad {
		padR := math.Min(wingW*0.44, wingD*0.24)
		mhspAddHelipad(ms, wingX, eaveH+roofH*0.55, -wingD*0.12, padR, 0.95)
	}
}

// mhspBuildField builds a military triage MASH compound with connected olive-drab ridge tents,
// modular medical container bay, red-cross roof markings, and generator unit.
func mhspBuildField(cfg mhspNormalizedOpts, rng *mhspRNG, ms *mhspMeshSet) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	// Field tents are low-slung; cap tent ridge height proportionally while respecting H.
	tentH := math.Min(H, math.Max(4.2, W*0.26))
	eaveH := tentH * 0.56
	ridgeH := tentH - eaveH

	// Grounded duckboard / compacted pad slab.
	padH := 0.14
	mhspAddBoxBounds(ms.trim, -W*0.50, 0, -D*0.48, W*0.50, padH, D*0.48)

	// Central main triage ridge tent (running along X).
	mainW := W * 0.56
	mainD := D * 0.34
	mhspAddBoxBounds(ms.wall, -mainW*0.5, padH, -mainD*0.5, mainW*0.5, padH+eaveH, mainD*0.5)
	mhspAddGableRoof(ms.wall, ms.wall, 0, padH+eaveH, 0, mainW, mainD, ridgeH, 0.18, 0.06, 4)

	// Connected perpendicular surgical ward tent wing (-Z side).
	wingW := W * 0.24
	wingD := D * 0.34
	wingZ := -mainD*0.5 - wingD*0.45
	mhspAddBoxBounds(ms.wall, -wingW*0.5, padH, wingZ-wingD*0.5, wingW*0.5, padH+eaveH*0.92, wingZ+wingD*0.5)
	mhspAddGableRoofZ(ms.wall, ms.wall, 0, padH+eaveH*0.92, wingZ, wingW, wingD, ridgeH*0.88, 0.15)

	// External steel tent poles & angled guy-lines along the main tent eaves.
	poleCount := 5
	for i := 0; i < poleCount; i++ {
		px := -mainW*0.46 + (mainW*0.92)*float64(i)/float64(poleCount-1)
		for _, sz := range []float64{-1, 1} {
			pz := sz * (mainD*0.5 + 0.08)
			mhspAddCylinderY(ms.trim, px, 0, padH+eaveH, pz, 0.05, 0.05, 6, 0, false, true, true)
			stakeZ := sz * (mainD*0.5 + 1.15)
			mhspAddCylinderY(ms.trim, px, 0, 0.18, stakeZ, 0.04, 0.04, 6, 0, false, true, true)
			mhspAddCylinderOriented(ms.trim, mhspVec3{px, padH + eaveH - 0.1, pz}, mhspVec3{px, 0.08, stakeZ}, 0.02, 0.02, 5, 0, false, true, true)
		}
	}

	// Bold red-cross roof markings on top of the main triage tent ridge & front slope.
	crossSpan := math.Min(mainW*0.24, mainD*0.62)
	mhspAddMedicalCrossY(ms.cross, 0, padH+tentH+0.02, 0, crossSpan, crossSpan*0.30, 0.10)
	// White square canvas patch + red cross on front tent wall.
	mhspAddBox(ms.wall, -mainW*0.28, padH+eaveH*0.62, mainD*0.5+0.04, crossSpan*0.75, crossSpan*0.75, 0.06)
	mhspAddMedicalCrossZ(ms.cross, -mainW*0.28, padH+eaveH*0.62, mainD*0.5+0.10, crossSpan*0.58, crossSpan*0.18, 0.08)

	// Modular ISO medical container bay docked on the -X side.
	contW := W * 0.24
	contD := D * 0.36
	contH := math.Min(eaveH*1.15, 3.1)
	contX := -mainW*0.5 - contW*0.55
	contZ := 0.0
	mhspAddBoxBounds(ms.trim, contX-contW*0.5, padH, contZ-contD*0.5, contX+contW*0.5, padH+contH, contZ+contD*0.5)
	// Container roof red cross & glazed observation window.
	mhspAddMedicalCrossY(ms.cross, contX, padH+contH+0.05, contZ, math.Min(contW, contD)*0.55, math.Min(contW, contD)*0.16, 0.08)
	mhspAddWindowZ(ms.glass, ms.trim, contX, padH+contH*0.56, contZ+contD*0.5, 1, contW*0.46, contH*0.38, true, false)
	// Container connecting airlock tunnel to main tent.
	mhspAddBoxBounds(ms.wall, contX+contW*0.5, padH, -1.1, -mainW*0.5, padH+contH*0.82, 1.1)

	// Portable diesel generator unit & fuel skid on the +X / -Z side (with deterministic seed offset).
	genJitter := (rng.Float64() - 0.5) * 0.6
	genX := mainW*0.5 + math.Max(1.8, W*0.10)
	genZ := -mainD*0.35 + genJitter
	genW, genD, genH := 2.4, 1.4, 1.5
	mhspAddBoxBounds(ms.trim, genX-genW*0.5, padH, genZ-genD*0.5, genX+genW*0.5, padH+genH, genZ+genD*0.5)
	// Exhaust muffler stack & emissive operational beacon.
	mhspAddCylinderY(ms.trim, genX+genW*0.32, padH+genH, padH+genH+1.1, genZ-genD*0.25, 0.08, 0.08, 8, 0, false, false, true)
	mhspAddCylinderY(ms.light, genX-genW*0.35, padH+genH, padH+genH+0.26, genZ+genD*0.25, 0.10, 0.08, 8, 0, false, false, true)

	// Triage entrance awning canopy (+Z front).
	if cfg.canopy {
		awnW := mainW * 0.42
		awnD := math.Max(2.8, D*0.20)
		awnY := padH + eaveH*0.92
		z0 := mainD * 0.5
		z1 := z0 + awnD
		mhspAddBoxBounds(ms.wall, -awnW*0.5, awnY, z0, awnW*0.5, awnY+0.14, z1)
		for _, sx := range []float64{-1, 1} {
			mhspAddCylinderY(ms.trim, sx*awnW*0.46, 0, awnY, z1-0.15, 0.06, 0.06, 6, 0, false, true, true)
		}
		// Hanging emissive triage work lights.
		mhspAddBox(ms.light, -awnW*0.22, awnY-0.12, z0+awnD*0.55, 0.65, 0.12, 0.25)
		mhspAddBox(ms.light, awnW*0.22, awnY-0.12, z0+awnD*0.55, 0.65, 0.12, 0.25)
	}

	// Ground-level medevac landing pad on the +X / +Z side of the compound.
	if cfg.helipad {
		padR := math.Min(W*0.18, D*0.24)
		padX := mainW*0.5 + padR*0.95
		padZ := mainD * 0.35
		mhspAddCylinderY(ms.trim, padX, 0, padH+0.08, padZ, padR, padR, 8, math.Pi/8.0, true, true, true)
		mhspAddMedicalCrossY(ms.cross, padX, padH+0.12, padZ, padR*0.95, padR*0.26, 0.08)
		for i := 0; i < 4; i++ {
			ang := math.Pi/4.0 + math.Pi*0.5*float64(i)
			lx := padX + padR*0.88*math.Cos(ang)
			lz := padZ + padR*0.88*math.Sin(ang)
			mhspAddCylinderY(ms.light, lx, padH+0.08, padH+0.34, lz, 0.12, 0.09, 6, 0, false, false, true)
		}
	}
}

// mhspBuildAsylum builds a weathered gothic stone-and-brick abandoned sanatorium with
// twin corner turrets, barred arched windows, and sagging pitched roof.
func mhspBuildAsylum(cfg mhspNormalizedOpts, rng *mhspRNG, ms *mhspMeshSet) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	stories := cfg.stories

	// Heavy stepped stone plinth.
	plinthH := math.Min(0.75, H*0.06)
	mhspAddBoxBounds(ms.trim, -W*0.52, 0, -D*0.52, W*0.52, plinthH, D*0.52)

	eaveH := H * 0.74
	roofH := H * 0.26
	bodyW := W * 0.88
	bodyD := D * 0.80

	// Main gothic stone block.
	mhspAddBoxBounds(ms.wall, -bodyW*0.5, plinthH, -bodyD*0.5, bodyW*0.5, eaveH, bodyD*0.5)

	// Vertical gothic buttress piers along front and back facades.
	buttresses := 5
	for i := 0; i < buttresses; i++ {
		bx := -bodyW*0.42 + (bodyW*0.84)*float64(i)/float64(buttresses-1)
		mhspAddBoxBounds(ms.trim, bx-0.28, plinthH, bodyD*0.5, bx+0.28, eaveH*0.92, bodyD*0.5+0.42)
		mhspAddBoxBounds(ms.trim, bx-0.28, plinthH, -bodyD*0.5-0.42, bx+0.28, eaveH*0.92, -bodyD*0.5)
	}

	// Barred gothic windows across all stories.
	floorH := (eaveH - plinthH) / float64(stories)
	winCols := 6
	winW := math.Min(1.15, bodyW/11.0)
	winH := floorH * 0.60
	for s := 0; s < stories; s++ {
		wy := plinthH + (float64(s)+0.52)*floorH
		for c := 0; c < winCols; c++ {
			wx := -bodyW*0.38 + (bodyW*0.76)*float64(c)/float64(winCols-1)
			if s == 0 && math.Abs(wx) < bodyW*0.14 {
				continue
			}
			// Deterministic eerie lit window on occasional cells.
			paneMesh := ms.glass
			if rng.Float64() < 0.14 {
				paneMesh = ms.light
			}
			mhspAddWindowZ(paneMesh, ms.trim, wx, wy, bodyD*0.5, 1, winW, winH, false, true)
			mhspAddWindowZ(ms.glass, ms.trim, wx, wy, -bodyD*0.5, -1, winW, winH, false, true)
			// Pointed gothic arch cap above each window.
			mhspAddBox(ms.trim, wx, wy+winH*0.5+0.20, bodyD*0.5+0.08, winW*0.65, 0.18, 0.16)
		}
	}

	// Twin front corner turrets rising above the eaves with conical gothic roofs.
	turretR := math.Min(W*0.10, D*0.14)
	turretTop := eaveH + roofH*0.62
	spireTop := turretTop + roofH*0.85
	for _, sx := range []float64{-1, 1} {
		tx := sx * (bodyW*0.5 + turretR*0.25)
		tz := bodyD * 0.44
		mhspAddCylinderY(ms.wall, tx, 0, turretTop, tz, turretR, turretR*0.96, cfg.segments, 0, false, true, true)
		// Stone cornice ring.
		mhspAddCylinderY(ms.trim, tx, turretTop-0.25, turretTop+0.10, tz, turretR*1.10, turretR*1.10, cfg.segments, 0, false, true, true)
		// Conical roof + iron finial.
		mhspAddCylinderY(ms.trim, tx, turretTop+0.10, spireTop, tz, turretR*1.16, 0.06, cfg.segments, 0, false, true, true)
		mhspAddCylinderY(ms.trim, tx, spireTop, spireTop+0.9, tz, 0.05, 0.02, 6, 0, false, false, true)
		// Narrow barred slit window on turret front.
		mhspAddWindowZ(ms.glass, ms.trim, tx, turretTop-floorH*0.65, tz+turretR*0.96, 1, turretR*0.45, floorH*0.48, false, true)
	}

	// Sagging pitched gable roof (sag modulated deterministically by seed).
	sag := roofH * (0.14 + rng.Float64()*0.08)
	mhspAddGableRoof(ms.trim, ms.wall, 0, eaveH, 0, bodyW, bodyD, roofH, 0.40, sag, 8)

	// Tall weathered brick chimneys.
	for _, sx := range []float64{-0.28, 0.28} {
		cx := sx * bodyW
		mhspAddBoxBounds(ms.wall, cx-0.55, eaveH, -bodyD*0.18, cx+0.55, H+1.5, -bodyD*0.18+1.1)
		mhspAddBox(ms.trim, cx, H+1.58, -bodyD*0.18+0.55, 1.25, 0.18, 1.25)
	}

	// Gothic stone entrance porch canopy & iron gate.
	if cfg.canopy {
		porchW := math.Min(bodyW*0.28, 5.2)
		porchD := math.Max(2.6, D*0.16)
		porchH := math.Min(floorH*1.25, eaveH-plinthH)
		z0 := bodyD * 0.5
		z1 := z0 + porchD
		mhspAddBoxBounds(ms.trim, -porchW*0.55, 0, z0, porchW*0.55, plinthH, z1+0.4)
		mhspAddBoxBounds(ms.wall, -porchW*0.5, plinthH, z0, -porchW*0.36, plinthH+porchH, z1)
		mhspAddBoxBounds(ms.wall, porchW*0.36, plinthH, z0, porchW*0.5, plinthH+porchH, z1)
		mhspAddBoxBounds(ms.trim, -porchW*0.54, plinthH+porchH, z0, porchW*0.54, plinthH+porchH+0.35, z1+0.15)
		mhspAddGableRoofZ(ms.trim, ms.wall, 0, plinthH+porchH+0.35, z0+porchD*0.5, porchW*1.08, porchD, porchW*0.28, 0.16)
		// Dim porch sconces and weathered red cross plaque.
		for _, sx := range []float64{-1, 1} {
			mhspAddBox(ms.light, sx*porchW*0.43, plinthH+porchH*0.65, z1+0.14, 0.24, 0.36, 0.24)
		}
		mhspAddMedicalCrossZ(ms.cross, 0, plinthH+porchH+0.35+porchW*0.11, z1+0.16, 0.95, 0.26, 0.12)
	} else {
		mhspAddMedicalCrossZ(ms.cross, 0, plinthH+floorH*0.90, bodyD*0.5+0.12, 1.0, 0.28, 0.14)
	}

	// Optional derelict rooftop watch/landing platform with warning beacons.
	if cfg.helipad {
		padR := math.Min(bodyW*0.16, bodyD*0.24)
		mhspAddHelipad(ms, 0, eaveH+roofH*0.55, 0, padR, 1.15)
	}
}

// mhspBuildSciFi builds a sleek white-and-cyan curved futuristic bio-medical clinic with
// holographic cross beacon, glazed atrium, and med-drone landing pad.
func mhspBuildSciFi(cfg mhspNormalizedOpts, rng *mhspRNG, ms *mhspMeshSet) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	stories := cfg.stories

	// Grounded circular/elliptical plaza base.
	baseR := math.Min(W, D) * 0.48
	plinthH := math.Min(0.45, H*0.04)
	mhspAddCylinderY(ms.trim, 0, 0, plinthH, 0, baseR*1.08, baseR*1.04, cfg.segments, 0, false, true, true)

	// Main curved cylindrical bio-medical tower with sweeping cantilevered floor fins.
	towerR := baseR * 0.78
	floorH := (H - plinthH) / float64(stories)

	// Inner white structural core cylinder.
	mhspAddCylinderY(ms.wall, 0, plinthH, H, 0, towerR*0.84, towerR*0.80, cfg.segments, 0, false, false, true)

	// Sweeping curved exterior floor fins, recessed glazed wrap-around bands, and cyan glow strips.
	for s := 0; s < stories; s++ {
		yBot := plinthH + float64(s)*floorH
		yTop := yBot + floorH
		taper := 1.0 - 0.06*float64(s)/float64(math.Max(1, float64(stories-1)))
		rFloor := towerR * taper

		// Panoramic curved glass curtain band.
		mhspAddCylinderY(ms.glass, 0, yBot+floorH*0.16, yTop-floorH*0.16, 0, rFloor*0.96, rFloor*0.95, cfg.segments, 0, false, false, false)

		// Sleek cantilevered white composite floor fin.
		mhspAddCylinderY(ms.wall, 0, yTop-floorH*0.18, yTop, 0, rFloor*1.08, rFloor*1.04, cfg.segments, 0, false, true, true)

		// Glowing cyan emissive ring accent tucked under each floor fin.
		mhspAddCylinderY(ms.light, 0, yTop-floorH*0.23, yTop-floorH*0.18, 0, rFloor*1.03, rFloor*1.03, cfg.segments, 0, false, false, false)
	}

	// Sweeping glazed panoramic atrium projecting forward (+Z).
	atriumR := towerR * 0.68
	atriumH := plinthH + floorH*math.Min(float64(stories), 2.0)
	mhspAddCurvedBand(ms.glass, 0, towerR*0.42, plinthH, atriumH, atriumR*0.86, atriumR, 0.12*math.Pi, 0.88*math.Pi, cfg.segments)
	mhspAddCurvedBand(ms.wall, 0, towerR*0.42, atriumH, atriumH+0.35, atriumR*0.80, atriumR*1.06, 0.08*math.Pi, 0.92*math.Pi, cfg.segments)
	mhspAddCurvedBand(ms.light, 0, towerR*0.42, atriumH-0.10, atriumH, atriumR*0.98, atriumR*1.03, 0.10*math.Pi, 0.90*math.Pi, cfg.segments)

	// Side curved medical wing pods (-X and +X).
	wingW := W * 0.24
	wingH := plinthH + floorH*math.Max(1.0, float64(stories)*0.55)
	for _, sx := range []float64{-1, 1} {
		wx := sx * (towerR*0.72 + wingW*0.32)
		mhspAddBoxBounds(ms.wall, wx-wingW*0.5, plinthH, -D*0.22, wx+wingW*0.5, wingH, D*0.22)
		mhspAddBox(ms.glass, wx, plinthH+(wingH-plinthH)*0.52, D*0.22+0.04, wingW*0.76, (wingH-plinthH)*0.56, 0.08)
		mhspAddBox(ms.light, wx, wingH-0.12, D*0.22+0.08, wingW*0.86, 0.14, 0.12)
	}

	// Cantilevered futuristic med-shuttle arrival canopy (+Z).
	if cfg.canopy {
		canopyW := W * 0.36
		canopyD := math.Max(3.6, D*0.26)
		canopyY := plinthH + math.Min(floorH*1.05, 4.2)
		z0 := towerR*0.42 + atriumR*0.82
		z1 := z0 + canopyD
		mhspAddBoxBounds(ms.wall, -canopyW*0.5, canopyY, z0, canopyW*0.5, canopyY+0.36, z1)
		mhspAddBox(ms.light, 0, canopyY-0.06, z0+canopyD*0.55, canopyW*0.82, 0.10, canopyD*0.55)
		for _, sx := range []float64{-1, 1} {
			mhspAddCylinderY(ms.trim, sx*canopyW*0.42, 0, 0.16, z1-0.65, 0.28, 0.24, 8, 0, false, true, true)
			mhspAddCylinderOriented(ms.trim,
				mhspVec3{sx * canopyW * 0.42, 0.14, z1 - 0.65},
				mhspVec3{sx * canopyW * 0.36, canopyY, z1 - 0.35},
				0.22, 0.16, 8, 0, false, true, true)
		}
	}

	// Holographic cross beacon mounted on a central rooftop emitter spire.
	beaconBaseY := H
	mhspAddCylinderY(ms.trim, 0, beaconBaseY, beaconBaseY+1.2, 0, towerR*0.24, towerR*0.16, cfg.segments, 0, false, false, true)
	mhspAddCylinderY(ms.light, 0, beaconBaseY+1.2, beaconBaseY+1.55, 0, towerR*0.28, towerR*0.28, cfg.segments, 0, false, true, true)
	// Elevated holographic cross (crossed along both X and Z for 360-degree visibility).
	holoSpan := math.Max(2.0, towerR*0.46)
	holoY := beaconBaseY + 1.55 + holoSpan*0.65
	holoYaw := rng.Float64() * 0.35
	mhspAddBoxRotY(ms.cross, 0, holoY, 0, holoSpan, holoSpan*0.28, 0.24, holoYaw)
	mhspAddBoxRotY(ms.cross, 0, holoY, 0, holoSpan*0.28, holoSpan, 0.24, holoYaw)
	mhspAddBoxRotY(ms.cross, 0, holoY, 0, 0.24, holoSpan*0.28, holoSpan, holoYaw)

	// Med-drone landing pad cantilevered on the +X / -Z rooftop sector.
	if cfg.helipad {
		padR := math.Max(2.0, towerR*0.44)
		padAngle := -math.Pi*0.22 + (rng.Float64()-0.5)*0.15
		padX := (towerR * 0.76) * math.Cos(padAngle)
		padZ := (towerR * 0.76) * math.Sin(padAngle)
		padY := H - floorH*0.25
		// Support strut arm from tower to drone pad.
		mhspAddCylinderOriented(ms.trim, mhspVec3{0, padY - 1.1, 0}, mhspVec3{padX, padY, padZ}, 0.42, 0.32, 8, 0, false, true, true)
		// Sleek circular drone pad deck + glowing cyan perimeter ring + cross emblem.
		mhspAddCylinderY(ms.trim, padX, padY, padY+0.32, padZ, padR, padR*0.98, cfg.segments, 0, false, true, true)
		mhspAddCylinderY(ms.light, padX, padY+0.32, padY+0.42, padZ, padR*0.92, padR*0.92, cfg.segments, 0, false, false, true)
		mhspAddCylinderY(ms.wall, padX, padY+0.42, padY+0.46, padZ, padR*0.80, padR*0.80, cfg.segments, 0, false, false, true)
		mhspAddMedicalCrossY(ms.cross, padX, padY+0.50, padZ, padR*0.90, padR*0.24, 0.08)
	}
}

func mhspNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mhspRNG struct {
	state uint64
}

func mhspNewRNG(seed int64) *mhspRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mhspRNG{state: s}
}

func (r *mhspRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhspRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mhspCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mhspCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mhspCleanZero(v[0]), mhspCleanZero(v[1]), mhspCleanZero(v[2])}
}

func mhspIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mhspParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mhspSRGBToLinear(float64(r) / 255.0),
		mhspSRGBToLinear(float64(g) / 255.0),
		mhspSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mhspSRGBToLinear(c float64) float64 {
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

func mhspWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshhospital-*.tmp")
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
