package meshth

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

var MeshthroneCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshthrone",
	Summary: "Generate procedural royal, darklord, stone, baroque, ice, scifi, tufted royal, iron blade, and dwarven throne chair GLBs",
	Define:  mthrDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"tufted-royal", "royal"}, {"iron", "iron"}, {"dwarven", "dwarven"}},
	Command: mthrcCommand,
})

const (
	mthrDefaultPreset = "royal"
	mthrDefaultScale  = 1.0
	mthrDefaultSeed   = int64(1)
)

type mthrReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Dais      bool       `json:"dais"`
	Canopy    bool       `json:"canopy"`
	Braziers  bool       `json:"braziers"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Materials []string   `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mthrResult struct {
	clikit.Result
	mthrReport
}

type mthrOptions struct {
	Preset   string
	Scale    float64
	Dais     bool
	Canopy   bool
	Braziers bool
	Color    string
	Seed     int64
}

type mthrPalette struct {
	frameBase    [3]float64
	frameRough   float32
	frameMetal   float32
	cushionBase  [3]float64
	cushionRough float32
	cushionMetal float32
	trimBase     [3]float64
	trimRough    float32
	trimMetal    float32
	daisBase     [3]float64
	daisRough    float32
	daisMetal    float32
	glowBase     [3]float64
	glowEmissive float32
}

func mthrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		preset   string
		scale    float64
		dais     bool
		canopy   bool
		braziers bool
		color    string
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mthrDefaultPreset, "throne `style`: royal, darklord, stone, baroque, ice, or scifi")
	fs.Float64Var(&scale, "scale", mthrDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.BoolVar(&dais, "dais", true, "include stepped carpeted dais platform")
	fs.BoolVar(&canopy, "canopy", false, "include tall draped throne canopy/backdrop (default true for baroque)")
	fs.BoolVar(&braziers, "braziers", false, "include flanking fire braziers/pillars (default true for stone)")
	fs.StringVar(&color, "color", "", "theme `color`: crimson, royal, obsidian, gold, or ice (empty uses style default)")
	fs.Int64Var(&seed, "seed", mthrDefaultSeed, "deterministic PRNG `seed` for sculptural detail variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh throne takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh throne needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "royal", "darklord", "stone", "baroque", "ice", "scifi":
		default:
			return clikit.Usagef("-style must be royal, darklord, stone, baroque, ice, or scifi, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}

		color = strings.ToLower(strings.TrimSpace(color))
		if color != "" {
			switch color {
			case "crimson", "royal", "obsidian", "gold", "ice":
			default:
				return clikit.Usagef("-color must be crimson, royal, obsidian, gold, or ice, got %q", color)
			}
		}

		setFlags := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			setFlags[f.Name] = true
		})

		resolvedCanopy := canopy
		if !setFlags["canopy"] && preset == "baroque" {
			resolvedCanopy = true
		}
		resolvedBraziers := braziers
		if !setFlags["braziers"] && preset == "stone" {
			resolvedBraziers = true
		}

		opts := mthrOptions{
			Preset:   preset,
			Scale:    scale,
			Dais:     dais,
			Canopy:   resolvedCanopy,
			Braziers: resolvedBraziers,
			Color:    color,
			Seed:     seed,
		}

		rep, err := mthrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mthrResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshthrone"},
			mthrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, scale=%.2f, color=%s, dais=%t, canopy=%t, braziers=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Scale, rep.Color, rep.Dais, rep.Canopy, rep.Braziers, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mthrDefaultColorForPreset(preset string) string {
	switch preset {
	case "darklord":
		return "obsidian"
	case "stone":
		return "gold"
	case "ice":
		return "ice"
	case "scifi":
		return "royal"
	case "baroque":
		return "crimson"
	default:
		return "crimson"
	}
}

func mthrBuildPalette(preset, colorName string) mthrPalette {
	var p mthrPalette
	switch preset {
	case "darklord":
		p = mthrPalette{
			frameBase:    mthrHexRGB("#16151a"),
			frameRough:   0.38,
			frameMetal:   0.62,
			cushionBase:  mthrHexRGB("#3d0f18"),
			cushionRough: 0.78,
			cushionMetal: 0.05,
			trimBase:     mthrHexRGB("#46424d"),
			trimRough:    0.32,
			trimMetal:    0.85,
			daisBase:     mthrHexRGB("#211f26"),
			daisRough:    0.72,
			daisMetal:    0.15,
			glowBase:     mthrHexRGB("#ff4412"),
			glowEmissive: 2.8,
		}
	case "stone":
		p = mthrPalette{
			frameBase:    mthrHexRGB("#6d6a63"),
			frameRough:   0.86,
			frameMetal:   0.04,
			cushionBase:  mthrHexRGB("#6b231d"),
			cushionRough: 0.84,
			cushionMetal: 0.02,
			trimBase:     mthrHexRGB("#a97c3e"),
			trimRough:    0.34,
			trimMetal:    0.86,
			daisBase:     mthrHexRGB("#58554f"),
			daisRough:    0.88,
			daisMetal:    0.04,
			glowBase:     mthrHexRGB("#ff7b1c"),
			glowEmissive: 2.6,
		}
	case "baroque":
		p = mthrPalette{
			frameBase:    mthrHexRGB("#d4a843"),
			frameRough:   0.26,
			frameMetal:   0.86,
			cushionBase:  mthrHexRGB("#7a1020"),
			cushionRough: 0.80,
			cushionMetal: 0.04,
			trimBase:     mthrHexRGB("#ecc45c"),
			trimRough:    0.20,
			trimMetal:    0.94,
			daisBase:     mthrHexRGB("#dfd7c8"),
			daisRough:    0.34,
			daisMetal:    0.04,
			glowBase:     mthrHexRGB("#ffb94a"),
			glowEmissive: 2.2,
		}
	case "ice":
		p = mthrPalette{
			frameBase:    mthrHexRGB("#8ecce6"),
			frameRough:   0.14,
			frameMetal:   0.10,
			cushionBase:  mthrHexRGB("#274d73"),
			cushionRough: 0.56,
			cushionMetal: 0.12,
			trimBase:     mthrHexRGB("#cbe8f5"),
			trimRough:    0.18,
			trimMetal:    0.45,
			daisBase:     mthrHexRGB("#4f748d"),
			daisRough:    0.26,
			daisMetal:    0.08,
			glowBase:     mthrHexRGB("#6beeff"),
			glowEmissive: 2.6,
		}
	case "scifi":
		p = mthrPalette{
			frameBase:    mthrHexRGB("#252a34"),
			frameRough:   0.30,
			frameMetal:   0.78,
			cushionBase:  mthrHexRGB("#1c2d4a"),
			cushionRough: 0.58,
			cushionMetal: 0.14,
			trimBase:     mthrHexRGB("#9da8b8"),
			trimRough:    0.24,
			trimMetal:    0.90,
			daisBase:     mthrHexRGB("#1b1f27"),
			daisRough:    0.34,
			daisMetal:    0.68,
			glowBase:     mthrHexRGB("#2ad8ff"),
			glowEmissive: 2.8,
		}
	default: // royal
		p = mthrPalette{
			frameBase:    mthrHexRGB("#4c2e1c"),
			frameRough:   0.52,
			frameMetal:   0.06,
			cushionBase:  mthrHexRGB("#8a1122"),
			cushionRough: 0.82,
			cushionMetal: 0.03,
			trimBase:     mthrHexRGB("#dfb03e"),
			trimRough:    0.24,
			trimMetal:    0.92,
			daisBase:     mthrHexRGB("#78736b"),
			daisRough:    0.80,
			daisMetal:    0.04,
			glowBase:     mthrHexRGB("#ff9d2e"),
			glowEmissive: 2.4,
		}
	}

	// Apply explicit color theme accent to upholstery, trim, and emissive channels.
	switch colorName {
	case "crimson":
		p.cushionBase = mthrHexRGB("#8e1222")
		if preset == "darklord" {
			p.glowBase = mthrHexRGB("#ff3814")
		}
	case "royal":
		p.cushionBase = mthrHexRGB("#1a377c")
		if preset == "scifi" {
			p.glowBase = mthrHexRGB("#2ad8ff")
		} else {
			p.trimBase = mthrHexRGB("#e0b84c")
		}
	case "obsidian":
		p.cushionBase = mthrHexRGB("#2b1c2e")
		p.trimBase = mthrHexRGB("#524a5e")
		p.glowBase = mthrHexRGB("#d442ff")
	case "gold":
		p.cushionBase = mthrHexRGB("#7c5318")
		p.trimBase = mthrHexRGB("#e5bd4b")
		p.glowBase = mthrHexRGB("#ffaa2b")
	case "ice":
		p.cushionBase = mthrHexRGB("#275980")
		p.trimBase = mthrHexRGB("#c8eaf8")
		p.glowBase = mthrHexRGB("#6eeeff")
	}

	return p
}

func mthrBuildModel(opts mthrOptions) (*scenemodel.Built, mthrReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mthrDefaultPreset
	}
	switch preset {
	case "royal", "darklord", "stone", "baroque", "ice", "scifi":
	default:
		return nil, mthrReport{}, fmt.Errorf("gen mesh throne: unsupported style %q", opts.Preset)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return nil, mthrReport{}, fmt.Errorf("gen mesh throne: scale must be finite and > 0, got %v", opts.Scale)
	}

	colorName := strings.ToLower(strings.TrimSpace(opts.Color))
	if colorName == "" {
		colorName = mthrDefaultColorForPreset(preset)
	}
	switch colorName {
	case "crimson", "royal", "obsidian", "gold", "ice":
	default:
		return nil, mthrReport{}, fmt.Errorf("gen mesh throne: unsupported color %q", opts.Color)
	}

	frame := &mthrSubmesh{}
	cushion := &mthrSubmesh{}
	trim := &mthrSubmesh{}
	dais := &mthrSubmesh{}
	glow := &mthrSubmesh{}
	rng := mthrNewRNG(opts.Seed)

	baseY := 0.0
	if opts.Dais {
		baseY = mthrBuildDais(preset, dais, cushion, trim, glow)
	}

	switch preset {
	case "royal":
		mthrBuildRoyalThrone(baseY, rng, frame, cushion, trim)
	case "darklord":
		mthrBuildDarklordThrone(baseY, rng, frame, cushion, trim, glow)
	case "stone":
		mthrBuildStoneThrone(baseY, rng, frame, cushion, trim, glow)
	case "baroque":
		mthrBuildBaroqueThrone(baseY, rng, frame, cushion, trim)
	case "ice":
		mthrBuildIceThrone(baseY, rng, frame, cushion, trim, glow)
	case "scifi":
		mthrBuildScifiThrone(baseY, rng, frame, cushion, trim, glow)
	}

	if opts.Canopy {
		mthrBuildCanopy(preset, baseY, frame, cushion, trim, glow)
	}
	if opts.Braziers {
		mthrBuildBraziers(preset, baseY, rng, frame, trim, dais, glow)
	}

	all := []*mthrSubmesh{frame, cushion, trim, dais, glow}

	// Apply uniform scale.
	if opts.Scale != 1.0 {
		s := float32(opts.Scale)
		for _, m := range all {
			for i := range m.positions {
				m.positions[i].X *= s
				m.positions[i].Y *= s
				m.positions[i].Z *= s
			}
		}
	}

	// Ground cleanly on Y = 0.
	minY := math.Inf(1)
	for _, m := range all {
		for _, p := range m.positions {
			if float64(p.Y) < minY {
				minY = float64(p.Y)
			}
		}
	}
	if math.IsInf(minY, 0) {
		return nil, mthrReport{}, fmt.Errorf("gen mesh throne: style %q produced no geometry", preset)
	}
	if math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, m := range all {
			for i := range m.positions {
				m.positions[i].Y += shift
			}
		}
	}

	pal := mthrBuildPalette(preset, colorName)

	type mthrSlot struct {
		name string
		mesh *mthrSubmesh
		mat  scenemodel.Material
	}

	slots := []mthrSlot{
		{
			name: "throne_frame",
			mesh: frame,
			mat: scenemodel.Material{
				Name: "throne_frame",
				BaseColor: math3d.Vec4{
					X: float32(pal.frameBase[0]),
					Y: float32(pal.frameBase[1]),
					Z: float32(pal.frameBase[2]),
					W: 1.0,
				},
				Roughness: pal.frameRough,
				Metallic:  pal.frameMetal,
			},
		},
		{
			name: "throne_cushion",
			mesh: cushion,
			mat: scenemodel.Material{
				Name: "throne_cushion",
				BaseColor: math3d.Vec4{
					X: float32(pal.cushionBase[0]),
					Y: float32(pal.cushionBase[1]),
					Z: float32(pal.cushionBase[2]),
					W: 1.0,
				},
				Roughness: pal.cushionRough,
				Metallic:  pal.cushionMetal,
			},
		},
		{
			name: "throne_trim",
			mesh: trim,
			mat: scenemodel.Material{
				Name: "throne_trim",
				BaseColor: math3d.Vec4{
					X: float32(pal.trimBase[0]),
					Y: float32(pal.trimBase[1]),
					Z: float32(pal.trimBase[2]),
					W: 1.0,
				},
				Roughness: pal.trimRough,
				Metallic:  pal.trimMetal,
			},
		},
		{
			name: "throne_dais",
			mesh: dais,
			mat: scenemodel.Material{
				Name: "throne_dais",
				BaseColor: math3d.Vec4{
					X: float32(pal.daisBase[0]),
					Y: float32(pal.daisBase[1]),
					Z: float32(pal.daisBase[2]),
					W: 1.0,
				},
				Roughness: pal.daisRough,
				Metallic:  pal.daisMetal,
			},
		},
		{
			name: "throne_glow",
			mesh: glow,
			mat: scenemodel.Material{
				Name: "throne_glow",
				BaseColor: math3d.Vec4{
					X: float32(pal.glowBase[0]),
					Y: float32(pal.glowBase[1]),
					Z: float32(pal.glowBase[2]),
					W: 1.0,
				},
				Roughness: 0.15,
				Metallic:  0.08,
				Emissive: math3d.Vec3{
					X: float32(pal.glowBase[0]) * pal.glowEmissive,
					Y: float32(pal.glowBase[1]) * pal.glowEmissive,
					Z: float32(pal.glowBase[2]) * pal.glowEmissive,
				},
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
	node := scene3d.NewNode("throne")
	if err := root.AddChild(node); err != nil {
		return nil, mthrReport{}, fmt.Errorf("gen mesh throne: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"throne": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "throne",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}

	rep := mthrReport{
		Preset:    preset,
		Scale:     opts.Scale,
		Dais:      opts.Dais,
		Canopy:    opts.Canopy,
		Braziers:  opts.Braziers,
		Color:     colorName,
		Seed:      opts.Seed,
		Materials: matNames,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		BoundsMin: mthrCleanVec3(bMin),
		BoundsMax: mthrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mthrWriteGLB(outPath string, opts mthrOptions) (mthrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mthrReport{}, errors.New("gen mesh throne: output path is required")
	}

	built, rep, err := mthrBuildModel(opts)
	if err != nil {
		return mthrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mthrReport{}, fmt.Errorf("gen mesh throne: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mthrReport{}, fmt.Errorf("gen mesh throne: mkdir: %w", err)
	}
	if err := mthrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mthrReport{}, fmt.Errorf("gen mesh throne: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// -----------------------------------------------------------------------------
// Dais builders
// -----------------------------------------------------------------------------

func mthrBuildDais(preset string, dais, cushion, trim, glow *mthrSubmesh) float64 {
	switch preset {
	case "scifi":
		// Circular 3-tier glowing command dais with front access ramp.
		tiers := [][2]float64{
			{2.15, 0.14},
			{1.82, 0.14},
			{1.52, 0.16},
		}
		y := 0.0
		for _, t := range tiers {
			r, h := t[0], t[1]
			dais.addPrism(0, y, 0.08, r, r*0.985, h, 32, 0)
			// Illuminated perimeter ring recessed just below each tier lip.
			glow.addRing(0, y+h-0.028, 0.08, r*0.992, r*0.955, 0.022, 32)
			trim.addRing(0, y+h-0.008, 0.08, r*0.988, r*0.968, 0.010, 32)
			y += h
		}
		// Front glowing bridge walkway strip.
		for i := 0; i < 3; i++ {
			stepY := float64(i) * 0.14
			stepZ := 1.98 - float64(i)*0.30
			dais.addBox(0, stepY+0.07, stepZ, 0.96, 0.14, 0.34)
			glow.addBox(-0.46, stepY+0.142, stepZ, 0.03, 0.012, 0.32)
			glow.addBox(0.46, stepY+0.142, stepZ, 0.03, 0.012, 0.32)
		}
		return y

	case "ice":
		// Faceted hexagonal glacier dais with glowing frost seams.
		tiers := [][2]float64{
			{2.25, 0.16},
			{1.88, 0.16},
			{1.52, 0.18},
		}
		y := 0.0
		for i, t := range tiers {
			r, h := t[0], t[1]
			dais.addPrism(0, y, 0.05, r, r*0.95, h, 8, math.Pi/8.0)
			glow.addRing(0, y+h-0.02, 0.05, r*0.94, r*0.90, 0.018, 8)
			if i < 2 {
				trim.addPrism(0, y+h-0.012, 0.05, r*0.96, r*0.95, 0.016, 8, math.Pi/8.0)
			}
			y += h
		}
		return y

	case "darklord":
		// Angular dark-stone chamfered boss dais with glowing ember channels.
		steps := [][3]float64{
			{3.60, 2.90, 0.16},
			{3.00, 2.38, 0.16},
			{2.42, 1.88, 0.18},
		}
		y := 0.0
		for _, st := range steps {
			w, d, h := st[0], st[1], st[2]
			dais.addTaperedBox(0, y, 0.10, w, d, w-0.08, d-0.08, h)
			// Glowing ember riser strip along front edge.
			glow.addBox(0, y+h*0.48, 0.10+d*0.5-0.01, w*0.72, 0.024, 0.024)
			// Dark iron corner rivets/clamps.
			for _, sx := range []float64{-1, 1} {
				trim.addBox(sx*(w*0.5-0.07), y+h*0.5, 0.10+d*0.5-0.05, 0.12, h+0.01, 0.10)
			}
			y += h
		}
		// Dark runner inlay on top platform.
		cushion.addBox(0, y+0.008, 0.20, 0.92, 0.016, 1.72)
		glow.addBox(-0.48, y+0.010, 0.20, 0.028, 0.016, 1.72)
		glow.addBox(0.48, y+0.010, 0.20, 0.028, 0.016, 1.72)
		return y

	default:
		// 3-step stone/marble dais with plush carpet runner and brass stair rods.
		steps := [][3]float64{
			{3.50, 2.85, 0.15},
			{2.92, 2.32, 0.15},
			{2.36, 1.82, 0.16},
		}
		y := 0.0
		runnerW := 0.94
		for i, st := range steps {
			w, d, h := st[0], st[1], st[2]
			zCenter := 0.12 - float64(i)*0.12
			dais.addBox(0, y+h*0.5, zCenter, w, h, d)
			// Molded stone nosing lip.
			dais.addBox(0, y+h-0.018, zCenter, w+0.04, 0.036, d+0.04)

			// Carpet tread and front riser.
			frontZ := zCenter + d*0.5
			cushion.addBox(0, y+h+0.009, zCenter, runnerW, 0.018, d+0.01)
			cushion.addBox(0, y+h*0.5, frontZ+0.012, runnerW, h+0.01, 0.018)
			// Gold carpet border edging & stair rod at base of riser.
			for _, sx := range []float64{-1, 1} {
				trim.addBox(sx*(runnerW*0.5-0.03), y+h+0.013, zCenter, 0.035, 0.014, d+0.01)
				trim.addBox(sx*(runnerW*0.5-0.03), y+h*0.5, frontZ+0.016, 0.035, h+0.01, 0.014)
			}
			trim.addOrientedBox(
				math3d.Vec3{X: float32(-runnerW*0.5 - 0.05), Y: float32(y + 0.022), Z: float32(frontZ + 0.028)},
				math3d.Vec3{X: float32(runnerW*0.5 + 0.05), Y: float32(y + 0.022), Z: float32(frontZ + 0.028)},
				0.024, 0.024,
			)
			y += h
		}
		return y
	}
}

// -----------------------------------------------------------------------------
// Preset 1: Royal Gothic King's Throne
// -----------------------------------------------------------------------------

func mthrBuildRoyalThrone(baseY float64, rng *mthrRNG, frame, cushion, trim *mthrSubmesh) {
	seatW := 0.96
	seatD := 0.78
	seatY := baseY + 0.56
	backH := 1.92
	backZ := -seatD*0.5 + 0.07

	// Carved plinth base and corner lion-claw feet.
	frame.addTaperedBox(0, baseY, 0.0, seatW+0.08, seatD+0.06, seatW, seatD, 0.14)
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			fx := sx * (seatW*0.5 - 0.04)
			fz := sz * (seatD*0.5 - 0.04)
			frame.addBox(fx, baseY+0.28, fz, 0.13, 0.56, 0.13)
			// Claw foot pad and gold collar ring.
			trim.addTaperedBox(fx, baseY, fz+sz*0.02, 0.16, 0.18, 0.12, 0.13, 0.09)
			trim.addBox(fx, baseY+0.16, fz, 0.145, 0.032, 0.145)
			trim.addBox(fx, baseY+0.48, fz, 0.145, 0.032, 0.145)
		}
	}

	// Front and side carved apron panels beneath seat.
	frame.addBox(0, baseY+0.34, seatD*0.5-0.06, seatW-0.16, 0.36, 0.07)
	trim.addBox(0, baseY+0.34, seatD*0.5-0.015, seatW-0.30, 0.22, 0.025)
	for _, sx := range []float64{-1, 1} {
		frame.addBox(sx*(seatW*0.5-0.05), baseY+0.34, 0, 0.07, 0.36, seatD-0.18)
	}

	// Seat deck and plush bevelled velvet seat cushion.
	frame.addBox(0, seatY-0.04, 0, seatW+0.04, 0.08, seatD+0.02)
	trim.addBox(0, seatY-0.005, seatD*0.5+0.01, seatW+0.06, 0.026, 0.026)
	cushion.addCushion(0, seatY+0.075, 0.03, seatW-0.14, 0.14, seatD-0.14, 0.035)
	// Gold piping along cushion edge.
	trim.addBox(0, seatY+0.012, seatD*0.5-0.05, seatW-0.16, 0.018, 0.018)

	// Carved scroll armrests with baluster supports and sculpted lion-head finials.
	armY := seatY + 0.34
	for _, sx := range []float64{-1, 1} {
		ax := sx * (seatW*0.5 - 0.02)
		// Rear and front turned armrest posts.
		frame.addCylinder(ax, seatY, seatD*0.5-0.10, 0.055, 0.048, 0.32, 12)
		trim.addCylinder(ax, seatY+0.13, seatD*0.5-0.10, 0.064, 0.064, 0.04, 12)
		frame.addBox(ax, seatY+0.16, -0.02, 0.07, 0.32, seatD-0.28)
		// Armrest rail and plush elbow pad.
		frame.addBox(ax, armY, 0.02, 0.13, 0.07, seatD-0.04)
		cushion.addCushion(ax, armY+0.05, -0.02, 0.095, 0.045, seatD-0.28, 0.016)
		// Sculpted gold scroll/lion-head front terminal.
		trim.addPrism(ax, armY-0.04, seatD*0.5+0.01, 0.072, 0.064, 0.12, 10, 0)
		trim.addCylinder(ax, armY+0.01, seatD*0.5+0.04, 0.048, 0.032, 0.06, 10)
	}

	// Towering pointed gothic backrest frame.
	backTopY := seatY + backH
	frame.addBox(0, seatY+backH*0.44, backZ, seatW-0.06, backH*0.88, 0.10)
	// Fluted vertical side pilasters crowned with gothic pinnacles.
	for _, sx := range []float64{-1, 1} {
		px := sx * (seatW*0.5 - 0.03)
		frame.addBox(px, seatY+backH*0.48, backZ+0.02, 0.13, backH*0.96, 0.14)
		trim.addBox(px, seatY+backH*0.48, backZ+0.095, 0.045, backH*0.86, 0.022)
		// Pinnacle spire on each side post.
		frame.addSpire(px, seatY+backH*0.96, backZ+0.02, 0.085, 0.36, 4, math.Pi/4, 0, 0)
		trim.addPrism(px, seatY+backH*0.96+0.34, backZ+0.02, 0.032, 0.02, 0.06, 8, 0)
	}

	// Pointed gothic gable and lancet arch tracery.
	frame.addArch(0, seatY+backH*0.72, backZ+0.02, seatW-0.12, 0.56, 0.13, 0.10, 10, true)
	trim.addArch(0, seatY+backH*0.72, backZ+0.085, seatW-0.18, 0.50, 0.04, 0.042, 10, true)

	// Velvet tufted backrest cushion with decorative gold studs.
	cushion.addCushion(0, seatY+backH*0.44, backZ+0.075, seatW-0.24, backH*0.74, 0.08, 0.025)
	for row := 0; row < 4; row++ {
		ty := seatY + 0.30 + float64(row)*0.30
		for _, sx := range []float64{-0.22, 0.0, 0.22} {
			jitter := (rng.float64() - 0.5) * 0.004
			trim.addPrism(sx+jitter, ty-0.015, backZ+0.118, 0.018, 0.012, 0.028, 6, 0)
		}
	}

	// Regal gold crown crest finial atop the gothic gable.
	crownY := backTopY + 0.24
	trim.addRing(0, crownY, backZ+0.03, 0.18, 0.13, 0.09, 16)
	for i := 0; i < 5; i++ {
		ang := -math.Pi*0.42 + float64(i)*math.Pi*0.21
		cx := math.Sin(ang) * 0.155
		cz := backZ + 0.03 + math.Cos(ang)*0.07
		h := 0.14
		if i == 2 {
			h = 0.21
		}
		trim.addSpire(cx, crownY+0.08, cz, 0.034, h, 4, math.Pi/4, 0, 0)
	}
	// Royal orb and cross finial at crown apex.
	trim.addPrism(0, crownY+0.26, backZ+0.03, 0.045, 0.045, 0.07, 10, 0)
	trim.addBox(0, crownY+0.36, backZ+0.03, 0.024, 0.12, 0.024)
	trim.addBox(0, crownY+0.38, backZ+0.03, 0.085, 0.024, 0.024)
}

// -----------------------------------------------------------------------------
// Preset 2: Darklord Obsidian Blade Throne
// -----------------------------------------------------------------------------

func mthrBuildDarklordThrone(baseY float64, rng *mthrRNG, frame, cushion, trim, glow *mthrSubmesh) {
	seatW := 1.04
	seatD := 0.84
	seatY := baseY + 0.58
	backZ := -seatD*0.5 + 0.08

	// Heavy angular beveled obsidian pedestal base.
	frame.addTaperedBox(0, baseY, 0.0, seatW+0.20, seatD+0.16, seatW, seatD, 0.54)
	// Glowing ember rune crevices cut across the seat pedestal.
	glow.addBox(0, baseY+0.27, seatD*0.5+0.035, seatW*0.64, 0.035, 0.024)
	glow.addBox(0, baseY+0.27, seatD*0.5+0.035, 0.035, 0.30, 0.024)

	// Jagged armor corner buttresses.
	for _, sx := range []float64{-1, 1} {
		fx := sx * (seatW*0.5 + 0.04)
		frame.addTaperedBox(fx, baseY, 0.04, 0.18, seatD+0.12, 0.12, seatD-0.08, 0.64)
		trim.addSpire(fx, baseY+0.64, seatD*0.5+0.02, 0.065, 0.26, 4, math.Pi/4, 0, 0.25)
	}

	// Seat plate and dark leather/velvet pad.
	frame.addBox(0, seatY, 0, seatW+0.06, 0.08, seatD+0.04)
	cushion.addCushion(0, seatY+0.065, 0.04, seatW-0.18, 0.09, seatD-0.18, 0.022)

	// Horned spiked armrests.
	armY := seatY + 0.34
	for _, sx := range []float64{-1, 1} {
		ax := sx * (seatW*0.5 + 0.02)
		frame.addBox(ax, seatY+0.16, 0.0, 0.14, 0.34, seatD-0.06)
		frame.addTaperedBox(ax, armY-0.02, 0.06, 0.16, seatD+0.08, 0.12, seatD-0.04, 0.08)
		// Forward-jutting obsidian horn spike.
		trim.addSpire(ax, armY+0.02, seatD*0.5+0.06, 0.055, 0.32, 4, math.Pi/4, sx*0.18, 0.68)
		// Glowing seam along outer armrest.
		glow.addBox(ax+sx*0.072, seatY+0.18, 0.02, 0.018, 0.03, seatD-0.22)
	}

	// Monolithic jagged central backrest spine.
	frame.addTaperedBox(0, seatY, backZ, seatW-0.04, 0.18, seatW*0.54, 0.12, 1.88)
	cushion.addCushion(0, seatY+0.66, backZ+0.095, seatW-0.34, 1.12, 0.065, 0.02)
	// Vertical glowing rune fissure running up the spine.
	glow.addBox(0, seatY+0.96, backZ+0.09, 0.032, 1.48, 0.028)
	for i := 0; i < 4; i++ {
		ry := seatY + 0.38 + float64(i)*0.34
		glow.addBox(0, ry, backZ+0.092, 0.24-float64(i)*0.03, 0.024, 0.024)
	}

	// Splayed fan of jagged iron and obsidian blades radiating behind the backrest.
	const bladeCount = 11
	for i := 0; i < bladeCount; i++ {
		t := float64(i)/float64(bladeCount-1)*2.0 - 1.0 // -1 .. +1
		ang := t * 0.88                                 // fan angle in radians
		jitterLen := (rng.float64() - 0.5) * 0.16
		centerBoost := 1.0 - math.Abs(t)*0.34
		bladeLen := 1.65*centerBoost + 0.72 + jitterLen
		dirX := math.Sin(ang)
		dirY := math.Cos(ang)
		dirZ := -0.14 - math.Abs(t)*0.10
		bx := t * 0.34
		by := seatY + 0.55
		bz := backZ - 0.08

		target := trim
		if i%2 == 0 {
			target = frame
		}
		target.addBlade(bx, by, bz, dirX, dirY, dirZ, bladeLen, 0.15, 0.048)

		// Glowing ember edge vein on inner alternating blades.
		if i%2 == 1 {
			glow.addBlade(bx, by, bz+0.022, dirX, dirY, dirZ, bladeLen*0.62, 0.032, 0.018)
		}
	}

	// Crown of three jagged obsidian horns at the apex.
	trim.addSpire(0, seatY+1.84, backZ+0.02, 0.09, 0.58, 4, math.Pi/4, 0, -0.08)
	for _, sx := range []float64{-1, 1} {
		trim.addSpire(sx*0.24, seatY+1.74, backZ+0.01, 0.07, 0.44, 4, math.Pi/4, sx*0.32, -0.06)
	}
}

// -----------------------------------------------------------------------------
// Preset 3: Dwarven Monolithic Carved Stone King's Throne
// -----------------------------------------------------------------------------

func mthrBuildStoneThrone(baseY float64, rng *mthrRNG, frame, cushion, trim, glow *mthrSubmesh) {
	seatW := 1.18
	seatD := 0.92
	seatY := baseY + 0.58
	backZ := -seatD*0.5 + 0.14

	// Massive battered granite block base.
	frame.addTaperedBox(0, baseY, 0.0, seatW+0.24, seatD+0.18, seatW+0.08, seatD+0.06, 0.56)
	// Geometric dwarven bronze relief band on front base.
	trim.addBox(0, baseY+0.28, seatD*0.5+0.075, seatW-0.12, 0.14, 0.035)
	for i := -2; i <= 2; i++ {
		trim.addBox(float64(i)*0.22, baseY+0.28, seatD*0.5+0.095, 0.11, 0.24, 0.025)
	}

	// Recessed seat slab with woven cushion.
	frame.addBox(0, seatY, 0.02, seatW+0.10, 0.10, seatD+0.06)
	cushion.addCushion(0, seatY+0.07, 0.06, seatW-0.30, 0.08, seatD-0.28, 0.02)

	// Heavy monolithic block armrests with stepped bronze cap plates.
	armY := seatY + 0.40
	for _, sx := range []float64{-1, 1} {
		ax := sx * (seatW*0.5 - 0.02)
		frame.addTaperedBox(ax, seatY, 0.04, 0.26, seatD+0.04, 0.22, seatD-0.02, 0.40)
		// Carved bronze arm cap and front geometric medallion.
		trim.addBox(ax, armY+0.02, 0.04, 0.24, 0.04, seatD)
		trim.addBox(ax, seatY+0.20, seatD*0.5+0.055, 0.16, 0.26, 0.03)
		// Recessed glowing dwarven forge rune on front of each armrest.
		glow.addBox(ax, seatY+0.20, seatD*0.5+0.074, 0.05, 0.14, 0.016)
	}

	// Towering stepped granite monolithic backrest.
	backH := 1.72
	frame.addTaperedBox(0, seatY, backZ, seatW+0.12, 0.32, seatW-0.06, 0.24, backH)
	// Stepped dwarven ziggurat crown atop the backrest.
	frame.addBox(0, seatY+backH+0.12, backZ, seatW*0.74, 0.24, 0.26)
	frame.addBox(0, seatY+backH+0.32, backZ, seatW*0.44, 0.18, 0.24)
	trim.addBox(0, seatY+backH+0.43, backZ, seatW*0.48, 0.05, 0.26)

	// Carved geometric bronze relief frame and central dwarven crest on backrest.
	trim.addBox(0, seatY+backH*0.50, backZ+0.15, seatW-0.32, 0.06, 0.04)
	trim.addBox(0, seatY+backH*0.84, backZ+0.14, seatW-0.32, 0.06, 0.04)
	for _, sx := range []float64{-1, 1} {
		trim.addBox(sx*(seatW*0.5-0.18), seatY+backH*0.66, backZ+0.145, 0.06, backH*0.66, 0.04)
	}
	// Central diamond bronze medallion with subtle seed-driven relief bars.
	trim.addPrism(0, seatY+backH*0.64, backZ+0.145, 0.22, 0.22, 0.05, 4, 0)
	glow.addPrism(0, seatY+backH*0.64, backZ+0.175, 0.09, 0.09, 0.025, 4, 0)
	for i := 0; i < 3; i++ {
		w := 0.16 + float64(i)*0.08 + (rng.float64()-0.5)*0.02
		trim.addBox(0, seatY+0.28+float64(i)*0.16, backZ+0.155, w, 0.04, 0.03)
	}
}

// -----------------------------------------------------------------------------
// Preset 4: Baroque Gilded Palace Throne
// -----------------------------------------------------------------------------

func mthrBuildBaroqueThrone(baseY float64, rng *mthrRNG, frame, cushion, trim *mthrSubmesh) {
	seatW := 1.00
	seatD := 0.80
	seatY := baseY + 0.56
	backZ := -seatD*0.5 + 0.07

	// Four curved cabriole-style gilded legs with scrolled knees and paw feet.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			lx := sx * (seatW*0.5 - 0.06)
			lz := sz * (seatD*0.5 - 0.06)
			p0 := math3d.Vec3{X: float32(lx), Y: float32(baseY + 0.04), Z: float32(lz)}
			p1 := math3d.Vec3{X: float32(lx + sx*0.04), Y: float32(baseY + 0.28), Z: float32(lz + sz*0.04)}
			p2 := math3d.Vec3{X: float32(lx), Y: float32(seatY - 0.04), Z: float32(lz)}
			frame.addOrientedBox(p0, p1, 0.085, 0.085)
			frame.addOrientedBox(p1, p2, 0.10, 0.10)
			trim.addPrism(lx, baseY, lz, 0.075, 0.055, 0.06, 10, 0)
			trim.addPrism(lx+sx*0.03, baseY+0.26, lz+sz*0.03, 0.065, 0.065, 0.07, 8, 0)
		}
	}

	// Ornate gilded seat rail with central rococo cartouche shell.
	frame.addBox(0, seatY-0.06, 0, seatW, 0.14, seatD)
	trim.addBox(0, seatY-0.06, seatD*0.5+0.015, seatW-0.16, 0.08, 0.03)
	trim.addPrism(0, seatY-0.11, seatD*0.5+0.03, 0.12, 0.08, 0.11, 8, 0)

	// Deep plush tufted palace seat cushion.
	cushion.addCushion(0, seatY+0.085, 0.02, seatW-0.10, 0.17, seatD-0.10, 0.045)

	// Gilded scrolled armrests with upholstered manchette pads.
	armY := seatY + 0.34
	for _, sx := range []float64{-1, 1} {
		ax := sx * (seatW*0.5 - 0.01)
		p0 := math3d.Vec3{X: float32(ax), Y: float32(seatY), Z: float32(seatD*0.5 - 0.12)}
		p1 := math3d.Vec3{X: float32(ax + sx*0.04), Y: float32(armY - 0.02), Z: float32(seatD*0.5 - 0.04)}
		frame.addOrientedBox(p0, p1, 0.075, 0.075)
		frame.addBox(ax+sx*0.02, armY, -0.02, 0.11, 0.065, seatD-0.10)
		cushion.addCushion(ax+sx*0.02, armY+0.048, -0.02, 0.095, 0.045, seatD-0.30, 0.018)
		trim.addCylinder(ax+sx*0.03, armY-0.03, seatD*0.5-0.02, 0.058, 0.058, 0.09, 12)
	}

	// Tall curved baroque oval/medallion backrest with gilded volute frame.
	backH := 1.66
	frame.addBox(0, seatY+backH*0.42, backZ, seatW-0.04, backH*0.82, 0.09)
	frame.addArch(0, seatY+backH*0.66, backZ+0.01, seatW-0.04, 0.44, 0.10, 0.11, 14, false)
	trim.addArch(0, seatY+backH*0.66, backZ+0.06, seatW-0.08, 0.42, 0.045, 0.055, 14, false)
	for _, sx := range []float64{-1, 1} {
		frame.addCylinder(sx*(seatW*0.5-0.02), seatY, backZ+0.02, 0.065, 0.055, backH*0.80, 12)
		// Gilded side volute scrolls.
		trim.addPrism(sx*(seatW*0.5+0.04), seatY+backH*0.76, backZ+0.02, 0.085, 0.065, 0.16, 10, 0)
	}

	// Plush velvet backrest with gilded button tufts.
	cushion.addCushion(0, seatY+backH*0.46, backZ+0.065, seatW-0.22, backH*0.74, 0.09, 0.032)
	for row := 0; row < 3; row++ {
		ty := seatY + 0.34 + float64(row)*0.32
		for _, sx := range []float64{-0.20, 0.0, 0.20} {
			jitter := (rng.float64() - 0.5) * 0.004
			trim.addPrism(sx+jitter, ty-0.015, backZ+0.112, 0.018, 0.012, 0.024, 6, 0)
		}
	}

	// Sunburst/crown baroque cresting at top of medallion arch.
	crestY := seatY + backH*0.66 + 0.44
	trim.addPrism(0, crestY-0.04, backZ+0.03, 0.16, 0.12, 0.18, 10, 0)
	for i := -3; i <= 3; i++ {
		ang := float64(i) * 0.24
		trim.addBlade(0, crestY+0.04, backZ+0.03, math.Sin(ang), math.Cos(ang), 0, 0.28-math.Abs(float64(i))*0.025, 0.042, 0.018)
	}
}

// -----------------------------------------------------------------------------
// Preset 5: Frozen Glacier Ice Throne
// -----------------------------------------------------------------------------

func mthrBuildIceThrone(baseY float64, rng *mthrRNG, frame, cushion, trim, glow *mthrSubmesh) {
	seatW := 1.06
	seatD := 0.86
	seatY := baseY + 0.58
	backZ := -seatD*0.5 + 0.10

	// Faceted glacier crystal plinth base.
	frame.addPrism(0, baseY, 0.02, 0.72, 0.62, 0.56, 8, math.Pi/8)
	// Flanking base ice crystal clusters.
	for _, sx := range []float64{-1, 1} {
		for k := 0; k < 3; k++ {
			angX := sx * (0.20 + float64(k)*0.12 + rng.float64()*0.06)
			angZ := (float64(k) - 1.0) * 0.22
			frame.addSpire(sx*(seatW*0.5+0.04), baseY, -0.18+float64(k)*0.22, 0.11, 0.46+float64(k)*0.12, 6, float64(k)*0.5, angX, angZ)
		}
	}

	// Smooth frosted ice seat slab with bevelled frost cushion.
	frame.addTaperedBox(0, seatY-0.04, 0.04, seatW+0.08, seatD+0.04, seatW-0.02, seatD-0.04, 0.10)
	cushion.addCushion(0, seatY+0.08, 0.04, seatW-0.22, 0.08, seatD-0.20, 0.024)

	// Jagged crystalline ice-shard armrests.
	for _, sx := range []float64{-1, 1} {
		ax := sx * (seatW*0.5 + 0.02)
		frame.addTaperedBox(ax, seatY-0.02, 0.04, 0.18, seatD-0.06, 0.12, seatD-0.16, 0.36)
		// Forward-angled ice shard tips.
		trim.addSpire(ax, seatY+0.26, seatD*0.5-0.04, 0.085, 0.42, 6, 0.3, sx*0.24, 0.55)
		frame.addSpire(ax+sx*0.04, seatY+0.12, 0.0, 0.095, 0.48, 6, 0.8, sx*0.38, 0.10)
	}

	// Towering cluster of jagged ice-shard spires forming the backrest.
	shards := []struct {
		x, z, r, h, tiltX, tiltZ float64
		isTrim                   bool
	}{
		{0.00, backZ - 0.02, 0.22, 2.35, 0.00, -0.06, false},
		{-0.22, backZ, 0.18, 2.02, -0.14, -0.04, true},
		{0.22, backZ, 0.18, 2.05, 0.14, -0.04, true},
		{-0.42, backZ + 0.04, 0.16, 1.62, -0.26, 0.02, false},
		{0.42, backZ + 0.04, 0.16, 1.66, 0.26, 0.02, false},
		{-0.58, backZ + 0.10, 0.13, 1.18, -0.40, 0.08, true},
		{0.58, backZ + 0.10, 0.13, 1.22, 0.40, 0.08, true},
	}
	for i, sh := range shards {
		jitterH := (rng.float64() - 0.5) * 0.12
		target := frame
		if sh.isTrim {
			target = trim
		}
		target.addSpire(sh.x, seatY-0.04, sh.z, sh.r, sh.h+jitterH, 6, float64(i)*0.45, sh.tiltX, sh.tiltZ)
	}

	// Pale glowing frost core crystal embedded in the heart of the backrest and base veins.
	coreY := seatY + 0.96
	glow.addSpire(0, coreY, backZ+0.14, 0.15, 0.44, 6, 0, 0, 0)
	glow.addSpire(0, coreY, backZ+0.14, 0.15, -0.36, 6, 0, 0, 0)
	// Radiating frost veins.
	for _, sx := range []float64{-1, 1} {
		glow.addOrientedBox(
			math3d.Vec3{X: 0, Y: float32(coreY), Z: float32(backZ + 0.12)},
			math3d.Vec3{X: float32(sx * 0.34), Y: float32(coreY + 0.32), Z: float32(backZ + 0.08)},
			0.032, 0.022,
		)
	}
	glow.addPrism(0, baseY+0.14, seatD*0.5-0.02, 0.10, 0.06, 0.24, 6, 0)
}

// -----------------------------------------------------------------------------
// Preset 6: Sci-Fi Galactic Emperor Command Throne
// -----------------------------------------------------------------------------

func mthrBuildScifiThrone(baseY float64, rng *mthrRNG, frame, cushion, trim, glow *mthrSubmesh) {
	seatW := 0.98
	seatD := 0.84
	seatY := baseY + 0.62
	backZ := -seatD*0.5 + 0.08

	// Sleek tapered central command swivel column with glowing collar.
	frame.addPrism(0, baseY, 0.0, 0.54, 0.34, 0.58, 12, 0)
	trim.addRing(0, baseY+0.06, 0.0, 0.58, 0.46, 0.05, 16)
	glow.addRing(0, baseY+0.30, 0.0, 0.44, 0.39, 0.032, 16)
	trim.addRing(0, baseY+0.54, 0.0, 0.38, 0.30, 0.05, 16)

	// Swept angular alloy seat cradle and ergonomic segmented cushion.
	frame.addTaperedBox(0, seatY-0.06, 0.02, seatW+0.10, seatD+0.08, seatW, seatD, 0.12)
	cushion.addCushion(0, seatY+0.08, 0.04, seatW-0.20, 0.09, seatD-0.18, 0.024)
	// Front thigh bolster.
	cushion.addCushion(0, seatY+0.07, seatD*0.5-0.06, seatW-0.22, 0.08, 0.14, 0.022)

	// Cantilevered holo-control armrests with glowing display consoles.
	armY := seatY + 0.32
	for _, sx := range []float64{-1, 1} {
		ax := sx * (seatW*0.5 + 0.08)
		// Swept diagonal strut supporting armrest.
		frame.addOrientedBox(
			math3d.Vec3{X: float32(sx * (seatW * 0.44)), Y: float32(seatY - 0.02), Z: -0.10},
			math3d.Vec3{X: float32(ax), Y: float32(armY - 0.02), Z: 0.08},
			0.11, 0.24,
		)
		// Wide armrest console deck.
		frame.addBox(ax, armY, 0.06, 0.22, 0.07, seatD+0.04)
		trim.addBox(ax+sx*0.105, armY, 0.06, 0.025, 0.075, seatD+0.06)
		// Glowing control keypad surface.
		glow.addBox(ax, armY+0.040, 0.24, 0.14, 0.012, 0.24)
		// Floating angled holographic command screen above each armrest.
		holoY := armY + 0.18 + (rng.float64()-0.5)*0.01
		glow.addOrientedBox(
			math3d.Vec3{X: float32(ax - sx*0.02), Y: float32(holoY - 0.08), Z: 0.34},
			math3d.Vec3{X: float32(ax - sx*0.06), Y: float32(holoY + 0.10), Z: 0.28},
			0.20, 0.012,
		)
	}

	// Swept-back high command shell with segmented armored spine and winged headrest.
	backH := 1.62
	frame.addOrientedBox(
		math3d.Vec3{X: 0, Y: float32(seatY + 0.02), Z: float32(backZ)},
		math3d.Vec3{X: 0, Y: float32(seatY + backH), Z: float32(backZ - 0.22)},
		seatW*0.76, 0.14,
	)
	// Segmented ergonomic backrest pads.
	for i := 0; i < 3; i++ {
		t := 0.22 + float64(i)*0.24
		py := seatY + t*backH
		pz := backZ - t*0.22 + 0.09
		cushion.addCushion(0, py, pz, seatW*0.58-float64(i)*0.04, 0.28, 0.075, 0.02)
	}
	// Outer armored alloy wing fins flanking the backrest.
	for _, sx := range []float64{-1, 1} {
		frame.addOrientedBox(
			math3d.Vec3{X: float32(sx * 0.44), Y: float32(seatY + 0.18), Z: float32(backZ + 0.02)},
			math3d.Vec3{X: float32(sx * 0.56), Y: float32(seatY + backH*0.92), Z: float32(backZ - 0.16)},
			0.12, 0.18,
		)
		// Glowing vertical energy strips along the wings.
		glow.addOrientedBox(
			math3d.Vec3{X: float32(sx * 0.42), Y: float32(seatY + 0.24), Z: float32(backZ + 0.10)},
			math3d.Vec3{X: float32(sx * 0.53), Y: float32(seatY + backH*0.86), Z: float32(backZ - 0.07)},
			0.028, 0.022,
		)
		// Headrest telemetry wings.
		trim.addBox(sx*0.36, seatY+backH*0.86, backZ-0.14, 0.24, 0.22, 0.07)
	}
	// Rear segmented spine ribs and glowing core strip.
	for i := 0; i < 5; i++ {
		t := 0.16 + float64(i)*0.16
		ry := seatY + t*backH
		rz := backZ - t*0.22 - 0.09
		trim.addBox(0, ry, rz, 0.26-float64(i)*0.02, 0.08, 0.08)
	}
	glow.addOrientedBox(
		math3d.Vec3{X: 0, Y: float32(seatY + 0.18), Z: float32(backZ - 0.11)},
		math3d.Vec3{X: 0, Y: float32(seatY + backH*0.92), Z: float32(backZ - 0.31)},
		0.045, 0.03,
	)
}

// -----------------------------------------------------------------------------
// Optional Canopy / Baldachin Backdrop
// -----------------------------------------------------------------------------

func mthrBuildCanopy(preset string, baseY float64, frame, cushion, trim, glow *mthrSubmesh) {
	w := 2.16
	d := 1.56
	h := 3.10
	zCenter := -0.06

	if preset == "scifi" {
		// Sleek holographic arch canopy overhead.
		for _, sx := range []float64{-1, 1} {
			frame.addOrientedBox(
				math3d.Vec3{X: float32(sx * (w * 0.5)), Y: float32(baseY), Z: float32(zCenter - d*0.35)},
				math3d.Vec3{X: float32(sx * (w * 0.44)), Y: float32(baseY + h), Z: float32(zCenter - d*0.18)},
				0.14, 0.22,
			)
			glow.addOrientedBox(
				math3d.Vec3{X: float32(sx * (w*0.5 - 0.08)), Y: float32(baseY + 0.12), Z: float32(zCenter - d*0.35)},
				math3d.Vec3{X: float32(sx * (w*0.44 - 0.08)), Y: float32(baseY + h - 0.08), Z: float32(zCenter - d*0.18)},
				0.03, 0.03,
			)
		}
		frame.addBox(0, baseY+h, zCenter, w*0.96, 0.16, d*0.72)
		glow.addBox(0, baseY+h-0.085, zCenter+0.12, w*0.74, 0.025, 0.18)
		return
	}

	// Four corner columns supporting a royal/baroque baldachin roof.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			px := sx * (w * 0.5)
			pz := zCenter + sz*(d*0.5)
			frame.addBox(px, baseY+0.10, pz, 0.20, 0.20, 0.20)
			frame.addCylinder(px, baseY+0.20, pz, 0.075, 0.062, h-0.38, 12)
			trim.addCylinder(px, baseY+0.20, pz, 0.095, 0.082, 0.08, 12)
			trim.addCylinder(px, baseY+h-0.22, pz, 0.082, 0.105, 0.12, 12)
		}
	}

	// Molded cornice pelmet and stepped baldachin canopy roof.
	roofY := baseY + h - 0.10
	frame.addBox(0, roofY, zCenter, w+0.24, 0.16, d+0.24)
	trim.addBox(0, roofY+0.09, zCenter, w+0.30, 0.06, d+0.30)
	cushion.addTaperedBox(0, roofY+0.12, zCenter, w+0.12, d+0.12, w*0.42, d*0.42, 0.42)
	// Crowned finial atop canopy roof.
	trim.addPrism(0, roofY+0.54, zCenter, 0.16, 0.10, 0.16, 8, 0)
	trim.addSpire(0, roofY+0.70, zCenter, 0.06, 0.26, 4, math.Pi/4, 0, 0)

	// Velvet backdrop hanging behind the throne and draped side curtains.
	cushion.addBox(0, baseY+(h-0.16)*0.5, zCenter-d*0.5+0.05, w-0.16, h-0.16, 0.05)
	trim.addBox(0, roofY-0.12, zCenter+d*0.5+0.02, w-0.06, 0.14, 0.04)
	for _, sx := range []float64{-1, 1} {
		// Draped front corner curtains gathered mid-height.
		cx := sx * (w*0.5 - 0.12)
		cz := zCenter + d*0.5 - 0.06
		cushion.addTaperedBox(cx, baseY+0.02, cz, 0.26, 0.14, 0.14, 0.10, (h-0.24)*0.48)
		cushion.addTaperedBox(cx, baseY+0.02+(h-0.24)*0.48, cz, 0.14, 0.10, 0.28, 0.14, (h-0.24)*0.52)
		// Gold curtain tieback sash.
		trim.addRing(cx, baseY+0.02+(h-0.24)*0.48, cz, 0.11, 0.075, 0.05, 10)
	}
}

// -----------------------------------------------------------------------------
// Optional Flanking Fire Braziers / Pillars
// -----------------------------------------------------------------------------

func mthrBuildBraziers(preset string, baseY float64, rng *mthrRNG, frame, trim, dais, glow *mthrSubmesh) {
	xOff := 1.38
	zOff := 0.56
	brazierBaseY := baseY
	if baseY > 0.20 {
		// Seat braziers on the middle dais terrace for a regal flanking silhouette.
		brazierBaseY = baseY - 0.16
		xOff = 1.32
		zOff = 0.62
	}

	for _, sx := range []float64{-1, 1} {
		bx := sx * xOff
		bz := zOff

		if preset == "scifi" {
			// Sleek glowing plasma pylon pillars.
			frame.addPrism(bx, brazierBaseY, bz, 0.22, 0.14, 1.32, 8, 0)
			trim.addRing(bx, brazierBaseY+0.06, bz, 0.25, 0.18, 0.06, 8)
			glow.addCylinder(bx, brazierBaseY+1.32, bz, 0.11, 0.08, 0.36, 12)
			trim.addRing(bx, brazierBaseY+1.34, bz, 0.17, 0.12, 0.04, 12)
			continue
		}

		// Carved stone/metal pedestal stand.
		dais.addTaperedBox(bx, brazierBaseY, bz, 0.44, 0.44, 0.34, 0.34, 0.18)
		frame.addCylinder(bx, brazierBaseY+0.18, bz, 0.14, 0.11, 0.78, 10)
		trim.addRing(bx, brazierBaseY+0.56, bz, 0.16, 0.11, 0.05, 10)

		// Flared fire bowl with metallic rim.
		bowlY := brazierBaseY + 0.96
		trim.addPrism(bx, bowlY, bz, 0.13, 0.28, 0.22, 10, 0)
		trim.addRing(bx, bowlY+0.20, bz, 0.30, 0.23, 0.045, 10)

		// Glowing ember bed and stylized layered flame/frost tongues.
		glow.addPrism(bx, bowlY+0.16, bz, 0.22, 0.16, 0.08, 10, 0)
		for f := 0; f < 5; f++ {
			ang := float64(f)*2.0*math.Pi/5.0 + rng.float64()*0.3
			r := 0.08
			fh := 0.28 + rng.float64()*0.18
			if f == 0 {
				r = 0.0
				fh = 0.44 + rng.float64()*0.10
			}
			fx := bx + math.Cos(ang)*r
			fz := bz + math.Sin(ang)*r
			glow.addSpire(fx, bowlY+0.22, fz, 0.075, fh, 5, ang, math.Cos(ang)*0.12, math.Sin(ang)*0.12)
		}
	}
}

// -----------------------------------------------------------------------------
// Procedural Geometry Primitives
// -----------------------------------------------------------------------------

type mthrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mthrSubmesh) addTri(a, b, c math3d.Vec3, ua, ub, uc math3d.Vec2) {
	ab := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	ac := math3d.Vec3{X: c.X - a.X, Y: c.Y - a.Y, Z: c.Z - a.Z}
	n := mthrCross(ab, ac)
	n = mthrNormalize(n)
	base := uint32(len(m.positions))
	m.positions = append(m.positions, a, b, c)
	m.normals = append(m.normals, n, n, n)
	m.uvs = append(m.uvs, ua, ub, uc)
	m.indices = append(m.indices, base, base+1, base+2)
}

func (m *mthrSubmesh) addQuad(a, b, c, d math3d.Vec3) {
	ab := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
	ac := math3d.Vec3{X: c.X - a.X, Y: c.Y - a.Y, Z: c.Z - a.Z}
	n := mthrNormalize(mthrCross(ab, ac))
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

func (m *mthrSubmesh) addBox(cx, cy, cz, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	x0, x1 := float32(cx-hx), float32(cx+hx)
	y0, y1 := float32(cy-hy), float32(cy+hy)
	z0, z1 := float32(cz-hz), float32(cz+hz)

	p000 := math3d.Vec3{X: x0, Y: y0, Z: z0}
	p100 := math3d.Vec3{X: x1, Y: y0, Z: z0}
	p110 := math3d.Vec3{X: x1, Y: y1, Z: z0}
	p010 := math3d.Vec3{X: x0, Y: y1, Z: z0}
	p001 := math3d.Vec3{X: x0, Y: y0, Z: z1}
	p101 := math3d.Vec3{X: x1, Y: y0, Z: z1}
	p111 := math3d.Vec3{X: x1, Y: y1, Z: z1}
	p011 := math3d.Vec3{X: x0, Y: y1, Z: z1}

	m.addQuad(p001, p101, p111, p011) // +Z
	m.addQuad(p100, p000, p010, p110) // -Z
	m.addQuad(p101, p100, p110, p111) // +X
	m.addQuad(p000, p001, p011, p010) // -X
	m.addQuad(p011, p111, p110, p010) // +Y
	m.addQuad(p000, p100, p101, p001) // -Y
}

func (m *mthrSubmesh) addTaperedBox(cx, y0, cz, sx0, sz0, sx1, sz1, h float64) {
	y1 := y0 + h
	hx0, hz0 := sx0*0.5, sz0*0.5
	hx1, hz1 := sx1*0.5, sz1*0.5

	b00 := math3d.Vec3{X: float32(cx - hx0), Y: float32(y0), Z: float32(cz - hz0)}
	b10 := math3d.Vec3{X: float32(cx + hx0), Y: float32(y0), Z: float32(cz - hz0)}
	b11 := math3d.Vec3{X: float32(cx + hx0), Y: float32(y0), Z: float32(cz + hz0)}
	b01 := math3d.Vec3{X: float32(cx - hx0), Y: float32(y0), Z: float32(cz + hz0)}

	t00 := math3d.Vec3{X: float32(cx - hx1), Y: float32(y1), Z: float32(cz - hz1)}
	t10 := math3d.Vec3{X: float32(cx + hx1), Y: float32(y1), Z: float32(cz - hz1)}
	t11 := math3d.Vec3{X: float32(cx + hx1), Y: float32(y1), Z: float32(cz + hz1)}
	t01 := math3d.Vec3{X: float32(cx - hx1), Y: float32(y1), Z: float32(cz + hz1)}

	m.addQuad(b01, b11, t11, t01) // +Z
	m.addQuad(b10, b00, t00, t10) // -Z
	m.addQuad(b11, b10, t10, t11) // +X
	m.addQuad(b00, b01, t01, t00) // -X
	m.addQuad(t01, t11, t10, t00) // +Y
	m.addQuad(b00, b10, b11, b01) // -Y
}

func (m *mthrSubmesh) addCushion(cx, cy, cz, sx, sy, sz, bevel float64) {
	b := math.Min(bevel, math.Min(sx, math.Min(sy, sz))*0.35)
	if b <= 1e-4 {
		m.addBox(cx, cy, cz, sx, sy, sz)
		return
	}
	yBot := cy - sy*0.5
	yMid0 := yBot + b
	yMid1 := cy + sy*0.5 - b
	m.addTaperedBox(cx, yBot, cz, sx-2*b, sz-2*b, sx, sz, b)
	m.addBox(cx, cy, cz, sx, yMid1-yMid0, sz)
	m.addTaperedBox(cx, yMid1, cz, sx, sz, sx-2*b, sz-2*b, b)
}

func (m *mthrSubmesh) addOrientedBox(p0, p1 math3d.Vec3, w, d float64) {
	axis := math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
	if mthrLen(axis) < 1e-6 {
		return
	}
	fwd := mthrNormalize(axis)
	up := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(fwd.Y)) > 0.95 {
		up = math3d.Vec3{X: 0, Y: 0, Z: 1}
	}
	right := mthrNormalize(mthrCross(up, fwd))
	ortho := mthrNormalize(mthrCross(fwd, right))

	hw := float32(w * 0.5)
	hd := float32(d * 0.5)

	corner := func(p math3d.Vec3, sr, so float32) math3d.Vec3 {
		return math3d.Vec3{
			X: p.X + right.X*sr*hw + ortho.X*so*hd,
			Y: p.Y + right.Y*sr*hw + ortho.Y*so*hd,
			Z: p.Z + right.Z*sr*hw + ortho.Z*so*hd,
		}
	}

	b0 := corner(p0, -1, -1)
	b1 := corner(p0, 1, -1)
	b2 := corner(p0, 1, 1)
	b3 := corner(p0, -1, 1)

	t0 := corner(p1, -1, -1)
	t1 := corner(p1, 1, -1)
	t2 := corner(p1, 1, 1)
	t3 := corner(p1, -1, 1)

	m.addQuad(b0, b1, t1, t0)
	m.addQuad(b1, b2, t2, t1)
	m.addQuad(b2, b3, t3, t2)
	m.addQuad(b3, b0, t0, t3)
	m.addQuad(t0, t1, t2, t3)
	m.addQuad(b3, b2, b1, b0)
}

func (m *mthrSubmesh) addCylinder(cx, y0, cz, r0, r1, h float64, segs int) {
	m.addPrism(cx, y0, cz, r0, r1, h, segs, 0)
}

func (m *mthrSubmesh) addPrism(cx, y0, cz, r0, r1, h float64, sides int, rotY float64) {
	if sides < 3 || math.Abs(h) < 1e-6 {
		return
	}
	y1 := y0 + h
	if h < 0 {
		y0, y1 = y1, y0
		r0, r1 = r1, r0
	}
	botCenter := math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}
	topCenter := math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)}

	for i := 0; i < sides; i++ {
		a0 := rotY + float64(i)*2.0*math.Pi/float64(sides)
		a1 := rotY + float64(i+1)*2.0*math.Pi/float64(sides)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		b0 := math3d.Vec3{X: float32(cx + c0*r0), Y: float32(y0), Z: float32(cz + s0*r0)}
		b1 := math3d.Vec3{X: float32(cx + c1*r0), Y: float32(y0), Z: float32(cz + s1*r0)}
		t0 := math3d.Vec3{X: float32(cx + c0*r1), Y: float32(y1), Z: float32(cz + s0*r1)}
		t1 := math3d.Vec3{X: float32(cx + c1*r1), Y: float32(y1), Z: float32(cz + s1*r1)}

		m.addQuad(b1, b0, t0, t1)
		if r1 > 1e-5 {
			m.addTri(topCenter, t1, t0, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0, Y: 0})
		}
		if r0 > 1e-5 {
			m.addTri(botCenter, b0, b1, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0})
		}
	}
}

func (m *mthrSubmesh) addSpire(cx, y0, cz, r0, h float64, sides int, rotY, tiltX, tiltZ float64) {
	if sides < 3 || math.Abs(h) < 1e-6 || r0 <= 1e-6 {
		return
	}
	tip := math3d.Vec3{
		X: float32(cx + tiltX*math.Abs(h)),
		Y: float32(y0 + h),
		Z: float32(cz + tiltZ*math.Abs(h)),
	}
	botCenter := math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}

	for i := 0; i < sides; i++ {
		a0 := rotY + float64(i)*2.0*math.Pi/float64(sides)
		a1 := rotY + float64(i+1)*2.0*math.Pi/float64(sides)
		b0 := math3d.Vec3{X: float32(cx + math.Cos(a0)*r0), Y: float32(y0), Z: float32(cz + math.Sin(a0)*r0)}
		b1 := math3d.Vec3{X: float32(cx + math.Cos(a1)*r0), Y: float32(y0), Z: float32(cz + math.Sin(a1)*r0)}
		if h > 0 {
			m.addTri(b1, b0, tip, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})
			m.addTri(botCenter, b0, b1, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0})
		} else {
			m.addTri(b0, b1, tip, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})
			m.addTri(botCenter, b1, b0, math3d.Vec2{X: 0.5, Y: 0.5}, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0})
		}
	}
}

func (m *mthrSubmesh) addRing(cx, y0, cz, rOuter, rInner, h float64, segs int) {
	if segs < 3 || h <= 1e-6 || rOuter <= rInner {
		return
	}
	y1 := y0 + h
	for i := 0; i < segs; i++ {
		a0 := float64(i) * 2.0 * math.Pi / float64(segs)
		a1 := float64(i+1) * 2.0 * math.Pi / float64(segs)
		c0, s0 := math.Cos(a0), math.Sin(a0)
		c1, s1 := math.Cos(a1), math.Sin(a1)

		ob0 := math3d.Vec3{X: float32(cx + c0*rOuter), Y: float32(y0), Z: float32(cz + s0*rOuter)}
		ob1 := math3d.Vec3{X: float32(cx + c1*rOuter), Y: float32(y0), Z: float32(cz + s1*rOuter)}
		ot0 := math3d.Vec3{X: float32(cx + c0*rOuter), Y: float32(y1), Z: float32(cz + s0*rOuter)}
		ot1 := math3d.Vec3{X: float32(cx + c1*rOuter), Y: float32(y1), Z: float32(cz + s1*rOuter)}

		ib0 := math3d.Vec3{X: float32(cx + c0*rInner), Y: float32(y0), Z: float32(cz + s0*rInner)}
		ib1 := math3d.Vec3{X: float32(cx + c1*rInner), Y: float32(y0), Z: float32(cz + s1*rInner)}
		it0 := math3d.Vec3{X: float32(cx + c0*rInner), Y: float32(y1), Z: float32(cz + s0*rInner)}
		it1 := math3d.Vec3{X: float32(cx + c1*rInner), Y: float32(y1), Z: float32(cz + s1*rInner)}

		m.addQuad(ob1, ob0, ot0, ot1) // outer wall
		m.addQuad(ib0, ib1, it1, it0) // inner wall
		m.addQuad(ot1, ot0, it0, it1) // top rim
		m.addQuad(ob0, ob1, ib1, ib0) // bottom rim
	}
}

func (m *mthrSubmesh) addArch(cx, y0, cz, span, rise, depth, thickness float64, segs int, pointed bool) {
	if segs < 4 {
		segs = 4
	}
	halfSpan := span * 0.5
	pts := make([]math3d.Vec3, segs+1)
	for i := 0; i <= segs; i++ {
		t := float64(i) / float64(segs)
		ang := math.Pi * (1.0 - t)
		x := cx + math.Cos(ang)*halfSpan
		var y float64
		if pointed {
			// Pointed gothic arch profile.
			u := 1.0 - math.Abs(2.0*t-1.0)
			y = y0 + rise*math.Pow(u, 0.72)
		} else {
			y = y0 + math.Sin(ang)*rise
		}
		pts[i] = math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(cz)}
	}
	for i := 0; i < segs; i++ {
		m.addOrientedBox(pts[i], pts[i+1], thickness, depth)
	}
}

func (m *mthrSubmesh) addBlade(bx, by, bz, dirX, dirY, dirZ, length, width, thickness float64) {
	dir := mthrNormalize(math3d.Vec3{X: float32(dirX), Y: float32(dirY), Z: float32(dirZ)})
	ref := math3d.Vec3{X: 0, Y: 0, Z: 1}
	if math.Abs(float64(dir.Z)) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	side := mthrNormalize(mthrCross(ref, dir))
	thick := mthrNormalize(mthrCross(dir, side))

	base := math3d.Vec3{X: float32(bx), Y: float32(by), Z: float32(bz)}
	midDist := float32(length * 0.72)
	tipDist := float32(length)
	mid := math3d.Vec3{X: base.X + dir.X*midDist, Y: base.Y + dir.Y*midDist, Z: base.Z + dir.Z*midDist}
	tip := math3d.Vec3{X: base.X + dir.X*tipDist, Y: base.Y + dir.Y*tipDist, Z: base.Z + dir.Z*tipDist}

	diamond := func(center math3d.Vec3, w, t float64) [4]math3d.Vec3 {
		hw, ht := float32(w*0.5), float32(t*0.5)
		return [4]math3d.Vec3{
			{X: center.X + side.X*hw, Y: center.Y + side.Y*hw, Z: center.Z + side.Z*hw},
			{X: center.X + thick.X*ht, Y: center.Y + thick.Y*ht, Z: center.Z + thick.Z*ht},
			{X: center.X - side.X*hw, Y: center.Y - side.Y*hw, Z: center.Z - side.Z*hw},
			{X: center.X - thick.X*ht, Y: center.Y - thick.Y*ht, Z: center.Z - thick.Z*ht},
		}
	}

	bRing := diamond(base, width, thickness)
	mRing := diamond(mid, width*0.72, thickness*0.72)

	for i := 0; i < 4; i++ {
		ni := (i + 1) % 4
		m.addQuad(bRing[i], bRing[ni], mRing[ni], mRing[i])
		m.addTri(mRing[i], mRing[ni], tip, math3d.Vec2{X: 0, Y: 0}, math3d.Vec2{X: 1, Y: 0}, math3d.Vec2{X: 0.5, Y: 1})
	}
	m.addQuad(bRing[3], bRing[2], bRing[1], bRing[0])
}

// -----------------------------------------------------------------------------
// Math, Color, PRNG & File Helpers
// -----------------------------------------------------------------------------

type mthrRNG struct {
	state uint64
}

func mthrNewRNG(seed int64) *mthrRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x2545f4914f6cdd1d
	}
	return &mthrRNG{state: s}
}

func (r *mthrRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *mthrRNG) float64() float64 {
	return float64(r.nextU64()>>11) / float64(1<<53)
}

func mthrCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mthrLen(v math3d.Vec3) float64 {
	return math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
}

func mthrNormalize(v math3d.Vec3) math3d.Vec3 {
	l := mthrLen(v)
	if l < 1e-8 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mthrHexRGB(hex string) [3]float64 {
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

func mthrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mthrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshthrone-*.tmp")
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
