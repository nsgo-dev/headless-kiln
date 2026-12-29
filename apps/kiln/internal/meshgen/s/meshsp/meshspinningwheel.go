package meshsp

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorwinding"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

var MeshspinningwheelCommand = &clikit.Command{
	Name:    "meshspinningwheel",
	Summary: "Generate procedural fairytale and medieval spinning wheel GLB props (saxony, castle, greatwheel, fairytale, cottage, weathered)",
	Define:  mspwDefine,
}

const (
	mspwDefaultPreset  = "saxony"
	mspwDefaultScale   = 1.0
	mspwDefaultSpokes  = 12
	mspwDefaultDistaff = true
	mspwDefaultBasket  = false
	mspwDefaultSeed    = int64(1)
	mspwMinSpokes      = 8
	mspwMaxSpokes      = 16
)

type mspwOptions struct {
	Preset  string
	Scale   float64
	Spokes  int
	Distaff bool
	Basket  bool
	Finish  string
	Seed    int64
}

type mspwReport struct {
	Output      string     `json:"output,omitempty"`
	Preset      string     `json:"preset"`
	Finish      string     `json:"finish"`
	Scale       float64    `json:"scale"`
	Spokes      int        `json:"spokes"`
	Distaff     bool       `json:"distaff"`
	Basket      bool       `json:"basket"`
	Seed        int64      `json:"seed"`
	Vertices    int        `json:"vertices"`
	Triangles   int        `json:"triangles"`
	Submeshes   int        `json:"submeshes"`
	HasEmissive bool       `json:"hasEmissive"`
	BoundsMin   [3]float64 `json:"boundsMin"`
	BoundsMax   [3]float64 `json:"boundsMax"`
}

type mspwResult struct {
	clikit.Result
	mspwReport
}

func mspwDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		spokes  int
		distaff bool
		basket  bool
		finish  string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mspwDefaultPreset, "spinning wheel `style`: saxony, castle, greatwheel, fairytale, cottage, or weathered")
	fs.Float64Var(&scale, "scale", mspwDefaultScale, "uniform `scale` multiplier (> 0)")
	fs.IntVar(&spokes, "spokes", mspwDefaultSpokes, "turned wooden drive wheel `spokes` (8..16)")
	fs.BoolVar(&distaff, "distaff", mspwDefaultDistaff, "include tall flax and raw wool distaff pole")
	fs.BoolVar(&basket, "basket", mspwDefaultBasket, "include woven yarn basket and 3-legged wooden milking stool (enabled by default for cottage style)")
	fs.StringVar(&finish, "finish", "", "wood and hardware `finish`: oak, walnut, cherry, weathered, or gilded (empty uses style default)")
	fs.Int64Var(&seed, "seed", mspwDefaultSeed, "deterministic PRNG `seed` for subtle handmade variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh spinningwheel takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh spinningwheel needs -o <output.glb>")
		}

		preset = strings.ToLower(strings.TrimSpace(preset))
		if !mspwValidPreset(preset) {
			return clikit.Usagef("-style must be saxony, castle, greatwheel, fairytale, cottage, or weathered, got %q", preset)
		}

		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clikit.Usagef("-scale must be finite and > 0, got %v", scale)
		}
		if spokes < mspwMinSpokes || spokes > mspwMaxSpokes {
			return clikit.Usagef("-spokes must be in [%d, %d], got %d", mspwMinSpokes, mspwMaxSpokes, spokes)
		}

		finish = strings.ToLower(strings.TrimSpace(finish))
		if finish != "" && !mspwValidFinish(finish) {
			return clikit.Usagef("-finish must be oak, walnut, cherry, weathered, or gilded, got %q", finish)
		}

		basketSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "basket" {
				basketSet = true
			}
		})
		if preset == "cottage" && !basketSet {
			basket = true
		}

		opts := mspwOptions{
			Preset:  preset,
			Scale:   scale,
			Spokes:  spokes,
			Distaff: distaff,
			Basket:  basket,
			Finish:  finish,
			Seed:    seed,
		}

		rep, err := mspwWriteGLB(outPath, opts)
		if err != nil {
			return err
		}

		doc := mspwResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshspinningwheel"},
			mspwReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, finish=%s, scale=%.2f, spokes=%d, distaff=%t, basket=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Finish, rep.Scale, rep.Spokes, rep.Distaff, rep.Basket, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mspwValidPreset(p string) bool {
	switch p {
	case "saxony", "castle", "greatwheel", "fairytale", "cottage", "weathered":
		return true
	default:
		return false
	}
}

func mspwValidFinish(f string) bool {
	switch f {
	case "oak", "walnut", "cherry", "weathered", "gilded":
		return true
	default:
		return false
	}
}

func mspwDefaultFinishForPreset(preset string) string {
	switch preset {
	case "castle":
		return "cherry"
	case "greatwheel":
		return "walnut"
	case "fairytale":
		return "gilded"
	case "weathered":
		return "weathered"
	default:
		return "oak"
	}
}

type mspwNormalizedOpts struct {
	preset  string
	finish  string
	scale   float64
	spokes  int
	distaff bool
	basket  bool
	seed    int64
}

func mspwNormalizeOptions(opts mspwOptions) (mspwNormalizedOpts, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mspwDefaultPreset
	}
	if !mspwValidPreset(preset) {
		return mspwNormalizedOpts{}, fmt.Errorf("gen mesh spinningwheel: unknown style %q", opts.Preset)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return mspwNormalizedOpts{}, fmt.Errorf("gen mesh spinningwheel: scale must be finite and > 0, got %v", opts.Scale)
	}
	if opts.Spokes < mspwMinSpokes || opts.Spokes > mspwMaxSpokes {
		return mspwNormalizedOpts{}, fmt.Errorf("gen mesh spinningwheel: spokes must be in [%d, %d], got %d", mspwMinSpokes, mspwMaxSpokes, opts.Spokes)
	}
	finish := strings.ToLower(strings.TrimSpace(opts.Finish))
	if finish == "" {
		finish = mspwDefaultFinishForPreset(preset)
	}
	if !mspwValidFinish(finish) {
		return mspwNormalizedOpts{}, fmt.Errorf("gen mesh spinningwheel: unknown finish %q", opts.Finish)
	}
	return mspwNormalizedOpts{
		preset:  preset,
		finish:  finish,
		scale:   opts.Scale,
		spokes:  opts.Spokes,
		distaff: opts.Distaff,
		basket:  opts.Basket,
		seed:    opts.Seed,
	}, nil
}

type mspwBuckets struct {
	wood       *mspwSubmesh
	woodAccent *mspwSubmesh
	metal      *mspwSubmesh
	yarn       *mspwSubmesh
	cord       *mspwSubmesh
	wicker     *mspwSubmesh
	skeinA     *mspwSubmesh
	skeinB     *mspwSubmesh
}

func mspwNewBuckets() *mspwBuckets {
	return &mspwBuckets{
		wood:       &mspwSubmesh{},
		woodAccent: &mspwSubmesh{},
		metal:      &mspwSubmesh{},
		yarn:       &mspwSubmesh{},
		cord:       &mspwSubmesh{},
		wicker:     &mspwSubmesh{},
		skeinA:     &mspwSubmesh{},
		skeinB:     &mspwSubmesh{},
	}
}

func (b *mspwBuckets) all() []*mspwSubmesh {
	return []*mspwSubmesh{b.wood, b.woodAccent, b.metal, b.yarn, b.cord, b.wicker, b.skeinA, b.skeinB}
}

type mspwPalette struct {
	woodColor    [3]float64
	woodRough    float32
	woodMetal    float32
	accentColor  [3]float64
	accentRough  float32
	accentMetal  float32
	metalColor   [3]float64
	metalRough   float32
	metalMetal   float32
	yarnColor    [3]float64
	yarnRough    float32
	yarnMetal    float32
	yarnEmissive math3d.Vec3
	cordColor    [3]float64
	cordRough    float32
	wickerColor  [3]float64
	skeinAColor  [3]float64
	skeinBColor  [3]float64
}

func mspwResolvePalette(preset, finish string, rng *mspwRNG) mspwPalette {
	p := mspwPalette{
		woodColor:   mspwHexLinear(0x8b, 0x5e, 0x34),
		woodRough:   0.56,
		woodMetal:   0.02,
		accentColor: mspwHexLinear(0x5e, 0x3b, 0x1e),
		accentRough: 0.48,
		accentMetal: 0.03,
		metalColor:  mspwHexLinear(0xc4, 0x9a, 0x45),
		metalRough:  0.28,
		metalMetal:  0.86,
		yarnColor:   mspwHexLinear(0xe8, 0xde, 0xc6),
		yarnRough:   0.86,
		yarnMetal:   0.0,
		cordColor:   mspwHexLinear(0x9e, 0x86, 0x5c),
		cordRough:   0.88,
		wickerColor: mspwHexLinear(0xa8, 0x7e, 0x4c),
		skeinAColor: mspwHexLinear(0xa8, 0x3c, 0x32),
		skeinBColor: mspwHexLinear(0x3d, 0x5a, 0x73),
	}

	switch finish {
	case "walnut":
		p.woodColor = mspwHexLinear(0x4a, 0x2f, 0x1d)
		p.woodRough = 0.48
		p.woodMetal = 0.03
		p.accentColor = mspwHexLinear(0x2e, 0x1c, 0x11)
		p.accentRough = 0.42
	case "cherry":
		p.woodColor = mspwHexLinear(0x7d, 0x36, 0x24)
		p.woodRough = 0.44
		p.woodMetal = 0.03
		p.accentColor = mspwHexLinear(0x54, 0x21, 0x15)
		p.accentRough = 0.38
	case "weathered":
		p.woodColor = mspwHexLinear(0x6b, 0x61, 0x54)
		p.woodRough = 0.86
		p.woodMetal = 0.0
		p.accentColor = mspwHexLinear(0x4c, 0x45, 0x3c)
		p.accentRough = 0.90
		p.metalColor = mspwHexLinear(0x5c, 0x52, 0x46)
		p.metalRough = 0.62
		p.metalMetal = 0.65
		p.yarnColor = mspwHexLinear(0xb8, 0xad, 0x98)
		p.yarnRough = 0.92
		p.cordColor = mspwHexLinear(0x7a, 0x6e, 0x5a)
	case "gilded":
		p.woodColor = mspwHexLinear(0x2d, 0x1e, 0x17)
		p.woodRough = 0.40
		p.woodMetal = 0.05
		p.accentColor = mspwHexLinear(0xd4, 0xa6, 0x3a)
		p.accentRough = 0.24
		p.accentMetal = 0.88
		p.metalColor = mspwHexLinear(0xe2, 0xb8, 0x4c)
		p.metalRough = 0.20
		p.metalMetal = 0.92
		p.cordColor = mspwHexLinear(0xc8, 0x9a, 0x3c)
	}

	if preset == "fairytale" {
		p.yarnColor = mspwHexLinear(0xff, 0xdc, 0x6e)
		p.yarnRough = 0.34
		p.yarnMetal = 0.18
		p.yarnEmissive = math3d.Vec3{X: 1.45, Y: 1.05, Z: 0.25}
	}

	// Deterministic subtle variation for basket yarn skeins.
	if rng.float64() > 0.5 {
		p.skeinBColor = mspwHexLinear(0x4f, 0x6e, 0x54) // sage green wool
	}
	return p
}

func mspwBuild(opts mspwOptions) (*scenemodel.Built, mspwReport, error) {
	cfg, err := mspwNormalizeOptions(opts)
	if err != nil {
		return nil, mspwReport{}, err
	}

	rng := mspwNewRNG(cfg.seed)
	b := mspwNewBuckets()

	switch cfg.preset {
	case "saxony":
		mspwBuildSaxony(cfg, rng, b, false, false)
	case "castle":
		mspwBuildCastle(cfg, rng, b)
	case "greatwheel":
		mspwBuildGreatWheel(cfg, rng, b)
	case "fairytale":
		mspwBuildSaxony(cfg, rng, b, true, false)
	case "cottage":
		mspwBuildSaxony(cfg, rng, b, false, false)
	case "weathered":
		mspwBuildSaxony(cfg, rng, b, false, true)
	}

	if cfg.basket {
		offsetX := 0.0
		if cfg.preset == "greatwheel" {
			offsetX = -0.15
		}
		mspwBuildMilkingStool(b, rng, -0.08+offsetX, 0.52)
		mspwBuildYarnBasket(b, rng, 0.44+offsetX, 0.38)
	}

	// Apply uniform scale and ground cleanly on y = 0.
	minY := math.Inf(1)
	for _, sm := range b.all() {
		for i := range sm.positions {
			sm.positions[i].X *= float32(cfg.scale)
			sm.positions[i].Y *= float32(cfg.scale)
			sm.positions[i].Z *= float32(cfg.scale)
			if float64(sm.positions[i].Y) < minY {
				minY = float64(sm.positions[i].Y)
			}
		}
	}
	if !math.IsInf(minY, 1) && math.Abs(minY) > 1e-7 {
		shift := float32(-minY)
		for _, sm := range b.all() {
			for i := range sm.positions {
				sm.positions[i].Y += shift
			}
		}
	}

	pal := mspwResolvePalette(cfg.preset, cfg.finish, rng)
	type mspwMatSpec struct {
		name     string
		mesh     *mspwSubmesh
		color    [3]float64
		rough    float32
		metal    float32
		emissive math3d.Vec3
	}

	specs := []mspwMatSpec{
		{name: "spinningwheel_wood", mesh: b.wood, color: pal.woodColor, rough: pal.woodRough, metal: pal.woodMetal},
		{name: "spinningwheel_wood_accent", mesh: b.woodAccent, color: pal.accentColor, rough: pal.accentRough, metal: pal.accentMetal},
		{name: "spinningwheel_brass", mesh: b.metal, color: pal.metalColor, rough: pal.metalRough, metal: pal.metalMetal},
		{name: "spinningwheel_yarn", mesh: b.yarn, color: pal.yarnColor, rough: pal.yarnRough, metal: pal.yarnMetal, emissive: pal.yarnEmissive},
		{name: "spinningwheel_cord", mesh: b.cord, color: pal.cordColor, rough: pal.cordRough, metal: 0.0},
		{name: "spinningwheel_wicker", mesh: b.wicker, color: pal.wickerColor, rough: 0.82, metal: 0.0},
		{name: "spinningwheel_skein_primary", mesh: b.skeinA, color: pal.skeinAColor, rough: 0.88, metal: 0.0},
		{name: "spinningwheel_skein_secondary", mesh: b.skeinB, color: pal.skeinBColor, rough: 0.88, metal: 0.0},
	}

	parts := make([]scenemodel.Part, 0, len(specs))
	hasEmissive := false
	for _, s := range specs {
		if len(s.mesh.positions) == 0 {
			continue
		}
		matID := uint32(len(parts))
		if s.emissive.X > 0 || s.emissive.Y > 0 || s.emissive.Z > 0 {
			hasEmissive = true
		}
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.mesh.positions,
				Normals:   s.mesh.normals,
				UVs:       s.mesh.uvs,
				Indices:   authorwinding.WithArea(s.mesh.positions, s.mesh.indices),
			}),
			MeshID:     matID,
			MaterialID: matID,
			Material: scenemodel.Material{
				Name: s.name,
				BaseColor: math3d.Vec4{
					X: float32(s.color[0]),
					Y: float32(s.color[1]),
					Z: float32(s.color[2]),
					W: 1.0,
				},
				Roughness: s.rough,
				Metallic:  s.metal,
				Emissive:  s.emissive,
			},
		})
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("spinning_wheel")
	if err := root.AddChild(node); err != nil {
		return nil, mspwReport{}, fmt.Errorf("gen mesh spinningwheel: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"spinning_wheel": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "spinning_wheel",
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

	rep := mspwReport{
		Preset:      cfg.preset,
		Finish:      cfg.finish,
		Scale:       cfg.scale,
		Spokes:      cfg.spokes,
		Distaff:     cfg.distaff,
		Basket:      cfg.basket,
		Seed:        cfg.seed,
		Vertices:    totalVerts,
		Triangles:   totalTris,
		Submeshes:   len(parts),
		HasEmissive: hasEmissive,
		BoundsMin:   mspwCleanVec3(bMin),
		BoundsMax:   mspwCleanVec3(bMax),
	}
	return built, rep, nil
}

func mspwWriteGLB(outPath string, opts mspwOptions) (mspwReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mspwReport{}, errors.New("gen mesh spinningwheel: output path is required")
	}

	built, rep, err := mspwBuild(opts)
	if err != nil {
		return mspwReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mspwReport{}, fmt.Errorf("gen mesh spinningwheel: export glb: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return mspwReport{}, fmt.Errorf("gen mesh spinningwheel: mkdir: %w", err)
	}
	if err := mspwWriteFileAtomic(outPath, glbBytes); err != nil {
		return mspwReport{}, fmt.Errorf("gen mesh spinningwheel: write %s: %w", outPath, err)
	}

	rep.Output = outPath
	return rep, nil
}

// ---------------------------------------------------------------------------
// Preset Builders
// ---------------------------------------------------------------------------

// mspwBuildSaxony constructs a tilted-table Saxony wooden spinning wheel on 3 turned
// splayed legs with spoked hardwood drive wheel, drive cord belt, mother-of-all flyer
// & bobbin, rocking foot treadle, footman rod, and optional flax distaff.
func mspwBuildSaxony(cfg mspwNormalizedOpts, rng *mspwRNG, b *mspwBuckets, ornate, weathered bool) {
	jitter := 0.003
	if weathered {
		jitter = 0.012
	}

	// Tilted bench plank from left (-X, lower) to right (+X, higher).
	benchLen := 0.72
	benchW := 0.145
	benchThick := 0.036
	tiltRad := 0.165 // ~9.5 degrees
	if weathered {
		tiltRad += (rng.float64() - 0.5) * 0.03
	}
	benchCenter := mspwV3(0.0, 0.47, 0.0)
	ux := mspwV3(math.Cos(tiltRad), math.Sin(tiltRad), 0)
	uy := mspwV3(-math.Sin(tiltRad), math.Cos(tiltRad), 0)
	uz := mspwV3(0, 0, 1)

	mspwAddOrientedBox(b.wood, benchCenter, ux, uy, uz, benchLen, benchThick, benchW)
	if ornate {
		// Decorative gilded edge trim strips along both sides of the tilted bench.
		for _, sz := range []float64{-1, 1} {
			edgeC := mspwV3Add(benchCenter, mspwV3Scale(uz, sz*(benchW*0.5+0.004)))
			mspwAddOrientedBox(b.woodAccent, edgeC, ux, uy, uz, benchLen*0.96, benchThick*0.42, 0.008)
		}
	}

	// Helper to locate a point on the bench top/bottom surface at local (lx, ly, lz).
	benchPt := func(lx, ly, lz float64) mspwVec3 {
		return mspwV3Add(benchCenter,
			mspwV3Add(mspwV3Scale(ux, lx),
				mspwV3Add(mspwV3Scale(uy, ly), mspwV3Scale(uz, lz))))
	}

	// 3 splayed lathe-turned legs reaching y = 0.
	legProfile := mspwLegProfile()
	legR := 0.019
	legTops := [3]mspwVec3{
		benchPt(0.24, -benchThick*0.35, 0.052),
		benchPt(0.24, -benchThick*0.35, -0.052),
		benchPt(-0.27, -benchThick*0.35, 0.0),
	}
	legBots := [3]mspwVec3{
		mspwV3(0.32+(rng.float64()-0.5)*jitter, 0.0, 0.24+(rng.float64()-0.5)*jitter),
		mspwV3(0.32+(rng.float64()-0.5)*jitter, 0.0, -0.24+(rng.float64()-0.5)*jitter),
		mspwV3(-0.37+(rng.float64()-0.5)*jitter, 0.0, (rng.float64()-0.5)*jitter),
	}
	for i := 0; i < 3; i++ {
		mspwAddTurnedRod(b.wood, legBots[i], legTops[i], legProfile, legR, 12)
		if ornate {
			// Gilded collar rings on each splayed leg.
			ringA := mspwV3Lerp(legBots[i], legTops[i], 0.25)
			ringB := mspwV3Lerp(legBots[i], legTops[i], 0.29)
			mspwAddCylinder(b.woodAccent, ringA, ringB, legR*1.12, legR*1.12, 12, true, true)
			ringC := mspwV3Lerp(legBots[i], legTops[i], 0.72)
			ringD := mspwV3Lerp(legBots[i], legTops[i], 0.76)
			mspwAddCylinder(b.woodAccent, ringC, ringD, legR*1.16, legR*1.16, 12, true, true)
		}
	}

	// Lower treadle pivot stretcher bar between the two wheel-side legs.
	barL := mspwV3Lerp(legBots[0], legTops[0], 0.22)
	barR := mspwV3Lerp(legBots[1], legTops[1], 0.22)
	mspwAddCylinder(b.woodAccent, barL, barR, 0.011, 0.011, 10, true, true)

	// Rocking foot treadle board angled down toward the front (+Z).
	treadleBack := mspwV3Lerp(barL, barR, 0.5)
	treadleFront := mspwV3(0.14, 0.045, 0.29)
	treadleDir := mspwV3Sub(treadleFront, treadleBack)
	treadleLen := mspwV3Len(treadleDir)
	tuX := mspwV3Norm(treadleDir)
	tuZ := mspwV3Norm(mspwV3Cross(tuX, mspwV3(0, 1, 0)))
	tuY := mspwV3Cross(tuZ, tuX)
	treadleCenter := mspwV3Lerp(treadleBack, treadleFront, 0.5)
	mspwAddOrientedBox(b.wood, treadleCenter, tuX, tuY, tuZ, treadleLen, 0.018, 0.095)
	// Brass treadle pivot pins.
	mspwAddCylinder(b.metal, mspwV3Add(treadleBack, mspwV3(0, 0, -0.058)), mspwV3Add(treadleBack, mspwV3(0, 0, 0.058)), 0.006, 0.006, 8, true, true)

	// Twin upright turned wheel posts supporting the drive wheel axle.
	wheelCenter := mspwV3(0.24, 0.79, 0.0)
	wheelRadius := 0.29
	postOffsetZ := 0.055
	postProfile := mspwPostProfile()
	for _, sz := range []float64{-1, 1} {
		pBot := benchPt(0.22, benchThick*0.4, sz*postOffsetZ)
		pTop := mspwV3(wheelCenter.X, wheelCenter.Y+0.045, sz*postOffsetZ)
		mspwAddTurnedRod(b.wood, pBot, pTop, postProfile, 0.016, 12)
		// Finial on top of each wheel post.
		finialTop := mspwV3(pTop.X, pTop.Y+0.048, pTop.Z)
		if ornate {
			mspwAddTurnedRod(b.woodAccent, pTop, finialTop, mspwFinialProfile(), 0.014, 12)
		} else {
			mspwAddEllipsoid(b.woodAccent, mspwV3(pTop.X, pTop.Y+0.018, pTop.Z), 0.015, 0.020, 0.015, 10, 8)
		}
		// Brass axle bearing collar.
		mspwAddCylinder(b.metal,
			mspwV3(wheelCenter.X, wheelCenter.Y, sz*(postOffsetZ-0.012)),
			mspwV3(wheelCenter.X, wheelCenter.Y, sz*(postOffsetZ+0.012)),
			0.014, 0.014, 10, true, true)
	}

	// Spoked turned hardwood drive wheel.
	mspwBuildDriveWheel(b, wheelCenter, mspwV3(0, 0, 1), wheelRadius, cfg.spokes, ornate, weathered, rng)

	// Brass axle & crank arm on +Z side + wooden footman rod down to the treadle.
	axleStart := mspwV3(wheelCenter.X, wheelCenter.Y, -postOffsetZ-0.016)
	axleEnd := mspwV3(wheelCenter.X, wheelCenter.Y, postOffsetZ+0.042)
	mspwAddCylinder(b.metal, axleStart, axleEnd, 0.008, 0.008, 10, true, true)
	crankPin := mspwV3(wheelCenter.X-0.032, wheelCenter.Y-0.046, postOffsetZ+0.042)
	mspwAddCylinder(b.metal, axleEnd, crankPin, 0.007, 0.007, 8, true, true)
	footmanBot := mspwV3Lerp(treadleBack, treadleFront, 0.72)
	footmanBot = mspwV3Add(footmanBot, mspwV3(0, 0.012, 0.01))
	mspwAddTurnedRod(b.woodAccent, footmanBot, crankPin, mspwSpokeProfile(), 0.009, 8)
	mspwAddEllipsoid(b.metal, crankPin, 0.010, 0.010, 0.010, 8, 6)

	// Mother-of-all assembly on the -X end of the bench: sliding bar, tension screw,
	// twin maiden posts, brass spindle, U-shaped flyer, whorl, and yarn-wound bobbin.
	moaBase := benchPt(-0.26, benchThick*0.5, 0)
	moaBarCenter := mspwV3(moaBase.X, moaBase.Y+0.025, 0)
	mspwAddBox(b.wood, moaBarCenter.X, moaBarCenter.Y, moaBarCenter.Z, 0.075, 0.032, 0.24)
	// Tension adjustment screw extending left from the bench end.
	screwStart := benchPt(-benchLen*0.5, 0, 0)
	screwEnd := benchPt(-benchLen*0.5-0.085, 0, 0)
	mspwAddCylinder(b.woodAccent, screwStart, screwEnd, 0.011, 0.011, 10, true, true)
	mspwAddEllipsoid(b.wood, screwEnd, 0.024, 0.024, 0.024, 12, 8)
	mspwAddTorus(b.metal, mspwV3Lerp(screwStart, screwEnd, 0.22), ux, 0.016, 0.004, 14, 6)

	flyerCenter := mspwV3(moaBarCenter.X, moaBarCenter.Y+0.19, 0.0)
	mspwBuildMotherOfAllFlyer(b, moaBarCenter, flyerCenter, mspwV3(0, 0, 1), ornate)

	// Taut hemp drive cord looping from the drive wheel rim to the flyer whorl.
	whorlCenter := mspwV3(flyerCenter.X, flyerCenter.Y, -0.052)
	cordSlack := 0.0
	if weathered {
		cordSlack = 0.018
	}
	mspwBuildDriveCord(b.cord, wheelCenter, wheelRadius-0.012, whorlCenter, 0.030, mspwV3(0, 0, 1), cordSlack)

	// Optional tall flax/wool distaff pole rising from the -X front side of the bench.
	if cfg.distaff {
		distaffBase := benchPt(-0.20, benchThick*0.45, -0.055)
		distaffTop := mspwV3(distaffBase.X-0.08, 1.24, distaffBase.Z-0.06)
		mspwBuildDistaff(b, distaffBase, distaffTop, ornate)
	}

	// For weathered style, place a fallen spare bobbin on the floor beside the base.
	if weathered {
		mspwBuildFloorBobbin(b, mspwV3(-0.18, 0.028, 0.24), 0.35)
	}
}

// mspwBuildCastle constructs a compact vertical upright Irish castle spinning wheel
// with the flyer and bobbin mounted directly above the spoked drive wheel.
func mspwBuildCastle(cfg mspwNormalizedOpts, rng *mspwRNG, b *mspwBuckets) {
	// Circular turned hardwood base table on 3 splayed turned legs.
	tableY := 0.36
	mspwAddCylinder(b.wood, mspwV3(0, tableY-0.032, 0), mspwV3(0, tableY, 0), 0.23, 0.24, 24, true, true)
	mspwAddTorus(b.woodAccent, mspwV3(0, tableY-0.016, 0), mspwV3(0, 1, 0), 0.236, 0.008, 24, 8)

	legProfile := mspwLegProfile()
	var legBots [3]mspwVec3
	var legTops [3]mspwVec3
	for i := 0; i < 3; i++ {
		ang := float64(i)*2*math.Pi/3.0 + math.Pi/6.0
		top := mspwV3(math.Cos(ang)*0.15, tableY-0.025, math.Sin(ang)*0.15)
		bot := mspwV3(math.Cos(ang)*0.25, 0.0, math.Sin(ang)*0.25)
		legTops[i] = top
		legBots[i] = bot
		mspwAddTurnedRod(b.wood, bot, top, legProfile, 0.018, 12)
	}

	// Lower stretcher triangle & centered rocking foot treadle.
	barA := mspwV3Lerp(legBots[0], legTops[0], 0.25)
	barB := mspwV3Lerp(legBots[1], legTops[1], 0.25)
	barC := mspwV3Lerp(legBots[2], legTops[2], 0.25)
	mspwAddCylinder(b.woodAccent, barA, barB, 0.010, 0.010, 10, true, true)
	mspwAddCylinder(b.woodAccent, barB, barC, 0.010, 0.010, 10, true, true)
	mspwAddCylinder(b.woodAccent, barC, barA, 0.010, 0.010, 10, true, true)

	treadleBack := mspwV3(0, barA.Y, -0.14)
	treadleFront := mspwV3(0, 0.04, 0.26)
	td := mspwV3Sub(treadleFront, treadleBack)
	tuX := mspwV3Norm(td)
	tuZ := mspwV3Norm(mspwV3Cross(tuX, mspwV3(0, 1, 0)))
	tuY := mspwV3Cross(tuZ, tuX)
	mspwAddOrientedBox(b.wood, mspwV3Lerp(treadleBack, treadleFront, 0.5), tuX, tuY, tuZ, mspwV3Len(td), 0.018, 0.10)
	mspwAddCylinder(b.metal, mspwV3(-0.06, barA.Y, -0.14), mspwV3(0.06, barA.Y, -0.14), 0.006, 0.006, 8, true, true)

	// Twin tall vertical turned castle uprights on +-X rising past the drive wheel to support the overhead flyer.
	wheelCenter := mspwV3(0, 0.63, 0)
	wheelRadius := 0.24
	uprightX := 0.175
	postProf := mspwPostProfile()
	for _, sx := range []float64{-1, 1} {
		pBot := mspwV3(sx*uprightX, tableY-0.01, 0)
		pTop := mspwV3(sx*uprightX, 1.04, 0)
		mspwAddTurnedRod(b.wood, pBot, pTop, postProf, 0.017, 12)
		mspwAddTurnedRod(b.woodAccent, pTop, mspwV3(sx*uprightX, 1.11, 0), mspwFinialProfile(), 0.015, 12)
	}
	// Decorative horizontal crown cross-rail above the drive wheel.
	mspwAddBox(b.wood, 0, 0.91, 0, uprightX*2+0.04, 0.032, 0.075)
	mspwAddCylinder(b.woodAccent, mspwV3(-uprightX, 0.63, 0.075), mspwV3(uprightX, 0.63, 0.075), 0.009, 0.009, 10, true, true)
	mspwAddCylinder(b.woodAccent, mspwV3(-uprightX, 0.63, -0.075), mspwV3(uprightX, 0.63, -0.075), 0.009, 0.009, 10, true, true)

	// Drive wheel mounted centrally between the uprights (facing Z axis).
	mspwBuildDriveWheel(b, wheelCenter, mspwV3(0, 0, 1), wheelRadius, cfg.spokes, false, false, rng)
	// Brass axle & vertical footman rod to treadle.
	mspwAddCylinder(b.metal, mspwV3(0, wheelCenter.Y, -0.095), mspwV3(0, wheelCenter.Y, 0.095), 0.008, 0.008, 10, true, true)
	crankPin := mspwV3(0.032, wheelCenter.Y-0.035, 0.095)
	mspwAddCylinder(b.metal, mspwV3(0, wheelCenter.Y, 0.095), crankPin, 0.007, 0.007, 8, true, true)
	footmanBot := mspwV3(0.025, 0.055, 0.14)
	mspwAddTurnedRod(b.woodAccent, footmanBot, crankPin, mspwSpokeProfile(), 0.009, 8)

	// Overhead mother-of-all flyer mounted directly above the drive wheel.
	moaBase := mspwV3(0, 0.925, 0)
	flyerCenter := mspwV3(0, 1.045, 0)
	mspwBuildMotherOfAllFlyer(b, moaBase, flyerCenter, mspwV3(0, 0, 1), false)

	// Vertical drive cord looping from drive wheel up to the overhead flyer whorl.
	whorlCenter := mspwV3(flyerCenter.X, flyerCenter.Y, -0.052)
	mspwBuildDriveCord(b.cord, wheelCenter, wheelRadius-0.010, whorlCenter, 0.028, mspwV3(0, 0, 1), 0)

	// Optional side-mounted distaff pole.
	if cfg.distaff {
		distaffBase := mspwV3(-uprightX, 0.72, -0.02)
		distaffTop := mspwV3(-uprightX-0.14, 1.32, -0.05)
		mspwBuildDistaff(b, distaffBase, distaffTop, false)
	}
}

// mspwBuildGreatWheel constructs a tall antique colonial/medieval walking wool wheel
// with an oversized spoked drive rim and long horizontal spindle bench.
func mspwBuildGreatWheel(cfg mspwNormalizedOpts, rng *mspwRNG, b *mspwBuckets) {
	// Long narrow hardwood spindle bench on 3 splayed turned legs.
	benchY := 0.56
	benchLen := 1.18
	mspwAddBox(b.wood, 0.0, benchY, 0.0, benchLen, 0.044, 0.135)
	mspwAddBox(b.woodAccent, 0.0, benchY-0.026, 0.0, benchLen*0.92, 0.012, 0.115)

	legProfile := mspwLegProfile()
	legTops := [3]mspwVec3{
		mspwV3(0.46, benchY-0.02, 0.048),
		mspwV3(0.46, benchY-0.02, -0.048),
		mspwV3(-0.48, benchY-0.02, 0.0),
	}
	legBots := [3]mspwVec3{
		mspwV3(0.56, 0.0, 0.26),
		mspwV3(0.56, 0.0, -0.26),
		mspwV3(-0.58, 0.0, 0.0),
	}
	for i := 0; i < 3; i++ {
		mspwAddTurnedRod(b.wood, legBots[i], legTops[i], legProfile, 0.020, 12)
	}
	// Stretcher rung between the wheel-end legs.
	mspwAddCylinder(b.woodAccent,
		mspwV3Lerp(legBots[0], legTops[0], 0.25),
		mspwV3Lerp(legBots[1], legTops[1], 0.25),
		0.011, 0.011, 10, true, true)

	// Tall heavy wheel support post rising from the +X end of the bench.
	wheelCenter := mspwV3(0.36, 0.96, 0.0)
	wheelRadius := 0.50
	mspwAddTurnedRod(b.wood, mspwV3(0.36, benchY+0.01, -0.045), mspwV3(0.36, wheelCenter.Y+0.04, -0.045), mspwPostProfile(), 0.022, 12)
	mspwAddCylinder(b.metal, mspwV3(0.36, wheelCenter.Y, -0.075), mspwV3(0.36, wheelCenter.Y, 0.055), 0.010, 0.010, 10, true, true)
	mspwAddEllipsoid(b.woodAccent, mspwV3(0.36, wheelCenter.Y+0.055, -0.045), 0.020, 0.024, 0.020, 10, 8)

	// Oversized spoked walking wheel.
	mspwBuildDriveWheel(b, wheelCenter, mspwV3(0, 0, 1), wheelRadius, cfg.spokes, false, false, rng)

	// Spindle head upright at the -X end of the bench with accelerating whorl & long tapered spindle.
	headX := -0.49
	mspwAddTurnedRod(b.wood, mspwV3(headX, benchY+0.01, 0), mspwV3(headX, 0.86, 0), mspwPostProfile(), 0.020, 12)
	mspwAddBox(b.wood, headX, 0.84, 0.0, 0.055, 0.042, 0.16)
	// Two upright leather/wood spindle bearings on +-Z.
	for _, sz := range []float64{-0.065, 0.065} {
		mspwAddBox(b.woodAccent, headX, 0.89, sz, 0.026, 0.075, 0.016)
		mspwAddCylinder(b.metal, mspwV3(headX, 0.91, sz-0.012), mspwV3(headX, 0.91, sz+0.012), 0.010, 0.010, 8, true, true)
	}
	// Long tapered steel/brass wool spindle protruding forward along +Z.
	mspwAddCylinder(b.metal, mspwV3(headX, 0.91, -0.085), mspwV3(headX, 0.91, 0.24), 0.0055, 0.0022, 10, true, true)
	// Small grooved spindle whorl.
	mspwAddCylinder(b.woodAccent, mspwV3(headX, 0.91, -0.042), mspwV3(headX, 0.91, -0.016), 0.032, 0.032, 16, true, true)
	// Conical wound cop of spun wool on the protruding spindle.
	mspwAddTurnedRod(b.yarn, mspwV3(headX, 0.91, 0.08), mspwV3(headX, 0.91, 0.21), mspwCopProfile(), 0.036, 14)

	// Long diagonal taut drive cord from oversized wheel rim to the spindle whorl.
	mspwBuildDriveCord(b.cord, wheelCenter, wheelRadius-0.014, mspwV3(headX, 0.91, -0.029), 0.028, mspwV3(0, 0, 1), 0)

	if cfg.distaff {
		mspwBuildDistaff(b, mspwV3(-0.34, benchY+0.02, -0.045), mspwV3(-0.42, 1.38, -0.09), false)
	}
}

// ---------------------------------------------------------------------------
// Shared Sub-Assemblies
// ---------------------------------------------------------------------------

func mspwBuildDriveWheel(b *mspwBuckets, center, axis mspwVec3, radius float64, spokes int, ornate, weathered bool, rng *mspwRNG) {
	rimW := 0.036
	rimDepth := 0.032
	if radius > 0.40 {
		rimW = 0.042
		rimDepth = 0.030
	}
	rimSegs := 36

	// Outer turned hardwood wheel rim with slight cord groove.
	mspwAddWheelRim(b.wood, center, axis, radius, rimW, rimDepth, rimSegs)
	// Inner accent ring on rim.
	mspwAddTorus(b.woodAccent, center, axis, radius-rimDepth*0.48, 0.005, rimSegs, 6)
	if ornate {
		// Gilded decorative face rings on both sides of the wheel rim.
		for _, s := range []float64{-1, 1} {
			c := mspwV3Add(center, mspwV3Scale(axis, s*(rimW*0.5+0.002)))
			mspwAddTorus(b.woodAccent, c, axis, radius-rimDepth*0.18, 0.0055, rimSegs, 6)
		}
	}

	// Turned central wheel hub.
	hubHalf := rimW * 0.72
	hubA := mspwV3Add(center, mspwV3Scale(axis, -hubHalf))
	hubB := mspwV3Add(center, mspwV3Scale(axis, hubHalf))
	mspwAddTurnedRod(b.wood, hubA, hubB, mspwHubProfile(), 0.044, 16)
	// Brass hub end-collars.
	mspwAddTorus(b.metal, mspwV3Add(center, mspwV3Scale(axis, hubHalf*0.85)), axis, 0.022, 0.005, 14, 6)
	mspwAddTorus(b.metal, mspwV3Add(center, mspwV3Scale(axis, -hubHalf*0.85)), axis, 0.022, 0.005, 14, 6)

	// Build orthonormal basis in wheel plane.
	u, v := mspwBasisFromAxis(axis)
	spokeProf := mspwSpokeProfile()
	innerR := 0.034
	outerR := radius - rimDepth*0.42
	for i := 0; i < spokes; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(spokes)
		if weathered {
			ang += (rng.float64() - 0.5) * 0.025
		}
		dir := mspwV3Add(mspwV3Scale(u, math.Cos(ang)), mspwV3Scale(v, math.Sin(ang)))
		p0 := mspwV3Add(center, mspwV3Scale(dir, innerR))
		p1 := mspwV3Add(center, mspwV3Scale(dir, outerR))
		spokeMesh := b.wood
		if ornate && i%2 == 1 {
			spokeMesh = b.woodAccent
		}
		mspwAddTurnedRod(spokeMesh, p0, p1, spokeProf, 0.0095, 8)
	}
}

func mspwBuildMotherOfAllFlyer(b *mspwBuckets, moaBase, flyerCenter, spindleAxis mspwVec3, ornate bool) {
	// Twin upright maiden posts supporting the horizontal spindle.
	maidenZ := 0.095
	for _, sz := range []float64{-1, 1} {
		pBot := mspwV3(moaBase.X, moaBase.Y+0.01, sz*maidenZ)
		pTop := mspwV3(flyerCenter.X, flyerCenter.Y+0.032, sz*maidenZ)
		mspwAddTurnedRod(b.wood, pBot, pTop, mspwPostProfile(), 0.012, 10)
		if ornate {
			mspwAddTurnedRod(b.woodAccent, pTop, mspwV3(pTop.X, pTop.Y+0.038, pTop.Z), mspwFinialProfile(), 0.011, 10)
		} else {
			mspwAddEllipsoid(b.woodAccent, mspwV3(pTop.X, pTop.Y+0.012, pTop.Z), 0.012, 0.014, 0.012, 8, 6)
		}
		// Brass bearing collar at spindle height.
		mspwAddCylinder(b.metal,
			mspwV3(flyerCenter.X, flyerCenter.Y, sz*(maidenZ-0.008)),
			mspwV3(flyerCenter.X, flyerCenter.Y, sz*(maidenZ+0.008)),
			0.011, 0.011, 8, true, true)
	}

	// Horizontal brass spindle shaft with orifice eye at front (+Z).
	spindleBack := mspwV3Add(flyerCenter, mspwV3Scale(spindleAxis, -maidenZ-0.015))
	spindleFront := mspwV3Add(flyerCenter, mspwV3Scale(spindleAxis, maidenZ+0.030))
	mspwAddCylinder(b.metal, spindleBack, spindleFront, 0.0055, 0.0055, 10, true, true)
	mspwAddTorus(b.metal, spindleFront, spindleAxis, 0.009, 0.003, 10, 6)

	// Small grooved flyer drive whorl at the back (-Z) of the spindle.
	whorlBack := mspwV3Add(flyerCenter, mspwV3Scale(spindleAxis, -0.064))
	whorlFront := mspwV3Add(flyerCenter, mspwV3Scale(spindleAxis, -0.040))
	mspwAddCylinder(b.woodAccent, whorlBack, whorlFront, 0.030, 0.030, 16, true, true)

	// Wooden bobbin flanges & plump wound yarn belly between the flanges.
	bobbinBack := mspwV3Add(flyerCenter, mspwV3Scale(spindleAxis, -0.034))
	bobbinFront := mspwV3Add(flyerCenter, mspwV3Scale(spindleAxis, 0.056))
	mspwAddCylinder(b.wood, bobbinBack, mspwV3Add(bobbinBack, mspwV3Scale(spindleAxis, 0.008)), 0.034, 0.034, 16, true, true)
	mspwAddCylinder(b.wood, mspwV3Add(bobbinFront, mspwV3Scale(spindleAxis, -0.008)), bobbinFront, 0.034, 0.034, 16, true, true)
	mspwAddTurnedRod(b.yarn,
		mspwV3Add(bobbinBack, mspwV3Scale(spindleAxis, 0.006)),
		mspwV3Add(bobbinFront, mspwV3Scale(spindleAxis, -0.006)),
		mspwBobbinYarnProfile(), 0.031, 16)

	// U-shaped wooden flyer arms straddling the bobbin with small brass guide hooks.
	uCrossZ := 0.066
	armSpreadY := 0.052
	mspwAddBox(b.wood, flyerCenter.X, flyerCenter.Y, flyerCenter.Z+uCrossZ, 0.016, armSpreadY*2+0.016, 0.014)
	for _, sy := range []float64{-1, 1} {
		armStart := mspwV3(flyerCenter.X, flyerCenter.Y+sy*armSpreadY, flyerCenter.Z+uCrossZ)
		armEnd := mspwV3(flyerCenter.X, flyerCenter.Y+sy*armSpreadY, flyerCenter.Z-0.038)
		mspwAddCylinder(b.wood, armStart, armEnd, 0.007, 0.006, 8, true, true)
		// 4 tiny brass flyer guide hooks along each arm.
		for k := 0; k < 4; k++ {
			t := 0.18 + float64(k)*0.22
			hp := mspwV3Lerp(armStart, armEnd, t)
			mspwAddEllipsoid(b.metal, mspwV3(hp.X, hp.Y-sy*0.007, hp.Z), 0.0035, 0.0045, 0.0035, 6, 4)
		}
	}

	if ornate {
		// Enchanted golden thread strand trailing from the bobbin to the spindle orifice.
		mspwAddCylinder(b.yarn,
			mspwV3(flyerCenter.X, flyerCenter.Y+0.028, flyerCenter.Z+0.020),
			mspwV3(flyerCenter.X, flyerCenter.Y+armSpreadY, flyerCenter.Z+0.045),
			0.0032, 0.0032, 6, true, true)
		mspwAddCylinder(b.yarn,
			mspwV3(flyerCenter.X, flyerCenter.Y+armSpreadY, flyerCenter.Z+0.045),
			spindleFront,
			0.0032, 0.0032, 6, true, true)
	}
}

func mspwBuildDriveCord(m *mspwSubmesh, wheelC mspwVec3, wheelR float64, whorlC mspwVec3, whorlR float64, axis mspwVec3, slack float64) {
	// Build a clean 3D closed belt loop wrapping around the large drive wheel and small flyer whorl.
	diff := mspwV3Sub(whorlC, wheelC)
	// Project diff onto the wheel plane (perpendicular to axis).
	proj := mspwV3Sub(diff, mspwV3Scale(axis, mspwV3Dot(diff, axis)))
	dist := mspwV3Len(proj)
	if dist < 1e-4 {
		return
	}
	dir := mspwV3Scale(proj, 1.0/dist)
	perp := mspwV3Norm(mspwV3Cross(axis, dir))

	var pts []mspwVec3
	// Arc around drive wheel (back half away from whorl).
	wheelSteps := 14
	for i := 0; i <= wheelSteps; i++ {
		ang := -math.Pi*0.48 + float64(i)*math.Pi*0.96/float64(wheelSteps)
		// Away from whorl is -dir.
		p := mspwV3Add(wheelC,
			mspwV3Add(mspwV3Scale(dir, -math.Cos(ang)*wheelR), mspwV3Scale(perp, math.Sin(ang)*wheelR)))
		pts = append(pts, p)
	}
	// Upper span midpoint (optional slack droop for weathered style).
	upperStart := pts[len(pts)-1]
	upperEnd := mspwV3Add(whorlC, mspwV3Scale(perp, whorlR))
	if slack > 0 {
		mid := mspwV3Lerp(upperStart, upperEnd, 0.5)
		mid.Y -= slack
		pts = append(pts, mid)
	}
	// Arc around small flyer whorl (front half away from wheel).
	whorlSteps := 8
	for i := 0; i <= whorlSteps; i++ {
		ang := math.Pi*0.48 - float64(i)*math.Pi*0.96/float64(whorlSteps)
		p := mspwV3Add(whorlC,
			mspwV3Add(mspwV3Scale(dir, math.Cos(ang)*whorlR), mspwV3Scale(perp, math.Sin(ang)*whorlR)))
		pts = append(pts, p)
	}
	// Lower span midpoint (optional slack droop).
	lowerStart := pts[len(pts)-1]
	lowerEnd := pts[0]
	if slack > 0 {
		mid := mspwV3Lerp(lowerStart, lowerEnd, 0.5)
		mid.Y -= slack * 1.3
		pts = append(pts, mid)
	}

	cordR := 0.0036
	for i := 0; i < len(pts); i++ {
		a := pts[i]
		c := pts[(i+1)%len(pts)]
		mspwAddCylinder(m, a, c, cordR, cordR, 6, false, false)
	}
}

func mspwBuildDistaff(b *mspwBuckets, base, top mspwVec3, ornate bool) {
	// Tall lathe-turned flax distaff staff.
	mspwAddTurnedRod(b.wood, base, top, mspwDistaffProfile(), 0.014, 10)

	// Crown finial on top of distaff.
	dir := mspwV3Norm(mspwV3Sub(top, base))
	finialTop := mspwV3Add(top, mspwV3Scale(dir, 0.075))
	if ornate {
		mspwAddTurnedRod(b.woodAccent, top, finialTop, mspwFinialProfile(), 0.016, 12)
	} else {
		mspwAddEllipsoid(b.woodAccent, mspwV3Add(top, mspwV3Scale(dir, 0.022)), 0.015, 0.024, 0.015, 10, 8)
	}

	// Plump bound raw wool / flax bundle wrapped around the upper distaff.
	bundleBot := mspwV3Lerp(base, top, 0.72)
	bundleTop := mspwV3Lerp(base, top, 0.96)
	mspwAddTurnedRod(b.yarn, bundleBot, bundleTop, mspwFlaxBundleProfile(), 0.056, 14)

	// Hemp binding cord/ribbon wrapped around the middle and lower waist of the wool bundle.
	tieA := mspwV3Lerp(bundleBot, bundleTop, 0.28)
	tieB := mspwV3Lerp(bundleBot, bundleTop, 0.62)
	mspwAddTorus(b.cord, tieA, dir, 0.044, 0.0055, 14, 6)
	mspwAddTorus(b.cord, tieB, dir, 0.048, 0.0055, 14, 6)
}

func mspwBuildMilkingStool(b *mspwBuckets, rng *mspwRNG, cx, cz float64) {
	seatY := 0.42
	seatR := 0.155
	// Thick turned wooden stool seat with slight bevel.
	mspwAddCylinder(b.wood, mspwV3(cx, seatY-0.036, cz), mspwV3(cx, seatY, cz), seatR*0.96, seatR, 20, true, true)
	mspwAddTorus(b.woodAccent, mspwV3(cx, seatY-0.006, cz), mspwV3(0, 1, 0), seatR*0.97, 0.006, 20, 6)

	// 3 splayed turned legs reaching y = 0 + lower stretcher rungs.
	var bots, tops [3]mspwVec3
	angOffset := rng.float64() * 0.5
	for i := 0; i < 3; i++ {
		ang := angOffset + float64(i)*2.0*math.Pi/3.0
		tops[i] = mspwV3(cx+math.Cos(ang)*0.095, seatY-0.028, cz+math.Sin(ang)*0.095)
		bots[i] = mspwV3(cx+math.Cos(ang)*0.165, 0.0, cz+math.Sin(ang)*0.165)
		mspwAddTurnedRod(b.wood, bots[i], tops[i], mspwLegProfile(), 0.016, 10)
	}
	for i := 0; i < 3; i++ {
		j := (i + 1) % 3
		p0 := mspwV3Lerp(bots[i], tops[i], 0.30)
		p1 := mspwV3Lerp(bots[j], tops[j], 0.30)
		mspwAddCylinder(b.woodAccent, p0, p1, 0.0085, 0.0085, 8, true, true)
	}
}

func mspwBuildYarnBasket(b *mspwBuckets, rng *mspwRNG, cx, cz float64) {
	basketH := 0.25
	botR := 0.145
	topR := 0.185

	// Basket base & woven tapered wall.
	mspwAddCylinder(b.wicker, mspwV3(cx, 0.0, cz), mspwV3(cx, 0.018, cz), botR, botR*1.02, 20, true, true)
	// Horizontal woven wicker bands stacked to the rim.
	bands := 7
	for i := 0; i < bands; i++ {
		t := (float64(i) + 0.5) / float64(bands)
		y := 0.018 + t*(basketH-0.024)
		r := botR + (topR-botR)*t
		mspwAddTorus(b.wicker, mspwV3(cx, y, cz), mspwV3(0, 1, 0), r, 0.016, 22, 6)
	}
	// Vertical wicker ribs around the perimeter.
	ribs := 12
	for i := 0; i < ribs; i++ {
		ang := float64(i) * 2.0 * math.Pi / float64(ribs)
		p0 := mspwV3(cx+math.Cos(ang)*botR, 0.012, cz+math.Sin(ang)*botR)
		p1 := mspwV3(cx+math.Cos(ang)*topR, basketH, cz+math.Sin(ang)*topR)
		mspwAddCylinder(b.wicker, p0, p1, 0.007, 0.007, 6, true, true)
	}
	// Thick braided upper rim & twin arched side handles.
	mspwAddTorus(b.wicker, mspwV3(cx, basketH, cz), mspwV3(0, 1, 0), topR, 0.018, 24, 8)
	for _, sx := range []float64{-1, 1} {
		hc := mspwV3(cx+sx*(topR+0.004), basketH+0.022, cz)
		mspwAddTorus(b.wicker, hc, mspwV3(0, 0, 1), 0.038, 0.009, 14, 6)
	}

	// Colorful yarn skeins & wool balls piled cleanly inside and crowning the basket.
	type skeinSpec struct {
		dx, y, dz  float64
		rx, ry, rz float64
		target     *mspwSubmesh
	}
	skeins := []skeinSpec{
		{dx: -0.055, y: 0.18, dz: -0.040, rx: 0.072, ry: 0.058, rz: 0.068, target: b.yarn},
		{dx: 0.058, y: 0.19, dz: -0.032, rx: 0.068, ry: 0.060, rz: 0.064, target: b.skeinA},
		{dx: -0.015, y: 0.19, dz: 0.060, rx: 0.074, ry: 0.056, rz: 0.062, target: b.skeinB},
		{dx: 0.042, y: 0.25, dz: 0.032, rx: 0.060, ry: 0.055, rz: 0.058, target: b.yarn},
		{dx: -0.048, y: 0.255, dz: 0.012, rx: 0.058, ry: 0.054, rz: 0.056, target: b.skeinA},
		{dx: 0.005, y: 0.285, dz: -0.020, rx: 0.052, ry: 0.048, rz: 0.052, target: b.skeinB},
	}
	for _, s := range skeins {
		jx := (rng.float64() - 0.5) * 0.012
		jz := (rng.float64() - 0.5) * 0.012
		mspwAddEllipsoid(s.target, mspwV3(cx+s.dx+jx, s.y, cz+s.dz+jz), s.rx, s.ry, s.rz, 12, 8)
	}
}

func mspwBuildFloorBobbin(b *mspwBuckets, center mspwVec3, yaw float64) {
	dir := mspwV3(math.Cos(yaw), 0, math.Sin(yaw))
	p0 := mspwV3Add(center, mspwV3Scale(dir, -0.045))
	p1 := mspwV3Add(center, mspwV3Scale(dir, 0.045))
	mspwAddCylinder(b.wood, p0, mspwV3Add(p0, mspwV3Scale(dir, 0.008)), 0.028, 0.028, 12, true, true)
	mspwAddCylinder(b.wood, mspwV3Add(p1, mspwV3Scale(dir, -0.008)), p1, 0.028, 0.028, 12, true, true)
	mspwAddTurnedRod(b.yarn, mspwV3Add(p0, mspwV3Scale(dir, 0.007)), mspwV3Add(p1, mspwV3Scale(dir, -0.007)), mspwBobbinYarnProfile(), 0.024, 12)
}

// ---------------------------------------------------------------------------
// Lathe Profiles (t in [0, 1], radius multiplier)
// ---------------------------------------------------------------------------

func mspwLegProfile() [][2]float64 {
	return [][2]float64{
		{0.00, 0.58},
		{0.06, 0.78},
		{0.12, 0.65},
		{0.25, 0.92},
		{0.42, 0.72},
		{0.58, 1.05},
		{0.70, 0.80},
		{0.85, 1.00},
		{1.00, 0.90},
	}
}

func mspwPostProfile() [][2]float64 {
	return [][2]float64{
		{0.00, 1.05},
		{0.10, 0.82},
		{0.22, 1.12},
		{0.35, 0.76},
		{0.65, 0.86},
		{0.80, 1.10},
		{0.92, 0.78},
		{1.00, 0.95},
	}
}

func mspwSpokeProfile() [][2]float64 {
	return [][2]float64{
		{0.00, 0.85},
		{0.15, 1.15},
		{0.30, 0.72},
		{0.50, 0.95},
		{0.70, 0.68},
		{0.88, 1.00},
		{1.00, 0.75},
	}
}

func mspwHubProfile() [][2]float64 {
	return [][2]float64{
		{0.00, 0.52},
		{0.15, 0.76},
		{0.35, 1.00},
		{0.50, 1.08},
		{0.65, 1.00},
		{0.85, 0.76},
		{1.00, 0.52},
	}
}

func mspwFinialProfile() [][2]float64 {
	return [][2]float64{
		{0.00, 0.80},
		{0.20, 1.15},
		{0.40, 0.65},
		{0.65, 0.95},
		{0.85, 0.40},
		{1.00, 0.08},
	}
}

func mspwDistaffProfile() [][2]float64 {
	return [][2]float64{
		{0.00, 1.00},
		{0.12, 0.82},
		{0.25, 1.05},
		{0.50, 0.78},
		{0.75, 0.90},
		{0.92, 0.72},
		{1.00, 0.65},
	}
}

func mspwFlaxBundleProfile() [][2]float64 {
	return [][2]float64{
		{0.00, 0.25},
		{0.14, 0.82},
		{0.28, 0.68},
		{0.48, 1.05},
		{0.64, 0.76},
		{0.82, 0.88},
		{1.00, 0.20},
	}
}

func mspwBobbinYarnProfile() [][2]float64 {
	return [][2]float64{
		{0.00, 0.45},
		{0.15, 0.85},
		{0.35, 1.00},
		{0.50, 1.05},
		{0.65, 1.00},
		{0.85, 0.85},
		{1.00, 0.45},
	}
}

func mspwCopProfile() [][2]float64 {
	return [][2]float64{
		{0.00, 0.22},
		{0.18, 0.88},
		{0.40, 1.00},
		{0.70, 0.62},
		{1.00, 0.14},
	}
}

// ---------------------------------------------------------------------------
// Geometry Primitives
// ---------------------------------------------------------------------------

type mspwSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (m *mspwSubmesh) addVertex(pos, norm mspwVec3, u, v float64) uint32 {
	idx := uint32(len(m.positions))
	m.positions = append(m.positions, math3d.Vec3{X: float32(pos.X), Y: float32(pos.Y), Z: float32(pos.Z)})
	n := mspwV3Norm(norm)
	m.normals = append(m.normals, math3d.Vec3{X: float32(n.X), Y: float32(n.Y), Z: float32(n.Z)})
	m.uvs = append(m.uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
	return idx
}

func (m *mspwSubmesh) addQuad(a, b, c, d uint32) {
	m.indices = append(m.indices, a, b, c, a, c, d)
}

func mspwAddBox(m *mspwSubmesh, cx, cy, cz, sx, sy, sz float64) {
	mspwAddOrientedBox(m, mspwV3(cx, cy, cz), mspwV3(1, 0, 0), mspwV3(0, 1, 0), mspwV3(0, 0, 1), sx, sy, sz)
}

func mspwAddOrientedBox(m *mspwSubmesh, center, ux, uy, uz mspwVec3, sx, sy, sz float64) {
	hx, hy, hz := sx*0.5, sy*0.5, sz*0.5
	pt := func(ax, ay, az float64) mspwVec3 {
		return mspwV3Add(center,
			mspwV3Add(mspwV3Scale(ux, ax),
				mspwV3Add(mspwV3Scale(uy, ay), mspwV3Scale(uz, az))))
	}
	faces := []struct {
		n    mspwVec3
		p    [4]mspwVec3
		u, v float64
	}{
		{uz, [4]mspwVec3{pt(-hx, -hy, hz), pt(hx, -hy, hz), pt(hx, hy, hz), pt(-hx, hy, hz)}, sx, sy},
		{mspwV3Scale(uz, -1), [4]mspwVec3{pt(hx, -hy, -hz), pt(-hx, -hy, -hz), pt(-hx, hy, -hz), pt(hx, hy, -hz)}, sx, sy},
		{ux, [4]mspwVec3{pt(hx, -hy, hz), pt(hx, -hy, -hz), pt(hx, hy, -hz), pt(hx, hy, hz)}, sz, sy},
		{mspwV3Scale(ux, -1), [4]mspwVec3{pt(-hx, -hy, -hz), pt(-hx, -hy, hz), pt(-hx, hy, hz), pt(-hx, hy, -hz)}, sz, sy},
		{uy, [4]mspwVec3{pt(-hx, hy, hz), pt(hx, hy, hz), pt(hx, hy, -hz), pt(-hx, hy, -hz)}, sx, sz},
		{mspwV3Scale(uy, -1), [4]mspwVec3{pt(-hx, -hy, -hz), pt(hx, -hy, -hz), pt(hx, -hy, hz), pt(-hx, -hy, hz)}, sx, sz},
	}
	for _, f := range faces {
		i0 := m.addVertex(f.p[0], f.n, 0, 0)
		i1 := m.addVertex(f.p[1], f.n, f.u, 0)
		i2 := m.addVertex(f.p[2], f.n, f.u, f.v)
		i3 := m.addVertex(f.p[3], f.n, 0, f.v)
		m.addQuad(i0, i1, i2, i3)
	}
}

func mspwAddCylinder(m *mspwSubmesh, p0, p1 mspwVec3, r0, r1 float64, segs int, cap0, cap1 bool) {
	if segs < 3 {
		segs = 3
	}
	d := mspwV3Sub(p1, p0)
	h := mspwV3Len(d)
	if h < 1e-8 {
		return
	}
	axis := mspwV3Scale(d, 1.0/h)
	u, v := mspwBasisFromAxis(axis)
	slope := (r0 - r1) / h

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		tu := float64(i) / float64(segs)
		ang := tu * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rad := mspwV3Add(mspwV3Scale(u, ca), mspwV3Scale(v, sa))
		n := mspwV3Norm(mspwV3Add(rad, mspwV3Scale(axis, slope)))
		ring0[i] = m.addVertex(mspwV3Add(p0, mspwV3Scale(rad, r0)), n, tu, 0)
		ring1[i] = m.addVertex(mspwV3Add(p1, mspwV3Scale(rad, r1)), n, tu, h)
	}
	for i := 0; i < segs; i++ {
		m.addQuad(ring0[i], ring0[i+1], ring1[i+1], ring1[i])
	}

	if cap0 && r0 > 1e-7 {
		n0 := mspwV3Scale(axis, -1)
		cIdx := m.addVertex(p0, n0, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mspwV3Add(mspwV3Scale(u, ca), mspwV3Scale(v, sa))
			capRing[i] = m.addVertex(mspwV3Add(p0, mspwV3Scale(rad, r0)), n0, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, capRing[i+1], capRing[i])
		}
	}
	if cap1 && r1 > 1e-7 {
		cIdx := m.addVertex(p1, axis, 0.5, 0.5)
		capRing := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			ca, sa := math.Cos(ang), math.Sin(ang)
			rad := mspwV3Add(mspwV3Scale(u, ca), mspwV3Scale(v, sa))
			capRing[i] = m.addVertex(mspwV3Add(p1, mspwV3Scale(rad, r1)), axis, 0.5+0.5*ca, 0.5+0.5*sa)
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, cIdx, capRing[i], capRing[i+1])
		}
	}
}

func mspwAddTurnedRod(m *mspwSubmesh, p0, p1 mspwVec3, profile [][2]float64, baseR float64, segs int) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	d := mspwV3Sub(p1, p0)
	h := mspwV3Len(d)
	if h < 1e-8 {
		return
	}
	axis := mspwV3Scale(d, 1.0/h)
	u, v := mspwBasisFromAxis(axis)

	rows := len(profile)
	rings := make([][]uint32, rows)
	for r := 0; r < rows; r++ {
		t := profile[r][0]
		radVal := profile[r][1] * baseR
		// Estimate radial slope from neighboring profile points.
		rPrev := r - 1
		if rPrev < 0 {
			rPrev = 0
		}
		rNext := r + 1
		if rNext >= rows {
			rNext = rows - 1
		}
		dt := (profile[rNext][0] - profile[rPrev][0]) * h
		dr := (profile[rNext][1] - profile[rPrev][1]) * baseR
		slope := 0.0
		if math.Abs(dt) > 1e-8 {
			slope = -dr / dt
		}

		center := mspwV3Add(p0, mspwV3Scale(axis, t*h))
		rings[r] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			tu := float64(i) / float64(segs)
			ang := tu * 2.0 * math.Pi
			rad := mspwV3Add(mspwV3Scale(u, math.Cos(ang)), mspwV3Scale(v, math.Sin(ang)))
			n := mspwV3Norm(mspwV3Add(rad, mspwV3Scale(axis, slope)))
			rings[r][i] = m.addVertex(mspwV3Add(center, mspwV3Scale(rad, radVal)), n, tu, t)
		}
	}
	for r := 0; r < rows-1; r++ {
		for i := 0; i < segs; i++ {
			m.addQuad(rings[r][i], rings[r][i+1], rings[r+1][i+1], rings[r+1][i])
		}
	}
	// Cap ends cleanly.
	rStart := profile[0][1] * baseR
	if rStart > 1e-6 {
		n0 := mspwV3Scale(axis, -1)
		c0 := m.addVertex(p0, n0, 0.5, 0.5)
		capR := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			rad := mspwV3Add(mspwV3Scale(u, math.Cos(ang)), mspwV3Scale(v, math.Sin(ang)))
			capR[i] = m.addVertex(mspwV3Add(p0, mspwV3Scale(rad, rStart)), n0, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, c0, capR[i+1], capR[i])
		}
	}
	rEnd := profile[rows-1][1] * baseR
	if rEnd > 1e-6 {
		c1 := m.addVertex(p1, axis, 0.5, 0.5)
		capR := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			ang := float64(i) * 2.0 * math.Pi / float64(segs)
			rad := mspwV3Add(mspwV3Scale(u, math.Cos(ang)), mspwV3Scale(v, math.Sin(ang)))
			capR[i] = m.addVertex(mspwV3Add(p1, mspwV3Scale(rad, rEnd)), axis, 0.5+0.5*math.Cos(ang), 0.5+0.5*math.Sin(ang))
		}
		for i := 0; i < segs; i++ {
			m.indices = append(m.indices, c1, capR[i], capR[i+1])
		}
	}
}

func mspwAddWheelRim(m *mspwSubmesh, center, axis mspwVec3, radius, width, depth float64, segs int) {
	u, v := mspwBasisFromAxis(axis)
	hw := width * 0.5
	rIn := radius - depth*0.5
	rOut := radius + depth*0.5
	rGroove := rOut - 0.008

	// Closed cross-section profile (radial offset, axial offset) with outer V-groove for the drive cord.
	section := [][2]float64{
		{rIn, -hw},
		{rOut, -hw},
		{rGroove, 0.0},
		{rOut, hw},
		{rIn, hw},
	}
	nsec := len(section)
	for s := 0; s < nsec; s++ {
		a0 := section[s]
		a1 := section[(s+1)%nsec]
		// Compute outward 2D normal in (radial, axial) plane.
		dr := a1[0] - a0[0]
		dz := a1[1] - a0[1]
		nr, nz := dz, -dr
		nl := math.Hypot(nr, nz)
		if nl < 1e-9 {
			continue
		}
		nr /= nl
		nz /= nl

		r0 := make([]uint32, segs+1)
		r1 := make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			tu := float64(i) / float64(segs)
			ang := tu * 2.0 * math.Pi
			rad := mspwV3Add(mspwV3Scale(u, math.Cos(ang)), mspwV3Scale(v, math.Sin(ang)))
			n := mspwV3Norm(mspwV3Add(mspwV3Scale(rad, nr), mspwV3Scale(axis, nz)))
			p0 := mspwV3Add(center, mspwV3Add(mspwV3Scale(rad, a0[0]), mspwV3Scale(axis, a0[1])))
			p1 := mspwV3Add(center, mspwV3Add(mspwV3Scale(rad, a1[0]), mspwV3Scale(axis, a1[1])))
			r0[i] = m.addVertex(p0, n, tu, 0)
			r1[i] = m.addVertex(p1, n, tu, 1)
		}
		for i := 0; i < segs; i++ {
			m.addQuad(r0[i], r0[i+1], r1[i+1], r1[i])
		}
	}
}

func mspwAddTorus(m *mspwSubmesh, center, axis mspwVec3, majorR, minorR float64, majorSegs, minorSegs int) {
	u, v := mspwBasisFromAxis(axis)
	rings := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		tu := float64(i) / float64(majorSegs)
		theta := tu * 2.0 * math.Pi
		rad := mspwV3Add(mspwV3Scale(u, math.Cos(theta)), mspwV3Scale(v, math.Sin(theta)))
		ringCenter := mspwV3Add(center, mspwV3Scale(rad, majorR))
		rings[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			tv := float64(j) / float64(minorSegs)
			phi := tv * 2.0 * math.Pi
			n := mspwV3Add(mspwV3Scale(rad, math.Cos(phi)), mspwV3Scale(axis, math.Sin(phi)))
			p := mspwV3Add(ringCenter, mspwV3Scale(n, minorR))
			rings[i][j] = m.addVertex(p, n, tu, tv)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			m.addQuad(rings[i][j], rings[i+1][j], rings[i+1][j+1], rings[i][j+1])
		}
	}
}

func mspwAddEllipsoid(m *mspwSubmesh, center mspwVec3, rx, ry, rz float64, uSegs, vSegs int) {
	rings := make([][]uint32, vSegs+1)
	for j := 0; j <= vSegs; j++ {
		tv := float64(j) / float64(vSegs)
		phi := tv * math.Pi
		sp, cp := math.Sin(phi), math.Cos(phi)
		rings[j] = make([]uint32, uSegs+1)
		for i := 0; i <= uSegs; i++ {
			tu := float64(i) / float64(uSegs)
			theta := tu * 2.0 * math.Pi
			st, ct := math.Sin(theta), math.Cos(theta)
			nx, ny, nz := sp*ct, cp, sp*st
			p := mspwV3(center.X+nx*rx, center.Y+ny*ry, center.Z+nz*rz)
			n := mspwV3(nx/rx, ny/ry, nz/rz)
			rings[j][i] = m.addVertex(p, n, tu, tv)
		}
	}
	for j := 0; j < vSegs; j++ {
		for i := 0; i < uSegs; i++ {
			m.addQuad(rings[j][i], rings[j][i+1], rings[j+1][i+1], rings[j+1][i])
		}
	}
}

// ---------------------------------------------------------------------------
// Math, PRNG, Color & Atomic IO Helpers
// ---------------------------------------------------------------------------

type mspwVec3 struct {
	X, Y, Z float64
}

func mspwV3(x, y, z float64) mspwVec3            { return mspwVec3{X: x, Y: y, Z: z} }
func mspwV3Add(a, b mspwVec3) mspwVec3           { return mspwVec3{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func mspwV3Sub(a, b mspwVec3) mspwVec3           { return mspwVec3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func mspwV3Scale(a mspwVec3, s float64) mspwVec3 { return mspwVec3{a.X * s, a.Y * s, a.Z * s} }
func mspwV3Dot(a, b mspwVec3) float64            { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }
func mspwV3Len(a mspwVec3) float64               { return math.Sqrt(a.X*a.X + a.Y*a.Y + a.Z*a.Z) }

func mspwV3Lerp(a, b mspwVec3, t float64) mspwVec3 {
	return mspwVec3{a.X + (b.X-a.X)*t, a.Y + (b.Y-a.Y)*t, a.Z + (b.Z-a.Z)*t}
}

func mspwV3Cross(a, b mspwVec3) mspwVec3 {
	return mspwVec3{
		a.Y*b.Z - a.Z*b.Y,
		a.Z*b.X - a.X*b.Z,
		a.X*b.Y - a.Y*b.X,
	}
}

func mspwV3Norm(a mspwVec3) mspwVec3 {
	l := mspwV3Len(a)
	if l <= 1e-12 {
		return mspwVec3{0, 1, 0}
	}
	return mspwV3Scale(a, 1.0/l)
}

func mspwBasisFromAxis(axis mspwVec3) (mspwVec3, mspwVec3) {
	a := mspwV3Norm(axis)
	ref := mspwVec3{0, 1, 0}
	if math.Abs(mspwV3Dot(a, ref)) > 0.92 {
		ref = mspwVec3{1, 0, 0}
	}
	u := mspwV3Norm(mspwV3Cross(ref, a))
	v := mspwV3Cross(a, u)
	return u, v
}

type mspwRNG struct {
	state uint64
}

func mspwNewRNG(seed int64) *mspwRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &mspwRNG{state: s}
}

func (r *mspwRNG) nextUint64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *mspwRNG) float64() float64 {
	return float64(r.nextUint64()>>11) / (1 << 53)
}

func mspwHexLinear(r, g, b byte) [3]float64 {
	return [3]float64{
		mspwSRGBToLinear(float64(r) / 255.0),
		mspwSRGBToLinear(float64(g) / 255.0),
		mspwSRGBToLinear(float64(b) / 255.0),
	}
}

func mspwSRGBToLinear(c float64) float64 {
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

func mspwCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-9 {
		return 0
	}
	return v
}

func mspwCleanVec3(v [3]float64) [3]float64 {
	return [3]float64{mspwCleanZero(v[0]), mspwCleanZero(v[1]), mspwCleanZero(v[2])}
}

func mspwWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshspinningwheel-*.tmp")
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
