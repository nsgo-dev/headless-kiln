package meshso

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
	mslraStyleGround  = "ground"
	mslraStyleOrbital = "orbital"
	mslraStyleCamp    = "camp"

	mslraMatMonocrystalline = "monocrystalline"
	mslraMatPolycrystalline = "polycrystalline"
	mslraMatOrbitalGold     = "orbital-gold"
	mslraMatTacticalMatte   = "tactical-matte"

	mslraDefaultStyle  = mslraStyleGround
	mslraDefaultWidth  = 4.8
	mslraDefaultDepth  = 2.6
	mslraDefaultHeight = 2.8
	mslraDefaultTilt   = 32.0
	mslraDefaultLit    = true
	mslraDefaultSeed   = int64(1)

	mslraMinWidth  = 0.6
	mslraMaxWidth  = 40.0
	mslraMinDepth  = 0.4
	mslraMaxDepth  = 25.0
	mslraMinHeight = 0.3
	mslraMaxHeight = 15.0
	mslraMinTilt   = -85.0
	mslraMaxTilt   = 85.0
)

var MeshsolararrayCommand = &clikit.Command{
	Name:    "meshsolararray",
	Summary: "Generate procedural ground-mount tracking solar farm, deployable orbital gold-foil wing, off-grid camp, base-building panel row, sun tracker, rooftop rack, portable charger, spacecraft wing, outpost pod, station dual wing, and hex-petal heliostat solar array GLBs",
	Define:  mslraDefine,
}

type mslraOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Tilt     float64
	Material string
	Lit      bool
	Seed     int64
}

type mslraReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Tilt      float64    `json:"tilt"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mslraResult struct {
	clikit.Result
	mslraReport
}

func mslraDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		tilt     float64
		material string
		lit      bool
		seed     int64
		asJSON   bool
		panels   int
		panel    mslrFlags
		pod      mslpFlags
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mslraDefaultStyle, "solar array `style`: ground, orbital, or camp; panel-row, tracker, rooftop, portable or wing for the base-building panel row, sun-tracking pedestal, rooftop rack, portable camp charger and spacecraft solar wing, which take -panels 1 to 6, -tilt 0 to 75, -yaw and the color flags and default to 3 panels at 30 degrees; or outpost, dual-wing or hex-petal for the deployable outpost power pod, space-station dual wing and hex-petal heliostat, which take -panels 2 to 8, -tilt -60 to 60 and -deploy and default to 3.6 x 2.2 x 2.8 m at 28 degrees")
	fs.Float64Var(&width, "width", mslraDefaultWidth, "overall array `width` in meters (0.6..40.0)")
	fs.Float64Var(&depth, "depth", mslraDefaultDepth, "overall array `depth` in meters (0.4..25.0)")
	fs.Float64Var(&height, "height", mslraDefaultHeight, "overall installation `height` in meters (0.3..15.0)")
	fs.Float64Var(&tilt, "tilt", mslraDefaultTilt, "panel elevation `tilt` angle in degrees (-85..85)")
	fs.StringVar(&material, "material", "", "material `preset`: monocrystalline, polycrystalline, orbital-gold, or tactical-matte (empty uses style default)")
	fs.BoolVar(&lit, "lit", mslraDefaultLit, "illuminate inverter charge-status and telemetry LEDs")
	fs.Int64Var(&seed, "seed", mslraDefaultSeed, "deterministic PRNG `seed` for cell variation and cable routing")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.IntVar(&panels, "panels", 0, "with -style panel-row, tracker, rooftop, portable or wing, number of side-by-side panel `modules` (1..6); with -style outpost, dual-wing or hex-petal, photovoltaic panels per wing or petals for hex-petal (2..8); style default when omitted")
	panel.define(fs)
	pod.define(fs)

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh solararray takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh solararray needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if _, ok := mslrStyles[style]; ok {
			return mslrRun(a, set, mslrArgs{style: style, panels: panels, tilt: tilt, out: outPath, asJSON: asJSON, flags: panel})
		}
		if _, ok := mslpStyles[style]; ok {
			return mslpRun(a, set, mslpArgs{
				style: style, width: width, depth: depth, height: height, panels: panels, tilt: tilt, seed: seed, out: outPath, asJSON: asJSON, flags: pod,
			})
		}
		if !mslraValidStyle(style) {
			return clikit.Usagef("-style must be ground, orbital, camp, panel-row, tracker, rooftop, portable, wing, outpost, dual-wing, or hex-petal, got %q", style)
		}
		for _, names := range [][]string{{"panels"}, mslrOnly, mslpOnly} {
			for _, name := range names {
				if set[name] {
					return clikit.Usagef("-%s does not apply to -style %s", name, style)
				}
			}
		}

		if !mslraIsFinite(width) || width < mslraMinWidth || width > mslraMaxWidth {
			return clikit.Usagef("-width must be in [%.1f, %.1f], got %v", mslraMinWidth, mslraMaxWidth, width)
		}
		if !mslraIsFinite(depth) || depth < mslraMinDepth || depth > mslraMaxDepth {
			return clikit.Usagef("-depth must be in [%.1f, %.1f], got %v", mslraMinDepth, mslraMaxDepth, depth)
		}
		if !mslraIsFinite(height) || height < mslraMinHeight || height > mslraMaxHeight {
			return clikit.Usagef("-height must be in [%.1f, %.1f], got %v", mslraMinHeight, mslraMaxHeight, height)
		}
		if !mslraIsFinite(tilt) || tilt < mslraMinTilt || tilt > mslraMaxTilt {
			return clikit.Usagef("-tilt must be in [%.1f, %.1f], got %v", mslraMinTilt, mslraMaxTilt, tilt)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material == "" {
			material = mslraDefaultMaterialForStyle(style)
		} else if !mslraValidMaterial(material) {
			return clikit.Usagef("-material must be monocrystalline, polycrystalline, orbital-gold, or tactical-matte, got %q", material)
		}

		opts := mslraOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Tilt:     tilt,
			Material: material,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mslraWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mslraResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshsolararray"},
			mslraReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, width=%.2f, depth=%.2f, height=%.2f, tilt=%.1f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Tilt, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mslraValidStyle(style string) bool {
	switch style {
	case mslraStyleGround, mslraStyleOrbital, mslraStyleCamp:
		return true
	default:
		return false
	}
}

func mslraValidMaterial(mat string) bool {
	switch mat {
	case mslraMatMonocrystalline, mslraMatPolycrystalline, mslraMatOrbitalGold, mslraMatTacticalMatte:
		return true
	default:
		return false
	}
}

func mslraDefaultMaterialForStyle(style string) string {
	switch style {
	case mslraStyleOrbital:
		return mslraMatOrbitalGold
	case mslraStyleCamp:
		return mslraMatTacticalMatte
	default:
		return mslraMatMonocrystalline
	}
}

type mslraMaterials struct {
	cell     *mslraSubmesh
	busbar   *mslraSubmesh
	mullion  *mslraSubmesh
	steel    *mslraSubmesh
	accent   *mslraSubmesh
	inverter *mslraSubmesh
	cable    *mslraSubmesh
	ledGood  *mslraSubmesh
	ledAlert *mslraSubmesh
}

func mslraBuild(opts mslraOptions) (*scenemodel.Built, mslraReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mslraDefaultStyle
	}
	if !mslraValidStyle(style) {
		return nil, mslraReport{}, fmt.Errorf("gen mesh solararray: unsupported style %q", opts.Style)
	}

	matPreset := strings.ToLower(strings.TrimSpace(opts.Material))
	if matPreset == "" {
		matPreset = mslraDefaultMaterialForStyle(style)
	}
	if !mslraValidMaterial(matPreset) {
		return nil, mslraReport{}, fmt.Errorf("gen mesh solararray: unsupported material preset %q", opts.Material)
	}

	if !mslraIsFinite(opts.Width) || opts.Width < mslraMinWidth || opts.Width > mslraMaxWidth {
		return nil, mslraReport{}, fmt.Errorf("gen mesh solararray: width out of range: %v", opts.Width)
	}
	if !mslraIsFinite(opts.Depth) || opts.Depth < mslraMinDepth || opts.Depth > mslraMaxDepth {
		return nil, mslraReport{}, fmt.Errorf("gen mesh solararray: depth out of range: %v", opts.Depth)
	}
	if !mslraIsFinite(opts.Height) || opts.Height < mslraMinHeight || opts.Height > mslraMaxHeight {
		return nil, mslraReport{}, fmt.Errorf("gen mesh solararray: height out of range: %v", opts.Height)
	}
	if !mslraIsFinite(opts.Tilt) || opts.Tilt < mslraMinTilt || opts.Tilt > mslraMaxTilt {
		return nil, mslraReport{}, fmt.Errorf("gen mesh solararray: tilt out of range: %v", opts.Tilt)
	}

	mats := &mslraMaterials{
		cell:     &mslraSubmesh{},
		busbar:   &mslraSubmesh{},
		mullion:  &mslraSubmesh{},
		steel:    &mslraSubmesh{},
		accent:   &mslraSubmesh{},
		inverter: &mslraSubmesh{},
		cable:    &mslraSubmesh{},
		ledGood:  &mslraSubmesh{},
		ledAlert: &mslraSubmesh{},
	}
	rng := mslraNewRNG(opts.Seed)

	switch style {
	case mslraStyleGround:
		mslraBuildGroundArray(opts, rng, mats)
	case mslraStyleOrbital:
		mslraBuildOrbitalWing(opts, rng, mats)
	case mslraStyleCamp:
		mslraBuildCampStation(opts, rng, mats)
	}

	mslraGroundAssembly(mats)

	matDefs := mslraMaterialDefs(style, matPreset, opts.Lit, mats)
	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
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
	node := scene3d.NewNode("solar_array")
	if err := root.AddChild(node); err != nil {
		return nil, mslraReport{}, fmt.Errorf("gen mesh solararray: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"solar_array": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "solar_array",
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

	rep := mslraReport{
		Style:     style,
		Material:  matPreset,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Tilt:      opts.Tilt,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mslraCleanVec3(bMin),
		BoundsMax: mslraCleanVec3(bMax),
	}
	return built, rep, nil
}

func mslraWriteGLB(outPath string, opts mslraOptions) (mslraReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mslraReport{}, errors.New("gen mesh solararray: output path is required")
	}
	built, rep, err := mslraBuild(opts)
	if err != nil {
		return mslraReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mslraReport{}, fmt.Errorf("gen mesh solararray: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mslraReport{}, fmt.Errorf("gen mesh solararray: mkdir: %w", err)
	}
	if err := mslraWriteFileAtomic(outPath, glbBytes); err != nil {
		return mslraReport{}, fmt.Errorf("gen mesh solararray: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

type mslraMatDef struct {
	sub *mslraSubmesh
	mat scenemodel.Material
}

func mslraMaterialDefs(style, preset string, lit bool, mats *mslraMaterials) []mslraMatDef {
	// Default monocrystalline deep blue-black silicon cells.
	cellColor := math3d.Vec4{X: 0.05, Y: 0.08, Z: 0.16, W: 1.0}
	cellRough := float32(0.14)
	cellMetal := float32(0.28)
	mullionColor := math3d.Vec4{X: 0.78, Y: 0.81, Z: 0.85, W: 1.0}
	mullionRough := float32(0.26)
	mullionMetal := float32(0.86)
	steelColor := math3d.Vec4{X: 0.34, Y: 0.37, Z: 0.41, W: 1.0}
	steelRough := float32(0.40)
	steelMetal := float32(0.80)
	inverterColor := math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.88, W: 1.0}
	inverterRough := float32(0.36)
	inverterMetal := float32(0.35)

	switch preset {
	case mslraMatPolycrystalline:
		cellColor = math3d.Vec4{X: 0.08, Y: 0.18, Z: 0.42, W: 1.0}
		cellRough = 0.18
		cellMetal = 0.24
	case mslraMatOrbitalGold:
		cellColor = math3d.Vec4{X: 0.06, Y: 0.09, Z: 0.22, W: 1.0}
		cellRough = 0.12
		cellMetal = 0.34
		mullionColor = math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.88, W: 1.0}
		mullionRough = 0.22
		mullionMetal = 0.90
		inverterColor = math3d.Vec4{X: 0.76, Y: 0.78, Z: 0.80, W: 1.0}
		inverterRough = 0.28
		inverterMetal = 0.65
	case mslraMatTacticalMatte:
		cellColor = math3d.Vec4{X: 0.06, Y: 0.07, Z: 0.10, W: 1.0}
		cellRough = 0.24
		cellMetal = 0.18
		mullionColor = math3d.Vec4{X: 0.24, Y: 0.27, Z: 0.22, W: 1.0}
		mullionRough = 0.56
		mullionMetal = 0.48
		steelColor = math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.18, W: 1.0}
		steelRough = 0.52
		steelMetal = 0.62
		inverterColor = math3d.Vec4{X: 0.28, Y: 0.32, Z: 0.24, W: 1.0}
		inverterRough = 0.60
		inverterMetal = 0.20
	}

	// Style-specific accent material: reinforced concrete (ground), Kapton gold foil (orbital), rugged polymer (camp).
	accentColor := math3d.Vec4{X: 0.58, Y: 0.57, Z: 0.54, W: 1.0}
	accentRough := float32(0.86)
	accentMetal := float32(0.04)
	switch style {
	case mslraStyleOrbital:
		accentColor = math3d.Vec4{X: 0.92, Y: 0.70, Z: 0.18, W: 1.0}
		accentRough = 0.22
		accentMetal = 0.94
	case mslraStyleCamp:
		accentColor = math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.16, W: 1.0}
		accentRough = 0.76
		accentMetal = 0.08
	}

	// If orbital-gold preset is chosen on non-orbital styles, tint accent metallic gold-brass.
	if preset == mslraMatOrbitalGold && style != mslraStyleOrbital {
		accentColor = math3d.Vec4{X: 0.86, Y: 0.66, Z: 0.22, W: 1.0}
		accentRough = 0.28
		accentMetal = 0.88
	}

	ledGoodColor := math3d.Vec4{X: 0.06, Y: 0.28, Z: 0.12, W: 1.0}
	ledGoodEmissive := math3d.Vec3{}
	ledAlertColor := math3d.Vec4{X: 0.36, Y: 0.20, Z: 0.04, W: 1.0}
	ledAlertEmissive := math3d.Vec3{}
	if lit {
		ledGoodColor = math3d.Vec4{X: 0.16, Y: 0.98, Z: 0.42, W: 1.0}
		ledGoodEmissive = math3d.Vec3{X: 0.30, Y: 2.8, Z: 0.85}
		ledAlertColor = math3d.Vec4{X: 1.0, Y: 0.62, Z: 0.10, W: 1.0}
		ledAlertEmissive = math3d.Vec3{X: 2.6, Y: 1.4, Z: 0.18}
	}

	return []mslraMatDef{
		{
			sub: mats.cell,
			mat: scenemodel.Material{
				Name:               "solar_cell",
				BaseColor:          cellColor,
				Roughness:          cellRough,
				Metallic:           cellMetal,
				Clearcoat:          0.78,
				ClearcoatRoughness: 0.10,
			},
		},
		{
			sub: mats.busbar,
			mat: scenemodel.Material{
				Name:      "solar_busbar",
				BaseColor: math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.93, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.96,
			},
		},
		{
			sub: mats.mullion,
			mat: scenemodel.Material{
				Name:      "solar_mullion",
				BaseColor: mullionColor,
				Roughness: mullionRough,
				Metallic:  mullionMetal,
			},
		},
		{
			sub: mats.steel,
			mat: scenemodel.Material{
				Name:      "solar_steel",
				BaseColor: steelColor,
				Roughness: steelRough,
				Metallic:  steelMetal,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      "solar_accent",
				BaseColor: accentColor,
				Roughness: accentRough,
				Metallic:  accentMetal,
			},
		},
		{
			sub: mats.inverter,
			mat: scenemodel.Material{
				Name:      "solar_inverter",
				BaseColor: inverterColor,
				Roughness: inverterRough,
				Metallic:  inverterMetal,
			},
		},
		{
			sub: mats.cable,
			mat: scenemodel.Material{
				Name:      "solar_cable",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.09, Z: 0.10, W: 1.0},
				Roughness: 0.70,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.ledGood,
			mat: scenemodel.Material{
				Name:      "solar_led_charge",
				BaseColor: ledGoodColor,
				Roughness: 0.18,
				Metallic:  0.05,
				Emissive:  ledGoodEmissive,
			},
		},
		{
			sub: mats.ledAlert,
			mat: scenemodel.Material{
				Name:      "solar_led_status",
				BaseColor: ledAlertColor,
				Roughness: 0.18,
				Metallic:  0.05,
				Emissive:  ledAlertEmissive,
			},
		},
	}
}

// ============================================================================
// Style 1: Ground-Mount Dual-Axis Tracking Solar Farm Array
// ============================================================================

func mslraBuildGroundArray(opts mslraOptions, rng *mslraRNG, mats *mslraMaterials) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	tiltRad := opts.Tilt * math.Pi / 180.0

	// Ground pedestal geometry sized proportionally to array dimensions.
	footW := math.Max(0.70, math.Min(w*0.28, 1.80))
	footD := math.Max(0.70, math.Min(d*0.42, 1.80))
	footH := math.Max(0.22, math.Min(h*0.14, 0.45))

	// Stepped reinforced concrete footing pad.
	mslraAddBox(mats.accent, mslraV3(0, footH*0.35, 0), footW, footH*0.70, footD)
	mslraAddBox(mats.accent, mslraV3(0, footH*0.85, 0), footW*0.78, footH*0.30, footD*0.78)

	// Steel anchor baseplate and corner anchor bolts.
	plateW := footW * 0.54
	plateD := footD * 0.54
	plateH := 0.045
	plateY := footH + plateH*0.5
	mslraAddBox(mats.steel, mslraV3(0, plateY, 0), plateW, plateH, plateD)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * plateW * 0.38
			bz := sz * plateD * 0.38
			mslraAddCylinder(mats.steel, mslraV3(bx, footH+plateH, bz), mslraV3(bx, footH+plateH+0.055, bz), 0.022, 0.022, 6)
			// Triangular gusset ribs from baseplate to mast.
			mslraAddOrientedBox(
				mats.steel,
				mslraV3(bx*0.55, footH+plateH+0.12, bz*0.55),
				mslraV3Norm(mslraV3(sx, 0, sz)),
				mslraV3(0, 1, 0),
				mslraV3Norm(mslraV3(-sz, 0, sx)),
				plateW*0.32, 0.24, 0.025,
			)
		}
	}

	// Main tubular steel mast and azimuth slewing ring gear.
	mastR := math.Max(0.085, math.Min(w*0.032, 0.22))
	pivotY := math.Max(footH+0.55, h*0.64)
	slewY := pivotY - mastR*2.1
	mslraAddCylinder(mats.steel, mslraV3(0, footH+plateH, 0), mslraV3(0, slewY, 0), mastR*1.12, mastR, 16)
	// Azimuth slewing drive housing & worm-gear motor pod.
	mslraAddCylinder(mats.steel, mslraV3(0, slewY, 0), mslraV3(0, slewY+mastR*1.2, 0), mastR*1.55, mastR*1.55, 16)
	mslraAddCylinder(mats.mullion, mslraV3(mastR*1.2, slewY+mastR*0.6, 0), mslraV3(mastR*2.5, slewY+mastR*0.6, 0), mastR*0.55, mastR*0.52, 12)

	// Dual-axis elevation yoke bracket & pivot axle.
	yokeSpan := math.Max(0.32, mastR*3.4)
	mslraAddBox(mats.steel, mslraV3(0, slewY+mastR*1.45, 0), yokeSpan, mastR*0.55, mastR*1.4)
	for _, sx := range []float64{-1, 1} {
		mslraAddBox(mats.steel, mslraV3(sx*(yokeSpan*0.44), pivotY-mastR*0.25, 0), mastR*0.42, mastR*1.6, mastR*1.25)
	}
	mslraAddCylinder(mats.mullion, mslraV3(-yokeSpan*0.56, pivotY, 0), mslraV3(yokeSpan*0.56, pivotY, 0), mastR*0.38, mastR*0.38, 12)

	// Tilted array local coordinate frame:
	// right = +X, up = along panel depth sloped by tiltRad, normal = facing sky/sun (+Y rotated toward +Z).
	right := mslraV3(1, 0, 0)
	up := mslraV3(0, math.Sin(tiltRad), -math.Cos(tiltRad))
	normal := mslraV3(0, math.Cos(tiltRad), math.Sin(tiltRad))

	// Panel center sits slightly above pivotY along the normal so the torque tube clears the yoke.
	panelThickness := 0.055
	rackOffset := mastR*1.25 + panelThickness*0.5
	panelOrigin := mslraV3Add(mslraV3(0, pivotY, 0), mslraV3Scale(normal, rackOffset))

	// Primary horizontal torque tube behind panels.
	torquePos := mslraV3Add(mslraV3(0, pivotY, 0), mslraV3Scale(normal, mastR*0.55))
	mslraAddCylinder(
		mats.steel,
		mslraV3Add(torquePos, mslraV3Scale(right, -w*0.47)),
		mslraV3Add(torquePos, mslraV3Scale(right, w*0.47)),
		mastR*0.56, mastR*0.56, 12,
	)

	// Cross-purlin I-beams running along panel depth.
	purlinCount := mslraClampInt(int(math.Round(w/1.15)), 2, 7)
	for i := 0; i < purlinCount; i++ {
		t := 0.0
		if purlinCount > 1 {
			t = -0.44 + 0.88*float64(i)/float64(purlinCount-1)
		}
		pCenter := mslraV3Add(
			mslraV3Add(mslraV3(0, pivotY, 0), mslraV3Scale(normal, mastR*0.98)),
			mslraV3Scale(right, t*w),
		)
		mslraAddOrientedBox(mats.steel, pCenter, right, up, normal, 0.055, d*0.92, 0.065)
	}

	// Elevation hydraulic linear actuator piston connecting lower mast collar to rear of tilted rack.
	actBase := mslraV3(0, footH+plateH+(pivotY-footH)*0.36, -mastR*1.15)
	actTop := mslraV3Add(
		mslraV3Add(mslraV3(0, pivotY, 0), mslraV3Scale(up, -d*0.26)),
		mslraV3Scale(normal, mastR*0.45),
	)
	actMid := mslraV3Add(actBase, mslraV3Scale(mslraV3Sub(actTop, actBase), 0.56))
	mslraAddCylinder(mats.steel, actBase, actMid, mastR*0.42, mastR*0.42, 10)
	mslraAddCylinder(mats.busbar, actMid, actTop, mastR*0.24, mastR*0.24, 10)
	mslraAddSphere(mats.steel, actBase, mastR*0.48, mastR*0.48, mastR*0.48, 8, 6)
	mslraAddSphere(mats.steel, actTop, mastR*0.36, mastR*0.36, mastR*0.36, 8, 6)

	// Build the multi-panel PV cell array with mullions and silver busbars.
	panelCols := mslraClampInt(int(math.Round(w/1.15)), 2, 10)
	panelRows := mslraClampInt(int(math.Round(d/1.25)), 1, 5)
	mslraBuildPanelBank(mats, rng, panelOrigin, right, up, normal, w, d, panelThickness, panelCols, panelRows, 4, 6)

	// Mast-mounted junction inverter box with cooling fins, conduit, power cables, and glowing charge LEDs.
	invW := math.Max(0.32, math.Min(w*0.10, 0.56))
	invH := math.Max(0.40, math.Min(h*0.22, 0.68))
	invD := math.Max(0.18, invW*0.46)
	invX := mastR + invD*0.58
	invY := footH + plateH + invH*0.65
	invZ := 0.0
	invCenter := mslraV3(invX, invY, invZ)
	mslraBuildInverterBox(mats, invCenter, mslraV3(0, 0, 1), mslraV3(0, 1, 0), mslraV3(1, 0, 0), invW, invH, invD, true)

	// Twin draped DC power cables from rear of panel rack into inverter top glands, plus AC conduit into footing.
	cableSag := 0.08 + rng.Float64()*0.07
	for idx, side := range []float64{-0.22, 0.22} {
		start := mslraV3Add(
			mslraV3Add(mslraV3(0, pivotY, 0), mslraV3Scale(right, side*w*0.35)),
			mslraV3Scale(normal, mastR*0.45),
		)
		end := mslraV3(invX, invY+invH*0.52, invZ+side*invW*0.6)
		mid1 := mslraV3(
			float64(start.X)*0.6+float64(end.X)*0.4,
			float64(start.Y)*0.65+float64(end.Y)*0.35-cableSag,
			float64(start.Z)*0.6+float64(end.Z)*0.4+(float64(idx)-0.5)*0.05,
		)
		mid2 := mslraV3(
			float64(end.X)+0.06,
			float64(end.Y)+0.14,
			float64(end.Z),
		)
		mslraAddTube(mats.cable, []math3d.Vec3{start, mid1, mid2, end}, 0.014, 8)
	}
	// AC output conduit from bottom of inverter into concrete footing.
	mslraAddTube(mats.cable, []math3d.Vec3{
		mslraV3(invX, invY-invH*0.50, invZ),
		mslraV3(invX, footH+0.12, invZ),
		mslraV3(invX*0.72, footH*0.92, invZ),
	}, 0.020, 8)
}

// ============================================================================
// Style 2: Deployable Spacecraft/Satellite Gold-Foil Wing Array
// ============================================================================

func mslraBuildOrbitalWing(opts mslraOptions, rng *mslraRNG, mats *mslraMaterials) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	tiltRad := opts.Tilt * math.Pi / 180.0

	// Central satellite docking bulkhead wrapped in faceted Kapton gold MLI foil.
	hubR := math.Max(0.32, math.Min(math.Min(w, h)*0.22, 0.95))
	hubH := math.Max(0.65, math.Min(h*0.78, hubR*2.4))
	hubY := hubH * 0.55

	mslraAddOctagonPrism(mats.accent, mslraV3(0, hubY, 0), hubR, hubH)
	// Metallic structural end rings and docking collar on top/bottom of hub.
	mslraAddCylinder(mats.steel, mslraV3(0, hubY-hubH*0.5-0.06, 0), mslraV3(0, hubY-hubH*0.5, 0), hubR*0.84, hubR*0.92, 16)
	mslraAddCylinder(mats.mullion, mslraV3(0, hubY+hubH*0.5, 0), mslraV3(0, hubY+hubH*0.5+0.10, 0), hubR*0.88, hubR*0.72, 16)
	mslraAddCylinder(mats.steel, mslraV3(0, hubY+hubH*0.5+0.10, 0), mslraV3(0, hubY+hubH*0.5+0.18, 0), hubR*0.52, hubR*0.52, 16)

	// Faceted gold thermal foil louver panels around the hub perimeter.
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		dir := mslraV3(math.Cos(ang), 0, math.Sin(ang))
		tan := mslraV3(-math.Sin(ang), 0, math.Cos(ang))
		p := mslraV3Add(mslraV3(0, hubY, 0), mslraV3Scale(dir, hubR*0.96))
		mslraAddOrientedBox(mats.accent, p, tan, mslraV3(0, 1, 0), dir, hubR*0.52, hubH*0.74, 0.03)
	}

	// Rotary solar-array drive assembly (SADA) gimbals on both sides (+X and -X).
	wingSpan := math.Max(0.8, (w-hubR*2.2)*0.5)
	trussLen := math.Max(0.32, wingSpan*0.26)
	panelSpan := math.Max(0.55, wingSpan-trussLen)
	wingDepth := math.Max(0.45, d*0.88)

	right := mslraV3(1, 0, 0)
	up := mslraV3(0, math.Cos(tiltRad), math.Sin(tiltRad))
	normal := mslraV3(0, -math.Sin(tiltRad), math.Cos(tiltRad))

	for _, side := range []float64{-1, 1} {
		sadaStart := mslraV3(side*hubR*0.95, hubY, 0)
		sadaEnd := mslraV3(side*(hubR+0.20), hubY, 0)
		mslraAddCylinder(mats.steel, sadaStart, sadaEnd, hubR*0.26, hubR*0.22, 12)

		// Articulated triangular lattice truss boom extending outward from SADA.
		trussStart := float64(sadaEnd.X)
		trussEnd := side * (hubR + 0.20 + trussLen)
		bays := mslraClampInt(int(math.Round(trussLen/0.22)), 2, 6)
		triR := math.Max(0.06, math.Min(wingDepth*0.14, 0.16))
		chordR := math.Max(0.011, triR*0.14)

		// Three longitudinal chords arranged in an equilateral triangle in YZ plane.
		triPts := func(x float64) [3]math3d.Vec3 {
			var pts [3]math3d.Vec3
			for k := 0; k < 3; k++ {
				a := float64(k)*2.0*math.Pi/3.0 + math.Pi/6.0
				pts[k] = mslraV3(x, hubY+triR*math.Sin(a), triR*math.Cos(a))
			}
			return pts
		}
		pStart := triPts(trussStart)
		pEnd := triPts(trussEnd)
		for k := 0; k < 3; k++ {
			mslraAddCylinder(mats.mullion, pStart[k], pEnd[k], chordR, chordR, 8)
		}
		for b := 0; b <= bays; b++ {
			t := float64(b) / float64(bays)
			x := trussStart + (trussEnd-trussStart)*t
			ring := triPts(x)
			for k := 0; k < 3; k++ {
				mslraAddCylinder(mats.steel, ring[k], ring[(k+1)%3], chordR*0.75, chordR*0.75, 6)
			}
			if b < bays {
				tNext := float64(b+1) / float64(bays)
				xNext := trussStart + (trussEnd-trussStart)*tNext
				nextRing := triPts(xNext)
				for k := 0; k < 3; k++ {
					mslraAddCylinder(mats.steel, ring[k], nextRing[(k+1)%3], chordR*0.65, chordR*0.65, 6)
				}
			}
		}

		// Yoke spreader bar at root of solar blanket & tip tension spreader bar.
		rootX := trussEnd
		tipX := trussEnd + side*panelSpan
		mslraAddCylinder(
			mats.mullion,
			mslraV3Add(mslraV3(rootX, hubY, 0), mslraV3Scale(up, -wingDepth*0.52)),
			mslraV3Add(mslraV3(rootX, hubY, 0), mslraV3Scale(up, wingDepth*0.52)),
			chordR*1.4, chordR*1.4, 10,
		)
		mslraAddCylinder(
			mats.mullion,
			mslraV3Add(mslraV3(tipX, hubY, 0), mslraV3Scale(up, -wingDepth*0.52)),
			mslraV3Add(mslraV3(tipX, hubY, 0), mslraV3Scale(up, wingDepth*0.52)),
			chordR*1.2, chordR*1.2, 10,
		)

		// Folding blanket hinges along wing span.
		foldSections := mslraClampInt(int(math.Round(panelSpan/0.85)), 2, 5)
		for f := 1; f < foldSections; f++ {
			hx := rootX + side*panelSpan*float64(f)/float64(foldSections)
			for _, edge := range []float64{-0.48, 0.48} {
				hp := mslraV3Add(mslraV3(hx, hubY, 0), mslraV3Scale(up, edge*wingDepth))
				mslraAddSphere(mats.steel, hp, chordR*1.9, chordR*1.9, chordR*1.9, 8, 6)
			}
		}

		// Multi-segment deployable solar wing blanket with silver busbars & aluminum tension mullions.
		wingCenter := mslraV3((rootX+tipX)*0.5, hubY, 0)
		mslraBuildPanelBank(mats, rng, wingCenter, right, up, normal, panelSpan, wingDepth, 0.028, foldSections, 2, 3, 5)

		// Braided power umbilical routed from wing root along truss boom into hub avionics box.
		umbilicalJitter := (rng.Float64() - 0.5) * 0.03
		mslraAddTube(mats.cable, []math3d.Vec3{
			mslraV3(rootX, hubY-triR*0.65, 0.04),
			mslraV3((rootX+trussStart)*0.5, hubY-triR*1.05+umbilicalJitter, 0.06),
			mslraV3(side*(hubR*0.95), hubY-triR*0.80, hubR*0.35),
			mslraV3(side*(hubR*0.42), hubY-hubH*0.08, hubR*0.98),
		}, 0.013, 8)
	}

	// Avionics power-conditioning inverter box mounted on front face of the gold-foil hub.
	invW := math.Max(0.24, hubR*0.72)
	invH := math.Max(0.28, hubH*0.36)
	invD := math.Max(0.12, hubR*0.28)
	invCenter := mslraV3(0, hubY, hubR+invD*0.48)
	mslraBuildInverterBox(mats, invCenter, mslraV3(1, 0, 0), mslraV3(0, 1, 0), mslraV3(0, 0, 1), invW, invH, invD, true)
}

// ============================================================================
// Style 3: Off-Grid Survivalist Folding Camp Solar Station
// ============================================================================

func mslraBuildCampStation(opts mslraOptions, rng *mslraRNG, mats *mslraMaterials) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height
	tiltRad := opts.Tilt * math.Pi / 180.0

	// Camp station proportions: tilted folding suitcase panel bank on telescoping tripod legs + rugged battery/inverter pack.
	panelH := math.Max(0.35, h*0.58)
	right := mslraV3(1, 0, 0)
	up := mslraV3(0, math.Sin(tiltRad), -math.Cos(tiltRad))
	normal := mslraV3(0, math.Cos(tiltRad), math.Sin(tiltRad))

	panelCenter := mslraV3(0, panelH, 0)
	panelThick := 0.036

	// Folding suitcase hinges (2 or 3 folding leaves depending on width).
	leaves := mslraClampInt(int(math.Round(w/0.75)), 2, 4)
	mslraBuildPanelBank(mats, rng, panelCenter, right, up, normal, w, d, panelThick, leaves, 1, 3, 5)

	// Ruggedized rubber corner bumpers around the perimeter of the folding station.
	bumperSize := math.Max(0.045, math.Min(w, d)*0.065)
	for _, sx := range []float64{-1, 1} {
		for _, sy := range []float64{-1, 1} {
			cp := mslraV3Add(
				panelCenter,
				mslraV3Add(mslraV3Scale(right, sx*w*0.50), mslraV3Scale(up, sy*d*0.50)),
			)
			mslraAddOrientedBox(mats.accent, cp, right, up, normal, bumperSize, bumperSize, panelThick*1.45)
		}
	}

	// Folding barrel hinges between leaves and top carry handle.
	for i := 1; i < leaves; i++ {
		fx := -w*0.5 + w*float64(i)/float64(leaves)
		for _, hy := range []float64{-0.32, 0.32} {
			hp := mslraV3Add(
				panelCenter,
				mslraV3Add(mslraV3Scale(right, fx), mslraV3Scale(up, hy*d)),
			)
			mslraAddCylinder(
				mats.steel,
				mslraV3Add(hp, mslraV3Scale(up, -0.045)),
				mslraV3Add(hp, mslraV3Scale(up, 0.045)),
				0.014, 0.014, 8,
			)
		}
	}
	// Top carry handle centered on the top edge.
	handleBase := mslraV3Add(panelCenter, mslraV3Scale(up, d*0.51))
	handleSpan := math.Min(0.26, w*0.24)
	mslraAddTube(mats.accent, []math3d.Vec3{
		mslraV3Add(handleBase, mslraV3Scale(right, -handleSpan*0.5)),
		mslraV3Add(mslraV3Add(handleBase, mslraV3Scale(right, -handleSpan*0.42)), mslraV3Scale(up, 0.075)),
		mslraV3Add(mslraV3Add(handleBase, mslraV3Scale(right, handleSpan*0.42)), mslraV3Scale(up, 0.075)),
		mslraV3Add(handleBase, mslraV3Scale(right, handleSpan*0.5)),
	}, 0.014, 8)

	// Folding telescoping tripod legs (rear A-frame pair + front center stabilizing leg) with locking collars and rubber feet.
	legR := math.Max(0.014, math.Min(w*0.012, 0.032))
	hubPos := mslraV3Add(panelCenter, mslraV3Scale(normal, -panelThick*1.6))
	mslraAddBox(mats.steel, hubPos, legR*5.5, legR*3.2, legR*5.5)

	legTargets := []math3d.Vec3{
		mslraV3(-w*0.36, 0, -d*0.38),
		mslraV3(w*0.36, 0, -d*0.38),
		mslraV3(0, 0, d*0.38),
	}
	for _, foot := range legTargets {
		// Upper telescoping section (mullion) & lower inner tube (steel) with locking collar.
		mid := mslraV3Add(hubPos, mslraV3Scale(mslraV3Sub(foot, hubPos), 0.54))
		mslraAddCylinder(mats.mullion, hubPos, mid, legR*1.15, legR*1.05, 10)
		mslraAddCylinder(mats.steel, mid, foot, legR*0.80, legR*0.76, 10)
		// Twist-lock collar.
		collarTop := mslraV3Add(mid, mslraV3Scale(mslraV3Norm(mslraV3Sub(hubPos, foot)), 0.035))
		collarBot := mslraV3Add(mid, mslraV3Scale(mslraV3Norm(mslraV3Sub(foot, hubPos)), 0.035))
		mslraAddCylinder(mats.accent, collarTop, collarBot, legR*1.45, legR*1.45, 10)
		// Rubber foot pad.
		mslraAddSphere(mats.accent, foot, legR*1.9, legR*1.1, legR*1.9, 8, 6)
	}
	// Rear horizontal spreader brace between the two rear tripod legs.
	rearL := mslraV3Add(hubPos, mslraV3Scale(mslraV3Sub(legTargets[0], hubPos), 0.68))
	rearR := mslraV3Add(hubPos, mslraV3Scale(mslraV3Sub(legTargets[1], hubPos), 0.68))
	mslraAddCylinder(mats.steel, rearL, rearR, legR*0.55, legR*0.55, 8)

	// Portable off-grid LiFePO4 battery station + integrated MPPT charge-controller/inverter box resting under the array.
	packW := math.Max(0.28, math.Min(w*0.26, 0.52))
	packH := math.Max(0.20, math.Min(panelH*0.42, 0.36))
	packD := math.Max(0.20, packW*0.64)
	packX := (rng.Float64() - 0.5) * w * 0.08
	packZ := -d * 0.08
	packCenter := mslraV3(packX, packH*0.5, packZ)

	// Protective rubber base bumper under battery pack.
	mslraAddBox(mats.accent, mslraV3(packX, 0.02, packZ), packW*1.04, 0.04, packD*1.04)
	// Inverter / MPPT control box body with glowing charge & battery LEDs.
	mslraBuildInverterBox(mats, packCenter, mslraV3(1, 0, 0), mslraV3(0, 1, 0), mslraV3(0, 0, 1), packW, packH, packD, false)

	// Rear panel junction box and draped Anderson/DC power cable down to the camp battery station.
	jboxPos := mslraV3Add(mslraV3Add(panelCenter, mslraV3Scale(up, -d*0.18)), mslraV3Scale(normal, -panelThick*1.3))
	mslraAddOrientedBox(mats.inverter, jboxPos, right, up, normal, 0.14, 0.11, 0.045)

	cableLoop := 0.06 + rng.Float64()*0.05
	mslraAddTube(mats.cable, []math3d.Vec3{
		jboxPos,
		mslraV3(float64(jboxPos.X)+0.10, float64(jboxPos.Y)*0.65, float64(jboxPos.Z)-cableLoop),
		mslraV3(packX+packW*0.32, packH*0.95+cableLoop*0.5, packZ+packD*0.18),
		mslraV3(packX+packW*0.34, packH*0.86, packZ+packD*0.50),
	}, 0.011, 8)
}

// ============================================================================
// Shared Solar Panel Array & Inverter Builders
// ============================================================================

func mslraBuildPanelBank(
	mats *mslraMaterials,
	rng *mslraRNG,
	center, right, up, normal math3d.Vec3,
	totalW, totalD, thickness float64,
	panelCols, panelRows, cellCols, cellRows int,
) {
	if panelCols < 1 {
		panelCols = 1
	}
	if panelRows < 1 {
		panelRows = 1
	}
	if cellCols < 1 {
		cellCols = 1
	}
	if cellRows < 1 {
		cellRows = 1
	}

	outerFrame := math.Max(0.025, math.Min(totalW, totalD)*0.022)
	mullionW := outerFrame * 0.72

	// Rigid aluminum backsheet substrate.
	mslraAddOrientedBox(
		mats.mullion,
		mslraV3Add(center, mslraV3Scale(normal, -thickness*0.15)),
		right, up, normal,
		totalW, totalD, thickness*0.70,
	)

	// Outer perimeter raised aluminum frame rails.
	for _, sy := range []float64{-1, 1} {
		p := mslraV3Add(
			mslraV3Add(center, mslraV3Scale(up, sy*(totalD*0.5-outerFrame*0.5))),
			mslraV3Scale(normal, thickness*0.22),
		)
		mslraAddOrientedBox(mats.mullion, p, right, up, normal, totalW, outerFrame, thickness*0.72)
	}
	for _, sx := range []float64{-1, 1} {
		p := mslraV3Add(
			mslraV3Add(center, mslraV3Scale(right, sx*(totalW*0.5-outerFrame*0.5))),
			mslraV3Scale(normal, thickness*0.22),
		)
		mslraAddOrientedBox(mats.mullion, p, right, up, normal, outerFrame, totalD-outerFrame*2, thickness*0.72)
	}

	innerW := totalW - outerFrame*2
	innerD := totalD - outerFrame*2
	panelW := (innerW - mullionW*float64(panelCols-1)) / float64(panelCols)
	panelD := (innerD - mullionW*float64(panelRows-1)) / float64(panelRows)

	// Interior vertical and horizontal aluminum mullions between panels.
	for c := 1; c < panelCols; c++ {
		x := -innerW*0.5 + float64(c)*panelW + (float64(c)-0.5)*mullionW
		p := mslraV3Add(mslraV3Add(center, mslraV3Scale(right, x)), mslraV3Scale(normal, thickness*0.20))
		mslraAddOrientedBox(mats.mullion, p, right, up, normal, mullionW, innerD, thickness*0.66)
	}
	for r := 1; r < panelRows; r++ {
		y := -innerD*0.5 + float64(r)*panelD + (float64(r)-0.5)*mullionW
		p := mslraV3Add(mslraV3Add(center, mslraV3Scale(up, y)), mslraV3Scale(normal, thickness*0.20))
		mslraAddOrientedBox(mats.mullion, p, right, up, normal, innerW, mullionW, thickness*0.66)
	}

	// Individual solar cell grid sub-frames and silver busbars inside each panel.
	cellGap := math.Max(0.004, math.Min(panelW, panelD)*0.018)
	busbarW := math.Max(0.0035, cellGap*0.65)
	cellW := (panelW - cellGap*float64(cellCols+1)) / float64(cellCols)
	cellD := (panelD - cellGap*float64(cellRows+1)) / float64(cellRows)

	for pc := 0; pc < panelCols; pc++ {
		px0 := -innerW*0.5 + float64(pc)*(panelW+mullionW)
		for pr := 0; pr < panelRows; pr++ {
			py0 := -innerD*0.5 + float64(pr)*(panelD+mullionW)

			// Place photovoltaic cell tiles.
			for cc := 0; cc < cellCols; cc++ {
				cx := px0 + cellGap*float64(cc+1) + (float64(cc)+0.5)*cellW
				for cr := 0; cr < cellRows; cr++ {
					cy := py0 + cellGap*float64(cr+1) + (float64(cr)+0.5)*cellD
					jitter := (rng.Float64() - 0.5) * 0.0012
					p := mslraV3Add(
						mslraV3Add(center, mslraV3Add(mslraV3Scale(right, cx), mslraV3Scale(up, cy))),
						mslraV3Scale(normal, thickness*0.26+jitter),
					)
					mslraAddOrientedBox(mats.cell, p, right, up, normal, cellW, cellD, thickness*0.24)
				}
			}

			// Silver vertical busbar ribbons running through every cell column.
			for cc := 0; cc < cellCols; cc++ {
				cx := px0 + cellGap*float64(cc+1) + (float64(cc)+0.5)*cellW
				for _, offset := range []float64{-0.26, 0.26} {
					bx := cx + offset*cellW
					bp := mslraV3Add(
						mslraV3Add(center, mslraV3Add(mslraV3Scale(right, bx), mslraV3Scale(up, py0+panelD*0.5))),
						mslraV3Scale(normal, thickness*0.40),
					)
					mslraAddOrientedBox(mats.busbar, bp, right, up, normal, busbarW, panelD-cellGap*1.4, thickness*0.06)
				}
			}

			// Silver horizontal collector busbars at top & bottom of each panel.
			for _, ey := range []float64{py0 + cellGap*0.8, py0 + panelD - cellGap*0.8} {
				bp := mslraV3Add(
					mslraV3Add(center, mslraV3Add(mslraV3Scale(right, px0+panelW*0.5), mslraV3Scale(up, ey))),
					mslraV3Scale(normal, thickness*0.40),
				)
				mslraAddOrientedBox(mats.busbar, bp, right, up, normal, panelW-cellGap*1.2, busbarW*1.6, thickness*0.06)
			}
		}
	}
}

func mslraBuildInverterBox(
	mats *mslraMaterials,
	center, right, up, front math3d.Vec3,
	w, h, d float64,
	withHeatsink bool,
) {
	// Main weatherproof enclosure.
	mslraAddOrientedBox(mats.inverter, center, right, up, front, w, h, d)

	// Recessed front control bezel & LCD status plate.
	bezelCenter := mslraV3Add(center, mslraV3Scale(front, d*0.51))
	mslraAddOrientedBox(mats.steel, bezelCenter, right, up, front, w*0.76, h*0.46, 0.018)

	// Row of glowing green charge-level LEDs + amber telemetry/power LED.
	ledR := math.Max(0.008, math.Min(w, h)*0.042)
	for i := 0; i < 3; i++ {
		lx := -w*0.22 + float64(i)*w*0.14
		lp := mslraV3Add(
			mslraV3Add(center, mslraV3Add(mslraV3Scale(right, lx), mslraV3Scale(up, h*0.10))),
			mslraV3Scale(front, d*0.535),
		)
		mslraAddSphere(mats.ledGood, lp, ledR, ledR, ledR*0.75, 8, 6)
	}
	alertPos := mslraV3Add(
		mslraV3Add(center, mslraV3Add(mslraV3Scale(right, w*0.22), mslraV3Scale(up, h*0.10))),
		mslraV3Scale(front, d*0.535),
	)
	mslraAddSphere(mats.ledAlert, alertPos, ledR*1.1, ledR*1.1, ledR*0.8, 8, 6)

	// Bottom/side heatsink cooling fins.
	if withHeatsink {
		finCount := 6
		for i := 0; i < finCount; i++ {
			fx := -w*0.38 + float64(i)*w*0.76/float64(finCount-1)
			fp := mslraV3Add(
				mslraV3Add(center, mslraV3Scale(right, fx)),
				mslraV3Scale(front, -d*0.52),
			)
			mslraAddOrientedBox(mats.mullion, fp, right, up, front, w*0.045, h*0.82, 0.032)
		}
	}

	// Cable gland connectors on bottom face.
	for _, gx := range []float64{-0.22, 0.22} {
		gBase := mslraV3Add(center, mslraV3Add(mslraV3Scale(right, gx*w), mslraV3Scale(up, -h*0.5)))
		gTip := mslraV3Add(gBase, mslraV3Scale(up, -0.032))
		mslraAddCylinder(mats.steel, gBase, gTip, 0.018, 0.014, 8)
	}
}

// ============================================================================
// Geometry Primitives
// ============================================================================

type mslraSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mslraSubmesh) addVertex(pos, norm math3d.Vec3, u, v float64) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, pos)
	s.normals = append(s.normals, norm)
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func mslraAddBox(sub *mslraSubmesh, center math3d.Vec3, sx, sy, sz float64) {
	mslraAddOrientedBox(sub, center, mslraV3(1, 0, 0), mslraV3(0, 1, 0), mslraV3(0, 0, 1), sx, sy, sz)
}

func mslraAddOrientedBox(sub *mslraSubmesh, center, u, v, w math3d.Vec3, sx, sy, sz float64) {
	if sx <= 1e-6 || sy <= 1e-6 || sz <= 1e-6 {
		return
	}
	u = mslraV3Norm(u)
	v = mslraV3Norm(v)
	w = mslraV3Norm(w)
	// Ensure right-handed orthonormal basis so triangle winding stays outward.
	if mslraV3Dot(mslraV3Cross(u, v), w) < 0 {
		w = mslraV3Scale(w, -1)
	}
	hu := mslraV3Scale(u, sx*0.5)
	hv := mslraV3Scale(v, sy*0.5)
	hw := mslraV3Scale(w, sz*0.5)

	addFace := func(c, a, b, n math3d.Vec3) {
		p0 := mslraV3Sub(mslraV3Sub(c, a), b)
		p1 := mslraV3Sub(mslraV3Add(c, a), b)
		p2 := mslraV3Add(mslraV3Add(c, a), b)
		p3 := mslraV3Add(mslraV3Sub(c, a), b)
		i0 := sub.addVertex(p0, n, 0, 0)
		i1 := sub.addVertex(p1, n, 1, 0)
		i2 := sub.addVertex(p2, n, 1, 1)
		i3 := sub.addVertex(p3, n, 0, 1)
		sub.indices = append(sub.indices, i0, i1, i2, i0, i2, i3)
	}

	addFace(mslraV3Add(center, hw), hu, hv, w)
	addFace(mslraV3Sub(center, hw), mslraV3Scale(hu, -1), hv, mslraV3Scale(w, -1))
	addFace(mslraV3Add(center, hu), mslraV3Scale(hw, -1), hv, u)
	addFace(mslraV3Sub(center, hu), hw, hv, mslraV3Scale(u, -1))
	addFace(mslraV3Add(center, hv), hu, mslraV3Scale(hw, -1), v)
	addFace(mslraV3Sub(center, hv), hu, hw, mslraV3Scale(v, -1))
}

func mslraAddOctagonPrism(sub *mslraSubmesh, center math3d.Vec3, radius, height float64) {
	if radius <= 1e-6 || height <= 1e-6 {
		return
	}
	a := mslraV3(float64(center.X), float64(center.Y)-height*0.5, float64(center.Z))
	b := mslraV3(float64(center.X), float64(center.Y)+height*0.5, float64(center.Z))
	mslraAddCylinder(sub, a, b, radius, radius, 8)
}

func mslraAddCylinder(sub *mslraSubmesh, a, b math3d.Vec3, rA, rB float64, segs int) {
	if segs < 3 || (rA <= 1e-6 && rB <= 1e-6) {
		return
	}
	axis := mslraV3Sub(b, a)
	length := mslraV3Len(axis)
	if length < 1e-6 {
		return
	}
	yAxis := mslraV3Scale(axis, 1.0/length)
	ref := mslraV3(0, 1, 0)
	if math.Abs(mslraV3Dot(yAxis, ref)) > 0.95 {
		ref = mslraV3(1, 0, 0)
	}
	xAxis := mslraV3Norm(mslraV3Cross(ref, yAxis))
	zAxis := mslraV3Norm(mslraV3Cross(yAxis, xAxis))

	ringPos := func(origin math3d.Vec3, r, ang float64) math3d.Vec3 {
		c, s := math.Cos(ang), math.Sin(ang)
		return mslraV3Add(origin, mslraV3Add(mslraV3Scale(xAxis, r*c), mslraV3Scale(zAxis, r*s)))
	}
	slope := (rA - rB) / length
	ringNorm := func(ang float64) math3d.Vec3 {
		c, s := math.Cos(ang), math.Sin(ang)
		radial := mslraV3Add(mslraV3Scale(xAxis, c), mslraV3Scale(zAxis, s))
		return mslraV3Norm(mslraV3Add(radial, mslraV3Scale(yAxis, slope)))
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		ang0 := u0 * 2.0 * math.Pi
		ang1 := u1 * 2.0 * math.Pi

		p0 := ringPos(a, rA, ang0)
		p1 := ringPos(a, rA, ang1)
		p2 := ringPos(b, rB, ang1)
		p3 := ringPos(b, rB, ang0)
		n0 := ringNorm(ang0)
		n1 := ringNorm(ang1)

		i0 := sub.addVertex(p0, n0, u0, 0)
		i1 := sub.addVertex(p1, n1, u1, 0)
		i2 := sub.addVertex(p2, n1, u1, 1)
		i3 := sub.addVertex(p3, n0, u0, 1)
		sub.indices = append(sub.indices, i0, i1, i2, i0, i2, i3)
	}

	if rA > 1e-6 {
		negY := mslraV3Scale(yAxis, -1)
		cIdx := sub.addVertex(a, negY, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			ang0 := float64(i) * 2.0 * math.Pi / float64(segs)
			ang1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			v0 := sub.addVertex(ringPos(a, rA, ang0), negY, 0.5+0.5*math.Cos(ang0), 0.5+0.5*math.Sin(ang0))
			v1 := sub.addVertex(ringPos(a, rA, ang1), negY, 0.5+0.5*math.Cos(ang1), 0.5+0.5*math.Sin(ang1))
			sub.indices = append(sub.indices, cIdx, v0, v1)
		}
	}

	if rB > 1e-6 {
		cIdx := sub.addVertex(b, yAxis, 0.5, 0.5)
		for i := 0; i < segs; i++ {
			ang0 := float64(i) * 2.0 * math.Pi / float64(segs)
			ang1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
			v0 := sub.addVertex(ringPos(b, rB, ang0), yAxis, 0.5+0.5*math.Cos(ang0), 0.5+0.5*math.Sin(ang0))
			v1 := sub.addVertex(ringPos(b, rB, ang1), yAxis, 0.5+0.5*math.Cos(ang1), 0.5+0.5*math.Sin(ang1))
			sub.indices = append(sub.indices, cIdx, v0, v1)
		}
	}
}

func mslraAddTube(sub *mslraSubmesh, pts []math3d.Vec3, radius float64, segs int) {
	if len(pts) < 2 || radius <= 1e-6 || segs < 3 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		mslraAddCylinder(sub, pts[i], pts[i+1], radius, radius, segs)
		if i > 0 {
			mslraAddSphere(sub, pts[i], radius*1.05, radius*1.05, radius*1.05, segs, 4)
		}
	}
}

func mslraAddSphere(sub *mslraSubmesh, center math3d.Vec3, rx, ry, rz float64, segs, rings int) {
	if rx <= 1e-6 || ry <= 1e-6 || rz <= 1e-6 || segs < 4 || rings < 3 {
		return
	}
	for r := 0; r < rings; r++ {
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		phi0 := v0 * math.Pi
		phi1 := v1 * math.Pi
		y0, sr0 := math.Cos(phi0), math.Sin(phi0)
		y1, sr1 := math.Cos(phi1), math.Sin(phi1)

		for s := 0; s < segs; s++ {
			u0 := float64(s) / float64(segs)
			u1 := float64(s+1) / float64(segs)
			th0 := u0 * 2.0 * math.Pi
			th1 := u1 * 2.0 * math.Pi

			d00 := mslraV3(sr0*math.Cos(th0), y0, sr0*math.Sin(th0))
			d10 := mslraV3(sr0*math.Cos(th1), y0, sr0*math.Sin(th1))
			d11 := mslraV3(sr1*math.Cos(th1), y1, sr1*math.Sin(th1))
			d01 := mslraV3(sr1*math.Cos(th0), y1, sr1*math.Sin(th0))

			nAt := func(d math3d.Vec3) math3d.Vec3 {
				return mslraV3Norm(mslraV3(float64(d.X)/rx, float64(d.Y)/ry, float64(d.Z)/rz))
			}
			pAt := func(d math3d.Vec3) math3d.Vec3 {
				return mslraV3(float64(center.X)+float64(d.X)*rx, float64(center.Y)+float64(d.Y)*ry, float64(center.Z)+float64(d.Z)*rz)
			}

			i00 := sub.addVertex(pAt(d00), nAt(d00), u0, v0)
			i10 := sub.addVertex(pAt(d10), nAt(d10), u1, v0)
			i11 := sub.addVertex(pAt(d11), nAt(d11), u1, v1)
			i01 := sub.addVertex(pAt(d01), nAt(d01), u0, v1)

			if r > 0 {
				sub.indices = append(sub.indices, i00, i10, i11)
			}
			if r < rings-1 {
				sub.indices = append(sub.indices, i00, i11, i01)
			}
		}
	}
}

func mslraGroundAssembly(mats *mslraMaterials) {
	subs := []*mslraSubmesh{
		mats.cell, mats.busbar, mats.mullion, mats.steel, mats.accent,
		mats.inverter, mats.cable, mats.ledGood, mats.ledAlert,
	}
	minY := math.Inf(1)
	for _, s := range subs {
		for _, p := range s.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-7 {
		return
	}
	shift := float32(-minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y += shift
		}
	}
}

// ============================================================================
// Vector Math, Deterministic PRNG & File Helpers
// ============================================================================

func mslraV3(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

func mslraV3Add(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

func mslraV3Sub(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mslraV3Scale(a math3d.Vec3, s float64) math3d.Vec3 {
	f := float32(s)
	return math3d.Vec3{X: a.X * f, Y: a.Y * f, Z: a.Z * f}
}

func mslraV3Dot(a, b math3d.Vec3) float64 {
	return float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) + float64(a.Z)*float64(b.Z)
}

func mslraV3Cross(a, b math3d.Vec3) math3d.Vec3 {
	ax, ay, az := float64(a.X), float64(a.Y), float64(a.Z)
	bx, by, bz := float64(b.X), float64(b.Y), float64(b.Z)
	return mslraV3(ay*bz-az*by, az*bx-ax*bz, ax*by-ay*bx)
}

func mslraV3Len(a math3d.Vec3) float64 {
	return math.Sqrt(mslraV3Dot(a, a))
}

func mslraV3Norm(a math3d.Vec3) math3d.Vec3 {
	l := mslraV3Len(a)
	if l < 1e-9 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := 1.0 / l
	return mslraV3(float64(a.X)*inv, float64(a.Y)*inv, float64(a.Z)*inv)
}

func mslraClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

type mslraRNG struct {
	state uint64
}

func mslraNewRNG(seed int64) *mslraRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mslraRNG{state: s}
}

func (r *mslraRNG) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mslraRNG) Float64() float64 {
	return float64(r.next()>>11) / (1 << 53)
}

func mslraIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mslraCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

func mslraWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshsolararray-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
