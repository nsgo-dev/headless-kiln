package meshru

import (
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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

const (
	mrnaDefaultStyle = "enchanting"
	mrnaDefaultGlow  = 1.0
	mrnaDefaultSeed  = int64(1)

	mrnaMinPillars = 2
	mrnaMaxPillars = 8
)

var MeshrunealtarCommand = &clikit.Command{
	Name:    "meshrunealtar",
	Summary: "Generate procedural RPG rune altar GLBs (enchanting, druidic, obsidian)",
	Define:  mrnaAltarDefine,
}

type mrnaOptions struct {
	style   string
	width   float64
	depth   float64
	height  float64
	pillars int
	glow    float64
	seed    int64
}

type mrnaReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Pillars   int        `json:"pillars"`
	Glow      float64    `json:"glow"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mrnaAltarResult struct {
	clikit.Result
	mrnaReport
}

func mrnaAltarDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		pillars int
		lit     bool
		glow    float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mrnaDefaultStyle, "altar `style`: enchanting, druidic, or obsidian")
	fs.Float64Var(&width, "width", 0, "altar footprint `width` in meters (0 uses style default)")
	fs.Float64Var(&depth, "depth", 0, "altar footprint `depth` in meters (0 uses style default)")
	fs.Float64Var(&height, "height", 0, "overall altar `height` in meters (0 uses style default)")
	fs.IntVar(&pillars, "pillars", 0, "number of surrounding pillars, monoliths, or braziers (2..8; 0 uses style default)")
	fs.BoolVar(&lit, "lit", true, "light the runes and crystals with emissive glow")
	fs.Float64Var(&glow, "glow-intensity", mrnaDefaultGlow, "emissive rune and crystal `intensity` multiplier with -lit (>= 0)")
	fs.Int64Var(&seed, "seed", mrnaDefaultSeed, "deterministic PRNG `seed`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh runealtar takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh runealtar needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mrnaValidStyle(styleNorm) {
			return clikit.Usagef("-style must be enchanting, druidic, or obsidian, got %q", style)
		}

		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			visited[f.Name] = true
		})

		if visited["width"] && (math.IsNaN(width) || math.IsInf(width, 0) || width <= 0) {
			return clikit.Usagef("-width must be finite and > 0, got %v", width)
		}
		if visited["depth"] && (math.IsNaN(depth) || math.IsInf(depth, 0) || depth <= 0) {
			return clikit.Usagef("-depth must be finite and > 0, got %v", depth)
		}
		if visited["height"] && (math.IsNaN(height) || math.IsInf(height, 0) || height <= 0) {
			return clikit.Usagef("-height must be finite and > 0, got %v", height)
		}
		if visited["pillars"] && (pillars < mrnaMinPillars || pillars > mrnaMaxPillars) {
			return clikit.Usagef("-pillars must be in [%d, %d], got %d", mrnaMinPillars, mrnaMaxPillars, pillars)
		}
		if math.IsNaN(glow) || math.IsInf(glow, 0) || glow < 0 {
			return clikit.Usagef("-glow-intensity must be finite and >= 0, got %v", glow)
		}
		if !lit {
			glow = 0
		}

		opts := mrnaOptions{
			style:   styleNorm,
			width:   width,
			depth:   depth,
			height:  height,
			pillars: pillars,
			glow:    glow,
			seed:    seed,
		}

		rep, err := mrnaWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mrnaAltarResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshrunealtar"},
			mrnaReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, pillars=%d, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Pillars, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mrnaValidStyle(s string) bool {
	switch s {
	case "enchanting", "druidic", "obsidian":
		return true
	default:
		return false
	}
}

func mrnaResolveOptions(opts mrnaOptions) mrnaOptions {
	if opts.style == "" {
		opts.style = mrnaDefaultStyle
	}
	switch opts.style {
	case "druidic":
		if opts.width <= 0 {
			opts.width = 3.2
		}
		if opts.depth <= 0 {
			opts.depth = 3.2
		}
		if opts.height <= 0 {
			opts.height = 2.5
		}
		if opts.pillars == 0 {
			opts.pillars = 6
		}
	case "obsidian":
		if opts.width <= 0 {
			opts.width = 2.6
		}
		if opts.depth <= 0 {
			opts.depth = 2.6
		}
		if opts.height <= 0 {
			opts.height = 2.6
		}
		if opts.pillars == 0 {
			opts.pillars = 4
		}
	default: // enchanting
		if opts.width <= 0 {
			opts.width = 2.8
		}
		if opts.depth <= 0 {
			opts.depth = 2.8
		}
		if opts.height <= 0 {
			opts.height = 2.4
		}
		if opts.pillars == 0 {
			opts.pillars = 4
		}
	}
	if opts.glow < 0 {
		opts.glow = 0
	}
	return opts
}

type mrnaPalette struct {
	stonePrimary   scenemodel.Material
	stoneSecondary scenemodel.Material
	metalOrWood    scenemodel.Material
	accentPrimary  scenemodel.Material
	accentDetail   scenemodel.Material
	runeGlow       scenemodel.Material
	crystalGlow    scenemodel.Material
}

func mrnaMaterialsForStyle(style string, glow float64) mrnaPalette {
	g := float32(glow)
	switch style {
	case "druidic":
		return mrnaPalette{
			stonePrimary: scenemodel.Material{
				Name:      "altar_mossy_stone",
				BaseColor: math3d.Vec4{X: 0.36, Y: 0.40, Z: 0.34, W: 1.0},
				Roughness: 0.90,
				Metallic:  0.02,
			},
			stoneSecondary: scenemodel.Material{
				Name:      "altar_forest_moss",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.33, Z: 0.15, W: 1.0},
				Roughness: 0.94,
				Metallic:  0.01,
			},
			metalOrWood: scenemodel.Material{
				Name:      "altar_gnarled_root",
				BaseColor: math3d.Vec4{X: 0.24, Y: 0.17, Z: 0.11, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.02,
			},
			accentPrimary: scenemodel.Material{
				Name:      "altar_emerald_water",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.66, Z: 0.45, W: 1.0},
				Roughness: 0.12,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: 0.22 * g, Y: 1.35 * g, Z: 0.78 * g},
			},
			accentDetail: scenemodel.Material{
				Name:      "altar_offering_stone",
				BaseColor: math3d.Vec4{X: 0.49, Y: 0.51, Z: 0.47, W: 1.0},
				Roughness: 0.85,
				Metallic:  0.03,
			},
			runeGlow: scenemodel.Material{
				Name:      "altar_emerald_runes",
				BaseColor: math3d.Vec4{X: 0.24, Y: 0.98, Z: 0.60, W: 1.0},
				Roughness: 0.20,
				Metallic:  0.08,
				Emissive:  math3d.Vec3{X: 0.25 * g, Y: 1.80 * g, Z: 0.85 * g},
			},
			crystalGlow: scenemodel.Material{
				Name:      "altar_spirit_crystal",
				BaseColor: math3d.Vec4{X: 0.48, Y: 1.0, Z: 0.72, W: 1.0},
				Roughness: 0.12,
				Metallic:  0.10,
				Emissive:  math3d.Vec3{X: 0.55 * g, Y: 2.00 * g, Z: 1.15 * g},
			},
		}
	case "obsidian":
		return mrnaPalette{
			stonePrimary: scenemodel.Material{
				Name:      "altar_obsidian",
				BaseColor: math3d.Vec4{X: 0.08, Y: 0.09, Z: 0.11, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.15,
			},
			stoneSecondary: scenemodel.Material{
				Name:      "altar_rough_basalt",
				BaseColor: math3d.Vec4{X: 0.15, Y: 0.15, Z: 0.17, W: 1.0},
				Roughness: 0.86,
				Metallic:  0.06,
			},
			metalOrWood: scenemodel.Material{
				Name:      "altar_wrought_iron",
				BaseColor: math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.88,
			},
			accentPrimary: scenemodel.Material{
				Name:      "altar_tarnished_bronze",
				BaseColor: math3d.Vec4{X: 0.48, Y: 0.35, Z: 0.20, W: 1.0},
				Roughness: 0.42,
				Metallic:  0.85,
			},
			accentDetail: scenemodel.Material{
				Name:      "altar_brazier_embers",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.07, Z: 0.05, W: 1.0},
				Roughness: 0.80,
				Metallic:  0.04,
				Emissive:  math3d.Vec3{X: 1.60 * g, Y: 0.35 * g, Z: 0.08 * g},
			},
			runeGlow: scenemodel.Material{
				Name:      "altar_crimson_runes",
				BaseColor: math3d.Vec4{X: 0.96, Y: 0.16, Z: 0.21, W: 1.0},
				Roughness: 0.20,
				Metallic:  0.10,
				Emissive:  math3d.Vec3{X: 2.10 * g, Y: 0.18 * g, Z: 0.25 * g},
			},
			crystalGlow: scenemodel.Material{
				Name:      "altar_blood_crystal",
				BaseColor: math3d.Vec4{X: 0.98, Y: 0.11, Z: 0.17, W: 1.0},
				Roughness: 0.12,
				Metallic:  0.18,
				Emissive:  math3d.Vec3{X: 2.40 * g, Y: 0.15 * g, Z: 0.22 * g},
			},
		}
	default: // enchanting
		return mrnaPalette{
			stonePrimary: scenemodel.Material{
				Name:      "altar_carved_granite",
				BaseColor: math3d.Vec4{X: 0.39, Y: 0.41, Z: 0.45, W: 1.0},
				Roughness: 0.84,
				Metallic:  0.04,
			},
			stoneSecondary: scenemodel.Material{
				Name:      "altar_slate_trim",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.24, Z: 0.28, W: 1.0},
				Roughness: 0.78,
				Metallic:  0.06,
			},
			metalOrWood: scenemodel.Material{
				Name:      "altar_gilded_brass",
				BaseColor: math3d.Vec4{X: 0.81, Y: 0.64, Z: 0.28, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.92,
			},
			accentPrimary: scenemodel.Material{
				Name:      "altar_spellbook_leather",
				BaseColor: math3d.Vec4{X: 0.30, Y: 0.13, Z: 0.11, W: 1.0},
				Roughness: 0.76,
				Metallic:  0.04,
			},
			accentDetail: scenemodel.Material{
				Name:      "altar_parchment_wax",
				BaseColor: math3d.Vec4{X: 0.90, Y: 0.85, Z: 0.76, W: 1.0},
				Roughness: 0.82,
				Metallic:  0.02,
			},
			runeGlow: scenemodel.Material{
				Name:      "altar_arcane_runes",
				BaseColor: math3d.Vec4{X: 0.30, Y: 0.91, Z: 1.0, W: 1.0},
				Roughness: 0.18,
				Metallic:  0.10,
				Emissive:  math3d.Vec3{X: 0.35 * g, Y: 1.65 * g, Z: 2.20 * g},
			},
			crystalGlow: scenemodel.Material{
				Name:      "altar_soul_crystal",
				BaseColor: math3d.Vec4{X: 0.54, Y: 0.96, Z: 1.0, W: 1.0},
				Roughness: 0.10,
				Metallic:  0.15,
				Emissive:  math3d.Vec3{X: 0.70 * g, Y: 1.90 * g, Z: 2.40 * g},
			},
		}
	}
}

type mrnaBuilder struct {
	stonePrimary   *mrnaSubmesh
	stoneSecondary *mrnaSubmesh
	metalOrWood    *mrnaSubmesh
	accentPrimary  *mrnaSubmesh
	accentDetail   *mrnaSubmesh
	runeGlow       *mrnaSubmesh
	crystalGlow    *mrnaSubmesh
	rng            *rand.Rand
}

func mrnaNewBuilder(seed int64) *mrnaBuilder {
	return &mrnaBuilder{
		stonePrimary:   &mrnaSubmesh{},
		stoneSecondary: &mrnaSubmesh{},
		metalOrWood:    &mrnaSubmesh{},
		accentPrimary:  &mrnaSubmesh{},
		accentDetail:   &mrnaSubmesh{},
		runeGlow:       &mrnaSubmesh{},
		crystalGlow:    &mrnaSubmesh{},
		rng:            rand.New(rand.NewSource(seed)),
	}
}

func mrnaBuildScene(opts mrnaOptions) (*scenemodel.Built, mrnaReport, error) {
	cfg := mrnaResolveOptions(opts)
	b := mrnaNewBuilder(cfg.seed)

	switch cfg.style {
	case "enchanting":
		b.buildEnchanting(cfg)
	case "druidic":
		b.buildDruidic(cfg)
	case "obsidian":
		b.buildObsidian(cfg)
	default:
		return nil, mrnaReport{}, fmt.Errorf("gen mesh runealtar: unsupported style %q", cfg.style)
	}

	pal := mrnaMaterialsForStyle(cfg.style, cfg.glow)
	type mrnaGroup struct {
		mesh *mrnaSubmesh
		mat  scenemodel.Material
	}
	groups := []mrnaGroup{
		{b.stonePrimary, pal.stonePrimary},
		{b.stoneSecondary, pal.stoneSecondary},
		{b.metalOrWood, pal.metalOrWood},
		{b.accentPrimary, pal.accentPrimary},
		{b.accentDetail, pal.accentDetail},
		{b.runeGlow, pal.runeGlow},
		{b.crystalGlow, pal.crystalGlow},
	}

	// Ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, g := range groups {
		for _, p := range g.mesh.positions {
			if y := float64(p.Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 0) && minY != 0 {
		for _, g := range groups {
			for i := range g.mesh.positions {
				g.mesh.positions[i].Y = float32(float64(g.mesh.positions[i].Y) - minY)
			}
		}
	}

	parts := make([]scenemodel.Part, 0, len(groups))
	matNames := make([]string, 0, len(groups))
	for _, g := range groups {
		if len(g.mesh.positions) == 0 || len(g.mesh.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   g.mesh.indices,
			},
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
		matNames = append(matNames, g.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("rune_altar")
	if err := root.AddChild(node); err != nil {
		return nil, mrnaReport{}, fmt.Errorf("gen mesh runealtar: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"rune_altar": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "rune_altar",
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

	rep := mrnaReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Pillars:   cfg.pillars,
		Glow:      cfg.glow,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mrnaCleanVec3(bMin),
		BoundsMax: mrnaCleanVec3(bMax),
	}
	return built, rep, nil
}

func mrnaWriteGLB(outPath string, opts mrnaOptions) (mrnaReport, error) {
	built, rep, err := mrnaBuildScene(opts)
	if err != nil {
		return mrnaReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mrnaReport{}, fmt.Errorf("gen mesh runealtar: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mrnaReport{}, fmt.Errorf("gen mesh runealtar: mkdir: %w", err)
	}
	if err := mrnaWriteFileAtomic(outPath, glbBytes); err != nil {
		return mrnaReport{}, fmt.Errorf("gen mesh runealtar: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mrnaWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshrunealtar-*.tmp")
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

func mrnaCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-7 {
			v[i] = 0
		}
	}
	return v
}

// ============================================================================
// Style 1: RPG Arcane Enchanting Altar
// ============================================================================

func (b *mrnaBuilder) buildEnchanting(cfg mrnaOptions) {
	rx := cfg.width * 0.5
	rz := cfg.depth * 0.5
	rBase := math.Min(rx, rz)
	h := cfg.height
	sx := rx / rBase
	sz := rz / rBase

	// 1. Circular stepped stone dais (3 concentric tiers with slate trim collars).
	stepH := h * 0.045
	tiers := []struct {
		rFrac float64
		y0    float64
		y1    float64
	}{
		{1.00, 0.0, stepH},
		{0.86, stepH, stepH * 2.0},
		{0.73, stepH * 2.0, stepH * 3.1},
	}
	for idx, tier := range tiers {
		r := rBase * tier.rFrac
		b.stonePrimary.addEllipticCylinder(
			mrnaVec3{0, tier.y0, 0},
			mrnaVec3{0, tier.y1, 0},
			r*sx, r*sz, r*sx*0.985, r*sz*0.985, 24, true, true,
		)
		// Dark slate trim band around each step riser.
		b.stoneSecondary.addEllipticCylinder(
			mrnaVec3{0, tier.y1 - stepH*0.18, 0},
			mrnaVec3{0, tier.y1 + 0.004, 0},
			r*sx*0.992, r*sz*0.992, r*sx*0.975, r*sz*0.975, 24, false, true,
		)
		if idx == 2 {
			// Recessed glowing arcane floor rune ring on top dais.
			runeY := tier.y1 + 0.008
			b.addRuneCircle(runeY, rBase*0.64, rBase*0.60, sx, sz, 24, 12)
		}
	}

	daisTop := stepH * 3.1

	// 2. Central carved altar pedestal and rune-inlaid slab table.
	pedBaseY := daisTop
	pedTopY := daisTop + h*0.33
	slabThick := h * 0.075
	slabTopY := pedTopY + slabThick

	// Pedestal plinth, fluted shaft, and flared capital.
	b.stoneSecondary.addEllipticCylinder(
		mrnaVec3{0, pedBaseY, 0},
		mrnaVec3{0, pedBaseY + h*0.045, 0},
		rBase*0.32*sx, rBase*0.26*sz, rBase*0.26*sx, rBase*0.21*sz, 8, true, true,
	)
	b.stonePrimary.addEllipticCylinder(
		mrnaVec3{0, pedBaseY + h*0.045, 0},
		mrnaVec3{0, pedTopY - h*0.04, 0},
		rBase*0.22*sx, rBase*0.18*sz, rBase*0.20*sx, rBase*0.16*sz, 8, true, true,
	)
	// Vertical brass inlay strips along the pedestal faces.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		px := math.Cos(ang) * rBase * 0.21 * sx
		pz := math.Sin(ang) * rBase * 0.17 * sz
		b.metalOrWood.addBox(
			mrnaVec3{px, (pedBaseY + pedTopY) * 0.5, pz},
			mrnaVec3{rBase * 0.018, (pedTopY - pedBaseY) * 0.42, rBase * 0.018},
		)
	}
	b.stoneSecondary.addEllipticCylinder(
		mrnaVec3{0, pedTopY - h*0.04, 0},
		mrnaVec3{0, pedTopY, 0},
		rBase*0.21*sx, rBase*0.17*sz, rBase*0.34*sx, rBase*0.26*sz, 8, true, true,
	)

	// Carved altar slab table (bevelled double-tier stone slab).
	slabW := cfg.width * 0.44
	slabD := cfg.depth * 0.34
	b.stoneSecondary.addBox(
		mrnaVec3{0, pedTopY + slabThick*0.28, 0},
		mrnaVec3{slabW * 0.48, slabThick * 0.28, slabD * 0.48},
	)
	b.stonePrimary.addBox(
		mrnaVec3{0, pedTopY + slabThick*0.72, 0},
		mrnaVec3{slabW * 0.50, slabThick * 0.30, slabD * 0.50},
	)

	// Gilded brass corner brackets & glowing arcane rune inlays along the slab perimeter.
	for _, sxSign := range []float64{-1, 1} {
		for _, szSign := range []float64{-1, 1} {
			cx := sxSign * slabW * 0.49
			cz := szSign * slabD * 0.49
			b.metalOrWood.addBox(
				mrnaVec3{cx, pedTopY + slabThick*0.72, cz},
				mrnaVec3{slabW * 0.05, slabThick * 0.34, slabD * 0.06},
			)
		}
	}
	// Front & back glowing rune inlay strips on slab sides.
	for _, szSign := range []float64{-1, 1} {
		b.runeGlow.addBox(
			mrnaVec3{0, pedTopY + slabThick*0.72, szSign * (slabD*0.50 + 0.005)},
			mrnaVec3{slabW * 0.38, slabThick * 0.08, 0.006},
		)
	}
	// Left & right glowing rune inlay strips on slab sides.
	for _, sxSign := range []float64{-1, 1} {
		b.runeGlow.addBox(
			mrnaVec3{sxSign * (slabW*0.50 + 0.005), pedTopY + slabThick*0.72, 0},
			mrnaVec3{0.006, slabThick * 0.08, slabD * 0.34},
		)
	}
	// Glowing tabletop arcane sigil rectangle.
	b.runeGlow.addBox(
		mrnaVec3{0, slabTopY + 0.004, 0},
		mrnaVec3{slabW * 0.36, 0.004, slabD * 0.28},
	)
	b.stonePrimary.addBox(
		mrnaVec3{0, slabTopY + 0.006, 0},
		mrnaVec3{slabW * 0.32, 0.005, slabD * 0.24},
	)

	// 3. Levitating glowing crystal prism above intersecting gilded brass armillary rings.
	ringCenter := mrnaVec3{0, slabTopY + h*0.26, -slabD * 0.06}
	ringR := rBase * 0.21
	ringTube := rBase * 0.015

	// Horizontal gilded brass collar hover-base beneath the crystal.
	b.metalOrWood.addTorus(
		mrnaVec3{ringCenter.x, slabTopY + h*0.10, ringCenter.z},
		mrnaVec3{0, 1, 0},
		ringR*0.62, ringTube*0.95, 28, 10,
	)
	// Two tilted intersecting brass astrolabe rings.
	axis1 := mrnaVec3{0.34, 0.88, 0.33}.norm()
	axis2 := mrnaVec3{-0.42, 0.84, -0.34}.norm()
	b.metalOrWood.addTorus(ringCenter, axis1, ringR, ringTube, 32, 10)
	b.metalOrWood.addTorus(ringCenter, axis2, ringR*0.84, ringTube*0.82, 28, 10)

	// Small brass node spheres on outer ring.
	u1, v1 := mrnaOrthoBasis(axis1)
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi * 0.5
		p := ringCenter.add(u1.scale(math.Cos(ang) * ringR)).add(v1.scale(math.Sin(ang) * ringR))
		b.metalOrWood.addSphere(p, ringTube*1.7, ringTube*1.7, ringTube*1.7, 6, 8)
	}

	// Main levitating double-terminated hexagonal crystal prism.
	prismH := h * 0.22
	prismR := rBase * 0.075
	b.crystalGlow.addCrystalPrism(ringCenter, mrnaVec3{0, 1, 0}, prismR, prismH, 6)

	// 3 orbiting mini crystal shards.
	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3.0 + b.rng.Float64()*0.4
		orbitR := ringR * 0.72
		oy := ringCenter.y + math.Sin(ang*2.0)*h*0.04
		shardPos := mrnaVec3{
			ringCenter.x + math.Cos(ang)*orbitR,
			oy,
			ringCenter.z + math.Sin(ang)*orbitR,
		}
		shardAxis := mrnaVec3{math.Cos(ang) * 0.25, 1.0, math.Sin(ang) * 0.25}.norm()
		b.crystalGlow.addCrystalPrism(shardPos, shardAxis, prismR*0.30, prismH*0.34, 5)
	}

	// 4. Open spellbook lectern on the front side of the altar slab.
	lecternPos := mrnaVec3{0, slabTopY, slabD * 0.28}
	b.addSpellbookLectern(lecternPos, slabW*0.26, h*0.12)

	// 5. Surrounding soul-gem pillars and wax candle clusters.
	pillarDist := rBase * 0.80
	pillarH := h * 0.58
	pillarR := rBase * 0.085
	for i := 0; i < cfg.pillars; i++ {
		ang := float64(i)*2*math.Pi/float64(cfg.pillars) + math.Pi/float64(cfg.pillars)
		px := math.Cos(ang) * pillarDist * sx
		pz := math.Sin(ang) * pillarDist * sz
		baseY := stepH * 2.0
		if math.Hypot(px/sx, pz/sz) > rBase*0.86 {
			baseY = stepH
		}

		// Square stone plinth + fluted shaft + brass capital.
		b.stoneSecondary.addBox(
			mrnaVec3{px, baseY + pillarH*0.08, pz},
			mrnaVec3{pillarR * 1.35, pillarH * 0.08, pillarR * 1.35},
		)
		b.stonePrimary.addCylinder(
			mrnaVec3{px, baseY + pillarH*0.16, pz},
			mrnaVec3{px, baseY + pillarH*0.84, pz},
			pillarR*0.95, pillarR*0.82, 8, true, true,
		)
		b.metalOrWood.addCylinder(
			mrnaVec3{px, baseY + pillarH*0.84, pz},
			mrnaVec3{px, baseY + pillarH*0.94, pz},
			pillarR*0.88, pillarR*1.18, 8, true, true,
		)
		// 4 brass claw prongs cradling a floating soul-gem crystal.
		capTop := baseY + pillarH*0.94
		for p := 0; p < 4; p++ {
			pa := ang + float64(p)*math.Pi*0.5
			p0 := mrnaVec3{px + math.Cos(pa)*pillarR*0.85, capTop, pz + math.Sin(pa)*pillarR*0.85}
			p1 := mrnaVec3{px + math.Cos(pa)*pillarR*1.15, capTop + pillarH*0.14, pz + math.Sin(pa)*pillarR*1.15}
			b.metalOrWood.addCylinder(p0, p1, pillarR*0.14, pillarR*0.07, 6, true, true)
		}
		gemCenter := mrnaVec3{px, capTop + pillarH*0.17, pz}
		b.crystalGlow.addCrystalPrism(gemCenter, mrnaVec3{0, 1, 0}, pillarR*0.52, pillarH*0.24, 6)

		// Wax candle cluster next to each pillar base.
		for c := 0; c < 2; c++ {
			cAng := ang + (float64(c)-0.5)*0.45
			cRad := pillarR * 1.75
			cx := px - math.Cos(cAng)*cRad
			cz := pz - math.Sin(cAng)*cRad
			cH := h * (0.065 + b.rng.Float64()*0.055)
			cR := rBase * (0.017 + b.rng.Float64()*0.007)
			b.addCandle(mrnaVec3{cx, baseY, cz}, cR, cH)
		}
	}

	// Extra candles on the left and right back corners of the altar slab.
	for _, sxSign := range []float64{-1, 1} {
		cx := sxSign * slabW * 0.38
		cz := -slabD * 0.34
		b.addCandle(mrnaVec3{cx, slabTopY, cz}, rBase*0.020, h*0.085)
		b.addCandle(mrnaVec3{cx - sxSign*rBase*0.045, slabTopY, cz + rBase*0.035}, rBase*0.016, h*0.060)
	}
}

func (b *mrnaBuilder) addSpellbookLectern(base mrnaVec3, width, height float64) {
	// Brass pedestal stand & angled cradle.
	b.metalOrWood.addBox(
		mrnaVec3{base.x, base.y + height*0.12, base.z},
		mrnaVec3{width * 0.30, height * 0.12, width * 0.24},
	)
	b.metalOrWood.addCylinder(
		mrnaVec3{base.x, base.y + height*0.22, base.z},
		mrnaVec3{base.x, base.y + height*0.72, base.z},
		width*0.08, width*0.06, 8, true, true,
	)

	// Tilted lectern desk facing +Z.
	tilt := 0.42 // radians toward viewer (+Z)
	deskUp := mrnaVec3{0, math.Cos(tilt), math.Sin(tilt)}.norm()
	deskFwd := mrnaVec3{0, -math.Sin(tilt), math.Cos(tilt)}.norm()
	deskRight := mrnaVec3{1, 0, 0}
	deskCenter := mrnaVec3{base.x, base.y + height*0.78, base.z}

	// Leather/wood lectern board.
	b.accentPrimary.addOrientedBox(
		deskCenter, deskRight, deskUp, deskFwd,
		mrnaVec3{width * 0.50, height * 0.07, width * 0.36},
	)
	// Brass lip at bottom edge of lectern to hold the book.
	lipPos := deskCenter.add(deskFwd.scale(width * 0.34)).add(deskUp.scale(height * 0.10))
	b.metalOrWood.addOrientedBox(
		lipPos, deskRight, deskUp, deskFwd,
		mrnaVec3{width * 0.50, height * 0.06, width * 0.04},
	)

	// Open spellbook resting on the lectern: spine + angled left/right covers & parchment page blocks.
	bookBase := deskCenter.add(deskUp.scale(height * 0.12))
	b.accentPrimary.addOrientedBox(
		bookBase, deskRight, deskUp, deskFwd,
		mrnaVec3{width * 0.05, height * 0.05, width * 0.30},
	)
	for _, side := range []float64{-1, 1} {
		// Slight open-book dihedral tilt.
		pageTilt := side * 0.16
		pRight := deskRight.scale(math.Cos(pageTilt)).add(deskUp.scale(math.Sin(pageTilt))).norm()
		pUp := deskFwd.cross(pRight).norm()
		if pUp.dot(deskUp) < 0 {
			pUp = pUp.scale(-1)
		}
		coverPos := bookBase.add(pRight.scale(side * width * 0.24))
		b.accentPrimary.addOrientedBox(
			coverPos, pRight, pUp, deskFwd,
			mrnaVec3{width * 0.23, height * 0.035, width * 0.31},
		)
		pagePos := coverPos.add(pUp.scale(height * 0.06))
		b.accentDetail.addOrientedBox(
			pagePos, pRight, pUp, deskFwd,
			mrnaVec3{width * 0.21, height * 0.045, width * 0.28},
		)
		// Glowing arcane text lines on each open page.
		runePos := pagePos.add(pUp.scale(height * 0.05))
		b.runeGlow.addOrientedBox(
			runePos, pRight, pUp, deskFwd,
			mrnaVec3{width * 0.14, height * 0.012, width * 0.18},
		)
	}
}

func (b *mrnaBuilder) addCandle(base mrnaVec3, r, h float64) {
	b.accentDetail.addCylinder(
		base,
		mrnaVec3{base.x, base.y + h, base.z},
		r*1.08, r*0.92, 10, true, true,
	)
	// Melted wax rim collar.
	b.accentDetail.addTorus(
		mrnaVec3{base.x, base.y + h*0.96, base.z},
		mrnaVec3{0, 1, 0},
		r*0.85, r*0.22, 10, 6,
	)
	// Glowing flame teardrop.
	flameCenter := mrnaVec3{base.x, base.y + h + r*1.35, base.z}
	b.crystalGlow.addSphere(flameCenter, r*0.48, r*1.25, r*0.48, 6, 8)
}

func (b *mrnaBuilder) addRuneCircle(y, outerR, innerR, sx, sz float64, segs, glyphs int) {
	midR := (outerR + innerR) * 0.5
	bandW := (outerR - innerR) * 0.5
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2 * math.Pi / float64(segs)
		aMid := (a0 + a1) * 0.5
		p0 := mrnaVec3{math.Cos(a0) * midR * sx, y, math.Sin(a0) * midR * sz}
		p1 := mrnaVec3{math.Cos(a1) * midR * sx, y, math.Sin(a1) * midR * sz}
		segVec := p1.sub(p0)
		segLen := segVec.len()
		if segLen < 1e-6 {
			continue
		}
		tang := segVec.scale(1.0 / segLen)
		up := mrnaVec3{0, 1, 0}
		rad := up.cross(tang).norm()
		center := p0.add(p1).scale(0.5)
		// Leave subtle breaks for carved rune rhythm.
		b.runeGlow.addOrientedBox(center, tang, up, rad, mrnaVec3{segLen * 0.44, 0.005, bandW * 0.85})

		// Radial glyph ticks at regular intervals.
		if glyphs > 0 && i%(segs/glyphs) == 0 {
			gPos := mrnaVec3{math.Cos(aMid) * (innerR - bandW*1.6) * sx, y, math.Sin(aMid) * (innerR - bandW*1.6) * sz}
			gRad := mrnaVec3{math.Cos(aMid), 0, math.Sin(aMid)}.norm()
			gTang := up.cross(gRad).norm()
			b.runeGlow.addOrientedBox(gPos, gRad, up, gTang, mrnaVec3{bandW * 1.4, 0.005, bandW * 0.45})
		}
	}
}

// ============================================================================
// Style 2: Ancient Mossy Druidic Standing-Stone Ritual Table
// ============================================================================

func (b *mrnaBuilder) buildDruidic(cfg mrnaOptions) {
	rx := cfg.width * 0.5
	rz := cfg.depth * 0.5
	rBase := math.Min(rx, rz)
	h := cfg.height
	sx := rx / rBase
	sz := rz / rBase

	// 1. Irregular mossy earth & flagstone mound base.
	moundH := h * 0.10
	b.stoneSecondary.addEllipticCylinder(
		mrnaVec3{0, 0, 0},
		mrnaVec3{0, moundH * 0.62, 0},
		rBase*1.00*sx, rBase*1.00*sz, rBase*0.92*sx, rBase*0.92*sz, 16, true, true,
	)
	b.stonePrimary.addEllipticCylinder(
		mrnaVec3{0, moundH * 0.55, 0},
		mrnaVec3{0, moundH, 0},
		rBase*0.84*sx, rBase*0.84*sz, rBase*0.76*sx, rBase*0.76*sz, 14, true, true,
	)

	// Scattered weathered offering flagstones and moss cushions around the ring.
	for i := 0; i < 10; i++ {
		ang := float64(i)*2*math.Pi/10.0 + b.rng.Float64()*0.25
		rad := rBase * (0.58 + b.rng.Float64()*0.30)
		px := math.Cos(ang) * rad * sx
		pz := math.Sin(ang) * rad * sz
		sr := rBase * (0.055 + b.rng.Float64()*0.035)
		b.accentDetail.addEllipticCylinder(
			mrnaVec3{px, moundH * 0.52, pz},
			mrnaVec3{px, moundH*0.52 + h*0.025, pz},
			sr, sr*0.8, sr*0.85, sr*0.7, 7, true, true,
		)
	}

	// 2. Carved ritual table pedestal and hollow spiral basin filled with glowing emerald water.
	tablePedTop := moundH + h*0.30
	basinRimTop := tablePedTop + h*0.12
	basinR := rBase * 0.40

	// Rough-hewn monolithic pedestal.
	b.stonePrimary.addEllipticCylinder(
		mrnaVec3{0, moundH * 0.9, 0},
		mrnaVec3{0, tablePedTop, 0},
		rBase*0.26*sx, rBase*0.24*sz, rBase*0.21*sx, rBase*0.20*sz, 9, true, true,
	)
	// Basin underside bowl flare.
	b.stonePrimary.addEllipticCylinder(
		mrnaVec3{0, tablePedTop - h*0.02, 0},
		mrnaVec3{0, tablePedTop + h*0.055, 0},
		rBase*0.22*sx, rBase*0.21*sz, basinR*sx, basinR*sz, 16, true, true,
	)
	// Outer stone rim ring (torus-like carved lip forming a recessed basin).
	b.stonePrimary.addTorus(
		mrnaVec3{0, basinRimTop - h*0.035, 0},
		mrnaVec3{0, 1, 0},
		basinR*0.88, h*0.042, 24, 10,
	)
	// Moss patches hugging the basin rim.
	for i := 0; i < 6; i++ {
		ang := float64(i)*2*math.Pi/6.0 + b.rng.Float64()*0.35
		mx := math.Cos(ang) * basinR * 0.92
		mz := math.Sin(ang) * basinR * 0.92
		b.stoneSecondary.addSphere(
			mrnaVec3{mx, basinRimTop - h*0.015, mz},
			basinR*0.14, h*0.024, basinR*0.12, 6, 8,
		)
	}

	// Glowing emerald spring water surface inside the carved basin.
	waterY := basinRimTop - h*0.025
	b.accentPrimary.addCylinder(
		mrnaVec3{0, tablePedTop + h*0.04, 0},
		mrnaVec3{0, waterY, 0},
		basinR*0.78, basinR*0.78, 20, false, true,
	)

	// Carved glowing emerald spiral runes floating just above the spring water.
	spiralPts := make([]mrnaVec3, 28)
	spiralRadii := make([]float64, 28)
	for i := 0; i < len(spiralPts); i++ {
		t := float64(i) / float64(len(spiralPts)-1)
		ang := t * 3.5 * math.Pi
		rad := basinR*0.08 + t*basinR*0.58
		spiralPts[i] = mrnaVec3{math.Cos(ang) * rad, waterY + 0.008, math.Sin(ang) * rad}
		spiralRadii[i] = rBase * (0.008 + 0.006*(1-t))
	}
	b.runeGlow.addTube(spiralPts, spiralRadii, 6, true, true)

	// Hovering emerald spirit crystals above the spring basin.
	spiritCenter := mrnaVec3{0, basinRimTop + h*0.20, 0}
	b.crystalGlow.addCrystalPrism(spiritCenter, mrnaVec3{0, 1, 0}, rBase*0.065, h*0.18, 6)
	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3.0 + 0.5
		p := mrnaVec3{
			math.Cos(ang) * basinR * 0.42,
			basinRimTop + h*(0.12+float64(i)*0.04),
			math.Sin(ang) * basinR * 0.42,
		}
		b.crystalGlow.addCrystalPrism(p, mrnaVec3{0, 1, 0}, rBase*0.028, h*0.075, 5)
	}

	// 3. Ring of slanted runic standing-stone monoliths.
	monoDist := rBase * 0.80
	for i := 0; i < cfg.pillars; i++ {
		ang := float64(i)*2*math.Pi/float64(cfg.pillars) + 0.15
		radial := mrnaVec3{math.Cos(ang), 0, math.Sin(ang)}.norm()
		tang := mrnaVec3{-radial.z, 0, radial.x}.norm()

		baseX := radial.x * monoDist * sx
		baseZ := radial.z * monoDist * sz
		monoH := h * (0.68 + b.rng.Float64()*0.26)
		monoW := rBase * (0.14 + b.rng.Float64()*0.05)
		monoT := rBase * (0.085 + b.rng.Float64()*0.03)

		// Slight inward/outward lean for ancient organic silhouette.
		lean := (b.rng.Float64() - 0.35) * 0.22
		axis := mrnaVec3{radial.x * lean, 1.0, radial.z * lean}.norm()
		p0 := mrnaVec3{baseX, moundH * 0.45, baseZ}
		p1 := p0.add(axis.scale(monoH))

		// Tapered rectangular standing-stone slab built as two stacked slanted sections.
		mid := p0.add(axis.scale(monoH * 0.62))
		b.stonePrimary.addOrientedBox(
			p0.add(mid).scale(0.5), tang, axis, radial,
			mrnaVec3{monoW * 0.52, monoH * 0.32, monoT * 0.54},
		)
		b.stonePrimary.addOrientedBox(
			mid.add(p1).scale(0.5), tang, axis, radial,
			mrnaVec3{monoW * 0.38, monoH * 0.21, monoT * 0.40},
		)
		// Moss cap on top of monolith.
		b.stoneSecondary.addSphere(
			p1.sub(axis.scale(monoH*0.02)),
			monoW*0.36, monoH*0.045, monoT*0.42, 6, 8,
		)

		// Glowing emerald vertical rune glyphs on the inward-facing side of each monolith.
		inward := radial.scale(-1)
		for gIdx := 0; gIdx < 3; gIdx++ {
			frac := 0.28 + float64(gIdx)*0.19
			gCenter := p0.add(axis.scale(monoH * frac)).add(inward.scale(monoT*0.54 + 0.008))
			b.runeGlow.addOrientedBox(
				gCenter, tang, axis, inward,
				mrnaVec3{monoW * 0.18, monoH * 0.045, 0.008},
			)
			// Diagonal rune cross-stroke.
			diagDir := tang.scale(0.75).add(axis.scale(0.66)).norm()
			diagUp := inward.cross(diagDir).norm()
			b.runeGlow.addOrientedBox(
				gCenter, diagDir, diagUp, inward,
				mrnaVec3{monoW * 0.20, monoH * 0.014, 0.009},
			)
		}

		// 4. Gnarled root tendril snaking from central pedestal out to each monolith base.
		rootPts := make([]mrnaVec3, 8)
		rootRadii := make([]float64, 8)
		for k := 0; k < 8; k++ {
			t := float64(k) / 7.0
			dist := rBase*0.20 + t*(monoDist-rBase*0.18)
			wiggle := math.Sin(t*math.Pi*2.0+float64(i)) * rBase * 0.06
			pos := mrnaVec3{
				radial.x*dist*sx + tang.x*wiggle,
				moundH + math.Sin(t*math.Pi)*h*0.035 + math.Max(0, t-0.75)*h*0.18,
				radial.z*dist*sz + tang.z*wiggle,
			}
			rootPts[k] = pos
			rootRadii[k] = rBase * (0.045*(1-t) + 0.014)
		}
		b.metalOrWood.addTube(rootPts, rootRadii, 7, true, true)
	}
}

// ============================================================================
// Style 3: Dark Dungeon Sacrificial Obsidian Shrine
// ============================================================================

func (b *mrnaBuilder) buildObsidian(cfg mrnaOptions) {
	rx := cfg.width * 0.5
	rz := cfg.depth * 0.5
	rBase := math.Min(rx, rz)
	h := cfg.height
	sx := rx / rBase
	sz := rz / rBase

	// 1. Stepped octagonal dark basalt plinth.
	stepH := h * 0.055
	b.stoneSecondary.addEllipticCylinder(
		mrnaVec3{0, 0, 0},
		mrnaVec3{0, stepH, 0},
		rBase*1.00*sx, rBase*1.00*sz, rBase*0.95*sx, rBase*0.95*sz, 8, true, true,
	)
	b.stonePrimary.addEllipticCylinder(
		mrnaVec3{0, stepH, 0},
		mrnaVec3{0, stepH * 2.1, 0},
		rBase*0.84*sx, rBase*0.84*sz, rBase*0.80*sx, rBase*0.80*sz, 8, true, true,
	)
	daisTop := stepH * 2.1

	// Crimson runic summoning circle + inner star polygon on the dais floor.
	runeY := daisTop + 0.008
	b.addRuneCircle(runeY, rBase*0.72, rBase*0.67, sx, sz, 24, 8)
	// Inner 5-point summoning star lines.
	starR := rBase * 0.66
	for i := 0; i < 5; i++ {
		a0 := float64(i)*2*math.Pi/5.0 - math.Pi*0.5
		a1 := float64((i+2)%5)*2*math.Pi/5.0 - math.Pi*0.5
		p0 := mrnaVec3{math.Cos(a0) * starR * sx, runeY, math.Sin(a0) * starR * sz}
		p1 := mrnaVec3{math.Cos(a1) * starR * sx, runeY, math.Sin(a1) * starR * sz}
		seg := p1.sub(p0)
		l := seg.len()
		if l > 1e-6 {
			dir := seg.scale(1.0 / l)
			up := mrnaVec3{0, 1, 0}
			side := up.cross(dir).norm()
			b.runeGlow.addOrientedBox(p0.add(p1).scale(0.5), dir, up, side, mrnaVec3{l * 0.5, 0.005, rBase * 0.012})
		}
	}

	// 2. Jagged black obsidian sacrificial slab on twin angular buttress supports.
	slabW := cfg.width * 0.48
	slabD := cfg.depth * 0.30
	supportTop := daisTop + h*0.30
	slabThick := h * 0.085
	slabTopY := supportTop + slabThick

	for _, sxSign := range []float64{-1, 1} {
		legX := sxSign * slabW * 0.30
		b.stoneSecondary.addBox(
			mrnaVec3{legX, daisTop + h*0.04, 0},
			mrnaVec3{slabW * 0.13, h * 0.04, slabD * 0.44},
		)
		b.stonePrimary.addBox(
			mrnaVec3{legX, (daisTop + supportTop) * 0.5, 0},
			mrnaVec3{slabW * 0.09, (supportTop - daisTop) * 0.5, slabD * 0.34},
		)
		// Tarnished bronze support straps.
		b.accentPrimary.addBox(
			mrnaVec3{legX, daisTop + (supportTop-daisTop)*0.55, 0},
			mrnaVec3{slabW * 0.105, h * 0.022, slabD * 0.36},
		)
	}

	// Main black obsidian sacrificial slab with bevelled under-plate.
	b.stoneSecondary.addBox(
		mrnaVec3{0, supportTop + slabThick*0.24, 0},
		mrnaVec3{slabW * 0.46, slabThick * 0.24, slabD * 0.46},
	)
	b.stonePrimary.addBox(
		mrnaVec3{0, supportTop + slabThick*0.72, 0},
		mrnaVec3{slabW * 0.50, slabThick * 0.30, slabD * 0.50},
	)

	// Recessed glowing crimson channel across the sacrificial slab top.
	b.runeGlow.addBox(
		mrnaVec3{0, slabTopY + 0.005, 0},
		mrnaVec3{slabW * 0.36, 0.005, slabD * 0.06},
	)
	b.runeGlow.addBox(
		mrnaVec3{0, slabTopY + 0.005, 0},
		mrnaVec3{slabW * 0.06, 0.005, slabD * 0.28},
	)

	// Jagged obsidian horn-finials & bronze corner brackets at the 4 corners of the slab.
	slabCorners := make([]mrnaVec3, 0, 4)
	for _, sxSign := range []float64{-1, 1} {
		for _, szSign := range []float64{-1, 1} {
			cx := sxSign * slabW * 0.48
			cz := szSign * slabD * 0.46
			slabCorners = append(slabCorners, mrnaVec3{cx, slabTopY, cz})
			b.accentPrimary.addBox(
				mrnaVec3{cx, supportTop + slabThick*0.72, cz},
				mrnaVec3{slabW * 0.055, slabThick * 0.34, slabD * 0.08},
			)
			// Outward-tilted obsidian spike finial.
			spikeBase := mrnaVec3{cx, slabTopY, cz}
			spikeTip := mrnaVec3{cx + sxSign*slabW*0.09, slabTopY + h*0.14, cz + szSign*slabD*0.12}
			b.stonePrimary.addCylinder(spikeBase, spikeTip, rBase*0.036, 0.006, 4, true, false)
		}
	}

	// 3. Levitating crimson blood-crystal above the sacrificial slab.
	crystalCenter := mrnaVec3{0, slabTopY + h*0.30, 0}
	b.crystalGlow.addCrystalPrism(crystalCenter, mrnaVec3{0, 1, 0}, rBase*0.09, h*0.28, 6)
	// Flanking jagged obsidian containment shards angled inward around the blood-crystal.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		shBase := mrnaVec3{math.Cos(ang) * rBase * 0.20, slabTopY + h*0.10, math.Sin(ang) * rBase * 0.16}
		shDir := mrnaVec3{-math.Cos(ang) * 0.28, 1.0, -math.Sin(ang) * 0.28}.norm()
		b.stonePrimary.addCrystalPrism(shBase.add(shDir.scale(h*0.10)), shDir, rBase*0.032, h*0.18, 4)
	}

	// 4. Surrounding wrought-iron brazier bowls with embers, flames, and hanging chain links.
	brazierDist := rBase * 0.78
	brazierH := h * 0.46
	brazierTops := make([]mrnaVec3, cfg.pillars)
	for i := 0; i < cfg.pillars; i++ {
		ang := float64(i)*2*math.Pi/float64(cfg.pillars) + math.Pi/float64(cfg.pillars)
		bx := math.Cos(ang) * brazierDist * sx
		bz := math.Sin(ang) * brazierDist * sz
		baseY := daisTop

		// Iron tripod stand + central shaft.
		b.metalOrWood.addCylinder(
			mrnaVec3{bx, baseY, bz},
			mrnaVec3{bx, baseY + brazierH*0.72, bz},
			rBase*0.042, rBase*0.030, 8, true, true,
		)
		for leg := 0; leg < 3; leg++ {
			la := ang + float64(leg)*2*math.Pi/3.0
			foot := mrnaVec3{bx + math.Cos(la)*rBase*0.12, baseY, bz + math.Sin(la)*rBase*0.12}
			knee := mrnaVec3{bx + math.Cos(la)*rBase*0.04, baseY + brazierH*0.42, bz + math.Sin(la)*rBase*0.04}
			b.metalOrWood.addCylinder(foot, knee, rBase*0.018, rBase*0.016, 6, true, true)
		}

		// Flared iron brazier bowl + tarnished bronze rim.
		bowlBot := baseY + brazierH*0.66
		bowlTop := baseY + brazierH*0.92
		b.metalOrWood.addCylinder(
			mrnaVec3{bx, bowlBot, bz},
			mrnaVec3{bx, bowlTop, bz},
			rBase*0.055, rBase*0.135, 10, true, true,
		)
		b.accentPrimary.addTorus(
			mrnaVec3{bx, bowlTop, bz},
			mrnaVec3{0, 1, 0},
			rBase*0.132, rBase*0.016, 16, 8,
		)

		// Glowing ember mound + sculpted flame tongues.
		b.accentDetail.addSphere(
			mrnaVec3{bx, bowlTop - rBase*0.01, bz},
			rBase*0.105, rBase*0.045, rBase*0.105, 6, 10,
		)
		for f := 0; f < 3; f++ {
			fa := float64(f)*2*math.Pi/3.0 + b.rng.Float64()*0.5
			fr := rBase * 0.035
			fh := h * (0.09 + b.rng.Float64()*0.05)
			fBase := mrnaVec3{bx + math.Cos(fa)*fr, bowlTop + rBase*0.01, bz + math.Sin(fa)*fr}
			fTip := mrnaVec3{bx + math.Cos(fa)*fr*0.3, bowlTop + fh, bz + math.Sin(fa)*fr*0.3}
			b.crystalGlow.addCylinder(fBase, fTip, rBase*0.026, 0.004, 6, true, false)
		}

		brazierTops[i] = mrnaVec3{bx, bowlTop - rBase*0.04, bz}
	}

	// Hanging iron chain links draping between adjacent braziers.
	for i := 0; i < cfg.pillars; i++ {
		p0 := brazierTops[i]
		p1 := brazierTops[(i+1)%cfg.pillars]
		b.addHangingChain(p0, p1, h*0.12, rBase*0.024)
	}
}

func (b *mrnaBuilder) addHangingChain(p0, p1 mrnaVec3, sag, linkR float64) {
	span := p1.sub(p0).len()
	if span < 1e-4 {
		return
	}
	count := int(math.Round(span / (linkR * 2.4)))
	if count < 4 {
		count = 4
	}
	if count > 24 {
		count = 24
	}
	for i := 0; i < count; i++ {
		t := (float64(i) + 0.5) / float64(count)
		tPrev := math.Max(0, t-0.05)
		tNext := math.Min(1, t+0.05)
		pos := mrnaChainPoint(p0, p1, sag, t)
		dir := mrnaChainPoint(p0, p1, sag, tNext).sub(mrnaChainPoint(p0, p1, sag, tPrev)).norm()
		u, v := mrnaOrthoBasis(dir)
		axis := u
		if i%2 == 1 {
			axis = v
		}
		b.metalOrWood.addTorus(pos, axis, linkR, linkR*0.28, 10, 6)
	}
}

func mrnaChainPoint(p0, p1 mrnaVec3, sag, t float64) mrnaVec3 {
	p := p0.scale(1 - t).add(p1.scale(t))
	p.y -= 4.0 * sag * t * (1.0 - t)
	return p
}

// ============================================================================
// Geometry Primitives & Math Helpers
// ============================================================================

type mrnaVec3 struct {
	x, y, z float64
}

func (v mrnaVec3) add(o mrnaVec3) mrnaVec3  { return mrnaVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mrnaVec3) sub(o mrnaVec3) mrnaVec3  { return mrnaVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mrnaVec3) scale(s float64) mrnaVec3 { return mrnaVec3{v.x * s, v.y * s, v.z * s} }
func (v mrnaVec3) dot(o mrnaVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mrnaVec3) len() float64             { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }
func (v mrnaVec3) cross(o mrnaVec3) mrnaVec3 {
	return mrnaVec3{v.y*o.z - v.z*o.y, v.z*o.x - v.x*o.z, v.x*o.y - v.y*o.x}
}

func (v mrnaVec3) norm() mrnaVec3 {
	l := v.len()
	if l < 1e-12 {
		return mrnaVec3{0, 1, 0}
	}
	return mrnaVec3{v.x / l, v.y / l, v.z / l}
}

func mrnaOrthoBasis(axis mrnaVec3) (mrnaVec3, mrnaVec3) {
	a := axis.norm()
	ref := mrnaVec3{0, 1, 0}
	if math.Abs(a.dot(ref)) > 0.92 {
		ref = mrnaVec3{1, 0, 0}
	}
	u := ref.cross(a).norm()
	v := a.cross(u).norm()
	return u, v
}

type mrnaSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mrnaSubmesh) addVertex(p, n mrnaVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mrnaSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mrnaSubmesh) addBox(center, half mrnaVec3) {
	m.addOrientedBox(center, mrnaVec3{1, 0, 0}, mrnaVec3{0, 1, 0}, mrnaVec3{0, 0, 1}, half)
}

func (m *mrnaSubmesh) addOrientedBox(center, ax, ay, az, half mrnaVec3) {
	ux := ax.norm()
	uy := ay.norm()
	uz := az.norm()
	if ux.cross(uy).dot(uz) < 0 {
		uz = uz.scale(-1)
	}
	hx, hy, hz := half.x, half.y, half.z
	if hx <= 1e-7 || hy <= 1e-7 || hz <= 1e-7 {
		return
	}

	faces := []struct {
		n    mrnaVec3
		uDir mrnaVec3
		vDir mrnaVec3
		du   float64
		dv   float64
		dn   float64
	}{
		{ux, uz.scale(-1), uy, hz, hy, hx},
		{ux.scale(-1), uz, uy, hz, hy, hx},
		{uy, ux, uz.scale(-1), hx, hz, hy},
		{uy.scale(-1), ux, uz, hx, hz, hy},
		{uz, ux, uy, hx, hy, hz},
		{uz.scale(-1), ux.scale(-1), uy, hx, hy, hz},
	}

	for _, f := range faces {
		fc := center.add(f.n.scale(f.dn))
		p0 := fc.sub(f.uDir.scale(f.du)).sub(f.vDir.scale(f.dv))
		p1 := fc.add(f.uDir.scale(f.du)).sub(f.vDir.scale(f.dv))
		p2 := fc.add(f.uDir.scale(f.du)).add(f.vDir.scale(f.dv))
		p3 := fc.sub(f.uDir.scale(f.du)).add(f.vDir.scale(f.dv))
		i0 := m.addVertex(p0, f.n, 0, 0)
		i1 := m.addVertex(p1, f.n, 1, 0)
		i2 := m.addVertex(p2, f.n, 1, 1)
		i3 := m.addVertex(p3, f.n, 0, 1)
		m.addTri(i0, i1, i2)
		m.addTri(i0, i2, i3)
	}
}

func (m *mrnaSubmesh) addCylinder(p0, p1 mrnaVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	axisVec := p1.sub(p0)
	h := axisVec.len()
	if h < 1e-7 {
		return
	}
	if segs < 3 {
		segs = 3
	}
	a := axisVec.scale(1.0 / h)
	u, v := mrnaOrthoBasis(a)
	slope := (r0 - r1) / h

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		uf := float64(i) / float64(segs)
		ang := 2 * math.Pi * uf
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.scale(ca).add(v.scale(sa))
		n := radial.add(a.scale(slope)).norm()
		ring0[i] = m.addVertex(p0.add(radial.scale(r0)), n, uf, 0)
		ring1[i] = m.addVertex(p1.add(radial.scale(r1)), n, uf, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		n0 := a.scale(-1)
		c0 := m.addVertex(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			capRing[i] = m.addVertex(p0.add(radial.scale(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c0, capRing[(i+1)%segs], capRing[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		n1 := a
		c1 := m.addVertex(p1, n1, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			capRing[i] = m.addVertex(p1.add(radial.scale(r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c1, capRing[i], capRing[(i+1)%segs])
		}
	}
}

func (m *mrnaSubmesh) addEllipticCylinder(p0, p1 mrnaVec3, rx0, rz0, rx1, rz1 float64, segs int, cap0, cap1 bool) {
	h := p1.y - p0.y
	if math.Abs(h) < 1e-7 {
		return
	}
	if segs < 4 {
		segs = 4
	}
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		uf := float64(i) / float64(segs)
		ang := 2 * math.Pi * uf
		ca, sa := math.Cos(ang), math.Sin(ang)
		v0 := mrnaVec3{p0.x + rx0*ca, p0.y, p0.z + rz0*sa}
		v1 := mrnaVec3{p1.x + rx1*ca, p1.y, p1.z + rz1*sa}
		avgRx := (rx0 + rx1) * 0.5
		avgRz := (rz0 + rz1) * 0.5
		if avgRx < 1e-6 {
			avgRx = 1e-6
		}
		if avgRz < 1e-6 {
			avgRz = 1e-6
		}
		slope := ((rx0 - rx1) + (rz0 - rz1)) * 0.5 / h
		n := mrnaVec3{ca / avgRx, slope / ((avgRx + avgRz) * 0.5), sa / avgRz}.norm()
		ring0[i] = m.addVertex(v0, n, uf, 0)
		ring1[i] = m.addVertex(v1, n, uf, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring1[i+1], ring0[i+1])
		m.addTri(ring0[i], ring1[i], ring1[i+1])
	}

	if cap0 && rx0 > 1e-7 && rz0 > 1e-7 {
		n0 := mrnaVec3{0, -1, 0}
		c0 := m.addVertex(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[i] = m.addVertex(mrnaVec3{p0.x + rx0*ca, p0.y, p0.z + rz0*sa}, n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c0, capRing[i], capRing[(i+1)%segs])
		}
	}
	if cap1 && rx1 > 1e-7 && rz1 > 1e-7 {
		n1 := mrnaVec3{0, 1, 0}
		c1 := m.addVertex(p1, n1, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[i] = m.addVertex(mrnaVec3{p1.x + rx1*ca, p1.y, p1.z + rz1*sa}, n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c1, capRing[(i+1)%segs], capRing[i])
		}
	}
}

func (m *mrnaSubmesh) addCrystalPrism(center, axis mrnaVec3, radius, height float64, sides int) {
	if sides < 4 {
		sides = 4
	}
	a := axis.norm()
	u, v := mrnaOrthoBasis(a)
	bodyHalf := height * 0.22
	tipHalf := height * 0.50

	tipTop := center.add(a.scale(tipHalf))
	tipBot := center.sub(a.scale(tipHalf))
	topRing := make([]mrnaVec3, sides)
	botRing := make([]mrnaVec3, sides)
	for i := 0; i < sides; i++ {
		ang := 2 * math.Pi * float64(i) / float64(sides)
		radial := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang)))
		topRing[i] = center.add(a.scale(bodyHalf)).add(radial.scale(radius))
		botRing[i] = center.sub(a.scale(bodyHalf)).add(radial.scale(radius))
	}

	// Flat-shaded faceted crystal faces for crisp gem specular highlights.
	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)

		// Middle rectangular facet.
		nMid := botRing[next].sub(botRing[i]).cross(topRing[i].sub(botRing[i])).norm()
		b0 := m.addVertex(botRing[i], nMid, u0, 0.28)
		b1 := m.addVertex(botRing[next], nMid, u1, 0.28)
		t1 := m.addVertex(topRing[next], nMid, u1, 0.72)
		t0 := m.addVertex(topRing[i], nMid, u0, 0.72)
		m.addTri(b0, b1, t1)
		m.addTri(b0, t1, t0)

		// Top pyramid facet.
		nTop := topRing[next].sub(topRing[i]).cross(tipTop.sub(topRing[i])).norm()
		pt0 := m.addVertex(topRing[i], nTop, u0, 0.72)
		pt1 := m.addVertex(topRing[next], nTop, u1, 0.72)
		ptTip := m.addVertex(tipTop, nTop, (u0+u1)*0.5, 1.0)
		m.addTri(pt0, pt1, ptTip)

		// Bottom pyramid facet.
		nBot := tipBot.sub(botRing[i]).cross(botRing[next].sub(botRing[i])).norm()
		pb0 := m.addVertex(botRing[i], nBot, u0, 0.28)
		pbTip := m.addVertex(tipBot, nBot, (u0+u1)*0.5, 0.0)
		pb1 := m.addVertex(botRing[next], nBot, u1, 0.28)
		m.addTri(pb0, pbTip, pb1)
	}
}

func (m *mrnaSubmesh) addTorus(center, axis mrnaVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	a := axis.norm()
	u, v := mrnaOrthoBasis(a)

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		uFrac := float64(i) / float64(majorSegs)
		theta := 2 * math.Pi * uFrac
		ct, st := math.Cos(theta), math.Sin(theta)
		radial := u.scale(ct).add(v.scale(st))
		ringCenter := center.add(radial.scale(majorR))

		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			vFrac := float64(j) / float64(minorSegs)
			phi := 2 * math.Pi * vFrac
			cp, sp := math.Cos(phi), math.Sin(phi)
			n := radial.scale(cp).add(a.scale(sp)).norm()
			p := ringCenter.add(n.scale(minorR))
			grid[i][j] = m.addVertex(p, n, uFrac*4.0, vFrac)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			aIdx := grid[i][j]
			bIdx := grid[i+1][j]
			cIdx := grid[i+1][j+1]
			dIdx := grid[i][j+1]
			m.addTri(aIdx, bIdx, cIdx)
			m.addTri(aIdx, cIdx, dIdx)
		}
	}
}

func (m *mrnaSubmesh) addTube(pts []mrnaVec3, radii []float64, segs int, capStart, capEnd bool) {
	nPts := len(pts)
	if nPts < 2 || len(radii) != nPts {
		return
	}
	if segs < 4 {
		segs = 4
	}

	tangents := make([]mrnaVec3, nPts)
	for i := 0; i < nPts; i++ {
		var t mrnaVec3
		switch {
		case i == 0:
			t = pts[1].sub(pts[0])
		case i == nPts-1:
			t = pts[nPts-1].sub(pts[nPts-2])
		default:
			t = pts[i+1].sub(pts[i-1])
		}
		tangents[i] = t.norm()
	}

	normals := make([]mrnaVec3, nPts)
	binormals := make([]mrnaVec3, nPts)
	normals[0], binormals[0] = mrnaOrthoBasis(tangents[0])

	for i := 1; i < nPts; i++ {
		prevT := tangents[i-1]
		currT := tangents[i]
		rotAxis := prevT.cross(currT)
		sinA := rotAxis.len()
		if sinA < 1e-7 {
			normals[i] = normals[i-1]
		} else {
			axis := rotAxis.scale(1.0 / sinA)
			cosA := prevT.dot(currT)
			if cosA > 1 {
				cosA = 1
			} else if cosA < -1 {
				cosA = -1
			}
			angle := math.Acos(cosA)
			v0 := normals[i-1]
			normals[i] = v0.scale(math.Cos(angle)).
				add(axis.cross(v0).scale(math.Sin(angle))).
				add(axis.scale(axis.dot(v0) * (1 - math.Cos(angle)))).norm()
		}
		normals[i] = normals[i].sub(currT.scale(normals[i].dot(currT))).norm()
		binormals[i] = currT.cross(normals[i]).norm()
	}

	rings := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		vCoord := float64(i) / float64(nPts-1)
		rings[i] = make([]uint32, segs+1)
		for j := 0; j <= segs; j++ {
			uCoord := float64(j) / float64(segs)
			ang := 2 * math.Pi * uCoord
			ca, sa := math.Cos(ang), math.Sin(ang)
			n := normals[i].scale(ca).add(binormals[i].scale(sa)).norm()
			p := pts[i].add(n.scale(radii[i]))
			rings[i][j] = m.addVertex(p, n, uCoord, vCoord)
		}
	}
	for i := 0; i < nPts-1; i++ {
		for j := 0; j < segs; j++ {
			m.addTri(rings[i][j], rings[i][j+1], rings[i+1][j+1])
			m.addTri(rings[i][j], rings[i+1][j+1], rings[i+1][j])
		}
	}

	if capStart && radii[0] > 1e-7 {
		n0 := tangents[0].scale(-1)
		c0 := m.addVertex(pts[0], n0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := normals[0].scale(ca).add(binormals[0].scale(sa))
			capRing[j] = m.addVertex(pts[0].add(radial.scale(radii[0])), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			m.addTri(c0, capRing[(j+1)%segs], capRing[j])
		}
	}
	if capEnd && radii[nPts-1] > 1e-7 {
		last := nPts - 1
		n1 := tangents[last]
		c1 := m.addVertex(pts[last], n1, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := normals[last].scale(ca).add(binormals[last].scale(sa))
			capRing[j] = m.addVertex(pts[last].add(radial.scale(radii[last])), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			m.addTri(c1, capRing[j], capRing[(j+1)%segs])
		}
	}
}

func (m *mrnaSubmesh) addSphere(center mrnaVec3, rx, ry, rz float64, stacks, slices int) {
	if stacks < 4 {
		stacks = 4
	}
	if slices < 6 {
		slices = 6
	}
	if rx <= 1e-7 || ry <= 1e-7 || rz <= 1e-7 {
		return
	}
	grid := make([][]uint32, stacks+1)
	for i := 0; i <= stacks; i++ {
		vFrac := float64(i) / float64(stacks)
		phi := vFrac * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		grid[i] = make([]uint32, slices+1)
		for j := 0; j <= slices; j++ {
			uFrac := float64(j) / float64(slices)
			theta := 2 * math.Pi * uFrac
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := mrnaVec3{
				x: center.x + rx*nx,
				y: center.y + ry*ny,
				z: center.z + rz*nz,
			}
			n := mrnaVec3{nx / rx, ny / ry, nz / rz}.norm()
			grid[i][j] = m.addVertex(p, n, uFrac, vFrac)
		}
	}
	for i := 0; i < stacks; i++ {
		for j := 0; j < slices; j++ {
			a := grid[i][j]
			b := grid[i+1][j]
			c := grid[i+1][j+1]
			d := grid[i][j+1]
			if i > 0 {
				m.addTri(a, b, c)
			}
			if i < stacks-1 {
				m.addTri(a, c, d)
			}
		}
	}
}
