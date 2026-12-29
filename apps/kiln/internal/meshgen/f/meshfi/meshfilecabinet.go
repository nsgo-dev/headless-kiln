package meshfi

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

var MeshfilecabinetCommand = &clikit.Command{
	Name:    "meshfilecabinet",
	Summary: "Generate procedural office and archive filing cabinet GLBs with open drawers, hanging folders, label frames, and locks (steel, library, vault)",
	Define:  mflcbDefine,
}

const (
	mflcbDefaultStyle    = "steel"
	mflcbDefaultWidth    = 0.48
	mflcbDefaultDepth    = 0.64
	mflcbDefaultHeight   = 1.32
	mflcbDefaultDrawers  = 4
	mflcbDefaultOpen     = 0.45
	mflcbDefaultMaterial = ""
	mflcbDefaultSeed     = int64(1)

	mflcbMinDrawers = 1
	mflcbMaxDrawers = 6
	mflcbMaxOpen    = 0.85
)

type mflcbOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Drawers  int
	Open     float64
	Material string
	Seed     int64
}

type mflcbReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Material    string     `json:"material"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Drawers     int        `json:"drawers"`
	Open        float64    `json:"open"`
	Seed        int64      `json:"seed"`
	FolderCount int        `json:"folderCount"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mflcbResult struct {
	clikit.Result
	mflcbReport
}

func mflcbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		drawers  int
		openFrac float64
		material string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mflcbDefaultStyle, "cabinet `style`: steel, library, or vault")
	fs.Float64Var(&width, "width", mflcbDefaultWidth, "overall cabinet `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mflcbDefaultDepth, "overall cabinet `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mflcbDefaultHeight, "overall cabinet `height` in meters (> 0)")
	fs.IntVar(&drawers, "drawers", mflcbDefaultDrawers, "number of vertical `drawer` rows (1..6)")
	fs.Float64Var(&openFrac, "open", mflcbDefaultOpen, "pull-out fraction for the open `drawer` (0.0..0.85)")
	fs.StringVar(&material, "material", mflcbDefaultMaterial, "material `preset`: enamel, charcoal, oak, walnut, or armored (empty uses style default)")
	fs.Int64Var(&seed, "seed", mflcbDefaultSeed, "deterministic PRNG `seed` for folder and card tab variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh filecabinet takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh filecabinet needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mflcbValidStyle(style) {
			return clikit.Usagef("-style must be steel, library, or vault, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if drawers < mflcbMinDrawers || drawers > mflcbMaxDrawers {
			return clikit.Usagef("-drawers must be in [%d, %d], got %d", mflcbMinDrawers, mflcbMaxDrawers, drawers)
		}
		if math.IsNaN(openFrac) || math.IsInf(openFrac, 0) || openFrac < 0 || openFrac > mflcbMaxOpen {
			return clikit.Usagef("-open must be finite and in [0, %.2f], got %v", mflcbMaxOpen, openFrac)
		}

		material = strings.ToLower(strings.TrimSpace(material))
		if material != "" && !mflcbValidMaterial(material) {
			return clikit.Usagef("-material must be enamel, charcoal, oak, walnut, or armored, got %q", material)
		}

		opts := mflcbOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Drawers:  drawers,
			Open:     openFrac,
			Material: material,
			Seed:     seed,
		}

		rep, err := mflcbWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mflcbResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshfilecabinet"},
			mflcbReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, width=%.2f, depth=%.2f, height=%.2f, drawers=%d, open=%.2f, folders=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Drawers, rep.Open, rep.FolderCount, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mflcbValidStyle(s string) bool {
	switch s {
	case "steel", "library", "vault":
		return true
	default:
		return false
	}
}

func mflcbValidMaterial(m string) bool {
	switch m {
	case "enamel", "charcoal", "oak", "walnut", "armored":
		return true
	default:
		return false
	}
}

func mflcbDefaultMaterialForStyle(style string) string {
	switch style {
	case "library":
		return "oak"
	case "vault":
		return "armored"
	default:
		return "enamel"
	}
}

type mflcbNormalizedOpts struct {
	style    string
	material string
	width    float64
	depth    float64
	height   float64
	drawers  int
	open     float64
	seed     int64
}

func mflcbNormalizeOptions(opts mflcbOptions) (mflcbNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mflcbDefaultStyle
	}
	if !mflcbValidStyle(style) {
		return mflcbNormalizedOpts{}, fmt.Errorf("gen mesh filecabinet: unsupported style %q", opts.Style)
	}

	mat := strings.ToLower(strings.TrimSpace(opts.Material))
	if mat == "" {
		mat = mflcbDefaultMaterialForStyle(style)
	}
	if !mflcbValidMaterial(mat) {
		return mflcbNormalizedOpts{}, fmt.Errorf("gen mesh filecabinet: unsupported material %q", opts.Material)
	}

	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width <= 0 {
		return mflcbNormalizedOpts{}, fmt.Errorf("gen mesh filecabinet: width must be finite and > 0, got %v", opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth <= 0 {
		return mflcbNormalizedOpts{}, fmt.Errorf("gen mesh filecabinet: depth must be finite and > 0, got %v", opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height <= 0 {
		return mflcbNormalizedOpts{}, fmt.Errorf("gen mesh filecabinet: height must be finite and > 0, got %v", opts.Height)
	}
	if opts.Drawers < mflcbMinDrawers || opts.Drawers > mflcbMaxDrawers {
		return mflcbNormalizedOpts{}, fmt.Errorf("gen mesh filecabinet: drawers must be in [%d, %d], got %d", mflcbMinDrawers, mflcbMaxDrawers, opts.Drawers)
	}
	if math.IsNaN(opts.Open) || math.IsInf(opts.Open, 0) || opts.Open < 0 || opts.Open > mflcbMaxOpen {
		return mflcbNormalizedOpts{}, fmt.Errorf("gen mesh filecabinet: open must be finite and in [0, %.2f], got %v", mflcbMaxOpen, opts.Open)
	}

	return mflcbNormalizedOpts{
		style:    style,
		material: mat,
		width:    opts.Width,
		depth:    opts.Depth,
		height:   opts.Height,
		drawers:  opts.Drawers,
		open:     opts.Open,
		seed:     opts.Seed,
	}, nil
}

type mflcbMaterials struct {
	body     *mflcbSubmesh
	bodyTrim *mflcbSubmesh
	hardware *mflcbSubmesh
	label    *mflcbSubmesh
	folder   *mflcbSubmesh
	tab      *mflcbSubmesh
	accent   *mflcbSubmesh
	display  *mflcbSubmesh
}

type mflcbPalette struct {
	bodyColor    [3]float64
	bodyRough    float32
	bodyMetal    float32
	trimColor    [3]float64
	trimRough    float32
	trimMetal    float32
	hwColor      [3]float64
	hwRough      float32
	hwMetal      float32
	labelColor   [3]float64
	labelRough   float32
	folderColor  [3]float64
	folderRough  float32
	tabColor     [3]float64
	tabRough     float32
	accentColor  [3]float64
	accentRough  float32
	accentMetal  float32
	displayColor [3]float64
	displayRough float32
	displayMetal float32
}

func mflcbSelectPalette(style, material string) mflcbPalette {
	p := mflcbPalette{
		bodyColor:    [3]float64{0.56, 0.59, 0.57}, // classic putty/sage office steel enamel
		bodyRough:    0.38,
		bodyMetal:    0.58,
		trimColor:    [3]float64{0.34, 0.36, 0.35}, // darker enamel interior & toe-kick
		trimRough:    0.46,
		trimMetal:    0.52,
		hwColor:      [3]float64{0.82, 0.84, 0.86}, // polished chrome pulls & label frames
		hwRough:      0.18,
		hwMetal:      0.94,
		labelColor:   [3]float64{0.93, 0.91, 0.86}, // crisp matte index card paper
		labelRough:   0.86,
		folderColor:  [3]float64{0.83, 0.72, 0.48}, // warm manila file folder stock
		folderRough:  0.82,
		tabColor:     [3]float64{0.18, 0.50, 0.56}, // teal office folder tabs
		tabRough:     0.64,
		accentColor:  [3]float64{0.09, 0.095, 0.10}, // black rubber feet & recessed wells
		accentRough:  0.82,
		accentMetal:  0.06,
		displayColor: [3]float64{0.10, 0.78, 0.54}, // biometric OLED emerald readout
		displayRough: 0.14,
		displayMetal: 0.05,
	}

	switch material {
	case "enamel":
		// Keep default office enamel + chrome.
	case "charcoal":
		p.bodyColor = [3]float64{0.19, 0.21, 0.23}
		p.bodyRough = 0.42
		p.bodyMetal = 0.64
		p.trimColor = [3]float64{0.12, 0.13, 0.15}
		p.trimRough = 0.50
		p.trimMetal = 0.58
		p.hwColor = [3]float64{0.76, 0.78, 0.80}
		p.hwRough = 0.24
		p.hwMetal = 0.90
		p.tabColor = [3]float64{0.82, 0.44, 0.12} // amber tabs
	case "oak":
		p.bodyColor = [3]float64{0.46, 0.30, 0.15} // vintage honey quarter-sawn oak
		p.bodyRough = 0.54
		p.bodyMetal = 0.02
		p.trimColor = [3]float64{0.34, 0.21, 0.10} // darker stained oak moldings & drawer boxes
		p.trimRough = 0.60
		p.trimMetal = 0.02
		p.hwColor = [3]float64{0.74, 0.56, 0.22} // antique brushed brass cup pulls & frames
		p.hwRough = 0.28
		p.hwMetal = 0.90
		p.labelColor = [3]float64{0.91, 0.86, 0.74} // aged ivory catalog cards
		p.folderColor = [3]float64{0.78, 0.66, 0.44}
		p.tabColor = [3]float64{0.62, 0.18, 0.14} // burgundy archive divider tabs
	case "walnut":
		p.bodyColor = [3]float64{0.24, 0.15, 0.09} // rich dark walnut
		p.bodyRough = 0.48
		p.bodyMetal = 0.02
		p.trimColor = [3]float64{0.16, 0.10, 0.06}
		p.trimRough = 0.56
		p.trimMetal = 0.02
		p.hwColor = [3]float64{0.68, 0.49, 0.20} // burnished bronze-brass hardware
		p.hwRough = 0.32
		p.hwMetal = 0.88
		p.labelColor = [3]float64{0.90, 0.85, 0.73}
		p.folderColor = [3]float64{0.76, 0.64, 0.43}
		p.tabColor = [3]float64{0.20, 0.42, 0.28} // library green tabs
	case "armored":
		p.bodyColor = [3]float64{0.22, 0.24, 0.26} // gunmetal ballistic steel
		p.bodyRough = 0.44
		p.bodyMetal = 0.80
		p.trimColor = [3]float64{0.13, 0.14, 0.16} // dark armor gussets & anchor base
		p.trimRough = 0.52
		p.trimMetal = 0.74
		p.hwColor = [3]float64{0.68, 0.71, 0.74} // machined stainless/titanium bars & bolts
		p.hwRough = 0.26
		p.hwMetal = 0.92
		p.labelColor = [3]float64{0.89, 0.88, 0.84}
		p.folderColor = [3]float64{0.76, 0.64, 0.42}
		p.tabColor = [3]float64{0.78, 0.14, 0.12} // classified crimson tabs
		p.displayColor = [3]float64{0.12, 0.82, 0.62}
	}

	if style == "vault" && material != "armored" {
		p.tabColor = [3]float64{0.78, 0.14, 0.12}
	}
	return p
}

func mflcbBuild(opts mflcbOptions) (*scenemodel.Built, mflcbReport, error) {
	cfg, err := mflcbNormalizeOptions(opts)
	if err != nil {
		return nil, mflcbReport{}, err
	}

	mats := &mflcbMaterials{
		body:     &mflcbSubmesh{},
		bodyTrim: &mflcbSubmesh{},
		hardware: &mflcbSubmesh{},
		label:    &mflcbSubmesh{},
		folder:   &mflcbSubmesh{},
		tab:      &mflcbSubmesh{},
		accent:   &mflcbSubmesh{},
		display:  &mflcbSubmesh{},
	}
	rng := mflcbNewRNG(cfg.seed)

	folderCount := 0
	switch cfg.style {
	case "steel":
		folderCount = mflcbBuildSteel(cfg, rng, mats)
	case "library":
		folderCount = mflcbBuildLibrary(cfg, rng, mats)
	case "vault":
		folderCount = mflcbBuildVault(cfg, rng, mats)
	}

	allSubs := []*mflcbSubmesh{
		mats.body,
		mats.bodyTrim,
		mats.hardware,
		mats.label,
		mats.folder,
		mats.tab,
		mats.accent,
		mats.display,
	}

	// Ground cleanly onto Y = 0.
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

	pal := mflcbSelectPalette(cfg.style, cfg.material)

	type mflcbMatSpec struct {
		name  string
		mesh  *mflcbSubmesh
		color [3]float64
		rough float32
		metal float32
	}

	specs := []mflcbMatSpec{
		{name: "filecabinet_body_" + cfg.material, mesh: mats.body, color: pal.bodyColor, rough: pal.bodyRough, metal: pal.bodyMetal},
		{name: "filecabinet_trim_" + cfg.material, mesh: mats.bodyTrim, color: pal.trimColor, rough: pal.trimRough, metal: pal.trimMetal},
		{name: "filecabinet_hardware", mesh: mats.hardware, color: pal.hwColor, rough: pal.hwRough, metal: pal.hwMetal},
		{name: "filecabinet_label", mesh: mats.label, color: pal.labelColor, rough: pal.labelRough, metal: 0.0},
		{name: "filecabinet_folder", mesh: mats.folder, color: pal.folderColor, rough: pal.folderRough, metal: 0.0},
		{name: "filecabinet_tab", mesh: mats.tab, color: pal.tabColor, rough: pal.tabRough, metal: 0.02},
		{name: "filecabinet_accent", mesh: mats.accent, color: pal.accentColor, rough: pal.accentRough, metal: pal.accentMetal},
		{name: "filecabinet_display", mesh: mats.display, color: pal.displayColor, rough: pal.displayRough, metal: pal.displayMetal},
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
				X: float32(s.color[0]),
				Y: float32(s.color[1]),
				Z: float32(s.color[2]),
				W: 1.0,
			},
			Roughness: s.rough,
			Metallic:  s.metal,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   s.mesh.indices,
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material:   mat,
		})
		matNames = append(matNames, s.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("filecabinet")
	if err := root.AddChild(node); err != nil {
		return nil, mflcbReport{}, fmt.Errorf("gen mesh filecabinet: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"filecabinet": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "filecabinet",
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

	rep := mflcbReport{
		Style:       cfg.style,
		Material:    cfg.material,
		Width:       cfg.width,
		Depth:       cfg.depth,
		Height:      cfg.height,
		Drawers:     cfg.drawers,
		Open:        cfg.open,
		Seed:        cfg.seed,
		FolderCount: folderCount,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mflcbCleanVec3(bMin),
		BoundsMax:   mflcbCleanVec3(bMax),
	}
	return built, rep, nil
}

func mflcbWriteGLB(outPath string, opts mflcbOptions) (mflcbReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mflcbReport{}, errors.New("gen mesh filecabinet: output path is required")
	}

	built, rep, err := mflcbBuild(opts)
	if err != nil {
		return mflcbReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mflcbReport{}, fmt.Errorf("gen mesh filecabinet: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mflcbReport{}, fmt.Errorf("gen mesh filecabinet: mkdir: %w", err)
	}
	if err := mflcbWriteFileAtomic(outPath, glbBytes); err != nil {
		return mflcbReport{}, fmt.Errorf("gen mesh filecabinet: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Steel 4-Drawer Office Filing Cabinet
// -----------------------------------------------------------------------------

func mflcbBuildSteel(cfg mflcbNormalizedOpts, rng *mflcbRNG, mats *mflcbMaterials) int {
	w, d, h := cfg.width, cfg.depth, cfg.height
	hw, hd := w*0.5, d*0.5

	footH := math.Min(0.014, h*0.02)
	plinthH := math.Min(0.048, h*0.06)
	wallT := math.Min(0.018, w*0.045)
	topT := math.Min(0.022, h*0.03)
	headerH := math.Min(0.038, h*0.05)

	// Four rubber leveling feet.
	footR := math.Min(0.016, w*0.04)
	footInsetX := hw - wallT - footR*1.4
	footInsetZ := hd - wallT - footR*1.4
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * footInsetX
			fz := sz * footInsetZ
			mflcbAddCylinder(mats.accent, mflcbV(fx, 0, fz), mflcbV(fx, footH, fz), footR, footR*0.92, 10, true)
		}
	}

	// Recessed toe-kick plinth.
	plinthY0 := footH
	plinthY1 := plinthY0 + plinthH
	mflcbAddBox(mats.bodyTrim, -hw+wallT*0.4, plinthY0, -hd+wallT*0.4, hw-wallT*0.4, plinthY1, hd-wallT*1.6)

	// Carcass shell: left, right, back, bottom floor, top cap, and top-front header bezel.
	bodyY0 := plinthY1
	bodyY1 := h
	mflcbAddBox(mats.body, -hw, bodyY0, -hd, -hw+wallT, bodyY1, hd)             // left side wall
	mflcbAddBox(mats.body, hw-wallT, bodyY0, -hd, hw, bodyY1, hd)               // right side wall
	mflcbAddBox(mats.body, -hw+wallT, bodyY0, -hd, hw-wallT, bodyY1, -hd+wallT) // back wall
	mflcbAddBox(mats.bodyTrim, -hw+wallT, bodyY0, -hd+wallT, hw-wallT, bodyY0+wallT, hd-wallT*0.5)
	mflcbAddBox(mats.body, -hw, bodyY1-topT, -hd, hw, bodyY1, hd) // top cap
	// Slight crown bevel lip on top edge.
	mflcbAddBox(mats.bodyTrim, -hw+wallT*0.5, bodyY1-topT-0.004, -hd+wallT*0.5, hw-wallT*0.5, bodyY1-topT, hd-wallT*0.5)

	// Top front lock header rail.
	headerY0 := bodyY1 - topT - headerH
	headerY1 := bodyY1 - topT
	mflcbAddBox(mats.body, -hw+wallT, headerY0, hd-wallT*1.4, hw-wallT, headerY1, hd)

	// Rear stamped stiffening ribs on back panel.
	ribCount := 3
	for i := 0; i < ribCount; i++ {
		ry := bodyY0 + (bodyY1-bodyY0)*float64(i+1)/float64(ribCount+1)
		mflcbAddBox(mats.bodyTrim, -hw*0.72, ry-0.007, -hd-0.003, hw*0.72, ry+0.007, -hd)
	}

	// Central plunger key lock mounted on upper-right of header bezel.
	lockX := hw - wallT - math.Min(0.042, w*0.11)
	lockY := (headerY0 + headerY1) * 0.5
	mflcbAddKeyLock(mats, lockX, lockY, hd, math.Min(0.013, headerH*0.36))

	// Drawer bays.
	bayY0 := bodyY0 + wallT
	bayY1 := headerY0
	bayH := bayY1 - bayY0
	gap := math.Min(0.006, bayH*0.025/float64(cfg.drawers))
	dividerH := math.Min(0.008, bayH*0.02)
	slotH := (bayH - float64(cfg.drawers-1)*dividerH) / float64(cfg.drawers)

	openIdx := mflcbChooseOpenDrawer(cfg.drawers)
	folderCount := 0

	for i := 0; i < cfg.drawers; i++ {
		sy0 := bayY0 + float64(i)*(slotH+dividerH)
		sy1 := sy0 + slotH

		// Horizontal steel cross-rail divider above each drawer except the top.
		if i < cfg.drawers-1 {
			mflcbAddBox(mats.bodyTrim, -hw+wallT, sy1, hd-wallT*2.2, hw-wallT, sy1+dividerH, hd-wallT*0.4)
		}

		pullZ := 0.0
		if cfg.open > 0 && i == openIdx {
			pullZ = cfg.open * d * 0.72
		}

		frontX0 := -hw + wallT + gap
		frontX1 := hw - wallT - gap
		frontY0 := sy0 + gap*0.6
		frontY1 := sy1 - gap*0.6
		frontT := math.Min(0.018, d*0.032)
		frontZ0 := hd - frontT + pullZ
		frontZ1 := hd + 0.004 + pullZ

		// Drawer front face with subtle proud inset panel.
		mflcbAddBox(mats.body, frontX0, frontY0, frontZ0, frontX1, frontY1, frontZ1)
		insetPad := math.Min(0.007, (frontX1-frontX0)*0.025)
		mflcbAddBox(mats.body, frontX0+insetPad, frontY0+insetPad, frontZ1, frontX1-insetPad, frontY1-insetPad, frontZ1+0.004)

		// Chrome label frame and white index card (upper center of drawer front).
		drwW := frontX1 - frontX0
		drwH := frontY1 - frontY0
		lblW := math.Min(0.095, drwW*0.32)
		lblH := math.Min(0.048, drwH*0.24)
		lblY := frontY0 + drwH*0.72
		mflcbAddLabelFrame(mats, 0, lblY, frontZ1+0.004, lblW, lblH, 0.005)

		// Chrome D-pull handle + thumb release latch (middle-upper of drawer front).
		hdlW := math.Min(0.115, drwW*0.36)
		hdlY := frontY0 + drwH*0.44
		mflcbAddDPullHandle(mats, 0, hdlY, frontZ1+0.004, hdlW, math.Min(0.022, drwH*0.11), 0.024)

		// Open drawer interior box, telescopic rails, and hanging manila folders.
		if pullZ > 0.005 {
			boxW := (frontX1 - frontX0) - 0.020
			boxH := drwH * 0.78
			boxD := math.Min(d-wallT*2.5, d*0.86)
			boxY0 := frontY0 + 0.004
			boxY1 := boxY0 + boxH
			boxZ1 := frontZ0
			boxZ0 := boxZ1 - boxD
			boxWall := 0.007

			// Drawer interior box (bottom, left, right, back).
			mflcbAddBox(mats.bodyTrim, -boxW*0.5, boxY0, boxZ0, boxW*0.5, boxY0+boxWall, boxZ1)
			mflcbAddBox(mats.bodyTrim, -boxW*0.5, boxY0, boxZ0, -boxW*0.5+boxWall, boxY1, boxZ1)
			mflcbAddBox(mats.bodyTrim, boxW*0.5-boxWall, boxY0, boxZ0, boxW*0.5, boxY1, boxZ1)
			mflcbAddBox(mats.bodyTrim, -boxW*0.5+boxWall, boxY0+boxWall, boxZ0, boxW*0.5-boxWall, boxY1, boxZ0+boxWall)

			// Telescopic ball-bearing side slide rails.
			railY := boxY0 + boxH*0.52
			railH := math.Min(0.024, boxH*0.14)
			railZ0 := -hd + wallT*1.5
			railZ1 := boxZ1 - 0.01
			for _, sx := range []float64{-1, 1} {
				rxOuter := sx * (hw - wallT - 0.003)
				rxInner := sx * (boxW*0.5 + 0.002)
				xMin, xMax := math.Min(rxOuter, rxInner), math.Max(rxOuter, rxInner)
				mflcbAddBox(mats.hardware, xMin, railY-railH*0.5, railZ0, xMax, railY+railH*0.5, railZ1)
			}

			// Hanging file support rails on top inner edges.
			for _, sx := range []float64{-1, 1} {
				rx := sx * (boxW*0.5 - boxWall - 0.003)
				mflcbAddBox(mats.hardware, rx-0.003, boxY1-0.004, boxZ0+0.01, rx+0.003, boxY1+0.004, boxZ1-0.01)
			}

			// Hanging manila folders, document sheets, and staggered tabs.
			folderCount += mflcbAddHangingFolders(mats, rng, boxW-boxWall*2-0.008, boxY0+boxWall, boxY1, boxZ0+0.025, boxZ1-0.02, false)
		}
	}

	return folderCount
}

// -----------------------------------------------------------------------------
// Style 2: Vintage Oak Library Card Catalog Cabinet
// -----------------------------------------------------------------------------

func mflcbBuildLibrary(cfg mflcbNormalizedOpts, rng *mflcbRNG, mats *mflcbMaterials) int {
	w, d, h := cfg.width, cfg.depth, cfg.height
	hw, hd := w*0.5, d*0.5

	// Proportions: lower turned-leg stand (~28% height) + card catalog chest (~66%) + molded crown (~6%).
	legH := math.Min(0.38, h*0.28)
	crownH := math.Min(0.065, h*0.06)
	wallT := math.Min(0.022, w*0.05)

	// Four tapered turned oak legs with brass ferrules & floor pads.
	legTopR := math.Min(0.024, w*0.055)
	legBotR := legTopR * 0.62
	ferruleH := math.Min(0.045, legH*0.16)
	padH := 0.006
	legOffX := hw - legTopR*1.5
	legOffZ := hd - legTopR*1.5

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * legOffX
			lz := sz * legOffZ
			mflcbAddCylinder(mats.accent, mflcbV(lx, 0, lz), mflcbV(lx, padH, lz), legBotR*0.95, legBotR*0.95, 10, true)
			mflcbAddCylinder(mats.hardware, mflcbV(lx, padH, lz), mflcbV(lx, padH+ferruleH, lz), legBotR, legBotR*1.08, 12, true)
			mflcbAddCylinder(mats.body, mflcbV(lx, padH+ferruleH, lz), mflcbV(lx, legH, lz), legBotR*1.08, legTopR, 12, true)
		}
	}

	// Lower H-stretcher rails bracing the legs.
	stretcherY := legH * 0.34
	stretcherT := math.Min(0.024, legTopR*1.1)
	mflcbAddBox(mats.bodyTrim, -legOffX, stretcherY, -legOffZ-stretcherT*0.5, -legOffX+stretcherT, stretcherY+stretcherT, legOffZ+stretcherT*0.5)
	mflcbAddBox(mats.bodyTrim, legOffX-stretcherT, stretcherY, -legOffZ-stretcherT*0.5, legOffX, stretcherY+stretcherT, legOffZ+stretcherT*0.5)
	mflcbAddBox(mats.bodyTrim, -legOffX, stretcherY, -stretcherT*0.5, legOffX, stretcherY+stretcherT, stretcherT*0.5)

	// Apron base plinth supporting the catalog chest.
	apronH := math.Min(0.055, legH*0.22)
	chestY0 := legH
	mflcbAddBox(mats.bodyTrim, -hw+wallT*0.3, chestY0-apronH, -hd+wallT*0.3, hw-wallT*0.3, chestY0, hd-wallT*0.3)

	// Pull-out oak reference shelf tucked just above the apron.
	refShelfH := math.Min(0.026, h*0.024)
	refShelfY0 := chestY0
	refShelfY1 := chestY0 + refShelfH
	refPull := 0.0
	if cfg.open > 0.25 {
		refPull = math.Min(0.10, d*0.18*cfg.open)
	}
	mflcbAddBox(mats.body, -hw+wallT, refShelfY0, -hd+wallT, hw-wallT, refShelfY1, hd+0.005+refPull)
	// Brass reference-shelf pull knob.
	mflcbAddCylinder(mats.hardware, mflcbV(0, (refShelfY0+refShelfY1)*0.5, hd+0.005+refPull), mflcbV(0, (refShelfY0+refShelfY1)*0.5, hd+0.022+refPull), 0.007, 0.010, 10, true)

	// Main oak chest carcass.
	chestY1 := h - crownH
	mflcbAddBox(mats.body, -hw, chestY0, -hd, -hw+wallT, chestY1, hd)             // left wall
	mflcbAddBox(mats.body, hw-wallT, chestY0, -hd, hw, chestY1, hd)               // right wall
	mflcbAddBox(mats.body, -hw+wallT, chestY0, -hd, hw-wallT, chestY1, -hd+wallT) // back wall
	mflcbAddBox(mats.body, -hw, chestY1-wallT, -hd, hw, chestY1, hd)              // top deck

	// Raised side wainscot panels on left & right walls.
	panelPadY := (chestY1 - chestY0) * 0.10
	panelPadZ := d * 0.12
	mflcbAddBox(mats.bodyTrim, -hw-0.006, chestY0+panelPadY, -hd+panelPadZ, -hw, chestY1-panelPadY, hd-panelPadZ)
	mflcbAddBox(mats.bodyTrim, hw, chestY0+panelPadY, -hd+panelPadZ, hw+0.006, chestY1-panelPadY, hd-panelPadZ)

	// Multi-stepped molded oak cornice crown.
	mflcbAddBox(mats.bodyTrim, -hw-0.010, chestY1, -hd-0.008, hw+0.010, chestY1+crownH*0.42, hd+0.012)
	mflcbAddBox(mats.body, -hw-0.022, chestY1+crownH*0.42, -hd-0.016, hw+0.022, h, hd+0.024)

	// Card catalog grid: 3 columns (or 2 if narrow) x cfg.drawers rows.
	cols := 3
	if w < 0.40 {
		cols = 2
	}
	gridY0 := refShelfY1 + 0.012
	gridY1 := chestY1 - wallT - 0.008
	gridX0 := -hw + wallT + 0.006
	gridX1 := hw - wallT - 0.006

	mullion := math.Min(0.010, w*0.02)
	cellW := (gridX1 - gridX0 - float64(cols-1)*mullion) / float64(cols)
	cellH := (gridY1 - gridY0 - float64(cfg.drawers-1)*mullion) / float64(cfg.drawers)

	// Vertical mullions.
	for c := 1; c < cols; c++ {
		mx := gridX0 + float64(c)*cellW + float64(c-1)*mullion
		mflcbAddBox(mats.bodyTrim, mx, gridY0, hd-wallT*2.2, mx+mullion, gridY1, hd-0.002)
	}
	// Horizontal dividers.
	for r := 1; r < cfg.drawers; r++ {
		my := gridY0 + float64(r)*cellH + float64(r-1)*mullion
		mflcbAddBox(mats.bodyTrim, gridX0, my, hd-wallT*2.2, gridX1, my+mullion, hd-0.002)
	}

	openRow := mflcbChooseOpenDrawer(cfg.drawers)
	openCol := cols / 2
	folderCount := 0

	for r := 0; r < cfg.drawers; r++ {
		cy0 := gridY0 + float64(r)*(cellH+mullion)
		cy1 := cy0 + cellH
		for c := 0; c < cols; c++ {
			cx0 := gridX0 + float64(c)*(cellW+mullion)
			cx1 := cx0 + cellW
			cx := (cx0 + cx1) * 0.5

			pullZ := 0.0
			if cfg.open > 0 && r == openRow && c == openCol {
				pullZ = cfg.open * d * 0.68
			}

			pad := 0.003
			fx0, fx1 := cx0+pad, cx1-pad
			fy0, fy1 := cy0+pad, cy1-pad
			frontT := math.Min(0.018, d*0.032)
			fz0 := hd - frontT + pullZ
			fz1 := hd + 0.005 + pullZ

			// Beveled oak catalog drawer front.
			mflcbAddBox(mats.body, fx0, fy0, fz0, fx1, fy1, fz1)
			mflcbAddBox(mats.body, fx0+0.004, fy0+0.004, fz1, fx1-0.004, fy1-0.004, fz1+0.003)

			dw := fx1 - fx0
			dh := fy1 - fy0

			// Vintage brass card-label frame (upper half).
			lblW := math.Min(0.072, dw*0.64)
			lblH := math.Min(0.036, dh*0.30)
			lblY := fy0 + dh*0.68
			mflcbAddLabelFrame(mats, cx, lblY, fz1+0.003, lblW, lblH, 0.004)

			// Vintage brass cup pull (lower-middle).
			pullW := math.Min(0.056, dw*0.48)
			pullH := math.Min(0.022, dh*0.20)
			pullY := fy0 + dh*0.36
			mflcbAddCupPull(mats, cx, pullY, fz1+0.003, pullW, pullH, 0.015)

			// Brass locking-rod knob below the cup pull.
			knobY := fy0 + dh*0.14
			mflcbAddCylinder(mats.hardware, mflcbV(cx, knobY, fz1+0.003), mflcbV(cx, knobY, fz1+0.013), 0.005, 0.0065, 8, true)

			// Open catalog drawer: wooden box, central brass rod, index cards, and divider tabs.
			if pullZ > 0.005 {
				boxW := dw - 0.008
				boxH := dh * 0.76
				boxD := math.Min(d-wallT*2.5, d*0.82)
				by0 := fy0 + 0.003
				by1 := by0 + boxH
				bz1 := fz0
				bz0 := bz1 - boxD
				bw := 0.006

				mflcbAddBox(mats.bodyTrim, cx-boxW*0.5, by0, bz0, cx+boxW*0.5, by0+bw, bz1)
				mflcbAddBox(mats.bodyTrim, cx-boxW*0.5, by0, bz0, cx-boxW*0.5+bw, by1, bz1)
				mflcbAddBox(mats.bodyTrim, cx+boxW*0.5-bw, by0, bz0, cx+boxW*0.5, by1, bz1)
				mflcbAddBox(mats.bodyTrim, cx-boxW*0.5+bw, by0+bw, bz0, cx+boxW*0.5-bw, by1, bz0+bw)

				// Central brass catalog rod.
				mflcbAddCylinder(mats.hardware, mflcbV(cx, by0+bw+0.008, bz0+bw), mflcbV(cx, by0+bw+0.008, bz1), 0.0025, 0.0025, 6, true)

				// Stacked index cards & tabbed archive dividers.
				folderCount += mflcbAddCatalogCards(mats, rng, cx, boxW-bw*2-0.006, by0+bw, by1, bz0+0.02, bz1-0.018)
			}
		}
	}

	return folderCount
}

// -----------------------------------------------------------------------------
// Style 3: Classified Vault Biometric File Cabinet
// -----------------------------------------------------------------------------

func mflcbBuildVault(cfg mflcbNormalizedOpts, rng *mflcbRNG, mats *mflcbMaterials) int {
	w, d, h := cfg.width, cfg.depth, cfg.height
	hw, hd := w*0.5, d*0.5

	baseH := math.Min(0.042, h*0.045)
	wallT := math.Min(0.028, w*0.065)
	topT := math.Min(0.032, h*0.038)
	headerH := math.Min(0.095, h*0.10)

	// Heavy steel anchor baseplate with corner hex bolts.
	baseOver := 0.016
	mflcbAddBox(mats.bodyTrim, -hw-baseOver, 0, -hd-baseOver, hw+baseOver, baseH, hd+baseOver)
	boltR := 0.009
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * (hw + baseOver*0.45)
			bz := sz * (hd + baseOver*0.45)
			mflcbAddCylinder(mats.hardware, mflcbV(bx, baseH, bz), mflcbV(bx, baseH+0.010, bz), boltR, boltR, 6, true)
		}
	}

	// Armored carcass shell.
	bodyY0 := baseH
	bodyY1 := h
	mflcbAddBox(mats.body, -hw, bodyY0, -hd, -hw+wallT, bodyY1, hd)             // left armor wall
	mflcbAddBox(mats.body, hw-wallT, bodyY0, -hd, hw, bodyY1, hd)               // right armor wall
	mflcbAddBox(mats.body, -hw+wallT, bodyY0, -hd, hw-wallT, bodyY1, -hd+wallT) // back armor wall
	mflcbAddBox(mats.bodyTrim, -hw+wallT, bodyY0, -hd+wallT, hw-wallT, bodyY0+wallT, hd-wallT*0.4)
	mflcbAddBox(mats.body, -hw, bodyY1-topT, -hd, hw, bodyY1, hd) // heavy top armor slab

	// Vertical chamfered corner armor gussets with bolts.
	gussetW := math.Min(0.022, w*0.045)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			gx := sx * (hw - gussetW*0.3)
			gz := sz * (hd - gussetW*0.3)
			mflcbAddBox(mats.bodyTrim, gx-gussetW*0.5, bodyY0, gz-gussetW*0.5, gx+gussetW*0.5, bodyY1, gz+gussetW*0.5)
			for _, f := range []float64{0.18, 0.50, 0.82} {
				by := bodyY0 + (bodyY1-bodyY0)*f
				mflcbAddCylinder(mats.hardware,
					mflcbV(sx*hw, by, gz),
					mflcbV(sx*(hw+0.008), by, gz),
					0.0055, 0.0055, 6, true)
			}
		}
	}

	// Top front biometric security header.
	headerY0 := bodyY1 - topT - headerH
	headerY1 := bodyY1 - topT
	mflcbAddBox(mats.bodyTrim, -hw+wallT, headerY0, hd-wallT*1.6, hw-wallT, headerY1, hd+0.006)

	// Biometric keypad + OLED status screen + fingerprint scanner pad on header.
	mflcbAddBiometricConsole(mats, 0, (headerY0+headerY1)*0.5, hd+0.006, math.Min(0.24, (w-wallT*2)*0.76), headerH*0.82)

	// Vertical armored steel locking bar along right front edge.
	barX := hw - wallT*0.45
	if cfg.open > 0 {
		// Swung slightly outward to the right to clear the open drawer.
		barX = hw + 0.016
	}
	barW := 0.022
	barD := 0.016
	mflcbAddBox(mats.hardware, barX-barW*0.5, bodyY0+0.04, hd+0.012, barX+barW*0.5, headerY1-0.01, hd+0.012+barD)
	// Locking bar guide staples & upper bolt-lock housing.
	for _, f := range []float64{0.15, 0.85} {
		sy := bodyY0 + (headerY0-bodyY0)*f
		mflcbAddBox(mats.bodyTrim, hw-wallT*0.8, sy-0.016, hd-0.004, hw+0.008, sy+0.016, hd+0.022)
	}
	// Heavy mechanical backup key lock cylinder beside biometric unit.
	mflcbAddKeyLock(mats, hw-wallT-0.030, (headerY0+headerY1)*0.5, hd+0.006, 0.012)

	// Armored drawer bays.
	bayY0 := bodyY0 + wallT
	bayY1 := headerY0 - 0.006
	bayH := bayY1 - bayY0
	dividerH := math.Min(0.012, bayH*0.025)
	slotH := (bayH - float64(cfg.drawers-1)*dividerH) / float64(cfg.drawers)

	openIdx := mflcbChooseOpenDrawer(cfg.drawers)
	folderCount := 0

	for i := 0; i < cfg.drawers; i++ {
		sy0 := bayY0 + float64(i)*(slotH+dividerH)
		sy1 := sy0 + slotH

		if i < cfg.drawers-1 {
			mflcbAddBox(mats.bodyTrim, -hw+wallT, sy1, hd-wallT*2.0, hw-wallT, sy1+dividerH, hd-0.002)
		}

		pullZ := 0.0
		if cfg.open > 0 && i == openIdx {
			pullZ = cfg.open * d * 0.70
		}

		gap := 0.006
		fx0 := -hw + wallT + gap
		fx1 := hw - wallT - gap
		fy0 := sy0 + gap*0.6
		fy1 := sy1 - gap*0.6
		frontT := math.Min(0.024, d*0.04)
		fz0 := hd - frontT + pullZ
		fz1 := hd + 0.006 + pullZ

		// Thick armored drawer door with stepped reinforcement plate.
		mflcbAddBox(mats.bodyTrim, fx0, fy0, fz0, fx1, fy1, fz1)
		pad := math.Min(0.012, (fx1-fx0)*0.035)
		mflcbAddBox(mats.body, fx0+pad, fy0+pad, fz1, fx1-pad, fy1-pad, fz1+0.008)

		dw := fx1 - fx0
		dh := fy1 - fy0

		// Armored riveted label frame + classification stripe.
		lblW := math.Min(0.11, dw*0.36)
		lblH := math.Min(0.046, dh*0.24)
		lblY := fy0 + dh*0.72
		mflcbAddLabelFrame(mats, 0, lblY, fz1+0.008, lblW, lblH, 0.005)
		// Red classified accent strip along top of card.
		mflcbAddBox(mats.tab, -lblW*0.42, lblY+lblH*0.22, fz1+0.011, lblW*0.42, lblY+lblH*0.36, fz1+0.013)

		// Heavy cylindrical brushed-steel bar pull handle.
		hdlW := math.Min(0.15, dw*0.46)
		hdlY := fy0 + dh*0.40
		mflcbAddBarHandle(mats, 0, hdlY, fz1+0.008, hdlW, 0.026, 0.008)

		// Open vault drawer with dual-stage industrial rails & classified hanging folders.
		if pullZ > 0.005 {
			boxW := dw - 0.024
			boxH := dh * 0.78
			boxD := math.Min(d-wallT*2.4, d*0.84)
			by0 := fy0 + 0.005
			by1 := by0 + boxH
			bz1 := fz0
			bz0 := bz1 - boxD
			bw := 0.010

			mflcbAddBox(mats.bodyTrim, -boxW*0.5, by0, bz0, boxW*0.5, by0+bw, bz1)
			mflcbAddBox(mats.bodyTrim, -boxW*0.5, by0, bz0, -boxW*0.5+bw, by1, bz1)
			mflcbAddBox(mats.bodyTrim, boxW*0.5-bw, by0, bz0, boxW*0.5, by1, bz1)
			mflcbAddBox(mats.bodyTrim, -boxW*0.5+bw, by0+bw, bz0, boxW*0.5-bw, by1, bz0+bw)

			// Dual-stage heavy slide rails.
			railZ0 := -hd + wallT*1.5
			railZ1 := bz1 - 0.01
			for _, sx := range []float64{-1, 1} {
				rxOuter := sx * (hw - wallT - 0.004)
				rxInner := sx * (boxW*0.5 + 0.002)
				xMin, xMax := math.Min(rxOuter, rxInner), math.Max(rxOuter, rxInner)
				for _, rf := range []float64{0.32, 0.68} {
					ry := by0 + boxH*rf
					mflcbAddBox(mats.hardware, xMin, ry-0.010, railZ0, xMax, ry+0.010, railZ1)
				}
			}

			// Hanging folder rails.
			for _, sx := range []float64{-1, 1} {
				rx := sx * (boxW*0.5 - bw - 0.003)
				mflcbAddBox(mats.hardware, rx-0.0035, by1-0.004, bz0+0.012, rx+0.0035, by1+0.004, bz1-0.012)
			}

			folderCount += mflcbAddHangingFolders(mats, rng, boxW-bw*2-0.010, by0+bw, by1, bz0+0.025, bz1-0.02, true)
		}
	}

	return folderCount
}

// -----------------------------------------------------------------------------
// Shared Cabinet Hardware, Locks, Biometric Console & Folder/Card Builders
// -----------------------------------------------------------------------------

func mflcbChooseOpenDrawer(drawers int) int {
	if drawers >= 2 {
		return drawers - 2 // second drawer from top
	}
	return 0
}

func mflcbAddLabelFrame(mats *mflcbMaterials, cx, cy, zFront, w, h, depth float64) {
	border := math.Min(0.0045, math.Min(w, h)*0.16)
	hw, hh := w*0.5, h*0.5
	// Four raised frame bars (top, bottom, left, right).
	mflcbAddBox(mats.hardware, cx-hw, cy+hh-border, zFront, cx+hw, cy+hh, zFront+depth)
	mflcbAddBox(mats.hardware, cx-hw, cy-hh, zFront, cx+hw, cy-hh+border, zFront+depth)
	mflcbAddBox(mats.hardware, cx-hw, cy-hh+border, zFront, cx-hw+border, cy+hh-border, zFront+depth)
	mflcbAddBox(mats.hardware, cx+hw-border, cy-hh+border, zFront, cx+hw, cy+hh-border, zFront+depth)
	// Paper index card recessed inside the frame.
	mflcbAddBox(mats.label, cx-hw+border*0.85, cy-hh+border*0.85, zFront, cx+hw-border*0.85, cy+hh-border*0.85, zFront+depth*0.42)
}

func mflcbAddDPullHandle(mats *mflcbMaterials, cx, cy, zFront, w, h, depth float64) {
	hw := w * 0.5
	hh := h * 0.5
	barT := math.Min(0.008, h*0.40)
	// Dark recessed finger well behind handle.
	mflcbAddBox(mats.accent, cx-hw*0.92, cy-hh*0.95, zFront, cx+hw*0.92, cy+hh*0.95, zFront+0.002)
	// Left & right standoff posts.
	postW := barT * 1.15
	mflcbAddBox(mats.hardware, cx-hw, cy-barT*0.5, zFront, cx-hw+postW, cy+barT*0.5, zFront+depth)
	mflcbAddBox(mats.hardware, cx+hw-postW, cy-barT*0.5, zFront, cx+hw, cy+barT*0.5, zFront+depth)
	// Front grip bar.
	mflcbAddBox(mats.hardware, cx-hw, cy-barT*0.6, zFront+depth-barT, cx+hw, cy+barT*0.6, zFront+depth)
	// Thumb-release latch lever to the right of the handle.
	mflcbAddBox(mats.hardware, cx+hw+0.006, cy-barT*0.45, zFront, cx+hw+0.015, cy+barT*0.45, zFront+depth*0.55)
}

func mflcbAddCupPull(mats *mflcbMaterials, cx, cy, zFront, w, h, depth float64) {
	hw, hh := w*0.5, h*0.5
	// Curved vintage brass cup hood approximated with layered beveled profile.
	mflcbAddBox(mats.hardware, cx-hw, cy+hh*0.2, zFront, cx+hw, cy+hh, zFront+depth*0.45)
	mflcbAddBox(mats.hardware, cx-hw*0.88, cy-hh*0.5, zFront, cx+hw*0.88, cy+hh*0.4, zFront+depth)
	mflcbAddBox(mats.hardware, cx-hw*0.72, cy-hh, zFront+depth*0.55, cx+hw*0.72, cy-hh*0.4, zFront+depth)
	// Recessed dark shadow underneath the cup hood.
	mflcbAddBox(mats.accent, cx-hw*0.68, cy-hh*0.85, zFront, cx+hw*0.68, cy+hh*0.15, zFront+depth*0.45)
}

func mflcbAddBarHandle(mats *mflcbMaterials, cx, cy, zFront, w, depth, radius float64) {
	hw := w * 0.5
	// Standoff cylindrical posts.
	for _, sx := range []float64{-1, 1} {
		px := cx + sx*(hw-radius*1.8)
		mflcbAddCylinder(mats.hardware, mflcbV(px, cy, zFront), mflcbV(px, cy, zFront+depth), radius*0.85, radius*0.85, 10, true)
	}
	// Horizontal heavy bar.
	mflcbAddCylinder(mats.hardware, mflcbV(cx-hw, cy, zFront+depth), mflcbV(cx+hw, cy, zFront+depth), radius, radius, 12, true)
}

func mflcbAddKeyLock(mats *mflcbMaterials, cx, cy, zFront, radius float64) {
	// Outer chrome escutcheon collar.
	mflcbAddCylinder(mats.hardware, mflcbV(cx, cy, zFront), mflcbV(cx, cy, zFront+0.005), radius, radius*0.94, 14, true)
	// Inner plunger lock barrel.
	mflcbAddCylinder(mats.hardware, mflcbV(cx, cy, zFront+0.005), mflcbV(cx, cy, zFront+0.011), radius*0.68, radius*0.65, 12, true)
	// Dark vertical keyhole slot.
	mflcbAddBox(mats.accent, cx-radius*0.12, cy-radius*0.42, zFront+0.010, cx+radius*0.12, cy+radius*0.42, zFront+0.0125)
}

func mflcbAddBiometricConsole(mats *mflcbMaterials, cx, cy, zFront, w, h float64) {
	hw, hh := w*0.5, h*0.5
	depth := 0.020
	// Armored dark console bezel housing.
	mflcbAddBox(mats.accent, cx-hw, cy-hh, zFront, cx+hw, cy+hh, zFront+depth)
	// Machined metallic outer trim lip.
	trim := 0.004
	mflcbAddBox(mats.hardware, cx-hw-trim, cy-hh-trim, zFront, cx+hw+trim, cy-hh, zFront+depth*0.7)
	mflcbAddBox(mats.hardware, cx-hw-trim, cy+hh, zFront, cx+hw+trim, cy+hh+trim, zFront+depth*0.7)

	// Left section: OLED status screen + LED indicators.
	scrX0 := cx - hw + 0.010
	scrX1 := cx - hw + w*0.36
	mflcbAddBox(mats.display, scrX0, cy-hh*0.45, zFront+depth-0.002, scrX1, cy+hh*0.55, zFront+depth+0.002)
	// Status LED bar below screen.
	mflcbAddBox(mats.tab, scrX0, cy-hh*0.75, zFront+depth-0.001, scrX0+(scrX1-scrX0)*0.45, cy-hh*0.58, zFront+depth+0.003)

	// Center section: 3x4 tactile numeric keypad buttons.
	kpX0 := cx - w*0.09
	kpX1 := cx + w*0.21
	kpY0 := cy - hh*0.74
	kpY1 := cy + hh*0.74
	cols, rows := 3, 4
	kw := (kpX1 - kpX0) / float64(cols)
	kh := (kpY1 - kpY0) / float64(rows)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			kx0 := kpX0 + float64(c)*kw + kw*0.16
			kx1 := kpX0 + float64(c+1)*kw - kw*0.16
			ky0 := kpY0 + float64(r)*kh + kh*0.16
			ky1 := kpY0 + float64(r+1)*kh - kh*0.16
			mflcbAddBox(mats.hardware, kx0, ky0, zFront+depth, kx1, ky1, zFront+depth+0.004)
		}
	}

	// Right section: illuminated biometric fingerprint scanner pad.
	fpX0 := cx + w*0.26
	fpX1 := cx + hw - 0.010
	mflcbAddBox(mats.hardware, fpX0-0.003, cy-hh*0.62, zFront+depth, fpX1+0.003, cy+hh*0.62, zFront+depth+0.003)
	mflcbAddBox(mats.display, fpX0, cy-hh*0.50, zFront+depth+0.002, fpX1, cy+hh*0.50, zFront+depth+0.005)
}

func mflcbAddHangingFolders(mats *mflcbMaterials, rng *mflcbRNG, innerW, yFloor, yRail, zMin, zMax float64, classified bool) int {
	spanZ := zMax - zMin
	if spanZ <= 0.04 || innerW <= 0.08 {
		return 0
	}
	count := int(math.Floor(spanZ / 0.032))
	if count < 5 {
		count = 5
	}
	if count > 14 {
		count = 14
	}

	folderH := (yRail - yFloor) * 0.90
	folderW := innerW * 0.94
	step := spanZ / float64(count+1)

	for i := 0; i < count; i++ {
		fz := zMin + step*float64(i+1) + (rng.Float64()-0.5)*step*0.22
		tilt := (rng.Float64() - 0.5) * 0.09 // gentle natural folder lean
		cy := yFloor + folderH*0.52 + (rng.Float64()-0.5)*0.004

		ux := mflcbV(1, 0, 0)
		uy := mflcbNorm(mflcbV(0, math.Cos(tilt), math.Sin(tilt)))
		uz := mflcbNorm(mflcbV(0, -math.Sin(tilt), math.Cos(tilt)))

		// Manila folder sleeve (front & back leaves).
		mflcbAddOrientedBox(mats.folder, mflcbV(0, cy, fz), ux, uy, uz, folderW*0.5, folderH*0.5, 0.0055)

		// Metal hanger bar resting on the side rails.
		mflcbAddBox(mats.hardware, -innerW*0.5-0.006, yRail-0.002, fz-0.002, innerW*0.5+0.006, yRail+0.004, fz+0.002)

		// White document sheets peeking slightly above the folder crease.
		sheetW := folderW * (0.86 + rng.Float64()*0.06)
		sheetH := folderH * (0.93 + rng.Float64()*0.05)
		mflcbAddOrientedBox(mats.label, mflcbV((rng.Float64()-0.5)*0.008, cy+0.006, fz+0.001), ux, uy, uz, sheetW*0.5, sheetH*0.5, 0.0028)

		// Staggered top index tab alternating left / center / right.
		lane := (i + rng.Intn(3)) % 3
		tabX := (float64(lane) - 1.0) * (folderW * 0.28)
		tabW := math.Min(0.068, folderW*0.24)
		tabH := 0.017
		tabPos := mflcbAdd(mflcbV(tabX, cy, fz), mflcbScale(uy, folderH*0.5+tabH*0.42))
		targetSub := mats.tab
		if !classified && i%3 == 0 {
			targetSub = mats.folder
		}
		mflcbAddOrientedBox(targetSub, tabPos, ux, uy, uz, tabW*0.5, tabH*0.5, 0.0032)
	}
	return count
}

func mflcbAddCatalogCards(mats *mflcbMaterials, rng *mflcbRNG, cx, innerW, yFloor, yTop, zMin, zMax float64) int {
	spanZ := zMax - zMin
	if spanZ <= 0.03 || innerW <= 0.03 {
		return 0
	}
	count := int(math.Floor(spanZ / 0.022))
	if count < 4 {
		count = 4
	}
	if count > 12 {
		count = 12
	}

	cardH := (yTop - yFloor) * 0.86
	cardW := innerW * 0.92
	step := spanZ / float64(count+1)

	for i := 0; i < count; i++ {
		cz := zMin + step*float64(i+1) + (rng.Float64()-0.5)*step*0.18
		tilt := -0.06 + (rng.Float64()-0.5)*0.06
		cy := yFloor + cardH*0.52

		ux := mflcbV(1, 0, 0)
		uy := mflcbNorm(mflcbV(0, math.Cos(tilt), math.Sin(tilt)))
		uz := mflcbNorm(mflcbV(0, -math.Sin(tilt), math.Cos(tilt)))

		// Stacked ivory catalog card block.
		mflcbAddOrientedBox(mats.label, mflcbV(cx, cy, cz), ux, uy, uz, cardW*0.5, cardH*0.5, 0.0045)

		// Periodic manila divider card with protruding tab.
		if i%2 == 0 {
			mflcbAddOrientedBox(mats.folder, mflcbV(cx, cy+0.003, cz-0.005), ux, uy, uz, cardW*0.5, cardH*0.52, 0.002)
			lane := (i/2 + rng.Intn(3)) % 3
			tabX := cx + (float64(lane)-1.0)*(cardW*0.26)
			tabW := math.Min(0.032, cardW*0.30)
			tabH := 0.012
			tabPos := mflcbAdd(mflcbV(tabX, cy+0.003, cz-0.005), mflcbScale(uy, cardH*0.52+tabH*0.4))
			mflcbAddOrientedBox(mats.tab, tabPos, ux, uy, uz, tabW*0.5, tabH*0.5, 0.0022)
		}
	}
	return count
}

// -----------------------------------------------------------------------------
// Low-Level Vector & Procedural Mesh Primitives
// -----------------------------------------------------------------------------

type mflcbVec3 struct {
	x, y, z float64
}

func mflcbV(x, y, z float64) mflcbVec3 {
	return mflcbVec3{x: x, y: y, z: z}
}

func mflcbAdd(a, b mflcbVec3) mflcbVec3 {
	return mflcbVec3{x: a.x + b.x, y: a.y + b.y, z: a.z + b.z}
}

func mflcbSub(a, b mflcbVec3) mflcbVec3 {
	return mflcbVec3{x: a.x - b.x, y: a.y - b.y, z: a.z - b.z}
}

func mflcbScale(v mflcbVec3, s float64) mflcbVec3 {
	return mflcbVec3{x: v.x * s, y: v.y * s, z: v.z * s}
}

func mflcbCross(a, b mflcbVec3) mflcbVec3 {
	return mflcbVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mflcbLen(v mflcbVec3) float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func mflcbNorm(v mflcbVec3) mflcbVec3 {
	l := mflcbLen(v)
	if l < 1e-12 {
		return mflcbV(0, 1, 0)
	}
	return mflcbV(v.x/l, v.y/l, v.z/l)
}

type mflcbSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mflcbSubmesh) addVertex(p, n mflcbVec3, u, v float64) uint32 {
	nn := mflcbNorm(n)
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *mflcbSubmesh) addQuad(p0, p1, p2, p3, n mflcbVec3, uScale, vScale float64) {
	i0 := s.addVertex(p0, n, 0, 0)
	i1 := s.addVertex(p1, n, uScale, 0)
	i2 := s.addVertex(p2, n, uScale, vScale)
	i3 := s.addVertex(p3, n, 0, vScale)
	s.indices = append(s.indices, i0, i1, i2, i0, i2, i3)
}

func mflcbAddBox(sub *mflcbSubmesh, minX, minY, minZ, maxX, maxY, maxZ float64) {
	if maxX <= minX || maxY <= minY || maxZ <= minZ {
		return
	}
	dx, dy, dz := maxX-minX, maxY-minY, maxZ-minZ
	// +Z front
	sub.addQuad(mflcbV(minX, minY, maxZ), mflcbV(maxX, minY, maxZ), mflcbV(maxX, maxY, maxZ), mflcbV(minX, maxY, maxZ), mflcbV(0, 0, 1), dx, dy)
	// -Z back
	sub.addQuad(mflcbV(maxX, minY, minZ), mflcbV(minX, minY, minZ), mflcbV(minX, maxY, minZ), mflcbV(maxX, maxY, minZ), mflcbV(0, 0, -1), dx, dy)
	// +X right
	sub.addQuad(mflcbV(maxX, minY, maxZ), mflcbV(maxX, minY, minZ), mflcbV(maxX, maxY, minZ), mflcbV(maxX, maxY, maxZ), mflcbV(1, 0, 0), dz, dy)
	// -X left
	sub.addQuad(mflcbV(minX, minY, minZ), mflcbV(minX, minY, maxZ), mflcbV(minX, maxY, maxZ), mflcbV(minX, maxY, minZ), mflcbV(-1, 0, 0), dz, dy)
	// +Y top
	sub.addQuad(mflcbV(minX, maxY, maxZ), mflcbV(maxX, maxY, maxZ), mflcbV(maxX, maxY, minZ), mflcbV(minX, maxY, minZ), mflcbV(0, 1, 0), dx, dz)
	// -Y bottom
	sub.addQuad(mflcbV(minX, minY, minZ), mflcbV(maxX, minY, minZ), mflcbV(maxX, minY, maxZ), mflcbV(minX, minY, maxZ), mflcbV(0, -1, 0), dx, dz)
}

func mflcbAddOrientedBox(sub *mflcbSubmesh, center, ux, uy, uz mflcbVec3, hx, hy, hz float64) {
	if hx <= 0 || hy <= 0 || hz <= 0 {
		return
	}
	ex := mflcbScale(ux, hx)
	ey := mflcbScale(uy, hy)
	ez := mflcbScale(uz, hz)
	pt := func(sx, sy, sz float64) mflcbVec3 {
		return mflcbAdd(center, mflcbAdd(mflcbScale(ex, sx), mflcbAdd(mflcbScale(ey, sy), mflcbScale(ez, sz))))
	}
	dx, dy, dz := hx*2, hy*2, hz*2
	sub.addQuad(pt(-1, -1, 1), pt(1, -1, 1), pt(1, 1, 1), pt(-1, 1, 1), uz, dx, dy)
	sub.addQuad(pt(1, -1, -1), pt(-1, -1, -1), pt(-1, 1, -1), pt(1, 1, -1), mflcbScale(uz, -1), dx, dy)
	sub.addQuad(pt(1, -1, 1), pt(1, -1, -1), pt(1, 1, -1), pt(1, 1, 1), ux, dz, dy)
	sub.addQuad(pt(-1, -1, -1), pt(-1, -1, 1), pt(-1, 1, 1), pt(-1, 1, -1), mflcbScale(ux, -1), dz, dy)
	sub.addQuad(pt(-1, 1, 1), pt(1, 1, 1), pt(1, 1, -1), pt(-1, 1, -1), uy, dx, dz)
	sub.addQuad(pt(-1, -1, -1), pt(1, -1, -1), pt(1, -1, 1), pt(-1, -1, 1), mflcbScale(uy, -1), dx, dz)
}

func mflcbAddCylinder(sub *mflcbSubmesh, a, b mflcbVec3, r0, r1 float64, segs int, capEnds bool) {
	if segs < 3 {
		segs = 3
	}
	diff := mflcbSub(b, a)
	length := mflcbLen(diff)
	if length < 1e-9 || (r0 <= 1e-9 && r1 <= 1e-9) {
		return
	}
	ax := mflcbScale(diff, 1.0/length)
	ref := mflcbV(0, 1, 0)
	if math.Abs(ax.y) > 0.9 {
		ref = mflcbV(1, 0, 0)
	}
	u := mflcbNorm(mflcbCross(ref, ax))
	v := mflcbNorm(mflcbCross(ax, u))

	slope := (r0 - r1) / length
	bot := make([]uint32, segs+1)
	top := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		ang := float64(i) / float64(segs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mflcbAdd(mflcbScale(u, ca), mflcbScale(v, sa))
		n := mflcbNorm(mflcbAdd(radial, mflcbScale(ax, slope)))
		uu := float64(i) / float64(segs)
		bot[i] = sub.addVertex(mflcbAdd(a, mflcbScale(radial, r0)), n, uu, 0)
		top[i] = sub.addVertex(mflcbAdd(b, mflcbScale(radial, r1)), n, uu, length)
	}
	for i := 0; i < segs; i++ {
		sub.indices = append(sub.indices, bot[i], bot[i+1], top[i+1], bot[i], top[i+1], top[i])
	}

	if capEnds {
		if r0 > 1e-6 {
			nBot := mflcbScale(ax, -1)
			cIdx := sub.addVertex(a, nBot, 0.5, 0.5)
			capV := make([]uint32, segs)
			for i := 0; i < segs; i++ {
				ang := float64(i) / float64(segs) * 2.0 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				p := mflcbAdd(a, mflcbAdd(mflcbScale(u, ca*r0), mflcbScale(v, sa*r0)))
				capV[i] = sub.addVertex(p, nBot, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				next := (i + 1) % segs
				sub.indices = append(sub.indices, cIdx, capV[next], capV[i])
			}
		}
		if r1 > 1e-6 {
			cIdx := sub.addVertex(b, ax, 0.5, 0.5)
			capV := make([]uint32, segs)
			for i := 0; i < segs; i++ {
				ang := float64(i) / float64(segs) * 2.0 * math.Pi
				ca, sa := math.Cos(ang), math.Sin(ang)
				p := mflcbAdd(b, mflcbAdd(mflcbScale(u, ca*r1), mflcbScale(v, sa*r1)))
				capV[i] = sub.addVertex(p, ax, 0.5+0.5*ca, 0.5+0.5*sa)
			}
			for i := 0; i < segs; i++ {
				next := (i + 1) % segs
				sub.indices = append(sub.indices, cIdx, capV[i], capV[next])
			}
		}
	}
}

// -----------------------------------------------------------------------------
// Deterministic PRNG & File Utilities
// -----------------------------------------------------------------------------

type mflcbRNG struct {
	state uint64
}

func mflcbNewRNG(seed int64) *mflcbRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	return &mflcbRNG{state: s}
}

func (r *mflcbRNG) Uint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mflcbRNG) Float64() float64 {
	return float64(r.Uint64()>>11) / (1 << 53)
}

func (r *mflcbRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.Uint64() % uint64(n))
}

func mflcbCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mflcbWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshfilecabinet-*.tmp")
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
