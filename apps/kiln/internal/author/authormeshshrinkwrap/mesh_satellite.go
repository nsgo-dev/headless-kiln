package authormeshshrinkwrap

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
	msatDefaultPreset      = "comms"
	msatDefaultBodyRadius  = 0.85
	msatDefaultBodyLength  = 1.80
	msatDefaultWingSpan    = 6.40
	msatDefaultDishRadius  = 0.75
	msatDefaultSegments    = 24
	msatDefaultSeed        = int64(1)
	msatDefaultFoilColor   = "#d4a234"
	msatDefaultMetalColor  = "#b8c0c8"
	msatDefaultSolarColor  = "#182d5a"
	msatDefaultAccentColor = "#2ad8ff"
	msatDefaultDeployAngle = 0.0
	msatDefaultRoughness   = 0.36
	msatDefaultMetallic    = 0.78

	msatMinSegments = 8
	msatMaxSegments = 64

	msatEmissiveStrength = float32(2.4)
)

// MeshSatelliteOptions configures BuildMeshSatellite and WriteMeshSatelliteGLB.
type MeshSatelliteOptions struct {
	Preset      string
	BodyRadius  float64
	BodyLength  float64
	WingSpan    float64
	DishRadius  float64
	Segments    int
	Seed        int64
	FoilColor   string
	MetalColor  string
	SolarColor  string
	AccentColor string
	DeployAngle float64
	Roughness   float64
	Metallic    float64
}

// DefaultMeshSatelliteOptions returns the default procedural satellite generator options.
func DefaultMeshSatelliteOptions() MeshSatelliteOptions {
	return MeshSatelliteOptions{
		Preset:      msatDefaultPreset,
		BodyRadius:  msatDefaultBodyRadius,
		BodyLength:  msatDefaultBodyLength,
		WingSpan:    msatDefaultWingSpan,
		DishRadius:  msatDefaultDishRadius,
		Segments:    msatDefaultSegments,
		Seed:        msatDefaultSeed,
		FoilColor:   msatDefaultFoilColor,
		MetalColor:  msatDefaultMetalColor,
		SolarColor:  msatDefaultSolarColor,
		AccentColor: msatDefaultAccentColor,
		DeployAngle: msatDefaultDeployAngle,
		Roughness:   msatDefaultRoughness,
		Metallic:    msatDefaultMetallic,
	}
}

// MeshSatelliteReport summarizes a BuildMeshSatellite or WriteMeshSatelliteGLB run.
type MeshSatelliteReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	BodyRadius  float64    `json:"bodyRadius"`
	BodyLength  float64    `json:"bodyLength"`
	WingSpan    float64    `json:"wingSpan"`
	DishRadius  float64    `json:"dishRadius"`
	DeployAngle float64    `json:"deployAngle"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type msatNormalizedOpts struct {
	preset      string
	bodyRadius  float64
	bodyLength  float64
	wingSpan    float64
	dishRadius  float64
	segments    int
	seed        int64
	foilColor   [3]float64
	metalColor  [3]float64
	solarColor  [3]float64
	accentColor [3]float64
	deployAngle float64
	roughness   float64
	metallic    float64
}

func msatNormalizeOptions(opts MeshSatelliteOptions) (msatNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = msatDefaultPreset
	}
	switch preset {
	case "comms", "telescope", "cubesat", "relay", "weather":
	default:
		return msatNormalizedOpts{}, fmt.Errorf("gen mesh satellite: unsupported preset %q (want comms, telescope, cubesat, relay, or weather)", opts.Preset)
	}

	if !msatIsFinite(opts.BodyRadius) || opts.BodyRadius <= 0 {
		return msatNormalizedOpts{}, fmt.Errorf("gen mesh satellite: body-radius must be finite and > 0, got %v", opts.BodyRadius)
	}
	if !msatIsFinite(opts.BodyLength) || opts.BodyLength <= 0 {
		return msatNormalizedOpts{}, fmt.Errorf("gen mesh satellite: body-length must be finite and > 0, got %v", opts.BodyLength)
	}
	if !msatIsFinite(opts.WingSpan) || opts.WingSpan <= 0 {
		return msatNormalizedOpts{}, fmt.Errorf("gen mesh satellite: wing-span must be finite and > 0, got %v", opts.WingSpan)
	}
	if !msatIsFinite(opts.DishRadius) || opts.DishRadius <= 0 {
		return msatNormalizedOpts{}, fmt.Errorf("gen mesh satellite: dish-radius must be finite and > 0, got %v", opts.DishRadius)
	}
	if opts.Segments < msatMinSegments || opts.Segments > msatMaxSegments {
		return msatNormalizedOpts{}, fmt.Errorf("gen mesh satellite: segments must be in [%d, %d], got %d", msatMinSegments, msatMaxSegments, opts.Segments)
	}
	if !msatIsFinite(opts.DeployAngle) || opts.DeployAngle < -90 || opts.DeployAngle > 90 {
		return msatNormalizedOpts{}, fmt.Errorf("gen mesh satellite: deploy-angle must be in [-90, 90], got %v", opts.DeployAngle)
	}
	if !msatIsFinite(opts.Roughness) || opts.Roughness < 0.04 || opts.Roughness > 1.0 {
		return msatNormalizedOpts{}, fmt.Errorf("gen mesh satellite: roughness must be in [0.04, 1.0], got %v", opts.Roughness)
	}
	if !msatIsFinite(opts.Metallic) || opts.Metallic < 0.0 || opts.Metallic > 1.0 {
		return msatNormalizedOpts{}, fmt.Errorf("gen mesh satellite: metallic must be in [0.0, 1.0], got %v", opts.Metallic)
	}

	parseOrDefault := func(raw, fallback, label string) ([3]float64, error) {
		v := strings.TrimSpace(raw)
		if v == "" {
			v = fallback
		}
		c, err := msatParseHexRGBLinear(v)
		if err != nil {
			return [3]float64{}, diag.Usagef("-%s: %v", label, err)
		}
		return c, nil
	}

	foilColor, err := parseOrDefault(opts.FoilColor, msatDefaultFoilColor, "foil-color")
	if err != nil {
		return msatNormalizedOpts{}, err
	}
	metalColor, err := parseOrDefault(opts.MetalColor, msatDefaultMetalColor, "metal-color")
	if err != nil {
		return msatNormalizedOpts{}, err
	}
	solarColor, err := parseOrDefault(opts.SolarColor, msatDefaultSolarColor, "solar-color")
	if err != nil {
		return msatNormalizedOpts{}, err
	}
	accentColor, err := parseOrDefault(opts.AccentColor, msatDefaultAccentColor, "accent-color")
	if err != nil {
		return msatNormalizedOpts{}, err
	}

	return msatNormalizedOpts{
		preset:      preset,
		bodyRadius:  opts.BodyRadius,
		bodyLength:  opts.BodyLength,
		wingSpan:    opts.WingSpan,
		dishRadius:  opts.DishRadius,
		segments:    opts.Segments,
		seed:        opts.Seed,
		foilColor:   foilColor,
		metalColor:  metalColor,
		solarColor:  solarColor,
		accentColor: accentColor,
		deployAngle: opts.DeployAngle,
		roughness:   opts.Roughness,
		metallic:    opts.Metallic,
	}, nil
}

type msatBuckets struct {
	foil     *msatSubmesh
	metal    *msatSubmesh
	solar    *msatSubmesh
	thermal  *msatSubmesh
	carbon   *msatSubmesh
	emissive *msatSubmesh
}

// BuildMeshSatellite constructs a deterministic procedural satellite or deep-space probe model.
func BuildMeshSatellite(opts MeshSatelliteOptions) (*scenemodel.Built, MeshSatelliteReport, error) {
	cfg, err := msatNormalizeOptions(opts)
	if err != nil {
		return nil, MeshSatelliteReport{}, err
	}

	b := &msatBuckets{
		foil:     &msatSubmesh{},
		metal:    &msatSubmesh{},
		solar:    &msatSubmesh{},
		thermal:  &msatSubmesh{},
		carbon:   &msatSubmesh{},
		emissive: &msatSubmesh{},
	}
	rng := msatNewRNG(cfg.seed)

	switch cfg.preset {
	case "comms":
		msatBuildComms(cfg, rng, b)
	case "telescope":
		msatBuildTelescope(cfg, rng, b)
	case "cubesat":
		msatBuildCubeSat(cfg, rng, b)
	case "relay":
		msatBuildRelay(cfg, rng, b)
	case "weather":
		msatBuildWeather(cfg, rng, b)
	}

	foilRough := float32(msatClamp(cfg.roughness*0.78, 0.14, 0.60))
	foilMetal := float32(msatClamp(math.Max(cfg.metallic, 0.80), 0.0, 1.0))
	metalRough := float32(cfg.roughness)
	metalMetal := float32(cfg.metallic)

	matSpecs := []struct {
		mesh *msatSubmesh
		mat  scenemodel.Material
	}{
		{
			mesh: b.foil,
			mat: scenemodel.Material{
				Name:      "satellite_foil",
				BaseColor: math3d.Vec4{X: float32(cfg.foilColor[0]), Y: float32(cfg.foilColor[1]), Z: float32(cfg.foilColor[2]), W: 1.0},
				Roughness: foilRough,
				Metallic:  foilMetal,
			},
		},
		{
			mesh: b.metal,
			mat: scenemodel.Material{
				Name:        "satellite_metal",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: float32(cfg.metalColor[0]), Y: float32(cfg.metalColor[1]), Z: float32(cfg.metalColor[2]), W: 1.0},
				Roughness:   metalRough,
				Metallic:    metalMetal,
			},
		},
		{
			mesh: b.solar,
			mat: scenemodel.Material{
				Name:      "satellite_solar",
				BaseColor: math3d.Vec4{X: float32(cfg.solarColor[0]), Y: float32(cfg.solarColor[1]), Z: float32(cfg.solarColor[2]), W: 1.0},
				Roughness: 0.22,
				Metallic:  0.26,
			},
		},
		{
			mesh: b.thermal,
			mat: scenemodel.Material{
				Name:        "satellite_thermal",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.86, Y: 0.88, Z: 0.90, W: 1.0},
				Roughness:   0.44,
				Metallic:    0.08,
			},
		},
		{
			mesh: b.carbon,
			mat: scenemodel.Material{
				Name:        "satellite_carbon",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.035, Y: 0.040, Z: 0.048, W: 1.0},
				Roughness:   0.56,
				Metallic:    0.22,
			},
		},
		{
			mesh: b.emissive,
			mat: scenemodel.Material{
				Name:      "satellite_emissive",
				BaseColor: math3d.Vec4{X: float32(cfg.accentColor[0]), Y: float32(cfg.accentColor[1]), Z: float32(cfg.accentColor[2]), W: 1.0},
				Emissive: math3d.Vec3{
					X: float32(cfg.accentColor[0]) * msatEmissiveStrength,
					Y: float32(cfg.accentColor[1]) * msatEmissiveStrength,
					Z: float32(cfg.accentColor[2]) * msatEmissiveStrength,
				},
				Roughness: 0.14,
				Metallic:  0.12,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matSpecs))
	for _, spec := range matSpecs {
		if len(spec.mesh.positions) == 0 || len(spec.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: spec.mesh.positions,
				Normals:   spec.mesh.normals,
				UVs:       spec.mesh.uvs,
				Indices:   authorwinding.FaceOutward(spec.mesh.positions, spec.mesh.normals, spec.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   spec.mat,
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("satellite")
	if err := root.AddChild(node); err != nil {
		return nil, MeshSatelliteReport{}, fmt.Errorf("gen mesh satellite: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"satellite": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "satellite",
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

	rep := MeshSatelliteReport{
		Preset:      cfg.preset,
		BodyRadius:  cfg.bodyRadius,
		BodyLength:  cfg.bodyLength,
		WingSpan:    cfg.wingSpan,
		DishRadius:  cfg.dishRadius,
		DeployAngle: cfg.deployAngle,
		Segments:    cfg.segments,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		BoundsMin:   msatCleanVec3(bMin),
		BoundsMax:   msatCleanVec3(bMax),
	}
	return built, rep, nil
}

// WriteMeshSatelliteGLB generates a procedural satellite model and writes it atomically to outPath.
func WriteMeshSatelliteGLB(outPath string, opts MeshSatelliteOptions) (MeshSatelliteReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return MeshSatelliteReport{}, errors.New("gen mesh satellite: output path is required")
	}

	built, rep, err := BuildMeshSatellite(opts)
	if err != nil {
		return MeshSatelliteReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return MeshSatelliteReport{}, fmt.Errorf("gen mesh satellite: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSatelliteReport{}, fmt.Errorf("gen mesh satellite: mkdir: %w", err)
	}
	if err := msatWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSatelliteReport{}, fmt.Errorf("gen mesh satellite: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Presets
// -----------------------------------------------------------------------------

// msatBuildComms builds an orbital communications satellite: gold-foil octagonal
// bus, twin articulated solar wing arrays, parabolic high-gain dish, omni whip
// antennas, and rear apogee thruster bell.
func msatBuildComms(cfg msatNormalizedOpts, rng *msatRNG, b *msatBuckets) {
	r := cfg.bodyRadius
	h := cfg.bodyLength
	halfH := h * 0.5
	segs := cfg.segments
	deployRad := cfg.deployAngle * math.Pi / 180.0

	// Gold MLI octagonal bus.
	msatAddFacetedPrism(b.foil, -halfH, halfH, r, r, 8, math.Pi/8.0, true, true)

	// Top and bottom brushed aluminum adapter decks & collars.
	msatAddFacetedPrism(b.metal, halfH, halfH+h*0.055, r*0.92, r*0.86, 8, math.Pi/8.0, false, true)
	msatAddFacetedPrism(b.metal, -halfH-h*0.055, -halfH, r*0.86, r*0.92, 8, math.Pi/8.0, true, false)

	// Carbon-fiber corner structural longerons on the octagonal bus.
	for i := 0; i < 8; i++ {
		ang := float64(i)*math.Pi/4.0 + math.Pi/8.0
		cx := math.Cos(ang) * r * 1.005
		cz := math.Sin(ang) * r * 1.005
		msatAddCylinder(b.carbon, msatVec3{cx, -halfH, cz}, msatVec3{cx, halfH, cz}, r*0.032, r*0.032, 6, true, true)
	}

	// Thermal radiator panels on -Z face.
	radW := r * 0.92
	radH := h * 0.62
	msatAddBox(b.thermal, msatVec3{0, 0, -r * 0.96}, msatVec3{radW, radH, r * 0.06}, 0, 0, 0)

	// Twin articulated solar wing arrays along +X and -X.
	singleSpan := math.Max(cfg.wingSpan*0.5-r, r*1.2)
	wingChord := math.Max(h*0.64, r*0.95)
	for _, side := range []float64{-1, 1} {
		root := msatVec3{side * r * 0.94, 0, 0}
		msatAddSolarWing(b.solar, b.carbon, b.metal, root, side, singleSpan, wingChord, 3, deployRad)
	}

	// Primary parabolic high-gain dish on +Z face.
	dishR := cfg.dishRadius
	dishMount := msatVec3{0, h * 0.06, r * 0.95}
	dishCenter := msatVec3{0, h * 0.08, r + dishR*0.52}
	dishDir := msatNormalizeVec3(msatVec3{0, 0.14 + rng.RangeFloat(-0.04, 0.04), 1})
	msatAddCylinder(b.carbon, dishMount, dishCenter, r*0.06, r*0.045, 10, true, true)
	msatAddParabolicDish(b.thermal, dishCenter, dishDir, dishR, dishR*0.28, dishR*0.035, segs)

	// Feed horn and tripod struts inside the parabolic dish.
	feedPos := msatAdd(dishCenter, msatScale(dishDir, dishR*0.62))
	uAxis, vAxis := msatOrthoBasis(dishDir)
	for i := 0; i < 3; i++ {
		ang := float64(i) * (2.0 * math.Pi / 3.0)
		rim := msatAdd(dishCenter, msatAdd(
			msatScale(uAxis, math.Cos(ang)*dishR*0.78),
			msatScale(vAxis, math.Sin(ang)*dishR*0.78),
		))
		rim = msatAdd(rim, msatScale(dishDir, dishR*0.17))
		msatAddCylinder(b.carbon, rim, feedPos, dishR*0.022, dishR*0.016, 6, true, true)
	}
	msatAddCylinder(b.metal, feedPos, msatAdd(feedPos, msatScale(dishDir, -dishR*0.14)), dishR*0.085, dishR*0.055, 12, true, true)
	msatAddSphere(b.emissive, msatAdd(feedPos, msatScale(dishDir, dishR*0.03)), dishR*0.045, 10, 6)

	// Secondary Ka-band spot dish on top deck.
	subDishR := dishR * 0.42
	subBase := msatVec3{r * 0.36, halfH + h*0.05, r * 0.22}
	subCenter := msatVec3{r * 0.48, halfH + h*0.24, r * 0.34}
	subDir := msatNormalizeVec3(msatVec3{0.35, 0.72, 0.58})
	msatAddCylinder(b.carbon, subBase, subCenter, r*0.035, r*0.028, 8, true, true)
	msatAddParabolicDish(b.thermal, subCenter, subDir, subDishR, subDishR*0.26, subDishR*0.04, msatMaxInt(12, segs/2))

	// Omni whip antennas on top deck with subtle seed variation.
	whipCount := 3
	for i := 0; i < whipCount; i++ {
		ang := float64(i)*(2.0*math.Pi/float64(whipCount)) + rng.RangeFloat(-0.22, 0.22)
		bx := math.Cos(ang) * r * 0.52
		bz := math.Sin(ang) * r * 0.52
		base := msatVec3{bx, halfH + h*0.05, bz}
		tip := msatVec3{bx * 1.32, halfH + h*(0.52+rng.RangeFloat(0.0, 0.16)), bz * 1.32}
		msatAddCylinder(b.carbon, base, msatLerp(base, tip, 0.18), r*0.04, r*0.028, 8, true, true)
		msatAddCylinder(b.metal, msatLerp(base, tip, 0.16), tip, r*0.016, r*0.008, 8, true, true)
		msatAddSphere(b.emissive, tip, r*0.025, 8, 6)
	}

	// Rear apogee thruster bell on -Y deck.
	bellTop := -halfH - h*0.05
	bellLen := math.Max(h*0.32, r*0.48)
	bellProfile := [][2]float64{
		{r * 0.16, 0.0},
		{r * 0.12, -bellLen * 0.20},
		{r * 0.24, -bellLen * 0.52},
		{r * 0.35, -bellLen * 0.85},
		{r * 0.38, -bellLen},
		{r * 0.34, -bellLen},
		{r * 0.21, -bellLen * 0.52},
		{r * 0.10, -bellLen * 0.20},
	}
	msatAddLathe(b.metal, bellProfile, segs, msatVec3{0, bellTop, 0}, 0, 0, 0)
	msatAddCylinder(b.carbon, msatVec3{0, -halfH, 0}, msatVec3{0, bellTop - bellLen*0.18, 0}, r*0.24, r*0.18, segs, true, true)

	// 4 small RCS attitude-control thruster pods around lower skirt.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		px := math.Cos(ang) * r * 0.88
		pz := math.Sin(ang) * r * 0.88
		p0 := msatVec3{px, -halfH - h*0.04, pz}
		p1 := msatVec3{px * 1.12, -halfH - h*0.14, pz * 1.12}
		msatAddCylinder(b.metal, p0, p1, r*0.045, r*0.065, 8, true, true)
	}

	// Star tracker & navigation beacon on bus shoulder.
	msatAddCylinder(b.carbon, msatVec3{-r * 0.45, halfH + h*0.04, r * 0.45}, msatVec3{-r * 0.62, halfH + h*0.20, r * 0.62}, r*0.07, r*0.11, 12, true, true)
	msatAddSphere(b.emissive, msatVec3{-r * 0.56, halfH + h*0.15, r * 0.56}, r*0.06, 10, 8)
}

// msatBuildTelescope builds an orbital space telescope: cylindrical optical
// tube, hinged aperture sunshield door, baffled sunshade, rear equipment bay,
// and solar wings.
func msatBuildTelescope(cfg msatNormalizedOpts, rng *msatRNG, b *msatBuckets) {
	r := cfg.bodyRadius
	h := cfg.bodyLength
	segs := cfg.segments
	deployRad := cfg.deployAngle * math.Pi / 180.0

	// Rear equipment bay (-Y half).
	eqBottom := -h * 0.52
	eqTop := -h * 0.14
	msatAddFacetedPrism(b.foil, eqBottom, eqTop, r*1.12, r*1.08, 8, math.Pi/8.0, true, true)
	msatAddCylinder(b.metal, msatVec3{0, eqBottom - h*0.04, 0}, msatVec3{0, eqBottom, 0}, r*0.92, r*1.02, segs, true, true)

	// Main cylindrical optical tube assembly.
	tubeBottom := eqTop
	tubeTop := h * 0.34
	msatAddCylinder(b.metal, msatVec3{0, tubeBottom, 0}, msatVec3{0, tubeTop, 0}, r, r*0.98, segs, false, false)

	// External structural stiffening rings & gold foil thermal wrap band.
	for _, frac := range []float64{0.15, 0.50, 0.85} {
		ry := tubeBottom + (tubeTop-tubeBottom)*frac
		msatAddTorus(b.carbon, msatVec3{0, ry, 0}, msatVec3{0, 1, 0}, r*1.01, r*0.032, segs, 8)
	}
	msatAddCylinder(b.foil, msatVec3{0, tubeBottom + (tubeTop-tubeBottom)*0.22, 0}, msatVec3{0, tubeBottom + (tubeTop-tubeBottom)*0.44, 0}, r*1.015, r*1.015, segs, false, false)

	// Forward baffled sunshade shroud (+Y).
	shadeTop := h * 0.62
	msatAddCylinder(b.thermal, msatVec3{0, tubeTop, 0}, msatVec3{0, shadeTop, 0}, r*0.98, r*0.94, segs, false, false)
	// Inner dark carbon lining and baffle rings.
	msatAddCylinder(b.carbon, msatVec3{0, shadeTop, 0}, msatVec3{0, tubeTop, 0}, r*0.86, r*0.89, segs, false, false)
	for i := 0; i < 3; i++ {
		by := tubeTop + (shadeTop-tubeTop)*(0.25+float64(i)*0.28)
		msatAddTorus(b.carbon, msatVec3{0, by, 0}, msatVec3{0, 1, 0}, r*0.88, r*0.035, segs, 8)
	}
	// Front rim collar.
	msatAddTorus(b.metal, msatVec3{0, shadeTop, 0}, msatVec3{0, 1, 0}, r*0.90, r*0.045, segs, 10)

	// Primary coated optical mirror & secondary mirror spider inside the tube.
	msatAddCylinder(b.emissive, msatVec3{0, tubeTop - h*0.04, 0}, msatVec3{0, tubeTop - h*0.01, 0}, r*0.76, r*0.76, segs, false, true)
	secY := tubeTop + (shadeTop-tubeTop)*0.55
	msatAddCylinder(b.carbon, msatVec3{0, secY - r*0.08, 0}, msatVec3{0, secY + r*0.08, 0}, r*0.20, r*0.18, 12, true, true)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi / 2.0
		p0 := msatVec3{math.Cos(ang) * r * 0.18, secY, math.Sin(ang) * r * 0.18}
		p1 := msatVec3{math.Cos(ang) * r * 0.87, secY, math.Sin(ang) * r * 0.87}
		msatAddCylinder(b.carbon, p0, p1, r*0.02, r*0.02, 6, true, true)
	}

	// Hinged aperture sunshield door at +Z rim of sunshade.
	hinge := msatVec3{0, shadeTop, r * 0.92}
	msatAddCylinder(b.metal, msatVec3{-r * 0.35, shadeTop, r * 0.92}, msatVec3{r * 0.35, shadeTop, r * 0.92}, r*0.045, r*0.045, 10, true, true)
	doorOpen := (58.0 + cfg.deployAngle*0.45) * math.Pi / 180.0
	doorLen := r * 1.88
	doorThick := r * 0.055
	// Door extends from hinge along local direction rotated by doorOpen from -Z toward +Y.
	dirY := math.Sin(doorOpen)
	dirZ := -math.Cos(doorOpen)
	doorCenter := msatVec3{0, hinge.y + dirY*doorLen*0.5, hinge.z + dirZ*doorLen*0.5}
	msatAddBox(b.thermal, doorCenter, msatVec3{r * 1.72, doorThick, doorLen}, -doorOpen, 0, 0)
	msatAddBox(b.metal, msatAdd(doorCenter, msatVec3{0, math.Cos(doorOpen) * doorThick * 0.55, math.Sin(doorOpen) * doorThick * 0.55}),
		msatVec3{r * 1.48, doorThick * 0.35, doorLen * 0.86}, -doorOpen, 0, 0)

	// High-gain telemetry dish on boom off equipment bay.
	dishR := cfg.dishRadius * 0.68
	boomAng := rng.RangeFloat(-0.25, 0.25)
	boomBase := msatVec3{math.Sin(boomAng) * r * 0.9, (eqBottom + eqTop) * 0.5, -r * 0.95}
	boomTip := msatVec3{math.Sin(boomAng) * r * 1.2, eqBottom - h*0.12, -r * 1.75}
	msatAddCylinder(b.carbon, boomBase, boomTip, r*0.045, r*0.032, 8, true, true)
	msatAddParabolicDish(b.thermal, boomTip, msatNormalizeVec3(msatVec3{0, -0.35, -1}), dishR, dishR*0.26, dishR*0.04, msatMaxInt(12, segs*2/3))

	// Twin articulated solar wings attached to mid-body.
	singleSpan := math.Max(cfg.wingSpan*0.5-r, r*1.1)
	wingChord := math.Max(h*0.42, r*0.85)
	for _, side := range []float64{-1, 1} {
		root := msatVec3{side * r * 1.0, (tubeBottom + tubeTop) * 0.35, 0}
		msatAddSolarWing(b.solar, b.carbon, b.metal, root, side, singleSpan, wingChord, 3, deployRad)
	}

	// Fine guidance sensor pods on rear equipment bay.
	for _, side := range []float64{-1, 1} {
		msatAddBox(b.carbon, msatVec3{side * r * 0.65, eqBottom + h*0.14, r * 0.96}, msatVec3{r * 0.28, r * 0.28, r * 0.34}, 0, 0, 0)
		msatAddSphere(b.emissive, msatVec3{side * r * 0.65, eqBottom + h*0.14, r * 1.14}, r*0.065, 10, 8)
	}
}

// msatBuildCubeSat builds a compact 3U/6U modular CubeSat: aluminum frame rails,
// gold-foil internal enclosure, deployable solar paddles, patch antenna, and
// star tracker lens.
func msatBuildCubeSat(cfg msatNormalizedOpts, rng *msatRNG, b *msatBuckets) {
	// Compact 3U/6U chassis proportions derived from bodyRadius and bodyLength.
	w := cfg.bodyRadius * 0.92
	d := cfg.bodyRadius * 0.92
	h := cfg.bodyLength * 0.88
	halfW, halfD, halfH := w*0.5, d*0.5, h*0.5
	rail := math.Max(w*0.075, 0.025)

	// Inner avionics core wrapped in MLI foil.
	msatAddBox(b.foil, msatVec3{0, 0, 0}, msatVec3{w - rail*1.4, h - rail*1.4, d - rail*1.4}, 0, 0, 0)

	// 4 vertical aluminum corner rails (classic CubeSat P-POD rails).
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			msatAddBox(b.metal, msatVec3{sx * (halfW - rail*0.5), 0, sz * (halfD - rail*0.5)}, msatVec3{rail, h * 1.04, rail}, 0, 0, 0)
		}
	}
	// Horizontal aluminum deck frames (3U dividers: bottom, 1U, 2U, top).
	for _, fy := range []float64{-0.5, -0.167, 0.167, 0.5} {
		y := fy * h
		msatAddBox(b.metal, msatVec3{0, y, halfD - rail*0.5}, msatVec3{w, rail * 0.85, rail}, 0, 0, 0)
		msatAddBox(b.metal, msatVec3{0, y, -halfD + rail*0.5}, msatVec3{w, rail * 0.85, rail}, 0, 0, 0)
		msatAddBox(b.metal, msatVec3{halfW - rail*0.5, y, 0}, msatVec3{rail, rail * 0.85, d}, 0, 0, 0)
		msatAddBox(b.metal, msatVec3{-halfW + rail*0.5, y, 0}, msatVec3{rail, rail * 0.85, d}, 0, 0, 0)
	}

	// Body-mounted solar cells on +Z and -Z faces.
	msatAddBox(b.solar, msatVec3{0, 0, halfD - rail*0.15}, msatVec3{w * 0.78, h * 0.82, rail * 0.35}, 0, 0, 0)
	msatAddBox(b.solar, msatVec3{0, 0, -halfD + rail*0.15}, msatVec3{w * 0.78, h * 0.82, rail * 0.35}, 0, 0, 0)

	// 4 deployable solar paddles hinged from the upper edges (±X and ±Z or 2x2 on ±X).
	paddleLen := math.Max(cfg.wingSpan*0.26, h*0.95)
	paddleW := w * 0.86
	paddleThick := rail * 0.45
	// Default deployed outward at ~72 deg from vertical, modulated by deployAngle.
	fanRad := (72.0 + cfg.deployAngle*0.5) * math.Pi / 180.0
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi / 2.0
		dx := math.Cos(ang)
		dz := math.Sin(ang)
		hinge := msatVec3{dx * halfW, halfH - rail*0.5, dz * halfD}
		// Hinge pin.
		msatAddSphere(b.carbon, hinge, rail*0.65, 8, 6)
		// Paddle extends outward by sin(fanRad) and downward/upward by cos(fanRad).
		outR := math.Sin(fanRad)
		upY := math.Cos(fanRad)
		center := msatVec3{
			hinge.x + dx*outR*(paddleLen*0.5),
			hinge.y + upY*(paddleLen*0.5),
			hinge.z + dz*outR*(paddleLen*0.5),
		}
		// Build paddle via oriented box aligned radially.
		tilt := math.Pi/2.0 - fanRad
		if i%2 == 0 {
			// ±X paddles: length along X, width along Z.
			rz := dx * tilt
			msatAddBox(b.carbon, center, msatVec3{paddleLen, paddleThick, paddleW}, 0, 0, rz)
			off := msatVec3{-dx * math.Sin(tilt) * paddleThick * 0.55, math.Cos(tilt) * paddleThick * 0.55, 0}
			msatAddBox(b.solar, msatAdd(center, off), msatVec3{paddleLen * 0.92, paddleThick * 0.35, paddleW * 0.88}, 0, 0, rz)
		} else {
			// ±Z paddles: length along Z, width along X.
			rx := -dz * tilt
			msatAddBox(b.carbon, center, msatVec3{paddleW, paddleThick, paddleLen}, rx, 0, 0)
			off := msatVec3{0, math.Cos(tilt) * paddleThick * 0.55, -dz * math.Sin(tilt) * paddleThick * 0.55}
			msatAddBox(b.solar, msatAdd(center, off), msatVec3{paddleW * 0.88, paddleThick * 0.35, paddleLen * 0.92}, rx, 0, 0)
		}
	}

	// S-band ceramic patch antenna on nadir (-Y) face.
	patchSize := math.Min(w*0.64, cfg.dishRadius*0.95)
	msatAddBox(b.thermal, msatVec3{0, -halfH - rail*0.35, 0}, msatVec3{patchSize, rail * 0.7, patchSize}, 0, 0, 0)
	msatAddBox(b.foil, msatVec3{0, -halfH - rail*0.75, 0}, msatVec3{patchSize * 0.72, rail * 0.25, patchSize * 0.72}, 0, 0, 0)

	// Star tracker optical baffle + glowing sensor lens on top (+Y) deck.
	lensR := math.Min(w*0.24, cfg.dishRadius*0.38)
	msatAddCylinder(b.carbon, msatVec3{0, halfH, 0}, msatVec3{0, halfH + h*0.18, 0}, lensR*0.85, lensR*1.25, cfg.segments, true, true)
	msatAddSphere(b.emissive, msatVec3{0, halfH + h*0.14, 0}, lensR*0.68, 12, 8)

	// 4 UHF deployable tape-measure dipole antennas on top corners.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0 + rng.RangeFloat(-0.08, 0.08)
		p0 := msatVec3{math.Cos(ang) * halfW * 0.78, halfH, math.Sin(ang) * halfD * 0.78}
		p1 := msatVec3{math.Cos(ang) * (halfW + w*0.95), halfH + h*0.36, math.Sin(ang) * (halfD + d*0.95)}
		msatAddCylinder(b.metal, p0, p1, rail*0.16, rail*0.09, 6, true, true)
	}
}

// msatBuildRelay builds a sci-fi deep-space relay beacon: rotating ring truss,
// triple dish array, glowing status core, and radiator fins.
func msatBuildRelay(cfg msatNormalizedOpts, rng *msatRNG, b *msatBuckets) {
	r := cfg.bodyRadius
	h := cfg.bodyLength
	halfH := h * 0.5
	segs := cfg.segments
	deployRad := cfg.deployAngle * math.Pi / 180.0

	// Upper & lower armored hexagonal core modules.
	msatAddFacetedPrism(b.metal, halfH*0.28, halfH, r*0.88, r*0.72, 6, 0, true, true)
	msatAddFacetedPrism(b.metal, -halfH, -halfH*0.28, r*0.72, r*0.88, 6, 0, true, true)
	msatAddFacetedPrism(b.foil, halfH*0.42, halfH*0.85, r*0.90, r*0.82, 6, 0, false, false)

	// Central glowing status core caged by 6 carbon ribs.
	coreR := r * 0.56
	msatAddSphere(b.emissive, msatVec3{0, 0, 0}, coreR, segs, msatMaxInt(10, segs/2))
	msatAddCylinder(b.emissive, msatVec3{0, -halfH * 0.34, 0}, msatVec3{0, halfH * 0.34, 0}, coreR*0.52, coreR*0.52, segs, false, false)
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		cx := math.Cos(ang) * r * 0.80
		cz := math.Sin(ang) * r * 0.80
		msatAddCylinder(b.carbon, msatVec3{cx, -halfH * 0.38, cz}, msatVec3{cx, halfH * 0.38, cz}, r*0.055, r*0.055, 8, true, true)
	}

	// Rotating double ring truss encircling the waist.
	ringR := math.Max(r*1.68, cfg.wingSpan*0.26)
	ringGap := h * 0.14
	ringTilt := deployRad * 0.35
	ringAxis := msatNormalizeVec3(msatVec3{math.Sin(ringTilt), math.Cos(ringTilt), 0})
	uAx, vAx := msatOrthoBasis(ringAxis)

	topRingC := msatScale(ringAxis, ringGap*0.5)
	botRingC := msatScale(ringAxis, -ringGap*0.5)
	msatAddTorus(b.carbon, topRingC, ringAxis, ringR, r*0.055, segs, 8)
	msatAddTorus(b.carbon, botRingC, ringAxis, ringR, r*0.055, segs, 8)

	// Truss struts between upper & lower rings and radial spokes to core.
	trussCount := 12
	for i := 0; i < trussCount; i++ {
		ang0 := float64(i) * (2.0 * math.Pi / float64(trussCount))
		ang1 := float64(i+1) * (2.0 * math.Pi / float64(trussCount))
		rDir0 := msatAdd(msatScale(uAx, math.Cos(ang0)), msatScale(vAx, math.Sin(ang0)))
		rDir1 := msatAdd(msatScale(uAx, math.Cos(ang1)), msatScale(vAx, math.Sin(ang1)))

		pTop0 := msatAdd(topRingC, msatScale(rDir0, ringR))
		pBot0 := msatAdd(botRingC, msatScale(rDir0, ringR))
		pBot1 := msatAdd(botRingC, msatScale(rDir1, ringR))
		msatAddCylinder(b.carbon, pTop0, pBot0, r*0.032, r*0.032, 6, true, true)
		msatAddCylinder(b.carbon, pTop0, pBot1, r*0.024, r*0.024, 6, true, true)

		if i%3 == 0 {
			inner := msatScale(rDir0, r*0.78)
			msatAddCylinder(b.metal, inner, msatScale(rDir0, ringR), r*0.055, r*0.042, 8, true, true)
			// Small solar collector segments mounted along the ring.
			panelC := msatScale(rDir0, ringR*1.08)
			msatAddCylinder(b.solar, msatAdd(panelC, msatScale(ringAxis, -ringGap*0.85)), msatAdd(panelC, msatScale(ringAxis, ringGap*0.85)), r*0.10, r*0.10, 6, true, true)
		}
	}

	// Triple high-gain dish array arranged at 120-degree intervals.
	dishR := cfg.dishRadius * 0.78
	baseAngle := rng.RangeFloat(0, 2.0*math.Pi/3.0)
	for i := 0; i < 3; i++ {
		ang := baseAngle + float64(i)*(2.0*math.Pi/3.0)
		dx := math.Cos(ang)
		dz := math.Sin(ang)
		mount := msatVec3{dx * r * 0.78, halfH * 0.68, dz * r * 0.78}
		center := msatVec3{dx * (r + dishR*0.92), halfH * 0.82, dz * (r + dishR*0.92)}
		dir := msatNormalizeVec3(msatVec3{dx, 0.28, dz})
		msatAddCylinder(b.carbon, mount, center, r*0.055, r*0.04, 8, true, true)
		msatAddParabolicDish(b.thermal, center, dir, dishR, dishR*0.28, dishR*0.04, msatMaxInt(12, segs*2/3))
		tip := msatAdd(center, msatScale(dir, dishR*0.58))
		msatAddCylinder(b.carbon, center, tip, dishR*0.035, dishR*0.02, 6, true, true)
		msatAddSphere(b.emissive, tip, dishR*0.06, 8, 6)
	}

	// Top beacon spire.
	msatAddCylinder(b.carbon, msatVec3{0, halfH, 0}, msatVec3{0, halfH + h*0.48, 0}, r*0.14, r*0.045, 10, true, true)
	msatAddSphere(b.emissive, msatVec3{0, halfH + h*0.52, 0}, r*0.11, 12, 8)

	// 4 thermal radiator fins extending from lower hull.
	finLen := math.Max(cfg.wingSpan*0.24, r*1.45)
	finH := h * 0.42
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		dx := math.Cos(ang)
		dz := math.Sin(ang)
		sparP0 := msatVec3{dx * r * 0.72, -halfH * 0.65, dz * r * 0.72}
		sparP1 := msatVec3{dx * (r*0.72 + finLen), -halfH * 0.65, dz * (r*0.72 + finLen)}
		msatAddCylinder(b.carbon, sparP0, sparP1, r*0.04, r*0.028, 6, true, true)
		center := msatLerp(sparP0, sparP1, 0.56)
		msatAddBox(b.thermal, center, msatVec3{finLen * 0.82, finH, r * 0.045}, 0, -ang, 0)
	}

	// Rear ion-drive thruster ring.
	msatAddCylinder(b.metal, msatVec3{0, -halfH, 0}, msatVec3{0, -halfH - h*0.18, 0}, r*0.52, r*0.44, segs, true, true)
	msatAddTorus(b.emissive, msatVec3{0, -halfH - h*0.18, 0}, msatVec3{0, 1, 0}, r*0.34, r*0.055, segs, 8)
}

// msatBuildWeather builds a spin-stabilized weather relay drum satellite:
// solar-cell outer cylinder, earth-facing radiometer cone, top dipole mast,
// and spin-stabilized hardware.
func msatBuildWeather(cfg msatNormalizedOpts, rng *msatRNG, b *msatBuckets) {
	r := cfg.bodyRadius * 1.12
	h := cfg.bodyLength
	halfH := h * 0.5
	segs := cfg.segments
	deployRad := cfg.deployAngle * math.Pi / 180.0

	// Main spin-stabilized solar-cell drum cylinder.
	msatAddCylinder(b.solar, msatVec3{0, -halfH, 0}, msatVec3{0, halfH, 0}, r, r, segs, false, false)

	// Structural metal end-rings & carbon solar seam bands.
	msatAddCylinder(b.metal, msatVec3{0, halfH - h*0.045, 0}, msatVec3{0, halfH + h*0.035, 0}, r*1.02, r*0.98, segs, true, true)
	msatAddCylinder(b.metal, msatVec3{0, -halfH - h*0.035, 0}, msatVec3{0, -halfH + h*0.045, 0}, r*0.98, r*1.02, segs, true, true)
	for _, fy := range []float64{-0.22, 0.22} {
		msatAddTorus(b.carbon, msatVec3{0, fy * h, 0}, msatVec3{0, 1, 0}, r*1.005, r*0.025, segs, 8)
	}

	// Gold MLI recessed thermal deck on top & bottom faces.
	msatAddCylinder(b.foil, msatVec3{0, halfH + h*0.035, 0}, msatVec3{0, halfH + h*0.075, 0}, r*0.82, r*0.76, segs, false, true)
	msatAddCylinder(b.foil, msatVec3{0, -halfH - h*0.075, 0}, msatVec3{0, -halfH - h*0.035, 0}, r*0.76, r*0.82, segs, true, false)

	// Earth-facing radiometer / IR imager cone protruding along +Z.
	coneLen := math.Max(r*0.72, cfg.dishRadius*0.82)
	coneR0 := r * 0.28
	coneR1 := math.Min(r*0.52, cfg.dishRadius*0.65)
	msatAddCylinder(b.thermal, msatVec3{0, 0, r * 0.88}, msatVec3{0, 0, r*0.88 + coneLen}, coneR0, coneR1, segs, true, false)
	msatAddTorus(b.carbon, msatVec3{0, 0, r*0.88 + coneLen}, msatVec3{0, 0, 1}, coneR1, r*0.04, segs, 8)
	msatAddSphere(b.emissive, msatVec3{0, 0, r*0.88 + coneLen*0.32}, coneR0*0.72, 12, 8)

	// Secondary despun telemetry dish on opposite side (-Z) tilted slightly.
	dishR := cfg.dishRadius * 0.62
	dishBase := msatVec3{0, halfH * 0.45, -r * 0.92}
	dishCenter := msatVec3{0, halfH * 0.62, -r - dishR*0.68}
	dishDir := msatNormalizeVec3(msatVec3{0, 0.25, -1})
	msatAddCylinder(b.carbon, dishBase, dishCenter, r*0.045, r*0.035, 8, true, true)
	msatAddParabolicDish(b.thermal, dishCenter, dishDir, dishR, dishR*0.26, dishR*0.04, msatMaxInt(12, segs*2/3))

	// Top dipole antenna mast rising along +Y.
	mastBase := halfH + h*0.075
	mastTop := mastBase + h*0.78
	msatAddCylinder(b.carbon, msatVec3{0, mastBase, 0}, msatVec3{0, mastTop, 0}, r*0.085, r*0.042, 12, true, true)
	// Crossed dipole elements at two elevations.
	dipoleSpan := math.Max(r*1.15, cfg.wingSpan*0.18)
	for lvlIdx, frac := range []float64{0.42, 0.78} {
		my := mastBase + (mastTop-mastBase)*frac
		scale := 1.0 - float64(lvlIdx)*0.28
		rotOff := deployRad + float64(lvlIdx)*math.Pi/4.0 + rng.RangeFloat(-0.08, 0.08)
		for i := 0; i < 4; i++ {
			ang := rotOff + float64(i)*math.Pi/2.0
			p0 := msatVec3{0, my, 0}
			p1 := msatVec3{math.Cos(ang) * dipoleSpan * scale, my, math.Sin(ang) * dipoleSpan * scale}
			msatAddCylinder(b.metal, p0, p1, r*0.022, r*0.014, 6, true, true)
		}
	}
	msatAddSphere(b.emissive, msatVec3{0, mastTop + r*0.05, 0}, r*0.07, 10, 8)

	// Bottom apogee motor nozzle.
	nozzleTop := -halfH - h*0.075
	nozzleLen := h * 0.26
	msatAddCylinder(b.metal, msatVec3{0, nozzleTop, 0}, msatVec3{0, nozzleTop - nozzleLen, 0}, r*0.18, r*0.32, segs, true, true)

	// 4 radial spin-stabilization magnetometer booms around lower rim.
	boomLen := math.Max(r*0.55, cfg.wingSpan*0.10)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		p0 := msatVec3{math.Cos(ang) * r, -halfH * 0.65, math.Sin(ang) * r}
		p1 := msatVec3{math.Cos(ang) * (r + boomLen), -halfH * 0.65, math.Sin(ang) * (r + boomLen)}
		msatAddCylinder(b.carbon, p0, p1, r*0.025, r*0.016, 6, true, true)
		msatAddSphere(b.metal, p1, r*0.055, 8, 6)
	}
}

// -----------------------------------------------------------------------------
// Shared spacecraft sub-assemblies
// -----------------------------------------------------------------------------

// msatAddSolarWing appends an articulated solar wing array extending from root
// along sideSign * +X with yoke boom, hinge knuckles, and framed solar panels.
func msatAddSolarWing(solar, carbon, metal *msatSubmesh, root msatVec3, sideSign, span, chord float64, panels int, deployRad float64) {
	if panels < 1 {
		panels = 1
	}
	yokeLen := math.Max(span*0.18, chord*0.32)
	arrayLen := math.Max(span-yokeLen, chord*0.5)
	panelGap := arrayLen * 0.028
	panelLen := (arrayLen - panelGap*float64(panels-1)) / float64(panels)
	thick := math.Max(chord*0.026, 0.02)

	// Yoke boom from bus root to first panel inner edge.
	yokeEnd := msatVec3{root.x + sideSign*yokeLen, root.y, root.z}
	msatAddCylinder(carbon, root, yokeEnd, thick*1.15, thick*0.95, 8, true, true)
	msatAddCylinder(carbon, msatVec3{yokeEnd.x, yokeEnd.y - chord*0.36, yokeEnd.z}, msatVec3{yokeEnd.x, yokeEnd.y + chord*0.36, yokeEnd.z}, thick*0.75, thick*0.75, 8, true, true)
	msatAddCylinder(carbon, root, msatVec3{yokeEnd.x, yokeEnd.y + chord*0.32, yokeEnd.z}, thick*0.55, thick*0.45, 6, true, true)
	msatAddCylinder(carbon, root, msatVec3{yokeEnd.x, yokeEnd.y - chord*0.32, yokeEnd.z}, thick*0.55, thick*0.45, 6, true, true)

	// Rotate panel plane around X axis by deployRad.
	cosA := math.Cos(deployRad)
	sinA := math.Sin(deployRad)

	for i := 0; i < panels; i++ {
		px := yokeEnd.x + sideSign*(panelLen*0.5+float64(i)*(panelLen+panelGap))
		center := msatVec3{px, root.y, root.z}

		// Metallic backing frame.
		msatAddBox(metal, center, msatVec3{panelLen, chord, thick}, deployRad, 0, 0)

		// Front and back dark-blue photovoltaic cell blankets.
		off := msatVec3{0, -sinA * thick * 0.56, cosA * thick * 0.56}
		msatAddBox(solar, msatAdd(center, off), msatVec3{panelLen * 0.94, chord * 0.92, thick * 0.28}, deployRad, 0, 0)
		msatAddBox(solar, msatSub(center, off), msatVec3{panelLen * 0.94, chord * 0.92, thick * 0.28}, deployRad, 0, 0)

		// Inter-panel hinge pins.
		if i > 0 {
			hx := yokeEnd.x + sideSign*(float64(i)*(panelLen+panelGap)-panelGap*0.5)
			for _, hy := range []float64{-chord * 0.34, chord * 0.34} {
				hPos := msatVec3{hx, root.y + hy*cosA, root.z + hy*sinA}
				msatAddCylinder(carbon, msatVec3{hx - panelGap*0.9, hPos.y, hPos.z}, msatVec3{hx + panelGap*0.9, hPos.y, hPos.z}, thick*0.55, thick*0.55, 6, true, true)
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Geometry primitives & math helpers
// -----------------------------------------------------------------------------

type msatSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *msatSubmesh) AddVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = msatNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *msatSubmesh) AddTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *msatSubmesh) AddFlatQuad(a, b, c, d msatVec3, u0, v0, u1, v1 float64) {
	nx, ny, nz := msatTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	ia := m.AddVertex(a.x, a.y, a.z, nx, ny, nz, u0, v0)
	ib := m.AddVertex(b.x, b.y, b.z, nx, ny, nz, u1, v0)
	ic := m.AddVertex(c.x, c.y, c.z, nx, ny, nz, u1, v1)
	id := m.AddVertex(d.x, d.y, d.z, nx, ny, nz, u0, v1)
	m.AddTri(ia, ib, ic)
	m.AddTri(ia, ic, id)
}

type msatVec3 struct {
	x, y, z float64
}

func msatAdd(a, b msatVec3) msatVec3 { return msatVec3{a.x + b.x, a.y + b.y, a.z + b.z} }

func msatSub(a, b msatVec3) msatVec3 { return msatVec3{a.x - b.x, a.y - b.y, a.z - b.z} }

func msatScale(a msatVec3, s float64) msatVec3 { return msatVec3{a.x * s, a.y * s, a.z * s} }

func msatLerp(a, b msatVec3, t float64) msatVec3 {
	return msatVec3{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t, a.z + (b.z-a.z)*t}
}

func msatCross(a, b msatVec3) msatVec3 {
	return msatVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func msatNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func msatNormalizeVec3(v msatVec3) msatVec3 {
	nx, ny, nz := msatNormalize3(v.x, v.y, v.z)
	return msatVec3{nx, ny, nz}
}

func msatTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return msatNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
}

func msatRotateEuler(v msatVec3, rx, ry, rz float64) msatVec3 {
	// X rotation
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = msatVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	// Y rotation
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = msatVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	// Z rotation
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = msatVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

func msatOrthoBasis(axis msatVec3) (msatVec3, msatVec3) {
	n := msatNormalizeVec3(axis)
	ref := msatVec3{0, 1, 0}
	if math.Abs(n.y) > 0.92 {
		ref = msatVec3{1, 0, 0}
	}
	u := msatNormalizeVec3(msatCross(ref, n))
	v := msatNormalizeVec3(msatCross(n, u))
	return u, v
}

// msatAddBox appends an oriented box centered at center with full extents size.
func msatAddBox(sm *msatSubmesh, center, size msatVec3, rx, ry, rz float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	corners := [8]msatVec3{
		{-hx, -hy, -hz},
		{hx, -hy, -hz},
		{hx, hy, -hz},
		{-hx, hy, -hz},
		{-hx, -hy, hz},
		{hx, -hy, hz},
		{hx, hy, hz},
		{-hx, hy, hz},
	}
	for i := range corners {
		corners[i] = msatAdd(center, msatRotateEuler(corners[i], rx, ry, rz))
	}
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z
		{1, 0, 3, 2}, // -Z
		{5, 1, 2, 6}, // +X
		{0, 4, 7, 3}, // -X
		{7, 6, 2, 3}, // +Y
		{0, 1, 5, 4}, // -Y
	}
	for _, f := range faces {
		sm.AddFlatQuad(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]], 0, 0, 1, 1)
	}
}

// msatAddFacetedPrism appends a flat-faceted prism along the Y axis from y0 to y1.
func msatAddFacetedPrism(sm *msatSubmesh, y0, y1, r0, r1 float64, sides int, rotY float64, capBottom, capTop bool) {
	if sides < 3 {
		sides = 3
	}
	for i := 0; i < sides; i++ {
		a0 := rotY + float64(i)*2.0*math.Pi/float64(sides)
		a1 := rotY + float64(i+1)*2.0*math.Pi/float64(sides)
		p00 := msatVec3{math.Cos(a0) * r0, y0, math.Sin(a0) * r0}
		p10 := msatVec3{math.Cos(a1) * r0, y0, math.Sin(a1) * r0}
		p11 := msatVec3{math.Cos(a1) * r1, y1, math.Sin(a1) * r1}
		p01 := msatVec3{math.Cos(a0) * r1, y1, math.Sin(a0) * r1}
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		// Outward winding when viewed from outside (+R).
		sm.AddFlatQuad(p00, p01, p11, p10, u0, 0, u1, 1)
	}
	if capBottom && r0 > 1e-6 {
		cIdx := sm.AddVertex(0, y0, 0, 0, -1, 0, 0.5, 0.5)
		for i := 0; i < sides; i++ {
			a0 := rotY + float64(i)*2.0*math.Pi/float64(sides)
			a1 := rotY + float64(i+1)*2.0*math.Pi/float64(sides)
			v0 := sm.AddVertex(math.Cos(a0)*r0, y0, math.Sin(a0)*r0, 0, -1, 0, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			v1 := sm.AddVertex(math.Cos(a1)*r0, y0, math.Sin(a1)*r0, 0, -1, 0, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			sm.AddTri(cIdx, v0, v1)
		}
	}
	if capTop && r1 > 1e-6 {
		cIdx := sm.AddVertex(0, y1, 0, 0, 1, 0, 0.5, 0.5)
		for i := 0; i < sides; i++ {
			a0 := rotY + float64(i)*2.0*math.Pi/float64(sides)
			a1 := rotY + float64(i+1)*2.0*math.Pi/float64(sides)
			v0 := sm.AddVertex(math.Cos(a0)*r1, y1, math.Sin(a0)*r1, 0, 1, 0, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
			v1 := sm.AddVertex(math.Cos(a1)*r1, y1, math.Sin(a1)*r1, 0, 1, 0, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
			sm.AddTri(cIdx, v1, v0)
		}
	}
}

// msatAddCylinder appends a smooth cylinder or frustum between p0 and p1.
func msatAddCylinder(sm *msatSubmesh, p0, p1 msatVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	diff := msatSub(p1, p0)
	length := math.Sqrt(diff.x*diff.x + diff.y*diff.y + diff.z*diff.z)
	if length < 1e-7 {
		return
	}
	axis := msatScale(diff, 1.0/length)
	u, v := msatOrthoBasis(axis)
	slope := (r0 - r1) / length

	baseIdx := uint32(len(sm.positions))
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := frac * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := msatAdd(msatScale(u, ca), msatScale(v, sa))
		n := msatNormalizeVec3(msatAdd(radial, msatScale(axis, slope)))

		v0Pos := msatAdd(p0, msatScale(radial, r0))
		v1Pos := msatAdd(p1, msatScale(radial, r1))
		sm.AddVertex(v0Pos.x, v0Pos.y, v0Pos.z, n.x, n.y, n.z, frac, 0)
		sm.AddVertex(v1Pos.x, v1Pos.y, v1Pos.z, n.x, n.y, n.z, frac, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		sm.AddTri(i0, i2, i3)
		sm.AddTri(i0, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := msatScale(axis, -1)
		cIdx := sm.AddVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		ringStart := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := msatAdd(msatScale(u, ca), msatScale(v, sa))
			vp := msatAdd(p0, msatScale(radial, r0))
			sm.AddVertex(vp.x, vp.y, vp.z, n0.x, n0.y, n0.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sm.AddTri(cIdx, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}

	if cap1 && r1 > 1e-6 {
		cIdx := sm.AddVertex(p1.x, p1.y, p1.z, axis.x, axis.y, axis.z, 0.5, 0.5)
		ringStart := uint32(len(sm.positions))
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := msatAdd(msatScale(u, ca), msatScale(v, sa))
			vp := msatAdd(p1, msatScale(radial, r1))
			sm.AddVertex(vp.x, vp.y, vp.z, axis.x, axis.y, axis.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sm.AddTri(cIdx, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

// msatAddLathe revolves a 2D (radius, y) profile around the local Y axis.
func msatAddLathe(sm *msatSubmesh, profile [][2]float64, segs int, offset msatVec3, rx, ry, rz float64) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rows := len(profile)
	baseIdx := uint32(len(sm.positions))

	for row := 0; row < rows; row++ {
		r := profile[row][0]
		y := profile[row][1]
		// Estimate tangent along profile.
		var dr, dy float64
		switch {
		case row == 0:
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		case row == rows-1:
			dr = profile[rows-1][0] - profile[rows-2][0]
			dy = profile[rows-1][1] - profile[rows-2][1]
		default:
			dr = profile[row+1][0] - profile[row-1][0]
			dy = profile[row+1][1] - profile[row-1][1]
		}
		// Outward normal in (r, y) plane for profile ordered top->bottom or bottom->top.
		nr := -dy
		ny := dr
		vCoord := float64(row) / float64(rows-1)

		for col := 0; col <= segs; col++ {
			uCoord := float64(col) / float64(segs)
			ang := uCoord * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			localP := msatVec3{ca * r, y, sa * r}
			localN := msatVec3{ca * nr, ny, sa * nr}
			worldP := msatAdd(offset, msatRotateEuler(localP, rx, ry, rz))
			worldN := msatNormalizeVec3(msatRotateEuler(localN, rx, ry, rz))
			sm.AddVertex(worldP.x, worldP.y, worldP.z, worldN.x, worldN.y, worldN.z, uCoord, vCoord)
		}
	}

	stride := uint32(segs + 1)
	for row := 0; row < rows-1; row++ {
		for col := 0; col < segs; col++ {
			i00 := baseIdx + uint32(row)*stride + uint32(col)
			i10 := i00 + 1
			i01 := i00 + stride
			i11 := i01 + 1
			sm.AddTri(i00, i11, i01)
			sm.AddTri(i00, i10, i11)
		}
	}
}

// msatAddParabolicDish appends a double-sided parabolic dish shell oriented along dir.
func msatAddParabolicDish(sm *msatSubmesh, center, dir msatVec3, radius, depth, thickness float64, segs int) {
	if segs < 6 || radius <= 1e-6 {
		return
	}
	axis := msatNormalizeVec3(dir)
	u, v := msatOrthoBasis(axis)
	rings := 6

	// Helper to emit one paraboloid surface (front concave or back convex).
	emitSurface := func(zOff float64, flip bool) {
		baseIdx := uint32(len(sm.positions))
		for rIdx := 0; rIdx <= rings; rIdx++ {
			t := float64(rIdx) / float64(rings)
			rad := t * radius
			z := depth*t*t + zOff
			// dz/dr = 2*depth*rad / radius^2
			dzdr := 2.0 * depth * rad / (radius * radius)
			for cIdx := 0; cIdx <= segs; cIdx++ {
				uCoord := float64(cIdx) / float64(segs)
				ang := uCoord * 2.0 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				radial := msatAdd(msatScale(u, ca), msatScale(v, sa))
				pos := msatAdd(center, msatAdd(msatScale(radial, rad), msatScale(axis, z)))
				n := msatNormalizeVec3(msatAdd(msatScale(radial, -dzdr), axis))
				if flip {
					n = msatScale(n, -1)
				}
				sm.AddVertex(pos.x, pos.y, pos.z, n.x, n.y, n.z, uCoord, t)
			}
		}
		stride := uint32(segs + 1)
		for rIdx := 0; rIdx < rings; rIdx++ {
			for cIdx := 0; cIdx < segs; cIdx++ {
				i00 := baseIdx + uint32(rIdx)*stride + uint32(cIdx)
				i10 := i00 + 1
				i01 := i00 + stride
				i11 := i01 + 1
				if !flip {
					sm.AddTri(i00, i11, i10)
					sm.AddTri(i00, i01, i11)
				} else {
					sm.AddTri(i00, i10, i11)
					sm.AddTri(i00, i01, i11)
				}
			}
		}
	}

	emitSurface(0, false)
	emitSurface(-thickness, true)

	// Rim ring closing the front and back shells.
	p0 := msatAdd(center, msatScale(axis, depth-thickness))
	p1 := msatAdd(center, msatScale(axis, depth))
	msatAddCylinder(sm, p0, p1, radius, radius, segs, false, false)
}

// msatAddSphere appends a UV sphere centered at center.
func msatAddSphere(sm *msatSubmesh, center msatVec3, radius float64, segs, rings int) {
	if segs < 4 {
		segs = 4
	}
	if rings < 3 {
		rings = 3
	}
	baseIdx := uint32(len(sm.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2.0 * math.Pi
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			sm.AddVertex(center.x+nx*radius, center.y+ny*radius, center.z+nz*radius, nx, ny, nz, u, v)
		}
	}
	stride := uint32(segs + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			i00 := baseIdx + uint32(r)*stride + uint32(s)
			i10 := i00 + 1
			i01 := i00 + stride
			i11 := i01 + 1
			sm.AddTri(i00, i10, i11)
			sm.AddTri(i00, i11, i01)
		}
	}
}

// msatAddTorus appends a torus centered at center with symmetry axis.
func msatAddTorus(sm *msatSubmesh, center, axis msatVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	nAxis := msatNormalizeVec3(axis)
	u, v := msatOrthoBasis(nAxis)
	baseIdx := uint32(len(sm.positions))

	for i := 0; i <= majorSegs; i++ {
		uCoord := float64(i) / float64(majorSegs)
		theta := uCoord * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radial := msatAdd(msatScale(u, ct), msatScale(v, st))
		ringCenter := msatAdd(center, msatScale(radial, majorR))

		for j := 0; j <= minorSegs; j++ {
			vCoord := float64(j) / float64(minorSegs)
			phi := vCoord * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			normal := msatNormalizeVec3(msatAdd(msatScale(radial, cp), msatScale(nAxis, sp)))
			pos := msatAdd(ringCenter, msatScale(normal, minorR))
			sm.AddVertex(pos.x, pos.y, pos.z, normal.x, normal.y, normal.z, uCoord, vCoord)
		}
	}

	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			i00 := baseIdx + uint32(i)*stride + uint32(j)
			i10 := i00 + 1
			i01 := i00 + stride
			i11 := i01 + 1
			sm.AddTri(i00, i01, i11)
			sm.AddTri(i00, i11, i10)
		}
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & utility helpers
// -----------------------------------------------------------------------------

type msatRNG struct {
	state uint64
}

func msatNewRNG(seed int64) *msatRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &msatRNG{state: s}
}

func (r *msatRNG) NextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *msatRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *msatRNG) RangeFloat(lo, hi float64) float64 {
	return lo + r.Float64()*(hi-lo)
}

func msatIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msatClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func msatMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func msatCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func msatParseHexRGBLinear(raw string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	val, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid #RRGGBB hex color %q: %w", raw, err)
	}
	r := msatSRGBToLinear(float64((val>>16)&0xff) / 255.0)
	g := msatSRGBToLinear(float64((val>>8)&0xff) / 255.0)
	b := msatSRGBToLinear(float64(val&0xff) / 255.0)
	return [3]float64{r, g, b}, nil
}

func msatSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func msatWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshsatellite-*.tmp")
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
