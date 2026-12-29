package meshbo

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/l/meshla"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvupright"
)

const (
	mblxDefaultPreset     = "urban"
	mblxDefaultScale      = 1.0
	mblxDefaultCount      = 1
	mblxChainDefaultCount = 3
	mblxDefaultSpacing    = 1.6
	mblxDefaultSeed       = int64(1)
	mblxMinCount          = 1
	mblxMaxCount          = 5
)

var MeshbollardCommand = clikit.WithStyles(&clikit.Command{
	Name:    "meshbollard",
	Summary: "Generate procedural urban, chained, harbor mooring, architectural light, hydraulic anti-ram, and Victorian cast-iron bollard GLBs, and a plain path light with a colour and glow of your own",
	Define:  mblxDefine,
}, clikit.Builder{
	Styles:  [][2]string{{"path-light", "bollard"}},
	Command: meshla.LampCommand,
})

type mblxOptions struct {
	Preset   string
	Scale    float64
	Count    int
	CountSet bool
	Spacing  float64
	Chain    bool
	ChainSet bool
	Lit      bool
	LitSet   bool
	Color    string
	Seed     int64
}

type mblxResolved struct {
	preset  string
	scale   float64
	count   int
	spacing float64
	chain   bool
	lit     bool
	color   string
	seed    int64
}

type mblxReport struct {
	Output    string     `json:"output,omitempty"`
	Preset    string     `json:"preset"`
	Scale     float64    `json:"scale"`
	Count     int        `json:"count"`
	Spacing   float64    `json:"spacing"`
	Chain     bool       `json:"chain"`
	Lit       bool       `json:"lit"`
	Color     string     `json:"color"`
	Seed      int64      `json:"seed"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	Submeshes int        `json:"submeshes"`
	Materials []string   `json:"materials"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

type mblxResult struct {
	clikit.Result
	mblxReport
}

func mblxDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath string
		preset  string
		scale   float64
		count   int
		spacing float64
		chain   bool
		lit     bool
		color   string
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.StringVar(&preset, "style", mblxDefaultPreset, "bollard `style`: urban, chain, harbor, light, hydraulic, or victorian")
	fs.Float64Var(&scale, "scale", mblxDefaultScale, "uniform scale `factor` (> 0)")
	fs.IntVar(&count, "count", mblxDefaultCount, "number of bollards in a row (1..5; chain style defaults to 3)")
	fs.Float64Var(&spacing, "spacing", mblxDefaultSpacing, "center-to-center `spacing` in meters between bollards (> 0)")
	fs.BoolVar(&chain, "chain", false, "connect adjacent bollards with sagging catenary iron chain (default true for chain style)")
	fs.BoolVar(&lit, "lit", false, "include emissive LED collar or diffuser head (default true for light and hydraulic styles)")
	fs.StringVar(&color, "color", "", "post finish `color`: yellow, black, steel, rusted, or bronze (empty uses style default)")
	fs.Int64Var(&seed, "seed", mblxDefaultSeed, "deterministic PRNG `seed` for subtle hardware and rope variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen mesh bollard takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen mesh bollard needs -o <output.glb>")
		}

		setFlags := map[string]bool{}
		fs.Visit(func(f *flag.Flag) {
			setFlags[f.Name] = true
		})

		opts := mblxOptions{
			Preset:   preset,
			Scale:    scale,
			Count:    count,
			CountSet: setFlags["count"],
			Spacing:  spacing,
			Chain:    chain,
			ChainSet: setFlags["chain"],
			Lit:      lit,
			LitSet:   setFlags["lit"],
			Color:    color,
			Seed:     seed,
		}

		cfg, err := mblxResolveOptions(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		rep, err := mblxWriteGLB(outPath, cfg)
		if err != nil {
			return err
		}

		doc := mblxResult{
			Result:     clikit.Result{Version: clikit.JSONVersion, Command: "meshbollard"},
			mblxReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (preset=%s, count=%d, color=%s, chain=%t, lit=%t, verts=%d, tris=%d, submeshes=%d)\n",
				rep.Output, rep.Preset, rep.Count, rep.Color, rep.Chain, rep.Lit, rep.Vertices, rep.Triangles, rep.Submeshes)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func mblxResolveOptions(opts mblxOptions) (mblxResolved, error) {
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = mblxDefaultPreset
	}
	switch preset {
	case "urban", "chain", "harbor", "light", "hydraulic", "victorian":
	default:
		return mblxResolved{}, fmt.Errorf("-style must be urban, chain, harbor, light, hydraulic, or victorian, got %q", opts.Preset)
	}

	if !mblxIsFinite(opts.Scale) || opts.Scale <= 0 {
		return mblxResolved{}, fmt.Errorf("-scale must be finite and > 0, got %v", opts.Scale)
	}

	count := opts.Count
	if !opts.CountSet && preset == "chain" {
		count = mblxChainDefaultCount
	}
	if count < mblxMinCount || count > mblxMaxCount {
		return mblxResolved{}, fmt.Errorf("-count must be in [%d, %d], got %d", mblxMinCount, mblxMaxCount, count)
	}

	if !mblxIsFinite(opts.Spacing) || opts.Spacing <= 0 {
		return mblxResolved{}, fmt.Errorf("-spacing must be finite and > 0, got %v", opts.Spacing)
	}

	chain := opts.Chain
	if !opts.ChainSet && preset == "chain" {
		chain = true
	}

	lit := opts.Lit
	if !opts.LitSet && (preset == "light" || preset == "hydraulic") {
		lit = true
	}

	color := strings.ToLower(strings.TrimSpace(opts.Color))
	if color == "" {
		switch preset {
		case "urban":
			color = "yellow"
		case "chain", "victorian":
			color = "black"
		case "harbor":
			color = "rusted"
		case "light", "hydraulic":
			color = "steel"
		}
	}
	switch color {
	case "yellow", "black", "steel", "rusted", "bronze":
	default:
		return mblxResolved{}, fmt.Errorf("-color must be yellow, black, steel, rusted, or bronze, got %q", opts.Color)
	}

	return mblxResolved{
		preset:  preset,
		scale:   opts.Scale,
		count:   count,
		spacing: opts.Spacing,
		chain:   chain,
		lit:     lit,
		color:   color,
		seed:    opts.Seed,
	}, nil
}

type mblxRNG struct {
	state uint64
}

func mblxNewRNG(seed int64) *mblxRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0xbf58476d1ce4e5b9
	}
	return &mblxRNG{state: s}
}

func (r *mblxRNG) nextU64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *mblxRNG) float64() float64 {
	return float64(r.nextU64()>>11) * (1.0 / (1 << 53))
}

func (r *mblxRNG) rangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.float64()
}

type mblxSubmesh struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

type mblxMaterials struct {
	post       *mblxSubmesh
	hardware   *mblxSubmesh
	reflective *mblxSubmesh
	chain      *mblxSubmesh
	rope       *mblxSubmesh
	pit        *mblxSubmesh
	led        *mblxSubmesh
}

func mblxNewMaterials() *mblxMaterials {
	return &mblxMaterials{
		post:       &mblxSubmesh{},
		hardware:   &mblxSubmesh{},
		reflective: &mblxSubmesh{},
		chain:      &mblxSubmesh{},
		rope:       &mblxSubmesh{},
		pit:        &mblxSubmesh{},
		led:        &mblxSubmesh{},
	}
}

func (m *mblxMaterials) all() []*mblxSubmesh {
	return []*mblxSubmesh{m.post, m.hardware, m.reflective, m.chain, m.rope, m.pit, m.led}
}

func mblxPostMaterial(color string) scenemodel.Material {
	switch color {
	case "yellow":
		return scenemodel.Material{
			Name:      "bollard_post",
			BaseColor: math3d.Vec4{X: 0.88, Y: 0.62, Z: 0.03, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.18,
		}
	case "black":
		return scenemodel.Material{
			Name:      "bollard_post",
			BaseColor: math3d.Vec4{X: 0.05, Y: 0.055, Z: 0.06, W: 1.0},
			Roughness: 0.44,
			Metallic:  0.72,
		}
	case "steel":
		return scenemodel.Material{
			Name:      "bollard_post",
			BaseColor: math3d.Vec4{X: 0.62, Y: 0.64, Z: 0.67, W: 1.0},
			Roughness: 0.26,
			Metallic:  0.90,
		}
	case "rusted":
		return scenemodel.Material{
			Name:      "bollard_post",
			BaseColor: math3d.Vec4{X: 0.24, Y: 0.13, Z: 0.09, W: 1.0},
			Roughness: 0.74,
			Metallic:  0.52,
		}
	case "bronze":
		return scenemodel.Material{
			Name:      "bollard_post",
			BaseColor: math3d.Vec4{X: 0.34, Y: 0.24, Z: 0.13, W: 1.0},
			Roughness: 0.38,
			Metallic:  0.84,
		}
	default:
		return scenemodel.Material{
			Name:      "bollard_post",
			BaseColor: math3d.Vec4{X: 0.88, Y: 0.62, Z: 0.03, W: 1.0},
			Roughness: 0.34,
			Metallic:  0.18,
		}
	}
}

func mblxLEDMaterial(preset string) scenemodel.Material {
	if preset == "hydraulic" {
		return scenemodel.Material{
			Name:      "bollard_led",
			BaseColor: math3d.Vec4{X: 0.95, Y: 0.08, Z: 0.06, W: 1.0},
			Emissive:  math3d.Vec3{X: 1.9, Y: 0.14, Z: 0.10},
			Roughness: 0.18,
			Metallic:  0.05,
		}
	}
	return scenemodel.Material{
		Name:      "bollard_led",
		BaseColor: math3d.Vec4{X: 1.0, Y: 0.90, Z: 0.72, W: 1.0},
		Emissive:  math3d.Vec3{X: 1.65, Y: 1.38, Z: 0.95},
		Roughness: 0.16,
		Metallic:  0.04,
	}
}

func mblxBuildScene(cfg mblxResolved) (*scenemodel.Built, mblxReport, error) {
	mats := mblxNewMaterials()
	rng := mblxNewRNG(cfg.seed)

	xs := make([]float64, cfg.count)
	startX := -0.5 * float64(cfg.count-1) * cfg.spacing
	for i := 0; i < cfg.count; i++ {
		xs[i] = startX + float64(i)*cfg.spacing
	}

	chainAttachY := 0.70
	chainAttachOffsetX := 0.10

	for i, x := range xs {
		hasLeft := cfg.chain && i > 0
		hasRight := cfg.chain && i < cfg.count-1
		switch cfg.preset {
		case "urban":
			chainAttachY = 0.72
			chainAttachOffsetX = 0.105
			mblxBuildUrban(mats, x, cfg.lit, hasLeft, hasRight, rng)
		case "chain":
			chainAttachY = 0.74
			chainAttachOffsetX = 0.095
			mblxBuildChainPost(mats, x, cfg.lit, hasLeft, hasRight, rng)
		case "harbor":
			chainAttachY = 0.44
			chainAttachOffsetX = 0.22
			mblxBuildHarbor(mats, x, cfg.lit, hasLeft, hasRight, rng)
		case "light":
			chainAttachY = 0.62
			chainAttachOffsetX = 0.095
			mblxBuildLight(mats, x, cfg.lit, hasLeft, hasRight, rng)
		case "hydraulic":
			chainAttachY = 0.66
			chainAttachOffsetX = 0.125
			mblxBuildHydraulic(mats, x, cfg.lit, hasLeft, hasRight, rng)
		case "victorian":
			chainAttachY = 0.72
			chainAttachOffsetX = 0.10
			mblxBuildVictorian(mats, x, cfg.lit, hasLeft, hasRight, rng)
		}
	}

	if cfg.chain && cfg.count > 1 {
		mblxAttachChains(mats, xs, chainAttachY, chainAttachOffsetX, cfg.spacing, rng)
	}

	mblxGroundAndScale(mats.all(), cfg.scale)

	reflectiveMat := scenemodel.Material{
		Name:      "bollard_reflective",
		BaseColor: math3d.Vec4{X: 0.90, Y: 0.16, Z: 0.14, W: 1.0},
		Roughness: 0.22,
		Metallic:  0.12,
	}
	if cfg.preset == "urban" {
		reflectiveMat.BaseColor = math3d.Vec4{X: 0.94, Y: 0.94, Z: 0.92, W: 1.0}
	} else if cfg.preset == "light" {
		// Unlit frosted polycarbonate diffuser appearance when -lit=false.
		reflectiveMat.BaseColor = math3d.Vec4{X: 0.78, Y: 0.80, Z: 0.82, W: 1.0}
		reflectiveMat.Roughness = 0.35
		reflectiveMat.Metallic = 0.04
	}

	type mblxMatSlot struct {
		sub *mblxSubmesh
		mat scenemodel.Material
	}
	slots := []mblxMatSlot{
		{sub: mats.post, mat: mblxPostMaterial(cfg.color)},
		{
			sub: mats.hardware,
			mat: scenemodel.Material{
				Name:      "bollard_hardware",
				BaseColor: math3d.Vec4{X: 0.16, Y: 0.17, Z: 0.19, W: 1.0},
				Roughness: 0.40,
				Metallic:  0.82,
			},
		},
		{sub: mats.reflective, mat: reflectiveMat},
		{
			sub: mats.chain,
			mat: scenemodel.Material{
				Name:      "bollard_chain",
				BaseColor: math3d.Vec4{X: 0.09, Y: 0.095, Z: 0.105, W: 1.0},
				Roughness: 0.48,
				Metallic:  0.86,
			},
		},
		{
			sub: mats.rope,
			mat: scenemodel.Material{
				Name:      "bollard_rope",
				BaseColor: math3d.Vec4{X: 0.54, Y: 0.43, Z: 0.27, W: 1.0},
				Roughness: 0.88,
				Metallic:  0.02,
			},
		},
		{
			sub: mats.pit,
			mat: scenemodel.Material{
				Name:      "bollard_pit",
				BaseColor: math3d.Vec4{X: 0.26, Y: 0.28, Z: 0.30, W: 1.0},
				Roughness: 0.46,
				Metallic:  0.80,
			},
		},
		{sub: mats.led, mat: mblxLEDMaterial(cfg.preset)},
	}

	parts := make([]scenemodel.Part, 0, len(slots))
	matNames := make([]string, 0, len(slots))
	for _, s := range slots {
		if len(s.sub.positions) == 0 || len(s.sub.indices) == 0 {
			continue
		}
		id := uint32(len(parts))
		parts = append(parts, scenemodel.Part{
			Mesh: sceneuvupright.Mesh(render3d.Mesh{
				Positions: s.sub.positions,
				Normals:   s.sub.normals,
				UVs:       s.sub.uvs,
				Indices:   s.sub.indices,
			}),
			MeshID:     id,
			MaterialID: id,
			Material:   s.mat,
		})
		matNames = append(matNames, s.mat.Name)
	}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("bollard")
	if err := root.AddChild(node); err != nil {
		return nil, mblxReport{}, fmt.Errorf("gen mesh bollard: build scene graph: %w", err)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bollard": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "bollard",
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
			px, py, pz := float64(v.X), float64(v.Y), float64(v.Z)
			if px < bMin[0] {
				bMin[0] = px
			}
			if py < bMin[1] {
				bMin[1] = py
			}
			if pz < bMin[2] {
				bMin[2] = pz
			}
			if px > bMax[0] {
				bMax[0] = px
			}
			if py > bMax[1] {
				bMax[1] = py
			}
			if pz > bMax[2] {
				bMax[2] = pz
			}
		}
	}
	if totalVerts == 0 {
		bMin = [3]float64{}
		bMax = [3]float64{}
	}

	rep := mblxReport{
		Preset:    cfg.preset,
		Scale:     cfg.scale,
		Count:     cfg.count,
		Spacing:   cfg.spacing,
		Chain:     cfg.chain,
		Lit:       cfg.lit,
		Color:     cfg.color,
		Seed:      cfg.seed,
		Vertices:  totalVerts,
		Triangles: totalTris,
		Submeshes: len(parts),
		Materials: matNames,
		BoundsMin: mblxCleanVec3(bMin),
		BoundsMax: mblxCleanVec3(bMax),
	}
	return built, rep, nil
}

func mblxWriteGLB(outPath string, cfg mblxResolved) (mblxReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return mblxReport{}, errors.New("gen mesh bollard: output path is required")
	}

	built, rep, err := mblxBuildScene(cfg)
	if err != nil {
		return mblxReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		return mblxReport{}, fmt.Errorf("gen mesh bollard: export glb: %w", err)
	}

	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return mblxReport{}, fmt.Errorf("gen mesh bollard: mkdir: %w", err)
	}
	tmp, err := atomicfile.CreateTemp(dir, ".meshbollard-*.glb")
	if err != nil {
		return mblxReport{}, fmt.Errorf("gen mesh bollard: create temp: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(glbBytes); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return mblxReport{}, fmt.Errorf("gen mesh bollard: write glb: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return mblxReport{}, fmt.Errorf("gen mesh bollard: close temp: %w", err)
	}
	if err := os.Rename(tmpName, outPath); err != nil {
		_ = os.Remove(tmpName)
		return mblxReport{}, fmt.Errorf("gen mesh bollard: rename: %w", err)
	}

	rep.Output = outPath
	return rep, nil
}

// --- Preset Builders ---

// mblxBuildUrban builds a classic cylindrical sidewalk security bollard with domed top,
// dual reflective tape collars, and a bolted base flange.
func mblxBuildUrban(mats *mblxMaterials, x float64, lit, hasLeft, hasRight bool, rng *mblxRNG) {
	segs := 24
	// Bolted base flange plate.
	mats.hardware.mblxAddCylinder(x, 0.0, 0.022, 0.0, 0.165, 0.160, segs, true, true)
	mats.hardware.mblxAddCylinder(x, 0.022, 0.042, 0.0, 0.115, 0.102, segs, false, true)
	mats.hardware.mblxAddHexBoltRing(x, 0.022, 0.0, 0.138, 0.011, 0.012, 6, rng)

	// Cylindrical shaft with recessed trim groove and hemispherical domed top.
	profile := [][2]float64{
		{0.095, 0.040},
		{0.095, 0.680},
		{0.090, 0.685},
		{0.090, 0.700},
		{0.095, 0.705},
		{0.095, 0.830},
	}
	// Smooth hemispherical dome from y=0.830 to y=0.925.
	domeSteps := 8
	for i := 1; i <= domeSteps; i++ {
		t := float64(i) / float64(domeSteps)
		ang := t * (math.Pi * 0.5)
		r := 0.095 * math.Cos(ang)
		if i == domeSteps {
			r = 0.002
		}
		y := 0.830 + 0.095*math.Sin(ang)
		profile = append(profile, [2]float64{r, y})
	}
	mats.post.mblxAddLathe(x, 0.0, profile, segs)

	// Dual reflective tape collars near the top.
	mats.reflective.mblxAddCylinder(x, 0.720, 0.770, 0.0, 0.097, 0.097, segs, false, false)
	mats.reflective.mblxAddCylinder(x, 0.610, 0.660, 0.0, 0.097, 0.097, segs, false, false)

	if lit {
		mats.led.mblxAddCylinder(x, 0.790, 0.822, 0.0, 0.098, 0.098, segs, true, true)
	}
	if hasLeft {
		mats.hardware.mblxAddEyeRing(x-0.105, 0.72, 0.0, 0.022, 0.006, true)
	}
	if hasRight {
		mats.hardware.mblxAddEyeRing(x+0.105, 0.72, 0.0, 0.022, 0.006, false)
	}
}

// mblxBuildChainPost builds an ornate cast-iron street/plaza bollard with side eye-rings.
func mblxBuildChainPost(mats *mblxMaterials, x float64, lit, hasLeft, hasRight bool, rng *mblxRNG) {
	segs := 20
	// Stepped plinth base.
	mats.hardware.mblxAddCylinder(x, 0.0, 0.032, 0.0, 0.145, 0.140, 8, true, true)
	mats.hardware.mblxAddHexBoltRing(x, 0.032, 0.0, 0.122, 0.009, 0.010, 4, rng)

	// Ornate turned cast-iron body with neck rings and finial sphere.
	profile := [][2]float64{
		{0.120, 0.030},
		{0.115, 0.095},
		{0.098, 0.115},
		{0.088, 0.135},
		{0.080, 0.420},
		{0.092, 0.435},
		{0.092, 0.455},
		{0.076, 0.470},
		{0.066, 0.710},
		{0.084, 0.728},
		{0.084, 0.752},
		{0.056, 0.775},
		{0.052, 0.800},
	}
	// Spherical finial top centered at y=0.855, radius 0.062.
	sphereSteps := 10
	for i := 0; i <= sphereSteps; i++ {
		ang := -math.Pi*0.42 + float64(i)/float64(sphereSteps)*(math.Pi*0.92)
		r := 0.062 * math.Cos(ang)
		if i == sphereSteps {
			r = 0.002
		}
		y := 0.855 + 0.062*math.Sin(ang)
		profile = append(profile, [2]float64{r, y})
	}
	mats.post.mblxAddLathe(x, 0.0, profile, segs)

	if lit {
		mats.led.mblxAddCylinder(x, 0.768, 0.796, 0.0, 0.064, 0.064, segs, true, true)
	}
	// Side mounting collars and forged eye-rings.
	if hasLeft {
		mats.hardware.mblxAddEyeRing(x-0.095, 0.74, 0.0, 0.024, 0.007, true)
	}
	if hasRight {
		mats.hardware.mblxAddEyeRing(x+0.095, 0.74, 0.0, 0.024, 0.007, false)
	}
}

// mblxBuildHarbor builds a heavy cast-iron T-head / double-bitt marine dock mooring bollard
// with coiled hemp hawser rope around the neck.
func mblxBuildHarbor(mats *mblxMaterials, x float64, lit, hasLeft, hasRight bool, rng *mblxRNG) {
	segs := 24
	// Heavy beveled rectangular dock baseplate with 8 anchor bolts.
	mats.hardware.mblxAddBox(x, 0.024, 0.0, 0.62, 0.048, 0.46)
	mats.hardware.mblxAddBox(x, 0.056, 0.0, 0.54, 0.020, 0.38)
	boltOffsets := [][2]float64{
		{-0.25, -0.17}, {0.0, -0.17}, {0.25, -0.17},
		{-0.25, 0.17}, {0.0, 0.17}, {0.25, 0.17},
		{-0.25, 0.0}, {0.25, 0.0},
	}
	for _, bo := range boltOffsets {
		mats.hardware.mblxAddCylinder(x+bo[0], 0.048, 0.072, bo[1], 0.018, 0.018, 6, false, true)
	}

	// Massive flared cast-iron mooring barrel.
	profile := [][2]float64{
		{0.185, 0.062},
		{0.175, 0.115},
		{0.145, 0.165},
		{0.132, 0.240},
		{0.130, 0.440},
		{0.148, 0.490},
		{0.185, 0.540},
		{0.195, 0.585},
		{0.180, 0.615},
		{0.140, 0.628},
		{0.002, 0.630},
	}
	mats.post.mblxAddLathe(x, 0.0, profile, segs)

	// Heavy horizontal T-head mooring horns extending along +/-X.
	hornPts := []math3d.Vec3{
		{X: float32(x - 0.30), Y: 0.555, Z: 0},
		{X: float32(x - 0.22), Y: 0.562, Z: 0},
		{X: float32(x - 0.12), Y: 0.565, Z: 0},
		{X: float32(x + 0.12), Y: 0.565, Z: 0},
		{X: float32(x + 0.22), Y: 0.562, Z: 0},
		{X: float32(x + 0.30), Y: 0.555, Z: 0},
	}
	mats.post.mblxAddTube(hornPts, 0.068, 14, true)
	// Rounded horn end-caps (slightly flared mushroom tips to retain hawser loops).
	mats.post.mblxAddTorus(x-0.295, 0.555, 0.0, 0.052, 0.022, 14, 8, 0, math.Pi*0.5, 0)
	mats.post.mblxAddTorus(x+0.295, 0.555, 0.0, 0.052, 0.022, 14, 8, 0, math.Pi*0.5, 0)

	// Reinforcing side gusset ribs on the base pedestal.
	mats.post.mblxAddBox(x, 0.115, 0.0, 0.42, 0.10, 0.05)
	mats.post.mblxAddBox(x, 0.115, 0.0, 0.05, 0.10, 0.34)

	// Coiled hemp hawser rope wrapped helically around the neck + dock tail.
	ropeR := 0.024
	coilR := 0.132 + ropeR*0.92
	phase := rng.rangeF(0, math.Pi*2)
	turns := 4.0
	stepsPerTurn := 24
	totalSteps := int(turns * float64(stepsPerTurn))
	ropePts := make([]math3d.Vec3, 0, totalSteps+16)
	for i := 0; i <= totalSteps; i++ {
		t := float64(i) / float64(totalSteps)
		ang := phase + t*turns*2.0*math.Pi
		ry := 0.215 + t*0.205
		rr := coilR + 0.004*math.Sin(t*math.Pi)
		ropePts = append(ropePts, math3d.Vec3{
			X: float32(x + rr*math.Cos(ang)),
			Y: float32(ry),
			Z: float32(rr * math.Sin(ang)),
		})
	}
	// Descending tail draping down to rest cleanly on the dock at y=ropeR.
	endAng := phase + turns*2.0*math.Pi
	for i := 1; i <= 12; i++ {
		t := float64(i) / 12.0
		ang := endAng + t*1.15
		rr := coilR + t*0.22
		ry := 0.420*(1.0-t)*(1.0-t) + ropeR*(1.0-(1.0-t)*(1.0-t))
		if ry < ropeR {
			ry = ropeR
		}
		ropePts = append(ropePts, math3d.Vec3{
			X: float32(x + rr*math.Cos(ang)),
			Y: float32(ry),
			Z: float32(rr * math.Sin(ang)),
		})
	}
	mats.rope.mblxAddTube(ropePts, ropeR, 10, true)

	if lit {
		mats.led.mblxAddCylinder(x, 0.625, 0.670, 0.0, 0.068, 0.058, 16, true, true)
		mats.hardware.mblxAddCylinder(x, 0.670, 0.688, 0.0, 0.072, 0.045, 16, true, true)
	}
	if hasLeft {
		mats.hardware.mblxAddEyeRing(x-0.22, 0.44, 0.0, 0.028, 0.008, true)
	}
	if hasRight {
		mats.hardware.mblxAddEyeRing(x+0.22, 0.44, 0.0, 0.028, 0.008, false)
	}
}

// mblxBuildLight builds a modern architectural plaza pathway bollard with a louvered
// glowing warm-white LED diffuser head.
func mblxBuildLight(mats *mblxMaterials, x float64, lit, hasLeft, hasRight bool, rng *mblxRNG) {
	segs := 24
	// Recessed dark plinth base with anchor bolts.
	mats.hardware.mblxAddCylinder(x, 0.0, 0.026, 0.0, 0.128, 0.124, segs, true, true)
	mats.hardware.mblxAddHexBoltRing(x, 0.026, 0.0, 0.106, 0.008, 0.009, 4, rng)

	// Architectural main column shaft.
	mats.post.mblxAddCylinder(x, 0.024, 0.640, 0.0, 0.088, 0.088, segs, false, true)
	// Lower diffuser bezel ring.
	mats.hardware.mblxAddCylinder(x, 0.640, 0.662, 0.0, 0.092, 0.092, segs, true, true)

	// Glowing inner LED diffuser cylinder (or frosted unlit cylinder when !lit).
	if lit {
		mats.led.mblxAddCylinder(x, 0.660, 0.855, 0.0, 0.062, 0.062, segs, true, true)
	} else {
		mats.reflective.mblxAddCylinder(x, 0.660, 0.855, 0.0, 0.062, 0.062, segs, true, true)
	}

	// Stacked horizontal glare-control louver rings around the diffuser.
	louverCount := 5
	for i := 0; i < louverCount; i++ {
		ly := 0.688 + float64(i)*0.036
		mats.hardware.mblxAddTorus(x, ly, 0.0, 0.082, 0.007, segs, 8, 0, 0, 0)
	}

	// Four slim vertical structural cage struts framing the louvered head.
	for i := 0; i < 4; i++ {
		ang := float64(i)*math.Pi*0.5 + math.Pi*0.25
		sx := x + 0.083*math.Cos(ang)
		sz := 0.083 * math.Sin(ang)
		mats.post.mblxAddRotatedBox(
			math3d.Vec3{X: float32(sx), Y: 0.760, Z: float32(sz)},
			math3d.Vec3{X: 0.012, Y: 0.210, Z: 0.012},
			ang,
		)
	}

	// Chamfered architectural flat cap.
	capProfile := [][2]float64{
		{0.092, 0.855},
		{0.094, 0.880},
		{0.086, 0.905},
		{0.072, 0.916},
		{0.002, 0.918},
	}
	mats.post.mblxAddLathe(x, 0.0, capProfile, segs)

	if hasLeft {
		mats.hardware.mblxAddEyeRing(x-0.095, 0.62, 0.0, 0.020, 0.006, true)
	}
	if hasRight {
		mats.hardware.mblxAddEyeRing(x+0.095, 0.62, 0.0, 0.020, 0.006, false)
	}
}

// mblxBuildHydraulic builds a retractable stainless-steel anti-ram security bollard
// emerging from a heavy checkered-steel ground pit ring with a red LED warning collar.
func mblxBuildHydraulic(mats *mblxMaterials, x float64, lit, hasLeft, hasRight bool, rng *mblxRNG) {
	segs := 28
	// Heavy checkered-steel circular ground pit ring at y=0.
	mats.pit.mblxAddCheckeredRing(x, 0.0, 0.028, 0.0, 0.130, 0.255, segs)
	// Recessed dark inner pit sleeve collar.
	mats.hardware.mblxAddCylinder(x, 0.0, 0.036, 0.0, 0.132, 0.128, segs, true, true)
	// Perimeter anchor bolts around the checkered ground ring.
	mats.hardware.mblxAddHexBoltRing(x, 0.028, 0.0, 0.228, 0.010, 0.008, 8, rng)

	// Retractable brushed stainless-steel anti-ram cylinder.
	profile := [][2]float64{
		{0.114, 0.024},
		{0.114, 0.700},
		{0.108, 0.706},
		{0.108, 0.742},
		{0.114, 0.748},
		{0.114, 0.805},
		{0.106, 0.822},
		{0.088, 0.832},
		{0.002, 0.834},
	}
	mats.post.mblxAddLathe(x, 0.0, profile, segs)

	// Reflective warning stripe band below the LED ring.
	mats.reflective.mblxAddCylinder(x, 0.610, 0.665, 0.0, 0.116, 0.116, segs, false, false)

	// Red LED warning collar recessed into the upper groove.
	if lit {
		mats.led.mblxAddCylinder(x, 0.708, 0.740, 0.0, 0.116, 0.116, segs, true, true)
	} else {
		mats.hardware.mblxAddCylinder(x, 0.708, 0.740, 0.0, 0.115, 0.115, segs, true, true)
	}

	// Top recessed lifting ring detail.
	mats.hardware.mblxAddTorus(x, 0.834, 0.0, 0.032, 0.006, 16, 8, 0, 0, 0)

	if hasLeft {
		mats.hardware.mblxAddEyeRing(x-0.125, 0.66, 0.0, 0.022, 0.006, true)
	}
	if hasRight {
		mats.hardware.mblxAddEyeRing(x+0.125, 0.66, 0.0, 0.022, 0.006, false)
	}
}

// mblxBuildVictorian builds a fluted historic cast-iron cannon-shaped heritage street bollard
// with decorative astragal rings and a finial sphere.
func mblxBuildVictorian(mats *mblxMaterials, x float64, lit, hasLeft, hasRight bool, rng *mblxRNG) {
	// Stepped octagonal base plinth.
	mats.hardware.mblxAddCylinder(x, 0.0, 0.040, 0.0, 0.165, 0.158, 8, true, true)
	mats.post.mblxAddCylinder(x, 0.040, 0.125, 0.0, 0.142, 0.132, 8, false, true)
	mats.hardware.mblxAddHexBoltRing(x, 0.040, 0.0, 0.148, 0.008, 0.008, 4, rng)

	// Tapered fluted cannon-shaped shaft with decorative astragal rings and finial sphere.
	profile := [][2]float64{
		{0.130, 0.122},
		{0.136, 0.145},
		{0.118, 0.170},
		{0.112, 0.280},
		{0.104, 0.420},
		{0.114, 0.438},
		{0.114, 0.456},
		{0.098, 0.474},
		{0.088, 0.680},
		{0.104, 0.700},
		{0.104, 0.722},
		{0.082, 0.742},
		{0.094, 0.768},
		{0.094, 0.790},
		{0.062, 0.815},
		{0.056, 0.840},
	}
	sphereSteps := 10
	for i := 0; i <= sphereSteps; i++ {
		ang := -math.Pi*0.42 + float64(i)/float64(sphereSteps)*(math.Pi*0.92)
		r := 0.068 * math.Cos(ang)
		if i == sphereSteps {
			r = 0.002
		}
		y := 0.902 + 0.068*math.Sin(ang)
		profile = append(profile, [2]float64{r, y})
	}
	mats.post.mblxAddFlutedLathe(x, 0.0, profile, 36, 12, 0.009, 0.175, 0.675)

	if lit {
		mats.led.mblxAddCylinder(x, 0.808, 0.838, 0.0, 0.068, 0.068, 20, true, true)
	}
	if hasLeft {
		mats.hardware.mblxAddEyeRing(x-0.100, 0.72, 0.0, 0.023, 0.007, true)
	}
	if hasRight {
		mats.hardware.mblxAddEyeRing(x+0.100, 0.72, 0.0, 0.023, 0.007, false)
	}
}

// mblxAttachChains links adjacent bollards with forged catenary iron chains.
func mblxAttachChains(mats *mblxMaterials, xs []float64, attachY, attachOffsetX, spacing float64, rng *mblxRNG) {
	sag := math.Min(attachY*0.48, math.Max(0.14, spacing*0.22))
	for i := 0; i < len(xs)-1; i++ {
		x0 := xs[i] + attachOffsetX
		x1 := xs[i+1] - attachOffsetX
		if x1 <= x0+0.04 {
			continue
		}
		p0 := math3d.Vec3{X: float32(x0), Y: float32(attachY), Z: 0}
		p1 := math3d.Vec3{X: float32(x1), Y: float32(attachY), Z: 0}
		mats.chain.mblxAddCatenaryChain(p0, p1, sag, 0.052, 0.0075, rng)
	}
}

// --- Procedural Geometry Primitives ---

func (s *mblxSubmesh) addVertex(pos, norm math3d.Vec3, uv math3d.Vec2) uint32 {
	idx := uint32(len(s.positions))
	s.positions = append(s.positions, pos)
	s.normals = append(s.normals, mblxNormalize(norm))
	s.uvs = append(s.uvs, uv)
	return idx
}

func (s *mblxSubmesh) addQuad(a, b, c, d uint32) {
	s.indices = append(s.indices, a, b, c, a, c, d)
}

func (s *mblxSubmesh) mblxAddBox(cx, cy, cz, sx, sy, sz float64) {
	s.mblxAddRotatedBox(
		math3d.Vec3{X: float32(cx), Y: float32(cy), Z: float32(cz)},
		math3d.Vec3{X: float32(sx), Y: float32(sy), Z: float32(sz)},
		0,
	)
}

func (s *mblxSubmesh) mblxAddRotatedBox(center, size math3d.Vec3, yaw float64) {
	hx := float64(size.X) * 0.5
	hy := float64(size.Y) * 0.5
	hz := float64(size.Z) * 0.5
	cosY := math.Cos(yaw)
	sinY := math.Sin(yaw)

	xformPos := func(lx, ly, lz float64) math3d.Vec3 {
		rx := lx*cosY - lz*sinY
		rz := lx*sinY + lz*cosY
		return math3d.Vec3{
			X: center.X + float32(rx),
			Y: center.Y + float32(ly),
			Z: center.Z + float32(rz),
		}
	}
	xformNorm := func(nx, ny, nz float64) math3d.Vec3 {
		rx := nx*cosY - nz*sinY
		rz := nx*sinY + nz*cosY
		return math3d.Vec3{X: float32(rx), Y: float32(ny), Z: float32(rz)}
	}

	faces := []struct {
		n [3]float64
		v [4][3]float64
	}{
		// +Z
		{[3]float64{0, 0, 1}, [4][3]float64{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		// -Z
		{[3]float64{0, 0, -1}, [4][3]float64{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
		// +X
		{[3]float64{1, 0, 0}, [4][3]float64{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		// -X
		{[3]float64{-1, 0, 0}, [4][3]float64{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		// +Y
		{[3]float64{0, 1, 0}, [4][3]float64{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		// -Y
		{[3]float64{0, -1, 0}, [4][3]float64{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
	}
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	for _, f := range faces {
		n := xformNorm(f.n[0], f.n[1], f.n[2])
		var idx [4]uint32
		for i := 0; i < 4; i++ {
			idx[i] = s.addVertex(xformPos(f.v[i][0], f.v[i][1], f.v[i][2]), n, uvs[i])
		}
		s.addQuad(idx[0], idx[1], idx[2], idx[3])
	}
}

func (s *mblxSubmesh) mblxAddCylinder(cx, y0, y1, cz, r0, r1 float64, segs int, capBot, capTop bool) {
	if segs < 3 {
		segs = 3
	}
	dy := y1 - y0
	dr := r0 - r1
	slopeLen := math.Hypot(dy, dr)
	ny := 0.0
	nr := 1.0
	if slopeLen > 1e-9 {
		ny = dr / slopeLen
		nr = dy / slopeLen
	}

	ring0 := make([]uint32, segs+1)
	ring1 := make([]uint32, segs+1)
	for i := 0; i <= segs; i++ {
		u := float64(i) / float64(segs)
		ang := u * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		n := math3d.Vec3{X: float32(nr * ca), Y: float32(ny), Z: float32(nr * sa)}
		ring0[i] = s.addVertex(
			math3d.Vec3{X: float32(cx + r0*ca), Y: float32(y0), Z: float32(cz + r0*sa)},
			n,
			math3d.Vec2{X: float32(u), Y: 0},
		)
		ring1[i] = s.addVertex(
			math3d.Vec3{X: float32(cx + r1*ca), Y: float32(y1), Z: float32(cz + r1*sa)},
			n,
			math3d.Vec2{X: float32(u), Y: 1},
		)
	}
	for i := 0; i < segs; i++ {
		s.addQuad(ring0[i], ring1[i], ring1[i+1], ring0[i+1])
	}

	if capTop && r1 > 1e-6 {
		topN := math3d.Vec3{X: 0, Y: 1, Z: 0}
		center := s.addVertex(math3d.Vec3{X: float32(cx), Y: float32(y1), Z: float32(cz)}, topN, math3d.Vec2{X: 0.5, Y: 0.5})
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[i] = s.addVertex(
				math3d.Vec3{X: float32(cx + r1*ca), Y: float32(y1), Z: float32(cz + r1*sa)},
				topN,
				math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)},
			)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.indices = append(s.indices, center, capRing[next], capRing[i])
		}
	}

	if capBot && r0 > 1e-6 {
		botN := math3d.Vec3{X: 0, Y: -1, Z: 0}
		center := s.addVertex(math3d.Vec3{X: float32(cx), Y: float32(y0), Z: float32(cz)}, botN, math3d.Vec2{X: 0.5, Y: 0.5})
		capRing := make([]uint32, segs)
		for i := 0; i < segs; i++ {
			ang := float64(i) / float64(segs) * 2.0 * math.Pi
			ca, sa := math.Cos(ang), math.Sin(ang)
			capRing[i] = s.addVertex(
				math3d.Vec3{X: float32(cx + r0*ca), Y: float32(y0), Z: float32(cz + r0*sa)},
				botN,
				math3d.Vec2{X: float32(0.5 + 0.5*ca), Y: float32(0.5 + 0.5*sa)},
			)
		}
		for i := 0; i < segs; i++ {
			next := (i + 1) % segs
			s.indices = append(s.indices, center, capRing[i], capRing[next])
		}
	}
}

func (s *mblxSubmesh) mblxAddLathe(cx, cz float64, profile [][2]float64, segs int) {
	s.mblxAddFlutedLathe(cx, cz, profile, segs, 0, 0, 0, 0)
}

func (s *mblxSubmesh) mblxAddFlutedLathe(cx, cz float64, profile [][2]float64, segs, flutes int, fluteDepth, yMin, yMax float64) {
	if len(profile) < 2 || segs < 3 {
		return
	}
	rings := len(profile)
	vNorms := make([][2]float64, rings)
	for j := 0; j < rings; j++ {
		var dr, dy float64
		if j == 0 {
			dr = profile[1][0] - profile[0][0]
			dy = profile[1][1] - profile[0][1]
		} else if j == rings-1 {
			dr = profile[j][0] - profile[j-1][0]
			dy = profile[j][1] - profile[j-1][1]
		} else {
			dr = profile[j+1][0] - profile[j-1][0]
			dy = profile[j+1][1] - profile[j-1][1]
		}
		ln := math.Hypot(dr, dy)
		if ln < 1e-9 {
			vNorms[j] = [2]float64{1, 0}
		} else {
			vNorms[j] = [2]float64{dy / ln, -dr / ln}
		}
	}

	grid := make([][]uint32, rings)
	for j := 0; j < rings; j++ {
		rBase, y := profile[j][0], profile[j][1]
		vCoord := float32(j) / float32(rings-1)
		nr, ny := vNorms[j][0], vNorms[j][1]

		fluteWeight := 0.0
		if flutes > 0 && fluteDepth > 0 && y > yMin && y < yMax {
			t := (y - yMin) / (yMax - yMin)
			fluteWeight = math.Sin(t * math.Pi)
		}

		grid[j] = make([]uint32, segs+1)
		for i := 0; i <= segs; i++ {
			u := float64(i) / float64(segs)
			ang := u * 2.0 * math.Pi
			r := rBase
			if fluteWeight > 0 {
				groove := 0.5 * (1.0 - math.Cos(float64(flutes)*ang))
				r -= fluteDepth * fluteWeight * groove
				if r < 0.002 {
					r = 0.002
				}
			}
			ca, sa := math.Cos(ang), math.Sin(ang)
			pos := math3d.Vec3{X: float32(cx + r*ca), Y: float32(y), Z: float32(cz + r*sa)}
			norm := math3d.Vec3{X: float32(nr * ca), Y: float32(ny), Z: float32(nr * sa)}
			grid[j][i] = s.addVertex(pos, norm, math3d.Vec2{X: float32(u), Y: vCoord})
		}
	}

	for j := 0; j < rings-1; j++ {
		for i := 0; i < segs; i++ {
			s.addQuad(grid[j][i], grid[j+1][i], grid[j+1][i+1], grid[j][i+1])
		}
	}
}

func (s *mblxSubmesh) mblxAddTorus(cx, cy, cz, majorR, minorR float64, majorSegs, minorSegs int, rotX, rotY, rotZ float64) {
	if majorSegs < 6 {
		majorSegs = 6
	}
	if minorSegs < 5 {
		minorSegs = 5
	}
	rot := func(v math3d.Vec3) math3d.Vec3 {
		x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
		if rotX != 0 {
			c, sn := math.Cos(rotX), math.Sin(rotX)
			y, z = y*c-z*sn, y*sn+z*c
		}
		if rotY != 0 {
			c, sn := math.Cos(rotY), math.Sin(rotY)
			x, z = x*c+z*sn, -x*sn+z*c
		}
		if rotZ != 0 {
			c, sn := math.Cos(rotZ), math.Sin(rotZ)
			x, y = x*c-y*sn, x*sn+y*c
		}
		return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
	}

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		u := float64(i) / float64(majorSegs)
		theta := u * 2.0 * math.Pi
		ct, st := math.Cos(theta), math.Sin(theta)
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			v := float64(j) / float64(minorSegs)
			phi := v * 2.0 * math.Pi
			cp, sp := math.Cos(phi), math.Sin(phi)
			r := majorR + minorR*cp
			lp := rot(math3d.Vec3{X: float32(r * ct), Y: float32(minorR * sp), Z: float32(r * st)})
			ln := rot(math3d.Vec3{X: float32(cp * ct), Y: float32(sp), Z: float32(cp * st)})
			grid[i][j] = s.addVertex(
				math3d.Vec3{X: lp.X + float32(cx), Y: lp.Y + float32(cy), Z: lp.Z + float32(cz)},
				ln,
				math3d.Vec2{X: float32(u), Y: float32(v)},
			)
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			s.addQuad(grid[i][j], grid[i][j+1], grid[i+1][j+1], grid[i+1][j])
		}
	}
}

func (s *mblxSubmesh) mblxAddEyeRing(cx, cy, cz, radius, wireR float64, facingLeft bool) {
	// Mounting stud connecting the eye-ring to the bollard shaft.
	studX := cx + radius*0.65
	if !facingLeft {
		studX = cx - radius*0.65
	}
	s.mblxAddBox(studX, cy, cz, radius*0.9, wireR*2.4, wireR*2.4)
	// Vertical ring oriented in the XY plane so the chain hooks cleanly.
	s.mblxAddTorus(cx, cy, cz, radius, wireR, 14, 8, math.Pi*0.5, 0, 0)
}

func (s *mblxSubmesh) mblxAddChainLink(center, dir math3d.Vec3, length, width, wireR, twist float64) {
	tAxis := mblxNormalize(dir)
	up := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(mblxDot(tAxis, up))) > 0.95 {
		up = math3d.Vec3{X: 0, Y: 0, Z: 1}
	}
	bAxis := mblxNormalize(mblxCross(tAxis, up))
	nAxis := mblxNormalize(mblxCross(bAxis, tAxis))

	// Rotate frame around tAxis by twist so alternating links interlock at 90 degrees.
	ct, st := float32(math.Cos(twist)), float32(math.Sin(twist))
	uAxis := math3d.Vec3{
		X: nAxis.X*ct + bAxis.X*st,
		Y: nAxis.Y*ct + bAxis.Y*st,
		Z: nAxis.Z*ct + bAxis.Z*st,
	}
	vAxis := math3d.Vec3{
		X: -nAxis.X*st + bAxis.X*ct,
		Y: -nAxis.Y*st + bAxis.Y*ct,
		Z: -nAxis.Z*st + bAxis.Z*ct,
	}

	majorSegs := 14
	minorSegs := 6
	halfLen := (length - width) * 0.5
	if halfLen < 0 {
		halfLen = 0
	}
	endR := width * 0.5

	// Generate stadium-shaped centerline points in the (tAxis, uAxis) plane.
	ringPts := make([]math3d.Vec3, majorSegs)
	ringTangents := make([]math3d.Vec3, majorSegs)
	for i := 0; i < majorSegs; i++ {
		ang := float64(i) / float64(majorSegs) * 2.0 * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		along := endR * ca
		if ca >= 0 {
			along += halfLen
		} else {
			along -= halfLen
		}
		across := endR * sa
		ringPts[i] = math3d.Vec3{
			X: center.X + tAxis.X*float32(along) + uAxis.X*float32(across),
			Y: center.Y + tAxis.Y*float32(along) + uAxis.Y*float32(across),
			Z: center.Z + tAxis.Z*float32(along) + uAxis.Z*float32(across),
		}
	}
	for i := 0; i < majorSegs; i++ {
		prev := ringPts[(i-1+majorSegs)%majorSegs]
		next := ringPts[(i+1)%majorSegs]
		ringTangents[i] = mblxNormalize(math3d.Vec3{
			X: next.X - prev.X,
			Y: next.Y - prev.Y,
			Z: next.Z - prev.Z,
		})
	}

	grid := make([][]uint32, majorSegs+1)
	for i := 0; i <= majorSegs; i++ {
		idx := i % majorSegs
		p := ringPts[idx]
		tang := ringTangents[idx]
		radOut := mblxNormalize(mblxCross(tang, vAxis))
		uCoord := float32(i) / float32(majorSegs)
		grid[i] = make([]uint32, minorSegs+1)
		for j := 0; j <= minorSegs; j++ {
			phi := float64(j) / float64(minorSegs) * 2.0 * math.Pi
			cp, sp := float32(math.Cos(phi)), float32(math.Sin(phi))
			norm := math3d.Vec3{
				X: radOut.X*cp + vAxis.X*sp,
				Y: radOut.Y*cp + vAxis.Y*sp,
				Z: radOut.Z*cp + vAxis.Z*sp,
			}
			pos := math3d.Vec3{
				X: p.X + norm.X*float32(wireR),
				Y: p.Y + norm.Y*float32(wireR),
				Z: p.Z + norm.Z*float32(wireR),
			}
			grid[i][j] = s.addVertex(pos, norm, math3d.Vec2{X: uCoord, Y: float32(j) / float32(minorSegs)})
		}
	}
	for i := 0; i < majorSegs; i++ {
		for j := 0; j < minorSegs; j++ {
			s.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1])
		}
	}
}

func (s *mblxSubmesh) mblxAddCatenaryChain(p0, p1 math3d.Vec3, sag, linkLen, wireR float64, rng *mblxRNG) {
	dx := float64(p1.X - p0.X)
	dy := float64(p1.Y - p0.Y)
	dz := float64(p1.Z - p0.Z)
	span := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if span < 0.05 {
		return
	}
	// Estimate arc length of a parabolic/catenary sag curve.
	arcLen := span * (1.0 + (8.0*sag*sag)/(3.0*span*span))
	pitch := linkLen * 0.68
	numLinks := int(math.Round(arcLen / pitch))
	if numLinks < 4 {
		numLinks = 4
	}
	if numLinks > 80 {
		numLinks = 80
	}

	eval := func(t float64) math3d.Vec3 {
		// Smooth catenary-like sag profile: zero at endpoints, -sag at t=0.5.
		drop := 4.0 * sag * t * (1.0 - t)
		return math3d.Vec3{
			X: p0.X + float32(dx*t),
			Y: p0.Y + float32(dy*t-drop),
			Z: p0.Z + float32(dz*t),
		}
	}

	for i := 0; i < numLinks; i++ {
		t0 := (float64(i) + 0.5) / float64(numLinks)
		ta := math.Max(0.0, t0-0.015)
		tb := math.Min(1.0, t0+0.015)
		c := eval(t0)
		a := eval(ta)
		b := eval(tb)
		dir := math3d.Vec3{X: b.X - a.X, Y: b.Y - a.Y, Z: b.Z - a.Z}
		twist := 0.0
		if i%2 == 1 {
			twist = math.Pi * 0.5
		}
		twist += rng.rangeF(-0.08, 0.08)
		s.mblxAddChainLink(c, dir, linkLen, linkLen*0.56, wireR, twist)
	}
}

func (s *mblxSubmesh) mblxAddTube(pts []math3d.Vec3, radius float64, radialSegs int, capEnds bool) {
	nPts := len(pts)
	if nPts < 2 || radialSegs < 4 {
		return
	}

	tangents := make([]math3d.Vec3, nPts)
	for i := 0; i < nPts; i++ {
		var d math3d.Vec3
		if i == 0 {
			d = math3d.Vec3{X: pts[1].X - pts[0].X, Y: pts[1].Y - pts[0].Y, Z: pts[1].Z - pts[0].Z}
		} else if i == nPts-1 {
			d = math3d.Vec3{X: pts[i].X - pts[i-1].X, Y: pts[i].Y - pts[i-1].Y, Z: pts[i].Z - pts[i-1].Z}
		} else {
			d = math3d.Vec3{X: pts[i+1].X - pts[i-1].X, Y: pts[i+1].Y - pts[i-1].Y, Z: pts[i+1].Z - pts[i-1].Z}
		}
		tangents[i] = mblxNormalize(d)
	}

	// Parallel transport frame along the polyline.
	normals := make([]math3d.Vec3, nPts)
	binormals := make([]math3d.Vec3, nPts)
	ref := math3d.Vec3{X: 0, Y: 1, Z: 0}
	if math.Abs(float64(mblxDot(tangents[0], ref))) > 0.92 {
		ref = math3d.Vec3{X: 1, Y: 0, Z: 0}
	}
	normals[0] = mblxNormalize(mblxCross(tangents[0], ref))
	binormals[0] = mblxNormalize(mblxCross(tangents[0], normals[0]))
	for i := 1; i < nPts; i++ {
		t := tangents[i]
		prevN := normals[i-1]
		proj := mblxDot(prevN, t)
		n := math3d.Vec3{X: prevN.X - t.X*proj, Y: prevN.Y - t.Y*proj, Z: prevN.Z - t.Z*proj}
		if math.Sqrt(float64(mblxDot(n, n))) < 1e-5 {
			r := math3d.Vec3{X: 0, Y: 1, Z: 0}
			if math.Abs(float64(mblxDot(t, r))) > 0.92 {
				r = math3d.Vec3{X: 1, Y: 0, Z: 0}
			}
			n = mblxCross(t, r)
		}
		normals[i] = mblxNormalize(n)
		binormals[i] = mblxNormalize(mblxCross(t, normals[i]))
	}

	grid := make([][]uint32, nPts)
	for i := 0; i < nPts; i++ {
		vCoord := float32(i) / float32(nPts-1)
		grid[i] = make([]uint32, radialSegs+1)
		for j := 0; j <= radialSegs; j++ {
			ang := float64(j) / float64(radialSegs) * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			norm := math3d.Vec3{
				X: normals[i].X*ca + binormals[i].X*sa,
				Y: normals[i].Y*ca + binormals[i].Y*sa,
				Z: normals[i].Z*ca + binormals[i].Z*sa,
			}
			pos := math3d.Vec3{
				X: pts[i].X + norm.X*float32(radius),
				Y: pts[i].Y + norm.Y*float32(radius),
				Z: pts[i].Z + norm.Z*float32(radius),
			}
			grid[i][j] = s.addVertex(pos, norm, math3d.Vec2{X: float32(j) / float32(radialSegs), Y: vCoord})
		}
	}
	for i := 0; i < nPts-1; i++ {
		for j := 0; j < radialSegs; j++ {
			s.addQuad(grid[i][j], grid[i][j+1], grid[i+1][j+1], grid[i+1][j])
		}
	}

	if capEnds {
		// Start cap.
		startN := math3d.Vec3{X: -tangents[0].X, Y: -tangents[0].Y, Z: -tangents[0].Z}
		c0 := s.addVertex(pts[0], startN, math3d.Vec2{X: 0.5, Y: 0.5})
		ring0 := make([]uint32, radialSegs)
		for j := 0; j < radialSegs; j++ {
			ang := float64(j) / float64(radialSegs) * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			pos := math3d.Vec3{
				X: pts[0].X + (normals[0].X*ca+binormals[0].X*sa)*float32(radius),
				Y: pts[0].Y + (normals[0].Y*ca+binormals[0].Y*sa)*float32(radius),
				Z: pts[0].Z + (normals[0].Z*ca+binormals[0].Z*sa)*float32(radius),
			}
			ring0[j] = s.addVertex(pos, startN, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for j := 0; j < radialSegs; j++ {
			s.indices = append(s.indices, c0, ring0[(j+1)%radialSegs], ring0[j])
		}

		// End cap.
		last := nPts - 1
		endN := tangents[last]
		c1 := s.addVertex(pts[last], endN, math3d.Vec2{X: 0.5, Y: 0.5})
		ring1 := make([]uint32, radialSegs)
		for j := 0; j < radialSegs; j++ {
			ang := float64(j) / float64(radialSegs) * 2.0 * math.Pi
			ca, sa := float32(math.Cos(ang)), float32(math.Sin(ang))
			pos := math3d.Vec3{
				X: pts[last].X + (normals[last].X*ca+binormals[last].X*sa)*float32(radius),
				Y: pts[last].Y + (normals[last].Y*ca+binormals[last].Y*sa)*float32(radius),
				Z: pts[last].Z + (normals[last].Z*ca+binormals[last].Z*sa)*float32(radius),
			}
			ring1[j] = s.addVertex(pos, endN, math3d.Vec2{X: 0.5 + 0.5*ca, Y: 0.5 + 0.5*sa})
		}
		for j := 0; j < radialSegs; j++ {
			s.indices = append(s.indices, c1, ring1[j], ring1[(j+1)%radialSegs])
		}
	}
}

func (s *mblxSubmesh) mblxAddHexBoltRing(cx, y, cz, ringR, boltR, boltH float64, count int, rng *mblxRNG) {
	phase := rng.rangeF(0, math.Pi/float64(count))
	for i := 0; i < count; i++ {
		ang := phase + float64(i)/float64(count)*2.0*math.Pi
		bx := cx + ringR*math.Cos(ang)
		bz := cz + ringR*math.Sin(ang)
		s.mblxAddCylinder(bx, y, y+boltH, bz, boltR, boltR*0.95, 6, false, true)
	}
}

func (s *mblxSubmesh) mblxAddCheckeredRing(cx, y0, y1, cz, innerR, outerR float64, segs int) {
	// Outer beveled steel ring plate.
	s.mblxAddCylinder(cx, y0, y1, cz, outerR, outerR-0.012, segs, true, true)
	// Raised diamond-plate tread studs arranged radially across the pit ring.
	midR := 0.5 * (innerR + outerR - 0.015)
	lugCount := 16
	for i := 0; i < lugCount; i++ {
		ang := float64(i) / float64(lugCount) * 2.0 * math.Pi
		lx := cx + midR*math.Cos(ang)
		lz := cz + midR*math.Sin(ang)
		yaw := ang + math.Pi*0.25
		if i%2 == 1 {
			yaw = ang - math.Pi*0.25
		}
		s.mblxAddRotatedBox(
			math3d.Vec3{X: float32(lx), Y: float32(y1 + 0.003), Z: float32(lz)},
			math3d.Vec3{X: 0.028, Y: 0.006, Z: 0.009},
			yaw,
		)
	}
}

func mblxGroundAndScale(subs []*mblxSubmesh, scale float64) {
	minY := math.Inf(1)
	for _, sub := range subs {
		for _, v := range sub.positions {
			if float64(v.Y) < minY {
				minY = float64(v.Y)
			}
		}
	}
	if math.IsInf(minY, 1) {
		return
	}
	sf := float32(scale)
	shiftY := float32(minY)
	for _, sub := range subs {
		for i, v := range sub.positions {
			sub.positions[i] = math3d.Vec3{
				X: v.X * sf,
				Y: (v.Y - shiftY) * sf,
				Z: v.Z * sf,
			}
		}
	}
}

func mblxNormalize(v math3d.Vec3) math3d.Vec3 {
	ln := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
	if ln < 1e-9 || math.IsNaN(ln) || math.IsInf(ln, 0) {
		return math3d.Vec3{X: 0, Y: 1, Z: 0}
	}
	inv := float32(1.0 / ln)
	return math3d.Vec3{X: v.X * inv, Y: v.Y * inv, Z: v.Z * inv}
}

func mblxCross(a, b math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: a.Y*b.Z - a.Z*b.Y,
		Y: a.Z*b.X - a.X*b.Z,
		Z: a.X*b.Y - a.Y*b.X,
	}
}

func mblxDot(a, b math3d.Vec3) float32 {
	return a.X*b.X + a.Y*b.Y + a.Z*b.Z
}

func mblxIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mblxCleanVec3(v [3]float64) [3]float64 {
	for i := range v {
		if math.Abs(v[i]) < 1e-9 {
			v[i] = 0
		} else {
			v[i] = math.Round(v[i]*1e6) / 1e6
		}
	}
	return v
}
