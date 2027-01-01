package meshcof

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

var MeshcoffeetableCommand = &clikit.Command{
	Name:    "meshcoffeetable",
	Summary: "Generate procedural living-room coffee table GLBs (modern walnut with a glass or wooden top, rustic iron-banded trunk, Japanese low kotatsu)",
	Define:  mcfftDefine,
}

const (
	mcfftDefaultStyle  = "modern"
	mcfftDefaultShelf  = true
	mcfftDefaultDrawer = true
	mcfftDefaultProps  = true
	mcfftDefaultSeed   = int64(1)
)

type mcfftOptions struct {
	Style    string
	Material string
	// Top is what fills the frame of a modern table: glass or wood.
	Top    string
	Width  float64
	Depth  float64
	Height float64
	Shelf  bool
	Drawer bool
	Props  bool
	Seed   int64
}

type mcfftReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Material  string     `json:"material"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Shelf     bool       `json:"shelf"`
	Drawer    bool       `json:"drawer"`
	Props     bool       `json:"props"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mcfftResult struct {
	clikit.Result
	mcfftReport
}

func mcfftDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		material string
		top      string
		width    float64
		depth    float64
		height   float64
		shelf    bool
		drawer   bool
		props    bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mcfftDefaultStyle, "coffee table `style`: modern, rustic, or kotatsu; kiln gen mesh kotatsu is the full version of kotatsu")
	fs.StringVar(&material, "material", "", "hardwood `material` preset: walnut, oak, cherry, cedar, or ebony (default depends on style)")
	fs.StringVar(&top, "top", "glass", "what fills the frame of a modern table's `top`: glass or wood")
	fs.Float64Var(&width, "width", 0, "table `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "table `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "tabletop `height` in meters (0 uses style default)")
	fs.BoolVar(&shelf, "shelf", mcfftDefaultShelf, "include lower slatted shelf (modern), base rail plinth (rustic), or quilted futon skirt (kotatsu)")
	fs.BoolVar(&drawer, "drawer", mcfftDefaultDrawer, "include under-top storage drawer (modern), brass trunk clasps (rustic), or under-table heater unit (kotatsu)")
	fs.BoolVar(&props, "props", mcfftDefaultProps, "include tabletop props (stacked art books, ceramic tray, and mug)")
	fs.Int64Var(&seed, "seed", mcfftDefaultSeed, "deterministic PRNG `seed` for tabletop prop placement and subtle variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh coffeetable takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh coffeetable needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		switch styleNorm {
		case "modern", "rustic", "kotatsu":
		default:
			return clikit.Usagef("-style must be modern, rustic, or kotatsu, got %q", style)
		}

		matNorm := strings.ToLower(strings.TrimSpace(material))
		if matNorm != "" {
			switch matNorm {
			case "walnut", "oak", "cherry", "cedar", "ebony":
			default:
				return clikit.Usagef("-material must be walnut, oak, cherry, cedar, or ebony, got %q", material)
			}
		}

		topNorm := strings.ToLower(strings.TrimSpace(top))
		if topNorm != "glass" && topNorm != "wood" {
			return clikit.Usagef("-top must be glass or wood, got %q", top)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["top"] && styleNorm != "modern" {
			return clikit.Usagef("-top is for -style modern; a %s table has a top of its own", styleNorm)
		}
		if visited["width"] && (math.IsNaN(width) || math.IsInf(width, 0) || width <= 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if visited["depth"] && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0) {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if visited["height"] && (math.IsNaN(height) || math.IsInf(height, 0) || height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}

		opts := mcfftOptions{
			Style:    styleNorm,
			Material: matNorm,
			Top:      topNorm,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Shelf:    shelf,
			Drawer:   drawer,
			Props:    props,
			Seed:     seed,
		}

		rep, err := mcfftWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mcfftResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshcoffeetable"},
			mcfftReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, material=%s, width=%.2f, depth=%.2f, height=%.2f, shelf=%t, drawer=%t, props=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Material, rep.Width, rep.Depth, rep.Height, rep.Shelf, rep.Drawer, rep.Props, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mcfftNormalizedOpts struct {
	style    string
	material string
	wood     bool // the top is wood, not glass
	width    float64
	depth    float64
	height   float64
	shelf    bool
	drawer   bool
	props    bool
	seed     int64
}

func mcfftStyleDefaults(style string) (w, d, h float64, mat string) {
	switch style {
	case "rustic":
		return 1.10, 0.62, 0.45, "oak"
	case "kotatsu":
		return 1.05, 0.80, 0.38, "cedar"
	default: // modern
		return 1.20, 0.65, 0.42, "walnut"
	}
}

func mcfftNormalizeOptions(opts mcfftOptions) (mcfftNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mcfftDefaultStyle
	}
	switch style {
	case "modern", "rustic", "kotatsu":
	default:
		return mcfftNormalizedOpts{}, fmt.Errorf("gen mesh coffeetable: unsupported style %q", opts.Style)
	}

	defW, defD, defH, defMat := mcfftStyleDefaults(style)

	mat := strings.ToLower(strings.TrimSpace(opts.Material))
	if mat == "" {
		mat = defMat
	}
	switch mat {
	case "walnut", "oak", "cherry", "cedar", "ebony":
	default:
		return mcfftNormalizedOpts{}, fmt.Errorf("gen mesh coffeetable: unsupported material %q", opts.Material)
	}

	if math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) || opts.Width < 0 {
		return mcfftNormalizedOpts{}, fmt.Errorf("gen mesh coffeetable: width must be finite and >= 0, got %v", opts.Width)
	}
	if math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) || opts.Depth < 0 {
		return mcfftNormalizedOpts{}, fmt.Errorf("gen mesh coffeetable: depth must be finite and >= 0, got %v", opts.Depth)
	}
	if math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) || opts.Height < 0 {
		return mcfftNormalizedOpts{}, fmt.Errorf("gen mesh coffeetable: height must be finite and >= 0, got %v", opts.Height)
	}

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

	return mcfftNormalizedOpts{
		style:    style,
		material: mat,
		wood:     strings.EqualFold(strings.TrimSpace(opts.Top), "wood"),
		width:    w,
		depth:    d,
		height:   h,
		shelf:    opts.Shelf,
		drawer:   opts.Drawer,
		props:    opts.Props,
		seed:     opts.Seed,
	}, nil
}

type mcfftMaterials struct {
	wood       *mcfftSubmesh
	woodAccent *mcfftSubmesh
	glass      *mcfftSubmesh
	metal      *mcfftSubmesh
	brass      *mcfftSubmesh
	fabric     *mcfftSubmesh
	ceramic    *mcfftSubmesh
	book       *mcfftSubmesh
	pages      *mcfftSubmesh
}

type mcfftPalette struct {
	woodColor       [3]float64
	woodRough       float32
	woodAccentColor [3]float64
	woodAccentRough float32
}

func mcfftWoodPalette(preset string) mcfftPalette {
	switch preset {
	case "oak":
		return mcfftPalette{
			woodColor:       [3]float64{0.48, 0.34, 0.20},
			woodRough:       0.62,
			woodAccentColor: [3]float64{0.34, 0.23, 0.13},
			woodAccentRough: 0.68,
		}
	case "cherry":
		return mcfftPalette{
			woodColor:       [3]float64{0.44, 0.19, 0.12},
			woodRough:       0.46,
			woodAccentColor: [3]float64{0.32, 0.13, 0.08},
			woodAccentRough: 0.52,
		}
	case "cedar":
		return mcfftPalette{
			woodColor:       [3]float64{0.58, 0.39, 0.23},
			woodRough:       0.50,
			woodAccentColor: [3]float64{0.42, 0.27, 0.15},
			woodAccentRough: 0.58,
		}
	case "ebony":
		return mcfftPalette{
			woodColor:       [3]float64{0.13, 0.11, 0.10},
			woodRough:       0.40,
			woodAccentColor: [3]float64{0.22, 0.18, 0.15},
			woodAccentRough: 0.48,
		}
	default: // walnut
		return mcfftPalette{
			woodColor:       [3]float64{0.28, 0.18, 0.11},
			woodRough:       0.44,
			woodAccentColor: [3]float64{0.20, 0.12, 0.07},
			woodAccentRough: 0.52,
		}
	}
}

func mcfftBuild(opts mcfftOptions) (*scenemodel.Built, mcfftReport, error) {
	cfg, err := mcfftNormalizeOptions(opts)
	if err != nil {
		return nil, mcfftReport{}, err
	}

	mats := &mcfftMaterials{
		wood:       &mcfftSubmesh{},
		woodAccent: &mcfftSubmesh{},
		glass:      &mcfftSubmesh{},
		metal:      &mcfftSubmesh{},
		brass:      &mcfftSubmesh{},
		fabric:     &mcfftSubmesh{},
		ceramic:    &mcfftSubmesh{},
		book:       &mcfftSubmesh{},
		pages:      &mcfftSubmesh{},
	}
	rng := mcfftNewRNG(cfg.seed)

	var topSurfaceY float64
	switch cfg.style {
	case "modern":
		topSurfaceY = mcfftBuildModern(cfg, rng, mats)
	case "rustic":
		topSurfaceY = mcfftBuildRustic(cfg, rng, mats)
	case "kotatsu":
		topSurfaceY = mcfftBuildKotatsu(cfg, rng, mats)
	}

	if cfg.props {
		mcfftAddTabletopProps(cfg, topSurfaceY, rng, mats)
	}

	allSubs := []*mcfftSubmesh{
		mats.wood, mats.woodAccent, mats.glass, mats.metal,
		mats.brass, mats.fabric, mats.ceramic, mats.book, mats.pages,
	}

	// Ground cleanly onto Y = 0 and center horizontally on X/Z.
	curMin, curMax := mcfftComputeBounds(allSubs)
	if !math.IsInf(curMin[1], 1) {
		shiftX := -float32((curMin[0] + curMax[0]) * 0.5)
		shiftY := -float32(curMin[1])
		shiftZ := -float32((curMin[2] + curMax[2]) * 0.5)
		for _, sub := range allSubs {
			for i := range sub.positions {
				sub.positions[i].X += shiftX
				sub.positions[i].Y += shiftY
				sub.positions[i].Z += shiftZ
			}
		}
	}

	wp := mcfftWoodPalette(cfg.material)

	metalColor := [3]float64{0.18, 0.19, 0.21}
	metalRough, metalMetal := float32(0.42), float32(0.86)

	brassColor := [3]float64{0.78, 0.62, 0.28}
	brassRough, brassMetal := float32(0.28), float32(0.92)

	glassColor := [3]float64{0.72, 0.84, 0.86}
	glassRough, glassMetal := float32(0.06), float32(0.04)

	fabricColor := [3]float64{0.26, 0.29, 0.35}
	fabricRough, fabricMetal := float32(0.88), float32(0.01)

	ceramicColor := [3]float64{0.89, 0.87, 0.82}
	ceramicRough, ceramicMetal := float32(0.22), float32(0.02)

	bookColor := [3]float64{0.18, 0.30, 0.38}
	bookRough, bookMetal := float32(0.64), float32(0.02)

	pagesColor := [3]float64{0.92, 0.89, 0.81}
	pagesRough, pagesMetal := float32(0.85), float32(0.01)

	switch cfg.style {
	case "rustic":
		metalColor = [3]float64{0.12, 0.12, 0.13} // forged blackened iron
		metalRough, metalMetal = 0.56, 0.82
		brassColor = [3]float64{0.64, 0.49, 0.22} // antique aged brass
		brassRough, brassMetal = 0.38, 0.88
		ceramicColor = [3]float64{0.72, 0.64, 0.54} // warm stoneware
		ceramicRough = 0.34
		bookColor = [3]float64{0.38, 0.16, 0.14} // burgundy leather-bound volume
	case "kotatsu":
		metalColor = [3]float64{0.16, 0.16, 0.17} // matte heater cage steel
		metalRough, metalMetal = 0.48, 0.80
		fabricColor = [3]float64{0.19, 0.26, 0.36} // indigo-slate quilted futon
		fabricRough = 0.90
		ceramicColor = [3]float64{0.82, 0.84, 0.78} // celadon ceramic tea ware
		ceramicRough = 0.18
		bookColor = [3]float64{0.24, 0.34, 0.26} // moss cloth-bound book
	}

	type mcfftMatSpec struct {
		name  string
		mesh  *mcfftSubmesh
		color [3]float64
		alpha float32
		rough float32
		metal float32
	}

	specs := []mcfftMatSpec{
		{name: "coffeetable_wood", mesh: mats.wood, color: wp.woodColor, alpha: 1.0, rough: wp.woodRough, metal: 0.02},
		{name: "coffeetable_wood_accent", mesh: mats.woodAccent, color: wp.woodAccentColor, alpha: 1.0, rough: wp.woodAccentRough, metal: 0.02},
		{name: "coffeetable_glass", mesh: mats.glass, color: glassColor, alpha: 0.42, rough: glassRough, metal: glassMetal},
		{name: "coffeetable_metal", mesh: mats.metal, color: metalColor, alpha: 1.0, rough: metalRough, metal: metalMetal},
		{name: "coffeetable_brass", mesh: mats.brass, color: brassColor, alpha: 1.0, rough: brassRough, metal: brassMetal},
		{name: "coffeetable_fabric", mesh: mats.fabric, color: fabricColor, alpha: 1.0, rough: fabricRough, metal: fabricMetal},
		{name: "coffeetable_ceramic", mesh: mats.ceramic, color: ceramicColor, alpha: 1.0, rough: ceramicRough, metal: ceramicMetal},
		{name: "coffeetable_book", mesh: mats.book, color: bookColor, alpha: 1.0, rough: bookRough, metal: bookMetal},
		{name: "coffeetable_pages", mesh: mats.pages, color: pagesColor, alpha: 1.0, rough: pagesRough, metal: pagesMetal},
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
				W: s.alpha,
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
	node := scene3d.NewNode("coffeetable")
	if err := root.AddChild(node); err != nil {
		return nil, mcfftReport{}, fmt.Errorf("gen mesh coffeetable: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"coffeetable": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "coffeetable",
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

	cleanMin := mcfftCleanVec3(bMin)
	cleanMax := mcfftCleanVec3(bMax)

	rep := mcfftReport{
		Style:     cfg.style,
		Material:  cfg.material,
		Width:     mcfftCleanZero(cleanMax[0] - cleanMin[0]),
		Depth:     mcfftCleanZero(cleanMax[2] - cleanMin[2]),
		Height:    mcfftCleanZero(cleanMax[1] - cleanMin[1]),
		Shelf:     cfg.shelf,
		Drawer:    cfg.drawer,
		Props:     cfg.props,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: cleanMin,
		BoundsMax: cleanMax,
	}
	return built, rep, nil
}

func mcfftWriteGLB(outPath string, opts mcfftOptions) (mcfftReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mcfftReport{}, errors.New("gen mesh coffeetable: output path is required")
	}

	built, rep, err := mcfftBuild(opts)
	if err != nil {
		return mcfftReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mcfftReport{}, fmt.Errorf("gen mesh coffeetable: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mcfftReport{}, fmt.Errorf("gen mesh coffeetable: mkdir: %w", err)
	}
	if err := mcfftWriteFileAtomic(outPath, glbBytes); err != nil {
		return mcfftReport{}, fmt.Errorf("gen mesh coffeetable: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Style Builders ---

// mcfftBuildModern builds a mid-century modern glass & walnut living-room coffee table.
func mcfftBuildModern(cfg mcfftNormalizedOpts, rng *mcfftRNG, m *mcfftMaterials) float64 {
	w, d, h := cfg.width, cfg.depth, cfg.height

	railH := math.Min(0.052, h*0.16)
	railW := math.Min(0.052, math.Min(w, d)*0.11)
	topY := h
	apronBotY := topY - railH

	// 1. Mitered walnut outer tabletop frame with stepped glass rabbet.
	// Front & back long rails.
	for _, sz := range []float64{-1, 1} {
		rz := sz * (d*0.5 - railW*0.5)
		m.wood.addBox([3]float64{0, topY - railH*0.5, rz}, [3]float64{w, railH, railW})
		// Subtle beveled upper trim molding.
		m.wood.addBox([3]float64{0, topY - 0.004, sz * (d*0.5 - railW*0.42)}, [3]float64{w - 0.008, 0.008, railW * 0.84})
		// Inner lower rabbet ledge supporting glass pane.
		m.woodAccent.addBox([3]float64{0, topY - railH*0.62, sz * (d*0.5 - railW - 0.008)}, [3]float64{w - railW*2, railH * 0.42, 0.016})
	}
	// Left & right end rails.
	innerD := math.Max(0.04, d-railW*2)
	for _, sx := range []float64{-1, 1} {
		rx := sx * (w*0.5 - railW*0.5)
		// A hair's breadth between the rails keeps each a board of its own, with its grain along it.
		m.wood.addBox([3]float64{rx, topY - railH*0.5, 0}, [3]float64{railW, railH, innerD - 0.0006})
		m.woodAccent.addBox([3]float64{sx * (w*0.5 - railW - 0.008), topY - railH*0.62, 0}, [3]float64{0.016, railH * 0.42, innerD})
	}

	// 2. Tempered beveled glass inset tabletop.
	glassW := math.Max(0.06, w-railW*2+0.004)
	glassD := math.Max(0.06, d-railW*2+0.004)
	glassT := math.Min(0.014, railH*0.35)
	glassTopY := topY - 0.002
	if cfg.wood {
		// Boards side by side, each of its own grain, level with the frame.
		n := math.Max(2, math.Round(glassD/0.11))
		for i := range int(n) {
			bw := (glassD - 0.004) / n
			m.wood.addBox([3]float64{0, topY - 0.0005 - glassT*0.5, -(glassD-0.004)*0.5 + bw*(float64(i)+0.5)}, [3]float64{glassW - 0.0046, glassT, bw - 0.0012})
		}
	} else {
		m.glass.addBox([3]float64{0, glassTopY - glassT*0.5, 0}, [3]float64{glassW, glassT, glassD})

		// 4 small brushed-metal glass support clips at inner rabbet corners.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				cx := sx * (glassW*0.5 - 0.016)
				cz := sz * (glassD*0.5 - 0.016)
				m.metal.addBox([3]float64{cx, glassTopY - glassT - 0.004, cz}, [3]float64{0.024, 0.008, 0.024})
			}
		}
	}

	// 3. Four splayed tapered walnut legs with brushed brass ferrules and floor pads.
	legTopX := math.Max(0.05, w*0.5-railW-0.045)
	legTopZ := math.Max(0.05, d*0.5-railW-0.035)
	legBotX := math.Min(w*0.5-0.025, legTopX+math.Min(0.045, w*0.045))
	legBotZ := math.Min(d*0.5-0.025, legTopZ+math.Min(0.035, d*0.05))
	legRTop := math.Min(0.025, math.Min(w, d)*0.038)
	legRBot := legRTop * 0.64
	ferruleFrac := 0.16

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			pBot := [3]float64{sx * legBotX, 0.004, sz * legBotZ}
			pTop := [3]float64{sx * legTopX, apronBotY + 0.012, sz * legTopZ}
			pFerrule := mcfftLerp3(pBot, pTop, ferruleFrac)
			rMid := legRBot + (legRTop-legRBot)*ferruleFrac

			// Floor glide pad at Y=0.
			m.metal.addCylinder([3]float64{pBot[0], 0, pBot[2]}, pBot, legRBot*0.92, legRBot*0.92, 10, true, true)
			// Brushed brass ferrule.
			m.brass.addCylinder(pBot, pFerrule, legRBot, rMid, 12, true, true)
			// Tapered walnut shaft.
			m.wood.addCylinder(pFerrule, pTop, rMid*0.98, legRTop, 12, true, true)
			// Under-apron mounting gusset block.
			m.woodAccent.addBox([3]float64{sx * legTopX, apronBotY + 0.004, sz * legTopZ}, [3]float64{legRTop * 2.8, 0.026, legRTop * 2.8})
		}
	}

	// 4. Optional lower slatted walnut shelf.
	shelfY := h * 0.34
	if cfg.shelf && h >= 0.24 {
		tFrac := (shelfY - 0.004) / math.Max(0.05, apronBotY+0.008)
		sxPos := legBotX + (legTopX-legBotX)*tFrac
		szPos := legBotZ + (legTopZ-legBotZ)*tFrac
		barH := math.Min(0.024, h*0.065)
		barW := math.Min(0.028, math.Min(w, d)*0.05)

		// Front & back shelf stretcher rails.
		for _, sz := range []float64{-1, 1} {
			m.wood.addBox([3]float64{0, shelfY, sz * szPos}, [3]float64{sxPos*2 + barW*0.5, barH, barW})
		}
		// Left & right cross rails.
		for _, sx := range []float64{-1, 1} {
			m.wood.addBox([3]float64{sx * sxPos, shelfY, 0}, [3]float64{barW, barH, szPos*2 + barW*0.5})
		}
		// Evenly spaced longitudinal walnut slats.
		slatSpanZ := math.Max(0.06, szPos*2-barW*2)
		slatCount := int(math.Max(3, math.Floor(slatSpanZ/0.058)))
		slatD := (slatSpanZ / float64(slatCount)) * 0.62
		slatLen := math.Max(0.08, sxPos*2-barW)
		for i := 0; i < slatCount; i++ {
			f := (float64(i) + 0.5) / float64(slatCount)
			z := -slatSpanZ*0.5 + f*slatSpanZ
			m.woodAccent.addBox([3]float64{0, shelfY + barH*0.18, z}, [3]float64{slatLen, barH * 0.55, slatD})
		}
	}

	// 5. Optional floating under-top storage drawer with brushed brass bar pull.
	if cfg.drawer && h >= 0.26 {
		clearanceBot := shelfY + 0.055
		if !cfg.shelf {
			clearanceBot = h * 0.45
		}
		availH := apronBotY - clearanceBot
		if availH > 0.045 {
			drawerH := math.Min(0.095, availH*0.88)
			drawerW := math.Min(w*0.56, legTopX*1.75)
			drawerD := math.Min(d*0.72, legTopZ*1.85)
			drawerCenterY := apronBotY - drawerH*0.5 - 0.004

			// Subtle offset on one side or centered (centered for clean symmetry).
			_ = rng.float64()
			m.wood.addBox([3]float64{0, drawerCenterY, 0}, [3]float64{drawerW, drawerH, drawerD})
			// Side suspension brackets connecting drawer to apron.
			for _, sx := range []float64{-1, 1} {
				m.metal.addBox([3]float64{sx * (drawerW*0.5 + 0.008), apronBotY - 0.010, 0}, [3]float64{0.016, 0.020, drawerD * 0.88})
			}
			// Recessed drawer front face panel (+Z side).
			faceZ := drawerD*0.5 + 0.008
			m.woodAccent.addBox([3]float64{0, drawerCenterY, faceZ}, [3]float64{drawerW - 0.012, drawerH - 0.010, 0.016})
			// Brushed brass bar pull handle + twin standoffs.
			pullW := math.Min(0.14, drawerW*0.32)
			pullZ := faceZ + 0.024
			m.brass.addCylinder(
				[3]float64{-pullW * 0.5, drawerCenterY, pullZ},
				[3]float64{pullW * 0.5, drawerCenterY, pullZ},
				0.0055, 0.0055, 10, true, true,
			)
			for _, sx := range []float64{-1, 1} {
				m.brass.addCylinder(
					[3]float64{sx * (pullW * 0.36), drawerCenterY, faceZ + 0.006},
					[3]float64{sx * (pullW * 0.36), drawerCenterY, pullZ},
					0.0045, 0.0045, 8, true, true,
				)
			}
		}
	}

	return topY
}

// mcfftBuildRustic builds a rustic iron-banded reclaimed-timber trunk coffee table.
func mcfftBuildRustic(cfg mcfftNormalizedOpts, rng *mcfftRNG, m *mcfftMaterials) float64 {
	w, d, h := cfg.width, cfg.depth, cfg.height

	footH := math.Min(0.050, h*0.14)
	lidOverhang := math.Min(0.014, math.Min(w, d)*0.025)
	lidH := math.Min(0.068, h*0.18)
	bodyW := math.Max(0.16, w-lidOverhang*2)
	bodyD := math.Max(0.14, d-lidOverhang*2)
	bodyBotY := footH
	bodyTopY := h - lidH - 0.004 // narrow shadow seam under hinged lid
	bodyH := math.Max(0.08, bodyTopY-bodyBotY)

	// 1. Four sturdy beveled hardwood corner block feet at Y=0.
	footW := math.Min(0.085, bodyW*0.14)
	footD := math.Min(0.085, bodyD*0.18)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (bodyW*0.5 - footW*0.52)
			fz := sz * (bodyD*0.5 - footD*0.52)
			m.woodAccent.addTaperedBox(
				[3]float64{fx, 0, fz}, [3]float64{footW * 0.82, 0, footD * 0.82},
				[3]float64{fx, footH, fz}, [3]float64{footW, 0, footD},
				0,
			)
		}
	}

	// Optional lower base stretcher plinth / slatted shelf under the trunk skids.
	if cfg.shelf {
		plinthY := footH * 0.52
		for _, sz := range []float64{-1, 1} {
			m.woodAccent.addBox([3]float64{0, plinthY, sz * (bodyD*0.5 - footD*0.45)}, [3]float64{bodyW - footW*0.6, footH * 0.45, 0.028})
		}
		for _, sx := range []float64{-1, 1} {
			m.woodAccent.addBox([3]float64{sx * (bodyW*0.5 - footW*0.45), plinthY, 0}, [3]float64{0.028, footH * 0.45, bodyD - footD*0.6})
		}
		// Subtle lower recessed shelf slats.
		for _, f := range []float64{-0.26, 0.0, 0.26} {
			m.wood.addBox([3]float64{0, plinthY - 0.002, f * (bodyD - footD)}, [3]float64{bodyW - footW*1.2, 0.012, math.Min(0.065, bodyD*0.16)})
		}
	}

	// 2. Planked chest body: solid inner core + distinct horizontal exterior planks with seam grooves.
	m.woodAccent.addBox([3]float64{0, bodyBotY + bodyH*0.5, 0}, [3]float64{bodyW - 0.016, bodyH, bodyD - 0.016})
	plankRows := 4
	if bodyH < 0.20 {
		plankRows = 3
	}
	plankGap := 0.005
	plankH := (bodyH - plankGap*float64(plankRows-1)) / float64(plankRows)
	for r := 0; r < plankRows; r++ {
		py := bodyBotY + plankH*0.5 + float64(r)*(plankH+plankGap)
		jitter := (rng.float64() - 0.5) * 0.002
		// Front & back horizontal planks.
		for _, sz := range []float64{-1, 1} {
			m.wood.addBox([3]float64{0, py, sz * (bodyD*0.5 - 0.006 + jitter)}, [3]float64{bodyW, plankH, 0.016})
		}
		// Left & right side horizontal planks.
		for _, sx := range []float64{-1, 1} {
			m.wood.addBox([3]float64{sx * (bodyW*0.5 - 0.006 + jitter), py, 0}, [3]float64{0.016, plankH, bodyD})
		}
	}

	// 3. Hinged planked lid with subtle beveled crown.
	lidBotY := bodyTopY + 0.004
	lidBaseH := lidH * 0.72
	lidCrownH := lidH - lidBaseH
	m.woodAccent.addBox([3]float64{0, lidBotY + lidBaseH*0.5, 0}, [3]float64{w - 0.012, lidBaseH, d - 0.012})
	// Longitudinal top planks on the lid surface.
	lidPlanks := 4
	lidPlankGap := 0.004
	lidPlankD := (d - lidPlankGap*float64(lidPlanks-1)) / float64(lidPlanks)
	for i := 0; i < lidPlanks; i++ {
		pz := -d*0.5 + lidPlankD*0.5 + float64(i)*(lidPlankD+lidPlankGap)
		m.wood.addBox([3]float64{0, lidBotY + lidBaseH*0.5, pz}, [3]float64{w, lidBaseH, lidPlankD})
	}
	// Tapered chamfered top crown plate so tabletop props rest on a flat center plane at Y = h.
	m.wood.addTaperedBox(
		[3]float64{0, lidBotY + lidBaseH, 0}, [3]float64{w, 0, d},
		[3]float64{0, h, 0}, [3]float64{w - 0.028, 0, d - 0.028},
		0,
	)

	// 4. Forged blackened iron straps, corner protector brackets, rivets, and rear hinges.
	strapW := math.Min(0.044, w*0.048)
	strapT := 0.008
	bandXs := []float64{-bodyW * 0.34, 0, bodyW * 0.34}
	if w < 0.75 {
		bandXs = []float64{-bodyW * 0.28, bodyW * 0.28}
	}

	for _, bx := range bandXs {
		// Front & back vertical iron straps on body.
		for _, sz := range []float64{-1, 1} {
			m.metal.addBox([3]float64{bx, bodyBotY + bodyH*0.5, sz * (bodyD*0.5 + strapT*0.45)}, [3]float64{strapW, bodyH + 0.004, strapT})
			// Lid vertical iron band segments.
			m.metal.addBox([3]float64{bx, lidBotY + lidBaseH*0.5, sz * (d*0.5 + strapT*0.45)}, [3]float64{strapW, lidBaseH + 0.004, strapT})
			// Dome rivets along body strap.
			for _, rf := range []float64{0.18, 0.50, 0.82} {
				ry := bodyBotY + bodyH*rf
				m.metal.addDome([3]float64{bx, ry, sz * (bodyD*0.5 + strapT*0.85)}, [3]float64{0, 0, sz}, 0.007, 0.005, 8, 3)
			}
		}
		// Top lid iron strap spanning front-to-back across crown.
		m.metal.addBox([3]float64{bx, h + 0.0025, 0}, [3]float64{strapW, 0.005, d - 0.024})
		for _, rz := range []float64{-d * 0.36, 0, d * 0.36} {
			m.metal.addDome([3]float64{bx, h + 0.005, rz}, [3]float64{0, 1, 0}, 0.0065, 0.004, 8, 3)
		}
		// Rear iron barrel hinge bridging body and lid (-Z side).
		m.metal.addCylinder(
			[3]float64{bx - strapW*0.55, lidBotY, -d*0.5 - 0.008},
			[3]float64{bx + strapW*0.55, lidBotY, -d*0.5 - 0.008},
			0.009, 0.009, 10, true, true,
		)
	}

	// Horizontal perimeter iron rim bands (bottom of chest + lid base).
	for _, sz := range []float64{-1, 1} {
		m.metal.addBox([3]float64{0, bodyBotY + 0.016, sz * (bodyD*0.5 + strapT*0.4)}, [3]float64{bodyW + strapT*1.6, 0.028, strapT})
		m.metal.addBox([3]float64{0, lidBotY + 0.012, sz * (d*0.5 + strapT*0.4)}, [3]float64{w + strapT*1.6, 0.022, strapT})
	}
	for _, sx := range []float64{-1, 1} {
		m.metal.addBox([3]float64{sx * (bodyW*0.5 + strapT*0.4), bodyBotY + 0.016, 0}, [3]float64{strapT, 0.028, bodyD + strapT*1.6})
		m.metal.addBox([3]float64{sx * (w*0.5 + strapT*0.4), lidBotY + 0.012, 0}, [3]float64{strapT, 0.022, d + strapT*1.6})
	}

	// 8 forged iron corner protector L-brackets (4 on body bottom, 4 on lid top).
	brLen := math.Min(0.065, math.Min(w, d)*0.12)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			// Lower chest corner guards.
			m.metal.addBox([3]float64{sx * (bodyW*0.5 + 0.005), bodyBotY + brLen*0.55, sz * (bodyD*0.5 - brLen*0.45)}, [3]float64{0.010, brLen * 1.1, brLen})
			m.metal.addBox([3]float64{sx * (bodyW*0.5 - brLen*0.45), bodyBotY + brLen*0.55, sz * (bodyD*0.5 + 0.005)}, [3]float64{brLen, brLen * 1.1, 0.010})
			// Upper lid corner guards.
			m.metal.addBox([3]float64{sx * (w*0.5 + 0.005), lidBotY + lidBaseH*0.55, sz * (d*0.5 - brLen*0.42)}, [3]float64{0.010, lidBaseH * 1.05, brLen * 0.9})
			m.metal.addBox([3]float64{sx * (w*0.5 - brLen*0.42), lidBotY + lidBaseH*0.55, sz * (d*0.5 + 0.005)}, [3]float64{brLen * 0.9, lidBaseH * 1.05, 0.010})
		}
	}

	// Side forged-iron drop-ring bail handles (left & right ends).
	handleY := bodyBotY + bodyH*0.58
	for _, sx := range []float64{-1, 1} {
		px := sx * (bodyW*0.5 + 0.007)
		// Mounting backplate & pivot lug.
		m.metal.addBox([3]float64{px, handleY, 0}, [3]float64{0.010, 0.056, 0.095})
		m.metal.addCylinder(
			[3]float64{px + sx*0.010, handleY + 0.010, -0.022},
			[3]float64{px + sx*0.010, handleY + 0.010, 0.022},
			0.008, 0.008, 8, true, true,
		)
		// Hanging forged iron ring.
		m.metal.addTorus([3]float64{px + sx*0.015, handleY - 0.028, 0}, [3]float64{sx, 0.18, 0}, 0.036, 0.0075, 14, 6)
	}

	// 5. Optional antique brass front trunk clasps, central keyhole lockplate, and decorative studs.
	if cfg.drawer {
		frontZ := bodyD*0.5 + 0.012
		lidFrontZ := d*0.5 + 0.012
		// Central brass lock escutcheon plate & hasp.
		m.brass.addBox([3]float64{0, lidBotY - 0.038, frontZ}, [3]float64{0.072, 0.088, 0.010})
		m.brass.addBox([3]float64{0, lidBotY + 0.010, lidFrontZ}, [3]float64{0.044, 0.054, 0.012})
		// Keyhole recess detail (dark metal inset).
		m.metal.addBox([3]float64{0, lidBotY - 0.046, frontZ + 0.005}, [3]float64{0.008, 0.022, 0.004})
		m.metal.addCylinder(
			[3]float64{0, lidBotY - 0.034, frontZ + 0.003},
			[3]float64{0, lidBotY - 0.034, frontZ + 0.008},
			0.007, 0.007, 8, true, true,
		)
		// Twin side brass latch clasps straddling the lid seam.
		for _, sx := range []float64{-1, 1} {
			cx := sx * (bodyW * 0.22)
			m.brass.addBox([3]float64{cx, lidBotY - 0.026, frontZ}, [3]float64{0.038, 0.052, 0.010})
			m.brass.addBox([3]float64{cx, lidBotY + 0.014, lidFrontZ}, [3]float64{0.034, 0.042, 0.012})
			m.brass.addTorus([3]float64{cx, lidBotY - 0.016, frontZ + 0.008}, [3]float64{0, 0, 1}, 0.011, 0.0035, 10, 5)
		}
		// Row of brass studs along the lid front face.
		studCount := 6
		for i := 0; i < studCount; i++ {
			f := (float64(i) + 0.5) / float64(studCount)
			sx := -w*0.42 + f*(w*0.84)
			m.brass.addDome([3]float64{sx, lidBotY + lidBaseH*0.58, d*0.5 + 0.003}, [3]float64{0, 0, 1}, 0.0065, 0.0045, 8, 3)
		}
	}

	_ = lidCrownH
	return h
}

// mcfftBuildKotatsu builds a Japanese low kotatsu-style hardwood coffee table.
func mcfftBuildKotatsu(cfg mcfftNormalizedOpts, rng *mcfftRNG, m *mcfftMaterials) float64 {
	w, d, h := cfg.width, cfg.depth, cfg.height

	topSlabH := math.Min(0.034, h*0.11)
	overhang := math.Min(0.045, math.Min(w, d)*0.07)
	frameW := math.Max(0.18, w-overhang*2)
	frameD := math.Max(0.16, d-overhang*2)

	// Sub-frame sits beneath the removable tabletop (with thin gap for futon when shelf=true).
	blanketGap := 0.006
	if cfg.shelf {
		blanketGap = 0.016
	}
	subTopY := h - topSlabH - blanketGap
	apronH := math.Min(0.068, h*0.22)
	apronBotY := subTopY - apronH

	// 1. Removable two-piece bevel-edged hardwood tabletop slab.
	// Lower beveled edge under-slab.
	m.woodAccent.addTaperedBox(
		[3]float64{0, h - topSlabH, 0}, [3]float64{w - 0.020, 0, d - 0.020},
		[3]float64{0, h - topSlabH*0.42, 0}, [3]float64{w, 0, d},
		0,
	)
	// Upper flat tabletop surface slab.
	m.wood.addBox([3]float64{0, h - topSlabH*0.21, 0}, [3]float64{w, topSlabH * 0.42, d})
	// Subtle brass corner accent inlays flush with tabletop corners.
	inlaySz := math.Min(0.024, math.Min(w, d)*0.03)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			m.brass.addBox(
				[3]float64{sx * (w*0.5 - inlaySz*1.2), h + 0.0005, sz * (d*0.5 - inlaySz*1.2)},
				[3]float64{inlaySz, 0.002, inlaySz},
			)
		}
	}

	// 2. Four thick slightly tapered square-section mortise-and-tenon hardwood legs.
	legTopW := math.Min(0.068, math.Min(frameW, frameD)*0.11)
	legBotW := legTopW * 0.78
	legInsetX := frameW*0.5 - legTopW*0.5
	legInsetZ := frameD*0.5 - legTopW*0.5

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * legInsetX
			lz := sz * legInsetZ
			// Small dark floor glide pad at Y=0.
			m.woodAccent.addBox([3]float64{lx, 0.003, lz}, [3]float64{legBotW * 0.88, 0.006, legBotW * 0.88})
			// Tapered square hardwood leg.
			m.wood.addTaperedBox(
				[3]float64{lx, 0.006, lz}, [3]float64{legBotW, 0, legBotW},
				[3]float64{lx, subTopY, lz}, [3]float64{legTopW, 0, legTopW},
				0,
			)
			// Contrasting hardwood mortise-and-tenon joinery pegs on upper outer faces.
			pegY := subTopY - apronH*0.5
			m.woodAccent.addBox([3]float64{lx, pegY, lz + sz*(legTopW*0.5+0.001)}, [3]float64{0.010, 0.010, 0.004})
			m.woodAccent.addBox([3]float64{lx + sx*(legTopW*0.5+0.001), pegY, lz}, [3]float64{0.004, 0.010, 0.010})
		}
	}

	// 3. Deep hardwood apron rails & inner sub-frame deck.
	railT := math.Min(0.032, legTopW*0.52)
	for _, sz := range []float64{-1, 1} {
		m.wood.addBox([3]float64{0, subTopY - apronH*0.5, sz * legInsetZ}, [3]float64{frameW - legTopW*0.4, apronH, railT})
	}
	for _, sx := range []float64{-1, 1} {
		m.wood.addBox([3]float64{sx * legInsetX, subTopY - apronH*0.5, 0}, [3]float64{railT, apronH, frameD - legTopW*0.4})
	}
	// Recessed inner sub-frame mounting deck.
	m.woodAccent.addBox([3]float64{0, subTopY - 0.010, 0}, [3]float64{frameW - railT, 0.020, frameD - railT})

	// 4. Optional recessed under-table heater unit & protective slatted grille (-drawer=true).
	if cfg.drawer {
		heaterW := math.Min(0.32, frameW*0.42)
		heaterD := math.Min(0.32, frameD*0.46)
		heaterH := math.Min(0.044, apronH*0.72)
		heaterTopY := subTopY - 0.020
		heaterCenterY := heaterTopY - heaterH*0.5

		// Matte steel heater housing box.
		m.metal.addBox([3]float64{0, heaterCenterY, 0}, [3]float64{heaterW, heaterH, heaterD})
		// Protective parallel steel grille slats underneath the heater housing.
		grilleY := heaterTopY - heaterH - 0.005
		slats := 5
		for i := 0; i < slats; i++ {
			f := (float64(i) + 0.5) / float64(slats)
			gz := -heaterD*0.42 + f*(heaterD*0.84)
			m.metal.addBox([3]float64{0, grilleY, gz}, [3]float64{heaterW * 0.90, 0.006, 0.008})
		}
		// Warm brass/quartz emitter tube visible inside grille.
		m.brass.addCylinder(
			[3]float64{-heaterW * 0.34, grilleY + 0.008, 0},
			[3]float64{heaterW * 0.34, grilleY + 0.008, 0},
			0.008, 0.008, 10, true, true,
		)
		// Side temperature control dial box tucked under right apron rail.
		dialX := frameW*0.5 - railT - 0.032
		m.metal.addBox([3]float64{dialX, apronBotY + 0.016, 0}, [3]float64{0.044, 0.026, 0.056})
		m.brass.addCylinder(
			[3]float64{dialX, apronBotY + 0.003, 0},
			[3]float64{dialX, apronBotY - 0.008, 0},
			0.011, 0.010, 10, true, true,
		)
	}

	// 5. Optional quilted kotatsu futon blanket skirt draped neatly under the tabletop (-shelf=true).
	if cfg.shelf {
		blanketTopY := h - topSlabH
		drapeBotY := 0.008
		drapeTopW := w - 0.010
		drapeTopD := d - 0.010
		flare := math.Min(0.065, math.Min(w, d)*0.08)
		drapeBotW := drapeTopW + flare*2
		drapeBotD := drapeTopD + flare*2
		thick := 0.022

		// Soft quilted blanket layer sandwiched directly beneath the tabletop slab.
		m.fabric.addBox([3]float64{0, blanketTopY - blanketGap*0.5, 0}, [3]float64{drapeTopW, blanketGap, drapeTopD})

		// Segmented pleated drape skirts along all four sides so the silhouette reads as draped cloth.
		segX := 5
		segZ := 4
		for _, sz := range []float64{-1, 1} {
			for i := 0; i < segX; i++ {
				t0 := float64(i)/float64(segX) - 0.5
				t1 := float64(i+1)/float64(segX) - 0.5
				tm := (t0 + t1) * 0.5
				pleat := (math.Sin(float64(i)*1.9+rng.float64()*0.4) * 0.010)
				topX := tm * drapeTopW
				botX := tm * drapeBotW
				segTopW := drapeTopW/float64(segX) + 0.006
				segBotW := drapeBotW/float64(segX) + 0.008

				m.fabric.addTaperedBox(
					[3]float64{botX, drapeBotY, sz * (drapeBotD*0.5 + pleat)}, [3]float64{segBotW, 0, thick},
					[3]float64{topX, blanketTopY, sz * (drapeTopD * 0.5)}, [3]float64{segTopW, 0, thick * 0.85},
					0,
				)
			}
		}
		for _, sx := range []float64{-1, 1} {
			for i := 0; i < segZ; i++ {
				t0 := float64(i)/float64(segZ) - 0.5
				t1 := float64(i+1)/float64(segZ) - 0.5
				tm := (t0 + t1) * 0.5
				pleat := (math.Cos(float64(i)*2.1+rng.float64()*0.4) * 0.010)
				topZ := tm * drapeTopD
				botZ := tm * drapeBotD
				segTopD := drapeTopD/float64(segZ) + 0.006
				segBotD := drapeBotD/float64(segZ) + 0.008

				m.fabric.addTaperedBox(
					[3]float64{sx * (drapeBotW*0.5 + pleat), drapeBotY, botZ}, [3]float64{thick, 0, segBotD},
					[3]float64{sx * (drapeTopW * 0.5), blanketTopY, topZ}, [3]float64{thick * 0.85, 0, segTopD},
					0,
				)
			}
		}
		// Soft corner folds bridging adjacent blanket skirts.
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				m.fabric.addTaperedBox(
					[3]float64{sx * (drapeBotW * 0.5), drapeBotY, sz * (drapeBotD * 0.5)}, [3]float64{thick * 1.4, 0, thick * 1.4},
					[3]float64{sx * (drapeTopW * 0.5), blanketTopY, sz * (drapeTopD * 0.5)}, [3]float64{thick * 1.1, 0, thick * 1.1},
					0,
				)
			}
		}
	}

	return h
}

// mcfftAddTabletopProps places deterministic tabletop art books, a ceramic tray, and a mug/teacup.
func mcfftAddTabletopProps(cfg mcfftNormalizedOpts, topY float64, rng *mcfftRNG, m *mcfftMaterials) {
	w, d := cfg.width, cfg.depth
	// Scale prop cluster gently down if the table is unusually small.
	propScale := math.Min(1.0, math.Min(w/0.85, d/0.52))
	if propScale < 0.35 {
		propScale = 0.35
	}

	// 1. Stacked coffee-table hardcover books on the left-front quadrant.
	bookBaseX := -w*0.20 + (rng.float64()-0.5)*w*0.05
	bookBaseZ := d*0.04 + (rng.float64()-0.5)*d*0.06
	yaw1 := (rng.float64() - 0.5) * 0.24
	yaw2 := yaw1 + (rng.float64()-0.5)*0.28

	b1W, b1H, b1D := 0.24*propScale, 0.026*propScale, 0.18*propScale
	mcfftAddHardcoverBook(m, [3]float64{bookBaseX, topY, bookBaseZ}, b1W, b1H, b1D, yaw1)

	b2W, b2H, b2D := 0.20*propScale, 0.022*propScale, 0.15*propScale
	mcfftAddHardcoverBook(m, [3]float64{bookBaseX + 0.008*propScale, topY + b1H, bookBaseZ - 0.005*propScale}, b2W, b2H, b2D, yaw2)

	// 2. Ceramic serving tray on the right quadrant.
	trayX := w*0.20 + (rng.float64()-0.5)*w*0.04
	trayZ := -d*0.03 + (rng.float64()-0.5)*d*0.06
	trayW := 0.26 * propScale
	trayD := 0.19 * propScale
	trayBaseT := 0.008 * propScale
	trayRimH := 0.018 * propScale
	trayRimT := 0.010 * propScale

	// Tray bottom slab.
	m.ceramic.addBox([3]float64{trayX, topY + trayBaseT*0.5, trayZ}, [3]float64{trayW, trayBaseT, trayD})
	// Raised perimeter tray rim walls.
	for _, sz := range []float64{-1, 1} {
		m.ceramic.addBox([3]float64{trayX, topY + trayRimH*0.5, trayZ + sz*(trayD*0.5-trayRimT*0.5)}, [3]float64{trayW, trayRimH, trayRimT})
	}
	for _, sx := range []float64{-1, 1} {
		m.ceramic.addBox([3]float64{trayX + sx*(trayW*0.5-trayRimT*0.5), topY + trayRimH*0.5, trayZ}, [3]float64{trayRimT, trayRimH, trayD - trayRimT*2})
	}

	trayInnerY := topY + trayBaseT

	// 3. Ceramic mug / teacup sitting on the tray.
	mugX := trayX - trayW*0.18
	mugZ := trayZ + trayD*0.04
	mugR := 0.038 * propScale
	mugH := 0.082 * propScale
	if cfg.style == "kotatsu" {
		mugR = 0.034 * propScale
		mugH = 0.072 * propScale
	}

	// Mug outer body & rounded rim lip.
	m.ceramic.addCylinder(
		[3]float64{mugX, trayInnerY, mugZ},
		[3]float64{mugX, trayInnerY + mugH, mugZ},
		mugR*0.88, mugR, 14, true, false,
	)
	m.ceramic.addTorus(
		[3]float64{mugX, trayInnerY + mugH, mugZ},
		[3]float64{0, 1, 0},
		mugR*0.96, 0.0045*propScale, 14, 6,
	)
	// Dark coffee/tea surface disk recessed slightly below rim.
	m.woodAccent.addCylinder(
		[3]float64{mugX, trayInnerY + mugH*0.80, mugZ},
		[3]float64{mugX, trayInnerY + mugH*0.86, mugZ},
		mugR*0.88, mugR*0.88, 12, false, true,
	)

	// Curved mug handle loop (omitted for traditional handleless yunomi teacup on kotatsu).
	if cfg.style != "kotatsu" {
		handleR := mugH * 0.30
		handleCenter := [3]float64{mugX + mugR*0.95, trayInnerY + mugH*0.52, mugZ}
		segs := 8
		for i := 0; i < segs; i++ {
			a0 := -math.Pi*0.48 + (float64(i)/float64(segs))*math.Pi*0.96
			a1 := -math.Pi*0.48 + (float64(i+1)/float64(segs))*math.Pi*0.96
			p0 := [3]float64{handleCenter[0] + math.Cos(a0)*handleR, handleCenter[1] + math.Sin(a0)*handleR, mugZ}
			p1 := [3]float64{handleCenter[0] + math.Cos(a1)*handleR, handleCenter[1] + math.Sin(a1)*handleR, mugZ}
			m.ceramic.addCylinder(p0, p1, 0.0055*propScale, 0.0055*propScale, 6, true, true)
		}
	}

	// 4. Small coaster resting beside the mug on the tray.
	coasterX := trayX + trayW*0.20
	coasterZ := trayZ - trayD*0.06
	m.woodAccent.addCylinder(
		[3]float64{coasterX, trayInnerY, coasterZ},
		[3]float64{coasterX, trayInnerY + 0.005*propScale, coasterZ},
		0.042*propScale, 0.042*propScale, 14, true, true,
	)
}

func mcfftAddHardcoverBook(m *mcfftMaterials, baseCenter [3]float64, w, h, d, yaw float64) {
	coverT := math.Max(0.0025, h*0.14)
	cy := baseCenter[1] + h*0.5
	// Bottom & top hardcover boards.
	m.book.addYawBox([3]float64{baseCenter[0], baseCenter[1] + coverT*0.5, baseCenter[2]}, [3]float64{w, coverT, d}, yaw)
	m.book.addYawBox([3]float64{baseCenter[0], baseCenter[1] + h - coverT*0.5, baseCenter[2]}, [3]float64{w, coverT, d}, yaw)
	// Spine along -X edge in local book coordinates.
	ca, sa := math.Cos(yaw), math.Sin(yaw)
	spineOffset := -w*0.5 + coverT*0.6
	sx := baseCenter[0] + ca*spineOffset
	sz := baseCenter[2] - sa*spineOffset
	m.book.addYawBox([3]float64{sx, cy, sz}, [3]float64{coverT * 1.3, h, d}, yaw)
	// Recessed ivory page block between the covers.
	pageOff := coverT * 0.5
	px := baseCenter[0] + ca*pageOff
	pz := baseCenter[2] - sa*pageOff
	m.pages.addYawBox([3]float64{px, cy, pz}, [3]float64{w - coverT*2.2, h - coverT*1.9, d - coverT*2.0}, yaw)
}

// --- Submesh Geometry Helpers ---

type mcfftSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mcfftSubmesh) addTri(a, b, c [3]float64, uva, uvb, uvc [2]float64) {
	ab := mcfftSub3(b, a)
	ac := mcfftSub3(c, a)
	n := mcfftCross3(ab, ac)
	l := mcfftLen3(n)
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

func (s *mcfftSubmesh) addQuad(a, b, c, d [3]float64, uva, uvb, uvc, uvd [2]float64) {
	s.addTri(a, b, c, uva, uvb, uvc)
	s.addTri(a, c, d, uva, uvc, uvd)
}

func (s *mcfftSubmesh) addBox(center, size [3]float64) {
	s.addOrientedBox(center, [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}, size)
}

func (s *mcfftSubmesh) addYawBox(center, size [3]float64, yaw float64) {
	ca, sa := math.Cos(yaw), math.Sin(yaw)
	right := [3]float64{ca, 0, -sa}
	up := [3]float64{0, 1, 0}
	fwd := [3]float64{sa, 0, ca}
	s.addOrientedBox(center, right, up, fwd, size)
}

func (s *mcfftSubmesh) addOrientedBox(center, right, up, fwd, size [3]float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	r := mcfftNorm3(right)
	u := mcfftNorm3(up)
	f := mcfftNorm3(fwd)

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

func (s *mcfftSubmesh) addTaperedBox(centerBot, sizeBot, centerTop, sizeTop [3]float64, yaw float64) {
	ca, sa := math.Cos(yaw), math.Sin(yaw)
	pt := func(c [3]float64, hx, hz, sx, sz float64) [3]float64 {
		lx := sx * hx
		lz := sz * hz
		return [3]float64{
			c[0] + ca*lx + sa*lz,
			c[1],
			c[2] - sa*lx + ca*lz,
		}
	}

	hx0, hz0 := sizeBot[0]*0.5, sizeBot[2]*0.5
	hx1, hz1 := sizeTop[0]*0.5, sizeTop[2]*0.5

	b0 := pt(centerBot, hx0, hz0, -1, -1)
	b1 := pt(centerBot, hx0, hz0, 1, -1)
	b2 := pt(centerBot, hx0, hz0, 1, 1)
	b3 := pt(centerBot, hx0, hz0, -1, 1)

	t0 := pt(centerTop, hx1, hz1, -1, -1)
	t1 := pt(centerTop, hx1, hz1, 1, -1)
	t2 := pt(centerTop, hx1, hz1, 1, 1)
	t3 := pt(centerTop, hx1, hz1, -1, 1)

	uv00, uv10, uv11, uv01 := [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1}
	s.addQuad(b3, b2, t2, t3, uv00, uv10, uv11, uv01) // +Z
	s.addQuad(b1, b0, t0, t1, uv00, uv10, uv11, uv01) // -Z
	s.addQuad(b2, b1, t1, t2, uv00, uv10, uv11, uv01) // +X
	s.addQuad(b0, b3, t3, t0, uv00, uv10, uv11, uv01) // -X
	s.addQuad(t3, t2, t1, t0, uv00, uv10, uv11, uv01) // +Y
	s.addQuad(b0, b1, b2, b3, uv00, uv10, uv11, uv01) // -Y
}

func (s *mcfftSubmesh) addCylinder(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 4 {
		segs = 4
	}
	diff := mcfftSub3(p1, p0)
	length := mcfftLen3(diff)
	if length < 1e-9 {
		return
	}
	ax := [3]float64{diff[0] / length, diff[1] / length, diff[2] / length}
	u, v := mcfftOrthoBasis(ax)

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

func (s *mcfftSubmesh) addTorus(center, axis [3]float64, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	ax := mcfftNorm3(axis)
	u, v := mcfftOrthoBasis(ax)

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

func (s *mcfftSubmesh) addDome(center, axis [3]float64, radius, height float64, segs, rings int) {
	if segs < 6 {
		segs = 6
	}
	if rings < 2 {
		rings = 2
	}
	ax := mcfftNorm3(axis)
	u, v := mcfftOrthoBasis(ax)
	apex := [3]float64{center[0] + ax[0]*height, center[1] + ax[1]*height, center[2] + ax[2]*height}

	ringPt := func(rIdx, sIdx int) [3]float64 {
		phi := (float64(rIdx) / float64(rings)) * (math.Pi * 0.5)
		r := math.Cos(phi) * radius
		hOff := math.Sin(phi) * height
		ang := float64(sIdx%segs) * (2 * math.Pi / float64(segs))
		ca, sa := math.Cos(ang), math.Sin(ang)
		return [3]float64{
			center[0] + (u[0]*ca+v[0]*sa)*r + ax[0]*hOff,
			center[1] + (u[1]*ca+v[1]*sa)*r + ax[1]*hOff,
			center[2] + (u[2]*ca+v[2]*sa)*r + ax[2]*hOff,
		}
	}

	for r := 0; r < rings-1; r++ {
		v0 := float64(r) / float64(rings)
		v1 := float64(r+1) / float64(rings)
		for i := 0; i < segs; i++ {
			u0 := float64(i) / float64(segs)
			u1 := float64(i+1) / float64(segs)
			s.addQuad(
				ringPt(r, i), ringPt(r, i+1), ringPt(r+1, i+1), ringPt(r+1, i),
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1},
			)
		}
	}
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		s.addTri(ringPt(rings-1, i), ringPt(rings-1, i+1), apex, [2]float64{u0, 0.9}, [2]float64{u1, 0.9}, [2]float64{0.5, 1.0})
	}
}

// --- Math, Bounds, PRNG, and IO Utilities ---

func mcfftComputeBounds(subs []*mcfftSubmesh) ([3]float64, [3]float64) {
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, sub := range subs {
		for _, v := range sub.positions {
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
	return bMin, bMax
}

func mcfftSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mcfftLerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mcfftCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mcfftLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mcfftNorm3(a [3]float64) [3]float64 {
	l := mcfftLen3(a)
	if l < 1e-12 {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mcfftOrthoBasis(axis [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(axis[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := mcfftNorm3(mcfftCross3(ref, axis))
	v := mcfftNorm3(mcfftCross3(axis, u))
	return u, v
}

type mcfftRNG struct {
	state uint64
}

func mcfftNewRNG(seed int64) *mcfftRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mcfftRNG{state: s}
}

func (r *mcfftRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mcfftRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mcfftCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mcfftCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mcfftCleanZero(v[0]), mcfftCleanZero(v[1]), mcfftCleanZero(v[2])}
}

func mcfftWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshcoffeetable-*.tmp")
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
