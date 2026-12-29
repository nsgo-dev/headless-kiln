package meshj

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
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
	mjnksStyleMerchant = "merchant"
	mjnksStyleRiver    = "river"
	mjnksStyleWar      = "war"

	mjnksDefaultStyle  = mjnksStyleMerchant
	mjnksDefaultWidth  = 4.8
	mjnksDefaultDepth  = 15.0
	mjnksDefaultHeight = 12.5
	mjnksDefaultSail   = 0.8
	mjnksDefaultLit    = true
	mjnksDefaultSeed   = int64(1)
)

var MeshjunkshipCommand = &clikit.Command{
	Name:    "meshjunkship",
	Summary: "Generate procedural East-Asian imperial merchant junk, river trading junk, and coastal pirate war junk GLBs with bamboo-battened lug sails",
	Define:  mjnksDefine,
}

type mjnksOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Sail   float64
	Lit    bool
	Seed   int64
}

type mjnksReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Sail      float64    `json:"sail"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mjnksResult struct {
	clikit.Result
	mjnksReport
}

func mjnksDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		sail    float64
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mjnksDefaultStyle, "junk vessel `style`: merchant, river, or war")
	fs.Float64Var(&width, "width", mjnksDefaultWidth, "hull beam `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mjnksDefaultDepth, "hull overall `depth` (length) in meters (> 0)")
	fs.Float64Var(&height, "height", mjnksDefaultHeight, "overall vessel and mast `height` in meters (> 0)")
	fs.Float64Var(&sail, "sail", mjnksDefaultSail, "battened lug-sail billow and deploy `factor` in [0.0, 1.0]")
	fs.BoolVar(&lit, "lit", mjnksDefaultLit, "illuminate hanging red paper and silk stern and cabin lanterns")
	fs.Int64Var(&seed, "seed", mjnksDefaultSeed, "deterministic PRNG `seed` for cargo, rigging, and wind wave variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh junkship takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh junkship needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mjnksValidStyle(styleNorm) {
			return clikit.Usagef("-style must be merchant, river, or war, got %q", style)
		}
		if !mjnksIsFinite(width) || width <= 0 {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if !mjnksIsFinite(depth) || depth <= 0 {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if !mjnksIsFinite(height) || height <= 0 {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if !mjnksIsFinite(sail) || sail < 0 || sail > 1 {
			return clikit.Usagef("-sail must be finite and in [0.0, 1.0], got %v", sail)
		}

		opts := mjnksOptions{
			Style:  styleNorm,
			Width:  width,
			Depth:  depth,
			Height: height,
			Sail:   sail,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mjnksWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mjnksResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshjunkship"},
			mjnksReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, sail=%.2f, lit=%t, seed=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Sail, rep.Lit, rep.Seed, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mjnksValidStyle(s string) bool {
	switch s {
	case mjnksStyleMerchant, mjnksStyleRiver, mjnksStyleWar:
		return true
	default:
		return false
	}
}

type mjnksNormalizedOpts struct {
	style  string
	width  float64
	depth  float64
	height float64
	sail   float64
	lit    bool
	seed   int64
}

func mjnksNormalizeOptions(opts mjnksOptions) (mjnksNormalizedOpts, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mjnksDefaultStyle
	}
	if !mjnksValidStyle(style) {
		return mjnksNormalizedOpts{}, fmt.Errorf("gen mesh junkship: unsupported style %q", opts.Style)
	}
	if !mjnksIsFinite(opts.Width) || opts.Width <= 0 {
		return mjnksNormalizedOpts{}, fmt.Errorf("gen mesh junkship: width must be finite and > 0, got %v", opts.Width)
	}
	if !mjnksIsFinite(opts.Depth) || opts.Depth <= 0 {
		return mjnksNormalizedOpts{}, fmt.Errorf("gen mesh junkship: depth must be finite and > 0, got %v", opts.Depth)
	}
	if !mjnksIsFinite(opts.Height) || opts.Height <= 0 {
		return mjnksNormalizedOpts{}, fmt.Errorf("gen mesh junkship: height must be finite and > 0, got %v", opts.Height)
	}
	if !mjnksIsFinite(opts.Sail) || opts.Sail < 0 || opts.Sail > 1 {
		return mjnksNormalizedOpts{}, fmt.Errorf("gen mesh junkship: sail must be finite and in [0.0, 1.0], got %v", opts.Sail)
	}
	return mjnksNormalizedOpts{
		style:  style,
		width:  opts.Width,
		depth:  opts.Depth,
		height: opts.Height,
		sail:   opts.Sail,
		lit:    opts.Lit,
		seed:   opts.Seed,
	}, nil
}

// ---------------------------------------------------------------------------
// Material Palettes & Submesh Buckets
// ---------------------------------------------------------------------------

type mjnksMatPalette struct {
	hullHex     string
	hullRgh     float32
	hullMet     float32
	deckHex     string
	deckRgh     float32
	trimHex     string
	trimRgh     float32
	trimMet     float32
	roofHex     string
	roofRgh     float32
	roofMet     float32
	bambooHex   string
	bambooRgh   float32
	sailHex     string
	sailRgh     float32
	bannerHex   string
	bannerRgh   float32
	cargoHex    string
	cargoRgh    float32
	metalHex    string
	metalRgh    float32
	metalMet    float32
	lanternHex  string
	lanternGain float32
	paperHex    string
}

func mjnksPaletteForStyle(style string) mjnksMatPalette {
	switch style {
	case mjnksStyleRiver:
		return mjnksMatPalette{
			hullHex:     "#8b633c",
			hullRgh:     0.78,
			hullMet:     0.02,
			deckHex:     "#a98a5b",
			deckRgh:     0.82,
			trimHex:     "#523824",
			trimRgh:     0.72,
			trimMet:     0.02,
			roofHex:     "#b49654",
			roofRgh:     0.86,
			roofMet:     0.01,
			bambooHex:   "#c4a664",
			bambooRgh:   0.68,
			sailHex:     "#c9b890",
			sailRgh:     0.90,
			bannerHex:   "#2e4c73",
			bannerRgh:   0.82,
			cargoHex:    "#b5935a",
			cargoRgh:    0.90,
			metalHex:    "#4a4c4e",
			metalRgh:    0.58,
			metalMet:    0.76,
			lanternHex:  "#ff5c2b",
			lanternGain: 2.5,
			paperHex:    "#b03528",
		}
	case mjnksStyleWar:
		return mjnksMatPalette{
			hullHex:     "#362820",
			hullRgh:     0.66,
			hullMet:     0.06,
			deckHex:     "#543d2c",
			deckRgh:     0.74,
			trimHex:     "#7d1815",
			trimRgh:     0.42,
			trimMet:     0.08,
			roofHex:     "#2b2e33",
			roofRgh:     0.46,
			roofMet:     0.18,
			bambooHex:   "#4d3b28",
			bambooRgh:   0.62,
			sailHex:     "#3a2323",
			sailRgh:     0.84,
			bannerHex:   "#a81919",
			bannerRgh:   0.76,
			cargoHex:    "#6e563b",
			cargoRgh:    0.88,
			metalHex:    "#7d6338",
			metalRgh:    0.38,
			metalMet:    0.86,
			lanternHex:  "#ff3e1a",
			lanternGain: 2.9,
			paperHex:    "#8f201b",
		}
	default: // merchant
		return mjnksMatPalette{
			hullHex:     "#7a3a20",
			hullRgh:     0.48,
			hullMet:     0.04,
			deckHex:     "#9b6b3e",
			deckRgh:     0.64,
			trimHex:     "#9c221b",
			trimRgh:     0.36,
			trimMet:     0.05,
			roofHex:     "#2f4b47",
			roofRgh:     0.34,
			roofMet:     0.08,
			bambooHex:   "#b58d46",
			bambooRgh:   0.58,
			sailHex:     "#c89246",
			sailRgh:     0.86,
			bannerHex:   "#b82c22",
			bannerRgh:   0.78,
			cargoHex:    "#9e7e4c",
			cargoRgh:    0.88,
			metalHex:    "#b68e42",
			metalRgh:    0.36,
			metalMet:    0.84,
			lanternHex:  "#ff4824",
			lanternGain: 2.8,
			paperHex:    "#a62c22",
		}
	}
}

type mjnksBuckets struct {
	hull         *mjnksSubmesh
	deck         *mjnksSubmesh
	trim         *mjnksSubmesh
	roof         *mjnksSubmesh
	bamboo       *mjnksSubmesh
	sail         *mjnksSubmesh
	banner       *mjnksSubmesh
	cargo        *mjnksSubmesh
	metal        *mjnksSubmesh
	lanternGlow  *mjnksSubmesh
	lanternPaper *mjnksSubmesh
}

// mjnksHullSpec holds derived hull dimensions shared across ship builders.
type mjnksHullSpec struct {
	W          float64 // beam (X)
	D          float64 // hull length (Z)
	H          float64 // total vessel height (Y)
	hullH      float64 // midship hull depth
	sternRise  float64 // extra sheer elevation at stern
	bowRise    float64 // extra sheer elevation at bow
	draftRatio float64 // bottom flatness factor
}

func mjnksSpecForOpts(cfg mjnksNormalizedOpts) mjnksHullSpec {
	switch cfg.style {
	case mjnksStyleRiver:
		return mjnksHullSpec{
			W:          cfg.width,
			D:          cfg.depth,
			H:          cfg.height,
			hullH:      math.Min(cfg.height*0.14, cfg.width*0.36),
			sternRise:  math.Min(cfg.height*0.07, cfg.width*0.18),
			bowRise:    math.Min(cfg.height*0.04, cfg.width*0.11),
			draftRatio: 0.78,
		}
	case mjnksStyleWar:
		return mjnksHullSpec{
			W:          cfg.width,
			D:          cfg.depth,
			H:          cfg.height,
			hullH:      math.Min(cfg.height*0.21, cfg.width*0.52),
			sternRise:  math.Min(cfg.height*0.14, cfg.width*0.36),
			bowRise:    math.Min(cfg.height*0.07, cfg.width*0.18),
			draftRatio: 0.66,
		}
	default: // merchant
		return mjnksHullSpec{
			W:          cfg.width,
			D:          cfg.depth,
			H:          cfg.height,
			hullH:      math.Min(cfg.height*0.19, cfg.width*0.48),
			sternRise:  math.Min(cfg.height*0.13, cfg.width*0.34),
			bowRise:    math.Min(cfg.height*0.065, cfg.width*0.17),
			draftRatio: 0.70,
		}
	}
}

func mjnksBuildJunkShip(opts mjnksOptions) (*scenemodel.Built, mjnksReport, error) {
	cfg, err := mjnksNormalizeOptions(opts)
	if err != nil {
		return nil, mjnksReport{}, err
	}

	b := &mjnksBuckets{
		hull:         &mjnksSubmesh{},
		deck:         &mjnksSubmesh{},
		trim:         &mjnksSubmesh{},
		roof:         &mjnksSubmesh{},
		bamboo:       &mjnksSubmesh{},
		sail:         &mjnksSubmesh{},
		banner:       &mjnksSubmesh{},
		cargo:        &mjnksSubmesh{},
		metal:        &mjnksSubmesh{},
		lanternGlow:  &mjnksSubmesh{},
		lanternPaper: &mjnksSubmesh{},
	}
	rng := mjnksNewRNG(cfg.seed)
	spec := mjnksSpecForOpts(cfg)

	lanternSub := b.lanternPaper
	if cfg.lit {
		lanternSub = b.lanternGlow
	}

	// 1. Flat-bottomed, high-sterned, square-bowed wooden junk hull + bulwarks + wales.
	mjnksBuildHull(cfg, spec, rng, b)

	// 2. Carved aft gallery transom & fenestrated axial rudder with tiller.
	mjnksBuildSternGallery(cfg, spec, rng, b)
	mjnksBuildFenestratedRudder(cfg, spec, b)

	// 3. Tiered deckhouse cabin with curved tiled or bamboo roof.
	switch cfg.style {
	case mjnksStyleRiver:
		mjnksBuildCabinRiver(spec, rng, b)
	case mjnksStyleWar:
		mjnksBuildCabinWar(spec, rng, b)
	default:
		mjnksBuildCabinMerchant(spec, rng, b)
	}

	// 4. Unstayed wooden masts & iconic horizontal bamboo-battened lug sails.
	mjnksBuildMastsAndSails(cfg, spec, rng, b)

	// 5. Hanging red paper/silk lanterns at stern gallery, cabin eaves & foredeck.
	mjnksBuildLanterns(cfg, spec, b, lanternSub)

	// 6. Deck cargo, coiled hawsers, anchor windlass & style-specific fittings.
	mjnksBuildDeckDetails(cfg, spec, rng, b)

	// Ground cleanly on y = 0.
	allSubs := []*mjnksSubmesh{
		b.hull, b.deck, b.trim, b.roof, b.bamboo, b.sail,
		b.banner, b.cargo, b.metal, b.lanternGlow, b.lanternPaper,
	}
	minY := math.Inf(1)
	for _, s := range allSubs {
		for _, v := range s.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 0) {
		for _, s := range allSubs {
			for i, v := range s.positions {
				s.positions[i] = math3d.Vec3{
					X: v.X,
					Y: float32(float64(v.Y) - minY),
					Z: v.Z,
				}
			}
		}
	}

	pal := mjnksPaletteForStyle(cfg.style)
	hullRGB := mjnksMustParseHexLinear(pal.hullHex)
	deckRGB := mjnksMustParseHexLinear(pal.deckHex)
	trimRGB := mjnksMustParseHexLinear(pal.trimHex)
	roofRGB := mjnksMustParseHexLinear(pal.roofHex)
	bambooRGB := mjnksMustParseHexLinear(pal.bambooHex)
	sailRGB := mjnksMustParseHexLinear(pal.sailHex)
	bannerRGB := mjnksMustParseHexLinear(pal.bannerHex)
	cargoRGB := mjnksMustParseHexLinear(pal.cargoHex)
	metalRGB := mjnksMustParseHexLinear(pal.metalHex)
	lanternRGB := mjnksMustParseHexLinear(pal.lanternHex)
	paperRGB := mjnksMustParseHexLinear(pal.paperHex)

	type mjnksSlot struct {
		sub *mjnksSubmesh
		mat scenemodel.Material
	}
	slots := []mjnksSlot{
		{
			sub: b.hull,
			mat: scenemodel.Material{
				Name:      "junkship_hull_timber",
				BaseColor: math3d.Vec4{X: float32(hullRGB[0]), Y: float32(hullRGB[1]), Z: float32(hullRGB[2]), W: 1},
				Roughness: pal.hullRgh,
				Metallic:  pal.hullMet,
			},
		},
		{
			sub: b.deck,
			mat: scenemodel.Material{
				Name:      "junkship_deck_plank",
				BaseColor: math3d.Vec4{X: float32(deckRGB[0]), Y: float32(deckRGB[1]), Z: float32(deckRGB[2]), W: 1},
				Roughness: pal.deckRgh,
				Metallic:  0.02,
			},
		},
		{
			sub: b.trim,
			mat: scenemodel.Material{
				Name:      "junkship_lacquer_trim",
				BaseColor: math3d.Vec4{X: float32(trimRGB[0]), Y: float32(trimRGB[1]), Z: float32(trimRGB[2]), W: 1},
				Roughness: pal.trimRgh,
				Metallic:  pal.trimMet,
			},
		},
		{
			sub: b.roof,
			mat: scenemodel.Material{
				Name:      "junkship_roof_tile",
				BaseColor: math3d.Vec4{X: float32(roofRGB[0]), Y: float32(roofRGB[1]), Z: float32(roofRGB[2]), W: 1},
				Roughness: pal.roofRgh,
				Metallic:  pal.roofMet,
			},
		},
		{
			sub: b.bamboo,
			mat: scenemodel.Material{
				Name:      "junkship_bamboo",
				BaseColor: math3d.Vec4{X: float32(bambooRGB[0]), Y: float32(bambooRGB[1]), Z: float32(bambooRGB[2]), W: 1},
				Roughness: pal.bambooRgh,
				Metallic:  0.02,
			},
		},
		{
			sub: b.sail,
			mat: scenemodel.Material{
				Name:      "junkship_sail_cloth",
				BaseColor: math3d.Vec4{X: float32(sailRGB[0]), Y: float32(sailRGB[1]), Z: float32(sailRGB[2]), W: 1},
				Roughness: pal.sailRgh,
				Metallic:  0.01,
			},
		},
		{
			sub: b.banner,
			mat: scenemodel.Material{
				Name:      "junkship_banner_crimson",
				BaseColor: math3d.Vec4{X: float32(bannerRGB[0]), Y: float32(bannerRGB[1]), Z: float32(bannerRGB[2]), W: 1},
				Roughness: pal.bannerRgh,
				Metallic:  0.02,
			},
		},
		{
			sub: b.cargo,
			mat: scenemodel.Material{
				Name:      "junkship_rope_cargo",
				BaseColor: math3d.Vec4{X: float32(cargoRGB[0]), Y: float32(cargoRGB[1]), Z: float32(cargoRGB[2]), W: 1},
				Roughness: pal.cargoRgh,
				Metallic:  0.01,
			},
		},
		{
			sub: b.metal,
			mat: scenemodel.Material{
				Name:      "junkship_metal",
				BaseColor: math3d.Vec4{X: float32(metalRGB[0]), Y: float32(metalRGB[1]), Z: float32(metalRGB[2]), W: 1},
				Roughness: pal.metalRgh,
				Metallic:  pal.metalMet,
			},
		},
		{
			sub: b.lanternPaper,
			mat: scenemodel.Material{
				Name:      "junkship_lantern_paper",
				BaseColor: math3d.Vec4{X: float32(paperRGB[0]), Y: float32(paperRGB[1]), Z: float32(paperRGB[2]), W: 1},
				Roughness: 0.78,
				Metallic:  0.01,
			},
		},
		{
			sub: b.lanternGlow,
			mat: scenemodel.Material{
				Name:      "junkship_lantern_glow",
				BaseColor: math3d.Vec4{X: float32(lanternRGB[0]), Y: float32(lanternRGB[1]), Z: float32(lanternRGB[2]), W: 1},
				Emissive: math3d.Vec3{
					X: float32(lanternRGB[0]) * pal.lanternGain,
					Y: float32(lanternRGB[1]) * pal.lanternGain,
					Z: float32(lanternRGB[2]) * pal.lanternGain,
				},
				Roughness: 0.30,
				Metallic:  0.02,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.sub.positions,
				Normals:   sl.sub.normals,
				UVs:       sl.sub.uvs,
				Indices:   authorwinding.FaceOutward(sl.sub.positions, sl.sub.normals, sl.sub.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   sl.mat,
		})
		matNames = append(matNames, sl.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("junkship")
	if err := root.AddChild(node); err != nil {
		return nil, mjnksReport{}, fmt.Errorf("gen mesh junkship: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"junkship": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "junkship",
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

	rep := mjnksReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Sail:      cfg.sail,
		Lit:       cfg.lit,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mjnksCleanVec3(bMin),
		BoundsMax: mjnksCleanVec3(bMax),
	}
	return built, rep, nil
}

func mjnksWriteGLB(outPath string, opts mjnksOptions) (mjnksReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mjnksReport{}, errors.New("gen mesh junkship: output path is required")
	}
	built, rep, err := mjnksBuildJunkShip(opts)
	if err != nil {
		return mjnksReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mjnksReport{}, fmt.Errorf("gen mesh junkship: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mjnksReport{}, fmt.Errorf("gen mesh junkship: mkdir: %w", err)
	}
	if err := mjnksWriteFileAtomic(outPath, glbBytes); err != nil {
		return mjnksReport{}, fmt.Errorf("gen mesh junkship: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Hull Geometry, Aft Gallery Transom & Fenestrated Rudder
// ---------------------------------------------------------------------------

// mjnksHullStation describes the cross-section of the junk hull at normalized
// longitudinal parameter u in [0, 1] (0 = stern -D/2, 1 = bow +D/2).
type mjnksHullStation struct {
	z        float64
	keelY    float64
	chineY   float64
	deckY    float64
	railY    float64
	halfBot  float64
	halfMid  float64
	halfTop  float64
	bulwarkT float64
}

func mjnksEvalHullStation(spec mjnksHullSpec, u float64) mjnksHullStation {
	u = mjnksClamp(u, 0, 1)
	z := (u - 0.5) * spec.D

	// Full-bodied East-Asian junk beam curve: square-blunted bow (0.38W) and broad stern (0.68W).
	var beamFactor float64
	if u < 0.5 {
		t := u / 0.5 // 0 at stern -> 1 at midship
		beamFactor = 0.68 + 0.32*math.Sin(t*math.Pi*0.5)
	} else {
		t := (u - 0.5) / 0.5 // 0 at midship -> 1 at bow
		beamFactor = 0.36 + 0.64*math.Cos(t*math.Pi*0.5)*math.Pow(1-t*0.18, 0.5)
	}
	halfTop := spec.W * 0.5 * beamFactor
	halfBot := halfTop * spec.draftRatio
	halfMid := mjnksLerp(halfBot, halfTop, 0.68) * 1.04

	// Flat bottom amidships (y = 0) with gentle rocker curving up toward bow and stern.
	rocker := 0.0
	if u < 0.28 {
		t := (0.28 - u) / 0.28
		rocker = spec.hullH * 0.34 * t * t
	} else if u > 0.72 {
		t := (u - 0.72) / 0.28
		rocker = spec.hullH * 0.42 * t * t
	}

	// High upturned sheerline: dramatic stern sweep, moderate bow sweep.
	sternCurve := math.Pow(mjnksClamp((0.55-u)/0.55, 0, 1), 2.1)
	bowCurve := math.Pow(mjnksClamp((u-0.52)/0.48, 0, 1), 2.0)
	sheer := spec.sternRise*sternCurve + spec.bowRise*bowCurve

	deckY := spec.hullH + sheer
	bulwarkH := spec.hullH * 0.26
	if u < 0.26 {
		// Higher stern castle bulwark.
		bulwarkH *= 1.0 + 0.45*((0.26-u)/0.26)
	}
	railY := deckY + bulwarkH
	chineY := rocker + spec.hullH*0.26

	return mjnksHullStation{
		z:        z,
		keelY:    rocker,
		chineY:   chineY,
		deckY:    deckY,
		railY:    railY,
		halfBot:  halfBot,
		halfMid:  halfMid,
		halfTop:  halfTop,
		bulwarkT: math.Max(0.08, spec.W*0.03),
	}
}

func mjnksBuildHull(cfg mjnksNormalizedOpts, spec mjnksHullSpec, rng *mjnksRNG, b *mjnksBuckets) {
	const nZ = 20
	stations := make([]mjnksHullStation, nZ+1)
	camberJitter := rng.rangeF(-0.015, 0.015) * spec.hullH
	for i := 0; i <= nZ; i++ {
		u := float64(i) / float64(nZ)
		st := mjnksEvalHullStation(spec, u)
		if i > 0 && i < nZ {
			st.halfMid += camberJitter * math.Sin(u*math.Pi)
		}
		stations[i] = st
	}

	// Build outer hull profile rings (9 points from port gunwale down across flat bottom to starboard gunwale).
	outerRings := make([][9]mjnksVec3, nZ+1)
	innerDeckRings := make([][4]mjnksVec3, nZ+1) // port rail-in, port deck, stbd deck, stbd rail-in

	for i, st := range stations {
		yMid := mjnksLerp(st.chineY, st.deckY, 0.55)
		outerRings[i] = [9]mjnksVec3{
			mjnksVec(-st.halfTop, st.railY, st.z),
			mjnksVec(-st.halfTop*1.01, st.deckY, st.z),
			mjnksVec(-st.halfMid, yMid, st.z),
			mjnksVec(-st.halfBot, st.chineY, st.z),
			mjnksVec(0, st.keelY, st.z),
			mjnksVec(st.halfBot, st.chineY, st.z),
			mjnksVec(st.halfMid, yMid, st.z),
			mjnksVec(st.halfTop*1.01, st.deckY, st.z),
			mjnksVec(st.halfTop, st.railY, st.z),
		}
		inTop := math.Max(0.15, st.halfTop-st.bulwarkT)
		innerDeckRings[i] = [4]mjnksVec3{
			mjnksVec(-inTop, st.railY, st.z),
			mjnksVec(-inTop, st.deckY, st.z),
			mjnksVec(inTop, st.deckY, st.z),
			mjnksVec(inTop, st.railY, st.z),
		}
	}

	// Stitch outer hull shell.
	for i := 0; i < nZ; i++ {
		v0 := float64(i) / float64(nZ)
		v1 := float64(i+1) / float64(nZ)
		for j := 0; j < 8; j++ {
			u0 := float64(j) / 8.0
			u1 := float64(j+1) / 8.0
			b.hull.addQuad(
				outerRings[i][j], outerRings[i][j+1], outerRings[i+1][j+1], outerRings[i+1][j],
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1},
			)
		}
		// Top gunwale cap rail (port & starboard) in lacquer trim.
		b.trim.addQuad(
			outerRings[i][0], outerRings[i+1][0], innerDeckRings[i+1][0], innerDeckRings[i][0],
			[2]float64{0, v0}, [2]float64{0, v1}, [2]float64{1, v1}, [2]float64{1, v0},
		)
		b.trim.addQuad(
			innerDeckRings[i][3], innerDeckRings[i+1][3], outerRings[i+1][8], outerRings[i][8],
			[2]float64{0, v0}, [2]float64{0, v1}, [2]float64{1, v1}, [2]float64{1, v0},
		)
		// Inner bulwark walls.
		b.hull.addQuad(
			innerDeckRings[i][0], innerDeckRings[i+1][0], innerDeckRings[i+1][1], innerDeckRings[i][1],
			[2]float64{0, v0}, [2]float64{0, v1}, [2]float64{1, v1}, [2]float64{1, v0},
		)
		b.hull.addQuad(
			innerDeckRings[i][2], innerDeckRings[i+1][2], innerDeckRings[i+1][3], innerDeckRings[i][3],
			[2]float64{0, v0}, [2]float64{0, v1}, [2]float64{1, v1}, [2]float64{1, v0},
		)
		// Deck planking surface.
		b.deck.addQuad(
			innerDeckRings[i][1], innerDeckRings[i+1][1], innerDeckRings[i+1][2], innerDeckRings[i][2],
			[2]float64{0, v0}, [2]float64{0, v1}, [2]float64{1, v1}, [2]float64{1, v0},
		)
	}

	// Close flat stern transom (i = 0) and square blunted bow transom (i = nZ).
	mjnksCapTransom(b.hull, outerRings[0], true)
	mjnksCapTransom(b.hull, outerRings[nZ], false)

	// Inner transom bulkheads at bow and stern.
	stStern := stations[0]
	stBow := stations[nZ]
	b.hull.addQuad(
		innerDeckRings[0][0], innerDeckRings[0][1], innerDeckRings[0][2], innerDeckRings[0][3],
		[2]float64{0, 1}, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1},
	)
	b.hull.addQuad(
		innerDeckRings[nZ][3], innerDeckRings[nZ][2], innerDeckRings[nZ][1], innerDeckRings[nZ][0],
		[2]float64{0, 1}, [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1},
	)
	// Bow transom cap beam & square prow cheeks.
	b.trim.addBox(
		mjnksVec(0, stBow.railY+0.03, stBow.z),
		mjnksVec(stBow.halfTop*2.04, 0.10, stBow.bulwarkT*1.6),
		0, 0, 0,
	)
	// Twin painted/carved bow oculi (ship eyes) on merchant and war junks.
	if cfg.style == mjnksStyleMerchant || cfg.style == mjnksStyleWar {
		eyeSt := mjnksEvalHullStation(spec, 0.90)
		eyeR := math.Max(0.14, spec.W*0.045)
		eyeY := mjnksLerp(eyeSt.chineY, eyeSt.deckY, 0.72)
		for _, side := range []float64{-1, 1} {
			eyeX := side * (eyeSt.halfMid + 0.03)
			mjnksAddEllipsoid(b.trim, mjnksVec(eyeX, eyeY, eyeSt.z), mjnksVec(eyeR*0.35, eyeR, eyeR*1.1), 8, 10)
			mjnksAddEllipsoid(b.metal, mjnksVec(eyeX+side*eyeR*0.24, eyeY, eyeSt.z), mjnksVec(eyeR*0.20, eyeR*0.48, eyeR*0.52), 6, 8)
		}
	}

	// Longitudinal rubbing strakes (wales) along both exterior hull sides.
	waleSub := b.trim
	if cfg.style == mjnksStyleWar {
		waleSub = b.metal
	}
	for _, level := range []float64{0.42, 0.78} {
		for _, side := range []float64{-1, 1} {
			pts := make([]mjnksVec3, nZ+1)
			for i, st := range stations {
				y := mjnksLerp(st.chineY, st.deckY, level)
				x := side * (mjnksLerp(st.halfBot, st.halfTop, level) + 0.04)
				pts[i] = mjnksVec(x, y, st.z)
			}
			mjnksAddTubePath(waleSub, pts, 0.055, 0.055, 6)
		}
	}

	// Transverse deck coaming beams & bulwark stanchions.
	for i := 2; i <= nZ-2; i += 2 {
		st := stations[i]
		inTop := math.Max(0.15, st.halfTop-st.bulwarkT)
		for _, side := range []float64{-1, 1} {
			b.hull.addBox(
				mjnksVec(side*(inTop-0.05), mjnksLerp(st.deckY, st.railY, 0.5), st.z),
				mjnksVec(0.10, st.railY-st.deckY, 0.11),
				0, 0, 0,
			)
		}
		if i == 6 || i == 14 {
			// Transverse bulkhead step / deck coaming beam.
			b.trim.addBox(
				mjnksVec(0, st.deckY+0.07, st.z),
				mjnksVec(inTop*1.96, 0.14, 0.14),
				0, 0, 0,
			)
		}
	}

	// Stern transom horizontal cross-beams.
	b.trim.addBox(
		mjnksVec(0, stStern.railY+0.04, stStern.z),
		mjnksVec(stStern.halfTop*2.08, 0.12, 0.14),
		0, 0, 0,
	)
}

func mjnksCapTransom(sub *mjnksSubmesh, ring [9]mjnksVec3, faceNegZ bool) {
	// Center of transom polygon.
	var c mjnksVec3
	for _, p := range ring {
		c = c.add(p)
	}
	c = c.mul(1.0 / 9.0)
	// Fan around the 9 perimeter vertices plus closing top edge (8 -> 0).
	for i := 0; i < 9; i++ {
		ni := (i + 1) % 9
		p0, p1 := ring[i], ring[ni]
		if faceNegZ {
			sub.addTri(c, p1, p0, [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		} else {
			sub.addTri(c, p0, p1, [2]float64{0.5, 0.5}, [2]float64{0, 0}, [2]float64{1, 0})
		}
	}
}

// mjnksBuildSternGallery builds the high overhanging carved aft gallery transom.
func mjnksBuildSternGallery(cfg mjnksNormalizedOpts, spec mjnksHullSpec, rng *mjnksRNG, b *mjnksBuckets) {
	st := mjnksEvalHullStation(spec, 0.0)
	galW := st.halfTop * 2.14
	galDepth := spec.D * 0.065
	if cfg.style == mjnksStyleRiver {
		galDepth = spec.D * 0.035
	}
	galZ := st.z - galDepth*0.5

	// Overhanging stern gallery floor deck & support knees.
	b.deck.addBox(mjnksVec(0, st.deckY+0.05, galZ), mjnksVec(galW, 0.12, galDepth), 0, 0, 0)
	for _, frac := range []float64{-0.42, -0.18, 0.18, 0.42} {
		b.trim.addBox(
			mjnksVec(galW*frac, st.deckY-0.18, galZ+galDepth*0.25),
			mjnksVec(0.12, 0.36, galDepth*0.75),
			0.35, 0, 0,
		)
	}

	// Gallery railing posts & carved top balustrade.
	railH := spec.hullH * 0.32
	if cfg.style == mjnksStyleRiver {
		railH = spec.hullH * 0.22
	}
	postCount := 6
	for i := 0; i <= postCount; i++ {
		t := float64(i)/float64(postCount) - 0.5
		px := t * (galW - 0.16)
		b.trim.addBox(
			mjnksVec(px, st.deckY+railH*0.5+0.08, st.z-galDepth+0.06),
			mjnksVec(0.09, railH, 0.09),
			0, 0, 0,
		)
	}
	// Top and mid horizontal gallery rails.
	b.trim.addBox(
		mjnksVec(0, st.deckY+railH+0.10, st.z-galDepth+0.06),
		mjnksVec(galW+0.08, 0.10, 0.12),
		0, 0, 0,
	)
	b.trim.addBox(
		mjnksVec(0, st.deckY+railH*0.48+0.08, st.z-galDepth+0.06),
		mjnksVec(galW, 0.07, 0.08),
		0, 0, 0,
	)
	// Side returns of the gallery railing.
	for _, side := range []float64{-1, 1} {
		b.trim.addBox(
			mjnksVec(side*(galW*0.5-0.05), st.deckY+railH+0.10, galZ),
			mjnksVec(0.10, 0.10, galDepth),
			0, 0, 0,
		)
	}

	// Style-specific ornate stern transom details.
	switch cfg.style {
	case mjnksStyleMerchant:
		// Recessed ornate lacquer stern plaque & gilded corner finials.
		b.trim.addBox(
			mjnksVec(0, mjnksLerp(st.chineY, st.deckY, 0.55), st.z-0.06),
			mjnksVec(galW*0.62, spec.hullH*0.42, 0.08),
			0, 0, 0,
		)
		b.metal.addBox(
			mjnksVec(0, mjnksLerp(st.chineY, st.deckY, 0.55), st.z-0.11),
			mjnksVec(galW*0.44, spec.hullH*0.22, 0.04),
			0, 0, 0,
		)
		for _, side := range []float64{-1, 1} {
			mjnksAddEllipsoid(b.metal, mjnksVec(side*(galW*0.5), st.deckY+railH+0.20, st.z-galDepth+0.06), mjnksVec(0.11, 0.16, 0.11), 6, 8)
		}
	case mjnksStyleWar:
		// Armored stern crenellated shield plates along gallery rail.
		shieldN := 5
		for i := 0; i < shieldN; i++ {
			t := (float64(i)+0.5)/float64(shieldN) - 0.5
			sx := t * (galW * 0.88)
			b.hull.addBox(
				mjnksVec(sx, st.deckY+railH*0.65+0.10, st.z-galDepth-0.02),
				mjnksVec(galW*0.14, railH*0.85, 0.07),
				0, 0, 0,
			)
			b.metal.addBox(
				mjnksVec(sx, st.deckY+railH*0.65+0.10, st.z-galDepth-0.06),
				mjnksVec(galW*0.09, railH*0.22, 0.03),
				0, 0, 0,
			)
		}
	}
	_ = rng
}

// mjnksBuildFenestratedRudder builds the iconic East-Asian perforated axial rudder
// suspended from the high sternpost with iron pintles and a long deck tiller.
func mjnksBuildFenestratedRudder(cfg mjnksNormalizedOpts, spec mjnksHullSpec, b *mjnksBuckets) {
	st := mjnksEvalHullStation(spec, 0.0)
	rudderPostZ := st.z - 0.12
	rudderBottomY := st.keelY * 0.15
	rudderTopY := st.deckY + spec.hullH*0.24
	bladeLen := spec.D * 0.115
	bladeThick := math.Max(0.08, spec.W*0.024)

	// Main vertical rudder stock (cylindrical post).
	mjnksAddCylinder(b.hull, mjnksVec(0, rudderBottomY, rudderPostZ), mjnksVec(0, rudderTopY, rudderPostZ), bladeThick*0.95, 8)

	// Fenestrated rudder blade: upper & lower rails + vertical stiles leaving open perforations.
	bladeTop := mjnksLerp(rudderBottomY, st.deckY, 0.68)
	bladeBot := rudderBottomY + 0.05
	bladeH := bladeTop - bladeBot
	midZ := rudderPostZ - bladeLen*0.5

	// Outer perimeter frame of blade (top, bottom, trailing edge).
	b.hull.addBox(mjnksVec(0, bladeTop-0.07, midZ), mjnksVec(bladeThick, 0.14, bladeLen), 0, 0, 0)
	b.hull.addBox(mjnksVec(0, bladeBot+0.07, midZ), mjnksVec(bladeThick, 0.14, bladeLen), 0, 0, 0)
	b.hull.addBox(mjnksVec(0, (bladeTop+bladeBot)*0.5, rudderPostZ-bladeLen+0.08), mjnksVec(bladeThick, bladeH, 0.16), 0, 0, 0)

	// Slatted lattice bars creating diamond/rectangular fenestrations.
	for i := 1; i <= 2; i++ {
		zBar := rudderPostZ - bladeLen*(float64(i)/3.0)
		b.hull.addBox(mjnksVec(0, (bladeTop+bladeBot)*0.5, zBar), mjnksVec(bladeThick*0.9, bladeH, 0.10), 0, 0, 0)
	}
	for i := 1; i <= 2; i++ {
		yBar := bladeBot + bladeH*(float64(i)/3.0)
		b.hull.addBox(mjnksVec(0, yBar, midZ), mjnksVec(bladeThick*0.9, 0.10, bladeLen), 0, 0, 0)
	}

	// Metal pintle straps securing the rudder stock to the stern transom.
	for _, frac := range []float64{0.25, 0.55, 0.85} {
		py := mjnksLerp(bladeBot, bladeTop, frac)
		b.metal.addBox(mjnksVec(0, py, rudderPostZ-0.06), mjnksVec(bladeThick*1.6, 0.08, 0.34), 0, 0, 0)
	}

	// Long wooden tiller extending forward from rudder stock over the poop deck.
	tillerLen := spec.D * 0.13
	if cfg.style == mjnksStyleRiver {
		tillerLen = spec.D * 0.15
	}
	mjnksAddCylinder(
		b.bamboo,
		mjnksVec(0, rudderTopY-0.08, rudderPostZ),
		mjnksVec(0, rudderTopY-0.04, rudderPostZ+tillerLen),
		0.055,
		6,
	)
}

// ---------------------------------------------------------------------------
// Tiered Deckhouse Cabins & Curved Tiled / Bamboo Roofs
// ---------------------------------------------------------------------------

// mjnksBuildCabinMerchant builds a two-tiered imperial deckhouse cabin with
// crimson lacquer pillars, window lattices, and sweeping curved tiled eaves.
func mjnksBuildCabinMerchant(spec mjnksHullSpec, rng *mjnksRNG, b *mjnksBuckets) {
	stAft := mjnksEvalHullStation(spec, 0.06)
	stMid := mjnksEvalHullStation(spec, 0.36)
	baseY := mjnksLerp(stAft.deckY, stMid.deckY, 0.45)

	cabW := spec.W * 0.64
	cabD := spec.D * 0.30
	cabH := math.Min(spec.H*0.16, spec.W*0.40)
	cabZ := -spec.D * 0.25

	// Lower main cabin box + timber corner pillars.
	b.deck.addBox(mjnksVec(0, baseY+cabH*0.5, cabZ), mjnksVec(cabW, cabH, cabD), 0, 0, 0)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.trim.addBox(
				mjnksVec(sx*cabW*0.5, baseY+cabH*0.5, cabZ+sz*cabD*0.5),
				mjnksVec(0.13, cabH+0.06, 0.13),
				0, 0, 0,
			)
		}
		// Side window frames with decorative crimson lattice sills.
		for _, wz := range []float64{-0.26, 0.0, 0.26} {
			b.trim.addBox(
				mjnksVec(sx*(cabW*0.5+0.03), baseY+cabH*0.58, cabZ+wz*cabD),
				mjnksVec(0.06, cabH*0.36, cabD*0.18),
				0, 0, 0,
			)
			b.metal.addBox(
				mjnksVec(sx*(cabW*0.5+0.055), baseY+cabH*0.58, cabZ+wz*cabD),
				mjnksVec(0.02, cabH*0.26, cabD*0.12),
				0, 0, 0,
			)
		}
	}
	// Front cabin entrance doorway frame.
	b.trim.addBox(mjnksVec(0, baseY+cabH*0.45, cabZ+cabD*0.5+0.03), mjnksVec(cabW*0.30, cabH*0.74, 0.07), 0, 0, 0)

	// Lower tier sweeping curved tiled roof.
	mjnksAddCurvedRoof(b.roof, b.trim, mjnksVec(0, baseY+cabH, cabZ), cabW*1.22, cabD*1.16, cabH*0.34, 0.18, true)

	// Upper stern imperial pavilion tier.
	upW := cabW * 0.72
	upD := cabD * 0.56
	upH := cabH * 0.72
	upZ := cabZ - cabD*0.16
	upBaseY := baseY + cabH + cabH*0.16

	b.deck.addBox(mjnksVec(0, upBaseY+upH*0.5, upZ), mjnksVec(upW, upH, upD), 0, 0, 0)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.trim.addBox(
				mjnksVec(sx*upW*0.5, upBaseY+upH*0.5, upZ+sz*upD*0.5),
				mjnksVec(0.11, upH+0.04, 0.11),
				0, 0, 0,
			)
		}
	}
	mjnksAddCurvedRoof(b.roof, b.trim, mjnksVec(0, upBaseY+upH, upZ), upW*1.28, upD*1.22, upH*0.44, 0.24, true)
	_ = rng
}

// mjnksBuildCabinRiver builds a low-draft arched woven bamboo-mat cargo canopy
// with exposed bamboo arch ribs and a compact aft living shelter.
func mjnksBuildCabinRiver(spec mjnksHullSpec, rng *mjnksRNG, b *mjnksBuckets) {
	stMid := mjnksEvalHullStation(spec, 0.44)
	baseY := stMid.deckY
	canopyW := spec.W * 0.72
	canopyD := spec.D * 0.36
	canopyH := math.Min(spec.H*0.14, spec.W*0.38)
	canopyZ := -spec.D * 0.08

	// Arched barrel-vault bamboo canopy shell.
	const nArc = 12
	const nLen = 8
	thick := 0.06
	ringsOut := make([][]mjnksVec3, nLen+1)
	ringsIn := make([][]mjnksVec3, nLen+1)
	for iz := 0; iz <= nLen; iz++ {
		fz := float64(iz)/float64(nLen) - 0.5
		z := canopyZ + fz*canopyD
		st := mjnksEvalHullStation(spec, (z/spec.D)+0.5)
		yFloor := st.deckY
		ringsOut[iz] = make([]mjnksVec3, nArc+1)
		ringsIn[iz] = make([]mjnksVec3, nArc+1)
		for ia := 0; ia <= nArc; ia++ {
			ang := math.Pi * float64(ia) / float64(nArc) // 0 (+X) to pi (-X)
			cx := math.Cos(ang) * (canopyW * 0.5)
			cy := math.Sin(ang) * canopyH
			nx := math.Cos(ang)
			ny := math.Sin(ang)
			ringsOut[iz][ia] = mjnksVec(cx+nx*thick, yFloor+cy+ny*thick, z)
			ringsIn[iz][ia] = mjnksVec(cx, yFloor+cy, z)
		}
	}

	for iz := 0; iz < nLen; iz++ {
		v0 := float64(iz) / float64(nLen)
		v1 := float64(iz+1) / float64(nLen)
		for ia := 0; ia < nArc; ia++ {
			u0 := float64(ia) / float64(nArc)
			u1 := float64(ia+1) / float64(nArc)
			// Outer canopy surface.
			b.roof.addQuad(
				ringsOut[iz][ia], ringsOut[iz][ia+1], ringsOut[iz+1][ia+1], ringsOut[iz+1][ia],
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1},
			)
			// Inner canopy surface.
			b.roof.addQuad(
				ringsIn[iz][ia+1], ringsIn[iz][ia], ringsIn[iz+1][ia], ringsIn[iz+1][ia+1],
				[2]float64{u1, v0}, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1},
			)
		}
	}
	// Front and rear canopy arch rim caps.
	for ia := 0; ia < nArc; ia++ {
		b.bamboo.addQuad(
			ringsOut[0][ia], ringsIn[0][ia], ringsIn[0][ia+1], ringsOut[0][ia+1],
			[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1},
		)
		b.bamboo.addQuad(
			ringsIn[nLen][ia], ringsOut[nLen][ia], ringsOut[nLen][ia+1], ringsIn[nLen][ia+1],
			[2]float64{0, 0}, [2]float64{1, 0}, [2]float64{1, 1}, [2]float64{0, 1},
		)
	}

	// External curved bamboo arch ribs along the canopy.
	for iz := 0; iz <= nLen; iz += 2 {
		mjnksAddTubePath(b.bamboo, ringsOut[iz], 0.045, 0.045, 6)
	}

	// Compact aft helmsman timber shelter behind the canopy.
	aftZ := canopyZ - canopyD*0.5 - spec.D*0.09
	aftW := spec.W * 0.52
	aftD := spec.D * 0.14
	aftH := canopyH * 0.85
	stAft := mjnksEvalHullStation(spec, (aftZ/spec.D)+0.5)
	b.deck.addBox(mjnksVec(0, stAft.deckY+aftH*0.5, aftZ), mjnksVec(aftW, aftH, aftD), 0, 0, 0)
	mjnksAddCurvedRoof(b.roof, b.bamboo, mjnksVec(0, stAft.deckY+aftH, aftZ), aftW*1.18, aftD*1.18, aftH*0.30, 0.10, false)
	_ = baseY
	_ = rng
}

// mjnksBuildCabinWar builds an armored dark-timber stern war-castle deckhouse
// with iron corner reinforcement, gun slits, and crenellated roof parapets.
func mjnksBuildCabinWar(spec mjnksHullSpec, rng *mjnksRNG, b *mjnksBuckets) {
	stAft := mjnksEvalHullStation(spec, 0.08)
	stMid := mjnksEvalHullStation(spec, 0.34)
	baseY := mjnksLerp(stAft.deckY, stMid.deckY, 0.45)

	cabW := spec.W * 0.70
	cabD := spec.D * 0.28
	cabH := math.Min(spec.H*0.17, spec.W*0.42)
	cabZ := -spec.D * 0.26

	// Heavy armored timber war-castle block.
	b.hull.addBox(mjnksVec(0, baseY+cabH*0.5, cabZ), mjnksVec(cabW, cabH, cabD), 0, 0, 0)

	// Corner armor plates & iron banding.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.metal.addBox(
				mjnksVec(sx*cabW*0.5, baseY+cabH*0.5, cabZ+sz*cabD*0.5),
				mjnksVec(0.16, cabH+0.06, 0.16),
				0, 0, 0,
			)
		}
		// Narrow reinforced arrow/gun slits along sides.
		for _, wz := range []float64{-0.28, 0.0, 0.28} {
			b.trim.addBox(
				mjnksVec(sx*(cabW*0.5+0.03), baseY+cabH*0.62, cabZ+wz*cabD),
				mjnksVec(0.06, cabH*0.20, cabD*0.16),
				0, 0, 0,
			)
		}
	}

	// Heavy dark-slate curved roof over war castle.
	mjnksAddCurvedRoof(b.roof, b.trim, mjnksVec(0, baseY+cabH, cabZ), cabW*1.16, cabD*1.14, cabH*0.32, 0.14, true)

	// Raised upper watch-bridge turret on aft roof.
	upW := cabW * 0.64
	upD := cabD * 0.46
	upH := cabH * 0.56
	upZ := cabZ - cabD*0.18
	upBaseY := baseY + cabH + cabH*0.14
	b.hull.addBox(mjnksVec(0, upBaseY+upH*0.5, upZ), mjnksVec(upW, upH, upD), 0, 0, 0)
	mjnksAddCurvedRoof(b.roof, b.metal, mjnksVec(0, upBaseY+upH, upZ), upW*1.18, upD*1.16, upH*0.36, 0.12, true)
	_ = rng
}

// mjnksAddCurvedRoof builds an East-Asian curved hip-and-gable roof with
// upturned eaves, ridge pole, and optional tile ribs.
func mjnksAddCurvedRoof(roofSub, trimSub *mjnksSubmesh, baseCenter mjnksVec3, w, d, h, eaveCurl float64, tiledRibs bool) {
	const nx = 10
	const nz = 8
	grid := make([][]mjnksVec3, nz+1)
	for iz := 0; iz <= nz; iz++ {
		vz := float64(iz)/float64(nz) - 0.5 // -0.5..0.5
		z := baseCenter.z + vz*d
		// Slight gable sweep along Z at the very ends.
		zCurl := eaveCurl * h * math.Pow(math.Abs(vz)*2.0, 2.4)
		grid[iz] = make([]mjnksVec3, nx+1)
		for ix := 0; ix <= nx; ix++ {
			vx := float64(ix)/float64(nx) - 0.5 // -0.5..0.5
			x := baseCenter.x + vx*w
			ax := math.Abs(vx) * 2.0 // 0 at ridge, 1 at eave
			// Concave pagoda slope: steep near ridge, flaring upward at eaves.
			ySlope := h * math.Pow(1.0-ax, 1.55)
			yCurl := eaveCurl * h * math.Pow(ax, 3.0)
			grid[iz][ix] = mjnksVec(x, baseCenter.y+ySlope+yCurl+zCurl, z)
		}
	}

	thick := 0.08
	for iz := 0; iz < nz; iz++ {
		v0 := float64(iz) / float64(nz)
		v1 := float64(iz+1) / float64(nz)
		for ix := 0; ix < nx; ix++ {
			u0 := float64(ix) / float64(nx)
			u1 := float64(ix+1) / float64(nx)
			p00, p10 := grid[iz][ix], grid[iz][ix+1]
			p11, p01 := grid[iz+1][ix+1], grid[iz+1][ix]
			// Top surface.
			roofSub.addQuad(p00, p01, p11, p10, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
			// Underside soffit.
			off := mjnksVec(0, -thick, 0)
			roofSub.addQuad(p00.add(off), p01.add(off), p11.add(off), p10.add(off), [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}

	// Decorative ridge pole & upturned corner eaves trim.
	ridgeY := baseCenter.y + h + 0.05
	trimSub.addBox(mjnksVec(baseCenter.x, ridgeY, baseCenter.z), mjnksVec(0.14, 0.14, d*1.04), 0, 0, 0)
	if tiledRibs {
		for iz := 1; iz < nz; iz += 2 {
			mjnksAddTubePath(trimSub, grid[iz], 0.032, 0.032, 5)
		}
	}
}

// ---------------------------------------------------------------------------
// Unstayed Masts & Iconic Bamboo-Battened Lug Sails
// ---------------------------------------------------------------------------

type mjnksMastSpec struct {
	zFrac      float64 // longitudinal position u in [0, 1]
	heightFrac float64 // fraction of spec.H
	sailWidth  float64 // width relative to spec.D
	rakeRad    float64 // forward/aft tilt around X
	battenN    int     // number of horizontal bamboo battens
	crowsNest  bool    // war-junk fighting top
}

func mjnksBuildMastsAndSails(cfg mjnksNormalizedOpts, spec mjnksHullSpec, rng *mjnksRNG, b *mjnksBuckets) {
	var masts []mjnksMastSpec
	switch cfg.style {
	case mjnksStyleRiver:
		masts = []mjnksMastSpec{
			{zFrac: 0.74, heightFrac: 0.68, sailWidth: 0.24, rakeRad: 0.06, battenN: 6},
			{zFrac: 0.44, heightFrac: 0.96, sailWidth: 0.30, rakeRad: 0.01, battenN: 7},
		}
	case mjnksStyleWar:
		masts = []mjnksMastSpec{
			{zFrac: 0.78, heightFrac: 0.74, sailWidth: 0.24, rakeRad: 0.08, battenN: 7, crowsNest: true},
			{zFrac: 0.50, heightFrac: 0.98, sailWidth: 0.32, rakeRad: 0.01, battenN: 9, crowsNest: true},
			{zFrac: 0.16, heightFrac: 0.62, sailWidth: 0.19, rakeRad: -0.05, battenN: 6},
		}
	default: // merchant
		masts = []mjnksMastSpec{
			{zFrac: 0.78, heightFrac: 0.72, sailWidth: 0.24, rakeRad: 0.07, battenN: 7},
			{zFrac: 0.48, heightFrac: 0.98, sailWidth: 0.32, rakeRad: 0.01, battenN: 8},
			{zFrac: 0.15, heightFrac: 0.64, sailWidth: 0.20, rakeRad: -0.04, battenN: 6},
		}
	}

	windYaw := rng.rangeF(-0.14, 0.14) // subtle deterministic wind angle

	for idx, m := range masts {
		st := mjnksEvalHullStation(spec, m.zFrac)
		baseY := st.deckY - 0.10
		topY := spec.H * m.heightFrac
		mastH := math.Max(1.5, topY-baseY)

		basePos := mjnksVec(0, baseY, st.z)
		topPos := mjnksVec(0, baseY+mastH*math.Cos(m.rakeRad), st.z+mastH*math.Sin(m.rakeRad))
		rBot := math.Max(0.11, spec.W*0.036)
		rTop := rBot * 0.44

		// Tapered unstayed wooden mast + deck mast-collar partner.
		mjnksAddFrustum(b.bamboo, basePos, topPos, rBot, rTop, 10)
		mjnksAddCylinder(b.trim, mjnksVec(0, st.deckY, st.z), mjnksVec(0, st.deckY+0.26, st.z), rBot*1.55, 10)

		// Optional fighting top / crow's nest on war junks.
		if m.crowsNest {
			nestPos := basePos.lerp(topPos, 0.78)
			nestR := math.Max(0.36, spec.W*0.11)
			mjnksAddFrustum(b.hull, nestPos.add(mjnksVec(0, -0.18, 0)), nestPos.add(mjnksVec(0, 0.22, 0)), nestR*0.80, nestR, 10)
			mjnksAddCylinder(b.metal, nestPos.add(mjnksVec(0, 0.18, 0)), nestPos.add(mjnksVec(0, 0.25, 0)), nestR*1.04, 10)
		}

		// Iconic fan-shaped lug sail with full-length horizontal bamboo battens.
		sailW := spec.D * m.sailWidth
		mjnksAddLugSail(b, basePos, topPos, sailW, cfg.sail, windYaw, m.battenN, rBot, idx, rng)

		// Masthead streamer / pennant fluttering in the wind.
		pennantLen := math.Max(0.85, spec.D*0.10)
		pennantH := math.Max(0.16, spec.H*0.024)
		mjnksAddFlutterBanner(b.banner, topPos.add(mjnksVec(0, -0.06, 0)), mjnksVec(math.Sin(windYaw), 0, -math.Cos(windYaw)), pennantLen, pennantH, rng.rangeF(0, 2*math.Pi))
	}
}

// mjnksAddLugSail builds a balanced East-Asian junk lug sail with full-length
// horizontal bamboo battens, top angled gaff yard, bottom boom, scalloped billow,
// and running rigging sheets.
func mjnksAddLugSail(
	b *mjnksBuckets,
	mastBase, mastTop mjnksVec3,
	sailWidth, deploy, windYaw float64,
	battenN int,
	mastR float64,
	mastIdx int,
	rng *mjnksRNG,
) {
	mastDir := mastTop.sub(mastBase).norm()
	mastLen := mastTop.sub(mastBase).len()

	// Boom sits at ~22% up the mast; full head hoists to ~92% up the mast.
	boomFrac := 0.22
	if mastIdx == 2 {
		boomFrac = 0.28 // mizzen clears aft cabin roof
	}
	maxHoist := mastLen * (0.92 - boomFrac)
	hoist := maxHoist * mjnksLerp(0.10, 1.0, deploy)

	// Sail orientation: spans mostly along Z (fore-aft) with slight wind yaw,
	// mounted on the starboard side of the mast (+X offset) as on real junks.
	chordDir := mjnksVec(math.Sin(windYaw), 0, -math.Cos(windYaw)).norm()
	billowDir := mjnksVec(math.Cos(windYaw), 0, math.Sin(windYaw)).norm()
	sideOffset := billowDir.mul(mastR * 1.45)

	boomAnchor := mastBase.add(mastDir.mul(mastLen * boomFrac)).add(sideOffset)
	headTilt := 0.26 * deploy // angled upward junk gaff yard toward aft leech
	billowAmp := sailWidth * (0.14*deploy + 0.02)
	phaseJitter := rng.rangeF(-0.3, 0.3)

	// Balanced lug: ~28% of sail extends forward of mast (luff), ~72% aft (leech).
	luffFrac := -0.28
	leechFrac := 0.72

	// Helper returning a 3D point on the lug sail surface for (u in [0..1] chord, v in [0..1] vertical).
	sailPoint := func(u, v float64) mjnksVec3 {
		// Fan-shaped junk silhouette: slightly narrower at bottom boom, wider & swept at upper gaff.
		widthScale := mjnksLerp(0.82, 1.08, v)
		chordOffset := mjnksLerp(luffFrac, leechFrac, u) * sailWidth * widthScale
		// Vertical position includes upward gaff angle along u.
		yRise := v*hoist + v*u*sailWidth*headTilt
		// Smooth wind billow along chord + subtle horizontal scallop between bamboo battens.
		chordBell := math.Sin(u * math.Pi)
		vertBell := math.Sin(v * math.Pi)
		battenScallop := math.Abs(math.Sin(v * float64(battenN) * math.Pi))
		billow := billowAmp * chordBell * (0.28 + 0.72*vertBell) * (0.78 + 0.22*battenScallop + 0.04*math.Sin(u*math.Pi*2+phaseJitter))

		return boomAnchor.
			add(chordDir.mul(chordOffset)).
			add(mastDir.mul(yRise)).
			add(billowDir.mul(billow))
	}

	// Build double-sided curved sail cloth grid (front + back separated by thin cloth thickness).
	const nu = 10
	nv := battenN * 2
	clothHalfT := 0.012
	front := make([][]mjnksVec3, nv+1)
	back := make([][]mjnksVec3, nv+1)
	for iv := 0; iv <= nv; iv++ {
		v := float64(iv) / float64(nv)
		front[iv] = make([]mjnksVec3, nu+1)
		back[iv] = make([]mjnksVec3, nu+1)
		for iu := 0; iu <= nu; iu++ {
			u := float64(iu) / float64(nu)
			p := sailPoint(u, v)
			front[iv][iu] = p.add(billowDir.mul(clothHalfT))
			back[iv][iu] = p.sub(billowDir.mul(clothHalfT))
		}
	}

	for iv := 0; iv < nv; iv++ {
		v0 := float64(iv) / float64(nv)
		v1 := float64(iv+1) / float64(nv)
		for iu := 0; iu < nu; iu++ {
			u0 := float64(iu) / float64(nu)
			u1 := float64(iu+1) / float64(nu)
			b.sail.addQuad(
				front[iv][iu], front[iv][iu+1], front[iv+1][iu+1], front[iv+1][iu],
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1},
			)
			b.sail.addQuad(
				back[iv][iu+1], back[iv][iu], back[iv+1][iu], back[iv+1][iu+1],
				[2]float64{u1, v0}, [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1},
			)
		}
	}

	// Full-length horizontal bamboo battens spanning the entire sail face + boom & gaff yard.
	battenR := math.Max(0.024, mastR*0.24)
	for ib := 0; ib <= battenN; ib++ {
		v := float64(ib) / float64(battenN)
		r := battenR
		if ib == 0 || ib == battenN {
			r = battenR * 1.55 // heavier bottom boom and top gaff yard
		}
		pts := make([]mjnksVec3, nu+1)
		for iu := 0; iu <= nu; iu++ {
			u := float64(iu) / float64(nu)
			pts[iu] = sailPoint(u, v)
		}
		mjnksAddTubePath(b.bamboo, pts, r, r, 6)
	}

	// Running rigging: halyard from masthead to gaff yard + leech sheet bridle down to deck.
	gaffMid := sailPoint(0.45, 1.0)
	mjnksAddCylinder(b.cargo, mastTop.add(mjnksVec(0, -0.15, 0)), gaffMid, 0.022, 5)

	leechTop := sailPoint(1.0, 0.80)
	leechMid := sailPoint(1.0, 0.45)
	leechBot := sailPoint(1.0, 0.0)
	deckCleat := mjnksVec(mastBase.x+billowDir.x*0.9, mastBase.y+0.25, mastBase.z-sailWidth*0.68)
	mjnksAddCylinder(b.cargo, leechTop, deckCleat, 0.018, 5)
	mjnksAddCylinder(b.cargo, leechMid, deckCleat, 0.018, 5)
	mjnksAddCylinder(b.cargo, leechBot, deckCleat, 0.022, 5)
}

// ---------------------------------------------------------------------------
// Hanging Red Paper / Silk Stern & Cabin Lanterns
// ---------------------------------------------------------------------------

func mjnksBuildLanterns(cfg mjnksNormalizedOpts, spec mjnksHullSpec, b *mjnksBuckets, lanternSub *mjnksSubmesh) {
	stStern := mjnksEvalHullStation(spec, 0.0)
	stBow := mjnksEvalHullStation(spec, 0.96)
	galW := stStern.halfTop * 2.14
	galDepth := spec.D * 0.065
	if cfg.style == mjnksStyleRiver {
		galDepth = spec.D * 0.035
	}
	railH := spec.hullH * 0.32
	if cfg.style == mjnksStyleRiver {
		railH = spec.hullH * 0.22
	}
	lanternScale := math.Max(0.16, spec.W*0.048)

	// Pair of stern gallery lanterns on curved overhanging poles.
	for _, side := range []float64{-1, 1} {
		poleBase := mjnksVec(side*(galW*0.46), stStern.deckY+railH+0.10, stStern.z-galDepth+0.06)
		poleTip := poleBase.add(mjnksVec(side*0.36, 0.56, -0.34))
		mjnksAddCylinder(b.metal, poleBase, poleTip, 0.025, 6)
		mjnksAddLantern(b, lanternSub, poleTip, lanternScale)
	}

	switch cfg.style {
	case mjnksStyleMerchant:
		// Two upper cabin eave lanterns + two midship rail lanterns.
		cabW := spec.W * 0.64
		cabD := spec.D * 0.30
		cabH := math.Min(spec.H*0.16, spec.W*0.40)
		cabZ := -spec.D * 0.25
		stMid := mjnksEvalHullStation(spec, 0.36)
		baseY := mjnksLerp(stStern.deckY, stMid.deckY, 0.45)
		for _, side := range []float64{-1, 1} {
			eaveHook := mjnksVec(side*cabW*0.58, baseY+cabH+0.04, cabZ+cabD*0.54)
			mjnksAddLantern(b, lanternSub, eaveHook, lanternScale*0.92)
		}
		// Bow lantern on short curved prow post.
		bowHook := mjnksVec(0, stBow.railY+0.88, stBow.z+0.26)
		mjnksAddCylinder(b.metal, mjnksVec(0, stBow.railY, stBow.z), bowHook, 0.028, 6)
		mjnksAddLantern(b, lanternSub, bowHook, lanternScale*0.95)
	case mjnksStyleRiver:
		// Bow pole lantern for navigating river fog.
		bowHook := mjnksVec(0, stBow.railY+0.78, stBow.z+0.22)
		mjnksAddCylinder(b.bamboo, mjnksVec(0, stBow.railY, stBow.z), bowHook, 0.028, 6)
		mjnksAddLantern(b, lanternSub, bowHook, lanternScale*0.88)
	case mjnksStyleWar:
		// Two stern war-castle roof eave lanterns.
		cabW := spec.W * 0.70
		cabD := spec.D * 0.28
		cabH := math.Min(spec.H*0.17, spec.W*0.42)
		cabZ := -spec.D * 0.26
		stMid := mjnksEvalHullStation(spec, 0.34)
		baseY := mjnksLerp(stStern.deckY, stMid.deckY, 0.45)
		for _, side := range []float64{-1, 1} {
			eaveHook := mjnksVec(side*cabW*0.56, baseY+cabH+0.04, cabZ+cabD*0.52)
			mjnksAddLantern(b, lanternSub, eaveHook, lanternScale*0.95)
		}
	}
}

func mjnksAddLantern(b *mjnksBuckets, globeSub *mjnksSubmesh, hookPos mjnksVec3, radius float64) {
	cordLen := radius * 0.85
	globeCenter := hookPos.add(mjnksVec(0, -(cordLen + radius*1.12), 0))
	// Suspension cord.
	mjnksAddCylinder(b.metal, hookPos, globeCenter.add(mjnksVec(0, radius*1.12, 0)), radius*0.08, 5)
	// Top & bottom lacquer/metal caps.
	mjnksAddCylinder(b.trim, globeCenter.add(mjnksVec(0, radius*0.96, 0)), globeCenter.add(mjnksVec(0, radius*1.16, 0)), radius*0.54, 8)
	mjnksAddCylinder(b.trim, globeCenter.add(mjnksVec(0, -radius*1.16, 0)), globeCenter.add(mjnksVec(0, -radius*0.96, 0)), radius*0.50, 8)
	// Ribbed paper/silk globe.
	mjnksAddEllipsoid(globeSub, globeCenter, mjnksVec(radius, radius*1.08, radius), 8, 10)
	// Hanging crimson silk tassel below.
	tasselTop := globeCenter.add(mjnksVec(0, -radius*1.16, 0))
	tasselBot := tasselTop.add(mjnksVec(0, -radius*1.15, 0))
	mjnksAddFrustum(b.banner, tasselTop, tasselBot, radius*0.12, radius*0.24, 6)
}

// ---------------------------------------------------------------------------
// Deck Cargo, Coiled Hawsers, Anchor & Style-Specific Details
// ---------------------------------------------------------------------------

func mjnksBuildDeckDetails(cfg mjnksNormalizedOpts, spec mjnksHullSpec, rng *mjnksRNG, b *mjnksBuckets) {
	// 1. Anchor windlass & bow anchor on the foredeck.
	stFore := mjnksEvalHullStation(spec, 0.86)
	windlassW := stFore.halfTop * 0.95
	windlassY := stFore.deckY + 0.44
	// Windlass drum & twin stanchions.
	mjnksAddCylinder(b.hull, mjnksVec(-windlassW*0.5, windlassY, stFore.z), mjnksVec(windlassW*0.5, windlassY, stFore.z), 0.14, 10)
	for _, side := range []float64{-1, 1} {
		b.hull.addBox(mjnksVec(side*windlassW*0.52, stFore.deckY+0.26, stFore.z), mjnksVec(0.14, 0.52, 0.22), 0, 0, 0)
		b.metal.addBox(mjnksVec(side*windlassW*0.52, windlassY, stFore.z), mjnksVec(0.18, 0.16, 0.16), 0, 0, 0)
	}

	// Traditional East-Asian anchor stowed on starboard bow rail.
	stAnch := mjnksEvalHullStation(spec, 0.88)
	anchPos := mjnksVec(stAnch.halfTop*0.92, stAnch.railY-0.12, stAnch.z)
	mjnksAddCylinder(b.metal, anchPos.add(mjnksVec(0, 0.45, 0)), anchPos.add(mjnksVec(0, -0.55, 0)), 0.045, 6)
	mjnksAddCylinder(b.hull, anchPos.add(mjnksVec(0, 0.34, -0.34)), anchPos.add(mjnksVec(0, 0.34, 0.34)), 0.055, 6)
	mjnksAddTubePath(b.metal, []mjnksVec3{
		anchPos.add(mjnksVec(0, -0.32, -0.34)),
		anchPos.add(mjnksVec(0, -0.56, 0)),
		anchPos.add(mjnksVec(0, -0.32, 0.34)),
	}, 0.045, 0.032, 6)

	// 2. Coiled hawsers on foredeck and waist deck.
	for _, u := range []float64{0.82, 0.62} {
		st := mjnksEvalHullStation(spec, u)
		side := 1.0
		if u > 0.7 {
			side = -1.0
		}
		cx := side * st.halfTop * rng.rangeF(0.42, 0.58)
		cz := st.z + rng.rangeF(-0.22, 0.22)
		mjnksAddCoiledHawser(b.cargo, mjnksVec(cx, st.deckY+0.04, cz), math.Max(0.24, spec.W*0.075), 3)
	}

	// 3. Cargo barrels & crates on midship deck.
	stCargo := mjnksEvalHullStation(spec, 0.64)
	barrelR := math.Max(0.18, spec.W*0.048)
	barrelH := barrelR * 2.55
	for i := 0; i < 3; i++ {
		bx := -stCargo.halfTop*0.58 + float64(i)*barrelR*2.15 + rng.rangeF(-0.04, 0.04)
		bz := stCargo.z + rng.rangeF(-0.35, 0.35)
		mjnksAddBarrel(b.cargo, b.metal, mjnksVec(bx, stCargo.deckY, bz), barrelR, barrelH)
	}
	// Timber supply crates on opposite side.
	crateS := math.Max(0.36, spec.W*0.11)
	crateYaw := rng.rangeF(-0.22, 0.22)
	b.cargo.addBox(
		mjnksVec(stCargo.halfTop*0.48, stCargo.deckY+crateS*0.5, stCargo.z-0.25),
		mjnksVec(crateS*1.15, crateS, crateS),
		0, crateYaw, 0,
	)
	b.cargo.addBox(
		mjnksVec(stCargo.halfTop*0.46, stCargo.deckY+crateS*1.42, stCargo.z-0.22),
		mjnksVec(crateS*0.86, crateS*0.84, crateS*0.84),
		0, crateYaw+0.25, 0,
	)

	// 4. Style-specific fittings.
	switch cfg.style {
	case mjnksStyleMerchant:
		// Additional lacquered imperial trade chests forward of the cabin.
		stChest := mjnksEvalHullStation(spec, 0.56)
		for _, side := range []float64{-1, 1} {
			cx := side * stChest.halfTop * 0.52
			cz := stChest.z + rng.rangeF(-0.20, 0.20)
			b.trim.addBox(mjnksVec(cx, stChest.deckY+0.28, cz), mjnksVec(0.72, 0.54, 0.52), 0, rng.rangeF(-0.12, 0.12), 0)
			b.metal.addBox(mjnksVec(cx, stChest.deckY+0.32, cz), mjnksVec(0.76, 0.08, 0.56), 0, 0, 0)
		}
	case mjnksStyleRiver:
		// Woven wicker cargo baskets along the midship rail & foredeck.
		for i, u := range []float64{0.68, 0.64, 0.58, 0.54} {
			st := mjnksEvalHullStation(spec, u)
			side := -1.0
			if i%2 == 1 {
				side = 1.0
			}
			bx := side * st.halfTop * rng.rangeF(0.45, 0.66)
			bz := st.z + rng.rangeF(-0.18, 0.18)
			mjnksAddWickerBasket(b.cargo, b.bamboo, mjnksVec(bx, st.deckY, bz), math.Max(0.22, spec.W*0.065), math.Max(0.32, spec.W*0.095))
		}
		// Sweeping sculling oar (yuloh) pivoted off the port stern quarter.
		mjnksAddScullingOar(b, spec)
	case mjnksStyleWar:
		// Bronze swivel guns along port and starboard gunwales (3 per side = 6 total).
		for _, u := range []float64{0.42, 0.58, 0.72} {
			st := mjnksEvalHullStation(spec, u)
			for _, side := range []float64{-1, 1} {
				gunPos := mjnksVec(side*(st.halfTop-st.bulwarkT*0.5), st.railY, st.z)
				mjnksAddSwivelGun(b.metal, gunPos, side, rng.rangeF(-0.12, 0.12))
			}
		}
		// Armored bulwark shields along waist rail.
		for _, u := range []float64{0.46, 0.52, 0.64, 0.68} {
			st := mjnksEvalHullStation(spec, u)
			for _, side := range []float64{-1, 1} {
				b.trim.addBox(
					mjnksVec(side*(st.halfTop+0.05), st.railY+0.12, st.z),
					mjnksVec(0.07, 0.52, 0.62),
					0, 0, 0,
				)
				b.metal.addBox(
					mjnksVec(side*(st.halfTop+0.09), st.railY+0.12, st.z),
					mjnksVec(0.03, 0.22, 0.22),
					0, 0, 0,
				)
			}
		}
		// Tall crimson war banners mounted on angled stern-quarter flagpoles.
		stBanner := mjnksEvalHullStation(spec, 0.05)
		for _, side := range []float64{-1, 1} {
			poleBase := mjnksVec(side*stBanner.halfTop*0.86, stBanner.railY, stBanner.z+0.25)
			poleTop := poleBase.add(mjnksVec(side*0.42, spec.H*0.24, -0.75))
			mjnksAddCylinder(b.bamboo, poleBase, poleTop, 0.042, 6)
			mjnksAddFlutterBanner(b.banner, poleTop.add(mjnksVec(0, -0.14, 0)), mjnksVec(side*0.15, -0.12, -1.0).norm(), spec.D*0.14, spec.H*0.055, rng.rangeF(0, 2*math.Pi))
		}
	}
}

func mjnksAddSwivelGun(metal *mjnksSubmesh, railPos mjnksVec3, side, yawJitter float64) {
	// Forked swivel stanchion post.
	pivot := railPos.add(mjnksVec(0, 0.28, 0))
	mjnksAddCylinder(metal, railPos, pivot, 0.042, 6)

	// Tapered bronze barrel pointing outboard (with subtle deterministic yaw).
	dir := mjnksVec(side*math.Cos(yawJitter), 0.08, math.Sin(yawJitter)).norm()
	breech := pivot.sub(dir.mul(0.28))
	muzzle := pivot.add(dir.mul(0.68))
	mjnksAddFrustum(metal, breech, muzzle, 0.085, 0.056, 8)
	// Muzzle ring & cascabel knob.
	mjnksAddCylinder(metal, muzzle.sub(dir.mul(0.06)), muzzle, 0.072, 8)
	mjnksAddEllipsoid(metal, breech.sub(dir.mul(0.06)), mjnksVec(0.055, 0.055, 0.055), 6, 8)
}

func mjnksAddScullingOar(b *mjnksBuckets, spec mjnksHullSpec) {
	st := mjnksEvalHullStation(spec, 0.03)
	pivot := mjnksVec(-st.halfTop*0.62, st.railY+0.06, st.z-0.06)
	handle := pivot.add(mjnksVec(0.32, 0.36, spec.D*0.12))
	bladeEnd := pivot.add(mjnksVec(-0.55, -st.railY*0.72, -spec.D*0.24))

	// Pivot pin & bent yuloh loom shaft.
	mjnksAddCylinder(b.metal, pivot.add(mjnksVec(0, -0.14, 0)), pivot.add(mjnksVec(0, 0.14, 0)), 0.04, 6)
	mjnksAddTubePath(b.bamboo, []mjnksVec3{handle, pivot, bladeEnd}, 0.048, 0.042, 6)

	// Broad flat sculling blade at the submerged aft end.
	bladeMid := pivot.lerp(bladeEnd, 0.78)
	bladeDir := bladeEnd.sub(pivot).norm()
	bladeLen := bladeEnd.sub(pivot).len() * 0.42
	pitch := math.Asin(mjnksClamp(-bladeDir.y, -1, 1))
	yaw := math.Atan2(bladeDir.x, bladeDir.z)
	b.hull.addBox(bladeMid, mjnksVec(0.28, 0.045, bladeLen), pitch, yaw, 0)
}

func mjnksAddBarrel(wood, metal *mjnksSubmesh, basePos mjnksVec3, radius, height float64) {
	const segs = 10
	const stacks = 5
	rings := make([][]mjnksVec3, stacks+1)
	for i := 0; i <= stacks; i++ {
		t := float64(i) / float64(stacks)
		r := radius * (0.86 + 0.18*math.Sin(t*math.Pi))
		y := basePos.y + t*height
		ring := make([]mjnksVec3, segs)
		for j := 0; j < segs; j++ {
			ang := float64(j) / float64(segs) * 2 * math.Pi
			ring[j] = mjnksVec(basePos.x+math.Cos(ang)*r, y, basePos.z+math.Sin(ang)*r)
		}
		rings[i] = ring
	}
	for i := 0; i < stacks; i++ {
		v0 := float64(i) / float64(stacks)
		v1 := float64(i+1) / float64(stacks)
		for j := 0; j < segs; j++ {
			jn := (j + 1) % segs
			u0 := float64(j) / float64(segs)
			u1 := float64(j+1) / float64(segs)
			wood.addQuad(rings[i][j], rings[i+1][j], rings[i+1][jn], rings[i][jn], [2]float64{u0, v0}, [2]float64{u0, v1}, [2]float64{u1, v1}, [2]float64{u1, v0})
		}
	}
	topC := basePos.add(mjnksVec(0, height, 0))
	for j := 0; j < segs; j++ {
		jn := (j + 1) % segs
		wood.addTri(basePos, rings[0][jn], rings[0][j], [2]float64{0.5, 0.5}, [2]float64{1, 0}, [2]float64{0, 0})
		wood.addTri(topC, rings[stacks][jn], rings[stacks][j], [2]float64{0.5, 0.5}, [2]float64{1, 1}, [2]float64{0, 1})
	}
	// Two iron hoops around barrel belly.
	for _, frac := range []float64{0.22, 0.78} {
		y := basePos.y + frac*height
		mjnksAddCylinder(metal, mjnksVec(basePos.x, y-0.02, basePos.z), mjnksVec(basePos.x, y+0.02, basePos.z), radius*1.04, segs)
	}
}

func mjnksAddWickerBasket(wicker, bamboo *mjnksSubmesh, basePos mjnksVec3, radius, height float64) {
	topPos := basePos.add(mjnksVec(0, height, 0))
	mjnksAddFrustum(wicker, basePos, topPos, radius*0.76, radius, 10)
	// Woven bamboo rim collar.
	mjnksAddCylinder(bamboo, topPos.add(mjnksVec(0, -0.04, 0)), topPos.add(mjnksVec(0, 0.03, 0)), radius*1.06, 10)
}

func mjnksAddCoiledHawser(rope *mjnksSubmesh, center mjnksVec3, outerR float64, turns int) {
	const ptsPerTurn = 14
	total := turns * ptsPerTurn
	pts := make([]mjnksVec3, total)
	ropeR := outerR * 0.14
	for i := 0; i < total; i++ {
		t := float64(i) / float64(total-1)
		ang := t * float64(turns) * 2 * math.Pi
		r := mjnksLerp(outerR*0.28, outerR, t)
		y := center.y + ropeR*0.75 + ropeR*0.4*math.Sin(t*math.Pi)
		pts[i] = mjnksVec(center.x+math.Cos(ang)*r, y, center.z+math.Sin(ang)*r)
	}
	mjnksAddTubePath(rope, pts, ropeR, ropeR, 6)
}

func mjnksAddFlutterBanner(sub *mjnksSubmesh, startPos, dir mjnksVec3, length, height, phase float64) {
	dir = dir.norm()
	up := mjnksVec(0, 1, 0)
	side := dir.cross(up)
	if side.len() < 1e-5 {
		side = mjnksVec(1, 0, 0)
	} else {
		side = side.norm()
	}
	const segs = 8
	topPts := make([]mjnksVec3, segs+1)
	botPts := make([]mjnksVec3, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		wave := side.mul(math.Sin(u*math.Pi*2.5+phase) * length * 0.08 * u)
		h := height * (1.0 - 0.55*u) // tapers toward pennant tip
		p := startPos.add(dir.mul(u * length)).add(wave)
		topPts[i] = p.add(up.mul(h * 0.5))
		botPts[i] = p.sub(up.mul(h * 0.5))
	}
	thick := side.mul(0.01)
	for i := 0; i < segs; i++ {
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		sub.addQuad(topPts[i].add(thick), botPts[i].add(thick), botPts[i+1].add(thick), topPts[i+1].add(thick),
			[2]float64{u0, 1}, [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1})
		sub.addQuad(botPts[i].sub(thick), topPts[i].sub(thick), topPts[i+1].sub(thick), botPts[i+1].sub(thick),
			[2]float64{u0, 0}, [2]float64{u0, 1}, [2]float64{u1, 1}, [2]float64{u1, 0})
	}
}

// ---------------------------------------------------------------------------
// Geometry Primitives & Submesh Builder
// ---------------------------------------------------------------------------

type mjnksVec3 struct {
	x, y, z float64
}

func mjnksVec(x, y, z float64) mjnksVec3 { return mjnksVec3{x: x, y: y, z: z} }

func (v mjnksVec3) add(o mjnksVec3) mjnksVec3 { return mjnksVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mjnksVec3) sub(o mjnksVec3) mjnksVec3 { return mjnksVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mjnksVec3) mul(s float64) mjnksVec3   { return mjnksVec3{v.x * s, v.y * s, v.z * s} }
func (v mjnksVec3) dot(o mjnksVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mjnksVec3) cross(o mjnksVec3) mjnksVec3 {
	return mjnksVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}
func (v mjnksVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mjnksVec3) norm() mjnksVec3 {
	l := v.len()
	if l < 1e-12 {
		return mjnksVec3{0, 1, 0}
	}
	return mjnksVec3{v.x / l, v.y / l, v.z / l}
}
func (v mjnksVec3) lerp(o mjnksVec3, t float64) mjnksVec3 {
	return mjnksVec3{
		x: v.x + (o.x-v.x)*t,
		y: v.y + (o.y-v.y)*t,
		z: v.z + (o.z-v.z)*t,
	}
}

func mjnksRotateEuler(v mjnksVec3, rx, ry, rz float64) mjnksVec3 {
	// X rotation
	if rx != 0 {
		c, s := math.Cos(rx), math.Sin(rx)
		v = mjnksVec3{v.x, v.y*c - v.z*s, v.y*s + v.z*c}
	}
	// Y rotation
	if ry != 0 {
		c, s := math.Cos(ry), math.Sin(ry)
		v = mjnksVec3{v.x*c + v.z*s, v.y, -v.x*s + v.z*c}
	}
	// Z rotation
	if rz != 0 {
		c, s := math.Cos(rz), math.Sin(rz)
		v = mjnksVec3{v.x*c - v.y*s, v.x*s + v.y*c, v.z}
	}
	return v
}

type mjnksSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (s *mjnksSubmesh) addTri(a, b, c mjnksVec3, uva, uvb, uvc [2]float64) {
	n := b.sub(a).cross(c.sub(a))
	nl := n.len()
	if nl < 1e-12 {
		return
	}
	nn := math3d.Vec3{X: float32(n.x / nl), Y: float32(n.y / nl), Z: float32(n.z / nl)}
	base := uint32(len(s.positions))
	s.positions = append(s.positions,
		math3d.Vec3{X: float32(a.x), Y: float32(a.y), Z: float32(a.z)},
		math3d.Vec3{X: float32(b.x), Y: float32(b.y), Z: float32(b.z)},
		math3d.Vec3{X: float32(c.x), Y: float32(c.y), Z: float32(c.z)},
	)
	s.normals = append(s.normals, nn, nn, nn)
	s.uvs = append(s.uvs,
		math3d.Vec2{X: float32(uva[0]), Y: float32(uva[1])},
		math3d.Vec2{X: float32(uvb[0]), Y: float32(uvb[1])},
		math3d.Vec2{X: float32(uvc[0]), Y: float32(uvc[1])},
	)
	s.indices = append(s.indices, base, base+1, base+2)
}

func (s *mjnksSubmesh) addQuad(a, b, c, d mjnksVec3, uva, uvb, uvc, uvd [2]float64) {
	s.addTri(a, b, c, uva, uvb, uvc)
	s.addTri(a, c, d, uva, uvc, uvd)
}

func (s *mjnksSubmesh) addBox(center, size mjnksVec3, rx, ry, rz float64) {
	hx, hy, hz := size.x*0.5, size.y*0.5, size.z*0.5
	corners := [8]mjnksVec3{
		mjnksVec(-hx, -hy, -hz),
		mjnksVec(hx, -hy, -hz),
		mjnksVec(hx, hy, -hz),
		mjnksVec(-hx, hy, -hz),
		mjnksVec(-hx, -hy, hz),
		mjnksVec(hx, -hy, hz),
		mjnksVec(hx, hy, hz),
		mjnksVec(-hx, hy, hz),
	}
	for i := range corners {
		corners[i] = mjnksRotateEuler(corners[i], rx, ry, rz).add(center)
	}
	faces := [6][4]int{
		{4, 5, 6, 7}, // +Z
		{1, 0, 3, 2}, // -Z
		{5, 1, 2, 6}, // +X
		{0, 4, 7, 3}, // -X
		{7, 6, 2, 3}, // +Y
		{0, 1, 5, 4}, // -Y
	}
	uv0 := [2]float64{0, 0}
	uv1 := [2]float64{1, 0}
	uv2 := [2]float64{1, 1}
	uv3 := [2]float64{0, 1}
	for _, f := range faces {
		s.addQuad(corners[f[0]], corners[f[1]], corners[f[2]], corners[f[3]], uv0, uv1, uv2, uv3)
	}
}

func mjnksAddCylinder(sub *mjnksSubmesh, p0, p1 mjnksVec3, radius float64, sides int) {
	mjnksAddFrustum(sub, p0, p1, radius, radius, sides)
}

func mjnksAddFrustum(sub *mjnksSubmesh, p0, p1 mjnksVec3, r0, r1 float64, sides int) {
	if sides < 3 {
		return
	}
	axis := p1.sub(p0)
	if axis.len() < 1e-9 {
		return
	}
	tangent := axis.norm()
	up := mjnksVec(0, 1, 0)
	if math.Abs(tangent.dot(up)) > 0.92 {
		up = mjnksVec(1, 0, 0)
	}
	n := up.cross(tangent).norm()
	bn := tangent.cross(n).norm()

	bot := make([]mjnksVec3, sides)
	top := make([]mjnksVec3, sides)
	for j := 0; j < sides; j++ {
		ang := float64(j) / float64(sides) * 2 * math.Pi
		dir := n.mul(math.Cos(ang)).add(bn.mul(math.Sin(ang)))
		bot[j] = p0.add(dir.mul(r0))
		top[j] = p1.add(dir.mul(r1))
	}

	for j := 0; j < sides; j++ {
		jn := (j + 1) % sides
		u0 := float64(j) / float64(sides)
		u1 := float64(j+1) / float64(sides)
		sub.addQuad(bot[j], bot[jn], top[jn], top[j], [2]float64{u0, 0}, [2]float64{u1, 0}, [2]float64{u1, 1}, [2]float64{u0, 1})
		sub.addTri(bot[jn], bot[j], p0, [2]float64{1, 0}, [2]float64{0, 0}, [2]float64{0.5, 0.5})
		sub.addTri(top[j], top[jn], p1, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{0.5, 0.5})
	}
}

func mjnksAddEllipsoid(sub *mjnksSubmesh, center, radii mjnksVec3, latSegs, lonSegs int) {
	if latSegs < 3 || lonSegs < 3 {
		return
	}
	rings := make([][]mjnksVec3, latSegs+1)
	for i := 0; i <= latSegs; i++ {
		phi := math.Pi * float64(i) / float64(latSegs)
		if i == 0 {
			rings[i] = []mjnksVec3{center.add(mjnksVec(0, radii.y, 0))}
			continue
		}
		if i == latSegs {
			rings[i] = []mjnksVec3{center.add(mjnksVec(0, -radii.y, 0))}
			continue
		}
		sinP, cosP := math.Sin(phi), math.Cos(phi)
		ring := make([]mjnksVec3, lonSegs)
		for j := 0; j < lonSegs; j++ {
			theta := 2 * math.Pi * float64(j) / float64(lonSegs)
			ring[j] = center.add(mjnksVec(
				radii.x*sinP*math.Cos(theta),
				radii.y*cosP,
				radii.z*sinP*math.Sin(theta),
			))
		}
		rings[i] = ring
	}
	for i := 0; i < latSegs; i++ {
		v0 := float64(i) / float64(latSegs)
		v1 := float64(i+1) / float64(latSegs)
		for j := 0; j < lonSegs; j++ {
			jn := (j + 1) % lonSegs
			u0 := float64(j) / float64(lonSegs)
			u1 := float64(j+1) / float64(lonSegs)
			if i == 0 {
				sub.addTri(rings[0][0], rings[1][jn], rings[1][j], [2]float64{0.5, 0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			} else if i == latSegs-1 {
				sub.addTri(rings[i][j], rings[i][jn], rings[latSegs][0], [2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{0.5, 1})
			} else {
				sub.addQuad(rings[i][j], rings[i][jn], rings[i+1][jn], rings[i+1][j],
					[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
			}
		}
	}
}

func mjnksAddTubePath(sub *mjnksSubmesh, pts []mjnksVec3, rStart, rEnd float64, sides int) {
	if len(pts) < 2 || sides < 3 {
		return
	}
	n := len(pts)
	rings := make([][]mjnksVec3, n)
	var prevN mjnksVec3
	for i := 0; i < n; i++ {
		var tangent mjnksVec3
		switch i {
		case 0:
			tangent = pts[1].sub(pts[0]).norm()
		case n - 1:
			tangent = pts[n-1].sub(pts[n-2]).norm()
		default:
			tangent = pts[i+1].sub(pts[i-1]).norm()
		}
		var normal mjnksVec3
		if i == 0 {
			up := mjnksVec(0, 1, 0)
			if math.Abs(tangent.dot(up)) > 0.92 {
				up = mjnksVec(1, 0, 0)
			}
			normal = up.cross(tangent).norm()
		} else {
			proj := prevN.sub(tangent.mul(prevN.dot(tangent)))
			if proj.len() < 1e-6 {
				up := mjnksVec(0, 1, 0)
				if math.Abs(tangent.dot(up)) > 0.92 {
					up = mjnksVec(1, 0, 0)
				}
				normal = up.cross(tangent).norm()
			} else {
				normal = proj.norm()
			}
		}
		binormal := tangent.cross(normal).norm()
		prevN = normal

		u := float64(i) / float64(n-1)
		r := mjnksLerp(rStart, rEnd, u)
		ring := make([]mjnksVec3, sides)
		for j := 0; j < sides; j++ {
			ang := float64(j) / float64(sides) * 2 * math.Pi
			offset := normal.mul(math.Cos(ang) * r).add(binormal.mul(math.Sin(ang) * r))
			ring[j] = pts[i].add(offset)
		}
		rings[i] = ring
	}

	for i := 0; i < n-1; i++ {
		v0 := float64(i) / float64(n-1)
		v1 := float64(i+1) / float64(n-1)
		for j := 0; j < sides; j++ {
			jn := (j + 1) % sides
			u0 := float64(j) / float64(sides)
			u1 := float64(j+1) / float64(sides)
			sub.addQuad(rings[i][j], rings[i][jn], rings[i+1][jn], rings[i+1][j],
				[2]float64{u0, v0}, [2]float64{u1, v0}, [2]float64{u1, v1}, [2]float64{u0, v1})
		}
	}
	for j := 0; j < sides; j++ {
		jn := (j + 1) % sides
		sub.addTri(rings[0][jn], rings[0][j], pts[0], [2]float64{0, 0}, [2]float64{1, 0}, [2]float64{0.5, 0.5})
		sub.addTri(rings[n-1][j], rings[n-1][jn], pts[n-1], [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{0.5, 0.5})
	}
}

// ---------------------------------------------------------------------------
// Math, Deterministic PRNG, Color & IO Utilities
// ---------------------------------------------------------------------------

type mjnksRNG struct {
	state uint64
}

func mjnksNewRNG(seed int64) *mjnksRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mjnksRNG{state: s}
}

func (r *mjnksRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mjnksRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / float64(uint64(1)<<53)
}

func (r *mjnksRNG) rangeF(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

func mjnksLerp(a, b, t float64) float64 { return a + (b-a)*t }

func mjnksClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mjnksIsFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func mjnksCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-12 {
			v[i] = 0
		}
	}
	return v
}

func mjnksSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mjnksMustParseHexLinear(hexStr string) [3]float64 {
	h := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(h) != 6 {
		return [3]float64{0.5, 0.5, 0.5}
	}
	r, errR := strconv.ParseUint(h[0:2], 16, 8)
	g, errG := strconv.ParseUint(h[2:4], 16, 8)
	b, errB := strconv.ParseUint(h[4:6], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return [3]float64{0.5, 0.5, 0.5}
	}
	return [3]float64{
		mjnksSRGBToLinear(float64(r) / 255.0),
		mjnksSRGBToLinear(float64(g) / 255.0),
		mjnksSRGBToLinear(float64(b) / 255.0),
	}
}

func mjnksWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshjunkship-*.tmp")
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
