package authormeshpotion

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
	mpcrDefaultPreset   = "cruiser"
	mpcrDefaultPushBar  = true
	mpcrDefaultAntennas = 2
	mpcrDefaultSegments = 20
	mpcrDefaultSeed     = int64(1)

	mpcrMinSegments = 8
	mpcrMaxSegments = 64
	mpcrMinAntennas = 0
	mpcrMaxAntennas = 6
)

// MeshPolicecarOptions configures BuildMeshPolicecar and WriteMeshPolicecarGLB.
type MeshPolicecarOptions struct {
	Preset         string
	Length         float64
	Width          float64
	Height         float64
	WheelRadius    float64
	PushBar        bool
	Antennas       int
	Segments       int
	Seed           int64
	PrimaryColor   string
	SecondaryColor string
	TrimColor      string
	TireColor      string
	RedLightColor  string
	BlueLightColor string
}

// DefaultMeshPolicecarOptions returns the default procedural law-enforcement vehicle options.
// Zero dimensions and empty color strings resolve to the selected preset's defaults.
func DefaultMeshPolicecarOptions() MeshPolicecarOptions {
	return MeshPolicecarOptions{
		Preset:   mpcrDefaultPreset,
		PushBar:  mpcrDefaultPushBar,
		Antennas: mpcrDefaultAntennas,
		Segments: mpcrDefaultSegments,
		Seed:     mpcrDefaultSeed,
	}
}

// MeshPolicecarReport summarizes a BuildMeshPolicecar or WriteMeshPolicecarGLB run.
type MeshPolicecarReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Length      float64    `json:"length"`
	Width       float64    `json:"width"`
	Height      float64    `json:"height"`
	WheelRadius float64    `json:"wheelRadius"`
	PushBar     bool       `json:"pushBar"`
	Antennas    int        `json:"antennas"`
	Segments    int        `json:"segments"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mpcrPresetSpec struct {
	length         float64
	width          float64
	height         float64
	wheelRadius    float64
	primaryHex     string
	secondaryHex   string
	trimHex        string
	tireHex        string
	redLightHex    string
	blueLightHex   string
	primaryRough   float32
	primaryMetal   float32
	secondaryRough float32
	secondaryMetal float32
	glassHex       string
}

func mpcrPresetDefaults(preset string) (mpcrPresetSpec, bool) {
	switch preset {
	case "cruiser":
		return mpcrPresetSpec{
			length:         5.10,
			width:          1.96,
			height:         1.58,
			wheelRadius:    0.35,
			primaryHex:     "#14161a",
			secondaryHex:   "#eef1f5",
			trimHex:        "#343a42",
			tireHex:        "#17181b",
			redLightHex:    "#ff1e24",
			blueLightHex:   "#1c6cff",
			primaryRough:   0.20,
			primaryMetal:   0.32,
			secondaryRough: 0.22,
			secondaryMetal: 0.16,
			glassHex:       "#101a24",
		}, true
	case "suv":
		return mpcrPresetSpec{
			length:         5.05,
			width:          2.04,
			height:         1.90,
			wheelRadius:    0.41,
			primaryHex:     "#13161b",
			secondaryHex:   "#e8ecf2",
			trimHex:        "#2d323a",
			tireHex:        "#16171a",
			redLightHex:    "#ff1e24",
			blueLightHex:   "#1c6cff",
			primaryRough:   0.22,
			primaryMetal:   0.30,
			secondaryRough: 0.24,
			secondaryMetal: 0.16,
			glassHex:       "#0f1822",
		}, true
	case "swat":
		return mpcrPresetSpec{
			length:         6.10,
			width:          2.38,
			height:         2.45,
			wheelRadius:    0.48,
			primaryHex:     "#162133",
			secondaryHex:   "#2a3545",
			trimHex:        "#242830",
			tireHex:        "#151619",
			redLightHex:    "#ff1a20",
			blueLightHex:   "#1866ff",
			primaryRough:   0.46,
			primaryMetal:   0.48,
			secondaryRough: 0.50,
			secondaryMetal: 0.42,
			glassHex:       "#0d151d",
		}, true
	case "pursuit":
		return mpcrPresetSpec{
			length:         4.65,
			width:          1.98,
			height:         1.32,
			wheelRadius:    0.33,
			primaryHex:     "#111419",
			secondaryHex:   "#f2f4f8",
			trimHex:        "#2c3139",
			tireHex:        "#151619",
			redLightHex:    "#ff1c24",
			blueLightHex:   "#1a70ff",
			primaryRough:   0.16,
			primaryMetal:   0.42,
			secondaryRough: 0.18,
			secondaryMetal: 0.24,
			glassHex:       "#0e1926",
		}, true
	case "spinner":
		return mpcrPresetSpec{
			length:         4.90,
			width:          2.24,
			height:         1.48,
			wheelRadius:    0.34,
			primaryHex:     "#1b2434",
			secondaryHex:   "#cfd8e4",
			trimHex:        "#3a4350",
			tireHex:        "#181b20",
			redLightHex:    "#ff2233",
			blueLightHex:   "#18b8ff",
			primaryRough:   0.26,
			primaryMetal:   0.62,
			secondaryRough: 0.28,
			secondaryMetal: 0.46,
			glassHex:       "#12293d",
		}, true
	default:
		return mpcrPresetSpec{}, false
	}
}

type mpcrNormalizedOpts struct {
	preset         string
	spec           mpcrPresetSpec
	length         float64
	width          float64
	height         float64
	wheelRadius    float64
	pushBar        bool
	antennas       int
	segments       int
	seed           int64
	primaryColor   [3]float64
	secondaryColor [3]float64
	trimColor      [3]float64
	tireColor      [3]float64
	redLightColor  [3]float64
	blueLightColor [3]float64
	glassColor     [3]float64
}

func mpcrNormalizeOptions(opts MeshPolicecarOptions) (mpcrNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mpcrDefaultPreset
	}
	spec, ok := mpcrPresetDefaults(preset)
	if !ok {
		return mpcrNormalizedOpts{}, fmt.Errorf("gen mesh policecar: unsupported preset %q (want cruiser, suv, swat, pursuit, or spinner)", opts.Preset)
	}

	resolveDim := func(name string, val, def float64) (float64, error) {
		if !mpcrIsFinite(val) || val < 0 {
			return 0, fmt.Errorf("gen mesh policecar: %s must be finite and >= 0, got %v", name, val)
		}
		if val == 0 {
			return def, nil
		}
		return val, nil
	}

	length, err := resolveDim("length", opts.Length, spec.length)
	if err != nil {
		return mpcrNormalizedOpts{}, err
	}
	width, err := resolveDim("width", opts.Width, spec.width)
	if err != nil {
		return mpcrNormalizedOpts{}, err
	}
	height, err := resolveDim("height", opts.Height, spec.height)
	if err != nil {
		return mpcrNormalizedOpts{}, err
	}
	wheelRadius, err := resolveDim("wheel-radius", opts.WheelRadius, spec.wheelRadius)
	if err != nil {
		return mpcrNormalizedOpts{}, err
	}
	if wheelRadius >= height*0.55 {
		return mpcrNormalizedOpts{}, fmt.Errorf("gen mesh policecar: wheel-radius (%v) must be < 55%% of height (%v)", wheelRadius, height)
	}

	if opts.Antennas < mpcrMinAntennas || opts.Antennas > mpcrMaxAntennas {
		return mpcrNormalizedOpts{}, fmt.Errorf("gen mesh policecar: antennas must be in [%d, %d], got %d", mpcrMinAntennas, mpcrMaxAntennas, opts.Antennas)
	}
	if opts.Segments < mpcrMinSegments || opts.Segments > mpcrMaxSegments {
		return mpcrNormalizedOpts{}, fmt.Errorf("gen mesh policecar: segments must be in [%d, %d], got %d", mpcrMinSegments, mpcrMaxSegments, opts.Segments)
	}

	resolveColor := func(name, raw, def string) ([3]float64, error) {
		s := strings.TrimSpace(raw)
		if s == "" {
			s = def
		}
		c, err := mpcrParseHexRGBLinear(s)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", name, err)
		}
		return c, nil
	}

	primaryColor, err := resolveColor("primary-color", opts.PrimaryColor, spec.primaryHex)
	if err != nil {
		return mpcrNormalizedOpts{}, err
	}
	secondaryColor, err := resolveColor("secondary-color", opts.SecondaryColor, spec.secondaryHex)
	if err != nil {
		return mpcrNormalizedOpts{}, err
	}
	trimColor, err := resolveColor("trim-color", opts.TrimColor, spec.trimHex)
	if err != nil {
		return mpcrNormalizedOpts{}, err
	}
	tireColor, err := resolveColor("tire-color", opts.TireColor, spec.tireHex)
	if err != nil {
		return mpcrNormalizedOpts{}, err
	}
	redLightColor, err := resolveColor("red-light-color", opts.RedLightColor, spec.redLightHex)
	if err != nil {
		return mpcrNormalizedOpts{}, err
	}
	blueLightColor, err := resolveColor("blue-light-color", opts.BlueLightColor, spec.blueLightHex)
	if err != nil {
		return mpcrNormalizedOpts{}, err
	}
	glassColor, err := resolveColor("glass-color", "", spec.glassHex)
	if err != nil {
		return mpcrNormalizedOpts{}, err
	}

	return mpcrNormalizedOpts{
		preset:         preset,
		spec:           spec,
		length:         length,
		width:          width,
		height:         height,
		wheelRadius:    wheelRadius,
		pushBar:        opts.PushBar,
		antennas:       opts.Antennas,
		segments:       opts.Segments,
		seed:           opts.Seed,
		primaryColor:   primaryColor,
		secondaryColor: secondaryColor,
		trimColor:      trimColor,
		tireColor:      tireColor,
		redLightColor:  redLightColor,
		blueLightColor: blueLightColor,
		glassColor:     glassColor,
	}, nil
}

type mpcrScene struct {
	primary   *mpcrSubmesh
	secondary *mpcrSubmesh
	trim      *mpcrSubmesh
	tire      *mpcrSubmesh
	glass     *mpcrSubmesh
	redLight  *mpcrSubmesh
	blueLight *mpcrSubmesh
	headlight *mpcrSubmesh
}

// BuildMeshPolicecar constructs a deterministic procedural law-enforcement vehicle model.
func BuildMeshPolicecar(opts MeshPolicecarOptions) (*scenemodel.Built, MeshPolicecarReport, error) {
	cfg, err := mpcrNormalizeOptions(opts)
	if err != nil {
		return nil, MeshPolicecarReport{}, err
	}

	sc := &mpcrScene{
		primary:   &mpcrSubmesh{},
		secondary: &mpcrSubmesh{},
		trim:      &mpcrSubmesh{},
		tire:      &mpcrSubmesh{},
		glass:     &mpcrSubmesh{},
		redLight:  &mpcrSubmesh{},
		blueLight: &mpcrSubmesh{},
		headlight: &mpcrSubmesh{},
	}
	rng := mpcrNewRNG(cfg.seed)

	switch cfg.preset {
	case "cruiser":
		mpcrBuildCruiser(cfg, rng, sc)
	case "suv":
		mpcrBuildSUV(cfg, rng, sc)
	case "swat":
		mpcrBuildSWAT(cfg, rng, sc)
	case "pursuit":
		mpcrBuildPursuit(cfg, rng, sc)
	case "spinner":
		mpcrBuildSpinner(cfg, rng, sc)
	}

	allMeshes := []*mpcrSubmesh{
		sc.primary, sc.secondary, sc.trim, sc.tire,
		sc.glass, sc.redLight, sc.blueLight, sc.headlight,
	}

	// Ground model strictly at Y = 0.
	minY := math.Inf(1)
	for _, sm := range allMeshes {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		return nil, MeshPolicecarReport{}, fmt.Errorf("gen mesh policecar: preset %q produced no geometry", cfg.preset)
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sm := range allMeshes {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	type mpcrSlot struct {
		name string
		mesh *mpcrSubmesh
		mat  scenemodel.Material
	}

	slots := []mpcrSlot{
		{
			name: "police_primary",
			mesh: sc.primary,
			mat: scenemodel.Material{
				Name: "police_primary",
				BaseColor: math3d.Vec4{
					X: float32(cfg.primaryColor[0]),
					Y: float32(cfg.primaryColor[1]),
					Z: float32(cfg.primaryColor[2]),
					W: 1.0,
				},
				Roughness: cfg.spec.primaryRough,
				Metallic:  cfg.spec.primaryMetal,
			},
		},
		{
			name: "police_secondary",
			mesh: sc.secondary,
			mat: scenemodel.Material{
				Name: "police_secondary",
				BaseColor: math3d.Vec4{
					X: float32(cfg.secondaryColor[0]),
					Y: float32(cfg.secondaryColor[1]),
					Z: float32(cfg.secondaryColor[2]),
					W: 1.0,
				},
				Roughness: cfg.spec.secondaryRough,
				Metallic:  cfg.spec.secondaryMetal,
			},
		},
		{
			name: "police_trim",
			mesh: sc.trim,
			mat: scenemodel.Material{
				Name: "police_trim",
				BaseColor: math3d.Vec4{
					X: float32(cfg.trimColor[0]),
					Y: float32(cfg.trimColor[1]),
					Z: float32(cfg.trimColor[2]),
					W: 1.0,
				},
				Roughness: 0.34,
				Metallic:  0.78,
			},
		},
		{
			name: "police_tire",
			mesh: sc.tire,
			mat: scenemodel.Material{
				Name: "police_tire",
				BaseColor: math3d.Vec4{
					X: float32(cfg.tireColor[0]),
					Y: float32(cfg.tireColor[1]),
					Z: float32(cfg.tireColor[2]),
					W: 1.0,
				},
				Roughness: 0.86,
				Metallic:  0.04,
			},
		},
		{
			name: "police_glass",
			mesh: sc.glass,
			mat: scenemodel.Material{
				Name: "police_glass",
				BaseColor: math3d.Vec4{
					X: float32(cfg.glassColor[0]),
					Y: float32(cfg.glassColor[1]),
					Z: float32(cfg.glassColor[2]),
					W: 1.0,
				},
				Roughness: 0.08,
				Metallic:  0.15,
			},
		},
		{
			name: "police_red_light",
			mesh: sc.redLight,
			mat: scenemodel.Material{
				Name: "police_red_light",
				BaseColor: math3d.Vec4{
					X: float32(cfg.redLightColor[0]),
					Y: float32(cfg.redLightColor[1]),
					Z: float32(cfg.redLightColor[2]),
					W: 1.0,
				},
				Roughness: 0.12,
				Metallic:  0.05,
				Emissive: math3d.Vec3{
					X: float32(cfg.redLightColor[0]) * 2.4,
					Y: float32(cfg.redLightColor[1]) * 2.4,
					Z: float32(cfg.redLightColor[2]) * 2.4,
				},
			},
		},
		{
			name: "police_blue_light",
			mesh: sc.blueLight,
			mat: scenemodel.Material{
				Name: "police_blue_light",
				BaseColor: math3d.Vec4{
					X: float32(cfg.blueLightColor[0]),
					Y: float32(cfg.blueLightColor[1]),
					Z: float32(cfg.blueLightColor[2]),
					W: 1.0,
				},
				Roughness: 0.12,
				Metallic:  0.05,
				Emissive: math3d.Vec3{
					X: float32(cfg.blueLightColor[0]) * 2.4,
					Y: float32(cfg.blueLightColor[1]) * 2.4,
					Z: float32(cfg.blueLightColor[2]) * 2.4,
				},
			},
		},
		{
			name: "police_headlight",
			mesh: sc.headlight,
			mat: scenemodel.Material{
				Name: "police_headlight",
				BaseColor: math3d.Vec4{
					X: 1.0,
					Y: 0.96,
					Z: 0.86,
					W: 1.0,
				},
				Roughness: 0.10,
				Metallic:  0.05,
				Emissive: math3d.Vec3{
					X: 2.0,
					Y: 1.9,
					Z: 1.6,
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
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   sl.mesh.indices,
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.name)
		nextID++

		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(sl.mesh.indices) / 3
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
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("policecar")
	if err := root.AddChild(node); err != nil {
		return nil, MeshPolicecarReport{}, fmt.Errorf("gen mesh policecar: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"policecar": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "policecar",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := MeshPolicecarReport{
		Preset:      cfg.preset,
		Length:      cfg.length,
		Width:       cfg.width,
		Height:      cfg.height,
		WheelRadius: cfg.wheelRadius,
		PushBar:     cfg.pushBar,
		Antennas:    cfg.antennas,
		Segments:    cfg.segments,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mpcrCleanVec3(bMin),
		BoundsMax:   mpcrCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshPolicecarGLB generates a procedural police vehicle GLB and writes it atomically to outPath.
func WriteMeshPolicecarGLB(outPath string, opts MeshPolicecarOptions) (MeshPolicecarReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshPolicecarReport{}, errors.New("gen mesh policecar: output path is required")
	}

	built, rep, err := BuildMeshPolicecar(opts)
	if err != nil {
		return MeshPolicecarReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshPolicecarReport{}, fmt.Errorf("gen mesh policecar: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshPolicecarReport{}, fmt.Errorf("gen mesh policecar: mkdir: %w", err)
	}
	if err := mpcrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshPolicecarReport{}, fmt.Errorf("gen mesh policecar: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// mpcrSubmesh accumulates indexed triangles with outward unit normals and UVs.
type mpcrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mpcrSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mpcrNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mpcrSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

type mpcrVec3 struct {
	x, y, z float64
}

func mpcrAdd(a, b mpcrVec3) mpcrVec3 { return mpcrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func mpcrSub(a, b mpcrVec3) mpcrVec3 { return mpcrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func mpcrScale(a mpcrVec3, s float64) mpcrVec3 { return mpcrVec3{a.x * s, a.y * s, a.z * s} }

func mpcrDot(a, b mpcrVec3) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

func mpcrCross(a, b mpcrVec3) mpcrVec3 {
	return mpcrVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mpcrUnit(a mpcrVec3) mpcrVec3 {
	nx, ny, nz := mpcrNormalize3(a.x, a.y, a.z)
	return mpcrVec3{nx, ny, nz}
}

func mpcrOrthoBasis(axis mpcrVec3) (mpcrVec3, mpcrVec3, mpcrVec3) {
	w := mpcrUnit(axis)
	ref := mpcrVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mpcrVec3{1, 0, 0}
	}
	u := mpcrUnit(mpcrCross(ref, w))
	v := mpcrUnit(mpcrCross(w, u))
	return u, v, w
}

// mpcrAddQuadOutward adds a flat quad whose normal is guaranteed to point away from refCenter.
func mpcrAddQuadOutward(m *mpcrSubmesh, a, b, c, d, refCenter mpcrVec3) {
	e1 := mpcrSub(b, a)
	e2 := mpcrSub(c, a)
	n := mpcrCross(e1, e2)
	nl := math.Sqrt(mpcrDot(n, n))
	if nl < 1e-12 {
		return
	}
	n = mpcrScale(n, 1.0/nl)
	faceCenter := mpcrScale(mpcrAdd(mpcrAdd(a, b), mpcrAdd(c, d)), 0.25)
	if mpcrDot(n, mpcrSub(faceCenter, refCenter)) < 0 {
		n = mpcrScale(n, -1)
		b, d = d, b
	}
	ia := m.AddVertex(a.x, a.y, a.z, n.x, n.y, n.z, 0, 0)
	ib := m.AddVertex(b.x, b.y, b.z, n.x, n.y, n.z, 1, 0)
	ic := m.AddVertex(c.x, c.y, c.z, n.x, n.y, n.z, 1, 1)
	id := m.AddVertex(d.x, d.y, d.z, n.x, n.y, n.z, 0, 1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

// mpcrAddBox adds an axis-aligned box centered at (cx, cy, cz) with dimensions (sx, sy, sz).
func mpcrAddBox(m *mpcrSubmesh, cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-7 || sy <= 1e-7 || sz <= 1e-7 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := cx-hx, cx+hx
	y0, y1 := cy-hy, cy+hy
	z0, z1 := cz-hz, cz+hz
	center := mpcrVec3{cx, cy, cz}

	v000 := mpcrVec3{x0, y0, z0}
	v100 := mpcrVec3{x1, y0, z0}
	v110 := mpcrVec3{x1, y1, z0}
	v010 := mpcrVec3{x0, y1, z0}
	v001 := mpcrVec3{x0, y0, z1}
	v101 := mpcrVec3{x1, y0, z1}
	v111 := mpcrVec3{x1, y1, z1}
	v011 := mpcrVec3{x0, y1, z1}

	mpcrAddQuadOutward(m, v001, v101, v111, v011, center) // +Z
	mpcrAddQuadOutward(m, v100, v000, v010, v110, center) // -Z
	mpcrAddQuadOutward(m, v101, v100, v110, v111, center) // +X
	mpcrAddQuadOutward(m, v000, v001, v011, v010, center) // -X
	mpcrAddQuadOutward(m, v011, v111, v110, v010, center) // +Y
	mpcrAddQuadOutward(m, v000, v100, v101, v001, center) // -Y
}

// mpcrAddFrustumBox builds a sloped/tapered hexahedron between bottom rect [bx0..bx1, bz0..bz1] at y0
// and top rect [tx0..tx1, tz0..tz1] at y1, with outward normals.
func mpcrAddFrustumBox(m *mpcrSubmesh, y0, y1, bx0, bx1, bz0, bz1, tx0, tx1, tz0, tz1 float64) {
	if y1-y0 <= 1e-7 {
		return
	}
	v000 := mpcrVec3{bx0, y0, bz0}
	v100 := mpcrVec3{bx1, y0, bz0}
	v101 := mpcrVec3{bx1, y0, bz1}
	v001 := mpcrVec3{bx0, y0, bz1}

	v010 := mpcrVec3{tx0, y1, tz0}
	v110 := mpcrVec3{tx1, y1, tz0}
	v111 := mpcrVec3{tx1, y1, tz1}
	v011 := mpcrVec3{tx0, y1, tz1}

	center := mpcrVec3{
		x: 0.25 * (bx0 + bx1 + tx0 + tx1),
		y: 0.5 * (y0 + y1),
		z: 0.25 * (bz0 + bz1 + tz0 + tz1),
	}

	mpcrAddQuadOutward(m, v001, v101, v111, v011, center) // +Z front
	mpcrAddQuadOutward(m, v100, v000, v010, v110, center) // -Z rear
	mpcrAddQuadOutward(m, v101, v100, v110, v111, center) // +X right
	mpcrAddQuadOutward(m, v000, v001, v011, v010, center) // -X left
	mpcrAddQuadOutward(m, v011, v111, v110, v010, center) // +Y top
	mpcrAddQuadOutward(m, v000, v100, v101, v001, center) // -Y bottom
}

// mpcrAddCylinderOriented adds a frustum or cylinder along p0 -> p1 with outward normals and UVs.
func mpcrAddCylinderOriented(m *mpcrSubmesh, p0, p1 mpcrVec3, r0, r1 float64, sides int, rotOffset float64, flatSides, capStart, capEnd bool) {
	axis := mpcrSub(p1, p0)
	length := math.Sqrt(mpcrDot(axis, axis))
	if length < 1e-8 || sides < 3 {
		return
	}
	uAxis, vAxis, wAxis := mpcrOrthoBasis(axis)

	dr := r1 - r0
	lenM := math.Hypot(length, dr)
	nr := length / lenM
	nw := -dr / lenM

	ringPt := func(base mpcrVec3, rad, angle float64) mpcrVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		return mpcrAdd(base, mpcrAdd(mpcrScale(uAxis, rad*c), mpcrScale(vAxis, rad*s)))
	}
	ringNorm := func(angle float64) mpcrVec3 {
		c, s := math.Cos(angle), math.Sin(angle)
		radDir := mpcrAdd(mpcrScale(uAxis, c), mpcrScale(vAxis, s))
		return mpcrUnit(mpcrAdd(mpcrScale(radDir, nr), mpcrScale(wAxis, nw)))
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
		nStart := mpcrScale(wAxis, -1)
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

// mpcrAddWheel constructs a detailed pursuit wheel (beveled rubber tire + steel rim + dog-dish hubcap + 5 lug nuts).
func mpcrAddWheel(tire, trim *mpcrSubmesh, cx, cy, cz, radius, width, sideSign float64, segs int, lugRot float64) {
	hw := width * 0.5
	innerX := cx - sideSign*hw
	outerX := cx + sideSign*hw
	shoulder := width * 0.14
	treadR := radius
	sidewallR := radius * 0.92
	rimR := radius * 0.58

	// Tire inner bevel, main tread, outer bevel.
	pIn0 := mpcrVec3{innerX, cy, cz}
	pIn1 := mpcrVec3{innerX + sideSign*shoulder, cy, cz}
	pOut1 := mpcrVec3{outerX - sideSign*shoulder, cy, cz}
	pOut0 := mpcrVec3{outerX, cy, cz}

	mpcrAddCylinderOriented(tire, pIn0, pIn1, sidewallR, treadR, segs, 0, false, true, false)
	mpcrAddCylinderOriented(tire, pIn1, pOut1, treadR, treadR, segs, 0, false, false, false)
	mpcrAddCylinderOriented(tire, pOut1, pOut0, treadR, sidewallR, segs, 0, false, false, true)

	// Steel rim barrel + pursuit dog-dish center cap protruding slightly on outer face.
	rimIn := mpcrVec3{outerX - sideSign*width*0.18, cy, cz}
	rimOut := mpcrVec3{outerX + sideSign*width*0.03, cy, cz}
	capOut := mpcrVec3{outerX + sideSign*width*0.10, cy, cz}
	mpcrAddCylinderOriented(trim, rimIn, rimOut, rimR, rimR*0.95, segs, 0, false, false, true)
	mpcrAddCylinderOriented(trim, rimOut, capOut, rimR*0.56, rimR*0.44, segs, 0, false, false, true)

	// Five lug bolts around center cap.
	lugRingR := rimR * 0.72
	lugR := radius * 0.045
	for i := 0; i < 5; i++ {
		a := lugRot + 2.0*math.Pi*float64(i)/5.0
		ly := cy + lugRingR*math.Sin(a)
		lz := cz + lugRingR*math.Cos(a)
		mpcrAddCylinderOriented(trim,
			mpcrVec3{outerX + sideSign*width*0.01, ly, lz},
			mpcrVec3{outerX + sideSign*width*0.08, ly, lz},
			lugR, lugR*0.9, 6, a, true, false, true)
	}
}

// mpcrAddPushBar builds a heavy steel police front push-bumper / ram bar with rubber push pads.
func mpcrAddPushBar(trim, tire *mpcrSubmesh, barW, yBot, yTop, zFront float64, wrapGuards bool, segs int) {
	tubeR := math.Max(0.024, barW*0.028)
	uprightX := barW * 0.34
	postSegs := segs / 2
	if postSegs < 8 {
		postSegs = 8
	}

	// Twin heavy vertical push-bar uprights with rubber front pads.
	for _, sign := range []float64{-1, 1} {
		ux := sign * uprightX
		mpcrAddBox(trim, ux, 0.5*(yBot+yTop), zFront+tubeR*1.4, tubeR*2.1, yTop-yBot, tubeR*3.4)
		// Matte rubber push pad on the leading face.
		mpcrAddBox(tire, ux, 0.5*(yBot+yTop)+0.02*(yTop-yBot), zFront+tubeR*3.3, tubeR*1.65, (yTop-yBot)*0.84, tubeR*1.2)
		// Mounting struts back into front bumper.
		mpcrAddBox(trim, ux, yBot+(yTop-yBot)*0.22, zFront-tubeR*2.0, tubeR*1.6, tubeR*1.8, tubeR*5.5)
		mpcrAddBox(trim, ux, yBot+(yTop-yBot)*0.78, zFront-tubeR*1.4, tubeR*1.4, tubeR*1.6, tubeR*4.2)
	}

	// Upper and lower horizontal steel ram tubes.
	for _, frac := range []float64{0.25, 0.62, 0.90} {
		y := yBot + (yTop-yBot)*frac
		mpcrAddCylinderOriented(trim,
			mpcrVec3{-uprightX, y, zFront + tubeR*1.6},
			mpcrVec3{uprightX, y, zFront + tubeR*1.6},
			tubeR, tubeR, postSegs, 0, false, true, true)
	}

	// Optional wrap-around headlight guard wings (SUV / SWAT).
	if wrapGuards {
		wingX := barW * 0.52
		yMid := yBot + (yTop-yBot)*0.68
		yLow := yBot + (yTop-yBot)*0.30
		for _, sign := range []float64{-1, 1} {
			mpcrAddCylinderOriented(trim,
				mpcrVec3{sign * uprightX, yMid, zFront + tubeR*1.5},
				mpcrVec3{sign * wingX, yMid, zFront - tubeR*1.2},
				tubeR*0.82, tubeR*0.82, postSegs, 0, false, true, true)
			mpcrAddCylinderOriented(trim,
				mpcrVec3{sign * uprightX, yLow, zFront + tubeR*1.5},
				mpcrVec3{sign * wingX, yLow, zFront - tubeR*1.2},
				tubeR*0.82, tubeR*0.82, postSegs, 0, false, true, true)
			mpcrAddCylinderOriented(trim,
				mpcrVec3{sign * wingX, yLow, zFront - tubeR*1.2},
				mpcrVec3{sign * wingX, yMid, zFront - tubeR*1.2},
				tubeR*0.82, tubeR*0.82, postSegs, 0, false, true, true)
		}
	}
}

// mpcrAddLightbar builds an aerodynamic roof emergency lightbar with glowing red (left) and blue (right) pods.
func mpcrAddLightbar(trim, redLight, blueLight, headlight *mpcrSubmesh, yRoof, zPos, barW, barH, barD float64, flush bool, segs int) {
	footH := barH * 0.34
	if flush {
		footH = barH * 0.18
	}
	podY := yRoof + footH + (barH-footH)*0.5
	podH := barH - footH
	halfW := barW * 0.5

	// Mounting feet / rail brackets.
	for _, sign := range []float64{-1, 1} {
		mpcrAddBox(trim, sign*halfW*0.76, yRoof+footH*0.5, zPos, barW*0.09, footH, barD*0.76)
	}
	// Central speaker/controller housing.
	centerW := barW * 0.16
	mpcrAddBox(trim, 0, podY, zPos, centerW, podH*0.92, barD*0.94)
	// Front white takedown LED strip in center housing.
	mpcrAddBox(headlight, 0, podY, zPos+barD*0.48, centerW*0.72, podH*0.52, barD*0.10)

	// Left emissive RED lightbar pod (-X) and right emissive BLUE lightbar pod (+X).
	podW := (barW - centerW) * 0.46
	podCenterX := centerW*0.5 + podW*0.5
	mpcrAddFrustumBox(redLight,
		yRoof+footH, yRoof+barH,
		-podCenterX-podW*0.5, -podCenterX+podW*0.5, zPos-barD*0.5, zPos+barD*0.5,
		-podCenterX-podW*0.44, -podCenterX+podW*0.46, zPos-barD*0.38, zPos+barD*0.38)
	mpcrAddFrustumBox(blueLight,
		yRoof+footH, yRoof+barH,
		podCenterX-podW*0.5, podCenterX+podW*0.5, zPos-barD*0.5, zPos+barD*0.5,
		podCenterX-podW*0.46, podCenterX+podW*0.44, zPos-barD*0.38, zPos+barD*0.38)

	// Rounded aerodynamic endcaps on outer tips.
	capSegs := segs / 2
	if capSegs < 8 {
		capSegs = 8
	}
	capR := math.Min(podH, barD) * 0.45
	mpcrAddCylinderOriented(redLight,
		mpcrVec3{-podCenterX - podW*0.46, podY, zPos},
		mpcrVec3{-halfW - capR*0.4, podY, zPos},
		capR, capR*0.65, capSegs, 0, false, false, true)
	mpcrAddCylinderOriented(blueLight,
		mpcrVec3{podCenterX + podW*0.46, podY, zPos},
		mpcrVec3{halfW + capR*0.4, podY, zPos},
		capR, capR*0.65, capSegs, 0, false, false, true)
}

// mpcrAddSpotlight adds an A-pillar mounted police search spotlight.
func mpcrAddSpotlight(trim, headlight *mpcrSubmesh, xMount, yMount, zMount, sideSign, yawBias float64, segs int) {
	lampSegs := segs / 2
	if lampSegs < 8 {
		lampSegs = 8
	}
	// Mounting bracket stalk from A-pillar outward.
	p0 := mpcrVec3{xMount, yMount, zMount}
	p1 := mpcrVec3{xMount + sideSign*0.09, yMount + 0.03, zMount + 0.02}
	mpcrAddCylinderOriented(trim, p0, p1, 0.016, 0.014, 8, 0, false, true, true)

	// Bullet lamp housing aimed forward with subtle deterministic yaw.
	dir := mpcrUnit(mpcrVec3{sideSign * (0.12 + yawBias), 0.03, 1.0})
	back := mpcrSub(p1, mpcrScale(dir, 0.08))
	rim := mpcrAdd(p1, mpcrScale(dir, 0.045))
	lens := mpcrAdd(p1, mpcrScale(dir, 0.060))
	mpcrAddCylinderOriented(trim, back, rim, 0.032, 0.068, lampSegs, 0, false, true, true)
	mpcrAddCylinderOriented(headlight, rim, lens, 0.060, 0.056, lampSegs, 0, false, false, true)
}

// mpcrAddAntennas places tapered whip antennas with magnetic/coil bases.
func mpcrAddAntennas(trim *mpcrSubmesh, count int, yBase, zBase, spanX, whipH float64, rng *mpcrRNG, segs int) {
	if count <= 0 {
		return
	}
	antSegs := 8
	if segs < 12 {
		antSegs = 6
	}
	for i := 0; i < count; i++ {
		var x float64
		if count == 1 {
			x = 0
		} else {
			t := float64(i)/float64(count-1)*2.0 - 1.0
			x = t * spanX * 0.5
		}
		leanZ := -0.04 - rng.Float64()*0.05
		leanX := (rng.Float64() - 0.5) * 0.03
		h := whipH * (0.92 + rng.Float64()*0.16)

		// Magnetic mount base + spring coil.
		p0 := mpcrVec3{x, yBase, zBase}
		p1 := mpcrVec3{x, yBase + 0.035, zBase}
		p2 := mpcrVec3{x + leanX*0.3, yBase + 0.085, zBase + leanZ*0.3}
		p3 := mpcrVec3{x + leanX, yBase + h, zBase + leanZ}
		mpcrAddCylinderOriented(trim, p0, p1, 0.026, 0.020, antSegs, 0, false, true, true)
		mpcrAddCylinderOriented(trim, p1, p2, 0.012, 0.009, antSegs, 0, false, false, true)
		mpcrAddCylinderOriented(trim, p2, p3, 0.006, 0.0025, antSegs, 0, false, false, true)
	}
}

// mpcrBuildCruiser constructs a classic black-and-white two-tone American patrol sedan cruiser.
func mpcrBuildCruiser(cfg mpcrNormalizedOpts, rng *mpcrRNG, sc *mpcrScene) {
	L, W, H, R := cfg.length, cfg.width, cfg.height, cfg.wheelRadius
	segs := cfg.segments

	groundY := R * 0.56
	beltY := groundY + (H-groundY)*0.48
	roofY := H - 0.135
	if roofY < beltY+0.34 {
		roofY = beltY + 0.34
	}
	lightbarH := H - roofY
	if lightbarH < 0.09 {
		lightbarH = 0.09
	}

	wheelZFront := L * 0.31
	wheelZRear := -L * 0.30
	wheelTrackX := W*0.5 - W*0.095
	wheelW := W * 0.13

	// 1. Lower chassis floorpan & rocker sill (primary black).
	mpcrAddBox(sc.primary, 0, groundY+0.10, 0, W*0.92, 0.20, L*0.92)

	// 2. Front hood & fenders (primary black).
	hoodZ0 := L * 0.14
	hoodZ1 := L * 0.48
	mpcrAddFrustumBox(sc.primary,
		groundY+0.12, beltY-0.02,
		-W*0.49, W*0.49, hoodZ0, hoodZ1,
		-W*0.45, W*0.45, hoodZ0, hoodZ1-0.05)

	// 3. Rear trunk deck & rear quarter panels (primary black).
	trunkZ0 := -L * 0.48
	trunkZ1 := -L * 0.18
	mpcrAddFrustumBox(sc.primary,
		groundY+0.12, beltY-0.01,
		-W*0.49, W*0.49, trunkZ0, trunkZ1,
		-W*0.45, W*0.45, trunkZ0+0.04, trunkZ1)

	// 4. Contrasting WHITE center door body section (classic black-and-white two-tone).
	mpcrAddFrustumBox(sc.secondary,
		groundY+0.12, beltY,
		-W*0.50, W*0.50, trunkZ1, hoodZ0,
		-W*0.46, W*0.46, trunkZ1, hoodZ0)

	// Door beltline trim molding & handles.
	for _, sign := range []float64{-1, 1} {
		mpcrAddBox(sc.trim, sign*W*0.49, groundY+(beltY-groundY)*0.55, -0.02*L, 0.025, 0.04, L*0.40)
		mpcrAddBox(sc.trim, sign*W*0.475, beltY-0.09, 0.03*L, 0.03, 0.028, 0.11)
		mpcrAddBox(sc.trim, sign*W*0.475, beltY-0.09, -0.11*L, 0.03, 0.028, 0.11)
	}

	// 5. Greenhouse cabin (tinted glass core + contrasting white roof panel & B-pillars).
	cabBotZ0, cabBotZ1 := -L*0.23, L*0.18
	cabTopZ0, cabTopZ1 := -L*0.14, L*0.07
	mpcrAddFrustumBox(sc.glass,
		beltY-0.02, roofY-0.04,
		-W*0.43, W*0.43, cabBotZ0, cabBotZ1,
		-W*0.36, W*0.36, cabTopZ0, cabTopZ1)

	// Contrasting WHITE roof cap.
	mpcrAddFrustumBox(sc.secondary,
		roofY-0.05, roofY,
		-W*0.38, W*0.38, cabTopZ0-0.02, cabTopZ1+0.02,
		-W*0.35, W*0.35, cabTopZ0+0.01, cabTopZ1-0.01)

	// A, B, C pillars (white B-pillar, black A/C pillars).
	for _, sign := range []float64{-1, 1} {
		mpcrAddCylinderOriented(sc.primary,
			mpcrVec3{sign * W * 0.42, beltY, cabBotZ1 - 0.02},
			mpcrVec3{sign * W * 0.36, roofY - 0.02, cabTopZ1},
			0.032, 0.028, 6, 0, true, true, true)
		mpcrAddCylinderOriented(sc.secondary,
			mpcrVec3{sign * W * 0.43, beltY, -L * 0.03},
			mpcrVec3{sign * W * 0.37, roofY - 0.02, -L * 0.03},
			0.036, 0.032, 6, 0, true, true, true)
		mpcrAddCylinderOriented(sc.primary,
			mpcrVec3{sign * W * 0.42, beltY, cabBotZ0 + 0.02},
			mpcrVec3{sign * W * 0.36, roofY - 0.02, cabTopZ0},
			0.042, 0.036, 6, 0, true, true, true)
		// Side mirrors.
		mpcrAddBox(sc.primary, sign*W*0.51, beltY+0.04, cabBotZ1-0.07, 0.14, 0.08, 0.09)
	}

	// 6. Front & rear bumpers, radiator grille, headlights, taillights, dual exhausts.
	mpcrAddBox(sc.primary, 0, groundY+0.18, L*0.49, W*0.96, 0.22, 0.12)
	mpcrAddBox(sc.primary, 0, groundY+0.18, -L*0.49, W*0.96, 0.22, 0.12)
	// Front grille & horizontal bars.
	mpcrAddBox(sc.trim, 0, groundY+(beltY-groundY)*0.58, L*0.485, W*0.46, (beltY-groundY)*0.34, 0.05)
	// Headlights (+Z).
	for _, sign := range []float64{-1, 1} {
		mpcrAddBox(sc.headlight, sign*W*0.35, groundY+(beltY-groundY)*0.62, L*0.488, W*0.18, 0.11, 0.05)
		// Taillights (-Z).
		mpcrAddBox(sc.redLight, sign*W*0.34, groundY+(beltY-groundY)*0.65, -L*0.488, W*0.20, 0.12, 0.05)
		// Dual exhaust tips.
		mpcrAddCylinderOriented(sc.trim,
			mpcrVec3{sign * W * 0.26, groundY + 0.06, -L * 0.46},
			mpcrVec3{sign * W * 0.26, groundY + 0.06, -L * 0.515},
			0.032, 0.032, 10, 0, false, false, true)
	}

	// 7. Four steel pursuit wheels.
	lugRot := rng.Float64() * math.Pi * 2.0
	for _, wz := range []float64{wheelZFront, wheelZRear} {
		for _, sign := range []float64{-1, 1} {
			mpcrAddWheel(sc.tire, sc.trim, sign*wheelTrackX, R, wz, R, wheelW, sign, segs, lugRot)
		}
	}

	// 8. Heavy front steel push-bumper ram bar.
	if cfg.pushBar {
		mpcrAddPushBar(sc.trim, sc.tire, W*0.56, groundY+0.06, beltY-0.02, L*0.50, false, segs)
	}

	// 9. A-pillar side spotlight (driver side -X).
	mpcrAddSpotlight(sc.trim, sc.headlight, -W*0.44, beltY+0.11, cabBotZ1-0.06, -1, (rng.Float64()-0.5)*0.15, segs)

	// 10. Aerodynamic glowing red-and-blue roof lightbar.
	mpcrAddLightbar(sc.trim, sc.redLight, sc.blueLight, sc.headlight,
		roofY, -L*0.02, W*0.66, lightbarH, 0.26, false, segs)

	// 11. Whip trunk antennas.
	mpcrAddAntennas(sc.trim, cfg.antennas, beltY-0.01, -L*0.36, W*0.52, H*0.44, rng, segs)
}

// mpcrBuildSUV constructs a tactical police interceptor utility SUV with wide push-bar,
// roof rack lightbar, and reinforced side steps.
func mpcrBuildSUV(cfg mpcrNormalizedOpts, rng *mpcrRNG, sc *mpcrScene) {
	L, W, H, R := cfg.length, cfg.width, cfg.height, cfg.wheelRadius
	segs := cfg.segments

	groundY := R * 0.66
	beltY := groundY + (H-groundY)*0.48
	roofY := H - 0.145
	if roofY < beltY+0.42 {
		roofY = beltY + 0.42
	}
	lightbarH := H - roofY
	if lightbarH < 0.10 {
		lightbarH = 0.10
	}

	wheelZFront := L * 0.31
	wheelZRear := -L * 0.30
	wheelTrackX := W*0.5 - W*0.095
	wheelW := W * 0.145

	// 1. Lower chassis & fender flares (primary black).
	mpcrAddBox(sc.primary, 0, groundY+0.12, 0, W*0.92, 0.24, L*0.94)

	// 2. Front hood & engine bay (primary black).
	hoodZ0 := L * 0.16
	hoodZ1 := L * 0.48
	mpcrAddFrustumBox(sc.primary,
		groundY+0.14, beltY,
		-W*0.49, W*0.49, hoodZ0, hoodZ1,
		-W*0.46, W*0.46, hoodZ0, hoodZ1-0.03)

	// 3. Rear cargo quarters (primary black).
	rearZ0 := -L * 0.48
	rearZ1 := -L * 0.22
	mpcrAddFrustumBox(sc.primary,
		groundY+0.14, beltY+0.02,
		-W*0.49, W*0.49, rearZ0, rearZ1,
		-W*0.47, W*0.47, rearZ0+0.02, rearZ1)

	// 4. Contrasting WHITE side doors (two-tone interceptor SUV).
	mpcrAddFrustumBox(sc.secondary,
		groundY+0.14, beltY+0.02,
		-W*0.50, W*0.50, rearZ1, hoodZ0,
		-W*0.47, W*0.47, rearZ1, hoodZ0)

	// 5. Tall upright SUV cabin greenhouse + contrasting white roof.
	cabBotZ0, cabBotZ1 := -L*0.46, L*0.18
	cabTopZ0, cabTopZ1 := -L*0.41, L*0.08
	mpcrAddFrustumBox(sc.glass,
		beltY, roofY-0.05,
		-W*0.45, W*0.45, cabBotZ0, cabBotZ1,
		-W*0.41, W*0.41, cabTopZ0, cabTopZ1)

	mpcrAddFrustumBox(sc.secondary,
		roofY-0.06, roofY,
		-W*0.42, W*0.42, cabTopZ0-0.02, cabTopZ1+0.02,
		-W*0.40, W*0.40, cabTopZ0, cabTopZ1)

	// A, B, C, D pillars + roof rails + reinforced side running steps.
	for _, sign := range []float64{-1, 1} {
		mpcrAddCylinderOriented(sc.primary,
			mpcrVec3{sign * W * 0.44, beltY, cabBotZ1 - 0.02},
			mpcrVec3{sign * W * 0.40, roofY - 0.02, cabTopZ1},
			0.036, 0.032, 6, 0, true, true, true)
		mpcrAddCylinderOriented(sc.secondary,
			mpcrVec3{sign * W * 0.45, beltY, -L * 0.02},
			mpcrVec3{sign * W * 0.41, roofY - 0.02, -L * 0.02},
			0.040, 0.036, 6, 0, true, true, true)
		mpcrAddCylinderOriented(sc.primary,
			mpcrVec3{sign * W * 0.45, beltY, -L * 0.24},
			mpcrVec3{sign * W * 0.41, roofY - 0.02, -L * 0.24},
			0.044, 0.040, 6, 0, true, true, true)
		mpcrAddCylinderOriented(sc.primary,
			mpcrVec3{sign * W * 0.44, beltY, cabBotZ0 + 0.03},
			mpcrVec3{sign * W * 0.40, roofY - 0.02, cabTopZ0 + 0.02},
			0.046, 0.042, 6, 0, true, true, true)

		// Roof rack side rails.
		mpcrAddBox(sc.trim, sign*W*0.36, roofY+0.035, -L*0.18, 0.04, 0.05, L*0.46)
		// Reinforced side running boards.
		mpcrAddBox(sc.trim, sign*W*0.51, groundY+0.04, -L*0.02, 0.14, 0.06, L*0.44)
		// Side mirrors.
		mpcrAddBox(sc.primary, sign*W*0.52, beltY+0.06, cabBotZ1-0.08, 0.15, 0.11, 0.10)
	}

	// 6. Front/rear bumpers, heavy SUV grille, headlights, taillights, rear strobes.
	mpcrAddBox(sc.trim, 0, groundY+0.18, L*0.49, W*0.97, 0.25, 0.14)
	mpcrAddBox(sc.trim, 0, groundY+0.18, -L*0.49, W*0.97, 0.25, 0.14)
	mpcrAddBox(sc.trim, 0, groundY+(beltY-groundY)*0.62, L*0.486, W*0.50, (beltY-groundY)*0.40, 0.06)
	for _, sign := range []float64{-1, 1} {
		mpcrAddBox(sc.headlight, sign*W*0.36, groundY+(beltY-groundY)*0.68, L*0.49, W*0.18, 0.13, 0.05)
		mpcrAddBox(sc.redLight, sign*W*0.40, groundY+(beltY-groundY)*0.72, -L*0.49, W*0.13, 0.24, 0.05)
	}
	// Rear tailgate emergency strobes.
	mpcrAddBox(sc.redLight, -W*0.20, roofY-0.10, cabTopZ0-0.03, W*0.18, 0.06, 0.04)
	mpcrAddBox(sc.blueLight, W*0.20, roofY-0.10, cabTopZ0-0.03, W*0.18, 0.06, 0.04)

	// 7. Heavy utility interceptor wheels.
	lugRot := rng.Float64() * math.Pi * 2.0
	for _, wz := range []float64{wheelZFront, wheelZRear} {
		for _, sign := range []float64{-1, 1} {
			mpcrAddWheel(sc.tire, sc.trim, sign*wheelTrackX, R, wz, R, wheelW, sign, segs, lugRot)
		}
	}

	// 8. Wide wrap-around steel push-bar.
	if cfg.pushBar {
		mpcrAddPushBar(sc.trim, sc.tire, W*0.76, groundY+0.08, beltY+0.02, L*0.50, true, segs)
	}

	// 9. Twin A-pillar spotlights.
	mpcrAddSpotlight(sc.trim, sc.headlight, -W*0.45, beltY+0.14, cabBotZ1-0.07, -1, (rng.Float64()-0.5)*0.12, segs)

	// 10. Roof rack emergency lightbar.
	mpcrAddLightbar(sc.trim, sc.redLight, sc.blueLight, sc.headlight,
		roofY, L*0.02, W*0.72, lightbarH, 0.28, false, segs)

	// 11. Rear roof whip antennas.
	mpcrAddAntennas(sc.trim, cfg.antennas, roofY, -L*0.34, W*0.56, H*0.36, rng, segs)
}

// mpcrBuildSWAT constructs a heavily armored dark-navy SWAT BearCat tactical rescue van
// with sloped ballistic hood, roof gun/observation hatch, side running boards, heavy steel ram, and emergency strobes.
func mpcrBuildSWAT(cfg mpcrNormalizedOpts, rng *mpcrRNG, sc *mpcrScene) {
	L, W, H, R := cfg.length, cfg.width, cfg.height, cfg.wheelRadius
	segs := cfg.segments

	groundY := R * 0.72
	beltY := groundY + (H-groundY)*0.50
	hatchH := 0.22
	roofY := H - hatchH
	if roofY < beltY+0.55 {
		roofY = beltY + 0.55
	}

	wheelZFront := L * 0.30
	wheelZRear := -L * 0.28
	wheelTrackX := W*0.5 - W*0.095
	wheelW := W * 0.16

	// 1. Armored V-hull underbody & heavy chassis.
	mpcrAddBox(sc.trim, 0, groundY+0.12, 0, W*0.86, 0.24, L*0.92)

	// 2. Sloped ballistic armored hood (+Z).
	hoodZ0 := L * 0.18
	hoodZ1 := L * 0.48
	mpcrAddFrustumBox(sc.primary,
		groundY+0.16, beltY-0.04,
		-W*0.47, W*0.47, hoodZ0, hoodZ1,
		-W*0.43, W*0.43, hoodZ0, hoodZ1-0.12)
	// Armored engine louver panel on top of hood.
	mpcrAddBox(sc.secondary, 0, beltY-0.03, (hoodZ0+hoodZ1)*0.5, W*0.52, 0.04, (hoodZ1-hoodZ0)*0.56)

	// 3. Main armored troop compartment (angular faceted ballistic hull).
	bodyZ0 := -L * 0.47
	bodyZ1 := hoodZ0 + 0.04
	mpcrAddFrustumBox(sc.primary,
		groundY+0.16, beltY+0.04,
		-W*0.49, W*0.49, bodyZ0, bodyZ1,
		-W*0.49, W*0.49, bodyZ0, bodyZ1)
	mpcrAddFrustumBox(sc.primary,
		beltY+0.04, roofY,
		-W*0.49, W*0.49, bodyZ0, bodyZ1,
		-W*0.44, W*0.44, bodyZ0+0.08, bodyZ1-0.14)

	// Contrasting tactical armor side appliqué plates & wheel arch armor skirts.
	for _, sign := range []float64{-1, 1} {
		mpcrAddBox(sc.secondary, sign*W*0.495, groundY+(beltY-groundY)*0.58, -L*0.14, 0.04, (beltY-groundY)*0.52, L*0.54)
		// Armored slit viewport windows along troop bay.
		for _, wz := range []float64{-L * 0.34, -L * 0.18, -L * 0.02} {
			mpcrAddBox(sc.trim, sign*W*0.475, beltY+(roofY-beltY)*0.48, wz, 0.05, 0.24, 0.38)
			mpcrAddBox(sc.glass, sign*W*0.485, beltY+(roofY-beltY)*0.48, wz, 0.04, 0.16, 0.30)
		}
		// Heavy steel side running boards & tactical grab handles.
		mpcrAddBox(sc.trim, sign*W*0.53, groundY+0.04, -L*0.10, 0.20, 0.07, L*0.58)
		mpcrAddCylinderOriented(sc.trim,
			mpcrVec3{sign * W * 0.48, roofY - 0.08, -L * 0.40},
			mpcrVec3{sign * W * 0.48, roofY - 0.08, L * 0.08},
			0.022, 0.022, 8, 0, false, true, true)
	}

	// 4. Split armored ballistic windshield (+Z).
	for _, sign := range []float64{-1, 1} {
		bx0, bx1 := 0.04, W*0.40
		tx0, tx1 := 0.04, W*0.37
		if sign < 0 {
			bx0, bx1 = -bx1, -bx0
			tx0, tx1 = -tx1, -tx0
		}
		mpcrAddFrustumBox(sc.glass,
			beltY+0.08, roofY-0.12,
			bx0, bx1, bodyZ1-0.02, bodyZ1+0.02,
			tx0, tx1, bodyZ1-0.14, bodyZ1-0.10)
	}

	// 5. Roof armored gun / observation hatch turret ring.
	turretZ := -L * 0.08
	turretR := W * 0.26
	mpcrAddCylinderOriented(sc.secondary,
		mpcrVec3{0, roofY, turretZ},
		mpcrVec3{0, roofY + hatchH*0.58, turretZ},
		turretR, turretR*0.94, segs, 0, false, false, true)
	// Hinged armored blast shield lid on hatch.
	mpcrAddBox(sc.trim, 0, roofY+hatchH*0.78, turretZ+turretR*0.65, turretR*1.35, hatchH*0.44, 0.08)

	// 6. Heavy armored bumpers, grille slats, headlights, taillights, and perimeter emergency strobes.
	mpcrAddBox(sc.trim, 0, groundY+0.20, L*0.49, W*0.96, 0.30, 0.16)
	mpcrAddBox(sc.trim, 0, groundY+0.20, -L*0.485, W*0.96, 0.30, 0.16)
	mpcrAddBox(sc.trim, 0, groundY+(beltY-groundY)*0.56, L*0.48, W*0.48, (beltY-groundY)*0.40, 0.08)

	for _, sign := range []float64{-1, 1} {
		mpcrAddBox(sc.headlight, sign*W*0.36, groundY+(beltY-groundY)*0.62, L*0.485, W*0.14, 0.12, 0.05)
		mpcrAddBox(sc.redLight, sign*W*0.38, groundY+(beltY-groundY)*0.64, -L*0.485, W*0.14, 0.18, 0.05)
	}
	// Front roof-brow & grille strobes (red left, blue right).
	mpcrAddBox(sc.redLight, -W*0.26, roofY-0.06, bodyZ1-0.12, W*0.20, 0.07, 0.06)
	mpcrAddBox(sc.blueLight, W*0.26, roofY-0.06, bodyZ1-0.12, W*0.20, 0.07, 0.06)
	mpcrAddBox(sc.redLight, -W*0.14, groundY+(beltY-groundY)*0.66, L*0.492, W*0.11, 0.06, 0.04)
	mpcrAddBox(sc.blueLight, W*0.14, groundY+(beltY-groundY)*0.66, L*0.492, W*0.11, 0.06, 0.04)
	// Rear roof strobes.
	mpcrAddBox(sc.redLight, -W*0.26, roofY-0.06, bodyZ0+0.06, W*0.20, 0.07, 0.06)
	mpcrAddBox(sc.blueLight, W*0.26, roofY-0.06, bodyZ0+0.06, W*0.20, 0.07, 0.06)

	// 7. Heavy off-road armored tires.
	lugRot := rng.Float64() * math.Pi * 2.0
	for _, wz := range []float64{wheelZFront, wheelZRear} {
		for _, sign := range []float64{-1, 1} {
			mpcrAddWheel(sc.tire, sc.trim, sign*wheelTrackX, R, wz, R, wheelW, sign, segs, lugRot)
		}
	}

	// 8. Heavy steel battering ram push-bar.
	if cfg.pushBar {
		mpcrAddPushBar(sc.trim, sc.tire, W*0.72, groundY+0.08, beltY+0.04, L*0.51, true, segs)
		// Central battering ram beam protruding forward.
		mpcrAddCylinderOriented(sc.trim,
			mpcrVec3{0, groundY + (beltY-groundY)*0.48, L * 0.48},
			mpcrVec3{0, groundY + (beltY-groundY)*0.48, L*0.51 + 0.36},
			0.065, 0.055, 8, 0, true, false, true)
	}

	// 9. Tactical whip communication antennas on rear roof.
	mpcrAddAntennas(sc.trim, cfg.antennas, roofY, -L*0.38, W*0.64, H*0.34, rng, segs)
}

// mpcrBuildPursuit constructs a low-slung sleek highway interceptor sports coupe with
// rear wing spoiler, flush LED roof lightbar, and aggressive front splitter.
func mpcrBuildPursuit(cfg mpcrNormalizedOpts, rng *mpcrRNG, sc *mpcrScene) {
	L, W, H, R := cfg.length, cfg.width, cfg.height, cfg.wheelRadius
	segs := cfg.segments

	groundY := R * 0.44
	beltY := groundY + (H-groundY)*0.49
	roofY := H - 0.075
	if roofY < beltY+0.28 {
		roofY = beltY + 0.28
	}
	lightbarH := H - roofY
	if lightbarH < 0.065 {
		lightbarH = 0.065
	}

	wheelZFront := L * 0.31
	wheelZRear := -L * 0.30
	wheelTrackX := W*0.5 - W*0.095
	wheelW := W * 0.145

	// 1. Low-slung chassis & aggressive front splitter + rear diffuser.
	mpcrAddBox(sc.primary, 0, groundY+0.07, 0, W*0.94, 0.14, L*0.94)
	mpcrAddBox(sc.trim, 0, groundY+0.03, L*0.49, W*0.98, 0.04, 0.18)
	mpcrAddBox(sc.trim, 0, groundY+0.06, -L*0.48, W*0.88, 0.10, 0.16)

	// 2. Sculpted sloped long hood (primary black).
	hoodZ0 := L * 0.10
	hoodZ1 := L * 0.48
	mpcrAddFrustumBox(sc.primary,
		groundY+0.09, beltY-0.05,
		-W*0.49, W*0.49, hoodZ0, hoodZ1,
		-W*0.44, W*0.44, hoodZ0, hoodZ1-0.08)

	// 3. Wide rear haunches & fastback deck (primary black).
	rearZ0 := -L * 0.48
	rearZ1 := -L * 0.20
	mpcrAddFrustumBox(sc.primary,
		groundY+0.09, beltY+0.02,
		-W*0.50, W*0.50, rearZ0, rearZ1,
		-W*0.45, W*0.45, rearZ0+0.04, rearZ1)

	// 4. Contrasting WHITE sports coupe doors & side intake aero blade.
	mpcrAddFrustumBox(sc.secondary,
		groundY+0.09, beltY,
		-W*0.495, W*0.495, rearZ1, hoodZ0,
		-W*0.45, W*0.45, rearZ1, hoodZ0)

	// 5. Sleek fastback canopy greenhouse & contrasting white roof.
	cabBotZ0, cabBotZ1 := -L*0.32, L*0.16
	cabTopZ0, cabTopZ1 := -L*0.12, L*0.04
	mpcrAddFrustumBox(sc.glass,
		beltY-0.02, roofY-0.03,
		-W*0.42, W*0.42, cabBotZ0, cabBotZ1,
		-W*0.33, W*0.33, cabTopZ0, cabTopZ1)

	mpcrAddFrustumBox(sc.secondary,
		roofY-0.04, roofY,
		-W*0.34, W*0.34, cabTopZ0-0.02, cabTopZ1+0.02,
		-W*0.32, W*0.32, cabTopZ0, cabTopZ1)

	// 6. Rear wing spoiler on twin pylons.
	wingY := beltY + 0.16
	wingZ := -L * 0.43
	mpcrAddBox(sc.primary, 0, wingY, wingZ, W*0.88, 0.035, 0.22)
	for _, sign := range []float64{-1, 1} {
		// Spoiler endplates & pylons.
		mpcrAddBox(sc.secondary, sign*W*0.44, wingY, wingZ, 0.025, 0.10, 0.24)
		mpcrAddBox(sc.trim, sign*W*0.24, beltY+0.08, wingZ+0.02, 0.035, 0.16, 0.14)
		// Aero side mirrors.
		mpcrAddBox(sc.primary, sign*W*0.49, beltY+0.03, cabBotZ1-0.06, 0.13, 0.06, 0.08)
		// Quad sports exhaust tips.
		mpcrAddCylinderOriented(sc.trim,
			mpcrVec3{sign * W * 0.28, groundY + 0.07, -L * 0.46},
			mpcrVec3{sign * W * 0.28, groundY + 0.07, -L * 0.51},
			0.030, 0.030, 10, 0, false, false, true)
		mpcrAddCylinderOriented(sc.trim,
			mpcrVec3{sign * W * 0.20, groundY + 0.07, -L * 0.46},
			mpcrVec3{sign * W * 0.20, groundY + 0.07, -L * 0.51},
			0.030, 0.030, 10, 0, false, false, true)
	}

	// 7. Aggressive LED headlights & full-width rear taillight bar.
	for _, sign := range []float64{-1, 1} {
		mpcrAddBox(sc.headlight, sign*W*0.35, groundY+(beltY-groundY)*0.56, L*0.48, W*0.20, 0.07, 0.05)
	}
	mpcrAddBox(sc.redLight, 0, groundY+(beltY-groundY)*0.68, -L*0.482, W*0.84, 0.07, 0.04)

	// 8. Low-profile wide pursuit wheels.
	lugRot := rng.Float64() * math.Pi * 2.0
	for _, wz := range []float64{wheelZFront, wheelZRear} {
		for _, sign := range []float64{-1, 1} {
			mpcrAddWheel(sc.tire, sc.trim, sign*wheelTrackX, R, wz, R, wheelW, sign, segs, lugRot)
		}
	}

	// 9. Optional low-profile interceptor push-bar.
	if cfg.pushBar {
		mpcrAddPushBar(sc.trim, sc.tire, W*0.48, groundY+0.04, beltY-0.06, L*0.49, false, segs)
	}

	// 10. Flush aerodynamic LED roof lightbar.
	mpcrAddLightbar(sc.trim, sc.redLight, sc.blueLight, sc.headlight,
		roofY, -L*0.03, W*0.58, lightbarH, 0.20, true, segs)

	// 11. Low-drag rear deck whip antennas.
	mpcrAddAntennas(sc.trim, cfg.antennas, beltY+0.01, -L*0.34, W*0.44, H*0.36, rng, segs)
}

// mpcrBuildSpinner constructs a Blade-Runner / cyberpunk flying police hover-cruiser
// with shrouded front-wheel hover-pods, gullwing cabin, and glowing red/blue holo lightbar.
func mpcrBuildSpinner(cfg mpcrNormalizedOpts, rng *mpcrRNG, sc *mpcrScene) {
	L, W, H, R := cfg.length, cfg.width, cfg.height, cfg.wheelRadius
	segs := cfg.segments

	hoverClearance := R * 0.45
	beltY := hoverClearance + (H-hoverClearance)*0.48
	roofY := H - 0.11
	if roofY < beltY+0.34 {
		roofY = beltY + 0.34
	}
	lightbarH := H - roofY
	if lightbarH < 0.08 {
		lightbarH = 0.08
	}

	// 1. Sleek cyberpunk wedge fuselage (primary metallic slate-navy).
	mpcrAddFrustumBox(sc.primary,
		hoverClearance+0.06, beltY,
		-W*0.36, W*0.36, -L*0.46, L*0.48,
		-W*0.32, W*0.32, -L*0.42, L*0.42)

	// Contrasting silver-white armored side sponsons & nose cowl.
	mpcrAddFrustumBox(sc.secondary,
		hoverClearance+0.12, beltY+0.04,
		-W*0.40, W*0.40, -L*0.32, L*0.18,
		-W*0.34, W*0.34, -L*0.28, L*0.14)

	// 2. Gullwing glazed canopy cabin.
	cabBotZ0, cabBotZ1 := -L*0.26, L*0.24
	cabTopZ0, cabTopZ1 := -L*0.14, L*0.06
	mpcrAddFrustumBox(sc.glass,
		beltY-0.02, roofY-0.03,
		-W*0.33, W*0.33, cabBotZ0, cabBotZ1,
		-W*0.25, W*0.25, cabTopZ0, cabTopZ1)

	// Gullwing central roof spine & door frames.
	mpcrAddBox(sc.secondary, 0, roofY-0.02, -L*0.04, W*0.20, 0.05, L*0.24)
	for _, sign := range []float64{-1, 1} {
		mpcrAddCylinderOriented(sc.trim,
			mpcrVec3{sign * W * 0.32, beltY, cabBotZ1 - 0.04},
			mpcrVec3{sign * W * 0.24, roofY - 0.02, cabTopZ1},
			0.028, 0.024, 6, 0, true, true, true)
		mpcrAddCylinderOriented(sc.trim,
			mpcrVec3{sign * W * 0.32, beltY, cabBotZ0 + 0.04},
			mpcrVec3{sign * W * 0.24, roofY - 0.02, cabTopZ0},
			0.032, 0.028, 6, 0, true, true, true)
	}

	// 3. Shrouded front-wheel hover-pods (+Z) with articulated struts & glowing downward hover cores.
	frontPodZ := L * 0.28
	rearPodZ := -L * 0.30
	podX := W * 0.44
	podW := W * 0.18
	podH := R * 1.65
	podL := R * 2.55

	for _, sign := range []float64{-1, 1} {
		// Front shrouded hover-wheel nacelle.
		mpcrAddFrustumBox(sc.primary,
			0.04, 0.04+podH,
			sign*podX-podW*0.5, sign*podX+podW*0.5, frontPodZ-podL*0.5, frontPodZ+podL*0.5,
			sign*podX-podW*0.42, sign*podX+podW*0.42, frontPodZ-podL*0.42, frontPodZ+podL*0.38)
		// White tactical stripe cap on hover-pod.
		mpcrAddBox(sc.secondary, sign*podX, 0.04+podH+0.02, frontPodZ-podL*0.04, podW*0.76, 0.04, podL*0.62)
		// Internal recessed hover-wheel / ducted fan turbine.
		mpcrAddCylinderOriented(sc.tire,
			mpcrVec3{sign*podX - podW*0.36, R, frontPodZ},
			mpcrVec3{sign*podX + podW*0.36, R, frontPodZ},
			R*0.86, R*0.86, segs, 0, false, true, true)
		// Downward glowing blue anti-grav emitter ring at bottom of pod (grounds at Y=0).
		mpcrAddCylinderOriented(sc.blueLight,
			mpcrVec3{sign * podX, 0.0, frontPodZ},
			mpcrVec3{sign * podX, 0.05, frontPodZ},
			podW*0.46, podW*0.52, segs, 0, false, true, true)
		// Articulated suspension arm connecting pod to fuselage.
		mpcrAddBox(sc.trim, sign*W*0.36, hoverClearance+0.18, frontPodZ-0.06, W*0.18, 0.10, 0.18)

		// Rear vectored hover-thruster pods & tail fins.
		mpcrAddFrustumBox(sc.primary,
			0.04, 0.04+podH*1.08,
			sign*(podX*0.92)-podW*0.52, sign*(podX*0.92)+podW*0.52, rearPodZ-podL*0.52, rearPodZ+podL*0.46,
			sign*(podX*0.92)-podW*0.44, sign*(podX*0.92)+podW*0.44, rearPodZ-podL*0.46, rearPodZ+podL*0.38)
		// Rear thruster nozzle + glowing blue ion core.
		mpcrAddCylinderOriented(sc.trim,
			mpcrVec3{sign * podX * 0.92, hoverClearance + 0.18, rearPodZ - podL*0.48},
			mpcrVec3{sign * podX * 0.92, hoverClearance + 0.18, rearPodZ - podL*0.62},
			podW*0.42, podW*0.36, segs, 0, false, true, true)
		mpcrAddCylinderOriented(sc.blueLight,
			mpcrVec3{sign * podX * 0.92, hoverClearance + 0.18, rearPodZ - podL*0.58},
			mpcrVec3{sign * podX * 0.92, hoverClearance + 0.18, rearPodZ - podL*0.65},
			podW*0.28, podW*0.24, segs, 0, false, false, true)
		// Rear downward hover pad.
		mpcrAddCylinderOriented(sc.blueLight,
			mpcrVec3{sign * podX * 0.92, 0.0, rearPodZ},
			mpcrVec3{sign * podX * 0.92, 0.05, rearPodZ},
			podW*0.44, podW*0.50, segs, 0, false, true, true)
		// Vertical cyber tail stabilizer fin.
		mpcrAddFrustumBox(sc.secondary,
			beltY, beltY+0.26,
			sign*(podX*0.86)-0.025, sign*(podX*0.86)+0.025, rearPodZ-podL*0.42, rearPodZ+podL*0.18,
			sign*(podX*0.86)-0.02, sign*(podX*0.86)+0.02, rearPodZ-podL*0.52, rearPodZ-podL*0.02)
	}

	// 4. Forward cyberpunk sensor headlights & rear red tailbar.
	mpcrAddBox(sc.headlight, 0, hoverClearance+(beltY-hoverClearance)*0.55, L*0.475, W*0.52, 0.07, 0.05)
	mpcrAddBox(sc.redLight, 0, hoverClearance+(beltY-hoverClearance)*0.64, -L*0.455, W*0.56, 0.08, 0.05)

	// 5. Optional front tactical ram bumper guard.
	if cfg.pushBar {
		mpcrAddPushBar(sc.trim, sc.tire, W*0.52, hoverClearance+0.04, beltY-0.02, L*0.49, false, segs)
	}

	// 6. Glowing red/blue holo roof lightbar.
	mpcrAddLightbar(sc.trim, sc.redLight, sc.blueLight, sc.headlight,
		roofY, -L*0.04, W*0.64, lightbarH, 0.22, false, segs)

	// 7. Sensor whip antennas on rear fuselage deck.
	mpcrAddAntennas(sc.trim, cfg.antennas, beltY, -L*0.36, W*0.46, H*0.38, rng, segs)
}

func mpcrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

type mpcrRNG struct {
	state uint64
}

func mpcrNewRNG(seed int64) *mpcrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mpcrRNG{state: s}
}

func (r *mpcrRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mpcrRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) / (1 << 53)
}

func mpcrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mpcrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mpcrCleanZero(v[0]), mpcrCleanZero(v[1]), mpcrCleanZero(v[2])}
}

func mpcrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mpcrParseHexRGBLinear(raw string) ([3]float64, error) {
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
		mpcrSRGBToLinear(float64(r) / 255.0),
		mpcrSRGBToLinear(float64(g) / 255.0),
		mpcrSRGBToLinear(float64(b) / 255.0),
	}, nil
}

func mpcrSRGBToLinear(c float64) float64 {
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

func mpcrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshpolicecar-*.tmp")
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
