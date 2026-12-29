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
	mprsDefaultPreset        = "compound"
	mprsDefaultLength        = 24.0
	mprsDefaultWidth         = 18.0
	mprsDefaultHeight        = 8.5
	mprsDefaultCells         = 6
	mprsDefaultTiers         = 2
	mprsDefaultTowers        = 4
	mprsDefaultSegments      = 16
	mprsDefaultSeed          = int64(1)
	mprsDefaultConcreteColor = "#8b8d89"
	mprsDefaultSteelColor    = "#32373d"
	mprsDefaultWireColor     = "#8c949c"
	mprsDefaultGlassColor    = "#2d4a5c"
	mprsDefaultLightColor    = "#ffcf70"

	mprsMinCells    = 1
	mprsMaxCells    = 24
	mprsMinTiers    = 1
	mprsMaxTiers    = 4
	mprsMinTowers   = 0
	mprsMaxTowers   = 8
	mprsMinSegments = 6
	mprsMaxSegments = 48
)

// MeshPrisonOptions configures BuildMeshPrison and WriteMeshPrisonGLB.
type MeshPrisonOptions struct {
	Preset        string
	Length        float64
	Width         float64
	Height        float64
	Cells         int
	Tiers         int
	Towers        int
	Segments      int
	Seed          int64
	ConcreteColor string
	SteelColor    string
	WireColor     string
	GlassColor    string
	LightColor    string
}

// DefaultMeshPrisonOptions returns the default procedural penitentiary and detention block options.
func DefaultMeshPrisonOptions() MeshPrisonOptions {
	return MeshPrisonOptions{
		Preset:        mprsDefaultPreset,
		Length:        mprsDefaultLength,
		Width:         mprsDefaultWidth,
		Height:        mprsDefaultHeight,
		Cells:         mprsDefaultCells,
		Tiers:         mprsDefaultTiers,
		Towers:        mprsDefaultTowers,
		Segments:      mprsDefaultSegments,
		Seed:          mprsDefaultSeed,
		ConcreteColor: mprsDefaultConcreteColor,
		SteelColor:    mprsDefaultSteelColor,
		WireColor:     mprsDefaultWireColor,
		GlassColor:    mprsDefaultGlassColor,
		LightColor:    mprsDefaultLightColor,
	}
}

// MeshPrisonReport summarizes a BuildMeshPrison or WriteMeshPrisonGLB run.
type MeshPrisonReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Length    float64    `json:"length"`
	Width     float64    `json:"width"`
	Height    float64    `json:"height"`
	Cells     int        `json:"cells"`
	Tiers     int        `json:"tiers"`
	Towers    int        `json:"towers"`
	Segments  int        `json:"segments"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mprsNormalizedOpts struct {
	preset        string
	length        float64
	width         float64
	height        float64
	cells         int
	tiers         int
	towers        int
	segments      int
	seed          int64
	concreteColor [3]float64
	steelColor    [3]float64
	wireColor     [3]float64
	glassColor    [3]float64
	lightColor    [3]float64
}

func mprsNormalizeOptions(opts MeshPrisonOptions) (mprsNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mprsDefaultPreset
	}
	switch preset {
	case "compound", "cellblock", "alcatraz", "sheriff", "scifi":
	default:
		return mprsNormalizedOpts{}, fmt.Errorf("gen mesh prison: unsupported preset %q (want compound, cellblock, alcatraz, sheriff, or scifi)", opts.Preset)
	}

	if !mprsIsFinite(opts.Length) || opts.Length <= 0 {
		return mprsNormalizedOpts{}, fmt.Errorf("gen mesh prison: length must be finite and > 0, got %v", opts.Length)
	}
	if !mprsIsFinite(opts.Width) || opts.Width <= 0 {
		return mprsNormalizedOpts{}, fmt.Errorf("gen mesh prison: width must be finite and > 0, got %v", opts.Width)
	}
	if !mprsIsFinite(opts.Height) || opts.Height <= 0 {
		return mprsNormalizedOpts{}, fmt.Errorf("gen mesh prison: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Cells < mprsMinCells || opts.Cells > mprsMaxCells {
		return mprsNormalizedOpts{}, fmt.Errorf("gen mesh prison: cells must be in [%d, %d], got %d", mprsMinCells, mprsMaxCells, opts.Cells)
	}
	if opts.Tiers < mprsMinTiers || opts.Tiers > mprsMaxTiers {
		return mprsNormalizedOpts{}, fmt.Errorf("gen mesh prison: tiers must be in [%d, %d], got %d", mprsMinTiers, mprsMaxTiers, opts.Tiers)
	}
	if opts.Towers < mprsMinTowers || opts.Towers > mprsMaxTowers {
		return mprsNormalizedOpts{}, fmt.Errorf("gen mesh prison: towers must be in [%d, %d], got %d", mprsMinTowers, mprsMaxTowers, opts.Towers)
	}
	if opts.Segments < mprsMinSegments || opts.Segments > mprsMaxSegments {
		return mprsNormalizedOpts{}, fmt.Errorf("gen mesh prison: segments must be in [%d, %d], got %d", mprsMinSegments, mprsMaxSegments, opts.Segments)
	}

	parseColor := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mprsParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	concreteColor, err := parseColor(opts.ConcreteColor, mprsDefaultConcreteColor, "concrete-color")
	if err != nil {
		return mprsNormalizedOpts{}, err
	}
	steelColor, err := parseColor(opts.SteelColor, mprsDefaultSteelColor, "steel-color")
	if err != nil {
		return mprsNormalizedOpts{}, err
	}
	wireColor, err := parseColor(opts.WireColor, mprsDefaultWireColor, "wire-color")
	if err != nil {
		return mprsNormalizedOpts{}, err
	}
	glassColor, err := parseColor(opts.GlassColor, mprsDefaultGlassColor, "glass-color")
	if err != nil {
		return mprsNormalizedOpts{}, err
	}
	lightColor, err := parseColor(opts.LightColor, mprsDefaultLightColor, "light-color")
	if err != nil {
		return mprsNormalizedOpts{}, err
	}

	return mprsNormalizedOpts{
		preset:        preset,
		length:        opts.Length,
		width:         opts.Width,
		height:        opts.Height,
		cells:         opts.Cells,
		tiers:         opts.Tiers,
		towers:        opts.Towers,
		segments:      opts.Segments,
		seed:          opts.Seed,
		concreteColor: concreteColor,
		steelColor:    steelColor,
		wireColor:     wireColor,
		glassColor:    glassColor,
		lightColor:    lightColor,
	}, nil
}

type mprsBuilders struct {
	concrete *mprsSubmesh
	steel    *mprsSubmesh
	wire     *mprsSubmesh
	glass    *mprsSubmesh
	light    *mprsSubmesh
}

// BuildMeshPrison constructs a deterministic procedural penitentiary, cellblock, or detention block model.
func BuildMeshPrison(opts MeshPrisonOptions) (*scenemodel.Built, MeshPrisonReport, error) {
	cfg, err := mprsNormalizeOptions(opts)
	if err != nil {
		return nil, MeshPrisonReport{}, err
	}

	b := &mprsBuilders{
		concrete: &mprsSubmesh{},
		steel:    &mprsSubmesh{},
		wire:     &mprsSubmesh{},
		glass:    &mprsSubmesh{},
		light:    &mprsSubmesh{},
	}
	rng := mprsNewRNG(cfg.seed)

	switch cfg.preset {
	case "compound":
		mprsBuildCompound(cfg, rng, b)
	case "cellblock":
		mprsBuildCellblock(cfg, rng, b)
	case "alcatraz":
		mprsBuildAlcatraz(cfg, rng, b)
	case "sheriff":
		mprsBuildSheriff(cfg, rng, b)
	case "scifi":
		mprsBuildSciFi(cfg, rng, b)
	}

	// Ground strictly at Y = 0 and normalize height cleanly to cfg.height.
	all := []*mprsSubmesh{b.concrete, b.steel, b.wire, b.glass, b.light}
	bMin, bMax := mprsCombinedBounds(all...)
	rawH := bMax[1] - bMin[1]
	if rawH <= 1e-9 {
		return nil, MeshPrisonReport{}, fmt.Errorf("gen mesh prison: preset %q produced degenerate geometry", cfg.preset)
	}
	shiftY := -bMin[1]
	scaleY := cfg.height / rawH
	for _, sm := range all {
		sm.GroundAndScaleY(shiftY, scaleY)
	}

	mats := mprsBuildMaterials(cfg)
	parts := make([]scenemodel.Part, 0, 5)
	for i, sm := range all {
		if len(sm.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   authorwinding.FaceOutward(sm.positions, sm.normals, sm.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   mats[i],
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("prison")
	if err := root.AddChild(node); err != nil {
		return nil, MeshPrisonReport{}, fmt.Errorf("gen mesh prison: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prison": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "prison",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	totalVerts := 0
	totalTris := 0
	bMin, bMax = mprsCombinedBounds(all...)
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := MeshPrisonReport{
		Preset:    cfg.preset,
		Length:    cfg.length,
		Width:     cfg.width,
		Height:    cfg.height,
		Cells:     cfg.cells,
		Tiers:     cfg.tiers,
		Towers:    cfg.towers,
		Segments:  cfg.segments,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mprsCleanVec3(bMin),
		BoundsMax: mprsCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshPrisonGLB generates a procedural prison/detention model and writes it atomically to outPath.
func WriteMeshPrisonGLB(outPath string, opts MeshPrisonOptions) (MeshPrisonReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshPrisonReport{}, errors.New("gen mesh prison: output path is required")
	}

	built, rep, err := BuildMeshPrison(opts)
	if err != nil {
		return MeshPrisonReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshPrisonReport{}, fmt.Errorf("gen mesh prison: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshPrisonReport{}, fmt.Errorf("gen mesh prison: mkdir: %w", err)
	}
	if err := mprsWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshPrisonReport{}, fmt.Errorf("gen mesh prison: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mprsBuildMaterials(cfg mprsNormalizedOpts) [5]scenemodel.Material {
	wallRough := float32(0.88)
	wallMetal := float32(0.04)
	emissiveGain := float32(2.4)
	switch cfg.preset {
	case "sheriff":
		wallRough = 0.86
		wallMetal = 0.02
	case "alcatraz":
		wallRough = 0.91
		wallMetal = 0.03
	case "scifi":
		wallRough = 0.44
		wallMetal = 0.42
		emissiveGain = 3.2
	}

	concreteMat := scenemodel.Material{
		Name: "prison_concrete",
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
		Name:        "prison_steel",
		DoubleSided: true,
		BaseColor: math3d.Vec4{
			X: float32(cfg.steelColor[0]),
			Y: float32(cfg.steelColor[1]),
			Z: float32(cfg.steelColor[2]),
			W: 1.0,
		},
		Roughness: 0.38,
		Metallic:  0.84,
	}
	wireMat := scenemodel.Material{
		Name: "prison_wire",
		BaseColor: math3d.Vec4{
			X: float32(cfg.wireColor[0]),
			Y: float32(cfg.wireColor[1]),
			Z: float32(cfg.wireColor[2]),
			W: 1.0,
		},
		Roughness: 0.30,
		Metallic:  0.90,
	}
	glassMat := scenemodel.Material{
		Name: "prison_glass",
		BaseColor: math3d.Vec4{
			X: float32(cfg.glassColor[0]),
			Y: float32(cfg.glassColor[1]),
			Z: float32(cfg.glassColor[2]),
			W: 0.85,
		},
		Roughness: 0.12,
		Metallic:  0.18,
	}
	lightMat := scenemodel.Material{
		Name: "prison_light",
		BaseColor: math3d.Vec4{
			X: float32(cfg.lightColor[0]),
			Y: float32(cfg.lightColor[1]),
			Z: float32(cfg.lightColor[2]),
			W: 1.0,
		},
		Roughness: 0.18,
		Metallic:  0.05,
		Emissive: math3d.Vec3{
			X: float32(cfg.lightColor[0]) * emissiveGain,
			Y: float32(cfg.lightColor[1]) * emissiveGain,
			Z: float32(cfg.lightColor[2]) * emissiveGain,
		},
	}

	return [5]scenemodel.Material{concreteMat, steelMat, wireMat, glassMat, lightMat}
}

// mprsSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mprsSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mprsSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mprsNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mprsSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mprsSubmesh) GroundAndScaleY(shiftY, scaleY float64) {
	for i := range m.positions {
		p := m.positions[i]
		p.Y = float32((float64(p.Y) + shiftY) * scaleY)
		m.positions[i] = p
	}
	if math.Abs(scaleY-1.0) > 1e-6 && scaleY > 1e-9 {
		invY := 1.0 / scaleY
		for i := range m.normals {
			n := m.normals[i]
			nx, ny, nz := mprsNormalize3(float64(n.X), float64(n.Y)*invY, float64(n.Z))
			m.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}
}

type mprsVec3 struct {
	x, y, z float64
}

func mprsAdd(a, b mprsVec3) mprsVec3 { return mprsVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mprsSub(a, b mprsVec3) mprsVec3 { return mprsVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mprsScale(a mprsVec3, s float64) mprsVec3 { return mprsVec3{a.x * s, a.y * s, a.z * s} }

func mprsCross(a, b mprsVec3) mprsVec3 {
	return mprsVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mprsUnit(a mprsVec3) mprsVec3 {
	nx, ny, nz := mprsNormalize3(a.x, a.y, a.z)
	return mprsVec3{nx, ny, nz}
}

func mprsOrthoBasis(axis mprsVec3) (mprsVec3, mprsVec3, mprsVec3) {
	w := mprsUnit(axis)
	ref := mprsVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mprsVec3{1, 0, 0}
	}
	u := mprsUnit(mprsCross(ref, w))
	v := mprsUnit(mprsCross(w, u))
	return u, v, w
}

// mprsAddBox appends an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mprsAddBox(m *mprsSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mprsAddBoxRotY(m, cx, cy, cz, sx, sy, sz, 0)
}

// mprsAddBoxRotY appends a box rotated around the Y axis by yaw (radians).
func mprsAddBoxRotY(m *mprsSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)

	xformPt := func(lx, ly, lz float64) (float64, float64, float64) {
		return cx + lx*cosY + lz*sinY, cy + ly, cz - lx*sinY + lz*cosY
	}
	xformNorm := func(nx, ny, nz float64) (float64, float64, float64) {
		return nx*cosY + nz*sinY, ny, -nx*sinY + nz*cosY
	}

	addFace := func(pts [4][3]float64, n [3]float64, uScale, vScale float64) {
		nx, ny, nz := xformNorm(n[0], n[1], n[2])
		uvs := [4][2]float64{{0, 0}, {uScale, 0}, {uScale, vScale}, {0, vScale}}
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			px, py, pz := xformPt(pts[i][0], pts[i][1], pts[i][2])
			idx[i] = m.AddVertex(px, py, pz, nx, ny, nz, uvs[i][0], uvs[i][1])
		}
		m.AddTri(idx[0], idx[1], idx[2])
		m.AddTri(idx[0], idx[2], idx[3])
	}

	// +Z front
	addFace([4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, [3]float64{0, 0, 1}, sx, sy)
	// -Z back
	addFace([4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, [3]float64{0, 0, -1}, sx, sy)
	// +X right
	addFace([4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, [3]float64{1, 0, 0}, sz, sy)
	// -X left
	addFace([4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, [3]float64{-1, 0, 0}, sz, sy)
	// +Y top
	addFace([4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, [3]float64{0, 1, 0}, sx, sz)
	// -Y bottom
	addFace([4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, [3]float64{0, -1, 0}, sx, sz)
}

// mprsAddCylinderOriented appends a frustum or polygonal prism along p0 -> p1.
func mprsAddCylinderOriented(m *mprsSubmesh, p0, p1 mprsVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mprsSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mprsOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mprsVec3, rad, angle float64) mprsVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mprsAdd(base, mprsAdd(mprsScale(uAxis, rad*c), mprsScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mprsVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mprsAdd(mprsScale(uAxis, c), mprsScale(vAxis, s))
		return mprsUnit(mprsAdd(mprsScale(radDir, nr), mprsScale(wAxis, nw)))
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
		nStart := mprsScale(wAxis, -1)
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

// mprsAddTorusOriented appends a closed torus ring centered at center with normal along axis.
func mprsAddTorusOriented(m *mprsSubmesh, center, axis mprsVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mprsOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mprsVec3, mprsVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mprsAdd(mprsScale(uAxis, ca), mprsScale(vAxis, sa))
		n := mprsUnit(mprsAdd(mprsScale(radDir, cb), mprsScale(wAxis, sb)))
		p := mprsAdd(center, mprsAdd(mprsScale(radDir, majorR+minorR*cb), mprsScale(wAxis, minorR*sb)))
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

// mprsAddRazorWireRun builds Y-shaped support brackets and concertina razor-wire coils along p0 -> p1.
func mprsAddRazorWireRun(wire, steel *mprsSubmesh, p0, p1 mprsVec3, coilR float64, segs int, phase float64) {
	delta := mprsSub(p1, p0)
	dist := math.Sqrt(delta.x*delta.x + delta.y*delta.y + delta.z*delta.z)
	if dist < coilR*1.5 {
		return
	}
	dir := mprsScale(delta, 1.0/dist)
	side := mprsUnit(mprsCross(mprsVec3{0, 1, 0}, dir))

	bracketCount := int(math.Floor(dist/3.2)) + 1
	if bracketCount < 2 {
		bracketCount = 2
	}
	for i := 0; i <= bracketCount; i++ {
		t := float64(i) / float64(bracketCount)
		base := mprsAdd(p0, mprsScale(delta, t))
		stemTop := mprsVec3{base.x, base.y + coilR*0.65, base.z}
		mprsAddCylinderOriented(steel, base, stemTop, 0.035, 0.035, 6, 0, true, false, true)
		armL := mprsAdd(stemTop, mprsAdd(mprsScale(side, -coilR*0.85), mprsVec3{0, coilR * 0.85, 0}))
		armR := mprsAdd(stemTop, mprsAdd(mprsScale(side, coilR*0.85), mprsVec3{0, coilR * 0.85, 0}))
		mprsAddCylinderOriented(steel, stemTop, armL, 0.025, 0.025, 6, 0, true, false, true)
		mprsAddCylinderOriented(steel, stemTop, armR, 0.025, 0.025, 6, 0, true, false, true)
	}

	// Horizontal tension strands.
	for _, s := range []float64{-0.75, 0.75} {
		off := mprsAdd(mprsScale(side, s*coilR), mprsVec3{0, coilR * 1.25, 0})
		mprsAddCylinderOriented(wire, mprsAdd(p0, off), mprsAdd(p1, off), 0.014, 0.014, 5, 0, true, true, true)
	}

	// Concertina coil rings tilted slightly along the run.
	coilStep := math.Max(coilR*0.95, 0.42)
	coilCount := int(math.Floor(dist / coilStep))
	if coilCount < 2 {
		coilCount = 2
	}
	if coilCount > 44 {
		coilCount = 44
	}
	majorSegs := segs
	if majorSegs > 14 {
		majorSegs = 14
	}
	if majorSegs < 8 {
		majorSegs = 8
	}
	for i := 0; i < coilCount; i++ {
		t := (float64(i) + 0.5) / float64(coilCount)
		c := mprsAdd(p0, mprsScale(delta, t))
		c.y += coilR * 1.15
		tilt := 0.28 * math.Sin(phase+float64(i)*1.3)
		axis := mprsUnit(mprsAdd(dir, mprsScale(side, tilt)))
		mprsAddTorusOriented(wire, c, axis, coilR, coilR*0.085, majorSegs, 5)
	}
}

// mprsAddBarredWindow builds a recessed barred prison window with sill, lintel, glass, and steel bars.
func mprsAddBarredWindow(concrete, steel, glass *mprsSubmesh, cx, cy, cz, w, h, depth, yaw float64, barCount int) {
	if barCount < 2 {
		barCount = 2
	}
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	toWorld := func(lx, ly, lz float64) (float64, float64, float64) {
		return cx + lx*cosY + lz*sinY, cy + ly, cz - lx*sinY + lz*cosY
	}

	// Sill and lintel.
	sx, sy, sz := toWorld(0, -h*0.5-0.07, depth*0.18)
	mprsAddBoxRotY(concrete, sx, sy, sz, w+0.20, 0.14, depth*0.95, yaw)
	lx, ly, lz := toWorld(0, h*0.5+0.07, depth*0.14)
	mprsAddBoxRotY(concrete, lx, ly, lz, w+0.18, 0.14, depth*0.90, yaw)

	// Recessed tinted glass pane.
	gx, gy, gz := toWorld(0, 0, -depth*0.10)
	mprsAddBoxRotY(glass, gx, gy, gz, w-0.06, h-0.06, 0.05, yaw)

	// Perimeter steel frame.
	frameT := 0.055
	for _, side := range []float64{-1, 1} {
		px, py, pz := toWorld(side*(w*0.5-frameT*0.5), 0, depth*0.12)
		mprsAddBoxRotY(steel, px, py, pz, frameT, h, depth*0.35, yaw)
	}
	for _, side := range []float64{-1, 1} {
		px, py, pz := toWorld(0, side*(h*0.5-frameT*0.5), depth*0.12)
		mprsAddBoxRotY(steel, px, py, pz, w, frameT, depth*0.35, yaw)
	}

	// Vertical iron bars.
	barR := math.Min(0.022, w/(float64(barCount)*6.5))
	for i := 1; i <= barCount; i++ {
		bx := -w*0.5 + w*float64(i)/float64(barCount+1)
		p0x, p0y, p0z := toWorld(bx, -h*0.48, depth*0.18)
		p1x, p1y, p1z := toWorld(bx, h*0.48, depth*0.18)
		mprsAddCylinderOriented(steel, mprsVec3{p0x, p0y, p0z}, mprsVec3{p1x, p1y, p1z}, barR, barR, 6, 0, false, false, false)
	}
	// Horizontal cross-bar.
	hx, hy, hz := toWorld(0, 0, depth*0.18)
	mprsAddBoxRotY(steel, hx, hy, hz, w-0.08, 0.04, 0.04, yaw)
}

// mprsAddWatchtower builds an octagonal concrete guard watchtower with steel catwalk, glass cabin, pyramidal roof, and twin searchlights.
func mprsAddWatchtower(b *mprsBuilders, cx, cz, wallH, totalH, radius float64, segs int, rng *mprsRNG) {
	deckY := math.Max(wallH+0.45, totalH*0.64)
	cabinH := math.Max(1.6, totalH*0.21)
	cabinTop := deckY + cabinH
	roofH := math.Max(0.7, totalH-cabinTop)

	// Octagonal concrete base shaft.
	mprsAddCylinderOriented(b.concrete,
		mprsVec3{cx, 0, cz}, mprsVec3{cx, deckY, cz},
		radius*1.05, radius*0.86, 8, math.Pi/8.0, true, true, true)
	// Base plinth collar.
	mprsAddCylinderOriented(b.concrete,
		mprsVec3{cx, 0, cz}, mprsVec3{cx, 0.45, cz},
		radius*1.16, radius*1.10, 8, math.Pi/8.0, true, true, true)

	// Cantilevered steel catwalk deck around the observation cabin.
	catR := radius * 1.32
	mprsAddCylinderOriented(b.steel,
		mprsVec3{cx, deckY - 0.16, cz}, mprsVec3{cx, deckY + 0.04, cz},
		catR*0.92, catR, 8, math.Pi/8.0, true, true, true)

	// Catwalk railing posts and top rail.
	railH := 0.95
	for i := 0; i < 8; i++ {
		a0 := math.Pi/8.0 + 2.0*math.Pi*float64(i)/8.0
		a1 := math.Pi/8.0 + 2.0*math.Pi*float64(i+1)/8.0
		p0 := mprsVec3{cx + catR*0.95*math.Cos(a0), deckY + 0.04, cz + catR*0.95*math.Sin(a0)}
		p0Top := mprsVec3{p0.x, deckY + railH, p0.z}
		p1Top := mprsVec3{cx + catR*0.95*math.Cos(a1), deckY + railH, cz + catR*0.95*math.Sin(a1)}
		p0Mid := mprsVec3{p0.x, deckY + railH*0.52, p0.z}
		p1Mid := mprsVec3{p1Top.x, deckY + railH*0.52, p1Top.z}
		mprsAddCylinderOriented(b.steel, p0, p0Top, 0.032, 0.032, 6, 0, true, false, true)
		mprsAddCylinderOriented(b.steel, p0Top, p1Top, 0.028, 0.028, 6, 0, true, true, true)
		mprsAddCylinderOriented(b.wire, p0Mid, p1Mid, 0.018, 0.018, 5, 0, true, true, true)
	}

	// Cabin lower knee wall (concrete), tinted glass band, and corner mullions.
	kneeTop := deckY + cabinH*0.36
	mprsAddCylinderOriented(b.concrete,
		mprsVec3{cx, deckY, cz}, mprsVec3{cx, kneeTop, cz},
		radius*0.88, radius*0.88, 8, math.Pi/8.0, true, false, true)
	mprsAddCylinderOriented(b.glass,
		mprsVec3{cx, kneeTop, cz}, mprsVec3{cx, cabinTop - 0.14, cz},
		radius*0.83, radius*0.83, 8, math.Pi/8.0, true, false, false)
	mprsAddCylinderOriented(b.steel,
		mprsVec3{cx, cabinTop - 0.14, cz}, mprsVec3{cx, cabinTop, cz},
		radius*0.90, radius*0.92, 8, math.Pi/8.0, true, true, true)
	for i := 0; i < 8; i++ {
		a := math.Pi/8.0 + 2.0*math.Pi*float64(i)/8.0
		mx := cx + radius*0.86*math.Cos(a)
		mz := cz + radius*0.86*math.Sin(a)
		mprsAddCylinderOriented(b.steel, mprsVec3{mx, kneeTop, mz}, mprsVec3{mx, cabinTop, mz}, 0.045, 0.045, 6, 0, true, false, false)
	}

	// Overhanging octagonal roof + comms spire reaching totalH.
	roofPeak := cabinTop + roofH*0.72
	mprsAddCylinderOriented(b.concrete,
		mprsVec3{cx, cabinTop, cz}, mprsVec3{cx, roofPeak, cz},
		catR*1.04, 0.12, 8, math.Pi/8.0, true, true, true)
	mprsAddCylinderOriented(b.wire,
		mprsVec3{cx, roofPeak - 0.05, cz}, mprsVec3{cx, totalH, cz},
		0.032, 0.016, 6, 0, false, false, true)

	// Twin swivel-mounted searchlights on opposite corners of the catwalk.
	lampSegs := segs
	if lampSegs > 12 {
		lampSegs = 12
	}
	baseAim := rng.Float64() * math.Pi * 2.0
	for k := 0; k < 2; k++ {
		a := baseAim + float64(k)*math.Pi
		sx := cx + catR*0.86*math.Cos(a)
		sz := cz + catR*0.86*math.Sin(a)
		sy := deckY + railH + 0.16
		mprsAddCylinderOriented(b.steel, mprsVec3{sx, deckY + railH, sz}, mprsVec3{sx, sy, sz}, 0.035, 0.035, 6, 0, true, false, true)
		aimDir := mprsUnit(mprsVec3{math.Cos(a), -0.32 - rng.Float64()*0.15, math.Sin(a)})
		back := mprsSub(mprsVec3{sx, sy, sz}, mprsScale(aimDir, 0.18))
		front := mprsAdd(mprsVec3{sx, sy, sz}, mprsScale(aimDir, 0.24))
		lens := mprsAdd(front, mprsScale(aimDir, 0.04))
		mprsAddCylinderOriented(b.steel, back, front, 0.13, 0.19, lampSegs, 0, false, true, true)
		mprsAddCylinderOriented(b.light, front, lens, 0.16, 0.15, lampSegs, 0, false, false, true)
	}
}

// mprsAddStaircase builds a steel access stair with stringers, treads, and safety handrails.
func mprsAddStaircase(steel, wire *mprsSubmesh, x0, y0, z0, x1, y1, z1, width float64, steps int) {
	if steps < 3 {
		steps = 3
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	horiz := math.Hypot(dx, dz)
	if horiz < 1e-4 {
		return
	}
	yaw := math.Atan2(dx, dz)
	sideX := dz / horiz
	sideZ := -dx / horiz

	// Side stringers.
	for _, s := range []float64{-0.5, 0.5} {
		ox, oz := sideX*width*s, sideZ*width*s
		mprsAddCylinderOriented(steel,
			mprsVec3{x0 + ox, y0, z0 + oz},
			mprsVec3{x1 + ox, y1, z1 + oz},
			0.055, 0.055, 4, math.Pi/4.0, true, true, true)
		// Handrail + posts.
		mprsAddCylinderOriented(steel,
			mprsVec3{x0 + ox, y0 + 0.92, z0 + oz},
			mprsVec3{x1 + ox, y1 + 0.92, z1 + oz},
			0.025, 0.025, 6, 0, true, true, true)
		mprsAddCylinderOriented(wire,
			mprsVec3{x0 + ox, y0 + 0.48, z0 + oz},
			mprsVec3{x1 + ox, y1 + 0.48, z1 + oz},
			0.015, 0.015, 5, 0, true, true, true)
		for p := 0; p <= 2; p++ {
			t := float64(p) / 2.0
			px, py, pz := x0+dx*t+ox, y0+dy*t, z0+dz*t+oz
			mprsAddCylinderOriented(steel, mprsVec3{px, py, pz}, mprsVec3{px, py + 0.92, pz}, 0.024, 0.024, 6, 0, true, false, true)
		}
	}

	// Individual treads.
	treadDepth := (horiz / float64(steps)) * 1.05
	for i := 0; i < steps; i++ {
		t := (float64(i) + 0.5) / float64(steps)
		mprsAddBoxRotY(steel, x0+dx*t, y0+dy*t, z0+dz*t, width, 0.05, treadDepth, yaw)
	}
}

// mprsAddCageLamp builds an industrial overhead prison cage lamp suspended from ceilingY.
func mprsAddCageLamp(b *mprsBuilders, cx, ceilingY, cz, drop, scale float64, segs int) {
	lampSegs := segs
	if lampSegs > 12 {
		lampSegs = 12
	}
	lampY := ceilingY - drop
	// Conduit stem & reflector hood.
	mprsAddCylinderOriented(b.steel, mprsVec3{cx, ceilingY, cz}, mprsVec3{cx, lampY + 0.16*scale, cz}, 0.028*scale, 0.028*scale, 6, 0, false, false, true)
	mprsAddCylinderOriented(b.steel, mprsVec3{cx, lampY + 0.16*scale, cz}, mprsVec3{cx, lampY + 0.04*scale, cz}, 0.10*scale, 0.30*scale, lampSegs, 0, false, true, true)
	// Glass globe & emissive bulb core.
	mprsAddCylinderOriented(b.glass, mprsVec3{cx, lampY + 0.05*scale, cz}, mprsVec3{cx, lampY - 0.18*scale, cz}, 0.14*scale, 0.11*scale, lampSegs, 0, false, false, true)
	mprsAddCylinderOriented(b.light, mprsVec3{cx, lampY + 0.02*scale, cz}, mprsVec3{cx, lampY - 0.14*scale, cz}, 0.09*scale, 0.07*scale, lampSegs, 0, false, true, true)
	// Protective wire cage rings.
	mprsAddTorusOriented(b.wire, mprsVec3{cx, lampY - 0.06*scale, cz}, mprsVec3{0, 1, 0}, 0.17*scale, 0.015*scale, lampSegs, 4)
	mprsAddTorusOriented(b.wire, mprsVec3{cx, lampY - 0.17*scale, cz}, mprsVec3{0, 1, 0}, 0.13*scale, 0.015*scale, lampSegs, 4)
}

// mprsBuildCompound constructs a fortified maximum-security penitentiary compound with
// concrete perimeter walls topped with coiled razor-wire drums, octagonal guard watchtowers
// with searchlights, heavy sally-port vehicle gate, and central concrete cellblock.
func mprsBuildCompound(cfg mprsNormalizedOpts, rng *mprsRNG, b *mprsBuilders) {
	L, W, H := cfg.length, cfg.width, cfg.height
	halfL, halfW := L*0.5, W*0.5
	wallH := math.Min(H*0.52, 4.8)
	wallT := math.Max(0.45, math.Min(L, W)*0.028)
	coilR := math.Max(0.28, math.Min(0.46, wallH*0.095))

	// Ground courtyard slab.
	mprsAddBox(b.concrete, 0, 0.08, 0, L, 0.16, W)

	// Sally-port gate opening along +Z front wall.
	gateW := math.Min(L*0.26, 5.2)
	frontSegL := (L - gateW) * 0.5

	// Perimeter concrete walls (back, left, right, and split front around sally-port).
	mprsAddBox(b.concrete, 0, wallH*0.5, -halfW+wallT*0.5, L, wallH, wallT)
	mprsAddBox(b.concrete, -halfL+wallT*0.5, wallH*0.5, 0, wallT, wallH, W-wallT*2)
	mprsAddBox(b.concrete, halfL-wallT*0.5, wallH*0.5, 0, wallT, wallH, W-wallT*2)
	if frontSegL > 0.4 {
		mprsAddBox(b.concrete, -halfL+frontSegL*0.5, wallH*0.5, halfW-wallT*0.5, frontSegL, wallH, wallT)
		mprsAddBox(b.concrete, halfL-frontSegL*0.5, wallH*0.5, halfW-wallT*0.5, frontSegL, wallH, wallT)
	}

	// Concrete coping caps & exterior buttress pilasters.
	copingH := 0.16
	mprsAddBox(b.concrete, 0, wallH+copingH*0.5, -halfW+wallT*0.5, L+0.12, copingH, wallT+0.18)
	mprsAddBox(b.concrete, -halfL+wallT*0.5, wallH+copingH*0.5, 0, wallT+0.18, copingH, W)
	mprsAddBox(b.concrete, halfL-wallT*0.5, wallH+copingH*0.5, 0, wallT+0.18, copingH, W)

	pilasterCountX := int(math.Max(3, math.Floor(L/5.0)))
	for i := 1; i < pilasterCountX; i++ {
		px := -halfL + L*float64(i)/float64(pilasterCountX)
		mprsAddBox(b.concrete, px, wallH*0.48, -halfW-0.12, 0.48, wallH*0.96, 0.36)
		if math.Abs(px) > gateW*0.5+0.9 {
			mprsAddBox(b.concrete, px, wallH*0.48, halfW+0.12, 0.48, wallH*0.96, 0.36)
		}
	}
	pilasterCountZ := int(math.Max(2, math.Floor(W/5.0)))
	for i := 1; i < pilasterCountZ; i++ {
		pz := -halfW + W*float64(i)/float64(pilasterCountZ)
		mprsAddBox(b.concrete, -halfL-0.12, wallH*0.48, pz, 0.36, wallH*0.96, 0.48)
		mprsAddBox(b.concrete, halfL+0.12, wallH*0.48, pz, 0.36, wallH*0.96, 0.48)
	}

	// Coiled razor-wire drums along wall tops.
	wireY := wallH + copingH
	inset := math.Min(2.0, math.Min(L, W)*0.12)
	mprsAddRazorWireRun(b.wire, b.steel, mprsVec3{-halfL + inset, wireY, -halfW + wallT*0.5}, mprsVec3{halfL - inset, wireY, -halfW + wallT*0.5}, coilR, cfg.segments, rng.Float64()*6.28)
	mprsAddRazorWireRun(b.wire, b.steel, mprsVec3{-halfL + wallT*0.5, wireY, -halfW + inset}, mprsVec3{-halfL + wallT*0.5, wireY, halfW - inset}, coilR, cfg.segments, rng.Float64()*6.28)
	mprsAddRazorWireRun(b.wire, b.steel, mprsVec3{halfL - wallT*0.5, wireY, -halfW + inset}, mprsVec3{halfL - wallT*0.5, wireY, halfW - inset}, coilR, cfg.segments, rng.Float64()*6.28)
	if frontSegL > inset+0.6 {
		mprsAddRazorWireRun(b.wire, b.steel, mprsVec3{-halfL + inset, wireY, halfW - wallT*0.5}, mprsVec3{-gateW*0.5 - 0.5, wireY, halfW - wallT*0.5}, coilR, cfg.segments, rng.Float64()*6.28)
		mprsAddRazorWireRun(b.wire, b.steel, mprsVec3{gateW*0.5 + 0.5, wireY, halfW - wallT*0.5}, mprsVec3{halfL - inset, wireY, halfW - wallT*0.5}, coilR, cfg.segments, rng.Float64()*6.28)
	}

	// Heavy sally-port vehicle gatehouse on +Z wall.
	gateH := wallH * 0.92
	pierW := 0.85
	mprsAddBox(b.concrete, -gateW*0.5-pierW*0.35, (wallH+0.7)*0.5, halfW-wallT*0.2, pierW, wallH+0.7, wallT+0.7)
	mprsAddBox(b.concrete, gateW*0.5+pierW*0.35, (wallH+0.7)*0.5, halfW-wallT*0.2, pierW, wallH+0.7, wallT+0.7)
	mprsAddBox(b.concrete, 0, wallH+0.42, halfW-wallT*0.2, gateW+pierW*1.6, 0.85, wallT+0.8)

	// Double-leaf armored steel sally-port gate with vertical bars and armor kickplate.
	leafW := gateW*0.485 - 0.04
	for _, sign := range []float64{-1, 1} {
		lx := sign * (gateW*0.245 + 0.02)
		mprsAddBox(b.steel, lx, gateH*0.22, halfW-wallT*0.5, leafW, gateH*0.44, 0.14)
		mprsAddBox(b.steel, lx, gateH*0.92, halfW-wallT*0.5, leafW, 0.14, 0.16)
		bars := 6
		for j := 0; j < bars; j++ {
			bx := lx - leafW*0.44 + leafW*0.88*float64(j)/float64(bars-1)
			mprsAddCylinderOriented(b.steel,
				mprsVec3{bx, gateH * 0.42, halfW - wallT*0.5},
				mprsVec3{bx, gateH * 0.94, halfW - wallT*0.5},
				0.028, 0.028, 6, 0, false, false, false)
		}
	}
	// Sally-port guard booth window + security beacons + flanking steel bollards.
	mprsAddBox(b.glass, gateW*0.5+pierW*0.35, wallH*0.55, halfW+0.20, 0.55, 0.85, 0.08)
	for _, sign := range []float64{-1, 1} {
		mprsAddCylinderOriented(b.light,
			mprsVec3{sign * (gateW*0.5 + 0.25), wallH + 0.85, halfW + 0.15},
			mprsVec3{sign * (gateW*0.5 + 0.25), wallH + 1.15, halfW + 0.15},
			0.11, 0.09, 8, 0, false, true, true)
		mprsAddCylinderOriented(b.steel,
			mprsVec3{sign * (gateW*0.5 + 0.55), 0.15, halfW + 0.95},
			mprsVec3{sign * (gateW*0.5 + 0.55), 1.05, halfW + 0.95},
			0.12, 0.11, 8, 0, false, false, true)
	}

	// Corner and mid-wall octagonal guard watchtowers.
	towerR := math.Max(1.05, math.Min(1.85, math.Min(L, W)*0.085))
	towerSpots := [][2]float64{
		{-halfL + wallT*0.6, -halfW + wallT*0.6},
		{halfL - wallT*0.6, -halfW + wallT*0.6},
		{-halfL + wallT*0.6, halfW - wallT*0.6},
		{halfL - wallT*0.6, halfW - wallT*0.6},
		{0, -halfW + wallT*0.6},
		{-halfL + wallT*0.6, 0},
		{halfL - wallT*0.6, 0},
		{0, halfW - wallT*0.6 - 1.2},
	}
	for i := 0; i < cfg.towers && i < len(towerSpots); i++ {
		mprsAddWatchtower(b, towerSpots[i][0], towerSpots[i][1], wallH, H, towerR, cfg.segments, rng)
	}

	// Central concrete cellblock building inside the compound yard.
	cbL := L * 0.54
	cbW := W * 0.42
	cbH := math.Min(H*0.68, math.Max(3.6, float64(cfg.tiers)*2.6+0.8))
	if cfg.towers == 0 {
		cbH = H * 0.92
	}
	cbZ := -W * 0.06
	mprsAddBox(b.concrete, 0, cbH*0.5+0.12, cbZ, cbL, cbH, cbW)
	// Roof parapet rim.
	parapetH := 0.45
	mprsAddBox(b.concrete, 0, cbH+0.12+parapetH*0.5, cbZ-cbW*0.5+0.18, cbL, parapetH, 0.36)
	mprsAddBox(b.concrete, 0, cbH+0.12+parapetH*0.5, cbZ+cbW*0.5-0.18, cbL, parapetH, 0.36)
	mprsAddBox(b.concrete, -cbL*0.5+0.18, cbH+0.12+parapetH*0.5, cbZ, 0.36, parapetH, cbW)
	mprsAddBox(b.concrete, cbL*0.5-0.18, cbH+0.12+parapetH*0.5, cbZ, 0.36, parapetH, cbW)

	// Narrow barred cell windows along front & back of central cellblock.
	winCols := cfg.cells
	if winCols > 10 {
		winCols = 10
	}
	winW := math.Min(1.05, (cbL*0.82)/float64(winCols)*0.55)
	winH := math.Min(1.25, (cbH*0.76)/float64(cfg.tiers)*0.58)
	for tier := 0; tier < cfg.tiers; tier++ {
		wy := 0.35 + cbH*(float64(tier)+0.55)/float64(cfg.tiers)
		if wy+winH*0.5 > cbH {
			wy = cbH - winH*0.55
		}
		for c := 0; c < winCols; c++ {
			wx := -cbL*0.42 + cbL*0.84*(float64(c)+0.5)/float64(winCols)
			mprsAddBarredWindow(b.concrete, b.steel, b.glass, wx, wy, cbZ+cbW*0.5+0.02, winW, winH, 0.22, 0, 3)
			mprsAddBarredWindow(b.concrete, b.steel, b.glass, wx, wy, cbZ-cbW*0.5-0.02, winW, winH, 0.22, math.Pi, 3)
		}
	}

	// Central cellblock steel entrance door + rooftop HVAC units & beacon.
	mprsAddBox(b.steel, 0, 1.25, cbZ+cbW*0.5+0.06, 1.8, 2.25, 0.14)
	mprsAddBox(b.wire, -cbL*0.22, cbH+0.55, cbZ, cbL*0.18, 0.75, cbW*0.26)
	mprsAddBox(b.steel, cbL*0.22, cbH+0.68, cbZ, cbL*0.16, 1.0, cbW*0.24)
	if cfg.towers == 0 {
		mprsAddCylinderOriented(b.wire, mprsVec3{cbL * 0.22, cbH + 1.15, cbZ}, mprsVec3{cbL * 0.22, H, cbZ}, 0.04, 0.02, 6, 0, false, false, true)
	}
	mprsAddBox(b.light, 0, 2.65, cbZ+cbW*0.5+0.12, 0.75, 0.16, 0.14)
}

// mprsBuildCellblock constructs an interior multi-tier prison cell gallery with
// repeating iron-barred cell fronts, steel upper-tier catwalks and access stairs,
// elevated guard control booth, and overhead industrial cage lamps.
func mprsBuildCellblock(cfg mprsNormalizedOpts, rng *mprsRNG, b *mprsBuilders) {
	L, W, H := cfg.length, cfg.width, cfg.height
	halfL, halfW := L*0.5, W*0.5
	floorH := 0.20
	roofBeamH := 0.45
	usableH := H - floorH - roofBeamH
	tierH := usableH / float64(cfg.tiers)

	// Main gallery floor slab and perimeter outer walls (open on +X/+Z or framed ends for visibility).
	mprsAddBox(b.concrete, 0, floorH*0.5, 0, L, floorH, W)
	mprsAddBox(b.concrete, 0, H*0.5, -halfW+0.20, L, H, 0.40)
	mprsAddBox(b.concrete, 0, H*0.5, halfW-0.20, L, H, 0.40)
	mprsAddBox(b.concrete, -halfL+0.20, H*0.5, 0, 0.40, H, W)

	// Overhead steel roof trusses and ceiling beams spanning the atrium.
	trussCount := int(math.Max(3, math.Floor(L/4.0)))
	for i := 0; i <= trussCount; i++ {
		tx := -halfL + 0.4 + (L-0.8)*float64(i)/float64(trussCount)
		mprsAddBox(b.steel, tx, H-roofBeamH*0.5, 0, 0.26, roofBeamH, W)
	}
	mprsAddBox(b.concrete, 0, H-0.10, -halfW+W*0.18, L, 0.20, W*0.36)
	mprsAddBox(b.concrete, 0, H-0.10, halfW-W*0.18, L, 0.20, W*0.36)

	// Cell rows along both -Z and +Z sides facing the central corridor.
	cellDepth := W * 0.26
	catwalkW := math.Min(1.65, W*0.11)
	cellBayStart := -halfL + 1.4
	cellBayLen := L - 4.2
	if cellBayLen < 2.0 {
		cellBayLen = L * 0.75
		cellBayStart = -cellBayLen * 0.5
	}
	cellW := cellBayLen / float64(cfg.cells)
	barsPerCell := int(math.Max(4, math.Min(10, math.Round(cellW*3.2))))

	for _, side := range []float64{-1, 1} {
		frontZ := side * (halfW - 0.40 - cellDepth)
		for tier := 0; tier < cfg.tiers; tier++ {
			baseY := floorH + float64(tier)*tierH
			topY := baseY + tierH

			// Tier floor/ceiling deck above each cell row.
			mprsAddBox(b.concrete, cellBayStart+cellBayLen*0.5, topY-0.10, side*(halfW-0.40-cellDepth*0.5), cellBayLen+0.4, 0.20, cellDepth)

			// Concrete dividing walls and iron-barred cell fronts.
			for c := 0; c <= cfg.cells; c++ {
				wx := cellBayStart + float64(c)*cellW
				mprsAddBox(b.concrete, wx, baseY+tierH*0.5, side*(halfW-0.40-cellDepth*0.5), 0.18, tierH, cellDepth)
			}
			for c := 0; c < cfg.cells; c++ {
				cx := cellBayStart + (float64(c)+0.5)*cellW
				// Heavy steel lintel & sill frame.
				mprsAddBox(b.steel, cx, baseY+0.06, frontZ, cellW-0.16, 0.12, 0.12)
				mprsAddBox(b.steel, cx, topY-0.22, frontZ, cellW-0.16, 0.14, 0.14)
				mprsAddBox(b.steel, cx, baseY+tierH*0.50, frontZ, cellW-0.18, 0.06, 0.08)

				// Vertical forged steel prison bars.
				for bi := 0; bi < barsPerCell; bi++ {
					bx := cx - (cellW-0.30)*0.5 + (cellW-0.30)*float64(bi)/float64(barsPerCell-1)
					mprsAddCylinderOriented(b.steel,
						mprsVec3{bx, baseY + 0.10, frontZ},
						mprsVec3{bx, topY - 0.24, frontZ},
						0.022, 0.022, 6, 0, false, false, false)
				}
				// Simple concrete bunk bench inside each cell.
				mprsAddBox(b.concrete, cx-cellW*0.18, baseY+0.45, side*(halfW-0.85), cellW*0.48, 0.12, 0.72)
			}

			// Upper-tier cantilevered steel catwalk and safety railing.
			if tier > 0 {
				catZ := frontZ - side*(catwalkW*0.5)
				mprsAddBox(b.steel, cellBayStart+cellBayLen*0.5, baseY-0.06, catZ, cellBayLen+1.6, 0.12, catwalkW)

				railZ := frontZ - side*(catwalkW-0.06)
				railH := 1.05
				mprsAddCylinderOriented(b.steel,
					mprsVec3{cellBayStart - 0.6, baseY + railH, railZ},
					mprsVec3{cellBayStart + cellBayLen + 0.8, baseY + railH, railZ},
					0.030, 0.030, 6, 0, true, true, true)
				mprsAddCylinderOriented(b.wire,
					mprsVec3{cellBayStart - 0.6, baseY + railH*0.52, railZ},
					mprsVec3{cellBayStart + cellBayLen + 0.8, baseY + railH*0.52, railZ},
					0.018, 0.018, 5, 0, true, true, true)
				for c := 0; c <= cfg.cells; c++ {
					px := cellBayStart + float64(c)*cellW
					mprsAddCylinderOriented(b.steel,
						mprsVec3{px, baseY, railZ},
						mprsVec3{px, baseY + railH, railZ},
						0.026, 0.026, 6, 0, true, false, true)
				}

				// Steel access staircase at +X end leading up to this tier.
				stairX0 := cellBayStart + cellBayLen + 0.45
				stairX1 := math.Min(halfL-0.5, stairX0+math.Min(2.4, tierH*0.85))
				mprsAddStaircase(b.steel, b.wire,
					stairX1, baseY-tierH, catZ,
					stairX0, baseY, catZ,
					math.Min(1.05, catwalkW*0.78), 8)
			}
		}
	}

	// Elevated guard control booth at the -X end of the central atrium.
	boothX := -halfL + 1.65
	boothW := math.Min(3.4, W*0.26)
	boothL := 2.4
	boothBaseH := math.Min(tierH*0.72, 2.2)
	boothCabinH := 1.75
	mprsAddBox(b.concrete, boothX, floorH+boothBaseH*0.5, 0, boothL, boothBaseH, boothW)
	mprsAddBox(b.glass, boothX+0.05, floorH+boothBaseH+boothCabinH*0.5, 0, boothL*0.92, boothCabinH*0.78, boothW*0.92)
	mprsAddBox(b.steel, boothX, floorH+boothBaseH+boothCabinH, 0, boothL+0.25, 0.18, boothW+0.25)
	// Booth corner steel posts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mprsAddBox(b.steel, boothX+sx*boothL*0.47, floorH+boothBaseH+boothCabinH*0.5, sz*boothW*0.47, 0.10, boothCabinH, 0.10)
		}
	}

	// Overhead industrial cage lamps down the central atrium.
	lampCount := int(math.Max(2, math.Min(8, math.Round(L/4.5))))
	for i := 0; i < lampCount; i++ {
		lx := -halfL + 2.5 + (L-5.0)*(float64(i)+0.5)/float64(lampCount)
		jitter := (rng.Float64() - 0.5) * 0.14
		mprsAddCageLamp(b, lx, H-roofBeamH, jitter, math.Min(1.25, H*0.14), 1.0, cfg.segments)
	}
}

// mprsBuildAlcatraz constructs a weathered coastal stone/concrete island penitentiary
// cellhouse with tall barred clerestory windows, reinforced pilasters, entrance portico,
// and an iconic steel-legged water tower.
func mprsBuildAlcatraz(cfg mprsNormalizedOpts, rng *mprsRNG, b *mprsBuilders) {
	L, W, H := cfg.length, cfg.width, cfg.height
	halfL, halfW := L*0.5, W*0.5

	// Stepped coastal rock/concrete seawall foundation plinth.
	plinthH := math.Min(0.85, H*0.09)
	mprsAddBox(b.concrete, 0, plinthH*0.5, 0, L, plinthH, W)

	// Main island cellhouse volume shifted slightly -X to leave space for the iconic water tower on +X.
	houseL := L * 0.72
	houseW := W * 0.58
	houseH := H * 0.64
	houseX := -L * 0.10
	mprsAddBox(b.concrete, houseX, plinthH+houseH*0.5, 0, houseL, houseH, houseW)

	// Cornice molding and stepped parapet roof.
	mprsAddBox(b.concrete, houseX, plinthH+houseH+0.18, 0, houseL+0.36, 0.36, houseW+0.36)
	mprsAddBox(b.concrete, houseX, plinthH+houseH+0.50, 0, houseL+0.10, 0.32, houseW+0.10)

	// Tall barred clerestory windows & stone pilasters along both long facades.
	winCount := cfg.cells
	if winCount > 12 {
		winCount = 12
	}
	bayW := (houseL * 0.86) / float64(winCount)
	winW := math.Min(1.25, bayW*0.58)
	winH := houseH * 0.56
	winY := plinthH + houseH*0.54
	for i := 0; i < winCount; i++ {
		wx := houseX - houseL*0.43 + (float64(i)+0.5)*bayW
		mprsAddBarredWindow(b.concrete, b.steel, b.glass, wx, winY, houseW*0.5+0.03, winW, winH, 0.26, 0, 4)
		mprsAddBarredWindow(b.concrete, b.steel, b.glass, wx, winY, -houseW*0.5-0.03, winW, winH, 0.26, math.Pi, 4)
	}
	for i := 0; i <= winCount; i++ {
		px := houseX - houseL*0.43 + float64(i)*bayW
		mprsAddBox(b.concrete, px, plinthH+houseH*0.5, houseW*0.5+0.10, 0.32, houseH, 0.24)
		mprsAddBox(b.concrete, px, plinthH+houseH*0.5, -houseW*0.5-0.10, 0.32, houseH, 0.24)
	}

	// Fortified front entrance portico on -X end.
	portX := houseX - houseL*0.5 - 0.65
	mprsAddBox(b.concrete, portX, plinthH+houseH*0.36, 0, 1.35, houseH*0.72, math.Min(4.2, houseW*0.42))
	mprsAddBox(b.steel, portX-0.68, plinthH+1.35, 0, 0.14, 2.5, 1.8)
	// Flanking entrance wall lanterns.
	for _, s := range []float64{-1, 1} {
		mprsAddBox(b.steel, portX-0.72, plinthH+2.35, s*1.25, 0.24, 0.34, 0.24)
		mprsAddBox(b.light, portX-0.78, plinthH+2.35, s*1.25, 0.16, 0.22, 0.16)
	}

	// Iconic Alcatraz water tower on +X side reaching Y = H.
	wtX := halfL - math.Max(2.4, L*0.14)
	wtZ := -W * 0.10
	legSpread := math.Max(1.1, math.Min(2.2, math.Min(L, W)*0.11))
	tankBaseY := H * 0.56
	tankTopY := H * 0.84
	tankR := legSpread * 0.92
	// 4 inclined steel trestle legs + X-bracing.
	legs := 4
	for i := 0; i < legs; i++ {
		a := math.Pi/4.0 + 2.0*math.Pi*float64(i)/float64(legs)
		aNext := math.Pi/4.0 + 2.0*math.Pi*float64(i+1)/float64(legs)
		bot := mprsVec3{wtX + legSpread*1.12*math.Cos(a), plinthH, wtZ + legSpread*1.12*math.Sin(a)}
		top := mprsVec3{wtX + tankR*0.86*math.Cos(a), tankBaseY, wtZ + tankR*0.86*math.Sin(a)}
		botN := mprsVec3{wtX + legSpread*1.12*math.Cos(aNext), plinthH, wtZ + legSpread*1.12*math.Sin(aNext)}
		topN := mprsVec3{wtX + tankR*0.86*math.Cos(aNext), tankBaseY, wtZ + tankR*0.86*math.Sin(aNext)}
		mprsAddCylinderOriented(b.steel, bot, top, 0.11, 0.09, 6, 0, true, false, true)
		// Mid horizontal strut and X-brace rods.
		mid := mprsScale(mprsAdd(bot, top), 0.5)
		midN := mprsScale(mprsAdd(botN, topN), 0.5)
		mprsAddCylinderOriented(b.steel, mid, midN, 0.06, 0.06, 6, 0, true, true, true)
		mprsAddCylinderOriented(b.wire, bot, midN, 0.03, 0.03, 5, 0, true, true, true)
		mprsAddCylinderOriented(b.wire, botN, mid, 0.03, 0.03, 5, 0, true, true, true)
	}
	// Central vertical water riser pipe.
	mprsAddCylinderOriented(b.steel, mprsVec3{wtX, plinthH, wtZ}, mprsVec3{wtX, tankBaseY, wtZ}, 0.22, 0.22, cfg.segments, 0, false, false, true)
	// Cylindrical water tank, steel tension hoops, conical roof, and aviation beacon.
	mprsAddCylinderOriented(b.concrete, mprsVec3{wtX, tankBaseY, wtZ}, mprsVec3{wtX, tankTopY, wtZ}, tankR, tankR, cfg.segments, 0, false, true, true)
	for hIdx := 0; hIdx < 3; hIdx++ {
		hy := tankBaseY + (tankTopY-tankBaseY)*(float64(hIdx)+0.5)/3.0
		mprsAddTorusOriented(b.steel, mprsVec3{wtX, hy, wtZ}, mprsVec3{0, 1, 0}, tankR+0.03, 0.035, cfg.segments, 5)
	}
	roofPeak := H - 0.32
	mprsAddCylinderOriented(b.steel, mprsVec3{wtX, tankTopY, wtZ}, mprsVec3{wtX, roofPeak, wtZ}, tankR*1.08, 0.08, cfg.segments, 0, false, true, true)
	mprsAddCylinderOriented(b.light, mprsVec3{wtX, roofPeak, wtZ}, mprsVec3{wtX, H, wtZ}, 0.12, 0.09, 8, 0, false, true, true)

	// Coastal perimeter security fence with razor-wire along front edge.
	fenceY := plinthH + 1.6
	mprsAddRazorWireRun(b.wire, b.steel,
		mprsVec3{-halfL + 1.0, fenceY, halfW - 0.45},
		mprsVec3{halfL - 1.0, fenceY, halfW - 0.45},
		0.26, cfg.segments, rng.Float64()*6.28)
	postCount := int(math.Max(4, math.Floor(L/3.5)))
	for i := 0; i <= postCount; i++ {
		px := -halfL + 1.0 + (L-2.0)*float64(i)/float64(postCount)
		mprsAddCylinderOriented(b.steel, mprsVec3{px, plinthH, halfW - 0.45}, mprsVec3{px, fenceY, halfW - 0.45}, 0.04, 0.04, 6, 0, true, false, true)
	}
}

// mprsBuildSheriff constructs a Wild West frontier timber-and-stone town jailhouse
// with covered wooden porch, false-front parapet, barred jail windows, and sheriff office doorway.
func mprsBuildSheriff(cfg mprsNormalizedOpts, rng *mprsRNG, b *mprsBuilders) {
	L, W, H := cfg.length, cfg.width, cfg.height
	porchD := math.Min(3.0, W*0.24)
	bodyW := W - porchD
	bodyZ := -porchD * 0.5
	deckH := math.Min(0.45, H*0.06)
	eaveH := H * 0.62

	// Raised stone foundation & wooden porch boardwalk.
	mprsAddBox(b.concrete, 0, deckH*0.5, 0, L, deckH, W)

	// Main frontier jailhouse structure.
	mprsAddBox(b.concrete, 0, deckH+eaveH*0.5, bodyZ, L*0.94, eaveH, bodyW*0.94)

	// Stepped Western false-front facade on +Z reaching Y = H.
	frontZ := bodyZ + bodyW*0.47
	parapetH := H - (deckH + eaveH)
	mprsAddBox(b.concrete, 0, deckH+eaveH+parapetH*0.36, frontZ, L*0.94, parapetH*0.72, 0.42)
	mprsAddBox(b.concrete, 0, deckH+eaveH+parapetH*0.82, frontZ, L*0.56, parapetH*0.36, 0.48)
	// Framed "JAIL / SHERIFF" wooden-and-iron fascia sign board.
	mprsAddBox(b.steel, 0, deckH+eaveH+parapetH*0.42, frontZ+0.26, L*0.48, math.Min(0.95, parapetH*0.45), 0.10)
	mprsAddBox(b.wire, 0, deckH+eaveH+parapetH*0.42, frontZ+0.32, L*0.44, math.Min(0.76, parapetH*0.34), 0.05)

	// Pitched gable roof behind the false front.
	roofH := math.Min(parapetH*0.65, bodyW*0.28)
	mprsAddBox(b.concrete, 0, deckH+eaveH+roofH*0.35, bodyZ-0.15, L*0.92, roofH*0.70, bodyW*0.86)

	// Covered wooden front porch (awning roof, timber posts, hitching rail).
	porchZ := frontZ + porchD*0.5
	awningY := deckH + eaveH*0.76
	mprsAddBox(b.concrete, 0, awningY, porchZ, L*0.96, 0.22, porchD+0.2)
	postCount := int(math.Max(4, math.Min(8, math.Round(L/3.5))))
	for i := 0; i < postCount; i++ {
		px := -L*0.44 + L*0.88*float64(i)/float64(postCount-1)
		mprsAddBox(b.concrete, px, deckH+(awningY-deckH)*0.5, frontZ+porchD-0.25, 0.20, awningY-deckH, 0.20)
	}
	// Front hitching rail in steel/iron.
	hitchZ := frontZ + porchD + 0.55
	hitchW := math.Min(4.0, L*0.34)
	mprsAddCylinderOriented(b.steel, mprsVec3{-hitchW * 0.5, 0, hitchZ}, mprsVec3{-hitchW * 0.5, 1.05, hitchZ}, 0.06, 0.06, 6, 0, true, false, true)
	mprsAddCylinderOriented(b.steel, mprsVec3{hitchW * 0.5, 0, hitchZ}, mprsVec3{hitchW * 0.5, 1.05, hitchZ}, 0.06, 0.06, 6, 0, true, false, true)
	mprsAddCylinderOriented(b.steel, mprsVec3{-hitchW * 0.55, 0.98, hitchZ}, mprsVec3{hitchW * 0.55, 0.98, hitchZ}, 0.045, 0.045, 6, 0, true, true, true)

	// Sheriff office doorway on -X side of front facade + warm porch lantern.
	doorX := -L * 0.22
	doorH := math.Min(2.4, eaveH*0.64)
	mprsAddBox(b.steel, doorX, deckH+doorH*0.5, frontZ+0.08, 1.25, doorH, 0.14)
	mprsAddBox(b.glass, doorX, deckH+doorH*0.66, frontZ+0.14, 0.72, doorH*0.36, 0.06)
	mprsAddCageLamp(b, doorX+1.05, awningY-0.12, frontZ+0.85, 0.42+rng.Float64()*0.06, 0.75, cfg.segments)
	mprsAddCageLamp(b, L*0.22, awningY-0.12, frontZ+0.85, 0.42+rng.Float64()*0.06, 0.75, cfg.segments)

	// Barred jail cell windows along front right (jail wing) and both side walls.
	sideWins := cfg.cells
	if sideWins > 6 {
		sideWins = 6
	}
	winW := math.Min(1.2, (bodyW*0.72)/float64(sideWins)*0.55)
	winH := math.Min(1.3, eaveH*0.36)
	winY := deckH + eaveH*0.48
	mprsAddBarredWindow(b.concrete, b.steel, b.glass, L*0.22, winY, frontZ+0.04, math.Min(1.6, L*0.18), winH, 0.24, 0, 4)
	for i := 0; i < sideWins; i++ {
		wz := bodyZ - bodyW*0.34 + bodyW*0.68*(float64(i)+0.5)/float64(sideWins)
		mprsAddBarredWindow(b.concrete, b.steel, b.glass, L*0.47+0.02, winY, wz, winW, winH, 0.24, math.Pi/2.0, 3)
		mprsAddBarredWindow(b.concrete, b.steel, b.glass, -L*0.47-0.02, winY, wz, winW, winH, 0.24, -math.Pi/2.0, 3)
	}

	// Cast-iron stovepipe chimney with wire spark arrestor on roof.
	chimX := L * 0.28
	chimZ := bodyZ - bodyW*0.20
	chimBase := deckH + eaveH + roofH*0.45
	chimTop := math.Min(H-0.25, chimBase+1.6)
	mprsAddCylinderOriented(b.steel, mprsVec3{chimX, chimBase, chimZ}, mprsVec3{chimX, chimTop, chimZ}, 0.20, 0.18, cfg.segments, 0, false, false, true)
	mprsAddTorusOriented(b.wire, mprsVec3{chimX, chimTop + 0.06, chimZ}, mprsVec3{0, 1, 0}, 0.22, 0.025, cfg.segments, 4)
}

// mprsBuildSciFi constructs an armored orbital detention block with hexagonal
// stasis-cell bays, glowing emissive laser barrier bars, and a central security turret hub.
func mprsBuildSciFi(cfg mprsNormalizedOpts, rng *mprsRNG, b *mprsBuilders) {
	L, W, H := cfg.length, cfg.width, cfg.height
	halfL, halfW := L*0.5, W*0.5
	deckH := 0.35

	// Heavy armored orbital deck plinth with chamfered side rails.
	mprsAddBox(b.concrete, 0, deckH*0.5, 0, L, deckH, W)
	mprsAddBox(b.steel, 0, deckH+0.08, -halfW+0.25, L, 0.16, 0.50)
	mprsAddBox(b.steel, 0, deckH+0.08, halfW-0.25, L, 0.16, 0.50)

	// Detention wing bulkhead housings on -Z and +Z sides.
	wingD := W * 0.28
	wingH := H * 0.72
	tierH := (wingH - 0.30) / float64(cfg.tiers)
	bayLen := L * 0.84
	bayW := bayLen / float64(cfg.cells)
	hexR := math.Min(bayW*0.40, tierH*0.42)

	for _, side := range []float64{-1, 1} {
		wingZ := side * (halfW - wingD*0.5 - 0.25)
		faceZ := side * (halfW - wingD - 0.25)
		mprsAddBox(b.concrete, 0, deckH+wingH*0.5, wingZ, L*0.92, wingH, wingD)

		// Angled structural armored ribs along the wing exterior.
		ribCount := cfg.cells + 1
		for r := 0; r < ribCount; r++ {
			rx := -bayLen*0.5 + float64(r)*bayW
			mprsAddBox(b.steel, rx, deckH+wingH*0.52, wingZ, 0.24, wingH+0.25, wingD+0.32)
		}

		// Hexagonal stasis-cell bays with glowing laser-grid barrier bars.
		for tier := 0; tier < cfg.tiers; tier++ {
			cy := deckH + 0.15 + (float64(tier)+0.5)*tierH
			for c := 0; c < cfg.cells; c++ {
				cx := -bayLen*0.5 + (float64(c)+0.5)*bayW
				// Hexagonal armored collar frame facing inward.
				p0 := mprsVec3{cx, cy, faceZ + side*0.18}
				p1 := mprsVec3{cx, cy, faceZ - side*0.16}
				mprsAddCylinderOriented(b.steel, p0, p1, hexR*1.08, hexR*1.02, 6, math.Pi/6.0, true, false, false)
				// Recessed dark viewport glazing inside the stasis pod.
				mprsAddCylinderOriented(b.glass,
					mprsVec3{cx, cy, faceZ + side*0.10},
					mprsVec3{cx, cy, faceZ + side*0.02},
					hexR*0.86, hexR*0.86, 6, math.Pi/6.0, true, true, true)
				// Glowing laser-grid barrier bars sealing the cell front.
				laserZ := faceZ - side*0.10
				for bi := -1; bi <= 1; bi++ {
					bx := cx + float64(bi)*hexR*0.38
					barHalfH := hexR * 0.72
					mprsAddCylinderOriented(b.light,
						mprsVec3{bx, cy - barHalfH, laserZ},
						mprsVec3{bx, cy + barHalfH, laserZ},
						0.026, 0.026, 6, 0, false, true, true)
				}
				mprsAddCylinderOriented(b.light,
					mprsVec3{cx - hexR*0.72, cy, laserZ},
					mprsVec3{cx + hexR*0.72, cy, laserZ},
					0.024, 0.024, 6, 0, false, true, true)
			}

			// Cantilevered upper-tier steel catwalk.
			if tier > 0 {
				catY := deckH + 0.15 + float64(tier)*tierH
				catZ := faceZ - side*0.85
				mprsAddBox(b.steel, 0, catY-0.06, catZ, bayLen+0.8, 0.12, 1.35)
				mprsAddCylinderOriented(b.wire,
					mprsVec3{-bayLen * 0.5, catY + 0.95, catZ - side*0.62},
					mprsVec3{bayLen * 0.5, catY + 0.95, catZ - side*0.62},
					0.025, 0.025, 6, 0, true, true, true)
			}
		}
	}

	// Central octagonal security turret hub & command spire reaching Y = H.
	hubR := math.Min(W*0.16, L*0.12)
	hubBodyH := H * 0.62
	mprsAddCylinderOriented(b.concrete, mprsVec3{0, deckH, 0}, mprsVec3{0, deckH + hubBodyH, 0}, hubR*1.12, hubR*0.92, 8, math.Pi/8.0, true, true, true)
	mprsAddCylinderOriented(b.glass, mprsVec3{0, deckH + hubBodyH*0.52, 0}, mprsVec3{0, deckH + hubBodyH*0.82, 0}, hubR*0.96, hubR*0.94, 8, math.Pi/8.0, true, false, false)
	mprsAddCylinderOriented(b.steel, mprsVec3{0, deckH + hubBodyH, 0}, mprsVec3{0, deckH + hubBodyH + 0.35, 0}, hubR*1.04, hubR*0.80, 8, math.Pi/8.0, true, true, true)

	// Dual-barrel automated security turret mounted atop the central hub + dorsal sensor spire.
	turretY := deckH + hubBodyH + 0.65
	turretYaw := rng.Float64() * math.Pi * 2.0
	mprsAddCylinderOriented(b.steel, mprsVec3{0, deckH + hubBodyH + 0.32, 0}, mprsVec3{0, turretY + 0.25, 0}, hubR*0.48, hubR*0.40, 8, turretYaw, true, true, true)
	for _, s := range []float64{-0.22, 0.22} {
		dir := mprsVec3{math.Cos(turretYaw), 0, math.Sin(turretYaw)}
		side := mprsVec3{-dir.z, 0, dir.x}
		p0 := mprsAdd(mprsVec3{0, turretY, 0}, mprsScale(side, s))
		p1 := mprsAdd(p0, mprsScale(dir, hubR*1.15))
		mprsAddCylinderOriented(b.steel, p0, p1, 0.065, 0.055, cfg.segments, 0, false, true, true)
		mprsAddCylinderOriented(b.light, p1, mprsAdd(p1, mprsScale(dir, 0.14)), 0.048, 0.040, 8, 0, false, false, true)
	}
	// Sensor mast reaching exact H.
	mprsAddCylinderOriented(b.wire, mprsVec3{0, turretY + 0.22, 0}, mprsVec3{0, H, 0}, 0.05, 0.025, 8, 0, false, false, true)
	mprsAddTorusOriented(b.light, mprsVec3{0, H - 0.28, 0}, mprsVec3{0, 1, 0}, 0.28, 0.035, cfg.segments, 5)

	// Additional perimeter security turret pylons based on cfg.towers.
	pylonSpots := [][2]float64{
		{-halfL + 1.2, -halfW + 1.2},
		{halfL - 1.2, -halfW + 1.2},
		{-halfL + 1.2, halfW - 1.2},
		{halfL - 1.2, halfW - 1.2},
		{-halfL + 1.2, 0},
		{halfL - 1.2, 0},
		{0, -halfW + 1.2},
		{0, halfW - 1.2},
	}
	for i := 0; i < cfg.towers && i < len(pylonSpots); i++ {
		px, pz := pylonSpots[i][0], pylonSpots[i][1]
		pyH := H * 0.80
		mprsAddCylinderOriented(b.steel, mprsVec3{px, deckH, pz}, mprsVec3{px, pyH, pz}, 0.42, 0.28, 6, 0, true, false, true)
		mprsAddCylinderOriented(b.light, mprsVec3{px, pyH, pz}, mprsVec3{px, pyH + 0.26, pz}, 0.20, 0.16, 6, 0, true, false, true)
	}
}

func mprsCombinedBounds(sms ...*mprsSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	found := false
	for _, sm := range sms {
		for _, v := range sm.positions {
			found = true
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
	if !found {
		return [3]float64{}, [3]float64{}
	}
	return bMin, bMax
}

func mprsNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mprsRNG struct {
	state uint64
}

func mprsNewRNG(seed int64) *mprsRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mprsRNG{state: s}
}

func (r *mprsRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mprsRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mprsCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mprsCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mprsCleanZero(v[0]), mprsCleanZero(v[1]), mprsCleanZero(v[2])}
}

func mprsIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mprsParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mprsSRGBToLinear(float64(r) / 255.0),
		mprsSRGBToLinear(float64(g) / 255.0),
		mprsSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mprsSRGBToLinear(c float64) float64 {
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

func mprsWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshprison-*.tmp")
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
