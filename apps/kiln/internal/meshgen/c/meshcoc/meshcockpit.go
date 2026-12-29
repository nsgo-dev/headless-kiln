package meshcoc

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mckpDefaultStyle  = "fighter"
	mckpDefaultHUD    = "cyan"
	mckpDefaultCanopy = true
	mckpDefaultSeed   = int64(1)

	mckpMinWidth  = 0.8
	mckpMaxWidth  = 6.0
	mckpMinDepth  = 1.0
	mckpMaxDepth  = 6.0
	mckpMinHeight = 1.0
	mckpMaxHeight = 4.5
)

var MeshcockpitCommand = &clikit.Command{
	Name:    "meshcockpit",
	Summary: "Generate procedural sci-fi cockpit GLBs (fighter, mech, shuttle)",
	Define:  mckpDefine,
}

type mckpOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	HUD    string
	Canopy bool
	Seed   int64
}

type mckpReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	HUD         string     `json:"hud"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Canopy      bool       `json:"canopy"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mckpResult struct {
	clikit.Result
	mckpReport
}

func mckpStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "mech":
		return 2.20, 2.50, 2.40
	case "shuttle":
		return 2.70, 2.60, 2.15
	default: // fighter
		return 1.35, 2.35, 1.45
	}
}

func mckpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		hud     string
		canopy  bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mckpDefaultStyle, "cockpit `style`: fighter, mech, or shuttle")
	fs.Float64Var(&width, "width", 0, "cockpit interior `width` in meters (0 = style default, or 0.8..6.0)")
	fs.Float64Var(&depth, "depth", 0, "cockpit interior `depth` in meters (0 = style default, or 1.0..6.0)")
	fs.Float64Var(&height, "height", 0, "cockpit interior `height` in meters (0 = style default, or 1.0..4.5)")
	fs.StringVar(&hud, "hud", mckpDefaultHUD, "HUD and screen emissive `palette`: cyan, green, or amber")
	fs.BoolVar(&canopy, "canopy", mckpDefaultCanopy, "include armored canopy coaming, roll cage, or overhead switch panel")
	fs.Int64Var(&seed, "seed", mckpDefaultSeed, "deterministic PRNG `seed` for switch and indicator variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cockpit takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cockpit needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "fighter", "mech", "shuttle":
		default:
			return clikit.Usagef("-style must be fighter, mech, or shuttle, got %q", style)
		}

		hud = strings.ToLower(strings.TrimSpace(hud))
		switch hud {
		case "cyan", "green", "amber":
		default:
			return clikit.Usagef("-hud must be cyan, green, or amber, got %q", hud)
		}

		defW, defD, defH := mckpStyleDefaults(style)
		if !mckpIsFinite(width) || width < 0 || (width > 0 && (width < mckpMinWidth || width > mckpMaxWidth)) {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", mckpMinWidth, mckpMaxWidth, width)
		}
		if !mckpIsFinite(depth) || depth < 0 || (depth > 0 && (depth < mckpMinDepth || depth > mckpMaxDepth)) {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", mckpMinDepth, mckpMaxDepth, depth)
		}
		if !mckpIsFinite(height) || height < 0 || (height > 0 && (height < mckpMinHeight || height > mckpMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mckpMinHeight, mckpMaxHeight, height)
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

		opts := mckpOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			HUD:    hud,
			Canopy: canopy,
			Seed:   seed,
		}

		rep, err := mckpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mckpResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshcockpit"},
			mckpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, hud=%s, width=%.2f, depth=%.2f, height=%.2f, canopy=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.HUD, rep.Width, rep.Depth, rep.Height, rep.Canopy, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mckpMaterials struct {
	hull     *mckpSubmesh // Matte dark cockpit charcoal armor, tub, glare shield
	trim     *mckpSubmesh // Anodized gunmetal consoles, bezels, floor ribs, seat frame
	leather  *mckpSubmesh // Padded pilot seat cushions, bolsters, headrest, armrests
	metal    *mckpSubmesh // Brushed titanium levers, rails, pedals, hydraulic linkages
	screen   *mckpSubmesh // Emissive MFD / panoramic monitor displays
	hudGlass *mckpSubmesh // Transparent angled HUD combiner glass
	warning  *mckpSubmesh // Emissive red master caution buttons, arming switches, ejection handles
}

func mckpBuild(opts mckpOptions) (*scenemodel.Built, mckpReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mckpDefaultStyle
	}
	switch style {
	case "fighter", "mech", "shuttle":
	default:
		return nil, mckpReport{}, fmt.Errorf("gen mesh cockpit: unsupported style %q", opts.Style)
	}

	hud := strings.ToLower(strings.TrimSpace(opts.HUD))
	if hud == "" {
		hud = mckpDefaultHUD
	}
	switch hud {
	case "cyan", "green", "amber":
	default:
		return nil, mckpReport{}, fmt.Errorf("gen mesh cockpit: unsupported hud palette %q", opts.HUD)
	}

	defW, defD, defH := mckpStyleDefaults(style)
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
	if !mckpIsFinite(w) || w < mckpMinWidth || w > mckpMaxWidth {
		return nil, mckpReport{}, fmt.Errorf("gen mesh cockpit: width out of range: %v", w)
	}
	if !mckpIsFinite(d) || d < mckpMinDepth || d > mckpMaxDepth {
		return nil, mckpReport{}, fmt.Errorf("gen mesh cockpit: depth out of range: %v", d)
	}
	if !mckpIsFinite(h) || h < mckpMinHeight || h > mckpMaxHeight {
		return nil, mckpReport{}, fmt.Errorf("gen mesh cockpit: height out of range: %v", h)
	}

	opts.Style = style
	opts.HUD = hud
	opts.Width = w
	opts.Depth = d
	opts.Height = h

	mats := &mckpMaterials{
		hull:     &mckpSubmesh{},
		trim:     &mckpSubmesh{},
		leather:  &mckpSubmesh{},
		metal:    &mckpSubmesh{},
		screen:   &mckpSubmesh{},
		hudGlass: &mckpSubmesh{},
		warning:  &mckpSubmesh{},
	}
	rng := mckpNewRNG(opts.Seed)

	switch style {
	case "fighter":
		mckpBuildFighter(opts, rng, mats)
	case "mech":
		mckpBuildMech(opts, rng, mats)
	case "shuttle":
		mckpBuildShuttle(opts, rng, mats)
	}

	// Ground the entire assembly cleanly so minY == 0.
	mckpGroundAssembly(mats)

	screenBase, screenEmissive, glassBase, glassEmissive := mckpHUDColors(hud)

	// Style-specific subtle hull and leather tones for distinct silhouettes.
	hullCol := math3d.Vec4{X: 0.12, Y: 0.13, Z: 0.15, W: 1.0}
	trimCol := math3d.Vec4{X: 0.25, Y: 0.28, Z: 0.32, W: 1.0}
	leatherCol := math3d.Vec4{X: 0.16, Y: 0.14, Z: 0.13, W: 1.0}
	switch style {
	case "mech":
		hullCol = math3d.Vec4{X: 0.14, Y: 0.15, Z: 0.14, W: 1.0}    // Heavy military charcoal-olive
		trimCol = math3d.Vec4{X: 0.29, Y: 0.30, Z: 0.28, W: 1.0}    // Industrial gunmetal
		leatherCol = math3d.Vec4{X: 0.20, Y: 0.15, Z: 0.11, W: 1.0} // Rugged saddle-brown padding
	case "shuttle":
		hullCol = math3d.Vec4{X: 0.16, Y: 0.18, Z: 0.21, W: 1.0}    // Orbital slate charcoal
		trimCol = math3d.Vec4{X: 0.34, Y: 0.37, Z: 0.42, W: 1.0}    // Brushed aerospace alloy panels
		leatherCol = math3d.Vec4{X: 0.14, Y: 0.16, Z: 0.20, W: 1.0} // Deep navy-charcoal flight upholstery
	}

	matDefs := []struct {
		sub *mckpSubmesh
		mat scenemodel.Material
	}{
		{
			sub: mats.hull,
			mat: scenemodel.Material{
				Name:      "cockpit_hull",
				BaseColor: hullCol,
				Roughness: 0.72,
				Metallic:  0.24,
			},
		},
		{
			sub: mats.trim,
			mat: scenemodel.Material{
				Name:      "cockpit_trim",
				BaseColor: trimCol,
				Roughness: 0.48,
				Metallic:  0.62,
			},
		},
		{
			sub: mats.leather,
			mat: scenemodel.Material{
				Name:      "cockpit_leather",
				BaseColor: leatherCol,
				Roughness: 0.68,
				Metallic:  0.04,
			},
		},
		{
			sub: mats.metal,
			mat: scenemodel.Material{
				Name:      "cockpit_metal",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.79, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.88,
			},
		},
		{
			sub: mats.screen,
			mat: scenemodel.Material{
				Name:      "cockpit_screen",
				BaseColor: screenBase,
				Emissive:  screenEmissive,
				Roughness: 0.18,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.hudGlass,
			mat: scenemodel.Material{
				Name:        "cockpit_hud_glass",
				BaseColor:   glassBase,
				Emissive:    glassEmissive,
				Roughness:   0.08,
				Metallic:    0.05,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: mats.warning,
			mat: scenemodel.Material{
				Name:      "cockpit_warning",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.14, Z: 0.12, W: 1.0},
				Emissive:  math3d.Vec3{X: 1.10, Y: 0.12, Z: 0.08},
				Roughness: 0.30,
				Metallic:  0.10,
			},
		},
	}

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
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("cockpit")
	if err := root.AddChild(node); err != nil {
		return nil, mckpReport{}, fmt.Errorf("gen mesh cockpit: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cockpit": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cockpit",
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

	rep := mckpReport{
		Style:       style,
		HUD:         hud,
		Width:       w,
		Depth:       d,
		Height:      h,
		Canopy:      opts.Canopy,
		Seed:        opts.Seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mckpCleanVec3(bMin),
		BoundsMax:   mckpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mckpWriteGLB(outPath string, opts mckpOptions) (mckpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mckpReport{}, errors.New("gen mesh cockpit: output path is required")
	}
	built, rep, err := mckpBuild(opts)
	if err != nil {
		return mckpReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mckpReport{}, fmt.Errorf("gen mesh cockpit: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mckpReport{}, fmt.Errorf("gen mesh cockpit: mkdir: %w", err)
	}
	if err := mckpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mckpReport{}, fmt.Errorf("gen mesh cockpit: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mckpHUDColors(hud string) (screenBase math3d.Vec4, screenEmissive math3d.Vec3, glassBase math3d.Vec4, glassEmissive math3d.Vec3) {
	switch hud {
	case "green":
		return math3d.Vec4{X: 0.12, Y: 0.82, Z: 0.32, W: 1.0},
			math3d.Vec3{X: 0.16, Y: 1.15, Z: 0.36},
			math3d.Vec4{X: 0.18, Y: 0.90, Z: 0.42, W: 0.32},
			math3d.Vec3{X: 0.08, Y: 0.42, Z: 0.16}
	case "amber":
		return math3d.Vec4{X: 0.94, Y: 0.56, Z: 0.10, W: 1.0},
			math3d.Vec3{X: 1.25, Y: 0.68, Z: 0.12},
			math3d.Vec4{X: 0.96, Y: 0.64, Z: 0.18, W: 0.32},
			math3d.Vec3{X: 0.46, Y: 0.26, Z: 0.05}
	default: // cyan
		return math3d.Vec4{X: 0.08, Y: 0.78, Z: 0.92, W: 1.0},
			math3d.Vec3{X: 0.12, Y: 1.05, Z: 1.32},
			math3d.Vec4{X: 0.18, Y: 0.86, Z: 0.96, W: 0.32},
			math3d.Vec3{X: 0.08, Y: 0.36, Z: 0.48}
	}
}

// =============================================================================
// Style 1: Starfighter Single-Seat Cockpit ("fighter")
// =============================================================================

func mckpBuildFighter(opts mckpOptions, rng *mckpRNG, mats *mckpMaterials) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	halfW := w * 0.5
	halfD := d * 0.5
	floorY := 0.10
	wallH := h * 0.54
	wallT := 0.07

	// 1. Armored cockpit tub floor & tapered outer hull walls.
	mats.hull.addTaperedBox(0, floorY*0.5, 0, w*0.86, w, floorY, d*0.92, d)
	// Ribbed anti-slip floor deck plates.
	for i := 0; i < 6; i++ {
		z := -halfD*0.72 + float64(i)*(halfD*0.24)
		mats.trim.addBox(0, floorY+0.008, z, w*0.52, 0.016, 0.08)
	}
	// Left & right armored cockpit side walls (slightly flared outward).
	for _, sign := range []float64{-1, 1} {
		x := sign * (halfW - wallT*0.5)
		mats.hull.addBox(x, floorY+wallH*0.5, 0.04, wallT, wallH, d*0.90)
		// External reinforcement ribs.
		for r := 0; r < 4; r++ {
			rz := -halfD*0.60 + float64(r)*(halfD*0.38)
			mats.trim.addBox(sign*(halfW+0.015), floorY+wallH*0.5, rz, 0.03, wallH*0.86, 0.05)
		}
	}
	// Forward nose bulkhead & rear armored bulkhead.
	mats.hull.addBox(0, floorY+wallH*0.52, -halfD+0.05, w*0.96, wallH*1.04, 0.10)
	mats.hull.addBox(0, floorY+h*0.38, halfD-0.06, w*0.96, h*0.76, 0.12)
	// Rear avionics canisters behind seat.
	for _, sign := range []float64{-1, 1} {
		mats.trim.addBox(sign*(halfW*0.56), floorY+h*0.32, halfD-0.16, w*0.24, h*0.38, 0.10)
		mats.metal.addCylinderY(sign*(halfW*0.30), floorY+0.12, halfD-0.15, 0.032, h*0.52, 10)
	}

	// 2. Contoured reclined ejection seat (centered, positioned aft).
	seatZ := halfD * 0.24
	mckpBuildEjectionSeat(mats, 0, floorY, seatZ, math.Min(w*0.44, 0.62), h*0.72)

	// 3. Left & right wrap-around side consoles with HOTAS controls.
	consoleW := w * 0.21
	consoleH := h * 0.28
	consoleLen := d * 0.62
	consoleY := floorY + consoleH*0.5
	consoleZ := -halfD * 0.04
	for _, sign := range []float64{-1, 1} {
		cx := sign * (halfW - wallT - consoleW*0.5)
		mats.trim.addBox(cx, consoleY, consoleZ, consoleW, consoleH, consoleLen)
		// Angled switch bank deck plate on top of each side console.
		tf := mckpTransform{cx: cx, cy: floorY + consoleH + 0.01, cz: consoleZ, yaw: 0, pitch: 0}
		mckpAddSwitchCluster(mats, rng, tf, consoleW*0.74, consoleLen*0.76, 3, 7)
	}

	// Left console: HOTAS dual throttle quadrant on metallic slide rails.
	thX := -(halfW - wallT - consoleW*0.52)
	thY := floorY + consoleH + 0.02
	thZ := -halfD * 0.18
	mats.hull.addBox(thX, thY+0.025, thZ, consoleW*0.66, 0.05, 0.28)
	for _, rx := range []float64{-0.032, 0.032} {
		mats.metal.addCylinderZ(thX+rx, thY+0.055, thZ-0.11, 0.008, 0.22, 8)
	}
	// Twin throttle stalks + ergonomic split grip.
	mats.metal.addStrut([3]float64{thX - 0.022, thY + 0.05, thZ + 0.02}, [3]float64{thX - 0.022, thY + 0.14, thZ - 0.02}, 0.012, 8)
	mats.metal.addStrut([3]float64{thX + 0.022, thY + 0.05, thZ + 0.01}, [3]float64{thX + 0.022, thY + 0.14, thZ - 0.03}, 0.012, 8)
	mats.hull.addCylinderX(thX-0.068, thY+0.15, thZ-0.025, 0.024, 0.136, 12)
	mats.warning.addBox(thX+0.038, thY+0.165, thZ-0.042, 0.016, 0.016, 0.014)

	// Right console: ergonomic HOTAS flight stick with gimbal boot and weapon trigger.
	stX := halfW - wallT - consoleW*0.52
	stY := floorY + consoleH + 0.02
	stZ := -halfD * 0.14
	mckpBuildFlightStick(mats, stX, stY, stZ, 0.23)

	// 4. Wrap-around front instrument dashboard, 3 MFDs, glare shield & warning strip.
	dashZ := -halfD * 0.56
	dashBaseY := floorY + h*0.24
	dashH := h * 0.30
	dashW := w * 0.84
	// Lower dashboard pedestal.
	mats.hull.addBox(0, floorY+dashH*0.5+h*0.14, dashZ-0.10, dashW*0.92, dashH*1.12, 0.24)
	// Center MFD + canted left & right wing MFD bays.
	mfdW := dashW * 0.29
	mfdH := dashH * 0.78
	mckpAddMFDPanel(mats, mckpTransform{cx: 0, cy: dashBaseY + dashH*0.50, cz: dashZ + 0.02, yaw: 0, pitch: -0.22}, mfdW, mfdH, 0.04)
	mckpAddMFDPanel(mats, mckpTransform{cx: -dashW * 0.31, cy: dashBaseY + dashH*0.46, cz: dashZ + 0.09, yaw: 0.34, pitch: -0.20}, mfdW*0.92, mfdH*0.92, 0.04)
	mckpAddMFDPanel(mats, mckpTransform{cx: dashW * 0.31, cy: dashBaseY + dashH*0.46, cz: dashZ + 0.09, yaw: -0.34, pitch: -0.20}, mfdW*0.92, mfdH*0.92, 0.04)

	// Master caution / annunciator warning strip above center MFD.
	glareY := dashBaseY + dashH + 0.03
	mats.hull.addTaperedBox(0, glareY+0.025, dashZ-0.02, dashW*0.92, dashW*1.02, 0.055, 0.32, 0.38)
	for i := -2; i <= 2; i++ {
		bx := float64(i) * (dashW * 0.09)
		if i == -2 || i == 2 || rng.float64() < 0.35 {
			mats.warning.addBox(bx, glareY-0.015, dashZ+0.13, 0.038, 0.018, 0.016)
		} else {
			mats.screen.addBox(bx, glareY-0.015, dashZ+0.13, 0.038, 0.018, 0.016)
		}
	}

	// 5. Angled HUD glass combiner + projector housing atop glare shield.
	hudY := glareY + 0.06
	hudZ := dashZ - 0.04
	mats.trim.addBox(0, hudY+0.025, hudZ, 0.22, 0.05, 0.16)
	mats.screen.addCylinderY(0, hudY+0.048, hudZ, 0.048, 0.012, 14) // Projector emitter lens
	// Twin metallic combiner brackets.
	for _, sign := range []float64{-1, 1} {
		mats.metal.addStrut([3]float64{sign * 0.105, hudY + 0.04, hudZ + 0.03}, [3]float64{sign * 0.115, hudY + 0.22, hudZ - 0.08}, 0.011, 8)
	}
	// Double-pane angled translucent HUD combiner glass.
	hudTF := mckpTransform{cx: 0, cy: hudY + 0.16, cz: hudZ - 0.03, yaw: 0, pitch: 0.46}
	hudTF.addBox(mats.hudGlass, 0, 0, 0, 0.23, 0.19, 0.008)
	hudTF.addBox(mats.metal, 0, 0.096, 0, 0.24, 0.010, 0.014)
	hudTF.addBox(mats.metal, 0, -0.096, 0, 0.24, 0.010, 0.014)

	// 6. Rudder pedals under forward footwell.
	mckpBuildRudderPedals(mats, 0, floorY+0.06, -halfD*0.76, w*0.36)

	// 7. Armored canopy coaming & canopy frame arches (optional).
	if opts.Canopy {
		coamY := floorY + wallH
		for _, sign := range []float64{-1, 1} {
			// Beveled canopy sill rails.
			mats.hull.addBox(sign*(halfW-0.02), coamY+0.03, 0.04, 0.09, 0.065, d*0.92)
			mats.metal.addCylinderZ(sign*(halfW-0.06), coamY+0.04, -halfD*0.32, 0.010, d*0.44, 8) // Grab rail
		}
		// Forward windshield bow arch + rear canopy frame arch.
		mckpAddCanopyArch(mats, 0, coamY+0.04, dashZ-0.06, halfW-0.02, h-coamY-0.04, 0.055, 10)
		mckpAddCanopyArch(mats, 0, coamY+0.04, halfD*0.58, halfW-0.02, (h-coamY)*0.88, 0.06, 10)
		// Twin longitudinal canopy spine rails connecting front & rear arches.
		topY := h - 0.03
		for _, sign := range []float64{-1, 1} {
			mats.trim.addStrut(
				[3]float64{sign * (halfW * 0.28), topY - 0.04, dashZ - 0.06},
				[3]float64{sign * (halfW * 0.30), coamY + (h-coamY)*0.84, halfD * 0.58},
				0.022, 8,
			)
		}
	}
}

// =============================================================================
// Style 2: Heavy Bipedal Mech Pilot Bay ("mech")
// =============================================================================

func mckpBuildMech(opts mckpOptions, rng *mckpRNG, mats *mckpMaterials) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	halfW := w * 0.5
	halfD := d * 0.5
	floorY := 0.16

	// 1. Heavy armored bay base + hydraulic floor rails.
	mats.hull.addTaperedBox(0, floorY*0.5, 0, w*0.92, w, floorY, d*0.94, d)
	// Twin heavy parallel hydraulic floor rails.
	railSpread := w * 0.24
	for _, sign := range []float64{-1, 1} {
		rx := sign * railSpread
		mats.trim.addBox(rx, floorY+0.035, 0, 0.14, 0.07, d*0.86)
		mats.metal.addCylinderZ(rx, floorY+0.085, -halfD*0.40, 0.026, d*0.80, 12)
		// Shock absorber mounts at rail ends.
		for _, ez := range []float64{-halfD * 0.40, halfD * 0.40} {
			mats.hull.addBox(rx, floorY+0.075, ez, 0.16, 0.12, 0.12)
		}
	}
	// Grated central walkway strips.
	for i := 0; i < 8; i++ {
		z := -halfD*0.72 + float64(i)*(halfD*0.20)
		mats.trim.addBox(0, floorY+0.015, z, railSpread*1.55, 0.03, 0.09)
	}
	// Rear armored reactor/umbilical bulkhead.
	rearZ := halfD - 0.12
	mats.hull.addBox(0, floorY+h*0.45, rearZ, w*0.92, h*0.90, 0.20)
	// Heavy vertical armored ribs & hydraulic conduits on rear bulkhead.
	for _, sign := range []float64{-1, 1} {
		mats.trim.addBox(sign*(halfW*0.72), floorY+h*0.44, rearZ-0.12, 0.16, h*0.82, 0.14)
		mats.metal.addCylinderY(sign*(halfW*0.48), floorY+0.08, rearZ-0.14, 0.042, h*0.76, 12)
	}

	// 2. Suspended harness pilot chair on heavy rear gantry arm.
	chairY := floorY + h*0.22
	chairZ := halfD * 0.18
	// Rear suspension gantry boom & hydraulic dampers.
	mats.trim.addBox(0, chairY+0.42, rearZ-0.26, 0.28, 0.22, halfD-chairZ)
	mats.metal.addStrut([3]float64{-0.16, floorY + 0.12, rearZ - 0.16}, [3]float64{-0.14, chairY + 0.18, chairZ + 0.14}, 0.034, 10)
	mats.metal.addStrut([3]float64{0.16, floorY + 0.12, rearZ - 0.16}, [3]float64{0.14, chairY + 0.18, chairZ + 0.14}, 0.034, 10)
	// Seat bucket & cushions.
	seatW := math.Min(w*0.30, 0.66)
	mats.trim.addBox(0, chairY, chairZ, seatW+0.08, 0.09, 0.56)
	mats.leather.addBox(0, chairY+0.075, chairZ-0.02, seatW, 0.08, 0.50)
	// Contoured backrest + headrest.
	backTF := mckpTransform{cx: 0, cy: chairY + 0.44, cz: chairZ + 0.24, yaw: 0, pitch: -0.14}
	backTF.addBox(mats.trim, 0, 0, 0.05, seatW+0.10, 0.74, 0.09)
	backTF.addBox(mats.leather, 0, -0.02, -0.02, seatW*0.88, 0.66, 0.08)
	backTF.addBox(mats.leather, 0, 0.46, -0.01, seatW*0.50, 0.22, 0.09)
	// Over-the-shoulder harness restraint yoke.
	for _, sign := range []float64{-1, 1} {
		sx := sign * (seatW * 0.30)
		mats.metal.addStrut([3]float64{sx, chairY + 0.80, chairZ + 0.24}, [3]float64{sx, chairY + 0.82, chairZ + 0.02}, 0.024, 10)
		mats.leather.addStrut([3]float64{sx, chairY + 0.80, chairZ + 0.02}, [3]float64{sx * 0.85, chairY + 0.40, chairZ - 0.06}, 0.036, 10)
		mats.warning.addBox(sx*0.85, chairY+0.42, chairZ-0.10, 0.045, 0.045, 0.025) // Quick-release buckle
	}

	// 3. Dual articulated mechanical control arms & twin joysticks.
	for _, sign := range []float64{-1, 1} {
		armBaseX := sign * (seatW*0.5 + 0.14)
		armX := sign * (seatW*0.5 + 0.18)
		armY := chairY + 0.22
		armZ := chairZ - 0.12
		// Articulated multi-jointed hydraulic linkage from rear gantry/base to armrest.
		mats.trim.addBox(armBaseX, chairY+0.06, chairZ+0.04, 0.12, 0.16, 0.20)
		mats.metal.addStrut([3]float64{armBaseX, chairY + 0.10, chairZ + 0.02}, [3]float64{armX, armY - 0.03, armZ + 0.14}, 0.024, 10)
		mats.metal.addStrut([3]float64{armBaseX, chairY + 0.02, chairZ - 0.04}, [3]float64{armX, armY - 0.04, armZ - 0.04}, 0.020, 10)
		// Padded forearm rest & control pod.
		mats.trim.addBox(armX, armY, armZ, 0.15, 0.06, 0.42)
		mats.leather.addBox(armX, armY+0.045, armZ+0.05, 0.13, 0.04, 0.26)
		// Heavy mech joystick at front of each arm.
		mckpBuildFlightStick(mats, armX, armY+0.03, armZ-0.16, 0.25)
		// Side auxiliary telemetry mini-screen on arm pod.
		mats.screen.addBox(armX-sign*0.04, armY+0.04, armZ-0.06, 0.05, 0.012, 0.08)
	}

	// 4. Panoramic 3-panel wraparound monitor hood.
	hoodY := floorY + h*0.50
	hoodZ := -halfD * 0.56
	panelW := w * 0.40
	panelH := h * 0.42
	// Center panoramic monitor + wing monitors angled at ±36 deg.
	mckpAddMFDPanel(mats, mckpTransform{cx: 0, cy: hoodY, cz: hoodZ, yaw: 0, pitch: -0.06}, panelW, panelH, 0.09)
	wingAng := 0.62
	wingX := panelW*0.5 + math.Cos(wingAng)*panelW*0.44
	wingZ := hoodZ + math.Sin(wingAng)*panelW*0.44
	mckpAddMFDPanel(mats, mckpTransform{cx: -wingX, cy: hoodY, cz: wingZ, yaw: wingAng, pitch: -0.06}, panelW*0.88, panelH*0.94, 0.09)
	mckpAddMFDPanel(mats, mckpTransform{cx: wingX, cy: hoodY, cz: wingZ, yaw: -wingAng, pitch: -0.06}, panelW*0.88, panelH*0.94, 0.09)

	// Lower auxiliary telemetry console & structural stanchions under monitor hood.
	lowDashY := floorY + h*0.23
	mats.hull.addBox(0, lowDashY, hoodZ-0.04, panelW*1.12, 0.20, 0.24)
	mckpAddSwitchCluster(mats, rng, mckpTransform{cx: 0, cy: lowDashY + 0.105, cz: hoodZ + 0.02, yaw: 0, pitch: -0.25}, panelW*0.92, 0.16, 6, 2)
	for _, sign := range []float64{-1, 1} {
		mats.hull.addStrut([3]float64{sign * (halfW * 0.68), floorY, hoodZ + 0.26}, [3]float64{sign * (wingX * 0.92), hoodY - panelH*0.46, wingZ}, 0.055, 8)
		mats.metal.addStrut([3]float64{sign * railSpread, floorY + 0.08, hoodZ + 0.04}, [3]float64{sign * (panelW * 0.44), lowDashY - 0.04, hoodZ}, 0.032, 10)
	}

	// 5. Heavy hydraulic stride/turn foot pedals on floor rails.
	mckpBuildRudderPedals(mats, 0, floorY+0.11, -halfD*0.42, railSpread*1.85)

	// 6. Overhead switch bank & structural roll cage (optional).
	if opts.Canopy {
		topY := floorY + h*0.88
		// Twin overhead roll-cage beams from rear bulkhead to panoramic hood top.
		for _, sign := range []float64{-1, 1} {
			rx := sign * (halfW * 0.56)
			mats.hull.addStrut([3]float64{rx, floorY + h*0.86, rearZ - 0.06}, [3]float64{rx * 0.88, hoodY + panelH*0.52, hoodZ + 0.04}, 0.052, 8)
			mats.hull.addStrut([3]float64{sign * (halfW * 0.78), floorY, chairZ + 0.12}, [3]float64{rx, topY, chairZ + 0.04}, 0.050, 8)
		}
		// Overhead switch bank housing angled toward pilot.
		ohTF := mckpTransform{cx: 0, cy: topY - 0.06, cz: -halfD * 0.18, yaw: 0, pitch: 0.42}
		ohTF.addBox(mats.hull, 0, 0, 0, w*0.58, 0.10, 0.42)
		ohTF.addBox(mats.trim, 0, -0.052, 0, w*0.52, 0.02, 0.36)
		// Guarded switches, status bars, and red emergency cutoff toggles on underside.
		for row := 0; row < 2; row++ {
			rz := -0.09 + float64(row)*0.18
			for col := 0; col < 6; col++ {
				cx := -w*0.20 + float64(col)*(w*0.08)
				if (row == 0 && (col == 0 || col == 5)) || rng.float64() < 0.22 {
					ohTF.addBox(mats.warning, cx, -0.072, rz, 0.036, 0.026, 0.032)
				} else if rng.float64() < 0.45 {
					ohTF.addBox(mats.screen, cx, -0.068, rz, 0.038, 0.016, 0.024)
				} else {
					ohTF.addBox(mats.metal, cx, -0.074, rz, 0.014, 0.032, 0.014)
				}
			}
		}
	}
}

// =============================================================================
// Style 3: Dual-Seat Orbital Shuttle Flight Deck ("shuttle")
// =============================================================================

func mckpBuildShuttle(opts mckpOptions, rng *mckpRNG, mats *mckpMaterials) {
	w, d, h := opts.Width, opts.Depth, opts.Height
	halfW := w * 0.5
	halfD := d * 0.5
	floorY := 0.12

	// 1. Broad orbital flight deck floor, side walls & rear bulkhead.
	mats.hull.addBox(0, floorY*0.5, 0, w, floorY, d)
	// Raised center aisle deck & tiled side floor panels.
	mats.trim.addBox(0, floorY+0.012, 0.10, w*0.24, 0.024, d*0.84)
	for _, sign := range []float64{-1, 1} {
		// Side wall panels with avionics stowage bays.
		mats.hull.addBox(sign*(halfW-0.05), floorY+h*0.30, 0.04, 0.10, h*0.60, d*0.92)
		mats.trim.addBox(sign*(halfW-0.13), floorY+h*0.22, 0.08, 0.08, h*0.30, d*0.68)
		// Side pocket status panels.
		mckpAddSwitchCluster(mats, rng, mckpTransform{cx: sign * (halfW - 0.18), cy: floorY + h*0.36, cz: -halfD * 0.08, yaw: -sign * math.Pi * 0.5, pitch: -0.35}, 0.52, 0.18, 5, 2)
	}
	// Rear crew bulkhead with twin doorway pillars.
	rearZ := halfD - 0.08
	for _, sign := range []float64{-1, 1} {
		mats.hull.addBox(sign*(halfW*0.68), floorY+h*0.46, rearZ, w*0.32, h*0.92, 0.14)
		mats.trim.addBox(sign*(halfW*0.36), floorY+h*0.46, rearZ-0.05, 0.10, h*0.90, 0.12)
	}
	mats.hull.addBox(0, floorY+h*0.88, rearZ, w*0.44, h*0.14, 0.14) // Rear doorway lintel

	// 2. Twin orbital pilot chairs (Commander left, Copilot right).
	seatSpread := w * 0.25
	seatZ := halfD * 0.24
	seatW := math.Min(w*0.24, 0.58)
	for _, sign := range []float64{-1, 1} {
		mckpBuildShuttleChair(mats, sign*seatSpread, floorY, seatZ, seatW, h*0.56)
		// Rudder pedals in each pilot's footwell.
		mckpBuildRudderPedals(mats, sign*seatSpread, floorY+0.06, -halfD*0.72, seatW*0.72)
		// Dual flight control yokes in front of each pilot.
		mckpBuildFlightYoke(mats, sign*seatSpread, floorY, -halfD*0.38, h*0.38)
	}

	// 3. Center pedestal console & 4-lever orbital throttle quadrant.
	pedW := math.Min(w*0.22, 0.54)
	pedH := h * 0.31
	pedLen := d * 0.56
	pedZ := -halfD * 0.06
	mats.hull.addBox(0, floorY+pedH*0.5, pedZ, pedW, pedH, pedLen)
	mats.trim.addBox(0, floorY+pedH+0.012, pedZ, pedW*0.94, 0.024, pedLen*0.94)
	// Twin CDU / flight management screens on aft center pedestal.
	for _, sign := range []float64{-1, 1} {
		mats.screen.addBox(sign*(pedW*0.24), floorY+pedH+0.032, pedZ+pedLen*0.18, pedW*0.34, 0.014, pedLen*0.24)
	}
	// 4-lever orbital thruster / throttle quadrant on forward center pedestal.
	quadZ := pedZ - pedLen*0.22
	quadY := floorY + pedH + 0.025
	mats.trim.addBox(0, quadY+0.035, quadZ, pedW*0.76, 0.07, 0.26)
	for i := 0; i < 4; i++ {
		lx := -pedW*0.24 + float64(i)*(pedW*0.16)
		tilt := -0.05 + float64(i%2)*0.03
		mats.metal.addStrut([3]float64{lx, quadY + 0.06, quadZ + 0.02}, [3]float64{lx, quadY + 0.22, quadZ - 0.04 + tilt}, 0.011, 8)
		mats.hull.addCylinderX(lx-0.024, quadY+0.23, quadZ-0.04+tilt, 0.018, 0.048, 10)
	}
	// Master abort / warning switches beside throttle quadrant.
	mats.warning.addBox(-pedW*0.36, quadY+0.04, quadZ+0.12, 0.032, 0.022, 0.032)
	mats.warning.addBox(pedW*0.36, quadY+0.04, quadZ+0.12, 0.032, 0.022, 0.032)

	// 4. Broad full-width glass-cockpit instrument dashboard & glare shield.
	dashZ := -halfD * 0.62
	dashY := floorY + h*0.34
	dashH := h * 0.26
	dashW := w * 0.90
	// Forward bulkhead & lower knee bolster.
	mats.hull.addBox(0, floorY+h*0.26, -halfD+0.06, w*0.98, h*0.52, 0.12)
	mats.hull.addBox(0, dashY-dashH*0.10, dashZ-0.10, dashW, dashH*1.18, 0.28)

	// 5 recessed glass-cockpit MFDs across the broad dashboard.
	mfdCount := 5
	mfdSpacing := dashW / float64(mfdCount)
	mfdW := mfdSpacing * 0.84
	mfdH := dashH * 0.72
	for i := 0; i < mfdCount; i++ {
		mx := -dashW*0.5 + mfdSpacing*(float64(i)+0.5)
		mckpAddMFDPanel(mats, mckpTransform{cx: mx, cy: dashY + 0.02, cz: dashZ + 0.04, yaw: 0, pitch: -0.18}, mfdW, mfdH, 0.04)
	}

	// Full-width overhanging glare shield with autopilot MCP strip.
	glareY := dashY + dashH*0.54
	mats.hull.addTaperedBox(0, glareY+0.03, dashZ+0.02, dashW*0.96, dashW*1.02, 0.065, 0.34, 0.42)
	// Autopilot MCP rotary knobs & warning annunciators along glare shield face.
	for i := -4; i <= 4; i++ {
		kx := float64(i) * (dashW * 0.095)
		if i == -4 || i == 4 {
			mats.warning.addBox(kx, glareY-0.008, dashZ+0.21, 0.042, 0.024, 0.018)
		} else if i%2 == 0 {
			mats.metal.addCylinderZ(kx, glareY-0.008, dashZ+0.20, 0.015, 0.022, 10)
		} else {
			mats.screen.addBox(kx, glareY-0.008, dashZ+0.21, 0.048, 0.020, 0.012)
		}
	}

	// 5. Overhead circuit breaker panel & windshield mullions (optional).
	if opts.Canopy {
		topY := floorY + h*0.88
		// Angled forward windshield mullions (center post + left/right A-pillars).
		mats.hull.addStrut([3]float64{0, glareY + 0.04, dashZ - 0.06}, [3]float64{0, topY, dashZ + 0.24}, 0.042, 8)
		for _, sign := range []float64{-1, 1} {
			mats.hull.addStrut([3]float64{sign * (halfW - 0.06), glareY + 0.02, dashZ - 0.02}, [3]float64{sign * (halfW * 0.84), topY, dashZ + 0.28}, 0.048, 8)
			mats.hull.addStrut([3]float64{sign * (halfW * 0.84), topY, dashZ + 0.28}, [3]float64{sign * (halfW * 0.84), topY, rearZ - 0.04}, 0.046, 8)
		}
		// Wide overhead circuit breaker & systems switch panel.
		ohTF := mckpTransform{cx: 0, cy: topY - 0.04, cz: -halfD * 0.16, yaw: 0, pitch: 0.24}
		ohTF.addBox(mats.hull, 0, 0, 0, w*0.72, 0.09, 0.62)
		ohTF.addBox(mats.trim, 0, -0.048, 0, w*0.66, 0.016, 0.54)
		// Matrixed circuit breakers, status bars, and red fire-suppression T-handles.
		for row := 0; row < 3; row++ {
			rz := -0.18 + float64(row)*0.18
			for col := 0; col < 8; col++ {
				cx := -w*0.28 + float64(col)*(w*0.08)
				if row == 0 && (col == 2 || col == 5) {
					// Red fire-suppression pull T-handle.
					ohTF.addBox(mats.warning, cx, -0.072, rz, 0.052, 0.032, 0.024)
				} else if rng.float64() < 0.25 {
					ohTF.addBox(mats.screen, cx, -0.062, rz, 0.036, 0.014, 0.022)
				} else {
					ohTF.addBox(mats.metal, cx, -0.066, rz, 0.014, 0.024, 0.014)
				}
			}
		}
	}
}

// =============================================================================
// Shared Sub-Assemblies
// =============================================================================

func mckpBuildEjectionSeat(mats *mckpMaterials, cx, floorY, cz, seatW, seatH float64) {
	// Seat pedestal base & twin vertical ejection rails.
	mats.trim.addBox(cx, floorY+0.09, cz, seatW*0.84, 0.18, 0.46)
	for _, sign := range []float64{-1, 1} {
		mats.metal.addStrut(
			[3]float64{cx + sign*(seatW*0.36), floorY + 0.04, cz + 0.22},
			[3]float64{cx + sign*(seatW*0.36), floorY + seatH, cz + 0.34},
			0.020, 10,
		)
	}
	// Contoured seat pan & side thigh bolsters.
	panY := floorY + 0.21
	mats.leather.addBox(cx, panY, cz-0.02, seatW*0.86, 0.08, 0.48)
	for _, sign := range []float64{-1, 1} {
		mats.leather.addBox(cx+sign*(seatW*0.44), panY+0.04, cz-0.02, 0.07, 0.12, 0.46)
	}
	// Reclined backrest, lumbar cushion, torso bolsters & parachute headrest.
	backH := seatH * 0.62
	backTF := mckpTransform{cx: cx, cy: panY + backH*0.5 + 0.02, cz: cz + 0.20, yaw: 0, pitch: -0.22}
	backTF.addBox(mats.trim, 0, 0, 0.045, seatW*0.92, backH, 0.06)
	backTF.addBox(mats.leather, 0, -0.02, -0.015, seatW*0.76, backH*0.86, 0.07)
	for _, sign := range []float64{-1, 1} {
		backTF.addBox(mats.leather, sign*(seatW*0.42), 0, -0.03, 0.075, backH*0.78, 0.11)
		// Shoulder harness straps.
		backTF.addBox(mats.trim, sign*(seatW*0.20), 0.04, -0.056, 0.048, backH*0.74, 0.016)
	}
	// Headrest & parachute pack.
	backTF.addBox(mats.hull, 0, backH*0.5+0.11, 0.03, seatW*0.54, 0.22, 0.12)
	backTF.addBox(mats.leather, 0, backH*0.5+0.10, -0.04, seatW*0.46, 0.18, 0.07)

	// Center ejection pull handle between pilot's knees (warning red loop).
	mats.warning.addBox(cx, panY-0.01, cz-0.28, 0.11, 0.022, 0.024)
	mats.metal.addStrut([3]float64{cx - 0.04, panY - 0.01, cz - 0.28}, [3]float64{cx - 0.04, panY - 0.01, cz - 0.22}, 0.009, 8)
	mats.metal.addStrut([3]float64{cx + 0.04, panY - 0.01, cz - 0.28}, [3]float64{cx + 0.04, panY - 0.01, cz - 0.22}, 0.009, 8)
}

func mckpBuildShuttleChair(mats *mckpMaterials, cx, floorY, cz, seatW, seatH float64) {
	// Swivel pedestal column & base flange.
	mats.metal.addCylinderY(cx, floorY, cz, seatW*0.30, 0.04, 14)
	mats.metal.addCylinderY(cx, floorY+0.04, cz, 0.055, 0.24, 12)
	// Seat frame & cushion.
	panY := floorY + 0.31
	mats.trim.addBox(cx, panY-0.03, cz, seatW+0.04, 0.06, 0.50)
	mats.leather.addBox(cx, panY+0.03, cz-0.01, seatW, 0.08, 0.48)
	// Padded armrests on both sides.
	for _, sign := range []float64{-1, 1} {
		ax := cx + sign*(seatW*0.5+0.05)
		mats.metal.addStrut([3]float64{ax, panY - 0.02, cz + 0.10}, [3]float64{ax, panY + 0.18, cz + 0.06}, 0.016, 8)
		mats.leather.addBox(ax, panY+0.20, cz-0.02, 0.075, 0.045, 0.34)
	}
	// Backrest & headrest.
	backH := seatH * 0.58
	backTF := mckpTransform{cx: cx, cy: panY + backH*0.5 + 0.02, cz: cz + 0.22, yaw: 0, pitch: -0.14}
	backTF.addBox(mats.trim, 0, 0, 0.04, seatW+0.02, backH, 0.06)
	backTF.addBox(mats.leather, 0, 0, -0.01, seatW*0.92, backH*0.92, 0.075)
	backTF.addBox(mats.leather, 0, backH*0.5+0.11, -0.01, seatW*0.52, 0.18, 0.08)
}

func mckpBuildFlightStick(mats *mckpMaterials, cx, baseY, cz, height float64) {
	// Gimbal housing & rubberized dust boot.
	mats.trim.addCylinderY(cx, baseY, cz, 0.052, 0.035, 12)
	mats.hull.addCylinderY(cx, baseY+0.035, cz, 0.034, 0.045, 10)
	// Metallic shaft + contoured grip.
	mats.metal.addStrut([3]float64{cx, baseY + 0.06, cz}, [3]float64{cx, baseY + height*0.55, cz - 0.015}, 0.013, 10)
	mats.hull.addStrut([3]float64{cx, baseY + height*0.48, cz - 0.012}, [3]float64{cx, baseY + height, cz - 0.025}, 0.022, 10)
	// Hat switch crown & red weapon trigger.
	mats.trim.addCylinderY(cx, baseY+height, cz-0.025, 0.025, 0.018, 10)
	mats.warning.addBox(cx, baseY+height*0.86, cz-0.050, 0.014, 0.026, 0.018)
}

func mckpBuildFlightYoke(mats *mckpMaterials, cx, floorY, cz, height float64) {
	// Floor-mounted control column.
	mats.trim.addCylinderY(cx, floorY, cz, 0.055, 0.06, 12)
	mats.metal.addCylinderY(cx, floorY+0.06, cz, 0.026, height-0.06, 12)
	// Horizontal hub & twin ergonomic W-yoke grips.
	hubY := floorY + height
	mats.hull.addBox(cx, hubY, cz, 0.11, 0.07, 0.08)
	mats.hull.addCylinderX(cx-0.16, hubY, cz, 0.018, 0.32, 10)
	for _, sign := range []float64{-1, 1} {
		gx := cx + sign*0.16
		mats.hull.addStrut([3]float64{gx, hubY - 0.03, cz}, [3]float64{gx + sign*0.02, hubY + 0.12, cz}, 0.020, 10)
		mats.warning.addBox(gx+sign*0.015, hubY+0.10, cz+0.018, 0.014, 0.014, 0.014)
	}
}

func mckpBuildRudderPedals(mats *mckpMaterials, cx, baseY, cz, spread float64) {
	// Cross torque tube + twin articulated linkage arms & toe-brake pedal plates.
	mats.metal.addCylinderX(cx-spread*0.5, baseY, cz-0.04, 0.014, spread, 10)
	for _, sign := range []float64{-1, 1} {
		px := cx + sign*(spread*0.42)
		mats.metal.addStrut([3]float64{px, baseY, cz - 0.04}, [3]float64{px, baseY + 0.12, cz + 0.04}, 0.012, 8)
		ptf := mckpTransform{cx: px, cy: baseY + 0.14, cz: cz + 0.05, yaw: 0, pitch: -0.30}
		ptf.addBox(mats.trim, 0, 0, 0, 0.11, 0.16, 0.022)
		ptf.addBox(mats.metal, 0, 0.05, 0.014, 0.09, 0.025, 0.010)
	}
}

func mckpAddMFDPanel(mats *mckpMaterials, tf mckpTransform, width, height, depth float64) {
	// Recessed outer bezel frame.
	tf.addBox(mats.trim, 0, 0, -depth*0.5, width, height, depth)
	// Emissive display screen inset slightly proud of bezel front.
	tf.addBox(mats.screen, 0, 0, 0.004, width*0.82, height*0.78, 0.010)
	// Perimeter soft-key bezel buttons along top and bottom edges.
	btnCount := 4
	if width > 0.55 {
		btnCount = 6
	}
	for i := 0; i < btnCount; i++ {
		bx := -width*0.32 + float64(i)*(width*0.64/float64(btnCount-1))
		tf.addBox(mats.hull, bx, height*0.44, 0.008, width*0.08, height*0.055, 0.016)
		tf.addBox(mats.hull, bx, -height*0.44, 0.008, width*0.08, height*0.055, 0.016)
	}
}

func mckpAddSwitchCluster(mats *mckpMaterials, rng *mckpRNG, tf mckpTransform, width, length float64, cols, rows int) {
	if cols < 1 || rows < 1 {
		return
	}
	stepX := width / float64(cols)
	stepZ := length / float64(rows)
	for r := 0; r < rows; r++ {
		rz := -length*0.5 + stepZ*(float64(r)+0.5)
		for c := 0; c < cols; c++ {
			cx := -width*0.5 + stepX*(float64(c)+0.5)
			pick := rng.float64()
			switch {
			case pick < 0.16:
				tf.addBox(mats.warning, cx, 0.010, rz, stepX*0.55, 0.016, stepZ*0.45)
			case pick < 0.44:
				tf.addBox(mats.screen, cx, 0.008, rz, stepX*0.58, 0.010, stepZ*0.48)
			default:
				tf.addBox(mats.metal, cx, 0.012, rz, math.Min(stepX*0.24, 0.016), 0.022, math.Min(stepZ*0.24, 0.016))
			}
		}
	}
}

func mckpAddCanopyArch(mats *mckpMaterials, cx, baseY, cz, halfW, archH, radius float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	prev := [3]float64{cx - halfW, baseY, cz}
	for i := 1; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := math.Pi * (1.0 - t)
		px := cx + math.Cos(ang)*halfW
		py := baseY + math.Sin(ang)*archH
		curr := [3]float64{px, py, cz}
		mats.hull.addStrut(prev, curr, radius*0.5, 8)
		prev = curr
	}
}

func mckpGroundAssembly(mats *mckpMaterials) {
	subs := []*mckpSubmesh{
		mats.hull,
		mats.trim,
		mats.leather,
		mats.metal,
		mats.screen,
		mats.hudGlass,
		mats.warning,
	}
	minY := math.Inf(1)
	for _, s := range subs {
		for _, v := range s.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-9 {
		return
	}
	shift := float32(-minY)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].Y += shift
		}
	}
}

// =============================================================================
// Transform, Geometry Primitives & Deterministic Helpers
// =============================================================================

type mckpTransform struct {
	cx, cy, cz float64
	yaw        float64 // Rotation around +Y (radians)
	pitch      float64 // Rotation around local +X (radians)
}

func (t mckpTransform) dir(x, y, z float64) [3]float64 {
	// Pitch around X first, then yaw around Y.
	cp, sp := math.Cos(t.pitch), math.Sin(t.pitch)
	y1 := y*cp - z*sp
	z1 := y*sp + z*cp

	cy, sy := math.Cos(t.yaw), math.Sin(t.yaw)
	x2 := x*cy + z1*sy
	z2 := -x*sy + z1*cy
	return [3]float64{x2, y1, z2}
}

func (t mckpTransform) pt(x, y, z float64) [3]float64 {
	d := t.dir(x, y, z)
	return [3]float64{t.cx + d[0], t.cy + d[1], t.cz + d[2]}
}

func (t mckpTransform) addBox(m *mckpSubmesh, lx, ly, lz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	p0 := t.pt(lx-hx, ly-hy, lz-hz)
	p1 := t.pt(lx+hx, ly-hy, lz-hz)
	p2 := t.pt(lx+hx, ly+hy, lz-hz)
	p3 := t.pt(lx-hx, ly+hy, lz-hz)
	p4 := t.pt(lx-hx, ly-hy, lz+hz)
	p5 := t.pt(lx+hx, ly-hy, lz+hz)
	p6 := t.pt(lx+hx, ly+hy, lz+hz)
	p7 := t.pt(lx-hx, ly+hy, lz+hz)

	nTop := t.dir(0, 1, 0)
	nBot := t.dir(0, -1, 0)
	nFront := t.dir(0, 0, 1)
	nBack := t.dir(0, 0, -1)
	nRight := t.dir(1, 0, 0)
	nLeft := t.dir(-1, 0, 0)

	m.addQuad(p7, p6, p2, p3, nTop)
	m.addQuad(p0, p1, p5, p4, nBot)
	m.addQuad(p4, p5, p6, p7, nFront)
	m.addQuad(p1, p0, p3, p2, nBack)
	m.addQuad(p5, p1, p2, p6, nRight)
	m.addQuad(p0, p4, p7, p3, nLeft)
}

type mckpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mckpSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mckpNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mckpSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mckpSubmesh) addQuad(p0, p1, p2, p3, n [3]float64) {
	i0 := m.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], 1, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], 1, 1)
	i3 := m.addVertex(p3[0], p3[1], p3[2], n[0], n[1], n[2], 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mckpSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	tf := mckpTransform{cx: cx, cy: cy, cz: cz}
	tf.addBox(m, 0, 0, 0, sx, sy, sz)
}

// addTaperedBox adds a frustum-like box centered at (cx,cy,cz) with bottom width/depth (botW, botD)
// and top width/depth (topW, topD) over height hY.
func (m *mckpSubmesh) addTaperedBox(cx, cy, cz, botW, topW, hY, botD, topD float64) {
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
	m.addQuad(p4, p5, p6, p7, mckpFaceNormal(p4, p5, p6))
	m.addQuad(p1, p0, p3, p2, mckpFaceNormal(p1, p0, p3))
	m.addQuad(p5, p1, p2, p6, mckpFaceNormal(p5, p1, p2))
	m.addQuad(p0, p4, p7, p3, mckpFaceNormal(p0, p4, p7))
}

func (m *mckpSubmesh) addCylinderY(cx, baseY, cz, radius, height float64, segs int) {
	m.addStrut([3]float64{cx, baseY, cz}, [3]float64{cx, baseY + height, cz}, radius, segs)
}

func (m *mckpSubmesh) addCylinderX(startX, cy, cz, radius, length float64, segs int) {
	m.addStrut([3]float64{startX, cy, cz}, [3]float64{startX + length, cy, cz}, radius, segs)
}

func (m *mckpSubmesh) addCylinderZ(cx, cy, startZ, radius, length float64, segs int) {
	m.addStrut([3]float64{cx, cy, startZ}, [3]float64{cx, cy, startZ + length}, radius, segs)
}

func (m *mckpSubmesh) addStrut(p0, p1 [3]float64, radius float64, segs int) {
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
	ux, uy, uz := mckpNormalize3(refY*az-refZ*ay, refZ*ax-refX*az, refX*ay-refY*ax)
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

func mckpFaceNormal(p0, p1, p2 [3]float64) [3]float64 {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := mckpNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
	return [3]float64{nx, ny, nz}
}

type mckpRNG struct {
	state uint64
}

func mckpNewRNG(seed int64) *mckpRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mckpRNG{state: s}
}

func (r *mckpRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mckpRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mckpNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mckpIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mckpCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mckpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcockpit-*.tmp")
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
