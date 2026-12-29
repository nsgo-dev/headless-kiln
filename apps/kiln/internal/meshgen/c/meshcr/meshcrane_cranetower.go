package meshcr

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
	mcrntwStyleHammerhead = "hammerhead"
	mcrntwStyleLuffing    = "luffing"
	mcrntwStyleGantry     = "gantry"

	mcrntwMatPresetYellow    = "yellow"
	mcrntwMatPresetRed       = "red"
	mcrntwMatPresetBlue      = "blue"
	mcrntwMatPresetOrange    = "orange"
	mcrntwMatPresetWeathered = "weathered"

	mcrntwDefaultStyle    = mcrntwStyleHammerhead
	mcrntwDefaultMaterial = mcrntwMatPresetYellow
	mcrntwDefaultYaw      = 0.0
	mcrntwDefaultTrolley  = 0.55
	mcrntwDefaultLit      = true
	mcrntwDefaultSeed     = int64(1)

	mcrntwMinHeight = 12.0
	mcrntwMaxHeight = 120.0
	mcrntwMinJib    = 12.0
	mcrntwMaxJib    = 100.0
	mcrntwMinWidth  = 1.2
	mcrntwMaxWidth  = 48.0
	mcrntwMinYaw    = -180.0
	mcrntwMaxYaw    = 180.0
)

// mcrntwCommand builds the hammerhead, luffing, portal-tower, skyscraper and rail-gantry styles of kiln gen mesh crane, the models kiln gen mesh cranetower made before it was merged into crane.
var mcrntwCommand = &clikit.Command{
	Name:   "meshcrane",
	Define: mcrntwDefine,
}

type mcrntwOptions struct {
	Style    string
	Height   float64
	Jib      float64
	Width    float64
	Yaw      float64
	Trolley  float64
	Material string
	Lit      bool
	Seed     int64
}

type mcrntwReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Height      float64    `json:"height"`
	Jib         float64    `json:"jib"`
	Width       float64    `json:"width"`
	Yaw         float64    `json:"yaw"`
	Trolley     float64    `json:"trolley"`
	Material    string     `json:"material"`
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

type mcrntwResult struct {
	clikit.Result
	mcrntwReport
}

func mcrntwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		height   float64
		jib      float64
		width    float64
		yaw      float64
		trolley  float64
		material string
		lit      bool
		seed     int64
		asJSON   bool
		depth    float64
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcrntwDefaultStyle, "tower crane `style`: hammerhead, luffing, or gantry, or skyscraper or rail-gantry for the skyscraper lattice tower crane and shipyard rail gantry crane, which take -depth, take -width, -depth and -height in 1..200, default to a 20 degree -yaw and reject -jib, -trolley and -material")
	fs.Float64Var(&height, "height", 0, "mast or portal `height` in meters (0 uses style default; 12..120)")
	fs.Float64Var(&jib, "jib", 0, "main jib or boom `length` in meters (0 uses style default; 12..100)")
	fs.Float64Var(&width, "width", 0, "mast section or gantry rail span `width` in meters (0 uses style default; 1.2..48)")
	fs.Float64Var(&yaw, "yaw", mcrntwDefaultYaw, "jib slew rotation `angle` in degrees (-180..180)")
	fs.Float64Var(&trolley, "trolley", mcrntwDefaultTrolley, "trolley position `fraction` along jib in [0.0, 1.0]")
	fs.StringVar(&material, "material", mcrntwDefaultMaterial, "paint `preset`: yellow, red, blue, orange, or weathered")
	fs.BoolVar(&lit, "lit", mcrntwDefaultLit, "enable glowing red aviation obstruction lights and cab floodlights")
	fs.Int64Var(&seed, "seed", mcrntwDefaultSeed, "deterministic PRNG `seed` for structural micro-detail")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fs.Float64Var(&depth, "depth", 0, "with -style skyscraper or rail-gantry, overall `depth` in metres along Z (0 uses the style default; 1..200)")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh crane takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh crane needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if styleNorm == "skyscraper" || styleNorm == "rail-gantry" {
			return mcrnbRun(a, set, []string{"jib", "trolley", "material"}, mcrnbArgs{
				command: "meshcrane", style: styleNorm, width: width, depth: depth, height: height,
				yaw: yaw, yawFlag: "yaw", lit: lit, seed: seed, out: outPath, asJSON: asJSON,
			})
		}
		if !mcrntwValidStyle(styleNorm) {
			return clikit.Usagef("-style must be hammerhead, luffing, gantry, skyscraper, or rail-gantry, got %q", style)
		}
		if set["depth"] {
			return clikit.Usagef("-depth applies to -style skyscraper or rail-gantry only")
		}
		matNorm := strings.ToLower(strings.TrimSpace(material))
		if !mcrntwValidMaterial(matNorm) {
			return clikit.Usagef("-material must be yellow, red, blue, orange, or weathered, got %q", material)
		}
		if !mcrntwIsFinite(height) || (height != 0 && (height < mcrntwMinHeight || height > mcrntwMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mcrntwMinHeight, mcrntwMaxHeight, height)
		}
		if !mcrntwIsFinite(jib) || (jib != 0 && (jib < mcrntwMinJib || jib > mcrntwMaxJib)) {
			return clikit.Usagef("-jib must be 0 or in [%.1f, %.1f], got %v", mcrntwMinJib, mcrntwMaxJib, jib)
		}
		if !mcrntwIsFinite(width) || (width != 0 && (width < mcrntwMinWidth || width > mcrntwMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mcrntwMinWidth, mcrntwMaxWidth, width)
		}
		if !mcrntwIsFinite(yaw) || yaw < mcrntwMinYaw || yaw > mcrntwMaxYaw {
			return clikit.Usagef("-yaw must be finite and in [%.0f, %.0f], got %v", mcrntwMinYaw, mcrntwMaxYaw, yaw)
		}
		if !mcrntwIsFinite(trolley) || trolley < 0.0 || trolley > 1.0 {
			return clikit.Usagef("-trolley must be finite and in [0.0, 1.0], got %v", trolley)
		}

		opts := mcrntwOptions{
			Style:    styleNorm,
			Height:   height,
			Jib:      jib,
			Width:    width,
			Yaw:      yaw,
			Trolley:  trolley,
			Material: matNorm,
			Lit:      lit,
			Seed:     seed,
		}

		rep, err := mcrntwWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrntwResult{
			Result:       clikit.Result{Version: clikit.JSONVersion, Command: "meshcrane"},
			mcrntwReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, height=%.2f, jib=%.2f, width=%.2f, yaw=%.1f, trolley=%.2f, material=%s, lit=%t, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Height, rep.Jib, rep.Width, rep.Yaw, rep.Trolley, rep.Material, rep.Lit, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcrntwValidStyle(style string) bool {
	switch style {
	case mcrntwStyleHammerhead, mcrntwStyleLuffing, mcrntwStyleGantry:
		return true
	default:
		return false
	}
}

func mcrntwValidMaterial(preset string) bool {
	switch preset {
	case mcrntwMatPresetYellow, mcrntwMatPresetRed, mcrntwMatPresetBlue, mcrntwMatPresetOrange, mcrntwMatPresetWeathered:
		return true
	default:
		return false
	}
}

func mcrntwDefaultDims(style string) (height, jib, width float64) {
	switch style {
	case mcrntwStyleLuffing:
		return 34.0, 32.0, 2.4
	case mcrntwStyleGantry:
		return 26.0, 34.0, 16.0
	default: // hammerhead
		return 38.0, 42.0, 2.4
	}
}

// ============================================================================
// Material Slots & PBR Palette
// ============================================================================

type mcrntwMatSlot int

const (
	mcrntwMatPrimary mcrntwMatSlot = iota
	mcrntwMatAccent
	mcrntwMatDarkSteel
	mcrntwMatConcrete
	mcrntwMatCable
	mcrntwMatGlass
	mcrntwMatHazardYellow
	mcrntwMatHazardBlack
	mcrntwMatBeacon
	mcrntwMatFloodlight
	mcrntwMatCount
)

func mcrntwBuildMaterials(preset string, lit bool) [mcrntwMatCount]scenemodel.Material {
	var primaryCol, accentCol [3]float64
	var primaryMetal, primaryRough float32

	switch preset {
	case mcrntwMatPresetRed:
		primaryCol = mcrntwRGB(0xc9, 0x26, 0x1e) // industrial crane crimson
		accentCol = mcrntwRGB(0xeb, 0xed, 0xf0)  // crisp white contrast panels
		primaryMetal, primaryRough = 0.24, 0.38
	case mcrntwMatPresetBlue:
		primaryCol = mcrntwRGB(0x1e, 0x56, 0x90) // shipyard marine steel blue
		accentCol = mcrntwRGB(0xe6, 0xeb, 0xf0)  // white cab & machinery trim
		primaryMetal, primaryRough = 0.28, 0.40
	case mcrntwMatPresetOrange:
		primaryCol = mcrntwRGB(0xe2, 0x5e, 0x12) // high-visibility safety orange
		accentCol = mcrntwRGB(0x2c, 0x33, 0x3d)  // dark slate structural accent
		primaryMetal, primaryRough = 0.22, 0.36
	case mcrntwMatPresetWeathered:
		primaryCol = mcrntwRGB(0x9a, 0x6b, 0x2c) // sun-faded ochre-rust steel
		accentCol = mcrntwRGB(0x5a, 0x42, 0x34)  // oxidized iron trim
		primaryMetal, primaryRough = 0.42, 0.72
	default: // yellow
		primaryCol = mcrntwRGB(0xea, 0xb0, 0x12) // classic tower crane safety yellow
		accentCol = mcrntwRGB(0x26, 0x2c, 0x34)  // charcoal cab & turntable trim
		primaryMetal, primaryRough = 0.22, 0.38
	}

	darkSteelCol := mcrntwRGB(0x28, 0x2e, 0x36)
	concreteCol := mcrntwRGB(0x98, 0x9b, 0x96)
	cableCol := mcrntwRGB(0x4a, 0x50, 0x58)
	glassCol := mcrntwRGB(0x1b, 0x34, 0x48)
	hazardYellowCol := mcrntwRGB(0xf2, 0xc2, 0x0e)
	hazardBlackCol := mcrntwRGB(0x15, 0x18, 0x1d)

	beaconCol := mcrntwRGB(0x78, 0x16, 0x14)
	beaconEmissive := math3d.Vec3{}
	floodCol := mcrntwRGB(0xc8, 0xd0, 0xd6)
	floodEmissive := math3d.Vec3{}
	if lit {
		beaconCol = mcrntwRGB(0xff, 0x24, 0x1a)
		beaconEmissive = math3d.Vec3{
			X: float32(beaconCol[0] * 3.2),
			Y: float32(beaconCol[1] * 3.2),
			Z: float32(beaconCol[2] * 3.2),
		}
		floodCol = mcrntwRGB(0xff, 0xf6, 0xe0)
		floodEmissive = math3d.Vec3{
			X: float32(floodCol[0] * 2.4),
			Y: float32(floodCol[1] * 2.4),
			Z: float32(floodCol[2] * 2.4),
		}
	}

	return [mcrntwMatCount]scenemodel.Material{
		mcrntwMatPrimary: {
			Name:      "cranetower_primary",
			BaseColor: math3d.Vec4{X: float32(primaryCol[0]), Y: float32(primaryCol[1]), Z: float32(primaryCol[2]), W: 1},
			Metallic:  primaryMetal,
			Roughness: primaryRough,
		},
		mcrntwMatAccent: {
			Name:      "cranetower_accent",
			BaseColor: math3d.Vec4{X: float32(accentCol[0]), Y: float32(accentCol[1]), Z: float32(accentCol[2]), W: 1},
			Metallic:  0.26,
			Roughness: 0.42,
		},
		mcrntwMatDarkSteel: {
			Name:      "cranetower_dark_steel",
			BaseColor: math3d.Vec4{X: float32(darkSteelCol[0]), Y: float32(darkSteelCol[1]), Z: float32(darkSteelCol[2]), W: 1},
			Metallic:  0.76,
			Roughness: 0.44,
		},
		mcrntwMatConcrete: {
			Name:      "cranetower_concrete",
			BaseColor: math3d.Vec4{X: float32(concreteCol[0]), Y: float32(concreteCol[1]), Z: float32(concreteCol[2]), W: 1},
			Metallic:  0.02,
			Roughness: 0.88,
		},
		mcrntwMatCable: {
			Name:      "cranetower_cable",
			BaseColor: math3d.Vec4{X: float32(cableCol[0]), Y: float32(cableCol[1]), Z: float32(cableCol[2]), W: 1},
			Metallic:  0.84,
			Roughness: 0.34,
		},
		mcrntwMatGlass: {
			Name:      "cranetower_glass",
			BaseColor: math3d.Vec4{X: float32(glassCol[0]), Y: float32(glassCol[1]), Z: float32(glassCol[2]), W: 0.72},
			Metallic:  0.14,
			Roughness: 0.08,
			AlphaMode: render3d.AlphaBlend,
		},
		mcrntwMatHazardYellow: {
			Name:      "cranetower_hazard_yellow",
			BaseColor: math3d.Vec4{X: float32(hazardYellowCol[0]), Y: float32(hazardYellowCol[1]), Z: float32(hazardYellowCol[2]), W: 1},
			Metallic:  0.14,
			Roughness: 0.40,
		},
		mcrntwMatHazardBlack: {
			Name:      "cranetower_hazard_black",
			BaseColor: math3d.Vec4{X: float32(hazardBlackCol[0]), Y: float32(hazardBlackCol[1]), Z: float32(hazardBlackCol[2]), W: 1},
			Metallic:  0.12,
			Roughness: 0.58,
		},
		mcrntwMatBeacon: {
			Name:      "cranetower_beacon",
			BaseColor: math3d.Vec4{X: float32(beaconCol[0]), Y: float32(beaconCol[1]), Z: float32(beaconCol[2]), W: 1},
			Emissive:  beaconEmissive,
			Metallic:  0.08,
			Roughness: 0.18,
		},
		mcrntwMatFloodlight: {
			Name:      "cranetower_floodlight",
			BaseColor: math3d.Vec4{X: float32(floodCol[0]), Y: float32(floodCol[1]), Z: float32(floodCol[2]), W: 1},
			Emissive:  floodEmissive,
			Metallic:  0.10,
			Roughness: 0.20,
		},
	}
}

// ============================================================================
// Builder Entrypoint & GLB Export
// ============================================================================

func mcrntwBuildCraneTower(opts mcrntwOptions) (*scenemodel.Built, mcrntwReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mcrntwDefaultStyle
	}
	if !mcrntwValidStyle(style) {
		return nil, mcrntwReport{}, fmt.Errorf("gen mesh crane: invalid style %q", style)
	}
	matPreset := strings.ToLower(strings.TrimSpace(opts.Material))
	if matPreset == "" {
		matPreset = mcrntwDefaultMaterial
	}
	if !mcrntwValidMaterial(matPreset) {
		return nil, mcrntwReport{}, fmt.Errorf("gen mesh crane: invalid material %q", matPreset)
	}
	if !mcrntwIsFinite(opts.Height) || (opts.Height != 0 && (opts.Height < mcrntwMinHeight || opts.Height > mcrntwMaxHeight)) {
		return nil, mcrntwReport{}, fmt.Errorf("gen mesh crane: height must be 0 or in [%.1f, %.1f], got %v", mcrntwMinHeight, mcrntwMaxHeight, opts.Height)
	}
	if !mcrntwIsFinite(opts.Jib) || (opts.Jib != 0 && (opts.Jib < mcrntwMinJib || opts.Jib > mcrntwMaxJib)) {
		return nil, mcrntwReport{}, fmt.Errorf("gen mesh crane: jib must be 0 or in [%.1f, %.1f], got %v", mcrntwMinJib, mcrntwMaxJib, opts.Jib)
	}
	if !mcrntwIsFinite(opts.Width) || (opts.Width != 0 && (opts.Width < mcrntwMinWidth || opts.Width > mcrntwMaxWidth)) {
		return nil, mcrntwReport{}, fmt.Errorf("gen mesh crane: width must be 0 or in [%.1f, %.1f], got %v", mcrntwMinWidth, mcrntwMaxWidth, opts.Width)
	}
	if !mcrntwIsFinite(opts.Yaw) || opts.Yaw < mcrntwMinYaw || opts.Yaw > mcrntwMaxYaw {
		return nil, mcrntwReport{}, fmt.Errorf("gen mesh crane: yaw must be finite and in [%.0f, %.0f], got %v", mcrntwMinYaw, mcrntwMaxYaw, opts.Yaw)
	}
	if !mcrntwIsFinite(opts.Trolley) || opts.Trolley < 0.0 || opts.Trolley > 1.0 {
		return nil, mcrntwReport{}, fmt.Errorf("gen mesh crane: trolley must be finite and in [0.0, 1.0], got %v", opts.Trolley)
	}

	defH, defJ, defW := mcrntwDefaultDims(style)
	h, jib, w := opts.Height, opts.Jib, opts.Width
	if h == 0 {
		h = defH
	}
	if jib == 0 {
		jib = defJ
	}
	if w == 0 {
		w = defW
	}

	resolved := opts
	resolved.Style = style
	resolved.Height = h
	resolved.Jib = jib
	resolved.Width = w
	resolved.Material = matPreset

	mats := mcrntwBuildMaterials(matPreset, resolved.Lit)
	b := mcrntwNewBuilder(resolved.Seed)

	switch style {
	case mcrntwStyleLuffing:
		mcrntwBuildStyleLuffing(b, resolved)
	case mcrntwStyleGantry:
		mcrntwBuildStyleGantry(b, resolved)
	default:
		mcrntwBuildStyleHammerhead(b, resolved)
	}

	b.ground()

	parts := make([]scenemodel.Part, 0, mcrntwMatCount)
	matNames := make([]string, 0, mcrntwMatCount)
	hasEmissive := false
	for slot := mcrntwMatSlot(0); slot < mcrntwMatCount; slot++ {
		sm := b.slots[slot]
		if len(sm.pos) == 0 || len(sm.idx) == 0 {
			continue
		}
		idx := len(parts)
		mat := mats[slot]
		if mat.Emissive.X > 0 || mat.Emissive.Y > 0 || mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       sm.toMesh(),
			MeshID:     uint32(idx),
			MaterialID: uint32(idx),
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}
	if len(parts) == 0 {
		return nil, mcrntwReport{}, fmt.Errorf("gen mesh crane: style %q produced no geometry", style)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cranetower")
	if err := root.AddChild(node); err != nil {
		return nil, mcrntwReport{}, fmt.Errorf("gen mesh crane: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cranetower": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cranetower",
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

	rep := mcrntwReport{
		Style:       style,
		Height:      h,
		Jib:         jib,
		Width:       w,
		Yaw:         resolved.Yaw,
		Trolley:     resolved.Trolley,
		Material:    matPreset,
		Lit:         resolved.Lit,
		HasEmissive: hasEmissive,
		Seed:        resolved.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mcrntwCleanVec3(bMin),
		BoundsMax:   mcrntwCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcrntwWriteGLB(outPath string, opts mcrntwOptions) (mcrntwReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcrntwReport{}, errors.New("gen mesh crane: output path is required")
	}
	built, rep, err := mcrntwBuildCraneTower(opts)
	if err != nil {
		return mcrntwReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcrntwReport{}, fmt.Errorf("gen mesh crane: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcrntwReport{}, fmt.Errorf("gen mesh crane: mkdir: %w", err)
	}
	if err := mcrntwWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcrntwReport{}, fmt.Errorf("gen mesh crane: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Style 1: Hammerhead — Urban Skyscraper Hammerhead Tower Crane
// ============================================================================

func mcrntwBuildStyleHammerhead(b *mcrntwBuilder, opts mcrntwOptions) {
	mastW := math.Min(4.8, math.Max(1.4, opts.Width))
	mastH := opts.Height
	jibLen := opts.Jib
	counterLen := math.Max(7.0, jibLen*0.34)
	yawRad := opts.Yaw * math.Pi / 180.0

	// Seed-driven micro-detail.
	ballastLayers := 2 + int(b.rng.nextUint64()%2)
	counterSlabs := 5 + int(b.rng.nextUint64()%3)

	// 1. Reinforced concrete ballast base & steel cruciform footing.
	padTopY := mcrntwAddBallastBase(b, mastW, ballastLayers)

	// 2. Open steel lattice truss mast with internal ladder and climbing collar.
	mastTopY := mastH
	mastSpan := math.Max(6.0, mastTopY-padTopY)
	bays := mcrntwClampInt(int(math.Round(mastSpan/(mastW*1.05))), 5, 44)
	chordR := math.Max(0.075, mastW*0.042)
	braceR := chordR * 0.58
	mcrntwAddLatticeMast(b, mcrntwVec3{0, padTopY, 0}, mastW, mastSpan, bays, chordR, braceR, true)

	// Climbing cage / telescoping collar near upper mast.
	collarY := padTopY + mastSpan*0.84
	mcrntwAddClimbingCollar(b, collarY, mastW)

	// 3. Slewing ring turntable & rotating upper superstructure.
	slewXF := mcrntwTranslate(0, mastTopY, 0).then(mcrntwRotY(yawRad))
	slewTopY := mcrntwAddSlewingUnit(b, slewXF, mastW)

	// 4. Tapered A-frame cathead tower above the slewing ring.
	catH := math.Max(4.2, math.Min(8.5, jibLen*0.16))
	mcrntwAddCathead(b, slewXF, slewTopY, mastW, catH, chordR, braceR)

	// 5. Horizontal triangular lattice main jib (+X).
	jibBaseW := mastW * 0.86
	jibTriH := math.Max(1.45, mastW*0.82)
	jibBays := mcrntwClampInt(int(math.Round(jibLen/2.6)), 6, 36)
	mcrntwAddTriangularJib(b, slewXF, mcrntwVec3{mastW * 0.45, slewTopY, 0}, jibLen, jibBaseW, jibTriH, jibBays, chordR*0.85, braceR*0.82)

	// Twin pendant tie-rods from cathead apex to mid-jib and outer-jib.
	apexLocal := mcrntwVec3{0, slewTopY + catH, 0}
	midAnchorX := mastW*0.45 + jibLen*0.42
	farAnchorX := mastW*0.45 + jibLen*0.78
	for _, side := range []float64{-1, 1} {
		zOff := side * jibBaseW * 0.34
		b.slot(mcrntwMatCable).addBeam(
			slewXF.point(apexLocal.X, apexLocal.Y, side*0.26),
			slewXF.point(midAnchorX, slewTopY+jibTriH, zOff*0.35),
			0.038, 6,
		)
		b.slot(mcrntwMatCable).addBeam(
			slewXF.point(apexLocal.X, apexLocal.Y, side*0.26),
			slewXF.point(farAnchorX, slewTopY+jibTriH, zOff*0.35),
			0.042, 6,
		)
	}

	// 6. Counter-jib (-X), hoist winch house, and concrete counterweight slabs.
	mcrntwAddCounterJib(b, slewXF, slewTopY, mastW, counterLen, catH, counterSlabs, chordR*0.82, braceR*0.80)

	// 7. Side-mounted glazed operator cab.
	cabLocal := mcrntwVec3{mastW * 0.42, slewTopY + 1.05, mastW*0.5 + 1.15}
	mcrntwAddOperatorCab(b, slewXF, cabLocal, 1.0, opts.Lit)

	// 8. Trolley carriage, hoist cables & forged steel hook block.
	trolleyFrac := 0.12 + 0.82*opts.Trolley
	trolleyX := mastW*0.45 + jibLen*trolleyFrac
	hookDrop := math.Max(5.0, math.Min(mastH*0.52, 16.0))
	mcrntwAddTrolleyAndHook(b, slewXF, trolleyX, slewTopY, jibBaseW, hookDrop, false)

	// 9. Aviation obstruction lights (cathead apex, jib tip, counter-jib tail).
	mcrntwAddObstructionLight(b, slewXF.point(0, slewTopY+catH+0.15, 0), opts.Lit)
	mcrntwAddObstructionLight(b, slewXF.point(mastW*0.45+jibLen, slewTopY+jibTriH+0.12, 0), opts.Lit)
	mcrntwAddObstructionLight(b, slewXF.point(-mastW*0.45-counterLen, slewTopY+1.45, 0), opts.Lit)

	// Under-jib work floodlight.
	mcrntwAddFloodlightPod(b, slewXF, mcrntwVec3{mastW*0.45 + jibLen*0.22, slewTopY - 0.16, 0}, opts.Lit)
}

// ============================================================================
// Style 2: Luffing — Luffing-Jib Industrial Yard Crane
// ============================================================================

func mcrntwBuildStyleLuffing(b *mcrntwBuilder, opts mcrntwOptions) {
	mastW := math.Min(4.6, math.Max(1.4, opts.Width))
	mastH := opts.Height
	jibLen := opts.Jib
	counterLen := math.Max(5.8, jibLen*0.26)
	yawRad := opts.Yaw * math.Pi / 180.0

	ballastLayers := 2 + int(b.rng.nextUint64()%2)
	counterSlabs := 5 + int(b.rng.nextUint64()%3)

	// 1. Heavy concrete ballast base.
	padTopY := mcrntwAddBallastBase(b, mastW, ballastLayers)

	// 2. Open steel lattice truss mast.
	mastTopY := mastH
	mastSpan := math.Max(6.0, mastTopY-padTopY)
	bays := mcrntwClampInt(int(math.Round(mastSpan/(mastW*1.05))), 5, 42)
	chordR := math.Max(0.075, mastW*0.042)
	braceR := chordR * 0.58
	mcrntwAddLatticeMast(b, mcrntwVec3{0, padTopY, 0}, mastW, mastSpan, bays, chordR, braceR, true)

	// 3. Slewing turntable & heavy machinery deck.
	slewXF := mcrntwTranslate(0, mastTopY, 0).then(mcrntwRotY(yawRad))
	slewTopY := mcrntwAddSlewingUnit(b, slewXF, mastW)

	// 4. Tall A-frame luffing gantry above the turntable.
	aFrameH := math.Max(5.5, math.Min(10.5, jibLen*0.24))
	mcrntwAddLuffingAFrame(b, slewXF, slewTopY, mastW, aFrameH, chordR, braceR)

	// 5. Angled luffing jib: trolley [0..1] maps luffing pitch from steep (62 deg) to extended (28 deg).
	luffDeg := 62.0 - 34.0*opts.Trolley
	luffRad := luffDeg * math.Pi / 180.0
	pivotLocal := mcrntwVec3{mastW * 0.58, slewTopY + 0.55, 0}
	jibXF := slewXF.then(mcrntwTranslate(pivotLocal.X, pivotLocal.Y, pivotLocal.Z)).then(mcrntwRotZ(luffRad))

	// Pivot clevis brackets.
	for _, side := range []float64{-1, 1} {
		b.slot(mcrntwMatDarkSteel).addTransformedBox(slewXF, mcrntwVec3{pivotLocal.X, pivotLocal.Y - 0.15, side * mastW * 0.42}, mcrntwVec3{0.62, 0.72, 0.18})
	}
	b.slot(mcrntwMatDarkSteel).addCylinder(
		slewXF.point(pivotLocal.X, pivotLocal.Y, -mastW*0.52),
		slewXF.point(pivotLocal.X, pivotLocal.Y, mastW*0.52),
		0.14, 0.14, 10,
	)

	jibW := mastW * 0.78
	jibH := math.Max(1.35, mastW*0.74)
	jibBays := mcrntwClampInt(int(math.Round(jibLen/2.5)), 6, 34)
	mcrntwAddTriangularJib(b, jibXF, mcrntwVec3{0, 0, 0}, jibLen, jibW, jibH, jibBays, chordR*0.86, braceR*0.82)

	// Jib tip sheave head.
	tipWorld := jibXF.point(jibLen, jibH*0.45, 0)
	b.slot(mcrntwMatDarkSteel).addTransformedBox(jibXF, mcrntwVec3{jibLen + 0.35, jibH * 0.45, 0}, mcrntwVec3{0.75, 0.90, jibW * 0.55})
	b.slot(mcrntwMatDarkSteel).addCylinder(
		jibXF.point(jibLen+0.35, jibH*0.45, -jibW*0.32),
		jibXF.point(jibLen+0.35, jibH*0.45, jibW*0.32),
		0.36, 0.36, 12,
	)

	// Multi-part luffing cables from A-frame apex to jib tip bridle.
	apexWorldL := slewXF.point(-mastW*0.30, slewTopY+aFrameH, -0.45)
	apexWorldR := slewXF.point(-mastW*0.30, slewTopY+aFrameH, 0.45)
	bridleL := jibXF.point(jibLen*0.92, jibH+0.15, -jibW*0.26)
	bridleR := jibXF.point(jibLen*0.92, jibH+0.15, jibW*0.26)
	b.slot(mcrntwMatCable).addBeam(apexWorldL, bridleL, 0.042, 6)
	b.slot(mcrntwMatCable).addBeam(apexWorldR, bridleR, 0.042, 6)
	b.slot(mcrntwMatCable).addBeam(apexWorldL.add(mcrntwVec3{0, -0.22, 0}), bridleL.add(mcrntwVec3{0, -0.18, 0}), 0.034, 6)
	b.slot(mcrntwMatCable).addBeam(apexWorldR.add(mcrntwVec3{0, -0.22, 0}), bridleR.add(mcrntwVec3{0, -0.18, 0}), 0.034, 6)

	// 6. Compact counter-jib, heavy dual winch drums & concrete counterweights.
	mcrntwAddCounterJib(b, slewXF, slewTopY, mastW, counterLen, aFrameH*0.85, counterSlabs, chordR*0.84, braceR*0.80)

	// 7. Forward-angled glazed operator cab.
	cabLocal := mcrntwVec3{mastW * 0.38, slewTopY + 1.15, mastW*0.5 + 1.15}
	mcrntwAddOperatorCab(b, slewXF, cabLocal, 1.0, opts.Lit)

	// 8. Vertical main hoist cables & striped hook block hanging from jib tip.
	hookDrop := math.Max(8.0, math.Min(tipWorld.Y-3.5, mastH*0.56))
	mcrntwAddVerticalHookBlock(b, tipWorld, hookDrop, 1.05)

	// 9. Aviation obstruction lights.
	mcrntwAddObstructionLight(b, slewXF.point(-mastW*0.30, slewTopY+aFrameH+0.18, 0), opts.Lit)
	mcrntwAddObstructionLight(b, jibXF.point(jibLen+0.35, jibH+0.32, 0), opts.Lit)
	mcrntwAddObstructionLight(b, slewXF.point(-mastW*0.45-counterLen, slewTopY+1.45, 0), opts.Lit)
}

// ============================================================================
// Style 3: Gantry — Shipyard Gantry Container Rail Crane
// ============================================================================

func mcrntwBuildStyleGantry(b *mcrntwBuilder, opts mcrntwOptions) {
	spanW := math.Max(8.0, opts.Width) // rail-to-rail span along Z
	portalH := opts.Height
	boomLen := opts.Jib
	backReach := math.Max(8.0, boomLen*0.38)
	legSpanX := math.Max(8.5, math.Min(16.0, spanW*0.72))
	yawRad := opts.Yaw * math.Pi / 180.0

	// 1. Parallel concrete quay crane beams & steel rail tracks (along X, spaced by spanW along Z).
	railLen := legSpanX + 8.0
	concreteBeamH := 0.55
	railTopY := concreteBeamH + 0.24
	for _, zSide := range []float64{-1, 1} {
		zPos := zSide * spanW * 0.5
		// Concrete rail foundation beam.
		b.slot(mcrntwMatConcrete).addBox(mcrntwVec3{0, concreteBeamH * 0.5, zPos}, mcrntwVec3{railLen, concreteBeamH, 1.35})
		// Steel I-rail.
		b.slot(mcrntwMatDarkSteel).addBox(mcrntwVec3{0, concreteBeamH + 0.12, zPos}, mcrntwVec3{railLen - 0.3, 0.24, 0.22})
		// Rail end bumpers with hazard stripes.
		for _, xEnd := range []float64{-1, 1} {
			bx := xEnd * (railLen*0.5 - 0.35)
			b.slot(mcrntwMatHazardYellow).addBox(mcrntwVec3{bx, railTopY + 0.24, zPos}, mcrntwVec3{0.42, 0.48, 0.56})
			b.slot(mcrntwMatHazardBlack).addBox(mcrntwVec3{bx, railTopY + 0.24, zPos}, mcrntwVec3{0.46, 0.16, 0.58})
		}
	}

	// 2. 4 Multi-wheel rail bogie trucks, sill girders & concrete portal ballast.
	bogieH := 1.15
	sillY := railTopY + bogieH
	for _, zSide := range []float64{-1, 1} {
		zPos := zSide * spanW * 0.5
		// Longitudinal sill beam connecting front & rear bogies.
		b.slot(mcrntwMatPrimary).addBox(mcrntwVec3{0, sillY + 0.45, zPos}, mcrntwVec3{legSpanX + 2.4, 0.90, 1.15})
		// Concrete ballast blocks tucked on the sill beam.
		for i := -1; i <= 1; i++ {
			b.slot(mcrntwMatConcrete).addBox(mcrntwVec3{float64(i) * (legSpanX * 0.24), sillY + 1.25, zPos}, mcrntwVec3{2.0, 0.72, 1.02})
		}
		// Front & rear bogie trucks.
		for _, xSide := range []float64{-1, 1} {
			bx := xSide * legSpanX * 0.5
			b.slot(mcrntwMatDarkSteel).addBox(mcrntwVec3{bx, railTopY + bogieH*0.58, zPos}, mcrntwVec3{3.6, 0.62, 0.92})
			// 4 flanged rail wheels per bogie.
			for wIdx := 0; wIdx < 4; wIdx++ {
				wx := bx - 1.25 + float64(wIdx)*0.83
				b.slot(mcrntwMatDarkSteel).addCylinder(
					mcrntwVec3{wx, railTopY + 0.36, zPos - 0.34},
					mcrntwVec3{wx, railTopY + 0.36, zPos + 0.34},
					0.36, 0.36, 12,
				)
			}
		}
	}

	// 3. Four battered steel portal legs & cross-braced upper portal frame.
	deckY := portalH * 0.72
	topSpanZ := spanW * 0.62
	topSpanX := legSpanX * 0.68
	legR := math.Max(0.32, spanW*0.024)
	braceR := legR * 0.46

	var botCorners [4]mcrntwVec3
	var topCorners [4]mcrntwVec3
	signs := [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}}
	for i, s := range signs {
		botCorners[i] = mcrntwVec3{s[0] * legSpanX * 0.5, sillY + 0.85, s[1] * spanW * 0.5}
		topCorners[i] = mcrntwVec3{s[0] * topSpanX * 0.5, deckY, s[1] * topSpanZ * 0.5}
		b.slot(mcrntwMatPrimary).addBeam(botCorners[i], topCorners[i], legR, 4)
	}

	// Portal cross-ties & X-bracing on the two rail sides (leaving drive-through tunnel clear along X).
	midFrac := 0.52
	for _, pair := range [][2]int{{0, 1}, {2, 3}} {
		a0, a1 := botCorners[pair[0]], topCorners[pair[0]]
		b0, b1 := botCorners[pair[1]], topCorners[pair[1]]
		ma := a0.lerp(a1, midFrac)
		mb := b0.lerp(b1, midFrac)
		b.slot(mcrntwMatPrimary).addBeam(ma, mb, braceR*1.15, 4)
		b.slot(mcrntwMatPrimary).addBeam(a0, mb, braceR*0.85, 4)
		b.slot(mcrntwMatPrimary).addBeam(b0, ma, braceR*0.85, 4)
		b.slot(mcrntwMatPrimary).addBeam(ma, b1, braceR*0.85, 4)
		b.slot(mcrntwMatPrimary).addBeam(mb, a1, braceR*0.85, 4)
	}
	// High portal header cross-beams spanning Z (keeping container clearance underneath).
	for _, pair := range [][2]int{{0, 3}, {1, 2}} {
		a1, b1 := topCorners[pair[0]], topCorners[pair[1]]
		b.slot(mcrntwMatPrimary).addBeam(a1, b1, legR*0.95, 4)
		kneeA := botCorners[pair[0]].lerp(a1, 0.78)
		kneeB := botCorners[pair[1]].lerp(b1, 0.78)
		b.slot(mcrntwMatPrimary).addBeam(kneeA, a1.lerp(b1, 0.22), braceR, 4)
		b.slot(mcrntwMatPrimary).addBeam(kneeB, b1.lerp(a1, 0.22), braceR, 4)
	}

	// Portal top deck plate & perimeter ring.
	b.slot(mcrntwMatAccent).addBox(mcrntwVec3{0, deckY + 0.42, 0}, mcrntwVec3{topSpanX + 1.2, 0.84, topSpanZ + 1.2})

	// Under-portal quay floodlights.
	for _, zSide := range []float64{-1, 1} {
		mcrntwAddFloodlightPod(b, mcrntwIdentity(), mcrntwVec3{0, deckY - 0.15, zSide * topSpanZ * 0.35}, opts.Lit)
	}

	// 4. Upper slewing gantry superstructure (rotates by -yaw).
	upperXF := mcrntwTranslate(0, deckY+0.84, 0).then(mcrntwRotY(yawRad))
	slewTopY := mcrntwAddSlewingUnit(b, upperXF, math.Min(4.8, topSpanZ*0.48))

	// Machinery house on the upper gantry deck.
	houseW := math.Min(5.4, topSpanX*0.62)
	houseD := math.Min(4.6, topSpanZ*0.52)
	houseH := 2.8
	b.slot(mcrntwMatAccent).addTransformedBox(upperXF, mcrntwVec3{-houseW * 0.12, slewTopY + houseH*0.5, 0}, mcrntwVec3{houseW, houseH, houseD})
	b.slot(mcrntwMatDarkSteel).addTransformedBox(upperXF, mcrntwVec3{-houseW * 0.12, slewTopY + houseH + 0.12, 0}, mcrntwVec3{houseW + 0.24, 0.24, houseD + 0.24})

	// Tall A-frame apex tower above the machinery house.
	apexH := math.Max(6.5, portalH*0.36)
	mastBaseW := math.Min(4.2, houseD*0.86)
	mcrntwAddCathead(b, upperXF, slewTopY+houseH, mastBaseW, apexH, 0.14, 0.085)

	// 5. Horizontal twin-girder / triangular lattice crane boom (+X waterside, -X backreach).
	boomY := slewTopY + 0.35
	boomW := math.Max(2.2, math.Min(3.8, mastBaseW*0.82))
	boomH := math.Max(1.8, boomW*0.72)
	fwdBays := mcrntwClampInt(int(math.Round(boomLen/2.8)), 6, 32)
	mcrntwAddTriangularJib(b, upperXF, mcrntwVec3{0, boomY, 0}, boomLen, boomW, boomH, fwdBays, 0.11, 0.068)

	// Backreach lattice counter-boom (-X) with counterweight concrete slabs.
	backBays := mcrntwClampInt(int(math.Round(backReach/2.6)), 3, 14)
	backXF := upperXF.then(mcrntwRotY(math.Pi))
	mcrntwAddTriangularJib(b, backXF, mcrntwVec3{0, boomY, 0}, backReach, boomW*0.92, boomH*0.85, backBays, 0.10, 0.062)

	// Concrete counterweight ballast slabs at backreach tail.
	slabCount := 4 + int(b.rng.nextUint64()%3)
	for i := 0; i < slabCount; i++ {
		sx := -backReach + 0.9 + float64(i)*0.72
		b.slot(mcrntwMatConcrete).addTransformedBox(upperXF, mcrntwVec3{sx, boomY + 0.95, 0}, mcrntwVec3{0.58, 1.9, boomW * 1.05})
	}

	// Forestay & backstay pendant cables from A-frame apex.
	apexTopY := slewTopY + houseH + apexH
	for _, side := range []float64{-1, 1} {
		b.slot(mcrntwMatCable).addBeam(
			upperXF.point(0, apexTopY, side*0.35),
			upperXF.point(boomLen*0.52, boomY+boomH, side*boomW*0.20),
			0.048, 6,
		)
		b.slot(mcrntwMatCable).addBeam(
			upperXF.point(0, apexTopY, side*0.35),
			upperXF.point(boomLen*0.88, boomY+boomH, side*boomW*0.20),
			0.052, 6,
		)
		b.slot(mcrntwMatCable).addBeam(
			upperXF.point(0, apexTopY, side*0.35),
			upperXF.point(-backReach*0.84, boomY+boomH*0.85, side*boomW*0.20),
			0.048, 6,
		)
	}

	// 6. Trolley with underslung glazed operator cab & container spreader beam.
	trolleyX := -backReach*0.45 + (boomLen*0.90+backReach*0.45)*opts.Trolley
	// Keep trolley clear of the central turntable column if right over x=0.
	if math.Abs(trolleyX) < 1.6 {
		if trolleyX >= 0 {
			trolleyX = 1.6
		} else {
			trolleyX = -1.6
		}
	}
	cabLocal := mcrntwVec3{trolleyX, boomY - 1.35, boomW*0.5 + 0.65}
	mcrntwAddOperatorCab(b, upperXF, cabLocal, 0.92, opts.Lit)

	spreaderDrop := math.Max(5.5, math.Min(deckY*0.64, 14.0))
	mcrntwAddTrolleyAndHook(b, upperXF, trolleyX, boomY, boomW, spreaderDrop, true)

	// 7. Aviation obstruction lights.
	mcrntwAddObstructionLight(b, upperXF.point(0, apexTopY+0.18, 0), opts.Lit)
	mcrntwAddObstructionLight(b, upperXF.point(boomLen, boomY+boomH+0.14, 0), opts.Lit)
	mcrntwAddObstructionLight(b, upperXF.point(-backReach, boomY+boomH*0.85+0.14, 0), opts.Lit)
}

// ============================================================================
// Shared Structural Sub-Assemblies
// ============================================================================

func mcrntwAddBallastBase(b *mcrntwBuilder, mastW float64, layers int) float64 {
	padW := math.Max(5.6, mastW*3.2)
	padH := 0.85
	// Reinforced concrete foundation slab.
	b.slot(mcrntwMatConcrete).addBox(mcrntwVec3{0, padH * 0.5, 0}, mcrntwVec3{padW, padH, padW})
	// Upper chamfered plinth.
	plinthH := 0.32
	b.slot(mcrntwMatConcrete).addBox(mcrntwVec3{0, padH + plinthH*0.5, 0}, mcrntwVec3{padW * 0.86, plinthH, padW * 0.86})

	baseY := padH + plinthH
	// Steel cruciform base outrigger beams.
	armLen := padW * 0.82
	b.slot(mcrntwMatDarkSteel).addBox(mcrntwVec3{0, baseY + 0.28, 0}, mcrntwVec3{armLen, 0.56, mastW * 0.44})
	b.slot(mcrntwMatDarkSteel).addBox(mcrntwVec3{0, baseY + 0.28, 0}, mcrntwVec3{mastW * 0.44, 0.56, armLen})

	// Diagonal base knee braces from outrigger tips into lower mast.
	for _, s := range [4][2]float64{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		p0 := mcrntwVec3{s[0] * armLen * 0.42, baseY + 0.46, s[1] * armLen * 0.42}
		p1 := mcrntwVec3{s[0] * mastW * 0.5, baseY + mastW*1.15, s[1] * mastW * 0.5}
		b.slot(mcrntwMatPrimary).addBeam(p0, p1, math.Max(0.08, mastW*0.042), 4)
	}

	// Stacked modular concrete ballast blocks in the 4 quadrants.
	blockW := (padW*0.76 - mastW*0.62) * 0.46
	blockH := 0.54
	offset := mastW*0.36 + blockW*0.52
	for layer := 0; layer < layers; layer++ {
		by := baseY + blockH*0.5 + float64(layer)*(blockH+0.04)
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				jitter := (b.rng.float64() - 0.5) * 0.03
				b.slot(mcrntwMatConcrete).addBox(
					mcrntwVec3{sx*offset + jitter, by, sz*offset - jitter},
					mcrntwVec3{blockW, blockH, blockW},
				)
			}
		}
	}

	// Steel mast anchor baseplate.
	b.slot(mcrntwMatDarkSteel).addBox(mcrntwVec3{0, baseY + 0.62, 0}, mcrntwVec3{mastW * 1.12, 0.16, mastW * 1.12})
	return baseY + 0.70
}

func mcrntwAddLatticeMast(b *mcrntwBuilder, base mcrntwVec3, width, height float64, bays int, chordR, braceR float64, withLadder bool) {
	hw := width * 0.5
	bayH := height / float64(bays)
	corners := [4][2]float64{{-hw, -hw}, {hw, -hw}, {hw, hw}, {-hw, hw}}

	// 4 vertical corner chords.
	for _, c := range corners {
		p0 := mcrntwVec3{base.X + c[0], base.Y, base.Z + c[1]}
		p1 := mcrntwVec3{base.X + c[0], base.Y + height, base.Z + c[1]}
		b.slot(mcrntwMatPrimary).addBeam(p0, p1, chordR, 4)
	}

	// Horizontal ledgers and alternating diagonal bracing on all 4 faces.
	for i := 0; i <= bays; i++ {
		y := base.Y + float64(i)*bayH
		for f := 0; f < 4; f++ {
			c0 := corners[f]
			c1 := corners[(f+1)%4]
			p0 := mcrntwVec3{base.X + c0[0], y, base.Z + c0[1]}
			p1 := mcrntwVec3{base.X + c1[0], y, base.Z + c1[1]}
			b.slot(mcrntwMatPrimary).addBeam(p0, p1, braceR*1.05, 4)
		}
		if i < bays {
			yNext := base.Y + float64(i+1)*bayH
			for f := 0; f < 4; f++ {
				c0 := corners[f]
				c1 := corners[(f+1)%4]
				if (i+f)%2 == 0 {
					b.slot(mcrntwMatPrimary).addBeam(
						mcrntwVec3{base.X + c0[0], y, base.Z + c0[1]},
						mcrntwVec3{base.X + c1[0], yNext, base.Z + c1[1]},
						braceR, 4,
					)
				} else {
					b.slot(mcrntwMatPrimary).addBeam(
						mcrntwVec3{base.X + c1[0], y, base.Z + c1[1]},
						mcrntwVec3{base.X + c0[0], yNext, base.Z + c0[1]},
						braceR, 4,
					)
				}
			}
			// Periodic internal rest platform grate.
			if i > 0 && i%4 == 0 {
				b.slot(mcrntwMatDarkSteel).addBox(mcrntwVec3{base.X, y, base.Z}, mcrntwVec3{width * 0.88, 0.06, width * 0.88})
			}
		}
	}

	// Internal climbing ladder rails & rungs.
	if withLadder {
		ladZ := base.Z - hw*0.42
		ladHalfW := 0.20
		for _, sx := range []float64{-1, 1} {
			b.slot(mcrntwMatDarkSteel).addBeam(
				mcrntwVec3{base.X + sx*ladHalfW, base.Y, ladZ},
				mcrntwVec3{base.X + sx*ladHalfW, base.Y + height, ladZ},
				0.024, 4,
			)
		}
		rungStep := 0.42
		rungs := int(height / rungStep)
		for r := 1; r < rungs; r++ {
			ry := base.Y + float64(r)*rungStep
			b.slot(mcrntwMatDarkSteel).addBeam(
				mcrntwVec3{base.X - ladHalfW, ry, ladZ},
				mcrntwVec3{base.X + ladHalfW, ry, ladZ},
				0.016, 4,
			)
		}
	}
}

func mcrntwAddClimbingCollar(b *mcrntwBuilder, centerY, mastW float64) {
	cw := mastW * 1.24
	ch := mastW * 1.15
	hw := cw * 0.5
	y0 := centerY - ch*0.5
	y1 := centerY + ch*0.5
	corners := [4][2]float64{{-hw, -hw}, {hw, -hw}, {hw, hw}, {-hw, hw}}
	for f := 0; f < 4; f++ {
		c0, c1 := corners[f], corners[(f+1)%4]
		b.slot(mcrntwMatAccent).addBeam(mcrntwVec3{c0[0], y0, c0[1]}, mcrntwVec3{c0[0], y1, c0[1]}, 0.065, 4)
		b.slot(mcrntwMatAccent).addBeam(mcrntwVec3{c0[0], y0, c0[1]}, mcrntwVec3{c1[0], y0, c1[1]}, 0.065, 4)
		b.slot(mcrntwMatAccent).addBeam(mcrntwVec3{c0[0], y1, c0[1]}, mcrntwVec3{c1[0], y1, c1[1]}, 0.065, 4)
	}
	// Hydraulic jacking cylinder on one side.
	b.slot(mcrntwMatDarkSteel).addCylinder(
		mcrntwVec3{hw + 0.18, y0 - 0.35, 0},
		mcrntwVec3{hw + 0.18, y1 + 0.35, 0},
		0.11, 0.11, 8,
	)
}

func mcrntwAddSlewingUnit(b *mcrntwBuilder, xf mcrntwTransform, mastW float64) float64 {
	ringR := mastW * 0.56
	ringH := 0.72
	// Lower transition adapter box.
	b.slot(mcrntwMatDarkSteel).addTransformedBox(xf, mcrntwVec3{0, 0.22, 0}, mcrntwVec3{mastW * 1.06, 0.44, mastW * 1.06})
	// Cylindrical geared slewing ring.
	b.slot(mcrntwMatDarkSteel).addCylinder(
		xf.point(0, 0.44, 0),
		xf.point(0, 0.44+ringH, 0),
		ringR, ringR, 16,
	)
	// Upper slewing turntable platform.
	platH := 0.48
	topY := 0.44 + ringH + platH
	b.slot(mcrntwMatAccent).addTransformedBox(xf, mcrntwVec3{0, 0.44 + ringH + platH*0.5, 0}, mcrntwVec3{mastW * 1.18, platH, mastW * 1.18})
	return topY
}

func mcrntwAddCathead(b *mcrntwBuilder, xf mcrntwTransform, baseY, mastW, height, chordR, braceR float64) {
	hw := mastW * 0.46
	tw := 0.28
	bot := [4]mcrntwVec3{
		{-hw, baseY, -hw},
		{hw, baseY, -hw},
		{hw, baseY, hw},
		{-hw, baseY, hw},
	}
	top := [4]mcrntwVec3{
		{-tw, baseY + height, -tw},
		{tw, baseY + height, -tw},
		{tw, baseY + height, tw},
		{-tw, baseY + height, tw},
	}
	for i := 0; i < 4; i++ {
		b.slot(mcrntwMatPrimary).addBeam(xf.pointV(bot[i]), xf.pointV(top[i]), chordR, 4)
		j := (i + 1) % 4
		midA := bot[i].lerp(top[i], 0.5)
		midB := bot[j].lerp(top[j], 0.5)
		b.slot(mcrntwMatPrimary).addBeam(xf.pointV(midA), xf.pointV(midB), braceR, 4)
		b.slot(mcrntwMatPrimary).addBeam(xf.pointV(bot[i]), xf.pointV(midB), braceR*0.85, 4)
		b.slot(mcrntwMatPrimary).addBeam(xf.pointV(midA), xf.pointV(top[j]), braceR*0.85, 4)
	}
	// Apex tie-rod anchor head plate.
	b.slot(mcrntwMatDarkSteel).addTransformedBox(xf, mcrntwVec3{0, baseY + height, 0}, mcrntwVec3{0.85, 0.36, 0.76})
}

func mcrntwAddLuffingAFrame(b *mcrntwBuilder, xf mcrntwTransform, baseY, mastW, height, chordR, braceR float64) {
	hw := mastW * 0.46
	apexX := -mastW * 0.30
	apexL := mcrntwVec3{apexX, baseY + height, -0.45}
	apexR := mcrntwVec3{apexX, baseY + height, 0.45}

	frontL := mcrntwVec3{hw, baseY, -hw}
	frontR := mcrntwVec3{hw, baseY, hw}
	rearL := mcrntwVec3{-hw * 1.15, baseY, -hw}
	rearR := mcrntwVec3{-hw * 1.15, baseY, hw}

	// 4 inclined A-frame legs.
	b.slot(mcrntwMatPrimary).addBeam(xf.pointV(frontL), xf.pointV(apexL), chordR*1.1, 4)
	b.slot(mcrntwMatPrimary).addBeam(xf.pointV(frontR), xf.pointV(apexR), chordR*1.1, 4)
	b.slot(mcrntwMatPrimary).addBeam(xf.pointV(rearL), xf.pointV(apexL), chordR*1.1, 4)
	b.slot(mcrntwMatPrimary).addBeam(xf.pointV(rearR), xf.pointV(apexR), chordR*1.1, 4)

	// Cross-ties and apex sheave axle.
	for _, frac := range []float64{0.35, 0.68} {
		fl := frontL.lerp(apexL, frac)
		fr := frontR.lerp(apexR, frac)
		rl := rearL.lerp(apexL, frac)
		rr := rearR.lerp(apexR, frac)
		b.slot(mcrntwMatPrimary).addBeam(xf.pointV(fl), xf.pointV(fr), braceR, 4)
		b.slot(mcrntwMatPrimary).addBeam(xf.pointV(rl), xf.pointV(rr), braceR, 4)
		b.slot(mcrntwMatPrimary).addBeam(xf.pointV(fl), xf.pointV(rl), braceR, 4)
		b.slot(mcrntwMatPrimary).addBeam(xf.pointV(fr), xf.pointV(rr), braceR, 4)
	}
	b.slot(mcrntwMatDarkSteel).addCylinder(xf.pointV(apexL), xf.pointV(apexR), 0.24, 0.24, 12)
}

func mcrntwAddTriangularJib(b *mcrntwBuilder, xf mcrntwTransform, origin mcrntwVec3, length, baseW, triH float64, bays int, chordR, braceR float64) {
	hw := baseW * 0.5
	bayLen := length / float64(bays)

	// 3 continuous longitudinal chords: lower-left, lower-right, upper-apex.
	b.slot(mcrntwMatPrimary).addBeam(
		xf.point(origin.X, origin.Y, origin.Z-hw),
		xf.point(origin.X+length, origin.Y, origin.Z-hw),
		chordR, 4,
	)
	b.slot(mcrntwMatPrimary).addBeam(
		xf.point(origin.X, origin.Y, origin.Z+hw),
		xf.point(origin.X+length, origin.Y, origin.Z+hw),
		chordR, 4,
	)
	b.slot(mcrntwMatPrimary).addBeam(
		xf.point(origin.X, origin.Y+triH, origin.Z),
		xf.point(origin.X+length, origin.Y+triH, origin.Z),
		chordR*1.05, 4,
	)

	// Transverse frames and triangulated web diagonals.
	for i := 0; i <= bays; i++ {
		x := origin.X + float64(i)*bayLen
		bl := mcrntwVec3{x, origin.Y, origin.Z - hw}
		br := mcrntwVec3{x, origin.Y, origin.Z + hw}
		ap := mcrntwVec3{x, origin.Y + triH, origin.Z}
		b.slot(mcrntwMatPrimary).addBeam(xf.pointV(bl), xf.pointV(br), braceR, 4)
		b.slot(mcrntwMatPrimary).addBeam(xf.pointV(bl), xf.pointV(ap), braceR*0.92, 4)
		b.slot(mcrntwMatPrimary).addBeam(xf.pointV(br), xf.pointV(ap), braceR*0.92, 4)

		if i < bays {
			xNext := origin.X + float64(i+1)*bayLen
			blN := mcrntwVec3{xNext, origin.Y, origin.Z - hw}
			brN := mcrntwVec3{xNext, origin.Y, origin.Z + hw}
			apN := mcrntwVec3{xNext, origin.Y + triH, origin.Z}
			if i%2 == 0 {
				b.slot(mcrntwMatPrimary).addBeam(xf.pointV(bl), xf.pointV(apN), braceR*0.86, 4)
				b.slot(mcrntwMatPrimary).addBeam(xf.pointV(br), xf.pointV(apN), braceR*0.86, 4)
				b.slot(mcrntwMatPrimary).addBeam(xf.pointV(bl), xf.pointV(brN), braceR*0.76, 4)
			} else {
				b.slot(mcrntwMatPrimary).addBeam(xf.pointV(ap), xf.pointV(blN), braceR*0.86, 4)
				b.slot(mcrntwMatPrimary).addBeam(xf.pointV(ap), xf.pointV(brN), braceR*0.86, 4)
				b.slot(mcrntwMatPrimary).addBeam(xf.pointV(br), xf.pointV(blN), braceR*0.76, 4)
			}
		}
	}
}

func mcrntwAddCounterJib(b *mcrntwBuilder, xf mcrntwTransform, baseY, mastW, counterLen, catH float64, slabCount int, chordR, braceR float64) {
	startX := -mastW * 0.45
	endX := startX - counterLen
	hw := mastW * 0.46
	cjH := math.Max(1.0, mastW*0.48)

	// 4 longitudinal chords for flat-deck counter-jib.
	for _, sz := range []float64{-hw, hw} {
		b.slot(mcrntwMatPrimary).addBeam(xf.point(startX, baseY, sz), xf.point(endX, baseY, sz), chordR, 4)
		b.slot(mcrntwMatPrimary).addBeam(xf.point(startX, baseY+cjH, sz), xf.point(endX, baseY+cjH, sz), chordR*0.85, 4)
	}

	bays := mcrntwClampInt(int(math.Round(counterLen/2.2)), 3, 12)
	bayLen := counterLen / float64(bays)
	for i := 0; i <= bays; i++ {
		x := startX - float64(i)*bayLen
		b.slot(mcrntwMatPrimary).addBeam(xf.point(x, baseY, -hw), xf.point(x, baseY, hw), braceR, 4)
		b.slot(mcrntwMatPrimary).addBeam(xf.point(x, baseY, -hw), xf.point(x, baseY+cjH, -hw), braceR, 4)
		b.slot(mcrntwMatPrimary).addBeam(xf.point(x, baseY, hw), xf.point(x, baseY+cjH, hw), braceR, 4)
		if i < bays {
			xN := startX - float64(i+1)*bayLen
			b.slot(mcrntwMatPrimary).addBeam(xf.point(x, baseY, -hw), xf.point(xN, baseY+cjH, -hw), braceR*0.85, 4)
			b.slot(mcrntwMatPrimary).addBeam(xf.point(x, baseY, hw), xf.point(xN, baseY+cjH, hw), braceR*0.85, 4)
		}
	}

	// Steel service walkway deck.
	b.slot(mcrntwMatDarkSteel).addTransformedBox(xf, mcrntwVec3{startX - counterLen*0.5, baseY + 0.06, 0}, mcrntwVec3{counterLen, 0.12, hw * 1.9})

	// Hoist winch drum & machinery housing.
	machX := startX - counterLen*0.36
	b.slot(mcrntwMatAccent).addTransformedBox(xf, mcrntwVec3{machX, baseY + 0.92, 0}, mcrntwVec3{2.4, 1.55, hw * 1.55})
	b.slot(mcrntwMatDarkSteel).addCylinder(
		xf.point(machX+0.95, baseY+0.88, -hw*0.62),
		xf.point(machX+0.95, baseY+0.88, hw*0.62),
		0.48, 0.48, 12,
	)

	// Vertical concrete counterweight slabs at tail of counter-jib.
	slabThick := 0.46
	slabGap := 0.09
	slabW := hw * 2.15
	slabH := math.Max(2.2, mastW*1.05)
	tailStart := endX + 0.55
	for i := 0; i < slabCount; i++ {
		sx := tailStart + float64(i)*(slabThick+slabGap)
		if sx > machX-1.6 {
			break
		}
		b.slot(mcrntwMatConcrete).addTransformedBox(xf, mcrntwVec3{sx, baseY + slabH*0.42, 0}, mcrntwVec3{slabThick, slabH, slabW})
	}

	// Rear pendant tie-rods from cathead apex to counter-jib tail.
	for _, side := range []float64{-1, 1} {
		b.slot(mcrntwMatCable).addBeam(
			xf.point(0, baseY+catH, side*0.26),
			xf.point(endX+0.4, baseY+cjH, side*hw*0.85),
			0.042, 6,
		)
	}
}

func mcrntwAddOperatorCab(b *mcrntwBuilder, xf mcrntwTransform, pos mcrntwVec3, scale float64, lit bool) {
	cw := 2.25 * scale
	ch := 2.35 * scale
	cd := 1.65 * scale

	// Cantilever mounting strut back toward mast/jib.
	b.slot(mcrntwMatDarkSteel).addTransformedBox(xf, mcrntwVec3{pos.X, pos.Y - ch*0.42, pos.Z - cd*0.62}, mcrntwVec3{cw * 0.72, 0.24 * scale, cd * 0.75})

	// Cab floor, roof, and rear bulkhead.
	b.slot(mcrntwMatAccent).addTransformedBox(xf, mcrntwVec3{pos.X, pos.Y - ch*0.46, pos.Z}, mcrntwVec3{cw, 0.18 * scale, cd})
	b.slot(mcrntwMatAccent).addTransformedBox(xf, mcrntwVec3{pos.X + 0.08*scale, pos.Y + ch*0.48, pos.Z}, mcrntwVec3{cw * 1.08, 0.16 * scale, cd * 1.06})
	b.slot(mcrntwMatAccent).addTransformedBox(xf, mcrntwVec3{pos.X - cw*0.46, pos.Y, pos.Z}, mcrntwVec3{0.16 * scale, ch * 0.88, cd * 0.96})

	// Lower waist sill panels.
	b.slot(mcrntwMatPrimary).addTransformedBox(xf, mcrntwVec3{pos.X + cw*0.46, pos.Y - ch*0.28, pos.Z}, mcrntwVec3{0.14 * scale, ch * 0.32, cd * 0.94})
	b.slot(mcrntwMatPrimary).addTransformedBox(xf, mcrntwVec3{pos.X, pos.Y - ch*0.28, pos.Z + cd*0.46}, mcrntwVec3{cw * 0.94, ch * 0.32, 0.14 * scale})
	b.slot(mcrntwMatPrimary).addTransformedBox(xf, mcrntwVec3{pos.X, pos.Y - ch*0.28, pos.Z - cd*0.46}, mcrntwVec3{cw * 0.94, ch * 0.32, 0.14 * scale})

	// Corner mullions.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.slot(mcrntwMatDarkSteel).addTransformedBox(xf,
				mcrntwVec3{pos.X + sx*cw*0.46, pos.Y + ch*0.04, pos.Z + sz*cd*0.46},
				mcrntwVec3{0.10 * scale, ch * 0.86, 0.10 * scale},
			)
		}
	}

	// Panoramic glazing (front, outer side, inner side).
	b.slot(mcrntwMatGlass).addTransformedBox(xf, mcrntwVec3{pos.X + cw*0.46, pos.Y + ch*0.14, pos.Z}, mcrntwVec3{0.06 * scale, ch * 0.56, cd * 0.86})
	b.slot(mcrntwMatGlass).addTransformedBox(xf, mcrntwVec3{pos.X + 0.04*scale, pos.Y + ch*0.14, pos.Z + cd*0.46}, mcrntwVec3{cw * 0.84, ch * 0.56, 0.06 * scale})
	b.slot(mcrntwMatGlass).addTransformedBox(xf, mcrntwVec3{pos.X + 0.04*scale, pos.Y + ch*0.14, pos.Z - cd*0.46}, mcrntwVec3{cw * 0.84, ch * 0.56, 0.06 * scale})

	// Interior operator seat & control desk silhouette.
	b.slot(mcrntwMatDarkSteel).addTransformedBox(xf, mcrntwVec3{pos.X + cw*0.12, pos.Y - ch*0.22, pos.Z}, mcrntwVec3{0.55 * scale, 0.55 * scale, 0.72 * scale})
	// Rear AC condenser box.
	b.slot(mcrntwMatDarkSteel).addTransformedBox(xf, mcrntwVec3{pos.X - cw*0.62, pos.Y + ch*0.16, pos.Z}, mcrntwVec3{0.36 * scale, 0.56 * scale, 0.68 * scale})

	// Under-cab work floodlight.
	mcrntwAddFloodlightPod(b, xf, mcrntwVec3{pos.X + cw*0.36, pos.Y - ch*0.58, pos.Z}, lit)
}

func mcrntwAddTrolleyAndHook(b *mcrntwBuilder, xf mcrntwTransform, trolleyX, jibBottomY, jibBaseW, hookDrop float64, isSpreader bool) {
	// Rolling steel trolley carriage riding on the lower jib chords.
	tw := 1.65
	td := jibBaseW * 1.12
	b.slot(mcrntwMatDarkSteel).addTransformedBox(xf, mcrntwVec3{trolleyX, jibBottomY - 0.18, 0}, mcrntwVec3{tw, 0.34, td})
	// 4 flanged trolley rollers.
	for _, sx := range []float64{-0.55, 0.55} {
		for _, sz := range []float64{-jibBaseW * 0.5, jibBaseW * 0.5} {
			b.slot(mcrntwMatAccent).addCylinder(
				xf.point(trolleyX+sx, jibBottomY-0.02, sz-0.10),
				xf.point(trolleyX+sx, jibBottomY-0.02, sz+0.10),
				0.14, 0.14, 10,
			)
		}
	}

	topWorld := xf.point(trolleyX, jibBottomY-0.34, 0)
	if isSpreader {
		// 4-point container spreader beam with hazard stripes & twist-lock corners.
		spW := 1.85
		spL := 4.40
		spCenter := mcrntwVec3{topWorld.X, topWorld.Y - hookDrop, topWorld.Z}
		spXF := mcrntwTranslate(spCenter.X, spCenter.Y, spCenter.Z).then(mcrntwRotY(math.Atan2(xf.right[2], xf.right[0])))

		for _, sx := range []float64{-spL * 0.38, spL * 0.38} {
			for _, sz := range []float64{-spW * 0.38, spW * 0.38} {
				pTop := xf.point(trolleyX+sx*0.18, jibBottomY-0.34, sz*0.35)
				pBot := spXF.point(sx, 0.28, sz)
				b.slot(mcrntwMatCable).addBeam(pTop, pBot, 0.028, 6)
			}
		}
		b.slot(mcrntwMatHazardYellow).addTransformedBox(spXF, mcrntwVec3{0, 0, 0}, mcrntwVec3{spL, 0.42, spW})
		b.slot(mcrntwMatHazardBlack).addTransformedBox(spXF, mcrntwVec3{-spL * 0.30, 0, 0}, mcrntwVec3{0.48, 0.44, spW + 0.04})
		b.slot(mcrntwMatHazardBlack).addTransformedBox(spXF, mcrntwVec3{spL * 0.30, 0, 0}, mcrntwVec3{0.48, 0.44, spW + 0.04})
		// Twist-lock corner castings.
		for _, sx := range []float64{-spL * 0.46, spL * 0.46} {
			for _, sz := range []float64{-spW * 0.46, spW * 0.46} {
				b.slot(mcrntwMatDarkSteel).addTransformedBox(spXF, mcrntwVec3{sx, -0.32, sz}, mcrntwVec3{0.28, 0.28, 0.28})
			}
		}
		return
	}

	mcrntwAddVerticalHookBlock(b, topWorld, hookDrop, 1.0)
}

func mcrntwAddVerticalHookBlock(b *mcrntwBuilder, topWorld mcrntwVec3, hookDrop, scale float64) {
	blockY := topWorld.Y - hookDrop
	if blockY < 1.8 {
		blockY = 1.8
	}
	// Twin vertical hoist wire ropes.
	ropeSpan := 0.22 * scale
	b.slot(mcrntwMatCable).addBeam(
		mcrntwVec3{topWorld.X - ropeSpan, topWorld.Y, topWorld.Z},
		mcrntwVec3{topWorld.X - ropeSpan, blockY + 0.38*scale, topWorld.Z},
		0.026*scale, 6,
	)
	b.slot(mcrntwMatCable).addBeam(
		mcrntwVec3{topWorld.X + ropeSpan, topWorld.Y, topWorld.Z},
		mcrntwVec3{topWorld.X + ropeSpan, blockY + 0.38*scale, topWorld.Z},
		0.026*scale, 6,
	)

	// Striped hazard-yellow/black sheave housing.
	bw := 0.72 * scale
	bh := 0.88 * scale
	bd := 0.38 * scale
	b.slot(mcrntwMatHazardYellow).addBox(mcrntwVec3{topWorld.X, blockY, topWorld.Z}, mcrntwVec3{bw, bh, bd})
	b.slot(mcrntwMatHazardBlack).addBox(mcrntwVec3{topWorld.X, blockY + bh*0.22, topWorld.Z}, mcrntwVec3{bw + 0.02, bh * 0.18, bd + 0.02})
	b.slot(mcrntwMatHazardBlack).addBox(mcrntwVec3{topWorld.X, blockY - bh*0.22, topWorld.Z}, mcrntwVec3{bw + 0.02, bh * 0.18, bd + 0.02})

	// Forged steel swivel shank and curved C-hook.
	shankTop := mcrntwVec3{topWorld.X, blockY - bh*0.5, topWorld.Z}
	shankBot := mcrntwVec3{topWorld.X, blockY - bh*0.5 - 0.36*scale, topWorld.Z}
	b.slot(mcrntwMatDarkSteel).addCylinder(shankTop, shankBot, 0.08*scale, 0.08*scale, 8)

	hookPts := []mcrntwVec3{
		shankBot,
		{topWorld.X + 0.24*scale, shankBot.Y - 0.22*scale, topWorld.Z},
		{topWorld.X + 0.20*scale, shankBot.Y - 0.56*scale, topWorld.Z},
		{topWorld.X - 0.06*scale, shankBot.Y - 0.70*scale, topWorld.Z},
		{topWorld.X - 0.28*scale, shankBot.Y - 0.52*scale, topWorld.Z},
		{topWorld.X - 0.22*scale, shankBot.Y - 0.28*scale, topWorld.Z},
	}
	for i := 0; i+1 < len(hookPts); i++ {
		b.slot(mcrntwMatDarkSteel).addBeam(hookPts[i], hookPts[i+1], 0.075*scale, 6)
	}
}

func mcrntwAddObstructionLight(b *mcrntwBuilder, basePos mcrntwVec3, lit bool) {
	stalkTop := basePos.add(mcrntwVec3{0, 0.42, 0})
	b.slot(mcrntwMatDarkSteel).addCylinder(basePos, stalkTop, 0.045, 0.045, 8)
	b.slot(mcrntwMatDarkSteel).addCylinder(stalkTop, stalkTop.add(mcrntwVec3{0, 0.10, 0}), 0.14, 0.11, 10)
	if lit {
		b.slot(mcrntwMatBeacon).addSphere(stalkTop.add(mcrntwVec3{0, 0.22, 0}), 0.16, 6, 10)
	} else {
		b.slot(mcrntwMatDarkSteel).addSphere(stalkTop.add(mcrntwVec3{0, 0.22, 0}), 0.15, 6, 10)
	}
}

func mcrntwAddFloodlightPod(b *mcrntwBuilder, xf mcrntwTransform, localPos mcrntwVec3, lit bool) {
	b.slot(mcrntwMatDarkSteel).addTransformedBox(xf, localPos, mcrntwVec3{0.44, 0.20, 0.52})
	if lit {
		b.slot(mcrntwMatFloodlight).addTransformedBox(xf, localPos.add(mcrntwVec3{0, -0.11, 0}), mcrntwVec3{0.36, 0.06, 0.44})
	}
}

// ============================================================================
// Math, Rigid Transforms & Procedural Geometry Accumulator
// ============================================================================

type mcrntwVec3 struct {
	X, Y, Z float64
}

func (v mcrntwVec3) add(o mcrntwVec3) mcrntwVec3 {
	return mcrntwVec3{v.X + o.X, v.Y + o.Y, v.Z + o.Z}
}

func (v mcrntwVec3) sub(o mcrntwVec3) mcrntwVec3 {
	return mcrntwVec3{v.X - o.X, v.Y - o.Y, v.Z - o.Z}
}

func (v mcrntwVec3) scale(s float64) mcrntwVec3 {
	return mcrntwVec3{v.X * s, v.Y * s, v.Z * s}
}

func (v mcrntwVec3) lerp(o mcrntwVec3, t float64) mcrntwVec3 {
	return mcrntwVec3{
		v.X + (o.X-v.X)*t,
		v.Y + (o.Y-v.Y)*t,
		v.Z + (o.Z-v.Z)*t,
	}
}

func (v mcrntwVec3) cross(o mcrntwVec3) mcrntwVec3 {
	return mcrntwVec3{
		v.Y*o.Z - v.Z*o.Y,
		v.Z*o.X - v.X*o.Z,
		v.X*o.Y - v.Y*o.X,
	}
}

func (v mcrntwVec3) length() float64 {
	return math.Sqrt(v.X*v.X + v.Y*v.Y + v.Z*v.Z)
}

func (v mcrntwVec3) normalize() mcrntwVec3 {
	l := v.length()
	if l < 1e-12 {
		return mcrntwVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

type mcrntwTransform struct {
	pos   [3]float64
	right [3]float64
	up    [3]float64
	fwd   [3]float64
}

func mcrntwIdentity() mcrntwTransform {
	return mcrntwTransform{
		right: [3]float64{1, 0, 0},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func mcrntwTranslate(x, y, z float64) mcrntwTransform {
	t := mcrntwIdentity()
	t.pos = [3]float64{x, y, z}
	return t
}

func mcrntwRotY(rad float64) mcrntwTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcrntwTransform{
		right: [3]float64{c, 0, -s},
		up:    [3]float64{0, 1, 0},
		fwd:   [3]float64{s, 0, c},
	}
}

func mcrntwRotZ(rad float64) mcrntwTransform {
	c, s := math.Cos(rad), math.Sin(rad)
	return mcrntwTransform{
		right: [3]float64{c, s, 0},
		up:    [3]float64{-s, c, 0},
		fwd:   [3]float64{0, 0, 1},
	}
}

func (t mcrntwTransform) vec(x, y, z float64) [3]float64 {
	return [3]float64{
		t.right[0]*x + t.up[0]*y + t.fwd[0]*z,
		t.right[1]*x + t.up[1]*y + t.fwd[1]*z,
		t.right[2]*x + t.up[2]*y + t.fwd[2]*z,
	}
}

func (t mcrntwTransform) point3(x, y, z float64) [3]float64 {
	v := t.vec(x, y, z)
	return [3]float64{t.pos[0] + v[0], t.pos[1] + v[1], t.pos[2] + v[2]}
}

func (t mcrntwTransform) point(x, y, z float64) mcrntwVec3 {
	p := t.point3(x, y, z)
	return mcrntwVec3{p[0], p[1], p[2]}
}

func (t mcrntwTransform) pointV(v mcrntwVec3) mcrntwVec3 {
	return t.point(v.X, v.Y, v.Z)
}

func (t mcrntwTransform) normal(x, y, z float64) mcrntwVec3 {
	v := t.vec(x, y, z)
	return mcrntwVec3{v[0], v[1], v[2]}.normalize()
}

func (t mcrntwTransform) then(local mcrntwTransform) mcrntwTransform {
	return mcrntwTransform{
		pos:   t.point3(local.pos[0], local.pos[1], local.pos[2]),
		right: t.vec(local.right[0], local.right[1], local.right[2]),
		up:    t.vec(local.up[0], local.up[1], local.up[2]),
		fwd:   t.vec(local.fwd[0], local.fwd[1], local.fwd[2]),
	}
}

type mcrntwSubmesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (m *mcrntwSubmesh) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: m.pos,
		Normals:   m.nrm,
		UVs:       m.uv,
		Indices:   authorwinding.WithArea(m.pos, m.idx),
	})
}

func (m *mcrntwSubmesh) addVertex(p, n mcrntwVec3, u, v float64) uint32 {
	nn := n.normalize()
	id := uint32(len(m.pos))
	m.pos = append(m.pos, math3d.Vec3{X: float32(p.X), Y: float32(p.Y), Z: float32(p.Z)})
	m.nrm = append(m.nrm, math3d.Vec3{X: float32(nn.X), Y: float32(nn.Y), Z: float32(nn.Z)})
	m.uv = append(m.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (m *mcrntwSubmesh) addTri(a, b, c mcrntwVec3, ua, va, ub, vb, uc, vc float64) {
	n := b.sub(a).cross(c.sub(a)).normalize()
	i0 := m.addVertex(a, n, ua, va)
	i1 := m.addVertex(b, n, ub, vb)
	i2 := m.addVertex(c, n, uc, vc)
	m.idx = append(m.idx, i0, i1, i2)
}

func (m *mcrntwSubmesh) addQuad(a, b, c, d, n mcrntwVec3) {
	i0 := m.addVertex(a, n, 0, 0)
	i1 := m.addVertex(b, n, 1, 0)
	i2 := m.addVertex(c, n, 1, 1)
	i3 := m.addVertex(d, n, 0, 1)
	m.idx = append(m.idx, i0, i1, i2, i0, i2, i3)
}

func (m *mcrntwSubmesh) addBox(center, size mcrntwVec3) {
	m.addTransformedBox(mcrntwIdentity(), center, size)
}

func (m *mcrntwSubmesh) addTransformedBox(xf mcrntwTransform, center, size mcrntwVec3) {
	hx, hy, hz := size.X*0.5, size.Y*0.5, size.Z*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	cx, cy, cz := center.X, center.Y, center.Z
	p := func(dx, dy, dz float64) mcrntwVec3 {
		return xf.point(cx+dx, cy+dy, cz+dz)
	}
	// +X
	m.addQuad(p(hx, -hy, hz), p(hx, -hy, -hz), p(hx, hy, -hz), p(hx, hy, hz), xf.normal(1, 0, 0))
	// -X
	m.addQuad(p(-hx, -hy, -hz), p(-hx, -hy, hz), p(-hx, hy, hz), p(-hx, hy, -hz), xf.normal(-1, 0, 0))
	// +Y
	m.addQuad(p(-hx, hy, hz), p(hx, hy, hz), p(hx, hy, -hz), p(-hx, hy, -hz), xf.normal(0, 1, 0))
	// -Y
	m.addQuad(p(-hx, -hy, -hz), p(hx, -hy, -hz), p(hx, -hy, hz), p(-hx, -hy, hz), xf.normal(0, -1, 0))
	// +Z
	m.addQuad(p(-hx, -hy, hz), p(hx, -hy, hz), p(hx, hy, hz), p(-hx, hy, hz), xf.normal(0, 0, 1))
	// -Z
	m.addQuad(p(hx, -hy, -hz), p(-hx, -hy, -hz), p(-hx, hy, -hz), p(hx, hy, -hz), xf.normal(0, 0, -1))
}

func (m *mcrntwSubmesh) addBeam(p0, p1 mcrntwVec3, radius float64, segs int) {
	m.addCylinder(p0, p1, radius, radius, segs)
}

func (m *mcrntwSubmesh) addCylinder(p0, p1 mcrntwVec3, r0, r1 float64, segs int) {
	axis := p1.sub(p0)
	length := axis.length()
	if length <= 1e-6 || (r0 <= 1e-6 && r1 <= 1e-6) || segs < 3 {
		return
	}
	dir := axis.scale(1.0 / length)
	up := mcrntwVec3{0, 1, 0}
	if math.Abs(dir.Y) > 0.92 {
		up = mcrntwVec3{1, 0, 0}
	}
	uAxis := up.cross(dir).normalize()
	vAxis := dir.cross(uAxis).normalize()

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		n0 := uAxis.scale(math.Cos(a0)).add(vAxis.scale(math.Sin(a0)))
		n1 := uAxis.scale(math.Cos(a1)).add(vAxis.scale(math.Sin(a1)))

		q00 := p0.add(n0.scale(r0))
		q10 := p0.add(n1.scale(r0))
		q11 := p1.add(n1.scale(r1))
		q01 := p1.add(n0.scale(r1))

		i0 := m.addVertex(q00, n0, u0, 0)
		i1 := m.addVertex(q10, n1, u1, 0)
		i2 := m.addVertex(q11, n1, u1, 1)
		i3 := m.addVertex(q01, n0, u0, 1)
		m.idx = append(m.idx, i0, i1, i2, i0, i2, i3)

		if r1 > 1e-6 {
			m.addTri(p1, q01, q11, 0.5, 0.5, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0), 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		}
		if r0 > 1e-6 {
			m.addTri(p0, q10, q00, 0.5, 0.5, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1), 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
		}
	}
}

func (m *mcrntwSubmesh) addSphere(center mcrntwVec3, radius float64, stacks, slices int) {
	if radius <= 1e-6 || stacks < 3 || slices < 4 {
		return
	}
	for j := 0; j < stacks; j++ {
		phi0 := -math.Pi*0.5 + math.Pi*float64(j)/float64(stacks)
		phi1 := -math.Pi*0.5 + math.Pi*float64(j+1)/float64(stacks)
		v0 := float64(j) / float64(stacks)
		v1 := float64(j+1) / float64(stacks)

		for i := 0; i < slices; i++ {
			t0 := 2 * math.Pi * float64(i) / float64(slices)
			t1 := 2 * math.Pi * float64(i+1) / float64(slices)
			u0 := float64(i) / float64(slices)
			u1 := float64(i+1) / float64(slices)

			pt := func(phi, theta float64) (mcrntwVec3, mcrntwVec3) {
				cp, sp := math.Cos(phi), math.Sin(phi)
				ct, st := math.Cos(theta), math.Sin(theta)
				n := mcrntwVec3{cp * ct, sp, cp * st}
				return center.add(n.scale(radius)), n
			}
			p00, n00 := pt(phi0, t0)
			p10, n10 := pt(phi0, t1)
			p11, n11 := pt(phi1, t1)
			p01, n01 := pt(phi1, t0)

			i0 := m.addVertex(p00, n00, u0, v0)
			i1 := m.addVertex(p10, n10, u1, v0)
			i2 := m.addVertex(p11, n11, u1, v1)
			i3 := m.addVertex(p01, n01, u0, v1)
			m.idx = append(m.idx, i0, i2, i1, i0, i3, i2)
		}
	}
}

type mcrntwBuilder struct {
	slots [mcrntwMatCount]*mcrntwSubmesh
	rng   *mcrntwRNG
}

func mcrntwNewBuilder(seed int64) *mcrntwBuilder {
	b := &mcrntwBuilder{rng: mcrntwNewRNG(seed)}
	for i := mcrntwMatSlot(0); i < mcrntwMatCount; i++ {
		b.slots[i] = &mcrntwSubmesh{}
	}
	return b
}

func (b *mcrntwBuilder) slot(s mcrntwMatSlot) *mcrntwSubmesh {
	return b.slots[s]
}

func (b *mcrntwBuilder) ground() {
	minY := math.Inf(1)
	for _, sm := range b.slots {
		for _, p := range sm.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-7 {
		return
	}
	shiftY := float32(-minY)
	for _, sm := range b.slots {
		for i := range sm.pos {
			sm.pos[i].Y += shiftY
		}
	}
}

// ============================================================================
// Deterministic PRNG, Color & IO Helpers
// ============================================================================

type mcrntwRNG struct {
	state uint64
}

func mcrntwNewRNG(seed int64) *mcrntwRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcrntwRNG{state: s}
}

func (r *mcrntwRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcrntwRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mcrntwRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mcrntwSRGBToLinear(float64(r) / 255.0),
		mcrntwSRGBToLinear(float64(g) / 255.0),
		mcrntwSRGBToLinear(float64(b) / 255.0),
	}
}

func mcrntwSRGBToLinear(c float64) float64 {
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

func mcrntwClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mcrntwIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcrntwCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcrntwCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcrntwCleanZero(v[0]), mcrntwCleanZero(v[1]), mcrntwCleanZero(v[2])}
}

func mcrntwWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcrane-*.tmp")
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
