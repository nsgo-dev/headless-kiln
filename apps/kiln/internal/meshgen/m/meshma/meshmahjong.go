package meshma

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mmhjgDefaultStyle  = "classic"
	mmhjgDefaultWidth  = 0.94
	mmhjgDefaultDepth  = 0.94
	mmhjgDefaultHeight = 0.76
	mmhjgDefaultTiles  = true
	mmhjgDefaultLit    = false
	mmhjgDefaultSeed   = int64(1)
)

var MeshmahjongCommand = &clikit.Command{
	Name:    "meshmahjong",
	Summary: "Generate procedural mahjong parlor table GLBs (classic, automatic, teahouse)",
	Define:  mmhjgDefine,
}

type mmhjgOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Tiles  bool
	Lit    bool
	Seed   int64
}

type mmhjgResult struct {
	clikit.Result
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Tiles     bool       `json:"tiles"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"bounds_min"`
	BoundsMax [3]float64 `json:"bounds_max"`
}

func mmhjgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		tiles   bool
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mmhjgDefaultStyle, "mahjong table `style`: classic, automatic, or teahouse")
	fs.Float64Var(&width, "width", mmhjgDefaultWidth, "table top width along X in `metres` (> 0)")
	fs.Float64Var(&depth, "depth", mmhjgDefaultDepth, "table top depth along Z in `metres` (> 0)")
	fs.Float64Var(&height, "height", mmhjgDefaultHeight, "table perimeter rail height above Y=0 in `metres` (> 0)")
	fs.BoolVar(&tiles, "tiles", mmhjgDefaultTiles, "include 4 stacked tile walls, player hands, central discards, wind cube, and dice")
	fs.BoolVar(&lit, "lit", mmhjgDefaultLit, "enable glowing digital dice console and score displays on automatic style")
	fs.Int64Var(&seed, "seed", mmhjgDefaultSeed, "deterministic PRNG `seed` for mid-game tile layout, discards, and drawer offsets")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh mahjong takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh mahjong needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "classic", "automatic", "teahouse":
		default:
			return clikit.Usagef("-style must be classic, automatic, or teahouse, got %q", style)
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

		opts := mmhjgOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Tiles:  tiles,
			Lit:    lit,
			Seed:   seed,
		}

		doc, err := mmhjgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}
		doc.Result = clikit.Result{Version: clikit.JSONVersion, Command: "meshmahjong"}

		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, %.2gm x %.2gm x %.2gm, tiles=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				doc.Output, doc.Style, doc.Width, doc.Depth, doc.Height, doc.Tiles, doc.Lit, doc.Vertices, doc.Triangles, doc.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

type mmhjgPalette struct {
	frameName  string
	frameColor [3]float32
	frameMetal float32
	frameRough float32

	trimName  string
	trimColor [3]float32
	trimMetal float32
	trimRough float32

	feltName  string
	feltColor [3]float32
	feltMetal float32
	feltRough float32

	metalName  string
	metalColor [3]float32
	metalMetal float32
	metalRough float32

	tileIvoryName  string
	tileIvoryColor [3]float32
	tileIvoryMetal float32
	tileIvoryRough float32

	tileBackName  string
	tileBackColor [3]float32
	tileBackMetal float32
	tileBackRough float32

	accentName  string
	accentColor [3]float32
	accentMetal float32
	accentRough float32

	displayName     string
	displayColor    [3]float32
	displayEmissive [3]float32
	displayMetal    float32
	displayRough    float32

	recessName  string
	recessColor [3]float32
	recessMetal float32
	recessRough float32
}

func mmhjgSelectPalette(style string, lit bool) mmhjgPalette {
	switch style {
	case "automatic":
		p := mmhjgPalette{
			frameName:      "parlor_slate_housing",
			frameColor:     [3]float32{0.16, 0.17, 0.19},
			frameMetal:     0.22,
			frameRough:     0.38,
			trimName:       "piano_acrylic_rail",
			trimColor:      [3]float32{0.07, 0.08, 0.09},
			trimMetal:      0.10,
			trimRough:      0.14,
			feltName:       "tournament_emerald_felt",
			feltColor:      [3]float32{0.06, 0.38, 0.25},
			feltMetal:      0.0,
			feltRough:      0.88,
			metalName:      "brushed_chrome_trim",
			metalColor:     [3]float32{0.76, 0.78, 0.80},
			metalMetal:     0.90,
			metalRough:     0.24,
			tileIvoryName:  "gloss_ivory_melamine",
			tileIvoryColor: [3]float32{0.94, 0.92, 0.86},
			tileIvoryMetal: 0.02,
			tileIvoryRough: 0.18,
			tileBackName:   "emerald_resin_back",
			tileBackColor:  [3]float32{0.08, 0.48, 0.27},
			tileBackMetal:  0.04,
			tileBackRough:  0.16,
			accentName:     "crimson_console_accent",
			accentColor:    [3]float32{0.80, 0.14, 0.12},
			accentMetal:    0.08,
			accentRough:    0.26,
			displayName:    "led_console_off",
			displayColor:   [3]float32{0.06, 0.12, 0.14},
			displayMetal:   0.10,
			displayRough:   0.14,
			recessName:     "charcoal_pocket_liner",
			recessColor:    [3]float32{0.05, 0.05, 0.06},
			recessMetal:    0.05,
			recessRough:    0.72,
		}
		if lit {
			p.displayName = "led_console_lit"
			p.displayColor = [3]float32{0.28, 0.92, 0.84}
			p.displayEmissive = [3]float32{0.35, 1.35, 1.15}
			p.displayMetal = 0.04
			p.displayRough = 0.12
		}
		return p
	case "teahouse":
		return mmhjgPalette{
			frameName:      "varnished_bamboo",
			frameColor:     [3]float32{0.68, 0.48, 0.22},
			frameMetal:     0.02,
			frameRough:     0.36,
			trimName:       "toasted_rattan_binding",
			trimColor:      [3]float32{0.36, 0.22, 0.10},
			trimMetal:      0.0,
			trimRough:      0.56,
			feltName:       "courtyard_moss_felt",
			feltColor:      [3]float32{0.14, 0.36, 0.18},
			feltMetal:      0.0,
			feltRough:      0.94,
			metalName:      "weathered_bronze_hardware",
			metalColor:     [3]float32{0.34, 0.26, 0.16},
			metalMetal:     0.82,
			metalRough:     0.42,
			tileIvoryName:  "warm_ivory_tile",
			tileIvoryColor: [3]float32{0.92, 0.87, 0.76},
			tileIvoryMetal: 0.02,
			tileIvoryRough: 0.24,
			tileBackName:   "celadon_bamboo_back",
			tileBackColor:  [3]float32{0.22, 0.50, 0.34},
			tileBackMetal:  0.02,
			tileBackRough:  0.22,
			accentName:     "oolong_amber_accent",
			accentColor:    [3]float32{0.66, 0.22, 0.08},
			accentMetal:    0.04,
			accentRough:    0.20,
			displayName:    "celadon_porcelain",
			displayColor:   [3]float32{0.82, 0.88, 0.83},
			displayMetal:   0.02,
			displayRough:   0.15,
			recessName:     "dark_bamboo_shadow",
			recessColor:    [3]float32{0.18, 0.12, 0.07},
			recessMetal:    0.0,
			recessRough:    0.76,
		}
	default: // classic
		return mmhjgPalette{
			frameName:      "carved_rosewood",
			frameColor:     [3]float32{0.28, 0.10, 0.07},
			frameMetal:     0.04,
			frameRough:     0.34,
			trimName:       "dark_ebony_molding",
			trimColor:      [3]float32{0.13, 0.06, 0.05},
			trimMetal:      0.05,
			trimRough:      0.32,
			feltName:       "emerald_baize_felt",
			feltColor:      [3]float32{0.07, 0.34, 0.17},
			feltMetal:      0.0,
			feltRough:      0.92,
			metalName:      "burnished_brass",
			metalColor:     [3]float32{0.80, 0.63, 0.24},
			metalMetal:     0.88,
			metalRough:     0.28,
			tileIvoryName:  "aged_bone_ivory",
			tileIvoryColor: [3]float32{0.91, 0.86, 0.74},
			tileIvoryMetal: 0.02,
			tileIvoryRough: 0.24,
			tileBackName:   "imperial_jade_back",
			tileBackColor:  [3]float32{0.07, 0.42, 0.22},
			tileBackMetal:  0.04,
			tileBackRough:  0.20,
			accentName:     "vermilion_lacquer",
			accentColor:    [3]float32{0.76, 0.13, 0.10},
			accentMetal:    0.04,
			accentRough:    0.30,
			displayName:    "nephrite_jade_inlay",
			displayColor:   [3]float32{0.34, 0.64, 0.48},
			displayMetal:   0.06,
			displayRough:   0.22,
			recessName:     "lacquered_pocket_well",
			recessColor:    [3]float32{0.08, 0.04, 0.04},
			recessMetal:    0.04,
			recessRough:    0.66,
		}
	}
}

type mmhjgMaterialSet struct {
	frame     *mmhjgSubmesh
	trim      *mmhjgSubmesh
	felt      *mmhjgSubmesh
	metal     *mmhjgSubmesh
	tileIvory *mmhjgSubmesh
	tileBack  *mmhjgSubmesh
	accent    *mmhjgSubmesh
	display   *mmhjgSubmesh
	recess    *mmhjgSubmesh
}

func mmhjgNewMaterialSet() *mmhjgMaterialSet {
	return &mmhjgMaterialSet{
		frame:     &mmhjgSubmesh{},
		trim:      &mmhjgSubmesh{},
		felt:      &mmhjgSubmesh{},
		metal:     &mmhjgSubmesh{},
		tileIvory: &mmhjgSubmesh{},
		tileBack:  &mmhjgSubmesh{},
		accent:    &mmhjgSubmesh{},
		display:   &mmhjgSubmesh{},
		recess:    &mmhjgSubmesh{},
	}
}

func (ms *mmhjgMaterialSet) all() []*mmhjgSubmesh {
	return []*mmhjgSubmesh{
		ms.frame, ms.trim, ms.felt, ms.metal,
		ms.tileIvory, ms.tileBack, ms.accent, ms.display, ms.recess,
	}
}

type mmhjgLayout struct {
	w          float64
	d          float64
	h          float64
	railW      float64
	railRise   float64
	feltY      float64
	apronH     float64
	apronBotY  float64
	playW      float64
	playD      float64
	consoleRad float64
}

func mmhjgComputeLayout(opts mmhjgOptions) mmhjgLayout {
	w, d, h := opts.Width, opts.Depth, opts.Height
	minSpan := math.Min(w, d)
	railW := mmhjgClamp(minSpan*0.085, minSpan*0.04, minSpan*0.16)
	railRise := mmhjgClamp(h*0.032, h*0.015, h*0.06)
	feltY := h - railRise
	apronFrac := 0.15
	if opts.Style == "automatic" {
		apronFrac = 0.22
	} else if opts.Style == "teahouse" {
		apronFrac = 0.12
	}
	apronH := mmhjgClamp(h*apronFrac, h*0.08, h*0.42)
	apronBotY := h - apronH
	playW := w - 2*railW
	playD := d - 2*railW
	consoleRad := 0.0
	if opts.Style == "automatic" {
		consoleRad = mmhjgClamp(math.Min(playW, playD)*0.125, 0.04, math.Min(playW, playD)*0.16)
	}
	return mmhjgLayout{
		w:          w,
		d:          d,
		h:          h,
		railW:      railW,
		railRise:   railRise,
		feltY:      feltY,
		apronH:     apronH,
		apronBotY:  apronBotY,
		playW:      playW,
		playD:      playD,
		consoleRad: consoleRad,
	}
}

func mmhjgBuildScene(opts mmhjgOptions) (*scenemodel.Built, mmhjgResult, error) {
	rng := mmhjgNewRNG(opts.Seed)
	mats := mmhjgNewMaterialSet()
	lay := mmhjgComputeLayout(opts)

	switch opts.Style {
	case "classic":
		mmhjgBuildClassic(mats, lay, rng)
	case "automatic":
		mmhjgBuildAutomatic(mats, lay, rng)
	case "teahouse":
		mmhjgBuildTeahouse(mats, lay, rng)
	default:
		return nil, mmhjgResult{}, fmt.Errorf("gen mesh mahjong: unsupported style %q", opts.Style)
	}

	if opts.Tiles {
		mmhjgBuildMahjongTiles(mats, lay, opts.Style, rng)
	}

	// Ground cleanly so the lowest vertex sits at y = 0.
	minY := math.Inf(1)
	for _, sm := range mats.all() {
		for _, v := range sm.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		minY = 0
	}
	if minY != 0 {
		for _, sm := range mats.all() {
			for i, v := range sm.positions {
				sm.positions[i] = math3d.Vec3{
					X: v.X,
					Y: float32(float64(v.Y) - minY),
					Z: v.Z,
				}
			}
		}
	}

	pal := mmhjgSelectPalette(opts.Style, opts.Lit)
	type mmhjgMatDef struct {
		sub *mmhjgSubmesh
		mat scenemodel.Material
	}
	defs := []mmhjgMatDef{
		{
			sub: mats.frame,
			mat: scenemodel.Material{
				Name:      pal.frameName,
				BaseColor: math3d.Vec4{X: pal.frameColor[0], Y: pal.frameColor[1], Z: pal.frameColor[2], W: 1.0},
				Metallic:  pal.frameMetal,
				Roughness: pal.frameRough,
			},
		},
		{
			sub: mats.trim,
			mat: scenemodel.Material{
				Name:      pal.trimName,
				BaseColor: math3d.Vec4{X: pal.trimColor[0], Y: pal.trimColor[1], Z: pal.trimColor[2], W: 1.0},
				Metallic:  pal.trimMetal,
				Roughness: pal.trimRough,
			},
		},
		{
			sub: mats.felt,
			mat: scenemodel.Material{
				Name:      pal.feltName,
				BaseColor: math3d.Vec4{X: pal.feltColor[0], Y: pal.feltColor[1], Z: pal.feltColor[2], W: 1.0},
				Metallic:  pal.feltMetal,
				Roughness: pal.feltRough,
			},
		},
		{
			sub: mats.metal,
			mat: scenemodel.Material{
				Name:      pal.metalName,
				BaseColor: math3d.Vec4{X: pal.metalColor[0], Y: pal.metalColor[1], Z: pal.metalColor[2], W: 1.0},
				Metallic:  pal.metalMetal,
				Roughness: pal.metalRough,
			},
		},
		{
			sub: mats.tileIvory,
			mat: scenemodel.Material{
				Name:      pal.tileIvoryName,
				BaseColor: math3d.Vec4{X: pal.tileIvoryColor[0], Y: pal.tileIvoryColor[1], Z: pal.tileIvoryColor[2], W: 1.0},
				Metallic:  pal.tileIvoryMetal,
				Roughness: pal.tileIvoryRough,
			},
		},
		{
			sub: mats.tileBack,
			mat: scenemodel.Material{
				Name:      pal.tileBackName,
				BaseColor: math3d.Vec4{X: pal.tileBackColor[0], Y: pal.tileBackColor[1], Z: pal.tileBackColor[2], W: 1.0},
				Metallic:  pal.tileBackMetal,
				Roughness: pal.tileBackRough,
			},
		},
		{
			sub: mats.accent,
			mat: scenemodel.Material{
				Name:      pal.accentName,
				BaseColor: math3d.Vec4{X: pal.accentColor[0], Y: pal.accentColor[1], Z: pal.accentColor[2], W: 1.0},
				Metallic:  pal.accentMetal,
				Roughness: pal.accentRough,
			},
		},
		{
			sub: mats.display,
			mat: scenemodel.Material{
				Name:      pal.displayName,
				BaseColor: math3d.Vec4{X: pal.displayColor[0], Y: pal.displayColor[1], Z: pal.displayColor[2], W: 1.0},
				Emissive:  math3d.Vec3{X: pal.displayEmissive[0], Y: pal.displayEmissive[1], Z: pal.displayEmissive[2]},
				Metallic:  pal.displayMetal,
				Roughness: pal.displayRough,
			},
		},
		{
			sub: mats.recess,
			mat: scenemodel.Material{
				Name:      pal.recessName,
				BaseColor: math3d.Vec4{X: pal.recessColor[0], Y: pal.recessColor[1], Z: pal.recessColor[2], W: 1.0},
				Metallic:  pal.recessMetal,
				Roughness: pal.recessRough,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(defs))
	matNames := make([]string, 0, len(defs))
	for _, d := range defs {
		if len(d.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: d.sub.positions,
				Normals:   d.sub.normals,
				UVs:       d.sub.uvs,
				Indices:   d.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   d.mat,
		})
		matNames = append(matNames, d.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("mahjong_table")
	if err := root.AddChild(node); err != nil {
		return nil, mmhjgResult{}, fmt.Errorf("gen mesh mahjong: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mahjong_table": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "mahjong_table",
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

	res := mmhjgResult{
		Style:     opts.Style,
		Width:     opts.Width,
		Depth:     opts.Depth,
		Height:    opts.Height,
		Tiles:     opts.Tiles,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mmhjgCleanVec3(bMin),
		BoundsMax: mmhjgCleanVec3(bMax),
	}
	return built, res, nil
}

func mmhjgWriteGLB(outPath string, opts mmhjgOptions) (mmhjgResult, error) {
	if strings.TrimSpace(outPath) == "" {
		return mmhjgResult{}, errors.New("gen mesh mahjong: output path is required")
	}

	built, res, err := mmhjgBuildScene(opts)
	if err != nil {
		return mmhjgResult{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmhjgResult{}, fmt.Errorf("gen mesh mahjong: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmhjgResult{}, fmt.Errorf("gen mesh mahjong: mkdir: %w", err)
	}
	if err := mmhjgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmhjgResult{}, fmt.Errorf("gen mesh mahjong: write %s: %w", outPath, err)
	}

	res.Output = outPath
	return res, nil
}

// ============================================================================
// Shared table components: felt surface, mitered perimeter rail, drawers
// ============================================================================

func mmhjgAddFeltDeck(mats *mmhjgMaterialSet, lay mmhjgLayout) {
	deckThick := math.Min(lay.apronH*0.25, 0.024)
	// Main baize playing surface slab
	mats.felt.addBox(0, lay.feltY-deckThick*0.5, 0, lay.playW+0.004, deckThick, lay.playD+0.004)
	// Thin inner shadow lip around the felt perimeter
	lipW := math.Min(lay.railW*0.09, 0.007)
	lipH := math.Min(lay.railRise*0.35, 0.006)
	hw := lay.playW * 0.5
	hd := lay.playD * 0.5
	mats.trim.addBox(0, lay.feltY+lipH*0.5, hd-lipW*0.5, lay.playW, lipH, lipW)
	mats.trim.addBox(0, lay.feltY+lipH*0.5, -hd+lipW*0.5, lay.playW, lipH, lipW)
	mats.trim.addBox(hw-lipW*0.5, lay.feltY+lipH*0.5, 0, lipW, lipH, lay.playD-2*lipW)
	mats.trim.addBox(-hw+lipW*0.5, lay.feltY+lipH*0.5, 0, lipW, lipH, lay.playD-2*lipW)
}

// mmhjgAddMiteredRail adds a 4-sided raised perimeter rail with outer stepped molding.
func mmhjgAddMiteredRail(mats *mmhjgMaterialSet, lay mmhjgLayout, railMat, moldMat *mmhjgSubmesh) {
	hw := lay.w * 0.5
	hd := lay.d * 0.5
	rw := lay.railW
	topH := lay.railRise + math.Min(lay.apronH*0.22, 0.022)
	yBot := lay.h - topH
	yMid := (yBot + lay.h) * 0.5

	// North & South full-width rails
	railMat.addBox(0, yMid, hd-rw*0.5, lay.w, topH, rw)
	railMat.addBox(0, yMid, -hd+rw*0.5, lay.w, topH, rw)
	// East & West rails between N & S
	railMat.addBox(hw-rw*0.5, yMid, 0, rw, topH, lay.d-2*rw)
	railMat.addBox(-hw+rw*0.5, yMid, 0, rw, topH, lay.d-2*rw)

	// Stepped outer bezel molding along outer edge
	bezelH := topH * 0.42
	bezelOut := math.Min(rw*0.14, 0.010)
	by := yBot + bezelH*0.5
	moldMat.addBox(0, by, hd+bezelOut*0.5, lay.w+2*bezelOut, bezelH, bezelOut)
	moldMat.addBox(0, by, -hd-bezelOut*0.5, lay.w+2*bezelOut, bezelH, bezelOut)
	moldMat.addBox(hw+bezelOut*0.5, by, 0, bezelOut, bezelH, lay.d)
	moldMat.addBox(-hw-bezelOut*0.5, by, 0, bezelOut, bezelH, lay.d)
}

// mmhjgAddCornerCupPockets adds recessed corner ash/cup pockets with metallic rim rings.
func mmhjgAddCornerCupPockets(mats *mmhjgMaterialSet, lay mmhjgLayout) {
	hw := lay.w * 0.5
	hd := lay.d * 0.5
	pocketR := mmhjgClamp(lay.railW*0.34, 0.014, 0.032)
	rimR := pocketR * 1.18
	rimH := 0.004
	wellDepth := math.Min(lay.railRise*0.85, 0.016)
	inset := lay.railW * 0.5

	corners := [4][2]float64{
		{hw - inset, hd - inset},
		{-hw + inset, hd - inset},
		{hw - inset, -hd + inset},
		{-hw + inset, -hd + inset},
	}
	for _, c := range corners {
		cx, cz := c[0], c[1]
		// Metallic outer bezel ring on rail top
		mats.metal.addCylinder(
			mmhjgVec3{cx, lay.h - 0.001, cz},
			mmhjgVec3{cx, lay.h + rimH, cz},
			rimR, rimR*0.96, 16, false, true,
		)
		// Dark recessed cup/ash pocket interior
		mats.recess.addCylinder(
			mmhjgVec3{cx, lay.h - wellDepth, cz},
			mmhjgVec3{cx, lay.h + rimH + 0.0006, cz},
			pocketR, pocketR, 16, true, true,
		)
	}
}

// mmhjgAddPullOutDrawers adds 4 pull-out chip drawers (one per side) with brass/chrome handles and scoring chips.
func mmhjgAddPullOutDrawers(mats *mmhjgMaterialSet, lay mmhjgLayout, rng *mmhjgRNG, style string) {
	hw := lay.w * 0.5
	hd := lay.d * 0.5
	apronInset := lay.railW * 0.35
	drawerH := lay.apronH * 0.56
	drawerY := lay.apronBotY + lay.apronH*0.42
	drawerDepth := math.Min(lay.railW*1.6, 0.14)

	for side := 0; side < 4; side++ {
		span := lay.w
		if side%2 == 1 {
			span = lay.d
		}
		drawerW := mmhjgClamp(span*0.30, 0.12, 0.32)
		// Deterministically pull 1 or 2 drawers slightly open for lived-in parlor realism
		pullOut := 0.004
		if rng.float64() < 0.48 {
			pullOut = drawerDepth * (0.28 + 0.32*rng.float64())
		}

		// Local coordinate system: +zOut points outward from table center
		var cx, cz, yaw float64
		switch side {
		case 0: // South (+Z)
			cx, cz, yaw = 0, hd-apronInset+pullOut, 0
		case 1: // East (+X)
			cx, cz, yaw = hw-apronInset+pullOut, 0, math.Pi*0.5
		case 2: // North (-Z)
			cx, cz, yaw = 0, -hd+apronInset-pullOut, math.Pi
		case 3: // West (-X)
			cx, cz, yaw = -hw+apronInset-pullOut, 0, -math.Pi*0.5
		}

		faceThick := 0.014
		// Drawer front face panel
		mmhjgAddBoxYaw(mats.frame, cx, drawerY, cz, drawerW, drawerH, faceThick, yaw)
		// Drawer front trim border
		mmhjgAddBoxYaw(mats.trim, cx, drawerY, cz, drawerW*0.92, drawerH*0.80, faceThick+0.003, yaw)

		// Drawer box extending inward behind face
		boxOff := -drawerDepth * 0.5
		bx, bz := mmhjgRotOffset(cx, cz, 0, boxOff, yaw)
		mmhjgAddBoxYaw(mats.frame, bx, drawerY-drawerH*0.06, bz, drawerW*0.90, drawerH*0.82, drawerDepth, yaw)

		// Recessed dark tray interior visible if pulled out
		if pullOut > 0.015 {
			trayOff := -pullOut * 0.5
			tx, tz := mmhjgRotOffset(cx, cz, 0, trayOff, yaw)
			mmhjgAddBoxYaw(mats.recess, tx, drawerY+drawerH*0.24, tz, drawerW*0.80, drawerH*0.24, pullOut*0.85, yaw)

			// Scoring sticks / chips inside open drawer
			chipCount := 4
			for ci := 0; ci < chipCount; ci++ {
				u := -drawerW*0.28 + float64(ci)*(drawerW*0.18)
				chx, chz := mmhjgRotOffset(cx, cz, u, trayOff, yaw)
				sub := mats.tileIvory
				if ci%2 == 1 {
					sub = mats.accent
				}
				mmhjgAddBoxYaw(sub, chx, drawerY+drawerH*0.34, chz, drawerW*0.11, 0.006, pullOut*0.55, yaw)
			}
		}

		// Handle hardware on drawer front
		hx, hz := mmhjgRotOffset(cx, cz, 0, faceThick*0.5+0.008, yaw)
		if style == "classic" {
			// Brass escutcheon plate + bail pull
			px, pz := mmhjgRotOffset(cx, cz, 0, faceThick*0.5+0.002, yaw)
			mmhjgAddBoxYaw(mats.metal, px, drawerY, pz, drawerW*0.22, drawerH*0.36, 0.004, yaw)
			mmhjgAddBoxYaw(mats.metal, hx, drawerY-drawerH*0.04, hz, drawerW*0.16, 0.007, 0.010, yaw)
		} else if style == "automatic" {
			// Sleek brushed chrome bar pull
			mmhjgAddBoxYaw(mats.metal, hx, drawerY, hz, drawerW*0.34, 0.008, 0.010, yaw)
		} else {
			// Teahouse wooden toggle pull with bronze pin
			mmhjgAddBoxYaw(mats.trim, hx, drawerY, hz, drawerW*0.16, 0.012, 0.012, yaw)
			mmhjgAddBoxYaw(mats.metal, hx, drawerY, hz, 0.010, 0.010, 0.015, yaw)
		}
	}
}

// ============================================================================
// Style 1: Classic Carved Rosewood Ming-Style Chinese Mahjong Table
// ============================================================================

func mmhjgBuildClassic(mats *mmhjgMaterialSet, lay mmhjgLayout, rng *mmhjgRNG) {
	hw := lay.w * 0.5
	hd := lay.d * 0.5

	// 1. Felt surface + mitered rosewood perimeter rail + corner pockets
	mmhjgAddFeltDeck(mats, lay)
	mmhjgAddMiteredRail(mats, lay, mats.frame, mats.trim)
	mmhjgAddCornerCupPockets(mats, lay)

	// 2. Burnished brass corner inlays + jade corner medallions
	inlayLen := lay.railW * 1.15
	inlayW := lay.railW * 0.22
	inlayH := 0.003
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (hw - inlayW*0.5 + 0.001)
			cz := sz * (hd - inlayW*0.5 + 0.001)
			// L-shaped top brass corner plates
			mats.metal.addBox(sx*(hw-inlayLen*0.5), lay.h+inlayH*0.5, cz, inlayLen, inlayH, inlayW)
			mats.metal.addBox(cx, lay.h+inlayH*0.5, sz*(hd-inlayLen*0.5), inlayW, inlayH, inlayLen)
			// Vertical brass corner wrap strips down the rail side
			mats.metal.addBox(sx*(hw+0.002), lay.h-lay.railRise*0.55, sz*(hd-inlayW*0.6), 0.004, lay.railRise*1.1, inlayW*1.2)
			mats.metal.addBox(sx*(hw-inlayW*0.6), lay.h-lay.railRise*0.55, sz*(hd+0.002), inlayW*1.2, lay.railRise*1.1, 0.004)
			// Small carved jade medallion inset near corner inner miter
			mats.display.addBox(
				sx*(hw-lay.railW*0.86),
				lay.h+0.0012,
				sz*(hd-lay.railW*0.86),
				lay.railW*0.18, 0.0024, lay.railW*0.18,
			)
		}
	}

	// 3. Carved apron skirt under the tabletop
	apronInset := lay.railW * 0.35
	apronW := lay.w - 2*apronInset
	apronD := lay.d - 2*apronInset
	apronWall := math.Min(lay.railW*0.42, 0.032)
	apronMidY := lay.apronBotY + lay.apronH*0.5
	// Solid under-deck chassis box
	mats.frame.addBox(0, apronMidY, 0, apronW, lay.apronH, apronD)
	// Decorative dark-ebony Ming keyframe relief strips around apron sides
	beadH := lay.apronH * 0.14
	mats.trim.addBox(0, lay.apronBotY+beadH*0.5, apronD*0.5+0.003, apronW+0.006, beadH, 0.008)
	mats.trim.addBox(0, lay.apronBotY+beadH*0.5, -apronD*0.5-0.003, apronW+0.006, beadH, 0.008)
	mats.trim.addBox(apronW*0.5+0.003, lay.apronBotY+beadH*0.5, 0, 0.008, beadH, apronD+0.006)
	mats.trim.addBox(-apronW*0.5-0.003, lay.apronBotY+beadH*0.5, 0, 0.008, beadH, apronD+0.006)
	_ = apronWall

	// 4. Four pull-out chip drawers with brass pulls
	mmhjgAddPullOutDrawers(mats, lay, rng, "classic")

	// 5. Four Ming-style horse-hoof (mati) legs with brass foot caps & scrolled spandrels
	legTop := mmhjgClamp(math.Min(lay.w, lay.d)*0.068, 0.038, 0.075)
	legBot := legTop * 0.72
	legOffX := apronW*0.5 - legTop*0.48
	legOffZ := apronD*0.5 - legTop*0.48
	legH := lay.apronBotY
	ferruleH := math.Min(legH*0.09, 0.055)
	hoofH := math.Min(legH*0.06, 0.036)

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * legOffX
			lz := sz * legOffZ
			// Tapered square leg shaft from hoof top to apron bottom
			mmhjgAddTaperedSquarePost(mats.frame, lx, lz, hoofH+ferruleH*0.4, legH, legBot, legTop)
			// Inward-curved horse-hoof foot block
			mats.trim.addBox(lx-sx*legBot*0.14, hoofH*0.5+0.004, lz-sz*legBot*0.14, legBot*1.26, hoofH, legBot*1.26)
			// Burnished brass foot ferrule resting cleanly on y = 0
			mats.metal.addBox(lx-sx*legBot*0.10, ferruleH*0.5, lz-sz*legBot*0.10, legBot*1.12, ferruleH, legBot*1.12)
			// Carved ebony corner spandrel brackets joining leg to apron
			spW := legTop * 1.45
			spH := math.Min(legH*0.14, 0.085)
			mats.trim.addBox(lx-sx*spW*0.55, legH-spH*0.5, lz, spW, spH, legTop*0.48)
			mats.trim.addBox(lx, legH-spH*0.5, lz-sz*spW*0.55, legTop*0.48, spH, spW)
		}
	}

	// Lower recessed Ming stretcher rails connecting the 4 legs for rigidity
	stretcherY := legH * 0.24
	stretcherT := legBot * 0.48
	mats.trim.addBox(0, stretcherY, legOffZ, legOffX*2-legBot, stretcherT, stretcherT)
	mats.trim.addBox(0, stretcherY, -legOffZ, legOffX*2-legBot, stretcherT, stretcherT)
	mats.trim.addBox(legOffX, stretcherY, 0, stretcherT, stretcherT, legOffZ*2-legBot)
	mats.trim.addBox(-legOffX, stretcherY, 0, stretcherT, stretcherT, legOffZ*2-legBot)
}

// ============================================================================
// Style 2: Sleek Modern Electric Automatic Mahjong Table
// ============================================================================

func mmhjgBuildAutomatic(mats *mmhjgMaterialSet, lay mmhjgLayout, rng *mmhjgRNG) {
	hw := lay.w * 0.5
	hd := lay.d * 0.5

	// 1. Tournament felt + sleek piano-acrylic perimeter rail + chrome corner cup pockets
	mmhjgAddFeltDeck(mats, lay)
	mmhjgAddMiteredRail(mats, lay, mats.trim, mats.frame)
	mmhjgAddCornerCupPockets(mats, lay)

	// 2. Brushed chrome perimeter accent strip along the outer rail edge
	stripH := 0.007
	stripY := lay.h - lay.railRise*0.65
	mats.metal.addBox(0, stripY, hd+0.005, lay.w+0.012, stripH, 0.006)
	mats.metal.addBox(0, stripY, -hd-0.005, lay.w+0.012, stripH, 0.006)
	mats.metal.addBox(hw+0.005, stripY, 0, 0.006, stripH, lay.d+0.012)
	mats.metal.addBox(-hw-0.005, stripY, 0, 0.006, stripH, lay.d+0.012)

	// 3. Four digital score counter displays inset on the 4 player rails
	scoreW := mmhjgClamp(math.Min(lay.w, lay.d)*0.19, 0.08, 0.20)
	scoreD := lay.railW * 0.32
	scoreH := 0.004
	scoreOffZ := hd - lay.railW*0.50
	scoreOffX := hw - lay.railW*0.50
	// South & North score panels
	for _, sz := range []float64{-1, 1} {
		mats.recess.addBox(0, lay.h+0.0005, sz*scoreOffZ, scoreW+0.012, scoreH, scoreD+0.008)
		mats.display.addBox(0, lay.h+0.0018, sz*scoreOffZ, scoreW, scoreH, scoreD)
	}
	// East & West score panels
	for _, sx := range []float64{-1, 1} {
		mats.recess.addBox(sx*scoreOffX, lay.h+0.0005, 0, scoreD+0.008, scoreH, scoreW+0.012)
		mats.display.addBox(sx*scoreOffX, lay.h+0.0018, 0, scoreD, scoreH, scoreW)
	}

	// 4. Deep automatic shuffler cabinet chassis with chamfered lower housing & vents
	bodyW := lay.w - lay.railW*0.45
	bodyD := lay.d - lay.railW*0.45
	upperH := lay.apronH * 0.64
	lowerH := lay.apronH * 0.36
	mats.frame.addBox(0, lay.h-upperH*0.5-0.012, 0, bodyW, upperH, bodyD)
	// Tapered lower shuffler pan
	mmhjgAddFrustumBox(mats.frame, 0, lay.apronBotY, lay.apronBotY+lowerH, bodyW*0.76, bodyD*0.76, bodyW*0.96, bodyD*0.96)

	// Side ventilation louvers on lower chassis
	ventW := bodyW * 0.22
	ventH := 0.007
	for i := 0; i < 3; i++ {
		vy := lay.apronBotY + lowerH*0.35 + float64(i)*0.013
		mats.recess.addBox(0, vy, bodyD*0.44, ventW, ventH, 0.012)
		mats.recess.addBox(0, vy, -bodyD*0.44, ventW, ventH, 0.012)
	}

	// 5. Four flush pull-out chip drawers with chrome pulls
	mmhjgAddPullOutDrawers(mats, lay, rng, "automatic")

	// 6. Heavy central pedestal base grounded cleanly at y = 0
	pedH := lay.apronBotY
	plinthH := math.Min(pedH*0.14, 0.068)
	padH := 0.010
	plinthW := mmhjgClamp(lay.w*0.54, 0.30, 0.60)
	plinthD := mmhjgClamp(lay.d*0.54, 0.30, 0.60)
	colTopR := mmhjgClamp(math.Min(lay.w, lay.d)*0.16, 0.09, 0.19)
	colBotR := colTopR * 1.18

	// 4 low leveling rubber pads at y = 0
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			mats.recess.addCylinder(
				mmhjgVec3{sx * plinthW * 0.40, 0, sz * plinthD * 0.40},
				mmhjgVec3{sx * plinthW * 0.40, padH, sz * plinthD * 0.40},
				0.026, 0.028, 12, true, true,
			)
		}
	}
	// Weighted stepped floor plinth
	mats.trim.addBox(0, padH+plinthH*0.35, 0, plinthW, plinthH*0.70, plinthD)
	mats.frame.addBox(0, padH+plinthH*0.85, 0, plinthW*0.82, plinthH*0.38, plinthD*0.82)
	// Brushed chrome floor trim collar
	mats.metal.addBox(0, padH+plinthH*0.18, 0, plinthW+0.010, 0.012, plinthD+0.010)

	// Octagonal tapered central pedestal column
	mats.frame.addCylinder(
		mmhjgVec3{0, padH + plinthH, 0},
		mmhjgVec3{0, pedH, 0},
		colBotR, colTopR, 8, true, true,
	)
	// Vertical brushed chrome accent flutes on 4 sides of pedestal column
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		rMid := (colBotR + colTopR) * 0.48
		fx := math.Cos(ang) * rMid
		fz := math.Sin(ang) * rMid
		mats.metal.addCylinder(
			mmhjgVec3{fx, padH + plinthH + 0.015, fz},
			mmhjgVec3{fx * (colTopR / colBotR), pedH - 0.015, fz * (colTopR / colBotR)},
			0.010, 0.009, 8, true, true,
		)
	}

	// 7. Recessed central electric dice-spinner console (center of felt at x=0, z=0)
	cR := lay.consoleRad
	cH := 0.010
	// Outer dark acrylic square-bezel elevator hatch
	mats.trim.addBox(0, lay.feltY+cH*0.42, 0, cR*2.05, cH*0.84, cR*2.05)
	// Brushed chrome circular outer ring
	mats.metal.addCylinder(
		mmhjgVec3{0, lay.feltY + cH*0.4, 0},
		mmhjgVec3{0, lay.feltY + cH*1.05, 0},
		cR*0.86, cR*0.82, 24, false, true,
	)
	// Glowing LED ring & digital center spinner display (emissive when -lit=true)
	mats.display.addCylinder(
		mmhjgVec3{0, lay.feltY + cH*0.85, 0},
		mmhjgVec3{0, lay.feltY + cH*1.12, 0},
		cR*0.74, cR*0.72, 24, false, true,
	)
	// Dark recessed central dice spinner dish
	mats.recess.addCylinder(
		mmhjgVec3{0, lay.feltY + cH*0.75, 0},
		mmhjgVec3{0, lay.feltY + cH*1.16, 0},
		cR*0.48, cR*0.48, 20, false, true,
	)
	// 4 directional crimson dice-roll buttons (N/S/E/W)
	btnDist := cR * 0.80
	btnR := cR * 0.11
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		bx := math.Cos(ang) * btnDist
		bz := math.Sin(ang) * btnDist
		mats.accent.addCylinder(
			mmhjgVec3{bx, lay.feltY + cH*0.8, bz},
			mmhjgVec3{bx, lay.feltY + cH*1.45, bz},
			btnR, btnR*0.88, 12, false, true,
		)
	}
}

// ============================================================================
// Style 3: Outdoor Varnished Bamboo Teahouse Folding-Style Mahjong Table
// ============================================================================

func mmhjgBuildTeahouse(mats *mmhjgMaterialSet, lay mmhjgLayout, rng *mmhjgRNG) {
	hw := lay.w * 0.5
	hd := lay.d * 0.5

	// 1. Courtyard moss-green playing mat
	mmhjgAddFeltDeck(mats, lay)

	// 2. Segmented bamboo perimeter rails with raised node rings and rattan corner lashings
	poleR := mmhjgClamp(lay.railW*0.42, 0.018, 0.040)
	poleY := lay.h - poleR*0.72
	// North & South bamboo poles
	mmhjgAddBambooPole(mats, mmhjgVec3{-hw + poleR*0.4, poleY, hd - poleR}, mmhjgVec3{hw - poleR*0.4, poleY, hd - poleR}, poleR, 4)
	mmhjgAddBambooPole(mats, mmhjgVec3{-hw + poleR*0.4, poleY, -hd + poleR}, mmhjgVec3{hw - poleR*0.4, poleY, -hd + poleR}, poleR, 4)
	// East & West bamboo poles
	mmhjgAddBambooPole(mats, mmhjgVec3{hw - poleR, poleY, -hd + poleR*0.4}, mmhjgVec3{hw - poleR, poleY, hd - poleR*0.4}, poleR, 4)
	mmhjgAddBambooPole(mats, mmhjgVec3{-hw + poleR, poleY, -hd + poleR*0.4}, mmhjgVec3{-hw + poleR, poleY, hd - poleR*0.4}, poleR, 4)

	// Under-deck bamboo apron frame
	apronW := lay.w - poleR*2.2
	apronD := lay.d - poleR*2.2
	mats.frame.addBox(0, lay.apronBotY+lay.apronH*0.45, 0, apronW, lay.apronH*0.82, apronD)

	// 3. Compact bamboo side drawers
	mmhjgAddPullOutDrawers(mats, lay, rng, "teahouse")

	// 4. Corner rattan-bound coaster shelves + weathered bronze corner brackets
	coasterSize := mmhjgClamp(lay.railW*1.38, 0.075, 0.13)
	coasterH := 0.012
	coasterY := lay.h + coasterH*0.25
	corners := [4][2]float64{
		{hw - coasterSize*0.36, hd - coasterSize*0.36},
		{-hw + coasterSize*0.36, hd - coasterSize*0.36},
		{hw - coasterSize*0.36, -hd + coasterSize*0.36},
		{-hw + coasterSize*0.36, -hd + coasterSize*0.36},
	}
	for _, c := range corners {
		cx, cz := c[0], c[1]
		// Rattan corner binding block
		mats.trim.addBox(cx, coasterY, cz, coasterSize, coasterH, coasterSize)
		// Weathered bronze corner reinforcement bracket underneath
		mats.metal.addBox(cx, lay.h-poleR*1.35, cz, coasterSize*0.72, 0.008, coasterSize*0.72)
	}

	// 5. Folding-style splayed bamboo legs with X-cross braces and bronze pivot pins
	legR := mmhjgClamp(math.Min(lay.w, lay.d)*0.024, 0.014, 0.028)
	topOffX := apronW*0.5 - legR*1.6
	topOffZ := apronD*0.5 - legR*1.6
	botOffX := topOffX * 1.08
	botOffZ := topOffZ * 1.08
	legTopY := lay.apronBotY + 0.012
	capH := 0.032

	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			pTop := mmhjgVec3{sx * topOffX, legTopY, sz * topOffZ}
			pBot := mmhjgVec3{sx * botOffX, capH * 0.5, sz * botOffZ}
			mmhjgAddBambooPole(mats, pBot, pTop, legR, 3)
			// Weathered bronze foot cap grounded at y = 0
			mats.metal.addCylinder(
				mmhjgVec3{sx * botOffX, 0, sz * botOffZ},
				mmhjgVec3{sx * botOffX, capH, sz * botOffZ},
				legR*1.12, legR*1.08, 12, true, true,
			)
		}
	}

	// Crossed X-braces on East/West and North/South sides + bronze center pivot pins
	braceR := legR * 0.62
	braceHiY := legTopY * 0.84
	braceLoY := legTopY * 0.22
	midY := (braceHiY + braceLoY) * 0.5
	for _, sz := range []float64{-1, 1} {
		zMid := sz * (topOffZ + botOffZ) * 0.5
		mmhjgAddBambooPole(mats, mmhjgVec3{-topOffX, braceHiY, sz * topOffZ}, mmhjgVec3{botOffX, braceLoY, sz * botOffZ}, braceR, 2)
		mmhjgAddBambooPole(mats, mmhjgVec3{topOffX, braceHiY, sz * topOffZ}, mmhjgVec3{-botOffX, braceLoY, sz * botOffZ}, braceR, 2)
		// Bronze folding pivot pin at X-intersection
		mats.metal.addCylinder(
			mmhjgVec3{0, midY, zMid - braceR*1.6},
			mmhjgVec3{0, midY, zMid + braceR*1.6},
			braceR*0.65, braceR*0.65, 10, true, true,
		)
	}
	for _, sx := range []float64{-1, 1} {
		xMid := sx * (topOffX + botOffX) * 0.5
		mmhjgAddBambooPole(mats, mmhjgVec3{sx * topOffX, braceHiY, -topOffZ}, mmhjgVec3{sx * botOffX, braceLoY, botOffZ}, braceR, 2)
		mmhjgAddBambooPole(mats, mmhjgVec3{sx * topOffX, braceHiY, topOffZ}, mmhjgVec3{sx * botOffX, braceLoY, -botOffZ}, braceR, 2)
		mats.metal.addCylinder(
			mmhjgVec3{xMid - braceR*1.6, midY, 0},
			mmhjgVec3{xMid + braceR*1.6, midY, 0},
			braceR*0.65, braceR*0.65, 10, true, true,
		)
	}

	// 6. Porcelain teapot on NE corner coaster + 4 handleless porcelain teacups with oolong tea
	coasterTopY := coasterY + coasterH*0.5
	cupR := mmhjgClamp(coasterSize*0.24, 0.018, 0.030)
	cupH := cupR * 1.45
	for idx, c := range corners {
		cx, cz := c[0], c[1]
		cupX, cupZ := cx, cz
		if idx == 2 { // NE corner (+X, -Z): place teapot alongside teacup
			potR := cupR * 1.75
			mmhjgAddTeapot(mats, cx-coasterSize*0.18, coasterTopY, cz+coasterSize*0.14, potR)
			cupX = cx + coasterSize*0.24
			cupZ = cz - coasterSize*0.22
		}
		mmhjgAddTeacup(mats, cupX, coasterTopY, cupZ, cupR, cupH)
	}
}

func mmhjgAddBambooPole(mats *mmhjgMaterialSet, p0, p1 mmhjgVec3, radius float64, segments int) {
	mats.frame.addCylinder(p0, p1, radius, radius, 12, true, true)
	if segments < 2 {
		return
	}
	dir := mmhjgSub(p1, p0)
	length := mmhjgLen(dir)
	if length < 1e-6 {
		return
	}
	unitDir := mmhjgScale(dir, 1.0/length)
	nodeThick := math.Min(radius*0.45, length*0.04)
	for i := 1; i < segments; i++ {
		t := float64(i) / float64(segments)
		c := mmhjgAdd(p0, mmhjgScale(dir, t))
		n0 := mmhjgSub(c, mmhjgScale(unitDir, nodeThick*0.5))
		n1 := mmhjgAdd(c, mmhjgScale(unitDir, nodeThick*0.5))
		mats.trim.addCylinder(n0, n1, radius*1.12, radius*1.12, 12, true, true)
	}
}

func mmhjgAddTeacup(mats *mmhjgMaterialSet, cx, baseY, cz, r, h float64) {
	// Woven coaster disc
	mats.trim.addCylinder(
		mmhjgVec3{cx, baseY, cz},
		mmhjgVec3{cx, baseY + 0.003, cz},
		r*1.28, r*1.28, 14, true, true,
	)
	y0 := baseY + 0.003
	// Foot ring
	mats.display.addCylinder(mmhjgVec3{cx, y0, cz}, mmhjgVec3{cx, y0 + h*0.14, cz}, r*0.64, r*0.72, 14, true, false)
	// Cup body flaring smoothly to rim
	mats.display.addCylinder(mmhjgVec3{cx, y0 + h*0.14, cz}, mmhjgVec3{cx, y0 + h*0.72, cz}, r*0.72, r*0.98, 16, false, false)
	mats.display.addCylinder(mmhjgVec3{cx, y0 + h*0.72, cz}, mmhjgVec3{cx, y0 + h, cz}, r*0.98, r*1.04, 16, false, true)
	// Warm amber oolong tea surface inside the cup
	mats.accent.addCylinder(
		mmhjgVec3{cx, y0 + h*0.78, cz},
		mmhjgVec3{cx, y0 + h*0.84, cz},
		r*0.86, r*0.88, 14, false, true,
	)
}

func mmhjgAddTeapot(mats *mmhjgMaterialSet, cx, baseY, cz, r float64) {
	h := r * 1.45
	// Base foot
	mats.display.addCylinder(mmhjgVec3{cx, baseY, cz}, mmhjgVec3{cx, baseY + h*0.12, cz}, r*0.65, r*0.80, 16, true, false)
	// Rounded belly (3 stacked frustums)
	mats.display.addCylinder(mmhjgVec3{cx, baseY + h*0.12, cz}, mmhjgVec3{cx, baseY + h*0.46, cz}, r*0.80, r*1.04, 16, false, false)
	mats.display.addCylinder(mmhjgVec3{cx, baseY + h*0.46, cz}, mmhjgVec3{cx, baseY + h*0.78, cz}, r*1.04, r*0.86, 16, false, false)
	mats.display.addCylinder(mmhjgVec3{cx, baseY + h*0.78, cz}, mmhjgVec3{cx, baseY + h*0.92, cz}, r*0.86, r*0.60, 16, false, true)
	// Domed lid + amber-lacquer finial knob
	mats.display.addCylinder(mmhjgVec3{cx, baseY + h*0.92, cz}, mmhjgVec3{cx, baseY + h*1.06, cz}, r*0.58, r*0.26, 14, false, true)
	mats.accent.addCylinder(mmhjgVec3{cx, baseY + h*1.06, cz}, mmhjgVec3{cx, baseY + h*1.18, cz}, r*0.16, r*0.20, 10, true, true)
	// Tapered spout pointing outward (+X, +Z)
	mats.display.addCylinder(
		mmhjgVec3{cx + r*0.75, baseY + h*0.36, cz + r*0.25},
		mmhjgVec3{cx + r*1.58, baseY + h*0.86, cz + r*0.52},
		r*0.24, r*0.12, 10, true, true,
	)
	// Arched handle opposite the spout (-X, -Z)
	propkit.Handle([]propkit.Vec{
		{cx - r*0.78, baseY + h*0.74, cz - r*0.26},
		{cx - r*1.36, baseY + h*0.54, cz - r*0.44},
		{cx - r*0.80, baseY + h*0.26, cz - r*0.26},
	}, 6, 8, r*0.11, r*0.11, 0.4).AppendTo(&mats.display.positions, &mats.display.normals, &mats.display.uvs, &mats.display.indices)
}

// ============================================================================
// Mid-Game Mahjong Tile Layout: 4 Walls, Standing Hands, Discards, Wind & Dice
// ============================================================================

func mmhjgBuildMahjongTiles(mats *mmhjgMaterialSet, lay mmhjgLayout, style string, rng *mmhjgRNG) {
	minPlay := math.Min(lay.playW, lay.playD)
	tileW := mmhjgClamp(minPlay*0.034, 0.010, 0.032)
	tileH := tileW * 1.32
	tileT := tileW * 0.72
	y0 := lay.feltY

	// 1. Four double-stacked tile walls (face-down: jade/emerald back on top)
	wallStacks := 14
	wallDistX := lay.playW * 0.30
	wallDistZ := lay.playD * 0.30
	// Pick one wall side to have a mid-game drawn gap
	gapSide := int(rng.next() % 4)
	gapStart := 3 + int(rng.next()%4)
	gapLen := 3 + int(rng.next()%3)

	for side := 0; side < 4; side++ {
		var yaw, dist float64
		switch side {
		case 0: // South
			yaw, dist = 0, wallDistZ
		case 1: // East
			yaw, dist = math.Pi*0.5, wallDistX
		case 2: // North
			yaw, dist = math.Pi, wallDistZ
		case 3: // West
			yaw, dist = -math.Pi*0.5, wallDistX
		}
		totalLen := float64(wallStacks) * (tileW * 1.03)
		for i := 0; i < wallStacks; i++ {
			if side == gapSide && i >= gapStart && i < gapStart+gapLen {
				continue
			}
			u := -totalLen*0.5 + (float64(i)+0.5)*(tileW*1.03)
			jitterU := (rng.float64() - 0.5) * tileW * 0.04
			jitterV := (rng.float64() - 0.5) * tileW * 0.04
			px, pz := mmhjgRotOffset(0, 0, u+jitterU, dist+jitterV, yaw)
			// Bottom tile in stack (face down)
			mmhjgAddTileFlat(mats, px, y0, pz, tileW, tileH, tileT, yaw, false, false)
			// Top tile in stack (occasionally missing right next to the break)
			if !(side == gapSide && i == gapStart+gapLen && rng.float64() < 0.6) {
				mmhjgAddTileFlat(mats, px, y0+tileT, pz, tileW, tileH, tileT, yaw, false, false)
			}
		}
	}

	// 2. Four player racks + 13 standing tiles + exposed melded triplet per player
	handDistX := lay.playW * 0.435
	handDistZ := lay.playD * 0.435
	for side := 0; side < 4; side++ {
		var yaw, dist float64
		switch side {
		case 0:
			yaw, dist = 0, handDistZ
		case 1:
			yaw, dist = math.Pi*0.5, handDistX
		case 2:
			yaw, dist = math.Pi, handDistZ
		case 3:
			yaw, dist = -math.Pi*0.5, handDistX
		}
		// Player rack rail behind standing hand
		rackLen := 13.8 * tileW
		rx, rz := mmhjgRotOffset(0, 0, -tileW*0.6, dist+tileT*0.75, yaw)
		mmhjgAddBoxYaw(mats.trim, rx, y0+tileH*0.18, rz, rackLen, tileH*0.36, tileT*0.55, yaw)

		// 13 standing tiles (emerald back facing center, ivory face facing player)
		handCount := 13
		handLen := float64(handCount) * (tileW * 1.03)
		for i := 0; i < handCount; i++ {
			u := -handLen*0.55 + (float64(i)+0.5)*(tileW*1.03)
			px, pz := mmhjgRotOffset(0, 0, u, dist, yaw)
			mmhjgAddTileStanding(mats, px, y0, pz, tileW, tileH, tileT, yaw)
		}

		// Exposed melded triplet (pung) laid face-up to the player's right
		for m := 0; m < 3; m++ {
			u := handLen*0.48 + (float64(m)+0.8)*(tileW*1.05)
			px, pz := mmhjgRotOffset(0, 0, u, dist-tileH*0.12, yaw)
			mmhjgAddTileFlat(mats, px, y0, pz, tileW, tileH, tileT, yaw, true, true)
		}
	}

	// 3. Central discard grid (face-up tiles with red pip accents)
	// Avoid overlapping the automatic center console
	minClear := lay.consoleRad*1.12 + tileH*0.65
	if minClear < tileH*0.8 {
		minClear = tileH * 0.8
	}
	maxClearX := wallDistX - tileH*1.15
	maxClearZ := wallDistZ - tileH*1.15
	for side := 0; side < 4; side++ {
		var yaw, maxDist float64
		switch side {
		case 0:
			yaw, maxDist = 0, maxClearZ
		case 1:
			yaw, maxDist = math.Pi*0.5, maxClearX
		case 2:
			yaw, maxDist = math.Pi, maxClearZ
		case 3:
			yaw, maxDist = -math.Pi*0.5, maxClearX
		}
		if maxDist <= minClear {
			continue
		}
		cols := 5
		rows := 2
		if style == "automatic" {
			rows = 1
		}
		for r := 0; r < rows; r++ {
			dist := minClear + float64(r)*(tileH*1.08)
			if dist > maxDist {
				break
			}
			for c := 0; c < cols; c++ {
				if r == rows-1 && c >= 3 && rng.float64() < 0.45 {
					continue
				}
				u := -(float64(cols-1)*0.5 - float64(c)) * (tileW * 1.08)
				ju := (rng.float64() - 0.5) * tileW * 0.08
				jv := (rng.float64() - 0.5) * tileW * 0.08
				jy := (rng.float64() - 0.5) * 0.14
				px, pz := mmhjgRotOffset(0, 0, u+ju, dist+jv, yaw)
				mmhjgAddTileFlat(mats, px, y0, pz, tileW, tileH, tileT, yaw+jy, true, true)
			}
		}
	}

	// 4. Wind-indicator cube in holder near East corner
	windSize := tileW * 1.15
	wx := lay.playW * 0.36
	wz := lay.playD * 0.36
	mats.trim.addBox(wx, y0+windSize*0.24, wz, windSize*1.26, windSize*0.48, windSize*1.26)
	mats.tileIvory.addBox(wx, y0+windSize*0.55, wz, windSize, windSize, windSize)
	mats.accent.addBox(wx, y0+windSize*1.06, wz, windSize*0.52, 0.002, windSize*0.52)

	// 5. Pair of 6-sided dice
	dieSize := tileW * 0.72
	var d1x, d1z, d2x, d2z, dieY float64
	if style == "automatic" {
		// Inside central dice spinner dish
		dieY = y0 + 0.0116
		d1x, d1z = -dieSize*0.85, dieSize*0.25
		d2x, d2z = dieSize*0.80, -dieSize*0.30
	} else {
		dieY = y0
		d1x = (rng.float64() - 0.5) * tileW * 1.6
		d1z = (rng.float64() - 0.5) * tileW * 1.6
		d2x = d1x + dieSize*1.65
		d2z = d1z - dieSize*0.70
	}
	mmhjgAddDie(mats, d1x, dieY, d1z, dieSize, 0.25+rng.float64()*0.5)
	mmhjgAddDie(mats, d2x, dieY, d2z, dieSize, -0.40+rng.float64()*0.5)
}

// mmhjgAddTileFlat adds a two-tone mahjong tile lying flat on y0.
func mmhjgAddTileFlat(mats *mmhjgMaterialSet, cx, y0, cz, w, h, t, yaw float64, faceUp, withPips bool) {
	ivoryT := t * 0.62
	backT := t * 0.38
	if faceUp {
		// Colored back on bottom, ivory face on top
		mmhjgAddBoxYaw(mats.tileBack, cx, y0+backT*0.5, cz, w, backT, h, yaw)
		mmhjgAddBoxYaw(mats.tileIvory, cx, y0+backT+ivoryT*0.5, cz, w, ivoryT, h, yaw)
		if withPips {
			// Two small crimson suit pip bars on the top face
			px1, pz1 := mmhjgRotOffset(cx, cz, 0, -h*0.16, yaw)
			px2, pz2 := mmhjgRotOffset(cx, cz, 0, h*0.16, yaw)
			mmhjgAddBoxYaw(mats.accent, px1, y0+t+0.0008, pz1, w*0.42, 0.0016, h*0.14, yaw)
			mmhjgAddBoxYaw(mats.accent, px2, y0+t+0.0008, pz2, w*0.34, 0.0016, h*0.14, yaw)
		}
	} else {
		// Ivory face on bottom, jade/emerald back on top
		mmhjgAddBoxYaw(mats.tileIvory, cx, y0+ivoryT*0.5, cz, w, ivoryT, h, yaw)
		mmhjgAddBoxYaw(mats.tileBack, cx, y0+ivoryT+backT*0.5, cz, w, backT, h, yaw)
	}
}

// mmhjgAddTileStanding adds a standing two-tone mahjong tile (jade back toward -Z local / center, ivory face toward +Z local / player).
func mmhjgAddTileStanding(mats *mmhjgMaterialSet, cx, y0, cz, w, h, t, yaw float64) {
	ivoryT := t * 0.62
	backT := t * 0.38
	// Back half (-Z local, facing table center)
	bx, bz := mmhjgRotOffset(cx, cz, 0, -ivoryT*0.5, yaw)
	mmhjgAddBoxYaw(mats.tileBack, bx, y0+h*0.5, bz, w, h, backT, yaw)
	// Ivory face half (+Z local, facing player)
	fx, fz := mmhjgRotOffset(cx, cz, 0, backT*0.5, yaw)
	mmhjgAddBoxYaw(mats.tileIvory, fx, y0+h*0.5, fz, w, h, ivoryT, yaw)
}

func mmhjgAddDie(mats *mmhjgMaterialSet, cx, y0, cz, size, yaw float64) {
	mmhjgAddBoxYaw(mats.tileIvory, cx, y0+size*0.5, cz, size, size, size, yaw)
	pip := size * 0.22
	// Center red 1-pip on top face
	mmhjgAddBoxYaw(mats.accent, cx, y0+size+0.0006, cz, pip, 0.0012, pip, yaw)
}

// ============================================================================
// Geometry Primitives, Math, RNG, and Atomic File Writer
// ============================================================================

type mmhjgVec3 struct {
	x, y, z float64
}

func mmhjgAdd(a, b mmhjgVec3) mmhjgVec3 {
	return mmhjgVec3{a.x + b.x, a.y + b.y, a.z + b.z}
}

func mmhjgSub(a, b mmhjgVec3) mmhjgVec3 {
	return mmhjgVec3{a.x - b.x, a.y - b.y, a.z - b.z}
}

func mmhjgScale(a mmhjgVec3, s float64) mmhjgVec3 {
	return mmhjgVec3{a.x * s, a.y * s, a.z * s}
}

func mmhjgCross(a, b mmhjgVec3) mmhjgVec3 {
	return mmhjgVec3{
		a.y*b.z - a.z*b.y,
		a.z*b.x - a.x*b.z,
		a.x*b.y - a.y*b.x,
	}
}

func mmhjgLen(a mmhjgVec3) float64 {
	return math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z)
}

func mmhjgUnit(a mmhjgVec3) mmhjgVec3 {
	l := mmhjgLen(a)
	if l < 1e-12 {
		return mmhjgVec3{0, 1, 0}
	}
	return mmhjgVec3{a.x / l, a.y / l, a.z / l}
}

func mmhjgOrthoBasis(axis mmhjgVec3) (mmhjgVec3, mmhjgVec3, mmhjgVec3) {
	w := mmhjgUnit(axis)
	ref := mmhjgVec3{0, 1, 0}
	if math.Abs(w.y) > 0.9 {
		ref = mmhjgVec3{1, 0, 0}
	}
	u := mmhjgUnit(mmhjgCross(ref, w))
	v := mmhjgCross(w, u)
	return u, v, w
}

func mmhjgRotOffset(cx, cz, dx, dz, yaw float64) (float64, float64) {
	c, s := math.Cos(yaw), math.Sin(yaw)
	return cx + dx*c + dz*s, cz - dx*s + dz*c
}

type mmhjgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mmhjgSubmesh) addVertex(x, y, z, nx, ny, nz, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	n := mmhjgUnit(mmhjgVec3{nx, ny, nz})
	m.positions = append(m.positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.x), Y: float32(n.y), Z: float32(n.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmhjgSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mmhjgSubmesh) addQuad(p0, p1, p2, p3 mmhjgVec3, n mmhjgVec3) {
	i0 := m.addVertex(p0.x, p0.y, p0.z, n.x, n.y, n.z, 0, 0)
	i1 := m.addVertex(p1.x, p1.y, p1.z, n.x, n.y, n.z, 1, 0)
	i2 := m.addVertex(p2.x, p2.y, p2.z, n.x, n.y, n.z, 1, 1)
	i3 := m.addVertex(p3.x, p3.y, p3.z, n.x, n.y, n.z, 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mmhjgSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	mmhjgAddBoxYaw(m, cx, cy, cz, sx, sy, sz, 0)
}

func mmhjgAddBoxYaw(m *mmhjgSubmesh, cx, cy, cz, sx, sy, sz, yaw float64) {
	if sx <= 1e-8 || sy <= 1e-8 || sz <= 1e-8 {
		return
	}
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	c, s := math.Cos(yaw), math.Sin(yaw)
	xf := func(x, y, z float64) mmhjgVec3 {
		return mmhjgVec3{
			x: cx + x*c + z*s,
			y: cy + y,
			z: cz - x*s + z*c,
		}
	}
	xn := func(nx, ny, nz float64) mmhjgVec3 {
		return mmhjgVec3{
			x: nx*c + nz*s,
			y: ny,
			z: -nx*s + nz*c,
		}
	}

	// +Z front
	m.addQuad(xf(-hx, -hy, hz), xf(hx, -hy, hz), xf(hx, hy, hz), xf(-hx, hy, hz), xn(0, 0, 1))
	// -Z back
	m.addQuad(xf(hx, -hy, -hz), xf(-hx, -hy, -hz), xf(-hx, hy, -hz), xf(hx, hy, -hz), xn(0, 0, -1))
	// +X right
	m.addQuad(xf(hx, -hy, hz), xf(hx, -hy, -hz), xf(hx, hy, -hz), xf(hx, hy, hz), xn(1, 0, 0))
	// -X left
	m.addQuad(xf(-hx, -hy, -hz), xf(-hx, -hy, hz), xf(-hx, hy, hz), xf(-hx, hy, -hz), xn(-1, 0, 0))
	// +Y top
	m.addQuad(xf(-hx, hy, hz), xf(hx, hy, hz), xf(hx, hy, -hz), xf(-hx, hy, -hz), xn(0, 1, 0))
	// -Y bottom
	m.addQuad(xf(-hx, -hy, -hz), xf(hx, -hy, -hz), xf(hx, -hy, hz), xf(-hx, -hy, hz), xn(0, -1, 0))
}

func mmhjgAddTaperedSquarePost(m *mmhjgSubmesh, cx, cz, y0, y1, wBot, wTop float64) {
	mmhjgAddFrustumBox(m, cx, y0, y1, wBot, wBot, wTop, wTop, cz)
}

func mmhjgAddFrustumBox(m *mmhjgSubmesh, cx, y0, y1, w0, d0, w1, d1 float64, czOpt ...float64) {
	cz := 0.0
	if len(czOpt) > 0 {
		cz = czOpt[0]
	}
	if y1-y0 <= 1e-8 {
		return
	}
	hx0, hz0 := w0*0.5, d0*0.5
	hx1, hz1 := w1*0.5, d1*0.5

	b0 := mmhjgVec3{cx - hx0, y0, cz + hz0}
	b1 := mmhjgVec3{cx + hx0, y0, cz + hz0}
	b2 := mmhjgVec3{cx + hx0, y0, cz - hz0}
	b3 := mmhjgVec3{cx - hx0, y0, cz - hz0}

	t0 := mmhjgVec3{cx - hx1, y1, cz + hz1}
	t1 := mmhjgVec3{cx + hx1, y1, cz + hz1}
	t2 := mmhjgVec3{cx + hx1, y1, cz - hz1}
	t3 := mmhjgVec3{cx - hx1, y1, cz - hz1}

	quadAuto := func(p0, p1, p2, p3 mmhjgVec3) {
		n := mmhjgUnit(mmhjgCross(mmhjgSub(p1, p0), mmhjgSub(p2, p0)))
		m.addQuad(p0, p1, p2, p3, n)
	}
	quadAuto(b0, b1, t1, t0) // +Z
	quadAuto(b1, b2, t2, t1) // +X
	quadAuto(b2, b3, t3, t2) // -Z
	quadAuto(b3, b0, t0, t3) // -X
	m.addQuad(t0, t1, t2, t3, mmhjgVec3{0, 1, 0})
	m.addQuad(b3, b2, b1, b0, mmhjgVec3{0, -1, 0})
}

func (m *mmhjgSubmesh) addCylinder(p0, p1 mmhjgVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := mmhjgSub(p1, p0)
	length := mmhjgLen(axis)
	if length < 1e-8 {
		return
	}
	u, v, w := mmhjgOrthoBasis(axis)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := t * 2 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := mmhjgAdd(mmhjgScale(u, ca), mmhjgScale(v, sa))
		n := mmhjgUnit(mmhjgAdd(radial, mmhjgScale(w, slope)))

		v0 := mmhjgAdd(p0, mmhjgScale(radial, r0))
		v1 := mmhjgAdd(p1, mmhjgScale(radial, r1))
		ring0[i] = m.addVertex(v0.x, v0.y, v0.z, n.x, n.y, n.z, t, 0)
		ring1[i] = m.addVertex(v1.x, v1.y, v1.z, n.x, n.y, n.z, t, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		n0 := mmhjgScale(w, -1)
		cIdx := m.addVertex(p0.x, p0.y, p0.z, n0.x, n0.y, n0.z, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := mmhjgAdd(p0, mmhjgAdd(mmhjgScale(u, ca*r0), mmhjgScale(v, sa*r0)))
			capVerts[i] = m.addVertex(pt.x, pt.y, pt.z, n0.x, n0.y, n0.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[i+1], capVerts[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		cIdx := m.addVertex(p1.x, p1.y, p1.z, w.x, w.y, w.z, 0.5, 0.5)
		capVerts := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) / float64(segs) * 2 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			pt := mmhjgAdd(p1, mmhjgAdd(mmhjgScale(u, ca*r1), mmhjgScale(v, sa*r1)))
			capVerts[i] = m.addVertex(pt.x, pt.y, pt.z, w.x, w.y, w.z, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(cIdx, capVerts[i], capVerts[i+1])
		}
	}
}

type mmhjgRNG struct {
	state uint64
}

func mmhjgNewRNG(seed int64) *mmhjgRNG {
	s := uint64(seed)
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &mmhjgRNG{state: s}
}

func (r *mmhjgRNG) next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mmhjgRNG) float64() float64 {
	return float64(r.next()>>11) / float64(uint64(1)<<53)
}

func mmhjgClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mmhjgCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		}
	}
	return v
}

func mmhjgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshmahjong-*.tmp")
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
