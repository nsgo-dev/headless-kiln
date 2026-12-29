package meshcar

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
	mcrgpStyleMilitary = "military"
	mcrgpStyleBush     = "bush"
	mcrgpStyleDropship = "dropship"

	mcrgpMatAuto     = "auto"
	mcrgpMatOlive    = "olive"
	mcrgpMatArctic   = "arctic"
	mcrgpMatDesert   = "desert"
	mcrgpMatStealth  = "stealth"
	mcrgpMatCivilian = "civilian"

	mcrgpDefaultStyle    = mcrgpStyleMilitary
	mcrgpDefaultMaterial = mcrgpMatAuto
	mcrgpDefaultOpen     = 0.35
	mcrgpDefaultLit      = true
	mcrgpDefaultSeed     = int64(1)

	mcrgpMinLength   = 10.0
	mcrgpMaxLength   = 60.0
	mcrgpMinWingspan = 12.0
	mcrgpMaxWingspan = 70.0
	mcrgpMinHeight   = 3.5
	mcrgpMaxHeight   = 20.0
)

var MeshcargoplaneCommand = &clikit.Command{
	Name:    "meshcargoplane",
	Summary: "Generate procedural tactical military, bush, and dropship cargo aircraft GLBs (military, bush, dropship)",
	Define:  mcrgpDefine,
}

type mcrgpOptions struct {
	Style    string
	Length   float64
	Wingspan float64
	Height   float64
	Open     float64
	Lit      bool
	Material string
	Seed     int64
}

type mcrgpReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Length      float64    `json:"length"`
	Wingspan    float64    `json:"wingspan"`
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

type mcrgpResult struct {
	clikit.Result
	mcrgpReport
}

func mcrgpStyleDefaults(style string) (length, wingspan, height float64) {
	switch style {
	case mcrgpStyleBush:
		return 19.5, 26.0, 7.4
	case mcrgpStyleDropship:
		return 26.5, 30.0, 9.2
	default: // military
		return 29.8, 40.4, 11.8
	}
}

func mcrgpResolveMaterial(style, mat string) string {
	if mat != "" && mat != mcrgpMatAuto {
		return mat
	}
	switch style {
	case mcrgpStyleBush:
		return mcrgpMatArctic
	case mcrgpStyleDropship:
		return mcrgpMatStealth
	default:
		return mcrgpMatOlive
	}
}

func mcrgpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		length   float64
		wingspan float64
		height   float64
		open     float64
		lit      bool
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcrgpDefaultStyle, "cargo aircraft `style`: military, bush, or dropship; kiln gen mesh dropship is the full version of dropship")
	fs.Float64Var(&length, "length", 0, "overall fuselage `length` in meters (0 = style default, or 10.0..60.0)")
	fs.Float64Var(&wingspan, "wingspan", 0, "overall `wingspan` in meters (0 = style default, or 12.0..70.0)")
	fs.Float64Var(&height, "height", 0, "overall tail-tip `height` in meters (0 = style default, or 3.5..20.0)")
	fs.Float64Var(&open, "open", mcrgpDefaultOpen, "rear loading ramp lowering `fraction` in [0.0, 1.0] (0 = sealed, 1 = lowered)")
	fs.BoolVar(&lit, "lit", mcrgpDefaultLit, "enable glowing cockpit avionics, cargo bay lights, and navigation strobes")
	fs.StringVar(&material, "material", mcrgpDefaultMaterial, "livery `material` preset: auto, olive, arctic, desert, stealth, or civilian")
	fs.Int64Var(&seed, "seed", mcrgpDefaultSeed, "deterministic PRNG `seed` for rotor phase and cargo variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh cargoplane takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh cargoplane needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case mcrgpStyleMilitary, mcrgpStyleBush, mcrgpStyleDropship:
		default:
			return clikit.Usagef("-style must be military, bush, or dropship, got %q", style)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		switch material {
		case mcrgpMatAuto, mcrgpMatOlive, mcrgpMatArctic, mcrgpMatDesert, mcrgpMatStealth, mcrgpMatCivilian:
		default:
			return clikit.Usagef("-material must be auto, olive, arctic, desert, stealth, or civilian, got %q", material)
		}

		if !mcrgpIsFinite(length) || length < 0 || (length > 0 && (length < mcrgpMinLength || length > mcrgpMaxLength)) {
			return clikit.Usagef("-length must be 0 or in [%.1f, %.1f], got %v", mcrgpMinLength, mcrgpMaxLength, length)
		}
		if !mcrgpIsFinite(wingspan) || wingspan < 0 || (wingspan > 0 && (wingspan < mcrgpMinWingspan || wingspan > mcrgpMaxWingspan)) {
			return clikit.Usagef("-wingspan must be 0 or in [%.1f, %.1f], got %v", mcrgpMinWingspan, mcrgpMaxWingspan, wingspan)
		}
		if !mcrgpIsFinite(height) || height < 0 || (height > 0 && (height < mcrgpMinHeight || height > mcrgpMaxHeight)) {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", mcrgpMinHeight, mcrgpMaxHeight, height)
		}
		if !mcrgpIsFinite(open) || open < 0 || open > 1 {
			return clikit.Usagef("-open must be finite and in [0.0, 1.0], got %v", open)
		}

		defL, defW, defH := mcrgpStyleDefaults(style)
		if length == 0 {
			length = defL
		}
		if wingspan == 0 {
			wingspan = defW
		}
		if height == 0 {
			height = defH
		}

		opts := mcrgpOptions{
			Style:    style,
			Length:   length,
			Wingspan: wingspan,
			Height:   height,
			Open:     open,
			Lit:      lit,
			Material: mcrgpResolveMaterial(style, material),
			Seed:     seed,
		}

		rep, err := mcrgpWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcrgpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcargoplane"},
			mcrgpReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, length=%.2f, wingspan=%.2f, height=%.2f, open=%.2f, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Length, rep.Wingspan, rep.Height, rep.Open, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mcrgpMaterials struct {
	hull      *mcrgpSubmesh // Primary fuselage, wings, tail surfaces, gear sponsons, ramp exterior
	trim      *mcrgpSubmesh // Accent stripes, wingtip bands, anti-glare panel, de-icing boots, safety tips
	metal     *mcrgpSubmesh // Brushed aluminum/titanium struts, spinners, intake lips, hydraulic rods, cargo rails
	darkmetal *mcrgpSubmesh // Gunmetal blades, mullions, exhaust stacks, wheel hubs, engine grilles
	interior  *mcrgpSubmesh // Cargo bay walls, ribbed frames, interior ramp deck, flight deck console & seats
	cargo     *mcrgpSubmesh // Interior supply pallets, crates, and tie-down straps
	rubber    *mcrgpSubmesh // Main and nose landing gear tires and bump pads
	glass     *mcrgpSubmesh // Cockpit canopy glazing, flight deck side windows, cabin portholes
	avionics  *mcrgpSubmesh // Glowing cockpit displays, HUD, cargo bay ceiling strips, dropship thruster cores
	navRed    *mcrgpSubmesh // Port navigation light and dorsal/tail anti-collision beacon strobes
	navGreen  *mcrgpSubmesh // Starboard navigation light and nose taxi/landing spotlight
}

func (m *mcrgpMaterials) all() []*mcrgpSubmesh {
	return []*mcrgpSubmesh{
		m.hull,
		m.trim,
		m.metal,
		m.darkmetal,
		m.interior,
		m.cargo,
		m.rubber,
		m.glass,
		m.avionics,
		m.navRed,
		m.navGreen,
	}
}

type mcrgpLayout struct {
	length       float64 // Total fuselage length along Z
	wingspan     float64 // Total wingspan along X
	height       float64 // Target overall height along Y
	fuseHalfW    float64 // Max fuselage half-width
	fuseHalfH    float64 // Max fuselage half-height
	fuseCenterY  float64 // Fuselage centerline Y in local frame (ground is at wheelBottomY)
	floorY       float64 // Cargo deck floor Y
	ceilingY     float64 // Cargo deck ceiling Y
	noseZ        float64 // Forwardmost nose tip Z (+Z)
	tailZ        float64 // Aftmost tailcone tip Z (-Z)
	cockpitZ     float64 // Cockpit center Z
	bayFrontZ    float64 // Forward cargo bulkhead Z
	rampHingeZ   float64 // Rear loading ramp hinge Z
	rampLength   float64 // Rear loading ramp length
	wingRootZ    float64 // Wing quarter-chord Z at root
	wingRootY    float64 // High-mounted wing root Y
	wingRootChd  float64 // Wing chord at root
	wingTipChd   float64 // Wing chord at tip
	wingSweep    float64 // Wing aft sweep offset at tip (negative Z delta)
	wingDihedral float64 // Wing dihedral angle (radians)
	tailFinBaseZ float64 // Vertical stabilizer base leading edge Z
	tailTipY     float64 // Vertical stabilizer tip Y
	hStabY       float64 // Horizontal stabilizer Y (T-tail or cruciform)
	hStabSpan    float64 // Horizontal stabilizer half-span
	mainGearZ    float64 // Main landing gear pod center Z
	noseGearZ    float64 // Nose landing gear strut Z
	wheelRadius  float64 // Main wheel tire radius
	noseWheelR   float64 // Nose wheel tire radius
	wheelBottomY float64 // Bottom of tires Y in local frame (shifted to 0 when grounding)
	sponsonHalfW float64 // Outer X of landing gear sponson pod
	propPhase    float64 // Deterministic propeller / fan rotation phase (radians)
}

func mcrgpComputeLayout(opts mcrgpOptions, rng *mcrgpRNG) mcrgpLayout {
	l := opts.Length
	w := opts.Wingspan
	h := opts.Height

	var (
		fuseWRatio float64
		fuseHRatio float64
		groundClr  float64
		wheelR     float64
		wingChdR   float64
		wingTipR   float64
		sweepR     float64
		dihedral   float64
		hStabRelY  float64
		hStabSpanR float64
	)

	switch opts.Style {
	case mcrgpStyleBush:
		fuseWRatio = 0.088
		fuseHRatio = 0.095
		groundClr = h * 0.20
		wheelR = math.Max(0.46, h*0.092)
		wingChdR = l * 0.165
		wingTipR = 0.62
		sweepR = 0.04
		dihedral = 0.035
		hStabRelY = 0.72 // Cruciform high-mid tailplane
		hStabSpanR = 0.21
	case mcrgpStyleDropship:
		fuseWRatio = 0.112
		fuseHRatio = 0.092
		groundClr = h * 0.18
		wheelR = math.Max(0.48, h*0.072)
		wingChdR = l * 0.215
		wingTipR = 0.52
		sweepR = 0.15
		dihedral = -0.045 // Subtle armored anhedral
		hStabRelY = 0.94  // Armored T-tail
		hStabSpanR = 0.22
	default: // military
		fuseWRatio = 0.082
		fuseHRatio = 0.080
		groundClr = h * 0.145
		wheelR = math.Max(0.55, h*0.062)
		wingChdR = l * 0.160
		wingTipR = 0.48
		sweepR = 0.09
		dihedral = -0.018
		hStabRelY = 0.92 // High T-tail / cruciform
		hStabSpanR = 0.20
	}

	fuseHalfW := math.Max(1.05, l*fuseWRatio)
	fuseHalfH := math.Max(1.05, l*fuseHRatio)
	wheelBottomY := 0.0
	fuseCenterY := groundClr + fuseHalfH
	floorY := fuseCenterY - fuseHalfH*0.72
	ceilingY := fuseCenterY + fuseHalfH*0.78

	// Ensure tail tip reaches approximately opts.Height above wheelBottomY.
	tailTipY := math.Max(fuseCenterY+fuseHalfH*2.2, h)
	hStabY := fuseCenterY + fuseHalfH*0.95 + (tailTipY-(fuseCenterY+fuseHalfH*0.95))*hStabRelY

	noseZ := l * 0.50
	tailZ := -l * 0.50
	rampHingeZ := -l * 0.16
	rampLength := l * 0.175

	return mcrgpLayout{
		length:       l,
		wingspan:     w,
		height:       h,
		fuseHalfW:    fuseHalfW,
		fuseHalfH:    fuseHalfH,
		fuseCenterY:  fuseCenterY,
		floorY:       floorY,
		ceilingY:     ceilingY,
		noseZ:        noseZ,
		tailZ:        tailZ,
		cockpitZ:     l * 0.34,
		bayFrontZ:    l * 0.20,
		rampHingeZ:   rampHingeZ,
		rampLength:   rampLength,
		wingRootZ:    l * 0.05,
		wingRootY:    fuseCenterY + fuseHalfH*0.76,
		wingRootChd:  wingChdR,
		wingTipChd:   wingChdR * wingTipR,
		wingSweep:    w * 0.5 * sweepR,
		wingDihedral: dihedral,
		tailFinBaseZ: -l * 0.31,
		tailTipY:     tailTipY,
		hStabY:       hStabY,
		hStabSpan:    w * hStabSpanR,
		mainGearZ:    -l * 0.02,
		noseGearZ:    l * 0.36,
		wheelRadius:  wheelR,
		noseWheelR:   wheelR * 0.72,
		wheelBottomY: wheelBottomY,
		sponsonHalfW: fuseHalfW * 1.46,
		propPhase:    rng.float64() * 2.0 * math.Pi,
	}
}

func mcrgpBuild(opts mcrgpOptions) (*scenemodel.Built, mcrgpReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mcrgpDefaultStyle
	}
	switch style {
	case mcrgpStyleMilitary, mcrgpStyleBush, mcrgpStyleDropship:
	default:
		return nil, mcrgpReport{}, fmt.Errorf("gen mesh cargoplane: unsupported style %q", opts.Style)
	}

	matPreset := strings.ToLower(strings.TrimSpace(opts.Material))
	if matPreset == "" || matPreset == mcrgpMatAuto {
		matPreset = mcrgpResolveMaterial(style, mcrgpMatAuto)
	}
	switch matPreset {
	case mcrgpMatOlive, mcrgpMatArctic, mcrgpMatDesert, mcrgpMatStealth, mcrgpMatCivilian:
	default:
		return nil, mcrgpReport{}, fmt.Errorf("gen mesh cargoplane: unsupported material %q", opts.Material)
	}

	defL, defW, defH := mcrgpStyleDefaults(style)
	l, w, h := opts.Length, opts.Wingspan, opts.Height
	if l == 0 {
		l = defL
	}
	if w == 0 {
		w = defW
	}
	if h == 0 {
		h = defH
	}
	if !mcrgpIsFinite(l) || l < mcrgpMinLength || l > mcrgpMaxLength {
		return nil, mcrgpReport{}, fmt.Errorf("gen mesh cargoplane: length out of range: %v", l)
	}
	if !mcrgpIsFinite(w) || w < mcrgpMinWingspan || w > mcrgpMaxWingspan {
		return nil, mcrgpReport{}, fmt.Errorf("gen mesh cargoplane: wingspan out of range: %v", w)
	}
	if !mcrgpIsFinite(h) || h < mcrgpMinHeight || h > mcrgpMaxHeight {
		return nil, mcrgpReport{}, fmt.Errorf("gen mesh cargoplane: height out of range: %v", h)
	}
	if !mcrgpIsFinite(opts.Open) || opts.Open < 0 || opts.Open > 1 {
		return nil, mcrgpReport{}, fmt.Errorf("gen mesh cargoplane: open out of range: %v", opts.Open)
	}

	opts.Style = style
	opts.Material = matPreset
	opts.Length = l
	opts.Wingspan = w
	opts.Height = h

	mats := &mcrgpMaterials{
		hull:      &mcrgpSubmesh{},
		trim:      &mcrgpSubmesh{},
		metal:     &mcrgpSubmesh{},
		darkmetal: &mcrgpSubmesh{},
		interior:  &mcrgpSubmesh{},
		cargo:     &mcrgpSubmesh{},
		rubber:    &mcrgpSubmesh{},
		glass:     &mcrgpSubmesh{},
		avionics:  &mcrgpSubmesh{},
		navRed:    &mcrgpSubmesh{},
		navGreen:  &mcrgpSubmesh{},
	}
	rng := mcrgpNewRNG(opts.Seed)
	lay := mcrgpComputeLayout(opts, rng)

	mcrgpBuildFuselageAndRamp(opts, lay, rng, mats)
	mcrgpBuildCockpit(opts, lay, mats)
	mcrgpBuildWings(opts, lay, mats)
	mcrgpBuildEngines(opts, lay, rng, mats)
	mcrgpBuildEmpennage(opts, lay, mats)
	mcrgpBuildLandingGear(opts, lay, mats)
	mcrgpBuildCargoHold(opts, lay, rng, mats)

	mcrgpGroundAssembly(mats)

	matDefs := mcrgpMaterialDefs(opts, mats)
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
	node := scene3d.NewNode("cargoplane")
	if err := root.AddChild(node); err != nil {
		return nil, mcrgpReport{}, fmt.Errorf("gen mesh cargoplane: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cargoplane": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cargoplane",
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

	rep := mcrgpReport{
		Style:       style,
		Material:    matPreset,
		Length:      l,
		Wingspan:    w,
		Height:      h,
		Open:        opts.Open,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mcrgpCleanVec3(bMin),
		BoundsMax:   mcrgpCleanVec3(bMax),
	}
	return built, rep, nil
}

func mcrgpWriteGLB(outPath string, opts mcrgpOptions) (mcrgpReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcrgpReport{}, errors.New("gen mesh cargoplane: output path is required")
	}
	built, rep, err := mcrgpBuild(opts)
	if err != nil {
		return mcrgpReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcrgpReport{}, fmt.Errorf("gen mesh cargoplane: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcrgpReport{}, fmt.Errorf("gen mesh cargoplane: mkdir: %w", err)
	}
	if err := mcrgpWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcrgpReport{}, fmt.Errorf("gen mesh cargoplane: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

type mcrgpMatDef struct {
	sub *mcrgpSubmesh
	mat scenemodel.Material
}

func mcrgpMaterialDefs(opts mcrgpOptions, mats *mcrgpMaterials) []mcrgpMatDef {
	var hullCol, trimCol, interiorCol, cargoCol math3d.Vec4
	var hullRough, hullMetal, trimRough float32

	switch opts.Material {
	case mcrgpMatArctic:
		hullCol = math3d.Vec4{X: 0.88, Y: 0.90, Z: 0.93, W: 1.0}
		trimCol = math3d.Vec4{X: 0.88, Y: 0.24, Z: 0.08, W: 1.0} // International rescue orange
		interiorCol = math3d.Vec4{X: 0.34, Y: 0.36, Z: 0.38, W: 1.0}
		cargoCol = math3d.Vec4{X: 0.64, Y: 0.44, Z: 0.22, W: 1.0}
		hullRough = 0.42
		hullMetal = 0.14
		trimRough = 0.38
	case mcrgpMatDesert:
		hullCol = math3d.Vec4{X: 0.68, Y: 0.60, Z: 0.45, W: 1.0}
		trimCol = math3d.Vec4{X: 0.36, Y: 0.28, Z: 0.20, W: 1.0}
		interiorCol = math3d.Vec4{X: 0.36, Y: 0.35, Z: 0.30, W: 1.0}
		cargoCol = math3d.Vec4{X: 0.48, Y: 0.42, Z: 0.28, W: 1.0}
		hullRough = 0.66
		hullMetal = 0.10
		trimRough = 0.60
	case mcrgpMatStealth:
		hullCol = math3d.Vec4{X: 0.18, Y: 0.20, Z: 0.23, W: 1.0}
		trimCol = math3d.Vec4{X: 0.34, Y: 0.38, Z: 0.44, W: 1.0}
		interiorCol = math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.27, W: 1.0}
		cargoCol = math3d.Vec4{X: 0.28, Y: 0.34, Z: 0.40, W: 1.0}
		hullRough = 0.48
		hullMetal = 0.42
		trimRough = 0.34
	case mcrgpMatCivilian:
		hullCol = math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.88, W: 1.0}
		trimCol = math3d.Vec4{X: 0.12, Y: 0.24, Z: 0.46, W: 1.0}
		interiorCol = math3d.Vec4{X: 0.40, Y: 0.42, Z: 0.45, W: 1.0}
		cargoCol = math3d.Vec4{X: 0.58, Y: 0.42, Z: 0.24, W: 1.0}
		hullRough = 0.32
		hullMetal = 0.25
		trimRough = 0.30
	default: // olive
		hullCol = math3d.Vec4{X: 0.31, Y: 0.35, Z: 0.28, W: 1.0}
		trimCol = math3d.Vec4{X: 0.20, Y: 0.22, Z: 0.24, W: 1.0}
		interiorCol = math3d.Vec4{X: 0.32, Y: 0.38, Z: 0.30, W: 1.0}
		cargoCol = math3d.Vec4{X: 0.45, Y: 0.38, Z: 0.24, W: 1.0}
		hullRough = 0.62
		hullMetal = 0.14
		trimRough = 0.52
	}

	avionicsBase := math3d.Vec4{X: 0.10, Y: 0.20, Z: 0.24, W: 1.0}
	avionicsEmissive := math3d.Vec3{}
	navRedBase := math3d.Vec4{X: 0.42, Y: 0.06, Z: 0.06, W: 1.0}
	navRedEmissive := math3d.Vec3{}
	navGreenBase := math3d.Vec4{X: 0.06, Y: 0.38, Z: 0.16, W: 1.0}
	navGreenEmissive := math3d.Vec3{}

	if opts.Lit {
		if opts.Style == mcrgpStyleDropship {
			avionicsBase = math3d.Vec4{X: 0.24, Y: 0.82, Z: 0.98, W: 1.0}
			avionicsEmissive = math3d.Vec3{X: 0.35, Y: 1.45, Z: 1.95}
		} else {
			avionicsBase = math3d.Vec4{X: 0.96, Y: 0.84, Z: 0.48, W: 1.0}
			avionicsEmissive = math3d.Vec3{X: 1.35, Y: 1.05, Z: 0.45}
		}
		navRedBase = math3d.Vec4{X: 0.98, Y: 0.14, Z: 0.10, W: 1.0}
		navRedEmissive = math3d.Vec3{X: 2.10, Y: 0.20, Z: 0.12}
		navGreenBase = math3d.Vec4{X: 0.14, Y: 0.96, Z: 0.38, W: 1.0}
		navGreenEmissive = math3d.Vec3{X: 0.22, Y: 1.85, Z: 0.58}
	}

	return []mcrgpMatDef{
		{
			sub: mats.hull,
			mat: scenemodel.Material{
				Name:      "cargoplane_hull",
				BaseColor: hullCol,
				Roughness: hullRough,
				Metallic:  hullMetal,
			},
		},
		{
			sub: mats.trim,
			mat: scenemodel.Material{
				Name:        "cargoplane_trim",
				DoubleSided: true,
				BaseColor:   trimCol,
				Roughness:   trimRough,
				Metallic:    0.18,
			},
		},
		{
			sub: mats.metal,
			mat: scenemodel.Material{
				Name:        "cargoplane_metal",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.72, Y: 0.75, Z: 0.78, W: 1.0},
				Roughness:   0.28,
				Metallic:    0.86,
			},
		},
		{
			sub: mats.darkmetal,
			mat: scenemodel.Material{
				Name:        "cargoplane_darkmetal",
				DoubleSided: true,
				BaseColor:   math3d.Vec4{X: 0.17, Y: 0.18, Z: 0.21, W: 1.0},
				Roughness:   0.42,
				Metallic:    0.80,
			},
		},
		{
			sub: mats.interior,
			mat: scenemodel.Material{
				Name:      "cargoplane_interior",
				BaseColor: interiorCol,
				Roughness: 0.74,
				Metallic:  0.12,
			},
		},
		{
			sub: mats.cargo,
			mat: scenemodel.Material{
				Name:      "cargoplane_cargo",
				BaseColor: cargoCol,
				Roughness: 0.72,
				Metallic:  0.08,
			},
		},
		{
			sub: mats.rubber,
			mat: scenemodel.Material{
				Name:      "cargoplane_rubber",
				BaseColor: math3d.Vec4{X: 0.10, Y: 0.10, Z: 0.11, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.glass,
			mat: scenemodel.Material{
				Name:        "cargoplane_glass",
				BaseColor:   math3d.Vec4{X: 0.22, Y: 0.34, Z: 0.42, W: 0.48},
				Roughness:   0.08,
				Metallic:    0.10,
				AlphaMode:   render3d.AlphaBlend,
				DoubleSided: true,
			},
		},
		{
			sub: mats.avionics,
			mat: scenemodel.Material{
				Name:      "cargoplane_avionics",
				BaseColor: avionicsBase,
				Emissive:  avionicsEmissive,
				Roughness: 0.22,
				Metallic:  0.15,
			},
		},
		{
			sub: mats.navRed,
			mat: scenemodel.Material{
				Name:      "cargoplane_nav_red",
				BaseColor: navRedBase,
				Emissive:  navRedEmissive,
				Roughness: 0.18,
				Metallic:  0.05,
			},
		},
		{
			sub: mats.navGreen,
			mat: scenemodel.Material{
				Name:      "cargoplane_nav_green",
				BaseColor: navGreenBase,
				Emissive:  navGreenEmissive,
				Roughness: 0.18,
				Metallic:  0.05,
			},
		},
	}
}

// mcrgpBuildFuselageAndRamp constructs the nose, pressurized forward fuselage,
// hollow open-backed cargo bay shell, upswept beaver tailboom, and hinged rear loading ramp.
func mcrgpBuildFuselageAndRamp(opts mcrgpOptions, lay mcrgpLayout, rng *mcrgpRNG, mats *mcrgpMaterials) {
	ringSegs := 18
	if opts.Style == mcrgpStyleDropship {
		ringSegs = 8 // Faceted armored cross-section
	}

	// 1. Forward fuselage from noseZ to bayFrontZ (solid loft).
	type station struct {
		z      float64
		rx     float64
		ryTop  float64
		ryBot  float64
		yOff   float64
		square float64 // superellipse exponent (smaller = boxier)
	}

	fw := lay.fuseHalfW
	fh := lay.fuseHalfH
	cy := lay.fuseCenterY
	l := lay.length

	sqBase := 0.72
	if opts.Style == mcrgpStyleBush {
		sqBase = 0.52 // Boxier bush freighter cross-section
	} else if opts.Style == mcrgpStyleDropship {
		sqBase = 0.65
	}

	fwdStations := []station{
		{z: lay.noseZ, rx: fw * 0.10, ryTop: fh * 0.10, ryBot: fh * 0.10, yOff: -fh * 0.24, square: 1.0},
		{z: lay.noseZ - l*0.035, rx: fw * 0.36, ryTop: fh * 0.32, ryBot: fh * 0.34, yOff: -fh * 0.22, square: 0.90},
		{z: lay.noseZ - l*0.085, rx: fw * 0.66, ryTop: fh * 0.56, ryBot: fh * 0.58, yOff: -fh * 0.18, square: 0.80},
		{z: lay.noseZ - l*0.145, rx: fw * 0.88, ryTop: fh * 0.88, ryBot: fh * 0.82, yOff: -fh * 0.06, square: sqBase},
		{z: lay.noseZ - l*0.215, rx: fw * 0.98, ryTop: fh * 1.00, ryBot: fh * 0.94, yOff: 0.0, square: sqBase},
		{z: lay.bayFrontZ, rx: fw, ryTop: fh, ryBot: fh * 0.95, yOff: 0.0, square: sqBase},
	}

	fwdRings := make([][][3]float64, len(fwdStations))
	for i, st := range fwdStations {
		fwdRings[i] = mcrgpFuseRing(st.z, cy+st.yOff, st.rx, st.ryTop, st.ryBot, st.square, ringSegs)
	}
	mats.hull.addLoft(fwdRings, true, true, true)

	// Nose weather radome / armored sensor cap.
	radomeRings := [][][3]float64{
		mcrgpFuseRing(lay.noseZ+l*0.012, cy-fh*0.24, fw*0.02, fh*0.02, fh*0.02, 1.0, 12),
		mcrgpFuseRing(lay.noseZ+l*0.002, cy-fh*0.24, fw*0.14, fh*0.14, fh*0.14, 1.0, 12),
		mcrgpFuseRing(lay.noseZ-l*0.026, cy-fh*0.22, fw*0.33, fh*0.30, fh*0.31, 0.92, 12),
	}
	mats.trim.addLoft(radomeRings, true, true, false)

	// Anti-glare dark panel ahead of cockpit.
	mats.trim.addBox(0, cy+fh*0.44, lay.noseZ-l*0.095, fw*0.86, fh*0.08, l*0.085)

	// 2. Mid fuselage cargo-bay section (from bayFrontZ to rampHingeZ):
	// Built as thick outer+inner walls so the rear opening looks straight into the cargo hold.
	bayLen := lay.bayFrontZ - lay.rampHingeZ
	bayMidZ := 0.5 * (lay.bayFrontZ + lay.rampHingeZ)
	wallT := math.Max(0.16, fw*0.12)
	innerHalfW := fw - wallT
	innerFloorY := lay.floorY
	innerCeilY := lay.ceilingY
	outerBotY := cy - fh*0.95
	outerTopY := cy + fh

	// Floor slab (outer belly hull + interior cargo deck).
	floorH := innerFloorY - outerBotY
	if floorH < 0.14 {
		floorH = 0.14
	}
	mats.hull.addBox(0, outerBotY+floorH*0.42, bayMidZ, fw*2.0, floorH*0.84, bayLen)
	mats.interior.addBox(0, innerFloorY-0.03, bayMidZ, innerHalfW*2.0, 0.06, bayLen)

	// Roof arch (outer upper hull + interior ceiling liner).
	roofH := outerTopY - innerCeilY
	if roofH < 0.16 {
		roofH = 0.16
	}
	mats.hull.addBox(0, innerCeilY+roofH*0.56, bayMidZ, fw*1.86, roofH*0.88, bayLen)
	mats.interior.addBox(0, innerCeilY+0.03, bayMidZ, innerHalfW*1.92, 0.06, bayLen)

	// Left and right cargo bay sidewalls with chamfered upper/lower shoulders.
	sideH := innerCeilY - innerFloorY
	sideMidY := 0.5 * (innerFloorY + innerCeilY)
	for _, side := range []float64{-1, 1} {
		// Outer hull wall
		mats.hull.addBox(side*(fw-wallT*0.42), sideMidY, bayMidZ, wallT*0.84, sideH+roofH*0.4, bayLen)
		// Inner cabin wall
		mats.interior.addBox(side*(innerHalfW+0.04), sideMidY, bayMidZ, 0.08, sideH, bayLen)
		// Upper shoulder fairing
		mats.hull.addBox(side*(fw*0.84), innerCeilY+roofH*0.35, bayMidZ, fw*0.30, roofH*0.58, bayLen)
		// Lower belly chine fairing
		mats.hull.addBox(side*(fw*0.86), outerBotY+floorH*0.60, bayMidZ, fw*0.28, floorH*0.75, bayLen)
		// Fuselage livery cheatline stripe along outer sidewall
		mats.trim.addBox(side*(fw+0.015), cy+fh*0.04, bayMidZ, 0.03, fh*0.18, bayLen*0.96)
	}

	// Forward bulkhead wall closing the front of the cargo bay.
	mats.interior.addBox(0, sideMidY, lay.bayFrontZ-0.05, innerHalfW*2.0, sideH, 0.10)

	// Side cabin portholes & paratroop door frames on both sides.
	numPortholes := 4
	if opts.Style == mcrgpStyleBush {
		numPortholes = 5
	} else if opts.Style == mcrgpStyleDropship {
		numPortholes = 2
	}
	for _, side := range []float64{-1, 1} {
		for i := 0; i < numPortholes; i++ {
			t := (float64(i) + 0.8) / (float64(numPortholes) + 0.6)
			pz := lay.bayFrontZ - t*bayLen*0.72
			py := cy + fh*0.24
			px := side * (fw + 0.015)
			mats.darkmetal.addBox(px, py, pz, 0.04, fh*0.24, fh*0.26)
			mats.glass.addBox(side*(fw+0.032), py, pz, 0.02, fh*0.17, fh*0.19)
		}
		// Rear side paratroop / crew door frame
		doorZ := lay.rampHingeZ + bayLen*0.14
		mats.trim.addBox(side*(fw+0.018), cy-fh*0.08, doorZ, 0.035, fh*0.78, fh*0.44)
		mats.darkmetal.addBox(side*(fw+0.028), cy+fh*0.10, doorZ, 0.025, fh*0.18, fh*0.20)
	}

	// 3. Upswept beaver tailboom above and behind the cargo ramp opening.
	tailTopY := cy + fh
	tailStartBotY := innerCeilY - fh*0.04
	tailMidZ := lay.rampHingeZ - lay.rampLength*0.95
	tailRings := [][][3]float64{
		mcrgpFuseRing(lay.rampHingeZ+0.15, 0.5*(tailTopY+tailStartBotY), fw*0.96, 0.5*(tailTopY-tailStartBotY), 0.5*(tailTopY-tailStartBotY), sqBase, ringSegs),
		mcrgpFuseRing(lay.rampHingeZ-lay.rampLength*0.45, cy+fh*0.58, fw*0.86, fh*0.42, fh*0.38, sqBase, ringSegs),
		mcrgpFuseRing(tailMidZ, cy+fh*0.64, fw*0.62, fh*0.44, fh*0.46, 0.80, ringSegs),
		mcrgpFuseRing(lay.tailZ+l*0.08, cy+fh*0.72, fw*0.34, fh*0.36, fh*0.34, 0.90, ringSegs),
		mcrgpFuseRing(lay.tailZ, cy+fh*0.76, fw*0.10, fh*0.14, fh*0.12, 1.0, ringSegs),
	}
	mats.hull.addLoft(tailRings, true, true, true)

	// Side rear cheek fairings flanking the ramp opening.
	for _, side := range []float64{-1, 1} {
		cheekZ := lay.rampHingeZ - lay.rampLength*0.25
		mats.hull.addBox(side*(fw*0.92), cy+fh*0.26, cheekZ, wallT*0.95, fh*0.96, lay.rampLength*0.55)
	}

	// Dorsal wing-box / spine fairing and SATCOM radome.
	spineLen := bayLen * 0.85
	mats.hull.addBox(0, outerTopY+fh*0.12, lay.wingRootZ-l*0.02, fw*1.12, fh*0.26, spineLen*0.56)
	if opts.Style == mcrgpStyleMilitary {
		// Dorsal SATCOM dome + UHF blade antennas
		mats.trim.addBeam([3]float64{0, outerTopY + fh*0.14, lay.bayFrontZ - l*0.04}, [3]float64{0, outerTopY + fh*0.34, lay.bayFrontZ - l*0.04}, fw*0.26, fw*0.16, 12)
		mats.darkmetal.addBox(0, outerTopY+fh*0.34, lay.bayFrontZ+l*0.03, 0.04, fh*0.36, 0.24)
		mats.darkmetal.addBox(0, outerTopY+fh*0.30, lay.rampHingeZ-l*0.06, 0.04, fh*0.32, 0.20)
	} else if opts.Style == mcrgpStyleBush {
		// Rugged roof cargo rack rails + VHF whip mast
		for _, side := range []float64{-1, 1} {
			mats.metal.addBox(side*fw*0.56, outerTopY+fh*0.14, bayMidZ, 0.06, 0.14, bayLen*0.52)
		}
		mats.darkmetal.addBeam([3]float64{0, outerTopY + fh*0.06, lay.cockpitZ - l*0.08}, [3]float64{0, outerTopY + fh*0.58, lay.cockpitZ - l*0.11}, 0.03, 0.015, 8)
	} else {
		// Dropship dorsal armored radiator vents & sensor spine
		for i := 0; i < 4; i++ {
			vz := lay.wingRootZ - l*0.08 + float64(i)*l*0.065
			mats.darkmetal.addBox(0, outerTopY+fh*0.24, vz, fw*0.76, fh*0.14, l*0.032)
		}
	}

	// 4. Hinged rear loading ramp & upper clamshell cargo door (-open).
	mcrgpBuildRearRamp(opts, lay, innerHalfW, innerFloorY, innerCeilY, mats)
	_ = rng
}

func mcrgpBuildRearRamp(opts mcrgpOptions, lay mcrgpLayout, innerHalfW, floorY, ceilY float64, mats *mcrgpMaterials) {
	rampW := innerHalfW * 1.92
	rampL := lay.rampLength
	rampT := math.Max(0.16, lay.fuseHalfH*0.12)

	// Compute ramp angle:
	// At open=0: pitched upward so the ramp seals the rear opening cleanly against the beaver tail.
	// At open=1: pitched downward so the outer tip approaches ground level (wheelBottomY + 0.06) without dipping below 0.
	closedDy := (ceilY - floorY) * 0.56
	closedAngle := math.Atan2(closedDy, rampL)

	maxDrop := (floorY - lay.wheelBottomY) - rampT*0.65 - 0.05
	if maxDrop < 0.05 {
		maxDrop = 0.05
	}
	if maxDrop > rampL*0.88 {
		maxDrop = rampL * 0.88
	}
	openAngle := -math.Asin(maxDrop / rampL)

	// Interpolate angle by opts.Open.
	rampAngle := closedAngle + (openAngle-closedAngle)*opts.Open

	// Local basis for the ramp:
	// ux = +X (width), uz = along ramp aftward (-Z*cos + Y*sin), uy = ramp upward normal (Y*cos + Z*sin).
	ca, sa := math.Cos(rampAngle), math.Sin(rampAngle)
	ux := [3]float64{1, 0, 0}
	uz := [3]float64{0, sa, -ca}
	uy := [3]float64{0, ca, sa}

	hinge := [3]float64{0, floorY, lay.rampHingeZ}
	rampCenter := [3]float64{
		hinge[0] + uz[0]*(rampL*0.5) - uy[0]*(rampT*0.45),
		hinge[1] + uz[1]*(rampL*0.5) - uy[1]*(rampT*0.45),
		hinge[2] + uz[2]*(rampL*0.5) - uy[2]*(rampT*0.45),
	}

	// Main ramp hull belly + interior tread deck.
	mats.hull.addOrientedBox(rampCenter, ux, uy, uz, rampW, rampT*0.72, rampL)
	deckCenter := [3]float64{
		hinge[0] + uz[0]*(rampL*0.5) + uy[0]*(rampT*0.02),
		hinge[1] + uz[1]*(rampL*0.5) + uy[1]*(rampT*0.02),
		hinge[2] + uz[2]*(rampL*0.5) + uy[2]*(rampT*0.02),
	}
	mats.interior.addOrientedBox(deckCenter, ux, uy, uz, rampW*0.94, rampT*0.24, rampL*0.96)

	// Twin metallic wheel-track tread plates along the ramp deck.
	for _, side := range []float64{-1, 1} {
		trackCenter := [3]float64{
			deckCenter[0] + side*rampW*0.28,
			deckCenter[1] + uy[1]*(rampT*0.14),
			deckCenter[2] + uy[2]*(rampT*0.14),
		}
		mats.metal.addOrientedBox(trackCenter, ux, uy, uz, rampW*0.22, 0.04, rampL*0.92)
		// Raised ramp side curbs / guard rails
		railCenter := [3]float64{
			deckCenter[0] + side*(rampW*0.47),
			deckCenter[1] + uy[1]*(rampT*0.55),
			deckCenter[2] + uy[2]*(rampT*0.55),
		}
		mats.trim.addOrientedBox(railCenter, ux, uy, uz, rampT*0.55, rampT*0.85, rampL*0.94)
	}

	// Hinged folding toe-lip at the aft end of the ramp (unfolds when open > 0.4).
	toeL := rampL * 0.16
	toeTip := [3]float64{
		hinge[0] + uz[0]*rampL,
		hinge[1] + uz[1]*rampL,
		hinge[2] + uz[2]*rampL,
	}
	toeCenter := [3]float64{
		toeTip[0] + uz[0]*(toeL*0.48),
		math.Max(lay.wheelBottomY+0.04, toeTip[1]+uz[1]*(toeL*0.48)),
		toeTip[2] + uz[2]*(toeL*0.48),
	}
	mats.metal.addOrientedBox(toeCenter, ux, uy, uz, rampW*0.90, rampT*0.35, toeL)

	// Twin hydraulic actuator pistons connecting upper bulkhead to mid-ramp sides.
	for _, side := range []float64{-1, 1} {
		pTop := [3]float64{side * (rampW * 0.47), floorY + (ceilY-floorY)*0.68, lay.rampHingeZ + 0.10}
		pBot := [3]float64{
			hinge[0] + side*(rampW*0.47) + uz[0]*(rampL*0.58) + uy[0]*(rampT*0.45),
			hinge[1] + uz[1]*(rampL*0.58) + uy[1]*(rampT*0.45),
			hinge[2] + uz[2]*(rampL*0.58) + uy[2]*(rampT*0.45),
		}
		pMid := [3]float64{
			0.5 * (pTop[0] + pBot[0]),
			0.5 * (pTop[1] + pBot[1]),
			0.5 * (pTop[2] + pBot[2]),
		}
		mats.darkmetal.addBeam(pTop, pMid, 0.065, 0.065, 8)
		mats.metal.addBeam(pMid, pBot, 0.042, 0.042, 8)
	}

	// Upper clamshell cargo door (swings up into tailboom as -open increases).
	doorL := rampL * 0.56
	doorClosedAngle := -0.34
	doorOpenAngle := 0.22
	doorAngle := doorClosedAngle + (doorOpenAngle-doorClosedAngle)*opts.Open
	dca, dsa := math.Cos(doorAngle), math.Sin(doorAngle)
	duz := [3]float64{0, dsa, -dca}
	duy := [3]float64{0, dca, dsa}
	doorHinge := [3]float64{0, ceilY - 0.06, lay.rampHingeZ - rampL*0.38}
	doorCenter := [3]float64{
		doorHinge[0] + duz[0]*(doorL*0.5),
		doorHinge[1] + duz[1]*(doorL*0.5),
		doorHinge[2] + duz[2]*(doorL*0.5),
	}
	mats.hull.addOrientedBox(doorCenter, ux, duy, duz, rampW*0.92, rampT*0.55, doorL)
}

func mcrgpBuildCockpit(opts mcrgpOptions, lay mcrgpLayout, mats *mcrgpMaterials) {
	fw := lay.fuseHalfW
	fh := lay.fuseHalfH
	cy := lay.fuseCenterY
	cz := lay.cockpitZ
	l := lay.length

	// Cockpit glazed canopy assembly positioned on the upper forward fuselage.
	winW := fw * 1.48
	winH := fh * 0.60
	winY := cy + fh*0.48
	winZ := cz + l*0.025

	// Main sloped front windscreen panes (left & right angled panes).
	slopeAngle := 0.52
	if opts.Style == mcrgpStyleBush {
		slopeAngle = 0.36 // More upright bush windscreen
	} else if opts.Style == mcrgpStyleDropship {
		slopeAngle = 0.68 // Aggressive stealth sloped armored canopy
	}
	ca, sa := math.Cos(slopeAngle), math.Sin(slopeAngle)

	for _, side := range []float64{-1, 1} {
		// Front angled glass pane
		yaw := side * 0.26
		cyw, syw := math.Cos(yaw), math.Sin(yaw)
		ux := [3]float64{cyw, 0, -syw}
		uy := [3]float64{syw * sa, ca, cyw * sa}
		uz := [3]float64{syw * ca, -sa, cyw * ca}
		paneCenter := [3]float64{side * winW * 0.24, winY, winZ + l*0.022}
		mats.glass.addOrientedBox(paneCenter, ux, uy, uz, winW*0.46, winH, 0.06)

		// Side flight-deck window
		sideCenter := [3]float64{side * (fw * 0.80), winY + fh*0.02, cz - l*0.022}
		mats.glass.addBox(sideCenter[0], sideCenter[1], sideCenter[2], 0.06, winH*0.82, l*0.068)
		// Window mullions
		mats.darkmetal.addBox(side*(fw*0.81), winY+winH*0.42, cz-l*0.022, 0.09, 0.07, l*0.076)
		mats.darkmetal.addBox(side*(fw*0.81), winY-winH*0.40, cz-l*0.022, 0.09, 0.07, l*0.076)
		mats.darkmetal.addBox(side*(fw*0.81), winY, cz-l*0.056, 0.09, winH*0.88, 0.08)

		// Eyebrow upper corner window for military & bush styles
		if opts.Style != mcrgpStyleDropship {
			mats.glass.addBox(side*winW*0.26, winY+winH*0.46, winZ-l*0.008, winW*0.36, winH*0.24, l*0.036)
		}
	}

	// Center windscreen post + brow frame.
	mats.darkmetal.addBeam(
		[3]float64{0, winY - winH*0.44, winZ + l*0.044},
		[3]float64{0, winY + winH*0.44, winZ + l*0.008},
		0.055, 0.050, 8,
	)
	mats.darkmetal.addBox(0, winY+winH*0.46, winZ+l*0.004, winW*0.96, 0.09, 0.14)
	mats.darkmetal.addBox(0, winY-winH*0.44, winZ+l*0.040, winW*1.02, 0.09, 0.14)

	// Cockpit interior: dashboard glare shield, twin pilot seats, glowing avionics console & HUD.
	mats.interior.addBox(0, winY-winH*0.30, cz+l*0.002, winW*0.88, fh*0.20, l*0.045)
	for _, side := range []float64{-1, 1} {
		// Pilot & co-pilot seats
		mats.interior.addBox(side*fw*0.34, winY-winH*0.28, cz-l*0.032, fw*0.30, fh*0.46, l*0.028)
		// Glowing multi-function avionics displays (visible through canopy glass)
		mats.avionics.addBox(side*fw*0.28, winY-winH*0.18, cz+l*0.016, fw*0.28, fh*0.14, 0.05)
	}
	// Center overhead avionics panel / HUD bar
	mats.avionics.addBox(0, winY+winH*0.14, cz+l*0.008, fw*0.46, fh*0.08, 0.05)

	// Nose pitot probes & dropship chin sensor turret.
	for _, side := range []float64{-1, 1} {
		pBase := [3]float64{side * fw * 0.44, cy - fh*0.22, lay.noseZ - l*0.04}
		pTip := [3]float64{side * fw * 0.46, cy - fh*0.22, lay.noseZ + l*0.015}
		mats.metal.addBeam(pBase, pTip, 0.025, 0.010, 6)
	}
	if opts.Style == mcrgpStyleDropship {
		// Chin electro-optical sensor turret
		turretY := cy - fh*0.64
		turretZ := lay.noseZ - l*0.085
		mats.darkmetal.addBeam([3]float64{0, turretY + fh*0.16, turretZ}, [3]float64{0, turretY - fh*0.14, turretZ}, fw*0.24, fw*0.20, 12)
		mats.avionics.addBox(0, turretY-fh*0.02, turretZ+fw*0.18, fw*0.18, fh*0.10, 0.06)
	}
}

func mcrgpBuildWings(opts mcrgpOptions, lay mcrgpLayout, mats *mcrgpMaterials) {
	halfSpan := lay.wingspan * 0.5
	rootX := lay.fuseHalfW * 0.72
	spanLen := halfSpan - rootX
	if spanLen < 2.0 {
		spanLen = 2.0
	}

	rootChd := lay.wingRootChd
	tipChd := lay.wingTipChd
	rootThick := rootChd * 0.145
	tipThick := tipChd * 0.105

	const stations = 7
	for _, side := range []float64{-1, 1} {
		rings := make([][][3]float64, stations)
		deiceRings := make([][][3]float64, stations)

		for i := 0; i < stations; i++ {
			t := float64(i) / float64(stations-1)
			x := side * (rootX + t*spanLen)
			// Slight gull/anhedral drop on outer wing for military & dropship, steady dihedral for bush
			y := lay.wingRootY + t*spanLen*math.Tan(lay.wingDihedral)
			if opts.Style == mcrgpStyleDropship && t > 0.78 {
				y -= (t - 0.78) * spanLen * 0.22 // Downturned armored wingtip
			}
			chord := rootChd + (tipChd-rootChd)*t
			thick := rootThick + (tipThick-rootThick)*t
			// Quarter-chord line sweeps aft (-Z)
			qcZ := lay.wingRootZ - t*lay.wingSweep

			rings[i] = mcrgpAirfoilRing(x, y, qcZ, chord, thick, 14)
			deiceRings[i] = mcrgpAirfoilLeadingEdge(x, y, qcZ, chord, thick*1.04)
		}

		// When side < 0, x decreases along stations so flip winding by reversing ring order.
		if side < 0 {
			mcrgpReverseRings(rings)
			mcrgpReverseRings(deiceRings)
		}
		mats.hull.addLoft(rings, true, true, true)
		mats.trim.addLoft(deiceRings, true, true, true)

		// Wingtip fairing + accent band + navigation strobe light.
		tipX := side * halfSpan
		tipY := lay.wingRootY + spanLen*math.Tan(lay.wingDihedral)
		if opts.Style == mcrgpStyleDropship {
			tipY -= 0.22 * spanLen * 0.22
		}
		tipZ := lay.wingRootZ - lay.wingSweep
		mats.trim.addBox(tipX-side*spanLen*0.045, tipY, tipZ-tipChd*0.12, spanLen*0.09, tipThick*1.12, tipChd*0.86)

		// Navigation strobe pod at wingtip leading edge (red port -X, green starboard +X).
		navSub := mats.navGreen
		if side < 0 {
			navSub = mats.navRed
		}
		navPos := [3]float64{tipX + side*0.08, tipY, tipZ + tipChd*0.14}
		mats.darkmetal.addBox(tipX, tipY, tipZ+tipChd*0.08, 0.14, tipThick*0.75, tipChd*0.36)
		navSub.addBox(navPos[0], navPos[1], navPos[2], 0.14, tipThick*0.65, 0.22)

		// Underwing flap-track canoes (aerodynamic fairings).
		flapFracs := []float64{0.24, 0.46, 0.68}
		for _, f := range flapFracs {
			fx := side * (rootX + f*spanLen)
			fy := lay.wingRootY + f*spanLen*math.Tan(lay.wingDihedral)
			fc := rootChd + (tipChd-rootChd)*f
			ft := rootThick + (tipThick-rootThick)*f
			fz := lay.wingRootZ - f*lay.wingSweep - fc*0.58
			mats.hull.addBeam(
				[3]float64{fx, fy - ft*0.55, fz + fc*0.26},
				[3]float64{fx, fy - ft*0.55, fz - fc*0.24},
				ft*0.22, ft*0.08, 8,
			)
		}

		// Style-specific wing hardware:
		switch opts.Style {
		case mcrgpStyleBush:
			// Rugged diagonal wing lift struts from lower fuselage/sponson to mid-wing!
			strutWingX := side * (rootX + spanLen*0.44)
			strutWingY := lay.wingRootY + spanLen*0.44*math.Tan(lay.wingDihedral) - rootThick*0.35
			strutWingZ := lay.wingRootZ - spanLen*0.44*(lay.wingSweep/spanLen)
			strutRoot := [3]float64{side * lay.fuseHalfW * 0.96, lay.floorY + 0.18, lay.wingRootZ - rootChd*0.12}
			mats.metal.addBeam(strutRoot, [3]float64{strutWingX, strutWingY, strutWingZ + rootChd*0.08}, 0.085, 0.075, 8)
			mats.metal.addBeam(
				[3]float64{side * lay.fuseHalfW * 0.96, lay.floorY + 0.18, lay.wingRootZ - rootChd*0.32},
				[3]float64{strutWingX, strutWingY, strutWingZ - rootChd*0.18},
				0.065, 0.060, 8,
			)
		case mcrgpStyleMilitary:
			// Underwing external drop tank between inboard and outboard engines
			tankFrac := 0.40
			tx := side * (rootX + tankFrac*spanLen)
			ty := lay.wingRootY + tankFrac*spanLen*math.Tan(lay.wingDihedral) - rootThick*1.25
			tz := lay.wingRootZ - tankFrac*lay.wingSweep
			tankR := math.Max(0.28, rootThick*0.52)
			tankL := rootChd * 1.15
			// Pylon
			mats.darkmetal.addBox(tx, ty+tankR*1.1, tz, 0.14, tankR*1.2, rootChd*0.42)
			// Tank body
			tRings := [][][3]float64{
				mcrgpCircleRingZ(tx, ty, tz+tankL*0.52, tankR*0.12, 12),
				mcrgpCircleRingZ(tx, ty, tz+tankL*0.34, tankR*0.85, 12),
				mcrgpCircleRingZ(tx, ty, tz+tankL*0.10, tankR, 12),
				mcrgpCircleRingZ(tx, ty, tz-tankL*0.26, tankR*0.92, 12),
				mcrgpCircleRingZ(tx, ty, tz-tankL*0.52, tankR*0.12, 12),
			}
			mats.hull.addLoft(tRings, true, true, true)
		case mcrgpStyleDropship:
			// Armored wingtip stabilizer finlets
			mats.trim.addBox(tipX, tipY+tipThick*0.25, tipZ-tipChd*0.10, 0.14, tipChd*0.42, tipChd*0.72)
		}
	}
}

func mcrgpBuildEngines(opts mcrgpOptions, lay mcrgpLayout, rng *mcrgpRNG, mats *mcrgpMaterials) {
	halfSpan := lay.wingspan * 0.5
	rootX := lay.fuseHalfW * 0.72
	spanLen := halfSpan - rootX

	var fracs []float64
	switch opts.Style {
	case mcrgpStyleBush:
		fracs = []float64{0.31} // Twin-engine bush plane
	case mcrgpStyleDropship:
		fracs = []float64{0.30, 0.76} // Quad VTOL heavy thruster nacelles
	default: // military
		fracs = []float64{0.26, 0.56} // 4-engine turboprop military transport
	}

	for _, side := range []float64{-1, 1} {
		for idx, f := range fracs {
			ex := side * (rootX + f*spanLen)
			ey := lay.wingRootY + f*spanLen*math.Tan(lay.wingDihedral)
			chord := lay.wingRootChd + (lay.wingTipChd-lay.wingRootChd)*f
			thick := chord * 0.13
			ez := lay.wingRootZ - f*lay.wingSweep

			phase := lay.propPhase + float64(idx)*0.85 + side*0.42 + rng.float64()*0.25

			if opts.Style == mcrgpStyleDropship {
				mcrgpBuildVTOLNacelle(ex, ey, ez, chord, thick, phase, mats)
			} else {
				mcrgpBuildTurbopropNacelle(opts.Style, ex, ey, ez, chord, thick, phase, mats)
			}
		}
	}
}

func mcrgpBuildTurbopropNacelle(style string, ex, ey, ez, chord, thick, phase float64, mats *mcrgpMaterials) {
	nacR := math.Max(0.38, thick*0.88)
	nacL := chord * 1.18
	nacY := ey - nacR*0.28
	frontZ := ez + chord*0.25 + nacL*0.48
	backZ := frontZ - nacL

	// Streamlined engine nacelle cowling.
	rings := [][][3]float64{
		mcrgpCircleRingZ(ex, nacY, frontZ, nacR*0.64, 14),
		mcrgpCircleRingZ(ex, nacY, frontZ-nacL*0.14, nacR*0.96, 14),
		mcrgpCircleRingZ(ex, nacY, frontZ-nacL*0.42, nacR, 14),
		mcrgpCircleRingZ(ex, nacY+nacR*0.08, frontZ-nacL*0.76, nacR*0.82, 14),
		mcrgpCircleRingZ(ex, nacY+nacR*0.12, backZ, nacR*0.36, 14),
	}
	mats.hull.addLoft(rings, true, true, true)

	// Metallic intake cowling lip + chin oil-cooler air scoop.
	lipRings := [][][3]float64{
		mcrgpCircleRingZ(ex, nacY, frontZ+0.08, nacR*0.60, 14),
		mcrgpCircleRingZ(ex, nacY, frontZ-0.06, nacR*0.76, 14),
	}
	mats.metal.addLoft(lipRings, true, true, false)
	mats.darkmetal.addBox(ex, nacY-nacR*0.76, frontZ-nacL*0.20, nacR*0.78, nacR*0.48, nacL*0.36)

	// Nacelle accent stripe & rear exhaust pipe.
	mats.trim.addBox(ex, nacY+nacR*0.84, frontZ-nacL*0.44, nacR*0.42, 0.08, nacL*0.52)
	mats.darkmetal.addBeam(
		[3]float64{ex, nacY + nacR*0.10, backZ + nacL*0.12},
		[3]float64{ex, nacY + nacR*0.04, backZ - nacL*0.14},
		nacR*0.30, nacR*0.24, 10,
	)

	// Brushed aluminum propeller spinner cone.
	spinL := nacR * 1.18
	spinZ := frontZ + 0.06
	spinRings := [][][3]float64{
		mcrgpCircleRingZ(ex, nacY, spinZ+spinL, nacR*0.06, 12),
		mcrgpCircleRingZ(ex, nacY, spinZ+spinL*0.62, nacR*0.34, 12),
		mcrgpCircleRingZ(ex, nacY, spinZ+spinL*0.22, nacR*0.52, 12),
		mcrgpCircleRingZ(ex, nacY, spinZ, nacR*0.56, 12),
	}
	mats.metal.addLoft(spinRings, true, true, true)

	// Multi-blade propeller (6 blades for military heavy turboprop, 4 blades for bush).
	bladeCount := 6
	if style == mcrgpStyleBush {
		bladeCount = 4
	}
	bladeLen := nacR * 3.25
	bladeW := nacR * 0.34
	bladeT := nacR * 0.075
	hubZ := spinZ + spinL*0.22

	for b := 0; b < bladeCount; b++ {
		ang := phase + 2.0*math.Pi*float64(b)/float64(bladeCount)
		ca, sa := math.Cos(ang), math.Sin(ang)
		// Radial direction (ur), tangential direction (ut), forward axis (uf = +Z)
		ur := [3]float64{ca, sa, 0}
		// Twist blade by ~26 degrees around radial axis
		tw := 0.45
		ctw, stw := math.Cos(tw), math.Sin(tw)
		ut := [3]float64{-sa * ctw, ca * ctw, stw}
		un := [3]float64{sa * stw, -ca * stw, ctw}

		// Main dark metal blade body
		bCenter := [3]float64{
			ex + ur[0]*(nacR*0.42+bladeLen*0.44),
			nacY + ur[1]*(nacR*0.42+bladeLen*0.44),
			hubZ,
		}
		mats.darkmetal.addOrientedBox(bCenter, ur, ut, un, bladeLen*0.86, bladeW, bladeT)

		// High-visibility safety tip band
		tipCenter := [3]float64{
			ex + ur[0]*(nacR*0.42+bladeLen*0.93),
			nacY + ur[1]*(nacR*0.42+bladeLen*0.93),
			hubZ,
		}
		mats.trim.addOrientedBox(tipCenter, ur, ut, un, bladeLen*0.14, bladeW*0.82, bladeT*0.85)
	}
}

func mcrgpBuildVTOLNacelle(ex, ey, ez, chord, thick, phase float64, mats *mcrgpMaterials) {
	podW := math.Max(0.95, thick*1.95)
	podH := podW * 0.86
	podL := chord * 1.15
	nacY := ey - podH*0.12

	// Armored faceted VTOL thruster pod housing.
	mats.hull.addBox(ex, nacY, ez, podW, podH, podL)
	mats.trim.addBox(ex, nacY+podH*0.48, ez, podW*0.78, podH*0.14, podL*0.84)
	mats.darkmetal.addBox(ex, nacY-podH*0.46, ez-podL*0.10, podW*0.82, podH*0.16, podL*0.72)

	// Circular ducted intake shroud at the front (+Z).
	inR := podH * 0.44
	inZ := ez + podL*0.50
	inRings := [][][3]float64{
		mcrgpCircleRingZ(ex, nacY, inZ+0.24, inR*0.94, 14),
		mcrgpCircleRingZ(ex, nacY, inZ+0.04, inR*1.08, 14),
		mcrgpCircleRingZ(ex, nacY, inZ-0.14, inR*1.04, 14),
	}
	mats.metal.addLoft(inRings, true, true, false)

	// Internal turbine hub + 8 fan blades inside intake.
	mats.metal.addBeam([3]float64{ex, nacY, inZ + 0.18}, [3]float64{ex, nacY, inZ - 0.14}, inR*0.24, inR*0.30, 10)
	for b := 0; b < 8; b++ {
		ang := phase + 2.0*math.Pi*float64(b)/8.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		ur := [3]float64{ca, sa, 0}
		ut := [3]float64{-sa * 0.85, ca * 0.85, 0.52}
		un := [3]float64{sa * 0.52, -ca * 0.52, 0.85}
		bc := [3]float64{ex + ca*inR*0.56, nacY + sa*inR*0.56, inZ + 0.04}
		mats.darkmetal.addOrientedBox(bc, ur, ut, un, inR*0.66, inR*0.18, 0.04)
	}

	// Rear thrust-vectoring exhaust nozzle + louvers + glowing plasma core.
	outZ := ez - podL*0.52
	outRings := [][][3]float64{
		mcrgpCircleRingZ(ex, nacY, outZ+0.12, inR*1.02, 12),
		mcrgpCircleRingZ(ex, nacY, outZ-0.32, inR*0.84, 12),
	}
	mats.darkmetal.addLoft(outRings, true, false, true)
	mats.avionics.addBeam([3]float64{ex, nacY, outZ + 0.02}, [3]float64{ex, nacY, outZ - 0.24}, inR*0.62, inR*0.54, 12)

	// Lower VTOL hover vectoring louvers.
	for i := 0; i < 3; i++ {
		lz := ez - podL*0.22 + float64(i)*podL*0.22
		mats.darkmetal.addBox(ex, nacY-podH*0.54, lz, podW*0.68, 0.08, podL*0.10)
	}
}

func mcrgpBuildEmpennage(opts mcrgpOptions, lay mcrgpLayout, mats *mcrgpMaterials) {
	finBaseY := lay.fuseCenterY + lay.fuseHalfH*0.72
	finTopY := lay.tailTipY
	finH := finTopY - finBaseY
	if finH < 1.8 {
		finH = 1.8
		finTopY = finBaseY + finH
	}

	rootChd := lay.length * 0.19
	tipChd := rootChd * 0.52
	finSweep := finH * 0.58
	rootThick := rootChd * 0.105
	tipThick := tipChd * 0.085

	// Vertical stabilizer lofted from finBaseY to finTopY.
	const vStations = 5
	vRings := make([][][3]float64, vStations)
	vTrimRings := make([][][3]float64, vStations)
	for i := 0; i < vStations; i++ {
		t := float64(i) / float64(vStations-1)
		y := finBaseY + t*finH
		chord := rootChd + (tipChd-rootChd)*t
		thick := rootThick + (tipThick-rootThick)*t
		qcZ := lay.tailFinBaseZ - t*finSweep
		vRings[i] = mcrgpVerticalFinRing(y, qcZ, chord, thick, 12)
		vTrimRings[i] = mcrgpVerticalFinLeadingEdge(y, qcZ, chord, thick*1.04)
	}
	mats.hull.addLoft(vRings, true, true, true)
	mats.trim.addLoft(vTrimRings, true, true, true)

	// Forward dorsal strake fillet blending vertical fin into tailboom.
	strakeBase := [3]float64{0, finBaseY + finH*0.04, lay.tailFinBaseZ + rootChd*0.78}
	strakeTop := [3]float64{0, finBaseY + finH*0.30, lay.tailFinBaseZ + rootChd*0.08}
	mats.hull.addBeam(strakeBase, strakeTop, rootThick*0.48, rootThick*0.32, 8)

	// Top bullet fairing (T-tail junction) + anti-collision red beacon strobe.
	hStabT := (lay.hStabY - finBaseY) / finH
	hStabT = mcrgpClamp(hStabT, 0.35, 0.98)
	hStabZ := lay.tailFinBaseZ - hStabT*finSweep
	bulletR := math.Max(0.24, tipThick*0.95)
	bulletL := tipChd * 1.18
	bRings := [][][3]float64{
		mcrgpCircleRingZ(0, lay.hStabY, hStabZ+bulletL*0.45, bulletR*0.18, 10),
		mcrgpCircleRingZ(0, lay.hStabY, hStabZ+bulletL*0.20, bulletR, 10),
		mcrgpCircleRingZ(0, lay.hStabY, hStabZ-bulletL*0.35, bulletR*0.86, 10),
		mcrgpCircleRingZ(0, lay.hStabY, hStabZ-bulletL*0.58, bulletR*0.18, 10),
	}
	mats.hull.addLoft(bRings, true, true, true)

	// Anti-collision red beacon strobe at top of vertical fin.
	mats.darkmetal.addBox(0, finTopY+0.06, lay.tailFinBaseZ-finSweep, 0.16, 0.10, 0.24)
	mats.navRed.addBox(0, finTopY+0.16, lay.tailFinBaseZ-finSweep, 0.12, 0.14, 0.16)

	// Horizontal stabilizers (T-tail for military/dropship, cruciform for bush).
	hRootChd := rootChd * 0.66
	hTipChd := hRootChd * 0.54
	hSweep := lay.hStabSpan * 0.26
	hDihedral := 0.0
	if opts.Style == mcrgpStyleDropship {
		hDihedral = -0.08
	}

	const hStations = 5
	for _, side := range []float64{-1, 1} {
		hRings := make([][][3]float64, hStations)
		hTrim := make([][][3]float64, hStations)
		for i := 0; i < hStations; i++ {
			t := float64(i) / float64(hStations-1)
			x := side * (0.12 + t*lay.hStabSpan)
			y := lay.hStabY + t*lay.hStabSpan*math.Tan(hDihedral)
			chord := hRootChd + (hTipChd-hRootChd)*t
			thick := chord * 0.105
			qcZ := hStabZ - t*hSweep
			hRings[i] = mcrgpAirfoilRing(x, y, qcZ, chord, thick, 12)
			hTrim[i] = mcrgpAirfoilLeadingEdge(x, y, qcZ, chord, thick*1.04)
		}
		if side < 0 {
			mcrgpReverseRings(hRings)
			mcrgpReverseRings(hTrim)
		}
		mats.hull.addLoft(hRings, true, true, true)
		mats.trim.addLoft(hTrim, true, true, true)
	}
}

func mcrgpBuildLandingGear(opts mcrgpOptions, lay mcrgpLayout, mats *mcrgpMaterials) {
	fw := lay.fuseHalfW
	fh := lay.fuseHalfH
	cy := lay.fuseCenterY
	wR := lay.wheelRadius
	wheelCenterY := lay.wheelBottomY + wR
	sponsonY := cy - fh*0.58

	// 1. Retractable main landing gear sponsons (pods) on left and right lower fuselage.
	sponsonL := lay.length * 0.24
	if opts.Style == mcrgpStyleBush {
		sponsonL = lay.length * 0.16
	}
	sponsonW := fw * 0.54
	sponsonH := fh * 0.68

	for _, side := range []float64{-1, 1} {
		sx := side * (fw + sponsonW*0.36)
		// Aerodynamic sponson pod lofted along Z
		sRings := [][][3]float64{
			mcrgpFuseRing(lay.mainGearZ+sponsonL*0.55, sponsonY, sponsonW*0.12, sponsonH*0.18, sponsonH*0.16, 0.85, 12),
			mcrgpFuseRing(lay.mainGearZ+sponsonL*0.32, sponsonY, sponsonW*0.52, sponsonH*0.48, sponsonH*0.46, 0.72, 12),
			mcrgpFuseRing(lay.mainGearZ-sponsonL*0.30, sponsonY, sponsonW*0.52, sponsonH*0.48, sponsonH*0.46, 0.72, 12),
			mcrgpFuseRing(lay.mainGearZ-sponsonL*0.58, sponsonY, sponsonW*0.12, sponsonH*0.18, sponsonH*0.16, 0.85, 12),
		}
		// Offset rings horizontally by sx
		for ri := range sRings {
			for pi := range sRings[ri] {
				sRings[ri][pi][0] += sx
			}
		}
		mats.hull.addLoft(sRings, true, true, true)

		// Open gear bay door hinged on outer edge of sponson
		mats.trim.addBox(sx+side*sponsonW*0.50, sponsonY-sponsonH*0.52, lay.mainGearZ, 0.06, sponsonH*0.44, sponsonL*0.52)

		// Main landing gear struts and wheel bogies.
		gx := side * (fw + sponsonW*0.42)
		strutTopY := sponsonY - sponsonH*0.10

		switch opts.Style {
		case mcrgpStyleMilitary:
			// Tandem bogie (front + rear dual wheels per side = 4 main wheels per side)
			for _, dz := range []float64{wR * 1.15, -wR * 1.15} {
				wz := lay.mainGearZ + dz
				mats.metal.addBeam([3]float64{gx, strutTopY, wz}, [3]float64{gx, wheelCenterY, wz}, 0.11, 0.09, 10)
				mats.darkmetal.addBeam([3]float64{gx - side*0.26, strutTopY, wz}, [3]float64{gx, wheelCenterY + wR*0.35, wz}, 0.065, 0.06, 8)
				// Dual wheels on axle
				axleW := wR * 0.92
				mats.metal.addBeam([3]float64{gx - axleW*0.5, wheelCenterY, wz}, [3]float64{gx + axleW*0.5, wheelCenterY, wz}, 0.08, 0.08, 8)
				mcrgpAddWheel(gx-axleW*0.34, wheelCenterY, wz, wR, wR*0.44, 16, mats)
				mcrgpAddWheel(gx+axleW*0.34, wheelCenterY, wz, wR, wR*0.44, 16, mats)
			}
		case mcrgpStyleBush:
			// Oversized rugged tundra tires + Arctic snow ski blades
			mats.metal.addBeam([3]float64{gx, strutTopY, lay.mainGearZ}, [3]float64{gx, wheelCenterY, lay.mainGearZ}, 0.12, 0.10, 10)
			mats.darkmetal.addBeam([3]float64{side * fw * 0.88, strutTopY + 0.10, lay.mainGearZ - 0.35}, [3]float64{gx, wheelCenterY + wR*0.25, lay.mainGearZ}, 0.075, 0.07, 8)
			mcrgpAddWheel(gx, wheelCenterY, lay.mainGearZ, wR, wR*0.76, 16, mats)
			// Arctic ski blade mounted alongside the tundra tire (slightly above bottom so tire grounds cleanly)
			skiY := lay.wheelBottomY + wR*0.24
			skiL := wR * 4.4
			mats.trim.addBox(gx+side*wR*0.58, skiY, lay.mainGearZ+wR*0.2, wR*0.44, 0.08, skiL)
			mats.trim.addOrientedBox(
				[3]float64{gx + side*wR*0.58, skiY + wR*0.22, lay.mainGearZ + skiL*0.56},
				[3]float64{1, 0, 0},
				[3]float64{0, 0.86, -0.51},
				[3]float64{0, 0.51, 0.86},
				wR*0.44, 0.08, wR*0.95,
			)
		case mcrgpStyleDropship:
			// Heavy articulated armored shock strut + dual rugged wheels + hydraulic landing skid pad
			mats.darkmetal.addBeam([3]float64{gx, strutTopY, lay.mainGearZ + 0.35}, [3]float64{gx, wheelCenterY + wR*0.18, lay.mainGearZ}, 0.15, 0.12, 10)
			mats.metal.addBeam([3]float64{gx, strutTopY - 0.10, lay.mainGearZ - 0.55}, [3]float64{gx, wheelCenterY + wR*0.30, lay.mainGearZ}, 0.09, 0.08, 8)
			axleW := wR * 1.10
			mats.metal.addBeam([3]float64{gx - axleW*0.5, wheelCenterY, lay.mainGearZ}, [3]float64{gx + axleW*0.5, wheelCenterY, lay.mainGearZ}, 0.09, 0.09, 8)
			mcrgpAddWheel(gx-axleW*0.36, wheelCenterY, lay.mainGearZ, wR, wR*0.48, 14, mats)
			mcrgpAddWheel(gx+axleW*0.36, wheelCenterY, lay.mainGearZ, wR, wR*0.48, 14, mats)
			// Armored footpad fairing above axle
			mats.hull.addBox(gx, wheelCenterY+wR*0.72, lay.mainGearZ, axleW*1.05, 0.16, wR*1.5)
		}
	}

	// 2. Steerable twin-wheel nose landing gear + open nose bay doors + taxi spotlight.
	nwR := lay.noseWheelR
	nwCenterY := lay.wheelBottomY + nwR
	noseBayY := cy - fh*0.84
	nz := lay.noseGearZ

	// Nose oleo strut + drag brace
	mats.metal.addBeam([3]float64{0, noseBayY + 0.12, nz}, [3]float64{0, nwCenterY, nz}, 0.095, 0.08, 10)
	mats.darkmetal.addBeam([3]float64{0, noseBayY + 0.12, nz - nwR*1.6}, [3]float64{0, nwCenterY + nwR*0.65, nz}, 0.06, 0.055, 8)
	// Twin nose wheels
	nAxleW := nwR * 1.10
	mats.metal.addBeam([3]float64{-nAxleW * 0.5, nwCenterY, nz}, [3]float64{nAxleW * 0.5, nwCenterY, nz}, 0.065, 0.065, 8)
	mcrgpAddWheel(-nAxleW*0.38, nwCenterY, nz, nwR, nwR*0.44, 14, mats)
	mcrgpAddWheel(nAxleW*0.38, nwCenterY, nz, nwR, nwR*0.44, 14, mats)

	// Open nose gear bay doors
	for _, side := range []float64{-1, 1} {
		mats.trim.addBox(side*nwR*0.95, noseBayY-nwR*0.45, nz-nwR*0.4, 0.05, nwR*0.85, nwR*2.2)
	}
	// Nose taxi / landing spotlight mounted on front of nose strut
	mats.darkmetal.addBox(0, nwCenterY+nwR*1.10, nz+0.12, 0.18, 0.14, 0.14)
	mats.avionics.addBox(0, nwCenterY+nwR*1.10, nz+0.20, 0.14, 0.10, 0.04)
}

func mcrgpBuildCargoHold(opts mcrgpOptions, lay mcrgpLayout, rng *mcrgpRNG, mats *mcrgpMaterials) {
	innerHalfW := lay.fuseHalfW * 0.84
	bayLen := lay.bayFrontZ - lay.rampHingeZ
	if bayLen < 2.0 {
		return
	}

	// Metallic roller-conveyor cargo floor rails running the full length of the hold.
	bayMidZ := 0.5 * (lay.bayFrontZ + lay.rampHingeZ)
	for _, side := range []float64{-1, 1} {
		mats.metal.addBox(side*innerHalfW*0.52, lay.floorY+0.03, bayMidZ, 0.14, 0.05, bayLen*0.94)
		mats.metal.addBox(side*innerHalfW*0.86, lay.floorY+0.05, bayMidZ, 0.10, 0.08, bayLen*0.94)
	}

	// Interior structural fuselage ribs + glowing ceiling strip lights.
	numRibs := 5
	for i := 0; i < numRibs; i++ {
		t := (float64(i) + 0.5) / float64(numRibs)
		rz := lay.rampHingeZ + t*bayLen
		// Ceiling rib arch bar
		mats.interior.addBox(0, lay.ceilingY-0.06, rz, innerHalfW*1.92, 0.10, 0.12)
		for _, side := range []float64{-1, 1} {
			mats.interior.addBox(side*(innerHalfW-0.05), 0.5*(lay.floorY+lay.ceilingY), rz, 0.10, lay.ceilingY-lay.floorY, 0.12)
		}
	}

	// Glowing overhead cargo bay lighting strips (visible when ramp is open and -lit is true).
	for _, side := range []float64{-1, 1} {
		mats.avionics.addBox(side*innerHalfW*0.44, lay.ceilingY-0.09, bayMidZ, 0.12, 0.06, bayLen*0.82)
	}

	// Deterministic supply pallets / crates loaded inside the cargo bay.
	numPallets := 3
	if opts.Style == mcrgpStyleBush {
		numPallets = 2
	}
	palletW := innerHalfW * 1.18
	palletH := (lay.ceilingY - lay.floorY) * 0.44
	palletL := bayLen * 0.22
	for i := 0; i < numPallets; i++ {
		t := (float64(i) + 0.65) / (float64(numPallets) + 0.35)
		pz := lay.rampHingeZ + bayLen*0.14 + t*(bayLen*0.72)
		jitterX := (rng.float64() - 0.5) * innerHalfW * 0.18
		hScale := 0.82 + rng.float64()*0.34
		ch := palletH * hScale
		// Metallic pallet base
		mats.metal.addBox(jitterX, lay.floorY+0.09, pz, palletW, 0.10, palletL)
		// Cargo crate
		mats.cargo.addBox(jitterX, lay.floorY+0.14+ch*0.5, pz, palletW*0.92, ch, palletL*0.90)
		// Dark tie-down straps
		mats.darkmetal.addBox(jitterX, lay.floorY+0.14+ch*0.5, pz+palletL*0.26, palletW*0.95, ch*1.02, 0.06)
		mats.darkmetal.addBox(jitterX, lay.floorY+0.14+ch*0.5, pz-palletL*0.26, palletW*0.95, ch*1.02, 0.06)
	}
}

func mcrgpAddWheel(cx, cy, cz, radius, width float64, segs int, mats *mcrgpMaterials) {
	halfW := width * 0.5
	// Rubber tire cylinder along X axis
	p0 := [3]float64{cx - halfW, cy, cz}
	p1 := [3]float64{cx + halfW, cy, cz}
	mats.rubber.addBeam(p0, p1, radius, radius, segs)
	// Dark metal wheel rim hub slightly wider than tire center
	mats.darkmetal.addBeam(
		[3]float64{cx - halfW*1.04, cy, cz},
		[3]float64{cx + halfW*1.04, cy, cz},
		radius*0.52, radius*0.52, segs,
	)
}

func mcrgpFuseRing(z, cy, rx, ryTop, ryBot, exp float64, segs int) [][3]float64 {
	ring := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ry := ryTop
		if sa < 0 {
			ry = ryBot
		}
		x := rx * mcrgpSignPow(ca, exp)
		y := cy + ry*mcrgpSignPow(sa, exp)
		ring[i] = [3]float64{x, y, z}
	}
	return ring
}

func mcrgpCircleRingZ(cx, cy, cz, r float64, segs int) [][3]float64 {
	ring := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ring[i] = [3]float64{cx + r*math.Cos(ang), cy + r*math.Sin(ang), cz}
	}
	return ring
}

// mcrgpAirfoilRing returns a cambered airfoil cross-section in the YZ plane at station x.
// Leading edge is at qcZ + 0.25*chord (+Z), trailing edge is at qcZ - 0.75*chord (-Z).
func mcrgpAirfoilRing(x, y, qcZ, chord, thick float64, segs int) [][3]float64 {
	ring := make([][3]float64, segs)
	leZ := qcZ + 0.25*chord
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		// u in [0, 1] from leading edge to trailing edge
		u := 0.5 * (1.0 - math.Cos(ang))
		z := leZ - u*chord
		// NACA-inspired thickness distribution
		yt := 0.5 * thick * (1.45*math.Sqrt(math.Max(0, u)) - 0.62*u - 0.83*u*u)
		// Subtle positive camber
		camber := 0.16 * thick * math.Sin(math.Pi*u)
		if math.Sin(ang) >= 0 {
			ring[i] = [3]float64{x, y + camber + yt, z}
		} else {
			ring[i] = [3]float64{x, y + camber - yt*0.72, z}
		}
	}
	return ring
}

func mcrgpAirfoilLeadingEdge(x, y, qcZ, chord, thick float64) [][3]float64 {
	leZ := qcZ + 0.25*chord
	const segs = 8
	ring := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		u := 0.14 * 0.5 * (1.0 - math.Cos(ang))
		z := leZ + 0.015 - u*chord
		yt := 0.5 * thick * (1.45*math.Sqrt(math.Max(0, u)) - 0.62*u)
		if math.Sin(ang) >= 0 {
			ring[i] = [3]float64{x, y + yt + 0.01, z}
		} else {
			ring[i] = [3]float64{x, y - yt*0.78 - 0.01, z}
		}
	}
	return ring
}

// mcrgpVerticalFinRing returns a symmetric airfoil cross-section in the XZ plane at height y.
func mcrgpVerticalFinRing(y, qcZ, chord, thick float64, segs int) [][3]float64 {
	ring := make([][3]float64, segs)
	leZ := qcZ + 0.25*chord
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		u := 0.5 * (1.0 - math.Cos(ang))
		z := leZ - u*chord
		xt := 0.5 * thick * (1.45*math.Sqrt(math.Max(0, u)) - 0.62*u - 0.83*u*u)
		if math.Sin(ang) >= 0 {
			ring[i] = [3]float64{xt, y, z}
		} else {
			ring[i] = [3]float64{-xt, y, z}
		}
	}
	return ring
}

func mcrgpVerticalFinLeadingEdge(y, qcZ, chord, thick float64) [][3]float64 {
	leZ := qcZ + 0.25*chord
	const segs = 8
	ring := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		u := 0.14 * 0.5 * (1.0 - math.Cos(ang))
		z := leZ + 0.015 - u*chord
		xt := 0.5 * thick * (1.45*math.Sqrt(math.Max(0, u)) - 0.62*u)
		if math.Sin(ang) >= 0 {
			ring[i] = [3]float64{xt + 0.01, y, z}
		} else {
			ring[i] = [3]float64{-xt - 0.01, y, z}
		}
	}
	return ring
}

func mcrgpReverseRings(rings [][][3]float64) {
	for i, j := 0, len(rings)-1; i < j; i, j = i+1, j-1 {
		rings[i], rings[j] = rings[j], rings[i]
	}
}

func mcrgpGroundAssembly(mats *mcrgpMaterials) {
	minY := math.Inf(1)
	for _, sub := range mats.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) || math.Abs(minY) < 1e-7 {
		return
	}
	dy := float32(-minY)
	for _, sub := range mats.all() {
		for i := range sub.positions {
			sub.positions[i].Y += dy
		}
	}
}

type mcrgpSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mcrgpSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mcrgpNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mcrgpSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mcrgpSubmesh) addQuad(p0, p1, p2, p3 [3]float64) {
	n := mcrgpFaceNormal(p0, p1, p2)
	i0 := m.addVertex(p0[0], p0[1], p0[2], n[0], n[1], n[2], 0, 0)
	i1 := m.addVertex(p1[0], p1[1], p1[2], n[0], n[1], n[2], 1, 0)
	i2 := m.addVertex(p2[0], p2[1], p2[2], n[0], n[1], n[2], 1, 1)
	i3 := m.addVertex(p3[0], p3[1], p3[2], n[0], n[1], n[2], 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mcrgpSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	p000 := [3]float64{cx - hx, cy - hy, cz - hz}
	p001 := [3]float64{cx - hx, cy - hy, cz + hz}
	p010 := [3]float64{cx - hx, cy + hy, cz - hz}
	p011 := [3]float64{cx - hx, cy + hy, cz + hz}
	p100 := [3]float64{cx + hx, cy - hy, cz - hz}
	p101 := [3]float64{cx + hx, cy - hy, cz + hz}
	p110 := [3]float64{cx + hx, cy + hy, cz - hz}
	p111 := [3]float64{cx + hx, cy + hy, cz + hz}

	m.addQuad(p001, p101, p111, p011) // +Z
	m.addQuad(p100, p000, p010, p110) // -Z
	m.addQuad(p101, p100, p110, p111) // +X
	m.addQuad(p000, p001, p011, p010) // -X
	m.addQuad(p011, p111, p110, p010) // +Y
	m.addQuad(p000, p100, p101, p001) // -Y
}

func (m *mcrgpSubmesh) addOrientedBox(center, ux, uy, uz [3]float64, sx, sy, sz float64) {
	ux[0], ux[1], ux[2] = mcrgpNormalize3(ux[0], ux[1], ux[2])
	uy[0], uy[1], uy[2] = mcrgpNormalize3(uy[0], uy[1], uy[2])
	uz[0], uz[1], uz[2] = mcrgpNormalize3(uz[0], uz[1], uz[2])

	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(fx, fy, fz float64) [3]float64 {
		return [3]float64{
			center[0] + ux[0]*fx*hx + uy[0]*fy*hy + uz[0]*fz*hz,
			center[1] + ux[1]*fx*hx + uy[1]*fy*hy + uz[1]*fz*hz,
			center[2] + ux[2]*fx*hx + uy[2]*fy*hy + uz[2]*fz*hz,
		}
	}

	p000 := pt(-1, -1, -1)
	p001 := pt(-1, -1, 1)
	p010 := pt(-1, 1, -1)
	p011 := pt(-1, 1, 1)
	p100 := pt(1, -1, -1)
	p101 := pt(1, -1, 1)
	p110 := pt(1, 1, -1)
	p111 := pt(1, 1, 1)

	m.addQuad(p001, p101, p111, p011)
	m.addQuad(p100, p000, p010, p110)
	m.addQuad(p101, p100, p110, p111)
	m.addQuad(p000, p001, p011, p010)
	m.addQuad(p011, p111, p110, p010)
	m.addQuad(p000, p100, p101, p001)
}

func (m *mcrgpSubmesh) addBeam(p0, p1 [3]float64, r0, r1 float64, segs int) {
	if segs < 3 {
		segs = 6
	}
	dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if length < 1e-6 {
		return
	}
	ax, ay, az := dx/length, dy/length, dz/length

	// Pick an orthogonal frame (u, v) perpendicular to axis a.
	refX, refY, refZ := 0.0, 1.0, 0.0
	if math.Abs(ay) > 0.92 {
		refX, refY, refZ = 1.0, 0.0, 0.0
	}
	ux, uy, uz := mcrgpNormalize3(ay*refZ-az*refY, az*refX-ax*refZ, ax*refY-ay*refX)
	vx, vy, vz := mcrgpNormalize3(ay*uz-az*uy, az*ux-ax*uz, ax*uy-ay*ux)

	ring0 := make([][3]float64, segs)
	ring1 := make([][3]float64, segs)
	for i := 0; i < segs; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		rx := ca*ux + sa*vx
		ry := ca*uy + sa*vy
		rz := ca*uz + sa*vz
		ring0[i] = [3]float64{p0[0] + rx*r0, p0[1] + ry*r0, p0[2] + rz*r0}
		ring1[i] = [3]float64{p1[0] + rx*r1, p1[1] + ry*r1, p1[2] + rz*r1}
	}
	m.addLoft([][][3]float64{ring0, ring1}, true, true, true)
}

func (m *mcrgpSubmesh) addLoft(rings [][][3]float64, closedLoop, capStart, capEnd bool) {
	if len(rings) < 2 {
		return
	}
	nSegs := len(rings[0])
	if nSegs < 3 {
		return
	}

	for r := 0; r < len(rings)-1; r++ {
		rA := rings[r]
		rB := rings[r+1]
		if len(rA) != nSegs || len(rB) != nSegs {
			continue
		}
		limit := nSegs - 1
		if closedLoop {
			limit = nSegs
		}
		for i := 0; i < limit; i++ {
			next := (i + 1) % nSegs
			m.addQuad(rA[i], rA[next], rB[next], rB[i])
		}
	}

	if capStart && closedLoop {
		m.addRingCap(rings[0], true)
	}
	if capEnd && closedLoop {
		m.addRingCap(rings[len(rings)-1], false)
	}
}

func (m *mcrgpSubmesh) addRingCap(ring [][3]float64, reverse bool) {
	n := len(ring)
	if n < 3 {
		return
	}
	var cx, cy, cz float64
	for _, p := range ring {
		cx += p[0]
		cy += p[1]
		cz += p[2]
	}
	inv := 1.0 / float64(n)
	center := [3]float64{cx * inv, cy * inv, cz * inv}

	var norm [3]float64
	if reverse {
		norm = mcrgpFaceNormal(center, ring[1], ring[0])
	} else {
		norm = mcrgpFaceNormal(center, ring[0], ring[1])
	}
	cIdx := m.addVertex(center[0], center[1], center[2], norm[0], norm[1], norm[2], 0.5, 0.5)
	idx := make([]uint32, n)
	for i, p := range ring {
		ang := 2.0 * math.Pi * float64(i) / float64(n)
		idx[i] = m.addVertex(p[0], p[1], p[2], norm[0], norm[1], norm[2], 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
	}
	for i := 0; i < n; i++ {
		next := (i + 1) % n
		if reverse {
			m.addTri(cIdx, idx[next], idx[i])
		} else {
			m.addTri(cIdx, idx[i], idx[next])
		}
	}
}

func mcrgpFaceNormal(p0, p1, p2 [3]float64) [3]float64 {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	nx, ny, nz := mcrgpNormalize3(uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx)
	return [3]float64{nx, ny, nz}
}

func mcrgpSignPow(v, exp float64) float64 {
	if v < 0 {
		return -math.Pow(-v, exp)
	}
	return math.Pow(v, exp)
}

func mcrgpClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

type mcrgpRNG struct {
	state uint64
}

func mcrgpNewRNG(seed int64) *mcrgpRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mcrgpRNG{state: s}
}

func (r *mcrgpRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcrgpRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mcrgpNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mcrgpIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mcrgpCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mcrgpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcargoplane-*.tmp")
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
