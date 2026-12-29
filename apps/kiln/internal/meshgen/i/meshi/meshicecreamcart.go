package meshi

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
	miccDefaultStyle    = "pushcart"
	miccDefaultUmbrella = true
	miccDefaultOpen     = false
	miccDefaultFlavors  = 4
	miccDefaultPalette  = ""
	miccDefaultSeed     = int64(1)

	miccMinWidth   = 0.5
	miccMaxWidth   = 2.5
	miccMinDepth   = 0.4
	miccMaxDepth   = 2.0
	miccMinHeight  = 0.6
	miccMaxHeight  = 1.6
	miccMinFlavors = 3
	miccMaxFlavors = 6
)

var MeshicecreamcartCommand = &clikit.Command{
	Name:    "meshicecreamcart",
	Summary: "Generate procedural ice-cream pushcart, Italian gelato cart, and vintage ice-cream tricycle GLBs",
	Define:  miccDefine,
}

type miccOptions struct {
	Style    string
	Width    float64
	Depth    float64
	Height   float64
	Umbrella bool
	Open     bool
	Flavors  int
	Palette  string
	Seed     int64
}

type miccReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Palette   string     `json:"palette"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Umbrella  bool       `json:"umbrella"`
	Open      bool       `json:"open"`
	Flavors   int        `json:"flavors"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type miccResult struct {
	clikit.Result
	miccReport
}

func miccDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		umbrella bool
		open     bool
		flavors  int
		palette  string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", miccDefaultStyle, "cart `style`: pushcart, gelato, or tricycle")
	fs.Float64Var(&width, "width", 0, "cart body `width` in meters (0 uses style default, otherwise 0.5..2.5)")
	fs.Float64Var(&depth, "depth", 0, "cart body `depth` in meters (0 uses style default, otherwise 0.4..2.0)")
	fs.Float64Var(&height, "height", 0, "countertop `height` in meters (0 uses style default, otherwise 0.6..1.6)")
	fs.BoolVar(&umbrella, "umbrella", miccDefaultUmbrella, "include striped sun umbrella or scalloped canopy")
	clikit.OpenSwitchVar(fs, &open, "open", miccDefaultOpen, "open `fraction`, 0 or 1: prop freezer lid open to showcase ice-cream tubs")
	fs.IntVar(&flavors, "flavors", miccDefaultFlavors, "number of gelato or ice-cream flavor `tubs` (3..6)")
	fs.StringVar(&palette, "palette", miccDefaultPalette, "enamel `palette`: pastel, mint, vintage, or cream (empty uses style default)")
	fs.Int64Var(&seed, "seed", miccDefaultSeed, "deterministic PRNG `seed` for scoop swirl and cone variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh icecreamcart takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh icecreamcart needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !miccValidStyle(styleNorm) {
			return clikit.Usagef("-style must be pushcart, gelato, or tricycle, got %q", style)
		}

		defW, defD, defH := miccDefaultDims(styleNorm)
		if width == 0 {
			width = defW
		} else if math.IsNaN(width) || math.IsInf(width, 0) || width < miccMinWidth || width > miccMaxWidth {
			return clikit.Usagef("-width must be 0 or in [%.1f, %.1f], got %v", miccMinWidth, miccMaxWidth, width)
		}
		if depth == 0 {
			depth = defD
		} else if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < miccMinDepth || depth > miccMaxDepth {
			return clikit.Usagef("-depth must be 0 or in [%.1f, %.1f], got %v", miccMinDepth, miccMaxDepth, depth)
		}
		if height == 0 {
			height = defH
		} else if math.IsNaN(height) || math.IsInf(height, 0) || height < miccMinHeight || height > miccMaxHeight {
			return clikit.Usagef("-height must be 0 or in [%.1f, %.1f], got %v", miccMinHeight, miccMaxHeight, height)
		}

		if flavors < miccMinFlavors || flavors > miccMaxFlavors {
			return clikit.Usagef("-flavors must be in [%d, %d], got %d", miccMinFlavors, miccMaxFlavors, flavors)
		}

		paletteNorm := strings.ToLower(strings.TrimSpace(palette))
		if paletteNorm == "" {
			paletteNorm = miccDefaultPaletteForStyle(styleNorm)
		} else if !miccValidPalette(paletteNorm) {
			return clikit.Usagef("-palette must be pastel, mint, vintage, or cream, got %q", palette)
		}

		opts := miccOptions{
			Style:    styleNorm,
			Width:    width,
			Depth:    depth,
			Height:   height,
			Umbrella: umbrella,
			Open:     open,
			Flavors:  flavors,
			Palette:  paletteNorm,
			Seed:     seed,
		}

		rep, err := miccWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := miccResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshicecreamcart"},
			miccReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, palette=%s, w=%.2fm, d=%.2fm, h=%.2fm, umbrella=%t, open=%t, flavors=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Palette, rep.Width, rep.Depth, rep.Height, rep.Umbrella, rep.Open, rep.Flavors, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func miccValidStyle(s string) bool {
	switch s {
	case "pushcart", "gelato", "tricycle":
		return true
	default:
		return false
	}
}

func miccValidPalette(p string) bool {
	switch p {
	case "pastel", "mint", "vintage", "cream":
		return true
	default:
		return false
	}
}

func miccDefaultDims(style string) (w, d, h float64) {
	switch style {
	case "gelato":
		return 1.32, 0.74, 0.96
	case "tricycle":
		return 1.04, 0.72, 0.90
	default: // pushcart
		return 1.16, 0.68, 0.92
	}
}

func miccDefaultPaletteForStyle(style string) string {
	switch style {
	case "gelato":
		return "vintage"
	case "tricycle":
		return "mint"
	default:
		return "pastel"
	}
}

// ---------------------------------------------------------------------------
// Palette & PBR material definitions
// ---------------------------------------------------------------------------

type miccPaletteSpec struct {
	enamel      [3]float64
	enamelRough float32
	enamelMetal float32

	trim      [3]float64
	trimRough float32
	trimMetal float32

	metal      [3]float64
	metalRough float32
	metalMetal float32

	stripeA [3]float64
	stripeB [3]float64
}

func miccPaletteFor(palette, style string) miccPaletteSpec {
	switch palette {
	case "mint":
		return miccPaletteSpec{
			enamel:      miccRGB(0.62, 0.87, 0.78),
			enamelRough: 0.24,
			enamelMetal: 0.06,
			trim:        miccRGB(0.96, 0.94, 0.86),
			trimRough:   0.32,
			trimMetal:   0.04,
			metal:       miccRGB(0.86, 0.88, 0.90),
			metalRough:  0.16,
			metalMetal:  0.94,
			stripeA:     miccRGB(0.32, 0.72, 0.62),
			stripeB:     miccRGB(0.97, 0.95, 0.90),
		}
	case "vintage":
		metalColor := miccRGB(0.82, 0.66, 0.34) // warm polished brass
		if style == "tricycle" {
			metalColor = miccRGB(0.84, 0.85, 0.86)
		}
		return miccPaletteSpec{
			enamel:      miccRGB(0.46, 0.26, 0.16), // warm Italian walnut/mahogany
			enamelRough: 0.44,
			enamelMetal: 0.03,
			trim:        miccRGB(0.94, 0.88, 0.76), // antique cream panel inlay
			trimRough:   0.38,
			trimMetal:   0.04,
			metal:       metalColor,
			metalRough:  0.20,
			metalMetal:  0.92,
			stripeA:     miccRGB(0.76, 0.24, 0.22), // Italian terracotta/crimson canvas
			stripeB:     miccRGB(0.96, 0.92, 0.82), // warm linen
		}
	case "cream":
		return miccPaletteSpec{
			enamel:      miccRGB(0.96, 0.92, 0.82),
			enamelRough: 0.26,
			enamelMetal: 0.05,
			trim:        miccRGB(0.88, 0.56, 0.42), // coral accent trim
			trimRough:   0.30,
			trimMetal:   0.05,
			metal:       miccRGB(0.86, 0.88, 0.90),
			metalRough:  0.17,
			metalMetal:  0.93,
			stripeA:     miccRGB(0.86, 0.46, 0.36),
			stripeB:     miccRGB(0.98, 0.96, 0.91),
		}
	default: // pastel
		return miccPaletteSpec{
			enamel:      miccRGB(0.95, 0.70, 0.76), // retro pastel pink enamel
			enamelRough: 0.22,
			enamelMetal: 0.06,
			trim:        miccRGB(0.97, 0.94, 0.88), // boardwalk cream
			trimRough:   0.30,
			trimMetal:   0.04,
			metal:       miccRGB(0.87, 0.89, 0.91), // polished chrome
			metalRough:  0.16,
			metalMetal:  0.94,
			stripeA:     miccRGB(0.92, 0.52, 0.62), // pastel rose canvas stripe
			stripeB:     miccRGB(0.98, 0.97, 0.94), // crisp white canvas stripe
		}
	}
}

func miccRGB(r, g, b float64) [3]float64 {
	return [3]float64{miccSRGBToLinear(r), miccSRGBToLinear(g), miccSRGBToLinear(b)}
}

func miccSRGBToLinear(c float64) float64 {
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

// ---------------------------------------------------------------------------
// Material buckets
// ---------------------------------------------------------------------------

type miccParts struct {
	enamel     *miccSubmesh
	trim       *miccSubmesh
	chrome     *miccSubmesh
	rubber     *miccSubmesh
	stripeA    *miccSubmesh
	stripeB    *miccSubmesh
	glass      *miccSubmesh
	chalkboard *miccSubmesh
	waffle     *miccSubmesh
	strawberry *miccSubmesh
	pistachio  *miccSubmesh
	chocolate  *miccSubmesh
	vanilla    *miccSubmesh
}

func miccNewParts() *miccParts {
	return &miccParts{
		enamel:     &miccSubmesh{},
		trim:       &miccSubmesh{},
		chrome:     &miccSubmesh{},
		rubber:     &miccSubmesh{},
		stripeA:    &miccSubmesh{},
		stripeB:    &miccSubmesh{},
		glass:      &miccSubmesh{},
		chalkboard: &miccSubmesh{},
		waffle:     &miccSubmesh{},
		strawberry: &miccSubmesh{},
		pistachio:  &miccSubmesh{},
		chocolate:  &miccSubmesh{},
		vanilla:    &miccSubmesh{},
	}
}

func (p *miccParts) all() []*miccSubmesh {
	return []*miccSubmesh{
		p.enamel, p.trim, p.chrome, p.rubber,
		p.stripeA, p.stripeB, p.glass, p.chalkboard,
		p.waffle, p.strawberry, p.pistachio, p.chocolate, p.vanilla,
	}
}

func (p *miccParts) flavorSubmesh(idx int) *miccSubmesh {
	switch idx % 4 {
	case 0:
		return p.strawberry
	case 1:
		return p.pistachio
	case 2:
		return p.chocolate
	default:
		return p.vanilla
	}
}

// ---------------------------------------------------------------------------
// Scene assembly & GLB export
// ---------------------------------------------------------------------------

func miccBuildScene(opts miccOptions) (*scenemodel.Built, miccReport, error) {
	rng := miccNewRNG(opts.Seed)
	mp := miccNewParts()

	switch opts.Style {
	case "pushcart":
		miccBuildPushcart(opts, rng, mp)
	case "gelato":
		miccBuildGelato(opts, rng, mp)
	case "tricycle":
		miccBuildTricycle(opts, rng, mp)
	default:
		return nil, miccReport{}, fmt.Errorf("gen mesh icecreamcart: unsupported style %q", opts.Style)
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sub := range mp.all() {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-9 {
		shift := float32(minY)
		for _, sub := range mp.all() {
			for i := range sub.positions {
				sub.positions[i].Y -= shift
			}
		}
	}

	pal := miccPaletteFor(opts.Palette, opts.Style)

	type miccMatSpec struct {
		name        string
		sub         *miccSubmesh
		color       [3]float64
		alpha       float32
		rough       float32
		metal       float32
		alphaMode   render3d.AlphaMode
		doubleSided bool
	}

	specs := []miccMatSpec{
		{
			name:      "cart_enamel",
			sub:       mp.enamel,
			color:     pal.enamel,
			alpha:     1,
			rough:     pal.enamelRough,
			metal:     pal.enamelMetal,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "cart_trim",
			sub:       mp.trim,
			color:     pal.trim,
			alpha:     1,
			rough:     pal.trimRough,
			metal:     pal.trimMetal,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "chrome_steel",
			sub:       mp.chrome,
			color:     pal.metal,
			alpha:     1,
			rough:     pal.metalRough,
			metal:     pal.metalMetal,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "rubber_tire",
			sub:       mp.rubber,
			color:     miccRGB(0.11, 0.11, 0.12),
			alpha:     1,
			rough:     0.84,
			metal:     0.0,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:        "canvas_stripe_a",
			sub:         mp.stripeA,
			color:       pal.stripeA,
			alpha:       1,
			rough:       0.86,
			metal:       0.0,
			alphaMode:   render3d.AlphaOpaque,
			doubleSided: true,
		},
		{
			name:        "canvas_stripe_b",
			sub:         mp.stripeB,
			color:       pal.stripeB,
			alpha:       1,
			rough:       0.86,
			metal:       0.0,
			alphaMode:   render3d.AlphaOpaque,
			doubleSided: true,
		},
		{
			name:        "sneeze_glass",
			sub:         mp.glass,
			color:       miccRGB(0.84, 0.94, 0.96),
			alpha:       0.30,
			rough:       0.06,
			metal:       0.05,
			alphaMode:   render3d.AlphaBlend,
			doubleSided: true,
		},
		{
			name:      "chalkboard",
			sub:       mp.chalkboard,
			color:     miccRGB(0.12, 0.14, 0.13),
			alpha:     1,
			rough:     0.90,
			metal:     0.0,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "waffle_cone",
			sub:       mp.waffle,
			color:     miccRGB(0.82, 0.58, 0.30),
			alpha:     1,
			rough:     0.68,
			metal:     0.0,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "gelato_strawberry",
			sub:       mp.strawberry,
			color:     miccRGB(0.92, 0.44, 0.54),
			alpha:     1,
			rough:     0.42,
			metal:     0.0,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "gelato_pistachio",
			sub:       mp.pistachio,
			color:     miccRGB(0.62, 0.80, 0.52),
			alpha:     1,
			rough:     0.44,
			metal:     0.0,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "gelato_chocolate",
			sub:       mp.chocolate,
			color:     miccRGB(0.28, 0.16, 0.10),
			alpha:     1,
			rough:     0.40,
			metal:     0.0,
			alphaMode: render3d.AlphaOpaque,
		},
		{
			name:      "gelato_vanilla",
			sub:       mp.vanilla,
			color:     miccRGB(0.96, 0.92, 0.78),
			alpha:     1,
			rough:     0.44,
			metal:     0.0,
			alphaMode: render3d.AlphaOpaque,
		},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	matNames := make([]string, 0, len(specs))
	for _, sp := range specs {
		if len(sp.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		mat := scenemodel.Material{
			Name: sp.name,
			BaseColor: math3d.Vec4{
				X: float32(sp.color[0]),
				Y: float32(sp.color[1]),
				Z: float32(sp.color[2]),
				W: sp.alpha,
			},
			Roughness:   sp.rough,
			Metallic:    sp.metal,
			AlphaMode:   sp.alphaMode,
			DoubleSided: sp.doubleSided,
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sp.sub.positions,
				Normals:   sp.sub.normals,
				UVs:       sp.sub.uvs,
				Indices:   sp.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   mat,
		})
		matNames = append(matNames, sp.name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ice_cream_cart")
	if err := root.AddChild(node); err != nil {
		return nil, miccReport{}, fmt.Errorf("gen mesh icecreamcart: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ice_cream_cart": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "ice_cream_cart",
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

	rep := miccReport{
		Style:     opts.Style,
		Palette:   opts.Palette,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Umbrella:  opts.Umbrella,
		Open:      opts.Open,
		Flavors:   opts.Flavors,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: miccCleanVec3(bMin),
		BoundsMax: miccCleanVec3(bMax),
	}
	return built, rep, nil
}

func miccWriteGLB(outPath string, opts miccOptions) (miccReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return miccReport{}, errors.New("gen mesh icecreamcart: output path is required")
	}

	built, rep, err := miccBuildScene(opts)
	if err != nil {
		return miccReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return miccReport{}, fmt.Errorf("gen mesh icecreamcart: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return miccReport{}, fmt.Errorf("gen mesh icecreamcart: mkdir: %w", err)
	}
	if err := miccWriteFileAtomic(outPath, glbBytes); err != nil {
		return miccReport{}, fmt.Errorf("gen mesh icecreamcart: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Style 1: Boardwalk Umbrella Ice-Cream Pushcart
// ---------------------------------------------------------------------------

func miccBuildPushcart(opts miccOptions, rng *miccRNG, mp *miccParts) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	wheelR := math.Min(0.32, h*0.36)
	tireR := wheelR * 0.095
	boxBottom := wheelR * 0.96
	boxTop := h - 0.035
	boxH := boxTop - boxBottom
	if boxH < 0.28 {
		boxBottom = math.Max(0.22, boxTop-0.28)
		boxH = boxTop - boxBottom
	}
	boxMidY := boxBottom + boxH*0.5

	// Insulated freezer chest body with retro rounded corner pilasters and cream wainscot trim.
	mp.enamel.addBox(0, boxMidY, 0, w, boxH, d)

	// Corner chrome bumper strips and bottom/top decorative cream molding bands.
	mp.trim.addBox(0, boxBottom+0.025, 0, w+0.022, 0.05, d+0.022)
	mp.trim.addBox(0, boxTop-0.025, 0, w+0.024, 0.045, d+0.024)
	// Decorative horizontal waist stripe around body.
	mp.trim.addBox(0, boxBottom+boxH*0.52, 0, w+0.012, boxH*0.14, d+0.012)

	// Rounded corner chrome bumper guards.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (w*0.5 + 0.004)
			cz := sz * (d*0.5 + 0.004)
			mp.chrome.addCylinder(miccVec3{cx, boxBottom, cz}, miccVec3{cx, boxTop, cz}, 0.014, 0.014, 10, true, true)
		}
	}

	// Stainless steel countertop collar.
	mp.chrome.addBox(0, h-0.018, 0, w+0.045, 0.036, d+0.045)

	// Under-chassis steel frame rails.
	frameY := boxBottom - 0.022
	for _, sz := range []float64{-1, 1} {
		mp.chrome.addBox(0, frameY, sz*(d*0.40), w*0.92, 0.032, 0.032)
	}
	for _, sx := range []float64{-0.38, 0.24} {
		mp.chrome.addBox(sx*w, frameY, 0, 0.032, 0.032, d*0.84)
	}

	// Two large spoked bicycle wheels flanking the +X axle.
	axleX := w * 0.22
	wheelZ := d*0.5 + tireR + 0.045
	mp.chrome.addCylinder(miccVec3{axleX, wheelR, -wheelZ - 0.025}, miccVec3{axleX, wheelR, wheelZ + 0.025}, 0.016, 0.016, 12, true, true)
	for _, sz := range []float64{-1, 1} {
		wz := sz * wheelZ
		// Axle mounting strut down from chassis.
		mp.chrome.addCylinder(miccVec3{axleX, frameY, sz * (d * 0.40)}, miccVec3{axleX, wheelR, wz * 0.88}, 0.014, 0.014, 10, true, true)
		miccAddSpokedWheel(mp, miccVec3{axleX, wheelR, wz}, wheelR, tireR, 14, true)
		// Curved pastel fender over top half of wheel.
		miccAddWheelFender(mp.enamel, mp.chrome, miccVec3{axleX, wheelR, wz}, wheelR+tireR+0.022, tireR*2.2, true)
	}

	// Rear swivel caster wheel and dual chrome support legs at -X end.
	casterX := -w * 0.36
	casterR := 0.075
	casterY := casterR
	// Support leg yoke descending to swivel caster.
	mp.chrome.addCylinder(miccVec3{casterX, frameY, -d * 0.26}, miccVec3{casterX, casterY + 0.09, 0}, 0.015, 0.014, 10, true, true)
	mp.chrome.addCylinder(miccVec3{casterX, frameY, d * 0.26}, miccVec3{casterX, casterY + 0.09, 0}, 0.015, 0.014, 10, true, true)
	mp.chrome.addCylinder(miccVec3{casterX, casterY + 0.11, 0}, miccVec3{casterX, casterY + 0.06, 0}, 0.024, 0.024, 12, true, true)
	// Caster fork & rubber wheel.
	for _, sz := range []float64{-1, 1} {
		mp.chrome.addBox(casterX-0.018, casterY+0.035, sz*0.024, 0.016, 0.075, 0.008)
	}
	mp.rubber.addTorus(miccVec3{casterX - 0.024, casterY, 0}, miccVec3{0, 0, 1}, casterR*0.72, casterR*0.28, 18, 10)
	mp.chrome.addCylinder(miccVec3{casterX - 0.024, casterY, -0.026}, miccVec3{casterX - 0.024, casterY, 0.026}, casterR*0.44, casterR*0.44, 14, true, true)

	// Chrome push handle extending from -X side with dark rubber grip.
	handleX0 := -w * 0.5
	handleX1 := handleX0 - 0.24
	handleY0 := boxTop - 0.04
	handleY1 := h + 0.08
	handleSpan := d * 0.36
	for _, sz := range []float64{-1, 1} {
		mp.chrome.addCylinder(miccVec3{handleX0, handleY0, sz * handleSpan}, miccVec3{handleX1, handleY1, sz * handleSpan}, 0.014, 0.014, 10, true, true)
		mp.chrome.addSphere(handleX1, handleY1, sz*handleSpan, 0.016, 0.016, 0.016, 8, 10)
	}
	mp.chrome.addCylinder(miccVec3{handleX1, handleY1, -handleSpan}, miccVec3{handleX1, handleY1, handleSpan}, 0.014, 0.014, 12, true, true)
	mp.rubber.addCylinder(miccVec3{handleX1, handleY1, -handleSpan * 0.72}, miccVec3{handleX1, handleY1, handleSpan * 0.72}, 0.020, 0.020, 12, true, true)

	// Dual hinged stainless freezer lids + recessed gelato tubs (visible when open or through glass top rim).
	wellW := w * 0.66
	wellD := d * 0.72
	wellCX := -w * 0.08
	miccAddFreezerLidsAndTubs(mp, wellCX, h, 0, wellW, wellD, opts.Flavors, opts.Open, rng)

	// Waffle-cone dispenser rack on +X countertop corner.
	rackX := w*0.5 - 0.14
	rackZ := -d*0.5 + 0.14
	miccAddConeDispenser(mp, rackX, h, rackZ, rng)

	// Side chalkboard menu panel mounted on customer-facing (+Z) front apron.
	chalkW := math.Min(w*0.44, 0.52)
	chalkH := boxH * 0.62
	miccAddChalkboardMenu(mp, -w*0.14, boxMidY, d*0.5+0.018, chalkW, chalkH, 0)

	// Sculpted giant decorative ice-cream cone sign on +X customer corner.
	signX := w*0.5 + 0.06
	signY := boxTop + 0.02
	signZ := d*0.5 - 0.08
	miccAddGiantConeSign(mp, signX, signY, signZ, 0.13)

	// Angled striped octagonal boardwalk sun umbrella.
	if opts.Umbrella {
		poleX := -w*0.5 + 0.08
		poleZ := -d*0.5 + 0.08
		miccAddStripedUmbrella(mp, poleX, boxBottom+0.06, poleZ, h+1.26, math.Max(w*0.72, 0.88), 0.12, -0.06)
	}
}

// ---------------------------------------------------------------------------
// Style 2: Italian Piazza Wooden & Brass Gelato Cart
// ---------------------------------------------------------------------------

func miccBuildGelato(opts miccOptions, rng *miccRNG, mp *miccParts) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	wheelR := math.Min(0.35, h*0.37)
	tireR := wheelR * 0.085
	boxBottom := wheelR * 0.92
	boxTop := h - 0.04
	boxH := boxTop - boxBottom
	if boxH < 0.30 {
		boxBottom = math.Max(0.24, boxTop-0.30)
		boxH = boxTop - boxBottom
	}
	boxMidY := boxBottom + boxH*0.5

	// Carved wooden cabinet body with recessed cream/inlay panels and brass molding.
	mp.enamel.addBox(0, boxMidY, 0, w, boxH, d)

	// Recessed cream panels on front/back and end faces.
	panelW := (w - 0.16) * 0.45
	panelH := boxH * 0.66
	for _, sx := range []float64{-1, 1} {
		px := sx * (w * 0.24)
		for _, sz := range []float64{-1, 1} {
			mp.trim.addBox(px, boxMidY, sz*(d*0.5+0.008), panelW, panelH, 0.016)
			// Brass framing bead around each inlay panel.
			mp.chrome.addBox(px, boxMidY+panelH*0.5+0.009, sz*(d*0.5+0.014), panelW+0.022, 0.014, 0.012)
			mp.chrome.addBox(px, boxMidY-panelH*0.5-0.009, sz*(d*0.5+0.014), panelW+0.022, 0.014, 0.012)
		}
	}
	// End panels.
	for _, sx := range []float64{-1, 1} {
		mp.trim.addBox(sx*(w*0.5+0.008), boxMidY, 0, 0.016, panelH, d*0.68)
	}

	// Ornate corner pilasters and crown/base moldings.
	mp.trim.addBox(0, boxBottom+0.028, 0, w+0.04, 0.055, d+0.04)
	mp.trim.addBox(0, boxTop-0.025, 0, w+0.045, 0.05, d+0.045)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (w*0.5 + 0.012)
			cz := sz * (d*0.5 + 0.012)
			mp.chrome.addCylinder(miccVec3{cx, boxBottom, cz}, miccVec3{cx, boxTop, cz}, 0.018, 0.018, 12, true, true)
			mp.chrome.addSphere(cx, boxTop+0.01, cz, 0.024, 0.024, 0.024, 8, 10)
		}
	}

	// Marble-cream countertop slab with brass edge rail.
	mp.trim.addBox(0, h-0.02, 0, w+0.06, 0.04, d+0.06)
	mp.chrome.addBox(0, h-0.02, 0, w+0.072, 0.016, d+0.072)

	// Lower wooden utility shelf between wheels and legs.
	mp.enamel.addBox(-w*0.08, boxBottom-0.12, 0, w*0.72, 0.028, d*0.74)

	// Vintage carriage-style spoked wheels on +X axle with brass hubcaps and fenders.
	axleX := w * 0.24
	wheelZ := d*0.5 + tireR + 0.05
	mp.chrome.addCylinder(miccVec3{axleX, wheelR, -wheelZ - 0.03}, miccVec3{axleX, wheelR, wheelZ + 0.03}, 0.018, 0.018, 12, true, true)
	for _, sz := range []float64{-1, 1} {
		wz := sz * wheelZ
		mp.chrome.addCylinder(miccVec3{axleX, boxBottom, sz * (d * 0.42)}, miccVec3{axleX, wheelR, wz * 0.9}, 0.016, 0.016, 10, true, true)
		miccAddSpokedWheel(mp, miccVec3{axleX, wheelR, wz}, wheelR, tireR, 16, true)
		miccAddWheelFender(mp.chrome, mp.trim, miccVec3{axleX, wheelR, wz}, wheelR+tireR+0.024, tireR*2.1, true)
	}

	// Two turned wooden legs with brass feet at -X end.
	legX := -w * 0.38
	for _, sz := range []float64{-1, 1} {
		lz := sz * (d * 0.36)
		mp.enamel.addCylinder(miccVec3{legX, 0.05, lz}, miccVec3{legX, boxBottom, lz}, 0.022, 0.028, 12, true, true)
		mp.chrome.addCylinder(miccVec3{legX, 0.0, lz}, miccVec3{legX, 0.06, lz}, 0.028, 0.024, 12, true, true)
		mp.rubber.addCylinder(miccVec3{legX, 0.0, lz}, miccVec3{legX, 0.014, lz}, 0.030, 0.030, 12, true, true)
	}
	// Cross stretcher between legs.
	mp.enamel.addCylinder(miccVec3{legX, 0.18, -d * 0.36}, miccVec3{legX, 0.18, d * 0.36}, 0.016, 0.016, 10, true, true)

	// Curved brass push bar at -X.
	barX0 := -w * 0.5
	barX1 := barX0 - 0.22
	barSpan := d * 0.38
	for _, sz := range []float64{-1, 1} {
		mp.chrome.addCylinder(miccVec3{barX0, h - 0.06, sz * barSpan}, miccVec3{barX1, h + 0.06, sz * barSpan}, 0.014, 0.014, 10, true, true)
		mp.chrome.addSphere(barX1, h+0.06, sz*barSpan, 0.018, 0.018, 0.018, 8, 10)
	}
	mp.chrome.addCylinder(miccVec3{barX1, h + 0.06, -barSpan}, miccVec3{barX1, h + 0.06, barSpan}, 0.015, 0.015, 12, true, true)

	// Open-top gelato display showcase with stainless pans, colorful swirled gelato tubs, and curved glass sneeze-guard.
	dispW := w * 0.72
	dispD := d * 0.68
	dispCX := -w * 0.06
	miccAddGelatoShowcase(mp, dispCX, h, 0, dispW, dispD, opts.Flavors, opts.Open, rng)

	// Cone holder on +X serving ledge.
	miccAddConeDispenser(mp, w*0.5-0.13, h, -d*0.18, rng)

	// Miniature ornate gelato menu plaque on +X end.
	miccAddChalkboardMenu(mp, w*0.5+0.022, boxMidY+0.02, 0, d*0.52, boxH*0.54, math.Pi*0.5)

	// Four slender brass canopy posts + scalloped Italian striped canvas canopy.
	if opts.Umbrella {
		canopyBaseY := h + 0.96
		canopyW := w + 0.28
		canopyD := d + 0.26
		postX := w*0.5 - 0.04
		postZ := d*0.5 - 0.04
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				px := sx * postX
				pz := sz * postZ
				mp.chrome.addCylinder(miccVec3{px, h, pz}, miccVec3{px, canopyBaseY, pz}, 0.014, 0.014, 10, true, true)
				// Decorative brass collar ring near top & base.
				mp.chrome.addCylinder(miccVec3{px, h, pz}, miccVec3{px, h + 0.04, pz}, 0.022, 0.018, 10, true, true)
				mp.chrome.addCylinder(miccVec3{px, canopyBaseY - 0.04, pz}, miccVec3{px, canopyBaseY, pz}, 0.020, 0.020, 10, true, true)
			}
		}
		miccAddScallopedCanopy(mp, 0, canopyBaseY, 0, canopyW, canopyD, 0.26, 0.13)
	}
}

// ---------------------------------------------------------------------------
// Style 3: Vintage Three-Wheeled Cargo Ice-Cream Tricycle
// ---------------------------------------------------------------------------

func miccBuildTricycle(opts miccOptions, rng *miccRNG, mp *miccParts) {
	w := opts.Width
	d := opts.Depth
	h := opts.Height

	frontWheelR := math.Min(0.28, h*0.33)
	rearWheelR := frontWheelR * 1.08
	tireR := frontWheelR * 0.105

	// Cargo freezer box sits forward (+X side), centered around boxCX.
	boxCX := w * 0.26
	boxBottom := frontWheelR * 1.02
	boxTop := h - 0.032
	boxH := boxTop - boxBottom
	if boxH < 0.26 {
		boxBottom = math.Max(0.22, boxTop-0.26)
		boxH = boxTop - boxBottom
	}
	boxMidY := boxBottom + boxH*0.5

	// Front insulated freezer box with vintage mint/cream styling.
	mp.enamel.addBox(boxCX, boxMidY, 0, w, boxH, d)
	mp.trim.addBox(boxCX, boxBottom+0.025, 0, w+0.02, 0.05, d+0.02)
	mp.trim.addBox(boxCX, boxTop-0.022, 0, w+0.022, 0.042, d+0.022)
	mp.trim.addBox(boxCX, boxBottom+boxH*0.5, 0, w+0.014, boxH*0.16, d+0.014)
	// Stainless top rim.
	mp.chrome.addBox(boxCX, h-0.016, 0, w+0.04, 0.032, d+0.04)

	// Front chrome bumper bar.
	bumpX := boxCX + w*0.5 + 0.05
	mp.chrome.addCylinder(miccVec3{bumpX, boxBottom + 0.04, -d * 0.44}, miccVec3{bumpX, boxBottom + 0.04, d * 0.44}, 0.013, 0.013, 10, true, true)
	for _, sz := range []float64{-1, 1} {
		mp.chrome.addCylinder(miccVec3{boxCX + w*0.46, boxBottom + 0.04, sz * d * 0.36}, miccVec3{bumpX, boxBottom + 0.04, sz * d * 0.36}, 0.012, 0.012, 8, true, true)
	}

	// Front twin spoked cargo wheels flanking the freezer box.
	frontAxleX := boxCX + w*0.04
	frontWheelZ := d*0.5 + tireR + 0.055
	mp.chrome.addCylinder(miccVec3{frontAxleX, frontWheelR, -frontWheelZ - 0.025}, miccVec3{frontAxleX, frontWheelR, frontWheelZ + 0.025}, 0.016, 0.016, 12, true, true)
	for _, sz := range []float64{-1, 1} {
		wz := sz * frontWheelZ
		mp.chrome.addCylinder(miccVec3{frontAxleX, boxBottom, sz * (d * 0.42)}, miccVec3{frontAxleX, frontWheelR, wz * 0.90}, 0.015, 0.015, 10, true, true)
		miccAddSpokedWheel(mp, miccVec3{frontAxleX, frontWheelR, wz}, frontWheelR, tireR, 14, true)
		miccAddWheelFender(mp.enamel, mp.chrome, miccVec3{frontAxleX, frontWheelR, wz}, frontWheelR+tireR+0.02, tireR*2.2, true)
	}

	// Freezer lids, tubs, cone dispenser, chalkboard, and front decorative cone emblem.
	miccAddFreezerLidsAndTubs(mp, boxCX, h, 0, w*0.72, d*0.74, opts.Flavors, opts.Open, rng)
	miccAddConeDispenser(mp, boxCX+w*0.5-0.12, h, d*0.5-0.13, rng)
	miccAddChalkboardMenu(mp, boxCX, boxMidY, d*0.5+0.018, w*0.46, boxH*0.58, 0)
	miccAddGiantConeSign(mp, boxCX+w*0.5+0.055, boxMidY+0.06, 0, 0.11)

	// Rear bicycle section (-X side): frame, rear drive wheel, pedals, chain, saddle, handlebars.
	boxRearX := boxCX - w*0.5
	headX := boxRearX - 0.08
	headBotY := boxBottom + 0.06
	headTopY := boxTop - 0.06
	bbX := headX - 0.36 // bottom bracket
	bbY := rearWheelR * 0.95
	rearAxleX := bbX - 0.46
	seatTopX := bbX - 0.14
	seatTopY := h - 0.06

	// Heavy under-box frame connector rails to head tube.
	for _, sz := range []float64{-1, 1} {
		mp.chrome.addCylinder(miccVec3{frontAxleX, boxBottom - 0.02, sz * d * 0.32}, miccVec3{headX, headBotY, sz * 0.04}, 0.018, 0.016, 10, true, true)
	}
	// Head tube & steering stem.
	mp.enamel.addCylinder(miccVec3{headX, headBotY, 0}, miccVec3{headX, headTopY, 0}, 0.022, 0.022, 12, true, true)
	stemTop := miccVec3{headX - 0.06, h + 0.14, 0}
	mp.chrome.addCylinder(miccVec3{headX, headTopY, 0}, stemTop, 0.015, 0.015, 10, true, true)

	// Cruiser handlebars with swept grips and a small chrome bicycle bell.
	hbHalf := 0.27
	hbMid := miccVec3{stemTop.x - 0.04, stemTop.y + 0.04, 0}
	mp.chrome.addCylinder(stemTop, hbMid, 0.014, 0.014, 10, true, true)
	for _, sz := range []float64{-1, 1} {
		elbow := miccVec3{hbMid.x - 0.04, hbMid.y + 0.02, sz * hbHalf * 0.72}
		gripEnd := miccVec3{hbMid.x - 0.16, hbMid.y, sz * hbHalf}
		mp.chrome.addCylinder(hbMid, elbow, 0.013, 0.013, 10, true, true)
		mp.chrome.addCylinder(elbow, gripEnd, 0.013, 0.013, 10, true, true)
		// Dark rubber grip.
		gripStart := miccVec3{
			elbow.x + (gripEnd.x-elbow.x)*0.22,
			elbow.y + (gripEnd.y-elbow.y)*0.22,
			elbow.z + (gripEnd.z-elbow.z)*0.22,
		}
		mp.rubber.addCylinder(gripStart, gripEnd, 0.018, 0.018, 10, true, true)
	}
	// Chrome bell on right handlebar.
	mp.chrome.addSphere(hbMid.x-0.02, hbMid.y+0.045, 0.11, 0.028, 0.022, 0.028, 10, 12)

	// Main bicycle diamond/step-through frame tubes.
	mp.enamel.addCylinder(miccVec3{headX, headTopY - 0.06, 0}, miccVec3{seatTopX, seatTopY - 0.08, 0}, 0.017, 0.017, 10, true, true)
	mp.enamel.addCylinder(miccVec3{headX, headBotY + 0.02, 0}, miccVec3{bbX, bbY, 0}, 0.019, 0.019, 10, true, true)
	mp.enamel.addCylinder(miccVec3{bbX, bbY, 0}, miccVec3{seatTopX, seatTopY, 0}, 0.018, 0.018, 10, true, true)

	// Seatstays & chainstays to rear axle.
	for _, sz := range []float64{-1, 1} {
		mp.enamel.addCylinder(miccVec3{seatTopX, seatTopY - 0.06, sz * 0.018}, miccVec3{rearAxleX, rearWheelR, sz * 0.055}, 0.011, 0.010, 8, true, true)
		mp.enamel.addCylinder(miccVec3{bbX, bbY, sz * 0.028}, miccVec3{rearAxleX, rearWheelR, sz * 0.055}, 0.012, 0.010, 8, true, true)
	}

	// Rear spoked drive wheel + painted fender.
	miccAddSpokedWheel(mp, miccVec3{rearAxleX, rearWheelR, 0}, rearWheelR, tireR, 16, true)
	miccAddWheelFender(mp.enamel, mp.chrome, miccVec3{rearAxleX, rearWheelR, 0}, rearWheelR+tireR+0.02, tireR*2.2, true)

	// Chainring, rear sprocket, chain runs, cranks, and pedals.
	mp.chrome.addCylinder(miccVec3{bbX, bbY, -0.042}, miccVec3{bbX, bbY, 0.042}, 0.024, 0.024, 12, true, true)
	mp.chrome.addCylinder(miccVec3{bbX, bbY, 0.042}, miccVec3{bbX, bbY, 0.052}, 0.082, 0.082, 18, true, true)
	mp.chrome.addCylinder(miccVec3{rearAxleX, rearWheelR, 0.036}, miccVec3{rearAxleX, rearWheelR, 0.048}, 0.038, 0.038, 14, true, true)
	// Upper & lower drive chain runs.
	mp.rubber.addCylinder(miccVec3{bbX, bbY + 0.072, 0.046}, miccVec3{rearAxleX, rearWheelR + 0.034, 0.042}, 0.007, 0.007, 6, true, true)
	mp.rubber.addCylinder(miccVec3{bbX, bbY - 0.072, 0.046}, miccVec3{rearAxleX, rearWheelR - 0.034, 0.042}, 0.007, 0.007, 6, true, true)
	// Crank arms & rubber pedal blocks.
	mp.chrome.addCylinder(miccVec3{bbX, bbY, 0.056}, miccVec3{bbX + 0.11, bbY - 0.09, 0.068}, 0.009, 0.009, 8, true, true)
	mp.rubber.addBox(bbX+0.11, bbY-0.09, 0.11, 0.085, 0.022, 0.07)
	mp.chrome.addCylinder(miccVec3{bbX, bbY, -0.048}, miccVec3{bbX - 0.11, bbY + 0.09, -0.064}, 0.009, 0.009, 8, true, true)
	mp.rubber.addBox(bbX-0.11, bbY+0.09, -0.105, 0.085, 0.022, 0.07)

	// Chrome seatpost and vintage sprung cruiser saddle.
	saddleY := seatTopY + 0.13
	mp.chrome.addCylinder(miccVec3{seatTopX, seatTopY, 0}, miccVec3{seatTopX - 0.02, saddleY - 0.02, 0}, 0.013, 0.013, 10, true, true)
	// Saddle body (broad rear cushion + tapered nose).
	mp.rubber.addSphere(seatTopX-0.06, saddleY, 0, 0.11, 0.034, 0.095, 10, 14)
	mp.rubber.addSphere(seatTopX+0.04, saddleY-0.005, 0, 0.085, 0.024, 0.042, 8, 12)
	// Twin chrome rear saddle springs.
	for _, sz := range []float64{-1, 1} {
		mp.chrome.addCylinder(miccVec3{seatTopX - 0.09, saddleY - 0.06, sz * 0.045}, miccVec3{seatTopX - 0.09, saddleY - 0.015, sz * 0.045}, 0.014, 0.014, 8, true, true)
	}

	// Striped sun umbrella mounted behind the cargo box.
	if opts.Umbrella {
		miccAddStripedUmbrella(mp, boxRearX+0.08, boxBottom+0.06, -d*0.5+0.07, h+1.24, math.Max(w*0.74, 0.86), 0.10, -0.04)
	}
}

// ---------------------------------------------------------------------------
// Shared component builders
// ---------------------------------------------------------------------------

// miccAddSpokedWheel builds a spoked bicycle/cart wheel with hub, spokes, rim, and rubber tire.
// Wheel lies in the XY plane (axle along Z) when axisZ is true.
func miccAddSpokedWheel(mp *miccParts, center miccVec3, radius, tireR float64, spokes int, axisZ bool) {
	axis := miccVec3{0, 0, 1}
	if !axisZ {
		axis = miccVec3{1, 0, 0}
	}
	rimR := radius - tireR*1.15
	// Rubber tire torus.
	mp.rubber.addTorus(center, axis, radius-tireR, tireR, 28, 12)
	// Chrome inner rim torus.
	mp.chrome.addTorus(center, axis, rimR, tireR*0.42, 24, 8)
	// Hub cylinder + decorative domed hubcap.
	hubHalf := 0.032
	if axisZ {
		mp.chrome.addCylinder(miccVec3{center.x, center.y, center.z - hubHalf}, miccVec3{center.x, center.y, center.z + hubHalf}, 0.032, 0.032, 12, true, true)
		mp.chrome.addSphere(center.x, center.y, center.z+hubHalf, 0.026, 0.026, 0.018, 8, 10)
		mp.chrome.addSphere(center.x, center.y, center.z-hubHalf, 0.026, 0.026, 0.018, 8, 10)
	} else {
		mp.chrome.addCylinder(miccVec3{center.x - hubHalf, center.y, center.z}, miccVec3{center.x + hubHalf, center.y, center.z}, 0.032, 0.032, 12, true, true)
	}

	// Wire spokes alternating front/back flange for authentic crossed-spoke depth.
	for i := 0; i < spokes; i++ {
		ang := 2.0 * math.Pi * float64(i) / float64(spokes)
		ca, sa := math.Cos(ang), math.Sin(ang)
		flange := 0.018
		if i%2 == 1 {
			flange = -flange
		}
		var p0, p1 miccVec3
		if axisZ {
			p0 = miccVec3{center.x + ca*0.025, center.y + sa*0.025, center.z + flange}
			p1 = miccVec3{center.x + ca*rimR, center.y + sa*rimR, center.z}
		} else {
			p0 = miccVec3{center.x + flange, center.y + sa*0.025, center.z + ca*0.025}
			p1 = miccVec3{center.x, center.y + sa*rimR, center.z + ca*rimR}
		}
		mp.chrome.addCylinder(p0, p1, 0.0045, 0.0045, 6, false, false)
	}
}

// miccAddWheelFender adds a curved mudguard arc over the upper portion of a wheel.
func miccAddWheelFender(body, stay *miccSubmesh, center miccVec3, radius, width float64, axisZ bool) {
	segs := 14
	startAng := math.Pi * 0.16
	endAng := math.Pi * 0.84
	thick := 0.012
	halfW := width * 0.5

	for i := 0; i < segs; i++ {
		a0 := startAng + (endAng-startAng)*float64(i)/float64(segs)
		a1 := startAng + (endAng-startAng)*float64(i+1)/float64(segs)
		am := 0.5 * (a0 + a1)
		segLen := radius * (a1 - a0) * 1.06
		if axisZ {
			cx := center.x + math.Cos(am)*radius
			cy := center.y + math.Sin(am)*radius
			rotZ := am - math.Pi*0.5
			body.addRotatedBox(miccVec3{cx, cy, center.z}, segLen, thick, width, 0, 0, rotZ)
		} else {
			cz := center.z + math.Cos(am)*radius
			cy := center.y + math.Sin(am)*radius
			rotX := -(am - math.Pi*0.5)
			body.addRotatedBox(miccVec3{center.x, cy, cz}, width, thick, segLen, rotX, 0, 0)
		}
	}

	// Fender stays connecting wheel hub to fender ends.
	for _, ang := range []float64{startAng + 0.08, endAng - 0.08} {
		if axisZ {
			p1 := miccVec3{center.x + math.Cos(ang)*radius, center.y + math.Sin(ang)*radius, center.z + halfW*0.6}
			stay.addCylinder(miccVec3{center.x, center.y, center.z + 0.025}, p1, 0.005, 0.005, 6, false, false)
		}
	}
}

// miccAddFreezerLidsAndTubs builds two hinged stainless freezer lids and recessed gelato tubs.
func miccAddFreezerLidsAndTubs(mp *miccParts, cx, topY, cz, wellW, wellD float64, flavors int, open bool, rng *miccRNG) {
	// Stainless recessed well trim collar.
	mp.chrome.addBox(cx, topY+0.008, cz, wellW+0.04, 0.016, wellD+0.04)

	// Flavor tubs arranged inside the well.
	cols := flavors
	if cols > 3 {
		cols = (flavors + 1) / 2
	}
	rows := 1
	if flavors > 3 {
		rows = 2
	}
	tubW := (wellW - 0.06) / float64(cols)
	tubD := (wellD - 0.06) / float64(rows)
	tubIdx := 0
	for r := 0; r < rows; r++ {
		for c := 0; c < cols && tubIdx < flavors; c++ {
			tx := cx - wellW*0.5 + 0.03 + (float64(c)+0.5)*tubW
			tz := cz - wellD*0.5 + 0.03 + (float64(r)+0.5)*tubD
			// Stainless tub rim.
			mp.chrome.addBox(tx, topY+0.012, tz, tubW*0.90, 0.024, tubD*0.88)
			// Sculpted gelato mound inside each tub.
			sub := mp.flavorSubmesh(tubIdx)
			phase := rng.float64() * math.Pi * 2.0
			sub.addSwirlMound(tx, topY+0.022, tz, tubW*0.40, 0.042+rng.float64()*0.014, tubD*0.38, 10, 14, phase)
			// Small chrome scooping spoon handle resting on the first tub when open.
			if open && tubIdx == 0 {
				mp.chrome.addCylinder(miccVec3{tx, topY + 0.055, tz}, miccVec3{tx + 0.06, topY + 0.14, tz - 0.04}, 0.006, 0.005, 8, true, true)
				mp.chrome.addSphere(tx, topY+0.052, tz, 0.018, 0.012, 0.018, 8, 10)
			}
			tubIdx++
		}
	}

	// Left and right hinged freezer lids.
	lidW := wellW*0.5 - 0.012
	lidD := wellD - 0.016
	lidThick := 0.026
	for i := 0; i < 2; i++ {
		lx := cx + (float64(i)-0.5)*(lidW+0.018)
		if open && i == 0 {
			// Propped open at ~68 degrees hinged along the -Z (vendor) edge.
			hingeZ := cz - lidD*0.5
			angle := -1.18 // tilts lid up around X axis
			midOffset := lidD * 0.5
			ly := topY + 0.024 + math.Sin(-angle)*midOffset
			lz := hingeZ + math.Cos(-angle)*midOffset
			mp.chrome.addRotatedBox(miccVec3{lx, ly, lz}, lidW, lidThick, lidD, angle, 0, 0)
			// Lid handle on front edge of open lid.
			hy := topY + 0.024 + math.Sin(-angle)*(lidD*0.86) + math.Cos(-angle)*0.028
			hz := hingeZ + math.Cos(-angle)*(lidD*0.86) + math.Sin(-angle)*0.028
			mp.chrome.addCylinder(miccVec3{lx - 0.06, hy, hz}, miccVec3{lx + 0.06, hy, hz}, 0.008, 0.008, 8, true, true)
			// Chrome prop stay rod holding lid open.
			mp.chrome.addCylinder(miccVec3{lx + lidW*0.44, topY + 0.016, cz + lidD*0.25}, miccVec3{lx + lidW*0.44, ly, lz}, 0.006, 0.006, 8, true, true)
		} else {
			// Closed flat stainless lid with raised lip and loop handle.
			mp.chrome.addBox(lx, topY+0.026, cz, lidW, lidThick, lidD)
			// Chrome grab handle.
			hx0, hx1 := lx-0.055, lx+0.055
			hz := cz + lidD*0.32
			mp.chrome.addCylinder(miccVec3{hx0, topY + 0.038, hz}, miccVec3{hx0, topY + 0.068, hz}, 0.007, 0.007, 8, true, true)
			mp.chrome.addCylinder(miccVec3{hx1, topY + 0.038, hz}, miccVec3{hx1, topY + 0.068, hz}, 0.007, 0.007, 8, true, true)
			mp.chrome.addCylinder(miccVec3{hx0, topY + 0.068, hz}, miccVec3{hx1, topY + 0.068, hz}, 0.008, 0.008, 8, true, true)
		}
	}
}

// miccAddGelatoShowcase builds the Italian curved glass sneeze-guard display with colorful gelato pans.
func miccAddGelatoShowcase(mp *miccParts, cx, topY, cz, dispW, dispD float64, flavors int, open bool, rng *miccRNG) {
	// Recessed stainless pan well collar.
	mp.chrome.addBox(cx, topY+0.012, cz, dispW+0.04, 0.024, dispD+0.04)

	// Arrange rectangular gelato pans in 1 or 2 rows.
	cols := flavors
	rows := 1
	if flavors >= 5 {
		cols = (flavors + 1) / 2
		rows = 2
	}
	panW := (dispW - 0.05) / float64(cols)
	panD := (dispD - 0.05) / float64(rows)
	idx := 0
	for r := 0; r < rows; r++ {
		for c := 0; c < cols && idx < flavors; c++ {
			px := cx - dispW*0.5 + 0.025 + (float64(c)+0.5)*panW
			pz := cz - dispD*0.5 + 0.025 + (float64(r)+0.5)*panD
			mp.chrome.addBox(px, topY+0.022, pz, panW*0.92, 0.036, panD*0.88)
			sub := mp.flavorSubmesh(idx)
			phase := rng.float64() * math.Pi * 2.0
			// Tall artisan Italian gelato wave mounds!
			sub.addSwirlMound(px, topY+0.04, pz, panW*0.42, 0.062+rng.float64()*0.018, panD*0.38, 12, 16, phase)
			// Gelato spatula handle sticking out of alternating pans.
			if idx%2 == 0 {
				mp.chrome.addCylinder(miccVec3{px, topY + 0.075, pz - panD*0.18}, miccVec3{px, topY + 0.16, pz - panD*0.36}, 0.006, 0.005, 8, true, true)
			}
			idx++
		}
	}

	// Curved sneeze-guard glass dome over the customer (+Z) side and top.
	guardH := 0.28
	guardR := dispD * 0.52
	arcSegs := 10
	// Front curved glass sheet from customer front (+Z) curving up to top serving lip.
	startAng := 0.05
	endAng := math.Pi * 0.56
	if open {
		// Tilt glass slightly higher for serving access.
		endAng = math.Pi * 0.44
	}
	halfW := dispW * 0.5
	for i := 0; i < arcSegs; i++ {
		a0 := startAng + (endAng-startAng)*float64(i)/float64(arcSegs)
		a1 := startAng + (endAng-startAng)*float64(i+1)/float64(arcSegs)
		y0 := topY + 0.02 + math.Sin(a0)*guardH
		z0 := cz + math.Cos(a0)*guardR
		y1 := topY + 0.02 + math.Sin(a1)*guardH
		z1 := cz + math.Cos(a1)*guardR
		p00 := miccVec3{cx - halfW, y0, z0}
		p10 := miccVec3{cx + halfW, y0, z0}
		p11 := miccVec3{cx + halfW, y1, z1}
		p01 := miccVec3{cx - halfW, y1, z1}
		u0, u1 := float64(i)/float64(arcSegs), float64(i+1)/float64(arcSegs)
		mp.glass.addQuad(p00, p10, p11, p01, [2]float64{0, u0}, [2]float64{1, u0}, [2]float64{1, u1}, [2]float64{0, u1})
	}
	// Side glass cheek plates on -X and +X ends of the sneeze guard.
	for _, sx := range []float64{-1, 1} {
		gx := cx + sx*halfW
		origin := miccVec3{gx, topY + 0.02, cz}
		for i := 0; i < arcSegs; i++ {
			a0 := startAng + (endAng-startAng)*float64(i)/float64(arcSegs)
			a1 := startAng + (endAng-startAng)*float64(i+1)/float64(arcSegs)
			p0 := miccVec3{gx, topY + 0.02 + math.Sin(a0)*guardH, cz + math.Cos(a0)*guardR}
			p1 := miccVec3{gx, topY + 0.02 + math.Sin(a1)*guardH, cz + math.Cos(a1)*guardR}
			if sx < 0 {
				mp.glass.addTri(origin, p0, p1, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1})
			} else {
				mp.glass.addTri(origin, p1, p0, [2]float64{0, 0}, [2]float64{1, 1}, [2]float64{1, 0})
			}
		}
		// Curved brass frame rib along each cheek edge.
		for i := 0; i < arcSegs; i++ {
			a0 := startAng + (endAng-startAng)*float64(i)/float64(arcSegs)
			a1 := startAng + (endAng-startAng)*float64(i+1)/float64(arcSegs)
			p0 := miccVec3{gx, topY + 0.02 + math.Sin(a0)*guardH, cz + math.Cos(a0)*guardR}
			p1 := miccVec3{gx, topY + 0.02 + math.Sin(a1)*guardH, cz + math.Cos(a1)*guardR}
			mp.chrome.addCylinder(p0, p1, 0.008, 0.008, 6, false, false)
		}
	}
	// Top brass rail along upper glass lip.
	topLipY := topY + 0.02 + math.Sin(endAng)*guardH
	topLipZ := cz + math.Cos(endAng)*guardR
	mp.chrome.addCylinder(miccVec3{cx - halfW, topLipY, topLipZ}, miccVec3{cx + halfW, topLipY, topLipZ}, 0.009, 0.009, 8, true, true)
}

// miccAddConeDispenser builds a chrome waffle-cone stand with nested waffle cones and 2 scooped display cones.
func miccAddConeDispenser(mp *miccParts, cx, baseY, cz float64, rng *miccRNG) {
	// Circular chrome base & upright rack post.
	mp.chrome.addCylinder(miccVec3{cx, baseY, cz}, miccVec3{cx, baseY + 0.016, cz}, 0.075, 0.07, 14, true, true)
	mp.chrome.addCylinder(miccVec3{cx, baseY + 0.016, cz}, miccVec3{cx, baseY + 0.16, cz}, 0.009, 0.009, 8, true, true)
	// Upper ring bracket holding cones.
	mp.chrome.addTorus(miccVec3{cx, baseY + 0.15, cz}, miccVec3{0, 1, 0}, 0.055, 0.006, 16, 6)

	// Stack of 3 nested empty golden waffle cones in the center sleeve.
	for i := 0; i < 3; i++ {
		y0 := baseY + 0.04 + float64(i)*0.032
		mp.waffle.addCylinder(miccVec3{cx, y0, cz}, miccVec3{cx, y0 + 0.11, cz}, 0.006, 0.030, 12, true, true)
	}

	// Two ready-to-serve cones with colorful gelato scoops resting in side rings.
	for i, off := range [][2]float64{{-0.055, 0.035}, {0.055, 0.035}} {
		kx := cx + off[0]
		kz := cz + off[1]
		mp.chrome.addTorus(miccVec3{kx, baseY + 0.12, kz}, miccVec3{0, 1, 0}, 0.025, 0.005, 12, 6)
		mp.waffle.addCylinder(miccVec3{kx, baseY + 0.03, kz}, miccVec3{kx, baseY + 0.145, kz}, 0.005, 0.026, 12, true, true)
		sub := mp.flavorSubmesh(i + int(rng.nextUint64()%2))
		sub.addSphere(kx, baseY+0.165, kz, 0.030, 0.028, 0.030, 10, 12)
	}
}

// miccAddChalkboardMenu adds a framed dark slate menu chalkboard with subtle chalk-line accents.
func miccAddChalkboardMenu(mp *miccParts, cx, cy, cz, w, h, rotY float64) {
	// Outer cream/wood frame.
	mp.trim.addRotatedBox(miccVec3{cx, cy, cz}, w+0.036, h+0.036, 0.020, 0, rotY, 0)
	// Inner matte slate chalkboard face.
	sinY, cosY := math.Sin(rotY), math.Cos(rotY)
	boardCenter := miccVec3{cx + sinY*0.007, cy, cz + cosY*0.007}
	mp.chalkboard.addRotatedBox(boardCenter, w, h, 0.012, 0, rotY, 0)

	// Stylized chalk menu lines (header bar + 3 flavor lines) using vanilla chalk material.
	lineOffsets := []struct {
		dy float64
		lw float64
	}{
		{h * 0.28, w * 0.62},
		{h * 0.08, w * 0.72},
		{-h * 0.10, w * 0.66},
		{-h * 0.28, w * 0.56},
	}
	for _, lo := range lineOffsets {
		lc := miccVec3{cx + sinY*0.015, cy + lo.dy, cz + cosY*0.015}
		mp.vanilla.addRotatedBox(lc, lo.lw, 0.012, 0.005, 0, rotY, 0)
	}
}

// miccAddGiantConeSign builds a charming sculpted giant decorative ice-cream cone sign.
func miccAddGiantConeSign(mp *miccParts, cx, baseY, cz, scale float64) {
	// Chrome mounting stem.
	mp.chrome.addCylinder(miccVec3{cx, baseY - 0.10, cz}, miccVec3{cx, baseY + 0.03, cz}, 0.012, 0.012, 8, true, true)
	// Tall golden waffle cone pointing down.
	coneH := scale * 2.4
	coneR := scale * 0.78
	mp.waffle.addCylinder(miccVec3{cx, baseY, cz}, miccVec3{cx, baseY + coneH, cz}, scale*0.08, coneR, 16, true, true)
	// Rolled waffle rim collar.
	mp.waffle.addTorus(miccVec3{cx, baseY + coneH, cz}, miccVec3{0, 1, 0}, coneR*0.96, scale*0.12, 16, 8)
	// Lower giant strawberry scoop.
	scoop1Y := baseY + coneH + scale*0.42
	mp.strawberry.addSphere(cx, scoop1Y, cz, coneR*1.04, scale*0.76, coneR*1.04, 12, 16)
	// Upper giant vanilla scoop tilted slightly.
	scoop2Y := scoop1Y + scale*0.86
	mp.vanilla.addSphere(cx-scale*0.06, scoop2Y, cz+scale*0.04, coneR*0.82, scale*0.66, coneR*0.82, 12, 16)
	// Chocolate wafer biscuit tucked into the top scoop.
	mp.chocolate.addRotatedBox(miccVec3{cx + scale*0.36, scoop2Y + scale*0.42, cz}, scale*0.18, scale*0.95, scale*0.12, 0.12, 0.2, -0.45)
}

// miccAddStripedUmbrella builds an angled octagonal pastel-and-white striped sun umbrella with valance flaps.
func miccAddStripedUmbrella(mp *miccParts, baseX, baseY, baseZ, apexY, radius, tiltZ, tiltX float64) {
	poleLen := apexY - baseY
	dir := miccVec3{-math.Sin(tiltZ), math.Cos(tiltZ) * math.Cos(tiltX), math.Sin(tiltX)}.norm()
	base := miccVec3{baseX, baseY, baseZ}
	apex := miccAdd(base, miccScale(dir, poleLen))

	// Chrome mounting clamp & pole.
	mp.chrome.addCylinder(base, apex, 0.016, 0.015, 12, true, true)
	// Turned chrome top finial.
	mp.chrome.addSphere(apex.x+dir.x*0.04, apex.y+dir.y*0.04, apex.z+dir.z*0.04, 0.026, 0.042, 0.026, 10, 12)

	uAxis, vAxis := miccOrthonormalBasis(dir)
	const gores = 8
	drop := radius * 0.24
	valanceH := radius * 0.14
	rimCenter := miccSub(apex, miccScale(dir, drop))

	// Hub collar under canopy where ribs radiate.
	ribHub := miccSub(apex, miccScale(dir, drop+0.12))
	mp.chrome.addCylinder(miccSub(ribHub, miccScale(dir, 0.03)), miccAdd(ribHub, miccScale(dir, 0.03)), 0.028, 0.028, 10, true, true)

	for i := 0; i < gores; i++ {
		a0 := 2.0 * math.Pi * float64(i) / float64(gores)
		a1 := 2.0 * math.Pi * float64(i+1) / float64(gores)

		r0 := miccAdd(miccScale(uAxis, math.Cos(a0)*radius), miccScale(vAxis, math.Sin(a0)*radius))
		r1 := miccAdd(miccScale(uAxis, math.Cos(a1)*radius), miccScale(vAxis, math.Sin(a1)*radius))
		p0 := miccAdd(rimCenter, r0)
		p1 := miccAdd(rimCenter, r1)

		// Mid-ring for gentle dome curvature.
		midCenter := miccSub(apex, miccScale(dir, drop*0.36))
		m0 := miccAdd(midCenter, miccScale(r0, 0.56))
		m1 := miccAdd(midCenter, miccScale(r1, 0.56))

		sub := mp.stripeA
		if i%2 == 1 {
			sub = mp.stripeB
		}

		// Upper gore triangle + lower gore quad.
		sub.addTri(apex, m0, m1, [2]float64{0.5, 0}, [2]float64{0, 0.5}, [2]float64{1, 0.5})
		sub.addQuad(m0, p0, p1, m1, [2]float64{0, 0.5}, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0.5})

		// Hanging valance flap along each octagonal edge.
		v0 := miccSub(p0, miccScale(dir, valanceH))
		v1 := miccSub(p1, miccScale(dir, valanceH))
		sub.addQuad(p0, v0, v1, p1, [2]float64{0, 0}, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0})

		// Underside chrome support rib.
		mp.chrome.addCylinder(ribHub, p0, 0.006, 0.005, 6, false, false)
	}
}

// miccAddScallopedCanopy builds a peaked rectangular striped Italian canvas canopy with scalloped valances.
func miccAddScallopedCanopy(mp *miccParts, cx, eaveY, cz, w, d, ridgeH, valanceH float64) {
	stripes := 8
	halfW := w * 0.5
	halfD := d * 0.5
	ridgeY := eaveY + ridgeH

	// Brass ridge pole & decorative finials.
	mp.chrome.addCylinder(miccVec3{cx - halfW - 0.04, ridgeY, cz}, miccVec3{cx + halfW + 0.04, ridgeY, cz}, 0.014, 0.014, 10, true, true)
	mp.chrome.addSphere(cx-halfW-0.05, ridgeY, cz, 0.026, 0.026, 0.026, 8, 10)
	mp.chrome.addSphere(cx+halfW+0.05, ridgeY, cz, 0.026, 0.026, 0.026, 8, 10)

	// Striped roof slopes (front +Z and back -Z) + hanging scalloped valance panels.
	for i := 0; i < stripes; i++ {
		x0 := cx - halfW + w*float64(i)/float64(stripes)
		x1 := cx - halfW + w*float64(i+1)/float64(stripes)
		xm := 0.5 * (x0 + x1)
		sub := mp.stripeA
		if i%2 == 1 {
			sub = mp.stripeB
		}

		// Front (+Z) roof slope.
		sub.addQuad(
			miccVec3{x0, ridgeY, cz},
			miccVec3{x0, eaveY, cz + halfD},
			miccVec3{x1, eaveY, cz + halfD},
			miccVec3{x1, ridgeY, cz},
			[2]float64{0, 0}, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0},
		)
		// Back (-Z) roof slope.
		sub.addQuad(
			miccVec3{x1, ridgeY, cz},
			miccVec3{x1, eaveY, cz - halfD},
			miccVec3{x0, eaveY, cz - halfD},
			miccVec3{x0, ridgeY, cz},
			[2]float64{0, 0}, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0},
		)

		// Front & back scalloped valance tongues (pointed/rounded dip in center).
		for _, sz := range []float64{-1, 1} {
			ez := cz + sz*halfD
			dipY := eaveY - valanceH
			sideY := eaveY - valanceH*0.58
			if sz > 0 {
				sub.addQuad(
					miccVec3{x0, eaveY, ez},
					miccVec3{x0, sideY, ez},
					miccVec3{x1, sideY, ez},
					miccVec3{x1, eaveY, ez},
					[2]float64{0, 0}, [2]float64{0, 0.6}, [2]float64{1, 0.6}, [2]float64{1, 0},
				)
				sub.addTri(
					miccVec3{x0, sideY, ez},
					miccVec3{xm, dipY, ez},
					miccVec3{x1, sideY, ez},
					[2]float64{0, 0.6}, [2]float64{0.5, 1}, [2]float64{1, 0.6},
				)
			} else {
				sub.addQuad(
					miccVec3{x1, eaveY, ez},
					miccVec3{x1, sideY, ez},
					miccVec3{x0, sideY, ez},
					miccVec3{x0, eaveY, ez},
					[2]float64{0, 0}, [2]float64{0, 0.6}, [2]float64{1, 0.6}, [2]float64{1, 0},
				)
				sub.addTri(
					miccVec3{x1, sideY, ez},
					miccVec3{xm, dipY, ez},
					miccVec3{x0, sideY, ez},
					[2]float64{0, 0.6}, [2]float64{0.5, 1}, [2]float64{1, 0.6},
				)
			}
		}
	}

	// Gable end triangles & end valances on -X and +X.
	for _, sx := range []float64{-1, 1} {
		ex := cx + sx*halfW
		if sx > 0 {
			mp.stripeB.addTri(
				miccVec3{ex, ridgeY, cz},
				miccVec3{ex, eaveY, cz + halfD},
				miccVec3{ex, eaveY, cz - halfD},
				[2]float64{0.5, 0}, [2]float64{0, 1}, [2]float64{1, 1},
			)
			mp.stripeA.addQuad(
				miccVec3{ex, eaveY, cz + halfD},
				miccVec3{ex, eaveY - valanceH*0.78, cz + halfD},
				miccVec3{ex, eaveY - valanceH*0.78, cz - halfD},
				miccVec3{ex, eaveY, cz - halfD},
				[2]float64{0, 0}, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0},
			)
		} else {
			mp.stripeB.addTri(
				miccVec3{ex, ridgeY, cz},
				miccVec3{ex, eaveY, cz - halfD},
				miccVec3{ex, eaveY, cz + halfD},
				[2]float64{0.5, 0}, [2]float64{0, 1}, [2]float64{1, 1},
			)
			mp.stripeA.addQuad(
				miccVec3{ex, eaveY, cz - halfD},
				miccVec3{ex, eaveY - valanceH*0.78, cz - halfD},
				miccVec3{ex, eaveY - valanceH*0.78, cz + halfD},
				miccVec3{ex, eaveY, cz + halfD},
				[2]float64{0, 0}, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0},
			)
		}
	}
}

// ---------------------------------------------------------------------------
// Procedural geometry builder
// ---------------------------------------------------------------------------

type miccSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *miccSubmesh) addVert(p, n miccVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	s.normals = append(s.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	s.uvs = append(s.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (s *miccSubmesh) addTriIdx(a, b, c uint32) {
	s.indices = append(s.indices, a, b, c)
}

func (s *miccSubmesh) addTri(a, b, c miccVec3, uvA, uvB, uvC [2]float64) {
	n := miccTriNormal(a, b, c)
	ia := s.addVert(a, n, uvA[0], uvA[1])
	ib := s.addVert(b, n, uvB[0], uvB[1])
	ic := s.addVert(c, n, uvC[0], uvC[1])
	s.addTriIdx(ia, ib, ic)
}

func (s *miccSubmesh) addQuad(a, b, c, d miccVec3, uvA, uvB, uvC, uvD [2]float64) {
	n := miccTriNormal(a, b, c)
	ia := s.addVert(a, n, uvA[0], uvA[1])
	ib := s.addVert(b, n, uvB[0], uvB[1])
	ic := s.addVert(c, n, uvC[0], uvC[1])
	id := s.addVert(d, n, uvD[0], uvD[1])
	s.addTriIdx(ia, ib, ic)
	s.addTriIdx(ia, ic, id)
}

func (s *miccSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	s.addRotatedBox(miccVec3{cx, cy, cz}, sx, sy, sz, 0, 0, 0)
}

func (s *miccSubmesh) addRotatedBox(center miccVec3, sx, sy, sz, rotX, rotY, rotZ float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	type face struct {
		verts [4]miccVec3
		n     miccVec3
	}
	faces := []face{
		// +Z
		{[4]miccVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}, miccVec3{0, 0, 1}},
		// -Z
		{[4]miccVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}, miccVec3{0, 0, -1}},
		// +X
		{[4]miccVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}, miccVec3{1, 0, 0}},
		// -X
		{[4]miccVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}, miccVec3{-1, 0, 0}},
		// +Y
		{[4]miccVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}, miccVec3{0, 1, 0}},
		// -Y
		{[4]miccVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}, miccVec3{0, -1, 0}},
	}
	uvs := [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for _, f := range faces {
		rn := miccRotateEuler(f.n, rotX, rotY, rotZ).norm()
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			rp := miccAdd(center, miccRotateEuler(f.verts[i], rotX, rotY, rotZ))
			idx[i] = s.addVert(rp, rn, uvs[i][0], uvs[i][1])
		}
		s.addTriIdx(idx[0], idx[1], idx[2])
		s.addTriIdx(idx[0], idx[2], idx[3])
	}
}

func (s *miccSubmesh) addCylinder(p0, p1 miccVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := miccSub(p1, p0)
	length := axis.len()
	if length <= 1e-9 {
		return
	}
	dir := miccScale(axis, 1.0/length)
	uAxis, vAxis := miccOrthonormalBasis(dir)
	slope := (r0 - r1) / length

	baseIdx := uint32(len(s.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := 2.0 * math.Pi * u
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := miccAdd(miccScale(uAxis, ca), miccScale(vAxis, sa))
		n := miccAdd(radial, miccScale(dir, slope)).norm()
		v0 := miccAdd(p0, miccScale(radial, r0))
		v1 := miccAdd(p1, miccScale(radial, r1))
		s.addVert(v0, n, u, 0)
		s.addVert(v1, n, u, 1)
	}
	for i := 0; i < segs; i++ {
		i0 := baseIdx + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		s.addTriIdx(i0, i2, i3)
		s.addTriIdx(i0, i3, i1)
	}

	if cap0 && r0 > 1e-6 {
		n0 := miccScale(dir, -1)
		cIdx := s.addVert(p0, n0, 0.5, 0.5)
		ringBase := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := miccAdd(miccScale(uAxis, ca), miccScale(vAxis, sa))
			s.addVert(miccAdd(p0, miccScale(radial, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTriIdx(cIdx, ringBase+uint32(i+1), ringBase+uint32(i))
		}
	}

	if cap1 && r1 > 1e-6 {
		n1 := dir
		cIdx := s.addVert(p1, n1, 0.5, 0.5)
		ringBase := uint32(len(s.positions))
		for i := 0; i <= segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := miccAdd(miccScale(uAxis, ca), miccScale(vAxis, sa))
			s.addVert(miccAdd(p1, miccScale(radial, r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			s.addTriIdx(cIdx, ringBase+uint32(i), ringBase+uint32(i+1))
		}
	}
}

func (s *miccSubmesh) addTorus(center, axis miccVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 5 {
		minorSegs = 5
	}
	nAxis := axis.norm()
	uAxis, vAxis := miccOrthonormalBasis(nAxis)

	baseIdx := uint32(len(s.positions))
	stride := uint32(minorSegs + 1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := 2.0 * math.Pi * u
		ct, st := math.Cos(theta), math.Sin(theta)
		radial := miccAdd(miccScale(uAxis, ct), miccScale(vAxis, st))
		ringCenter := miccAdd(center, miccScale(radial, majorR))

		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := 2.0 * math.Pi * v
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := miccAdd(miccScale(radial, cp), miccScale(nAxis, sp)).norm()
			p := miccAdd(ringCenter, miccScale(n, minorR))
			s.addVert(p, n, u, v)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			a := baseIdx + uint32(i)*stride + uint32(j)
			b := baseIdx + uint32(i+1)*stride + uint32(j)
			c := baseIdx + uint32(i+1)*stride + uint32(j+1)
			d := baseIdx + uint32(i)*stride + uint32(j+1)
			s.addTriIdx(a, b, c)
			s.addTriIdx(a, c, d)
		}
	}
}

func (s *miccSubmesh) addSphere(cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 6 {
		lonSegs = 6
	}
	baseIdx := uint32(len(s.positions))
	stride := uint32(lonSegs + 1)
	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		phi := math.Pi * v
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := 2.0 * math.Pi * u
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := miccVec3{cx + rx*nx, cy + ry*ny, cz + rz*nz}
			n := miccVec3{nx / math.Max(rx, 1e-6), ny / math.Max(ry, 1e-6), nz / math.Max(rz, 1e-6)}.norm()
			s.addVert(p, n, u, v)
		}
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			a := baseIdx + uint32(i)*stride + uint32(j)
			b := baseIdx + uint32(i+1)*stride + uint32(j)
			c := baseIdx + uint32(i+1)*stride + uint32(j+1)
			d := baseIdx + uint32(i)*stride + uint32(j+1)
			if i > 0 {
				s.addTriIdx(a, d, b)
			}
			if i < latSegs-1 {
				s.addTriIdx(b, d, c)
			}
		}
	}
}

// addSwirlMound builds a gently rippled dome of scooped artisan gelato inside a tub.
func (s *miccSubmesh) addSwirlMound(cx, cy, cz, rx, ry, rz float64, latSegs, lonSegs int, phase float64) {
	if latSegs < 4 {
		latSegs = 4
	}
	if lonSegs < 8 {
		lonSegs = 8
	}
	baseIdx := uint32(len(s.positions))
	stride := uint32(lonSegs + 1)
	for i := 0; i <= latSegs; i++ {
		v := float64(i) / float64(latSegs)
		phi := (math.Pi * 0.5) * v // upper hemisphere only
		sp, cp := math.Sin(phi), math.Cos(phi)
		for j := 0; j <= lonSegs; j++ {
			u := float64(j) / float64(lonSegs)
			theta := 2.0 * math.Pi * u
			st, ct := math.Sin(theta), math.Cos(theta)
			ripple := 1.0 + 0.14*math.Sin(3.0*theta+4.0*phi+phase)*sp
			nx, ny, nz := sp*ct, cp, sp*st
			p := miccVec3{
				cx + rx*nx,
				cy + ry*ny*ripple,
				cz + rz*nz,
			}
			n := miccVec3{nx / math.Max(rx, 1e-6), ny / math.Max(ry, 1e-6), nz / math.Max(rz, 1e-6)}.norm()
			s.addVert(p, n, u, v)
		}
	}
	for i := 0; i < latSegs; i++ {
		for j := 0; j < lonSegs; j++ {
			a := baseIdx + uint32(i)*stride + uint32(j)
			b := baseIdx + uint32(i+1)*stride + uint32(j)
			c := baseIdx + uint32(i+1)*stride + uint32(j+1)
			d := baseIdx + uint32(i)*stride + uint32(j+1)
			if i > 0 {
				s.addTriIdx(a, d, b)
			}
			s.addTriIdx(b, d, c)
		}
	}
}

// ---------------------------------------------------------------------------
// Math, RNG, and file I/O helpers
// ---------------------------------------------------------------------------

type miccVec3 struct {
	x, y, z float64
}

func (v miccVec3) len() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v miccVec3) norm() miccVec3 {
	l := v.len()
	if l <= 1e-12 {
		return miccVec3{0, 1, 0}
	}
	return miccVec3{v.x / l, v.y / l, v.z / l}
}

func miccAdd(a, b miccVec3) miccVec3 {
	return miccVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func miccSub(a, b miccVec3) miccVec3 {
	return miccVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func miccScale(a miccVec3, s float64) miccVec3 {
	return miccVec3{a.x * s, a.y * s, a.z * s}
}

func miccCross(a, b miccVec3) miccVec3 {
	return miccVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func miccTriNormal(a, b, c miccVec3) miccVec3 {
	return miccCross(miccSub(b, a), miccSub(c, a)).norm()
}

func miccOrthonormalBasis(dir miccVec3) (miccVec3, miccVec3) {
	ref := miccVec3{0, 1, 0}
	if math.Abs(dir.y) > 0.9 {
		ref = miccVec3{1, 0, 0}
	}
	u := miccCross(ref, dir).norm()
	v := miccCross(dir, u).norm()
	return u, v
}

func miccRotateEuler(v miccVec3, rx, ry, rz float64) miccVec3 {
	x, y, z := v.x, v.y, v.z
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		y, z = y*c-z*s, y*s+z*c
	}
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		x, z = x*c+z*s, -x*s+z*c
	}
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		x, y = x*c-y*s, x*s+y*c
	}
	return miccVec3{x, y, z}
}

type miccRNG struct {
	state uint64
}

func miccNewRNG(seed int64) *miccRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &miccRNG{state: s}
}

func (r *miccRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *miccRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func miccCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func miccCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{miccCleanZero(v[0]), miccCleanZero(v[1]), miccCleanZero(v[2])}
}

func miccWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshicecreamcart-*.tmp")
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
