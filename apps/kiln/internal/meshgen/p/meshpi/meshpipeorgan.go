package meshpi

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

const (
	mporgDefaultStyle   = "cathedral"
	mporgDefaultWidth   = 4.8
	mporgDefaultDepth   = 2.2
	mporgDefaultHeight  = 6.4
	mporgDefaultPipes   = 35
	mporgDefaultManuals = 3
	mporgDefaultLit     = true
	mporgDefaultSeed    = int64(1)

	mporgMinDim     = 0.5
	mporgMaxDim     = 30.0
	mporgMinPipes   = 9
	mporgMaxPipes   = 81
	mporgMinManuals = 1
	mporgMaxManuals = 4
)

var MeshpipeorganCommand = &clikit.Command{
	Name:    "meshpipeorgan",
	Summary: "Generate procedural cathedral, baroque, and haunted-manor pipe organ GLBs with multi-tier flue pipes, console manuals, drawstops, and pedalboard",
	Define:  mporgDefine,
}

type mporgOptions struct {
	Style      string
	Width      float64
	WidthSet   bool
	Depth      float64
	DepthSet   bool
	Height     float64
	HeightSet  bool
	Pipes      int
	PipesSet   bool
	Manuals    int
	ManualsSet bool
	Lit        bool
	Seed       int64
}

type mporgReport struct {
	Output      string     `json:"output,omitempty"`
	Style       string     `json:"style"`
	Width       float64    `json:"width"`
	Depth       float64    `json:"depth"`
	Height      float64    `json:"height"`
	Pipes       int        `json:"pipes"`
	Manuals     int        `json:"manuals"`
	Lit         bool       `json:"lit"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	Materials   []string   `json:"materials"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mporgResult struct {
	clikit.Result
	mporgReport
}

func mporgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		style   string
		width   float64
		depth   float64
		height  float64
		pipes   int
		manuals int
		lit     bool
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&style, "style", mporgDefaultStyle, "organ `style`: cathedral, baroque, or manor")
	fs.Float64Var(&width, "width", mporgDefaultWidth, "overall organ case `width` in meters (0.5..30)")
	fs.Float64Var(&depth, "depth", mporgDefaultDepth, "overall organ case `depth` in meters (0.5..30)")
	fs.Float64Var(&height, "height", mporgDefaultHeight, "overall organ case `height` in meters (0.5..30)")
	fs.IntVar(&pipes, "pipes", mporgDefaultPipes, "number of facade flue `pipes` (9..81)")
	fs.IntVar(&manuals, "manuals", mporgDefaultManuals, "number of stacked keyboard `manuals` (1..4)")
	fs.BoolVar(&lit, "lit", mporgDefaultLit, "enable warm glowing music-desk lamps and candelabra sconces")
	fs.Int64Var(&seed, "seed", mporgDefaultSeed, "deterministic PRNG `seed` for drawstop registration and pipe variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pipeorgan takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pipeorgan needs -o <output.glb>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		switch style {
		case "cathedral", "baroque", "manor":
		default:
			return clikit.Usagef("-style must be cathedral, baroque, or manor, got %q", style)
		}

		if math.IsNaN(width) || math.IsInf(width, 0) || width < mporgMinDim || width > mporgMaxDim {
			return clikit.Usagef("-width must be finite and in [%v, %v], got %v", mporgMinDim, mporgMaxDim, width)
		}
		if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < mporgMinDim || depth > mporgMaxDim {
			return clikit.Usagef("-depth must be finite and in [%v, %v], got %v", mporgMinDim, mporgMaxDim, depth)
		}
		if math.IsNaN(height) || math.IsInf(height, 0) || height < mporgMinDim || height > mporgMaxDim {
			return clikit.Usagef("-height must be finite and in [%v, %v], got %v", mporgMinDim, mporgMaxDim, height)
		}
		if pipes < mporgMinPipes || pipes > mporgMaxPipes {
			return clikit.Usagef("-pipes must be in [%d, %d], got %d", mporgMinPipes, mporgMaxPipes, pipes)
		}
		if manuals < mporgMinManuals || manuals > mporgMaxManuals {
			return clikit.Usagef("-manuals must be in [%d, %d], got %d", mporgMinManuals, mporgMaxManuals, manuals)
		}

		var widthSet, depthSet, heightSet, pipesSet, manualsSet bool
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "width":
				widthSet = true
			case "depth":
				depthSet = true
			case "height":
				heightSet = true
			case "pipes":
				pipesSet = true
			case "manuals":
				manualsSet = true
			}
		})

		opts := mporgOptions{
			Style:      style,
			Width:      width,
			WidthSet:   widthSet,
			Depth:      depth,
			DepthSet:   depthSet,
			Height:     height,
			HeightSet:  heightSet,
			Pipes:      pipes,
			PipesSet:   pipesSet,
			Manuals:    manuals,
			ManualsSet: manualsSet,
			Lit:        lit,
			Seed:       seed,
		}

		rep, err := mporgWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mporgResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "meshpipeorgan"},
			mporgReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (style=%s, pipes=%d, manuals=%d, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Style, rep.Pipes, rep.Manuals, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

// =============================================================================
// Style configuration and PBR palette
// =============================================================================

type mporgConfig struct {
	style   string
	width   float64
	depth   float64
	height  float64
	pipes   int
	manuals int
	lit     bool
	seed    int64
}

func mporgResolveConfig(opts mporgOptions) (mporgConfig, error) {
	style := strings.ToLower(strings.TrimSpace(opts.Style))
	if style == "" {
		style = mporgDefaultStyle
	}
	cfg := mporgConfig{
		style: style,
		lit:   opts.Lit,
		seed:  opts.Seed,
	}
	switch style {
	case "cathedral":
		cfg.width = mporgDefaultWidth
		cfg.depth = mporgDefaultDepth
		cfg.height = mporgDefaultHeight
		cfg.pipes = mporgDefaultPipes
		cfg.manuals = mporgDefaultManuals
	case "baroque":
		cfg.width = 3.8
		cfg.depth = 1.7
		cfg.height = 5.2
		cfg.pipes = 29
		cfg.manuals = 2
	case "manor":
		cfg.width = 2.6
		cfg.depth = 1.4
		cfg.height = 3.6
		cfg.pipes = 19
		cfg.manuals = 2
	default:
		return mporgConfig{}, fmt.Errorf("gen mesh pipeorgan: unsupported style %q", opts.Style)
	}

	if opts.WidthSet || (opts.Width > 0 && opts.Width != mporgDefaultWidth) {
		cfg.width = opts.Width
	}
	if opts.DepthSet || (opts.Depth > 0 && opts.Depth != mporgDefaultDepth) {
		cfg.depth = opts.Depth
	}
	if opts.HeightSet || (opts.Height > 0 && opts.Height != mporgDefaultHeight) {
		cfg.height = opts.Height
	}
	if opts.PipesSet || (opts.Pipes > 0 && opts.Pipes != mporgDefaultPipes) {
		cfg.pipes = opts.Pipes
	}
	if opts.ManualsSet || (opts.Manuals > 0 && opts.Manuals != mporgDefaultManuals) {
		cfg.manuals = opts.Manuals
	}

	if cfg.width < mporgMinDim || cfg.width > mporgMaxDim ||
		cfg.depth < mporgMinDim || cfg.depth > mporgMaxDim ||
		cfg.height < mporgMinDim || cfg.height > mporgMaxDim {
		return mporgConfig{}, fmt.Errorf("gen mesh pipeorgan: dimensions out of bounds (%v x %v x %v)", cfg.width, cfg.depth, cfg.height)
	}
	if cfg.pipes < mporgMinPipes || cfg.pipes > mporgMaxPipes {
		return mporgConfig{}, fmt.Errorf("gen mesh pipeorgan: pipes out of bounds (%d)", cfg.pipes)
	}
	if cfg.manuals < mporgMinManuals || cfg.manuals > mporgMaxManuals {
		return mporgConfig{}, fmt.Errorf("gen mesh pipeorgan: manuals out of bounds (%d)", cfg.manuals)
	}

	return cfg, nil
}

type mporgPalette struct {
	caseworkColor  math3d.Vec4
	caseworkRough  float32
	trimColor      math3d.Vec4
	trimRough      float32
	trimMetal      float32
	pipeTinColor   math3d.Vec4
	pipeTinRough   float32
	pipeTinMetal   float32
	pipeBrassColor math3d.Vec4
	pipeBrassRough float32
	pipeBrassMetal float32
	ivoryColor     math3d.Vec4
	ebonyColor     math3d.Vec4
	pedalWoodColor math3d.Vec4
	velvetColor    math3d.Vec4
	sconceColor    math3d.Vec4
	sconceEmissive math3d.Vec3
}

func mporgPaletteFor(style string, lit bool) mporgPalette {
	pal := mporgPalette{
		caseworkColor:  mporgSRGB(0.24, 0.14, 0.08, 1.0), // dark carved oak
		caseworkRough:  0.54,
		trimColor:      mporgSRGB(0.84, 0.68, 0.28, 1.0), // burnished gold leaf
		trimRough:      0.26,
		trimMetal:      0.88,
		pipeTinColor:   mporgSRGB(0.76, 0.78, 0.80, 1.0), // spotted tin-lead alloy
		pipeTinRough:   0.24,
		pipeTinMetal:   0.92,
		pipeBrassColor: mporgSRGB(0.82, 0.64, 0.28, 1.0), // polished brass pipes
		pipeBrassRough: 0.22,
		pipeBrassMetal: 0.94,
		ivoryColor:     mporgSRGB(0.94, 0.91, 0.82, 1.0), // aged ivory / parchment
		ebonyColor:     mporgSRGB(0.08, 0.07, 0.07, 1.0), // ebony sharps & shadow back
		pedalWoodColor: mporgSRGB(0.42, 0.27, 0.14, 1.0), // oiled oak pedalboard
		velvetColor:    mporgSRGB(0.46, 0.08, 0.11, 1.0), // crimson velvet cushion
		sconceColor:    mporgSRGB(0.95, 0.88, 0.70, 1.0),
	}

	switch style {
	case "baroque":
		pal.caseworkColor = mporgSRGB(0.32, 0.19, 0.10, 1.0) // warm European walnut
		pal.caseworkRough = 0.44
		pal.trimColor = mporgSRGB(0.92, 0.75, 0.30, 1.0) // bright baroque gilding
		pal.trimRough = 0.20
		pal.trimMetal = 0.92
		pal.pipeTinColor = mporgSRGB(0.82, 0.84, 0.86, 1.0)
		pal.pipeTinRough = 0.18
		pal.pipeBrassColor = mporgSRGB(0.88, 0.70, 0.30, 1.0)
		pal.velvetColor = mporgSRGB(0.14, 0.20, 0.44, 1.0) // royal indigo velvet
	case "manor":
		pal.caseworkColor = mporgSRGB(0.14, 0.08, 0.07, 1.0) // dark haunted mahogany
		pal.caseworkRough = 0.58
		pal.trimColor = mporgSRGB(0.54, 0.44, 0.24, 1.0) // tarnished antique brass
		pal.trimRough = 0.38
		pal.trimMetal = 0.80
		pal.pipeTinColor = mporgSRGB(0.46, 0.50, 0.47, 1.0) // weathered verdigris tin
		pal.pipeTinRough = 0.42
		pal.pipeTinMetal = 0.76
		pal.pipeBrassColor = mporgSRGB(0.50, 0.38, 0.22, 1.0) // oxidized bronze pipes
		pal.pipeBrassRough = 0.40
		pal.pipeBrassMetal = 0.82
		pal.ivoryColor = mporgSRGB(0.86, 0.81, 0.68, 1.0) // yellowed ivory
		pal.pedalWoodColor = mporgSRGB(0.24, 0.14, 0.09, 1.0)
		pal.velvetColor = mporgSRGB(0.34, 0.05, 0.10, 1.0) // deep burgundy velvet
	}

	if lit {
		if style == "manor" {
			pal.sconceColor = mporgSRGB(1.0, 0.78, 0.38, 1.0)
			pal.sconceEmissive = math3d.Vec3{X: 1.55, Y: 0.95, Z: 0.28}
		} else {
			pal.sconceColor = mporgSRGB(1.0, 0.90, 0.64, 1.0)
			pal.sconceEmissive = math3d.Vec3{X: 1.75, Y: 1.25, Z: 0.52}
		}
	} else {
		pal.sconceColor = mporgSRGB(0.86, 0.84, 0.76, 1.0)
		pal.sconceEmissive = math3d.Vec3{}
	}

	return pal
}

// =============================================================================
// Submesh accumulator and scene builder
// =============================================================================

type mporgParts struct {
	casework  *mporgSubmesh
	trimGilt  *mporgSubmesh
	pipeTin   *mporgSubmesh
	pipeBrass *mporgSubmesh
	ivory     *mporgSubmesh
	ebony     *mporgSubmesh
	pedalWood *mporgSubmesh
	velvet    *mporgSubmesh
	sconce    *mporgSubmesh
}

func mporgBuildScene(opts mporgOptions) (*scenemodel.Built, mporgReport, error) {
	cfg, err := mporgResolveConfig(opts)
	if err != nil {
		return nil, mporgReport{}, err
	}

	p := &mporgParts{
		casework:  &mporgSubmesh{},
		trimGilt:  &mporgSubmesh{},
		pipeTin:   &mporgSubmesh{},
		pipeBrass: &mporgSubmesh{},
		ivory:     &mporgSubmesh{},
		ebony:     &mporgSubmesh{},
		pedalWood: &mporgSubmesh{},
		velvet:    &mporgSubmesh{},
		sconce:    &mporgSubmesh{},
	}
	rng := mporgNewRNG(cfg.seed)

	switch cfg.style {
	case "cathedral":
		mporgBuildCathedral(cfg, rng, p)
	case "baroque":
		mporgBuildBaroque(cfg, rng, p)
	case "manor":
		mporgBuildManor(cfg, rng, p)
	default:
		return nil, mporgReport{}, fmt.Errorf("gen mesh pipeorgan: unsupported style %q", cfg.style)
	}

	allSubs := []*mporgSubmesh{
		p.casework, p.trimGilt, p.pipeTin, p.pipeBrass,
		p.ivory, p.ebony, p.pedalWood, p.velvet, p.sconce,
	}

	// Ground cleanly at Y = 0.
	minY := math.Inf(1)
	for _, sub := range allSubs {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, sub := range allSubs {
			for i := range sub.positions {
				sub.positions[i].Y += shift
			}
		}
	}

	pal := mporgPaletteFor(cfg.style, cfg.lit)

	type mporgSlot struct {
		name      string
		sub       *mporgSubmesh
		baseColor math3d.Vec4
		roughness float32
		metallic  float32
		emissive  math3d.Vec3
	}

	slots := []mporgSlot{
		{
			name:      "organ_casework",
			sub:       p.casework,
			baseColor: pal.caseworkColor,
			roughness: pal.caseworkRough,
			metallic:  0.04,
		},
		{
			name:      "organ_trim_gilt",
			sub:       p.trimGilt,
			baseColor: pal.trimColor,
			roughness: pal.trimRough,
			metallic:  pal.trimMetal,
		},
		{
			name:      "organ_pipe_tin",
			sub:       p.pipeTin,
			baseColor: pal.pipeTinColor,
			roughness: pal.pipeTinRough,
			metallic:  pal.pipeTinMetal,
		},
		{
			name:      "organ_pipe_brass",
			sub:       p.pipeBrass,
			baseColor: pal.pipeBrassColor,
			roughness: pal.pipeBrassRough,
			metallic:  pal.pipeBrassMetal,
		},
		{
			name:      "organ_ivory",
			sub:       p.ivory,
			baseColor: pal.ivoryColor,
			roughness: 0.24,
			metallic:  0.02,
		},
		{
			name:      "organ_ebony",
			sub:       p.ebony,
			baseColor: pal.ebonyColor,
			roughness: 0.34,
			metallic:  0.05,
		},
		{
			name:      "organ_pedalwood",
			sub:       p.pedalWood,
			baseColor: pal.pedalWoodColor,
			roughness: 0.48,
			metallic:  0.03,
		},
		{
			name:      "organ_velvet",
			sub:       p.velvet,
			baseColor: pal.velvetColor,
			roughness: 0.86,
			metallic:  0.0,
		},
		{
			name:      "organ_sconce_glow",
			sub:       p.sconce,
			baseColor: pal.sconceColor,
			roughness: 0.20,
			metallic:  0.0,
			emissive:  pal.sconceEmissive,
		},
	}

	modelParts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	totalVerts := 0
	totalTris := 0
	hasEmissive := false
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for _, sl := range slots {
		if len(sl.sub.positions) == 0 || len(sl.sub.indices) == 0 {
			continue
		}
		mesh := render3d.Mesh{
			Positions: sl.sub.positions,
			Normals:   sl.sub.normals,
			UVs:       sl.sub.uvs,
			Indices:   sl.sub.indices,
		}
		for _, v := range mesh.Positions {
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
		if sl.emissive.X > 0 || sl.emissive.Y > 0 || sl.emissive.Z > 0 {
			hasEmissive = true
		}
		idx := uint32(len(modelParts))
		modelParts = append(modelParts, scenemodel.Part{
			Mesh:       mesh,
			MeshID:     idx,
			MaterialID: idx,
			Material: scenemodel.Material{
				Name:      sl.name,
				BaseColor: sl.baseColor,
				Roughness: sl.roughness,
				Metallic:  sl.metallic,
				Emissive:  sl.emissive,
			},
		})
		matNames = append(matNames, sl.name)
		totalVerts += len(mesh.Positions)
		totalTris += len(mesh.Indices) / 3
	}

	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	nodeName := "pipeorgan_" + cfg.style
	root := scene3d.NewNode("main")
	node := scene3d.NewNode(nodeName)
	if err := root.AddChild(node); err != nil {
		return nil, mporgReport{}, fmt.Errorf("gen mesh pipeorgan: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: nodeName,
			Parts:  modelParts,
		}},
		Meshes:    len(modelParts),
		Materials: len(modelParts),
	}

	rep := mporgReport{
		Style:       cfg.style,
		Width:       cfg.width,
		Depth:       cfg.depth,
		Height:      cfg.height,
		Pipes:       cfg.pipes,
		Manuals:     cfg.manuals,
		Lit:         cfg.lit,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(modelParts),
		Materials:   matNames,
		HasEmissive: hasEmissive,
		BoundsMin:   mporgCleanVec3(bMin),
		BoundsMax:   mporgCleanVec3(bMax),
	}
	return built, rep, nil
}

func mporgWriteGLB(outPath string, opts mporgOptions) (mporgReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mporgReport{}, errors.New("gen mesh pipeorgan: output path is required")
	}

	built, rep, err := mporgBuildScene(opts)
	if err != nil {
		return mporgReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mporgReport{}, fmt.Errorf("gen mesh pipeorgan: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mporgReport{}, fmt.Errorf("gen mesh pipeorgan: mkdir: %w", err)
	}
	if err := mporgWriteFileAtomic(outPath, glbBytes); err != nil {
		return mporgReport{}, fmt.Errorf("gen mesh pipeorgan: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// =============================================================================
// Style 1: Grand Gothic-Revival Cathedral Pipe Organ
// =============================================================================

func mporgBuildCathedral(cfg mporgConfig, rng *mporgRNG, p *mporgParts) {
	w := cfg.width
	d := cfg.depth
	h := cfg.height

	caseD := d * 0.56
	caseBackZ := -caseD * 0.5
	caseFrontZ := caseD * 0.5

	impostY := h * 0.30
	corniceY := h * 0.80
	plinthH := h * 0.045

	// Stepped oak plinth base.
	mporgAddBox(p.casework, 0, plinthH*0.5, 0, w*0.98, plinthH, caseD*1.04)
	mporgAddBox(p.casework, 0, plinthH+0.04, 0, w*0.94, 0.08, caseD*1.00)

	// Lower casework chest (houses windchests and swell box).
	lowerH := impostY - plinthH
	mporgAddBox(p.casework, 0, plinthH+lowerH*0.5, -caseD*0.04, w*0.88, lowerH, caseD*0.88)

	// Recessed Gothic blind-arcade paneling on lower case front flanks.
	panelCount := 6
	for i := 0; i < panelCount; i++ {
		fx := -w*0.38 + (w*0.76)*(float64(i)+0.5)/float64(panelCount)
		if math.Abs(fx) < w*0.18 {
			continue // leave room for console
		}
		mporgAddBox(p.ebony, fx, plinthH+lowerH*0.50, caseFrontZ-0.06, w*0.085, lowerH*0.64, 0.04)
		mporgAddBox(p.trimGilt, fx, plinthH+lowerH*0.82, caseFrontZ-0.04, w*0.095, 0.035, 0.05)
	}

	// Molded impost cornice ledge separating lower case from pipe facade.
	mporgAddBox(p.casework, 0, impostY, 0.03, w*0.96, 0.14, caseD*1.08)
	mporgAddBox(p.trimGilt, 0, impostY+0.08, caseFrontZ+0.04, w*0.97, 0.035, 0.06)

	// Upper organ case enclosure & dark recessed windchest backing behind pipes.
	upperH := corniceY - impostY
	mporgAddBox(p.casework, 0, impostY+upperH*0.5, caseBackZ+caseD*0.24, w*0.92, upperH, caseD*0.48)
	mporgAddBox(p.ebony, 0, impostY+upperH*0.5, caseFrontZ-0.22, w*0.88, upperH*0.94, 0.06)

	// Side cheek walls and vertical Gothic buttress pilasters.
	mporgAddBox(p.casework, -w*0.46, impostY+upperH*0.5, 0, 0.14, upperH, caseD*0.96)
	mporgAddBox(p.casework, w*0.46, impostY+upperH*0.5, 0, 0.14, upperH, caseD*0.96)

	divXs := []float64{-w * 0.44, -w * 0.27, -w * 0.11, w * 0.11, w * 0.27, w * 0.44}
	for _, px := range divXs {
		mporgAddBox(p.casework, px, impostY+upperH*0.5, caseFrontZ-0.04, 0.11, upperH*1.04, 0.18)
		mporgAddBox(p.trimGilt, px, impostY+upperH*0.5, caseFrontZ+0.05, 0.04, upperH*0.92, 0.03)
	}

	// Five-division cathedral pipe layout:
	// [Outer-L Tower] [Inner-L Flat] [Central Grand Tower] [Inner-R Flat] [Outer-R Tower]
	centerN, outerN, flatN := mporgSplitFiveBays(cfg.pipes)

	// Projecting semicircular pipe tower corbels & crowns.
	towerSpecs := []struct {
		cx     float64
		width  float64
		count  int
		height float64
		bulge  float64
		brass  bool
	}{
		{-w * 0.355, w * 0.15, outerN, upperH * 0.96, 0.24, false},
		{0, w * 0.20, centerN, upperH * 1.10, 0.30, true},
		{w * 0.355, w * 0.15, outerN, upperH * 0.96, 0.24, false},
	}

	for _, tw := range towerSpecs {
		// Corbel bracket under tower.
		mporgAddFrustum(p.casework, tw.cx, impostY-0.36, caseFrontZ+0.05, tw.width*0.26, tw.width*0.58, 0.38, 12, true, true)
		mporgAddFrustum(p.trimGilt, tw.cx, impostY-0.12, caseFrontZ+0.05, tw.width*0.44, tw.width*0.62, 0.12, 12, true, true)

		// Semicircular rank of large facade flue pipes.
		mporgAddPipeTower(p, rng, tw.cx, impostY+0.08, caseFrontZ+0.04, tw.width, tw.bulge, tw.height, tw.count, tw.brass)

		// Tower cornice cap & Gothic spire pinnacle.
		capY := impostY + tw.height + 0.06
		mporgAddFrustum(p.casework, tw.cx, capY, caseFrontZ+0.05, tw.width*0.64, tw.width*0.72, 0.18, 12, true, true)
		mporgAddFrustum(p.trimGilt, tw.cx, capY+0.16, caseFrontZ+0.05, tw.width*0.70, tw.width*0.58, 0.08, 12, true, true)

		// Carved Gothic spire & finial.
		spireH := h - (capY + 0.24)
		if spireH < 0.35 {
			spireH = 0.35
		}
		mporgAddFrustum(p.casework, tw.cx, capY+0.24, caseFrontZ+0.05, tw.width*0.36, 0.03, spireH*0.82, 8, true, true)
		mporgAddFrustum(p.trimGilt, tw.cx, capY+0.24+spireH*0.80, caseFrontZ+0.05, 0.06, 0.012, spireH*0.20, 8, true, true)
	}

	// Two intermediate pointed-arch flats (upper + lower double-tier pipe flats).
	flatCenters := []float64{-w * 0.19, w * 0.19}
	flatW := w * 0.15
	for _, fcx := range flatCenters {
		// Lower tier flat pipes.
		tierSplitY := impostY + upperH*0.46
		mporgAddPipeFlat(p, rng, fcx, impostY+0.08, caseFrontZ-0.06, flatW, upperH*0.38, flatN, false, true)
		// Mid transom bar with gilt molding.
		mporgAddBox(p.casework, fcx, tierSplitY, caseFrontZ-0.04, flatW*1.04, 0.09, 0.16)
		mporgAddBox(p.trimGilt, fcx, tierSplitY+0.05, caseFrontZ+0.04, flatW*1.04, 0.03, 0.04)
		// Upper tier flat pipes.
		mporgAddPipeFlat(p, rng, fcx, tierSplitY+0.06, caseFrontZ-0.06, flatW, upperH*0.44, flatN, true, false)
		// Pointed Gothic pipe-shade fretwork at top of flat.
		mporgAddGothicArchShade(p.trimGilt, fcx, corniceY-0.04, caseFrontZ-0.01, flatW*0.98, upperH*0.16, 0.05)
	}

	// Top cornice and Gothic cresting rail.
	mporgAddBox(p.casework, 0, corniceY+0.08, 0, w*0.96, 0.16, caseD*1.04)
	mporgAddBox(p.trimGilt, 0, corniceY+0.18, caseFrontZ+0.02, w*0.94, 0.04, 0.05)
	crestCount := 14
	for i := 0; i < crestCount; i++ {
		cx := -w*0.43 + (w*0.86)*float64(i)/float64(crestCount-1)
		mporgAddFrustum(p.trimGilt, cx, corniceY+0.19, caseFrontZ+0.02, 0.032, 0.008, 0.16, 6, true, true)
	}

	// Console, manuals, drawstops, music desk, lamps, pedalboard & bench.
	consoleW := math.Min(w*0.44, 1.85)
	mporgAddConsole(cfg, rng, p, consoleW, caseFrontZ, impostY, "lamps")
	mporgAddPedalboardAndBench(cfg, p, consoleW, caseFrontZ)
}

// =============================================================================
// Style 2: Ornate Gilded Baroque Werkprinzip Pipe Organ
// =============================================================================

func mporgBuildBaroque(cfg mporgConfig, rng *mporgRNG, p *mporgParts) {
	w := cfg.width
	d := cfg.depth
	h := cfg.height

	caseD := d * 0.54
	caseBackZ := -caseD * 0.5
	caseFrontZ := caseD * 0.5

	impostY := h * 0.34
	corniceY := h * 0.84
	plinthH := h * 0.05

	// Narrower lower Brustwerk case supporting cantilevered Hauptwerk upper case.
	lowerW := w * 0.72
	mporgAddBox(p.casework, 0, plinthH*0.5, 0, lowerW*1.04, plinthH, caseD*1.02)
	lowerH := impostY - plinthH
	mporgAddBox(p.casework, 0, plinthH+lowerH*0.5, -0.02, lowerW, lowerH, caseD*0.86)

	// Carved baroque corbel brackets supporting the cantilevered upper flanks.
	for _, side := range []float64{-1, 1} {
		bx := side * (lowerW*0.5 + (w-lowerW)*0.22)
		mporgAddTiltedBox(p.casework, bx, impostY-lowerH*0.26, 0, (w-lowerW)*0.48, lowerH*0.48, caseD*0.78, 0, 0, side*0.42)
		mporgAddTiltedBox(p.trimGilt, bx, impostY-lowerH*0.26, caseFrontZ-0.06, (w-lowerW)*0.44, 0.08, 0.06, 0, 0, side*0.42)
	}

	// Molded impost belt with gilded frieze.
	mporgAddBox(p.casework, 0, impostY, 0.02, w*0.98, 0.15, caseD*1.08)
	mporgAddBox(p.trimGilt, 0, impostY+0.09, caseFrontZ+0.04, w*0.99, 0.045, 0.06)

	// Upper Hauptwerk enclosure & dark backing.
	upperH := corniceY - impostY
	mporgAddBox(p.casework, 0, impostY+upperH*0.5, caseBackZ+caseD*0.24, w*0.94, upperH, caseD*0.48)
	mporgAddBox(p.ebony, 0, impostY+upperH*0.5, caseFrontZ-0.20, w*0.90, upperH*0.92, 0.05)

	// Fluted pilasters with gilt capitals.
	pilasterXs := []float64{-w * 0.45, -w * 0.28, -w * 0.11, w * 0.11, w * 0.28, w * 0.45}
	for _, px := range pilasterXs {
		mporgAddBox(p.casework, px, impostY+upperH*0.5, caseFrontZ-0.03, 0.10, upperH, 0.16)
		mporgAddBox(p.trimGilt, px, impostY+upperH*0.95, caseFrontZ+0.02, 0.13, 0.10, 0.18)
		mporgAddBox(p.trimGilt, px, impostY+0.12, caseFrontZ+0.02, 0.12, 0.08, 0.18)
	}

	// Werkprinzip 5-bay facade: central pointed V-tower + rounded outer towers + V-ranked flats.
	centerN, outerN, flatN := mporgSplitFiveBays(cfg.pipes)

	// Central projecting V-tower (taller, crowned with baroque sunburst).
	mporgAddPipeTower(p, rng, 0, impostY+0.10, caseFrontZ+0.06, w*0.20, 0.28, upperH*1.04, centerN, false)
	// Outer rounded towers.
	mporgAddPipeTower(p, rng, -w*0.365, impostY+0.10, caseFrontZ+0.04, w*0.15, 0.20, upperH*0.92, outerN, true)
	mporgAddPipeTower(p, rng, w*0.365, impostY+0.10, caseFrontZ+0.04, w*0.15, 0.20, upperH*0.92, outerN, true)

	// Intermediate flats with symmetrical V-ranked pipes and baroque gilt scroll valances.
	for _, fcx := range []float64{-w * 0.195, w * 0.195} {
		mporgAddPipeFlat(p, rng, fcx, impostY+0.10, caseFrontZ-0.05, w*0.15, upperH*0.84, flatN, false, true)
		mporgAddBaroqueScrollShade(p.trimGilt, fcx, corniceY-0.04, caseFrontZ+0.01, w*0.155, upperH*0.15, 0.05)
	}

	// Horizontal "en chamade" Spanish/Baroque brass trumpet fan projecting from impost.
	chamadeCount := 9
	for i := 0; i < chamadeCount; i++ {
		t := float64(i)/float64(chamadeCount-1) - 0.5
		cx := t * w * 0.62
		tubeLen := 0.42 + (0.5-math.Abs(t))*0.28
		mporgAddHorizontalTrumpet(p.pipeBrass, cx, impostY+0.02, caseFrontZ+0.06, tubeLen, 0.018, 0.048, -0.14)
	}

	// Baroque scrolled broken-pediment crown and gilded urn finials.
	mporgAddBox(p.casework, 0, corniceY+0.08, 0.02, w*0.98, 0.16, caseD*1.06)
	mporgAddBox(p.trimGilt, 0, corniceY+0.17, caseFrontZ+0.05, w*0.98, 0.045, 0.06)

	// Broken pediment arms sloping up toward center.
	pedH := h - (corniceY + 0.20)
	if pedH < 0.40 {
		pedH = 0.40
	}
	for _, side := range []float64{-1, 1} {
		mporgAddTiltedBox(p.casework, side*w*0.24, corniceY+0.20+pedH*0.26, caseFrontZ-0.02, w*0.42, 0.14, 0.20, 0, 0, -side*0.28)
		mporgAddTiltedBox(p.trimGilt, side*w*0.24, corniceY+0.28+pedH*0.26, caseFrontZ+0.04, w*0.43, 0.05, 0.08, 0, 0, -side*0.28)
		// Outer gilt urn finials.
		mporgAddUrnFinial(p.trimGilt, side*w*0.45, corniceY+0.20, caseFrontZ+0.02, pedH*0.58)
	}
	// Central baroque gilded cartouche / sunburst crown.
	mporgAddFrustum(p.casework, 0, corniceY+0.18, caseFrontZ+0.04, w*0.13, w*0.10, pedH*0.54, 10, true, true)
	mporgAddUrnFinial(p.trimGilt, 0, corniceY+0.18+pedH*0.50, caseFrontZ+0.05, pedH*0.48)

	// Console with twin candelabra sconces, pedalboard & bench.
	consoleW := math.Min(w*0.48, 1.70)
	mporgAddConsole(cfg, rng, p, consoleW, caseFrontZ, impostY, "candelabra")
	mporgAddPedalboardAndBench(cfg, p, consoleW, caseFrontZ)
}

// =============================================================================
// Style 3: Compact Haunted-Manor Parlor Pipe Organ
// =============================================================================

func mporgBuildManor(cfg mporgConfig, rng *mporgRNG, p *mporgParts) {
	w := cfg.width
	d := cfg.depth
	h := cfg.height

	caseD := d * 0.56
	caseBackZ := -caseD * 0.5
	caseFrontZ := caseD * 0.5

	impostY := h * 0.36
	corniceY := h * 0.80
	plinthH := h * 0.055

	// Heavy dark mahogany plinth & lower parlor cabinet.
	mporgAddBox(p.casework, 0, plinthH*0.5, 0, w*0.98, plinthH, caseD*1.04)
	lowerH := impostY - plinthH
	mporgAddBox(p.casework, 0, plinthH+lowerH*0.5, -0.02, w*0.92, lowerH, caseD*0.92)

	// Impost shelf with antique brass bevel.
	mporgAddBox(p.casework, 0, impostY, 0.02, w*0.98, 0.12, caseD*1.08)
	mporgAddBox(p.trimGilt, 0, impostY+0.07, caseFrontZ+0.04, w*0.98, 0.03, 0.05)

	// Upper parlor case with tall central lancet bay and twin flanking spire towers.
	upperH := corniceY - impostY
	mporgAddBox(p.casework, 0, impostY+upperH*0.5, caseBackZ+caseD*0.26, w*0.90, upperH, caseD*0.52)
	mporgAddBox(p.ebony, 0, impostY+upperH*0.5, caseFrontZ-0.16, w*0.86, upperH*0.92, 0.05)

	// Corner gothic colonnettes.
	colXs := []float64{-w * 0.44, -w * 0.22, w * 0.22, w * 0.44}
	for _, cx := range colXs {
		mporgAddBox(p.casework, cx, impostY+upperH*0.5, caseFrontZ-0.02, 0.09, upperH*1.04, 0.16)
		mporgAddBox(p.trimGilt, cx, impostY+upperH*0.5, caseFrontZ+0.06, 0.03, upperH*0.90, 0.025)
	}

	// 3-bay pipe split: central lancet flat + twin flanking oxidized-bronze towers.
	sideN := cfg.pipes / 4
	if sideN < 3 {
		sideN = 3
	}
	if sideN%2 == 0 {
		sideN++
	}
	centerN := cfg.pipes - 2*sideN
	if centerN < 3 {
		centerN = 3
	}

	// Central wide lancet pipe bay (alternating weathered tin & oxidized bronze).
	mporgAddPipeFlat(p, rng, 0, impostY+0.08, caseFrontZ-0.04, w*0.40, upperH*0.92, centerN, false, false)
	mporgAddGothicArchShade(p.trimGilt, 0, corniceY-0.02, caseFrontZ+0.01, w*0.42, upperH*0.22, 0.05)

	// Flanking narrow spire towers with oxidized bronze pipes.
	spireH := h - corniceY
	if spireH < 0.45 {
		spireH = 0.45
	}
	for _, side := range []float64{-1, 1} {
		tx := side * w * 0.33
		mporgAddPipeTower(p, rng, tx, impostY+0.08, caseFrontZ+0.03, w*0.18, 0.15, upperH*0.88, sideN, true)
		// Steep gothic needle spire crowning each side tower.
		mporgAddBox(p.casework, tx, corniceY+0.06, caseFrontZ+0.01, w*0.22, 0.12, 0.26)
		mporgAddFrustum(p.casework, tx, corniceY+0.12, caseFrontZ+0.01, w*0.10, 0.015, spireH*0.78, 6, true, true)
		mporgAddFrustum(p.trimGilt, tx, corniceY+0.12+spireH*0.76, caseFrontZ+0.01, 0.035, 0.008, spireH*0.24, 6, true, true)
	}

	// Central steep haunted-manor gable pediment & finial.
	mporgAddBox(p.casework, 0, corniceY+0.06, 0, w*0.94, 0.12, caseD*1.02)
	for _, side := range []float64{-1, 1} {
		mporgAddTiltedBox(p.casework, side*w*0.12, corniceY+0.12+spireH*0.30, caseFrontZ-0.01, w*0.28, 0.09, 0.16, 0, 0, -side*0.58)
		mporgAddTiltedBox(p.trimGilt, side*w*0.12, corniceY+0.17+spireH*0.30, caseFrontZ+0.04, w*0.29, 0.035, 0.05, 0, 0, -side*0.58)
	}
	mporgAddFrustum(p.trimGilt, 0, corniceY+0.12+spireH*0.58, caseFrontZ+0.01, 0.045, 0.008, spireH*0.36, 8, true, true)

	// Console with twin brass candelabras, compact pedalboard & velvet bench.
	consoleW := math.Min(w*0.64, 1.48)
	mporgAddConsole(cfg, rng, p, consoleW, caseFrontZ, impostY, "candelabra")
	mporgAddPedalboardAndBench(cfg, p, consoleW, caseFrontZ)
}

// =============================================================================
// Shared organ components: flue pipes, pipe shades, console, pedalboard & bench
// =============================================================================

func mporgSplitFiveBays(total int) (centerN, outerN, flatN int) {
	// Ensure odd counts in towers for clean symmetry, distributing total across 5 bays.
	centerN = int(math.Round(float64(total) * 0.22))
	if centerN < 3 {
		centerN = 3
	}
	if centerN%2 == 0 {
		centerN++
	}
	outerN = int(math.Round(float64(total) * 0.16))
	if outerN < 3 {
		outerN = 3
	}
	if outerN%2 == 0 {
		outerN++
	}
	rem := total - centerN - 2*outerN
	flatN = rem / 2
	if flatN < 2 {
		flatN = 2
	}
	return centerN, outerN, flatN
}

// mporgAddFluePipe builds a single realistic organ flue pipe with conical foot,
// mitered mouth / labium bevel, cylindrical resonator body, and top tuning collar.
func mporgAddFluePipe(bodySub, mouthSub *mporgSubmesh, x, yBase, z, radius, totalH float64, segs int) {
	if totalH < 0.16 {
		totalH = 0.16
	}
	if radius < 0.010 {
		radius = 0.010
	}
	footH := totalH * 0.18
	if footH > 0.42 {
		footH = 0.42
	}
	if footH < 0.06 {
		footH = 0.06
	}
	mouthH := radius * 1.55
	if mouthH > totalH*0.14 {
		mouthH = totalH * 0.14
	}
	bodyH := totalH - footH
	if bodyH < 0.08 {
		bodyH = 0.08
	}

	// Conical foot tapering from narrow toe hole up to pipe body radius.
	mporgAddFrustum(bodySub, x, yBase, z, radius*0.26, radius, footH, segs, true, false)

	// Main cylindrical resonator body.
	mporgAddFrustum(bodySub, x, yBase+footH, z, radius, radius*0.985, bodyH, segs, false, true)

	// Mitered mouth / labium detail on the +Z facade face.
	mouthY := yBase + footH + mouthH*0.48
	mporgAddBox(mouthSub, x, mouthY, z+radius*0.86, radius*1.12, mouthH*0.62, radius*0.34)
	// Upper lip bevel ledge.
	mporgAddBox(bodySub, x, yBase+footH+mouthH*0.92, z+radius*0.92, radius*1.18, radius*0.26, radius*0.26)

	// Top tuning collar ring.
	mporgAddFrustum(bodySub, x, yBase+footH+bodyH-radius*0.45, z, radius*1.08, radius*1.08, radius*0.36, segs, true, true)
}

func mporgAddPipeTower(p *mporgParts, rng *mporgRNG, cx, yBase, zFront, width, bulge, maxH float64, count int, preferBrass bool) {
	if count < 1 {
		count = 1
	}
	span := width * 0.88
	step := span / float64(count)
	for i := 0; i < count; i++ {
		var u float64
		if count == 1 {
			u = 0
		} else {
			u = float64(i)/float64(count-1)*2.0 - 1.0 // -1 .. +1
		}
		px := cx + u*(span*0.5-step*0.35)
		// Project forward in a semicircular arc.
		arc := math.Sqrt(math.Max(0, 1.0-u*u))
		pz := zFront + arc*bulge
		// Tallest pipe in the center, stepping symmetrically down to the sides.
		pipeH := maxH*(0.76+0.24*arc) + rng.rangeFloat(-0.015, 0.015)*maxH
		rad := math.Min(step*0.42, 0.075) * (0.82 + 0.22*arc)

		bodySub := p.pipeTin
		if preferBrass || (count >= 5 && i == count/2) {
			bodySub = p.pipeBrass
		}
		mporgAddFluePipe(bodySub, p.ebony, px, yBase, pz, rad, pipeH, 10)
	}
}

func mporgAddPipeFlat(p *mporgParts, rng *mporgRNG, cx, yBase, zFront, width, maxH float64, count int, preferBrass, vRank bool) {
	if count < 2 {
		count = 2
	}
	span := width * 0.90
	step := span / float64(count)
	for i := 0; i < count; i++ {
		u := float64(i)/float64(count-1)*2.0 - 1.0 // -1 .. +1
		px := cx + u*(span*0.5-step*0.35)
		var profile float64
		if vRank {
			// V-rank: tallest at outer edges, shortest in the middle.
			profile = 0.62 + 0.36*math.Abs(u)
		} else {
			// A-rank (lancet): tallest in the center, shortest at outer edges.
			profile = 0.64 + 0.36*(1.0-math.Abs(u))
		}
		pipeH := maxH*profile + rng.rangeFloat(-0.012, 0.012)*maxH
		rad := math.Min(step*0.40, 0.052) * (0.78 + 0.24*profile)

		bodySub := p.pipeTin
		if preferBrass || (!vRank && i%2 == 1) {
			bodySub = p.pipeBrass
		}
		mporgAddFluePipe(bodySub, p.ebony, px, yBase, zFront, rad, pipeH, 8)
	}
}

func mporgAddGothicArchShade(sub *mporgSubmesh, cx, topY, z, width, height, depth float64) {
	// Left & right pointed arch ribs + central drop pendant.
	mporgAddBox(sub, cx, topY-0.02, z, width, 0.04, depth)
	mporgAddTiltedBox(sub, cx-width*0.24, topY-height*0.45, z, width*0.54, 0.045, depth, 0, 0, 0.56)
	mporgAddTiltedBox(sub, cx+width*0.24, topY-height*0.45, z, width*0.54, 0.045, depth, 0, 0, -0.56)
	// Cusped fretwork drops.
	for _, ox := range []float64{-0.28, 0, 0.28} {
		dropH := height * (0.48 - math.Abs(ox)*0.45)
		mporgAddFrustum(sub, cx+ox*width, topY-dropH, z, 0.012, 0.026, dropH, 6, true, true)
	}
}

func mporgAddBaroqueScrollShade(sub *mporgSubmesh, cx, topY, z, width, height, depth float64) {
	mporgAddBox(sub, cx, topY-0.025, z, width, 0.045, depth)
	segs := 7
	for i := 0; i < segs; i++ {
		u := float64(i)/float64(segs-1)*2.0 - 1.0
		sx := cx + u*width*0.42
		drop := height * (0.35 + 0.55*math.Cos(u*math.Pi*0.5))
		mporgAddFrustum(sub, sx, topY-drop, z, 0.014, 0.028, drop, 6, true, true)
	}
}

func mporgAddHorizontalTrumpet(sub *mporgSubmesh, x, y, zStart, length, rBase, rBell, pitchDown float64) {
	// Tapered horizontal brass horn extending in +Z, pitched slightly downward.
	segs := 8
	rings := 3
	cosP := math.Cos(pitchDown)
	sinP := math.Sin(pitchDown)

	ringPts := make([][]math3d.Vec3, rings)
	for r := 0; r < rings; r++ {
		t := float64(r) / float64(rings-1)
		// Exponential flare toward the bell.
		rad := rBase + (rBell-rBase)*t*t
		dist := t * length
		cz := zStart + dist*cosP
		cy := y + dist*sinP
		ringPts[r] = make([]math3d.Vec3, segs)
		for s := 0; s < segs; s++ {
			ang := 2 * math.Pi * float64(s) / float64(segs)
			ca := math.Cos(ang)
			sa := math.Sin(ang)
			vx := x + rad*ca
			vy := cy + rad*sa*cosP
			vz := cz - rad*sa*sinP
			ringPts[r][s] = math3d.Vec3{X: float32(vx), Y: float32(vy), Z: float32(vz)}
		}
	}

	for r := 0; r < rings-1; r++ {
		v0 := float32(r) / float32(rings-1)
		v1 := float32(r+1) / float32(rings-1)
		for s := 0; s < segs; s++ {
			sn := (s + 1) % segs
			p00 := ringPts[r][s]
			p10 := ringPts[r][sn]
			p11 := ringPts[r+1][sn]
			p01 := ringPts[r+1][s]
			u0 := float32(s) / float32(segs)
			u1 := float32(s+1) / float32(segs)
			mporgAddQuad(sub, p00, p10, p11, p01, u0, v0, u1, v1)
		}
	}
}

func mporgAddUrnFinial(sub *mporgSubmesh, x, yBase, z, totalH float64) {
	mporgAddFrustum(sub, x, yBase, z, 0.055, 0.032, totalH*0.24, 8, true, true)
	mporgAddFrustum(sub, x, yBase+totalH*0.24, z, 0.032, 0.068, totalH*0.32, 8, true, true)
	mporgAddFrustum(sub, x, yBase+totalH*0.56, z, 0.068, 0.022, totalH*0.26, 8, true, true)
	mporgAddFrustum(sub, x, yBase+totalH*0.82, z, 0.022, 0.008, totalH*0.18, 8, true, true)
}

func mporgAddConsole(cfg mporgConfig, rng *mporgRNG, p *mporgParts, consoleW, caseFrontZ, impostY float64, lightingStyle string) {
	consoleD := 0.56
	keybedBaseY := 0.78
	manualStepY := 0.068
	manualStepZ := 0.085
	topManualY := keybedBaseY + float64(cfg.manuals)*manualStepY
	consoleTopY := math.Min(topManualY+0.44, impostY-0.06)
	if consoleTopY < topManualY+0.30 {
		consoleTopY = topManualY + 0.30
	}

	consoleCenterZ := caseFrontZ + consoleD*0.5 - 0.04
	consoleFrontZ := caseFrontZ + consoleD - 0.04

	// Console side cheeks (rest on floor at Y=0 and rise to consoleTopY).
	cheekW := 0.09
	for _, side := range []float64{-1, 1} {
		cx := side * (consoleW*0.5 - cheekW*0.5)
		mporgAddBox(p.casework, cx, consoleTopY*0.5, consoleCenterZ, cheekW, consoleTopY, consoleD)
		mporgAddBox(p.trimGilt, cx, consoleTopY+0.015, consoleCenterZ, cheekW*1.08, 0.03, consoleD*1.02)
	}

	// Console knee panel (above pedalboard, below lowest keybed) & upper backing panel.
	mporgAddBox(p.casework, 0, keybedBaseY*0.52, caseFrontZ+0.05, consoleW-cheekW*1.6, keybedBaseY*0.72, 0.08)
	mporgAddBox(p.casework, 0, keybedBaseY-0.04, consoleCenterZ+0.04, consoleW-cheekW*1.5, 0.06, consoleD*0.92)
	mporgAddBox(p.casework, 0, (topManualY+consoleTopY)*0.5, caseFrontZ+0.06, consoleW-cheekW*1.5, consoleTopY-topManualY+0.06, 0.12)
	// Console top shelf cap.
	mporgAddBox(p.casework, 0, consoleTopY, consoleCenterZ-0.04, consoleW*1.02, 0.05, consoleD*0.86)

	// Stacked keyboard manuals (1..4).
	keySpanW := consoleW * 0.62
	naturalCount := 28
	natW := keySpanW / float64(naturalCount)
	for m := 0; m < cfg.manuals; m++ {
		my := keybedBaseY + float64(m)*manualStepY
		mzFront := consoleFrontZ - float64(m)*manualStepZ
		keyLen := 0.155

		// Ebony keyframe backing & crimson felt strip at rear of keys.
		mporgAddBox(p.ebony, 0, my-0.012, mzFront-keyLen*0.52, keySpanW+0.06, 0.022, keyLen+0.04)
		mporgAddBox(p.velvet, 0, my+0.014, mzFront-keyLen+0.008, keySpanW, 0.010, 0.012)

		// Ivory natural keys.
		for k := 0; k < naturalCount; k++ {
			kx := -keySpanW*0.5 + (float64(k)+0.5)*natW
			mporgAddBox(p.ivory, kx, my+0.008, mzFront-keyLen*0.5, natW*0.86, 0.016, keyLen)
		}

		// Ebony sharp keys in authentic 2-3 octave groups.
		for k := 0; k < naturalCount-1; k++ {
			oct := k % 7
			if oct == 2 || oct == 6 {
				continue
			}
			kx := -keySpanW*0.5 + float64(k+1)*natW
			mporgAddBox(p.ebony, kx, my+0.021, mzFront-keyLen*0.66, natW*0.56, 0.018, keyLen*0.62)
		}
	}

	// Flanking drawstop jambs with turned shanks and porcelain knob faces.
	jambW := (consoleW - keySpanW - cheekW*2.2) * 0.5
	if jambW > 0.08 {
		rows := 4 + cfg.manuals
		if rows > 7 {
			rows = 7
		}
		cols := 2
		if jambW > 0.22 {
			cols = 3
		}
		jambBottomY := keybedBaseY + 0.02
		jambTopY := topManualY + 0.24
		for _, side := range []float64{-1, 1} {
			jx := side * (keySpanW*0.5 + jambW*0.5 + 0.02)
			jz := caseFrontZ + 0.14
			mporgAddBox(p.ebony, jx, (jambBottomY+jambTopY)*0.5, jz, jambW*0.92, jambTopY-jambBottomY, 0.05)

			for r := 0; r < rows; r++ {
				ry := jambBottomY + 0.03 + (jambTopY-jambBottomY-0.06)*float64(r)/float64(rows-1)
				for c := 0; c < cols; c++ {
					cx := jx - jambW*0.30 + jambW*0.60*float64(c)/float64(math.Max(1, float64(cols-1)))
					// Deterministic registration: some stops pulled out further than others.
					pull := 0.022
					if rng.float64() > 0.55 {
						pull = 0.048
					}
					mporgAddHorizontalTrumpet(p.ebony, cx, ry, jz+0.02, pull, 0.008, 0.009, 0)
					mporgAddBox(p.ivory, cx, ry, jz+0.02+pull, 0.022, 0.022, 0.010)
					mporgAddBox(p.trimGilt, cx, ry, jz+0.02+pull-0.006, 0.025, 0.025, 0.004)
				}
			}
		}
	}

	// Slanted carved music desk & open sheet music above the top manual.
	deskY := topManualY + 0.16
	deskZ := caseFrontZ + 0.17
	deskW := keySpanW * 0.72
	deskH := 0.26
	mporgAddTiltedBox(p.casework, 0, deskY, deskZ, deskW, deskH, 0.025, -0.28, 0, 0)
	mporgAddBox(p.trimGilt, 0, deskY-deskH*0.46, deskZ+0.045, deskW*1.02, 0.024, 0.045)

	// Open sheet-music folio resting on the desk.
	tilt := rng.rangeFloat(-0.02, 0.02)
	mporgAddTiltedBox(p.ivory, -deskW*0.18, deskY+0.01, deskZ+0.026, deskW*0.32, deskH*0.78, 0.010, -0.28, 0.06+tilt, 0)
	mporgAddTiltedBox(p.ivory, deskW*0.18, deskY+0.01, deskZ+0.026, deskW*0.32, deskH*0.78, 0.010, -0.28, -0.06+tilt, 0)

	// Swell expression pedals (shoes) centered above the pedalboard.
	shoeCount := 2
	if cfg.manuals >= 3 {
		shoeCount = 3
	}
	for i := 0; i < shoeCount; i++ {
		sx := (float64(i) - float64(shoeCount-1)*0.5) * 0.13
		mporgAddTiltedBox(p.ebony, sx, 0.24, caseFrontZ+0.12, 0.085, 0.022, 0.20, 0.34, 0, 0)
		mporgAddTiltedBox(p.trimGilt, sx, 0.245, caseFrontZ+0.12, 0.092, 0.010, 0.205, 0.34, 0, 0)
	}

	// Flanking music-desk lighting: hooded brass lamps or candelabra sconces.
	sconceY := topManualY + 0.22
	sconceZ := consoleFrontZ - 0.16
	for _, side := range []float64{-1, 1} {
		lx := side * (consoleW*0.5 - 0.04)
		if lightingStyle == "lamps" {
			// Hooded brass cathedral console lamp.
			mporgAddFrustum(p.trimGilt, lx, sconceY-0.06, sconceZ, 0.032, 0.018, 0.16, 8, true, true)
			mporgAddBox(p.trimGilt, lx-side*0.04, sconceY+0.10, sconceZ+0.02, 0.11, 0.022, 0.024)
			mporgAddBox(p.trimGilt, lx-side*0.09, sconceY+0.10, sconceZ+0.04, 0.08, 0.045, 0.11)
			mporgAddBox(p.sconce, lx-side*0.09, sconceY+0.078, sconceZ+0.04, 0.064, 0.024, 0.085)
		} else {
			// Ornate two-branch brass candelabra sconce with wax candles & flames.
			mporgAddFrustum(p.trimGilt, lx, sconceY-0.08, sconceZ, 0.042, 0.020, 0.14, 8, true, true)
			mporgAddBox(p.trimGilt, lx, sconceY+0.06, sconceZ, 0.16, 0.018, 0.022)
			for _, branch := range []float64{-1, 1} {
				bx := lx + branch*0.068
				candleH := 0.11 + rng.rangeFloat(-0.015, 0.020)
				mporgAddFrustum(p.trimGilt, bx, sconceY+0.06, sconceZ, 0.024, 0.032, 0.025, 8, true, true)
				mporgAddFrustum(p.ivory, bx, sconceY+0.085, sconceZ, 0.014, 0.013, candleH, 8, true, true)
				mporgAddFrustum(p.sconce, bx, sconceY+0.085+candleH, sconceZ, 0.012, 0.002, 0.042, 6, true, true)
			}
		}
	}
}

func mporgAddPedalboardAndBench(cfg mporgConfig, p *mporgParts, consoleW, caseFrontZ float64) {
	pedW := math.Min(consoleW*0.86, 1.32)
	pedD := 0.72
	pedFrontZ := caseFrontZ + pedD + 0.08
	pedCenterZ := (caseFrontZ + 0.04 + pedFrontZ) * 0.5

	// Wooden pedalboard outer frame grounded at Y = 0.
	mporgAddBox(p.casework, 0, 0.035, pedFrontZ, pedW, 0.07, 0.08)
	mporgAddBox(p.casework, -pedW*0.5+0.035, 0.035, pedCenterZ, 0.07, 0.07, pedD)
	mporgAddBox(p.casework, pedW*0.5-0.035, 0.035, pedCenterZ, 0.07, 0.07, pedD)

	// Radiating wooden natural & sharp pedal keys.
	pedals := 18
	if cfg.style == "manor" {
		pedals = 13
	}
	innerW := pedW - 0.16
	for i := 0; i < pedals; i++ {
		u := float64(i)/float64(pedals-1)*2.0 - 1.0
		px := u * innerW * 0.48
		// Gentle radiating fan angle toward the organ bench.
		yaw := -u * 0.08
		mporgAddTiltedBox(p.pedalWood, px, 0.032, pedCenterZ-0.02, 0.028, 0.026, pedD*0.86, 0, yaw, 0)
		// Raised sharp toe blocks in 2-3 pattern.
		oct := i % 7
		if oct != 2 && oct != 6 && i < pedals-1 {
			sx := px + (innerW/float64(pedals))*0.5
			mporgAddTiltedBox(p.ebony, sx, 0.068, caseFrontZ+0.18, 0.024, 0.042, 0.14, 0, yaw, 0)
		}
	}

	// Organ bench positioned over the rear edge of the pedalboard.
	benchW := pedW + 0.14
	benchD := 0.36
	benchH := 0.62
	benchZ := pedFrontZ + 0.06

	// Bench trestle side legs grounded at Y = 0.
	for _, side := range []float64{-1, 1} {
		lx := side * (benchW*0.5 - 0.04)
		mporgAddBox(p.casework, lx, benchH*0.5, benchZ, 0.055, benchH, benchD*0.86)
		// Flared foot runner at Y = 0.
		mporgAddBox(p.casework, lx, 0.03, benchZ, 0.075, 0.06, benchD*1.12)
	}
	// Stretcher bar & seat plank.
	mporgAddBox(p.casework, 0, 0.16, benchZ+0.04, benchW-0.12, 0.05, 0.05)
	mporgAddBox(p.pedalWood, 0, benchH, benchZ, benchW*1.02, 0.045, benchD)
	// Velvet seat cushion on top of the bench.
	mporgAddBox(p.velvet, 0, benchH+0.042, benchZ, benchW*0.92, 0.042, benchD*0.86)
	mporgAddBox(p.trimGilt, 0, benchH+0.022, benchZ+benchD*0.44, benchW*0.92, 0.012, 0.012)
}

// =============================================================================
// Geometry primitives & math helpers
// =============================================================================

type mporgSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func mporgNormalize3(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l < 1e-12 {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / l)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mporgCross3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mporgSub3(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z}
}

func mporgAddQuad(sub *mporgSubmesh, p0, p1, p2, p3 math3d.Vec3, u0, v0, u1, v1 float32) {
	n := mporgNormalize3(mporgCross3(mporgSub3(p1, p0), mporgSub3(p2, p0)))
	base := uint32(len(sub.positions))
	sub.positions = append(sub.positions, p0, p1, p2, p3)
	sub.normals = append(sub.normals, n, n, n, n)
	sub.uvs = append(sub.uvs,
		math3d.Vec2{X: u0, Y: v0},
		math3d.Vec2{X: u1, Y: v0},
		math3d.Vec2{X: u1, Y: v1},
		math3d.Vec2{X: u0, Y: v1},
	)
	sub.indices = append(sub.indices, base, base+1, base+2, base, base+2, base+3)
}

func mporgAddBox(sub *mporgSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mporgAddTiltedBox(sub, cx, cy, cz, sx, sy, sz, 0, 0, 0)
}

func mporgAddTiltedBox(sub *mporgSubmesh, cx, cy, cz, sx, sy, sz, rx, ry, rz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	cX, sX := math.Cos(rx), math.Sin(rx)
	cY, sY := math.Cos(ry), math.Sin(ry)
	cZ, sZ := math.Cos(rz), math.Sin(rz)

	xform := func(lx, ly, lz float64) math3d.Vec3 {
		// Apply Z, then X, then Y rotation.
		x1 := lx*cZ - ly*sZ
		y1 := lx*sZ + ly*cZ
		z1 := lz

		y2 := y1*cX - z1*sX
		z2 := y1*sX + z1*cX
		x2 := x1

		x3 := x2*cY + z2*sY
		z3 := -x2*sY + z2*cY
		y3 := y2

		return math3d.Vec3{
			X: float32(cx + x3),
			Y: float32(cy + y3),
			Z: float32(cz + z3),
		}
	}

	c := [8]math3d.Vec3{
		xform(-hx, -hy, -hz), // 0: ---
		xform(hx, -hy, -hz),  // 1: +--
		xform(hx, hy, -hz),   // 2: ++-
		xform(-hx, hy, -hz),  // 3: -+-
		xform(-hx, -hy, hz),  // 4: --+
		xform(hx, -hy, hz),   // 5: +-+
		xform(hx, hy, hz),    // 6: +++
		xform(-hx, hy, hz),   // 7: -++
	}

	// Outward CCW winding for all 6 faces.
	mporgAddQuad(sub, c[4], c[5], c[6], c[7], 0, 0, 1, 1) // +Z front
	mporgAddQuad(sub, c[1], c[0], c[3], c[2], 0, 0, 1, 1) // -Z back
	mporgAddQuad(sub, c[5], c[1], c[2], c[6], 0, 0, 1, 1) // +X right
	mporgAddQuad(sub, c[0], c[4], c[7], c[3], 0, 0, 1, 1) // -X left
	mporgAddQuad(sub, c[7], c[6], c[2], c[3], 0, 0, 1, 1) // +Y top
	mporgAddQuad(sub, c[0], c[1], c[5], c[4], 0, 0, 1, 1) // -Y bottom
}

func mporgAddFrustum(sub *mporgSubmesh, cx, yBase, cz, rBot, rTop, height float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	if height <= 0 {
		return
	}
	yTop := yBase + height
	slope := (rBot - rTop) / height
	nLen := math.Sqrt(1.0 + slope*slope)
	ny := float32(slope / nLen)
	nr := float32(1.0 / nLen)

	base := uint32(len(sub.positions))
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca := math.Cos(ang)
		sa := math.Sin(ang)
		n := mporgNormalize3(math3d.Vec3{X: float32(ca) * nr, Y: ny, Z: float32(sa) * nr})

		pBot := math3d.Vec3{
			X: float32(cx + rBot*ca),
			Y: float32(yBase),
			Z: float32(cz + rBot*sa),
		}
		pTop := math3d.Vec3{
			X: float32(cx + rTop*ca),
			Y: float32(yTop),
			Z: float32(cz + rTop*sa),
		}
		sub.positions = append(sub.positions, pBot, pTop)
		sub.normals = append(sub.normals, n, n)
		sub.uvs = append(sub.uvs,
			math3d.Vec2{X: float32(u), Y: 0},
			math3d.Vec2{X: float32(u), Y: 1},
		)
	}
	for i := 0; i < segs; i++ {
		i0 := base + uint32(i*2)
		i1 := i0 + 1
		i2 := i0 + 2
		i3 := i0 + 3
		// Outward winding when angle increases from +X toward +Z.
		sub.indices = append(sub.indices, i0, i1, i3, i0, i3, i2)
	}

	if capTop && rTop > 1e-6 {
		cIdx := uint32(len(sub.positions))
		nTop := math3d.Vec3{X: 0, Y: 1, Z: 0}
		sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx), Y: float32(yTop), Z: float32(cz)})
		sub.normals = append(sub.normals, nTop)
		sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			sub.positions = append(sub.positions, math3d.Vec3{
				X: float32(cx + rTop*ca),
				Y: float32(yTop),
				Z: float32(cz + rTop*sa),
			})
			sub.normals = append(sub.normals, nTop)
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			a := cIdx + 1 + uint32(i)
			b := cIdx + 1 + uint32((i+1)%segs)
			sub.indices = append(sub.indices, cIdx, b, a)
		}
	}

	if capBot && rBot > 1e-6 {
		cIdx := uint32(len(sub.positions))
		nBot := math3d.Vec3{X: 0, Y: -1, Z: 0}
		sub.positions = append(sub.positions, math3d.Vec3{X: float32(cx), Y: float32(yBase), Z: float32(cz)})
		sub.normals = append(sub.normals, nBot)
		sub.uvs = append(sub.uvs, math3d.Vec2{X: 0.5, Y: 0.5})
		for i := 0; i < segs; i++ {
			ang := 2.0 * math.Pi * float64(i) / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			sub.positions = append(sub.positions, math3d.Vec3{
				X: float32(cx + rBot*ca),
				Y: float32(yBase),
				Z: float32(cz + rBot*sa),
			})
			sub.normals = append(sub.normals, nBot)
			sub.uvs = append(sub.uvs, math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)})
		}
		for i := 0; i < segs; i++ {
			a := cIdx + 1 + uint32(i)
			b := cIdx + 1 + uint32((i+1)%segs)
			sub.indices = append(sub.indices, cIdx, a, b)
		}
	}
}

func mporgSRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func mporgSRGB(r, g, b, a float64) math3d.Vec4 {
	return math3d.Vec4{
		X: float32(mporgSRGBToLinear(r)),
		Y: float32(mporgSRGBToLinear(g)),
		Z: float32(mporgSRGBToLinear(b)),
		W: float32(a),
	}
}

func mporgCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mporgCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mporgCleanZero(v[0]), mporgCleanZero(v[1]), mporgCleanZero(v[2])}
}

type mporgRNG struct {
	state uint64
}

func mporgNewRNG(seed int64) *mporgRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mporgRNG{state: s}
}

func (r *mporgRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mporgRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func (r *mporgRNG) rangeFloat(lo, hi float64) float64 {
	return lo + r.float64()*(hi-lo)
}

func mporgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-meshpipeorgan-*.tmp")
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
