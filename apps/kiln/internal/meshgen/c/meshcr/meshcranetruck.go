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
	mcrntDefaultStyle      = "mobile"
	mcrntDefaultElev       = 38.0
	mcrntDefaultSlew       = 0.0
	mcrntDefaultOutriggers = true
	mcrntDefaultLit        = true
	mcrntDefaultSeed       = int64(1)
	mcrntMinElev           = 10.0
	mcrntMaxElev           = 75.0
	mcrntMinSlew           = -180.0
	mcrntMaxSlew           = 180.0
)

var MeshcranetruckCommand = &clikit.Command{
	Name:    "meshcranetruck",
	Summary: "Generate procedural mobile hydraulic crane truck, utility bucket cherry-picker truck, and heavy wrecker tow crane GLBs (mobile, utility, wrecker), and all-terrain telescopic boom crane GLBs (all-terrain)",
	Define:  mcrntDefine,
}

type mcrntOptions struct {
	Style      string
	Width      float64
	Depth      float64
	Height     float64
	Elev       float64
	Slew       float64
	Outriggers bool
	Lit        bool
	Seed       int64
}

type mcrntReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Elev        float64    `json:"elev"`
	Slew        float64    `json:"slew"`
	Outriggers  bool       `json:"outriggers"`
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

type mcrntResult struct {
	clikit.Result
	mcrntReport
}

func mcrntDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath    string
		style      string
		width      float64
		depth      float64
		height     float64
		elev       float64
		slew       float64
		outriggers bool
		lit        bool
		seed       int64
		asJSON     bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcrntDefaultStyle, "crane truck `style`: mobile, utility, or wrecker, or all-terrain for the all-terrain telescopic boom crane, which defaults to a 20 degree -yaw, takes -width, -depth and -height in 1..200 and rejects -elev and -outriggers; wrecker is a heavy recovery crane, and kiln gen mesh towtruck makes trucks that tow cars")
	fs.Float64Var(&width, "width", 0, "overall chassis `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall truck `depth` (length) in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall cab/chassis reference `height` in meters (0 uses style default)")
	fs.Float64Var(&elev, "elev", mcrntDefaultElev, "boom elevation `angle` in degrees (10..75)")
	fs.Float64Var(&slew, "yaw", mcrntDefaultSlew, "turret slewing `angle` in degrees (-180..180)")
	fs.BoolVar(&outriggers, "outriggers", mcrntDefaultOutriggers, "extend stabilizing outrigger legs and ground pads")
	fs.BoolVar(&lit, "lit", mcrntDefaultLit, "enable glowing headlights and amber warning beacons")
	fs.Int64Var(&seed, "seed", mcrntDefaultSeed, "deterministic PRNG `seed` for panel and wheel micro-detail")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cranetruck takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cranetruck needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if style == "all-terrain" {
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			return mcrnbRun(a, set, []string{"elev", "outriggers"}, mcrnbArgs{
				command: "meshcranetruck", style: style, width: width, depth: depth, height: height,
				yaw: slew, yawFlag: "yaw", lit: lit, seed: seed, out: outPath, asJSON: asJSON,
			})
		}
		if !mcrntValidStyle(style) {
			return clikit.Usagef("-style must be mobile, utility, wrecker, or all-terrain, got %q", style)
		}

		if !mcrntIsFinite(width) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if !mcrntIsFinite(depth) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if !mcrntIsFinite(height) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if !mcrntIsFinite(elev) || elev < mcrntMinElev || elev > mcrntMaxElev {
			return clikit.Usagef("-elev must be finite and in [%.0f, %.0f], got %v", mcrntMinElev, mcrntMaxElev, elev)
		}
		if !mcrntIsFinite(slew) || slew < mcrntMinSlew || slew > mcrntMaxSlew {
			return clikit.Usagef("-yaw must be finite and in [%.0f, %.0f], got %v", mcrntMinSlew, mcrntMaxSlew, slew)
		}

		opts := mcrntOptions{
			Style:      style,
			Width:      width,
			Depth:      depth,
			Height:     height,
			Elev:       elev,
			Slew:       slew,
			Outriggers: outriggers,
			Lit:        lit,
			Seed:       seed,
		}

		rep, err := mcrntWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrntResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcranetruck"},
			mcrntReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, elev=%.1f, slew=%.1f, outriggers=%t, lit=%t, submeshes=%d, verts=%d, tris=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Elev, rep.Slew, rep.Outriggers, rep.Lit, rep.Submeshes, rep.Vertices, rep.Triangles)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mcrntValidStyle(style string) bool {
	switch style {
	case "mobile", "utility", "wrecker":
		return true
	default:
		return false
	}
}

func mcrntDefaultDims(style string) (width, depth, height float64) {
	switch style {
	case "utility":
		return 2.45, 7.60, 3.20
	case "wrecker":
		return 2.65, 9.40, 3.40
	default: // mobile
		return 2.85, 10.80, 3.60
	}
}

// ============================================================================
// Material Slots & PBR Palette
// ============================================================================

type mcrntMatSlot int

const (
	mcrntMatBody mcrntMatSlot = iota
	mcrntMatAccent
	mcrntMatChassis
	mcrntMatHazardYellow
	mcrntMatHazardBlack
	mcrntMatChrome
	mcrntMatRubber
	mcrntMatGlass
	mcrntMatHeadlight
	mcrntMatBeacon
	mcrntMatFiberglass
	mcrntMatCount
)

func mcrntBuildMaterials(style string, lit bool) [mcrntMatCount]scenemodel.Material {
	var bodyCol, accentCol [3]float64
	var bodyMetal, bodyRough float32
	switch style {
	case "utility":
		bodyCol = mcrntRGB(0xe6, 0xea, 0xee)   // municipal white-silver
		accentCol = mcrntRGB(0xe6, 0x94, 0x10) // utility safety amber-orange
		bodyMetal, bodyRough = 0.14, 0.34
	case "wrecker":
		bodyCol = mcrntRGB(0xc8, 0x28, 0x1c)   // heavy recovery crimson-red
		accentCol = mcrntRGB(0x26, 0x2b, 0x33) // dark metallic charcoal trim
		bodyMetal, bodyRough = 0.28, 0.30
	default: // mobile
		bodyCol = mcrntRGB(0xea, 0xaa, 0x0e)   // heavy crane safety yellow
		accentCol = mcrntRGB(0xd9, 0x5c, 0x10) // safety orange trim
		bodyMetal, bodyRough = 0.20, 0.36
	}

	chassisCol := mcrntRGB(0x20, 0x25, 0x2d)
	hazardYellowCol := mcrntRGB(0xf2, 0xc0, 0x0c)
	hazardBlackCol := mcrntRGB(0x14, 0x17, 0x1c)
	chromeCol := mcrntRGB(0xd8, 0xe0, 0xe8)
	rubberCol := mcrntRGB(0x16, 0x18, 0x1c)
	glassCol := mcrntRGB(0x1d, 0x33, 0x47)
	fiberglassCol := mcrntRGB(0xed, 0xeb, 0xe2)

	headlightCol := mcrntRGB(0xc6, 0xd0, 0xd8)
	headlightEmissive := math3d.Vec3{}
	beaconCol := mcrntRGB(0x9a, 0x52, 0x08)
	beaconEmissive := math3d.Vec3{}
	if lit {
		headlightCol = mcrntRGB(0xff, 0xf8, 0xe6)
		headlightEmissive = math3d.Vec3{
			X: float32(headlightCol[0] * 2.2),
			Y: float32(headlightCol[1] * 2.2),
			Z: float32(headlightCol[2] * 2.2),
		}
		beaconCol = mcrntRGB(0xff, 0x9c, 0x0a)
		beaconEmissive = math3d.Vec3{
			X: float32(beaconCol[0] * 2.6),
			Y: float32(beaconCol[1] * 2.6),
			Z: float32(beaconCol[2] * 2.6),
		}
	}

	return [mcrntMatCount]scenemodel.Material{
		mcrntMatBody: {
			Name:      "cranetruck_body",
			BaseColor: math3d.Vec4{X: float32(bodyCol[0]), Y: float32(bodyCol[1]), Z: float32(bodyCol[2]), W: 1},
			Metallic:  bodyMetal,
			Roughness: bodyRough,
		},
		mcrntMatAccent: {
			Name:      "cranetruck_accent",
			BaseColor: math3d.Vec4{X: float32(accentCol[0]), Y: float32(accentCol[1]), Z: float32(accentCol[2]), W: 1},
			Metallic:  0.24,
			Roughness: 0.38,
		},
		mcrntMatChassis: {
			Name:      "cranetruck_chassis",
			BaseColor: math3d.Vec4{X: float32(chassisCol[0]), Y: float32(chassisCol[1]), Z: float32(chassisCol[2]), W: 1},
			Metallic:  0.68,
			Roughness: 0.46,
		},
		mcrntMatHazardYellow: {
			Name:      "cranetruck_hazard_yellow",
			BaseColor: math3d.Vec4{X: float32(hazardYellowCol[0]), Y: float32(hazardYellowCol[1]), Z: float32(hazardYellowCol[2]), W: 1},
			Metallic:  0.12,
			Roughness: 0.42,
		},
		mcrntMatHazardBlack: {
			Name:      "cranetruck_hazard_black",
			BaseColor: math3d.Vec4{X: float32(hazardBlackCol[0]), Y: float32(hazardBlackCol[1]), Z: float32(hazardBlackCol[2]), W: 1},
			Metallic:  0.10,
			Roughness: 0.62,
		},
		mcrntMatChrome: {
			Name:      "cranetruck_chrome",
			BaseColor: math3d.Vec4{X: float32(chromeCol[0]), Y: float32(chromeCol[1]), Z: float32(chromeCol[2]), W: 1},
			Metallic:  0.94,
			Roughness: 0.14,
		},
		mcrntMatRubber: {
			Name:      "cranetruck_rubber",
			BaseColor: math3d.Vec4{X: float32(rubberCol[0]), Y: float32(rubberCol[1]), Z: float32(rubberCol[2]), W: 1},
			Metallic:  0.04,
			Roughness: 0.86,
		},
		mcrntMatGlass: {
			Name:      "cranetruck_glass",
			BaseColor: math3d.Vec4{X: float32(glassCol[0]), Y: float32(glassCol[1]), Z: float32(glassCol[2]), W: 0.72},
			Metallic:  0.16,
			Roughness: 0.08,
			AlphaMode: render3d.AlphaBlend,
		},
		mcrntMatHeadlight: {
			Name:      "cranetruck_headlight",
			BaseColor: math3d.Vec4{X: float32(headlightCol[0]), Y: float32(headlightCol[1]), Z: float32(headlightCol[2]), W: 1},
			Emissive:  headlightEmissive,
			Metallic:  0.10,
			Roughness: 0.18,
		},
		mcrntMatBeacon: {
			Name:      "cranetruck_beacon",
			BaseColor: math3d.Vec4{X: float32(beaconCol[0]), Y: float32(beaconCol[1]), Z: float32(beaconCol[2]), W: 1},
			Emissive:  beaconEmissive,
			Metallic:  0.08,
			Roughness: 0.20,
		},
		mcrntMatFiberglass: {
			Name:      "cranetruck_fiberglass",
			BaseColor: math3d.Vec4{X: float32(fiberglassCol[0]), Y: float32(fiberglassCol[1]), Z: float32(fiberglassCol[2]), W: 1},
			Metallic:  0.05,
			Roughness: 0.44,
		},
	}
}

// ============================================================================
// Builder Entrypoint & GLB Export
// ============================================================================

func mcrntBuildCraneTruck(opts mcrntOptions) (*scenemodel.Built, mcrntReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mcrntDefaultStyle
	}
	if !mcrntValidStyle(style) {
		return nil, mcrntReport{}, fmt.Errorf("gen mesh cranetruck: invalid style %q", style)
	}
	if !mcrntIsFinite(opts.Width) || opts.Width < 0 {
		return nil, mcrntReport{}, fmt.Errorf("gen mesh cranetruck: width must be finite and >= 0, got %v", opts.Width)
	}
	if !mcrntIsFinite(opts.Depth) || opts.Depth < 0 {
		return nil, mcrntReport{}, fmt.Errorf("gen mesh cranetruck: depth must be finite and >= 0, got %v", opts.Depth)
	}
	if !mcrntIsFinite(opts.Height) || opts.Height < 0 {
		return nil, mcrntReport{}, fmt.Errorf("gen mesh cranetruck: height must be finite and >= 0, got %v", opts.Height)
	}
	if !mcrntIsFinite(opts.Elev) || opts.Elev < mcrntMinElev || opts.Elev > mcrntMaxElev {
		return nil, mcrntReport{}, fmt.Errorf("gen mesh cranetruck: elev must be finite and in [%.0f, %.0f], got %v", mcrntMinElev, mcrntMaxElev, opts.Elev)
	}
	if !mcrntIsFinite(opts.Slew) || opts.Slew < mcrntMinSlew || opts.Slew > mcrntMaxSlew {
		return nil, mcrntReport{}, fmt.Errorf("gen mesh cranetruck: slew must be finite and in [%.0f, %.0f], got %v", mcrntMinSlew, mcrntMaxSlew, opts.Slew)
	}

	defW, defD, defH := mcrntDefaultDims(style)
	w, d, h := opts.Width, opts.Depth, opts.Height
	if w == 0 {
		w = defW
	}
	if d == 0 {
		d = defD
	}
	if h == 0 {
		h = defH
	}
	resolved := opts
	resolved.Style = style
	resolved.Width = w
	resolved.Depth = d
	resolved.Height = h

	mats := mcrntBuildMaterials(style, resolved.Lit)
	b := mcrntNewBuilder(resolved.Seed)

	switch style {
	case "mobile":
		mcrntBuildStyleMobile(b, resolved)
	case "utility":
		mcrntBuildStyleUtility(b, resolved)
	case "wrecker":
		mcrntBuildStyleWrecker(b, resolved)
	}

	b.ground()

	parts := make([]scenemodel.Part, 0, mcrntMatCount)
	matNames := make([]string, 0, mcrntMatCount)
	hasEmissive := false
	for slot := mcrntMatSlot(0); slot < mcrntMatCount; slot++ {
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
		return nil, mcrntReport{}, fmt.Errorf("gen mesh cranetruck: style %q produced no geometry", style)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cranetruck")
	if err := root.AddChild(node); err != nil {
		return nil, mcrntReport{}, fmt.Errorf("gen mesh cranetruck: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cranetruck": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cranetruck",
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

	rep := mcrntReport{
		Style:       style,
		Width:       w,
		Depth:       d,
		Height:      h,
		Elev:        resolved.Elev,
		Slew:        resolved.Slew,
		Outriggers:  resolved.Outriggers,
		Lit:         resolved.Lit,
		HasEmissive: hasEmissive,
		Seed:        resolved.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mcrntCleanVec3(bMin),
		BoundsMax:   mcrntCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcrntWriteGLB(outPath string, opts mcrntOptions) (mcrntReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcrntReport{}, errors.New("gen mesh cranetruck: output path is required")
	}
	built, rep, err := mcrntBuildCraneTruck(opts)
	if err != nil {
		return mcrntReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcrntReport{}, fmt.Errorf("gen mesh cranetruck: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcrntReport{}, fmt.Errorf("gen mesh cranetruck: mkdir: %w", err)
	}
	if err := mcrntWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcrntReport{}, fmt.Errorf("gen mesh cranetruck: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Style 1: Mobile — 4-Axle All-Terrain Mobile Hydraulic Crane Truck
// ============================================================================

func mcrntBuildStyleMobile(b *mcrntBuilder, opts mcrntOptions) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	wheelR := math.Min(0.62, math.Max(0.40, h*0.165))
	tireW := math.Min(0.44, w*0.155)
	deckY := wheelR*2.0 + 0.16
	frameH := 0.34
	deckTopY := deckY + frameH

	// Seed-driven micro-detail parameters.
	treadPhase := b.rng.float64() * (2 * math.Pi / 14.0)
	grilleSlats := 4 + int(b.rng.nextUint64()%3)
	cableTurns := 6 + int(b.rng.nextUint64()%4)

	// 1. Heavy twin-rail carrier chassis & deck plate (+Z is front).
	chassisLen := d * 0.94
	b.slot(mcrntMatChassis).addBox(mcrntVec3{0, deckY + frameH*0.42, 0}, mcrntVec3{w * 0.64, frameH * 0.84, chassisLen})
	// Upper carrier deck skirt & fenders.
	b.slot(mcrntMatBody).addBox(mcrntVec3{0, deckTopY + 0.06, -d * 0.06}, mcrntVec3{w * 0.96, 0.14, d * 0.78})
	// Side equipment bays between axles 2 and 3.
	for _, side := range []float64{-1, 1} {
		b.slot(mcrntMatAccent).addBox(mcrntVec3{side * w * 0.42, deckY + 0.08, -d * 0.02}, mcrntVec3{w * 0.14, 0.42, d * 0.22})
		b.slot(mcrntMatChassis).addBox(mcrntVec3{side * w * 0.495, deckY + 0.08, -d * 0.02}, mcrntVec3{0.025, 0.26, d * 0.17})
	}

	// Front & rear heavy bumpers with hazard stripes and lighting.
	frontZ := d * 0.49
	rearZ := -d * 0.48
	b.slot(mcrntMatChassis).addBox(mcrntVec3{0, wheelR * 0.95, frontZ}, mcrntVec3{w * 0.98, 0.34, 0.26})
	mcrntAddHazardStrip(b, mcrntVec3{0, wheelR * 0.95, frontZ + 0.14}, w*0.86, 0.14, 0.025, 10, true)
	for _, side := range []float64{-1, 1} {
		// Headlights recessed into front bumper.
		b.slot(mcrntMatHeadlight).addBox(mcrntVec3{side * w * 0.38, wheelR * 1.02, frontZ + 0.135}, mcrntVec3{0.24, 0.12, 0.04})
		// Front tow shackles.
		b.slot(mcrntMatChrome).addBox(mcrntVec3{side * w * 0.22, wheelR * 0.80, frontZ + 0.16}, mcrntVec3{0.08, 0.08, 0.10})
	}
	b.slot(mcrntMatChassis).addBox(mcrntVec3{0, wheelR * 1.05, rearZ}, mcrntVec3{w * 0.96, 0.32, 0.24})
	mcrntAddHazardStrip(b, mcrntVec3{0, wheelR * 1.05, rearZ - 0.13}, w*0.82, 0.14, 0.025, 10, true)
	for _, side := range []float64{-1, 1} {
		b.slot(mcrntMatBeacon).addBox(mcrntVec3{side * w * 0.40, wheelR * 1.08, rearZ - 0.13}, mcrntVec3{0.20, 0.10, 0.03})
	}

	// 2. Four heavy all-terrain crane axles (8 deep-tread tires).
	axleZs := [4]float64{d * 0.31, d * 0.15, -d * 0.18, -d * 0.34}
	wheelTrackHalf := w*0.5 - tireW*0.52
	for _, az := range axleZs {
		// Solid steel axle beam & differential housing.
		b.slot(mcrntMatChassis).addBeam(mcrntVec3{-wheelTrackHalf, wheelR, az}, mcrntVec3{wheelTrackHalf, wheelR, az}, wheelR*0.15, 8)
		b.slot(mcrntMatChassis).addBox(mcrntVec3{0, wheelR, az}, mcrntVec3{0.34, 0.30, 0.30})
		for _, side := range []float64{-1, 1} {
			mcrntAddHeavyWheel(b, mcrntVec3{side * wheelTrackHalf, wheelR, az}, wheelR, tireW, side > 0, treadPhase)
			// Wheel arch mudguard over tire.
			b.slot(mcrntMatHazardBlack).addBox(mcrntVec3{side * wheelTrackHalf, deckTopY - 0.04, az}, mcrntVec3{tireW * 1.12, 0.08, wheelR * 2.18})
		}
	}

	// 3. Low-profile forward carrier driving cab (sits ahead of boom rest).
	cabLen := d * 0.20
	cabW := w * 0.92
	cabH := h * 0.34
	cabCenterZ := d * 0.37
	cabBaseY := deckY + 0.12
	b.slot(mcrntMatBody).addBox(mcrntVec3{0, cabBaseY + cabH*0.42, cabCenterZ}, mcrntVec3{cabW, cabH * 0.84, cabLen})
	// Cab upper roof canopy slightly tapered.
	b.slot(mcrntMatBody).addBox(mcrntVec3{0, cabBaseY + cabH*0.92, cabCenterZ - cabLen*0.04}, mcrntVec3{cabW * 0.94, cabH * 0.18, cabLen * 0.88})
	// Windshield & side cab windows.
	b.slot(mcrntMatGlass).addBox(mcrntVec3{0, cabBaseY + cabH*0.62, cabCenterZ + cabLen*0.505}, mcrntVec3{cabW * 0.84, cabH * 0.42, 0.04})
	for _, side := range []float64{-1, 1} {
		b.slot(mcrntMatGlass).addBox(mcrntVec3{side * (cabW*0.5 + 0.01), cabBaseY + cabH*0.62, cabCenterZ + cabLen*0.05}, mcrntVec3{0.03, cabH * 0.38, cabLen * 0.62})
		// Side mirror arm & housing.
		b.slot(mcrntMatChassis).addBeam(mcrntVec3{side * cabW * 0.50, cabBaseY + cabH*0.65, cabCenterZ + cabLen*0.35}, mcrntVec3{side * (cabW*0.50 + 0.20), cabBaseY + cabH*0.65, cabCenterZ + cabLen*0.40}, 0.018, 6)
		b.slot(mcrntMatHazardBlack).addBox(mcrntVec3{side * (cabW*0.50 + 0.21), cabBaseY + cabH*0.60, cabCenterZ + cabLen*0.40}, mcrntVec3{0.05, 0.26, 0.11})
		// Roof amber warning beacons.
		beaconBase := mcrntVec3{side * cabW * 0.36, cabBaseY + cabH + 0.01, cabCenterZ + cabLen*0.18}
		b.slot(mcrntMatChassis).addCylinder(beaconBase, 0.08, 0.05, 10)
		b.slot(mcrntMatBeacon).addDome(beaconBase.add(mcrntVec3{0, 0.05, 0}), 0.075, 10, 5)
		// Twin vertical chrome exhaust stacks behind carrier cab.
		exBase := mcrntVec3{side * cabW * 0.40, deckTopY + 0.05, cabCenterZ - cabLen*0.58}
		b.slot(mcrntMatChrome).addCylinder(exBase, 0.055, cabH*0.95, 10)
	}
	// Front radiator grille & slats.
	b.slot(mcrntMatHazardBlack).addBox(mcrntVec3{0, cabBaseY + cabH*0.24, cabCenterZ + cabLen*0.505}, mcrntVec3{cabW * 0.62, cabH * 0.26, 0.035})
	for i := 0; i < grilleSlats; i++ {
		t := float64(i+1) / float64(grilleSlats+1)
		gy := cabBaseY + cabH*(0.13+t*0.22)
		b.slot(mcrntMatChrome).addBox(mcrntVec3{0, gy, cabCenterZ + cabLen*0.525}, mcrntVec3{cabW * 0.56, 0.022, 0.02})
	}

	// 4. Four-corner telescoping H-style outrigger beams & stabilizer jacks.
	outriggerZs := [2]float64{d * 0.04, -d * 0.43}
	for _, oz := range outriggerZs {
		mcrntAddOutriggerPair(b, oz, deckY+0.12, w, opts.Outriggers, 1.35)
	}

	// 5. Slewing ring pedestal & 360-degree rotating crane superstructure.
	turretZ := -d * 0.16
	slewRingH := 0.24
	slewRingY := deckTopY + 0.13
	b.slot(mcrntMatChassis).addCylinder(mcrntVec3{0, slewRingY, turretZ}, w*0.36, slewRingH, 20)
	b.slot(mcrntMatChrome).addCylinder(mcrntVec3{0, slewRingY + slewRingH*0.35, turretZ}, w*0.375, slewRingH*0.24, 20)

	frame := mcrntFrame{
		origin: mcrntVec3{0, slewRingY + slewRingH, turretZ},
		yaw:    opts.Slew * math.Pi / 180.0,
	}

	// Turret deck & heavy rear engine house.
	turretLen := d * 0.36
	turretW := w * 0.88
	turretDeckH := 0.32
	frame.addBox(b.slot(mcrntMatBody), mcrntVec3{0, turretDeckH * 0.5, -turretLen * 0.12}, mcrntVec3{turretW, turretDeckH, turretLen})
	// Rear engine cowling behind boom heel.
	frame.addBox(b.slot(mcrntMatBody), mcrntVec3{0, turretDeckH + 0.48, -turretLen * 0.34}, mcrntVec3{turretW * 0.84, 0.96, turretLen * 0.42})
	// Heavy rear counterweight slabs with hazard striping.
	cwZ := -turretLen * 0.62
	frame.addBox(b.slot(mcrntMatHazardBlack), mcrntVec3{0, turretDeckH + 0.42, cwZ}, mcrntVec3{turretW * 0.96, 0.72, 0.66})
	frame.addBox(b.slot(mcrntMatBody), mcrntVec3{0, turretDeckH + 0.82, cwZ}, mcrntVec3{turretW * 0.92, 0.18, 0.62})
	frame.addHazardStrip(b, mcrntVec3{0, turretDeckH + 0.42, cwZ - 0.34}, turretW*0.86, 0.20, 0.03, 10)

	// Side-mounted crane operator turret cab (left side, +X in turret frame).
	opCabW := turretW * 0.38
	opCabH := h * 0.36
	opCabL := turretLen * 0.48
	opCabX := turretW*0.5 - opCabW*0.42
	opCabZ := turretLen * 0.16
	frame.addBox(b.slot(mcrntMatBody), mcrntVec3{opCabX, turretDeckH + opCabH*0.46, opCabZ}, mcrntVec3{opCabW, opCabH * 0.92, opCabL})
	// Panoramic front, top, and side operator glass.
	frame.addBox(b.slot(mcrntMatGlass), mcrntVec3{opCabX, turretDeckH + opCabH*0.58, opCabZ + opCabL*0.505}, mcrntVec3{opCabW * 0.82, opCabH * 0.56, 0.04})
	frame.addBox(b.slot(mcrntMatGlass), mcrntVec3{opCabX, turretDeckH + opCabH*0.93, opCabZ + opCabL*0.10}, mcrntVec3{opCabW * 0.78, 0.04, opCabL * 0.58})
	frame.addBox(b.slot(mcrntMatGlass), mcrntVec3{opCabX + opCabW*0.505, turretDeckH + opCabH*0.58, opCabZ}, mcrntVec3{0.04, opCabH * 0.54, opCabL * 0.72})
	// Operator cab beacon.
	opBeacon := frame.toWorld(mcrntVec3{opCabX, turretDeckH + opCabH + 0.01, opCabZ - opCabL*0.25})
	b.slot(mcrntMatChassis).addCylinder(opBeacon, 0.065, 0.045, 8)
	b.slot(mcrntMatBeacon).addDome(opBeacon.add(mcrntVec3{0, 0.045, 0}), 0.06, 8, 4)

	// Boom heel pivot pedestal & main hoist cable drum.
	heelLocal := mcrntVec3{-turretW * 0.12, turretDeckH + 1.05, -turretLen * 0.20}
	for _, side := range []float64{-1, 1} {
		frame.addBox(b.slot(mcrntMatChassis), mcrntVec3{heelLocal.X + side*0.30, turretDeckH + 0.62, heelLocal.Z}, mcrntVec3{0.10, 1.12, 0.76})
	}
	// Hoist winch drum behind heel with steel cable wraps.
	winchCenter := mcrntVec3{heelLocal.X, turretDeckH + 1.02, heelLocal.Z - 0.58}
	mcrntAddWinchDrum(b, frame, winchCenter, 0.24, 0.44, cableTurns)

	// 6. Multi-stage telescoping hydraulic boom at -elev angle.
	elevRad := opts.Elev * math.Pi / 180.0
	boomDir := mcrntVec3{0, math.Sin(elevRad), math.Cos(elevRad)}
	boomUp := mcrntVec3{0, math.Cos(elevRad), -math.Sin(elevRad)}
	boomRight := mcrntVec3{1, 0, 0}

	stage1Len := d * 0.56
	stage2Len := d * 0.34
	stage3Len := d * 0.24

	// Stage 1 (outer main boom box section).
	s1Center := heelLocal.add(boomDir.scale(stage1Len * 0.5))
	frame.addBasisBox(b.slot(mcrntMatBody), s1Center, boomRight, boomUp, boomDir, mcrntVec3{0.52, 0.62, stage1Len})
	// Stage 1 collar & wear pads.
	s1End := heelLocal.add(boomDir.scale(stage1Len))
	frame.addBasisBox(b.slot(mcrntMatAccent), s1End, boomRight, boomUp, boomDir, mcrntVec3{0.58, 0.68, 0.24})

	// Stage 2 (middle telescoping section).
	s2Start := s1End.sub(boomDir.scale(0.15))
	s2Center := s2Start.add(boomDir.scale(stage2Len * 0.5))
	frame.addBasisBox(b.slot(mcrntMatBody), s2Center, boomRight, boomUp, boomDir, mcrntVec3{0.42, 0.50, stage2Len})
	s2End := s2Start.add(boomDir.scale(stage2Len))
	frame.addBasisBox(b.slot(mcrntMatAccent), s2End, boomRight, boomUp, boomDir, mcrntVec3{0.47, 0.55, 0.20})

	// Stage 3 (innermost extended boom fly section).
	s3Start := s2End.sub(boomDir.scale(0.12))
	s3Center := s3Start.add(boomDir.scale(stage3Len * 0.5))
	frame.addBasisBox(b.slot(mcrntMatBody), s3Center, boomRight, boomUp, boomDir, mcrntVec3{0.32, 0.38, stage3Len})
	s3Tip := s3Start.add(boomDir.scale(stage3Len))

	// Boom head sheave housing.
	frame.addBasisBox(b.slot(mcrntMatChassis), s3Tip.add(boomDir.scale(0.18)), boomRight, boomUp, boomDir, mcrntVec3{0.40, 0.48, 0.46})
	// Sheave pulley wheel at tip.
	tipWorld := frame.toWorld(s3Tip.add(boomDir.scale(0.28)).sub(boomUp.scale(0.12)))
	sheaveL := frame.toWorld(s3Tip.add(boomDir.scale(0.24)).sub(boomUp.scale(0.10)).add(mcrntVec3{-0.14, 0, 0}))
	sheaveR := frame.toWorld(s3Tip.add(boomDir.scale(0.24)).sub(boomUp.scale(0.10)).add(mcrntVec3{0.14, 0, 0}))
	b.slot(mcrntMatChrome).addBeam(sheaveL, sheaveR, 0.16, 12)

	// Hydraulic luffing ram connecting turret deck to underside of stage 1 boom.
	ramBase := frame.toWorld(mcrntVec3{heelLocal.X, turretDeckH + 0.18, heelLocal.Z + 1.15})
	ramAttach := frame.toWorld(heelLocal.add(boomDir.scale(stage1Len * 0.44)).sub(boomUp.scale(0.32)))
	mcrntAddHydraulicRam(b, ramBase, ramAttach, 0.125, 0.075)

	// Top hoist cable running from winch over boom back to tip.
	winchTopW := frame.toWorld(winchCenter.add(mcrntVec3{0, 0.24, 0}))
	boomTopStart := frame.toWorld(heelLocal.add(boomUp.scale(0.36)))
	boomTopEnd := frame.toWorld(s3Tip.add(boomUp.scale(0.26)))
	b.slot(mcrntMatChassis).addBeam(winchTopW, boomTopStart, 0.022, 6)
	b.slot(mcrntMatChassis).addBeam(boomTopStart, boomTopEnd, 0.022, 6)

	// 7. Hanging vertical steel wire ropes, sheave hook block & forged chrome hook.
	dropLen := math.Min(math.Max(1.4, tipWorld.Y*0.42), tipWorld.Y-1.05)
	if dropLen < 0.7 {
		dropLen = math.Max(0.4, tipWorld.Y-0.85)
	}
	hookBlockTop := mcrntVec3{tipWorld.X, tipWorld.Y - dropLen, tipWorld.Z}
	mcrntAddHangingHookAssembly(b, tipWorld, hookBlockTop, 0.26)
}

// ============================================================================
// Style 2: Utility — Municipal Utility Bucket / Cherry-Picker Truck
// ============================================================================

func mcrntBuildStyleUtility(b *mcrntBuilder, opts mcrntOptions) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	wheelR := math.Min(0.50, math.Max(0.36, h*0.15))
	tireW := math.Min(0.32, w*0.13)
	deckY := wheelR*2.0 + 0.10
	frameH := 0.24
	deckTopY := deckY + frameH

	treadPhase := b.rng.float64() * (2 * math.Pi / 14.0)
	lockerCount := 3 + int(b.rng.nextUint64()%2)

	// 1. Commercial chassis rails & flatbed utility body.
	b.slot(mcrntMatChassis).addBox(mcrntVec3{0, deckY + frameH*0.45, 0}, mcrntVec3{w * 0.56, frameH * 0.9, d * 0.92})
	// Rear flatbed deck.
	bedLen := d * 0.62
	bedZ := -d * 0.16
	b.slot(mcrntMatChassis).addBox(mcrntVec3{0, deckTopY + 0.05, bedZ}, mcrntVec3{w * 0.94, 0.10, bedLen})

	// Compartmentalized side tool lockers along left & right edges of flatbed.
	lockerH := h * 0.30
	lockerW := w * 0.24
	for _, side := range []float64{-1, 1} {
		lx := side * (w*0.47 - lockerW*0.5)
		b.slot(mcrntMatBody).addBox(mcrntVec3{lx, deckTopY + 0.10 + lockerH*0.5, bedZ}, mcrntVec3{lockerW, lockerH, bedLen * 0.96})
		// Accent safety stripe along locker side.
		b.slot(mcrntMatAccent).addBox(mcrntVec3{lx + side*(lockerW*0.5+0.008), deckTopY + 0.10 + lockerH*0.78, bedZ}, mcrntVec3{0.018, 0.10, bedLen * 0.94})
		// Individual locker door panels & chrome T-handles.
		segLen := (bedLen * 0.90) / float64(lockerCount)
		for i := 0; i < lockerCount; i++ {
			lz := bedZ - bedLen*0.45 + (float64(i)+0.5)*segLen
			b.slot(mcrntMatChassis).addBox(mcrntVec3{lx + side*(lockerW*0.5+0.006), deckTopY + 0.10 + lockerH*0.40, lz}, mcrntVec3{0.015, lockerH * 0.52, segLen * 0.84})
			b.slot(mcrntMatChrome).addBox(mcrntVec3{lx + side*(lockerW*0.5+0.022), deckTopY + 0.10 + lockerH*0.50, lz}, mcrntVec3{0.025, 0.04, 0.12})
		}
		// Top chrome safety handrail along locker roof.
		railY := deckTopY + 0.10 + lockerH + 0.12
		b.slot(mcrntMatChrome).addBeam(mcrntVec3{lx, railY, bedZ - bedLen*0.44}, mcrntVec3{lx, railY, bedZ + bedLen*0.44}, 0.018, 6)
		for _, pz := range []float64{bedZ - bedLen*0.44, bedZ, bedZ + bedLen*0.44} {
			b.slot(mcrntMatChrome).addBeam(mcrntVec3{lx, deckTopY + 0.10 + lockerH, pz}, mcrntVec3{lx, railY, pz}, 0.016, 6)
		}
	}

	// Front & rear bumpers + lights.
	frontZ := d * 0.48
	rearZ := -d * 0.48
	b.slot(mcrntMatChrome).addBox(mcrntVec3{0, wheelR * 0.92, frontZ}, mcrntVec3{w * 0.94, 0.28, 0.22})
	for _, side := range []float64{-1, 1} {
		b.slot(mcrntMatHeadlight).addBox(mcrntVec3{side * w * 0.36, wheelR * 1.18, frontZ - 0.02}, mcrntVec3{0.22, 0.14, 0.04})
	}
	b.slot(mcrntMatChassis).addBox(mcrntVec3{0, wheelR * 0.95, rearZ}, mcrntVec3{w * 0.94, 0.26, 0.24})
	mcrntAddHazardStrip(b, mcrntVec3{0, wheelR * 0.95, rearZ - 0.13}, w*0.78, 0.12, 0.02, 8, true)
	for _, side := range []float64{-1, 1} {
		b.slot(mcrntMatBeacon).addBox(mcrntVec3{side * w * 0.38, wheelR * 1.18, rearZ - 0.08}, mcrntVec3{0.18, 0.10, 0.03})
	}

	// 2. Two axles: single front wheels + dual rear wheels.
	frontAxleZ := d * 0.30
	rearAxleZ := -d * 0.24
	trackHalf := w*0.5 - tireW*0.55
	b.slot(mcrntMatChassis).addBeam(mcrntVec3{-trackHalf, wheelR, frontAxleZ}, mcrntVec3{trackHalf, wheelR, frontAxleZ}, wheelR*0.14, 8)
	b.slot(mcrntMatChassis).addBeam(mcrntVec3{-trackHalf, wheelR, rearAxleZ}, mcrntVec3{trackHalf, wheelR, rearAxleZ}, wheelR*0.16, 8)
	for _, side := range []float64{-1, 1} {
		mcrntAddHeavyWheel(b, mcrntVec3{side * trackHalf, wheelR, frontAxleZ}, wheelR, tireW, side > 0, treadPhase)
		// Dual rear tires.
		mcrntAddHeavyWheel(b, mcrntVec3{side * trackHalf, wheelR, rearAxleZ}, wheelR, tireW*0.88, side > 0, treadPhase)
		mcrntAddHeavyWheel(b, mcrntVec3{side * (trackHalf - tireW*0.92), wheelR, rearAxleZ}, wheelR, tireW*0.88, side > 0, treadPhase)
	}

	// 3. Conventional cab-over municipal truck cab.
	cabLen := d * 0.26
	cabW := w * 0.88
	cabH := h * 0.46
	cabZ := d * 0.32
	cabBaseY := deckY + 0.08
	b.slot(mcrntMatBody).addBox(mcrntVec3{0, cabBaseY + cabH*0.48, cabZ}, mcrntVec3{cabW, cabH * 0.96, cabLen})
	b.slot(mcrntMatAccent).addBox(mcrntVec3{0, cabBaseY + cabH*0.30, cabZ + cabLen*0.505}, mcrntVec3{cabW * 0.96, 0.10, 0.02})
	// Grille & windshield.
	b.slot(mcrntMatHazardBlack).addBox(mcrntVec3{0, cabBaseY + cabH*0.18, cabZ + cabLen*0.505}, mcrntVec3{cabW * 0.56, cabH * 0.24, 0.03})
	b.slot(mcrntMatGlass).addBox(mcrntVec3{0, cabBaseY + cabH*0.66, cabZ + cabLen*0.505}, mcrntVec3{cabW * 0.84, cabH * 0.40, 0.04})
	for _, side := range []float64{-1, 1} {
		b.slot(mcrntMatGlass).addBox(mcrntVec3{side * (cabW*0.5 + 0.01), cabBaseY + cabH*0.66, cabZ + cabLen*0.04}, mcrntVec3{0.03, cabH * 0.36, cabLen * 0.62})
		b.slot(mcrntMatHazardBlack).addBox(mcrntVec3{side * (cabW*0.5 + 0.16), cabBaseY + cabH*0.64, cabZ + cabLen*0.34}, mcrntVec3{0.05, 0.24, 0.10})
		b.slot(mcrntMatChassis).addBeam(mcrntVec3{side * cabW * 0.50, cabBaseY + cabH*0.68, cabZ + cabLen*0.30}, mcrntVec3{side * (cabW*0.5 + 0.16), cabBaseY + cabH*0.68, cabZ + cabLen*0.34}, 0.016, 6)
	}
	// Cab roof amber strobe beacon.
	cabBeacon := mcrntVec3{0, cabBaseY + cabH + 0.01, cabZ + cabLen*0.10}
	b.slot(mcrntMatChassis).addBox(cabBeacon, mcrntVec3{0.46, 0.06, 0.20})
	b.slot(mcrntMatBeacon).addBox(cabBeacon.add(mcrntVec3{0, 0.07, 0}), mcrntVec3{0.42, 0.09, 0.16})

	// 4. Stabilizer outrigger legs (front of bed and rear of bed).
	for _, oz := range []float64{bedZ + bedLen*0.34, bedZ - bedLen*0.40} {
		mcrntAddOutriggerPair(b, oz, deckY+0.08, w, opts.Outriggers, 0.85)
	}

	// 5. Pedestal turret & articulated cherry-picker boom + fiberglass worker basket.
	pedZ := bedZ + bedLen*0.10
	pedBaseY := deckTopY + 0.10
	pedH := h * 0.34
	b.slot(mcrntMatAccent).addBox(mcrntVec3{0, pedBaseY + pedH*0.45, pedZ}, mcrntVec3{0.58, pedH * 0.90, 0.58})
	b.slot(mcrntMatChassis).addCylinder(mcrntVec3{0, pedBaseY + pedH*0.90, pedZ}, 0.32, 0.14, 16)

	frame := mcrntFrame{
		origin: mcrntVec3{0, pedBaseY + pedH + 0.04, pedZ},
		yaw:    opts.Slew * math.Pi / 180.0,
	}

	// Turret rotating yoke.
	frame.addBox(b.slot(mcrntMatAccent), mcrntVec3{0, 0.28, 0}, mcrntVec3{0.48, 0.56, 0.62})

	elevRad := opts.Elev * math.Pi / 180.0
	lowerDir := mcrntVec3{0, math.Sin(elevRad), math.Cos(elevRad)}
	lowerUp := mcrntVec3{0, math.Cos(elevRad), -math.Sin(elevRad)}
	right := mcrntVec3{1, 0, 0}

	// Lower articulated steel boom arm.
	lowerPivot := mcrntVec3{0, 0.48, -0.10}
	lowerLen := d * 0.48
	lowerCenter := lowerPivot.add(lowerDir.scale(lowerLen * 0.5))
	frame.addBasisBox(b.slot(mcrntMatAccent), lowerCenter, right, lowerUp, lowerDir, mcrntVec3{0.26, 0.30, lowerLen})
	elbowLocal := lowerPivot.add(lowerDir.scale(lowerLen))

	// Lower hydraulic lift ram.
	ram0 := frame.toWorld(mcrntVec3{0, 0.12, 0.36})
	ram1 := frame.toWorld(lowerPivot.add(lowerDir.scale(lowerLen * 0.45)).sub(lowerUp.scale(0.16)))
	mcrntAddHydraulicRam(b, ram0, ram1, 0.085, 0.052)

	// Elbow knuckle housing.
	frame.addBox(b.slot(mcrntMatChassis), elbowLocal, mcrntVec3{0.34, 0.34, 0.34})

	// Upper insulated fiberglass boom arm angling slightly flatter forward.
	upperElev := math.Max(0.12, elevRad*0.55)
	upperDir := mcrntVec3{0, math.Sin(upperElev), math.Cos(upperElev)}
	upperUp := mcrntVec3{0, math.Cos(upperElev), -math.Sin(upperElev)}
	upperLen := d * 0.44
	upperCenter := elbowLocal.add(upperDir.scale(upperLen * 0.5))
	frame.addBasisBox(b.slot(mcrntMatFiberglass), upperCenter, right, upperUp, upperDir, mcrntVec3{0.22, 0.24, upperLen})
	wristLocal := elbowLocal.add(upperDir.scale(upperLen))

	// Upper elbow actuator ram.
	uRam0 := frame.toWorld(lowerPivot.add(lowerDir.scale(lowerLen * 0.72)).add(lowerUp.scale(0.16)))
	uRam1 := frame.toWorld(elbowLocal.add(upperDir.scale(upperLen * 0.28)).add(upperUp.scale(0.14)))
	mcrntAddHydraulicRam(b, uRam0, uRam1, 0.062, 0.038)

	// 6. Self-leveling fiberglass worker basket (always horizontal in world Y).
	wristWorld := frame.toWorld(wristLocal)
	basketFrame := mcrntFrame{origin: wristWorld, yaw: frame.yaw}
	bw, bh, bd := 0.88, 1.04, 0.78
	// Leveling wrist bracket.
	basketFrame.addBox(b.slot(mcrntMatChassis), mcrntVec3{0, 0, 0.08}, mcrntVec3{0.28, 0.24, 0.24})
	bc := mcrntVec3{0, bh*0.18 + 0.08, 0.16 + bd*0.5}
	wall := 0.055
	// Floor of basket.
	basketFrame.addBox(b.slot(mcrntMatFiberglass), mcrntVec3{bc.X, bc.Y - bh*0.5 + wall*0.5, bc.Z}, mcrntVec3{bw, wall, bd})
	// Four basket walls (hollow open-top bucket).
	basketFrame.addBox(b.slot(mcrntMatFiberglass), mcrntVec3{bc.X, bc.Y, bc.Z + bd*0.5 - wall*0.5}, mcrntVec3{bw, bh, wall})
	basketFrame.addBox(b.slot(mcrntMatFiberglass), mcrntVec3{bc.X, bc.Y, bc.Z - bd*0.5 + wall*0.5}, mcrntVec3{bw, bh, wall})
	basketFrame.addBox(b.slot(mcrntMatFiberglass), mcrntVec3{bc.X - bw*0.5 + wall*0.5, bc.Y, bc.Z}, mcrntVec3{wall, bh, bd - wall*2})
	basketFrame.addBox(b.slot(mcrntMatFiberglass), mcrntVec3{bc.X + bw*0.5 - wall*0.5, bc.Y, bc.Z}, mcrntVec3{wall, bh, bd - wall*2})
	// Thickened protective lip & side joystick control panel.
	basketFrame.addBox(b.slot(mcrntMatAccent), mcrntVec3{bc.X, bc.Y + bh*0.5 + 0.025, bc.Z + bd*0.5 - wall*0.5}, mcrntVec3{bw + 0.05, 0.05, wall + 0.04})
	basketFrame.addBox(b.slot(mcrntMatAccent), mcrntVec3{bc.X, bc.Y + bh*0.5 + 0.025, bc.Z - bd*0.5 + wall*0.5}, mcrntVec3{bw + 0.05, 0.05, wall + 0.04})
	basketFrame.addBox(b.slot(mcrntMatChassis), mcrntVec3{bc.X + bw*0.36, bc.Y + bh*0.5 + 0.08, bc.Z + bd*0.20}, mcrntVec3{0.22, 0.14, 0.28})
}

// ============================================================================
// Style 3: Wrecker — Heavy Highway Rotator Tow / Recovery Crane Truck
// ============================================================================

func mcrntBuildStyleWrecker(b *mcrntBuilder, opts mcrntOptions) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	wheelR := math.Min(0.56, math.Max(0.40, h*0.16))
	tireW := math.Min(0.34, w*0.13)
	deckY := wheelR*2.0 + 0.14
	frameH := 0.30
	deckTopY := deckY + frameH

	treadPhase := b.rng.float64() * (2 * math.Pi / 14.0)
	grilleBars := 6 + int(b.rng.nextUint64()%4)
	cableTurns := 7 + int(b.rng.nextUint64()%4)

	// 1. Heavy Class-8 twin-rail chassis.
	b.slot(mcrntMatChassis).addBox(mcrntVec3{0, deckY + frameH*0.45, 0}, mcrntVec3{w * 0.56, frameH * 0.9, d * 0.94})

	// 2. Three heavy axles: 1 front steer axle + 2 tandem dual-wheel rear axles.
	frontAxleZ := d * 0.35
	rearAxle1Z := -d * 0.14
	rearAxle2Z := -d * 0.32
	trackHalf := w*0.5 - tireW*0.54

	for _, az := range []float64{frontAxleZ, rearAxle1Z, rearAxle2Z} {
		b.slot(mcrntMatChassis).addBeam(mcrntVec3{-trackHalf, wheelR, az}, mcrntVec3{trackHalf, wheelR, az}, wheelR*0.15, 8)
		for _, side := range []float64{-1, 1} {
			mcrntAddHeavyWheel(b, mcrntVec3{side * trackHalf, wheelR, az}, wheelR, tireW, side > 0, treadPhase)
			if az != frontAxleZ {
				// Dual inner tire on tandem rear axles.
				mcrntAddHeavyWheel(b, mcrntVec3{side * (trackHalf - tireW*0.92), wheelR, az}, wheelR, tireW*0.90, side > 0, treadPhase)
			}
		}
	}

	// 3. Long-nose heavy semi-truck cab with chrome grille, dual stacks, and roof lightbar.
	cabBaseY := deckY + 0.10
	// Engine hood (+Z forward).
	hoodLen := d * 0.18
	hoodW := w * 0.62
	hoodH := h * 0.32
	hoodZ := d * 0.36
	b.slot(mcrntMatBody).addBox(mcrntVec3{0, cabBaseY + hoodH*0.5, hoodZ}, mcrntVec3{hoodW, hoodH, hoodLen})
	// Front wheel fenders beside hood.
	for _, side := range []float64{-1, 1} {
		b.slot(mcrntMatBody).addBox(mcrntVec3{side * w * 0.39, cabBaseY + hoodH*0.24, hoodZ - 0.04}, mcrntVec3{w * 0.22, hoodH * 0.36, hoodLen * 0.92})
		b.slot(mcrntMatHeadlight).addBox(mcrntVec3{side * w * 0.39, cabBaseY + hoodH*0.24, hoodZ + hoodLen*0.44}, mcrntVec3{0.24, 0.12, 0.04})
	}
	// Bold chrome radiator grille + vertical chrome bars.
	grilleZ := hoodZ + hoodLen*0.505
	b.slot(mcrntMatChrome).addBox(mcrntVec3{0, cabBaseY + hoodH*0.50, grilleZ}, mcrntVec3{hoodW * 0.84, hoodH * 0.84, 0.05})
	b.slot(mcrntMatHazardBlack).addBox(mcrntVec3{0, cabBaseY + hoodH*0.50, grilleZ + 0.015}, mcrntVec3{hoodW * 0.72, hoodH * 0.72, 0.03})
	for i := 0; i < grilleBars; i++ {
		t := float64(i+1) / float64(grilleBars+1)
		gx := -hoodW*0.34 + t*(hoodW*0.68)
		b.slot(mcrntMatChrome).addBox(mcrntVec3{gx, cabBaseY + hoodH*0.50, grilleZ + 0.03}, mcrntVec3{0.026, hoodH * 0.68, 0.025})
	}
	// Heavy chrome front bumper.
	b.slot(mcrntMatChrome).addBox(mcrntVec3{0, wheelR * 0.86, hoodZ + hoodLen*0.58}, mcrntVec3{w * 0.98, 0.34, 0.24})

	// Semi-truck cab house behind hood.
	cabLen := d * 0.19
	cabW := w * 0.86
	cabH := h * 0.54
	cabZ := hoodZ - hoodLen*0.5 - cabLen*0.48
	b.slot(mcrntMatBody).addBox(mcrntVec3{0, cabBaseY + cabH*0.5, cabZ}, mcrntVec3{cabW, cabH, cabLen})
	// Windshield & side windows + sun visor.
	b.slot(mcrntMatGlass).addBox(mcrntVec3{0, cabBaseY + cabH*0.72, cabZ + cabLen*0.505}, mcrntVec3{cabW * 0.82, cabH * 0.34, 0.04})
	b.slot(mcrntMatChrome).addBox(mcrntVec3{0, cabBaseY + cabH*0.92, cabZ + cabLen*0.54}, mcrntVec3{cabW * 0.88, 0.10, 0.14})
	for _, side := range []float64{-1, 1} {
		b.slot(mcrntMatGlass).addBox(mcrntVec3{side * (cabW*0.5 + 0.01), cabBaseY + cabH*0.72, cabZ + cabLen*0.04}, mcrntVec3{0.03, cabH * 0.32, cabLen * 0.58})
		// Twin tall chrome exhaust stacks behind cab.
		b.slot(mcrntMatChrome).addCylinder(mcrntVec3{side * (cabW*0.5 + 0.08), cabBaseY + 0.10, cabZ - cabLen*0.42}, 0.068, cabH*1.12, 10)
		// Cylindrical chrome fuel tanks under cab doors.
		b.slot(mcrntMatChrome).addBeam(mcrntVec3{side * w * 0.38, wheelR * 1.15, cabZ - cabLen*0.38}, mcrntVec3{side * w * 0.38, wheelR * 1.15, cabZ + cabLen*0.38}, 0.22, 12)
	}

	// Full-width roof amber LED lightbar.
	lightbarY := cabBaseY + cabH + 0.08
	b.slot(mcrntMatChassis).addBox(mcrntVec3{0, lightbarY - 0.03, cabZ + cabLen*0.12}, mcrntVec3{cabW * 0.84, 0.05, 0.24})
	b.slot(mcrntMatBeacon).addBox(mcrntVec3{0, lightbarY + 0.04, cabZ + cabLen*0.12}, mcrntVec3{cabW * 0.80, 0.11, 0.20})

	// 4. Heavy armored wrecker recovery body & rear tailboard.
	bodyLen := d * 0.52
	bodyZ := -d * 0.21
	bodyH := h * 0.38
	for _, side := range []float64{-1, 1} {
		// Side equipment compartments.
		b.slot(mcrntMatBody).addBox(mcrntVec3{side * w * 0.36, deckTopY + bodyH*0.46, bodyZ}, mcrntVec3{w * 0.26, bodyH * 0.92, bodyLen})
		b.slot(mcrntMatAccent).addBox(mcrntVec3{side * w * 0.495, deckTopY + bodyH*0.46, bodyZ}, mcrntVec3{0.025, bodyH * 0.72, bodyLen * 0.88})
		b.slot(mcrntMatChrome).addBox(mcrntVec3{side * w * 0.505, deckTopY + bodyH*0.86, bodyZ}, mcrntVec3{0.025, 0.08, bodyLen * 0.92})
	}
	// Center deck bed & armored rear tailboard with hazard chevrons.
	b.slot(mcrntMatChassis).addBox(mcrntVec3{0, deckTopY + 0.08, bodyZ}, mcrntVec3{w * 0.50, 0.16, bodyLen})
	tailZ := bodyZ - bodyLen*0.5
	b.slot(mcrntMatAccent).addBox(mcrntVec3{0, deckTopY + bodyH*0.36, tailZ}, mcrntVec3{w * 0.96, bodyH * 0.72, 0.24})
	mcrntAddHazardStrip(b, mcrntVec3{0, deckTopY + bodyH*0.24, tailZ - 0.13}, w*0.84, 0.18, 0.025, 10, true)
	for _, side := range []float64{-1, 1} {
		b.slot(mcrntMatBeacon).addBox(mcrntVec3{side * w * 0.40, deckTopY + bodyH*0.58, tailZ - 0.13}, mcrntVec3{0.20, 0.12, 0.03})
	}

	// 5. Rear & mid-body heavy spade stabilizer outriggers.
	for _, oz := range []float64{bodyZ + bodyLen*0.34, tailZ + 0.22} {
		mcrntAddOutriggerPair(b, oz, deckY+0.12, w, opts.Outriggers, 1.05)
	}

	// 6. Under-lift wheel stinger / tow crossbar extending behind rear tailboard.
	stingerY := wheelR * 0.78
	stingerLen := d * 0.14
	b.slot(mcrntMatChassis).addBox(mcrntVec3{0, stingerY, tailZ - stingerLen*0.5}, mcrntVec3{0.28, 0.22, stingerLen})
	// Crossbar & wheel forks.
	crossZ := tailZ - stingerLen
	b.slot(mcrntMatHazardYellow).addBox(mcrntVec3{0, stingerY, crossZ}, mcrntVec3{w * 0.68, 0.14, 0.16})
	for _, side := range []float64{-1, 1} {
		b.slot(mcrntMatChrome).addBox(mcrntVec3{side * w * 0.30, stingerY, crossZ - 0.24}, mcrntVec3{0.10, 0.10, 0.44})
	}
	// Under-lift tilt hydraulic cylinder.
	mcrntAddHydraulicRam(b, mcrntVec3{0, deckTopY + 0.12, tailZ - 0.04}, mcrntVec3{0, stingerY + 0.10, crossZ + 0.20}, 0.065, 0.040)

	// 7. Heavy rotator slewing turret, dual winches & twin-stage angled recovery boom.
	turretZ := bodyZ - bodyLen*0.04
	slewY := deckTopY + 0.16
	b.slot(mcrntMatChassis).addCylinder(mcrntVec3{0, slewY, turretZ}, w*0.34, 0.22, 18)

	// Default wrecker boom points aft (-Z when slew=0), rotatable 360 deg via -yaw.
	frame := mcrntFrame{
		origin: mcrntVec3{0, slewY + 0.22, turretZ},
		yaw:    (opts.Slew + 180.0) * math.Pi / 180.0,
	}

	frame.addBox(b.slot(mcrntMatAccent), mcrntVec3{0, 0.22, 0}, mcrntVec3{w * 0.62, 0.44, 1.55})
	// Heavy boom pivot cheeks.
	heelLocal := mcrntVec3{0, 0.78, -0.35}
	for _, side := range []float64{-1, 1} {
		frame.addBox(b.slot(mcrntMatBody), mcrntVec3{side * 0.34, 0.56, -0.30}, mcrntVec3{0.12, 0.88, 0.72})
	}
	// Dual planetary recovery winch drums side-by-side.
	for _, side := range []float64{-1, 1} {
		mcrntAddWinchDrum(b, frame, mcrntVec3{side * 0.24, 0.64, -0.92}, 0.18, 0.32, cableTurns)
	}

	// Twin-stage heavy recovery boom elevated at -elev.
	elevRad := opts.Elev * math.Pi / 180.0
	boomDir := mcrntVec3{0, math.Sin(elevRad), math.Cos(elevRad)}
	boomUp := mcrntVec3{0, math.Cos(elevRad), -math.Sin(elevRad)}
	boomRight := mcrntVec3{1, 0, 0}

	s1Len := d * 0.38
	s2Len := d * 0.24
	s1Center := heelLocal.add(boomDir.scale(s1Len * 0.5))
	frame.addBasisBox(b.slot(mcrntMatBody), s1Center, boomRight, boomUp, boomDir, mcrntVec3{0.56, 0.52, s1Len})
	s1End := heelLocal.add(boomDir.scale(s1Len))
	frame.addBasisBox(b.slot(mcrntMatChrome), s1End, boomRight, boomUp, boomDir, mcrntVec3{0.62, 0.58, 0.20})

	s2Start := s1End.sub(boomDir.scale(0.12))
	s2Center := s2Start.add(boomDir.scale(s2Len * 0.5))
	frame.addBasisBox(b.slot(mcrntMatAccent), s2Center, boomRight, boomUp, boomDir, mcrntVec3{0.44, 0.40, s2Len})
	s2Tip := s2Start.add(boomDir.scale(s2Len))

	// Twin parallel heavy luffing hydraulic cylinders flanking the boom.
	for _, side := range []float64{-1, 1} {
		r0 := frame.toWorld(mcrntVec3{side * 0.40, 0.26, 0.56})
		r1 := frame.toWorld(heelLocal.add(boomDir.scale(s1Len * 0.52)).add(mcrntVec3{side * 0.36, 0, 0}).sub(boomUp.scale(0.18)))
		mcrntAddHydraulicRam(b, r0, r1, 0.095, 0.060)
	}

	// Dual-sheave recovery head & dual hanging tow cables + hooks.
	frame.addBasisBox(b.slot(mcrntMatChassis), s2Tip.add(boomDir.scale(0.16)), boomRight, boomUp, boomDir, mcrntVec3{0.54, 0.42, 0.40})
	for _, side := range []float64{-1, 1} {
		tipW := frame.toWorld(s2Tip.add(boomDir.scale(0.24)).add(mcrntVec3{side * 0.16, 0, 0}).sub(boomUp.scale(0.10)))
		drop := math.Min(math.Max(1.2, tipW.Y*0.40), tipW.Y-0.95)
		if drop < 0.55 {
			drop = math.Max(0.35, tipW.Y-0.80)
		}
		mcrntAddHangingHookAssembly(b, tipW, mcrntVec3{tipW.X, tipW.Y - drop, tipW.Z}, 0.18)
	}
}

// ============================================================================
// Shared Crane & Truck Component Builders
// ============================================================================

// mcrntAddHeavyWheel builds a heavy commercial/off-road truck tire resting at y=0,
// with tread lugs, steel rim, chrome hub, and lug bolts.
func mcrntAddHeavyWheel(b *mcrntBuilder, center mcrntVec3, radius, width float64, outerPosX bool, treadPhase float64) {
	dir := 1.0
	if !outerPosX {
		dir = -1.0
	}
	halfW := width * 0.5
	p0 := mcrntVec3{center.X - halfW, center.Y, center.Z}
	p1 := mcrntVec3{center.X + halfW, center.Y, center.Z}

	// Main rubber tire carcass.
	tireR := radius * 0.96
	b.slot(mcrntMatRubber).addBeam(p0, p1, tireR, 18)

	// Deep tread lugs around circumference (ensuring outer radius reaches `radius` at y=0).
	lugCount := 14
	lugH := radius - tireR
	lugLen := (2 * math.Pi * tireR / float64(lugCount)) * 0.42
	for i := 0; i < lugCount; i++ {
		ang := treadPhase + 2*math.Pi*float64(i)/float64(lugCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mcrntVec3{0, ca, sa}
		tangent := mcrntVec3{0, -sa, ca}
		right := mcrntVec3{1, 0, 0}
		lugCenter := center.add(radial.scale(tireR + lugH*0.5))
		b.slot(mcrntMatRubber).addBasisBox(lugCenter, right, radial, tangent, mcrntVec3{width * 0.90, lugH, lugLen})
	}

	// Steel rim & chrome outer hubcap.
	rimR := radius * 0.54
	b.slot(mcrntMatChassis).addBeam(
		mcrntVec3{center.X - halfW*1.02, center.Y, center.Z},
		mcrntVec3{center.X + halfW*1.02, center.Y, center.Z},
		rimR, 14,
	)
	hubStart := mcrntVec3{center.X + dir*(halfW*0.70), center.Y, center.Z}
	hubEnd := mcrntVec3{center.X + dir*(halfW*1.08), center.Y, center.Z}
	b.slot(mcrntMatChrome).addBeam(hubStart, hubEnd, rimR*0.44, 10)
}

// mcrntAddOutriggerPair builds left/right H-beam stabilizing outriggers.
// When deployed is true, beams extend laterally and vertical jacks plant pads flush at y=0.
func mcrntAddOutriggerPair(b *mcrntBuilder, z, beamY, chassisW float64, deployed bool, extendDist float64) {
	// Cross-chassis outrigger box housing.
	b.slot(mcrntMatChassis).addBox(mcrntVec3{0, beamY, z}, mcrntVec3{chassisW * 0.94, 0.28, 0.34})
	for _, side := range []float64{-1, 1} {
		if deployed {
			innerX := side * chassisW * 0.44
			outerX := side * (chassisW*0.48 + extendDist)
			midX := (innerX + outerX) * 0.5
			beamLen := math.Abs(outerX - innerX)
			// Telescoping outrigger horizontal beam.
			b.slot(mcrntMatBody).addBox(mcrntVec3{midX, beamY, z}, mcrntVec3{beamLen, 0.22, 0.24})
			mcrntAddHazardStrip(b, mcrntVec3{midX, beamY, z + 0.125}, beamLen*0.72, 0.10, 0.02, 6, true)
			mcrntAddHazardStrip(b, mcrntVec3{midX, beamY, z - 0.125}, beamLen*0.72, 0.10, 0.02, 6, true)

			// Vertical hydraulic jack housing & chrome rod planting footpad at y=0.
			padH := 0.08
			padW := 0.54
			jackTopY := beamY + 0.26
			jackMidY := beamY * 0.48
			b.slot(mcrntMatChassis).addCylinder(mcrntVec3{outerX, jackMidY, z}, 0.105, jackTopY-jackMidY, 12)
			b.slot(mcrntMatChrome).addCylinder(mcrntVec3{outerX, padH, z}, 0.068, jackMidY-padH+0.02, 10)
			// Ground stabilizer pad resting at y=0.
			b.slot(mcrntMatHazardBlack).addBox(mcrntVec3{outerX, padH * 0.5, z}, mcrntVec3{padW, padH, padW})
			b.slot(mcrntMatHazardYellow).addBox(mcrntVec3{outerX, padH + 0.015, z}, mcrntVec3{padW * 0.78, 0.03, padW * 0.78})
		} else {
			// Stowed outrigger end-cap & folded jack stowed well above ground.
			stowX := side * (chassisW*0.48 + 0.08)
			b.slot(mcrntMatHazardYellow).addBox(mcrntVec3{stowX, beamY, z}, mcrntVec3{0.16, 0.26, 0.28})
			b.slot(mcrntMatHazardBlack).addBox(mcrntVec3{stowX + side*0.09, beamY - 0.04, z}, mcrntVec3{0.05, 0.34, 0.32})
		}
	}
}

// mcrntAddHydraulicRam builds a two-part hydraulic cylinder (gunmetal barrel + chrome piston rod).
func mcrntAddHydraulicRam(b *mcrntBuilder, base, tip mcrntVec3, barrelR, rodR float64) {
	delta := tip.sub(base)
	length := delta.length()
	if length <= 1e-4 {
		return
	}
	mid := base.add(delta.scale(0.56))
	// Gunmetal cylinder barrel + end clevis collar.
	b.slot(mcrntMatChassis).addBeam(base, mid, barrelR, 12)
	b.slot(mcrntMatAccent).addBeam(mid.sub(delta.scale(0.04)), mid.add(delta.scale(0.02)), barrelR*1.16, 12)
	// Polished chrome piston rod.
	b.slot(mcrntMatChrome).addBeam(mid, tip, rodR, 10)
}

// mcrntAddWinchDrum builds a steel hoist drum with end flanges and wrapped cable coils.
func mcrntAddWinchDrum(b *mcrntBuilder, frame mcrntFrame, center mcrntVec3, radius, width float64, turns int) {
	halfW := width * 0.5
	p0 := frame.toWorld(center.add(mcrntVec3{-halfW, 0, 0}))
	p1 := frame.toWorld(center.add(mcrntVec3{halfW, 0, 0}))
	b.slot(mcrntMatChassis).addBeam(p0, p1, radius*0.78, 12)
	// Left & right drum flanges.
	for _, side := range []float64{-1, 1} {
		f0 := frame.toWorld(center.add(mcrntVec3{side * (halfW - 0.03), 0, 0}))
		f1 := frame.toWorld(center.add(mcrntVec3{side * (halfW + 0.02), 0, 0}))
		b.slot(mcrntMatAccent).addBeam(f0, f1, radius*1.12, 12)
	}
	// Wrapped steel cable coils along the drum.
	if turns < 2 {
		turns = 2
	}
	span := width * 0.80
	for i := 0; i < turns; i++ {
		t := (float64(i) + 0.5) / float64(turns)
		cx := -span*0.5 + t*span
		c0 := frame.toWorld(center.add(mcrntVec3{cx - 0.014, 0, 0}))
		c1 := frame.toWorld(center.add(mcrntVec3{cx + 0.014, 0, 0}))
		b.slot(mcrntMatChrome).addBeam(c0, c1, radius*0.92, 10)
	}
}

// mcrntAddHangingHookAssembly adds twin vertical steel wire ropes, a hazard-striped
// sheave hook block, and a forged chrome crane J-hook hanging strictly along -Y.
func mcrntAddHangingHookAssembly(b *mcrntBuilder, top, blockTop mcrntVec3, scale float64) {
	// Twin vertical steel hoist wire ropes.
	for _, off := range []float64{-scale * 0.28, scale * 0.28} {
		b.slot(mcrntMatChassis).addBeam(
			mcrntVec3{top.X + off, top.Y, top.Z},
			mcrntVec3{blockTop.X + off, blockTop.Y, blockTop.Z},
			math.Max(0.014, scale*0.065), 6,
		)
	}

	// Heavy sheave hook block with yellow/black hazard stripes.
	blockH := scale * 1.45
	blockW := scale * 1.15
	blockD := scale * 0.72
	blockCenter := mcrntVec3{blockTop.X, blockTop.Y - blockH*0.5, blockTop.Z}
	b.slot(mcrntMatHazardYellow).addBox(blockCenter, mcrntVec3{blockW, blockH, blockD})
	b.slot(mcrntMatHazardBlack).addBox(mcrntVec3{blockCenter.X, blockCenter.Y, blockCenter.Z + blockD*0.51}, mcrntVec3{blockW * 0.86, blockH * 0.28, 0.02})
	b.slot(mcrntMatHazardBlack).addBox(mcrntVec3{blockCenter.X, blockCenter.Y, blockCenter.Z - blockD*0.51}, mcrntVec3{blockW * 0.86, blockH * 0.28, 0.02})

	// Swivel nut & forged chrome J-hook below block.
	shankTop := mcrntVec3{blockTop.X, blockTop.Y - blockH, blockTop.Z}
	shankBot := mcrntVec3{blockTop.X, shankTop.Y - scale*0.55, blockTop.Z}
	b.slot(mcrntMatChrome).addBeam(shankTop, shankBot, scale*0.18, 10)

	// Curved J-hook built from 4 forged chrome segments.
	p0 := shankBot
	p1 := p0.add(mcrntVec3{0, -scale * 0.42, scale * 0.14})
	p2 := p0.add(mcrntVec3{0, -scale * 0.56, scale * 0.50})
	p3 := p0.add(mcrntVec3{0, -scale * 0.30, scale * 0.72})
	p4 := p0.add(mcrntVec3{0, -scale * 0.04, scale * 0.58})
	hookR := scale * 0.14
	b.slot(mcrntMatChrome).addBeam(p0, p1, hookR, 8)
	b.slot(mcrntMatChrome).addBeam(p1, p2, hookR*0.95, 8)
	b.slot(mcrntMatChrome).addBeam(p2, p3, hookR*0.85, 8)
	b.slot(mcrntMatChrome).addBeam(p3, p4, hookR*0.70, 8)
}

func mcrntAddHazardStrip(b *mcrntBuilder, center mcrntVec3, length, height, depth float64, stripes int, alongX bool) {
	if stripes < 2 {
		stripes = 2
	}
	seg := length / float64(stripes)
	for i := 0; i < stripes; i++ {
		slot := mcrntMatHazardYellow
		if i%2 == 1 {
			slot = mcrntMatHazardBlack
		}
		off := -length*0.5 + (float64(i)+0.5)*seg
		if alongX {
			b.slot(slot).addBox(mcrntVec3{center.X + off, center.Y, center.Z}, mcrntVec3{seg * 0.98, height, depth})
		} else {
			b.slot(slot).addBox(mcrntVec3{center.X, center.Y, center.Z + off}, mcrntVec3{depth, height, seg * 0.98})
		}
	}
}

// ============================================================================
// Slewing Frame Helper
// ============================================================================

type mcrntFrame struct {
	origin mcrntVec3
	yaw    float64
}

func (f mcrntFrame) toWorld(local mcrntVec3) mcrntVec3 {
	cy, sy := math.Cos(f.yaw), math.Sin(f.yaw)
	return mcrntVec3{
		X: f.origin.X + local.X*cy + local.Z*sy,
		Y: f.origin.Y + local.Y,
		Z: f.origin.Z - local.X*sy + local.Z*cy,
	}
}

func (f mcrntFrame) dirToWorld(local mcrntVec3) mcrntVec3 {
	cy, sy := math.Cos(f.yaw), math.Sin(f.yaw)
	return mcrntVec3{
		X: local.X*cy + local.Z*sy,
		Y: local.Y,
		Z: -local.X*sy + local.Z*cy,
	}
}

func (f mcrntFrame) addBox(sm *mcrntSubmesh, localCenter, size mcrntVec3) {
	sm.addOrientedBox(f.toWorld(localCenter), size, 0, f.yaw)
}

func (f mcrntFrame) addBasisBox(sm *mcrntSubmesh, localCenter, localRight, localUp, localForward, size mcrntVec3) {
	sm.addBasisBox(
		f.toWorld(localCenter),
		f.dirToWorld(localRight),
		f.dirToWorld(localUp),
		f.dirToWorld(localForward),
		size,
	)
}

func (f mcrntFrame) addHazardStrip(b *mcrntBuilder, localCenter mcrntVec3, length, height, depth float64, stripes int) {
	if stripes < 2 {
		stripes = 2
	}
	seg := length / float64(stripes)
	for i := 0; i < stripes; i++ {
		slot := mcrntMatHazardYellow
		if i%2 == 1 {
			slot = mcrntMatHazardBlack
		}
		off := -length*0.5 + (float64(i)+0.5)*seg
		f.addBox(b.slot(slot), mcrntVec3{localCenter.X + off, localCenter.Y, localCenter.Z}, mcrntVec3{seg * 0.98, height, depth})
	}
}

// ============================================================================
// Geometry Primitives & Submesh Builder
// ============================================================================

type mcrntVec3 struct {
	X, Y, Z float64
}

func (v mcrntVec3) add(o mcrntVec3) mcrntVec3 {
	return mcrntVec3{v.X + o.X, v.Y + o.Y, v.Z + o.Z}
}

func (v mcrntVec3) sub(o mcrntVec3) mcrntVec3 {
	return mcrntVec3{v.X - o.X, v.Y - o.Y, v.Z - o.Z}
}

func (v mcrntVec3) scale(s float64) mcrntVec3 {
	return mcrntVec3{v.X * s, v.Y * s, v.Z * s}
}

func (v mcrntVec3) cross(o mcrntVec3) mcrntVec3 {
	return mcrntVec3{
		v.Y*o.Z - v.Z*o.Y,
		v.Z*o.X - v.X*o.Z,
		v.X*o.Y - v.Y*o.X,
	}
}

func (v mcrntVec3) length() float64 {
	return math.Sqrt(v.X*v.X + v.Y*v.Y + v.Z*v.Z)
}

func (v mcrntVec3) normalize() mcrntVec3 {
	l := v.length()
	if l <= 1e-12 {
		return mcrntVec3{0, 1, 0}
	}
	return mcrntVec3{v.X / l, v.Y / l, v.Z / l}
}

type mcrntSubmesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (m *mcrntSubmesh) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: m.pos,
		Normals:   m.nrm,
		UVs:       m.uv,
		Indices:   authorwinding.WithArea(m.pos, m.idx),
	})
}

func (m *mcrntSubmesh) addVertex(p, n mcrntVec3, u, v float64) uint32 {
	nn := n.normalize()
	id := uint32(len(m.pos))
	m.pos = append(m.pos, math3d.Vec3{X: float32(p.X), Y: float32(p.Y), Z: float32(p.Z)})
	m.nrm = append(m.nrm, math3d.Vec3{X: float32(nn.X), Y: float32(nn.Y), Z: float32(nn.Z)})
	m.uv = append(m.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (m *mcrntSubmesh) addQuad(p0, p1, p2, p3 mcrntVec3, u0, v0, u1, v1 float64) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.length() <= 1e-12 {
		n = p2.sub(p0).cross(p3.sub(p0))
	}
	if n.length() <= 1e-12 {
		return
	}
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v0)
	i2 := m.addVertex(p2, n, u1, v1)
	i3 := m.addVertex(p3, n, u0, v1)
	m.idx = append(m.idx, i0, i1, i2, i0, i2, i3)
}

func (m *mcrntSubmesh) addTri(p0, p1, p2 mcrntVec3, u0, v0, u1, v1, u2, v2 float64) {
	n := p1.sub(p0).cross(p2.sub(p0))
	if n.length() <= 1e-12 {
		return
	}
	i0 := m.addVertex(p0, n, u0, v0)
	i1 := m.addVertex(p1, n, u1, v1)
	i2 := m.addVertex(p2, n, u2, v2)
	m.idx = append(m.idx, i0, i1, i2)
}

func (m *mcrntSubmesh) addBox(center, size mcrntVec3) {
	m.addOrientedBox(center, size, 0, 0)
}

func (m *mcrntSubmesh) addOrientedBox(center, size mcrntVec3, pitchX, yawY float64) {
	cx, sx := math.Cos(pitchX), math.Sin(pitchX)
	cy, sy := math.Cos(yawY), math.Sin(yawY)

	rot := func(lx, ly, lz float64) mcrntVec3 {
		y1 := ly*cx - lz*sx
		z1 := ly*sx + lz*cx
		x2 := lx*cy + z1*sy
		z2 := -lx*sy + z1*cy
		return mcrntVec3{x2, y1, z2}
	}
	m.addBasisBox(center, rot(1, 0, 0), rot(0, 1, 0), rot(0, 0, 1), size)
}

func (m *mcrntSubmesh) addBasisBox(center, right, up, forward, size mcrntVec3) {
	hx, hy, hz := size.X*0.5, size.Y*0.5, size.Z*0.5
	if hx <= 1e-6 || hy <= 1e-6 || hz <= 1e-6 {
		return
	}
	r := right.normalize()
	u := up.normalize()
	f := forward.normalize()

	pt := func(lx, ly, lz float64) mcrntVec3 {
		return center.add(r.scale(lx)).add(u.scale(ly)).add(f.scale(lz))
	}

	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	m.addQuad(p001, p101, p111, p011, 0, 0, 1, 1) // +F
	m.addQuad(p100, p000, p010, p110, 0, 0, 1, 1) // -F
	m.addQuad(p101, p100, p110, p111, 0, 0, 1, 1) // +R
	m.addQuad(p000, p001, p011, p010, 0, 0, 1, 1) // -R
	m.addQuad(p011, p111, p110, p010, 0, 0, 1, 1) // +U
	m.addQuad(p000, p100, p101, p001, 0, 0, 1, 1) // -U
}

func (m *mcrntSubmesh) addCylinder(baseCenter mcrntVec3, radius, height float64, segs int) {
	if radius <= 1e-6 || height <= 1e-6 || segs < 3 {
		return
	}
	y0 := baseCenter.Y
	y1 := baseCenter.Y + height
	topCenter := mcrntVec3{baseCenter.X, y1, baseCenter.Z}
	botCenter := mcrntVec3{baseCenter.X, y0, baseCenter.Z}

	for i := 0; i < segs; i++ {
		a0 := 2 * math.Pi * float64(i) / float64(segs)
		a1 := 2 * math.Pi * float64(i+1) / float64(segs)
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)

		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		p00 := mcrntVec3{baseCenter.X + radius*c0, y0, baseCenter.Z + radius*s0}
		p10 := mcrntVec3{baseCenter.X + radius*c1, y0, baseCenter.Z + radius*s1}
		p11 := mcrntVec3{baseCenter.X + radius*c1, y1, baseCenter.Z + radius*s1}
		p01 := mcrntVec3{baseCenter.X + radius*c0, y1, baseCenter.Z + radius*s0}

		n0 := mcrntVec3{c0, 0, s0}
		n1 := mcrntVec3{c1, 0, s1}

		i0 := m.addVertex(p00, n0, u0, 0)
		i1 := m.addVertex(p10, n1, u1, 0)
		i2 := m.addVertex(p11, n1, u1, 1)
		i3 := m.addVertex(p01, n0, u0, 1)
		m.idx = append(m.idx, i0, i2, i1, i0, i3, i2)

		m.addTri(topCenter, p11, p01, 0.5, 0.5, 0.5+0.5*c1, 0.5+0.5*s1, 0.5+0.5*c0, 0.5+0.5*s0)
		m.addTri(botCenter, p00, p10, 0.5, 0.5, 0.5+0.5*c0, 0.5+0.5*s0, 0.5+0.5*c1, 0.5+0.5*s1)
	}
}

func (m *mcrntSubmesh) addDome(baseCenter mcrntVec3, radius float64, segs, rings int) {
	if radius <= 1e-6 || segs < 3 || rings < 2 {
		return
	}
	for r := 0; r < rings; r++ {
		phi0 := (math.Pi * 0.5) * float64(r) / float64(rings)
		phi1 := (math.Pi * 0.5) * float64(r+1) / float64(rings)
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		for i := 0; i < segs; i++ {
			t0 := 2 * math.Pi * float64(i) / float64(segs)
			t1 := 2 * math.Pi * float64(i+1) / float64(segs)
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)

			pt := func(phi, theta float64) (mcrntVec3, mcrntVec3) {
				cp, sp := math.Cos(phi), math.Sin(phi)
				ct, st := math.Cos(theta), math.Sin(theta)
				n := mcrntVec3{cp * ct, sp, cp * st}
				return baseCenter.add(n.scale(radius)), n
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

func (m *mcrntSubmesh) addBeam(p0, p1 mcrntVec3, radius float64, segs int) {
	axis := p1.sub(p0)
	length := axis.length()
	if length <= 1e-6 || radius <= 1e-6 || segs < 3 {
		return
	}
	dir := axis.scale(1.0 / length)
	up := mcrntVec3{0, 1, 0}
	if math.Abs(dir.Y) > 0.92 {
		up = mcrntVec3{1, 0, 0}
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

		q00 := p0.add(n0.scale(radius))
		q10 := p0.add(n1.scale(radius))
		q11 := p1.add(n1.scale(radius))
		q01 := p1.add(n0.scale(radius))

		i0 := m.addVertex(q00, n0, u0, 0)
		i1 := m.addVertex(q10, n1, u1, 0)
		i2 := m.addVertex(q11, n1, u1, 1)
		i3 := m.addVertex(q01, n0, u0, 1)
		m.idx = append(m.idx, i0, i1, i2, i0, i2, i3)

		m.addTri(p1, q01, q11, 0.5, 0.5, 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0), 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1))
		m.addTri(p0, q10, q00, 0.5, 0.5, 0.5+0.5*math.Cos(a1), 0.5+0.5*math.Sin(a1), 0.5+0.5*math.Cos(a0), 0.5+0.5*math.Sin(a0))
	}
}

type mcrntBuilder struct {
	slots [mcrntMatCount]*mcrntSubmesh
	rng   *mcrntRNG
}

func mcrntNewBuilder(seed int64) *mcrntBuilder {
	b := &mcrntBuilder{rng: mcrntNewRNG(seed)}
	for i := mcrntMatSlot(0); i < mcrntMatCount; i++ {
		b.slots[i] = &mcrntSubmesh{}
	}
	return b
}

func (b *mcrntBuilder) slot(s mcrntMatSlot) *mcrntSubmesh {
	return b.slots[s]
}

func (b *mcrntBuilder) ground() {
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

type mcrntRNG struct {
	state uint64
}

func mcrntNewRNG(seed int64) *mcrntRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcrntRNG{state: s}
}

func (r *mcrntRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcrntRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mcrntRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mcrntSRGBToLinear(float64(r) / 255.0),
		mcrntSRGBToLinear(float64(g) / 255.0),
		mcrntSRGBToLinear(float64(b) / 255.0),
	}
}

func mcrntSRGBToLinear(c float64) float64 {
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

func mcrntIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcrntCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcrntCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcrntCleanZero(v[0]), mcrntCleanZero(v[1]), mcrntCleanZero(v[2])}
}

func mcrntWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcranetruck-*.tmp")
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
