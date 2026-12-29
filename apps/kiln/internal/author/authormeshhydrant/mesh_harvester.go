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
	mhrvDefaultPreset      = "combine"
	mhrvDefaultLength      = 8.8
	mhrvDefaultWidth       = 3.4
	mhrvDefaultHeight      = 3.9
	mhrvDefaultHeaderWidth = 7.2
	mhrvDefaultAugerAngle  = 25.0
	mhrvDefaultReelAngle   = 0.0
	mhrvDefaultSegments    = 18
	mhrvDefaultSeed        = int64(1)

	mhrvMinSegments = 8
	mhrvMaxSegments = 64
	mhrvEps         = 1e-12
)

// MeshHarvesterOptions configures BuildMeshHarvester and WriteMeshHarvesterGLB.
type MeshHarvesterOptions struct {
	Preset      string
	Length      float64
	Width       float64
	Height      float64
	HeaderWidth float64
	AugerAngle  float64
	ReelAngle   float64
	Segments    int
	Seed        int64
	PaintColor  string
	HeaderColor string
	SteelColor  string
	TireColor   string
	GlassColor  string
	LightColor  string
}

// DefaultMeshHarvesterOptions returns the default procedural heavy harvester generator options.
func DefaultMeshHarvesterOptions() MeshHarvesterOptions {
	return MeshHarvesterOptions{
		Preset:      mhrvDefaultPreset,
		Length:      mhrvDefaultLength,
		Width:       mhrvDefaultWidth,
		Height:      mhrvDefaultHeight,
		HeaderWidth: mhrvDefaultHeaderWidth,
		AugerAngle:  mhrvDefaultAugerAngle,
		ReelAngle:   mhrvDefaultReelAngle,
		Segments:    mhrvDefaultSegments,
		Seed:        mhrvDefaultSeed,
	}
}

// MeshHarvesterReport summarizes a BuildMeshHarvester or WriteMeshHarvesterGLB run.
type MeshHarvesterReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	HeaderWidth float64    `json:"headerWidth"`
	AugerAngle  float64    `json:"augerAngle"`
	ReelAngle   float64    `json:"reelAngle"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mhrvPalette struct {
	paintHex      string
	headerHex     string
	steelHex      string
	tireHex       string
	glassHex      string
	lightHex      string
	paintRough    float32
	paintMetal    float32
	headerRough   float32
	headerMetal   float32
	steelRough    float32
	steelMetal    float32
	tireRough     float32
	tireMetal     float32
	glassRough    float32
	glassMetal    float32
	lightStrength float32
}

func mhrvPaletteForPreset(preset string) mhrvPalette {
	switch preset {
	case "combine":
		return mhrvPalette{
			paintHex:      "#267332",
			headerHex:     "#e2b620",
			steelHex:      "#8a929a",
			tireHex:       "#1e2125",
			glassHex:      "#15242e",
			lightHex:      "#ffaa24",
			paintRough:    0.28,
			paintMetal:    0.22,
			headerRough:   0.32,
			headerMetal:   0.26,
			steelRough:    0.34,
			steelMetal:    0.82,
			tireRough:     0.88,
			tireMetal:     0.04,
			glassRough:    0.07,
			glassMetal:    0.20,
			lightStrength: 2.6,
		}
	case "corn":
		return mhrvPalette{
			paintHex:      "#b82422",
			headerHex:     "#e2b422",
			steelHex:      "#889098",
			tireHex:       "#1d2024",
			glassHex:      "#14232d",
			lightHex:      "#ffae28",
			paintRough:    0.26,
			paintMetal:    0.24,
			headerRough:   0.34,
			headerMetal:   0.22,
			steelRough:    0.34,
			steelMetal:    0.82,
			tireRough:     0.88,
			tireMetal:     0.04,
			glassRough:    0.07,
			glassMetal:    0.20,
			lightStrength: 2.6,
		}
	case "forestry":
		return mhrvPalette{
			paintHex:      "#d48c1e",
			headerHex:     "#2e343a",
			steelHex:      "#7d868e",
			tireHex:       "#1b1e22",
			glassHex:      "#16262f",
			lightHex:      "#ffbb33",
			paintRough:    0.38,
			paintMetal:    0.24,
			headerRough:   0.46,
			headerMetal:   0.42,
			steelRough:    0.36,
			steelMetal:    0.80,
			tireRough:     0.90,
			tireMetal:     0.04,
			glassRough:    0.08,
			glassMetal:    0.18,
			lightStrength: 2.8,
		}
	case "spice":
		return mhrvPalette{
			paintHex:      "#9c7e58",
			headerHex:     "#76593b",
			steelHex:      "#686056",
			tireHex:       "#2e2a25",
			glassHex:      "#1b2428",
			lightHex:      "#ff8a22",
			paintRough:    0.66,
			paintMetal:    0.34,
			headerRough:   0.62,
			headerMetal:   0.44,
			steelRough:    0.50,
			steelMetal:    0.72,
			tireRough:     0.78,
			tireMetal:     0.32,
			glassRough:    0.10,
			glassMetal:    0.24,
			lightStrength: 2.5,
		}
	case "scifi":
		return mhrvPalette{
			paintHex:      "#3b4d60",
			headerHex:     "#d96b1f",
			steelHex:      "#94a2b0",
			tireHex:       "#1f242c",
			glassHex:      "#102a38",
			lightHex:      "#26d8ff",
			paintRough:    0.34,
			paintMetal:    0.52,
			headerRough:   0.32,
			headerMetal:   0.46,
			steelRough:    0.28,
			steelMetal:    0.86,
			tireRough:     0.82,
			tireMetal:     0.12,
			glassRough:    0.06,
			glassMetal:    0.28,
			lightStrength: 3.2,
		}
	default:
		return mhrvPaletteForPreset("combine")
	}
}

type mhrvNormalizedOpts struct {
	preset      string
	length      float64
	width       float64
	height      float64
	headerWidth float64
	augerAngle  float64
	augerRad    float64
	reelAngle   float64
	reelRad     float64
	segments    int
	seed        int64
	paintColor  [3]float64
	headerColor [3]float64
	steelColor  [3]float64
	tireColor   [3]float64
	glassColor  [3]float64
	lightColor  [3]float64
	palette     mhrvPalette
}

func mhrvNormalizeOptions(opts MeshHarvesterOptions) (mhrvNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mhrvDefaultPreset
	}
	switch preset {
	case "combine", "corn", "forestry", "spice", "scifi":
	default:
		return mhrvNormalizedOpts{}, fmt.Errorf("gen mesh harvester: unsupported preset %q (want combine, corn, forestry, spice, or scifi)", opts.Preset)
	}

	if !mhrvIsFinite(opts.Length) || opts.Length <= 0 {
		return mhrvNormalizedOpts{}, fmt.Errorf("gen mesh harvester: length must be finite and > 0, got %v", opts.Length)
	}
	if !mhrvIsFinite(opts.Width) || opts.Width <= 0 {
		return mhrvNormalizedOpts{}, fmt.Errorf("gen mesh harvester: width must be finite and > 0, got %v", opts.Width)
	}
	if !mhrvIsFinite(opts.Height) || opts.Height <= 0 {
		return mhrvNormalizedOpts{}, fmt.Errorf("gen mesh harvester: height must be finite and > 0, got %v", opts.Height)
	}
	if !mhrvIsFinite(opts.HeaderWidth) || opts.HeaderWidth <= 0 {
		return mhrvNormalizedOpts{}, fmt.Errorf("gen mesh harvester: header-width must be finite and > 0, got %v", opts.HeaderWidth)
	}
	if !mhrvIsFinite(opts.AugerAngle) {
		return mhrvNormalizedOpts{}, fmt.Errorf("gen mesh harvester: auger-angle must be finite, got %v", opts.AugerAngle)
	}
	if !mhrvIsFinite(opts.ReelAngle) {
		return mhrvNormalizedOpts{}, fmt.Errorf("gen mesh harvester: reel-angle must be finite, got %v", opts.ReelAngle)
	}
	if opts.Segments < mhrvMinSegments || opts.Segments > mhrvMaxSegments {
		return mhrvNormalizedOpts{}, fmt.Errorf("gen mesh harvester: segments must be in [%d, %d], got %d", mhrvMinSegments, mhrvMaxSegments, opts.Segments)
	}

	pal := mhrvPaletteForPreset(preset)
	parseOrDefault := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mhrvParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	paintCol, err := parseOrDefault(opts.PaintColor, pal.paintHex, "paint-color")
	if err != nil {
		return mhrvNormalizedOpts{}, err
	}
	headerCol, err := parseOrDefault(opts.HeaderColor, pal.headerHex, "header-color")
	if err != nil {
		return mhrvNormalizedOpts{}, err
	}
	steelCol, err := parseOrDefault(opts.SteelColor, pal.steelHex, "steel-color")
	if err != nil {
		return mhrvNormalizedOpts{}, err
	}
	tireCol, err := parseOrDefault(opts.TireColor, pal.tireHex, "tire-color")
	if err != nil {
		return mhrvNormalizedOpts{}, err
	}
	glassCol, err := parseOrDefault(opts.GlassColor, pal.glassHex, "glass-color")
	if err != nil {
		return mhrvNormalizedOpts{}, err
	}
	lightCol, err := parseOrDefault(opts.LightColor, pal.lightHex, "light-color")
	if err != nil {
		return mhrvNormalizedOpts{}, err
	}

	return mhrvNormalizedOpts{
		preset:      preset,
		length:      opts.Length,
		width:       opts.Width,
		height:      opts.Height,
		headerWidth: opts.HeaderWidth,
		augerAngle:  opts.AugerAngle,
		augerRad:    opts.AugerAngle * math.Pi / 180.0,
		reelAngle:   opts.ReelAngle,
		reelRad:     opts.ReelAngle * math.Pi / 180.0,
		segments:    opts.Segments,
		seed:        opts.Seed,
		paintColor:  paintCol,
		headerColor: headerCol,
		steelColor:  steelCol,
		tireColor:   tireCol,
		glassColor:  glassCol,
		lightColor:  lightCol,
		palette:     pal,
	}, nil
}

type mhrvMats struct {
	paint  *mhrvSubmesh
	header *mhrvSubmesh
	steel  *mhrvSubmesh
	tire   *mhrvSubmesh
	glass  *mhrvSubmesh
	light  *mhrvSubmesh
}

// BuildMeshHarvester constructs a deterministic procedural heavy harvester model.
func BuildMeshHarvester(opts MeshHarvesterOptions) (*scenemodel.Built, MeshHarvesterReport, error) {
	cfg, err := mhrvNormalizeOptions(opts)
	if err != nil {
		return nil, MeshHarvesterReport{}, err
	}

	mats := &mhrvMats{
		paint:  &mhrvSubmesh{},
		header: &mhrvSubmesh{},
		steel:  &mhrvSubmesh{},
		tire:   &mhrvSubmesh{},
		glass:  &mhrvSubmesh{},
		light:  &mhrvSubmesh{},
	}
	rng := mhrvNewRNG(cfg.seed)

	switch cfg.preset {
	case "combine":
		mhrvBuildCombine(cfg, rng, mats, false)
	case "corn":
		mhrvBuildCombine(cfg, rng, mats, true)
	case "forestry":
		mhrvBuildForestry(cfg, rng, mats)
	case "spice":
		mhrvBuildSpice(cfg, rng, mats)
	case "scifi":
		mhrvBuildSciFi(cfg, rng, mats)
	}

	// Ground cleanly at Y = 0.
	allBuilders := []*mhrvSubmesh{mats.paint, mats.header, mats.steel, mats.tire, mats.glass, mats.light}
	minY := math.Inf(1)
	for _, b := range allBuilders {
		for _, p := range b.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		return nil, MeshHarvesterReport{}, fmt.Errorf("gen mesh harvester: preset %q produced no geometry", cfg.preset)
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, b := range allBuilders {
			for i := range b.positions {
				b.positions[i].Y += shift
			}
		}
	}

	type mhrvSlot struct {
		name string
		mesh *mhrvSubmesh
		mat  scenemodel.Material
	}

	slots := []mhrvSlot{
		{
			name: "harvester_paint",
			mesh: mats.paint,
			mat: scenemodel.Material{
				Name:      "harvester_paint",
				BaseColor: math3d.Vec4{X: float32(cfg.paintColor[0]), Y: float32(cfg.paintColor[1]), Z: float32(cfg.paintColor[2]), W: 1.0},
				Roughness: cfg.palette.paintRough,
				Metallic:  cfg.palette.paintMetal,
			},
		},
		{
			name: "harvester_header",
			mesh: mats.header,
			mat: scenemodel.Material{
				Name:      "harvester_header",
				BaseColor: math3d.Vec4{X: float32(cfg.headerColor[0]), Y: float32(cfg.headerColor[1]), Z: float32(cfg.headerColor[2]), W: 1.0},
				Roughness: cfg.palette.headerRough,
				Metallic:  cfg.palette.headerMetal,
			},
		},
		{
			name: "harvester_steel",
			mesh: mats.steel,
			mat: scenemodel.Material{
				Name:      "harvester_steel",
				BaseColor: math3d.Vec4{X: float32(cfg.steelColor[0]), Y: float32(cfg.steelColor[1]), Z: float32(cfg.steelColor[2]), W: 1.0},
				Roughness: cfg.palette.steelRough,
				Metallic:  cfg.palette.steelMetal,
			},
		},
		{
			name: "harvester_tire",
			mesh: mats.tire,
			mat: scenemodel.Material{
				Name:        "harvester_tire",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(cfg.tireColor[0]), Y: float32(cfg.tireColor[1]), Z: float32(cfg.tireColor[2]), W: 1.0},
				Roughness:   cfg.palette.tireRough,
				Metallic:    cfg.palette.tireMetal,
			},
		},
		{
			name: "harvester_glass",
			mesh: mats.glass,
			mat: scenemodel.Material{
				Name:      "harvester_glass",
				BaseColor: math3d.Vec4{X: float32(cfg.glassColor[0]), Y: float32(cfg.glassColor[1]), Z: float32(cfg.glassColor[2]), W: 1.0},
				Roughness: cfg.palette.glassRough,
				Metallic:  cfg.palette.glassMetal,
			},
		},
		{
			name: "harvester_light",
			mesh: mats.light,
			mat: scenemodel.Material{
				Name:      "harvester_light",
				BaseColor: math3d.Vec4{X: float32(cfg.lightColor[0]), Y: float32(cfg.lightColor[1]), Z: float32(cfg.lightColor[2]), W: 1.0},
				Roughness: 0.18,
				Metallic:  0.10,
				Emissive: math3d.Vec3{
					X: float32(cfg.lightColor[0]) * cfg.palette.lightStrength,
					Y: float32(cfg.lightColor[1]) * cfg.palette.lightStrength,
					Z: float32(cfg.lightColor[2]) * cfg.palette.lightStrength,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, s := range slots {
		if len(s.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
		matNames = append(matNames, s.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("harvester")
	if err := root.AddChild(node); err != nil {
		return nil, MeshHarvesterReport{}, fmt.Errorf("gen mesh harvester: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"harvester": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "harvester",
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

	rep := MeshHarvesterReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		HeaderWidth: cfg.headerWidth,
		AugerAngle:  cfg.augerAngle,
		ReelAngle:   cfg.reelAngle,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		Submeshes:   len(parts),
		Materials:   matNames,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		BoundsMin:   mhrvCleanVec3(bMin),
		BoundsMax:   mhrvCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshHarvesterGLB generates a procedural heavy harvester and writes it atomically to outPath.
func WriteMeshHarvesterGLB(outPath string, opts MeshHarvesterOptions) (MeshHarvesterReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshHarvesterReport{}, errors.New("gen mesh harvester: output path is required")
	}

	built, rep, err := BuildMeshHarvester(opts)
	if err != nil {
		return MeshHarvesterReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshHarvesterReport{}, fmt.Errorf("gen mesh harvester: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshHarvesterReport{}, fmt.Errorf("gen mesh harvester: mkdir: %w", err)
	}
	if err := mhrvWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshHarvesterReport{}, fmt.Errorf("gen mesh harvester: write glb: %w", err)
	}

	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Geometry Primitives
// ============================================================================

type mhrvVec3 struct {
	x, y, z float64
}

func (v mhrvVec3) Add(o mhrvVec3) mhrvVec3 { return mhrvVec3{v.x + o.x, v.y + o.y, v.z + o.z} }

func (v mhrvVec3) Sub(o mhrvVec3) mhrvVec3 { return mhrvVec3{v.x - o.x, v.y - o.y, v.z - o.z} }

func (v mhrvVec3) Mul(s float64) mhrvVec3 { return mhrvVec3{v.x * s, v.y * s, v.z * s} }

func (v mhrvVec3) Dot(o mhrvVec3) float64 { return v.x*o.x + v.y*o.y + v.z*o.z }

func (v mhrvVec3) Cross(o mhrvVec3) mhrvVec3 {
	return mhrvVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mhrvVec3) Len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }

func (v mhrvVec3) Norm() mhrvVec3 {
	l := v.Len()
	if l <= mhrvEps {
		return mhrvVec3{0, 1, 0}
	}
	return mhrvVec3{v.x / l, v.y / l, v.z / l}
}

type mhrvSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mhrvSubmesh) AddVertex(p, n mhrvVec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	nn := n.Norm()
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mhrvSubmesh) AddFlatTri(a, b, c mhrvVec3, ua, va, ub, vb, uc, vc float64) {
	n := b.Sub(a).Cross(c.Sub(a)).Norm()
	ia := m.AddVertex(a, n, ua, va)
	ib := m.AddVertex(b, n, ub, vb)
	ic := m.AddVertex(c, n, uc, vc)
	m.indices = append(m.indices, ia, ib, ic)
}

func (m *mhrvSubmesh) AddFlatQuad(a, b, c, d mhrvVec3, uScale, vScale float64) {
	n := b.Sub(a).Cross(c.Sub(a))
	if n.Len() <= mhrvEps {
		n = c.Sub(a).Cross(d.Sub(a))
	}
	nn := n.Norm()
	ia := m.AddVertex(a, nn, 0, 0)
	ib := m.AddVertex(b, nn, uScale, 0)
	ic := m.AddVertex(c, nn, uScale, vScale)
	id := m.AddVertex(d, nn, 0, vScale)
	m.indices = append(m.indices, ia, ib, ic, ia, ic, id)
}

// addBox appends an axis-aligned box with outward normals and metric planar UVs.
func (m *mhrvSubmesh) AddBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= mhrvEps || sy <= mhrvEps || sz <= mhrvEps {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz

	// +Z front
	m.AddFlatQuad(mhrvVec3{x0, y0, z1}, mhrvVec3{x1, y0, z1}, mhrvVec3{x1, y1, z1}, mhrvVec3{x0, y1, z1}, sx, sy)
	// -Z back
	m.AddFlatQuad(mhrvVec3{x1, y0, z0}, mhrvVec3{x0, y0, z0}, mhrvVec3{x0, y1, z0}, mhrvVec3{x1, y1, z0}, sx, sy)
	// +X right
	m.AddFlatQuad(mhrvVec3{x1, y0, z1}, mhrvVec3{x1, y0, z0}, mhrvVec3{x1, y1, z0}, mhrvVec3{x1, y1, z1}, sz, sy)
	// -X left
	m.AddFlatQuad(mhrvVec3{x0, y0, z0}, mhrvVec3{x0, y0, z1}, mhrvVec3{x0, y1, z1}, mhrvVec3{x0, y1, z0}, sz, sy)
	// +Y top
	m.AddFlatQuad(mhrvVec3{x0, y1, z1}, mhrvVec3{x1, y1, z1}, mhrvVec3{x1, y1, z0}, mhrvVec3{x0, y1, z0}, sx, sz)
	// -Y bottom
	m.AddFlatQuad(mhrvVec3{x0, y0, z0}, mhrvVec3{x1, y0, z0}, mhrvVec3{x1, y0, z1}, mhrvVec3{x0, y0, z1}, sx, sz)
}

// addOrientedBox appends an arbitrarily oriented box with orthonormal basis (ax, ay, az) and full dimensions (sx, sy, sz).
func (m *mhrvSubmesh) AddOrientedBox(center, ax, ay, az mhrvVec3, sx, sy, sz float64) {
	if sx <= mhrvEps || sy <= mhrvEps || sz <= mhrvEps {
		return
	}
	ux := ax.Norm()
	uz := az.Norm()
	uy := uz.Cross(ux).Norm()
	if uy.Dot(ay) < 0 {
		uy = uy.Mul(-1)
	}
	uz = ux.Cross(uy).Norm()

	hx := ux.Mul(sx * 0.5)
	hy := uy.Mul(sy * 0.5)
	hz := uz.Mul(sz * 0.5)

	pt := func(ix, iy, iz float64) mhrvVec3 {
		return center.Add(hx.Mul(ix)).Add(hy.Mul(iy)).Add(hz.Mul(iz))
	}

	// +Z
	m.AddFlatQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), sx, sy)
	// -Z
	m.AddFlatQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), sx, sy)
	// +X
	m.AddFlatQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), sz, sy)
	// -X
	m.AddFlatQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), sz, sy)
	// +Y
	m.AddFlatQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), sx, sz)
	// -Y
	m.AddFlatQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), sx, sz)
}

// addPrism8 appends a 6-sided hexahedron defined by bottom quad (b0..b3 CCW looking from +Y) and top quad (t0..t3).
func (m *mhrvSubmesh) addPrism8(b0, b1, b2, b3, t0, t1, t2, t3 mhrvVec3) {
	// Bottom (-Y)
	m.AddFlatQuad(b0, b3, b2, b1, 1, 1)
	// Top (+Y)
	m.AddFlatQuad(t0, t1, t2, t3, 1, 1)
	// Four sides
	m.AddFlatQuad(b0, b1, t1, t0, 1, 1)
	m.AddFlatQuad(b1, t1, t2, b2, 1, 1)
	m.AddFlatQuad(b2, b3, t3, t2, 1, 1)
	m.AddFlatQuad(b3, t3, t0, b0, 1, 1)
}

// addCylinder appends a tapered cylinder between p0 and p1 with optional end caps.
func (m *mhrvSubmesh) AddCylinder(p0, p1 mhrvVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axis := p1.Sub(p0)
	length := axis.Len()
	if length <= mhrvEps || (r0 <= mhrvEps && r1 <= mhrvEps) {
		return
	}
	if segs < 3 {
		segs = 3
	}
	dir := axis.Mul(1.0 / length)
	ref := mhrvVec3{0, 1, 0}
	if math.Abs(dir.Dot(ref)) > 0.92 {
		ref = mhrvVec3{1, 0, 0}
	}
	uAxis := ref.Cross(dir).Norm()
	vAxis := dir.Cross(uAxis).Norm()

	slope := (r0 - r1) / length
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := uAxis.Mul(ca).Add(vAxis.Mul(sa))
		n := radDir.Add(dir.Mul(slope)).Norm()
		ring0[i] = m.AddVertex(p0.Add(radDir.Mul(r0)), n, u, 0)
		ring1[i] = m.AddVertex(p1.Add(radDir.Mul(r1)), n, u, length)
	}
	for i := 0; i < segs; i++ {
		m.indices = append(m.indices, ring0[i], ring0[i+1], ring1[i+1])
		m.indices = append(m.indices, ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > mhrvEps {
		n0 := dir.Mul(-1)
		cIdx := m.AddVertex(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := uAxis.Mul(ca).Add(vAxis.Mul(sa))
			capRing[i] = m.AddVertex(p0.Add(radDir.Mul(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, capRing[i+1], capRing[i])
		}
	}
	if cap1 && r1 > mhrvEps {
		n1 := dir
		cIdx := m.AddVertex(p1, n1, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := uAxis.Mul(ca).Add(vAxis.Mul(sa))
			capRing[i] = m.AddVertex(p1.Add(radDir.Mul(r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, capRing[i], capRing[i+1])
		}
	}
}

// addWheel appends a heavy agricultural/off-road lugged tire with rim dish, hub cap, and tread lugs.
func mhrvAddWheel(center mhrvVec3, radius, width float64, segs int, lugCount int, phase float64, tire, rim, steel *mhrvSubmesh) {
	halfW := width * 0.5
	pL := mhrvVec3{center.x - halfW, center.y, center.z}
	pR := mhrvVec3{center.x + halfW, center.y, center.z}
	// Main tire carcass.
	tire.AddCylinder(pL, pR, radius*0.95, radius*0.95, segs, true, true)
	// Slightly rounded shoulder tread band.
	tire.AddCylinder(
		mhrvVec3{center.x - halfW*0.84, center.y, center.z},
		mhrvVec3{center.x + halfW*0.84, center.y, center.z},
		radius, radius, segs, false, false,
	)

	// Deep agricultural chevron-style tread lugs.
	if lugCount < 8 {
		lugCount = 8
	}
	lugThick := radius * 0.09
	lugHeight := radius * 0.075
	for i := 0; i < lugCount; i++ {
		ang := phase + float64(i)/float64(lugCount)*2.0*math.Pi
		cy := math.Cos(ang)
		sz := math.Sin(ang)
		rad := mhrvVec3{0, cy, sz}
		tan := mhrvVec3{0, -sz, cy}
		cPos := center.Add(rad.Mul(radius + lugHeight*0.35))
		// Left and right alternating lugs for chevron look.
		sideShift := width * 0.21
		if i%2 == 1 {
			sideShift = -sideShift
		}
		lugCenter := mhrvVec3{cPos.x + sideShift, cPos.y, cPos.z}
		tire.AddOrientedBox(lugCenter, mhrvVec3{1, 0, 0}, rad, tan, width*0.44, lugHeight, lugThick)
	}

	// Painted steel wheel rim on both sides.
	rimR := radius * 0.56
	rim.AddCylinder(
		mhrvVec3{center.x - halfW*1.03, center.y, center.z},
		mhrvVec3{center.x + halfW*1.03, center.y, center.z},
		rimR, rimR, segs, true, true,
	)
	// Center axle hub & lug bolts.
	hubR := radius * 0.22
	steel.AddCylinder(
		mhrvVec3{center.x - halfW*1.09, center.y, center.z},
		mhrvVec3{center.x + halfW*1.09, center.y, center.z},
		hubR, hubR, mhrvMaxInt(8, segs/2), true, true,
	)
	boltRingR := radius * 0.36
	for b := 0; b < 6; b++ {
		a := float64(b) * math.Pi / 3.0
		by := center.y + math.Cos(a)*boltRingR
		bz := center.z + math.Sin(a)*boltRingR
		steel.AddCylinder(
			mhrvVec3{center.x - halfW*1.07, by, bz},
			mhrvVec3{center.x + halfW*1.07, by, bz},
			radius*0.035, radius*0.035, 6, true, true,
		)
	}
}

// addTrackPod appends a heavy crawler track unit with drive sprockets, road wheels, and grouser plates.
func mhrvAddTrackPod(center mhrvVec3, length, height, width float64, segs int, track, steel *mhrvSubmesh) {
	sprocketR := height * 0.48
	span := math.Max(length-height, height*0.5)
	halfSpan := span * 0.5
	halfW := width * 0.5

	// Front and rear rounded track ends.
	for _, zSign := range []float64{-1, 1} {
		zc := center.z + zSign*halfSpan
		track.AddCylinder(
			mhrvVec3{center.x - halfW, center.y, zc},
			mhrvVec3{center.x + halfW, center.y, zc},
			sprocketR, sprocketR, segs, true, true,
		)
		steel.AddCylinder(
			mhrvVec3{center.x - halfW*1.06, center.y, zc},
			mhrvVec3{center.x + halfW*1.06, center.y, zc},
			sprocketR*0.62, sprocketR*0.62, mhrvMaxInt(8, segs/2), true, true,
		)
	}

	// Main track belt box between sprockets.
	track.AddBox(center.x, center.y, center.z, width, sprocketR*2.0, span)
	// Inner steel frame beam.
	steel.AddBox(center.x, center.y, center.z, width*1.05, sprocketR*0.72, span*0.92)

	// Lower road wheels along bogie beam.
	roadWheels := 4
	for i := 0; i < roadWheels; i++ {
		t := -0.7 + 1.4*float64(i)/float64(roadWheels-1)
		wz := center.z + t*halfSpan
		wy := center.y - sprocketR*0.42
		steel.AddCylinder(
			mhrvVec3{center.x - halfW*1.07, wy, wz},
			mhrvVec3{center.x + halfW*1.07, wy, wz},
			sprocketR*0.36, sprocketR*0.36, mhrvMaxInt(8, segs/2), true, true,
		)
	}

	// Grouser cleats along top & bottom track runs.
	cleats := 9
	for i := 0; i < cleats; i++ {
		t := -0.92 + 1.84*float64(i)/float64(cleats-1)
		cz := center.z + t*halfSpan
		track.AddBox(center.x, center.y+sprocketR+0.025*height, cz, width*1.02, 0.05*height, span/float64(cleats)*0.34)
		track.AddBox(center.x, center.y-sprocketR-0.025*height, cz, width*1.02, 0.05*height, span/float64(cleats)*0.34)
	}
}

// ============================================================================
// Preset 1 & 2: Combine Harvester & Corn-Head Row Harvester
// ============================================================================

func mhrvBuildCombine(cfg mhrvNormalizedOpts, rng *mhrvRNG, mats *mhrvMats, isCorn bool) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	HW := cfg.headerWidth
	segs := cfg.segments

	// Wheel radii scaled to vehicle height.
	frontR := H * 0.255
	frontW := W * 0.24
	rearR := H * 0.175
	rearW := W * 0.17

	frontAxleZ := L * 0.19
	rearAxleZ := -L * 0.30
	trackHalfX := W*0.50 + frontW*0.18

	// Oversized front drive tires & smaller rear steer tires.
	phaseF := rng.Float64() * 0.4
	phaseR := rng.Float64() * 0.4
	for _, s := range []float64{-1, 1} {
		mhrvAddWheel(mhrvVec3{s * trackHalfX, frontR, frontAxleZ}, frontR, frontW, segs, 16, phaseF, mats.tire, mats.header, mats.steel)
		mhrvAddWheel(mhrvVec3{s * (trackHalfX * 0.88), rearR, rearAxleZ}, rearR, rearW, segs, 12, phaseR, mats.tire, mats.header, mats.steel)
	}

	// Front and rear axles + lower steel chassis rails.
	mats.steel.AddCylinder(mhrvVec3{-trackHalfX, frontR, frontAxleZ}, mhrvVec3{trackHalfX, frontR, frontAxleZ}, frontR*0.14, frontR*0.14, mhrvMaxInt(8, segs/2), true, true)
	mats.steel.AddCylinder(mhrvVec3{-trackHalfX * 0.88, rearR, rearAxleZ}, mhrvVec3{trackHalfX * 0.88, rearR, rearAxleZ}, rearR*0.14, rearR*0.14, mhrvMaxInt(8, segs/2), true, true)
	chassisY := frontR * 1.10
	mats.steel.AddBox(0, chassisY, -L*0.06, W*0.64, H*0.12, L*0.74)

	// Main painted combine body & side engine cowlings.
	bodyY0 := chassisY + H*0.04
	bodyH := H * 0.34
	bodyCenterY := bodyY0 + bodyH*0.5
	mats.paint.AddBox(0, bodyCenterY, -L*0.09, W*0.86, bodyH, L*0.68)

	// Accent stripe panels along both flanks.
	for _, s := range []float64{-1, 1} {
		mats.header.AddBox(s*(W*0.435), bodyCenterY+bodyH*0.06, -L*0.08, W*0.025, bodyH*0.24, L*0.62)
		// Rear engine radiator louvers.
		for k := 0; k < 4; k++ {
			lz := -L*0.24 - float64(k)*L*0.045
			mats.steel.AddBox(s*(W*0.436), bodyCenterY+bodyH*0.14, lz, W*0.02, bodyH*0.36, L*0.022)
		}
	}

	// Bulky upper grain hopper tank with flared trapezoidal bin extensions.
	hopperY0 := bodyY0 + bodyH
	hopperY1 := H * 0.94
	hopperW0 := W * 0.80
	hopperW1 := W * 0.92
	hopperZ0 := -L * 0.24
	hopperZ1 := L * 0.14
	mats.paint.addPrism8(
		mhrvVec3{-hopperW0 * 0.5, hopperY0, hopperZ0},
		mhrvVec3{hopperW0 * 0.5, hopperY0, hopperZ0},
		mhrvVec3{hopperW0 * 0.5, hopperY0, hopperZ1},
		mhrvVec3{-hopperW0 * 0.5, hopperY0, hopperZ1},
		mhrvVec3{-hopperW1 * 0.5, hopperY1, hopperZ0 + L*0.03},
		mhrvVec3{hopperW1 * 0.5, hopperY1, hopperZ0 + L*0.03},
		mhrvVec3{hopperW1 * 0.5, hopperY1, hopperZ1 - L*0.02},
		mhrvVec3{-hopperW1 * 0.5, hopperY1, hopperZ1 - L*0.02},
	)
	// Grain tank top rim & recessed grain cover.
	mats.steel.AddBox(0, hopperY1+H*0.018, (hopperZ0+hopperZ1)*0.5, hopperW1*0.92, H*0.03, (hopperZ1-hopperZ0)*0.82)
	mats.header.AddBox(0, hopperY1+H*0.038, (hopperZ0+hopperZ1)*0.5, hopperW1*0.76, H*0.022, (hopperZ1-hopperZ0)*0.68)

	// Rear engine deck, vertical exhaust stack, and straw chopper hood.
	rearDeckZ := -L * 0.34
	mats.paint.AddBox(0, hopperY0+H*0.08, rearDeckZ, W*0.78, H*0.16, L*0.20)
	// Sloped rear straw chopper hood & spreader fins.
	mats.paint.addPrism8(
		mhrvVec3{-W * 0.38, bodyY0 - H*0.04, -L * 0.48},
		mhrvVec3{W * 0.38, bodyY0 - H*0.04, -L * 0.48},
		mhrvVec3{W * 0.42, bodyY0, -L * 0.40},
		mhrvVec3{-W * 0.42, bodyY0, -L * 0.40},
		mhrvVec3{-W * 0.34, bodyY0 + bodyH*0.86, -L * 0.45},
		mhrvVec3{W * 0.34, bodyY0 + bodyH*0.86, -L * 0.45},
		mhrvVec3{W * 0.40, bodyY0 + bodyH*0.96, -L * 0.39},
		mhrvVec3{-W * 0.40, bodyY0 + bodyH*0.96, -L * 0.39},
	)
	for f := -2; f <= 2; f++ {
		mats.steel.AddBox(float64(f)*W*0.13, bodyY0-H*0.05, -L*0.47, W*0.03, H*0.09, L*0.08)
	}
	// Exhaust chimney stack on rear right.
	exBase := mhrvVec3{W * 0.28, hopperY0 + H*0.15, -L * 0.34}
	exTop := mhrvVec3{W * 0.28, H * 0.99, -L * 0.36}
	mats.steel.AddCylinder(exBase, exTop, W*0.032, W*0.026, mhrvMaxInt(8, segs/2), true, true)
	mats.steel.AddCylinder(exTop, exTop.Add(mhrvVec3{0.08 * W, 0.02 * H, -0.04 * L}), W*0.026, W*0.024, mhrvMaxInt(8, segs/2), false, true)

	// Elevated forward panoramic glass operator cab.
	cabY0 := bodyY0 + bodyH*0.58
	cabY1 := H * 0.96
	cabH := cabY1 - cabY0
	cabW := W * 0.54
	cabZ0 := L * 0.14
	cabZ1 := L * 0.36
	cabCenterZ := (cabZ0 + cabZ1) * 0.5

	// Cab floor platform & catwalk.
	mats.steel.AddBox(0, cabY0-H*0.02, cabCenterZ+L*0.02, W*0.78, H*0.045, (cabZ1-cabZ0)*1.18)
	// Sloped panoramic glass enclosure (wider/tilted forward at top).
	mats.glass.addPrism8(
		mhrvVec3{-cabW * 0.48, cabY0, cabZ0},
		mhrvVec3{cabW * 0.48, cabY0, cabZ0},
		mhrvVec3{cabW * 0.46, cabY0, cabZ1},
		mhrvVec3{-cabW * 0.46, cabY0, cabZ1},
		mhrvVec3{-cabW * 0.50, cabY1 - H*0.06, cabZ0 + L*0.01},
		mhrvVec3{cabW * 0.50, cabY1 - H*0.06, cabZ0 + L*0.01},
		mhrvVec3{cabW * 0.48, cabY1 - H*0.06, cabZ1 + L*0.04},
		mhrvVec3{-cabW * 0.48, cabY1 - H*0.06, cabZ1 + L*0.04},
	)
	// Cab corner pillars.
	for _, sx := range []float64{-1, 1} {
		mats.steel.AddCylinder(
			mhrvVec3{sx * cabW * 0.47, cabY0, cabZ1},
			mhrvVec3{sx * cabW * 0.49, cabY1 - H*0.06, cabZ1 + L*0.04},
			W*0.016, W*0.016, 6, true, true,
		)
		mats.steel.AddCylinder(
			mhrvVec3{sx * cabW * 0.49, cabY0, cabZ0},
			mhrvVec3{sx * cabW * 0.51, cabY1 - H*0.06, cabZ0 + L*0.01},
			W*0.018, W*0.018, 6, true, true,
		)
	}
	// Cab roof overhang cap.
	mats.paint.AddBox(0, cabY1-H*0.025, cabCenterZ+L*0.03, cabW*1.12, H*0.07, (cabZ1-cabZ0)*1.24)

	// Dual amber rotating beacons on cab roof + front cab work floodlight bar + rear taillights.
	for _, sx := range []float64{-1, 1} {
		bx := sx * cabW * 0.42
		mats.steel.AddCylinder(mhrvVec3{bx, cabY1 + H*0.01, cabZ1}, mhrvVec3{bx, cabY1 + H*0.035, cabZ1}, W*0.022, W*0.022, 8, true, true)
		mats.light.AddCylinder(mhrvVec3{bx, cabY1 + H*0.035, cabZ1}, mhrvVec3{bx, cabY1 + H*0.085, cabZ1}, W*0.026, W*0.022, 8, true, true)
		// Rear-view mirror arm.
		mats.steel.AddCylinder(
			mhrvVec3{sx * cabW * 0.52, cabY0 + cabH*0.62, cabZ1 + L*0.01},
			mhrvVec3{sx * (cabW*0.52 + W*0.14), cabY0 + cabH*0.66, cabZ1 + L*0.05},
			W*0.008, W*0.008, 6, true, true,
		)
		mats.steel.AddBox(sx*(cabW*0.52+W*0.14), cabY0+cabH*0.62, cabZ1+L*0.05, W*0.025, H*0.09, L*0.025)
		// Rear warning/tail lights.
		mats.light.AddBox(sx*W*0.30, bodyCenterY+bodyH*0.24, -L*0.44, W*0.07, H*0.04, L*0.02)
	}
	// Front roof floodlights (4 lamps).
	for i := 0; i < 4; i++ {
		fx := (-0.36 + 0.24*float64(i)) * cabW
		mats.light.AddBox(fx, cabY1-H*0.025, cabZ1+L*0.085, W*0.048, H*0.032, L*0.018)
	}

	// Side access ladder with handrails on -X side of cab.
	ladX := -W * 0.42
	ladZ := cabCenterZ + L*0.01
	ladBotY := frontR * 0.55
	ladTopY := cabY0 - H*0.01
	for _, dz := range []float64{-L * 0.035, L * 0.035} {
		mats.steel.AddCylinder(mhrvVec3{ladX, ladBotY, ladZ + dz}, mhrvVec3{ladX, ladTopY, ladZ + dz}, W*0.009, W*0.009, 6, true, true)
	}
	rungs := 6
	for r := 0; r < rungs; r++ {
		ry := ladBotY + (ladTopY-ladBotY)*float64(r+1)/float64(rungs+1)
		mats.steel.AddBox(ladX, ry, ladZ, W*0.022, H*0.012, L*0.072)
	}
	// Catwalk safety handrail.
	mats.steel.AddCylinder(
		mhrvVec3{ladX, cabY0 + cabH*0.32, cabZ0},
		mhrvVec3{ladX, cabY0 + cabH*0.32, cabZ1 + L*0.04},
		W*0.009, W*0.009, 6, true, true,
	)

	// Pivoted side unloading auger chute pipe on -X side (rotates outward by cfg.augerAngle).
	augerPivot := mhrvVec3{-W * 0.42, hopperY0 + H*0.18, -L * 0.02}
	mats.steel.AddCylinder(
		augerPivot.Add(mhrvVec3{0, -H * 0.08, 0}),
		augerPivot.Add(mhrvVec3{0, H * 0.08, 0}),
		W*0.075, W*0.075, mhrvMaxInt(8, segs/2), true, true,
	)
	augerLen := L * 0.56
	// At augerAngle = 0, pipe rests folded along -Z; positive angle swings outward to -X.
	augerDir := mhrvVec3{
		-math.Sin(cfg.augerRad),
		0.14,
		-math.Cos(cfg.augerRad),
	}.Norm()
	augerEnd := augerPivot.Add(augerDir.Mul(augerLen))
	mats.steel.AddCylinder(augerPivot, augerEnd, W*0.052, W*0.046, mhrvMaxInt(10, segs/2), true, true)
	// Downward discharge spout boot at tip.
	mats.header.AddCylinder(augerEnd, augerEnd.Add(mhrvVec3{0, -H * 0.11, 0}), W*0.052, W*0.062, mhrvMaxInt(8, segs/2), true, true)

	// Angled feederhouse throat connecting front chassis to header.
	fhStart := mhrvVec3{0, chassisY + H*0.16, L * 0.24}
	fhEnd := mhrvVec3{0, H * 0.19, L * 0.45}
	fhDir := fhEnd.Sub(fhStart).Norm()
	fhRight := mhrvVec3{1, 0, 0}
	fhUp := fhDir.Cross(fhRight).Norm()
	mats.steel.AddOrientedBox(fhStart.Add(fhEnd).Mul(0.5), fhRight, fhUp, fhDir, W*0.36, H*0.16, fhEnd.Sub(fhStart).Len())

	// Front header attachment: wide grain reel header OR pointed row-divider corn head.
	headerZ := L * 0.50
	headerBaseY := H * 0.11
	if !isCorn {
		mhrvAddGrainHeader(HW, H, L, headerBaseY, headerZ, cfg.reelRad, segs, mats)
	} else {
		mhrvAddCornHeader(HW, H, L, headerBaseY, headerZ, cfg.reelRad, segs, mats)
	}
}

func mhrvAddGrainHeader(HW, H, L, baseY, headerZ, reelRad float64, segs int, mats *mhrvMats) {
	depth := L * 0.16
	hH := H * 0.22

	// Header trough floor, rear backplate, and end divider plates.
	mats.header.AddBox(0, baseY+H*0.02, headerZ+depth*0.15, HW, H*0.04, depth)
	mats.header.AddBox(0, baseY+hH*0.52, headerZ-depth*0.32, HW, hH, depth*0.12)
	for _, s := range []float64{-1, 1} {
		// Side end-plates and pointed crop dividers.
		mats.header.AddBox(s*(HW*0.5), baseY+hH*0.50, headerZ+depth*0.20, HW*0.015, hH*0.95, depth*1.12)
		mats.steel.AddCylinder(
			mhrvVec3{s * (HW * 0.505), baseY + H*0.05, headerZ + depth*0.65},
			mhrvVec3{s * (HW * 0.505), baseY + H*0.03, headerZ + depth*1.32},
			H*0.045, H*0.006, 6, true, true,
		)
		// Hydraulic reel support arms.
		mats.steel.AddCylinder(
			mhrvVec3{s * (HW * 0.49), baseY + hH*0.92, headerZ - depth*0.20},
			mhrvVec3{s * (HW * 0.49), baseY + hH*1.45, headerZ + depth*0.62},
			H*0.022, H*0.018, 6, true, true,
		)
	}

	// Serrated steel sickle cutter bar along front edge.
	cutterZ := headerZ + depth*0.68
	mats.steel.AddBox(0, baseY+H*0.025, cutterZ, HW*0.99, H*0.024, depth*0.12)
	teeth := mhrvMaxInt(12, int(math.Round(HW*4.0)))
	if teeth > 48 {
		teeth = 48
	}
	toothStep := (HW * 0.96) / float64(teeth)
	for i := 0; i < teeth; i++ {
		tx := -HW*0.48 + (float64(i)+0.5)*toothStep
		mats.steel.AddBox(tx, baseY+H*0.025, cutterZ+depth*0.10, toothStep*0.48, H*0.014, depth*0.16)
	}

	// Internal horizontal auger drum inside header trough.
	mats.steel.AddCylinder(
		mhrvVec3{-HW * 0.485, baseY + hH*0.44, headerZ - depth*0.04},
		mhrvVec3{HW * 0.485, baseY + hH*0.44, headerZ - depth*0.04},
		hH*0.26, hH*0.26, mhrvMaxInt(10, segs/2), true, true,
	)

	// Spoked rotating pickup reel rotated by reelRad.
	reelY := baseY + hH*1.42
	reelZ := headerZ + depth*0.62
	reelR := hH * 0.72
	// Central reel axle tube.
	mats.steel.AddCylinder(
		mhrvVec3{-HW * 0.49, reelY, reelZ},
		mhrvVec3{HW * 0.49, reelY, reelZ},
		H*0.026, H*0.026, mhrvMaxInt(10, segs/2), true, true,
	)

	// 6 tine bats + radial spider spokes at ends & center.
	bats := 6
	spiderXs := []float64{-HW * 0.47, 0, HW * 0.47}
	for b := 0; b < bats; b++ {
		ang := reelRad + float64(b)*2.0*math.Pi/float64(bats)
		by := reelY + math.Cos(ang)*reelR
		bz := reelZ + math.Sin(ang)*reelR
		// Horizontal tine bar across full header width.
		mats.header.AddCylinder(
			mhrvVec3{-HW * 0.475, by, bz},
			mhrvVec3{HW * 0.475, by, bz},
			H*0.014, H*0.014, 6, true, true,
		)
		// Radial spokes connecting axle to each bat.
		for _, sx := range spiderXs {
			mats.header.AddCylinder(
				mhrvVec3{sx, reelY, reelZ},
				mhrvVec3{sx, by, bz},
				H*0.012, H*0.012, 6, true, true,
			)
		}
		// Pickup fingers hanging downward from each bat.
		fingers := mhrvMaxInt(8, int(math.Round(HW*2.2)))
		if fingers > 24 {
			fingers = 24
		}
		for f := 0; f < fingers; f++ {
			fx := -HW*0.45 + HW*0.90*float64(f)/float64(fingers-1)
			mats.steel.AddCylinder(
				mhrvVec3{fx, by, bz},
				mhrvVec3{fx, by - H*0.065, bz + H*0.012},
				H*0.005, H*0.003, 4, false, true,
			)
		}
	}
}

func mhrvAddCornHeader(HW, H, L, baseY, headerZ, reelRad float64, segs int, mats *mhrvMats) {
	depth := L * 0.14
	hH := H * 0.24

	// Heavy rear header frame, backplate, and cross-auger.
	mats.steel.AddBox(0, baseY+H*0.03, headerZ, HW, H*0.05, depth)
	mats.header.AddBox(0, baseY+hH*0.54, headerZ-depth*0.36, HW, hH, depth*0.14)
	mats.steel.AddCylinder(
		mhrvVec3{-HW * 0.485, baseY + hH*0.46, headerZ - depth*0.04},
		mhrvVec3{HW * 0.485, baseY + hH*0.46, headerZ - depth*0.04},
		hH*0.26, hH*0.26, mhrvMaxInt(10, segs/2), true, true,
	)

	// Row-divider snouts spaced evenly across headerWidth.
	rows := mhrvMaxInt(4, int(math.Round(HW/0.85)))
	if rows > 12 {
		rows = 12
	}
	snouts := rows + 1
	snoutLen := L * 0.24
	snoutBaseW := math.Min(HW/float64(rows)*0.48, 0.38)
	for i := 0; i < snouts; i++ {
		sx := -HW*0.5 + HW*float64(i)/float64(snouts-1)
		// Tapered pointed row-divider snout (prism narrowing to a sharp tip forward).
		z0 := headerZ + depth*0.40
		z1 := z0 + snoutLen
		y0 := baseY + H*0.015
		y1 := baseY + hH*0.72
		tipY := baseY + H*0.055
		hw0 := snoutBaseW * 0.5
		hw1 := snoutBaseW * 0.08
		mats.header.addPrism8(
			mhrvVec3{sx - hw0, y0, z0},
			mhrvVec3{sx + hw0, y0, z0},
			mhrvVec3{sx + hw1, tipY - H*0.015, z1},
			mhrvVec3{sx - hw1, tipY - H*0.015, z1},
			mhrvVec3{sx - hw0*0.65, y1, z0},
			mhrvVec3{sx + hw0*0.65, y1, z0},
			mhrvVec3{sx + hw1*0.6, tipY + H*0.015, z1},
			mhrvVec3{sx - hw1*0.6, tipY + H*0.015, z1},
		)
		// Steel wear tip at nose of each snout.
		mats.steel.AddCylinder(
			mhrvVec3{sx, tipY, z1 - snoutLen*0.04},
			mhrvVec3{sx, tipY - H*0.01, z1 + snoutLen*0.14},
			hw1*1.15, hw1*0.25, 6, true, true,
		)
	}

	// Stalk-roll gathering drums between snouts (rotated by reelRad).
	for i := 0; i < rows; i++ {
		rx := -HW*0.5 + HW*(float64(i)+0.5)/float64(rows)
		z0 := headerZ + depth*0.35
		z1 := z0 + snoutLen*0.75
		ry := baseY + H*0.05
		mats.steel.AddCylinder(
			mhrvVec3{rx, ry, z0},
			mhrvVec3{rx, ry, z1},
			H*0.026, H*0.022, 8, true, true,
		)
		// Rotating lug bar on each stalk roll reflecting reelAngle.
		ca, sa := math.Cos(reelRad), math.Sin(reelRad)
		mats.steel.AddBox(rx+ca*H*0.028, ry+sa*H*0.028, (z0+z1)*0.5, H*0.014, H*0.014, (z1-z0)*0.82)
	}
}

// ============================================================================
// Preset 3: Articulated 6-Wheel Timber Forestry Harvester
// ============================================================================

func mhrvBuildForestry(cfg mhrvNormalizedOpts, rng *mhrvRNG, mats *mhrvMats) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	segs := cfg.segments

	wheelR := H * 0.21
	wheelW := W * 0.23
	trackHalfX := W*0.48 + wheelW*0.16

	// 6 heavy forestry tires: front bogie tandem pair (4 wheels) + rear drive pair (2 wheels).
	frontBogieZ1 := L * 0.28
	frontBogieZ2 := L * 0.08
	rearAxleZ := -L * 0.30
	ph := rng.Float64() * 0.5
	for _, s := range []float64{-1, 1} {
		mhrvAddWheel(mhrvVec3{s * trackHalfX, wheelR, frontBogieZ1}, wheelR, wheelW, segs, 14, ph, mats.tire, mats.paint, mats.steel)
		mhrvAddWheel(mhrvVec3{s * trackHalfX, wheelR, frontBogieZ2}, wheelR, wheelW, segs, 14, ph+0.2, mats.tire, mats.paint, mats.steel)
		mhrvAddWheel(mhrvVec3{s * trackHalfX, wheelR, rearAxleZ}, wheelR*1.04, wheelW*1.05, segs, 14, ph+0.4, mats.tire, mats.paint, mats.steel)
		// Heavy steel bogie balance beam connecting front tandem wheels.
		mats.steel.AddBox(s*(trackHalfX*0.82), wheelR*1.02, (frontBogieZ1+frontBogieZ2)*0.5, W*0.10, H*0.08, (frontBogieZ1-frontBogieZ2)*1.08)
	}

	// Front and rear articulated steel chassis frames joined at central oscillation pivot.
	chassisY := wheelR * 1.18
	mats.steel.AddBox(0, chassisY, L*0.18, W*0.64, H*0.13, L*0.42)
	mats.steel.AddBox(0, chassisY, -L*0.26, W*0.64, H*0.13, L*0.36)
	// Central articulation joint + twin steering hydraulic rams.
	mats.steel.AddCylinder(mhrvVec3{0, chassisY - H*0.08, -L * 0.055}, mhrvVec3{0, chassisY + H*0.10, -L * 0.055}, W*0.085, W*0.085, mhrvMaxInt(8, segs/2), true, true)
	for _, s := range []float64{-1, 1} {
		mats.steel.AddCylinder(
			mhrvVec3{s * W * 0.24, chassisY + H*0.02, L * 0.02},
			mhrvVec3{s * W * 0.24, chassisY + H*0.02, -L * 0.13},
			W*0.025, W*0.022, 8, true, true,
		)
	}

	// Rear diesel engine bay hood with angled top, side grilles, exhaust stack, and counterweight.
	engY0 := chassisY + H*0.06
	engH := H * 0.34
	mats.paint.AddBox(0, engY0+engH*0.5, -L*0.27, W*0.76, engH, L*0.34)
	mats.header.AddBox(0, engY0+engH*0.44, -L*0.445, W*0.74, engH*0.65, L*0.03)
	for _, s := range []float64{-1, 1} {
		for k := 0; k < 3; k++ {
			mats.steel.AddBox(s*W*0.385, engY0+engH*0.58, -L*0.18-float64(k)*L*0.06, W*0.02, engH*0.40, L*0.035)
		}
		mats.light.AddBox(s*W*0.26, engY0+engH*0.72, -L*0.455, W*0.06, H*0.035, L*0.02)
	}
	mats.steel.AddCylinder(
		mhrvVec3{-W * 0.26, engY0 + engH, -L * 0.30},
		mhrvVec3{-W * 0.26, H * 0.96, -L * 0.32},
		W*0.032, W*0.026, mhrvMaxInt(8, segs/2), true, true,
	)

	// Elevated armored forestry cab with panoramic glass & ROPS protective bars.
	cabBaseY := chassisY + H*0.14
	cabTopY := H * 0.94
	cabW := W * 0.56
	cabZ0 := L * 0.00
	cabZ1 := L * 0.24
	// Slewing ring pedestal under cab.
	mats.header.AddCylinder(
		mhrvVec3{0, chassisY + H*0.05, (cabZ0 + cabZ1) * 0.5},
		mhrvVec3{0, cabBaseY, (cabZ0 + cabZ1) * 0.5},
		W*0.26, W*0.26, mhrvMaxInt(10, segs/2), true, true,
	)
	mats.paint.AddBox(0, cabBaseY+H*0.06, (cabZ0+cabZ1)*0.5, cabW*1.04, H*0.12, cabZ1-cabZ0)
	mats.glass.addPrism8(
		mhrvVec3{-cabW * 0.46, cabBaseY + H*0.12, cabZ0 + L*0.01},
		mhrvVec3{cabW * 0.46, cabBaseY + H*0.12, cabZ0 + L*0.01},
		mhrvVec3{cabW * 0.44, cabBaseY + H*0.12, cabZ1},
		mhrvVec3{-cabW * 0.44, cabBaseY + H*0.12, cabZ1},
		mhrvVec3{-cabW * 0.48, cabTopY - H*0.05, cabZ0 + L*0.02},
		mhrvVec3{cabW * 0.48, cabTopY - H*0.05, cabZ0 + L*0.02},
		mhrvVec3{cabW * 0.46, cabTopY - H*0.05, cabZ1 + L*0.03},
		mhrvVec3{-cabW * 0.46, cabTopY - H*0.05, cabZ1 + L*0.03},
	)
	mats.paint.AddBox(0, cabTopY-H*0.02, (cabZ0+cabZ1)*0.5+L*0.02, cabW*1.10, H*0.065, (cabZ1-cabZ0)*1.16)
	// Protective ROPS windshield guard bars.
	for i := -2; i <= 2; i++ {
		bx := float64(i) * cabW * 0.18
		mats.steel.AddCylinder(
			mhrvVec3{bx, cabBaseY + H*0.12, cabZ1 + L*0.008},
			mhrvVec3{bx, cabTopY - H*0.05, cabZ1 + L*0.038},
			W*0.009, W*0.009, 6, true, true,
		)
	}
	// Cab roof work floodlights & amber warning beacon.
	for i := 0; i < 4; i++ {
		fx := (-0.36 + 0.24*float64(i)) * cabW
		mats.light.AddBox(fx, cabTopY-H*0.015, cabZ1+L*0.07, W*0.045, H*0.03, L*0.018)
	}
	mats.light.AddCylinder(
		mhrvVec3{0, cabTopY + H*0.015, cabZ0 + L*0.04},
		mhrvVec3{0, cabTopY + H*0.065, cabZ0 + L*0.04},
		W*0.026, W*0.022, 8, true, true,
	)

	// Articulated hydraulic crane boom mounted on front deck, swung by cfg.augerAngle.
	boomSpan := math.Max(cfg.headerWidth, L*0.55)
	turret := mhrvVec3{0, chassisY + H*0.10, L * 0.34}
	mats.header.AddCylinder(
		turret.Add(mhrvVec3{0, -H * 0.04, 0}),
		turret.Add(mhrvVec3{0, H * 0.14, 0}),
		W*0.14, W*0.12, mhrvMaxInt(10, segs/2), true, true,
	)
	yawSin, yawCos := math.Sin(cfg.augerRad), math.Cos(cfg.augerRad)
	fwd := mhrvVec3{yawSin, 0, yawCos}
	right := mhrvVec3{yawCos, 0, -yawSin}

	// Main lift boom rising up & forward.
	p0 := turret.Add(mhrvVec3{0, H * 0.12, 0})
	p1 := p0.Add(fwd.Mul(boomSpan * 0.42)).Add(mhrvVec3{0, H * 0.48, 0})
	b1Dir := p1.Sub(p0).Norm()
	b1Up := b1Dir.Cross(right).Norm()
	mats.paint.AddOrientedBox(p0.Add(p1).Mul(0.5), right, b1Up, b1Dir, W*0.12, H*0.10, p1.Sub(p0).Len())
	// Main lift hydraulic cylinder.
	cylA := turret.Add(fwd.Mul(W * 0.14)).Add(mhrvVec3{0, H * 0.04, 0})
	cylB := p0.Add(p1.Sub(p0).Mul(0.55)).Add(mhrvVec3{0, -H * 0.06, 0})
	mats.steel.AddCylinder(cylA, cylB, W*0.032, W*0.024, 8, true, true)

	// Stick / jib arm descending forward to felling head.
	p2 := p1.Add(fwd.Mul(boomSpan * 0.42)).Add(mhrvVec3{0, -H * 0.30, 0})
	b2Dir := p2.Sub(p1).Norm()
	b2Up := b2Dir.Cross(right).Norm()
	mats.paint.AddOrientedBox(p1.Add(p2).Mul(0.5), right, b2Up, b2Dir, W*0.095, H*0.08, p2.Sub(p1).Len())
	// Stick hydraulic cylinder.
	mats.steel.AddCylinder(
		p0.Add(p1.Sub(p0).Mul(0.55)).Add(mhrvVec3{0, H * 0.07, 0}),
		p1.Add(p2.Sub(p1).Mul(0.32)).Add(mhrvVec3{0, H * 0.06, 0}),
		W*0.026, W*0.020, 8, true, true,
	)

	// Suspended chainsaw-grapple felling head rotated by cfg.reelRad.
	headCenter := p2.Add(mhrvVec3{0, -H * 0.18, 0})
	mats.steel.AddCylinder(p2, headCenter.Add(mhrvVec3{0, H * 0.10, 0}), W*0.035, W*0.035, 8, true, true)
	hSin, hCos := math.Sin(cfg.augerRad+cfg.reelRad), math.Cos(cfg.augerRad+cfg.reelRad)
	hFwd := mhrvVec3{hSin, 0, hCos}
	hRight := mhrvVec3{hCos, 0, -hSin}
	hUp := mhrvVec3{0, 1, 0}

	// Felling head frame body.
	mats.header.AddOrientedBox(headCenter, hRight, hUp, hFwd, W*0.24, H*0.24, W*0.18)
	// Twin spiked feed rollers.
	for _, s := range []float64{-1, 1} {
		rc := headCenter.Add(hRight.Mul(s * W * 0.12)).Add(hFwd.Mul(W * 0.12))
		mats.steel.AddCylinder(rc.Add(mhrvVec3{0, -H * 0.09, 0}), rc.Add(mhrvVec3{0, H * 0.09, 0}), W*0.055, W*0.055, 8, true, true)
		// Upper & lower curved delimbing grapple arms.
		for _, dy := range []float64{-H * 0.07, H * 0.07} {
			armStart := headCenter.Add(hRight.Mul(s * W * 0.11)).Add(mhrvVec3{0, dy, 0})
			armMid := armStart.Add(hRight.Mul(s * W * 0.09)).Add(hFwd.Mul(W * 0.16))
			armTip := armMid.Add(hRight.Mul(-s * W * 0.11)).Add(hFwd.Mul(W * 0.10))
			mats.paint.AddCylinder(armStart, armMid, W*0.022, W*0.018, 6, true, true)
			mats.paint.AddCylinder(armMid, armTip, W*0.018, W*0.012, 6, true, true)
		}
	}
	// Bottom chainsaw guide bar protruding forward.
	sawCenter := headCenter.Add(mhrvVec3{0, -H * 0.11, 0}).Add(hFwd.Mul(W * 0.22))
	mats.steel.AddOrientedBox(sawCenter, hRight, hUp, hFwd, W*0.06, H*0.016, W*0.28)
}

// ============================================================================
// Preset 4: Dune-Style Desert Spice Crawler Harvester
// ============================================================================

func mhrvBuildSpice(cfg mhrvNormalizedOpts, rng *mhrvRNG, mats *mhrvMats) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	HW := cfg.headerWidth
	segs := cfg.segments

	// Four colossal crawler track pods (front/rear, left/right).
	podL := L * 0.34
	podH := H * 0.24
	podW := W * 0.22
	podY := podH * 0.52
	podX := W*0.50 + podW*0.18
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mhrvAddTrackPod(mhrvVec3{sx * podX, podY, sz * L * 0.24}, podL, podH, podW, segs, mats.tire, mats.steel)
			// Heavy armored track fender skirts.
			mats.header.AddBox(sx*podX, podY+podH*0.58, sz*L*0.24, podW*1.08, H*0.06, podL*1.04)
		}
	}

	// Massive lower armored hull & faceted upper industrial superstructure.
	hullY0 := podH * 0.65
	hullY1 := H * 0.62
	mats.paint.addPrism8(
		mhrvVec3{-W * 0.54, hullY0, -L * 0.44},
		mhrvVec3{W * 0.54, hullY0, -L * 0.44},
		mhrvVec3{W * 0.56, hullY0, L * 0.40},
		mhrvVec3{-W * 0.56, hullY0, L * 0.40},
		mhrvVec3{-W * 0.46, hullY1, -L * 0.40},
		mhrvVec3{W * 0.46, hullY1, -L * 0.40},
		mhrvVec3{W * 0.48, hullY1, L * 0.36},
		mhrvVec3{-W * 0.48, hullY1, L * 0.36},
	)

	// Side armored armor ribs & industrial storage pods.
	ribCount := 5
	for _, sx := range []float64{-1, 1} {
		for i := 0; i < ribCount; i++ {
			rz := -L*0.32 + L*0.60*float64(i)/float64(ribCount-1)
			mats.header.AddBox(sx*W*0.50, (hullY0+hullY1)*0.52, rz, W*0.08, (hullY1-hullY0)*0.72, L*0.05)
		}
		// Large cylindrical spice-sifter drums along mid-hull flanks.
		mats.steel.AddCylinder(
			mhrvVec3{sx * W * 0.52, hullY0 + (hullY1-hullY0)*0.35, -L * 0.22},
			mhrvVec3{sx * W * 0.52, hullY0 + (hullY1-hullY0)*0.35, L * 0.16},
			H*0.085, H*0.085, mhrvMaxInt(10, segs/2), true, true,
		)
	}

	// Flat upper carryall docking bay roof deck with guide rails & glowing corner beacons.
	deckY := H * 0.80
	mats.paint.AddBox(0, (hullY1+deckY)*0.5, -L*0.06, W*0.80, deckY-hullY1, L*0.64)
	mats.header.AddBox(0, deckY+H*0.015, -L*0.06, W*0.74, H*0.03, L*0.56)
	for _, sx := range []float64{-1, 1} {
		mats.steel.AddBox(sx*W*0.36, deckY+H*0.045, -L*0.06, W*0.035, H*0.04, L*0.52)
		for _, sz := range []float64{-1, 1} {
			mats.light.AddBox(sx*W*0.33, deckY+H*0.055, -L*0.06+sz*L*0.24, W*0.045, H*0.035, L*0.035)
		}
	}

	// Forward elevated bridge/command tower with slit viewport glass & sensor mast.
	brY0 := deckY
	brY1 := H * 0.96
	brZ := L * 0.26
	mats.paint.AddBox(0, (brY0+brY1)*0.5, brZ, W*0.52, brY1-brY0, L*0.18)
	mats.glass.AddBox(0, brY0+(brY1-brY0)*0.58, brZ+L*0.092, W*0.42, (brY1-brY0)*0.28, L*0.018)
	for _, sx := range []float64{-1, 1} {
		mats.glass.AddBox(sx*W*0.262, brY0+(brY1-brY0)*0.58, brZ+L*0.02, W*0.015, (brY1-brY0)*0.28, L*0.11)
		mats.light.AddBox(sx*W*0.20, brY1-H*0.02, brZ+L*0.095, W*0.05, H*0.028, L*0.016)
	}
	// Comm spire mast on bridge roof.
	mats.steel.AddCylinder(
		mhrvVec3{W * 0.16, brY1, brZ - L*0.02},
		mhrvVec3{W * 0.16, H * 1.00, brZ - L*0.02},
		W*0.014, W*0.006, 6, true, true,
	)

	// Row of tall industrial exhaust chimneys along rear spine.
	chimneys := 4
	for i := 0; i < chimneys; i++ {
		cx := -W*0.24 + W*0.48*float64(i)/float64(chimneys-1)
		cz := -L*0.36 + (rng.Float64()-0.5)*L*0.015
		cTop := H * (0.94 + 0.04*float64(i%2))
		mats.steel.AddCylinder(mhrvVec3{cx, deckY, cz}, mhrvVec3{cx, cTop, cz}, W*0.036, W*0.030, mhrvMaxInt(8, segs/2), true, true)
		mats.header.AddCylinder(mhrvVec3{cx, cTop - H*0.03, cz}, mhrvVec3{cx, cTop, cz}, W*0.044, W*0.040, mhrvMaxInt(8, segs/2), true, true)
	}

	// Side spice-discharge / vent boom pivoted by cfg.augerAngle.
	boomPivot := mhrvVec3{-W * 0.42, hullY1 + H*0.05, -L * 0.12}
	boomDir := mhrvVec3{-math.Sin(cfg.augerRad), 0.18, -math.Cos(cfg.augerRad)}.Norm()
	boomEnd := boomPivot.Add(boomDir.Mul(L * 0.42))
	mats.steel.AddCylinder(boomPivot, boomEnd, W*0.055, W*0.042, mhrvMaxInt(8, segs/2), true, true)
	mats.light.AddCylinder(boomEnd.Add(mhrvVec3{0, -H * 0.03, 0}), boomEnd, W*0.046, W*0.046, 8, true, true)

	// Wide front desert intake scoop (width = HW) with baffle teeth & internal rotating suction drum.
	scoopW := math.Max(HW, W*1.15)
	scoopZ0 := L * 0.38
	scoopZ1 := L * 0.56
	scoopY0 := H * 0.05
	scoopY1 := hullY0 + H*0.24
	// Left & right armored scoop cheeks.
	for _, s := range []float64{-1, 1} {
		mats.header.AddBox(s*scoopW*0.48, (scoopY0+scoopY1)*0.5, (scoopZ0+scoopZ1)*0.5, scoopW*0.04, scoopY1-scoopY0, scoopZ1-scoopZ0)
	}
	// Sloped top cowling over intake maw.
	mats.paint.addPrism8(
		mhrvVec3{-scoopW * 0.48, scoopY1 - H*0.06, scoopZ0},
		mhrvVec3{scoopW * 0.48, scoopY1 - H*0.06, scoopZ0},
		mhrvVec3{scoopW * 0.48, scoopY0 + H*0.14, scoopZ1},
		mhrvVec3{-scoopW * 0.48, scoopY0 + H*0.14, scoopZ1},
		mhrvVec3{-scoopW * 0.44, scoopY1 + H*0.04, scoopZ0},
		mhrvVec3{scoopW * 0.44, scoopY1 + H*0.04, scoopZ0},
		mhrvVec3{scoopW * 0.46, scoopY0 + H*0.20, scoopZ1},
		mhrvVec3{-scoopW * 0.46, scoopY0 + H*0.20, scoopZ1},
	)
	// Lower grader lip & steel intake baffles.
	mats.steel.AddBox(0, scoopY0+H*0.02, (scoopZ0+scoopZ1)*0.5, scoopW*0.94, H*0.035, scoopZ1-scoopZ0)
	baffles := mhrvMaxInt(5, int(math.Round(scoopW*1.1)))
	if baffles > 14 {
		baffles = 14
	}
	for i := 0; i < baffles; i++ {
		bx := -scoopW*0.42 + scoopW*0.84*float64(i)/float64(baffles-1)
		mats.steel.AddBox(bx, scoopY0+H*0.08, scoopZ1-L*0.02, scoopW*0.015, H*0.12, L*0.08)
	}
	// Internal rotating spice intake drum (rotated by cfg.reelRad).
	drumY := scoopY0 + H*0.10
	drumZ := (scoopZ0 + scoopZ1) * 0.5
	drumR := H * 0.068
	mats.steel.AddCylinder(mhrvVec3{-scoopW * 0.45, drumY, drumZ}, mhrvVec3{scoopW * 0.45, drumY, drumZ}, drumR, drumR, mhrvMaxInt(10, segs/2), true, true)
	for b := 0; b < 6; b++ {
		ang := cfg.reelRad + float64(b)*math.Pi/3.0
		by := drumY + math.Cos(ang)*(drumR+H*0.015)
		bz := drumZ + math.Sin(ang)*(drumR+H*0.015)
		mats.header.AddBox(0, by, bz, scoopW*0.88, H*0.022, H*0.022)
	}
}

// ============================================================================
// Preset 5: Sci-Fi Planetary Mineral Harvester
// ============================================================================

func mhrvBuildSciFi(cfg mhrvNormalizedOpts, rng *mhrvRNG, mats *mhrvMats) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	HW := cfg.headerWidth
	segs := cfg.segments

	// 6 heavy armored planetary wheels (3 per side) + under-belly hover-assist thruster rings.
	wheelR := H * 0.21
	wheelW := W * 0.22
	trackHalfX := W*0.48 + wheelW*0.18
	wheelZs := []float64{L * 0.24, -L * 0.02, -L * 0.28}
	ph := rng.Float64() * 0.4
	for _, s := range []float64{-1, 1} {
		for idx, wz := range wheelZs {
			mhrvAddWheel(mhrvVec3{s * trackHalfX, wheelR, wz}, wheelR, wheelW, segs, 12, ph+float64(idx)*0.3, mats.tire, mats.header, mats.steel)
			// Armored wheel-arch cowling.
			mats.paint.AddBox(s*trackHalfX, wheelR*2.08, wz, wheelW*1.10, H*0.06, wheelR*1.65)
		}
		// Glowing under-chassis hover-assist stabilizer thrusters.
		for _, tz := range []float64{L * 0.12, -L * 0.16} {
			mats.steel.AddCylinder(
				mhrvVec3{s * W * 0.26, wheelR * 0.88, tz},
				mhrvVec3{s * W * 0.26, wheelR * 0.62, tz},
				W*0.11, W*0.09, mhrvMaxInt(10, segs/2), true, true,
			)
			mats.light.AddCylinder(
				mhrvVec3{s * W * 0.26, wheelR * 0.62, tz},
				mhrvVec3{s * W * 0.26, wheelR * 0.56, tz},
				W*0.075, W*0.065, mhrvMaxInt(10, segs/2), true, true,
			)
		}
	}

	// Angular beveled armored main hull.
	hullY0 := wheelR * 0.92
	hullY1 := H * 0.68
	mats.paint.addPrism8(
		mhrvVec3{-W * 0.48, hullY0, -L * 0.42},
		mhrvVec3{W * 0.48, hullY0, -L * 0.42},
		mhrvVec3{W * 0.46, hullY0, L * 0.34},
		mhrvVec3{-W * 0.46, hullY0, L * 0.34},
		mhrvVec3{-W * 0.42, hullY1, -L * 0.38},
		mhrvVec3{W * 0.42, hullY1, -L * 0.38},
		mhrvVec3{W * 0.38, hullY1, L * 0.28},
		mhrvVec3{-W * 0.38, hullY1, L * 0.28},
	)
	// Top armored dorsal spine & rear reactor housing.
	mats.header.AddBox(0, hullY1+H*0.08, -L*0.14, W*0.58, H*0.16, L*0.44)
	mats.steel.AddBox(0, hullY1+H*0.04, -L*0.40, W*0.64, H*0.24, L*0.10)

	// Glowing cylindrical mineral cargo cells along both flanks.
	for _, s := range []float64{-1, 1} {
		for k := 0; k < 3; k++ {
			cz := -L*0.24 + float64(k)*L*0.15
			cy := hullY0 + (hullY1-hullY0)*0.62
			// Protective steel cage end-caps.
			mats.steel.AddCylinder(
				mhrvVec3{s * W * 0.44, cy - H*0.10, cz},
				mhrvVec3{s * W * 0.44, cy + H*0.10, cz},
				W*0.085, W*0.085, mhrvMaxInt(10, segs/2), true, true,
			)
			// Glowing energy/ore core cell.
			mats.light.AddCylinder(
				mhrvVec3{s * W * 0.45, cy - H*0.075, cz},
				mhrvVec3{s * W * 0.45, cy + H*0.075, cz},
				W*0.068, W*0.068, mhrvMaxInt(10, segs/2), true, true,
			)
		}
		// Rear reactor glow vents.
		mats.light.AddBox(s*W*0.20, hullY1+H*0.04, -L*0.455, W*0.12, H*0.10, L*0.02)
	}

	// Forward armored cockpit canopy with faceted tinted visor glass.
	cabY0 := hullY1 - H*0.04
	cabY1 := H * 0.94
	mats.paint.AddBox(0, (cabY0+cabY1)*0.5, L*0.16, W*0.56, cabY1-cabY0, L*0.24)
	mats.glass.addPrism8(
		mhrvVec3{-W * 0.26, cabY0 + H*0.04, L * 0.24},
		mhrvVec3{W * 0.26, cabY0 + H*0.04, L * 0.24},
		mhrvVec3{W * 0.22, cabY0 + H*0.06, L * 0.38},
		mhrvVec3{-W * 0.22, cabY0 + H*0.06, L * 0.38},
		mhrvVec3{-W * 0.24, cabY1 - H*0.04, L * 0.22},
		mhrvVec3{W * 0.24, cabY1 - H*0.04, L * 0.22},
		mhrvVec3{W * 0.20, cabY1 - H*0.06, L * 0.33},
		mhrvVec3{-W * 0.20, cabY1 - H*0.06, L * 0.33},
	)
	// Front roof LED floodlight bar & sensor antenna.
	mats.light.AddBox(0, cabY1-H*0.015, L*0.30, W*0.42, H*0.028, L*0.022)
	mats.steel.AddCylinder(mhrvVec3{W * 0.22, cabY1, L * 0.12}, mhrvVec3{W * 0.22, H * 1.00, L * 0.10}, W*0.012, W*0.005, 6, true, true)

	// Dorsal articulated ore-transfer boom pivoted by cfg.augerAngle.
	boomPivot := mhrvVec3{0, hullY1 + H*0.16, -L * 0.16}
	mats.steel.AddCylinder(boomPivot.Add(mhrvVec3{0, -H * 0.04, 0}), boomPivot.Add(mhrvVec3{0, H * 0.08, 0}), W*0.10, W*0.09, mhrvMaxInt(10, segs/2), true, true)
	boomDir := mhrvVec3{-math.Sin(cfg.augerRad), 0.22, -math.Cos(cfg.augerRad)}.Norm()
	boomEnd := boomPivot.Add(boomDir.Mul(L * 0.44))
	mats.steel.AddCylinder(boomPivot, boomEnd, W*0.048, W*0.036, mhrvMaxInt(8, segs/2), true, true)
	// Glowing conduit rings along transfer boom.
	for _, frac := range []float64{0.35, 0.70, 0.96} {
		p := boomPivot.Add(boomDir.Mul(L * 0.44 * frac))
		mats.light.AddCylinder(p.Sub(boomDir.Mul(L*0.015)), p.Add(boomDir.Mul(L*0.015)), W*0.056, W*0.056, 8, true, true)
	}

	// Wide front rotating laser/drill intake drum (width = HW, rotated by cfg.reelRad).
	drumW := math.Max(HW, W*1.10)
	drumZ := L * 0.52
	drumY := H * 0.20
	drumR := H * 0.135

	// Twin hydraulic support arms & laser emitter pods flanking the drill drum.
	for _, s := range []float64{-1, 1} {
		armStart := mhrvVec3{s * W * 0.36, hullY0 + H*0.14, L * 0.32}
		armEnd := mhrvVec3{s * (drumW * 0.50), drumY, drumZ}
		mats.header.AddCylinder(armStart, armEnd, W*0.048, W*0.042, 8, true, true)
		// Armored end shield & glowing mining laser emitter.
		mats.paint.AddBox(s*(drumW*0.51), drumY+H*0.02, drumZ, drumW*0.03, drumR*2.1, drumR*2.2)
		mats.light.AddCylinder(
			mhrvVec3{s * (drumW * 0.48), drumY + drumR*1.15, drumZ - L*0.04},
			mhrvVec3{s * (drumW * 0.48), drumY + drumR*1.15, drumZ + L*0.06},
			H*0.024, H*0.018, 8, true, true,
		)
	}

	// Rotating main mineral drill drum with studded cutter blades.
	mats.steel.AddCylinder(
		mhrvVec3{-drumW * 0.49, drumY, drumZ},
		mhrvVec3{drumW * 0.49, drumY, drumZ},
		drumR, drumR, mhrvMaxInt(12, segs), true, true,
	)
	// Glowing plasma core rings along drum.
	for _, frac := range []float64{-0.32, 0, 0.32} {
		cx := drumW * frac
		mats.light.AddCylinder(
			mhrvVec3{cx - drumW*0.015, drumY, drumZ},
			mhrvVec3{cx + drumW*0.015, drumY, drumZ},
			drumR*1.04, drumR*1.04, mhrvMaxInt(10, segs/2), true, true,
		)
	}
	// Helical cutter teeth around rotating drum.
	rows := 8
	teethPerRow := mhrvMaxInt(6, int(math.Round(drumW*1.6)))
	if teethPerRow > 18 {
		teethPerRow = 18
	}
	for r := 0; r < rows; r++ {
		baseAng := cfg.reelRad + float64(r)*2.0*math.Pi/float64(rows)
		for t := 0; t < teethPerRow; t++ {
			frac := float64(t) / float64(teethPerRow-1)
			tx := -drumW*0.44 + drumW*0.88*frac
			ang := baseAng + frac*math.Pi*0.75
			rad := mhrvVec3{0, math.Cos(ang), math.Sin(ang)}
			p0 := mhrvVec3{tx, drumY, drumZ}.Add(rad.Mul(drumR * 0.94))
			p1 := mhrvVec3{tx, drumY, drumZ}.Add(rad.Mul(drumR + H*0.055))
			mats.header.AddCylinder(p0, p1, H*0.022, H*0.005, 5, true, true)
		}
	}
}

// ============================================================================
// Utilities
// ============================================================================

type mhrvRNG struct {
	state uint64
}

func mhrvNewRNG(seed int64) *mhrvRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mhrvRNG{state: s}
}

func (r *mhrvRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mhrvRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mhrvCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mhrvCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mhrvCleanZero(v[0]), mhrvCleanZero(v[1]), mhrvCleanZero(v[2])}
}

func mhrvMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mhrvIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mhrvParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mhrvSRGBToLinear(float64(r) / 255.0),
		mhrvSRGBToLinear(float64(g) / 255.0),
		mhrvSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mhrvSRGBToLinear(c float64) float64 {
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

func mhrvWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshharvester-*.tmp")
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
