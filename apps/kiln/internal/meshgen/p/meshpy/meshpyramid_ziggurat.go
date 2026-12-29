package meshpy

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

// mzgrtCommand builds the mesopotamian, mayan-jungle and obsidian styles of kiln gen mesh pyramid, the models kiln gen mesh ziggurat made before it was merged into pyramid.
var mzgrtCommand = &clikit.Command{
	Name:   "meshpyramid",
	Define: mzgrtDefine,
}

const (
	mzgrtDefaultStyle = "mesopotamian"
	mzgrtDefaultTiers = 4
	mzgrtMinTiers     = 3
	mzgrtMaxTiers     = 7
	mzgrtDefaultSeed  = int64(1)
	mzgrtMinWidth     = 6.0
	mzgrtMaxWidth     = 80.0
	mzgrtMinDepth     = 6.0
	mzgrtMaxDepth     = 80.0
	mzgrtMinHeight    = 4.0
	mzgrtMaxHeight    = 50.0
)

type mzgrtOptions struct {
	Style  string
	Width  float64
	Depth  float64
	Height float64
	Tiers  int
	Lit    bool
	Seed   int64
}

type mzgrtReport struct {
	Output    string     `json:"output,omitempty"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Tiers     int        `json:"tiers"`
	Lit       bool       `json:"lit"`
	Seed      int64      `json:"seed"`
	Materials []string   `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mzgrtResult struct {
	clikit.Result
	mzgrtReport
}

func mzgrtDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		tiers   int
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mzgrtDefaultStyle, "ziggurat `style`: mesopotamian, mayan, or obsidian")
	fs.Float64Var(&width, "width", 0, "base footprint `width` in meters (0 uses style default; 6.0..80.0)")
	fs.Float64Var(&depth, "depth", 0, "base footprint `depth` in meters (0 uses style default; 6.0..80.0)")
	fs.Float64Var(&height, "height", 0, "stepped pyramid `height` in meters excluding roof-comb/spire (0 uses style default; 4.0..50.0)")
	fs.IntVar(&tiers, "tiers", mzgrtDefaultTiers, "number of stepped pyramid `tiers` (3..7)")
	fs.BoolVar(&lit, "lit", true, "include glowing summit sanctuary braziers and arcane portal runes")
	fs.Int64Var(&seed, "seed", mzgrtDefaultSeed, "deterministic PRNG `seed` for weathering, moss, and masonry variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pyramid takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pyramid needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !mzgrtValidStyle(style) {
			return clikit.Usagef("-style must be mesopotamian, mayan, or obsidian, got %q", style)
		}

		if width != 0 && (math.IsNaN(width) || math.IsInf(width, 0) || width < mzgrtMinWidth || width > mzgrtMaxWidth) {
			return clikit.Usagef("-width must be 0 or in [%v, %v], got %v", mzgrtMinWidth, mzgrtMaxWidth, width)
		}
		if depth != 0 && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mzgrtMinDepth || depth > mzgrtMaxDepth) {
			return clikit.Usagef("-depth must be 0 or in [%v, %v], got %v", mzgrtMinDepth, mzgrtMaxDepth, depth)
		}
		if height != 0 && (math.IsNaN(height) || math.IsInf(height, 0) || height < mzgrtMinHeight || height > mzgrtMaxHeight) {
			return clikit.Usagef("-height must be 0 or in [%v, %v], got %v", mzgrtMinHeight, mzgrtMaxHeight, height)
		}
		if tiers < mzgrtMinTiers || tiers > mzgrtMaxTiers {
			return clikit.Usagef("-tiers must be in [%d, %d], got %d", mzgrtMinTiers, mzgrtMaxTiers, tiers)
		}

		opts := mzgrtOptions{
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Tiers:  tiers,
			Lit:    lit,
			Seed:   seed,
		}

		rep, err := mzgrtWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mzgrtResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshpyramid"},
			mzgrtReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, tiers=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Tiers, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mzgrtValidStyle(style string) bool {
	switch style {
	case "mesopotamian", "mayan", "obsidian":
		return true
	default:
		return false
	}
}

func mzgrtStyleDefaults(style string) (width, depth, height float64) {
	switch style {
	case "mayan":
		return 22.0, 22.0, 14.5
	case "obsidian":
		return 20.0, 20.0, 16.0
	default: // mesopotamian
		return 24.0, 20.0, 13.5
	}
}

// -----------------------------------------------------------------------------
// Material Palette
// -----------------------------------------------------------------------------

type mzgrtPalette struct {
	masonryColor   [3]float64
	masonryRough   float32
	masonryMetal   float32
	trimColor      [3]float64
	trimRough      float32
	trimMetal      float32
	sanctuaryColor [3]float64
	sanctuaryRough float32
	sanctuaryMetal float32
	metalColor     [3]float64
	metalRough     float32
	metalMetallic  float32
	foliageColor   [3]float64
	foliageRough   float32
	darkColor      [3]float64
	darkRough      float32
	glowColor      [3]float64
	glowEmit       [3]float32
}

func mzgrtPaletteForStyle(style string) mzgrtPalette {
	switch style {
	case "mayan":
		return mzgrtPalette{
			masonryColor:   mzgrtHexRGB("#8b877d"), // weathered grey limestone
			masonryRough:   0.88,
			masonryMetal:   0.02,
			trimColor:      mzgrtHexRGB("#a7a090"), // carved pale limestone & balustrades
			trimRough:      0.82,
			trimMetal:      0.02,
			sanctuaryColor: mzgrtHexRGB("#989284"), // temple stucco limestone
			sanctuaryRough: 0.84,
			sanctuaryMetal: 0.02,
			metalColor:     mzgrtHexRGB("#6d7b5e"), // patinated ceremonial bronze
			metalRough:     0.46,
			metalMetallic:  0.76,
			foliageColor:   mzgrtHexRGB("#3d5c2e"), // jungle moss & vine patches
			foliageRough:   0.92,
			darkColor:      mzgrtHexRGB("#1a1917"), // shadow portal recess & ash
			darkRough:      0.94,
			glowColor:      mzgrtHexRGB("#ffad42"), // warm ceremonial fire
			glowEmit:       [3]float32{2.8, 1.35, 0.32},
		}
	case "obsidian":
		return mzgrtPalette{
			masonryColor:   mzgrtHexRGB("#16151c"), // dark volcanic obsidian glass
			masonryRough:   0.22,
			masonryMetal:   0.14,
			trimColor:      mzgrtHexRGB("#26242f"), // carved dark basalt stairs & ribs
			trimRough:      0.48,
			trimMetal:      0.10,
			sanctuaryColor: mzgrtHexRGB("#1c1a24"), // arcane obsidian shrine
			sanctuaryRough: 0.26,
			sanctuaryMetal: 0.16,
			metalColor:     mzgrtHexRGB("#c79a42"), // gilded bronze trim
			metalRough:     0.28,
			metalMetallic:  0.92,
			foliageColor:   mzgrtHexRGB("#2e2436"),
			foliageRough:   0.85,
			darkColor:      mzgrtHexRGB("#0b0a0f"), // void portal & unlit altar
			darkRough:      0.92,
			glowColor:      mzgrtHexRGB("#d438ff"), // violet-crimson arcane summoning glow
			glowEmit:       [3]float32{2.6, 0.45, 2.9},
		}
	default: // mesopotamian
		return mzgrtPalette{
			masonryColor:   mzgrtHexRGB("#c89b66"), // warm sun-baked ochre mudbrick
			masonryRough:   0.89,
			masonryMetal:   0.01,
			trimColor:      mzgrtHexRGB("#b27d4b"), // kiln-fired terracotta coping & stairs
			trimRough:      0.83,
			trimMetal:      0.02,
			sanctuaryColor: mzgrtHexRGB("#1f4e8c"), // glazed lapis-blue brick shrine
			sanctuaryRough: 0.28,
			sanctuaryMetal: 0.08,
			metalColor:     mzgrtHexRGB("#b9863a"), // hammered Sumerian bronze & gold
			metalRough:     0.34,
			metalMetallic:  0.88,
			foliageColor:   mzgrtHexRGB("#6d6a42"),
			foliageRough:   0.90,
			darkColor:      mzgrtHexRGB("#211a14"), // portal interior & charcoal
			darkRough:      0.95,
			glowColor:      mzgrtHexRGB("#ffbb4e"), // summit fire brazier flames
			glowEmit:       [3]float32{3.0, 1.55, 0.38},
		}
	}
}

// -----------------------------------------------------------------------------
// Model Assembly & GLB Export
// -----------------------------------------------------------------------------

type mzgrtBuckets struct {
	masonry   *mzgrtSubmesh
	trim      *mzgrtSubmesh
	sanctuary *mzgrtSubmesh
	metal     *mzgrtSubmesh
	foliage   *mzgrtSubmesh
	dark      *mzgrtSubmesh
	glow      *mzgrtSubmesh
}

func mzgrtNewBuckets() *mzgrtBuckets {
	return &mzgrtBuckets{
		masonry:   &mzgrtSubmesh{},
		trim:      &mzgrtSubmesh{},
		sanctuary: &mzgrtSubmesh{},
		metal:     &mzgrtSubmesh{},
		foliage:   &mzgrtSubmesh{},
		dark:      &mzgrtSubmesh{},
		glow:      &mzgrtSubmesh{},
	}
}

func (b *mzgrtBuckets) all() []*mzgrtSubmesh {
	return []*mzgrtSubmesh{b.masonry, b.trim, b.sanctuary, b.metal, b.foliage, b.dark, b.glow}
}

func mzgrtBuildModel(opts mzgrtOptions) (*scenemodel.Built, mzgrtReport, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mzgrtDefaultStyle
	}
	if !mzgrtValidStyle(style) {
		return nil, mzgrtReport{}, fmt.Errorf("gen mesh pyramid: unsupported style %q", opts.Style)
	}

	defW, defD, defH := mzgrtStyleDefaults(style)
	width := opts.Width
	if width == 0 {
		width = defW
	}
	depth := opts.Depth
	if depth == 0 {
		depth = defD
	}
	height := opts.Height
	if height == 0 {
		height = defH
	}
	tiers := opts.Tiers
	if tiers == 0 {
		tiers = mzgrtDefaultTiers
	}

	if math.IsNaN(width) || math.IsInf(width, 0) || width < mzgrtMinWidth || width > mzgrtMaxWidth {
		return nil, mzgrtReport{}, fmt.Errorf("gen mesh pyramid: width out of range [%v, %v]: %v", mzgrtMinWidth, mzgrtMaxWidth, width)
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mzgrtMinDepth || depth > mzgrtMaxDepth {
		return nil, mzgrtReport{}, fmt.Errorf("gen mesh pyramid: depth out of range [%v, %v]: %v", mzgrtMinDepth, mzgrtMaxDepth, depth)
	}
	if math.IsNaN(height) || math.IsInf(height, 0) || height < mzgrtMinHeight || height > mzgrtMaxHeight {
		return nil, mzgrtReport{}, fmt.Errorf("gen mesh pyramid: height out of range [%v, %v]: %v", mzgrtMinHeight, mzgrtMaxHeight, height)
	}
	if tiers < mzgrtMinTiers || tiers > mzgrtMaxTiers {
		return nil, mzgrtReport{}, fmt.Errorf("gen mesh pyramid: tiers out of range [%d, %d]: %d", mzgrtMinTiers, mzgrtMaxTiers, tiers)
	}

	b := mzgrtNewBuckets()
	rng := mzgrtNewRNG(opts.Seed)

	switch style {
	case "mesopotamian":
		mzgrtBuildMesopotamian(b, rng, width, depth, height, tiers, opts.Lit)
	case "mayan":
		mzgrtBuildMayan(b, rng, width, depth, height, tiers, opts.Lit)
	case "obsidian":
		mzgrtBuildObsidian(b, rng, width, depth, height, tiers, opts.Lit)
	}

	// Ground cleanly on Y = 0.
	minY := math.Inf(1)
	for _, m := range b.all() {
		for _, p := range m.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		return nil, mzgrtReport{}, fmt.Errorf("gen mesh pyramid: style %q produced no geometry", style)
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, m := range b.all() {
			for i := range m.positions {
				m.positions[i].Y += shift
			}
		}
	}

	pal := mzgrtPaletteForStyle(style)

	type mzgrtSlot struct {
		name string
		mesh *mzgrtSubmesh
		mat  scenemodel.Material
	}

	slots := []mzgrtSlot{
		{
			name: "ziggurat_masonry",
			mesh: b.masonry,
			mat: scenemodel.Material{
				Name:      "ziggurat_masonry",
				BaseColor: math3d.Vec4{X: float32(pal.masonryColor[0]), Y: float32(pal.masonryColor[1]), Z: float32(pal.masonryColor[2]), W: 1.0},
				Roughness: pal.masonryRough,
				Metallic:  pal.masonryMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "ziggurat_trim",
			mesh: b.trim,
			mat: scenemodel.Material{
				Name:      "ziggurat_trim",
				BaseColor: math3d.Vec4{X: float32(pal.trimColor[0]), Y: float32(pal.trimColor[1]), Z: float32(pal.trimColor[2]), W: 1.0},
				Roughness: pal.trimRough,
				Metallic:  pal.trimMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "ziggurat_sanctuary",
			mesh: b.sanctuary,
			mat: scenemodel.Material{
				Name:      "ziggurat_sanctuary",
				BaseColor: math3d.Vec4{X: float32(pal.sanctuaryColor[0]), Y: float32(pal.sanctuaryColor[1]), Z: float32(pal.sanctuaryColor[2]), W: 1.0},
				Roughness: pal.sanctuaryRough,
				Metallic:  pal.sanctuaryMetal,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "ziggurat_metal",
			mesh: b.metal,
			mat: scenemodel.Material{
				Name:      "ziggurat_metal",
				BaseColor: math3d.Vec4{X: float32(pal.metalColor[0]), Y: float32(pal.metalColor[1]), Z: float32(pal.metalColor[2]), W: 1.0},
				Roughness: pal.metalRough,
				Metallic:  pal.metalMetallic,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "ziggurat_foliage",
			mesh: b.foliage,
			mat: scenemodel.Material{
				Name:      "ziggurat_foliage",
				BaseColor: math3d.Vec4{X: float32(pal.foliageColor[0]), Y: float32(pal.foliageColor[1]), Z: float32(pal.foliageColor[2]), W: 1.0},
				Roughness: pal.foliageRough,
				Metallic:  0.0,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "ziggurat_dark",
			mesh: b.dark,
			mat: scenemodel.Material{
				Name:      "ziggurat_dark",
				BaseColor: math3d.Vec4{X: float32(pal.darkColor[0]), Y: float32(pal.darkColor[1]), Z: float32(pal.darkColor[2]), W: 1.0},
				Roughness: pal.darkRough,
				Metallic:  0.02,
				AlphaMode: render3d.AlphaOpaque,
			},
		},
		{
			name: "ziggurat_glow",
			mesh: b.glow,
			mat: scenemodel.Material{
				Name:      "ziggurat_glow",
				BaseColor: math3d.Vec4{X: float32(pal.glowColor[0]), Y: float32(pal.glowColor[1]), Z: float32(pal.glowColor[2]), W: 1.0},
				Roughness: 0.16,
				Metallic:  0.0,
				Emissive:  math3d.Vec3{X: pal.glowEmit[0], Y: pal.glowEmit[1], Z: pal.glowEmit[2]},
				AlphaMode: render3d.AlphaOpaque,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	var nextID uint32
	for _, sl := range slots {
		if len(sl.mesh.positions) == 0 || len(sl.mesh.indices) == 0 {
			continue
		}
		for _, v := range sl.mesh.positions {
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
		totalTris += len(sl.mesh.indices) / 3
		matNames = append(matNames, sl.name)
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: sl.mesh.positions,
				Normals:   sl.mesh.normals,
				UVs:       sl.mesh.uvs,
				Indices:   sl.mesh.indices,
			}),
			MeshID:     nextID,
			MaterialID: nextID,
			Material:   sl.mat,
		})
		totalVerts += len(parts[len(parts)-1].Mesh.Positions)
		nextID++
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ziggurat")
	if err := root.AddChild(node); err != nil {
		return nil, mzgrtReport{}, fmt.Errorf("gen mesh pyramid: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ziggurat": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "ziggurat",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mzgrtReport{
		Style:     style,
		Width:     width,
		Depth:     depth,
		Height:    height,
		Tiers:     tiers,
		Lit:       opts.Lit,
		Seed:      opts.Seed,
		Materials: matNames,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mzgrtCleanVec3(bMin),
		BoundsMax: mzgrtCleanVec3(bMax),
	}
	return built, rep, nil
}

func mzgrtWriteGLB(outPath string, opts mzgrtOptions) (mzgrtReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mzgrtReport{}, errors.New("gen mesh pyramid: output path is required")
	}

	built, rep, err := mzgrtBuildModel(opts)
	if err != nil {
		return mzgrtReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mzgrtReport{}, fmt.Errorf("gen mesh pyramid: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mzgrtReport{}, fmt.Errorf("gen mesh pyramid: mkdir: %w", err)
	}
	if err := mzgrtWriteFileAtomic(outPath, glbBytes); err != nil {
		return mzgrtReport{}, fmt.Errorf("gen mesh pyramid: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Shared Tier Layout Helper
// -----------------------------------------------------------------------------

type mzgrtTierGeom struct {
	y0   float64
	y1   float64
	botW float64
	botD float64
	topW float64
	topD float64
}

func mzgrtComputeTiers(width, depth, pyramidH float64, tiers int, topRatio, batterRatio float64) []mzgrtTierGeom {
	out := make([]mzgrtTierGeom, tiers)
	// Slightly taller lower tiers and tighter upper tiers for monumental massing.
	weights := make([]float64, tiers)
	sumW := 0.0
	for i := 0; i < tiers; i++ {
		w := 1.22 - 0.36*float64(i)/float64(tiers)
		weights[i] = w
		sumW += w
	}

	curY := 0.0
	for i := 0; i < tiers; i++ {
		h := pyramidH * (weights[i] / sumW)
		t0 := float64(i) / float64(tiers)
		// Base footprint of tier i shrinks steadily toward summit.
		scale := 1.0 - (1.0-topRatio)*t0
		botW := width * scale
		botD := depth * scale
		batter := h * batterRatio
		topW := mzgrtMax(botW-2.0*batter, width*topRatio*0.65)
		topD := mzgrtMax(botD-2.0*batter, depth*topRatio*0.65)
		out[i] = mzgrtTierGeom{
			y0:   curY,
			y1:   curY + h,
			botW: botW,
			botD: botD,
			topW: topW,
			topD: topD,
		}
		curY += h
	}
	return out
}

// -----------------------------------------------------------------------------
// Style 1: Mesopotamian — Ur / Babylon Sun-Baked Mudbrick Ziggurat
// -----------------------------------------------------------------------------

func mzgrtBuildMesopotamian(b *mzgrtBuckets, rng *mzgrtRNG, width, depth, height float64, tiers int, lit bool) {
	plinthH := mzgrtClamp(height*0.032, 0.22, 0.65)
	pyramidH := height * 0.78
	shrineH := height - pyramidH

	// Broad sun-baked foundation apron grounded at y = 0.
	b.trim.addChamferedBox(0, plinthH*0.5, 0, width*1.04, plinthH, depth*1.04, plinthH*0.25)

	tierSpecs := mzgrtComputeTiers(width, depth, pyramidH-plinthH, tiers, 0.38, 0.14)
	for i := range tierSpecs {
		tierSpecs[i].y0 += plinthH
		tierSpecs[i].y1 += plinthH
	}

	// Stepped battered mudbrick terraces with buttress ribs & parapet coping.
	for i, tg := range tierSpecs {
		h := tg.y1 - tg.y0
		b.masonry.addBatteredFrustum(0, tg.y0, 0, tg.botW, tg.botD, tg.topW, tg.topD, h)

		// Terracotta coping ledge along the upper terrace perimeter.
		copeH := mzgrtClamp(h*0.09, 0.10, 0.30)
		b.trim.addBox(0, tg.y1-copeH*0.5+0.02, 0, tg.topW+0.18, copeH+0.04, tg.topD+0.18) // stands proud of the terrace it paves

		// Rhythmic vertical mudbrick pilaster buttresses on all four faces.
		ribCountX := int(mzgrtClamp(math.Round(tg.botW/2.6), 3, 13))
		if ribCountX%2 == 0 {
			ribCountX++
		}
		ribCountZ := int(mzgrtClamp(math.Round(tg.botD/2.6), 3, 11))
		if ribCountZ%2 == 0 {
			ribCountZ++
		}
		ribW := mzgrtClamp(tg.botW*0.028, 0.22, 0.72)
		ribProj := mzgrtClamp(h*0.09, 0.14, 0.45)

		// Front (+Z) and back (-Z) buttresses.
		for k := 0; k < ribCountX; k++ {
			u := -0.44 + 0.88*float64(k)/float64(ribCountX-1)
			rxBot := u * tg.botW
			rxTop := u * tg.topW
			jitter := (rng.float64() - 0.5) * 0.03
			// Skip center bay on +Z where central stairway rises.
			if math.Abs(u) > 0.13 {
				mzgrtAddFaceButtress(b.masonry, b.trim, rxBot, rxTop, tg.y0, tg.y1, tg.botD*0.5, tg.topD*0.5, ribW+jitter, ribProj, 0, 1)
			}
			mzgrtAddFaceButtress(b.masonry, b.trim, rxBot, rxTop, tg.y0, tg.y1, -tg.botD*0.5, -tg.topD*0.5, ribW+jitter, ribProj, 0, -1)
		}

		// Left (-X) and right (+X) buttresses.
		for k := 0; k < ribCountZ; k++ {
			u := -0.44 + 0.88*float64(k)/float64(ribCountZ-1)
			rzBot := u * tg.botD
			rzTop := u * tg.topD
			jitter := (rng.float64() - 0.5) * 0.03
			mzgrtAddFaceButtress(b.masonry, b.trim, rzBot, rzTop, tg.y0, tg.y1, tg.botW*0.5, tg.topW*0.5, ribW+jitter, ribProj, 1, 0)
			mzgrtAddFaceButtress(b.masonry, b.trim, rzBot, rzTop, tg.y0, tg.y1, -tg.botW*0.5, -tg.topW*0.5, ribW+jitter, ribProj, -1, 0)
		}

		// Stepped corner parapet merlons on every tier.
		merlonW := mzgrtClamp(tg.topW*0.045, 0.24, 0.65)
		merlonH := mzgrtClamp(h*0.14, 0.18, 0.45)
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				cx := sx * (tg.topW*0.5 - merlonW*0.5)
				cz := sz * (tg.topD*0.5 - merlonW*0.5)
				b.trim.addBox(cx, tg.y1+merlonH*0.5, cz, merlonW, merlonH, merlonW)
				if i == 0 {
					b.masonry.addBox(cx, tg.y1+merlonH*1.12, cz, merlonW*0.64, merlonH*0.28, merlonW*0.64)
				}
			}
		}
	}

	// Triple converging front stairways on +Z (Great Ziggurat of Ur layout).
	t0 := tierSpecs[0]
	tTop := tierSpecs[len(tierSpecs)-1]
	stairW := mzgrtClamp(width*0.135, 1.35, 4.4)
	balW := mzgrtClamp(stairW*0.16, 0.22, 0.62)
	balH := mzgrtClamp(height*0.048, 0.42, 1.05)

	// Convergence gatehouse bastion at the top of tier 0 on +Z.
	gateW := stairW * 1.65
	gateD := mzgrtClamp(depth*0.11, 1.2, 3.2)
	gateZ := t0.topD*0.5 + gateD*0.35
	b.masonry.addBatteredFrustum(0, plinthH, gateZ, gateW*1.12, gateD*1.18, gateW, gateD, t0.y1-plinthH)
	b.trim.addBox(0, t0.y1+0.12, gateZ, gateW+0.16, 0.24, gateD+0.16)

	// Gatehouse twin flanking pylons.
	pylonW := gateW * 0.22
	pylonH := (t0.y1 - plinthH) * 0.55
	for _, sx := range []float64{-1, 1} {
		px := sx * (gateW*0.5 - pylonW*0.5)
		b.masonry.addBatteredFrustum(px, t0.y1, gateZ, pylonW, gateD*0.76, pylonW*0.86, gateD*0.66, pylonH)
		b.trim.addBox(px, t0.y1+pylonH+0.10, gateZ, pylonW*0.92, 0.20, gateD*0.72)
	}
	// Gatehouse arch lintel.
	b.trim.addBox(0, t0.y1+pylonH*0.82, gateZ, gateW-pylonW*1.2, pylonH*0.24, gateD*0.62)

	// 1. Grand central front axial staircase (ground -> gatehouse -> summit).
	frontRun0 := mzgrtClamp(depth*0.24, 2.2, 8.5)
	zStart0 := gateZ + gateD*0.5 + frontRun0
	zEnd0 := gateZ + gateD*0.42
	steps0 := int(mzgrtClamp(math.Round((t0.y1-plinthH)/0.26), 7, 26))
	mzgrtAddStairFlight(b.masonry, b.trim,
		0, plinthH, zStart0,
		0, t0.y1, zEnd0,
		stairW, steps0, balW, balH, true)

	// Upper central axial staircase rising from gatehouse landing to summit platform.
	zUpperStart := gateZ - gateD*0.25
	zUpperEnd := tTop.topD * 0.5
	upperSteps := int(mzgrtClamp(math.Round((tTop.y1-t0.y1)/0.28), 10, 46))
	mzgrtAddStairFlight(b.masonry, b.trim,
		0, t0.y1, zUpperStart,
		0, tTop.y1, zUpperEnd,
		stairW*0.88, upperSteps, balW*0.92, balH*0.92, true)

	// 2 & 3. Two lateral flanking stairways converging inward along the +Z facade to the gatehouse.
	sideStairW := stairW * 0.72
	sideZ := t0.botD*0.5 + sideStairW*0.52
	sideOuterX := t0.botW * 0.46
	sideInnerX := gateW * 0.48
	if sideOuterX > sideInnerX+1.0 {
		sideSteps := int(mzgrtClamp(math.Round((t0.y1-plinthH)/0.26), 7, 24))
		// Left (-X -> center)
		mzgrtAddStairFlight(b.masonry, b.trim,
			-sideOuterX, plinthH, sideZ,
			-sideInnerX, t0.y1, sideZ,
			sideStairW, sideSteps, balW*0.82, balH*0.86, true)
		// Right (+X -> center)
		mzgrtAddStairFlight(b.masonry, b.trim,
			sideOuterX, plinthH, sideZ,
			sideInnerX, t0.y1, sideZ,
			sideStairW, sideSteps, balW*0.82, balH*0.86, true)
	}

	// Gatehouse flanking fire braziers.
	brazierScale := mzgrtClamp(width*0.028, 0.34, 0.85)
	for _, sx := range []float64{-1, 1} {
		mzgrtAddFireBrazier(b, sx*(gateW*0.5+brazierScale*0.75), t0.y1, gateZ+gateD*0.25, brazierScale, lit, false)
	}

	// Glazed lapis-blue summit sanctuary temple shrine.
	summitY := tTop.y1
	shrineW := tTop.topW * 0.62
	shrineD := tTop.topD * 0.56
	shrinePlinthH := mzgrtClamp(shrineH*0.14, 0.22, 0.65)
	shrineBodyH := mzgrtMax(shrineH-shrinePlinthH, 1.4)

	// Raised terrace dais under the shrine.
	b.trim.addChamferedBox(0, summitY+shrinePlinthH*0.5, -tTop.topD*0.04, shrineW*1.12, shrinePlinthH, shrineD*1.12, shrinePlinthH*0.25)

	shrineBaseY := summitY + shrinePlinthH
	shrineCZ := -tTop.topD * 0.04
	// Main glazed lapis-blue cella with subtle batter.
	b.sanctuary.addBatteredFrustum(0, shrineBaseY, shrineCZ, shrineW, shrineD, shrineW*0.95, shrineD*0.95, shrineBodyH)

	// Glazed pilasters around the summit sanctuary.
	sRibW := mzgrtClamp(shrineW*0.06, 0.14, 0.42)
	sRibP := sRibW * 0.65
	for _, u := range []float64{-0.42, -0.22, 0.22, 0.42} {
		mzgrtAddFaceButtress(b.sanctuary, b.metal, u*shrineW, u*shrineW*0.95, shrineBaseY, shrineBaseY+shrineBodyH, shrineCZ+shrineD*0.5, shrineCZ+shrineD*0.475, sRibW, sRibP, 0, 1)
		mzgrtAddFaceButtress(b.sanctuary, b.metal, u*shrineW, u*shrineW*0.95, shrineBaseY, shrineBaseY+shrineBodyH, shrineCZ-shrineD*0.5, shrineCZ-shrineD*0.475, sRibW, sRibP, 0, -1)
	}
	for _, u := range []float64{-0.36, 0.0, 0.36} {
		mzgrtAddFaceButtress(b.sanctuary, b.metal, shrineCZ+u*shrineD, shrineCZ+u*shrineD*0.95, shrineBaseY, shrineBaseY+shrineBodyH, shrineW*0.5, shrineW*0.475, sRibW, sRibP, 1, 0)
		mzgrtAddFaceButtress(b.sanctuary, b.metal, shrineCZ+u*shrineD, shrineCZ+u*shrineD*0.95, shrineBaseY, shrineBaseY+shrineBodyH, -shrineW*0.5, -shrineW*0.475, sRibW, sRibP, -1, 0)
	}

	// Gilded bronze cornice band & stepped lapis crenellations crowning the shrine.
	corniceH := mzgrtClamp(shrineBodyH*0.08, 0.12, 0.32)
	b.metal.addBox(0, shrineBaseY+shrineBodyH-corniceH*0.5, shrineCZ, shrineW*0.98, corniceH, shrineD*0.98)
	b.sanctuary.addBox(0, shrineBaseY+shrineBodyH+corniceH*0.4, shrineCZ, shrineW*0.99, corniceH*0.8, shrineD*0.99)

	crenCount := 5
	crenW := shrineW * 0.09
	crenH := mzgrtClamp(shrineBodyH*0.13, 0.20, 0.50)
	for k := 0; k < crenCount; k++ {
		u := -0.42 + 0.84*float64(k)/float64(crenCount-1)
		for _, sz := range []float64{-1, 1} {
			b.sanctuary.addBox(u*shrineW*0.95, shrineBaseY+shrineBodyH+corniceH*0.8+crenH*0.5, shrineCZ+sz*shrineD*0.46, crenW, crenH, crenW*0.75)
		}
	}

	// Monumental recessed front portal doorway on +Z face of summit shrine.
	doorW := shrineW * 0.28
	doorH := shrineBodyH * 0.64
	doorZ := shrineCZ + shrineD*0.49
	// Stepped golden/terracotta portal surround.
	b.metal.addBox(0, shrineBaseY+doorH*0.54, doorZ+0.04, doorW*1.32, doorH*1.12, 0.22)
	b.sanctuary.addBox(0, shrineBaseY+doorH*0.52, doorZ+0.08, doorW*1.16, doorH*1.05, 0.18)
	// Deep shadowed doorway recess.
	b.dark.addBox(0, shrineBaseY+doorH*0.48, doorZ+0.12, doorW*0.86, doorH*0.96, 0.18)
	if lit {
		// Warm inner sanctuary lamp glow strip along portal threshold.
		b.glow.addBox(0, shrineBaseY+doorH*0.44, doorZ+0.16, doorW*0.52, doorH*0.66, 0.08)
	}

	// Four summit corner fire braziers.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * (tTop.topW*0.5 - brazierScale*1.15)
			bz := sz * (tTop.topD*0.5 - brazierScale*1.15)
			mzgrtAddFireBrazier(b, bx, summitY, bz, brazierScale*1.08, lit, false)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 2: Mayan — Chichen Itza / Tikal Jungle Stone Temple Pyramid
// -----------------------------------------------------------------------------

func mzgrtBuildMayan(b *mzgrtBuckets, rng *mzgrtRNG, width, depth, height float64, tiers int, lit bool) {
	plinthH := mzgrtClamp(height*0.03, 0.20, 0.60)
	pyramidH := height * 0.76
	templeH := height - pyramidH

	// Broad weathered limestone plaza base.
	b.trim.addChamferedBox(0, plinthH*0.5, 0, width*1.05, plinthH, depth*1.05, plinthH*0.24)

	tierSpecs := mzgrtComputeTiers(width, depth, pyramidH-plinthH, tiers, 0.34, 0.18)
	for i := range tierSpecs {
		tierSpecs[i].y0 += plinthH
		tierSpecs[i].y1 += plinthH
	}

	// Stepped Mayan talud-tablero limestone terraces with recessed cornice bands & corner quoins.
	for i, tg := range tierSpecs {
		h := tg.y1 - tg.y0
		lowerH := h * 0.72
		upperH := h - lowerH

		// Battered lower talud body.
		midW := tg.botW - (tg.botW-tg.topW)*0.75
		midD := tg.botD - (tg.botD-tg.topD)*0.75
		b.masonry.addBatteredFrustum(0, tg.y0, 0, tg.botW, tg.botD, midW, midD, lowerH)

		// Recessed shadow throat + projecting upper tablero cornice.
		b.masonry.addBox(0, tg.y0+lowerH+upperH*0.28, 0, midW*0.97, upperH*0.56, midD*0.97)
		b.trim.addChamferedBox(0, tg.y1-upperH*0.24, 0, tg.topW+0.26, upperH*0.48, tg.topD+0.26, upperH*0.12)

		// Inset Maya wall panel moldings along each tier side.
		panelH := lowerH * 0.52
		panelY := tg.y0 + lowerH*0.50
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				// Beveled corner quoin blocks.
				qw := mzgrtClamp(tg.botW*0.048, 0.28, 0.85)
				b.trim.addBox(sx*(midW*0.5-qw*0.35), panelY, sz*(midD*0.5-qw*0.35), qw, lowerH*0.86, qw)
			}
		}
		// Decorative carved relief blocks flanking the staircases.
		for _, sign := range []float64{-1, 1} {
			for _, offset := range []float64{-0.30, 0.30} {
				bw := tg.botW * 0.14
				bd := tg.botD * 0.14
				b.trim.addBox(offset*midW, panelY, sign*(midD*0.5+0.06), bw, panelH, 0.20)
				b.trim.addBox(sign*(midW*0.5+0.06), panelY, offset*midD, 0.20, panelH, bd)
			}
		}

		// Deterministic jungle moss & creeping vine patches on terrace ledges.
		mossClusters := 4 + (tiers-i)*2
		for m := 0; m < mossClusters; m++ {
			edge := m % 4
			u := -0.44 + 0.88*rng.float64()
			if math.Abs(u) < 0.16 {
				if u < 0 {
					u -= 0.18
				} else {
					u += 0.18
				}
			}
			mw := mzgrtClamp(tg.topW*(0.06+0.08*rng.float64()), 0.35, 1.8)
			mh := mzgrtClamp(h*(0.05+0.07*rng.float64()), 0.08, 0.28)
			md := mzgrtClamp(mw*(0.45+0.35*rng.float64()), 0.25, 1.1)
			var mx, mz float64
			switch edge {
			case 0:
				mx, mz = u*tg.topW, tg.topD*0.5-md*0.25
			case 1:
				mx, mz = u*tg.topW, -tg.topD*0.5+md*0.25
			case 2:
				mx, mz = tg.topW*0.5-md*0.25, u*tg.topD
			default:
				mx, mz = -tg.topW*0.5+md*0.25, u*tg.topD
			}
			b.foliage.addChamferedBox(mx, tg.y1+mh*0.42, mz, mw, mh, md, mh*0.35)
			// Occasional hanging vine drape down the terrace face.
			if rng.float64() < 0.45 {
				drapeH := h * (0.30 + 0.35*rng.float64())
				b.foliage.addBox(mx, tg.y1-drapeH*0.5, mz, mw*0.35, drapeH, md*0.35)
			}
		}
	}

	// Four-sided radial staircases (+Z, -Z, +X, -X) ascending to the summit platform.
	tTop := tierSpecs[len(tierSpecs)-1]
	summitY := tTop.y1
	stairW := mzgrtClamp(mzgrtMin(width, depth)*0.20, 1.8, 5.2)
	balW := mzgrtClamp(stairW*0.15, 0.24, 0.68)
	balH := mzgrtClamp(height*0.042, 0.38, 0.92)
	stairSteps := int(mzgrtClamp(math.Round((summitY-plinthH)/0.28), 14, 52))
	overhang := mzgrtClamp(mzgrtMin(width, depth)*0.09, 0.9, 2.8)

	// +Z staircase
	mzgrtAddStairFlight(b.masonry, b.trim,
		0, plinthH, depth*0.5+overhang,
		0, summitY, tTop.topD*0.5,
		stairW, stairSteps, balW, balH, false)
	// -Z staircase
	mzgrtAddStairFlight(b.masonry, b.trim,
		0, plinthH, -(depth*0.5 + overhang),
		0, summitY, -tTop.topD*0.5,
		stairW, stairSteps, balW, balH, false)
	// +X staircase
	mzgrtAddStairFlight(b.masonry, b.trim,
		width*0.5+overhang, plinthH, 0,
		tTop.topW*0.5, summitY, 0,
		stairW, stairSteps, balW, balH, false)
	// -X staircase
	mzgrtAddStairFlight(b.masonry, b.trim,
		-(width*0.5 + overhang), plinthH, 0,
		-tTop.topW*0.5, summitY, 0,
		stairW, stairSteps, balW, balH, false)

	// Carved feathered serpent balustrade heads at the foot of all 4 staircases (8 heads total).
	headScale := mzgrtClamp(balW*1.65, 0.42, 1.25)
	balOffset := stairW*0.5 + balW*0.5
	for _, s := range []float64{-1, 1} {
		// +Z & -Z stairs
		mzgrtAddSerpentHead(b, s*balOffset, plinthH, depth*0.5+overhang+headScale*0.35, 0, 1, headScale)
		mzgrtAddSerpentHead(b, s*balOffset, plinthH, -(depth*0.5 + overhang + headScale*0.35), 0, -1, headScale)
		// +X & -X stairs
		mzgrtAddSerpentHead(b, width*0.5+overhang+headScale*0.35, plinthH, s*balOffset, 1, 0, headScale)
		mzgrtAddSerpentHead(b, -(width*0.5 + overhang + headScale*0.35), plinthH, s*balOffset, -1, 0, headScale)
	}

	// Mayan summit temple sanctuary with corbeled roof-comb (cresteria).
	shrineW := tTop.topW * 0.62
	shrineD := tTop.topD * 0.62
	shrinePlinthH := mzgrtClamp(templeH*0.14, 0.20, 0.55)
	shrineWallH := templeH * 0.52
	roofCombH := templeH * 0.62

	// Basal temple platform.
	b.trim.addChamferedBox(0, summitY+shrinePlinthH*0.5, 0, shrineW*1.12, shrinePlinthH, shrineD*1.12, shrinePlinthH*0.22)

	wallY0 := summitY + shrinePlinthH
	// Main temple room with subtle Mayan batter.
	b.sanctuary.addBatteredFrustum(0, wallY0, 0, shrineW, shrineD, shrineW*0.94, shrineD*0.94, shrineWallH)

	// Projecting Maya medial molding & upper frieze cornice.
	friezeH := shrineWallH * 0.28
	b.trim.addBox(0, wallY0+shrineWallH-friezeH*0.95, 0, shrineW*1.02, friezeH*0.32, shrineD*1.02)
	b.sanctuary.addBox(0, wallY0+shrineWallH-friezeH*0.42, 0, shrineW*0.98, friezeH*0.62, shrineD*0.98)
	b.trim.addChamferedBox(0, wallY0+shrineWallH+friezeH*0.10, 0, shrineW*1.06, friezeH*0.34, shrineD*1.06, friezeH*0.08)

	// Four-sided Mayan corbeled portal doorways (deepest on +Z main entry).
	doorW := shrineW * 0.28
	doorH := shrineWallH * 0.62
	for _, dir := range [][2]float64{{0, 1}, {0, -1}, {1, 0}, {-1, 0}} {
		dx, dz := dir[0], dir[1]
		if dz != 0 {
			b.dark.addBox(0, wallY0+doorH*0.48, dz*(shrineD*0.49), doorW, doorH, 0.24)
			b.trim.addBox(0, wallY0+doorH+0.12, dz*(shrineD*0.50), doorW*1.35, 0.24, 0.30)
		} else {
			b.dark.addBox(dx*(shrineW*0.49), wallY0+doorH*0.48, 0, 0.24, doorH, doorW)
			b.trim.addBox(dx*(shrineW*0.50), wallY0+doorH+0.12, 0, 0.30, 0.24, doorW*1.35)
		}
	}
	if lit {
		// Warm inner sanctuary glow visible through the front portal.
		b.glow.addBox(0, wallY0+doorH*0.42, shrineD*0.49+0.05, doorW*0.55, doorH*0.58, 0.08)
	}

	// Towering pierced corbeled roof-comb (cresteria) rising from temple roof.
	combBaseY := wallY0 + shrineWallH + friezeH*0.26
	combW := shrineW * 0.72
	combD := shrineD * 0.26
	// Lower solid comb plinth.
	b.sanctuary.addBatteredFrustum(0, combBaseY, 0, combW, combD, combW*0.90, combD*0.86, roofCombH*0.28)
	// Middle slotted comb piers (5 vertical piers with open light slots between them).
	pierY0 := combBaseY + roofCombH*0.28
	pierH := roofCombH * 0.44
	pierCount := 5
	pierW := combW * 0.11
	for k := 0; k < pierCount; k++ {
		u := -0.38 + 0.76*float64(k)/float64(pierCount-1)
		b.sanctuary.addBatteredFrustum(u*combW, pierY0, 0, pierW, combD*0.82, pierW*0.84, combD*0.70, pierH)
	}
	// Upper stepped comb lintel & crest crown.
	crestY := pierY0 + pierH
	b.trim.addBox(0, crestY+roofCombH*0.07, 0, combW*0.86, roofCombH*0.14, combD*0.76)
	b.sanctuary.addBatteredFrustum(0, crestY+roofCombH*0.14, 0, combW*0.64, combD*0.62, combW*0.42, combD*0.44, roofCombH*0.18)
	// Moss tuft on the weathered temple roof.
	b.foliage.addChamferedBox(shrineW*0.26, combBaseY+0.12, shrineD*0.24, shrineW*0.22, 0.22, shrineD*0.18, 0.07)

	// Four summit corner stone-and-bronze ceremonial braziers.
	brazierScale := mzgrtClamp(width*0.028, 0.34, 0.85)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * (tTop.topW*0.5 - brazierScale*1.12)
			bz := sz * (tTop.topD*0.5 - brazierScale*1.12)
			mzgrtAddFireBrazier(b, bx, summitY, bz, brazierScale, lit, false)
		}
	}
}

// -----------------------------------------------------------------------------
// Style 3: Obsidian — Dark Volcanic-Glass Arcane Ritual Ziggurat
// -----------------------------------------------------------------------------

func mzgrtBuildObsidian(b *mzgrtBuckets, rng *mzgrtRNG, width, depth, height float64, tiers int, lit bool) {
	plinthH := mzgrtClamp(height*0.036, 0.26, 0.75)
	pyramidH := height * 0.74
	sanctumH := height - pyramidH

	// Broad beveled obsidian ritual dais grounded at y = 0.
	b.masonry.addChamferedBox(0, plinthH*0.5, 0, width*1.06, plinthH, depth*1.06, plinthH*0.30)
	// Gilded bronze outer floor ring inlay.
	b.metal.addBox(0, plinthH+0.03, 0, width*1.02, 0.06, depth*1.02)

	tierSpecs := mzgrtComputeTiers(width, depth, pyramidH-plinthH, tiers, 0.36, 0.20)
	for i := range tierSpecs {
		tierSpecs[i].y0 += plinthH
		tierSpecs[i].y1 += plinthH
	}

	// Sharply battered obsidian fortress tiers with gilded bronze trim & spiked monolith corners.
	for i, tg := range tierSpecs {
		h := tg.y1 - tg.y0
		b.masonry.addBatteredFrustum(0, tg.y0, 0, tg.botW, tg.botD, tg.topW, tg.topD, h)

		// Gilded bronze cornice band crowning each tier.
		trimH := mzgrtClamp(h*0.085, 0.10, 0.32)
		b.metal.addBox(0, tg.y1-trimH*0.45, 0, tg.topW+0.22, trimH, tg.topD+0.22)
		// Basalt parapet lip.
		b.trim.addBox(0, tg.y1+trimH*0.25, 0, tg.topW+0.12, trimH*0.55, tg.topD+0.12)

		// Angular obsidian buttress ribs with gilded spines.
		ribCount := 3
		if tg.botW > 14.0 {
			ribCount = 5
		}
		ribW := mzgrtClamp(tg.botW*0.032, 0.24, 0.72)
		ribP := mzgrtClamp(h*0.12, 0.18, 0.55)
		for k := 0; k < ribCount; k++ {
			u := -0.36 + 0.72*float64(k)/float64(ribCount-1)
			if math.Abs(u) > 0.14 {
				mzgrtAddFaceButtress(b.masonry, b.metal, u*tg.botW, u*tg.topW, tg.y0, tg.y1, tg.botD*0.5, tg.topD*0.5, ribW, ribP, 0, 1)
				mzgrtAddFaceButtress(b.masonry, b.metal, u*tg.botW, u*tg.topW, tg.y0, tg.y1, -tg.botD*0.5, -tg.topD*0.5, ribW, ribP, 0, -1)
			}
			mzgrtAddFaceButtress(b.masonry, b.metal, u*tg.botD, u*tg.topD, tg.y0, tg.y1, tg.botW*0.5, tg.topW*0.5, ribW, ribP, 1, 0)
			mzgrtAddFaceButtress(b.masonry, b.metal, u*tg.botD, u*tg.topD, tg.y0, tg.y1, -tg.botW*0.5, -tg.topW*0.5, ribW, ribP, -1, 0)
		}

		// Spiked monolith obelisk corners erupting at all 4 corners of every tier.
		spikeScale := 1.0 - 0.11*float64(i)
		spikeW := mzgrtClamp(width*0.055*spikeScale, 0.42, 1.45)
		spikeH := mzgrtClamp(h*1.12, 1.2, 4.4)
		for _, sx := range []float64{-1, 1} {
			for _, sz := range []float64{-1, 1} {
				cx := sx * (tg.topW*0.5 + spikeW*0.12)
				cz := sz * (tg.topD*0.5 + spikeW*0.12)
				jitterH := spikeH * (0.94 + 0.12*rng.float64())
				mzgrtAddObsidianMonolith(b, cx, tg.y0+h*0.15, cz, spikeW, jitterH, sx, sz, lit && i == tiers-1)
			}
		}

		// Arcane glowing energy seam inlays along the +Z front wall when lit.
		if lit {
			seamW := mzgrtClamp(tg.botW*0.015, 0.08, 0.24)
			for _, sx := range []float64{-0.26, 0.26} {
				bx := sx * tg.topW
				bz := (tg.botD+tg.topD)*0.25 + 0.06
				b.glow.addBox(bx, tg.y0+h*0.5, bz, seamW, h*0.68, 0.08)
			}
		}
	}

	// Grand front (+Z) and rear (-Z) processional staircases with gilded balustrades.
	tTop := tierSpecs[len(tierSpecs)-1]
	summitY := tTop.y1
	stairW := mzgrtClamp(width*0.21, 1.8, 5.2)
	balW := mzgrtClamp(stairW*0.15, 0.24, 0.66)
	balH := mzgrtClamp(height*0.046, 0.42, 1.05)
	stairSteps := int(mzgrtClamp(math.Round((summitY-plinthH)/0.28), 14, 52))
	overhang := mzgrtClamp(depth*0.11, 1.1, 3.2)

	mzgrtAddStairFlight(b.trim, b.metal,
		0, plinthH, depth*0.5+overhang,
		0, summitY, tTop.topD*0.5,
		stairW, stairSteps, balW, balH, false)
	mzgrtAddStairFlight(b.trim, b.metal,
		0, plinthH, -(depth*0.5 + overhang),
		0, summitY, -tTop.topD*0.5,
		stairW, stairSteps, balW, balH, false)

	// Flanking ceremonial obsidian pylons at the foot of the front (+Z) stairway.
	pylonW := mzgrtClamp(balW*1.65, 0.45, 1.35)
	pylonH := mzgrtClamp(height*0.22, 1.8, 5.2)
	for _, sx := range []float64{-1, 1} {
		px := sx * (stairW*0.5 + balW + pylonW*0.42)
		pz := depth*0.5 + overhang - pylonW*0.25
		mzgrtAddObsidianMonolith(b, px, plinthH, pz, pylonW, pylonH, sx*0.35, 0.65, lit)
	}

	// Summit Arcane Ritual Sanctuary & Summoning Altar.
	daisW := tTop.topW * 0.72
	daisD := tTop.topD * 0.72
	daisH := mzgrtClamp(sanctumH*0.16, 0.24, 0.65)
	b.sanctuary.addChamferedBox(0, summitY+daisH*0.5, 0, daisW, daisH, daisD, daisH*0.25)
	b.metal.addBox(0, summitY+daisH+0.03, 0, daisW*0.92, 0.06, daisD*0.92)

	altarFloorY := summitY + daisH
	// Horned arcane portal arch framing the rear/center of the summit dais.
	archSpan := daisW * 0.66
	archPillarW := mzgrtClamp(archSpan*0.15, 0.42, 1.30)
	archH := mzgrtMax(sanctumH*1.08, 2.8)
	archZ := -daisD * 0.16

	for _, sx := range []float64{-1, 1} {
		px := sx * (archSpan * 0.5)
		// Main obsidian portal pier.
		b.sanctuary.addBatteredFrustum(px, altarFloorY, archZ, archPillarW, archPillarW*1.1, archPillarW*0.76, archPillarW*0.86, archH)
		// Gilded bronze collar bands on each pier.
		b.metal.addBox(px, altarFloorY+archH*0.28, archZ, archPillarW*1.04, archH*0.07, archPillarW*1.12)
		b.metal.addBox(px, altarFloorY+archH*0.72, archZ, archPillarW*0.90, archH*0.07, archPillarW*0.98)
		// Swept horn crown atop each pier.
		hornBase := math3d.Vec3{X: float32(px), Y: float32(altarFloorY + archH*0.92), Z: float32(archZ)}
		hornTip := math3d.Vec3{X: float32(px + sx*archPillarW*0.95), Y: float32(altarFloorY + archH*1.38), Z: float32(archZ)}
		b.sanctuary.addTaperedSegment(hornBase, hornTip, archPillarW*0.36, archPillarW*0.04, 6)
		// Glowing vertical arcane rune inlay on the front of each pier.
		if lit {
			b.glow.addBox(px, altarFloorY+archH*0.50, archZ+archPillarW*0.50, archPillarW*0.22, archH*0.64, 0.08)
		} else {
			b.dark.addBox(px, altarFloorY+archH*0.50, archZ+archPillarW*0.50, archPillarW*0.22, archH*0.64, 0.08)
		}
	}

	// Gilded & obsidian pointed portal lintel spanning the piers.
	b.sanctuary.addBox(0, altarFloorY+archH*0.90, archZ, archSpan+archPillarW*0.5, archH*0.14, archPillarW*0.88)
	b.metal.addBox(0, altarFloorY+archH*0.98, archZ, archSpan+archPillarW*0.6, archH*0.05, archPillarW*0.96)
	// Central peaked keystone crest.
	b.sanctuary.addPyramid(0, altarFloorY+archH*0.98, archZ, archPillarW*1.15, archPillarW*0.85, archH*0.34)
	if lit {
		// Portal keystone arcane sigil diamond.
		b.glow.addBox(0, altarFloorY+archH*0.90, archZ+archPillarW*0.46, archPillarW*0.48, archH*0.10, 0.08)
		// Subtle energy curtain strips inside portal frame.
		b.glow.addBox(0, altarFloorY+archH*0.46, archZ, archSpan*0.68, archH*0.72, 0.06)
	} else {
		b.dark.addBox(0, altarFloorY+archH*0.46, archZ, archSpan*0.68, archH*0.72, 0.06)
	}

	// Central Summoning Altar in front of the portal arch.
	altarZ := daisD * 0.14
	altarR := mzgrtClamp(daisW*0.20, 0.65, 2.2)
	altarH := mzgrtClamp(sanctumH*0.34, 0.72, 1.85)
	// Octagonal stepped obsidian pedestal.
	b.sanctuary.addTaperedCylinder(0, altarFloorY, altarZ, altarR*1.18, altarR*0.96, altarH*0.32, 8)
	b.trim.addTaperedCylinder(0, altarFloorY+altarH*0.32, altarZ, altarR*0.84, altarR*0.68, altarH*0.48, 8)
	b.metal.addTaperedCylinder(0, altarFloorY+altarH*0.80, altarZ, altarR*0.94, altarR*0.98, altarH*0.20, 8)

	// Summoning crystal / floating arcane focus above the altar.
	focusY := altarFloorY + altarH + altarR*0.52
	focusW := altarR * 0.42
	focusH := altarR * 0.92
	if lit {
		// Glowing violet/crimson double-pyramid crystal & rune ring.
		b.glow.addPyramid(0, focusY, altarZ, focusW, focusW, focusH*0.62)
		b.glow.addInvertedPyramid(0, focusY, altarZ, focusW, focusW, focusH*0.48)
		b.glow.addTaperedCylinder(0, altarFloorY+altarH+0.02, altarZ, altarR*0.82, altarR*0.82, 0.06, 12)
	} else {
		b.dark.addPyramid(0, focusY, altarZ, focusW, focusW, focusH*0.62)
		b.dark.addInvertedPyramid(0, focusY, altarZ, focusW, focusW, focusH*0.48)
	}

	// Four corner arcane ritual braziers on the summit platform.
	brazierScale := mzgrtClamp(width*0.028, 0.34, 0.85)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			bx := sx * (tTop.topW*0.5 - brazierScale*1.15)
			bz := sz * (tTop.topD*0.5 - brazierScale*1.15)
			mzgrtAddFireBrazier(b, bx, summitY, bz, brazierScale, lit, true)
		}
	}
}

// -----------------------------------------------------------------------------
// Architectural Detail Helpers
// -----------------------------------------------------------------------------

func mzgrtAddFaceButtress(body, capMesh *mzgrtSubmesh, posBot, posTop, y0, y1, faceBot, faceTop, ribW, proj, nx, nz float64) {
	h := y1 - y0
	if h <= 1e-4 {
		return
	}
	cx := 0.0
	cz := 0.0
	var bW, bD, tW, tD float64
	if nz != 0 {
		cx = (posBot + posTop) * 0.5
		cz = (faceBot+faceTop)*0.5 + nz*proj*0.42
		bW, tW = ribW, ribW*0.82
		bD, tD = proj*1.15, proj*0.82
	} else {
		cx = (faceBot+faceTop)*0.5 + nx*proj*0.42
		cz = (posBot + posTop) * 0.5
		bW, tW = proj*1.15, proj*0.82
		bD, tD = ribW, ribW*0.82
	}
	body.addBatteredFrustum(cx, y0, cz, bW, bD, tW, tD, h*0.96)
	capMesh.addBox(cx, y1-h*0.03, cz, tW*1.08, h*0.06, tD*1.08)
}

func mzgrtAddStairFlight(coreMesh, trimMesh *mzgrtSubmesh, x0, y0, z0, x1, y1, z1, width float64, steps int, balW, balH float64, steppedBalustrade bool) {
	if steps < 2 || y1 <= y0+1e-4 {
		return
	}
	dx := x1 - x0
	dz := z1 - z0
	horiz := math.Hypot(dx, dz)
	if horiz < 1e-4 {
		return
	}
	// Unit forward vector (up the stairs) and right vector (perpendicular in XZ).
	fx, fz := dx/horiz, dz/horiz
	rx, rz := -fz, fx

	stepRun := horiz / float64(steps)
	stepRise := (y1 - y0) / float64(steps)

	// Solid ramp core + stepped treads.
	for i := 0; i < steps; i++ {
		tStart := float64(i) / float64(steps)
		tEnd := float64(i+1) / float64(steps)
		tMid := (tStart + tEnd) * 0.5
		topY := y0 + stepRise*float64(i+1)
		// Each step block rests cleanly on y0 so there are no hollow gaps beneath the stairs.
		cx := x0 + dx*tMid
		cz := z0 + dz*tMid
		runLen := stepRun * 1.08
		// The core ends inside its nosing, so the two do not share the tread.
		coreTop := topY - stepRise*0.18
		if math.Abs(fz) >= math.Abs(fx) {
			// Aligned primarily along Z.
			coreMesh.addBox(cx, (y0+coreTop)*0.5, cz, width, coreTop-y0, runLen)
			trimMesh.addBox(cx, topY-stepRise*0.18, cz, width+0.04, stepRise*0.36, runLen*1.04)
		} else {
			// Aligned primarily along X.
			coreMesh.addBox(cx, (y0+coreTop)*0.5, cz, runLen, coreTop-y0, width)
			trimMesh.addBox(cx, topY-stepRise*0.18, cz, runLen*1.04, stepRise*0.36, width+0.04)
		}
	}

	// Flanking balustrades (alfardas) along left and right edges of the staircase.
	for _, side := range []float64{-1, 1} {
		lat := side * (width*0.5 + balW*0.5)
		if steppedBalustrade {
			segs := mzgrtMaxInt(steps/2, 3)
			segRun := horiz / float64(segs)
			for i := 0; i < segs; i++ {
				tMid := (float64(i) + 0.5) / float64(segs)
				topY := y0 + (y1-y0)*(float64(i+1)/float64(segs)) + balH
				cx := x0 + dx*tMid + rx*lat
				cz := z0 + dz*tMid + rz*lat
				if math.Abs(fz) >= math.Abs(fx) {
					coreMesh.addBox(cx, (y0+topY)*0.5, cz, balW, topY-y0, segRun*1.04)
					trimMesh.addBox(cx, topY+0.05, cz, balW*1.12, 0.12, segRun*1.06)
				} else {
					coreMesh.addBox(cx, (y0+topY)*0.5, cz, segRun*1.04, topY-y0, balW)
					trimMesh.addBox(cx, topY+0.05, cz, segRun*1.06, 0.12, balW*1.12)
				}
			}
		} else {
			// Smoothly sloped monumental balustrade beam + solid wall support.
			a := math3d.Vec3{X: float32(x0 + rx*lat), Y: float32(y0 + balH*0.55), Z: float32(z0 + rz*lat)}
			c := math3d.Vec3{X: float32(x1 + rx*lat), Y: float32(y1 + balH*0.55), Z: float32(z1 + rz*lat)}
			trimMesh.addOrientedBox(a, c, balW, balH)
			// Under-wall fill segments beneath the sloped balustrade.
			fillSegs := 6
			segRun := horiz / float64(fillSegs)
			for i := 0; i < fillSegs; i++ {
				tMid := (float64(i) + 0.5) / float64(fillSegs)
				topY := y0 + (y1-y0)*tMid + balH*0.25
				cx := x0 + dx*tMid + rx*lat
				cz := z0 + dz*tMid + rz*lat
				if math.Abs(fz) >= math.Abs(fx) {
					coreMesh.addBox(cx, (y0+topY)*0.5, cz, balW*0.94, topY-y0, segRun*1.06)
				} else {
					coreMesh.addBox(cx, (y0+topY)*0.5, cz, segRun*1.06, topY-y0, balW*0.94)
				}
			}
		}
	}
}

func mzgrtAddSerpentHead(b *mzgrtBuckets, cx, y0, cz, dirX, dirZ, s float64) {
	// Carved Maya feathered serpent (Kukulkan) balustrade head facing (dirX, dirZ).
	rx, rz := -dirZ, dirX
	placeBox := func(m *mzgrtSubmesh, fwd, up, lat, lenF, h, w float64) {
		px := cx + dirX*fwd + rx*lat
		pz := cz + dirZ*fwd + rz*lat
		py := y0 + up
		if math.Abs(dirZ) >= math.Abs(dirX) {
			m.addBox(px, py, pz, w, h, lenF)
		} else {
			m.addBox(px, py, pz, lenF, h, w)
		}
	}
	// Plinth collar & feathered ruff.
	placeBox(b.trim, -s*0.10, s*0.52, 0, s*0.42, s*1.04, s*1.06)
	// Lower jaw & chin block.
	placeBox(b.trim, s*0.42, s*0.18, 0, s*0.82, s*0.36, s*0.76)
	// Upper snout & brow crest.
	placeBox(b.trim, s*0.46, s*0.78, 0, s*0.88, s*0.40, s*0.82)
	placeBox(b.masonry, s*0.26, s*1.04, 0, s*0.52, s*0.22, s*0.92)
	// Recessed open mouth & eye sockets.
	placeBox(b.dark, s*0.44, s*0.48, 0, s*0.66, s*0.26, s*0.62)
	for _, side := range []float64{-1, 1} {
		// Upper fangs.
		placeBox(b.trim, s*0.76, s*0.52, side*s*0.24, s*0.14, s*0.24, s*0.12)
		// Carved side eye-boss.
		placeBox(b.dark, s*0.30, s*0.78, side*s*0.42, s*0.20, s*0.18, s*0.08)
	}
}

func mzgrtAddObsidianMonolith(b *mzgrtBuckets, cx, y0, cz, w, h, dirX, dirZ float64, lit bool) {
	// Outward-canted sharp volcanic-glass monolith spike with gilded bronze collars.
	base := math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}
	mid := math3d.Vec3{
		X: float32(cx + dirX*w*0.22),
		Y: float32(y0 + h*0.68),
		Z: float32(cz + dirZ*w*0.22),
	}
	tip := math3d.Vec3{
		X: float32(cx + dirX*w*0.40),
		Y: float32(y0 + h),
		Z: float32(cz + dirZ*w*0.40),
	}
	b.masonry.addTaperedSegment(base, mid, w*0.55, w*0.34, 4)
	b.masonry.addTaperedSegment(mid, tip, w*0.34, w*0.02, 4)
	// Gilded bronze collar rings.
	collarA := mzgrtLerp3(base, mid, 0.35)
	collarB := mzgrtLerp3(base, mid, 0.48)
	b.metal.addTaperedSegment(collarA, collarB, w*0.52, w*0.48, 4)
	if lit {
		// Glowing arcane shard band near the upper collar.
		glowA := mzgrtLerp3(base, mid, 0.72)
		glowB := mzgrtLerp3(base, mid, 0.86)
		b.glow.addTaperedSegment(glowA, glowB, w*0.40, w*0.36, 4)
	}
}

func mzgrtAddFireBrazier(b *mzgrtBuckets, cx, y0, cz, s float64, lit, arcane bool) {
	// Pedestal + metal fire bowl + flame/arcane core.
	pedH := s * 0.92
	bowlH := s * 0.42
	b.trim.addChamferedBox(cx, y0+pedH*0.16, cz, s*1.12, pedH*0.32, s*1.12, s*0.08)
	b.metal.addTaperedCylinder(cx, y0+pedH*0.30, cz, s*0.36, s*0.26, pedH*0.70, 8)
	b.metal.addTaperedCylinder(cx, y0+pedH, cz, s*0.28, s*0.62, bowlH, 8)
	// Rim collar.
	b.metal.addTaperedCylinder(cx, y0+pedH+bowlH*0.82, cz, s*0.64, s*0.66, bowlH*0.20, 8)

	bedY := y0 + pedH + bowlH*0.88
	if lit {
		if arcane {
			// Faceted arcane flame crystal.
			b.glow.addPyramid(cx, bedY, cz, s*0.68, s*0.68, s*0.95)
			b.glow.addTaperedCylinder(cx, bedY-0.02, cz, s*0.48, s*0.40, s*0.14, 8)
		} else {
			// Layered fire ember bed + central flame cone.
			b.glow.addTaperedCylinder(cx, bedY-0.02, cz, s*0.48, s*0.42, s*0.16, 8)
			b.glow.addPyramid(cx, bedY+s*0.08, cz, s*0.58, s*0.58, s*0.82)
		}
	} else {
		// Unlit dark charcoal bed.
		b.dark.addTaperedCylinder(cx, bedY-0.02, cz, s*0.46, s*0.34, s*0.14, 8)
	}
}

// -----------------------------------------------------------------------------
// Procedural Geometry Primitives
// -----------------------------------------------------------------------------

type mzgrtSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mzgrtSubmesh) addTri(a, b, c math3d.Vec3, ua, ub, uc math3d.Vec2) {
	ab := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	ac := math3d.Vec3{X: c.X - a.X, Y: c.Y - a.Y, Z: c.Z - a.Z}
	cr := mzgrtCross(ab, ac)
	if mzgrtLen(cr) < 1e-8 {
		return
	}
	n := mzgrtNormalize(cr)
	base := uint32(len(m.positions))
	m.positions = append(m.positions, a, b, c)
	m.normals = append(m.normals, n, n, n)
	m.uvs = append(m.uvs, ua, ub, uc)
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mzgrtSubmesh) addQuad(a, b, c, d math3d.Vec3) {
	ab := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	ad := math3d.Vec3{X: d.X - a.X, Y: d.Y - a.Y, Z: d.Z - a.Z}
	cr := mzgrtCross(ab, ad)
	if mzgrtLen(cr) < 1e-8 {
		return
	}
	n := mzgrtNormalize(cr)
	base := uint32(len(m.positions))
	m.positions = append(m.positions, a, b, c, d)
	m.normals = append(m.normals, n, n, n, n)
	m.uvs = append(m.uvs,
		math3d.Vec2{X: 0, Y: 0},
		math3d.Vec2{X: 1, Y: 0},
		math3d.Vec2{X: 1, Y: 1},
		math3d.Vec2{X: 0, Y: 1},
	)
	m.indices = append(m.indices, base, base+1, base+2, base, base+2, base+3)
}

func (m *mzgrtSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	if sx <= 1e-5 || sy <= 1e-5 || sz <= 1e-5 {
		return
	}
	hx, hy, hz := float32(sx*0.5), float32(sy*0.5), float32(sz*0.5)
	x, y, z := float32(cx), float32(cy), float32(cz)
	p000 := math3d.Vec3{X: x - hx, Y: y - hy, Z: z - hz}
	p100 := math3d.Vec3{X: x + hx, Y: y - hy, Z: z - hz}
	p110 := math3d.Vec3{X: x + hx, Y: y + hy, Z: z - hz}
	p010 := math3d.Vec3{X: x - hx, Y: y + hy, Z: z - hz}
	p001 := math3d.Vec3{X: x - hx, Y: y - hy, Z: z + hz}
	p101 := math3d.Vec3{X: x + hx, Y: y - hy, Z: z + hz}
	p111 := math3d.Vec3{X: x + hx, Y: y + hy, Z: z + hz}
	p011 := math3d.Vec3{X: x - hx, Y: y + hy, Z: z + hz}

	m.addQuad(p001, p101, p111, p011) // +Z
	m.addQuad(p100, p000, p010, p110) // -Z
	m.addQuad(p101, p100, p110, p111) // +X
	m.addQuad(p000, p001, p011, p010) // -X
	m.addQuad(p011, p111, p110, p010) // +Y
	m.addQuad(p000, p100, p101, p001) // -Y
}

func (m *mzgrtSubmesh) addChamferedBox(cx, cy, cz, sx, sy, sz, ch float64) {
	c := mzgrtMin(ch, mzgrtMin(sx, mzgrtMin(sy, sz))*0.24)
	if c <= 1e-4 {
		m.addBox(cx, cy, cz, sx, sy, sz)
		return
	}
	m.addBox(cx, cy-c*0.25, cz, sx, sy-c*0.5, sz)
	y0 := cy + sy*0.5 - c
	y1 := cy + sy*0.5
	m.addBatteredFrustum(cx, y0, cz, sx, sz, sx-2*c, sz-2*c, y1-y0)
}

func (m *mzgrtSubmesh) addBatteredFrustum(cx, y0, cz, botW, botD, topW, topD, h float64) {
	if h <= 1e-5 || botW <= 1e-5 || botD <= 1e-5 || topW <= 1e-5 || topD <= 1e-5 {
		return
	}
	y1 := y0 + h
	hbw, hbd := botW*0.5, botD*0.5
	htw, htd := topW*0.5, topD*0.5

	b0 := math3d.Vec3{X: float32(cx - hbw), Y: float32(y0), Z: float32(cz + hbd)}
	b1 := math3d.Vec3{X: float32(cx + hbw), Y: float32(y0), Z: float32(cz + hbd)}
	b2 := math3d.Vec3{X: float32(cx + hbw), Y: float32(y0), Z: float32(cz - hbd)}
	b3 := math3d.Vec3{X: float32(cx - hbw), Y: float32(y0), Z: float32(cz - hbd)}

	t0 := math3d.Vec3{X: float32(cx - htw), Y: float32(y1), Z: float32(cz + htd)}
	t1 := math3d.Vec3{X: float32(cx + htw), Y: float32(y1), Z: float32(cz + htd)}
	t2 := math3d.Vec3{X: float32(cx + htw), Y: float32(y1), Z: float32(cz - htd)}
	t3 := math3d.Vec3{X: float32(cx - htw), Y: float32(y1), Z: float32(cz - htd)}

	m.addQuad(b0, b1, t1, t0) // +Z
	m.addQuad(b1, b2, t2, t1) // +X
	m.addQuad(b2, b3, t3, t2) // -Z
	m.addQuad(b3, b0, t0, t3) // -X
	m.addQuad(t0, t1, t2, t3) // +Y top
	m.addQuad(b3, b2, b1, b0) // -Y bottom
}

func (m *mzgrtSubmesh) addPyramid(cx, y0, cz, w, d, h float64) {
	if w <= 1e-5 || d <= 1e-5 || h <= 1e-5 {
		return
	}
	hw, hd := w*0.5, d*0.5
	b0 := math3d.Vec3{X: float32(cx - hw), Y: float32(y0), Z: float32(cz + hd)}
	b1 := math3d.Vec3{X: float32(cx + hw), Y: float32(y0), Z: float32(cz + hd)}
	b2 := math3d.Vec3{X: float32(cx + hw), Y: float32(y0), Z: float32(cz - hd)}
	b3 := math3d.Vec3{X: float32(cx - hw), Y: float32(y0), Z: float32(cz - hd)}
	apex := math3d.Vec3{X: float32(cx), Y: float32(y0 + h), Z: float32(cz)}

	u0 := math3d.Vec2{X: 0, Y: 0}
	u1 := math3d.Vec2{X: 1, Y: 0}
	uApex := math3d.Vec2{X: 0.5, Y: 1}
	m.addTri(b0, b1, apex, u0, u1, uApex)
	m.addTri(b1, b2, apex, u0, u1, uApex)
	m.addTri(b2, b3, apex, u0, u1, uApex)
	m.addTri(b3, b0, apex, u0, u1, uApex)
	m.addQuad(b3, b2, b1, b0)
}

func (m *mzgrtSubmesh) addInvertedPyramid(cx, yTop, cz, w, d, h float64) {
	if w <= 1e-5 || d <= 1e-5 || h <= 1e-5 {
		return
	}
	hw, hd := w*0.5, d*0.5
	t0 := math3d.Vec3{X: float32(cx - hw), Y: float32(yTop), Z: float32(cz + hd)}
	t1 := math3d.Vec3{X: float32(cx + hw), Y: float32(yTop), Z: float32(cz + hd)}
	t2 := math3d.Vec3{X: float32(cx + hw), Y: float32(yTop), Z: float32(cz - hd)}
	t3 := math3d.Vec3{X: float32(cx - hw), Y: float32(yTop), Z: float32(cz - hd)}
	apex := math3d.Vec3{X: float32(cx), Y: float32(yTop - h), Z: float32(cz)}

	u0 := math3d.Vec2{X: 0, Y: 1}
	u1 := math3d.Vec2{X: 1, Y: 1}
	uApex := math3d.Vec2{X: 0.5, Y: 0}
	m.addTri(t1, t0, apex, u1, u0, uApex)
	m.addTri(t2, t1, apex, u1, u0, uApex)
	m.addTri(t3, t2, apex, u1, u0, uApex)
	m.addTri(t0, t3, apex, u1, u0, uApex)
	m.addQuad(t0, t1, t2, t3)
}

func (m *mzgrtSubmesh) addOrientedBox(a, b math3d.Vec3, w, d float64) {
	axis := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	if mzgrtLen(axis) < 1e-6 {
		return
	}
	dir := mzgrtNormalize(axis)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mzgrtNormalize(mzgrtCross(ref, dir))
	v := mzgrtNormalize(mzgrtCross(dir, u))
	hw, hd := float32(w*0.5), float32(d*0.5)

	corner := func(p math3d.Vec3, su, sv float32) math3d.Vec3 {
		return math3d.Vec3{
			X: p.X + u.X*hw*su + v.X*hd*sv,
			Y: p.Y + u.Y*hw*su + v.Y*hd*sv,
			Z: p.Z + u.Z*hw*su + v.Z*hd*sv,
		}
	}

	a0 := corner(a, -1, -1)
	a1 := corner(a, 1, -1)
	a2 := corner(a, 1, 1)
	a3 := corner(a, -1, 1)
	b0 := corner(b, -1, -1)
	b1 := corner(b, 1, -1)
	b2 := corner(b, 1, 1)
	b3 := corner(b, -1, 1)

	m.addQuad(a0, a1, b1, b0)
	m.addQuad(a1, a2, b2, b1)
	m.addQuad(a2, a3, b3, b2)
	m.addQuad(a3, a0, b0, b3)
	m.addQuad(b0, b1, b2, b3)
	m.addQuad(a3, a2, a1, a0)
}

func (m *mzgrtSubmesh) addTaperedCylinder(cx, y0, cz, rBot, rTop, h float64, segs int) {
	if segs < 3 || h <= 1e-6 {
		return
	}
	y1 := y0 + h
	botC := math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}
	topC := math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)}

	bot := make([]math3d.Vec3, segs)
	top := make([]math3d.Vec3, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		bot[i] = math3d.Vec3{X: float32(cx + ca*rBot), Y: float32(y0), Z: float32(cz + sa*rBot)}
		top[i] = math3d.Vec3{X: float32(cx + ca*rTop), Y: float32(y1), Z: float32(cz + sa*rTop)}
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		m.addQuad(bot[ni], bot[i], top[i], top[ni])
		if rTop > 1e-5 {
			m.addTri(topC, top[ni], top[i], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})
		}
		if rBot > 1e-5 {
			m.addTri(botC, bot[i], bot[ni], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})
		}
	}
}

func (m *mzgrtSubmesh) addTaperedSegment(a, b math3d.Vec3, rA, rB float64, segs int) {
	axis := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	if mzgrtLen(axis) < 1e-6 || segs < 3 {
		return
	}
	dir := mzgrtNormalize(axis)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(dir.Y)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	u := mzgrtNormalize(mzgrtCross(ref, dir))
	v := mzgrtNormalize(mzgrtCross(dir, u))

	ringA := make([]math3d.Vec3, segs)
	ringB := make([]math3d.Vec3, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i)*2.0*math.Pi/float64(segs) + math.Pi*0.25
		ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
		nx := u.X*ca + v.X*sa
		ny := u.Y*ca + v.Y*sa
		nz := u.Z*ca + v.Z*sa
		ringA[i] = math3d.Vec3{X: a.X + nx*float32(rA), Y: a.Y + ny*float32(rA), Z: a.Z + nz*float32(rA)}
		ringB[i] = math3d.Vec3{X: b.X + nx*float32(rB), Y: b.Y + ny*float32(rB), Z: b.Z + nz*float32(rB)}
	}
	for i := 0; i < segs; i++ {
		ni := (i + 1) % segs
		m.addQuad(ringA[i], ringA[ni], ringB[ni], ringB[i])
		if rB > 1e-5 {
			m.addTri(b, ringB[i], ringB[ni], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})
		}
		if rA > 1e-5 {
			m.addTri(a, ringA[ni], ringA[i], math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0.5}, math3d.Vec2{X: 0.5, Y: 1})
		}
	}
}

// -----------------------------------------------------------------------------
// Math, Color, PRNG & File Helpers
// -----------------------------------------------------------------------------

type mzgrtRNG struct {
	state uint64
}

func mzgrtNewRNG(seed int64) *mzgrtRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mzgrtRNG{state: s}
}

func (r *mzgrtRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mzgrtRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func mzgrtCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mzgrtLen(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func mzgrtNormalize(v math3d.Vec3) math3d.Vec3 {
	l := mzgrtLen(v)
	if l < 1e-8 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mzgrtLerp3(a, b math3d.Vec3, t float64) math3d.Vec3 {
	ft := float32(t)
	return math3d.Vec3{
		X: a.X + (b.X-a.X)*ft,
		Y: a.Y + (b.Y-a.Y)*ft,
		Z: a.Z + (b.Z-a.Z)*ft,
	}
}

func mzgrtClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mzgrtMin(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func mzgrtMax(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func mzgrtMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func mzgrtHexRGB(hex string) [3]float64 {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return [3]float64{0.5, 0.5, 0.5}
	}
	hexByte := func(lo, hi byte) float64 {
		val := func(c byte) int {
			switch {
			case c >= '0' && c <= '9':
				return int(c - '0')
			case c >= 'a' && c <= 'f':
				return int(c-'a') + 10
			case c >= 'A' && c <= 'F':
				return int(c-'A') + 10
			default:
				return 0
			}
		}
		v := float64(val(lo)*16+val(hi)) / 255.0
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return [3]float64{
		hexByte(s[0], s[1]),
		hexByte(s[2], s[3]),
		hexByte(s[4], s[5]),
	}
}

func mzgrtCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mzgrtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshpyramid-*.tmp")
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
