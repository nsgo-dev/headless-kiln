package meshpl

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
	mplcDefaultStyle    = "canister"
	mplcDefaultPlasma   = "cyan"
	mplcDefaultCharge   = 0.85
	mplcDefaultRibs     = 4
	mplcDefaultSegments = 24
	mplcDefaultSeed     = int64(1)

	mplcMinRibs     = 2
	mplcMaxRibs     = 12
	mplcMinSegments = 8
	mplcMaxSegments = 64
)

var MeshplasmacellCommand = &clikit.Command{
	Name:    "meshplasmacell",
	Summary: "Generate procedural sci-fi plasma energy cell, fusion battery pack, and industrial plasma fuel drum GLBs (canister, battery, drum)",
	Define:  mplcDefine,
}

type mplcOptions struct {
	Style    string
	Plasma   string
	Width    float64
	Depth    float64
	Height   float64
	Charge   float64
	Ribs     int
	Segments int
	Seed     int64
}

type mplcReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Plasma      string     `json:"plasma"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Charge      float64    `json:"charge"`
	Ribs        int        `json:"ribs"`
	Segments    int        `json:"segments"`
	Seed        int64      `json:"seed"`
	HasEmissive bool       `json:"hasEmissive"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mplcResult struct {
	clikit.Result
	mplcReport
}

func mplcDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		plasma   string
		width    float64
		depth    float64
		height   float64
		charge   float64
		ribs     int
		segments int
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mplcDefaultStyle, "cell `style`: canister, battery, or drum")
	fs.StringVar(&plasma, "plasma", mplcDefaultPlasma, "emissive plasma core `color`: cyan, green, magenta, amber, or blue")
	fs.Float64Var(&width, "width", 0, "overall `width` in meters (0 uses style default; > 0 overrides)")
	fs.Float64Var(&depth, "depth", 0, "overall `depth` in meters (0 uses style default; > 0 overrides)")
	fs.Float64Var(&height, "height", 0, "overall `height` in meters (0 uses style default; > 0 overrides)")
	fs.Float64Var(&charge, "charge", mplcDefaultCharge, "energy `charge` level in [0, 1] for plasma fill and indicator bars")
	fs.IntVar(&ribs, "ribs", mplcDefaultRibs, "protective armor rib, cooling fin, or strut `count` (2..12)")
	fs.IntVar(&segments, "segments", mplcDefaultSegments, "radial subdivision `segments` (8..64)")
	fs.Int64Var(&seed, "seed", mplcDefaultSeed, "deterministic PRNG `seed` for plasma filament, valve, and bolt variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh plasmacell takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh plasmacell needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mplcValidStyle(style) {
			return clikit.Usagef("-style must be canister, battery, or drum, got %q", style)
		}

		plasma = strings.ToLower(strings.TrimSpace(plasma))
		if !mplcValidPlasma(plasma) {
			return clikit.Usagef("-plasma must be cyan, green, magenta, amber, or blue, got %q", plasma)
		}

		if !mplcIsFinite(width) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if !mplcIsFinite(depth) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if !mplcIsFinite(height) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if !mplcIsFinite(charge) || charge < 0 || charge > 1 {
			return clikit.Usagef("-charge must be in [0, 1], got %v", charge)
		}
		if ribs < mplcMinRibs || ribs > mplcMaxRibs {
			return clikit.Usagef("-ribs must be in [%d, %d], got %d", mplcMinRibs, mplcMaxRibs, ribs)
		}
		if segments < mplcMinSegments || segments > mplcMaxSegments {
			return clikit.Usagef("-segments must be in [%d, %d], got %d", mplcMinSegments, mplcMaxSegments, segments)
		}

		opts := mplcOptions{
			Style:    style,
			Plasma:   plasma,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Charge:   charge,
			Ribs:     ribs,
			Segments: segments,
			Seed:     seed,
		}

		rep, err := mplcWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mplcResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshplasmacell"},
			mplcReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, plasma=%s, size=%.2fx%.2fx%.2f, charge=%.2f, ribs=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Plasma, rep.Width, rep.Depth, rep.Height, rep.Charge, rep.Ribs, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mplcValidStyle(s string) bool {
	switch s {
	case "canister", "battery", "drum":
		return true
	default:
		return false
	}
}

func mplcValidPlasma(p string) bool {
	switch p {
	case "cyan", "green", "magenta", "amber", "blue":
		return true
	default:
		return false
	}
}

func mplcStyleDefaultSize(style string) (w, d, h float64) {
	switch style {
	case "battery":
		return 0.48, 0.28, 0.36
	case "drum":
		return 0.68, 0.68, 1.05
	default: // canister
		return 0.24, 0.24, 0.56
	}
}

// ============================================================================
// Material Slots & PBR Definitions
// ============================================================================

type mplcMatSlot int

const (
	mplcMatTitanium mplcMatSlot = iota
	mplcMatDarkAlloy
	mplcMatHazard
	mplcMatRubber
	mplcMatCopper
	mplcMatGlass
	mplcMatPlasma
	mplcMatGaugeFace
	mplcMatCount
)

func mplcPlasmaLinearRGB(plasma string) [3]float64 {
	switch plasma {
	case "green":
		return mplcRGB(0x28, 0xf5, 0x6c)
	case "magenta":
		return mplcRGB(0xf2, 0x2c, 0xc8)
	case "amber":
		return mplcRGB(0xff, 0x9c, 0x1e)
	case "blue":
		return mplcRGB(0x2a, 0x7c, 0xff)
	default: // cyan
		return mplcRGB(0x18, 0xe8, 0xff)
	}
}

func mplcHazardLinearRGB(style string) [3]float64 {
	switch style {
	case "drum":
		return mplcRGB(0xe8, 0x6c, 0x14) // industrial hazard orange
	default:
		return mplcRGB(0xf0, 0xb4, 0x18) // safety hazard yellow
	}
}

func mplcBuildMaterials(style, plasma string) [mplcMatCount]scenemodel.Material {
	titanium := mplcRGB(0xa6, 0xb0, 0xba)
	darkAlloy := mplcRGB(0x2d, 0x33, 0x3c)
	hazard := mplcHazardLinearRGB(style)
	rubber := mplcRGB(0x1a, 0x1c, 0x20)
	copper := mplcRGB(0xd4, 0x78, 0x42)
	glassTint := mplcRGB(0xc8, 0xe4, 0xf2)
	core := mplcPlasmaLinearRGB(plasma)
	gaugeFace := mplcRGB(0xec, 0xe9, 0xdc)

	mkOpaque := func(name string, c [3]float64, metal, rough float32) scenemodel.Material {
		return scenemodel.Material{
			Name:      name,
			BaseColor: math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1},
			Metallic:  metal,
			Roughness: rough,
		}
	}

	const emissiveBoost = float32(2.8)
	plasmaMat := scenemodel.Material{
		Name:      "plasmacell_plasma_" + plasma,
		BaseColor: math3d.Vec4{X: float32(core[0]), Y: float32(core[1]), Z: float32(core[2]), W: 1},
		Metallic:  0.0,
		Roughness: 0.18,
		Emissive: math3d.Vec3{
			X: float32(core[0]) * emissiveBoost,
			Y: float32(core[1]) * emissiveBoost,
			Z: float32(core[2]) * emissiveBoost,
		},
	}

	glassMat := scenemodel.Material{
		Name:         "plasmacell_glass",
		BaseColor:    math3d.Vec4{X: float32(glassTint[0]), Y: float32(glassTint[1]), Z: float32(glassTint[2]), W: 0.32},
		Metallic:     0.04,
		Roughness:    0.08,
		Transmission: 0.72,
		IOR:          1.52,
		AlphaMode:    render3d.AlphaBlend,
		DoubleSided:  true,
	}

	return [mplcMatCount]scenemodel.Material{
		mplcMatTitanium:  mkOpaque("plasmacell_titanium", titanium, 0.86, 0.30),
		mplcMatDarkAlloy: mkOpaque("plasmacell_dark_alloy", darkAlloy, 0.76, 0.44),
		mplcMatHazard:    mkOpaque("plasmacell_hazard", hazard, 0.12, 0.42),
		mplcMatRubber:    mkOpaque("plasmacell_rubber", rubber, 0.02, 0.86),
		mplcMatCopper:    mkOpaque("plasmacell_copper", copper, 0.94, 0.24),
		mplcMatGlass:     glassMat,
		mplcMatPlasma:    plasmaMat,
		mplcMatGaugeFace: mkOpaque("plasmacell_gauge_face", gaugeFace, 0.04, 0.56),
	}
}

// ============================================================================
// Builder Entrypoint & GLB Export
// ============================================================================

func mplcBuild(opts mplcOptions) (*scenemodel.Built, mplcReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mplcDefaultStyle
	}
	if !mplcValidStyle(style) {
		return nil, mplcReport{}, fmt.Errorf("gen mesh plasmacell: invalid style %q", style)
	}
	plasma := strings.ToLower(strings.TrimSpace(opts.Plasma))
	if plasma == "" {
		plasma = mplcDefaultPlasma
	}
	if !mplcValidPlasma(plasma) {
		return nil, mplcReport{}, fmt.Errorf("gen mesh plasmacell: invalid plasma color %q", plasma)
	}
	if !mplcIsFinite(opts.Width) || opts.Width < 0 {
		return nil, mplcReport{}, fmt.Errorf("gen mesh plasmacell: width must be finite and >= 0, got %v", opts.Width)
	}
	if !mplcIsFinite(opts.Depth) || opts.Depth < 0 {
		return nil, mplcReport{}, fmt.Errorf("gen mesh plasmacell: depth must be finite and >= 0, got %v", opts.Depth)
	}
	if !mplcIsFinite(opts.Height) || opts.Height < 0 {
		return nil, mplcReport{}, fmt.Errorf("gen mesh plasmacell: height must be finite and >= 0, got %v", opts.Height)
	}
	if !mplcIsFinite(opts.Charge) || opts.Charge < 0 || opts.Charge > 1 {
		return nil, mplcReport{}, fmt.Errorf("gen mesh plasmacell: charge must be in [0, 1], got %v", opts.Charge)
	}
	ribs := opts.Ribs
	if ribs == 0 {
		ribs = mplcDefaultRibs
	}
	if ribs < mplcMinRibs || ribs > mplcMaxRibs {
		return nil, mplcReport{}, fmt.Errorf("gen mesh plasmacell: ribs must be in [%d, %d], got %d", mplcMinRibs, mplcMaxRibs, ribs)
	}
	segs := opts.Segments
	if segs == 0 {
		segs = mplcDefaultSegments
	}
	if segs < mplcMinSegments || segs > mplcMaxSegments {
		return nil, mplcReport{}, fmt.Errorf("gen mesh plasmacell: segments must be in [%d, %d], got %d", mplcMinSegments, mplcMaxSegments, segs)
	}

	defW, defD, defH := mplcStyleDefaultSize(style)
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

	b := mplcNewBuilder(opts.Seed)
	switch style {
	case "canister":
		mplcBuildCanister(b, defW, defD, defH, opts.Charge, ribs, segs)
	case "battery":
		mplcBuildBattery(b, defW, defD, defH, opts.Charge, ribs, segs)
	case "drum":
		mplcBuildDrum(b, defW, defD, defH, opts.Charge, ribs, segs)
	}

	// Ground cleanly on y = 0 and scale to requested target dimensions.
	b.groundAndFit(w/defW, h/defH, d/defD)

	mats := mplcBuildMaterials(style, plasma)
	parts := make([]scenemodel.Part, 0, mplcMatCount)
	matNames := make([]string, 0, mplcMatCount)
	hasEmissive := false
	for slot := mplcMatSlot(0); slot < mplcMatCount; slot++ {
		sm := b.slots[slot]
		if len(sm.pos) == 0 || len(sm.idx) == 0 {
			continue
		}
		mat := mats[slot]
		if mat.Emissive.X > 0 || mat.Emissive.Y > 0 || mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		idx := len(parts)
		parts = append(parts, scenemodel.Part{
			Mesh:       sm.toMesh(),
			MeshID:     uint32(idx),
			MaterialID: uint32(idx),
			Material:   mat,
		})
		matNames = append(matNames, mat.Name)
	}
	if len(parts) == 0 {
		return nil, mplcReport{}, fmt.Errorf("gen mesh plasmacell: style %q produced no geometry", style)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("plasmacell")
	if err := root.AddChild(node); err != nil {
		return nil, mplcReport{}, fmt.Errorf("gen mesh plasmacell: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"plasmacell": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "plasmacell",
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

	rep := mplcReport{
		Style:       style,
		Plasma:      plasma,
		Width:       w,
		Depth:       d,
		Height:      h,
		Charge:      opts.Charge,
		Ribs:        ribs,
		Segments:    segs,
		Seed:        opts.Seed,
		HasEmissive: hasEmissive,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mplcCleanVec3(bMin),
		BoundsMax:   mplcCleanVec3(bMax),
	}
	return built, rep, nil
}

func mplcWriteGLB(outPath string, opts mplcOptions) (mplcReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mplcReport{}, errors.New("gen mesh plasmacell: output path is required")
	}
	built, rep, err := mplcBuild(opts)
	if err != nil {
		return mplcReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mplcReport{}, fmt.Errorf("gen mesh plasmacell: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mplcReport{}, fmt.Errorf("gen mesh plasmacell: mkdir: %w", err)
	}
	if err := mplcWriteFileAtomic(outPath, glbBytes); err != nil {
		return mplcReport{}, fmt.Errorf("gen mesh plasmacell: write glb: %w", err)
	}
	rep.Output = outPath
	return rep, nil
}

// ============================================================================
// Style 1: Canister (Cylindrical FPS Plasma Weapon / Reactor Pickup Cell)
// ============================================================================

func mplcBuildCanister(b *mplcBuilder, w, d, h, charge float64, ribs, segs int) {
	r := math.Min(w, d) * 0.5
	ti := b.slot(mplcMatTitanium)
	da := b.slot(mplcMatDarkAlloy)
	hz := b.slot(mplcMatHazard)
	rb := b.slot(mplcMatRubber)
	cu := b.slot(mplcMatCopper)
	gl := b.slot(mplcMatGlass)
	pl := b.slot(mplcMatPlasma)

	// Deterministic micro-variations from seed.
	helixPhase := b.rng.float64() * 2.0 * math.Pi
	boltTwist := b.rng.float64() * (math.Pi / 3.0)

	// Height layout:
	// [0.00..0.18*h] bottom shock bumper + lower titanium endcap
	// [0.18..0.78*h] central glowing plasma containment tube + armor ribs
	// [0.78..0.92*h] upper titanium endcap + top bumper
	// [0.92..1.00*h] top copper power terminal + carrying bail
	yBotCapTop := 0.18 * h
	yTopCapBot := 0.78 * h
	yTopCapTop := 0.91 * h

	// 1. Bottom rubber shock bumper ring and 4 radial skid pads.
	bumpMinor := r * 0.11
	mplcAddTorus(rb, mplcVec3{0, bumpMinor, 0}, mplcVec3{0, 1, 0}, r*0.88, bumpMinor, segs, 10)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		cx := math.Cos(ang) * r * 0.62
		cz := math.Sin(ang) * r * 0.62
		mplcAddYawBox(rb, mplcVec3{cx, bumpMinor * 0.65, cz}, mplcVec3{r * 0.34, bumpMinor * 1.3, r * 0.18}, -ang)
	}

	// 2. Lower titanium ribbed protective endcap (stepped lathe profile).
	mplcAddLathe(ti, [][2]float64{
		{0, bumpMinor * 0.5},
		{r * 0.84, bumpMinor * 0.5},
		{r * 0.94, 0.055 * h},
		{r * 0.94, 0.095 * h},
		{r * 0.86, 0.105 * h},
		{r * 0.86, 0.125 * h},
		{r * 0.93, 0.135 * h},
		{r * 0.93, 0.162 * h},
		{r * 0.82, yBotCapTop},
		{0, yBotCapTop},
	}, segs)

	// Lower dark-alloy recessed groove ring + hazard safety collar.
	mplcAddCylinder(da, mplcVec3{0, 0.105 * h, 0}, mplcVec3{0, 0.125 * h, 0}, r*0.89, r*0.89, segs, false)
	mplcAddCylinder(hz, mplcVec3{0, 0.142 * h, 0}, mplcVec3{0, 0.160 * h, 0}, r*0.945, r*0.945, segs, false)

	// Lower copper magnetic-lock contact ring & 3 contact pins.
	mplcAddTorus(cu, mplcVec3{0, 0.045 * h, 0}, mplcVec3{0, 1, 0}, r*0.64, r*0.045, segs, 8)
	for i := 0; i < 3; i++ {
		ang := float64(i) * 2.0 * math.Pi / 3.0
		px := math.Cos(ang) * r * 0.42
		pz := math.Sin(ang) * r * 0.42
		mplcAddCylinder(cu, mplcVec3{px, 0.012 * h, pz}, mplcVec3{px, 0.045 * h, pz}, r*0.08, r*0.08, 10, true)
	}

	// 3. Upper titanium ribbed protective endcap.
	mplcAddLathe(ti, [][2]float64{
		{0, yTopCapBot},
		{r * 0.82, yTopCapBot},
		{r * 0.93, yTopCapBot + 0.018*h},
		{r * 0.93, yTopCapBot + 0.048*h},
		{r * 0.86, yTopCapBot + 0.056*h},
		{r * 0.86, yTopCapBot + 0.074*h},
		{r * 0.92, yTopCapBot + 0.084*h},
		{r * 0.84, yTopCapTop},
		{0, yTopCapTop},
	}, segs)

	// Upper hazard band, dark-alloy groove, and protective rubber bumper ring.
	mplcAddCylinder(hz, mplcVec3{0, yTopCapBot + 0.020*h, 0}, mplcVec3{0, yTopCapBot + 0.040*h, 0}, r*0.945, r*0.945, segs, false)
	mplcAddCylinder(da, mplcVec3{0, yTopCapBot + 0.056*h, 0}, mplcVec3{0, yTopCapBot + 0.074*h, 0}, r*0.89, r*0.89, segs, false)
	mplcAddTorus(rb, mplcVec3{0, yTopCapTop - bumpMinor*0.35, 0}, mplcVec3{0, 1, 0}, r*0.86, bumpMinor*0.85, segs, 10)

	// 4. Central plasma emitter electrodes & copper induction coils.
	chamberH := yTopCapBot - yBotCapTop
	emitterH := chamberH * 0.09
	mplcAddCylinder(da, mplcVec3{0, yBotCapTop, 0}, mplcVec3{0, yBotCapTop + emitterH, 0}, r*0.58, r*0.44, segs, true)
	mplcAddCylinder(da, mplcVec3{0, yTopCapBot - emitterH, 0}, mplcVec3{0, yTopCapBot, 0}, r*0.44, r*0.58, segs, true)
	mplcAddTorus(cu, mplcVec3{0, yBotCapTop + emitterH*0.55, 0}, mplcVec3{0, 1, 0}, r*0.54, r*0.045, segs, 8)
	mplcAddTorus(cu, mplcVec3{0, yTopCapBot - emitterH*0.55, 0}, mplcVec3{0, 1, 0}, r*0.54, r*0.045, segs, 8)

	// 5. Glowing plasma core column + helical containment filament.
	coreBot := yBotCapTop + emitterH*0.8
	coreTopMax := yTopCapBot - emitterH*0.8
	coreSpan := coreTopMax - coreBot
	fillFrac := 0.14 + 0.86*charge
	coreTop := coreBot + coreSpan*fillFrac
	coreR := r * 0.42
	mplcAddCylinder(pl, mplcVec3{0, coreBot, 0}, mplcVec3{0, coreTop, 0}, coreR, coreR, segs, true)

	// Glowing internal plasma rings along filled height.
	ringCount := 3
	for i := 0; i < ringCount; i++ {
		t := (float64(i) + 0.5) / float64(ringCount)
		ry := coreBot + (coreTop-coreBot)*t
		mplcAddTorus(pl, mplcVec3{0, ry, 0}, mplcVec3{0, 1, 0}, coreR*1.12, r*0.032, segs, 8)
	}

	// Helical plasma energy arc wrapping the core (deterministic phase from seed).
	helixSteps := 28
	helixPts := make([]mplcVec3, helixSteps+1)
	helixR := coreR * 1.18
	for i := 0; i <= helixSteps; i++ {
		t := float64(i) / float64(helixSteps)
		ang := helixPhase + t*4.0*math.Pi
		helixPts[i] = mplcVec3{
			x: math.Cos(ang) * helixR,
			y: coreBot + t*(coreTop-coreBot),
			z: math.Sin(ang) * helixR,
		}
	}
	mplcAddTubePath(pl, helixPts, r*0.028, 6)

	// 6. Clear containment glass tube enclosing the plasma chamber.
	glassR := r * 0.68
	mplcAddCylinder(gl, mplcVec3{0, yBotCapTop, 0}, mplcVec3{0, yTopCapBot, 0}, glassR, glassR, segs, false)

	// 7. Longitudinal protective armor ribs framing the glass tube.
	ribMidY := 0.5 * (yBotCapTop + yTopCapBot)
	ribH := chamberH + 0.04*h
	for i := 0; i < ribs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(ribs)
		dirX, dirZ := math.Cos(ang), math.Sin(ang)

		// Main titanium spine bar.
		spineR := r * 0.86
		mplcAddYawBox(ti, mplcVec3{dirX * spineR, ribMidY, dirZ * spineR}, mplcVec3{r * 0.16, ribH, r * 0.14}, -ang)

		// Recessed dark-alloy top/bottom mounting brackets & hex bolts.
		for _, bracketY := range []float64{yBotCapTop + 0.025*h, yTopCapBot - 0.025*h} {
			brR := r * 0.90
			mplcAddYawBox(da, mplcVec3{dirX * brR, bracketY, dirZ * brR}, mplcVec3{r * 0.18, 0.042 * h, r * 0.22}, -ang)
			boltP0 := mplcVec3{dirX * (brR + r*0.07), bracketY, dirZ * (brR + r*0.07)}
			boltP1 := mplcVec3{dirX * (brR + r*0.12), bracketY, dirZ * (brR + r*0.12)}
			mplcAddHexBolt(ti, boltP0, boltP1, r*0.042, boltTwist)
		}

		// Mid-rib hazard notch on non-indicator ribs; charge-level indicator bars on rib 0.
		if i == 0 {
			mplcAddChargeBars(da, pl, mplcVec3{dirX * (r * 0.95), ribMidY, dirZ * (r * 0.95)}, -ang, r*0.18, chamberH*0.48, r*0.06, charge, 5)
		} else {
			mplcAddYawBox(hz, mplcVec3{dirX * (r * 0.93), ribMidY, dirZ * (r * 0.93)}, mplcVec3{r * 0.08, chamberH * 0.14, r * 0.10}, -ang)
		}
	}

	// 8. Top copper terminal post & dark-alloy collar.
	mplcAddCylinder(da, mplcVec3{0, yTopCapTop, 0}, mplcVec3{0, yTopCapTop + 0.025*h, 0}, r*0.44, r*0.38, segs, true)
	mplcAddCylinder(cu, mplcVec3{0, yTopCapTop + 0.025*h, 0}, mplcVec3{0, yTopCapTop + 0.055*h, 0}, r*0.24, r*0.20, segs, true)
	mplcAddTorus(cu, mplcVec3{0, yTopCapTop + 0.042*h, 0}, mplcVec3{0, 1, 0}, r*0.26, r*0.028, segs, 8)

	// 9. Top carrying bail handle (two titanium pivot lugs + arched dark-alloy bail + rubber grip sleeve).
	lugX := r * 0.64
	lugY := yTopCapTop + 0.018*h
	for _, sx := range []float64{-1, 1} {
		mplcAddYawBox(ti, mplcVec3{sx * lugX, lugY, 0}, mplcVec3{r * 0.16, 0.045 * h, r * 0.18}, 0)
	}
	bailTopY := h - r*0.055
	bailPts := make([]mplcVec3, 13)
	for i := 0; i <= 12; i++ {
		t := float64(i) / 12.0
		ang := math.Pi * (1.0 - t)
		bx := math.Cos(ang) * lugX
		by := lugY + math.Sin(ang)*(bailTopY-lugY)
		bailPts[i] = mplcVec3{bx, by, 0}
	}
	mplcAddTubePath(da, bailPts, r*0.048, 8)
	// Ribbed rubber grip sleeve at crown of carrying bail.
	mplcAddCylinder(rb, mplcVec3{-lugX * 0.42, bailTopY, 0}, mplcVec3{lugX * 0.42, bailTopY, 0}, r*0.072, r*0.072, 12, true)
}

func mplcAddChargeBars(bezelMesh, glowMesh *mplcSubmesh, center mplcVec3, yaw, barW, totalH, depth, charge float64, count int) {
	mplcAddYawBox(bezelMesh, center, mplcVec3{depth, totalH * 1.12, barW * 1.35}, yaw)
	litCount := int(math.Round(charge * float64(count)))
	if charge > 0 && litCount == 0 {
		litCount = 1
	}
	step := totalH / float64(count)
	barH := step * 0.62
	cosY, sinY := math.Cos(yaw), math.Sin(yaw)
	outX, outZ := cosY*(depth*0.42), -sinY*(depth*0.42)
	for i := 0; i < count; i++ {
		y := center.y - totalH*0.5 + (float64(i)+0.5)*step
		target := bezelMesh
		if i < litCount {
			target = glowMesh
		}
		mplcAddYawBox(target, mplcVec3{center.x + outX, y, center.z + outZ}, mplcVec3{depth * 0.48, barH, barW}, yaw)
	}
}

// ============================================================================
// Style 2: Battery (Heavy Mech / Power-Armor Fusion Battery Pack)
// ============================================================================

func mplcBuildBattery(b *mplcBuilder, w, d, h, charge float64, ribs, segs int) {
	ti := b.slot(mplcMatTitanium)
	da := b.slot(mplcMatDarkAlloy)
	hz := b.slot(mplcMatHazard)
	rb := b.slot(mplcMatRubber)
	cu := b.slot(mplcMatCopper)
	gl := b.slot(mplcMatGlass)
	pl := b.slot(mplcMatPlasma)

	boltTwist := b.rng.float64() * (math.Pi / 3.0)

	// Height layout:
	// [0.00..0.06*h] rubber skid rails & corner shock pads
	// [0.06..0.82*h] chamfered titanium main casing + side cooling fins + front/back viewports
	// [0.82..1.00*h] twin shoulder handles, copper contact terminals, top core window
	skidH := 0.06 * h
	bodyBot := skidH
	bodyTop := 0.82 * h
	bodyH := bodyTop - bodyBot
	bodyMidY := 0.5 * (bodyBot + bodyTop)

	// 1. Bottom rubber skid rails and corner shock bumpers.
	for _, sz := range []float64{-1, 1} {
		mplcAddYawBox(rb, mplcVec3{0, skidH * 0.5, sz * d * 0.38}, mplcVec3{w * 0.94, skidH, d * 0.16}, 0)
	}
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mplcAddYawBox(rb, mplcVec3{sx * w * 0.45, bodyBot + bodyH*0.12, sz * d * 0.44}, mplcVec3{w * 0.11, bodyH * 0.24, d * 0.14}, 0)
			mplcAddYawBox(rb, mplcVec3{sx * w * 0.45, bodyTop - bodyH*0.10, sz * d * 0.44}, mplcVec3{w * 0.11, bodyH * 0.20, d * 0.14}, 0)
		}
	}

	// 2. Chamfered rectangular armored titanium casing.
	mplcAddChamferedBox(ti, mplcVec3{0, bodyMidY, 0}, w*0.92, bodyH, d*0.88, math.Min(w, d)*0.09)

	// Upper & lower hazard safety bands along front and back faces.
	for _, sz := range []float64{-1, 1} {
		mplcAddYawBox(hz, mplcVec3{0, bodyBot + bodyH*0.14, sz * d * 0.445}, mplcVec3{w * 0.72, bodyH * 0.08, d * 0.03}, 0)
		mplcAddYawBox(hz, mplcVec3{0, bodyTop - bodyH*0.12, sz * d * 0.445}, mplcVec3{w * 0.72, bodyH * 0.08, d * 0.03}, 0)
	}

	// 3. Recessed front & back dark-alloy service plates with glowing fusion viewport & status strips.
	for _, sz := range []float64{-1, 1} {
		faceZ := sz * d * 0.445
		mplcAddYawBox(da, mplcVec3{0, bodyMidY, faceZ}, mplcVec3{w * 0.66, bodyH * 0.52, d * 0.04}, 0)

		// Corner bolts on service plate.
		for _, bx := range []float64{-w * 0.29, w * 0.29} {
			for _, by := range []float64{bodyMidY - bodyH*0.21, bodyMidY + bodyH*0.21} {
				p0 := mplcVec3{bx, by, faceZ + sz*d*0.015}
				p1 := mplcVec3{bx, by, faceZ + sz*d*0.035}
				mplcAddHexBolt(ti, p0, p1, w*0.018, boltTwist)
			}
		}

		// Central horizontal plasma core bar (scaled by charge) behind clear containment glass.
		barMaxW := w * 0.38
		barW := barMaxW * (0.12 + 0.88*charge)
		barOffsetX := -0.5 * (barMaxW - barW)
		mplcAddYawBox(pl, mplcVec3{barOffsetX, bodyMidY, faceZ + sz*d*0.018}, mplcVec3{barW, bodyH * 0.16, d * 0.02}, 0)
		mplcAddYawBox(gl, mplcVec3{0, bodyMidY, faceZ + sz*d*0.034}, mplcVec3{barMaxW * 1.06, bodyH * 0.22, d * 0.012}, 0)

		// Flanking segmented vertical status strips on left and right of viewport.
		litSegs := int(math.Round(charge * 4.0))
		if charge > 0 && litSegs == 0 {
			litSegs = 1
		}
		for _, sx := range []float64{-1, 1} {
			stripX := sx * w * 0.255
			for k := 0; k < 4; k++ {
				sy := bodyMidY - bodyH*0.15 + float64(k)*(bodyH*0.10)
				matSlot := da
				if k < litSegs {
					matSlot = pl
				}
				mplcAddYawBox(matSlot, mplcVec3{stripX, sy, faceZ + sz*d*0.028}, mplcVec3{w * 0.035, bodyH * 0.065, d * 0.018}, 0)
			}
		}
	}

	// 4. Side cooling fins (opts.Ribs fins per side in recessed dark-alloy channels).
	finSpanY := bodyH * 0.62
	finStep := finSpanY / float64(ribs)
	finThick := math.Min(finStep*0.42, bodyH*0.055)
	for _, sx := range []float64{-1, 1} {
		sideX := sx * w * 0.455
		mplcAddYawBox(da, mplcVec3{sideX, bodyMidY, 0}, mplcVec3{w * 0.04, finSpanY * 1.08, d * 0.66}, 0)
		for i := 0; i < ribs; i++ {
			fy := bodyMidY - finSpanY*0.5 + (float64(i)+0.5)*finStep
			mplcAddYawBox(ti, mplcVec3{sideX + sx*w*0.025, fy, 0}, mplcVec3{w * 0.06, finThick, d * 0.60}, 0)
		}
	}

	// 5. Top deck: twin recessed grip handles, copper high-current terminals, and top plasma core cap.
	deckY := bodyTop
	mplcAddYawBox(da, mplcVec3{0, deckY + 0.02*h, 0}, mplcVec3{w * 0.78, 0.04 * h, d * 0.70}, 0)

	// Twin shoulder grip handles on left and right.
	handleTopY := h - 0.03*h
	for _, sx := range []float64{-1, 1} {
		hx := sx * w * 0.36
		for _, sz := range []float64{-1, 1} {
			mplcAddYawBox(ti, mplcVec3{hx, 0.5 * (deckY + handleTopY), sz * d * 0.24}, mplcVec3{w * 0.055, handleTopY - deckY, d * 0.07}, 0)
		}
		mplcAddCylinder(da, mplcVec3{hx, handleTopY, -d * 0.26}, mplcVec3{hx, handleTopY, d * 0.26}, w*0.028, w*0.028, 12, true)
		mplcAddCylinder(rb, mplcVec3{hx, handleTopY, -d * 0.16}, mplcVec3{hx, handleTopY, d * 0.16}, w*0.040, w*0.040, 12, true)
	}

	// Copper contact terminals (twin insulated shrouds + heavy copper posts & busbar blades).
	for _, sx := range []float64{-1, 1} {
		tx := sx * w * 0.17
		tz := d * 0.18
		mplcAddYawBox(da, mplcVec3{tx, deckY + 0.065*h, tz}, mplcVec3{w * 0.12, 0.09 * h, d * 0.18}, 0)
		mplcAddCylinder(cu, mplcVec3{tx, deckY + 0.08*h, tz}, mplcVec3{tx, deckY + 0.16*h, tz}, w*0.032, w*0.030, 12, true)
		mplcAddYawBox(cu, mplcVec3{tx, deckY + 0.125*h, tz - d*0.03}, mplcVec3{w * 0.022, 0.06 * h, d * 0.10}, 0)
		mplcAddHexBolt(cu, mplcVec3{tx, deckY + 0.145*h, tz}, mplcVec3{tx, deckY + 0.175*h, tz}, w*0.042, boltTwist)
	}

	// Top mini fusion-core window with copper ring, glowing plasma core, and glass cap.
	winZ := -d * 0.14
	winR := math.Min(w, d) * 0.18
	mplcAddTorus(cu, mplcVec3{0, deckY + 0.045*h, winZ}, mplcVec3{0, 1, 0}, winR, winR*0.18, segs, 8)
	mplcAddCylinder(pl, mplcVec3{0, deckY + 0.03*h, winZ}, mplcVec3{0, deckY + 0.055*h, winZ}, winR*0.76, winR*0.76, segs, true)
	mplcAddCylinder(gl, mplcVec3{0, deckY + 0.056*h, winZ}, mplcVec3{0, deckY + 0.072*h, winZ}, winR*0.86, winR*0.86, segs, true)
}

// ============================================================================
// Style 3: Drum (Industrial Hazard Plasma Fuel Drum / Vat on Skid Collar)
// ============================================================================

func mplcBuildDrum(b *mplcBuilder, w, d, h, charge float64, ribs, segs int) {
	r := math.Min(w, d) * 0.5
	ti := b.slot(mplcMatTitanium)
	da := b.slot(mplcMatDarkAlloy)
	hz := b.slot(mplcMatHazard)
	rb := b.slot(mplcMatRubber)
	cu := b.slot(mplcMatCopper)
	gl := b.slot(mplcMatGlass)
	pl := b.slot(mplcMatPlasma)
	gf := b.slot(mplcMatGaugeFace)

	valveTwistA := b.rng.float64() * math.Pi * 0.5
	valveTwistB := b.rng.float64() * math.Pi * 0.5
	gaugeJitter := (b.rng.float64() - 0.5) * 0.18
	boltTwist := b.rng.float64() * (math.Pi / 3.0)

	// Height layout:
	// [0.00..0.11*h] forklift skid collar base + rubber pads
	// [0.11..0.78*h] ribbed cylindrical titanium drum body + sight-glass window
	// [0.78..0.90*h] bolted flange + pressurized titanium dome lid
	// [0.90..1.00*h] pressure gauge, twin valve stems with spoked handwheels, guard collar
	skidTop := 0.11 * h
	drumBot := skidTop
	drumTop := 0.78 * h
	drumH := drumTop - drumBot
	drumR := r * 0.84

	// 1. Industrial forklift skid collar base with rubber isolation pads.
	padH := 0.025 * h
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mplcAddYawBox(rb, mplcVec3{sx * r * 0.76, padH * 0.5, sz * r * 0.76}, mplcVec3{r * 0.34, padH, r * 0.34}, 0)
		}
	}
	// Skid rails and top collar deck.
	for _, sx := range []float64{-1, 1} {
		mplcAddYawBox(da, mplcVec3{sx * r * 0.76, padH + 0.03*h, 0}, mplcVec3{r * 0.24, 0.06 * h, r * 1.76}, 0)
	}
	mplcAddYawBox(da, mplcVec3{0, skidTop - 0.018*h, 0}, mplcVec3{r * 1.82, 0.036 * h, r * 1.82}, 0)
	// Bolted base clamping ring.
	mplcAddCylinder(ti, mplcVec3{0, drumBot, 0}, mplcVec3{0, drumBot + 0.035*h, 0}, drumR*1.08, drumR*1.06, segs, true)

	// 2. Main pressurized titanium cylindrical drum shell.
	mplcAddCylinder(ti, mplcVec3{0, drumBot + 0.03*h, 0}, mplcVec3{0, drumTop, 0}, drumR, drumR, segs, true)

	// Circumferential rolling hoops (rubber bumpers) and central hazard warning band.
	for _, frac := range []float64{0.26, 0.74} {
		hy := drumBot + drumH*frac
		mplcAddTorus(rb, mplcVec3{0, hy, 0}, mplcVec3{0, 1, 0}, drumR*1.02, r*0.048, segs, 10)
	}
	mplcAddCylinder(hz, mplcVec3{0, drumBot + drumH*0.44, 0}, mplcVec3{0, drumBot + drumH*0.56, 0}, drumR*1.018, drumR*1.018, segs, false)

	// Vertical structural reinforcement struts around perimeter (skipping front sight-glass sector).
	for i := 0; i < ribs; i++ {
		ang := float64(i)*2.0*math.Pi/float64(ribs) + math.Pi/float64(ribs)
		sx, sz := math.Cos(ang)*drumR*1.02, math.Sin(ang)*drumR*1.02
		mplcAddYawBox(da, mplcVec3{sx, drumBot + drumH*0.5, sz}, mplcVec3{r * 0.08, drumH * 0.88, r * 0.09}, -ang)
	}

	// 3. Front glowing sight-glass window assembly (at +Z face).
	sightMidY := drumBot + drumH*0.50
	sightH := drumH * 0.62
	sightZ := drumR * 0.99
	// Armored dark-alloy housing bezel.
	mplcAddYawBox(da, mplcVec3{0, sightMidY, sightZ + r*0.03}, mplcVec3{r * 0.34, sightH * 1.08, r * 0.11}, 0)
	// Corner bolts on sight-glass bezel.
	for _, bx := range []float64{-r * 0.13, r * 0.13} {
		for _, by := range []float64{sightMidY - sightH*0.48, sightMidY + sightH*0.48} {
			mplcAddHexBolt(ti, mplcVec3{bx, by, sightZ + r*0.08}, mplcVec3{bx, by, sightZ + r*0.11}, r*0.025, boltTwist)
		}
	}
	// Glowing plasma fuel column inside sight-glass scaled by charge.
	fillH := sightH * (0.10 + 0.86*charge)
	fillBot := sightMidY - sightH*0.48
	mplcAddYawBox(pl, mplcVec3{0, fillBot + fillH*0.5, sightZ + r*0.055}, mplcVec3{r * 0.18, fillH, r * 0.045}, 0)
	// Clear borosilicate sight-glass pane.
	mplcAddYawBox(gl, mplcVec3{0, sightMidY, sightZ + r*0.088}, mplcVec3{r * 0.22, sightH * 0.98, r * 0.018}, 0)
	// Calibration tick bars across sight-glass.
	for k := 1; k <= 4; k++ {
		ty := sightMidY - sightH*0.48 + float64(k)*sightH*0.19
		mplcAddYawBox(da, mplcVec3{0, ty, sightZ + r*0.098}, mplcVec3{r * 0.20, r * 0.016, r * 0.012}, 0)
	}

	// 4. Bolted top flange ring and pressurized convex dome lid.
	flangeTop := drumTop + 0.032*h
	mplcAddCylinder(da, mplcVec3{0, drumTop, 0}, mplcVec3{0, flangeTop, 0}, drumR*1.09, drumR*1.09, segs, true)
	boltCount := 12
	for i := 0; i < boltCount; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(boltCount)
		bx, bz := math.Cos(ang)*drumR*1.01, math.Sin(ang)*drumR*1.01
		mplcAddHexBolt(ti, mplcVec3{bx, flangeTop, bz}, mplcVec3{bx, flangeTop + 0.022*h, bz}, r*0.032, boltTwist)
	}

	// Convex pressurized dome lid via lathe.
	domeBaseY := flangeTop
	domeH := 0.11 * h
	domeProfile := make([][2]float64, 0, 9)
	domeSteps := 7
	for i := 0; i <= domeSteps; i++ {
		t := float64(i) / float64(domeSteps)
		ang := t * math.Pi * 0.5
		pr := drumR * 0.96 * math.Cos(ang)
		py := domeBaseY + domeH*math.Sin(ang)
		domeProfile = append(domeProfile, [2]float64{pr, py})
	}
	mplcAddLathe(ti, domeProfile, segs)

	// Protective top guard collar ring on 4 struts.
	guardY := h - 0.04*h
	mplcAddTorus(hz, mplcVec3{0, guardY, 0}, mplcVec3{0, 1, 0}, drumR*0.86, r*0.035, segs, 8)
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		gx, gz := math.Cos(ang)*drumR*0.86, math.Sin(ang)*drumR*0.86
		mplcAddCylinder(da, mplcVec3{gx, flangeTop, gz}, mplcVec3{gx, guardY, gz}, r*0.032, r*0.032, 8, true)
	}

	// 5. Pressure gauge on copper riser stem (front-center of dome).
	gaugeStemZ := drumR * 0.34
	gaugeBaseY := domeBaseY + domeH*0.75
	gaugeCY := h - 0.065*h
	mplcAddCylinder(cu, mplcVec3{0, gaugeBaseY, gaugeStemZ}, mplcVec3{0, gaugeCY - r*0.10, gaugeStemZ}, r*0.042, r*0.042, 10, true)
	gaugeR := r * 0.14
	// Cylindrical gauge casing facing +Z.
	mplcAddCylinder(da, mplcVec3{0, gaugeCY, gaugeStemZ - r*0.05}, mplcVec3{0, gaugeCY, gaugeStemZ + r*0.04}, gaugeR, gaugeR, 16, true)
	// Off-white dial face.
	mplcAddCylinder(gf, mplcVec3{0, gaugeCY, gaugeStemZ + r*0.038}, mplcVec3{0, gaugeCY, gaugeStemZ + r*0.046}, gaugeR*0.84, gaugeR*0.84, 16, true)
	// Pressure needle rotated according to charge + deterministic jitter.
	needleAng := -2.1 + charge*4.2 + gaugeJitter
	nTip := mplcVec3{math.Sin(needleAng) * gaugeR * 0.72, gaugeCY + math.Cos(needleAng)*gaugeR*0.72, gaugeStemZ + r*0.052}
	mplcAddCylinder(da, mplcVec3{0, gaugeCY, gaugeStemZ + r*0.052}, nTip, r*0.012, r*0.006, 6, true)
	// Clear gauge cover lens.
	mplcAddCylinder(gl, mplcVec3{0, gaugeCY, gaugeStemZ + r*0.058}, mplcVec3{0, gaugeCY, gaugeStemZ + r*0.064}, gaugeR*0.88, gaugeR*0.88, 16, true)

	// 6. Twin industrial valve stems with spoked handwheels.
	for idx, sx := range []float64{-1, 1} {
		vx := sx * drumR * 0.42
		vz := -drumR * 0.22
		vBaseY := domeBaseY + domeH*0.65
		vTopY := h - 0.045*h
		twist := valveTwistA
		if idx == 1 {
			twist = valveTwistB
		}
		// Copper riser pipe + dark-alloy bonnet + stem.
		mplcAddCylinder(cu, mplcVec3{vx, vBaseY, vz}, mplcVec3{vx, vBaseY + 0.055*h, vz}, r*0.062, r*0.062, 10, true)
		mplcAddCylinder(da, mplcVec3{vx, vBaseY + 0.055*h, vz}, mplcVec3{vx, vTopY, vz}, r*0.036, r*0.030, 10, true)
		// Spoked handwheel in hazard color.
		wheelR := r * 0.17
		mplcAddTorus(hz, mplcVec3{vx, vTopY, vz}, mplcVec3{0, 1, 0}, wheelR, r*0.024, 16, 8)
		for sp := 0; sp < 4; sp++ {
			ang := twist + float64(sp)*math.Pi*0.5
			p1 := mplcVec3{vx + math.Cos(ang)*wheelR, vTopY, vz + math.Sin(ang)*wheelR}
			mplcAddCylinder(hz, mplcVec3{vx, vTopY, vz}, p1, r*0.016, r*0.016, 6, true)
		}
		mplcAddHexBolt(cu, mplcVec3{vx, vTopY, vz}, mplcVec3{vx, vTopY + 0.022*h, vz}, r*0.034, boltTwist)
	}
}

// ============================================================================
// Geometry Primitives & Submesh Builder
// ============================================================================

type mplcVec3 struct {
	x, y, z float64
}

func mplcAdd3(a, b mplcVec3) mplcVec3           { return mplcVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mplcSub3(a, b mplcVec3) mplcVec3           { return mplcVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mplcScale3(a mplcVec3, s float64) mplcVec3 { return mplcVec3{a.x * s, a.y * s, a.z * s} }
func mplcDot3(a, b mplcVec3) float64            { return a.x*b.x + a.y*b.y + a.z*b.z }

func mplcCross3(a, b mplcVec3) mplcVec3 {
	return mplcVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mplcNorm3(a mplcVec3) mplcVec3 {
	l := math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
	if l < 1e-12 {
		return mplcVec3{0, 1, 0}
	}
	return mplcVec3{a.x / l, a.y / l, a.z / l}
}

func mplcOrthoBasis(axis mplcVec3) (u, v, w mplcVec3) {
	w = mplcNorm3(axis)
	ref := mplcVec3{1, 0, 0}
	if math.Abs(w.x) > 0.85 {
		ref = mplcVec3{0, 1, 0}
	}
	u = mplcNorm3(mplcCross3(ref, w))
	v = mplcNorm3(mplcCross3(w, u))
	return u, v, w
}

type mplcSubmesh struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (m *mplcSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	n := mplcNorm3(mplcVec3{nx, ny, nz})
	id := uint32(len(m.pos))
	m.pos = append(m.pos, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.nrm = append(m.nrm, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uv = append(m.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (m *mplcSubmesh) addTri(a, b, c uint32) {
	m.idx = append(m.idx, a, b, c)
}

func (m *mplcSubmesh) addQuad(p0, p1, p2, p3 mplcVec3, u0, v0, u1, v1 float64) {
	n := mplcNorm3(mplcCross3(mplcSub3(p1, p0), mplcSub3(p2, p0)))
	i0 := m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, u0, v0)
	i1 := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, u1, v0)
	i2 := m.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, u1, v1)
	i3 := m.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, u0, v1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mplcSubmesh) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: m.pos,
		Normals:   m.nrm,
		UVs:       m.uv,
		Indices:   m.idx,
	})
}

func mplcAddYawBox(m *mplcSubmesh, center, size mplcVec3, yaw float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	cy, sy := math.Cos(yaw), math.Sin(yaw)
	pt := func(dx, dy, dz float64) mplcVec3 {
		rx := dx*cy + dz*sy
		rz := -dx*sy + dz*cy
		return mplcVec3{center.x + rx, center.y + dy, center.z + rz}
	}
	p000 := pt(-hx, -hy, -hz)
	p100 := pt(hx, -hy, -hz)
	p110 := pt(hx, hy, -hz)
	p010 := pt(-hx, hy, -hz)
	p001 := pt(-hx, -hy, hz)
	p101 := pt(hx, -hy, hz)
	p111 := pt(hx, hy, hz)
	p011 := pt(-hx, hy, hz)

	m.addQuad(p001, p101, p111, p011, 0, 0, 1, 1) // +Z
	m.addQuad(p100, p000, p010, p110, 0, 0, 1, 1) // -Z
	m.addQuad(p101, p100, p110, p111, 0, 0, 1, 1) // +X
	m.addQuad(p000, p001, p011, p010, 0, 0, 1, 1) // -X
	m.addQuad(p011, p111, p110, p010, 0, 0, 1, 1) // +Y
	m.addQuad(p000, p100, p101, p001, 0, 0, 1, 1) // -Y
}

// mplcAddChamferedBox creates an octagonal-chamfered rectangular prism with beveled vertical corners.
func mplcAddChamferedBox(m *mplcSubmesh, center mplcVec3, sx, sy, sz, ch float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	if ch > hx*0.4 {
		ch = hx * 0.4
	}
	if ch > hz*0.4 {
		ch = hz * 0.4
	}
	pts := [8][2]float64{
		{hx - ch, hz},
		{hx, hz - ch},
		{hx, -hz + ch},
		{hx - ch, -hz},
		{-hx + ch, -hz},
		{-hx, -hz + ch},
		{-hx, hz - ch},
		{-hx + ch, hz},
	}
	y0, y1 := center.y-hy, center.y+hy
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		a0 := mplcVec3{center.x + pts[i][0], y0, center.z + pts[i][1]}
		b0 := mplcVec3{center.x + pts[j][0], y0, center.z + pts[j][1]}
		b1 := mplcVec3{center.x + pts[j][0], y1, center.z + pts[j][1]}
		a1 := mplcVec3{center.x + pts[i][0], y1, center.z + pts[i][1]}
		u0 := float64(i) / 8.0
		u1 := float64(i+1) / 8.0
		m.addQuad(a0, b0, b1, a1, u0, 0, u1, 1)
	}
	// Top and bottom caps (fan around center).
	topC := m.addVertex(center.x, y1, center.z, 0, 1, 0, 0.5, 0.5)
	botC := m.addVertex(center.x, y0, center.z, 0, -1, 0, 0.5, 0.5)
	var topRing, botRing [8]uint32
	for i := 0; i < 8; i++ {
		u := 0.5 + pts[i][0]/(sx+1e-9)
		v := 0.5 + pts[i][1]/(sz+1e-9)
		topRing[i] = m.addVertex(center.x+pts[i][0], y1, center.z+pts[i][1], 0, 1, 0, u, v)
		botRing[i] = m.addVertex(center.x+pts[i][0], y0, center.z+pts[i][1], 0, -1, 0, u, v)
	}
	for i := 0; i < 8; i++ {
		j := (i + 1) % 8
		m.addTri(topC, topRing[i], topRing[j])
		m.addTri(botC, botRing[j], botRing[i])
	}
}

func mplcAddCylinder(m *mplcSubmesh, p0, p1 mplcVec3, r0, r1 float64, segs int, capped bool) {
	axis := mplcSub3(p1, p0)
	length := math.Sqrt(mplcDot3(axis, axis))
	if length < 1e-9 {
		return
	}
	u, v, w := mplcOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		tu := float64(i) / float64(segs)
		ang := tu * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mplcAdd3(mplcScale3(u, ca), mplcScale3(v, sa))
		n := mplcNorm3(mplcAdd3(rad, mplcScale3(w, slope)))
		q0 := mplcAdd3(p0, mplcScale3(rad, r0))
		q1 := mplcAdd3(p1, mplcScale3(rad, r1))
		ring0[i] = m.addVertex(q0.x, q0.y, q0.z, n.x, n.y, n.z, tu, 0)
		ring1[i] = m.addVertex(q1.x, q1.y, q1.z, n.x, n.y, n.z, tu, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if !capped {
		return
	}
	if r0 > 1e-6 {
		cIdx := m.addVertex(p0.x, p0.y, p0.z, -w.x, -w.y, -w.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mplcAdd3(mplcScale3(u, ca), mplcScale3(v, sa))
			q := mplcAdd3(p0, mplcScale3(rad, r0))
			capRing[i] = m.addVertex(q.x, q.y, q.z, -w.x, -w.y, -w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[i+1], capRing[i])
		}
	}
	if r1 > 1e-6 {
		cIdx := m.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mplcAdd3(mplcScale3(u, ca), mplcScale3(v, sa))
			q := mplcAdd3(p1, mplcScale3(rad, r1))
			capRing[i] = m.addVertex(q.x, q.y, q.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capRing[i], capRing[i+1])
		}
	}
}

func mplcAddHexBolt(m *mplcSubmesh, p0, p1 mplcVec3, radius, twist float64) {
	axis := mplcSub3(p1, p0)
	if math.Sqrt(mplcDot3(axis, axis)) < 1e-9 {
		return
	}
	u, v, w := mplcOrthoBasis(axis)
	const sides = 6
	var r0, r1 [sides + 1]mplcVec3
	for i := 0; i <= sides; i++ {
		ang := twist + float64(i)*2.0*math.Pi/float64(sides)
		rad := mplcAdd3(mplcScale3(u, math.Cos(ang)*radius), mplcScale3(v, math.Sin(ang)*radius))
		r0[i] = mplcAdd3(p0, rad)
		r1[i] = mplcAdd3(p1, rad)
	}
	for i := 0; i < sides; i++ {
		m.addQuad(r0[i], r0[i+1], r1[i+1], r1[i], float64(i)/6.0, 0, float64(i+1)/6.0, 1)
	}
	cTop := m.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
	var capV [sides + 1]uint32
	for i := 0; i <= sides; i++ {
		ang := twist + float64(i)*2.0*math.Pi/float64(sides)
		capV[i] = m.addVertex(r1[i].x, r1[i].y, r1[i].z, w.x, w.y, w.z, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
	}
	for i := 0; i < sides; i++ {
		m.addTri(cTop, capV[i], capV[i+1])
	}
}

// mplcAddLathe revolves a (radius, y) profile around the Y axis.
func mplcAddLathe(m *mplcSubmesh, profile [][2]float64, segs int) {
	if len(profile) < 2 {
		return
	}
	for k := 0; k < len(profile)-1; k++ {
		r0, y0 := profile[k][0], profile[k][1]
		r1, y1 := profile[k+1][0], profile[k+1][1]
		dr := r1 - r0
		dy := y1 - y0
		segLen := math.Hypot(dr, dy)
		if segLen < 1e-9 {
			continue
		}
		nr := dy / segLen
		ny := -dr / segLen
		v0 := float64(k) / float64(len(profile)-1)
		v1 := float64(k+1) / float64(len(profile)-1)

		ring0 := make([]uint32, segs+1)
		ring1 := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			tu := float64(i) / float64(segs)
			ang := tu * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			nx, nz := ca*nr, sa*nr
			if math.Abs(nr) < 1e-6 && math.Abs(ny) < 1e-6 {
				ny = 1
			}
			ring0[i] = m.addVertex(ca*r0, y0, sa*r0, nx, ny, nz, tu, v0)
			ring1[i] = m.addVertex(ca*r1, y1, sa*r1, nx, ny, nz, tu, v1)
		}
		for i := 0; i < segs; i++ {
			if r0 > 1e-6 {
				m.addTri(ring0[i], ring1[i], ring0[i+1])
			}
			if r1 > 1e-6 {
				m.addTri(ring0[i+1], ring1[i], ring1[i+1])
			}
		}
	}
}

func mplcAddTorus(m *mplcSubmesh, center, axis mplcVec3, majorR, minorR float64, majSegs, minSegs int) {
	u, v, w := mplcOrthoBasis(axis)
	grid := make([][]uint32, majSegs+1)
	for i := 0; i <= majSegs; i++ {
		grid[i] = make([]uint32, minSegs+1)
		tu := float64(i) / float64(majSegs)
		phi := tu * 2.0 * math.Pi
		rad := mplcAdd3(mplcScale3(u, math.Cos(phi)), mplcScale3(v, math.Sin(phi)))
		ringC := mplcAdd3(center, mplcScale3(rad, majorR))
		for j := 0; j <= minSegs; j++ {
			tv := float64(j) / float64(minSegs)
			theta := tv * 2.0 * math.Pi
			n := mplcAdd3(mplcScale3(rad, math.Cos(theta)), mplcScale3(w, math.Sin(theta)))
			p := mplcAdd3(ringC, mplcScale3(n, minorR))
			grid[i][j] = m.addVertex(p.x, p.y, p.z, n.x, n.y, n.z, tu, tv)
		}
	}
	for i := 0; i < majSegs; i++ {
		for j := 0; j < minSegs; j++ {
			m.addTri(grid[i][j], grid[i+1][j], grid[i+1][j+1])
			m.addTri(grid[i][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func mplcAddTubePath(m *mplcSubmesh, pts []mplcVec3, radius float64, sides int) {
	if len(pts) < 2 {
		return
	}
	rings := make([][]uint32, len(pts))
	var prevU, prevV, prevT mplcVec3
	for k, p := range pts {
		var tangent mplcVec3
		switch {
		case k == 0:
			tangent = mplcNorm3(mplcSub3(pts[1], pts[0]))
		case k == len(pts)-1:
			tangent = mplcNorm3(mplcSub3(pts[k], pts[k-1]))
		default:
			tangent = mplcNorm3(mplcSub3(pts[k+1], pts[k-1]))
		}
		var u, v mplcVec3
		if k == 0 {
			u, v, _ = mplcOrthoBasis(tangent)
		} else {
			// Parallel transport to prevent twist.
			proj := mplcSub3(prevU, mplcScale3(tangent, mplcDot3(prevU, tangent)))
			if math.Sqrt(mplcDot3(proj, proj)) < 1e-6 {
				u, v, _ = mplcOrthoBasis(tangent)
			} else {
				u = mplcNorm3(proj)
				v = mplcNorm3(mplcCross3(tangent, u))
			}
		}
		prevU, prevV, prevT = u, v, tangent
		_ = prevV
		_ = prevT
		tv := float64(k) / float64(len(pts)-1)
		ring := make([]uint32, sides+1)
		for i := 0; i <= sides; i++ {
			tu := float64(i) / float64(sides)
			ang := tu * 2.0 * math.Pi
			n := mplcNorm3(mplcAdd3(mplcScale3(u, math.Cos(ang)), mplcScale3(v, math.Sin(ang))))
			q := mplcAdd3(p, mplcScale3(n, radius))
			ring[i] = m.addVertex(q.x, q.y, q.z, n.x, n.y, n.z, tu, tv)
		}
		rings[k] = ring
	}
	for k := 0; k < len(pts)-1; k++ {
		for i := 0; i < sides; i++ {
			m.addTri(rings[k][i], rings[k][i+1], rings[k+1][i+1])
			m.addTri(rings[k][i], rings[k+1][i+1], rings[k+1][i])
		}
	}
}

type mplcBuilder struct {
	slots [mplcMatCount]*mplcSubmesh
	rng   *mplcRNG
}

func mplcNewBuilder(seed int64) *mplcBuilder {
	b := &mplcBuilder{rng: mplcNewRNG(seed)}
	for i := mplcMatSlot(0); i < mplcMatCount; i++ {
		b.slots[i] = &mplcSubmesh{}
	}
	return b
}

func (b *mplcBuilder) slot(s mplcMatSlot) *mplcSubmesh {
	return b.slots[s]
}

func (b *mplcBuilder) groundAndFit(sx, sy, sz float64) {
	minY := math.Inf(1)
	for _, sm := range b.slots {
		for _, p := range sm.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}
	shiftY := float32(-minY)
	fx, fy, fz := float32(sx), float32(sy), float32(sz)
	invX, invY, invZ := 1.0/sx, 1.0/sy, 1.0/sz
	nonUniform := math.Abs(sx-sy) > 1e-6 || math.Abs(sx-sz) > 1e-6
	for _, sm := range b.slots {
		for i := range sm.pos {
			sm.pos[i].X *= fx
			sm.pos[i].Y = (sm.pos[i].Y + shiftY) * fy
			sm.pos[i].Z *= fz
			if nonUniform {
				n := mplcNorm3(mplcVec3{
					float64(sm.nrm[i].X) * invX,
					float64(sm.nrm[i].Y) * invY,
					float64(sm.nrm[i].Z) * invZ,
				})
				sm.nrm[i] = math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)}
			}
		}
	}
}

// ============================================================================
// Utilities & Deterministic PRNG
// ============================================================================

type mplcRNG struct {
	state uint64
}

func mplcNewRNG(seed int64) *mplcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mplcRNG{state: s}
}

func (r *mplcRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mplcRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mplcRGB(r, g, b uint8) [3]float64 {
	return [3]float64{
		mplcSRGBToLinear(float64(r) / 255.0),
		mplcSRGBToLinear(float64(g) / 255.0),
		mplcSRGBToLinear(float64(b) / 255.0),
	}
}

func mplcSRGBToLinear(c float64) float64 {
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

func mplcIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mplcCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mplcCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mplcCleanZero(v[0]), mplcCleanZero(v[1]), mplcCleanZero(v[2])}
}

func mplcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshplasmacell-*.tmp")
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
