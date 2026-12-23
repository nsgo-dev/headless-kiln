package authormeshfiretruck

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mdrlDefaultPreset      = "tbm"
	mdrlDefaultFlutes      = 4
	mdrlDefaultBitTwist    = 2.5
	mdrlDefaultSegments    = 24
	mdrlDefaultSeed        = int64(1)
	mdrlDefaultSteelColor  = "#c8d0d8"
	mdrlDefaultBrassColor  = "#c89238"
	mdrlDefaultRubberColor = "#1c1e22"

	mdrlMinFlutes   = 2
	mdrlMaxFlutes   = 12
	mdrlMinBitTwist = 0.5
	mdrlMaxBitTwist = 8.0
	mdrlMinSegments = 8
	mdrlMaxSegments = 64

	mdrlEmissiveScale = float32(2.6)
)

// MeshDrillOptions configures BuildMeshDrill and WriteMeshDrillGLB.
type MeshDrillOptions struct {
	Preset      string
	Radius      float64 // base radius in meters; 0 selects the preset default
	Length      float64 // overall length in meters; 0 selects the preset default
	Height      float64 // overall height in meters; 0 selects the preset default
	Flutes      int
	BitTwist    float64
	Segments    int
	Seed        int64
	PaintColor  string
	SteelColor  string
	BrassColor  string
	RubberColor string
	LightColor  string
}

// DefaultMeshDrillOptions returns the default procedural drill generator options.
func DefaultMeshDrillOptions() MeshDrillOptions {
	return MeshDrillOptions{
		Preset:      mdrlDefaultPreset,
		Radius:      0,
		Length:      0,
		Height:      0,
		Flutes:      mdrlDefaultFlutes,
		BitTwist:    mdrlDefaultBitTwist,
		Segments:    mdrlDefaultSegments,
		Seed:        mdrlDefaultSeed,
		PaintColor:  "",
		SteelColor:  mdrlDefaultSteelColor,
		BrassColor:  mdrlDefaultBrassColor,
		RubberColor: mdrlDefaultRubberColor,
		LightColor:  "",
	}
}

// MeshDrillReport summarizes a BuildMeshDrill or WriteMeshDrillGLB run.
type MeshDrillReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Radius      float64    `json:"radius"`
	Length      float64    `json:"length"`
	Height      float64    `json:"height"`
	Flutes      int        `json:"flutes"`
	BitTwist    float64    `json:"bitTwist"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mdrlPresetDefaults struct {
	radius     float64
	length     float64
	height     float64
	paintColor string
	lightColor string
}

func mdrlDefaultsForPreset(preset string) mdrlPresetDefaults {
	switch preset {
	case "mole":
		return mdrlPresetDefaults{
			radius:     1.45,
			length:     6.2,
			height:     2.8,
			paintColor: "#2a6e72",
			lightColor: "#ffaa24",
		}
	case "press":
		return mdrlPresetDefaults{
			radius:     0.24,
			length:     0.62,
			height:     1.65,
			paintColor: "#3d4a54",
			lightColor: "#48e068",
		}
	case "handheld":
		return mdrlPresetDefaults{
			radius:     0.036,
			length:     0.24,
			height:     0.22,
			paintColor: "#1d7a82",
			lightColor: "#e8f8ff",
		}
	case "steampunk":
		return mdrlPresetDefaults{
			radius:     1.15,
			length:     4.6,
			height:     2.6,
			paintColor: "#3a3634",
			lightColor: "#ff6a18",
		}
	default: // tbm
		return mdrlPresetDefaults{
			radius:     2.8,
			length:     11.5,
			height:     5.8,
			paintColor: "#e0a818",
			lightColor: "#ffcf48",
		}
	}
}

type mdrlNormalizedOpts struct {
	preset      string
	radius      float64
	length      float64
	height      float64
	flutes      int
	bitTwist    float64
	segments    int
	seed        int64
	paintColor  [3]float64
	steelColor  [3]float64
	brassColor  [3]float64
	rubberColor [3]float64
	lightColor  [3]float64
}

func mdrlNormalizeOptions(opts MeshDrillOptions) (mdrlNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mdrlDefaultPreset
	}
	switch preset {
	case "tbm", "mole", "press", "handheld", "steampunk":
	default:
		return mdrlNormalizedOpts{}, fmt.Errorf("gen mesh drill: unsupported preset %q (want tbm, mole, press, handheld, or steampunk)", opts.Preset)
	}

	pd := mdrlDefaultsForPreset(preset)

	radius := opts.Radius
	if !mdrlIsFinite(radius) || radius < 0 {
		return mdrlNormalizedOpts{}, fmt.Errorf("gen mesh drill: radius must be finite and >= 0, got %v", opts.Radius)
	}
	if radius == 0 {
		radius = pd.radius
	}

	length := opts.Length
	if !mdrlIsFinite(length) || length < 0 {
		return mdrlNormalizedOpts{}, fmt.Errorf("gen mesh drill: length must be finite and >= 0, got %v", opts.Length)
	}
	if length == 0 {
		length = pd.length
	}

	height := opts.Height
	if !mdrlIsFinite(height) || height < 0 {
		return mdrlNormalizedOpts{}, fmt.Errorf("gen mesh drill: height must be finite and >= 0, got %v", opts.Height)
	}
	if height == 0 {
		height = pd.height
	}

	flutes := opts.Flutes
	if flutes == 0 {
		flutes = mdrlDefaultFlutes
	}
	if flutes < mdrlMinFlutes || flutes > mdrlMaxFlutes {
		return mdrlNormalizedOpts{}, fmt.Errorf("gen mesh drill: flutes must be in [%d, %d], got %d", mdrlMinFlutes, mdrlMaxFlutes, opts.Flutes)
	}

	bitTwist := opts.BitTwist
	if bitTwist == 0 {
		bitTwist = mdrlDefaultBitTwist
	}
	if !mdrlIsFinite(bitTwist) || bitTwist < mdrlMinBitTwist || bitTwist > mdrlMaxBitTwist {
		return mdrlNormalizedOpts{}, fmt.Errorf("gen mesh drill: bit-twist must be in [%.1f, %.1f], got %v", mdrlMinBitTwist, mdrlMaxBitTwist, opts.BitTwist)
	}

	segments := opts.Segments
	if segments == 0 {
		segments = mdrlDefaultSegments
	}
	if segments < mdrlMinSegments || segments > mdrlMaxSegments {
		return mdrlNormalizedOpts{}, fmt.Errorf("gen mesh drill: segments must be in [%d, %d], got %d", mdrlMinSegments, mdrlMaxSegments, opts.Segments)
	}

	parseOrDefault := func(raw, def, label string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mdrlParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, fmt.Errorf("gen mesh drill: %s: %w", label, err)
		}
		return c, nil
	}

	paintColor, err := parseOrDefault(opts.PaintColor, pd.paintColor, "paint-color")
	if err != nil {
		return mdrlNormalizedOpts{}, err
	}
	steelColor, err := parseOrDefault(opts.SteelColor, mdrlDefaultSteelColor, "steel-color")
	if err != nil {
		return mdrlNormalizedOpts{}, err
	}
	brassColor, err := parseOrDefault(opts.BrassColor, mdrlDefaultBrassColor, "brass-color")
	if err != nil {
		return mdrlNormalizedOpts{}, err
	}
	rubberColor, err := parseOrDefault(opts.RubberColor, mdrlDefaultRubberColor, "rubber-color")
	if err != nil {
		return mdrlNormalizedOpts{}, err
	}
	lightColor, err := parseOrDefault(opts.LightColor, pd.lightColor, "light-color")
	if err != nil {
		return mdrlNormalizedOpts{}, err
	}

	return mdrlNormalizedOpts{
		preset:      preset,
		radius:      radius,
		length:      length,
		height:      height,
		flutes:      flutes,
		bitTwist:    bitTwist,
		segments:    segments,
		seed:        opts.Seed,
		paintColor:  paintColor,
		steelColor:  steelColor,
		brassColor:  brassColor,
		rubberColor: rubberColor,
		lightColor:  lightColor,
	}, nil
}

type mdrlBuckets struct {
	paint  *mdrlSubmesh
	steel  *mdrlSubmesh
	brass  *mdrlSubmesh
	rubber *mdrlSubmesh
	light  *mdrlSubmesh
}

// BuildMeshDrill constructs a deterministic procedural drill machine, vehicle, or tool prop model.
func BuildMeshDrill(opts MeshDrillOptions) (*scenemodel.Built, MeshDrillReport, error) {
	cfg, err := mdrlNormalizeOptions(opts)
	if err != nil {
		return nil, MeshDrillReport{}, err
	}

	b := mdrlBuckets{
		paint:  &mdrlSubmesh{},
		steel:  &mdrlSubmesh{},
		brass:  &mdrlSubmesh{},
		rubber: &mdrlSubmesh{},
		light:  &mdrlSubmesh{},
	}
	rng := mdrlNewRNG(cfg.seed)

	switch cfg.preset {
	case "tbm":
		mdrlBuildTBM(cfg, rng, b)
	case "mole":
		mdrlBuildMole(cfg, rng, b)
	case "press":
		mdrlBuildPress(cfg, rng, b)
	case "handheld":
		mdrlBuildHandheld(cfg, rng, b)
	case "steampunk":
		mdrlBuildSteampunk(cfg, rng, b)
	}

	// Ground all submeshes cleanly so boundsMin.Y == 0.
	allBuckets := []*mdrlSubmesh{b.paint, b.steel, b.brass, b.rubber, b.light}
	minY := math.Inf(1)
	for _, sm := range allBuckets {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sm := range allBuckets {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	paintRough := float32(0.42)
	paintMetal := float32(0.32)
	switch cfg.preset {
	case "press":
		paintRough = 0.54
		paintMetal = 0.42
	case "handheld":
		paintRough = 0.36
		paintMetal = 0.08
	case "steampunk":
		paintRough = 0.56
		paintMetal = 0.72
	}

	paintMat := scenemodel.Material{
		Name: "drill_paint",
		BaseColor: math3d.Vec4{
			X: float32(cfg.paintColor[0]),
			Y: float32(cfg.paintColor[1]),
			Z: float32(cfg.paintColor[2]),
			W: 1.0,
		},
		Roughness: paintRough,
		Metallic:  paintMetal,
	}
	steelMat := scenemodel.Material{
		Name: "drill_steel",
		BaseColor: math3d.Vec4{
			X: float32(cfg.steelColor[0]),
			Y: float32(cfg.steelColor[1]),
			Z: float32(cfg.steelColor[2]),
			W: 1.0,
		},
		Roughness: 0.24,
		Metallic:  0.90,
	}
	brassMat := scenemodel.Material{
		Name: "drill_brass",
		BaseColor: math3d.Vec4{
			X: float32(cfg.brassColor[0]),
			Y: float32(cfg.brassColor[1]),
			Z: float32(cfg.brassColor[2]),
			W: 1.0,
		},
		Roughness: 0.28,
		Metallic:  0.88,
	}
	rubberMat := scenemodel.Material{
		Name: "drill_rubber",
		BaseColor: math3d.Vec4{
			X: float32(cfg.rubberColor[0]),
			Y: float32(cfg.rubberColor[1]),
			Z: float32(cfg.rubberColor[2]),
			W: 1.0,
		},
		Roughness: 0.86,
		Metallic:  0.04,
	}
	lightMat := scenemodel.Material{
		Name: "drill_light",
		BaseColor: math3d.Vec4{
			X: float32(cfg.lightColor[0]),
			Y: float32(cfg.lightColor[1]),
			Z: float32(cfg.lightColor[2]),
			W: 1.0,
		},
		Emissive: math3d.Vec3{
			X: float32(cfg.lightColor[0]) * mdrlEmissiveScale,
			Y: float32(cfg.lightColor[1]) * mdrlEmissiveScale,
			Z: float32(cfg.lightColor[2]) * mdrlEmissiveScale,
		},
		Roughness: 0.18,
		Metallic:  0.05,
	}

	type mdrlSlot struct {
		mesh *mdrlSubmesh
		mat  scenemodel.Material
		emis bool
	}
	slots := []mdrlSlot{
		{b.paint, paintMat, false},
		{b.steel, steelMat, false},
		{b.brass, brassMat, false},
		{b.rubber, rubberMat, false},
		{b.light, lightMat, true},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	hasEmissive := false
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   sl.mesh.indices,
			},
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		if sl.emis {
			hasEmissive = true
		}
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("drill")
	if err := root.AddChild(node); err != nil {
		return nil, MeshDrillReport{}, fmt.Errorf("gen mesh drill: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"drill": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "drill",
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

	rep := MeshDrillReport{
		Preset:      cfg.preset,
		Radius:      cfg.radius,
		Length:      cfg.length,
		Height:      cfg.height,
		Flutes:      cfg.flutes,
		BitTwist:    cfg.bitTwist,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		BoundsMin:   mdrlCleanVec3(bMin),
		BoundsMax:   mdrlCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshDrillGLB generates a procedural drill GLB and writes it atomically to outPath.
func WriteMeshDrillGLB(outPath string, opts MeshDrillOptions) (MeshDrillReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshDrillReport{}, errors.New("gen mesh drill: output path is required")
	}

	built, rep, err := BuildMeshDrill(opts)
	if err != nil {
		return MeshDrillReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshDrillReport{}, fmt.Errorf("gen mesh drill: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshDrillReport{}, fmt.Errorf("gen mesh drill: mkdir: %w", err)
	}
	if err := mdrlWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshDrillReport{}, fmt.Errorf("gen mesh drill: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mdrlSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mdrlSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mdrlSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mdrlNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mdrlSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mdrlVec3 struct {
	x, y, z float64
}

func mdrlAdd(a, b mdrlVec3) mdrlVec3 { return mdrlVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mdrlSub(a, b mdrlVec3) mdrlVec3 { return mdrlVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mdrlScale(a mdrlVec3, s float64) mdrlVec3 { return mdrlVec3{a.x * s, a.y * s, a.z * s} }

func mdrlDot(a, b mdrlVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mdrlCross(a, b mdrlVec3) mdrlVec3 {
	return mdrlVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mdrlLen(a mdrlVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mdrlUnit(a mdrlVec3) mdrlVec3 {
	nx, ny, nz := mdrlNormalize3(a.x, a.y, a.z)
	return mdrlVec3{nx, ny, nz}
}

func mdrlOrthoBasis(axis mdrlVec3) (mdrlVec3, mdrlVec3, mdrlVec3) {
	w := mdrlUnit(axis)
	ref := mdrlVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mdrlVec3{1, 0, 0}
	}
	u := mdrlUnit(mdrlCross(ref, w))
	v := mdrlUnit(mdrlCross(w, u))
	return u, v, w
}

// mdrlAddBox appends an axis-aligned box centered at center with full extents (sx, sy, sz).
func mdrlAddBox(m *mdrlSubmesh, center, size mdrlVec3) {
	mdrlAddBoxOriented(m, center, mdrlVec3{1, 0, 0}, mdrlVec3{0, 1, 0}, mdrlVec3{0, 0, 1}, size.x, size.y, size.z)
}

// mdrlAddBoxOriented appends an oriented box centered at center with orthonormal axes u, v, w and full extents sx, sy, sz.
func mdrlAddBoxOriented(m *mdrlSubmesh, center, u, v, w mdrlVec3, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hu := mdrlScale(u, sx*0.5)
	hv := mdrlScale(v, sy*0.5)
	hw := mdrlScale(w, sz*0.5)

	addFace := func(n, a, b, c, d mdrlVec3) {
		ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
		ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, 1, 0)
		ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, 1, 1)
		id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, 1)
		m.AddTri(ia, ib, ic)
		m.AddTri(ia, ic, id)
	}

	c000 := mdrlSub(mdrlSub(mdrlSub(center, hu), hv), hw)
	c100 := mdrlSub(mdrlSub(mdrlAdd(center, hu), hv), hw)
	c110 := mdrlSub(mdrlAdd(mdrlAdd(center, hu), hv), hw)
	c010 := mdrlSub(mdrlAdd(mdrlSub(center, hu), hv), hw)
	c001 := mdrlAdd(mdrlSub(mdrlSub(center, hu), hv), hw)
	c101 := mdrlAdd(mdrlSub(mdrlAdd(center, hu), hv), hw)
	c111 := mdrlAdd(mdrlAdd(mdrlAdd(center, hu), hv), hw)
	c011 := mdrlAdd(mdrlAdd(mdrlSub(center, hu), hv), hw)

	addFace(w, c001, c101, c111, c011)                // +w
	addFace(mdrlScale(w, -1), c100, c000, c010, c110) // -w
	addFace(u, c101, c100, c110, c111)                // +u
	addFace(mdrlScale(u, -1), c000, c001, c011, c010) // -u
	addFace(v, c011, c111, c110, c010)                // +v
	addFace(mdrlScale(v, -1), c000, c100, c101, c001) // -v
}

// mdrlAddCylinderOriented adds a cylinder, cone, or frustum along p0 -> p1 with outward normals and UVs.
func mdrlAddCylinderOriented(m *mdrlSubmesh, p0, p1 mdrlVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mdrlSub(p1, p0)
	length := mdrlLen(axis)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mdrlOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mdrlVec3, rad, angle float64) mdrlVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mdrlAdd(base, mdrlAdd(mdrlScale(uAxis, rad*c), mdrlScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mdrlVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mdrlAdd(mdrlScale(uAxis, c), mdrlScale(vAxis, s))
		return mdrlUnit(mdrlAdd(mdrlScale(radDir, nr), mdrlScale(wAxis, nw)))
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
		nStart := mdrlScale(wAxis, -1)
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

// mdrlAddTorusOriented builds a closed torus ring centered at center with normal along axis.
func mdrlAddTorusOriented(m *mdrlSubmesh, center, axis mdrlVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mdrlOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mdrlVec3, mdrlVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mdrlAdd(mdrlScale(uAxis, ca), mdrlScale(vAxis, sa))
		n := mdrlUnit(mdrlAdd(mdrlScale(radDir, cb), mdrlScale(wAxis, sb)))
		p := mdrlAdd(center, mdrlAdd(mdrlScale(radDir, majorR+minorR*cb), mdrlScale(wAxis, minorR*sb)))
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

// mdrlAddHelicalAuger builds a parametric helical fluted drill bit or conical nose auger along p0 -> p1.
func mdrlAddHelicalAuger(m *mdrlSubmesh, p0, p1 mdrlVec3, r0, r1 float64, flutes int, twistTurns, fluteDepth float64, axialSteps, radialSegs int, phaseOffset float64) {
	axis := mdrlSub(p1, p0)
	length := mdrlLen(axis)
	if length < 1e-8 || radialSegs < 8 || axialSteps < 4 {
		return
	}
	uAxis, vAxis, wAxis := mdrlOrthoBasis(axis)

	// Ensure radial resolution captures every flute crisply.
	minRadial := flutes * 6
	if radialSegs < minRadial {
		radialSegs = minRadial
	}
	if radialSegs > 96 {
		radialSegs = 96
	}

	evalPoint := func(t, theta float64) mdrlVec3 {
		// Smoothly taper to a point at tip if r1 is very small.
		baseR := r0 + (r1-r0)*t
		// Taper flute depth near both ends so base and tip seat cleanly.
		env := 1.0
		if t < 0.08 {
			env = t / 0.08
		} else if t > 0.92 {
			env = (1.0 - t) / 0.08
		}
		phi := float64(flutes)*(theta-2.0*math.Pi*twistTurns*t) + phaseOffset
		// Asymmetric sharpened ridge profile for helical cutting flights.
		wave := 0.5*(1.0+math.Cos(phi)) + 0.18*math.Sin(2.0*phi)
		rad := baseR * (1.0 - fluteDepth*env*(1.0-wave))
		if rad < 1e-5 {
			rad = 1e-5
		}
		c, s := math.Cos(theta), math.Sin(theta)
		center := mdrlAdd(p0, mdrlScale(wAxis, t*length))
		return mdrlAdd(center, mdrlAdd(mdrlScale(uAxis, rad*c), mdrlScale(vAxis, rad*s)))
	}

	evalNormal := func(t, theta float64) mdrlVec3 {
		dt := 1e-3
		dth := 1e-3
		tA := math.Max(0, t-dt)
		tB := math.Min(1, t+dt)
		pT0 := evalPoint(tA, theta)
		pT1 := evalPoint(tB, theta)
		dPdt := mdrlSub(pT1, pT0)

		pTh0 := evalPoint(t, theta-dth)
		pTh1 := evalPoint(t, theta+dth)
		dPdth := mdrlSub(pTh1, pTh0)

		n := mdrlCross(dPdth, dPdt)
		if mdrlLen(n) < 1e-10 {
			c, s := math.Cos(theta), math.Sin(theta)
			return mdrlUnit(mdrlAdd(mdrlScale(uAxis, c), mdrlScale(vAxis, s)))
		}
		n = mdrlUnit(n)
		// Ensure normal points outward from axis.
		c, s := math.Cos(theta), math.Sin(theta)
		radDir := mdrlAdd(mdrlScale(uAxis, c), mdrlScale(vAxis, s))
		if mdrlDot(n, radDir) < 0 {
			n = mdrlScale(n, -1)
		}
		return n
	}

	stride := radialSegs + 1
	grid := make([]uint32, (axialSteps+1)*stride)
	for i := 0; i <= axialSteps; i++ {
		t := float64(i) / float64(axialSteps)
		for j := 0; j <= radialSegs; j++ {
			u := float64(j) / float64(radialSegs)
			theta := 2.0 * math.Pi * u
			p := evalPoint(t, theta)
			n := evalNormal(t, theta)
			grid[i*stride+j] = m.AddVertex(p.x, p.y, p.z, n.x, n.y, n.z, u, t)
		}
	}

	for i := 0; i < axialSteps; i++ {
		for j := 0; j < radialSegs; j++ {
			a := grid[i*stride+j]
			b := grid[i*stride+j+1]
			c := grid[(i+1)*stride+j+1]
			d := grid[(i+1)*stride+j]
			m.AddTri(a, b, c)
			m.AddTri(a, c, d)
		}
	}

	// Cap base at p0.
	if r0 > 1e-5 {
		nStart := mdrlScale(wAxis, -1)
		center := m.AddVertex(p0.x, p0.y, p0.z, nStart.x, nStart.y, nStart.z, 0.5, 0.5)
		ring := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(radialSegs)
			pt := evalPoint(0, theta)
			ring[j] = m.AddVertex(pt.x, pt.y, pt.z, nStart.x, nStart.y, nStart.z, 0.5+0.5*math.Cos(theta), 0.5+0.5*math.Sin(theta))
		}
		for j := 0; j < radialSegs; j++ {
			m.AddTri(center, ring[j+1], ring[j])
		}
	}

	// Cap tip at p1.
	if r1 > 1e-5 {
		center := m.AddVertex(p1.x, p1.y, p1.z, wAxis.x, wAxis.y, wAxis.z, 0.5, 0.5)
		ring := make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			theta := 2.0 * math.Pi * float64(j) / float64(radialSegs)
			pt := evalPoint(1, theta)
			ring[j] = m.AddVertex(pt.x, pt.y, pt.z, wAxis.x, wAxis.y, wAxis.z, 0.5+0.5*math.Cos(theta), 0.5+0.5*math.Sin(theta))
		}
		for j := 0; j < radialSegs; j++ {
			m.AddTri(center, ring[j], ring[j+1])
		}
	}
}

// mdrlAddRivetRing places riveted studs around a ring perpendicular to axis.
func mdrlAddRivetRing(m *mdrlSubmesh, center, axis mdrlVec3, ringR, rivetR, rivetH float64, count int, offset float64) {
	if count <= 0 || rivetR <= 0 || rivetH <= 0 {
		return
	}
	uAxis, vAxis, _ := mdrlOrthoBasis(axis)
	for i := 0; i < count; i++ {
		a := offset + 2.0*math.Pi*float64(i)/float64(count)
		radDir := mdrlAdd(mdrlScale(uAxis, math.Cos(a)), mdrlScale(vAxis, math.Sin(a)))
		p0 := mdrlAdd(center, mdrlScale(radDir, ringR))
		p1 := mdrlAdd(p0, mdrlScale(radDir, rivetH))
		mdrlAddCylinderOriented(m, p0, p1, rivetR, rivetR*0.65, 6, a, true, false, true)
	}
}

// mdrlAddLightPod builds a cylindrical floodlight housing with an emissive lens face.
func mdrlAddLightPod(housing, lens *mdrlSubmesh, center, dir mdrlVec3, radius, depth float64, segs int) {
	d := mdrlUnit(dir)
	pBack := mdrlSub(center, mdrlScale(d, depth*0.5))
	pMid := mdrlAdd(center, mdrlScale(d, depth*0.35))
	pFront := mdrlAdd(center, mdrlScale(d, depth*0.5))
	s := segs
	if s > 16 {
		s = 16
	}
	if s < 8 {
		s = 8
	}
	mdrlAddCylinderOriented(housing, pBack, pMid, radius*0.82, radius*1.08, s, 0, false, true, true)
	mdrlAddCylinderOriented(lens, pMid, pFront, radius*0.92, radius*0.88, s, 0, false, false, true)
}

// mdrlAddGauge builds an ornate circular pressure gauge with brass bezel, glowing dial, and steel needle.
func mdrlAddGauge(brass, light, steel *mdrlSubmesh, center, normal mdrlVec3, radius float64, needleAngle float64) {
	n := mdrlUnit(normal)
	uAxis, vAxis, _ := mdrlOrthoBasis(n)
	pBack := mdrlSub(center, mdrlScale(n, radius*0.32))
	pFace := mdrlAdd(center, mdrlScale(n, radius*0.18))
	pRim := mdrlAdd(center, mdrlScale(n, radius*0.26))
	mdrlAddCylinderOriented(brass, pBack, pFace, radius*1.08, radius*1.12, 16, 0, false, true, true)
	mdrlAddTorusOriented(brass, pRim, n, radius*1.02, radius*0.12, 16, 6)
	mdrlAddCylinderOriented(light, pFace, mdrlAdd(pFace, mdrlScale(n, radius*0.06)), radius*0.90, radius*0.90, 16, 0, false, false, true)
	// Steel needle.
	needleDir := mdrlAdd(mdrlScale(uAxis, math.Cos(needleAngle)), mdrlScale(vAxis, math.Sin(needleAngle)))
	needleBase := mdrlAdd(pFace, mdrlScale(n, radius*0.10))
	needleTip := mdrlAdd(needleBase, mdrlScale(needleDir, radius*0.72))
	mdrlAddCylinderOriented(steel, needleBase, needleTip, radius*0.07, radius*0.03, 6, 0, false, true, true)
}

// mdrlAddTrackAssembly builds one caterpillar track unit grounded at yBottom along [zStart, zEnd].
func mdrlAddTrackAssembly(rubber, steel, paint *mdrlSubmesh, centerX, yBottom, zStart, zEnd, trackW, trackH float64, segs int) {
	wheelR := trackH * 0.44
	beltThick := trackH * 0.12
	wheelY := yBottom + wheelR + beltThick*0.5
	zMid := 0.5 * (zStart + zEnd)
	span := math.Abs(zEnd - zStart)
	if span < wheelR*2.2 {
		span = wheelR * 2.2
	}
	zFront := zMid + span*0.5 - wheelR
	zRear := zMid - span*0.5 + wheelR

	wSegs := segs
	if wSegs > 20 {
		wSegs = 20
	}
	if wSegs < 10 {
		wSegs = 10
	}

	// Front and rear drive sprockets.
	for _, zPos := range []float64{zRear, zFront} {
		pL := mdrlVec3{centerX - trackW*0.42, wheelY, zPos}
		pR := mdrlVec3{centerX + trackW*0.42, wheelY, zPos}
		mdrlAddCylinderOriented(steel, pL, pR, wheelR*0.92, wheelR*0.92, wSegs, 0, false, true, true)
		// Rubber wrap around sprocket end.
		mdrlAddTorusOriented(rubber, mdrlVec3{centerX, wheelY, zPos}, mdrlVec3{1, 0, 0}, wheelR, beltThick*0.55, wSegs, 6)
		// Hub cap.
		mdrlAddCylinderOriented(paint,
			mdrlVec3{centerX - trackW*0.48, wheelY, zPos},
			mdrlVec3{centerX + trackW*0.48, wheelY, zPos},
			wheelR*0.36, wheelR*0.36, 8, 0, true, true, true)
	}

	// Intermediate bogie road wheels.
	bogies := 3
	for i := 1; i <= bogies; i++ {
		t := float64(i) / float64(bogies+1)
		zPos := zRear + (zFront-zRear)*t
		mdrlAddCylinderOriented(steel,
			mdrlVec3{centerX - trackW*0.40, wheelY - wheelR*0.18, zPos},
			mdrlVec3{centerX + trackW*0.40, wheelY - wheelR*0.18, zPos},
			wheelR*0.74, wheelR*0.74, 12, 0, false, true, true)
	}

	// Upper and lower rubber track runs.
	runLen := zFront - zRear
	mdrlAddBox(rubber, mdrlVec3{centerX, yBottom + beltThick*0.5, zMid}, mdrlVec3{trackW, beltThick, runLen + wheelR*0.4})
	mdrlAddBox(rubber, mdrlVec3{centerX, yBottom + trackH - beltThick*0.5, zMid}, mdrlVec3{trackW, beltThick, runLen + wheelR*0.4})

	// Grouser tread cleats along top and bottom runs.
	cleats := 8
	for i := 0; i <= cleats; i++ {
		t := float64(i) / float64(cleats)
		zPos := zRear + runLen*t
		mdrlAddBox(rubber, mdrlVec3{centerX, yBottom + beltThick*0.18, zPos}, mdrlVec3{trackW * 1.04, beltThick * 0.45, runLen * 0.045})
		mdrlAddBox(rubber, mdrlVec3{centerX, yBottom + trackH - beltThick*0.18, zPos}, mdrlVec3{trackW * 1.04, beltThick * 0.45, runLen * 0.045})
	}

	// Armored side skirt / track frame beam.
	mdrlAddBox(paint, mdrlVec3{centerX, wheelY + wheelR*0.18, zMid}, mdrlVec3{trackW * 0.94, trackH * 0.34, runLen * 0.96})
}

// mdrlBuildTBM constructs a giant cylindrical tunnel-boring machine shield with rotating radial spoked
// disc-cutter head, hydraulic thrust rams, rear concrete segment erector gantry, and safety-yellow work lights.
func mdrlBuildTBM(cfg mdrlNormalizedOpts, rng *mdrlRNG, b mdrlBuckets) {
	R := cfg.radius
	L := cfg.length
	segs := cfg.segments
	spokes := cfg.flutes
	if spokes < 4 {
		spokes = 4
	}
	rotJitter := rng.Float64() * math.Pi * 2.0 / float64(spokes)

	// Shield center sits at y = R + cradleH so bottom slide skids rest flush on Y = 0.
	cradleH := R * 0.08
	cy := R + cradleH

	zFront := L * 0.50
	zShieldFront := L * 0.36
	zShieldRear := -L * 0.04
	zGantryRear := -L * 0.50

	// 1. Main cylindrical outer shield (painted safety yellow) with steel cutting rim.
	mdrlAddCylinderOriented(b.paint,
		mdrlVec3{0, cy, zShieldRear},
		mdrlVec3{0, cy, zShieldFront},
		R, R, segs, 0, false, true, true)
	// Front steel cutting hood ring.
	mdrlAddTorusOriented(b.steel, mdrlVec3{0, cy, zShieldFront}, mdrlVec3{0, 0, 1}, R*0.99, R*0.055, segs, 8)
	// Rear shield stiffening bands + brass rivet rings.
	for _, frac := range []float64{0.15, 0.52, 0.85} {
		zBand := zShieldRear + (zShieldFront-zShieldRear)*frac
		mdrlAddTorusOriented(b.steel, mdrlVec3{0, cy, zBand}, mdrlVec3{0, 0, 1}, R*1.015, R*0.032, segs, 6)
		mdrlAddRivetRing(b.brass, mdrlVec3{0, cy, zBand}, mdrlVec3{0, 0, 1}, R*1.02, R*0.022, R*0.025, 16, rotJitter)
	}

	// Grounded heavy rubber-shod steel support skids under shield & gantry.
	for _, sign := range []float64{-1, 1} {
		sx := sign * R * 0.56
		mdrlAddBox(b.rubber, mdrlVec3{sx, cradleH * 0.5, -L * 0.06}, mdrlVec3{R * 0.24, cradleH, L * 0.84})
		mdrlAddBox(b.steel, mdrlVec3{sx, cradleH + R*0.14, -L * 0.06}, mdrlVec3{R * 0.20, R * 0.28, L * 0.80})
	}

	// 2. Rotating radial spoked disc-cutter head at +Z face.
	mdrlAddCylinderOriented(b.steel,
		mdrlVec3{0, cy, zShieldFront},
		mdrlVec3{0, cy, zFront - R*0.14},
		R*0.96, R*0.94, segs, 0, false, true, true)
	// Outer gauge ring of cutterhead.
	mdrlAddTorusOriented(b.paint, mdrlVec3{0, cy, zFront - R*0.14}, mdrlVec3{0, 0, 1}, R*0.92, R*0.065, segs, 8)
	// Center pilot tricone nose auger.
	mdrlAddHelicalAuger(b.steel,
		mdrlVec3{0, cy, zFront - R*0.14},
		mdrlVec3{0, cy, zFront + R*0.20},
		R*0.24, R*0.02, cfg.flutes, cfg.bitTwist*0.5, 0.22, 14, segs, rotJitter)
	mdrlAddTorusOriented(b.brass, mdrlVec3{0, cy, zFront - R*0.12}, mdrlVec3{0, 0, 1}, R*0.26, R*0.035, 16, 6)

	// Radial cutterhead spokes with rows of rolling hardened-steel disc cutters.
	for s := 0; s < spokes; s++ {
		ang := rotJitter + 2.0*math.Pi*float64(s)/float64(spokes)
		dir := mdrlVec3{math.Cos(ang), math.Sin(ang), 0}
		perp := mdrlVec3{-math.Sin(ang), math.Cos(ang), 0}
		spokeCenter := mdrlAdd(mdrlVec3{0, cy, zFront - R*0.06}, mdrlScale(dir, R*0.56))
		mdrlAddBoxOriented(b.paint, spokeCenter, dir, perp, mdrlVec3{0, 0, 1}, R*0.74, R*0.16, R*0.16)

		// Rolling disc cutters along each spoke.
		for k := 1; k <= 4; k++ {
			rf := R * (0.28 + 0.16*float64(k))
			dcCenter := mdrlAdd(mdrlVec3{0, cy, zFront + R*0.03}, mdrlScale(dir, rf))
			// Disc cutter axis is radial (dir), so the disc rolls along the circular cut path.
			p0 := mdrlSub(dcCenter, mdrlScale(dir, R*0.035))
			p1 := mdrlAdd(dcCenter, mdrlScale(dir, R*0.035))
			mdrlAddCylinderOriented(b.steel, p0, p1, R*0.085, R*0.085, 12, 0, false, true, true)
			// Cutter housing saddle.
			mdrlAddBoxOriented(b.brass, mdrlSub(dcCenter, mdrlVec3{0, 0, R * 0.04}), dir, perp, mdrlVec3{0, 0, 1}, R*0.10, R*0.11, R*0.07)
		}
	}

	// 3. Hydraulic thrust rams pushing forward around the rear bulkhead.
	ramCount := 10
	ramLen := L * 0.20
	for i := 0; i < ramCount; i++ {
		ang := 2.0*math.Pi*float64(i)/float64(ramCount) + rotJitter*0.3
		rx := R * 0.78 * math.Cos(ang)
		ry := cy + R*0.78*math.Sin(ang)
		z0 := zShieldRear - ramLen
		zMid := zShieldRear - ramLen*0.35
		mdrlAddCylinderOriented(b.paint, mdrlVec3{rx, ry, z0}, mdrlVec3{rx, ry, zMid}, R*0.075, R*0.075, 10, 0, false, true, true)
		mdrlAddCylinderOriented(b.steel, mdrlVec3{rx, ry, zMid}, mdrlVec3{rx, ry, zShieldRear + R*0.05}, R*0.045, R*0.045, 10, 0, false, true, true)
		mdrlAddTorusOriented(b.brass, mdrlVec3{rx, ry, zMid}, mdrlVec3{0, 0, 1}, R*0.080, R*0.018, 10, 6)
	}

	// 4. Rear concrete segment erector gantry & muck conveyor.
	gantryLen := zShieldRear - zGantryRear
	gantryMidZ := 0.5 * (zShieldRear + zGantryRear)
	// Four longitudinal gantry truss beams.
	for _, sx := range []float64{-0.68, 0.68} {
		for _, sy := range []float64{-0.52, 0.62} {
			mdrlAddBox(b.paint, mdrlVec3{sx * R, cy + sy*R, gantryMidZ}, mdrlVec3{R * 0.11, R * 0.11, gantryLen})
		}
	}
	// Transverse gantry portal rings.
	for _, f := range []float64{0.18, 0.55, 0.92} {
		zp := zShieldRear - gantryLen*f
		mdrlAddTorusOriented(b.steel, mdrlVec3{0, cy, zp}, mdrlVec3{0, 0, 1}, R*0.86, R*0.045, segs, 6)
	}
	// Central rotary segment erector arm + vacuum pad.
	erectorZ := zShieldRear - gantryLen*0.30
	mdrlAddCylinderOriented(b.steel, mdrlVec3{0, cy, erectorZ - R*0.25}, mdrlVec3{0, cy, erectorZ + R*0.25}, R*0.26, R*0.26, 14, 0, false, true, true)
	mdrlAddBox(b.paint, mdrlVec3{0, cy + R*0.42, erectorZ}, mdrlVec3{R * 0.16, R * 0.58, R * 0.22})
	mdrlAddBox(b.rubber, mdrlVec3{0, cy + R*0.74, erectorZ}, mdrlVec3{R * 0.42, R * 0.08, R * 0.34})

	// Muck conveyor belt exiting the rear gantry.
	convY := cy - R*0.28
	mdrlAddBox(b.steel, mdrlVec3{0, convY - R*0.06, gantryMidZ}, mdrlVec3{R * 0.46, R * 0.07, gantryLen * 1.04})
	mdrlAddBox(b.rubber, mdrlVec3{0, convY, gantryMidZ}, mdrlVec3{R * 0.38, R * 0.05, gantryLen * 1.02})

	// Operator control cabin on the upper gantry deck.
	cabZ := zShieldRear - gantryLen*0.72
	mdrlAddBox(b.paint, mdrlVec3{R * 0.26, cy + R*0.32, cabZ}, mdrlVec3{R * 0.44, R * 0.42, R * 0.62})
	mdrlAddBox(b.light, mdrlVec3{R * 0.26, cy + R*0.38, cabZ + R*0.32}, mdrlVec3{R * 0.34, R * 0.18, R * 0.03})

	// 5. Safety-yellow work lights on upper shield brow and rear gantry.
	lightAngles := []float64{0.35 * math.Pi, 0.50 * math.Pi, 0.65 * math.Pi}
	for _, ang := range lightAngles {
		lx := R * 1.05 * math.Cos(ang)
		ly := cy + R*1.05*math.Sin(ang)
		mdrlAddLightPod(b.paint, b.light, mdrlVec3{lx, ly, zShieldFront - R*0.18}, mdrlVec3{0, 0.15, 1}, R*0.11, R*0.16, segs)
	}
	for _, sign := range []float64{-1, 1} {
		mdrlAddLightPod(b.paint, b.light, mdrlVec3{sign * R * 0.68, cy + R*0.66, zGantryRear}, mdrlVec3{0, 0, -1}, R*0.09, R*0.14, segs)
	}
}

// mdrlBuildMole constructs a retro/sci-fi tracked subterranean drill vehicle with massive helical conical
// nose auger, armored hull, twin caterpillar tracks, and amber floodlights.
func mdrlBuildMole(cfg mdrlNormalizedOpts, rng *mdrlRNG, b mdrlBuckets) {
	R := cfg.radius
	L := cfg.length
	H := cfg.height
	segs := cfg.segments
	phase := rng.Float64() * math.Pi * 2.0

	trackH := H * 0.34
	trackW := R * 0.44
	trackX := R * 0.96
	hullBottomY := trackH * 0.62
	hullCenterY := hullBottomY + R*0.72

	// 1. Twin caterpillar track assemblies grounded at Y = 0.
	zTrackRear := -L * 0.46
	zTrackFront := L * 0.10
	mdrlAddTrackAssembly(b.rubber, b.steel, b.paint, -trackX, 0, zTrackRear, zTrackFront, trackW, trackH, segs)
	mdrlAddTrackAssembly(b.rubber, b.steel, b.paint, trackX, 0, zTrackRear, zTrackFront, trackW, trackH, segs)

	// Cross-axles connecting left and right tracks to the chassis.
	for _, f := range []float64{0.18, 0.50, 0.82} {
		za := zTrackRear + (zTrackFront-zTrackRear)*f
		mdrlAddCylinderOriented(b.steel,
			mdrlVec3{-trackX, trackH * 0.46, za},
			mdrlVec3{trackX, trackH * 0.46, za},
			trackH*0.14, trackH*0.14, 10, 0, false, true, true)
	}

	// 2. Massive helical conical nose auger protruding along +Z.
	zAugerBase := L * 0.12
	zAugerTip := L * 0.54
	augerR := R * 0.90
	// Rotary drive gear collar at auger base.
	mdrlAddCylinderOriented(b.brass,
		mdrlVec3{0, hullCenterY, zAugerBase - L*0.04},
		mdrlVec3{0, hullCenterY, zAugerBase + L*0.02},
		augerR*1.04, augerR*0.98, segs, 0, false, true, true)
	mdrlAddRivetRing(b.steel, mdrlVec3{0, hullCenterY, zAugerBase - L*0.01}, mdrlVec3{0, 0, 1}, augerR*1.02, R*0.035, R*0.04, 14, phase)

	// Helical conical auger.
	mdrlAddHelicalAuger(b.steel,
		mdrlVec3{0, hullCenterY, zAugerBase},
		mdrlVec3{0, hullCenterY, zAugerTip},
		augerR, R*0.035, cfg.flutes, cfg.bitTwist, 0.28, 32, segs, phase)

	// 3. Armored cylindrical-chamfered subterranean hull.
	zHullRear := -L * 0.44
	mdrlAddCylinderOriented(b.paint,
		mdrlVec3{0, hullCenterY, zHullRear},
		mdrlVec3{0, hullCenterY, zAugerBase - L*0.03},
		R*0.86, R*0.94, segs, 0, false, true, true)
	// Armored hull side sponsons & glacis plates.
	mdrlAddBox(b.paint, mdrlVec3{0, hullCenterY - R*0.22, -L * 0.16}, mdrlVec3{R * 1.66, R * 0.62, L * 0.56})
	// Dorsal armored ridge + intake louvers.
	mdrlAddBox(b.paint, mdrlVec3{0, hullCenterY + R*0.72, -L * 0.18}, mdrlVec3{R * 0.88, R * 0.34, L * 0.44})
	for i := 0; i < 4; i++ {
		zv := -L*0.32 + float64(i)*L*0.08
		mdrlAddBox(b.steel, mdrlVec3{0, hullCenterY + R*0.90, zv}, mdrlVec3{R * 0.72, R * 0.05, L * 0.035})
	}
	// Armored hull reinforcement bands.
	for _, f := range []float64{0.25, 0.68} {
		zb := zHullRear + (zAugerBase-zHullRear)*f
		mdrlAddTorusOriented(b.brass, mdrlVec3{0, hullCenterY, zb}, mdrlVec3{0, 0, 1}, R*0.93, R*0.04, segs, 6)
	}

	// Top cupola hatch + periscope.
	cupolaY := hullCenterY + R*0.92
	mdrlAddCylinderOriented(b.steel,
		mdrlVec3{0, cupolaY, -L * 0.05},
		mdrlVec3{0, cupolaY + R*0.22, -L * 0.05},
		R*0.32, R*0.28, 12, 0, false, true, true)

	// Rear twin exhaust thrusters / vents.
	for _, sign := range []float64{-1, 1} {
		ex := sign * R * 0.44
		ey := hullCenterY + R*0.18
		mdrlAddCylinderOriented(b.steel,
			mdrlVec3{ex, ey, zHullRear - L*0.08},
			mdrlVec3{ex, ey, zHullRear + L*0.02},
			R*0.22, R*0.18, 12, 0, false, true, true)
		mdrlAddTorusOriented(b.brass, mdrlVec3{ex, ey, zHullRear - L*0.08}, mdrlVec3{0, 0, 1}, R*0.22, R*0.03, 12, 6)
	}

	// 4. Amber floodlights & armored cockpit viewport slit.
	for _, sign := range []float64{-1, 1} {
		mdrlAddLightPod(b.paint, b.light,
			mdrlVec3{sign * R * 0.72, hullCenterY + R*0.56, zAugerBase - L*0.05},
			mdrlVec3{0, 0.08, 1}, R*0.14, R*0.22, segs)
	}
	// Emissive cockpit visor strip on the dorsal brow.
	mdrlAddBox(b.light, mdrlVec3{0, hullCenterY + R*0.78, zAugerBase - L*0.10}, mdrlVec3{R * 0.62, R * 0.10, R * 0.06})
}

// mdrlBuildPress constructs a heavy cast-iron workshop floor-standing pillar drill press with slotted base plate,
// cylindrical column, adjustable work table, belt-drive motor head, 3-spoke feed handles, and spiral drill bit.
func mdrlBuildPress(cfg mdrlNormalizedOpts, rng *mdrlRNG, b mdrlBuckets) {
	R := cfg.radius
	L := cfg.length
	H := cfg.height
	segs := cfg.segments
	phase := rng.Float64() * math.Pi * 2.0

	// 1. Slotted cast-iron base plate with rubber leveling feet grounded at Y = 0.
	footH := H * 0.015
	baseH := H * 0.048
	baseW := R * 1.90
	baseL := L * 0.92
	for _, sx := range []float64{-0.40, 0.40} {
		for _, sz := range []float64{-0.40, 0.40} {
			mdrlAddCylinderOriented(b.rubber,
				mdrlVec3{sx * baseW, 0, sz * baseL},
				mdrlVec3{sx * baseW, footH, sz * baseL},
				R*0.12, R*0.14, 10, 0, false, true, true)
		}
	}
	mdrlAddBox(b.paint, mdrlVec3{0, footH + baseH*0.5, 0}, mdrlVec3{baseW, baseH, baseL})
	// Raised T-slot guide rails on base top.
	for _, sign := range []float64{-1, 1} {
		mdrlAddBox(b.steel, mdrlVec3{sign * baseW * 0.24, footH + baseH + H*0.004, baseL * 0.14}, mdrlVec3{baseW * 0.08, H * 0.008, baseL * 0.56})
	}

	// 2. Cylindrical steel column rising from rear of base plate.
	colZ := -baseL * 0.28
	colR := R * 0.24
	colTopY := H * 0.84
	// Bolted cast-iron column flange.
	mdrlAddCylinderOriented(b.paint,
		mdrlVec3{0, footH + baseH, colZ},
		mdrlVec3{0, footH + baseH + H*0.045, colZ},
		colR*1.95, colR*1.55, segs, 0, false, true, true)
	mdrlAddRivetRing(b.brass, mdrlVec3{0, footH + baseH + H*0.02, colZ}, mdrlVec3{0, 1, 0}, colR*1.72, colR*0.16, colR*0.14, 6, phase)
	// Polished vertical steel column.
	mdrlAddCylinderOriented(b.steel,
		mdrlVec3{0, footH + baseH + H*0.04, colZ},
		mdrlVec3{0, colTopY, colZ},
		colR, colR, segs, 0, false, true, true)
	// Vertical elevation rack strip on column front.
	mdrlAddBox(b.brass, mdrlVec3{0, H * 0.46, colZ + colR*0.95}, mdrlVec3{colR * 0.30, H * 0.54, colR * 0.25})

	// 3. Adjustable work table clamped around the column at mid-height.
	tableY := H * 0.48
	spindleZ := baseL * 0.16
	// Column clamp collar.
	mdrlAddCylinderOriented(b.paint,
		mdrlVec3{0, tableY - H*0.06, colZ},
		mdrlVec3{0, tableY + H*0.02, colZ},
		colR*1.55, colR*1.55, segs, 0, false, true, true)
	// Cantilever support arm.
	mdrlAddBox(b.paint, mdrlVec3{0, tableY - H*0.025, 0.5 * (colZ + spindleZ)}, mdrlVec3{colR * 1.4, H * 0.04, spindleZ - colZ})
	// Circular/square slotted work table deck.
	mdrlAddCylinderOriented(b.paint,
		mdrlVec3{0, tableY - H*0.015, spindleZ},
		mdrlVec3{0, tableY + H*0.015, spindleZ},
		R*0.76, R*0.76, segs, 0, false, true, true)
	mdrlAddTorusOriented(b.steel, mdrlVec3{0, tableY + H*0.015, spindleZ}, mdrlVec3{0, 1, 0}, R*0.74, R*0.03, segs, 6)
	// Brass elevation crank handle on left side of table collar.
	mdrlAddCylinderOriented(b.brass,
		mdrlVec3{-colR * 1.5, tableY - H*0.02, colZ},
		mdrlVec3{-colR * 3.1, tableY - H*0.02, colZ},
		colR*0.18, colR*0.18, 8, 0, false, true, true)
	mdrlAddCylinderOriented(b.rubber,
		mdrlVec3{-colR * 3.1, tableY - H*0.02, colZ},
		mdrlVec3{-colR * 3.1, tableY - H*0.08, colZ + colR*0.9},
		colR*0.22, colR*0.22, 8, 0, false, true, true)

	// 4. Belt-drive motor head at top of column.
	headBaseY := H * 0.80
	headTopY := H * 1.00
	headH := headTopY - headBaseY
	headMidY := 0.5 * (headBaseY + headTopY)
	headMidZ := 0.5 * (colZ + spindleZ)
	headLen := (spindleZ - colZ) + R*0.95
	headW := R * 1.15

	// Main cast-iron head body & top pulley cover.
	mdrlAddBox(b.paint, mdrlVec3{0, headMidY, headMidZ}, mdrlVec3{headW, headH * 0.82, headLen})
	// Rounded front and rear pulley domes.
	mdrlAddCylinderOriented(b.paint,
		mdrlVec3{0, headBaseY + headH*0.10, spindleZ},
		mdrlVec3{0, headTopY, spindleZ},
		headW*0.50, headW*0.48, segs, 0, false, true, true)
	mdrlAddCylinderOriented(b.paint,
		mdrlVec3{0, headBaseY + headH*0.10, colZ - R*0.18},
		mdrlVec3{0, headTopY, colZ - R*0.18},
		headW*0.52, headW*0.50, segs, 0, false, true, true)
	// Rubber belt cover trim band.
	mdrlAddBox(b.rubber, mdrlVec3{0, headTopY - headH*0.48, headMidZ}, mdrlVec3{headW * 1.03, headH * 0.07, headLen * 0.96})

	// Rear vertical electric drive motor with cooling fins.
	motorZ := colZ - R*0.72
	mdrlAddCylinderOriented(b.paint,
		mdrlVec3{0, headBaseY - H*0.08, motorZ},
		mdrlVec3{0, headBaseY + headH*0.72, motorZ},
		R*0.42, R*0.42, segs, 0, false, true, true)
	for i := 0; i < 4; i++ {
		fy := headBaseY - H*0.03 + float64(i)*H*0.045
		mdrlAddTorusOriented(b.steel, mdrlVec3{0, fy, motorZ}, mdrlVec3{0, 1, 0}, R*0.43, R*0.025, segs, 6)
	}

	// Front brass speed-chart bezel & glowing power indicator light.
	frontFaceZ := spindleZ + headW*0.50
	mdrlAddBox(b.brass, mdrlVec3{0, headMidY + headH*0.08, frontFaceZ + R*0.02}, mdrlVec3{headW * 0.56, headH * 0.34, R * 0.04})
	mdrlAddLightPod(b.rubber, b.light, mdrlVec3{-headW * 0.24, headMidY - headH*0.24, frontFaceZ + R*0.03}, mdrlVec3{0, 0, 1}, R*0.065, R*0.06, 12)

	// 5. 3-spoke feed handles on right side of head (+X).
	hubCenter := mdrlVec3{headW * 0.54, headMidY - headH*0.15, spindleZ - R*0.08}
	mdrlAddCylinderOriented(b.steel,
		mdrlVec3{headW * 0.46, hubCenter.y, hubCenter.z},
		mdrlVec3{headW * 0.66, hubCenter.y, hubCenter.z},
		R*0.16, R*0.14, 12, 0, false, true, true)
	for i := 0; i < 3; i++ {
		ang := phase + 2.0*math.Pi*float64(i)/3.0
		dir := mdrlVec3{0.18, math.Sin(ang), math.Cos(ang)}
		dir = mdrlUnit(dir)
		p0 := mdrlVec3{headW * 0.62, hubCenter.y, hubCenter.z}
		p1 := mdrlAdd(p0, mdrlScale(dir, R*0.92))
		mdrlAddCylinderOriented(b.steel, p0, p1, R*0.036, R*0.032, 8, 0, false, true, true)
		// Rubber ball grip at handle tip.
		mdrlAddCylinderOriented(b.rubber,
			mdrlSub(p1, mdrlScale(dir, R*0.06)),
			mdrlAdd(p1, mdrlScale(dir, R*0.14)),
			R*0.085, R*0.055, 10, 0, false, true, true)
	}

	// 6. Quill, chuck, and spiral steel drill bit descending toward the work table.
	quillTopY := headBaseY + headH*0.12
	chuckTopY := headBaseY - H*0.06
	chuckBotY := chuckTopY - H*0.075
	bitTipY := math.Max(tableY+H*0.04, chuckBotY-H*0.18)

	mdrlAddCylinderOriented(b.steel, mdrlVec3{0, chuckTopY, spindleZ}, mdrlVec3{0, quillTopY, spindleZ}, R*0.18, R*0.18, segs, 0, false, true, true)
	mdrlAddCylinderOriented(b.steel, mdrlVec3{0, chuckBotY, spindleZ}, mdrlVec3{0, chuckTopY, spindleZ}, R*0.15, R*0.21, segs, 0, false, true, true)
	mdrlAddTorusOriented(b.brass, mdrlVec3{0, 0.5 * (chuckTopY + chuckBotY), spindleZ}, mdrlVec3{0, 1, 0}, R*0.19, R*0.028, segs, 6)

	// Helical steel twist drill bit pointing downward (-Y).
	mdrlAddHelicalAuger(b.steel,
		mdrlVec3{0, chuckBotY, spindleZ},
		mdrlVec3{0, bitTipY, spindleZ},
		R*0.072, R*0.012, cfg.flutes, cfg.bitTwist, 0.30, 26, segs, phase)
}

// mdrlBuildHandheld constructs an ergonomic modern cordless power drill tool prop with battery pack base,
// trigger grip, keyless chuck, LED work light, and helical steel twist bit.
func mdrlBuildHandheld(cfg mdrlNormalizedOpts, rng *mdrlRNG, b mdrlBuckets) {
	R := cfg.radius
	L := cfg.length
	H := cfg.height
	segs := cfg.segments
	phase := rng.Float64() * math.Pi * 2.0

	// 1. Flat battery pack base grounded at Y = 0.
	batH := H * 0.24
	batW := R * 2.35
	batL := L * 0.44
	batZ := -L * 0.14
	mdrlAddBox(b.rubber, mdrlVec3{0, batH * 0.22, batZ}, mdrlVec3{batW * 1.03, batH * 0.44, batL * 1.03})
	mdrlAddBox(b.paint, mdrlVec3{0, batH * 0.72, batZ}, mdrlVec3{batW, batH * 0.56, batL})
	// Brass charge contacts on rear of battery pack.
	mdrlAddBox(b.brass, mdrlVec3{0, batH * 0.72, batZ - batL*0.51}, mdrlVec3{batW * 0.44, batH * 0.18, R * 0.12})
	// LED battery charge indicator bar on side.
	mdrlAddBox(b.light, mdrlVec3{batW * 0.51, batH * 0.72, batZ + batL*0.12}, mdrlVec3{R * 0.08, batH * 0.14, batL * 0.26})

	// 2. Ergonomic angled pistol grip rising from battery pack to motor barrel.
	barrelY := H - R*1.05
	gripStart := mdrlVec3{0, batH * 0.92, batZ - batL*0.08}
	gripEnd := mdrlVec3{0, barrelY - R*0.45, batZ + batL*0.16}
	gripAxis := mdrlSub(gripEnd, gripStart)
	gripLen := mdrlLen(gripAxis)
	gW := mdrlUnit(gripAxis)
	gU := mdrlVec3{1, 0, 0}
	gV := mdrlUnit(mdrlCross(gW, gU))
	gripMid := mdrlScale(mdrlAdd(gripStart, gripEnd), 0.5)

	mdrlAddBoxOriented(b.paint, gripMid, gU, gV, gW, R*1.12, R*1.58, gripLen)
	// Rubber overmold ergonomic palm grip wrap.
	mdrlAddBoxOriented(b.rubber, mdrlSub(gripMid, mdrlScale(gV, R*0.18)), gU, gV, gW, R*1.18, R*1.32, gripLen*0.76)

	// Index-finger trigger & forward/reverse selector.
	trigPos := mdrlVec3{0, barrelY - R*1.48, gripEnd.z + R*0.95}
	mdrlAddBox(b.rubber, trigPos, mdrlVec3{R * 0.56, R * 0.92, R * 0.65})
	mdrlAddCylinderOriented(b.brass,
		mdrlVec3{-R * 0.85, barrelY - R*0.95, gripEnd.z + R*0.25},
		mdrlVec3{R * 0.85, barrelY - R*0.95, gripEnd.z + R*0.25},
		R*0.16, R*0.16, 8, 0, false, true, true)

	// Bright LED work light pod mounted above the battery pack angled toward bit tip.
	mdrlAddLightPod(b.rubber, b.light,
		mdrlVec3{0, batH + R*0.32, batZ + batL*0.44},
		mdrlVec3{0, 0.35, 1}, R*0.28, R*0.34, 12)

	// 3. Horizontal motor barrel along +Z.
	zRear := -L * 0.36
	zMotorFront := L * 0.04
	mdrlAddCylinderOriented(b.paint,
		mdrlVec3{0, barrelY, zRear},
		mdrlVec3{0, barrelY, zMotorFront},
		R*0.98, R*1.04, segs, 0, false, true, true)
	// Rubber rear bumper cap.
	mdrlAddCylinderOriented(b.rubber,
		mdrlVec3{0, barrelY, zRear - R*0.45},
		mdrlVec3{0, barrelY, zRear},
		R*0.78, R*0.98, segs, 0, false, true, true)
	// Steel cooling vent ribs on barrel sides.
	for _, sign := range []float64{-1, 1} {
		for i := 0; i < 3; i++ {
			vz := zRear + R*0.55 + float64(i)*R*0.48
			mdrlAddBox(b.steel, mdrlVec3{sign * R * 0.98, barrelY, vz}, mdrlVec3{R * 0.10, R * 0.72, R * 0.16})
		}
	}

	// Torque clutch selector ring + brass indicator band.
	zClutchEnd := zMotorFront + L*0.09
	mdrlAddCylinderOriented(b.rubber,
		mdrlVec3{0, barrelY, zMotorFront},
		mdrlVec3{0, barrelY, zClutchEnd},
		R*0.94, R*0.86, segs, 0, false, true, true)
	mdrlAddTorusOriented(b.brass, mdrlVec3{0, barrelY, zMotorFront + L*0.02}, mdrlVec3{0, 0, 1}, R*0.95, R*0.07, segs, 6)

	// 4. Keyless 3-jaw chuck.
	zChuckEnd := zClutchEnd + L*0.14
	mdrlAddCylinderOriented(b.rubber,
		mdrlVec3{0, barrelY, zClutchEnd},
		mdrlVec3{0, barrelY, zChuckEnd - L*0.04},
		R*0.74, R*0.68, segs, 0, false, true, true)
	mdrlAddCylinderOriented(b.steel,
		mdrlVec3{0, barrelY, zChuckEnd - L*0.04},
		mdrlVec3{0, barrelY, zChuckEnd},
		R*0.66, R*0.44, segs, 0, false, true, true)

	// 5. Helical steel twist drill bit extending forward along +Z.
	zBitTip := L * 0.64
	mdrlAddHelicalAuger(b.steel,
		mdrlVec3{0, barrelY, zChuckEnd},
		mdrlVec3{0, barrelY, zBitTip},
		R*0.24, R*0.035, cfg.flutes, cfg.bitTwist, 0.30, 28, segs, phase)
}

// mdrlBuildSteampunk constructs an ornate riveted brass-and-copper mechanical boring engine with
// helical auger cone, pressure gauges, spoked iron wheels, and glowing furnace core.
func mdrlBuildSteampunk(cfg mdrlNormalizedOpts, rng *mdrlRNG, b mdrlBuckets) {
	R := cfg.radius
	L := cfg.length
	H := cfg.height
	segs := cfg.segments
	phase := rng.Float64() * math.Pi * 2.0

	wheelR := H * 0.22
	chassisY := wheelR
	boilerY := chassisY + R*0.95

	// 1. Heavy cast-iron chassis frame & 4 spoked rubber-shod iron wheels grounded at Y = 0.
	zChassisRear := -L * 0.44
	zChassisFront := L * 0.08
	chassisMidZ := 0.5 * (zChassisRear + zChassisFront)
	chassisLen := zChassisFront - zChassisRear

	mdrlAddBox(b.paint, mdrlVec3{0, chassisY + R*0.10, chassisMidZ}, mdrlVec3{R * 1.48, R * 0.22, chassisLen})
	for _, zW := range []float64{zChassisRear + chassisLen*0.22, zChassisFront - chassisLen*0.20} {
		// Axle.
		mdrlAddCylinderOriented(b.steel,
			mdrlVec3{-R * 0.96, wheelR, zW},
			mdrlVec3{R * 0.96, wheelR, zW},
			wheelR*0.16, wheelR*0.16, 10, 0, false, true, true)
		for _, sign := range []float64{-1, 1} {
			wx := sign * R * 0.88
			// Rubber tire + brass rim + iron hub + 6 spokes.
			mdrlAddTorusOriented(b.rubber, mdrlVec3{wx, wheelR, zW}, mdrlVec3{1, 0, 0}, wheelR*0.88, wheelR*0.12, segs, 8)
			mdrlAddTorusOriented(b.brass, mdrlVec3{wx, wheelR, zW}, mdrlVec3{1, 0, 0}, wheelR*0.76, wheelR*0.07, segs, 6)
			mdrlAddCylinderOriented(b.paint,
				mdrlVec3{wx - wheelR*0.18, wheelR, zW},
				mdrlVec3{wx + wheelR*0.18, wheelR, zW},
				wheelR*0.24, wheelR*0.24, 10, 0, false, true, true)
			for sp := 0; sp < 6; sp++ {
				a := phase + 2.0*math.Pi*float64(sp)/6.0
				p1 := mdrlVec3{wx, wheelR + wheelR*0.74*math.Sin(a), zW + wheelR*0.74*math.Cos(a)}
				mdrlAddCylinderOriented(b.steel, mdrlVec3{wx, wheelR, zW}, p1, wheelR*0.055, wheelR*0.05, 6, 0, false, false, true)
			}
		}
	}

	// 2. Riveted brass cylindrical steam boiler hull.
	zBoilerRear := -L * 0.42
	zBoilerFront := L * 0.08
	mdrlAddCylinderOriented(b.brass,
		mdrlVec3{0, boilerY, zBoilerRear},
		mdrlVec3{0, boilerY, zBoilerFront},
		R*0.82, R*0.84, segs, 0, false, true, true)
	// Oxidized iron boiler straps & brass rivet rings.
	for _, f := range []float64{0.12, 0.45, 0.78} {
		zb := zBoilerRear + (zBoilerFront-zBoilerRear)*f
		mdrlAddTorusOriented(b.paint, mdrlVec3{0, boilerY, zb}, mdrlVec3{0, 0, 1}, R*0.84, R*0.045, segs, 6)
		mdrlAddRivetRing(b.brass, mdrlVec3{0, boilerY, zb}, mdrlVec3{0, 0, 1}, R*0.86, R*0.028, R*0.032, 16, phase)
	}

	// Vertical brass smokestack chimney with flared crown.
	chimZ := zBoilerFront - (zBoilerFront-zBoilerRear)*0.22
	chimBaseY := boilerY + R*0.74
	chimTopY := boilerY + R*1.58
	mdrlAddCylinderOriented(b.paint,
		mdrlVec3{0, chimBaseY, chimZ},
		mdrlVec3{0, chimTopY - R*0.18, chimZ},
		R*0.20, R*0.17, 14, 0, false, true, true)
	mdrlAddCylinderOriented(b.brass,
		mdrlVec3{0, chimTopY - R*0.18, chimZ},
		mdrlVec3{0, chimTopY, chimZ},
		R*0.18, R*0.28, 14, 0, false, true, true)
	mdrlAddTorusOriented(b.brass, mdrlVec3{0, chimTopY, chimZ}, mdrlVec3{0, 1, 0}, R*0.28, R*0.04, 14, 6)

	// Brass steam dome behind chimney.
	domeZ := zBoilerRear + (zBoilerFront-zBoilerRear)*0.36
	mdrlAddCylinderOriented(b.brass,
		mdrlVec3{0, boilerY + R*0.74, domeZ},
		mdrlVec3{0, boilerY + R*1.12, domeZ},
		R*0.26, R*0.22, 14, 0, false, true, true)
	mdrlAddTorusOriented(b.brass, mdrlVec3{0, boilerY + R*1.12, domeZ}, mdrlVec3{0, 1, 0}, R*0.18, R*0.06, 14, 6)

	// 3. Helical auger cone + ornate brass flywheel gear collar at +Z.
	zAugerBase := zBoilerFront + L*0.04
	zAugerTip := L * 0.56
	// Brass gear flywheel collar.
	mdrlAddCylinderOriented(b.brass,
		mdrlVec3{0, boilerY, zBoilerFront},
		mdrlVec3{0, boilerY, zAugerBase},
		R*0.92, R*0.88, segs, 0, false, true, true)
	mdrlAddRivetRing(b.steel, mdrlVec3{0, boilerY, 0.5 * (zBoilerFront + zAugerBase)}, mdrlVec3{0, 0, 1}, R*0.90, R*0.055, R*0.065, 16, phase)

	// Helical hardened-steel auger cone.
	mdrlAddHelicalAuger(b.steel,
		mdrlVec3{0, boilerY, zAugerBase},
		mdrlVec3{0, boilerY, zAugerTip},
		R*0.80, R*0.03, cfg.flutes, cfg.bitTwist, 0.28, 32, segs, phase)

	// 4. Twin side pressure gauges + brass steam pipes.
	for _, sign := range []float64{-1, 1} {
		gz := zBoilerRear + (zBoilerFront-zBoilerRear)*0.62
		mdrlAddGauge(b.brass, b.light, b.steel,
			mdrlVec3{sign * R * 0.88, boilerY + R*0.26, gz},
			mdrlVec3{sign, 0.22, 0}, R*0.22, phase+sign*0.7)
		// Horizontal copper/brass steam conduit pipe along boiler flank.
		mdrlAddCylinderOriented(b.brass,
			mdrlVec3{sign * R * 0.88, boilerY - R*0.12, zBoilerRear + R*0.25},
			mdrlVec3{sign * R * 0.88, boilerY - R*0.12, zBoilerFront - R*0.10},
			R*0.085, R*0.085, 10, 0, false, true, true)
	}

	// 5. Glowing furnace core visible through iron firebox grate bars at rear of boiler.
	coreR := R * 0.54
	mdrlAddCylinderOriented(b.light,
		mdrlVec3{0, boilerY - R*0.08, zBoilerRear - R*0.08},
		mdrlVec3{0, boilerY - R*0.08, zBoilerRear + R*0.04},
		coreR, coreR, 16, 0, false, true, true)
	// Iron firebox bezel ring + grate bars over glowing furnace core.
	mdrlAddTorusOriented(b.paint, mdrlVec3{0, boilerY - R*0.08, zBoilerRear - R*0.08}, mdrlVec3{0, 0, 1}, coreR*1.04, R*0.06, 16, 6)
	for i := -2; i <= 2; i++ {
		gx := float64(i) * coreR * 0.34
		barH := 2.0 * math.Sqrt(math.Max(0.01, coreR*coreR-gx*gx))
		mdrlAddBox(b.steel, mdrlVec3{gx, boilerY - R*0.08, zBoilerRear - R*0.11}, mdrlVec3{R * 0.045, barH, R * 0.04})
	}
}

func mdrlNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mdrlRNG struct {
	state uint64
}

func mdrlNewRNG(seed int64) *mdrlRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mdrlRNG{state: s}
}

func (r *mdrlRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdrlRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mdrlCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mdrlCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mdrlCleanZero(v[0]), mdrlCleanZero(v[1]), mdrlCleanZero(v[2])}
}

func mdrlIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mdrlParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mdrlSRGBToLinear(float64(r) / 255.0),
		mdrlSRGBToLinear(float64(g) / 255.0),
		mdrlSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mdrlSRGBToLinear(c float64) float64 {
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

func mdrlWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-meshdrill-*.tmp")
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
