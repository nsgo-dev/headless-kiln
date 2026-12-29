package meshma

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
	mmfgDefaultStyle  = "arcane"
	mmfgDefaultWidth  = 2.6
	mmfgDefaultDepth  = 2.6
	mmfgDefaultHeight = 3.0
	mmfgDefaultSeed   = int64(1)

	mmfgMinSpan   = 0.8
	mmfgMaxSpan   = 12.0
	mmfgMinHeight = 1.0
	mmfgMaxHeight = 12.0
)

var MeshmanaforgeCommand = &clikit.Command{
	Name:    "meshmanaforge",
	Summary: "Generate procedural fantasy mana forge GLBs (arcane, dwarven, crystal)",
	Define:  mmfgDefine,
}

type mmfgOptions struct {
	style  string
	width  float64
	depth  float64
	height float64
	seed   int64
}

type mmfgReport struct {
	Output    string     `json:"output"`
	Style     string     `json:"style"`
	Width     float64    `json:"width"`
	Depth     float64    `json:"depth"`
	Height    float64    `json:"height"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mmfgResult struct {
	clikit.Result
	mmfgReport
}

func mmfgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mmfgDefaultStyle, "forge `style`: arcane, dwarven, or crystal")
	fs.Float64Var(&width, "width", mmfgDefaultWidth, "overall forge `width` along X in meters (0.8..12.0)")
	fs.Float64Var(&depth, "depth", mmfgDefaultDepth, "overall forge `depth` along Z in meters (0.8..12.0)")
	fs.Float64Var(&height, "height", mmfgDefaultHeight, "overall forge `height` along Y in meters (1.0..12.0)")
	fs.Int64Var(&seed, "seed", mmfgDefaultSeed, "deterministic PRNG `seed` for crystal facets, rune accents, and prop variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh manaforge takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh manaforge needs -o <output.glb>")
		}

		styleNorm := strings.ToLower(strings.TrimSpace(style))
		if !mmfgValidStyle(styleNorm) {
			return clikit.Usagef("-style must be arcane, dwarven, or crystal, got %q", style)
		}
		if math.IsNaN(width) || math.IsInf(width, 0) || width < mmfgMinSpan || width > mmfgMaxSpan {
			return clikit.Usagef("-width must be finite and in [%.1f, %.1f], got %v", mmfgMinSpan, mmfgMaxSpan, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mmfgMinSpan || depth > mmfgMaxSpan {
			return clikit.Usagef("-depth must be finite and in [%.1f, %.1f], got %v", mmfgMinSpan, mmfgMaxSpan, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mmfgMinHeight || height > mmfgMaxHeight {
			return clikit.Usagef("-height must be finite and in [%.1f, %.1f], got %v", mmfgMinHeight, mmfgMaxHeight, height)
		}

		opts := mmfgOptions{
			style:  styleNorm,
			width:  width,
			depth:  depth,
			height: height,
			seed:   seed,
		}

		rep, err := mmfgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mmfgResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshmanaforge"},
			mmfgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, width=%.2f, depth=%.2f, height=%.2f, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Width, rep.Depth, rep.Height, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mmfgValidStyle(s string) bool {
	switch s {
	case "arcane", "dwarven", "crystal":
		return true
	default:
		return false
	}
}

func mmfgResolveOptions(opts mmfgOptions) mmfgOptions {
	if opts.style == "" {
		opts.style = mmfgDefaultStyle
	}
	if opts.width <= 0 {
		opts.width = mmfgDefaultWidth
	}
	if opts.depth <= 0 {
		opts.depth = mmfgDefaultDepth
	}
	if opts.height <= 0 {
		opts.height = mmfgDefaultHeight
	}
	return opts
}

type mmfgPalette struct {
	stone      scenemodel.Material
	stoneTrim  scenemodel.Material
	bronze     scenemodel.Material
	iron       scenemodel.Material
	leather    scenemodel.Material
	manaCore   scenemodel.Material
	manaAccent scenemodel.Material
}

func mmfgMaterialsForStyle(style string) mmfgPalette {
	switch style {
	case "dwarven":
		return mmfgPalette{
			stone: scenemodel.Material{
				Name:      "manaforge_basalt",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.16, Z: 0.18, W: 1.0},
				Roughness: 0.84,
				Metallic:  0.04,
			},
			stoneTrim: scenemodel.Material{
				Name:      "manaforge_basalt_trim",
				BaseColor: math3d.Vec4{X: 0.27, Y: 0.26, Z: 0.27, W: 1.0},
				Roughness: 0.72,
				Metallic:  0.08,
			},
			bronze: scenemodel.Material{
				Name:      "manaforge_bronze",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.51, Z: 0.24, W: 1.0},
				Roughness: 0.34,
				Metallic:  0.88,
			},
			iron: scenemodel.Material{
				Name:      "manaforge_forged_iron",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.23, Z: 0.25, W: 1.0},
				Roughness: 0.44,
				Metallic:  0.88,
			},
			leather: scenemodel.Material{
				Name:      "manaforge_leather_oak",
				BaseColor: math3d.Vec4{X: 0.28, Y: 0.17, Z: 0.11, W: 1.0},
				Roughness: 0.78,
				Metallic:  0.03,
			},
			manaCore: scenemodel.Material{
				Name:      "manaforge_magma_core",
				BaseColor: math3d.Vec4{X: 0.98, Y: 0.42, Z: 0.08, W: 1.0},
				Roughness: 0.22,
				Metallic:  0.05,
				Emissive:  math3d.Vec3{X: 2.40, Y: 0.82, Z: 0.12},
			},
			manaAccent: scenemodel.Material{
				Name:      "manaforge_ember_glow",
				BaseColor: math3d.Vec4{X: 1.0, Y: 0.82, Z: 0.36, W: 1.0},
				Roughness: 0.16,
				Metallic:  0.10,
				Emissive:  math3d.Vec3{X: 2.80, Y: 1.85, Z: 0.45},
			},
		}
	case "crystal":
		return mmfgPalette{
			stone: scenemodel.Material{
				Name:      "manaforge_alabaster",
				BaseColor: math3d.Vec4{X: 0.84, Y: 0.83, Z: 0.80, W: 1.0},
				Roughness: 0.46,
				Metallic:  0.04,
			},
			stoneTrim: scenemodel.Material{
				Name:      "manaforge_marble_trim",
				BaseColor: math3d.Vec4{X: 0.72, Y: 0.74, Z: 0.78, W: 1.0},
				Roughness: 0.36,
				Metallic:  0.08,
			},
			bronze: scenemodel.Material{
				Name:      "manaforge_elven_gold",
				BaseColor: math3d.Vec4{X: 0.86, Y: 0.71, Z: 0.34, W: 1.0},
				Roughness: 0.24,
				Metallic:  0.94,
			},
			iron: scenemodel.Material{
				Name:      "manaforge_silver_alloy",
				BaseColor: math3d.Vec4{X: 0.68, Y: 0.72, Z: 0.78, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.90,
			},
			leather: scenemodel.Material{
				Name:      "manaforge_velvet_inlay",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.20, Z: 0.34, W: 1.0},
				Roughness: 0.82,
				Metallic:  0.04,
			},
			manaCore: scenemodel.Material{
				Name:      "manaforge_crystal_prism",
				BaseColor: math3d.Vec4{X: 0.22, Y: 0.88, Z: 1.0, W: 1.0},
				Roughness: 0.10,
				Metallic:  0.12,
				Emissive:  math3d.Vec3{X: 0.45, Y: 2.15, Z: 2.60},
			},
			manaAccent: scenemodel.Material{
				Name:      "manaforge_ley_rune",
				BaseColor: math3d.Vec4{X: 0.62, Y: 0.44, Z: 1.0, W: 1.0},
				Roughness: 0.14,
				Metallic:  0.10,
				Emissive:  math3d.Vec3{X: 1.35, Y: 0.75, Z: 2.40},
			},
		}
	default: // arcane
		return mmfgPalette{
			stone: scenemodel.Material{
				Name:      "manaforge_basalt",
				BaseColor: math3d.Vec4{X: 0.19, Y: 0.19, Z: 0.22, W: 1.0},
				Roughness: 0.80,
				Metallic:  0.05,
			},
			stoneTrim: scenemodel.Material{
				Name:      "manaforge_carved_stone",
				BaseColor: math3d.Vec4{X: 0.32, Y: 0.31, Z: 0.36, W: 1.0},
				Roughness: 0.68,
				Metallic:  0.08,
			},
			bronze: scenemodel.Material{
				Name:      "manaforge_gilded_bronze",
				BaseColor: math3d.Vec4{X: 0.78, Y: 0.58, Z: 0.25, W: 1.0},
				Roughness: 0.28,
				Metallic:  0.92,
			},
			iron: scenemodel.Material{
				Name:      "manaforge_forged_iron",
				BaseColor: math3d.Vec4{X: 0.21, Y: 0.22, Z: 0.25, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.86,
			},
			leather: scenemodel.Material{
				Name:      "manaforge_leather_wrap",
				BaseColor: math3d.Vec4{X: 0.29, Y: 0.18, Z: 0.12, W: 1.0},
				Roughness: 0.78,
				Metallic:  0.04,
			},
			manaCore: scenemodel.Material{
				Name:      "manaforge_mana_cyan",
				BaseColor: math3d.Vec4{X: 0.20, Y: 0.84, Z: 0.98, W: 1.0},
				Roughness: 0.12,
				Metallic:  0.08,
				Emissive:  math3d.Vec3{X: 0.38, Y: 1.95, Z: 2.50},
			},
			manaAccent: scenemodel.Material{
				Name:      "manaforge_mana_violet",
				BaseColor: math3d.Vec4{X: 0.68, Y: 0.28, Z: 0.98, W: 1.0},
				Roughness: 0.15,
				Metallic:  0.10,
				Emissive:  math3d.Vec3{X: 1.65, Y: 0.52, Z: 2.45},
			},
		}
	}
}

type mmfgBuilder struct {
	stone      *mmfgSubmesh
	stoneTrim  *mmfgSubmesh
	bronze     *mmfgSubmesh
	iron       *mmfgSubmesh
	leather    *mmfgSubmesh
	manaCore   *mmfgSubmesh
	manaAccent *mmfgSubmesh
	rng        *rand.Rand
}

func mmfgNewBuilder(seed int64) *mmfgBuilder {
	return &mmfgBuilder{
		stone:      &mmfgSubmesh{},
		stoneTrim:  &mmfgSubmesh{},
		bronze:     &mmfgSubmesh{},
		iron:       &mmfgSubmesh{},
		leather:    &mmfgSubmesh{},
		manaCore:   &mmfgSubmesh{},
		manaAccent: &mmfgSubmesh{},
		rng:        rand.New(rand.NewSource(seed)),
	}
}

func mmfgBuildScene(opts mmfgOptions) (*scenemodel.Built, mmfgReport, error) {
	cfg := mmfgResolveOptions(opts)
	b := mmfgNewBuilder(cfg.seed)

	// Build each style in a canonical unit frame:
	// width = 2.6m, depth = 2.6m, height = 3.0m, then scale cleanly to target dimensions.
	const (
		canonW = 2.6
		canonD = 2.6
		canonH = 3.0
	)

	switch cfg.style {
	case "arcane":
		b.buildArcane(canonW, canonD, canonH)
	case "dwarven":
		b.buildDwarven(canonW, canonD, canonH)
	case "crystal":
		b.buildCrystal(canonW, canonD, canonH)
	default:
		return nil, mmfgReport{}, fmt.Errorf("gen mesh manaforge: unsupported style %q", cfg.style)
	}

	pal := mmfgMaterialsForStyle(cfg.style)
	type mmfgGroup struct {
		mesh *mmfgSubmesh
		mat  scenemodel.Material
	}
	groups := []mmfgGroup{
		{b.stone, pal.stone},
		{b.stoneTrim, pal.stoneTrim},
		{b.bronze, pal.bronze},
		{b.iron, pal.iron},
		{b.leather, pal.leather},
		{b.manaCore, pal.manaCore},
		{b.manaAccent, pal.manaAccent},
	}

	// Measure canonical bounds and scale to requested width/depth/height while keeping normals unit-length.
	sx := cfg.width / canonW
	sy := cfg.height / canonH
	sz := cfg.depth / canonD
	invSX := 1.0 / sx
	invSY := 1.0 / sy
	invSZ := 1.0 / sz

	minY := math.Inf(1)
	for _, g := range groups {
		for i := range g.mesh.positions {
			p := g.mesh.positions[i]
			p.X = float32(float64(p.X) * sx)
			p.Y = float32(float64(p.Y) * sy)
			p.Z = float32(float64(p.Z) * sz)
			g.mesh.positions[i] = p
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}

			n := g.mesh.normals[i]
			nv := mmfgVec3{
				x: float64(n.X) * invSX,
				y: float64(n.Y) * invSY,
				z: float64(n.Z) * invSZ,
			}.norm()
			g.mesh.normals[i] = math3d.Vec3{X: float32(nv.x), Y: float32(nv.y), Z: float32(nv.z)}
		}
	}

	// Ground cleanly on y = 0.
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
				Indices:   authorwinding.WithArea(g.mesh.positions, g.mesh.indices),
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   g.mat,
		})
		matNames = append(matNames, g.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("manaforge")
	if err := root.AddChild(node); err != nil {
		return nil, mmfgReport{}, fmt.Errorf("gen mesh manaforge: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"manaforge": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "manaforge",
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

	rep := mmfgReport{
		Style:     cfg.style,
		Width:     cfg.width,
		Depth:     cfg.depth,
		Height:    cfg.height,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mmfgCleanVec3(bMin),
		BoundsMax: mmfgCleanVec3(bMax),
	}
	return built, rep, nil
}

func mmfgWriteGLB(outPath string, opts mmfgOptions) (mmfgReport, error) {
	built, rep, err := mmfgBuildScene(opts)
	if err != nil {
		return mmfgReport{}, err
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mmfgReport{}, fmt.Errorf("gen mesh manaforge: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mmfgReport{}, fmt.Errorf("gen mesh manaforge: mkdir: %w", err)
	}
	if err := mmfgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mmfgReport{}, fmt.Errorf("gen mesh manaforge: write %s: %w", outPath, err)
	}
	rep.Output = outPath
	return rep, nil
}

func mmfgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshmanaforge-*.tmp")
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

func mmfgCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-6 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e5) / 1e5
		}
	}
	return v
}

// ============================================================================
// Style 1: Arcane — Grand Circular Magitech Mana Forge
// ============================================================================

func (b *mmfgBuilder) buildArcane(w, d, h float64) {
	rad := math.Min(w, d) * 0.48
	angOff := math.Pi / 8.0

	// 1. Carved 3-tier octagonal stone plinth with buttresses and rune panels.
	b.stone.addPrism(mmfgVec3{0, 0, 0}, mmfgVec3{0, 0.14, 0}, rad*1.02, rad*0.97, 8, angOff, true, true)
	b.stoneTrim.addPrism(mmfgVec3{0, 0.14, 0}, mmfgVec3{0, 0.22, 0}, rad*0.93, rad*0.90, 8, angOff, true, true)
	b.stone.addPrism(mmfgVec3{0, 0.22, 0}, mmfgVec3{0, 0.72, 0}, rad*0.86, rad*0.78, 8, angOff, true, true)
	b.stoneTrim.addPrism(mmfgVec3{0, 0.72, 0}, mmfgVec3{0, 0.84, 0}, rad*0.84, rad*0.88, 8, angOff, true, true)

	// Gilded bronze base band and upper plinth collar.
	b.bronze.addTorus(mmfgVec3{0, 0.22, 0}, mmfgVec3{0, 1, 0}, rad*0.90, 0.022, 32, 10)
	b.bronze.addTorus(mmfgVec3{0, 0.82, 0}, mmfgVec3{0, 1, 0}, rad*0.85, 0.026, 32, 10)

	// 8 octagonal corner buttress piers and glowing violet rune inlay panels on each face.
	for i := 0; i < 8; i++ {
		ang := angOff + float64(i)*math.Pi/4.0
		dir := mmfgVec3{math.Cos(ang), 0, math.Sin(ang)}
		tang := mmfgVec3{-math.Sin(ang), 0, math.Cos(ang)}
		up := mmfgVec3{0, 1, 0}

		// Corner buttress pier.
		pierPos := dir.scale(rad * 0.85).add(mmfgVec3{0, 0.46, 0})
		b.stoneTrim.addOrientedBox(pierPos, dir, up, tang, mmfgVec3{0.09, 0.34, 0.075})
		// Bronze rivet cap on each pier.
		b.bronze.addOrientedBox(dir.scale(rad*0.91).add(mmfgVec3{0, 0.77, 0}), dir, up, tang, mmfgVec3{0.04, 0.045, 0.085})

		// Floor ley-channel strips radiating along the bottom step.
		b.bronze.addOrientedBox(dir.scale(rad*0.95).add(mmfgVec3{0, 0.145, 0}), dir, up, tang, mmfgVec3{0.10, 0.015, 0.032})

		// Mid-face glowing violet rune inlay panel (between corners).
		faceAng := ang + math.Pi/8.0
		fDir := mmfgVec3{math.Cos(faceAng), 0, math.Sin(faceAng)}
		fTang := mmfgVec3{-math.Sin(faceAng), 0, math.Cos(faceAng)}
		// Recessed bronze rune frame + glowing violet glyph bars.
		b.bronze.addOrientedBox(fDir.scale(rad*0.77).add(mmfgVec3{0, 0.47, 0}), fDir, up, fTang, mmfgVec3{0.025, 0.16, 0.16})
		b.manaAccent.addOrientedBox(fDir.scale(rad*0.785).add(mmfgVec3{0, 0.47, 0}), fDir, up, fTang, mmfgVec3{0.018, 0.12, 0.024})
		b.manaAccent.addOrientedBox(fDir.scale(rad*0.785).add(mmfgVec3{0, 0.51, 0}), fDir, up, fTang, mmfgVec3{0.018, 0.022, 0.11})
		b.manaAccent.addOrientedBox(fDir.scale(rad*0.785).add(mmfgVec3{0, 0.42, 0}), fDir, up, fTang, mmfgVec3{0.018, 0.020, 0.08})
	}

	// 2. Glowing Violet/Cyan Liquid Mana Crucible Basin.
	basinY0 := 0.84
	basinY1 := 1.24
	basinR := rad * 0.72
	// Outer carved crucible bowl wall (ring of stone + bronze bands).
	b.stone.addPrism(mmfgVec3{0, basinY0, 0}, mmfgVec3{0, basinY1, 0}, basinR*0.86, basinR*1.04, 16, 0, true, false)
	// Thick gilded bronze rim torus enclosing the liquid mana pool.
	b.bronze.addTorus(mmfgVec3{0, basinY1, 0}, mmfgVec3{0, 1, 0}, basinR*0.98, 0.068, 32, 12)
	b.iron.addTorus(mmfgVec3{0, basinY0 + 0.18, 0}, mmfgVec3{0, 1, 0}, basinR*0.93, 0.032, 32, 10)

	// 8 riveted iron/bronze crucible clamp brackets around the basin.
	for i := 0; i < 8; i++ {
		ang := float64(i) * math.Pi / 4.0
		dir := mmfgVec3{math.Cos(ang), 0, math.Sin(ang)}
		tang := mmfgVec3{-math.Sin(ang), 0, math.Cos(ang)}
		up := mmfgVec3{0, 1, 0}
		b.iron.addOrientedBox(dir.scale(basinR*0.97).add(mmfgVec3{0, (basinY0 + basinY1) * 0.5, 0}), dir, up, tang, mmfgVec3{0.045, 0.19, 0.045})
		b.bronze.addSphere(dir.scale(basinR*1.02).add(mmfgVec3{0, basinY1 - 0.06, 0}), 0.028, 0.028, 0.028, 6, 8)
	}

	// Undulating glowing liquid mana pool surface inside the crucible.
	poolY := basinY1 - 0.04
	b.manaCore.addCylinder(mmfgVec3{0, poolY - 0.08, 0}, mmfgVec3{0, poolY, 0}, basinR*0.88, basinR*0.91, 24, false, true)
	// Concentric violet energy ripple rings on the liquid surface.
	b.manaAccent.addTorus(mmfgVec3{0, poolY + 0.012, 0}, mmfgVec3{0, 1, 0}, basinR*0.64, 0.018, 28, 8)
	b.manaCore.addTorus(mmfgVec3{0, poolY + 0.022, 0}, mmfgVec3{0, 1, 0}, basinR*0.36, 0.022, 24, 8)
	b.manaAccent.addSphere(mmfgVec3{0, poolY + 0.01, 0}, basinR*0.16, 0.05, basinR*0.16, 8, 12)

	// 3. Four Curved Gilded Bronze Collector Arcs converging on the hovering crystal core.
	coreY := h * 0.69
	for i := 0; i < 4; i++ {
		ang := math.Pi/4.0 + float64(i)*math.Pi/2.0
		dir := mmfgVec3{math.Cos(ang), 0, math.Sin(ang)}
		tang := mmfgVec3{-math.Sin(ang), 0, math.Cos(ang)}
		up := mmfgVec3{0, 1, 0}

		// Iron anchor socket on plinth corner.
		socketPos := dir.scale(rad * 0.80).add(mmfgVec3{0, 0.88, 0})
		b.iron.addOrientedBox(socketPos, dir, up, tang, mmfgVec3{0.11, 0.08, 0.10})

		const arcSteps = 18
		pts := make([]mmfgVec3, arcSteps)
		radii := make([]float64, arcSteps)
		innerPts := make([]mmfgVec3, arcSteps)
		innerRadii := make([]float64, arcSteps)

		for s := 0; s < arcSteps; s++ {
			t := float64(s) / float64(arcSteps-1)
			// Sweep outward first, climb high, then arch inward toward the hovering core.
			rProfile := rad*0.80*(1.0-0.66*t*t) + 0.24*math.Sin(t*math.Pi)
			yProfile := 0.88 + (coreY+0.42-0.88)*math.Sin(t*math.Pi*0.62)
			if t > 0.75 {
				// Hook slightly downward toward the core tip.
				tipT := (t - 0.75) / 0.25
				yProfile -= 0.18 * tipT * tipT
			}
			pts[s] = dir.scale(rProfile).add(mmfgVec3{0, yProfile, 0})
			radii[s] = 0.072*(1.0-0.48*t) + 0.012*math.Sin(t*math.Pi*3.0)

			// Inner glowing mana conduit running along the underside of each arc.
			innerPts[s] = dir.scale(rProfile - radii[s]*0.95).add(mmfgVec3{0, yProfile - 0.015, 0})
			innerRadii[s] = 0.020 * (1.0 - 0.35*t)
		}
		b.bronze.addTube(pts, radii, 10, true, true)
		b.manaAccent.addTube(innerPts, innerRadii, 8, true, true)

		// Segmented iron reinforcement collars along each collector arc.
		for _, idx := range []int{4, 9, 14} {
			p := pts[idx]
			tDir := pts[idx+1].sub(pts[idx-1]).norm()
			b.iron.addTorus(p, tDir, radii[idx]*1.18, 0.018, 12, 6)
		}

		// Tapered glowing emitter crystal tip at the end of each arc.
		tipBase := pts[arcSteps-1]
		tipDir := mmfgVec3{0, coreY, 0}.sub(tipBase).norm()
		b.bronze.addCylinder(tipBase, tipBase.add(tipDir.scale(0.12)), 0.044, 0.022, 8, true, true)
		b.manaCore.addCrystal(tipBase.add(tipDir.scale(0.16)), tipDir, 0.028, 0.08, 0.45, 6, 0)
	}

	// 4. Hovering Faceted Mana Crystal Core + Tilted Gimbal Rings + Orbiting Shards.
	coreYaw := b.rng.Float64() * math.Pi / 3.0
	b.manaCore.addCrystal(mmfgVec3{0, coreY, 0}, mmfgVec3{0, 1, 0}, 0.21, 0.44, 0.36, 6, coreYaw)
	// Gilded bronze equatorial band around the floating crystal (slightly detached).
	ringAxis1 := mmfgVec3{0.28, 0.94, 0.18}.norm()
	ringAxis2 := mmfgVec3{-0.32, 0.91, 0.26}.norm()
	b.bronze.addTorus(mmfgVec3{0, coreY, 0}, ringAxis1, 0.38, 0.020, 32, 8)
	b.bronze.addTorus(mmfgVec3{0, coreY, 0}, ringAxis2, 0.47, 0.016, 36, 8)

	// 4 smaller orbiting faceted crystal shards around the core.
	for i := 0; i < 4; i++ {
		ang := coreYaw + float64(i)*math.Pi/2.0 + 0.35
		orbitR := 0.36 + 0.04*b.rng.Float64()
		yOff := (b.rng.Float64() - 0.5) * 0.22
		shardPos := mmfgVec3{math.Cos(ang) * orbitR, coreY + yOff, math.Sin(ang) * orbitR}
		shardAxis := mmfgVec3{math.Cos(ang) * 0.18, 1.0, math.Sin(ang) * 0.18}.norm()
		b.manaAccent.addCrystal(shardPos, shardAxis, 0.042, 0.12, 0.40, 6, ang)
	}

	// 5. Rune-Etched Exhaust Chimney rising at the rear (-Z).
	chimZ := -rad * 0.86
	chimBaseY := 0.20
	chimTopY := h * 0.99
	// Stepped basalt chimney stack.
	b.stone.addPrism(mmfgVec3{0, chimBaseY, chimZ}, mmfgVec3{0, 1.05, chimZ}, 0.34, 0.27, 8, angOff, true, true)
	b.stone.addPrism(mmfgVec3{0, 1.05, chimZ}, mmfgVec3{0, chimTopY - 0.22, chimZ}, 0.26, 0.20, 8, angOff, true, true)
	// Flared stone & bronze crown cap.
	b.stoneTrim.addPrism(mmfgVec3{0, chimTopY - 0.22, chimZ}, mmfgVec3{0, chimTopY - 0.06, chimZ}, 0.22, 0.30, 8, angOff, true, true)
	b.bronze.addTorus(mmfgVec3{0, chimTopY - 0.06, chimZ}, mmfgVec3{0, 1, 0}, 0.27, 0.028, 24, 8)
	// Dark inner vent cap + subtle glowing exhaust aura.
	b.iron.addCylinder(mmfgVec3{0, chimTopY - 0.08, chimZ}, mmfgVec3{0, chimTopY - 0.03, chimZ}, 0.17, 0.17, 12, false, true)
	b.manaAccent.addCylinder(mmfgVec3{0, chimTopY - 0.03, chimZ}, mmfgVec3{0, chimTopY, chimZ}, 0.11, 0.09, 12, false, true)

	// Iron reinforcement hoops and vertical glowing rune vent slots on the chimney.
	for _, hy := range []float64{1.05, 1.65, 2.25} {
		rAtY := 0.26 - 0.06*((hy-1.05)/(chimTopY-0.22-1.05))
		if rAtY < 0.20 {
			rAtY = 0.20
		}
		b.iron.addTorus(mmfgVec3{0, hy, chimZ}, mmfgVec3{0, 1, 0}, rAtY+0.015, 0.022, 20, 8)
	}
	for i := 0; i < 4; i++ {
		ang := float64(i) * math.Pi / 2.0
		dir := mmfgVec3{math.Cos(ang), 0, math.Sin(ang)}
		tang := mmfgVec3{-math.Sin(ang), 0, math.Cos(ang)}
		up := mmfgVec3{0, 1, 0}
		b.manaAccent.addOrientedBox(
			mmfgVec3{0, 1.85, chimZ}.add(dir.scale(0.225)),
			dir, up, tang,
			mmfgVec3{0.018, 0.42, 0.024},
		)
	}

	// 6. Side Enchanting Tongs & Tool Rack on +X side of the plinth.
	rackX := rad * 0.94
	// Forged iron upright rack frame anchored to plinth step.
	b.iron.addCylinder(mmfgVec3{rackX, 0.14, -0.22}, mmfgVec3{rackX, 0.86, -0.22}, 0.022, 0.020, 8, true, true)
	b.iron.addCylinder(mmfgVec3{rackX, 0.14, 0.22}, mmfgVec3{rackX, 0.86, 0.22}, 0.022, 0.020, 8, true, true)
	b.iron.addCylinder(mmfgVec3{rackX, 0.78, -0.26}, mmfgVec3{rackX, 0.78, 0.26}, 0.020, 0.020, 8, true, true)
	b.iron.addCylinder(mmfgVec3{rackX, 0.42, -0.24}, mmfgVec3{rackX, 0.42, 0.24}, 0.018, 0.018, 8, true, true)

	// Crossed enchanting tongs hanging from the rack bar.
	tongX := rackX + 0.045
	// Two crossed tongs arms pivoting at (tongX, 0.62, -0.04).
	b.iron.addCylinder(mmfgVec3{tongX, 0.30, -0.14}, mmfgVec3{tongX, 0.76, 0.04}, 0.014, 0.012, 8, true, true)
	b.iron.addCylinder(mmfgVec3{tongX + 0.015, 0.30, 0.06}, mmfgVec3{tongX + 0.015, 0.76, -0.12}, 0.014, 0.012, 8, true, true)
	// Leather-wrapped handles on lower half of tongs.
	b.leather.addCylinder(mmfgVec3{tongX, 0.30, -0.14}, mmfgVec3{tongX, 0.46, -0.077}, 0.020, 0.019, 8, true, true)
	b.leather.addCylinder(mmfgVec3{tongX + 0.015, 0.30, 0.06}, mmfgVec3{tongX + 0.015, 0.46, -0.003}, 0.020, 0.019, 8, true, true)
	// Bronze pivot rivet.
	b.bronze.addSphere(mmfgVec3{tongX + 0.008, 0.60, -0.04}, 0.022, 0.022, 0.022, 6, 8)
	// Small rune-etching hammer hanging beside the tongs.
	b.leather.addCylinder(mmfgVec3{tongX, 0.36, 0.14}, mmfgVec3{tongX, 0.74, 0.14}, 0.016, 0.015, 8, true, true)
	b.iron.addBox(mmfgVec3{tongX, 0.73, 0.14}, mmfgVec3{0.032, 0.036, 0.085})
	b.manaCore.addBox(mmfgVec3{tongX + 0.032, 0.73, 0.14}, mmfgVec3{0.008, 0.018, 0.042})
}

// ============================================================================
// Style 2: Dwarven — Monumental Dwarven Runeforge Anvil Hearth
// ============================================================================

func (b *mmfgBuilder) buildDwarven(w, d, h float64) {
	halfW := w * 0.48
	halfD := d * 0.48

	// 1. Geometric stepped basalt masonry platform.
	b.stone.addBox(mmfgVec3{0, 0.09, 0}, mmfgVec3{halfW, 0.09, halfD})
	b.stoneTrim.addBox(mmfgVec3{0, 0.21, 0}, mmfgVec3{halfW * 0.94, 0.04, halfD * 0.94})
	// Corner keystone pilasters on the platform.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			b.stoneTrim.addBox(mmfgVec3{sx * halfW * 0.92, 0.14, sz * halfD * 0.92}, mmfgVec3{0.12, 0.14, 0.12})
			b.bronze.addBox(mmfgVec3{sx * halfW * 0.92, 0.29, sz * halfD * 0.92}, mmfgVec3{0.09, 0.018, 0.09})
		}
	}
	// Front dwarven geometric chevron trim strip.
	b.bronze.addBox(mmfgVec3{0, 0.21, halfD * 0.95}, mmfgVec3{halfW * 0.74, 0.022, 0.025})

	// 2. Monumental Stepped Dwarven Basalt Hearth & Chimney Breast (rear -Z half).
	hearthZ := -halfD * 0.42
	hearthW := halfW * 0.86
	hearthD := halfD * 0.48

	// Lower hearth body flanking the firebox.
	b.stone.addBox(mmfgVec3{0, 0.46, hearthZ}, mmfgVec3{hearthW, 0.24, hearthD})
	// Left & right monumental hearth piers framing the furnace mouth.
	pierX := hearthW * 0.66
	b.stone.addBox(mmfgVec3{-pierX, 1.16, hearthZ}, mmfgVec3{hearthW * 0.34, 0.56, hearthD})
	b.stone.addBox(mmfgVec3{pierX, 1.16, hearthZ}, mmfgVec3{hearthW * 0.34, 0.56, hearthD})
	// Rear firebox backwall.
	b.stone.addBox(mmfgVec3{0, 1.16, hearthZ - hearthD*0.72}, mmfgVec3{hearthW * 0.45, 0.56, hearthD * 0.28})

	// Glowing amber rune channels inlaid on front faces of both hearth piers.
	pierFrontZ := hearthZ + hearthD
	for _, sx := range []float64{-1, 1} {
		px := sx * pierX
		b.bronze.addBox(mmfgVec3{px, 1.16, pierFrontZ + 0.018}, mmfgVec3{0.16, 0.40, 0.022})
		b.manaCore.addBox(mmfgVec3{px, 1.16, pierFrontZ + 0.032}, mmfgVec3{0.032, 0.30, 0.016})
		b.manaCore.addBox(mmfgVec3{px, 1.32, pierFrontZ + 0.032}, mmfgVec3{0.11, 0.028, 0.016})
		b.manaCore.addBox(mmfgVec3{px, 1.00, pierFrontZ + 0.032}, mmfgVec3{0.11, 0.028, 0.016})
	}

	// Heavy stepped keystone lintel & angled dwarven chimney hood rising to h.
	b.stoneTrim.addBox(mmfgVec3{0, 1.78, hearthZ + 0.04}, mmfgVec3{hearthW * 1.04, 0.14, hearthD * 1.08})
	b.bronze.addBox(mmfgVec3{0, 1.78, pierFrontZ + 0.06}, mmfgVec3{hearthW * 0.94, 0.045, 0.025})
	// Central dwarven bronze crest diamond above the firebox.
	b.bronze.addOrientedBox(
		mmfgVec3{0, 1.78, pierFrontZ + 0.08},
		mmfgVec3{0.707, 0.707, 0},
		mmfgVec3{-0.707, 0.707, 0},
		mmfgVec3{0, 0, 1},
		mmfgVec3{0.11, 0.11, 0.03},
	)
	b.manaAccent.addSphere(mmfgVec3{0, 1.78, pierFrontZ + 0.10}, 0.042, 0.042, 0.026, 6, 8)

	// Stepped pyramidal basalt chimney tiers.
	b.stone.addBox(mmfgVec3{0, 2.12, hearthZ - 0.04}, mmfgVec3{hearthW * 0.78, 0.22, hearthD * 0.88})
	b.stoneTrim.addBox(mmfgVec3{0, 2.46, hearthZ - 0.06}, mmfgVec3{hearthW * 0.56, 0.18, hearthD * 0.72})
	b.stone.addBox(mmfgVec3{0, 2.76, hearthZ - 0.08}, mmfgVec3{hearthW * 0.42, 0.16, hearthD * 0.60})
	b.stoneTrim.addBox(mmfgVec3{0, h - 0.06, hearthZ - 0.08}, mmfgVec3{hearthW * 0.48, 0.06, hearthD * 0.66})
	// Iron chimney bands.
	b.iron.addBox(mmfgVec3{0, 2.32, hearthZ - 0.05}, mmfgVec3{hearthW * 0.80, 0.035, hearthD * 0.90})
	b.iron.addBox(mmfgVec3{0, 2.62, hearthZ - 0.07}, mmfgVec3{hearthW * 0.58, 0.035, hearthD * 0.74})

	// 3. Glowing Magma/Amber Furnace Firebox & Forged Iron Grate.
	fireW := hearthW * 0.42
	fireY := 0.76
	// Undulating molten magma & ember coal bed.
	b.manaCore.addBox(mmfgVec3{0, fireY, hearthZ + 0.04}, mmfgVec3{fireW, 0.10, hearthD * 0.62})
	b.manaAccent.addSphere(mmfgVec3{0, fireY + 0.08, hearthZ + 0.06}, fireW*0.62, 0.14, hearthD*0.42, 8, 12)
	// Seeded glowing coal mounds.
	for i := 0; i < 6; i++ {
		cx := (b.rng.Float64()*2 - 1) * fireW * 0.72
		cz := hearthZ + 0.02 + (b.rng.Float64()*2-1)*hearthD*0.35
		cr := 0.07 + 0.05*b.rng.Float64()
		if i%2 == 0 {
			b.manaCore.addSphere(mmfgVec3{cx, fireY + 0.09, cz}, cr, cr*0.7, cr, 6, 8)
		} else {
			b.manaAccent.addSphere(mmfgVec3{cx, fireY + 0.10, cz}, cr*0.85, cr*0.65, cr*0.85, 6, 8)
		}
	}
	// Heavy forged iron furnace grate across the firebox opening.
	grateZ := pierFrontZ - 0.03
	b.iron.addBox(mmfgVec3{0, 0.72, grateZ}, mmfgVec3{fireW + 0.05, 0.035, 0.035})
	b.iron.addBox(mmfgVec3{0, 1.56, grateZ}, mmfgVec3{fireW + 0.05, 0.035, 0.035})
	b.iron.addBox(mmfgVec3{0, 1.14, grateZ}, mmfgVec3{fireW + 0.04, 0.026, 0.028})
	const numBars = 7
	for i := 0; i < numBars; i++ {
		frac := float64(i)/float64(numBars-1)*2.0 - 1.0
		bx := frac * (fireW - 0.04)
		b.iron.addCylinder(mmfgVec3{bx, 0.72, grateZ}, mmfgVec3{bx, 1.56, grateZ}, 0.020, 0.020, 8, true, true)
	}

	// 4. Massive Rune-Inlaid Steel Anvil on Iron-Banded Stump (front-center-left).
	anvilX := -0.18
	anvilZ := halfD * 0.42
	stumpTopY := 0.84
	// Heavy octagonal hardwood stump bound with 3 forged iron hoops.
	b.leather.addPrism(mmfgVec3{anvilX, 0.25, anvilZ}, mmfgVec3{anvilX, stumpTopY, anvilZ}, 0.34, 0.30, 8, math.Pi/8.0, true, true)
	for _, hy := range []float64{0.36, 0.56, 0.76} {
		b.iron.addTorus(mmfgVec3{anvilX, hy, anvilZ}, mmfgVec3{0, 1, 0}, 0.32, 0.022, 20, 8)
	}
	// Forged iron anvil feet & bolted base plate.
	b.iron.addBox(mmfgVec3{anvilX, stumpTopY + 0.04, anvilZ}, mmfgVec3{0.26, 0.04, 0.17})
	// Waisted anvil body.
	b.iron.addBox(mmfgVec3{anvilX, stumpTopY + 0.17, anvilZ}, mmfgVec3{0.18, 0.10, 0.12})
	// Massive wide anvil face & heel.
	faceY := stumpTopY + 0.32
	b.iron.addBox(mmfgVec3{anvilX - 0.02, faceY, anvilZ}, mmfgVec3{0.34, 0.085, 0.155})
	// Tapered conical steel horn pointing +X.
	b.iron.addCylinder(
		mmfgVec3{anvilX + 0.30, faceY + 0.01, anvilZ},
		mmfgVec3{anvilX + 0.62, faceY + 0.03, anvilZ},
		0.105, 0.022, 12, true, true,
	)
	// Stepped heel tail pointing -X.
	b.iron.addBox(mmfgVec3{anvilX - 0.40, faceY + 0.02, anvilZ}, mmfgVec3{0.11, 0.055, 0.11})

	// Glowing amber rune inlays along both flanks of the steel anvil.
	for _, sz := range []float64{-1, 1} {
		b.manaCore.addBox(mmfgVec3{anvilX - 0.04, faceY, anvilZ + sz*0.158}, mmfgVec3{0.20, 0.020, 0.010})
		b.manaCore.addBox(mmfgVec3{anvilX - 0.04, stumpTopY + 0.17, anvilZ + sz*0.124}, mmfgVec3{0.022, 0.065, 0.010})
	}
	// Glowing red-hot forged ingot billet + smithing hammer resting atop the anvil face.
	b.manaAccent.addOrientedBox(
		mmfgVec3{anvilX + 0.06, faceY + 0.105, anvilZ + 0.02},
		mmfgVec3{0.94, 0, 0.34},
		mmfgVec3{0, 1, 0},
		mmfgVec3{-0.34, 0, 0.94},
		mmfgVec3{0.12, 0.022, 0.036},
	)
	// Smithing hammer handle + iron head resting on the anvil heel.
	b.leather.addCylinder(
		mmfgVec3{anvilX - 0.24, faceY + 0.10, anvilZ - 0.18},
		mmfgVec3{anvilX - 0.16, faceY + 0.10, anvilZ + 0.16},
		0.018, 0.018, 8, true, true,
	)
	b.iron.addBox(mmfgVec3{anvilX - 0.16, faceY + 0.125, anvilZ + 0.12}, mmfgVec3{0.075, 0.042, 0.042})

	// 5. Twin Mechanical Leather Bellows flanking the hearth (left & right).
	for _, side := range []float64{-1, 1} {
		bx := side * (hearthW + 0.18)
		bz := hearthZ + 0.16
		// Timber/iron support trestle.
		b.iron.addCylinder(mmfgVec3{bx, 0.25, bz - 0.14}, mmfgVec3{bx, 0.88, bz - 0.14}, 0.028, 0.024, 8, true, true)
		b.iron.addCylinder(mmfgVec3{bx, 0.25, bz + 0.14}, mmfgVec3{bx, 0.88, bz + 0.14}, 0.028, 0.024, 8, true, true)
		// Stacked pleated oiled-leather accordion chambers.
		for p := 0; p < 4; p++ {
			py := 0.78 + float64(p)*0.095
			rx := 0.21 - float64(p)*0.012
			rz := 0.26 - float64(p)*0.014
			b.leather.addBox(mmfgVec3{bx, py, bz}, mmfgVec3{rx, 0.038, rz})
			b.iron.addBox(mmfgVec3{bx, py + 0.046, bz}, mmfgVec3{rx + 0.015, 0.010, rz + 0.015})
		}
		// Top & bottom iron-strapped bellows boards.
		b.iron.addBox(mmfgVec3{bx, 0.72, bz}, mmfgVec3{0.23, 0.022, 0.28})
		b.iron.addBox(mmfgVec3{bx, 1.18, bz}, mmfgVec3{0.20, 0.024, 0.25})
		// Bronze tuyere nozzle feeding into the hearth firebox.
		b.bronze.addCylinder(
			mmfgVec3{bx - side*0.16, 0.94, bz},
			mmfgVec3{side * hearthW * 0.85, 0.88, hearthZ + 0.05},
			0.055, 0.036, 10, true, true,
		)
		// Mechanical counterweight lever arm & linkage rod.
		b.iron.addCylinder(mmfgVec3{bx, 1.18, bz}, mmfgVec3{bx, 1.56, bz}, 0.018, 0.018, 8, true, true)
		b.iron.addCylinder(mmfgVec3{bx - side*0.26, 1.62, bz}, mmfgVec3{bx + side*0.20, 1.48, bz}, 0.022, 0.022, 8, true, true)
		b.bronze.addSphere(mmfgVec3{bx + side*0.20, 1.48, bz}, 0.055, 0.055, 0.055, 6, 8)
	}

	// 6. Weapon Quenching Trough (front-right).
	tx := halfW * 0.62
	tz := halfD * 0.48
	tBaseY := 0.25
	// Stone & iron-banded rectangular quenching trough walls.
	b.stoneTrim.addBox(mmfgVec3{tx, tBaseY + 0.24, tz - 0.26}, mmfgVec3{0.34, 0.24, 0.045})
	b.stoneTrim.addBox(mmfgVec3{tx, tBaseY + 0.24, tz + 0.26}, mmfgVec3{0.34, 0.24, 0.045})
	b.stoneTrim.addBox(mmfgVec3{tx - 0.30, tBaseY + 0.24, tz}, mmfgVec3{0.045, 0.24, 0.26})
	b.stoneTrim.addBox(mmfgVec3{tx + 0.30, tBaseY + 0.24, tz}, mmfgVec3{0.045, 0.24, 0.26})
	b.stone.addBox(mmfgVec3{tx, tBaseY + 0.04, tz}, mmfgVec3{0.32, 0.04, 0.26})
	// Iron reinforcement bands around the trough.
	b.iron.addBox(mmfgVec3{tx, tBaseY + 0.14, tz}, mmfgVec3{0.355, 0.022, 0.315})
	b.iron.addBox(mmfgVec3{tx, tBaseY + 0.38, tz}, mmfgVec3{0.355, 0.022, 0.315})
	// Steaming quenched cooling liquid surface (subtle warm reflection).
	b.manaCore.addBox(mmfgVec3{tx, tBaseY + 0.40, tz}, mmfgVec3{0.25, 0.022, 0.21})

	// Partially submerged forged greatsword blade leaning across the trough rim.
	bladeStart := mmfgVec3{tx - 0.14, tBaseY + 0.28, tz - 0.06}
	bladeEnd := mmfgVec3{tx + 0.26, tBaseY + 0.88, tz + 0.16}
	bladeDir := bladeEnd.sub(bladeStart).norm()
	bU, bV := mmfgOrthoBasis(bladeDir)
	bladeMid := bladeStart.add(bladeEnd).scale(0.5)
	bladeHalfLen := bladeEnd.sub(bladeStart).len() * 0.5
	b.iron.addOrientedBox(bladeMid, bladeDir, bU, bV, mmfgVec3{bladeHalfLen, 0.036, 0.010})
	// Crossguard + leather hilt + bronze pommel.
	guardPos := bladeEnd.sub(bladeDir.scale(0.18))
	b.bronze.addOrientedBox(guardPos, bU, bladeDir, bV, mmfgVec3{0.12, 0.018, 0.020})
	b.leather.addCylinder(guardPos, bladeEnd.add(bladeDir.scale(0.06)), 0.018, 0.016, 8, true, true)
	b.bronze.addSphere(bladeEnd.add(bladeDir.scale(0.08)), 0.030, 0.030, 0.030, 6, 8)
}

// ============================================================================
// Style 3: Crystal — Elven Crystalline Ley-Line Mana Conduit Forge
// ============================================================================

func (b *mmfgBuilder) buildCrystal(w, d, h float64) {
	rad := math.Min(w, d) * 0.48

	// 1. Graceful stepped circular alabaster & gold ley-line dais.
	b.stone.addCylinder(mmfgVec3{0, 0, 0}, mmfgVec3{0, 0.12, 0}, rad*1.04, rad*0.99, 32, true, true)
	b.stoneTrim.addCylinder(mmfgVec3{0, 0.12, 0}, mmfgVec3{0, 0.24, 0}, rad*0.90, rad*0.86, 32, true, true)
	b.stone.addCylinder(mmfgVec3{0, 0.24, 0}, mmfgVec3{0, 0.40, 0}, rad*0.76, rad*0.72, 32, true, true)

	// Elven gold step inlays and glowing floor ley-line sigil rings.
	b.bronze.addTorus(mmfgVec3{0, 0.12, 0}, mmfgVec3{0, 1, 0}, rad*0.97, 0.016, 36, 8)
	b.bronze.addTorus(mmfgVec3{0, 0.24, 0}, mmfgVec3{0, 1, 0}, rad*0.84, 0.016, 36, 8)
	b.bronze.addTorus(mmfgVec3{0, 0.40, 0}, mmfgVec3{0, 1, 0}, rad*0.70, 0.020, 36, 8)
	b.manaAccent.addTorus(mmfgVec3{0, 0.405, 0}, mmfgVec3{0, 1, 0}, rad*0.56, 0.016, 36, 8)
	b.manaCore.addTorus(mmfgVec3{0, 0.408, 0}, mmfgVec3{0, 1, 0}, rad*0.30, 0.018, 28, 8)
	// Recessed central ley-well emitter pad.
	b.leather.addCylinder(mmfgVec3{0, 0.39, 0}, mmfgVec3{0, 0.415, 0}, rad*0.26, rad*0.26, 24, false, true)
	b.manaCore.addCylinder(mmfgVec3{0, 0.415, 0}, mmfgVec3{0, 0.435, 0}, rad*0.18, rad*0.15, 16, false, true)

	// 6 slender fluted alabaster perimeter bollards with gold finials and crystal pips.
	for i := 0; i < 6; i++ {
		ang := float64(i) * math.Pi / 3.0
		dir := mmfgVec3{math.Cos(ang), 0, math.Sin(ang)}
		tang := mmfgVec3{-math.Sin(ang), 0, math.Cos(ang)}
		up := mmfgVec3{0, 1, 0}

		// Radial gold filigree strip across the dais.
		b.bronze.addOrientedBox(dir.scale(rad*0.44).add(mmfgVec3{0, 0.405, 0}), dir, up, tang, mmfgVec3{rad * 0.24, 0.010, 0.018})

		// Perimeter bollard.
		bp := dir.scale(rad * 0.85)
		b.stone.addPrism(bp.add(mmfgVec3{0, 0.24, 0}), bp.add(mmfgVec3{0, 0.86, 0}), 0.068, 0.048, 6, ang, true, true)
		b.bronze.addTorus(bp.add(mmfgVec3{0, 0.84, 0}), mmfgVec3{0, 1, 0}, 0.056, 0.014, 12, 6)
		b.manaCore.addCrystal(bp.add(mmfgVec3{0, 0.96, 0}), mmfgVec3{0, 1, 0}, 0.036, 0.10, 0.45, 6, ang)
	}

	// 2. Three Tall Spiraling Alabaster & Gold Prongs cradling the crystal prism.
	const numProngs = 3
	baseYaw := b.rng.Float64() * math.Pi * 0.5
	prongTopY := h * 0.97

	for i := 0; i < numProngs; i++ {
		startAng := baseYaw + float64(i)*2.0*math.Pi/float64(numProngs)
		const steps = 26
		stonePts := make([]mmfgVec3, steps)
		stoneR := make([]float64, steps)
		goldPts := make([]mmfgVec3, steps)
		goldR := make([]float64, steps)
		leyPts := make([]mmfgVec3, steps)
		leyR := make([]float64, steps)

		for s := 0; s < steps; s++ {
			t := float64(s) / float64(steps-1)
			// Helical twist of ~135 degrees as the prong rises.
			ang := startAng + t*2.35
			// Graceful chalice/lotus radial curve: swells outward around mid-height, then cradles inward at top.
			rProfile := rad*0.64*(1.0-0.50*t) + rad*0.24*math.Sin(t*math.Pi)
			yProfile := 0.36 + (prongTopY-0.36)*t

			dir := mmfgVec3{math.Cos(ang), 0, math.Sin(ang)}
			stonePts[s] = dir.scale(rProfile).add(mmfgVec3{0, yProfile, 0})
			stoneR[s] = 0.095*(1.0-0.68*t) + 0.015

			// Outer gilded gold filigree spine hugging the outside of the spiraling prong.
			goldPts[s] = dir.scale(rProfile + stoneR[s]*0.82).add(mmfgVec3{0, yProfile, 0})
			goldR[s] = 0.026*(1.0-0.55*t) + 0.008

			// Inner glowing ley-line conduit channel facing the central crystal prism.
			leyPts[s] = dir.scale(rProfile - stoneR[s]*0.78).add(mmfgVec3{0, yProfile, 0})
			leyR[s] = 0.018*(1.0-0.45*t) + 0.006
		}

		b.stone.addTube(stonePts, stoneR, 10, true, true)
		b.bronze.addTube(goldPts, goldR, 8, true, true)
		b.manaAccent.addTube(leyPts, leyR, 6, true, true)

		// Delicate gold collar bands along each spiraling prong.
		for _, idx := range []int{6, 13, 20} {
			p := stonePts[idx]
			tDir := stonePts[idx+1].sub(stonePts[idx-1]).norm()
			b.bronze.addTorus(p, tDir, stoneR[idx]*1.22, 0.016, 14, 6)
		}

		// Tapered glowing crystal finial at the spire tip.
		tipPos := stonePts[steps-1]
		tipDir := stonePts[steps-1].sub(stonePts[steps-2]).norm()
		b.manaCore.addCrystal(tipPos.add(tipDir.scale(0.08)), tipDir, 0.028, 0.09, 0.45, 6, startAng)
	}

	// 3. Large Pulsing Crystal Prism floating at the center.
	prismY := h * 0.56
	b.manaCore.addCrystal(mmfgVec3{0, prismY, 0}, mmfgVec3{0, 1, 0}, 0.26, 0.64, 0.34, 6, baseYaw)
	// Silver-alloy equatorial collar facets framing the prism waist.
	b.iron.addTorus(mmfgVec3{0, prismY, 0}, mmfgVec3{0, 1, 0}, 0.31, 0.016, 24, 8)

	// 3 smaller floating satellite crystal shards orbiting the main prism.
	for i := 0; i < 3; i++ {
		ang := baseYaw + math.Pi/3.0 + float64(i)*2.0*math.Pi/3.0
		yOff := (b.rng.Float64() - 0.5) * 0.30
		sp := mmfgVec3{math.Cos(ang) * 0.42, prismY + yOff, math.Sin(ang) * 0.42}
		b.manaCore.addCrystal(sp, mmfgVec3{0, 1, 0}, 0.055, 0.19, 0.38, 6, ang)
	}

	// 4. Three Concentric Floating Rune Rings orbiting the crystal prism.
	ringConfigs := []struct {
		y       float64
		majorR  float64
		tiltX   float64
		tiltZ   float64
		tablets int
	}{
		{prismY - 0.26, 0.56, 0.14, -0.10, 8},
		{prismY + 0.02, 0.68, -0.18, 0.16, 12},
		{prismY + 0.30, 0.50, 0.22, 0.12, 8},
	}
	for ri, rc := range ringConfigs {
		jitter := (b.rng.Float64() - 0.5) * 0.06
		axis := mmfgVec3{rc.tiltX + jitter, 1.0, rc.tiltZ - jitter}.norm()
		center := mmfgVec3{0, rc.y, 0}
		b.bronze.addTorus(center, axis, rc.majorR, 0.018, 36, 8)
		b.manaAccent.addTorus(center, axis, rc.majorR-0.026, 0.010, 36, 6)

		// Evenly spaced carved rune tablets & glowing ley nodes around each ring.
		u, v := mmfgOrthoBasis(axis)
		for t := 0; t < rc.tablets; t++ {
			ang := float64(t)*2.0*math.Pi/float64(rc.tablets) + float64(ri)*0.4
			radDir := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang))).norm()
			tang := axis.cross(radDir).norm()
			tabPos := center.add(radDir.scale(rc.majorR + 0.024))
			b.stoneTrim.addOrientedBox(tabPos, radDir, axis, tang, mmfgVec3{0.014, 0.042, 0.030})
			b.manaAccent.addOrientedBox(tabPos.add(radDir.scale(0.012)), radDir, axis, tang, mmfgVec3{0.008, 0.026, 0.014})
		}
	}

	// 5. Front Elven Enchanting Focusing Lectern Pedestal (+Z).
	lecZ := rad * 0.88
	b.stone.addPrism(mmfgVec3{0, 0.12, lecZ}, mmfgVec3{0, 0.96, lecZ}, 0.12, 0.08, 6, 0, true, true)
	b.bronze.addTorus(mmfgVec3{0, 0.96, lecZ}, mmfgVec3{0, 1, 0}, 0.11, 0.016, 16, 6)
	// Tilted focusing lectern desk plate facing the smith/mage.
	lecNormal := mmfgVec3{0, 0.86, 0.51}.norm()
	lecRight := mmfgVec3{1, 0, 0}
	lecFwd := lecRight.cross(lecNormal).norm()
	lecCenter := mmfgVec3{0, 1.02, lecZ + 0.02}
	b.stoneTrim.addOrientedBox(lecCenter, lecRight, lecNormal, lecFwd, mmfgVec3{0.22, 0.024, 0.15})
	b.bronze.addOrientedBox(lecCenter.add(lecNormal.scale(0.016)), lecRight, lecNormal, lecFwd, mmfgVec3{0.19, 0.014, 0.12})
	b.manaCore.addOrientedBox(lecCenter.add(lecNormal.scale(0.028)), lecRight, lecNormal, lecFwd, mmfgVec3{0.14, 0.010, 0.085})
}

// ============================================================================
// Geometry Primitives (mmfg-prefixed)
// ============================================================================

type mmfgVec3 struct {
	x, y, z float64
}

func (v mmfgVec3) add(o mmfgVec3) mmfgVec3  { return mmfgVec3{v.x + o.x, v.y + o.y, v.z + o.z} }
func (v mmfgVec3) sub(o mmfgVec3) mmfgVec3  { return mmfgVec3{v.x - o.x, v.y - o.y, v.z - o.z} }
func (v mmfgVec3) scale(s float64) mmfgVec3 { return mmfgVec3{v.x * s, v.y * s, v.z * s} }
func (v mmfgVec3) dot(o mmfgVec3) float64   { return v.x*o.x + v.y*o.y + v.z*o.z }
func (v mmfgVec3) cross(o mmfgVec3) mmfgVec3 {
	return mmfgVec3{v.y*o.z - v.z*o.y, v.z*o.x - v.x*o.z, v.x*o.y - v.y*o.x}
}
func (v mmfgVec3) len() float64 { return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z) }

func (v mmfgVec3) norm() mmfgVec3 {
	l := v.len()
	if l < 1e-12 {
		return mmfgVec3{0, 1, 0}
	}
	return mmfgVec3{v.x / l, v.y / l, v.z / l}
}

func mmfgOrthoBasis(axis mmfgVec3) (mmfgVec3, mmfgVec3) {
	a := axis.norm()
	ref := mmfgVec3{0, 1, 0}
	if math.Abs(a.dot(ref)) > 0.92 {
		ref = mmfgVec3{1, 0, 0}
	}
	u := ref.cross(a).norm()
	v := a.cross(u).norm()
	return u, v
}

type mmfgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mmfgSubmesh) addVertex(p, n mmfgVec3, u, v float64) uint32 {
	nn := n.norm()
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(p.x), Y: float32(p.y), Z: float32(p.z)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nn.x), Y: float32(nn.y), Z: float32(nn.z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mmfgSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mmfgSubmesh) addQuadFlat(a, b, c, d mmfgVec3, u0, v0, u1, v1 float64) {
	n := b.sub(a).cross(c.sub(a)).norm()
	ia := m.addVertex(a, n, u0, v0)
	ib := m.addVertex(b, n, u1, v0)
	ic := m.addVertex(c, n, u1, v1)
	id := m.addVertex(d, n, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mmfgSubmesh) addTriFlat(a, b, c mmfgVec3, ua, va, ub, vb, uc, vc float64) {
	n := b.sub(a).cross(c.sub(a)).norm()
	ia := m.addVertex(a, n, ua, va)
	ib := m.addVertex(b, n, ub, vb)
	ic := m.addVertex(c, n, uc, vc)
	m.addTri(ia, ib, ic)
}

func (m *mmfgSubmesh) addBox(center, half mmfgVec3) {
	m.addOrientedBox(center, mmfgVec3{1, 0, 0}, mmfgVec3{0, 1, 0}, mmfgVec3{0, 0, 1}, half)
}

func (m *mmfgSubmesh) addOrientedBox(center, ax, ay, az, half mmfgVec3) {
	ux := ax.norm().scale(half.x)
	uy := ay.norm().scale(half.y)
	uz := az.norm().scale(half.z)

	// Ensure right-handed frame so outward faces wind counter-clockwise.
	if ax.norm().cross(ay.norm()).dot(az.norm()) < 0 {
		uz = uz.scale(-1)
	}

	c := func(sx, sy, sz float64) mmfgVec3 {
		return center.add(ux.scale(sx)).add(uy.scale(sy)).add(uz.scale(sz))
	}

	// +X
	m.addQuadFlat(c(1, -1, 1), c(1, -1, -1), c(1, 1, -1), c(1, 1, 1), 0, 0, 1, 1)
	// -X
	m.addQuadFlat(c(-1, -1, -1), c(-1, -1, 1), c(-1, 1, 1), c(-1, 1, -1), 0, 0, 1, 1)
	// +Y
	m.addQuadFlat(c(-1, 1, 1), c(1, 1, 1), c(1, 1, -1), c(-1, 1, -1), 0, 0, 1, 1)
	// -Y
	m.addQuadFlat(c(-1, -1, -1), c(1, -1, -1), c(1, -1, 1), c(-1, -1, 1), 0, 0, 1, 1)
	// +Z
	m.addQuadFlat(c(-1, -1, 1), c(1, -1, 1), c(1, 1, 1), c(-1, 1, 1), 0, 0, 1, 1)
	// -Z
	m.addQuadFlat(c(1, -1, -1), c(-1, -1, -1), c(-1, 1, -1), c(1, 1, -1), 0, 0, 1, 1)
}

func (m *mmfgSubmesh) addCylinder(p0, p1 mmfgVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-8 {
		return
	}
	dir := axis.scale(1.0 / length)
	u, v := mmfgOrthoBasis(dir)
	slope := (r0 - r1) / length

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		frac := float64(i) / float64(segs)
		ang := 2 * math.Pi * frac
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.scale(ca).add(v.scale(sa))
		n := radial.add(dir.scale(slope)).norm()
		ring0[i] = m.addVertex(p0.add(radial.scale(r0)), n, frac, 0)
		ring1[i] = m.addVertex(p1.add(radial.scale(r1)), n, frac, 1)
	}
	for i := 0; i < segs; i++ {
		m.addTri(ring0[i], ring0[i+1], ring1[i+1])
		m.addTri(ring0[i], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		n0 := dir.scale(-1)
		c0 := m.addVertex(p0, n0, 0.5, 0.5)
		pts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			pts[i] = m.addVertex(p0.add(radial.scale(r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c0, pts[(i+1)%segs], pts[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		n1 := dir
		c1 := m.addVertex(p1, n1, 0.5, 0.5)
		pts := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := 2 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			radial := u.scale(ca).add(v.scale(sa))
			pts[i] = m.addVertex(p1.add(radial.scale(r1)), n1, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.addTri(c1, pts[i], pts[(i+1)%segs])
		}
	}
}

// addPrism adds a flat-faceted N-sided frustum prism (ideal for carved stone and crystals).
func (m *mmfgSubmesh) addPrism(p0, p1 mmfgVec3, r0, r1 float64, sides int, angleOffset float64, cap0, cap1 bool) {
	if sides < 3 {
		sides = 3
	}
	axis := p1.sub(p0)
	length := axis.len()
	if length < 1e-8 {
		return
	}
	dir := axis.scale(1.0 / length)
	u, v := mmfgOrthoBasis(dir)

	bot := make([]mmfgVec3, sides)
	top := make([]mmfgVec3, sides)
	for i := 0; i < sides; i++ {
		ang := angleOffset + 2*math.Pi*float64(i)/float64(sides)
		ca, sa := math.Cos(ang), math.Sin(ang)
		radial := u.scale(ca).add(v.scale(sa))
		bot[i] = p0.add(radial.scale(r0))
		top[i] = p1.add(radial.scale(r1))
	}

	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		m.addQuadFlat(bot[i], bot[next], top[next], top[i], u0, 0, u1, 1)
	}

	if cap0 && r0 > 1e-7 {
		n0 := dir.scale(-1)
		c0 := m.addVertex(p0, n0, 0.5, 0.5)
		pts := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			ang := angleOffset + 2*math.Pi*float64(i)/float64(sides)
			pts[i] = m.addVertex(bot[i], n0, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < sides; i++ {
			m.addTri(c0, pts[(i+1)%sides], pts[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		n1 := dir
		c1 := m.addVertex(p1, n1, 0.5, 0.5)
		pts := make([]uint32, sides)
		for i := 0; i < sides; i++ {
			ang := angleOffset + 2*math.Pi*float64(i)/float64(sides)
			pts[i] = m.addVertex(top[i], n1, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < sides; i++ {
			m.addTri(c1, pts[i], pts[(i+1)%sides])
		}
	}
}

// addCrystal adds a double-terminated faceted crystal prism with crisp flat faces.
func (m *mmfgSubmesh) addCrystal(center, axis mmfgVec3, radius, halfLen, tipFrac float64, sides int, angleOffset float64) {
	if sides < 4 {
		sides = 6
	}
	if tipFrac <= 0.05 || tipFrac >= 0.95 {
		tipFrac = 0.35
	}
	dir := axis.norm()
	u, v := mmfgOrthoBasis(dir)

	bodyHalf := halfLen * (1.0 - tipFrac)
	tipTop := center.add(dir.scale(halfLen))
	tipBot := center.sub(dir.scale(halfLen))
	ringTopC := center.add(dir.scale(bodyHalf))
	ringBotC := center.sub(dir.scale(bodyHalf))

	botPts := make([]mmfgVec3, sides)
	topPts := make([]mmfgVec3, sides)
	for i := 0; i < sides; i++ {
		ang := angleOffset + 2*math.Pi*float64(i)/float64(sides)
		radial := u.scale(math.Cos(ang)).add(v.scale(math.Sin(ang)))
		botPts[i] = ringBotC.add(radial.scale(radius * 0.92))
		topPts[i] = ringTopC.add(radial.scale(radius))
	}

	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		u0 := float64(i) / float64(sides)
		u1 := float64(i+1) / float64(sides)
		uMid := (u0 + u1) * 0.5
		// Side facet.
		m.addQuadFlat(botPts[i], botPts[next], topPts[next], topPts[i], u0, 0.25, u1, 0.75)
		// Upper pyramid facet.
		m.addTriFlat(topPts[i], topPts[next], tipTop, u0, 0.75, u1, 0.75, uMid, 1.0)
		// Lower pyramid facet.
		m.addTriFlat(botPts[next], botPts[i], tipBot, u1, 0.25, u0, 0.25, uMid, 0.0)
	}
}

func (m *mmfgSubmesh) addTorus(center, axis mmfgVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 4 {
		minorSegs = 4
	}
	a := axis.norm()
	u, v := mmfgOrthoBasis(a)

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

// addTube sweeps a circular cross-section along pts using parallel-transport frames.
func (m *mmfgSubmesh) addTube(pts []mmfgVec3, radii []float64, segs int, capStart, capEnd bool) {
	nPts := len(pts)
	if nPts < 2 || len(radii) != nPts {
		return
	}
	if segs < 4 {
		segs = 4
	}

	tangents := make([]mmfgVec3, nPts)
	for i := 0; i < nPts; i++ {
		var t mmfgVec3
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

	normals := make([]mmfgVec3, nPts)
	binormals := make([]mmfgVec3, nPts)
	normals[0], binormals[0] = mmfgOrthoBasis(tangents[0])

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

func (m *mmfgSubmesh) addSphere(center mmfgVec3, rx, ry, rz float64, stacks, slices int) {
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
			p := mmfgVec3{
				x: center.x + rx*nx,
				y: center.y + ry*ny,
				z: center.z + rz*nz,
			}
			n := mmfgVec3{nx / rx, ny / ry, nz / rz}.norm()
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
