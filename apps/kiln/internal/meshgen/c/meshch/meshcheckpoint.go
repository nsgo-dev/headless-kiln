package meshch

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
	mchkpDefaultStyle  = "military"
	mchkpDefaultPreset = "auto"
	mchkpDefaultWidth  = 9.0
	mchkpDefaultDepth  = 5.5
	mchkpDefaultHeight = 4.6
	mchkpDefaultOpen   = 0.0
	mchkpDefaultLit    = false
	mchkpDefaultSpikes = true
	mchkpDefaultSeed   = int64(1)
)

var MeshcheckpointCommand = &clikit.Command{
	Name:    "meshcheckpoint",
	Summary: "Generate procedural military roadblock, quarantine decontamination arch, and sci-fi security checkpoint gate GLBs",
	Define:  mchkpDefine,
}

type mchkpOptions struct {
	Style  string
	Preset string
	Width  float64
	Depth  float64
	Height float64
	Open   float64
	Lit    bool
	Spikes bool
	Seed   int64
}

type mchkpReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Preset    string     `json:"preset"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Open      float64    `json:"open"`
	Lit       bool       `json:"lit"`
	Spikes    bool       `json:"spikes"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mchkpResult struct {
	clikit.Result
	mchkpReport
}

func mchkpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		preset  string
		width   float64
		depth   float64
		height  float64
		open    float64
		lit     bool
		spikes  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mchkpDefaultStyle, "checkpoint `style`: military, quarantine, or scifi")
	fs.StringVar(&preset, "finish", mchkpDefaultPreset, "material `finish`: auto, olive, desert, hazmat, titanium, or weathered")
	fs.Float64Var(&width, "width", mchkpDefaultWidth, "checkpoint overall `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mchkpDefaultDepth, "checkpoint overall `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mchkpDefaultHeight, "checkpoint overhead gantry `height` in meters (> 0)")
	fs.Float64Var(&open, "open", mchkpDefaultOpen, "counterweighted barrier arm lift `fraction` in [0, 1]")
	fs.BoolVar(&lit, "lit", mchkpDefaultLit, "illuminate overhead floodlight pods, warning beacons, and scanner emitters")
	fs.BoolVar(&spikes, "spikes", mchkpDefaultSpikes, "deploy retractable road tire-spike strip upward")
	fs.Int64Var(&seed, "seed", mchkpDefaultSeed, "deterministic variation `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh checkpoint takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh checkpoint needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "military", "quarantine", "scifi":
		default:
			return clikit.Usagef("-style must be military, quarantine, or scifi, got %q", style)
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "auto", "olive", "desert", "hazmat", "titanium", "weathered":
		default:
			return clikit.Usagef("-finish must be auto, olive, desert, hazmat, titanium, or weathered, got %q", preset)
		}

		if !mchkpIsFinite(width) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if !mchkpIsFinite(depth) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if !mchkpIsFinite(height) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if !mchkpIsFinite(open) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be finite and in [0, 1], got %v", open)
		}

		opts := mchkpOptions{
			Style:  style,
			Preset: preset,
			Width:  width,
			Depth:  depth,
			Height: height,
			Open:   open,
			Lit:    lit,
			Spikes: spikes,
			Seed:   seed,
		}

		rep, err := mchkpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mchkpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcheckpoint"},
			mchkpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, preset=%s, size=%.2fx%.2fx%.2fm, open=%.2f, lit=%t, spikes=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Preset, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Spikes, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mchkpNormalizeOptions(opts mchkpOptions) (mchkpOptions, error) {
	opts.Style = strings.ToLower(strings.TrimSpace(opts.Style))
	if opts.Style == "" {
		opts.Style = mchkpDefaultStyle
	}
	switch opts.Style {
	case "military", "quarantine", "scifi":
	default:
		return mchkpOptions{}, fmt.Errorf("gen mesh checkpoint: unsupported style %q", opts.Style)
	}

	opts.Preset = strings.ToLower(strings.TrimSpace(opts.Preset))
	if opts.Preset == "" {
		opts.Preset = mchkpDefaultPreset
	}
	switch opts.Preset {
	case "auto", "olive", "desert", "hazmat", "titanium", "weathered":
	default:
		return mchkpOptions{}, fmt.Errorf("gen mesh checkpoint: unsupported preset %q", opts.Preset)
	}

	if opts.Width == 0 {
		opts.Width = mchkpDefaultWidth
	}
	if opts.Depth == 0 {
		opts.Depth = mchkpDefaultDepth
	}
	if opts.Height == 0 {
		opts.Height = mchkpDefaultHeight
	}
	if !mchkpIsFinite(opts.Width) || opts.Width <= 0 {
		return mchkpOptions{}, fmt.Errorf("gen mesh checkpoint: width must be finite and > 0, got %v", opts.Width)
	}
	if !mchkpIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mchkpOptions{}, fmt.Errorf("gen mesh checkpoint: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mchkpIsFinite(opts.Height) || opts.Height <= 0 {
		return mchkpOptions{}, fmt.Errorf("gen mesh checkpoint: height must be finite and > 0, got %v", opts.Height)
	}
	if !mchkpIsFinite(opts.Open) || opts.Open < 0 || opts.Open > 1 {
		return mchkpOptions{}, fmt.Errorf("gen mesh checkpoint: open must be finite and in [0, 1], got %v", opts.Open)
	}
	return opts, nil
}

func mchkpResolvePreset(style, preset string) string {
	if preset != "auto" {
		return preset
	}
	switch style {
	case "quarantine":
		return "hazmat"
	case "scifi":
		return "titanium"
	default:
		return "olive"
	}
}

type mchkpVec3 struct {
	x, y, z float64
}

type mchkpSubmesh struct {
	material  scenemodel.Material
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mchkpNewSubmesh(mat scenemodel.Material) *mchkpSubmesh {
	return &mchkpSubmesh{material: mat}
}

type mchkpMaterials struct {
	structure  *mchkpSubmesh
	concrete   *mchkpSubmesh
	steel      *mchkpSubmesh
	stripeA    *mchkpSubmesh
	stripeB    *mchkpSubmesh
	glass      *mchkpSubmesh
	floodlight *mchkpSubmesh
	beacon     *mchkpSubmesh
}

func (m mchkpMaterials) list() []*mchkpSubmesh {
	return []*mchkpSubmesh{
		m.structure,
		m.concrete,
		m.steel,
		m.stripeA,
		m.stripeB,
		m.glass,
		m.floodlight,
		m.beacon,
	}
}

func mchkpNewMaterials(style, preset string, open float64, lit bool, rng *mchkpRNG) mchkpMaterials {
	shade := 0.94 + rng.Float64()*0.12
	resolved := mchkpResolvePreset(style, preset)

	var (
		structName string
		structRGB  [3]float64
		structR    float32
		structM    float32

		concName string
		concRGB  [3]float64
		concR    float32

		steelName string
		steelRGB  [3]float64
		steelR    float32
		steelM    float32

		stripeAName string
		stripeARGB  [3]float64

		stripeBName string
		stripeBRGB  [3]float64

		glassRGB [3]float64

		floodRGB      [3]float64
		floodEmissive math3d.Vec3

		beaconRGB      [3]float64
		beaconEmissive math3d.Vec3
	)

	switch resolved {
	case "desert":
		structName = "checkpoint_desert_tan"
		structRGB = mchkpTintRGB(mchkpHexLinear(0xB8, 0x9F, 0x76), shade)
		structR, structM = 0.72, 0.14
		concName = "checkpoint_sand_concrete"
		concRGB = mchkpTintRGB(mchkpHexLinear(0xC6, 0xB4, 0x92), shade)
		concR = 0.90
		steelName = "checkpoint_dusty_steel"
		steelRGB = mchkpHexLinear(0x4C, 0x4A, 0x44)
		steelR, steelM = 0.56, 0.72
		stripeAName = "checkpoint_stripe_red"
		stripeARGB = mchkpHexLinear(0xC8, 0x26, 0x1E)
		stripeBName = "checkpoint_stripe_white"
		stripeBRGB = mchkpHexLinear(0xE8, 0xE4, 0xDA)
		glassRGB = mchkpHexLinear(0x26, 0x35, 0x3A)

	case "hazmat":
		structName = "checkpoint_hazmat_white"
		structRGB = mchkpTintRGB(mchkpHexLinear(0xD8, 0xDC, 0xDE), shade)
		structR, structM = 0.36, 0.18
		concName = "checkpoint_sealed_concrete"
		concRGB = mchkpTintRGB(mchkpHexLinear(0x8E, 0x92, 0x96), shade)
		concR = 0.84
		steelName = "checkpoint_galvanized_steel"
		steelRGB = mchkpHexLinear(0x52, 0x5A, 0x62)
		steelR, steelM = 0.42, 0.78
		stripeAName = "checkpoint_hazard_yellow"
		stripeARGB = mchkpHexLinear(0xEE, 0xB6, 0x12)
		stripeBName = "checkpoint_hazard_black"
		stripeBRGB = mchkpHexLinear(0x1C, 0x1E, 0x22)
		glassRGB = mchkpHexLinear(0x1A, 0x36, 0x40)

	case "titanium":
		structName = "checkpoint_armored_titanium"
		structRGB = mchkpTintRGB(mchkpHexLinear(0x36, 0x3E, 0x4A), shade)
		structR, structM = 0.32, 0.76
		concName = "checkpoint_blast_concrete"
		concRGB = mchkpTintRGB(mchkpHexLinear(0x56, 0x5B, 0x64), shade)
		concR = 0.80
		steelName = "checkpoint_dark_alloy"
		steelRGB = mchkpHexLinear(0x22, 0x26, 0x2E)
		steelR, steelM = 0.36, 0.86
		stripeAName = "checkpoint_tactical_amber"
		stripeARGB = mchkpHexLinear(0xE8, 0x7A, 0x14)
		stripeBName = "checkpoint_alloy_white"
		stripeBRGB = mchkpHexLinear(0xD2, 0xD8, 0xE2)
		glassRGB = mchkpHexLinear(0x10, 0x2A, 0x3C)

	case "weathered":
		structName = "checkpoint_weathered_drab"
		structRGB = mchkpTintRGB(mchkpHexLinear(0x5A, 0x58, 0x4A), shade)
		structR, structM = 0.78, 0.24
		concName = "checkpoint_weathered_concrete"
		concRGB = mchkpTintRGB(mchkpHexLinear(0x7E, 0x7C, 0x74), shade)
		concR = 0.92
		steelName = "checkpoint_rusted_steel"
		steelRGB = mchkpHexLinear(0x4E, 0x3C, 0x32)
		steelR, steelM = 0.68, 0.64
		stripeAName = "checkpoint_faded_red"
		stripeARGB = mchkpHexLinear(0xA4, 0x2C, 0x24)
		stripeBName = "checkpoint_aged_white"
		stripeBRGB = mchkpHexLinear(0xC8, 0xC4, 0xB8)
		glassRGB = mchkpHexLinear(0x22, 0x2C, 0x2E)

	default: // olive
		structName = "checkpoint_olive_drab"
		structRGB = mchkpTintRGB(mchkpHexLinear(0x4B, 0x56, 0x3C), shade)
		structR, structM = 0.62, 0.20
		concName = "checkpoint_sandbag_concrete"
		concRGB = mchkpTintRGB(mchkpHexLinear(0x9E, 0x98, 0x88), shade)
		concR = 0.88
		steelName = "checkpoint_gunmetal_steel"
		steelRGB = mchkpHexLinear(0x32, 0x36, 0x3A)
		steelR, steelM = 0.48, 0.80
		stripeAName = "checkpoint_stripe_red"
		stripeARGB = mchkpHexLinear(0xCE, 0x22, 0x1C)
		stripeBName = "checkpoint_stripe_white"
		stripeBRGB = mchkpHexLinear(0xEC, 0xEC, 0xE8)
		glassRGB = mchkpHexLinear(0x1C, 0x2C, 0x34)
	}

	if style == "scifi" {
		floodRGB = mchkpHexLinear(0xB8, 0xE4, 0xF8)
		if lit {
			floodRGB = mchkpHexLinear(0xC8, 0xF2, 0xFF)
			floodEmissive = math3d.Vec3{
				X: float32(floodRGB[0]) * 3.4,
				Y: float32(floodRGB[1]) * 3.4,
				Z: float32(floodRGB[2]) * 3.4,
			}
		}
	} else {
		floodRGB = mchkpHexLinear(0xD8, 0xE0, 0xE6)
		if lit {
			floodRGB = mchkpHexLinear(0xFF, 0xF4, 0xD6)
			floodEmissive = math3d.Vec3{
				X: float32(floodRGB[0]) * 3.2,
				Y: float32(floodRGB[1]) * 3.2,
				Z: float32(floodRGB[2]) * 3.2,
			}
		}
	}

	if open >= 0.5 {
		beaconRGB = mchkpHexLinear(0x28, 0xB8, 0x48)
		if lit {
			beaconRGB = mchkpHexLinear(0x30, 0xF0, 0x62)
			beaconEmissive = math3d.Vec3{
				X: float32(beaconRGB[0]) * 3.0,
				Y: float32(beaconRGB[1]) * 3.0,
				Z: float32(beaconRGB[2]) * 3.0,
			}
		}
	} else if style == "quarantine" {
		beaconRGB = mchkpHexLinear(0xE0, 0x8A, 0x12)
		if lit {
			beaconRGB = mchkpHexLinear(0xFF, 0xA8, 0x18)
			beaconEmissive = math3d.Vec3{
				X: float32(beaconRGB[0]) * 3.1,
				Y: float32(beaconRGB[1]) * 3.1,
				Z: float32(beaconRGB[2]) * 3.1,
			}
		}
	} else {
		beaconRGB = mchkpHexLinear(0xC8, 0x24, 0x1C)
		if lit {
			beaconRGB = mchkpHexLinear(0xFF, 0x36, 0x24)
			beaconEmissive = math3d.Vec3{
				X: float32(beaconRGB[0]) * 3.1,
				Y: float32(beaconRGB[1]) * 3.1,
				Z: float32(beaconRGB[2]) * 3.1,
			}
		}
	}

	return mchkpMaterials{
		structure: mchkpNewSubmesh(scenemodel.Material{
			Name:      structName,
			BaseColor: mchkpVec4Color(structRGB),
			Roughness: structR,
			Metallic:  structM,
		}),
		concrete: mchkpNewSubmesh(scenemodel.Material{
			Name:      concName,
			BaseColor: mchkpVec4Color(concRGB),
			Roughness: concR,
			Metallic:  0.04,
		}),
		steel: mchkpNewSubmesh(scenemodel.Material{
			Name:      steelName,
			BaseColor: mchkpVec4Color(steelRGB),
			Roughness: steelR,
			Metallic:  steelM,
		}),
		stripeA: mchkpNewSubmesh(scenemodel.Material{
			Name:      stripeAName,
			BaseColor: mchkpVec4Color(stripeARGB),
			Roughness: 0.34,
			Metallic:  0.08,
		}),
		stripeB: mchkpNewSubmesh(scenemodel.Material{
			Name:      stripeBName,
			BaseColor: mchkpVec4Color(stripeBRGB),
			Roughness: 0.36,
			Metallic:  0.06,
		}),
		glass: mchkpNewSubmesh(scenemodel.Material{
			Name:      "checkpoint_armored_glass",
			BaseColor: mchkpVec4Color(glassRGB),
			Roughness: 0.08,
			Metallic:  0.22,
		}),
		floodlight: mchkpNewSubmesh(scenemodel.Material{
			Name:      "checkpoint_floodlight_lens",
			BaseColor: mchkpVec4Color(floodRGB),
			Roughness: 0.14,
			Metallic:  0.08,
			Emissive:  floodEmissive,
		}),
		beacon: mchkpNewSubmesh(scenemodel.Material{
			Name:      "checkpoint_status_beacon",
			BaseColor: mchkpVec4Color(beaconRGB),
			Roughness: 0.18,
			Metallic:  0.06,
			Emissive:  beaconEmissive,
		}),
	}
}

func mchkpBuild(opts mchkpOptions) (*scenemodel.Built, mchkpReport, error) {
	cfg, err := mchkpNormalizeOptions(opts)
	if err != nil {
		return nil, mchkpReport{}, err
	}

	rng := mchkpNewRNG(cfg.Seed)
	mats := mchkpNewMaterials(cfg.Style, cfg.Preset, cfg.Open, cfg.Lit, rng)

	switch cfg.Style {
	case "military":
		mchkpBuildMilitary(cfg, rng, mats)
	case "quarantine":
		mchkpBuildQuarantine(cfg, rng, mats)
	case "scifi":
		mchkpBuildSciFi(cfg, rng, mats)
	}

	submeshes := mats.list()

	// Ground cleanly onto Y=0.
	minY := math.Inf(1)
	for _, sm := range submeshes {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(minY)
		for _, sm := range submeshes {
			for i := range sm.positions {
				sm.positions[i].Y -= shift
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(submeshes))
	matNames := make([]string, 0, len(submeshes))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	nextID := uint32(0)
	for _, sm := range submeshes {
		if len(sm.positions) == 0 || len(sm.indices) == 0 {
			continue
		}
		for _, v := range sm.positions {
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

		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sm.positions,
				Normals:   sm.normals,
				UVs:       sm.uvs,
				Indices:   authorwinding.FaceOutward(sm.positions, sm.normals, sm.indices),
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sm.material,
		})
		matNames = append(matNames, sm.material.Name)
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		nextID++
	}

	if len(parts) == 0 {
		return nil, mchkpReport{}, fmt.Errorf("gen mesh checkpoint: style %q produced no geometry", cfg.Style)
	}

	nodeName := "checkpoint_" + cfg.Style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mchkpReport{}, fmt.Errorf("gen mesh checkpoint: build scene graph: %w", err)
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

	rep := mchkpReport{
		Style:     cfg.Style,
		Preset:    mchkpResolvePreset(cfg.Style, cfg.Preset),
		Width:     cfg.Width,
		Depth:     cfg.Depth,
		Height:    cfg.Height,
		Open:      cfg.Open,
		Lit:       cfg.Lit,
		Spikes:    cfg.Spikes,
		Seed:      cfg.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mchkpCleanVec3(bMin),
		BoundsMax: mchkpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mchkpWriteGLB(outPath string, opts mchkpOptions) (mchkpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mchkpReport{}, errors.New("gen mesh checkpoint: output path is required")
	}

	built, rep, err := mchkpBuild(opts)
	if err != nil {
		return mchkpReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mchkpReport{}, fmt.Errorf("gen mesh checkpoint: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mchkpReport{}, fmt.Errorf("gen mesh checkpoint: create output dir: %w", err)
	}
	if err := mchkpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mchkpReport{}, fmt.Errorf("gen mesh checkpoint: write output: %w", err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Military Sandbag & Hesco-Bastion Roadblock
// ---------------------------------------------------------------------------

func mchkpBuildMilitary(cfg mchkpOptions, rng *mchkpRNG, mats mchkpMaterials) {
	w, d, h := cfg.Width, cfg.Depth, cfg.Height
	laneW := w * 0.46
	halfLane := laneW * 0.5
	halfW := w * 0.5
	halfD := d * 0.5

	// Roadway curbs and threshold strip.
	mchkpAddRoadCurbs(mats, laneW, d*0.86)

	// Retractable tire-spike strip ahead of the barrier.
	mchkpAddSpikeStrip(mats, laneW*0.90, -halfD*0.44, cfg.Spikes)

	// Counterweighted striped barrier pole across the lane at Z = 0.
	mchkpAddBarrierArm(mats, -halfLane-0.20, halfLane+0.14, 0.0, 1.02, cfg.Open, false)

	// Left-flank armored guard booth.
	boothW := math.Max(1.15, (halfW-halfLane)*0.56)
	boothD := math.Min(d*0.44, 2.20)
	boothH := math.Min(h*0.60, 2.65)
	boothX := -halfLane - 0.55 - boothW*0.5
	boothZ := -d * 0.06
	mchkpAddMilitaryGuardBooth(mats, boothX, boothZ, boothW, boothD, boothH)

	// Stacked Hesco-bastion defensive blocks on outer left and right flanks.
	hescoSize := math.Min(1.05, (halfW-halfLane)*0.42)
	mchkpAddHescoBastion(mats, -halfW+hescoSize*0.56, halfD*0.36, hescoSize, hescoSize*1.12, hescoSize)
	mchkpAddHescoBastion(mats, halfW-hescoSize*0.56, halfD*0.34, hescoSize, hescoSize*1.12, hescoSize)
	mchkpAddHescoBastion(mats, halfW-hescoSize*0.56, -halfD*0.18, hescoSize, hescoSize*1.12, hescoSize)

	// Multi-course sandbag revetment walls protecting the guard post and right flank.
	mchkpAddSandbagWall(mats, rng,
		mchkpVec3{boothX - boothW*0.56, 0, boothZ - boothD*0.64},
		mchkpVec3{boothX + boothW*0.56, 0, boothZ - boothD*0.64},
		4, 0.24)
	mchkpAddSandbagWall(mats, rng,
		mchkpVec3{halfLane + 0.42, 0, -halfD * 0.48},
		mchkpVec3{halfW - 0.35, 0, -halfD * 0.48},
		4, 0.24)
	mchkpAddSandbagWall(mats, rng,
		mchkpVec3{halfLane + 0.42, 0, halfD * 0.48},
		mchkpVec3{halfW - 0.35, 0, halfD * 0.48},
		3, 0.24)

	// Concrete Jersey flank barriers funneling incoming traffic.
	jbLen := math.Min(1.9, d*0.34)
	mchkpAddJerseyBarrier(mats, -halfLane-0.38, -halfD*0.58, jbLen, 0.52, 0.88, 0.22)
	mchkpAddJerseyBarrier(mats, halfLane+0.38, -halfD*0.62, jbLen, 0.52, 0.88, -0.22)

	// Overhead steel Warren-truss gantry with floodlights, CCTV cameras, and beacons.
	gantrySpan := laneW + 0.90
	mchkpAddMilitaryTrussGantry(mats, gantrySpan, h, 0.28)

	// Freestanding STOP signboard on right approach flank.
	mchkpAddStopSignboard(mats, halfLane+0.48, -halfD*0.30, 2.25, "military")
}

func mchkpAddMilitaryGuardBooth(mats mchkpMaterials, cx, cz, w, d, h float64) {
	// Concrete slab base.
	mchkpAddBox(mats.concrete, mchkpVec3{cx, 0.08, cz}, w+0.20, 0.16, d+0.20)
	// Lower armored wall panels.
	wallLowH := h * 0.46
	mchkpAddBox(mats.structure, mchkpVec3{cx, 0.16 + wallLowH*0.5, cz}, w, wallLowH, d)

	// Corner steel mullions framing the observation window band.
	winY0 := 0.16 + wallLowH
	winH := h * 0.34
	postW := 0.11
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mchkpAddBox(mats.steel,
				mchkpVec3{cx + sx*(w*0.5-postW*0.5), winY0 + winH*0.5, cz + sz*(d*0.5-postW*0.5)},
				postW, winH, postW)
		}
	}
	// Recessed armored observation glass band.
	mchkpAddBox(mats.glass, mchkpVec3{cx, winY0 + winH*0.5, cz}, w-0.10, winH-0.06, d-0.10)

	// Upper header and overhanging corrugated roof.
	headY0 := winY0 + winH
	headH := h - headY0
	if headH < 0.22 {
		headH = 0.22
	}
	mchkpAddBox(mats.structure, mchkpVec3{cx, headY0 + headH*0.5, cz}, w+0.04, headH, d+0.04)
	roofY := headY0 + headH
	mchkpAddBox(mats.steel, mchkpVec3{cx, roofY + 0.06, cz}, w+0.36, 0.12, d+0.36)

	// Roof ribs and comms whip antenna.
	ribCount := 5
	for i := 0; i < ribCount; i++ {
		t := -0.45 + 0.90*float64(i)/float64(ribCount-1)
		mchkpAddBox(mats.structure, mchkpVec3{cx + t*(w+0.24), roofY + 0.14, cz}, 0.05, 0.05, d+0.32)
	}
	mchkpAddCylinder(mats.steel,
		mchkpVec3{cx - w*0.32, roofY + 0.12, cz + d*0.28},
		mchkpVec3{cx - w*0.32, roofY + 1.25, cz + d*0.28},
		0.025, 0.008, 8, true, true)
	// Roof warning beacon.
	mchkpAddBeacon(mats, mchkpVec3{cx + w*0.28, roofY + 0.12, cz - d*0.24}, 0.14)
}

func mchkpAddHescoBastion(mats mchkpMaterials, cx, cz, w, h, d float64) {
	// Earth-filled geotextile core.
	mchkpAddBox(mats.concrete, mchkpVec3{cx, h * 0.5, cz}, w*0.94, h*0.96, d*0.94)
	// Outer galvanized steel wire-mesh frame posts and rails.
	bar := 0.032
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mchkpAddBox(mats.steel, mchkpVec3{cx + sx*w*0.49, h * 0.5, cz + sz*d*0.49}, bar, h, bar)
		}
	}
	for _, yf := range []float64{0.18, 0.50, 0.82, 0.98} {
		y := h * yf
		mchkpAddBox(mats.steel, mchkpVec3{cx, y, cz - d*0.49}, w, bar*0.8, bar)
		mchkpAddBox(mats.steel, mchkpVec3{cx, y, cz + d*0.49}, w, bar*0.8, bar)
		mchkpAddBox(mats.steel, mchkpVec3{cx - w*0.49, y, cz}, bar, bar*0.8, d)
		mchkpAddBox(mats.steel, mchkpVec3{cx + w*0.49, y, cz}, bar, bar*0.8, d)
	}
	// Mid-face vertical ribs.
	mchkpAddBox(mats.steel, mchkpVec3{cx, h * 0.5, cz - d*0.49}, bar*0.8, h, bar)
	mchkpAddBox(mats.steel, mchkpVec3{cx, h * 0.5, cz + d*0.49}, bar*0.8, h, bar)
	mchkpAddBox(mats.steel, mchkpVec3{cx - w*0.49, h * 0.5, cz}, bar, h, bar*0.8)
	mchkpAddBox(mats.steel, mchkpVec3{cx + w*0.49, h * 0.5, cz}, bar, h, bar*0.8)
}

func mchkpAddSandbagWall(mats mchkpMaterials, rng *mchkpRNG, p0, p1 mchkpVec3, courses int, bagH float64) {
	span := mchkpSub(p1, p0)
	length := mchkpLen(span)
	if length < 0.3 {
		return
	}
	dir := mchkpNormalizeVec(span)
	right := mchkpVec3{-dir.z, 0, dir.x}
	bagLen := 0.44
	bagDepth := 0.28
	count := int(math.Max(2, math.Round(length/bagLen)))
	step := length / float64(count)

	for row := 0; row < courses; row++ {
		y := float64(row)*bagH*0.84 + bagH*0.5
		offset := 0.0
		rowCount := count
		if row%2 == 1 && count > 2 {
			offset = step * 0.5
			rowCount = count - 1
		}
		for i := 0; i < rowCount; i++ {
			dist := offset + (float64(i)+0.5)*step
			jitterAlong := (rng.Float64() - 0.5) * 0.025
			jitterCross := (rng.Float64() - 0.5) * 0.025
			yawJitter := (rng.Float64() - 0.5) * 0.08
			center := mchkpAdd(p0, mchkpScale(dir, dist+jitterAlong))
			center = mchkpAdd(center, mchkpScale(right, jitterCross))
			center.y = y

			ca, sa := math.Cos(yawJitter), math.Sin(yawJitter)
			bDir := mchkpNormalizeVec(mchkpAdd(mchkpScale(dir, ca), mchkpScale(right, sa)))
			bRight := mchkpVec3{-bDir.z, 0, bDir.x}

			// Pillow-like chamfered sandbag built from an oriented box + end tapers.
			mchkpAddOrientedBox(mats.concrete, center, bDir, mchkpVec3{0, 1, 0}, bRight, step*0.92, bagH*0.88, bagDepth)
			mchkpAddOrientedBox(mats.concrete, center, bDir, mchkpVec3{0, 1, 0}, bRight, step*0.74, bagH*0.98, bagDepth*0.80)
		}
	}
}

func mchkpAddMilitaryTrussGantry(mats mchkpMaterials, span, height, zCenter float64) {
	halfSpan := span * 0.5
	colW := 0.24
	trussH := math.Min(0.72, height*0.17)
	beamBotY := height - trussH
	beamTopY := height

	// Two steel H-column piers with concrete anchor footings.
	for _, sx := range []float64{-1, 1} {
		px := sx * halfSpan
		mchkpAddBox(mats.concrete, mchkpVec3{px, 0.16, zCenter}, colW*2.2, 0.32, colW*2.2)
		mchkpAddBox(mats.steel, mchkpVec3{px, height * 0.5, zCenter}, colW, height, colW*0.42)
		mchkpAddBox(mats.steel, mchkpVec3{px, height * 0.5, zCenter - colW*0.42}, colW*0.88, height, colW*0.18)
		mchkpAddBox(mats.steel, mchkpVec3{px, height * 0.5, zCenter + colW*0.42}, colW*0.88, height, colW*0.18)

		// Angled knee brace into bottom chord.
		mchkpAddBeam(mats.steel,
			mchkpVec3{px, beamBotY - 0.65, zCenter},
			mchkpVec3{px - sx*0.65, beamBotY, zCenter},
			0.09, 0.09)

		// Concertina-wire angled outrigger brackets atop each pier.
		mchkpAddBeam(mats.steel,
			mchkpVec3{px, beamTopY, zCenter},
			mchkpVec3{px + sx*0.32, beamTopY + 0.36, zCenter},
			0.04, 0.04)
		mchkpAddBeacon(mats, mchkpVec3{px, beamTopY + 0.02, zCenter}, 0.15)
	}

	// Front and rear truss chords.
	trussD := 0.44
	for _, sz := range []float64{-1, 1} {
		z := zCenter + sz*trussD*0.5
		mchkpAddBox(mats.steel, mchkpVec3{0, beamBotY, z}, span+colW, 0.08, 0.08)
		mchkpAddBox(mats.steel, mchkpVec3{0, beamTopY, z}, span+colW, 0.08, 0.08)

		// Warren truss diagonals.
		bays := 8
		bayW := span / float64(bays)
		for i := 0; i < bays; i++ {
			x0 := -halfSpan + float64(i)*bayW
			x1 := x0 + bayW
			if i%2 == 0 {
				mchkpAddBeam(mats.steel, mchkpVec3{x0, beamBotY, z}, mchkpVec3{x1, beamTopY, z}, 0.055, 0.055)
			} else {
				mchkpAddBeam(mats.steel, mchkpVec3{x0, beamTopY, z}, mchkpVec3{x1, beamBotY, z}, 0.055, 0.055)
			}
		}
	}
	// Cross ties between front and rear chords.
	for i := 0; i <= 4; i++ {
		x := -halfSpan + span*float64(i)/4.0
		mchkpAddBox(mats.steel, mchkpVec3{x, beamTopY, zCenter}, 0.06, 0.06, trussD)
		mchkpAddBox(mats.steel, mchkpVec3{x, beamBotY, zCenter}, 0.06, 0.06, trussD)
	}

	// Central overhead checkpoint signboard mounted on incoming face.
	signW := math.Min(span*0.44, 2.50)
	signH := trussH * 0.82
	signZ := zCenter - trussD*0.5 - 0.06
	mchkpAddBox(mats.stripeB, mchkpVec3{0, (beamBotY + beamTopY) * 0.5, signZ}, signW, signH, 0.05)
	mchkpAddBox(mats.stripeA, mchkpVec3{0, beamTopY - 0.08, signZ - 0.025}, signW*0.96, 0.10, 0.02)
	mchkpAddBox(mats.stripeA, mchkpVec3{0, beamBotY + 0.08, signZ - 0.025}, signW*0.96, 0.10, 0.02)

	// Three overhead floodlight pods angled toward the approach lane.
	for _, xf := range []float64{-0.32, 0.0, 0.32} {
		mchkpAddFloodlightPod(mats, mchkpVec3{xf * span, beamBotY - 0.08, zCenter - trussD*0.55}, -0.45)
	}

	// Twin CCTV security cameras mounted on the gantry shoulders.
	mchkpAddSecurityCamera(mats, mchkpVec3{-halfSpan + 0.55, beamBotY - 0.14, zCenter - trussD*0.55}, 0.25)
	mchkpAddSecurityCamera(mats, mchkpVec3{halfSpan - 0.55, beamBotY - 0.14, zCenter - trussD*0.55}, -0.25)
}

// ---------------------------------------------------------------------------
// Style 2: Quarantine Hazmat Decontamination Checkpoint Arch
// ---------------------------------------------------------------------------

func mchkpBuildQuarantine(cfg mchkpOptions, rng *mchkpRNG, mats mchkpMaterials) {
	w, d, h := cfg.Width, cfg.Depth, cfg.Height
	laneW := w * 0.46
	halfLane := laneW * 0.5
	halfW := w * 0.5
	halfD := d * 0.5

	// Roadway curbs and drainage grate threshold.
	mchkpAddRoadCurbs(mats, laneW, d*0.88)
	mchkpAddBox(mats.steel, mchkpVec3{0, 0.02, 0.25}, laneW*0.94, 0.04, 0.58)

	// Retractable tire-spike strip ahead of the arch.
	mchkpAddSpikeStrip(mats, laneW*0.90, -halfD*0.44, cfg.Spikes)

	// Counterweighted yellow/black hazard striped barrier pole.
	mchkpAddBarrierArm(mats, -halfLane-0.20, halfLane+0.14, -halfD*0.18, 1.00, cfg.Open, false)

	// Sealed decontamination portal arch with misting manifold and strip curtains.
	archSpan := laneW + 0.80
	archDepth := math.Min(d*0.38, 1.85)
	mchkpAddQuarantineArch(mats, archSpan, archDepth, h, 0.25)

	// Left-flank sealed hazmat inspection cabin.
	cabinW := math.Max(1.20, (halfW-halfLane)*0.58)
	cabinD := math.Min(d*0.48, 2.35)
	cabinH := math.Min(h*0.62, 2.70)
	cabinX := -halfLane - 0.62 - cabinW*0.5
	mchkpAddQuarantineCabin(mats, cabinX, 0.10, cabinW, cabinD, cabinH)

	// Right-flank decontamination chemical tanks and pump skid.
	tankX := halfLane + 0.72 + (halfW-halfLane)*0.22
	mchkpAddDeconTankSkid(mats, tankX, 0.20, math.Min(1.35, (halfW-halfLane)*0.52), math.Min(2.10, d*0.40))

	// Concrete Jersey flank barriers with hazard stripe caps.
	jbLen := math.Min(2.0, d*0.36)
	mchkpAddJerseyBarrier(mats, -halfLane-0.42, -halfD*0.58, jbLen, 0.54, 0.90, 0.16)
	mchkpAddJerseyBarrier(mats, halfLane+0.42, -halfD*0.58, jbLen, 0.54, 0.90, -0.16)
	mchkpAddJerseyBarrier(mats, halfLane+0.42, halfD*0.56, jbLen*0.85, 0.54, 0.90, 0.08)

	// Freestanding biohazard STOP signboard.
	mchkpAddStopSignboard(mats, halfLane+0.50, -halfD*0.34, 2.30, "quarantine")
	_ = rng
}

func mchkpAddQuarantineArch(mats mchkpMaterials, span, archD, height, zCenter float64) {
	halfSpan := span * 0.5
	pierW := 0.44
	lintelH := math.Min(0.86, height*0.20)
	clearH := height - lintelH

	// Left and right insulated steel piers on concrete plinths.
	for _, sx := range []float64{-1, 1} {
		px := sx * halfSpan
		mchkpAddBox(mats.concrete, mchkpVec3{px, 0.18, zCenter}, pierW+0.22, 0.36, archD+0.24)
		mchkpAddBox(mats.structure, mchkpVec3{px, clearH * 0.5, zCenter}, pierW, clearH, archD)
		// Hazard stripe bands around piers.
		mchkpAddBox(mats.stripeA, mchkpVec3{px, 0.72, zCenter}, pierW+0.03, 0.16, archD+0.03)
		mchkpAddBox(mats.stripeB, mchkpVec3{px, 0.88, zCenter}, pierW+0.03, 0.10, archD+0.03)

		// Vertical pressurized decon supply riser pipe on inner face.
		pipeX := px - sx*(pierW*0.5+0.06)
		mchkpAddCylinder(mats.steel,
			mchkpVec3{pipeX, 0.36, zCenter},
			mchkpVec3{pipeX, clearH - 0.12, zCenter},
			0.045, 0.045, 10, true, true)
		// Side spray nozzles along pier.
		for _, yf := range []float64{0.32, 0.56, 0.78} {
			ny := clearH * yf
			mchkpAddCylinder(mats.steel,
				mchkpVec3{pipeX, ny, zCenter},
				mchkpVec3{pipeX - sx*0.14, ny, zCenter},
				0.024, 0.042, 8, true, true)
		}
	}

	// Overhead decontamination arch header / lintel.
	mchkpAddBox(mats.structure, mchkpVec3{0, clearH + lintelH*0.5, zCenter}, span+pierW+0.16, lintelH, archD+0.14)
	// Hazard stripe fascia on front and rear faces.
	for _, sz := range []float64{-1, 1} {
		fz := zCenter + sz*(archD*0.5+0.09)
		segCount := 10
		segW := (span + pierW) / float64(segCount)
		for i := 0; i < segCount; i++ {
			x := -(span+pierW)*0.5 + (float64(i)+0.5)*segW
			sm := mats.stripeA
			if i%2 == 1 {
				sm = mats.stripeB
			}
			mchkpAddBox(sm, mchkpVec3{x, clearH + 0.14, fz}, segW*0.98, 0.18, 0.03)
		}
	}

	// Central diamond biohazard warning placard on front lintel face.
	placardZ := zCenter - archD*0.5 - 0.11
	placardY := clearH + lintelH*0.58
	mchkpAddRotatedSquare(mats.stripeA, mchkpVec3{0, placardY, placardZ}, 0.52, 0.04)
	mchkpAddRotatedSquare(mats.stripeB, mchkpVec3{0, placardY, placardZ - 0.015}, 0.34, 0.03)

	// Overhead misting pipe bar with downward spray cones.
	barY := clearH - 0.08
	mchkpAddCylinder(mats.steel,
		mchkpVec3{-halfSpan + pierW*0.5, barY, zCenter},
		mchkpVec3{halfSpan - pierW*0.5, barY, zCenter},
		0.04, 0.04, 10, true, true)
	nozzles := 7
	for i := 0; i < nozzles; i++ {
		t := -0.42 + 0.84*float64(i)/float64(nozzles-1)
		nx := t * (span - pierW)
		mchkpAddCylinder(mats.steel,
			mchkpVec3{nx, barY, zCenter},
			mchkpVec3{nx, barY - 0.14, zCenter},
			0.022, 0.042, 8, true, true)
	}

	// Segmented flexible decon strip-curtain flaps along front/rear arch eaves.
	slatCount := 12
	slatSpan := span - pierW - 0.12
	slatW := slatSpan / float64(slatCount)
	slatH := math.Min(0.56, clearH*0.16)
	for i := 0; i < slatCount; i++ {
		sx := -slatSpan*0.5 + (float64(i)+0.5)*slatW
		mchkpAddBox(mats.glass, mchkpVec3{sx, clearH - slatH*0.5, zCenter + archD*0.44}, slatW*0.86, slatH, 0.02)
	}

	// Overhead floodlight pods, security cameras, and dual amber warning beacons.
	for _, xf := range []float64{-0.30, 0.0, 0.30} {
		mchkpAddFloodlightPod(mats, mchkpVec3{xf * span, height - 0.06, zCenter - archD*0.58}, -0.42)
	}
	mchkpAddSecurityCamera(mats, mchkpVec3{-halfSpan + 0.45, clearH - 0.04, zCenter - archD*0.56}, 0.22)
	mchkpAddSecurityCamera(mats, mchkpVec3{halfSpan - 0.45, clearH - 0.04, zCenter - archD*0.56}, -0.22)
	mchkpAddBeacon(mats, mchkpVec3{-halfSpan * 0.72, height + 0.02, zCenter}, 0.18)
	mchkpAddBeacon(mats, mchkpVec3{halfSpan * 0.72, height + 0.02, zCenter}, 0.18)
}

func mchkpAddQuarantineCabin(mats mchkpMaterials, cx, cz, w, d, h float64) {
	mchkpAddBox(mats.concrete, mchkpVec3{cx, 0.10, cz}, w+0.18, 0.20, d+0.18)
	mchkpAddBox(mats.structure, mchkpVec3{cx, 0.20 + h*0.46, cz}, w, h*0.92, d)
	// Wide sealed observation window inset.
	mchkpAddBox(mats.glass, mchkpVec3{cx + w*0.48, 0.20 + h*0.58, cz}, 0.08, h*0.36, d*0.72)
	mchkpAddBox(mats.glass, mchkpVec3{cx, 0.20 + h*0.58, cz - d*0.48}, w*0.72, h*0.36, 0.08)
	// Hazard stripe trim band.
	mchkpAddBox(mats.stripeA, mchkpVec3{cx, 0.20 + h*0.24, cz}, w+0.03, 0.14, d+0.03)
	// Roof HVAC filtration box and beacon.
	roofY := 0.20 + h*0.92
	mchkpAddBox(mats.steel, mchkpVec3{cx - w*0.14, roofY + 0.20, cz + d*0.10}, w*0.52, 0.40, d*0.46)
	mchkpAddBeacon(mats, mchkpVec3{cx + w*0.28, roofY + 0.02, cz - d*0.28}, 0.14)
}

func mchkpAddDeconTankSkid(mats mchkpMaterials, cx, cz, w, d float64) {
	// Steel containment skid.
	mchkpAddBox(mats.steel, mchkpVec3{cx, 0.09, cz}, w, 0.18, d)
	// Twin vertical chemical storage cylinders.
	tankR := math.Min(w*0.34, d*0.20)
	tankH := 1.55
	for _, sz := range []float64{-1, 1} {
		tz := cz + sz*d*0.25
		mchkpAddCylinder(mats.structure,
			mchkpVec3{cx, 0.18, tz},
			mchkpVec3{cx, 0.18 + tankH, tz},
			tankR, tankR, 14, true, true)
		mchkpAddCylinder(mats.stripeA,
			mchkpVec3{cx, 0.18 + tankH*0.52, tz},
			mchkpVec3{cx, 0.18 + tankH*0.66, tz},
			tankR+0.015, tankR+0.015, 14, false, false)
		mchkpAddCylinder(mats.steel,
			mchkpVec3{cx, 0.18 + tankH, tz},
			mchkpVec3{cx, 0.18 + tankH + 0.12, tz},
			tankR*0.42, tankR*0.36, 10, true, true)
	}
	// Overhead manifold bridge connecting the two tanks.
	mchkpAddCylinder(mats.steel,
		mchkpVec3{cx, 0.18 + tankH + 0.08, cz - d*0.25},
		mchkpVec3{cx, 0.18 + tankH + 0.08, cz + d*0.25},
		0.036, 0.036, 8, true, true)
}

// ---------------------------------------------------------------------------
// Style 3: Sci-Fi Armored Security Scanning Checkpoint Portal
// ---------------------------------------------------------------------------

func mchkpBuildSciFi(cfg mchkpOptions, rng *mchkpRNG, mats mchkpMaterials) {
	w, d, h := cfg.Width, cfg.Depth, cfg.Height
	laneW := w * 0.46
	halfLane := laneW * 0.5
	halfW := w * 0.5
	halfD := d * 0.5

	// Armored roadbed curb guides and central scanner induction pad.
	mchkpAddRoadCurbs(mats, laneW, d*0.90)
	mchkpAddBox(mats.steel, mchkpVec3{0, 0.025, 0.18}, laneW*0.92, 0.05, 0.90)
	mchkpAddBox(mats.floodlight, mchkpVec3{0, 0.052, 0.18}, laneW*0.84, 0.012, 0.10)

	// Retractable road tire-spike strip.
	mchkpAddSpikeStrip(mats, laneW*0.90, -halfD*0.44, cfg.Spikes)

	// Counterweighted tapered sci-fi barrier arm.
	mchkpAddBarrierArm(mats, -halfLane-0.22, halfLane+0.16, -halfD*0.18, 1.04, cfg.Open, true)

	// Armored overhead security scanning portal.
	portalSpan := laneW + 0.96
	portalDepth := math.Min(d*0.42, 2.05)
	mchkpAddSciFiPortal(mats, portalSpan, portalDepth, h, 0.18)

	// Left-flank armored security control pod.
	podW := math.Max(1.25, (halfW-halfLane)*0.58)
	podD := math.Min(d*0.48, 2.30)
	podH := math.Min(h*0.64, 2.80)
	podX := -halfLane - 0.68 - podW*0.5
	mchkpAddSciFiControlPod(mats, podX, 0.08, podW, podD, podH)

	// Right-flank sensor pylon and armored blast-shield barricades.
	pylonX := halfLane + 0.72 + (halfW-halfLane)*0.22
	mchkpAddSciFiSensorPylon(mats, pylonX, 0.22, math.Min(h*0.74, 3.30))

	// Armored faceted Jersey flank barricades.
	jbLen := math.Min(1.95, d*0.34)
	mchkpAddJerseyBarrier(mats, -halfLane-0.44, -halfD*0.60, jbLen, 0.56, 0.94, 0.20)
	mchkpAddJerseyBarrier(mats, halfLane+0.44, -halfD*0.60, jbLen, 0.56, 0.94, -0.20)
	mchkpAddJerseyBarrier(mats, halfLane+0.44, halfD*0.56, jbLen*0.85, 0.56, 0.94, 0.12)

	// Armored STOP / SCAN signboard.
	mchkpAddStopSignboard(mats, halfLane+0.52, -halfD*0.32, 2.35, "scifi")
	_ = rng
}

func mchkpAddSciFiPortal(mats mchkpMaterials, span, portalD, height, zCenter float64) {
	halfSpan := span * 0.5
	pierW := 0.58
	lintelH := math.Min(0.96, height*0.22)
	clearH := height - lintelH

	// Splayed armored blast piers with recessed scanner emitter strips.
	for _, sx := range []float64{-1, 1} {
		px := sx * halfSpan
		// Reinforced blast concrete footing.
		mchkpAddBox(mats.concrete, mchkpVec3{px, 0.20, zCenter}, pierW+0.32, 0.40, portalD+0.26)
		// Main tapered armor pier (lower wider skirt + upper angled column).
		mchkpAddBox(mats.structure, mchkpVec3{px + sx*0.08, 0.95, zCenter}, pierW+0.16, 1.50, portalD)
		mchkpAddBox(mats.structure, mchkpVec3{px, clearH*0.5 + 0.25, zCenter}, pierW, clearH-0.50, portalD*0.88)

		// Outer armored buttress ribs.
		for _, sz := range []float64{-0.36, 0.36} {
			mchkpAddBeam(mats.steel,
				mchkpVec3{px + sx*(pierW*0.5+0.22), 0.30, zCenter + sz*portalD},
				mchkpVec3{px + sx*(pierW*0.5+0.02), clearH, zCenter + sz*portalD},
				0.10, 0.14)
		}

		// Inner vertical terahertz scanner emitter recess and glowing strip.
		innerX := px - sx*(pierW*0.5+0.01)
		mchkpAddBox(mats.steel, mchkpVec3{innerX, clearH * 0.52, zCenter}, 0.08, clearH*0.76, 0.34)
		mchkpAddBox(mats.floodlight, mchkpVec3{innerX - sx*0.03, clearH * 0.52, zCenter}, 0.03, clearH*0.70, 0.12)

		// Amber tactical chevron bands on front pier faces.
		mchkpAddBox(mats.stripeA, mchkpVec3{px, 1.45, zCenter - portalD*0.51}, pierW*0.82, 0.12, 0.03)
		mchkpAddBox(mats.stripeB, mchkpVec3{px, 1.60, zCenter - portalD*0.51}, pierW*0.82, 0.08, 0.03)
	}

	// Stepped armored overhead scanning lintel.
	mchkpAddBox(mats.structure, mchkpVec3{0, clearH + lintelH*0.42, zCenter}, span+pierW+0.26, lintelH*0.84, portalD*0.92)
	mchkpAddBox(mats.steel, mchkpVec3{0, height - 0.08, zCenter}, span+pierW*0.4, 0.20, portalD*0.72)

	// Angled chamfered armor brow plates on front and back.
	for _, sz := range []float64{-1, 1} {
		mchkpAddBox(mats.structure,
			mchkpVec3{0, clearH + lintelH*0.52, zCenter + sz*(portalD*0.48)},
			span*0.86, lintelH*0.52, 0.12)
	}

	// Underside overhead X-ray emitter housing and glowing linear scan bar.
	mchkpAddBox(mats.steel, mchkpVec3{0, clearH - 0.07, zCenter}, span-pierW-0.12, 0.14, 0.44)
	mchkpAddBox(mats.floodlight, mchkpVec3{0, clearH - 0.145, zCenter}, span-pierW-0.28, 0.025, 0.16)

	// Dorsal comms fin and status beacon array.
	mchkpAddBox(mats.steel, mchkpVec3{0, height + 0.18, zCenter}, 1.40, 0.24, 0.28)
	mchkpAddBox(mats.beacon, mchkpVec3{0, height + 0.22, zCenter - 0.15}, 1.10, 0.10, 0.04)
	mchkpAddBeacon(mats, mchkpVec3{-halfSpan * 0.74, height + 0.04, zCenter}, 0.16)
	mchkpAddBeacon(mats, mchkpVec3{halfSpan * 0.74, height + 0.04, zCenter}, 0.16)

	// Overhead floodlight pods and gimballed turret cameras.
	for _, xf := range []float64{-0.28, 0.28} {
		mchkpAddFloodlightPod(mats, mchkpVec3{xf * span, clearH + 0.08, zCenter - portalD*0.56}, -0.38)
	}
	mchkpAddSecurityCamera(mats, mchkpVec3{-halfSpan + 0.50, clearH - 0.10, zCenter - portalD*0.52}, 0.26)
	mchkpAddSecurityCamera(mats, mchkpVec3{halfSpan - 0.50, clearH - 0.10, zCenter - portalD*0.52}, -0.26)
}

func mchkpAddSciFiControlPod(mats mchkpMaterials, cx, cz, w, d, h float64) {
	// Reinforced concrete base pad.
	mchkpAddBox(mats.concrete, mchkpVec3{cx, 0.12, cz}, w+0.26, 0.24, d+0.26)
	// Lower armored hull.
	mchkpAddBox(mats.structure, mchkpVec3{cx, 0.24 + h*0.24, cz}, w, h*0.48, d)
	// Recessed wrap-around tinted visor glass.
	visorY := 0.24 + h*0.64
	mchkpAddBox(mats.glass, mchkpVec3{cx, visorY, cz}, w*0.92, h*0.30, d*0.92)
	// Corner armor struts.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mchkpAddBox(mats.steel, mchkpVec3{cx + sx*w*0.46, visorY, cz + sz*d*0.46}, 0.14, h*0.32, 0.14)
		}
	}
	// Stepped armored roof cap + comms dish.
	roofY := 0.24 + h*0.79
	mchkpAddBox(mats.structure, mchkpVec3{cx, roofY + h*0.10, cz}, w+0.14, h*0.20, d+0.14)
	mchkpAddBox(mats.stripeA, mchkpVec3{cx + w*0.51, 0.24 + h*0.42, cz}, 0.03, 0.10, d*0.80)
	// Roof radar mast and beacon.
	mastTop := roofY + h*0.20 + 0.42
	mchkpAddCylinder(mats.steel,
		mchkpVec3{cx - w*0.20, roofY + h*0.20, cz + d*0.18},
		mchkpVec3{cx - w*0.20, mastTop, cz + d*0.18},
		0.05, 0.04, 8, true, true)
	mchkpAddCylinder(mats.stripeB,
		mchkpVec3{cx - w*0.20, mastTop, cz + d*0.18},
		mchkpVec3{cx - w*0.20, mastTop + 0.16, cz + d*0.02},
		0.26, 0.06, 12, true, true)
	mchkpAddBeacon(mats, mchkpVec3{cx + w*0.26, roofY + h*0.20, cz - d*0.26}, 0.14)
}

func mchkpAddSciFiSensorPylon(mats mchkpMaterials, cx, cz, h float64) {
	mchkpAddBox(mats.concrete, mchkpVec3{cx, 0.16, cz}, 0.90, 0.32, 0.90)
	mchkpAddBox(mats.structure, mchkpVec3{cx, 0.32 + h*0.44, cz}, 0.46, h*0.88, 0.54)
	mchkpAddBox(mats.steel, mchkpVec3{cx, 0.32 + h*0.88, cz}, 0.58, 0.22, 0.62)
	// Vertical sensor lens and emitter strip facing incoming lane.
	mchkpAddBox(mats.glass, mchkpVec3{cx, 0.32 + h*0.58, cz - 0.28}, 0.24, h*0.34, 0.04)
	mchkpAddBox(mats.beacon, mchkpVec3{cx, 0.32 + h*0.80, cz - 0.29}, 0.30, 0.08, 0.04)
	mchkpAddCylinder(mats.steel,
		mchkpVec3{cx, 0.32 + h*0.99, cz},
		mchkpVec3{cx, 0.32 + h*0.99 + 0.55, cz},
		0.03, 0.012, 8, true, true)
}

// ---------------------------------------------------------------------------
// Shared Checkpoint Components
// ---------------------------------------------------------------------------

func mchkpAddRoadCurbs(mats mchkpMaterials, laneW, depth float64) {
	halfLane := laneW * 0.5
	for _, sx := range []float64{-1, 1} {
		mchkpAddBox(mats.concrete, mchkpVec3{sx * (halfLane + 0.14), 0.09, 0}, 0.24, 0.18, depth)
	}
	// Threshold stop bar painted across incoming roadway.
	mchkpAddBox(mats.stripeB, mchkpVec3{0, 0.012, -depth * 0.36}, laneW*0.88, 0.024, 0.22)
}

func mchkpAddSpikeStrip(mats mchkpMaterials, span, zCenter float64, deployed bool) {
	// Low-profile beveled steel housing plate embedded across the road lane.
	plateH := 0.055
	plateD := 0.34
	mchkpAddBox(mats.steel, mchkpVec3{0, plateH * 0.5, zCenter}, span, plateH, plateD)
	// Ramp lips on front and back edges.
	mchkpAddBox(mats.steel, mchkpVec3{0, plateH * 0.25, zCenter - plateD*0.56}, span, plateH*0.5, 0.08)
	mchkpAddBox(mats.steel, mchkpVec3{0, plateH * 0.25, zCenter + plateD*0.56}, span, plateH*0.5, 0.08)
	// High-visibility end caps.
	for _, sx := range []float64{-1, 1} {
		mchkpAddBox(mats.stripeA, mchkpVec3{sx * (span*0.5 + 0.06), plateH * 0.72, zCenter}, 0.12, plateH*1.44, plateD+0.04)
	}

	// Row of retractable tire spikes.
	spikeCount := int(math.Max(8, math.Round(span/0.20)))
	usable := span - 0.24
	spikeH := 0.12
	if !deployed {
		spikeH = 0.012
	}
	for i := 0; i < spikeCount; i++ {
		x := -usable*0.5 + usable*float64(i)/float64(spikeCount-1)
		baseY := plateH
		mchkpAddCylinder(mats.steel,
			mchkpVec3{x, baseY, zCenter},
			mchkpVec3{x, baseY + spikeH, zCenter - 0.02},
			0.022, 0.004, 6, true, true)
	}
}

func mchkpAddBarrierArm(mats mchkpMaterials, pivotX, catchX, zCenter, pivotY, open float64, scifi bool) {
	// Left pivot pedestal stanchion.
	mchkpAddBox(mats.concrete, mchkpVec3{pivotX, 0.12, zCenter}, 0.56, 0.24, 0.56)
	mchkpAddBox(mats.steel, mchkpVec3{pivotX, pivotY * 0.54, zCenter}, 0.34, pivotY*1.08, 0.36)
	// Pivot axle housing.
	mchkpAddCylinder(mats.steel,
		mchkpVec3{pivotX, pivotY, zCenter - 0.24},
		mchkpVec3{pivotX, pivotY, zCenter + 0.24},
		0.075, 0.075, 12, true, true)

	// Right-side barrier catch fork stanchion.
	mchkpAddBox(mats.concrete, mchkpVec3{catchX, 0.10, zCenter}, 0.36, 0.20, 0.36)
	mchkpAddBox(mats.steel, mchkpVec3{catchX, pivotY * 0.48, zCenter}, 0.12, pivotY*0.96, 0.12)
	// U-shaped catch fork jaws.
	mchkpAddBox(mats.steel, mchkpVec3{catchX, pivotY - 0.04, zCenter}, 0.14, 0.06, 0.22)
	mchkpAddBox(mats.steel, mchkpVec3{catchX, pivotY + 0.06, zCenter - 0.09}, 0.12, 0.18, 0.04)
	mchkpAddBox(mats.steel, mchkpVec3{catchX, pivotY + 0.06, zCenter + 0.09}, 0.12, 0.18, 0.04)

	// Barrier arm rotation angle: 0 rad (horizontal closed) to ~82 deg (raised open).
	angle := open * (82.0 * math.Pi / 180.0)
	ca, sa := math.Cos(angle), math.Sin(angle)
	armDir := mchkpVec3{ca, sa, 0}
	armUp := mchkpVec3{-sa, ca, 0}
	armFwd := mchkpVec3{0, 0, 1}

	armLen := (catchX - pivotX) + 0.10
	pivot := mchkpVec3{pivotX, pivotY, zCenter}

	// Striped barrier pole segments extending from pivot toward +X.
	segCount := 10
	segLen := armLen / float64(segCount)
	armH := 0.11
	armD := 0.06
	if scifi {
		armH = 0.13
		armD = 0.08
	}
	for i := 0; i < segCount; i++ {
		dist := (float64(i) + 0.5) * segLen
		c := mchkpAdd(pivot, mchkpScale(armDir, dist))
		sm := mats.stripeA
		if i%2 == 1 {
			sm = mats.stripeB
		}
		taper := 1.0 - 0.22*float64(i)/float64(segCount)
		mchkpAddOrientedBox(sm, c, armDir, armUp, armFwd, segLen*0.99, armH*taper, armD)
	}

	// Hanging skirt lattice rods (for military/quarantine) or glowing strip (for scifi).
	if scifi {
		c := mchkpAdd(pivot, mchkpScale(armDir, armLen*0.5))
		c = mchkpAdd(c, mchkpScale(armUp, -armH*0.55))
		mchkpAddOrientedBox(mats.beacon, c, armDir, armUp, armFwd, armLen*0.86, 0.025, 0.03)
	} else {
		// Center red/amber reflector lamp on arm.
		lampC := mchkpAdd(pivot, mchkpScale(armDir, armLen*0.5))
		lampC = mchkpAdd(lampC, mchkpScale(armUp, armH*0.70))
		mchkpAddOrientedBox(mats.beacon, lampC, armDir, armUp, armFwd, 0.14, 0.08, 0.08)
	}

	// Rear counterweight tail boom and heavy ballast block extending toward -armDir.
	tailLen := 0.78
	tailC := mchkpAdd(pivot, mchkpScale(armDir, -tailLen*0.5))
	mchkpAddOrientedBox(mats.steel, tailC, armDir, armUp, armFwd, tailLen, 0.10, 0.09)

	cwCenter := mchkpAdd(pivot, mchkpScale(armDir, -tailLen))
	mchkpAddOrientedBox(mats.steel, cwCenter, armDir, armUp, armFwd, 0.34, 0.30, 0.28)
	// Counterweight warning stripe cap.
	cwCap := mchkpAdd(cwCenter, mchkpScale(armDir, -0.18))
	mchkpAddOrientedBox(mats.stripeA, cwCap, armDir, armUp, armFwd, 0.04, 0.26, 0.26)
}

func mchkpAddJerseyBarrier(mats mchkpMaterials, cx, cz, length, baseW, height, yaw float64) {
	ca, sa := math.Cos(yaw), math.Sin(yaw)
	dir := mchkpVec3{sa, 0, ca}
	right := mchkpVec3{ca, 0, -sa}
	up := mchkpVec3{0, 1, 0}

	// Three-tier stepped Jersey barrier profile: wide foot, sloped mid-body, narrow crest.
	footH := height * 0.26
	midH := height * 0.42
	topH := height - footH - midH

	mchkpAddOrientedBox(mats.concrete, mchkpVec3{cx, footH * 0.5, cz}, right, up, dir, baseW, footH, length)
	mchkpAddOrientedBox(mats.concrete, mchkpVec3{cx, footH + midH*0.5, cz}, right, up, dir, baseW*0.64, midH, length*0.98)
	mchkpAddOrientedBox(mats.concrete, mchkpVec3{cx, footH + midH + topH*0.5, cz}, right, up, dir, baseW*0.36, topH, length*0.96)

	// Hazard reflector stripe on top crest.
	mchkpAddOrientedBox(mats.stripeA, mchkpVec3{cx, height + 0.02, cz}, right, up, dir, baseW*0.32, 0.04, length*0.52)
}

func mchkpAddFloodlightPod(mats mchkpMaterials, pos mchkpVec3, pitch float64) {
	// Mounting bracket arm.
	mchkpAddBox(mats.steel, mchkpVec3{pos.x, pos.y + 0.08, pos.z + 0.06}, 0.08, 0.14, 0.12)
	// Tilted housing and emissive lens facing downward toward incoming traffic (-Z).
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	right := mchkpVec3{1, 0, 0}
	fwd := mchkpVec3{0, sp, -cp}
	up := mchkpVec3{0, cp, sp}

	mchkpAddOrientedBox(mats.steel, pos, right, up, fwd, 0.34, 0.20, 0.16)
	lensPos := mchkpAdd(pos, mchkpScale(fwd, 0.085))
	mchkpAddOrientedBox(mats.floodlight, lensPos, right, up, fwd, 0.28, 0.15, 0.025)
}

func mchkpAddSecurityCamera(mats mchkpMaterials, pos mchkpVec3, yaw float64) {
	// L-shaped mounting arm.
	mchkpAddBox(mats.steel, mchkpVec3{pos.x, pos.y + 0.10, pos.z + 0.08}, 0.05, 0.18, 0.05)
	mchkpAddBox(mats.steel, mchkpVec3{pos.x, pos.y + 0.02, pos.z + 0.02}, 0.05, 0.05, 0.16)

	cy, sy := math.Cos(yaw), math.Sin(yaw)
	pitch := -0.34
	cp, sp := math.Cos(pitch), math.Sin(pitch)
	fwd := mchkpNormalizeVec(mchkpVec3{sy * cp, sp, -cy * cp})
	right := mchkpNormalizeVec(mchkpVec3{cy, 0, sy})
	up := mchkpNormalizeVec(mchkpCross(fwd, right))

	// Camera body, weather hood, and front optical lens.
	mchkpAddOrientedBox(mats.structure, pos, right, up, fwd, 0.12, 0.11, 0.24)
	hoodPos := mchkpAdd(pos, mchkpScale(up, 0.065))
	hoodPos = mchkpAdd(hoodPos, mchkpScale(fwd, 0.04))
	mchkpAddOrientedBox(mats.steel, hoodPos, right, up, fwd, 0.14, 0.02, 0.28)
	lensPos := mchkpAdd(pos, mchkpScale(fwd, 0.125))
	mchkpAddOrientedBox(mats.glass, lensPos, right, up, fwd, 0.075, 0.075, 0.025)
}

func mchkpAddBeacon(mats mchkpMaterials, basePos mchkpVec3, height float64) {
	mchkpAddCylinder(mats.steel,
		basePos,
		mchkpVec3{basePos.x, basePos.y + height*0.34, basePos.z},
		0.085, 0.075, 12, true, true)
	mchkpAddCylinder(mats.beacon,
		mchkpVec3{basePos.x, basePos.y + height*0.34, basePos.z},
		mchkpVec3{basePos.x, basePos.y + height, basePos.z},
		0.072, 0.058, 12, true, true)
}

func mchkpAddStopSignboard(mats mchkpMaterials, cx, cz, height float64, style string) {
	// Weighted concrete footing + twin steel posts.
	mchkpAddBox(mats.concrete, mchkpVec3{cx, 0.08, cz}, 0.72, 0.16, 0.42)
	postH := height - 0.45
	for _, sx := range []float64{-0.22, 0.22} {
		mchkpAddCylinder(mats.steel,
			mchkpVec3{cx + sx, 0.16, cz},
			mchkpVec3{cx + sx, postH, cz},
			0.032, 0.032, 8, true, true)
	}

	boardY := height - 0.36
	boardW := 0.84
	boardH := 0.64
	if style == "quarantine" {
		// Diamond warning sign over rectangular placard.
		mchkpAddBox(mats.stripeB, mchkpVec3{cx, boardY - 0.16, cz}, boardW, 0.28, 0.04)
		mchkpAddRotatedSquare(mats.stripeA, mchkpVec3{cx, boardY + 0.24, cz - 0.02}, 0.54, 0.04)
		mchkpAddRotatedSquare(mats.stripeB, mchkpVec3{cx, boardY + 0.24, cz - 0.035}, 0.34, 0.03)
	} else {
		// Framed STOP / CHECKPOINT signboard facing incoming (-Z) traffic.
		mchkpAddBox(mats.steel, mchkpVec3{cx, boardY, cz}, boardW+0.06, boardH+0.06, 0.04)
		mchkpAddBox(mats.stripeA, mchkpVec3{cx, boardY, cz - 0.02}, boardW, boardH, 0.03)
		mchkpAddBox(mats.stripeB, mchkpVec3{cx, boardY, cz - 0.035}, boardW*0.82, boardH*0.26, 0.02)
		if style == "scifi" {
			mchkpAddBox(mats.beacon, mchkpVec3{cx, boardY + boardH*0.5 + 0.05, cz}, boardW*0.65, 0.05, 0.05)
		}
	}
}

// ---------------------------------------------------------------------------
// Low-Level Geometry Primitives
// ---------------------------------------------------------------------------

func mchkpAddBox(sm *mchkpSubmesh, center mchkpVec3, w, h, d float64) {
	mchkpAddOrientedBox(sm, center, mchkpVec3{1, 0, 0}, mchkpVec3{0, 1, 0}, mchkpVec3{0, 0, 1}, w, h, d)
}

func mchkpAddRotatedSquare(sm *mchkpSubmesh, center mchkpVec3, side, thickness float64) {
	s := math.Sqrt(0.5)
	mchkpAddOrientedBox(sm, center, mchkpVec3{s, s, 0}, mchkpVec3{-s, s, 0}, mchkpVec3{0, 0, 1}, side, side, thickness)
}

func mchkpAddBeam(sm *mchkpSubmesh, p0, p1 mchkpVec3, w, h float64) {
	axis := mchkpSub(p1, p0)
	length := mchkpLen(axis)
	if length < 1e-6 {
		return
	}
	dir := mchkpNormalizeVec(axis)
	u, v := mchkpOrthonormalBasis(dir)
	mid := mchkpLerp(p0, p1, 0.5)
	mchkpAddOrientedBox(sm, mid, u, v, dir, w, h, length)
}

func mchkpAddOrientedBox(sm *mchkpSubmesh, center, right, up, fwd mchkpVec3, w, h, d float64) {
	hx, hy, hz := w*0.5, h*0.5, d*0.5
	p := func(sx, sy, sz float64) mchkpVec3 {
		return mchkpAdd(center, mchkpAdd(
			mchkpScale(right, sx*hx),
			mchkpAdd(mchkpScale(up, sy*hy), mchkpScale(fwd, sz*hz)),
		))
	}

	c000 := p(-1, -1, -1)
	c100 := p(1, -1, -1)
	c110 := p(1, 1, -1)
	c010 := p(-1, 1, -1)
	c001 := p(-1, -1, 1)
	c101 := p(1, -1, 1)
	c111 := p(1, 1, 1)
	c011 := p(-1, 1, 1)

	mchkpAddQuad(sm, c001, c101, c111, c011) // +fwd
	mchkpAddQuad(sm, c100, c000, c010, c110) // -fwd
	mchkpAddQuad(sm, c101, c100, c110, c111) // +right
	mchkpAddQuad(sm, c000, c001, c011, c010) // -right
	mchkpAddQuad(sm, c011, c111, c110, c010) // +up
	mchkpAddQuad(sm, c000, c100, c101, c001) // -up
}

func mchkpAddCylinder(sm *mchkpSubmesh, p0, p1 mchkpVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mchkpSub(p1, p0)
	if mchkpLen(axis) < 1e-9 {
		return
	}
	dir := mchkpNormalizeVec(axis)
	u, v := mchkpOrthonormalBasis(dir)

	ring0 := make([]mchkpVec3, segs)
	ring1 := make([]mchkpVec3, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mchkpAdd(mchkpScale(u, ca), mchkpScale(v, sa))
		ring0[i] = mchkpAdd(p0, mchkpScale(radial, r0))
		ring1[i] = mchkpAdd(p1, mchkpScale(radial, r1))
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		mchkpAddQuad(sm, ring0[i], ring0[j], ring1[j], ring1[i])
	}
	if cap0 && r0 > 1e-9 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			mchkpAddTri(sm, p0, ring0[j], ring0[i])
		}
	}
	if cap1 && r1 > 1e-9 {
		for i := 0; i < segs; i++ {
			j := (i + 1) % segs
			mchkpAddTri(sm, p1, ring1[i], ring1[j])
		}
	}
}

func mchkpAddQuad(sm *mchkpSubmesh, a, b, c, d mchkpVec3) {
	nx, ny, nz := mchkpTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
		math3d.Vec3{X: float32(d.x), Y: float32(d.y), Z: float32(d.z)},
	)
	sm.normals = append(sm.normals, n, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 1, Y: 1},
		math3d.Vec2{X: 0, Y: 1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2, base, base+2, base+3)
}

func mchkpAddTri(sm *mchkpSubmesh, a, b, c mchkpVec3) {
	nx, ny, nz := mchkpTriNormal(a.x, a.y, a.z, b.x, b.y, b.z, c.x, c.y, c.z)
	n := math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)}
	base := uint32(len(sm.positions))
	sm.positions = append(sm.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
	)
	sm.normals = append(sm.normals, n, n, n)
	sm.uvs = append(sm.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 0.5, Y: 1},
	)
	sm.indices = append(sm.indices, base, base+1, base+2)
}

// ---------------------------------------------------------------------------
// Math, Color, PRNG, and Atomic IO Helpers
// ---------------------------------------------------------------------------

func mchkpAdd(a, b mchkpVec3) mchkpVec3           { return mchkpVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mchkpSub(a, b mchkpVec3) mchkpVec3           { return mchkpVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mchkpScale(a mchkpVec3, s float64) mchkpVec3 { return mchkpVec3{a.x * s, a.y * s, a.z * s} }
func mchkpLen(a mchkpVec3) float64                { return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z) }

func mchkpLerp(a, b mchkpVec3, t float64) mchkpVec3 {
	return mchkpVec3{
		x: a.x + (b.x-a.x)*t,
		y: a.y + (b.y-a.y)*t,
		z: a.z + (b.z-a.z)*t,
	}
}

func mchkpCross(a, b mchkpVec3) mchkpVec3 {
	return mchkpVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mchkpOrthonormalBasis(dir mchkpVec3) (mchkpVec3, mchkpVec3) {
	ref := mchkpVec3{0, 1, 0}
	if math.Abs(dir.y) > 0.92 {
		ref = mchkpVec3{1, 0, 0}
	}
	u := mchkpNormalizeVec(mchkpCross(ref, dir))
	v := mchkpNormalizeVec(mchkpCross(dir, u))
	return u, v
}

func mchkpNormalizeVec(v mchkpVec3) mchkpVec3 {
	nx, ny, nz := mchkpNormalize3(v.x, v.y, v.z)
	return mchkpVec3{nx, ny, nz}
}

func mchkpNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mchkpTriNormal(ax, ay, az, bx, by, bz, cx, cy, cz float64) (float64, float64, float64) {
	ux, uy, uz := bx-ax, by-ay, bz-az
	vx, vy, vz := cx-ax, cy-ay, cz-az
	return mchkpNormalize3(
		uy*vz-uz*vy,
		uz*vx-ux*vz,
		ux*vy-uy*vx,
	)
}

func mchkpHexLinear(r, g, b uint8) [3]float64 {
	return [3]float64{
		mchkpSRGBToLinear(float64(r) / 255.0),
		mchkpSRGBToLinear(float64(g) / 255.0),
		mchkpSRGBToLinear(float64(b) / 255.0),
	}
}

func mchkpSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mchkpTintRGB(rgb [3]float64, scale float64) [3]float64 {
	var out [3]float64
	for i := range rgb {
		v := rgb[i] * scale
		if v > 1.0 {
			v = 1.0
		}
		if v < 0.0 {
			v = 0.0
		}
		out[i] = v
	}
	return out
}

func mchkpVec4Color(rgb [3]float64) math3d.Vec4 {
	return math3d.Vec4{X: float32(rgb[0]), Y: float32(rgb[1]), Z: float32(rgb[2]), W: 1.0}
}

func mchkpIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mchkpCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

// mchkpRNG is a deterministic xorshift64* PRNG.
type mchkpRNG struct {
	state uint64
}

func mchkpNewRNG(seed int64) *mchkpRNG {
	s := uint64(seed) ^ 0x9E3779B97F4A7C15
	if s == 0 {
		s = 0xD1B54A32D192ED03
	}
	return &mchkpRNG{state: s}
}

func (r *mchkpRNG) Uint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545F4914F6CDD1D
}

func (r *mchkpRNG) Float64() float64 {
	return float64(r.Uint64()>>11) * (1.0 / (1 << 53))
}

func mchkpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcheckpoint-*.tmp")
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
