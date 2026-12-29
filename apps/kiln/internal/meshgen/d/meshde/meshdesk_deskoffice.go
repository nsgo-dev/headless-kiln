package meshde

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

// mdskoCommand builds the executive-office, standing and detective styles of kiln gen mesh desk, the models kiln gen mesh deskoffice made before it was merged into desk.
var mdskoCommand = &clikit.Command{
	Name:   "meshdesk",
	Define: mdskoDefine,
}

const (
	mdskoDefaultStyle   = "executive"
	mdskoDefaultDrawers = 3
	mdskoDefaultSeed    = int64(1)
	mdskoMinDrawers     = 1
	mdskoMaxDrawers     = 4
	mdskoMaxWidth       = 4.0
	mdskoMaxDepth       = 3.0
	mdskoMaxHeight      = 2.0
)

type mdskoOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Drawers  int
	Material string
	Lamp     bool
	LampSet  bool
	Clutter  bool
	Seed     int64
}

type mdskoReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Drawers   int        `json:"drawers"`
	Lamp      bool       `json:"lamp"`
	Clutter   bool       `json:"clutter"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mdskoResult struct {
	clikit.Result
	mdskoReport
}

func mdskoDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		drawers  int
		material string
		lamp     bool
		clutter  bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mdskoDefaultStyle, "desk `style`: executive, standing, or detective")
	fs.Float64Var(&width, "width", 0, "desk `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "desk `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "desk surface `height` in meters (0 uses style default)")
	fs.IntVar(&drawers, "drawer-count", mdskoDefaultDrawers, "pedestal `drawers` per side for executive/detective (1..4)")
	fs.StringVar(&material, "material", "", "material `preset`: mahogany, walnut, oak, modern-white, or noir-steel (default depends on style)")
	fs.BoolVar(&lamp, "lamp", true, "include banker or desk lamp (defaults to false for standing)")
	fs.BoolVar(&clutter, "clutter", true, "include desktop clutter props (books, folders, phone, mug, keyboard/mouse)")
	fs.Int64Var(&seed, "seed", mdskoDefaultSeed, "deterministic PRNG `seed` for subtle prop placement variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh desk takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh desk needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mdskoValidStyle(style) {
			return clikit.Usagef("-style must be executive, standing, or detective, got %q", style)
		}
		if err := mdskoValidateDim("-width", width, mdskoMaxWidth); err != nil {
			return err
		}
		if err := mdskoValidateDim("-depth", depth, mdskoMaxDepth); err != nil {
			return err
		}
		if err := mdskoValidateDim("-height", height, mdskoMaxHeight); err != nil {
			return err
		}
		if drawers < mdskoMinDrawers || drawers > mdskoMaxDrawers {
			return clikit.Usagef("-drawer-count must be in [%d, %d], got %d", mdskoMinDrawers, mdskoMaxDrawers, drawers)
		}
		material = strings.ToLower(strings.TrimSpace(material))
		if material != "" && !mdskoValidMaterial(material) {
			return clikit.Usagef("-material must be mahogany, walnut, oak, modern-white, or noir-steel, got %q", material)
		}

		lampSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "lamp" {
				lampSet = true
			}
		})

		opts := mdskoOptions{
			Style:    style,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Drawers:  drawers,
			Material: material,
			Lamp:     lamp,
			LampSet:  lampSet,
			Clutter:  clutter,
			Seed:     seed,
		}

		rep, err := mdskoWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mdskoResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshdesk"},
			mdskoReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mdskoValidStyle(style string) bool {
	switch style {
	case "executive", "standing", "detective":
		return true
	default:
		return false
	}
}

func mdskoValidMaterial(mat string) bool {
	switch mat {
	case "mahogany", "walnut", "oak", "modern-white", "noir-steel":
		return true
	default:
		return false
	}
}

func mdskoValidateDim(name string, v, maxVal float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > maxVal {
		return clikit.Usagef("%s must be 0 (default) or in (0, %v], got %v", name, maxVal, v)
	}
	return nil
}

type mdskoNormalizedOpts struct {
	style    string
	material string
	width    float64
	depth    float64
	height   float64
	drawers  int
	lamp     bool
	clutter  bool
	seed     int64
}

func mdskoStyleDefaults(style string) (w, d, h float64, mat string, defaultLamp bool) {
	switch style {
	case "standing":
		return 1.60, 0.78, 1.06, "modern-white", false
	case "detective":
		return 1.52, 0.80, 0.76, "noir-steel", true
	default: // executive
		return 1.82, 0.90, 0.77, "mahogany", true
	}
}

func mdskoNormalizeOptions(opts mdskoOptions) (mdskoNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mdskoDefaultStyle
	}
	if !mdskoValidStyle(style) {
		return mdskoNormalizedOpts{}, fmt.Errorf("gen mesh desk: unsupported style %q", opts.Style)
	}

	defW, defD, defH, defMat, defLamp := mdskoStyleDefaults(style)
	w, d, h := opts.Width, opts.Depth, opts.Height
	if math.IsNaN(w) || math.IsInf(w, 0) || w < 0 || w > mdskoMaxWidth {
		return mdskoNormalizedOpts{}, fmt.Errorf("gen mesh desk: invalid width %v", opts.Width)
	}
	if math.IsNaN(d) || math.IsInf(d, 0) || d < 0 || d > mdskoMaxDepth {
		return mdskoNormalizedOpts{}, fmt.Errorf("gen mesh desk: invalid depth %v", opts.Depth)
	}
	if math.IsNaN(h) || math.IsInf(h, 0) || h < 0 || h > mdskoMaxHeight {
		return mdskoNormalizedOpts{}, fmt.Errorf("gen mesh desk: invalid height %v", opts.Height)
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

	drawers := opts.Drawers
	if drawers == 0 {
		drawers = mdskoDefaultDrawers
	}
	if drawers < mdskoMinDrawers || drawers > mdskoMaxDrawers {
		return mdskoNormalizedOpts{}, fmt.Errorf("gen mesh desk: drawers must be in [%d, %d], got %d", mdskoMinDrawers, mdskoMaxDrawers, drawers)
	}

	mat := strings.ToLower(strings.TrimSpace(opts.Material))
	if mat == "" {
		mat = defMat
	}
	if !mdskoValidMaterial(mat) {
		return mdskoNormalizedOpts{}, fmt.Errorf("gen mesh desk: unsupported material %q", opts.Material)
	}

	lamp := defLamp
	if opts.LampSet {
		lamp = opts.Lamp
	}

	return mdskoNormalizedOpts{
		style:    style,
		material: mat,
		width:    w,
		depth:    d,
		height:   h,
		drawers:  drawers,
		lamp:     lamp,
		clutter:  opts.Clutter,
		seed:     opts.Seed,
	}, nil
}

type mdskoMaterials struct {
	woodTop   *mdskoSubmesh
	body      *mdskoSubmesh
	hardware  *mdskoSubmesh
	frame     *mdskoSubmesh
	leather   *mdskoSubmesh
	lampShade *mdskoSubmesh
	screen    *mdskoSubmesh
	paper     *mdskoSubmesh
	accent    *mdskoSubmesh
}

type mdskoMatSpec struct {
	name  string
	mesh  *mdskoSubmesh
	color [3]float32
	rough float32
	metal float32
}

func mdskoPalette(preset string, mats *mdskoMaterials) []mdskoMatSpec {
	// Default mahogany palette.
	topCol := [3]float32{0.26, 0.09, 0.06}
	topRough, topMetal := float32(0.32), float32(0.02)

	bodyCol := [3]float32{0.21, 0.075, 0.05}
	bodyRough, bodyMetal := float32(0.38), float32(0.02)

	hwCol := [3]float32{0.78, 0.62, 0.24} // antique brass
	hwRough, hwMetal := float32(0.28), float32(0.92)

	frameCol := [3]float32{0.10, 0.105, 0.115}
	frameRough, frameMetal := float32(0.46), float32(0.75)

	leatherCol := [3]float32{0.07, 0.19, 0.11} // classic green leather inlay
	leatherRough := float32(0.54)

	shadeCol := [3]float32{0.08, 0.44, 0.22} // emerald glass banker shade
	shadeRough := float32(0.18)

	screenCol := [3]float32{0.05, 0.07, 0.10}
	paperCol := [3]float32{0.85, 0.80, 0.67}
	accentCol := [3]float32{0.58, 0.14, 0.12}

	switch preset {
	case "walnut":
		topCol = [3]float32{0.24, 0.15, 0.09}
		bodyCol = [3]float32{0.19, 0.12, 0.07}
		leatherCol = [3]float32{0.16, 0.09, 0.06}
	case "oak":
		topCol = [3]float32{0.56, 0.40, 0.22}
		bodyCol = [3]float32{0.48, 0.34, 0.18}
		hwCol = [3]float32{0.68, 0.56, 0.28}
		leatherCol = [3]float32{0.34, 0.19, 0.10}
	case "modern-white":
		topCol = [3]float32{0.87, 0.87, 0.85}
		topRough = 0.44
		bodyCol = [3]float32{0.16, 0.17, 0.19}
		bodyRough, bodyMetal = 0.50, 0.72
		hwCol = [3]float32{0.78, 0.80, 0.83} // brushed chrome
		hwRough, hwMetal = 0.22, 0.94
		leatherCol = [3]float32{0.18, 0.19, 0.21} // dark felt desk mat
		leatherRough = 0.82
		shadeCol = [3]float32{0.22, 0.23, 0.25}
		shadeRough = 0.35
		paperCol = [3]float32{0.92, 0.92, 0.90}
		accentCol = [3]float32{0.18, 0.42, 0.62}
	case "noir-steel":
		topCol = [3]float32{0.22, 0.19, 0.16} // worn dark linoleum/wood top
		topRough = 0.56
		bodyCol = [3]float32{0.24, 0.27, 0.25} // vintage olive-slate tanker steel
		bodyRough, bodyMetal = 0.52, 0.65
		hwCol = [3]float32{0.72, 0.74, 0.72} // satin chrome
		hwRough, hwMetal = 0.30, 0.88
		leatherCol = [3]float32{0.12, 0.11, 0.10}
		leatherRough = 0.64
		shadeCol = [3]float32{0.09, 0.46, 0.23}
		paperCol = [3]float32{0.84, 0.77, 0.60} // manila folders
		accentCol = [3]float32{0.68, 0.58, 0.42}
	}

	return []mdskoMatSpec{
		{name: "desk_wood_top", mesh: mats.woodTop, color: topCol, rough: topRough, metal: topMetal},
		{name: "desk_body", mesh: mats.body, color: bodyCol, rough: bodyRough, metal: bodyMetal},
		{name: "desk_hardware", mesh: mats.hardware, color: hwCol, rough: hwRough, metal: hwMetal},
		{name: "desk_frame", mesh: mats.frame, color: frameCol, rough: frameRough, metal: frameMetal},
		{name: "desk_leather", mesh: mats.leather, color: leatherCol, rough: leatherRough, metal: 0.02},
		{name: "desk_lamp_shade", mesh: mats.lampShade, color: shadeCol, rough: shadeRough, metal: 0.08},
		{name: "desk_screen", mesh: mats.screen, color: screenCol, rough: 0.14, metal: 0.15},
		{name: "desk_paper", mesh: mats.paper, color: paperCol, rough: 0.82, metal: 0.0},
		{name: "desk_accent", mesh: mats.accent, color: accentCol, rough: 0.40, metal: 0.08},
	}
}

func mdskoBuild(opts mdskoOptions) (*scenemodel.Built, mdskoReport, error) {
	cfg, err := mdskoNormalizeOptions(opts)
	if err != nil {
		return nil, mdskoReport{}, err
	}

	mats := &mdskoMaterials{
		woodTop:   &mdskoSubmesh{},
		body:      &mdskoSubmesh{},
		hardware:  &mdskoSubmesh{},
		frame:     &mdskoSubmesh{},
		leather:   &mdskoSubmesh{},
		lampShade: &mdskoSubmesh{},
		screen:    &mdskoSubmesh{},
		paper:     &mdskoSubmesh{},
		accent:    &mdskoSubmesh{},
	}
	rng := mdskoNewRNG(cfg.seed)

	switch cfg.style {
	case "executive":
		mdskoBuildExecutive(cfg, rng, mats)
	case "standing":
		mdskoBuildStanding(cfg, rng, mats)
	case "detective":
		mdskoBuildDetective(cfg, rng, mats)
	}

	allSubs := []*mdskoSubmesh{
		mats.woodTop, mats.body, mats.hardware, mats.frame,
		mats.leather, mats.lampShade, mats.screen, mats.paper, mats.accent,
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

	specs := mdskoPalette(cfg.material, mats)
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
	node := scene3d.NewNode("desk_office")
	if err := root.AddChild(node); err != nil {
		return nil, mdskoReport{}, fmt.Errorf("gen mesh desk: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"desk_office": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "desk_office",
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

	rep := mdskoReport{
		Style:     cfg.style,
		Material:  cfg.material,
		Width:     mdskoCleanZero(cfg.width),
		Depth:     mdskoCleanZero(cfg.depth),
		Height:    mdskoCleanZero(cfg.height),
		Drawers:   cfg.drawers,
		Lamp:      cfg.lamp,
		Clutter:   cfg.clutter,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mdskoCleanVec3(bMin),
		BoundsMax: mdskoCleanVec3(bMax),
	}
	return built, rep, nil
}

func mdskoWriteGLB(outPath string, opts mdskoOptions) (mdskoReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mdskoReport{}, errors.New("gen mesh desk: output path is required")
	}

	built, rep, err := mdskoBuild(opts)
	if err != nil {
		return mdskoReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mdskoReport{}, fmt.Errorf("gen mesh desk: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mdskoReport{}, fmt.Errorf("gen mesh desk: mkdir: %w", err)
	}
	if err := mdskoWriteFileAtomic(outPath, glbBytes); err != nil {
		return mdskoReport{}, fmt.Errorf("gen mesh desk: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Style 1: Executive Mahogany Pedestal Desk
// -----------------------------------------------------------------------------

func mdskoBuildExecutive(cfg mdskoNormalizedOpts, rng *mdskoRNG, mats *mdskoMaterials) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	topThick := math.Min(0.055, h*0.075)
	apronH := math.Min(0.095, h*0.125)
	plinthH := math.Min(0.065, h*0.085)

	// Stepped molded desktop with bullnose crown overhang.
	topY := h - topThick*0.5
	mats.woodTop.addBox([3]float64{0, topY, 0}, [3]float64{w, topThick * 0.62, d})
	mats.woodTop.addBox([3]float64{0, h - topThick*0.16, 0}, [3]float64{w - 0.018, topThick * 0.32, d - 0.018})
	mats.woodTop.addBox([3]float64{0, h - topThick*0.86, 0}, [3]float64{w - 0.036, topThick * 0.28, d - 0.036})

	// Inlaid leather desk blotter with brass corner guards.
	blotterW := w * 0.56
	blotterD := d * 0.64
	blotterH := 0.006
	blotterZ := d * 0.06
	mats.leather.addBox([3]float64{0, h + blotterH*0.5, blotterZ}, [3]float64{blotterW, blotterH, blotterD})
	cornerL := 0.055
	cornerT := 0.008
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (blotterW*0.5 - cornerL*0.38)
			cz := blotterZ + sz*(blotterD*0.5-cornerL*0.38)
			mats.hardware.addBox([3]float64{cx, h + blotterH + 0.001, cz}, [3]float64{cornerL, cornerT, 0.014})
			mats.hardware.addBox([3]float64{cx + sx*(cornerL*0.36), h + blotterH + 0.001, cz - sz*(cornerL*0.18)}, [3]float64{0.014, cornerT, cornerL * 0.72})
		}
	}

	// Twin drawer pedestals.
	overhangX := math.Min(0.055, w*0.035)
	overhangZ := math.Min(0.05, d*0.06)
	bodyW := w - 2*overhangX
	bodyD := d - 2*overhangZ
	pedW := math.Min(bodyW*0.28, 0.48)
	pedH := h - topThick - plinthH
	pedCenterY := plinthH + pedH*0.5

	for _, side := range []float64{-1, 1} {
		pedX := side * (bodyW*0.5 - pedW*0.5)

		// Recessed plinth base with outer molding skirt.
		mats.body.addBox([3]float64{pedX, plinthH * 0.5, 0}, [3]float64{pedW - 0.024, plinthH, bodyD - 0.024})
		mats.woodTop.addBox([3]float64{pedX, plinthH * 0.68, 0}, [3]float64{pedW + 0.012, plinthH * 0.45, bodyD + 0.012})

		// Main pedestal cabinet carcass.
		mats.body.addBox([3]float64{pedX, pedCenterY, 0}, [3]float64{pedW, pedH, bodyD})

		// Decorative outer side recessed panel trim.
		outerX := pedX + side*(pedW*0.5+0.005)
		panelD := bodyD * 0.78
		panelH := pedH * 0.78
		mats.woodTop.addBox([3]float64{outerX, pedCenterY + panelH*0.5, 0}, [3]float64{0.012, 0.024, panelD})
		mats.woodTop.addBox([3]float64{outerX, pedCenterY - panelH*0.5, 0}, [3]float64{0.012, 0.024, panelD})
		mats.woodTop.addBox([3]float64{outerX, pedCenterY, -panelD * 0.5}, [3]float64{0.012, panelH, 0.024})
		mats.woodTop.addBox([3]float64{outerX, pedCenterY, panelD * 0.5}, [3]float64{0.012, panelH, 0.024})

		// Front drawer faces with beveled borders and brass bail pulls.
		nDrawers := cfg.drawers
		gap := 0.012
		usableH := pedH - gap*float64(nDrawers+1)
		drawerH := usableH / float64(nDrawers)
		frontZ := bodyD * 0.5
		for i := 0; i < nDrawers; i++ {
			dy := plinthH + gap + drawerH*0.5 + float64(i)*(drawerH+gap)
			// Slightly pull out one drawer at most by a tiny seed-driven offset.
			pullOut := 0.0
			if side > 0 && i == nDrawers-1 {
				pullOut = rng.float01() * 0.015
			}
			mats.woodTop.addBox([3]float64{pedX, dy, frontZ + 0.012 + pullOut}, [3]float64{pedW - 0.024, drawerH - 0.006, 0.022})
			mats.body.addBox([3]float64{pedX, dy, frontZ + 0.024 + pullOut}, [3]float64{pedW - 0.056, drawerH - 0.032, 0.006})
			mdskoAddBrassPull(mats.hardware, pedX, dy, frontZ+0.028+pullOut, math.Min(0.11, pedW*0.32))
			// Keyhole escutcheon on top drawer.
			if i == nDrawers-1 {
				mats.hardware.addBox([3]float64{pedX, dy + drawerH*0.28, frontZ + 0.028 + pullOut}, [3]float64{0.016, 0.022, 0.005})
			}
		}
	}

	// Central knee-well pencil drawer & rear coffered modesty panel.
	kneeW := bodyW - 2*pedW
	if kneeW > 0.12 {
		apronY := h - topThick - apronH*0.5
		mats.body.addBox([3]float64{0, apronY, 0}, [3]float64{kneeW, apronH, bodyD * 0.88})
		mats.woodTop.addBox([3]float64{0, apronY, bodyD*0.5 + 0.010}, [3]float64{kneeW - 0.018, apronH - 0.014, 0.020})
		mdskoAddBrassPull(mats.hardware, 0, apronY, bodyD*0.5+0.022, math.Min(0.12, kneeW*0.22))
		// Center lock plate.
		mats.hardware.addBox([3]float64{0, apronY + apronH*0.24, bodyD*0.5 + 0.022}, [3]float64{0.018, 0.018, 0.005})

		// Modesty panel across the back (-Z).
		modH := pedH - apronH
		modY := plinthH + modH*0.5
		modZ := -bodyD*0.5 + 0.035
		mats.body.addBox([3]float64{0, modY, modZ}, [3]float64{kneeW + 0.02, modH, 0.028})
		// Coffered rear trim rails facing visitor side (-Z).
		rearZ := modZ - 0.016
		cofferCount := 2
		if kneeW > 0.85 {
			cofferCount = 3
		}
		cellW := (kneeW - 0.08) / float64(cofferCount)
		for i := 0; i < cofferCount; i++ {
			cx := -kneeW*0.5 + 0.04 + cellW*(float64(i)+0.5)
			cw := cellW - 0.04
			ch := modH * 0.72
			mats.woodTop.addBox([3]float64{cx, modY + ch*0.5, rearZ}, [3]float64{cw, 0.022, 0.012})
			mats.woodTop.addBox([3]float64{cx, modY - ch*0.5, rearZ}, [3]float64{cw, 0.022, 0.012})
			mats.woodTop.addBox([3]float64{cx - cw*0.5, modY, rearZ}, [3]float64{0.022, ch, 0.012})
			mats.woodTop.addBox([3]float64{cx + cw*0.5, modY, rearZ}, [3]float64{0.022, ch, 0.012})
		}
	}

	// Optional banker's lamp on back-left corner.
	if cfg.lamp {
		lampX := -w*0.36 + (rng.float01()-0.5)*0.03
		lampZ := -d*0.24 + (rng.float01()-0.5)*0.03
		mdskoAddBankerLamp(mats, lampX, h, lampZ, 0.25+(rng.float01()-0.5)*0.18)
	}

	// Optional executive desk clutter.
	if cfg.clutter {
		// Brass nameplate facing visitor (-Z).
		mats.woodTop.addBox([3]float64{0, h + 0.024, -d * 0.34}, [3]float64{0.24, 0.048, 0.042})
		mats.hardware.addBox([3]float64{0, h + 0.028, -d*0.34 - 0.022}, [3]float64{0.21, 0.034, 0.005})

		// Leather-bound ledger stack on right side.
		stackX := w*0.33 + (rng.float01()-0.5)*0.025
		stackZ := -d*0.18 + (rng.float01()-0.5)*0.025
		mdskoAddBookStack(mats, stackX, h, stackZ, rng)

		// Brass pen cup with pens near back-right.
		cupX := w*0.23 + (rng.float01()-0.5)*0.02
		cupZ := -d*0.28 + (rng.float01()-0.5)*0.02
		mdskoAddPenCup(mats, cupX, h, cupZ, rng)

		// Open portfolio / document sheets on blotter.
		docYaw := (rng.float01() - 0.5) * 0.16
		mdskoAddPaperSheet(mats.paper, -0.04, h+blotterH+0.002, blotterZ+0.01, 0.21, 0.29, 0.004, docYaw)
		mdskoAddPaperSheet(mats.paper, -0.02, h+blotterH+0.006, blotterZ+0.02, 0.21, 0.29, 0.003, docYaw+0.08)

		// Ceramic mug on front-right.
		mugX := w*0.37 + (rng.float01()-0.5)*0.02
		mugZ := d*0.16 + (rng.float01()-0.5)*0.02
		mdskoAddMug(mats, mugX, h, mugZ, rng.float01()*math.Pi*2)
	}
}

// -----------------------------------------------------------------------------
// Style 2: Modern Standing Dual-Monitor Workstation Desk
// -----------------------------------------------------------------------------

func mdskoBuildStanding(cfg mdskoNormalizedOpts, rng *mdskoRNG, mats *mdskoMaterials) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	topThick := math.Min(0.032, h*0.035)

	// Clean chamfered desktop slab.
	mats.woodTop.addBox([3]float64{0, h - topThick*0.42, 0}, [3]float64{w, topThick * 0.84, d})
	mats.woodTop.addBox([3]float64{0, h - topThick*0.92, 0}, [3]float64{w - 0.016, topThick * 0.16, d - 0.016})

	// Twin rear circular cable grommets.
	for _, sx := range []float64{-1, 1} {
		gx := sx * w * 0.34
		gz := -d * 0.38
		mats.frame.addCylinder([3]float64{gx, h - 0.002, gz}, [3]float64{gx, h + 0.004, gz}, 0.032, 0.032, 16, true, true)
	}

	// Dual motorized 3-stage telescoping lifting columns & T-feet.
	legXOff := w * 0.39
	footH := 0.032
	footD := d * 0.84
	colH := h - topThick - footH
	stage1H := colH * 0.40
	stage2H := colH * 0.34
	stage3H := colH * 0.26

	for _, side := range []float64{-1, 1} {
		lx := side * legXOff
		// Steel T-foot bar and leveling glides.
		mats.frame.addBox([3]float64{lx, footH * 0.55, 0}, [3]float64{0.075, footH * 0.72, footD})
		for _, gz := range []float64{-footD*0.5 + 0.04, footD*0.5 - 0.04} {
			mats.frame.addCylinder([3]float64{lx, 0, gz}, [3]float64{lx, footH * 0.22, gz}, 0.022, 0.026, 12, true, true)
		}

		// Three telescoping rectangular column stages.
		y1 := footH + stage1H*0.5
		y2 := footH + stage1H + stage2H*0.5
		y3 := footH + stage1H + stage2H + stage3H*0.5
		mats.frame.addBox([3]float64{lx, y1, -0.02}, [3]float64{0.088, stage1H, 0.088})
		mats.frame.addBox([3]float64{lx, y2, -0.02}, [3]float64{0.074, stage2H, 0.074})
		mats.frame.addBox([3]float64{lx, y3, -0.02}, [3]float64{0.062, stage3H, 0.062})

		// Top mounting wing bracket under desktop.
		mats.frame.addBox([3]float64{lx, h - topThick - 0.018, 0}, [3]float64{0.055, 0.034, d * 0.72})
	}

	// Under-desk steel crossbar rails.
	railY := h - topThick - 0.028
	mats.frame.addBox([3]float64{0, railY, -0.09}, [3]float64{legXOff * 2, 0.042, 0.036})
	mats.frame.addBox([3]float64{0, railY, 0.07}, [3]float64{legXOff * 2, 0.042, 0.036})

	// Under-desk cable management tray & power strip at rear.
	trayW := w * 0.62
	trayD := 0.14
	trayH := 0.085
	trayZ := -d*0.5 + 0.12
	trayY := h - topThick - trayH*0.5 - 0.02
	// Bottom, rear, and front lip of U-channel tray.
	mats.frame.addBox([3]float64{0, trayY - trayH*0.42, trayZ}, [3]float64{trayW, 0.010, trayD})
	mats.frame.addBox([3]float64{0, trayY, trayZ - trayD*0.5}, [3]float64{trayW, trayH, 0.010})
	mats.frame.addBox([3]float64{0, trayY - trayH*0.18, trayZ + trayD*0.5}, [3]float64{trayW, trayH * 0.55, 0.010})
	// Tray suspension brackets.
	for _, sx := range []float64{-1, 1} {
		mats.frame.addBox([3]float64{sx * trayW * 0.38, h - topThick - 0.015, trayZ - trayD*0.5}, [3]float64{0.024, 0.035, 0.024})
	}
	// Power strip nestled inside cable tray.
	mats.body.addBox([3]float64{0.04, trayY - trayH*0.20, trayZ}, [3]float64{0.34, 0.034, 0.056})
	mats.accent.addBox([3]float64{-0.10, trayY - trayH*0.02, trayZ}, [3]float64{0.018, 0.008, 0.018})

	// Digital height controller keypad mounted under front-right edge.
	padX := w * 0.32
	padZ := d*0.5 - 0.012
	padY := h - topThick - 0.016
	mats.frame.addBox([3]float64{padX, padY, padZ}, [3]float64{0.115, 0.024, 0.055})
	mats.screen.addBox([3]float64{padX - 0.024, padY, padZ + 0.028}, [3]float64{0.034, 0.014, 0.004})
	for i := 0; i < 4; i++ {
		bx := padX + 0.006 + float64(i)*0.013
		mats.hardware.addBox([3]float64{bx, padY, padZ + 0.028}, [3]float64{0.008, 0.008, 0.005})
	}

	// Extended desk mat.
	matW := w * 0.56
	matD := d * 0.44
	matH := 0.004
	matZ := d * 0.14
	mats.leather.addBox([3]float64{0, h + matH*0.5, matZ}, [3]float64{matW, matH, matD})

	// Dual-monitor articulating arm mount & dual widescreen monitors.
	mdskoAddDualMonitorRig(mats, w, d, h, rng)

	// Optional modern task lamp on left side.
	if cfg.lamp {
		lampX := -w*0.41 + (rng.float01()-0.5)*0.02
		lampZ := -d*0.24 + (rng.float01()-0.5)*0.02
		mdskoAddModernDeskLamp(mats, lampX, h, lampZ)
	}

	// Optional workstation clutter: mechanical keyboard, mouse, notebook, mug, phone stand.
	if cfg.clutter {
		// Compact mechanical keyboard centered on desk mat.
		kbZ := matZ + 0.02
		mdskoAddKeyboard(mats, -0.05, h+matH, kbZ)

		// Wireless ergonomic mouse to right of keyboard.
		mx := 0.24 + (rng.float01()-0.5)*0.02
		mz := kbZ + (rng.float01()-0.5)*0.025
		mats.frame.addBox([3]float64{mx, h + matH + 0.014, mz}, [3]float64{0.064, 0.028, 0.112})
		mats.hardware.addBox([3]float64{mx, h + matH + 0.027, mz - 0.024}, [3]float64{0.008, 0.008, 0.022})

		// Mug on front-right.
		mdskoAddMug(mats, w*0.38+(rng.float01()-0.5)*0.02, h, d*0.18+(rng.float01()-0.5)*0.02, rng.float01()*math.Pi*2)

		// Notebook + pen on left side.
		nbYaw := (rng.float01() - 0.5) * 0.22
		mdskoAddPaperSheet(mats.paper, -w*0.33, h+0.006, d*0.14, 0.16, 0.22, 0.012, nbYaw)
		mdskoAddPaperSheet(mats.accent, -w*0.33, h+0.013, d*0.14, 0.165, 0.225, 0.003, nbYaw)

		// Angled smartphone stand.
		px := w * 0.34
		pz := -d * 0.06
		mats.hardware.addBox([3]float64{px, h + 0.005, pz}, [3]float64{0.072, 0.010, 0.082})
		mats.hardware.addOrientedBox([3]float64{px, h + 0.055, pz - 0.012}, [3]float64{1, 0, 0}, [3]float64{0, 0.92, -0.39}, [3]float64{0, 0.39, 0.92}, [3]float64{0.068, 0.105, 0.008})
		mats.screen.addOrientedBox([3]float64{px, h + 0.068, pz - 0.002}, [3]float64{1, 0, 0}, [3]float64{0, 0.92, -0.39}, [3]float64{0, 0.39, 0.92}, [3]float64{0.072, 0.145, 0.008})
	}
}

func mdskoAddDualMonitorRig(mats *mdskoMaterials, w, d, h float64, rng *mdskoRNG) {
	clampZ := -d*0.5 + 0.045
	poleH := 0.44

	// C-clamp base and vertical chrome steel pole.
	mats.frame.addBox([3]float64{0, h + 0.014, clampZ}, [3]float64{0.11, 0.028, 0.095})
	mats.frame.addBox([3]float64{0, h - 0.040, -d*0.5 - 0.006}, [3]float64{0.085, 0.11, 0.018})
	mats.hardware.addCylinder([3]float64{0, h + 0.025, clampZ}, [3]float64{0, h + poleH, clampZ}, 0.019, 0.019, 16, true, true)
	// Collar hub on pole.
	hubY := h + 0.31
	mats.frame.addCylinder([3]float64{0, hubY - 0.032, clampZ}, [3]float64{0, hubY + 0.032, clampZ}, 0.028, 0.028, 16, true, true)

	// Monitor dimensions scaled sensibly with desk width.
	monW := math.Min(0.60, w*0.36)
	monH := monW * 0.58
	monCenterY := hubY + 0.045
	monOffX := monW*0.51 + 0.012
	monZ := -d*0.5 + 0.20

	for _, side := range []float64{-1, 1} {
		elbow := [3]float64{side * monOffX * 0.58, hubY, clampZ + 0.04}
		mount := [3]float64{side * monOffX, monCenterY, monZ - 0.035}
		// Articulating two-segment arm.
		mats.frame.addBeam([3]float64{0, hubY, clampZ}, elbow, 0.030, 0.028)
		mats.hardware.addCylinder([3]float64{elbow[0], elbow[1] - 0.024, elbow[2]}, [3]float64{elbow[0], elbow[1] + 0.024, elbow[2]}, 0.018, 0.018, 12, true, true)
		mats.frame.addBeam(elbow, mount, 0.026, 0.026)

		// Slight inward toe-in angle toward the user.
		toeAngle := -side * (0.14 + (rng.float01()-0.5)*0.03)
		ct, st := math.Cos(toeAngle), math.Sin(toeAngle)
		right := [3]float64{ct, 0, st}
		up := [3]float64{0, 1, 0}
		fwd := [3]float64{-st, 0, ct}

		// VESA plate behind monitor.
		vesaCenter := [3]float64{mount[0] + fwd[0]*0.010, mount[1], mount[2] + fwd[2]*0.010}
		mats.frame.addOrientedBox(vesaCenter, right, up, fwd, [3]float64{0.11, 0.11, 0.018})

		// Monitor housing & thin-bezel screen panel.
		bodyCenter := [3]float64{mount[0] + fwd[0]*0.026, mount[1], mount[2] + fwd[2]*0.026}
		mats.frame.addOrientedBox(bodyCenter, right, up, fwd, [3]float64{monW, monH, 0.024})
		scrCenter := [3]float64{bodyCenter[0] + fwd[0]*0.013, bodyCenter[1] + 0.004, bodyCenter[2] + fwd[2]*0.013}
		mats.screen.addOrientedBox(scrCenter, right, up, fwd, [3]float64{monW - 0.018, monH - 0.026, 0.004})
	}
}

func mdskoAddKeyboard(mats *mdskoMaterials, cx, y, cz float64) {
	kbW, kbD, kbH := 0.36, 0.135, 0.018
	mats.frame.addBox([3]float64{cx, y + kbH*0.5, cz}, [3]float64{kbW, kbH, kbD})
	// Keycap rows.
	rows := 5
	cols := 13
	keyW := (kbW - 0.028) / float64(cols)
	keyD := (kbD - 0.024) / float64(rows)
	for r := 0; r < rows; r++ {
		kz := cz - kbD*0.5 + 0.012 + keyD*(float64(r)+0.5)
		if r == rows-1 {
			// Bottom row with spacebar.
			mats.body.addBox([3]float64{cx, y + kbH + 0.004, kz}, [3]float64{keyW * 5.4, 0.008, keyD * 0.78})
			mats.body.addBox([3]float64{cx - keyW*4.2, y + kbH + 0.004, kz}, [3]float64{keyW * 2.2, 0.008, keyD * 0.78})
			mats.body.addBox([3]float64{cx + keyW*4.2, y + kbH + 0.004, kz}, [3]float64{keyW * 2.2, 0.008, keyD * 0.78})
			continue
		}
		for c := 0; c < cols; c++ {
			kx := cx - kbW*0.5 + 0.014 + keyW*(float64(c)+0.5)
			mats.body.addBox([3]float64{kx, y + kbH + 0.004, kz}, [3]float64{keyW * 0.80, 0.008, keyD * 0.78})
		}
	}
}

func mdskoAddModernDeskLamp(mats *mdskoMaterials, x, y, z float64) {
	mats.frame.addCylinder([3]float64{x, y, z}, [3]float64{x, y + 0.016, z}, 0.072, 0.068, 20, true, true)
	p0 := [3]float64{x, y + 0.016, z}
	p1 := [3]float64{x - 0.04, y + 0.28, z - 0.05}
	p2 := [3]float64{x + 0.10, y + 0.44, z + 0.05}
	mats.frame.addBeam(p0, p1, 0.016, 0.016)
	mats.hardware.addCylinder([3]float64{p1[0] - 0.014, p1[1], p1[2]}, [3]float64{p1[0] + 0.014, p1[1], p1[2]}, 0.014, 0.014, 12, true, true)
	mats.frame.addBeam(p1, p2, 0.014, 0.014)
	// Linear LED lamp bar head.
	mats.lampShade.addOrientedBox([3]float64{p2[0] + 0.07, p2[1], p2[2] + 0.03}, [3]float64{0.92, 0, 0.39}, [3]float64{0, 1, 0}, [3]float64{-0.39, 0, 0.92}, [3]float64{0.22, 0.018, 0.036})
}

// -----------------------------------------------------------------------------
// Style 3: Retro Noir Detective Office Desk
// -----------------------------------------------------------------------------

func mdskoBuildDetective(cfg mdskoNormalizedOpts, rng *mdskoRNG, mats *mdskoMaterials) {
	w, d, h := cfg.width, cfg.depth, cfg.height
	topThick := math.Min(0.042, h*0.058)
	legH := math.Min(0.14, h*0.185)
	apronH := math.Min(0.085, h*0.115)

	// Steel-banded linoleum/wood tanker desktop with chrome edge trim.
	mats.woodTop.addBox([3]float64{0, h - topThick*0.5, 0}, [3]float64{w, topThick, d})
	// Brushed metal bumper trim band around perimeter.
	bandH := topThick * 0.56
	mats.hardware.addBox([3]float64{0, h - topThick*0.5, d*0.5 + 0.003}, [3]float64{w + 0.006, bandH, 0.006})
	mats.hardware.addBox([3]float64{0, h - topThick*0.5, -d*0.5 - 0.003}, [3]float64{w + 0.006, bandH, 0.006})
	mats.hardware.addBox([3]float64{-w*0.5 - 0.003, h - topThick*0.5, 0}, [3]float64{0.006, bandH, d + 0.006})
	mats.hardware.addBox([3]float64{w*0.5 + 0.003, h - topThick*0.5, 0}, [3]float64{0.006, bandH, d + 0.006})

	// Worn dark blotter pad centered slightly forward.
	blotterW := w * 0.52
	blotterD := d * 0.58
	blotterH := 0.005
	blotterZ := d * 0.08
	mats.leather.addBox([3]float64{0, h + blotterH*0.5, blotterZ}, [3]float64{blotterW, blotterH, blotterD})

	// Twin steel tanker pedestals on tapered legs with metal ferrules.
	bodyW := w - 0.08
	bodyD := d - 0.08
	pedW := math.Min(bodyW*0.29, 0.44)
	pedH := h - topThick - legH
	pedY := legH + pedH*0.5

	for _, side := range []float64{-1, 1} {
		pedX := side * (bodyW*0.5 - pedW*0.5)
		mats.body.addBox([3]float64{pedX, pedY, 0}, [3]float64{pedW, pedH, bodyD})

		// Four tapered legs per pedestal with chrome ferrules.
		for _, lxOff := range []float64{-pedW*0.5 + 0.045, pedW*0.5 - 0.045} {
			for _, lzOff := range []float64{-bodyD*0.5 + 0.055, bodyD*0.5 - 0.055} {
				lx := pedX + lxOff
				lz := lzOff
				mats.body.addCylinder([3]float64{lx, 0.032, lz}, [3]float64{lx, legH, lz}, 0.017, 0.025, 10, true, true)
				mats.hardware.addCylinder([3]float64{lx, 0, lz}, [3]float64{lx, 0.034, lz}, 0.016, 0.018, 10, true, true)
			}
		}

		// Pull-out dictation slide shelf under desktop on left pedestal (slightly ajar).
		slidePull := 0.015
		if side < 0 {
			slidePull = 0.035 + rng.float01()*0.06
		}
		slideY := h - topThick - 0.016
		mats.woodTop.addBox([3]float64{pedX, slideY, bodyD*0.5 + slidePull*0.5}, [3]float64{pedW - 0.03, 0.020, 0.04 + slidePull})
		mats.hardware.addBox([3]float64{pedX, slideY, bodyD*0.5 + slidePull + 0.022}, [3]float64{0.06, 0.010, 0.008})

		// Drawers: left bank has cfg.drawers standard drawers; right bank has a deep bottom file drawer.
		frontZ := bodyD * 0.5
		gap := 0.012
		drawerZoneTop := h - topThick - 0.036
		drawerZoneBot := legH + 0.012
		drawerZoneH := drawerZoneTop - drawerZoneBot

		if side > 0 && cfg.drawers >= 2 {
			// Bottom deep file drawer (~48% height) + remaining upper drawers.
			fileH := drawerZoneH * 0.48
			fy := drawerZoneBot + fileH*0.5
			mats.body.addBox([3]float64{pedX, fy, frontZ + 0.012}, [3]float64{pedW - 0.024, fileH - gap, 0.020})
			mdskoAddChromeBarPull(mats.hardware, pedX, fy+fileH*0.12, frontZ+0.024, pedW*0.34)
			// Metal label frame with paper insert.
			mats.hardware.addBox([3]float64{pedX, fy + fileH*0.30, frontZ + 0.024}, [3]float64{0.072, 0.032, 0.005})
			mats.paper.addBox([3]float64{pedX, fy + fileH*0.30, frontZ + 0.026}, [3]float64{0.058, 0.020, 0.003})

			upperCount := cfg.drawers - 1
			remH := drawerZoneH - fileH
			uh := (remH - gap*float64(upperCount)) / float64(upperCount)
			for i := 0; i < upperCount; i++ {
				dy := drawerZoneBot + fileH + gap*float64(i+1) + uh*(float64(i)+0.5)
				mats.body.addBox([3]float64{pedX, dy, frontZ + 0.012}, [3]float64{pedW - 0.024, uh, 0.020})
				mdskoAddChromeBarPull(mats.hardware, pedX, dy, frontZ+0.024, pedW*0.34)
			}
		} else {
			dh := (drawerZoneH - gap*float64(cfg.drawers-1)) / float64(cfg.drawers)
			for i := 0; i < cfg.drawers; i++ {
				dy := drawerZoneBot + dh*0.5 + float64(i)*(dh+gap)
				mats.body.addBox([3]float64{pedX, dy, frontZ + 0.012}, [3]float64{pedW - 0.024, dh, 0.020})
				mdskoAddChromeBarPull(mats.hardware, pedX, dy, frontZ+0.024, pedW*0.34)
			}
		}
	}

	// Center pencil drawer & flat steel modesty panel.
	kneeW := bodyW - 2*pedW
	if kneeW > 0.12 {
		apronY := h - topThick - apronH*0.5
		mats.body.addBox([3]float64{0, apronY, 0}, [3]float64{kneeW, apronH, bodyD * 0.86})
		mats.body.addBox([3]float64{0, apronY, bodyD*0.5 + 0.010}, [3]float64{kneeW - 0.02, apronH - 0.014, 0.018})
		mdskoAddChromeBarPull(mats.hardware, 0, apronY, bodyD*0.5+0.021, math.Min(0.11, kneeW*0.24))

		modH := pedH - apronH
		modY := legH + modH*0.5
		mats.body.addBox([3]float64{0, modY, -bodyD*0.5 + 0.032}, [3]float64{kneeW + 0.02, modH, 0.022})
	}

	// Optional green banker's lamp.
	if cfg.lamp {
		lampX := -w*0.35 + (rng.float01()-0.5)*0.03
		lampZ := -d*0.22 + (rng.float01()-0.5)*0.03
		mdskoAddBankerLamp(mats, lampX, h, lampZ, -0.22+(rng.float01()-0.5)*0.20)
	}

	// Optional noir detective clutter: rotary phone, manila case folders, in/out tray, mug, pen cup.
	if cfg.clutter {
		// Vintage black rotary dial telephone on back-right.
		phoneX := w*0.31 + (rng.float01()-0.5)*0.025
		phoneZ := -d*0.20 + (rng.float01()-0.5)*0.025
		mdskoAddRotaryPhone(mats, phoneX, h, phoneZ, -0.35+(rng.float01()-0.5)*0.22)

		// Stacked manila case folders & scattered case notes on blotter.
		mdskoAddCaseFolders(mats, -0.06, h+blotterH, blotterZ, rng)

		// Steel in/out letter tray on left-front.
		trayX := -w*0.34 + (rng.float01()-0.5)*0.02
		trayZ := d*0.14 + (rng.float01()-0.5)*0.02
		mdskoAddLetterTray(mats, trayX, h, trayZ, rng)

		// Coffee mug and pen cup.
		mdskoAddMug(mats, w*0.36+(rng.float01()-0.5)*0.02, h, d*0.18+(rng.float01()-0.5)*0.02, rng.float01()*math.Pi*2)
		mdskoAddPenCup(mats, w*0.16+(rng.float01()-0.5)*0.02, h, -d*0.28+(rng.float01()-0.5)*0.02, rng)
	}
}

// -----------------------------------------------------------------------------
// Shared Hardware & Prop Builders
// -----------------------------------------------------------------------------

func mdskoAddBrassPull(s *mdskoSubmesh, cx, cy, z, span float64) {
	// Backplate escutcheon.
	s.addBox([3]float64{cx, cy, z}, [3]float64{span + 0.026, 0.022, 0.005})
	// Twin mounting posts.
	postOff := span * 0.42
	for _, sx := range []float64{-1, 1} {
		px := cx + sx*postOff
		s.addCylinder([3]float64{px, cy, z + 0.002}, [3]float64{px, cy, z + 0.020}, 0.005, 0.004, 8, true, true)
	}
	// Curved/bar handle grip.
	s.addCylinder([3]float64{cx - postOff, cy, z + 0.020}, [3]float64{cx + postOff, cy, z + 0.020}, 0.0055, 0.0055, 8, true, true)
}

func mdskoAddChromeBarPull(s *mdskoSubmesh, cx, cy, z, span float64) {
	postOff := span * 0.44
	for _, sx := range []float64{-1, 1} {
		s.addBox([3]float64{cx + sx*postOff, cy, z + 0.008}, [3]float64{0.010, 0.014, 0.016})
	}
	s.addBox([3]float64{cx, cy, z + 0.018}, [3]float64{span, 0.014, 0.009})
}

func mdskoAddBankerLamp(mats *mdskoMaterials, x, y, z, yaw float64) {
	ct, st := math.Cos(yaw), math.Sin(yaw)
	right := [3]float64{ct, 0, st}
	up := [3]float64{0, 1, 0}
	fwd := [3]float64{-st, 0, ct}

	// Weighted stepped brass base.
	mats.hardware.addCylinder([3]float64{x, y, z}, [3]float64{x, y + 0.018, z}, 0.076, 0.068, 20, true, true)
	mats.hardware.addCylinder([3]float64{x, y + 0.018, z}, [3]float64{x, y + 0.032, z}, 0.056, 0.034, 16, true, true)

	// Curved brass stem rising to shade pivot.
	stemTop := [3]float64{x, y + 0.34, z}
	mats.hardware.addCylinder([3]float64{x, y + 0.030, z}, stemTop, 0.009, 0.008, 12, true, true)

	// Yoke arms holding the emerald glass shade.
	shadeCenter := [3]float64{x + fwd[0]*0.035, y + 0.335, z + fwd[2]*0.035}
	for _, side := range []float64{-1, 1} {
		end := [3]float64{
			shadeCenter[0] + right[0]*side*0.115,
			shadeCenter[1] + 0.01,
			shadeCenter[2] + right[2]*side*0.115,
		}
		mats.hardware.addBeam(stemTop, end, 0.008, 0.008)
		mats.hardware.addCylinder(
			[3]float64{end[0] - right[0]*0.008, end[1], end[2] - right[2]*0.008},
			[3]float64{end[0] + right[0]*0.008, end[1], end[2] + right[2]*0.008},
			0.011, 0.011, 10, true, true,
		)
	}

	// Emerald glass trough shade (tilted slightly forward).
	tilt := 0.22
	uTilt := [3]float64{up[0]*math.Cos(tilt) + fwd[0]*math.Sin(tilt), math.Cos(tilt), up[2]*math.Cos(tilt) + fwd[2]*math.Sin(tilt)}
	fTilt := mdskoNorm3(mdskoCross3(right, uTilt))
	mats.lampShade.addOrientedBox(
		[3]float64{shadeCenter[0], shadeCenter[1] + 0.025, shadeCenter[2]},
		right, uTilt, fTilt, [3]float64{0.22, 0.055, 0.125},
	)
	// Lower beveled lip of banker's shade.
	mats.lampShade.addOrientedBox(
		[3]float64{shadeCenter[0] + fTilt[0]*0.008, shadeCenter[1] - 0.006, shadeCenter[2] + fTilt[2]*0.008},
		right, uTilt, fTilt, [3]float64{0.232, 0.018, 0.138},
	)

	// Brass pull-chain bead dangling beneath shade.
	chainStart := [3]float64{x + fwd[0]*0.015, y + 0.29, z + fwd[2]*0.015}
	chainEnd := [3]float64{chainStart[0], y + 0.21, chainStart[2]}
	mats.hardware.addCylinder(chainStart, chainEnd, 0.0025, 0.0025, 6, true, true)
	mats.hardware.addCylinder(
		[3]float64{chainEnd[0], chainEnd[1] - 0.014, chainEnd[2]},
		chainEnd, 0.005, 0.007, 8, true, true,
	)
}

func mdskoAddBookStack(mats *mdskoMaterials, x, y, z float64, rng *mdskoRNG) {
	curY := y
	books := []struct {
		w, h, d float64
		useAcc  bool
	}{
		{0.24, 0.036, 0.17, false},
		{0.22, 0.030, 0.16, true},
		{0.19, 0.026, 0.145, false},
	}
	for _, b := range books {
		yaw := (rng.float01() - 0.5) * 0.26
		ct, st := math.Cos(yaw), math.Sin(yaw)
		r := [3]float64{ct, 0, st}
		u := [3]float64{0, 1, 0}
		f := [3]float64{-st, 0, ct}
		cover := mats.leather
		if b.useAcc {
			cover = mats.accent
		}
		// Pages core + top/bottom covers + spine.
		mats.paper.addOrientedBox([3]float64{x, curY + b.h*0.5, z}, r, u, f, [3]float64{b.w - 0.008, b.h - 0.008, b.d - 0.008})
		cover.addOrientedBox([3]float64{x, curY + 0.002, z}, r, u, f, [3]float64{b.w, 0.004, b.d})
		cover.addOrientedBox([3]float64{x, curY + b.h - 0.002, z}, r, u, f, [3]float64{b.w, 0.004, b.d})
		cover.addOrientedBox([3]float64{x - r[0]*(b.w*0.5-0.003), curY + b.h*0.5, z - r[2]*(b.w*0.5-0.003)}, r, u, f, [3]float64{0.006, b.h, b.d})
		curY += b.h
	}
}

func mdskoAddPenCup(mats *mdskoMaterials, x, y, z float64, rng *mdskoRNG) {
	cupH := 0.095
	mats.hardware.addCylinder([3]float64{x, y, z}, [3]float64{x, y + cupH, z}, 0.034, 0.036, 16, true, true)
	mats.frame.addCylinder([3]float64{x, y + cupH - 0.004, z}, [3]float64{x, y + cupH + 0.001, z}, 0.030, 0.030, 14, true, true)

	// Three pens leaning out at varied angles.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2.1 + rng.float01()*0.5
		dx := math.Cos(ang) * 0.022
		dz := math.Sin(ang) * 0.022
		p0 := [3]float64{x - dx*0.4, y + 0.03, z - dz*0.4}
		p1 := [3]float64{x + dx*1.6, y + cupH + 0.055 + float64(i)*0.008, z + dz*1.6}
		penMesh := mats.accent
		if i == 1 {
			penMesh = mats.frame
		}
		penMesh.addCylinder(p0, p1, 0.0045, 0.0040, 8, true, true)
		mats.hardware.addCylinder(p1, mdskoAdd3(p1, mdskoScale3(mdskoNorm3(mdskoSub3(p1, p0)), 0.012)), 0.0040, 0.0012, 8, true, true)
	}
}

func mdskoAddMug(mats *mdskoMaterials, x, y, z, yaw float64) {
	mugH := 0.092
	mugR := 0.040
	mats.accent.addCylinder([3]float64{x, y, z}, [3]float64{x, y + mugH, z}, mugR, mugR*1.03, 16, true, true)
	// Coffee liquid surface recessed slightly below rim.
	mats.leather.addCylinder([3]float64{x, y + mugH - 0.012, z}, [3]float64{x, y + mugH - 0.008, z}, mugR*0.86, mugR*0.86, 14, true, true)
	// D-shaped handle.
	hx := x + math.Cos(yaw)*(mugR+0.014)
	hz := z + math.Sin(yaw)*(mugR+0.014)
	ax := [3]float64{-math.Sin(yaw), 0, math.Cos(yaw)}
	mats.accent.addTorus([3]float64{hx, y + mugH*0.52, hz}, ax, 0.022, 0.006, 12, 6)
}

func mdskoAddPaperSheet(s *mdskoSubmesh, x, y, z, w, d, h, yaw float64) {
	ct, st := math.Cos(yaw), math.Sin(yaw)
	s.addOrientedBox(
		[3]float64{x, y + h*0.5, z},
		[3]float64{ct, 0, st},
		[3]float64{0, 1, 0},
		[3]float64{-st, 0, ct},
		[3]float64{w, h, d},
	)
}

func mdskoAddRotaryPhone(mats *mdskoMaterials, x, y, z, yaw float64) {
	ct, st := math.Cos(yaw), math.Sin(yaw)
	r := [3]float64{ct, 0, st}
	u := [3]float64{0, 1, 0}
	f := [3]float64{-st, 0, ct}

	// Stepped bakelite phone housing.
	mats.frame.addOrientedBox([3]float64{x, y + 0.022, z}, r, u, f, [3]float64{0.155, 0.044, 0.175})
	mats.frame.addOrientedBox([3]float64{x - f[0]*0.012, y + 0.062, z - f[2]*0.012}, r, u, f, [3]float64{0.125, 0.042, 0.125})

	// Twin cradle prongs.
	for _, side := range []float64{-1, 1} {
		cx := x + r[0]*side*0.048 - f[0]*0.016
		cz := z + r[2]*side*0.048 - f[2]*0.016
		mats.frame.addOrientedBox([3]float64{cx, y + 0.095, cz}, r, u, f, [3]float64{0.018, 0.032, 0.042})
	}

	// Rotary finger wheel tilted forward.
	dialCenter := [3]float64{x + f[0]*0.056, y + 0.054, z + f[2]*0.056}
	dialNormal := mdskoNorm3([3]float64{f[0] * 0.78, 0.62, f[2] * 0.78})
	mats.paper.addCylinder(dialCenter, mdskoAdd3(dialCenter, mdskoScale3(dialNormal, 0.006)), 0.038, 0.038, 16, true, true)
	mats.hardware.addTorus(mdskoAdd3(dialCenter, mdskoScale3(dialNormal, 0.008)), dialNormal, 0.034, 0.004, 16, 6)

	// Handset resting across cradle.
	handY := y + 0.114
	earL := [3]float64{x - r[0]*0.095 - f[0]*0.014, handY - 0.012, z - r[2]*0.095 - f[2]*0.014}
	earR := [3]float64{x + r[0]*0.095 - f[0]*0.014, handY - 0.012, z + r[2]*0.095 - f[2]*0.014}
	mats.frame.addBeam([3]float64{earL[0], handY + 0.004, earL[2]}, [3]float64{earR[0], handY + 0.004, earR[2]}, 0.024, 0.022)
	mats.frame.addCylinder([3]float64{earL[0], handY - 0.028, earL[2]}, [3]float64{earL[0], handY + 0.010, earL[2]}, 0.028, 0.022, 14, true, true)
	mats.frame.addCylinder([3]float64{earR[0], handY - 0.028, earR[2]}, [3]float64{earR[0], handY + 0.010, earR[2]}, 0.028, 0.022, 14, true, true)
}

func mdskoAddCaseFolders(mats *mdskoMaterials, x, y, z float64, rng *mdskoRNG) {
	curY := y
	for i := 0; i < 4; i++ {
		yaw := (rng.float01() - 0.5) * 0.30
		ox := x + (rng.float01()-0.5)*0.035
		oz := z + (rng.float01()-0.5)*0.035
		mesh := mats.paper
		if i%2 == 0 {
			mesh = mats.accent
		}
		mdskoAddPaperSheet(mesh, ox, curY, oz, 0.23, 0.31, 0.005, yaw)
		curY += 0.0055
	}
}

func mdskoAddLetterTray(mats *mdskoMaterials, x, y, z float64, rng *mdskoRNG) {
	tw, td, th := 0.25, 0.33, 0.055
	// Bottom plate + 3 walls (open at +Z front).
	mats.frame.addBox([3]float64{x, y + 0.005, z}, [3]float64{tw, 0.010, td})
	mats.frame.addBox([3]float64{x - tw*0.5 + 0.004, y + th*0.5, z}, [3]float64{0.008, th, td})
	mats.frame.addBox([3]float64{x + tw*0.5 - 0.004, y + th*0.5, z}, [3]float64{0.008, th, td})
	mats.frame.addBox([3]float64{x, y + th*0.5, z - td*0.5 + 0.004}, [3]float64{tw, th, 0.008})
	// Stacked inbox documents.
	for i := 0; i < 3; i++ {
		yaw := (rng.float01() - 0.5) * 0.08
		mdskoAddPaperSheet(mats.paper, x, y+0.011+float64(i)*0.007, z+0.005, tw-0.035, td-0.035, 0.006, yaw)
	}
}

// -----------------------------------------------------------------------------
// Submesh Primitives
// -----------------------------------------------------------------------------

type mdskoSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mdskoSubmesh) addTri(a, b, c [3]float64, uva, uvb, uvc [2]float64) {
	ab := mdskoSub3(b, a)
	ac := mdskoSub3(c, a)
	n := mdskoCross3(ab, ac)
	l := mdskoLen3(n)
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

func (s *mdskoSubmesh) addQuad(a, b, c, d [3]float64, uva, uvb, uvc, uvd [2]float64) {
	s.addTri(a, b, c, uva, uvb, uvc)
	s.addTri(a, c, d, uva, uvc, uvd)
}

func (s *mdskoSubmesh) addBox(center, size [3]float64) {
	s.addOrientedBox(center, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, size)
}

func (s *mdskoSubmesh) addOrientedBox(center, right, up, fwd, size [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	r := mdskoNorm3(right)
	u := mdskoNorm3(up)
	f := mdskoNorm3(fwd)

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

func (s *mdskoSubmesh) addBeam(p0, p1 [3]float64, w, h float64) {
	diff := mdskoSub3(p1, p0)
	length := mdskoLen3(diff)
	if length < 1e-9 {
		return
	}
	dir := [3]float64{diff[0] / length, diff[1] / length, diff[2] / length}
	u, v := mdskoOrthoBasis(dir)
	mid := mdskoLerp3(p0, p1, 0.5)
	s.addOrientedBox(mid, u, dir, v, [3]float64{w, length, h})
}

func (s *mdskoSubmesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 4 {
		segs = 4
	}
	diff := mdskoSub3(p1, p0)
	length := mdskoLen3(diff)
	if length < 1e-9 {
		return
	}
	ax := [3]float64{diff[0] / length, diff[1] / length, diff[2] / length}
	u, v := mdskoOrthoBasis(ax)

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

func (s *mdskoSubmesh) addTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	ax := mdskoNorm3(axis)
	u, v := mdskoOrthoBasis(ax)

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

// -----------------------------------------------------------------------------
// Math, PRNG, and IO Utilities
// -----------------------------------------------------------------------------

func mdskoAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mdskoSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mdskoScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mdskoLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mdskoCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mdskoLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mdskoNorm3(a [3]float64) [3]float64 {
	l := mdskoLen3(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mdskoOrthoBasis(axis [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(axis[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := mdskoNorm3(mdskoCross3(ref, axis))
	v := mdskoNorm3(mdskoCross3(axis, u))
	return u, v
}

type mdskoRNG struct {
	state uint64
}

func mdskoNewRNG(seed int64) *mdskoRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mdskoRNG{state: s}
}

func (r *mdskoRNG) nextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mdskoRNG) float01() float64 {
	return float64(r.nextU64()>>11) / (1 << 53)
}

func mdskoCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mdskoCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mdskoCleanZero(v[0]), mdskoCleanZero(v[1]), mdskoCleanZero(v[2])}
}

func mdskoWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshdesk-*.tmp")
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
