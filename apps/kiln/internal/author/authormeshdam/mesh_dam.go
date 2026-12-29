package authormeshdam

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
	mdamDefaultPreset     = "arch"
	mdamDefaultWidth      = 48.0
	mdamDefaultHeight     = 22.0
	mdamDefaultThickness  = 6.0
	mdamDefaultCurvature  = 0.32
	mdamDefaultSpillways  = 3
	mdamDefaultWaterLevel = 0.78
	mdamDefaultSegments   = 24
	mdamDefaultSeed       = int64(1)

	mdamMinSpillways  = 1
	mdamMaxSpillways  = 12
	mdamMinWaterLevel = 0.10
	mdamMaxWaterLevel = 0.98
	mdamMinSegments   = 8
	mdamMaxSegments   = 64
)

// MeshDamOptions configures BuildDam and WriteDamGLB.
type MeshDamOptions struct {
	Preset        string
	Width         float64
	Height        float64
	Thickness     float64
	Curvature     float64
	Spillways     int
	WaterLevel    float64
	Segments      int
	Seed          int64
	ConcreteColor string
	SteelColor    string
	WaterColor    string
	FoamColor     string
}

// DefaultMeshDamOptions returns the default procedural dam megastructure options.
func DefaultMeshDamOptions() MeshDamOptions {
	return MeshDamOptions{
		Preset:        mdamDefaultPreset,
		Width:         mdamDefaultWidth,
		Height:        mdamDefaultHeight,
		Thickness:     mdamDefaultThickness,
		Curvature:     mdamDefaultCurvature,
		Spillways:     mdamDefaultSpillways,
		WaterLevel:    mdamDefaultWaterLevel,
		Segments:      mdamDefaultSegments,
		Seed:          mdamDefaultSeed,
		ConcreteColor: "",
		SteelColor:    "",
		WaterColor:    "",
		FoamColor:     "",
	}
}

// MeshDamReport summarizes a BuildDam or WriteDamGLB run.
type MeshDamReport struct {
	Output        string     `json:"output,omitempty"`
	Preset        string     `json:"preset"`
	Width         float64    `json:"width"`
	Height        float64    `json:"height"`
	Thickness     float64    `json:"thickness"`
	Curvature     float64    `json:"curvature"`
	Spillways     int        `json:"spillways"`
	WaterLevel    float64    `json:"waterLevel"`
	Segments      int        `json:"segments"`
	Seed          int64      `json:"seed"`
	ConcreteColor string     `json:"concreteColor"`
	SteelColor    string     `json:"steelColor"`
	WaterColor    string     `json:"waterColor"`
	FoamColor     string     `json:"foamColor"`
	Vertices      int        `json:"vertices"`
	Triangles     int        `json:"triangles"`
	Submeshes     int        `json:"submeshes"`
	BoundsMin     [3]float64 `json:"boundsMin"`
	BoundsMax     [3]float64 `json:"boundsMax"`
}

type mdamNormalizedOpts struct {
	preset           string
	width            float64
	height           float64
	thickness        float64
	curvature        float64
	spillways        int
	waterLevel       float64
	segments         int
	seed             int64
	concreteColorHex string
	concreteColor    [3]float64
	steelColorHex    string
	steelColor       [3]float64
	waterColorHex    string
	waterColor       [3]float64
	foamColorHex     string
	foamColor        [3]float64
}

func mdamDefaultPalette(preset string) (concrete, steel, water, foam string) {
	switch preset {
	case "gravity":
		return "#929089", "#46505a", "#1c5e78", "#dcedf5"
	case "weir":
		return "#7b7569", "#524234", "#27625c", "#d6ebe8"
	case "timber":
		return "#7a5232", "#473c33", "#265f66", "#d8ecf0"
	case "scifi":
		return "#48505a", "#2c333c", "#124c72", "#2be4ff"
	default: // arch
		return "#a3a097", "#48525c", "#1a617d", "#dff0f7"
	}
}

func mdamNormalizeOptions(opts MeshDamOptions) (mdamNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mdamDefaultPreset
	}
	switch preset {
	case "arch", "gravity", "weir", "timber", "scifi":
	default:
		return mdamNormalizedOpts{}, fmt.Errorf("gen mesh dam: unsupported preset %q (want arch, gravity, weir, timber, or scifi)", opts.Preset)
	}

	if !mdamIsFinite(opts.Width) || opts.Width <= 0 {
		return mdamNormalizedOpts{}, fmt.Errorf("gen mesh dam: width must be finite and > 0, got %v", opts.Width)
	}
	if !mdamIsFinite(opts.Height) || opts.Height <= 0 {
		return mdamNormalizedOpts{}, fmt.Errorf("gen mesh dam: height must be finite and > 0, got %v", opts.Height)
	}
	if !mdamIsFinite(opts.Thickness) || opts.Thickness <= 0 {
		return mdamNormalizedOpts{}, fmt.Errorf("gen mesh dam: thickness must be finite and > 0, got %v", opts.Thickness)
	}
	if !mdamIsFinite(opts.Curvature) || opts.Curvature < 0 || opts.Curvature > 1 {
		return mdamNormalizedOpts{}, fmt.Errorf("gen mesh dam: curvature must be in [0, 1], got %v", opts.Curvature)
	}
	if opts.Spillways < mdamMinSpillways || opts.Spillways > mdamMaxSpillways {
		return mdamNormalizedOpts{}, fmt.Errorf("gen mesh dam: spillways must be in [%d, %d], got %d", mdamMinSpillways, mdamMaxSpillways, opts.Spillways)
	}
	if !mdamIsFinite(opts.WaterLevel) || opts.WaterLevel < mdamMinWaterLevel || opts.WaterLevel > mdamMaxWaterLevel {
		return mdamNormalizedOpts{}, fmt.Errorf("gen mesh dam: water-level must be in [%.2f, %.2f], got %v", mdamMinWaterLevel, mdamMaxWaterLevel, opts.WaterLevel)
	}
	if opts.Segments < mdamMinSegments || opts.Segments > mdamMaxSegments {
		return mdamNormalizedOpts{}, fmt.Errorf("gen mesh dam: segments must be in [%d, %d], got %d", mdamMinSegments, mdamMaxSegments, opts.Segments)
	}

	defConcrete, defSteel, defWater, defFoam := mdamDefaultPalette(preset)

	rawConcrete := strings.TrimSpace(opts.ConcreteColor)
	if rawConcrete == "" {
		rawConcrete = defConcrete
	}
	concreteRGB, err := mdamParseHexRGBLinear(rawConcrete)
	if err != nil {
		return mdamNormalizedOpts{}, diag.Usagef("-concrete-color: %v", err)
	}

	rawSteel := strings.TrimSpace(opts.SteelColor)
	if rawSteel == "" {
		rawSteel = defSteel
	}
	steelRGB, err := mdamParseHexRGBLinear(rawSteel)
	if err != nil {
		return mdamNormalizedOpts{}, diag.Usagef("-steel-color: %v", err)
	}

	rawWater := strings.TrimSpace(opts.WaterColor)
	if rawWater == "" {
		rawWater = defWater
	}
	waterRGB, err := mdamParseHexRGBLinear(rawWater)
	if err != nil {
		return mdamNormalizedOpts{}, diag.Usagef("-water-color: %v", err)
	}

	rawFoam := strings.TrimSpace(opts.FoamColor)
	if rawFoam == "" {
		rawFoam = defFoam
	}
	foamRGB, err := mdamParseHexRGBLinear(rawFoam)
	if err != nil {
		return mdamNormalizedOpts{}, diag.Usagef("-foam-color: %v", err)
	}

	return mdamNormalizedOpts{
		preset:           preset,
		width:            opts.Width,
		height:           opts.Height,
		thickness:        opts.Thickness,
		curvature:        opts.Curvature,
		spillways:        opts.Spillways,
		waterLevel:       opts.WaterLevel,
		segments:         opts.Segments,
		seed:             opts.Seed,
		concreteColorHex: strings.ToLower(rawConcrete),
		concreteColor:    concreteRGB,
		steelColorHex:    strings.ToLower(rawSteel),
		steelColor:       steelRGB,
		waterColorHex:    strings.ToLower(rawWater),
		waterColor:       waterRGB,
		foamColorHex:     strings.ToLower(rawFoam),
		foamColor:        foamRGB,
	}, nil
}

// BuildDam constructs a deterministic procedural dam megastructure model.
func BuildDam(opts MeshDamOptions) (*scenemodel.Built, MeshDamReport, error) {
	cfg, err := mdamNormalizeOptions(opts)
	if err != nil {
		return nil, MeshDamReport{}, err
	}

	wall := &mdamSubmesh{}
	steel := &mdamSubmesh{}
	water := &mdamSubmesh{}
	foam := &mdamSubmesh{}
	rng := mdamNewRNG(cfg.seed)

	switch cfg.preset {
	case "arch":
		mdamBuildArch(cfg, rng, wall, steel, water, foam)
	case "gravity":
		mdamBuildGravity(cfg, rng, wall, steel, water, foam)
	case "weir":
		mdamBuildWeir(cfg, rng, wall, steel, water, foam)
	case "timber":
		mdamBuildTimber(cfg, rng, wall, steel, water, foam)
	case "scifi":
		mdamBuildSciFi(cfg, rng, wall, steel, water, foam)
	}

	wallMat, steelMat, waterMat, foamMat := mdamBuildMaterials(cfg)

	parts := make([]scenemodel.Part, 0, 4)
	appendPart := func(m *mdamSubmesh, mat scenemodel.Material) {
		if len(m.positions) == 0 {
			return
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: m.positions,
				Normals:   m.normals,
				UVs:       m.uvs,
				Indices:   authorwinding.FaceOutward(m.positions, m.normals, m.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
	}
	appendPart(wall, wallMat)
	appendPart(steel, steelMat)
	appendPart(water, waterMat)
	appendPart(foam, foamMat)

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("dam")
	if err := root.AddChild(node); err != nil {
		return nil, MeshDamReport{}, fmt.Errorf("gen mesh dam: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dam": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "dam",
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

	rep := MeshDamReport{
		Preset:        cfg.preset,
		Width:         cfg.width,
		Height:        cfg.height,
		Thickness:     cfg.thickness,
		Curvature:     cfg.curvature,
		Spillways:     cfg.spillways,
		WaterLevel:    cfg.waterLevel,
		Segments:      cfg.segments,
		Seed:          cfg.seed,
		ConcreteColor: cfg.concreteColorHex,
		SteelColor:    cfg.steelColorHex,
		WaterColor:    cfg.waterColorHex,
		FoamColor:     cfg.foamColorHex,
		Vertices:      totalVerts,
		Triangles:     totalTris,
		Submeshes:     len(parts),
		BoundsMin:     mdamCleanVec3(bMin),
		BoundsMax:     mdamCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteDamGLB generates a procedural dam megastructure and writes it atomically to outPath.
func WriteDamGLB(outPath string, opts MeshDamOptions) (MeshDamReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshDamReport{}, errors.New("gen mesh dam: output path is required")
	}

	built, rep, err := BuildDam(opts)
	if err != nil {
		return MeshDamReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshDamReport{}, fmt.Errorf("gen mesh dam: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshDamReport{}, fmt.Errorf("gen mesh dam: mkdir: %w", err)
	}
	if err := mdamWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshDamReport{}, fmt.Errorf("gen mesh dam: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mdamBuildMaterials(cfg mdamNormalizedOpts) (scenemodel.Material, scenemodel.Material, scenemodel.Material, scenemodel.Material) {
	wallRough, wallMetal := float32(0.82), float32(0.04)
	steelRough, steelMetal := float32(0.38), float32(0.82)
	waterRough, waterMetal := float32(0.08), float32(0.12)
	foamRough, foamMetal := float32(0.55), float32(0.02)
	var foamEmissive math3d.Vec3

	switch cfg.preset {
	case "weir":
		wallRough, wallMetal = 0.88, 0.03
		steelRough, steelMetal = 0.56, 0.45
	case "timber":
		wallRough, wallMetal = 0.86, 0.02
		steelRough, steelMetal = 0.60, 0.35
	case "scifi":
		wallRough, wallMetal = 0.42, 0.62
		steelRough, steelMetal = 0.28, 0.88
		foamRough, foamMetal = 0.20, 0.15
		foamEmissive = math3d.Vec3{
			X: float32(cfg.foamColor[0] * 1.4),
			Y: float32(cfg.foamColor[1] * 1.4),
			Z: float32(cfg.foamColor[2] * 1.4),
		}
	}

	wallMat := scenemodel.Material{
		Name: "dam_wall",
		BaseColor: math3d.Vec4{
			X: float32(cfg.concreteColor[0]),
			Y: float32(cfg.concreteColor[1]),
			Z: float32(cfg.concreteColor[2]),
			W: 1.0,
		},
		Roughness: wallRough,
		Metallic:  wallMetal,
	}
	steelMat := scenemodel.Material{
		Name: "dam_steel",
		BaseColor: math3d.Vec4{
			X: float32(cfg.steelColor[0]),
			Y: float32(cfg.steelColor[1]),
			Z: float32(cfg.steelColor[2]),
			W: 1.0,
		},
		Roughness: steelRough,
		Metallic:  steelMetal,
	}
	waterMat := scenemodel.Material{
		Name:        "dam_water",
		DoubleSided: true,
		BaseColor: math3d.Vec4{
			X: float32(cfg.waterColor[0]),
			Y: float32(cfg.waterColor[1]),
			Z: float32(cfg.waterColor[2]),
			W: 1.0,
		},
		Roughness: waterRough,
		Metallic:  waterMetal,
	}
	foamMat := scenemodel.Material{
		Name: "dam_foam",
		BaseColor: math3d.Vec4{
			X: float32(cfg.foamColor[0]),
			Y: float32(cfg.foamColor[1]),
			Z: float32(cfg.foamColor[2]),
			W: 1.0,
		},
		Roughness: foamRough,
		Metallic:  foamMetal,
		Emissive:  foamEmissive,
	}
	return wallMat, steelMat, waterMat, foamMat
}

// mdamSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mdamSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mdamSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mdamNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mdamSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mdamVec3 struct {
	x, y, z float64
}

func mdamAdd(a, b mdamVec3) mdamVec3 { return mdamVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mdamSub(a, b mdamVec3) mdamVec3 { return mdamVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mdamScale(a mdamVec3, s float64) mdamVec3 { return mdamVec3{a.x * s, a.y * s, a.z * s} }

func mdamCross(a, b mdamVec3) mdamVec3 {
	return mdamVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mdamUnit(a mdamVec3) mdamVec3 {
	nx, ny, nz := mdamNormalize3(a.x, a.y, a.z)
	return mdamVec3{nx, ny, nz}
}

func mdamOrthoBasis(axis mdamVec3) (mdamVec3, mdamVec3, mdamVec3) {
	w := mdamUnit(axis)
	ref := mdamVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mdamVec3{1, 0, 0}
	}
	u := mdamUnit(mdamCross(ref, w))
	v := mdamUnit(mdamCross(w, u))
	return u, v, w
}

// mdamAddQuad adds a flat-shaded CCW quad (a, b, c, d) with outward normal (b-a) x (c-a).
func mdamAddQuad(m *mdamSubmesh, a, b, c, d mdamVec3, ua, va, ub, vb, uc, vc, ud, vd float64) {
	n := mdamUnit(mdamCross(mdamSub(b, a), mdamSub(c, a)))
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, ua, va)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, ub, vb)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, uc, vc)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, ud, vd)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

// mdamAddBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mdamAddBox(m *mdamSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	mdamAddOrientedBox(m, mdamVec3{cx, cy, cz}, mdamVec3{1, 0, 0}, mdamVec3{0, 1, 0}, mdamVec3{0, 0, 1}, sx, sy, sz)
}

// mdamAddOrientedBox adds a box centered at center with orthonormal axes (xAxis, yAxis, zAxis) and sizes (sx, sy, sz).
func mdamAddOrientedBox(m *mdamSubmesh, center, xAxis, yAxis, zAxis mdamVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(dx, dy, dz float64) mdamVec3 {
		return mdamAdd(center, mdamAdd(mdamAdd(mdamScale(xAxis, dx), mdamScale(yAxis, dy)), mdamScale(zAxis, dz)))
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(+hx, -hy, -hz)
	p110 := pt(+hx, +hy, -hz)
	p010 := pt(-hx, +hy, -hz)
	p001 := pt(-hx, -hy, +hz)
	p101 := pt(+hx, -hy, +hz)
	p111 := pt(+hx, +hy, +hz)
	p011 := pt(-hx, +hy, +hz)

	// +Z face
	mdamAddQuad(m, p001, p101, p111, p011, 0, 0, sx, 0, sx, sy, 0, sy)
	// -Z face
	mdamAddQuad(m, p100, p000, p010, p110, 0, 0, sx, 0, sx, sy, 0, sy)
	// +X face
	mdamAddQuad(m, p101, p100, p110, p111, 0, 0, sz, 0, sz, sy, 0, sy)
	// -X face
	mdamAddQuad(m, p000, p001, p011, p010, 0, 0, sz, 0, sz, sy, 0, sy)
	// +Y face
	mdamAddQuad(m, p011, p111, p110, p010, 0, 0, sx, 0, sx, sz, 0, sz)
	// -Y face
	mdamAddQuad(m, p000, p100, p101, p001, 0, 0, sx, 0, sx, sz, 0, sz)
}

// mdamAddCylinderOriented adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mdamAddCylinderOriented(m *mdamSubmesh, p0, p1 mdamVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mdamSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mdamOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mdamVec3, rad, angle float64) mdamVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mdamAdd(base, mdamAdd(mdamScale(uAxis, rad*c), mdamScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mdamVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mdamAdd(mdamScale(uAxis, c), mdamScale(vAxis, s))
		return mdamUnit(mdamAdd(mdamScale(radDir, nr), mdamScale(wAxis, nw)))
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
		nStart := mdamScale(wAxis, -1)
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

// mdamSpineSample represents a point and local tangent/normal frame along the dam span (u in [0, 1]).
// tangent points roughly along +X; normal points downstream (roughly along +Z).
type mdamSpineSample struct {
	x, z    float64
	tangent mdamVec3
	normal  mdamVec3
}

// mdamEvalArchSpine evaluates a parabolic arch curving upstream (-Z) at center and meeting abutments at ±W/2.
func mdamEvalArchSpine(u, width, bow float64) mdamSpineSample {
	s := u*2.0 - 1.0 // [-1, 1]
	x := s * (width * 0.5)
	// Center (s=0) bows upstream to -bow; ends (s=±1) sit at z=0.
	z := -bow * (1.0 - s*s)
	dxds := width * 0.5
	dzds := 2.0 * bow * s
	tang := mdamUnit(mdamVec3{dxds, 0, dzds})
	// Downstream normal (+Z side): (-tang.z, 0, tang.x).
	norm := mdamUnit(mdamVec3{-tang.z, 0, tang.x})
	return mdamSpineSample{x: x, z: z, tangent: tang, normal: norm}
}

// mdamAddSweptWall builds a solid, watertight battered dam wall swept along a spine.
// profileFn(v) for v in [0,1] (0=base Y=0, 1=crest Y=H) returns (y, zUp, zDown) offsets along the spine normal
// where zUp <= 0 is the upstream face offset and zDown >= 0 is the downstream face offset.
func mdamAddSweptWall(
	m *mdamSubmesh,
	segs int,
	vSteps int,
	spineFn func(u float64) mdamSpineSample,
	profileFn func(u, v float64) (y, zUp, zDown float64),
) {
	if segs < 1 || vSteps < 1 {
		return
	}
	upGrid := make([][]mdamVec3, segs+1)
	dnGrid := make([][]mdamVec3, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		sp := spineFn(u)
		upGrid[i] = make([]mdamVec3, vSteps+1)
		dnGrid[i] = make([]mdamVec3, vSteps+1)
		for j := 0; j <= vSteps; j++ {
			v := float64(j) / float64(vSteps)
			y, zUp, zDown := profileFn(u, v)
			base := mdamVec3{sp.x, y, sp.z}
			upGrid[i][j] = mdamAdd(base, mdamScale(sp.normal, zUp))
			dnGrid[i][j] = mdamAdd(base, mdamScale(sp.normal, zDown))
		}
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		for j := 0; j < vSteps; j++ {
			v0 := float64(j) / float64(vSteps)
			v1 := float64(j+1) / float64(vSteps)
			// Downstream face (+normal): CCW viewed from +Z is (i,j) -> (i+1,j) -> (i+1,j+1) -> (i,j+1).
			mdamAddQuad(m, dnGrid[i][j], dnGrid[i+1][j], dnGrid[i+1][j+1], dnGrid[i][j+1],
				u0*4, v0*2, u1*4, v0*2, u1*4, v1*2, u0*4, v1*2)
			// Upstream face (-normal): CCW viewed from -Z is (i+1,j) -> (i,j) -> (i,j+1) -> (i+1,j+1).
			mdamAddQuad(m, upGrid[i+1][j], upGrid[i][j], upGrid[i][j+1], upGrid[i+1][j+1],
				u1*4, v0*2, u0*4, v0*2, u0*4, v1*2, u1*4, v1*2)
		}
		// Top crest (+Y): CCW viewed from +Y is dn(i,top) -> dn(i+1,top) -> up(i+1,top) -> up(i,top).
		mdamAddQuad(m, dnGrid[i][vSteps], dnGrid[i+1][vSteps], upGrid[i+1][vSteps], upGrid[i][vSteps],
			u0*4, 0, u1*4, 0, u1*4, 1, u0*4, 1)
		// Bottom base (-Y): CCW viewed from -Y is up(i,0) -> up(i+1,0) -> dn(i+1,0) -> dn(i,0).
		mdamAddQuad(m, upGrid[i][0], upGrid[i+1][0], dnGrid[i+1][0], dnGrid[i][0],
			u0*4, 0, u1*4, 0, u1*4, 1, u0*4, 1)
	}

	// Left (-X, i=0) and right (+X, i=segs) end caps.
	for j := 0; j < vSteps; j++ {
		v0 := float64(j) / float64(vSteps)
		v1 := float64(j+1) / float64(vSteps)
		mdamAddQuad(m, upGrid[0][j], dnGrid[0][j], dnGrid[0][j+1], upGrid[0][j+1],
			0, v0, 1, v0, 1, v1, 0, v1)
		mdamAddQuad(m, dnGrid[segs][j], upGrid[segs][j], upGrid[segs][j+1], dnGrid[segs][j+1],
			0, v0, 1, v0, 1, v1, 0, v1)
	}
}

// mdamAddReservoirAndTailrace adds an upstream reservoir surface (at waterY) and a downstream tailrace river slab.
func mdamAddReservoirAndTailrace(
	water *mdamSubmesh,
	segs int,
	width, waterY, upDepth, dnStartZ, dnDepth, tailY float64,
	spineFn func(u float64) mdamSpineSample,
	upOffsetFn func(u float64) float64,
	rng *mdamRNG,
) {
	halfW := width * 0.48
	// Upstream reservoir: grid from u=0..1, k=0..3 extending upstream to -upDepth.
	kSteps := 3
	upPts := make([][]mdamVec3, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		sp := spineFn(u)
		zNear := sp.z + sp.normal.z*upOffsetFn(u)
		zFar := zNear - upDepth
		upPts[i] = make([]mdamVec3, kSteps+1)
		for k := 0; k <= kSteps; k++ {
			t := float64(k) / float64(kSteps)
			z := zNear + (zFar-zNear)*t
			ripple := 0.0
			if k > 0 && k < kSteps && i > 0 && i < segs {
				ripple = (rng.Float64() - 0.5) * 0.08
			}
			upPts[i][k] = mdamVec3{sp.x, waterY + ripple, z}
		}
	}
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		for k := 0; k < kSteps; k++ {
			t0 := float64(k) / float64(kSteps)
			t1 := float64(k+1) / float64(kSteps)
			// Top surface (+Y normal): (i,k) -> (i+1,k) -> (i+1,k+1) -> (i,k+1) since z decreases with k.
			mdamAddQuad(water, upPts[i][k], upPts[i+1][k], upPts[i+1][k+1], upPts[i][k+1],
				u0*3, t0*2, u1*3, t0*2, u1*3, t1*2, u0*3, t1*2)
		}
	}
	// Thin front/side water skirt on upstream back edge so reservoir reads as a clean volume.
	for i := 0; i < segs; i++ {
		a := upPts[i][kSteps]
		b := upPts[i+1][kSteps]
		a0 := mdamVec3{a.x, 0, a.z}
		b0 := mdamVec3{b.x, 0, b.z}
		mdamAddQuad(water, b0, a0, a, b, 0, 0, 1, 0, 1, 1, 0, 1)
	}

	// Downstream tailrace river basin.
	mdamAddBox(water, 0, tailY*0.5, dnStartZ+dnDepth*0.5, halfW*2.0, tailY, dnDepth)
}

// mdamAddSpillwayCascade adds a curved cascading water sheet from crest down into the tailrace plus aerated foam cushions.
func mdamAddSpillwayCascade(
	water, foam *mdamSubmesh,
	centerX, startZ, endZ, startY, endY, chuteWidth float64,
	steps int,
	rng *mdamRNG,
) {
	if steps < 4 {
		steps = 4
	}
	hw := chuteWidth * 0.5
	for s := 0; s < steps; s++ {
		t0 := float64(s) / float64(steps)
		t1 := float64(s+1) / float64(steps)
		// Smooth parabolic waterfall profile.
		z0 := startZ + (endZ-startZ)*t0
		z1 := startZ + (endZ-startZ)*t1
		y0 := startY - (startY-endY)*(t0*t0*0.65+t0*0.35)
		y1 := startY - (startY-endY)*(t1*t1*0.65+t1*0.35)

		a := mdamVec3{centerX - hw, y0, z0}
		b := mdamVec3{centerX + hw, y0, z0}
		c := mdamVec3{centerX + hw, y1, z1}
		d := mdamVec3{centerX - hw, y1, z1}
		// Outward normal points +Y / +Z: (d -> c -> b -> a) has (c-d)x(b-d) = (+X)x(up/-Z) = +Y/+Z.
		mdamAddQuad(water, d, c, b, a, 0, t1*3, 1, t1*3, 1, t0*3, 0, t0*3)
	}

	// Aerated plunge-pool foam pillows at the base of the cascade.
	foamCount := 4
	for k := 0; k < foamCount; k++ {
		frac := (float64(k)+0.5)/float64(foamCount) - 0.5
		fx := centerX + frac*chuteWidth*0.95 + (rng.Float64()-0.5)*chuteWidth*0.12
		fz := endZ + 0.35*chuteWidth*(0.4+rng.Float64()*0.8)
		r := chuteWidth * (0.20 + rng.Float64()*0.10)
		h := math.Max(0.25, endY*0.55+r*0.45)
		mdamAddBox(foam, fx, endY+h*0.35, fz, r*1.7, h*0.7, r*1.5)
	}
	// Whitewater streak along the lower third of the cascade.
	mdamAddBox(foam, centerX, endY+(startY-endY)*0.12, startZ+(endZ-startZ)*0.86, chuteWidth*0.82, 0.35, (endZ-startZ)*0.22)
}

// mdamBuildArch builds a Hoover-style curved concrete arch dam with crest roadway, parapets,
// lamp posts, twin upstream intake towers, downstream powerhouse, and arched spillway chutes.
func mdamBuildArch(cfg mdamNormalizedOpts, rng *mdamRNG, wall, steel, water, foam *mdamSubmesh) {
	W, H, T := cfg.width, cfg.height, cfg.thickness
	bow := cfg.curvature * W * 0.28
	spineFn := func(u float64) mdamSpineSample {
		return mdamEvalArchSpine(u, W, bow)
	}

	// Main curved arch wall: vertical upstream face, curved battered downstream face.
	profileFn := func(u, v float64) (y, zUp, zDown float64) {
		y = v * H
		// Base is ~1.75x thicker than crest; smooth concave taper.
		taper := 1.0 - v
		zUp = -T * (0.45 + 0.15*taper)
		zDown = T * (0.55 + 0.95*taper*taper + 0.25*taper)
		return y, zUp, zDown
	}
	mdamAddSweptWall(wall, cfg.segments, 6, spineFn, profileFn)

	// Canyon abutment wing walls anchored at both ends (±W/2).
	abutW := W * 0.11
	abutD := T * 2.4
	for _, sign := range []float64{-1, 1} {
		ax := sign * (W*0.5 + abutW*0.35)
		mdamAddBox(wall, ax, H*0.52, 0.15*T, abutW, H*1.04, abutD)
		// Stepped rock-cut buttress shoulder.
		mdamAddBox(wall, ax+sign*abutW*0.35, H*0.32, 0.25*T, abutW*0.7, H*0.64, abutD*1.15)
	}

	// Vertical Art-Deco expansion ribs along the downstream face.
	ribCount := cfg.spillways + 4
	for i := 1; i < ribCount; i++ {
		u := float64(i) / float64(ribCount)
		sp := spineFn(u)
		ribW := math.Max(0.45, T*0.14)
		ribD := T * 0.22
		for j := 0; j < 4; j++ {
			v0 := float64(j) / 4.0
			v1 := float64(j+1) / 4.0
			vm := 0.5 * (v0 + v1)
			ym, _, zDn := profileFn(u, vm)
			pos := mdamAdd(mdamVec3{sp.x, ym, sp.z}, mdamScale(sp.normal, zDn+ribD*0.35))
			mdamAddOrientedBox(wall, pos, sp.tangent, mdamVec3{0, 1, 0}, sp.normal, ribW, H*0.25, ribD)
		}
	}

	// Upper cantilevered roadway deck + inner/outer parapets + steel guardrails + lamp posts.
	deckH := math.Max(0.55, H*0.032)
	parapetH := math.Max(1.0, H*0.052)
	parapetT := math.Max(0.32, T*0.07)
	deckUp := -T * 0.58
	deckDn := T * 0.72
	deckProfile := func(u, v float64) (y, zUp, zDown float64) {
		return H + v*deckH, deckUp, deckDn
	}
	mdamAddSweptWall(wall, cfg.segments, 1, spineFn, deckProfile)

	// Upstream and downstream concrete parapets along the roadway.
	mdamAddSweptWall(wall, cfg.segments, 1, spineFn, func(u, v float64) (float64, float64, float64) {
		return H + deckH + v*parapetH, deckUp, deckUp + parapetT
	})
	mdamAddSweptWall(wall, cfg.segments, 1, spineFn, func(u, v float64) (float64, float64, float64) {
		return H + deckH + v*parapetH, deckDn - parapetT, deckDn
	})
	// Steel top handrails on both parapets.
	railH := parapetH * 0.28
	mdamAddSweptWall(steel, cfg.segments, 1, spineFn, func(u, v float64) (float64, float64, float64) {
		return H + deckH + parapetH + v*railH, deckUp + parapetT*0.25, deckUp + parapetT*0.75
	})
	mdamAddSweptWall(steel, cfg.segments, 1, spineFn, func(u, v float64) (float64, float64, float64) {
		return H + deckH + parapetH + v*railH, deckDn - parapetT*0.75, deckDn - parapetT*0.25
	})

	// Art-Deco steel lamp posts along the curved crest.
	lampCount := 6
	if W > 60 {
		lampCount = 8
	}
	lampH := math.Max(2.2, H*0.13)
	for i := 0; i < lampCount; i++ {
		u := 0.10 + 0.80*float64(i)/float64(lampCount-1)
		sp := spineFn(u)
		for _, off := range []float64{deckUp + parapetT*0.5, deckDn - parapetT*0.5} {
			base := mdamAdd(mdamVec3{sp.x, H + deckH + parapetH, sp.z}, mdamScale(sp.normal, off))
			top := mdamVec3{base.x, base.y + lampH, base.z}
			mdamAddCylinderOriented(steel, base, top, 0.14, 0.09, 8, 0, false, false, true)
			// Lamp head luminaire.
			mdamAddBox(foam, top.x, top.y+0.18, top.z, 0.36, 0.32, 0.36)
		}
	}

	// Twin cylindrical intake towers rising on the upstream face (-Z) with pedestrian walkways.
	towerR := math.Max(1.4, T*0.28)
	towerH := H + deckH + parapetH + math.Max(2.8, H*0.16)
	for _, u := range []float64{0.32, 0.68} {
		sp := spineFn(u)
		tPos := mdamAdd(mdamVec3{sp.x, 0, sp.z}, mdamScale(sp.normal, deckUp-towerR*1.45))
		mdamAddCylinderOriented(wall, mdamVec3{tPos.x, 0, tPos.z}, mdamVec3{tPos.x, towerH * 0.90, tPos.z}, towerR*1.12, towerR*0.92, 12, 0, false, true, true)
		// Steel intake lantern crown & cap.
		mdamAddCylinderOriented(steel, mdamVec3{tPos.x, towerH * 0.90, tPos.z}, mdamVec3{tPos.x, towerH, tPos.z}, towerR*0.86, towerR*0.72, 12, 0, false, false, true)
		mdamAddCylinderOriented(steel, mdamVec3{tPos.x, towerH, tPos.z}, mdamVec3{tPos.x, towerH + towerR*0.55, tPos.z}, towerR*0.72, 0.08, 12, 0, false, false, true)
		// Access bridge connecting tower to roadway crest.
		brMid := mdamAdd(mdamVec3{sp.x, H + deckH*0.5, sp.z}, mdamScale(sp.normal, deckUp-towerR*0.72))
		mdamAddOrientedBox(wall, brMid, sp.tangent, mdamVec3{0, 1, 0}, sp.normal, towerR*0.95, deckH, towerR*1.5)
	}

	// Downstream hydroelectric powerhouse hall at the base of the arch.
	phW := W * 0.44
	phH := H * 0.30
	phD := T * 1.15
	_, _, baseDn := profileFn(0.5, 0)
	spMid := spineFn(0.5)
	phZ := spMid.z + baseDn + phD*0.55
	mdamAddBox(wall, 0, phH*0.5, phZ, phW, phH, phD)
	// Powerhouse roof cornice & steel turbine bay doors.
	mdamAddBox(wall, 0, phH+0.35, phZ, phW*1.03, 0.7, phD*1.04)
	bayDoors := 4
	for i := 0; i < bayDoors; i++ {
		bx := -phW*0.36 + phW*0.72*float64(i)/float64(bayDoors-1)
		mdamAddBox(steel, bx, phH*0.42, phZ+phD*0.51, phW*0.12, phH*0.62, 0.25)
	}

	// Upstream reservoir & downstream tailrace water.
	waterY := H * cfg.waterLevel
	tailY := math.Max(0.8, H*0.07)
	upDepth := math.Max(T*3.0, W*0.28)
	dnStartZ := phZ + phD*0.45
	dnDepth := math.Max(T*2.8, W*0.24)
	mdamAddReservoirAndTailrace(water, cfg.segments, W, waterY, upDepth, dnStartZ, dnDepth, tailY,
		spineFn, func(u float64) float64 { return -T * 0.48 }, rng)

	// Arched spillway chutes with radial steel gates and cascading water.
	chuteSpan := W * 0.56
	chuteW := math.Min(chuteSpan/float64(cfg.spillways)*0.68, T*0.95)
	for i := 0; i < cfg.spillways; i++ {
		frac := 0.5
		if cfg.spillways > 1 {
			frac = float64(i) / float64(cfg.spillways-1)
		}
		u := 0.22 + 0.56*frac
		sp := spineFn(u)
		_, _, crestDn := profileFn(u, 0.92)
		startZ := sp.z + crestDn
		endZ := dnStartZ + 0.6
		// Concrete spillway chute cheek walls.
		for _, side := range []float64{-1, 1} {
			cx := sp.x + side*(chuteW*0.5+0.25)
			mdamAddBox(wall, cx, H*0.46, 0.5*(startZ+endZ), 0.5, H*0.88, math.Abs(endZ-startZ)*0.75)
		}
		// Steel radial Tainter sluice gate at the spillway lip.
		gateY := math.Min(H*0.88, waterY+0.6)
		mdamAddBox(steel, sp.x, gateY, startZ+0.35, chuteW*0.96, H*0.16, 0.55)
		// Cascading spillway water & aerated foam plunge pool.
		mdamAddSpillwayCascade(water, foam, sp.x, startZ+0.4, endZ+1.2, math.Min(waterY, H*0.88), tailY, chuteW*0.90, 8, rng)
	}
}

// mdamBuildGravity builds a straight battered concrete gravity dam with segmented sluice gates,
// overhead steel gantry crane rail + crane portal, stepped spillway apron, and foam tailrace.
func mdamBuildGravity(cfg mdamNormalizedOpts, rng *mdamRNG, wall, steel, water, foam *mdamSubmesh) {
	W, H, T := cfg.width, cfg.height, cfg.thickness
	spineFn := func(u float64) mdamSpineSample {
		return mdamEvalArchSpine(u, W, 0) // Straight gravity dam.
	}

	// Massive battered gravity wall: vertical upstream face (-0.45*T), sloped downstream face (+0.55*T -> +1.85*T).
	profileFn := func(u, v float64) (y, zUp, zDown float64) {
		y = v * H
		zUp = -T * 0.45
		zDown = T * (0.55 + 1.35*(1.0-v))
		return y, zUp, zDown
	}
	mdamAddSweptWall(wall, cfg.segments, 5, spineFn, profileFn)

	// Heavy concrete abutment wing blocks at both ends.
	abutW := W * 0.10
	for _, sign := range []float64{-1, 1} {
		mdamAddBox(wall, sign*(W*0.5+abutW*0.4), H*0.53, T*0.45, abutW, H*1.06, T*2.5)
	}

	// Segmented spillway divider piers & steel vertical-lift sluice gates.
	bayAreaW := W * 0.68
	bayW := bayAreaW / float64(cfg.spillways)
	pierW := math.Max(0.7, bayW*0.20)
	pierH := H + math.Max(2.4, H*0.14)
	waterY := H * cfg.waterLevel
	tailY := math.Max(0.75, H*0.065)

	for i := 0; i <= cfg.spillways; i++ {
		px := -bayAreaW*0.5 + float64(i)*bayW
		mdamAddBox(wall, px, pierH*0.5, T*0.18, pierW, pierH, T*1.55)
		// Pier nose cutwater on upstream side.
		mdamAddCylinderOriented(wall, mdamVec3{px, 0, -T * 0.58}, mdamVec3{px, pierH * 0.96, -T * 0.58}, pierW*0.5, pierW*0.46, 8, 0, true, true, true)
	}

	// Crest roadway bridge across the spillway piers + gantry crane steel rails.
	deckY := pierH + 0.35
	mdamAddBox(wall, 0, deckY, T*0.05, W*1.04, 0.7, T*1.25)
	// Twin steel gantry rails spanning full dam width.
	for _, rz := range []float64{-T * 0.42, T * 0.48} {
		mdamAddBox(steel, 0, deckY+0.48, rz, W*1.02, 0.26, 0.24)
	}
	// Steel safety railings along crest edges.
	for _, rz := range []float64{-T * 0.56, T * 0.62} {
		mdamAddBox(steel, 0, deckY+1.25, rz, W*1.02, 0.12, 0.10)
		postCount := 10
		for p := 0; p <= postCount; p++ {
			px := -W*0.5 + W*float64(p)/float64(postCount)
			mdamAddBox(steel, px, deckY+0.80, rz, 0.10, 0.90, 0.10)
		}
	}

	// Travelling steel gantry crane portal positioned deterministically via seed.
	craneX := (rng.Float64() - 0.5) * W * 0.42
	craneW := math.Max(3.6, bayW*0.85)
	craneH := math.Max(3.8, H*0.22)
	for _, side := range []float64{-1, 1} {
		lx := craneX + side*craneW*0.44
		for _, rz := range []float64{-T * 0.42, T * 0.48} {
			mdamAddBox(steel, lx, deckY+0.6+craneH*0.5, rz, 0.38, craneH, 0.38)
		}
		// Side A-frame cross tie.
		mdamAddBox(steel, lx, deckY+0.6+craneH*0.55, T*0.03, 0.30, 0.32, T*0.95)
	}
	// Overhead crane bridge girders and hoist housing.
	mdamAddBox(steel, craneX, deckY+0.6+craneH, T*0.03, craneW*1.15, 0.65, T*1.08)
	mdamAddBox(steel, craneX+craneW*0.12, deckY+0.6+craneH+0.75, T*0.03, craneW*0.42, 0.95, T*0.62)

	// Stepped concrete spillway apron descending downstream into a stilling basin.
	apronSteps := 5
	apronStartZ := T * 0.95
	apronLen := T * 1.85
	for s := 0; s < apronSteps; s++ {
		frac := float64(s) / float64(apronSteps)
		stepH := H * 0.72 * (1.0 - frac)
		stepZ := apronStartZ + (frac+0.5/float64(apronSteps))*apronLen
		stepD := apronLen/float64(apronSteps) + 0.15
		mdamAddBox(wall, 0, stepH*0.5, stepZ, bayAreaW*0.98, stepH, stepD)
	}
	// Stilling basin concrete baffle blocks & end sill.
	basinZ := apronStartZ + apronLen + T*0.85
	mdamAddBox(wall, 0, tailY*0.45, basinZ+T*0.45, bayAreaW*1.02, tailY*0.9, 0.9)
	for i := 0; i < cfg.spillways*2; i++ {
		bx := -bayAreaW*0.42 + bayAreaW*0.84*float64(i)/float64(cfg.spillways*2-1)
		mdamAddBox(wall, bx, tailY*0.65, basinZ-0.3, 0.85, tailY*1.3, 0.95)
	}

	// Upstream reservoir and downstream tailrace.
	upDepth := math.Max(T*2.8, W*0.26)
	dnStartZ := apronStartZ + apronLen*0.75
	dnDepth := math.Max(T*3.0, W*0.24)
	mdamAddReservoirAndTailrace(water, cfg.segments, W, waterY, upDepth, dnStartZ, dnDepth, tailY,
		spineFn, func(u float64) float64 { return -T * 0.45 }, rng)

	// Sluice gates with stiffening ribs, hoist screws, and stepped cascade water + foam tailrace.
	for i := 0; i < cfg.spillways; i++ {
		cx := -bayAreaW*0.5 + (float64(i)+0.5)*bayW
		gateW := bayW - pierW - 0.15
		gateH := H * 0.24
		gateY := math.Min(H*0.86, waterY+0.5)
		// Steel gate leaf + 3 horizontal stiffening ribs.
		mdamAddBox(steel, cx, gateY, T*0.18, gateW, gateH, 0.36)
		for r := -1; r <= 1; r++ {
			mdamAddBox(steel, cx, gateY+float64(r)*gateH*0.28, T*0.36, gateW*0.98, 0.18, 0.22)
		}
		// Twin threaded hoist rods rising to crest deck.
		for _, side := range []float64{-0.32, 0.32} {
			mdamAddCylinderOriented(steel, mdamVec3{cx + side*gateW, gateY + gateH*0.5, T * 0.18},
				mdamVec3{cx + side*gateW, deckY + 0.55, T * 0.18}, 0.09, 0.09, 6, 0, false, false, true)
		}
		// Cascading water over stepped apron into foam tailrace.
		mdamAddSpillwayCascade(water, foam, cx, apronStartZ-0.1, basinZ+0.3, math.Min(waterY, H*0.82), tailY, gateW*0.92, 7, rng)
	}
}

// mdamBuildWeir builds a medieval stone masonry mill dam with angled stone buttresses,
// timber sluice wheelhouse with waterwheel, and mossy overflow weir notches.
func mdamBuildWeir(cfg mdamNormalizedOpts, rng *mdamRNG, wall, steel, water, foam *mdamSubmesh) {
	W, H, T := cfg.width, cfg.height, cfg.thickness
	bow := cfg.curvature * W * 0.08
	spineFn := func(u float64) mdamSpineSample {
		return mdamEvalArchSpine(u, W, bow)
	}

	// Coursed stone masonry weir wall (stepped batter).
	profileFn := func(u, v float64) (y, zUp, zDown float64) {
		y = v * H
		zUp = -T * 0.45
		zDown = T * (0.48 + 0.72*(1.0-v))
		return y, zUp, zDown
	}
	mdamAddSweptWall(wall, cfg.segments, 4, spineFn, profileFn)

	// Heavy weathered stone coping slabs along the weir crest with subtle seed variation.
	copingCount := cfg.segments
	if copingCount > 24 {
		copingCount = 24
	}
	for i := 0; i < copingCount; i++ {
		u := (float64(i) + 0.5) / float64(copingCount)
		sp := spineFn(u)
		slabW := (W / float64(copingCount)) * 0.94
		slabH := math.Max(0.35, H*0.04) * (0.9 + rng.Float64()*0.22)
		pos := mdamAdd(mdamVec3{sp.x, H + slabH*0.5, sp.z}, mdamScale(sp.normal, T*0.02))
		mdamAddOrientedBox(wall, pos, sp.tangent, mdamVec3{0, 1, 0}, sp.normal, slabW, slabH, T*1.04)
	}

	// Angled stone buttresses spaced evenly along the downstream face.
	buttressCount := cfg.spillways + 3
	for i := 0; i < buttressCount; i++ {
		u := 0.08 + 0.84*float64(i)/float64(buttressCount-1)
		sp := spineFn(u)
		bW := math.Max(0.85, T*0.26)
		// Stepped angled stone buttress (3 tiers tapering upward).
		for tier := 0; tier < 3; tier++ {
			tf := float64(tier) / 3.0
			tH := H * (0.86 - tf*0.26)
			tD := T * (0.85 - tf*0.22)
			pos := mdamAdd(mdamVec3{sp.x, tH * 0.5, sp.z}, mdamScale(sp.normal, T*0.75+tD*0.42))
			mdamAddOrientedBox(wall, pos, sp.tangent, mdamVec3{0, 1, 0}, sp.normal, bW*(1.0-tf*0.14), tH, tD)
		}
	}

	// Medieval stone & timber mill sluice wheelhouse at the +X abutment.
	houseW := math.Max(4.5, W*0.18)
	houseD := math.Max(4.0, T*1.55)
	houseH := H * 0.62
	houseX := W*0.5 - houseW*0.32
	houseZ := T * 0.55
	// Stone foundation plinth grounded at Y=0.
	mdamAddBox(wall, houseX, H*0.46, houseZ, houseW*1.06, H*0.92, houseD*1.06)
	// Upper timber-framed millhouse walls.
	houseBaseY := H * 0.92
	mdamAddBox(wall, houseX, houseBaseY+houseH*0.5, houseZ, houseW, houseH, houseD)
	// Timber corner posts & cross-beams (steel/iron-timber material).
	for _, sx := range []float64{-0.5, 0.5} {
		for _, sz := range []float64{-0.5, 0.5} {
			mdamAddBox(steel, houseX+sx*houseW, houseBaseY+houseH*0.5, houseZ+sz*houseD, 0.35, houseH*1.02, 0.35)
		}
	}
	// Pitched gable timber roof (two sloped roof planes).
	roofH := houseH * 0.55
	slopeLen := math.Hypot(houseD*0.62, roofH)
	slopeAng := math.Atan2(roofH, houseD*0.62)
	for _, side := range []float64{-1, 1} {
		ca, sa := math.Cos(side*slopeAng), math.Sin(side*slopeAng)
		yAx := mdamVec3{0, ca, sa}
		zAx := mdamVec3{0, -sa, ca}
		rc := mdamVec3{houseX, houseBaseY + houseH + roofH*0.45, houseZ + side*houseD*0.28}
		mdamAddOrientedBox(steel, rc, mdamVec3{1, 0, 0}, yAx, zAx, houseW*1.12, 0.32, slopeLen)
	}

	// Wooden/iron overshot mill waterwheel mounted on the inner side of the wheelhouse.
	wheelR := math.Min(H*0.42, T*0.85)
	wheelX := houseX - houseW*0.58
	wheelY := wheelR + H*0.08
	wheelZ := houseZ + houseD*0.18
	wheelW := math.Max(0.85, T*0.20)
	// Axle hub.
	mdamAddCylinderOriented(steel, mdamVec3{wheelX - wheelW*0.7, wheelY, wheelZ}, mdamVec3{wheelX + wheelW*0.8, wheelY, wheelZ},
		wheelR*0.16, wheelR*0.16, 8, 0, false, true, true)
	// Spokes & outer paddle buckets.
	paddles := 12
	for p := 0; p < paddles; p++ {
		ang := 2.0 * math.Pi * float64(p) / float64(paddles)
		dy, dz := math.Cos(ang), math.Sin(ang)
		pEnd := mdamVec3{wheelX, wheelY + dy*wheelR, wheelZ + dz*wheelR}
		mdamAddCylinderOriented(steel, mdamVec3{wheelX, wheelY, wheelZ}, pEnd, 0.10, 0.08, 6, 0, false, false, true)
		// Paddle bucket board tangent to wheel rim.
		rad := mdamVec3{0, dy, dz}
		tang := mdamVec3{0, -dz, dy}
		mdamAddOrientedBox(steel, pEnd, mdamVec3{1, 0, 0}, tang, rad, wheelW, 0.14, wheelR*0.22)
	}

	// Upstream millpond reservoir and downstream tailrace.
	waterY := H * cfg.waterLevel
	tailY := math.Max(0.65, H*0.065)
	upDepth := math.Max(T*2.6, W*0.24)
	dnStartZ := T * 1.15
	dnDepth := math.Max(T*2.6, W*0.22)
	mdamAddReservoirAndTailrace(water, cfg.segments, W, waterY, upDepth, dnStartZ, dnDepth, tailY,
		spineFn, func(u float64) float64 { return -T * 0.45 }, rng)

	// Overflow weir sluice boards & mossy overflow curtains.
	weirSpan := W * 0.56
	chuteW := weirSpan / float64(cfg.spillways) * 0.65
	for i := 0; i < cfg.spillways; i++ {
		frac := 0.5
		if cfg.spillways > 1 {
			frac = float64(i) / float64(cfg.spillways-1)
		}
		u := 0.16 + 0.52*frac
		sp := spineFn(u)
		// Timber/iron sluice gate frame on weir crest.
		for _, side := range []float64{-0.5, 0.5} {
			post := mdamAdd(mdamVec3{sp.x, H + 0.9, sp.z}, mdamScale(sp.tangent, side*chuteW))
			mdamAddOrientedBox(steel, post, sp.tangent, mdamVec3{0, 1, 0}, sp.normal, 0.28, 1.8, 0.28)
		}
		topBeam := mdamVec3{sp.x, H + 1.75, sp.z}
		mdamAddOrientedBox(steel, topBeam, sp.tangent, mdamVec3{0, 1, 0}, sp.normal, chuteW+0.5, 0.26, 0.28)
		mdamAddSpillwayCascade(water, foam, sp.x, sp.z+T*0.52, dnStartZ+T*0.45, math.Min(waterY, H*0.92), tailY, chuteW*0.92, 6, rng)
	}
	// Millrace churn foam directly beneath the waterwheel.
	mdamAddBox(foam, wheelX, tailY+0.25, wheelZ+wheelR*0.2, wheelW*1.6, 0.5, wheelR*1.4)
}

// mdamBuildTimber builds a frontier log crib dam made of stacked cross-braced pine timbers,
// planked spillway chutes, crest catwalk, and rocky riverbanks.
func mdamBuildTimber(cfg mdamNormalizedOpts, rng *mdamRNG, wall, steel, water, foam *mdamSubmesh) {
	W, H, T := cfg.width, cfg.height, cfg.thickness
	bow := cfg.curvature * W * 0.06
	spineFn := func(u float64) mdamSpineSample {
		return mdamEvalArchSpine(u, W, bow)
	}

	// Stacked horizontal pine log courses forming the crib dam body (front & back faces + core fill).
	courses := int(math.Max(6, math.Round(H/math.Max(0.45, H*0.10))))
	if courses > 18 {
		courses = 18
	}
	logR := (H / float64(courses)) * 0.54
	logSides := 8
	if cfg.segments >= 24 {
		logSides = 10
	}
	logSegs := 4
	if cfg.curvature > 0.05 {
		logSegs = 6
	}

	for c := 0; c < courses; c++ {
		v := (float64(c) + 0.5) / float64(courses)
		y := v * H
		// Battered log crib: wider at base, narrower at crest.
		halfThick := T * (0.38 + 0.34*(1.0-v))
		for _, faceSign := range []float64{-1, 1} {
			for s := 0; s < logSegs; s++ {
				u0 := float64(s) / float64(logSegs)
				u1 := float64(s+1) / float64(logSegs)
				sp0 := spineFn(u0)
				sp1 := spineFn(u1)
				jitterR := logR * (0.93 + rng.Float64()*0.14)
				ly := y
				if ly < jitterR {
					ly = jitterR
				}
				p0 := mdamAdd(mdamVec3{sp0.x, ly, sp0.z}, mdamScale(sp0.normal, faceSign*halfThick))
				p1 := mdamAdd(mdamVec3{sp1.x, ly, sp1.z}, mdamScale(sp1.normal, faceSign*halfThick))
				mdamAddCylinderOriented(wall, p0, p1, jitterR, jitterR, logSides, rng.Float64(), false, true, true)
			}
		}
	}
	// Solid interior timber/earth core fill so no gaps show between logs.
	mdamAddSweptWall(wall, cfg.segments, 3, spineFn, func(u, v float64) (float64, float64, float64) {
		halfThick := T * (0.34 + 0.32*(1.0-v))
		return v * (H - logR*0.4), -halfThick, halfThick
	})

	// Perpendicular cross-bracing tie-logs projecting through the cribwork.
	braceCols := cfg.spillways + 5
	for i := 0; i < braceCols; i++ {
		u := 0.07 + 0.86*float64(i)/float64(braceCols-1)
		sp := spineFn(u)
		for c := 1; c < courses; c += 2 {
			v := (float64(c) + 0.5) / float64(courses)
			y := v * H
			halfThick := T*(0.45+0.34*(1.0-v)) + logR*1.1
			p0 := mdamAdd(mdamVec3{sp.x, y, sp.z}, mdamScale(sp.normal, -halfThick))
			p1 := mdamAdd(mdamVec3{sp.x, y, sp.z}, mdamScale(sp.normal, halfThick))
			mdamAddCylinderOriented(wall, p0, p1, logR*0.78, logR*0.78, 7, rng.Float64(), false, true, true)
		}
	}

	// Timber plank catwalk & iron-bracketed handrail along the crest.
	catH := math.Max(0.25, H*0.025)
	mdamAddSweptWall(steel, cfg.segments, 1, spineFn, func(u, v float64) (float64, float64, float64) {
		return H + v*catH, -T * 0.42, T * 0.42
	})
	railH := math.Max(0.95, H*0.08)
	postCount := 8
	for i := 0; i <= postCount; i++ {
		u := 0.05 + 0.90*float64(i)/float64(postCount)
		sp := spineFn(u)
		for _, side := range []float64{-0.38, 0.38} {
			p := mdamAdd(mdamVec3{sp.x, H + catH + railH*0.5, sp.z}, mdamScale(sp.normal, side*T))
			mdamAddOrientedBox(steel, p, sp.tangent, mdamVec3{0, 1, 0}, sp.normal, 0.16, railH, 0.16)
		}
	}
	mdamAddSweptWall(steel, cfg.segments, 1, spineFn, func(u, v float64) (float64, float64, float64) {
		return H + catH + railH + v*0.14, T * 0.34, T * 0.42
	})

	// Rocky riverbank anchor mounds at both ends (±W/2).
	for _, sign := range []float64{-1, 1} {
		for k := 0; k < 5; k++ {
			rx := sign * (W*0.48 + (0.6 + rng.Float64()*2.8))
			rz := (rng.Float64() - 0.5) * T * 2.2
			rSize := math.Max(1.4, T*0.45) * (0.65 + rng.Float64()*0.75)
			rH := H * (0.28 + rng.Float64()*0.52)
			mdamAddCylinderOriented(steel, mdamVec3{rx, 0, rz}, mdamVec3{rx, rH, rz},
				rSize, rSize*0.62, 6, rng.Float64()*math.Pi, true, true, true)
		}
	}

	// Upstream pond & downstream creek tailrace.
	waterY := H * cfg.waterLevel
	tailY := math.Max(0.55, H*0.06)
	upDepth := math.Max(T*2.5, W*0.24)
	dnStartZ := T * 0.85
	dnDepth := math.Max(T*2.6, W*0.22)
	mdamAddReservoirAndTailrace(water, cfg.segments, W, waterY, upDepth, dnStartZ, dnDepth, tailY,
		spineFn, func(u float64) float64 { return -T * 0.42 }, rng)

	// Planked timber spillway chutes with diagonal brace struts and cascading water.
	chuteSpan := W * 0.58
	chuteW := math.Min(chuteSpan/float64(cfg.spillways)*0.66, T*0.95)
	for i := 0; i < cfg.spillways; i++ {
		frac := 0.5
		if cfg.spillways > 1 {
			frac = float64(i) / float64(cfg.spillways-1)
		}
		u := 0.20 + 0.60*frac
		sp := spineFn(u)
		startZ := sp.z + T*0.45
		endZ := dnStartZ + T*0.75
		chuteLen := math.Hypot(endZ-startZ, H*0.72)
		ang := math.Atan2(H*0.72, endZ-startZ)
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Sloped planked floor + side flume walls.
		midZ := 0.5 * (startZ + endZ)
		midY := tailY + H*0.36
		mdamAddOrientedBox(steel, mdamVec3{sp.x, midY - 0.18, midZ}, mdamVec3{1, 0, 0}, mdamVec3{0, ca, sa}, mdamVec3{0, -sa, ca}, chuteW+0.4, 0.24, chuteLen)
		for _, side := range []float64{-1, 1} {
			mdamAddOrientedBox(steel, mdamVec3{sp.x + side*(chuteW*0.5+0.15), midY + 0.25, midZ},
				mdamVec3{1, 0, 0}, mdamVec3{0, ca, sa}, mdamVec3{0, -sa, ca}, 0.24, 0.95, chuteLen)
		}
		mdamAddSpillwayCascade(water, foam, sp.x, startZ, endZ+0.5, math.Min(waterY, H*0.86), tailY, chuteW*0.88, 6, rng)
	}
}

// mdamBuildSciFi builds an armored megastructure hydro-barrier with glowing turbine intake pylons,
// hazard chevron armor strips, and plasma containment sluices.
func mdamBuildSciFi(cfg mdamNormalizedOpts, rng *mdamRNG, wall, steel, water, foam *mdamSubmesh) {
	W, H, T := cfg.width, cfg.height, cfg.thickness
	bow := cfg.curvature * W * 0.16
	spineFn := func(u float64) mdamSpineSample {
		return mdamEvalArchSpine(u, W, bow)
	}

	// Faceted angular armored bulkhead wall with beveled upper shoulder.
	profileFn := func(u, v float64) (y, zUp, zDown float64) {
		y = v * H
		if v < 0.72 {
			t := 1.0 - v/0.72
			zUp = -T * (0.48 + 0.12*t)
			zDown = T * (0.58 + 0.95*t)
		} else {
			// Beveled armored upper crown.
			t := (v - 0.72) / 0.28
			zUp = -T * (0.48 - 0.08*t)
			zDown = T * (0.58 + 0.22*t)
		}
		return y, zUp, zDown
	}
	mdamAddSweptWall(wall, cfg.segments, 5, spineFn, profileFn)

	// Heavy armored citadel flank bastions at ±W/2.
	bastionW := W * 0.12
	for _, sign := range []float64{-1, 1} {
		bx := sign * (W*0.5 + bastionW*0.32)
		mdamAddBox(wall, bx, H*0.56, T*0.18, bastionW, H*1.12, T*2.2)
		mdamAddBox(steel, bx, H*1.15, T*0.18, bastionW*0.78, H*0.10, T*1.6)
		// Glowing beacon strip on bastion front.
		mdamAddBox(foam, bx, H*0.86, T*1.30, bastionW*0.55, 0.45, 0.25)
	}

	// Upper armored command deck with angled blast-shield parapets.
	deckH := math.Max(0.6, H*0.035)
	mdamAddSweptWall(steel, cfg.segments, 1, spineFn, func(u, v float64) (float64, float64, float64) {
		return H + v*deckH, -T * 0.44, T * 0.84
	})
	// Hazard chevron armor plates spaced along the upper parapet.
	chevronCount := 10
	for i := 0; i < chevronCount; i++ {
		u := 0.08 + 0.84*float64(i)/float64(chevronCount-1)
		sp := spineFn(u)
		ang := 0.45
		if i%2 == 1 {
			ang = -0.45
		}
		ca, sa := math.Cos(ang), math.Sin(ang)
		xAx := mdamAdd(mdamScale(sp.tangent, ca), mdamVec3{0, sa, 0})
		yAx := mdamAdd(mdamScale(sp.tangent, -sa), mdamVec3{0, ca, 0})
		pos := mdamAdd(mdamVec3{sp.x, H + deckH*0.5, sp.z}, mdamScale(sp.normal, T*0.87))
		mdamAddOrientedBox(foam, pos, xAx, yAx, sp.normal, math.Max(0.55, W*0.022), math.Max(0.28, deckH*0.55), 0.18)
	}

	// Glowing turbine intake pylons flanking each spillway bay and rising above the barrier crest.
	pylonCount := cfg.spillways + 1
	pylonSpan := W * 0.66
	pylonH := H + math.Max(3.6, H*0.22)
	for i := 0; i < pylonCount; i++ {
		u := 0.17 + 0.66*float64(i)/float64(pylonCount-1)
		sp := spineFn(u)
		pW := math.Max(1.3, pylonSpan/float64(pylonCount)*0.22)
		pD := T * 1.45
		// Armored pylon tower body.
		pos := mdamAdd(mdamVec3{sp.x, pylonH * 0.5, sp.z}, mdamScale(sp.normal, T*0.25))
		mdamAddOrientedBox(steel, pos, sp.tangent, mdamVec3{0, 1, 0}, sp.normal, pW, pylonH, pD)
		// Glowing vertical plasma/turbine core column embedded in downstream face of pylon.
		corePos := mdamAdd(mdamVec3{sp.x, pylonH * 0.58, sp.z}, mdamScale(sp.normal, T*0.25+pD*0.52))
		mdamAddOrientedBox(foam, corePos, sp.tangent, mdamVec3{0, 1, 0}, sp.normal, pW*0.36, pylonH*0.62, 0.28)
		// Circular turbine intake shroud on upstream face.
		shroudA := mdamAdd(mdamVec3{sp.x, H * 0.48, sp.z}, mdamScale(sp.normal, -T*0.42))
		shroudB := mdamAdd(mdamVec3{sp.x, H * 0.48, sp.z}, mdamScale(sp.normal, -T*0.92))
		mdamAddCylinderOriented(steel, shroudA, shroudB, pW*0.56, pW*0.48, 10, 0, false, true, true)
		mdamAddCylinderOriented(foam, shroudB, mdamAdd(shroudB, mdamScale(sp.normal, -0.22)), pW*0.34, pW*0.30, 10, 0, false, false, true)
	}

	// Upstream reservoir & downstream tailrace.
	waterY := H * cfg.waterLevel
	tailY := math.Max(0.8, H*0.07)
	upDepth := math.Max(T*2.8, W*0.26)
	dnStartZ := T * 1.35
	dnDepth := math.Max(T*2.8, W*0.24)
	mdamAddReservoirAndTailrace(water, cfg.segments, W, waterY, upDepth, dnStartZ, dnDepth, tailY,
		spineFn, func(u float64) float64 { return -T * 0.48 }, rng)

	// Plasma containment sluices with armored doors, glowing field bars, and ionized discharge chutes.
	chuteW := pylonSpan / float64(cfg.spillways) * 0.62
	for i := 0; i < cfg.spillways; i++ {
		u := 0.17 + 0.66*(float64(i)+0.5)/float64(cfg.spillways)
		sp := spineFn(u)
		_, _, dnMid := profileFn(u, 0.78)
		startZ := sp.z + dnMid
		endZ := dnStartZ + T*0.55

		// Armored sluice bulkhead gate.
		gateY := math.Min(H*0.86, waterY+0.5)
		mdamAddOrientedBox(steel, mdamAdd(mdamVec3{sp.x, gateY, sp.z}, mdamScale(sp.normal, dnMid+0.15)),
			sp.tangent, mdamVec3{0, 1, 0}, sp.normal, chuteW*1.02, H*0.18, 0.48)

		// Glowing horizontal plasma containment bars across the sluice throat.
		for b := 0; b < 3; b++ {
			by := H*0.36 + float64(b)*H*0.14
			bPos := mdamAdd(mdamVec3{sp.x, by, sp.z}, mdamScale(sp.normal, dnMid+0.55+(2-float64(b))*0.35))
			mdamAddOrientedBox(foam, bPos, sp.tangent, mdamVec3{0, 1, 0}, sp.normal, chuteW*0.96, 0.18, 0.22)
		}

		// High-energy discharge water + glowing ionized foam wake.
		mdamAddSpillwayCascade(water, foam, sp.x, startZ+0.2, endZ+0.8, math.Min(waterY, H*0.84), tailY, chuteW*0.88, 7, rng)
	}
}

func mdamNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mdamRNG struct {
	state uint64
}

func mdamNewRNG(seed int64) *mdamRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mdamRNG{state: s}
}

func (r *mdamRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdamRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mdamCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mdamCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mdamCleanZero(v[0]), mdamCleanZero(v[1]), mdamCleanZero(v[2])}
}

func mdamIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mdamParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mdamSRGBToLinear(float64(r) / 255.0),
		mdamSRGBToLinear(float64(g) / 255.0),
		mdamSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mdamSRGBToLinear(c float64) float64 {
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

func mdamWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshdam-*.tmp")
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
