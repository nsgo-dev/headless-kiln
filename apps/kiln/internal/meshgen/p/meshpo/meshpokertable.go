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
	mpkrtDefaultStyle = "casino"
	mpkrtDefaultChips = true
	mpkrtDefaultLit   = true
	mpkrtDefaultSeed  = int64(1)

	mpkrtMinWidth  = 0.90
	mpkrtMaxWidth  = 4.20
	mpkrtMinDepth  = 0.80
	mpkrtMaxDepth  = 3.00
	mpkrtMinHeight = 0.55
	mpkrtMaxHeight = 1.25
)

var MeshpokertableCommand = &clikit.Command{
	Name:    "meshpokertable",
	Summary: "Generate procedural casino Texas Hold'em oval, Western saloon octagonal, and VIP high-roller poker table GLBs",
	Define:  mpkrtDefine,
}

type mpkrtOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Chips  bool
	Lit    bool
	Seed   int64
}

type mpkrtReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Chips       bool       `json:"chips"`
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

type mpkrtResult struct {
	clikit.Result
	mpkrtReport
}

func mpkrtStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "saloon":
		return 1.44, 1.44, 0.78
	case "vip":
		return 2.60, 1.32, 0.80
	default: // casino
		return 2.40, 1.24, 0.78
	}
}

func mpkrtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		chips   bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mpkrtDefaultStyle, "poker table `style`: casino, saloon, or vip")
	fs.Float64Var(&width, "width", 0, "overall table `width` in meters (0 = style default)")
	fs.Float64Var(&depth, "depth", 0, "overall table `depth` in meters (0 = style default)")
	fs.Float64Var(&height, "height", 0, "table rail `height` in meters (0 = style default)")
	fs.BoolVar(&chips, "chips", mpkrtDefaultChips, "include clay poker chip stacks, dealer button, card shoe, and dealt playing cards")
	fs.BoolVar(&lit, "lit", mpkrtDefaultLit, "enable glowing recessed under-rail LED strip (casino/vip) or kerosene lamp flame (saloon)")
	fs.Int64Var(&seed, "seed", mpkrtDefaultSeed, "deterministic PRNG `seed` for chip stacks, pot scatter, and card angles")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pokertable takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pokertable needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "casino", "saloon", "vip":
		default:
			return clikit.Usagef("-style must be casino, saloon, or vip, got %q", style)
		}

		defW, defD, defH := mpkrtStyleDefaults(style)
		if math.IsNaN(width) || math.IsInf(width, 0) || width < 0 {
			return clikit.Usagef("-width must be finite and >= 0, got %v", width)
		}
		if width == 0 {
			width = defW
		} else if width < mpkrtMinWidth || width > mpkrtMaxWidth {
			return clikit.Usagef("-width must be in [%.2f, %.2f], got %.2f", mpkrtMinWidth, mpkrtMaxWidth, width)
		}

		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < 0 {
			return clikit.Usagef("-depth must be finite and >= 0, got %v", depth)
		}
		if depth == 0 {
			depth = defD
		} else if depth < mpkrtMinDepth || depth > mpkrtMaxDepth {
			return clikit.Usagef("-depth must be in [%.2f, %.2f], got %.2f", mpkrtMinDepth, mpkrtMaxDepth, depth)
		}

		if math.IsNaN(height) || math.IsInf(height, 0) || height < 0 {
			return clikit.Usagef("-height must be finite and >= 0, got %v", height)
		}
		if height == 0 {
			height = defH
		} else if height < mpkrtMinHeight || height > mpkrtMaxHeight {
			return clikit.Usagef("-height must be in [%.2f, %.2f], got %.2f", mpkrtMinHeight, mpkrtMaxHeight, height)
		}

		opts := mpkrtOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Chips:  chips,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mpkrtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mpkrtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshpokertable"},
			mpkrtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2fx%.2fx%.2fm, chips=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Chips, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// mpkrtSlots groups the 10 PBR material buckets for a procedural poker table.
type mpkrtSlots struct {
	felt     mpkrtBuilder // emerald, forest-green, or burgundy baize felt playing surface
	rail     mpkrtBuilder // padded black vinyl, espresso leather, or dark oiled oak armrest
	wood     mpkrtBuilder // mahogany, weathered oak, or dark walnut apron, pedestals, and legs
	metal    mpkrtBuilder // chrome or gilded/aged brass cupholders, footrails, drop slot, lamp
	trim     mpkrtBuilder // betting line ribbon, VIP gold rail piping, decorative felt inlay
	ivory    mpkrtBuilder // playing card stock, dealer button puck, white clay poker chips
	chipRed  mpkrtBuilder // crimson clay poker chips and red card pips
	chipBlue mpkrtBuilder // cobalt/teal clay poker chips and card backs
	glass    mpkrtBuilder // kerosene lamp chimney, whiskey glass, or acrylic card-shoe cover
	led      mpkrtBuilder // emissive under-rail LED strip (casino/vip) or kerosene flame (saloon)
}

func mpkrtBuild(opts mpkrtOptions) (*scenemodel.Built, mpkrtReport, error) {
	if opts.Style == "" {
		opts.Style = mpkrtDefaultStyle
	}
	defW, defD, defH := mpkrtStyleDefaults(opts.Style)
	if opts.Width == 0 {
		opts.Width = defW
	}
	if opts.Depth == 0 {
		opts.Depth = defD
	}
	if opts.Height == 0 {
		opts.Height = defH
	}

	if opts.Width < mpkrtMinWidth || opts.Width > mpkrtMaxWidth || math.IsNaN(opts.Width) || math.IsInf(opts.Width, 0) {
		return nil, mpkrtReport{}, fmt.Errorf("gen mesh pokertable: width must be in [%.2f, %.2f]", mpkrtMinWidth, mpkrtMaxWidth)
	}
	if opts.Depth < mpkrtMinDepth || opts.Depth > mpkrtMaxDepth || math.IsNaN(opts.Depth) || math.IsInf(opts.Depth, 0) {
		return nil, mpkrtReport{}, fmt.Errorf("gen mesh pokertable: depth must be in [%.2f, %.2f]", mpkrtMinDepth, mpkrtMaxDepth)
	}
	if opts.Height < mpkrtMinHeight || opts.Height > mpkrtMaxHeight || math.IsNaN(opts.Height) || math.IsInf(opts.Height, 0) {
		return nil, mpkrtReport{}, fmt.Errorf("gen mesh pokertable: height must be in [%.2f, %.2f]", mpkrtMinHeight, mpkrtMaxHeight)
	}

	rng := rand.New(rand.NewSource(opts.Seed))
	var s mpkrtSlots

	switch opts.Style {
	case "casino":
		mpkrtBuildCasino(&s, opts, rng)
	case "saloon":
		mpkrtBuildSaloon(&s, opts, rng)
	case "vip":
		mpkrtBuildVIP(&s, opts, rng)
	default:
		return nil, mpkrtReport{}, fmt.Errorf("gen mesh pokertable: unknown style %q", opts.Style)
	}

	builders := []*mpkrtBuilder{
		&s.felt, &s.rail, &s.wood, &s.metal, &s.trim,
		&s.ivory, &s.chipRed, &s.chipBlue, &s.glass, &s.led,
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
		return nil, mpkrtReport{}, errors.New("gen mesh pokertable: generated empty geometry")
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

	mats := mpkrtMaterials(opts.Style, opts.Lit)
	parts := make([]scenemodel.Part, 0, len(builders))
	matNames := make([]string, 0, len(builders))
	meshID := uint32(1)
	hasEmissive := false
	for i, b := range builders {
		if len(b.pos) == 0 || len(b.idx) == 0 {
			continue
		}
		mat := mats[i]
		if mat.Emissive.X > 0 || mat.Emissive.Y > 0 || mat.Emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh:       b.toMesh(),
			MeshID:     meshID,
			MaterialID: meshID,
			Material:   mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		totalTris += len(parts[len(parts)-1].Mesh.Indices) / 3
		matNames = append(matNames, mat.Name)
		meshID++
	}

	nodeName := "pokertable_" + opts.Style
	layerRoot := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := layerRoot.AddChild(meshNode); err != nil {
		return nil, mpkrtReport{}, fmt.Errorf("gen mesh pokertable: attach node: %w", err)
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

	rep := mpkrtReport{
		Style:       opts.Style,
		Width:       opts.Width,
		Depth:       opts.Depth,
		Height:      opts.Height,
		Chips:       opts.Chips,
		Lit:         opts.Lit,
		HasEmissive: hasEmissive,
		Seed:        opts.Seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		Materials:   matNames,
		BoundsMin:   mpkrtCleanVec3(bMin),
		BoundsMax:   mpkrtCleanVec3(bMax),
	}
	return built, rep, nil
}

func mpkrtWriteGLB(outPath string, opts mpkrtOptions) (mpkrtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mpkrtReport{}, errors.New("gen mesh pokertable: output path is required")
	}

	built, rep, err := mpkrtBuild(opts)
	if err != nil {
		return mpkrtReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mpkrtReport{}, fmt.Errorf("gen mesh pokertable: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mpkrtReport{}, fmt.Errorf("gen mesh pokertable: mkdir: %w", err)
	}
	if err := mpkrtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mpkrtReport{}, fmt.Errorf("gen mesh pokertable: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

func mpkrtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshpokertable-*.tmp")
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

// mpkrtMaterials returns the 10 PBR materials ordered as:
// [0] felt, [1] rail, [2] wood, [3] metal, [4] trim,
// [5] ivory, [6] chipRed, [7] chipBlue, [8] glass, [9] led.
func mpkrtMaterials(style string, lit bool) [10]scenemodel.Material {
	// Default: casino emerald Hold'em
	feltCol := math3d.Vec4{X: 0.05, Y: 0.34, Z: 0.17, W: 1} // emerald casino baize
	railCol := math3d.Vec4{X: 0.08, Y: 0.08, Z: 0.09, W: 1} // black padded vinyl
	railRough := float32(0.42)
	woodCol := math3d.Vec4{X: 0.24, Y: 0.11, Z: 0.07, W: 1} // lacquered mahogany
	woodRough := float32(0.42)
	metalCol := math3d.Vec4{X: 0.84, Y: 0.86, Z: 0.89, W: 1} // brushed chrome
	metalRough := float32(0.22)
	trimCol := math3d.Vec4{X: 0.88, Y: 0.78, Z: 0.42, W: 1} // warm casino gold betting line
	trimMetallic := float32(0.18)
	trimRough := float32(0.50)

	ivoryCol := math3d.Vec4{X: 0.94, Y: 0.92, Z: 0.86, W: 1}    // playing cards & white clay chips
	chipRedCol := math3d.Vec4{X: 0.76, Y: 0.11, Z: 0.13, W: 1}  // crimson clay chips
	chipBlueCol := math3d.Vec4{X: 0.11, Y: 0.32, Z: 0.68, W: 1} // royal blue clay chips
	glassCol := math3d.Vec4{X: 0.86, Y: 0.91, Z: 0.93, W: 1}    // clear smoked acrylic / glass
	glassRough := float32(0.12)

	ledCol := math3d.Vec4{X: 0.98, Y: 0.86, Z: 0.56, W: 1}
	ledEm := math3d.Vec3{X: 1.90, Y: 1.50, Z: 0.72}

	switch style {
	case "saloon":
		feltCol = math3d.Vec4{X: 0.08, Y: 0.25, Z: 0.13, W: 1} // worn forest-green saloon baize
		railCol = math3d.Vec4{X: 0.31, Y: 0.19, Z: 0.10, W: 1} // weathered honey-brown oak rim
		railRough = 0.68
		woodCol = math3d.Vec4{X: 0.25, Y: 0.14, Z: 0.08, W: 1} // aged rustic oak legs & apron
		woodRough = 0.74
		metalCol = math3d.Vec4{X: 0.76, Y: 0.58, Z: 0.24, W: 1} // tarnished Western brass
		metalRough = 0.34
		trimCol = math3d.Vec4{X: 0.72, Y: 0.58, Z: 0.30, W: 1} // faded ochre/brass inlay
		trimMetallic = 0.35
		trimRough = 0.58
		chipRedCol = math3d.Vec4{X: 0.68, Y: 0.15, Z: 0.12, W: 1}  // frontier brick-red chips
		chipBlueCol = math3d.Vec4{X: 0.14, Y: 0.28, Z: 0.44, W: 1} // dusty indigo chips
		glassCol = math3d.Vec4{X: 0.84, Y: 0.64, Z: 0.28, W: 1}    // warm amber lamp chimney & whiskey
		glassRough = 0.16
		ledCol = math3d.Vec4{X: 1.00, Y: 0.72, Z: 0.24, W: 1} // kerosene flame
		ledEm = math3d.Vec3{X: 2.50, Y: 1.35, Z: 0.28}
	case "vip":
		feltCol = math3d.Vec4{X: 0.36, Y: 0.04, Z: 0.08, W: 1} // plush deep burgundy felt
		railCol = math3d.Vec4{X: 0.13, Y: 0.08, Z: 0.06, W: 1} // dark espresso leather rail
		railRough = 0.36
		woodCol = math3d.Vec4{X: 0.17, Y: 0.09, Z: 0.05, W: 1} // polished dark walnut
		woodRough = 0.32
		metalCol = math3d.Vec4{X: 0.88, Y: 0.70, Z: 0.26, W: 1} // gilded polished brass
		metalRough = 0.20
		trimCol = math3d.Vec4{X: 0.90, Y: 0.74, Z: 0.28, W: 1} // gilded gold rail bead & felt trim
		trimMetallic = 0.86
		trimRough = 0.24
		chipRedCol = math3d.Vec4{X: 0.82, Y: 0.12, Z: 0.18, W: 1}  // high-roller ruby chips
		chipBlueCol = math3d.Vec4{X: 0.08, Y: 0.10, Z: 0.14, W: 1} // obsidian high-denom chips
		ledCol = math3d.Vec4{X: 1.00, Y: 0.74, Z: 0.26, W: 1}      // warm amber VIP under-rail LED
		ledEm = math3d.Vec3{X: 2.40, Y: 1.45, Z: 0.34}
	}

	if !lit {
		ledEm = math3d.Vec3{}
	}

	return [10]scenemodel.Material{
		{Name: "poker_felt", BaseColor: feltCol, Metallic: 0.0, Roughness: 0.92},
		{Name: "poker_rail", BaseColor: railCol, Metallic: 0.03, Roughness: railRough},
		{Name: "poker_wood", BaseColor: woodCol, Metallic: 0.04, Roughness: woodRough},
		{Name: "poker_metal", DoubleSided: true, BaseColor: metalCol, Metallic: 0.90, Roughness: metalRough},
		{Name: "poker_trim", BaseColor: trimCol, Metallic: trimMetallic, Roughness: trimRough},
		{Name: "poker_ivory", BaseColor: ivoryCol, Metallic: 0.02, Roughness: 0.56},
		{Name: "poker_chip_red", BaseColor: chipRedCol, Metallic: 0.03, Roughness: 0.52},
		{Name: "poker_chip_blue", BaseColor: chipBlueCol, Metallic: 0.03, Roughness: 0.52},
		{Name: "poker_glass", BaseColor: glassCol, Metallic: 0.08, Roughness: glassRough},
		{Name: "poker_led_glow", BaseColor: ledCol, Metallic: 0.0, Roughness: 0.25, Emissive: ledEm},
	}
}

// ---------------------------------------------------------------------------
// Style 1: Casino (Emerald-Green Stadium-Oval Texas Hold'em Table)
// ---------------------------------------------------------------------------

func mpkrtBuildCasino(s *mpkrtSlots, opts mpkrtOptions, rng *rand.Rand) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	railW := math.Min(0.115, math.Min(W, D)*0.11)
	railH := math.Min(0.078, H*0.105)
	apronH := math.Min(0.095, H*0.13)
	railTopY := H
	feltY := railTopY - railH*0.58
	apronBotY := railTopY - railH - apronH

	// Outer stadium loop at the outer perimeter of the padded rail.
	halfX := W * 0.5
	halfZ := D * 0.5
	endSegs := 20

	// 1. Thick padded black vinyl perimeter armrest rail (swept rounded D-profile).
	railCenterLoop := mpkrtStadiumLoop(halfX-railW*0.5, halfZ-railW*0.5, endSegs)
	railProf := mpkrtPaddedRailProfile(railW, railH)
	s.rail.addSweptLoop(railCenterLoop, railProf, railTopY-railH)

	// 2. Mahogany racetrack lip & apron skirt underneath the padded rail.
	apronLoop := mpkrtStadiumLoop(halfX-railW*0.55, halfZ-railW*0.55, endSegs)
	apronProf := [][2]float64{
		{-0.015, 0.0},
		{0.012, 0.0},
		{0.016, apronH * 0.18},
		{0.016, apronH * 0.85},
		{0.008, apronH},
		{-0.015, apronH},
	}
	s.wood.addSweptLoop(apronLoop, apronProf, apronBotY)

	// Underside deck closing the tabletop bottom cleanly.
	deckLoop := mpkrtStadiumLoop(halfX-railW*0.62, halfZ-railW*0.62, endSegs)
	s.wood.addLoopCap(deckLoop, apronBotY+0.004, false)

	// 3. Recessed under-rail LED strip tucked beneath the outer overhang.
	if opts.Lit {
		ledLoop := mpkrtStadiumLoop(halfX-railW*0.30, halfZ-railW*0.30, endSegs)
		ledProf := [][2]float64{
			{0.0, 0.0},
			{0.008, 0.0},
			{0.008, 0.012},
			{0.0, 0.012},
		}
		s.led.addSweptLoop(ledLoop, ledProf, railTopY-railH-0.014)
	}

	// 4. Emerald baize felt playing surface + inner riser wall + betting line trim.
	feltHalfX := math.Max(0.18, halfX-railW+0.012)
	feltHalfZ := math.Max(0.16, halfZ-railW+0.012)
	feltLoop := mpkrtStadiumLoop(feltHalfX, feltHalfZ, endSegs)
	s.felt.addLoopCap(feltLoop, feltY, true)

	// Inner felt-to-rail shadow collar, standing on the edge of the felt: its outside, its top and the side the felt meets.
	collarProf := [][2]float64{
		{0.006, 0.0},
		{0.006, railH * 0.35},
		{0.0, railH * 0.35},
		{0.0, 0.0},
	}
	s.wood.addSweptLoop(feltLoop, collarProf, feltY)

	// Crisp cream/gold betting line inset inside the felt.
	betInset := math.Min(0.16, math.Min(feltHalfX, feltHalfZ)*0.34)
	betLoop := mpkrtStadiumLoop(math.Max(0.10, feltHalfX-betInset), math.Max(0.08, feltHalfZ-betInset), endSegs)
	betProf := [][2]float64{
		{-0.007, 0.0},
		{0.007, 0.0},
		{0.007, 0.0018},
		{-0.007, 0.0018},
	}
	s.trim.addSweptLoop(betLoop, betProf, feltY+0.0004)

	// 5. Recessed stainless/chrome cupholders around the padded rail (8 player positions).
	cupR := math.Min(0.040, railW*0.36)
	cupDepth := railH * 0.45
	cupAngles := []float64{-2.55, -1.95, -1.18, -0.58, 0.48, 1.08, 2.06, 2.66}
	for _, ang := range cupAngles {
		cx, cz := mpkrtPointOnStadium(halfX-railW*0.50, halfZ-railW*0.50, ang)
		mpkrtAddCupholder(s, cx, railTopY+0.001, cz, cupR, cupDepth)
	}

	// 6. Recessed dealer chip rack/tray & metal drop slot at the dealer station (-Z center).
	dealerZ := -(feltHalfZ - 0.065)
	mpkrtAddDealerTray(s, 0, feltY, dealerZ, math.Min(0.42, W*0.20), 0.13, opts.Chips, false)

	// 7. Twin stepped mahogany pedestal columns + stretcher + brushed chrome footrails.
	mpkrtAddTwinPedestals(s, W, D, apronBotY, false)

	// 8. Optional mid-game poker chips, dealer button, card shoe & dealt cards.
	if opts.Chips {
		mpkrtAddStadiumPokerProps(s, feltHalfX, feltHalfZ, feltY, dealerZ, false, rng)
	}
}

// ---------------------------------------------------------------------------
// Style 2: Saloon (Weathered Oak Octagonal Wild-West Poker Table)
// ---------------------------------------------------------------------------

func mpkrtBuildSaloon(s *mpkrtSlots, opts mpkrtOptions, rng *rand.Rand) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	halfX := W * 0.5
	halfZ := D * 0.5
	rimW := math.Min(0.14, math.Min(W, D)*0.125)
	rimH := math.Min(0.068, H*0.092)
	apronH := math.Min(0.105, H*0.14)
	topY := H
	feltY := topY - 0.022
	apronBotY := topY - rimH - apronH

	// 1. Thick chamfered weathered oak octagonal rim (8 crisp facets).
	outerOct := mpkrtOctagonLoop(halfX, halfZ)
	innerOct := mpkrtOctagonLoop(math.Max(0.22, halfX-rimW), math.Max(0.22, halfZ-rimW))
	mpkrtAddOctagonRim(s, outerOct, innerOct, topY-rimH, topY, feltY)

	// 2. Sunken forest-green baize felt octagon + faded octagonal betting line.
	s.felt.addLoopCap(innerOct, feltY, true)
	betScale := 0.72
	betOct := mpkrtOctagonLoop(math.Max(0.15, (halfX-rimW)*betScale), math.Max(0.15, (halfZ-rimW)*betScale))
	betProf := [][2]float64{
		{-0.006, 0.0},
		{0.006, 0.0},
		{0.006, 0.0016},
		{-0.006, 0.0016},
	}
	s.trim.addSweptLoop(betOct, betProf, feltY+0.0004)

	// 3. Underside oak deck & octagonal apron skirt.
	apronOct := mpkrtOctagonLoop(halfX-rimW*0.42, halfZ-rimW*0.42)
	apronProf := [][2]float64{
		{-0.018, 0.0},
		{0.010, 0.0},
		{0.010, apronH},
		{-0.018, apronH},
	}
	s.wood.addSweptLoop(apronOct, apronProf, apronBotY)
	s.wood.addLoopCap(apronOct, apronBotY+0.004, false)

	// 4. Carved notched chip slots on each of the 8 oak facets + brass corner brackets & studs.
	for i := 0; i < 8; i++ {
		p0 := outerOct[i]
		p1 := outerOct[(i+1)%8]
		q0 := innerOct[i]
		q1 := innerOct[(i+1)%8]

		// Facet midpoint on the oak rim.
		mx := 0.25 * (p0.x + p1.x + q0.x + q1.x)
		mz := 0.25 * (p0.z + p1.z + q0.z + q1.z)
		edgeAng := math.Atan2(-(p1.z - p0.z), p1.x-p0.x)
		edgeLen := math.Hypot(p1.x-p0.x, p1.z-p0.z)

		// Recessed dark chip-trough slot & side rails carved into each facet.
		slotLen := math.Min(0.19, edgeLen*0.38)
		slotW := math.Min(0.044, rimW*0.32)
		s.wood.addBox([3]float64{mx, topY - 0.004, mz}, [3]float64{slotLen, 0.010, slotW}, edgeAng)
		// Thin brass trim bezel framing the chip notch.
		s.metal.addBox([3]float64{mx, topY + 0.0015, mz}, [3]float64{slotLen + 0.012, 0.003, slotW + 0.010}, edgeAng)
		// Sunken trough interior.
		s.rail.addBox([3]float64{mx, topY + 0.0025, mz}, [3]float64{slotLen - 0.006, 0.002, slotW - 0.008}, edgeAng)

		// Brass corner reinforcement bracket & stud at vertex p0.
		vx := p0.x * 0.985
		vz := p0.z * 0.985
		vAng := math.Atan2(-vz, vx)
		s.metal.addBox([3]float64{vx, topY - rimH*0.5, vz}, [3]float64{0.036, rimH * 0.92, 0.036}, vAng)
		s.metal.addSphere([3]float64{p0.x * 0.94, topY + 0.003, p0.z * 0.94}, 0.007, 8, 6)
	}

	// 5. Four heavy lathe-turned saloon legs + cross-stretcher + brass footrail ring.
	legR := math.Min(0.050, math.Min(W, D)*0.036)
	legInsetX := (halfX - rimW*0.65) * 0.74
	legInsetZ := (halfZ - rimW*0.65) * 0.74
	legCoords := [4][2]float64{
		{-legInsetX, -legInsetZ},
		{legInsetX, -legInsetZ},
		{legInsetX, legInsetZ},
		{-legInsetX, legInsetZ},
	}
	legProf := [][2]float64{
		{legR * 0.72, 0.0},
		{legR * 0.85, apronBotY * 0.05},
		{legR * 0.56, apronBotY * 0.14},
		{legR * 0.96, apronBotY * 0.28},
		{legR * 0.68, apronBotY * 0.42},
		{legR * 1.05, apronBotY * 0.56},
		{legR * 0.72, apronBotY * 0.72},
		{legR * 0.92, apronBotY * 0.86},
		{legR * 0.88, apronBotY + 0.02},
	}
	for _, lc := range legCoords {
		s.wood.addLathe(legProf, 14, [3]float64{lc[0], 0, lc[1]})
		// Brass foot ferrule at floor contact.
		s.metal.addCylinder([3]float64{lc[0], 0, lc[1]}, [3]float64{lc[0], 0.042, lc[1]}, legR*0.78, legR*0.86, 12, true, true)
	}

	// Lower cross-stretcher H-frame & central boss.
	stretchY := apronBotY * 0.26
	s.wood.addCylinder([3]float64{-legInsetX, stretchY, -legInsetZ}, [3]float64{legInsetX, stretchY, legInsetZ}, 0.022, 0.022, 10, true, true)
	s.wood.addCylinder([3]float64{legInsetX, stretchY, -legInsetZ}, [3]float64{-legInsetX, stretchY, legInsetZ}, 0.022, 0.022, 10, true, true)
	s.wood.addCylinder([3]float64{0, stretchY - 0.028, 0}, [3]float64{0, stretchY + 0.028, 0}, 0.068, 0.068, 12, true, true)
	s.metal.addSphere([3]float64{0, stretchY + 0.045, 0}, 0.028, 10, 8)

	// Brass circular footrail ring encircling the legs.
	footRingR := math.Min(legInsetX, legInsetZ) * 1.18
	s.metal.addTorus([3]float64{0, 0.16, 0}, footRingR, 0.014, 0, 0, 0, 28, 10)
	for _, lc := range legCoords {
		ang := math.Atan2(lc[1], lc[0])
		rx, rz := math.Cos(ang)*footRingR, math.Sin(ang)*footRingR
		s.metal.addCylinder([3]float64{lc[0], 0.16, lc[1]}, [3]float64{rx, 0.16, rz}, 0.011, 0.011, 8, true, true)
	}

	// 6. Wild-West saloon tabletop props: brass kerosene lamp & amber whiskey glass on rim.
	lampX := (halfX - rimW*0.52) * 0.68
	lampZ := -(halfZ - rimW*0.52) * 0.68
	mpkrtAddKeroseneLamp(s, lampX, topY, lampZ, opts.Lit)

	glassX := -(halfX - rimW*0.52) * 0.72
	glassZ := -(halfZ - rimW*0.52) * 0.66
	mpkrtAddWhiskeyGlass(s, glassX, topY, glassZ)

	// 7. Optional mid-game poker chips, dealer button, reserve deck & dealt cards on octagonal felt.
	if opts.Chips {
		mpkrtAddSaloonPokerProps(s, math.Max(0.22, halfX-rimW), math.Max(0.22, halfZ-rimW), feltY, rng)
	}
}

// ---------------------------------------------------------------------------
// Style 3: VIP (Plush Burgundy-Felt & Walnut High-Roller Poker Table)
// ---------------------------------------------------------------------------

func mpkrtBuildVIP(s *mpkrtSlots, opts mpkrtOptions, rng *rand.Rand) {
	W, D, H := opts.Width, opts.Depth, opts.Height
	railW := math.Min(0.130, math.Min(W, D)*0.115)
	railH := math.Min(0.088, H*0.112)
	apronH := math.Min(0.105, H*0.135)
	railTopY := H
	feltY := railTopY - railH*0.58
	apronBotY := railTopY - railH - apronH

	halfX := W * 0.5
	halfZ := D * 0.5
	endSegs := 24

	// 1. Plush espresso leather perimeter armrest rail.
	railCenterLoop := mpkrtStadiumLoop(halfX-railW*0.5, halfZ-railW*0.5, endSegs)
	railProf := mpkrtPaddedRailProfile(railW, railH)
	s.rail.addSweptLoop(railCenterLoop, railProf, railTopY-railH)

	// Dual gilded gold trim piping rings flanking the leather rail.
	outerBeadLoop := mpkrtStadiumLoop(halfX-0.008, halfZ-0.008, endSegs)
	beadProf := [][2]float64{
		{-0.006, 0.0},
		{0.006, 0.0},
		{0.008, 0.007},
		{0.006, 0.014},
		{-0.006, 0.014},
		{-0.008, 0.007},
	}
	s.trim.addSweptLoop(outerBeadLoop, beadProf, railTopY-railH*0.86)
	innerBeadLoop := mpkrtStadiumLoop(math.Max(0.18, halfX-railW+0.006), math.Max(0.16, halfZ-railW+0.006), endSegs)
	s.trim.addSweptLoop(innerBeadLoop, beadProf, feltY+0.004)

	// 2. Polished walnut apron skirt with gilded brass lower valence moulding.
	apronLoop := mpkrtStadiumLoop(halfX-railW*0.52, halfZ-railW*0.52, endSegs)
	apronProf := [][2]float64{
		{-0.018, 0.0},
		{0.014, 0.0},
		{0.020, apronH * 0.20},
		{0.020, apronH * 0.85},
		{0.010, apronH},
		{-0.018, apronH},
	}
	s.wood.addSweptLoop(apronLoop, apronProf, apronBotY)

	valenceProf := [][2]float64{
		{0.014, 0.0},
		{0.026, 0.006},
		{0.026, 0.022},
		{0.014, 0.026},
	}
	s.metal.addSweptLoop(apronLoop, valenceProf, apronBotY+0.004)

	deckLoop := mpkrtStadiumLoop(halfX-railW*0.60, halfZ-railW*0.60, endSegs)
	s.wood.addLoopCap(deckLoop, apronBotY+0.004, false)

	// 3. Glowing warm amber recessed under-rail LED strip running full perimeter.
	if opts.Lit {
		ledLoop := mpkrtStadiumLoop(halfX-railW*0.26, halfZ-railW*0.26, endSegs)
		ledProf := [][2]float64{
			{0.0, 0.0},
			{0.011, 0.0},
			{0.011, 0.015},
			{0.0, 0.015},
		}
		s.led.addSweptLoop(ledLoop, ledProf, railTopY-railH-0.016)
	}

	// 4. Plush burgundy baize felt + inlaid gold betting line & center high-roller diamond emblem.
	feltHalfX := math.Max(0.20, halfX-railW+0.012)
	feltHalfZ := math.Max(0.18, halfZ-railW+0.012)
	feltLoop := mpkrtStadiumLoop(feltHalfX, feltHalfZ, endSegs)
	s.felt.addLoopCap(feltLoop, feltY, true)

	betInset := math.Min(0.17, math.Min(feltHalfX, feltHalfZ)*0.34)
	betLoop := mpkrtStadiumLoop(math.Max(0.12, feltHalfX-betInset), math.Max(0.10, feltHalfZ-betInset), endSegs)
	betProf := [][2]float64{
		{-0.009, 0.0},
		{0.009, 0.0},
		{0.009, 0.0022},
		{-0.009, 0.0022},
	}
	s.trim.addSweptLoop(betLoop, betProf, feltY+0.0005)

	// Subtle center diamond inlay on VIP burgundy felt.
	dSize := math.Min(0.14, feltHalfZ*0.32)
	s.trim.addBox([3]float64{0, feltY + 0.001, 0}, [3]float64{dSize, 0.0016, dSize}, math.Pi*0.25)

	// 5. Ten gilded brass recessed cupholders around the VIP rail.
	cupR := math.Min(0.042, railW*0.35)
	cupDepth := railH * 0.46
	cupAngles := []float64{-2.70, -2.18, -1.62, -1.06, -0.52, 0.42, 0.96, 1.57, 2.18, 2.72}
	for _, ang := range cupAngles {
		cx, cz := mpkrtPointOnStadium(halfX-railW*0.50, halfZ-railW*0.50, ang)
		mpkrtAddCupholder(s, cx, railTopY+0.001, cz, cupR, cupDepth)
	}

	// 6. Gilded brass-trimmed dealer chip tray & drop slot at -Z center.
	dealerZ := -(feltHalfZ - 0.068)
	mpkrtAddDealerTray(s, 0, feltY, dealerZ, math.Min(0.46, W*0.20), 0.14, opts.Chips, true)

	// 7. Heavy gilded brass & walnut twin pedestals with dual brass footrails.
	mpkrtAddTwinPedestals(s, W, D, apronBotY, true)

	// 8. Optional mid-game high-roller chip stacks, dealer button, card shoe & dealt cards.
	if opts.Chips {
		mpkrtAddStadiumPokerProps(s, feltHalfX, feltHalfZ, feltY, dealerZ, true, rng)
	}
}

// ---------------------------------------------------------------------------
// Shared Architectural & Prop Builders
// ---------------------------------------------------------------------------

func mpkrtPaddedRailProfile(railW, railH float64) [][2]float64 {
	hw := railW * 0.5
	segs := 10
	prof := make([][2]float64, 0, segs+4)
	// Flat bottom from inner edge to outer edge, then smooth rounded cushion arc over the top.
	prof = append(prof, [2]float64{-hw, 0.0})
	prof = append(prof, [2]float64{hw * 0.85, 0.0})
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := -0.15*math.Pi + t*1.30*math.Pi
		r := hw * math.Cos(ang)
		y := railH*0.42 + railH*0.58*math.Sin(ang)
		if y < 0 {
			y = 0
		}
		prof = append(prof, [2]float64{r, y})
	}
	prof = append(prof, [2]float64{-hw, 0.0})
	return prof
}

func mpkrtAddCupholder(s *mpkrtSlots, x, topY, z, r, depth float64) {
	// Outer metallic flange lip.
	lipProf := [][2]float64{
		{r * 0.82, -depth},
		{r * 0.90, -depth},
		{r * 0.90, -0.002},
		{r * 1.18, -0.002},
		{r * 1.18, 0.004},
		{r * 0.82, 0.004},
	}
	s.metal.addLathe(lipProf, 14, [3]float64{x, topY, z})
	// Recessed cup bottom disk.
	s.rail.addCylinder([3]float64{x, topY - depth, z}, [3]float64{x, topY - depth + 0.004, z}, r*0.84, r*0.84, 12, false, true)
}

func mpkrtAddDealerTray(s *mpkrtSlots, x, feltY, z, trayW, trayD float64, withChips, vip bool) {
	// Recessed tray housing bezel.
	if vip {
		s.metal.addBox([3]float64{x, feltY + 0.008, z}, [3]float64{trayW + 0.022, 0.016, trayD + 0.022}, 0)
	} else {
		s.rail.addBox([3]float64{x, feltY + 0.008, z}, [3]float64{trayW + 0.020, 0.016, trayD + 0.020}, 0)
	}
	// Tray recessed bed.
	s.wood.addBox([3]float64{x, feltY + 0.006, z}, [3]float64{trayW, 0.010, trayD}, 0)

	// Six chip trough dividers.
	slots := 6
	slotW := trayW / float64(slots)
	for i := 0; i <= slots; i++ {
		dx := -trayW*0.5 + float64(i)*slotW
		s.metal.addBox([3]float64{x + dx, feltY + 0.015, z}, [3]float64{0.006, 0.018, trayD - 0.008}, 0)
	}

	// Banked chip tubes inside the dealer tray when chips are enabled.
	if withChips {
		for i := 0; i < slots; i++ {
			cx := x - trayW*0.5 + (float64(i)+0.5)*slotW
			var b *mpkrtBuilder
			switch i % 3 {
			case 0:
				b = &s.chipRed
			case 1:
				b = &s.chipBlue
			default:
				b = &s.ivory
			}
			// Horizontal roll of stacked chips lying in the trough along Z.
			b.addCylinder(
				[3]float64{cx, feltY + 0.021, z - trayD*0.36},
				[3]float64{cx, feltY + 0.021, z + trayD*0.36},
				slotW*0.36, slotW*0.36, 10, true, true,
			)
		}
	}

	// Metal cash drop slot & brass/steel push paddle to the right of the tray.
	dropX := x + trayW*0.5 + 0.065
	s.metal.addBox([3]float64{dropX, feltY + 0.005, z}, [3]float64{0.072, 0.008, 0.024}, 0)
	s.rail.addBox([3]float64{dropX, feltY + 0.009, z}, [3]float64{0.054, 0.003, 0.008}, 0)
}

func mpkrtAddTwinPedestals(s *mpkrtSlots, W, D, apronBotY float64, vip bool) {
	pedX := W * 0.25
	plinthW := math.Min(0.46, W*0.22)
	plinthD := math.Min(0.68, D*0.58)
	colR := math.Min(0.115, math.Min(W, D)*0.095)

	for _, side := range []float64{-1.0, 1.0} {
		cx := side * pedX

		// Stepped floor plinth grounded at y = 0.
		s.wood.addBox([3]float64{cx, 0.022, 0}, [3]float64{plinthW, 0.044, plinthD}, 0)
		s.wood.addBox([3]float64{cx, 0.060, 0}, [3]float64{plinthW * 0.84, 0.036, plinthD * 0.84}, 0)
		if vip {
			// Gilded brass plinth trim skirt & upper collar.
			s.metal.addBox([3]float64{cx, 0.046, 0}, [3]float64{plinthW * 0.90, 0.014, plinthD * 0.90}, 0)
			s.metal.addBox([3]float64{cx, 0.084, 0}, [3]float64{plinthW * 0.66, 0.018, plinthD * 0.66}, 0)
		}

		// Main pedestal column from plinth top up to apron underside.
		colProf := [][2]float64{
			{colR * 1.25, 0.078},
			{colR * 1.05, 0.13},
			{colR * 0.92, apronBotY * 0.35},
			{colR * 0.86, apronBotY * 0.68},
			{colR * 1.02, apronBotY * 0.86},
			{colR * 1.32, apronBotY + 0.008},
		}
		s.wood.addLathe(colProf, 16, [3]float64{cx, 0, 0})

		// Decorative metallic rings on the column.
		ringYs := []float64{0.14, apronBotY * 0.52, apronBotY * 0.86}
		if vip {
			for _, ry := range ringYs {
				s.metal.addTorus([3]float64{cx, ry, 0}, colR*1.04, 0.016, 0, 0, 0, 18, 8)
			}
			// Fluted vertical brass accent ribs around VIP pedestals.
			for k := 0; k < 6; k++ {
				ang := float64(k) * math.Pi / 3.0
				rx := cx + math.Cos(ang)*colR*0.95
				rz := math.Sin(ang) * colR * 0.95
				s.metal.addCylinder([3]float64{rx, 0.13, rz}, [3]float64{rx, apronBotY * 0.86, rz}, 0.011, 0.011, 8, true, true)
			}
		} else {
			s.metal.addTorus([3]float64{cx, 0.13, 0}, colR*1.02, 0.012, 0, 0, 0, 16, 8)
			s.metal.addTorus([3]float64{cx, apronBotY * 0.86, 0}, colR*1.02, 0.012, 0, 0, 0, 16, 8)
		}
	}

	// Central connecting stretcher beam between the two pedestals.
	stretcherY := apronBotY * 0.30
	s.wood.addBox([3]float64{0, stretcherY, 0}, [3]float64{pedX*2.0 - colR, 0.065, 0.095}, 0)
	if vip {
		s.metal.addBox([3]float64{0, stretcherY + 0.036, 0}, [3]float64{pedX*2.0 - colR*1.2, 0.012, 0.104}, 0)
	}

	// Dual metallic footrail bars along both +Z and -Z sides.
	footY := 0.16
	footZ := plinthD * 0.52
	footLen := pedX*2.0 + plinthW*0.60
	for _, zSide := range []float64{-1.0, 1.0} {
		fz := zSide * footZ
		s.metal.addCylinder([3]float64{-footLen * 0.5, footY, fz}, [3]float64{footLen * 0.5, footY, fz}, 0.016, 0.016, 10, true, true)
		// Support brackets connecting footrail to pedestals.
		for _, xSide := range []float64{-1.0, 1.0} {
			bx := xSide * pedX
			s.metal.addCylinder([3]float64{bx, footY, 0}, [3]float64{bx, footY, fz}, 0.012, 0.012, 8, true, true)
			s.metal.addCylinder([3]float64{bx, 0.02, fz}, [3]float64{bx, footY, fz}, 0.012, 0.012, 8, true, true)
		}
	}
}

func mpkrtAddOctagonRim(s *mpkrtSlots, outer, inner []mpkrtLoopPt, botY, topY, feltY float64) {
	n := len(outer)
	chamfer := 0.012
	for i := 0; i < n; i++ {
		next := (i + 1) % n
		o0, o1 := outer[i], outer[next]
		i0, i1 := inner[i], inner[next]

		// Top flat rim surface.
		s.rail.addFlatQuad(
			[3]float64{o0.x, topY, o0.z},
			[3]float64{o1.x, topY, o1.z},
			[3]float64{i1.x, topY, i1.z},
			[3]float64{i0.x, topY, i0.z},
		)
		// Outer vertical face with subtle lower chamfer.
		s.rail.addFlatQuad(
			[3]float64{o0.x, botY + chamfer, o0.z},
			[3]float64{o1.x, botY + chamfer, o1.z},
			[3]float64{o1.x, topY, o1.z},
			[3]float64{o0.x, topY, o0.z},
		)
		// Lower bevel returning inward.
		s.wood.addFlatQuad(
			[3]float64{o0.x * 0.96, botY, o0.z * 0.96},
			[3]float64{o1.x * 0.96, botY, o1.z * 0.96},
			[3]float64{o1.x, botY + chamfer, o1.z},
			[3]float64{o0.x, botY + chamfer, o0.z},
		)
		// Inner step down to the recessed baize felt.
		s.wood.addFlatQuad(
			[3]float64{i1.x, feltY, i1.z},
			[3]float64{i0.x, feltY, i0.z},
			[3]float64{i0.x, topY, i0.z},
			[3]float64{i1.x, topY, i1.z},
		)
		// Underside ring closure.
		s.wood.addFlatQuad(
			[3]float64{i0.x, botY, i0.z},
			[3]float64{i1.x, botY, i1.z},
			[3]float64{o1.x * 0.96, botY, o1.z * 0.96},
			[3]float64{o0.x * 0.96, botY, o0.z * 0.96},
		)
	}
}

func mpkrtAddKeroseneLamp(s *mpkrtSlots, x, baseY, z float64, lit bool) {
	// Stepped brass base & oil reservoir fount.
	fountProf := [][2]float64{
		{0.056, 0.0},
		{0.058, 0.012},
		{0.036, 0.024},
		{0.026, 0.044},
		{0.062, 0.072},
		{0.064, 0.098},
		{0.042, 0.122},
		{0.028, 0.132},
		{0.034, 0.146},
		{0.026, 0.156},
	}
	s.metal.addLathe(fountProf, 16, [3]float64{x, baseY, z})
	// Wick adjuster thumbwheel on the side.
	s.metal.addCylinder([3]float64{x + 0.024, baseY + 0.140, z}, [3]float64{x + 0.048, baseY + 0.140, z}, 0.004, 0.004, 8, true, true)
	s.metal.addCylinder([3]float64{x + 0.046, baseY + 0.140, z}, [3]float64{x + 0.052, baseY + 0.140, z}, 0.010, 0.010, 10, true, true)

	// Tapered bulbous glass chimney.
	chimneyProf := [][2]float64{
		{0.027, 0.150},
		{0.044, 0.188},
		{0.042, 0.222},
		{0.024, 0.268},
		{0.022, 0.305},
	}
	s.glass.addLathe(chimneyProf, 16, [3]float64{x, baseY, z})

	// Emissive teardrop kerosene flame inside the glass chimney when lit.
	if lit {
		flameProf := [][2]float64{
			{0.002, 0.160},
			{0.012, 0.174},
			{0.010, 0.194},
			{0.002, 0.214},
		}
		s.led.addLathe(flameProf, 12, [3]float64{x, baseY, z})
	}
}

func mpkrtAddWhiskeyGlass(s *mpkrtSlots, x, baseY, z float64) {
	// Heavy-bottomed rocks tumbler.
	glassProf := [][2]float64{
		{0.028, 0.0},
		{0.030, 0.016},
		{0.034, 0.078},
		{0.031, 0.078},
		{0.026, 0.018},
		{0.002, 0.018},
	}
	s.glass.addLathe(glassProf, 14, [3]float64{x, baseY, z})
}

// ---------------------------------------------------------------------------
// Mid-Game Poker Props (Chips, Central Pot, Dealer Puck, Cards & Shoe)
// ---------------------------------------------------------------------------

func mpkrtAddStadiumPokerProps(s *mpkrtSlots, feltHalfX, feltHalfZ, feltY, dealerZ float64, vip bool, rng *rand.Rand) {
	// 1. 5-card community board (flop, turn, river) centered on the felt.
	mpkrtAddCommunityBoard(s, 0, feltY, 0.02, rng)

	// 2. Central pot pile of clay chips slightly behind the community board.
	mpkrtAddPotPile(s, 0, feltY, -0.14, rng)

	// 3. Player seats around the stadium perimeter (skipping dealer station at -Z center).
	seatAngles := []float64{-2.60, -2.02, -0.52, 0.45, 1.05, 1.62, 2.18, 2.70}
	if vip {
		seatAngles = []float64{-2.65, -2.10, -0.50, 0.40, 0.96, 1.57, 2.18, 2.72}
	}
	stackRx := math.Max(0.14, feltHalfX-0.11)
	stackRz := math.Max(0.12, feltHalfZ-0.11)
	cardRx := math.Max(0.12, feltHalfX-0.20)
	cardRz := math.Max(0.10, feltHalfZ-0.20)

	for idx, ang := range seatAngles {
		sx, sz := mpkrtPointOnStadium(stackRx, stackRz, ang)
		// 2-3 chip stacks per player.
		nStacks := 2 + rng.Intn(2)
		for k := 0; k < nStacks; k++ {
			offAng := ang + float64(k-1)*0.11
			ox := sx + math.Cos(offAng+math.Pi*0.5)*float64(k-1)*0.044 + (rng.Float64()-0.5)*0.008
			oz := sz - math.Sin(offAng+math.Pi*0.5)*float64(k-1)*0.044 + (rng.Float64()-0.5)*0.008
			count := 4 + rng.Intn(7)
			mpkrtAddChipStack(s, ox, feltY, oz, count, (idx+k)%3, rng)
		}

		// Two slightly fanned face-down hole cards in front of the player.
		cx, cz := mpkrtPointOnStadium(cardRx, cardRz, ang)
		faceAng := math.Atan2(-cz, cx) + math.Pi*0.5
		mpkrtAddHoleCards(s, cx, feltY, cz, faceAng, rng)

		// Place white dealer button puck next to seat 3.
		if idx == 3 {
			mpkrtAddDealerPuck(s, cx-0.095, feltY, cz-0.03)
		}
	}

	// 4. Angled dealing card shoe next to the dealer chip tray.
	mpkrtAddCardShoe(s, -math.Min(0.32, feltHalfX*0.34), feltY, dealerZ+0.02, 0.24)
}

func mpkrtAddSaloonPokerProps(s *mpkrtSlots, feltHalfX, feltHalfZ, feltY float64, rng *rand.Rand) {
	// 1. 5-card community board across the center of the octagonal felt.
	mpkrtAddCommunityBoard(s, 0, feltY, 0.01, rng)

	// 2. Central pot pile.
	mpkrtAddPotPile(s, 0, feltY, -0.12, rng)

	// 3. Six active player seats around the octagonal felt.
	rStackX := feltHalfX * 0.72
	rStackZ := feltHalfZ * 0.72
	rCardX := feltHalfX * 0.54
	rCardZ := feltHalfZ * 0.54

	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + math.Pi/6.0
		sx := math.Cos(ang) * rStackX
		sz := -math.Sin(ang) * rStackZ
		for k := 0; k < 2; k++ {
			ox := sx + math.Cos(ang+math.Pi*0.5)*float64(k)*0.045 + (rng.Float64()-0.5)*0.008
			oz := sz - math.Sin(ang+math.Pi*0.5)*float64(k)*0.045 + (rng.Float64()-0.5)*0.008
			mpkrtAddChipStack(s, ox, feltY, oz, 4+rng.Intn(6), (i+k)%3, rng)
		}

		cx := math.Cos(ang) * rCardX
		cz := -math.Sin(ang) * rCardZ
		faceAng := ang + math.Pi*0.5
		mpkrtAddHoleCards(s, cx, feltY, cz, faceAng, rng)
		if i == 1 {
			mpkrtAddDealerPuck(s, cx+0.085, feltY, cz)
		}
	}

	// 4. Stacked reserve deck on the felt.
	s.ivory.addBox([3]float64{-feltHalfX * 0.42, feltY + 0.010, -feltHalfZ * 0.36}, [3]float64{0.064, 0.019, 0.089}, 0.22)
	s.chipBlue.addBox([3]float64{-feltHalfX * 0.42, feltY + 0.020, -feltHalfZ * 0.36}, [3]float64{0.056, 0.0014, 0.081}, 0.22)
}

func mpkrtAddChipStack(s *mpkrtSlots, x, feltY, z float64, count, colorIdx int, rng *rand.Rand) {
	chipR := 0.0195
	chipH := 0.0034
	var b *mpkrtBuilder
	switch colorIdx % 3 {
	case 0:
		b = &s.chipRed
	case 1:
		b = &s.chipBlue
	default:
		b = &s.ivory
	}
	y := feltY
	for i := 0; i < count; i++ {
		jx := (rng.Float64() - 0.5) * 0.0022
		jz := (rng.Float64() - 0.5) * 0.0022
		b.addCylinder([3]float64{x + jx, y, z + jz}, [3]float64{x + jx, y + chipH, z + jz}, chipR, chipR, 12, i == 0, true)
		y += chipH
	}
}

func mpkrtAddPotPile(s *mpkrtSlots, x, feltY, z float64, rng *rand.Rand) {
	// Cluster of small chip stacks + loose chips in the center pot.
	for i := 0; i < 6; i++ {
		ang := float64(i)*math.Pi/3.0 + rng.Float64()*0.35
		dist := 0.028 + rng.Float64()*0.055
		px := x + math.Cos(ang)*dist
		pz := z + math.Sin(ang)*dist
		mpkrtAddChipStack(s, px, feltY, pz, 2+rng.Intn(4), i%3, rng)
	}
	// Extra loose chips around the pot.
	for i := 0; i < 5; i++ {
		px := x + (rng.Float64()-0.5)*0.16
		pz := z + (rng.Float64()-0.5)*0.10
		mpkrtAddChipStack(s, px, feltY, pz, 1, (i+1)%3, rng)
	}
}

func mpkrtAddDealerPuck(s *mpkrtSlots, x, feltY, z float64) {
	s.ivory.addCylinder([3]float64{x, feltY, z}, [3]float64{x, feltY + 0.0085, z}, 0.028, 0.026, 16, true, true)
	s.rail.addCylinder([3]float64{x, feltY + 0.0085, z}, [3]float64{x, feltY + 0.0096, z}, 0.016, 0.016, 12, false, true)
}

func mpkrtAddHoleCards(s *mpkrtSlots, x, feltY, z, yaw float64, rng *rand.Rand) {
	cardW, cardH, cardD := 0.063, 0.0014, 0.088
	for c := 0; c < 2; c++ {
		shift := (float64(c) - 0.5) * 0.028
		ang := yaw + (float64(c)-0.5)*0.24 + (rng.Float64()-0.5)*0.08
		cx := x + math.Cos(yaw)*shift
		cz := z - math.Sin(yaw)*shift
		cy := feltY + cardH*0.5 + float64(c)*cardH*1.15
		s.ivory.addBox([3]float64{cx, cy, cz}, [3]float64{cardW, cardH, cardD}, ang)
		// Colored card-back graphic inset.
		s.chipBlue.addBox([3]float64{cx, cy + cardH*0.55, cz}, [3]float64{cardW * 0.84, 0.0005, cardD * 0.86}, ang)
	}
}

func mpkrtAddCommunityBoard(s *mpkrtSlots, x, feltY, z float64, rng *rand.Rand) {
	cardW, cardH, cardD := 0.063, 0.0014, 0.088
	spacing := 0.078
	for i := 0; i < 5; i++ {
		cx := x + (float64(i)-2.0)*spacing
		cz := z + (rng.Float64()-0.5)*0.006
		ang := (rng.Float64() - 0.5) * 0.06
		cy := feltY + cardH*0.5
		s.ivory.addBox([3]float64{cx, cy, cz}, [3]float64{cardW, cardH, cardD}, ang)
		// Face-up suit pip accents in the center of each board card.
		if i%2 == 0 {
			s.chipRed.addBox([3]float64{cx, cy + cardH*0.65, cz}, [3]float64{0.016, 0.0006, 0.016}, ang+math.Pi*0.25)
		} else {
			s.rail.addBox([3]float64{cx, cy + cardH*0.65, cz}, [3]float64{0.015, 0.0006, 0.015}, ang+math.Pi*0.25)
		}
	}
}

func mpkrtAddCardShoe(s *mpkrtSlots, x, feltY, z, yaw float64) {
	// Dark wooden/acrylic dealing shoe body with sloped front lip.
	shoeW, shoeH, shoeL := 0.086, 0.072, 0.22
	s.wood.addBox([3]float64{x, feltY + shoeH*0.5, z}, [3]float64{shoeW, shoeH, shoeL}, yaw)
	s.glass.addBox([3]float64{x, feltY + shoeH + 0.004, z}, [3]float64{shoeW * 0.94, 0.008, shoeL * 0.92}, yaw)
	// Brass weighted roller & front dealing lip.
	fx := x + math.Sin(yaw)*shoeL*0.48
	fz := z + math.Cos(yaw)*shoeL*0.48
	s.metal.addBox([3]float64{fx, feltY + 0.018, fz}, [3]float64{shoeW * 0.88, 0.010, 0.022}, yaw)
	// Visible stacked card deck inside the shoe front.
	s.ivory.addBox([3]float64{fx, feltY + 0.036, fz - math.Cos(yaw)*0.015}, [3]float64{shoeW * 0.78, 0.044, 0.012}, yaw)
}

// ---------------------------------------------------------------------------
// 2D Perimeter Loop Generators (CCW when viewed from +Y)
// ---------------------------------------------------------------------------

type mpkrtLoopPt struct {
	x, z   float64
	nx, nz float64
}

// mpkrtStadiumLoop returns a closed CCW loop (from +Y) around a stadium-oval
// with half-extents halfX and halfZ.
func mpkrtStadiumLoop(halfX, halfZ float64, endSegs int) []mpkrtLoopPt {
	if endSegs < 8 {
		endSegs = 8
	}
	if halfX >= halfZ {
		r := halfZ
		straight := halfX - r
		pts := make([]mpkrtLoopPt, 0, 2*(endSegs+1))
		// Right semicircle (+X end): angle -pi/2 -> +pi/2 (CCW from +Y: x=+cos, z=-sin).
		for i := 0; i <= endSegs; i++ {
			ang := -math.Pi*0.5 + float64(i)*math.Pi/float64(endSegs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pts = append(pts, mpkrtLoopPt{
				x:  straight + r*ca,
				z:  -r * sa,
				nx: ca,
				nz: -sa,
			})
		}
		// Left semicircle (-X end): angle +pi/2 -> +3*pi/2.
		for i := 0; i <= endSegs; i++ {
			ang := math.Pi*0.5 + float64(i)*math.Pi/float64(endSegs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			pts = append(pts, mpkrtLoopPt{
				x:  -straight + r*ca,
				z:  -r * sa,
				nx: ca,
				nz: -sa,
			})
		}
		return pts
	}

	// Vertical stadium when depth > width.
	r := halfX
	straight := halfZ - r
	pts := make([]mpkrtLoopPt, 0, 2*(endSegs+1))
	// Top semicircle (-Z end): angle 0 -> pi.
	for i := 0; i <= endSegs; i++ {
		ang := float64(i) * math.Pi / float64(endSegs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts = append(pts, mpkrtLoopPt{
			x:  r * ca,
			z:  -straight - r*sa,
			nx: ca,
			nz: -sa,
		})
	}
	// Bottom semicircle (+Z end): angle pi -> 2*pi.
	for i := 0; i <= endSegs; i++ {
		ang := math.Pi + float64(i)*math.Pi/float64(endSegs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		pts = append(pts, mpkrtLoopPt{
			x:  r * ca,
			z:  straight - r*sa,
			nx: ca,
			nz: -sa,
		})
	}
	return pts
}

func mpkrtPointOnStadium(halfX, halfZ, ang float64) (float64, float64) {
	ca, sa := math.Cos(ang), math.Sin(ang)
	if halfX >= halfZ {
		r := halfZ
		straight := halfX - r
		// Smooth projection along stadium perimeter.
		if math.Abs(ca) > 0.35 {
			sx := straight
			if ca < 0 {
				sx = -straight
			}
			endAng := math.Atan2(sa, ca)
			return sx + r*math.Cos(endAng), -r * math.Sin(endAng)
		}
		// Straight sections along ±Z.
		x := ca / 0.35 * straight
		z := -r
		if sa < 0 {
			z = r
		}
		return x, z
	}
	return halfX * ca, -halfZ * sa
}

// mpkrtOctagonLoop returns the 8 CCW vertices (from +Y) of an axis-aligned
// regular octagon scaled to halfX and halfZ.
func mpkrtOctagonLoop(halfX, halfZ float64) []mpkrtLoopPt {
	// Inscribed in [-halfX, +halfX] x [-halfZ, +halfZ] with flat sides at ±X, ±Z.
	scale := 1.0 / math.Cos(math.Pi/8.0)
	pts := make([]mpkrtLoopPt, 8)
	for i := 0; i < 8; i++ {
		ang := math.Pi/8.0 + float64(i)*math.Pi/4.0
		ca, sa := math.Cos(ang), math.Sin(ang)
		x := halfX * scale * ca
		z := -halfZ * scale * sa
		nx, nz := ca, -sa
		l := math.Hypot(nx, nz)
		if l > 1e-9 {
			nx /= l
			nz /= l
		}
		pts[i] = mpkrtLoopPt{x: x, z: z, nx: nx, nz: nz}
	}
	return pts
}

// ---------------------------------------------------------------------------
// Mesh Builder & Geometry Primitives
// ---------------------------------------------------------------------------

type mpkrtBuilder struct {
	pos []math3d.Vec3
	nrm []math3d.Vec3
	uv  []math3d.Vec2
	idx []uint32
}

func (b *mpkrtBuilder) addVert(p, n [3]float64, u, v float64) uint32 {
	nn := mpkrtNorm3(n)
	id := uint32(len(b.pos))
	b.pos = append(b.pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
	b.nrm = append(b.nrm, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
	b.uv = append(b.uv, math3d.Vec2{X: float32(u), Y: float32(v)})
	return id
}

func (b *mpkrtBuilder) addTri(i0, i1, i2 uint32) {
	b.idx = append(b.idx, i0, i1, i2)
}

func (b *mpkrtBuilder) addQuad(i0, i1, i2, i3 uint32) {
	b.idx = append(b.idx, i0, i1, i2, i0, i2, i3)
}

func (b *mpkrtBuilder) addFlatQuad(p0, p1, p2, p3 [3]float64) {
	n := mpkrtFaceNormal(p0, p1, p2)
	a := b.addVert(p0, n, 0, 0)
	c := b.addVert(p1, n, 1, 0)
	d := b.addVert(p2, n, 1, 1)
	e := b.addVert(p3, n, 0, 1)
	b.addQuad(a, c, d, e)
}

func (b *mpkrtBuilder) translateY(dy float64) {
	fdy := float32(dy)
	for i := range b.pos {
		b.pos[i].Y += fdy
	}
}

func (b *mpkrtBuilder) toMesh() render3d.Mesh {
	return sceneuvupright.Mesh(render3d.Mesh{
		Positions: b.pos,
		Normals:   b.nrm,
		UVs:       b.uv,
		Indices:   authorwinding.WithArea(b.pos, b.idx),
	})
}

func (b *mpkrtBuilder) addLoopCap(loop []mpkrtLoopPt, y float64, faceUp bool) {
	n := len(loop)
	if n < 3 {
		return
	}
	normal := [3]float64{0, 1, 0}
	if !faceUp {
		normal = [3]float64{0, -1, 0}
	}
	cx, cz := 0.0, 0.0
	for _, pt := range loop {
		cx += pt.x
		cz += pt.z
	}
	cx /= float64(n)
	cz /= float64(n)

	cID := b.addVert([3]float64{cx, y, cz}, normal, 0.5, 0.5)
	ringStart := uint32(len(b.pos))
	for _, pt := range loop {
		b.addVert([3]float64{pt.x, y, pt.z}, normal, 0.5+pt.x*0.5, 0.5+pt.z*0.5)
	}
	for i := 0; i < n; i++ {
		next := (i + 1) % n
		if faceUp {
			b.addTri(cID, ringStart+uint32(i), ringStart+uint32(next))
		} else {
			b.addTri(cID, ringStart+uint32(next), ringStart+uint32(i))
		}
	}
}

func (b *mpkrtBuilder) addSweptLoop(loop []mpkrtLoopPt, profile [][2]float64, baseY float64) {
	n := len(loop)
	m := len(profile)
	if n < 3 || m < 2 {
		return
	}
	base := uint32(len(b.pos))
	for i := 0; i <= n; i++ {
		pt := loop[i%n]
		u := float64(i) / float64(n)
		for j, pr := range profile {
			r, y := pr[0], pr[1]
			var dr, dy float64
			switch {
			case j == 0:
				dr = profile[1][0] - r
				dy = profile[1][1] - y
			case j == m-1:
				dr = r - profile[j-1][0]
				dy = y - profile[j-1][1]
			default:
				dr = profile[j+1][0] - profile[j-1][0]
				dy = profile[j+1][1] - profile[j-1][1]
			}
			v := float64(j) / float64(m-1)
			p := [3]float64{pt.x + pt.nx*r, baseY + y, pt.z + pt.nz*r}
			norm := [3]float64{pt.nx * dy, -dr, pt.nz * dy}
			if mpkrtLen3(norm) < 1e-7 {
				norm = [3]float64{pt.nx, 0, pt.nz}
			}
			b.addVert(p, norm, u, v)
		}
	}
	stride := uint32(m)
	for i := 0; i < n; i++ {
		for j := 0; j < m-1; j++ {
			a := base + uint32(i)*stride + uint32(j)
			c := a + stride
			d := c + 1
			e := a + 1
			b.addQuad(a, c, d, e)
		}
	}
}

func (b *mpkrtBuilder) addBox(center, size [3]float64, rotY float64) {
	b.addTiltedBox(center, size, 0, rotY, 0)
}

func (b *mpkrtBuilder) addTiltedBox(center, size [3]float64, rotX, rotY, rotZ float64) {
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
		rn := mpkrtRotXYZ(f.n, rotX, rotY, rotZ)
		var ids [4]uint32
		for i := 0; i < 4; i++ {
			rp := mpkrtRotXYZ(f.v[i], rotX, rotY, rotZ)
			p := [3]float64{center[0] + rp[0], center[1] + rp[1], center[2] + rp[2]}
			ids[i] = b.addVert(p, rn, uvs[i][0], uvs[i][1])
		}
		b.addQuad(ids[0], ids[1], ids[2], ids[3])
	}
}

func (b *mpkrtBuilder) addSphere(center [3]float64, radius float64, slices, stacks int) {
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

func (b *mpkrtBuilder) addCylinder(p0, p1 [3]float64, r0, r1 float64, sides int, cap0, cap1 bool) {
	if sides < 6 {
		sides = 6
	}
	axis := mpkrtSub3(p1, p0)
	length := mpkrtLen3(axis)
	if length < 1e-7 {
		return
	}
	up := mpkrtScale3(axis, 1.0/length)
	ref := [3]float64{0, 1, 0}
	if math.Abs(mpkrtDot3(up, ref)) > 0.92 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis := mpkrtNorm3(mpkrtCross3(ref, up))
	vAxis := mpkrtCross3(up, uAxis)
	slope := (r0 - r1) / length

	base := uint32(len(b.pos))
	for i := 0; i <= sides; i++ {
		u := float64(i) / float64(sides)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radDir := mpkrtAdd3(mpkrtScale3(uAxis, ca), mpkrtScale3(vAxis, sa))
		n := mpkrtNorm3(mpkrtAdd3(radDir, mpkrtScale3(up, slope)))
		v0 := mpkrtAdd3(p0, mpkrtScale3(radDir, r0))
		v1 := mpkrtAdd3(p1, mpkrtScale3(radDir, r1))
		b.addVert(v0, n, u, 0)
		b.addVert(v1, n, u, 1)
	}
	for i := 0; i < sides; i++ {
		a := base + uint32(i*2)
		c := a + 1
		d := a + 3
		e := a + 2
		b.addQuad(a, e, d, c)
	}

	if cap0 && r0 > 1e-6 {
		n0 := mpkrtScale3(up, -1)
		cID := b.addVert(p0, n0, 0.5, 0.5)
		ringStart := uint32(len(b.pos))
		for i := 0; i <= sides; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(sides)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radDir := mpkrtAdd3(mpkrtScale3(uAxis, ca), mpkrtScale3(vAxis, sa))
			b.addVert(mpkrtAdd3(p0, mpkrtScale3(radDir, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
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
			radDir := mpkrtAdd3(mpkrtScale3(uAxis, ca), mpkrtScale3(vAxis, sa))
			b.addVert(mpkrtAdd3(p1, mpkrtScale3(radDir, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < sides; i++ {
			b.addTri(cID, ringStart+uint32(i), ringStart+uint32(i+1))
		}
	}
}

func (b *mpkrtBuilder) addLathe(profile [][2]float64, sides int, center [3]float64) {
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
			if mpkrtLen3(n) < 1e-7 {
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

func (b *mpkrtBuilder) addTorus(center [3]float64, majorR, minorR, tiltX, tiltY, tiltZ float64, segs, tubeSegs int) {
	if segs < 8 {
		segs = 8
	}
	if tubeSegs < 6 {
		tubeSegs = 6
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
			rp := mpkrtRotXYZ(lp, tiltX, tiltY, tiltZ)
			rn := mpkrtRotXYZ(ln, tiltX, tiltY, tiltZ)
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

// ---------------------------------------------------------------------------
// Small Vector Math Helpers
// ---------------------------------------------------------------------------

func mpkrtRotXYZ(v [3]float64, rx, ry, rz float64) [3]float64 {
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

func mpkrtAdd3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mpkrtSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mpkrtScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mpkrtDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mpkrtCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mpkrtLen3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mpkrtNorm3(a [3]float64) [3]float64 {
	l := mpkrtLen3(a)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mpkrtFaceNormal(a, b, c [3]float64) [3]float64 {
	return mpkrtNorm3(mpkrtCross3(mpkrtSub3(b, a), mpkrtSub3(c, a)))
}

func mpkrtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e4) / 1e4
		}
	}
	return v
}
