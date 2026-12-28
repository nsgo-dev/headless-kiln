package mesho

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mcorrDefaultStyle   = "grand"
	mcorrDefaultWidth   = 1.2
	mcorrDefaultDepth   = 1.2
	mcorrDefaultHeight  = 1.45
	mcorrDefaultPlanets = 6
	mcorrMinPlanets     = 3
	mcorrMaxPlanets     = 8
	mcorrDefaultPhase   = 0.0
	mcorrDefaultSeed    = int64(1)
	mcorrRadialSegs     = 28
	mcorrRingSegs       = 40
)

// mcorrCommand builds the library-grand, library-armillary and floating-arcane styles of kiln gen mesh orrery, the models kiln gen mesh clockworkorrery made before it was merged into orrery.
var mcorrCommand = &clikit.Command{
	Name:   "meshorrery",
	Define: mcorrDefine,
}

type mcorrOptions struct {
	style   string
	width   float64
	depth   float64
	height  float64
	planets int
	phase   float64
	lit     bool
	seed    int64
}

type mcorrReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Planets     int        `json:"planets"`
	Phase       float64    `json:"phase"`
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

type mcorrResult struct {
	clikit.Result
	mcorrReport
}

func mcorrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		planets int
		phase   float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcorrDefaultStyle, "orrery `style`: grand, armillary, or arcane")
	fs.Float64Var(&width, "width", mcorrDefaultWidth, "overall orrery `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mcorrDefaultDepth, "overall orrery `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mcorrDefaultHeight, "overall orrery `height` in meters (> 0)")
	fs.IntVar(&planets, "planets", mcorrDefaultPlanets, "number of orbiting planetary `bodies` (3..8)")
	fs.Float64Var(&phase, "phase", mcorrDefaultPhase, "orbital phase `angle` in degrees")
	fs.BoolVar(&lit, "lit", true, "illuminate the central solar sphere and arcane accents")
	fs.Int64Var(&seed, "seed", mcorrDefaultSeed, "deterministic PRNG `seed` for orbital spacing and gear orientation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh orrery takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh orrery needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "grand", "armillary", "arcane":
		default:
			return clikit.Usagef("-style must be grand, armillary, or arcane, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if planets < mcorrMinPlanets || planets > mcorrMaxPlanets {
			return clikit.Usagef("-planets must be in [%d, %d], got %d", mcorrMinPlanets, mcorrMaxPlanets, planets)
		}
		if math.IsNaN(phase) || math.IsInf(phase, 0) {
			return clikit.Usagef("-phase must be finite, got %v", phase)
		}

		opts := mcorrOptions{
			style:   style,
			width:   width,
			depth:   depth,
			height:  height,
			planets: planets,
			phase:   phase,
			lit:     lit,
			seed:    seed,
		}

		rep, err := mcorrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcorrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshorrery"},
			mcorrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, planets=%d, phase=%.1f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Planets, doc.Phase, doc.Lit, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// ---------------------------------------------------------------------------
// Deterministic PRNG (splitmix64)
// ---------------------------------------------------------------------------

type mcorrRNG struct {
	state uint64
}

func mcorrNewRNG(seed int64) *mcorrRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mcorrRNG{state: s}
}

func (r *mcorrRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcorrRNG) float01() float64 {
	return float64(r.nextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *mcorrRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float01()*(hi-lo)
}

// ---------------------------------------------------------------------------
// Mesh accumulation & material buckets
// ---------------------------------------------------------------------------

type mcorrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcorrSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcorrNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcorrSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mcorrSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

type mcorrMatSet struct {
	pedestal   *mcorrSubmesh // turned mahogany/walnut pedestal or obsidian plinth
	brass      *mcorrSubmesh // burnished brass gears, arms, zodiac & meridian rings
	bronze     *mcorrSubmesh // aged bronze gear cogs, crank, claws, brackets
	dial       *mcorrSubmesh // ivory calendar dial plate or silver-slate rune ring
	sun        *mcorrSubmesh // central glowing solar sphere or arcane crystal core
	planetWarm *mcorrSubmesh // terracotta / ochre / gas-giant planetary orbs
	planetCool *mcorrSubmesh // lapis / cerulean / oceanic planetary orbs
	planetRing *mcorrSubmesh // Saturnian ring discs and pale moons
	accent     *mcorrSubmesh // blued-steel axles/pointers or glowing arcane runes
}

func mcorrNewMatSet() *mcorrMatSet {
	return &mcorrMatSet{
		pedestal:   &mcorrSubmesh{},
		brass:      &mcorrSubmesh{},
		bronze:     &mcorrSubmesh{},
		dial:       &mcorrSubmesh{},
		sun:        &mcorrSubmesh{},
		planetWarm: &mcorrSubmesh{},
		planetCool: &mcorrSubmesh{},
		planetRing: &mcorrSubmesh{},
		accent:     &mcorrSubmesh{},
	}
}

func (ms *mcorrMatSet) all() []*mcorrSubmesh {
	return []*mcorrSubmesh{
		ms.pedestal, ms.brass, ms.bronze, ms.dial, ms.sun,
		ms.planetWarm, ms.planetCool, ms.planetRing, ms.accent,
	}
}

// ---------------------------------------------------------------------------
// Scene assembly & GLB export
// ---------------------------------------------------------------------------

func mcorrBuildScene(opts mcorrOptions) (*scenemodel.Built, mcorrReport, error) {
	rng := mcorrNewRNG(opts.seed)
	ms := mcorrNewMatSet()

	switch opts.style {
	case "grand":
		mcorrBuildGrand(ms, opts, rng)
	case "armillary":
		mcorrBuildArmillary(ms, opts, rng)
	case "arcane":
		mcorrBuildArcane(ms, opts, rng)
	default:
		return nil, mcorrReport{}, fmt.Errorf("gen mesh orrery: unsupported style %q", opts.style)
	}

	mcorrFitAndGroundAll(ms, opts.width, opts.depth, opts.height)

	pedestalMat := scenemodel.Material{
		Name:      "orrery_mahogany_pedestal",
		BaseColor: math3d.Vec4{X: 0.28, Y: 0.14, Z: 0.08, W: 1.0},
		Roughness: 0.40,
		Metallic:  0.04,
	}
	dialMat := scenemodel.Material{
		Name:      "orrery_ivory_dial",
		BaseColor: math3d.Vec4{X: 0.91, Y: 0.86, Z: 0.75, W: 1.0},
		Roughness: 0.54,
		Metallic:  0.04,
	}
	sunMat := scenemodel.Material{
		Name:      "orrery_solar_core",
		BaseColor: math3d.Vec4{X: 0.96, Y: 0.74, Z: 0.24, W: 1.0},
		Roughness: 0.20,
		Metallic:  0.75,
	}
	accentMat := scenemodel.Material{
		Name:      "orrery_blued_steel",
		BaseColor: math3d.Vec4{X: 0.16, Y: 0.19, Z: 0.24, W: 1.0},
		Roughness: 0.32,
		Metallic:  0.86,
	}

	if opts.style == "arcane" {
		pedestalMat = scenemodel.Material{
			Name:      "orrery_obsidian_plinth",
			BaseColor: math3d.Vec4{X: 0.08, Y: 0.09, Z: 0.12, W: 1.0},
			Roughness: 0.18,
			Metallic:  0.14,
		}
		dialMat = scenemodel.Material{
			Name:      "orrery_silver_slate_ring",
			BaseColor: math3d.Vec4{X: 0.30, Y: 0.34, Z: 0.42, W: 1.0},
			Roughness: 0.36,
			Metallic:  0.64,
		}
		sunMat = scenemodel.Material{
			Name:      "orrery_arcane_crystal_sun",
			BaseColor: math3d.Vec4{X: 0.42, Y: 0.88, Z: 0.98, W: 1.0},
			Roughness: 0.12,
			Metallic:  0.10,
		}
		accentMat = scenemodel.Material{
			Name:      "orrery_arcane_runes",
			BaseColor: math3d.Vec4{X: 0.36, Y: 0.76, Z: 0.92, W: 1.0},
			Roughness: 0.22,
			Metallic:  0.15,
		}
		if opts.lit {
			sunMat.Emissive = math3d.Vec3{X: 0.65, Y: 1.95, Z: 2.40}
			accentMat.Emissive = math3d.Vec3{X: 0.42, Y: 1.35, Z: 1.90}
		}
	} else if opts.lit {
		sunMat.BaseColor = math3d.Vec4{X: 1.0, Y: 0.82, Z: 0.32, W: 1.0}
		sunMat.Metallic = 0.20
		sunMat.Emissive = math3d.Vec3{X: 2.40, Y: 1.55, Z: 0.34}
	}

	type mcorrMatDef struct {
		sub *mcorrSubmesh
		mat scenemodel.Material
	}
	matDefs := []mcorrMatDef{
		{sub: ms.pedestal, mat: pedestalMat},
		{
			sub: ms.brass,
			mat: scenemodel.Material{
				Name:      "orrery_burnished_brass",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.62, Z: 0.28, W: 1.0},
				Roughness: 0.26,
				Metallic:  0.88,
			},
		},
		{
			sub: ms.bronze,
			mat: scenemodel.Material{
				Name:      "orrery_aged_bronze",
				BaseColor: math3d.Vec4{X: 0.46, Y: 0.32, Z: 0.18, W: 1.0},
				Roughness: 0.38,
				Metallic:  0.82,
			},
		},
		{sub: ms.dial, mat: dialMat},
		{sub: ms.sun, mat: sunMat},
		{
			sub: ms.planetWarm,
			mat: scenemodel.Material{
				Name:      "orrery_planet_terracotta",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.38, Z: 0.22, W: 1.0},
				Roughness: 0.46,
				Metallic:  0.08,
			},
		},
		{
			sub: ms.planetCool,
			mat: scenemodel.Material{
				Name:      "orrery_planet_lapis",
				BaseColor: math3d.Vec4{X: 0.19, Y: 0.43, Z: 0.60, W: 1.0},
				Roughness: 0.40,
				Metallic:  0.10,
			},
		},
		{
			sub: ms.planetRing,
			mat: scenemodel.Material{
				Name:      "orrery_planetary_ring",
				BaseColor: math3d.Vec4{X: 0.85, Y: 0.75, Z: 0.54, W: 1.0},
				Roughness: 0.44,
				Metallic:  0.24,
			},
		},
		{sub: ms.accent, mat: accentMat},
	}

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
				Indices:   authorwinding.WithArea(def.sub.positions, def.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
	}
	if len(parts) == 0 {
		return nil, mcorrReport{}, errors.New("gen mesh orrery: generated empty scene")
	}

	root := scene3d.NewNode("main")
	nodeName := "clockwork_orrery_" + opts.style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mcorrReport{}, fmt.Errorf("gen mesh orrery: build scene graph: %w", err)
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

	rep := mcorrReport{
		Style:       opts.style,
		Width:       mcorrRound4(opts.width),
		Depth:       mcorrRound4(opts.depth),
		Height:      mcorrRound4(opts.height),
		Planets:     opts.planets,
		Phase:       mcorrRound4(opts.phase),
		Lit:         opts.lit,
		Seed:        opts.seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   len(parts),
		BoundsMin:   mcorrCleanVec3(bMin),
		BoundsMax:   mcorrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcorrWriteGLB(outPath string, opts mcorrOptions) (mcorrReport, error) {
	built, rep, err := mcorrBuildScene(opts)
	if err != nil {
		return mcorrReport{}, err
	}
	rep.Output = outPath

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcorrReport{}, fmt.Errorf("gen mesh orrery: export glb: %w", err)
	}
	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return mcorrReport{}, fmt.Errorf("gen mesh orrery: mkdir %s: %w", dir, err)
		}
	}
	if err := os.WriteFile(outPath, glbBytes, 0o644); err != nil {
		return mcorrReport{}, fmt.Errorf("gen mesh orrery: write %s: %w", outPath, err)
	}
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Grand 18th-Century Astronomical Brass Orrery
// ---------------------------------------------------------------------------

func mcorrBuildGrand(ms *mcorrMatSet, opts mcorrOptions, rng *mcorrRNG) {
	phaseRad := opts.phase * math.Pi / 180.0

	// 1. Tripod cabriole legs and bronze claw feet resting at y = 0.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3.0 + math.Pi/6.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Claw foot pad.
		fx, fz := ca*0.36, sa*0.36
		mcorrAddFrustumY(ms.bronze, fx, 0.0, fz, 0.055, 0.042, 0.045, 10, ang)
		mcorrAddSphere(ms.bronze, fx, 0.045, fz, 0.036, 8, 12)
		// Scrolled cabriole leg sweeping from foot into central column & drum underside.
		legPts := mcorrSampleBezier(
			[3]float64{fx, 0.045, fz},
			[3]float64{ca * 0.34, 0.17, sa * 0.34},
			[3]float64{ca * 0.14, 0.21, sa * 0.14},
			[3]float64{ca * 0.18, 0.34, sa * 0.18},
			10,
		)
		mcorrAddTube(ms.pedestal, legPts, 0.028, 10)
		// Decorative brass knee collar.
		mcorrAddSphere(ms.brass, ca*0.26, 0.16, sa*0.26, 0.030, 8, 10)
	}

	// Lower brass stretcher ring and turned center finial drop.
	mcorrAddTorus(ms.brass, 0, 0.15, 0, 0.24, 0.015, 28, 10, 0, 0, 0)
	mcorrAddLathe(ms.pedestal, 0, 0, 0, [][2]float64{
		{0.012, 0.10},
		{0.045, 0.13},
		{0.070, 0.17},
		{0.052, 0.23},
		{0.095, 0.29},
		{0.120, 0.34},
	}, 20)

	// 2. Stepped mahogany drum pedestal with brass trim moldings.
	mcorrAddLathe(ms.pedestal, 0, 0, 0, [][2]float64{
		{0.26, 0.32},
		{0.39, 0.35},
		{0.41, 0.38},
		{0.37, 0.41},
		{0.36, 0.56},
		{0.40, 0.59},
		{0.38, 0.62},
	}, mcorrRadialSegs)
	// Upper and lower brass drum bezel bands.
	mcorrAddTorus(ms.brass, 0, 0.365, 0, 0.405, 0.013, mcorrRingSegs, 10, 0, 0, 0)
	mcorrAddTorus(ms.brass, 0, 0.595, 0, 0.402, 0.014, mcorrRingSegs, 10, 0, 0, 0)

	// Ivory engraved calendar dial plate on top of the drum.
	mcorrAddFrustumY(ms.dial, 0, 0.618, 0, 0.375, 0.375, 0.014, mcorrRadialSegs, 0)
	// 12 zodiac calendar division bars on the ivory dial.
	for i := 0; i < 12; i++ {
		ang := float64(i) * 2 * math.Pi / 12.0
		cx := math.Cos(ang) * 0.32
		cz := math.Sin(ang) * 0.32
		mcorrAddOrientedBox(ms.brass, cx, 0.635, cz,
			[3]float64{math.Cos(ang), 0, math.Sin(ang)},
			[3]float64{0, 1, 0},
			[3]float64{-math.Sin(ang), 0, math.Cos(ang)},
			0.075, 0.008, 0.010)
	}

	// 3. Interlocking exposed spur-gear train above the calendar dial.
	gearBaseY := 0.645
	// Central stacked bronze & brass spur gears.
	mcorrAddSpurGear(ms.bronze, 0, gearBaseY, 0, 0.145, 0.022, 20, phaseRad*0.5)
	mcorrAddSpurGear(ms.brass, 0, gearBaseY+0.030, 0, 0.115, 0.020, 16, -phaseRad*0.75)
	mcorrAddSpurGear(ms.bronze, 0, gearBaseY+0.056, 0, 0.088, 0.018, 12, phaseRad*1.1)

	// Three satellite meshing spur gears on blued-steel axles.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3.0 + rng.rangeF(-0.08, 0.08)
		dist := 0.215
		gx, gz := math.Cos(ang)*dist, math.Sin(ang)*dist
		mcorrAddFrustumY(ms.accent, gx, 0.625, gz, 0.011, 0.011, 0.11, 10, 0)
		mcorrAddSphere(ms.brass, gx, 0.740, gz, 0.015, 6, 8)
		gearY := gearBaseY + float64(i%2)*0.028
		sub := ms.brass
		if i%2 == 1 {
			sub = ms.bronze
		}
		mcorrAddSpurGear(sub, gx, gearY, gz, 0.068, 0.018, 12, -phaseRad*1.2+float64(i)*0.4)
		// Bridge strut tying satellite axle to drum rim.
		mcorrAddOrientedBox(ms.bronze, math.Cos(ang)*0.29, 0.642, math.Sin(ang)*0.29,
			[3]float64{math.Cos(ang), 0, math.Sin(ang)},
			[3]float64{0, 1, 0},
			[3]float64{-math.Sin(ang), 0, math.Cos(ang)},
			0.14, 0.012, 0.022)
	}

	// Side-mounted hand-crank mechanism protruding from the mahogany drum.
	crankAng := 0.0
	mcorrAddOrientedBox(ms.bronze, 0.39, 0.49, 0, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 0.06, 0.06, 0.06)
	mcorrAddTube(ms.accent, [][3]float64{{0.38, 0.49, 0}, {0.49, 0.49, 0}}, 0.013, 10)
	// Crank arm rotated by phase.
	crankRot := phaseRad * 2.0
	cy := 0.49 + math.Sin(crankRot)*0.095
	cz := math.Cos(crankRot) * 0.095
	mcorrAddTube(ms.bronze, [][3]float64{{0.49, 0.49, 0}, {0.50, cy, cz}}, 0.012, 8)
	mcorrAddSphere(ms.brass, 0.495, 0.49, 0, 0.019, 8, 10)
	// Turned wooden handle grip.
	mcorrAddTube(ms.pedestal, [][3]float64{{0.50, cy, cz}, {0.585, cy, cz}}, 0.018, 10)
	mcorrAddSphere(ms.brass, 0.59, cy, cz, 0.017, 6, 8)
	_ = crankAng

	// 4. Central telescoping brass spindle column & luminous sun sphere.
	sunY := 1.08
	mcorrAddLathe(ms.brass, 0, 0, 0, [][2]float64{
		{0.055, 0.72},
		{0.044, 0.78},
		{0.036, 0.88},
		{0.048, 0.94},
		{0.026, 0.98},
		{0.062, 1.00},
		{0.042, 1.02},
	}, 20)
	// Sun sphere with equatorial brass meridian collar and top finial.
	sunR := 0.095
	mcorrAddSphere(ms.sun, 0, sunY, 0, sunR, 16, 24)
	mcorrAddTorus(ms.brass, 0, sunY, 0, sunR*1.12, 0.009, 28, 8, 0.25, 0, phaseRad*0.3)
	mcorrAddLathe(ms.brass, 0, 0, 0, [][2]float64{
		{0.020, sunY + sunR*0.95},
		{0.014, sunY + sunR + 0.03},
		{0.022, sunY + sunR + 0.055},
		{0.005, sunY + sunR + 0.11},
	}, 12)

	// 5. Outer graduated brass horizon / zodiac ring held by 4 scrolled brackets.
	zodiacY := 0.92
	zodiacR := 0.56
	mcorrAddRingBand(ms.brass, 0, zodiacY, 0, zodiacR, 0.042, 0.018, mcorrRingSegs, 0, 0, 0)
	mcorrAddRingBand(ms.dial, 0, zodiacY+0.011, 0, zodiacR, 0.028, 0.006, mcorrRingSegs, 0, 0, 0)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts := mcorrSampleBezier(
			[3]float64{ca * 0.37, 0.61, sa * 0.37},
			[3]float64{ca * 0.48, 0.68, sa * 0.48},
			[3]float64{ca * 0.58, 0.79, sa * 0.58},
			[3]float64{ca * zodiacR, zodiacY - 0.01, sa * zodiacR},
			10,
		)
		mcorrAddTube(ms.bronze, pts, 0.014, 8)
		mcorrAddSphere(ms.brass, ca*zodiacR, zodiacY-0.018, sa*zodiacR, 0.020, 6, 8)
	}
	// 12 radial brass zodiac bosses around the outer rim.
	for i := 0; i < 12; i++ {
		ang := float64(i) * 2 * math.Pi / 12.0
		mcorrAddSphere(ms.bronze, math.Cos(ang)*(zodiacR+0.022), zodiacY, math.Sin(ang)*(zodiacR+0.022), 0.012, 6, 8)
	}

	// 6. Cantilevered orbiting planetary arms & worlds (opts.planets: 3..8).
	mcorrAddGrandPlanets(ms, opts, rng, phaseRad, 0.74, 0.94, sunY, 0.16, 0.50)
}

func mcorrAddGrandPlanets(ms *mcorrMatSet, opts mcorrOptions, rng *mcorrRNG, phaseRad, collarYLo, collarYHi, planeY, rMin, rMax float64) {
	n := opts.planets
	ringedIdx := n - 2
	if ringedIdx < 2 {
		ringedIdx = n - 1
	}

	for i := 0; i < n; i++ {
		t := 0.0
		if n > 1 {
			t = float64(i) / float64(n-1)
		}
		orbitR := rMin + t*(rMax-rMin)
		collarY := collarYHi - t*(collarYHi-collarYLo)
		// Kepler-like faster inner angular velocity.
		speed := 2.6 - t*1.9
		ang := rng.rangeF(0, 2*math.Pi) + phaseRad*speed
		ca, sa := math.Cos(ang), math.Sin(ang)

		// Brass sleeve collar around the central drive column.
		mcorrAddFrustumY(ms.brass, 0, collarY-0.010, 0, 0.052+t*0.010, 0.052+t*0.010, 0.020, 16, 0)

		// Cantilevered stepped brass arm curving out and up toward the orbital plane.
		planetY := planeY + math.Sin(ang+float64(i))*0.028
		armPts := [][3]float64{
			{ca * 0.048, collarY, sa * 0.048},
			{ca * (orbitR * 0.55), collarY, sa * (orbitR * 0.55)},
			{ca * (orbitR * 0.88), collarY + 0.02, sa * (orbitR * 0.88)},
			{ca * orbitR, collarY + 0.045, sa * orbitR},
			{ca * orbitR, planetY - 0.015, sa * orbitR},
		}
		mcorrAddTube(ms.brass, armPts, 0.0085, 8)
		// Tiny bronze joint ferrule at the elbow.
		mcorrAddSphere(ms.bronze, ca*orbitR, collarY+0.045, sa*orbitR, 0.014, 6, 8)

		// Planetary orb size and material alternation.
		pRadius := 0.024 + 0.024*math.Sin((t+0.15)*math.Pi*0.78)
		if i == ringedIdx {
			pRadius = 0.046
		}
		sub := ms.planetWarm
		if i%2 == 1 {
			sub = ms.planetCool
		}
		px, pz := ca*orbitR, sa*orbitR
		mcorrAddSphere(sub, px, planetY, pz, pRadius, 12, 18)

		// Equatorial pointer pin beneath the planet.
		mcorrAddFrustumY(ms.accent, px, collarY+0.045, pz, 0.005, 0.005, math.Max(0.02, planetY-collarY-0.045-pRadius*0.7), 8, 0)

		// Saturnian ring on the gas giant.
		if i == ringedIdx {
			mcorrAddAnnulus(ms.planetRing, px, planetY, pz, pRadius*1.32, pRadius*2.05, 0.006, 28, 0.42, 0.18, ang)
		}

		// Tiny moonlet on the third planet and the ringed planet.
		if i == 2 || i == ringedIdx {
			mAng := ang*2.4 + 1.1
			mDist := pRadius * 1.95
			if i == ringedIdx {
				mDist = pRadius * 2.35
			}
			mx := px + math.Cos(mAng)*mDist
			my := planetY + 0.022
			mz := pz + math.Sin(mAng)*mDist
			mcorrAddTube(ms.brass, [][3]float64{
				{px, planetY - pRadius*0.8, pz},
				{px + math.Cos(mAng)*mDist*0.55, planetY - pRadius*0.65, pz + math.Sin(mAng)*mDist*0.55},
				{mx, my - 0.01, mz},
			}, 0.004, 6)
			mcorrAddSphere(ms.planetRing, mx, my, mz, 0.012, 8, 10)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 2: Renaissance Celestial Armillary Sphere Orrery
// ---------------------------------------------------------------------------

func mcorrBuildArmillary(ms *mcorrMatSet, opts mcorrOptions, rng *mcorrRNG) {
	phaseRad := opts.phase * math.Pi / 180.0

	// 1. Turned mahogany/walnut Renaissance pedestal base resting at y = 0.
	mcorrAddLathe(ms.pedestal, 0, 0, 0, [][2]float64{
		{0.34, 0.00},
		{0.35, 0.025},
		{0.31, 0.055},
		{0.27, 0.075},
		{0.22, 0.105},
		{0.13, 0.145},
		{0.085, 0.185},
		{0.115, 0.245},
		{0.068, 0.315},
		{0.055, 0.375},
		{0.095, 0.420},
		{0.125, 0.455},
		{0.080, 0.480},
	}, mcorrRadialSegs)
	// Brass collar rings accenting the turned baluster.
	mcorrAddTorus(ms.brass, 0, 0.058, 0, 0.305, 0.012, mcorrRingSegs, 8, 0, 0, 0)
	mcorrAddTorus(ms.brass, 0, 0.185, 0, 0.090, 0.011, 24, 8, 0, 0, 0)
	mcorrAddTorus(ms.brass, 0, 0.455, 0, 0.125, 0.012, 24, 8, 0, 0, 0)

	// Sphere center and radius.
	scY := 0.96
	outerR := 0.46
	obliquity := 23.5 * math.Pi / 180.0

	// 2. Curved bronze meridian cradle holding the armillary sphere from the pedestal.
	cradlePts := make([][3]float64, 17)
	for i := 0; i <= 16; i++ {
		t := float64(i) / 16.0
		ang := -math.Pi/2.0 - 0.85 + t*1.70
		cradlePts[i] = [3]float64{math.Cos(ang) * (outerR + 0.032), scY + math.Sin(ang)*(outerR+0.032), 0}
	}
	mcorrAddTube(ms.bronze, cradlePts, 0.020, 10)
	// Cradle saddle block joining pedestal top to meridian arc.
	mcorrAddFrustumY(ms.bronze, 0, 0.46, 0, 0.055, 0.040, 0.045, 16, 0)

	// 3. Horizontal horizon ring with ivory degree band and 4 quadrant arms.
	horizonR := outerR + 0.055
	mcorrAddRingBand(ms.brass, 0, scY, 0, horizonR, 0.048, 0.018, mcorrRingSegs, 0, 0, 0)
	mcorrAddRingBand(ms.dial, 0, scY+0.011, 0, horizonR, 0.032, 0.006, mcorrRingSegs, 0, 0, 0)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts := mcorrSampleBezier(
			[3]float64{ca * 0.095, 0.46, sa * 0.095},
			[3]float64{ca * 0.30, 0.56, sa * 0.30},
			[3]float64{ca * (horizonR + 0.02), 0.72, sa * (horizonR + 0.02)},
			[3]float64{ca * horizonR, scY - 0.012, sa * horizonR},
			10,
		)
		mcorrAddTube(ms.bronze, pts, 0.013, 8)
	}

	// 4. Nested celestial armillary rings.
	// Outer vertical meridian ring (in XY plane).
	mcorrAddRingBand(ms.bronze, 0, scY, 0, outerR, 0.024, 0.016, mcorrRingSegs, math.Pi/2.0, 0, 0)
	// Two colure rings (orthogonal vertical rings tilted with celestial pole).
	mcorrAddRingBand(ms.brass, 0, scY, 0, outerR*0.92, 0.018, 0.012, mcorrRingSegs, math.Pi/2.0, obliquity, phaseRad*0.15)
	mcorrAddRingBand(ms.brass, 0, scY, 0, outerR*0.92, 0.018, 0.012, mcorrRingSegs, math.Pi/2.0, obliquity, phaseRad*0.15+math.Pi/2.0)

	// Equatorial ring and two tropic rings perpendicular to the tilted polar axis.
	mcorrAddRingBand(ms.brass, 0, scY, 0, outerR*0.89, 0.022, 0.012, mcorrRingSegs, 0, obliquity, 0)
	// Tropic of Cancer and Capricorn offset along the tilted polar axis.
	poleX, poleY := -math.Sin(obliquity), math.Cos(obliquity)
	tropicOff := outerR * 0.35
	tropicR := outerR * 0.81
	mcorrAddRingBand(ms.bronze, poleX*tropicOff, scY+poleY*tropicOff, 0, tropicR, 0.015, 0.010, mcorrRingSegs, 0, obliquity, 0)
	mcorrAddRingBand(ms.bronze, -poleX*tropicOff, scY-poleY*tropicOff, 0, tropicR, 0.015, 0.010, mcorrRingSegs, 0, obliquity, 0)

	// Wide tilted ecliptic zodiac band with 12 bronze zodiac bosses.
	eclipticTilt := -obliquity
	mcorrAddRingBand(ms.brass, 0, scY, 0, outerR*0.85, 0.012, 0.056, mcorrRingSegs, 0, eclipticTilt, 0)
	cE, sE := math.Cos(eclipticTilt), math.Sin(eclipticTilt)
	for i := 0; i < 12; i++ {
		ang := float64(i) * 2 * math.Pi / 12.0
		lx := math.Cos(ang) * (outerR * 0.862)
		lz := math.Sin(ang) * (outerR * 0.862)
		wx := lx * cE
		wy := scY + lx*sE
		mcorrAddSphere(ms.bronze, wx, wy, lz, 0.011, 6, 8)
	}

	// 5. Tilted blued-steel polar axis rod with north finial and south gear drive.
	axisLen := outerR + 0.085
	pSouth := [3]float64{-poleX * axisLen, scY - poleY*axisLen, 0}
	pNorth := [3]float64{poleX * axisLen, scY + poleY*axisLen, 0}
	mcorrAddTube(ms.accent, [][3]float64{pSouth, pNorth}, 0.010, 10)
	// North celestial spire finial.
	mcorrAddSphere(ms.brass, pNorth[0], pNorth[1], pNorth[2], 0.024, 8, 12)
	mcorrAddTube(ms.brass, [][3]float64{
		pNorth,
		{pNorth[0] + poleX*0.075, pNorth[1] + poleY*0.075, 0},
	}, 0.008, 8)
	// South pole brass gear collar.
	mcorrAddSpurGear(ms.bronze, 0, scY-outerR*0.58, 0, 0.082, 0.016, 14, phaseRad)

	// 6. Central glowing sun sphere.
	sunR := 0.078
	mcorrAddSphere(ms.sun, 0, scY, 0, sunR, 14, 22)
	mcorrAddTorus(ms.brass, 0, scY, 0, sunR*1.16, 0.008, 24, 8, 0, obliquity, 0)

	// 7. Orbiting inner worlds inside the armillary cavity.
	n := opts.planets
	ringedIdx := n - 1
	if n >= 5 {
		ringedIdx = n - 2
	}
	rMin, rMax := 0.13, outerR*0.72
	for i := 0; i < n; i++ {
		t := 0.0
		if n > 1 {
			t = float64(i) / float64(n-1)
		}
		orbR := rMin + t*(rMax-rMin)
		speed := 2.4 - t*1.6
		ang := rng.rangeF(0, 2*math.Pi) + phaseRad*speed

		// Local orbit in ecliptic plane rotated by eclipticTilt around Z.
		lx := math.Cos(ang) * orbR
		ly := (t - 0.5) * 0.06
		lz := math.Sin(ang) * orbR
		wx := lx*cE - ly*sE
		wy := scY + lx*sE + ly*cE
		wz := lz

		// Delicate brass radial spoke from central hub to planet.
		hubOff := (t - 0.5) * 0.10
		hx, hy := poleX*hubOff, scY+poleY*hubOff
		mcorrAddTube(ms.brass, [][3]float64{
			{hx, hy, 0},
			{wx * 0.55, (hy + wy) * 0.5, wz * 0.55},
			{wx, wy, wz},
		}, 0.0065, 6)

		pR := 0.020 + 0.018*math.Sin((t+0.2)*math.Pi*0.75)
		if i == ringedIdx {
			pR = 0.036
		}
		sub := ms.planetWarm
		if i%2 == 1 {
			sub = ms.planetCool
		}
		mcorrAddSphere(sub, wx, wy, wz, pR, 10, 16)
		if i == ringedIdx {
			mcorrAddAnnulus(ms.planetRing, wx, wy, wz, pR*1.32, pR*2.02, 0.005, 24, 0.35, -0.22, ang)
		}
	}
}

// ---------------------------------------------------------------------------
// Style 3: Arcane Wizard-Observatory Floating-Ring Orrery
// ---------------------------------------------------------------------------

func mcorrBuildArcane(ms *mcorrMatSet, opts mcorrOptions, rng *mcorrRNG) {
	phaseRad := opts.phase * math.Pi / 180.0

	// 1. Stepped octagonal obsidian runic plinth resting at y = 0.
	mcorrAddFrustumY(ms.pedestal, 0, 0.00, 0, 0.44, 0.41, 0.075, 8, math.Pi/8.0)
	mcorrAddFrustumY(ms.pedestal, 0, 0.075, 0, 0.37, 0.33, 0.095, 8, math.Pi/8.0)
	mcorrAddFrustumY(ms.pedestal, 0, 0.170, 0, 0.29, 0.26, 0.150, 8, math.Pi/8.0)
	mcorrAddFrustumY(ms.pedestal, 0, 0.320, 0, 0.31, 0.28, 0.045, 8, math.Pi/8.0)
	// Silver-slate engraved rune disc inlaid on the plinth deck.
	mcorrAddFrustumY(ms.dial, 0, 0.365, 0, 0.265, 0.265, 0.012, 8, math.Pi/8.0)

	// 8 angled bronze corner buttresses & glowing arcane rune inlays on the plinth.
	for i := 0; i < 8; i++ {
		ang := float64(i)*math.Pi/4.0 + math.Pi/8.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		mcorrAddOrientedBox(ms.bronze, ca*0.33, 0.18, sa*0.33,
			[3]float64{ca, 0, sa},
			[3]float64{0, 1, 0},
			[3]float64{-sa, 0, ca},
			0.055, 0.22, 0.026)
		// Glowing vertical rune strip between buttresses.
		rAng := float64(i) * math.Pi / 4.0
		rc, rs := math.Cos(rAng), math.Sin(rAng)
		mcorrAddOrientedBox(ms.accent, rc*0.282, 0.245, rs*0.282,
			[3]float64{rc, 0, rs},
			[3]float64{0, 1, 0},
			[3]float64{-rs, 0, rc},
			0.012, 0.11, 0.022)
	}

	// 4 rising brass levitation pylons framing the floating orrery.
	coreY := 0.94
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi/2.0 + math.Pi/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts := mcorrSampleBezier(
			[3]float64{ca * 0.29, 0.34, sa * 0.29},
			[3]float64{ca * 0.52, 0.48, sa * 0.52},
			[3]float64{ca * 0.58, 0.72, sa * 0.58},
			[3]float64{ca * 0.46, 0.96, sa * 0.46},
			12,
		)
		mcorrAddTube(ms.brass, pts, 0.016, 8)
		// Crystalline arcane emitter tip at each pylon apex.
		mcorrAddCrystal(ms.accent, ca*0.46, 0.99, sa*0.46, 0.022, 0.055, 6)
	}

	// Base counter-rotating bronze spur gear recessed on the plinth deck.
	mcorrAddSpurGear(ms.bronze, 0, 0.382, 0, 0.21, 0.022, 24, phaseRad*0.6)
	mcorrAddSpurGear(ms.brass, 0, 0.410, 0, 0.14, 0.018, 16, -phaseRad*1.1)

	// 2. Central glowing faceted crystal sun core with nested gyro-rings.
	mcorrAddCrystal(ms.sun, 0, coreY, 0, 0.088, 0.145, 8)
	// Two small orthogonal brass containment gyro-rings around the crystal core.
	mcorrAddTorus(ms.brass, 0, coreY, 0, 0.145, 0.009, 28, 8, 0.55, 0.25, phaseRad*1.2)
	mcorrAddTorus(ms.bronze, 0, coreY, 0, 0.168, 0.008, 28, 8, -0.45, 0.65, -phaseRad*0.9)

	// 3. Three large counter-rotating spoked gear rings suspended in mid-air.
	ringConfigs := []struct {
		radius float64
		tiltX  float64
		tiltZ  float64
		rotY   float64
		teeth  int
		sub    *mcorrSubmesh
	}{
		{0.50, 0.18, 0.12, phaseRad * 0.4, 32, ms.brass},
		{0.42, -0.48, 0.34, -phaseRad * 0.7, 26, ms.bronze},
		{0.34, 0.62, -0.42, phaseRad * 1.0, 20, ms.brass},
	}
	for _, rc := range ringConfigs {
		mcorrAddRingBand(rc.sub, 0, coreY, 0, rc.radius, 0.024, 0.016, mcorrRingSegs, rc.tiltX, rc.tiltZ, rc.rotY)
		// External gear teeth nodules around each floating ring.
		for t := 0; t < rc.teeth; t++ {
			a := float64(t)/float64(rc.teeth)*2*math.Pi + rc.rotY
			p := mcorrRotateEuler([3]float64{math.Cos(a) * (rc.radius + 0.018), 0, math.Sin(a) * (rc.radius + 0.018)}, rc.tiltX, rc.tiltZ, 0)
			mcorrAddSphere(ms.bronze, p[0], coreY+p[1], p[2], 0.009, 5, 6)
		}
		// 4 thin inner filigree spokes on each counter-rotating ring.
		for s := 0; s < 4; s++ {
			a := float64(s)*math.Pi/2.0 + rc.rotY
			p0 := mcorrRotateEuler([3]float64{math.Cos(a) * (rc.radius - 0.08), 0, math.Sin(a) * (rc.radius - 0.08)}, rc.tiltX, rc.tiltZ, 0)
			p1 := mcorrRotateEuler([3]float64{math.Cos(a) * rc.radius, 0, math.Sin(a) * rc.radius}, rc.tiltX, rc.tiltZ, 0)
			mcorrAddTube(ms.accent, [][3]float64{
				{p0[0], coreY + p0[1], p0[2]},
				{p1[0], coreY + p1[1], p1[2]},
			}, 0.005, 6)
		}
	}

	// Crown finial ring floating above the crystal core.
	mcorrAddTorus(ms.brass, 0, coreY+0.47, 0, 0.14, 0.010, 24, 8, 0, 0, 0)
	mcorrAddCrystal(ms.accent, 0, coreY+0.50, 0, 0.024, 0.065, 6)

	// 4. Orbiting astral worlds with inclined orbital tracks (opts.planets: 3..8).
	n := opts.planets
	ringedIdx := n - 2
	if ringedIdx < 2 {
		ringedIdx = n - 1
	}
	rMin, rMax := 0.20, 0.49
	for i := 0; i < n; i++ {
		t := 0.0
		if n > 1 {
			t = float64(i) / float64(n-1)
		}
		orbR := rMin + t*(rMax-rMin)
		tiltX := rng.rangeF(-0.36, 0.36)
		tiltZ := rng.rangeF(-0.32, 0.32)
		speed := 2.3 - t*1.5
		ang := rng.rangeF(0, 2*math.Pi) + phaseRad*speed

		// Slender orbital wire ring for each planet.
		mcorrAddTorus(ms.dial, 0, coreY, 0, orbR, 0.0045, 32, 6, tiltX, tiltZ, 0)

		lp := mcorrRotateEuler([3]float64{math.Cos(ang) * orbR, 0, math.Sin(ang) * orbR}, tiltX, tiltZ, 0)
		wx, wy, wz := lp[0], coreY+lp[1], lp[2]

		pR := 0.022 + 0.020*math.Sin((t+0.15)*math.Pi*0.8)
		if i == ringedIdx {
			pR = 0.042
		}
		sub := ms.planetCool
		if i%2 == 0 {
			sub = ms.planetWarm
		}
		mcorrAddSphere(sub, wx, wy, wz, pR, 12, 16)
		// Runic brass collar around each world.
		mcorrAddTorus(ms.brass, wx, wy, wz, pR*1.26, 0.004, 18, 6, tiltX+0.3, tiltZ, ang)
		if i == ringedIdx {
			mcorrAddAnnulus(ms.planetRing, wx, wy, wz, pR*1.38, pR*2.10, 0.005, 24, 0.45, -0.25, ang)
		}
	}
}

// ---------------------------------------------------------------------------
// Scaling & grounding transform
// ---------------------------------------------------------------------------

func mcorrFitAndGroundAll(ms *mcorrMatSet, targetW, targetD, targetH float64) {
	minX, minY, minZ := math.Inf(1), math.Inf(1), math.Inf(1)
	maxX, maxY, maxZ := math.Inf(-1), math.Inf(-1), math.Inf(-1)
	any := false
	for _, sub := range ms.all() {
		for _, v := range sub.positions {
			any = true
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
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
	if !any {
		return
	}

	curW := maxX - minX
	curH := maxY - minY
	curD := maxZ - minZ
	sx, sy, sz := 1.0, 1.0, 1.0
	if curW > 1e-6 {
		sx = targetW / curW
	}
	if curH > 1e-6 {
		sy = targetH / curH
	}
	if curD > 1e-6 {
		sz = targetD / curD
	}
	cx := 0.5 * (minX + maxX)
	cz := 0.5 * (minZ + maxZ)

	for _, sub := range ms.all() {
		for i := range sub.positions {
			v := sub.positions[i]
			sub.positions[i] = math3d.Vec3{
				X: float32((float64(v.X) - cx) * sx),
				Y: float32((float64(v.Y) - minY) * sy),
				Z: float32((float64(v.Z) - cz) * sz),
			}
			n := sub.normals[i]
			nx, ny, nz := mcorrNormalize3(float64(n.X)/sx, float64(n.Y)/sy, float64(n.Z)/sz)
			sub.normals[i] = math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
		}
	}
}

// ---------------------------------------------------------------------------
// Geometry primitives
// ---------------------------------------------------------------------------

func mcorrAddFrustumY(sub *mcorrSubmesh, cx, y0, cz, rBot, rTop, h float64, segs int, angleOffset float64) {
	if segs < 3 || h <= 0 || (rBot <= 0 && rTop <= 0) {
		return
	}
	y1 := y0 + h
	dr := rBot - rTop
	slopeLen := math.Hypot(dr, h)
	nySide := dr / slopeLen
	nrSide := h / slopeLen

	// Side wall.
	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := angleOffset + u*2*math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx, ny, nz := ca*nrSide, nySide, sa*nrSide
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

	// Bottom cap.
	if rBot > 1e-6 {
		cIdx := sub.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ringBase := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := angleOffset + u*2*math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			sub.addVertex(cx+ca*rBot, y0, cz+sa*rBot, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}

	// Top cap.
	if rTop > 1e-6 {
		cIdx := sub.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ringBase := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := angleOffset + u*2*math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			sub.addVertex(cx+ca*rTop, y1, cz+sa*rTop, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			sub.addTri(cIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}
}

func mcorrAddLathe(sub *mcorrSubmesh, cx, cy, cz float64, profile [][2]float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	n := len(profile)
	// Compute smooth outward profile normals (nr, ny).
	pNorms := make([][2]float64, n)
	for i := 0; i < n; i++ {
		var dr, dy float64
		switch {
		case i == 0:
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		case i == n-1:
			dr = profile[n-1][0] - profile[n-2][0]
			dy = profile[n-1][1] - profile[n-2][1]
		default:
			dr = profile[i+1][0] - profile[i-1][0]
			dy = profile[i+1][1] - profile[i-1][1]
		}
		// Outward normal for upward profile (dy > 0) is (dy, -dr).
		nr, ny := dy, -dr
		l := math.Hypot(nr, ny)
		if l < 1e-12 {
			nr, ny = 1, 0
		} else {
			nr, ny = nr/l, ny/l
		}
		pNorms[i] = [2]float64{nr, ny}
	}

	base := uint32(len(sub.positions))
	for i := 0; i < n; i++ {
		r, y := profile[i][0], cy+profile[i][1]
		nr, ny := pNorms[i][0], pNorms[i][1]
		v := float64(i) / float64(n-1)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			sub.addVertex(cx+ca*r, y, cz+sa*r, ca*nr, ny, sa*nr, u, v)
		}
	}
	stride := uint32(segs + 1)
	for i := 0; i < n-1; i++ {
		for s := 0; s < segs; s++ {
			a := base + uint32(i)*stride + uint32(s)
			b := a + stride
			c := b + 1
			d := a + 1
			sub.addQuad(a, b, c, d)
		}
	}

	// Cap bottom and top if open.
	if profile[0][0] > 1e-6 {
		y0, r0 := cy+profile[0][1], profile[0][0]
		cIdx := sub.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
		ring := uint32(len(sub.positions))
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			sub.addVertex(cx+ca*r0, y0, cz+sa*r0, 0, -1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			sub.addTri(cIdx, ring+uint32(s), ring+uint32(s+1))
		}
	}
	if profile[n-1][0] > 1e-6 {
		y1, r1 := cy+profile[n-1][1], profile[n-1][0]
		cIdx := sub.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
		ring := uint32(len(sub.positions))
		for s := 0; s <= segs; s++ {
			ang := float64(s) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			sub.addVertex(cx+ca*r1, y1, cz+sa*r1, 0, 1, 0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for s := 0; s < segs; s++ {
			sub.addTri(cIdx, ring+uint32(s+1), ring+uint32(s))
		}
	}
}

func mcorrAddSpurGear(sub *mcorrSubmesh, cx, y0, cz, pitchR, thickness float64, teeth int, rotY float64) {
	if teeth < 6 || pitchR <= 0 || thickness <= 0 {
		return
	}
	rootR := pitchR * 0.84
	tipR := pitchR * 1.12
	y1 := y0 + thickness

	// Central solid gear body disc.
	mcorrAddFrustumY(sub, cx, y0, cz, rootR, rootR, thickness, teeth*2, rotY)
	// Raised central boss hub.
	mcorrAddFrustumY(sub, cx, y0-thickness*0.18, cz, rootR*0.36, rootR*0.32, thickness*1.36, 16, rotY)

	// Extruded trapezoidal teeth around the gear perimeter.
	step := 2 * math.Pi / float64(teeth)
	halfBase := step * 0.28
	halfTip := step * 0.16
	for i := 0; i < teeth; i++ {
		ang := rotY + float64(i)*step
		p0 := [2]float64{cx + math.Cos(ang-halfBase)*rootR*0.97, cz + math.Sin(ang-halfBase)*rootR*0.97}
		p1 := [2]float64{cx + math.Cos(ang-halfTip)*tipR, cz + math.Sin(ang-halfTip)*tipR}
		p2 := [2]float64{cx + math.Cos(ang+halfTip)*tipR, cz + math.Sin(ang+halfTip)*tipR}
		p3 := [2]float64{cx + math.Cos(ang+halfBase)*rootR*0.97, cz + math.Sin(ang+halfBase)*rootR*0.97}

		mcorrAddQuadPrism(sub, p0, p1, p2, p3, y0, y1)
	}
}

func mcorrAddQuadPrism(sub *mcorrSubmesh, p0, p1, p2, p3 [2]float64, y0, y1 float64) {
	// Top face (+Y).
	t0 := sub.addVertex(p0[0], y1, p0[1], 0, 1, 0, 0, 0)
	t1 := sub.addVertex(p1[0], y1, p1[1], 0, 1, 0, 1, 0)
	t2 := sub.addVertex(p2[0], y1, p2[1], 0, 1, 0, 1, 1)
	t3 := sub.addVertex(p3[0], y1, p3[1], 0, 1, 0, 0, 1)
	sub.addQuad(t0, t3, t2, t1)

	// Bottom face (-Y).
	b0 := sub.addVertex(p0[0], y0, p0[1], 0, -1, 0, 0, 0)
	b1 := sub.addVertex(p1[0], y0, p1[1], 0, -1, 0, 1, 0)
	b2 := sub.addVertex(p2[0], y0, p2[1], 0, -1, 0, 1, 1)
	b3 := sub.addVertex(p3[0], y0, p3[1], 0, -1, 0, 0, 1)
	sub.addQuad(b0, b1, b2, b3)

	// Four vertical side faces.
	edges := [][2][2]float64{{p0, p1}, {p1, p2}, {p2, p3}, {p3, p0}}
	for _, e := range edges {
		a, b := e[0], e[1]
		dx, dz := b[0]-a[0], b[1]-a[1]
		// Outward normal for clockwise-in-XZ perimeter (p0->p1->p2->p3): (dz, 0, -dx).
		nx, ny, nz := mcorrNormalize3(dz, 0, -dx)
		v0 := sub.addVertex(a[0], y0, a[1], nx, ny, nz, 0, 0)
		v1 := sub.addVertex(a[0], y1, a[1], nx, ny, nz, 0, 1)
		v2 := sub.addVertex(b[0], y1, b[1], nx, ny, nz, 1, 1)
		v3 := sub.addVertex(b[0], y0, b[1], nx, ny, nz, 1, 0)
		sub.addQuad(v0, v1, v2, v3)
	}
}

func mcorrAddRingBand(sub *mcorrSubmesh, cx, cy, cz, radius, radialW, heightH float64, segs int, tiltX, tiltZ, rotY float64) {
	if segs < 6 || radius <= 0 || radialW <= 0 || heightH <= 0 {
		return
	}
	rIn := math.Max(1e-4, radius-radialW*0.5)
	rOut := radius + radialW*0.5
	hHalf := heightH * 0.5

	// Four rectangular cross-section faces around the ring: outer, inner, top, bottom.
	type faceSpec struct {
		rA, yA float64
		rB, yB float64
		nR, nY float64
	}
	faces := []faceSpec{
		{rOut, -hHalf, rOut, hHalf, 1, 0},  // outer
		{rIn, hHalf, rIn, -hHalf, -1, 0},   // inner
		{rOut, hHalf, rIn, hHalf, 0, 1},    // top
		{rIn, -hHalf, rOut, -hHalf, 0, -1}, // bottom
	}

	for _, f := range faces {
		base := uint32(len(sub.positions))
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)

			pA := mcorrRotateEuler([3]float64{ca * f.rA, f.yA, sa * f.rA}, tiltX, tiltZ, rotY)
			pB := mcorrRotateEuler([3]float64{ca * f.rB, f.yB, sa * f.rB}, tiltX, tiltZ, rotY)
			nm := mcorrRotateEuler([3]float64{ca * f.nR, f.nY, sa * f.nR}, tiltX, tiltZ, rotY)

			sub.addVertex(cx+pA[0], cy+pA[1], cz+pA[2], nm[0], nm[1], nm[2], u, 0)
			sub.addVertex(cx+pB[0], cy+pB[1], cz+pB[2], nm[0], nm[1], nm[2], u, 1)
		}
		for i := 0; i < segs; i++ {
			a := base + uint32(i*2)
			b := a + 1
			c := a + 3
			d := a + 2
			sub.addQuad(a, b, c, d)
		}
	}
}

func mcorrAddAnnulus(sub *mcorrSubmesh, cx, cy, cz, rIn, rOut, thickness float64, segs int, tiltX, tiltZ, rotY float64) {
	if rOut <= rIn || thickness <= 0 || segs < 6 {
		return
	}
	mcorrAddRingBand(sub, cx, cy, cz, 0.5*(rIn+rOut), rOut-rIn, thickness, segs, tiltX, tiltZ, rotY)
}

func mcorrAddTorus(sub *mcorrSubmesh, cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int, tiltX, tiltZ, rotY float64) {
	if majorR <= 0 || minorR <= 0 || majorSegs < 6 || minorSegs < 4 {
		return
	}
	base := uint32(len(sub.positions))
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lp := mcorrRotateEuler([3]float64{ct * r, minorR * sp, st * r}, tiltX, tiltZ, rotY)
			ln := mcorrRotateEuler([3]float64{ct * cp, sp, st * cp}, tiltX, tiltZ, rotY)
			sub.addVertex(cx+lp[0], cy+lp[1], cz+lp[2], ln[0], ln[1], ln[2], u, v)
		}
	}
	stride := uint32(minorSegs + 1)
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			b := a + stride
			c := b + 1
			d := a + 1
			sub.addQuad(a, d, c, b)
		}
	}
}

func mcorrAddSphere(sub *mcorrSubmesh, cx, cy, cz, radius float64, rings, sectors int) {
	if radius <= 0 || rings < 3 || sectors < 4 {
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

func mcorrAddCrystal(sub *mcorrSubmesh, cx, cy, cz, radius, halfH float64, sides int) {
	if sides < 4 || radius <= 0 || halfH <= 0 {
		return
	}
	top := [3]float64{cx, cy + halfH, cz}
	bot := [3]float64{cx, cy - halfH, cz}
	ring := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := float64(i) / float64(sides) * 2 * math.Pi
		ring[i] = [3]float64{cx + math.Cos(ang)*radius, cy, cz + math.Sin(ang)*radius}
	}
	addFace := func(a, b, c [3]float64) {
		ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
		vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
		nx, ny, nz := mcorrCross3(ux, uy, uz, vx, vy, vz)
		nx, ny, nz = mcorrNormalize3(nx, ny, nz)
		i0 := sub.addVertex(a[0], a[1], a[2], nx, ny, nz, 0, 0)
		i1 := sub.addVertex(b[0], b[1], b[2], nx, ny, nz, 1, 0)
		i2 := sub.addVertex(c[0], c[1], c[2], nx, ny, nz, 0.5, 1)
		sub.addTri(i0, i1, i2)
	}
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		addFace(top, ring[next], ring[i])
		addFace(bot, ring[i], ring[next])
	}
}

func mcorrAddOrientedBox(sub *mcorrSubmesh, cx, cy, cz float64, ax, ay, az [3]float64, sx, sy, sz float64) {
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

	// +X, -X
	addFace(pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz), pt(hx, -hy, hz), ax)
	addFace(pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz), pt(-hx, -hy, -hz), neg(ax))
	// +Y, -Y
	addFace(pt(-hx, hy, -hz), pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), ay)
	addFace(pt(-hx, -hy, hz), pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), neg(ay))
	// +Z, -Z
	addFace(pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz), az)
	addFace(pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz), neg(az))
}

func mcorrAddTube(sub *mcorrSubmesh, pts [][3]float64, radius float64, segs int) {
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
		tx, ty, tz = mcorrNormalize3(tx, ty, tz)

		rx, ry, rz := 1.0, 0.0, 0.0
		if math.Abs(tx) > 0.9 {
			rx, ry, rz = 0.0, 1.0, 0.0
		}
		bx, by, bz := mcorrCross3(tx, ty, tz, rx, ry, rz)
		bx, by, bz = mcorrNormalize3(bx, by, bz)
		nx, ny, nz := mcorrCross3(bx, by, bz, tx, ty, tz)
		nx, ny, nz = mcorrNormalize3(nx, ny, nz)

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

func mcorrSampleBezier(p0, p1, p2, p3 [3]float64, steps int) [][3]float64 {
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

func mcorrRotateEuler(p [3]float64, tiltX, tiltZ, rotY float64) [3]float64 {
	x, y, z := p[0], p[1], p[2]
	if tiltX != 0 {
		c, s := math.Cos(tiltX), math.Sin(tiltX)
		y, z = y*c-z*s, y*s+z*c
	}
	if tiltZ != 0 {
		c, s := math.Cos(tiltZ), math.Sin(tiltZ)
		x, y = x*c-y*s, x*s+y*c
	}
	if rotY != 0 {
		c, s := math.Cos(rotY), math.Sin(rotY)
		x, z = x*c+z*s, -x*s+z*c
	}
	return [3]float64{x, y, z}
}

func mcorrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mcorrCross3(ax, ay, az, bx, by, bz float64) (float64, float64, float64) {
	return ay*bz - az*by, az*bx - ax*bz, ax*by - ay*bx
}

func mcorrRound4(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	r := math.Round(v*10000) / 10000
	if r == 0 {
		return 0
	}
	return r
}

func mcorrCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcorrRound4(v[0]), mcorrRound4(v[1]), mcorrRound4(v[2])}
}
