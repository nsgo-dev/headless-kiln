package meshgo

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mgpdDefaultStyle    = "stone"
	mgpdDefaultWidth    = 3.2
	mgpdDefaultDepth    = 3.2
	mgpdDefaultHeight   = 3.8
	mgpdDefaultTiers    = 3
	mgpdDefaultPillars  = 4
	mgpdDefaultAwakened = true
	mgpdDefaultSeed     = int64(1)

	mgpdMinTiers   = 1
	mgpdMaxTiers   = 6
	mgpdMinPillars = 0
	mgpdMaxPillars = 8
)

var MeshgolempedestalCommand = &clikit.Command{
	Name:    "meshgolempedestal",
	Summary: "Generate procedural fantasy golem pedestal, clockwork automaton cradle, and arcane construct dais GLBs (stone, clockwork, arcane)",
	Define:  mgpdDefine,
}

type mgpdOptions struct {
	style    string
	width    float64
	depth    float64
	height   float64
	tiers    int
	pillars  int
	awakened bool
	seed     int64
}

type mgpdReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Tiers     int        `json:"tiers"`
	Pillars   int        `json:"pillars"`
	Awakened  bool       `json:"awakened"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mgpdResult struct {
	clikit.Result
	mgpdReport
}

func mgpdDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		style    string
		width    float64
		depth    float64
		height   float64
		tiers    int
		pillars  int
		awakened bool
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mgpdDefaultStyle, "pedestal `style`: stone, clockwork, or arcane")
	fs.Float64Var(&width, "width", mgpdDefaultWidth, "overall pedestal `width` in meters (> 0)")
	fs.Float64Var(&depth, "depth", mgpdDefaultDepth, "overall pedestal `depth` in meters (> 0)")
	fs.Float64Var(&height, "height", mgpdDefaultHeight, "overall construct and pedestal `height` in meters (> 0)")
	fs.IntVar(&tiers, "tiers", mgpdDefaultTiers, "stepped plinth or concentric ring `tiers` count (1..6)")
	fs.IntVar(&pillars, "pillars", mgpdDefaultPillars, "flanking ward-stone pillars, restraint arms, or obelisk anchor `pillars` (0..8)")
	fs.BoolVar(&awakened, "awakened", mgpdDefaultAwakened, "enable glowing rune/power core emission and active construct posture")
	fs.Int64Var(&seed, "seed", mgpdDefaultSeed, "deterministic PRNG `seed` for subtle weathered stone, gear, and rune variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh golempedestal takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh golempedestal needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mgpdValidStyle(styleNorm) {
			return clikit.Usagef("-style must be stone, clockwork, or arcane, got %q", style)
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
		if tiers < mgpdMinTiers || tiers > mgpdMaxTiers {
			return clikit.Usagef("-tiers must be in [%d, %d], got %d", mgpdMinTiers, mgpdMaxTiers, tiers)
		}
		if pillars < mgpdMinPillars || pillars > mgpdMaxPillars {
			return clikit.Usagef("-pillars must be in [%d, %d], got %d", mgpdMinPillars, mgpdMaxPillars, pillars)
		}

		opts := mgpdOptions{
			style:    styleNorm,
			width:    width,
			depth:    depth,
			height:   height,
			tiers:    tiers,
			pillars:  pillars,
			awakened: awakened,
			seed:     seed,
		}

		rep, err := mgpdWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mgpdResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshgolempedestal"},
			mgpdReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, tiers=%d, pillars=%d, awakened=%t, size=%.2fx%.2fx%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Tiers, rep.Pillars, rep.Awakened, rep.Width, rep.Depth, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mgpdValidStyle(s string) bool {
	switch s {
	case "stone", "clockwork", "arcane":
		return true
	default:
		return false
	}
}

func mgpdResolveOptions(opts mgpdOptions) mgpdOptions {
	if opts.style == "" {
		opts.style = mgpdDefaultStyle
	}
	if opts.width <= 0 {
		opts.width = mgpdDefaultWidth
	}
	if opts.depth <= 0 {
		opts.depth = mgpdDefaultDepth
	}
	if opts.height <= 0 {
		opts.height = mgpdDefaultHeight
	}
	if opts.tiers < mgpdMinTiers {
		opts.tiers = mgpdDefaultTiers
	} else if opts.tiers > mgpdMaxTiers {
		opts.tiers = mgpdMaxTiers
	}
	if opts.pillars < mgpdMinPillars {
		opts.pillars = mgpdMinPillars
	} else if opts.pillars > mgpdMaxPillars {
		opts.pillars = mgpdMaxPillars
	}
	return opts
}

type mgpdPalette struct {
	granite scenemodel.Material
	basalt  scenemodel.Material
	metal   scenemodel.Material
	iron    scenemodel.Material
	core    scenemodel.Material
}

func mgpdMaterialsForStyle(style string, awakened bool) mgpdPalette {
	var pal mgpdPalette

	switch style {
	case "clockwork":
		pal.granite = scenemodel.Material{
			Name:      "golem_slate_base",
			BaseColor: math3d.Vec4{X: 0.29, Y: 0.30, Z: 0.32, W: 1.0},
			Roughness: 0.80,
			Metallic:  0.06,
		}
		pal.basalt = scenemodel.Material{
			Name:      "golem_cast_iron",
			BaseColor: math3d.Vec4{X: 0.16, Y: 0.16, Z: 0.18, W: 1.0},
			Roughness: 0.54,
			Metallic:  0.74,
		}
		pal.metal = scenemodel.Material{
			Name:      "golem_burnished_brass",
			BaseColor: math3d.Vec4{X: 0.76, Y: 0.56, Z: 0.24, W: 1.0},
			Roughness: 0.28,
			Metallic:  0.90,
		}
		pal.iron = scenemodel.Material{
			Name:      "golem_forged_gears",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.35, Z: 0.38, W: 1.0},
			Roughness: 0.38,
			Metallic:  0.88,
		}
		emissive := math3d.Vec3{X: 0.14, Y: 0.07, Z: 0.02}
		if awakened {
			emissive = math3d.Vec3{X: 2.35, Y: 1.25, Z: 0.18}
		}
		pal.core = scenemodel.Material{
			Name:      "golem_amber_core",
			BaseColor: math3d.Vec4{X: 0.98, Y: 0.64, Z: 0.16, W: 1.0},
			Roughness: 0.16,
			Metallic:  0.10,
			Emissive:  emissive,
		}

	case "arcane":
		pal.granite = scenemodel.Material{
			Name:      "golem_moonstone",
			BaseColor: math3d.Vec4{X: 0.55, Y: 0.54, Z: 0.60, W: 1.0},
			Roughness: 0.72,
			Metallic:  0.06,
		}
		pal.basalt = scenemodel.Material{
			Name:      "golem_dark_basalt",
			BaseColor: math3d.Vec4{X: 0.12, Y: 0.11, Z: 0.16, W: 1.0},
			Roughness: 0.60,
			Metallic:  0.14,
		}
		pal.metal = scenemodel.Material{
			Name:      "golem_arcane_bronze",
			BaseColor: math3d.Vec4{X: 0.72, Y: 0.60, Z: 0.34, W: 1.0},
			Roughness: 0.26,
			Metallic:  0.88,
		}
		pal.iron = scenemodel.Material{
			Name:      "golem_ward_iron",
			BaseColor: math3d.Vec4{X: 0.20, Y: 0.19, Z: 0.26, W: 1.0},
			Roughness: 0.42,
			Metallic:  0.82,
		}
		emissive := math3d.Vec3{X: 0.10, Y: 0.04, Z: 0.16}
		if awakened {
			emissive = math3d.Vec3{X: 1.65, Y: 0.42, Z: 2.55}
		}
		pal.core = scenemodel.Material{
			Name:      "golem_violet_crystal",
			BaseColor: math3d.Vec4{X: 0.70, Y: 0.30, Z: 0.98, W: 1.0},
			Roughness: 0.14,
			Metallic:  0.15,
			Emissive:  emissive,
		}

	default: // stone
		pal.granite = scenemodel.Material{
			Name:      "golem_weathered_granite",
			BaseColor: math3d.Vec4{X: 0.43, Y: 0.42, Z: 0.40, W: 1.0},
			Roughness: 0.84,
			Metallic:  0.04,
		}
		pal.basalt = scenemodel.Material{
			Name:      "golem_carved_basalt",
			BaseColor: math3d.Vec4{X: 0.18, Y: 0.19, Z: 0.21, W: 1.0},
			Roughness: 0.78,
			Metallic:  0.08,
		}
		pal.metal = scenemodel.Material{
			Name:      "golem_aged_bronze",
			BaseColor: math3d.Vec4{X: 0.54, Y: 0.42, Z: 0.24, W: 1.0},
			Roughness: 0.44,
			Metallic:  0.78,
		}
		pal.iron = scenemodel.Material{
			Name:      "golem_forged_iron",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.23, Z: 0.25, W: 1.0},
			Roughness: 0.50,
			Metallic:  0.84,
		}
		emissive := math3d.Vec3{X: 0.03, Y: 0.10, Z: 0.14}
		if awakened {
			emissive = math3d.Vec3{X: 0.35, Y: 1.85, Z: 2.25}
		}
		pal.core = scenemodel.Material{
			Name:      "golem_cyan_rune",
			BaseColor: math3d.Vec4{X: 0.22, Y: 0.86, Z: 0.96, W: 1.0},
			Roughness: 0.18,
			Metallic:  0.12,
			Emissive:  emissive,
		}
	}

	return pal
}

type mgpdBuilder struct {
	rng     *rand.Rand
	granite *mgpdSubmesh
	basalt  *mgpdSubmesh
	metal   *mgpdSubmesh
	iron    *mgpdSubmesh
	core    *mgpdSubmesh
}

func mgpdNewBuilder(seed int64) *mgpdBuilder {
	return &mgpdBuilder{
		rng:     rand.New(rand.NewSource(seed)),
		granite: &mgpdSubmesh{},
		basalt:  &mgpdSubmesh{},
		metal:   &mgpdSubmesh{},
		iron:    &mgpdSubmesh{},
		core:    &mgpdSubmesh{},
	}
}

func (b *mgpdBuilder) jitter(amp float64) float64 {
	return (b.rng.Float64()*2 - 1) * amp
}

func mgpdBuildScene(opts mgpdOptions) (*scenemodel.Built, mgpdReport, error) {
	cfg := mgpdResolveOptions(opts)
	b := mgpdNewBuilder(cfg.seed)

	switch cfg.style {
	case "stone":
		b.buildStoneGolemPedestal(cfg)
	case "clockwork":
		b.buildClockworkCradle(cfg)
	case "arcane":
		b.buildArcaneDais(cfg)
	default:
		return nil, mgpdReport{}, fmt.Errorf("gen mesh golempedestal: unsupported style %q", cfg.style)
	}

	pal := mgpdMaterialsForStyle(cfg.style, cfg.awakened)
	type mgpdGroup struct {
		mesh *mgpdSubmesh
		mat  scenemodel.Material
	}
	groups := []mgpdGroup{
		{b.granite, pal.granite},
		{b.basalt, pal.basalt},
		{b.metal, pal.metal},
		{b.iron, pal.iron},
		{b.core, pal.core},
	}

	// Scale canonical geometry to requested width, height, and depth while preserving unit normals.
	sx := cfg.width / mgpdDefaultWidth
	sy := cfg.height / mgpdDefaultHeight
	sz := cfg.depth / mgpdDefaultDepth
	invSX, invSY, invSZ := 1.0/sx, 1.0/sy, 1.0/sz

	minY := math.Inf(1)
	for _, g := range groups {
		for i := range g.mesh.positions {
			g.mesh.positions[i].X = float32(float64(g.mesh.positions[i].X) * sx)
			g.mesh.positions[i].Y = float32(float64(g.mesh.positions[i].Y) * sy)
			g.mesh.positions[i].Z = float32(float64(g.mesh.positions[i].Z) * sz)
			if y := float64(g.mesh.positions[i].Y); y < minY {
				minY = y
			}
			n := g.mesh.normals[i]
			nx := float64(n.X) * invSX
			ny := float64(n.Y) * invSY
			nz := float64(n.Z) * invSZ
			nLen := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if nLen > 1e-12 {
				g.mesh.normals[i] = math3d.Vec3{
					X: float32(nx / nLen),
					Y: float32(ny / nLen),
					Z: float32(nz / nLen),
				}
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
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: g.mesh.positions,
				Normals:   g.mesh.normals,
				UVs:       g.mesh.uvs,
				Indices:   authorwinding.FaceOutward(g.mesh.positions, g.mesh.normals, g.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
		matNames = append(matNames, g.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("golem_pedestal")
	if err := root.AddChild(node); err != nil {
		return nil, mgpdReport{}, fmt.Errorf("gen mesh golempedestal: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"golem_pedestal": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "golem_pedestal",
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

	rep := mgpdReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Tiers:     cfg.tiers,
		Pillars:   cfg.pillars,
		Awakened:  cfg.awakened,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mgpdCleanVec3(bMin),
		BoundsMax: mgpdCleanVec3(bMax),
	}
	return built, rep, nil
}

func mgpdWriteGLB(outPath string, opts mgpdOptions) (mgpdReport, error) {
	built, rep, err := mgpdBuildScene(opts)
	if err != nil {
		return mgpdReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mgpdReport{}, fmt.Errorf("gen mesh golempedestal: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mgpdReport{}, fmt.Errorf("gen mesh golempedestal: mkdir: %w", err)
	}
	if err := mgpdWriteFileAtomic(outPath, glbBytes); err != nil {
		return mgpdReport{}, fmt.Errorf("gen mesh golempedestal: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mgpdWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshgolempedestal-*.tmp")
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

func mgpdCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

// ============================================================================
// Style 1: Stone — Ancient Dungeon Guardian Stone Golem Pedestal
// ============================================================================

func (b *mgpdBuilder) buildStoneGolemPedestal(cfg mgpdOptions) {
	// 1. Stepped octagonal runic plinth.
	plinthTotalH := 0.88
	tierH := plinthTotalH / float64(cfg.tiers)
	baseR := 1.48
	topR := 0.96

	curY := 0.0
	for t := 0; t < cfg.tiers; t++ {
		frac := 0.0
		if cfg.tiers > 1 {
			frac = float64(t) / float64(cfg.tiers-1)
		}
		r := baseR + (topR-baseR)*frac
		// Dark basalt tier body.
		b.basalt.addCylinder(
			mgpdVec3{0, curY, 0},
			mgpdVec3{0, curY + tierH*0.78, 0},
			r, r*0.97, 8, true, true,
		)
		// Weathered granite overhanging cap ledge.
		b.granite.addCylinder(
			mgpdVec3{0, curY + tierH*0.78, 0},
			mgpdVec3{0, curY + tierH, 0},
			r*0.99, r*0.96, 8, true, true,
		)
		// Glowing cyan rune channel recessed around each step riser.
		b.core.addRing(
			mgpdVec3{0, curY + tierH*0.42, 0},
			mgpdVec3{0, 1, 0},
			r*0.94, r*0.995, tierH*0.12, 8,
		)
		// Forged iron corner tie-brackets at the four diagonal corners.
		for c := 0; c < 4; c++ {
			ang := math.Pi*0.25 + float64(c)*math.Pi*0.5
			ca, sa := math.Cos(ang), math.Sin(ang)
			dir := mgpdVec3{ca, 0, sa}
			tang := mgpdVec3{-sa, 0, ca}
			pos := mgpdVec3{ca * r * 0.96, curY + tierH*0.55, sa * r * 0.96}
			b.iron.addOrientedBox(pos, dir, mgpdVec3{0, 1, 0}, tang, mgpdVec3{0.05, tierH * 0.36, 0.07})
		}
		curY += tierH
	}

	// Front approach steps & inscribed threshold rune slab (+Z face).
	for s := 0; s < 3; s++ {
		stepY := float64(s) * (plinthTotalH * 0.28)
		stepZ := baseR*0.88 + float64(2-s)*0.22
		b.granite.addBox(mgpdVec3{0, stepY + 0.11, stepZ}, mgpdVec3{0.46 - float64(s)*0.03, 0.11, 0.14})
		b.metal.addBox(mgpdVec3{0, stepY + 0.225, stepZ + 0.12}, mgpdVec3{0.42 - float64(s)*0.03, 0.015, 0.02})
	}
	// Recessed bronze medallion on the top dais floor.
	b.metal.addRing(mgpdVec3{0, plinthTotalH + 0.015, 0}, mgpdVec3{0, 1, 0}, 0.62, 0.78, 0.03, 16)
	b.core.addRing(mgpdVec3{0, plinthTotalH + 0.02, 0}, mgpdVec3{0, 1, 0}, 0.54, 0.60, 0.02, 16)

	// 2. Massive Stone Golem Figure standing atop the stepped plinth.
	baseY := plinthTotalH
	postureLift := 0.0
	if cfg.awakened {
		postureLift = 0.06
	}

	// Broad pillar-like carved granite legs and boulder feet.
	for _, side := range []float64{-1, 1} {
		legX := side * 0.36
		// Heavy stone foot block.
		b.granite.addTaperedBox(mgpdVec3{legX, baseY, 0.06}, 0.21, 0.29, 0.17, 0.22, 0.22, side*0.08)
		// Basalt ankle core.
		b.basalt.addCylinder(mgpdVec3{legX, baseY + 0.20, 0.02}, mgpdVec3{legX, baseY + 0.34, 0.02}, 0.14, 0.15, 8, true, true)
		// Massive carved shin monolith.
		b.granite.addTaperedBox(mgpdVec3{legX, baseY + 0.30, 0.02}, 0.18, 0.20, 0.22, 0.23, 0.56, side*0.04)
		// Bronze shin reinforcement band & knee guard.
		b.metal.addBox(mgpdVec3{legX, baseY + 0.58, 0.03}, mgpdVec3{0.21, 0.045, 0.22})
		b.basalt.addBox(mgpdVec3{legX, baseY + 0.88, 0.14}, mgpdVec3{0.15, 0.12, 0.12})
		// Upper thigh block.
		b.granite.addTaperedBox(mgpdVec3{legX * 0.94, baseY + 0.86, 0.0}, 0.20, 0.21, 0.22, 0.23, 0.36, 0)
	}

	// Pelvis & carved waist core.
	waistY := baseY + 1.18
	b.basalt.addTaperedBox(mgpdVec3{0, waistY, 0}, 0.42, 0.28, 0.36, 0.25, 0.28, 0)
	b.granite.addBox(mgpdVec3{0, waistY + 0.10, 0}, mgpdVec3{0.48, 0.12, 0.31})
	// Bronze girdle & central rune buckle.
	b.metal.addBox(mgpdVec3{0, waistY + 0.14, 0.29}, mgpdVec3{0.16, 0.10, 0.04})
	b.core.addBox(mgpdVec3{0, waistY + 0.14, 0.32}, mgpdVec3{0.07, 0.05, 0.02})

	// Massive blocky carved granite torso.
	torsoY := waistY + 0.26 + postureLift*0.35
	b.granite.addTaperedBox(mgpdVec3{0, torsoY, 0}, 0.44, 0.30, 0.72, 0.42, 0.96, 0)
	// Layered granite pectoral slabs.
	for _, side := range []float64{-1, 1} {
		b.granite.addOrientedBox(
			mgpdVec3{side * 0.34, torsoY + 0.58, 0.31},
			mgpdVec3{1, side * 0.06, -side * 0.14}.norm(),
			mgpdVec3{0, 1, 0},
			mgpdVec3{side * 0.14, 0, 1}.norm(),
			mgpdVec3{0.24, 0.24, 0.10},
		)
	}
	// Carved dorsal spine ridge blocks on the back.
	for k := 0; k < 4; k++ {
		ky := torsoY + 0.18 + float64(k)*0.22
		b.basalt.addBox(mgpdVec3{0, ky, -0.38 - float64(k)*0.02}, mgpdVec3{0.14, 0.08, 0.09})
	}

	// Glowing carved chest rune core & bronze bezel.
	coreCenter := mgpdVec3{0, torsoY + 0.56, 0.39}
	b.basalt.addCylinder(mgpdVec3{0, coreCenter.y, 0.32}, mgpdVec3{0, coreCenter.y, 0.41}, 0.24, 0.22, 6, true, true)
	b.metal.addRing(mgpdVec3{0, coreCenter.y, 0.40}, mgpdVec3{0, 0, 1}, 0.16, 0.24, 0.05, 6)
	b.core.addCylinder(mgpdVec3{0, coreCenter.y, 0.38}, mgpdVec3{0, coreCenter.y, 0.44}, 0.15, 0.12, 6, true, true)
	// Four diagonal carved chest rune channels radiating from the core.
	for r := 0; r < 4; r++ {
		ang := math.Pi*0.25 + float64(r)*math.Pi*0.5
		dx, dy := math.Cos(ang), math.Sin(ang)
		p0 := mgpdVec3{dx * 0.21, coreCenter.y + dy*0.21, 0.39}
		p1 := mgpdVec3{dx * 0.42, coreCenter.y + dy*0.34, 0.36}
		b.core.addCylinder(p0, p1, 0.022, 0.016, 6, true, true)
	}

	// Broad layered shoulder pauldrons & heavy boulder-fist arms.
	shoulderY := torsoY + 0.82
	for _, side := range []float64{-1, 1} {
		tilt := side * (0.20 + b.jitter(0.03))
		shCenter := mgpdVec3{side * 0.78, shoulderY, 0.0}
		// Basalt shoulder ball socket.
		b.basalt.addSphere(mgpdVec3{side * 0.68, shoulderY - 0.06, 0.0}, 0.22, 0.22, 0.22, 8, 10)
		// Oversized granite pauldron monolith.
		axX := mgpdVec3{math.Cos(tilt), -math.Sin(tilt), 0}.norm()
		axY := mgpdVec3{math.Sin(tilt), math.Cos(tilt), 0}.norm()
		b.granite.addOrientedBox(shCenter.add(mgpdVec3{side * 0.06, 0.12, 0}), axX, axY, mgpdVec3{0, 0, 1}, mgpdVec3{0.32, 0.22, 0.34})
		// Bronze shoulder trim band & forged iron rivets.
		b.metal.addOrientedBox(shCenter.add(mgpdVec3{side * 0.08, 0.32, 0}), axX, axY, mgpdVec3{0, 0, 1}, mgpdVec3{0.24, 0.035, 0.28})
		b.iron.addSphere(shCenter.add(mgpdVec3{side * 0.26, 0.24, 0.24}), 0.04, 0.04, 0.04, 6, 8)
		b.iron.addSphere(shCenter.add(mgpdVec3{side * 0.26, 0.24, -0.24}), 0.04, 0.04, 0.04, 6, 8)

		// Upper arm pillar.
		elbow := mgpdVec3{side * 0.90, shoulderY - 0.56, 0.12}
		b.granite.addCylinder(mgpdVec3{side * 0.78, shoulderY - 0.08, 0.02}, elbow, 0.19, 0.17, 6, true, true)
		b.basalt.addSphere(elbow, 0.17, 0.17, 0.17, 8, 8)

		// Massive forearm & heavy boulder fist.
		fistZ := 0.34
		fistY := shoulderY - 1.18
		if cfg.awakened {
			fistZ = 0.44
			fistY = shoulderY - 1.04
		}
		wrist := mgpdVec3{side * 0.84, fistY + 0.14, fistZ - 0.08}
		b.granite.addCylinder(elbow, wrist, 0.19, 0.24, 6, true, true)
		// Bronze bracer cuff.
		b.metal.addCylinder(elbow.lerp(wrist, 0.62), elbow.lerp(wrist, 0.82), 0.23, 0.25, 8, true, true)
		// Faceted boulder fist with knuckle ridge.
		fistCenter := mgpdVec3{side * 0.82, fistY, fistZ}
		b.granite.addBox(fistCenter, mgpdVec3{0.22, 0.21, 0.23})
		b.basalt.addBox(fistCenter.add(mgpdVec3{0, -0.05, 0.19}), mgpdVec3{0.19, 0.11, 0.07})
		// Glowing rune inlay on forearm outer face.
		b.core.addBox(elbow.lerp(wrist, 0.45).add(mgpdVec3{side * 0.19, 0, 0.02}), mgpdVec3{0.02, 0.16, 0.035})
	}

	// Monolithic carved head recessed between broad shoulders.
	headY := torsoY + 0.94 + postureLift
	headZ := 0.06
	if !cfg.awakened {
		headZ = 0.12 // slightly bowed forward when dormant
	}
	b.basalt.addCylinder(mgpdVec3{0, torsoY + 0.86, 0.02}, mgpdVec3{0, headY + 0.06, headZ}, 0.22, 0.20, 8, true, true)
	b.granite.addTaperedBox(mgpdVec3{0, headY, headZ}, 0.27, 0.26, 0.23, 0.23, 0.44, 0)
	// Heavy brow ridge and crown crest.
	b.granite.addBox(mgpdVec3{0, headY + 0.34, headZ + 0.16}, mgpdVec3{0.26, 0.07, 0.12})
	b.metal.addBox(mgpdVec3{0, headY + 0.46, headZ}, mgpdVec3{0.06, 0.06, 0.22})
	// Glowing carved visor / eye rune slit.
	b.core.addBox(mgpdVec3{0, headY + 0.23, headZ + 0.24}, mgpdVec3{0.17, 0.04, 0.03})

	// 3. Flanking ward-stone pillars around the plinth perimeter.
	if cfg.pillars > 0 {
		ringR := 1.38
		for i := 0; i < cfg.pillars; i++ {
			ang := math.Pi*0.25 + float64(i)*2*math.Pi/float64(cfg.pillars)
			px := math.Cos(ang) * ringR
			pz := math.Sin(ang) * ringR
			pH := 1.75 + b.jitter(0.16)
			rot := -ang + math.Pi*0.5

			// Basalt footing block.
			b.basalt.addTaperedBox(mgpdVec3{px, 0, pz}, 0.24, 0.24, 0.19, 0.19, 0.26, rot)
			// Tapered weathered granite ward-stone monolith.
			b.granite.addTaperedBox(mgpdVec3{px, 0.24, pz}, 0.18, 0.18, 0.12, 0.12, pH-0.44, rot)
			// Chiseled pyramidal cap.
			b.granite.addTaperedBox(mgpdVec3{px, pH - 0.20, pz}, 0.12, 0.12, 0.02, 0.02, 0.24, rot)
			// Bronze binding collar.
			b.metal.addCylinder(mgpdVec3{px, pH * 0.56, pz}, mgpdVec3{px, pH * 0.62, pz}, 0.17, 0.165, 8, true, true)
			// Vertical glowing rune channel on the inward face.
			inDir := mgpdVec3{-math.Cos(ang), 0, -math.Sin(ang)}
			rPos := mgpdVec3{px, pH * 0.52, pz}.add(inDir.scale(0.145))
			tang := mgpdVec3{-inDir.z, 0, inDir.x}
			b.core.addOrientedBox(rPos, inDir, mgpdVec3{0, 1, 0}, tang, mgpdVec3{0.02, pH * 0.26, 0.035})
			// Forged iron shackle ring & chain link stub.
			shacklePos := mgpdVec3{px, pH * 0.59, pz}.add(inDir.scale(0.18))
			b.iron.addRing(shacklePos, tang, 0.035, 0.06, 0.03, 10)
		}
	}
}

// ============================================================================
// Style 2: Clockwork — Dwarven/Steampunk Brass Automaton Cradle
// ============================================================================

func (b *mgpdBuilder) buildClockworkCradle(cfg mgpdOptions) {
	// 1. Circular gear-toothed dais.
	daisH := 0.78
	tierH := daisH / float64(cfg.tiers)
	outerR := 1.48
	innerR := 1.05

	curY := 0.0
	for t := 0; t < cfg.tiers; t++ {
		frac := 0.0
		if cfg.tiers > 1 {
			frac = float64(t) / float64(cfg.tiers-1)
		}
		r := outerR + (innerR-outerR)*frac
		if t == 0 {
			// Heavy workshop slate base.
			b.granite.addCylinder(mgpdVec3{0, curY, 0}, mgpdVec3{0, curY + tierH, 0}, r*1.02, r, 24, true, true)
		} else {
			// Cast-iron cylindrical drum with burnished brass rim.
			b.basalt.addCylinder(mgpdVec3{0, curY, 0}, mgpdVec3{0, curY + tierH*0.82, 0}, r, r*0.99, 24, true, true)
			b.metal.addCylinder(mgpdVec3{0, curY + tierH*0.82, 0}, mgpdVec3{0, curY + tierH, 0}, r*1.01, r*0.98, 24, true, true)
		}
		curY += tierH
	}

	// Main horizontal forged-iron gear-toothed turntable deck.
	b.iron.addGear(mgpdVec3{0, daisH + 0.06, 0}, mgpdVec3{0, 1, 0}, 0.96, 1.12, 0.11, 24)
	b.metal.addRing(mgpdVec3{0, daisH + 0.125, 0}, mgpdVec3{0, 1, 0}, 0.72, 0.92, 0.03, 24)
	b.core.addRing(mgpdVec3{0, daisH + 0.13, 0}, mgpdVec3{0, 1, 0}, 0.64, 0.70, 0.02, 24)

	// Four meshed planetary spur gears around the lower rim.
	for g := 0; g < 4; g++ {
		ang := math.Pi*0.25 + float64(g)*math.Pi*0.5
		gx, gz := math.Cos(ang)*1.24, math.Sin(ang)*1.24
		b.iron.addGear(mgpdVec3{gx, daisH * 0.72, gz}, mgpdVec3{0, 1, 0}, 0.16, 0.22, 0.09, 10)
		b.metal.addCylinder(mgpdVec3{gx, daisH * 0.40, gz}, mgpdVec3{gx, daisH * 0.90, gz}, 0.05, 0.05, 10, true, true)
	}

	// 2. Brass Automaton Assembly mounted in the cradle.
	deckY := daisH + 0.12
	lift := 0.0
	if cfg.awakened {
		lift = 0.05
	}

	// Hydraulic piston legs & ankle clamps bolted to the turntable.
	for _, side := range []float64{-1, 1} {
		lx := side * 0.32
		b.basalt.addBox(mgpdVec3{lx, deckY + 0.07, 0.04}, mgpdVec3{0.17, 0.07, 0.24})
		b.iron.addCylinder(mgpdVec3{lx, deckY + 0.14, 0.0}, mgpdVec3{lx, deckY + 0.62, 0.0}, 0.10, 0.10, 12, true, true)
		b.metal.addCylinder(mgpdVec3{lx, deckY + 0.24, 0.0}, mgpdVec3{lx, deckY + 0.52, 0.0}, 0.14, 0.14, 12, true, true)
		// Knee gear joint.
		b.iron.addGear(mgpdVec3{lx, deckY + 0.66, 0.0}, mgpdVec3{1, 0, 0}, 0.11, 0.15, 0.18, 10)
		b.metal.addCylinder(mgpdVec3{lx, deckY + 0.72, 0.0}, mgpdVec3{lx * 0.9, deckY + 1.06, 0.0}, 0.15, 0.17, 12, true, true)
	}

	// Riveted cast-iron pelvis & brass boiler torso.
	pelvisY := deckY + 1.06
	b.basalt.addCylinder(mgpdVec3{0, pelvisY, 0}, mgpdVec3{0, pelvisY + 0.22, 0}, 0.40, 0.36, 16, true, true)
	torsoY := pelvisY + 0.22 + lift*0.4
	// Barrel-chested brass boiler hull.
	b.metal.addCylinder(mgpdVec3{0, torsoY, 0}, mgpdVec3{0, torsoY + 0.92, 0}, 0.42, 0.56, 16, true, true)
	// Cast-iron reinforcement rib bands around torso.
	for _, ry := range []float64{0.16, 0.48, 0.80} {
		rr := 0.43 + (ry/0.92)*0.14
		b.basalt.addRing(mgpdVec3{0, torsoY + ry, 0}, mgpdVec3{0, 1, 0}, rr-0.02, rr+0.035, 0.06, 16)
	}

	// Glowing amber furnace power core recessed in the chest.
	corePos := mgpdVec3{0, torsoY + 0.52, 0.48}
	b.basalt.addCylinder(mgpdVec3{0, corePos.y, 0.36}, mgpdVec3{0, corePos.y, 0.52}, 0.24, 0.22, 16, true, true)
	b.metal.addRing(mgpdVec3{0, corePos.y, 0.51}, mgpdVec3{0, 0, 1}, 0.17, 0.25, 0.05, 16)
	b.core.addSphere(mgpdVec3{0, corePos.y, 0.49}, 0.16, 0.16, 0.12, 10, 14)
	// Crossed brass containment bars over the amber core.
	b.metal.addBox(mgpdVec3{0, corePos.y, 0.57}, mgpdVec3{0.20, 0.022, 0.018})
	b.metal.addBox(mgpdVec3{0, corePos.y, 0.57}, mgpdVec3{0.022, 0.20, 0.018})

	// Domed brass automaton head with glowing amber optical lens.
	headY := torsoY + 0.94 + lift
	b.basalt.addCylinder(mgpdVec3{0, torsoY + 0.88, 0}, mgpdVec3{0, headY + 0.08, 0}, 0.22, 0.20, 14, true, true)
	b.metal.addCylinder(mgpdVec3{0, headY, 0}, mgpdVec3{0, headY + 0.28, 0}, 0.25, 0.24, 16, true, true)
	b.metal.addSphere(mgpdVec3{0, headY + 0.28, 0}, 0.24, 0.22, 0.24, 10, 16)
	b.iron.addRing(mgpdVec3{0, headY + 0.18, 0.23}, mgpdVec3{0, 0, 1}, 0.07, 0.11, 0.05, 14)
	b.core.addSphere(mgpdVec3{0, headY + 0.18, 0.24}, 0.075, 0.075, 0.05, 8, 12)

	// Dual rear boiler exhaust stacks with iron valve wheels.
	for _, side := range []float64{-1, 1} {
		sx := side * 0.24
		b.basalt.addCylinder(mgpdVec3{sx, torsoY + 0.60, -0.44}, mgpdVec3{sx, torsoY + 1.32, -0.46}, 0.075, 0.065, 12, true, true)
		b.metal.addRing(mgpdVec3{sx, torsoY + 1.32, -0.46}, mgpdVec3{0, 1, 0}, 0.055, 0.095, 0.04, 12)
		b.iron.addGear(mgpdVec3{sx, torsoY + 0.82, -0.53}, mgpdVec3{0, 0, 1}, 0.06, 0.085, 0.03, 8)
	}

	// Automaton articulated arms & iron manipulator claws.
	shY := torsoY + 0.76
	for _, side := range []float64{-1, 1} {
		shPos := mgpdVec3{side * 0.64, shY, 0.0}
		b.metal.addSphere(shPos, 0.20, 0.20, 0.20, 10, 12)
		b.iron.addGear(shPos.add(mgpdVec3{side * 0.14, 0, 0}), mgpdVec3{1, 0, 0}, 0.13, 0.17, 0.07, 10)
		elb := mgpdVec3{side * 0.76, shY - 0.50, 0.10}
		b.basalt.addCylinder(shPos, elb, 0.12, 0.11, 10, true, true)
		b.iron.addSphere(elb, 0.13, 0.13, 0.13, 8, 10)
		wristY := shY - 0.96
		wristZ := 0.26
		if cfg.awakened {
			wristY = shY - 0.84
			wristZ = 0.36
		}
		wrist := mgpdVec3{side * 0.72, wristY, wristZ}
		b.metal.addCylinder(elb, wrist, 0.13, 0.15, 10, true, true)
		// Twin iron pincer claws.
		for _, cSide := range []float64{-1, 1} {
			clawBase := wrist.add(mgpdVec3{cSide * 0.07, -0.06, 0.08})
			clawTip := wrist.add(mgpdVec3{cSide * 0.03, -0.22, 0.18})
			b.iron.addCylinder(clawBase, clawTip, 0.04, 0.02, 6, true, true)
		}
	}

	// 3. Articulated bronze restraint & recharge arms around the dais perimeter.
	if cfg.pillars > 0 {
		armR := 1.34
		for i := 0; i < cfg.pillars; i++ {
			ang := math.Pi*0.18 + float64(i)*2*math.Pi/float64(cfg.pillars)
			ca, sa := math.Cos(ang), math.Sin(ang)
			basePos := mgpdVec3{ca * armR, daisH * 0.85, sa * armR}
			inDir := mgpdVec3{-ca, 0, -sa}
			tang := mgpdVec3{-sa, 0, ca}

			// Bolted cast-iron turret base.
			b.basalt.addCylinder(mgpdVec3{ca * armR, 0, sa * armR}, basePos, 0.18, 0.15, 12, true, true)
			b.iron.addGear(basePos.add(mgpdVec3{0, 0.08, 0}), tang, 0.10, 0.14, 0.12, 10)

			// Lower articulated bronze strut angling up and slightly outward.
			midPos := basePos.add(mgpdVec3{0, 1.15 + b.jitter(0.08), 0}).add(inDir.scale(-0.08))
			b.metal.addCylinder(basePos.add(mgpdVec3{0, 0.08, 0}), midPos, 0.085, 0.075, 10, true, true)
			// Elbow hinge gear.
			b.iron.addGear(midPos, tang, 0.09, 0.13, 0.12, 10)

			// Upper restraint arm curving inward toward the automaton.
			clampPos := midPos.add(mgpdVec3{0, 0.56, 0}).add(inDir.scale(0.56))
			b.metal.addCylinder(midPos, clampPos, 0.07, 0.055, 10, true, true)
			// Curved brass clamp head & glowing amber charge emitter.
			b.basalt.addOrientedBox(clampPos, inDir, mgpdVec3{0, 1, 0}, tang, mgpdVec3{0.08, 0.11, 0.13})
			b.core.addSphere(clampPos.add(inDir.scale(0.08)), 0.055, 0.055, 0.055, 8, 10)
		}
	}

	// 4. Swept brass steam pipe manifolds & front/side pressure gauges.
	for _, side := range []float64{-1, 1} {
		pipePts := []mgpdVec3{
			{side * 1.18, daisH * 0.55, -0.55},
			{side * 1.18, daisH + 0.65, -0.62},
			{side * 0.92, daisH + 1.35, -0.58},
			{side * 0.48, torsoY + 0.58, -0.44},
		}
		pipeRadii := []float64{0.055, 0.055, 0.050, 0.048}
		b.metal.addTube(pipePts, pipeRadii, 10, true, true)

		// Pressure gauge assembly mounted on the front-side dais manifold.
		gPos := mgpdVec3{side * 0.88, daisH + 0.36, 0.94}
		b.iron.addCylinder(mgpdVec3{gPos.x, daisH * 0.7, gPos.z}, gPos, 0.035, 0.035, 8, true, true)
		b.metal.addCylinder(gPos.add(mgpdVec3{0, 0, -0.04}), gPos.add(mgpdVec3{0, 0, 0.04}), 0.13, 0.13, 14, true, true)
		b.core.addCylinder(gPos.add(mgpdVec3{0, 0, 0.035}), gPos.add(mgpdVec3{0, 0, 0.05}), 0.10, 0.10, 14, true, true)
		b.iron.addOrientedBox(gPos.add(mgpdVec3{0.02, 0.02, 0.058}), mgpdVec3{0.7, 0.7, 0}.norm(), mgpdVec3{-0.7, 0.7, 0}.norm(), mgpdVec3{0, 0, 1}, mgpdVec3{0.06, 0.01, 0.008})
	}
}

// ============================================================================
// Style 3: Arcane — Levitating Floating-Stone Rune-Bound Construct Dais
// ============================================================================

func (b *mgpdBuilder) buildArcaneDais(cfg mgpdOptions) {
	// 1. Concentric carved basalt rings & gilded sigil inlays.
	daisH := 0.74
	tierH := daisH / float64(cfg.tiers)
	outerR := 1.50
	innerR := 0.92

	curY := 0.0
	for t := 0; t < cfg.tiers; t++ {
		frac := 0.0
		if cfg.tiers > 1 {
			frac = float64(t) / float64(cfg.tiers-1)
		}
		r := outerR + (innerR-outerR)*frac
		// Carved dark basalt concentric tier.
		b.basalt.addCylinder(mgpdVec3{0, curY, 0}, mgpdVec3{0, curY + tierH*0.80, 0}, r, r*0.97, 16, true, true)
		// Pale moonstone bevel ring.
		b.granite.addRing(mgpdVec3{0, curY + tierH*0.90, 0}, mgpdVec3{0, 1, 0}, r*0.86, r*0.98, tierH*0.20, 16)
		// Recessed glowing violet rune circle on every tier.
		b.core.addRing(mgpdVec3{0, curY + tierH + 0.008, 0}, mgpdVec3{0, 1, 0}, r*0.80, r*0.85, 0.018, 16)
		curY += tierH
	}

	// Central gilded arcane astrolabe floor sigil & focal well.
	b.metal.addRing(mgpdVec3{0, daisH + 0.02, 0}, mgpdVec3{0, 1, 0}, 0.56, 0.68, 0.03, 24)
	b.core.addCylinder(mgpdVec3{0, daisH - 0.02, 0}, mgpdVec3{0, daisH + 0.025, 0}, 0.42, 0.42, 16, true, true)
	// Four radial inlaid energy spokes on the top dais.
	for s := 0; s < 4; s++ {
		ang := float64(s) * math.Pi * 0.5
		ca, sa := math.Cos(ang), math.Sin(ang)
		b.metal.addOrientedBox(
			mgpdVec3{ca * 0.68, daisH + 0.02, sa * 0.68},
			mgpdVec3{ca, 0, sa},
			mgpdVec3{0, 1, 0},
			mgpdVec3{-sa, 0, ca},
			mgpdVec3{0.26, 0.018, 0.035},
		)
	}

	// 2. Hovering Glowing Violet Crystal Monolith Core.
	floatHeight := 2.15
	if !cfg.awakened {
		floatHeight = 1.62 // sinks closer to the dais when dormant
	}
	crystalCenter := mgpdVec3{0, floatHeight, 0}
	// Primary faceted octagonal violet crystal monolith.
	b.core.addCrystal(crystalCenter, 0.36, 0.92, 8, math.Pi/8)
	// Gilded bronze equatorial containment band orbiting the crystal.
	b.metal.addRing(crystalCenter, mgpdVec3{0.18, 0.96, 0.22}.norm(), 0.56, 0.63, 0.045, 24)
	b.metal.addRing(crystalCenter, mgpdVec3{-0.26, 0.92, -0.28}.norm(), 0.68, 0.74, 0.04, 24)

	// Orbiting floating carved stone construct armor segments around the crystal.
	numFloaters := 6
	for f := 0; f < numFloaters; f++ {
		ang := float64(f)*2*math.Pi/float64(numFloaters) + b.jitter(0.08)
		ca, sa := math.Cos(ang), math.Sin(ang)
		orbitR := 0.82
		fy := floatHeight + math.Sin(float64(f)*1.3)*0.22
		fPos := mgpdVec3{ca * orbitR, fy, sa * orbitR}
		radial := mgpdVec3{ca, 0, sa}
		tang := mgpdVec3{-sa, 0, ca}
		// Curved floating basalt slab with pale stone trim & glowing inner edge.
		b.basalt.addOrientedBox(fPos, radial, mgpdVec3{0, 1, 0}, tang, mgpdVec3{0.09, 0.32, 0.16})
		b.granite.addOrientedBox(fPos.add(radial.scale(0.09)), radial, mgpdVec3{0, 1, 0}, tang, mgpdVec3{0.03, 0.24, 0.12})
		b.core.addOrientedBox(fPos.add(radial.scale(-0.095)), radial, mgpdVec3{0, 1, 0}, tang, mgpdVec3{0.018, 0.22, 0.04})
	}

	// Lower hovering crystal shard halo beneath the monolith.
	for k := 0; k < 4; k++ {
		ang := math.Pi*0.25 + float64(k)*math.Pi*0.5
		sx, sz := math.Cos(ang)*0.50, math.Sin(ang)*0.50
		b.core.addCrystal(mgpdVec3{sx, floatHeight - 0.72, sz}, 0.09, 0.22, 6, ang)
	}

	// 3. Inclined Obelisk Anchor Pylons around the outer perimeter.
	if cfg.pillars > 0 {
		baseR := 1.40
		tipR := 1.06
		for i := 0; i < cfg.pillars; i++ {
			ang := math.Pi*0.25 + float64(i)*2*math.Pi/float64(cfg.pillars)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := mgpdVec3{ca, 0, sa}
			tang := mgpdVec3{-sa, 0, ca}

			p0 := mgpdVec3{ca * baseR, 0.0, sa * baseR}
			pH := 2.75 + b.jitter(0.14)
			pTop := mgpdVec3{ca * tipR, pH, sa * tipR}

			// Heavy carved basalt anchor footing.
			b.basalt.addTaperedBox(p0, 0.25, 0.25, 0.20, 0.20, 0.34, -ang)
			// Forged iron anchor clamps gripping the base.
			b.iron.addOrientedBox(p0.add(mgpdVec3{0, 0.28, 0}).add(radial.scale(0.18)), radial, mgpdVec3{0, 1, 0}, tang, mgpdVec3{0.05, 0.18, 0.09})
			b.iron.addOrientedBox(p0.add(mgpdVec3{0, 0.28, 0}).add(radial.scale(-0.18)), radial, mgpdVec3{0, 1, 0}, tang, mgpdVec3{0.05, 0.18, 0.09})

			// Inclined faceted basalt obelisk shaft leaning inward toward the core.
			shaftStart := p0.add(mgpdVec3{0, 0.30, 0})
			shaftEnd := shaftStart.lerp(pTop, 0.84)
			b.basalt.addCylinder(shaftStart, shaftEnd, 0.18, 0.11, 6, true, true)

			// Gilded bronze rune bands along the inclined shaft.
			for _, frac := range []float64{0.30, 0.62} {
				bandCenter := shaftStart.lerp(shaftEnd, frac)
				axis := shaftEnd.sub(shaftStart).norm()
				rad := 0.18 + (0.11-0.18)*frac
				b.metal.addRing(bandCenter, axis, rad*0.92, rad*1.14, 0.06, 6)
			}

			// Vertical glowing violet conduit running up the inner face of the obelisk.
			cStart := shaftStart.add(radial.scale(-0.17))
			cEnd := shaftEnd.add(radial.scale(-0.11))
			b.core.addCylinder(cStart, cEnd, 0.025, 0.020, 6, true, true)

			// Floating levitating obelisk capstone hovering just above the inclined spire.
			capCenter := pTop.add(mgpdVec3{0, 0.18, 0})
			b.granite.addCrystal(capCenter, 0.11, 0.24, 6, -ang)
			b.core.addSphere(shaftEnd.lerp(capCenter, 0.45), 0.05, 0.05, 0.05, 6, 8)
		}
	}
}

// ============================================================================
// Procedural Geometry Primitives (mgpd prefix)
// ============================================================================

type mgpdVec3 struct {
	x, y, z float64
}

func (v mgpdVec3) add(o mgpdVec3) mgpdVec3  { return mgpdVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mgpdVec3) sub(o mgpdVec3) mgpdVec3  { return mgpdVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mgpdVec3) scale(s float64) mgpdVec3 { return mgpdVec3{v.x * s, v.y * s, v.z * s} }
func (v mgpdVec3) dot(o mgpdVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mgpdVec3) len() float64             { return math.Sqrt(v.dot(v)) }
func (v mgpdVec3) lerp(o mgpdVec3, t float64) mgpdVec3 {
	return mgpdVec3{
		x: v.x + (o.x-v.x)*t,
		y: v.y + (o.y-v.y)*t,
		z: v.z + (o.z-v.z)*t,
	}
}

func (v mgpdVec3) cross(o mgpdVec3) mgpdVec3 {
	return mgpdVec3{
		x: v.y*o.z - v.z*o.y,
		y: v.z*o.x - v.x*o.z,
		z: v.x*o.y - v.y*o.x,
	}
}

func (v mgpdVec3) norm() mgpdVec3 {
	l := v.len()
	if l < 1e-12 {
		return mgpdVec3{0, 1, 0}
	}
	return v.scale(1.0 / l)
}

func mgpdOrthoBasis(axis mgpdVec3) (mgpdVec3, mgpdVec3) {
	a := axis.norm()
	ref := mgpdVec3{0, 1, 0}
	if math.Abs(a.dot(ref)) > 0.92 {
		ref = mgpdVec3{1, 0, 0}
	}
	u := ref.cross(a).norm()
	v := a.cross(u).norm()
	return u, v
}

type mgpdSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mgpdSubmesh) addVertex(p, n mgpdVec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	nn := n.norm()
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mgpdSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mgpdSubmesh) addQuad(p0, p1, p2, p3, n mgpdVec3) {
	i0 := m.addVertex(p0, n, 0, 0)
	i1 := m.addVertex(p1, n, 1, 0)
	i2 := m.addVertex(p2, n, 1, 1)
	i3 := m.addVertex(p3, n, 0, 1)
	m.addTri(i0, i1, i2)
	m.addTri(i0, i2, i3)
}

func (m *mgpdSubmesh) addBox(center, half mgpdVec3) {
	m.addOrientedBox(center, mgpdVec3{1, 0, 0}, mgpdVec3{0, 1, 0}, mgpdVec3{0, 0, 1}, half)
}

func (m *mgpdSubmesh) addOrientedBox(center, axX, axY, axZ, half mgpdVec3) {
	ux := axX.norm()
	uy := axY.norm()
	uz := axZ.norm()
	// Ensure right-handed basis so face winding matches outward normals.
	if ux.cross(uy).dot(uz) < 0 {
		uz = uz.scale(-1)
	}
	hx, hy, hz := ux.scale(half.x), uy.scale(half.y), uz.scale(half.z)

	c000 := center.sub(hx).sub(hy).sub(hz)
	c100 := center.add(hx).sub(hy).sub(hz)
	c110 := center.add(hx).add(hy).sub(hz)
	c010 := center.sub(hx).add(hy).sub(hz)
	c001 := center.sub(hx).sub(hy).add(hz)
	c101 := center.add(hx).sub(hy).add(hz)
	c111 := center.add(hx).add(hy).add(hz)
	c011 := center.sub(hx).add(hy).add(hz)

	m.addQuad(c001, c101, c111, c011, uz)           // +Z
	m.addQuad(c100, c000, c010, c110, uz.scale(-1)) // -Z
	m.addQuad(c101, c100, c110, c111, ux)           // +X
	m.addQuad(c000, c001, c011, c010, ux.scale(-1)) // -X
	m.addQuad(c011, c111, c110, c010, uy)           // +Y
	m.addQuad(c000, c100, c101, c001, uy.scale(-1)) // -Y
}

func (m *mgpdSubmesh) addTaperedBox(baseCenter mgpdVec3, botHX, botHZ, topHX, topHZ, height, rotY float64) {
	ca, sa := math.Cos(rotY), math.Sin(rotY)
	pt := func(lx, ly, lz float64) mgpdVec3 {
		return mgpdVec3{
			x: baseCenter.x + lx*ca + lz*sa,
			y: baseCenter.y + ly,
			z: baseCenter.z - lx*sa + lz*ca,
		}
	}
	b0 := pt(-botHX, 0, botHZ)
	b1 := pt(botHX, 0, botHZ)
	b2 := pt(botHX, 0, -botHZ)
	b3 := pt(-botHX, 0, -botHZ)

	t0 := pt(-topHX, height, topHZ)
	t1 := pt(topHX, height, topHZ)
	t2 := pt(topHX, height, -topHZ)
	t3 := pt(-topHX, height, -topHZ)

	faceQuad := func(a, b, c, d mgpdVec3) {
		n := b.sub(a).cross(c.sub(a)).norm()
		m.addQuad(a, b, c, d, n)
	}
	faceQuad(b0, b1, t1, t0) // +Z
	faceQuad(b1, b2, t2, t1) // +X
	faceQuad(b2, b3, t3, t2) // -Z
	faceQuad(b3, b0, t0, t3) // -X
	m.addQuad(t0, t1, t2, t3, mgpdVec3{0, 1, 0})
	m.addQuad(b3, b2, b1, b0, mgpdVec3{0, -1, 0})
}

func (m *mgpdSubmesh) addCylinder(p0, p1 mgpdVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	h := axis.len()
	if h < 1e-8 {
		return
	}
	a := axis.scale(1.0 / h)
	u, v := mgpdOrthoBasis(a)

	slope := (r0 - r1) / h
	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for j := 0; j <= segs; j++ {
		uFrac := float64(j) / float64(segs)
		ang := 2 * math.Pi * uFrac
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.scale(ca).add(v.scale(sa))
		n := radial.add(a.scale(slope)).norm()
		ring0[j] = m.addVertex(p0.add(radial.scale(r0)), n, uFrac, 0)
		ring1[j] = m.addVertex(p1.add(radial.scale(r1)), n, uFrac, 1)
	}
	for j := 0; j < segs; j++ {
		m.addTri(ring0[j], ring0[j+1], ring1[j+1])
		m.addTri(ring0[j], ring1[j+1], ring1[j])
	}

	if cap0 && r0 > 1e-7 {
		n0 := a.scale(-1)
		c0 := m.addVertex(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			capRing[j] = m.addVertex(p0.add(radial.scale(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			m.addTri(c0, capRing[(j+1)%segs], capRing[j])
		}
	}
	if cap1 && r1 > 1e-7 {
		n1 := a
		c1 := m.addVertex(p1, n1, 0.5, 0.5)
		capRing := make([]uint32, segs)
		for j := 0; j < segs; j++ {
			ang := 2 * math.Pi * float64(j) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			capRing[j] = m.addVertex(p1.add(radial.scale(r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for j := 0; j < segs; j++ {
			m.addTri(c1, capRing[j], capRing[(j+1)%segs])
		}
	}
}

func (m *mgpdSubmesh) addRing(center, axis mgpdVec3, innerR, outerR, height float64, segs int) {
	if segs < 3 || outerR <= innerR || height <= 1e-8 {
		return
	}
	a := axis.norm()
	u, v := mgpdOrthoBasis(a)
	pBot := center.sub(a.scale(height * 0.5))
	pTop := center.add(a.scale(height * 0.5))

	// Outer wall.
	outB := make([]uint32, segs+1)
	outT := make([]uint32, segs+1)
	// Inner wall.
	inB := make([]uint32, segs+1)
	inT := make([]uint32, segs+1)
	for j := 0; j <= segs; j++ {
		uf := float64(j) / float64(segs)
		ang := 2 * math.Pi * uf
		radial := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang))).norm()
		outB[j] = m.addVertex(pBot.add(radial.scale(outerR)), radial, uf, 0)
		outT[j] = m.addVertex(pTop.add(radial.scale(outerR)), radial, uf, 1)
		inB[j] = m.addVertex(pBot.add(radial.scale(innerR)), radial.scale(-1), uf, 0)
		inT[j] = m.addVertex(pTop.add(radial.scale(innerR)), radial.scale(-1), uf, 1)
	}
	for j := 0; j < segs; j++ {
		m.addTri(outB[j], outB[j+1], outT[j+1])
		m.addTri(outB[j], outT[j+1], outT[j])
		m.addTri(inB[j], inT[j+1], inB[j+1])
		m.addTri(inB[j], inT[j], inT[j+1])
	}

	// Top and bottom annular caps.
	topIn := make([]uint32, segs+1)
	topOut := make([]uint32, segs+1)
	botIn := make([]uint32, segs+1)
	botOut := make([]uint32, segs+1)
	for j := 0; j <= segs; j++ {
		uf := float64(j) / float64(segs)
		ang := 2 * math.Pi * uf
		radial := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang))).norm()
		topIn[j] = m.addVertex(pTop.add(radial.scale(innerR)), a, uf, 0)
		topOut[j] = m.addVertex(pTop.add(radial.scale(outerR)), a, uf, 1)
		botIn[j] = m.addVertex(pBot.add(radial.scale(innerR)), a.scale(-1), uf, 0)
		botOut[j] = m.addVertex(pBot.add(radial.scale(outerR)), a.scale(-1), uf, 1)
	}
	for j := 0; j < segs; j++ {
		m.addTri(topIn[j], topOut[j], topOut[j+1])
		m.addTri(topIn[j], topOut[j+1], topIn[j+1])
		m.addTri(botIn[j], botOut[j+1], botOut[j])
		m.addTri(botIn[j], botIn[j+1], botOut[j+1])
	}
}

func (m *mgpdSubmesh) addGear(center, axis mgpdVec3, innerR, outerR, width float64, teeth int) {
	if teeth < 4 {
		teeth = 4
	}
	a := axis.norm()
	u, v := mgpdOrthoBasis(a)
	p0 := center.sub(a.scale(width * 0.5))
	p1 := center.add(a.scale(width * 0.5))
	m.addCylinder(p0, p1, innerR, innerR, teeth*2, true, true)

	toothDepth := outerR - innerR
	toothWidth := (2 * math.Pi * innerR / float64(teeth)) * 0.42
	for i := 0; i < teeth; i++ {
		ang := 2 * math.Pi * float64(i) / float64(teeth)
		radial := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang))).norm()
		tang := a.cross(radial).norm()
		tc := center.add(radial.scale(innerR + toothDepth*0.45))
		m.addOrientedBox(tc, radial, tang, a, mgpdVec3{toothDepth * 0.55, toothWidth * 0.5, width * 0.48})
	}
}

func (m *mgpdSubmesh) addSphere(center mgpdVec3, rx, ry, rz float64, stacks, slices int) {
	if stacks < 4 {
		stacks = 4
	}
	if slices < 6 {
		slices = 6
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
			p := mgpdVec3{
				x: center.x + rx*nx,
				y: center.y + ry*ny,
				z: center.z + rz*nz,
			}
			n := mgpdVec3{nx / rx, ny / ry, nz / rz}.norm()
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
				m.addTri(a, c, b)
			}
			if i < stacks-1 {
				m.addTri(a, d, c)
			}
		}
	}
}

func (m *mgpdSubmesh) addCrystal(center mgpdVec3, radius, halfHeight float64, sides int, rotY float64) {
	if sides < 4 {
		sides = 4
	}
	topTip := center.add(mgpdVec3{0, halfHeight, 0})
	botTip := center.add(mgpdVec3{0, -halfHeight, 0})
	midTopY := center.y + halfHeight*0.32
	midBotY := center.y - halfHeight*0.32

	ringTop := make([]mgpdVec3, sides)
	ringBot := make([]mgpdVec3, sides)
	for i := 0; i < sides; i++ {
		ang := rotY + 2*math.Pi*float64(i)/float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		ringTop[i] = mgpdVec3{center.x + ca*radius*0.88, midTopY, center.z + sa*radius*0.88}
		ringBot[i] = mgpdVec3{center.x + ca*radius, midBotY, center.z + sa*radius}
	}

	triFace := func(a, b, c mgpdVec3) {
		n := b.sub(a).cross(c.sub(a)).norm()
		ia := m.addVertex(a, n, 0, 0)
		ib := m.addVertex(b, n, 1, 0)
		ic := m.addVertex(c, n, 0.5, 1)
		m.addTri(ia, ib, ic)
	}

	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		// Upper pyramid facet.
		triFace(ringTop[i], ringTop[next], topTip)
		// Middle prism facet.
		n := ringBot[next].sub(ringBot[i]).cross(ringTop[i].sub(ringBot[i])).norm()
		m.addQuad(ringBot[i], ringBot[next], ringTop[next], ringTop[i], n)
		// Lower pyramid facet.
		triFace(ringBot[next], ringBot[i], botTip)
	}
}

func (m *mgpdSubmesh) addTube(pts []mgpdVec3, radii []float64, segs int, capStart, capEnd bool) {
	nPts := len(pts)
	if nPts < 2 || len(radii) != nPts {
		return
	}
	if segs < 3 {
		segs = 3
	}

	tangents := make([]mgpdVec3, nPts)
	for i := 0; i < nPts; i++ {
		var t mgpdVec3
		switch i {
		case 0:
			t = pts[1].sub(pts[0])
		case nPts - 1:
			t = pts[nPts-1].sub(pts[nPts-2])
		default:
			t = pts[i+1].sub(pts[i-1])
		}
		tangents[i] = t.norm()
	}

	normals := make([]mgpdVec3, nPts)
	binormals := make([]mgpdVec3, nPts)
	normals[0], binormals[0] = mgpdOrthoBasis(tangents[0])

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
