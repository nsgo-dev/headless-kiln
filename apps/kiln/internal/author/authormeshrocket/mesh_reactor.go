package authormeshrocket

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
	mrctDefaultPreset      = "tokamak"
	mrctDefaultRadius      = 1.6
	mrctDefaultHeight      = 3.2
	mrctDefaultCoilCount   = 12
	mrctDefaultPipeCount   = 6
	mrctDefaultRings       = 5
	mrctDefaultSegments    = 24
	mrctDefaultSeed        = int64(1)
	mrctDefaultMetalColor  = "#5a6572"
	mrctDefaultCoreColor   = "#28d8ff"
	mrctDefaultTrimColor   = "#b8783e"
	mrctDefaultHazardColor = "#e6a818"

	mrctMinCoilCount = 4
	mrctMaxCoilCount = 32
	mrctMinPipeCount = 2
	mrctMaxPipeCount = 16
	mrctMinRings     = 2
	mrctMaxRings     = 16
	mrctMinSegments  = 8
	mrctMaxSegments  = 64
)

// MeshReactorOptions configures BuildMeshReactor and WriteMeshReactorGLB.
type MeshReactorOptions struct {
	Preset      string
	Radius      float64
	Height      float64
	CoilCount   int
	PipeCount   int
	Rings       int
	Segments    int
	Seed        int64
	MetalColor  string
	CoreColor   string
	TrimColor   string
	HazardColor string
}

// DefaultMeshReactorOptions returns default procedural reactor centerpiece generator options.
func DefaultMeshReactorOptions() MeshReactorOptions {
	return MeshReactorOptions{
		Preset:      mrctDefaultPreset,
		Radius:      mrctDefaultRadius,
		Height:      mrctDefaultHeight,
		CoilCount:   mrctDefaultCoilCount,
		PipeCount:   mrctDefaultPipeCount,
		Rings:       mrctDefaultRings,
		Segments:    mrctDefaultSegments,
		Seed:        mrctDefaultSeed,
		MetalColor:  mrctDefaultMetalColor,
		CoreColor:   mrctDefaultCoreColor,
		TrimColor:   mrctDefaultTrimColor,
		HazardColor: mrctDefaultHazardColor,
	}
}

// MeshReactorReport summarizes a BuildMeshReactor or WriteMeshReactorGLB run.
type MeshReactorReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Radius    float64    `json:"radius"`
	Height    float64    `json:"height"`
	CoilCount int        `json:"coilCount"`
	PipeCount int        `json:"pipeCount"`
	Rings     int        `json:"rings"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mrctNormalizedOpts struct {
	preset      string
	radius      float64
	height      float64
	coilCount   int
	pipeCount   int
	rings       int
	segments    int
	seed        int64
	metalColor  [3]float64
	coreColor   [3]float64
	trimColor   [3]float64
	hazardColor [3]float64
}

func mrctNormalizeOptions(opts MeshReactorOptions) (mrctNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mrctDefaultPreset
	}
	switch preset {
	case "tokamak", "warp", "fission", "arcane", "compact":
	default:
		return mrctNormalizedOpts{}, fmt.Errorf("gen mesh reactor: unsupported preset %q (want tokamak, warp, fission, arcane, or compact)", opts.Preset)
	}

	if !mrctIsFinite(opts.Radius) || opts.Radius <= 0 {
		return mrctNormalizedOpts{}, fmt.Errorf("gen mesh reactor: radius must be finite and > 0, got %v", opts.Radius)
	}
	if !mrctIsFinite(opts.Height) || opts.Height <= 0 {
		return mrctNormalizedOpts{}, fmt.Errorf("gen mesh reactor: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.CoilCount < mrctMinCoilCount || opts.CoilCount > mrctMaxCoilCount {
		return mrctNormalizedOpts{}, fmt.Errorf("gen mesh reactor: coil-count must be in [%d, %d], got %d", mrctMinCoilCount, mrctMaxCoilCount, opts.CoilCount)
	}
	if opts.PipeCount < mrctMinPipeCount || opts.PipeCount > mrctMaxPipeCount {
		return mrctNormalizedOpts{}, fmt.Errorf("gen mesh reactor: pipe-count must be in [%d, %d], got %d", mrctMinPipeCount, mrctMaxPipeCount, opts.PipeCount)
	}
	if opts.Rings < mrctMinRings || opts.Rings > mrctMaxRings {
		return mrctNormalizedOpts{}, fmt.Errorf("gen mesh reactor: rings must be in [%d, %d], got %d", mrctMinRings, mrctMaxRings, opts.Rings)
	}
	if opts.Segments < mrctMinSegments || opts.Segments > mrctMaxSegments {
		return mrctNormalizedOpts{}, fmt.Errorf("gen mesh reactor: segments must be in [%d, %d], got %d", mrctMinSegments, mrctMaxSegments, opts.Segments)
	}

	rawMetal := strings.TrimSpace(opts.MetalColor)
	if rawMetal == "" {
		rawMetal = mrctDefaultMetalColor
	}
	metalColor, err := mrctParseHexRGBLinear(rawMetal)
	if err != nil {
		return mrctNormalizedOpts{}, diag.Usagef("-metal-color: %v", err)
	}

	rawCore := strings.TrimSpace(opts.CoreColor)
	if rawCore == "" {
		rawCore = mrctDefaultCoreColor
	}
	coreColor, err := mrctParseHexRGBLinear(rawCore)
	if err != nil {
		return mrctNormalizedOpts{}, diag.Usagef("-core-color: %v", err)
	}

	rawTrim := strings.TrimSpace(opts.TrimColor)
	if rawTrim == "" {
		rawTrim = mrctDefaultTrimColor
	}
	trimColor, err := mrctParseHexRGBLinear(rawTrim)
	if err != nil {
		return mrctNormalizedOpts{}, diag.Usagef("-trim-color: %v", err)
	}

	rawHazard := strings.TrimSpace(opts.HazardColor)
	if rawHazard == "" {
		rawHazard = mrctDefaultHazardColor
	}
	hazardColor, err := mrctParseHexRGBLinear(rawHazard)
	if err != nil {
		return mrctNormalizedOpts{}, diag.Usagef("-hazard-color: %v", err)
	}

	return mrctNormalizedOpts{
		preset:      preset,
		radius:      opts.Radius,
		height:      opts.Height,
		coilCount:   opts.CoilCount,
		pipeCount:   opts.PipeCount,
		rings:       opts.Rings,
		segments:    opts.Segments,
		seed:        opts.Seed,
		metalColor:  metalColor,
		coreColor:   coreColor,
		trimColor:   trimColor,
		hazardColor: hazardColor,
	}, nil
}

type mrctParts struct {
	chassis *mrctSubmesh
	coils   *mrctSubmesh
	core    *mrctSubmesh
	base    *mrctSubmesh
	hazard  *mrctSubmesh
}

// BuildMeshReactor constructs a deterministic procedural reactor centerpiece GLB model.
func BuildMeshReactor(opts MeshReactorOptions) (*scenemodel.Built, MeshReactorReport, error) {
	cfg, err := mrctNormalizeOptions(opts)
	if err != nil {
		return nil, MeshReactorReport{}, err
	}

	p := mrctParts{
		chassis: &mrctSubmesh{},
		coils:   &mrctSubmesh{},
		core:    &mrctSubmesh{},
		base:    &mrctSubmesh{},
		hazard:  &mrctSubmesh{},
	}
	rng := mrctNewRNG(cfg.seed)

	switch cfg.preset {
	case "tokamak":
		mrctBuildTokamak(cfg, rng, p)
	case "warp":
		mrctBuildWarp(cfg, rng, p)
	case "fission":
		mrctBuildFission(cfg, rng, p)
	case "arcane":
		mrctBuildArcane(cfg, rng, p)
	case "compact":
		mrctBuildCompact(cfg, rng, p)
	}

	chassisRough := float32(0.34)
	chassisMetal := float32(0.84)
	coilRough := float32(0.28)
	coilMetal := float32(0.88)
	coreEmissiveScale := 2.2
	baseColor := [3]float64{
		cfg.metalColor[0]*0.32 + 0.012,
		cfg.metalColor[1]*0.32 + 0.014,
		cfg.metalColor[2]*0.32 + 0.018,
	}
	baseRough := float32(0.54)
	baseMetal := float32(0.58)
	hazardRough := float32(0.38)
	hazardMetal := float32(0.22)

	switch cfg.preset {
	case "arcane":
		chassisRough = 0.24
		chassisMetal = 0.42
		coilRough = 0.26
		coilMetal = 0.90
		coreEmissiveScale = 2.5
		baseColor = [3]float64{0.025, 0.024, 0.032}
		baseRough = 0.30
		baseMetal = 0.25
		hazardRough = 0.26
		hazardMetal = 0.78
	case "fission":
		chassisRough = 0.40
		chassisMetal = 0.78
		coilRough = 0.34
		coilMetal = 0.82
		coreEmissiveScale = 1.9
	case "warp":
		chassisRough = 0.28
		chassisMetal = 0.88
		coreEmissiveScale = 2.6
	case "compact":
		chassisRough = 0.42
		chassisMetal = 0.74
		coreEmissiveScale = 2.1
	}

	chassisMat := scenemodel.Material{
		Name: "reactor_chassis",
		BaseColor: math3d.Vec4{
			X: float32(cfg.metalColor[0]),
			Y: float32(cfg.metalColor[1]),
			Z: float32(cfg.metalColor[2]),
			W: 1.0,
		},
		Roughness: chassisRough,
		Metallic:  chassisMetal,
	}
	coilsMat := scenemodel.Material{
		Name: "reactor_coils",
		BaseColor: math3d.Vec4{
			X: float32(cfg.trimColor[0]),
			Y: float32(cfg.trimColor[1]),
			Z: float32(cfg.trimColor[2]),
			W: 1.0,
		},
		Roughness: coilRough,
		Metallic:  coilMetal,
	}
	coreMat := scenemodel.Material{
		Name: "reactor_core",
		BaseColor: math3d.Vec4{
			X: float32(cfg.coreColor[0]),
			Y: float32(cfg.coreColor[1]),
			Z: float32(cfg.coreColor[2]),
			W: 1.0,
		},
		Roughness:          0.12,
		Metallic:           0.08,
		Clearcoat:          0.55,
		ClearcoatRoughness: 0.08,
		Emissive: math3d.Vec3{
			X: float32(cfg.coreColor[0] * coreEmissiveScale),
			Y: float32(cfg.coreColor[1] * coreEmissiveScale),
			Z: float32(cfg.coreColor[2] * coreEmissiveScale),
		},
	}
	baseMat := scenemodel.Material{
		Name: "reactor_base",
		BaseColor: math3d.Vec4{
			X: float32(baseColor[0]),
			Y: float32(baseColor[1]),
			Z: float32(baseColor[2]),
			W: 1.0,
		},
		Roughness: baseRough,
		Metallic:  baseMetal,
	}
	hazardMat := scenemodel.Material{
		Name: "reactor_hazard",
		BaseColor: math3d.Vec4{
			X: float32(cfg.hazardColor[0]),
			Y: float32(cfg.hazardColor[1]),
			Z: float32(cfg.hazardColor[2]),
			W: 1.0,
		},
		Roughness: hazardRough,
		Metallic:  hazardMetal,
	}

	type mrctMatSub struct {
		sub *mrctSubmesh
		mat scenemodel.Material
	}
	groups := []mrctMatSub{
		{p.chassis, chassisMat},
		{p.coils, coilsMat},
		{p.core, coreMat},
		{p.base, baseMat},
		{p.hazard, hazardMat},
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	for _, g := range groups {
		if len(g.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.sub.positions,
				Normals:   g.sub.normals,
				UVs:       g.sub.uvs,
				Indices:   authorwinding.FaceOutward(g.sub.positions, g.sub.normals, g.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("reactor")
	if err := root.AddChild(node); err != nil {
		return nil, MeshReactorReport{}, fmt.Errorf("gen mesh reactor: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"reactor": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "reactor",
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

	rep := MeshReactorReport{
		Preset:    cfg.preset,
		Radius:    cfg.radius,
		Height:    cfg.height,
		CoilCount: cfg.coilCount,
		PipeCount: cfg.pipeCount,
		Rings:     cfg.rings,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mrctCleanVec3(bMin),
		BoundsMax: mrctCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshReactorGLB generates a procedural reactor centerpiece and writes it atomically to outPath.
func WriteMeshReactorGLB(outPath string, opts MeshReactorOptions) (MeshReactorReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshReactorReport{}, errors.New("gen mesh reactor: output path is required")
	}

	built, rep, err := BuildMeshReactor(opts)
	if err != nil {
		return MeshReactorReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshReactorReport{}, fmt.Errorf("gen mesh reactor: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshReactorReport{}, fmt.Errorf("gen mesh reactor: mkdir: %w", err)
	}
	if err := mrctWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshReactorReport{}, fmt.Errorf("gen mesh reactor: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mrctSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mrctSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mrctSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mrctNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mrctSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mrctSubmesh) AddFlatTri(a, b, c mrctVec3, au, av, bu, bv, cu, cv float64) {
	nx, ny, nz := mrctTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, au, av)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, bu, bv)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, cu, cv)
	m.AddTri(ia, ib, ic)
}

type mrctVec3 struct {
	x, y, z float64
}

func mrctAdd(a, b mrctVec3) mrctVec3 { return mrctVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mrctSub(a, b mrctVec3) mrctVec3 { return mrctVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mrctScale(a mrctVec3, s float64) mrctVec3 { return mrctVec3{a.x * s, a.y * s, a.z * s} }

func mrctDot(a, b mrctVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mrctLen(a mrctVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mrctCross(a, b mrctVec3) mrctVec3 {
	return mrctVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mrctUnit(a mrctVec3) mrctVec3 {
	nx, ny, nz := mrctNormalize3(a.x, a.y, a.z)
	return mrctVec3{nx, ny, nz}
}

func mrctOrthoBasis(axis mrctVec3) (mrctVec3, mrctVec3, mrctVec3) {
	w := mrctUnit(axis)
	ref := mrctVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mrctVec3{1, 0, 0}
	}
	u := mrctUnit(mrctCross(ref, w))
	v := mrctUnit(mrctCross(w, u))
	return u, v, w
}

type mrctProfilePt struct {
	y float64
	r float64
}

// mrctAddLathe revolves a vertical profile around the Y axis with outward normals and UVs.
func mrctAddLathe(m *mrctSubmesh, pts []mrctProfilePt, segments int, capBottom, capTop bool) {
	if len(pts) < 2 || segments < 3 {
		return
	}

	vCoords := make([]float64, len(pts))
	totalArc := 0.0
	for i := 1; i < len(pts); i++ {
		dy := pts[i].y - pts[i-1].y
		dr := pts[i].r - pts[i-1].r
		totalArc += math.Hypot(dy, dr)
		vCoords[i] = totalArc
	}
	if totalArc < 1e-9 {
		totalArc = 1.0
	}
	for i := range vCoords {
		vCoords[i] /= totalArc
	}

	for i := 0; i < len(pts)-1; i++ {
		p0 := pts[i]
		p1 := pts[i+1]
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

			va := m.AddVertex(p0.r*c0, p0.y, p0.r*s0, nr*c0, ny, nr*s0, u0, vCoords[i])
			vb := m.AddVertex(p0.r*c1, p0.y, p0.r*s1, nr*c1, ny, nr*s1, u1, vCoords[i])
			vc := m.AddVertex(p1.r*c1, p1.y, p1.r*s1, nr*c1, ny, nr*s1, u1, vCoords[i+1])
			vd := m.AddVertex(p1.r*c0, p1.y, p1.r*s0, nr*c0, ny, nr*s0, u0, vCoords[i+1])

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
		r0 := pts[0].r
		center := m.AddVertex(0, y0, 0, 0, -1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(r0*c, y0, r0*sn, 0, -1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s], ring[s+1])
		}
	}

	last := pts[len(pts)-1]
	if capTop && last.r > 1e-6 {
		y1 := last.y
		r1 := last.r
		center := m.AddVertex(0, y1, 0, 0, 1, 0, 0.5, 0.5)
		ring := make([]uint32, segments+1)
		for s := 0; s <= segments; s++ {
			t := 2.0 * math.Pi * float64(s) / float64(segments)
			c, sn := math.Cos(t), math.Sin(t)
			ring[s] = m.AddVertex(r1*c, y1, r1*sn, 0, 1, 0, 0.5+0.5*c, 0.5+0.5*sn)
		}
		for s := 0; s < segments; s++ {
			m.AddTri(center, ring[s+1], ring[s])
		}
	}
}

// mrctAddCylinder adds a frustum or polygonal prism along p0 -> p1 with outward normals and UVs.
func mrctAddCylinder(m *mrctSubmesh, p0, p1 mrctVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mrctSub(p1, p0)
	length := mrctLen(axis)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mrctOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mrctVec3, rad, angle float64) mrctVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mrctAdd(base, mrctAdd(mrctScale(uAxis, rad*c), mrctScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mrctVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mrctAdd(mrctScale(uAxis, c), mrctScale(vAxis, s))
		return mrctUnit(mrctAdd(mrctScale(radDir, nr), mrctScale(wAxis, nw)))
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
		nStart := mrctScale(wAxis, -1)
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

// mrctAddTorus builds a closed torus centered at center with normal along axis.
func mrctAddTorus(m *mrctSubmesh, center, axis mrctVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mrctOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mrctVec3, mrctVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mrctAdd(mrctScale(uAxis, ca), mrctScale(vAxis, sa))
		n := mrctUnit(mrctAdd(mrctScale(radDir, cb), mrctScale(wAxis, sb)))
		p := mrctAdd(center, mrctAdd(mrctScale(radDir, majorR+minorR*cb), mrctScale(wAxis, minorR*sb)))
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

// mrctAddOrientedBox adds a 6-face box centered at center with orthonormal axes (u, v, w) and half-extents (hx, hy, hz).
func mrctAddOrientedBox(m *mrctSubmesh, center, u, v, w mrctVec3, hx, hy, hz float64) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	u = mrctUnit(u)
	v = mrctUnit(v)
	w = mrctUnit(w)

	corner := func(sx, sy, sz float64) mrctVec3 {
		return mrctAdd(center,
			mrctAdd(mrctScale(u, sx*hx),
				mrctAdd(mrctScale(v, sy*hy), mrctScale(w, sz*hz))))
	}
	addFace := func(a, b, c, d, n mrctVec3) {
		va := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
		vb := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, 1, 0)
		vc := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, 1, 1)
		vd := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, 1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}

	// +u, -u, +v, -v, +w, -w faces (CCW outward).
	addFace(corner(1, -1, -1), corner(1, 1, -1), corner(1, 1, 1), corner(1, -1, 1), u)
	addFace(corner(-1, -1, 1), corner(-1, 1, 1), corner(-1, 1, -1), corner(-1, -1, -1), mrctScale(u, -1))
	addFace(corner(-1, 1, -1), corner(-1, 1, 1), corner(1, 1, 1), corner(1, 1, -1), v)
	addFace(corner(-1, -1, 1), corner(-1, -1, -1), corner(1, -1, -1), corner(1, -1, 1), mrctScale(v, -1))
	addFace(corner(-1, -1, 1), corner(1, -1, 1), corner(1, 1, 1), corner(-1, 1, 1), w)
	addFace(corner(1, -1, -1), corner(-1, -1, -1), corner(-1, 1, -1), corner(1, 1, -1), mrctScale(w, -1))
}

// mrctAddBox adds an axis-aligned box spanning [x0,x1] x [y0,y1] x [z0,z1].
func mrctAddBox(m *mrctSubmesh, x0, y0, z0, x1, y1, z1 float64) {
	cx, cy, cz := 0.5*(x0+x1), 0.5*(y0+y1), 0.5*(z0+z1)
	hx, hy, hz := 0.5*math.Abs(x1-x0), 0.5*math.Abs(y1-y0), 0.5*math.Abs(z1-z0)
	mrctAddOrientedBox(m, mrctVec3{cx, cy, cz}, mrctVec3{1, 0, 0}, mrctVec3{0, 1, 0}, mrctVec3{0, 0, 1}, hx, hy, hz)
}

// mrctAddTubePath sweeps a circular tube of radius r along a 3D polyline using parallel-transport frames.
func mrctAddTubePath(m *mrctSubmesh, pts []mrctVec3, radius float64, sides int, closed, capEnds bool) {
	n := len(pts)
	if n < 2 || radius <= 0 || sides < 3 {
		return
	}
	tangents := make([]mrctVec3, n)
	for i := 0; i < n; i++ {
		var t mrctVec3
		switch {
		case closed:
			prev := pts[(i-1+n)%n]
			next := pts[(i+1)%n]
			t = mrctSub(next, prev)
		case i == 0:
			t = mrctSub(pts[1], pts[0])
		case i == n-1:
			t = mrctSub(pts[n-1], pts[n-2])
		default:
			t = mrctSub(pts[i+1], pts[i-1])
		}
		tangents[i] = mrctUnit(t)
	}

	uFrames := make([]mrctVec3, n)
	vFrames := make([]mrctVec3, n)
	u0, v0, _ := mrctOrthoBasis(tangents[0])
	uFrames[0], vFrames[0] = u0, v0

	for i := 1; i < n; i++ {
		// Parallel transport previous uFrame onto plane orthogonal to tangents[i].
		ti := tangents[i]
		prevU := uFrames[i-1]
		proj := mrctSub(prevU, mrctScale(ti, mrctDot(prevU, ti)))
		if mrctLen(proj) < 1e-6 {
			uFrames[i], vFrames[i], _ = mrctOrthoBasis(ti)
		} else {
			uFrames[i] = mrctUnit(proj)
			vFrames[i] = mrctUnit(mrctCross(ti, uFrames[i]))
		}
	}

	// Cumulative arc length for V coordinate.
	vCoords := make([]float64, n+1)
	arc := 0.0
	for i := 1; i < n; i++ {
		arc += mrctLen(mrctSub(pts[i], pts[i-1]))
		vCoords[i] = arc
	}
	if closed {
		arc += mrctLen(mrctSub(pts[0], pts[n-1]))
		vCoords[n] = arc
	}
	if arc < 1e-9 {
		arc = 1.0
	}
	for i := range vCoords {
		vCoords[i] /= arc
	}

	segCount := n - 1
	if closed {
		segCount = n
	}

	ringPtNorm := func(idx int, angle float64) (mrctVec3, mrctVec3) {
		c, s := math.Cos(angle), math.Sin(angle)
		dir := mrctAdd(mrctScale(uFrames[idx], c), mrctScale(vFrames[idx], s))
		return mrctAdd(pts[idx], mrctScale(dir, radius)), mrctUnit(dir)
	}

	for i := 0; i < segCount; i++ {
		i0 := i
		i1 := (i + 1) % n
		v0Coord := vCoords[i]
		v1Coord := vCoords[i+1]

		for s := 0; s < sides; s++ {
			a0 := 2.0 * math.Pi * float64(s) / float64(sides)
			a1 := 2.0 * math.Pi * float64(s+1) / float64(sides)
			u0Coord := float64(s) / float64(sides)
			u1Coord := float64(s+1) / float64(sides)

			p00, n00 := ringPtNorm(i0, a0)
			p01, n01 := ringPtNorm(i0, a1)
			p11, n11 := ringPtNorm(i1, a1)
			p10, n10 := ringPtNorm(i1, a0)

			va := m.AddVertex(p00.x, p00.y, p00.z, n00.x, n00.y, n00.z, u0Coord, v0Coord)
			vb := m.AddVertex(p01.x, p01.y, p01.z, n01.x, n01.y, n01.z, u1Coord, v0Coord)
			vc := m.AddVertex(p11.x, p11.y, p11.z, n11.x, n11.y, n11.z, u1Coord, v1Coord)
			vd := m.AddVertex(p10.x, p10.y, p10.z, n10.x, n10.y, n10.z, u0Coord, v1Coord)

			m.AddTri(va, vb, vc)
			m.AddTri(va, vc, vd)
		}
	}

	if !closed && capEnds {
		nStart := mrctScale(tangents[0], -1)
		cStart := m.AddVertex(pts[0].x, pts[0].y, pts[0].z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ringS := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(sides)
			pt, _ := ringPtNorm(0, a)
			ringS[s] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(a), 0.5+0.5*math.Sin(a))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(cStart, ringS[s+1], ringS[s])
		}

		nEnd := tangents[n-1]
		cEnd := m.AddVertex(pts[n-1].x, pts[n-1].y, pts[n-1].z, nEnd.x, nEnd.y, nEnd.z, 0.5, 0.5)
		ringE := make([]uint32, sides+1)
		for s := 0; s <= sides; s++ {
			a := 2.0 * math.Pi * float64(s) / float64(sides)
			pt, _ := ringPtNorm(n-1, a)
			ringE[s] = m.AddVertex(pt.x, pt.y, pt.z, nEnd.x, nEnd.y, nEnd.z, 0.5+0.5*math.Cos(a), 0.5+0.5*math.Sin(a))
		}
		for s := 0; s < sides; s++ {
			m.AddTri(cEnd, ringE[s], ringE[s+1])
		}
	}
}

// mrctAddBoltRing places hex bolt heads evenly around a horizontal flange circle at height y.
func mrctAddBoltRing(m *mrctSubmesh, y, ringR, boltR, boltH float64, count int, angleOffset float64) {
	if count <= 0 || boltR <= 0 || boltH <= 0 {
		return
	}
	for i := 0; i < count; i++ {
		a := angleOffset + 2.0*math.Pi*float64(i)/float64(count)
		bx := ringR * math.Cos(a)
		bz := ringR * math.Sin(a)
		mrctAddCylinder(m, mrctVec3{bx, y, bz}, mrctVec3{bx, y + boltH*0.28, bz}, boltR*1.25, boltR*1.25, 8, a, false, false, true)
		mrctAddCylinder(m, mrctVec3{bx, y + boltH*0.24, bz}, mrctVec3{bx, y + boltH, bz}, boltR, boltR, 6, a, true, false, true)
	}
}

// mrctAddFacetedCrystal adds a double-terminated multi-tier faceted crystal centered at center.
func mrctAddFacetedCrystal(m *mrctSubmesh, center mrctVec3, radius, halfHeight float64, facets int, rotOffset float64) {
	if facets < 5 || radius <= 0 || halfHeight <= 0 {
		return
	}
	topTip := mrctVec3{center.x, center.y + halfHeight, center.z}
	botTip := mrctVec3{center.x, center.y - halfHeight, center.z}
	upperY := center.y + halfHeight*0.42
	lowerY := center.y - halfHeight*0.42
	upperR := radius * 0.88
	lowerR := radius * 0.88

	ringPt := func(y, r, a float64) mrctVec3 {
		return mrctVec3{center.x + r*math.Cos(a), y, center.z + r*math.Sin(a)}
	}

	for i := 0; i < facets; i++ {
		a0 := rotOffset + 2.0*math.Pi*float64(i)/float64(facets)
		a1 := rotOffset + 2.0*math.Pi*float64(i+1)/float64(facets)
		u0 := float64(i) / float64(facets)
		u1 := float64(i+1) / float64(facets)
		um := 0.5 * (u0 + u1)

		// Slight faceted radius modulation for natural crystal asymmetry.
		rMod0 := 1.0 + 0.06*math.Cos(float64(i)*2.3)
		rMod1 := 1.0 + 0.06*math.Cos(float64(i+1)*2.3)

		uP0 := ringPt(upperY, upperR*rMod0, a0)
		uP1 := ringPt(upperY, upperR*rMod1, a1)
		mP0 := ringPt(center.y, radius*rMod0, a0)
		mP1 := ringPt(center.y, radius*rMod1, a1)
		lP0 := ringPt(lowerY, lowerR*rMod0, a0)
		lP1 := ringPt(lowerY, lowerR*rMod1, a1)

		// Upper pyramid crown (outward CCW viewed from outside).
		m.AddFlatTri(uP0, topTip, uP1, u0, 0.72, um, 1.0, u1, 0.72)
		// Upper-mid bevel band.
		m.AddFlatTri(mP0, uP0, uP1, u0, 0.50, u0, 0.72, u1, 0.72)
		m.AddFlatTri(mP0, uP1, mP1, u0, 0.50, u1, 0.72, u1, 0.50)
		// Lower-mid bevel band.
		m.AddFlatTri(lP0, mP0, mP1, u0, 0.28, u0, 0.50, u1, 0.50)
		m.AddFlatTri(lP0, mP1, lP1, u0, 0.28, u1, 0.50, u1, 0.28)
		// Lower pyramid termination.
		m.AddFlatTri(lP1, botTip, lP0, u1, 0.28, um, 0.0, u0, 0.28)
	}
}

// mrctBuildTokamak builds a toroidal plasma fusion core surrounded by radial D-shaped
// superconducting magnet coils, a central solenoid column, coolant manifold pipes, and a circular catwalk base.
func mrctBuildTokamak(cfg mrctNormalizedOpts, rng *mrctRNG, p mrctParts) {
	R := cfg.radius
	H := cfg.height
	segs := cfg.segments
	phase := rng.Float64() * 2.0 * math.Pi / float64(cfg.coilCount)

	// 1. Circular stepped catwalk base (grounded at Y = 0).
	baseProfile := []mrctProfilePt{
		{y: 0.000 * H, r: 1.00 * R},
		{y: 0.055 * H, r: 1.00 * R},
		{y: 0.068 * H, r: 0.96 * R},
		{y: 0.095 * H, r: 0.96 * R},
		{y: 0.105 * H, r: 0.84 * R},
		{y: 0.135 * H, r: 0.80 * R},
	}
	mrctAddLathe(p.base, baseProfile, segs, true, true)

	// Hazard toe-kick ring around the catwalk perimeter.
	mrctAddTorus(p.hazard, mrctVec3{0, 0.068 * H, 0}, mrctVec3{0, 1, 0}, 0.98*R, 0.014*math.Min(R, H), segs, 8)

	// Catwalk safety handrail & stanchions.
	railY := 0.21 * H
	midRailY := 0.155 * H
	railR := 0.94 * R
	railTubeR := 0.011 * math.Min(R, H)
	mrctAddTorus(p.hazard, mrctVec3{0, railY, 0}, mrctVec3{0, 1, 0}, railR, railTubeR, segs, 8)
	mrctAddTorus(p.base, mrctVec3{0, midRailY, 0}, mrctVec3{0, 1, 0}, railR, railTubeR*0.75, segs, 6)
	postCount := cfg.coilCount
	if postCount < 8 {
		postCount = 8
	}
	for i := 0; i < postCount; i++ {
		a := phase + 2.0*math.Pi*float64(i)/float64(postCount)
		px, pz := railR*math.Cos(a), railR*math.Sin(a)
		mrctAddCylinder(p.base, mrctVec3{px, 0.095 * H, pz}, mrctVec3{px, railY, pz}, railTubeR, railTubeR, 6, a, false, false, true)
	}

	// 2. Central solenoid column reaching exact Y = H.
	solR := 0.19 * R
	solProfile := []mrctProfilePt{
		{y: 0.120 * H, r: solR * 1.45},
		{y: 0.180 * H, r: solR * 1.25},
		{y: 0.220 * H, r: solR},
		{y: 0.840 * H, r: solR},
		{y: 0.880 * H, r: solR * 1.38},
		{y: 0.935 * H, r: solR * 1.38},
		{y: 0.955 * H, r: solR * 1.05},
		{y: 0.982 * H, r: solR * 0.72},
		{y: 1.000 * H, r: solR * 0.48},
	}
	mrctAddLathe(p.chassis, solProfile, segs, false, true)

	// Upper and lower crown collector flanges + hazard warning band.
	mrctAddCylinder(p.hazard, mrctVec3{0, 0.895 * H, 0}, mrctVec3{0, 0.922 * H, 0}, solR*1.43, solR*1.43, segs, 0, false, true, true)
	mrctAddBoltRing(p.coils, 0.935*H, solR*1.20, 0.018*R, 0.014*H, cfg.coilCount, phase)

	// Stacked poloidal solenoid windings along the central column.
	coilSegs := mrctClampInt(segs/2, 8, 24)
	for i := 0; i < cfg.rings; i++ {
		t := float64(i+1) / float64(cfg.rings+1)
		y := (0.24 + 0.58*t) * H
		mrctAddTorus(p.coils, mrctVec3{0, y, 0}, mrctVec3{0, 1, 0}, solR*1.08, 0.022*math.Min(R, H), segs, 8)
	}

	// 3. Toroidal plasma containment core (emissive).
	torusY := 0.53 * H
	majorR := 0.52 * R
	minorR := math.Min(0.155*R, 0.165*H)
	mrctAddTorus(p.core, mrctVec3{0, torusY, 0}, mrctVec3{0, 1, 0}, majorR, minorR, segs, coilSegs)

	// Poloidal equilibrium field rings above and below the plasma torus.
	for i := 0; i < cfg.rings; i++ {
		frac := float64(i)/float64(cfg.rings-1)*2.0 - 1.0 // -1 .. +1
		ringY := torusY + frac*minorR*1.62
		ringRad := majorR + (1.0-math.Abs(frac)*0.45)*minorR*1.45
		mrctAddTorus(p.chassis, mrctVec3{0, ringY, 0}, mrctVec3{0, 1, 0}, ringRad, 0.024*math.Min(R, H), segs, 8)
	}

	// 4. Radial D-shaped superconducting toroidal field magnet coils.
	dPts := 16
	coilTubeR := math.Min(0.042*R, 0.038*H)
	innerX := solR * 1.18
	outerX := 0.80 * R
	halfSpanY := math.Min(0.29*H, 0.36*R)
	for i := 0; i < cfg.coilCount; i++ {
		a := phase + 2.0*math.Pi*float64(i)/float64(cfg.coilCount)
		ca, sa := math.Cos(a), math.Sin(a)
		loop := make([]mrctVec3, 0, dPts)
		for k := 0; k < dPts; k++ {
			theta := 2.0 * math.Pi * float64(k) / float64(dPts)
			// D-shape profile: flat inner leg at innerX, curved outer arch to outerX.
			var rad, dy float64
			ct := math.Cos(theta)
			st := math.Sin(theta)
			if ct < -0.35 {
				rad = innerX
				dy = st * halfSpanY * 0.92
			} else {
				u := (ct + 0.35) / 1.35 // 0..1
				rad = innerX + (outerX-innerX)*math.Pow(u, 0.78)
				dy = st * halfSpanY * (1.0 + 0.14*u*(1.0-u))
			}
			loop = append(loop, mrctVec3{rad * ca, torusY + dy, rad * sa})
		}
		mrctAddTubePath(p.coils, loop, coilTubeR, 8, true, false)

		// Armored support cradle foot connecting coil bottom to base deck.
		footX := 0.56 * R
		footDir := mrctVec3{ca, 0, sa}
		tangDir := mrctVec3{-sa, 0, ca}
		mrctAddOrientedBox(p.chassis,
			mrctVec3{footX * ca, 0.18 * H, footX * sa},
			footDir, mrctVec3{0, 1, 0}, tangDir,
			0.11*R, 0.075*H, coilTubeR*1.25)
	}

	// 5. Radial coolant manifold pipes arching from outer base into upper/mid cryostat ring.
	pipeR := math.Min(0.032*R, 0.028*H)
	for i := 0; i < cfg.pipeCount; i++ {
		a := phase + math.Pi/float64(cfg.coilCount) + 2.0*math.Pi*float64(i)/float64(cfg.pipeCount)
		ca, sa := math.Cos(a), math.Sin(a)
		path := []mrctVec3{
			{0.85 * R * ca, 0.10 * H, 0.85 * R * sa},
			{0.88 * R * ca, 0.32 * H, 0.88 * R * sa},
			{0.84 * R * ca, 0.66 * H, 0.84 * R * sa},
			{0.70 * R * ca, 0.84 * H, 0.70 * R * sa},
			{solR * 1.32 * ca, 0.89 * H, solR * 1.32 * sa},
		}
		mrctAddTubePath(p.coils, path, pipeR, 8, false, true)
		// Base manifold collar & hazard valve ring.
		mrctAddCylinder(p.chassis,
			mrctVec3{0.85 * R * ca, 0.095 * H, 0.85 * R * sa},
			mrctVec3{0.85 * R * ca, 0.165 * H, 0.85 * R * sa},
			pipeR*1.65, pipeR*1.55, 10, a, false, true, true)
		mrctAddCylinder(p.hazard,
			mrctVec3{0.88 * R * ca, 0.34 * H, 0.88 * R * sa},
			mrctVec3{0.88 * R * ca, 0.39 * H, 0.88 * R * sa},
			pipeR*1.45, pipeR*1.45, 10, a, false, true, true)
	}
}

// mrctBuildWarp builds a tall vertical starship dilithium/antimatter core with segmented pulsing
// energy rings, upper/lower injector domes, and four armored containment struts.
func mrctBuildWarp(cfg mrctNormalizedOpts, rng *mrctRNG, p mrctParts) {
	R := cfg.radius
	H := cfg.height
	segs := cfg.segments
	phase := rng.Float64() * math.Pi * 0.5

	// 1. Heavy deck mounting flange & lower antimatter housing (grounded at Y = 0).
	baseProfile := []mrctProfilePt{
		{y: 0.000 * H, r: 0.96 * R},
		{y: 0.050 * H, r: 0.96 * R},
		{y: 0.075 * H, r: 0.84 * R},
		{y: 0.110 * H, r: 0.74 * R},
	}
	mrctAddLathe(p.base, baseProfile, segs, true, true)
	mrctAddTorus(p.hazard, mrctVec3{0, 0.062 * H, 0}, mrctVec3{0, 1, 0}, 0.90*R, 0.016*math.Min(R, H), segs, 8)

	// 2. Lower injector dome (0.11*H .. 0.25*H).
	lowerDome := []mrctProfilePt{
		{y: 0.110 * H, r: 0.68 * R},
		{y: 0.145 * H, r: 0.64 * R},
		{y: 0.185 * H, r: 0.54 * R},
		{y: 0.220 * H, r: 0.40 * R},
		{y: 0.245 * H, r: 0.32 * R},
	}
	mrctAddLathe(p.chassis, lowerDome, segs, false, true)
	mrctAddBoltRing(p.coils, 0.110*H, 0.78*R, 0.022*R, 0.016*H, 12, phase)

	// 3. Upper matter-injector dome reaching exact Y = H (0.76*H .. 1.00*H).
	upperDome := []mrctProfilePt{
		{y: 0.755 * H, r: 0.34 * R},
		{y: 0.785 * H, r: 0.44 * R},
		{y: 0.825 * H, r: 0.62 * R},
		{y: 0.865 * H, r: 0.68 * R},
		{y: 0.905 * H, r: 0.64 * R},
		{y: 0.945 * H, r: 0.48 * R},
		{y: 0.975 * H, r: 0.30 * R},
		{y: 1.000 * H, r: 0.22 * R},
	}
	mrctAddLathe(p.chassis, upperDome, segs, true, true)
	mrctAddCylinder(p.hazard, mrctVec3{0, 0.850 * H, 0}, mrctVec3{0, 0.880 * H, 0}, 0.70*R, 0.70*R, segs, 0, false, true, true)

	// 4. Vertical glowing warp plasma core column with central dilithium reaction bulge.
	coreProfile := []mrctProfilePt{
		{y: 0.240 * H, r: 0.24 * R},
		{y: 0.360 * H, r: 0.22 * R},
		{y: 0.445 * H, r: 0.34 * R},
		{y: 0.500 * H, r: 0.39 * R},
		{y: 0.555 * H, r: 0.34 * R},
		{y: 0.640 * H, r: 0.22 * R},
		{y: 0.760 * H, r: 0.24 * R},
	}
	mrctAddLathe(p.core, coreProfile, segs, true, true)

	// Segmented pulsing energy rings + metallic magnetic constrictor collars.
	ringTubeR := math.Min(0.036*R, 0.022*H)
	for i := 0; i < cfg.rings; i++ {
		t := float64(i+1) / float64(cfg.rings+1)
		y := (0.25 + 0.50*t) * H
		bulge := math.Exp(-math.Pow((t-0.5)*3.4, 2))
		rRing := (0.31 + 0.14*bulge) * R
		// Pulsing emissive plasma ring.
		mrctAddTorus(p.core, mrctVec3{0, y, 0}, mrctVec3{0, 1, 0}, rRing, ringTubeR*0.85, segs, 8)
		// Outer metallic magnetic constrictor ring.
		mrctAddTorus(p.coils, mrctVec3{0, y, 0}, mrctVec3{0, 1, 0}, rRing+0.075*R, ringTubeR, segs, 8)
	}

	// Radial field-stabilizer fins around the dilithium chamber (controlled by coilCount).
	for i := 0; i < cfg.coilCount; i++ {
		a := phase + 2.0*math.Pi*float64(i)/float64(cfg.coilCount)
		ca, sa := math.Cos(a), math.Sin(a)
		radDir := mrctVec3{ca, 0, sa}
		tangDir := mrctVec3{-sa, 0, ca}
		mrctAddOrientedBox(p.coils,
			mrctVec3{0.48 * R * ca, 0.50 * H, 0.48 * R * sa},
			radDir, mrctVec3{0, 1, 0}, tangDir,
			0.065*R, 0.065*H, 0.015*R)
	}

	// 5. Four armored containment struts framing the vertical core.
	for i := 0; i < 4; i++ {
		a := phase + math.Pi*0.25 + float64(i)*math.Pi*0.5
		ca, sa := math.Cos(a), math.Sin(a)
		radDir := mrctVec3{ca, 0, sa}
		tangDir := mrctVec3{-sa, 0, ca}

		// Lower angled knee.
		mrctAddCylinder(p.chassis,
			mrctVec3{0.82 * R * ca, 0.06 * H, 0.82 * R * sa},
			mrctVec3{0.68 * R * ca, 0.24 * H, 0.68 * R * sa},
			0.078*R, 0.068*R, 6, a, true, true, true)
		// Main vertical armored column.
		mrctAddOrientedBox(p.chassis,
			mrctVec3{0.68 * R * ca, 0.52 * H, 0.68 * R * sa},
			radDir, mrctVec3{0, 1, 0}, tangDir,
			0.072*R, 0.30*H, 0.058*R)
		// Hazard stripe plate on outer face of strut.
		mrctAddOrientedBox(p.hazard,
			mrctVec3{0.755 * R * ca, 0.50 * H, 0.755 * R * sa},
			radDir, mrctVec3{0, 1, 0}, tangDir,
			0.012*R, 0.14*H, 0.042*R)
		// Upper angled brace into top injector dome.
		mrctAddCylinder(p.chassis,
			mrctVec3{0.68 * R * ca, 0.80 * H, 0.68 * R * sa},
			mrctVec3{0.58 * R * ca, 0.90 * H, 0.58 * R * sa},
			0.068*R, 0.056*R, 6, a, true, true, true)
	}

	// 6. Vertical plasma transfer conduits (pipeCount).
	pipeR := math.Min(0.028*R, 0.022*H)
	for i := 0; i < cfg.pipeCount; i++ {
		a := phase + 2.0*math.Pi*float64(i)/float64(cfg.pipeCount)
		ca, sa := math.Cos(a), math.Sin(a)
		path := []mrctVec3{
			{0.76 * R * ca, 0.08 * H, 0.76 * R * sa},
			{0.60 * R * ca, 0.22 * H, 0.60 * R * sa},
			{0.58 * R * ca, 0.78 * H, 0.58 * R * sa},
			{0.60 * R * ca, 0.87 * H, 0.60 * R * sa},
		}
		mrctAddTubePath(p.coils, path, pipeR, 8, false, true)
	}
}

// mrctBuildFission builds an industrial pressurized steel reactor vessel with bolted domed head,
// control-rod drive tubes, heavy coolant intake pipes, and a radiation hazard collar.
func mrctBuildFission(cfg mrctNormalizedOpts, rng *mrctRNG, p mrctParts) {
	R := cfg.radius
	H := cfg.height
	segs := cfg.segments
	phase := rng.Float64() * math.Pi * 0.25

	// 1. Heavy industrial concrete/steel containment pedestal (grounded at Y = 0).
	baseProfile := []mrctProfilePt{
		{y: 0.000 * H, r: 0.96 * R},
		{y: 0.075 * H, r: 0.96 * R},
		{y: 0.115 * H, r: 0.82 * R},
		{y: 0.140 * H, r: 0.64 * R},
	}
	mrctAddLathe(p.base, baseProfile, segs, true, true)

	// Radial pedestal support gussets.
	for i := 0; i < 8; i++ {
		a := phase + 2.0*math.Pi*float64(i)/8.0
		ca, sa := math.Cos(a), math.Sin(a)
		mrctAddOrientedBox(p.base,
			mrctVec3{0.76 * R * ca, 0.12 * H, 0.76 * R * sa},
			mrctVec3{ca, 0, sa}, mrctVec3{0, 1, 0}, mrctVec3{-sa, 0, ca},
			0.14*R, 0.065*H, 0.032*R)
	}

	// 2. Pressurized steel reactor vessel with bolted flange and domed head.
	vesselR := 0.56 * R
	flangeR := 0.66 * R
	vesselProfile := []mrctProfilePt{
		{y: 0.130 * H, r: vesselR * 0.96},
		{y: 0.180 * H, r: vesselR},
		{y: 0.620 * H, r: vesselR},
		// Heavy bolted main closure flange.
		{y: 0.635 * H, r: flangeR},
		{y: 0.695 * H, r: flangeR},
		{y: 0.708 * H, r: vesselR * 0.98},
		// Domed steel reactor head.
		{y: 0.745 * H, r: vesselR * 0.91},
		{y: 0.785 * H, r: vesselR * 0.76},
		{y: 0.820 * H, r: vesselR * 0.54},
		{y: 0.845 * H, r: vesselR * 0.28},
		{y: 0.855 * H, r: vesselR * 0.10},
	}
	mrctAddLathe(p.chassis, vesselProfile, segs, false, true)

	// Flange closure studs/bolts around the main head flange.
	boltCount := cfg.coilCount * 2
	if boltCount < 12 {
		boltCount = 12
	}
	if boltCount > 36 {
		boltCount = 36
	}
	mrctAddBoltRing(p.coils, 0.695*H, flangeR*0.91, 0.019*R, 0.022*H, boltCount, phase)

	// 3. Stiffening rings & Cherenkov core viewport band (controlled by rings).
	for i := 0; i < cfg.rings; i++ {
		t := float64(i+1) / float64(cfg.rings+1)
		y := (0.20 + 0.40*t) * H
		mrctAddTorus(p.chassis, mrctVec3{0, y, 0}, mrctVec3{0, 1, 0}, vesselR*1.01, 0.016*math.Min(R, H), segs, 8)
	}
	// Glowing Cherenkov diagnostic sight-glass ports around mid-vessel.
	portCount := mrctClampInt(cfg.pipeCount, 4, 12)
	for i := 0; i < portCount; i++ {
		a := phase + math.Pi/float64(portCount) + 2.0*math.Pi*float64(i)/float64(portCount)
		ca, sa := math.Cos(a), math.Sin(a)
		pIn := mrctVec3{vesselR * 0.92 * ca, 0.44 * H, vesselR * 0.92 * sa}
		pMid := mrctVec3{vesselR * 1.04 * ca, 0.44 * H, vesselR * 1.04 * sa}
		pOut := mrctVec3{vesselR * 1.08 * ca, 0.44 * H, vesselR * 1.08 * sa}
		mrctAddCylinder(p.coils, pIn, pMid, 0.055*R, 0.055*R, 10, a, false, false, true)
		mrctAddCylinder(p.core, pMid, pOut, 0.040*R, 0.038*R, 10, a, false, false, true)
	}

	// 4. Radiation hazard warning collar encircling vessel waist & base skirt.
	mrctAddCylinder(p.hazard, mrctVec3{0, 0.560 * H, 0}, mrctVec3{0, 0.618 * H, 0}, vesselR*1.035, vesselR*1.035, segs, 0, false, true, true)
	mrctAddCylinder(p.hazard, mrctVec3{0, 0.075 * H, 0}, mrctVec3{0, 0.105 * H, 0}, 0.94*R, 0.90*R, segs, 0, false, true, true)

	// 5. Control-rod drive tubes (CRDM) rising from the domed head to exact Y = H.
	// Center rod always reaches exact Y = H; remaining coilCount-1 arranged on inner/outer rings.
	rodR := math.Min(0.030*R, 0.028*H)
	mrctAddCylinder(p.chassis, mrctVec3{0, 0.83 * H, 0}, mrctVec3{0, 0.975 * H, 0}, rodR*1.15, rodR*1.15, 10, 0, false, false, true)
	mrctAddCylinder(p.coils, mrctVec3{0, 0.960 * H, 0}, mrctVec3{0, 0.988 * H, 0}, rodR*1.45, rodR*1.45, 10, 0, false, true, true)
	mrctAddCylinder(p.core, mrctVec3{0, 0.985 * H, 0}, mrctVec3{0, 1.000 * H, 0}, rodR*0.85, rodR*0.75, 10, 0, false, false, true)

	outerRods := cfg.coilCount - 1
	for i := 0; i < outerRods; i++ {
		a := phase + 2.0*math.Pi*float64(i)/float64(outerRods)
		ringFrac := 0.34
		if outerRods > 8 && i%2 == 1 {
			ringFrac = 0.56
		}
		rr := vesselR * ringFrac
		rx, rz := rr*math.Cos(a), rr*math.Sin(a)
		rodTop := (0.945 + 0.035*rng.Float64()) * H
		mrctAddCylinder(p.chassis, mrctVec3{rx, 0.78 * H, rz}, mrctVec3{rx, rodTop, rz}, rodR, rodR, 8, a, false, false, true)
		mrctAddCylinder(p.coils, mrctVec3{rx, rodTop - 0.022*H, rz}, mrctVec3{rx, rodTop + 0.008*H, rz}, rodR*1.32, rodR*1.32, 8, a, false, true, true)
		mrctAddCylinder(p.core, mrctVec3{rx, rodTop + 0.006*H, rz}, mrctVec3{rx, rodTop + 0.016*H, rz}, rodR*0.70, rodR*0.60, 8, a, false, false, true)
	}

	// 6. Heavy coolant intake/outlet pipes with flanged nozzles and floor elbows (pipeCount).
	pipeR := math.Min(0.068*R, 0.050*H)
	for i := 0; i < cfg.pipeCount; i++ {
		a := phase + 2.0*math.Pi*float64(i)/float64(cfg.pipeCount)
		ca, sa := math.Cos(a), math.Sin(a)
		nozzleY := 0.48 * H
		if i%2 == 1 {
			nozzleY = 0.34 * H
		}
		path := []mrctVec3{
			{vesselR * 0.90 * ca, nozzleY, vesselR * 0.90 * sa},
			{0.82 * R * ca, nozzleY, 0.82 * R * sa},
			{0.88 * R * ca, nozzleY - 0.06*H, 0.88 * R * sa},
			{0.88 * R * ca, 0.075 * H, 0.88 * R * sa},
		}
		mrctAddTubePath(p.coils, path, pipeR, 10, false, true)
		// Vessel nozzle flange collar.
		mrctAddCylinder(p.chassis,
			mrctVec3{vesselR * 0.96 * ca, nozzleY, vesselR * 0.96 * sa},
			mrctVec3{vesselR * 1.12 * ca, nozzleY, vesselR * 1.12 * sa},
			pipeR*1.45, pipeR*1.35, 10, a, false, true, true)
		// Floor intake collar.
		mrctAddCylinder(p.base,
			mrctVec3{0.88 * R * ca, 0.065 * H, 0.88 * R * sa},
			mrctVec3{0.88 * R * ca, 0.135 * H, 0.88 * R * sa},
			pipeR*1.45, pipeR*1.35, 10, a, false, true, true)
	}
}

// mrctBuildArcane builds an ornate bronze/obsidian containment cradle holding a faceted levitating
// crystal core with concentric rune gimbal rings.
func mrctBuildArcane(cfg mrctNormalizedOpts, rng *mrctRNG, p mrctParts) {
	R := cfg.radius
	H := cfg.height
	segs := cfg.segments
	phase := rng.Float64() * math.Pi * 0.25

	// 1. Stepped obsidian ritual plinth (grounded at Y = 0).
	plinthSegs := 8
	if segs >= 24 {
		plinthSegs = 12
	}
	baseProfile := []mrctProfilePt{
		{y: 0.000 * H, r: 0.98 * R},
		{y: 0.045 * H, r: 0.98 * R},
		{y: 0.060 * H, r: 0.86 * R},
		{y: 0.105 * H, r: 0.82 * R},
		{y: 0.125 * H, r: 0.68 * R},
		{y: 0.150 * H, r: 0.60 * R},
	}
	mrctAddLathe(p.base, baseProfile, plinthSegs, true, true)

	// Inlaid bronze molding & glowing rune basin ring on the plinth.
	mrctAddTorus(p.coils, mrctVec3{0, 0.105 * H, 0}, mrctVec3{0, 1, 0}, 0.82*R, 0.018*math.Min(R, H), segs, 8)
	mrctAddTorus(p.hazard, mrctVec3{0, 0.148 * H, 0}, mrctVec3{0, 1, 0}, 0.54*R, 0.016*math.Min(R, H), segs, 8)
	mrctAddTorus(p.core, mrctVec3{0, 0.155 * H, 0}, mrctVec3{0, 1, 0}, 0.34*R, 0.014*math.Min(R, H), segs, 8)

	// 2. Ornate bronze/obsidian containment cradle claws curving around the floating crystal (coilCount).
	clawR := math.Min(0.036*R, 0.030*H)
	for i := 0; i < cfg.coilCount; i++ {
		a := phase + 2.0*math.Pi*float64(i)/float64(cfg.coilCount)
		ca, sa := math.Cos(a), math.Sin(a)
		path := []mrctVec3{
			{0.76 * R * ca, 0.10 * H, 0.76 * R * sa},
			{0.86 * R * ca, 0.28 * H, 0.86 * R * sa},
			{0.82 * R * ca, 0.54 * H, 0.82 * R * sa},
			{0.66 * R * ca, 0.78 * H, 0.66 * R * sa},
			{0.42 * R * ca, 0.92 * H, 0.42 * R * sa},
			{0.24 * R * ca, 0.965 * H, 0.24 * R * sa},
		}
		mrctAddTubePath(p.chassis, path, clawR, 6, false, true)
		// Decorative bronze cuff near waist & tip finial.
		mrctAddCylinder(p.coils,
			mrctVec3{0.84 * R * ca, 0.46 * H, 0.84 * R * sa},
			mrctVec3{0.82 * R * ca, 0.56 * H, 0.82 * R * sa},
			clawR*1.45, clawR*1.45, 8, a, false, true, true)
	}

	// Upper bronze crown halo & spire finial reaching exact Y = H.
	mrctAddTorus(p.coils, mrctVec3{0, 0.965 * H, 0}, mrctVec3{0, 1, 0}, 0.24*R, 0.024*math.Min(R, H), segs, 8)
	mrctAddCylinder(p.coils, mrctVec3{0, 0.955 * H, 0}, mrctVec3{0, 1.000 * H, 0}, 0.065*R, 0.012*R, 8, phase, true, true, true)

	// 3. Faceted levitating crystal core at center (0.34*H .. 0.78*H).
	crystalY := 0.55 * H
	crystalR := 0.23 * R
	crystalHalfH := 0.23 * H
	mrctAddFacetedCrystal(p.core, mrctVec3{0, crystalY, 0}, crystalR, crystalHalfH, 7, phase)

	// Small orbiting crystal focus shards.
	for i := 0; i < 4; i++ {
		a := phase + float64(i)*math.Pi*0.5 + 0.35
		sr := 0.36 * R
		sy := crystalY + (float64(i%2)*2.0-1.0)*0.07*H
		mrctAddFacetedCrystal(p.core, mrctVec3{sr * math.Cos(a), sy, sr * math.Sin(a)}, 0.048*R, 0.055*H, 5, a)
	}

	// 4. Concentric tilted rune gimbal rings orbiting the crystal (rings).
	gimbalTubeR := math.Min(0.022*R, 0.018*H)
	for i := 0; i < cfg.rings; i++ {
		frac := float64(i) / float64(cfg.rings)
		ringRad := (0.40 + 0.30*frac) * R
		tiltX := 0.32 + 0.95*frac + (rng.Float64()-0.5)*0.18
		tiltZ := 0.22 + 0.75*(1.0-frac) + (rng.Float64()-0.5)*0.18
		axis := mrctUnit(mrctVec3{math.Sin(tiltX), math.Cos(tiltX) * math.Cos(tiltZ), math.Sin(tiltZ)})
		mrctAddTorus(p.coils, mrctVec3{0, crystalY, 0}, axis, ringRad, gimbalTubeR, segs, 8)

		// Raised rune accent studs around each gimbal ring.
		uAx, vAx, _ := mrctOrthoBasis(axis)
		studCount := 6
		for s := 0; s < studCount; s++ {
			sa := 2.0 * math.Pi * float64(s) / float64(studCount)
			dir := mrctAdd(mrctScale(uAx, math.Cos(sa)), mrctScale(vAx, math.Sin(sa)))
			pos := mrctAdd(mrctVec3{0, crystalY, 0}, mrctScale(dir, ringRad))
			mrctAddOrientedBox(p.hazard, pos, dir, axis, mrctCross(axis, dir), gimbalTubeR*1.5, gimbalTubeR*1.4, gimbalTubeR*1.1)
		}
	}

	// 5. Arcane energy siphon pillars around the plinth perimeter (pipeCount).
	pillarR := math.Min(0.042*R, 0.032*H)
	for i := 0; i < cfg.pipeCount; i++ {
		a := phase + math.Pi/float64(cfg.pipeCount) + 2.0*math.Pi*float64(i)/float64(cfg.pipeCount)
		ca, sa := math.Cos(a), math.Sin(a)
		px, pz := 0.88*R*ca, 0.88*R*sa
		pH := (0.28 + 0.06*rng.Float64()) * H
		mrctAddCylinder(p.chassis, mrctVec3{px, 0.045 * H, pz}, mrctVec3{px, pH, pz}, pillarR*1.1, pillarR*0.85, 6, a, true, false, true)
		mrctAddFacetedCrystal(p.core, mrctVec3{px, pH + 0.035*H, pz}, pillarR*0.75, 0.038*H, 5, a)
	}
}

// mrctBuildCompact builds a boxy tactical outpost power unit with ribbed radiator fins,
// armored roll cage, status console, and glowing fuel cell cylinder.
func mrctBuildCompact(cfg mrctNormalizedOpts, rng *mrctRNG, p mrctParts) {
	R := cfg.radius
	H := cfg.height
	segs := cfg.segments

	halfW := 0.86 * R
	halfD := 0.68 * R
	cageR := math.Min(0.036*R, 0.032*H)
	chassisTop := 0.80 * H
	baseTop := 0.11 * H

	// 1. Heavy tactical skid frame & corner shock pads (grounded at Y = 0).
	mrctAddBox(p.base, -halfW, 0.00*H, -halfD, halfW, 0.055*H, -halfD+0.18*R)
	mrctAddBox(p.base, -halfW, 0.00*H, halfD-0.18*R, halfW, 0.055*H, halfD)
	// Cross-beams and central generator deck.
	mrctAddBox(p.base, -halfW*0.92, 0.045*H, -halfD*0.88, halfW*0.92, baseTop, halfD*0.88)

	// 2. Main boxy armored generator housing with recessed fuel bay on +X/+Z corner.
	bodyX0, bodyX1 := -halfW*0.82, halfW*0.42
	bodyZ0, bodyZ1 := -halfD*0.78, halfD*0.78
	mrctAddBox(p.chassis, bodyX0, baseTop, bodyZ0, bodyX1, chassisTop, bodyZ1)
	// Rear armored fuel-bay backing bulkhead.
	mrctAddBox(p.chassis, bodyX1, baseTop, bodyZ0, halfW*0.82, chassisTop*0.92, 0.06*halfD)
	// Top exhaust shroud & vent block.
	mrctAddBox(p.chassis, bodyX0+0.08*R, chassisTop, bodyZ0+0.10*R, bodyX1-0.06*R, 0.89*H, bodyZ1-0.10*R)
	mrctAddBox(p.hazard, bodyX0+0.10*R, 0.89*H, bodyZ0+0.12*R, bodyX1-0.08*R, 0.915*H, bodyZ1-0.12*R)

	// Hazard bumper accent strips along base perimeter.
	mrctAddBox(p.hazard, -halfW*0.95, 0.055*H, halfD*0.86, halfW*0.95, 0.098*H, halfD*0.91)
	mrctAddBox(p.hazard, -halfW*0.95, 0.055*H, -halfD*0.91, halfW*0.95, 0.098*H, -halfD*0.86)

	// 3. Ribbed radiator fins on -X and -Z sides (coilCount).
	finThick := (bodyZ1 - bodyZ0) * 0.86 / float64(cfg.coilCount*2+1)
	for i := 0; i < cfg.coilCount; i++ {
		t := (float64(i) + 0.5) / float64(cfg.coilCount)
		fz := bodyZ0*0.88 + t*(bodyZ1-bodyZ0)*0.88
		mrctAddBox(p.coils, bodyX0-0.11*R, baseTop+0.08*H, fz-finThick*0.45, bodyX0, chassisTop-0.08*H, fz+finThick*0.45)
	}
	backFinCount := mrctClampInt(cfg.coilCount/2, 3, 16)
	backFinW := (bodyX1 - bodyX0) * 0.86 / float64(backFinCount*2+1)
	for i := 0; i < backFinCount; i++ {
		t := (float64(i) + 0.5) / float64(backFinCount)
		fx := bodyX0*0.90 + t*(bodyX1-bodyX0)*0.86
		mrctAddBox(p.coils, fx-backFinW*0.45, baseTop+0.10*H, bodyZ0-0.09*R, fx+backFinW*0.45, chassisTop-0.10*H, bodyZ0)
	}

	// 4. Glowing cylindrical fuel cell cartridge seated in the +X/+Z recessed bay.
	cellX := halfW * 0.62
	cellZ := halfD * 0.42
	cellR := math.Min(0.18*R, 0.22*halfD)
	cellY0 := baseTop + 0.06*H
	cellY1 := chassisTop - 0.06*H
	// Metallic lower & upper fuel cell sockets.
	mrctAddCylinder(p.coils, mrctVec3{cellX, baseTop, cellZ}, mrctVec3{cellX, cellY0 + 0.02*H, cellZ}, cellR*1.25, cellR*1.18, segs, 0, false, true, true)
	mrctAddCylinder(p.coils, mrctVec3{cellX, cellY1 - 0.02*H, cellZ}, mrctVec3{cellX, chassisTop + 0.04*H, cellZ}, cellR*1.18, cellR*1.25, segs, 0, false, true, true)
	// Glowing fuel cell core.
	mrctAddCylinder(p.core, mrctVec3{cellX, cellY0, cellZ}, mrctVec3{cellX, cellY1, cellZ}, cellR, cellR, segs, 0, false, true, true)
	// Containment bands around the fuel cell (rings).
	for i := 0; i < cfg.rings; i++ {
		t := float64(i+1) / float64(cfg.rings+1)
		ry := cellY0 + t*(cellY1-cellY0)
		mrctAddTorus(p.chassis, mrctVec3{cellX, ry, cellZ}, mrctVec3{0, 1, 0}, cellR*1.04, 0.015*math.Min(R, H), segs, 8)
	}

	// 5. Front tactical status console on +Z face.
	conX0, conX1 := bodyX0+0.14*R, bodyX1-0.14*R
	conY0, conY1 := 0.36*H, 0.68*H
	mrctAddBox(p.chassis, conX0, conY0, bodyZ1, conX1, conY1, bodyZ1+0.075*R)
	// Hazard frame around console.
	mrctAddBox(p.hazard, conX0+0.02*R, conY0+0.02*H, bodyZ1+0.065*R, conX1-0.02*R, conY1-0.02*H, bodyZ1+0.088*R)
	// Glowing telemetry display screen.
	mrctAddBox(p.core, conX0+0.05*R, conY0+0.06*H, bodyZ1+0.082*R, conX1-0.05*R, conY1-0.05*H, bodyZ1+0.098*R)

	// 6. External coolant hoses looping from radiator side to fuel cell bay (pipeCount).
	hoseR := math.Min(0.022*R, 0.018*H)
	for i := 0; i < cfg.pipeCount; i++ {
		t := float64(i+1) / float64(cfg.pipeCount+1)
		hy := baseTop + (0.14+0.68*t)*(chassisTop-baseTop)
		jitter := (rng.Float64() - 0.5) * 0.025 * R
		path := []mrctVec3{
			{bodyX1, hy, bodyZ0 + 0.06*R},
			{halfW*0.86 + jitter, hy, bodyZ0 + 0.14*R},
			{halfW*0.86 + jitter, hy, cellZ - 0.04*R},
			{cellX, hy, cellZ},
		}
		mrctAddTubePath(p.coils, path, hoseR, 8, false, true)
	}

	// 7. Armored tubular roll cage enclosing the unit and reaching exact Y = H.
	cageTopY := H - cageR
	cx := []float64{-halfW + cageR, halfW - cageR}
	cz := []float64{-halfD + cageR, halfD - cageR}

	// 4 vertical corner posts.
	for _, x := range cx {
		for _, z := range cz {
			mrctAddCylinder(p.base, mrctVec3{x, 0.045 * H, z}, mrctVec3{x, cageTopY, z}, cageR, cageR, 8, 0, false, true, true)
			// Top corner cap sphere/cylinder reaching exact Y = H.
			mrctAddCylinder(p.base, mrctVec3{x, cageTopY - cageR*0.2, z}, mrctVec3{x, H, z}, cageR, cageR*0.65, 8, 0, false, false, true)
		}
	}
	// Top perimeter bars.
	mrctAddCylinder(p.base, mrctVec3{cx[0], cageTopY, cz[0]}, mrctVec3{cx[1], cageTopY, cz[0]}, cageR, cageR, 8, 0, false, true, true)
	mrctAddCylinder(p.base, mrctVec3{cx[0], cageTopY, cz[1]}, mrctVec3{cx[1], cageTopY, cz[1]}, cageR, cageR, 8, 0, false, true, true)
	mrctAddCylinder(p.base, mrctVec3{cx[0], cageTopY, cz[0]}, mrctVec3{cx[0], cageTopY, cz[1]}, cageR, cageR, 8, 0, false, true, true)
	mrctAddCylinder(p.base, mrctVec3{cx[1], cageTopY, cz[0]}, mrctVec3{cx[1], cageTopY, cz[1]}, cageR, cageR, 8, 0, false, true, true)
	// Mid-height side guard bars.
	midY := 0.50 * H
	mrctAddCylinder(p.base, mrctVec3{cx[0], midY, cz[0]}, mrctVec3{cx[0], midY, cz[1]}, cageR*0.78, cageR*0.78, 8, 0, false, true, true)
	mrctAddCylinder(p.base, mrctVec3{cx[1], midY, cz[0]}, mrctVec3{cx[1], midY, cz[1]}, cageR*0.78, cageR*0.78, 8, 0, false, true, true)
}

func mrctClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mrctTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mrctNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mrctNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mrctRNG struct {
	state uint64
}

func mrctNewRNG(seed int64) *mrctRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mrctRNG{state: s}
}

func (r *mrctRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrctRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mrctCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mrctCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mrctCleanZero(v[0]), mrctCleanZero(v[1]), mrctCleanZero(v[2])}
}

func mrctIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mrctParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mrctSRGBToLinear(float64(r) / 255.0),
		mrctSRGBToLinear(float64(g) / 255.0),
		mrctSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mrctSRGBToLinear(c float64) float64 {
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

func mrctWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshreactor-*.tmp")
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
