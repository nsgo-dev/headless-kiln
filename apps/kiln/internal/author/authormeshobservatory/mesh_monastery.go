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
	mmnsDefaultPreset      = "abbey"
	mmnsDefaultWidth       = 18.0
	mmnsDefaultDepth       = 18.0
	mmnsDefaultWallHeight  = 4.6
	mmnsDefaultTowerHeight = 14.5
	mmnsDefaultBays        = 5
	mmnsDefaultRoofPitch   = 32.0
	mmnsDefaultSegments    = 16
	mmnsDefaultSeed        = int64(1)

	mmnsMinBays      = 2
	mmnsMaxBays      = 10
	mmnsMinRoofPitch = 10.0
	mmnsMaxRoofPitch = 60.0
	mmnsMinSegments  = 8
	mmnsMaxSegments  = 48
)

// MeshMonasteryOptions configures BuildMeshMonastery and WriteMeshMonasteryGLB.
type MeshMonasteryOptions struct {
	Preset      string
	Width       float64
	Depth       float64
	WallHeight  float64
	TowerHeight float64
	Bays        int
	RoofPitch   float64
	Segments    int
	Seed        int64
	WallColor   string
	RoofColor   string
	TrimColor   string
	WoodColor   string
	AccentColor string
}

// DefaultMeshMonasteryOptions returns the default procedural monastery landmark generator options.
func DefaultMeshMonasteryOptions() MeshMonasteryOptions {
	return MeshMonasteryOptions{
		Preset:      mmnsDefaultPreset,
		Width:       mmnsDefaultWidth,
		Depth:       mmnsDefaultDepth,
		WallHeight:  mmnsDefaultWallHeight,
		TowerHeight: mmnsDefaultTowerHeight,
		Bays:        mmnsDefaultBays,
		RoofPitch:   mmnsDefaultRoofPitch,
		Segments:    mmnsDefaultSegments,
		Seed:        mmnsDefaultSeed,
	}
}

// MeshMonasteryReport summarizes a BuildMeshMonastery or WriteMeshMonasteryGLB run.
type MeshMonasteryReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	WallHeight  float64    `json:"wallHeight"`
	TowerHeight float64    `json:"towerHeight"`
	Bays        int        `json:"bays"`
	RoofPitch   float64    `json:"roofPitch"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mmnsPalette struct {
	wall   string
	roof   string
	trim   string
	wood   string
	accent string
}

func mmnsPresetPalette(preset string) mmnsPalette {
	switch preset {
	case "tibetan":
		return mmnsPalette{
			wall:   "#ebe6dc",
			roof:   "#d4a634",
			trim:   "#7c2420",
			wood:   "#3e2618",
			accent: "#c89d32",
		}
	case "zen":
		return mmnsPalette{
			wall:   "#dfd7c8",
			roof:   "#333940",
			trim:   "#7d7c76",
			wood:   "#66432a",
			accent: "#c8c2b4",
		}
	case "meteora":
		return mmnsPalette{
			wall:   "#cbbca4",
			roof:   "#a64b34",
			trim:   "#787168",
			wood:   "#5c3d26",
			accent: "#c9a44c",
		}
	case "ruined":
		return mmnsPalette{
			wall:   "#8a877e",
			roof:   "#525860",
			trim:   "#6d6b62",
			wood:   "#4f3d2c",
			accent: "#5b6e44",
		}
	default: // abbey
		return mmnsPalette{
			wall:   "#c8bfa8",
			roof:   "#9e4a36",
			trim:   "#948c7a",
			wood:   "#5e3f28",
			accent: "#b59b52",
		}
	}
}

type mmnsNormalizedOpts struct {
	preset      string
	width       float64
	depth       float64
	wallHeight  float64
	towerHeight float64
	bays        int
	roofPitch   float64
	segments    int
	seed        int64
	wallColor   [3]float64
	roofColor   [3]float64
	trimColor   [3]float64
	woodColor   [3]float64
	accentColor [3]float64
}

func mmnsNormalizeOptions(opts MeshMonasteryOptions) (mmnsNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mmnsDefaultPreset
	}
	switch preset {
	case "abbey", "tibetan", "zen", "meteora", "ruined":
	default:
		return mmnsNormalizedOpts{}, fmt.Errorf("gen mesh monastery: unsupported preset %q (want abbey, tibetan, zen, meteora, or ruined)", opts.Preset)
	}

	if !mmnsIsFinite(opts.Width) || opts.Width <= 0 {
		return mmnsNormalizedOpts{}, fmt.Errorf("gen mesh monastery: width must be finite and > 0, got %v", opts.Width)
	}
	if !mmnsIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mmnsNormalizedOpts{}, fmt.Errorf("gen mesh monastery: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mmnsIsFinite(opts.WallHeight) || opts.WallHeight <= 0 {
		return mmnsNormalizedOpts{}, fmt.Errorf("gen mesh monastery: wall-height must be finite and > 0, got %v", opts.WallHeight)
	}
	if !mmnsIsFinite(opts.TowerHeight) || opts.TowerHeight <= 0 {
		return mmnsNormalizedOpts{}, fmt.Errorf("gen mesh monastery: tower-height must be finite and > 0, got %v", opts.TowerHeight)
	}
	if opts.Bays < mmnsMinBays || opts.Bays > mmnsMaxBays {
		return mmnsNormalizedOpts{}, fmt.Errorf("gen mesh monastery: bays must be in [%d, %d], got %d", mmnsMinBays, mmnsMaxBays, opts.Bays)
	}
	if !mmnsIsFinite(opts.RoofPitch) || opts.RoofPitch < mmnsMinRoofPitch || opts.RoofPitch > mmnsMaxRoofPitch {
		return mmnsNormalizedOpts{}, fmt.Errorf("gen mesh monastery: roof-pitch must be in [%.0f, %.0f], got %v", mmnsMinRoofPitch, mmnsMaxRoofPitch, opts.RoofPitch)
	}
	if opts.Segments < mmnsMinSegments || opts.Segments > mmnsMaxSegments {
		return mmnsNormalizedOpts{}, fmt.Errorf("gen mesh monastery: segments must be in [%d, %d], got %d", mmnsMinSegments, mmnsMaxSegments, opts.Segments)
	}

	pal := mmnsPresetPalette(preset)
	resolveColor := func(raw, fallback, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mmnsParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	wallColor, err := resolveColor(opts.WallColor, pal.wall, "wall-color")
	if err != nil {
		return mmnsNormalizedOpts{}, err
	}
	roofColor, err := resolveColor(opts.RoofColor, pal.roof, "roof-color")
	if err != nil {
		return mmnsNormalizedOpts{}, err
	}
	trimColor, err := resolveColor(opts.TrimColor, pal.trim, "trim-color")
	if err != nil {
		return mmnsNormalizedOpts{}, err
	}
	woodColor, err := resolveColor(opts.WoodColor, pal.wood, "wood-color")
	if err != nil {
		return mmnsNormalizedOpts{}, err
	}
	accentColor, err := resolveColor(opts.AccentColor, pal.accent, "accent-color")
	if err != nil {
		return mmnsNormalizedOpts{}, err
	}

	return mmnsNormalizedOpts{
		preset:      preset,
		width:       opts.Width,
		depth:       opts.Depth,
		wallHeight:  opts.WallHeight,
		towerHeight: opts.TowerHeight,
		bays:        opts.Bays,
		roofPitch:   opts.RoofPitch,
		segments:    opts.Segments,
		seed:        opts.Seed,
		wallColor:   wallColor,
		roofColor:   roofColor,
		trimColor:   trimColor,
		woodColor:   woodColor,
		accentColor: accentColor,
	}, nil
}

type mmnsRig struct {
	wall   *mmnsSubmesh
	roof   *mmnsSubmesh
	trim   *mmnsSubmesh
	wood   *mmnsSubmesh
	accent *mmnsSubmesh
}

// BuildMeshMonastery constructs a deterministic procedural monastery landmark model.
func BuildMeshMonastery(opts MeshMonasteryOptions) (*scenemodel.Built, MeshMonasteryReport, error) {
	cfg, err := mmnsNormalizeOptions(opts)
	if err != nil {
		return nil, MeshMonasteryReport{}, err
	}

	rig := &mmnsRig{
		wall:   &mmnsSubmesh{},
		roof:   &mmnsSubmesh{},
		trim:   &mmnsSubmesh{},
		wood:   &mmnsSubmesh{},
		accent: &mmnsSubmesh{},
	}
	rng := mmnsNewRNG(cfg.seed)

	switch cfg.preset {
	case "abbey":
		mmnsBuildAbbey(cfg, rng, rig)
	case "tibetan":
		mmnsBuildTibetan(cfg, rng, rig)
	case "zen":
		mmnsBuildZen(cfg, rng, rig)
	case "meteora":
		mmnsBuildMeteora(cfg, rng, rig)
	case "ruined":
		mmnsBuildRuined(cfg, rng, rig)
	}

	wallRough, wallMetal := float32(0.84), float32(0.0)
	roofRough, roofMetal := float32(0.64), float32(0.02)
	trimRough, trimMetal := float32(0.78), float32(0.02)
	woodRough, woodMetal := float32(0.72), float32(0.0)
	accentRough, accentMetal := float32(0.42), float32(0.55)

	switch cfg.preset {
	case "tibetan":
		wallRough = 0.88
		roofRough, roofMetal = 0.28, 0.78
		trimRough = 0.76
		accentRough, accentMetal = 0.30, 0.76
	case "zen":
		wallRough = 0.85
		roofRough, roofMetal = 0.56, 0.06
		woodRough = 0.66
		accentRough, accentMetal = 0.90, 0.0
	case "meteora":
		wallRough = 0.86
		roofRough = 0.66
		trimRough = 0.88
		accentRough, accentMetal = 0.34, 0.72
	case "ruined":
		wallRough = 0.92
		roofRough = 0.76
		trimRough = 0.90
		accentRough, accentMetal = 0.92, 0.0
	}

	makeMat := func(name string, c [3]float64, rough, metal float32) scenemodel.Material {
		return scenemodel.Material{
			Name: name,
			BaseColor: math3d.Vec4{
				X: float32(c[0]),
				Y: float32(c[1]),
				Z: float32(c[2]),
				W: 1.0,
			},
			Roughness: rough,
			Metallic:  metal,
		}
	}

	type matEntry struct {
		sub *mmnsSubmesh
		mat scenemodel.Material
	}
	entries := []matEntry{
		{rig.wall, makeMat("monastery_wall", cfg.wallColor, wallRough, wallMetal)},
		{rig.roof, makeMat("monastery_roof", cfg.roofColor, roofRough, roofMetal)},
		{rig.trim, makeMat("monastery_trim", cfg.trimColor, trimRough, trimMetal)},
		{rig.wood, makeMat("monastery_wood", cfg.woodColor, woodRough, woodMetal)},
		{rig.accent, makeMat("monastery_accent", cfg.accentColor, accentRough, accentMetal)},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	for _, e := range entries {
		if len(e.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   authorwinding.WithArea(e.sub.positions, e.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("monastery")
	if err := root.AddChild(node); err != nil {
		return nil, MeshMonasteryReport{}, fmt.Errorf("gen mesh monastery: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"monastery": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "monastery",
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

	rep := MeshMonasteryReport{
		Preset:      cfg.preset,
		Width:       cfg.width,
		Depth:       cfg.depth,
		WallHeight:  cfg.wallHeight,
		TowerHeight: cfg.towerHeight,
		Bays:        cfg.bays,
		RoofPitch:   cfg.roofPitch,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   mmnsCleanVec3(bMin),
		BoundsMax:   mmnsCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshMonasteryGLB generates a procedural monastery landmark and writes it atomically to outPath.
func WriteMeshMonasteryGLB(outPath string, opts MeshMonasteryOptions) (MeshMonasteryReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshMonasteryReport{}, errors.New("gen mesh monastery: output path is required")
	}

	built, rep, err := BuildMeshMonastery(opts)
	if err != nil {
		return MeshMonasteryReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshMonasteryReport{}, fmt.Errorf("gen mesh monastery: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshMonasteryReport{}, fmt.Errorf("gen mesh monastery: mkdir: %w", err)
	}
	if err := mmnsWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshMonasteryReport{}, fmt.Errorf("gen mesh monastery: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mmnsSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mmnsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mmnsVec3 struct {
	x, y, z float64
}

func mmnsAdd(a, b mmnsVec3) mmnsVec3 { return mmnsVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mmnsSub(a, b mmnsVec3) mmnsVec3 { return mmnsVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mmnsScale(a mmnsVec3, s float64) mmnsVec3 { return mmnsVec3{a.x * s, a.y * s, a.z * s} }

func mmnsCross(a, b mmnsVec3) mmnsVec3 {
	return mmnsVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mmnsLen(a mmnsVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mmnsUnit(a mmnsVec3) mmnsVec3 {
	nx, ny, nz := mmnsNormalize3(a.x, a.y, a.z)
	return mmnsVec3{nx, ny, nz}
}

func (m *mmnsSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mmnsNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmnsSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mmnsSubmesh) AddFlatTri(a, b, c mmnsVec3, au, av, bu, bv, cu, cv float64) {
	n := mmnsUnit(mmnsCross(mmnsSub(b, a), mmnsSub(c, a)))
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, au, av)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, bu, bv)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, cu, cv)
	m.AddTri(ia, ib, ic)
}

func (m *mmnsSubmesh) AddFlatQuad(a, b, c, d mmnsVec3, uvScale float64) {
	if uvScale <= 0 {
		uvScale = 1.0
	}
	uLen := mmnsLen(mmnsSub(b, a)) / uvScale
	vLen := mmnsLen(mmnsSub(d, a)) / uvScale
	n := mmnsUnit(mmnsCross(mmnsSub(b, a), mmnsSub(c, a)))
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, uLen, 0)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, uLen, vLen)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, vLen)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

// mmnsAddBox appends an axis-aligned box [x0,x1] x [y0,y1] x [z0,z1] with outward normals.
func mmnsAddBox(m *mmnsSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	if x1 <= x0+1e-7 || y1 <= y0+1e-7 || z1 <= z0+1e-7 {
		return
	}
	p000 := mmnsVec3{x0, y0, z0}
	p100 := mmnsVec3{x1, y0, z0}
	p101 := mmnsVec3{x1, y0, z1}
	p001 := mmnsVec3{x0, y0, z1}
	p010 := mmnsVec3{x0, y1, z0}
	p110 := mmnsVec3{x1, y1, z0}
	p111 := mmnsVec3{x1, y1, z1}
	p011 := mmnsVec3{x0, y1, z1}

	m.AddFlatQuad(p011, p111, p110, p010, 2.0) // +Y
	m.AddFlatQuad(p000, p100, p101, p001, 2.0) // -Y
	m.AddFlatQuad(p001, p101, p111, p011, 2.0) // +Z
	m.AddFlatQuad(p100, p000, p010, p110, 2.0) // -Z
	m.AddFlatQuad(p101, p100, p110, p111, 2.0) // +X
	m.AddFlatQuad(p000, p001, p011, p010, 2.0) // -X
}

// mmnsAddTaperedBox appends a frustum box with battered/sloped sides from bottom rect to top rect.
func mmnsAddTaperedBox(m *mmnsSubmesh, cx, cz, y0, y1, bw, bd, tw, td float64) {
	if y1 <= y0+1e-7 || bw <= 1e-7 || bd <= 1e-7 || tw <= 1e-7 || td <= 1e-7 {
		return
	}
	bx0, bx1 := cx-bw*0.5, cx+bw*0.5
	bz0, bz1 := cz-bd*0.5, cz+bd*0.5
	tx0, tx1 := cx-tw*0.5, cx+tw*0.5
	tz0, tz1 := cz-td*0.5, cz+td*0.5

	p000 := mmnsVec3{bx0, y0, bz0}
	p100 := mmnsVec3{bx1, y0, bz0}
	p101 := mmnsVec3{bx1, y0, bz1}
	p001 := mmnsVec3{bx0, y0, bz1}
	p010 := mmnsVec3{tx0, y1, tz0}
	p110 := mmnsVec3{tx1, y1, tz0}
	p111 := mmnsVec3{tx1, y1, tz1}
	p011 := mmnsVec3{tx0, y1, tz1}

	m.AddFlatQuad(p011, p111, p110, p010, 2.0) // +Y
	m.AddFlatQuad(p000, p100, p101, p001, 2.0) // -Y
	m.AddFlatQuad(p001, p101, p111, p011, 2.0) // +Z
	m.AddFlatQuad(p100, p000, p010, p110, 2.0) // -Z
	m.AddFlatQuad(p101, p100, p110, p111, 2.0) // +X
	m.AddFlatQuad(p000, p001, p011, p010, 2.0) // -X
}

// mmnsAddGableRoof appends a pitched gable roof with ridge along X (ridgeAlongX=true) or Z.
func mmnsAddGableRoof(m *mmnsSubmesh, cx, cz, yBase, spanX, spanZ, rise float64, ridgeAlongX bool) {
	if spanX <= 1e-6 || spanZ <= 1e-6 || rise <= 1e-6 {
		return
	}
	x0, x1 := cx-spanX*0.5, cx+spanX*0.5
	z0, z1 := cz-spanZ*0.5, cz+spanZ*0.5
	yTop := yBase + rise

	if ridgeAlongX {
		b00 := mmnsVec3{x0, yBase, z0}
		b10 := mmnsVec3{x1, yBase, z0}
		b11 := mmnsVec3{x1, yBase, z1}
		b01 := mmnsVec3{x0, yBase, z1}
		r0 := mmnsVec3{x0, yTop, cz}
		r1 := mmnsVec3{x1, yTop, cz}

		m.AddFlatQuad(b01, b11, r1, r0, 2.0) // +Z slope
		m.AddFlatQuad(b10, b00, r0, r1, 2.0) // -Z slope
		m.AddFlatTri(b11, b10, r1, 0, 0, spanZ*0.5, 0, spanZ*0.25, rise*0.5)
		m.AddFlatTri(b00, b01, r0, 0, 0, spanZ*0.5, 0, spanZ*0.25, rise*0.5)
		m.AddFlatQuad(b00, b10, b11, b01, 2.0) // soffit bottom
	} else {
		b00 := mmnsVec3{x0, yBase, z0}
		b10 := mmnsVec3{x1, yBase, z0}
		b11 := mmnsVec3{x1, yBase, z1}
		b01 := mmnsVec3{x0, yBase, z1}
		r0 := mmnsVec3{cx, yTop, z0}
		r1 := mmnsVec3{cx, yTop, z1}

		m.AddFlatQuad(b11, b10, r0, r1, 2.0) // +X slope
		m.AddFlatQuad(b00, b01, r1, r0, 2.0) // -X slope
		m.AddFlatTri(b01, b11, r1, 0, 0, spanX*0.5, 0, spanX*0.25, rise*0.5)
		m.AddFlatTri(b10, b00, r0, 0, 0, spanX*0.5, 0, spanX*0.25, rise*0.5)
		m.AddFlatQuad(b00, b10, b11, b01, 2.0) // soffit bottom
	}
}

// mmnsAddHipRoof appends a 4-sided hipped roof (or pyramid when ridgeW/ridgeD == 0).
func mmnsAddHipRoof(m *mmnsSubmesh, cx, cz, yBase, spanX, spanZ, rise, ridgeX, ridgeZ float64) {
	if spanX <= 1e-6 || spanZ <= 1e-6 || rise <= 1e-6 {
		return
	}
	if ridgeX < 0.02 {
		ridgeX = 0.02
	}
	if ridgeZ < 0.02 {
		ridgeZ = 0.02
	}
	mmnsAddTaperedBox(m, cx, cz, yBase, yBase+rise, spanX, spanZ, ridgeX, ridgeZ)
}

// mmnsAddCylinderY appends a vertical cylinder/frustum centered at (cx, cz) from y0 to y1.
func mmnsAddCylinderY(m *mmnsSubmesh, cx, cz, y0, y1, r0, r1 float64, segs int, capBottom, capTop bool) {
	if y1 <= y0+1e-7 || segs < 3 {
		return
	}
	dy := y1 - y0
	dr := r1 - r0
	lenM := math.Hypot(dy, dr)
	nr := dy / lenM
	ny := -dr / lenM

	for s := 0; s < segs; s++ {
		t0 := 2.0 * math.Pi * float64(s) / float64(segs)
		t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
		u0 := float64(s) / float64(segs)
		u1 := float64(s+1) / float64(segs)
		c0, s0 := math.Cos(t0), math.Sin(t0)
		c1, s1 := math.Cos(t1), math.Sin(t1)

		va := m.AddVertex(cx+r0*c0, y0, cz+r0*s0, nr*c0, ny, nr*s0, u0, 0)
		vb := m.AddVertex(cx+r0*c1, y0, cz+r0*s1, nr*c1, ny, nr*s1, u1, 0)
		vc := m.AddVertex(cx+r1*c1, y1, cz+r1*s1, nr*c1, ny, nr*s1, u1, 1)
		vd := m.AddVertex(cx+r1*c0, y1, cz+r1*s0, nr*c0, ny, nr*s0, u0, 1)

		if r0 > 1e-7 {
			m.AddTri(va, vd, vc)
		}
		if r1 > 1e-7 {
			m.AddTri(va, vc, vb)
		}
	}

	if capBottom && r0 > 1e-7 {
		center := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segs)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+r0*c, y0, cz+r0*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segs; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}

	if capTop && r1 > 1e-7 {
		center := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segs)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+r1*c, y1, cz+r1*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segs; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

// mmnsAddDome appends a hemisphere dome centered at (cx, yBase, cz) with radius rx and height ry.
func mmnsAddDome(m *mmnsSubmesh, cx, yBase, cz, radius, height float64, segs int) {
	if radius <= 1e-6 || height <= 1e-6 || segs < 6 {
		return
	}
	rings := segs / 2
	if rings < 4 {
		rings = 4
	}
	for r := 0; r < rings; r++ {
		phi0 := (math.Pi * 0.5) * float64(r) / float64(rings)
		phi1 := (math.Pi * 0.5) * float64(r+1) / float64(rings)
		y0 := yBase + height*math.Sin(phi0)
		y1 := yBase + height*math.Sin(phi1)
		rad0 := radius * math.Cos(phi0)
		rad1 := radius * math.Cos(phi1)
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)

		for s := 0; s < segs; s++ {
			t0 := 2.0 * math.Pi * float64(s) / float64(segs)
			t1 := 2.0 * math.Pi * float64(s+1) / float64(segs)
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			n00x, n00y, n00z := math.Cos(phi0)*c0, math.Sin(phi0), math.Cos(phi0)*s0
			n01x, n01y, n01z := math.Cos(phi0)*c1, math.Sin(phi0), math.Cos(phi0)*s1
			n10x, n10y, n10z := math.Cos(phi1)*c0, math.Sin(phi1), math.Cos(phi1)*s0
			n11x, n11y, n11z := math.Cos(phi1)*c1, math.Sin(phi1), math.Cos(phi1)*s1

			va := m.AddVertex(cx+rad0*c0, y0, cz+rad0*s0, n00x, n00y, n00z, u0, v0)
			vb := m.AddVertex(cx+rad0*c1, y0, cz+rad0*s1, n01x, n01y, n01z, u1, v0)
			vc := m.AddVertex(cx+rad1*c1, y1, cz+rad1*s1, n11x, n11y, n11z, u1, v1)
			vd := m.AddVertex(cx+rad1*c0, y1, cz+rad1*s0, n10x, n10y, n10z, u0, v1)

			m.AddTri(va, vd, vc)
			if r < rings-1 {
				m.AddTri(va, vc, vb)
			}
		}
	}
}

// mmnsAddCross appends a 3D architectural cross finial centered at (cx, yBase, cz).
func mmnsAddCross(m *mmnsSubmesh, cx, yBase, cz, height, thickness float64) {
	halfT := thickness * 0.5
	mmnsAddBox(m, cx-halfT, yBase, cz-halfT, cx+halfT, yBase+height, cz+halfT)
	armY := yBase + height*0.68
	armW := height * 0.56
	mmnsAddBox(m, cx-armW*0.5, armY-halfT, cz-halfT, cx+armW*0.5, armY+halfT, cz+halfT)
}

// mmnsAddArchArcade builds an arched colonnade row along X (alongX=true) or Z with `bays` openings.
func mmnsAddArchArcade(wall, trim, col *mmnsSubmesh, x0, z0, length, thickness, yBase, height float64, bays, segs int, alongX bool) {
	if bays < 1 || length <= 0.4 || height <= 0.6 {
		return
	}
	baySpan := length / float64(bays)
	pierW := math.Min(baySpan*0.24, 0.42)
	archH := math.Min(baySpan*0.36, height*0.34)
	springY := yBase + height - archH - 0.35
	if springY < yBase+height*0.45 {
		springY = yBase + height*0.45
	}
	colSegs := segs / 2
	if colSegs < 6 {
		colSegs = 6
	}
	if colSegs > 14 {
		colSegs = 14
	}

	// Low dwarf wall base under columns with central opening.
	curbH := 0.32
	for i := 0; i <= bays; i++ {
		off := float64(i) * baySpan
		if alongX {
			px := x0 + off
			mmnsAddBox(trim, px-pierW*0.55, yBase, z0-thickness*0.55, px+pierW*0.55, yBase+curbH, z0+thickness*0.55)
			mmnsAddCylinderY(col, px, z0, yBase+curbH, springY-0.14, pierW*0.34, pierW*0.30, colSegs, true, true)
			mmnsAddBox(trim, px-pierW*0.52, springY-0.14, z0-thickness*0.52, px+pierW*0.52, springY, z0+thickness*0.52)
		} else {
			pz := z0 + off
			mmnsAddBox(trim, x0-thickness*0.55, yBase, pz-pierW*0.55, x0+thickness*0.55, yBase+curbH, pz+pierW*0.55)
			mmnsAddCylinderY(col, x0, pz, yBase+curbH, springY-0.14, pierW*0.34, pierW*0.30, colSegs, true, true)
			mmnsAddBox(trim, x0-thickness*0.52, springY-0.14, pz-pierW*0.52, x0+thickness*0.52, springY, pz+pierW*0.52)
		}
	}

	// Arch spandrels and continuous upper entablature beam.
	archSteps := 5
	for i := 0; i < bays; i++ {
		mid := (float64(i) + 0.5) * baySpan
		clearR := (baySpan - pierW) * 0.5
		if clearR < 0.15 {
			clearR = 0.15
		}
		for st := 0; st < archSteps; st++ {
			a0 := math.Pi * float64(st) / float64(archSteps)
			a1 := math.Pi * float64(st+1) / float64(archSteps)
			// Build vertical spandrel wedges from the arch curve up to the cornice line.
			p0 := -math.Cos(a0) * clearR
			p1 := -math.Cos(a1) * clearR
			yArch := springY + math.Sin(0.5*(a0+a1))*archH
			lo := math.Min(p0, p1)
			hi := math.Max(p0, p1)
			if hi-lo < 1e-4 {
				continue
			}
			if alongX {
				mmnsAddBox(wall, x0+mid+lo, yArch, z0-thickness*0.44, x0+mid+hi, yBase+height-0.18, z0+thickness*0.44)
			} else {
				mmnsAddBox(wall, x0-thickness*0.44, yArch, z0+mid+lo, x0+thickness*0.44, yBase+height-0.18, z0+mid+hi)
			}
		}
	}

	if alongX {
		mmnsAddBox(trim, x0-pierW*0.6, yBase+height-0.18, z0-thickness*0.6, x0+length+pierW*0.6, yBase+height, z0+thickness*0.6)
	} else {
		mmnsAddBox(trim, x0-thickness*0.6, yBase+height-0.18, z0-pierW*0.6, x0+thickness*0.6, yBase+height, z0+length+pierW*0.6)
	}
}

// mmnsBuildAbbey constructs a medieval European cloister abbey surrounding a central courtyard well,
// with arched cloister walkways, pitched roofs, chapel wing, and tall square stone bell tower.
func mmnsBuildAbbey(cfg mmnsNormalizedOpts, rng *mmnsRNG, rig *mmnsRig) {
	W, D := cfg.width, cfg.depth
	H := cfg.wallHeight
	TH := math.Max(cfg.towerHeight, H*1.8)
	pitchRad := cfg.roofPitch * math.Pi / 180.0

	plinthH := 0.36
	mmnsAddBox(rig.trim, -W*0.52, 0, -D*0.52, W*0.52, plinthH, D*0.52)

	// Cloister walkway dimensions.
	wingW := math.Max(2.2, math.Min(W, D)*0.20)
	outerT := 0.55
	innerT := 0.42
	garthW := W - 2*wingW
	garthD := D - 2*wingW
	if garthW < 3.0 {
		garthW = 3.0
		wingW = (W - garthW) * 0.5
	}
	if garthD < 3.0 {
		garthD = 3.0
	}

	// Courtyard cobblestone/garden floor and cross footpaths.
	mmnsAddBox(rig.accent, -garthW*0.5, plinthH, -garthD*0.5, garthW*0.5, plinthH+0.08, garthD*0.5)
	pathW := math.Min(1.2, math.Min(garthW, garthD)*0.16)
	mmnsAddBox(rig.trim, -garthW*0.5, plinthH+0.04, -pathW*0.5, garthW*0.5, plinthH+0.13, pathW*0.5)
	mmnsAddBox(rig.trim, -pathW*0.5, plinthH+0.04, -garthD*0.5, pathW*0.5, plinthH+0.13, garthD*0.5)

	// Central courtyard stone well with timber canopy.
	wellR := math.Min(1.05, math.Min(garthW, garthD)*0.14)
	wellBase := plinthH + 0.12
	wellH := 0.92
	mmnsAddCylinderY(rig.trim, 0, 0, wellBase, wellBase+wellH, wellR*1.08, wellR, 8, true, true)
	mmnsAddCylinderY(rig.accent, 0, 0, wellBase+wellH-0.12, wellBase+wellH+0.02, wellR*0.76, wellR*0.76, 8, false, true)
	postH := 1.45
	mmnsAddBox(rig.wood, -wellR*0.75-0.08, wellBase+wellH, -0.08, -wellR*0.75+0.08, wellBase+wellH+postH, 0.08)
	mmnsAddBox(rig.wood, wellR*0.75-0.08, wellBase+wellH, -0.08, wellR*0.75+0.08, wellBase+wellH+postH, 0.08)
	mmnsAddBox(rig.wood, -wellR*0.85, wellBase+wellH+postH*0.55, -0.06, wellR*0.85, wellBase+wellH+postH*0.55+0.12, 0.06)
	mmnsAddGableRoof(rig.roof, 0, 0, wellBase+wellH+postH-0.06, wellR*2.3, wellR*2.0, wellR*0.85, true)

	// Outer perimeter stone walls (South +Z has arched entrance portal).
	wallTop := plinthH + H
	// North (-Z), West (-X), East (+X) outer walls.
	mmnsAddBox(rig.wall, -W*0.5, plinthH, -D*0.5, W*0.5, wallTop, -D*0.5+outerT)
	mmnsAddBox(rig.wall, -W*0.5, plinthH, -D*0.5, -W*0.5+outerT, wallTop, D*0.5)
	mmnsAddBox(rig.wall, W*0.5-outerT, plinthH, -D*0.5, W*0.5, wallTop, D*0.5)
	// South (+Z) wall split for central arched timber abbey gate.
	gateW := math.Min(2.4, W*0.18)
	mmnsAddBox(rig.wall, -W*0.5, plinthH, D*0.5-outerT, -gateW*0.5, wallTop, D*0.5)
	mmnsAddBox(rig.wall, gateW*0.5, plinthH, D*0.5-outerT, W*0.5, wallTop, D*0.5)
	mmnsAddBox(rig.wall, -gateW*0.5, plinthH+H*0.68, D*0.5-outerT, gateW*0.5, wallTop, D*0.5)
	// Gate surround & heavy oak double doors.
	mmnsAddBox(rig.trim, -gateW*0.62, plinthH, D*0.5-outerT*0.2, -gateW*0.48, plinthH+H*0.74, D*0.5+0.25)
	mmnsAddBox(rig.trim, gateW*0.48, plinthH, D*0.5-outerT*0.2, gateW*0.62, plinthH+H*0.74, D*0.5+0.25)
	mmnsAddBox(rig.trim, -gateW*0.66, plinthH+H*0.68, D*0.5-outerT*0.2, gateW*0.66, plinthH+H*0.80, D*0.5+0.28)
	mmnsAddBox(rig.wood, -gateW*0.46, plinthH, D*0.5-outerT*0.65, gateW*0.46, plinthH+H*0.68, D*0.5-outerT*0.25)

	// Exterior stone buttresses & lancet windows along outer walls.
	for i := 0; i <= cfg.bays; i++ {
		t := float64(i) / float64(cfg.bays)
		bx := -W*0.5 + t*W
		bz := -D*0.5 + t*D
		// West & East buttresses.
		mmnsAddTaperedBox(rig.trim, -W*0.5-0.18, bz, plinthH, wallTop-0.3, 0.42, 0.48, 0.24, 0.36)
		mmnsAddTaperedBox(rig.trim, W*0.5+0.18, bz, plinthH, wallTop-0.3, 0.42, 0.48, 0.24, 0.36)
		// South buttresses (skip center gate).
		if math.Abs(bx) > gateW*0.85 {
			mmnsAddTaperedBox(rig.trim, bx, D*0.5+0.18, plinthH, wallTop-0.3, 0.48, 0.42, 0.36, 0.24)
		}
		// Window frames between buttresses.
		if i < cfg.bays {
			wmz := -D*0.5 + (float64(i)+0.5)*D/float64(cfg.bays)
			winY0 := plinthH + H*0.36
			winY1 := plinthH + H*0.76
			mmnsAddBox(rig.wood, -W*0.5-0.06, winY0, wmz-0.32, -W*0.5+0.12, winY1, wmz+0.32)
			mmnsAddBox(rig.wood, W*0.5-0.12, winY0, wmz-0.32, W*0.5+0.06, winY1, wmz+0.32)
		}
	}

	// Inner cloister arched walkways surrounding the courtyard.
	mmnsAddArchArcade(rig.wall, rig.trim, rig.wood, -garthW*0.5, -garthD*0.5, garthW, innerT, plinthH, H*0.82, cfg.bays, cfg.segments, true)
	mmnsAddArchArcade(rig.wall, rig.trim, rig.wood, -garthW*0.5, garthD*0.5, garthW, innerT, plinthH, H*0.82, cfg.bays, cfg.segments, true)
	mmnsAddArchArcade(rig.wall, rig.trim, rig.wood, -garthW*0.5, -garthD*0.5, garthD, innerT, plinthH, H*0.82, cfg.bays, cfg.segments, false)
	mmnsAddArchArcade(rig.wall, rig.trim, rig.wood, garthW*0.5, -garthD*0.5, garthD, innerT, plinthH, H*0.82, cfg.bays, cfg.segments, false)

	// Pitched cloister roofs around all four wings.
	roofRise := math.Max(1.0, (wingW*0.62)*math.Tan(pitchRad))
	eave := 0.38
	mmnsAddGableRoof(rig.roof, 0, D*0.5-wingW*0.5, wallTop-0.1, W+eave*2, wingW+eave*2, roofRise, true)
	mmnsAddGableRoof(rig.roof, 0, -D*0.5+wingW*0.5, wallTop-0.1, W+eave*2, wingW+eave*2, roofRise, true)
	mmnsAddGableRoof(rig.roof, -W*0.5+wingW*0.5, 0, wallTop-0.1, wingW+eave*2, D-wingW*0.8, roofRise, false)
	mmnsAddGableRoof(rig.roof, W*0.5-wingW*0.5, 0, wallTop-0.1, wingW+eave*2, D-wingW*0.8, roofRise, false)

	// Chapel wing projecting on the North (-Z) side.
	chapelW := math.Max(4.2, W*0.42)
	chapelD := math.Max(4.5, D*0.36)
	chapelH := H * 1.48
	chapelCZ := -D*0.5 - chapelD*0.42
	mmnsAddBox(rig.wall, -chapelW*0.5, plinthH, chapelCZ-chapelD*0.5, chapelW*0.5, plinthH+chapelH, chapelCZ+chapelD*0.5)
	mmnsAddBox(rig.trim, -chapelW*0.54, 0, chapelCZ-chapelD*0.54, chapelW*0.54, plinthH, chapelCZ+chapelD*0.54)
	chapelRoofRise := (chapelW * 0.55) * math.Tan(pitchRad)
	mmnsAddGableRoof(rig.roof, 0, chapelCZ, plinthH+chapelH-0.1, chapelW+0.9, chapelD+0.9, chapelRoofRise, false)
	// Rose window & gilded cross on chapel gable.
	roseZ := chapelCZ - chapelD*0.5 - 0.08
	mmnsAddCylinderY(rig.trim, 0, roseZ, plinthH+chapelH*0.52, plinthH+chapelH*0.56, 0.25, 0.25, 8, true, true)
	mmnsAddBox(rig.wood, -0.75, plinthH+chapelH*0.34, roseZ, 0.75, plinthH+chapelH*0.74, roseZ+0.16)
	mmnsAddBox(rig.accent, -0.58, plinthH+chapelH*0.40, roseZ-0.02, 0.58, plinthH+chapelH*0.68, roseZ+0.06)
	mmnsAddCross(rig.accent, 0, plinthH+chapelH+chapelRoofRise-0.05, chapelCZ-chapelD*0.42, 1.25, 0.14)

	// Tall square stone bell tower at Northeast corner (+X, -Z).
	towerW := math.Max(3.2, math.Min(W, D)*0.22) * (0.98 + rng.Float64()*0.04)
	towerCX := W*0.5 - towerW*0.48
	towerCZ := -D*0.5 + towerW*0.48
	spireH := TH * 0.28
	belfryTop := TH - spireH
	mmnsAddTaperedBox(rig.wall, towerCX, towerCZ, plinthH, belfryTop, towerW, towerW, towerW*0.92, towerW*0.92)
	// Tiered stone stringcourses & corner quoins.
	for _, frac := range []float64{0.35, 0.65, 0.96} {
		sy := plinthH + (belfryTop-plinthH)*frac
		sw := towerW * (1.06 - frac*0.08)
		mmnsAddBox(rig.trim, towerCX-sw*0.5, sy-0.18, towerCZ-sw*0.5, towerCX+sw*0.5, sy+0.12, towerCZ+sw*0.5)
	}
	// Louvered belfry windows on all four faces + hanging bronze bell inside.
	belfryY0 := belfryTop - (belfryTop-plinthH)*0.24
	belfryY1 := belfryTop - 0.35
	bw := towerW * 0.46
	mmnsAddBox(rig.wood, towerCX-bw*0.5, belfryY0, towerCZ-towerW*0.49, towerCX+bw*0.5, belfryY1, towerCZ+towerW*0.49)
	mmnsAddBox(rig.wood, towerCX-towerW*0.49, belfryY0, towerCZ-bw*0.5, towerCX+towerW*0.49, belfryY1, towerCZ+bw*0.5)
	mmnsAddCylinderY(rig.accent, towerCX, towerCZ, belfryY0+0.25, belfryY1-0.25, towerW*0.18, towerW*0.09, cfg.segments, true, true)
	// Pyramidal spire roof + top cross finial.
	mmnsAddHipRoof(rig.roof, towerCX, towerCZ, belfryTop-0.06, towerW*1.04, towerW*1.04, spireH*0.86, 0.08, 0.08)
	mmnsAddCross(rig.accent, towerCX, belfryTop+spireH*0.78, towerCZ, spireH*0.24, 0.14)
}

// mmnsBuildTibetan constructs a tiered battered whitewashed Himalayan cliffside gompa monastery
// with crimson cornice bands, flat golden-roofed prayer hall, dark timber windows, and prayer-flag poles.
func mmnsBuildTibetan(cfg mmnsNormalizedOpts, rng *mmnsRNG, rig *mmnsRig) {
	W, D := cfg.width, cfg.depth
	H := cfg.wallHeight
	TH := math.Max(cfg.towerHeight, H*2.1)

	// Stepped rocky cliffside terrace plinth grounded at Y = 0.
	baseH := math.Max(1.4, TH*0.14)
	mmnsAddTaperedBox(rig.trim, 0, 0, 0, baseH, W*1.08, D*1.08, W*0.98, D*0.98)
	// Subtle stepped rock buttresses along the front cliff.
	for i := 0; i < 4; i++ {
		fx := -W*0.42 + (float64(i)+0.5)*W*0.84/4.0 + (rng.Float64()-0.5)*0.4
		rw := W * (0.14 + rng.Float64()*0.06)
		rh := baseH * (0.65 + rng.Float64()*0.30)
		mmnsAddTaperedBox(rig.trim, fx, D*0.52, 0, rh, rw, 1.3, rw*0.7, 0.7)
	}

	// Tier 1: Lower battered whitewashed monastic compound.
	t1Y0 := baseH
	t1Y1 := baseH + H
	mmnsAddTaperedBox(rig.wall, 0, 0, t1Y0, t1Y1, W*0.94, D*0.92, W*0.86, D*0.84)
	// Crimson cornice band crowning Tier 1.
	bandH := math.Min(0.72, H*0.16)
	mmnsAddTaperedBox(rig.trim, 0, 0, t1Y1-bandH, t1Y1+0.12, W*0.88, D*0.86, W*0.89, D*0.87)
	mmnsAddBox(rig.wood, -W*0.445, t1Y1-bandH-0.14, -D*0.435, W*0.445, t1Y1-bandH, D*0.435)

	// Grand central stone staircase ascending the front (+Z) cliff to the main doorway.
	stairW := math.Min(3.2, W*0.22)
	steps := 8
	for s := 0; s < steps; s++ {
		frac := float64(s+1) / float64(steps)
		sy := frac * baseH
		sz0 := D*0.46 + (1.0-frac)*2.2
		sz1 := sz0 + 0.48
		mmnsAddBox(rig.trim, -stairW*0.5, 0, sz0, stairW*0.5, sy, sz1)
	}
	// Recessed timber portico door at top of stairs.
	mmnsAddBox(rig.wood, -stairW*0.44, t1Y0, D*0.41, stairW*0.44, t1Y0+H*0.56, D*0.47)
	mmnsAddBox(rig.accent, -stairW*0.36, t1Y0+H*0.56, D*0.40, stairW*0.36, t1Y0+H*0.64, D*0.49)

	// Tier 2: Upper set-back Dukhang (assembly hall).
	t2W := W * 0.68
	t2D := D * 0.64
	t2Y0 := t1Y1
	t2Y1 := t2Y0 + H*0.88
	t2CZ := -D * 0.06
	mmnsAddTaperedBox(rig.wall, 0, t2CZ, t2Y0, t2Y1, t2W, t2D, t2W*0.91, t2D*0.91)
	mmnsAddTaperedBox(rig.trim, 0, t2CZ, t2Y1-bandH*0.95, t2Y1+0.12, t2W*0.92, t2D*0.92, t2W*0.94, t2D*0.94)
	mmnsAddBox(rig.wood, -t2W*0.465, t2Y1-bandH*0.95-0.12, t2CZ-t2D*0.465, t2W*0.465, t2Y1-bandH*0.95, t2CZ+t2D*0.465)

	// Tier 3: Central sanctuary tower block (crimson/whitewashed crown).
	t3W := W * 0.42
	t3D := D * 0.40
	t3Y0 := t2Y1
	goldenRoofH := math.Max(1.6, TH*0.18)
	t3Y1 := math.Max(t3Y0+H*0.65, TH-goldenRoofH)
	t3CZ := t2CZ - t2D*0.06
	mmnsAddTaperedBox(rig.wall, 0, t3CZ, t3Y0, t3Y1, t3W, t3D, t3W*0.90, t3D*0.90)
	mmnsAddTaperedBox(rig.trim, 0, t3CZ, t3Y1-bandH*0.9, t3Y1+0.10, t3W*0.92, t3D*0.92, t3W*0.95, t3D*0.95)

	// Flat golden-roofed prayer hall pavilion & Dharma wheel finials reaching TH.
	pavW := t3W * 0.84
	pavD := t3D * 0.80
	mmnsAddHipRoof(rig.roof, 0, t3CZ, t3Y1+0.06, pavW*1.12, pavD*1.12, goldenRoofH*0.52, pavW*0.45, pavD*0.35)
	mmnsAddHipRoof(rig.roof, 0, t3CZ, t3Y1+goldenRoofH*0.46, pavW*0.68, pavD*0.64, goldenRoofH*0.30, pavW*0.18, pavD*0.12)
	// Twin gilded spire finials (sertog) & central wheel crest.
	finialBase := t3Y1 + goldenRoofH*0.74
	finialH := TH - finialBase
	if finialH < 0.45 {
		finialH = 0.45
	}
	mmnsAddCylinderY(rig.accent, 0, t3CZ, finialBase, finialBase+finialH, 0.24, 0.04, cfg.segments, true, true)
	mmnsAddCylinderY(rig.accent, -pavW*0.26, t3CZ, finialBase-0.12, finialBase+finialH*0.72, 0.16, 0.03, cfg.segments, true, true)
	mmnsAddCylinderY(rig.accent, pavW*0.26, t3CZ, finialBase-0.12, finialBase+finialH*0.72, 0.16, 0.03, cfg.segments, true, true)

	// Rows of dark timber trapezoidal Tibetan windows across Tier 1 and Tier 2.
	addWindowRow := func(y0, y1, spanW, zFront, zBack float64, count int) {
		if count < 1 {
			return
		}
		step := spanW / float64(count)
		winW := math.Min(step*0.42, 0.85)
		for i := 0; i < count; i++ {
			wx := -spanW*0.5 + (float64(i)+0.5)*step
			mmnsAddBox(rig.wood, wx-winW*0.5, y0, zFront-0.12, wx+winW*0.5, y1, zFront+0.12)
			mmnsAddBox(rig.trim, wx-winW*0.64, y1, zFront-0.10, wx+winW*0.64, y1+0.16, zFront+0.16)
			mmnsAddBox(rig.wood, wx-winW*0.5, y0, zBack-0.12, wx+winW*0.5, y1, zBack+0.12)
		}
	}
	addWindowRow(t1Y0+H*0.42, t1Y0+H*0.74, W*0.76, D*0.435, -D*0.435, cfg.bays)
	addWindowRow(t2Y0+H*0.32, t2Y0+H*0.64, t2W*0.78, t2CZ+t2D*0.46, t2CZ-t2D*0.46, mmnsMaxInt(2, cfg.bays-1))

	// Flanking timber prayer-flag poles with strung triangular/rectangular banners.
	poleH := math.Max(4.2, H*1.15)
	for _, sign := range []float64{-1, 1} {
		px := sign * W * 0.44
		pz := D * 0.42
		mmnsAddCylinderY(rig.wood, px, pz, baseH, baseH+poleH, 0.09, 0.05, 8, true, true)
		mmnsAddCylinderY(rig.accent, px, pz, baseH+poleH, baseH+poleH+0.35, 0.11, 0.02, 8, true, true)
		// Strung prayer flags reaching back toward the upper terrace.
		flags := 6
		endX := sign * t2W * 0.44
		endZ := t2CZ + t2D*0.44
		endY := t2Y0 + 0.8
		startY := baseH + poleH*0.88
		for f := 0; f < flags; f++ {
			ft := (float64(f) + 0.5) / float64(flags)
			fx := px + (endX-px)*ft
			fz := pz + (endZ-pz)*ft
			sag := 0.55 * 4.0 * ft * (1.0 - ft)
			fy := startY + (endY-startY)*ft - sag
			fw := 0.24 + rng.Float64()*0.06
			fh := 0.34 + rng.Float64()*0.06
			mmnsAddBox(rig.accent, fx-fw*0.5, fy-fh, fz-0.03, fx+fw*0.5, fy, fz+0.03)
		}
	}
}

// mmnsBuildZen constructs a serene Japanese wooden monastery hall with sweeping dark tiled
// hip-and-gable roof, raised engawa veranda, raked gravel garden courtyard, and stone lantern.
func mmnsBuildZen(cfg mmnsNormalizedOpts, rng *mmnsRNG, rig *mmnsRig) {
	W, D := cfg.width, cfg.depth
	H := cfg.wallHeight
	TH := math.Max(cfg.towerHeight, H*1.7)
	pitchRad := cfg.roofPitch * math.Pi / 180.0

	// Grounded gravel garden bed + low perimeter courtyard walls.
	bedH := 0.16
	mmnsAddBox(rig.accent, -W*0.5, 0, -D*0.5, W*0.5, bedH, D*0.5)

	// Raked gravel concentric wave ridges in the front garden courtyard (+Z).
	ridgeCount := 6
	for r := 0; r < ridgeCount; r++ {
		rz := D*0.08 + float64(r)*((D*0.36)/float64(ridgeCount))
		mmnsAddBox(rig.accent, -W*0.44, bedH, rz-0.06, W*0.44, bedH+0.055, rz+0.06)
	}
	// Sculpted Zen garden boulders on gravel.
	for i := 0; i < 3; i++ {
		rx := -W*0.28 + float64(i)*W*0.28 + (rng.Float64()-0.5)*0.8
		rz := D*0.24 + (rng.Float64()-0.5)*D*0.12
		rr := 0.45 + rng.Float64()*0.35
		rh := 0.38 + rng.Float64()*0.32
		mmnsAddTaperedBox(rig.trim, rx, rz, bedH, bedH+rh, rr*1.6, rr*1.3, rr*0.9, rr*0.7)
	}

	// Low plastered garden enclosure wall with dark tile coping (open at front gate).
	enclH := math.Min(1.55, H*0.36)
	enclT := 0.28
	mmnsAddBox(rig.wall, -W*0.5, 0, -D*0.5, W*0.5, enclH, -D*0.5+enclT)
	mmnsAddBox(rig.wall, -W*0.5, 0, -D*0.5, -W*0.5+enclT, enclH, D*0.5)
	mmnsAddBox(rig.wall, W*0.5-enclT, 0, -D*0.5, W*0.5, enclH, D*0.5)
	gateGap := math.Min(3.0, W*0.24)
	mmnsAddBox(rig.wall, -W*0.5, 0, D*0.5-enclT, -gateGap*0.5, enclH, D*0.5)
	mmnsAddBox(rig.wall, gateGap*0.5, 0, D*0.5-enclT, W*0.5, enclH, D*0.5)
	// Tile coping along enclosure walls.
	mmnsAddBox(rig.roof, -W*0.51, enclH, -D*0.51, W*0.51, enclH+0.14, -D*0.5+enclT+0.08)
	mmnsAddBox(rig.roof, -W*0.51, enclH, -D*0.51, -W*0.5+enclT+0.08, enclH+0.14, D*0.51)
	mmnsAddBox(rig.roof, W*0.5-enclT-0.08, enclH, -D*0.51, W*0.51, enclH+0.14, D*0.51)
	mmnsAddBox(rig.roof, -W*0.51, enclH, D*0.5-enclT-0.08, -gateGap*0.5, enclH+0.14, D*0.51)
	mmnsAddBox(rig.roof, gateGap*0.5, enclH, D*0.5-enclT-0.08, W*0.51, enclH+0.14, D*0.51)

	// Main wooden Hondo (Zen temple hall) set in the northern half (-Z).
	hallW := W * 0.68
	hallD := D * 0.44
	hallCZ := -D * 0.18
	verandaW := hallW + 2.0
	verandaD := hallD + 2.0
	engawaY := bedH + 0.62

	// Stone foundation piers under raised engawa veranda.
	for ix := 0; ix <= cfg.bays; ix++ {
		px := -verandaW*0.5 + float64(ix)*verandaW/float64(cfg.bays)
		mmnsAddBox(rig.trim, px-0.18, 0, hallCZ+verandaD*0.5-0.36, px+0.18, engawaY, hallCZ+verandaD*0.5)
		mmnsAddBox(rig.trim, px-0.18, 0, hallCZ-verandaD*0.5, px+0.18, engawaY, hallCZ-verandaD*0.5+0.36)
	}
	// Raised wooden engawa deck + front steps.
	mmnsAddBox(rig.wood, -verandaW*0.5, engawaY, hallCZ-verandaD*0.5, verandaW*0.5, engawaY+0.16, hallCZ+verandaD*0.5)
	for st := 0; st < 3; st++ {
		sy := bedH + float64(st+1)*((engawaY-bedH)/3.0)
		sz := hallCZ + verandaD*0.5 + float64(2-st)*0.36
		mmnsAddBox(rig.wood, -1.4, bedH, sz, 1.4, sy, sz+0.38)
	}

	// Hall plaster walls + dark timber structural post-and-beam frame (bays bays).
	hallTop := engawaY + 0.16 + H*0.86
	mmnsAddBox(rig.wall, -hallW*0.5, engawaY+0.16, hallCZ-hallD*0.5, hallW*0.5, hallTop, hallCZ+hallD*0.5)
	for i := 0; i <= cfg.bays; i++ {
		px := -hallW*0.5 + float64(i)*hallW/float64(cfg.bays)
		// Perimeter veranda posts + hall wall posts.
		mmnsAddCylinderY(rig.wood, px, hallCZ+verandaD*0.46, engawaY+0.16, hallTop, 0.13, 0.12, 8, true, true)
		mmnsAddBox(rig.wood, px-0.10, engawaY+0.16, hallCZ+hallD*0.5-0.06, px+0.10, hallTop, hallCZ+hallD*0.5+0.08)
		mmnsAddBox(rig.wood, px-0.10, engawaY+0.16, hallCZ-hallD*0.5-0.08, px+0.10, hallTop, hallCZ-hallD*0.5+0.06)
	}
	// Horizontal tie beams & shoji lattice transoms.
	mmnsAddBox(rig.wood, -verandaW*0.5, hallTop-0.22, hallCZ+verandaD*0.43, verandaW*0.5, hallTop, hallCZ+verandaD*0.50)
	mmnsAddBox(rig.wood, -hallW*0.52, engawaY+0.16+H*0.58, hallCZ+hallD*0.5-0.04, hallW*0.52, engawaY+0.16+H*0.64, hallCZ+hallD*0.5+0.10)

	// Sweeping dark tiled hip-and-gable (irimoya) roof with curved tiered eaves.
	eaveSpanX := verandaW + 1.8
	eaveSpanZ := verandaD + 1.8
	roofRise := math.Max(2.2, (eaveSpanZ*0.38)*math.Tan(pitchRad))
	// Lower sweeping skirt (flatter pitch).
	skirtH := roofRise * 0.44
	mmnsAddHipRoof(rig.roof, 0, hallCZ, hallTop-0.12, eaveSpanX, eaveSpanZ, skirtH, eaveSpanX*0.72, eaveSpanZ*0.52)
	// Upper steeper gable crown.
	mmnsAddGableRoof(rig.roof, 0, hallCZ, hallTop-0.12+skirtH-0.06, eaveSpanX*0.74, eaveSpanZ*0.54, roofRise*0.68, true)
	// Heavy tile ridge beam & upturned end finials.
	ridgeY := hallTop - 0.12 + skirtH + roofRise*0.68 - 0.06
	mmnsAddBox(rig.trim, -eaveSpanX*0.38, ridgeY-0.08, hallCZ-0.18, eaveSpanX*0.38, ridgeY+0.26, hallCZ+0.18)
	mmnsAddTaperedBox(rig.accent, -eaveSpanX*0.38, hallCZ, ridgeY+0.18, ridgeY+0.68, 0.34, 0.30, 0.14, 0.18)
	mmnsAddTaperedBox(rig.accent, eaveSpanX*0.38, hallCZ, ridgeY+0.18, ridgeY+0.68, 0.34, 0.30, 0.14, 0.18)

	// Wooden entrance Sanmon gate at front (+Z) courtyard opening.
	gateH := math.Min(H*0.78, 3.4)
	mmnsAddCylinderY(rig.wood, -gateGap*0.48, D*0.5-0.14, 0, gateH, 0.18, 0.16, 10, true, true)
	mmnsAddCylinderY(rig.wood, gateGap*0.48, D*0.5-0.14, 0, gateH, 0.18, 0.16, 10, true, true)
	mmnsAddBox(rig.wood, -gateGap*0.62, gateH-0.28, D*0.5-0.34, gateGap*0.62, gateH, D*0.5+0.06)
	mmnsAddGableRoof(rig.roof, 0, D*0.5-0.14, gateH-0.06, gateGap*1.55, 1.8, 0.95, true)

	// Side bell pavilion (Shoro) on East (+X, +Z) side with hanging bronze bell.
	shoroW := math.Min(3.4, W*0.22)
	shoroCX := W*0.5 - shoroW*0.65
	shoroCZ := D * 0.20
	shoroBaseH := 0.55
	shoroPostH := math.Min(TH*0.48, H*0.85)
	mmnsAddTaperedBox(rig.trim, shoroCX, shoroCZ, 0, shoroBaseH, shoroW*1.12, shoroW*1.12, shoroW, shoroW)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mmnsAddCylinderY(rig.wood, shoroCX+sx*shoroW*0.38, shoroCZ+sz*shoroW*0.38, shoroBaseH, shoroBaseH+shoroPostH, 0.13, 0.11, 8, true, true)
		}
	}
	mmnsAddCylinderY(rig.accent, shoroCX, shoroCZ, shoroBaseH+shoroPostH*0.32, shoroBaseH+shoroPostH*0.80, 0.44, 0.24, cfg.segments, true, true)
	mmnsAddHipRoof(rig.roof, shoroCX, shoroCZ, shoroBaseH+shoroPostH-0.08, shoroW*1.48, shoroW*1.48, shoroW*0.52, shoroW*0.28, shoroW*0.28)

	// Carved stone lantern (Toro) in the western courtyard (-X, +Z).
	lanX := -W * 0.26
	lanZ := D * 0.26
	mmnsAddCylinderY(rig.trim, lanX, lanZ, bedH, bedH+0.26, 0.48, 0.36, 6, true, true)
	mmnsAddCylinderY(rig.trim, lanX, lanZ, bedH+0.26, bedH+1.25, 0.18, 0.16, 6, true, true)
	mmnsAddCylinderY(rig.trim, lanX, lanZ, bedH+1.25, bedH+1.45, 0.34, 0.38, 6, true, true)
	mmnsAddCylinderY(rig.accent, lanX, lanZ, bedH+1.45, bedH+1.92, 0.24, 0.24, 6, true, true)
	mmnsAddCylinderY(rig.trim, lanX, lanZ, bedH+1.92, bedH+2.36, 0.56, 0.10, 6, true, true)
	mmnsAddCylinderY(rig.trim, lanX, lanZ, bedH+2.36, bedH+2.56, 0.12, 0.03, 6, true, true)
}

// mmnsBuildMeteora constructs a fortified Byzantine stone-and-brick mountain monastery perched
// on a sculpted rocky crag pedestal with overhanging timber balconies and a domed chapel.
func mmnsBuildMeteora(cfg mmnsNormalizedOpts, rng *mmnsRNG, rig *mmnsRig) {
	W, D := cfg.width, cfg.depth
	H := cfg.wallHeight
	TH := math.Max(cfg.towerHeight, H*2.4)

	// Sculpted rocky crag pedestal grounded at Y = 0.
	cragH := math.Max(3.2, TH*0.38)
	cragSegs := cfg.segments
	if cragSegs < 10 {
		cragSegs = 10
	}
	cragLevels := 5
	rxBase := W * 0.52
	rzBase := D * 0.52

	// Precompute stratified rock rings with deterministic crag facets.
	rings := make([][]mmnsVec3, cragLevels+1)
	for lv := 0; lv <= cragLevels; lv++ {
		t := float64(lv) / float64(cragLevels)
		y := t * cragH
		// Taper slightly inward then flare subtly near summit cliff lip.
		scale := 1.0 - 0.18*t + 0.05*math.Sin(t*math.Pi)
		ring := make([]mmnsVec3, cragSegs)
		for s := 0; s < cragSegs; s++ {
			ang := 2.0 * math.Pi * float64(s) / float64(cragSegs)
			jitter := 0.88 + 0.22*rng.Float64()
			if lv == cragLevels {
				// Flatter crown to seat the monastery walls cleanly.
				jitter = 0.94 + 0.08*rng.Float64()
			}
			ring[s] = mmnsVec3{
				x: rxBase * scale * jitter * math.Cos(ang),
				y: y,
				z: rzBase * scale * jitter * math.Sin(ang),
			}
		}
		rings[lv] = ring
	}
	for lv := 0; lv < cragLevels; lv++ {
		r0, r1 := rings[lv], rings[lv+1]
		for s := 0; s < cragSegs; s++ {
			sn := (s + 1) % cragSegs
			rig.trim.AddFlatQuad(r0[s], r1[s], r1[sn], r0[sn], 2.5)
		}
	}
	// Cap bottom (Y=0) and top plateau (Y=cragH).
	botCenter := mmnsVec3{0, 0, 0}
	topCenter := mmnsVec3{0, cragH, 0}
	for s := 0; s < cragSegs; s++ {
		sn := (s + 1) % cragSegs
		rig.trim.AddFlatTri(botCenter, rings[0][s], rings[0][sn], 0.5, 0.5, 1, 0, 0, 1)
		rig.trim.AddFlatTri(topCenter, rings[cragLevels][sn], rings[cragLevels][s], 0.5, 0.5, 1, 0, 0, 1)
	}

	// Fortified Byzantine stone-and-brick monastic compound perched on the crag summit.
	compW := W * 0.72
	compD := D * 0.70
	wallTop := cragH + H
	mmnsAddBox(rig.wall, -compW*0.5, cragH-0.4, -compD*0.5, compW*0.5, wallTop, compD*0.5)

	// Corner stone buttresses gripping the cliff edge.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mmnsAddTaperedBox(rig.trim, sx*compW*0.48, sz*compD*0.48, cragH-1.2, wallTop+0.2, 1.35, 1.35, 0.95, 0.95)
		}
	}

	// Overhanging cantilevered timber balconies (sachnisi) with diagonal brackets on +Z and +X faces.
	balcY := cragH + H*0.48
	balcH := H * 0.44
	balcDepth := 1.15
	// Front (+Z) balcony.
	mmnsAddBox(rig.wood, -compW*0.38, balcY, compD*0.5, compW*0.38, balcY+balcH, compD*0.5+balcDepth)
	mmnsAddGableRoof(rig.roof, 0, compD*0.5+balcDepth*0.5, balcY+balcH-0.05, compW*0.80, balcDepth+0.6, 0.65, true)
	for i := 0; i <= cfg.bays; i++ {
		bx := -compW*0.36 + float64(i)*(compW*0.72)/float64(cfg.bays)
		// Diagonal bracket strut under balcony.
		mmnsAddTaperedBox(rig.wood, bx, compD*0.5+balcDepth*0.36, balcY-0.85, balcY, 0.16, 0.16, 0.18, balcDepth*0.85)
	}
	// Right (+X) balcony.
	mmnsAddBox(rig.wood, compW*0.5, balcY, -compD*0.34, compW*0.5+balcDepth, balcY+balcH, compD*0.34)
	mmnsAddGableRoof(rig.roof, compW*0.5+balcDepth*0.5, 0, balcY+balcH-0.05, balcDepth+0.6, compD*0.74, 0.65, false)
	for i := 0; i <= mmnsMaxInt(2, cfg.bays-1); i++ {
		bz := -compD*0.32 + float64(i)*(compD*0.64)/float64(mmnsMaxInt(2, cfg.bays-1))
		mmnsAddTaperedBox(rig.wood, compW*0.5+balcDepth*0.36, bz, balcY-0.85, balcY, 0.16, 0.16, balcDepth*0.85, 0.18)
	}

	// Projecting timber winch/hoist tower (vrizoni) on West (-X) cliff face.
	winchW := 1.5
	mmnsAddBox(rig.wood, -compW*0.5-1.4, cragH+H*0.52, -winchW*0.5, -compW*0.5+0.2, wallTop+0.4, winchW*0.5)
	mmnsAddGableRoof(rig.roof, -compW*0.5-0.6, 0, wallTop+0.35, 2.0, winchW+0.5, 0.65, true)
	// Hoist rope descending down the cliff.
	mmnsAddCylinderY(rig.accent, -compW*0.5-1.1, 0, cragH*0.25, cragH+H*0.55, 0.05, 0.05, 6, true, true)

	// Pitched terracotta roofs over perimeter living wings.
	pitchRad := cfg.roofPitch * math.Pi / 180.0
	wingRise := math.Max(1.0, (compD*0.24)*math.Tan(pitchRad))
	mmnsAddGableRoof(rig.roof, 0, compD*0.28, wallTop-0.08, compW+0.6, compD*0.44, wingRise, true)
	mmnsAddGableRoof(rig.roof, 0, -compD*0.28, wallTop-0.08, compW+0.6, compD*0.44, wingRise, true)

	// Central Byzantine domed chapel (Katholikon) rising to TH.
	chapelW := compW * 0.54
	chapelD := compD * 0.54
	chapelTop := wallTop + H*0.45
	mmnsAddBox(rig.wall, -chapelW*0.5, wallTop-0.2, -chapelD*0.5, chapelW*0.5, chapelTop, chapelD*0.5)
	mmnsAddGableRoof(rig.roof, 0, 0, chapelTop-0.06, chapelW+0.5, chapelD*0.62, 1.1, true)
	mmnsAddGableRoof(rig.roof, 0, 0, chapelTop-0.06, chapelW*0.62, chapelD+0.5, 1.1, false)

	// Octagonal/cylindrical dome drum, terracotta dome, and wrought-metal cross.
	drumR := math.Min(chapelW, chapelD) * 0.34
	remH := math.Max(2.2, TH-chapelTop)
	drumH := remH * 0.44
	domeH := remH * 0.38
	crossH := remH * 0.22
	mmnsAddCylinderY(rig.wall, 0, 0, chapelTop, chapelTop+drumH, drumR, drumR*0.97, cfg.segments, false, true)
	mmnsAddCylinderY(rig.trim, 0, 0, chapelTop+drumH-0.18, chapelTop+drumH+0.08, drumR*1.06, drumR*1.06, cfg.segments, true, true)
	mmnsAddDome(rig.roof, 0, chapelTop+drumH, 0, drumR*1.04, domeH, cfg.segments)
	mmnsAddCross(rig.accent, 0, chapelTop+drumH+domeH-0.08, 0, crossH, 0.14)
}

// mmnsBuildRuined constructs weathered roofless abbey walls with broken gothic window tracery,
// an intact cloister corner, collapsed bell tower stump, and overgrown mossy courtyard.
func mmnsBuildRuined(cfg mmnsNormalizedOpts, rng *mmnsRNG, rig *mmnsRig) {
	W, D := cfg.width, cfg.depth
	H := cfg.wallHeight
	TH := math.Max(cfg.towerHeight, H*1.7)
	pitchRad := cfg.roofPitch * math.Pi / 180.0

	plinthH := 0.30
	// Grounded weathered stone foundation & overgrown mossy courtyard.
	mmnsAddBox(rig.trim, -W*0.5, 0, -D*0.5, W*0.5, plinthH, D*0.5)
	mmnsAddBox(rig.accent, -W*0.44, plinthH, -D*0.44, W*0.44, plinthH+0.09, D*0.44)

	// Helper to build a jagged, weathered wall segment along X or Z.
	addRuinedWall := func(x0, z0, length, thick, maxH float64, segCount int, alongX bool, collapseBias float64) {
		step := length / float64(segCount)
		for i := 0; i < segCount; i++ {
			t := float64(i) / float64(segCount)
			// Deterministic stepped ruin silhouette.
			hFrac := 0.35 + 0.65*math.Sin((t+collapseBias)*math.Pi*0.85)
			hFrac = math.Max(0.18, math.Min(1.0, hFrac+(rng.Float64()-0.5)*0.32))
			sh := maxH * hFrac
			if alongX {
				sx0 := x0 + float64(i)*step
				mmnsAddBox(rig.wall, sx0, plinthH, z0-thick*0.5, sx0+step+0.02, plinthH+sh, z0+thick*0.5)
			} else {
				sz0 := z0 + float64(i)*step
				mmnsAddBox(rig.wall, x0-thick*0.5, plinthH, sz0, x0+thick*0.5, plinthH+sh, sz0+step+0.02)
			}
		}
	}

	wallT := 0.56
	// South (+Z) and East (+X) heavily ruined perimeter walls.
	addRuinedWall(-W*0.5, D*0.5-wallT*0.5, W, wallT, H*0.82, cfg.bays*2, true, 0.15)
	addRuinedWall(W*0.5-wallT*0.5, -D*0.5, D, wallT, H*0.88, cfg.bays*2, false, 0.35)
	// West (-X) wall mostly intact near NW corner, collapsing southward.
	addRuinedWall(-W*0.5+wallT*0.5, -D*0.5, D, wallT, H*1.02, cfg.bays*2, false, 0.05)

	// Tall standing North (-Z) gothic gable wall with broken pointed window tracery.
	gH := H * 1.42
	winW := math.Min(3.4, W*0.26)
	mmnsAddBox(rig.wall, -W*0.5, plinthH, -D*0.5, -winW*0.5, plinthH+gH*0.92, -D*0.5+wallT)
	mmnsAddBox(rig.wall, winW*0.5, plinthH, -D*0.5, W*0.5, plinthH+gH*0.84, -D*0.5+wallT)
	// Lower sill wall & broken gothic stone mullions inside the open window frame.
	mmnsAddBox(rig.wall, -winW*0.5, plinthH, -D*0.5, winW*0.5, plinthH+H*0.32, -D*0.5+wallT)
	mmnsAddBox(rig.trim, -winW*0.54, plinthH+H*0.30, -D*0.5-0.06, winW*0.54, plinthH+H*0.38, -D*0.5+wallT+0.06)
	// Broken stone mullions & gothic tracery piers.
	mullionCount := mmnsMaxInt(2, cfg.bays-2)
	for m := 1; m < mullionCount; m++ {
		mx := -winW*0.5 + float64(m)*winW/float64(mullionCount)
		mh := H*0.65 + rng.Float64()*H*0.28
		mmnsAddBox(rig.trim, mx-0.09, plinthH+H*0.36, -D*0.5+0.12, mx+0.09, plinthH+mh, -D*0.5+wallT-0.12)
	}
	// Broken gothic arch jambs rising from both sides of the window.
	mmnsAddBox(rig.trim, -winW*0.56, plinthH+H*0.36, -D*0.5-0.04, -winW*0.44, plinthH+gH*0.96, -D*0.5+wallT+0.04)
	mmnsAddBox(rig.trim, winW*0.44, plinthH+H*0.36, -D*0.5-0.04, winW*0.56, plinthH+gH*0.86, -D*0.5+wallT+0.04)

	// Intact Northwest cloister corner (-X, -Z) with standing arched walkway & surviving partial roof.
	wingW := math.Max(2.2, math.Min(W, D)*0.22)
	cornerSpanX := W * 0.46
	cornerSpanZ := D * 0.46
	intactBays := mmnsMaxInt(2, cfg.bays/2)
	mmnsAddArchArcade(rig.wall, rig.trim, rig.wood, -W*0.5+wingW, -D*0.5+wingW, cornerSpanX-wingW, 0.38, plinthH, H*0.80, intactBays, cfg.segments, true)
	mmnsAddArchArcade(rig.wall, rig.trim, rig.wood, -W*0.5+wingW, -D*0.5+wingW, cornerSpanZ-wingW, 0.38, plinthH, H*0.80, intactBays, cfg.segments, false)

	// Surviving patch of slate roof & exposed timber rafters over the NW cloister corner.
	roofRise := math.Max(0.9, wingW*0.55*math.Tan(pitchRad))
	mmnsAddGableRoof(rig.roof, -W*0.5+wingW*0.5, -D*0.5+cornerSpanZ*0.45, plinthH+H*0.82, wingW+0.5, cornerSpanZ*0.85, roofRise, false)
	for r := 0; r < 5; r++ {
		rx := -W*0.5 + wingW + float64(r)*(cornerSpanX-wingW)/4.5
		mmnsAddBox(rig.wood, rx-0.08, plinthH+H*0.80, -D*0.5+0.2, rx+0.08, plinthH+H*0.94, -D*0.5+wingW+0.2)
	}

	// Partially collapsed Northeast bell tower stump (+X, -Z) with exposed timber joists.
	towerW := math.Max(3.0, math.Min(W, D)*0.21)
	towerCX := W*0.5 - towerW*0.52
	towerCZ := -D*0.5 + towerW*0.52
	stumpH := TH * 0.72
	mmnsAddBox(rig.wall, towerCX-towerW*0.5, plinthH, towerCZ-towerW*0.5, towerCX+towerW*0.5, stumpH*0.82, towerCZ+towerW*0.5)
	// Jagged broken upper tower walls.
	mmnsAddBox(rig.wall, towerCX-towerW*0.5, stumpH*0.80, towerCZ-towerW*0.5, towerCX+towerW*0.18, stumpH, towerCZ-towerW*0.5+0.55)
	mmnsAddBox(rig.wall, towerCX+towerW*0.5-0.55, stumpH*0.80, towerCZ-towerW*0.5, towerCX+towerW*0.5, stumpH*0.94, towerCZ+towerW*0.25)
	// Exposed weathered timber floor beams inside the tower.
	for b := 0; b < 3; b++ {
		bz := towerCZ - towerW*0.32 + float64(b)*towerW*0.32
		mmnsAddBox(rig.wood, towerCX-towerW*0.48, stumpH*0.62, bz-0.09, towerCX+towerW*0.48, stumpH*0.62+0.18, bz+0.09)
	}

	// Scattered fallen masonry rubble blocks & mossy mounds in the courtyard.
	rubbleCount := 8 + cfg.bays
	for i := 0; i < rubbleCount; i++ {
		rx := (rng.Float64() - 0.5) * W * 0.68
		rz := (rng.Float64() - 0.5) * D * 0.68
		rw := 0.35 + rng.Float64()*0.75
		rd := 0.35 + rng.Float64()*0.65
		rh := 0.22 + rng.Float64()*0.48
		if i%3 == 0 {
			mmnsAddTaperedBox(rig.accent, rx, rz, plinthH+0.04, plinthH+0.04+rh*0.75, rw*1.2, rd*1.2, rw*0.7, rd*0.7)
		} else {
			mmnsAddBox(rig.trim, rx-rw*0.5, plinthH+0.04, rz-rd*0.5, rx+rw*0.5, plinthH+0.04+rh, rz+rd*0.5)
		}
	}
}

func mmnsMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mmnsNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mmnsRNG struct {
	state uint64
}

func mmnsNewRNG(seed int64) *mmnsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mmnsRNG{state: s}
}

func (r *mmnsRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mmnsRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mmnsCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mmnsCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mmnsCleanZero(v[0]), mmnsCleanZero(v[1]), mmnsCleanZero(v[2])}
}

func mmnsIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mmnsParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mmnsSRGBToLinear(float64(r) / 255.0),
		mmnsSRGBToLinear(float64(g) / 255.0),
		mmnsSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mmnsSRGBToLinear(c float64) float64 {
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

func mmnsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshmonastery-*.tmp")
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
