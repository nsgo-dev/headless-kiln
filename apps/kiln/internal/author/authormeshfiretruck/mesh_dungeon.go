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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mdngDefaultPreset     = "corridor"
	mdngDefaultLength     = 8.0
	mdngDefaultWidth      = 4.4
	mdngDefaultHeight     = 4.0
	mdngDefaultBays       = 3
	mdngDefaultTorches    = true
	mdngDefaultPillars    = true
	mdngDefaultSegments   = 12
	mdngDefaultSeed       = int64(1)
	mdngDefaultStoneColor = "#5c5a57"
	mdngDefaultFloorColor = "#434240"
	mdngDefaultIronColor  = "#2a2d32"
	mdngDefaultGlowColor  = "#ff7420"
	mdngDefaultWaterColor = "#24423b"
	mdngDefaultWoodColor  = "#4d3826"

	mdngMinBays     = 1
	mdngMaxBays     = 12
	mdngMinSegments = 6
	mdngMaxSegments = 48
)

// MeshDungeonOptions configures BuildMeshDungeon and WriteMeshDungeonGLB.
type MeshDungeonOptions struct {
	Preset     string
	Length     float64
	Width      float64
	Height     float64
	Bays       int
	Torches    bool
	Pillars    bool
	Segments   int
	Seed       int64
	StoneColor string
	FloorColor string
	IronColor  string
	GlowColor  string
	WaterColor string
}

// DefaultMeshDungeonOptions returns the default modular dungeon level-kit generator options.
func DefaultMeshDungeonOptions() MeshDungeonOptions {
	return MeshDungeonOptions{
		Preset:     mdngDefaultPreset,
		Length:     mdngDefaultLength,
		Width:      mdngDefaultWidth,
		Height:     mdngDefaultHeight,
		Bays:       mdngDefaultBays,
		Torches:    mdngDefaultTorches,
		Pillars:    mdngDefaultPillars,
		Segments:   mdngDefaultSegments,
		Seed:       mdngDefaultSeed,
		StoneColor: mdngDefaultStoneColor,
		FloorColor: mdngDefaultFloorColor,
		IronColor:  mdngDefaultIronColor,
		GlowColor:  mdngDefaultGlowColor,
		WaterColor: mdngDefaultWaterColor,
	}
}

// MeshDungeonReport summarizes a BuildMeshDungeon or WriteMeshDungeonGLB run.
type MeshDungeonReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Bays      int        `json:"bays"`
	Torches   bool       `json:"torches"`
	Pillars   bool       `json:"pillars"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdngNormalizedOpts struct {
	preset     string
	length     float64
	width      float64
	height     float64
	bays       int
	torches    bool
	pillars    bool
	segments   int
	seed       int64
	stoneColor [3]float64
	floorColor [3]float64
	ironColor  [3]float64
	glowColor  [3]float64
	waterColor [3]float64
}

func mdngNormalizeOptions(opts MeshDungeonOptions) (mdngNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mdngDefaultPreset
	}
	switch preset {
	case "corridor", "hall", "prison", "flooded", "obsidian":
	default:
		return mdngNormalizedOpts{}, fmt.Errorf("gen mesh dungeon: unsupported preset %q (want corridor, hall, prison, flooded, or obsidian)", opts.Preset)
	}

	if !mdngIsFinite(opts.Length) || opts.Length <= 0 {
		return mdngNormalizedOpts{}, fmt.Errorf("gen mesh dungeon: length must be finite and > 0, got %v", opts.Length)
	}
	if !mdngIsFinite(opts.Width) || opts.Width <= 0 {
		return mdngNormalizedOpts{}, fmt.Errorf("gen mesh dungeon: width must be finite and > 0, got %v", opts.Width)
	}
	if !mdngIsFinite(opts.Height) || opts.Height <= 0 {
		return mdngNormalizedOpts{}, fmt.Errorf("gen mesh dungeon: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Bays < mdngMinBays || opts.Bays > mdngMaxBays {
		return mdngNormalizedOpts{}, fmt.Errorf("gen mesh dungeon: bays must be in [%d, %d], got %d", mdngMinBays, mdngMaxBays, opts.Bays)
	}
	if opts.Segments < mdngMinSegments || opts.Segments > mdngMaxSegments {
		return mdngNormalizedOpts{}, fmt.Errorf("gen mesh dungeon: segments must be in [%d, %d], got %d", mdngMinSegments, mdngMaxSegments, opts.Segments)
	}

	parseColor := func(raw, def, label string) ([3]float64, error) {
		val := strings.TrimSpace(raw)
		if val == "" {
			val = def
		}
		c, err := mdngParseHexRGBLinear(val)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	stoneColor, err := parseColor(opts.StoneColor, mdngDefaultStoneColor, "stone-color")
	if err != nil {
		return mdngNormalizedOpts{}, err
	}
	floorColor, err := parseColor(opts.FloorColor, mdngDefaultFloorColor, "floor-color")
	if err != nil {
		return mdngNormalizedOpts{}, err
	}
	ironColor, err := parseColor(opts.IronColor, mdngDefaultIronColor, "iron-color")
	if err != nil {
		return mdngNormalizedOpts{}, err
	}
	glowColor, err := parseColor(opts.GlowColor, mdngDefaultGlowColor, "glow-color")
	if err != nil {
		return mdngNormalizedOpts{}, err
	}
	waterColor, err := parseColor(opts.WaterColor, mdngDefaultWaterColor, "water-color")
	if err != nil {
		return mdngNormalizedOpts{}, err
	}

	return mdngNormalizedOpts{
		preset:     preset,
		length:     opts.Length,
		width:      opts.Width,
		height:     opts.Height,
		bays:       opts.Bays,
		torches:    opts.Torches,
		pillars:    opts.Pillars,
		segments:   opts.Segments,
		seed:       opts.Seed,
		stoneColor: stoneColor,
		floorColor: floorColor,
		ironColor:  ironColor,
		glowColor:  glowColor,
		waterColor: waterColor,
	}, nil
}

type mdngBuckets struct {
	stone *mdngSubmesh
	floor *mdngSubmesh
	iron  *mdngSubmesh
	wood  *mdngSubmesh
	glow  *mdngSubmesh
	water *mdngSubmesh
}

// BuildMeshDungeon constructs a deterministic procedural modular RPG dungeon room or corridor model.
func BuildMeshDungeon(opts MeshDungeonOptions) (*scenemodel.Built, MeshDungeonReport, error) {
	cfg, err := mdngNormalizeOptions(opts)
	if err != nil {
		return nil, MeshDungeonReport{}, err
	}

	b := &mdngBuckets{
		stone: &mdngSubmesh{},
		floor: &mdngSubmesh{},
		iron:  &mdngSubmesh{},
		wood:  &mdngSubmesh{},
		glow:  &mdngSubmesh{},
		water: &mdngSubmesh{},
	}
	rng := mdngNewRNG(cfg.seed)

	switch cfg.preset {
	case "corridor":
		mdngBuildCorridor(cfg, rng, b)
	case "hall":
		mdngBuildHall(cfg, rng, b)
	case "prison":
		mdngBuildPrison(cfg, rng, b)
	case "flooded":
		mdngBuildFlooded(cfg, rng, b)
	case "obsidian":
		mdngBuildObsidian(cfg, rng, b)
	}

	stoneRough := float32(0.88)
	stoneMetal := float32(0.02)
	floorRough := float32(0.82)
	floorMetal := float32(0.02)
	glowIntensity := float32(2.4)
	switch cfg.preset {
	case "flooded":
		stoneRough = 0.70
		floorRough = 0.62
	case "obsidian":
		stoneRough = 0.64
		stoneMetal = 0.10
		floorRough = 0.56
		floorMetal = 0.12
		glowIntensity = 3.0
	}

	woodColor, _ := mdngParseHexRGBLinear(mdngDefaultWoodColor)

	type mdngMatSlot struct {
		sub *mdngSubmesh
		mat scenemodel.Material
	}
	slots := []mdngMatSlot{
		{
			sub: b.stone,
			mat: scenemodel.Material{
				Name:      "dungeon_stone",
				BaseColor: math3d.Vec4{X: float32(cfg.stoneColor[0]), Y: float32(cfg.stoneColor[1]), Z: float32(cfg.stoneColor[2]), W: 1.0},
				Roughness: stoneRough,
				Metallic:  stoneMetal,
			},
		},
		{
			sub: b.floor,
			mat: scenemodel.Material{
				Name:      "dungeon_floor",
				BaseColor: math3d.Vec4{X: float32(cfg.floorColor[0]), Y: float32(cfg.floorColor[1]), Z: float32(cfg.floorColor[2]), W: 1.0},
				Roughness: floorRough,
				Metallic:  floorMetal,
			},
		},
		{
			sub: b.iron,
			mat: scenemodel.Material{
				Name:      "dungeon_iron",
				BaseColor: math3d.Vec4{X: float32(cfg.ironColor[0]), Y: float32(cfg.ironColor[1]), Z: float32(cfg.ironColor[2]), W: 1.0},
				Roughness: 0.38,
				Metallic:  0.86,
			},
		},
		{
			sub: b.wood,
			mat: scenemodel.Material{
				Name:      "dungeon_wood",
				BaseColor: math3d.Vec4{X: float32(woodColor[0]), Y: float32(woodColor[1]), Z: float32(woodColor[2]), W: 1.0},
				Roughness: 0.78,
				Metallic:  0.0,
			},
		},
		{
			sub: b.glow,
			mat: scenemodel.Material{
				Name:      "dungeon_glow",
				BaseColor: math3d.Vec4{X: float32(cfg.glowColor[0]), Y: float32(cfg.glowColor[1]), Z: float32(cfg.glowColor[2]), W: 1.0},
				Emissive: math3d.Vec3{
					X: float32(cfg.glowColor[0]) * glowIntensity,
					Y: float32(cfg.glowColor[1]) * glowIntensity,
					Z: float32(cfg.glowColor[2]) * glowIntensity,
				},
				Roughness: 0.25,
				Metallic:  0.0,
			},
		},
		{
			sub: b.water,
			mat: scenemodel.Material{
				Name:      "dungeon_water",
				BaseColor: math3d.Vec4{X: float32(cfg.waterColor[0]), Y: float32(cfg.waterColor[1]), Z: float32(cfg.waterColor[2]), W: 1.0},
				Roughness: 0.08,
				Metallic:  0.05,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   sl.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("dungeon")
	if err := root.AddChild(node); err != nil {
		return nil, MeshDungeonReport{}, fmt.Errorf("gen mesh dungeon: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dungeon": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "dungeon",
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

	rep := MeshDungeonReport{
		Preset:    cfg.preset,
		Length:    cfg.length,
		Width:     cfg.width,
		Height:    cfg.height,
		Bays:      cfg.bays,
		Torches:   cfg.torches,
		Pillars:   cfg.pillars,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mdngCleanVec3(bMin),
		BoundsMax: mdngCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshDungeonGLB generates a procedural dungeon module and writes it atomically to outPath.
func WriteMeshDungeonGLB(outPath string, opts MeshDungeonOptions) (MeshDungeonReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshDungeonReport{}, errors.New("gen mesh dungeon: output path is required")
	}

	built, rep, err := BuildMeshDungeon(opts)
	if err != nil {
		return MeshDungeonReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshDungeonReport{}, fmt.Errorf("gen mesh dungeon: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshDungeonReport{}, fmt.Errorf("gen mesh dungeon: mkdir: %w", err)
	}
	if err := mdngWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshDungeonReport{}, fmt.Errorf("gen mesh dungeon: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mdngSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mdngSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mdngSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mdngNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mdngSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mdngSubmesh) AddQuad(a, b, c, d mdngVec3, nx, ny, nz, u0, v0, u1, v1 float64) {
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, u1, v0)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

func (m *mdngSubmesh) AddFlatQuad(a, b, c, d mdngVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := mdngTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	m.AddQuad(a, b, c, d, nx, ny, nz, u0, v0, u1, v1)
}

type mdngVec3 struct {
	x, y, z float64
}

func mdngAdd(a, b mdngVec3) mdngVec3 { return mdngVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mdngSub(a, b mdngVec3) mdngVec3 { return mdngVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mdngScale(a mdngVec3, s float64) mdngVec3 { return mdngVec3{a.x * s, a.y * s, a.z * s} }

func mdngCross(a, b mdngVec3) mdngVec3 {
	return mdngVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mdngUnit(a mdngVec3) mdngVec3 {
	nx, ny, nz := mdngNormalize3(a.x, a.y, a.z)
	return mdngVec3{nx, ny, nz}
}

func mdngOrthoBasis(axis mdngVec3) (mdngVec3, mdngVec3, mdngVec3) {
	w := mdngUnit(axis)
	ref := mdngVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mdngVec3{1, 0, 0}
	}
	u := mdngUnit(mdngCross(ref, w))
	v := mdngUnit(mdngCross(w, u))
	return u, v, w
}

// mdngAddBox adds an axis-aligned box with outward normals and world-scaled box UVs.
func mdngAddBox(m *mdngSubmesh, x0, y0, z0, x1, y1, z1, uvScale float64) {
	if x1 <= x0+1e-7 || y1 <= y0+1e-7 || z1 <= z0+1e-7 {
		return
	}
	if uvScale <= 0 {
		uvScale = 1.0
	}
	dx := (x1 - x0) * uvScale
	dy := (y1 - y0) * uvScale
	dz := (z1 - z0) * uvScale

	// +Z face
	m.AddQuad(
		mdngVec3{x0, y0, z1}, mdngVec3{x1, y0, z1}, mdngVec3{x1, y1, z1}, mdngVec3{x0, y1, z1},
		0, 0, 1, 0, 0, dx, dy,
	)
	// -Z face
	m.AddQuad(
		mdngVec3{x1, y0, z0}, mdngVec3{x0, y0, z0}, mdngVec3{x0, y1, z0}, mdngVec3{x1, y1, z0},
		0, 0, -1, 0, 0, dx, dy,
	)
	// +X face
	m.AddQuad(
		mdngVec3{x1, y0, z1}, mdngVec3{x1, y0, z0}, mdngVec3{x1, y1, z0}, mdngVec3{x1, y1, z1},
		1, 0, 0, 0, 0, dz, dy,
	)
	// -X face
	m.AddQuad(
		mdngVec3{x0, y0, z0}, mdngVec3{x0, y0, z1}, mdngVec3{x0, y1, z1}, mdngVec3{x0, y1, z0},
		-1, 0, 0, 0, 0, dz, dy,
	)
	// +Y face
	m.AddQuad(
		mdngVec3{x0, y1, z1}, mdngVec3{x1, y1, z1}, mdngVec3{x1, y1, z0}, mdngVec3{x0, y1, z0},
		0, 1, 0, 0, 0, dx, dz,
	)
	// -Y face
	m.AddQuad(
		mdngVec3{x0, y0, z0}, mdngVec3{x1, y0, z0}, mdngVec3{x1, y0, z1}, mdngVec3{x0, y0, z1},
		0, -1, 0, 0, 0, dx, dz,
	)
}

// mdngAddCylinderOriented adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mdngAddCylinderOriented(m *mdngSubmesh, p0, p1 mdngVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mdngSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mdngOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mdngVec3, rad, angle float64) mdngVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mdngAdd(base, mdngAdd(mdngScale(uAxis, rad*c), mdngScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mdngVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mdngAdd(mdngScale(uAxis, c), mdngScale(vAxis, s))
		return mdngUnit(mdngAdd(mdngScale(radDir, nr), mdngScale(wAxis, nw)))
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
		nStart := mdngScale(wAxis, -1)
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

// mdngAddTorusOriented builds a closed torus ring centered at center with normal along axis.
func mdngAddTorusOriented(m *mdngSubmesh, center, axis mdngVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mdngOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mdngVec3, mdngVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mdngAdd(mdngScale(uAxis, ca), mdngScale(vAxis, sa))
		n := mdngUnit(mdngAdd(mdngScale(radDir, cb), mdngScale(wAxis, sb)))
		p := mdngAdd(center, mdngAdd(mdngScale(radDir, majorR+minorR*cb), mdngScale(wAxis, minorR*sb)))
		return p, n
	}

	for i := 0; i < majorSegs; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(majorSegs)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(majorSegs)
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			b0 := 2.0 * math.Pi * float64(j) / float64(minorSegs)
			b1 := 2.0 * math.Pi * float64(j+1) / float64(minorSegs)
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)

			p00, n00 := ringPtNorm(a0, b0)
			p10, n10 := ringPtNorm(a1, b0)
			p11, n11 := ringPtNorm(a1, b1)
			p01, n01 := ringPtNorm(a0, b1)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u0, v1)

			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}
}

// mdngAddChainArc builds a drooping catenary chain of links between start and end points.
func mdngAddChainArc(m *mdngSubmesh, start, end mdngVec3, sag, linkR float64, links int) {
	if links < 3 || linkR <= 0 {
		return
	}
	pts := make([]mdngVec3, links+1)
	for i := 0; i <= links; i++ {
		t := float64(i) / float64(links)
		p := mdngVec3{
			x: start.x + (end.x-start.x)*t,
			y: start.y + (end.y-start.y)*t - sag*4.0*t*(1.0-t),
			z: start.z + (end.z-start.z)*t,
		}
		if p.y < linkR*1.5 {
			p.y = linkR * 1.5
		}
		pts[i] = p
	}
	for i := 0; i < links; i++ {
		mdngAddCylinderOriented(m, pts[i], pts[i+1], linkR, linkR, 6, float64(i)*0.5, false, true, true)
	}
}

// mdngArchCurvePt returns a point on a pointed Gothic arch spanning [-halfSpan, +halfSpan]
// from springY to apexY for parameter u in [-1, 1] (0 is the pointed crown).
func mdngArchCurvePt(u, halfSpan, springY, apexY, sharpness float64) (float64, float64) {
	au := math.Abs(u)
	if au > 1 {
		au = 1
	}
	// Blend circular quarter-arc with pointed ogival rise.
	rise := apexY - springY
	ang := (1.0 - au) * (math.Pi * 0.5)
	// Pointed profile: x = sign(u) * halfSpan * cos(ang)^sharpness, y = springY + rise * sin(ang)
	x := math.Copysign(halfSpan*math.Pow(math.Cos(ang), sharpness), u)
	y := springY + rise*math.Sin(ang)
	return x, y
}

// mdngAddVaultExtrusion extrudes a pointed arch ring between z0 and z1, bounded on the outside
// by outerHalfX and outerTopY so the roof shell is closed and reaches exact outerTopY.
func mdngAddVaultExtrusion(m *mdngSubmesh, z0, z1, innerHalfX, outerHalfX, springY, innerApexY, outerTopY, sharpness float64, segs int, capEnds bool) {
	if z1 <= z0+1e-7 || segs < 4 {
		return
	}
	halfSegs := segs / 2
	if halfSegs < 3 {
		halfSegs = 3
	}
	totalSegs := halfSegs * 2

	innerX := make([]float64, totalSegs+1)
	innerY := make([]float64, totalSegs+1)
	outerX := make([]float64, totalSegs+1)
	outerY := make([]float64, totalSegs+1)

	for i := 0; i <= totalSegs; i++ {
		u := -1.0 + 2.0*float64(i)/float64(totalSegs)
		ix, iy := mdngArchCurvePt(u, innerHalfX, springY, innerApexY, sharpness)
		ox, oy := mdngArchCurvePt(u, outerHalfX, springY, outerTopY, sharpness)
		if oy > outerTopY {
			oy = outerTopY
		}
		innerX[i], innerY[i] = ix, iy
		outerX[i], outerY[i] = ox, oy
	}

	zLen := z1 - z0
	for i := 0; i < totalSegs; i++ {
		u0 := float64(i) / float64(totalSegs)
		u1 := float64(i+1) / float64(totalSegs)

		// Intrados (underside facing into the room).
		p00 := mdngVec3{innerX[i], innerY[i], z0}
		p10 := mdngVec3{innerX[i+1], innerY[i+1], z0}
		p11 := mdngVec3{innerX[i+1], innerY[i+1], z1}
		p01 := mdngVec3{innerX[i], innerY[i], z1}
		m.AddFlatQuad(p00, p10, p11, p01, u0*2, 0, u1*2, zLen*0.5)

		// Extrados (outer roof surface).
		q00 := mdngVec3{outerX[i], outerY[i], z0}
		q10 := mdngVec3{outerX[i+1], outerY[i+1], z0}
		q11 := mdngVec3{outerX[i+1], outerY[i+1], z1}
		q01 := mdngVec3{outerX[i], outerY[i], z1}
		m.AddFlatQuad(q01, q11, q10, q00, u0*2, 0, u1*2, zLen*0.5)

		if capEnds {
			// Front face at z1 (+Z normal).
			m.AddQuad(p01, p11, q11, q01, 0, 0, 1, u0, 0, u1, 0.5)
			// Back face at z0 (-Z normal).
			m.AddQuad(p10, p00, q00, q10, 0, 0, -1, u0, 0, u1, 0.5)
		}
	}

	// Bottom spring caps at i=0 (-X) and i=totalSegs (+X).
	m.AddQuad(
		mdngVec3{outerX[0], outerY[0], z0},
		mdngVec3{innerX[0], innerY[0], z0},
		mdngVec3{innerX[0], innerY[0], z1},
		mdngVec3{outerX[0], outerY[0], z1},
		0, -1, 0, 0, 0, 0.5, zLen*0.5,
	)
	last := totalSegs
	m.AddQuad(
		mdngVec3{innerX[last], innerY[last], z0},
		mdngVec3{outerX[last], outerY[last], z0},
		mdngVec3{outerX[last], outerY[last], z1},
		mdngVec3{innerX[last], innerY[last], z1},
		0, -1, 0, 0, 0, 0.5, zLen*0.5,
	)
}

// mdngAddFlagstoneFloor builds a solid floor base topped with deterministic individual flagstone slabs.
func mdngAddFlagstoneFloor(floor *mdngSubmesh, x0, x1, z0, z1, yBase, yTop float64, cols, rows int, rng *mdngRNG) {
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	// Solid foundation slab grounded at yBase so no mortar cracks show through.
	subTop := yTop - 0.035
	if subTop < yBase+0.02 {
		subTop = yBase + 0.02
	}
	mdngAddBox(floor, x0, yBase, z0, x1, subTop, z1, 0.5)

	cellW := (x1 - x0) / float64(cols)
	cellL := (z1 - z0) / float64(rows)
	gap := math.Min(cellW, cellL) * 0.035
	if gap > 0.025 {
		gap = 0.025
	}

	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			sx0 := x0 + float64(c)*cellW + gap
			sx1 := x0 + float64(c+1)*cellW - gap
			sz0 := z0 + float64(r)*cellL + gap
			sz1 := z0 + float64(r+1)*cellL - gap
			jitter := (rng.Float64() - 0.5) * 0.014
			mdngAddBox(floor, sx0, subTop-0.005, sz0, sx1, yTop+jitter, sz1, 0.8)
		}
	}
}

// mdngAddTorchSconce builds a wall-mounted forged-iron torch sconce with wooden shaft and glowing flame.
// inwardSign is +1 for -X wall (pointing toward +X) and -1 for +X wall (pointing toward -X).
func mdngAddTorchSconce(iron, wood, glow *mdngSubmesh, wallX, y, z, inwardSign, scale float64, segs int, spiked bool) {
	s := scale
	if s <= 0 {
		s = 1.0
	}
	cSegs := segs / 2
	if cSegs < 6 {
		cSegs = 6
	}
	if cSegs > 12 {
		cSegs = 12
	}

	// Forged iron backplate flush with wall.
	plateT := 0.028 * s
	plateH := 0.34 * s
	plateW := 0.13 * s
	if inwardSign > 0 {
		mdngAddBox(iron, wallX, y-plateH*0.5, z-plateW*0.5, wallX+plateT, y+plateH*0.5, z+plateW*0.5, 2.0)
	} else {
		mdngAddBox(iron, wallX-plateT, y-plateH*0.5, z-plateW*0.5, wallX, y+plateH*0.5, z+plateW*0.5, 2.0)
	}

	// Horizontal support arm + sconce collar ring.
	armLen := 0.20 * s
	collarX := wallX + inwardSign*armLen
	mdngAddCylinderOriented(iron, mdngVec3{wallX, y - 0.02*s, z}, mdngVec3{collarX, y + 0.02*s, z}, 0.018*s, 0.016*s, 6, 0, true, true, true)
	mdngAddTorusOriented(iron, mdngVec3{collarX, y + 0.03*s, z}, mdngVec3{0, 1, 0}, 0.055*s, 0.012*s, cSegs, 6)

	if spiked {
		// Upper and lower volcanic iron spikes on the backplate and bracket.
		mdngAddCylinderOriented(iron, mdngVec3{wallX + inwardSign*plateT, y + plateH*0.42, z}, mdngVec3{wallX + inwardSign*0.10*s, y + plateH*0.78, z}, 0.022*s, 0.002*s, 4, math.Pi/4, true, true, true)
		mdngAddCylinderOriented(iron, mdngVec3{wallX + inwardSign*plateT, y - plateH*0.42, z}, mdngVec3{wallX + inwardSign*0.09*s, y - plateH*0.78, z}, 0.022*s, 0.002*s, 4, math.Pi/4, true, true, true)
		mdngAddCylinderOriented(iron, mdngVec3{collarX, y - 0.02*s, z}, mdngVec3{collarX + inwardSign*0.05*s, y - 0.18*s, z}, 0.020*s, 0.002*s, 4, math.Pi/4, true, true, true)
	}

	// Angled torch handle (wood) + iron cup.
	basePt := mdngVec3{collarX - inwardSign*0.05*s, y - 0.24*s, z}
	cupBot := mdngVec3{collarX + inwardSign*0.04*s, y + 0.16*s, z}
	cupTop := mdngVec3{collarX + inwardSign*0.065*s, y + 0.25*s, z}
	mdngAddCylinderOriented(wood, basePt, cupBot, 0.019*s, 0.030*s, cSegs, 0, false, true, true)
	mdngAddCylinderOriented(iron, cupBot, cupTop, 0.036*s, 0.062*s, cSegs, 0, true, true, true)

	// Emissive flame crown (layered diamond/cone tongues).
	flameMid := mdngVec3{cupTop.x + inwardSign*0.01*s, cupTop.y + 0.09*s, z}
	flameTip := mdngVec3{cupTop.x + inwardSign*0.015*s, cupTop.y + 0.24*s, z}
	mdngAddCylinderOriented(glow, cupTop, flameMid, 0.048*s, 0.056*s, 6, 0, false, true, false)
	mdngAddCylinderOriented(glow, flameMid, flameTip, 0.056*s, 0.004*s, 6, math.Pi/6, false, false, true)
}

// mdngAddHangingBrazier builds a chained ceiling-hung iron brazier with glowing embers.
func mdngAddHangingBrazier(iron, glow *mdngSubmesh, cx, cy, cz, ceilingY, bowlR float64, segs int) {
	cSegs := segs
	if cSegs < 8 {
		cSegs = 8
	}
	if cSegs > 24 {
		cSegs = 24
	}

	// Iron bowl body + rim torus + bottom finial.
	mdngAddCylinderOriented(iron, mdngVec3{cx, cy - bowlR*0.42, cz}, mdngVec3{cx, cy, cz}, bowlR*0.45, bowlR, cSegs, 0, true, true, true)
	mdngAddTorusOriented(iron, mdngVec3{cx, cy, cz}, mdngVec3{0, 1, 0}, bowlR*1.02, bowlR*0.09, cSegs, 6)
	mdngAddCylinderOriented(iron, mdngVec3{cx, cy - bowlR*0.42, cz}, mdngVec3{cx, cy - bowlR*0.72, cz}, bowlR*0.18, bowlR*0.03, 6, 0, true, false, true)

	// Ceiling anchor ring + 3 suspension chains.
	anchorY := ceilingY - 0.04
	if anchorY < cy+bowlR*0.8 {
		anchorY = cy + bowlR*0.8
	}
	mdngAddTorusOriented(iron, mdngVec3{cx, anchorY, cz}, mdngVec3{1, 0, 0}, bowlR*0.20, bowlR*0.045, 10, 6)
	for i := 0; i < 3; i++ {
		ang := 2.0 * math.Pi * float64(i) / 3.0
		pRim := mdngVec3{cx + bowlR*0.95*math.Cos(ang), cy + bowlR*0.04, cz + bowlR*0.95*math.Sin(ang)}
		pTop := mdngVec3{cx + bowlR*0.12*math.Cos(ang), anchorY, cz + bowlR*0.12*math.Sin(ang)}
		mdngAddCylinderOriented(iron, pRim, pTop, bowlR*0.038, bowlR*0.038, 6, float64(i), false, true, true)
	}

	// Emissive coal mound and central flame tongues.
	mdngAddCylinderOriented(glow, mdngVec3{cx, cy - bowlR*0.04, cz}, mdngVec3{cx, cy + bowlR*0.24, cz}, bowlR*0.82, bowlR*0.48, 8, 0, false, true, true)
	mdngAddCylinderOriented(glow, mdngVec3{cx, cy + bowlR*0.20, cz}, mdngVec3{cx, cy + bowlR*0.78, cz}, bowlR*0.42, bowlR*0.03, 6, math.Pi/6, false, false, true)
}

// mdngAddWallPilaster builds a stepped stone pilaster attached to a side wall.
func mdngAddWallPilaster(stone *mdngSubmesh, innerWallX, inwardSign, zCenter, floorY, springY, depth, width float64) {
	x0 := innerWallX
	x1 := innerWallX + inwardSign*depth
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	hw := width * 0.5
	// Base plinth
	plinthH := math.Min(0.32, (springY-floorY)*0.16)
	mdngAddBox(stone, x0-0.02, floorY, zCenter-hw*1.18, x1+0.02, floorY+plinthH, zCenter+hw*1.18, 0.8)
	// Shaft
	capH := math.Min(0.28, (springY-floorY)*0.14)
	mdngAddBox(stone, x0, floorY+plinthH, zCenter-hw, x1, springY-capH, zCenter+hw, 0.8)
	// Capital
	mdngAddBox(stone, x0-0.03, springY-capH, zCenter-hw*1.22, x1+0.03, springY+0.02, zCenter+hw*1.22, 0.8)
}

// mdngAddSquarePillar builds a freestanding RPG dungeon square stone pillar with stepped plinth and capital.
func mdngAddSquarePillar(stone *mdngSubmesh, cx, cz, floorY, topY, shaftW float64) {
	h := topY - floorY
	if h <= 0.1 {
		return
	}
	hw := shaftW * 0.5
	plinthH1 := math.Min(0.20, h*0.09)
	plinthH2 := math.Min(0.16, h*0.07)
	capH1 := math.Min(0.16, h*0.07)
	capH2 := math.Min(0.22, h*0.09)

	mdngAddBox(stone, cx-hw*1.38, floorY, cz-hw*1.38, cx+hw*1.38, floorY+plinthH1, cz+hw*1.38, 0.8)
	mdngAddBox(stone, cx-hw*1.18, floorY+plinthH1, cz-hw*1.18, cx+hw*1.18, floorY+plinthH1+plinthH2, cz+hw*1.18, 0.8)
	mdngAddBox(stone, cx-hw, floorY+plinthH1+plinthH2, cz-hw, cx+hw, topY-capH1-capH2, cz+hw, 0.8)
	mdngAddBox(stone, cx-hw*1.20, topY-capH1-capH2, cz-hw*1.20, cx+hw*1.20, topY-capH2, cz+hw*1.20, 0.8)
	mdngAddBox(stone, cx-hw*1.42, topY-capH2, cz-hw*1.42, cx+hw*1.42, topY, cz+hw*1.42, 0.8)
}

// mdngAddDoorwayFrame builds a heavy arched stone doorway frame at zCenter (either end of a corridor).
func mdngAddDoorwayFrame(stone, floor *mdngSubmesh, zCenter, frameDepth, halfW, wallT, floorY, springY, H float64, segs int) {
	z0 := zCenter - frameDepth*0.5
	z1 := zCenter + frameDepth*0.5
	innerHalfX := halfW - wallT
	jambW := math.Min(innerHalfX*0.24, 0.42)
	doorHalfX := innerHalfX - jambW
	if doorHalfX < 0.35 {
		doorHalfX = innerHalfX * 0.65
		jambW = innerHalfX - doorHalfX
	}

	// Threshold slab.
	mdngAddBox(floor, -innerHalfX, 0, z0, innerHalfX, floorY+0.025, z1, 0.8)

	// Heavy stone jamb piers on both sides.
	mdngAddBox(stone, -halfW, 0, z0, -doorHalfX, springY, z1, 0.7)
	mdngAddBox(stone, doorHalfX, 0, z0, halfW, springY, z1, 0.7)

	// Pointed doorway arch surround reaching exact H.
	mdngAddVaultExtrusion(stone, z0, z1, doorHalfX, halfW, springY, H-(H-springY)*0.22, H, 1.15, segs, true)
}

// mdngBuildCorridor builds a modular flagstone dungeon passage with ribbed pointed stone ceiling arches,
// recessed wall niches, wall-mounted iron torch sconces with glowing embers, and heavy arched doorway frames.
func mdngBuildCorridor(cfg mdngNormalizedOpts, rng *mdngRNG, b *mdngBuckets) {
	L, W, H := cfg.length, cfg.width, cfg.height
	halfW := W * 0.5
	halfL := L * 0.5
	wallT := math.Max(0.24, math.Min(0.55, W*0.12))
	innerHalfX := halfW - wallT
	floorY := math.Min(0.18, H*0.05)
	springY := H * 0.58
	vaultApexInner := H - math.Max(0.18, H*0.065)
	bayLen := L / float64(cfg.bays)

	// Flagstone floor.
	cols := int(math.Max(3, math.Round(W/0.75)))
	rows := int(math.Max(4, math.Round(L/0.85)))
	mdngAddFlagstoneFloor(b.floor, -innerHalfX, innerHalfX, -halfL, halfL, 0, floorY, cols, rows, rng)

	// Side walls with recessed bay niches and cornice ledges.
	dadoH := floorY + math.Min(0.55, (springY-floorY)*0.24)
	corniceH := math.Min(0.18, H*0.045)
	nicheDepth := wallT * 0.44
	nicheTopY := springY - corniceH - 0.14
	for i := 0; i < cfg.bays; i++ {
		bz0 := -halfL + float64(i)*bayLen
		bz1 := bz0 + bayLen
		nicheMargin := bayLen * 0.22
		nz0 := bz0 + nicheMargin
		nz1 := bz1 - nicheMargin

		for _, sign := range []float64{-1, 1} {
			outerX := sign * halfW
			innerX := sign * innerHalfX
			backX := sign * (innerHalfX + nicheDepth)
			xOut0, xOut1 := outerX, backX
			if xOut0 > xOut1 {
				xOut0, xOut1 = xOut1, xOut0
			}
			xFull0, xFull1 := outerX, innerX
			if xFull0 > xFull1 {
				xFull0, xFull1 = xFull1, xFull0
			}

			// Backing wall behind niche (full bay height from Y=0 to springY).
			mdngAddBox(b.stone, xOut0, 0, bz0, xOut1, springY, bz1, 0.6)
			// Lower dado below niche.
			mdngAddBox(b.stone, xFull0, 0, bz0, xFull1, dadoH, bz1, 0.6)
			// Flanking wall piers beside niche.
			mdngAddBox(b.stone, xFull0, dadoH, bz0, xFull1, springY, nz0, 0.6)
			mdngAddBox(b.stone, xFull0, dadoH, nz1, xFull1, springY, bz1, 0.6)
			// Lintel above niche.
			mdngAddBox(b.stone, xFull0, nicheTopY, nz0, xFull1, springY, nz1, 0.6)
			// Protruding stone cornice molding at spring line.
			cIn := sign * (innerHalfX - 0.06)
			cx0, cx1 := outerX, cIn
			if cx0 > cx1 {
				cx0, cx1 = cx1, cx0
			}
			mdngAddBox(b.stone, cx0, springY-corniceH, bz0, cx1, springY, bz1, 0.8)
		}
	}

	// Vaulted pointed stone ceiling shell reaching exact Y = H.
	mdngAddVaultExtrusion(b.stone, -halfL, halfL, innerHalfX, halfW, springY, vaultApexInner, H, 1.18, cfg.segments, true)

	// Ribbed pointed ceiling arches and wall pilasters at each bay boundary.
	ribDepth := math.Min(0.32, bayLen*0.14)
	ribProtrude := math.Min(0.22, innerHalfX*0.12)
	for i := 0; i <= cfg.bays; i++ {
		z := -halfL + float64(i)*bayLen
		z0 := math.Max(-halfL, z-ribDepth*0.5)
		z1 := math.Min(halfL, z+ribDepth*0.5)
		mdngAddVaultExtrusion(b.stone, z0, z1, innerHalfX-ribProtrude, innerHalfX+0.04, springY, vaultApexInner-ribProtrude*0.8, vaultApexInner+0.04, 1.18, cfg.segments, true)

		if cfg.pillars && i > 0 && i < cfg.bays {
			mdngAddWallPilaster(b.stone, -innerHalfX, 1, z, floorY, springY, ribProtrude*1.1, ribDepth*1.15)
			mdngAddWallPilaster(b.stone, innerHalfX, -1, z, floorY, springY, ribProtrude*1.1, ribDepth*1.15)
		}
	}

	// Heavy arched doorway frames at both corridor ends (-Z and +Z).
	frameD := math.Min(0.42, bayLen*0.22)
	mdngAddDoorwayFrame(b.stone, b.floor, -halfL+frameD*0.5, frameD, halfW, wallT, floorY, springY, H, cfg.segments)
	mdngAddDoorwayFrame(b.stone, b.floor, halfL-frameD*0.5, frameD, halfW, wallT, floorY, springY, H, cfg.segments)

	// Wall-mounted iron torch sconces with glowing embers.
	if cfg.torches {
		torchY := floorY + (springY-floorY)*0.66
		torchScale := math.Max(0.7, math.Min(1.2, H/4.0))
		for i := 0; i < cfg.bays; i++ {
			zc := -halfL + (float64(i)+0.5)*bayLen
			zOff := (rng.Float64() - 0.5) * 0.04
			mdngAddTorchSconce(b.iron, b.wood, b.glow, -innerHalfX, torchY, zc+zOff, 1, torchScale, cfg.segments, false)
			mdngAddTorchSconce(b.iron, b.wood, b.glow, innerHalfX, torchY, zc-zOff, -1, torchScale, cfg.segments, false)
		}
	}
}

// mdngBuildHall builds a grand RPG boss chamber with twin rows of square stone pillars,
// stepped central dais/altar, hanging iron braziers, and vaulted clerestory walls.
func mdngBuildHall(cfg mdngNormalizedOpts, rng *mdngRNG, b *mdngBuckets) {
	L, W, H := cfg.length, cfg.width, cfg.height
	halfW := W * 0.5
	halfL := L * 0.5
	wallT := math.Max(0.28, math.Min(0.60, W*0.09))
	innerHalfX := halfW - wallT
	floorY := math.Min(0.20, H*0.045)
	springY := H * 0.62
	vaultApexInner := H - math.Max(0.20, H*0.06)
	bayLen := L / float64(cfg.bays)

	// Grand flagstone floor.
	cols := int(math.Max(4, math.Round(W/0.85)))
	rows := int(math.Max(4, math.Round(L/0.90)))
	mdngAddFlagstoneFloor(b.floor, -innerHalfX, innerHalfX, -halfL, halfL, 0, floorY, cols, rows, rng)

	// Vaulted clerestory perimeter walls along ±X with recessed upper window bays and mullions.
	lowerWallY := floorY + (springY-floorY)*0.56
	clerestoryTopY := springY - 0.16
	recessD := wallT * 0.45
	for i := 0; i < cfg.bays; i++ {
		bz0 := -halfL + float64(i)*bayLen
		bz1 := bz0 + bayLen
		wm := bayLen * 0.18
		wz0 := bz0 + wm
		wz1 := bz1 - wm
		wMid := 0.5 * (wz0 + wz1)

		for _, sign := range []float64{-1, 1} {
			outerX := sign * halfW
			innerX := sign * innerHalfX
			backX := sign * (innerHalfX + recessD)
			xBack0, xBack1 := outerX, backX
			if xBack0 > xBack1 {
				xBack0, xBack1 = xBack1, xBack0
			}
			xFull0, xFull1 := outerX, innerX
			if xFull0 > xFull1 {
				xFull0, xFull1 = xFull1, xFull0
			}

			// Outer backing wall.
			mdngAddBox(b.stone, xBack0, 0, bz0, xBack1, springY, bz1, 0.55)
			// Lower masonry wall.
			mdngAddBox(b.stone, xFull0, 0, bz0, xFull1, lowerWallY, bz1, 0.55)
			// Clerestory side piers and top lintel.
			mdngAddBox(b.stone, xFull0, lowerWallY, bz0, xFull1, springY, wz0, 0.55)
			mdngAddBox(b.stone, xFull0, lowerWallY, wz1, xFull1, springY, bz1, 0.55)
			mdngAddBox(b.stone, xFull0, clerestoryTopY, wz0, xFull1, springY, wz1, 0.55)
			// Central stone mullion dividing clerestory opening.
			mdngAddBox(b.stone, xFull0, lowerWallY, wMid-0.06, xFull1, clerestoryTopY, wMid+0.06, 0.8)
		}
	}

	// Vaulted ceiling shell and transverse ribs reaching exact Y = H.
	mdngAddVaultExtrusion(b.stone, -halfL, halfL, innerHalfX, halfW, springY, vaultApexInner, H, 1.12, cfg.segments, true)
	ribDepth := math.Min(0.36, bayLen*0.14)
	ribThick := math.Min(0.24, innerHalfX*0.09)
	for i := 0; i <= cfg.bays; i++ {
		z := -halfL + float64(i)*bayLen
		z0 := math.Max(-halfL, z-ribDepth*0.5)
		z1 := math.Min(halfL, z+ribDepth*0.5)
		mdngAddVaultExtrusion(b.stone, z0, z1, innerHalfX-ribThick, innerHalfX+0.04, springY, vaultApexInner-ribThick*0.75, vaultApexInner+0.04, 1.12, cfg.segments, true)
	}

	// End portal frames.
	frameD := math.Min(0.45, bayLen*0.20)
	mdngAddDoorwayFrame(b.stone, b.floor, -halfL+frameD*0.5, frameD, halfW, wallT, floorY, springY, H, cfg.segments)
	mdngAddDoorwayFrame(b.stone, b.floor, halfL-frameD*0.5, frameD, halfW, wallT, floorY, springY, H, cfg.segments)

	// Twin rows of freestanding square stone pillars flanking the central nave.
	pillarX := innerHalfX * 0.56
	if cfg.pillars {
		shaftW := math.Max(0.26, math.Min(0.56, W*0.085))
		// Longitudinal architrave beams tying pillar capitals together.
		beamH := math.Min(0.28, H*0.065)
		pillarTopY := springY - beamH
		for _, sign := range []float64{-1, 1} {
			px := sign * pillarX
			mdngAddBox(b.stone, px-shaftW*0.62, pillarTopY, -halfL+frameD, px+shaftW*0.62, springY, halfL-frameD, 0.65)
		}
		for i := 0; i <= cfg.bays; i++ {
			z := -halfL + float64(i)*bayLen
			if i == 0 {
				z += frameD + shaftW*0.8
			} else if i == cfg.bays {
				z -= frameD + shaftW*0.8
			}
			if z <= -halfL+frameD*0.5 || z >= halfL-frameD*0.5 {
				continue
			}
			mdngAddSquarePillar(b.stone, -pillarX, z, floorY, pillarTopY, shaftW)
			mdngAddSquarePillar(b.stone, pillarX, z, floorY, pillarTopY, shaftW)
		}
	}

	// Stepped central boss dais and carved stone altar.
	daisW := math.Min(innerHalfX*0.82, 2.8)
	daisL := math.Min(L*0.36, 3.2)
	stepH := math.Min(0.16, H*0.04)
	for tier := 0; tier < 3; tier++ {
		shrink := float64(tier) * 0.16
		tw := daisW * (1.0 - shrink) * 0.5
		tl := daisL * (1.0 - shrink) * 0.5
		y0 := floorY + float64(tier)*stepH
		y1 := y0 + stepH
		mdngAddBox(b.stone, -tw, y0, -tl, tw, y1, tl, 0.75)
	}
	daisTopY := floorY + 3.0*stepH
	altarW := daisW * 0.34
	altarL := daisL * 0.28
	altarH := math.Min(0.95, H*0.22)
	mdngAddBox(b.stone, -altarW*0.55, daisTopY, -altarL*0.55, altarW*0.55, daisTopY+altarH*0.16, altarL*0.55, 0.9)
	mdngAddBox(b.stone, -altarW*0.44, daisTopY+altarH*0.16, -altarL*0.44, altarW*0.44, daisTopY+altarH*0.82, altarL*0.44, 0.9)
	mdngAddBox(b.stone, -altarW*0.62, daisTopY+altarH*0.82, -altarL*0.62, altarW*0.62, daisTopY+altarH, altarL*0.62, 0.9)

	// Hanging iron braziers along central nave + aisle wall sconces.
	if cfg.torches {
		bowlR := math.Max(0.22, math.Min(0.42, W*0.065))
		brazierY := H * 0.56
		for i := 0; i < cfg.bays; i++ {
			zc := -halfL + (float64(i)+0.5)*bayLen
			jitterY := (rng.Float64() - 0.5) * 0.08
			mdngAddHangingBrazier(b.iron, b.glow, 0, brazierY+jitterY, zc, vaultApexInner, bowlR, cfg.segments)
			// Side aisle sconces.
			mdngAddTorchSconce(b.iron, b.wood, b.glow, -innerHalfX, floorY+(springY-floorY)*0.58, zc, 1, 0.95, cfg.segments, false)
			mdngAddTorchSconce(b.iron, b.wood, b.glow, innerHalfX, floorY+(springY-floorY)*0.58, zc, -1, 0.95, cfg.segments, false)
		}
	}
}

// mdngBuildPrison builds a medieval dungeon cellblock corridor with iron-barred cell fronts,
// chained wall shackles, wooden benches, and a barred gate door.
func mdngBuildPrison(cfg mdngNormalizedOpts, rng *mdngRNG, b *mdngBuckets) {
	L, W, H := cfg.length, cfg.width, cfg.height
	halfW := W * 0.5
	halfL := L * 0.5
	wallT := math.Max(0.22, math.Min(0.45, W*0.09))
	innerHalfX := halfW - wallT
	floorY := math.Min(0.16, H*0.045)
	springY := H * 0.64
	vaultApexInner := H - math.Max(0.18, H*0.06)
	bayLen := L / float64(cfg.bays)

	// Cell depth on each side leaves a walkable central guard corridor.
	cellDepth := innerHalfX * 0.44
	barLineX := innerHalfX - cellDepth

	// Worn flagstone floor across corridor and cells.
	cols := int(math.Max(4, math.Round(W/0.75)))
	rows := int(math.Max(4, math.Round(L/0.85)))
	mdngAddFlagstoneFloor(b.floor, -innerHalfX, innerHalfX, -halfL, halfL, 0, floorY, cols, rows, rng)

	// Solid outer side walls.
	mdngAddBox(b.stone, -halfW, 0, -halfL, -innerHalfX, springY, halfL, 0.6)
	mdngAddBox(b.stone, innerHalfX, 0, -halfL, halfW, springY, halfL, 0.6)

	// Vaulted stone ceiling shell + bay ribs reaching exact Y = H.
	mdngAddVaultExtrusion(b.stone, -halfL, halfL, innerHalfX, halfW, springY, vaultApexInner, H, 1.08, cfg.segments, true)
	ribDepth := math.Min(0.28, bayLen*0.13)
	for i := 0; i <= cfg.bays; i++ {
		z := -halfL + float64(i)*bayLen
		z0 := math.Max(-halfL, z-ribDepth*0.5)
		z1 := math.Min(halfL, z+ribDepth*0.5)
		mdngAddVaultExtrusion(b.stone, z0, z1, innerHalfX-0.16, innerHalfX+0.04, springY, vaultApexInner-0.14, vaultApexInner+0.04, 1.08, cfg.segments, true)
	}

	// Stone cell partition walls between bays, iron-barred cell fronts, wooden benches, and wall shackles.
	partT := math.Min(0.24, bayLen*0.12)
	barR := math.Max(0.016, math.Min(0.032, W*0.005))
	cellTopY := springY - 0.08

	for i := 0; i <= cfg.bays; i++ {
		z := -halfL + float64(i)*bayLen
		pz0 := math.Max(-halfL, z-partT*0.5)
		pz1 := math.Min(halfL, z+partT*0.5)
		// Partition walls separating cells along ±X.
		mdngAddBox(b.stone, -innerHalfX, floorY, pz0, -barLineX, springY, pz1, 0.65)
		mdngAddBox(b.stone, barLineX, floorY, pz0, innerHalfX, springY, pz1, 0.65)
		if cfg.pillars && i > 0 && i < cfg.bays {
			mdngAddWallPilaster(b.stone, -barLineX, 1, z, floorY, springY, 0.14, partT*1.1)
			mdngAddWallPilaster(b.stone, barLineX, -1, z, floorY, springY, 0.14, partT*1.1)
		}
	}

	for i := 0; i < cfg.bays; i++ {
		bz0 := -halfL + float64(i)*bayLen + partT*0.5
		bz1 := -halfL + float64(i+1)*bayLen - partT*0.5
		cellSpanZ := bz1 - bz0
		if cellSpanZ < 0.3 {
			continue
		}
		zc := 0.5 * (bz0 + bz1)

		for _, sign := range []float64{-1, 1} {
			bx := sign * barLineX
			// Raised stone cell curb.
			mdngAddBox(b.stone, bx-0.08, floorY, bz0, bx+0.08, floorY+0.12, bz1, 0.9)
			// Horizontal forged-iron crossbars (bottom, mid, top).
			for _, frac := range []float64{0.10, 0.48, 0.90} {
				ry := floorY + 0.12 + (cellTopY-floorY-0.12)*frac
				mdngAddBox(b.iron, bx-barR*1.4, ry-barR*1.3, bz0, bx+barR*1.4, ry+barR*1.3, bz1, 1.5)
			}
			// Vertical iron prison bars.
			barCount := int(math.Max(4, math.Round(cellSpanZ/0.22)))
			if barCount > 14 {
				barCount = 14
			}
			for k := 1; k < barCount; k++ {
				zb := bz0 + cellSpanZ*float64(k)/float64(barCount)
				mdngAddCylinderOriented(b.iron, mdngVec3{bx, floorY + 0.10, zb}, mdngVec3{bx, cellTopY, zb}, barR, barR, 6, 0, false, true, true)
			}
			// Iron lockplate on the cell grille.
			lockY := floorY + (cellTopY-floorY)*0.48
			mdngAddBox(b.iron, bx-barR*2.2, lockY-0.09, zc-0.06, bx+barR*2.2, lockY+0.09, zc+0.06, 2.0)

			// Rough-hewn wooden bench inside each cell against the outer stone wall.
			benchW := math.Min(cellDepth*0.48, 0.48)
			benchL := cellSpanZ * 0.68
			benchH := math.Min(0.46, H*0.13)
			wallX := sign * innerHalfX
			bx0 := wallX - sign*0.05
			bx1 := wallX - sign*(0.05+benchW)
			if bx0 > bx1 {
				bx0, bx1 = bx1, bx0
			}
			// Plank seat + twin legs.
			mdngAddBox(b.wood, bx0, floorY+benchH-0.06, zc-benchL*0.5, bx1, floorY+benchH, zc+benchL*0.5, 1.2)
			mdngAddBox(b.wood, bx0+0.04, floorY, zc-benchL*0.40, bx1-0.04, floorY+benchH-0.06, zc-benchL*0.30, 1.2)
			mdngAddBox(b.wood, bx0+0.04, floorY, zc+benchL*0.30, bx1-0.04, floorY+benchH-0.06, zc+benchL*0.40, 1.2)

			// Chained wall shackles mounted to the outer cell wall.
			shackleY := floorY + (springY-floorY)*0.54
			anchorX := wallX - sign*0.03
			anchor1 := mdngVec3{anchorX, shackleY, zc - cellSpanZ*0.18}
			anchor2 := mdngVec3{anchorX, shackleY, zc + cellSpanZ*0.18}
			mdngAddTorusOriented(b.iron, anchor1, mdngVec3{sign, 0, 0}, 0.05, 0.012, 8, 6)
			mdngAddTorusOriented(b.iron, anchor2, mdngVec3{sign, 0, 0}, 0.05, 0.012, 8, 6)
			sag := 0.24 + rng.Float64()*0.08
			mdngAddChainArc(b.iron, anchor1, anchor2, sag, 0.011, 7)
			// Wrist cuff rings hanging below the anchors.
			cuffY := shackleY - 0.30 - rng.Float64()*0.08
			if cuffY > floorY+0.15 {
				mdngAddCylinderOriented(b.iron, anchor1, mdngVec3{anchorX - sign*0.03, cuffY, anchor1.z}, 0.010, 0.010, 6, 0, false, true, true)
				mdngAddTorusOriented(b.iron, mdngVec3{anchorX - sign*0.03, cuffY - 0.04, anchor1.z}, mdngVec3{0, 1, 0}, 0.045, 0.011, 8, 6)
			}
		}

		// Corridor wall torches mounted on cell pier posts.
		if cfg.torches {
			torchY := floorY + (springY-floorY)*0.68
			mdngAddTorchSconce(b.iron, b.wood, b.glow, -barLineX, torchY, zc, 1, 0.85, cfg.segments, false)
			mdngAddTorchSconce(b.iron, b.wood, b.glow, barLineX, torchY, zc, -1, 0.85, cfg.segments, false)
		}
	}

	// Open archway at +Z end, and heavy iron-barred gate door at -Z end.
	frameD := math.Min(0.38, bayLen*0.20)
	mdngAddDoorwayFrame(b.stone, b.floor, halfL-frameD*0.5, frameD, halfW, wallT, floorY, springY, H, cfg.segments)
	mdngAddDoorwayFrame(b.stone, b.floor, -halfL+frameD*0.5, frameD, halfW, wallT, floorY, springY, H, cfg.segments)

	// Barred portcullis/gate door inside the -Z archway.
	gateZ := -halfL + frameD*0.5
	gateHalfX := barLineX
	gateTopY := springY + (vaultApexInner-springY)*0.45
	// Gate perimeter rails & center stile.
	mdngAddBox(b.iron, -gateHalfX, floorY+0.04, gateZ-barR*1.6, gateHalfX, floorY+0.12, gateZ+barR*1.6, 1.5)
	mdngAddBox(b.iron, -gateHalfX, floorY+(gateTopY-floorY)*0.50, gateZ-barR*1.6, gateHalfX, floorY+(gateTopY-floorY)*0.50+0.08, gateZ+barR*1.6, 1.5)
	mdngAddBox(b.iron, -gateHalfX, gateTopY-0.08, gateZ-barR*1.6, gateHalfX, gateTopY, gateZ+barR*1.6, 1.5)
	mdngAddBox(b.iron, -0.04, floorY+0.04, gateZ-barR*1.8, 0.04, gateTopY, gateZ+barR*1.8, 1.5)
	gateBars := int(math.Max(6, math.Round((gateHalfX*2)/0.22)))
	for k := 1; k < gateBars; k++ {
		gx := -gateHalfX + (gateHalfX*2)*float64(k)/float64(gateBars)
		mdngAddCylinderOriented(b.iron, mdngVec3{gx, floorY + 0.04, gateZ}, mdngVec3{gx, gateTopY, gateZ}, barR*1.1, barR*1.1, 6, 0, false, true, true)
	}
}

// mdngBuildFlooded builds a subterranean mossy stone crypt room with sunken murky water basin,
// broken stepping stones, and dripping pillar arches.
func mdngBuildFlooded(cfg mdngNormalizedOpts, rng *mdngRNG, b *mdngBuckets) {
	L, W, H := cfg.length, cfg.width, cfg.height
	halfW := W * 0.5
	halfL := L * 0.5
	wallT := math.Max(0.24, math.Min(0.52, W*0.11))
	innerHalfX := halfW - wallT
	walkwayW := math.Max(0.45, innerHalfX*0.28)
	basinHalfX := innerHalfX - walkwayW
	basinFloorY := 0.06
	waterY := math.Min(0.22, H*0.055)
	walkwayY := math.Min(0.34, H*0.085)
	springY := H * 0.60
	vaultApexInner := H - math.Max(0.18, H*0.06)
	bayLen := L / float64(cfg.bays)

	// Basin bottom grounded at Y = 0.
	mdngAddBox(b.floor, -innerHalfX, 0, -halfL, innerHalfX, basinFloorY, halfL, 0.6)

	// Raised mossy stone perimeter walkways along ±X walls.
	walkRows := int(math.Max(4, math.Round(L/0.85)))
	mdngAddFlagstoneFloor(b.floor, -innerHalfX, -basinHalfX, -halfL, halfL, 0, walkwayY, 2, walkRows, rng)
	mdngAddFlagstoneFloor(b.floor, basinHalfX, innerHalfX, -halfL, halfL, 0, walkwayY, 2, walkRows, rng)
	// Curb coping stones along basin edge.
	mdngAddBox(b.stone, -basinHalfX-0.12, walkwayY-0.06, -halfL, -basinHalfX+0.03, walkwayY+0.03, halfL, 0.9)
	mdngAddBox(b.stone, basinHalfX-0.03, walkwayY-0.06, -halfL, basinHalfX+0.12, walkwayY+0.03, halfL, 0.9)

	// Glossy murky water plane spanning the sunken basin.
	mdngAddBox(b.water, -basinHalfX, basinFloorY+0.01, -halfL, basinHalfX, waterY, halfL, 0.4)

	// Broken stepping stones crossing through the sunken murky water basin.
	stepCount := cfg.bays*2 + 1
	for i := 0; i < stepCount; i++ {
		t := (float64(i) + 0.5) / float64(stepCount)
		sz := -halfL + 0.45 + (L-0.90)*t
		sw := math.Min(basinHalfX*0.72, 0.62) * (0.78 + rng.Float64()*0.32)
		sl := math.Min(bayLen*0.36, 0.58) * (0.78 + rng.Float64()*0.32)
		sx := (rng.Float64() - 0.5) * basinHalfX * 0.72
		topY := waterY + 0.04 + rng.Float64()*0.06
		mdngAddBox(b.floor, sx-sw*0.5, basinFloorY, sz-sl*0.5, sx+sw*0.5, topY, sz+sl*0.5, 1.0)
	}

	// Crypt perimeter walls with recessed sarcophagus alcoves.
	alcoveDepth := wallT * 0.42
	alcoveFloorY := walkwayY + 0.42
	alcoveTopY := springY - 0.24
	for i := 0; i < cfg.bays; i++ {
		bz0 := -halfL + float64(i)*bayLen
		bz1 := bz0 + bayLen
		am := bayLen * 0.20
		az0 := bz0 + am
		az1 := bz1 - am
		for _, sign := range []float64{-1, 1} {
			outerX := sign * halfW
			innerX := sign * innerHalfX
			backX := sign * (innerHalfX + alcoveDepth)
			xb0, xb1 := outerX, backX
			if xb0 > xb1 {
				xb0, xb1 = xb1, xb0
			}
			xf0, xf1 := outerX, innerX
			if xf0 > xf1 {
				xf0, xf1 = xf1, xf0
			}
			mdngAddBox(b.stone, xb0, 0, bz0, xb1, springY, bz1, 0.6)
			mdngAddBox(b.stone, xf0, 0, bz0, xf1, alcoveFloorY, bz1, 0.6)
			mdngAddBox(b.stone, xf0, alcoveFloorY, bz0, xf1, springY, az0, 0.6)
			mdngAddBox(b.stone, xf0, alcoveFloorY, az1, xf1, springY, bz1, 0.6)
			mdngAddBox(b.stone, xf0, alcoveTopY, az0, xf1, springY, az1, 0.6)
		}
	}

	// Vaulted ceiling reaching exact Y = H + end doorways.
	mdngAddVaultExtrusion(b.stone, -halfL, halfL, innerHalfX, halfW, springY, vaultApexInner, H, 1.15, cfg.segments, true)
	frameD := math.Min(0.40, bayLen*0.20)
	mdngAddDoorwayFrame(b.stone, b.floor, -halfL+frameD*0.5, frameD, halfW, wallT, walkwayY, springY, H, cfg.segments)
	mdngAddDoorwayFrame(b.stone, b.floor, halfL-frameD*0.5, frameD, halfW, wallT, walkwayY, springY, H, cfg.segments)

	// Dripping pillar arches standing along the basin edges with hanging limestone stalactites.
	ribDepth := math.Min(0.32, bayLen*0.14)
	for i := 0; i <= cfg.bays; i++ {
		z := -halfL + float64(i)*bayLen
		z0 := math.Max(-halfL, z-ribDepth*0.5)
		z1 := math.Min(halfL, z+ribDepth*0.5)
		mdngAddVaultExtrusion(b.stone, z0, z1, innerHalfX-0.20, innerHalfX+0.04, springY, vaultApexInner-0.18, vaultApexInner+0.04, 1.15, cfg.segments, true)

		if cfg.pillars && i > 0 && i < cfg.bays {
			colW := math.Max(0.24, math.Min(0.44, W*0.08))
			mdngAddSquarePillar(b.stone, -basinHalfX, z, basinFloorY, springY, colW)
			mdngAddSquarePillar(b.stone, basinHalfX, z, basinFloorY, springY, colW)
			// Hanging stalactite drips beneath the arch crown and haunches.
			for _, uOff := range []float64{-0.45, 0.0, 0.45} {
				ax, ay := mdngArchCurvePt(uOff, innerHalfX-0.20, springY, vaultApexInner-0.18, 1.15)
				dripLen := 0.22 + rng.Float64()*0.30
				mdngAddCylinderOriented(b.stone, mdngVec3{ax, ay + 0.04, z}, mdngVec3{ax, ay - dripLen, z}, 0.055, 0.008, 6, rng.Float64()*math.Pi, true, false, true)
			}
		}
	}

	// Wall-mounted iron sconces on the dry upper piers.
	if cfg.torches {
		torchY := walkwayY + (springY-walkwayY)*0.64
		for i := 0; i < cfg.bays; i++ {
			zc := -halfL + (float64(i)+0.5)*bayLen
			mdngAddTorchSconce(b.iron, b.wood, b.glow, -innerHalfX, torchY, zc, 1, 0.92, cfg.segments, false)
			mdngAddTorchSconce(b.iron, b.wood, b.glow, innerHalfX, torchY, zc, -1, 0.92, cfg.segments, false)
		}
	}
}

// mdngBuildObsidian builds a dark volcanic fortress dungeon room with jagged basalt pillars,
// recessed glowing lava floor channels, and spiked iron sconces.
func mdngBuildObsidian(cfg mdngNormalizedOpts, rng *mdngRNG, b *mdngBuckets) {
	L, W, H := cfg.length, cfg.width, cfg.height
	halfW := W * 0.5
	halfL := L * 0.5
	wallT := math.Max(0.26, math.Min(0.55, W*0.11))
	innerHalfX := halfW - wallT
	floorY := math.Min(0.26, H*0.065)
	lavaY := 0.09
	springY := H * 0.56
	vaultApexInner := H - math.Max(0.20, H*0.065)
	bayLen := L / float64(cfg.bays)

	// Solid volcanic sub-floor grounded at Y = 0.
	mdngAddBox(b.floor, -innerHalfX, 0, -halfL, innerHalfX, lavaY-0.02, halfL, 0.5)

	// Central basalt causeway + outer wall ledges separated by recessed glowing lava channels.
	causewayHalfX := innerHalfX * 0.40
	channelW := math.Max(0.28, innerHalfX*0.24)
	outerLedgeX := causewayHalfX + channelW
	if outerLedgeX > innerHalfX-0.18 {
		outerLedgeX = innerHalfX - 0.18
	}

	rows := int(math.Max(4, math.Round(L/0.90)))
	mdngAddFlagstoneFloor(b.floor, -causewayHalfX, causewayHalfX, -halfL, halfL, 0, floorY, 3, rows, rng)
	mdngAddFlagstoneFloor(b.floor, -innerHalfX, -outerLedgeX, -halfL, halfL, 0, floorY, 1, rows, rng)
	mdngAddFlagstoneFloor(b.floor, outerLedgeX, innerHalfX, -halfL, halfL, 0, floorY, 1, rows, rng)

	// Beveled obsidian curb borders framing the lava trenches.
	mdngAddBox(b.stone, -causewayHalfX-0.08, floorY-0.06, -halfL, -causewayHalfX+0.04, floorY+0.05, halfL, 0.9)
	mdngAddBox(b.stone, causewayHalfX-0.04, floorY-0.06, -halfL, causewayHalfX+0.08, floorY+0.05, halfL, 0.9)

	// Recessed glowing molten lava channels on both sides.
	mdngAddBox(b.glow, -outerLedgeX, lavaY-0.02, -halfL, -causewayHalfX, lavaY, halfL, 0.5)
	mdngAddBox(b.glow, causewayHalfX, lavaY-0.02, -halfL, outerLedgeX, lavaY, halfL, 0.5)

	// Heavy dark volcanic fortress walls with recessed glowing magma wall slits.
	slitDepth := wallT * 0.42
	for i := 0; i < cfg.bays; i++ {
		bz0 := -halfL + float64(i)*bayLen
		bz1 := bz0 + bayLen
		zc := 0.5 * (bz0 + bz1)
		slitHalfZ := math.Min(0.10, bayLen*0.06)
		for _, sign := range []float64{-1, 1} {
			outerX := sign * halfW
			innerX := sign * innerHalfX
			backX := sign * (innerHalfX + slitDepth)
			xb0, xb1 := outerX, backX
			if xb0 > xb1 {
				xb0, xb1 = xb1, xb0
			}
			xf0, xf1 := outerX, innerX
			if xf0 > xf1 {
				xf0, xf1 = xf1, xf0
			}
			// Backing wall + split front wall piers framing the magma slit.
			mdngAddBox(b.stone, xb0, 0, bz0, xb1, springY, bz1, 0.55)
			mdngAddBox(b.stone, xf0, 0, bz0, xf1, springY, zc-slitHalfZ, 0.55)
			mdngAddBox(b.stone, xf0, 0, zc+slitHalfZ, xf1, springY, bz1, 0.55)
			// Glowing magma vein inset inside the vertical wall slit.
			gx0 := sign * (innerHalfX + slitDepth*0.62)
			gx1 := sign * (innerHalfX + slitDepth*0.95)
			if gx0 > gx1 {
				gx0, gx1 = gx1, gx0
			}
			mdngAddBox(b.glow, gx0, floorY+0.15, zc-slitHalfZ*0.75, gx1, springY-0.25, zc+slitHalfZ*0.75, 1.0)
		}
	}

	// Steep angular obsidian vaulted ceiling reaching exact Y = H.
	mdngAddVaultExtrusion(b.stone, -halfL, halfL, innerHalfX, halfW, springY, vaultApexInner, H, 1.38, cfg.segments, true)
	frameD := math.Min(0.42, bayLen*0.20)
	mdngAddDoorwayFrame(b.stone, b.floor, -halfL+frameD*0.5, frameD, halfW, wallT, floorY, springY, H, cfg.segments)
	mdngAddDoorwayFrame(b.stone, b.floor, halfL-frameD*0.5, frameD, halfW, wallT, floorY, springY, H, cfg.segments)

	// Jagged hexagonal basalt pillars rising from the lava channels + angular ceiling ribs.
	ribDepth := math.Min(0.34, bayLen*0.14)
	for i := 0; i <= cfg.bays; i++ {
		z := -halfL + float64(i)*bayLen
		z0 := math.Max(-halfL, z-ribDepth*0.5)
		z1 := math.Min(halfL, z+ribDepth*0.5)
		mdngAddVaultExtrusion(b.stone, z0, z1, innerHalfX-0.22, innerHalfX+0.04, springY, vaultApexInner-0.20, vaultApexInner+0.04, 1.38, cfg.segments, true)

		if cfg.pillars && i > 0 && i < cfg.bays {
			px := 0.5 * (causewayHalfX + outerLedgeX)
			baseR := math.Max(0.18, math.Min(0.34, channelW*0.44))
			for _, sign := range []float64{-1, 1} {
				cx := sign * px
				rot := rng.Float64() * math.Pi / 3.0
				// Main fractured hexagonal basalt column.
				mdngAddCylinderOriented(b.stone, mdngVec3{cx, lavaY - 0.02, z}, mdngVec3{cx, springY * 0.45, z}, baseR*1.15, baseR*0.92, 6, rot, true, true, true)
				mdngAddCylinderOriented(b.stone, mdngVec3{cx, springY * 0.43, z}, mdngVec3{cx, springY + 0.06, z}, baseR*0.92, baseR*1.28, 6, rot+math.Pi/6.0, true, false, true)
				// Flanking jagged basalt crystal shards clustered around the base.
				for k := 0; k < 3; k++ {
					ang := rot + 2.0*math.Pi*float64(k)/3.0
					sx := cx + baseR*0.85*math.Cos(ang)
					sz := z + baseR*0.85*math.Sin(ang)
					shardH := (0.35 + rng.Float64()*0.35) * springY
					mdngAddCylinderOriented(b.stone, mdngVec3{sx, lavaY - 0.02, sz}, mdngVec3{sx, shardH, sz}, baseR*0.46, baseR*0.18, 6, ang, true, true, true)
				}
			}
		}
	}

	// Spiked forged-iron wall sconces along both sides.
	if cfg.torches {
		torchY := floorY + (springY-floorY)*0.62
		for i := 0; i < cfg.bays; i++ {
			zc := -halfL + (float64(i)+0.5)*bayLen
			// Place sconces flanking the wall magma slits.
			zOff := math.Min(0.36, bayLen*0.22)
			mdngAddTorchSconce(b.iron, b.wood, b.glow, -innerHalfX, torchY, zc-zOff, 1, 1.0, cfg.segments, true)
			mdngAddTorchSconce(b.iron, b.wood, b.glow, innerHalfX, torchY, zc+zOff, -1, 1.0, cfg.segments, true)
		}
	}
}

func mdngTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mdngNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mdngNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mdngRNG struct {
	state uint64
}

func mdngNewRNG(seed int64) *mdngRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mdngRNG{state: s}
}

func (r *mdngRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdngRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mdngCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mdngCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mdngCleanZero(v[0]), mdngCleanZero(v[1]), mdngCleanZero(v[2])}
}

func mdngIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mdngParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mdngSRGBToLinear(float64(r) / 255.0),
		mdngSRGBToLinear(float64(g) / 255.0),
		mdngSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mdngSRGBToLinear(c float64) float64 {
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

func mdngWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshdungeon-*.tmp")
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
