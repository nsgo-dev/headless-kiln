package meshpo

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"math/rand"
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
	mptnrDefaultStyle = "apothecary"
	mptnrDefaultFill  = 0.85
	mptnrDefaultLit   = true
	mptnrDefaultSeed  = int64(1)

	mptnrMinWidth  = 0.45
	mptnrMaxWidth  = 3.50
	mptnrMinDepth  = 0.25
	mptnrMaxDepth  = 1.80
	mptnrMinHeight = 0.45
	mptnrMaxHeight = 2.60
)

var MeshpotionrackCommand = &clikit.Command{
	Name:    "meshpotionrack",
	Summary: "Generate procedural RPG alchemy potion rack GLBs (apothecary counter rack, arcane brass carousel, witch's gnarled shelf)",
	Define:  mptnrDefine,
}

type mptnrOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Fill   float64
	Lit    bool
	Seed   int64
}

type mptnrReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Fill      float64    `json:"fill"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Bottles   int        `json:"bottles"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mptnrResult struct {
	clikit.Result
	mptnrReport
}

func mptnrStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "arcane":
		return 0.88, 0.88, 1.56
	case "witch":
		return 1.24, 0.48, 1.72
	default: // apothecary
		return 1.16, 0.46, 1.48
	}
}

func mptnrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		fill    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mptnrDefaultStyle, "rack `style`: apothecary, arcane, or witch")
	fs.Float64Var(&width, "width", 0, "overall rack `width` in meters (0 = style default)")
	fs.Float64Var(&depth, "depth", 0, "overall rack `depth` in meters (0 = style default)")
	fs.Float64Var(&height, "height", 0, "overall rack `height` in meters (0 = style default)")
	fs.Float64Var(&fill, "fill", mptnrDefaultFill, "bottle fill `density` in [0.0, 1.0]")
	fs.BoolVar(&lit, "lit", mptnrDefaultLit, "enable glowing luminescent potion liquids (ruby, emerald, mana-blue, amber) and candle flames")
	fs.Int64Var(&seed, "seed", mptnrDefaultSeed, "deterministic PRNG `seed` for bottle placement, shapes, colors, and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh potionrack takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh potionrack needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "apothecary", "arcane", "witch":
		default:
			return clikit.Usagef("-style must be apothecary, arcane, or witch, got %q", style)
		}

		defW, defD, defH := mptnrStyleDefaults(style)
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if width == 0 {
			width = defW
		} else if width < mptnrMinWidth || width > mptnrMaxWidth {
			return clikit.Usagef("-width must be in [%.2f, %.2f], got %.2f", mptnrMinWidth, mptnrMaxWidth, width)
		}

		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if depth == 0 {
			depth = defD
		} else if depth < mptnrMinDepth || depth > mptnrMaxDepth {
			return clikit.Usagef("-depth must be in [%.2f, %.2f], got %.2f", mptnrMinDepth, mptnrMaxDepth, depth)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if height == 0 {
			height = defH
		} else if height < mptnrMinHeight || height > mptnrMaxHeight {
			return clikit.Usagef("-height must be in [%.2f, %.2f], got %.2f", mptnrMinHeight, mptnrMaxHeight, height)
		}

		if math.IsNaN(fill) || math.IsInf(fill, 0) || fill < 0 || fill > 1 {
			return clikit.Usagef("-fill must be in [0.0, 1.0], got %v", fill)
		}

		opts := mptnrOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Fill:   fill,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mptnrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mptnrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshpotionrack"},
			mptnrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, fill=%.2f, lit=%t, bottles=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Fill, rep.Lit, rep.Bottles, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mptnrSlots groups the 10 PBR material buckets for an alchemy potion rack.
type mptnrSlots struct {
	wood    mptnrBuilder // dark oak, walnut, or gnarled weathered timber
	metal   mptnrBuilder // burnished brass fittings, astrolabe rings, or wrought-iron hooks/straps
	glass   mptnrBuilder // clear/tinted blown glass potion bottles, flasks, vials, decanters
	cork    mptnrBuilder // cork stoppers, twine ties, wooden pestle
	prop    mptnrBuilder // parchment labels, wax seals, ceramic mortar, bleached skull, candle wax
	herb    mptnrBuilder // dried herb bundles and botanical foliage
	ruby    mptnrBuilder // glowing ruby healing potion liquid
	emerald mptnrBuilder // glowing emerald poison/antidote liquid & bubbles
	mana    mptnrBuilder // glowing sapphire mana elixir liquid & astrolabe core
	amber   mptnrBuilder // glowing golden amber elixir liquid & warm candle flames
}

func (s *mptnrSlots) liquidBucket(colorIdx int) *mptnrBuilder {
	switch colorIdx % 4 {
	case 0:
		return &s.ruby
	case 1:
		return &s.emerald
	case 2:
		return &s.mana
	default:
		return &s.amber
	}
}

func mptnrBuild(opts mptnrOptions) (*scenemodel.Built, mptnrReport, error) {
	if opts.Width < mptnrMinWidth || opts.Width > mptnrMaxWidth || math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) {
		return nil, mptnrReport{}, fmt.Errorf("gen mesh potionrack: width must be in [%.2f, %.2f]", mptnrMinWidth, mptnrMaxWidth)
	}
	if opts.Depth < mptnrMinDepth || opts.Depth > mptnrMaxDepth || math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) {
		return nil, mptnrReport{}, fmt.Errorf("gen mesh potionrack: depth must be in [%.2f, %.2f]", mptnrMinDepth, mptnrMaxDepth)
	}
	if opts.Height < mptnrMinHeight || opts.Height > mptnrMaxHeight || math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) {
		return nil, mptnrReport{}, fmt.Errorf("gen mesh potionrack: height must be in [%.2f, %.2f]", mptnrMinHeight, mptnrMaxHeight)
	}
	if opts.Fill < 0 || opts.Fill > 1 || math.IsNaN(opts.Fill) || math.IsInf(opts.Fill, 0) {
		return nil, mptnrReport{}, errors.New("gen mesh potionrack: fill must be in [0.0, 1.0]")
	}

	rng := rand.New(rand.NewSource(opts.Seed))
	var s mptnrSlots
	var bottles int

	switch opts.Style {
	case "apothecary":
		bottles = mptnrBuildApothecary(&s, opts, rng)
	case "arcane":
		bottles = mptnrBuildArcane(&s, opts, rng)
	case "witch":
		bottles = mptnrBuildWitch(&s, opts, rng)
	default:
		return nil, mptnrReport{}, fmt.Errorf("gen mesh potionrack: unknown style %q", opts.Style)
	}

	builders := []*mptnrBuilder{
		&s.wood, &s.metal, &s.glass, &s.cork, &s.prop,
		&s.herb, &s.ruby, &s.emerald, &s.mana, &s.amber,
	}
	minY := math.Inf(1)
	for _, b := range builders {
		for _, p := range b.pos {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return nil, mptnrReport{}, errors.New("gen mesh potionrack: generated empty geometry")
	}

	for _, b := range builders {
		b.translateY(-minY)
	}

	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	totalVerts := 0
	totalTris := 0
	for _, b := range builders {
		for _, p := range b.pos {
			x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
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

	mats := mptnrMaterials(opts.Style, opts.Lit)
	parts := make([]scenemodel.Part, 0, len(builders))
	matNames := make([]string, 0, len(builders))
	meshID := uint32(1)
	for i, b := range builders {
		if len(b.pos) == 0 || len(b.idx) == 0 {
			continue
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       b.toMesh(),
			MeshID:     meshID,
			MaterialID: meshID,
			Material:   mats[i],
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		matNames = append(matNames, mats[i].Name)
		meshID++
	}

	nodeName := "potionrack_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mptnrReport{}, fmt.Errorf("gen mesh potionrack: attach node: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layerRoot},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mptnrReport{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Fill:      opts.Fill,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Bottles:   bottles,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mptnrCleanVec3(bMin),
		BoundsMax: mptnrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mptnrWriteGLB(outPath string, opts mptnrOptions) (mptnrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mptnrReport{}, errors.New("gen mesh potionrack: output path is required")
	}

	built, rep, err := mptnrBuild(opts)
	if err != nil {
		return mptnrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mptnrReport{}, fmt.Errorf("gen mesh potionrack: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mptnrReport{}, fmt.Errorf("gen mesh potionrack: mkdir: %w", err)
	}
	if err := mptnrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mptnrReport{}, fmt.Errorf("gen mesh potionrack: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mptnrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpotionrack-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}

// mptnrMaterials returns the 10 PBR materials ordered as:
// [0] wood, [1] metal, [2] glass, [3] cork, [4] prop,
// [5] herb, [6] ruby, [7] emerald, [8] mana, [9] amber.
func mptnrMaterials(style string, lit bool) [10]scenemodel.Material {
	woodCol := math3d.Vec4{X: 0.21, Y: 0.12, Z: 0.06, W: 1} // dark aged oak
	woodRough := float32(0.50)

	metalCol := math3d.Vec4{X: 0.78, Y: 0.60, Z: 0.24, W: 1} // burnished brass
	metalRough := float32(0.28)

	glassCol := math3d.Vec4{X: 0.80, Y: 0.89, Z: 0.88, W: 0.52} // blown apothecary glass
	corkCol := math3d.Vec4{X: 0.58, Y: 0.40, Z: 0.22, W: 1}     // natural cork & twine
	propCol := math3d.Vec4{X: 0.86, Y: 0.81, Z: 0.70, W: 1}     // parchment, mortar stone, bone/wax
	herbCol := math3d.Vec4{X: 0.25, Y: 0.36, Z: 0.17, W: 1}     // dried sage & botanical herbs

	rubyCol := math3d.Vec4{X: 0.88, Y: 0.12, Z: 0.18, W: 1}
	emeraldCol := math3d.Vec4{X: 0.14, Y: 0.82, Z: 0.34, W: 1}
	manaCol := math3d.Vec4{X: 0.16, Y: 0.56, Z: 0.96, W: 1}
	amberCol := math3d.Vec4{X: 0.96, Y: 0.68, Z: 0.16, W: 1}

	rubyEm := math3d.Vec3{X: 1.90, Y: 0.22, Z: 0.32}
	emeraldEm := math3d.Vec3{X: 0.24, Y: 1.75, Z: 0.55}
	manaEm := math3d.Vec3{X: 0.28, Y: 1.15, Z: 2.25}
	amberEm := math3d.Vec3{X: 2.15, Y: 1.32, Z: 0.26}

	switch style {
	case "arcane":
		woodCol = math3d.Vec4{X: 0.24, Y: 0.13, Z: 0.08, W: 1} // polished dark walnut
		woodRough = 0.38
		metalCol = math3d.Vec4{X: 0.86, Y: 0.68, Z: 0.26, W: 1} // bright alchemical brass
		metalRough = 0.22
		glassCol = math3d.Vec4{X: 0.84, Y: 0.91, Z: 0.96, W: 0.48}
	case "witch":
		woodCol = math3d.Vec4{X: 0.15, Y: 0.11, Z: 0.09, W: 1} // weathered gnarled timber
		woodRough = 0.72
		metalCol = math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1} // dark wrought iron
		metalRough = 0.46
		glassCol = math3d.Vec4{X: 0.74, Y: 0.84, Z: 0.78, W: 0.54}
		propCol = math3d.Vec4{X: 0.85, Y: 0.80, Z: 0.68, W: 1} // aged bone & tallow wax
		herbCol = math3d.Vec4{X: 0.22, Y: 0.31, Z: 0.15, W: 1} // dried swamp herbs
	}

	if !lit {
		rubyEm = math3d.Vec3{}
		emeraldEm = math3d.Vec3{}
		manaEm = math3d.Vec3{}
		amberEm = math3d.Vec3{}
	}

	return [10]scenemodel.Material{
		{Name: "rack_wood", DoubleSided: true, BaseColor: woodCol, Metallic: 0.04, Roughness: woodRough},
		{Name: "rack_metal", BaseColor: metalCol, Metallic: 0.88, Roughness: metalRough},
		{Name: "potion_glass", BaseColor: glassCol, Metallic: 0.06, Roughness: 0.08},
		{Name: "bottle_cork", BaseColor: corkCol, Metallic: 0.0, Roughness: 0.84},
		{Name: "rack_prop", BaseColor: propCol, Metallic: 0.02, Roughness: 0.68},
		{Name: "dried_herb", BaseColor: herbCol, Metallic: 0.0, Roughness: 0.86},
		{Name: "potion_ruby", BaseColor: rubyCol, Metallic: 0.05, Roughness: 0.16, Emissive: rubyEm},
		{Name: "potion_emerald", BaseColor: emeraldCol, Metallic: 0.05, Roughness: 0.16, Emissive: emeraldEm},
		{Name: "potion_mana", BaseColor: manaCol, Metallic: 0.05, Roughness: 0.16, Emissive: manaEm},
		{Name: "potion_amber", BaseColor: amberCol, Metallic: 0.05, Roughness: 0.16, Emissive: amberEm},
	}
}

// ---------------------------------------------------------------------------
// Style 1: Apothecary Shop Counter Rack
// ---------------------------------------------------------------------------

func mptnrBuildApothecary(s *mptnrSlots, opts mptnrOptions, rng *rand.Rand) int {
	W, D, H := opts.Width, opts.Depth, opts.Height

	footH := math.Min(0.06, H*0.045)
	baseH := H * 0.34
	counterY := footH + baseH
	sideT := math.Max(0.032, math.Min(0.055, W*0.04))
	backT := 0.022

	// Turned bun feet at the 4 corners.
	footInsetX := W*0.5 - sideT*0.9
	footInsetZ := D*0.5 - 0.045
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			s.wood.addLathe([][2]float64{
				{0.024, 0},
				{0.036, footH * 0.35},
				{0.034, footH * 0.70},
				{0.026, footH},
			}, 10, [3]float64{sx * footInsetX, 0, sz * footInsetZ})
		}
	}

	// Lower apothecary herb drawer cabinet carcass.
	cabW := W - 0.02
	cabD := D - 0.02
	s.wood.addBox([3]float64{0, footH + baseH*0.5, 0}, [3]float64{cabW, baseH, cabD}, 0)

	// Molded counter ledge overhanging the front for mortar-and-pestle & prep space.
	ledgeT := 0.034
	ledgeD := D + 0.08
	ledgeZ := 0.03
	s.wood.addBox([3]float64{0, counterY + ledgeT*0.5, ledgeZ}, [3]float64{W + 0.04, ledgeT, ledgeD}, 0)
	// Decorative brass trim strip along the front edge of the counter.
	s.metal.addBox([3]float64{0, counterY + ledgeT*0.5, ledgeZ + ledgeD*0.5 + 0.003}, [3]float64{W + 0.042, 0.010, 0.006}, 0)

	// Front apothecary herb drawers (2 rows x N columns) with brass cup pulls and parchment labels.
	cols := int(math.Round(W / 0.28))
	if cols < 2 {
		cols = 2
	}
	if cols > 6 {
		cols = 6
	}
	rows := 2
	drawerPadX := 0.032
	drawerPadY := 0.026
	innerW := cabW - drawerPadX*2
	innerH := baseH - drawerPadY*2
	cellW := innerW / float64(cols)
	cellH := innerH / float64(rows)
	frontZ := cabD * 0.5

	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			cx := -innerW*0.5 + (float64(c)+0.5)*cellW
			cy := footH + drawerPadY + (float64(r)+0.5)*cellH
			dw := cellW - 0.014
			dh := cellH - 0.014
			// Raised drawer front panel.
			s.wood.addBox([3]float64{cx, cy, frontZ + 0.008}, [3]float64{dw, dh, 0.016}, 0)
			// Parchment herb label plate in upper portion.
			lblW := math.Min(dw*0.62, 0.095)
			lblH := math.Min(dh*0.26, 0.028)
			s.prop.addBox([3]float64{cx, cy + dh*0.18, frontZ + 0.018}, [3]float64{lblW, lblH, 0.004}, 0)
			// Brass label frame corners + cup pull handle below.
			s.metal.addBox([3]float64{cx, cy + dh*0.18, frontZ + 0.017}, [3]float64{lblW + 0.008, lblH + 0.006, 0.003}, 0)
			s.metal.addBox([3]float64{cx, cy - dh*0.16, frontZ + 0.024}, [3]float64{math.Min(dw*0.36, 0.048), 0.012, 0.014}, 0)
			s.metal.addSphere([3]float64{cx, cy - dh*0.16, frontZ + 0.031}, 0.007, 8, 6)
		}
	}

	// Upper tiered display hutch rising from the back portion of the counter.
	shelfTopY := counterY + ledgeT
	upperH := H - shelfTopY
	hutchD := math.Max(0.18, D*0.62)
	hutchBackZ := -cabD*0.5 + backT*0.5
	hutchCenterZ := -cabD*0.5 + hutchD*0.5

	// Slatted oak back panel.
	s.wood.addBox([3]float64{0, shelfTopY + upperH*0.5, hutchBackZ}, [3]float64{W - sideT, upperH - 0.03, backT}, 0)
	// Vertical back trim stiles.
	for i := 0; i <= cols; i++ {
		sx := -innerW*0.5 + float64(i)*cellW
		s.wood.addBox([3]float64{sx, shelfTopY + upperH*0.5, hutchBackZ + backT*0.6}, [3]float64{0.014, upperH - 0.04, 0.008}, 0)
	}

	// Left and right side uprights + decorative curved front corbels.
	for _, sx := range []float64{-1, 1} {
		ux := sx * (W*0.5 - sideT*0.5)
		s.wood.addBox([3]float64{ux, shelfTopY + upperH*0.5, hutchCenterZ}, [3]float64{sideT, upperH, hutchD}, 0)
		// Front corbel support under counter ledge.
		s.wood.addTiltedBox([3]float64{ux, counterY - 0.04, frontZ + 0.025}, [3]float64{sideT * 0.85, 0.08, 0.045}, 0.42, 0, 0)
		// Brass corner reinforcement bracket at top of upright.
		s.metal.addBox([3]float64{ux, H - 0.04, hutchCenterZ + hutchD*0.5 + 0.003}, [3]float64{sideT * 0.9, 0.045, 0.006}, 0)
	}

	// Crown cornice & arched pediment at top of rack.
	corniceH := 0.042
	s.wood.addBox([3]float64{0, H - corniceH*0.5, hutchCenterZ + 0.012}, [3]float64{W + 0.05, corniceH, hutchD + 0.04}, 0)
	s.wood.addArchRib(
		[3]float64{-W * 0.36, H - 0.005, hutchCenterZ + hutchD*0.5 - 0.01},
		[3]float64{W * 0.36, H - 0.005, hutchCenterZ + hutchD*0.5 - 0.01},
		math.Min(0.08, upperH*0.09), 0.016, 10,
	)
	// Brass apothecary emblem medallion on the pediment center.
	s.metal.addTorus([3]float64{0, H + math.Min(0.032, upperH*0.035), hutchCenterZ + hutchD*0.5 + 0.005}, 0.026, 0.006, math.Pi*0.5, 0, 0, 14, 6)

	// 3 tiered display shelves with slotted bottle-retaining rails.
	numTiers := 3
	if upperH < 0.55 {
		numTiers = 2
	}
	tierSpan := (upperH - corniceH - 0.06) / float64(numTiers)
	shelfSpanW := W - sideT*2 - 0.01
	bottles := 0
	colorCursor := int(rng.Intn(4))

	for t := 0; t < numTiers; t++ {
		// Stepped depth: lower shelf slightly deeper than upper shelf.
		tierD := hutchD * (0.96 - float64(t)*0.08)
		tierZ := hutchBackZ + backT*0.5 + tierD*0.5
		ty := shelfTopY + 0.02 + float64(t)*tierSpan
		if t == 0 {
			ty = shelfTopY + 0.008 // lowest tier sits right above counter
		}
		shelfThick := 0.020
		s.wood.addBox([3]float64{0, ty + shelfThick*0.5, tierZ}, [3]float64{shelfSpanW, shelfThick, tierD}, 0)

		// Slotted bottle-retaining rail along the front edge of the shelf.
		railY := ty + shelfThick + 0.032
		railZ := tierZ + tierD*0.5 - 0.012
		s.wood.addBox([3]float64{0, railY, railZ}, [3]float64{shelfSpanW, 0.012, 0.010}, 0)
		// Brass end sockets for the rail.
		for _, sx := range []float64{-1, 1} {
			s.metal.addBox([3]float64{sx * (shelfSpanW*0.5 - 0.006), railY, railZ}, [3]float64{0.014, 0.018, 0.016}, 0)
		}

		// Compute bottle slot positions across the shelf width.
		slotPitch := 0.105
		slots := int(math.Floor((shelfSpanW - 0.04) / slotPitch))
		if slots < 2 {
			slots = 2
		}
		actualPitch := (shelfSpanW - 0.04) / float64(slots)
		startX := -shelfSpanW*0.5 + 0.02 + actualPitch*0.5

		// Add vertical wooden divider pegs creating slotted cradles along the rail.
		for i := 0; i <= slots; i++ {
			px := -shelfSpanW*0.5 + 0.02 + float64(i)*actualPitch
			s.wood.addCylinder(
				[3]float64{px, ty + shelfThick, railZ},
				[3]float64{px, railY + 0.008, railZ},
				0.005, 0.005, 6, false, true,
			)
		}

		maxBottleH := math.Min(tierSpan-0.045, 0.21)
		if maxBottleH < 0.09 {
			maxBottleH = 0.09
		}
		for i := 0; i < slots; i++ {
			if opts.Fill <= 0 || rng.Float64() > opts.Fill {
				continue
			}
			bx := startX + float64(i)*actualPitch + (rng.Float64()-0.5)*0.010
			bz := tierZ + (rng.Float64()-0.5)*0.014
			bScale := (0.78 + rng.Float64()*0.30) * (maxBottleH / 0.16)
			if bScale > 1.22 {
				bScale = 1.22
			}
			if bScale < 0.55 {
				bScale = 0.55
			}
			bType := (t + i + rng.Intn(4)) % 4
			cIdx := colorCursor
			colorCursor++
			mptnrAddBottle(s, [3]float64{bx, ty + shelfThick, bz}, bType, cIdx, bScale, rng.Float64()*math.Pi*2, false, false)
			bottles++
		}
	}

	// Countertop props on the front overhanging ledge: mortar-and-pestle + dried herb bundle.
	propZ := ledgeZ + ledgeD*0.5 - 0.075
	mortarX := -W*0.5 + math.Min(0.16, W*0.22)
	mptnrAddMortarAndPestle(s, [3]float64{mortarX, shelfTopY, propZ}, 1.0)

	herbX := W*0.5 - math.Min(0.18, W*0.22)
	mptnrAddHerbBundle(s, [3]float64{herbX, shelfTopY + 0.022, propZ}, 0.9, true, rng)

	return bottles
}

// ---------------------------------------------------------------------------
// Style 2: Arcane Rotating Brass-and-Walnut Double-Ring Alchemist Carousel
// ---------------------------------------------------------------------------

func mptnrBuildArcane(s *mptnrSlots, opts mptnrOptions, rng *rand.Rand) int {
	W, D, H := opts.Width, opts.Depth, opts.Height
	maxR := math.Min(W, D) * 0.5

	// Grounded stepped octagonal walnut & brass pedestal base.
	baseFootH := math.Min(0.055, H*0.04)
	pedH := H * 0.16
	baseR := maxR * 0.68

	// 4 curved brass scroll feet resting on y=0.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		ca, sa := math.Cos(ang), math.Sin(ang)
		p0 := [3]float64{ca * baseR * 0.92, 0.012, sa * baseR * 0.92}
		p1 := [3]float64{ca * baseR * 0.58, baseFootH + 0.02, sa * baseR * 0.58}
		s.metal.addCylinder(p0, p1, 0.022, 0.018, 8, true, true)
		s.metal.addSphere([3]float64{ca * baseR * 0.95, 0.016, sa * baseR * 0.95}, 0.018, 8, 6)
	}

	// Stepped walnut pedestal & brass collar rings.
	s.wood.addLathe([][2]float64{
		{baseR * 0.86, baseFootH},
		{baseR * 0.88, baseFootH + pedH*0.28},
		{baseR * 0.72, baseFootH + pedH*0.52},
		{baseR * 0.62, baseFootH + pedH*0.78},
		{baseR * 0.42, baseFootH + pedH},
	}, 8, [3]float64{0, 0, 0})
	s.metal.addTorus([3]float64{0, baseFootH + pedH*0.28, 0}, baseR*0.88, 0.010, 0, 0, 0, 20, 6)
	s.metal.addTorus([3]float64{0, baseFootH + pedH, 0}, baseR*0.43, 0.012, 0, 0, 0, 16, 6)

	// Central turned walnut & brass rotating spindle.
	astrolabeH := math.Min(0.28, H*0.20)
	spindleTopY := H - astrolabeH
	spindleBotY := baseFootH + pedH
	spindleR := math.Max(0.028, maxR*0.085)

	s.wood.addCylinder([3]float64{0, spindleBotY, 0}, [3]float64{0, spindleTopY, 0}, spindleR*1.1, spindleR*0.92, 14, true, true)
	// Brass rotating bearing collars along the spindle.
	for _, frac := range []float64{0.05, 0.48, 0.92} {
		cy := spindleBotY + (spindleTopY-spindleBotY)*frac
		s.metal.addLathe([][2]float64{
			{spindleR * 1.15, cy - 0.020},
			{spindleR * 1.48, cy},
			{spindleR * 1.15, cy + 0.020},
		}, 14, [3]float64{0, 0, 0})
	}

	// Double-ring carousel tiers (lower wider tray + upper narrower tray).
	tierY := [2]float64{
		spindleBotY + (spindleTopY-spindleBotY)*0.18,
		spindleBotY + (spindleTopY-spindleBotY)*0.62,
	}
	tierOuterR := [2]float64{
		maxR * 0.96,
		maxR * 0.74,
	}

	bottles := 0
	colorCursor := int(rng.Intn(4))

	for t := 0; t < 2; t++ {
		ty := tierY[t]
		oR := tierOuterR[t]
		trayThick := 0.024

		// Walnut circular carousel tray.
		s.wood.addCylinder([3]float64{0, ty, 0}, [3]float64{0, ty + trayThick, 0}, oR, oR, 24, true, true)
		// Polished brass rim hoop around tray edge.
		s.metal.addTorus([3]float64{0, ty + trayThick*0.5, 0}, oR+0.004, 0.011, 0, 0, 0, 28, 6)

		// Radial brass support spokes underneath tray.
		for k := 0; k < 6; k++ {
			ang := float64(k) * math.Pi / 3.0
			p0 := [3]float64{math.Cos(ang) * spindleR, ty - 0.045, math.Sin(ang) * spindleR}
			p1 := [3]float64{math.Cos(ang) * (oR * 0.85), ty, math.Sin(ang) * (oR * 0.85)}
			s.metal.addCylinder(p0, p1, 0.007, 0.006, 6, true, true)
		}

		// Raised slotted brass bottle-retaining rings & stanchion posts.
		railY := ty + trayThick + 0.052
		s.metal.addTorus([3]float64{0, railY, 0}, oR-0.012, 0.007, 0, 0, 0, 28, 6)
		innerRingR := oR * 0.56
		if innerRingR > spindleR+0.08 {
			s.metal.addTorus([3]float64{0, railY - 0.008, 0}, innerRingR, 0.006, 0, 0, 0, 20, 6)
		}

		// Vertical brass stanchion posts linking tray to retaining ring.
		numPosts := 8
		for k := 0; k < numPosts; k++ {
			ang := float64(k) * 2.0 * math.Pi / float64(numPosts)
			px := math.Cos(ang) * (oR - 0.012)
			pz := math.Sin(ang) * (oR - 0.012)
			s.metal.addCylinder([3]float64{px, ty + trayThick, pz}, [3]float64{px, railY + 0.012, pz}, 0.006, 0.005, 6, false, true)
			s.metal.addSphere([3]float64{px, railY + 0.016, pz}, 0.008, 8, 6)
		}

		// Outer ring bottles with individual circular brass retainer collars.
		outerRingR := oR - 0.062
		if outerRingR < spindleR+0.06 {
			outerRingR = spindleR + 0.06
		}
		outerCount := int(math.Floor(2.0 * math.Pi * outerRingR / 0.115))
		if outerCount < 6 {
			outerCount = 6
		}
		if outerCount > 16 {
			outerCount = 16
		}
		for i := 0; i < outerCount; i++ {
			ang := float64(i)*2.0*math.Pi/float64(outerCount) + float64(t)*0.22
			bx := math.Cos(ang) * outerRingR
			bz := math.Sin(ang) * outerRingR
			// Individual brass bottle-holder ring on the rail level.
			s.metal.addTorus([3]float64{bx, railY, bz}, 0.032, 0.004, 0, 0, 0, 12, 5)
			if opts.Fill <= 0 || rng.Float64() > opts.Fill {
				continue
			}
			bType := 2 // slender mana vials on upper tier, mixed on lower
			if t == 0 {
				bType = (i + rng.Intn(4)) % 4
			} else if i%3 == 0 {
				bType = 1 // faceted diamond elixir
			}
			bScale := 0.85 + rng.Float64()*0.25
			cIdx := colorCursor
			colorCursor++
			// Bias arcane carousel slightly toward mana-blue while preserving all 4 colors.
			if i%5 == 4 {
				cIdx = 2
			}
			mptnrAddBottle(s, [3]float64{bx, ty + trayThick, bz}, bType, cIdx, bScale, ang, true, false)
			bottles++
		}

		// Inner ring bottles on the double-ring carousel when space permits.
		inPlaceR := oR * 0.42
		if inPlaceR > spindleR+0.055 {
			innerCount := int(math.Floor(2.0 * math.Pi * inPlaceR / 0.105))
			if innerCount < 4 {
				innerCount = 4
			}
			if innerCount > 10 {
				innerCount = 10
			}
			for i := 0; i < innerCount; i++ {
				ang := float64(i)*2.0*math.Pi/float64(innerCount) + 0.35
				bx := math.Cos(ang) * inPlaceR
				bz := math.Sin(ang) * inPlaceR
				if opts.Fill <= 0 || rng.Float64() > opts.Fill {
					continue
				}
				bType := (i + t) % 4
				bScale := 0.72 + rng.Float64()*0.20
				cIdx := colorCursor
				colorCursor++
				mptnrAddBottle(s, [3]float64{bx, ty + trayThick, bz}, bType, cIdx, bScale, ang, true, false)
				bottles++
			}
		}
	}

	// Engraved brass astrolabe finial crowning the central spindle.
	astroR := math.Min(maxR*0.36, astrolabeH*0.44)
	astroY := spindleTopY + astroR + 0.025
	s.metal.addCylinder([3]float64{0, spindleTopY, 0}, [3]float64{0, astroY - astroR, 0}, spindleR*0.75, spindleR*0.45, 10, true, true)
	// 3 intersecting armillary rings.
	s.metal.addTorus([3]float64{0, astroY, 0}, astroR, 0.008, 0, 0, 0, 24, 6)
	s.metal.addTorus([3]float64{0, astroY, 0}, astroR*0.88, 0.007, math.Pi*0.38, 0.4, 0, 22, 6)
	s.metal.addTorus([3]float64{0, astroY, 0}, astroR*0.74, 0.006, -math.Pi*0.35, 1.2, 0.25, 20, 6)
	// Engraved degree studs around the equatorial ring.
	for k := 0; k < 8; k++ {
		ang := float64(k) * math.Pi * 0.25
		s.metal.addSphere([3]float64{math.Cos(ang) * astroR, astroY, math.Sin(ang) * astroR}, 0.009, 6, 5)
	}
	// Glowing mana-blue crystal core inside the astrolabe.
	s.mana.addCrystal([3]float64{0, astroY, 0}, astroR*0.26, astroR*0.42, 6, 0.3)
	// Pointed spire finial above the astrolabe.
	s.metal.addCylinder([3]float64{0, astroY + astroR, 0}, [3]float64{0, H, 0}, 0.012, 0.002, 8, true, true)

	return bottles
}

// ---------------------------------------------------------------------------
// Style 3: Witch's Crooked Gnarled Timber Shelf
// ---------------------------------------------------------------------------

func mptnrBuildWitch(s *mptnrSlots, opts mptnrOptions, rng *rand.Rand) int {
	W, D, H := opts.Width, opts.Depth, opts.Height

	postR := math.Max(0.028, math.Min(0.048, W*0.036))
	backZ := -D*0.5 + 0.04
	frontZ := D*0.5 - 0.05

	// Crooked gnarled timber uprights (4 segmented posts with organic bends).
	segs := 5
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{backZ, frontZ} {
			prev := [3]float64{sx * (W*0.5 - postR*1.2), 0, sz}
			// Rooted timber foot pad at y=0.
			s.wood.addCylinder(prev, [3]float64{prev[0], 0.035, prev[2]}, postR*1.45, postR*1.15, 8, true, true)
			for k := 1; k <= segs; k++ {
				frac := float64(k) / float64(segs)
				wobbleX := math.Sin(frac*math.Pi*2.1+sx) * 0.024 * (1.0 - 0.3*frac)
				wobbleZ := math.Cos(frac*math.Pi*1.7+sz*4.0) * 0.015
				next := [3]float64{
					sx*(W*0.5-postR*1.2) + wobbleX,
					frac * (H - 0.14),
					sz + wobbleZ,
				}
				r0 := postR * (1.12 - frac*0.24)
				r1 := postR * (1.04 - frac*0.24)
				s.wood.addCylinder(prev, next, r0, r1, 8, false, k == segs)
				prev = next
			}
		}
		// Side rustic cross-braces & wrought-iron straps.
		ux := sx * (W*0.5 - postR*1.2)
		for _, frac := range []float64{0.22, 0.56, 0.84} {
			cy := frac * (H - 0.14)
			s.wood.addCylinder([3]float64{ux, cy, backZ}, [3]float64{ux, cy + 0.018*sx, frontZ}, 0.016, 0.015, 6, true, true)
			s.metal.addBox([3]float64{ux + sx*postR*0.6, cy, frontZ}, [3]float64{0.010, 0.036, 0.042}, 0)
		}
	}

	// Rough-hewn vertical back planks with slight crooked tilt.
	plankCount := int(math.Round(W / 0.17))
	if plankCount < 4 {
		plankCount = 4
	}
	if plankCount > 10 {
		plankCount = 10
	}
	plankW := (W - postR*2.4) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		px := -(W-postR*2.4)*0.5 + (float64(i)+0.5)*plankW
		pH := (H - 0.18) * (0.94 + rng.Float64()*0.07)
		tiltZ := (rng.Float64() - 0.5) * 0.032
		s.wood.addTiltedBox([3]float64{px, pH*0.5 + 0.05, backZ - 0.016}, [3]float64{plankW * 0.90, pH, 0.020}, 0, 0, tiltZ)
	}

	// Gnarled arched canopy branch across the top of the shelf.
	canopyY := H - 0.14
	s.wood.addArchRib(
		[3]float64{-W*0.5 + 0.02, canopyY, 0},
		[3]float64{W*0.5 - 0.02, canopyY, 0},
		0.12, postR*0.95, 10,
	)
	// Twisting side offshoot twigs on the canopy.
	for _, sx := range []float64{-1, 1} {
		s.wood.addCylinder(
			[3]float64{sx * (W*0.5 - 0.03), canopyY + 0.02, 0},
			[3]float64{sx * (W*0.5 + 0.07), canopyY + 0.11, 0.03 * sx},
			0.018, 0.006, 6, true, true,
		)
	}

	// 3 crooked rustic shelves with gnarled retaining rails and iron corner brackets.
	shelfFracs := [3]float64{0.18, 0.48, 0.76}
	shelfW := W - postR*2.2
	shelfD := D - 0.05
	bottles := 0
	colorCursor := int(rng.Intn(4))

	for t, frac := range shelfFracs {
		ty := frac * (H - 0.14)
		tiltZ := float64(t-1) * 0.014
		s.wood.addTiltedBox([3]float64{0, ty, 0}, [3]float64{shelfW, 0.028, shelfD}, 0, 0, tiltZ)

		// Gnarled front retaining rail with vertical twig pegs.
		railY := ty + 0.048
		railZ := shelfD*0.5 - 0.016
		s.wood.addCylinder(
			[3]float64{-shelfW * 0.48, railY - tiltZ*shelfW*0.48, railZ},
			[3]float64{shelfW * 0.48, railY + tiltZ*shelfW*0.48, railZ},
			0.009, 0.008, 7, true, true,
		)
		// Wrought-iron brackets under shelf ends.
		for _, sx := range []float64{-1, 1} {
			s.metal.addBox([3]float64{sx * (shelfW*0.5 - 0.025), ty - 0.032, railZ - 0.02}, [3]float64{0.014, 0.045, 0.048}, 0)
		}

		slotPitch := 0.115
		slots := int(math.Floor((shelfW - 0.06) / slotPitch))
		if slots < 3 {
			slots = 3
		}
		actualPitch := (shelfW - 0.06) / float64(slots)
		startX := -shelfW*0.5 + 0.03 + actualPitch*0.5

		// Slotted wooden peg dividers along rail.
		for i := 0; i <= slots; i++ {
			px := -shelfW*0.5 + 0.03 + float64(i)*actualPitch
			py := ty + 0.014 + px*math.Sin(tiltZ)
			s.wood.addCylinder([3]float64{px, py, railZ}, [3]float64{px, py + 0.042, railZ}, 0.005, 0.004, 5, false, true)
		}

		for i := 0; i < slots; i++ {
			bx := startX + float64(i)*actualPitch
			by := ty + 0.014 + bx*math.Sin(tiltZ)

			// Reserve dedicated curio slots for the bleached skull (middle shelf left) and wax candles (top shelf right).
			if t == 1 && i == 0 {
				mptnrAddSkullCurio(s, [3]float64{bx + 0.01, by, 0.01}, 0.92, 0.18)
				continue
			}
			if t == 2 && i == slots-1 {
				mptnrAddCandleCluster(s, [3]float64{bx - 0.01, by, 0.01}, 0.95)
				continue
			}
			if t == 0 && i == 0 {
				mptnrAddCandleCluster(s, [3]float64{bx + 0.01, by, 0.02}, 0.78)
				continue
			}

			if opts.Fill <= 0 || rng.Float64() > opts.Fill {
				continue
			}
			bz := (rng.Float64() - 0.5) * (shelfD * 0.34)
			bType := (t*2 + i + rng.Intn(4)) % 4
			bScale := 0.80 + rng.Float64()*0.32
			cIdx := colorCursor
			colorCursor++
			// Every third bottle on witch shelf is a bubbling emerald poison flask.
			bubbling := (cIdx%4 == 1)
			mptnrAddBottle(s, [3]float64{bx, by, bz}, bType, cIdx, bScale, rng.Float64()*math.Pi*2, false, bubbling)
			bottles++
		}
	}

	// Hanging dried herb bundles suspended from wrought-iron hooks under the top canopy.
	numBundles := int(math.Round(W / 0.32))
	if numBundles < 2 {
		numBundles = 2
	}
	if numBundles > 5 {
		numBundles = 5
	}
	for i := 0; i < numBundles; i++ {
		frac := (float64(i) + 0.5) / float64(numBundles)
		hx := -shelfW*0.42 + frac*shelfW*0.84
		archOffset := 4.0 * frac * (1.0 - frac) * 0.11
		hookTopY := canopyY + archOffset - 0.015
		hz := 0.02 + (rng.Float64()-0.5)*0.03
		// Wrought-iron hanging hook.
		s.metal.addCylinder([3]float64{hx, hookTopY, hz}, [3]float64{hx, hookTopY - 0.045, hz}, 0.004, 0.004, 6, true, true)
		s.metal.addTorus([3]float64{hx, hookTopY - 0.052, hz}, 0.010, 0.003, math.Pi*0.5, 0, 0, 10, 5)
		// Hanging upside-down herb bundle.
		mptnrAddHerbBundle(s, [3]float64{hx, hookTopY - 0.060, hz}, 0.85+rng.Float64()*0.22, false, rng)
	}

	return bottles
}

// ---------------------------------------------------------------------------
// Shared Potion Bottles & Alchemy Props
// ---------------------------------------------------------------------------

// mptnrAddBottle builds one corked glass potion bottle grounded at basePos.
// bottleType: 0 = round-bottomed flask, 1 = faceted diamond elixir,
// 2 = slender test-tube vial, 3 = bulbous pear decanter.
func mptnrAddBottle(s *mptnrSlots, basePos [3]float64, bottleType, colorIdx int, scale, rotY float64, brassCollar, bubbling bool) {
	liq := s.liquidBucket(colorIdx)
	x, y, z := basePos[0], basePos[1], basePos[2]

	switch bottleType % 4 {
	case 0: // Round-bottomed alchemical flask
		r := 0.038 * scale
		neckH := 0.048 * scale
		bodyH := 0.082 * scale
		// Outer blown glass profile.
		s.glass.addLathe([][2]float64{
			{r * 0.55, 0},
			{r * 0.96, bodyH * 0.25},
			{r * 1.00, bodyH * 0.55},
			{r * 0.78, bodyH * 0.82},
			{r * 0.30, bodyH},
			{r * 0.28, bodyH + neckH*0.80},
			{r * 0.40, bodyH + neckH},
			{r * 0.26, bodyH + neckH},
		}, 12, basePos)
		// Inner glowing liquid core.
		liq.addLathe([][2]float64{
			{r * 0.46, 0.005 * scale},
			{r * 0.84, bodyH * 0.25},
			{r * 0.87, bodyH * 0.55},
			{r * 0.68, bodyH * 0.74},
			{0.001, bodyH * 0.76},
		}, 12, basePos)
		// Cork stopper.
		s.cork.addCylinder(
			[3]float64{x, y + bodyH + neckH*0.72, z},
			[3]float64{x, y + bodyH + neckH + 0.022*scale, z},
			r*0.23, r*0.28, 8, true, true,
		)
		// Wax seal or brass collar around neck.
		collarY := y + bodyH + neckH*0.86
		if brassCollar {
			s.metal.addTorus([3]float64{x, collarY, z}, r*0.33, 0.004*scale, 0, 0, 0, 12, 5)
		} else {
			s.prop.addTorus([3]float64{x, collarY, z}, r*0.34, 0.005*scale, 0, 0, 0, 12, 5)
		}
		if bubbling {
			mptnrAddBubbles(liq, [3]float64{x, y + bodyH + neckH + 0.032*scale, z}, scale)
		}

	case 1: // Faceted diamond elixir
		r := 0.036 * scale
		bodyH := 0.092 * scale
		neckH := 0.036 * scale
		// 6-sided faceted crystal body.
		s.glass.addLathe([][2]float64{
			{r * 0.48, 0},
			{r * 1.00, bodyH * 0.46},
			{r * 0.82, bodyH * 0.76},
			{r * 0.30, bodyH},
			{r * 0.28, bodyH + neckH*0.78},
			{r * 0.38, bodyH + neckH},
		}, 6, basePos)
		// Faceted glowing crystal liquid core.
		liq.addCrystal([3]float64{x, y + bodyH*0.44, z}, r*0.80, bodyH*0.38, 6, rotY)
		// Cork stopper & wax/brass collar.
		s.cork.addCylinder(
			[3]float64{x, y + bodyH + neckH*0.70, z},
			[3]float64{x, y + bodyH + neckH + 0.020*scale, z},
			r*0.22, r*0.27, 6, true, true,
		)
		if brassCollar {
			s.metal.addTorus([3]float64{x, y + bodyH + neckH*0.45, z}, r*0.32, 0.004*scale, 0, 0, 0, 10, 5)
		} else {
			s.prop.addTorus([3]float64{x, y + bodyH + neckH*0.45, z}, r*0.32, 0.004*scale, 0, 0, 0, 10, 5)
		}
		if bubbling {
			mptnrAddBubbles(liq, [3]float64{x, y + bodyH + neckH + 0.030*scale, z}, scale)
		}

	case 2: // Slender test-tube vial
		r := 0.018 * scale
		vialH := 0.135 * scale
		s.glass.addLathe([][2]float64{
			{r * 0.55, 0},
			{r * 0.96, r * 0.7},
			{r * 1.00, vialH * 0.88},
			{r * 1.24, vialH},
			{r * 0.88, vialH},
		}, 10, basePos)
		// Tall inner glowing liquid column.
		liq.addCylinder(
			[3]float64{x, y + 0.006*scale, z},
			[3]float64{x, y + vialH*0.72, z},
			r*0.80, r*0.80, 10, true, true,
		)
		// Tapered cork plug.
		s.cork.addCylinder(
			[3]float64{x, y + vialH*0.86, z},
			[3]float64{x, y + vialH + 0.022*scale, z},
			r*0.74, r*0.92, 8, true, true,
		)
		if brassCollar {
			s.metal.addTorus([3]float64{x, y + vialH*0.84, z}, r*1.08, 0.003*scale, 0, 0, 0, 10, 5)
		}
		if bubbling {
			mptnrAddBubbles(liq, [3]float64{x, y + vialH + 0.030*scale, z}, scale*0.8)
		}

	default: // Bulbous squat pear decanter
		r := 0.044 * scale
		bodyH := 0.095 * scale
		neckH := 0.042 * scale
		s.glass.addLathe([][2]float64{
			{r * 0.65, 0},
			{r * 1.00, bodyH * 0.28},
			{r * 0.92, bodyH * 0.52},
			{r * 0.56, bodyH * 0.76},
			{r * 0.34, bodyH},
			{r * 0.32, bodyH + neckH*0.76},
			{r * 0.44, bodyH + neckH},
		}, 12, basePos)
		// Inner liquid belly.
		liq.addLathe([][2]float64{
			{r * 0.56, 0.005 * scale},
			{r * 0.87, bodyH * 0.28},
			{r * 0.80, bodyH * 0.52},
			{r * 0.54, bodyH * 0.70},
			{0.001, bodyH * 0.72},
		}, 12, basePos)
		// Chunky cork stopper.
		s.cork.addCylinder(
			[3]float64{x, y + bodyH + neckH*0.72, z},
			[3]float64{x, y + bodyH + neckH + 0.024*scale, z},
			r*0.26, r*0.33, 8, true, true,
		)
		// Wax seal medallion on the front belly + parchment label.
		fx := x + math.Sin(rotY)*r*0.92
		fz := z + math.Cos(rotY)*r*0.92
		s.prop.addBox([3]float64{fx, y + bodyH*0.36, fz}, [3]float64{0.028 * scale, 0.022 * scale, 0.004 * scale}, rotY)
		s.prop.addSphere([3]float64{x + math.Sin(rotY)*r*0.35, y + bodyH + neckH*0.5, z + math.Cos(rotY)*r*0.35}, 0.007*scale, 6, 5)
		if bubbling {
			mptnrAddBubbles(liq, [3]float64{x, y + bodyH + neckH + 0.032*scale, z}, scale)
		}
	}
}

func mptnrAddBubbles(b *mptnrBuilder, topPos [3]float64, scale float64) {
	b.addSphere(topPos, 0.009*scale, 7, 5)
	b.addSphere([3]float64{topPos[0] + 0.011*scale, topPos[1] + 0.018*scale, topPos[2] - 0.006*scale}, 0.007*scale, 6, 5)
	b.addSphere([3]float64{topPos[0] - 0.008*scale, topPos[1] + 0.032*scale, topPos[2] + 0.007*scale}, 0.005*scale, 6, 4)
}

func mptnrAddMortarAndPestle(s *mptnrSlots, basePos [3]float64, scale float64) {
	// Stoneware mortar bowl.
	s.prop.addLathe([][2]float64{
		{0.034 * scale, 0},
		{0.042 * scale, 0.012 * scale},
		{0.056 * scale, 0.048 * scale},
		{0.062 * scale, 0.072 * scale},
		{0.052 * scale, 0.074 * scale},
		{0.044 * scale, 0.028 * scale},
		{0.001, 0.022 * scale},
	}, 14, basePos)
	// Crushed green herb powder inside mortar.
	s.herb.addCylinder(
		[3]float64{basePos[0], basePos[1] + 0.024*scale, basePos[2]},
		[3]float64{basePos[0], basePos[1] + 0.036*scale, basePos[2]},
		0.036*scale, 0.032*scale, 10, false, true,
	)
	// Angled wooden pestle resting inside mortar.
	p0 := [3]float64{basePos[0] - 0.012*scale, basePos[1] + 0.032*scale, basePos[2]}
	p1 := [3]float64{basePos[0] + 0.052*scale, basePos[1] + 0.125*scale, basePos[2] + 0.012*scale}
	s.cork.addCylinder(p0, p1, 0.014*scale, 0.009*scale, 8, true, true)
}

func mptnrAddHerbBundle(s *mptnrSlots, anchor [3]float64, scale float64, horizontal bool, rng *rand.Rand) {
	if horizontal {
		// Resting bundle on counter ledge.
		s.cork.addTorus(anchor, 0.020*scale, 0.005*scale, 0, 0, math.Pi*0.5, 10, 5)
		for i := 0; i < 7; i++ {
			ang := float64(i) * 2.0 * math.Pi / 7.0
			oy := math.Sin(ang) * 0.014 * scale
			oz := math.Cos(ang) * 0.014 * scale
			p0 := [3]float64{anchor[0] - 0.065*scale, anchor[1] + oy*0.6, anchor[2] + oz*0.6}
			p1 := [3]float64{anchor[0] + 0.075*scale, anchor[1] + oy*1.4, anchor[2] + oz*1.4}
			s.herb.addCylinder(p0, p1, 0.004*scale, 0.009*scale, 5, true, true)
		}
		return
	}

	// Hanging upside-down dried herb bundle.
	s.cork.addTorus(anchor, 0.014*scale, 0.004*scale, 0, 0, 0, 10, 5)
	for i := 0; i < 8; i++ {
		ang := float64(i)*2.0*math.Pi/8.0 + rng.Float64()*0.25
		spread := (0.022 + rng.Float64()*0.018) * scale
		drop := (0.115 + rng.Float64()*0.045) * scale
		p0 := [3]float64{anchor[0] + math.Cos(ang)*0.006*scale, anchor[1] + 0.012*scale, anchor[2] + math.Sin(ang)*0.006*scale}
		p1 := [3]float64{anchor[0] + math.Cos(ang)*spread, anchor[1] - drop, anchor[2] + math.Sin(ang)*spread}
		s.herb.addCylinder(p0, p1, 0.004*scale, 0.010*scale, 5, true, true)
	}
}

func mptnrAddSkullCurio(s *mptnrSlots, basePos [3]float64, scale, rotY float64) {
	x, y, z := basePos[0], basePos[1], basePos[2]
	// Jaw / maxilla base resting on shelf.
	s.prop.addBox([3]float64{x, y + 0.022*scale, z + 0.012*scale}, [3]float64{0.056 * scale, 0.044 * scale, 0.062 * scale}, rotY)
	// Rounded cranium dome.
	s.prop.addSphere([3]float64{x, y + 0.070*scale, z - 0.004*scale}, 0.052*scale, 12, 8)
	// Cheekbone & brow ridge accents.
	s.prop.addBox([3]float64{x, y + 0.072*scale, z + 0.036*scale}, [3]float64{0.064 * scale, 0.014 * scale, 0.018 * scale}, rotY)
	// Dark recessed eye sockets & nasal cavity (using dark metal/iron slot for contrast).
	for _, sx := range []float64{-1, 1} {
		ex := x + math.Cos(rotY)*sx*0.018*scale + math.Sin(rotY)*0.040*scale
		ez := z - math.Sin(rotY)*sx*0.018*scale + math.Cos(rotY)*0.040*scale
		s.metal.addSphere([3]float64{ex, y + 0.058*scale, ez}, 0.012*scale, 8, 6)
	}
	nx := x + math.Sin(rotY)*0.044*scale
	nz := z + math.Cos(rotY)*0.044*scale
	s.metal.addBox([3]float64{nx, y + 0.040*scale, nz}, [3]float64{0.012 * scale, 0.016 * scale, 0.012 * scale}, rotY)
}

func mptnrAddCandleCluster(s *mptnrSlots, basePos [3]float64, scale float64) {
	x, y, z := basePos[0], basePos[1], basePos[2]
	// Wrought-iron drip saucer.
	s.metal.addCylinder([3]float64{x, y, z}, [3]float64{x, y + 0.008*scale, z}, 0.046*scale, 0.052*scale, 12, true, true)
	candles := [][4]float64{
		{0, 0, 0.016, 0.088},
		{-0.022, 0.014, 0.013, 0.058},
		{0.020, -0.012, 0.012, 0.044},
	}
	for _, c := range candles {
		cx := x + c[0]*scale
		cz := z + c[1]*scale
		r := c[2] * scale
		h := c[3] * scale
		baseY := y + 0.008*scale
		// Wax pillar.
		s.prop.addCylinder([3]float64{cx, baseY, cz}, [3]float64{cx, baseY + h, cz}, r*1.06, r*0.96, 10, true, true)
		// Melted wax drip bead on side.
		s.prop.addSphere([3]float64{cx + r*0.85, baseY + h*0.78, cz}, r*0.32, 6, 5)
		// Wick.
		s.metal.addCylinder([3]float64{cx, baseY + h, cz}, [3]float64{cx, baseY + h + 0.008*scale, cz}, 0.002*scale, 0.0015*scale, 5, false, true)
		// Teardrop glowing candle flame (amber emissive when lit=true).
		s.amber.addLathe([][2]float64{
			{0.001, baseY + h + 0.006*scale},
			{0.008 * scale, baseY + h + 0.014*scale},
			{0.006 * scale, baseY + h + 0.024*scale},
			{0.001, baseY + h + 0.036*scale},
		}, 8, [3]float64{cx, 0, cz})
	}
}

// ---------------------------------------------------------------------------
// Geometry Builder & Primitives
// ---------------------------------------------------------------------------

type mptnrBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mptnrBuilder) addVert(p, n [3]float64, u, v float64) uint32 {
	id := uint32(len(b.pos))
	nn := mptnrNorm3(n)
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mptnrBuilder) addTri(a, c, d uint32) {
	b.idx = append(b.idx, a, c, d)
}

func (b *mptnrBuilder) addQuad(a, c, d, e uint32) {
	b.idx = append(b.idx, a, c, d, a, d, e)
}

func (b *mptnrBuilder) translateY(dy float64) {
	dy32 := float32(dy)
	for i := range b.pos {
		b.pos[i].Y += dy32
	}
}

func (b *mptnrBuilder) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   authorwinding.WithArea(b.pos, b.idx),
	})
}

func (b *mptnrBuilder) addBox(center, size [3]float64, rotY float64) {
	b.addTiltedBox(center, size, 0, rotY, 0)
}

func (b *mptnrBuilder) addTiltedBox(center, size [3]float64, rotX, rotY, rotZ float64) {
	hx, hy, hz := size[0]*0.5, size[1]*0.5, size[2]*0.5
	type faceSpec struct {
		n [3]float64
		v [4][3]float64
	}
	faces := [6]faceSpec{
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, -hz}, {-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}}},
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, hz}, {-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}}},
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		rn := mptnrRotXYZ(f.n, rotX, rotY, rotZ)
		var ids [4]uint32
		for i := 0; i < 4; i++ {
			rp := mptnrRotXYZ(f.v[i], rotX, rotY, rotZ)
			p := [3]float64{center[0] + rp[0], center[1] + rp[1], center[2] + rp[2]}
			ids[i] = b.addVert(p, rn, uvs[i][0], uvs[i][1])
		}
		b.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

func (b *mptnrBuilder) addSphere(center [3]float64, radius float64, slices, stacks int) {
	if slices < 6 {
		slices = 6
	}
	if stacks < 4 {
		stacks = 4
	}
	base := uint32(len(b.pos))
	for j := 0; j <= stacks; j++ {
		v := float64(j) / float64(stacks)
		phi := v * math.Pi
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		for i := 0; i <= slices; i++ {
			u := float64(i) / float64(slices)
			theta := u * 2.0 * math.Pi
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			p := [3]float64{center[0] + nx*radius, center[1] + ny*radius, center[2] + nz*radius}
			b.addVert(p, [3]float64{nx, ny, nz}, u, v)
		}
	}
	stride := uint32(slices + 1)
	for j := 0; j < stacks; j++ {
		for i := 0; i < slices; i++ {
			a := base + uint32(j)*stride + uint32(i)
			c := a + stride
			d := c + 1
			e := a + 1
			b.addQuad(a, e, d, c)
		}
	}
}

func (b *mptnrBuilder) addCrystal(center [3]float64, radius, halfHeight float64, sides int, rotY float64) {
	if sides < 4 {
		sides = 4
	}
	top := [3]float64{center[0], center[1] + halfHeight, center[2]}
	bot := [3]float64{center[0], center[1] - halfHeight, center[2]}
	ring := make([][3]float64, sides)
	for i := 0; i < sides; i++ {
		ang := rotY + float64(i)*2.0*math.Pi/float64(sides)
		ring[i] = [3]float64{
			center[0] + math.Cos(ang)*radius,
			center[1],
			center[2] + math.Sin(ang)*radius,
		}
	}
	for i := 0; i < sides; i++ {
		p0 := ring[i]
		p1 := ring[(i+1)%sides]
		nTop := mptnrFaceNormal(top, p1, p0)
		vt := b.addVert(top, nTop, 0.5, 1)
		v1 := b.addVert(p1, nTop, 1, 0.5)
		v0 := b.addVert(p0, nTop, 0, 0.5)
		b.addTri(vt, v1, v0)

		nBot := mptnrFaceNormal(bot, p0, p1)
		vb := b.addVert(bot, nBot, 0.5, 0)
		b0 := b.addVert(p0, nBot, 0, 0.5)
		b1 := b.addVert(p1, nBot, 1, 0.5)
		b.addTri(vb, b0, b1)
	}
}

func (b *mptnrBuilder) addCylinder(p0, p1 [3]float64, r0, r1 float64, sides int, cap0, cap1 bool) {
	if sides < 4 {
		sides = 4
	}
	axis := mptnrSub3(p1, p0)
	length := mptnrLen3(axis)
	if length < 1e-7 {
		return
	}
	up := mptnrScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mptnrDot3(up, ref)) > 0.95 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mptnrNorm3(mptnrCross3(ref, up))
	vAxis := mptnrCross3(up, uAxis)

	slope := (r0 - r1) / length
	base := uint32(len(b.pos))
	for i := 0; i <= sides; i++ {
		u := float64(i) / float64(sides)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mptnrAdd3(mptnrScale3(uAxis, ca), mptnrScale3(vAxis, sa))
		n := mptnrNorm3(mptnrAdd3(radDir, mptnrScale3(up, slope)))
		q0 := mptnrAdd3(p0, mptnrScale3(radDir, r0))
		q1 := mptnrAdd3(p1, mptnrScale3(radDir, r1))
		b.addVert(q0, n, u, 0)
		b.addVert(q1, n, u, 1)
	}
	for i := 0; i < sides; i++ {
		i0 := base + uint32(i*2)
		b.addQuad(i0, i0+2, i0+3, i0+1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mptnrScale3(up, -1)
		cID := b.addVert(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(b.pos))
		for i := 0; i <= sides; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mptnrAdd3(mptnrScale3(uAxis, ca), mptnrScale3(vAxis, sa))
			b.addVert(mptnrAdd3(p0, mptnrScale3(radDir, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			b.addTri(cID, ringStart+uint32(i+1), ringStart+uint32(i))
		}
	}
	if cap1 && r1 > 1e-6 {
		n1 := up
		cID := b.addVert(p1, n1, 0.5, 0.5)
		ringStart := uint32(len(b.pos))
		for i := 0; i <= sides; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mptnrAdd3(mptnrScale3(uAxis, ca), mptnrScale3(vAxis, sa))
			b.addVert(mptnrAdd3(p1, mptnrScale3(radDir, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			b.addTri(cID, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (b *mptnrBuilder) addLathe(profile [][2]float64, sides int, center [3]float64) {
	if len(profile) < 2 || sides < 6 {
		return
	}
	base := uint32(len(b.pos))
	for j, pt := range profile {
		r, y := pt[0], pt[1]
		var dr, dy float64
		switch {
		case j == 0:
			dr = profile[1][0] - r
			dy = profile[1][1] - y
		case j == len(profile)-1:
			dr = r - profile[j-1][0]
			dy = y - profile[j-1][1]
		default:
			dr = profile[j+1][0] - profile[j-1][0]
			dy = profile[j+1][1] - profile[j-1][1]
		}
		v := float64(j) / float64(len(profile)-1)
		for i := 0; i <= sides; i++ {
			u := float64(i) / float64(sides)
			ang := u * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			p := [3]float64{center[0] + ca*r, center[1] + y, center[2] + sa*r}
			n := [3]float64{ca * dy, -dr, sa * dy}
			if mptnrLen3(n) < 1e-7 {
				n = [3]float64{ca, 0, sa}
			}
			b.addVert(p, n, u, v)
		}
	}
	stride := uint32(sides + 1)
	for j := 0; j < len(profile)-1; j++ {
		for i := 0; i < sides; i++ {
			a := base + uint32(j)*stride + uint32(i)
			c := a + 1
			d := a + stride + 1
			e := a + stride
			b.addQuad(a, e, d, c)
		}
	}
}

func (b *mptnrBuilder) addTorus(center [3]float64, majorR, minorR, tiltX, tiltY, tiltZ float64, segs, tubeSegs int) {
	if segs < 8 {
		segs = 8
	}
	if tubeSegs < 5 {
		tubeSegs = 5
	}
	base := uint32(len(b.pos))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		for j := 0; j <= tubeSegs; j++ {
			v := float64(j) / float64(tubeSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lp := [3]float64{r * ct, minorR * sp, r * st}
			ln := [3]float64{cp * ct, sp, cp * st}
			rp := mptnrRotXYZ(lp, tiltX, tiltY, tiltZ)
			rn := mptnrRotXYZ(ln, tiltX, tiltY, tiltZ)
			p := [3]float64{center[0] + rp[0], center[1] + rp[1], center[2] + rp[2]}
			b.addVert(p, rn, u, v)
		}
	}
	stride := uint32(tubeSegs + 1)
	for i := 0; i < segs; i++ {
		for j := 0; j < tubeSegs; j++ {
			a := base + uint32(i)*stride + uint32(j)
			c := a + stride
			d := c + 1
			e := a + 1
			b.addQuad(a, e, d, c)
		}
	}
}

func (b *mptnrBuilder) addArchRib(p0, p1 [3]float64, bulgeY, thickness float64, segs int) {
	if segs < 4 {
		segs = 4
	}
	prev := p0
	for i := 1; i <= segs; i++ {
		t := float64(i) / float64(segs)
		arc := 4.0 * t * (1.0 - t) * bulgeY
		cur := [3]float64{
			p0[0] + (p1[0]-p0[0])*t,
			p0[1] + (p1[1]-p0[1])*t + arc,
			p0[2] + (p1[2]-p0[2])*t,
		}
		b.addCylinder(prev, cur, thickness, thickness, 8, i == 1, i == segs)
		prev = cur
	}
}

// ---------------------------------------------------------------------------
// Small Vector Math Helpers
// ---------------------------------------------------------------------------

func mptnrRotXYZ(v [3]float64, rx, ry, rz float64) [3]float64 {
	x, y, z := v[0], v[1], v[2]
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = c*x-s*y, s*x+c*y
	}
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = c*y-s*z, s*y+c*z
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = c*x+s*z, -s*x+c*z
	}
	return [3]float64{x, y, z}
}

func mptnrAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mptnrSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mptnrScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mptnrDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mptnrCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mptnrLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mptnrNorm3(a [3]float64) [3]float64 {
	l := mptnrLen3(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mptnrFaceNormal(a, b, c [3]float64) [3]float64 {
	return mptnrNorm3(mptnrCross3(mptnrSub3(b, a), mptnrSub3(c, a)))
}

func mptnrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}
