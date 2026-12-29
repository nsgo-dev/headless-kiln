package meshra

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

var MeshradarconsoleCommand = &clikit.Command{
	Name:    "meshradarconsole",
	Summary: "Generate procedural tactical radar operator console GLBs (naval CIC PPI, ATC dual-scope desk, sci-fi tactical scanner)",
	Define:  mrdcnDefine,
}

const (
	mrdcnDefaultStyle = "naval"
	mrdcnDefaultHood  = true
	mrdcnDefaultRack  = true
	mrdcnDefaultBlips = 6
	mrdcnDefaultSweep = 42.0
	mrdcnDefaultSeed  = int64(1)
	mrdcnMinBlips     = 0
	mrdcnMaxBlips     = 24
	mrdcnMaxWidth     = 6.0
	mrdcnMaxDepth     = 4.0
	mrdcnMaxHeight    = 3.5
)

type mrdcnOptions struct {
	Style    string
	Material string
	Width    float64
	Depth    float64
	Height   float64
	Hood     bool
	Rack     bool
	Blips    int
	Sweep    float64
	Seed     int64
}

type mrdcnReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Hood      bool       `json:"hood"`
	Rack      bool       `json:"rack"`
	Blips     int        `json:"blips"`
	Sweep     float64    `json:"sweep"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mrdcnResult struct {
	clikit.Result
	mrdcnReport
}

func mrdcnDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		width    float64
		depth    float64
		height   float64
		hood     bool
		rack     bool
		blips    int
		sweep    float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrdcnDefaultStyle, "console `style`: naval, atc, or scifi")
	fs.StringVar(&material, "material", "", "material `preset`: navy, charcoal, olive, titanium, or ivory (empty uses style default)")
	fs.Float64Var(&width, "width", 0, "overall console `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "overall console `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall console `height` in meters (0 uses style default)")
	fs.BoolVar(&hood, "hood", mrdcnDefaultHood, "include anti-glare radar scope hood")
	fs.BoolVar(&rack, "rack", mrdcnDefaultRack, "include side equipment rack and cooling vents")
	fs.IntVar(&blips, "blips", mrdcnDefaultBlips, "number of glowing radar target `blips` (0..24)")
	fs.Float64Var(&sweep, "sweep", mrdcnDefaultSweep, "radar sweep beam `angle` in degrees (0..360)")
	fs.Int64Var(&seed, "seed", mrdcnDefaultSeed, "deterministic PRNG `seed` for blip placement, LED states, and toggle positions")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh radarconsole takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh radarconsole needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mrdcnValidStyle(styleNorm) {
			return clikit.Usagef("-style must be naval, atc, or scifi, got %q", style)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if matNorm != "" && !mrdcnValidMaterial(matNorm) {
			return clikit.Usagef("-material must be navy, charcoal, olive, titanium, or ivory, got %q", material)
		}

		if err := mrdcnValidateDim("-width", width, mrdcnMaxWidth); err != nil {
			return err
		}
		if err := mrdcnValidateDim("-depth", depth, mrdcnMaxDepth); err != nil {
			return err
		}
		if err := mrdcnValidateDim("-height", height, mrdcnMaxHeight); err != nil {
			return err
		}
		if blips < mrdcnMinBlips || blips > mrdcnMaxBlips {
			return clikit.Usagef("-blips must be in [%d, %d], got %d", mrdcnMinBlips, mrdcnMaxBlips, blips)
		}
		if math.IsNaN(sweep) || math.IsInf(sweep, 0) || sweep < 0 || sweep > 360 {
			return clikit.Usagef("-sweep must be in [0, 360], got %v", sweep)
		}

		opts := mrdcnOptions{
			Style:    styleNorm,
			Material: matNorm,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Hood:     hood,
			Rack:     rack,
			Blips:    blips,
			Sweep:    sweep,
			Seed:     seed,
		}

		rep, err := mrdcnWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrdcnResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshradarconsole"},
			mrdcnReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, blips=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Blips, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mrdcnValidStyle(style string) bool {
	switch style {
	case "naval", "atc", "scifi":
		return true
	default:
		return false
	}
}

func mrdcnValidMaterial(mat string) bool {
	switch mat {
	case "navy", "charcoal", "olive", "titanium", "ivory":
		return true
	default:
		return false
	}
}

func mrdcnValidateDim(name string, v, maxV float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > maxV {
		return clikit.Usagef("%s must be 0 (default) or in (0, %v], got %v", name, maxV, v)
	}
	return nil
}

func mrdcnStyleDefaults(style string) (w, d, h float64, mat string) {
	switch style {
	case "atc":
		return 1.84, 1.02, 1.38, "charcoal"
	case "scifi":
		return 1.48, 1.06, 1.56, "titanium"
	default: // naval
		return 0.96, 0.92, 1.48, "navy"
	}
}

type mrdcnNormalizedOpts struct {
	style    string
	material string
	width    float64
	depth    float64
	height   float64
	hood     bool
	rack     bool
	blips    int
	sweep    float64
	seed     int64
}

func mrdcnNormalizeOptions(opts mrdcnOptions) (mrdcnNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mrdcnDefaultStyle
	}
	if !mrdcnValidStyle(style) {
		return mrdcnNormalizedOpts{}, fmt.Errorf("gen mesh radarconsole: unsupported style %q", opts.Style)
	}

	defW, defD, defH, defMat := mrdcnStyleDefaults(style)
	mat := strings.ToLower(strings.TrimSpace(opts.Material))
	if mat == "" {
		mat = defMat
	}
	if !mrdcnValidMaterial(mat) {
		return mrdcnNormalizedOpts{}, fmt.Errorf("gen mesh radarconsole: unsupported material %q", opts.Material)
	}

	w, d, h := opts.Width, opts.Depth, opts.Height
	if math.IsNaN(w) || math.IsInf(w, 0) || w < 0 || w > mrdcnMaxWidth {
		return mrdcnNormalizedOpts{}, fmt.Errorf("gen mesh radarconsole: invalid width %v", opts.Width)
	}
	if math.IsNaN(d) || math.IsInf(d, 0) || d < 0 || d > mrdcnMaxDepth {
		return mrdcnNormalizedOpts{}, fmt.Errorf("gen mesh radarconsole: invalid depth %v", opts.Depth)
	}
	if math.IsNaN(h) || math.IsInf(h, 0) || h < 0 || h > mrdcnMaxHeight {
		return mrdcnNormalizedOpts{}, fmt.Errorf("gen mesh radarconsole: invalid height %v", opts.Height)
	}
	if w == 0 {
		w = defW
	}
	if d == 0 {
		d = defD
	}
	if h == 0 {
		h = defH
	}
	if opts.Blips < mrdcnMinBlips || opts.Blips > mrdcnMaxBlips {
		return mrdcnNormalizedOpts{}, fmt.Errorf("gen mesh radarconsole: blips must be in [%d, %d], got %d", mrdcnMinBlips, mrdcnMaxBlips, opts.Blips)
	}
	if math.IsNaN(opts.Sweep) || math.IsInf(opts.Sweep, 0) || opts.Sweep < 0 || opts.Sweep > 360 {
		return mrdcnNormalizedOpts{}, fmt.Errorf("gen mesh radarconsole: sweep must be in [0, 360], got %v", opts.Sweep)
	}

	return mrdcnNormalizedOpts{
		style:    style,
		material: mat,
		width:    w,
		depth:    d,
		height:   h,
		hood:     opts.Hood,
		rack:     opts.Rack,
		blips:    opts.Blips,
		sweep:    opts.Sweep,
		seed:     opts.Seed,
	}, nil
}

type mrdcnPalette struct {
	chassis     [3]float32
	chassisDark [3]float32
	panel       [3]float32
	metal       [3]float32
	accent      [3]float32
	screen      [3]float32
	radarColor  [3]float32
	radarEmit   [3]float32
	chassisMet  float32
	chassisRgh  float32
}

func mrdcnMaterialPalette(preset string) mrdcnPalette {
	switch preset {
	case "charcoal":
		return mrdcnPalette{
			chassis:     [3]float32{0.14, 0.15, 0.17},
			chassisDark: [3]float32{0.06, 0.065, 0.075},
			panel:       [3]float32{0.20, 0.21, 0.24},
			metal:       [3]float32{0.68, 0.70, 0.74},
			accent:      [3]float32{0.18, 0.42, 0.62},
			screen:      [3]float32{0.02, 0.04, 0.03},
			radarColor:  [3]float32{0.18, 0.92, 0.42},
			radarEmit:   [3]float32{0.25, 1.35, 0.55},
			chassisMet:  0.42,
			chassisRgh:  0.52,
		}
	case "olive":
		return mrdcnPalette{
			chassis:     [3]float32{0.22, 0.25, 0.18},
			chassisDark: [3]float32{0.09, 0.10, 0.08},
			panel:       [3]float32{0.16, 0.18, 0.15},
			metal:       [3]float32{0.58, 0.59, 0.56},
			accent:      [3]float32{0.64, 0.46, 0.12},
			screen:      [3]float32{0.02, 0.05, 0.02},
			radarColor:  [3]float32{0.22, 0.95, 0.30},
			radarEmit:   [3]float32{0.30, 1.45, 0.35},
			chassisMet:  0.35,
			chassisRgh:  0.62,
		}
	case "titanium":
		return mrdcnPalette{
			chassis:     [3]float32{0.24, 0.27, 0.32},
			chassisDark: [3]float32{0.07, 0.085, 0.11},
			panel:       [3]float32{0.32, 0.36, 0.42},
			metal:       [3]float32{0.76, 0.80, 0.86},
			accent:      [3]float32{0.10, 0.68, 0.86},
			screen:      [3]float32{0.02, 0.05, 0.08},
			radarColor:  [3]float32{0.16, 0.88, 1.00},
			radarEmit:   [3]float32{0.22, 1.30, 1.65},
			chassisMet:  0.76,
			chassisRgh:  0.34,
		}
	case "ivory":
		return mrdcnPalette{
			chassis:     [3]float32{0.72, 0.70, 0.63},
			chassisDark: [3]float32{0.16, 0.15, 0.14},
			panel:       [3]float32{0.54, 0.52, 0.46},
			metal:       [3]float32{0.72, 0.71, 0.68},
			accent:      [3]float32{0.74, 0.36, 0.12},
			screen:      [3]float32{0.04, 0.03, 0.015},
			radarColor:  [3]float32{0.98, 0.68, 0.16},
			radarEmit:   [3]float32{1.55, 0.95, 0.18},
			chassisMet:  0.22,
			chassisRgh:  0.55,
		}
	default: // navy
		return mrdcnPalette{
			chassis:     [3]float32{0.25, 0.30, 0.36},
			chassisDark: [3]float32{0.08, 0.10, 0.12},
			panel:       [3]float32{0.16, 0.19, 0.23},
			metal:       [3]float32{0.68, 0.71, 0.75},
			accent:      [3]float32{0.76, 0.52, 0.10},
			screen:      [3]float32{0.015, 0.045, 0.025},
			radarColor:  [3]float32{0.18, 0.96, 0.38},
			radarEmit:   [3]float32{0.24, 1.45, 0.48},
			chassisMet:  0.48,
			chassisRgh:  0.48,
		}
	}
}

type mrdcnMaterials struct {
	chassis     *mrdcnSubmesh
	chassisDark *mrdcnSubmesh
	panel       *mrdcnSubmesh
	metal       *mrdcnSubmesh
	accent      *mrdcnSubmesh
	screen      *mrdcnSubmesh
	radarGlow   *mrdcnSubmesh
	ledGreen    *mrdcnSubmesh
	ledAmber    *mrdcnSubmesh
	ledRed      *mrdcnSubmesh
}

func mrdcnBuild(opts mrdcnOptions) (*scenemodel.Built, mrdcnReport, error) {
	cfg, err := mrdcnNormalizeOptions(opts)
	if err != nil {
		return nil, mrdcnReport{}, err
	}

	mats := &mrdcnMaterials{
		chassis:     &mrdcnSubmesh{},
		chassisDark: &mrdcnSubmesh{},
		panel:       &mrdcnSubmesh{},
		metal:       &mrdcnSubmesh{},
		accent:      &mrdcnSubmesh{},
		screen:      &mrdcnSubmesh{},
		radarGlow:   &mrdcnSubmesh{},
		ledGreen:    &mrdcnSubmesh{},
		ledAmber:    &mrdcnSubmesh{},
		ledRed:      &mrdcnSubmesh{},
	}
	rng := mrdcnNewRNG(cfg.seed)

	switch cfg.style {
	case "naval":
		mrdcnBuildNaval(cfg, rng, mats)
	case "atc":
		mrdcnBuildATC(cfg, rng, mats)
	case "scifi":
		mrdcnBuildSciFi(cfg, rng, mats)
	}

	allSubs := []*mrdcnSubmesh{
		mats.chassis, mats.chassisDark, mats.panel, mats.metal, mats.accent,
		mats.screen, mats.radarGlow, mats.ledGreen, mats.ledAmber, mats.ledRed,
	}

	// Ground geometry cleanly onto Y = 0.
	minY := math.Inf(1)
	for _, sub := range allSubs {
		for _, p := range sub.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sub := range allSubs {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	pal := mrdcnMaterialPalette(cfg.material)

	type mrdcnMatSpec struct {
		name  string
		mesh  *mrdcnSubmesh
		color [3]float32
		emit  [3]float32
		rough float32
		metal float32
	}

	specs := []mrdcnMatSpec{
		{name: "radarconsole_chassis", mesh: mats.chassis, color: pal.chassis, rough: pal.chassisRgh, metal: pal.chassisMet},
		{name: "radarconsole_chassis_dark", mesh: mats.chassisDark, color: pal.chassisDark, rough: 0.68, metal: 0.28},
		{name: "radarconsole_panel", mesh: mats.panel, color: pal.panel, rough: 0.44, metal: 0.56},
		{name: "radarconsole_metal", mesh: mats.metal, color: pal.metal, rough: 0.24, metal: 0.92},
		{name: "radarconsole_accent", mesh: mats.accent, color: pal.accent, rough: 0.38, metal: 0.32},
		{name: "radarconsole_screen", mesh: mats.screen, color: pal.screen, rough: 0.10, metal: 0.06},
		{name: "radarconsole_radar_glow", mesh: mats.radarGlow, color: pal.radarColor, emit: pal.radarEmit, rough: 0.22, metal: 0.04},
		{name: "radarconsole_led_green", mesh: mats.ledGreen, color: [3]float32{0.18, 0.96, 0.34}, emit: [3]float32{0.25, 1.50, 0.45}, rough: 0.20, metal: 0.05},
		{name: "radarconsole_led_amber", mesh: mats.ledAmber, color: [3]float32{0.98, 0.72, 0.14}, emit: [3]float32{1.55, 1.05, 0.18}, rough: 0.20, metal: 0.05},
		{name: "radarconsole_led_red", mesh: mats.ledRed, color: [3]float32{0.96, 0.16, 0.14}, emit: [3]float32{1.55, 0.22, 0.18}, rough: 0.20, metal: 0.05},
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
				X: s.color[0],
				Y: s.color[1],
				Z: s.color[2],
				W: 1.0,
			},
			Emissive: math3d.Vec3{
				X: s.emit[0],
				Y: s.emit[1],
				Z: s.emit[2],
			},
			Roughness: s.rough,
			Metallic:  s.metal,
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
	node := scene3d.NewNode("radarconsole")
	if err := root.AddChild(node); err != nil {
		return nil, mrdcnReport{}, fmt.Errorf("gen mesh radarconsole: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"radarconsole": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "radarconsole",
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

	rep := mrdcnReport{
		Style:     cfg.style,
		Material:  cfg.material,
		Width:     mrdcnCleanZero(cfg.width),
		Depth:     mrdcnCleanZero(cfg.depth),
		Height:    mrdcnCleanZero(cfg.height),
		Hood:      cfg.hood,
		Rack:      cfg.rack,
		Blips:     cfg.blips,
		Sweep:     mrdcnCleanZero(cfg.sweep),
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mrdcnCleanVec3(bMin),
		BoundsMax: mrdcnCleanVec3(bMax),
	}
	return built, rep, nil
}

func mrdcnWriteGLB(outPath string, opts mrdcnOptions) (mrdcnReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mrdcnReport{}, errors.New("gen mesh radarconsole: output path is required")
	}

	built, rep, err := mrdcnBuild(opts)
	if err != nil {
		return mrdcnReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrdcnReport{}, fmt.Errorf("gen mesh radarconsole: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrdcnReport{}, fmt.Errorf("gen mesh radarconsole: mkdir: %w", err)
	}
	if err := mrdcnWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrdcnReport{}, fmt.Errorf("gen mesh radarconsole: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Naval CIC Circular PPI Radar Console
// -----------------------------------------------------------------------------

func mrdcnBuildNaval(cfg mrdcnNormalizedOpts, rng *mrdcnRNG, m *mrdcnMaterials) {
	w := cfg.width
	d := cfg.depth
	h := cfg.height

	// Heavy deck-bolted base plinth with corner mounting tabs.
	plinthH := 0.07
	m.chassisDark.addBox([3]float64{0, plinthH * 0.5, -d * 0.04}, [3]float64{w * 0.94, plinthH, d * 0.78})
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (w*0.47 + 0.02)
			fz := -d*0.04 + sz*(d*0.39-0.05)
			m.chassisDark.addBox([3]float64{fx, 0.015, fz}, [3]float64{0.07, 0.03, 0.09})
			m.metal.addCylinder([3]float64{fx, 0.03, fz}, [3]float64{fx, 0.048, fz}, 0.012, 0.012, 8, false, true)
		}
	}

	// Lower electronics cabinet.
	deskY := h * 0.52
	cabH := deskY - plinthH
	cabD := d * 0.68
	cabZ := -d * 0.08
	m.chassis.addBox([3]float64{0, plinthH + cabH*0.5, cabZ}, [3]float64{w * 0.90, cabH, cabD})

	// Front service door panel, twin recessed latches, and lower intake louver vent.
	doorZ := cabZ + cabD*0.5 + 0.008
	m.panel.addBox([3]float64{0, plinthH + cabH*0.54, doorZ}, [3]float64{w * 0.78, cabH * 0.78, 0.016})
	for _, sx := range []float64{-1, 1} {
		m.metal.addBox([3]float64{sx * w * 0.34, plinthH + cabH*0.72, doorZ + 0.014}, [3]float64{0.022, 0.055, 0.016})
	}
	mrdcnAddVentLouvers(m, [3]float64{0, plinthH + cabH*0.24, doorZ + 0.008}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, w*0.64, cabH*0.24, 6)

	// Side and rear heat-sink vents on the main cabinet.
	mrdcnAddVentLouvers(m, [3]float64{-w * 0.452, plinthH + cabH*0.55, cabZ}, [3]float64{0, 0, 1}, [3]float64{0, 1, 0}, [3]float64{-1, 0, 0}, cabD*0.58, cabH*0.36, 7)
	mrdcnAddVentLouvers(m, [3]float64{0, plinthH + cabH*0.55, cabZ - cabD*0.5 - 0.004}, [3]float64{-1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, -1}, w*0.68, cabH*0.44, 8)

	// Protruding angled operator control shelf.
	shelfD := d * 0.42
	shelfZ := cabZ + cabD*0.5 + shelfD*0.34
	shelfTilt := 14.0 * math.Pi / 180.0
	shelfRight := [3]float64{1, 0, 0}
	shelfFwd := [3]float64{0, -math.Sin(shelfTilt), math.Cos(shelfTilt)}
	shelfUp := [3]float64{0, math.Cos(shelfTilt), math.Sin(shelfTilt)}
	shelfCenter := [3]float64{0, deskY + 0.04, shelfZ}
	m.chassis.addOrientedBox(shelfCenter, shelfRight, shelfUp, shelfFwd, [3]float64{w * 0.96, 0.09, shelfD})
	// Under-shelf gusset brackets.
	for _, sx := range []float64{-1, 1} {
		m.chassisDark.addBeam(
			[3]float64{sx * w * 0.40, deskY - 0.14, cabZ + cabD*0.46},
			[3]float64{sx * w * 0.40, deskY + 0.01, shelfZ + shelfD*0.34},
			0.04, 0.05,
		)
	}
	// Front rubberized palm rest bolster.
	palmPos := mrdcnAdd3(shelfCenter, mrdcnAdd3(mrdcnScale3(shelfUp, 0.052), mrdcnScale3(shelfFwd, shelfD*0.44)))
	m.chassisDark.addOrientedBox(palmPos, shelfRight, shelfUp, shelfFwd, [3]float64{w * 0.94, 0.032, 0.055})

	// Recessed control faceplate on top of the shelf.
	platePos := mrdcnAdd3(shelfCenter, mrdcnScale3(shelfUp, 0.048))
	m.panel.addOrientedBox(platePos, shelfRight, shelfUp, shelfFwd, [3]float64{w * 0.88, 0.012, shelfD * 0.78})

	// Central trackball unit + flanking knobs and toggle banks.
	tbPos := mrdcnAdd3(platePos, mrdcnAdd3(mrdcnScale3(shelfUp, 0.008), mrdcnScale3(shelfFwd, shelfD*0.08)))
	mrdcnAddTrackball(m, tbPos, shelfRight, shelfUp, shelfFwd, 0.036)

	// Left toggle switch bank & rotary gain/range knobs.
	leftBank := mrdcnAdd3(platePos, mrdcnAdd3(mrdcnScale3(shelfRight, -w*0.28), mrdcnAdd3(mrdcnScale3(shelfUp, 0.008), mrdcnScale3(shelfFwd, -shelfD*0.04))))
	mrdcnAddToggleBank(m, rng, leftBank, shelfRight, shelfUp, shelfFwd, 5, w*0.24)
	for i := 0; i < 3; i++ {
		kx := -w*0.35 + float64(i)*w*0.095
		kp := mrdcnAdd3(platePos, mrdcnAdd3(mrdcnScale3(shelfRight, kx), mrdcnAdd3(mrdcnScale3(shelfUp, 0.008), mrdcnScale3(shelfFwd, shelfD*0.18))))
		mrdcnAddKnob(m, kp, shelfUp, shelfRight, 0.020, 0.024, rng.float01()*2*math.Pi)
	}

	// Right illuminated keypad matrix & rotary tune knobs.
	rightPad := mrdcnAdd3(platePos, mrdcnAdd3(mrdcnScale3(shelfRight, w*0.27), mrdcnAdd3(mrdcnScale3(shelfUp, 0.008), mrdcnScale3(shelfFwd, -shelfD*0.02))))
	mrdcnAddKeypad(m, rng, rightPad, shelfRight, shelfUp, shelfFwd, 4, 3, w*0.22, shelfD*0.28)
	for i := 0; i < 2; i++ {
		kx := w*0.21 + float64(i)*w*0.12
		kp := mrdcnAdd3(platePos, mrdcnAdd3(mrdcnScale3(shelfRight, kx), mrdcnAdd3(mrdcnScale3(shelfUp, 0.008), mrdcnScale3(shelfFwd, shelfD*0.20))))
		mrdcnAddKnob(m, kp, shelfUp, shelfRight, 0.022, 0.026, rng.float01()*2*math.Pi)
	}

	// Left-side comms handset cradle.
	mrdcnAddHandset(m, [3]float64{-w*0.49 - 0.02, deskY + 0.03, shelfZ - 0.04})

	// Upper angled PPI radar housing.
	upperH := h - deskY - 0.08
	upperD := d * 0.56
	upperY := deskY + upperH*0.50 + 0.02
	upperZ := cabZ - d*0.04
	m.chassis.addBox([3]float64{0, upperY, upperZ}, [3]float64{w * 0.90, upperH, upperD})

	// Sloped front face housing the circular PPI radar scope.
	faceTilt := 24.0 * math.Pi / 180.0
	faceRight := [3]float64{1, 0, 0}
	faceNormal := [3]float64{0, math.Sin(faceTilt), math.Cos(faceTilt)}
	faceUp := [3]float64{0, math.Cos(faceTilt), -math.Sin(faceTilt)}
	scopeR := math.Min(w*0.30, upperH*0.34)
	scopeCenter := [3]float64{0, upperY - upperH*0.04, upperZ + upperD*0.50 + 0.01}

	// Bezel backing plate.
	m.panel.addOrientedBox(
		mrdcnAdd3(scopeCenter, mrdcnScale3(faceNormal, -0.015)),
		faceRight, faceUp, faceNormal,
		[3]float64{w * 0.84, upperH * 0.82, 0.04},
	)

	// Circular PPI radar scope with bezel, range rings, sweep beam, blips, and optional glare hood.
	mrdcnAddCircularRadarScope(m, rng, scopeCenter, faceRight, faceUp, faceNormal, scopeR, cfg.hood, cfg.blips, cfg.sweep, false)

	// Corner auxiliary status LED strips flanking the circular scope.
	for _, sx := range []float64{-1, 1} {
		ledCol := mrdcnAdd3(scopeCenter, mrdcnAdd3(mrdcnScale3(faceRight, sx*(scopeR+0.075)), mrdcnScale3(faceNormal, 0.012)))
		mrdcnAddLEDColumn(m, rng, ledCol, faceRight, faceUp, faceNormal, 5, scopeR*1.1)
	}

	// Upper annunciator brow bar with glowing status LEDs and hooded console lamp.
	browY := upperY + upperH*0.50 + 0.045
	browZ := upperZ + upperD*0.26
	m.chassisDark.addBox([3]float64{0, browY, browZ}, [3]float64{w * 0.92, 0.09, upperD * 0.56})
	mrdcnAddLEDStrip(m, rng, [3]float64{0, browY, browZ + upperD*0.28 + 0.008}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 8, w*0.72)

	// Optional side equipment rack bolted to +X side.
	if cfg.rack {
		rackW := math.Max(0.32, w*0.36)
		rackD := cabD * 0.92
		rackH := h * 0.84
		rackX := w*0.45 + rackW*0.5 + 0.015
		mrdcnAddSideRack(m, rng, [3]float64{rackX, rackH * 0.5, cabZ}, rackW, rackD, rackH, 4)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Air-Traffic Control Dual-Scope Desk
// -----------------------------------------------------------------------------

func mrdcnBuildATC(cfg mrdcnNormalizedOpts, rng *mrdcnRNG, m *mrdcnMaterials) {
	w := cfg.width
	d := cfg.depth
	h := cfg.height

	deskY := h * 0.54
	pedW := w * 0.16
	pedD := d * 0.72
	pedZ := -d * 0.06

	// Left and right pedestal cabinets + center foot rail & rear modesty panel.
	for _, sx := range []float64{-1, 1} {
		px := sx * (w*0.5 - pedW*0.5 - 0.03)
		m.chassis.addBox([3]float64{px, deskY * 0.5, pedZ}, [3]float64{pedW, deskY, pedD})
		m.chassisDark.addBox([3]float64{px, 0.025, pedZ}, [3]float64{pedW + 0.03, 0.05, pedD + 0.03})
		// Front ventilation louvers and status LEDs on each pedestal bay.
		mrdcnAddVentLouvers(m, [3]float64{px, deskY * 0.34, pedZ + pedD*0.5 + 0.006}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, pedW*0.76, deskY*0.36, 6)
		mrdcnAddLEDStrip(m, rng, [3]float64{px, deskY * 0.78, pedZ + pedD*0.5 + 0.008}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 3, pedW*0.58)
	}
	// Rear modesty panel with cooling vents.
	innerSpan := w - 2*pedW - 0.06
	m.chassisDark.addBox([3]float64{0, deskY * 0.54, pedZ - pedD*0.42}, [3]float64{innerSpan, deskY * 0.84, 0.05})
	mrdcnAddVentLouvers(m, [3]float64{0, deskY * 0.52, pedZ - pedD*0.42 - 0.028}, [3]float64{-1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, -1}, innerSpan*0.72, deskY*0.42, 7)

	// Brushed steel operator foot rail bar.
	m.metal.addCylinder(
		[3]float64{-innerSpan * 0.5, 0.14, pedZ + pedD*0.18},
		[3]float64{innerSpan * 0.5, 0.14, pedZ + pedD*0.18},
		0.018, 0.018, 12, true, true,
	)

	// Main wide wraparound desktop slab + ergonomic front wrist bolster.
	m.chassis.addBox([3]float64{0, deskY + 0.03, d * 0.02}, [3]float64{w, 0.06, d * 0.92})
	m.chassisDark.addBox([3]float64{0, deskY + 0.048, d*0.48 - 0.025}, [3]float64{w * 0.98, 0.032, 0.06})

	// Recessed sloped control deck plate along front-middle of desk.
	ctrlTilt := 10.0 * math.Pi / 180.0
	ctrlRight := [3]float64{1, 0, 0}
	ctrlFwd := [3]float64{0, -math.Sin(ctrlTilt), math.Cos(ctrlTilt)}
	ctrlUp := [3]float64{0, math.Cos(ctrlTilt), math.Sin(ctrlTilt)}
	ctrlY := deskY + 0.072
	ctrlZ := d * 0.22
	m.panel.addOrientedBox([3]float64{0, ctrlY, ctrlZ}, ctrlRight, ctrlUp, ctrlFwd, [3]float64{w * 0.92, 0.022, d * 0.36})

	// Dual operator control clusters (trackball + keypad + knobs + toggle bank on left & right).
	for _, sx := range []float64{-1, 1} {
		cx := sx * w * 0.27
		tbPos := [3]float64{cx + sx*0.11, ctrlY + 0.014, ctrlZ + 0.05}
		mrdcnAddTrackball(m, tbPos, ctrlRight, ctrlUp, ctrlFwd, 0.032)

		padPos := [3]float64{cx - sx*0.09, ctrlY + 0.014, ctrlZ + 0.02}
		mrdcnAddKeypad(m, rng, padPos, ctrlRight, ctrlUp, ctrlFwd, 5, 3, 0.24, 0.13)

		togPos := [3]float64{cx, ctrlY + 0.022, ctrlZ - 0.10}
		mrdcnAddToggleBank(m, rng, togPos, ctrlRight, ctrlUp, ctrlFwd, 6, 0.30)

		for k := 0; k < 3; k++ {
			kx := cx - 0.12 + float64(k)*0.12
			kp := [3]float64{kx, ctrlY + 0.018, ctrlZ - 0.04}
			mrdcnAddKnob(m, kp, ctrlUp, ctrlRight, 0.016, 0.020, rng.float01()*2*math.Pi)
		}
	}

	// Center flight-progress strip bay & comms gooseneck mic.
	stripCenter := [3]float64{0, ctrlY + 0.045, ctrlZ - 0.02}
	m.chassisDark.addOrientedBox(stripCenter, ctrlRight, ctrlUp, ctrlFwd, [3]float64{0.22, 0.05, 0.26})
	for i := 0; i < 6; i++ {
		zOff := -0.10 + float64(i)*0.04
		sp := mrdcnAdd3(stripCenter, mrdcnAdd3(mrdcnScale3(ctrlUp, 0.028), mrdcnScale3(ctrlFwd, zOff)))
		m.panel.addOrientedBox(sp, ctrlRight, ctrlUp, ctrlFwd, [3]float64{0.19, 0.010, 0.028})
	}
	// Gooseneck comms microphone.
	micBase := [3]float64{-0.13, deskY + 0.065, ctrlZ - 0.14}
	micMid := [3]float64{-0.13, deskY + 0.24, ctrlZ - 0.08}
	micTip := [3]float64{-0.08, deskY + 0.30, ctrlZ + 0.04}
	m.metal.addCylinder(micBase, micMid, 0.007, 0.006, 8, true, false)
	m.metal.addCylinder(micMid, micTip, 0.006, 0.006, 8, false, true)
	m.chassisDark.addSphere(micTip, 0.016, 10, 8)

	// Upper dual-scope monitor bridge.
	bridgeH := h - deskY - 0.06
	bridgeD := d * 0.44
	bridgeY := deskY + 0.06 + bridgeH*0.5
	bridgeZ := -d * 0.22
	m.chassis.addBox([3]float64{0, bridgeY - 0.005, bridgeZ + 0.003}, [3]float64{w * 0.96, bridgeH - 0.01, bridgeD - 0.006})
	// Top canopy lip.
	m.chassisDark.addBox([3]float64{0, h - 0.02, bridgeZ + 0.04}, [3]float64{w * 0.98, 0.04, bridgeD + 0.08})

	// Twin slightly-toed-in ATC radar scopes.
	scopeR := math.Min(w*0.16, bridgeH*0.36)
	blipsLeft := cfg.blips / 2
	blipsRight := cfg.blips - blipsLeft
	for idx, sx := range []float64{-1, 1} {
		yaw := -sx * 6.0 * math.Pi / 180.0
		pitch := 14.0 * math.Pi / 180.0
		cy, sy := math.Cos(yaw), math.Sin(yaw)
		cp, sp := math.Cos(pitch), math.Sin(pitch)

		sRight := [3]float64{cy, 0, -sy}
		sNormal := [3]float64{sy * cp, sp, cy * cp}
		sUp := mrdcnNorm3(mrdcnCross3(sNormal, sRight))

		sc := [3]float64{sx * w * 0.27, bridgeY - 0.01, bridgeZ + bridgeD*0.50 + 0.015}
		// Square outer CRT housing bezel frame.
		m.panel.addOrientedBox(
			mrdcnAdd3(sc, mrdcnScale3(sNormal, -0.015)),
			sRight, sUp, sNormal,
			[3]float64{scopeR * 2.38, scopeR * 2.25, 0.04},
		)
		nb := blipsLeft
		sw := cfg.sweep
		if idx == 1 {
			nb = blipsRight
			sw = math.Mod(cfg.sweep+135.0, 360.0)
		}
		mrdcnAddCircularRadarScope(m, rng, sc, sRight, sUp, sNormal, scopeR, cfg.hood, nb, sw, false)
	}

	// Center vertical status annunciator bay between the two scopes.
	annCenter := [3]float64{0, bridgeY, bridgeZ + bridgeD*0.50 + 0.01}
	m.panel.addBox(annCenter, [3]float64{w * 0.14, bridgeH * 0.84, 0.03})
	mrdcnAddLEDColumn(m, rng, [3]float64{-w * 0.035, bridgeY + 0.04, annCenter[2] + 0.018}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 6, bridgeH*0.52)
	mrdcnAddLEDColumn(m, rng, [3]float64{w * 0.035, bridgeY + 0.04, annCenter[2] + 0.018}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 6, bridgeH*0.52)
	for _, sx := range []float64{-1, 1} {
		mrdcnAddKnob(m, [3]float64{sx * w * 0.035, bridgeY - bridgeH*0.28, annCenter[2] + 0.018}, [3]float64{0, 0, 1}, [3]float64{1, 0, 0}, 0.018, 0.022, rng.float01()*2*math.Pi)
	}

	// Optional docked 19-inch side avionics rack on +X side.
	if cfg.rack {
		rackW := math.Max(0.36, w*0.22)
		rackD := d * 0.72
		rackH := h * 0.94
		rackX := w*0.5 + rackW*0.5 + 0.02
		mrdcnAddSideRack(m, rng, [3]float64{rackX, rackH * 0.5, pedZ}, rackW, rackD, rackH, 5)
	}
}

// -----------------------------------------------------------------------------
// Style 3: Sci-Fi Tactical Scanner Console
// -----------------------------------------------------------------------------

func mrdcnBuildSciFi(cfg mrdcnNormalizedOpts, rng *mrdcnRNG, m *mrdcnMaterials) {
	w := cfg.width
	d := cfg.depth
	h := cfg.height

	// Heavy armored floor stabilizer pods and central canted pedestal.
	deskY := h * 0.50
	for _, sx := range []float64{-1, 1} {
		m.chassisDark.addBox([3]float64{sx * w * 0.34, 0.035, 0.02}, [3]float64{w * 0.24, 0.07, d * 0.80})
		// Glowing accent trim strip along stabilizer foot.
		m.radarGlow.addBox([3]float64{sx * w * 0.34, 0.042, d*0.42 + 0.005}, [3]float64{w * 0.16, 0.014, 0.012})
		// Canted armored side cheek struts rising from foot to desk.
		m.chassis.addBeam(
			[3]float64{sx * w * 0.34, 0.07, -d * 0.12},
			[3]float64{sx * w * 0.42, deskY, -d * 0.02},
			0.11, d*0.52,
		)
	}
	// Core armored reactor/compute column.
	m.chassis.addBox([3]float64{0, deskY * 0.52, -d * 0.12}, [3]float64{w * 0.56, deskY * 0.92, d * 0.52})
	mrdcnAddVentLouvers(m, [3]float64{0, deskY * 0.44, -d*0.12 + d*0.26 + 0.006}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, w*0.42, deskY*0.40, 6)
	mrdcnAddVentLouvers(m, [3]float64{0, deskY * 0.50, -d*0.12 - d*0.26 - 0.006}, [3]float64{-1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, -1}, w*0.44, deskY*0.46, 7)

	// Cantilevered faceted tactical control deck with angled wing pods.
	deckTilt := 15.0 * math.Pi / 180.0
	deckRight := [3]float64{1, 0, 0}
	deckFwd := [3]float64{0, -math.Sin(deckTilt), math.Cos(deckTilt)}
	deckUp := [3]float64{0, math.Cos(deckTilt), math.Sin(deckTilt)}
	deckCenter := [3]float64{0, deskY + 0.05, d * 0.22}
	m.chassis.addOrientedBox(deckCenter, deckRight, deckUp, deckFwd, [3]float64{w * 0.60, 0.08, d * 0.44})
	m.panel.addOrientedBox(mrdcnAdd3(deckCenter, mrdcnScale3(deckUp, 0.044)), deckRight, deckUp, deckFwd, [3]float64{w * 0.54, 0.012, d * 0.36})

	// Central glowing holographic trackball orb.
	tbPos := mrdcnAdd3(deckCenter, mrdcnAdd3(mrdcnScale3(deckUp, 0.052), mrdcnScale3(deckFwd, 0.04)))
	mrdcnAddTrackball(m, tbPos, deckRight, deckUp, deckFwd, 0.042)
	m.radarGlow.addTorus(mrdcnAdd3(tbPos, mrdcnScale3(deckUp, 0.012)), deckUp, 0.056, 0.005, 24, 6)

	// Left and right angled tactical wing control pods.
	for _, sx := range []float64{-1, 1} {
		yaw := -sx * 18.0 * math.Pi / 180.0
		cy, sy := math.Cos(yaw), math.Sin(yaw)
		wRight := [3]float64{cy, 0, -sy}
		wFwd := [3]float64{sy * math.Cos(deckTilt), -math.Sin(deckTilt), cy * math.Cos(deckTilt)}
		wUp := mrdcnNorm3(mrdcnCross3(wFwd, wRight))
		wCenter := [3]float64{sx * w * 0.42, deskY + 0.06, d * 0.28}
		m.chassis.addOrientedBox(wCenter, wRight, wUp, wFwd, [3]float64{w * 0.34, 0.075, d * 0.38})
		wPlate := mrdcnAdd3(wCenter, mrdcnScale3(wUp, 0.042))
		m.panel.addOrientedBox(wPlate, wRight, wUp, wFwd, [3]float64{w * 0.28, 0.012, d * 0.31})

		if sx < 0 {
			mrdcnAddToggleBank(m, rng, mrdcnAdd3(wPlate, mrdcnAdd3(mrdcnScale3(wUp, 0.008), mrdcnScale3(wFwd, -0.06))), wRight, wUp, wFwd, 5, w*0.22)
			for i := 0; i < 3; i++ {
				kp := mrdcnAdd3(wPlate, mrdcnAdd3(mrdcnScale3(wRight, (-0.08+float64(i)*0.08)), mrdcnAdd3(mrdcnScale3(wUp, 0.008), mrdcnScale3(wFwd, 0.06))))
				mrdcnAddKnob(m, kp, wUp, wRight, 0.018, 0.022, rng.float01()*2*math.Pi)
			}
		} else {
			mrdcnAddKeypad(m, rng, mrdcnAdd3(wPlate, mrdcnAdd3(mrdcnScale3(wUp, 0.008), mrdcnScale3(wFwd, 0.01))), wRight, wUp, wFwd, 4, 3, w*0.21, d*0.20)
			mrdcnAddLEDStrip(m, rng, mrdcnAdd3(wPlate, mrdcnAdd3(mrdcnScale3(wUp, 0.008), mrdcnScale3(wFwd, -0.11))), wRight, wUp, wFwd, 5, w*0.20)
		}
	}

	// Elevated canted tactical radar tower & octagonal holo-scope assembly.
	upperH := h - deskY - 0.06
	upperY := deskY + 0.06 + upperH*0.50
	upperZ := -d * 0.14
	m.chassis.addBox([3]float64{0, upperY, upperZ}, [3]float64{w * 0.66, upperH * 0.88, d * 0.44})

	// Top armored sensor brow fin with glowing LED array.
	browY := h - 0.06
	m.chassisDark.addBox([3]float64{0, browY, upperZ + d*0.14}, [3]float64{w * 0.72, 0.08, d * 0.36})
	mrdcnAddLEDStrip(m, rng, [3]float64{0, browY, upperZ + d*0.32 + 0.008}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 9, w*0.56)

	// Main canted sci-fi holographic tactical radar scope.
	faceTilt := 20.0 * math.Pi / 180.0
	faceRight := [3]float64{1, 0, 0}
	faceNormal := [3]float64{0, math.Sin(faceTilt), math.Cos(faceTilt)}
	faceUp := [3]float64{0, math.Cos(faceTilt), -math.Sin(faceTilt)}
	scopeR := math.Min(w*0.24, upperH*0.34)
	scopeCenter := [3]float64{0, upperY - 0.02, upperZ + d*0.22 + 0.02}

	m.panel.addOrientedBox(
		mrdcnAdd3(scopeCenter, mrdcnScale3(faceNormal, -0.018)),
		faceRight, faceUp, faceNormal,
		[3]float64{scopeR * 2.50, scopeR * 2.30, 0.045},
	)
	mrdcnAddCircularRadarScope(m, rng, scopeCenter, faceRight, faceUp, faceNormal, scopeR, cfg.hood, cfg.blips, cfg.sweep, true)

	// Dual flanking auxiliary telemetry sub-displays on articulated arms.
	for _, sx := range []float64{-1, 1} {
		yaw := -sx * 24.0 * math.Pi / 180.0
		cy, sy := math.Cos(yaw), math.Sin(yaw)
		sRight := [3]float64{cy, 0, -sy}
		sNormal := [3]float64{sy, 0.15, cy}
		sNormal = mrdcnNorm3(sNormal)
		sUp := mrdcnNorm3(mrdcnCross3(sNormal, sRight))

		armStart := [3]float64{sx * w * 0.32, upperY + 0.02, upperZ + 0.04}
		dispCenter := [3]float64{sx * w * 0.50, upperY + 0.04, upperZ + d*0.20}
		m.metal.addBeam(armStart, mrdcnAdd3(dispCenter, mrdcnScale3(sNormal, -0.03)), 0.032, 0.032)
		m.chassisDark.addOrientedBox(dispCenter, sRight, sUp, sNormal, [3]float64{w * 0.24, upperH * 0.44, 0.032})
		m.screen.addOrientedBox(mrdcnAdd3(dispCenter, mrdcnScale3(sNormal, 0.015)), sRight, sUp, sNormal, [3]float64{w * 0.20, upperH * 0.34, 0.008})
		// Glowing horizontal telemetry waveform bars on auxiliary screens.
		for b := 0; b < 4; b++ {
			by := -upperH*0.11 + float64(b)*upperH*0.07
			bw := w * (0.08 + 0.08*rng.float01())
			bp := mrdcnAdd3(dispCenter, mrdcnAdd3(mrdcnScale3(sNormal, 0.022), mrdcnScale3(sUp, by)))
			m.radarGlow.addOrientedBox(bp, sRight, sUp, sNormal, [3]float64{bw, 0.012, 0.006})
		}
		mrdcnAddLEDStrip(m, rng, mrdcnAdd3(dispCenter, mrdcnAdd3(mrdcnScale3(sNormal, 0.018), mrdcnScale3(sUp, -upperH*0.19))), sRight, sUp, sNormal, 4, w*0.16)
	}

	// Optional armored side capacitor/equipment rack pod with conduit hoses.
	if cfg.rack {
		rackW := math.Max(0.34, w*0.26)
		rackD := d * 0.56
		rackH := h * 0.82
		rackX := w*0.46 + rackW*0.5 + 0.06
		mrdcnAddSideRack(m, rng, [3]float64{rackX, rackH * 0.5, upperZ}, rackW, rackD, rackH, 4)
		// Twin power conduit pipes linking side rack into main chassis.
		for _, yOff := range []float64{0.26, 0.52} {
			m.accent.addCylinder(
				[3]float64{w * 0.28, yOff, upperZ},
				[3]float64{rackX - rackW*0.48, yOff, upperZ},
				0.022, 0.022, 10, true, true,
			)
		}
	}
}

// -----------------------------------------------------------------------------
// Shared Modular Sub-Assemblies
// -----------------------------------------------------------------------------

func mrdcnAddCircularRadarScope(
	m *mrdcnMaterials,
	rng *mrdcnRNG,
	center, right, up, normal [3]float64,
	radius float64,
	withHood bool,
	blips int,
	sweepDeg float64,
	holoStyle bool,
) {
	// Outer CRT bezel housing ring.
	bezelThick := radius * 0.14
	outerR := radius + bezelThick
	m.chassisDark.addTorus(mrdcnAdd3(center, mrdcnScale3(normal, 0.012)), normal, radius+bezelThick*0.45, bezelThick*0.52, 32, 10)

	// Perimeter bezel mounting bolts (8 around the ring).
	for i := 0; i < 8; i++ {
		ang := float64(i)*(2*math.Pi/8.0) + math.Pi/8.0
		dir := mrdcnAdd3(mrdcnScale3(right, math.Cos(ang)), mrdcnScale3(up, math.Sin(ang)))
		bp0 := mrdcnAdd3(center, mrdcnAdd3(mrdcnScale3(dir, outerR*0.98), mrdcnScale3(normal, 0.008)))
		bp1 := mrdcnAdd3(bp0, mrdcnScale3(normal, 0.018))
		m.metal.addCylinder(bp0, bp1, 0.008, 0.008, 6, false, true)
	}

	// Recessed dark CRT glass face.
	scrBack := mrdcnAdd3(center, mrdcnScale3(normal, -0.014))
	scrFront := mrdcnAdd3(center, mrdcnScale3(normal, 0.002))
	m.screen.addCylinder(scrBack, scrFront, radius*0.99, radius*0.99, 32, false, true)

	// Concentric glowing range rings (3 rings).
	glowBase := mrdcnAdd3(center, mrdcnScale3(normal, 0.006))
	ringTube := math.Max(0.0025, radius*0.011)
	for _, frac := range []float64{0.32, 0.62, 0.90} {
		m.radarGlow.addTorus(glowBase, normal, radius*frac, ringTube, 36, 6)
	}

	// Cardinal azimuth crosshairs.
	crossLen := radius * 1.82
	m.radarGlow.addOrientedBox(glowBase, right, up, normal, [3]float64{crossLen, ringTube * 1.4, ringTube * 1.2})
	m.radarGlow.addOrientedBox(glowBase, right, up, normal, [3]float64{ringTube * 1.4, crossLen, ringTube * 1.2})

	// Rotating radar sweep beam + fading sector wedge.
	sweepRad := sweepDeg * math.Pi / 180.0
	sweepDir := mrdcnAdd3(mrdcnScale3(right, math.Sin(sweepRad)), mrdcnScale3(up, math.Cos(sweepRad)))
	sweepEnd := mrdcnAdd3(glowBase, mrdcnScale3(sweepDir, radius*0.92))
	m.radarGlow.addBeam(glowBase, sweepEnd, ringTube*2.4, ringTube*1.8)

	// Trailing sweep phosphor wedge (22 degrees behind sweep angle).
	const wedgeSteps = 4
	wedgeArc := 22.0 * math.Pi / 180.0
	wedgeOrigin := mrdcnAdd3(center, mrdcnScale3(normal, 0.0045))
	for i := 0; i < wedgeSteps; i++ {
		a0 := sweepRad - float64(i)*wedgeArc/float64(wedgeSteps)
		a1 := sweepRad - float64(i+1)*wedgeArc/float64(wedgeSteps)
		rScale := radius * (0.86 - float64(i)*0.08)
		d0 := mrdcnAdd3(mrdcnScale3(right, math.Sin(a0)), mrdcnScale3(up, math.Cos(a0)))
		d1 := mrdcnAdd3(mrdcnScale3(right, math.Sin(a1)), mrdcnScale3(up, math.Cos(a1)))
		p1 := mrdcnAdd3(wedgeOrigin, mrdcnScale3(d0, rScale))
		p2 := mrdcnAdd3(wedgeOrigin, mrdcnScale3(d1, rScale))
		m.radarGlow.addTri(wedgeOrigin, p2, p1, [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 1})
	}

	// Deterministic glowing target blips.
	blipR := math.Max(0.006, radius*0.032)
	for i := 0; i < blips; i++ {
		ang := rng.float01() * 2 * math.Pi
		dist := radius * (0.16 + 0.72*math.Sqrt(rng.float01()))
		offset := mrdcnAdd3(mrdcnScale3(right, math.Cos(ang)*dist), mrdcnScale3(up, math.Sin(ang)*dist))
		bp := mrdcnAdd3(glowBase, offset)
		if holoStyle {
			// Floating holo-blip with short stem.
			elev := 0.018 + 0.028*rng.float01()
			top := mrdcnAdd3(bp, mrdcnScale3(normal, elev))
			m.radarGlow.addCylinder(bp, top, blipR*0.28, blipR*0.28, 6, false, false)
			m.radarGlow.addSphere(top, blipR*1.15, 8, 6)
		} else {
			m.radarGlow.addSphere(mrdcnAdd3(bp, mrdcnScale3(normal, 0.002)), blipR, 8, 6)
		}
	}

	// Sci-fi floating holographic azimuth collar ring in front of the scope.
	if holoStyle {
		m.radarGlow.addTorus(mrdcnAdd3(center, mrdcnScale3(normal, 0.048)), normal, radius*0.98, ringTube*1.5, 32, 6)
	}

	// Anti-glare radar scope hood / shroud.
	if withHood {
		hoodDepth := radius * 0.78
		hoodWall := math.Max(0.012, radius*0.065)
		segs := 28
		if holoStyle {
			segs = 8 // faceted octagonal sci-fi shroud
		}
		mrdcnAddScopeHood(m.chassisDark, center, right, up, normal, radius+bezelThick*0.15, radius+bezelThick*0.15+hoodWall, hoodDepth, segs)
	}
}

func mrdcnAddScopeHood(s *mrdcnSubmesh, center, right, up, normal [3]float64, innerR, outerR, depth float64, segs int) {
	if segs < 6 {
		segs = 6
	}
	// Angled visor cut: top of the hood extends full depth, bottom tapers to ~45% depth.
	ringPt := func(r float64, idx int, front bool) [3]float64 {
		ang := float64(idx%segs) * (2 * math.Pi / float64(segs))
		ca, sa := math.Cos(ang), math.Sin(ang)
		zOff := 0.01
		if front {
			// sa == +1 is top (+up), sa == -1 is bottom (-up).
			zOff = 0.01 + depth*(0.72+0.28*sa)
		}
		return [3]float64{
			center[0] + (right[0]*ca+up[0]*sa)*r + normal[0]*zOff,
			center[1] + (right[1]*ca+up[1]*sa)*r + normal[1]*zOff,
			center[2] + (right[2]*ca+up[2]*sa)*r + normal[2]*zOff,
		}
	}

	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		ob0 := ringPt(outerR, i, false)
		ob1 := ringPt(outerR, i+1, false)
		of1 := ringPt(outerR, i+1, true)
		of0 := ringPt(outerR, i, true)

		ib0 := ringPt(innerR, i, false)
		ib1 := ringPt(innerR, i+1, false)
		if1 := ringPt(innerR, i+1, true)
		if0 := ringPt(innerR, i, true)

		// Outer shell wall.
		s.addQuad(ob0, ob1, of1, of0, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		// Inner shell wall (reversed winding so normals face inward).
		s.addQuad(ib1, ib0, if0, if1, [2]float64{u1, 0}, [2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1})
		// Front rim lip.
		s.addQuad(of0, of1, if1, if0, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		// Back rim lip.
		s.addQuad(ib0, ib1, ob1, ob0, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
	}
}

func mrdcnAddTrackball(m *mrdcnMaterials, center, right, up, fwd [3]float64, ballR float64) {
	// Recessed circular trackball collar housing.
	m.chassisDark.addOrientedBox(
		mrdcnAdd3(center, mrdcnScale3(up, 0.008)),
		right, up, fwd,
		[3]float64{ballR * 3.1, 0.016, ballR * 3.1},
	)
	m.metal.addTorus(mrdcnAdd3(center, mrdcnScale3(up, 0.016)), up, ballR*1.12, ballR*0.16, 20, 6)
	// Smooth trackball sphere seated in collar.
	m.accent.addSphere(mrdcnAdd3(center, mrdcnScale3(up, ballR*0.58)), ballR, 14, 10)
	// Flanking twin selection buttons in front of the trackball.
	for _, sx := range []float64{-1, 1} {
		bp := mrdcnAdd3(center, mrdcnAdd3(mrdcnScale3(right, sx*ballR*0.72), mrdcnAdd3(mrdcnScale3(up, 0.018), mrdcnScale3(fwd, ballR*1.22))))
		m.panel.addOrientedBox(bp, right, up, fwd, [3]float64{ballR * 1.1, 0.012, ballR * 0.55})
	}
}

func mrdcnAddKnob(m *mrdcnMaterials, base, up, right [3]float64, radius, height, angle float64) {
	mid := mrdcnAdd3(base, mrdcnScale3(up, height*0.30))
	top := mrdcnAdd3(base, mrdcnScale3(up, height))
	// Collar flange + fluted knob body + pointer notch.
	m.metal.addCylinder(base, mid, radius*1.18, radius*1.10, 12, false, true)
	m.chassisDark.addCylinder(mid, top, radius, radius*0.92, 12, false, true)
	fwd := mrdcnNorm3(mrdcnCross3(right, up))
	pDir := mrdcnAdd3(mrdcnScale3(right, math.Cos(angle)), mrdcnScale3(fwd, math.Sin(angle)))
	pPos := mrdcnAdd3(top, mrdcnAdd3(mrdcnScale3(pDir, radius*0.42), mrdcnScale3(up, 0.002)))
	pRight := mrdcnNorm3(mrdcnCross3(up, pDir))
	m.accent.addOrientedBox(pPos, pRight, up, pDir, [3]float64{radius * 0.24, 0.005, radius * 0.72})
}

func mrdcnAddToggleBank(m *mrdcnMaterials, rng *mrdcnRNG, center, right, up, fwd [3]float64, count int, span float64) {
	if count < 1 {
		return
	}
	// Recessed mounting bezel plate.
	m.chassisDark.addOrientedBox(mrdcnAdd3(center, mrdcnScale3(up, 0.004)), right, up, fwd, [3]float64{span + 0.03, 0.008, 0.055})
	// Side protective guard bars.
	for _, sx := range []float64{-1, 1} {
		gx := sx * (span*0.5 + 0.010)
		g0 := mrdcnAdd3(center, mrdcnAdd3(mrdcnScale3(right, gx), mrdcnScale3(fwd, -0.022)))
		g1 := mrdcnAdd3(g0, mrdcnScale3(up, 0.024))
		g2 := mrdcnAdd3(center, mrdcnAdd3(mrdcnScale3(right, gx), mrdcnAdd3(mrdcnScale3(fwd, 0.022), mrdcnScale3(up, 0.024))))
		g3 := mrdcnAdd3(center, mrdcnAdd3(mrdcnScale3(right, gx), mrdcnScale3(fwd, 0.022)))
		m.accent.addCylinder(g0, g1, 0.004, 0.004, 6, false, true)
		m.accent.addCylinder(g1, g2, 0.004, 0.004, 6, true, true)
		m.accent.addCylinder(g2, g3, 0.004, 0.004, 6, true, false)
	}
	for i := 0; i < count; i++ {
		t := 0.0
		if count > 1 {
			t = float64(i)/float64(count-1) - 0.5
		}
		p0 := mrdcnAdd3(center, mrdcnAdd3(mrdcnScale3(right, t*span), mrdcnScale3(up, 0.008)))
		// Hex nut base.
		m.metal.addCylinder(p0, mrdcnAdd3(p0, mrdcnScale3(up, 0.008)), 0.008, 0.007, 6, false, true)
		// Toggle bat angled forward or backward based on RNG.
		dirSign := 1.0
		if rng.float01() < 0.5 {
			dirSign = -1.0
		}
		tip := mrdcnAdd3(p0, mrdcnAdd3(mrdcnScale3(up, 0.032), mrdcnScale3(fwd, dirSign*0.014)))
		m.metal.addCylinder(mrdcnAdd3(p0, mrdcnScale3(up, 0.006)), tip, 0.0035, 0.005, 6, false, true)
	}
}

func mrdcnAddKeypad(m *mrdcnMaterials, rng *mrdcnRNG, center, right, up, fwd [3]float64, cols, rows int, width, depth float64) {
	m.chassisDark.addOrientedBox(mrdcnAdd3(center, mrdcnScale3(up, 0.004)), right, up, fwd, [3]float64{width + 0.02, 0.008, depth + 0.02})
	cw := width / float64(cols)
	cd := depth / float64(rows)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			ox := (float64(c)+0.5)*cw - width*0.5
			oz := (float64(r)+0.5)*cd - depth*0.5
			kp := mrdcnAdd3(center, mrdcnAdd3(mrdcnScale3(right, ox), mrdcnAdd3(mrdcnScale3(fwd, oz), mrdcnScale3(up, 0.013))))
			sub := m.panel
			roll := rng.float01()
			if roll < 0.14 {
				sub = m.ledGreen
			} else if roll < 0.22 {
				sub = m.ledAmber
			} else if roll < 0.26 {
				sub = m.ledRed
			}
			sub.addOrientedBox(kp, right, up, fwd, [3]float64{cw * 0.72, 0.012, cd * 0.70})
		}
	}
}

func mrdcnAddLEDStrip(m *mrdcnMaterials, rng *mrdcnRNG, center, right, up, normal [3]float64, count int, span float64) {
	if count < 1 {
		return
	}
	for i := 0; i < count; i++ {
		t := 0.0
		if count > 1 {
			t = float64(i)/float64(count-1) - 0.5
		}
		lp := mrdcnAdd3(center, mrdcnScale3(right, t*span))
		mrdcnAddSingleLED(m, rng, lp, normal, i, count)
	}
}

func mrdcnAddLEDColumn(m *mrdcnMaterials, rng *mrdcnRNG, center, right, up, normal [3]float64, count int, span float64) {
	if count < 1 {
		return
	}
	for i := 0; i < count; i++ {
		t := 0.0
		if count > 1 {
			t = float64(i)/float64(count-1) - 0.5
		}
		lp := mrdcnAdd3(center, mrdcnScale3(up, t*span))
		mrdcnAddSingleLED(m, rng, lp, normal, i, count)
	}
}

func mrdcnAddSingleLED(m *mrdcnMaterials, rng *mrdcnRNG, pos, normal [3]float64, idx, count int) {
	// Bezel ring + glowing LED dome. Guarantee all three LED colors appear across arrays.
	m.metal.addCylinder(pos, mrdcnAdd3(pos, mrdcnScale3(normal, 0.006)), 0.011, 0.010, 8, false, true)
	var sub *mrdcnSubmesh
	switch {
	case idx == 0:
		sub = m.ledGreen
	case idx == count-1 && count >= 3:
		sub = m.ledRed
	case idx == count/2 && count >= 3:
		sub = m.ledAmber
	default:
		r := rng.float01()
		if r < 0.55 {
			sub = m.ledGreen
		} else if r < 0.85 {
			sub = m.ledAmber
		} else {
			sub = m.ledRed
		}
	}
	sub.addSphere(mrdcnAdd3(pos, mrdcnScale3(normal, 0.008)), 0.0075, 8, 6)
}

func mrdcnAddVentLouvers(m *mrdcnMaterials, center, right, up, normal [3]float64, width, height float64, slats int) {
	if slats < 1 {
		return
	}
	// Recessed dark backing plate.
	m.chassisDark.addOrientedBox(center, right, up, normal, [3]float64{width, height, 0.008})
	// Slanted louver slats.
	step := height / float64(slats+1)
	lTilt := 28.0 * math.Pi / 180.0
	lUp := mrdcnNorm3(mrdcnAdd3(mrdcnScale3(up, math.Cos(lTilt)), mrdcnScale3(normal, math.Sin(lTilt))))
	lNorm := mrdcnNorm3(mrdcnAdd3(mrdcnScale3(normal, math.Cos(lTilt)), mrdcnScale3(up, -math.Sin(lTilt))))
	for i := 0; i < slats; i++ {
		oy := -height*0.5 + step*float64(i+1)
		sp := mrdcnAdd3(center, mrdcnAdd3(mrdcnScale3(up, oy), mrdcnScale3(normal, 0.008)))
		m.panel.addOrientedBox(sp, right, lUp, lNorm, [3]float64{width * 0.94, step * 0.48, 0.014})
	}
}

func mrdcnAddHandset(m *mrdcnMaterials, cradlePos [3]float64) {
	// Wall-mounted comms handset cradle on left side of naval console.
	m.chassisDark.addBox(cradlePos, [3]float64{0.035, 0.14, 0.06})
	hx := cradlePos[0] - 0.028
	m.accent.addCylinder([3]float64{hx, cradlePos[1] - 0.08, cradlePos[2]}, [3]float64{hx, cradlePos[1] + 0.08, cradlePos[2]}, 0.014, 0.014, 8, true, true)
	for _, sy := range []float64{-1, 1} {
		ep := [3]float64{hx + 0.012, cradlePos[1] + sy*0.075, cradlePos[2]}
		m.chassisDark.addCylinder([3]float64{hx, ep[1], ep[2]}, [3]float64{ep[0] + 0.018, ep[1], ep[2]}, 0.024, 0.022, 10, true, true)
	}
}

func mrdcnAddSideRack(m *mrdcnMaterials, rng *mrdcnRNG, center [3]float64, w, d, h float64, units int) {
	// Heavy 19-inch style side equipment rack cabinet.
	m.chassis.addBox(center, [3]float64{w, h, d})
	m.chassisDark.addBox([3]float64{center[0], 0.025, center[2]}, [3]float64{w + 0.02, 0.05, d + 0.02})
	// Top cooling cap.
	m.chassisDark.addBox([3]float64{center[0], center[1] + h*0.5 + 0.015, center[2]}, [3]float64{w * 0.96, 0.03, d * 0.96})

	// Stacked modular rack-mount drawers with pull handles and status LEDs.
	frontZ := center[2] + d*0.5 + 0.008
	usableH := h * 0.72
	startY := center[1] + h*0.42
	unitH := usableH / float64(units)
	for i := 0; i < units; i++ {
		uy := startY - (float64(i)+0.5)*unitH
		m.panel.addBox([3]float64{center[0], uy, frontZ}, [3]float64{w * 0.86, unitH * 0.84, 0.016})
		// Twin vertical rack pull handles.
		for _, sx := range []float64{-1, 1} {
			hx := center[0] + sx*w*0.36
			pTop := [3]float64{hx, uy + unitH*0.26, frontZ + 0.024}
			pBot := [3]float64{hx, uy - unitH*0.26, frontZ + 0.024}
			m.metal.addCylinder([3]float64{hx, pTop[1], frontZ + 0.006}, pTop, 0.006, 0.006, 6, false, true)
			m.metal.addCylinder([3]float64{hx, pBot[1], frontZ + 0.006}, pBot, 0.006, 0.006, 6, false, true)
			m.metal.addCylinder(pBot, pTop, 0.006, 0.006, 6, true, true)
		}
		// Status LEDs + rotary dial on each drawer.
		mrdcnAddLEDStrip(m, rng, [3]float64{center[0] - w*0.10, uy + unitH*0.14, frontZ + 0.010}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, 3, w*0.26)
		mrdcnAddKnob(m, [3]float64{center[0] + w*0.18, uy - unitH*0.05, frontZ + 0.008}, [3]float64{0, 0, 1}, [3]float64{1, 0, 0}, 0.014, 0.018, rng.float01()*2*math.Pi)
	}

	// Lower front vent louver bay and outer +X side cooling vents.
	mrdcnAddVentLouvers(m, [3]float64{center[0], center[1] - h*0.36, frontZ + 0.002}, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, w*0.80, h*0.18, 5)
	mrdcnAddVentLouvers(m, [3]float64{center[0] + w*0.5 + 0.004, center[1] + h*0.05, center[2]}, [3]float64{0, 0, -1}, [3]float64{0, 1, 0}, [3]float64{1, 0, 0}, d*0.66, h*0.54, 9)
}

// -----------------------------------------------------------------------------
// Submesh Geometry Helpers
// -----------------------------------------------------------------------------

type mrdcnSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mrdcnSubmesh) addTri(a, b, c [3]float64, uva, uvb, uvc [2]float64) {
	ab := mrdcnSub3(b, a)
	ac := mrdcnSub3(c, a)
	n := mrdcnCross3(ab, ac)
	l := mrdcnLen3(n)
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

func (s *mrdcnSubmesh) addQuad(a, b, c, d [3]float64, uva, uvb, uvc, uvd [2]float64) {
	s.addTri(a, b, c, uva, uvb, uvc)
	s.addTri(a, c, d, uva, uvc, uvd)
}

func (s *mrdcnSubmesh) addBox(center, size [3]float64) {
	s.addOrientedBox(center, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, size)
}

func (s *mrdcnSubmesh) addOrientedBox(center, right, up, fwd, size [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	r := mrdcnNorm3(right)
	u := mrdcnNorm3(up)
	f := mrdcnNorm3(fwd)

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

func (s *mrdcnSubmesh) addBeam(p0, p1 [3]float64, w, h float64) {
	diff := mrdcnSub3(p1, p0)
	length := mrdcnLen3(diff)
	if length < 1e-9 {
		return
	}
	dir := [3]float64{diff[0] / length, diff[1] / length, diff[2] / length}
	u, v := mrdcnOrthoBasis(dir)
	mid := mrdcnLerp3(p0, p1, 0.5)
	s.addOrientedBox(mid, u, dir, v, [3]float64{w, length, h})
}

func (s *mrdcnSubmesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 4 {
		segs = 4
	}
	diff := mrdcnSub3(p1, p0)
	length := mrdcnLen3(diff)
	if length < 1e-9 {
		return
	}
	ax := [3]float64{diff[0] / length, diff[1] / length, diff[2] / length}
	u, v := mrdcnOrthoBasis(ax)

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

func (s *mrdcnSubmesh) addTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	ax := mrdcnNorm3(axis)
	u, v := mrdcnOrthoBasis(ax)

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

func (s *mrdcnSubmesh) addSphere(center [3]float64, radius float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 4 {
		rings = 4
	}
	pt := func(i, j int) [3]float64 {
		phi := float64(j) * math.Pi / float64(rings)
		theta := float64(i%segs) * 2 * math.Pi / float64(segs)
		sp, cp := math.Sin(phi), math.Cos(phi)
		return [3]float64{
			center[0] + radius*sp*math.Cos(theta),
			center[1] + radius*cp,
			center[2] + radius*sp*math.Sin(theta),
		}
	}
	for j := 0; j < rings; j++ {
		v0 := float64(j) / float64(rings)
		v1 := float64(j+1) / float64(rings)
		for i := 0; i < segs; i++ {
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			a := pt(i, j)
			b := pt(i+1, j)
			c := pt(i+1, j+1)
			d := pt(i, j+1)
			if j == 0 {
				s.addTri(a, c, d, [2]float64{u0, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			} else if j == rings-1 {
				s.addTri(a, b, d, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u0, v1})
			} else {
				s.addQuad(a, b, c, d, [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Math, PRNG, and IO Utilities
// -----------------------------------------------------------------------------

func mrdcnAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mrdcnSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mrdcnScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mrdcnLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mrdcnCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mrdcnLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mrdcnNorm3(a [3]float64) [3]float64 {
	l := mrdcnLen3(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mrdcnOrthoBasis(axis [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(axis[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := mrdcnNorm3(mrdcnCross3(ref, axis))
	v := mrdcnNorm3(mrdcnCross3(axis, u))
	return u, v
}

type mrdcnRNG struct {
	state uint64
}

func mrdcnNewRNG(seed int64) *mrdcnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mrdcnRNG{state: s}
}

func (r *mrdcnRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mrdcnRNG) float01() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func mrdcnCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mrdcnCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mrdcnCleanZero(v[0]), mrdcnCleanZero(v[1]), mrdcnCleanZero(v[2])}
}

func mrdcnWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshradarconsole-*.tmp")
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
