package authormeshchest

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
	mchmDefaultPreset      = "distillation"
	mchmDefaultScale       = 1.0
	mchmDefaultWidth       = 0.78
	mchmDefaultHeight      = 0.56
	mchmDefaultTubes       = 6
	mchmDefaultFlasks      = 2
	mchmDefaultSegments    = 20
	mchmDefaultSeed        = int64(1)
	mchmDefaultStandColor  = "#2b3038"
	mchmDefaultGlassColor  = "#d8f0f8"
	mchmDefaultFluidAColor = "#18e090"
	mchmDefaultFluidBColor = "#38b8ff"
	mchmDefaultFlameColor  = "#2c8cff"

	mchmMinTubes    = 2
	mchmMaxTubes    = 16
	mchmMinFlasks   = 1
	mchmMaxFlasks   = 6
	mchmMinSegments = 8
	mchmMaxSegments = 64
)

// MeshChemistryOptions configures BuildMeshChemistry and WriteMeshChemistryGLB.
type MeshChemistryOptions struct {
	Preset      string
	Scale       float64
	Width       float64
	Height      float64
	Tubes       int
	Flasks      int
	Segments    int
	Seed        int64
	StandColor  string
	GlassColor  string
	FluidAColor string
	FluidBColor string
	FlameColor  string
}

// DefaultMeshChemistryOptions returns the default procedural chemistry apparatus options.
func DefaultMeshChemistryOptions() MeshChemistryOptions {
	return MeshChemistryOptions{
		Preset:      mchmDefaultPreset,
		Scale:       mchmDefaultScale,
		Width:       mchmDefaultWidth,
		Height:      mchmDefaultHeight,
		Tubes:       mchmDefaultTubes,
		Flasks:      mchmDefaultFlasks,
		Segments:    mchmDefaultSegments,
		Seed:        mchmDefaultSeed,
		StandColor:  mchmDefaultStandColor,
		GlassColor:  mchmDefaultGlassColor,
		FluidAColor: mchmDefaultFluidAColor,
		FluidBColor: mchmDefaultFluidBColor,
		FlameColor:  mchmDefaultFlameColor,
	}
}

// MeshChemistryReport summarizes a BuildMeshChemistry or WriteMeshChemistryGLB run.
type MeshChemistryReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Tubes     int        `json:"tubes"`
	Flasks    int        `json:"flasks"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mchmNormalizedOpts struct {
	preset      string
	scale       float64
	width       float64
	height      float64
	tubes       int
	flasks      int
	segments    int
	seed        int64
	standColor  [3]float64
	glassColor  [3]float64
	fluidAColor [3]float64
	fluidBColor [3]float64
	flameColor  [3]float64
}

func mchmPresetColors(preset string) (stand, glass, fluidA, fluidB, flame string) {
	switch preset {
	case "alchemist":
		return "#5c3b22", "#d6e6da", "#d82058", "#8830f0", "#ff6818"
	case "madlab":
		return "#252930", "#c8f2dc", "#38ff48", "#22d8ff", "#70e8ff"
	case "rack":
		return "#7a4e2a", "#dff2fa", "#20d888", "#f05038", "#f5b828"
	case "bioreactor":
		return "#aeb6be", "#daf4ff", "#18e6ff", "#48f0a8", "#20d0ff"
	default:
		return mchmDefaultStandColor, mchmDefaultGlassColor, mchmDefaultFluidAColor, mchmDefaultFluidBColor, mchmDefaultFlameColor
	}
}

func mchmNormalizeOptions(opts MeshChemistryOptions) (mchmNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mchmDefaultPreset
	}
	switch preset {
	case "distillation", "alchemist", "madlab", "rack", "bioreactor":
	default:
		return mchmNormalizedOpts{}, fmt.Errorf("gen mesh chemistry: unsupported preset %q (want distillation, alchemist, madlab, rack, or bioreactor)", opts.Preset)
	}

	if !mchmIsFinite(opts.Scale) || opts.Scale <= 0 {
		return mchmNormalizedOpts{}, fmt.Errorf("gen mesh chemistry: scale must be finite and > 0, got %v", opts.Scale)
	}
	if !mchmIsFinite(opts.Width) || opts.Width <= 0 {
		return mchmNormalizedOpts{}, fmt.Errorf("gen mesh chemistry: width must be finite and > 0, got %v", opts.Width)
	}
	if !mchmIsFinite(opts.Height) || opts.Height <= 0 {
		return mchmNormalizedOpts{}, fmt.Errorf("gen mesh chemistry: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Tubes < mchmMinTubes || opts.Tubes > mchmMaxTubes {
		return mchmNormalizedOpts{}, fmt.Errorf("gen mesh chemistry: tubes must be in [%d, %d], got %d", mchmMinTubes, mchmMaxTubes, opts.Tubes)
	}
	if opts.Flasks < mchmMinFlasks || opts.Flasks > mchmMaxFlasks {
		return mchmNormalizedOpts{}, fmt.Errorf("gen mesh chemistry: flasks must be in [%d, %d], got %d", mchmMinFlasks, mchmMaxFlasks, opts.Flasks)
	}
	if opts.Segments < mchmMinSegments || opts.Segments > mchmMaxSegments {
		return mchmNormalizedOpts{}, fmt.Errorf("gen mesh chemistry: segments must be in [%d, %d], got %d", mchmMinSegments, mchmMaxSegments, opts.Segments)
	}

	defStand, defGlass, defFluidA, defFluidB, defFlame := mchmPresetColors(preset)

	parseColor := func(raw, fallback, field string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mchmParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", field, err)
		}
		return c, nil
	}

	standColor, err := parseColor(opts.StandColor, defStand, "stand-color")
	if err != nil {
		return mchmNormalizedOpts{}, err
	}
	glassColor, err := parseColor(opts.GlassColor, defGlass, "glass-color")
	if err != nil {
		return mchmNormalizedOpts{}, err
	}
	fluidAColor, err := parseColor(opts.FluidAColor, defFluidA, "fluid-a-color")
	if err != nil {
		return mchmNormalizedOpts{}, err
	}
	fluidBColor, err := parseColor(opts.FluidBColor, defFluidB, "fluid-b-color")
	if err != nil {
		return mchmNormalizedOpts{}, err
	}
	flameColor, err := parseColor(opts.FlameColor, defFlame, "flame-color")
	if err != nil {
		return mchmNormalizedOpts{}, err
	}

	return mchmNormalizedOpts{
		preset:      preset,
		scale:       opts.Scale,
		width:       opts.Width,
		height:      opts.Height,
		tubes:       opts.Tubes,
		flasks:      opts.Flasks,
		segments:    opts.Segments,
		seed:        opts.Seed,
		standColor:  standColor,
		glassColor:  glassColor,
		fluidAColor: fluidAColor,
		fluidBColor: fluidBColor,
		flameColor:  flameColor,
	}, nil
}

type mchmMeshSet struct {
	stand  *mchmSubmesh
	metal  *mchmSubmesh
	glass  *mchmSubmesh
	fluidA *mchmSubmesh
	fluidB *mchmSubmesh
	flame  *mchmSubmesh
}

// BuildMeshChemistry constructs a deterministic procedural laboratory chemistry apparatus model.
func BuildMeshChemistry(opts MeshChemistryOptions) (*scenemodel.Built, MeshChemistryReport, error) {
	cfg, err := mchmNormalizeOptions(opts)
	if err != nil {
		return nil, MeshChemistryReport{}, err
	}

	ms := &mchmMeshSet{
		stand:  &mchmSubmesh{},
		metal:  &mchmSubmesh{},
		glass:  &mchmSubmesh{},
		fluidA: &mchmSubmesh{},
		fluidB: &mchmSubmesh{},
		flame:  &mchmSubmesh{},
	}
	rng := mchmNewRNG(cfg.seed)

	switch cfg.preset {
	case "distillation":
		mchmBuildDistillation(cfg, rng, ms)
	case "alchemist":
		mchmBuildAlchemist(cfg, rng, ms)
	case "madlab":
		mchmBuildMadLab(cfg, rng, ms)
	case "rack":
		mchmBuildRack(cfg, rng, ms)
	case "bioreactor":
		mchmBuildBioreactor(cfg, rng, ms)
	}

	// Preset-tuned PBR material parameters.
	standRough := float32(0.55)
	standMetal := float32(0.35)
	metalCol := [3]float64{0.62, 0.44, 0.16} // warm brass default
	metalRough := float32(0.26)
	metalMetallic := float32(0.88)
	fluidAEmissive := float32(0.70)
	fluidBEmissive := float32(0.65)
	flameEmissive := float32(2.40)

	switch cfg.preset {
	case "distillation":
		standRough = 0.56
		standMetal = 0.42
		metalCol = [3]float64{0.58, 0.52, 0.36}
		metalRough = 0.28
		metalMetallic = 0.86
	case "alchemist":
		standRough = 0.72
		standMetal = 0.04
		metalCol = [3]float64{0.72, 0.36, 0.14} // burnished copper/brass
		metalRough = 0.25
		metalMetallic = 0.90
		fluidAEmissive = 0.95
		fluidBEmissive = 0.90
		flameEmissive = 2.60
	case "madlab":
		standRough = 0.48
		standMetal = 0.62
		metalCol = [3]float64{0.76, 0.42, 0.16} // Tesla copper & brass
		metalRough = 0.24
		metalMetallic = 0.92
		fluidAEmissive = 1.55
		fluidBEmissive = 1.35
		flameEmissive = 3.00
	case "rack":
		standRough = 0.68
		standMetal = 0.06
		metalCol = [3]float64{0.62, 0.65, 0.68} // stainless clamps & rings
		metalRough = 0.30
		metalMetallic = 0.82
		fluidAEmissive = 0.55
		fluidBEmissive = 0.55
		flameEmissive = 1.25
	case "bioreactor":
		standRough = 0.30
		standMetal = 0.84
		metalCol = [3]float64{0.74, 0.77, 0.80} // machined stainless steel
		metalRough = 0.20
		metalMetallic = 0.92
		fluidAEmissive = 1.20
		fluidBEmissive = 0.90
		flameEmissive = 2.20
	}

	standMat := scenemodel.Material{
		Name: "chemistry_stand",
		BaseColor: math3d.Vec4{
			X: float32(cfg.standColor[0]),
			Y: float32(cfg.standColor[1]),
			Z: float32(cfg.standColor[2]),
			W: 1.0,
		},
		Roughness: standRough,
		Metallic:  standMetal,
		AlphaMode: render3d.AlphaOpaque,
	}
	metalMat := scenemodel.Material{
		Name: "chemistry_metal",
		BaseColor: math3d.Vec4{
			X: float32(metalCol[0]),
			Y: float32(metalCol[1]),
			Z: float32(metalCol[2]),
			W: 1.0,
		},
		Roughness: metalRough,
		Metallic:  metalMetallic,
		AlphaMode: render3d.AlphaOpaque,
	}
	glassMat := scenemodel.Material{
		Name: "chemistry_glass",
		BaseColor: math3d.Vec4{
			X: float32(cfg.glassColor[0]),
			Y: float32(cfg.glassColor[1]),
			Z: float32(cfg.glassColor[2]),
			W: 0.34,
		},
		Roughness:   0.06,
		Metallic:    0.05,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}
	fluidAMat := scenemodel.Material{
		Name: "chemistry_fluid_a",
		BaseColor: math3d.Vec4{
			X: float32(cfg.fluidAColor[0]),
			Y: float32(cfg.fluidAColor[1]),
			Z: float32(cfg.fluidAColor[2]),
			W: 0.86,
		},
		Roughness: 0.12,
		Metallic:  0.02,
		Emissive: math3d.Vec3{
			X: float32(cfg.fluidAColor[0]) * fluidAEmissive,
			Y: float32(cfg.fluidAColor[1]) * fluidAEmissive,
			Z: float32(cfg.fluidAColor[2]) * fluidAEmissive,
		},
		AlphaMode: render3d.AlphaBlend,
	}
	fluidBMat := scenemodel.Material{
		Name: "chemistry_fluid_b",
		BaseColor: math3d.Vec4{
			X: float32(cfg.fluidBColor[0]),
			Y: float32(cfg.fluidBColor[1]),
			Z: float32(cfg.fluidBColor[2]),
			W: 0.86,
		},
		Roughness: 0.12,
		Metallic:  0.02,
		Emissive: math3d.Vec3{
			X: float32(cfg.fluidBColor[0]) * fluidBEmissive,
			Y: float32(cfg.fluidBColor[1]) * fluidBEmissive,
			Z: float32(cfg.fluidBColor[2]) * fluidBEmissive,
		},
		AlphaMode: render3d.AlphaBlend,
	}
	flameMat := scenemodel.Material{
		Name: "chemistry_flame",
		BaseColor: math3d.Vec4{
			X: float32(cfg.flameColor[0]),
			Y: float32(cfg.flameColor[1]),
			Z: float32(cfg.flameColor[2]),
			W: 0.92,
		},
		Roughness: 0.15,
		Metallic:  0.0,
		Emissive: math3d.Vec3{
			X: float32(cfg.flameColor[0]) * flameEmissive,
			Y: float32(cfg.flameColor[1]) * flameEmissive,
			Z: float32(cfg.flameColor[2]) * flameEmissive,
		},
		AlphaMode: render3d.AlphaBlend,
	}

	type mchmSpec struct {
		sub *mchmSubmesh
		mat scenemodel.Material
	}
	specs := []mchmSpec{
		{ms.stand, standMat},
		{ms.metal, metalMat},
		{ms.glass, glassMat},
		{ms.fluidA, fluidAMat},
		{ms.fluidB, fluidBMat},
		{ms.flame, flameMat},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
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
				Indices:   authorwinding.WithArea(sp.sub.positions, sp.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sp.mat,
		})
		matNames = append(matNames, sp.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("chemistry")
	if err := root.AddChild(node); err != nil {
		return nil, MeshChemistryReport{}, fmt.Errorf("gen mesh chemistry: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"chemistry": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "chemistry",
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

	rep := MeshChemistryReport{
		Preset:    cfg.preset,
		Scale:     cfg.scale,
		Width:     cfg.width,
		Height:    cfg.height,
		Tubes:     cfg.tubes,
		Flasks:    cfg.flasks,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mchmCleanVec3(bMin),
		BoundsMax: mchmCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshChemistryGLB generates a procedural chemistry apparatus and writes it atomically to outPath.
func WriteMeshChemistryGLB(outPath string, opts MeshChemistryOptions) (MeshChemistryReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshChemistryReport{}, errors.New("gen mesh chemistry: output path is required")
	}

	built, rep, err := BuildMeshChemistry(opts)
	if err != nil {
		return MeshChemistryReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshChemistryReport{}, fmt.Errorf("gen mesh chemistry: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshChemistryReport{}, fmt.Errorf("gen mesh chemistry: mkdir: %w", err)
	}
	if err := mchmWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshChemistryReport{}, fmt.Errorf("gen mesh chemistry: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Geometry primitives
// ============================================================================

type mchmSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mchmSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mchmNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mchmSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mchmVec3 struct {
	x, y, z float64
}

func mchmAdd(a, b mchmVec3) mchmVec3 { return mchmVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mchmSub(a, b mchmVec3) mchmVec3 { return mchmVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mchmScale(a mchmVec3, s float64) mchmVec3 { return mchmVec3{a.x * s, a.y * s, a.z * s} }

func mchmDot(a, b mchmVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mchmCross(a, b mchmVec3) mchmVec3 {
	return mchmVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mchmLen(a mchmVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mchmUnit(a mchmVec3) mchmVec3 {
	nx, ny, nz := mchmNormalize3(a.x, a.y, a.z)
	return mchmVec3{nx, ny, nz}
}

func mchmOrthoBasis(axis mchmVec3) (mchmVec3, mchmVec3, mchmVec3) {
	w := mchmUnit(axis)
	ref := mchmVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mchmVec3{1, 0, 0}
	}
	u := mchmUnit(mchmCross(ref, w))
	v := mchmUnit(mchmCross(w, u))
	return u, v, w
}

// mchmAddBox adds an axis-aligned box with outward normals and UVs.
func mchmAddBox(m *mchmSubmesh, minX, minY, minZ, maxX, maxY, maxZ float64) {
	if maxX <= minX || maxY <= minY || maxZ <= minZ {
		return
	}
	type face struct {
		n   mchmVec3
		pts [4]mchmVec3
	}
	faces := []face{
		// +Y top
		{mchmVec3{0, 1, 0}, [4]mchmVec3{{minX, maxY, maxZ}, {maxX, maxY, maxZ}, {maxX, maxY, minZ}, {minX, maxY, minZ}}},
		// -Y bottom
		{mchmVec3{0, -1, 0}, [4]mchmVec3{{minX, minY, minZ}, {maxX, minY, minZ}, {maxX, minY, maxZ}, {minX, minY, maxZ}}},
		// +Z front
		{mchmVec3{0, 0, 1}, [4]mchmVec3{{minX, minY, maxZ}, {maxX, minY, maxZ}, {maxX, maxY, maxZ}, {minX, maxY, maxZ}}},
		// -Z back
		{mchmVec3{0, 0, -1}, [4]mchmVec3{{maxX, minY, minZ}, {minX, minY, minZ}, {minX, maxY, minZ}, {maxX, maxY, minZ}}},
		// +X right
		{mchmVec3{1, 0, 0}, [4]mchmVec3{{maxX, minY, maxZ}, {maxX, minY, minZ}, {maxX, maxY, minZ}, {maxX, maxY, maxZ}}},
		// -X left
		{mchmVec3{-1, 0, 0}, [4]mchmVec3{{minX, minY, minZ}, {minX, minY, maxZ}, {minX, maxY, maxZ}, {minX, maxY, minZ}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			p := f.pts[i]
			idx[i] = m.AddVertex(p.x, p.y, p.z, f.n.x, f.n.y, f.n.z, uvs[i][0], uvs[i][1])
		}
		m.AddTri(idx[0], idx[1], idx[2])
		m.AddTri(idx[0], idx[2], idx[3])
	}
}

type mchmProfilePt struct {
	y float64
	r float64
}

// mchmAddLathe revolves a vertical profile around (cx, cz) with smooth outward normals and UVs.
func mchmAddLathe(m *mchmSubmesh, cx, cz float64, pts []mchmProfilePt, segments int, capBottom, capTop bool) {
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

			if p0.r > 1e-8 || p1.r > 1e-8 {
				m.AddTri(va, vd, vc)
				m.AddTri(va, vc, vb)
			}
		}
	}

	if capBottom && pts[0].r > 1e-6 {
		y0, r0 := pts[0].y, pts[0].r
		center := m.AddVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+r0*c, y0, cz+r0*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}

	last := pts[len(pts)-1]
	if capTop && last.r > 1e-6 {
		y1, r1 := last.y, last.r
		center := m.AddVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(cx+r1*c, y1, cz+r1*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

// mchmAddCylinderOriented adds a frustum/cylinder along p0 -> p1 with outward normals and UVs.
func mchmAddCylinderOriented(m *mchmSubmesh, p0, p1 mchmVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mchmSub(p1, p0)
	length := mchmLen(axis)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mchmOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mchmVec3, rad, angle float64) mchmVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mchmAdd(base, mchmAdd(mchmScale(uAxis, rad*c), mchmScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mchmVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mchmAdd(mchmScale(uAxis, c), mchmScale(vAxis, s))
		return mchmUnit(mchmAdd(mchmScale(radDir, nr), mchmScale(wAxis, nw)))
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
		nStart := mchmScale(wAxis, -1)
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

// mchmAddTorusOriented adds a closed torus ring centered at center with normal along axis.
func mchmAddTorusOriented(m *mchmSubmesh, center, axis mchmVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mchmOrthoBasis(axis)
	ringPtNorm := func(a, b float64) (mchmVec3, mchmVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mchmAdd(mchmScale(uAxis, ca), mchmScale(vAxis, sa))
		n := mchmUnit(mchmAdd(mchmScale(radDir, cb), mchmScale(wAxis, sb)))
		p := mchmAdd(center, mchmAdd(mchmScale(radDir, majorR+minorR*cb), mchmScale(wAxis, minorR*sb)))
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

// mchmAddSphere adds a UV sphere centered at center with radius r.
func mchmAddSphere(m *mchmSubmesh, center mchmVec3, r float64, segs, rings int) {
	if r <= 0 || segs < 6 || rings < 4 {
		return
	}
	for iy := 0; iy < rings; iy++ {
		phi0 := -0.5*math.Pi + math.Pi*float64(iy)/float64(rings)
		phi1 := -0.5*math.Pi + math.Pi*float64(iy+1)/float64(rings)
		v0 := float64(iy) / float64(rings)
		v1 := float64(iy+1) / float64(rings)
		cp0, sp0 := math.Cos(phi0), math.Sin(phi0)
		cp1, sp1 := math.Cos(phi1), math.Sin(phi1)

		for ix := 0; ix < segs; ix++ {
			t0 := 2.0 * math.Pi * float64(ix) / float64(segs)
			t1 := 2.0 * math.Pi * float64(ix+1) / float64(segs)
			u0 := float64(ix) / float64(segs)
			u1 := float64(ix+1) / float64(segs)
			c0, s0 := math.Cos(t0), math.Sin(t0)
			c1, s1 := math.Cos(t1), math.Sin(t1)

			n00 := mchmVec3{cp0 * c0, sp0, cp0 * s0}
			n10 := mchmVec3{cp0 * c1, sp0, cp0 * s1}
			n11 := mchmVec3{cp1 * c1, sp1, cp1 * s1}
			n01 := mchmVec3{cp1 * c0, sp1, cp1 * s0}

			va := m.AddVertex(center.x+r*n00.x, center.y+r*n00.y, center.z+r*n00.z, n00.x, n00.y, n00.z, u0, v0)
			vb := m.AddVertex(center.x+r*n10.x, center.y+r*n10.y, center.z+r*n10.z, n10.x, n10.y, n10.z, u1, v0)
			vc := m.AddVertex(center.x+r*n11.x, center.y+r*n11.y, center.z+r*n11.z, n11.x, n11.y, n11.z, u1, v1)
			vd := m.AddVertex(center.x+r*n01.x, center.y+r*n01.y, center.z+r*n01.z, n01.x, n01.y, n01.z, u0, v1)

			if iy > 0 {
				m.AddTri(va, vd, vc)
			}
			if iy < rings-1 {
				m.AddTri(va, vc, vb)
			}
		}
	}
}

// mchmAddTubePath sweeps a circular tube of radius r along pts using parallel-transport frames.
func mchmAddTubePath(m *mchmSubmesh, pts []mchmVec3, r float64, sides int, capEnds bool) {
	if len(pts) < 2 || r <= 0 || sides < 4 {
		return
	}
	n := len(pts)
	tangents := make([]mchmVec3, n)
	for i := 0; i < n; i++ {
		var d mchmVec3
		switch {
		case i == 0:
			d = mchmSub(pts[1], pts[0])
		case i == n-1:
			d = mchmSub(pts[n-1], pts[n-2])
		default:
			d = mchmSub(pts[i+1], pts[i-1])
		}
		if mchmLen(d) < 1e-9 {
			d = mchmVec3{0, 1, 0}
		}
		tangents[i] = mchmUnit(d)
	}

	uFrames := make([]mchmVec3, n)
	vFrames := make([]mchmVec3, n)
	u0, v0, _ := mchmOrthoBasis(tangents[0])
	uFrames[0], vFrames[0] = u0, v0

	for i := 1; i < n; i++ {
		tPrev := tangents[i-1]
		tCur := tangents[i]
		// Parallel transport uFrames[i-1] onto plane perpendicular to tCur.
		uPrev := uFrames[i-1]
		proj := mchmSub(uPrev, mchmScale(tCur, mchmDot(uPrev, tCur)))
		if mchmLen(proj) < 1e-6 {
			uCur, vCur, _ := mchmOrthoBasis(tCur)
			uFrames[i], vFrames[i] = uCur, vCur
			continue
		}
		_ = tPrev
		uCur := mchmUnit(proj)
		vCur := mchmUnit(mchmCross(tCur, uCur))
		uFrames[i], vFrames[i] = uCur, vCur
	}

	arcLen := make([]float64, n)
	for i := 1; i < n; i++ {
		arcLen[i] = arcLen[i-1] + mchmLen(mchmSub(pts[i], pts[i-1]))
	}
	totalArc := arcLen[n-1]
	if totalArc < 1e-9 {
		totalArc = 1.0
	}

	for i := 0; i < n-1; i++ {
		vA := arcLen[i] / totalArc
		vB := arcLen[i+1] / totalArc
		for s := 0; s < sides; s++ {
			a0 := 2.0 * math.Pi * float64(s) / float64(sides)
			a1 := 2.0 * math.Pi * float64(s+1) / float64(sides)
			uS0 := float64(s) / float64(sides)
			uS1 := float64(s+1) / float64(sides)
			c0, s0 := math.Cos(a0), math.Sin(a0)
			c1, s1 := math.Cos(a1), math.Sin(a1)

			n00 := mchmUnit(mchmAdd(mchmScale(uFrames[i], c0), mchmScale(vFrames[i], s0)))
			n01 := mchmUnit(mchmAdd(mchmScale(uFrames[i], c1), mchmScale(vFrames[i], s1)))
			n10 := mchmUnit(mchmAdd(mchmScale(uFrames[i+1], c0), mchmScale(vFrames[i+1], s0)))
			n11 := mchmUnit(mchmAdd(mchmScale(uFrames[i+1], c1), mchmScale(vFrames[i+1], s1)))

			p00 := mchmAdd(pts[i], mchmScale(n00, r))
			p01 := mchmAdd(pts[i], mchmScale(n01, r))
			p10 := mchmAdd(pts[i+1], mchmScale(n10, r))
			p11 := mchmAdd(pts[i+1], mchmScale(n11, r))

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, uS0, vA)
			vb := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, uS1, vA)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, uS1, vB)
			vd := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, uS0, vB)

			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if capEnds {
		// Start cap
		nStart := mchmScale(tangents[0], -1)
		cStart := m.AddVertex(pts[0].x, pts[0].y, pts[0].z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring0 := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(sides)
			c, sn := math.Cos(a), math.Sin(a)
			dir := mchmAdd(mchmScale(uFrames[0], c), mchmScale(vFrames[0], sn))
			pt := mchmAdd(pts[0], mchmScale(dir, r))
			ring0[s] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < sides; s++ {
			m.AddTri(cStart, ring0[s+1], ring0[s])
		}

		// End cap
		nEnd := tangents[n-1]
		cEnd := m.AddVertex(pts[n-1].x, pts[n-1].y, pts[n-1].z, nEnd.x, nEnd.y, nEnd.z, 0.5, 0.5)
		ring1 := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(sides)
			c, sn := math.Cos(a), math.Sin(a)
			dir := mchmAdd(mchmScale(uFrames[n-1], c), mchmScale(vFrames[n-1], sn))
			pt := mchmAdd(pts[n-1], mchmScale(dir, r))
			ring1[s] = m.AddVertex(pt.x, pt.y, pt.z, nEnd.x, nEnd.y, nEnd.z, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < sides; s++ {
			m.AddTri(cEnd, ring1[s], ring1[s+1])
		}
	}
}

// ============================================================================
// Reusable laboratory glassware & hardware helpers
// ============================================================================

// mchmAddTray builds a raised-rim rectangular bench tray grounded at Y = 0.
func mchmAddTray(m *mchmSubmesh, w, d, baseH, rimH, rimT float64) {
	hw, hd := 0.5*w, 0.5*d
	mchmAddBox(m, -hw, 0, -hd, hw, baseH, hd)
	mchmAddBox(m, -hw, baseH, -hd, hw, baseH+rimH, -hd+rimT)
	mchmAddBox(m, -hw, baseH, hd-rimT, hw, baseH+rimH, hd)
	mchmAddBox(m, -hw, baseH, -hd+rimT, -hw+rimT, baseH+rimH, hd-rimT)
	mchmAddBox(m, hw-rimT, baseH, -hd+rimT, hw, baseH+rimH, hd-rimT)
}

// mchmAddRoundBottomFlask builds a borosilicate round-bottom flask with inner glowing reagent.
func mchmAddRoundBottomFlask(glass, fluid *mchmSubmesh, cx, baseY, cz, bulbR, neckH, fillFrac float64, segs int) (neckTopY float64) {
	neckR := bulbR * 0.30
	centerY := baseY + bulbR
	pts := make([]mchmProfilePt, 0, 16)
	const arcSteps = 10
	for i := 0; i <= arcSteps; i++ {
		ang := -0.46*math.Pi + (0.84*math.Pi)*float64(i)/float64(arcSteps)
		r := bulbR * math.Cos(ang)
		if r < neckR && i > arcSteps/2 {
			r = neckR
		}
		y := centerY + bulbR*math.Sin(ang)
		pts = append(pts, mchmProfilePt{y: y, r: r})
	}
	neckStart := pts[len(pts)-1].y
	neckTopY = neckStart + neckH
	pts = append(pts,
		mchmProfilePt{y: neckStart + neckH*0.88, r: neckR},
		mchmProfilePt{y: neckTopY - neckR*0.18, r: neckR * 1.24},
		mchmProfilePt{y: neckTopY, r: neckR * 1.18},
	)
	mchmAddLathe(glass, cx, cz, pts, segs, true, false)

	if fillFrac > 0.05 && fluid != nil {
		if fillFrac > 0.85 {
			fillFrac = 0.85
		}
		fR := bulbR * 0.90
		maxAng := -0.44*math.Pi + fillFrac*0.76*math.Pi
		fPts := make([]mchmProfilePt, 0, 10)
		for i := 0; i <= 7; i++ {
			ang := -0.44*math.Pi + (maxAng+0.44*math.Pi)*float64(i)/7.0
			fPts = append(fPts, mchmProfilePt{y: centerY + fR*math.Sin(ang), r: fR * math.Cos(ang)})
		}
		mchmAddLathe(fluid, cx, cz, fPts, segs, true, true)
	}
	return neckTopY
}

// mchmAddErlenmeyerFlask builds a conical Erlenmeyer flask with fluid fill and optional stopper.
func mchmAddErlenmeyerFlask(glass, fluid, stopper *mchmSubmesh, cx, baseY, cz, baseR, totalH, fillFrac float64, segs int) {
	coneH := totalH * 0.68
	neckR := baseR * 0.34
	pts := []mchmProfilePt{
		{y: baseY, r: baseR * 0.88},
		{y: baseY + totalH*0.06, r: baseR},
		{y: baseY + totalH*0.12, r: baseR * 0.98},
		{y: baseY + coneH, r: neckR},
		{y: baseY + totalH*0.92, r: neckR},
		{y: baseY + totalH*0.97, r: neckR * 1.22},
		{y: baseY + totalH, r: neckR * 1.16},
	}
	mchmAddLathe(glass, cx, cz, pts, segs, true, false)

	if fillFrac > 0.05 && fluid != nil {
		if fillFrac > 0.82 {
			fillFrac = 0.82
		}
		fH := coneH * fillFrac
		topR := baseR*0.91*(1.0-fillFrac) + neckR*0.88*fillFrac
		fPts := []mchmProfilePt{
			{y: baseY + totalH*0.02, r: baseR * 0.82},
			{y: baseY + totalH*0.08, r: baseR * 0.90},
			{y: baseY + fH, r: topR},
		}
		mchmAddLathe(fluid, cx, cz, fPts, segs, true, true)
	}
	if stopper != nil {
		sPts := []mchmProfilePt{
			{y: baseY + totalH*0.88, r: neckR * 0.78},
			{y: baseY + totalH*1.08, r: neckR * 1.02},
		}
		mchmAddLathe(stopper, cx, cz, sPts, segs/2+4, true, true)
	}
}

// mchmAddBeaker builds a cylindrical graduated lab beaker with fluid fill.
func mchmAddBeaker(glass, fluid, graduations *mchmSubmesh, cx, baseY, cz, rad, h, fillFrac float64, segs int) {
	pts := []mchmProfilePt{
		{y: baseY, r: rad * 0.92},
		{y: baseY + h*0.06, r: rad},
		{y: baseY + h*0.93, r: rad},
		{y: baseY + h*0.98, r: rad * 1.09},
		{y: baseY + h, r: rad * 1.06},
	}
	mchmAddLathe(glass, cx, cz, pts, segs, true, false)

	if fillFrac > 0.05 && fluid != nil {
		if fillFrac > 0.86 {
			fillFrac = 0.86
		}
		fPts := []mchmProfilePt{
			{y: baseY + h*0.03, r: rad * 0.88},
			{y: baseY + h*fillFrac, r: rad * 0.89},
		}
		mchmAddLathe(fluid, cx, cz, fPts, segs, true, true)
	}

	if graduations != nil {
		for i := 1; i <= 3; i++ {
			gy := baseY + h*0.22*float64(i)
			mchmAddTorusOriented(graduations, mchmVec3{cx, gy, cz}, mchmVec3{0, 1, 0}, rad*1.008, rad*0.022, segs, 4)
		}
	}
}

// mchmAddTestTube builds a rounded-bottom glass test tube with reagent fill and optional stopper.
func mchmAddTestTube(glass, fluid, stopper *mchmSubmesh, cx, baseY, cz, rad, h, fillFrac float64, segs int) {
	pts := []mchmProfilePt{
		{y: baseY, r: rad * 0.20},
		{y: baseY + rad*0.35, r: rad * 0.72},
		{y: baseY + rad*0.95, r: rad},
		{y: baseY + h*0.94, r: rad},
		{y: baseY + h*0.98, r: rad * 1.18},
		{y: baseY + h, r: rad * 1.14},
	}
	mchmAddLathe(glass, cx, cz, pts, segs, true, false)

	if fillFrac > 0.05 && fluid != nil {
		if fillFrac > 0.82 {
			fillFrac = 0.82
		}
		fTop := baseY + rad + (h-rad)*fillFrac
		fPts := []mchmProfilePt{
			{y: baseY + rad*0.18, r: rad * 0.25},
			{y: baseY + rad*0.85, r: rad * 0.84},
			{y: fTop, r: rad * 0.84},
		}
		mchmAddLathe(fluid, cx, cz, fPts, segs, true, true)
	}

	if stopper != nil {
		sPts := []mchmProfilePt{
			{y: baseY + h*0.91, r: rad * 0.80},
			{y: baseY + h*1.08, r: rad * 1.02},
		}
		mchmAddLathe(stopper, cx, cz, sPts, max(6, segs/2), true, true)
	}
}

// mchmAddBunsenBurner builds a laboratory Bunsen burner with glowing two-tier flame.
func mchmAddBunsenBurner(stand, metal, flame *mchmSubmesh, cx, baseY, cz, burnerH, baseR float64, segs int) {
	basePts := []mchmProfilePt{
		{y: baseY, r: baseR},
		{y: baseY + burnerH*0.14, r: baseR * 0.94},
		{y: baseY + burnerH*0.24, r: baseR * 0.42},
	}
	mchmAddLathe(stand, cx, cz, basePts, segs, true, true)

	barrelR := baseR * 0.22
	barrelPts := []mchmProfilePt{
		{y: baseY + burnerH*0.22, r: barrelR * 1.35},
		{y: baseY + burnerH*0.36, r: barrelR * 1.35},
		{y: baseY + burnerH*0.38, r: barrelR},
		{y: baseY + burnerH, r: barrelR},
		{y: baseY + burnerH*1.03, r: barrelR * 1.12},
	}
	mchmAddLathe(metal, cx, cz, barrelPts, segs, false, true)

	// Side gas inlet barb.
	mchmAddCylinderOriented(metal,
		mchmVec3{cx - barrelR, baseY + burnerH*0.28, cz},
		mchmVec3{cx - baseR*1.15, baseY + burnerH*0.24, cz},
		barrelR*0.42, barrelR*0.32, max(6, segs/2), 0, false, true, true)

	// Sculpted blue flame cone above barrel.
	flameH := burnerH * 0.56
	flamePts := []mchmProfilePt{
		{y: baseY + burnerH*1.02, r: barrelR * 0.72},
		{y: baseY + burnerH*1.02 + flameH*0.28, r: barrelR * 1.18},
		{y: baseY + burnerH*1.02 + flameH*0.64, r: barrelR * 0.72},
		{y: baseY + burnerH*1.02 + flameH, r: barrelR * 0.08},
	}
	mchmAddLathe(flame, cx, cz, flamePts, max(8, segs/2), true, true)
}

// ============================================================================
// Preset 1: Modern chemistry lab distillation glassware set
// ============================================================================

func mchmBuildDistillation(cfg mchmNormalizedOpts, rng *mchmRNG, ms *mchmMeshSet) {
	W := cfg.width * cfg.scale
	H := cfg.height * cfg.scale
	D := W * 0.58
	segs := cfg.segments
	tubeSegs := max(8, segs/2)

	trayBaseH := H * 0.032
	trayRimH := H * 0.024
	trayRimT := W * 0.018
	mchmAddTray(ms.stand, W, D, trayBaseH, trayRimH, trayRimT)

	// Left cast-iron retort stand (reaches exact Y = H).
	standX := -W * 0.34
	standZ := -D * 0.06
	rodR := W * 0.011
	mchmAddBox(ms.stand, standX-W*0.09, trayBaseH, standZ-D*0.18, standX+W*0.09, trayBaseH+H*0.035, standZ+D*0.18)
	mchmAddCylinderOriented(ms.metal,
		mchmVec3{standX, trayBaseH + H*0.03, standZ},
		mchmVec3{standX, H, standZ},
		rodR, rodR, tubeSegs, 0, false, false, true)

	// Bunsen burner + round-bottom boiling flask on the left.
	boilerX := -W * 0.21
	boilerZ := standZ + D*0.04
	burnerH := H * 0.21
	mchmAddBunsenBurner(ms.stand, ms.metal, ms.flame, boilerX, trayBaseH, boilerZ, burnerH, W*0.062, segs)

	// Iron support ring & clamp holding the boiling flask.
	ringY := trayBaseH + burnerH*1.42
	bulbR := min(W*0.095, H*0.14)
	mchmAddTorusOriented(ms.stand, mchmVec3{boilerX, ringY, boilerZ}, mchmVec3{0, 1, 0}, bulbR*0.84, rodR*0.75, segs, 6)
	mchmAddCylinderOriented(ms.stand,
		mchmVec3{standX, ringY, standZ},
		mchmVec3{boilerX - bulbR*0.82, ringY, boilerZ},
		rodR*0.85, rodR*0.85, 8, 0, false, true, true)
	mchmAddBox(ms.stand, standX-rodR*1.8, ringY-rodR*1.6, standZ-rodR*1.8, standX+rodR*1.8, ringY+rodR*1.6, standZ+rodR*1.8)

	// Boiling flask + neck clamp + distillation head.
	fillA := 0.46 + (rng.Float64()-0.5)*0.12
	neckTopY := mchmAddRoundBottomFlask(ms.glass, ms.fluidA, boilerX, ringY-bulbR*0.15, boilerZ, bulbR, H*0.18, fillA, segs)
	clampY := neckTopY - H*0.07
	mchmAddCylinderOriented(ms.stand,
		mchmVec3{standX, clampY, standZ},
		mchmVec3{boilerX, clampY, boilerZ},
		rodR*0.8, rodR*0.8, 8, 0, false, true, true)
	mchmAddTorusOriented(ms.metal, mchmVec3{boilerX, clampY, boilerZ}, mchmVec3{0, 1, 0}, bulbR*0.35, rodR*0.6, tubeSegs, 6)

	// Distillation head stopper & thermometer stem.
	mchmAddCylinderOriented(ms.stand,
		mchmVec3{boilerX, neckTopY - H*0.02, boilerZ},
		mchmVec3{boilerX, neckTopY + H*0.04, boilerZ},
		bulbR*0.26, bulbR*0.30, tubeSegs, 0, false, true, true)
	mchmAddCylinderOriented(ms.glass,
		mchmVec3{boilerX, neckTopY + H*0.03, boilerZ},
		mchmVec3{boilerX, min(H*0.97, neckTopY+H*0.18), boilerZ},
		bulbR*0.08, bulbR*0.08, tubeSegs, 0, false, false, true)

	// Angled Liebig condenser from boiling flask head to receiving flask on the right.
	recvX := W * 0.14
	recvZ := boilerZ
	condStart := mchmVec3{boilerX + bulbR*0.25, neckTopY - H*0.01, boilerZ}
	condEnd := mchmVec3{recvX - W*0.03, trayBaseH + H*0.34, recvZ}
	mchmAddCylinderOriented(ms.glass, condStart, condEnd, bulbR*0.26, bulbR*0.26, segs, 0, false, true, true)

	// Inner helical condenser coil inside the Liebig jacket.
	condAxis := mchmSub(condEnd, condStart)
	uC, vC, _ := mchmOrthoBasis(condAxis)
	coilPts := make([]mchmVec3, 0, cfg.tubes*6+1)
	turns := float64(max(3, cfg.tubes))
	steps := int(turns) * 8
	coilR := bulbR * 0.11
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		base := mchmAdd(condStart, mchmScale(condAxis, 0.06+0.88*t))
		ang := 2.0 * math.Pi * turns * t
		off := mchmAdd(mchmScale(uC, coilR*math.Cos(ang)), mchmScale(vC, coilR*math.Sin(ang)))
		coilPts = append(coilPts, mchmAdd(base, off))
	}
	mchmAddTubePath(ms.metal, coilPts, bulbR*0.032, max(6, tubeSegs/2), true)

	// Condenser water inlet/outlet barbs.
	for _, frac := range []float64{0.18, 0.82} {
		bp := mchmAdd(condStart, mchmScale(condAxis, frac))
		mchmAddCylinderOriented(ms.glass, bp, mchmAdd(bp, mchmVec3{0, -H * 0.055, D * 0.06}), bulbR*0.08, bulbR*0.06, 8, 0, false, false, true)
	}

	// Delivery drip tube down into the receiving Erlenmeyer flask.
	dripPath := []mchmVec3{
		condEnd,
		{recvX, condEnd.y - H*0.02, recvZ},
		{recvX, trayBaseH + H*0.25, recvZ},
	}
	mchmAddTubePath(ms.glass, dripPath, bulbR*0.09, max(6, tubeSegs/2), true)

	// Secondary condenser support stand at midpoint.
	midP := mchmAdd(condStart, mchmScale(condAxis, 0.52))
	stand2X := midP.x
	stand2Z := standZ - D*0.14
	mchmAddBox(ms.stand, stand2X-W*0.055, trayBaseH, stand2Z-D*0.09, stand2X+W*0.055, trayBaseH+H*0.028, stand2Z+D*0.09)
	mchmAddCylinderOriented(ms.metal,
		mchmVec3{stand2X, trayBaseH + H*0.024, stand2Z},
		mchmVec3{stand2X, midP.y + H*0.10, stand2Z},
		rodR*0.9, rodR*0.9, tubeSegs, 0, false, false, true)
	mchmAddCylinderOriented(ms.stand,
		mchmVec3{stand2X, midP.y, stand2Z},
		midP,
		rodR*0.75, rodR*0.75, 8, 0, false, true, true)

	// Receiving Erlenmeyer flask with glowing reagent B.
	recvR := min(W*0.09, H*0.15)
	mchmAddErlenmeyerFlask(ms.glass, ms.fluidB, nil, recvX, trayBaseH, recvZ, recvR, H*0.30, 0.56+(rng.Float64()-0.5)*0.12, segs)

	// Auxiliary graduated beakers / flasks along the front right.
	for i := 0; i < cfg.flasks; i++ {
		fx := -W*0.02 + float64(i)*(W*0.16/float64(max(1, cfg.flasks)))
		fz := D * 0.26
		fluidSub := ms.fluidA
		if i%2 == 1 {
			fluidSub = ms.fluidB
		}
		if i%2 == 0 {
			mchmAddBeaker(ms.glass, fluidSub, ms.metal, fx, trayBaseH, fz, min(W*0.048, H*0.085), H*0.21, 0.48+rng.Float64()*0.25, segs)
		} else {
			mchmAddErlenmeyerFlask(ms.glass, fluidSub, ms.stand, fx, trayBaseH, fz, min(W*0.052, H*0.09), H*0.23, 0.42+rng.Float64()*0.25, segs)
		}
	}

	// Compact test-tube rack on the far right with colorful vials.
	rackW := W * 0.22
	rackD := D * 0.26
	rackH := H * 0.19
	rackX := W * 0.34
	rackZ := -D * 0.14
	mchmAddBox(ms.stand, rackX-rackW*0.5, trayBaseH, rackZ-rackD*0.5, rackX+rackW*0.5, trayBaseH+H*0.018, rackZ+rackD*0.5)
	mchmAddBox(ms.stand, rackX-rackW*0.5, trayBaseH+rackH*0.78, rackZ-rackD*0.42, rackX+rackW*0.5, trayBaseH+rackH*0.88, rackZ+rackD*0.42)
	for _, sx := range []float64{-0.46, 0.46} {
		mchmAddBox(ms.stand, rackX+sx*rackW-W*0.008, trayBaseH+H*0.018, rackZ-rackD*0.42, rackX+sx*rackW+W*0.008, trayBaseH+rackH, rackZ+rackD*0.42)
	}
	vialCount := min(cfg.tubes, 8)
	vialR := min(rackW/(float64(vialCount)*3.2), W*0.014)
	for i := 0; i < vialCount; i++ {
		t := 0.5
		if vialCount > 1 {
			t = float64(i) / float64(vialCount-1)
		}
		vx := rackX - rackW*0.36 + t*rackW*0.72
		fSub := ms.fluidA
		if i%2 == 1 {
			fSub = ms.fluidB
		}
		mchmAddTestTube(ms.glass, fSub, ms.stand, vx, trayBaseH+H*0.02, rackZ, vialR, rackH*1.28, 0.35+rng.Float64()*0.40, tubeSegs)
	}
}

// ============================================================================
// Preset 2: Medieval alchemist oak-and-brass bubbling retort station
// ============================================================================

func mchmBuildAlchemist(cfg mchmNormalizedOpts, rng *mchmRNG, ms *mchmMeshSet) {
	W := cfg.width * cfg.scale
	H := cfg.height * cfg.scale
	D := W * 0.60
	segs := cfg.segments
	tubeSegs := max(8, segs/2)

	// Heavy chamfered oak workbench plinth grounded at Y = 0.
	deckH := H * 0.065
	mchmAddBox(ms.stand, -W*0.50, 0, -D*0.50, W*0.50, deckH*0.65, D*0.50)
	mchmAddBox(ms.stand, -W*0.48, deckH*0.65, -D*0.48, W*0.48, deckH, D*0.48)
	// Brass corner brackets.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * W * 0.46
			bz := sz * D * 0.46
			mchmAddBox(ms.metal, bx-W*0.035, 0, bz-D*0.045, bx+W*0.035, deckH*1.08, bz+D*0.045)
		}
	}

	// Brass tripod brazier with glowing coals on the left.
	brazX := -W * 0.24
	brazZ := 0.0
	brazR := min(W*0.13, H*0.21)
	brazY := deckH + H*0.18
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.0*math.Pi/3.0 + 0.35
		foot := mchmVec3{brazX + brazR*1.12*math.Cos(ang), deckH, brazZ + brazR*1.12*math.Sin(ang)}
		top := mchmVec3{brazX + brazR*0.78*math.Cos(ang), brazY + H*0.08, brazZ + brazR*0.78*math.Sin(ang)}
		mchmAddCylinderOriented(ms.metal, foot, top, W*0.014, W*0.011, 8, 0, false, true, true)
	}
	// Brazier fire bowl.
	bowlPts := []mchmProfilePt{
		{y: brazY - H*0.06, r: brazR * 0.35},
		{y: brazY - H*0.02, r: brazR * 0.85},
		{y: brazY + H*0.04, r: brazR * 0.96},
		{y: brazY + H*0.06, r: brazR * 1.04},
	}
	mchmAddLathe(ms.metal, brazX, brazZ, bowlPts, segs, true, true)
	// Support ring above brazier.
	mchmAddTorusOriented(ms.metal, mchmVec3{brazX, brazY + H*0.12, brazZ}, mchmVec3{0, 1, 0}, brazR*0.86, W*0.011, segs, 6)

	// Glowing coals inside the brazier.
	for i := 0; i < 9; i++ {
		ang := float64(i) * 2.39996
		rad := brazR * 0.56 * math.Sqrt(float64(i+1)/9.0)
		cx := brazX + rad*math.Cos(ang)
		cz := brazZ + rad*math.Sin(ang)
		cr := brazR * (0.14 + 0.08*rng.Float64())
		mchmAddSphere(ms.flame, mchmVec3{cx, brazY + H*0.045, cz}, cr, 8, 6)
	}

	// Curved glass retort alembic seated above the brazier (dome reaches exact Y = H).
	retortBulbR := min(W*0.12, H*0.19)
	retortBaseY := brazY + H*0.10
	retortPts := []mchmProfilePt{
		{y: retortBaseY, r: retortBulbR * 0.42},
		{y: retortBaseY + retortBulbR*0.35, r: retortBulbR * 0.90},
		{y: retortBaseY + retortBulbR*0.95, r: retortBulbR},
		{y: retortBaseY + retortBulbR*1.55, r: retortBulbR * 0.84},
		{y: retortBaseY + retortBulbR*1.95, r: retortBulbR * 0.45},
		{y: H * 0.91, r: retortBulbR * 0.48},
		{y: H * 0.96, r: retortBulbR * 0.30},
		{y: H, r: retortBulbR * 0.06},
	}
	mchmAddLathe(ms.glass, brazX, brazZ, retortPts, segs, true, true)
	// Brass waist collar on alembic.
	mchmAddTorusOriented(ms.metal, mchmVec3{brazX, retortBaseY + retortBulbR*1.85, brazZ}, mchmVec3{0, 1, 0}, retortBulbR*0.50, W*0.010, segs, 6)

	// Glowing elixir A inside the retort belly.
	elixirAPts := []mchmProfilePt{
		{y: retortBaseY + retortBulbR*0.12, r: retortBulbR * 0.46},
		{y: retortBaseY + retortBulbR*0.48, r: retortBulbR * 0.84},
		{y: retortBaseY + retortBulbR*0.98, r: retortBulbR * 0.89},
	}
	mchmAddLathe(ms.fluidA, brazX, brazZ, elixirAPts, segs, true, true)

	// Sweeping gooseneck glass spout from alembic dome to helical copper condenser.
	coilX := W * 0.06
	coilZ := brazZ
	coilTopY := H * 0.66
	coilBotY := deckH + H*0.24
	spoutPts := []mchmVec3{
		{brazX + retortBulbR*0.30, H * 0.92, brazZ},
		{brazX + W*0.14, H * 0.94, brazZ},
		{coilX - W*0.04, H * 0.82, coilZ},
		{coilX, coilTopY + H*0.04, coilZ},
	}
	mchmAddTubePath(ms.glass, spoutPts, W*0.017, tubeSegs, true)

	// Helical copper condenser coil inside a brass-framed cooling column.
	coilR := min(W*0.072, H*0.12)
	turns := float64(max(3, cfg.tubes))
	steps := int(turns) * 10
	helixPts := make([]mchmVec3, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := 2.0 * math.Pi * turns * t
		y := coilTopY - t*(coilTopY-coilBotY)
		helixPts = append(helixPts, mchmVec3{
			x: coilX + coilR*math.Cos(ang),
			y: y,
			z: coilZ + coilR*math.Sin(ang),
		})
	}
	mchmAddTubePath(ms.metal, helixPts, W*0.011, max(6, tubeSegs/2), true)

	// Brass frame posts and glass cooling cylinder around the helix.
	mchmAddTorusOriented(ms.metal, mchmVec3{coilX, coilTopY, coilZ}, mchmVec3{0, 1, 0}, coilR*1.32, W*0.009, segs, 6)
	mchmAddTorusOriented(ms.metal, mchmVec3{coilX, coilBotY, coilZ}, mchmVec3{0, 1, 0}, coilR*1.32, W*0.009, segs, 6)
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		px := coilX + coilR*1.32*math.Cos(ang)
		pz := coilZ + coilR*1.32*math.Sin(ang)
		mchmAddCylinderOriented(ms.metal, mchmVec3{px, deckH, pz}, mchmVec3{px, coilTopY, pz}, W*0.008, W*0.008, 8, 0, false, true, true)
	}
	mchmAddCylinderOriented(ms.glass,
		mchmVec3{coilX, coilBotY, coilZ},
		mchmVec3{coilX, coilTopY, coilZ},
		coilR*1.26, coilR*1.26, segs, 0, false, false, false)

	// Receiving elixir decanter on the right.
	recvX := W * 0.28
	recvZ := brazZ
	mchmAddTubePath(ms.metal, []mchmVec3{
		{coilX + coilR, coilBotY, coilZ},
		{recvX - W*0.04, coilBotY - H*0.02, recvZ},
		{recvX, deckH + H*0.22, recvZ},
	}, W*0.011, max(6, tubeSegs/2), true)
	mchmAddRoundBottomFlask(ms.glass, ms.fluidB, recvX, deckH, recvZ, min(W*0.088, H*0.14), H*0.14, 0.62, segs)

	// Auxiliary glowing elixir flasks along the front oak deck.
	for i := 0; i < cfg.flasks; i++ {
		t := 0.5
		if cfg.flasks > 1 {
			t = float64(i) / float64(cfg.flasks-1)
		}
		fx := -W*0.16 + t*W*0.54
		fz := D * 0.30
		fSub := ms.fluidA
		if i%2 == 1 {
			fSub = ms.fluidB
		}
		fR := min(W*0.055, H*0.09) * (0.90 + 0.18*rng.Float64())
		mchmAddErlenmeyerFlask(ms.glass, fSub, ms.metal, fx, deckH, fz, fR, H*0.24, 0.50+0.25*rng.Float64(), segs)
	}
}

// ============================================================================
// Preset 3: Mad-scientist glowing Tesla-coil fluid apparatus
// ============================================================================

func mchmBuildMadLab(cfg mchmNormalizedOpts, rng *mchmRNG, ms *mchmMeshSet) {
	W := cfg.width * cfg.scale
	H := cfg.height * cfg.scale
	D := W * 0.56
	segs := cfg.segments
	tubeSegs := max(8, segs/2)

	// Heavy industrial steel chassis base grounded at Y = 0.
	baseH := H * 0.11
	mchmAddBox(ms.stand, -W*0.50, 0, -D*0.50, W*0.50, baseH*0.55, D*0.50)
	mchmAddBox(ms.stand, -W*0.46, baseH*0.55, -D*0.45, W*0.46, baseH, D*0.45)

	// Twin glass condenser tanks flanking the center.
	tankR := min(W*0.082, H*0.14)
	tankTopY := H * 0.78
	for idx, sx := range []float64{-1, 1} {
		tx := sx * W * 0.15
		tz := -D * 0.04
		// Brass bottom & top end-caps.
		mchmAddCylinderOriented(ms.metal, mchmVec3{tx, baseH, tz}, mchmVec3{tx, baseH + H*0.045, tz}, tankR*1.12, tankR*1.12, segs, 0, false, true, true)
		mchmAddCylinderOriented(ms.metal, mchmVec3{tx, tankTopY - H*0.045, tz}, mchmVec3{tx, tankTopY, tz}, tankR*1.12, tankR*1.12, segs, 0, false, true, true)
		// Glass cylinder shell.
		mchmAddCylinderOriented(ms.glass, mchmVec3{tx, baseH + H*0.045, tz}, mchmVec3{tx, tankTopY - H*0.045, tz}, tankR, tankR, segs, 0, false, false, false)
		// Glowing neon-green / cyan fluid column + rising bubbles.
		fSub := ms.fluidA
		if idx == 1 {
			fSub = ms.fluidB
		}
		fillY := baseH + H*0.05 + (tankTopY-baseH-H*0.10)*(0.74+0.14*rng.Float64())
		mchmAddCylinderOriented(fSub, mchmVec3{tx, baseH + H*0.05, tz}, mchmVec3{tx, fillY, tz}, tankR*0.86, tankR*0.86, segs, 0, false, true, true)
		for b := 0; b < 4; b++ {
			ba := rng.Float64() * 2.0 * math.Pi
			br := tankR * 0.42 * rng.Float64()
			by := baseH + H*0.12 + rng.Float64()*(fillY-baseH-H*0.16)
			mchmAddSphere(ms.flame, mchmVec3{tx + br*math.Cos(ba), by, tz + br*math.Sin(ba)}, tankR*0.11, 8, 6)
		}
		// 4 external tie-rods around each tank.
		for k := 0; k < 4; k++ {
			ka := float64(k)*0.5*math.Pi + 0.25*math.Pi
			rx := tx + tankR*1.08*math.Cos(ka)
			rz := tz + tankR*1.08*math.Sin(ka)
			mchmAddCylinderOriented(ms.stand, mchmVec3{rx, baseH + H*0.04, rz}, mchmVec3{rx, tankTopY - H*0.04, rz}, W*0.006, W*0.006, 6, 0, false, false, false)
		}
	}

	// Double-helix glass condenser tubes spiraling up the central column.
	helixTurns := float64(max(2, cfg.tubes/2))
	helixSteps := int(helixTurns) * 12
	helixR := min(W*0.052, H*0.09)
	helixBot := baseH + H*0.04
	helixTop := tankTopY - H*0.02
	for strand := 0; strand < 2; strand++ {
		phase := float64(strand) * math.Pi
		pts := make([]mchmVec3, 0, helixSteps+1)
		for i := 0; i <= helixSteps; i++ {
			t := float64(i) / float64(helixSteps)
			ang := phase + 2.0*math.Pi*helixTurns*t
			y := helixBot + t*(helixTop-helixBot)
			pts = append(pts, mchmVec3{helixR * math.Cos(ang), y, -D*0.04 + helixR*math.Sin(ang)})
		}
		mchmAddTubePath(ms.glass, pts, W*0.015, max(6, tubeSegs/2), true)
		fSub := ms.fluidA
		if strand == 1 {
			fSub = ms.fluidB
		}
		mchmAddTubePath(fSub, pts, W*0.0095, max(6, tubeSegs/2), true)
	}

	// Overhead brass manifold bridge + spoked pressure valve handwheel.
	mchmAddCylinderOriented(ms.metal,
		mchmVec3{-W * 0.15, tankTopY + H*0.02, -D * 0.04},
		mchmVec3{W * 0.15, tankTopY + H*0.02, -D * 0.04},
		W*0.018, W*0.018, tubeSegs, 0, false, true, true)
	valveCenter := mchmVec3{0, tankTopY + H*0.09, -D * 0.04}
	mchmAddCylinderOriented(ms.metal, mchmVec3{0, tankTopY + H*0.02, -D * 0.04}, valveCenter, W*0.010, W*0.010, 8, 0, false, false, true)
	wheelR := min(W*0.055, H*0.09)
	mchmAddTorusOriented(ms.metal, valveCenter, mchmVec3{0, 1, 0}, wheelR, W*0.008, segs, 6)
	for s := 0; s < 4; s++ {
		a := float64(s) * 0.5 * math.Pi
		mchmAddCylinderOriented(ms.metal, valveCenter,
			mchmVec3{valveCenter.x + wheelR*math.Cos(a), valveCenter.y, valveCenter.z + wheelR*math.Sin(a)},
			W*0.006, W*0.006, 6, 0, false, false, false)
	}

	// Twin flanking copper Tesla electrode coils reaching Y = H, connected by a glowing plasma arc.
	coilTopY := H * 0.94
	torusMinor := H * 0.06
	torusMajor := min(W*0.068, H*0.10)
	for _, sx := range []float64{-1, 1} {
		ex := sx * W * 0.38
		ez := -D * 0.04
		// Insulator base + copper secondary column.
		mchmAddCylinderOriented(ms.stand, mchmVec3{ex, baseH, ez}, mchmVec3{ex, baseH + H*0.08, ez}, W*0.052, W*0.042, segs, 0, false, false, true)
		mchmAddCylinderOriented(ms.metal, mchmVec3{ex, baseH + H*0.08, ez}, mchmVec3{ex, coilTopY - torusMinor, ez}, W*0.028, W*0.024, segs, 0, false, false, true)
		// Stacked copper primary coil rings.
		ringCount := max(4, min(8, cfg.tubes))
		for r := 0; r < ringCount; r++ {
			ry := baseH + H*0.12 + float64(r)*(H*0.55/float64(ringCount))
			mchmAddTorusOriented(ms.metal, mchmVec3{ex, ry, ez}, mchmVec3{0, 1, 0}, W*0.040, W*0.007, tubeSegs, 6)
		}
		// Top spun-metal Tesla toroid reaching exact Y = H.
		mchmAddTorusOriented(ms.metal, mchmVec3{ex, H - torusMinor, ez}, mchmVec3{0, 1, 0}, torusMajor, torusMinor, segs, 8)
	}

	// Crackling glowing plasma arc between the two Tesla toroids.
	arcPts := make([]mchmVec3, 9)
	for i := 0; i < 9; i++ {
		t := float64(i) / 8.0
		ax := (-W*0.38 + torusMajor) + t*(2.0*(W*0.38-torusMajor))
		jag := 0.0
		if i > 0 && i < 8 {
			jag = (rng.Float64() - 0.5) * H * 0.075
		}
		arcPts[i] = mchmVec3{ax, H - torusMinor + jag, -D*0.04 + (rng.Float64()-0.5)*D*0.05}
	}
	mchmAddTubePath(ms.flame, arcPts, W*0.0075, 6, true)

	// Auxiliary front reagent flasks plugged into the chassis.
	for i := 0; i < cfg.flasks; i++ {
		t := 0.5
		if cfg.flasks > 1 {
			t = float64(i) / float64(cfg.flasks-1)
		}
		fx := -W*0.26 + t*W*0.52
		fz := D * 0.30
		fSub := ms.fluidA
		if i%2 == 1 {
			fSub = ms.fluidB
		}
		mchmAddBeaker(ms.glass, fSub, ms.metal, fx, baseH, fz, min(W*0.044, H*0.075), H*0.22, 0.65, segs)
	}
}

// ============================================================================
// Preset 4: Wooden/metal test-tube rack, mortar & pestle, graduated cylinder
// ============================================================================

func mchmBuildRack(cfg mchmNormalizedOpts, rng *mchmRNG, ms *mchmMeshSet) {
	W := cfg.width * cfg.scale
	H := cfg.height * cfg.scale
	D := W * 0.52
	segs := cfg.segments
	tubeSegs := max(8, segs/2)

	// Bench mat grounded at Y = 0.
	matH := H * 0.022
	mchmAddBox(ms.stand, -W*0.50, 0, -D*0.50, W*0.50, matH, D*0.50)

	// Wooden/metal two-tier test-tube rack on the left/center.
	rackW := W * 0.56
	rackD := D * 0.34
	rackH := H * 0.44
	rackCX := -W * 0.16
	rackCZ := -D * 0.04
	plankH := H * 0.032

	// Lower base deck, middle shelf, upper collar bar, and side standards.
	mchmAddBox(ms.stand, rackCX-rackW*0.5, matH, rackCZ-rackD*0.5, rackCX+rackW*0.5, matH+plankH, rackCZ+rackD*0.5)
	mchmAddBox(ms.stand, rackCX-rackW*0.48, matH+rackH*0.48, rackCZ-rackD*0.42, rackCX+rackW*0.48, matH+rackH*0.48+plankH*0.8, rackCZ+rackD*0.42)
	mchmAddBox(ms.stand, rackCX-rackW*0.48, matH+rackH-plankH, rackCZ-rackD*0.42, rackCX+rackW*0.48, matH+rackH, rackCZ+rackD*0.42)
	for _, sx := range []float64{-0.48, 0.48} {
		mchmAddBox(ms.stand, rackCX+sx*rackW-W*0.015, matH+plankH, rackCZ-rackD*0.46, rackCX+sx*rackW+W*0.015, matH+rackH+H*0.02, rackCZ+rackD*0.46)
	}

	// Stoppered glass test tubes packed across the rack.
	tubeCount := cfg.tubes
	usableW := rackW * 0.80
	tubeR := min(usableW/(float64(tubeCount)*2.8), min(rackD*0.24, W*0.024))
	tubeH := H * 0.68
	for i := 0; i < tubeCount; i++ {
		t := 0.5
		if tubeCount > 1 {
			t = float64(i) / float64(tubeCount-1)
		}
		tx := rackCX - usableW*0.5 + t*usableW
		fSub := ms.fluidA
		if i%2 == 1 {
			fSub = ms.fluidB
		}
		// Metallic collar grommet at upper rail.
		mchmAddTorusOriented(ms.metal, mchmVec3{tx, matH + rackH, rackCZ}, mchmVec3{0, 1, 0}, tubeR*1.12, tubeR*0.18, tubeSegs, 4)
		fill := 0.32 + 0.46*rng.Float64()
		mchmAddTestTube(ms.glass, fSub, ms.metal, tx, matH+plankH*1.05, rackCZ, tubeR, tubeH, fill, tubeSegs)
	}

	// Tall graduated cylinder on the back-right reaching exact Y = H.
	cylX := W * 0.30
	cylZ := -D * 0.14
	cylBaseR := min(W*0.072, H*0.12)
	cylR := cylBaseR * 0.46
	mchmAddCylinderOriented(ms.stand,
		mchmVec3{cylX, matH, cylZ},
		mchmVec3{cylX, matH + H*0.036, cylZ},
		cylBaseR, cylBaseR*0.92, 6, 0, true, true, true)
	cylPts := []mchmProfilePt{
		{y: matH + H*0.036, r: cylR},
		{y: H * 0.96, r: cylR},
		{y: H, r: cylR * 1.15},
	}
	mchmAddLathe(ms.glass, cylX, cylZ, cylPts, segs, false, false)
	// Reagent inside graduated cylinder.
	mchmAddCylinderOriented(ms.fluidB,
		mchmVec3{cylX, matH + H*0.04, cylZ},
		mchmVec3{cylX, matH + H*0.64, cylZ},
		cylR*0.86, cylR*0.86, segs, 0, false, true, true)
	// Metal graduation rings.
	for g := 1; g <= 5; g++ {
		gy := matH + H*0.15*float64(g)
		mchmAddTorusOriented(ms.metal, mchmVec3{cylX, gy, cylZ}, mchmVec3{0, 1, 0}, cylR*1.02, cylR*0.05, segs, 4)
	}

	// Mortar & pestle with glowing crushed reagent powder in front-right.
	mortX := W * 0.28
	mortZ := D * 0.22
	mortR := min(W*0.095, H*0.16)
	mortH := H * 0.21
	mortPts := []mchmProfilePt{
		{y: matH, r: mortR * 0.62},
		{y: matH + mortH*0.18, r: mortR * 0.72},
		{y: matH + mortH*0.58, r: mortR},
		{y: matH + mortH, r: mortR * 1.05},
		{y: matH + mortH, r: mortR * 0.80},
		{y: matH + mortH*0.36, r: mortR * 0.56},
	}
	mchmAddLathe(ms.stand, mortX, mortZ, mortPts, segs, true, true)
	// Glowing reagent powder mound inside mortar.
	mchmAddSphere(ms.flame, mchmVec3{mortX, matH + mortH*0.42, mortZ}, mortR*0.46, 10, 6)
	// Angled pestle resting in mortar.
	mchmAddCylinderOriented(ms.metal,
		mchmVec3{mortX - mortR*0.12, matH + mortH*0.45, mortZ},
		mchmVec3{mortX + mortR*0.95, matH + mortH*1.55, mortZ - mortR*0.20},
		mortR*0.24, mortR*0.16, tubeSegs, 0, false, true, true)

	// Auxiliary reagent bottles/beakers along front-left.
	for i := 0; i < cfg.flasks; i++ {
		fx := -W*0.36 + float64(i)*(W*0.34/float64(max(1, cfg.flasks)))
		fz := D * 0.28
		fSub := ms.fluidA
		if i%2 == 1 {
			fSub = ms.fluidB
		}
		mchmAddBeaker(ms.glass, fSub, ms.metal, fx, matH, fz, min(W*0.044, H*0.075), H*0.20, 0.55, segs)
	}
}

// ============================================================================
// Preset 5: Sci-fi bio-synthesis bioreactor bench unit
// ============================================================================

func mchmBuildBioreactor(cfg mchmNormalizedOpts, rng *mchmRNG, ms *mchmMeshSet) {
	W := cfg.width * cfg.scale
	H := cfg.height * cfg.scale
	D := W * 0.58
	segs := cfg.segments
	tubeSegs := max(8, segs/2)

	// Sleek stainless-steel bench console grounded at Y = 0.
	baseH := H * 0.16
	mchmAddBox(ms.stand, -W*0.48, 0, -D*0.46, W*0.48, baseH, D*0.46)
	// Front digital readout housing & glowing telemetry screen.
	scrW := W * 0.34
	mchmAddBox(ms.stand, -scrW*0.55, baseH*0.18, D*0.46, scrW*0.55, baseH*0.88, D*0.50)
	mchmAddBox(ms.flame, -scrW*0.48, baseH*0.28, D*0.495, scrW*0.48, baseH*0.78, D*0.512)
	// Rotary stainless control knobs flanking the screen.
	for _, sx := range []float64{-1, 1} {
		kx := sx * (scrW * 0.76)
		mchmAddCylinderOriented(ms.metal,
			mchmVec3{kx, baseH * 0.52, D * 0.46},
			mchmVec3{kx, baseH * 0.52, D * 0.515},
			baseH*0.18, baseH*0.16, 12, 0, false, false, true)
	}

	// Central cylindrical borosilicate bio-culture vessel.
	vessX := -W * 0.06
	vessZ := -D * 0.04
	vessR := min(W*0.16, H*0.24)
	vessBotY := baseH + H*0.04
	vessTopY := H * 0.78

	// Machined bottom & top headplates.
	mchmAddCylinderOriented(ms.metal, mchmVec3{vessX, baseH, vessZ}, mchmVec3{vessX, vessBotY, vessZ}, vessR*1.12, vessR*1.12, segs, 0, false, false, true)
	mchmAddCylinderOriented(ms.metal, mchmVec3{vessX, vessTopY, vessZ}, mchmVec3{vessX, vessTopY + H*0.055, vessZ}, vessR*1.14, vessR*1.10, segs, 0, false, true, true)

	// Vessel glass cylinder wall.
	mchmAddCylinderOriented(ms.glass, mchmVec3{vessX, vessBotY, vessZ}, mchmVec3{vessX, vessTopY, vessZ}, vessR, vessR, segs, 0, false, false, false)

	// Glowing cyan bio-culture nutrient fluid A inside the vessel.
	fillY := vessBotY + (vessTopY-vessBotY)*(0.74+0.08*rng.Float64())
	mchmAddCylinderOriented(ms.fluidA, mchmVec3{vessX, vessBotY + H*0.01, vessZ}, mchmVec3{vessX, fillY, vessZ}, vessR*0.90, vessR*0.90, segs, 0, false, true, true)

	// Internal agitator shaft, dual Rushton impeller blades, and sparger ring.
	mchmAddCylinderOriented(ms.metal, mchmVec3{vessX, vessBotY + H*0.04, vessZ}, mchmVec3{vessX, vessTopY + H*0.05, vessZ}, vessR*0.08, vessR*0.08, tubeSegs, 0, false, true, false)
	for _, impFrac := range []float64{0.28, 0.56} {
		iy := vessBotY + (vessTopY-vessBotY)*impFrac
		mchmAddTorusOriented(ms.metal, mchmVec3{vessX, iy, vessZ}, mchmVec3{0, 1, 0}, vessR*0.36, vessR*0.045, tubeSegs, 6)
		for b := 0; b < 4; b++ {
			ba := float64(b) * 0.5 * math.Pi
			p0 := mchmVec3{vessX + vessR*0.10*math.Cos(ba), iy, vessZ + vessR*0.10*math.Sin(ba)}
			p1 := mchmVec3{vessX + vessR*0.52*math.Cos(ba), iy, vessZ + vessR*0.52*math.Sin(ba)}
			mchmAddCylinderOriented(ms.metal, p0, p1, vessR*0.05, vessR*0.05, 6, 0, false, false, true)
		}
	}

	// 4 vertical stainless tie-rods clamping the headplate.
	for k := 0; k < 4; k++ {
		ka := float64(k)*0.5*math.Pi + 0.25*math.Pi
		rx := vessX + vessR*1.08*math.Cos(ka)
		rz := vessZ + vessR*1.08*math.Sin(ka)
		mchmAddCylinderOriented(ms.metal, mchmVec3{rx, baseH, rz}, mchmVec3{rx, vessTopY + H*0.06, rz}, W*0.008, W*0.008, 8, 0, false, false, true)
	}

	// Top agitator motor tower reaching exact Y = H.
	mchmAddCylinderOriented(ms.stand,
		mchmVec3{vessX, vessTopY + H*0.055, vessZ},
		mchmVec3{vessX, H - H*0.03, vessZ},
		vessR*0.34, vessR*0.30, segs, 0, false, false, true)
	mchmAddCylinderOriented(ms.metal,
		mchmVec3{vessX, H - H*0.03, vessZ},
		mchmVec3{vessX, H, vessZ},
		vessR*0.26, vessR*0.22, segs, 0, false, false, true)
	// Status halo ring around motor cap.
	mchmAddTorusOriented(ms.flame, mchmVec3{vessX, H - H*0.04, vessZ}, mchmVec3{0, 1, 0}, vessR*0.32, H*0.012, segs, 6)

	// Auxiliary nutrient/buffer bottles on the right with curved peristaltic feed tubes.
	for i := 0; i < cfg.flasks; i++ {
		t := 0.5
		if cfg.flasks > 1 {
			t = float64(i) / float64(cfg.flasks-1)
		}
		bx := W * 0.28
		bz := -D*0.22 + t*D*0.44
		bR := min(W*0.058, H*0.095)
		bH := H * 0.30
		fSub := ms.fluidB
		if i%2 == 1 {
			fSub = ms.fluidA
		}
		mchmAddBeaker(ms.glass, fSub, ms.metal, bx, baseH, bz, bR, bH, 0.68, segs)
		// Bottle cap.
		mchmAddCylinderOriented(ms.stand, mchmVec3{bx, baseH + bH*0.95, bz}, mchmVec3{bx, baseH + bH*1.08, bz}, bR*0.56, bR*0.52, tubeSegs, 0, false, true, true)
	}

	// Peristaltic pump head + curved feed tubes (count driven by tubes) arcing into headplate ports.
	pumpX := W * 0.14
	pumpZ := D * 0.24
	mchmAddCylinderOriented(ms.metal, mchmVec3{pumpX, baseH, pumpZ}, mchmVec3{pumpX, baseH + H*0.11, pumpZ}, W*0.042, W*0.042, tubeSegs, 0, false, false, true)

	arcCount := min(cfg.tubes, 6)
	for i := 0; i < arcCount; i++ {
		frac := 0.5
		if arcCount > 1 {
			frac = float64(i) / float64(arcCount-1)
		}
		portAng := -0.45 + frac*0.90
		px := vessX + vessR*0.72*math.Cos(portAng)
		pz := vessZ + vessR*0.72*math.Sin(portAng)
		srcZ := -D*0.22 + frac*D*0.44
		tubePts := []mchmVec3{
			{W * 0.28, baseH + H*0.31, srcZ},
			{W * 0.22, H * (0.64 + 0.08*frac), srcZ * 0.7},
			{vessX + vessR*1.10, H * (0.86 + 0.04*frac), pz},
			{px, vessTopY + H*0.055, pz},
		}
		mchmAddTubePath(ms.glass, tubePts, W*0.0085, max(6, tubeSegs/2), true)
		fSub := ms.fluidB
		if i%2 == 1 {
			fSub = ms.fluidA
		}
		mchmAddTubePath(fSub, tubePts, W*0.005, max(6, tubeSegs/2), true)
	}
}

// ============================================================================
// Math, color, PRNG, and atomic file helpers
// ============================================================================

func mchmNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mchmRNG struct {
	state uint64
}

func mchmNewRNG(seed int64) *mchmRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mchmRNG{state: s}
}

func (r *mchmRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mchmRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mchmCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mchmCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mchmCleanZero(v[0]), mchmCleanZero(v[1]), mchmCleanZero(v[2])}
}

func mchmIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mchmParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mchmSRGBToLinear(float64(r) / 255.0),
		mchmSRGBToLinear(float64(g) / 255.0),
		mchmSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mchmSRGBToLinear(c float64) float64 {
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

func mchmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshchemistry-*.tmp")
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
