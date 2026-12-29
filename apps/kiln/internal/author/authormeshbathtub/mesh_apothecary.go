package authormeshbathtub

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
	mapoDefaultPreset     = "medieval"
	mapoDefaultWidth      = 6.4
	mapoDefaultDepth      = 5.2
	mapoDefaultHeight     = 5.6
	mapoDefaultStories    = 2
	mapoDefaultRoofPitch  = 38.0
	mapoDefaultChimney    = true
	mapoDefaultVials      = 8
	mapoDefaultSegments   = 16
	mapoDefaultSeed       = int64(1)
	mapoDefaultWallColor  = "#d4c8b2"
	mapoDefaultWoodColor  = "#4a3222"
	mapoDefaultRoofColor  = "#3f4852"
	mapoDefaultGlassColor = "#8ec8d8"
	mapoDefaultGlowColor  = "#44e8a8"

	mapoMinStories   = 1
	mapoMaxStories   = 4
	mapoMinRoofPitch = 10.0
	mapoMaxRoofPitch = 70.0
	mapoMinVials     = 0
	mapoMaxVials     = 24
	mapoMinSegments  = 8
	mapoMaxSegments  = 48
	mapoEmissiveGain = 2.4
)

// MeshApothecaryOptions configures BuildMeshApothecary and WriteMeshApothecaryGLB.
type MeshApothecaryOptions struct {
	Preset     string
	Width      float64
	Depth      float64
	Height     float64
	Stories    int
	RoofPitch  float64
	Chimney    bool
	Vials      int
	Segments   int
	Seed       int64
	WallColor  string
	WoodColor  string
	RoofColor  string
	GlassColor string
	GlowColor  string
}

// DefaultMeshApothecaryOptions returns the default procedural apothecary shop generator options.
func DefaultMeshApothecaryOptions() MeshApothecaryOptions {
	return MeshApothecaryOptions{
		Preset:     mapoDefaultPreset,
		Width:      mapoDefaultWidth,
		Depth:      mapoDefaultDepth,
		Height:     mapoDefaultHeight,
		Stories:    mapoDefaultStories,
		RoofPitch:  mapoDefaultRoofPitch,
		Chimney:    mapoDefaultChimney,
		Vials:      mapoDefaultVials,
		Segments:   mapoDefaultSegments,
		Seed:       mapoDefaultSeed,
		WallColor:  mapoDefaultWallColor,
		WoodColor:  mapoDefaultWoodColor,
		RoofColor:  mapoDefaultRoofColor,
		GlassColor: mapoDefaultGlassColor,
		GlowColor:  mapoDefaultGlowColor,
	}
}

// MeshApothecaryReport summarizes a BuildMeshApothecary or WriteMeshApothecaryGLB run.
type MeshApothecaryReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Stories   int        `json:"stories"`
	RoofPitch float64    `json:"roofPitch"`
	Chimney   bool       `json:"chimney"`
	Vials     int        `json:"vials"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mapoNormalizedOpts struct {
	preset     string
	width      float64
	depth      float64
	height     float64
	stories    int
	roofPitch  float64
	chimney    bool
	vials      int
	segments   int
	seed       int64
	wallColor  [3]float64
	woodColor  [3]float64
	roofColor  [3]float64
	glassColor [3]float64
	glowColor  [3]float64
}

func mapoNormalizeOptions(opts MeshApothecaryOptions) (mapoNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mapoDefaultPreset
	}
	switch preset {
	case "medieval", "victorian", "witch", "herbalist", "alchemist":
	default:
		return mapoNormalizedOpts{}, fmt.Errorf("gen mesh apothecary: unsupported preset %q (want medieval, victorian, witch, herbalist, or alchemist)", opts.Preset)
	}

	if !mapoIsFinite(opts.Width) || opts.Width <= 0 {
		return mapoNormalizedOpts{}, fmt.Errorf("gen mesh apothecary: width must be finite and > 0, got %v", opts.Width)
	}
	if !mapoIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mapoNormalizedOpts{}, fmt.Errorf("gen mesh apothecary: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mapoIsFinite(opts.Height) || opts.Height <= 0 {
		return mapoNormalizedOpts{}, fmt.Errorf("gen mesh apothecary: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Stories < mapoMinStories || opts.Stories > mapoMaxStories {
		return mapoNormalizedOpts{}, fmt.Errorf("gen mesh apothecary: stories must be in [%d, %d], got %d", mapoMinStories, mapoMaxStories, opts.Stories)
	}
	if !mapoIsFinite(opts.RoofPitch) || opts.RoofPitch < mapoMinRoofPitch || opts.RoofPitch > mapoMaxRoofPitch {
		return mapoNormalizedOpts{}, fmt.Errorf("gen mesh apothecary: roof-pitch must be in [%.0f, %.0f], got %v", mapoMinRoofPitch, mapoMaxRoofPitch, opts.RoofPitch)
	}
	if opts.Vials < mapoMinVials || opts.Vials > mapoMaxVials {
		return mapoNormalizedOpts{}, fmt.Errorf("gen mesh apothecary: vials must be in [%d, %d], got %d", mapoMinVials, mapoMaxVials, opts.Vials)
	}
	if opts.Segments < mapoMinSegments || opts.Segments > mapoMaxSegments {
		return mapoNormalizedOpts{}, fmt.Errorf("gen mesh apothecary: segments must be in [%d, %d], got %d", mapoMinSegments, mapoMaxSegments, opts.Segments)
	}

	parseColor := func(raw, def, label string) ([3]float64, error) {
		v := strings.TrimSpace(raw)
		if v == "" {
			v = def
		}
		rgb, err := mapoParseHexRGBLinear(v)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return rgb, nil
	}

	wallColor, err := parseColor(opts.WallColor, mapoDefaultWallColor, "wall-color")
	if err != nil {
		return mapoNormalizedOpts{}, err
	}
	woodColor, err := parseColor(opts.WoodColor, mapoDefaultWoodColor, "wood-color")
	if err != nil {
		return mapoNormalizedOpts{}, err
	}
	roofColor, err := parseColor(opts.RoofColor, mapoDefaultRoofColor, "roof-color")
	if err != nil {
		return mapoNormalizedOpts{}, err
	}
	glassColor, err := parseColor(opts.GlassColor, mapoDefaultGlassColor, "glass-color")
	if err != nil {
		return mapoNormalizedOpts{}, err
	}
	glowColor, err := parseColor(opts.GlowColor, mapoDefaultGlowColor, "glow-color")
	if err != nil {
		return mapoNormalizedOpts{}, err
	}

	return mapoNormalizedOpts{
		preset:     preset,
		width:      opts.Width,
		depth:      opts.Depth,
		height:     opts.Height,
		stories:    opts.Stories,
		roofPitch:  opts.RoofPitch,
		chimney:    opts.Chimney,
		vials:      opts.Vials,
		segments:   opts.Segments,
		seed:       opts.Seed,
		wallColor:  wallColor,
		woodColor:  woodColor,
		roofColor:  roofColor,
		glassColor: glassColor,
		glowColor:  glowColor,
	}, nil
}

type mapoParts struct {
	wall  *mapoSubmesh
	wood  *mapoSubmesh
	roof  *mapoSubmesh
	glass *mapoSubmesh
	glow  *mapoSubmesh
}

// BuildMeshApothecary constructs a deterministic procedural apothecary shop building model.
func BuildMeshApothecary(opts MeshApothecaryOptions) (*scenemodel.Built, MeshApothecaryReport, error) {
	cfg, err := mapoNormalizeOptions(opts)
	if err != nil {
		return nil, MeshApothecaryReport{}, err
	}

	p := &mapoParts{
		wall:  &mapoSubmesh{},
		wood:  &mapoSubmesh{},
		roof:  &mapoSubmesh{},
		glass: &mapoSubmesh{},
		glow:  &mapoSubmesh{},
	}
	rng := mapoNewRNG(cfg.seed)

	switch cfg.preset {
	case "medieval":
		mapoBuildMedieval(cfg, rng, p)
	case "victorian":
		mapoBuildVictorian(cfg, rng, p)
	case "witch":
		mapoBuildWitch(cfg, rng, p)
	case "herbalist":
		mapoBuildHerbalist(cfg, rng, p)
	case "alchemist":
		mapoBuildAlchemist(cfg, rng, p)
	}

	wallRough, wallMetal := float32(0.84), float32(0.04)
	woodRough, woodMetal := float32(0.66), float32(0.08)
	roofRough, roofMetal := float32(0.72), float32(0.08)
	switch cfg.preset {
	case "victorian":
		wallRough, wallMetal = 0.52, 0.08
		woodRough, woodMetal = 0.36, 0.24
		roofRough, roofMetal = 0.62, 0.14
	case "witch":
		wallRough, wallMetal = 0.90, 0.02
		woodRough, woodMetal = 0.78, 0.04
		roofRough, roofMetal = 0.86, 0.03
	case "herbalist":
		wallRough, wallMetal = 0.80, 0.03
		woodRough, woodMetal = 0.48, 0.10
		roofRough, roofMetal = 0.54, 0.12
	case "alchemist":
		wallRough, wallMetal = 0.82, 0.06
		woodRough, woodMetal = 0.56, 0.18
		roofRough, roofMetal = 0.32, 0.76
	}

	type mapoSlot struct {
		sub         *mapoSubmesh
		name        string
		color       math3d.Vec4
		roughness   float32
		metallic    float32
		alphaMode   render3d.AlphaMode
		doubleSided bool
		emissive    math3d.Vec3
	}

	slots := []mapoSlot{
		{
			sub:       p.wall,
			name:      "apothecary_wall",
			color:     math3d.Vec4{X: float32(cfg.wallColor[0]), Y: float32(cfg.wallColor[1]), Z: float32(cfg.wallColor[2]), W: 1.0},
			roughness: wallRough,
			metallic:  wallMetal,
		},
		{
			sub:       p.wood,
			name:      "apothecary_wood",
			color:     math3d.Vec4{X: float32(cfg.woodColor[0]), Y: float32(cfg.woodColor[1]), Z: float32(cfg.woodColor[2]), W: 1.0},
			roughness: woodRough,
			metallic:  woodMetal,
		},
		{
			sub:       p.roof,
			name:      "apothecary_roof",
			color:     math3d.Vec4{X: float32(cfg.roofColor[0]), Y: float32(cfg.roofColor[1]), Z: float32(cfg.roofColor[2]), W: 1.0},
			roughness: roofRough,
			metallic:  roofMetal,
		},
		{
			sub:         p.glass,
			name:        "apothecary_glass",
			color:       math3d.Vec4{X: float32(cfg.glassColor[0]), Y: float32(cfg.glassColor[1]), Z: float32(cfg.glassColor[2]), W: 0.44},
			roughness:   0.08,
			metallic:    0.12,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
		},
		{
			sub:       p.glow,
			name:      "apothecary_glow",
			color:     math3d.Vec4{X: float32(cfg.glowColor[0]), Y: float32(cfg.glowColor[1]), Z: float32(cfg.glowColor[2]), W: 1.0},
			roughness: 0.18,
			metallic:  0.04,
			emissive: math3d.Vec3{
				X: float32(cfg.glowColor[0] * mapoEmissiveGain),
				Y: float32(cfg.glowColor[1] * mapoEmissiveGain),
				Z: float32(cfg.glowColor[2] * mapoEmissiveGain),
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name:        sl.name,
				BaseColor:   sl.color,
				Roughness:   sl.roughness,
				Metallic:    sl.metallic,
				AlphaMode:   sl.alphaMode,
				DoubleSided: sl.doubleSided || sl.name == "apothecary_roof",
				Emissive:    sl.emissive,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("apothecary")
	if err := root.AddChild(node); err != nil {
		return nil, MeshApothecaryReport{}, fmt.Errorf("gen mesh apothecary: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"apothecary": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "apothecary",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, part := range parts {
		totalVerts += len(part.Mesh.Positions)
		totalTris += len(part.Mesh.Indices) / 3
		for _, v := range part.Mesh.Positions {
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

	rep := MeshApothecaryReport{
		Preset:    cfg.preset,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Stories:   cfg.stories,
		RoofPitch: cfg.roofPitch,
		Chimney:   cfg.chimney,
		Vials:     cfg.vials,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mapoCleanVec3(bMin),
		BoundsMax: mapoCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshApothecaryGLB generates a procedural apothecary shop building and writes it atomically to outPath.
func WriteMeshApothecaryGLB(outPath string, opts MeshApothecaryOptions) (MeshApothecaryReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshApothecaryReport{}, errors.New("gen mesh apothecary: output path is required")
	}

	built, rep, err := BuildMeshApothecary(opts)
	if err != nil {
		return MeshApothecaryReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshApothecaryReport{}, fmt.Errorf("gen mesh apothecary: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshApothecaryReport{}, fmt.Errorf("gen mesh apothecary: mkdir: %w", err)
	}
	if err := mapoWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshApothecaryReport{}, fmt.Errorf("gen mesh apothecary: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mapoSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mapoSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mapoSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mapoNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mapoSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mapoSubmesh) AddFlatQuad(a, b, c, d mapoVec3, uvScale float64) {
	if uvScale <= 1e-6 {
		uvScale = 1.0
	}
	nx, ny, nz := mapoTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	uLen := mapoLen(mapoSub(b, a)) / uvScale
	vLen := mapoLen(mapoSub(d, a)) / uvScale
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, 0, 0)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, uLen, 0)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, uLen, vLen)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, 0, vLen)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

func (m *mapoSubmesh) AddFlatTri(a, b, c mapoVec3) {
	nx, ny, nz := mapoTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, 0, 0)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, 1, 0)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, 0.5, 1)
	m.AddTri(ia, ib, ic)
}

type mapoVec3 struct {
	x, y, z float64
}

func mapoAdd(a, b mapoVec3) mapoVec3 { return mapoVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mapoSub(a, b mapoVec3) mapoVec3 { return mapoVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mapoScale(a mapoVec3, s float64) mapoVec3 { return mapoVec3{a.x * s, a.y * s, a.z * s} }

func mapoLen(a mapoVec3) float64 { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mapoCross(a, b mapoVec3) mapoVec3 {
	return mapoVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mapoUnit(a mapoVec3) mapoVec3 {
	nx, ny, nz := mapoNormalize3(a.x, a.y, a.z)
	return mapoVec3{nx, ny, nz}
}

func mapoOrthoBasis(axis mapoVec3) (mapoVec3, mapoVec3, mapoVec3) {
	w := mapoUnit(axis)
	ref := mapoVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mapoVec3{1, 0, 0}
	}
	u := mapoUnit(mapoCross(ref, w))
	v := mapoUnit(mapoCross(w, u))
	return u, v, w
}

// mapoAddBox adds an axis-aligned box with outward normals and world-scaled UVs.
func mapoAddBox(m *mapoSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.AddFlatQuad(mapoVec3{x0, y0, z1}, mapoVec3{x1, y0, z1}, mapoVec3{x1, y1, z1}, mapoVec3{x0, y1, z1}, 1.0)
	// -Z back
	m.AddFlatQuad(mapoVec3{x1, y0, z0}, mapoVec3{x0, y0, z0}, mapoVec3{x0, y1, z0}, mapoVec3{x1, y1, z0}, 1.0)
	// +X right
	m.AddFlatQuad(mapoVec3{x1, y0, z1}, mapoVec3{x1, y0, z0}, mapoVec3{x1, y1, z0}, mapoVec3{x1, y1, z1}, 1.0)
	// -X left
	m.AddFlatQuad(mapoVec3{x0, y0, z0}, mapoVec3{x0, y0, z1}, mapoVec3{x0, y1, z1}, mapoVec3{x0, y1, z0}, 1.0)
	// +Y top
	m.AddFlatQuad(mapoVec3{x0, y1, z1}, mapoVec3{x1, y1, z1}, mapoVec3{x1, y1, z0}, mapoVec3{x0, y1, z0}, 1.0)
	// -Y bottom
	m.AddFlatQuad(mapoVec3{x0, y0, z0}, mapoVec3{x1, y0, z0}, mapoVec3{x1, y0, z1}, mapoVec3{x0, y0, z1}, 1.0)
}

// mapoAddSkewedBox adds a box whose top face is shifted by (dx, dz) and optionally flared by (fx, fz).
func mapoAddSkewedBox(m *mapoSubmesh, cx, y0, y1, cz, sx0, sz0, sx1, sz1, dx, dz float64) {
	if y1-y0 <= 1e-6 || sx0 <= 1e-6 || sz0 <= 1e-6 || sx1 <= 1e-6 || sz1 <= 1e-6 {
		return
	}
	bx0, bx1 := cx-sx0*0.5, cx+sx0*0.5
	bz0, bz1 := cz-sz0*0.5, cz+sz0*0.5
	tx0, tx1 := cx+dx-sx1*0.5, cx+dx+sx1*0.5
	tz0, tz1 := cz+dz-sz1*0.5, cz+dz+sz1*0.5

	b00 := mapoVec3{bx0, y0, bz1}
	b10 := mapoVec3{bx1, y0, bz1}
	b11 := mapoVec3{bx1, y0, bz0}
	b01 := mapoVec3{bx0, y0, bz0}
	t00 := mapoVec3{tx0, y1, tz1}
	t10 := mapoVec3{tx1, y1, tz1}
	t11 := mapoVec3{tx1, y1, tz0}
	t01 := mapoVec3{tx0, y1, tz0}

	m.AddFlatQuad(b00, b10, t10, t00, 1.0) // +Z
	m.AddFlatQuad(b11, b01, t01, t11, 1.0) // -Z
	m.AddFlatQuad(b10, b11, t11, t10, 1.0) // +X
	m.AddFlatQuad(b01, b00, t00, t01, 1.0) // -X
	m.AddFlatQuad(t00, t10, t11, t01, 1.0) // +Y
	m.AddFlatQuad(b01, b11, b10, b00, 1.0) // -Y
}

// mapoAddBeam adds a rectangular timber beam between p0 and p1 with cross-section w x h.
func mapoAddBeam(m *mapoSubmesh, p0, p1 mapoVec3, w, h float64) {
	axis := mapoSub(p1, p0)
	if mapoLen(axis) < 1e-6 || w <= 1e-6 || h <= 1e-6 {
		return
	}
	u, v, _ := mapoOrthoBasis(axis)
	hw, hh := w*0.5, h*0.5
	pt := func(base mapoVec3, su, sv float64) mapoVec3 {
		return mapoAdd(base, mapoAdd(mapoScale(u, su*hw), mapoScale(v, sv*hh)))
	}
	a0, a1, a2, a3 := pt(p0, -1, -1), pt(p0, 1, -1), pt(p0, 1, 1), pt(p0, -1, 1)
	b0, b1, b2, b3 := pt(p1, -1, -1), pt(p1, 1, -1), pt(p1, 1, 1), pt(p1, -1, 1)

	m.AddFlatQuad(a0, a1, b1, b0, 1.0)
	m.AddFlatQuad(a1, a2, b2, b1, 1.0)
	m.AddFlatQuad(a2, a3, b3, b2, 1.0)
	m.AddFlatQuad(a3, a0, b0, b3, 1.0)
	m.AddFlatQuad(a3, a2, a1, a0, 1.0)
	m.AddFlatQuad(b0, b1, b2, b3, 1.0)
}

// mapoAddCylinder adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mapoAddCylinder(m *mapoSubmesh, p0, p1 mapoVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mapoSub(p1, p0)
	length := mapoLen(axis)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mapoOrthoBasis(axis)
	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mapoVec3, rad, angle float64) mapoVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mapoAdd(base, mapoAdd(mapoScale(uAxis, rad*c), mapoScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mapoVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mapoAdd(mapoScale(uAxis, c), mapoScale(vAxis, s))
		return mapoUnit(mapoAdd(mapoScale(radDir, nr), mapoScale(wAxis, nw)))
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
		nStart := mapoScale(wAxis, -1)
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

type mapoLathePt struct {
	y float64
	r float64
}

// mapoAddLathe revolves a vertical profile around (cx, cz) with outward unit normals and UVs.
func mapoAddLathe(m *mapoSubmesh, cx, cz float64, pts []mapoLathePt, segments int, capBottom, capTop bool) {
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

// mapoAddPotionFlask builds a lathed glass potion bottle with an inner glowing liquid core and wooden cork.
func mapoAddPotionFlask(p *mapoParts, cx, baseY, cz, radius, height float64, segs int) {
	if radius <= 1e-5 || height <= 1e-5 {
		return
	}
	s := segs
	if s > 20 {
		s = 20
	}
	if s < 8 {
		s = 8
	}
	// Outer glass bulb + neck + lip.
	glassPts := []mapoLathePt{
		{y: baseY, r: radius * 0.62},
		{y: baseY + height*0.14, r: radius * 0.96},
		{y: baseY + height*0.36, r: radius},
		{y: baseY + height*0.58, r: radius * 0.72},
		{y: baseY + height*0.72, r: radius * 0.30},
		{y: baseY + height*0.88, r: radius * 0.28},
		{y: baseY + height*0.93, r: radius * 0.38},
		{y: baseY + height*0.96, r: radius * 0.34},
	}
	mapoAddLathe(p.glass, cx, cz, glassPts, s, true, true)

	// Inner glowing elixir core.
	corePts := []mapoLathePt{
		{y: baseY + height*0.06, r: radius * 0.54},
		{y: baseY + height*0.18, r: radius * 0.82},
		{y: baseY + height*0.38, r: radius * 0.85},
		{y: baseY + height*0.54, r: radius * 0.60},
		{y: baseY + height*0.60, r: radius * 0.16},
	}
	mapoAddLathe(p.glow, cx, cz, corePts, s, true, true)

	// Wooden cork stopper.
	mapoAddCylinder(p.wood,
		mapoVec3{cx, baseY + height*0.90, cz},
		mapoVec3{cx, baseY + height*1.04, cz},
		radius*0.24, radius*0.29, 8, 0, true, false, true)
}

// mapoAddCarboyGlobe builds a tall Victorian pear-shaped apothecary window carboy with brass stand and glowing core.
func mapoAddCarboyGlobe(p *mapoParts, cx, baseY, cz, radius, height float64, segs int) {
	s := segs
	if s > 24 {
		s = 24
	}
	if s < 8 {
		s = 8
	}
	// Turned wooden/brass pedestal.
	mapoAddCylinder(p.wood, mapoVec3{cx, baseY, cz}, mapoVec3{cx, baseY + height*0.12, cz}, radius*0.68, radius*0.52, s, 0, false, true, true)
	// Pear-shaped outer carboy glass.
	glassPts := []mapoLathePt{
		{y: baseY + height*0.12, r: radius * 0.42},
		{y: baseY + height*0.30, r: radius * 0.94},
		{y: baseY + height*0.50, r: radius},
		{y: baseY + height*0.68, r: radius * 0.62},
		{y: baseY + height*0.80, r: radius * 0.28},
		{y: baseY + height*0.90, r: radius * 0.34},
		{y: baseY + height*1.00, r: radius * 0.08},
	}
	mapoAddLathe(p.glass, cx, cz, glassPts, s, true, true)

	// Glowing ruby/emerald inner liquid globe.
	glowPts := []mapoLathePt{
		{y: baseY + height*0.17, r: radius * 0.38},
		{y: baseY + height*0.32, r: radius * 0.80},
		{y: baseY + height*0.50, r: radius * 0.84},
		{y: baseY + height*0.66, r: radius * 0.48},
		{y: baseY + height*0.72, r: radius * 0.14},
	}
	mapoAddLathe(p.glow, cx, cz, glowPts, s, true, true)
}

// mapoAddLantern adds a hanging glowing apothecary lantern.
func mapoAddLantern(p *mapoParts, cx, topY, cz, r, h float64, segs int) {
	s := segs
	if s > 12 {
		s = 12
	}
	if s < 6 {
		s = 6
	}
	mapoAddCylinder(p.wood, mapoVec3{cx, topY, cz}, mapoVec3{cx, topY - h*0.22, cz}, r*0.12, r*0.12, 6, 0, true, true, true)
	mapoAddCylinder(p.wood, mapoVec3{cx, topY - h*0.22, cz}, mapoVec3{cx, topY - h*0.36, cz}, r*0.35, r*1.12, s, 0, true, true, true)
	mapoAddCylinder(p.glow, mapoVec3{cx, topY - h*0.36, cz}, mapoVec3{cx, topY - h*0.86, cz}, r*0.78, r*0.66, s, 0, false, true, true)
	mapoAddCylinder(p.glass, mapoVec3{cx, topY - h*0.36, cz}, mapoVec3{cx, topY - h*0.86, cz}, r*0.95, r*0.82, s, 0, true, true, true)
	mapoAddCylinder(p.wood, mapoVec3{cx, topY - h*0.86, cz}, mapoVec3{cx, topY - h, cz}, r*0.88, r*0.32, s, 0, true, true, true)
}

// mapoAddGableRoof builds a pitched gable roof with thick eaves, gable wall triangles, and ridge beam.
func mapoAddGableRoof(p *mapoParts, cx, eaveY, cz, spanX, spanZ, pitchDeg, overhangX, overhangZ, thickness float64) float64 {
	halfX := spanX*0.5 + overhangX
	halfZ := spanZ*0.5 + overhangZ
	ridgeH := (spanX * 0.5) * math.Tan(pitchDeg*math.Pi/180.0)
	ridgeY := eaveY + ridgeH

	// Left and right sloped roof slabs.
	for _, sign := range []float64{-1, 1} {
		ex := cx + sign*halfX
		ey := eaveY - overhangX*math.Tan(pitchDeg*math.Pi/180.0)
		rx := cx
		ry := ridgeY

		// Outward top normal offset for thickness.
		dx := ex - rx
		dy := ey - ry
		slopeLen := math.Hypot(dx, dy)
		nx := -sign * dy / slopeLen
		ny := sign * dx / slopeLen
		if ny < 0 {
			nx, ny = -nx, -ny
		}
		ox, oy := nx*thickness, ny*thickness

		z0, z1 := cz-halfZ, cz+halfZ
		// Bottom face vertices (b) and top face vertices (t).
		br0 := mapoVec3{rx, ry, z0}
		br1 := mapoVec3{rx, ry, z1}
		be0 := mapoVec3{ex, ey, z0}
		be1 := mapoVec3{ex, ey, z1}

		tr0 := mapoVec3{rx + ox, ry + oy, z0}
		tr1 := mapoVec3{rx + ox, ry + oy, z1}
		te0 := mapoVec3{ex + ox, ey + oy, z0}
		te1 := mapoVec3{ex + ox, ey + oy, z1}

		if sign > 0 {
			p.roof.AddFlatQuad(tr1, te1, te0, tr0, 1.0) // top
			p.roof.AddFlatQuad(br0, be0, be1, br1, 1.0) // bottom
			p.roof.AddFlatQuad(be1, te1, tr1, br1, 1.0) // front fascia
			p.roof.AddFlatQuad(br0, tr0, te0, be0, 1.0) // back fascia
			p.roof.AddFlatQuad(be0, te0, te1, be1, 1.0) // eave edge
		} else {
			p.roof.AddFlatQuad(tr0, te0, te1, tr1, 1.0) // top
			p.roof.AddFlatQuad(br1, be1, be0, br0, 1.0) // bottom
			p.roof.AddFlatQuad(br1, tr1, te1, be1, 1.0) // front fascia
			p.roof.AddFlatQuad(be0, te0, tr0, br0, 1.0) // back fascia
			p.roof.AddFlatQuad(be1, te1, te0, be0, 1.0) // eave edge
		}
	}

	// Front and back gable infill wall triangles.
	gx0, gx1 := cx-spanX*0.5, cx+spanX*0.5
	gz0, gz1 := cz-spanZ*0.5, cz+spanZ*0.5
	p.wall.AddFlatTri(mapoVec3{gx0, eaveY, gz1}, mapoVec3{gx1, eaveY, gz1}, mapoVec3{cx, ridgeY, gz1})
	p.wall.AddFlatTri(mapoVec3{gx1, eaveY, gz0}, mapoVec3{gx0, eaveY, gz0}, mapoVec3{cx, ridgeY, gz0})

	// Ridge cap beam.
	mapoAddBox(p.wood, cx, ridgeY+thickness*0.85, cz, thickness*1.4, thickness*1.1, spanZ+overhangZ*2.05)
	return ridgeY + thickness*1.4
}

// mapoAddChimney builds a grounded stone/brick chimney stack with hearth base, shaft, collar, and flue cap.
func mapoAddChimney(p *mapoParts, cx, cz, width, depth, topY, leanX, leanZ float64) {
	if topY <= 0.5 {
		return
	}
	baseH := math.Min(1.2, topY*0.25)
	mapoAddBox(p.wall, cx, baseH*0.5, cz, width*1.22, baseH, depth*1.22)
	mapoAddSkewedBox(p.wall, cx, baseH, topY, cz, width, depth, width*0.84, depth*0.84, leanX, leanZ)
	// Stone collar and flue cap.
	mapoAddBox(p.wall, cx+leanX, topY+0.09, cz+leanZ, width*1.04, 0.18, depth*1.04)
	mapoAddBox(p.roof, cx+leanX, topY+0.26, cz+leanZ, width*1.12, 0.10, depth*1.12)
	// Four corner piers supporting chimney rain cap.
	px, pz := width*0.36, depth*0.36
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mapoAddBox(p.wall, cx+leanX+sx*px, topY+0.20, cz+leanZ+sz*pz, width*0.14, 0.14, depth*0.14)
		}
	}
}

// mapoAddHerbPlanter adds a timber window planter box filled with lush herb tufts.
func mapoAddHerbPlanter(p *mapoParts, cx, y, cz, w, h, d float64, rng *mapoRNG) {
	mapoAddBox(p.wood, cx, y, cz, w, h, d)
	// Decorative brackets underneath.
	for _, sx := range []float64{-0.35, 0.35} {
		mapoAddBox(p.wood, cx+sx*w, y-h*0.65, cz-d*0.25, w*0.09, h*0.5, d*0.45)
	}
	// Small herb sprigs and flowering buds.
	tufts := 4
	for i := 0; i < tufts; i++ {
		t := (float64(i)+0.5)/float64(tufts) - 0.5
		tx := cx + t*w*0.82
		tz := cz + (rng.Float64()-0.5)*d*0.35
		th := h * (0.75 + rng.Float64()*0.55)
		mapoAddCylinder(p.roof, mapoVec3{tx, y + h*0.45, tz}, mapoVec3{tx + (rng.Float64()-0.5)*0.08, y + h*0.45 + th, tz + (rng.Float64()-0.5)*0.08},
			0.055, 0.015, 6, rng.Float64()*math.Pi, true, false, true)
	}
}

// mapoAddHerbBundle adds a hanging dried-herb bundle tied with twine under eaves.
func mapoAddHerbBundle(p *mapoParts, cx, topY, cz, length float64, rng *mapoRNG) {
	swayX := (rng.Float64() - 0.5) * length * 0.18
	swayZ := (rng.Float64() - 0.5) * length * 0.18
	pTop := mapoVec3{cx, topY, cz}
	pKnot := mapoVec3{cx + swayX*0.25, topY - length*0.22, cz + swayZ*0.25}
	pTip := mapoVec3{cx + swayX, topY - length, cz + swayZ}
	mapoAddCylinder(p.wood, pTop, pKnot, 0.016, 0.022, 6, 0, true, true, true)
	mapoAddCylinder(p.roof, pKnot, pTip, 0.032, 0.095, 7, rng.Float64()*math.Pi, true, true, true)
}

// mapoAddHelixTube sweeps a circular copper condenser coil along a vertical helix.
func mapoAddHelixTube(m *mapoSubmesh, cx, y0, y1, cz, coilR, tubeR float64, turns float64, steps, tubeSegs int) {
	if steps < 8 || tubeSegs < 5 || coilR <= 1e-5 || tubeR <= 1e-5 {
		return
	}
	pts := make([]mapoVec3, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		a := 2.0 * math.Pi * turns * t
		pts[i] = mapoVec3{
			x: cx + coilR*math.Cos(a),
			y: y0 + (y1-y0)*t,
			z: cz + coilR*math.Sin(a),
		}
	}
	for i := 0; i < steps; i++ {
		mapoAddCylinder(m, pts[i], pts[i+1], tubeR, tubeR, tubeSegs, 0, false, i == 0, i == steps-1)
	}
}

// mapoBuildMedieval builds a half-timbered stone-and-plaster RPG potion shop with overhanging
// upper story, bowed glass display bay filled with glowing potion flasks, hanging mortar-and-pestle
// wrought-iron sign, herb planter boxes, pitched slate gable roof, and optional stone chimney.
func mapoBuildMedieval(cfg mapoNormalizedOpts, rng *mapoRNG, p *mapoParts) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	storyH := H / float64(cfg.stories)
	plinthH := math.Min(0.32, storyH*0.14)

	// Grounded stone foundation plinth.
	mapoAddBox(p.wall, 0, plinthH*0.5, 0, W+0.24, plinthH, D+0.24)

	// Ground floor stone/plaster body.
	gfH := storyH - plinthH
	mapoAddBox(p.wall, 0, plinthH+gfH*0.5, 0, W, gfH, D)

	// Upper stories with medieval jettied overhang + half-timber framing.
	topW, topD := W, D
	for s := 1; s < cfg.stories; s++ {
		y0 := float64(s) * storyH
		overhang := 0.24 * float64(s)
		sw := W + overhang*2.0
		sd := D + overhang*2.0
		topW, topD = sw, sd

		// Jetty corbel floor beam + brackets.
		mapoAddBox(p.wood, 0, y0+0.09, 0, sw+0.08, 0.18, sd+0.08)
		corbels := 4
		for i := 0; i < corbels; i++ {
			t := float64(i)/float64(corbels-1) - 0.5
			cx := t * (W * 0.82)
			mapoAddBeam(p.wood, mapoVec3{cx, y0 - 0.34, D * 0.5}, mapoVec3{cx, y0 + 0.04, sd * 0.5}, 0.14, 0.16)
			mapoAddBeam(p.wood, mapoVec3{cx, y0 - 0.34, -D * 0.5}, mapoVec3{cx, y0 + 0.04, -sd * 0.5}, 0.14, 0.16)
		}

		// Upper plaster story walls.
		mapoAddBox(p.wall, 0, y0+storyH*0.5, 0, sw, storyH, sd)

		// Half-timber framing: corner posts, mid-studs, top/bottom rails, and diagonal braces.
		postT := 0.15
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				mapoAddBox(p.wood, sx*(sw*0.5), y0+storyH*0.5, sz*(sd*0.5), postT, storyH, postT)
			}
		}
		// Horizontal rails on front/back and sides.
		mapoAddBox(p.wood, 0, y0+storyH-0.08, sd*0.5+0.02, sw+0.10, 0.16, 0.12)
		mapoAddBox(p.wood, 0, y0+storyH-0.08, -sd*0.5-0.02, sw+0.10, 0.16, 0.12)
		mapoAddBox(p.wood, sw*0.5+0.02, y0+storyH-0.08, 0, 0.12, 0.16, sd+0.10)
		mapoAddBox(p.wood, -sw*0.5-0.02, y0+storyH-0.08, 0, 0.12, 0.16, sd+0.10)

		// Front studs & diagonal braces.
		for _, bx := range []float64{-0.26, 0.26} {
			mapoAddBox(p.wood, bx*sw, y0+storyH*0.5, sd*0.5+0.03, 0.12, storyH, 0.10)
		}
		braceDir := 1.0
		if rng.Float64() > 0.5 {
			braceDir = -1.0
		}
		mapoAddBeam(p.wood, mapoVec3{-sw * 0.48, y0 + 0.14, sd*0.5 + 0.04}, mapoVec3{-sw * 0.27, y0 + storyH - 0.14, sd*0.5 + 0.04}, 0.10, 0.09)
		mapoAddBeam(p.wood, mapoVec3{sw * 0.48, y0 + 0.14, sd*0.5 + 0.04}, mapoVec3{sw * 0.27, y0 + storyH - 0.14, sd*0.5 + 0.04}, 0.10, 0.09)
		if braceDir > 0 {
			mapoAddBeam(p.wood, mapoVec3{-sw * 0.48, y0 + storyH - 0.14, -sd*0.5 - 0.04}, mapoVec3{-sw * 0.22, y0 + 0.14, -sd*0.5 - 0.04}, 0.10, 0.09)
		} else {
			mapoAddBeam(p.wood, mapoVec3{sw * 0.48, y0 + storyH - 0.14, -sd*0.5 - 0.04}, mapoVec3{sw * 0.22, y0 + 0.14, -sd*0.5 - 0.04}, 0.10, 0.09)
		}

		// Upper story leaded casement window + herb planter box.
		winW := math.Min(1.35, sw*0.28)
		winH := math.Min(1.15, storyH*0.48)
		winY := y0 + storyH*0.54
		mapoAddBox(p.wood, 0, winY, sd*0.5+0.06, winW+0.18, winH+0.18, 0.14)
		mapoAddBox(p.glass, 0, winY, sd*0.5+0.11, winW, winH, 0.04)
		mapoAddBox(p.wood, 0, winY, sd*0.5+0.13, 0.05, winH, 0.05)
		mapoAddBox(p.wood, 0, winY, sd*0.5+0.13, winW, 0.05, 0.05)
		mapoAddHerbPlanter(p, 0, winY-winH*0.5-0.16, sd*0.5+0.22, winW*1.05, 0.20, 0.28, rng)
	}

	// Ground floor timber corner posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mapoAddBox(p.wood, sx*(W*0.5), plinthH+gfH*0.5, sz*(D*0.5), 0.18, gfH, 0.18)
		}
	}

	// Front wooden entry door on left side (-X) with stone threshold step.
	doorW := math.Min(1.15, W*0.22)
	doorH := math.Min(2.15, gfH*0.82)
	doorX := -W * 0.27
	doorZ := D * 0.5
	mapoAddBox(p.wall, doorX, plinthH*0.5, doorZ+0.26, doorW+0.36, plinthH, 0.44)
	mapoAddBox(p.wood, doorX, plinthH+doorH*0.5, doorZ+0.06, doorW+0.20, doorH+0.16, 0.16)
	mapoAddBox(p.wood, doorX, plinthH+doorH*0.5, doorZ+0.10, doorW, doorH, 0.10)
	// Small glowing door lantern beside entry.
	mapoAddBeam(p.wood, mapoVec3{doorX - doorW*0.66, plinthH + doorH*0.86, doorZ}, mapoVec3{doorX - doorW*0.66, plinthH + doorH*0.86, doorZ + 0.34}, 0.06, 0.06)
	mapoAddLantern(p, doorX-doorW*0.66, plinthH+doorH*0.84, doorZ+0.32, 0.11, 0.32, cfg.segments)

	// Bowed glass display bay on right side (+X) filled with glowing potion flasks.
	bayW := math.Min(2.45, W*0.44)
	bayD := math.Min(0.72, D*0.16)
	bayH := math.Min(1.55, gfH*0.62)
	bayX := W * 0.19
	bayBaseY := plinthH + gfH*0.24
	bayZ := D*0.5 + bayD*0.5

	// Timber bay sill base & small sloped bay roof.
	mapoAddBox(p.wood, bayX, bayBaseY-0.12, bayZ, bayW+0.14, 0.24, bayD+0.12)
	mapoAddBox(p.wall, bayX, (bayBaseY-0.24)*0.5, bayZ-0.04, bayW, math.Max(0.2, bayBaseY-0.24), bayD)
	mapoAddSkewedBox(p.roof, bayX, bayBaseY+bayH, bayBaseY+bayH+0.34, bayZ, bayW+0.26, bayD+0.22, bayW+0.14, 0.14, 0, -bayD*0.42)

	// Faceted bowed glass panes and mullions.
	panes := 4
	for i := 0; i < panes; i++ {
		a0 := -math.Pi*0.44 + (math.Pi*0.88)*float64(i)/float64(panes)
		a1 := -math.Pi*0.44 + (math.Pi*0.88)*float64(i+1)/float64(panes)
		x0 := bayX + math.Sin(a0)*(bayW*0.5)
		z0 := D*0.5 + math.Cos(a0)*bayD
		x1 := bayX + math.Sin(a1)*(bayW*0.5)
		z1 := D*0.5 + math.Cos(a1)*bayD

		p.glass.AddFlatQuad(
			mapoVec3{x0, bayBaseY, z0},
			mapoVec3{x1, bayBaseY, z1},
			mapoVec3{x1, bayBaseY + bayH, z1},
			mapoVec3{x0, bayBaseY + bayH, z0},
			1.0,
		)
		// Vertical wooden mullion post at pane edge.
		mapoAddCylinder(p.wood, mapoVec3{x0, bayBaseY, z0}, mapoVec3{x0, bayBaseY + bayH, z0}, 0.036, 0.036, 6, 0, true, true, true)
		if i == panes-1 {
			mapoAddCylinder(p.wood, mapoVec3{x1, bayBaseY, z1}, mapoVec3{x1, bayBaseY + bayH, z1}, 0.036, 0.036, 6, 0, true, true, true)
		}
	}

	// Interior wooden shelves & glowing potion flasks inside the bowed display bay.
	shelfY0 := bayBaseY + 0.04
	shelfY1 := bayBaseY + bayH*0.50
	mapoAddBox(p.wood, bayX, shelfY0, D*0.5+bayD*0.42, bayW*0.84, 0.05, bayD*0.72)
	mapoAddBox(p.wood, bayX, shelfY1, D*0.5+bayD*0.36, bayW*0.76, 0.05, bayD*0.56)

	for i := 0; i < cfg.vials; i++ {
		tier := i % 2
		slot := i / 2
		perTier := (cfg.vials + 1) / 2
		if tier == 1 {
			perTier = cfg.vials / 2
		}
		if perTier < 1 {
			perTier = 1
		}
		u := (float64(slot)+0.5)/float64(perTier) - 0.5
		vx := bayX + u*(bayW*0.66) + (rng.Float64()-0.5)*0.04
		vz := D*0.5 + bayD*(0.36+0.26*math.Cos(u*math.Pi*0.7))
		vy := shelfY0 + 0.025
		if tier == 1 {
			vy = shelfY1 + 0.025
		}
		r := 0.065 + rng.Float64()*0.035
		h := 0.24 + rng.Float64()*0.14
		mapoAddPotionFlask(p, vx, vy, vz, r, h, cfg.segments)
	}

	// Hanging mortar-and-pestle wrought-iron shop sign on +X corner.
	signY := plinthH + gfH*0.90
	signX := W*0.5 + 0.06
	signZ := D*0.5 - 0.35
	mapoAddBeam(p.wood, mapoVec3{signX, signY, signZ}, mapoVec3{signX + 1.05, signY, signZ}, 0.07, 0.07)
	mapoAddBeam(p.wood, mapoVec3{signX, signY - 0.55, signZ}, mapoVec3{signX + 0.72, signY, signZ}, 0.05, 0.05)
	// Hanging signboard plaque + mortar-and-pestle silhouette.
	signCX := signX + 0.64
	mapoAddBox(p.wood, signCX, signY-0.36, signZ, 0.64, 0.46, 0.06)
	mortarPts := []mapoLathePt{
		{y: signY - 0.50, r: 0.08},
		{y: signY - 0.46, r: 0.13},
		{y: signY - 0.32, r: 0.16},
		{y: signY - 0.28, r: 0.14},
	}
	mapoAddLathe(p.glow, signCX, signZ, mortarPts, 10, true, true)
	mapoAddCylinder(p.wood, mapoVec3{signCX - 0.02, signY - 0.36, signZ}, mapoVec3{signCX + 0.12, signY - 0.16, signZ}, 0.028, 0.042, 8, 0, false, true, true)

	// Herb planter box on left side wall.
	mapoAddHerbPlanter(p, -W*0.5-0.18, plinthH+gfH*0.36, 0, 0.26, 0.22, D*0.42, rng)

	// Pitched slate gable roof.
	ridgeTop := mapoAddGableRoof(p, 0, H, 0, topW, topD, cfg.roofPitch, 0.48, 0.44, 0.16)

	// Optional stone chimney on -X side rising past ridge.
	if cfg.chimney {
		mapoAddChimney(p, -W*0.38, -D*0.26, 0.78, 0.74, ridgeTop+0.95, 0, 0)
	}
}

// mapoBuildVictorian builds an ornate dark-mahogany and brass 1890s chemist shopfront
// with curved glass display bays housing glowing ruby/emerald carboy globes, gold fascia
// lettering panel, fluted pilasters, mansard/hipped roof, and optional tall brick chimney.
func mapoBuildVictorian(cfg mapoNormalizedOpts, rng *mapoRNG, p *mapoParts) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	storyH := H / float64(cfg.stories)
	plinthH := math.Min(0.36, storyH*0.14)

	// Granite base plinth.
	mapoAddBox(p.wall, 0, plinthH*0.5, 0, W+0.20, plinthH, D+0.20)
	// Main brick/masonry upper block.
	mapoAddBox(p.wall, 0, plinthH+(H-plinthH)*0.5, 0, W, H-plinthH, D)

	// Ground floor mahogany shopfront cladding + recessed central entryway.
	gfH := storyH - plinthH
	frontZ := D * 0.5
	mapoAddBox(p.wood, 0, plinthH+gfH*0.5, frontZ+0.06, W+0.08, gfH, 0.14)

	// Ornate fluted pilasters framing the shopfront bays.
	pilasterXs := []float64{-W * 0.47, -W * 0.16, W * 0.16, W * 0.47}
	for _, px := range pilasterXs {
		mapoAddBox(p.wood, px, plinthH+gfH*0.5, frontZ+0.16, 0.24, gfH, 0.22)
		mapoAddBox(p.roof, px, plinthH+gfH-0.14, frontZ+0.19, 0.30, 0.18, 0.26)
		mapoAddBox(p.wall, px, plinthH+0.12, frontZ+0.19, 0.28, 0.24, 0.26)
	}

	// Recessed double entry door with glass transoms.
	doorW := W * 0.24
	doorH := math.Min(2.30, gfH*0.78)
	mapoAddBox(p.wood, 0, plinthH+doorH*0.5, frontZ+0.02, doorW, doorH, 0.10)
	mapoAddBox(p.glass, -doorW*0.24, plinthH+doorH*0.64, frontZ+0.08, doorW*0.36, doorH*0.44, 0.04)
	mapoAddBox(p.glass, doorW*0.24, plinthH+doorH*0.64, frontZ+0.08, doorW*0.36, doorH*0.44, 0.04)
	// Brass door handles.
	mapoAddCylinder(p.roof, mapoVec3{-0.06, plinthH + doorH*0.45, frontZ + 0.11}, mapoVec3{-0.06, plinthH + doorH*0.55, frontZ + 0.11}, 0.022, 0.022, 8, 0, false, true, true)
	mapoAddCylinder(p.roof, mapoVec3{0.06, plinthH + doorH*0.45, frontZ + 0.11}, mapoVec3{0.06, plinthH + doorH*0.55, frontZ + 0.11}, 0.022, 0.022, 8, 0, false, true, true)

	// Twin curved glass apothecary display bays (-X and +X) housing iconic glowing carboy globes.
	bayW := W * 0.27
	bayD := math.Min(0.58, D*0.13)
	bayH := math.Min(1.75, gfH*0.62)
	bayY := plinthH + gfH*0.22
	for _, sign := range []float64{-1, 1} {
		bx := sign * W * 0.315
		mapoAddBox(p.wood, bx, bayY-0.16, frontZ+bayD*0.45, bayW+0.08, 0.32, bayD+0.08)
		mapoAddBox(p.wood, bx, bayY+bayH+0.08, frontZ+bayD*0.45, bayW+0.12, 0.16, bayD+0.12)
		// Curved glass window arc.
		segs := 5
		for i := 0; i < segs; i++ {
			a0 := -math.Pi*0.42 + (math.Pi*0.84)*float64(i)/float64(segs)
			a1 := -math.Pi*0.42 + (math.Pi*0.84)*float64(i+1)/float64(segs)
			x0 := bx + math.Sin(a0)*(bayW*0.5)
			z0 := frontZ + 0.08 + math.Cos(a0)*bayD
			x1 := bx + math.Sin(a1)*(bayW*0.5)
			z1 := frontZ + 0.08 + math.Cos(a1)*bayD
			p.glass.AddFlatQuad(
				mapoVec3{x0, bayY, z0},
				mapoVec3{x1, bayY, z1},
				mapoVec3{x1, bayY + bayH, z1},
				mapoVec3{x0, bayY + bayH, z0},
				1.0,
			)
		}
		// Central hero Victorian carboy globe inside each bay.
		mapoAddCarboyGlobe(p, bx, bayY+0.02, frontZ+0.08+bayD*0.48, math.Min(0.24, bayW*0.18), math.Min(0.78, bayH*0.58), cfg.segments)
	}

	// Additional vials arranged on upper window shelves inside the two display bays.
	for i := 0; i < cfg.vials; i++ {
		side := -1.0
		if i%2 == 1 {
			side = 1.0
		}
		slot := i / 2
		perSide := (cfg.vials + 1) / 2
		if perSide < 1 {
			perSide = 1
		}
		u := (float64(slot)+0.5)/float64(perSide) - 0.5
		vx := side*W*0.315 + u*(bayW*0.72)
		vz := frontZ + 0.08 + bayD*0.36
		vy := bayY + bayH*0.64
		mapoAddBox(p.wood, side*W*0.315, vy-0.02, vz, bayW*0.82, 0.035, 0.22)
		mapoAddPotionFlask(p, vx, vy, vz, 0.055+rng.Float64()*0.025, 0.22+rng.Float64()*0.10, cfg.segments)
	}

	// Ornate gold/brass fascia lettering panel & moulded shopfront cornice.
	fasciaY := storyH + 0.04
	mapoAddBox(p.wood, 0, fasciaY, frontZ+0.18, W+0.26, 0.56, 0.24)
	mapoAddBox(p.roof, 0, fasciaY, frontZ+0.31, W*0.86, 0.34, 0.04)
	// Decorative brass lettering relief bars across fascia.
	letterCount := 9
	for i := 0; i < letterCount; i++ {
		u := (float64(i)+0.5)/float64(letterCount) - 0.5
		lx := u * W * 0.74
		mapoAddBox(p.glow, lx, fasciaY, frontZ+0.34, 0.09, 0.16, 0.03)
	}
	// Moulded cornice overhang.
	mapoAddBox(p.wood, 0, fasciaY+0.34, frontZ+0.28, W+0.44, 0.14, 0.40)

	// Upper story tall Victorian sash windows with arched stone lintels.
	for s := 1; s < cfg.stories; s++ {
		y0 := float64(s) * storyH
		winY := y0 + storyH*0.54
		winH := math.Min(1.55, storyH*0.56)
		winW := math.Min(1.10, W*0.18)
		for _, fx := range []float64{-0.30, 0.0, 0.30} {
			wx := fx * W
			mapoAddBox(p.wood, wx, winY, frontZ+0.06, winW+0.16, winH+0.16, 0.12)
			mapoAddBox(p.glass, wx, winY, frontZ+0.105, winW, winH, 0.04)
			mapoAddBox(p.wood, wx, winY+winH*0.05, frontZ+0.13, winW, 0.05, 0.04)
			mapoAddBox(p.wall, wx, winY+winH*0.5+0.14, frontZ+0.12, winW+0.28, 0.16, 0.18)
			mapoAddBox(p.wall, wx, winY-winH*0.5-0.10, frontZ+0.12, winW+0.24, 0.10, 0.20)
		}
	}

	// Steep mansard/hipped Victorian slate roof with decorative cresting rail.
	roofH := math.Min(W, D) * 0.34 * math.Tan(cfg.roofPitch*math.Pi/180.0)
	if roofH < 0.7 {
		roofH = 0.7
	}
	mapoAddBox(p.wall, 0, H+0.10, 0, W+0.36, 0.20, D+0.36)
	mapoAddSkewedBox(p.roof, 0, H+0.18, H+0.18+roofH, 0, W+0.34, D+0.34, W*0.64, D*0.56, 0, 0)
	// Decorative brass cresting finials along roof ridge.
	topY := H + 0.18 + roofH
	mapoAddBox(p.wood, 0, topY+0.08, 0, W*0.64, 0.12, D*0.56)
	for i := 0; i < 5; i++ {
		u := float64(i)/4.0 - 0.5
		mapoAddCylinder(p.roof,
			mapoVec3{u * W * 0.58, topY + 0.14, D * 0.26},
			mapoVec3{u * W * 0.58, topY + 0.42, D * 0.26},
			0.032, 0.008, 6, 0, true, false, true)
	}

	// Optional tall Victorian chimney stack with twin terracotta/slate flue pots.
	if cfg.chimney {
		chimTop := topY + 1.15
		cx, cz := W*0.36, -D*0.24
		mapoAddChimney(p, cx, cz, 0.86, 0.68, chimTop, 0, 0)
		for _, sx := range []float64{-0.20, 0.20} {
			mapoAddCylinder(p.wall,
				mapoVec3{cx + sx, chimTop + 0.26, cz},
				mapoVec3{cx + sx, chimTop + 0.72, cz},
				0.13, 0.11, 10, 0, false, false, true)
		}
	}
}

// mapoBuildWitch builds a steeply-pitched crooked woodland herbalist cottage with
// skewed timber-and-plaster walls, curved mossy shingle roof, hanging dried-herb bundles,
// outdoor bubbling cauldron on a tripod, and crooked stone chimney.
func mapoBuildWitch(cfg mapoNormalizedOpts, rng *mapoRNG, p *mapoParts) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	storyH := H / float64(cfg.stories)
	leanX := (rng.Float64() - 0.5) * 0.28
	leanZ := (rng.Float64() - 0.5) * 0.22

	// Cobblestone irregular foundation base.
	plinthH := math.Min(0.36, storyH*0.16)
	mapoAddBox(p.wall, 0, plinthH*0.5, 0, W+0.26, plinthH, D+0.26)

	// Stacked crooked / flared cottage walls.
	curX, curZ := 0.0, 0.0
	curW, curD := W, D
	for s := 0; s < cfg.stories; s++ {
		y0 := plinthH
		if s > 0 {
			y0 = float64(s) * storyH
		}
		y1 := float64(s+1) * storyH
		nextW := curW * 1.07
		nextD := curD * 1.06
		dx := leanX * (0.7 + float64(s)*0.5)
		dz := leanZ * (0.7 + float64(s)*0.5)
		mapoAddSkewedBox(p.wall, curX, y0, y1, curZ, curW, curD, nextW, nextD, dx, dz)

		// Crooked timber corner posts.
		for _, sx := range []float64{-0.5, 0.5} {
			for _, sz := range []float64{-0.5, 0.5} {
				p0 := mapoVec3{curX + sx*curW, y0, curZ + sz*curD}
				p1 := mapoVec3{curX + dx + sx*nextW, y1, curZ + dz + sz*nextD}
				mapoAddBeam(p.wood, p0, p1, 0.16, 0.16)
			}
		}
		curX += dx
		curZ += dz
		curW, curD = nextW, nextD
	}

	// Rustic arched plank door on front left.
	doorW := math.Min(1.10, W*0.22)
	doorH := math.Min(1.95, storyH*0.76)
	doorX := -W * 0.22
	doorZ := D * 0.5
	mapoAddBox(p.wood, doorX, plinthH+doorH*0.5, doorZ+0.08, doorW+0.18, doorH+0.14, 0.16)
	mapoAddCylinder(p.wood, mapoVec3{doorX, plinthH + doorH, doorZ + 0.08}, mapoVec3{doorX, plinthH + doorH, doorZ + 0.16}, doorW*0.52, doorW*0.52, 10, 0, true, true, true)
	// Warm lantern beside door.
	mapoAddLantern(p, doorX+doorW*0.66, plinthH+doorH*0.92, doorZ+0.26, 0.10, 0.30, cfg.segments)

	// Glowing crooked cottage window + sill with potion vials.
	winX := W * 0.20
	winY := plinthH + storyH*0.48
	winW := math.Min(1.25, W*0.26)
	winH := math.Min(1.10, storyH*0.42)
	mapoAddBox(p.wood, winX, winY, doorZ+0.10, winW+0.18, winH+0.18, 0.14)
	mapoAddBox(p.glass, winX, winY, doorZ+0.15, winW, winH, 0.04)
	mapoAddBox(p.wood, winX, winY-winH*0.5-0.08, doorZ+0.24, winW+0.34, 0.10, 0.34)
	for i := 0; i < cfg.vials; i++ {
		u := (float64(i)+0.5)/float64(cfg.vials) - 0.5
		vx := winX + u*(winW*0.92)
		vz := doorZ + 0.26 + (rng.Float64()-0.5)*0.06
		r := 0.048 + rng.Float64()*0.028
		h := 0.18 + rng.Float64()*0.12
		mapoAddPotionFlask(p, vx, winY-winH*0.5-0.03, vz, r, h, cfg.segments)
	}

	// Outdoor bubbling witch's cauldron on timber tripod with glowing potion brew & embers.
	caulX := W*0.5 + 0.72
	caulZ := D * 0.32
	caulR := math.Min(0.46, W*0.09)
	caulY := 0.24
	// Tripod legs grounded at Y = 0.
	tripodTop := mapoVec3{caulX, caulY + caulR*2.45, caulZ}
	for i := 0; i < 3; i++ {
		a := float64(i)*2.0*math.Pi/3.0 + 0.3
		fx, fz := caulX+math.Cos(a)*caulR*1.65, caulZ+math.Sin(a)*caulR*1.65
		mapoAddCylinder(p.wood, mapoVec3{fx, 0, fz}, mapoVec3{fx, 0.04, fz}, 0.055, 0.050, 6, 0, true, true, true)
		mapoAddCylinder(p.wood, mapoVec3{fx, 0.03, fz}, tripodTop, 0.045, 0.032, 6, 0, true, true, true)
	}
	// Cauldron iron pot body (lathed).
	caulPts := []mapoLathePt{
		{y: caulY, r: caulR * 0.45},
		{y: caulY + caulR*0.25, r: caulR * 0.92},
		{y: caulY + caulR*0.65, r: caulR},
		{y: caulY + caulR*1.05, r: caulR * 0.82},
		{y: caulY + caulR*1.16, r: caulR * 0.94},
	}
	mapoAddLathe(p.wood, caulX, caulZ, caulPts, cfg.segments, true, false)
	// Glowing bubbling elixir surface + rising bubbles.
	mapoAddCylinder(p.glow,
		mapoVec3{caulX, caulY + caulR*0.98, caulZ},
		mapoVec3{caulX, caulY + caulR*1.08, caulZ},
		caulR*0.76, caulR*0.76, cfg.segments, 0, false, false, true)
	for i := 0; i < 4; i++ {
		ba := rng.Float64() * 2.0 * math.Pi
		br := rng.Float64() * caulR * 0.48
		by := caulY + caulR*(1.12+float64(i)*0.12)
		rad := 0.04 + rng.Float64()*0.035
		mapoAddCylinder(p.glow, mapoVec3{caulX + math.Cos(ba)*br, by - rad, caulZ + math.Sin(ba)*br},
			mapoVec3{caulX + math.Cos(ba)*br, by + rad, caulZ + math.Sin(ba)*br}, rad*0.7, rad*0.7, 8, 0, false, true, true)
	}
	// Glowing fire embers under cauldron grounded at Y = 0.
	mapoAddCylinder(p.glow, mapoVec3{caulX, 0.0, caulZ}, mapoVec3{caulX, 0.14, caulZ}, caulR*0.68, caulR*0.36, 8, 0, true, true, true)

	// Steeply-pitched crooked mossy shingle roof with sagged ridge.
	pitch := math.Max(cfg.roofPitch, 42.0)
	overhangX := 0.62
	overhangZ := 0.56
	halfX := curW*0.5 + overhangX
	halfZ := curD*0.5 + overhangZ
	ridgeH := (curW * 0.5) * math.Tan(pitch*math.Pi/180.0)
	ridgeSegs := 6
	ridgeLean := leanX * 1.4

	for i := 0; i < ridgeSegs; i++ {
		t0 := float64(i)/float64(ridgeSegs) - 0.5
		t1 := float64(i+1)/float64(ridgeSegs) - 0.5
		z0 := curZ + t0*(2.0*halfZ)
		z1 := curZ + t1*(2.0*halfZ)
		// Gentle organic sag in the middle of the ridge.
		sag0 := -0.22 * (1.0 - 4.0*t0*t0)
		sag1 := -0.22 * (1.0 - 4.0*t1*t1)
		rx0 := curX + ridgeLean + math.Sin(t0*math.Pi)*0.12
		rx1 := curX + ridgeLean + math.Sin(t1*math.Pi)*0.12
		ry0 := H + ridgeH + sag0
		ry1 := H + ridgeH + sag1

		eaveDrop := overhangX * math.Tan(pitch*math.Pi/180.0) * 0.65
		ey := H - eaveDrop
		thick := 0.18

		for _, sign := range []float64{-1, 1} {
			ex := curX + sign*halfX
			r0 := mapoVec3{rx0, ry0 + thick, z0}
			r1 := mapoVec3{rx1, ry1 + thick, z1}
			e0 := mapoVec3{ex, ey + thick, z0}
			e1 := mapoVec3{ex, ey + thick, z1}
			rb0 := mapoVec3{rx0, ry0, z0}
			rb1 := mapoVec3{rx1, ry1, z1}
			eb0 := mapoVec3{ex, ey, z0}
			eb1 := mapoVec3{ex, ey, z1}
			if sign > 0 {
				p.roof.AddFlatQuad(r1, e1, e0, r0, 1.0)
				p.roof.AddFlatQuad(rb0, eb0, eb1, rb1, 1.0)
				p.roof.AddFlatQuad(eb0, e0, e1, eb1, 1.0)
			} else {
				p.roof.AddFlatQuad(r0, e0, e1, r1, 1.0)
				p.roof.AddFlatQuad(rb1, eb1, eb0, rb0, 1.0)
				p.roof.AddFlatQuad(eb1, e1, e0, eb0, 1.0)
			}
		}
	}
	// Front & back gable triangles.
	p.wall.AddFlatTri(mapoVec3{curX - curW*0.5, H, curZ + curD*0.5}, mapoVec3{curX + curW*0.5, H, curZ + curD*0.5}, mapoVec3{curX + ridgeLean, H + ridgeH, curZ + curD*0.5})
	p.wall.AddFlatTri(mapoVec3{curX + curW*0.5, H, curZ - curD*0.5}, mapoVec3{curX - curW*0.5, H, curZ - curD*0.5}, mapoVec3{curX + ridgeLean, H + ridgeH, curZ - curD*0.5})

	// Hanging dried-herb bundles dangling along the front eaves.
	bundleCount := 6
	for i := 0; i < bundleCount; i++ {
		u := (float64(i)+0.5)/float64(bundleCount) - 0.5
		bx := curX + u*(curW*0.86)
		bz := curZ + curD*0.5 + 0.34
		mapoAddHerbBundle(p, bx, H-0.06, bz, 0.42+rng.Float64()*0.22, rng)
	}

	// Optional crooked stone chimney.
	if cfg.chimney {
		mapoAddChimney(p, -W*0.36, -D*0.24, 0.76, 0.72, H+ridgeH+0.95, -0.34+leanX, 0.14)
	}
}

// mapoBuildHerbalist builds a traditional East Asian timber medicine hall pavilion
// with raised stone plinth, timber columns & eaves brackets, wooden sliding lattice doors,
// upturned tiled eaves, hanging calabash gourd sign, and outdoor herb drying racks.
func mapoBuildHerbalist(cfg mapoNormalizedOpts, rng *mapoRNG, p *mapoParts) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	plinthH := math.Min(0.42, H*0.10)
	storyH := (H - plinthH) / float64(cfg.stories)

	// Raised stone platform plinth with front entry steps.
	mapoAddBox(p.wall, 0, plinthH*0.5, 0, W+0.80, plinthH, D+0.80)
	steps := 3
	for i := 0; i < steps; i++ {
		sh := plinthH * float64(steps-i) / float64(steps)
		mapoAddBox(p.wall, 0, sh*0.5, D*0.5+0.40+float64(i)*0.24+0.12, W*0.38, sh, 0.24)
	}

	// Multi-tiered timber medicine hall stories.
	for s := 0; s < cfg.stories; s++ {
		scale := 1.0 - float64(s)*0.14
		sw := W * scale
		sd := D * scale
		y0 := plinthH + float64(s)*storyH
		y1 := y0 + storyH

		// Inner timber & plaster core.
		mapoAddBox(p.wall, 0, y0+storyH*0.5, 0, sw*0.90, storyH, sd*0.88)

		// Perimeter round lacquered timber columns & dougong bracket caps.
		colCols := 4
		for i := 0; i < colCols; i++ {
			u := float64(i)/float64(colCols-1) - 0.5
			cx := u * sw
			for _, sz := range []float64{-0.5, 0.5} {
				cz := sz * sd
				mapoAddCylinder(p.wood, mapoVec3{cx, y0, cz}, mapoVec3{cx, y1, cz}, 0.12, 0.11, 10, 0, false, true, true)
				// Eaves bracket block.
				mapoAddBox(p.wood, cx, y1-0.12, cz, 0.34, 0.16, 0.34)
			}
		}
		// Horizontal lintel beams.
		mapoAddBox(p.wood, 0, y1-0.08, sd*0.5, sw+0.24, 0.16, 0.16)
		mapoAddBox(p.wood, 0, y1-0.08, -sd*0.5, sw+0.24, 0.16, 0.16)

		// Wooden sliding lattice doors (kumiko/shoji grid) on front facade.
		doorH := storyH * 0.78
		panelCount := 4
		panelW := (sw * 0.82) / float64(panelCount)
		for i := 0; i < panelCount; i++ {
			px := -sw*0.41 + (float64(i)+0.5)*panelW
			pz := sd*0.44 + 0.05
			mapoAddBox(p.wood, px, y0+doorH*0.5, pz, panelW-0.04, doorH, 0.06)
			mapoAddBox(p.glass, px, y0+doorH*0.56, pz+0.02, panelW-0.14, doorH*0.64, 0.03)
			// Lattice mullions.
			mapoAddBox(p.wood, px, y0+doorH*0.56, pz+0.04, 0.03, doorH*0.64, 0.03)
			for r := -1; r <= 1; r++ {
				mapoAddBox(p.wood, px, y0+doorH*(0.56+float64(r)*0.18), pz+0.04, panelW-0.14, 0.03, 0.03)
			}
		}

		// Intermediate tiered eaves roof between stories (or main top roof on top story).
		eaveOver := 0.78
		if s < cfg.stories-1 {
			mapoAddUpturnedEaveRoof(p, 0, y1, 0, sw, sd, eaveOver, 0.42, 0.24, true)
		} else {
			ridgeH := (sd * 0.5) * math.Tan(cfg.roofPitch*math.Pi/180.0)
			mapoAddUpturnedEaveRoof(p, 0, y1, 0, sw, sd, eaveOver+0.12, ridgeH, 0.34, false)
		}
	}

	// Hanging traditional calabash gourd (hulu) apothecary sign on right front corner + glowing paper lanterns.
	signX := W*0.5 + 0.46
	signY := plinthH + storyH*0.86
	signZ := D*0.5 + 0.28
	mapoAddBeam(p.wood, mapoVec3{W * 0.48, signY, signZ}, mapoVec3{signX + 0.14, signY, signZ}, 0.07, 0.07)
	mapoAddCylinder(p.wood, mapoVec3{signX, signY, signZ}, mapoVec3{signX, signY - 0.20, signZ}, 0.02, 0.02, 6, 0, true, true, true)
	gourdPts := []mapoLathePt{
		{y: signY - 0.86, r: 0.04},
		{y: signY - 0.78, r: 0.17},
		{y: signY - 0.64, r: 0.20},
		{y: signY - 0.52, r: 0.09},
		{y: signY - 0.38, r: 0.14},
		{y: signY - 0.24, r: 0.06},
		{y: signY - 0.20, r: 0.03},
	}
	mapoAddLathe(p.glow, signX, signZ, gourdPts, cfg.segments, true, true)

	// Pair of warm glowing lanterns flanking the front steps.
	for _, sx := range []float64{-1, 1} {
		mapoAddLantern(p, sx*W*0.24, plinthH+storyH*0.88, D*0.5+0.26, 0.14, 0.40, cfg.segments)
	}

	// Outdoor wooden herb drying rack on -X side with trays and herbal medicine jars (vials).
	rackX := -W*0.5 - 0.72
	rackZ := 0.0
	rackW := 0.78
	rackD := math.Min(2.4, D*0.52)
	rackH := 1.15
	for _, sx := range []float64{-0.45, 0.45} {
		for _, sz := range []float64{-0.46, 0.46} {
			mapoAddCylinder(p.wood,
				mapoVec3{rackX + sx*rackW, 0, rackZ + sz*rackD},
				mapoVec3{rackX + sx*rackW, rackH, rackZ + sz*rackD},
				0.038, 0.032, 6, 0, true, true, true)
		}
	}
	// Two drying tray tiers.
	mapoAddBox(p.wood, rackX, 0.54, rackZ, rackW, 0.06, rackD)
	mapoAddBox(p.wood, rackX, 0.98, rackZ, rackW, 0.06, rackD)
	// Herbs & apothecary elixir jars on the racks.
	for i := 0; i < cfg.vials; i++ {
		tier := i % 2
		slot := i / 2
		perTier := (cfg.vials + 1) / 2
		if tier == 1 {
			perTier = cfg.vials / 2
		}
		if perTier < 1 {
			perTier = 1
		}
		u := (float64(slot)+0.5)/float64(perTier) - 0.5
		vz := rackZ + u*(rackD*0.82)
		vx := rackX + (rng.Float64()-0.5)*rackW*0.42
		vy := 0.57
		if tier == 1 {
			vy = 1.01
		}
		mapoAddPotionFlask(p, vx, vy, vz, 0.055+rng.Float64()*0.022, 0.20+rng.Float64()*0.08, cfg.segments)
	}

	// Optional rear stone herbal-decoction stove chimney.
	if cfg.chimney {
		ridgeH := (D * 0.5) * math.Tan(cfg.roofPitch*math.Pi/180.0)
		mapoAddChimney(p, -W*0.30, -D*0.5-0.36, 0.68, 0.64, H+ridgeH*0.85+0.6, 0, 0)
	}
}

// mapoAddUpturnedEaveRoof builds an East Asian curved hip-and-gable roof with upturned corners.
func mapoAddUpturnedEaveRoof(p *mapoParts, cx, eaveY, cz, spanX, spanZ, overhang, ridgeH, upturn float64, skirtOnly bool) {
	halfX := spanX*0.5 + overhang
	halfZ := spanZ*0.5 + overhang
	ridgeX := spanX * 0.34
	if skirtOnly {
		ridgeX = spanX * 0.48
	}
	steps := 5
	for i := 0; i < steps; i++ {
		t0 := float64(i) / float64(steps)
		t1 := float64(i+1) / float64(steps)
		// Concave sweeping profile from ridge (t=0) to upturned eave (t=1).
		yAt := func(t float64) float64 {
			return eaveY + ridgeH*(1.0-t)*(1.0-t) + upturn*math.Pow(t, 3.0)
		}
		xAt := func(t float64) float64 {
			return ridgeX + (halfX-ridgeX)*t
		}
		zAt := func(t float64) float64 {
			if skirtOnly {
				return spanZ*0.44 + (halfZ-spanZ*0.44)*t
			}
			return halfZ * t
		}

		y0, y1 := yAt(t0), yAt(t1)
		x0, x1 := xAt(t0), xAt(t1)
		z0, z1 := zAt(t0), zAt(t1)
		// Corner upturn lift at ends.
		lift0 := upturn * 0.55 * t0 * t0
		lift1 := upturn * 0.55 * t1 * t1

		// Front (+Z) and Back (-Z) slopes.
		p.roof.AddFlatQuad(
			mapoVec3{cx - x1, y1 + lift1, cz + z1},
			mapoVec3{cx + x1, y1 + lift1, cz + z1},
			mapoVec3{cx + x0, y0 + lift0, cz + z0},
			mapoVec3{cx - x0, y0 + lift0, cz + z0},
			1.0,
		)
		p.roof.AddFlatQuad(
			mapoVec3{cx + x1, y1 + lift1, cz - z1},
			mapoVec3{cx - x1, y1 + lift1, cz - z1},
			mapoVec3{cx - x0, y0 + lift0, cz - z0},
			mapoVec3{cx + x0, y0 + lift0, cz - z0},
			1.0,
		)
		// Right (+X) and Left (-X) hipped slopes.
		p.roof.AddFlatQuad(
			mapoVec3{cx + x1, y1 + lift1, cz + z1},
			mapoVec3{cx + x1, y1 + lift1, cz - z1},
			mapoVec3{cx + x0, y0 + lift0, cz - z0},
			mapoVec3{cx + x0, y0 + lift0, cz + z0},
			1.0,
		)
		p.roof.AddFlatQuad(
			mapoVec3{cx - x1, y1 + lift1, cz - z1},
			mapoVec3{cx - x1, y1 + lift1, cz + z1},
			mapoVec3{cx - x0, y0 + lift0, cz + z0},
			mapoVec3{cx - x0, y0 + lift0, cz - z0},
			1.0,
		)
	}
	if !skirtOnly {
		// Ornate ridge beam with upturned chiwen finials.
		mapoAddBox(p.wood, cx, eaveY+ridgeH+0.10, cz, ridgeX*2.0+0.24, 0.20, 0.22)
		for _, sx := range []float64{-1, 1} {
			mapoAddCylinder(p.roof,
				mapoVec3{cx + sx*(ridgeX+0.06), eaveY + ridgeH + 0.14, cz},
				mapoVec3{cx + sx*(ridgeX+0.22), eaveY + ridgeH + 0.52, cz},
				0.10, 0.04, 6, 0, true, false, true)
		}
	}
}

// mapoBuildAlchemist builds an ornate stone-and-copper fantasy distillery tower annex
// with rooftop glass alembic dome, helical copper condenser coils, glowing arcane elixir vats,
// vaulted workshop hall, and optional furnace chimney stack.
func mapoBuildAlchemist(cfg mapoNormalizedOpts, rng *mapoRNG, p *mapoParts) {
	W, D, H := cfg.width, cfg.depth, cfg.height
	plinthH := math.Min(0.36, H*0.09)

	// Main stone workshop hall on left/center (-X).
	hallW := W * 0.68
	hallX := -W * 0.16
	mapoAddBox(p.wall, hallX, plinthH*0.5, 0, hallW+0.24, plinthH, D+0.24)
	mapoAddBox(p.wall, hallX, plinthH+(H-plinthH)*0.5, 0, hallW, H-plinthH, D)

	// Corner stone buttresses on hall.
	for _, sx := range []float64{-0.5, 0.5} {
		for _, sz := range []float64{-0.5, 0.5} {
			mapoAddSkewedBox(p.wall, hallX+sx*hallW, 0, H*0.86, sz*D, 0.42, 0.42, 0.26, 0.26, -sx*0.08, -sz*0.08)
		}
	}

	// Steep copper-clad gable roof on main workshop hall.
	hallRidgeTop := mapoAddGableRoof(p, hallX, H, 0, hallW, D, cfg.roofPitch, 0.40, 0.36, 0.15)

	// Attached cylindrical stone distillery tower annex on right (+X).
	towerR := math.Min(W*0.26, D*0.44)
	towerX := hallX + hallW*0.5 + towerR*0.42
	towerZ := 0.0
	towerH := H + 1.15
	mapoAddCylinder(p.wall, mapoVec3{towerX, 0, towerZ}, mapoVec3{towerX, plinthH * 1.2, towerZ}, towerR*1.12, towerR*1.08, cfg.segments, 0, false, true, true)
	mapoAddCylinder(p.wall, mapoVec3{towerX, plinthH * 1.2, towerZ}, mapoVec3{towerX, towerH, towerZ}, towerR, towerR*0.96, cfg.segments, 0, false, false, true)
	// Copper cornice band around tower top.
	mapoAddCylinder(p.roof, mapoVec3{towerX, towerH - 0.16, towerZ}, mapoVec3{towerX, towerH + 0.12, towerZ}, towerR*1.06, towerR*1.06, cfg.segments, 0, false, true, true)

	// Rooftop glass alembic dome on the tower with copper meridian ribs and glowing arcane core.
	domeR := towerR * 0.90
	domeBaseY := towerH + 0.12
	domePts := make([]mapoLathePt, 0, 9)
	for i := 0; i <= 8; i++ {
		a := float64(i) * (math.Pi * 0.5) / 8.0
		domePts = append(domePts, mapoLathePt{
			y: domeBaseY + math.Sin(a)*domeR*1.12,
			r: math.Cos(a) * domeR,
		})
	}
	mapoAddLathe(p.glass, towerX, towerZ, domePts, cfg.segments, false, false)

	// Copper alembic neck + finial spire atop dome.
	spireBase := domeBaseY + domeR*1.10
	mapoAddCylinder(p.roof, mapoVec3{towerX, spireBase, towerZ}, mapoVec3{towerX, spireBase + 0.65, towerZ}, domeR*0.24, domeR*0.12, cfg.segments, 0, false, true, true)
	mapoAddCylinder(p.roof, mapoVec3{towerX, spireBase + 0.65, towerZ}, mapoVec3{towerX, spireBase + 1.15, towerZ}, domeR*0.12, 0.015, 10, 0, false, false, true)

	// Copper meridian ribs arching over the glass dome.
	ribCount := 6
	for i := 0; i < ribCount; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(ribCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		for k := 0; k < 6; k++ {
			a0 := float64(k) * (math.Pi * 0.5) / 6.0
			a1 := float64(k+1) * (math.Pi * 0.5) / 6.0
			p0 := mapoVec3{towerX + ca*math.Cos(a0)*domeR*1.02, domeBaseY + math.Sin(a0)*domeR*1.12, towerZ + sa*math.Cos(a0)*domeR*1.02}
			p1 := mapoVec3{towerX + ca*math.Cos(a1)*domeR*1.02, domeBaseY + math.Sin(a1)*domeR*1.12, towerZ + sa*math.Cos(a1)*domeR*1.02}
			mapoAddCylinder(p.roof, p0, p1, 0.042, 0.042, 6, 0, true, false, false)
		}
	}

	// Glowing arcane alembic core inside the rooftop glass dome.
	corePts := []mapoLathePt{
		{y: domeBaseY + 0.08, r: domeR * 0.34},
		{y: domeBaseY + domeR*0.42, r: domeR * 0.52},
		{y: domeBaseY + domeR*0.78, r: domeR * 0.26},
		{y: domeBaseY + domeR*0.92, r: domeR * 0.06},
	}
	mapoAddLathe(p.glow, towerX, towerZ, corePts, cfg.segments, true, true)

	// Helical copper condenser coil wrapping down the front-right side of the distillery tower.
	coilX := towerX + towerR*0.92
	coilZ := towerZ + towerR*0.64
	coilTopY := towerH * 0.84
	coilBotY := plinthH + 0.55
	coilR := math.Min(0.36, towerR*0.32)
	mapoAddHelixTube(p.roof, coilX, coilBotY, coilTopY, coilZ, coilR, 0.048, 4.5, 42, 8)
	// Copper feed pipe from alembic dome into condenser coil.
	mapoAddCylinder(p.roof, mapoVec3{towerX + towerR*0.55, domeBaseY + 0.32, towerZ + towerR*0.35}, mapoVec3{coilX, coilTopY, coilZ}, 0.065, 0.055, 8, 0, false, true, true)

	// Glowing arcane elixir collector vat at the bottom of the condenser coil (grounded at Y = 0).
	vatR := coilR * 1.15
	mapoAddCylinder(p.wood, mapoVec3{coilX, 0, coilZ}, mapoVec3{coilX, 0.16, coilZ}, vatR*1.15, vatR*1.08, cfg.segments, 0, false, true, true)
	mapoAddCylinder(p.glass, mapoVec3{coilX, 0.16, coilZ}, mapoVec3{coilX, coilBotY + 0.28, coilZ}, vatR, vatR, cfg.segments, 0, false, false, true)
	mapoAddCylinder(p.glow, mapoVec3{coilX, 0.20, coilZ}, mapoVec3{coilX, coilBotY + 0.12, coilZ}, vatR*0.82, vatR*0.82, cfg.segments, 0, false, true, true)
	mapoAddCylinder(p.roof, mapoVec3{coilX, coilBotY + 0.26, coilZ}, mapoVec3{coilX, coilBotY + 0.42, coilZ}, vatR*1.06, vatR*0.72, cfg.segments, 0, false, true, true)

	// Front arched workshop entry door & glowing elixir display window with vials.
	frontZ := D * 0.5
	storyH := H / float64(cfg.stories)
	doorW := math.Min(1.12, hallW*0.26)
	doorH := math.Min(2.15, storyH*0.80)
	doorX := hallX - hallW*0.24
	mapoAddBox(p.wood, doorX, plinthH+doorH*0.5, frontZ+0.06, doorW+0.18, doorH+0.12, 0.14)
	mapoAddBox(p.roof, doorX, plinthH+doorH*0.5, frontZ+0.11, doorW*0.86, 0.08, 0.06)

	// Glowing display window on right side of hall + exterior potion bench with vials.
	winX := hallX + hallW*0.18
	winW := math.Min(1.65, hallW*0.38)
	winH := math.Min(1.35, storyH*0.50)
	winY := plinthH + storyH*0.52
	mapoAddBox(p.wood, winX, winY, frontZ+0.06, winW+0.16, winH+0.16, 0.14)
	mapoAddBox(p.glass, winX, winY, frontZ+0.11, winW, winH, 0.04)
	benchY := plinthH + 0.62
	mapoAddBox(p.wood, winX, benchY, frontZ+0.34, winW*1.05, 0.08, 0.44)
	for _, sx := range []float64{-0.42, 0.42} {
		mapoAddBox(p.wood, winX+sx*winW, benchY*0.5, frontZ+0.34, 0.10, benchY, 0.36)
	}
	for i := 0; i < cfg.vials; i++ {
		u := (float64(i)+0.5)/float64(cfg.vials) - 0.5
		vx := winX + u*(winW*0.88)
		vz := frontZ + 0.34 + (rng.Float64()-0.5)*0.12
		r := 0.052 + rng.Float64()*0.030
		h := 0.22 + rng.Float64()*0.14
		mapoAddPotionFlask(p, vx, benchY+0.04, vz, r, h, cfg.segments)
	}

	// Optional tall alchemical furnace chimney with copper exhaust hood.
	if cfg.chimney {
		chimX := hallX - hallW*0.36
		chimZ := -D * 0.24
		chimTop := hallRidgeTop + 1.25
		mapoAddChimney(p, chimX, chimZ, 0.80, 0.76, chimTop, 0, 0)
		mapoAddCylinder(p.roof, mapoVec3{chimX, chimTop + 0.30, chimZ}, mapoVec3{chimX, chimTop + 0.86, chimZ}, 0.26, 0.18, 10, 0, false, false, true)
	}
}

func mapoTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mapoNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mapoNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mapoRNG struct {
	state uint64
}

func mapoNewRNG(seed int64) *mapoRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mapoRNG{state: s}
}

func (r *mapoRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mapoRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mapoCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mapoCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mapoCleanZero(v[0]), mapoCleanZero(v[1]), mapoCleanZero(v[2])}
}

func mapoIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mapoParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mapoSRGBToLinear(float64(r) / 255.0),
		mapoSRGBToLinear(float64(g) / 255.0),
		mapoSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mapoSRGBToLinear(c float64) float64 {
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

func mapoWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshapothecary-*.tmp")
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
