package meshge

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mgnpdDefaultStyle  = "diesel"
	mgnpdDefaultWidth  = 1.6
	mgnpdDefaultDepth  = 0.95
	mgnpdDefaultHeight = 1.25
	mgnpdDefaultSeed   = int64(1)
	mgnpdCylSegs       = 16
	mgnpdRingSegs      = 24
)

type mgnpdOptions struct {
	style    string
	material string
	width    float64
	depth    float64
	height   float64
	lit      bool
	seed     int64
}

type mgnpdReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   int        `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mgnpdResult struct {
	clikit.Result
	mgnpdReport
}

// mgnpdStyles maps the -style values of gen mesh generator that build the skid-mounted diesel, outrigger fusion and roll-cage portable generator pods kiln gen mesh generatorpod made, before it was merged into generator, to that builder's own style names.
var mgnpdStyles = map[string]string{"skid-diesel": "diesel", "outrigger-fusion": "fusion", "roll-cage": "portable"}

// mgnpdOnly are the flags that only those styles read.
var mgnpdOnly = []string{"material", "width", "depth", "height", "seed"}

// mgnpdFlags are those styles' own flags.
type mgnpdFlags struct {
	material string
	width    float64
	depth    float64
	height   float64
	seed     int64
}

func (f *mgnpdFlags) define(fs *flag.FlagSet) {
	fs.StringVar(&f.material, "material", "", "with -style skid-diesel, outrigger-fusion or roll-cage, material `preset`: olive, desert, safety, scifi, or weathered (empty uses style default)")
	fs.Float64Var(&f.width, "width", mgnpdDefaultWidth, "with -style skid-diesel, outrigger-fusion or roll-cage, overall generator pod `width` in meters (> 0)")
	fs.Float64Var(&f.depth, "depth", mgnpdDefaultDepth, "with -style skid-diesel, outrigger-fusion or roll-cage, overall generator pod `depth` in meters (> 0)")
	fs.Float64Var(&f.height, "height", mgnpdDefaultHeight, "with -style skid-diesel, outrigger-fusion or roll-cage, overall generator pod `height` in meters (> 0)")
	fs.Int64Var(&f.seed, "seed", mgnpdDefaultSeed, "with -style skid-diesel, outrigger-fusion or roll-cage, deterministic PRNG `seed` for control switch, gauge, and hardware variation")
}

// mgnpdArgs are the generator flags those styles read besides their own.
type mgnpdArgs struct {
	style  string
	lit    bool
	out    string
	asJSON bool
	flags  mgnpdFlags
}

// mgnpdRun builds -style skid-diesel, outrigger-fusion or roll-cage; -lit defaults to true for them as for the generator's own styles.
func mgnpdRun(a *clikit.IO, set map[string]bool, v mgnpdArgs) error {
	for _, name := range []string{"scale", "body-color", "frame-color", "glow-color"} {
		if set[name] {
			return clikit.Usagef("-%s does not apply to -style %s", name, v.style)
		}
	}
	style := mgnpdStyles[v.style]
	material := strings.ToLower(strings.TrimSpace(v.flags.material))
	if material == "" {
		material = mgnpdDefaultMaterialForStyle(style)
	} else if !mgnpdValidMaterial(material) {
		return clikit.Usagef("-material must be olive, desert, safety, scifi, or weathered, got %q", material)
	}
	width, depth, height := v.flags.width, v.flags.depth, v.flags.height
	if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
		return clikit.Usagef("-width must be finite and > 0, got %v", width)
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
		return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
		return clikit.Usagef("-height must be finite and > 0, got %v", height)
	}

	opts := mgnpdOptions{
		style:    style,
		material: material,
		width:    width,
		depth:    depth,
		height:   height,
		lit:      v.lit,
		seed:     v.flags.seed,
	}

	rep, err := mgnpdWriteGLB(v.out, opts)
	if err != nil {
		return err
	}

	doc := mgnpdResult{
		Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshgenerator"},
		mgnpdReport: rep,
	}
	if !v.asJSON {
		fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
			doc.Output, doc.Style, doc.Material, doc.Lit, doc.Vertices, doc.Triangles, doc.Submeshes)
	}
	return a.Finish(v.asJSON, &doc, &doc.Result)
}

func mgnpdDefaultMaterialForStyle(style string) string {
	switch style {
	case "fusion":
		return "scifi"
	case "portable":
		return "safety"
	default:
		return "olive"
	}
}

func mgnpdValidMaterial(mat string) bool {
	switch mat {
	case "olive", "desert", "safety", "scifi", "weathered":
		return true
	default:
		return false
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG (splitmix64)
// ---------------------------------------------------------------------------

type mgnpdRNG struct {
	state uint64
}

func mgnpdNewRNG(seed int64) *mgnpdRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mgnpdRNG{state: s}
}

func (r *mgnpdRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mgnpdRNG) float01() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mgnpdRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float01()*(hi-lo)
}

// ---------------------------------------------------------------------------
// Mesh accumulation & material buckets
// ---------------------------------------------------------------------------

type mgnpdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgnpdSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mgnpdNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgnpdSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mgnpdSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

type mgnpdMatSet struct {
	frame     *mgnpdSubmesh // tubular roll-cage, skid rails, exoskeleton ribs, lifting lugs
	body      *mgnpdSubmesh // canopy panels, acoustic housing, armor shrouds, louvers
	darkMetal *mgnpdSubmesh // engine block, radiator core, stator rings, wheel rims, breaker housings
	chrome    *mgnpdSubmesh // exhaust muffler stack, heat shields, fasteners, pipe fittings, latches
	tank      *mgnpdSubmesh // fuel tank, pressurized coolant canisters, filler neck, warning bands
	panel     *mgnpdSubmesh // control panel face, junction boxes, bezel plates
	rubber    *mgnpdSubmesh // vibration isolator pads, tires, handle grips, power outlet boots
	gauge     *mgnpdSubmesh // dial faces, warning plaques, analog gauge backgrounds
	emissive  *mgnpdSubmesh // status LEDs, backlit displays, fusion containment coils & plasma core
}

func mgnpdNewMatSet() *mgnpdMatSet {
	return &mgnpdMatSet{
		frame:     &mgnpdSubmesh{},
		body:      &mgnpdSubmesh{},
		darkMetal: &mgnpdSubmesh{},
		chrome:    &mgnpdSubmesh{},
		tank:      &mgnpdSubmesh{},
		panel:     &mgnpdSubmesh{},
		rubber:    &mgnpdSubmesh{},
		gauge:     &mgnpdSubmesh{},
		emissive:  &mgnpdSubmesh{},
	}
}

func (ms *mgnpdMatSet) all() []*mgnpdSubmesh {
	return []*mgnpdSubmesh{
		ms.frame, ms.body, ms.darkMetal, ms.chrome, ms.tank,
		ms.panel, ms.rubber, ms.gauge, ms.emissive,
	}
}

// ---------------------------------------------------------------------------
// Material presets
// ---------------------------------------------------------------------------

type mgnpdMatDef struct {
	sub *mgnpdSubmesh
	mat scenemodel.Material
}

func mgnpdMaterialPalette(ms *mgnpdMatSet, opts mgnpdOptions) []mgnpdMatDef {
	frameMat := scenemodel.Material{
		Name:        "genpod_frame_steel",
		DoubleSided: true,
		BaseColor:   math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.16, W: 1.0},
		Roughness:   0.42,
		Metallic:    0.82,
	}
	bodyMat := scenemodel.Material{
		Name:      "genpod_body_olive",
		BaseColor: math3d.Vec4{X: 0.25, Y: 0.29, Z: 0.19, W: 1.0},
		Roughness: 0.56,
		Metallic:  0.22,
	}
	darkMetalMat := scenemodel.Material{
		Name:      "genpod_cast_iron",
		BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.13, W: 1.0},
		Roughness: 0.52,
		Metallic:  0.78,
	}
	chromeMat := scenemodel.Material{
		Name:      "genpod_brushed_steel",
		BaseColor: math3d.Vec4{X: 0.72, Y: 0.74, Z: 0.76, W: 1.0},
		Roughness: 0.28,
		Metallic:  0.90,
	}
	tankMat := scenemodel.Material{
		Name:      "genpod_tank_olive_dark",
		BaseColor: math3d.Vec4{X: 0.18, Y: 0.21, Z: 0.15, W: 1.0},
		Roughness: 0.44,
		Metallic:  0.46,
	}
	panelMat := scenemodel.Material{
		Name:      "genpod_control_panel",
		BaseColor: math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.20, W: 1.0},
		Roughness: 0.38,
		Metallic:  0.65,
	}
	rubberMat := scenemodel.Material{
		Name:      "genpod_vulcanized_rubber",
		BaseColor: math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1.0},
		Roughness: 0.86,
		Metallic:  0.02,
	}
	gaugeMat := scenemodel.Material{
		Name:      "genpod_gauge_face",
		BaseColor: math3d.Vec4{X: 0.88, Y: 0.86, Z: 0.78, W: 1.0},
		Roughness: 0.34,
		Metallic:  0.06,
	}
	emissiveMat := scenemodel.Material{
		Name:      "genpod_indicator_amber",
		BaseColor: math3d.Vec4{X: 0.86, Y: 0.52, Z: 0.12, W: 1.0},
		Roughness: 0.22,
		Metallic:  0.10,
	}

	switch opts.material {
	case "desert":
		bodyMat.Name = "genpod_body_desert_tan"
		bodyMat.BaseColor = math3d.Vec4{X: 0.64, Y: 0.56, Z: 0.41, W: 1.0}
		bodyMat.Roughness = 0.62
		frameMat.BaseColor = math3d.Vec4{X: 0.22, Y: 0.20, Z: 0.17, W: 1.0}
		tankMat.Name = "genpod_tank_sand"
		tankMat.BaseColor = math3d.Vec4{X: 0.48, Y: 0.40, Z: 0.29, W: 1.0}
	case "safety":
		bodyMat.Name = "genpod_body_safety_yellow"
		bodyMat.BaseColor = math3d.Vec4{X: 0.88, Y: 0.64, Z: 0.08, W: 1.0}
		bodyMat.Roughness = 0.36
		bodyMat.Metallic = 0.18
		frameMat.BaseColor = math3d.Vec4{X: 0.11, Y: 0.11, Z: 0.12, W: 1.0}
		tankMat.Name = "genpod_tank_safety_red"
		tankMat.BaseColor = math3d.Vec4{X: 0.74, Y: 0.14, Z: 0.11, W: 1.0}
		tankMat.Roughness = 0.34
	case "scifi":
		bodyMat.Name = "genpod_body_titanium_alloy"
		bodyMat.BaseColor = math3d.Vec4{X: 0.58, Y: 0.63, Z: 0.68, W: 1.0}
		bodyMat.Roughness = 0.30
		bodyMat.Metallic = 0.72
		frameMat.Name = "genpod_frame_carbon_gunmetal"
		frameMat.BaseColor = math3d.Vec4{X: 0.15, Y: 0.18, Z: 0.22, W: 1.0}
		frameMat.Roughness = 0.34
		frameMat.Metallic = 0.86
		tankMat.Name = "genpod_coolant_canister"
		tankMat.BaseColor = math3d.Vec4{X: 0.16, Y: 0.44, Z: 0.56, W: 1.0}
		tankMat.Roughness = 0.26
		tankMat.Metallic = 0.62
		emissiveMat.Name = "genpod_fusion_plasma_cyan"
		emissiveMat.BaseColor = math3d.Vec4{X: 0.24, Y: 0.82, Z: 0.98, W: 1.0}
	case "weathered":
		bodyMat.Name = "genpod_body_weathered_steel"
		bodyMat.BaseColor = math3d.Vec4{X: 0.34, Y: 0.27, Z: 0.22, W: 1.0}
		bodyMat.Roughness = 0.76
		bodyMat.Metallic = 0.45
		frameMat.BaseColor = math3d.Vec4{X: 0.20, Y: 0.16, Z: 0.14, W: 1.0}
		frameMat.Roughness = 0.72
		tankMat.Name = "genpod_tank_oxidized"
		tankMat.BaseColor = math3d.Vec4{X: 0.42, Y: 0.22, Z: 0.14, W: 1.0}
		tankMat.Roughness = 0.78
		chromeMat.BaseColor = math3d.Vec4{X: 0.52, Y: 0.49, Z: 0.45, W: 1.0}
		chromeMat.Roughness = 0.48
	}

	if opts.style == "fusion" && opts.material != "scifi" {
		emissiveMat.Name = "genpod_fusion_coil_glow"
		emissiveMat.BaseColor = math3d.Vec4{X: 0.26, Y: 0.80, Z: 0.96, W: 1.0}
	}

	if opts.lit {
		if opts.style == "fusion" || opts.material == "scifi" {
			emissiveMat.Emissive = math3d.Vec3{X: 0.32, Y: 1.75, Z: 2.35}
		} else {
			emissiveMat.Emissive = math3d.Vec3{X: 2.10, Y: 1.15, Z: 0.18}
		}
	} else {
		emissiveMat.BaseColor = math3d.Vec4{X: 0.22, Y: 0.28, Z: 0.32, W: 1.0}
		emissiveMat.Roughness = 0.38
		emissiveMat.Metallic = 0.45
	}

	return []mgnpdMatDef{
		{sub: ms.frame, mat: frameMat},
		{sub: ms.body, mat: bodyMat},
		{sub: ms.darkMetal, mat: darkMetalMat},
		{sub: ms.chrome, mat: chromeMat},
		{sub: ms.tank, mat: tankMat},
		{sub: ms.panel, mat: panelMat},
		{sub: ms.rubber, mat: rubberMat},
		{sub: ms.gauge, mat: gaugeMat},
		{sub: ms.emissive, mat: emissiveMat},
	}
}

// ---------------------------------------------------------------------------
// Scene assembly & GLB export
// ---------------------------------------------------------------------------

func mgnpdBuildScene(opts mgnpdOptions) (*scenemodel.Built, mgnpdReport, error) {
	rng := mgnpdNewRNG(opts.seed)
	ms := mgnpdNewMatSet()

	switch opts.style {
	case "diesel":
		mgnpdBuildDiesel(ms, rng)
	case "fusion":
		mgnpdBuildFusion(ms, rng)
	case "portable":
		mgnpdBuildPortable(ms, rng)
	default:
		return nil, mgnpdReport{}, fmt.Errorf("gen mesh generatorpod: unsupported style %q", opts.style)
	}

	mgnpdFitAndGroundAll(ms, opts.width, opts.depth, opts.height)

	matDefs := mgnpdMaterialPalette(ms, opts)
	parts := make([]scenemodel.Part, 0, len(matDefs))
	hasEmissive := false
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 || len(def.sub.indices) == 0 {
			continue
		}
		if def.mat.Emissive.X > 0 || def.mat.Emissive.Y > 0 || def.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   authorwinding.FaceOutward(def.sub.positions, def.sub.normals, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}
	if len(parts) == 0 {
		return nil, mgnpdReport{}, errors.New("gen mesh generatorpod: generated empty scene")
	}

	root := scene3d.NewNode("main")
	nodeName := "generator_pod_" + opts.style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mgnpdReport{}, fmt.Errorf("gen mesh generatorpod: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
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

	rep := mgnpdReport{
		Style:       opts.style,
		Material:    opts.material,
		Width:       mgnpdRound4(opts.width),
		Depth:       mgnpdRound4(opts.depth),
		Height:      mgnpdRound4(opts.height),
		Lit:         opts.lit,
		Seed:        opts.seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   len(parts),
		BoundsMin:   mgnpdCleanVec3(bMin),
		BoundsMax:   mgnpdCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgnpdWriteGLB(outPath string, opts mgnpdOptions) (mgnpdReport, error) {
	built, rep, err := mgnpdBuildScene(opts)
	if err != nil {
		return mgnpdReport{}, err
	}
	rep.Output = outPath

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgnpdReport{}, fmt.Errorf("gen mesh generatorpod: export glb: %w", err)
	}
	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return mgnpdReport{}, fmt.Errorf("gen mesh generatorpod: mkdir %s: %w", dir, err)
		}
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return mgnpdReport{}, fmt.Errorf("gen mesh generatorpod: write %s: %w", outPath, err)
	}
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Military Diesel Skid Generator
// ---------------------------------------------------------------------------

func mgnpdBuildDiesel(ms *mgnpdMatSet, rng *mgnpdRNG) {
	// 1. Heavy steel skid rails with upturned sled tips and forklift pockets.
	for _, zs := range []float64{-0.38, 0.38} {
		// Main lower runner beam.
		mgnpdAddBox(ms.frame, 0.0, 0.055, zs, 1.48, 0.09, 0.085)
		// Upturned sled noses at both ends.
		for _, xs := range []float64{-1.0, 1.0} {
			mgnpdAddTube(ms.frame, [][3]float64{
				{xs * 0.72, 0.055, zs},
				{xs * 0.80, 0.095, zs},
				{xs * 0.84, 0.145, zs},
			}, 0.036, 10)
			// Tie-down tow shackle eye.
			mgnpdAddTorus(ms.chrome, xs*0.81, 0.11, zs, 0.026, 0.008, 12, 8, [3]float64{0, 0, 1})
		}
		// Rubber ground-contact wear strips.
		mgnpdAddBox(ms.rubber, 0.0, 0.008, zs, 1.42, 0.016, 0.075)
	}
	// Transverse skid crossbeams & forklift pocket shrouds.
	for _, xb := range []float64{-0.64, -0.22, 0.22, 0.64} {
		mgnpdAddBox(ms.frame, xb, 0.065, 0.0, 0.07, 0.07, 0.78)
	}
	for _, xf := range []float64{-0.36, 0.36} {
		mgnpdAddBox(ms.darkMetal, xf, 0.075, 0.0, 0.18, 0.075, 0.84)
	}

	// 2. Sub-base integrated belly fuel tank with filler neck and sight glass.
	mgnpdAddBox(ms.tank, 0.0, 0.175, 0.0, 1.32, 0.14, 0.74)
	// Fuel tank seam ribs.
	for _, xr := range []float64{-0.42, 0.0, 0.42} {
		mgnpdAddBox(ms.frame, xr, 0.175, 0.0, 0.03, 0.15, 0.76)
	}
	// Fuel filler neck & knurled cap on front-left deck step.
	mgnpdAddCylinderY(ms.tank, -0.58, 0.24, 0.32, 0.036, 0.065, 14)
	mgnpdAddCylinderY(ms.chrome, -0.58, 0.305, 0.32, 0.044, 0.028, 14)
	// Vertical fuel sight gauge on front flank.
	mgnpdAddCylinderY(ms.gauge, -0.46, 0.12, 0.382, 0.012, 0.11, 10)
	mgnpdAddBox(ms.chrome, -0.46, 0.125, 0.382, 0.032, 0.018, 0.022)
	mgnpdAddBox(ms.chrome, -0.46, 0.225, 0.382, 0.032, 0.018, 0.022)

	// 3. Vibration isolator mounts supporting the acoustic canopy.
	for _, xm := range []float64{-0.56, 0.56} {
		for _, zm := range []float64{-0.30, 0.30} {
			mgnpdAddCylinderY(ms.rubber, xm, 0.245, zm, 0.038, 0.035, 12)
			mgnpdAddCylinderY(ms.chrome, xm, 0.245, zm, 0.016, 0.045, 10)
		}
	}

	// 4. Armored acoustic canopy housing with sloped weather roof.
	mgnpdAddBox(ms.body, 0.0, 0.62, 0.0, 1.34, 0.68, 0.72)
	// Upper chamfered roof cap.
	mgnpdAddBox(ms.body, 0.0, 0.985, 0.0, 1.28, 0.06, 0.66)
	// Side access service doors (front +Z and rear -Z).
	for _, zs := range []float64{-1.0, 1.0} {
		for _, xd := range []float64{-0.34, 0.08} {
			mgnpdAddBox(ms.body, xd, 0.61, zs*0.365, 0.36, 0.50, 0.018)
			// Recessed shadow trim around door.
			mgnpdAddBox(ms.darkMetal, xd, 0.61, zs*0.360, 0.38, 0.52, 0.012)
			// Vertical door hinges.
			for _, yh := range []float64{0.46, 0.76} {
				mgnpdAddCylinderY(ms.chrome, xd-0.175, yh-0.025, zs*0.376, 0.010, 0.05, 8)
			}
			// T-handle slam latch.
			mgnpdAddBox(ms.darkMetal, xd+0.13, 0.60, zs*0.378, 0.055, 0.065, 0.016)
			mgnpdAddBox(ms.chrome, xd+0.13, 0.60, zs*0.388, 0.040, 0.012, 0.014)
		}
		// Side intake louver vent panel near alternator end.
		mgnpdAddLouverGrilleZ(ms, 0.46, 0.63, zs*0.362, 0.26, 0.38, 8, zs)
	}

	// 5. Large front/right louvered radiator grille (+X end).
	mgnpdAddLouverGrilleX(ms, 0.672, 0.62, 0.0, 0.52, 0.54, 11, 1.0)
	// Protective horizontal bumper bars across radiator face.
	for _, yb := range []float64{0.44, 0.62, 0.80} {
		mgnpdAddCylinderZ(ms.frame, 0.72, yb, -0.32, 0.014, 0.64, 10)
	}

	// 6. Tubular perimeter roll-cage & overhead crane lifting bail.
	tubeR := 0.022
	for _, xs := range []float64{-0.73, 0.73} {
		for _, zs := range []float64{-0.41, 0.41} {
			// Corner upright posts.
			mgnpdAddCylinderY(ms.frame, xs, 0.09, zs, tubeR, 0.94, 12)
			// Corner rubber bumper sleeves.
			mgnpdAddCylinderY(ms.rubber, xs, 0.20, zs, tubeR*1.28, 0.14, 12)
			mgnpdAddCylinderY(ms.rubber, xs, 0.84, zs, tubeR*1.28, 0.12, 12)
		}
		// End top cross-bar.
		mgnpdAddCylinderZ(ms.frame, xs, 1.03, -0.41, tubeR, 0.82, 12)
	}
	// Longitudinal top & mid side guard rails.
	for _, zs := range []float64{-0.41, 0.41} {
		mgnpdAddCylinderX(ms.frame, -0.73, 1.03, zs, tubeR, 1.46, 12)
		mgnpdAddCylinderX(ms.frame, -0.73, 0.30, zs, tubeR*0.85, 1.46, 10)
	}
	// Central crane lifting frame and eye ring on roof.
	mgnpdAddBox(ms.frame, 0.0, 1.03, 0.0, 0.12, 0.05, 0.82)
	mgnpdAddTorus(ms.chrome, 0.0, 1.09, 0.0, 0.048, 0.014, 16, 10, [3]float64{1, 0, 0})

	// 7. Roof exhaust muffler drum, heat shield & vertical stack with rain cap.
	mgnpdAddCylinderX(ms.chrome, -0.26, 1.08, -0.14, 0.078, 0.56, 16)
	// Muffler saddle brackets.
	for _, xb := range []float64{-0.16, 0.20} {
		mgnpdAddBox(ms.darkMetal, xb, 1.02, -0.14, 0.035, 0.07, 0.16)
	}
	// Perforated heat-shield rings around muffler.
	for _, xr := range []float64{-0.10, 0.02, 0.14} {
		mgnpdAddTorus(ms.darkMetal, xr, 1.08, -0.14, 0.088, 0.008, 16, 8, [3]float64{1, 0, 0})
	}
	// Vertical exhaust tailpipe stack with elbow and angled rain-cap flapper.
	mgnpdAddTube(ms.chrome, [][3]float64{
		{0.30, 1.08, -0.14},
		{0.38, 1.11, -0.14},
		{0.41, 1.18, -0.14},
		{0.41, 1.32, -0.14},
	}, 0.032, 12)
	// Rain-cap hinged disc on stack top.
	capTilt := rng.rangeF(0.18, 0.35)
	mgnpdAddOrientedBox(ms.darkMetal, 0.41, 1.345, -0.14,
		[3]float64{math.Cos(capTilt), math.Sin(capTilt), 0},
		[3]float64{-math.Sin(capTilt), math.Cos(capTilt), 0},
		[3]float64{0, 0, 1},
		0.085, 0.010, 0.085)

	// 8. Operator control panel on -X end with gauges, breakers, outlets, and LEDs.
	mgnpdAddControlPanelX(ms, -0.675, 0.64, 0.0, 0.54, 0.46, -1.0, rng)
}

// ---------------------------------------------------------------------------
// Style 2: Sci-Fi Fusion Core Power Pod
// ---------------------------------------------------------------------------

func mgnpdBuildFusion(ms *mgnpdMatSet, rng *mgnpdRNG) {
	// 1. Armored hexagonal/chamfered base skid deck & 4 hydraulic stabilizer feet.
	mgnpdAddFrustumY(ms.frame, 0.0, 0.035, 0.0, 0.66, 0.62, 0.11, 8, math.Pi/8)
	mgnpdAddFrustumY(ms.body, 0.0, 0.145, 0.0, 0.58, 0.54, 0.08, 8, math.Pi/8)
	// Dual under-skid rails.
	for _, zs := range []float64{-0.36, 0.36} {
		mgnpdAddBox(ms.darkMetal, 0.0, 0.035, zs, 1.24, 0.05, 0.08)
		mgnpdAddBox(ms.rubber, 0.0, 0.008, zs, 1.18, 0.016, 0.07)
	}
	// 4 angled outrigger hydraulic feet.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		mgnpdAddTube(ms.frame, [][3]float64{
			{ca * 0.48, 0.16, sa * 0.48},
			{ca * 0.64, 0.10, sa * 0.64},
			{ca * 0.68, 0.035, sa * 0.68},
		}, 0.034, 10)
		mgnpdAddCylinderY(ms.rubber, ca*0.68, 0.0, sa*0.68, 0.068, 0.024, 12)
		mgnpdAddCylinderY(ms.chrome, ca*0.68, 0.024, sa*0.68, 0.052, 0.018, 12)
	}

	// 2. Central glowing plasma fusion core column & 4 magnetic containment coils.
	mgnpdAddCylinderY(ms.emissive, 0.0, 0.24, 0.0, 0.145, 0.72, mgnpdCylSegs)
	// Upper and lower magnetic pinch caps.
	mgnpdAddFrustumY(ms.darkMetal, 0.0, 0.22, 0.0, 0.28, 0.20, 0.09, 16, 0)
	mgnpdAddFrustumY(ms.darkMetal, 0.0, 0.90, 0.0, 0.20, 0.28, 0.09, 16, 0)
	// 4 stacked glowing toroidal containment coils with dark-metal stator collars.
	for i := 0; i < 4; i++ {
		yc := 0.34 + float64(i)*0.165
		mgnpdAddTorus(ms.emissive, 0.0, yc, 0.0, 0.235, 0.026, mgnpdRingSegs, 10, [3]float64{0, 1, 0})
		mgnpdAddTorus(ms.chrome, 0.0, yc+0.038, 0.0, 0.255, 0.012, mgnpdRingSegs, 8, [3]float64{0, 1, 0})
		mgnpdAddTorus(ms.darkMetal, 0.0, yc-0.038, 0.0, 0.255, 0.012, mgnpdRingSegs, 8, [3]float64{0, 1, 0})
	}
	// 4 vertical busbar conduits around the plasma chamber.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		mgnpdAddCylinderY(ms.chrome, ca*0.28, 0.22, sa*0.28, 0.018, 0.76, 10)
	}

	// 3. Upper armored docking crown & status beacon ring.
	mgnpdAddFrustumY(ms.body, 0.0, 0.98, 0.0, 0.46, 0.38, 0.12, 8, math.Pi/8)
	mgnpdAddCylinderY(ms.darkMetal, 0.0, 1.10, 0.0, 0.26, 0.06, 16)
	mgnpdAddTorus(ms.chrome, 0.0, 1.16, 0.0, 0.14, 0.020, 18, 10, [3]float64{0, 1, 0})
	// 4 glowing top telemetry beacons.
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi / 2.0
		mgnpdAddCylinderY(ms.emissive, math.Cos(ang)*0.34, 1.09, math.Sin(ang)*0.34, 0.022, 0.045, 10)
	}

	// 4. Exoskeleton curved roll-cage ribs arching over the pod.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		ribPts := mgnpdSampleBezier(
			[3]float64{ca * 0.56, 0.16, sa * 0.56},
			[3]float64{ca * 0.64, 0.48, sa * 0.64},
			[3]float64{ca * 0.58, 0.88, sa * 0.58},
			[3]float64{ca * 0.36, 1.08, sa * 0.36},
			10,
		)
		mgnpdAddTube(ms.frame, ribPts, 0.032, 10)
		// Armored shoulder bumper block.
		mgnpdAddBox(ms.body, ca*0.56, 0.62, sa*0.56, 0.11, 0.18, 0.11)
	}
	// Mid-height horizontal exoskeleton crash ring.
	mgnpdAddTorus(ms.frame, 0.0, 0.60, 0.0, 0.57, 0.020, 24, 8, [3]float64{0, 1, 0})

	// 5. Twin side louvered thermal radiator bays (+X and -X flanks).
	for _, xs := range []float64{-1.0, 1.0} {
		// Armored radiator pod housing.
		mgnpdAddBox(ms.body, xs*0.44, 0.58, 0.0, 0.22, 0.52, 0.40)
		mgnpdAddLouverGrilleX(ms, xs*0.552, 0.58, 0.0, 0.32, 0.42, 9, xs)
	}

	// 6. Pressurized external coolant canisters (-Z rear flank) with manifold tubes.
	for _, xc := range []float64{-0.18, 0.18} {
		mgnpdAddCylinderY(ms.tank, xc, 0.30, -0.46, 0.095, 0.46, 16)
		mgnpdAddSphere(ms.tank, xc, 0.30, -0.46, 0.095, 8, 14)
		mgnpdAddSphere(ms.tank, xc, 0.76, -0.46, 0.095, 8, 14)
		// Retention strap bands.
		for _, ys := range []float64{0.40, 0.66} {
			mgnpdAddTorus(ms.chrome, xc, ys, -0.46, 0.099, 0.010, 16, 8, [3]float64{0, 1, 0})
		}
		// Top pressure valve & curved manifold tube into core.
		mgnpdAddCylinderY(ms.chrome, xc, 0.85, -0.46, 0.022, 0.05, 10)
		mgnpdAddTube(ms.chrome, [][3]float64{
			{xc, 0.88, -0.46},
			{xc, 0.94, -0.38},
			{xc * 0.65, 0.92, -0.22},
		}, 0.016, 10)
	}

	// 7. Front diagnostic control console (+Z face) with gauges, breakers, outlets, LEDs.
	mgnpdAddBox(ms.body, 0.0, 0.56, 0.44, 0.48, 0.44, 0.16)
	mgnpdAddControlPanelZ(ms, 0.0, 0.56, 0.522, 0.42, 0.38, 1.0, rng)
}

// ---------------------------------------------------------------------------
// Style 3: Industrial Portable Construction Generator
// ---------------------------------------------------------------------------

func mgnpdBuildPortable(ms *mgnpdMatSet, rng *mgnpdRNG) {
	// 1. Open tubular welded steel roll-cage frame.
	rTube := 0.022
	xMin, xMax := -0.46, 0.46
	zMin, zMax := -0.32, 0.32
	yBot, yTop := 0.18, 0.74

	// Bottom and top perimeter rails.
	for _, yr := range []float64{yBot, yTop} {
		mgnpdAddCylinderX(ms.frame, xMin, yr, zMin, rTube, xMax-xMin, 12)
		mgnpdAddCylinderX(ms.frame, xMin, yr, zMax, rTube, xMax-xMin, 12)
		mgnpdAddCylinderZ(ms.frame, xMin, yr, zMin, rTube, zMax-zMin, 12)
		mgnpdAddCylinderZ(ms.frame, xMax, yr, zMin, rTube, zMax-zMin, 12)
	}
	// 4 vertical corner posts with corner knuckle spheres.
	for _, xp := range []float64{xMin, xMax} {
		for _, zp := range []float64{zMin, zMax} {
			mgnpdAddCylinderY(ms.frame, xp, yBot, zp, rTube, yTop-yBot, 12)
			mgnpdAddSphere(ms.frame, xp, yBot, zp, rTube*1.12, 6, 10)
			mgnpdAddSphere(ms.frame, xp, yTop, zp, rTube*1.12, 6, 10)
		}
	}
	// Engine cradle cross-bars on bottom frame.
	for _, xc := range []float64{-0.20, 0.16} {
		mgnpdAddBox(ms.frame, xc, yBot-0.005, 0.0, 0.055, 0.028, zMax-zMin)
	}

	// 2. Heavy-duty rear transport wheels (+X end) and front rubber-footed support legs (-X end).
	wheelX := 0.34
	wheelY := 0.13
	mgnpdAddCylinderZ(ms.chrome, wheelX, wheelY, -0.42, 0.015, 0.84, 10)
	for _, zs := range []float64{-0.39, 0.39} {
		// Rubber tire.
		mgnpdAddTorus(ms.rubber, wheelX, wheelY, zs, 0.095, 0.036, 20, 12, [3]float64{0, 0, 1})
		// Wheel hub disc & center axle cap.
		mgnpdAddCylinderZ(ms.darkMetal, wheelX, wheelY, zs-0.022, 0.072, 0.044, 14)
		mgnpdAddCylinderZ(ms.chrome, wheelX, wheelY, zs-0.028, 0.026, 0.056, 12)
	}
	// Front support legs resting on rubber vibration feet at y = 0.
	for _, zs := range []float64{-0.26, 0.26} {
		mgnpdAddCylinderY(ms.frame, -0.36, 0.03, zs, 0.018, yBot-0.03, 10)
		mgnpdAddCylinderY(ms.rubber, -0.36, 0.0, zs, 0.034, 0.038, 12)
	}
	// Front fold-out tubular push handle with rubber grips (-X end).
	handleLift := rng.rangeF(-0.02, 0.02)
	for _, zs := range []float64{-0.24, 0.24} {
		mgnpdAddTube(ms.frame, [][3]float64{
			{xMin, yTop - 0.04, zs},
			{xMin - 0.14, yTop - 0.02 + handleLift, zs},
			{xMin - 0.22, yTop + 0.04 + handleLift, zs},
		}, 0.016, 10)
		// Rubber grip sleeve.
		mgnpdAddCylinderX(ms.rubber, xMin-0.24, yTop+0.04+handleLift, zs, 0.022, 0.09, 10)
	}
	mgnpdAddCylinderZ(ms.frame, xMin-0.21, yTop+0.04+handleLift, -0.24, 0.016, 0.48, 10)

	// 3. Exposed OHV engine block, finned cylinder head, recoil starter & alternator barrel.
	// Rubber isolator mounts.
	for _, xm := range []float64{-0.20, 0.16} {
		for _, zm := range []float64{-0.16, 0.16} {
			mgnpdAddCylinderY(ms.rubber, xm, yBot+0.008, zm, 0.024, 0.028, 10)
		}
	}
	// Crankcase engine block.
	mgnpdAddBox(ms.darkMetal, -0.14, 0.34, 0.0, 0.26, 0.24, 0.26)
	// Angled finned cylinder & valve cover.
	for i := 0; i < 6; i++ {
		yf := 0.42 + float64(i)*0.024
		mgnpdAddBox(ms.chrome, -0.12, yf, 0.04, 0.16, 0.012, 0.16)
	}
	mgnpdAddBox(ms.chrome, -0.12, 0.565, 0.04, 0.13, 0.04, 0.13)
	// Recoil pull-start housing (+Z side) with T-handle grip.
	mgnpdAddCylinderZ(ms.body, -0.16, 0.35, 0.13, 0.105, 0.055, 16)
	mgnpdAddCylinderZ(ms.darkMetal, -0.16, 0.35, 0.185, 0.072, 0.014, 14)
	mgnpdAddBox(ms.rubber, -0.24, 0.44, 0.19, 0.075, 0.022, 0.022)
	// Air filter box (-Z side).
	mgnpdAddBox(ms.darkMetal, -0.16, 0.46, -0.17, 0.15, 0.12, 0.09)
	// Ribbed cylindrical alternator barrel coupled to engine (+X side).
	mgnpdAddCylinderX(ms.body, -0.02, 0.36, 0.0, 0.135, 0.34, 18)
	// Alternator cooling ribs.
	for i := 0; i < 6; i++ {
		xr := 0.02 + float64(i)*0.052
		mgnpdAddTorus(ms.darkMetal, xr, 0.36, 0.0, 0.140, 0.008, 18, 8, [3]float64{1, 0, 0})
	}
	// Louvered alternator endbell cooling grille (+X end).
	mgnpdAddCylinderX(ms.darkMetal, 0.32, 0.36, 0.0, 0.128, 0.05, 18)
	mgnpdAddLouverGrilleX(ms, 0.372, 0.36, 0.0, 0.18, 0.18, 6, 1.0)

	// 4. Exhaust muffler box with perforated heat shield & angled spark-arrestor pipe.
	mgnpdAddBox(ms.darkMetal, 0.06, 0.50, -0.20, 0.22, 0.13, 0.12)
	mgnpdAddBox(ms.chrome, 0.06, 0.50, -0.265, 0.23, 0.14, 0.012)
	// Louvered heat shield slots on muffler rear.
	for i := 0; i < 4; i++ {
		ys := 0.455 + float64(i)*0.030
		mgnpdAddBox(ms.darkMetal, 0.06, ys, -0.273, 0.18, 0.012, 0.008)
	}
	// Exhaust tailpipe curving out rear.
	mgnpdAddTube(ms.chrome, [][3]float64{
		{0.15, 0.50, -0.22},
		{0.22, 0.52, -0.26},
		{0.26, 0.49, -0.31},
	}, 0.018, 10)

	// 5. Top-mounted contoured steel fuel tank straddling the upper roll-cage rails.
	mgnpdAddBox(ms.tank, 0.02, 0.72, 0.0, 0.64, 0.14, 0.50)
	mgnpdAddBox(ms.tank, 0.02, 0.80, 0.0, 0.56, 0.04, 0.42)
	// Chrome fuel filler cap & circular fuel-level gauge on tank top.
	mgnpdAddCylinderY(ms.chrome, -0.14, 0.82, 0.10, 0.042, 0.032, 14)
	mgnpdAddCylinderY(ms.gauge, 0.10, 0.82, 0.10, 0.026, 0.014, 12)
	mgnpdAddTorus(ms.chrome, 0.10, 0.828, 0.10, 0.028, 0.005, 14, 6, [3]float64{0, 1, 0})

	// 6. Front control panel mounted across -X uprights with gauges, breakers, outlets, LEDs.
	mgnpdAddBox(ms.body, -0.43, 0.46, 0.0, 0.06, 0.34, 0.54)
	mgnpdAddControlPanelX(ms, -0.462, 0.46, 0.0, 0.48, 0.30, -1.0, rng)
}

// ---------------------------------------------------------------------------
// Shared generator sub-assemblies (louvers & control panels)
// ---------------------------------------------------------------------------

// mgnpdAddLouverGrilleX places a louvered radiator grille facing along dirX (+1 or -1).
func mgnpdAddLouverGrilleX(ms *mgnpdMatSet, cx, cy, cz, spanZ, spanY float64, slats int, dirX float64) {
	// Recessed dark radiator core backing.
	mgnpdAddBox(ms.darkMetal, cx-dirX*0.012, cy, cz, 0.018, spanY, spanZ)
	// Perimeter bolted bezel frame.
	bar := 0.022
	mgnpdAddBox(ms.frame, cx+dirX*0.008, cy+spanY*0.5, cz, 0.024, bar, spanZ+bar)
	mgnpdAddBox(ms.frame, cx+dirX*0.008, cy-spanY*0.5, cz, 0.024, bar, spanZ+bar)
	mgnpdAddBox(ms.frame, cx+dirX*0.008, cy, cz+spanZ*0.5, 0.024, spanY+bar, bar)
	mgnpdAddBox(ms.frame, cx+dirX*0.008, cy, cz-spanZ*0.5, 0.024, spanY+bar, bar)

	// Angled horizontal louver slats.
	if slats < 2 {
		slats = 2
	}
	step := (spanY - bar*1.5) / float64(slats)
	tilt := 0.55 * dirX
	ax := [3]float64{math.Cos(tilt), -math.Sin(tilt), 0}
	ay := [3]float64{math.Sin(tilt), math.Cos(tilt), 0}
	az := [3]float64{0, 0, 1}
	for i := 0; i < slats; i++ {
		ys := (cy - (spanY-bar*1.5)*0.5) + (float64(i)+0.5)*step
		mgnpdAddOrientedBox(ms.body, cx+dirX*0.010, ys, cz, ax, ay, az, 0.032, 0.009, spanZ-bar)
	}
}

// mgnpdAddLouverGrilleZ places a louvered side vent grille facing along dirZ (+1 or -1).
func mgnpdAddLouverGrilleZ(ms *mgnpdMatSet, cx, cy, cz, spanX, spanY float64, slats int, dirZ float64) {
	mgnpdAddBox(ms.darkMetal, cx, cy, cz-dirZ*0.010, spanX, spanY, 0.016)
	bar := 0.018
	mgnpdAddBox(ms.frame, cx, cy+spanY*0.5, cz+dirZ*0.006, spanX+bar, bar, 0.020)
	mgnpdAddBox(ms.frame, cx, cy-spanY*0.5, cz+dirZ*0.006, spanX+bar, bar, 0.020)
	mgnpdAddBox(ms.frame, cx+spanX*0.5, cy, cz+dirZ*0.006, bar, spanY+bar, 0.020)
	mgnpdAddBox(ms.frame, cx-spanX*0.5, cy, cz+dirZ*0.006, bar, spanY+bar, 0.020)

	if slats < 2 {
		slats = 2
	}
	step := (spanY - bar*1.5) / float64(slats)
	tilt := 0.55 * dirZ
	ax := [3]float64{1, 0, 0}
	ay := [3]float64{0, math.Cos(tilt), -math.Sin(tilt)}
	az := [3]float64{0, math.Sin(tilt), math.Cos(tilt)}
	for i := 0; i < slats; i++ {
		ys := (cy - (spanY-bar*1.5)*0.5) + (float64(i)+0.5)*step
		mgnpdAddOrientedBox(ms.body, cx, ys, cz+dirZ*0.008, ax, ay, az, spanX-bar, 0.008, 0.026)
	}
}

// mgnpdAddControlPanelX adds a control panel facing along dirX (-1 or +1) with gauges,
// breaker switches, power outlets, emergency stop button, and status LEDs.
func mgnpdAddControlPanelX(ms *mgnpdMatSet, cx, cy, cz, spanZ, spanY, dirX float64, rng *mgnpdRNG) {
	// Main control panel plate & rain hood visor.
	mgnpdAddBox(ms.panel, cx+dirX*0.008, cy, cz, 0.020, spanY, spanZ)
	mgnpdAddBox(ms.frame, cx+dirX*0.032, cy+spanY*0.49, cz, 0.055, 0.016, spanZ+0.02)

	// Top row: 2-3 analog circular dial gauges with chrome bezels & seed-varied needles.
	gaugeY := cy + spanY*0.24
	for i := -1; i <= 1; i++ {
		gz := cz + float64(i)*spanZ*0.28
		mgnpdAddCylinderX(ms.gauge, cx+dirX*0.016, gaugeY, gz, 0.036, dirX*0.010, 14)
		mgnpdAddTorus(ms.chrome, cx+dirX*0.024, gaugeY, gz, 0.038, 0.006, 16, 6, [3]float64{1, 0, 0})
		needleAng := rng.rangeF(-1.1, 1.1)
		ay := [3]float64{0, math.Cos(needleAng), math.Sin(needleAng)}
		az := [3]float64{0, -math.Sin(needleAng), math.Cos(needleAng)}
		mgnpdAddOrientedBox(ms.darkMetal, cx+dirX*0.028, gaugeY+math.Cos(needleAng)*0.010, gz+math.Sin(needleAng)*0.010,
			[3]float64{1, 0, 0}, ay, az, 0.006, 0.024, 0.005)
	}

	// Middle row: backlit telemetry display + 4 circuit breaker toggle switches + status LEDs.
	midY := cy + spanY*0.01
	mgnpdAddBox(ms.emissive, cx+dirX*0.020, midY, cz-spanZ*0.25, 0.010, 0.052, 0.11)
	mgnpdAddBox(ms.darkMetal, cx+dirX*0.017, midY, cz-spanZ*0.25, 0.008, 0.066, 0.125)

	for i := 0; i < 4; i++ {
		bz := cz + spanZ*0.02 + float64(i)*spanZ*0.095
		mgnpdAddBox(ms.darkMetal, cx+dirX*0.020, midY, bz, 0.016, 0.044, 0.028)
		swTilt := 0.35
		if rng.float01() < 0.5 {
			swTilt = -0.35
		}
		mgnpdAddOrientedBox(ms.chrome, cx+dirX*0.032, midY+swTilt*0.012, bz,
			[3]float64{math.Cos(swTilt), math.Sin(swTilt), 0},
			[3]float64{-math.Sin(swTilt), math.Cos(swTilt), 0},
			[3]float64{0, 0, 1},
			0.022, 0.012, 0.010)
	}

	// Status LEDs beside display.
	for i := 0; i < 2; i++ {
		lz := cz - spanZ*0.38
		ly := midY + (float64(i)-0.5)*0.034
		mgnpdAddSphere(ms.emissive, cx+dirX*0.024, ly, lz, 0.010, 6, 10)
	}

	// Bottom row: 3 heavy-duty power outlets with rubber boots + emergency stop mushroom button.
	botY := cy - spanY*0.26
	for i := 0; i < 3; i++ {
		oz := cz - spanZ*0.28 + float64(i)*spanZ*0.20
		mgnpdAddBox(ms.darkMetal, cx+dirX*0.022, botY, oz, 0.022, 0.068, 0.068)
		mgnpdAddCylinderX(ms.rubber, cx+dirX*0.026, botY, oz, 0.024, dirX*0.018, 12)
		mgnpdAddTorus(ms.chrome, cx+dirX*0.040, botY, oz, 0.024, 0.005, 12, 6, [3]float64{1, 0, 0})
	}
	// Emergency stop button on right.
	ez := cz + spanZ*0.32
	mgnpdAddBox(ms.gauge, cx+dirX*0.020, botY, ez, 0.018, 0.062, 0.062)
	mgnpdAddCylinderX(ms.tank, cx+dirX*0.032, botY, ez, 0.022, dirX*0.022, 12)
}

// mgnpdAddControlPanelZ adds a control panel facing along dirZ (+1 or -1).
func mgnpdAddControlPanelZ(ms *mgnpdMatSet, cx, cy, cz, spanX, spanY, dirZ float64, rng *mgnpdRNG) {
	mgnpdAddBox(ms.panel, cx, cy, cz+dirZ*0.008, spanX, spanY, 0.020)
	mgnpdAddBox(ms.frame, cx, cy+spanY*0.49, cz+dirZ*0.030, spanX+0.02, 0.016, 0.050)

	// Top backlit telemetry readout & flanking dial gauges.
	topY := cy + spanY*0.24
	mgnpdAddBox(ms.emissive, cx, topY, cz+dirZ*0.020, spanX*0.40, 0.068, 0.010)
	mgnpdAddBox(ms.darkMetal, cx, topY, cz+dirZ*0.016, spanX*0.44, 0.082, 0.008)
	for _, sx := range []float64{-1.0, 1.0} {
		gx := cx + sx*spanX*0.34
		mgnpdAddCylinderZ(ms.gauge, gx, topY, cz+dirZ*0.016, 0.034, dirZ*0.010, 14)
		mgnpdAddTorus(ms.chrome, gx, topY, cz+dirZ*0.024, 0.036, 0.005, 14, 6, [3]float64{0, 0, 1})
	}

	// Middle breaker switches.
	midY := cy
	for i := 0; i < 4; i++ {
		bx := cx - spanX*0.30 + float64(i)*spanX*0.20
		mgnpdAddBox(ms.darkMetal, bx, midY, cz+dirZ*0.020, 0.030, 0.044, 0.016)
		swTilt := 0.35
		if rng.float01() < 0.5 {
			swTilt = -0.35
		}
		mgnpdAddOrientedBox(ms.chrome, bx, midY+swTilt*0.012, cz+dirZ*0.032,
			[3]float64{1, 0, 0},
			[3]float64{0, math.Cos(swTilt), math.Sin(swTilt)},
			[3]float64{0, -math.Sin(swTilt), math.Cos(swTilt)},
			0.012, 0.012, 0.022)
	}

	// Bottom high-voltage inductive sockets + status LEDs.
	botY := cy - spanY*0.26
	for i := -1; i <= 1; i++ {
		ox := cx + float64(i)*spanX*0.26
		mgnpdAddBox(ms.darkMetal, ox, botY, cz+dirZ*0.020, 0.066, 0.066, 0.020)
		mgnpdAddCylinderZ(ms.rubber, ox, botY, cz+dirZ*0.024, 0.022, dirZ*0.018, 12)
		mgnpdAddTorus(ms.emissive, ox, botY, cz+dirZ*0.038, 0.024, 0.005, 12, 6, [3]float64{0, 0, 1})
	}
}

// ---------------------------------------------------------------------------
// Scaling & grounding normalization
// ---------------------------------------------------------------------------

func mgnpdFitAndGroundAll(ms *mgnpdMatSet, targetW, targetD, targetH float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	for _, sub := range ms.all() {
		for _, p := range sub.positions {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if z < minZ {
				minZ = z
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			if z > maxZ {
				maxZ = z
			}
		}
	}
	if math.IsInf(minX, 1) {
		return
	}
	curW := maxX - minX
	curH := maxY - minY
	curD := maxZ - minZ
	if curW < 1e-6 || curH < 1e-6 || curD < 1e-6 {
		return
	}
	cx := (minX + maxX) * 0.5
	cz := (minZ + maxZ) * 0.5
	sx := targetW / curW
	sy := targetH / curH
	sz := targetD / curD

	for _, sub := range ms.all() {
		for i := range sub.positions {
			p := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(p.X) - cx) * sx),
				Y: float32((float64(p.Y) - minY) * sy),
				Z: float32((float64(p.Z) - cz) * sz),
			}
			n := sub.normals[i]
			nx, ny, nz := mgnpdNormalize3(float64(n.X)/sx, float64(n.Y)/sy, float64(n.Z)/sz)
			sub.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}
}

// ---------------------------------------------------------------------------
// Low-level procedural mesh primitives
// ---------------------------------------------------------------------------

func mgnpdAddBox(sub *mgnpdSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mgnpdAddOrientedBox(sub, cx, cy, cz,
		[3]float64{1, 0, 0},
		[3]float64{0, 1, 0},
		[3]float64{0, 0, 1},
		sx, sy, sz)
}

func mgnpdAddOrientedBox(sub *mgnpdSubmesh, cx, cy, cz float64, ax, ay, az [3]float64, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(lx, ly, lz float64) [3]float64 {
		return [3]float64{
			cx + ax[0]*lx + ay[0]*ly + az[0]*lz,
			cy + ax[1]*lx + ay[1]*ly + az[1]*lz,
			cz + ax[2]*lx + ay[2]*ly + az[2]*lz,
		}
	}
	addFace := func(p0, p1, p2, p3, n [3]float64) {
		i0 := sub.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
		i1 := sub.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], 1, 0)
		i2 := sub.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], 1, 1)
		i3 := sub.addVertex(p3[0], p3[1], p3[2], n[0], n[1], n[2], 0, 1)
		sub.addQuad(i0, i1, i2, i3)
	}
	neg := func(v [3]float64) [3]float64 { return [3]float64{-v[0], -v[1], -v[2]} }

	addFace(pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), pt(hx, -hy, hz), ax)
	addFace(pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), pt(-hx, -hy, -hz), neg(ax))
	addFace(pt(-hx, hy, -hz), pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), ay)
	addFace(pt(-hx, -hy, hz), pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), neg(ay))
	addFace(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), az)
	addFace(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), neg(az))
}

func mgnpdAddFrustumY(sub *mgnpdSubmesh, cx, y0, cz, rBot, rTop, height float64, segs int, phase float64) {
	if segs < 3 || height <= 0 || (rBot <= 0 && rTop <= 0) {
		return
	}
	y1 := y0 + height
	slopeY := (rBot - rTop) / height
	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := phase + u*2*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := mgnpdNormalize3(ca, slopeY, sa)
		sub.addVertex(cx+ca*rBot, y0, cz+sa*rBot, nx, ny, nz, u, 0)
		sub.addVertex(cx+ca*rTop, y1, cz+sa*rTop, nx, ny, nz, u, 1)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 3
		d := a + 2
		sub.addQuad(a, b, c, d)
	}
	if rBot > 0 {
		center := sub.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ringStart := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := phase + u*2*math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			sub.addVertex(cx+ca*rBot, y0, cz+sa*rBot, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(center, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
	if rTop > 0 {
		center := sub.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ringStart := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := phase + u*2*math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			sub.addVertex(cx+ca*rTop, y1, cz+sa*rTop, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(center, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
}

func mgnpdAddCylinderY(sub *mgnpdSubmesh, cx, y0, cz, radius, height float64, segs int) {
	if height < 0 {
		y0 += height
		height = -height
	}
	mgnpdAddFrustumY(sub, cx, y0, cz, radius, radius, height, segs, 0)
}

func mgnpdAddCylinderX(sub *mgnpdSubmesh, x0, cy, cz, radius, length float64, segs int) {
	if segs < 3 || radius <= 0 || length == 0 {
		return
	}
	if length < 0 {
		x0 += length
		length = -length
	}
	x1 := x0 + length
	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		sub.addVertex(x0, cy+ca*radius, cz+sa*radius, 0, ca, sa, u, 0)
		sub.addVertex(x1, cy+ca*radius, cz+sa*radius, 0, ca, sa, u, 1)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 3
		d := a + 2
		sub.addQuad(a, d, c, b)
	}
	// End caps.
	c0 := sub.addVertex(x0, cy, cz, -1, 0, 0, 0.5, 0.5)
	r0 := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		sub.addVertex(x0, cy+ca*radius, cz+sa*radius, -1, 0, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		sub.addTri(c0, r0+uint32(i+1), r0+uint32(i))
	}
	c1 := sub.addVertex(x1, cy, cz, 1, 0, 0, 0.5, 0.5)
	r1 := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		sub.addVertex(x1, cy+ca*radius, cz+sa*radius, 1, 0, 0, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		sub.addTri(c1, r1+uint32(i), r1+uint32(i+1))
	}
}

func mgnpdAddCylinderZ(sub *mgnpdSubmesh, cx, cy, z0, radius, length float64, segs int) {
	if segs < 3 || radius <= 0 || length == 0 {
		return
	}
	if length < 0 {
		z0 += length
		length = -length
	}
	z1 := z0 + length
	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		sub.addVertex(cx+ca*radius, cy+sa*radius, z0, ca, sa, 0, u, 0)
		sub.addVertex(cx+ca*radius, cy+sa*radius, z1, ca, sa, 0, u, 1)
	}
	for i := 0; i < segs; i++ {
		a := base + uint32(i*2)
		b := a + 1
		c := a + 3
		d := a + 2
		sub.addQuad(a, d, c, b)
	}
	c0 := sub.addVertex(cx, cy, z0, 0, 0, -1, 0.5, 0.5)
	r0 := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		sub.addVertex(cx+ca*radius, cy+sa*radius, z0, 0, 0, -1, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		sub.addTri(c0, r0+uint32(i+1), r0+uint32(i))
	}
	c1 := sub.addVertex(cx, cy, z1, 0, 0, 1, 0.5, 0.5)
	r1 := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		sub.addVertex(cx+ca*radius, cy+sa*radius, z1, 0, 0, 1, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		sub.addTri(c1, r1+uint32(i), r1+uint32(i+1))
	}
}

func mgnpdAddSphere(sub *mgnpdSubmesh, cx, cy, cz, radius float64, rings, sectors int) {
	if rings < 3 || sectors < 4 || radius <= 0 {
		return
	}
	base := uint32(len(sub.positions))
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= sectors; s++ {
			u := float64(s) / float64(sectors)
			theta := u * 2 * math.Pi
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			sub.addVertex(cx+radius*nx, cy+radius*ny, cz+radius*nz, nx, ny, nz, u, v)
		}
	}
	stride := uint32(sectors + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < sectors; s++ {
			a := base + uint32(r)*stride + uint32(s)
			b := a + stride
			c := b + 1
			d := a + 1
			sub.addTri(a, c, b)
			sub.addTri(a, d, c)
		}
	}
}

func mgnpdAddTorus(sub *mgnpdSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int, axis [3]float64) {
	if majorSegs < 6 || minorSegs < 4 || majorR <= 0 || minorR <= 0 {
		return
	}
	ax, ay, az := mgnpdNormalize3(axis[0], axis[1], axis[2])
	rx, ry, rz := 1.0, 0.0, 0.0
	if math.Abs(ax) > 0.9 {
		rx, ry, rz = 0.0, 1.0, 0.0
	}
	ux, uy, uz := mgnpdCross3(ax, ay, az, rx, ry, rz)
	ux, uy, uz = mgnpdNormalize3(ux, uy, uz)
	vx, vy, vz := mgnpdCross3(ax, ay, az, ux, uy, uz)
	vx, vy, vz = mgnpdNormalize3(vx, vy, vz)

	base := uint32(len(sub.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		radX := ct*ux + st*vx
		radY := ct*uy + st*vy
		radZ := ct*uz + st*vz
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			nx := cp*radX + sp*ax
			ny := cp*radY + sp*ay
			nz := cp*radZ + sp*az
			px := cx + (majorR+minorR*cp)*radX + minorR*sp*ax
			py := cy + (majorR+minorR*cp)*radY + minorR*sp*ay
			pz := cz + (majorR+minorR*cp)*radZ + minorR*sp*az
			sub.addVertex(px, py, pz, nx, ny, nz, u, v)
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			sub.addQuad(a, b, c, d)
		}
	}
}

func mgnpdAddTube(sub *mgnpdSubmesh, pts [][3]float64, radius float64, segs int) {
	if len(pts) < 2 || radius <= 0 || segs < 3 {
		return
	}
	n := len(pts)
	base := uint32(len(sub.positions))
	for i := 0; i < n; i++ {
		var tx, ty, tz float64
		switch {
		case i == 0:
			tx, ty, tz = pts[1][0]-pts[0][0], pts[1][1]-pts[0][1], pts[1][2]-pts[0][2]
		case i == n-1:
			tx, ty, tz = pts[n-1][0]-pts[n-2][0], pts[n-1][1]-pts[n-2][1], pts[n-1][2]-pts[n-2][2]
		default:
			tx, ty, tz = pts[i+1][0]-pts[i-1][0], pts[i+1][1]-pts[i-1][1], pts[i+1][2]-pts[i-1][2]
		}
		tx, ty, tz = mgnpdNormalize3(tx, ty, tz)

		rx, ry, rz := 1.0, 0.0, 0.0
		if math.Abs(tx) > 0.9 {
			rx, ry, rz = 0.0, 1.0, 0.0
		}
		bx, by, bz := mgnpdCross3(tx, ty, tz, rx, ry, rz)
		bx, by, bz = mgnpdNormalize3(bx, by, bz)
		nx, ny, nz := mgnpdCross3(bx, by, bz, tx, ty, tz)
		nx, ny, nz = mgnpdNormalize3(nx, ny, nz)

		v := float64(i) / float64(n-1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			vx := ca*nx + sa*bx
			vy := ca*ny + sa*by
			vz := ca*nz + sa*bz
			sub.addVertex(
				pts[i][0]+radius*vx, pts[i][1]+radius*vy, pts[i][2]+radius*vz,
				vx, vy, vz, u, v,
			)
		}
	}
	stride := uint32(segs + 1)
	for i := 0; i < n-1; i++ {
		for s := 0; s < segs; s++ {
			a := base + uint32(i)*stride + uint32(s)
			b := a + stride
			c := b + 1
			d := a + 1
			sub.addQuad(a, d, c, b)
		}
	}
}

func mgnpdSampleBezier(p0, p1, p2, p3 [3]float64, steps int) [][3]float64 {
	if steps < 2 {
		steps = 2
	}
	pts := make([][3]float64, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		u := 1.0 - t
		b0 := u * u * u
		b1 := 3 * u * u * t
		b2 := 3 * u * t * t
		b3 := t * t * t
		pts[i] = [3]float64{
			b0*p0[0] + b1*p1[0] + b2*p2[0] + b3*p3[0],
			b0*p0[1] + b1*p1[1] + b2*p2[1] + b3*p3[1],
			b0*p0[2] + b1*p1[2] + b2*p2[2] + b3*p3[2],
		}
	}
	return pts
}

func mgnpdNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mgnpdCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mgnpdRound4(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return r
}

func mgnpdCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mgnpdRound4(v[0]), mgnpdRound4(v[1]), mgnpdRound4(v[2])}
}
