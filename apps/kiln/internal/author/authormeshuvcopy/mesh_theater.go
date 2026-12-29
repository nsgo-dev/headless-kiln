package authormeshuvcopy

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
	mthtDefaultPreset       = "opera"
	mthtDefaultLength       = 24.0
	mthtDefaultWidth        = 18.0
	mthtDefaultHeight       = 16.0
	mthtDefaultTiers        = 3
	mthtDefaultColumns      = 6
	mthtDefaultCurtainOpen  = 0.55
	mthtDefaultSegments     = 20
	mthtDefaultSeed         = int64(1)
	mthtDefaultStoneColor   = "#dfd5c3"
	mthtDefaultRoofColor    = "#4d8c78"
	mthtDefaultCurtainColor = "#8e1b26"
	mthtDefaultGoldColor    = "#d4a843"
	mthtDefaultLightColor   = "#ffd98a"

	mthtMinTiers    = 1
	mthtMaxTiers    = 6
	mthtMinColumns  = 2
	mthtMaxColumns  = 16
	mthtMinSegments = 8
	mthtMaxSegments = 64
)

// MeshTheaterOptions configures BuildMeshTheater and WriteMeshTheaterGLB.
type MeshTheaterOptions struct {
	Preset       string
	Length       float64
	Width        float64
	Height       float64
	Tiers        int
	Columns      int
	CurtainOpen  float64
	Segments     int
	Seed         int64
	StoneColor   string
	RoofColor    string
	CurtainColor string
	GoldColor    string
	LightColor   string
}

// DefaultMeshTheaterOptions returns the default procedural theater landmark generator options.
func DefaultMeshTheaterOptions() MeshTheaterOptions {
	return MeshTheaterOptions{
		Preset:       mthtDefaultPreset,
		Length:       mthtDefaultLength,
		Width:        mthtDefaultWidth,
		Height:       mthtDefaultHeight,
		Tiers:        mthtDefaultTiers,
		Columns:      mthtDefaultColumns,
		CurtainOpen:  mthtDefaultCurtainOpen,
		Segments:     mthtDefaultSegments,
		Seed:         mthtDefaultSeed,
		StoneColor:   mthtDefaultStoneColor,
		RoofColor:    mthtDefaultRoofColor,
		CurtainColor: mthtDefaultCurtainColor,
		GoldColor:    mthtDefaultGoldColor,
		LightColor:   mthtDefaultLightColor,
	}
}

// MeshTheaterReport summarizes a BuildMeshTheater or WriteMeshTheaterGLB run.
type MeshTheaterReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	Tiers       int        `json:"tiers"`
	Columns     int        `json:"columns"`
	CurtainOpen float64    `json:"curtainOpen"`
	Segments    int        `json:"segments"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mthtNormalizedOpts struct {
	preset       string
	length       float64
	width        float64
	height       float64
	tiers        int
	columns      int
	curtainOpen  float64
	segments     int
	seed         int64
	stoneColor   [3]float64
	roofColor    [3]float64
	curtainColor [3]float64
	goldColor    [3]float64
	lightColor   [3]float64
}

func mthtNormalizeOptions(opts MeshTheaterOptions) (mthtNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mthtDefaultPreset
	}
	switch preset {
	case "opera", "globe", "proscenium", "broadway", "concert":
	default:
		return mthtNormalizedOpts{}, fmt.Errorf("gen mesh theater: unsupported preset %q (want opera, globe, proscenium, broadway, or concert)", opts.Preset)
	}

	if !mthtIsFinite(opts.Length) || opts.Length <= 0 {
		return mthtNormalizedOpts{}, fmt.Errorf("gen mesh theater: length must be finite and > 0, got %v", opts.Length)
	}
	if !mthtIsFinite(opts.Width) || opts.Width <= 0 {
		return mthtNormalizedOpts{}, fmt.Errorf("gen mesh theater: width must be finite and > 0, got %v", opts.Width)
	}
	if !mthtIsFinite(opts.Height) || opts.Height <= 0 {
		return mthtNormalizedOpts{}, fmt.Errorf("gen mesh theater: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Tiers < mthtMinTiers || opts.Tiers > mthtMaxTiers {
		return mthtNormalizedOpts{}, fmt.Errorf("gen mesh theater: tiers must be in [%d, %d], got %d", mthtMinTiers, mthtMaxTiers, opts.Tiers)
	}
	if opts.Columns < mthtMinColumns || opts.Columns > mthtMaxColumns {
		return mthtNormalizedOpts{}, fmt.Errorf("gen mesh theater: columns must be in [%d, %d], got %d", mthtMinColumns, mthtMaxColumns, opts.Columns)
	}
	if !mthtIsFinite(opts.CurtainOpen) || opts.CurtainOpen < 0 || opts.CurtainOpen > 1 {
		return mthtNormalizedOpts{}, fmt.Errorf("gen mesh theater: curtain-open must be in [0, 1], got %v", opts.CurtainOpen)
	}
	if opts.Segments < mthtMinSegments || opts.Segments > mthtMaxSegments {
		return mthtNormalizedOpts{}, fmt.Errorf("gen mesh theater: segments must be in [%d, %d], got %d", mthtMinSegments, mthtMaxSegments, opts.Segments)
	}

	parseColor := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		rgb, err := mthtParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return rgb, nil
	}

	stoneColor, err := parseColor(opts.StoneColor, mthtDefaultStoneColor, "stone-color")
	if err != nil {
		return mthtNormalizedOpts{}, err
	}
	roofColor, err := parseColor(opts.RoofColor, mthtDefaultRoofColor, "roof-color")
	if err != nil {
		return mthtNormalizedOpts{}, err
	}
	curtainColor, err := parseColor(opts.CurtainColor, mthtDefaultCurtainColor, "curtain-color")
	if err != nil {
		return mthtNormalizedOpts{}, err
	}
	goldColor, err := parseColor(opts.GoldColor, mthtDefaultGoldColor, "gold-color")
	if err != nil {
		return mthtNormalizedOpts{}, err
	}
	lightColor, err := parseColor(opts.LightColor, mthtDefaultLightColor, "light-color")
	if err != nil {
		return mthtNormalizedOpts{}, err
	}

	return mthtNormalizedOpts{
		preset:       preset,
		length:       opts.Length,
		width:        opts.Width,
		height:       opts.Height,
		tiers:        opts.Tiers,
		columns:      opts.Columns,
		curtainOpen:  opts.CurtainOpen,
		segments:     opts.Segments,
		seed:         opts.Seed,
		stoneColor:   stoneColor,
		roofColor:    roofColor,
		curtainColor: curtainColor,
		goldColor:    goldColor,
		lightColor:   lightColor,
	}, nil
}

type mthtBuckets struct {
	arch   *mthtSubmesh
	roof   *mthtSubmesh
	velvet *mthtSubmesh
	gold   *mthtSubmesh
	lights *mthtSubmesh
}

// BuildMeshTheater constructs a deterministic procedural theater landmark GLB scene model.
func BuildMeshTheater(opts MeshTheaterOptions) (*scenemodel.Built, MeshTheaterReport, error) {
	cfg, err := mthtNormalizeOptions(opts)
	if err != nil {
		return nil, MeshTheaterReport{}, err
	}

	b := mthtBuckets{
		arch:   &mthtSubmesh{},
		roof:   &mthtSubmesh{},
		velvet: &mthtSubmesh{},
		gold:   &mthtSubmesh{},
		lights: &mthtSubmesh{},
	}
	rng := mthtNewRNG(cfg.seed)

	switch cfg.preset {
	case "opera":
		mthtBuildOpera(cfg, rng, b)
	case "globe":
		mthtBuildGlobe(cfg, rng, b)
	case "proscenium":
		mthtBuildProscenium(cfg, rng, b)
	case "broadway":
		mthtBuildBroadway(cfg, rng, b)
	case "concert":
		mthtBuildConcert(cfg, rng, b)
	}

	archRough, archMetal := float32(0.76), float32(0.04)
	roofRough, roofMetal := float32(0.48), float32(0.42)
	goldRough, goldMetal := float32(0.24), float32(0.86)
	switch cfg.preset {
	case "globe":
		archRough, archMetal = 0.84, 0.02
		roofRough, roofMetal = 0.88, 0.02
		goldRough, goldMetal = 0.34, 0.72
	case "proscenium":
		archRough, archMetal = 0.68, 0.05
		roofRough, roofMetal = 0.62, 0.08
		goldRough, goldMetal = 0.22, 0.90
	case "broadway":
		archRough, archMetal = 0.78, 0.04
		roofRough, roofMetal = 0.56, 0.32
		goldRough, goldMetal = 0.26, 0.82
	case "concert":
		archRough, archMetal = 0.36, 0.10
		roofRough, roofMetal = 0.24, 0.18
		goldRough, goldMetal = 0.20, 0.88
	}

	type mthtMatSpec struct {
		sub  *mthtSubmesh
		name string
		mat  scenemodel.Material
	}
	specs := []mthtMatSpec{
		{
			sub:  b.arch,
			name: "theater_architecture",
			mat: scenemodel.Material{
				Name: "theater_architecture",
				BaseColor: math3d.Vec4{
					X: float32(cfg.stoneColor[0]),
					Y: float32(cfg.stoneColor[1]),
					Z: float32(cfg.stoneColor[2]),
					W: 1.0,
				},
				Roughness: archRough,
				Metallic:  archMetal,
			},
		},
		{
			sub:  b.roof,
			name: "theater_roof",
			mat: scenemodel.Material{
				Name: "theater_roof",
				BaseColor: math3d.Vec4{
					X: float32(cfg.roofColor[0]),
					Y: float32(cfg.roofColor[1]),
					Z: float32(cfg.roofColor[2]),
					W: 1.0,
				},
				Roughness: roofRough,
				Metallic:  roofMetal,
			},
		},
		{
			sub:  b.velvet,
			name: "theater_velvet",
			mat: scenemodel.Material{
				Name: "theater_velvet",
				BaseColor: math3d.Vec4{
					X: float32(cfg.curtainColor[0]),
					Y: float32(cfg.curtainColor[1]),
					Z: float32(cfg.curtainColor[2]),
					W: 1.0,
				},
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			sub:  b.gold,
			name: "theater_gold",
			mat: scenemodel.Material{
				Name: "theater_gold",
				BaseColor: math3d.Vec4{
					X: float32(cfg.goldColor[0]),
					Y: float32(cfg.goldColor[1]),
					Z: float32(cfg.goldColor[2]),
					W: 1.0,
				},
				Roughness: goldRough,
				Metallic:  goldMetal,
			},
		},
		{
			sub:  b.lights,
			name: "theater_lights",
			mat: scenemodel.Material{
				Name: "theater_lights",
				BaseColor: math3d.Vec4{
					X: float32(cfg.lightColor[0]),
					Y: float32(cfg.lightColor[1]),
					Z: float32(cfg.lightColor[2]),
					W: 1.0,
				},
				Emissive: math3d.Vec3{
					X: float32(cfg.lightColor[0] * 1.45),
					Y: float32(cfg.lightColor[1] * 1.45),
					Z: float32(cfg.lightColor[2] * 1.45),
				},
				Roughness: 0.18,
				Metallic:  0.05,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   authorwinding.FaceOutward(sp.sub.positions, sp.sub.normals, sp.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("theater")
	if err := root.AddChild(node); err != nil {
		return nil, MeshTheaterReport{}, fmt.Errorf("gen mesh theater: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"theater": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "theater",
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

	rep := MeshTheaterReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		Tiers:       cfg.tiers,
		Columns:     cfg.columns,
		CurtainOpen: cfg.curtainOpen,
		Segments:    cfg.segments,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mthtCleanVec3(bMin),
		BoundsMax:   mthtCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshTheaterGLB generates a procedural theater landmark and writes it atomically to outPath.
func WriteMeshTheaterGLB(outPath string, opts MeshTheaterOptions) (MeshTheaterReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshTheaterReport{}, errors.New("gen mesh theater: output path is required")
	}

	built, rep, err := BuildMeshTheater(opts)
	if err != nil {
		return MeshTheaterReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTheaterReport{}, fmt.Errorf("gen mesh theater: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTheaterReport{}, fmt.Errorf("gen mesh theater: mkdir: %w", err)
	}
	if err := mthtWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTheaterReport{}, fmt.Errorf("gen mesh theater: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mthtSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mthtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mthtSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mthtNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mthtSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mthtVec3 struct {
	x, y, z float64
}

func mthtAdd(a, b mthtVec3) mthtVec3 { return mthtVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mthtSub(a, b mthtVec3) mthtVec3 { return mthtVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mthtScale(a mthtVec3, s float64) mthtVec3 { return mthtVec3{a.x * s, a.y * s, a.z * s} }

func mthtDot(a, b mthtVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mthtCross(a, b mthtVec3) mthtVec3 {
	return mthtVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mthtUnit(a mthtVec3) mthtVec3 {
	nx, ny, nz := mthtNormalize3(a.x, a.y, a.z)
	return mthtVec3{nx, ny, nz}
}

func mthtOrthoBasis(axis mthtVec3) (mthtVec3, mthtVec3, mthtVec3) {
	w := mthtUnit(axis)
	ref := mthtVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mthtVec3{1, 0, 0}
	}
	u := mthtUnit(mthtCross(ref, w))
	v := mthtUnit(mthtCross(w, u))
	return u, v, w
}

// mthtAddOrientedQuad emits a flat quad whose winding is guaranteed to match desiredN.
func mthtAddOrientedQuad(m *mthtSubmesh, a, b, c, d, desiredN mthtVec3, u0, v0, u1, v1 float64) {
	n := mthtUnit(desiredN)
	raw := mthtCross(mthtSub(b, a), mthtSub(c, a))
	if mthtDot(raw, n) < 0 {
		va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
		vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
		vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
		vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
		m.AddTri(va, vd, vc)
		m.AddTri(va, vc, vb)
		return
	}
	va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.AddTri(va, vb, vc)
	m.AddTri(va, vc, vd)
}

// mthtAddBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mthtAddBox(m *mthtSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	mthtAddOrientedQuad(m,
		mthtVec3{x0, y0, z1}, mthtVec3{x1, y0, z1}, mthtVec3{x1, y1, z1}, mthtVec3{x0, y1, z1},
		mthtVec3{0, 0, 1}, 0, 0, sx, sy)
	// -Z back
	mthtAddOrientedQuad(m,
		mthtVec3{x1, y0, z0}, mthtVec3{x0, y0, z0}, mthtVec3{x0, y1, z0}, mthtVec3{x1, y1, z0},
		mthtVec3{0, 0, -1}, 0, 0, sx, sy)
	// +X right
	mthtAddOrientedQuad(m,
		mthtVec3{x1, y0, z1}, mthtVec3{x1, y0, z0}, mthtVec3{x1, y1, z0}, mthtVec3{x1, y1, z1},
		mthtVec3{1, 0, 0}, 0, 0, sz, sy)
	// -X left
	mthtAddOrientedQuad(m,
		mthtVec3{x0, y0, z0}, mthtVec3{x0, y0, z1}, mthtVec3{x0, y1, z1}, mthtVec3{x0, y1, z0},
		mthtVec3{-1, 0, 0}, 0, 0, sz, sy)
	// +Y top
	mthtAddOrientedQuad(m,
		mthtVec3{x0, y1, z1}, mthtVec3{x1, y1, z1}, mthtVec3{x1, y1, z0}, mthtVec3{x0, y1, z0},
		mthtVec3{0, 1, 0}, 0, 0, sx, sz)
	// -Y bottom
	mthtAddOrientedQuad(m,
		mthtVec3{x0, y0, z0}, mthtVec3{x1, y0, z0}, mthtVec3{x1, y0, z1}, mthtVec3{x0, y0, z1},
		mthtVec3{0, -1, 0}, 0, 0, sx, sz)
}

// mthtAddBoxOriented adds an oriented box given center, orthonormal axes (u, v, w), and extents (su, sv, sw).
func mthtAddBoxOriented(m *mthtSubmesh, center, u, v, w mthtVec3, su, sv, sw float64) {
	if su <= 1e-8 || sv <= 1e-8 || sw <= 1e-8 {
		return
	}
	u = mthtUnit(u)
	v = mthtUnit(v)
	w = mthtUnit(w)
	hu, hv, hw := mthtScale(u, su*0.5), mthtScale(v, sv*0.5), mthtScale(w, sw*0.5)

	pt := func(suSign, svSign, swSign float64) mthtVec3 {
		p := center
		p = mthtAdd(p, mthtScale(hu, suSign))
		p = mthtAdd(p, mthtScale(hv, svSign))
		p = mthtAdd(p, mthtScale(hw, swSign))
		return p
	}

	// +w, -w
	mthtAddOrientedQuad(m, pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), w, 0, 0, su, sv)
	mthtAddOrientedQuad(m, pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mthtScale(w, -1), 0, 0, su, sv)
	// +u, -u
	mthtAddOrientedQuad(m, pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), u, 0, 0, sw, sv)
	mthtAddOrientedQuad(m, pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mthtScale(u, -1), 0, 0, sw, sv)
	// +v, -v
	mthtAddOrientedQuad(m, pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), v, 0, 0, su, sw)
	mthtAddOrientedQuad(m, pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mthtScale(v, -1), 0, 0, su, sw)
}

// mthtAddCylinderOriented adds a frustum or prism along p0 -> p1 with outward normals and UVs.
func mthtAddCylinderOriented(m *mthtSubmesh, p0, p1 mthtVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mthtSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mthtOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mthtVec3, rad, angle float64) mthtVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mthtAdd(base, mthtAdd(mthtScale(uAxis, rad*c), mthtScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mthtVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mthtAdd(mthtScale(uAxis, c), mthtScale(vAxis, s))
		return mthtUnit(mthtAdd(mthtScale(radDir, nr), mthtScale(wAxis, nw)))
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
			mthtAddOrientedQuad(m, a, b, c, d, n, u0, 0, u1, 1)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
			if mthtDot(mthtCross(mthtSub(b, a), mthtSub(c, a)), n0) >= 0 {
				m.AddTri(va, vb, vc)
				m.AddTri(va, vc, vd)
			} else {
				m.AddTri(va, vd, vc)
				m.AddTri(va, vc, vb)
			}
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mthtScale(wAxis, -1)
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

type mthtProfilePt struct {
	y float64
	r float64
}

// mthtAddLathe revolves a vertical profile around (cx, cz) along the Y axis.
func mthtAddLathe(m *mthtSubmesh, cx, cz float64, pts []mthtProfilePt, segments int, capBottom, capTop bool) {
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

// mthtAddArchRing builds a semicircular/elliptical arch molding facing along Z centered at (cx, springY, cz).
func mthtAddArchRing(m *mthtSubmesh, cx, springY, cz, rxIn, ryIn, rxOut, ryOut, depth float64, segs int) {
	if segs < 4 || depth <= 1e-6 {
		return
	}
	z0 := cz - depth*0.5
	z1 := cz + depth*0.5
	for i := 0; i < segs; i++ {
		a0 := math.Pi * float64(i) / float64(segs)
		a1 := math.Pi * float64(i+1) / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		in0F := mthtVec3{cx + rxIn*c0, springY + ryIn*s0, z1}
		in1F := mthtVec3{cx + rxIn*c1, springY + ryIn*s1, z1}
		out0F := mthtVec3{cx + rxOut*c0, springY + ryOut*s0, z1}
		out1F := mthtVec3{cx + rxOut*c1, springY + ryOut*s1, z1}

		in0B := mthtVec3{cx + rxIn*c0, springY + ryIn*s0, z0}
		in1B := mthtVec3{cx + rxIn*c1, springY + ryIn*s1, z0}
		out0B := mthtVec3{cx + rxOut*c0, springY + ryOut*s0, z0}
		out1B := mthtVec3{cx + rxOut*c1, springY + ryOut*s1, z0}

		// Front and back faces.
		mthtAddOrientedQuad(m, in0F, out0F, out1F, in1F, mthtVec3{0, 0, 1}, u0, 0, u1, 1)
		mthtAddOrientedQuad(m, out0B, in0B, in1B, out1B, mthtVec3{0, 0, -1}, u0, 0, u1, 1)

		// Outer extrados and inner intrados.
		midA := 0.5 * (a0 + a1)
		nOut := mthtVec3{math.Cos(midA), math.Sin(midA), 0}
		nIn := mthtVec3{-math.Cos(midA), -math.Sin(midA), 0}
		mthtAddOrientedQuad(m, out0B, out0F, out1F, out1B, nOut, u0, 0, u1, 1)
		mthtAddOrientedQuad(m, in0F, in0B, in1B, in1F, nIn, u0, 0, u1, 1)
	}
}

// mthtAddThickSurface builds a closed thickened surface from an (nu+1) x (nv+1) grid of points.
func mthtAddThickSurface(m *mthtSubmesh, grid [][]mthtVec3, thickness float64) {
	rows := len(grid)
	if rows < 2 {
		return
	}
	cols := len(grid[0])
	if cols < 2 {
		return
	}
	halfT := thickness * 0.5

	// Compute smooth per-vertex normals on the grid.
	norms := make([][]mthtVec3, rows)
	top := make([][]mthtVec3, rows)
	bot := make([][]mthtVec3, rows)
	for i := 0; i < rows; i++ {
		norms[i] = make([]mthtVec3, cols)
		top[i] = make([]mthtVec3, cols)
		bot[i] = make([]mthtVec3, cols)
		for j := 0; j < cols; j++ {
			i0, i1 := i-1, i+1
			if i0 < 0 {
				i0 = 0
			}
			if i1 >= rows {
				i1 = rows - 1
			}
			j0, j1 := j-1, j+1
			if j0 < 0 {
				j0 = 0
			}
			if j1 >= cols {
				j1 = cols - 1
			}
			du := mthtSub(grid[i1][j], grid[i0][j])
			dv := mthtSub(grid[i][j1], grid[i][j0])
			n := mthtUnit(mthtCross(du, dv))
			norms[i][j] = n
			top[i][j] = mthtAdd(grid[i][j], mthtScale(n, halfT))
			bot[i][j] = mthtAdd(grid[i][j], mthtScale(n, -halfT))
		}
	}

	// Top and bottom skins.
	for i := 0; i < rows-1; i++ {
		u0 := float64(i) / float64(rows-1)
		u1 := float64(i+1) / float64(rows-1)
		for j := 0; j < cols-1; j++ {
			v0 := float64(j) / float64(cols-1)
			v1 := float64(j+1) / float64(cols-1)
			nAvg := mthtUnit(mthtAdd(mthtAdd(norms[i][j], norms[i+1][j]), mthtAdd(norms[i+1][j+1], norms[i][j+1])))
			mthtAddOrientedQuad(m, top[i][j], top[i+1][j], top[i+1][j+1], top[i][j+1], nAvg, u0, v0, u1, v1)
			mthtAddOrientedQuad(m, bot[i][j], bot[i][j+1], bot[i+1][j+1], bot[i+1][j], mthtScale(nAvg, -1), u0, v0, u1, v1)
		}
	}

	// Perimeter rims so the shell is a closed volume.
	for j := 0; j < cols-1; j++ {
		v0, v1 := float64(j)/float64(cols-1), float64(j+1)/float64(cols-1)
		// i = 0 edge
		eN0 := mthtUnit(mthtCross(mthtSub(top[0][j+1], top[0][j]), norms[0][j]))
		mthtAddOrientedQuad(m, bot[0][j], bot[0][j+1], top[0][j+1], top[0][j], eN0, v0, 0, v1, 1)
		// i = rows-1 edge
		last := rows - 1
		eN1 := mthtUnit(mthtCross(norms[last][j], mthtSub(top[last][j+1], top[last][j])))
		mthtAddOrientedQuad(m, top[last][j], top[last][j+1], bot[last][j+1], bot[last][j], eN1, v0, 0, v1, 1)
	}
	for i := 0; i < rows-1; i++ {
		u0, u1 := float64(i)/float64(rows-1), float64(i+1)/float64(rows-1)
		// j = 0 edge
		eN0 := mthtUnit(mthtCross(norms[i][0], mthtSub(top[i+1][0], top[i][0])))
		mthtAddOrientedQuad(m, top[i][0], top[i+1][0], bot[i+1][0], bot[i][0], eN0, u0, 0, u1, 1)
		// j = cols-1 edge
		last := cols - 1
		eN1 := mthtUnit(mthtCross(mthtSub(top[i+1][last], top[i][last]), norms[i][last]))
		mthtAddOrientedQuad(m, bot[i][last], bot[i+1][last], top[i+1][last], top[i][last], eN1, u0, 0, u1, 1)
	}
}

// mthtAddColumn builds a classical column with square plinth, molded base, shaft, and gilded capital.
func mthtAddColumn(arch, gold *mthtSubmesh, cx, baseY, cz, height, radius float64, segs int) {
	colSegs := segs
	if colSegs > 16 {
		colSegs = 16
	}
	if colSegs < 8 {
		colSegs = 8
	}
	plinthH := height * 0.08
	capH := height * 0.11
	mthtAddBox(arch, cx, baseY+plinthH*0.5, cz, radius*2.6, plinthH, radius*2.6)
	mthtAddCylinderOriented(gold,
		mthtVec3{cx, baseY + plinthH, cz},
		mthtVec3{cx, baseY + plinthH + height*0.04, cz},
		radius*1.25, radius*1.04, colSegs, 0, false, false, true)
	mthtAddCylinderOriented(arch,
		mthtVec3{cx, baseY + plinthH + height*0.03, cz},
		mthtVec3{cx, baseY + height - capH, cz},
		radius, radius*0.88, colSegs, 0, false, false, false)
	mthtAddCylinderOriented(gold,
		mthtVec3{cx, baseY + height - capH, cz},
		mthtVec3{cx, baseY + height - capH*0.32, cz},
		radius*0.92, radius*1.32, colSegs, 0, false, false, true)
	mthtAddBox(gold, cx, baseY+height-capH*0.16, cz, radius*2.75, capH*0.32, radius*2.75)
}

// mthtAddDrapedCurtain generates a pleated velvet stage curtain panel.
func mthtAddDrapedCurtain(m *mthtSubmesh, xLeft, xRight, yBot, yTop, zCenter, pleatDepth, tiePull float64, pleats, vSteps int, leftSide bool) {
	if math.Abs(xRight-xLeft) < 1e-4 || yTop <= yBot {
		return
	}
	uSteps := pleats * 4
	if uSteps < 8 {
		uSteps = 8
	}
	if vSteps < 4 {
		vSteps = 4
	}
	grid := make([][]mthtVec3, uSteps+1)
	for i := 0; i <= uSteps; i++ {
		u := float64(i) / float64(uSteps)
		grid[i] = make([]mthtVec3, vSteps+1)
		for j := 0; j <= vSteps; j++ {
			v := float64(j) / float64(vSteps) // 0 = bottom, 1 = top
			// Smooth pinch near the waist (v ~ 0.36) when parted.
			pinch := math.Exp(-math.Pow((v-0.36)/0.24, 2)) * tiePull
			x := xLeft + (xRight-xLeft)*u
			if leftSide {
				x -= (x - xLeft) * pinch * 0.45
			} else {
				x += (xRight - x) * pinch * 0.45
			}
			y := yBot + (yTop-yBot)*v
			wave := math.Sin(u*float64(pleats)*2.0*math.Pi) * pleatDepth * (0.65 + 0.35*(1.0-v))
			z := zCenter + wave
			grid[i][j] = mthtVec3{x, y, z}
		}
	}
	mthtAddThickSurface(m, grid, math.Max(pleatDepth*0.28, 0.04))
}

// mthtBuildOpera builds a Parisian Beaux-Arts grand opera house (Palais Garnier inspired).
func mthtBuildOpera(cfg mthtNormalizedOpts, rng *mthtRNG, b mthtBuckets) {
	W, H, L := cfg.width, cfg.height, cfg.length
	segs := cfg.segments
	cols := cfg.columns
	if cols < 4 {
		cols = 4
	}

	// 1. Ceremonial front steps & podium plinth (Y = 0..0.11*H).
	plinthH := 0.11 * H
	stepCount := 5
	facadeZ := L * 0.36
	stepDepth := L * 0.14
	for i := 0; i < stepCount; i++ {
		t := float64(i) / float64(stepCount)
		sh := plinthH / float64(stepCount)
		sy := sh*float64(i) + sh*0.5
		sw := W * (0.86 - 0.06*t)
		sd := stepDepth * (1.0 - t*0.78)
		mthtAddBox(b.arch, 0, sy, facadeZ+sd*0.5, sw, sh, sd)
	}
	// Main podium base.
	mthtAddBox(b.arch, 0, plinthH*0.5, -L*0.06, W, plinthH, L*0.86)

	// Flanking ceremonial lamp pedestals at foot of steps.
	for _, sign := range []float64{-1, 1} {
		px := sign * W * 0.41
		pz := facadeZ + stepDepth*0.82
		mthtAddBox(b.arch, px, plinthH*0.55, pz, W*0.075, plinthH*1.1, W*0.075)
		mthtAddCylinderOriented(b.gold,
			mthtVec3{px, plinthH * 1.1, pz},
			mthtVec3{px, plinthH * 2.1, pz},
			W*0.016, W*0.010, 10, 0, false, true, true)
		// Warm globe lantern.
		lampR := W * 0.028
		mthtAddLathe(b.lights, px, pz, []mthtProfilePt{
			{y: plinthH*2.1 - lampR*0.2, r: lampR * 0.45},
			{y: plinthH*2.1 + lampR*0.5, r: lampR},
			{y: plinthH*2.1 + lampR*1.2, r: lampR * 0.85},
			{y: plinthH*2.1 + lampR*1.6, r: 0.001},
		}, 12, true, true)
	}

	// 2. Ground-floor arched entry colonnade (Y = 0.11*H..0.34*H).
	arcadeBot := plinthH
	arcadeTop := 0.34 * H
	arcadeH := arcadeTop - arcadeBot
	arcadeW := W * 0.92
	bayW := arcadeW / float64(cols)
	pierW := bayW * 0.30
	pierD := L * 0.09

	// Recessed lobby wall and warm glowing foyer bays.
	mthtAddBox(b.arch, 0, (arcadeBot+arcadeTop)*0.5, -L*0.08, W*0.94, arcadeH, L*0.76)
	for i := 0; i <= cols; i++ {
		px := -arcadeW*0.5 + float64(i)*bayW
		mthtAddBox(b.arch, px, (arcadeBot+arcadeTop)*0.5, facadeZ-pierD*0.4, pierW, arcadeH, pierD)
	}
	archSegs := segs / 2
	if archSegs < 6 {
		archSegs = 6
	}
	for i := 0; i < cols; i++ {
		bx := -arcadeW*0.5 + (float64(i)+0.5)*bayW
		spanR := (bayW - pierW) * 0.5
		springY := arcadeBot + arcadeH*0.56
		mthtAddArchRing(b.arch, bx, springY, facadeZ-pierD*0.4, spanR, spanR*0.78, spanR+pierW*0.46, spanR*0.78+pierW*0.46, pierD, archSegs)
		// Glowing warm foyer glass behind each arch.
		mthtAddBox(b.lights, bx, arcadeBot+arcadeH*0.45, facadeZ-pierD*0.95, spanR*1.65, arcadeH*0.72, 0.08)
		// Velvet foyer curtain/doorway accent inside center arches.
		if i > 0 && i < cols-1 {
			openGap := spanR * 0.72 * cfg.curtainOpen
			panelW := math.Max(spanR*0.85-openGap, spanR*0.18)
			mthtAddBox(b.velvet, bx-spanR*0.85+panelW*0.5, arcadeBot+arcadeH*0.42, facadeZ-pierD*0.78, panelW, arcadeH*0.66, 0.06)
			mthtAddBox(b.velvet, bx+spanR*0.85-panelW*0.5, arcadeBot+arcadeH*0.42, facadeZ-pierD*0.78, panelW, arcadeH*0.66, 0.06)
		}
	}
	// Ground cornice ledge.
	mthtAddBox(b.arch, 0, arcadeTop+0.015*H, facadeZ-pierD*0.3, W*0.98, 0.03*H, pierD*1.4)
	mthtAddBox(b.gold, 0, arcadeTop+0.031*H, facadeZ-pierD*0.1, W*0.99, 0.008*H, pierD*1.1)

	// 3. Piano nobile paired classical columns & loggia (Y = 0.36*H..0.60*H).
	loggiaBot := arcadeTop + 0.03*H
	loggiaTop := 0.60 * H
	loggiaH := loggiaTop - loggiaBot
	mthtAddBox(b.arch, 0, (loggiaBot+loggiaTop)*0.5, -L*0.09, W*0.90, loggiaH, L*0.74)

	colR := math.Min(bayW*0.11, H*0.026)
	pairOffset := colR * 1.45
	for i := 0; i <= cols; i++ {
		px := -arcadeW*0.5 + float64(i)*bayW
		mthtAddColumn(b.arch, b.gold, px-pairOffset, loggiaBot, facadeZ-pierD*0.32, loggiaH, colR, segs)
		mthtAddColumn(b.arch, b.gold, px+pairOffset, loggiaBot, facadeZ-pierD*0.32, loggiaH, colR, segs)
	}
	// Recessed glowing loggia windows and gilded balustrade.
	for i := 0; i < cols; i++ {
		bx := -arcadeW*0.5 + (float64(i)+0.5)*bayW
		winW := bayW * 0.56
		mthtAddBox(b.lights, bx, loggiaBot+loggiaH*0.48, facadeZ-pierD*0.96, winW, loggiaH*0.64, 0.08)
		mthtAddBox(b.gold, bx, loggiaBot+loggiaH*0.10, facadeZ-pierD*0.55, bayW*0.74, loggiaH*0.16, 0.09)
		// Crimson decorative valance drape at top of loggia.
		mthtAddBox(b.velvet, bx, loggiaBot+loggiaH*0.80, facadeZ-pierD*0.82, winW*0.92, loggiaH*0.12, 0.07)
	}

	// 4. Ornate gilded attic frieze, cornice & parapet (Y = 0.60*H..0.72*H).
	atticBot := loggiaTop
	atticTop := 0.72 * H
	atticH := atticTop - atticBot
	mthtAddBox(b.arch, 0, atticBot+atticH*0.35, facadeZ-pierD*0.55, W*0.98, atticH*0.70, pierD*1.65)
	mthtAddBox(b.gold, 0, atticBot+atticH*0.24, facadeZ+pierD*0.28, W*0.99, atticH*0.22, 0.14)
	mthtAddBox(b.arch, 0, atticTop-0.018*H, facadeZ-pierD*0.45, W*1.02, 0.036*H, pierD*1.9)
	mthtAddBox(b.gold, 0, atticTop+0.004*H, facadeZ+pierD*0.45, W*1.00, 0.012*H, 0.16)

	// Attic sculptural pedestals & crimson medallions.
	medallions := cols
	for i := 0; i < medallions; i++ {
		mx := -arcadeW*0.5 + (float64(i)+0.5)*bayW
		mthtAddBox(b.gold, mx, atticBot+atticH*0.62, facadeZ+pierD*0.32, bayW*0.34, atticH*0.30, 0.12)
		mthtAddCylinderOriented(b.velvet,
			mthtVec3{mx, atticBot + atticH*0.62, facadeZ + pierD*0.34},
			mthtVec3{mx, atticBot + atticH*0.62, facadeZ + pierD*0.46},
			bayW*0.11, bayW*0.10, 12, 0, false, false, true)
	}

	// 5. Rear auditorium roof & stage fly-tower pediment.
	mthtAddBox(b.roof, 0, atticBot+atticH*0.55, -L*0.12, W*0.86, atticH*0.85, L*0.66)
	flyZ := -L * 0.30
	flyH := 0.24 * H
	mthtAddBox(b.arch, 0, atticBot+flyH*0.45, flyZ, W*0.66, flyH*0.90, L*0.28)
	// Stepped triangular pediment crowning the rear fly tower.
	pedSteps := 6
	for i := 0; i < pedSteps; i++ {
		f := float64(i) / float64(pedSteps)
		pw := W * 0.68 * (1.0 - f*0.88)
		ph := (0.09 * H) / float64(pedSteps)
		py := atticBot + flyH*0.90 + ph*(float64(i)+0.5)
		mthtAddBox(b.roof, 0, py, flyZ, pw, ph, L*0.30)
	}
	// Gilded lyre/Apollo crest atop fly-tower pediment.
	crestBaseY := atticBot + flyH*0.90 + 0.09*H
	mthtAddCylinderOriented(b.gold,
		mthtVec3{0, crestBaseY, flyZ + L*0.14},
		mthtVec3{0, crestBaseY + 0.065*H, flyZ + L*0.14},
		W*0.026, W*0.008, 10, 0, false, true, true)

	// 6. Patinated green copper dome with drum, gilded ribs, lantern & golden finial reaching Y = H.
	domeCZ := L * 0.04
	drumBot := atticTop - 0.02*H
	drumTop := 0.78 * H
	domeR := math.Min(W*0.31, L*0.24) * (1.0 + (rng.Float64()-0.5)*0.02)

	// Cylindrical stone drum with warm clerestory windows.
	mthtAddCylinderOriented(b.arch,
		mthtVec3{0, drumBot, domeCZ},
		mthtVec3{0, drumTop, domeCZ},
		domeR*1.04, domeR*1.01, segs, 0, false, false, true)
	windowCount := cfg.tiers*4 + 4
	if windowCount > 24 {
		windowCount = 24
	}
	for i := 0; i < windowCount; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(windowCount)
		wx := (domeR * 1.03) * math.Cos(a)
		wz := domeCZ + (domeR*1.03)*math.Sin(a)
		u := mthtVec3{-math.Sin(a), 0, math.Cos(a)}
		v := mthtVec3{0, 1, 0}
		w := mthtVec3{math.Cos(a), 0, math.Sin(a)}
		mthtAddBoxOriented(b.lights, mthtVec3{wx, (drumBot + drumTop) * 0.5, wz}, u, v, w, domeR*0.18, (drumTop-drumBot)*0.58, 0.14)
	}

	// Patinated copper dome profile.
	domePeakY := 0.935 * H
	domePts := make([]mthtProfilePt, 0, 10)
	domeSteps := 8
	for i := 0; i <= domeSteps; i++ {
		t := float64(i) / float64(domeSteps)
		angle := t * math.Pi * 0.48
		r := domeR * math.Cos(angle)
		if r < domeR*0.14 {
			r = domeR * 0.14
		}
		y := drumTop + (domePeakY-drumTop)*math.Sin(angle)
		domePts = append(domePts, mthtProfilePt{y: y, r: r})
	}
	mthtAddLathe(b.roof, 0, domeCZ, domePts, segs, false, true)

	// Gilded dome ribs & cornice collar.
	mthtAddCylinderOriented(b.gold,
		mthtVec3{0, drumTop - 0.008*H, domeCZ},
		mthtVec3{0, drumTop + 0.008*H, domeCZ},
		domeR*1.06, domeR*1.06, segs, 0, false, true, true)
	ribCount := 8
	for i := 0; i < ribCount; i++ {
		a := 2.0 * math.Pi * float64(i) / float64(ribCount)
		ca, sa := math.Cos(a), math.Sin(a)
		for k := 0; k < len(domePts)-1; k++ {
			p0 := mthtVec3{domePts[k].r * 1.015 * ca, domePts[k].y, domeCZ + domePts[k].r*1.015*sa}
			p1 := mthtVec3{domePts[k+1].r * 1.015 * ca, domePts[k+1].y, domeCZ + domePts[k+1].r*1.015*sa}
			mthtAddCylinderOriented(b.gold, p0, p1, domeR*0.022, domeR*0.018, 6, a, false, true, true)
		}
	}

	// Crown lantern & golden finial reaching exact Y = H.
	mthtAddLathe(b.gold, 0, domeCZ, []mthtProfilePt{
		{y: domePeakY - 0.005*H, r: domeR * 0.17},
		{y: domePeakY + 0.018*H, r: domeR * 0.13},
		{y: domePeakY + 0.030*H, r: domeR * 0.065},
		{y: domePeakY + 0.044*H, r: domeR * 0.085},
		{y: domePeakY + 0.056*H, r: domeR * 0.032},
		{y: H, r: 0.002},
	}, 12, false, true)
}

// mthtBuildGlobe builds an open-air Elizabethan polygonal half-timbered Globe playhouse.
func mthtBuildGlobe(cfg mthtNormalizedOpts, rng *mthtRNG, b mthtBuckets) {
	W, H, L := cfg.width, cfg.height, cfg.length
	sides := cfg.segments
	if sides > 20 {
		sides = 20
	}
	if sides < 12 {
		sides = 12
	}

	outerR := math.Min(W, L) * 0.48
	innerR := outerR * 0.64
	plinthH := 0.06 * H
	wallTop := 0.58 * H
	roofPeakY := 0.72 * H
	tiers := cfg.tiers

	// 1. Grounded polygonal stone plinth ring & yard paving.
	mthtAddCylinderOriented(b.arch,
		mthtVec3{0, 0, 0}, mthtVec3{0, plinthH, 0},
		outerR*1.03, outerR*1.02, sides, 0, true, true, true)

	// 2. Polygonal half-timbered outer wall, interior 3-tier open galleries, and thatched gallery roof.
	tierH := (wallTop - plinthH) / float64(tiers)
	wallThick := (outerR - innerR) * 0.16
	timberThick := math.Max(outerR*0.028, 0.12)

	for s := 0; s < sides; s++ {
		a0 := 2.0 * math.Pi * float64(s) / float64(sides)
		a1 := 2.0 * math.Pi * float64(s+1) / float64(sides)
		aMid := 0.5 * (a0 + a1)
		ca, sa := math.Cos(aMid), math.Sin(aMid)
		u := mthtVec3{-sa, 0, ca}
		v := mthtVec3{0, 1, 0}
		w := mthtVec3{ca, 0, sa}

		chordOut := 2.0 * outerR * math.Sin(math.Pi/float64(sides))
		chordIn := 2.0 * innerR * math.Sin(math.Pi/float64(sides))
		midR := (outerR + innerR) * 0.5
		galleryD := outerR - innerR

		// Outer lime-plaster bay wall.
		wallPos := mthtVec3{ca * (outerR - wallThick*0.5), (plinthH + wallTop) * 0.5, sa * (outerR - wallThick*0.5)}
		mthtAddBoxOriented(b.arch, wallPos, u, v, w, chordOut*1.02, wallTop-plinthH, wallThick)

		// Exterior vertical oak corner post at a0.
		postPos := mthtVec3{math.Cos(a0) * outerR, (plinthH + wallTop) * 0.5, math.Sin(a0) * outerR}
		mthtAddCylinderOriented(b.roof,
			mthtVec3{postPos.x, plinthH, postPos.z},
			mthtVec3{postPos.x, wallTop, postPos.z},
			timberThick*0.75, timberThick*0.72, 6, a0, true, false, true)

		// Stacked interior galleries per tier.
		for t := 0; t < tiers; t++ {
			ty := plinthH + float64(t)*tierH
			// Exterior horizontal half-timber rail.
			mthtAddBoxOriented(b.roof,
				mthtVec3{ca * (outerR + timberThick*0.18), ty + tierH, sa * (outerR + timberThick*0.18)},
				u, v, w, chordOut*1.03, timberThick*0.85, timberThick*0.65)
			// Diagonal timber cross brace on exterior plaster bay.
			if (s+t)%2 == 0 {
				pA := mthtVec3{math.Cos(a0) * (outerR + timberThick*0.15), ty + timberThick*0.5, math.Sin(a0) * (outerR + timberThick*0.15)}
				pB := mthtVec3{math.Cos(a1) * (outerR + timberThick*0.15), ty + tierH - timberThick*0.5, math.Sin(a1) * (outerR + timberThick*0.15)}
				mthtAddCylinderOriented(b.roof, pA, pB, timberThick*0.32, timberThick*0.32, 4, 0, true, true, true)
			}

			// Interior gallery floor slab.
			mthtAddBoxOriented(b.roof,
				mthtVec3{ca * midR, ty + timberThick*0.4, sa * midR},
				u, v, w, (chordOut+chordIn)*0.52, timberThick*0.8, galleryD)

			// Interior gallery balustrade & crimson velvet cloth hanging facing the central yard.
			balPos := mthtVec3{ca * (innerR + timberThick*0.5), ty + tierH*0.24, sa * (innerR + timberThick*0.5)}
			mthtAddBoxOriented(b.roof, balPos, u, v, w, chordIn*0.98, tierH*0.32, timberThick*0.55)
			if t > 0 {
				clothPos := mthtVec3{ca * (innerR - timberThick*0.12), ty + tierH*0.24, sa * (innerR - timberThick*0.12)}
				mthtAddBoxOriented(b.velvet, clothPos, u, v, w, chordIn*0.86, tierH*0.26, 0.06)
			}
			// Interior vertical oak gallery post at a0.
			mthtAddCylinderOriented(b.roof,
				mthtVec3{math.Cos(a0) * innerR, ty, math.Sin(a0) * innerR},
				mthtVec3{math.Cos(a0) * innerR, ty + tierH, math.Sin(a0) * innerR},
				timberThick*0.48, timberThick*0.45, 6, a0, true, true, true)
		}

		// Pitched thatched gallery roof sloping inward over the gallery ring.
		roofMidR := (outerR + innerR) * 0.5
		roofSpan := (outerR - innerR) * 1.24
		roofSlopeY := (wallTop + roofPeakY) * 0.5
		slopeDir := mthtUnit(mthtVec3{-ca * (outerR - innerR), -(roofPeakY - wallTop) * 0.45, -sa * (outerR - innerR)})
		roofUp := mthtUnit(mthtCross(u, slopeDir))
		if roofUp.y < 0 {
			roofUp = mthtScale(roofUp, -1)
		}
		mthtAddBoxOriented(b.roof,
			mthtVec3{ca * roofMidR, roofSlopeY, sa * roofMidR},
			u, roofUp, slopeDir, (chordOut+chordIn)*0.58, timberThick*2.1, roofSpan)
	}

	// 3. Thrust timber stage jutting into the central yard from -Z side.
	stageW := innerR * 1.18
	stageD := innerR * 0.96
	stageH := plinthH + 0.09*H
	stageCZ := -innerR * 0.42
	mthtAddBox(b.roof, 0, stageH*0.5, stageCZ, stageW, stageH, stageD)
	// Stage apron gold trim molding.
	mthtAddBox(b.gold, 0, stageH-0.01*H, stageCZ+stageD*0.5, stageW*1.01, 0.02*H, 0.14)

	// Rear tiring-house wall & discovery-space crimson curtains.
	tiringZ := stageCZ - stageD*0.44
	tiringH := wallTop - stageH
	mthtAddBox(b.arch, 0, stageH+tiringH*0.5, tiringZ, stageW*0.92, tiringH, timberThick*1.6)
	curtW := stageW * 0.44
	openSpan := curtW * 0.46 * cfg.curtainOpen
	mthtAddDrapedCurtain(b.velvet, -curtW*0.5, -openSpan, stageH+0.02*H, stageH+tiringH*0.62, tiringZ+timberThick*1.1, 0.14, cfg.curtainOpen, 4, 6, true)
	mthtAddDrapedCurtain(b.velvet, openSpan, curtW*0.5, stageH+0.02*H, stageH+tiringH*0.62, tiringZ+timberThick*1.1, 0.14, cfg.curtainOpen, 4, 6, false)

	// Twin painted/gilded stage pillars supporting the Heavens canopy.
	heavensY := wallTop - 0.02*H
	pillarR := outerR * 0.036
	for _, sign := range []float64{-1, 1} {
		px := sign * stageW * 0.36
		pz := stageCZ + stageD*0.26
		mthtAddColumn(b.arch, b.gold, px, stageH, pz, heavensY-stageH, pillarR, cfg.segments)
		// Warm stage sconce lantern on each pillar.
		mthtAddBox(b.lights, px, stageH+(heavensY-stageH)*0.55, pz+pillarR*1.5, pillarR*1.4, pillarR*2.0, pillarR*1.4)
	}

	// Heavens canopy roof & stage hut rising above the rear.
	mthtAddBox(b.roof, 0, heavensY+0.025*H, stageCZ-stageD*0.05, stageW*1.04, 0.05*H, stageD*0.92)
	mthtAddBox(b.gold, 0, heavensY-0.002*H, stageCZ+stageD*0.40, stageW*1.04, 0.018*H, 0.12)

	hutBot := heavensY + 0.05*H
	hutTop := 0.80 * H
	hutW := stageW * 0.62
	hutD := stageD * 0.56
	hutZ := stageCZ - stageD*0.20
	mthtAddBox(b.arch, 0, (hutBot+hutTop)*0.5, hutZ, hutW, hutTop-hutBot, hutD)
	// Pitched hut gable roof.
	gableSteps := 5
	for i := 0; i < gableSteps; i++ {
		f := float64(i) / float64(gableSteps)
		gw := hutW * 1.08 * (1.0 - f*0.86)
		gh := (0.065 * H) / float64(gableSteps)
		mthtAddBox(b.roof, 0, hutTop+gh*(float64(i)+0.5), hutZ, gw, gh, hutD*1.08)
	}

	// 4. Tall flagstaff & fluttering crimson pennant reaching exact Y = H.
	poleBaseY := hutTop + 0.06*H
	mthtAddCylinderOriented(b.gold,
		mthtVec3{0, poleBaseY, hutZ},
		mthtVec3{0, H, hutZ},
		outerR*0.015, outerR*0.009, 8, 0, false, true, true)

	// Fluttering flag ribbon surface.
	flagL := outerR * 0.42
	flagH := 0.075 * H
	flagTop := H - 0.015*H
	flagBot := flagTop - flagH
	phase := rng.Float64() * math.Pi * 2.0
	fCols, fRows := 10, 4
	fGrid := make([][]mthtVec3, fCols+1)
	for i := 0; i <= fCols; i++ {
		u := float64(i) / float64(fCols)
		fGrid[i] = make([]mthtVec3, fRows+1)
		taper := 1.0 - 0.35*u
		waveZ := math.Sin(u*math.Pi*2.4+phase) * flagL * 0.12 * u
		for j := 0; j <= fRows; j++ {
			v := float64(j) / float64(fRows)
			yMid := 0.5 * (flagBot + flagTop)
			y := yMid + (v-0.5)*flagH*taper
			fGrid[i][j] = mthtVec3{u * flagL, y, hutZ + waveZ}
		}
	}
	mthtAddThickSurface(b.velvet, fGrid, 0.03)
}

// mthtBuildProscenium builds an interior grand theater stage & auditorium with curved gilded
// proscenium arch, draped crimson velvet curtains, footlights, orchestra pit, and tiered boxes.
func mthtBuildProscenium(cfg mthtNormalizedOpts, rng *mthtRNG, b mthtBuckets) {
	W, H, L := cfg.width, cfg.height, cfg.length
	segs := cfg.segments
	tiers := cfg.tiers
	cols := cfg.columns

	// 1. Auditorium floor slab grounded at Y = 0 and raised stage deck.
	floorH := 0.04 * H
	mthtAddBox(b.arch, 0, floorH*0.5, 0, W, floorH, L)

	proscZ := -L * 0.12
	stageH := 0.14 * H
	stageD := L * 0.38
	stageCZ := proscZ - stageD*0.5
	mthtAddBox(b.roof, 0, stageH*0.5, stageCZ, W*0.92, stageH, stageD)
	// Curved stage apron projecting forward over the orchestra pit.
	apronD := L * 0.09
	mthtAddBox(b.roof, 0, stageH*0.5, proscZ+apronD*0.5, W*0.64, stageH, apronD)

	// 2. Orchestra pit parapet railing & warm pit lights in front of apron.
	pitZ := proscZ + apronD + L*0.09
	pitW := W * 0.58
	mthtAddBox(b.arch, 0, floorH+0.045*H, pitZ, pitW, 0.09*H, 0.24)
	mthtAddBox(b.gold, 0, floorH+0.094*H, pitZ, pitW*1.01, 0.014*H, 0.28)
	// Row of emissive footlights along the front lip of the stage apron.
	footCount := cols + 4
	for i := 0; i < footCount; i++ {
		t := (float64(i) + 0.5) / float64(footCount)
		fx := -W*0.29 + t*W*0.58
		fz := proscZ + apronD - 0.12
		mthtAddBox(b.gold, fx, stageH+0.012*H, fz+0.08, 0.22, 0.024*H, 0.10)
		mthtAddCylinderOriented(b.lights,
			mthtVec3{fx, stageH + 0.005*H, fz},
			mthtVec3{fx, stageH + 0.028*H, fz},
			0.09, 0.06, 8, 0, false, false, true)
	}

	// 3. Monumental curved gilded proscenium wall & arch reaching Y = H.
	wallThick := L * 0.055
	openW := W * 0.56
	sideWallW := (W - openW) * 0.5
	springY := stageH + 0.42*H
	archRy := 0.26 * H
	archTopY := springY + archRy
	// Left & right proscenium piers.
	for _, sign := range []float64{-1, 1} {
		px := sign * (openW*0.5 + sideWallW*0.5)
		mthtAddBox(b.arch, px, H*0.5, proscZ, sideWallW, H, wallThick)
		// Fluted classical pilasters framing the proscenium opening.
		mthtAddColumn(b.arch, b.gold, sign*(openW*0.5+sideWallW*0.22), stageH, proscZ+wallThick*0.52, archTopY-stageH, math.Min(sideWallW*0.14, 0.36), segs)
	}
	// Upper spandrel header above arch to Y = H.
	headerBot := archTopY + 0.03*H
	if headerBot < H-0.04*H {
		mthtAddBox(b.arch, 0, (headerBot+H)*0.5, proscZ, W, H-headerBot, wallThick)
	}
	// Crown gilded cornice & central cartouche crest at Y = H.
	mthtAddBox(b.gold, 0, H-0.025*H, proscZ+wallThick*0.42, W*1.01, 0.05*H, wallThick*0.45)
	mthtAddCylinderOriented(b.gold,
		mthtVec3{0, archTopY + 0.02*H, proscZ + wallThick*0.35},
		mthtVec3{0, archTopY + 0.02*H, proscZ + wallThick*0.72},
		W*0.055, W*0.042, 12, 0, false, false, true)

	// Deeply molded gilded proscenium arch ring.
	mthtAddArchRing(b.gold, 0, springY, proscZ+wallThick*0.28,
		openW*0.50, archRy,
		openW*0.50+W*0.045, archRy+0.045*H,
		wallThick*0.75, segs)

	// 4. Draped crimson velvet stage curtains (responsive to curtainOpen).
	curtZ := proscZ - wallThick*0.32
	curtTop := springY + archRy*0.86
	curtBot := stageH + 0.01*H
	// Upper pelmet valance across full stage opening.
	mthtAddDrapedCurtain(b.velvet, -openW*0.52, openW*0.52, curtTop-0.11*H, curtTop+0.02*H, curtZ+0.12, 0.16, 0.0, 10, 4, true)
	mthtAddBox(b.gold, 0, curtTop-0.11*H, curtZ+0.26, openW*1.02, 0.015*H, 0.08)

	// Left & right parting velvet curtain panels.
	halfOpen := openW * 0.44 * cfg.curtainOpen
	leftEnd := -halfOpen
	rightStart := halfOpen
	if leftEnd < -openW*0.42 {
		leftEnd = -openW * 0.42
	}
	if rightStart > openW*0.42 {
		rightStart = openW * 0.42
	}
	pleatDepth := 0.16 + rng.Float64()*0.04
	mthtAddDrapedCurtain(b.velvet, -openW*0.50, leftEnd, curtBot, curtTop, curtZ, pleatDepth, cfg.curtainOpen, 7, 8, true)
	mthtAddDrapedCurtain(b.velvet, rightStart, openW*0.50, curtBot, curtTop, curtZ, pleatDepth, cfg.curtainOpen, 7, 8, false)

	// Rear stage cyclorama backdrop & warm stage top wash.
	mthtAddBox(b.arch, 0, stageH+(H-stageH)*0.45, -L*0.48, W*0.86, (H-stageH)*0.90, 0.25)
	mthtAddBox(b.lights, 0, curtTop-0.02*H, proscZ-stageD*0.35, openW*0.65, 0.03*H, 0.24)

	// 5. Tiered red-velvet seating boxes along left & right auditorium walls.
	audZStart := pitZ + 0.4
	audZEnd := L * 0.48
	audLen := audZEnd - audZStart
	boxD := W * 0.15
	boxH := (H * 0.72) / float64(tiers)
	for _, sign := range []float64{-1, 1} {
		wallX := sign * (W*0.5 - 0.18)
		mthtAddBox(b.arch, wallX, H*0.46, (audZStart+audZEnd)*0.5, 0.36, H*0.92, audLen)
		for t := 0; t < tiers; t++ {
			ty := floorH + 0.12*H + float64(t)*boxH
			boxX := sign * (W*0.5 - boxD*0.5 - 0.20)
			// Box deck & gilded curved-look parapet fascia.
			mthtAddBox(b.arch, boxX, ty, (audZStart+audZEnd)*0.5, boxD, 0.18, audLen*0.92)
			frontX := sign * (W*0.5 - boxD - 0.20)
			mthtAddBox(b.gold, frontX, ty+boxH*0.22, (audZStart+audZEnd)*0.5, 0.16, boxH*0.38, audLen*0.92)
			mthtAddBox(b.velvet, frontX-sign*0.09, ty+boxH*0.24, (audZStart+audZEnd)*0.5, 0.08, boxH*0.26, audLen*0.88)
			// Warm wall sconce lamps between box bays.
			for k := 0; k < 3; k++ {
				sz := audZStart + audLen*(float64(k)+0.5)/3.0
				mthtAddBox(b.lights, frontX-sign*0.14, ty+boxH*0.52, sz, 0.12, 0.24, 0.14)
			}
		}
	}

	// 6. Orchestra red-velvet seating rows in the auditorium floor.
	rowCount := 6
	seatW := W * 0.56
	for r := 0; r < rowCount; r++ {
		f := float64(r) / float64(rowCount)
		rz := audZStart + 0.6 + f*(audLen-1.2)
		ry := floorH + f*0.06*H
		// Stepped riser + continuous cushioned velvet bench/row + backrest.
		mthtAddBox(b.arch, 0, ry*0.5+floorH*0.5, rz, seatW*1.04, ry-floorH+0.08, audLen/float64(rowCount)*0.85)
		mthtAddBox(b.velvet, 0, ry+0.26, rz, seatW, 0.28, 0.46)
		mthtAddBox(b.velvet, 0, ry+0.62, rz+0.22, seatW, 0.54, 0.14)
		mthtAddBox(b.gold, 0, ry+0.90, rz+0.22, seatW, 0.05, 0.16)
	}
}

// mthtBuildBroadway builds a historic brick-and-terracotta Broadway playhouse with glowing
// illuminated marquee canopy, vertical blade sign, fire-escape balcony, and poster cases.
func mthtBuildBroadway(cfg mthtNormalizedOpts, rng *mthtRNG, b mthtBuckets) {
	W, H, L := cfg.width, cfg.height, cfg.length
	cols := cfg.columns
	tiers := cfg.tiers

	// 1. Main brick-and-terracotta playhouse building massing grounded at Y = 0.
	facadeZ := L * 0.36
	bodyD := L * 0.82
	bodyCZ := facadeZ - bodyD*0.5
	parapetY := 0.94 * H

	mthtAddBox(b.arch, 0, parapetY*0.5, bodyCZ, W, parapetY, bodyD)
	// Dark flat roof deck & rear fly-house cap.
	mthtAddBox(b.roof, 0, parapetY+0.012*H, bodyCZ, W*0.94, 0.024*H, bodyD*0.94)
	// Ornate gilded terracotta cornice & central playhouse parapet crest reaching exact Y = H.
	mthtAddBox(b.arch, 0, parapetY-0.02*H, facadeZ+0.18, W*1.03, 0.045*H, 0.65)
	mthtAddBox(b.gold, 0, parapetY+0.008*H, facadeZ+0.32, W*1.04, 0.018*H, 0.28)
	mthtAddBox(b.arch, 0, parapetY+(H-parapetY)*0.45, facadeZ+0.08, W*0.44, (H-parapetY)*0.90, 0.42)
	mthtAddBox(b.gold, 0, H-0.008*H, facadeZ+0.12, W*0.46, 0.016*H, 0.48)

	// 2. Facade terracotta pilasters & glowing arched upper auditorium windows.
	bayW := (W * 0.90) / float64(cols)
	upperBot := 0.36 * H
	upperTop := parapetY - 0.06*H
	for i := 0; i <= cols; i++ {
		px := -W*0.45 + float64(i)*bayW
		mthtAddBox(b.arch, px, (upperBot+upperTop)*0.5, facadeZ+0.14, bayW*0.18, upperTop-upperBot, 0.30)
		mthtAddBox(b.gold, px, upperTop-0.02*H, facadeZ+0.18, bayW*0.24, 0.03*H, 0.34)
	}
	for i := 0; i < cols; i++ {
		bx := -W*0.45 + (float64(i)+0.5)*bayW
		winW := bayW * 0.52
		for t := 0; t < tiers; t++ {
			wy := upperBot + (upperTop-upperBot)*(float64(t)+0.5)/float64(tiers)
			wh := (upperTop - upperBot) / float64(tiers) * 0.56
			mthtAddBox(b.lights, bx, wy, facadeZ+0.04, winW, wh, 0.10)
			mthtAddBox(b.gold, bx, wy-wh*0.54, facadeZ+0.14, winW*1.12, 0.09, 0.22)
		}
	}

	// 3. Glowing illuminated marquee canopy cantilevered over the street entrance.
	marqBot := 0.22 * H
	marqH := 0.11 * H
	marqY := marqBot + marqH*0.5
	marqW := W * 0.72
	marqProj := L * 0.16
	marqCZ := facadeZ + marqProj*0.5

	// Metal marquee structural frame & crimson soffit ceiling.
	mthtAddBox(b.gold, 0, marqY, marqCZ, marqW, marqH, marqProj)
	mthtAddBox(b.velvet, 0, marqBot-0.01, marqCZ, marqW*0.92, 0.06, marqProj*0.90)
	// Glowing reader boards on front and both sides.
	mthtAddBox(b.lights, 0, marqY, facadeZ+marqProj+0.03, marqW*0.92, marqH*0.66, 0.08)
	for _, sign := range []float64{-1, 1} {
		mthtAddBox(b.lights, sign*(marqW*0.5+0.03), marqY, marqCZ, 0.08, marqH*0.66, marqProj*0.86)
	}
	// Emissive chaser bulbs along marquee top & bottom front edges.
	bulbCount := 14
	for i := 0; i < bulbCount; i++ {
		bx := -marqW*0.46 + (marqW*0.92)*float64(i)/float64(bulbCount-1)
		mthtAddCylinderOriented(b.lights,
			mthtVec3{bx, marqBot + marqH*0.90, facadeZ + marqProj + 0.04},
			mthtVec3{bx, marqBot + marqH*0.90, facadeZ + marqProj + 0.14},
			0.07, 0.05, 6, 0, false, false, true)
		mthtAddCylinderOriented(b.lights,
			mthtVec3{bx, marqBot + marqH*0.10, facadeZ + marqProj + 0.04},
			mthtVec3{bx, marqBot + marqH*0.10, facadeZ + marqProj + 0.14},
			0.07, 0.05, 6, 0, false, false, true)
	}
	// Diagonal tension tie-rods anchoring the marquee to the facade.
	for _, sign := range []float64{-1, 1} {
		rx := sign * marqW * 0.36
		mthtAddCylinderOriented(b.gold,
			mthtVec3{rx, marqBot + marqH, facadeZ + marqProj*0.85},
			mthtVec3{rx, marqBot + marqH + 0.12*H, facadeZ},
			0.05, 0.05, 6, 0, false, true, true)
	}

	// Vertical illuminated Broadway blade sign on the right side of the facade.
	bladeX := W * 0.34
	bladeBot := marqBot + marqH + 0.04*H
	bladeTop := parapetY - 0.04*H
	mthtAddBox(b.gold, bladeX, (bladeBot+bladeTop)*0.5, facadeZ+marqProj*0.42, 0.34, bladeTop-bladeBot, marqProj*0.65)
	mthtAddBox(b.lights, bladeX, (bladeBot+bladeTop)*0.5, facadeZ+marqProj*0.42, 0.40, (bladeTop-bladeBot)*0.88, marqProj*0.44)

	// 4. Street-level lobby entrance, brass ticket booth & illuminated poster cases.
	entryH := marqBot * 0.88
	mthtAddBox(b.lights, 0, entryH*0.5, facadeZ+0.02, marqW*0.58, entryH*0.86, 0.08)
	// Velvet-draped entrance doors (controlled by curtainOpen).
	doorGap := marqW * 0.16 * cfg.curtainOpen
	mthtAddBox(b.velvet, -doorGap-marqW*0.09, entryH*0.46, facadeZ+0.09, marqW*0.16, entryH*0.78, 0.08)
	mthtAddBox(b.velvet, doorGap+marqW*0.09, entryH*0.46, facadeZ+0.09, marqW*0.16, entryH*0.78, 0.08)
	// Central brass ticket booth.
	mthtAddBox(b.gold, 0, entryH*0.32, facadeZ+marqProj*0.36, 1.15, entryH*0.64, 0.95)
	mthtAddBox(b.lights, 0, entryH*0.46, facadeZ+marqProj*0.36, 1.22, entryH*0.28, 0.80)

	// Illuminated poster cases flanking the lobby.
	for _, sign := range []float64{-1, 1} {
		for k := 0; k < 2; k++ {
			cx := sign * (marqW*0.38 + float64(k)*W*0.085)
			if math.Abs(cx) > W*0.46 {
				continue
			}
			caseW := W * 0.062
			caseH := entryH * 0.60
			mthtAddBox(b.gold, cx, entryH*0.50, facadeZ+0.08, caseW, caseH, 0.14)
			mthtAddBox(b.velvet, cx, entryH*0.50, facadeZ+0.14, caseW*0.82, caseH*0.84, 0.05)
			mthtAddBox(b.lights, cx, entryH*0.50+caseH*0.45, facadeZ+0.18, caseW*0.86, 0.08, 0.10)
		}
	}

	// 5. Exterior iron fire-escape balconies & zigzag stairs on the left facade bay.
	feX := -W * 0.28
	feW := W * 0.26
	feD := 0.95 + rng.Float64()*0.15
	for t := 0; t < tiers; t++ {
		by := upperBot + (upperTop-upperBot)*(float64(t)+0.22)/float64(tiers)
		// Balcony grating platform & railing.
		mthtAddBox(b.roof, feX, by, facadeZ+feD*0.5, feW, 0.10, feD)
		mthtAddBox(b.roof, feX, by+0.92, facadeZ+feD, feW, 0.07, 0.07)
		for p := 0; p < 5; p++ {
			px := feX - feW*0.46 + feW*0.92*float64(p)/4.0
			mthtAddCylinderOriented(b.roof,
				mthtVec3{px, by, facadeZ + feD},
				mthtVec3{px, by + 0.92, facadeZ + feD},
				0.035, 0.035, 6, 0, false, false, true)
		}
		// Diagonal zigzag stair flight to the next balcony tier.
		if t < tiers-1 {
			nextY := upperBot + (upperTop-upperBot)*(float64(t+1)+0.22)/float64(tiers)
			x0, x1 := feX-feW*0.36, feX+feW*0.36
			if t%2 == 1 {
				x0, x1 = x1, x0
			}
			mthtAddCylinderOriented(b.roof,
				mthtVec3{x0, by, facadeZ + feD*0.75},
				mthtVec3{x1, nextY, facadeZ + feD*0.75},
				0.08, 0.08, 6, 0, true, true, true)
		}
	}
}

// mthtBuildConcert builds a sculptural modern white-sail/ribbon acoustic concert hall
// over a reflective stepped plaza with a warm glass foyer.
func mthtBuildConcert(cfg mthtNormalizedOpts, rng *mthtRNG, b mthtBuckets) {
	W, H, L := cfg.width, cfg.height, cfg.length
	segs := cfg.segments
	tiers := cfg.tiers
	cols := cfg.columns

	// 1. Reflective stepped plaza & grand approach stairs grounded at Y = 0.
	plazaH := 0.10 * H
	stepCount := 4
	for i := 0; i < stepCount; i++ {
		f := float64(i) / float64(stepCount)
		sh := plazaH / float64(stepCount)
		sy := sh*float64(i) + sh*0.5
		sw := W * (1.0 - 0.06*f)
		sl := L * (1.0 - 0.08*f)
		mthtAddBox(b.roof, 0, sy, 0, sw, sh, sl)
		// Subtle warm recessed step-edge light strip on the front approach.
		mthtAddBox(b.lights, 0, sh*float64(i+1)-0.02, sl*0.5+0.02, sw*0.76, 0.035, 0.04)
	}

	// Plaza bollard lamps flanking the grand entrance.
	for _, sign := range []float64{-1, 1} {
		for k := 0; k < 3; k++ {
			bx := sign * W * 0.42
			bz := L*0.24 + float64(k)*L*0.09
			mthtAddCylinderOriented(b.gold,
				mthtVec3{bx, plazaH, bz},
				mthtVec3{bx, plazaH + 0.045*H, bz},
				0.09, 0.08, 8, 0, false, true, false)
			mthtAddCylinderOriented(b.lights,
				mthtVec3{bx, plazaH + 0.045*H, bz},
				mthtVec3{bx, plazaH + 0.062*H, bz},
				0.085, 0.085, 8, 0, false, false, true)
		}
	}

	// 2. Warm glazed foyer curtain wall & crimson velvet acoustic inner chamber core.
	foyerTop := 0.44 * H
	foyerW := W * 0.68
	foyerD := L * 0.56
	mthtAddBox(b.lights, 0, (plazaH+foyerTop)*0.5, 0.02*L, foyerW, foyerTop-plazaH, foyerD)
	// Inner crimson velvet acoustic auditorium core visible through/within the foyer.
	mthtAddCylinderOriented(b.velvet,
		mthtVec3{0, plazaH + 0.02*H, -0.02 * L},
		mthtVec3{0, foyerTop * 0.92, -0.02 * L},
		math.Min(foyerW, foyerD)*0.36, math.Min(foyerW, foyerD)*0.30, segs, 0, false, false, true)

	// Slender gilded curtain-wall mullions along the front and back glass facades.
	for i := 0; i <= cols; i++ {
		mx := -foyerW*0.5 + foyerW*float64(i)/float64(cols)
		mthtAddCylinderOriented(b.gold,
			mthtVec3{mx, plazaH, foyerD*0.5 + 0.02*L + 0.06},
			mthtVec3{mx, foyerTop, foyerD*0.5 + 0.02*L + 0.06},
			0.065, 0.065, 6, 0, false, true, true)
		mthtAddCylinderOriented(b.gold,
			mthtVec3{mx, plazaH, -foyerD*0.5 + 0.02*L - 0.06},
			mthtVec3{mx, foyerTop, -foyerD*0.5 + 0.02*L - 0.06},
			0.065, 0.065, 6, 0, false, true, true)
	}
	// Horizontal gilded transom bar.
	mthtAddBox(b.gold, 0, (plazaH+foyerTop)*0.52, foyerD*0.5+0.02*L+0.07, foyerW*1.01, 0.12, 0.14)

	// 3. Sculptural white-sail / ribbon acoustic shells soaring to exact Y = H.
	shellCount := tiers + 1
	if shellCount < 3 {
		shellCount = 3
	}
	uSteps := segs
	vSteps := segs / 2
	if vSteps < 8 {
		vSteps = 8
	}
	shellThick := math.Max(H*0.026, 0.24)
	twistSeed := (rng.Float64() - 0.5) * 0.14

	for s := 0; s < shellCount; s++ {
		// Stagger overlapping sails along Z with the central/main sail reaching Y = H.
		ft := float64(s) / float64(shellCount-1)
		zCenter := -L*0.26 + ft*L*0.52
		// Bell-shaped height profile so the dominant sail hits exact H (accounting for half thickness).
		peakScale := 0.72 + 0.28*math.Sin(ft*math.Pi*0.85+0.25)
		if s == shellCount/2 {
			peakScale = 1.0
		}
		shellH := (H - shellThick*0.5) * peakScale
		spanX := W * (0.42 + 0.06*math.Sin(ft*math.Pi))
		sailLen := L * (0.34 - 0.03*math.Abs(ft-0.5))
		leanZ := (0.14 + 0.08*cfg.curtainOpen + twistSeed) * sailLen

		grid := make([][]mthtVec3, uSteps+1)
		for i := 0; i <= uSteps; i++ {
			u := float64(i) / float64(uSteps) // 0..1 across arch span (-X to +X)
			ang := u * math.Pi
			grid[i] = make([]mthtVec3, vSteps+1)
			for j := 0; j <= vSteps; j++ {
				v := float64(j) / float64(vSteps) // 0 = rear base, 1 = soaring front crest
				// Taper span gently toward the soaring crest.
				flare := 0.84 + 0.22*math.Sin(v*math.Pi*0.75)
				x := -math.Cos(ang) * spanX * flare
				// Parabolic-sine vault rising toward the front edge.
				archRise := math.Pow(math.Sin(ang), 0.85)
				crestLift := 0.54 + 0.46*math.Pow(v, 0.78)
				y := plazaH + (shellH-plazaH)*archRise*crestLift
				if y < plazaH {
					y = plazaH
				}
				// Sweeping forward ribbon curvature along Z.
				z := zCenter + (v-0.5)*sailLen + leanZ*archRise*v
				grid[i][j] = mthtVec3{x, y, z}
			}
		}
		mthtAddThickSurface(b.arch, grid, shellThick)

		// Gilded structural edge rib tracing the leading crest (j = vSteps) of each sail.
		for i := 0; i < uSteps; i++ {
			p0 := grid[i][vSteps]
			p1 := grid[i+1][vSteps]
			mthtAddCylinderOriented(b.gold, p0, p1, shellThick*0.36, shellThick*0.36, 6, 0, false, true, true)
		}
	}
}

func mthtNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mthtRNG struct {
	state uint64
}

func mthtNewRNG(seed int64) *mthtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mthtRNG{state: s}
}

func (r *mthtRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mthtRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mthtCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mthtCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mthtCleanZero(v[0]), mthtCleanZero(v[1]), mthtCleanZero(v[2])}
}

func mthtIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mthtParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mthtSRGBToLinear(float64(r) / 255.0),
		mthtSRGBToLinear(float64(g) / 255.0),
		mthtSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mthtSRGBToLinear(c float64) float64 {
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

func mthtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtheater-*.tmp")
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
