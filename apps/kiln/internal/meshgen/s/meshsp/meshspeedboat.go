package meshsp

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

const (
	mspbtDefaultStyle = "runabout"
	mspbtDefaultLit   = true
	mspbtDefaultSeed  = int64(1)

	mspbtMinWidth   = 1.2
	mspbtMaxWidth   = 5.0
	mspbtMinDepth   = 3.0
	mspbtMaxDepth   = 16.0
	mspbtMinHeight  = 0.9
	mspbtMaxHeight  = 4.5
	mspbtMinEngines = 1
	mspbtMaxEngines = 3
)

var MeshspeedboatCommand = &clikit.Command{
	Name:    "meshspeedboat",
	Summary: "Generate procedural speedboat GLBs (runabout, racer, patrol)",
	Define:  mspbtDefine,
}

type mspbtOptions struct {
	Style   string
	Width   float64
	Depth   float64
	Height  float64
	Engines int
	Lit     bool
	Seed    int64
}

type mspbtReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Engines     int        `json:"engines"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mspbtResult struct {
	clikit.Result
	mspbtReport
}

func mspbtStyleDefaults(style string) (width, depth, height float64, engines int) {
	switch style {
	case "racer":
		return 2.40, 10.20, 1.65, 2
	case "patrol":
		return 2.85, 8.40, 2.75, 2
	default: // runabout
		return 2.25, 7.40, 1.45, 1
	}
}

func mspbtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		engines int
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mspbtDefaultStyle, "speedboat `style`: runabout, racer, or patrol; kiln gen mesh patrolboat is the full version of patrol")
	fs.Float64Var(&width, "width", 0, "hull beam `width` in meters (0 = style default, or 1.2..5.0)")
	fs.Float64Var(&depth, "depth", 0, "overall hull `depth` length in meters (0 = style default, or 3.0..16.0)")
	fs.Float64Var(&height, "height", 0, "overall speedboat `height` in meters (0 = style default, or 0.9..4.5)")
	fs.IntVar(&engines, "engines", 0, "transom outboard/stern drive `count` (0 = style default, or 1..3)")
	fs.BoolVar(&lit, "lit", mspbtDefaultLit, "enable glowing bow navigation lights, helm gauges, and patrol strobe")
	fs.Int64Var(&seed, "seed", mspbtDefaultSeed, "deterministic PRNG `seed` for hardware and instrument variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh speedboat takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh speedboat needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "runabout", "racer", "patrol":
		default:
			return clikit.Usagef("-style must be runabout, racer, or patrol, got %q", style)
		}

		defW, defD, defH, defE := mspbtStyleDefaults(style)
		if !mspbtIsFinite(width) || width < 0 || (width > 0 && (width < mspbtMinWidth || width > mspbtMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mspbtMinWidth, mspbtMaxWidth, width)
		}
		if !mspbtIsFinite(depth) || depth < 0 || (depth > 0 && (depth < mspbtMinDepth || depth > mspbtMaxDepth)) {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mspbtMinDepth, mspbtMaxDepth, depth)
		}
		if !mspbtIsFinite(height) || height < 0 || (height > 0 && (height < mspbtMinHeight || height > mspbtMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mspbtMinHeight, mspbtMaxHeight, height)
		}
		if engines < 0 || (engines > 0 && (engines < mspbtMinEngines || engines > mspbtMaxEngines)) {
			return clikit.Usagef("-engines must be 0 or in [%d, %d], got %d", mspbtMinEngines, mspbtMaxEngines, engines)
		}

		if width == 0 {
			width = defW
		}
		if depth == 0 {
			depth = defD
		}
		if height == 0 {
			height = defH
		}
		if engines == 0 {
			engines = defE
		}

		opts := mspbtOptions{
			Style:   style,
			Width:   width,
			Depth:   depth,
			Height:  height,
			Engines: engines,
			Lit:     lit,
			Seed:    seed,
		}

		rep, err := mspbtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mspbtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshspeedboat"},
			mspbtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, engines=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Engines, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mspbtMaterials struct {
	hull         *mspbtSubmesh // Primary hull (varnished mahogany, white fiberglass, or patrol slate)
	deck         *mspbtSubmesh // Foredeck inlay, racing stripe, or hypalon rubber collar tubes
	accent       *mspbtSubmesh // Waterline trim, carbon scoops, or rescue orange stripe
	chrome       *mspbtSubmesh // Mirror chrome rails, cleats, windshield frame, propellers, exhausts
	upholstery   *mspbtSubmesh // Tufted marine leather or bolstered vinyl seats & sunpad
	engine       *mspbtSubmesh // Outboard motor cowlings, lower units, helm housing, bezels
	glass        *mspbtSubmesh // Tinted curved acrylic wrap-around windscreen / race canopy
	navPort      *mspbtSubmesh // Port red navigation light & strobe red lens
	navStarboard *mspbtSubmesh // Starboard green navigation light & dash backlight
	lightAccent  *mspbtSubmesh // Stern white anchor light or patrol blue strobe lightbar
}

func mspbtBuild(opts mspbtOptions) (*scenemodel.Built, mspbtReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mspbtDefaultStyle
	}
	switch style {
	case "runabout", "racer", "patrol":
	default:
		return nil, mspbtReport{}, fmt.Errorf("gen mesh speedboat: unsupported style %q", opts.Style)
	}

	defW, defD, defH, defE := mspbtStyleDefaults(style)
	w, d, h, eng := opts.Width, opts.Depth, opts.Height, opts.Engines
	if w == 0 {
		w = defW
	}
	if d == 0 {
		d = defD
	}
	if h == 0 {
		h = defH
	}
	if eng == 0 {
		eng = defE
	}
	if !mspbtIsFinite(w) || w < mspbtMinWidth || w > mspbtMaxWidth {
		return nil, mspbtReport{}, fmt.Errorf("gen mesh speedboat: width out of range: %v", w)
	}
	if !mspbtIsFinite(d) || d < mspbtMinDepth || d > mspbtMaxDepth {
		return nil, mspbtReport{}, fmt.Errorf("gen mesh speedboat: depth out of range: %v", d)
	}
	if !mspbtIsFinite(h) || h < mspbtMinHeight || h > mspbtMaxHeight {
		return nil, mspbtReport{}, fmt.Errorf("gen mesh speedboat: height out of range: %v", h)
	}
	if eng < mspbtMinEngines || eng > mspbtMaxEngines {
		return nil, mspbtReport{}, fmt.Errorf("gen mesh speedboat: engines out of range: %d", eng)
	}

	opts.Style = style
	opts.Width = w
	opts.Depth = d
	opts.Height = h
	opts.Engines = eng

	mats := &mspbtMaterials{
		hull:         &mspbtSubmesh{},
		deck:         &mspbtSubmesh{},
		accent:       &mspbtSubmesh{},
		chrome:       &mspbtSubmesh{},
		upholstery:   &mspbtSubmesh{},
		engine:       &mspbtSubmesh{},
		glass:        &mspbtSubmesh{},
		navPort:      &mspbtSubmesh{},
		navStarboard: &mspbtSubmesh{},
		lightAccent:  &mspbtSubmesh{},
	}
	rng := mspbtNewRNG(opts.Seed)

	switch style {
	case "runabout":
		mspbtBuildRunabout(opts, rng, mats)
	case "racer":
		mspbtBuildRacer(opts, rng, mats)
	case "patrol":
		mspbtBuildPatrol(opts, rng, mats)
	}

	// Ground the entire boat so keel/skeg rests cleanly at y = 0.
	mspbtGroundAssembly(mats)

	matDefs := mspbtMaterialDefs(style, opts.Lit, mats)

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	hasEmissive := false
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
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
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("speedboat")
	if err := root.AddChild(node); err != nil {
		return nil, mspbtReport{}, fmt.Errorf("gen mesh speedboat: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"speedboat": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "speedboat",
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

	rep := mspbtReport{
		Style:       style,
		Width:       w,
		Depth:       d,
		Height:      h,
		Engines:     eng,
		Lit:         opts.Lit,
		Seed:        opts.Seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mspbtCleanVec3(bMin),
		BoundsMax:   mspbtCleanVec3(bMax),
	}
	return built, rep, nil
}

type mspbtMatDef struct {
	sub *mspbtSubmesh
	mat scenemodel.Material
}

func mspbtMaterialDefs(style string, lit bool, mats *mspbtMaterials) []mspbtMatDef {
	// Default: classic Italian mahogany runabout.
	hullMat := scenemodel.Material{
		Name:        "speedboat_hull",
		DoubleSided: true,
		BaseColor:   math3d.Vec4{X: 0.38, Y: 0.14, Z: 0.06, W: 1.0}, // High-gloss varnished mahogany
		Roughness:   0.16,
		Metallic:    0.04,
	}
	deckMat := scenemodel.Material{
		Name:      "speedboat_deck",
		BaseColor: math3d.Vec4{X: 0.91, Y: 0.85, Z: 0.72, W: 1.0}, // Cream caulked maple inlay
		Roughness: 0.22,
		Metallic:  0.02,
	}
	accentMat := scenemodel.Material{
		Name:      "speedboat_accent",
		BaseColor: math3d.Vec4{X: 0.11, Y: 0.44, Z: 0.48, W: 1.0}, // Classic Riva turquoise waterline
		Roughness: 0.26,
		Metallic:  0.08,
	}
	upholsteryMat := scenemodel.Material{
		Name:      "speedboat_upholstery",
		BaseColor: math3d.Vec4{X: 0.88, Y: 0.81, Z: 0.67, W: 1.0}, // Cream marine leather
		Roughness: 0.54,
		Metallic:  0.02,
	}
	glassMat := scenemodel.Material{
		Name:        "speedboat_glass",
		BaseColor:   math3d.Vec4{X: 0.14, Y: 0.28, Z: 0.36, W: 0.42},
		Roughness:   0.06,
		Metallic:    0.10,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}

	switch style {
	case "racer":
		hullMat.BaseColor = math3d.Vec4{X: 0.93, Y: 0.94, Z: 0.96, W: 1.0} // Glossy white fiberglass
		hullMat.Roughness = 0.17
		hullMat.Metallic = 0.06
		deckMat.BaseColor = math3d.Vec4{X: 0.80, Y: 0.10, Z: 0.12, W: 1.0} // Crimson racing stripe
		deckMat.Roughness = 0.20
		deckMat.Metallic = 0.12
		accentMat.BaseColor = math3d.Vec4{X: 0.10, Y: 0.11, Z: 0.13, W: 1.0} // Carbon-fiber black trim
		accentMat.Roughness = 0.34
		accentMat.Metallic = 0.22
		upholsteryMat.BaseColor = math3d.Vec4{X: 0.16, Y: 0.15, Z: 0.18, W: 1.0} // Dark racing bolsters
		upholsteryMat.Roughness = 0.58
		glassMat.BaseColor = math3d.Vec4{X: 0.07, Y: 0.10, Z: 0.16, W: 0.52} // Smoked racing canopy
	case "patrol":
		hullMat.BaseColor = math3d.Vec4{X: 0.23, Y: 0.28, Z: 0.35, W: 1.0} // Naval slate hull
		hullMat.Roughness = 0.42
		hullMat.Metallic = 0.32
		deckMat.BaseColor = math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.19, W: 1.0} // Heavy hypalon rubber tubes
		deckMat.Roughness = 0.78
		deckMat.Metallic = 0.04
		accentMat.BaseColor = math3d.Vec4{X: 0.92, Y: 0.36, Z: 0.08, W: 1.0} // Rescue orange stripe
		accentMat.Roughness = 0.36
		accentMat.Metallic = 0.06
		upholsteryMat.BaseColor = math3d.Vec4{X: 0.17, Y: 0.21, Z: 0.28, W: 1.0} // Weatherproof navy vinyl
		upholsteryMat.Roughness = 0.64
		glassMat.BaseColor = math3d.Vec4{X: 0.16, Y: 0.26, Z: 0.34, W: 0.38} // Clear-tinted patrol windscreen
	}

	portBase := math3d.Vec4{X: 0.42, Y: 0.10, Z: 0.10, W: 1.0}
	portEmissive := math3d.Vec3{}
	stbdBase := math3d.Vec4{X: 0.10, Y: 0.38, Z: 0.16, W: 1.0}
	stbdEmissive := math3d.Vec3{}
	accentLightBase := math3d.Vec4{X: 0.64, Y: 0.63, Z: 0.58, W: 1.0}
	accentLightEmissive := math3d.Vec3{}
	if style == "patrol" {
		accentLightBase = math3d.Vec4{X: 0.16, Y: 0.30, Z: 0.50, W: 1.0}
	}
	if lit {
		portBase = math3d.Vec4{X: 0.94, Y: 0.14, Z: 0.12, W: 1.0}
		portEmissive = math3d.Vec3{X: 1.45, Y: 0.15, Z: 0.10}
		stbdBase = math3d.Vec4{X: 0.12, Y: 0.92, Z: 0.28, W: 1.0}
		stbdEmissive = math3d.Vec3{X: 0.14, Y: 1.35, Z: 0.34}
		if style == "patrol" {
			accentLightBase = math3d.Vec4{X: 0.18, Y: 0.62, Z: 1.0, W: 1.0}
			accentLightEmissive = math3d.Vec3{X: 0.24, Y: 0.88, Z: 1.65}
		} else {
			accentLightBase = math3d.Vec4{X: 0.98, Y: 0.94, Z: 0.82, W: 1.0}
			accentLightEmissive = math3d.Vec3{X: 1.20, Y: 1.12, Z: 0.90}
		}
	}

	return []mspbtMatDef{
		{sub: mats.hull, mat: hullMat},
		{sub: mats.deck, mat: deckMat},
		{sub: mats.accent, mat: accentMat},
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "speedboat_chrome",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.89, Z: 0.92, W: 1.0},
				Roughness: 0.14,
				Metallic:  0.94,
			},
		},
		{sub: mats.upholstery, mat: upholsteryMat},
		{
			sub: mats.engine,
			mat: scenemodel.Material{
				Name:      "speedboat_engine",
				BaseColor: math3d.Vec4{X: 0.13, Y: 0.14, Z: 0.17, W: 1.0},
				Roughness: 0.26,
				Metallic:  0.56,
			},
		},
		{sub: mats.glass, mat: glassMat},
		{
			sub: mats.navPort,
			mat: scenemodel.Material{
				Name:      "speedboat_nav_port",
				BaseColor: portBase,
				Emissive:  portEmissive,
				Roughness: 0.20,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.navStarboard,
			mat: scenemodel.Material{
				Name:      "speedboat_nav_starboard",
				BaseColor: stbdBase,
				Emissive:  stbdEmissive,
				Roughness: 0.20,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.lightAccent,
			mat: scenemodel.Material{
				Name:      "speedboat_light_accent",
				BaseColor: accentLightBase,
				Emissive:  accentLightEmissive,
				Roughness: 0.18,
				Metallic:  0.08,
			},
		},
	}
}

func mspbtWriteGLB(outPath string, opts mspbtOptions) (mspbtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mspbtReport{}, errors.New("gen mesh speedboat: output path is required")
	}
	built, rep, err := mspbtBuild(opts)
	if err != nil {
		return mspbtReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mspbtReport{}, fmt.Errorf("gen mesh speedboat: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mspbtReport{}, fmt.Errorf("gen mesh speedboat: mkdir: %w", err)
	}
	if err := mspbtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mspbtReport{}, fmt.Errorf("gen mesh speedboat: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// =============================================================================
// Shared Lofted Deep-V Hull & Marine Sub-Assemblies
// =============================================================================

type mspbtHullSpec struct {
	width          float64
	depth          float64
	freeboard      float64 // Hull height from keel to sheer amidships
	deadrise       float64 // Vertical rise from keel to chine (deep-V sharpness)
	bowSheerBoost  float64 // Extra sheer height at bow tip
	sternTaper     float64 // Transom beam fraction relative to max beam
	deckCrown      float64 // Foredeck center ridge camber
	cockpitStartT  float64 // Normalized Z where cockpit well begins (0=bow, 1=stern)
	cockpitEndT    float64 // Normalized Z where cockpit well ends
	cockpitBeamFac float64 // Cockpit width as fraction of local beam
	floorY         float64 // Interior cockpit deck floor Y
	stations       int
}

type mspbtStation struct {
	t        float64
	z        float64
	halfBeam float64
	keelY    float64
	chineY   float64
	sheerY   float64
	crownY   float64
	pts      [7][3]float64 // 0:port sheer, 1:port upper, 2:port chine, 3:keel, 4:stbd chine, 5:stbd upper, 6:stbd sheer
}

func mspbtComputeStations(spec mspbtHullSpec) []mspbtStation {
	n := spec.stations
	if n < 12 {
		n = 12
	}
	halfW := spec.width * 0.5
	halfD := spec.depth * 0.5
	out := make([]mspbtStation, n+1)

	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		z := -halfD + t*spec.depth

		// Smooth bow entry widening to max beam near t=0.58, then gentle taper to transom.
		var beamFrac float64
		if t < 0.58 {
			u := t / 0.58
			beamFrac = 0.018 + 0.982*math.Pow(math.Sin(u*math.Pi*0.5), 0.72)
		} else {
			u := (t - 0.58) / 0.42
			beamFrac = 1.0 - (1.0-spec.sternTaper)*u*u
		}
		hb := halfW * beamFrac

		// Keel rises gracefully at the bow stem; flat planing run aft.
		var keelY float64
		if t < 0.28 {
			u := 1.0 - t/0.28
			keelY = 0.08 + (spec.freeboard*0.72)*u*u*u
		} else {
			keelY = 0.08
		}

		// Chine rises from keel by deadrise; pinches cleanly at bow tip.
		chineRise := spec.deadrise * (0.35 + 0.65*beamFrac)
		chineY := keelY + chineRise
		if t < 0.14 {
			u := t / 0.14
			chineY = keelY + chineRise*u
		}

		// Classic sheerline: higher at bow, dipping gracefully aft.
		sheerY := spec.freeboard + spec.bowSheerBoost*math.Pow(1.0-t, 1.8) - 0.06*spec.freeboard*math.Sin(t*math.Pi)
		if sheerY < chineY+0.12 {
			sheerY = chineY + 0.12
		}
		crownY := sheerY + spec.deckCrown*math.Sin(math.Min(t*1.5, 1.0)*math.Pi*0.5)

		chineX := hb * 0.84
		upperX := hb * 0.97
		midSideY := chineY + (sheerY-chineY)*0.55

		pts := [7][3]float64{
			{-hb, sheerY, z},
			{-upperX, midSideY, z},
			{-chineX, chineY, z},
			{0, keelY, z},
			{chineX, chineY, z},
			{upperX, midSideY, z},
			{hb, sheerY, z},
		}

		out[i] = mspbtStation{
			t:        t,
			z:        z,
			halfBeam: hb,
			keelY:    keelY,
			chineY:   chineY,
			sheerY:   sheerY,
			crownY:   crownY,
			pts:      pts,
		}
	}
	return out
}

func mspbtStationAt(stations []mspbtStation, t float64) mspbtStation {
	if t <= 0 {
		return stations[0]
	}
	if t >= 1 {
		return stations[len(stations)-1]
	}
	f := t * float64(len(stations)-1)
	idx := int(f)
	if idx >= len(stations)-1 {
		return stations[len(stations)-1]
	}
	frac := f - float64(idx)
	a, b := stations[idx], stations[idx+1]
	lerp := func(x, y float64) float64 { return x + (y-x)*frac }
	res := mspbtStation{
		t:        t,
		z:        lerp(a.z, b.z),
		halfBeam: lerp(a.halfBeam, b.halfBeam),
		keelY:    lerp(a.keelY, b.keelY),
		chineY:   lerp(a.chineY, b.chineY),
		sheerY:   lerp(a.sheerY, b.sheerY),
		crownY:   lerp(a.crownY, b.crownY),
	}
	for k := 0; k < 7; k++ {
		res.pts[k] = [3]float64{
			lerp(a.pts[k][0], b.pts[k][0]),
			lerp(a.pts[k][1], b.pts[k][1]),
			lerp(a.pts[k][2], b.pts[k][2]),
		}
	}
	return res
}

// mspbtBuildLoftedHull builds the outer hull shell, waterline stripe, rub-rail,
// transom cap, crowned foredeck, recessed cockpit well, and aft deck.
func mspbtBuildLoftedHull(spec mspbtHullSpec, mats *mspbtMaterials, addRubRail bool) []mspbtStation {
	stations := mspbtComputeStations(spec)
	n := len(stations) - 1

	// 1. Outer hull shell strips (bow -> stern).
	for i := 0; i < n; i++ {
		a, b := stations[i], stations[i+1]
		for j := 0; j < 6; j++ {
			p0, p1, p2, p3 := a.pts[j], a.pts[j+1], b.pts[j+1], b.pts[j]
			normal := mspbtFaceNormal(p0, p1, p2)
			// Bottom panels (j==2,3) use hull, side panels use hull; waterline accent strip added separately.
			mats.hull.addQuad(p0, p1, p2, p3, normal)
		}
	}

	// 2. Transom cap at stern (facing +Z).
	st := stations[n]
	tc := [3]float64{0, (st.keelY + st.sheerY) * 0.5, st.z}
	// Perimeter CCW when viewed from +Z: keel(3) -> stbd chine(4) -> stbd upper(5) -> stbd sheer(6) -> port sheer(0) -> port upper(1) -> port chine(2) -> keel(3).
	order := []int{3, 4, 5, 6, 0, 1, 2, 3}
	for k := 0; k < len(order)-1; k++ {
		pA := st.pts[order[k]]
		pB := st.pts[order[k+1]]
		mats.hull.addTriPts(tc, pA, pB, [3]float64{0, 0, 1})
	}

	// 3. Keel skeg bar along bottom centerline (grounded cleanly at lowest point).
	keelStart := mspbtStationAt(stations, 0.28)
	keelEnd := stations[n]
	keelLen := keelEnd.z - keelStart.z
	mats.hull.addBox(0, 0.04, (keelStart.z+keelEnd.z)*0.5, 0.055, 0.08, keelLen*0.96)

	// 4. Waterline accent stripe along port & starboard chines.
	for i := 1; i < n; i++ {
		a, b := stations[i], stations[i+1]
		for _, side := range []int{-1, 1} {
			var ca, cb, ua, ub [3]float64
			if side < 0 {
				ca, cb = a.pts[2], b.pts[2]
				ua, ub = a.pts[1], b.pts[1]
			} else {
				ca, cb = a.pts[4], b.pts[4]
				ua, ub = a.pts[5], b.pts[5]
			}
			// Thin band just above chine offset slightly outward.
			off := float64(side) * 0.008
			bandLoA := [3]float64{ca[0] + off, ca[1] + 0.02, ca[2]}
			bandLoB := [3]float64{cb[0] + off, cb[1] + 0.02, cb[2]}
			bandHiA := [3]float64{ca[0] + (ua[0]-ca[0])*0.30 + off, ca[1] + (ua[1]-ca[1])*0.30, ca[2]}
			bandHiB := [3]float64{cb[0] + (ub[0]-cb[0])*0.30 + off, cb[1] + (ub[1]-cb[1])*0.30, cb[2]}
			if side < 0 {
				mats.accent.addQuad(bandHiA, bandLoA, bandLoB, bandHiB, mspbtFaceNormal(bandHiA, bandLoA, bandLoB))
			} else {
				mats.accent.addQuad(bandLoA, bandHiA, bandHiB, bandLoB, mspbtFaceNormal(bandLoA, bandHiA, bandHiB))
			}
		}
	}

	// 5. Foredeck (crowned), cockpit side decks + recessed cockpit well, and aft deck.
	for i := 0; i < n; i++ {
		a, b := stations[i], stations[i+1]
		midT := 0.5 * (a.t + b.t)

		if midT < spec.cockpitStartT || midT > spec.cockpitEndT {
			// Solid crowned deck from port sheer -> centerline ridge -> starboard sheer.
			aPort := a.pts[0]
			aMid := [3]float64{0, a.crownY, a.z}
			aStbd := a.pts[6]
			bPort := b.pts[0]
			bMid := [3]float64{0, b.crownY, b.z}
			bStbd := b.pts[6]
			mats.hull.addQuad(aPort, bPort, bMid, aMid, mspbtFaceNormal(aPort, bPort, bMid))
			mats.hull.addQuad(aMid, bMid, bStbd, aStbd, mspbtFaceNormal(aMid, bMid, bStbd))
		} else {
			// Open cockpit: narrow side gunwale decks, inner coaming walls, and cockpit floor.
			aIn := a.halfBeam * spec.cockpitBeamFac
			bIn := b.halfBeam * spec.cockpitBeamFac

			// Port side gunwale deck.
			apOut := a.pts[0]
			bpOut := b.pts[0]
			apIn := [3]float64{-aIn, a.sheerY + 0.015, a.z}
			bpIn := [3]float64{-bIn, b.sheerY + 0.015, b.z}
			mats.hull.addQuad(apOut, bpOut, bpIn, apIn, mspbtFaceNormal(apOut, bpOut, bpIn))

			// Starboard side gunwale deck.
			asIn := [3]float64{aIn, a.sheerY + 0.015, a.z}
			bsIn := [3]float64{bIn, b.sheerY + 0.015, b.z}
			asOut := a.pts[6]
			bsOut := b.pts[6]
			mats.hull.addQuad(asIn, bsIn, bsOut, asOut, mspbtFaceNormal(asIn, bsIn, bsOut))

			// Port inner coaming wall (facing +X into cockpit).
			apFl := [3]float64{-aIn, spec.floorY, a.z}
			bpFl := [3]float64{-bIn, spec.floorY, b.z}
			mats.hull.addQuad(apIn, bpIn, bpFl, apFl, [3]float64{1, 0, 0})

			// Starboard inner coaming wall (facing -X into cockpit).
			asFl := [3]float64{aIn, spec.floorY, a.z}
			bsFl := [3]float64{bIn, spec.floorY, b.z}
			mats.hull.addQuad(bsIn, asIn, asFl, bsFl, [3]float64{-1, 0, 0})

			// Cockpit deck sole floor (facing +Y).
			mats.deck.addQuad(apFl, bpFl, bsFl, asFl, [3]float64{0, 1, 0})
		}
	}

	// Forward & aft cockpit bulkheads closing the cockpit well.
	fwdSt := mspbtStationAt(stations, spec.cockpitStartT)
	aftSt := mspbtStationAt(stations, spec.cockpitEndT)
	fwdIn := fwdSt.halfBeam * spec.cockpitBeamFac
	aftIn := aftSt.halfBeam * spec.cockpitBeamFac
	// Forward bulkhead (facing +Z into cockpit).
	mats.hull.addQuad(
		[3]float64{-fwdIn, spec.floorY, fwdSt.z},
		[3]float64{fwdIn, spec.floorY, fwdSt.z},
		[3]float64{fwdIn, fwdSt.sheerY + 0.015, fwdSt.z},
		[3]float64{-fwdIn, fwdSt.sheerY + 0.015, fwdSt.z},
		[3]float64{0, 0, 1},
	)
	// Aft bulkhead (facing -Z into cockpit).
	mats.hull.addQuad(
		[3]float64{aftIn, spec.floorY, aftSt.z},
		[3]float64{-aftIn, spec.floorY, aftSt.z},
		[3]float64{-aftIn, aftSt.sheerY + 0.015, aftSt.z},
		[3]float64{aftIn, aftSt.sheerY + 0.015, aftSt.z},
		[3]float64{0, 0, -1},
	)

	// 6. Optional polished chrome rub-rail sweeping along sheerline.
	if addRubRail {
		for i := 0; i < n; i++ {
			a, b := stations[i], stations[i+1]
			mats.chrome.addStrut(a.pts[0], b.pts[0], 0.022, 6)
			mats.chrome.addStrut(a.pts[6], b.pts[6], 0.022, 6)
		}
		// Stern rub-rail across transom top.
		mats.chrome.addStrut(st.pts[0], st.pts[6], 0.022, 6)
	}

	return stations
}

// mspbtAddOutboardMotors places 1..3 detailed outboard motors / stern drives on the transom.
func mspbtAddOutboardMotors(mats *mspbtMaterials, transomZ, transomY, beam float64, engines int, scale float64) {
	if engines < 1 {
		engines = 1
	}
	xs := make([]float64, engines)
	if engines == 1 {
		xs[0] = 0
	} else {
		span := math.Min(beam*0.44, 0.56*float64(engines-1))
		for i := 0; i < engines; i++ {
			u := float64(i)/float64(engines-1) - 0.5
			xs[i] = u * span
		}
	}

	for _, x := range xs {
		// Transom clamp bracket & twin hydraulic tilt rams.
		mats.chrome.addBox(x, transomY-0.06*scale, transomZ+0.05*scale, 0.20*scale, 0.24*scale, 0.12*scale)
		for _, s := range []float64{-1, 1} {
			mats.chrome.addStrut(
				[3]float64{x + s*0.07*scale, transomY - 0.16*scale, transomZ + 0.04*scale},
				[3]float64{x + s*0.07*scale, transomY - 0.02*scale, transomZ + 0.20*scale},
				0.018*scale, 6,
			)
		}

		// Sculpted outboard upper powerhead cowling.
		cowlZ := transomZ + 0.30*scale
		cowlBaseY := transomY + 0.02*scale
		cowlH := 0.44 * scale
		mats.engine.addTaperedBox(x, cowlBaseY+cowlH*0.5, cowlZ, 0.26*scale, 0.21*scale, cowlH, 0.44*scale, 0.36*scale)
		// Aerodynamic cowling top cap & accent stripe.
		mats.accent.addBox(x, cowlBaseY+cowlH*0.64, cowlZ, 0.25*scale, 0.055*scale, 0.42*scale)
		mats.chrome.addBox(x, cowlBaseY+cowlH+0.015*scale, cowlZ-0.02*scale, 0.12*scale, 0.03*scale, 0.20*scale)

		// Midsection driveshaft leg housing.
		legTopY := cowlBaseY
		legBotY := 0.24
		if legBotY > legTopY-0.24 {
			legBotY = legTopY - 0.24
		}
		legH := legTopY - legBotY
		mats.engine.addTaperedBox(x, legBotY+legH*0.5, cowlZ-0.04*scale, 0.10*scale, 0.16*scale, legH, 0.20*scale, 0.26*scale)

		// Anti-ventilation cavitation plate.
		mats.engine.addBox(x, legBotY+0.06, cowlZ-0.01*scale, 0.24*scale, 0.022, 0.30*scale)

		// Torpedo lower gearcase & vertical skeg fin.
		gearY := legBotY - 0.03
		mats.engine.addCylinderZ(x, gearY, cowlZ-0.16*scale, 0.055*scale, 0.34*scale, 10)
		// Skeg fin extending below gearcase.
		mats.engine.addTaperedBox(x, gearY-0.09, cowlZ-0.02*scale, 0.018, 0.026, 0.16, 0.12*scale, 0.18*scale)

		// Stainless 3-blade propeller + spinner hub.
		propZ := cowlZ + 0.21*scale
		mats.chrome.addCylinderZ(x, gearY, propZ-0.04*scale, 0.038*scale, 0.09*scale, 10)
		for b := 0; b < 3; b++ {
			ang := float64(b) * (2.0 * math.Pi / 3.0)
			bx := x + math.Cos(ang)*0.095*scale
			by := gearY + math.Sin(ang)*0.095*scale
			mats.chrome.addStrut(
				[3]float64{x, gearY, propZ},
				[3]float64{bx, by, propZ + 0.02*scale},
				0.024*scale, 6,
			)
		}
	}

	// Flanking polished chrome transom exhaust tips.
	exX := math.Min(beam*0.34, 0.72)
	for _, s := range []float64{-1, 1} {
		mats.chrome.addCylinderZ(s*exX, transomY-0.22, transomZ-0.02, 0.042, 0.09, 10)
	}
}

// mspbtAddSteeringWheel builds a 3-spoke marine steering wheel tilted toward the driver.
func mspbtAddSteeringWheel(mats *mspbtMaterials, cx, cy, cz, radius float64) {
	// Steering column boss.
	mats.chrome.addStrut([3]float64{cx, cy - 0.04, cz - 0.14}, [3]float64{cx, cy, cz}, 0.032, 8)
	// Wheel rim made of 16 segmented struts around tilted circle.
	segs := 16
	tilt := 0.28 // tilted back toward helm
	ct, st := math.Cos(tilt), math.Sin(tilt)
	rimPt := func(i int) [3]float64 {
		a := 2.0 * math.Pi * float64(i) / float64(segs)
		lx := math.Cos(a) * radius
		ly := math.Sin(a) * radius
		return [3]float64{
			cx + lx,
			cy + ly*ct,
			cz + ly*st,
		}
	}
	for i := 0; i < segs; i++ {
		mats.upholstery.addStrut(rimPt(i), rimPt(i+1), 0.017, 6)
	}
	// 3 chrome spokes.
	for _, deg := range []float64{210, 330, 90} {
		rad := deg * math.Pi / 180.0
		lx := math.Cos(rad) * radius
		ly := math.Sin(rad) * radius
		mats.chrome.addStrut(
			[3]float64{cx, cy, cz},
			[3]float64{cx + lx, cy + ly*ct, cz + ly*st},
			0.012, 6,
		)
	}
}

// mspbtAddThrottleLevers adds 1..3 chrome throttle levers with round knobs.
func mspbtAddThrottleLevers(mats *mspbtMaterials, x, y, z float64, engines int) {
	mats.engine.addBox(x, y, z, 0.08+0.03*float64(engines), 0.07, 0.18)
	for i := 0; i < engines; i++ {
		ox := x + (float64(i)-0.5*float64(engines-1))*0.036
		top := [3]float64{ox, y + 0.14, z - 0.04}
		mats.chrome.addStrut([3]float64{ox, y + 0.02, z}, top, 0.009, 6)
		mats.accent.addSphere(top[0], top[1], top[2], 0.020, 6)
	}
}

// mspbtAddNavLights adds port (red) and starboard (green) bow navigation lights + stern anchor light.
func mspbtAddNavLights(mats *mspbtMaterials, stations []mspbtStation, bowT, sternPoleH float64) {
	bowSt := mspbtStationAt(stations, bowT)
	for _, side := range []int{-1, 1} {
		x := float64(side) * (bowSt.halfBeam * 0.78)
		y := bowSt.sheerY + 0.045
		z := bowSt.z
		mats.chrome.addBox(x, y, z, 0.06, 0.045, 0.11)
		lens := mats.navPort
		if side > 0 {
			lens = mats.navStarboard
		}
		lens.addBox(x+float64(side)*0.022, y+0.005, z-0.028, 0.032, 0.030, 0.055)
	}

	// Stern white all-round anchor light on chrome pole.
	st := stations[len(stations)-1]
	px := st.halfBeam * 0.68
	py := st.sheerY + 0.02
	pz := st.z - 0.14
	mats.chrome.addCylinderY(px, py, pz, 0.012, sternPoleH, 8)
	mats.lightAccent.addCylinderY(px, py+sternPoleH, pz, 0.028, 0.055, 8)
	mats.chrome.addCylinderY(px, py+sternPoleH+0.055, pz, 0.030, 0.012, 8)
}

// mspbtAddCleat adds a classic marine T-shaped mooring cleat.
func mspbtAddCleat(mats *mspbtMaterials, x, y, z float64) {
	mats.chrome.addBox(x, y+0.012, z, 0.045, 0.024, 0.11)
	mats.chrome.addStrut([3]float64{x, y + 0.042, z - 0.09}, [3]float64{x, y + 0.042, z + 0.09}, 0.013, 6)
}

// mspbtAddWrapWindshield builds a curved wrap-around tinted acrylic windscreen with chrome frame.
func mspbtAddWrapWindshield(mats *mspbtMaterials, baseY, frontZ, halfW, sweepBack, windH, rakeBack float64, frameChrome bool) {
	segs := 14
	frameMat := mats.chrome
	if !frameChrome {
		frameMat = mats.engine
	}

	botPts := make([][3]float64, segs+1)
	topPts := make([][3]float64, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i)/float64(segs)*2.0 - 1.0 // -1 (port) .. +1 (starboard)
		ang := u * (math.Pi * 0.5)
		x := math.Sin(ang) * halfW
		zOff := (1.0 - math.Cos(ang)) * sweepBack
		// Windshield tapers down slightly along the side wings.
		hLocal := windH * (1.0 - 0.32*u*u)
		botPts[i] = [3]float64{x, baseY, frontZ + zOff}
		topPts[i] = [3]float64{x * 0.94, baseY + hLocal, frontZ + zOff + rakeBack*(1.0-0.25*u*u)}
	}

	for i := 0; i < segs; i++ {
		p0, p1, p2, p3 := botPts[i], botPts[i+1], topPts[i+1], topPts[i]
		mats.glass.addQuad(p0, p1, p2, p3, mspbtFaceNormal(p0, p1, p2))
		frameMat.addStrut(botPts[i], botPts[i+1], 0.018, 6)
		frameMat.addStrut(topPts[i], topPts[i+1], 0.016, 6)
	}
	// End stanchions and center mullion strut.
	frameMat.addStrut(botPts[0], topPts[0], 0.018, 6)
	frameMat.addStrut(botPts[segs], topPts[segs], 0.018, 6)
	mid := segs / 2
	frameMat.addStrut(botPts[mid], topPts[mid], 0.014, 6)
}

// =============================================================================
// Style 1: Classic Italian Riva-Style Mahogany Runabout ("runabout")
// =============================================================================

func mspbtBuildRunabout(opts mspbtOptions, rng *mspbtRNG, mats *mspbtMaterials) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	freeboard := math.Min(h*0.64, 0.96)

	spec := mspbtHullSpec{
		width:          w,
		depth:          d,
		freeboard:      freeboard,
		deadrise:       freeboard * 0.34,
		bowSheerBoost:  freeboard * 0.18,
		sternTaper:     0.84,
		deckCrown:      0.11,
		cockpitStartT:  0.40,
		cockpitEndT:    0.76,
		cockpitBeamFac: 0.78,
		floorY:         freeboard * 0.38,
		stations:       20,
	}
	stations := mspbtBuildLoftedHull(spec, mats, true)

	// 1. Cream caulked mahogany plank inlay strips on the foredeck.
	for _, frac := range []float64{-0.52, -0.26, 0.0, 0.26, 0.52} {
		for i := 1; i < len(stations)-1; i++ {
			a, b := stations[i], stations[i+1]
			if 0.5*(a.t+b.t) > spec.cockpitStartT-0.02 {
				break
			}
			ax := a.halfBeam * frac
			bx := b.halfBeam * frac
			ay := a.sheerY + (a.crownY-a.sheerY)*(1.0-math.Abs(frac)) + 0.008
			by := b.sheerY + (b.crownY-b.sheerY)*(1.0-math.Abs(frac)) + 0.008
			mats.deck.addStrut([3]float64{ax, ay, a.z}, [3]float64{bx, by, b.z}, 0.014, 6)
		}
	}

	// Polished chrome bow nose cap & central foredeck spear ornament.
	bow0 := stations[0]
	bow1 := mspbtStationAt(stations, 0.08)
	bow3 := mspbtStationAt(stations, 0.34)
	mats.chrome.addStrut(
		[3]float64{0, bow0.crownY + 0.01, bow0.z},
		[3]float64{0, bow1.crownY + 0.025, bow1.z},
		0.032, 8,
	)
	mats.chrome.addStrut(
		[3]float64{0, bow1.crownY + 0.02, bow1.z},
		[3]float64{0, bow3.crownY + 0.015, bow3.z},
		0.014, 6,
	)
	// Foredeck bow cleat & chrome side vents.
	bowCleatSt := mspbtStationAt(stations, 0.14)
	mspbtAddCleat(mats, 0, bowCleatSt.crownY+0.01, bowCleatSt.z)
	for _, side := range []float64{-1, 1} {
		ventSt := mspbtStationAt(stations, 0.84)
		mats.chrome.addBox(side*ventSt.halfBeam*0.62, ventSt.crownY-0.01, ventSt.z, 0.14, 0.035, 0.34)
		cleatSt := mspbtStationAt(stations, 0.92)
		mspbtAddCleat(mats, side*cleatSt.halfBeam*0.76, cleatSt.sheerY+0.01, cleatSt.z)
	}

	// 2. Curved wrap-around tinted acrylic windshield with polished chrome frame.
	wsSt := mspbtStationAt(stations, spec.cockpitStartT)
	windH := math.Max(0.32, h-wsSt.sheerY)
	mspbtAddWrapWindshield(mats, wsSt.sheerY+0.01, wsSt.z-0.06, wsSt.halfBeam*0.86, d*0.11, windH, 0.34, true)

	// 3. Mahogany & chrome helm dashboard + steering wheel + glowing gauges + throttle.
	dashZ := wsSt.z + 0.18
	dashW := wsSt.halfBeam * spec.cockpitBeamFac * 1.92
	dashY := spec.floorY + (wsSt.sheerY-spec.floorY)*0.68
	mats.hull.addBox(0, dashY, dashZ, dashW, 0.28, 0.32)
	mats.upholstery.addBox(0, dashY+0.15, dashZ, dashW*0.98, 0.04, 0.34) // Padded glare coaming

	// Circular chrome-bezeled gauges across the dash.
	gaugeCount := 4 + int(rng.nextUint64()%2)
	for g := 0; g < gaugeCount; g++ {
		gx := -dashW*0.34 + float64(g)*(dashW*0.68/float64(gaugeCount-1))
		gy := dashY + 0.02
		mats.chrome.addCylinderZ(gx, gy, dashZ+0.15, 0.045, 0.022, 10)
		mats.navStarboard.addCylinderZ(gx, gy, dashZ+0.165, 0.034, 0.012, 10)
	}
	// Starboard steering wheel & throttle lever(s).
	helmX := dashW * 0.25
	mspbtAddSteeringWheel(mats, helmX, dashY-0.01, dashZ+0.28, 0.18)
	mspbtAddThrottleLevers(mats, dashW*0.44, dashY-0.06, dashZ+0.26, opts.Engines)

	// 4. Tufted cream-leather cockpit seating: front bench/buckets + aft bench.
	seat1Z := wsSt.z + (mspbtStationAt(stations, spec.cockpitEndT).z-wsSt.z)*0.36
	seatW := wsSt.halfBeam * spec.cockpitBeamFac * 1.76
	// Front seat base & backrest.
	mats.upholstery.addBox(0, spec.floorY+0.20, seat1Z, seatW, 0.24, 0.50)
	mats.upholstery.addBox(0, spec.floorY+0.44, seat1Z+0.20, seatW, 0.38, 0.14)
	// Tufted turquoise/accent seat piping stripes.
	for i := -2; i <= 2; i++ {
		mats.accent.addBox(float64(i)*seatW*0.18, spec.floorY+0.33, seat1Z, 0.025, 0.02, 0.48)
	}
	// Aft cockpit bench seat.
	aftSt := mspbtStationAt(stations, spec.cockpitEndT)
	seat2Z := aftSt.z - 0.34
	seat2W := aftSt.halfBeam * spec.cockpitBeamFac * 1.74
	mats.upholstery.addBox(0, spec.floorY+0.20, seat2Z, seat2W, 0.24, 0.48)
	mats.upholstery.addBox(0, spec.floorY+0.42, seat2Z+0.20, seat2W, 0.34, 0.14)

	// 5. Aft mahogany-framed sunpad cushion over the engine bay.
	sunSt := mspbtStationAt(stations, 0.85)
	sunLen := d * 0.16
	sunW := sunSt.halfBeam * 1.38
	mats.upholstery.addBox(0, sunSt.crownY+0.035, sunSt.z, sunW, 0.09, sunLen)
	for i := -2; i <= 2; i++ {
		mats.accent.addBox(float64(i)*sunW*0.19, sunSt.crownY+0.082, sunSt.z, 0.02, 0.012, sunLen*0.92)
	}

	// 6. Transom drive(s) & navigation lights.
	st := stations[len(stations)-1]
	mspbtAddOutboardMotors(mats, st.z, st.sheerY-0.14, st.halfBeam*2.0, opts.Engines, 0.92)
	mspbtAddNavLights(mats, stations, 0.18, 0.42)
}

// =============================================================================
// Style 2: Offshore Deep-V Cigarette Racing Powerboat ("racer")
// =============================================================================

func mspbtBuildRacer(opts mspbtOptions, rng *mspbtRNG, mats *mspbtMaterials) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	freeboard := math.Min(h*0.62, 1.02)

	spec := mspbtHullSpec{
		width:          w,
		depth:          d,
		freeboard:      freeboard,
		deadrise:       freeboard * 0.46, // Aggressive deep-V offshore hull
		bowSheerBoost:  freeboard * 0.14,
		sternTaper:     0.90,
		deckCrown:      0.14,
		cockpitStartT:  0.48,
		cockpitEndT:    0.76,
		cockpitBeamFac: 0.74,
		floorY:         freeboard * 0.36,
		stations:       24,
	}
	stations := mspbtBuildLoftedHull(spec, mats, false)

	// 1. Crimson racing spear stripe running down the long foredeck + side hull lightning accent.
	for i := 1; i < len(stations)-1; i++ {
		a, b := stations[i], stations[i+1]
		if 0.5*(a.t+b.t) > spec.cockpitStartT {
			break
		}
		aw := a.halfBeam * 0.42
		bw := b.halfBeam * 0.42
		p0 := [3]float64{-aw, a.crownY + 0.012, a.z}
		p1 := [3]float64{-bw, b.crownY + 0.012, b.z}
		p2 := [3]float64{bw, b.crownY + 0.012, b.z}
		p3 := [3]float64{aw, a.crownY + 0.012, a.z}
		mats.deck.addQuad(p0, p1, p2, p3, mspbtFaceNormal(p0, p1, p2))
	}
	// Twin dark carbon side-hull racing speed stripes.
	for i := 3; i < len(stations)-1; i++ {
		a, b := stations[i], stations[i+1]
		for _, side := range []float64{-1, 1} {
			idx := 1
			if side > 0 {
				idx = 5
			}
			pa := [3]float64{a.pts[idx][0] + side*0.01, a.pts[idx][1] + 0.04, a.z}
			pb := [3]float64{b.pts[idx][0] + side*0.01, b.pts[idx][1] + 0.04, b.z}
			mats.deck.addStrut(pa, pb, 0.024, 6)
		}
	}

	// Low-profile aerodynamic race fairing & smoked tinted canopy windscreen.
	wsSt := mspbtStationAt(stations, spec.cockpitStartT)
	windH := math.Max(0.30, h-wsSt.sheerY)
	// Swept carbon coaming cowl ahead of canopy.
	mats.accent.addTaperedBox(0, wsSt.crownY+0.06, wsSt.z-0.28, wsSt.halfBeam*1.52, wsSt.halfBeam*1.22, 0.14, 0.72, 0.48)
	mspbtAddWrapWindshield(mats, wsSt.sheerY+0.04, wsSt.z-0.12, wsSt.halfBeam*0.80, d*0.10, windH, 0.56, false)

	// 2. Racing helm dash with multi-gauge cluster, steering wheel & throttle levers.
	dashZ := wsSt.z + 0.22
	dashW := wsSt.halfBeam * spec.cockpitBeamFac * 1.90
	dashY := spec.floorY + (wsSt.sheerY-spec.floorY)*0.72
	mats.accent.addBox(0, dashY, dashZ, dashW, 0.30, 0.36)
	// Illuminated race telemetry display + gauges.
	mats.navStarboard.addBox(-dashW*0.18, dashY+0.02, dashZ+0.185, 0.24, 0.12, 0.015)
	for g := 0; g < 3; g++ {
		gx := dashW*0.06 + float64(g)*0.095
		mats.chrome.addCylinderZ(gx, dashY+0.02, dashZ+0.175, 0.038, 0.018, 8)
		mats.navPort.addCylinderZ(gx, dashY+0.02, dashZ+0.188, 0.028, 0.010, 8)
	}
	mspbtAddSteeringWheel(mats, dashW*0.24, dashY-0.02, dashZ+0.30, 0.17)
	mspbtAddThrottleLevers(mats, 0.0, dashY-0.05, dashZ+0.26, opts.Engines)

	// 3. Twin high-bolster offshore racing bucket seats (front pair + aft bolsters).
	aftSt := mspbtStationAt(stations, spec.cockpitEndT)
	rowZs := []float64{
		wsSt.z + (aftSt.z-wsSt.z)*0.38,
		wsSt.z + (aftSt.z-wsSt.z)*0.78,
	}
	for rIdx, rz := range rowZs {
		for _, side := range []float64{-1, 1} {
			sx := side * dashW * 0.26
			// Deep drop-out bolster seat cushion + high wrap backrest + headrest.
			mats.upholstery.addBox(sx, spec.floorY+0.24, rz, 0.44, 0.20, 0.46)
			mats.upholstery.addBox(sx, spec.floorY+0.56, rz+0.18, 0.44, 0.56, 0.13)
			// Side thigh/rib bolsters.
			for _, bs := range []float64{-1, 1} {
				mats.deck.addBox(sx+bs*0.20, spec.floorY+0.44, rz+0.06, 0.07, 0.36, 0.28)
			}
			// Chrome grab handle behind front seat.
			if rIdx == 0 {
				mats.chrome.addStrut(
					[3]float64{sx - 0.15, spec.floorY + 0.68, rz + 0.28},
					[3]float64{sx + 0.15, spec.floorY + 0.68, rz + 0.28},
					0.014, 6,
				)
			}
		}
	}

	// 4. Twin sculpted carbon-fiber rear engine hatch air scoops on the aft deck.
	scoopSt := mspbtStationAt(stations, 0.87)
	scoopLen := d * 0.16
	for _, side := range []float64{-1, 1} {
		sx := side * scoopSt.halfBeam * 0.36
		mats.accent.addTaperedBox(sx, scoopSt.crownY+0.09, scoopSt.z, 0.34, 0.24, 0.18, scoopLen, scoopLen*0.76)
		// Forward chrome air-intake grille mouth.
		mats.chrome.addBox(sx, scoopSt.crownY+0.09, scoopSt.z-scoopLen*0.44, 0.26, 0.11, 0.04)
	}

	// Flush bow pop-up cleat & racing transom trim tabs.
	bowCleat := mspbtStationAt(stations, 0.14+0.02*rng.float64())
	mspbtAddCleat(mats, 0, bowCleat.crownY+0.005, bowCleat.z)

	st := stations[len(stations)-1]
	for _, side := range []float64{-1, 1} {
		// Stainless hydraulic K-plane racing trim tabs at transom bottom.
		tx := side * st.halfBeam * 0.62
		mats.chrome.addBox(tx, st.chineY-0.02, st.z+0.20, 0.28, 0.024, 0.38)
		mats.chrome.addStrut(
			[3]float64{tx, st.chineY + 0.22, st.z + 0.02},
			[3]float64{tx, st.chineY, st.z + 0.32},
			0.016, 6,
		)
	}

	// 5. High-performance transom outboards & navigation lights.
	mspbtAddOutboardMotors(mats, st.z, st.sheerY-0.12, st.halfBeam*2.0, opts.Engines, 1.06)
	mspbtAddNavLights(mats, stations, 0.16, 0.36)
}

// =============================================================================
// Style 3: Harbor Police / Coast-Guard RHIB Patrol Speedboat ("patrol")
// =============================================================================

func mspbtBuildPatrol(opts mspbtOptions, rng *mspbtRNG, mats *mspbtMaterials) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	tubeR := math.Min(w*0.13, 0.34)
	innerW := math.Max(1.0, w-tubeR*1.65)
	freeboard := math.Min(h*0.34, 0.88)

	spec := mspbtHullSpec{
		width:          innerW,
		depth:          d * 0.94,
		freeboard:      freeboard,
		deadrise:       freeboard * 0.42,
		bowSheerBoost:  freeboard * 0.18,
		sternTaper:     0.94,
		deckCrown:      0.04,
		cockpitStartT:  0.18,
		cockpitEndT:    0.90,
		cockpitBeamFac: 0.86,
		floorY:         freeboard * 0.44,
		stations:       20,
	}
	stations := mspbtBuildLoftedHull(spec, mats, false)

	// 1. Inflated hypalon rubber perimeter collar tubes sweeping around port, bow, and starboard.
	n := len(stations) - 1
	for i := 0; i < n; i++ {
		a, b := stations[i], stations[i+1]
		ra := tubeR * (0.72 + 0.28*math.Min(a.t*3.2, 1.0))
		rb := tubeR * (0.72 + 0.28*math.Min(b.t*3.2, 1.0))
		rAvg := 0.5 * (ra + rb)
		for _, side := range []float64{-1, 1} {
			pa := [3]float64{side * (a.halfBeam + ra*0.62), a.sheerY - 0.04, a.z}
			pb := [3]float64{side * (b.halfBeam + rb*0.62), b.sheerY - 0.04, b.z}
			mats.deck.addStrut(pa, pb, rAvg, 10)
			// Rescue orange rub-strake patch along mid-tube exterior.
			if i >= 3 && i <= n-2 && i%2 == 1 {
				oa := [3]float64{side * (a.halfBeam + ra*1.58), a.sheerY - 0.02, a.z}
				ob := [3]float64{side * (b.halfBeam + rb*1.58), b.sheerY - 0.02, b.z}
				mats.accent.addStrut(oa, ob, 0.036, 6)
			}
		}
	}
	// Curved bow collar nose & stern tapered tube end-cones.
	bowSt := stations[0]
	bowR := tubeR * 0.72
	mats.deck.addSphere(0, bowSt.sheerY-0.02, bowSt.z-bowR*0.35, bowR*1.02, 10)
	// Heavy push-knee bow bumper in rescue orange.
	mats.accent.addBox(0, bowSt.sheerY+0.02, bowSt.z-bowR*1.28, 0.26, 0.40, 0.16)

	st := stations[n]
	for _, side := range []float64{-1, 1} {
		tx := side * (st.halfBeam + tubeR*0.62)
		ty := st.sheerY - 0.04
		// Stern tapered cone tip.
		mats.deck.addStrut(
			[3]float64{tx, ty, st.z},
			[3]float64{tx, ty, st.z + tubeR*1.15},
			tubeR*0.65, 10,
		)
		mats.accent.addSphere(tx, ty, st.z+tubeR*1.15, tubeR*0.42, 8)
	}

	// 2. Forward bow locker bench & stainless bow rail.
	lockerSt := mspbtStationAt(stations, 0.22)
	mats.hull.addBox(0, spec.floorY+0.24, lockerSt.z, lockerSt.halfBeam*1.48, 0.48, 0.78)
	mats.upholstery.addBox(0, spec.floorY+0.50, lockerSt.z, lockerSt.halfBeam*1.40, 0.06, 0.72)
	mspbtAddCleat(mats, 0, bowSt.sheerY+0.04, bowSt.z+0.24)

	// 3. Center Console amidships with wrap windscreen, helm wheel, radar display & throttles.
	conZ := -d * 0.02
	conW := math.Min(innerW*0.52, 1.12)
	conD := 1.05
	conH := math.Max(0.86, freeboard*1.08)
	conTopY := spec.floorY + conH
	mats.hull.addBox(0, spec.floorY+conH*0.5, conZ, conW, conH, conD)
	// Rescue orange patrol band around center console.
	mats.accent.addBox(0, spec.floorY+conH*0.66, conZ, conW+0.02, 0.12, conD+0.02)

	// Console helm instruments, chartplotter screen, steering wheel & throttle levers.
	mats.engine.addBox(0, conTopY-0.14, conZ+conD*0.5+0.02, conW*0.86, 0.24, 0.08)
	mats.navStarboard.addBox(-conW*0.18, conTopY-0.12, conZ+conD*0.5+0.065, 0.26, 0.16, 0.015)
	mspbtAddSteeringWheel(mats, conW*0.20, conTopY-0.16, conZ+conD*0.5+0.18, 0.17)
	mspbtAddThrottleLevers(mats, conW*0.38, conTopY-0.04, conZ+conD*0.5-0.06, opts.Engines)

	// Center console windscreen.
	mspbtAddWrapWindshield(mats, conTopY, conZ-conD*0.36, conW*0.48, 0.36, 0.42, 0.14, true)

	// 4. Dual patrol leaning-post bolster seats behind center console.
	seatZ := conZ + conD*0.5 + 0.62
	mats.chrome.addCylinderY(-conW*0.38, spec.floorY, seatZ, 0.024, 0.76, 8)
	mats.chrome.addCylinderY(conW*0.38, spec.floorY, seatZ, 0.024, 0.76, 8)
	mats.upholstery.addBox(0, spec.floorY+0.74, seatZ, conW*0.92, 0.18, 0.36)
	mats.upholstery.addBox(0, spec.floorY+1.00, seatZ+0.16, conW*0.92, 0.34, 0.12)

	// 5. Tubular stainless T-top canopy frame, hardtop roof, radar dome, antennas & strobe lightbar.
	roofY := math.Max(conTopY+0.88, h-0.36)
	roofW := conW * 1.38
	roofD := 1.85
	roofZ := conZ + 0.22

	// 4 vertical/angled stainless T-top support stanchions + cross-braces.
	postXs := []float64{-conW * 0.48, conW * 0.48}
	postZs := []float64{conZ - conD*0.34, conZ + conD*0.38}
	for _, px := range postXs {
		for _, pz := range postZs {
			mats.chrome.addStrut(
				[3]float64{px, spec.floorY + 0.05, pz},
				[3]float64{px * 1.18, roofY, pz + 0.12},
				0.026, 8,
			)
		}
		// Side longitudinal roof rail.
		mats.chrome.addStrut(
			[3]float64{px * 1.18, roofY, roofZ - roofD*0.46},
			[3]float64{px * 1.18, roofY, roofZ + roofD*0.46},
			0.024, 8,
		)
	}
	// Hardtop canopy slab.
	mats.hull.addBox(0, roofY+0.04, roofZ, roofW, 0.07, roofD)
	mats.accent.addBox(0, roofY+0.04, roofZ-roofD*0.48, roofW*0.94, 0.075, 0.06)

	// Marine radar dome (radome) on roof pedestal.
	radY := roofY + 0.12
	mats.chrome.addCylinderY(0, roofY+0.07, roofZ+0.18, 0.06, 0.10, 8)
	mats.hull.addCylinderY(0, radY+0.04, roofZ+0.18, 0.26, 0.16, 14)
	mats.chrome.addCylinderY(0, radY+0.20, roofZ+0.18, 0.22, 0.03, 14)

	// Patrol strobe lightbar mounted on leading edge of T-top (glows blue & red when -lit).
	barZ := roofZ - roofD*0.32
	barY := roofY + 0.13
	barW := roofW * 0.68
	mats.engine.addBox(0, barY-0.02, barZ, barW, 0.04, 0.14)
	mats.lightAccent.addBox(-barW*0.26, barY+0.035, barZ, barW*0.38, 0.085, 0.13)
	mats.navPort.addBox(barW*0.26, barY+0.035, barZ, barW*0.38, 0.085, 0.13)
	mats.chrome.addBox(0, barY+0.035, barZ, barW*0.14, 0.09, 0.14)

	// VHF whip antennas on rear corners of T-top.
	antJitter := 0.08 * (rng.float64() - 0.5)
	for _, side := range []float64{-1, 1} {
		mats.chrome.addStrut(
			[3]float64{side * roofW * 0.42, roofY + 0.07, roofZ + roofD*0.42},
			[3]float64{side * (roofW*0.46 + 0.05), roofY + 0.68 + antJitter, roofZ + roofD*0.56},
			0.009, 6,
		)
	}

	// Stainless transom motor crash-guard bar.
	guardX := st.halfBeam * 0.82
	mats.chrome.addStrut([3]float64{-guardX, st.sheerY, st.z}, [3]float64{-guardX, st.sheerY + 0.42, st.z + 0.12}, 0.026, 8)
	mats.chrome.addStrut([3]float64{guardX, st.sheerY, st.z}, [3]float64{guardX, st.sheerY + 0.42, st.z + 0.12}, 0.026, 8)
	mats.chrome.addStrut([3]float64{-guardX, st.sheerY + 0.42, st.z + 0.12}, [3]float64{guardX, st.sheerY + 0.42, st.z + 0.12}, 0.026, 8)

	// 6. Heavy-duty patrol outboards & bow navigation lights.
	mspbtAddOutboardMotors(mats, st.z, st.sheerY-0.08, st.halfBeam*2.0, opts.Engines, 1.02)
	mspbtAddNavLights(mats, stations, 0.20, 0.48)
}

// =============================================================================
// Grounding & Geometry Primitives
// =============================================================================

func mspbtGroundAssembly(mats *mspbtMaterials) {
	all := []*mspbtSubmesh{
		mats.hull, mats.deck, mats.accent, mats.chrome, mats.upholstery,
		mats.engine, mats.glass, mats.navPort, mats.navStarboard, mats.lightAccent,
	}
	minY := math.Inf(1)
	for _, sub := range all {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	shift := float32(-minY)
	for _, sub := range all {
		for i := range sub.positions {
			sub.positions[i].Y += shift
		}
	}
}

type mspbtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mspbtSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mspbtNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mspbtSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mspbtSubmesh) addTriPts(p0, p1, p2, n [3]float64) {
	i0 := m.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], 1, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], 0.5, 1)
	m.addTri(i0, i1, i2)
}

func (m *mspbtSubmesh) addQuad(p0, p1, p2, p3, n [3]float64) {
	i0 := m.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], 1, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], 1, 1)
	i3 := m.addVertex(p3[0], p3[1], p3[2], n[0], n[1], n[2], 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mspbtSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	m.addTaperedBox(cx, cy, cz, sx, sx, sy, sz, sz)
}

func (m *mspbtSubmesh) addTaperedBox(cx, cy, cz, botW, topW, hY, botD, topD float64) {
	if hY <= 0 || (botW <= 0 && topW <= 0) || (botD <= 0 && topD <= 0) {
		return
	}
	hy := hY * 0.5
	bhx, bhz := botW*0.5, botD*0.5
	thx, thz := topW*0.5, topD*0.5

	p0 := [3]float64{cx - bhx, cy - hy, cz - bhz}
	p1 := [3]float64{cx + bhx, cy - hy, cz - bhz}
	p2 := [3]float64{cx + thx, cy + hy, cz - thz}
	p3 := [3]float64{cx - thx, cy + hy, cz - thz}
	p4 := [3]float64{cx - bhx, cy - hy, cz + bhz}
	p5 := [3]float64{cx + bhx, cy - hy, cz + bhz}
	p6 := [3]float64{cx + thx, cy + hy, cz + thz}
	p7 := [3]float64{cx - thx, cy + hy, cz + thz}

	m.addQuad(p7, p6, p2, p3, [3]float64{0, 1, 0})
	m.addQuad(p0, p1, p5, p4, [3]float64{0, -1, 0})
	m.addQuad(p4, p5, p6, p7, mspbtFaceNormal(p4, p5, p6))
	m.addQuad(p1, p0, p3, p2, mspbtFaceNormal(p1, p0, p3))
	m.addQuad(p5, p1, p2, p6, mspbtFaceNormal(p5, p1, p2))
	m.addQuad(p0, p4, p7, p3, mspbtFaceNormal(p0, p4, p7))
}

func (m *mspbtSubmesh) addCylinderY(cx, baseY, cz, radius, height float64, segs int) {
	m.addStrut([3]float64{cx, baseY, cz}, [3]float64{cx, baseY + height, cz}, radius, segs)
}

func (m *mspbtSubmesh) addCylinderZ(cx, cy, startZ, radius, length float64, segs int) {
	m.addStrut([3]float64{cx, cy, startZ}, [3]float64{cx, cy, startZ + length}, radius, segs)
}

func (m *mspbtSubmesh) addStrut(p0, p1 [3]float64, radius float64, segs int) {
	if segs < 3 {
		segs = 3
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 || radius <= 0 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.9 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mspbtNormalize3(refY*az-refZ*ay, refZ*ax-refX*az, refX*ay-refY*ax)
	vx, vy, vz := ay*uz-az*uy, az*ux-ax*uz, ax*uy-ay*ux

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		uFrac := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * uFrac
		ca, sa := math.Cos(ang), math.Sin(ang)
		nx := ux*ca + vx*sa
		ny := uy*ca + vy*sa
		nz := uz*ca + vz*sa
		ring0[i] = m.addVertex(p0[0]+nx*radius, p0[1]+ny*radius, p0[2]+nz*radius, nx, ny, nz, uFrac, 0)
		ring1[i] = m.addVertex(p1[0]+nx*radius, p1[1]+ny*radius, p1[2]+nz*radius, nx, ny, nz, uFrac, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	botCenter := m.addVertex(p0[0], p0[1], p0[2], -ax, -ay, -az, 0.5, 0.5)
	botRing := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		botRing[i] = m.addVertex(p0[0]+rx*radius, p0[1]+ry*radius, p0[2]+rz*radius, -ax, -ay, -az, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		m.addTri(botCenter, botRing[next], botRing[i])
	}

	topCenter := m.addVertex(p1[0], p1[1], p1[2], ax, ay, az, 0.5, 0.5)
	topRing := make([]uint32, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ux*ca + vx*sa
		ry := uy*ca + vy*sa
		rz := uz*ca + vz*sa
		topRing[i] = m.addVertex(p1[0]+rx*radius, p1[1]+ry*radius, p1[2]+rz*radius, ax, ay, az, 0.5+0.5*ca, 0.5+0.5*sa)
	}
	for i := 0; i < segs; i++ {
		next := (i + 1) % segs
		m.addTri(topCenter, topRing[i], topRing[next])
	}
}

func (m *mspbtSubmesh) addSphere(cx, cy, cz, radius float64, segs int) {
	if radius <= 0 {
		return
	}
	if segs < 4 {
		segs = 4
	}
	rings := segs / 2
	if rings < 3 {
		rings = 3
	}
	grid := make([][]uint32, rings+1)
	for r := 0; r <= rings; r++ {
		vFrac := float64(r) / float64(rings)
		phi := vFrac * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		row := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			uFrac := float64(s) / float64(segs)
			theta := uFrac * 2.0 * math.Pi
			nx := sp * math.Cos(theta)
			ny := cp
			nz := sp * math.Sin(theta)
			row[s] = m.addVertex(cx+nx*radius, cy+ny*radius, cz+nz*radius, nx, ny, nz, uFrac, vFrac)
		}
		grid[r] = row
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := grid[r][s]
			b := grid[r][s+1]
			c := grid[r+1][s+1]
			d := grid[r+1][s]
			if r > 0 {
				m.addTri(a, b, c)
			}
			if r < rings-1 {
				m.addTri(a, c, d)
			}
		}
	}
}

func mspbtFaceNormal(p0, p1, p2 [3]float64) [3]float64 {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := mspbtNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
	return [3]float64{nx, ny, nz}
}

type mspbtRNG struct {
	state uint64
}

func mspbtNewRNG(seed int64) *mspbtRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mspbtRNG{state: s}
}

func (r *mspbtRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mspbtRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mspbtNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mspbtIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mspbtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mspbtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshspeedboat-*.tmp")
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
