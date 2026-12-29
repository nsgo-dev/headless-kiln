package meshcon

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mctpnDefaultStyle    = "industrial"
	mctpnDefaultMaterial = "steel"
	mctpnDefaultOpen     = 0.0
	mctpnDefaultLit      = true
	mctpnDefaultSeed     = int64(1)

	mctpnMinWidth  = 0.20
	mctpnMaxWidth  = 2.50
	mctpnMinDepth  = 0.06
	mctpnMaxDepth  = 1.00
	mctpnMinHeight = 0.25
	mctpnMaxHeight = 2.80
	mctpnMaxOpen   = 135.0
)

var MeshcontrolpanelCommand = &clikit.Command{
	Name:    "meshcontrolpanel",
	Summary: "Generate procedural wall-mounted industrial switchgear, sci-fi starship door-lock terminal, and nuclear analog meter control panel GLBs",
	Define:  mctpnDefine,
}

type mctpnOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Open     float64
	Lit      bool
	Seed     int64
}

type mctpnReport struct {
	Output      string     `json:"output"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Open        float64    `json:"open"`
	Lit         bool       `json:"lit"`
	HasEmissive bool       `json:"hasEmissive"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mctpnResult struct {
	clikit.Result
	mctpnReport
}

func mctpnDefaultOptions() mctpnOptions {
	return mctpnOptions{
		Style:    mctpnDefaultStyle,
		Material: mctpnDefaultMaterial,
		Width:    0,
		Depth:    0,
		Height:   0,
		Open:     mctpnDefaultOpen,
		Lit:      mctpnDefaultLit,
		Seed:     mctpnDefaultSeed,
	}
}

func mctpnValidStyle(s string) bool {
	switch s {
	case "industrial", "scifi", "nuclear":
		return true
	default:
		return false
	}
}

func mctpnValidMaterial(m string) bool {
	switch m {
	case "steel", "enamel", "titanium", "weathered", "hazard":
		return true
	default:
		return false
	}
}

func mctpnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	defaults := mctpnDefaultOptions()
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		openDeg  float64
		lit      bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", defaults.Style, "panel `style`: industrial, scifi, or nuclear")
	fs.StringVar(&material, "material", defaults.Material, "enclosure `material` preset: steel, enamel, titanium, weathered, or hazard")
	fs.Float64Var(&width, "width", defaults.Width, "target overall `width` in meters (0 uses style default; 0.20..2.50)")
	fs.Float64Var(&depth, "depth", defaults.Depth, "target overall `depth` in meters (0 uses style default; 0.06..1.00)")
	fs.Float64Var(&height, "height", defaults.Height, "target overall `height` in meters (0 uses style default; 0.25..2.80)")
	fs.Float64Var(&openDeg, "open-angle", defaults.Open, "hinged service cover door opening `angle` in degrees (0..135)")
	fs.BoolVar(&lit, "lit", defaults.Lit, "enable emissive display screen, status LEDs, and indicator lamps")
	fs.Int64Var(&seed, "seed", defaults.Seed, "deterministic PRNG `seed` for dial readings, switch angles, and indicator variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh controlpanel takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh controlpanel needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mctpnValidStyle(style) {
			return clikit.Usagef("-style must be industrial, scifi, or nuclear, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if !mctpnValidMaterial(material) {
			return clikit.Usagef("-material must be steel, enamel, titanium, weathered, or hazard, got %q", material)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || (width != 0 && (width < mctpnMinWidth || width > mctpnMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%.2f, %.2f], got %v", mctpnMinWidth, mctpnMaxWidth, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || (depth != 0 && (depth < mctpnMinDepth || depth > mctpnMaxDepth)) {
			return clikit.Usagef("-depth must be 0 or in [%.2f, %.2f], got %v", mctpnMinDepth, mctpnMaxDepth, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || (height != 0 && (height < mctpnMinHeight || height > mctpnMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%.2f, %.2f], got %v", mctpnMinHeight, mctpnMaxHeight, height)
		}
		if math.IsNaN(openDeg) || math.IsInf(openDeg, 0) || openDeg < 0 || openDeg > mctpnMaxOpen {
			return clikit.Usagef("-open-angle must be in [0, %.0f], got %v", mctpnMaxOpen, openDeg)
		}

		opts := mctpnOptions{
			Style:    style,
			Material: material,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Open:     openDeg,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mctpnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mctpnResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcontrolpanel"},
			mctpnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, size=%.2fx%.2fx%.2fm, open=%.1fdeg, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// --- Material buckets & scene assembly ---

type mctpnMaterials struct {
	enclosure  *mctpnSubmesh
	trim       *mctpnSubmesh
	chrome     *mctpnSubmesh
	rubber     *mctpnSubmesh
	hazard     *mctpnSubmesh
	estopRed   *mctpnSubmesh
	dialFace   *mctpnSubmesh
	glass      *mctpnSubmesh
	screenEmit *mctpnSubmesh
	ledGreen   *mctpnSubmesh
	ledAmber   *mctpnSubmesh
	ledRed     *mctpnSubmesh
	copperWire *mctpnSubmesh
}

func mctpnNewMaterials() *mctpnMaterials {
	return &mctpnMaterials{
		enclosure:  &mctpnSubmesh{},
		trim:       &mctpnSubmesh{},
		chrome:     &mctpnSubmesh{},
		rubber:     &mctpnSubmesh{},
		hazard:     &mctpnSubmesh{},
		estopRed:   &mctpnSubmesh{},
		dialFace:   &mctpnSubmesh{},
		glass:      &mctpnSubmesh{},
		screenEmit: &mctpnSubmesh{},
		ledGreen:   &mctpnSubmesh{},
		ledAmber:   &mctpnSubmesh{},
		ledRed:     &mctpnSubmesh{},
		copperWire: &mctpnSubmesh{},
	}
}

func (m *mctpnMaterials) allSubmeshes() []*mctpnSubmesh {
	return []*mctpnSubmesh{
		m.enclosure,
		m.trim,
		m.chrome,
		m.rubber,
		m.hazard,
		m.estopRed,
		m.dialFace,
		m.glass,
		m.screenEmit,
		m.ledGreen,
		m.ledAmber,
		m.ledRed,
		m.copperWire,
	}
}

func (m *mctpnMaterials) appendRotatedY(other *mctpnMaterials, pivotX, pivotZ, angleRad float64) {
	dst := m.allSubmeshes()
	src := other.allSubmeshes()
	for i := range dst {
		if len(src[i].positions) == 0 {
			continue
		}
		if math.Abs(angleRad) > 1e-8 {
			src[i].rotateYAround(pivotX, pivotZ, angleRad)
		}
		dst[i].appendSubmesh(src[i])
	}
}

type mctpnPalette struct {
	enclosureColor math3d.Vec4
	enclosureRough float32
	enclosureMetal float32
	trimColor      math3d.Vec4
	trimRough      float32
	trimMetal      float32
	screenBase     math3d.Vec4
	screenEmit     math3d.Vec3
}

func mctpnResolvePalette(style, material string, rng *mctpnRNG) mctpnPalette {
	// Subtle deterministic per-seed hue/value shift.
	tint := float32((rng.nextFloat() - 0.5) * 0.04)

	var p mctpnPalette
	switch material {
	case "enamel":
		p.enclosureColor = mctpnClampColor(0.32+tint, 0.44+tint*0.6, 0.37+tint*0.5)
		p.enclosureRough = 0.34
		p.enclosureMetal = 0.18
		p.trimColor = math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.17, W: 1.0}
		p.trimRough = 0.48
		p.trimMetal = 0.55
	case "titanium":
		p.enclosureColor = mctpnClampColor(0.56+tint, 0.59+tint, 0.63+tint)
		p.enclosureRough = 0.28
		p.enclosureMetal = 0.86
		p.trimColor = math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.20, W: 1.0}
		p.trimRough = 0.36
		p.trimMetal = 0.72
	case "weathered":
		p.enclosureColor = mctpnClampColor(0.36+tint, 0.33+tint*0.7, 0.28+tint*0.5)
		p.enclosureRough = 0.74
		p.enclosureMetal = 0.44
		p.trimColor = math3d.Vec4{X: 0.18, Y: 0.15, Z: 0.13, W: 1.0}
		p.trimRough = 0.78
		p.trimMetal = 0.48
	case "hazard":
		p.enclosureColor = mctpnClampColor(0.84+tint*0.5, 0.62+tint*0.5, 0.10)
		p.enclosureRough = 0.42
		p.enclosureMetal = 0.24
		p.trimColor = math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.14, W: 1.0}
		p.trimRough = 0.52
		p.trimMetal = 0.58
	default: // "steel"
		switch style {
		case "scifi":
			p.enclosureColor = mctpnClampColor(0.34+tint, 0.38+tint, 0.44+tint)
			p.enclosureRough = 0.32
			p.enclosureMetal = 0.76
		case "nuclear":
			p.enclosureColor = mctpnClampColor(0.40+tint, 0.44+tint, 0.42+tint)
			p.enclosureRough = 0.46
			p.enclosureMetal = 0.56
		default:
			p.enclosureColor = mctpnClampColor(0.45+tint, 0.48+tint, 0.50+tint)
			p.enclosureRough = 0.44
			p.enclosureMetal = 0.64
		}
		p.trimColor = math3d.Vec4{X: 0.15, Y: 0.17, Z: 0.19, W: 1.0}
		p.trimRough = 0.46
		p.trimMetal = 0.65
	}

	switch style {
	case "scifi":
		p.screenBase = math3d.Vec4{X: 0.08, Y: 0.34, Z: 0.48, W: 1.0}
		p.screenEmit = math3d.Vec3{X: 0.22, Y: 1.45, Z: 2.10}
	case "nuclear":
		p.screenBase = math3d.Vec4{X: 0.08, Y: 0.30, Z: 0.14, W: 1.0}
		p.screenEmit = math3d.Vec3{X: 0.24, Y: 1.35, Z: 0.40}
	default: // industrial
		p.screenBase = math3d.Vec4{X: 0.10, Y: 0.28, Z: 0.32, W: 1.0}
		p.screenEmit = math3d.Vec3{X: 0.25, Y: 1.10, Z: 1.25}
	}

	return p
}

func mctpnClampColor(r, g, b float32) math3d.Vec4 {
	clamp := func(v float32) float32 {
		if v < 0.04 {
			return 0.04
		}
		if v > 0.96 {
			return 0.96
		}
		return v
	}
	return math3d.Vec4{X: clamp(r), Y: clamp(g), Z: clamp(b), W: 1.0}
}

func mctpnBuild(opts mctpnOptions) (*scenemodel.Built, mctpnReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if !mctpnValidStyle(style) {
		return nil, mctpnReport{}, fmt.Errorf("gen mesh controlpanel: unknown style %q", opts.Style)
	}
	material := strings.ToLower(strings.TrimSpace(opts.Material))
	if material == "" {
		material = mctpnDefaultMaterial
	}
	if !mctpnValidMaterial(material) {
		return nil, mctpnReport{}, fmt.Errorf("gen mesh controlpanel: unknown material %q", opts.Material)
	}
	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < 0 {
		return nil, mctpnReport{}, errors.New("gen mesh controlpanel: width must be finite and >= 0")
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < 0 {
		return nil, mctpnReport{}, errors.New("gen mesh controlpanel: depth must be finite and >= 0")
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < 0 {
		return nil, mctpnReport{}, errors.New("gen mesh controlpanel: height must be finite and >= 0")
	}
	if math.IsNaN(opts.Open) || math.IsInf(opts.Open, 0) || opts.Open < 0 || opts.Open > mctpnMaxOpen {
		return nil, mctpnReport{}, fmt.Errorf("gen mesh controlpanel: open must be in [0, %.0f]", mctpnMaxOpen)
	}

	rng := mctpnNewRNG(opts.Seed)
	pal := mctpnResolvePalette(style, material, rng)
	mats := mctpnNewMaterials()

	switch style {
	case "industrial":
		mctpnBuildIndustrial(mats, opts, rng)
	case "scifi":
		mctpnBuildSciFi(mats, opts, rng)
	case "nuclear":
		mctpnBuildNuclear(mats, opts, rng)
	}

	allSubs := mats.allSubmeshes()

	// Scale to requested target dimensions if specified.
	rawMin, rawMax := mctpnComputeBounds(allSubs)
	rawW := rawMax[0] - rawMin[0]
	rawH := rawMax[1] - rawMin[1]
	rawD := rawMax[2] - rawMin[2]

	sx, sy, sz := 1.0, 1.0, 1.0
	if opts.Width > 0 && rawW > 1e-6 {
		sx = opts.Width / rawW
	}
	if opts.Height > 0 && rawH > 1e-6 {
		sy = opts.Height / rawH
	}
	if opts.Depth > 0 && rawD > 1e-6 {
		sz = opts.Depth / rawD
	}
	if sx != 1.0 || sy != 1.0 || sz != 1.0 {
		for _, sub := range allSubs {
			sub.scaleNonUniform(sx, sy, sz)
		}
	}

	// Ground cleanly onto Y = 0 and align backplane near Z = 0.
	curMin, _ := mctpnComputeBounds(allSubs)
	if !math.IsInf(curMin[1], 0) && curMin[1] != 0 {
		shiftY := float32(-curMin[1])
		for _, sub := range allSubs {
			for i := range sub.positions {
				sub.positions[i].Y += shiftY
			}
		}
	}

	// Configure emissive values based on -lit.
	var screenEmit, greenEmit, amberEmit, redEmit math3d.Vec3
	screenColor := math3d.Vec4{X: 0.06, Y: 0.08, Z: 0.09, W: 1.0}
	greenColor := math3d.Vec4{X: 0.08, Y: 0.24, Z: 0.10, W: 1.0}
	amberColor := math3d.Vec4{X: 0.30, Y: 0.20, Z: 0.04, W: 1.0}
	redColor := math3d.Vec4{X: 0.30, Y: 0.06, Z: 0.06, W: 1.0}
	if opts.Lit {
		screenColor = pal.screenBase
		screenEmit = pal.screenEmit
		greenColor = math3d.Vec4{X: 0.14, Y: 0.85, Z: 0.28, W: 1.0}
		greenEmit = math3d.Vec3{X: 0.20, Y: 1.85, Z: 0.45}
		amberColor = math3d.Vec4{X: 0.94, Y: 0.64, Z: 0.08, W: 1.0}
		amberEmit = math3d.Vec3{X: 1.90, Y: 1.20, Z: 0.12}
		redColor = math3d.Vec4{X: 0.92, Y: 0.14, Z: 0.12, W: 1.0}
		redEmit = math3d.Vec3{X: 2.10, Y: 0.22, Z: 0.16}
	}

	type mctpnMatEntry struct {
		sub *mctpnSubmesh
		mat scenemodel.Material
	}
	entries := []mctpnMatEntry{
		{
			sub: mats.enclosure,
			mat: scenemodel.Material{
				Name:      "controlpanel_enclosure",
				BaseColor: pal.enclosureColor,
				Roughness: pal.enclosureRough,
				Metallic:  pal.enclosureMetal,
			},
		},
		{
			sub: mats.trim,
			mat: scenemodel.Material{
				Name:      "controlpanel_trim",
				BaseColor: pal.trimColor,
				Roughness: pal.trimRough,
				Metallic:  pal.trimMetal,
			},
		},
		{
			sub: mats.chrome,
			mat: scenemodel.Material{
				Name:      "controlpanel_chrome",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.82, W: 1.0},
				Roughness: 0.22,
				Metallic:  0.94,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "controlpanel_rubber",
				BaseColor: math3d.Vec4{X: 0.11, Y: 0.12, Z: 0.13, W: 1.0},
				Roughness: 0.86,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.hazard,
			mat: scenemodel.Material{
				Name:      "controlpanel_hazard",
				BaseColor: math3d.Vec4{X: 0.92, Y: 0.74, Z: 0.08, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.estopRed,
			mat: scenemodel.Material{
				Name:      "controlpanel_estop_red",
				BaseColor: math3d.Vec4{X: 0.82, Y: 0.10, Z: 0.09, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.06,
			},
		},
		{
			sub: mats.dialFace,
			mat: scenemodel.Material{
				Name:      "controlpanel_dial_face",
				BaseColor: math3d.Vec4{X: 0.90, Y: 0.88, Z: 0.82, W: 1.0},
				Roughness: 0.56,
				Metallic:  0.0,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:      "controlpanel_glass",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.80, Z: 0.84, W: 0.35},
				Roughness: 0.08,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.screenEmit,
			mat: scenemodel.Material{
				Name:      "controlpanel_screen_emit",
				BaseColor: screenColor,
				Emissive:  screenEmit,
				Roughness: 0.16,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.ledGreen,
			mat: scenemodel.Material{
				Name:      "controlpanel_led_green",
				BaseColor: greenColor,
				Emissive:  greenEmit,
				Roughness: 0.20,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.ledAmber,
			mat: scenemodel.Material{
				Name:      "controlpanel_led_amber",
				BaseColor: amberColor,
				Emissive:  amberEmit,
				Roughness: 0.20,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.ledRed,
			mat: scenemodel.Material{
				Name:      "controlpanel_led_red",
				BaseColor: redColor,
				Emissive:  redEmit,
				Roughness: 0.20,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.copperWire,
			mat: scenemodel.Material{
				Name:      "controlpanel_copper_wire",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.45, Z: 0.24, W: 1.0},
				Roughness: 0.32,
				Metallic:  0.88,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(entries))
	matNames := make([]string, 0, len(entries))
	hasEmissive := false
	for _, e := range entries {
		if len(e.sub.positions) == 0 || len(e.sub.indices) == 0 {
			continue
		}
		if e.mat.Emissive.X > 0 || e.mat.Emissive.Y > 0 || e.mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: e.sub.positions,
				Normals:   e.sub.normals,
				UVs:       e.sub.uvs,
				Indices:   e.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   e.mat,
		})
		matNames = append(matNames, e.mat.Name)
	}

	root := scene3d.NewNode("main")
	nodeName := "controlpanel_" + style
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mctpnReport{}, fmt.Errorf("gen mesh controlpanel: build scene graph: %w", err)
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
	for _, p := range parts {
		totalVerts += len(p.Mesh.Positions)
		totalTris += len(p.Mesh.Indices) / 3
	}
	bMin, bMax := mctpnComputeBounds(allSubs)
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}
	bMin = mctpnCleanVec3(bMin)
	bMax = mctpnCleanVec3(bMax)

	rep := mctpnReport{
		Style:       style,
		Material:    material,
		Width:       mctpnRound4(bMax[0] - bMin[0]),
		Depth:       mctpnRound4(bMax[2] - bMin[2]),
		Height:      mctpnRound4(bMax[1] - bMin[1]),
		Open:        opts.Open,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   bMin,
		BoundsMax:   bMax,
	}
	return built, rep, nil
}

func mctpnWriteGLB(outPath string, opts mctpnOptions) (mctpnReport, error) {
	built, rep, err := mctpnBuild(opts)
	if err != nil {
		return mctpnReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mctpnReport{}, fmt.Errorf("gen mesh controlpanel: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mctpnReport{}, fmt.Errorf("gen mesh controlpanel: mkdir: %w", err)
	}
	if err := mctpnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mctpnReport{}, fmt.Errorf("gen mesh controlpanel: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mctpnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshcontrolpanel-*.tmp")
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

// --- Shared hardware & sub-assembly builders ---

// mctpnAddMountingFlanges places four corner wall-mounting flange ears with hex lag bolts.
func mctpnAddMountingFlanges(mats *mctpnMaterials, bodyW, bodyH, baseY, flangeW, flangeH, flangeT float64) {
	xOff := bodyW*0.5 + flangeW*0.42
	yPositions := []float64{baseY + 0.055, baseY + bodyH - 0.055}
	for _, y := range yPositions {
		for _, sx := range []float64{-1.0, 1.0} {
			fx := sx * xOff
			mats.enclosure.addBox([3]float64{fx, y, flangeT * 0.5}, [3]float64{flangeW, flangeH, flangeT})
			// Washer and hex mounting bolt.
			boltX := sx * (bodyW*0.5 + flangeW*0.52)
			mats.chrome.addCylinder(
				[3]float64{boltX, y, flangeT},
				[3]float64{boltX, y, flangeT + 0.004},
				0.011, 0.011, 12, true, true,
			)
			mats.chrome.addCylinder(
				[3]float64{boltX, y, flangeT + 0.004},
				[3]float64{boltX, y, flangeT + 0.013},
				0.008, 0.008, 6, true, true,
			)
		}
	}
}

// mctpnAddConduitGland adds a threaded cable gland with locknut, rubber strain relief boot, and flexible conduit stub.
func mctpnAddConduitGland(mats *mctpnMaterials, x, y, z, dirY, radius, stubLen float64) {
	// Mounting collar & hex locknut.
	mats.chrome.addCylinder(
		[3]float64{x, y, z},
		[3]float64{x, y + dirY*0.012, z},
		radius*1.42, radius*1.42, 6, true, true,
	)
	// Compression dome nut.
	mats.chrome.addCylinder(
		[3]float64{x, y + dirY*0.012, z},
		[3]float64{x, y + dirY*0.028, z},
		radius*1.28, radius*1.12, 12, true, true,
	)
	// Rubber strain-relief boot.
	mats.rubber.addCylinder(
		[3]float64{x, y + dirY*0.028, z},
		[3]float64{x, y + dirY*0.050, z},
		radius*1.04, radius*0.86, 12, true, true,
	)
	// Ribbed conduit cable stub.
	if stubLen > 0.01 {
		mats.rubber.addCylinder(
			[3]float64{x, y + dirY*0.050, z},
			[3]float64{x, y + dirY*(0.050+stubLen), z},
			radius*0.78, radius*0.78, 12, true, true,
		)
		ribs := int(math.Max(2, math.Round(stubLen/0.016)))
		for i := 0; i < ribs; i++ {
			ry := y + dirY*(0.056+float64(i)*0.015)
			mats.trim.addCylinder(
				[3]float64{x, ry, z},
				[3]float64{x, ry + dirY*0.005, z},
				radius*0.86, radius*0.86, 12, true, true,
			)
		}
	}
}

// mctpnAddEStop adds a red mushroom-head emergency stop button with yellow hazard legend collar and optional guard ring.
func mctpnAddEStop(mats *mctpnMaterials, x, y, z, radius float64, shrouded bool) {
	// Square/circular yellow hazard legend plate.
	mats.hazard.addBox([3]float64{x, y, z + 0.004}, [3]float64{radius * 2.55, radius * 2.55, 0.008})
	// Black bezel ring.
	mats.trim.addCylinder(
		[3]float64{x, y, z + 0.008},
		[3]float64{x, y, z + 0.018},
		radius*1.06, radius*1.02, 18, true, true,
	)
	// Chrome actuator stem.
	mats.chrome.addCylinder(
		[3]float64{x, y, z + 0.018},
		[3]float64{x, y, z + 0.032},
		radius*0.48, radius*0.48, 14, true, true,
	)
	// Mushroom red cap (cylindrical skirt + domed crown).
	mats.estopRed.addCylinder(
		[3]float64{x, y, z + 0.028},
		[3]float64{x, y, z + 0.044},
		radius*0.96, radius*1.04, 20, true, true,
	)
	mats.estopRed.addDome([3]float64{x, y, z + 0.044}, [3]float64{0, 0, 1}, radius*1.04, radius*0.36, 20, 6)

	if shrouded {
		// Protective yellow half-shroud brackets on left and right sides.
		for _, sx := range []float64{-1.0, 1.0} {
			mats.hazard.addBox(
				[3]float64{x + sx*radius*1.20, y, z + 0.024},
				[3]float64{0.007, radius * 1.9, 0.034},
			)
		}
	}
}

// mctpnAddRotarySwitch adds a panel-mounted rotary selector switch with bezel, knurled base, and pointer fin.
func mctpnAddRotarySwitch(mats *mctpnMaterials, x, y, z, radius, angleRad float64) {
	// Legend plate.
	mats.trim.addBox([3]float64{x, y, z + 0.003}, [3]float64{radius * 2.35, radius * 2.65, 0.006})
	// Chrome threaded collar.
	mats.chrome.addCylinder(
		[3]float64{x, y, z + 0.006},
		[3]float64{x, y, z + 0.014},
		radius*0.92, radius*0.86, 16, true, true,
	)
	// Rubberized rotary drum.
	mats.rubber.addCylinder(
		[3]float64{x, y, z + 0.014},
		[3]float64{x, y, z + 0.027},
		radius*0.82, radius*0.76, 16, true, true,
	)
	// Selector pointer fin rotated around Z.
	fin := &mctpnSubmesh{}
	fin.addBox([3]float64{0, 0, 0.008}, [3]float64{radius * 0.34, radius * 1.65, 0.016})
	// Small white/chrome indicator stripe on pointer tip.
	tip := &mctpnSubmesh{}
	tip.addBox([3]float64{0, radius * 0.56, 0.0165}, [3]float64{radius * 0.16, radius * 0.42, 0.003})

	fin.rotateZAround(0, 0, angleRad)
	fin.translate(x, y, z+0.025)
	mats.trim.appendSubmesh(fin)

	tip.rotateZAround(0, 0, angleRad)
	tip.translate(x, y, z+0.025)
	mats.dialFace.appendSubmesh(tip)
}

// mctpnAddAnalogDial adds a circular analog volt/amp meter with bezel, scale ticks, pointer needle, and glass lens.
func mctpnAddAnalogDial(mats *mctpnMaterials, x, y, z, radius, needleDeg float64) {
	// Outer dark housing collar.
	mats.trim.addCylinder(
		[3]float64{x, y, z},
		[3]float64{x, y, z + 0.014},
		radius*1.08, radius*1.06, 24, true, true,
	)
	// Beveled chrome bezel ring (outer rim).
	mats.chrome.addCylinder(
		[3]float64{x, y, z + 0.014},
		[3]float64{x, y, z + 0.020},
		radius*1.05, radius*0.98, 24, true, true,
	)
	// Cream/white dial faceplate slightly recessed inside bezel.
	mats.dialFace.addCylinder(
		[3]float64{x, y, z + 0.012},
		[3]float64{x, y, z + 0.015},
		radius*0.90, radius*0.90, 24, true, true,
	)
	// Scale tick marks along upper arc (-65 deg to +65 deg).
	for i := 0; i <= 8; i++ {
		deg := -65.0 + float64(i)*(130.0/8.0)
		rad := deg * math.Pi / 180.0
		tickLen := radius * 0.14
		if i%2 == 0 {
			tickLen = radius * 0.20
		}
		tick := &mctpnSubmesh{}
		tick.addBox([3]float64{0, radius * 0.68, 0}, [3]float64{radius * 0.04, tickLen, 0.002})
		tick.rotateZAround(0, 0, -rad)
		tick.translate(x, y-radius*0.10, z+0.016)
		if i >= 7 {
			mats.estopRed.appendSubmesh(tick)
		} else {
			mats.trim.appendSubmesh(tick)
		}
	}
	// Pivot pin + angled needle.
	pivotY := y - radius*0.24
	mats.chrome.addCylinder(
		[3]float64{x, pivotY, z + 0.015},
		[3]float64{x, pivotY, z + 0.020},
		radius*0.10, radius*0.09, 12, true, true,
	)
	needle := &mctpnSubmesh{}
	needleLen := radius * 0.88
	needle.addBox([3]float64{0, needleLen * 0.44, 0}, [3]float64{radius * 0.045, needleLen, 0.0025})
	needle.rotateZAround(0, 0, -needleDeg*math.Pi/180.0)
	needle.translate(x, pivotY, z+0.0175)
	mats.estopRed.appendSubmesh(needle)

	// Protective glass lens disc.
	mats.glass.addCylinder(
		[3]float64{x, y, z + 0.020},
		[3]float64{x, y, z + 0.022},
		radius*0.92, radius*0.92, 24, true, true,
	)
}

// mctpnAddPilotLamp adds a domed status indicator lamp with chrome bezel.
func mctpnAddPilotLamp(mats *mctpnMaterials, lampSub *mctpnSubmesh, x, y, z, radius float64) {
	mats.chrome.addCylinder(
		[3]float64{x, y, z},
		[3]float64{x, y, z + 0.010},
		radius*1.22, radius*1.12, 14, true, true,
	)
	lampSub.addDome([3]float64{x, y, z + 0.010}, [3]float64{0, 0, 1}, radius*0.92, radius*0.78, 14, 5)
}

// mctpnAddHingeBarrel adds a vertical pin hinge along a door seam.
func mctpnAddHingeBarrel(mats *mctpnMaterials, x, y, z, height, radius float64) {
	mats.trim.addCylinder(
		[3]float64{x, y - height*0.5, z},
		[3]float64{x, y + height*0.5, z},
		radius, radius, 12, true, true,
	)
	mats.chrome.addCylinder(
		[3]float64{x, y - height*0.56, z},
		[3]float64{x, y + height*0.56, z},
		radius*0.55, radius*0.55, 10, true, true,
	)
}

// mctpnAddInternalDINBay populates the recessed interior of a control cabinet with DIN rails,
// modular circuit breakers, copper busbars, and vertical wire ducts (visible when -open-angle > 0).
func mctpnAddInternalDINBay(mats *mctpnMaterials, centerX, baseY, backZ, bayW, bayH float64, rng *mctpnRNG) {
	// Galvanized mounting sub-panel plate.
	mats.chrome.addBox([3]float64{centerX, baseY + bayH*0.5, backZ + 0.006}, [3]float64{bayW * 0.90, bayH * 0.88, 0.010})

	// Two horizontal DIN rails.
	railYs := []float64{baseY + bayH*0.66, baseY + bayH*0.34}
	for rowIdx, ry := range railYs {
		mats.trim.addBox([3]float64{centerX, ry, backZ + 0.016}, [3]float64{bayW * 0.82, 0.032, 0.010})

		// Populate modular circuit breakers along the rail.
		usableW := bayW * 0.74
		moduleW := 0.036
		count := int(math.Max(3, math.Floor(usableW/(moduleW+0.005))))
		startX := centerX - float64(count-1)*(moduleW+0.005)*0.5
		for i := 0; i < count; i++ {
			bx := startX + float64(i)*(moduleW+0.005)
			mats.trim.addBox([3]float64{bx, ry, backZ + 0.040}, [3]float64{moduleW, 0.082, 0.044})
			// Breaker toggle switch (either tripped or closed based on seed).
			tripped := rng.nextFloat() < 0.25
			toggleY := ry + 0.008
			if tripped {
				toggleY = ry - 0.008
			}
			if rowIdx == 0 && i == 0 {
				mats.estopRed.addBox([3]float64{bx, toggleY, backZ + 0.068}, [3]float64{moduleW * 0.62, 0.014, 0.016})
			} else {
				mats.hazard.addBox([3]float64{bx, toggleY, backZ + 0.068}, [3]float64{moduleW * 0.56, 0.012, 0.014})
			}
			// Copper terminal screws top and bottom.
			mats.copperWire.addCylinder(
				[3]float64{bx, ry + 0.032, backZ + 0.056},
				[3]float64{bx, ry + 0.032, backZ + 0.064},
				0.004, 0.004, 8, true, true,
			)
			mats.copperWire.addCylinder(
				[3]float64{bx, ry - 0.032, backZ + 0.056},
				[3]float64{bx, ry - 0.032, backZ + 0.064},
				0.004, 0.004, 8, true, true,
			)
		}
	}

	// Copper ground busbar along the lower interior edge.
	busY := baseY + bayH*0.13
	mats.copperWire.addBox([3]float64{centerX, busY, backZ + 0.022}, [3]float64{bayW * 0.72, 0.018, 0.012})
	// Vertical wire raceway ducts on left and right interior walls.
	for _, sx := range []float64{-1.0, 1.0} {
		wx := centerX + sx*bayW*0.41
		mats.rubber.addBox([3]float64{wx, baseY + bayH*0.5, backZ + 0.026}, [3]float64{0.024, bayH * 0.78, 0.028})
	}
	// Bundled red & copper jumper harnesses between upper and lower rails.
	for _, sx := range []float64{-0.22, 0.0, 0.22} {
		jx := centerX + sx*bayW
		mats.estopRed.addCylinder(
			[3]float64{jx, railYs[1] + 0.04, backZ + 0.032},
			[3]float64{jx, railYs[0] - 0.04, backZ + 0.032},
			0.005, 0.005, 8, true, true,
		)
	}
}

// --- Style 1: Factory Heavy-Duty Switchgear & E-Stop Box ---

func mctpnBuildIndustrial(mats *mctpnMaterials, opts mctpnOptions, rng *mctpnRNG) {
	bodyW := 0.56
	bodyH := 0.74
	bodyD := 0.21
	wallT := 0.018
	baseY := 0.09 // clearance for bottom conduit glands

	// Hollow cabinet carcass (back wall + top/bottom/left/right walls) so opening the door reveals the bay.
	mats.enclosure.addBox([3]float64{0, baseY + bodyH*0.5, wallT * 0.5}, [3]float64{bodyW, bodyH, wallT})
	mats.enclosure.addBox([3]float64{0, baseY + bodyH - wallT*0.5, bodyD * 0.5}, [3]float64{bodyW, wallT, bodyD})
	mats.enclosure.addBox([3]float64{0, baseY + wallT*0.5, bodyD * 0.5}, [3]float64{bodyW, wallT, bodyD})
	mats.enclosure.addBox([3]float64{-bodyW*0.5 + wallT*0.5, baseY + bodyH*0.5, bodyD * 0.5}, [3]float64{wallT, bodyH, bodyD})
	mats.enclosure.addBox([3]float64{bodyW*0.5 - wallT*0.5, baseY + bodyH*0.5, bodyD * 0.5}, [3]float64{wallT, bodyH, bodyD})

	// Sloped NEMA rain-drip hood overhanging the top front edge.
	mats.enclosure.addBox([3]float64{0, baseY + bodyH + 0.010, bodyD*0.5 + 0.014}, [3]float64{bodyW + 0.024, 0.020, bodyD + 0.036})

	// Rubber gasket lip around front perimeter.
	gasketZ := bodyD + 0.004
	mats.rubber.addBox([3]float64{0, baseY + bodyH - 0.012, gasketZ}, [3]float64{bodyW - 0.012, 0.014, 0.008})
	mats.rubber.addBox([3]float64{0, baseY + 0.012, gasketZ}, [3]float64{bodyW - 0.012, 0.014, 0.008})
	mats.rubber.addBox([3]float64{-bodyW*0.5 + 0.012, baseY + bodyH*0.5, gasketZ}, [3]float64{0.014, bodyH - 0.024, 0.008})
	mats.rubber.addBox([3]float64{bodyW*0.5 - 0.012, baseY + bodyH*0.5, gasketZ}, [3]float64{0.014, bodyH - 0.024, 0.008})

	// Four corner wall-mounting flanges with lag bolts.
	mctpnAddMountingFlanges(mats, bodyW, bodyH, baseY, 0.044, 0.056, 0.010)

	// Side ventilation louvers on left and right flanks.
	for _, sx := range []float64{-1.0, 1.0} {
		for i := 0; i < 5; i++ {
			ly := baseY + 0.14 + float64(i)*0.028
			mats.trim.addBox([3]float64{sx * (bodyW*0.5 + 0.004), ly, bodyD * 0.52}, [3]float64{0.008, 0.010, bodyD * 0.48})
		}
	}

	// Side rotary main disconnect handle on right flank.
	discX := bodyW*0.5 + 0.016
	discY := baseY + bodyH*0.64
	discZ := bodyD * 0.58
	mats.hazard.addBox([3]float64{bodyW*0.5 + 0.005, discY, discZ}, [3]float64{0.010, 0.072, 0.072})
	mats.trim.addCylinder([3]float64{bodyW * 0.5, discY, discZ}, [3]float64{discX + 0.012, discY, discZ}, 0.016, 0.016, 12, true, true)
	mats.estopRed.addBox([3]float64{discX + 0.014, discY - 0.032, discZ}, [3]float64{0.016, 0.088, 0.022})

	// Internal DIN rail bay with breakers & wiring (exposed when door opens).
	mctpnAddInternalDINBay(mats, 0, baseY+wallT, wallT, bodyW-2*wallT, bodyH-2*wallT, rng)

	// Bottom conduit cable glands (3 power/signal entries) and 1 top conduit stub.
	for _, gx := range []float64{-0.16, 0.0, 0.16} {
		mctpnAddConduitGland(mats, gx, baseY, bodyD*0.48, -1.0, 0.018, 0.042)
	}
	mctpnAddConduitGland(mats, 0.14, baseY+bodyH+0.020, bodyD*0.42, 1.0, 0.015, 0.026)

	// Left-edge barrel hinges (pivot at -bodyW*0.5, bodyD+0.010).
	hingeX := -bodyW*0.5 - 0.006
	hingeZ := bodyD + 0.010
	mctpnAddHingeBarrel(mats, hingeX, baseY+bodyH*0.24, hingeZ, 0.068, 0.010)
	mctpnAddHingeBarrel(mats, hingeX, baseY+bodyH*0.76, hingeZ, 0.068, 0.010)

	// --- Hinged front service cover door ---
	door := mctpnNewMaterials()
	doorT := 0.022
	doorZ := bodyD + 0.008 + doorT*0.5
	faceZ := bodyD + 0.008 + doorT

	// Main steel door panel with raised stamped perimeter border.
	door.enclosure.addBox([3]float64{0, baseY + bodyH*0.5, doorZ}, [3]float64{bodyW + 0.008, bodyH + 0.006, doorT})
	door.trim.addBox([3]float64{0, baseY + bodyH*0.5, faceZ + 0.002}, [3]float64{bodyW - 0.056, bodyH - 0.064, 0.004})
	door.enclosure.addBox([3]float64{0, baseY + bodyH*0.5, faceZ + 0.004}, [3]float64{bodyW - 0.072, bodyH - 0.080, 0.004})
	panelZ := faceZ + 0.006

	// Quarter-turn cam latches and heavy D-handle on right edge of door.
	for _, ly := range []float64{baseY + bodyH*0.25, baseY + bodyH*0.75} {
		door.chrome.addCylinder(
			[3]float64{bodyW*0.5 - 0.024, ly, panelZ},
			[3]float64{bodyW*0.5 - 0.024, ly, panelZ + 0.012},
			0.013, 0.012, 12, true, true,
		)
		door.trim.addBox([3]float64{bodyW*0.5 - 0.024, ly, panelZ + 0.013}, [3]float64{0.014, 0.004, 0.003})
	}
	// Vertical pull handle on right side.
	hx := bodyW*0.5 - 0.026
	hy := baseY + bodyH*0.50
	door.chrome.addCylinder([3]float64{hx, hy - 0.048, panelZ}, [3]float64{hx, hy - 0.048, panelZ + 0.028}, 0.006, 0.006, 10, true, true)
	door.chrome.addCylinder([3]float64{hx, hy + 0.048, panelZ}, [3]float64{hx, hy + 0.048, panelZ + 0.028}, 0.006, 0.006, 10, true, true)
	door.rubber.addCylinder([3]float64{hx, hy - 0.052, panelZ + 0.028}, [3]float64{hx, hy + 0.052, panelZ + 0.028}, 0.008, 0.008, 12, true, true)

	// Top row: 3 pilot indicator lamps (green, amber, red).
	lampY := baseY + bodyH - 0.082
	mctpnAddPilotLamp(door, door.ledGreen, -0.14, lampY, panelZ, 0.016)
	mctpnAddPilotLamp(door, door.ledAmber, -0.05, lampY, panelZ, 0.016)
	mctpnAddPilotLamp(door, door.ledRed, 0.04, lampY, panelZ, 0.016)
	// Industrial nameplate plaque next to lamps.
	door.hazard.addBox([3]float64{0.15, lampY, panelZ + 0.003}, [3]float64{0.11, 0.036, 0.006})

	// Upper-mid bay: HMI glowing display screen (left) + twin analog volt/amp gauges (right).
	scrX, scrY := -0.09, baseY+bodyH*0.64
	scrW, scrH := 0.23, 0.15
	door.trim.addBox([3]float64{scrX, scrY, panelZ + 0.007}, [3]float64{scrW + 0.026, scrH + 0.026, 0.014})
	door.screenEmit.addBox([3]float64{scrX, scrY, panelZ + 0.013}, [3]float64{scrW, scrH, 0.004})
	door.glass.addBox([3]float64{scrX, scrY, panelZ + 0.016}, [3]float64{scrW + 0.004, scrH + 0.004, 0.002})

	mctpnAddAnalogDial(door, 0.135, scrY+0.042, panelZ, 0.044, -22+rng.nextFloat()*44)
	mctpnAddAnalogDial(door, 0.135, scrY-0.052, panelZ, 0.044, -15+rng.nextFloat()*50)

	// Lower-mid bay: 3 rotary selector switches on left + shrouded red mushroom E-stop on right.
	rotY := baseY + bodyH*0.34
	for i, rx := range []float64{-0.16, -0.075, 0.01} {
		ang := (-0.65 + float64(i)*0.55 + (rng.nextFloat()-0.5)*0.35)
		mctpnAddRotarySwitch(door, rx, rotY, panelZ, 0.022, ang)
	}
	mctpnAddEStop(door, 0.135, rotY-0.008, panelZ, 0.036, true)

	// Bottom row: tactile Start/Stop pushbuttons + high-voltage hazard bar.
	btnY := baseY + bodyH*0.15
	mctpnAddPilotLamp(door, door.ledGreen, -0.15, btnY, panelZ, 0.014)
	mctpnAddPilotLamp(door, door.ledRed, -0.08, btnY, panelZ, 0.014)
	door.hazard.addBox([3]float64{0.06, btnY, panelZ + 0.003}, [3]float64{0.20, 0.026, 0.006})

	// Swing door open around left hinge axis if -open-angle > 0.
	mats.appendRotatedY(door, hingeX, hingeZ, -opts.Open*math.Pi/180.0)
}

// --- Style 2: Sci-Fi Starship Door-Lock Touch Terminal ---

func mctpnBuildSciFi(mats *mctpnMaterials, opts mctpnOptions, rng *mctpnRNG) {
	bodyW := 0.44
	bodyH := 0.66
	bodyD := 0.13
	baseY := 0.06

	// Armored rear bulkhead mounting plate with beveled side cheeks.
	mats.trim.addBox([3]float64{0, baseY + bodyH*0.5, 0.009}, [3]float64{bodyW + 0.036, bodyH + 0.024, 0.022}) // 2 mm behind the shell's back, so the two do not z-fight
	mctpnAddMountingFlanges(mats, bodyW+0.02, bodyH, baseY, 0.034, 0.048, 0.012)

	// Main upper enclosure shell.
	upperH := bodyH * 0.64
	upperY := baseY + bodyH - upperH*0.5
	mats.enclosure.addBox([3]float64{0, upperY, bodyD * 0.5}, [3]float64{bodyW, upperH, bodyD})

	// Armored vertical side cheek fins with glowing perimeter accent strips.
	for _, sx := range []float64{-1.0, 1.0} {
		mats.enclosure.addBox([3]float64{sx * (bodyW*0.5 + 0.014), baseY + bodyH*0.5, bodyD * 0.56}, [3]float64{0.024, bodyH * 0.90, bodyD * 0.86})
		mats.trim.addBox([3]float64{sx * (bodyW*0.5 + 0.026), baseY + bodyH*0.5, bodyD * 0.48}, [3]float64{0.008, bodyH * 0.72, bodyD * 0.56})
		// Vertical cyan/blue status strip along front bevel edge.
		mats.screenEmit.addBox([3]float64{sx * (bodyW*0.5 + 0.010), baseY + bodyH*0.5, bodyD + 0.003}, [3]float64{0.006, bodyH * 0.78, 0.005})
	}

	// Angled top visor brow overhanging the touchscreen.
	mats.enclosure.addBox([3]float64{0, baseY + bodyH + 0.010, bodyD*0.5 + 0.022}, [3]float64{bodyW + 0.048, 0.024, bodyD + 0.052})
	// Top status beacon bar (green/amber/red).
	mats.ledGreen.addBox([3]float64{-0.09, baseY + bodyH + 0.010, bodyD + 0.049}, [3]float64{0.075, 0.010, 0.006})
	mats.ledAmber.addBox([3]float64{0.0, baseY + bodyH + 0.010, bodyD + 0.049}, [3]float64{0.075, 0.010, 0.006})
	mats.ledRed.addBox([3]float64{0.09, baseY + bodyH + 0.010, bodyD + 0.049}, [3]float64{0.075, 0.010, 0.006})

	// Upper front touchscreen terminal (main holographic capacitive display).
	faceZ := bodyD
	scrY := upperY + 0.045
	scrW, scrH := bodyW*0.76, upperH*0.56
	mats.trim.addBox([3]float64{0, scrY, faceZ + 0.006}, [3]float64{scrW + 0.026, scrH + 0.026, 0.012})
	mats.screenEmit.addBox([3]float64{0, scrY, faceZ + 0.011}, [3]float64{scrW, scrH, 0.004})
	mats.glass.addBox([3]float64{0, scrY, faceZ + 0.014}, [3]float64{scrW + 0.004, scrH + 0.004, 0.002})

	// Side tactile soft-keys flanking the touchscreen.
	for i := 0; i < 4; i++ {
		ky := scrY - scrH*0.36 + float64(i)*(scrH*0.24)
		for _, sx := range []float64{-1.0, 1.0} {
			mats.chrome.addBox([3]float64{sx * (scrW*0.5 + 0.026), ky, faceZ + 0.007}, [3]float64{0.014, 0.020, 0.010})
		}
	}

	// Mid control strip: biometric keycard slot + compact analog pressure dial + rotary override + mushroom E-stop.
	ctrlY := baseY + bodyH - upperH + 0.068
	// Keycard reader slot with green/amber/red status LEDs.
	mats.trim.addBox([3]float64{-0.125, ctrlY, faceZ + 0.008}, [3]float64{0.105, 0.088, 0.016})
	mats.rubber.addBox([3]float64{-0.125, ctrlY - 0.010, faceZ + 0.016}, [3]float64{0.076, 0.010, 0.004})
	mctpnAddPilotLamp(mats, mats.ledGreen, -0.155, ctrlY+0.024, faceZ+0.012, 0.008)
	mctpnAddPilotLamp(mats, mats.ledAmber, -0.125, ctrlY+0.024, faceZ+0.012, 0.008)
	mctpnAddPilotLamp(mats, mats.ledRed, -0.095, ctrlY+0.024, faceZ+0.012, 0.008)

	// Compact analog bulkhead pressure dial.
	mctpnAddAnalogDial(mats, 0.005, ctrlY, faceZ, 0.036, -30+rng.nextFloat()*60)
	// Rotary airlock mode selector.
	mctpnAddRotarySwitch(mats, 0.115, ctrlY+0.024, faceZ, 0.018, (rng.nextFloat()-0.5)*1.4)
	// Emergency bulkhead override E-stop button.
	mctpnAddEStop(mats, 0.115, ctrlY-0.034, faceZ, 0.024, false)

	// Lower service bay (recessed cavity + internal optical relay & copper busbars + hinged armored door).
	lowerH := bodyH * 0.36
	wallT := 0.014
	mats.enclosure.addBox([3]float64{0, baseY + lowerH*0.5, wallT * 0.5}, [3]float64{bodyW, lowerH, wallT})
	mats.enclosure.addBox([3]float64{0, baseY + wallT*0.5, bodyD * 0.5}, [3]float64{bodyW, wallT, bodyD})
	mats.enclosure.addBox([3]float64{-bodyW*0.5 + wallT*0.5, baseY + lowerH*0.5, bodyD * 0.5}, [3]float64{wallT, lowerH, bodyD})
	mats.enclosure.addBox([3]float64{bodyW*0.5 - wallT*0.5, baseY + lowerH*0.5, bodyD * 0.5}, [3]float64{wallT, lowerH, bodyD})

	// Internal optical relay cartridges & copper heat-sink fins.
	mctpnAddInternalDINBay(mats, 0, baseY+wallT, wallT, bodyW-2*wallT, lowerH-wallT, rng)

	// Hinged armored lower service hatch.
	hingeX := -bodyW*0.5 - 0.004
	hingeZ := bodyD + 0.008
	mctpnAddHingeBarrel(mats, hingeX, baseY+lowerH*0.28, hingeZ, 0.044, 0.008)
	mctpnAddHingeBarrel(mats, hingeX, baseY+lowerH*0.72, hingeZ, 0.044, 0.008)

	hatch := mctpnNewMaterials()
	hatchT := 0.018
	hatchZ := bodyD + 0.004 + hatchT*0.5
	hatchFaceZ := bodyD + 0.004 + hatchT
	hatch.enclosure.addBox([3]float64{0, baseY + lowerH*0.5, hatchZ}, [3]float64{bodyW - 0.004, lowerH - 0.008, hatchT})
	// Hazard chevron bar & recessed latch handle on the hatch.
	hatch.hazard.addBox([3]float64{-0.04, baseY + lowerH*0.5, hatchFaceZ + 0.003}, [3]float64{bodyW * 0.56, 0.026, 0.006})
	hatch.trim.addBox([3]float64{bodyW*0.5 - 0.056, baseY + lowerH*0.5, hatchFaceZ + 0.005}, [3]float64{0.052, 0.072, 0.010})
	hatch.chrome.addBox([3]float64{bodyW*0.5 - 0.056, baseY + lowerH*0.5, hatchFaceZ + 0.011}, [3]float64{0.016, 0.048, 0.008})

	mats.appendRotatedY(hatch, hingeX, hingeZ, -opts.Open*math.Pi/180.0)

	// Armored data conduit glands top and bottom.
	for _, gx := range []float64{-0.11, 0.11} {
		mctpnAddConduitGland(mats, gx, baseY, bodyD*0.48, -1.0, 0.014, 0.026)
		mctpnAddConduitGland(mats, gx, baseY+bodyH+0.022, bodyD*0.44, 1.0, 0.013, 0.020)
	}
}

// --- Style 3: Nuclear / Power-Plant Analog Meter & Breaker Panel ---

func mctpnBuildNuclear(mats *mctpnMaterials, opts mctpnOptions, rng *mctpnRNG) {
	bodyW := 0.80
	bodyH := 0.96
	bodyD := 0.26
	wallT := 0.020
	baseY := 0.10

	// Upper fixed instrumentation enclosure (top 54% of height) + lower hinged breaker bay (bottom 46%).
	upperH := bodyH * 0.54
	lowerH := bodyH - upperH
	splitY := baseY + lowerH

	// Upper enclosure solid housing.
	mats.enclosure.addBox([3]float64{0, splitY + upperH*0.5, bodyD * 0.5}, [3]float64{bodyW, upperH, bodyD})

	// Lower enclosure hollow bay for breakers & busbars.
	mats.enclosure.addBox([3]float64{0, baseY + lowerH*0.5, wallT * 0.5}, [3]float64{bodyW, lowerH, wallT})
	mats.enclosure.addBox([3]float64{0, baseY + wallT*0.5, bodyD * 0.5}, [3]float64{bodyW, wallT, bodyD})
	mats.enclosure.addBox([3]float64{-bodyW*0.5 + wallT*0.5, baseY + lowerH*0.5, bodyD * 0.5}, [3]float64{wallT, lowerH, bodyD})
	mats.enclosure.addBox([3]float64{bodyW*0.5 - wallT*0.5, baseY + lowerH*0.5, bodyD * 0.5}, [3]float64{wallT, lowerH, bodyD})

	// Heavy top cornice & perimeter trim frame.
	mats.trim.addBox([3]float64{0, baseY + bodyH + 0.014, bodyD*0.5 + 0.010}, [3]float64{bodyW + 0.028, 0.028, bodyD + 0.028})
	// Heavy wall-mounting flanges (4 corners + mid-height pair).
	mctpnAddMountingFlanges(mats, bodyW, bodyH, baseY, 0.052, 0.068, 0.014)

	// Top alarm strobe beacon mounted on cornice.
	beaconX := -bodyW*0.5 + 0.10
	beaconY := baseY + bodyH + 0.028
	beaconZ := bodyD * 0.55
	mats.trim.addCylinder([3]float64{beaconX, beaconY, beaconZ}, [3]float64{beaconX, beaconY + 0.026, beaconZ}, 0.036, 0.032, 16, true, true)
	mats.ledRed.addCylinder([3]float64{beaconX, beaconY + 0.026, beaconZ}, [3]float64{beaconX, beaconY + 0.072, beaconZ}, 0.029, 0.027, 16, true, true)
	mats.ledRed.addDome([3]float64{beaconX, beaconY + 0.072, beaconZ}, [3]float64{0, 1, 0}, 0.027, 0.018, 16, 5)
	// Protective chrome cage rods around strobe beacon.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		cx := beaconX + math.Cos(ang)*0.034
		cz := beaconZ + math.Sin(ang)*0.034
		mats.chrome.addCylinder([3]float64{cx, beaconY + 0.022, cz}, [3]float64{cx, beaconY + 0.088, cz}, 0.003, 0.003, 8, true, true)
	}

	// Side ventilation louvers on both flanks.
	for _, sx := range []float64{-1.0, 1.0} {
		for i := 0; i < 6; i++ {
			ly := splitY + 0.08 + float64(i)*0.036
			mats.trim.addBox([3]float64{sx * (bodyW*0.5 + 0.005), ly, bodyD * 0.52}, [3]float64{0.010, 0.012, bodyD * 0.55})
		}
	}

	// --- Upper Instrumentation Face ---
	faceZ := bodyD

	// Four large analog volt/amp/megawatt/frequency dial meters across the top row.
	dialY := splitY + upperH - 0.115
	dialXs := []float64{-0.27, -0.09, 0.09, 0.27}
	for _, dx := range dialXs {
		mctpnAddAnalogDial(mats, dx, dialY, faceZ, 0.064, -40+rng.nextFloat()*80)
	}

	// Mid-upper row: recessed CRT oscilloscope screen (left) + illuminated annunciator lamp matrix (right).
	midY := splitY + upperH*0.34
	crtX := -0.17
	crtW, crtH := 0.28, 0.17
	// Glare hood around CRT.
	mats.trim.addBox([3]float64{crtX, midY, faceZ + 0.010}, [3]float64{crtW + 0.030, crtH + 0.030, 0.020})
	mats.trim.addBox([3]float64{crtX, midY + crtH*0.5 + 0.010, faceZ + 0.030}, [3]float64{crtW + 0.030, 0.010, 0.044})
	mats.screenEmit.addBox([3]float64{crtX, midY, faceZ + 0.018}, [3]float64{crtW, crtH, 0.004})
	mats.glass.addBox([3]float64{crtX, midY, faceZ + 0.021}, [3]float64{crtW + 0.004, crtH + 0.004, 0.002})

	// Annunciator matrix (3x3 illuminated status tiles) on upper-right.
	annX := 0.19
	mats.trim.addBox([3]float64{annX, midY, faceZ + 0.008}, [3]float64{0.25, 0.17, 0.016})
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			tx := annX - 0.072 + float64(c)*0.072
			ty := midY + 0.044 - float64(r)*0.044
			tileSub := mats.ledGreen
			if r == 1 {
				tileSub = mats.ledAmber
			} else if r == 2 && (c == 0 || c == 2) {
				tileSub = mats.ledRed
			}
			tileSub.addBox([3]float64{tx, ty, faceZ + 0.018}, [3]float64{0.056, 0.030, 0.008})
		}
	}

	// Internal heavy breaker & copper busbar bay in lower compartment.
	mctpnAddInternalDINBay(mats, 0, baseY+wallT, wallT, bodyW-2*wallT, lowerH-wallT, rng)

	// --- Lower Hinged Breaker & Control Service Door ---
	hingeX := -bodyW*0.5 - 0.008
	hingeZ := bodyD + 0.010
	mctpnAddHingeBarrel(mats, hingeX, baseY+lowerH*0.24, hingeZ, 0.072, 0.011)
	mctpnAddHingeBarrel(mats, hingeX, baseY+lowerH*0.76, hingeZ, 0.072, 0.011)

	door := mctpnNewMaterials()
	doorT := 0.024
	doorZ := bodyD + 0.006 + doorT*0.5
	doorFaceZ := bodyD + 0.006 + doorT
	door.enclosure.addBox([3]float64{0, baseY + lowerH*0.5, doorZ}, [3]float64{bodyW + 0.008, lowerH - 0.008, doorT})
	// Rubber seal trim along upper seam.
	door.rubber.addBox([3]float64{0, splitY - 0.006, bodyD + 0.004}, [3]float64{bodyW - 0.012, 0.012, 0.010})

	// Bank of 4 rotary selector switches on the upper half of the lower door.
	swY := baseY + lowerH*0.70
	for i, sx := range []float64{-0.27, -0.15, -0.03, 0.09} {
		ang := -0.8 + float64(i)*0.48 + (rng.nextFloat()-0.5)*0.30
		mctpnAddRotarySwitch(door, sx, swY, doorFaceZ, 0.026, ang)
	}

	// Prominent shrouded SCRAM / E-stop mushroom button on right side of door.
	mctpnAddEStop(door, 0.25, baseY+lowerH*0.56, doorFaceZ, 0.044, true)

	// Lower row of pilot indicator lamps + guarded toggle switches + hazard warning bar.
	row2Y := baseY + lowerH*0.30
	mctpnAddPilotLamp(door, door.ledGreen, -0.27, row2Y, doorFaceZ, 0.016)
	mctpnAddPilotLamp(door, door.ledGreen, -0.20, row2Y, doorFaceZ, 0.016)
	mctpnAddPilotLamp(door, door.ledAmber, -0.13, row2Y, doorFaceZ, 0.016)
	mctpnAddPilotLamp(door, door.ledRed, -0.06, row2Y, doorFaceZ, 0.016)

	// Heavy chrome pull handle on right edge.
	hx := bodyW*0.5 - 0.032
	hy := baseY + lowerH*0.50
	door.chrome.addCylinder([3]float64{hx, hy - 0.060, doorFaceZ}, [3]float64{hx, hy - 0.060, doorFaceZ + 0.032}, 0.007, 0.007, 10, true, true)
	door.chrome.addCylinder([3]float64{hx, hy + 0.060, doorFaceZ}, [3]float64{hx, hy + 0.060, doorFaceZ + 0.032}, 0.007, 0.007, 10, true, true)
	door.rubber.addCylinder([3]float64{hx, hy - 0.066, doorFaceZ + 0.032}, [3]float64{hx, hy + 0.066, doorFaceZ + 0.032}, 0.010, 0.010, 12, true, true)

	// Hazard warning plate across bottom of door.
	door.hazard.addBox([3]float64{0.10, row2Y - 0.02, doorFaceZ + 0.004}, [3]float64{0.20, 0.044, 0.008})

	mats.appendRotatedY(door, hingeX, hingeZ, -opts.Open*math.Pi/180.0)

	// Heavy dual-row conduit cable glands at bottom + top power conduits.
	for _, gx := range []float64{-0.28, -0.14, 0.0, 0.14, 0.28} {
		mctpnAddConduitGland(mats, gx, baseY, bodyD*0.50, -1.0, 0.022, 0.048)
	}
	for _, gx := range []float64{0.14, 0.28} {
		mctpnAddConduitGland(mats, gx, baseY+bodyH+0.028, bodyD*0.48, 1.0, 0.020, 0.032)
	}
}

// --- Deterministic PRNG ---

type mctpnRNG struct {
	state uint64
}

func mctpnNewRNG(seed int64) *mctpnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x243f6a8885a308d3
	}
	return &mctpnRNG{state: s}
}

func (r *mctpnRNG) nextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mctpnRNG) nextFloat() float64 {
	return float64(r.nextUint64()>>11) / float64(1<<53)
}

// --- Submesh geometry primitives ---

type mctpnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mctpnSubmesh) addVertex(p, n math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, p)
	s.normals = append(s.normals, mctpnNormalize3(n))
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *mctpnSubmesh) addTri(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *mctpnSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func (s *mctpnSubmesh) appendSubmesh(other *mctpnSubmesh) {
	if len(other.positions) == 0 {
		return
	}
	base := uint32(len(s.positions))
	s.positions = append(s.positions, other.positions...)
	s.normals = append(s.normals, other.normals...)
	s.uvs = append(s.uvs, other.uvs...)
	for _, idx := range other.indices {
		s.indices = append(s.indices, base+idx)
	}
}

func (s *mctpnSubmesh) translate(dx, dy, dz float64) {
	fx, fy, fz := float32(dx), float32(dy), float32(dz)
	for i := range s.positions {
		s.positions[i].X += fx
		s.positions[i].Y += fy
		s.positions[i].Z += fz
	}
}

func (s *mctpnSubmesh) rotateZAround(pivotX, pivotY, angleRad float64) {
	c := math.Cos(angleRad)
	sn := math.Sin(angleRad)
	for i := range s.positions {
		x := float64(s.positions[i].X) - pivotX
		y := float64(s.positions[i].Y) - pivotY
		s.positions[i].X = float32(pivotX + x*c - y*sn)
		s.positions[i].Y = float32(pivotY + x*sn + y*c)

		nx := float64(s.normals[i].X)
		ny := float64(s.normals[i].Y)
		s.normals[i] = mctpnNormalize3(math3d.Vec3{
			X: float32(nx*c - ny*sn),
			Y: float32(nx*sn + ny*c),
			Z: s.normals[i].Z,
		})
	}
}

func (s *mctpnSubmesh) rotateYAround(pivotX, pivotZ, angleRad float64) {
	c := math.Cos(angleRad)
	sn := math.Sin(angleRad)
	for i := range s.positions {
		x := float64(s.positions[i].X) - pivotX
		z := float64(s.positions[i].Z) - pivotZ
		s.positions[i].X = float32(pivotX + x*c + z*sn)
		s.positions[i].Z = float32(pivotZ - x*sn + z*c)

		nx := float64(s.normals[i].X)
		nz := float64(s.normals[i].Z)
		s.normals[i] = mctpnNormalize3(math3d.Vec3{
			X: float32(nx*c + nz*sn),
			Y: s.normals[i].Y,
			Z: float32(-nx*sn + nz*c),
		})
	}
}

func (s *mctpnSubmesh) scaleNonUniform(sx, sy, sz float64) {
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	for i := range s.positions {
		s.positions[i].X = float32(float64(s.positions[i].X) * sx)
		s.positions[i].Y = float32(float64(s.positions[i].Y) * sy)
		s.positions[i].Z = float32(float64(s.positions[i].Z) * sz)

		s.normals[i] = mctpnNormalize3(math3d.Vec3{
			X: float32(float64(s.normals[i].X) * invX),
			Y: float32(float64(s.normals[i].Y) * invY),
			Z: float32(float64(s.normals[i].Z) * invZ),
		})
	}
}

func (s *mctpnSubmesh) addBox(center, size [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	cx, cy, cz := center[0], center[1], center[2]

	faces := []struct {
		n math3d.Vec3
		p [4][3]float64
	}{
		// +Z
		{math3d.Vec3{Z: 1}, [4][3]float64{
			{cx - hx, cy - hy, cz + hz},
			{cx + hx, cy - hy, cz + hz},
			{cx + hx, cy + hy, cz + hz},
			{cx - hx, cy + hy, cz + hz},
		}},
		// -Z
		{math3d.Vec3{Z: -1}, [4][3]float64{
			{cx + hx, cy - hy, cz - hz},
			{cx - hx, cy - hy, cz - hz},
			{cx - hx, cy + hy, cz - hz},
			{cx + hx, cy + hy, cz - hz},
		}},
		// +X
		{math3d.Vec3{X: 1}, [4][3]float64{
			{cx + hx, cy - hy, cz + hz},
			{cx + hx, cy - hy, cz - hz},
			{cx + hx, cy + hy, cz - hz},
			{cx + hx, cy + hy, cz + hz},
		}},
		// -X
		{math3d.Vec3{X: -1}, [4][3]float64{
			{cx - hx, cy - hy, cz - hz},
			{cx - hx, cy - hy, cz + hz},
			{cx - hx, cy + hy, cz + hz},
			{cx - hx, cy + hy, cz - hz},
		}},
		// +Y
		{math3d.Vec3{Y: 1}, [4][3]float64{
			{cx - hx, cy + hy, cz + hz},
			{cx + hx, cy + hy, cz + hz},
			{cx + hx, cy + hy, cz - hz},
			{cx - hx, cy + hy, cz - hz},
		}},
		// -Y
		{math3d.Vec3{Y: -1}, [4][3]float64{
			{cx - hx, cy - hy, cz - hz},
			{cx + hx, cy - hy, cz - hz},
			{cx + hx, cy - hy, cz + hz},
			{cx - hx, cy - hy, cz + hz},
		}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	for _, f := range faces {
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			idx[i] = s.addVertex(
				math3d.Vec3{X: float32(f.p[i][0]), Y: float32(f.p[i][1]), Z: float32(f.p[i][2])},
				f.n,
				uvs[i],
			)
		}
		s.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func (s *mctpnSubmesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	axisLen := math.Sqrt(axis[0]*axis[0] + axis[1]*axis[1] + axis[2]*axis[2])
	if axisLen < 1e-8 {
		return
	}
	dir := [3]float64{axis[0] / axisLen, axis[1] / axisLen, axis[2] / axisLen}
	u, v := mctpnOrthoBasis(dir)

	slope := (r0 - r1) / axisLen
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)

	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := u[0]*ca + v[0]*sa
		ry := u[1]*ca + v[1]*sa
		rz := u[2]*ca + v[2]*sa

		n := math3d.Vec3{
			X: float32(rx + dir[0]*slope),
			Y: float32(ry + dir[1]*slope),
			Z: float32(rz + dir[2]*slope),
		}
		ring0[i] = s.addVertex(
			math3d.Vec3{
				X: float32(p0[0] + rx*r0),
				Y: float32(p0[1] + ry*r0),
				Z: float32(p0[2] + rz*r0),
			},
			n,
			math3d.Vec2{X: float32(t), Y: 0},
		)
		ring1[i] = s.addVertex(
			math3d.Vec3{
				X: float32(p1[0] + rx*r1),
				Y: float32(p1[1] + ry*r1),
				Z: float32(p1[2] + rz*r1),
			},
			n,
			math3d.Vec2{X: float32(t), Y: 1},
		)
	}

	for i := 0; i < segs; i++ {
		s.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		n0 := math3d.Vec3{X: float32(-dir[0]), Y: float32(-dir[1]), Z: float32(-dir[2])}
		centerIdx := s.addVertex(
			math3d.Vec3{X: float32(p0[0]), Y: float32(p0[1]), Z: float32(p0[2])},
			n0,
			math3d.Vec2{X: 0.5, Y: 0.5},
		)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := u[0]*ca + v[0]*sa
			ry := u[1]*ca + v[1]*sa
			rz := u[2]*ca + v[2]*sa
			capVerts[i] = s.addVertex(
				math3d.Vec3{
					X: float32(p0[0] + rx*r0),
					Y: float32(p0[1] + ry*r0),
					Z: float32(p0[2] + rz*r0),
				},
				n0,
				math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)},
			)
		}
		for i := 0; i < segs; i++ {
			s.addTri(centerIdx, capVerts[(i+1)%segs], capVerts[i])
		}
	}

	if cap1 && r1 > 1e-7 {
		n1 := math3d.Vec3{X: float32(dir[0]), Y: float32(dir[1]), Z: float32(dir[2])}
		centerIdx := s.addVertex(
			math3d.Vec3{X: float32(p1[0]), Y: float32(p1[1]), Z: float32(p1[2])},
			n1,
			math3d.Vec2{X: 0.5, Y: 0.5},
		)
		capVerts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := u[0]*ca + v[0]*sa
			ry := u[1]*ca + v[1]*sa
			rz := u[2]*ca + v[2]*sa
			capVerts[i] = s.addVertex(
				math3d.Vec3{
					X: float32(p1[0] + rx*r1),
					Y: float32(p1[1] + ry*r1),
					Z: float32(p1[2] + rz*r1),
				},
				n1,
				math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)},
			)
		}
		for i := 0; i < segs; i++ {
			s.addTri(centerIdx, capVerts[i], capVerts[(i+1)%segs])
		}
	}
}

func (s *mctpnSubmesh) addDome(baseCenter, dir [3]float64, radius, height float64, segs, rings int) {
	if segs < 4 {
		segs = 4
	}
	if rings < 2 {
		rings = 2
	}
	dLen := math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2])
	if dLen < 1e-8 {
		return
	}
	d := [3]float64{dir[0] / dLen, dir[1] / dLen, dir[2] / dLen}
	u, v := mctpnOrthoBasis(d)

	ringGrid := make([][]uint32, rings)
	for r := 0; r < rings; r++ {
		phi := float64(r) / float64(rings) * (math.Pi * 0.5)
		cPhi := math.Cos(phi)
		sPhi := math.Sin(phi)
		ringGrid[r] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			t := float64(i) / float64(segs)
			ang := t * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rx := u[0]*ca + v[0]*sa
			ry := u[1]*ca + v[1]*sa
			rz := u[2]*ca + v[2]*sa

			px := baseCenter[0] + rx*radius*cPhi + d[0]*height*sPhi
			py := baseCenter[1] + ry*radius*cPhi + d[1]*height*sPhi
			pz := baseCenter[2] + rz*radius*cPhi + d[2]*height*sPhi

			nx := rx*cPhi/math.Max(radius, 1e-6) + d[0]*sPhi/math.Max(height, 1e-6)
			ny := ry*cPhi/math.Max(radius, 1e-6) + d[1]*sPhi/math.Max(height, 1e-6)
			nz := rz*cPhi/math.Max(radius, 1e-6) + d[2]*sPhi/math.Max(height, 1e-6)

			ringGrid[r][i] = s.addVertex(
				math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)},
				math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)},
				math3d.Vec2{X: float32(t), Y: float32(phi / (math.Pi * 0.5))},
			)
		}
	}

	for r := 0; r < rings-1; r++ {
		for i := 0; i < segs; i++ {
			s.addQuad(ringGrid[r][i], ringGrid[r][i+1], ringGrid[r+1][i+1], ringGrid[r+1][i])
		}
	}

	apex := s.addVertex(
		math3d.Vec3{
			X: float32(baseCenter[0] + d[0]*height),
			Y: float32(baseCenter[1] + d[1]*height),
			Z: float32(baseCenter[2] + d[2]*height),
		},
		math3d.Vec3{X: float32(d[0]), Y: float32(d[1]), Z: float32(d[2])},
		math3d.Vec2{X: 0.5, Y: 1.0},
	)
	top := ringGrid[rings-1]
	for i := 0; i < segs; i++ {
		s.addTri(top[i], top[i+1], apex)
	}
}

func mctpnOrthoBasis(dir [3]float64) (u, v [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(dir[1]) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	u = [3]float64{
		ref[1]*dir[2] - ref[2]*dir[1],
		ref[2]*dir[0] - ref[0]*dir[2],
		ref[0]*dir[1] - ref[1]*dir[0],
	}
	uLen := math.Sqrt(u[0]*u[0] + u[1]*u[1] + u[2]*u[2])
	if uLen > 1e-12 {
		u[0] /= uLen
		u[1] /= uLen
		u[2] /= uLen
	}
	v = [3]float64{
		dir[1]*u[2] - dir[2]*u[1],
		dir[2]*u[0] - dir[0]*u[2],
		dir[0]*u[1] - dir[1]*u[0],
	}
	return u, v
}

func mctpnNormalize3(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if l < 1e-8 || math.IsNaN(l) || math.IsInf(l, 0) {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{X: float32(float64(v.X) / l), Y: float32(float64(v.Y) / l), Z: float32(float64(v.Z) / l)}
}

func mctpnComputeBounds(subs []*mctpnSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range subs {
		for _, p := range sub.positions {
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			if px < bMin[0] {
				bMin[0] = px
			}
			if py < bMin[1] {
				bMin[1] = py
			}
			if pz < bMin[2] {
				bMin[2] = pz
			}
			if px > bMax[0] {
				bMax[0] = px
			}
			if py > bMax[1] {
				bMax[1] = py
			}
			if pz > bMax[2] {
				bMax[2] = pz
			}
		}
	}
	return bMin, bMax
}

func mctpnRound4(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return math.Round(v*1e4) / 1e4
}

func mctpnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mctpnRound4(v[0]), mctpnRound4(v[1]), mctpnRound4(v[2])}
}
