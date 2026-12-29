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
	mftrDefaultPreset       = "ladder"
	mftrDefaultLadderAngle  = 22.0
	mftrDefaultLadderExtend = 0.35
	mftrDefaultLadderYaw    = 0.0
	mftrDefaultSegments     = 20
	mftrDefaultSeed         = int64(1)

	mftrMinSegments     = 8
	mftrMaxSegments     = 48
	mftrMinLadderAngle  = 0.0
	mftrMaxLadderAngle  = 80.0
	mftrMinLadderExtend = 0.0
	mftrMaxLadderExtend = 1.0
	mftrMinLadderYaw    = -180.0
	mftrMaxLadderYaw    = 180.0

	mftrDefaultChromeColor = "#d4dbe0"
	mftrDefaultTireColor   = "#1c1e22"
	mftrDefaultGlassColor  = "#1a2b3c"
	mftrDefaultWoodColor   = "#8f5b2c"
)

// MeshFiretruckOptions configures BuildMeshFiretruck and WriteMeshFiretruckGLB.
type MeshFiretruckOptions struct {
	Preset       string
	Length       float64
	Width        float64
	Height       float64
	LadderAngle  float64
	LadderExtend float64
	LadderYaw    float64
	Segments     int
	Seed         int64
	PaintColor   string
	StripeColor  string
	ChromeColor  string
	TireColor    string
	LightColor   string
}

// DefaultMeshFiretruckOptions returns the default procedural fire truck generator options.
func DefaultMeshFiretruckOptions() MeshFiretruckOptions {
	return MeshFiretruckOptions{
		Preset:       mftrDefaultPreset,
		Length:       0,
		Width:        0,
		Height:       0,
		LadderAngle:  mftrDefaultLadderAngle,
		LadderExtend: mftrDefaultLadderExtend,
		LadderYaw:    mftrDefaultLadderYaw,
		Segments:     mftrDefaultSegments,
		Seed:         mftrDefaultSeed,
	}
}

// MeshFiretruckPresets returns the supported fire truck presets in canonical order.
func MeshFiretruckPresets() []string {
	return []string{"ladder", "pumper", "airport", "brush", "vintage"}
}

// MeshFiretruckReport summarizes a BuildMeshFiretruck or WriteMeshFiretruckGLB run.
type MeshFiretruckReport struct {
	Output       string     `json:"output,omitempty"`
	Preset       string     `json:"preset"`
	Length       float64    `json:"length"`
	Width        float64    `json:"width"`
	Height       float64    `json:"height"`
	LadderAngle  float64    `json:"ladderAngle"`
	LadderExtend float64    `json:"ladderExtend"`
	LadderYaw    float64    `json:"ladderYaw"`
	Segments     int        `json:"segments"`
	Seed         int64      `json:"seed"`
	Vertices     int        `json:"vertices"`
	Triangles    int        `json:"triangles"`
	Submeshes    int        `json:"submeshes"`
	Bytes        int        `json:"bytes,omitempty"`
	BoundsMin    [3]float64 `json:"boundsMin"`
	BoundsMax    [3]float64 `json:"boundsMax"`
}

type mftrPresetSpec struct {
	length      float64
	width       float64
	height      float64
	paintHex    string
	stripeHex   string
	chromeHex   string
	tireHex     string
	lightHex    string
	accentHex   string
	paintRough  float32
	paintMetal  float32
	stripeRough float32
	stripeMetal float32
}

func mftrPresetDefaults(preset string) (mftrPresetSpec, bool) {
	switch preset {
	case "ladder":
		return mftrPresetSpec{
			length:      11.2,
			width:       2.55,
			height:      3.35,
			paintHex:    "#c81d18",
			stripeHex:   "#f2f4f7",
			chromeHex:   mftrDefaultChromeColor,
			tireHex:     mftrDefaultTireColor,
			lightHex:    "#ff1e1e",
			accentHex:   "#f5f9ff",
			paintRough:  0.22,
			paintMetal:  0.14,
			stripeRough: 0.26,
			stripeMetal: 0.35,
		}, true
	case "pumper":
		return mftrPresetSpec{
			length:      8.6,
			width:       2.50,
			height:      3.10,
			paintHex:    "#c81d18",
			stripeHex:   "#f2c94c",
			chromeHex:   mftrDefaultChromeColor,
			tireHex:     mftrDefaultTireColor,
			lightHex:    "#ff1e1e",
			accentHex:   "#f5f9ff",
			paintRough:  0.22,
			paintMetal:  0.14,
			stripeRough: 0.28,
			stripeMetal: 0.42,
		}, true
	case "airport":
		return mftrPresetSpec{
			length:      11.5,
			width:       3.00,
			height:      3.60,
			paintHex:    "#b8d91e",
			stripeHex:   "#1f252c",
			chromeHex:   "#b8c2cc",
			tireHex:     "#191b1f",
			lightHex:    "#ff241c",
			accentHex:   "#2e8cff",
			paintRough:  0.24,
			paintMetal:  0.10,
			stripeRough: 0.42,
			stripeMetal: 0.20,
		}, true
	case "brush":
		return mftrPresetSpec{
			length:      6.6,
			width:       2.35,
			height:      2.60,
			paintHex:    "#c4221b",
			stripeHex:   "#f4d03f",
			chromeHex:   "#c6ced6",
			tireHex:     "#1a1c20",
			lightHex:    "#ff9412",
			accentHex:   "#ff2218",
			paintRough:  0.28,
			paintMetal:  0.12,
			stripeRough: 0.30,
			stripeMetal: 0.35,
		}, true
	case "vintage":
		return mftrPresetSpec{
			length:      7.4,
			width:       2.25,
			height:      2.45,
			paintHex:    "#9e1412",
			stripeHex:   "#d4a238",
			chromeHex:   "#dce2e6",
			tireHex:     "#202226",
			lightHex:    "#ff2818",
			accentHex:   "#fff1cc",
			paintRough:  0.25,
			paintMetal:  0.16,
			stripeRough: 0.24,
			stripeMetal: 0.82,
		}, true
	default:
		return mftrPresetSpec{}, false
	}
}

type mftrNormalizedOpts struct {
	preset       string
	spec         mftrPresetSpec
	length       float64
	width        float64
	height       float64
	ladderAngle  float64
	ladderExtend float64
	ladderYaw    float64
	segments     int
	seed         int64
	paintColor   [3]float64
	stripeColor  [3]float64
	chromeColor  [3]float64
	tireColor    [3]float64
	lightColor   [3]float64
	accentColor  [3]float64
	glassColor   [3]float64
	woodColor    [3]float64
}

func mftrNormalizeOptions(opts MeshFiretruckOptions) (mftrNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mftrDefaultPreset
	}
	spec, ok := mftrPresetDefaults(preset)
	if !ok {
		return mftrNormalizedOpts{}, fmt.Errorf("gen mesh firetruck: unsupported preset %q (want ladder, pumper, airport, brush, or vintage)", opts.Preset)
	}

	length := opts.Length
	if !mftrIsFinite(length) || length < 0 {
		return mftrNormalizedOpts{}, fmt.Errorf("gen mesh firetruck: length must be finite and >= 0, got %v", opts.Length)
	}
	if length == 0 {
		length = spec.length
	}

	width := opts.Width
	if !mftrIsFinite(width) || width < 0 {
		return mftrNormalizedOpts{}, fmt.Errorf("gen mesh firetruck: width must be finite and >= 0, got %v", opts.Width)
	}
	if width == 0 {
		width = spec.width
	}

	height := opts.Height
	if !mftrIsFinite(height) || height < 0 {
		return mftrNormalizedOpts{}, fmt.Errorf("gen mesh firetruck: height must be finite and >= 0, got %v", opts.Height)
	}
	if height == 0 {
		height = spec.height
	}

	if !mftrIsFinite(opts.LadderAngle) || opts.LadderAngle < mftrMinLadderAngle || opts.LadderAngle > mftrMaxLadderAngle {
		return mftrNormalizedOpts{}, fmt.Errorf("gen mesh firetruck: ladder-angle must be in [%g, %g], got %v", mftrMinLadderAngle, mftrMaxLadderAngle, opts.LadderAngle)
	}
	if !mftrIsFinite(opts.LadderExtend) || opts.LadderExtend < mftrMinLadderExtend || opts.LadderExtend > mftrMaxLadderExtend {
		return mftrNormalizedOpts{}, fmt.Errorf("gen mesh firetruck: ladder-extend must be in [%g, %g], got %v", mftrMinLadderExtend, mftrMaxLadderExtend, opts.LadderExtend)
	}
	if !mftrIsFinite(opts.LadderYaw) || opts.LadderYaw < mftrMinLadderYaw || opts.LadderYaw > mftrMaxLadderYaw {
		return mftrNormalizedOpts{}, fmt.Errorf("gen mesh firetruck: ladder-yaw must be in [%g, %g], got %v", mftrMinLadderYaw, mftrMaxLadderYaw, opts.LadderYaw)
	}

	segs := opts.Segments
	if segs == 0 {
		segs = mftrDefaultSegments
	}
	if segs < mftrMinSegments || segs > mftrMaxSegments {
		return mftrNormalizedOpts{}, fmt.Errorf("gen mesh firetruck: segments must be in [%d, %d], got %d", mftrMinSegments, mftrMaxSegments, segs)
	}

	parseColor := func(name, raw, fallback string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, err := mftrParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", name, err)
		}
		return c, nil
	}

	paintColor, err := parseColor("paint-color", opts.PaintColor, spec.paintHex)
	if err != nil {
		return mftrNormalizedOpts{}, err
	}
	stripeColor, err := parseColor("stripe-color", opts.StripeColor, spec.stripeHex)
	if err != nil {
		return mftrNormalizedOpts{}, err
	}
	chromeColor, err := parseColor("chrome-color", opts.ChromeColor, spec.chromeHex)
	if err != nil {
		return mftrNormalizedOpts{}, err
	}
	tireColor, err := parseColor("tire-color", opts.TireColor, spec.tireHex)
	if err != nil {
		return mftrNormalizedOpts{}, err
	}
	lightColor, err := parseColor("light-color", opts.LightColor, spec.lightHex)
	if err != nil {
		return mftrNormalizedOpts{}, err
	}
	accentColor, _ := mftrParseHexRGBLinear(spec.accentHex)
	glassColor, _ := mftrParseHexRGBLinear(mftrDefaultGlassColor)
	woodColor, _ := mftrParseHexRGBLinear(mftrDefaultWoodColor)

	return mftrNormalizedOpts{
		preset:       preset,
		spec:         spec,
		length:       length,
		width:        width,
		height:       height,
		ladderAngle:  opts.LadderAngle,
		ladderExtend: opts.LadderExtend,
		ladderYaw:    opts.LadderYaw,
		segments:     segs,
		seed:         opts.Seed,
		paintColor:   paintColor,
		stripeColor:  stripeColor,
		chromeColor:  chromeColor,
		tireColor:    tireColor,
		lightColor:   lightColor,
		accentColor:  accentColor,
		glassColor:   glassColor,
		woodColor:    woodColor,
	}, nil
}

type mftrParts struct {
	paint    *mftrSubmesh
	stripe   *mftrSubmesh
	chrome   *mftrSubmesh
	tire     *mftrSubmesh
	glass    *mftrSubmesh
	lightPri *mftrSubmesh
	lightAcc *mftrSubmesh
	wood     *mftrSubmesh
}

func mftrNewParts() *mftrParts {
	return &mftrParts{
		paint:    &mftrSubmesh{},
		stripe:   &mftrSubmesh{},
		chrome:   &mftrSubmesh{},
		tire:     &mftrSubmesh{},
		glass:    &mftrSubmesh{},
		lightPri: &mftrSubmesh{},
		lightAcc: &mftrSubmesh{},
		wood:     &mftrSubmesh{},
	}
}

func mftrGroundParts(p *mftrParts) {
	meshes := []*mftrSubmesh{p.paint, p.stripe, p.chrome, p.tire, p.glass, p.lightPri, p.lightAcc, p.wood}
	minY := math.Inf(1)
	for _, m := range meshes {
		for _, v := range m.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || minY == 0 {
		return
	}
	shift := float32(minY)
	for _, m := range meshes {
		for i := range m.positions {
			m.positions[i].Y -= shift
		}
	}
}

// BuildMeshFiretruck constructs a deterministic procedural emergency fire vehicle model.
func BuildMeshFiretruck(opts MeshFiretruckOptions) (*scenemodel.Built, MeshFiretruckReport, error) {
	cfg, err := mftrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshFiretruckReport{}, err
	}

	p := mftrNewParts()
	rng := mftrNewRNG(cfg.seed)

	switch cfg.preset {
	case "ladder":
		mftrBuildLadder(cfg, rng, p)
	case "pumper":
		mftrBuildPumper(cfg, rng, p)
	case "airport":
		mftrBuildAirport(cfg, rng, p)
	case "brush":
		mftrBuildBrush(cfg, rng, p)
	case "vintage":
		mftrBuildVintage(cfg, rng, p)
	}

	// Ground the vehicle so the lowest tire contact point sits cleanly at Y = 0.
	mftrGroundParts(p)

	type mftrMatSlot struct {
		mesh *mftrSubmesh
		mat  scenemodel.Material
	}

	slots := []mftrMatSlot{
		{
			mesh: p.paint,
			mat: scenemodel.Material{
				Name:      "firetruck_paint",
				BaseColor: math3d.Vec4{X: float32(cfg.paintColor[0]), Y: float32(cfg.paintColor[1]), Z: float32(cfg.paintColor[2]), W: 1},
				Roughness: cfg.spec.paintRough,
				Metallic:  cfg.spec.paintMetal,
			},
		},
		{
			mesh: p.stripe,
			mat: scenemodel.Material{
				Name:      "firetruck_stripe",
				BaseColor: math3d.Vec4{X: float32(cfg.stripeColor[0]), Y: float32(cfg.stripeColor[1]), Z: float32(cfg.stripeColor[2]), W: 1},
				Roughness: cfg.spec.stripeRough,
				Metallic:  cfg.spec.stripeMetal,
			},
		},
		{
			mesh: p.chrome,
			mat: scenemodel.Material{
				Name:      "firetruck_chrome",
				BaseColor: math3d.Vec4{X: float32(cfg.chromeColor[0]), Y: float32(cfg.chromeColor[1]), Z: float32(cfg.chromeColor[2]), W: 1},
				Roughness: 0.16,
				Metallic:  0.92,
			},
		},
		{
			mesh: p.tire,
			mat: scenemodel.Material{
				Name:      "firetruck_tire",
				BaseColor: math3d.Vec4{X: float32(cfg.tireColor[0]), Y: float32(cfg.tireColor[1]), Z: float32(cfg.tireColor[2]), W: 1},
				Roughness: 0.86,
				Metallic:  0.04,
			},
		},
		{
			mesh: p.glass,
			mat: scenemodel.Material{
				Name:      "firetruck_glass",
				BaseColor: math3d.Vec4{X: float32(cfg.glassColor[0]), Y: float32(cfg.glassColor[1]), Z: float32(cfg.glassColor[2]), W: 1},
				Roughness: 0.08,
				Metallic:  0.15,
			},
		},
		{
			mesh: p.lightPri,
			mat: scenemodel.Material{
				Name:      "firetruck_light_primary",
				BaseColor: math3d.Vec4{X: float32(cfg.lightColor[0]), Y: float32(cfg.lightColor[1]), Z: float32(cfg.lightColor[2]), W: 1},
				Roughness: 0.12,
				Metallic:  0.05,
				Emissive: math3d.Vec3{
					X: float32(cfg.lightColor[0] * 3.2),
					Y: float32(cfg.lightColor[1] * 3.2),
					Z: float32(cfg.lightColor[2] * 3.2),
				},
			},
		},
		{
			mesh: p.lightAcc,
			mat: scenemodel.Material{
				Name:      "firetruck_light_accent",
				BaseColor: math3d.Vec4{X: float32(cfg.accentColor[0]), Y: float32(cfg.accentColor[1]), Z: float32(cfg.accentColor[2]), W: 1},
				Roughness: 0.10,
				Metallic:  0.05,
				Emissive: math3d.Vec3{
					X: float32(cfg.accentColor[0] * 2.8),
					Y: float32(cfg.accentColor[1] * 2.8),
					Z: float32(cfg.accentColor[2] * 2.8),
				},
			},
		},
		{
			mesh: p.wood,
			mat: scenemodel.Material{
				Name:      "firetruck_wood",
				BaseColor: math3d.Vec4{X: float32(cfg.woodColor[0]), Y: float32(cfg.woodColor[1]), Z: float32(cfg.woodColor[2]), W: 1},
				Roughness: 0.58,
				Metallic:  0.02,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sl.mesh.positions, sl.mesh.normals, sl.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("firetruck")
	if err := root.AddChild(node); err != nil {
		return nil, MeshFiretruckReport{}, fmt.Errorf("gen mesh firetruck: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"firetruck": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "firetruck",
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

	rep := MeshFiretruckReport{
		Preset:       cfg.preset,
		Length:       cfg.length,
		Width:        cfg.width,
		Height:       cfg.height,
		LadderAngle:  cfg.ladderAngle,
		LadderExtend: cfg.ladderExtend,
		LadderYaw:    cfg.ladderYaw,
		Segments:     cfg.segments,
		Seed:         cfg.seed,
		Vertices:     totalVerts,
		Triangles:    totalTris,
		Submeshes:    len(parts),
		BoundsMin:    mftrCleanVec3(bMin),
		BoundsMax:    mftrCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshFiretruckGLB generates a procedural fire truck and writes it atomically as GLB to outPath.
func WriteMeshFiretruckGLB(outPath string, opts MeshFiretruckOptions) (MeshFiretruckReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshFiretruckReport{}, errors.New("gen mesh firetruck: output path is required")
	}

	built, rep, err := BuildMeshFiretruck(opts)
	if err != nil {
		return MeshFiretruckReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshFiretruckReport{}, fmt.Errorf("gen mesh firetruck: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshFiretruckReport{}, fmt.Errorf("gen mesh firetruck: mkdir: %w", err)
	}
	if err := mftrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshFiretruckReport{}, fmt.Errorf("gen mesh firetruck: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

// -----------------------------------------------------------------------------
// Geometry accumulator and primitives
// -----------------------------------------------------------------------------

type mftrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mftrSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mftrNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mftrSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mftrSubmesh) AddFlatQuad(a, b, c, d mftrVec3, uScale, vScale float64) {
	nx, ny, nz := mftrTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	va := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, 0, 0)
	vb := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, uScale, 0)
	vc := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, uScale, vScale)
	vd := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, 0, vScale)
	m.AddTri(va, vb, vc)
	m.AddTri(va, vc, vd)
}

type mftrVec3 struct {
	x, y, z float64
}

func mftrAdd(a, b mftrVec3) mftrVec3 { return mftrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mftrSub(a, b mftrVec3) mftrVec3 { return mftrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mftrScale(a mftrVec3, s float64) mftrVec3 { return mftrVec3{a.x * s, a.y * s, a.z * s} }

func mftrCross(a, b mftrVec3) mftrVec3 {
	return mftrVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mftrUnit(a mftrVec3) mftrVec3 {
	nx, ny, nz := mftrNormalize3(a.x, a.y, a.z)
	return mftrVec3{nx, ny, nz}
}

func mftrOrthoBasis(axis mftrVec3) (mftrVec3, mftrVec3, mftrVec3) {
	w := mftrUnit(axis)
	ref := mftrVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mftrVec3{1, 0, 0}
	}
	u := mftrUnit(mftrCross(ref, w))
	v := mftrUnit(mftrCross(w, u))
	return u, v, w
}

// mftrAddBox adds an axis-aligned box centered at (cx, cy, cz) with extents (sx, sy, sz).
func mftrAddBox(m *mftrSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	p000 := mftrVec3{cx - hx, cy - hy, cz - hz}
	p100 := mftrVec3{cx + hx, cy - hy, cz - hz}
	p110 := mftrVec3{cx + hx, cy + hy, cz - hz}
	p010 := mftrVec3{cx - hx, cy + hy, cz - hz}
	p001 := mftrVec3{cx - hx, cy - hy, cz + hz}
	p101 := mftrVec3{cx + hx, cy - hy, cz + hz}
	p111 := mftrVec3{cx + hx, cy + hy, cz + hz}
	p011 := mftrVec3{cx - hx, cy + hy, cz + hz}

	// +Z front
	m.AddFlatQuad(p001, p101, p111, p011, sx, sy)
	// -Z back
	m.AddFlatQuad(p100, p000, p010, p110, sx, sy)
	// +X right
	m.AddFlatQuad(p101, p100, p110, p111, sz, sy)
	// -X left
	m.AddFlatQuad(p000, p001, p011, p010, sz, sy)
	// +Y top
	m.AddFlatQuad(p011, p111, p110, p010, sx, sz)
	// -Y bottom
	m.AddFlatQuad(p000, p100, p101, p001, sx, sz)
}

// mftrAddOrientedBox adds a box centered at center aligned to orthonormal basis (xAxis, yAxis, zAxis).
func mftrAddOrientedBox(m *mftrSubmesh, center, xAxis, yAxis, zAxis mftrVec3, sx, sy, sz float64) {
	if sx <= 0 || sy <= 0 || sz <= 0 {
		return
	}
	ex := mftrScale(mftrUnit(xAxis), sx*0.5)
	ey := mftrScale(mftrUnit(yAxis), sy*0.5)
	ez := mftrScale(mftrUnit(zAxis), sz*0.5)

	pt := func(ix, iy, iz float64) mftrVec3 {
		return mftrAdd(center, mftrAdd(mftrScale(ex, ix), mftrAdd(mftrScale(ey, iy), mftrScale(ez, iz))))
	}
	p000 := pt(-1, -1, -1)
	p100 := pt(+1, -1, -1)
	p110 := pt(+1, +1, -1)
	p010 := pt(-1, +1, -1)
	p001 := pt(-1, -1, +1)
	p101 := pt(+1, -1, +1)
	p111 := pt(+1, +1, +1)
	p011 := pt(-1, +1, +1)

	m.AddFlatQuad(p001, p101, p111, p011, sx, sy)
	m.AddFlatQuad(p100, p000, p010, p110, sx, sy)
	m.AddFlatQuad(p101, p100, p110, p111, sz, sy)
	m.AddFlatQuad(p000, p001, p011, p010, sz, sy)
	m.AddFlatQuad(p011, p111, p110, p010, sx, sz)
	m.AddFlatQuad(p000, p100, p101, p001, sx, sz)
}

// mftrAddHexahedron adds a 6-sided convex volume defined by 8 corners:
// b0(-X,-Z), b1(+X,-Z), b2(+X,+Z), b3(-X,+Z) on bottom,
// t0(-X,-Z), t1(+X,-Z), t2(+X,+Z), t3(-X,+Z) on top.
func mftrAddHexahedron(m *mftrSubmesh, b0, b1, b2, b3, t0, t1, t2, t3 mftrVec3) {
	// +Z front
	m.AddFlatQuad(b3, b2, t2, t3, 1, 1)
	// -Z back
	m.AddFlatQuad(b1, b0, t0, t1, 1, 1)
	// +X right
	m.AddFlatQuad(b2, b1, t1, t2, 1, 1)
	// -X left
	m.AddFlatQuad(b0, b3, t3, t0, 1, 1)
	// +Y top
	m.AddFlatQuad(t3, t2, t1, t0, 1, 1)
	// -Y bottom
	m.AddFlatQuad(b0, b1, b2, b3, 1, 1)
}

// mftrAddCylinder adds an oriented frustum or cylinder along p0 -> p1 with outward normals and UVs.
func mftrAddCylinder(m *mftrSubmesh, p0, p1 mftrVec3, r0, r1 float64, sides int, rotOffset float64, capStart, capEnd bool) {
	axis := mftrSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mftrOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mftrVec3, rad, angle float64) mftrVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mftrAdd(base, mftrAdd(mftrScale(uAxis, rad*c), mftrScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mftrVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mftrAdd(mftrScale(uAxis, c), mftrScale(vAxis, s))
		return mftrUnit(mftrAdd(mftrScale(radDir, nr), mftrScale(wAxis, nw)))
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

		n0 := ringNorm(t0)
		n1 := ringNorm(t1)
		va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
		vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
		vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
		vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
		m.AddTri(va, vb, vc)
		m.AddTri(va, vc, vd)
	}

	if capStart && r0 > 1e-6 {
		nStart := mftrScale(wAxis, -1)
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

// mftrAddTorus adds a closed torus ring centered at center with normal along axis.
func mftrAddTorus(m *mftrSubmesh, center, axis mftrVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mftrOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mftrVec3, mftrVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mftrAdd(mftrScale(uAxis, ca), mftrScale(vAxis, sa))
		n := mftrUnit(mftrAdd(mftrScale(radDir, cb), mftrScale(wAxis, sb)))
		p := mftrAdd(center, mftrAdd(mftrScale(radDir, majorR+minorR*cb), mftrScale(wAxis, minorR*sb)))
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

// -----------------------------------------------------------------------------
// Shared fire truck component builders
// -----------------------------------------------------------------------------

// mftrAddWheel builds a grounded tire + chrome rim + hub + optional off-road tread lugs.
// The wheel center is at (cx, radius, cz) so the bottom rests at Y = 0.
func mftrAddWheel(tire, chrome *mftrSubmesh, cx, cz, radius, width float64, segs int, sideSign float64, dual, offroad bool, phase float64) {
	cy := radius
	addSingleTire := func(xCenter, w float64, outerHub bool) {
		x0 := xCenter - w*0.5
		x1 := xCenter + w*0.5
		bevel := w * 0.14
		// Beveled tire tread & sidewalls.
		mftrAddCylinder(tire, mftrVec3{x0, cy, cz}, mftrVec3{x0 + bevel, cy, cz}, radius*0.92, radius, segs, phase, true, false)
		mftrAddCylinder(tire, mftrVec3{x0 + bevel, cy, cz}, mftrVec3{x1 - bevel, cy, cz}, radius, radius, segs, phase, false, false)
		mftrAddCylinder(tire, mftrVec3{x1 - bevel, cy, cz}, mftrVec3{x1, cy, cz}, radius, radius*0.92, segs, phase, false, true)

		if offroad {
			lugCount := 14
			if segs < 14 {
				lugCount = 10
			}
			lugH := radius * 0.045
			lugW := w * 0.68
			lugT := 2.0 * math.Pi * radius / float64(lugCount) * 0.36
			for i := 0; i < lugCount; i++ {
				a := phase + 2.0*math.Pi*float64(i)/float64(lugCount)
				ca, sa := math.Cos(a), math.Sin(a)
				radial := mftrVec3{0, ca, sa}
				tang := mftrVec3{0, -sa, ca}
				center := mftrVec3{xCenter, cy + (radius-lugH*0.25)*ca, cz + (radius-lugH*0.25)*sa}
				// Ensure lugs do not dip below Y = 0.
				if center.y-lugH*0.5 < 0 {
					continue
				}
				mftrAddOrientedBox(tire, center, mftrVec3{1, 0, 0}, radial, tang, lugW, lugH, lugT)
			}
		}

		if outerHub {
			rimR := radius * 0.56
			outX := xCenter + sideSign*(w*0.5+0.006)
			inX := xCenter + sideSign*(w*0.36)
			mftrAddCylinder(chrome, mftrVec3{inX, cy, cz}, mftrVec3{outX, cy, cz}, rimR, rimR*0.95, segs, phase, true, true)
			hubOutX := outX + sideSign*0.045
			mftrAddCylinder(chrome, mftrVec3{outX, cy, cz}, mftrVec3{hubOutX, cy, cz}, rimR*0.42, rimR*0.34, 10, phase, false, true)
			// Lug nuts around rim.
			lugR := rimR * 0.68
			for i := 0; i < 6; i++ {
				a := phase + 2.0*math.Pi*float64(i)/6.0
				ny := cy + lugR*math.Cos(a)
				nz := cz + lugR*math.Sin(a)
				mftrAddCylinder(chrome,
					mftrVec3{outX, ny, nz},
					mftrVec3{outX + sideSign*0.022, ny, nz},
					radius*0.045, radius*0.040, 6, a, false, true)
			}
		}
	}

	if dual {
		gap := width * 0.14
		singleW := (width - gap) * 0.5
		innerX := cx - sideSign*(singleW*0.5+gap*0.5)
		outerX := cx + sideSign*(singleW*0.5+gap*0.5)
		addSingleTire(innerX, singleW, false)
		addSingleTire(outerX, singleW, true)
	} else {
		addSingleTire(cx, width, true)
	}
}

// mftrAddAxle places a left/right wheel pair connected by an axle shaft.
func mftrAddAxle(tire, chrome *mftrSubmesh, z, halfTrack, radius, tireW float64, segs int, dual, offroad bool, rng *mftrRNG) {
	phase := rng.Float64() * math.Pi * 2.0
	mftrAddWheel(tire, chrome, -halfTrack, z, radius, tireW, segs, -1, dual, offroad, phase)
	mftrAddWheel(tire, chrome, +halfTrack, z, radius, tireW, segs, +1, dual, offroad, phase+0.3)
	// Solid axle shaft & differential pumpkin.
	mftrAddCylinder(tire, mftrVec3{-halfTrack, radius, z}, mftrVec3{halfTrack, radius, z}, radius*0.14, radius*0.14, 10, 0, false, false)
	mftrAddCylinder(tire, mftrVec3{-0.18, radius, z}, mftrVec3{0.18, radius, z}, radius*0.24, radius*0.24, 10, 0, true, true)
}

// mftrAddLightbar builds an emergency roof lightbar with chrome frame and alternating glowing lenses.
func mftrAddLightbar(chrome, lightPri, lightAcc *mftrSubmesh, cx, baseY, cz, barW, barH, barD float64) {
	footH := barH * 0.35
	bodyY := baseY + footH + barH*0.5
	// Mounting stanchions.
	for _, s := range []float64{-1, 1} {
		mftrAddBox(chrome, cx+s*barW*0.36, baseY+footH*0.5, cz, barW*0.07, footH, barD*0.75)
	}
	// Chrome base plate & center speaker housing.
	mftrAddBox(chrome, cx, baseY+footH+barH*0.12, cz, barW, barH*0.24, barD)
	mftrAddBox(chrome, cx, bodyY, cz, barW*0.18, barH*0.92, barD*0.92)

	// 6 glowing lens pods (primary / accent alternating).
	pods := []struct {
		xFrac float64
		wFrac float64
		pri   bool
	}{
		{-0.39, 0.20, true},
		{-0.20, 0.16, false},
		{+0.20, 0.16, false},
		{+0.39, 0.20, true},
	}
	for _, pod := range pods {
		target := lightAcc
		if pod.pri {
			target = lightPri
		}
		mftrAddBox(target, cx+pod.xFrac*barW, bodyY+barH*0.06, cz, pod.wFrac*barW, barH*0.78, barD*0.94)
	}
}

// mftrAddRollupLocker adds a recessed aluminum roll-up equipment bay shutter on one flank of the truck.
func mftrAddRollupLocker(chrome *mftrSubmesh, sideSign, xFace, y0, y1, z0, z1 float64) {
	h := y1 - y0
	l := z1 - z0
	if h <= 0.05 || l <= 0.05 {
		return
	}
	cy := 0.5 * (y0 + y1)
	cz := 0.5 * (z0 + z1)
	// Outer chrome frame.
	mftrAddBox(chrome, xFace+sideSign*0.012, cy, cz, 0.024, h, l)
	// Horizontal shutter slats.
	slats := int(math.Max(4, math.Round(h/0.11)))
	slatH := (h * 0.90) / float64(slats)
	for i := 0; i < slats; i++ {
		sy := y0 + h*0.05 + (float64(i)+0.5)*slatH
		mftrAddBox(chrome, xFace+sideSign*0.026, sy, cz, 0.016, slatH*0.72, l*0.92)
	}
	// Bottom lift bar handle.
	mftrAddBox(chrome, xFace+sideSign*0.044, y0+h*0.10, cz, 0.020, 0.026, l*0.58)
}

// mftrAddFrontBumperAndGrille adds a heavy chrome bumper, radiator grille, headlights, and brow lights.
func mftrAddFrontBumperAndGrille(chrome, lightPri, lightAcc *mftrSubmesh, frontZ, yChassis, cabW, cabH float64) {
	// Extended chrome bumper.
	bumperZ := frontZ + 0.18
	bumperY := yChassis + 0.10
	mftrAddBox(chrome, 0, bumperY, bumperZ, cabW*1.02, 0.24, 0.36)
	// Tow hooks & front siren speaker.
	for _, s := range []float64{-1, 1} {
		mftrAddBox(chrome, s*cabW*0.32, bumperY-0.02, bumperZ+0.20, 0.07, 0.08, 0.12)
	}
	mftrAddBox(chrome, 0, bumperY+0.02, bumperZ+0.19, 0.22, 0.14, 0.06)

	// Chrome radiator grille with horizontal bars.
	grilleY := yChassis + cabH*0.26
	grilleH := cabH * 0.30
	grilleW := cabW * 0.52
	mftrAddBox(chrome, 0, grilleY, frontZ+0.02, grilleW, grilleH, 0.04)
	bars := 5
	for i := 0; i < bars; i++ {
		by := grilleY - grilleH*0.38 + float64(i)*(grilleH*0.76/float64(bars-1))
		mftrAddBox(chrome, 0, by, frontZ+0.045, grilleW*0.92, 0.026, 0.03)
	}

	// Quad headlights + red warning flashers flanking the grille.
	for _, s := range []float64{-1, 1} {
		hx := s * cabW * 0.38
		mftrAddBox(chrome, hx, grilleY-0.02, frontZ+0.025, 0.28, 0.22, 0.05)
		mftrAddBox(lightAcc, hx-s*0.06, grilleY-0.02, frontZ+0.055, 0.11, 0.12, 0.03)
		mftrAddBox(lightAcc, hx+s*0.06, grilleY-0.02, frontZ+0.055, 0.11, 0.12, 0.03)
		mftrAddBox(lightPri, hx, grilleY+0.16, frontZ+0.045, 0.18, 0.08, 0.03)
	}
}

// mftrAddRearTailLights adds rear red/white tail lights, warning strobes, and chrome rear step.
func mftrAddRearTailLights(chrome, lightPri, lightAcc *mftrSubmesh, rearZ, yChassis, bodyW, bodyH float64) {
	// Rear diamond-plate step bumper.
	mftrAddBox(chrome, 0, yChassis+0.06, rearZ-0.14, bodyW*0.96, 0.14, 0.28)
	for _, s := range []float64{-1, 1} {
		// Vertical tail light pods.
		lx := s * bodyW * 0.41
		mftrAddBox(chrome, lx, yChassis+0.42, rearZ-0.02, 0.16, 0.42, 0.04)
		mftrAddBox(lightPri, lx, yChassis+0.52, rearZ-0.045, 0.11, 0.14, 0.03)
		mftrAddBox(lightAcc, lx, yChassis+0.32, rearZ-0.045, 0.11, 0.10, 0.03)
		// Upper rear corner emergency beacons.
		mftrAddBox(lightPri, s*bodyW*0.42, yChassis+bodyH-0.18, rearZ-0.04, 0.18, 0.12, 0.04)
		// Vertical rear grab rails.
		mftrAddCylinder(chrome,
			mftrVec3{s * bodyW * 0.46, yChassis + 0.20, rearZ - 0.08},
			mftrVec3{s * bodyW * 0.46, yChassis + bodyH*0.72, rearZ - 0.08},
			0.020, 0.020, 8, 0, true, true)
	}
}

// mftrAddSideMirrors adds heavy-duty chrome West Coast side mirrors to a cab.
func mftrAddSideMirrors(chrome, glass *mftrSubmesh, cabW, mirrorY, mirrorZ float64) {
	for _, s := range []float64{-1, 1} {
		xIn := s * cabW * 0.50
		xOut := s * (cabW*0.50 + 0.16)
		mftrAddCylinder(chrome, mftrVec3{xIn, mirrorY + 0.20, mirrorZ}, mftrVec3{xOut, mirrorY + 0.18, mirrorZ}, 0.014, 0.014, 6, 0, true, true)
		mftrAddCylinder(chrome, mftrVec3{xIn, mirrorY - 0.18, mirrorZ}, mftrVec3{xOut, mirrorY - 0.16, mirrorZ}, 0.014, 0.014, 6, 0, true, true)
		mftrAddBox(chrome, xOut, mirrorY, mirrorZ, 0.05, 0.36, 0.14)
		mftrAddBox(glass, xOut, mirrorY, mirrorZ-0.068, 0.04, 0.30, 0.012)
	}
}

// mftrAddAerialLadderSection adds one 3D lattice steel ladder section along dir with side trusses & rungs.
func mftrAddAerialLadderSection(m *mftrSubmesh, origin, dir, right, up mftrVec3, length, width, railH float64, rungs int) {
	if length <= 0.1 || width <= 0.05 || rungs < 2 {
		return
	}
	railR := math.Max(0.022, width*0.045)
	halfW := width * 0.5
	mid := mftrAdd(origin, mftrScale(dir, length*0.5))

	// Lower main box-beam rails and upper truss handrails on both sides.
	for _, s := range []float64{-1, 1} {
		sideOff := mftrScale(right, s*halfW)
		loCenter := mftrAdd(mid, sideOff)
		hiCenter := mftrAdd(loCenter, mftrScale(up, railH))
		mftrAddOrientedBox(m, loCenter, right, up, dir, railR*2.0, railR*2.2, length)
		mftrAddOrientedBox(m, hiCenter, right, up, dir, railR*1.5, railR*1.5, length)

		// Vertical posts & diagonal Warren truss bracing.
		bays := rungs / 2
		if bays < 3 {
			bays = 3
		}
		for i := 0; i <= bays; i++ {
			t := float64(i) / float64(bays)
			pLo := mftrAdd(origin, mftrAdd(mftrScale(dir, t*length), sideOff))
			pHi := mftrAdd(pLo, mftrScale(up, railH))
			mftrAddCylinder(m, pLo, pHi, railR*0.65, railR*0.65, 6, 0, true, true)
			if i < bays {
				tNext := float64(i+1) / float64(bays)
				pLoNext := mftrAdd(origin, mftrAdd(mftrScale(dir, tNext*length), sideOff))
				pHiNext := mftrAdd(pLoNext, mftrScale(up, railH))
				if i%2 == 0 {
					mftrAddCylinder(m, pLo, pHiNext, railR*0.52, railR*0.52, 6, 0, true, true)
				} else {
					mftrAddCylinder(m, pHi, pLoNext, railR*0.52, railR*0.52, 6, 0, true, true)
				}
			}
		}
	}

	// Climbing rungs across the lower rails.
	for i := 0; i <= rungs; i++ {
		t := (float64(i) + 0.5) / float64(rungs+1)
		base := mftrAdd(origin, mftrScale(dir, t*length))
		pL := mftrAdd(base, mftrScale(right, -halfW))
		pR := mftrAdd(base, mftrScale(right, +halfW))
		mftrAddCylinder(m, pL, pR, railR*0.60, railR*0.60, 6, 0, false, false)
	}
}

// mftrAddFlatLadder adds a ground or wooden extension ladder along dir.
func mftrAddFlatLadder(m *mftrSubmesh, origin, dir, right, up mftrVec3, length, width, railThick float64, rungs int) {
	halfW := width * 0.5
	mid := mftrAdd(origin, mftrScale(dir, length*0.5))
	for _, s := range []float64{-1, 1} {
		c := mftrAdd(mid, mftrScale(right, s*halfW))
		mftrAddOrientedBox(m, c, right, up, dir, railThick, railThick*1.8, length)
	}
	for i := 0; i < rungs; i++ {
		t := (float64(i) + 0.5) / float64(rungs)
		base := mftrAdd(origin, mftrScale(dir, t*length))
		pL := mftrAdd(base, mftrScale(right, -halfW))
		pR := mftrAdd(base, mftrScale(right, +halfW))
		mftrAddCylinder(m, pL, pR, railThick*0.48, railThick*0.48, 6, 0, false, false)
	}
}

// mftrTurretBasis returns (dir, right, up) for an elevated/yawed ladder or monitor pointing forward (+Z) at yaw=0, angle=0.
func mftrTurretBasis(yawDeg, pitchDeg float64) (mftrVec3, mftrVec3, mftrVec3) {
	yaw := yawDeg * math.Pi / 180.0
	pitch := pitchDeg * math.Pi / 180.0
	sy, cy := math.Sin(yaw), math.Cos(yaw)
	sp, cp := math.Sin(pitch), math.Cos(pitch)

	dir := mftrUnit(mftrVec3{sy * cp, sp, cy * cp})
	right := mftrUnit(mftrVec3{cy, 0, -sy})
	up := mftrUnit(mftrCross(dir, right))
	return dir, right, up
}

// -----------------------------------------------------------------------------
// Preset 1: American Aerial-Ladder Hook-and-Ladder Fire Truck ("ladder")
// -----------------------------------------------------------------------------

func mftrBuildLadder(cfg mftrNormalizedOpts, rng *mftrRNG, p *mftrParts) {
	L, W, H := cfg.length, cfg.width, cfg.height
	segs := cfg.segments

	wheelR := math.Min(0.54, H*0.165)
	tireW := math.Min(0.32, W*0.13)
	dualW := tireW * 1.95
	halfTrackFront := W*0.5 - tireW*0.52
	halfTrackRear := W*0.5 - dualW*0.52
	yChassis := wheelR * 1.18

	// Undercarriage chassis rails.
	mftrAddBox(p.tire, -W*0.26, yChassis-0.10, -L*0.02, 0.14, 0.22, L*0.92)
	mftrAddBox(p.tire, +W*0.26, yChassis-0.10, -L*0.02, 0.14, 0.22, L*0.92)

	// 3 axles: front single + tandem dual rear.
	zFrontAxle := L * 0.34
	zRearAxle1 := -L * 0.20
	zRearAxle2 := -L * 0.34
	mftrAddAxle(p.tire, p.chrome, zFrontAxle, halfTrackFront, wheelR, tireW, segs, false, false, rng)
	mftrAddAxle(p.tire, p.chrome, zRearAxle1, halfTrackRear, wheelR, dualW, segs, true, false, rng)
	mftrAddAxle(p.tire, p.chrome, zRearAxle2, halfTrackRear, wheelR, dualW, segs, true, false, rng)

	// Flat-front crew cab (+Z).
	cabL := L * 0.27
	cabZ1 := L * 0.48
	cabZ0 := cabZ1 - cabL
	cabCZ := 0.5 * (cabZ0 + cabZ1)
	cabH := H - yChassis
	mftrAddBox(p.paint, 0, yChassis+cabH*0.5, cabCZ, W, cabH, cabL)
	// Slight roof crown & AC fairing.
	mftrAddBox(p.paint, 0, H+0.05, cabCZ-cabL*0.06, W*0.86, 0.10, cabL*0.74)

	// Reflective white safety stripe wrapping cab & lower equipment body.
	stripeY := yChassis + cabH*0.36
	mftrAddBox(p.stripe, 0, stripeY, cabCZ+0.01, W+0.022, 0.16, cabL*0.98)

	// Wrap-around tinted windshield & crew cab side windows.
	winY := yChassis + cabH*0.72
	winH := cabH * 0.34
	mftrAddBox(p.glass, 0, winY, cabZ1+0.008, W*0.86, winH, 0.03)
	mftrAddBox(p.paint, 0, winY, cabZ1+0.020, 0.07, winH*1.04, 0.03) // center windshield pillar
	for _, s := range []float64{-1, 1} {
		mftrAddBox(p.glass, s*(W*0.5+0.008), winY, cabZ1-cabL*0.26, 0.03, winH*0.92, cabL*0.34)
		mftrAddBox(p.glass, s*(W*0.5+0.008), winY, cabZ0+cabL*0.24, 0.03, winH*0.88, cabL*0.30)
		// Chrome door handles & cab steps.
		mftrAddBox(p.chrome, s*(W*0.5+0.020), yChassis+cabH*0.46, cabZ1-cabL*0.38, 0.025, 0.04, 0.18)
		mftrAddBox(p.chrome, s*(W*0.5+0.020), yChassis+cabH*0.46, cabZ0+cabL*0.18, 0.025, 0.04, 0.18)
		mftrAddBox(p.chrome, s*(W*0.48), yChassis-0.06, cabCZ, 0.14, 0.06, cabL*0.72)
	}

	mftrAddFrontBumperAndGrille(p.chrome, p.lightPri, p.lightAcc, cabZ1, yChassis, W, cabH)
	mftrAddSideMirrors(p.chrome, p.glass, W, winY-0.04, cabZ1-0.12)
	mftrAddLightbar(p.chrome, p.lightPri, p.lightAcc, 0, H+0.10, cabZ1-cabL*0.20, W*0.78, 0.16, 0.24)

	// Long rear equipment body with side roll-up locker doors.
	bodyZ1 := cabZ0 - 0.12
	bodyZ0 := -L * 0.49
	bodyL := bodyZ1 - bodyZ0
	bodyCZ := 0.5 * (bodyZ0 + bodyZ1)
	bodyH := cabH * 0.72
	mftrAddBox(p.paint, 0, yChassis+bodyH*0.5, bodyCZ, W*0.98, bodyH, bodyL)
	mftrAddBox(p.stripe, 0, stripeY, bodyCZ, W*0.98+0.022, 0.16, bodyL*0.98)
	// Top diamond-plate walkway deck.
	deckY := yChassis + bodyH
	mftrAddBox(p.chrome, 0, deckY+0.025, bodyCZ, W*0.94, 0.05, bodyL*0.98)

	// Side roll-up equipment bays (4 per side) avoiding rear tandem wheel wells.
	bayZones := [][2]float64{
		{bodyZ1 - bodyL*0.04, bodyZ1 - bodyL*0.26},
		{bodyZ1 - bodyL*0.29, bodyZ1 - bodyL*0.51},
		{bodyZ0 + bodyL*0.16, bodyZ0 + bodyL*0.03},
	}
	for _, s := range []float64{-1, 1} {
		for _, bz := range bayZones {
			mftrAddRollupLocker(p.chrome, s, s*W*0.49, yChassis+0.16, deckY-0.14, bz[1], bz[0])
		}
		// Upper compartment above rear tandem wheels.
		mftrAddRollupLocker(p.chrome, s, s*W*0.49, yChassis+bodyH*0.42, deckY-0.12, zRearAxle2-wheelR*0.6, zRearAxle1+wheelR*0.6)
		// Stabilizer outrigger jack housings.
		mftrAddBox(p.chrome, s*W*0.50, yChassis+0.12, zRearAxle1+wheelR*1.55, 0.16, 0.26, 0.34)
		mftrAddBox(p.tire, s*W*0.50, yChassis-0.06, zRearAxle1+wheelR*1.55, 0.18, 0.08, 0.30)
	}

	mftrAddRearTailLights(p.chrome, p.lightPri, p.lightAcc, bodyZ0, yChassis, W*0.98, bodyH)

	// Turntable pedestal mounted over the tandem rear axles.
	turntableZ := 0.5 * (zRearAxle1 + zRearAxle2)
	turntableR := W * 0.34
	turntableH := 0.38
	mftrAddCylinder(p.chrome,
		mftrVec3{0, deckY + 0.04, turntableZ},
		mftrVec3{0, deckY + 0.04 + turntableH, turntableZ},
		turntableR, turntableR*0.92, segs, 0, true, true)
	mftrAddCylinder(p.paint,
		mftrVec3{0, deckY + 0.04 + turntableH*0.25, turntableZ},
		mftrVec3{0, deckY + 0.04 + turntableH*0.78, turntableZ},
		turntableR*1.03, turntableR*1.03, segs, 0, false, false)

	// Pivoting ladder base cradle + operator control console.
	yawRad := cfg.ladderYaw * math.Pi / 180.0
	dir, right, up := mftrTurretBasis(cfg.ladderYaw, cfg.ladderAngle)
	pivot := mftrVec3{0, deckY + 0.04 + turntableH + 0.22, turntableZ}

	// Twin pivot stanchion cheeks rotated with yaw.
	yawFwd := mftrVec3{math.Sin(yawRad), 0, math.Cos(yawRad)}
	for _, s := range []float64{-1, 1} {
		cheekC := mftrAdd(mftrVec3{0, deckY + 0.04 + turntableH + 0.16, turntableZ}, mftrScale(right, s*0.42))
		mftrAddOrientedBox(p.paint, cheekC, right, mftrVec3{0, 1, 0}, yawFwd, 0.10, 0.36, 0.62)
	}
	// Operator pedestal console.
	consoleC := mftrAdd(mftrVec3{0, deckY + 0.04 + turntableH + 0.42, turntableZ},
		mftrAdd(mftrScale(right, -0.62), mftrScale(yawFwd, -0.18)))
	mftrAddOrientedBox(p.chrome, consoleC, right, mftrVec3{0, 1, 0}, yawFwd, 0.28, 0.56, 0.24)

	// Telescoping 3-section lattice steel aerial ladder.
	baseLen := L * 0.62
	midLen := L * 0.52
	flyLen := L * 0.44
	baseW := 0.84
	midW := 0.68
	flyW := 0.54
	railH := 0.42

	mftrAddAerialLadderSection(p.chrome, pivot, dir, right, up, baseLen, baseW, railH, 16)

	midStart := mftrAdd(pivot, mftrAdd(mftrScale(dir, baseLen*(0.16+0.68*cfg.ladderExtend)), mftrScale(up, 0.05)))
	mftrAddAerialLadderSection(p.chrome, midStart, dir, right, up, midLen, midW, railH*0.86, 14)

	flyStart := mftrAdd(midStart, mftrAdd(mftrScale(dir, midLen*(0.16+0.70*cfg.ladderExtend)), mftrScale(up, 0.04)))
	mftrAddAerialLadderSection(p.chrome, flyStart, dir, right, up, flyLen, flyW, railH*0.74, 12)

	// Twin hydraulic elevation rams from turntable base to base ladder section.
	for _, s := range []float64{-1, 1} {
		ramBase := mftrAdd(mftrVec3{0, deckY + 0.04 + turntableH + 0.06, turntableZ},
			mftrAdd(mftrScale(right, s*0.36), mftrScale(yawFwd, 0.26)))
		ramTop := mftrAdd(pivot, mftrAdd(mftrScale(dir, baseLen*0.30), mftrScale(right, s*0.36)))
		ramMid := mftrAdd(ramBase, mftrScale(mftrSub(ramTop, ramBase), 0.56))
		mftrAddCylinder(p.paint, ramBase, ramMid, 0.065, 0.065, 10, 0, true, true)
		mftrAddCylinder(p.chrome, ramMid, ramTop, 0.040, 0.040, 10, 0, true, true)
	}

	// Aerial tip rescue bucket / platform (leveled horizontally with safety rails & floodlights).
	tipPos := mftrAdd(flyStart, mftrScale(dir, flyLen))
	bucketW := 1.25
	bucketD := 0.92
	bucketH := 0.96
	bucketCenter := mftrAdd(tipPos, mftrAdd(mftrScale(yawFwd, bucketD*0.42), mftrVec3{0, 0.16, 0}))
	// Floor & lower tub.
	mftrAddOrientedBox(p.chrome, mftrAdd(bucketCenter, mftrVec3{0, -bucketH * 0.36, 0}), right, mftrVec3{0, 1, 0}, yawFwd, bucketW, 0.14, bucketD)
	mftrAddOrientedBox(p.paint, mftrAdd(bucketCenter, mftrVec3{0, -bucketH * 0.14, 0}), right, mftrVec3{0, 1, 0}, yawFwd, bucketW*0.96, 0.34, bucketD*0.94)
	// Safety top railing posts & top bars.
	topY := bucketH * 0.42
	for _, sx := range []float64{-0.48, 0.48} {
		for _, sz := range []float64{-0.46, 0.46} {
			pBot := mftrAdd(bucketCenter, mftrAdd(mftrScale(right, sx*bucketW), mftrAdd(mftrScale(yawFwd, sz*bucketD), mftrVec3{0, -0.25, 0})))
			pTop := mftrAdd(bucketCenter, mftrAdd(mftrScale(right, sx*bucketW), mftrAdd(mftrScale(yawFwd, sz*bucketD), mftrVec3{0, topY, 0})))
			mftrAddCylinder(p.chrome, pBot, pTop, 0.022, 0.022, 6, 0, true, true)
		}
	}
	for _, sz := range []float64{-0.46, 0.46} {
		pL := mftrAdd(bucketCenter, mftrAdd(mftrScale(right, -0.48*bucketW), mftrAdd(mftrScale(yawFwd, sz*bucketD), mftrVec3{0, topY, 0})))
		pR := mftrAdd(bucketCenter, mftrAdd(mftrScale(right, +0.48*bucketW), mftrAdd(mftrScale(yawFwd, sz*bucketD), mftrVec3{0, topY, 0})))
		mftrAddCylinder(p.chrome, pL, pR, 0.022, 0.022, 6, 0, true, true)
	}
	for _, sx := range []float64{-0.48, 0.48} {
		pB := mftrAdd(bucketCenter, mftrAdd(mftrScale(right, sx*bucketW), mftrAdd(mftrScale(yawFwd, -0.46*bucketD), mftrVec3{0, topY, 0})))
		pF := mftrAdd(bucketCenter, mftrAdd(mftrScale(right, sx*bucketW), mftrAdd(mftrScale(yawFwd, +0.46*bucketD), mftrVec3{0, topY, 0})))
		mftrAddCylinder(p.chrome, pB, pF, 0.022, 0.022, 6, 0, true, true)
	}
	// Dual bucket floodlights.
	for _, sx := range []float64{-0.36, 0.36} {
		lc := mftrAdd(bucketCenter, mftrAdd(mftrScale(right, sx*bucketW), mftrAdd(mftrScale(yawFwd, 0.50*bucketD), mftrVec3{0, topY + 0.06, 0})))
		mftrAddOrientedBox(p.lightAcc, lc, right, mftrVec3{0, 1, 0}, yawFwd, 0.16, 0.10, 0.08)
	}
}

// -----------------------------------------------------------------------------
// Preset 2: Municipal Pumper Fire Engine ("pumper")
// -----------------------------------------------------------------------------

func mftrBuildPumper(cfg mftrNormalizedOpts, rng *mftrRNG, p *mftrParts) {
	L, W, H := cfg.length, cfg.width, cfg.height
	segs := cfg.segments

	wheelR := math.Min(0.52, H*0.17)
	tireW := math.Min(0.30, W*0.13)
	dualW := tireW * 1.92
	halfTrackFront := W*0.5 - tireW*0.52
	halfTrackRear := W*0.5 - dualW*0.52
	yChassis := wheelR * 1.16

	// Chassis frame rails.
	mftrAddBox(p.tire, -W*0.26, yChassis-0.09, -L*0.02, 0.13, 0.20, L*0.90)
	mftrAddBox(p.tire, +W*0.26, yChassis-0.09, -L*0.02, 0.13, 0.20, L*0.90)

	// 2 axles: front single + rear dual.
	zFrontAxle := L * 0.31
	zRearAxle := -L * 0.24
	mftrAddAxle(p.tire, p.chrome, zFrontAxle, halfTrackFront, wheelR, tireW, segs, false, false, rng)
	mftrAddAxle(p.tire, p.chrome, zRearAxle, halfTrackRear, wheelR, dualW, segs, true, false, rng)

	// Flat-front crew cab.
	cabL := L * 0.33
	cabZ1 := L * 0.47
	cabZ0 := cabZ1 - cabL
	cabCZ := 0.5 * (cabZ0 + cabZ1)
	cabH := H - yChassis
	mftrAddBox(p.paint, 0, yChassis+cabH*0.5, cabCZ, W, cabH, cabL)

	stripeY := yChassis + cabH*0.35
	mftrAddBox(p.stripe, 0, stripeY, cabCZ+0.01, W+0.022, 0.18, cabL*0.98)

	winY := yChassis + cabH*0.72
	winH := cabH * 0.34
	mftrAddBox(p.glass, 0, winY, cabZ1+0.008, W*0.86, winH, 0.03)
	mftrAddBox(p.paint, 0, winY, cabZ1+0.020, 0.07, winH*1.04, 0.03)
	for _, s := range []float64{-1, 1} {
		mftrAddBox(p.glass, s*(W*0.5+0.008), winY, cabZ1-cabL*0.25, 0.03, winH*0.92, cabL*0.34)
		mftrAddBox(p.glass, s*(W*0.5+0.008), winY, cabZ0+cabL*0.24, 0.03, winH*0.88, cabL*0.30)
		mftrAddBox(p.chrome, s*(W*0.48), yChassis-0.05, cabCZ, 0.14, 0.06, cabL*0.72)
	}

	mftrAddFrontBumperAndGrille(p.chrome, p.lightPri, p.lightAcc, cabZ1, yChassis, W, cabH)
	mftrAddSideMirrors(p.chrome, p.glass, W, winY-0.04, cabZ1-0.12)
	mftrAddLightbar(p.chrome, p.lightPri, p.lightAcc, 0, H+0.02, cabZ1-cabL*0.20, W*0.78, 0.16, 0.24)

	// Mid-body chrome pump module directly behind the cab.
	pumpL := L * 0.15
	pumpZ1 := cabZ0 - 0.06
	pumpZ0 := pumpZ1 - pumpL
	pumpCZ := 0.5 * (pumpZ0 + pumpZ1)
	bodyH := cabH * 0.82
	mftrAddBox(p.chrome, 0, yChassis+bodyH*0.5, pumpCZ, W*0.96, bodyH, pumpL)
	// Pump control gauges, valve levers, and intake/discharge couplings on both sides.
	for _, s := range []float64{-1, 1} {
		px := s * (W*0.48 + 0.01)
		// Large suction intake valve & chrome cap.
		mftrAddCylinder(p.chrome, mftrVec3{px, yChassis + bodyH*0.32, pumpCZ}, mftrVec3{px + s*0.14, yChassis + bodyH*0.32, pumpCZ}, 0.13, 0.12, 12, 0, false, true)
		// Twin discharge ports.
		for _, dz := range []float64{-0.28, 0.28} {
			mftrAddCylinder(p.chrome, mftrVec3{px, yChassis + bodyH*0.56, pumpCZ + dz}, mftrVec3{px + s*0.10, yChassis + bodyH*0.56, pumpCZ + dz}, 0.065, 0.060, 10, 0, false, true)
		}
		// Row of pressure gauges & throttle levers.
		for i := 0; i < 4; i++ {
			gz := pumpZ0 + pumpL*(0.20+0.20*float64(i))
			mftrAddCylinder(p.lightAcc, mftrVec3{px, yChassis + bodyH*0.78, gz}, mftrVec3{px + s*0.03, yChassis + bodyH*0.78, gz}, 0.042, 0.042, 10, 0, false, true)
			mftrAddCylinder(p.paint, mftrVec3{px, yChassis + bodyH*0.66, gz}, mftrVec3{px + s*0.08, yChassis + bodyH*0.70, gz}, 0.014, 0.014, 6, 0, false, true)
		}
	}

	// Rear hose & equipment body.
	rearZ1 := pumpZ0 - 0.02
	rearZ0 := -L * 0.48
	rearL := rearZ1 - rearZ0
	rearCZ := 0.5 * (rearZ0 + rearZ1)
	// Left & right locker walls forming an open top hose bed channel.
	sideWallW := W * 0.24
	for _, s := range []float64{-1, 1} {
		mftrAddBox(p.paint, s*(W*0.5-sideWallW*0.5), yChassis+bodyH*0.5, rearCZ, sideWallW, bodyH, rearL)
		mftrAddBox(p.stripe, s*(W*0.5+0.011), stripeY, rearCZ, 0.022, 0.18, rearL*0.96)
		// Roll-up compartments fore & aft of rear wheel.
		mftrAddRollupLocker(p.chrome, s, s*W*0.5, yChassis+0.14, yChassis+bodyH-0.14, zRearAxle+wheelR*1.18, rearZ1-0.08)
		mftrAddRollupLocker(p.chrome, s, s*W*0.5, yChassis+0.14, yChassis+bodyH-0.14, rearZ0+0.08, zRearAxle-wheelR*1.18)
		mftrAddRollupLocker(p.chrome, s, s*W*0.5, yChassis+bodyH*0.48, yChassis+bodyH-0.14, zRearAxle-wheelR*0.95, zRearAxle+wheelR*0.95)
	}
	// Hose bed floor & rear panel.
	mftrAddBox(p.paint, 0, yChassis+bodyH*0.32, rearCZ, W-sideWallW*2+0.04, bodyH*0.64, rearL)
	mftrAddBox(p.paint, 0, yChassis+bodyH*0.50, rearZ0+0.08, W*0.96, bodyH, 0.16)

	// Folded & coiled fire hoses packed in the top hose bed.
	hoseBedY := yChassis + bodyH*0.68
	hoseR := 0.055
	hoseCols := 6
	for c := 0; c < hoseCols; c++ {
		hx := -W*0.21 + float64(c)*(W*0.42/float64(hoseCols-1))
		for layer := 0; layer < 2; layer++ {
			hy := hoseBedY + float64(layer)*hoseR*1.85
			mftrAddCylinder(p.stripe, mftrVec3{hx, hy, rearZ0 + 0.22}, mftrVec3{hx, hy, rearZ1 - 0.14}, hoseR, hoseR, 8, 0, true, true)
		}
	}
	// Extra coiled hose reel on top rear.
	mftrAddTorus(p.tire, mftrVec3{0, hoseBedY + 0.24, rearZ0 + 0.65}, mftrVec3{0, 1, 0}, 0.24, 0.055, 16, 8)

	// Side-mounted aluminum ground ladders on the right (+X) flank.
	ladOrigin := mftrVec3{W*0.5 + 0.11, yChassis + bodyH*0.74, rearZ0 + 0.20}
	mftrAddFlatLadder(p.chrome, ladOrigin, mftrVec3{0, 0, 1}, mftrVec3{0, 1, 0}, mftrVec3{1, 0, 0}, rearL*0.94, 0.42, 0.032, 11)
	// Mounting brackets.
	for _, zf := range []float64{0.20, 0.80} {
		bz := rearZ0 + rearL*zf
		mftrAddBox(p.chrome, W*0.5+0.05, yChassis+bodyH*0.74, bz, 0.12, 0.06, 0.06)
	}

	// Top deck water-cannon monitor over the pump module (steerable via ladderYaw & ladderAngle).
	deckTopY := yChassis + bodyH
	monBase := mftrVec3{0, deckTopY, pumpCZ}
	mftrAddCylinder(p.chrome, monBase, mftrVec3{0, deckTopY + 0.34, pumpCZ}, 0.11, 0.09, 12, 0, true, true)
	dir, right, _ := mftrTurretBasis(cfg.ladderYaw, cfg.ladderAngle)
	monPivot := mftrVec3{0, deckTopY + 0.38, pumpCZ}
	nozzleLen := 0.72 + 0.25*cfg.ladderExtend
	monTip := mftrAdd(monPivot, mftrScale(dir, nozzleLen))
	mftrAddCylinder(p.chrome, monPivot, monTip, 0.075, 0.052, 12, 0, true, true)
	mftrAddCylinder(p.paint, mftrAdd(monPivot, mftrScale(dir, nozzleLen*0.72)), monTip, 0.088, 0.068, 12, 0, true, true)
	// Handwheel on monitor side.
	mftrAddTorus(p.chrome, mftrAdd(monPivot, mftrScale(right, 0.16)), right, 0.11, 0.016, 12, 6)

	mftrAddRearTailLights(p.chrome, p.lightPri, p.lightAcc, rearZ0, yChassis, W, bodyH)
}

// -----------------------------------------------------------------------------
// Preset 3: Angular Lime-Yellow 6x6 Airport ARFF Crash Tender ("airport")
// -----------------------------------------------------------------------------

func mftrBuildAirport(cfg mftrNormalizedOpts, rng *mftrRNG, p *mftrParts) {
	L, W, H := cfg.length, cfg.width, cfg.height
	segs := cfg.segments

	// Oversized 6x6 off-road tires.
	wheelR := math.Min(0.72, H*0.205)
	tireW := math.Min(0.46, W*0.16)
	halfTrack := W*0.5 - tireW*0.48
	yChassis := wheelR * 1.15

	// Heavy undercarriage & 3 off-road axles (6x6).
	mftrAddBox(p.tire, 0, yChassis-0.12, -L*0.02, W*0.54, 0.28, L*0.86)
	zAxles := []float64{L * 0.32, -L * 0.12, -L * 0.32}
	for _, za := range zAxles {
		mftrAddAxle(p.tire, p.chrome, za, halfTrack, wheelR, tireW, segs, false, true, rng)
	}

	// Angular sloped ARFF cab (+Z) with panoramic forward-raked windshield.
	cabZ0 := L * 0.18
	cabZ1 := L * 0.49
	noseZ := L * 0.51
	hw := W * 0.50
	roofY := H
	beltY := yChassis + (H-yChassis)*0.44

	// Lower angular cab tub.
	mftrAddHexahedron(p.paint,
		mftrVec3{-hw, yChassis, cabZ0}, mftrVec3{+hw, yChassis, cabZ0},
		mftrVec3{+hw * 0.96, yChassis + 0.14, noseZ}, mftrVec3{-hw * 0.96, yChassis + 0.14, noseZ},
		mftrVec3{-hw, beltY, cabZ0}, mftrVec3{+hw, beltY, cabZ0},
		mftrVec3{+hw * 0.94, beltY, cabZ1}, mftrVec3{-hw * 0.94, beltY, cabZ1},
	)
	// Upper sloped panoramic cab greenhouse.
	mftrAddHexahedron(p.paint,
		mftrVec3{-hw, beltY, cabZ0}, mftrVec3{+hw, beltY, cabZ0},
		mftrVec3{+hw * 0.94, beltY, cabZ1}, mftrVec3{-hw * 0.94, beltY, cabZ1},
		mftrVec3{-hw * 0.88, roofY, cabZ0}, mftrVec3{+hw * 0.88, roofY, cabZ0},
		mftrVec3{+hw * 0.82, roofY, cabZ1 - 0.58}, mftrVec3{-hw * 0.82, roofY, cabZ1 - 0.58},
	)
	// Sloped panoramic front windshield glass inset.
	mftrAddHexahedron(p.glass,
		mftrVec3{-hw * 0.86, beltY + 0.08, cabZ1 - 0.02}, mftrVec3{+hw * 0.86, beltY + 0.08, cabZ1 - 0.02},
		mftrVec3{+hw * 0.86, beltY + 0.08, cabZ1 + 0.03}, mftrVec3{-hw * 0.86, beltY + 0.08, cabZ1 + 0.03},
		mftrVec3{-hw * 0.76, roofY - 0.10, cabZ1 - 0.56}, mftrVec3{+hw * 0.76, roofY - 0.10, cabZ1 - 0.56},
		mftrVec3{+hw * 0.76, roofY - 0.10, cabZ1 - 0.50}, mftrVec3{-hw * 0.76, roofY - 0.10, cabZ1 - 0.50},
	)
	// Wrap-around side cab windows.
	for _, s := range []float64{-1, 1} {
		mftrAddBox(p.glass, s*(hw*0.95), beltY+(roofY-beltY)*0.48, 0.5*(cabZ0+cabZ1)-0.12, 0.05, (roofY-beltY)*0.68, (cabZ1-cabZ0)*0.64)
	}

	// Main angular rear tank & engine body with chamfered upper shoulders.
	bodyZ0 := -L * 0.49
	bodyZ1 := cabZ0
	mftrAddHexahedron(p.paint,
		mftrVec3{-hw, yChassis, bodyZ0}, mftrVec3{+hw, yChassis, bodyZ0},
		mftrVec3{+hw, yChassis, bodyZ1}, mftrVec3{-hw, yChassis, bodyZ1},
		mftrVec3{-hw, beltY + 0.52, bodyZ0}, mftrVec3{+hw, beltY + 0.52, bodyZ0},
		mftrVec3{+hw, beltY + 0.52, bodyZ1}, mftrVec3{-hw, beltY + 0.52, bodyZ1},
	)
	// Chamfered upper roofline.
	mftrAddHexahedron(p.paint,
		mftrVec3{-hw, beltY + 0.52, bodyZ0}, mftrVec3{+hw, beltY + 0.52, bodyZ0},
		mftrVec3{+hw, beltY + 0.52, bodyZ1}, mftrVec3{-hw, beltY + 0.52, bodyZ1},
		mftrVec3{-hw * 0.86, roofY - 0.10, bodyZ0 + 0.18}, mftrVec3{+hw * 0.86, roofY - 0.10, bodyZ0 + 0.18},
		mftrVec3{+hw * 0.88, roofY, bodyZ1}, mftrVec3{-hw * 0.88, roofY, bodyZ1},
	)

	// High-contrast safety stripe along both flanks + flared wheel fenders.
	mftrAddBox(p.stripe, 0, beltY-0.06, -L*0.02, W+0.028, 0.24, L*0.92)
	for _, s := range []float64{-1, 1} {
		for _, za := range zAxles {
			mftrAddBox(p.stripe, s*(hw+0.04), yChassis+0.26, za, 0.10, 0.14, wheelR*2.15)
		}
		// Side roll-up lockers & rear engine cooling louvers.
		mftrAddRollupLocker(p.chrome, s, s*hw, yChassis+0.22, beltY+0.36, -L*0.02, cabZ0-0.18)
		for i := 0; i < 6; i++ {
			ly := yChassis + 0.45 + float64(i)*0.18
			mftrAddBox(p.stripe, s*(hw+0.02), ly, bodyZ0+1.15, 0.04, 0.08, 1.45)
		}
	}

	// Front heavy bumper, LED headlights, and bumper-mounted auxiliary foam turret.
	mftrAddBox(p.stripe, 0, yChassis+0.14, noseZ+0.14, W*0.96, 0.30, 0.28)
	for _, s := range []float64{-1, 1} {
		mftrAddBox(p.lightAcc, s*W*0.36, yChassis+0.42, noseZ+0.02, 0.30, 0.14, 0.06)
		mftrAddBox(p.lightPri, s*W*0.36, yChassis+0.60, noseZ+0.01, 0.24, 0.09, 0.05)
	}
	// Bumper foam turret.
	bTurBase := mftrVec3{0, yChassis + 0.28, noseZ + 0.18}
	mftrAddCylinder(p.chrome, bTurBase, mftrAdd(bTurBase, mftrVec3{0, 0.24, 0}), 0.09, 0.075, 10, 0, true, true)
	mftrAddCylinder(p.chrome, mftrAdd(bTurBase, mftrVec3{0, 0.22, 0}), mftrAdd(bTurBase, mftrVec3{0, 0.26, 0.44}), 0.065, 0.048, 10, 0, true, true)

	// Emergency roof lightbar (red/blue ARFF strobes).
	mftrAddLightbar(p.chrome, p.lightPri, p.lightAcc, 0, roofY+0.01, cabZ1-0.86, W*0.74, 0.16, 0.24)

	// Roof-mounted articulated ARFF foam turret nozzle (steerable via ladderYaw, ladderAngle, ladderExtend).
	turBase := mftrVec3{0, roofY - 0.02, cabZ0 - 0.35}
	mftrAddCylinder(p.chrome, turBase, mftrAdd(turBase, mftrVec3{0, 0.32, 0}), 0.28, 0.22, segs, 0, true, true)
	dir, right, up := mftrTurretBasis(cfg.ladderYaw, cfg.ladderAngle)
	boomLen := 1.45 + 1.35*cfg.ladderExtend
	pivot := mftrAdd(turBase, mftrVec3{0, 0.34, 0})
	boomTip := mftrAdd(pivot, mftrScale(dir, boomLen))
	// Articulated twin-arm foam boom.
	for _, s := range []float64{-1, 1} {
		armC := mftrAdd(pivot, mftrAdd(mftrScale(dir, boomLen*0.5), mftrScale(right, s*0.14)))
		mftrAddOrientedBox(p.paint, armC, right, up, dir, 0.08, 0.14, boomLen)
	}
	// Central foam delivery pipe & high-volume monitor nozzle.
	mftrAddCylinder(p.chrome, pivot, boomTip, 0.08, 0.075, 12, 0, true, true)
	nozEnd := mftrAdd(boomTip, mftrScale(dir, 0.68))
	mftrAddCylinder(p.chrome, boomTip, nozEnd, 0.11, 0.065, 12, 0, true, true)
	mftrAddCylinder(p.stripe, mftrAdd(boomTip, mftrScale(dir, 0.42)), nozEnd, 0.125, 0.095, 12, 0, true, true)

	mftrAddRearTailLights(p.chrome, p.lightPri, p.lightAcc, bodyZ0, yChassis, W, roofY-yChassis-0.18)
}

// -----------------------------------------------------------------------------
// Preset 4: Lifted 4x4 Wildland Brush-Fire Truck ("brush")
// -----------------------------------------------------------------------------

func mftrBuildBrush(cfg mftrNormalizedOpts, rng *mftrRNG, p *mftrParts) {
	L, W, H := cfg.length, cfg.width, cfg.height
	segs := cfg.segments

	// Lifted 4x4 tires and high ground clearance.
	wheelR := math.Min(0.50, H*0.195)
	tireW := math.Min(0.32, W*0.14)
	halfTrack := W*0.5 - tireW*0.48
	yChassis := wheelR * 1.42 // lifted suspension

	// Chassis rails + front/rear axles + front skid plate.
	mftrAddBox(p.tire, -W*0.26, yChassis-0.12, -L*0.02, 0.12, 0.18, L*0.88)
	mftrAddBox(p.tire, +W*0.26, yChassis-0.12, -L*0.02, 0.12, 0.18, L*0.88)
	zFrontAxle := L * 0.30
	zRearAxle := -L * 0.25
	mftrAddAxle(p.tire, p.chrome, zFrontAxle, halfTrack, wheelR, tireW, segs, false, true, rng)
	mftrAddAxle(p.tire, p.chrome, zRearAxle, halfTrack, wheelR, tireW, segs, false, true, rng)

	// Pickup-style hood (+Z) + crew cab.
	hoodZ1 := L * 0.46
	hoodZ0 := L * 0.22
	hoodL := hoodZ1 - hoodZ0
	hoodH := (H - yChassis) * 0.48
	mftrAddBox(p.paint, 0, yChassis+hoodH*0.5, 0.5*(hoodZ0+hoodZ1), W*0.92, hoodH, hoodL)

	cabZ1 := hoodZ0 + 0.04
	cabZ0 := -L * 0.04
	cabL := cabZ1 - cabZ0
	cabH := H - yChassis
	cabCZ := 0.5 * (cabZ0 + cabZ1)
	// Lower cab.
	mftrAddBox(p.paint, 0, yChassis+hoodH*0.5, cabCZ, W*0.94, hoodH, cabL)
	// Upper cab cabin with slight windshield rake.
	hw := W * 0.47
	mftrAddHexahedron(p.paint,
		mftrVec3{-hw, yChassis + hoodH, cabZ0}, mftrVec3{+hw, yChassis + hoodH, cabZ0},
		mftrVec3{+hw, yChassis + hoodH, cabZ1}, mftrVec3{-hw, yChassis + hoodH, cabZ1},
		mftrVec3{-hw * 0.90, H, cabZ0 + 0.06}, mftrVec3{+hw * 0.90, H, cabZ0 + 0.06},
		mftrVec3{+hw * 0.90, H, cabZ1 - 0.36}, mftrVec3{-hw * 0.90, H, cabZ1 - 0.36},
	)
	// Sloped windshield glass & side cab windows.
	mftrAddHexahedron(p.glass,
		mftrVec3{-hw * 0.84, yChassis + hoodH + 0.06, cabZ1 - 0.02}, mftrVec3{+hw * 0.84, yChassis + hoodH + 0.06, cabZ1 - 0.02},
		mftrVec3{+hw * 0.84, yChassis + hoodH + 0.06, cabZ1 + 0.02}, mftrVec3{-hw * 0.84, yChassis + hoodH + 0.06, cabZ1 + 0.02},
		mftrVec3{-hw * 0.80, H - 0.08, cabZ1 - 0.35}, mftrVec3{+hw * 0.80, H - 0.08, cabZ1 - 0.35},
		mftrVec3{+hw * 0.80, H - 0.08, cabZ1 - 0.31}, mftrVec3{-hw * 0.80, H - 0.08, cabZ1 - 0.31},
	)
	for _, s := range []float64{-1, 1} {
		mftrAddBox(p.glass, s*(hw+0.008), yChassis+hoodH+(cabH-hoodH)*0.48, cabCZ-0.10, 0.03, (cabH-hoodH)*0.68, cabL*0.66)
		// Running side step bars.
		mftrAddCylinder(p.chrome, mftrVec3{s * (hw + 0.05), yChassis - 0.14, cabZ0}, mftrVec3{s * (hw + 0.05), yChassis - 0.14, cabZ1}, 0.035, 0.035, 8, 0, true, true)
	}

	// Reflective stripe on hood & cab.
	mftrAddBox(p.stripe, 0, yChassis+hoodH*0.48, 0.5*(cabZ0+hoodZ1), W*0.94+0.02, 0.13, hoodZ1-cabZ0)

	// Heavy steel front push-bar / brush-guard bumper + grille + headlights.
	pushZ := hoodZ1 + 0.24
	mftrAddBox(p.chrome, 0, yChassis+0.12, pushZ-0.06, W*0.98, 0.24, 0.26)
	// Push-bar vertical uprights & tubular brush guard hoops.
	for _, s := range []float64{-1, 1} {
		mftrAddBox(p.chrome, s*W*0.24, yChassis+hoodH*0.52, pushZ+0.08, 0.06, hoodH*0.84, 0.12)
		mftrAddCylinder(p.chrome, mftrVec3{s * W * 0.24, yChassis + hoodH*0.84, pushZ + 0.08}, mftrVec3{s * W * 0.45, yChassis + hoodH*0.80, pushZ - 0.04}, 0.028, 0.028, 8, 0, true, true)
		mftrAddCylinder(p.chrome, mftrVec3{s * W * 0.45, yChassis + hoodH*0.80, pushZ - 0.04}, mftrVec3{s * W * 0.45, yChassis + 0.18, pushZ - 0.04}, 0.028, 0.028, 8, 0, true, true)
		// Headlights & auxiliary off-road spot lamps.
		mftrAddBox(p.lightAcc, s*W*0.35, yChassis+hoodH*0.54, hoodZ1+0.02, 0.24, 0.14, 0.04)
		mftrAddCylinder(p.lightAcc, mftrVec3{s * W * 0.14, yChassis + hoodH*0.56, pushZ + 0.08}, mftrVec3{s * W * 0.14, yChassis + hoodH*0.56, pushZ + 0.16}, 0.07, 0.07, 10, 0, true, true)
	}
	mftrAddCylinder(p.chrome, mftrVec3{-W * 0.24, yChassis + hoodH*0.84, pushZ + 0.08}, mftrVec3{+W * 0.24, yChassis + hoodH*0.84, pushZ + 0.08}, 0.030, 0.030, 8, 0, true, true)
	mftrAddBox(p.chrome, 0, yChassis+hoodH*0.54, hoodZ1+0.02, W*0.44, hoodH*0.52, 0.04)

	// Amber/red emergency roof lightbar.
	mftrAddLightbar(p.chrome, p.lightPri, p.lightAcc, 0, H+0.01, cabZ1-0.55, W*0.76, 0.14, 0.22)

	// Rear flatbed utility deck with side toolboxes.
	bedZ1 := cabZ0 - 0.08
	bedZ0 := -L * 0.48
	bedL := bedZ1 - bedZ0
	bedCZ := 0.5 * (bedZ0 + bedZ1)
	deckY := yChassis + 0.22
	mftrAddBox(p.paint, 0, yChassis+0.11, bedCZ, W*0.98, 0.22, bedL)
	mftrAddBox(p.chrome, 0, deckY+0.02, bedCZ, W*0.96, 0.04, bedL*0.98)

	// Side toolboxes & protective headache rack behind cab.
	for _, s := range []float64{-1, 1} {
		mftrAddBox(p.paint, s*(W*0.42), deckY+0.34, bedCZ+bedL*0.08, W*0.18, 0.64, bedL*0.76)
		mftrAddRollupLocker(p.chrome, s, s*W*0.51, deckY+0.08, deckY+0.58, bedCZ-bedL*0.26, bedCZ+bedL*0.42)
		// Headache rack upright posts.
		mftrAddCylinder(p.chrome, mftrVec3{s * W * 0.44, deckY, bedZ1 - 0.08}, mftrVec3{s * W * 0.44, H + 0.04, bedZ1 - 0.08}, 0.030, 0.030, 8, 0, true, true)
	}
	mftrAddCylinder(p.chrome, mftrVec3{-W * 0.44, H + 0.04, bedZ1 - 0.08}, mftrVec3{+W * 0.44, H + 0.04, bedZ1 - 0.08}, 0.030, 0.030, 8, 0, true, true)

	// Rear water tank skid mounted on the flatbed.
	tankW := W * 0.58
	tankH := (H - deckY) * 0.54
	tankL := bedL * 0.58
	tankCZ := bedZ1 - tankL*0.5 - 0.24
	mftrAddBox(p.paint, 0, deckY+tankH*0.5+0.04, tankCZ, tankW, tankH, tankL)
	mftrAddBox(p.stripe, 0, deckY+tankH*0.5+0.04, tankCZ, tankW+0.02, 0.14, tankL*0.92)
	// Top fill tower & chrome pump manifold.
	mftrAddCylinder(p.chrome, mftrVec3{0, deckY + tankH + 0.04, tankCZ + 0.12}, mftrVec3{0, deckY + tankH + 0.24, tankCZ + 0.12}, 0.16, 0.16, 12, 0, false, true)

	// Rear-mounted hose reel with coiled wildland booster hose & small pump engine.
	reelZ := bedZ0 + 0.48
	reelY := deckY + 0.42
	mftrAddCylinder(p.chrome, mftrVec3{-0.36, reelY, reelZ}, mftrVec3{+0.36, reelY, reelZ}, 0.06, 0.06, 10, 0, true, true)
	for _, sx := range []float64{-0.32, 0.32} {
		mftrAddCylinder(p.chrome, mftrVec3{sx - 0.02, reelY, reelZ}, mftrVec3{sx + 0.02, reelY, reelZ}, 0.28, 0.28, 16, 0, true, true)
		mftrAddBox(p.chrome, sx, deckY+0.20, reelZ, 0.05, 0.42, 0.12)
	}
	// Coiled hose wraps on the reel.
	for i := 0; i < 6; i++ {
		hx := -0.24 + float64(i)*0.096
		mftrAddTorus(p.tire, mftrVec3{hx, reelY, reelZ}, mftrVec3{1, 0, 0}, 0.19, 0.044, 14, 8)
	}

	// Compact roof/skid brush monitor nozzle oriented by ladderYaw & ladderAngle.
	dir, _, _ := mftrTurretBasis(cfg.ladderYaw, cfg.ladderAngle)
	nozOrig := mftrVec3{0.22, deckY + tankH + 0.16, bedZ0 + 0.72}
	mftrAddCylinder(p.chrome, mftrVec3{0.22, deckY + tankH + 0.04, bedZ0 + 0.72}, nozOrig, 0.05, 0.045, 8, 0, true, true)
	mftrAddCylinder(p.chrome, nozOrig, mftrAdd(nozOrig, mftrScale(dir, 0.45+0.20*cfg.ladderExtend)), 0.042, 0.028, 8, 0, true, true)

	mftrAddRearTailLights(p.chrome, p.lightPri, p.lightAcc, bedZ0, yChassis, W*0.98, 0.65)
}

// -----------------------------------------------------------------------------
// Preset 5: 1940s Classic Open-Cab Fire Engine ("vintage")
// -----------------------------------------------------------------------------

func mftrBuildVintage(cfg mftrNormalizedOpts, rng *mftrRNG, p *mftrParts) {
	L, W, H := cfg.length, cfg.width, cfg.height
	segs := cfg.segments

	wheelR := math.Min(0.48, H*0.20)
	tireW := math.Min(0.24, W*0.115)
	dualW := tireW * 1.85
	halfTrackFront := W*0.5 - tireW*0.55
	halfTrackRear := W*0.5 - dualW*0.52
	yChassis := wheelR * 1.08

	// Classic ladder-frame rails & 2 axles.
	mftrAddBox(p.tire, -W*0.24, yChassis-0.08, -L*0.02, 0.10, 0.16, L*0.88)
	mftrAddBox(p.tire, +W*0.24, yChassis-0.08, -L*0.02, 0.10, 0.16, L*0.88)
	zFrontAxle := L * 0.32
	zRearAxle := -L * 0.25
	mftrAddAxle(p.tire, p.chrome, zFrontAxle, halfTrackFront, wheelR, tireW, segs, false, false, rng)
	mftrAddAxle(p.tire, p.chrome, zRearAxle, halfTrackRear, wheelR, dualW, segs, true, false, rng)

	// Long rounded 1940s engine hood tapering gently toward the chrome radiator grille.
	hoodZ1 := L * 0.44
	hoodZ0 := L * 0.12
	hoodBaseY := yChassis + 0.06
	hoodTopY := yChassis + (H-yChassis)*0.56
	hoodWBack := W * 0.56
	hoodWFront := W * 0.42

	// Lower hood sides.
	mftrAddHexahedron(p.paint,
		mftrVec3{-hoodWBack * 0.5, hoodBaseY, hoodZ0}, mftrVec3{+hoodWBack * 0.5, hoodBaseY, hoodZ0},
		mftrVec3{+hoodWFront * 0.5, hoodBaseY, hoodZ1}, mftrVec3{-hoodWFront * 0.5, hoodBaseY, hoodZ1},
		mftrVec3{-hoodWBack * 0.5, hoodTopY - 0.16, hoodZ0}, mftrVec3{+hoodWBack * 0.5, hoodTopY - 0.16, hoodZ0},
		mftrVec3{+hoodWFront * 0.5, hoodTopY - 0.18, hoodZ1}, mftrVec3{-hoodWFront * 0.5, hoodTopY - 0.18, hoodZ1},
	)
	// Rounded hood crown (arched cylinder along Z).
	mftrAddCylinder(p.paint,
		mftrVec3{0, hoodTopY - 0.18, hoodZ0},
		mftrVec3{0, hoodTopY - 0.20, hoodZ1},
		hoodWBack*0.48, hoodWFront*0.48, segs, 0, true, true)
	// Chrome radiator shell & vertical grille slats.
	mftrAddBox(p.chrome, 0, 0.5*(hoodBaseY+hoodTopY), hoodZ1+0.04, hoodWFront*0.92, hoodTopY-hoodBaseY+0.04, 0.10)
	for i := -3; i <= 3; i++ {
		mftrAddBox(p.chrome, float64(i)*hoodWFront*0.11, 0.5*(hoodBaseY+hoodTopY), hoodZ1+0.10, 0.025, (hoodTopY-hoodBaseY)*0.82, 0.03)
	}
	// Curved chrome front bumper + classic freestanding round chrome headlights.
	mftrAddBox(p.chrome, 0, yChassis+0.04, hoodZ1+0.26, W*0.94, 0.14, 0.14)
	for _, s := range []float64{-1, 1} {
		hlPos := mftrVec3{s * W * 0.34, hoodBaseY + (hoodTopY-hoodBaseY)*0.56, hoodZ1 - 0.04}
		mftrAddCylinder(p.chrome, mftrAdd(hlPos, mftrVec3{0, 0, -0.10}), mftrAdd(hlPos, mftrVec3{0, 0, 0.12}), 0.10, 0.12, 12, 0, true, true)
		mftrAddCylinder(p.lightAcc, mftrAdd(hlPos, mftrVec3{0, 0, 0.12}), mftrAdd(hlPos, mftrVec3{0, 0, 0.15}), 0.105, 0.10, 12, 0, false, true)
		// Sweeping front fenders + side running boards.
		mftrAddBox(p.paint, s*halfTrackFront, wheelR*1.92, zFrontAxle, tireW*1.25, 0.08, wheelR*1.95)
		mftrAddBox(p.paint, s*(W*0.44), yChassis-0.02, -L*0.04, 0.26, 0.07, L*0.58)
		mftrAddBox(p.chrome, s*(W*0.46), yChassis+0.02, -L*0.04, 0.22, 0.025, L*0.56)
	}

	// Prominent chrome fire bell mounted on the hood cowl.
	bellX := 0.0
	bellZ := hoodZ0 + 0.18
	bellY := hoodTopY + 0.16
	mftrAddCylinder(p.chrome, mftrVec3{bellX, hoodTopY - 0.02, bellZ}, mftrVec3{bellX, bellY + 0.14, bellZ}, 0.028, 0.024, 8, 0, true, true)
	mftrAddCylinder(p.chrome, mftrVec3{bellX, bellY + 0.12, bellZ}, mftrVec3{bellX, bellY - 0.06, bellZ}, 0.055, 0.135, segs, 0, true, true)

	// Open-cab cockpit behind the hood: cowl, split upright windshield, bench seat, steering wheel.
	cabZ1 := hoodZ0
	cabZ0 := -L * 0.08
	cabL := cabZ1 - cabZ0
	cabCZ := 0.5 * (cabZ0 + cabZ1)
	mftrAddBox(p.paint, 0, yChassis+0.34, cabCZ, W*0.78, 0.68, cabL)
	// Bench seat & backrest.
	mftrAddBox(p.tire, 0, yChassis+0.68, cabZ0+0.38, W*0.72, 0.18, 0.52)
	mftrAddBox(p.tire, 0, yChassis+1.02, cabZ0+0.14, W*0.72, 0.56, 0.16)
	// Upright chrome windshield frame + split glass.
	wsY := hoodTopY + 0.34
	mftrAddBox(p.chrome, 0, wsY, cabZ1-0.04, W*0.76, 0.52, 0.05)
	mftrAddBox(p.glass, 0, wsY, cabZ1-0.04, W*0.68, 0.42, 0.06)
	mftrAddBox(p.chrome, 0, wsY, cabZ1-0.04, 0.04, 0.50, 0.07)
	// Steering column & wheel (left side).
	mftrAddCylinder(p.chrome, mftrVec3{-W * 0.20, yChassis + 0.52, cabZ1 - 0.08}, mftrVec3{-W * 0.20, yChassis + 0.98, cabZ1 - 0.44}, 0.025, 0.025, 8, 0, true, true)
	mftrAddTorus(p.tire, mftrVec3{-W * 0.20, yChassis + 1.00, cabZ1 - 0.46}, mftrVec3{0, 0.65, -0.76}, 0.19, 0.022, 16, 6)
	// Classic red emergency beacon on cowl top.
	mftrAddCylinder(p.chrome, mftrVec3{W * 0.26, hoodTopY + 0.16, cabZ1 - 0.04}, mftrVec3{W * 0.26, hoodTopY + 0.34, cabZ1 - 0.04}, 0.05, 0.04, 10, 0, true, true)
	mftrAddCylinder(p.lightPri, mftrVec3{W * 0.26, hoodTopY + 0.34, cabZ1 - 0.04}, mftrVec3{W * 0.26, hoodTopY + 0.54, cabZ1 - 0.04}, 0.085, 0.075, 12, 0, true, true)

	// Rear hose body with gold pinstripe & rear standing footboard.
	rearZ1 := cabZ0 - 0.02
	rearZ0 := -L * 0.46
	rearL := rearZ1 - rearZ0
	rearCZ := 0.5 * (rearZ0 + rearZ1)
	rearH := (H - yChassis) * 0.62
	mftrAddBox(p.paint, 0, yChassis+rearH*0.5, rearCZ, W*0.80, rearH, rearL)
	mftrAddBox(p.stripe, 0, yChassis+rearH*0.55, rearCZ, W*0.80+0.022, 0.09, rearL*0.94)
	// Chrome top handrails along rear hose bed.
	for _, s := range []float64{-1, 1} {
		rx := s * W * 0.38
		mftrAddCylinder(p.chrome, mftrVec3{rx, yChassis + rearH + 0.16, rearZ0 + 0.10}, mftrVec3{rx, yChassis + rearH + 0.16, rearZ1 - 0.10}, 0.020, 0.020, 8, 0, true, true)
		for _, pz := range []float64{rearZ0 + 0.14, rearCZ, rearZ1 - 0.14} {
			mftrAddCylinder(p.chrome, mftrVec3{rx, yChassis + rearH, pz}, mftrVec3{rx, yChassis + rearH + 0.16, pz}, 0.018, 0.018, 6, 0, true, true)
		}
	}

	// Brass hose reels mounted on both flanks of the rear body (using golden/brass stripe material).
	for _, s := range []float64{-1, 1} {
		reelX := s * (W*0.40 + 0.14)
		reelY := yChassis + rearH*0.56
		reelZ := rearZ1 - rearL*0.26
		mftrAddCylinder(p.stripe, mftrVec3{reelX - 0.09, reelY, reelZ}, mftrVec3{reelX + 0.09, reelY, reelZ}, 0.05, 0.05, 10, 0, true, true)
		mftrAddCylinder(p.stripe, mftrVec3{reelX - 0.09, reelY, reelZ}, mftrVec3{reelX - 0.06, reelY, reelZ}, 0.24, 0.24, segs, 0, true, true)
		mftrAddCylinder(p.stripe, mftrVec3{reelX + 0.06, reelY, reelZ}, mftrVec3{reelX + 0.09, reelY, reelZ}, 0.24, 0.24, segs, 0, true, true)
		mftrAddTorus(p.tire, mftrVec3{reelX, reelY, reelZ}, mftrVec3{1, 0, 0}, 0.16, 0.045, 14, 8)
	}

	// Overhead wooden extension ladder mounted on chrome ladder stanchions (responds to ladderAngle & ladderExtend).
	rackY := H - 0.14
	for _, pz := range []float64{rearZ0 + 0.32, rearZ1 - 0.18} {
		mftrAddCylinder(p.chrome, mftrVec3{-W * 0.28, yChassis + rearH, pz}, mftrVec3{-W * 0.28, rackY, pz}, 0.024, 0.024, 8, 0, true, true)
		mftrAddCylinder(p.chrome, mftrVec3{+W * 0.28, yChassis + rearH, pz}, mftrVec3{+W * 0.28, rackY, pz}, 0.024, 0.024, 8, 0, true, true)
		mftrAddCylinder(p.chrome, mftrVec3{-W * 0.28, rackY, pz}, mftrVec3{+W * 0.28, rackY, pz}, 0.024, 0.024, 8, 0, true, true)
	}
	// Wooden extension ladder (2 nested wooden sections).
	woodPivot := mftrVec3{0, rackY + 0.06, rearZ0 + 0.25}
	wDir, wRight, wUp := mftrTurretBasis(cfg.ladderYaw, cfg.ladderAngle*0.45)
	wBaseLen := L * 0.56
	wFlyLen := L * 0.46
	mftrAddFlatLadder(p.wood, woodPivot, wDir, wRight, wUp, wBaseLen, 0.54, 0.040, 12)
	wFlyOrig := mftrAdd(woodPivot, mftrAdd(mftrScale(wDir, wBaseLen*(0.15+0.68*cfg.ladderExtend)), mftrScale(wUp, 0.06)))
	mftrAddFlatLadder(p.wood, wFlyOrig, wDir, wRight, wUp, wFlyLen, 0.44, 0.036, 10)

	mftrAddRearTailLights(p.chrome, p.lightPri, p.lightAcc, rearZ0, yChassis, W*0.82, rearH)
}

// -----------------------------------------------------------------------------
// Math, RNG, color, and atomic I/O helpers
// -----------------------------------------------------------------------------

func mftrTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mftrNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func mftrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mftrRNG struct {
	state uint64
}

func mftrNewRNG(seed int64) *mftrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mftrRNG{state: s}
}

func (r *mftrRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mftrRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mftrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mftrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mftrCleanZero(v[0]), mftrCleanZero(v[1]), mftrCleanZero(v[2])}
}

func mftrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mftrParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mftrSRGBToLinear(float64(r) / 255.0),
		mftrSRGBToLinear(float64(g) / 255.0),
		mftrSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mftrSRGBToLinear(c float64) float64 {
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

func mftrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshfiretruck-*.tmp")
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
