package authormeshuvcopy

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
	mtrctDefaultPreset     = "farm"
	mtrctDefaultCab        = true
	mtrctDefaultLoaderLift = 0.25
	mtrctDefaultSegments   = 24
	mtrctDefaultSeed       = int64(1)

	mtrctMinSegments = 8
	mtrctMaxSegments = 64

	mtrctBeaconHex = "#ff9810"
)

// MeshTractorOptions configures BuildMeshTractor and WriteMeshTractorGLB.
type MeshTractorOptions struct {
	Preset           string
	Length           float64
	Width            float64
	Height           float64
	RearWheelRadius  float64
	FrontWheelRadius float64
	Cab              bool
	LoaderLift       float64
	Segments         int
	Seed             int64
	PaintColor       string
	RimColor         string
	TireColor        string
	GlassColor       string
	LightColor       string
}

// DefaultMeshTractorOptions returns the default agricultural tractor generator options.
// Zero dimension values select each preset's canonical proportions.
func DefaultMeshTractorOptions() MeshTractorOptions {
	return MeshTractorOptions{
		Preset:     mtrctDefaultPreset,
		Cab:        mtrctDefaultCab,
		LoaderLift: mtrctDefaultLoaderLift,
		Segments:   mtrctDefaultSegments,
		Seed:       mtrctDefaultSeed,
	}
}

// MeshTractorReport summarizes a BuildMeshTractor or WriteMeshTractorGLB run.
type MeshTractorReport struct {
	Output           string     `json:"output,omitempty"`
	Preset           string     `json:"preset"`
	Length           float64    `json:"length"`
	Width            float64    `json:"width"`
	Height           float64    `json:"height"`
	RearWheelRadius  float64    `json:"rearWheelRadius"`
	FrontWheelRadius float64    `json:"frontWheelRadius"`
	Cab              bool       `json:"cab"`
	LoaderLift       float64    `json:"loaderLift"`
	Segments         int        `json:"segments"`
	Seed             int64      `json:"seed"`
	Materials        []string   `json:"materials"`
	Vertices         int        `json:"vertices"`
	Triangles        int        `json:"triangles"`
	Submeshes        int        `json:"submeshes"`
	BoundsMin        [3]float64 `json:"boundsMin"`
	BoundsMax        [3]float64 `json:"boundsMax"`
}

type mtrctPresetDefaults struct {
	length           float64
	width            float64
	height           float64
	rearWheelRadius  float64
	frontWheelRadius float64
	paintHex         string
	rimHex           string
	tireHex          string
	glassHex         string
	lightHex         string
	paintRoughness   float32
	paintMetallic    float32
	rimRoughness     float32
	rimMetallic      float32
}

func mtrctDefaultsForPreset(preset string) mtrctPresetDefaults {
	switch preset {
	case "vintage":
		return mtrctPresetDefaults{
			length:           3.40,
			width:            1.85,
			height:           1.95,
			rearWheelRadius:  0.72,
			frontWheelRadius: 0.34,
			paintHex:         "#b52820",
			rimHex:           "#d8ceb0",
			tireHex:          "#1e2022",
			glassHex:         "#1b2d36",
			lightHex:         "#ffe8a8",
			paintRoughness:   0.36,
			paintMetallic:    0.26,
			rimRoughness:     0.32,
			rimMetallic:      0.62,
		}
	case "articulated":
		return mtrctPresetDefaults{
			length:           6.40,
			width:            3.60,
			height:           3.55,
			rearWheelRadius:  0.98,
			frontWheelRadius: 0.98,
			paintHex:         "#2a6828",
			rimHex:           "#e8bc24",
			tireHex:          "#1a1c1f",
			glassHex:         "#162630",
			lightHex:         "#f5f9ff",
			paintRoughness:   0.26,
			paintMetallic:    0.22,
			rimRoughness:     0.30,
			rimMetallic:      0.42,
		}
	case "tracked":
		return mtrctPresetDefaults{
			length:           6.20,
			width:            3.10,
			height:           3.50,
			rearWheelRadius:  0.78,
			frontWheelRadius: 0.78,
			paintHex:         "#b8241c",
			rimHex:           "#c6cbd0",
			tireHex:          "#1a1c1f",
			glassHex:         "#162630",
			lightHex:         "#f5f9ff",
			paintRoughness:   0.26,
			paintMetallic:    0.24,
			rimRoughness:     0.26,
			rimMetallic:      0.78,
		}
	case "loader":
		return mtrctPresetDefaults{
			length:           5.20,
			width:            2.35,
			height:           2.90,
			rearWheelRadius:  0.85,
			frontWheelRadius: 0.52,
			paintHex:         "#2f6f2c",
			rimHex:           "#e5b822",
			tireHex:          "#1c1e21",
			glassHex:         "#1a2c36",
			lightHex:         "#fff2c6",
			paintRoughness:   0.28,
			paintMetallic:    0.22,
			rimRoughness:     0.30,
			rimMetallic:      0.40,
		}
	default: // farm
		return mtrctPresetDefaults{
			length:           4.40,
			width:            2.30,
			height:           2.85,
			rearWheelRadius:  0.85,
			frontWheelRadius: 0.52,
			paintHex:         "#2f6f2c",
			rimHex:           "#e5b822",
			tireHex:          "#1c1e21",
			glassHex:         "#1a2c36",
			lightHex:         "#fff2c6",
			paintRoughness:   0.28,
			paintMetallic:    0.22,
			rimRoughness:     0.30,
			rimMetallic:      0.40,
		}
	}
}

type mtrctNormalizedOpts struct {
	preset           string
	length           float64
	width            float64
	height           float64
	rearWheelRadius  float64
	frontWheelRadius float64
	cab              bool
	loaderLift       float64
	segments         int
	seed             int64
	paintColor       [3]float64
	rimColor         [3]float64
	tireColor        [3]float64
	glassColor       [3]float64
	lightColor       [3]float64
	beaconColor      [3]float64
	defaults         mtrctPresetDefaults
}

func mtrctNormalizeOptions(opts MeshTractorOptions) (mtrctNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mtrctDefaultPreset
	}
	switch preset {
	case "farm", "vintage", "articulated", "tracked", "loader":
	default:
		return mtrctNormalizedOpts{}, fmt.Errorf("gen mesh tractor: unsupported preset %q (want farm, vintage, articulated, tracked, or loader)", opts.Preset)
	}

	def := mtrctDefaultsForPreset(preset)

	resolveDim := func(name string, v, fallback float64) (float64, error) {
		if !mtrctIsFinite(v) || v < 0 {
			return 0, fmt.Errorf("gen mesh tractor: %s must be finite and >= 0, got %v", name, v)
		}
		if v == 0 {
			return fallback, nil
		}
		return v, nil
	}

	length, err := resolveDim("length", opts.Length, def.length)
	if err != nil {
		return mtrctNormalizedOpts{}, err
	}
	width, err := resolveDim("width", opts.Width, def.width)
	if err != nil {
		return mtrctNormalizedOpts{}, err
	}
	height, err := resolveDim("height", opts.Height, def.height)
	if err != nil {
		return mtrctNormalizedOpts{}, err
	}
	rearR, err := resolveDim("rear-wheel-radius", opts.RearWheelRadius, def.rearWheelRadius)
	if err != nil {
		return mtrctNormalizedOpts{}, err
	}
	frontR, err := resolveDim("front-wheel-radius", opts.FrontWheelRadius, def.frontWheelRadius)
	if err != nil {
		return mtrctNormalizedOpts{}, err
	}

	if !mtrctIsFinite(opts.LoaderLift) || opts.LoaderLift < 0 || opts.LoaderLift > 1 {
		return mtrctNormalizedOpts{}, fmt.Errorf("gen mesh tractor: loader-lift must be in [0, 1], got %v", opts.LoaderLift)
	}
	if opts.Segments < mtrctMinSegments || opts.Segments > mtrctMaxSegments {
		return mtrctNormalizedOpts{}, fmt.Errorf("gen mesh tractor: segments must be in [%d, %d], got %d", mtrctMinSegments, mtrctMaxSegments, opts.Segments)
	}

	parseColor := func(name, raw, fallback string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = fallback
		}
		c, perr := mtrctParseHexRGBLinear(s)
		if perr != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", name, perr)
		}
		return c, nil
	}

	paintCol, err := parseColor("paint-color", opts.PaintColor, def.paintHex)
	if err != nil {
		return mtrctNormalizedOpts{}, err
	}
	rimCol, err := parseColor("rim-color", opts.RimColor, def.rimHex)
	if err != nil {
		return mtrctNormalizedOpts{}, err
	}
	tireCol, err := parseColor("tire-color", opts.TireColor, def.tireHex)
	if err != nil {
		return mtrctNormalizedOpts{}, err
	}
	glassCol, err := parseColor("glass-color", opts.GlassColor, def.glassHex)
	if err != nil {
		return mtrctNormalizedOpts{}, err
	}
	lightCol, err := parseColor("light-color", opts.LightColor, def.lightHex)
	if err != nil {
		return mtrctNormalizedOpts{}, err
	}
	beaconCol, err := mtrctParseHexRGBLinear(mtrctBeaconHex)
	if err != nil {
		return mtrctNormalizedOpts{}, fmt.Errorf("gen mesh tractor: beacon-color: %w", err)
	}

	return mtrctNormalizedOpts{
		preset:           preset,
		length:           length,
		width:            width,
		height:           height,
		rearWheelRadius:  rearR,
		frontWheelRadius: frontR,
		cab:              opts.Cab,
		loaderLift:       opts.LoaderLift,
		segments:         opts.Segments,
		seed:             opts.Seed,
		paintColor:       paintCol,
		rimColor:         rimCol,
		tireColor:        tireCol,
		glassColor:       glassCol,
		lightColor:       lightCol,
		beaconColor:      beaconCol,
		defaults:         def,
	}, nil
}

// BuildMeshTractor constructs a deterministic procedural multi-material agricultural tractor model.
func BuildMeshTractor(opts MeshTractorOptions) (*scenemodel.Built, MeshTractorReport, error) {
	cfg, err := mtrctNormalizeOptions(opts)
	if err != nil {
		return nil, MeshTractorReport{}, err
	}

	paint := &mtrctSubmesh{}
	rim := &mtrctSubmesh{}
	tire := &mtrctSubmesh{}
	glass := &mtrctSubmesh{}
	light := &mtrctSubmesh{}
	beacon := &mtrctSubmesh{}
	rng := mtrctNewRNG(cfg.seed)

	switch cfg.preset {
	case "farm":
		mtrctBuildFarm(cfg, rng, paint, rim, tire, glass, light, beacon)
	case "vintage":
		mtrctBuildVintage(cfg, rng, paint, rim, tire, glass, light, beacon)
	case "articulated":
		mtrctBuildArticulated(cfg, rng, paint, rim, tire, glass, light, beacon)
	case "tracked":
		mtrctBuildTracked(cfg, rng, paint, rim, tire, glass, light, beacon)
	case "loader":
		mtrctBuildLoader(cfg, rng, paint, rim, tire, glass, light, beacon)
	}

	// Ground cleanly at Y = 0.
	all := []*mtrctSubmesh{paint, rim, tire, glass, light, beacon}
	minY := math.Inf(1)
	for _, m := range all {
		for _, p := range m.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		return nil, MeshTractorReport{}, fmt.Errorf("gen mesh tractor: preset %q produced no geometry", cfg.preset)
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, m := range all {
			for i := range m.positions {
				m.positions[i].Y += shift
			}
		}
	}

	type mtrctSlot struct {
		name string
		mesh *mtrctSubmesh
		mat  scenemodel.Material
	}

	slots := []mtrctSlot{
		{
			name: "tractor_paint",
			mesh: paint,
			mat: scenemodel.Material{
				Name: "tractor_paint",
				BaseColor: math3d.Vec4{
					X: float32(cfg.paintColor[0]),
					Y: float32(cfg.paintColor[1]),
					Z: float32(cfg.paintColor[2]),
					W: 1.0,
				},
				Roughness: cfg.defaults.paintRoughness,
				Metallic:  cfg.defaults.paintMetallic,
			},
		},
		{
			name: "tractor_rim",
			mesh: rim,
			mat: scenemodel.Material{
				Name: "tractor_rim",
				BaseColor: math3d.Vec4{
					X: float32(cfg.rimColor[0]),
					Y: float32(cfg.rimColor[1]),
					Z: float32(cfg.rimColor[2]),
					W: 1.0,
				},
				Roughness: cfg.defaults.rimRoughness,
				Metallic:  cfg.defaults.rimMetallic,
			},
		},
		{
			name: "tractor_tire",
			mesh: tire,
			mat: scenemodel.Material{
				Name:        "tractor_tire",
				DoubleSided: true,
				BaseColor: math3d.Vec4{
					X: float32(cfg.tireColor[0]),
					Y: float32(cfg.tireColor[1]),
					Z: float32(cfg.tireColor[2]),
					W: 1.0,
				},
				Roughness: 0.78,
				Metallic:  0.12,
			},
		},
		{
			name: "tractor_glass",
			mesh: glass,
			mat: scenemodel.Material{
				Name: "tractor_glass",
				BaseColor: math3d.Vec4{
					X: float32(cfg.glassColor[0]),
					Y: float32(cfg.glassColor[1]),
					Z: float32(cfg.glassColor[2]),
					W: 1.0,
				},
				Roughness: 0.06,
				Metallic:  0.18,
			},
		},
		{
			name: "tractor_light",
			mesh: light,
			mat: scenemodel.Material{
				Name: "tractor_light",
				BaseColor: math3d.Vec4{
					X: float32(cfg.lightColor[0]),
					Y: float32(cfg.lightColor[1]),
					Z: float32(cfg.lightColor[2]),
					W: 1.0,
				},
				Roughness: 0.12,
				Metallic:  0.05,
				Emissive: math3d.Vec3{
					X: float32(cfg.lightColor[0]) * 2.2,
					Y: float32(cfg.lightColor[1]) * 2.2,
					Z: float32(cfg.lightColor[2]) * 2.2,
				},
			},
		},
		{
			name: "tractor_beacon",
			mesh: beacon,
			mat: scenemodel.Material{
				Name: "tractor_beacon",
				BaseColor: math3d.Vec4{
					X: float32(cfg.beaconColor[0]),
					Y: float32(cfg.beaconColor[1]),
					Z: float32(cfg.beaconColor[2]),
					W: 1.0,
				},
				Roughness: 0.14,
				Metallic:  0.05,
				Emissive: math3d.Vec3{
					X: float32(cfg.beaconColor[0]) * 2.6,
					Y: float32(cfg.beaconColor[1]) * 2.6,
					Z: float32(cfg.beaconColor[2]) * 2.6,
				},
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var nextID uint32
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		for _, v := range sl.mesh.positions {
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
		matNames = append(matNames, sl.name)
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   authorwinding.FaceOutward(sl.mesh.positions, sl.mesh.normals, sl.mesh.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("tractor")
	if err := root.AddChild(node); err != nil {
		return nil, MeshTractorReport{}, fmt.Errorf("gen mesh tractor: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"tractor": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "tractor",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshTractorReport{
		Preset:           cfg.preset,
		Length:           cfg.length,
		Width:            cfg.width,
		Height:           cfg.height,
		RearWheelRadius:  cfg.rearWheelRadius,
		FrontWheelRadius: cfg.frontWheelRadius,
		Cab:              cfg.cab,
		LoaderLift:       cfg.loaderLift,
		Segments:         cfg.segments,
		Seed:             cfg.seed,
		Materials:        matNames,
		Vertices:         totalVerts,
		Triangles:        totalTris,
		Submeshes:        len(parts),
		BoundsMin:        mtrctCleanVec3(bMin),
		BoundsMax:        mtrctCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshTractorGLB generates a procedural tractor GLB and writes it atomically to outPath.
func WriteMeshTractorGLB(outPath string, opts MeshTractorOptions) (MeshTractorReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshTractorReport{}, errors.New("gen mesh tractor: output path is required")
	}

	built, rep, err := BuildMeshTractor(opts)
	if err != nil {
		return MeshTractorReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshTractorReport{}, fmt.Errorf("gen mesh tractor: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshTractorReport{}, fmt.Errorf("gen mesh tractor: mkdir: %w", err)
	}
	if err := mtrctWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshTractorReport{}, fmt.Errorf("gen mesh tractor: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mtrctSubmesh accumulates indexed triangles with unit outward normals and UVs.
type mtrctSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mtrctSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mtrctNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mtrctSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mtrctSubmesh) AddQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

type mtrctVec3 struct {
	x, y, z float64
}

func mtrctAdd(a, b mtrctVec3) mtrctVec3 { return mtrctVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mtrctSub(a, b mtrctVec3) mtrctVec3 { return mtrctVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mtrctScale(a mtrctVec3, s float64) mtrctVec3 { return mtrctVec3{a.x * s, a.y * s, a.z * s} }

func mtrctCross(a, b mtrctVec3) mtrctVec3 {
	return mtrctVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mtrctUnit(a mtrctVec3) mtrctVec3 {
	nx, ny, nz := mtrctNormalize3(a.x, a.y, a.z)
	return mtrctVec3{nx, ny, nz}
}

func mtrctOrthoBasis(axis mtrctVec3) (mtrctVec3, mtrctVec3, mtrctVec3) {
	w := mtrctUnit(axis)
	ref := mtrctVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mtrctVec3{1, 0, 0}
	}
	u := mtrctUnit(mtrctCross(ref, w))
	v := mtrctUnit(mtrctCross(w, u))
	return u, v, w
}

// mtrctAddBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mtrctAddBox(m *mtrctSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mtrctAddBoxOriented(m,
		mtrctVec3{cx, cy, cz},
		mtrctVec3{1, 0, 0},
		mtrctVec3{0, 1, 0},
		mtrctVec3{0, 0, 1},
		sx, sy, sz)
}

// mtrctAddBoxOriented adds an oriented box with local orthonormal axes (xAxis, yAxis, zAxis) and dimensions (sx, sy, sz).
func mtrctAddBoxOriented(m *mtrctSubmesh, center, xAxis, yAxis, zAxis mtrctVec3, sx, sy, sz float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	ux := mtrctUnit(xAxis)
	uy := mtrctUnit(yAxis)
	uz := mtrctUnit(zAxis)
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5

	pt := func(fx, fy, fz float64) mtrctVec3 {
		return mtrctAdd(center, mtrctAdd(mtrctScale(ux, fx*hx), mtrctAdd(mtrctScale(uy, fy*hy), mtrctScale(uz, fz*hz))))
	}

	addFace := func(p0, p1, p2, p3, n mtrctVec3) {
		v0 := m.AddVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
		v1 := m.AddVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 1, 0)
		v2 := m.AddVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, 1, 1)
		v3 := m.AddVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, 0, 1)
		m.AddQuad(v0, v1, v2, v3)
	}

	// +Z (front)
	addFace(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), uz)
	// -Z (rear)
	addFace(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mtrctScale(uz, -1))
	// +X (right)
	addFace(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), ux)
	// -X (left)
	addFace(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mtrctScale(ux, -1))
	// +Y (top)
	addFace(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), uy)
	// -Y (bottom)
	addFace(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mtrctScale(uy, -1))
}

// mtrctAddBeam adds a rectangular strut connecting p0 -> p1 with cross-section (width, height).
func mtrctAddBeam(m *mtrctSubmesh, p0, p1 mtrctVec3, width, height float64) {
	axis := mtrctSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 {
		return
	}
	zAxis := mtrctScale(axis, 1.0/length)
	ref := mtrctVec3{0, 1, 0}
	if math.Abs(zAxis.y) > 0.92 {
		ref = mtrctVec3{1, 0, 0}
	}
	xAxis := mtrctUnit(mtrctCross(ref, zAxis))
	yAxis := mtrctUnit(mtrctCross(zAxis, xAxis))
	center := mtrctScale(mtrctAdd(p0, p1), 0.5)
	mtrctAddBoxOriented(m, center, xAxis, yAxis, zAxis, width, height, length)
}

// mtrctAddCylinderOriented adds a frustum or polygonal cylinder along p0 -> p1 with outward normals and UVs.
func mtrctAddCylinderOriented(m *mtrctSubmesh, p0, p1 mtrctVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mtrctSub(p1, p0)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mtrctOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mtrctVec3, rad, angle float64) mtrctVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mtrctAdd(base, mtrctAdd(mtrctScale(uAxis, rad*c), mtrctScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mtrctVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mtrctAdd(mtrctScale(uAxis, c), mtrctScale(vAxis, s))
		return mtrctUnit(mtrctAdd(mtrctScale(radDir, nr), mtrctScale(wAxis, nw)))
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
			m.AddQuad(va, vb, vc, vd)
		} else {
			n0 := ringNorm(t0)
			n1 := ringNorm(t1)
			va := m.AddVertex(a.x, a.y, a.z, n0.x, n0.y, n0.z, u0, 0)
			vb := m.AddVertex(b.x, b.y, b.z, n1.x, n1.y, n1.z, u1, 0)
			vc := m.AddVertex(c.x, c.y, c.z, n1.x, n1.y, n1.z, u1, 1)
			vd := m.AddVertex(d.x, d.y, d.z, n0.x, n0.y, n0.z, u0, 1)
			m.AddQuad(va, vb, vc, vd)
		}
	}

	if capStart && r0 > 1e-6 {
		nStart := mtrctScale(wAxis, -1)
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

// mtrctAddTorusOriented builds a closed torus centered at center with normal along axis.
func mtrctAddTorusOriented(m *mtrctSubmesh, center, axis mtrctVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	uAxis, vAxis, wAxis := mtrctOrthoBasis(axis)

	ringPtNorm := func(a, b float64) (mtrctVec3, mtrctVec3) {
		ca, sa := math.Cos(a), math.Sin(a)
		cb, sb := math.Cos(b), math.Sin(b)
		radDir := mtrctAdd(mtrctScale(uAxis, ca), mtrctScale(vAxis, sa))
		n := mtrctUnit(mtrctAdd(mtrctScale(radDir, cb), mtrctScale(wAxis, sb)))
		p := mtrctAdd(center, mtrctAdd(mtrctScale(radDir, majorR+minorR*cb), mtrctScale(wAxis, minorR*sb)))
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
			m.AddQuad(va, vb, vc, vd)
		}
	}
}

// mtrctAddTractorWheel builds a deep-lugged agricultural tractor tire with recessed metallic rim dish and hub bolts.
// The wheel axle runs along X, centered at (cx, cy, cz), with outer radius R (bottom touches cy - R).
func mtrctAddTractorWheel(tire, rim *mtrctSubmesh, cx, cy, cz, radius, width float64, segments, lugCount int, lugPhase float64, outSign float64) {
	if radius <= 1e-4 || width <= 1e-4 {
		return
	}
	halfW := width * 0.5
	lugHeight := radius * 0.068
	carcassR := radius - lugHeight
	rimR := carcassR * 0.56
	shoulderW := width * 0.14

	// Tire carcass: beveled outer tread + rounded sidewalls along X.
	xL := cx - halfW
	xR := cx + halfW
	xSL := xL + shoulderW
	xSR := xR - shoulderW

	// Outer tread band.
	mtrctAddCylinderOriented(tire, mtrctVec3{xSL, cy, cz}, mtrctVec3{xSR, cy, cz}, carcassR, carcassR, segments, 0, false, false, false)
	// Left and right tapered tire shoulders.
	mtrctAddCylinderOriented(tire, mtrctVec3{xL, cy, cz}, mtrctVec3{xSL, cy, cz}, carcassR*0.90, carcassR, segments, 0, false, false, false)
	mtrctAddCylinderOriented(tire, mtrctVec3{xSR, cy, cz}, mtrctVec3{xR, cy, cz}, carcassR, carcassR*0.90, segments, 0, false, false, false)
	// Sidewall inner bands down to rim lip.
	mtrctAddCylinderOriented(tire, mtrctVec3{xL + width*0.04, cy, cz}, mtrctVec3{xL, cy, cz}, rimR*1.04, carcassR*0.90, segments, 0, false, true, false)
	mtrctAddCylinderOriented(tire, mtrctVec3{xR, cy, cz}, mtrctVec3{xR - width*0.04, cy, cz}, carcassR*0.90, rimR*1.04, segments, 0, false, false, true)

	// Alternating herringbone / chevron agricultural tread lugs.
	if lugCount < 8 {
		lugCount = 8
	}
	lugThick := (2.0 * math.Pi * carcassR / float64(lugCount)) * 0.28
	lugLen := width * 0.48
	lugRadCenter := carcassR + lugHeight*0.42
	chevronAngle := 0.42 // ~24 deg herringbone chevron

	for i := 0; i < lugCount; i++ {
		theta := lugPhase + 2.0*math.Pi*float64(i)/float64(lugCount)
		// Left half lug and right half lug staggered by half pitch.
		for _, side := range []float64{-1, 1} {
			ang := theta
			if side > 0 {
				ang += math.Pi / float64(lugCount)
			}
			c, s := math.Cos(ang), math.Sin(ang)
			radDir := mtrctVec3{0, c, s}
			tanDir := mtrctVec3{0, -s, c}

			// Chevron direction tilted across tire width.
			ca, sa := math.Cos(chevronAngle), math.Sin(chevronAngle)
			lugAxisX := mtrctUnit(mtrctAdd(mtrctScale(mtrctVec3{1, 0, 0}, ca), mtrctScale(tanDir, side*sa)))
			lugAxisZ := mtrctUnit(mtrctCross(lugAxisX, radDir))

			center := mtrctVec3{
				x: cx + side*width*0.21,
				y: cy + radDir.y*lugRadCenter,
				z: cz + radDir.z*lugRadCenter,
			}
			mtrctAddBoxOriented(tire, center, lugAxisX, radDir, lugAxisZ, lugLen, lugHeight, lugThick)
		}
	}

	// Metallic wheel rim barrel, recessed dish, central hub, and lug bolts.
	rimSegs := segments
	if rimSegs > 24 {
		rimSegs = 24
	}
	mtrctAddCylinderOriented(rim, mtrctVec3{xL + width*0.06, cy, cz}, mtrctVec3{xR - width*0.06, cy, cz}, rimR, rimR, rimSegs, 0, false, true, true)
	// Outer rim flange lip on the outward-facing side.
	lipX0 := cx + outSign*(halfW-width*0.14)
	lipX1 := cx + outSign*(halfW-width*0.03)
	mtrctAddCylinderOriented(rim, mtrctVec3{lipX0, cy, cz}, mtrctVec3{lipX1, cy, cz}, rimR*0.76, rimR*1.04, rimSegs, 0, false, true, true)
	// Central planetary hub cap.
	hubX0 := cx + outSign*(halfW-width*0.20)
	hubX1 := cx + outSign*(halfW+width*0.02)
	mtrctAddCylinderOriented(rim, mtrctVec3{hubX0, cy, cz}, mtrctVec3{hubX1, cy, cz}, rimR*0.34, rimR*0.28, 12, 0, false, true, true)

	// Lug bolts around hub circle.
	boltRingR := rimR * 0.56
	boltR := rimR * 0.055
	boltX0 := cx + outSign*(halfW-width*0.13)
	boltX1 := cx + outSign*(halfW-width*0.05)
	for b := 0; b < 6; b++ {
		ba := 2.0 * math.Pi * float64(b) / 6.0
		by := cy + boltRingR*math.Cos(ba)
		bz := cz + boltRingR*math.Sin(ba)
		mtrctAddCylinderOriented(tire, mtrctVec3{boltX0, by, bz}, mtrctVec3{boltX1, by, bz}, boltR, boltR, 6, ba, true, true, true)
	}
}

// mtrctAddTrackPod builds a triangular agricultural rubber-track pod (quad-trac caterpillar unit).
// Bottom of rubber track rests at Y = 0.
func mtrctAddTrackPod(tire, rim *mtrctSubmesh, cx, cz, podLen, podHeight, trackWidth float64, segments int, outSign float64) {
	beltThick := podHeight * 0.095
	idlerR := podHeight * 0.25
	driveR := podHeight * 0.28
	halfRun := podLen*0.5 - idlerR
	if halfRun < idlerR*0.8 {
		halfRun = idlerR * 0.8
	}

	idlerY := beltThick + idlerR
	driveY := podHeight - beltThick - driveR
	if driveY < idlerY+idlerR*0.7 {
		driveY = idlerY + idlerR*0.7
	}

	rollerSegs := segments
	if rollerSegs > 20 {
		rollerSegs = 20
	}
	wInner := trackWidth * 0.84
	x0 := cx - wInner*0.5
	x1 := cx + wInner*0.5

	// Top drive sprocket wheel + toothed rim hub.
	mtrctAddCylinderOriented(rim, mtrctVec3{x0, driveY, cz}, mtrctVec3{x1, driveY, cz}, driveR, driveR, rollerSegs, 0, false, true, true)
	mtrctAddCylinderOriented(tire,
		mtrctVec3{cx + outSign*wInner*0.42, driveY, cz},
		mtrctVec3{cx + outSign*(wInner*0.56), driveY, cz},
		driveR*0.44, driveR*0.38, 10, 0, false, true, true)

	// Front and rear idler wheels.
	for _, zOff := range []float64{-halfRun, halfRun} {
		mtrctAddCylinderOriented(rim, mtrctVec3{x0, idlerY, cz + zOff}, mtrctVec3{x1, idlerY, cz + zOff}, idlerR, idlerR, rollerSegs, 0, false, true, true)
		mtrctAddCylinderOriented(tire, mtrctVec3{x0 - trackWidth*0.03, idlerY, cz + zOff}, mtrctVec3{x1 + trackWidth*0.03, idlerY, cz + zOff}, idlerR*0.42, idlerR*0.42, 10, 0, false, true, true)
	}

	// Three lower bogie support rollers between front and rear idlers.
	bogieR := idlerR * 0.62
	bogieY := beltThick + bogieR
	for i := -1; i <= 1; i++ {
		bz := cz + float64(i)*halfRun*0.48
		mtrctAddCylinderOriented(rim, mtrctVec3{x0, bogieY, bz}, mtrctVec3{x1, bogieY, bz}, bogieR, bogieR, 12, 0, false, true, true)
	}

	// Triangular structural track frame beam.
	mtrctAddBox(tire, cx, idlerY+idlerR*0.18, cz, trackWidth*0.42, idlerR*0.55, halfRun*1.9)
	mtrctAddBeam(tire, mtrctVec3{cx, idlerY, cz - halfRun*0.65}, mtrctVec3{cx, driveY, cz}, trackWidth*0.36, idlerR*0.48)
	mtrctAddBeam(tire, mtrctVec3{cx, idlerY, cz + halfRun*0.65}, mtrctVec3{cx, driveY, cz}, trackWidth*0.36, idlerR*0.48)

	// Continuous thick rubber track belt around the 3-point triangle.
	// Bottom flat run (grounded at Y = 0).
	mtrctAddBox(tire, cx, beltThick*0.5, cz, trackWidth, beltThick, halfRun*2.0+idlerR*0.6)
	// Front ascending run (from front idler outer edge up to top drive sprocket).
	pFrontBot := mtrctVec3{cx, idlerY + idlerR*0.45, cz + halfRun + idlerR*0.75}
	pTopFront := mtrctVec3{cx, driveY + driveR*0.75, cz + driveR*0.65}
	mtrctAddBeam(tire, pFrontBot, pTopFront, trackWidth, beltThick)
	// Rear descending run.
	pRearBot := mtrctVec3{cx, idlerY + idlerR*0.45, cz - halfRun - idlerR*0.75}
	pTopRear := mtrctVec3{cx, driveY + driveR*0.75, cz - driveR*0.65}
	mtrctAddBeam(tire, pRearBot, pTopRear, trackWidth, beltThick)
	// Curved rubber wraps over top sprocket and front/rear idlers.
	mtrctAddCylinderOriented(tire, mtrctVec3{cx - trackWidth*0.5, driveY, cz}, mtrctVec3{cx + trackWidth*0.5, driveY, cz}, driveR+beltThick, driveR+beltThick, rollerSegs, 0, false, false, false)
	mtrctAddCylinderOriented(tire, mtrctVec3{cx - trackWidth*0.5, idlerY, cz + halfRun}, mtrctVec3{cx + trackWidth*0.5, idlerY, cz + halfRun}, idlerR+beltThick, idlerR+beltThick, rollerSegs, 0, false, false, false)
	mtrctAddCylinderOriented(tire, mtrctVec3{cx - trackWidth*0.5, idlerY, cz - halfRun}, mtrctVec3{cx + trackWidth*0.5, idlerY, cz - halfRun}, idlerR+beltThick, idlerR+beltThick, rollerSegs, 0, false, false, false)

	// Grouser cleats along the bottom and angled runs.
	cleatH := beltThick * 0.45
	cleatT := podLen * 0.032
	cleatCount := 9
	for i := 0; i < cleatCount; i++ {
		t := float64(i) / float64(cleatCount-1)
		gz := cz - halfRun + t*2.0*halfRun
		mtrctAddBox(tire, cx, cleatH*0.5, gz, trackWidth*1.02, cleatH, cleatT)
	}
	for _, pair := range [][2]mtrctVec3{{pFrontBot, pTopFront}, {pRearBot, pTopRear}} {
		dir := mtrctSub(pair[1], pair[0])
		runLen := math.Sqrt(dir.x*dir.x + dir.y*dir.y + dir.z*dir.z)
		if runLen < 1e-6 {
			continue
		}
		zAx := mtrctScale(dir, 1.0/runLen)
		xAx := mtrctVec3{1, 0, 0}
		yAx := mtrctUnit(mtrctCross(zAx, xAx))
		if yAx.y < 0 {
			yAx = mtrctScale(yAx, -1)
		}
		for i := 1; i <= 5; i++ {
			t := float64(i) / 6.0
			p := mtrctAdd(pair[0], mtrctScale(dir, t))
			p = mtrctAdd(p, mtrctScale(yAx, beltThick*0.55))
			mtrctAddBoxOriented(tire, p, xAx, yAx, zAx, trackWidth*1.02, cleatH, cleatT)
		}
	}
}

// mtrctAddEngineHood builds a sculpted rounded tractor engine hood with side louver vents,
// front radiator grille, and twin recessed headlights.
func mtrctAddEngineHood(paint, rim, tire, light *mtrctSubmesh, yBot, yTop, zRear, zFront, widthRear, widthFront float64, louverCount int) {
	hoodLen := zFront - zRear
	hoodH := yTop - yBot
	if hoodLen <= 1e-4 || hoodH <= 1e-4 {
		return
	}

	// Main lower hood body (slightly tapered toward front).
	zMid := 0.5 * (zRear + zFront)
	yMid := yBot + hoodH*0.44
	avgW := 0.5 * (widthRear + widthFront)
	mtrctAddBox(paint, 0, yMid, zMid, avgW, hoodH*0.82, hoodLen*0.96)

	// Rounded upper hood crown (layered beveled top ridge).
	mtrctAddBox(paint, 0, yTop-hoodH*0.12, zMid-hoodLen*0.01, avgW*0.84, hoodH*0.18, hoodLen*0.94)
	mtrctAddBox(paint, 0, yTop-hoodH*0.03, zMid-hoodLen*0.02, avgW*0.58, hoodH*0.09, hoodLen*0.90)

	// Sloped nose cap at front.
	noseCenter := mtrctVec3{0, yTop - hoodH*0.14, zFront - hoodLen*0.04}
	mtrctAddBoxOriented(paint, noseCenter,
		mtrctVec3{1, 0, 0},
		mtrctUnit(mtrctVec3{0, 0.92, 0.39}),
		mtrctUnit(mtrctVec3{0, -0.39, 0.92}),
		widthFront*0.94, hoodH*0.24, hoodLen*0.16)

	// Front radiator grille surround and horizontal slat bars.
	grilleH := hoodH * 0.62
	grilleW := widthFront * 0.78
	grilleY := yBot + hoodH*0.44
	mtrctAddBox(tire, 0, grilleY, zFront-0.01, grilleW, grilleH, 0.06)
	slatCount := 6
	for i := 0; i < slatCount; i++ {
		t := (float64(i) + 0.5) / float64(slatCount)
		sy := (grilleY - grilleH*0.45) + t*grilleH*0.90
		mtrctAddBox(rim, 0, sy, zFront+0.025, grilleW*0.92, grilleH*0.055, 0.03)
	}
	// Vertical grille trim bars.
	for _, side := range []float64{-1, 1} {
		mtrctAddBox(rim, side*grilleW*0.48, grilleY, zFront+0.02, grilleW*0.05, grilleH*1.02, 0.035)
	}

	// Side louver cooling vents along both sides of the hood.
	if louverCount > 0 {
		ventLen := hoodLen * 0.52
		ventZ0 := zRear + hoodLen*0.22
		for _, side := range []float64{-1, 1} {
			vx := side * (avgW*0.5 + 0.012)
			for i := 0; i < louverCount; i++ {
				t := float64(i) / float64(louverCount)
				vy := yBot + hoodH*0.28 + t*hoodH*0.42
				mtrctAddBox(tire, vx, vy, ventZ0+ventLen*0.5, 0.025, hoodH*0.032, ventLen)
			}
		}
	}

	// Twin front work headlights embedded in the upper front fascia.
	hlY := yBot + hoodH*0.74
	hlX := widthFront * 0.34
	for _, side := range []float64{-1, 1} {
		mtrctAddBox(tire, side*hlX, hlY, zFront+0.01, widthFront*0.22, hoodH*0.14, 0.06)
		mtrctAddBox(light, side*hlX, hlY, zFront+0.042, widthFront*0.18, hoodH*0.10, 0.02)
	}
}

// mtrctAddExhaustStack builds a vertical exhaust muffler and curved-tip stack pipe.
func mtrctAddExhaustStack(tire, rim *mtrctSubmesh, x, yBase, z, totalH, pipeR float64, segments int) {
	if totalH <= 0.1 {
		return
	}
	segs := segments
	if segs > 16 {
		segs = 16
	}
	// Lower manifold elbow + muffler canister.
	mtrctAddCylinderOriented(tire, mtrctVec3{x, yBase, z}, mtrctVec3{x, yBase + totalH*0.22, z}, pipeR*0.95, pipeR*0.95, segs, 0, false, true, true)
	mtrctAddCylinderOriented(tire, mtrctVec3{x, yBase + totalH*0.20, z}, mtrctVec3{x, yBase + totalH*0.62, z}, pipeR*1.65, pipeR*1.65, segs, 0, false, true, true)
	// Metallic perforated heat shield collar around muffler.
	mtrctAddCylinderOriented(rim, mtrctVec3{x, yBase + totalH*0.26, z}, mtrctVec3{x, yBase + totalH*0.56, z}, pipeR*1.82, pipeR*1.82, segs, 0, false, true, true)
	// Upper tailpipe + angled exhaust tip.
	mtrctAddCylinderOriented(tire, mtrctVec3{x, yBase + totalH*0.60, z}, mtrctVec3{x, yBase + totalH*0.92, z}, pipeR*0.88, pipeR*0.88, segs, 0, false, true, true)
	mtrctAddCylinderOriented(tire, mtrctVec3{x, yBase + totalH*0.90, z}, mtrctVec3{x + pipeR*1.6, yBase + totalH, z - pipeR*0.6}, pipeR*0.86, pipeR*0.80, segs, 0, false, true, true)
}

// mtrctAddCab builds a glazed elevated operator cab with tapered pillars, panoramic tinted glass,
// overhanging roof cap, work-light pods, amber beacon, mirrors, interior seat & steering wheel, and boarding steps.
func mtrctAddCab(paint, rim, tire, glass, light, beacon *mtrctSubmesh, baseY, zCenter, cabW, cabH, cabL float64, segments int, hasBeacon bool) {
	if cabH <= 0.3 || cabW <= 0.3 {
		return
	}
	floorH := cabH * 0.08
	roofH := cabH * 0.11
	pillarH := cabH - floorH - roofH
	yFloor := baseY + floorH*0.5
	yPillarsBot := baseY + floorH
	yPillarsTop := yPillarsBot + pillarH
	yRoof := yPillarsTop + roofH*0.5

	// Cab floor platform and lower waist kick-panel.
	mtrctAddBox(tire, 0, yFloor, zCenter, cabW*1.02, floorH, cabL*1.02)
	mtrctAddBox(paint, 0, yPillarsBot+pillarH*0.10, zCenter, cabW*0.98, pillarH*0.20, cabL*0.98)

	// Four tapered corner cab pillars.
	pillarT := cabW * 0.075
	topTaper := 0.90
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			p0 := mtrctVec3{sx * (cabW*0.5 - pillarT*0.5), yPillarsBot, zCenter + sz*(cabL*0.5-pillarT*0.5)}
			p1 := mtrctVec3{sx * (cabW*0.5*topTaper - pillarT*0.5), yPillarsTop, zCenter + sz*(cabL*0.5*topTaper-pillarT*0.5)}
			mtrctAddBeam(tire, p0, p1, pillarT, pillarT)
		}
	}

	// Panoramic tinted glass panels (front, rear, left, right) tilted to match pillar taper.
	glassMidY := yPillarsBot + pillarH*0.56
	glassH := pillarH * 0.78
	avgW := cabW * 0.93
	avgL := cabL * 0.93
	glassThick := 0.03

	// Front & rear windows.
	tiltZ := math.Atan2((cabL*(1-topTaper))*0.5, pillarH)
	for _, sz := range []float64{-1, 1} {
		cz := zCenter + sz*avgL*0.50
		ang := -sz * tiltZ
		yAx := mtrctUnit(mtrctVec3{0, math.Cos(ang), math.Sin(ang)})
		zAx := mtrctUnit(mtrctVec3{0, -math.Sin(ang), math.Cos(ang)})
		mtrctAddBoxOriented(glass, mtrctVec3{0, glassMidY, cz}, mtrctVec3{1, 0, 0}, yAx, zAx, avgW*0.86, glassH, glassThick)
	}
	// Left & right side windows.
	tiltX := math.Atan2((cabW*(1-topTaper))*0.5, pillarH)
	for _, sx := range []float64{-1, 1} {
		cx := sx * avgW * 0.50
		ang := -sx * tiltX
		yAx := mtrctUnit(mtrctVec3{math.Sin(ang), math.Cos(ang), 0})
		xAx := mtrctUnit(mtrctVec3{math.Cos(ang), -math.Sin(ang), 0})
		mtrctAddBoxOriented(glass, mtrctVec3{cx, glassMidY, zCenter}, xAx, yAx, mtrctVec3{0, 0, 1}, glassThick, glassH, avgL*0.86)
	}

	// Sculpted overhanging roof cap.
	roofW := cabW * 1.04
	roofL := cabL * 1.08
	mtrctAddBox(paint, 0, yRoof, zCenter+cabL*0.02, roofW, roofH*0.72, roofL)
	mtrctAddBox(paint, 0, yRoof+roofH*0.42, zCenter+cabL*0.01, roofW*0.86, roofH*0.34, roofL*0.88)

	// Roof work-light bars (front & rear).
	for _, sz := range []float64{-1, 1} {
		lz := zCenter + cabL*0.02 + sz*(roofL*0.50+0.02)
		for _, sx := range []float64{-0.32, 0.32} {
			mtrctAddBox(tire, sx*roofW, yRoof, lz, roofW*0.14, roofH*0.42, 0.06)
			mtrctAddBox(light, sx*roofW, yRoof, lz+sz*0.032, roofW*0.11, roofH*0.28, 0.02)
		}
	}

	// Amber rotating roof beacon on stalk.
	if hasBeacon {
		bx := -roofW * 0.34
		bz := zCenter - roofL*0.24
		bBase := yRoof + roofH*0.56
		mtrctAddCylinderOriented(tire, mtrctVec3{bx, bBase, bz}, mtrctVec3{bx, bBase + 0.07, bz}, 0.025, 0.025, 10, 0, false, true, true)
		mtrctAddCylinderOriented(beacon, mtrctVec3{bx, bBase + 0.07, bz}, mtrctVec3{bx, bBase + 0.21, bz}, 0.065, 0.055, 12, 0, false, true, true)
	}

	// Side rear-view mirrors on slim brackets.
	for _, sx := range []float64{-1, 1} {
		armStart := mtrctVec3{sx * cabW * 0.48, yPillarsTop - pillarH*0.18, zCenter + cabL*0.44}
		armEnd := mtrctVec3{sx * (cabW*0.5 + 0.24), yPillarsTop - pillarH*0.18, zCenter + cabL*0.52}
		mtrctAddBeam(tire, armStart, armEnd, 0.025, 0.025)
		mtrctAddBox(tire, armEnd.x, armEnd.y-0.06, armEnd.z, 0.05, 0.24, 0.14)
	}

	// Boarding steps on left side.
	stepX := -cabW*0.5 - 0.10
	for s := 0; s < 3; s++ {
		sy := baseY - 0.18 - float64(s)*0.22
		if sy < 0.25 {
			break
		}
		mtrctAddBox(tire, stepX, sy, zCenter+cabL*0.10, 0.18, 0.035, 0.34)
	}
	mtrctAddBeam(tire, mtrctVec3{stepX - 0.08, baseY, zCenter + cabL*0.26}, mtrctVec3{stepX - 0.08, math.Max(0.28, baseY-0.66), zCenter + cabL*0.26}, 0.03, 0.03)
	mtrctAddBeam(tire, mtrctVec3{stepX - 0.08, baseY, zCenter - cabL*0.06}, mtrctVec3{stepX - 0.08, math.Max(0.28, baseY-0.66), zCenter - cabL*0.06}, 0.03, 0.03)

	// Interior seat and steering wheel visible inside cab.
	mtrctAddSeatAndSteering(tire, rim, baseY+floorH, zCenter, cabW*0.42, segments)
}

// mtrctAddSeatAndSteering places an operator seat and angled steering column + torus steering wheel.
func mtrctAddSeatAndSteering(tire, rim *mtrctSubmesh, deckY, zCenter, seatW float64, segments int) {
	// Seat pedestal + cushion + backrest.
	mtrctAddBox(tire, 0, deckY+0.14, zCenter-0.14, seatW*0.42, 0.28, 0.24)
	mtrctAddBox(tire, 0, deckY+0.30, zCenter-0.10, seatW, 0.10, 0.42)
	mtrctAddBoxOriented(tire, mtrctVec3{0, deckY + 0.56, zCenter - 0.28},
		mtrctVec3{1, 0, 0},
		mtrctUnit(mtrctVec3{0, 0.96, -0.28}),
		mtrctUnit(mtrctVec3{0, 0.28, 0.96}),
		seatW*0.92, 0.46, 0.10)

	// Steering column and steering wheel.
	colBot := mtrctVec3{0, deckY + 0.06, zCenter + 0.38}
	colTop := mtrctVec3{0, deckY + 0.68, zCenter + 0.16}
	mtrctAddCylinderOriented(tire, colBot, colTop, 0.032, 0.026, 10, 0, false, true, true)

	wheelAxis := mtrctUnit(mtrctSub(colTop, colBot))
	wheelR := 0.20
	wSegs := segments
	if wSegs > 20 {
		wSegs = 20
	}
	mtrctAddTorusOriented(tire, colTop, wheelAxis, wheelR, 0.022, wSegs, 8)
	// Three spokes.
	uAx, vAx, _ := mtrctOrthoBasis(wheelAxis)
	for i := 0; i < 3; i++ {
		a := 2.0 * math.Pi * float64(i) / 3.0
		spokeEnd := mtrctAdd(colTop, mtrctAdd(mtrctScale(uAx, wheelR*math.Cos(a)), mtrctScale(vAx, wheelR*math.Sin(a))))
		mtrctAddCylinderOriented(rim, colTop, spokeEnd, 0.012, 0.012, 6, 0, false, true, true)
	}
}

// mtrctAddOpenStation builds an open operator station with optional ROPS two-post rollbar.
func mtrctAddOpenStation(paint, rim, tire *mtrctSubmesh, deckY, zCenter, width, ropsH float64, hasROPS bool, segments int) {
	// Steel footrest deck.
	mtrctAddBox(tire, 0, deckY-0.03, zCenter+0.05, width*0.85, 0.06, 0.85)
	mtrctAddSeatAndSteering(tire, rim, deckY, zCenter, width*0.44, segments)

	if hasROPS {
		barX := width * 0.46
		barZ := zCenter - 0.32
		topY := deckY + ropsH
		for _, sx := range []float64{-1, 1} {
			mtrctAddBox(tire, sx*barX, deckY+ropsH*0.5, barZ, 0.07, ropsH, 0.07)
		}
		mtrctAddBox(tire, 0, topY, barZ, barX*2.0+0.07, 0.07, 0.08)
		// Paint accent sun visor strip on ROPS top bar.
		mtrctAddBox(paint, 0, topY+0.045, barZ+0.04, barX*1.9, 0.03, 0.22)
	}
}

// mtrctAddThreePointHitch builds a rear agricultural 3-point hitch linkage and PTO stub.
func mtrctAddThreePointHitch(tire, rim *mtrctSubmesh, zRear, axleY, width float64, segments int) {
	hitchW := width * 0.44
	armLen := width * 0.32
	if armLen < 0.55 {
		armLen = 0.55
	}
	// Rear differential housing + PTO stub.
	mtrctAddBox(tire, 0, axleY, zRear+0.12, hitchW*0.95, 0.42, 0.36)
	mtrctAddCylinderOriented(rim, mtrctVec3{0, axleY - 0.05, zRear}, mtrctVec3{0, axleY - 0.05, zRear - 0.18}, 0.045, 0.045, 10, 0, false, true, true)

	// Upper top-link turnbuckle.
	mtrctAddCylinderOriented(rim,
		mtrctVec3{0, axleY + 0.34, zRear + 0.02},
		mtrctVec3{0, axleY + 0.28, zRear - armLen*0.88},
		0.032, 0.032, 10, 0, false, true, true)

	// Twin lower draft arms + vertical lift rods.
	for _, sx := range []float64{-1, 1} {
		pStart := mtrctVec3{sx * hitchW * 0.46, axleY - 0.18, zRear + 0.04}
		pEnd := mtrctVec3{sx * hitchW * 0.58, axleY - 0.22, zRear - armLen}
		mtrctAddBeam(tire, pStart, pEnd, 0.055, 0.095)

		// Lift crank arm & vertical lift rod.
		crankTop := mtrctVec3{sx * hitchW * 0.44, axleY + 0.30, zRear - armLen*0.36}
		midArm := mtrctVec3{sx * hitchW * 0.52, axleY - 0.20, zRear - armLen*0.48}
		mtrctAddBeam(tire, mtrctVec3{sx * hitchW * 0.44, axleY + 0.28, zRear + 0.04}, crankTop, 0.05, 0.07)
		mtrctAddCylinderOriented(rim, crankTop, midArm, 0.026, 0.026, 8, 0, false, true, true)
	}

	// Lower swinging drawbar.
	mtrctAddBox(tire, 0, axleY-0.30, zRear-armLen*0.35, 0.10, 0.055, armLen*0.75)
}

// mtrctAddFrontWeights adds a cast-iron suitcase weight rack on the front bumper.
func mtrctAddFrontWeights(tire *mtrctSubmesh, zFront, yCenter, width float64, count int) {
	if count <= 0 {
		return
	}
	rackW := width * 0.72
	mtrctAddBox(tire, 0, yCenter-0.02, zFront+0.06, rackW, 0.14, 0.18)
	plateW := (rackW * 0.88) / float64(count)
	gap := plateW * 0.16
	for i := 0; i < count; i++ {
		px := -rackW*0.44 + (float64(i)+0.5)*plateW
		mtrctAddBox(tire, px, yCenter+0.02, zFront+0.18, plateW-gap, 0.34, 0.24)
	}
}

// mtrctAddCurvedFender builds a segmented wheel-arch fender over a rear tire.
func mtrctAddCurvedFender(paint *mtrctSubmesh, cx, axleY, axleZ, wheelR, fenderW float64) {
	archR := wheelR + 0.09
	thick := 0.045
	segs := 7
	startAng := -0.45 * math.Pi // front-ish top
	endAng := 0.55 * math.Pi    // rear wrap
	for i := 0; i < segs; i++ {
		a0 := startAng + (endAng-startAng)*float64(i)/float64(segs)
		a1 := startAng + (endAng-startAng)*float64(i+1)/float64(segs)
		am := 0.5 * (a0 + a1)
		p0 := mtrctVec3{cx, axleY + archR*math.Cos(a0), axleZ - archR*math.Sin(a0)}
		p1 := mtrctVec3{cx, axleY + archR*math.Cos(a1), axleZ - archR*math.Sin(a1)}
		segLen := math.Hypot(p1.y-p0.y, p1.z-p0.z) * 1.06
		radDir := mtrctUnit(mtrctVec3{0, math.Cos(am), -math.Sin(am)})
		tanDir := mtrctUnit(mtrctVec3{0, -math.Sin(am), -math.Cos(am)})
		center := mtrctScale(mtrctAdd(p0, p1), 0.5)
		mtrctAddBoxOriented(paint, center, mtrctVec3{1, 0, 0}, radDir, tanDir, fenderW, thick, segLen)
	}
}

// mtrctBuildFarm constructs a classic agricultural utility tractor.
func mtrctBuildFarm(cfg mtrctNormalizedOpts, rng *mtrctRNG, paint, rim, tire, glass, light, beacon *mtrctSubmesh) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	rearR := cfg.rearWheelRadius
	frontR := cfg.frontWheelRadius
	segs := cfg.segments

	rearW := math.Min(W*0.24, rearR*0.64)
	frontW := math.Min(W*0.18, frontR*0.62)
	rearTrackHalf := W*0.5 - rearW*0.5
	frontTrackHalf := W*0.47 - frontW*0.5

	zRearAxle := -L * 0.26
	zFrontAxle := L * 0.30
	chassisY := math.Max(frontR*1.12, rearR*0.72)

	// Main chassis spine + axles.
	mtrctAddBox(tire, 0, chassisY, L*0.02, W*0.30, 0.36, L*0.78)
	mtrctAddCylinderOriented(tire, mtrctVec3{-rearTrackHalf, rearR, zRearAxle}, mtrctVec3{rearTrackHalf, rearR, zRearAxle}, 0.11, 0.11, 12, 0, false, true, true)
	mtrctAddCylinderOriented(tire, mtrctVec3{-frontTrackHalf, frontR, zFrontAxle}, mtrctVec3{frontTrackHalf, frontR, zFrontAxle}, 0.085, 0.085, 10, 0, false, true, true)

	// Huge lugged rear tires + smaller steerable front tires.
	rearPhase := rng.Float64() * 2.0 * math.Pi / 18.0
	frontPhase := rng.Float64() * 2.0 * math.Pi / 14.0
	for _, sx := range []float64{-1, 1} {
		mtrctAddTractorWheel(tire, rim, sx*rearTrackHalf, rearR, zRearAxle, rearR, rearW, segs, 18, rearPhase, sx)
		mtrctAddTractorWheel(tire, rim, sx*frontTrackHalf, frontR, zFrontAxle, frontR, frontW, segs, 14, frontPhase, sx)
		mtrctAddCurvedFender(paint, sx*rearTrackHalf, rearR, zRearAxle, rearR, rearW*1.08)
	}

	// Long rounded louvered engine hood.
	hoodBot := chassisY + 0.14
	hoodTop := math.Min(H*0.66, rearR*2.02)
	if hoodTop < hoodBot+0.42 {
		hoodTop = hoodBot + 0.42
	}
	zHoodRear := zRearAxle + rearR*0.78
	zHoodFront := zFrontAxle + frontR*0.62
	mtrctAddEngineHood(paint, rim, tire, light, hoodBot, hoodTop, zHoodRear, zHoodFront, W*0.42, W*0.34, 5)

	// Vertical exhaust stack on right side of hood.
	exH := math.Max(0.75, H-hoodBot-0.12)
	mtrctAddExhaustStack(tire, rim, W*0.24, hoodBot+0.12, zHoodRear+0.35, exH*0.86, 0.048, segs)

	// Elevated operator cab or open ROPS station.
	cabBaseY := math.Max(chassisY+0.26, rearR*1.28)
	cabH := math.Max(1.05, H-cabBaseY)
	cabW := math.Min(W*0.62, rearTrackHalf*1.45)
	cabL := math.Max(1.20, L*0.34)
	zCab := zRearAxle + L*0.04
	if cfg.cab {
		mtrctAddCab(paint, rim, tire, glass, light, beacon, cabBaseY, zCab, cabW, cabH, cabL, segs, true)
	} else {
		mtrctAddOpenStation(paint, rim, tire, cabBaseY, zCab, cabW, cabH*0.92, true, segs)
	}

	// Front cast-iron suitcase weights and rear 3-point hitch.
	mtrctAddFrontWeights(tire, zHoodFront, chassisY-0.02, W*0.42, 6)
	mtrctAddThreePointHitch(tire, rim, zRearAxle-rearR*0.48, rearR*0.86, W, segs)
}

// mtrctBuildVintage constructs a retro 1940s red open-station antique narrow-front tractor.
func mtrctBuildVintage(cfg mtrctNormalizedOpts, rng *mtrctRNG, paint, rim, tire, glass, light, beacon *mtrctSubmesh) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	rearR := cfg.rearWheelRadius
	frontR := cfg.frontWheelRadius
	segs := cfg.segments

	rearW := math.Min(W*0.18, rearR*0.42)
	frontW := math.Min(W*0.12, frontR*0.44)
	rearTrackHalf := W*0.5 - rearW*0.5
	// Classic tricycle narrow-front twin close-set wheels.
	frontCloseHalf := frontW*0.68 + 0.04

	zRearAxle := -L * 0.30
	zFrontAxle := L * 0.36
	chassisY := math.Max(frontR*1.55, rearR*0.82)

	// Narrow cast-iron tubular frame & central front steering pedestal bolster.
	mtrctAddBox(paint, 0, chassisY, L*0.02, W*0.20, 0.26, L*0.72)
	mtrctAddCylinderOriented(tire, mtrctVec3{-rearTrackHalf, rearR, zRearAxle}, mtrctVec3{rearTrackHalf, rearR, zRearAxle}, 0.085, 0.085, 12, 0, false, true, true)
	// Front pedestal column down to narrow twin wheel axle.
	mtrctAddCylinderOriented(paint, mtrctVec3{0, chassisY, zFrontAxle}, mtrctVec3{0, frontR, zFrontAxle}, 0.095, 0.075, 12, 0, false, true, true)
	mtrctAddCylinderOriented(tire, mtrctVec3{-frontCloseHalf, frontR, zFrontAxle}, mtrctVec3{frontCloseHalf, frontR, zFrontAxle}, 0.055, 0.055, 10, 0, false, true, true)

	// Tall narrow lugged rear tires + twin close-set front wheels.
	rearPhase := rng.Float64() * 2.0 * math.Pi / 16.0
	frontPhase := rng.Float64() * 2.0 * math.Pi / 12.0
	for _, sx := range []float64{-1, 1} {
		mtrctAddTractorWheel(tire, rim, sx*rearTrackHalf, rearR, zRearAxle, rearR, rearW, segs, 16, rearPhase, sx)
		mtrctAddTractorWheel(tire, rim, sx*frontCloseHalf, frontR, zFrontAxle, frontR, frontW, segs, 12, frontPhase, sx)
		// Vintage clamshell rear fenders.
		mtrctAddCurvedFender(paint, sx*(rearTrackHalf-rearW*0.18), rearR, zRearAxle, rearR*0.98, rearW*0.85)
	}

	// Tall narrow rounded vintage engine hood and radiator grille.
	hoodBot := chassisY + 0.08
	hoodTop := math.Min(H*0.82, chassisY+0.78)
	zHoodRear := zRearAxle + L*0.18
	zHoodFront := zFrontAxle + frontR*0.32
	hoodW := W * 0.25
	hoodLen := zHoodFront - zHoodRear

	// Main narrow hood + rounded cylindrical top spine.
	mtrctAddBox(paint, 0, 0.5*(hoodBot+hoodTop), 0.5*(zHoodRear+zHoodFront), hoodW, hoodTop-hoodBot-0.06, hoodLen)
	mtrctAddCylinderOriented(paint,
		mtrctVec3{0, hoodTop - hoodW*0.32, zHoodRear},
		mtrctVec3{0, hoodTop - hoodW*0.32, zHoodFront},
		hoodW*0.50, hoodW*0.46, 12, 0, false, true, true)

	// Tall narrow vintage radiator grille with vertical bars.
	grilleH := (hoodTop - hoodBot) * 0.78
	grilleW := hoodW * 0.82
	grilleY := hoodBot + (hoodTop-hoodBot)*0.48
	mtrctAddBox(tire, 0, grilleY, zHoodFront+0.01, grilleW, grilleH, 0.05)
	for i := -3; i <= 3; i++ {
		mtrctAddBox(rim, float64(i)*grilleW*0.125, grilleY, zHoodFront+0.036, grilleW*0.04, grilleH*0.92, 0.025)
	}
	// Chrome radiator cap.
	mtrctAddCylinderOriented(rim, mtrctVec3{0, hoodTop + 0.02, zHoodFront - 0.08}, mtrctVec3{0, hoodTop + 0.09, zHoodFront - 0.08}, 0.036, 0.032, 10, 0, false, true, true)

	// Exposed cast-iron engine block cylinders along hood flanks.
	for _, sx := range []float64{-1, 1} {
		for c := 0; c < 4; c++ {
			cz := zHoodRear + 0.24 + float64(c)*(hoodLen*0.16)
			mtrctAddCylinderOriented(tire,
				mtrctVec3{sx * hoodW * 0.45, hoodBot + 0.08, cz},
				mtrctVec3{sx * (hoodW*0.58 + 0.04), hoodBot + 0.08, cz},
				0.055, 0.055, 8, 0, false, true, true)
		}
	}

	// Slender vertical exhaust stack rising above the hood.
	exH := math.Max(0.75, H-hoodTop+0.25)
	mtrctAddExhaustStack(tire, rim, hoodW*0.56, hoodBot+0.24, zHoodRear+hoodLen*0.45, exH, 0.032, segs)

	// Twin vintage stalk-mounted round headlamps flanking the radiator nose.
	for _, sx := range []float64{-1, 1} {
		lx := sx * (hoodW*0.5 + 0.14)
		ly := grilleY + grilleH*0.12
		lz := zHoodFront - 0.12
		mtrctAddBeam(tire, mtrctVec3{sx * hoodW * 0.46, ly, lz}, mtrctVec3{lx, ly, lz}, 0.025, 0.025)
		mtrctAddCylinderOriented(paint, mtrctVec3{lx, ly, lz - 0.07}, mtrctVec3{lx, ly, lz + 0.05}, 0.062, 0.082, 12, 0, false, true, true)
		mtrctAddCylinderOriented(light, mtrctVec3{lx, ly, lz + 0.048}, mtrctVec3{lx, ly, lz + 0.068}, 0.072, 0.068, 12, 0, false, true, true)
	}

	// Open-station exposed steel spring seat + long angled steering column & spoked wheel.
	seatY := chassisY + 0.18
	seatZ := zRearAxle - 0.08
	// Curved leaf spring bracket under vintage pan seat.
	mtrctAddBeam(tire, mtrctVec3{0, chassisY + 0.04, zRearAxle + 0.16}, mtrctVec3{0, seatY + 0.24, seatZ}, 0.065, 0.03)
	// Pressed steel tractor pan seat.
	mtrctAddCylinderOriented(paint, mtrctVec3{0, seatY + 0.24, seatZ}, mtrctVec3{0, seatY + 0.31, seatZ}, 0.22, 0.26, 12, 0, false, true, true)
	mtrctAddBox(paint, 0, seatY+0.39, seatZ-0.18, 0.36, 0.16, 0.04)

	// Long vintage steering shaft from front bolster back to operator.
	steerTop := mtrctVec3{0, math.Min(H*0.86, seatY+0.68), zRearAxle + 0.28}
	steerBot := mtrctVec3{0, hoodTop - 0.16, zHoodRear + 0.12}
	mtrctAddCylinderOriented(tire, steerBot, steerTop, 0.026, 0.024, 10, 0, false, true, true)
	steerAxis := mtrctUnit(mtrctSub(steerTop, steerBot))
	wSegs := segs
	if wSegs > 20 {
		wSegs = 20
	}
	mtrctAddTorusOriented(tire, steerTop, steerAxis, 0.21, 0.020, wSegs, 8)
	uAx, vAx, _ := mtrctOrthoBasis(steerAxis)
	for i := 0; i < 4; i++ {
		a := math.Pi * 0.5 * float64(i)
		spokeEnd := mtrctAdd(steerTop, mtrctAdd(mtrctScale(uAx, 0.21*math.Cos(a)), mtrctScale(vAx, 0.21*math.Sin(a))))
		mtrctAddCylinderOriented(rim, steerTop, spokeEnd, 0.011, 0.011, 6, 0, false, true, true)
	}

	// Simple rear drawbar hitch.
	mtrctAddBox(tire, 0, rearR*0.62, zRearAxle-0.36, 0.12, 0.055, 0.65)
	_ = glass
	_ = beacon
}

// mtrctBuildArticulated constructs a colossal modern dual-wheel 8-tire articulated 4WD broad-acre tractor.
func mtrctBuildArticulated(cfg mtrctNormalizedOpts, rng *mtrctRNG, paint, rim, tire, glass, light, beacon *mtrctSubmesh) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	rearR := cfg.rearWheelRadius
	frontR := cfg.frontWheelRadius
	segs := cfg.segments

	// Dual tires per side on both front and rear axles (8 massive tires total).
	tireW := math.Min(W*0.16, rearR*0.58)
	dualGap := tireW * 0.22
	outerX := W*0.5 - tireW*0.5
	innerX := outerX - tireW - dualGap
	if innerX < tireW*0.95 {
		innerX = tireW * 0.95
	}

	zRearAxle := -L * 0.28
	zFrontAxle := L * 0.26
	chassisY := math.Max(rearR, frontR) * 1.12

	// Two-section articulated heavy chassis + central steering hinge & twin hydraulic steering rams.
	mtrctAddBox(tire, 0, chassisY, zRearAxle+L*0.04, innerX*1.32, 0.48, L*0.42)
	mtrctAddBox(tire, 0, chassisY, zFrontAxle+L*0.04, innerX*1.26, 0.48, L*0.46)
	// Articulated pivot kingpin joint at Z = 0.
	mtrctAddCylinderOriented(tire, mtrctVec3{0, chassisY - 0.34, 0}, mtrctVec3{0, chassisY + 0.36, 0}, 0.22, 0.22, 12, 0, false, true, true)
	for _, sx := range []float64{-1, 1} {
		mtrctAddCylinderOriented(tire, mtrctVec3{sx * innerX * 0.56, chassisY, -0.58}, mtrctVec3{sx * innerX * 0.56, chassisY, 0.05}, 0.068, 0.068, 10, 0, false, true, true)
		mtrctAddCylinderOriented(rim, mtrctVec3{sx * innerX * 0.56, chassisY, 0.05}, mtrctVec3{sx * innerX * 0.56, chassisY, 0.58}, 0.044, 0.044, 10, 0, false, true, true)
	}

	// Heavy front and rear axles + 8 dual lugged tires.
	mtrctAddCylinderOriented(tire, mtrctVec3{-outerX, rearR, zRearAxle}, mtrctVec3{outerX, rearR, zRearAxle}, 0.14, 0.14, 12, 0, false, true, true)
	mtrctAddCylinderOriented(tire, mtrctVec3{-outerX, frontR, zFrontAxle}, mtrctVec3{outerX, frontR, zFrontAxle}, 0.14, 0.14, 12, 0, false, true, true)

	phase := rng.Float64() * 2.0 * math.Pi / 20.0
	for _, sx := range []float64{-1, 1} {
		mtrctAddTractorWheel(tire, rim, sx*innerX, rearR, zRearAxle, rearR, tireW, segs, 20, phase, sx)
		mtrctAddTractorWheel(tire, rim, sx*outerX, rearR, zRearAxle, rearR, tireW, segs, 20, phase+0.12, sx)
		mtrctAddTractorWheel(tire, rim, sx*innerX, frontR, zFrontAxle, frontR, tireW, segs, 20, phase+0.06, sx)
		mtrctAddTractorWheel(tire, rim, sx*outerX, frontR, zFrontAxle, frontR, tireW, segs, 20, phase+0.18, sx)
		// Dual wheel spacer hub drum.
		mtrctAddCylinderOriented(rim, mtrctVec3{sx * (innerX + tireW*0.4), rearR, zRearAxle}, mtrctVec3{sx * (outerX - tireW*0.4), rearR, zRearAxle}, rearR*0.26, rearR*0.26, 12, 0, false, true, true)
		mtrctAddCylinderOriented(rim, mtrctVec3{sx * (innerX + tireW*0.4), frontR, zFrontAxle}, mtrctVec3{sx * (outerX - tireW*0.4), frontR, zFrontAxle}, frontR*0.26, frontR*0.26, 12, 0, false, true, true)
	}

	// Massive broad louvered engine hood over front section.
	hoodBot := chassisY + 0.18
	hoodTop := math.Min(H*0.72, chassisY+1.32)
	zHoodRear := L * 0.04
	zHoodFront := zFrontAxle + frontR*0.95
	mtrctAddEngineHood(paint, rim, tire, light, hoodBot, hoodTop, zHoodRear, zHoodFront, innerX*1.48, innerX*1.26, 7)

	// Heavy exhaust stack + air intake snorkel flanking front cab corners.
	stackH := math.Max(1.0, H-hoodBot-0.08)
	mtrctAddExhaustStack(tire, rim, innerX*0.78, hoodBot+0.10, zHoodRear+0.36, stackH*0.88, 0.065, segs)
	mtrctAddCylinderOriented(tire, mtrctVec3{-innerX * 0.78, hoodBot + 0.10, zHoodRear + 0.36}, mtrctVec3{-innerX * 0.78, hoodBot + stackH*0.78, zHoodRear + 0.36}, 0.058, 0.058, 12, 0, false, true, true)
	mtrctAddBox(tire, -innerX*0.78, hoodBot+stackH*0.80, zHoodRear+0.36, 0.22, 0.18, 0.24)

	// Wide panoramic elevated cab straddling the central-rear section.
	cabBaseY := math.Max(chassisY+0.34, rearR*1.62)
	cabH := math.Max(1.30, H-cabBaseY)
	cabW := math.Min(W*0.56, innerX*1.75)
	cabL := math.Max(1.65, L*0.30)
	zCab := -L * 0.08
	if cfg.cab {
		mtrctAddCab(paint, rim, tire, glass, light, beacon, cabBaseY, zCab, cabW, cabH, cabL, segs, true)
	} else {
		mtrctAddOpenStation(paint, rim, tire, cabBaseY, zCab, cabW, cabH*0.92, true, segs)
	}

	// Rear fuel tank deck + heavy rear 3-point hitch & front bumper weights.
	mtrctAddBox(paint, 0, chassisY+0.44, zRearAxle-0.12, innerX*1.24, 0.56, L*0.26)
	mtrctAddFrontWeights(tire, zHoodFront, chassisY-0.04, innerX*1.28, 8)
	mtrctAddThreePointHitch(tire, rim, zRearAxle-rearR*0.62, rearR*0.92, W*0.72, segs)
}

// mtrctBuildTracked constructs a quad-trac agricultural caterpillar tractor with four triangular rubber track pods.
func mtrctBuildTracked(cfg mtrctNormalizedOpts, rng *mtrctRNG, paint, rim, tire, glass, light, beacon *mtrctSubmesh) {
	L := cfg.length
	W := cfg.width
	H := cfg.height
	podH := math.Max(cfg.rearWheelRadius, cfg.frontWheelRadius) * 1.72
	segs := cfg.segments

	trackW := math.Min(W*0.26, 0.78)
	trackX := W*0.5 - trackW*0.5
	podLen := L * 0.34
	zRearPod := -L * 0.26
	zFrontPod := L * 0.26

	// Four triangular rubber track pods.
	for _, sx := range []float64{-1, 1} {
		mtrctAddTrackPod(tire, rim, sx*trackX, zRearPod, podLen, podH, trackW, segs, sx)
		mtrctAddTrackPod(tire, rim, sx*trackX, zFrontPod, podLen, podH, trackW, segs, sx)
	}

	// Articulated heavy chassis riding between track pods.
	chassisY := podH * 0.88
	innerW := math.Max(0.85, (trackX-trackW*0.5)*1.78)
	mtrctAddBox(tire, 0, chassisY, zRearPod+0.12, innerW, 0.46, L*0.42)
	mtrctAddBox(tire, 0, chassisY, zFrontPod+0.12, innerW*0.96, 0.46, L*0.44)
	// Central articulated pivot.
	mtrctAddCylinderOriented(tire, mtrctVec3{0, chassisY - 0.30, 0}, mtrctVec3{0, chassisY + 0.32, 0}, 0.20, 0.20, 12, 0, false, true, true)
	// Drive axle beams connecting chassis into top drive sprockets.
	driveY := podH * 0.65
	mtrctAddCylinderOriented(tire, mtrctVec3{-trackX, driveY, zRearPod}, mtrctVec3{trackX, driveY, zRearPod}, 0.14, 0.14, 12, 0, false, true, true)
	mtrctAddCylinderOriented(tire, mtrctVec3{-trackX, driveY, zFrontPod}, mtrctVec3{trackX, driveY, zFrontPod}, 0.14, 0.14, 12, 0, false, true, true)

	// Wide sloped red engine hood.
	hoodBot := chassisY + 0.18
	hoodTop := math.Min(H*0.72, chassisY+1.26)
	zHoodRear := L * 0.04
	zHoodFront := zFrontPod + podLen*0.52
	mtrctAddEngineHood(paint, rim, tire, light, hoodBot, hoodTop, zHoodRear, zHoodFront, innerW*1.06, innerW*0.90, 7)

	// Exhaust stack on right side.
	stackH := math.Max(1.0, H-hoodBot-0.08)
	mtrctAddExhaustStack(tire, rim, innerW*0.58, hoodBot+0.12, zHoodRear+0.34, stackH*0.88, 0.062, segs)

	// Elevated panoramic cab over mid-rear chassis.
	cabBaseY := math.Max(chassisY+0.32, podH*1.12)
	cabH := math.Max(1.30, H-cabBaseY)
	cabW := math.Min(W*0.58, innerW*1.22)
	cabL := math.Max(1.60, L*0.30)
	zCab := -L * 0.06
	if cfg.cab {
		mtrctAddCab(paint, rim, tire, glass, light, beacon, cabBaseY, zCab, cabW, cabH, cabL, segs, true)
	} else {
		mtrctAddOpenStation(paint, rim, tire, cabBaseY, zCab, cabW, cabH*0.92, true, segs)
	}

	// Rear counterweight deck, front bumper weights, and rear 3-point hitch.
	mtrctAddBox(paint, 0, chassisY+0.42, zRearPod-0.14, innerW*0.92, 0.52, L*0.26)
	mtrctAddFrontWeights(tire, zHoodFront, chassisY-0.04, innerW*0.94, 8)
	mtrctAddThreePointHitch(tire, rim, zRearPod-podLen*0.44, podH*0.72, W*0.72, segs)
	_ = rng
}

// mtrctBuildLoader constructs a farm utility tractor fitted with twin hydraulic front loader arms and scoop bucket.
func mtrctBuildLoader(cfg mtrctNormalizedOpts, rng *mtrctRNG, paint, rim, tire, glass, light, beacon *mtrctSubmesh) {
	// Base tractor occupies rear ~78% of overall length so loader bucket extends cleanly forward.
	baseCfg := cfg
	baseCfg.length = cfg.length * 0.80
	mtrctBuildFarm(baseCfg, rng, paint, rim, tire, glass, light, beacon)

	baseL := baseCfg.length
	W := cfg.width
	rearR := cfg.rearWheelRadius
	frontR := cfg.frontWheelRadius
	chassisY := math.Max(frontR*1.12, rearR*0.72)

	// Loader side mounting towers bolted to mid-chassis.
	towerZ := baseL * 0.06
	towerBotY := chassisY
	towerTopY := chassisY + 0.92
	armX := W * 0.34
	for _, sx := range []float64{-1, 1} {
		mtrctAddBox(tire, sx*armX, 0.5*(towerBotY+towerTopY), towerZ, 0.14, towerTopY-towerBotY, 0.34)
		mtrctAddCylinderOriented(rim,
			mtrctVec3{sx * (armX - 0.10), towerTopY - 0.06, towerZ},
			mtrctVec3{sx * (armX + 0.10), towerTopY - 0.06, towerZ},
			0.052, 0.052, 10, 0, false, true, true)
	}

	// Articulated loader boom pitch driven by loaderLift (0..1).
	// lift=0 -> lowered near ground; lift=1 -> raised high above cab roof for dumping.
	boomAngle := -0.22 + cfg.loaderLift*1.08
	cosA, sinA := math.Cos(boomAngle), math.Sin(boomAngle)
	boomLen1 := baseL * 0.42
	boomLen2 := baseL * 0.28
	kneeDropAngle := boomAngle - 0.48
	cosB, sinB := math.Cos(kneeDropAngle), math.Sin(kneeDropAngle)

	pivotY := towerTopY - 0.06
	kneeZ := towerZ + boomLen1*cosA
	kneeY := pivotY + boomLen1*sinA
	tipZ := kneeZ + boomLen2*cosB
	tipY := kneeY + boomLen2*sinB
	if tipY < 0.24 {
		tipY = 0.24
	}

	for _, sx := range []float64{-1, 1} {
		pPivot := mtrctVec3{sx * armX, pivotY, towerZ}
		pKnee := mtrctVec3{sx * armX, kneeY, kneeZ}
		pTip := mtrctVec3{sx * armX, tipY, tipZ}

		// Upper and lower boom arm segments (painted steel).
		mtrctAddBeam(paint, pPivot, pKnee, 0.11, 0.16)
		mtrctAddBeam(paint, pKnee, pTip, 0.10, 0.14)

		// Main hydraulic lift cylinder (tower base -> boom knee).
		cylBase := mtrctVec3{sx * armX, towerBotY + 0.16, towerZ + 0.10}
		cylMid := mtrctAdd(cylBase, mtrctScale(mtrctSub(pKnee, cylBase), 0.56))
		mtrctAddCylinderOriented(tire, cylBase, cylMid, 0.052, 0.052, 10, 0, false, true, true)
		mtrctAddCylinderOriented(rim, cylMid, pKnee, 0.032, 0.032, 10, 0, false, true, true)

		// Bucket tilt hydraulic cylinder along upper boom.
		tiltBase := mtrctVec3{sx * armX, kneeY + 0.14, kneeZ - 0.08}
		tiltEnd := mtrctVec3{sx * armX, tipY + 0.28, tipZ + 0.02}
		tiltMid := mtrctAdd(tiltBase, mtrctScale(mtrctSub(tiltEnd, tiltBase), 0.54))
		mtrctAddCylinderOriented(tire, tiltBase, tiltMid, 0.042, 0.042, 10, 0, false, true, true)
		mtrctAddCylinderOriented(rim, tiltMid, tiltEnd, 0.026, 0.026, 10, 0, false, true, true)
	}

	// Cross-torque tube tying left and right loader booms together.
	mtrctAddCylinderOriented(paint,
		mtrctVec3{-armX, kneeY - 0.04, kneeZ},
		mtrctVec3{armX, kneeY - 0.04, kneeZ},
		0.065, 0.065, 12, 0, false, true, true)

	// Wide heavy steel scoop bucket at boom tips.
	bucketW := W * 0.92
	bucketDepth := 0.72
	bucketH := 0.62
	wallT := 0.045

	// Bucket floor plate + reinforced cutting edge.
	mtrctAddBox(tire, 0, tipY-0.14, tipZ+bucketDepth*0.48, bucketW, wallT, bucketDepth)
	mtrctAddBox(rim, 0, tipY-0.14, tipZ+bucketDepth*0.98, bucketW*1.01, wallT*0.9, 0.10)
	// Angled back plate.
	mtrctAddBoxOriented(tire,
		mtrctVec3{0, tipY + bucketH*0.26, tipZ + 0.06},
		mtrctVec3{1, 0, 0},
		mtrctUnit(mtrctVec3{0, 0.94, 0.34}),
		mtrctUnit(mtrctVec3{0, -0.34, 0.94}),
		bucketW, bucketH, wallT)
	// Top spill guard lip.
	mtrctAddBox(tire, 0, tipY+bucketH*0.72, tipZ+0.26, bucketW, wallT, 0.24)
	// Left & right side cheeks.
	for _, sx := range []float64{-1, 1} {
		mtrctAddBox(tire, sx*(bucketW*0.5-wallT*0.5), tipY+bucketH*0.20, tipZ+bucketDepth*0.44, wallT, bucketH*0.86, bucketDepth*0.88)
	}

	// Rear counterweight ballast box on 3-point hitch for loader stability.
	zRearBallast := -baseL*0.26 - rearR*0.88
	mtrctAddBox(tire, 0, rearR*0.78, zRearBallast, W*0.42, 0.58, 0.52)
}

type mtrctRNG struct {
	state uint64
}

func mtrctNewRNG(seed int64) *mtrctRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mtrctRNG{state: s}
}

func (r *mtrctRNG) NextUint64() uint64 {
	x := r.state
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	r.state = x
	return x
}

func (r *mtrctRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / float64(uint64(1)<<53)
}

func mtrctNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mtrctIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mtrctCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mtrctParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	r, err := strconv.ParseUint(s[1:3], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	g, err := strconv.ParseUint(s[3:5], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	b, err := strconv.ParseUint(s[5:7], 16, 8)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	return [3]float64{
		mtrctSRGBToLinear(float64(r) / 255.0),
		mtrctSRGBToLinear(float64(g) / 255.0),
		mtrctSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mtrctSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mtrctWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshtractor-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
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
	cleanup = false
	return nil
}
