package meshgo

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshgolfcartCommand = &clikit.Command{
	Name:    "meshgolfcart",
	Summary: "Generate procedural electric golf cart, utility maintenance buggy, and 4-seater resort shuttle GLBs",
	Define:  mglfcDefine,
}

const (
	mglfcDefaultStyle = "course"
	mglfcDefaultRoof  = true
	mglfcDefaultLit   = true
	mglfcDefaultSeed  = int64(1)
)

type mglfcOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Roof   bool
	Lit    bool
	Seed   int64
}

type mglfcReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Roof      bool       `json:"roof"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mglfcResult struct {
	clikit.Result
	mglfcReport
}

func mglfcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		roof    bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mglfcDefaultStyle, "golf cart `style`: course, utility, or shuttle")
	fs.Float64Var(&width, "width", 0, "overall cart `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall cart `depth` (length) in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall cart `height` in meters (0 uses style default)")
	fs.BoolVar(&roof, "roof", mglfcDefaultRoof, "include canopy roof, struts, and split windshield")
	fs.BoolVar(&lit, "lit", mglfcDefaultLit, "enable emissive headlights, taillights, and utility roof beacon")
	fs.Int64Var(&seed, "seed", mglfcDefaultSeed, "deterministic PRNG `seed` for club angles and minor wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh golfcart takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh golfcart needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case "course", "utility", "shuttle":
		default:
			return clikit.Usagef("-style must be course, utility, or shuttle, got %q", style)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["width"] && (math.IsNaN(width) || math.IsInf(width, 0) || width <= 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if visited["depth"] && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0) {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if visited["height"] && (math.IsNaN(height) || math.IsInf(height, 0) || height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		opts := mglfcOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Roof:   roof,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mglfcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mglfcResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshgolfcart"},
			mglfcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, roof=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Roof, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mglfcNormalizedOpts struct {
	style  string
	width  float64
	depth  float64
	height float64
	roof   bool
	lit    bool
	seed   int64
}

func mglfcNormalizeOptions(opts mglfcOptions) (mglfcNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mglfcDefaultStyle
	}
	switch style {
	case "course", "utility", "shuttle":
	default:
		return mglfcNormalizedOpts{}, fmt.Errorf("gen mesh golfcart: unsupported style %q", opts.Style)
	}

	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < 0 {
		return mglfcNormalizedOpts{}, fmt.Errorf("gen mesh golfcart: width must be finite and >= 0, got %v", opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < 0 {
		return mglfcNormalizedOpts{}, fmt.Errorf("gen mesh golfcart: depth must be finite and >= 0, got %v", opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < 0 {
		return mglfcNormalizedOpts{}, fmt.Errorf("gen mesh golfcart: height must be finite and >= 0, got %v", opts.Height)
	}

	return mglfcNormalizedOpts{
		style:  style,
		width:  opts.Width,
		depth:  opts.Depth,
		height: opts.Height,
		roof:   opts.Roof,
		lit:    opts.Lit,
		seed:   opts.Seed,
	}, nil
}

type mglfcMaterials struct {
	body      *mglfcSubmesh
	rubber    *mglfcSubmesh
	metal     *mglfcSubmesh
	seat      *mglfcSubmesh
	glass     *mglfcSubmesh
	leather   *mglfcSubmesh
	headlight *mglfcSubmesh
	taillight *mglfcSubmesh
}

// mglfcCartSpec holds canonical chassis geometry parameters before optional user dimension scaling.
type mglfcCartSpec struct {
	bodyWidth   float64
	wheelTrack  float64
	frontAxleZ  float64
	rearAxleZ   float64
	wheelR      float64
	wheelW      float64
	floorY      float64
	noseZ       float64
	tailZ       float64
	roofY       float64
	roofFrontZ  float64
	roofRearZ   float64
	knobbyTires bool
	chromeCaps  bool
}

func mglfcBuild(opts mglfcOptions) (*scenemodel.Built, mglfcReport, error) {
	cfg, err := mglfcNormalizeOptions(opts)
	if err != nil {
		return nil, mglfcReport{}, err
	}

	mats := &mglfcMaterials{
		body:      &mglfcSubmesh{},
		rubber:    &mglfcSubmesh{},
		metal:     &mglfcSubmesh{},
		seat:      &mglfcSubmesh{},
		glass:     &mglfcSubmesh{},
		leather:   &mglfcSubmesh{},
		headlight: &mglfcSubmesh{},
		taillight: &mglfcSubmesh{},
	}
	rng := mglfcNewRNG(cfg.seed)

	switch cfg.style {
	case "course":
		mglfcBuildCourse(cfg, rng, mats)
	case "utility":
		mglfcBuildUtility(cfg, rng, mats)
	case "shuttle":
		mglfcBuildShuttle(cfg, rng, mats)
	}

	allSubs := []*mglfcSubmesh{
		mats.body, mats.rubber, mats.metal, mats.seat,
		mats.glass, mats.leather, mats.headlight, mats.taillight,
	}

	// Compute raw bounds to apply explicit dimension overrides cleanly and ground to Y = 0.
	rawMin, rawMax := mglfcComputeBounds(allSubs)
	rawW := rawMax[0] - rawMin[0]
	rawH := rawMax[1] - rawMin[1]
	rawD := rawMax[2] - rawMin[2]

	sx, sy, sz := 1.0, 1.0, 1.0
	if cfg.width > 0 && rawW > 1e-6 {
		sx = cfg.width / rawW
	}
	if cfg.height > 0 && rawH > 1e-6 {
		sy = cfg.height / rawH
	}
	if cfg.depth > 0 && rawD > 1e-6 {
		sz = cfg.depth / rawD
	}

	if sx != 1.0 || sy != 1.0 || sz != 1.0 {
		cx := (rawMin[0] + rawMax[0]) * 0.5
		cz := (rawMin[2] + rawMax[2]) * 0.5
		for _, sub := range allSubs {
			for i := range sub.positions {
				p := sub.positions[i]
				sub.positions[i] = math3d.Vec3{
					X: float32((float64(p.X) - cx) * sx),
					Y: float32((float64(p.Y) - rawMin[1]) * sy),
					Z: float32((float64(p.Z) - cz) * sz),
				}
				n := sub.normals[i]
				nn := mglfcNorm3([3]float64{float64(n.X) / sx, float64(n.Y) / sy, float64(n.Z) / sz})
				sub.normals[i] = math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])}
			}
		}
	}

	// Re-ground cleanly onto Y = 0 and center X/Z.
	curMin, curMax := mglfcComputeBounds(allSubs)
	if !math.IsInf(curMin[1], 1) {
		shiftX := -float32((curMin[0] + curMax[0]) * 0.5)
		shiftY := -float32(curMin[1])
		shiftZ := -float32((curMin[2] + curMax[2]) * 0.5)
		for _, sub := range allSubs {
			for i := range sub.positions {
				sub.positions[i].X += shiftX
				sub.positions[i].Y += shiftY
				sub.positions[i].Z += shiftZ
			}
		}
	}

	// PBR material palette tailored to style.
	bodyColor := [3]float64{0.93, 0.93, 0.90} // glossy white country-club fiberglass
	bodyRough, bodyMetal := float32(0.18), float32(0.06)

	rubberColor := [3]float64{0.07, 0.075, 0.08} // matte black rubber tires & bumpers
	rubberRough, rubberMetal := float32(0.84), float32(0.02)

	metalColor := [3]float64{0.76, 0.78, 0.81} // brushed aluminum rims & canopy struts
	metalRough, metalMetal := float32(0.24), float32(0.92)

	seatColor := [3]float64{0.78, 0.68, 0.51} // tan/cream padded vinyl bench
	seatRough, seatMetal := float32(0.62), float32(0.02)

	glassColor := [3]float64{0.22, 0.30, 0.36} // tinted acrylic split windshield
	glassRough, glassMetal := float32(0.08), float32(0.08)

	leatherColor := [3]float64{0.14, 0.28, 0.16} // forest green golf bag leather
	leatherRough, leatherMetal := float32(0.56), float32(0.04)
	leatherName := "golfcart_leather_bag"

	headlightColor := [3]float64{0.96, 0.92, 0.78}
	headlightRough, headlightMetal := float32(0.12), float32(0.05)
	headlightEmissive := math3d.Vec3{}

	taillightColor := [3]float64{0.68, 0.07, 0.06}
	taillightRough, taillightMetal := float32(0.16), float32(0.05)
	taillightEmissive := math3d.Vec3{}

	switch cfg.style {
	case "utility":
		bodyColor = [3]float64{0.17, 0.31, 0.19} // groundskeeping hunter green fiberglass
		bodyRough, bodyMetal = 0.26, 0.08
		seatColor = [3]float64{0.22, 0.21, 0.19}    // rugged charcoal vinyl
		leatherColor = [3]float64{0.44, 0.28, 0.14} // slatted timber cargo bed
		leatherRough, leatherMetal = 0.78, 0.02
		leatherName = "golfcart_timber_bed"
		metalColor = [3]float64{0.34, 0.36, 0.38} // dark brushed steel brush-guard & frame
		metalRough, metalMetal = 0.36, 0.88
		headlightColor = [3]float64{0.98, 0.78, 0.24} // warm amber/white lamps & beacon
	case "shuttle":
		bodyColor = [3]float64{0.20, 0.56, 0.68} // resort coastal teal fiberglass
		bodyRough, bodyMetal = 0.16, 0.08
		seatColor = [3]float64{0.89, 0.84, 0.73}    // sand/cream resort vinyl
		leatherColor = [3]float64{0.56, 0.38, 0.20} // warm teak accent trim & step inlays
		leatherRough, leatherMetal = 0.60, 0.03
		leatherName = "golfcart_teak_trim"
		metalColor = [3]float64{0.86, 0.88, 0.90} // bright chrome hubcaps & grab rails
		metalRough, metalMetal = 0.14, 0.96
	}

	if cfg.lit {
		if cfg.style == "utility" {
			headlightEmissive = math3d.Vec3{X: 1.55, Y: 1.12, Z: 0.28}
		} else {
			headlightEmissive = math3d.Vec3{X: 1.65, Y: 1.50, Z: 1.12}
		}
		taillightEmissive = math3d.Vec3{X: 1.48, Y: 0.14, Z: 0.10}
	}

	type matSpec struct {
		name     string
		mesh     *mglfcSubmesh
		color    [3]float64
		alpha    float32
		rough    float32
		metal    float32
		emissive math3d.Vec3
	}

	specs := []matSpec{
		{name: "golfcart_body", mesh: mats.body, color: bodyColor, alpha: 1.0, rough: bodyRough, metal: bodyMetal},
		{name: "golfcart_rubber", mesh: mats.rubber, color: rubberColor, alpha: 1.0, rough: rubberRough, metal: rubberMetal},
		{name: "golfcart_metal", mesh: mats.metal, color: metalColor, alpha: 1.0, rough: metalRough, metal: metalMetal},
		{name: "golfcart_seat", mesh: mats.seat, color: seatColor, alpha: 1.0, rough: seatRough, metal: seatMetal},
		{name: "golfcart_glass", mesh: mats.glass, color: glassColor, alpha: 0.55, rough: glassRough, metal: glassMetal},
		{name: leatherName, mesh: mats.leather, color: leatherColor, alpha: 1.0, rough: leatherRough, metal: leatherMetal},
		{name: "golfcart_headlight", mesh: mats.headlight, color: headlightColor, alpha: 1.0, rough: headlightRough, metal: headlightMetal, emissive: headlightEmissive},
		{name: "golfcart_taillight", mesh: mats.taillight, color: taillightColor, alpha: 1.0, rough: taillightRough, metal: taillightMetal, emissive: taillightEmissive},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, s := range specs {
		if len(s.mesh.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		mat := scenemodel.Material{
			Name: s.name,
			BaseColor: math3d.Vec4{
				X: float32(s.color[0]),
				Y: float32(s.color[1]),
				Z: float32(s.color[2]),
				W: s.alpha,
			},
			Roughness: s.rough,
			Metallic:  s.metal,
			Emissive:  s.emissive,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.FaceOutward(s.mesh.positions, s.mesh.normals, s.mesh.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   mat,
		})
		matNames = append(matNames, s.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("golfcart")
	if err := root.AddChild(node); err != nil {
		return nil, mglfcReport{}, fmt.Errorf("gen mesh golfcart: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"golfcart": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "golfcart",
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

	cleanMin := mglfcCleanVec3(bMin)
	cleanMax := mglfcCleanVec3(bMax)

	rep := mglfcReport{
		Style:     cfg.style,
		Width:     mglfcCleanZero(cleanMax[0] - cleanMin[0]),
		Depth:     mglfcCleanZero(cleanMax[2] - cleanMin[2]),
		Height:    mglfcCleanZero(cleanMax[1] - cleanMin[1]),
		Roof:      cfg.roof,
		Lit:       cfg.lit,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: cleanMin,
		BoundsMax: cleanMax,
	}
	return built, rep, nil
}

func mglfcWriteGLB(outPath string, opts mglfcOptions) (mglfcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mglfcReport{}, errors.New("gen mesh golfcart: output path is required")
	}

	built, rep, err := mglfcBuild(opts)
	if err != nil {
		return mglfcReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mglfcReport{}, fmt.Errorf("gen mesh golfcart: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mglfcReport{}, fmt.Errorf("gen mesh golfcart: mkdir: %w", err)
	}
	if err := mglfcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mglfcReport{}, fmt.Errorf("gen mesh golfcart: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Style Builders ---

func mglfcBuildCourse(cfg mglfcNormalizedOpts, rng *mglfcRNG, m *mglfcMaterials) {
	spec := mglfcCartSpec{
		bodyWidth:   1.12,
		wheelTrack:  0.51,
		frontAxleZ:  0.76,
		rearAxleZ:   -0.78,
		wheelR:      0.23,
		wheelW:      0.19,
		floorY:      0.30,
		noseZ:       1.16,
		tailZ:       -1.16,
		roofY:       1.76,
		roofFrontZ:  0.70,
		roofRearZ:   -0.90,
		knobbyTires: false,
		chromeCaps:  false,
	}

	mglfcAddChassisAndWheels(spec, m)
	mglfcAddFrontCowlAndDash(spec, m)
	mglfcAddSteeringAndPedals(spec, m)

	// Under-seat fiberglass body tub and recessed rear golf bag well.
	seatBaseY := spec.floorY + 0.04
	seatTopY := seatBaseY + 0.36
	m.body.addBox([3]float64{0, (seatBaseY + seatTopY) * 0.5, -0.33}, [3]float64{spec.bodyWidth, seatTopY - seatBaseY, 0.90})
	// Side rocker trim along step-in opening.
	for _, sx := range []float64{-1, 1} {
		m.body.addBox([3]float64{sx * (spec.bodyWidth*0.5 - 0.04), spec.floorY + 0.05, 0.16}, [3]float64{0.08, 0.10, 0.72})
	}
	// Recessed rear bag well floor, side cheeks, and low retaining lip.
	wellY := spec.floorY + 0.08
	m.rubber.addBox([3]float64{0, wellY - 0.02, -0.96}, [3]float64{spec.bodyWidth - 0.10, 0.05, 0.38})
	m.body.addBox([3]float64{0, wellY + 0.08, -1.13}, [3]float64{spec.bodyWidth - 0.02, 0.16, 0.06})
	for _, sx := range []float64{-1, 1} {
		m.body.addBox([3]float64{sx * (spec.bodyWidth*0.5 - 0.04), (wellY + seatTopY) * 0.5, -0.96}, [3]float64{0.08, seatTopY - wellY, 0.38})
	}

	// Padded forward-facing vinyl bench seat & backrest.
	mglfcAddBenchSeat(spec.bodyWidth-0.06, seatTopY, -0.18, true, m)

	// Twin strapped leather golf club bags with shafts & clubheads in recessed rear well.
	mglfcAddGolfBagRack(spec, wellY, rng, m)

	// Recessed rear taillights.
	mglfcAddTaillights(spec, wellY+0.09, m)

	if cfg.roof {
		mglfcAddCanopyAndWindshield(spec, seatTopY, false, false, m)
	}
}

func mglfcBuildUtility(cfg mglfcNormalizedOpts, rng *mglfcRNG, m *mglfcMaterials) {
	spec := mglfcCartSpec{
		bodyWidth:   1.16,
		wheelTrack:  0.53,
		frontAxleZ:  0.86,
		rearAxleZ:   -0.84,
		wheelR:      0.26,
		wheelW:      0.22,
		floorY:      0.34,
		noseZ:       1.24,
		tailZ:       -1.36,
		roofY:       1.82,
		roofFrontZ:  0.76,
		roofRearZ:   -0.22,
		knobbyTires: true,
		chromeCaps:  false,
	}

	mglfcAddChassisAndWheels(spec, m)
	mglfcAddFrontCowlAndDash(spec, m)
	mglfcAddSteeringAndPedals(spec, m)

	// Heavy tubular steel front brush-guard / bull-bar.
	guardZ := spec.noseZ + 0.09
	guardBotY := spec.floorY + 0.04
	guardTopY := spec.floorY + 0.46
	m.metal.addCylinder([3]float64{-0.52, guardBotY, guardZ}, [3]float64{0.52, guardBotY, guardZ}, 0.022, 0.022, 10, true, true)
	m.metal.addCylinder([3]float64{-0.48, guardTopY, guardZ - 0.03}, [3]float64{0.48, guardTopY, guardZ - 0.03}, 0.022, 0.022, 10, true, true)
	m.metal.addCylinder([3]float64{-0.50, (guardBotY + guardTopY) * 0.5, guardZ - 0.015}, [3]float64{0.50, (guardBotY + guardTopY) * 0.5, guardZ - 0.015}, 0.016, 0.016, 8, true, true)
	for _, x := range []float64{-0.48, -0.22, 0.22, 0.48} {
		m.metal.addCylinder([3]float64{x, guardBotY, guardZ}, [3]float64{x * 0.96, guardTopY, guardZ - 0.03}, 0.020, 0.020, 10, true, true)
	}
	for _, sx := range []float64{-1, 1} {
		m.metal.addCylinder([3]float64{sx * 0.48, guardBotY, guardZ}, [3]float64{sx * 0.48, guardBotY, spec.noseZ - 0.08}, 0.020, 0.020, 8, true, true)
		m.metal.addCylinder([3]float64{sx * 0.46, guardTopY, guardZ - 0.03}, [3]float64{sx * 0.46, guardTopY, spec.noseZ - 0.14}, 0.018, 0.018, 8, true, true)
	}

	// Compact front cab seat base.
	seatBaseY := spec.floorY + 0.04
	seatTopY := seatBaseY + 0.36
	m.body.addBox([3]float64{0, (seatBaseY + seatTopY) * 0.5, -0.02}, [3]float64{spec.bodyWidth, seatTopY - seatBaseY, 0.56})
	mglfcAddBenchSeat(spec.bodyWidth-0.06, seatTopY, -0.02, true, m)

	// Rear slatted timber & steel cargo dump bed.
	bedY := spec.floorY + 0.34
	bedFrontZ := -0.34
	bedRearZ := -1.32
	bedLen := bedFrontZ - bedRearZ
	bedMidZ := (bedFrontZ + bedRearZ) * 0.5
	bedW := spec.bodyWidth + 0.04
	bedWallH := 0.30

	// Steel subframe and hydraulic tilt cylinder beneath dump bed.
	m.metal.addBox([3]float64{0, bedY - 0.04, bedMidZ}, [3]float64{bedW - 0.08, 0.05, bedLen - 0.04})
	m.metal.addCylinder([3]float64{0, spec.floorY + 0.02, -0.62}, [3]float64{0, bedY - 0.05, -0.82}, 0.034, 0.026, 12, true, true)
	// Rear tow hitch receiver.
	m.metal.addBox([3]float64{0, spec.floorY - 0.02, spec.tailZ - 0.03}, [3]float64{0.08, 0.08, 0.12})

	// Timber floor planks.
	plankCount := 6
	plankW := (bedW - 0.10) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		px := -(bedW-0.10)*0.5 + plankW*(float64(i)+0.5)
		m.leather.addBox([3]float64{px, bedY, bedMidZ}, [3]float64{plankW - 0.012, 0.035, bedLen - 0.04})
	}
	// Steel perimeter rails and vertical corner/mid stakes.
	for _, sx := range []float64{-1, 1} {
		wx := sx * (bedW*0.5 - 0.025)
		for _, sz := range []float64{bedFrontZ - 0.03, bedMidZ, bedRearZ + 0.03} {
			m.metal.addBox([3]float64{wx, bedY + bedWallH*0.5, sz}, [3]float64{0.04, bedWallH, 0.04})
		}
		// Side horizontal timber slats (2 tiers).
		for _, sy := range []float64{bedY + 0.10, bedY + 0.23} {
			m.leather.addBox([3]float64{wx, sy, bedMidZ}, [3]float64{0.026, 0.09, bedLen - 0.06})
		}
		// Top steel lip rail.
		m.metal.addBox([3]float64{wx, bedY + bedWallH, bedMidZ}, [3]float64{0.045, 0.028, bedLen})
	}
	// Front headboard & rear hinged tailgate slats.
	for _, bz := range []float64{bedFrontZ - 0.02, bedRearZ + 0.02} {
		for _, sy := range []float64{bedY + 0.10, bedY + 0.23} {
			m.leather.addBox([3]float64{0, sy, bz}, [3]float64{bedW - 0.08, 0.09, 0.028})
		}
		m.metal.addBox([3]float64{0, bedY + bedWallH, bz}, [3]float64{bedW, 0.028, 0.04})
	}

	// Small toolbox strapped inside the cargo bed for visual richness.
	tbOffX := (rng.float64() - 0.5) * 0.16
	m.rubber.addBox([3]float64{-0.22 + tbOffX, bedY + 0.11, bedFrontZ - 0.22}, [3]float64{0.38, 0.18, 0.22})
	m.metal.addBox([3]float64{-0.22 + tbOffX, bedY + 0.21, bedFrontZ - 0.22}, [3]float64{0.14, 0.025, 0.03})

	// Rear taillights mounted under dump bed rear lip.
	mglfcAddTaillights(spec, bedY-0.08, m)

	if cfg.roof {
		mglfcAddCanopyAndWindshield(spec, seatTopY, false, true, m)
	}
}

func mglfcBuildShuttle(cfg mglfcNormalizedOpts, _ *mglfcRNG, m *mglfcMaterials) {
	spec := mglfcCartSpec{
		bodyWidth:   1.16,
		wheelTrack:  0.53,
		frontAxleZ:  1.02,
		rearAxleZ:   -0.96,
		wheelR:      0.24,
		wheelW:      0.19,
		floorY:      0.32,
		noseZ:       1.44,
		tailZ:       -1.48,
		roofY:       1.84,
		roofFrontZ:  0.96,
		roofRearZ:   -1.26,
		knobbyTires: false,
		chromeCaps:  true,
	}

	mglfcAddChassisAndWheels(spec, m)
	mglfcAddFrontCowlAndDash(spec, m)
	mglfcAddSteeringAndPedals(spec, m)

	// Extended under-seat fiberglass body tub supporting back-to-back benches.
	seatBaseY := spec.floorY + 0.04
	seatTopY := seatBaseY + 0.37
	m.body.addBox([3]float64{0, (seatBaseY + seatTopY) * 0.5, -0.36}, [3]float64{spec.bodyWidth, seatTopY - seatBaseY, 1.48})
	// Side step rocker trims with teak inlay strips.
	for _, sx := range []float64{-1, 1} {
		m.body.addBox([3]float64{sx * (spec.bodyWidth*0.5 - 0.04), spec.floorY + 0.05, 0.38}, [3]float64{0.08, 0.10, 0.72})
		m.leather.addBox([3]float64{sx * (spec.bodyWidth*0.5 - 0.04), spec.floorY + 0.105, 0.38}, [3]float64{0.05, 0.015, 0.64})
	}

	// Forward-facing front bench seat.
	mglfcAddBenchSeat(spec.bodyWidth-0.06, seatTopY, 0.02, true, m)
	// Rear-facing passenger bench seat (back-to-back).
	mglfcAddBenchSeat(spec.bodyWidth-0.06, seatTopY, -0.78, false, m)

	// Rear flip-down passenger footrest / step deck with teak slats & safety grab rails.
	stepY := spec.floorY + 0.04
	m.metal.addBox([3]float64{0, stepY, -1.26}, [3]float64{spec.bodyWidth - 0.06, 0.04, 0.38})
	for i := 0; i < 4; i++ {
		sz := -1.14 - float64(i)*0.08
		m.leather.addBox([3]float64{0, stepY + 0.025, sz}, [3]float64{spec.bodyWidth - 0.16, 0.016, 0.055})
	}
	// Chrome rear wrap-around safety grab bar behind rear bench.
	railY := seatTopY + 0.24
	for _, sx := range []float64{-1, 1} {
		x := sx * (spec.bodyWidth*0.5 - 0.05)
		m.metal.addCylinder([3]float64{x, stepY + 0.02, -1.40}, [3]float64{x, railY, -1.40}, 0.016, 0.016, 10, true, true)
		m.metal.addCylinder([3]float64{x, railY, -1.40}, [3]float64{x, railY, -0.78}, 0.016, 0.016, 10, true, true)
		m.metal.addCylinder([3]float64{x, seatTopY + 0.02, -0.78}, [3]float64{x, railY, -0.78}, 0.016, 0.016, 10, true, true)
	}
	m.metal.addCylinder([3]float64{-(spec.bodyWidth*0.5 - 0.05), railY, -1.40}, [3]float64{spec.bodyWidth*0.5 - 0.05, railY, -1.40}, 0.016, 0.016, 10, true, true)

	// Rear taillights on body corners.
	mglfcAddTaillights(spec, seatTopY-0.10, m)

	if cfg.roof {
		mglfcAddCanopyAndWindshield(spec, seatTopY, true, false, m)
	}
}

// --- Shared Component Builders ---

func mglfcAddChassisAndWheels(spec mglfcCartSpec, m *mglfcMaterials) {
	// Main longitudinal steel chassis frame rails.
	frameLen := spec.noseZ - spec.tailZ - 0.16
	frameMidZ := (spec.noseZ + spec.tailZ) * 0.5
	for _, sx := range []float64{-1, 1} {
		m.metal.addBox([3]float64{sx * 0.30, spec.floorY - 0.05, frameMidZ}, [3]float64{0.06, 0.06, frameLen})
	}
	// Crossmembers & axles.
	for _, az := range []float64{spec.frontAxleZ, spec.rearAxleZ} {
		m.metal.addCylinder(
			[3]float64{-spec.wheelTrack, spec.wheelR, az},
			[3]float64{spec.wheelTrack, spec.wheelR, az},
			0.028, 0.028, 10, true, true,
		)
		// Suspension struts linking axle to frame rails.
		for _, sx := range []float64{-1, 1} {
			m.metal.addCylinder(
				[3]float64{sx * 0.34, spec.wheelR, az},
				[3]float64{sx * 0.30, spec.floorY - 0.02, az},
				0.022, 0.022, 8, true, true,
			)
		}
	}

	// Molded rubber floorboard & ribbed footwell mat.
	m.rubber.addBox([3]float64{0, spec.floorY, frameMidZ + 0.04}, [3]float64{spec.bodyWidth - 0.04, 0.045, frameLen - 0.06})
	for i := -3; i <= 3; i++ {
		m.rubber.addBox([3]float64{float64(i) * 0.11, spec.floorY + 0.028, spec.frontAxleZ - 0.38}, [3]float64{0.03, 0.012, 0.52})
	}

	// Front & rear molded rubber bumpers.
	m.rubber.addBox([3]float64{0, spec.floorY + 0.03, spec.noseZ + 0.03}, [3]float64{spec.bodyWidth + 0.02, 0.09, 0.08})
	m.rubber.addBox([3]float64{0, spec.floorY + 0.03, spec.tailZ - 0.02}, [3]float64{spec.bodyWidth + 0.02, 0.09, 0.08})

	// Four wheels grounded cleanly at Y = 0, plus molded wheel-well fender arches.
	for _, az := range []float64{spec.frontAxleZ, spec.rearAxleZ} {
		for _, sx := range []float64{-1, 1} {
			mglfcAddWheel(sx*spec.wheelTrack, spec.wheelR, az, spec.wheelR, spec.wheelW, sx > 0, spec.knobbyTires, spec.chromeCaps, m)
			// Molded rubber fender flare above wheel.
			fenderY := spec.wheelR*2 + 0.055
			fenderX := sx * (spec.wheelTrack + 0.01)
			m.rubber.addBox([3]float64{fenderX, fenderY, az}, [3]float64{spec.wheelW + 0.04, 0.035, spec.wheelR * 1.45})
			// Angled front/rear fender aprons.
			m.rubber.addOrientedBox(
				[3]float64{fenderX, fenderY - 0.055, az + spec.wheelR*0.85},
				[3]float64{1, 0, 0}, [3]float64{0, 0.78, 0.62}, [3]float64{0, -0.62, 0.78},
				[3]float64{spec.wheelW + 0.04, 0.03, 0.16},
			)
			m.rubber.addOrientedBox(
				[3]float64{fenderX, fenderY - 0.055, az - spec.wheelR*0.85},
				[3]float64{1, 0, 0}, [3]float64{0, 0.78, -0.62}, [3]float64{0, 0.62, 0.78},
				[3]float64{spec.wheelW + 0.04, 0.03, 0.16},
			)
		}
	}
}

func mglfcAddWheel(cx, cy, cz, radius, width float64, rightSide, knobby, chromeCap bool, m *mglfcMaterials) {
	halfW := width * 0.5
	innerX := cx - halfW
	outerX := cx + halfW
	if !rightSide {
		innerX, outerX = outerX, innerX
	}

	// Main tire cylinder (outer tread barrel).
	tireR := radius
	if knobby {
		tireR = radius - 0.014
	}
	m.rubber.addCylinder(
		[3]float64{cx - halfW, cy, cz},
		[3]float64{cx + halfW, cy, cz},
		tireR, tireR, 20, true, true,
	)

	// Rounded sidewall torus beads on both faces.
	sidewallMinor := width * 0.18
	sidewallMajor := tireR - sidewallMinor*0.65
	for _, sx := range []float64{-1, 1} {
		m.rubber.addTorus([3]float64{cx + sx*(halfW-sidewallMinor*0.5), cy, cz}, [3]float64{1, 0, 0}, sidewallMajor, sidewallMinor, 20, 8)
	}

	// Optional off-road knobby tread lugs (ensuring bottom-most lugs touch Y = 0 cleanly).
	if knobby {
		lugCount := 14
		lugH := 0.014
		for i := 0; i < lugCount; i++ {
			ang := float64(i) * (2 * math.Pi / float64(lugCount))
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := [3]float64{0, sa, ca}
			tanDir := [3]float64{0, ca, -sa}
			pos := [3]float64{cx, cy + sa*(tireR+lugH*0.5), cz + ca*(tireR+lugH*0.5)}
			m.rubber.addOrientedBox(pos, [3]float64{1, 0, 0}, radDir, tanDir, [3]float64{width * 0.86, lugH, 0.038})
		}
	}

	// Brushed alloy wheel rim & 5 spokes.
	rimR := radius * 0.56
	rimSign := 1.0
	if !rightSide {
		rimSign = -1.0
	}
	m.metal.addCylinder(
		[3]float64{outerX - rimSign*0.025, cy, cz},
		[3]float64{outerX + rimSign*0.008, cy, cz},
		rimR, rimR*0.95, 16, true, true,
	)
	// Center hub cap.
	hubR := rimR * 0.34
	if chromeCap {
		hubR = rimR * 0.72
		m.metal.addCylinder(
			[3]float64{outerX, cy, cz},
			[3]float64{outerX + rimSign*0.032, cy, cz},
			hubR, hubR*0.65, 16, true, true,
		)
	} else {
		m.metal.addCylinder(
			[3]float64{outerX, cy, cz},
			[3]float64{outerX + rimSign*0.022, cy, cz},
			hubR, hubR*0.85, 12, true, true,
		)
		// 5 radial wheel spokes.
		for i := 0; i < 5; i++ {
			ang := float64(i) * (2 * math.Pi / 5.0)
			p0 := [3]float64{outerX + rimSign*0.008, cy, cz}
			p1 := [3]float64{outerX + rimSign*0.004, cy + math.Sin(ang)*rimR*0.90, cz + math.Cos(ang)*rimR*0.90}
			m.metal.addBeam(p0, p1, 0.024, 0.016)
		}
	}
	_ = innerX
}

func mglfcAddFrontCowlAndDash(spec mglfcCartSpec, m *mglfcMaterials) {
	cowlRearZ := spec.frontAxleZ - 0.18
	cowlFrontZ := spec.noseZ
	cowlMidZ := (cowlRearZ + cowlFrontZ) * 0.5
	cowlLen := cowlFrontZ - cowlRearZ
	cowlBotY := spec.floorY + 0.04
	cowlTopY := spec.floorY + 0.58

	// Lower front body apron.
	m.body.addBox([3]float64{0, cowlBotY + 0.16, cowlMidZ}, [3]float64{spec.bodyWidth, 0.32, cowlLen})

	// Sloped fiberglass hood top (tapered forward wedge).
	m.body.addBox([3]float64{0, cowlTopY - 0.11, cowlRearZ + cowlLen*0.28}, [3]float64{spec.bodyWidth - 0.02, 0.22, cowlLen * 0.56})
	m.body.addOrientedBox(
		[3]float64{0, cowlTopY - 0.16, cowlFrontZ - cowlLen*0.24},
		[3]float64{1, 0, 0}, [3]float64{0, 0.94, 0.34}, [3]float64{0, -0.34, 0.94},
		[3]float64{spec.bodyWidth - 0.04, 0.14, cowlLen * 0.56},
	)

	// Front grille intake slats.
	for i := 0; i < 4; i++ {
		gy := cowlBotY + 0.10 + float64(i)*0.045
		m.rubber.addBox([3]float64{0, gy, cowlFrontZ + 0.008}, [3]float64{0.46, 0.022, 0.024})
	}

	// Headlights with metallic bezels.
	hlY := cowlBotY + 0.25
	for _, sx := range []float64{-1, 1} {
		hx := sx * (spec.bodyWidth*0.5 - 0.17)
		m.metal.addBox([3]float64{hx, hlY, cowlFrontZ + 0.004}, [3]float64{0.19, 0.11, 0.032})
		m.headlight.addBox([3]float64{hx, hlY, cowlFrontZ + 0.016}, [3]float64{0.15, 0.075, 0.022})
	}

	// Molded dark rubber inner dashboard console with gauge pod & cupholders.
	dashZ := cowlRearZ - 0.03
	m.rubber.addBox([3]float64{0, cowlTopY - 0.06, dashZ}, [3]float64{spec.bodyWidth - 0.08, 0.14, 0.14})
	// Center instrument bezel.
	m.metal.addBox([3]float64{0, cowlTopY - 0.04, dashZ - 0.065}, [3]float64{0.24, 0.07, 0.025})
	// Twin recessed cupholder rings on dash wings.
	for _, sx := range []float64{-1, 1} {
		m.metal.addCylinder(
			[3]float64{sx * 0.38, cowlTopY + 0.005, dashZ},
			[3]float64{sx * 0.38, cowlTopY + 0.02, dashZ},
			0.042, 0.042, 12, false, true,
		)
	}
}

func mglfcAddSteeringAndPedals(spec mglfcCartSpec, m *mglfcMaterials) {
	// Driver sits on left (-X) side.
	steerX := -0.26
	colBase := [3]float64{steerX, spec.floorY + 0.02, spec.frontAxleZ - 0.22}
	colTop := [3]float64{steerX, spec.floorY + 0.68, spec.frontAxleZ - 0.44}

	// Angled steering column shaft + rubber boot.
	m.rubber.addCylinder(colBase, mglfcLerp3(colBase, colTop, 0.18), 0.048, 0.034, 12, true, true)
	m.metal.addCylinder(colBase, colTop, 0.024, 0.022, 12, true, true)

	// Steering wheel rim torus + hub + 3 spokes.
	colAxis := mglfcNorm3(mglfcSub3(colTop, colBase))
	m.rubber.addTorus(colTop, colAxis, 0.155, 0.018, 20, 8)
	m.rubber.addCylinder(mglfcAdd3(colTop, mglfcScale3(colAxis, -0.02)), mglfcAdd3(colTop, mglfcScale3(colAxis, 0.025)), 0.044, 0.038, 12, true, true)
	u, v := mglfcOrthoBasis(colAxis)
	for i := 0; i < 3; i++ {
		ang := float64(i)*(2*math.Pi/3.0) + math.Pi*0.5
		dir := mglfcAdd3(mglfcScale3(u, math.Cos(ang)), mglfcScale3(v, math.Sin(ang)))
		p1 := mglfcAdd3(colTop, mglfcScale3(dir, 0.145))
		m.metal.addBeam(colTop, p1, 0.022, 0.014)
	}

	// Accelerator and brake pedals on driver footwell.
	pedalZ := spec.frontAxleZ - 0.20
	for i, px := range []float64{steerX - 0.08, steerX + 0.09} {
		w := 0.08
		if i == 0 {
			w = 0.11 // wider brake pedal
		}
		m.metal.addCylinder([3]float64{px, spec.floorY + 0.02, pedalZ}, [3]float64{px, spec.floorY + 0.12, pedalZ - 0.06}, 0.010, 0.010, 8, true, true)
		m.rubber.addOrientedBox(
			[3]float64{px, spec.floorY + 0.13, pedalZ - 0.07},
			[3]float64{1, 0, 0}, [3]float64{0, 0.72, -0.69}, [3]float64{0, 0.69, 0.72},
			[3]float64{w, 0.02, 0.11},
		)
	}
}

func mglfcAddBenchSeat(seatW, baseY, centerZ float64, faceForward bool, m *mglfcMaterials) {
	dir := 1.0
	if !faceForward {
		dir = -1.0
	}

	// Thick padded bench cushion.
	m.seat.addBox([3]float64{0, baseY + 0.065, centerZ}, [3]float64{seatW, 0.13, 0.44})
	// Rounded front bolster roll.
	m.seat.addCylinder(
		[3]float64{-seatW * 0.48, baseY + 0.065, centerZ + dir*0.21},
		[3]float64{seatW * 0.48, baseY + 0.065, centerZ + dir*0.21},
		0.062, 0.062, 12, true, true,
	)

	// Angled backrest cushion & twin metal backrest support posts.
	backZ := centerZ - dir*0.22
	backY := baseY + 0.34
	m.seat.addOrientedBox(
		[3]float64{0, backY, backZ},
		[3]float64{1, 0, 0},
		[3]float64{0, 0.98, -dir * 0.18},
		[3]float64{0, dir * 0.18, 0.98},
		[3]float64{seatW - 0.04, 0.32, 0.11},
	)
	for _, sx := range []float64{-0.30, 0.30} {
		m.metal.addCylinder(
			[3]float64{sx, baseY + 0.04, backZ - dir*0.04},
			[3]float64{sx, backY + 0.06, backZ - dir*0.05},
			0.016, 0.016, 8, true, true,
		)
	}

	// Curved tubular hip-restraint armrests on left & right sides.
	for _, sx := range []float64{-1, 1} {
		ax := sx * (seatW*0.5 + 0.01)
		p0 := [3]float64{ax, baseY + 0.04, centerZ + dir*0.16}
		p1 := [3]float64{ax, baseY + 0.21, centerZ + dir*0.10}
		p2 := [3]float64{ax, baseY + 0.21, centerZ - dir*0.18}
		p3 := [3]float64{ax, baseY + 0.04, centerZ - dir*0.18}
		m.metal.addCylinder(p0, p1, 0.014, 0.014, 8, true, true)
		m.metal.addCylinder(p1, p2, 0.014, 0.014, 8, true, true)
		m.metal.addCylinder(p2, p3, 0.014, 0.014, 8, true, true)
	}
}

func mglfcAddGolfBagRack(spec mglfcCartSpec, wellY float64, rng *mglfcRNG, m *mglfcMaterials) {
	// Tubular rear bag rack bar & strap buckle rail.
	rackY := wellY + 0.56
	rackZ := -0.78
	for _, sx := range []float64{-1, 1} {
		m.metal.addCylinder(
			[3]float64{sx * 0.44, wellY, rackZ + 0.04},
			[3]float64{sx * 0.44, rackY, rackZ},
			0.016, 0.016, 8, true, true,
		)
	}
	m.metal.addCylinder([3]float64{-0.46, rackY, rackZ}, [3]float64{0.46, rackY, rackZ}, 0.016, 0.016, 10, true, true)

	// Twin angled leather golf club bags with zippered pockets, straps, and clubs.
	for _, sx := range []float64{-1, 1} {
		bx := sx * 0.22
		bagBase := [3]float64{bx, wellY + 0.01, -0.96}
		bagTop := [3]float64{bx, wellY + 0.78, -0.84}

		// Main leather cylindrical bag body + top collar.
		m.leather.addCylinder(bagBase, bagTop, 0.115, 0.125, 14, true, true)
		m.rubber.addCylinder(mglfcLerp3(bagBase, bagTop, 0.92), bagTop, 0.130, 0.130, 14, true, true)
		// Rear zippered accessory pocket.
		pocketMid := mglfcLerp3(bagBase, bagTop, 0.42)
		pocketMid[2] -= 0.11
		m.leather.addBox(pocketMid, [3]float64{0.13, 0.28, 0.07})
		// Retention strap wrapping bag to rack.
		strapPos := mglfcLerp3(bagBase, bagTop, 0.68)
		m.rubber.addTorus(strapPos, mglfcNorm3(mglfcSub3(bagTop, bagBase)), 0.128, 0.014, 14, 6)

		// 5 golf clubs (drivers & irons) protruding from bag top with seed-varied angles.
		for c := 0; c < 5; c++ {
			ang := float64(c)*1.25 + rng.float64()*0.35
			ox := math.Cos(ang) * 0.055
			oz := math.Sin(ang) * 0.055
			clubLen := 0.24 + float64(c%3)*0.055 + rng.float64()*0.025
			c0 := [3]float64{bagTop[0] + ox, bagTop[1] - 0.04, bagTop[2] + oz}
			c1 := [3]float64{bagTop[0] + ox*1.55, bagTop[1] + clubLen, bagTop[2] + oz*1.55 + 0.03}
			m.metal.addCylinder(c0, c1, 0.008, 0.007, 6, true, true)
			if c == 0 {
				// Oversized driver head.
				m.rubber.addBox([3]float64{c1[0] + sx*0.025, c1[1], c1[2]}, [3]float64{0.075, 0.052, 0.062})
			} else {
				// Angled iron clubhead.
				m.metal.addBox([3]float64{c1[0] + sx*0.022, c1[1], c1[2]}, [3]float64{0.055, 0.032, 0.018})
			}
		}
	}
}

func mglfcAddTaillights(spec mglfcCartSpec, y float64, m *mglfcMaterials) {
	z := spec.tailZ - 0.006
	for _, sx := range []float64{-1, 1} {
		tx := sx * (spec.bodyWidth*0.5 - 0.14)
		m.rubber.addBox([3]float64{tx, y, z + 0.012}, [3]float64{0.15, 0.08, 0.024})
		m.taillight.addBox([3]float64{tx, y, z}, [3]float64{0.12, 0.055, 0.020})
	}
}

func mglfcAddCanopyAndWindshield(spec mglfcCartSpec, seatTopY float64, extendedMidStruts, utilityBeacon bool, m *mglfcMaterials) {
	roofW := spec.bodyWidth + 0.06
	roofLen := spec.roofFrontZ - spec.roofRearZ
	roofMidZ := (spec.roofFrontZ + spec.roofRearZ) * 0.5
	strutX := spec.bodyWidth*0.5 - 0.05

	// Front A-pillar struts rising from cowl to front canopy corners.
	cowlTopY := spec.floorY + 0.52
	frontBaseZ := spec.frontAxleZ - 0.10
	for _, sx := range []float64{-1, 1} {
		m.metal.addCylinder(
			[3]float64{sx * strutX, cowlTopY, frontBaseZ},
			[3]float64{sx * strutX, spec.roofY - 0.04, spec.roofFrontZ - 0.10},
			0.018, 0.018, 10, true, true,
		)
	}

	// Rear C-pillar struts rising from rear body/seat deck to rear canopy corners.
	rearBaseZ := spec.roofRearZ + 0.12
	for _, sx := range []float64{-1, 1} {
		m.metal.addCylinder(
			[3]float64{sx * strutX, seatTopY - 0.02, rearBaseZ},
			[3]float64{sx * strutX, spec.roofY - 0.04, spec.roofRearZ + 0.12},
			0.018, 0.018, 10, true, true,
		)
	}

	// Optional center B-pillar struts for extended 4-seater shuttle canopy.
	if extendedMidStruts {
		midZ := (frontBaseZ + rearBaseZ) * 0.5
		for _, sx := range []float64{-1, 1} {
			m.metal.addCylinder(
				[3]float64{sx * strutX, seatTopY - 0.02, midZ},
				[3]float64{sx * strutX, spec.roofY - 0.04, midZ},
				0.018, 0.018, 10, true, true,
			)
		}
	}

	// Contoured fiberglass canopy roof shell with perimeter drip lip.
	m.body.addBox([3]float64{0, spec.roofY, roofMidZ}, [3]float64{roofW, 0.055, roofLen})
	m.body.addBox([3]float64{0, spec.roofY + 0.032, roofMidZ}, [3]float64{roofW - 0.14, 0.025, roofLen - 0.14})
	// Perimeter rubber rain-gutter trim.
	for _, sx := range []float64{-1, 1} {
		m.rubber.addBox([3]float64{sx * (roofW*0.5 + 0.005), spec.roofY - 0.015, roofMidZ}, [3]float64{0.022, 0.032, roofLen + 0.01})
	}

	// Tinted acrylic split windshield (lower + upper panes with center horizontal hinge).
	wsBotY := cowlTopY + 0.05
	wsTopY := spec.roofY - 0.08
	wsMidY := (wsBotY + wsTopY) * 0.5
	wsBotZ := frontBaseZ + 0.01
	wsTopZ := spec.roofFrontZ - 0.09
	wsMidZ := (wsBotZ + wsTopZ) * 0.5
	wsW := spec.bodyWidth - 0.14
	wsDir := mglfcNorm3([3]float64{0, wsTopY - wsBotY, wsTopZ - wsBotZ})
	wsFwd := mglfcNorm3(mglfcCross3([3]float64{1, 0, 0}, wsDir))
	paneH := mglfcLen3([3]float64{0, wsTopY - wsBotY, wsTopZ - wsBotZ})*0.5 - 0.016

	// Lower windshield pane.
	m.glass.addOrientedBox(
		[3]float64{0, (wsBotY + wsMidY) * 0.5, (wsBotZ + wsMidZ) * 0.5},
		[3]float64{1, 0, 0}, wsDir, wsFwd,
		[3]float64{wsW, paneH, 0.012},
	)
	// Upper windshield pane.
	m.glass.addOrientedBox(
		[3]float64{0, (wsMidY + wsTopY) * 0.5, (wsMidZ + wsTopZ) * 0.5},
		[3]float64{1, 0, 0}, wsDir, wsFwd,
		[3]float64{wsW, paneH, 0.012},
	)
	// Horizontal rubber split-hinge bar.
	m.rubber.addOrientedBox(
		[3]float64{0, wsMidY, wsMidZ},
		[3]float64{1, 0, 0}, wsDir, wsFwd,
		[3]float64{wsW + 0.02, 0.026, 0.022},
	)

	// Optional utility roof warning beacon light.
	if utilityBeacon {
		beaconBaseY := spec.roofY + 0.045
		m.metal.addCylinder(
			[3]float64{0, beaconBaseY, roofMidZ + 0.08},
			[3]float64{0, beaconBaseY + 0.035, roofMidZ + 0.08},
			0.075, 0.068, 14, true, true,
		)
		m.headlight.addCylinder(
			[3]float64{0, beaconBaseY + 0.035, roofMidZ + 0.08},
			[3]float64{0, beaconBaseY + 0.135, roofMidZ + 0.08},
			0.060, 0.044, 14, true, true,
		)
	}
}

// --- Submesh Geometry Helpers ---

type mglfcSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mglfcSubmesh) addTri(a, b, c [3]float64, uva, uvb, uvc [2]float64) {
	ab := mglfcSub3(b, a)
	ac := mglfcSub3(c, a)
	n := mglfcCross3(ab, ac)
	l := mglfcLen3(n)
	if l < 1e-12 {
		return
	}
	n = [3]float64{n[0] / l, n[1] / l, n[2] / l}
	nf := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}

	base := uint32(len(s.positions))
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])},
		math3d.Vec3{X: float32(b[0]), Y: float32(b[1]), Z: float32(b[2])},
		math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])},
	)
	s.normals = append(s.normals, nf, nf, nf)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(uva[0]), Y: float32(uva[1])},
		math3d.Vec2{X: float32(uvb[0]), Y: float32(uvb[1])},
		math3d.Vec2{X: float32(uvc[0]), Y: float32(uvc[1])},
	)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mglfcSubmesh) addQuad(a, b, c, d [3]float64, uva, uvb, uvc, uvd [2]float64) {
	s.addTri(a, b, c, uva, uvb, uvc)
	s.addTri(a, c, d, uva, uvc, uvd)
}

func (s *mglfcSubmesh) addBox(center, size [3]float64) {
	s.addOrientedBox(center, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, size)
}

func (s *mglfcSubmesh) addOrientedBox(center, right, up, fwd, size [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	r := mglfcNorm3(right)
	u := mglfcNorm3(up)
	f := mglfcNorm3(fwd)

	corner := func(sx, sy, sz float64) [3]float64 {
		return [3]float64{
			center[0] + r[0]*hx*sx + u[0]*hy*sy + f[0]*hz*sz,
			center[1] + r[1]*hx*sx + u[1]*hy*sy + f[1]*hz*sz,
			center[2] + r[2]*hx*sx + u[2]*hy*sy + f[2]*hz*sz,
		}
	}

	c000 := corner(-1, -1, -1)
	c100 := corner(1, -1, -1)
	c110 := corner(1, 1, -1)
	c010 := corner(-1, 1, -1)
	c001 := corner(-1, -1, 1)
	c101 := corner(1, -1, 1)
	c111 := corner(1, 1, 1)
	c011 := corner(-1, 1, 1)

	uv00, uv10, uv11, uv01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	s.addQuad(c001, c101, c111, c011, uv00, uv10, uv11, uv01) // +Z
	s.addQuad(c100, c000, c010, c110, uv00, uv10, uv11, uv01) // -Z
	s.addQuad(c101, c100, c110, c111, uv00, uv10, uv11, uv01) // +X
	s.addQuad(c000, c001, c011, c010, uv00, uv10, uv11, uv01) // -X
	s.addQuad(c011, c111, c110, c010, uv00, uv10, uv11, uv01) // +Y
	s.addQuad(c000, c100, c101, c001, uv00, uv10, uv11, uv01) // -Y
}

func (s *mglfcSubmesh) addBeam(p0, p1 [3]float64, w, h float64) {
	diff := mglfcSub3(p1, p0)
	length := mglfcLen3(diff)
	if length < 1e-9 {
		return
	}
	dir := [3]float64{diff[0] / length, diff[1] / length, diff[2] / length}
	u, v := mglfcOrthoBasis(dir)
	mid := mglfcLerp3(p0, p1, 0.5)
	s.addOrientedBox(mid, u, dir, v, [3]float64{w, length, h})
}

func (s *mglfcSubmesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 4 {
		segs = 4
	}
	diff := mglfcSub3(p1, p0)
	length := mglfcLen3(diff)
	if length < 1e-9 {
		return
	}
	ax := [3]float64{diff[0] / length, diff[1] / length, diff[2] / length}
	u, v := mglfcOrthoBasis(ax)

	ringPt := func(base [3]float64, r float64, idx int) [3]float64 {
		ang := float64(idx%segs) * (2 * math.Pi / float64(segs))
		ca, sa := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			base[0] + (u[0]*ca+v[0]*sa)*r,
			base[1] + (u[1]*ca+v[1]*sa)*r,
			base[2] + (u[2]*ca+v[2]*sa)*r,
		}
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		a := ringPt(p0, r0, i)
		b := ringPt(p0, r0, i+1)
		c := ringPt(p1, r1, i+1)
		d := ringPt(p1, r1, i)
		s.addQuad(a, b, c, d, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		if cap0 && r0 > 1e-9 {
			s.addTri(p0, b, a, [2]float64{0.5, 0.5}, [2]float64{u1, 0}, [2]float64{u0, 0})
		}
		if cap1 && r1 > 1e-9 {
			s.addTri(p1, d, c, [2]float64{0.5, 0.5}, [2]float64{u0, 1}, [2]float64{u1, 1})
		}
	}
}

func (s *mglfcSubmesh) addTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	ax := mglfcNorm3(axis)
	u, v := mglfcOrthoBasis(ax)

	pt := func(i, j int) [3]float64 {
		theta := float64(i%majorSegs) * (2 * math.Pi / float64(majorSegs))
		phi := float64(j%minorSegs) * (2 * math.Pi / float64(minorSegs))
		ct, st := math.Cos(theta), math.Sin(theta)
		cp, sp := math.Cos(phi), math.Sin(phi)
		rad := [3]float64{u[0]*ct + v[0]*st, u[1]*ct + v[1]*st, u[2]*ct + v[2]*st}
		r := majorR + minorR*cp
		return [3]float64{
			center[0] + rad[0]*r + ax[0]*(minorR*sp),
			center[1] + rad[1]*r + ax[1]*(minorR*sp),
			center[2] + rad[2]*r + ax[2]*(minorR*sp),
		}
	}

	for i := 0; i < majorSegs; i++ {
		u0 := float64(i) / float64(majorSegs)
		u1 := float64(i+1) / float64(majorSegs)
		for j := 0; j < minorSegs; j++ {
			v0 := float64(j) / float64(minorSegs)
			v1 := float64(j+1) / float64(minorSegs)
			s.addQuad(
				pt(i, j), pt(i+1, j), pt(i+1, j+1), pt(i, j+1),
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1},
			)
		}
	}
}

// --- Math, Bounds, PRNG, and IO Utilities ---

func mglfcComputeBounds(subs []*mglfcSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range subs {
		for _, v := range sub.positions {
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
	return bMin, bMax
}

func mglfcAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mglfcSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mglfcScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mglfcLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mglfcCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mglfcLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mglfcNorm3(a [3]float64) [3]float64 {
	l := mglfcLen3(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mglfcOrthoBasis(axis [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(axis[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := mglfcNorm3(mglfcCross3(ref, axis))
	v := mglfcNorm3(mglfcCross3(axis, u))
	return u, v
}

type mglfcRNG struct {
	state uint64
}

func mglfcNewRNG(seed int64) *mglfcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mglfcRNG{state: s}
}

func (r *mglfcRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mglfcRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mglfcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mglfcCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mglfcCleanZero(v[0]), mglfcCleanZero(v[1]), mglfcCleanZero(v[2])}
}

func mglfcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshgolfcart-*.tmp")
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
