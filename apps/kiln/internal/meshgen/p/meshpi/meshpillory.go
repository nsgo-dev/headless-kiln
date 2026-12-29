package meshpi

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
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

var MeshpilloryCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshpillory",
	Summary: "Generate procedural medieval stocks and pillory GLBs: a pillory, ankle stocks, a double pillory, a dais platform, a dungeon manacle post and a weathered pillory, and foot, double and covered stocks and a pillory post with a bench and a plinth",
	Define:  mplrPilloryDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"foot-plinth", "foot"}, {"double-stocks", "double"}, {"covered", "covered"}, {"post", "pillory"}},
	Command: mstkCommand,
})

const (
	mplrDefaultPreset = "standing"
	mplrDefaultScale  = 1.0
	mplrDefaultSeed   = int64(1)
	mplrMinScale      = 0.1
	mplrMaxScale      = 10.0
)

type mplrOptions struct {
	Preset       string
	Finish       string
	Scale        float64
	Open         bool
	OpenExplicit bool
	Padlock      bool
	Seed         int64
}

type mplrReport struct {
	Output    string     `json:"output"`
	Preset    string     `json:"preset"`
	Finish    string     `json:"finish"`
	Scale     float64    `json:"scale"`
	Open      bool       `json:"open"`
	Padlock   bool       `json:"padlock"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
	Bytes     int        `json:"bytes"`
}

type mplrPilloryResult struct {
	clikit.Result
	mplrReport
}

func mplrPilloryDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		open    bool
		padlock bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mplrDefaultPreset, "pillory `style`: standing, stocks, double, platform, dungeon, or weathered")
	fs.Float64Var(&scale, "scale", mplrDefaultScale, "uniform scale `factor` (0.1..10.0)")
	clikit.OpenSwitchVar(fs, &open, "open", false, "open `fraction`, 0 or 1: raise hinged top yoke open (defaults to true for weathered style)")
	fs.BoolVar(&padlock, "padlock", true, "include forged iron padlock and chain")
	fs.StringVar(&finish, "finish", "", "material `finish`: oak, darkwood, weathered, or iron (empty uses style default)")
	fs.Int64Var(&seed, "seed", mplrDefaultSeed, "deterministic PRNG `seed` for timber, hardware, and weathering variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh pillory takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh pillory needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		switch preset {
		case "standing", "stocks", "double", "platform", "dungeon", "weathered":
		default:
			return clikit.Usagef("-style must be standing, stocks, double, platform, dungeon, or weathered, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mplrMinScale || scale > mplrMaxScale {
			return clikit.Usagef("-scale must be finite and in [%.1f, %.1f], got %v", mplrMinScale, mplrMaxScale, scale)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" {
			switch finish {
			case "oak", "darkwood", "weathered", "iron":
			default:
				return clikit.Usagef("-finish must be oak, darkwood, weathered, or iron, got %q", finish)
			}
		}

		openExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "open" {
				openExplicit = true
			}
		})

		opts := mplrOptions{
			Preset:       preset,
			Finish:       finish,
			Scale:        scale,
			Open:         open,
			OpenExplicit: openExplicit,
			Padlock:      padlock,
			Seed:         seed,
		}

		rep, err := mplrWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mplrPilloryResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshpillory"},
			mplrReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, open=%v, padlock=%v, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Open, rep.Padlock, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mplrDefaultFinishForPreset(preset string) string {
	switch preset {
	case "double":
		return "darkwood"
	case "dungeon":
		return "iron"
	case "weathered":
		return "weathered"
	default:
		return "oak"
	}
}

type mplrPalette struct {
	timber      [3]float64
	timberRough float32
	timberMetal float32
	yoke        [3]float64
	yokeRough   float32
	yokeMetal   float32
	iron        [3]float64
	ironRough   float32
	ironMetal   float32
	stone       [3]float64
	stoneRough  float32
	accent      [3]float64
	accentRough float32
	accentMetal float32
}

func mplrFinishPalette(finish, preset string) mplrPalette {
	p := mplrPalette{
		timber:      [3]float64{0.34, 0.22, 0.12},
		timberRough: 0.82,
		timberMetal: 0.0,
		yoke:        [3]float64{0.44, 0.30, 0.17},
		yokeRough:   0.78,
		yokeMetal:   0.0,
		iron:        [3]float64{0.16, 0.17, 0.19},
		ironRough:   0.46,
		ironMetal:   0.86,
		stone:       [3]float64{0.42, 0.41, 0.38},
		stoneRough:  0.88,
		accent:      [3]float64{0.76, 0.68, 0.50},
		accentRough: 0.84,
		accentMetal: 0.05,
	}

	switch finish {
	case "darkwood":
		p.timber = [3]float64{0.18, 0.11, 0.07}
		p.timberRough = 0.80
		p.yoke = [3]float64{0.25, 0.16, 0.10}
		p.yokeRough = 0.76
		p.iron = [3]float64{0.14, 0.15, 0.17}
		p.ironRough = 0.44
		p.ironMetal = 0.88
		p.stone = [3]float64{0.34, 0.34, 0.33}
	case "weathered":
		p.timber = [3]float64{0.28, 0.25, 0.20}
		p.timberRough = 0.90
		p.yoke = [3]float64{0.34, 0.31, 0.25}
		p.yokeRough = 0.88
		p.iron = [3]float64{0.30, 0.18, 0.12}
		p.ironRough = 0.68
		p.ironMetal = 0.62
		p.stone = [3]float64{0.36, 0.37, 0.33}
		p.accent = [3]float64{0.22, 0.34, 0.16}
		p.accentRough = 0.92
		p.accentMetal = 0.0
	case "iron":
		p.timber = [3]float64{0.17, 0.16, 0.16}
		p.timberRough = 0.58
		p.timberMetal = 0.55
		p.yoke = [3]float64{0.21, 0.22, 0.24}
		p.yokeRough = 0.48
		p.yokeMetal = 0.82
		p.iron = [3]float64{0.12, 0.13, 0.15}
		p.ironRough = 0.38
		p.ironMetal = 0.92
		p.stone = [3]float64{0.25, 0.26, 0.27}
		p.accent = [3]float64{0.52, 0.42, 0.20}
		p.accentRough = 0.40
		p.accentMetal = 0.75
	}

	if preset == "weathered" && finish != "weathered" {
		p.accent = [3]float64{0.22, 0.34, 0.16}
		p.accentRough = 0.92
		p.accentMetal = 0.0
	}
	return p
}

type mplrBuilder struct {
	timber *mplrSubmesh
	yoke   *mplrSubmesh
	iron   *mplrSubmesh
	stone  *mplrSubmesh
	accent *mplrSubmesh
	rng    *rand.Rand
}

func mplrNewBuilder(seed int64) *mplrBuilder {
	return &mplrBuilder{
		timber: &mplrSubmesh{},
		yoke:   &mplrSubmesh{},
		iron:   &mplrSubmesh{},
		stone:  &mplrSubmesh{},
		accent: &mplrSubmesh{},
		rng:    rand.New(rand.NewSource(seed ^ 0x51a7b3d9)),
	}
}

func (b *mplrBuilder) jitter(amp float64) float64 {
	return (b.rng.Float64()*2.0 - 1.0) * amp
}

func mplrBuild(opts mplrOptions) (*scenemodel.Built, mplrReport, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mplrDefaultPreset
	}
	switch preset {
	case "standing", "stocks", "double", "platform", "dungeon", "weathered":
	default:
		return nil, mplrReport{}, fmt.Errorf("gen mesh pillory: unknown style %q", preset)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = mplrDefaultScale
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < mplrMinScale || scale > mplrMaxScale {
		return nil, mplrReport{}, fmt.Errorf("gen mesh pillory: invalid scale %v", scale)
	}

	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = mplrDefaultFinishForPreset(preset)
	}
	switch finish {
	case "oak", "darkwood", "weathered", "iron":
	default:
		return nil, mplrReport{}, fmt.Errorf("gen mesh pillory: unknown finish %q", finish)
	}

	open := opts.Open
	if !opts.OpenExplicit && preset == "weathered" {
		open = true
	}

	b := mplrNewBuilder(opts.Seed)

	switch preset {
	case "standing":
		b.buildStanding(0, 0, open, opts.Padlock, false)
	case "stocks":
		b.buildStocks(open, opts.Padlock)
	case "double":
		b.buildDouble(open, opts.Padlock)
	case "platform":
		b.buildPlatform(open, opts.Padlock)
	case "dungeon":
		b.buildDungeon(open, opts.Padlock)
	case "weathered":
		b.buildWeathered(open, opts.Padlock)
	}

	subs := []*mplrSubmesh{b.timber, b.yoke, b.iron, b.stone, b.accent}

	// Apply uniform scale around origin and ground cleanly to Y = 0.
	minY := math.Inf(1)
	for _, s := range subs {
		for i := range s.positions {
			s.positions[i].X *= float32(scale)
			s.positions[i].Y *= float32(scale)
			s.positions[i].Z *= float32(scale)
			if y := float64(s.positions[i].Y); y < minY {
				minY = y
			}
		}
	}
	if !math.IsInf(minY, 0) && math.Abs(minY) > 1e-9 {
		shift := float32(-minY)
		for _, s := range subs {
			for i := range s.positions {
				s.positions[i].Y += shift
			}
		}
	}

	pal := mplrFinishPalette(finish, preset)
	matDefs := []struct {
		sub *mplrSubmesh
		mat scenemodel.Material
	}{
		{
			sub: b.timber,
			mat: scenemodel.Material{
				Name:      "pillory_timber",
				BaseColor: math3d.Vec4{X: float32(pal.timber[0]), Y: float32(pal.timber[1]), Z: float32(pal.timber[2]), W: 1},
				Roughness: pal.timberRough,
				Metallic:  pal.timberMetal,
			},
		},
		{
			sub: b.yoke,
			mat: scenemodel.Material{
				Name:      "pillory_yoke",
				BaseColor: math3d.Vec4{X: float32(pal.yoke[0]), Y: float32(pal.yoke[1]), Z: float32(pal.yoke[2]), W: 1},
				Roughness: pal.yokeRough,
				Metallic:  pal.yokeMetal,
			},
		},
		{
			sub: b.iron,
			mat: scenemodel.Material{
				Name:      "pillory_iron",
				BaseColor: math3d.Vec4{X: float32(pal.iron[0]), Y: float32(pal.iron[1]), Z: float32(pal.iron[2]), W: 1},
				Roughness: pal.ironRough,
				Metallic:  pal.ironMetal,
			},
		},
		{
			sub: b.stone,
			mat: scenemodel.Material{
				Name:      "pillory_stone",
				BaseColor: math3d.Vec4{X: float32(pal.stone[0]), Y: float32(pal.stone[1]), Z: float32(pal.stone[2]), W: 1},
				Roughness: pal.stoneRough,
				Metallic:  0.0,
			},
		},
		{
			sub: b.accent,
			mat: scenemodel.Material{
				Name:      "pillory_accent",
				BaseColor: math3d.Vec4{X: float32(pal.accent[0]), Y: float32(pal.accent[1]), Z: float32(pal.accent[2]), W: 1},
				Roughness: pal.accentRough,
				Metallic:  pal.accentMetal,
			},
		},
	}

	parts := make([]scenemodel.Part, 0, len(matDefs))
	matNames := make([]string, 0, len(matDefs))
	for _, def := range matDefs {
		if len(def.sub.positions) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: def.sub.positions,
				Normals:   def.sub.normals,
				UVs:       def.sub.uvs,
				Indices:   def.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   def.mat,
		})
		matNames = append(matNames, def.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("pillory")
	if err := root.AddChild(node); err != nil {
		return nil, mplrReport{}, fmt.Errorf("gen mesh pillory: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"pillory": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "pillory",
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

	rep := mplrReport{
		Preset:    preset,
		Finish:    finish,
		Scale:     scale,
		Open:      open,
		Padlock:   opts.Padlock,
		Seed:      opts.Seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mplrCleanVec3(bMin),
		BoundsMax: mplrCleanVec3(bMax),
	}
	return built, rep, nil
}

func mplrWriteGLB(outPath string, opts mplrOptions) (mplrReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mplrReport{}, errors.New("gen mesh pillory: output path is required")
	}

	built, rep, err := mplrBuild(opts)
	if err != nil {
		return mplrReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mplrReport{}, fmt.Errorf("gen mesh pillory: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mplrReport{}, fmt.Errorf("gen mesh pillory: mkdir: %w", err)
	}
	if err := mplrWriteFileAtomic(outPath, glbBytes); err != nil {
		return mplrReport{}, fmt.Errorf("gen mesh pillory: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	rep.Bytes = len(glbBytes)
	return rep, nil
}

// buildStanding constructs a classic medieval standing timber pillory resting at baseY.
func (b *mplrBuilder) buildStanding(centerX, baseY float64, open, padlock, aged bool) {
	postSpacing := 0.56
	postW := 0.14
	postH := 1.72
	baseH := 0.14
	sillLenZ := 1.08

	// Heavy mortised H-frame timber base resting on baseY.
	for _, side := range []float64{-1, 1} {
		px := centerX + side*postSpacing
		// Ground skid runner along Z.
		b.timber.addBox(px-0.11, baseY, -sillLenZ*0.5, px+0.11, baseY+baseH, sillLenZ*0.5)
		// Chamfered end blocks on runner.
		for _, sz := range []float64{-1, 1} {
			zEnd := sz * (sillLenZ*0.5 + 0.04)
			b.timber.addBox(px-0.09, baseY, zEnd-0.04, px+0.09, baseY+baseH*0.72, zEnd+0.04)
		}
		// Iron corner strap over runner-to-post mortise.
		b.iron.addBox(px-0.115, baseY+baseH-0.02, -0.11, px+0.115, baseY+baseH+0.015, 0.11)
	}
	// Transverse base tie beam connecting the two skids.
	b.timber.addBox(centerX-postSpacing-0.06, baseY+0.02, -0.10, centerX+postSpacing+0.06, baseY+baseH, 0.10)
	// Lower foot-rest stretcher rail.
	b.timber.addBox(centerX-postSpacing+0.05, baseY+0.34, -0.055, centerX+postSpacing-0.05, baseY+0.44, 0.055)

	// Twin upright posts with tenon caps and diagonal knee braces.
	for _, side := range []float64{-1, 1} {
		px := centerX + side*postSpacing
		leanX := 0.0
		if aged {
			leanX = b.jitter(0.025)
		}
		topX := px + leanX
		b.timber.addBeam(mplrVec3{px, baseY + baseH, 0}, mplrVec3{topX, baseY + baseH + postH, 0}, postW, postW)
		// Decorative beveled cap on top of post.
		b.timber.addBox(topX-postW*0.62, baseY+baseH+postH, -postW*0.62, topX+postW*0.62, baseY+baseH+postH+0.06, postW*0.62)
		b.timber.addBox(topX-postW*0.44, baseY+baseH+postH+0.06, -postW*0.44, topX+postW*0.44, baseY+baseH+postH+0.10, postW*0.44)

		// Front and back diagonal knee braces from skid to upright post.
		for _, sz := range []float64{-1, 1} {
			b.timber.addBeam(
				mplrVec3{px, baseY + baseH*0.8, sz * (sillLenZ*0.5 - 0.10)},
				mplrVec3{px + leanX*0.35, baseY + baseH + 0.62, sz * 0.05},
				0.08, 0.08,
			)
		}
		// Inner lower knee brace to transverse tie beam.
		b.timber.addBeam(
			mplrVec3{px - side*0.34, baseY + baseH*0.8, 0},
			mplrVec3{px, baseY + baseH + 0.42, 0},
			0.075, 0.075,
		)

		// Iron collar band near base of post.
		b.iron.addBox(px-postW*0.56, baseY+baseH+0.12, -postW*0.56, px+postW*0.56, baseY+baseH+0.17, postW*0.56)
		// Iron tie-down ring bolted to outer face of post.
		ringX := px + side*(postW*0.5+0.025)
		ringY := baseY + baseH + 0.88
		b.iron.addBox(px+side*postW*0.48, ringY-0.03, -0.03, ringX+side*0.015, ringY+0.03, 0.03)
		b.iron.addTorus(mplrVec3{ringX + side*0.03, ringY - 0.04, 0}, mplrVec3{0, 0, 1}, 0.045, 0.011, 12, 6)
	}

	// Split-board neck-and-wrist yoke assembly.
	yokeSplitY := baseY + baseH + 1.24
	yokeHalfH := 0.18
	yokeThick := 0.075
	yokeX0 := centerX - postSpacing + postW*0.5 - 0.01
	yokeX1 := centerX + postSpacing - postW*0.5 + 0.01
	cutouts := []mplrCutout{
		{cx: centerX - 0.31, r: 0.052},
		{cx: centerX, r: 0.095},
		{cx: centerX + 0.31, r: 0.052},
	}
	b.addYokeAssembly(yokeX0, yokeX1, yokeSplitY, yokeHalfH, yokeThick, cutouts, open, padlock)
}

// buildStocks constructs low seated medieval ankle stocks with a heavy timber bench behind them.
func (b *mplrBuilder) buildStocks(open, padlock bool) {
	postSpacing := 0.48
	postW := 0.11
	postH := 0.82
	skidH := 0.10
	skidLenZ := 0.86

	// Twin low trestle feet resting on Y = 0.
	for _, side := range []float64{-1, 1} {
		px := side * postSpacing
		b.timber.addBox(px-0.09, 0, -skidLenZ*0.5, px+0.09, skidH, skidLenZ*0.5)
		b.timber.addBox(px-postW*0.5, skidH, -postW*0.5, px+postW*0.5, skidH+postH, postW*0.5)
		// Cap.
		b.timber.addBox(px-postW*0.60, skidH+postH, -postW*0.60, px+postW*0.60, skidH+postH+0.04, postW*0.60)
		// Front/back braces.
		for _, sz := range []float64{-1, 1} {
			b.timber.addBeam(
				mplrVec3{px, skidH * 0.8, sz * (skidLenZ*0.5 - 0.08)},
				mplrVec3{px, skidH + 0.36, sz * 0.04},
				0.065, 0.065,
			)
		}
		// Iron base reinforcement plates.
		b.iron.addBox(px-0.095, skidH-0.015, -0.09, px+0.095, skidH+0.015, 0.09)
	}
	// Bottom cross tie rail.
	b.timber.addBox(-postSpacing+0.04, 0.02, -0.06, postSpacing-0.04, skidH, 0.06)

	// Ankle split-board yoke with twin ankle cutouts.
	yokeSplitY := skidH + 0.44
	yokeHalfH := 0.15
	yokeThick := 0.07
	yokeX0 := -postSpacing + postW*0.5 - 0.01
	yokeX1 := postSpacing - postW*0.5 + 0.01
	cutouts := []mplrCutout{
		{cx: -0.17, r: 0.062},
		{cx: 0.17, r: 0.062},
	}
	b.addYokeAssembly(yokeX0, yokeX1, yokeSplitY, yokeHalfH, yokeThick, cutouts, open, padlock)

	// Heavy medieval timber bench positioned behind the stocks (negative Z).
	benchZ := -0.78
	benchW := 1.12
	benchD := 0.34
	benchH := 0.46
	seatThick := 0.065

	// Thick plank seat (two planks with subtle gap).
	b.yoke.addBox(-benchW*0.5, benchH-seatThick, benchZ-benchD*0.5, benchW*0.5, benchH, benchZ-0.006)
	b.yoke.addBox(-benchW*0.5, benchH-seatThick, benchZ+0.006, benchW*0.5, benchH, benchZ+benchD*0.5)

	// Mortised bench trestle legs and longitudinal stretcher rail.
	for _, side := range []float64{-1, 1} {
		lx := side * (benchW*0.5 - 0.16)
		// Splayed A-frame legs.
		b.timber.addBeam(mplrVec3{lx, 0, benchZ - benchD*0.44}, mplrVec3{lx, benchH - seatThick, benchZ - benchD*0.24}, 0.07, 0.07)
		b.timber.addBeam(mplrVec3{lx, 0, benchZ + benchD*0.44}, mplrVec3{lx, benchH - seatThick, benchZ + benchD*0.24}, 0.07, 0.07)
		// Under-seat cleat.
		b.timber.addBox(lx-0.045, benchH-seatThick-0.055, benchZ-benchD*0.42, lx+0.045, benchH-seatThick, benchZ+benchD*0.42)
		// Lower leg tie.
		b.timber.addBox(lx-0.04, 0.12, benchZ-benchD*0.36, lx+0.04, 0.18, benchZ+benchD*0.36)
	}
	// Central stretcher beam with wedged tenons.
	b.timber.addBox(-(benchW*0.5 - 0.08), 0.14, benchZ-0.035, benchW*0.5-0.08, 0.21, benchZ+0.035)
}

// buildDouble constructs a wide double-bay village square pillory on a timber plank platform.
func (b *mplrBuilder) buildDouble(open, padlock bool) {
	platW := 2.66
	platD := 1.48
	platH := 0.22

	// Timber platform perimeter frame and deck planks resting on Y = 0.
	b.timber.addBox(-platW*0.5, 0, -platD*0.5, platW*0.5, platH-0.05, platD*0.5)
	plankCount := 8
	plankD := (platD - 0.08) / float64(plankCount)
	for i := 0; i < plankCount; i++ {
		z0 := -platD*0.5 + 0.04 + float64(i)*plankD + 0.005
		z1 := z0 + plankD - 0.010
		jitterH := b.jitter(0.004)
		b.yoke.addBox(-platW*0.5+0.02, platH-0.05, z0, platW*0.5-0.02, platH+jitterH, z1)
	}
	// Iron corner straps on platform.
	for _, sx := range []float64{-1, 1} {
		for _, sz := range []float64{-1, 1} {
			cx := sx * (platW*0.5 - 0.06)
			cz := sz * (platD*0.5 - 0.06)
			b.iron.addBox(cx-0.065, 0.02, cz-0.065, cx+0.065, platH+0.008, cz+0.065)
		}
	}

	// Three upright posts (left, center divider, right) on top of platform.
	postXs := []float64{-1.08, 0.0, 1.08}
	postW := 0.15
	postH := 1.72
	for _, px := range postXs {
		b.timber.addBox(px-postW*0.5, platH, -postW*0.5, px+postW*0.5, platH+postH, postW*0.5)
		// Post cap finial.
		b.timber.addBox(px-postW*0.64, platH+postH, -postW*0.64, px+postW*0.64, platH+postH+0.06, postW*0.64)
		b.timber.addBox(px-postW*0.42, platH+postH+0.06, -postW*0.42, px+postW*0.42, platH+postH+0.11, postW*0.42)
		// Front and rear knee braces.
		for _, sz := range []float64{-1, 1} {
			b.timber.addBeam(
				mplrVec3{px, platH, sz * 0.56},
				mplrVec3{px, platH + 0.60, sz * 0.06},
				0.08, 0.08,
			)
		}
		// Iron base collar.
		b.iron.addBox(px-postW*0.56, platH+0.06, -postW*0.56, px+postW*0.56, platH+0.11, postW*0.56)
	}

	// Overhead tie beam spanning all three posts.
	b.timber.addBox(-1.18, platH+postH-0.14, -0.06, 1.18, platH+postH-0.02, 0.06)
	// Lower foot-rest stretcher rail.
	b.timber.addBox(-1.02, platH+0.34, -0.055, 1.02, platH+0.43, 0.055)

	// Two side-by-side hinged neck-and-wrist yoke bays.
	yokeSplitY := platH + 1.24
	yokeHalfH := 0.175
	yokeThick := 0.075
	for _, bayCenter := range []float64{-0.54, 0.54} {
		x0 := bayCenter - 0.54 + postW*0.5 - 0.01
		x1 := bayCenter + 0.54 - postW*0.5 + 0.01
		cutouts := []mplrCutout{
			{cx: bayCenter - 0.29, r: 0.050},
			{cx: bayCenter, r: 0.090},
			{cx: bayCenter + 0.29, r: 0.050},
		}
		b.addYokeAssembly(x0, x1, yokeSplitY, yokeHalfH, yokeThick, cutouts, open, padlock)
	}
}

// buildPlatform constructs an elevated octagonal stone/timber market-square pillory dais with wooden steps and notice signpost.
func (b *mplrBuilder) buildPlatform(open, padlock bool) {
	// Two-tier octagonal stone dais resting on Y = 0.
	tier1H := 0.24
	tier2H := 0.24
	daisTopY := tier1H + tier2H
	b.stone.addPrism(0, 0, 0, 1.82, tier1H, 8, math.Pi/8)
	b.stone.addPrism(0, tier1H, 0, 1.62, tier2H, 8, math.Pi/8)

	// Timber rim coping around the upper octagonal deck.
	b.timber.addPrism(0, daisTopY-0.04, 0, 1.66, 0.045, 8, math.Pi/8)

	// Wooden approach steps on the +Z front side.
	stepW := 0.92
	stepDepth := 0.26
	stepCount := 3
	startZ := 1.48
	for i := 0; i < stepCount; i++ {
		yTop := daisTopY * float64(stepCount-i) / float64(stepCount)
		yBot := 0.0
		if i == 0 {
			yBot = yTop - 0.16
		}
		z0 := startZ + float64(i)*stepDepth
		z1 := z0 + stepDepth
		b.yoke.addBox(-stepW*0.5, yBot, z0, stepW*0.5, yTop, z1)
	}
	// Stair stringer beams on both sides of steps.
	for _, side := range []float64{-1, 1} {
		sx := side * (stepW*0.5 + 0.04)
		b.timber.addBeam(
			mplrVec3{sx, 0.04, startZ + float64(stepCount)*stepDepth},
			mplrVec3{sx, daisTopY - 0.02, startZ - 0.06},
			0.075, 0.12,
		)
	}

	// Standing pillory centered on top of the octagonal dais.
	b.buildStanding(-0.18, daisTopY, open, padlock, false)

	// Market-square notice signpost beside the pillory on the right side of the dais.
	signX := 1.04
	signZ := 0.18
	postH := 1.96
	b.timber.addBox(signX-0.06, daisTopY, signZ-0.06, signX+0.06, daisTopY+postH, signZ+0.06)
	// Base brace collar.
	b.iron.addBox(signX-0.075, daisTopY+0.04, signZ-0.075, signX+0.075, daisTopY+0.10, signZ+0.075)
	// Cross-arm and angled brace.
	b.timber.addBox(signX-0.36, daisTopY+postH-0.14, signZ-0.045, signX+0.36, daisTopY+postH-0.05, signZ+0.045)
	b.timber.addBeam(mplrVec3{signX, daisTopY + postH - 0.44, signZ}, mplrVec3{signX - 0.24, daisTopY + postH - 0.10, signZ}, 0.045, 0.045)
	// Gabled wooden cap over notice board.
	b.timber.addBeam(mplrVec3{signX - 0.36, daisTopY + postH - 0.04, signZ}, mplrVec3{signX, daisTopY + postH + 0.14, signZ}, 0.05, 0.16)
	b.timber.addBeam(mplrVec3{signX + 0.36, daisTopY + postH - 0.04, signZ}, mplrVec3{signX, daisTopY + postH + 0.14, signZ}, 0.05, 0.16)
	// Wooden backing board + parchment decree notice pinned on front.
	b.yoke.addBox(signX-0.28, daisTopY+postH-0.78, signZ+0.03, signX+0.28, daisTopY+postH-0.18, signZ+0.07)
	b.accent.addBox(signX-0.22, daisTopY+postH-0.70, signZ+0.07, signX+0.22, daisTopY+postH-0.25, signZ+0.082)
	// Iron nail pins at parchment corners.
	for _, nx := range []float64{-0.18, 0.18} {
		for _, ny := range []float64{-0.66, -0.29} {
			b.iron.addBox(signX+nx-0.012, daisTopY+postH+ny-0.012, signZ+0.078, signX+nx+0.012, daisTopY+postH+ny+0.012, signZ+0.095)
		}
	}
}

// buildDungeon constructs a dark iron-bound dungeon pillar with chained wrist shackles and heavy iron rings.
func (b *mplrBuilder) buildDungeon(open, padlock bool) {
	// Heavy octagonal flagstone plinth resting on Y = 0.
	plinthH := 0.26
	b.stone.addPrism(0, 0, 0, 0.72, plinthH, 8, math.Pi/8)
	b.stone.addPrism(0, plinthH, 0, 0.56, 0.10, 8, math.Pi/8)

	pillarBaseY := plinthH + 0.10
	pillarH := 2.18
	pillarR := 0.24

	// Massive octagonal dark timber/iron-clad pillar shaft.
	b.timber.addPrism(0, pillarBaseY, 0, pillarR, pillarH, 8, math.Pi/8)
	// Stepped iron capital at top.
	b.iron.addPrism(0, pillarBaseY+pillarH, 0, pillarR*1.22, 0.09, 8, math.Pi/8)
	b.iron.addPrism(0, pillarBaseY+pillarH+0.09, 0, pillarR*0.90, 0.07, 8, math.Pi/8)

	// Riveted forged iron hoop bands along the pillar shaft.
	bandYs := []float64{0.18, 0.72, 1.28, 1.82, 2.06}
	for _, dy := range bandYs {
		by := pillarBaseY + dy
		b.iron.addPrism(0, by, 0, pillarR*1.08, 0.075, 8, math.Pi/8)
		// Rivet studs around each hoop band.
		for k := 0; k < 8; k++ {
			ang := float64(k)*math.Pi/4.0 + math.Pi/8.0
			rx := math.Cos(ang) * (pillarR * 1.06)
			rz := math.Sin(ang) * (pillarR * 1.06)
			b.iron.addBox(rx-0.016, by+0.02, rz-0.016, rx+0.016, by+0.055, rz+0.016)
		}
	}

	// Upper iron cross-beam shackle bar near top of pillar.
	barY := pillarBaseY + 1.84
	b.iron.addBox(-0.66, barY-0.045, -0.045, 0.66, barY+0.045, 0.045)
	// Forged iron gusset brackets supporting the cross-beam.
	for _, side := range []float64{-1, 1} {
		b.iron.addBeam(
			mplrVec3{side * pillarR * 0.92, barY - 0.34, 0},
			mplrVec3{side * 0.44, barY - 0.03, 0},
			0.04, 0.04,
		)
	}

	// Hinged iron neck collar mounted on front of pillar at chest height.
	collarY := pillarBaseY + 1.32
	collarZ := pillarR + 0.09
	b.iron.addBox(-0.06, collarY-0.04, pillarR-0.04, 0.06, collarY+0.04, collarZ-0.07)
	// Fixed back half of neck collar.
	b.addHalfCollar(mplrVec3{0, collarY, collarZ}, 0.095, 0.022, math.Pi, 2*math.Pi, 0)
	// Front hinged half of neck collar (swings open when open=true).
	collarOpen := 0.0
	if open {
		collarOpen = 0.85
	}
	b.addHalfCollar(mplrVec3{0, collarY, collarZ}, 0.095, 0.022, 0, math.Pi, collarOpen)

	// Heavy iron anchor rings and hanging chains with wrist manacle cuffs on both sides.
	for _, side := range []float64{-1, 1} {
		anchorX := side * 0.56
		anchorY := barY - 0.045
		// Heavy anchor ring on cross-beam end.
		b.iron.addTorus(mplrVec3{anchorX, anchorY - 0.05, 0}, mplrVec3{0, 0, 1}, 0.055, 0.014, 14, 6)

		// Hanging chain of interlocking torus links.
		chainLinks := 8
		linkStep := 0.068
		curY := anchorY - 0.11
		for i := 0; i < chainLinks; i++ {
			normal := mplrVec3{0, 0, 1}
			if i%2 == 1 {
				normal = mplrVec3{1, 0, 0}
			}
			swayX := b.jitter(0.008)
			swayZ := b.jitter(0.008)
			b.iron.addTorus(mplrVec3{anchorX + swayX, curY, swayZ}, normal, 0.042, 0.011, 12, 6)
			curY -= linkStep
		}

		// Heavy iron wrist manacle cuff at the end of each chain.
		cuffY := curY - 0.035
		cuffNormal := mplrVec3{0, 1, 0}
		if open {
			// Split open C-shaped shackle cuff.
			b.addHalfCollar(mplrVec3{anchorX, cuffY, 0}, 0.058, 0.015, 0.35, 2*math.Pi-0.35, 0)
		} else {
			b.iron.addTorus(mplrVec3{anchorX, cuffY, 0}, cuffNormal, 0.058, 0.015, 14, 6)
		}

		// Lower ankle tether ring on plinth side.
		b.iron.addTorus(mplrVec3{side * (pillarR + 0.055), pillarBaseY + 0.22, 0.06}, mplrVec3{1, 0, 0}, 0.052, 0.013, 12, 6)
	}

	if padlock {
		// Heavy dungeon padlock hanging from the neck collar clasp.
		b.addPadlock(0.115, collarY-0.02, collarZ+0.02)
	}
}

// buildWeathered constructs a mossy/aged abandoned medieval square pillory with cracked stone base and moss clusters.
func (b *mplrBuilder) buildWeathered(open, padlock bool) {
	// Cracked uneven cobblestone plinth slab resting on Y = 0.
	slabH := 0.11
	b.stone.addBox(-0.96, 0, -0.72, 0.96, slabH, 0.72)
	// Scattered weathered cobblestones around the slab perimeter.
	for i := 0; i < 10; i++ {
		ang := float64(i) * (2.0 * math.Pi / 10.0)
		rx := math.Cos(ang) * (0.95 + b.jitter(0.12))
		rz := math.Sin(ang) * (0.74 + b.jitter(0.10))
		cw := 0.14 + math.Abs(b.jitter(0.06))
		cd := 0.12 + math.Abs(b.jitter(0.05))
		ch := 0.055 + math.Abs(b.jitter(0.03))
		b.stone.addBox(rx-cw*0.5, 0, rz-cd*0.5, rx+cw*0.5, ch, rz+cd*0.5)
	}

	// Aged standing pillory on top of the weathered stone slab.
	b.buildStanding(0, slabH, open, padlock, true)

	// Organic moss patches clinging to base corners, skids, and post caps.
	mossSpots := []struct {
		x, y, z    float64
		rx, ry, rz float64
	}{
		{-0.64, slabH + 0.14, 0.42, 0.14, 0.045, 0.12},
		{0.58, slabH + 0.14, -0.38, 0.16, 0.050, 0.14},
		{-0.22, slabH + 0.02, 0.56, 0.18, 0.035, 0.10},
		{0.34, slabH + 0.02, -0.52, 0.15, 0.035, 0.11},
		{-0.56, slabH + 1.92, 0.02, 0.11, 0.038, 0.10},
		{0.56, slabH + 1.92, -0.02, 0.10, 0.032, 0.09},
		{-0.10, slabH + 1.24, 0.03, 0.12, 0.028, 0.06},
	}
	for _, m := range mossSpots {
		mx := m.x + b.jitter(0.03)
		mz := m.z + b.jitter(0.03)
		b.accent.addEllipsoid(mplrVec3{mx, m.y, mz}, m.rx, m.ry, m.rz, 8, 5)
	}
}

type mplrCutout struct {
	cx float64
	r  float64
}

// addYokeAssembly builds a split-board yoke (lower fixed board + upper hinged board) with forged iron hinges, hasp, and optional padlock.
func (b *mplrBuilder) addYokeAssembly(x0, x1, splitY, halfH, thick float64, cutouts []mplrCutout, open, padlock bool) {
	z0 := -thick * 0.5
	z1 := thick * 0.5

	// Sort cutouts left-to-right for deterministic span partitioning.
	sorted := make([]mplrCutout, len(cutouts))
	copy(sorted, cutouts)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].cx < sorted[j].cx })

	// Lower fixed yoke board.
	b.addSplitYokeHalf(x0, x1, splitY-halfH, splitY, z0, z1, sorted, false, mplrIdentityXform)

	// Upper hinged yoke board, pivoting around the left iron hinge knuckle.
	pivot := mplrVec3{x0 + 0.02, splitY, 0}
	openAngle := 0.0
	if open {
		openAngle = (38.0 + b.rng.Float64()*10.0) * math.Pi / 180.0
	}
	topXform := mplrPivotRotZ(pivot, openAngle)
	b.addSplitYokeHalf(x0, x1, splitY, splitY+halfH, z0, z1, sorted, true, topXform)

	// Forged iron strap hinge on left end (lower leaf fixed, upper leaf rotates with top board).
	strapLen := 0.15
	strapW := 0.038
	strapT := 0.012
	for _, zFace := range []float64{z0 - strapT, z1} {
		// Lower hinge leaf.
		b.iron.addBoxXform(x0+0.01, splitY-halfH*0.68, zFace, x0+0.01+strapLen, splitY-halfH*0.68+strapW, zFace+strapT, mplrIdentityXform)
		// Upper hinge leaf (moves with top board).
		b.iron.addBoxXform(x0+0.01, splitY+halfH*0.68-strapW, zFace, x0+0.01+strapLen, splitY+halfH*0.68, zFace+strapT, topXform)
	}
	// Vertical hinge knuckle barrel and pin on left edge.
	b.iron.addCylinder(mplrVec3{pivot.x, splitY - 0.045, z1 + 0.008}, mplrVec3{pivot.x, splitY + 0.045, z1 + 0.008}, 0.016, 10)
	b.iron.addCylinder(mplrVec3{pivot.x, splitY - 0.045, z0 - 0.008}, mplrVec3{pivot.x, splitY + 0.045, z0 - 0.008}, 0.016, 10)

	// Forged iron hasp and staple clasp on right end.
	haspX0 := x1 - 0.14
	haspX1 := x1 - 0.01
	// Upper hasp strap attached to upper board.
	b.iron.addBoxXform(haspX0, splitY+0.02, z1, haspX1, splitY+0.06, z1+strapT, topXform)
	// Vertical hasp drop tongue hanging over split seam.
	b.iron.addBoxXform(haspX1-0.045, splitY-0.085, z1+0.004, haspX1-0.01, splitY+0.04, z1+0.018, topXform)
	// Lower staple loop fixed to lower board.
	b.iron.addBox(haspX1-0.052, splitY-0.075, z1, haspX1-0.004, splitY-0.045, z1+0.012)
	b.iron.addTorus(mplrVec3{haspX1 - 0.028, splitY - 0.06, z1 + 0.020}, mplrVec3{1, 0, 0}, 0.018, 0.006, 10, 6)

	// Decorative iron bolt studs along yoke straps.
	for _, bx := range []float64{x0 + 0.05, x0 + 0.11} {
		b.iron.addBox(bx-0.009, splitY-halfH*0.68+0.01, z1+strapT, bx+0.009, splitY-halfH*0.68+0.028, z1+strapT+0.008)
		b.iron.addBoxXform(bx-0.009, splitY+halfH*0.68-0.028, z1+strapT, bx+0.009, splitY+halfH*0.68-0.01, z1+strapT+0.008, topXform)
	}

	if padlock {
		// Forged iron padlock + short retaining chain attached to the lower staple.
		lockX := haspX1 - 0.028
		lockY := splitY - 0.075
		lockZ := z1 + 0.026
		b.addPadlock(lockX, lockY, lockZ)

		// Short 4-link iron chain draping from padlock side to right post.
		for i := 0; i < 4; i++ {
			t := float64(i) / 3.0
			cx := lockX + 0.03 + t*0.075
			cy := lockY - 0.06 - math.Sin(t*math.Pi)*0.045
			cz := lockZ - t*0.015
			nrm := mplrVec3{0, 0, 1}
			if i%2 == 1 {
				nrm = mplrVec3{1, 0, 0}
			}
			b.iron.addTorus(mplrVec3{cx, cy, cz}, nrm, 0.016, 0.005, 10, 5)
		}
	}
}

// addPadlock adds a forged iron padlock with U-shackle and keyhole escutcheon plate.
func (b *mplrBuilder) addPadlock(x, y, z float64) {
	// U-shackle loop at top of padlock.
	b.iron.addTorus(mplrVec3{x, y - 0.012, z}, mplrVec3{0, 0, 1}, 0.022, 0.006, 12, 6)
	// Chunky iron padlock body.
	bodyW := 0.056
	bodyH := 0.068
	bodyD := 0.028
	b.iron.addBox(x-bodyW*0.5, y-0.028-bodyH, z-bodyD*0.5, x+bodyW*0.5, y-0.028, z+bodyD*0.5)
	// Brass/accent keyhole escutcheon plate on front of lock body.
	b.accent.addBox(x-0.011, y-0.028-bodyH*0.72, z+bodyD*0.5, x+0.011, y-0.028-bodyH*0.26, z+bodyD*0.5+0.005)
}

// addHalfCollar adds a curved iron half-collar arc in the XZ plane around center, optionally rotated open around the left pivot.
func (b *mplrBuilder) addHalfCollar(center mplrVec3, radius, tubeR, startAng, endAng, openAngle float64) {
	steps := 12
	pivot := mplrVec3{center.x - radius, center.y, center.z}
	rotY := func(p mplrVec3) mplrVec3 {
		if math.Abs(openAngle) < 1e-9 {
			return p
		}
		dx := p.x - pivot.x
		dz := p.z - pivot.z
		c, s := math.Cos(openAngle), math.Sin(openAngle)
		return mplrVec3{pivot.x + dx*c - dz*s, p.y, pivot.z + dx*s + dz*c}
	}
	for i := 0; i < steps; i++ {
		a0 := startAng + (endAng-startAng)*float64(i)/float64(steps)
		a1 := startAng + (endAng-startAng)*float64(i+1)/float64(steps)
		p0 := rotY(mplrVec3{center.x + math.Cos(a0)*radius, center.y, center.z + math.Sin(a0)*radius})
		p1 := rotY(mplrVec3{center.x + math.Cos(a1)*radius, center.y, center.z + math.Sin(a1)*radius})
		b.iron.addCylinder(p0, p1, tubeR, 8)
	}
}

// addSplitYokeHalf builds either the lower or upper half of a split yoke board with semicircular cutouts.
func (b *mplrBuilder) addSplitYokeHalf(x0, x1, yBot, yTop, z0, z1 float64, cutouts []mplrCutout, isTop bool, xform mplrXform) {
	curX := x0
	const arcSteps = 12

	for _, c := range cutouts {
		leftX := c.cx - c.r
		rightX := c.cx + c.r
		if leftX > curX+1e-6 {
			b.yoke.addBoxXform(curX, yBot, z0, leftX, yTop, z1, xform)
		}

		for i := 0; i < arcSteps; i++ {
			t0 := float64(i) / float64(arcSteps)
			t1 := float64(i+1) / float64(arcSteps)

			var a0, a1 float64
			if !isTop {
				// Semicircle dipping downward from yTop: angle pi -> 2*pi.
				a0 = math.Pi + t0*math.Pi
				a1 = math.Pi + t1*math.Pi
			} else {
				// Semicircle rising upward from yBot: angle pi -> 0.
				a0 = math.Pi - t0*math.Pi
				a1 = math.Pi - t1*math.Pi
			}

			ax := c.cx + c.r*math.Cos(a0)
			bx := c.cx + c.r*math.Cos(a1)
			var ay, by float64
			if !isTop {
				ay = yTop + c.r*math.Sin(a0)
				by = yTop + c.r*math.Sin(a1)
			} else {
				ay = yBot + c.r*math.Sin(a0)
				by = yBot + c.r*math.Sin(a1)
			}

			midAng := 0.5 * (a0 + a1)
			innerN := mplrVec3{-math.Cos(midAng), -math.Sin(midAng), 0}

			if !isTop {
				// Front (+Z)
				b.yoke.addQuadXform(
					mplrVec3{ax, yBot, z1}, mplrVec3{bx, yBot, z1},
					mplrVec3{bx, by, z1}, mplrVec3{ax, ay, z1},
					mplrVec3{0, 0, 1}, t0, 0, t1, 1, xform,
				)
				// Back (-Z)
				b.yoke.addQuadXform(
					mplrVec3{bx, yBot, z0}, mplrVec3{ax, yBot, z0},
					mplrVec3{ax, ay, z0}, mplrVec3{bx, by, z0},
					mplrVec3{0, 0, -1}, t0, 0, t1, 1, xform,
				)
				// Bottom (-Y)
				b.yoke.addQuadXform(
					mplrVec3{ax, yBot, z0}, mplrVec3{bx, yBot, z0},
					mplrVec3{bx, yBot, z1}, mplrVec3{ax, yBot, z1},
					mplrVec3{0, -1, 0}, t0, 0, t1, 1, xform,
				)
				// Inner curved cutout lining (facing up/inward into hole).
				b.yoke.addQuadXform(
					mplrVec3{ax, ay, z1}, mplrVec3{bx, by, z1},
					mplrVec3{bx, by, z0}, mplrVec3{ax, ay, z0},
					innerN, t0, 0, t1, 1, xform,
				)
			} else {
				// Front (+Z)
				b.yoke.addQuadXform(
					mplrVec3{ax, ay, z1}, mplrVec3{bx, by, z1},
					mplrVec3{bx, yTop, z1}, mplrVec3{ax, yTop, z1},
					mplrVec3{0, 0, 1}, t0, 0, t1, 1, xform,
				)
				// Back (-Z)
				b.yoke.addQuadXform(
					mplrVec3{bx, by, z0}, mplrVec3{ax, ay, z0},
					mplrVec3{ax, yTop, z0}, mplrVec3{bx, yTop, z0},
					mplrVec3{0, 0, -1}, t0, 0, t1, 1, xform,
				)
				// Top (+Y)
				b.yoke.addQuadXform(
					mplrVec3{ax, yTop, z1}, mplrVec3{bx, yTop, z1},
					mplrVec3{bx, yTop, z0}, mplrVec3{ax, yTop, z0},
					mplrVec3{0, 1, 0}, t0, 0, t1, 1, xform,
				)
				// Inner curved cutout lining (facing down/inward into hole).
				b.yoke.addQuadXform(
					mplrVec3{ax, ay, z0}, mplrVec3{bx, by, z0},
					mplrVec3{bx, by, z1}, mplrVec3{ax, ay, z1},
					innerN, t0, 0, t1, 1, xform,
				)
			}
		}
		curX = rightX
	}

	if x1 > curX+1e-6 {
		b.yoke.addBoxXform(curX, yBot, z0, x1, yTop, z1, xform)
	}
}

// Geometry helpers (all mplr-prefixed).

type mplrVec3 struct {
	x, y, z float64
}

type mplrXform struct {
	pos func(mplrVec3) mplrVec3
	nrm func(mplrVec3) mplrVec3
}

var mplrIdentityXform = mplrXform{
	pos: func(v mplrVec3) mplrVec3 { return v },
	nrm: func(v mplrVec3) mplrVec3 { return v },
}

func mplrPivotRotZ(pivot mplrVec3, angle float64) mplrXform {
	if math.Abs(angle) < 1e-9 {
		return mplrIdentityXform
	}
	c, s := math.Cos(angle), math.Sin(angle)
	return mplrXform{
		pos: func(v mplrVec3) mplrVec3 {
			dx := v.x - pivot.x
			dy := v.y - pivot.y
			return mplrVec3{
				x: pivot.x + dx*c - dy*s,
				y: pivot.y + dx*s + dy*c,
				z: v.z,
			}
		},
		nrm: func(n mplrVec3) mplrVec3 {
			return mplrVec3{
				x: n.x*c - n.y*s,
				y: n.x*s + n.y*c,
				z: n.z,
			}
		},
	}
}

func mplrAdd(a, b mplrVec3) mplrVec3           { return mplrVec3{a.x + b.x, a.y + b.y, a.z + b.z} }
func mplrSub(a, b mplrVec3) mplrVec3           { return mplrVec3{a.x - b.x, a.y - b.y, a.z - b.z} }
func mplrScale(a mplrVec3, s float64) mplrVec3 { return mplrVec3{a.x * s, a.y * s, a.z * s} }

func mplrCross(a, b mplrVec3) mplrVec3 {
	return mplrVec3{
		x: a.y*b.z - a.z*b.y,
		y: a.z*b.x - a.x*b.z,
		z: a.x*b.y - a.y*b.x,
	}
}

func mplrNormalize3(x, y, z float64) (float64, float64, float64) {
	l := math.Sqrt(x*x + y*y + z*z)
	if l < 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return 0, 1, 0
	}
	return x / l, y / l, z / l
}

func mplrUnit(v mplrVec3) mplrVec3 {
	nx, ny, nz := mplrNormalize3(v.x, v.y, v.z)
	return mplrVec3{nx, ny, nz}
}

func mplrOrthoBasis(axis mplrVec3) (mplrVec3, mplrVec3, mplrVec3) {
	w := mplrUnit(axis)
	ref := mplrVec3{0, 1, 0}
	if math.Abs(w.y) > 0.92 {
		ref = mplrVec3{1, 0, 0}
	}
	u := mplrUnit(mplrCross(ref, w))
	v := mplrUnit(mplrCross(w, u))
	return u, v, w
}

type mplrSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mplrSubmesh) addVertex(px, py, pz, nx, ny, nz, u, v float64) uint32 {
	nx, ny, nz = mplrNormalize3(nx, ny, nz)
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(px), Y: float32(py), Z: float32(pz)})
	m.normals = append(m.normals, math3d.Vec3{X: float32(nx), Y: float32(ny), Z: float32(nz)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mplrSubmesh) addTri(a, b, c uint32) {
	m.indices = append(m.indices, a, b, c)
}

func (m *mplrSubmesh) addQuad(a, b, c, d, n mplrVec3, u0, v0, u1, v1 float64) {
	ia := m.addVertex(a.x, a.y, a.z, n.x, n.y, n.z, u0, v0)
	ib := m.addVertex(b.x, b.y, b.z, n.x, n.y, n.z, u1, v0)
	ic := m.addVertex(c.x, c.y, c.z, n.x, n.y, n.z, u1, v1)
	id := m.addVertex(d.x, d.y, d.z, n.x, n.y, n.z, u0, v1)
	m.addTri(ia, ib, ic)
	m.addTri(ia, ic, id)
}

func (m *mplrSubmesh) addQuadXform(a, b, c, d, n mplrVec3, u0, v0, u1, v1 float64, xform mplrXform) {
	m.addQuad(xform.pos(a), xform.pos(b), xform.pos(c), xform.pos(d), xform.nrm(n), u0, v0, u1, v1)
}

func (m *mplrSubmesh) addBox(x0, y0, z0, x1, y1, z1 float64) {
	m.addBoxXform(x0, y0, z0, x1, y1, z1, mplrIdentityXform)
}

func (m *mplrSubmesh) addBoxXform(x0, y0, z0, x1, y1, z1 float64, xform mplrXform) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	if z1 < z0 {
		z0, z1 = z1, z0
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if dx < 1e-7 || dy < 1e-7 || dz < 1e-7 {
		return
	}
	// +Z
	m.addQuadXform(mplrVec3{x0, y0, z1}, mplrVec3{x1, y0, z1}, mplrVec3{x1, y1, z1}, mplrVec3{x0, y1, z1}, mplrVec3{0, 0, 1}, 0, 0, dx, dy, xform)
	// -Z
	m.addQuadXform(mplrVec3{x1, y0, z0}, mplrVec3{x0, y0, z0}, mplrVec3{x0, y1, z0}, mplrVec3{x1, y1, z0}, mplrVec3{0, 0, -1}, 0, 0, dx, dy, xform)
	// +X
	m.addQuadXform(mplrVec3{x1, y0, z1}, mplrVec3{x1, y0, z0}, mplrVec3{x1, y1, z0}, mplrVec3{x1, y1, z1}, mplrVec3{1, 0, 0}, 0, 0, dz, dy, xform)
	// -X
	m.addQuadXform(mplrVec3{x0, y0, z0}, mplrVec3{x0, y0, z1}, mplrVec3{x0, y1, z1}, mplrVec3{x0, y1, z0}, mplrVec3{-1, 0, 0}, 0, 0, dz, dy, xform)
	// +Y
	m.addQuadXform(mplrVec3{x0, y1, z1}, mplrVec3{x1, y1, z1}, mplrVec3{x1, y1, z0}, mplrVec3{x0, y1, z0}, mplrVec3{0, 1, 0}, 0, 0, dx, dz, xform)
	// -Y
	m.addQuadXform(mplrVec3{x0, y0, z0}, mplrVec3{x1, y0, z0}, mplrVec3{x1, y0, z1}, mplrVec3{x0, y0, z1}, mplrVec3{0, -1, 0}, 0, 0, dx, dz, xform)
}

func (m *mplrSubmesh) addBeam(a, b mplrVec3, w, d float64) {
	axis := mplrSub(b, a)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-6 {
		return
	}
	u, v, dir := mplrOrthoBasis(axis)
	hw := mplrScale(u, w*0.5)
	hd := mplrScale(v, d*0.5)

	c0 := mplrAdd(mplrSub(a, hw), mplrScale(hd, -1))
	c1 := mplrAdd(mplrAdd(a, hw), mplrScale(hd, -1))
	c2 := mplrAdd(mplrAdd(a, hw), hd)
	c3 := mplrAdd(mplrSub(a, hw), hd)

	d0 := mplrAdd(mplrSub(b, hw), mplrScale(hd, -1))
	d1 := mplrAdd(mplrAdd(b, hw), mplrScale(hd, -1))
	d2 := mplrAdd(mplrAdd(b, hw), hd)
	d3 := mplrAdd(mplrSub(b, hw), hd)

	m.addQuad(c0, c1, d1, d0, mplrScale(v, -1), 0, 0, w, length)
	m.addQuad(c1, c2, d2, d1, u, 0, 0, d, length)
	m.addQuad(c2, c3, d3, d2, v, 0, 0, w, length)
	m.addQuad(c3, c0, d0, d3, mplrScale(u, -1), 0, 0, d, length)
	// End caps.
	m.addQuad(c3, c2, c1, c0, mplrScale(dir, -1), 0, 0, w, d)
	m.addQuad(d0, d1, d2, d3, dir, 0, 0, w, d)
}

func (m *mplrSubmesh) addCylinder(a, b mplrVec3, r float64, segs int) {
	axis := mplrSub(b, a)
	length := math.Sqrt(axis.x*axis.x + axis.y*axis.y + axis.z*axis.z)
	if length < 1e-6 || r <= 0 || segs < 3 {
		return
	}
	u, v, dir := mplrOrthoBasis(axis)

	ringA := make([]mplrVec3, segs)
	ringB := make([]mplrVec3, segs)
	nrms := make([]mplrVec3, segs)
	for i := 0; i < segs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(segs)
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := mplrAdd(mplrScale(u, ca), mplrScale(v, sa))
		off := mplrScale(n, r)
		ringA[i] = mplrAdd(a, off)
		ringB[i] = mplrAdd(b, off)
		nrms[i] = n
	}

	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		u0 := float64(i) / float64(segs)
		u1 := float64(i+1) / float64(segs)
		ia := m.addVertex(ringA[i].x, ringA[i].y, ringA[i].z, nrms[i].x, nrms[i].y, nrms[i].z, u0, 0)
		ib := m.addVertex(ringA[j].x, ringA[j].y, ringA[j].z, nrms[j].x, nrms[j].y, nrms[j].z, u1, 0)
		ic := m.addVertex(ringB[j].x, ringB[j].y, ringB[j].z, nrms[j].x, nrms[j].y, nrms[j].z, u1, length)
		id := m.addVertex(ringB[i].x, ringB[i].y, ringB[i].z, nrms[i].x, nrms[i].y, nrms[i].z, u0, length)
		m.addTri(ia, ib, ic)
		m.addTri(ia, ic, id)
	}

	// End caps.
	negDir := mplrScale(dir, -1)
	cA := m.addVertex(a.x, a.y, a.z, negDir.x, negDir.y, negDir.z, 0.5, 0.5)
	cB := m.addVertex(b.x, b.y, b.z, dir.x, dir.y, dir.z, 0.5, 0.5)
	for i := 0; i < segs; i++ {
		j := (i + 1) % segs
		ia := m.addVertex(ringA[i].x, ringA[i].y, ringA[i].z, negDir.x, negDir.y, negDir.z, 0, 0)
		ib := m.addVertex(ringA[j].x, ringA[j].y, ringA[j].z, negDir.x, negDir.y, negDir.z, 1, 0)
		m.addTri(cA, ib, ia)

		ja := m.addVertex(ringB[i].x, ringB[i].y, ringB[i].z, dir.x, dir.y, dir.z, 0, 0)
		jb := m.addVertex(ringB[j].x, ringB[j].y, ringB[j].z, dir.x, dir.y, dir.z, 1, 0)
		m.addTri(cB, ja, jb)
	}
}

func (m *mplrSubmesh) addPrism(cx, y0, cz, radius, height float64, sides int, phase float64) {
	if sides < 3 || radius <= 0 || height <= 0 {
		return
	}
	y1 := y0 + height
	pts := make([][2]float64, sides)
	for i := 0; i < sides; i++ {
		ang := phase + float64(i)*2.0*math.Pi/float64(sides)
		pts[i] = [2]float64{cx + math.Cos(ang)*radius, cz + math.Sin(ang)*radius}
	}

	// Side faces (flat-shaded per face for crisp octagonal masonry/timber).
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		ax, az := pts[i][0], pts[i][1]
		bx, bz := pts[j][0], pts[j][1]
		// Outward normal for CW/CCW around Y: since ang increases from +X toward +Z,
		// (a -> b) has direction (bx-ax, 0, bz-az); outward normal is (+(bz-az), 0, -(bx-ax))?
		// Check at ang=0 (+X) -> ang=pi/2 (+Z): dx=-r, dz=+r -> mid is (+,+).
		// (dz, 0, -dx) = (+r, 0, +r) -> outward!
		// To make quad CCW from outside, order: (b, y0) -> (a, y0) -> (a, y1) -> (b, y1).
		nx, ny, nz := mplrNormalize3(bz-az, 0, -(bx - ax))
		n := mplrVec3{nx, ny, nz}
		m.addQuad(
			mplrVec3{bx, y0, bz},
			mplrVec3{ax, y0, az},
			mplrVec3{ax, y1, az},
			mplrVec3{bx, y1, bz},
			n, 0, 0, 1, height,
		)
	}

	// Top (+Y) and Bottom (-Y) caps.
	cTop := m.addVertex(cx, y1, cz, 0, 1, 0, 0.5, 0.5)
	cBot := m.addVertex(cx, y0, cz, 0, -1, 0, 0.5, 0.5)
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		// Top (+Y): CCW when viewed from +Y is j -> i -> center.
		ti := m.addVertex(pts[i][0], y1, pts[i][1], 0, 1, 0, 0.5+0.5*math.Cos(float64(i)), 0.5+0.5*math.Sin(float64(i)))
		tj := m.addVertex(pts[j][0], y1, pts[j][1], 0, 1, 0, 0.5+0.5*math.Cos(float64(j)), 0.5+0.5*math.Sin(float64(j)))
		m.addTri(cTop, tj, ti)

		// Bottom (-Y): CCW when viewed from -Y is i -> j -> center.
		bi := m.addVertex(pts[i][0], y0, pts[i][1], 0, -1, 0, 0, 0)
		bj := m.addVertex(pts[j][0], y0, pts[j][1], 0, -1, 0, 1, 0)
		m.addTri(cBot, bi, bj)
	}
}

func (m *mplrSubmesh) addTorus(center, axis mplrVec3, majorR, minorR float64, majSegs, minSegs int) {
	if majSegs < 3 || minSegs < 3 || majorR <= 0 || minorR <= 0 {
		return
	}
	u, v, w := mplrOrthoBasis(axis)
	grid := make([][]uint32, majSegs)
	for i := 0; i < majSegs; i++ {
		grid[i] = make([]uint32, minSegs)
		theta := float64(i) * 2.0 * math.Pi / float64(majSegs)
		ct, st := math.Cos(theta), math.Sin(theta)
		radDir := mplrAdd(mplrScale(u, ct), mplrScale(v, st))
		ringCenter := mplrAdd(center, mplrScale(radDir, majorR))
		for j := 0; j < minSegs; j++ {
			phi := float64(j) * 2.0 * math.Pi / float64(minSegs)
			cp, sp := math.Cos(phi), math.Sin(phi)
			nrm := mplrAdd(mplrScale(radDir, cp), mplrScale(w, sp))
			pos := mplrAdd(ringCenter, mplrScale(nrm, minorR))
			grid[i][j] = m.addVertex(pos.x, pos.y, pos.z, nrm.x, nrm.y, nrm.z, float64(i)/float64(majSegs), float64(j)/float64(minSegs))
		}
	}
	for i := 0; i < majSegs; i++ {
		ni := (i + 1) % majSegs
		for j := 0; j < minSegs; j++ {
			nj := (j + 1) % minSegs
			m.addTri(grid[i][j], grid[ni][j], grid[ni][nj])
			m.addTri(grid[i][j], grid[ni][nj], grid[i][nj])
		}
	}
}

func (m *mplrSubmesh) addEllipsoid(center mplrVec3, rx, ry, rz float64, slices, stacks int) {
	if slices < 4 || stacks < 2 || rx <= 0 || ry <= 0 || rz <= 0 {
		return
	}
	ringVerts := make([][]uint32, stacks+1)
	for s := 0; s <= stacks; s++ {
		phi := math.Pi * float64(s) / float64(stacks)
		sp, cp := math.Sin(phi), math.Cos(phi)
		ringVerts[s] = make([]uint32, slices+1)
		for k := 0; k <= slices; k++ {
			theta := 2.0 * math.Pi * float64(k) / float64(slices)
			ct, st := math.Cos(theta), math.Sin(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			px := center.x + rx*nx
			py := center.y + ry*ny
			pz := center.z + rz*nz
			ringVerts[s][k] = m.addVertex(px, py, pz, nx/rx, ny/ry, nz/rz, float64(k)/float64(slices), float64(s)/float64(stacks))
		}
	}
	for s := 0; s < stacks; s++ {
		for k := 0; k < slices; k++ {
			a := ringVerts[s][k]
			b := ringVerts[s+1][k]
			c := ringVerts[s+1][k+1]
			d := ringVerts[s][k+1]
			if s > 0 {
				m.addTri(a, d, b)
			}
			if s < stacks-1 {
				m.addTri(b, d, c)
			}
		}
	}
}

func mplrCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		}
	}
	return v
}

func mplrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshpillory-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
